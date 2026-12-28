package agentmcp

// Testing tools: command, can_attack, set_npc_hitpoints,
// can_teleport, player_option, cast_spell, advance_time
// (Testing.AgentMcp.js).

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/content/farming"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// resolveTarget resolves a {player}|{npc} target argument to a
// mobile. Tick only.
func (rt *runtime) resolveTarget(raw json.RawMessage) (*game.Mobile, error) {
	var t struct {
		Player *string `json:"player"`
		NPC    *int    `json:"npc"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("target must be {player} or {npc}")
	}
	if t.Player != nil {
		p, err := rt.findPlayer(*t.Player)
		if err != nil {
			return nil, err
		}
		return &p.Mobile, nil
	}
	if t.NPC != nil {
		n, ok := rt.seams.World.NPCs().Get(*t.NPC)
		if !ok || n == nil {
			return nil, fmt.Errorf("No NPC at index %d", *t.NPC)
		}
		return &n.Mobile, nil
	}
	return nil, fmt.Errorf("target must be {player} or {npc}")
}

func targetSchema() map[string]any {
	return map[string]any{
		"description": "Target: {player: name} or {npc: index}",
		"type":        "object",
	}
}

func registerTestingTools(s *Server) {
	tool(s, "command",
		"Run a ::command (without the ::) as a developer for this one call, e.g. \"tele 3093 3493\", \"item 995 1000\", \"master\", \"cwar\". The player's own rank is restored afterwards. Returns status, including what the command said.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"text":   schemaString("Command text without :: (1-200 characters)"),
			"ticks":  ticksSchema("Ticks to wait after the command (default 3)"),
		}, "player", "text"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Text   string `json:"text"`
				Ticks  *int   `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			text := "::" + strings.TrimPrefix(args.Text, "::")
			// The override must be in place when the turn packet
			// is processed later in the same tick, so set it
			// before enqueueing and hold it across the wait.
			prev, hadPrev := 0, false
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				prev, hadPrev = RightsOverride(p)
				rt.setRights(p, game.RightsDeveloper)
				return rt.sendPackets(p, []protocol.Packet{buildChatPacket(text, "public", 0)})
			})
			if err != nil {
				return nil, err
			}
			ticks := ticksOr(args.Ticks, 3)
			if ticks < 1 {
				ticks = 1
			}
			sleepTicks(rt.cycle, ticks)
			_ = rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if hadPrev {
					rt.setRights(p, prev)
				} else {
					rt.clearRights(p)
				}
				return nil
			})
			return rt.statusOf(args.Player)
		})

	tool(s, "can_attack",
		"Ask the real combat permission check whether `attacker` may attack `target` right now, without starting a fight. Returns the CanAttackResponse name and any message the check sent (some are throttled to one per 1.2 s).",
		schemaObject(map[string]any{
			"attacker": playerSchema(),
			"target":   targetSchema(),
		}, "attacker", "target"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Attacker string          `json:"attacker"`
				Target   json.RawMessage `json:"target"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				a, err := rt.findPlayer(args.Attacker)
				if err != nil {
					return nil, err
				}
				target, err := rt.resolveTarget(args.Target)
				if err != nil {
					return nil, err
				}
				resp := game.CanAttackPermission(&a.Mobile, target, false, game.GetMethod(&a.Mobile))
				return map[string]any{
					"response": resp.String(),
					"allowed":  resp == game.CanAttackOK,
					"messages": rt.takeMessages(a),
				}, nil
			})
		})

	tool(s, "set_npc_hitpoints",
		"Testing helper: lower a living registered NPC's hitpoints after its real encounter has started. Requires the same private area/plane, observable distance, owner and real attack permission; only reduces HP (1..max), never starts combat or changes quest state.",
		schemaObject(map[string]any{
			"player":    playerSchema(),
			"npcIndex":  schemaInt("NPC world index", intPtr(0), nil),
			"hitpoints": schemaInt("New hitpoints (must reduce current HP)", intPtr(1), nil),
		}, "player", "npcIndex", "hitpoints"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player    string `json:"player"`
				NPCIndex  int    `json:"npcIndex"`
				Hitpoints int    `json:"hitpoints"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (map[string]any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				n, ok := rt.seams.World.NPCs().Get(args.NPCIndex)
				if !ok || n == nil {
					return nil, fmt.Errorf("No NPC at index %d", args.NPCIndex)
				}
				before := n.Hitpoints
				if before <= 0 {
					return nil, fmt.Errorf("NPC %d is not a living registered actor", args.NPCIndex)
				}
				if n.PrivateArea() != p.PrivateArea() || n.Location().Z != p.Location().Z {
					return nil, fmt.Errorf("NPC %d is not in the player's private area and plane", args.NPCIndex)
				}
				if tileOf(n.Location()).Chebyshev(tileOf(p.Location())) > 32 {
					return nil, fmt.Errorf("NPC %d is outside observable distance (max 32 tiles)", args.NPCIndex)
				}
				resp := game.CanAttackPermission(&p.Mobile, &n.Mobile, false, game.GetMethod(&p.Mobile))
				if resp != game.CanAttackOK {
					return nil, fmt.Errorf("Cannot target NPC %d: %s", args.NPCIndex, resp.String())
				}
				maxHP := n.Definition().Hitpoints()
				if args.Hitpoints < 1 || args.Hitpoints > maxHP {
					return nil, fmt.Errorf("hitpoints must be an integer from 1 to %d", maxHP)
				}
				if args.Hitpoints >= before {
					return nil, fmt.Errorf("hitpoints must reduce the NPC's current %d HP", before)
				}
				n.SetHitpoints(args.Hitpoints)
				out := map[string]any{
					"npcIndex": args.NPCIndex, "before": before,
					"hitpoints": args.Hitpoints, "maxHitpoints": maxHP,
				}
				return mergeStatus(out, rt.statusMap(p)), nil
			})
		})

	tool(s, "can_teleport",
		"Ask the real teleport check whether the player may teleport right now (to x/y/z if given), without teleporting. Returns the verdict and any message it sent.",
		schemaObject(map[string]any{
			"player":               playerSchema(),
			"x":                    schemaInt("Destination x (default current)", intPtr(0), intPtr(16383)),
			"y":                    schemaInt("Destination y (default current)", intPtr(0), intPtr(16383)),
			"z":                    schemaInt("Destination plane (default 0)", intPtr(0), intPtr(3)),
			"wildernessLevelLimit": schemaInt("Wilderness level limit (default 20)", intPtr(0), nil),
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				X      *int   `json:"x"`
				Y      *int   `json:"y"`
				Z      *int   `json:"z"`
				Limit  *int   `json:"wildernessLevelLimit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				dest := p.Location()
				if args.X != nil && args.Y != nil {
					dest = game.Location{X: *args.X, Y: *args.Y, Z: intOr(args.Z, 0)}
				}
				allowed := game.CheckTeleportReqs(p, dest, intOr(args.Limit, 20), "")
				return map[string]any{
					"allowed":  allowed,
					"messages": rt.takeMessages(p),
				}, nil
			})
		})

	tool(s, "player_option",
		"Click Attack, Trade or Follow (or another player menu slot by number) on another online player, then wait and report.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"target": playerSchema(),
			"option": map[string]any{"description": "Attack, Trade, Follow, or menu slot 1-8"},
			"ticks":  ticksSchema("Ticks to wait (default 3)"),
		}, "player", "target", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string          `json:"player"`
				Target string          `json:"target"`
				Option json.RawMessage `json:"option"`
				Ticks  *int            `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			option := 0
			var num int
			var text string
			if err := json.Unmarshal(args.Option, &num); err == nil {
				option = num
			} else if err := json.Unmarshal(args.Option, &text); err == nil {
				switch strings.ToLower(text) {
				case "attack":
					option = 1
				case "trade":
					option = 2
				case "follow":
					option = 3
				default:
					return nil, fmt.Errorf("option must be Attack, Trade, Follow or 1-8")
				}
			} else {
				return nil, fmt.Errorf("option must be Attack, Trade, Follow or 1-8")
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				target, err := rt.findPlayer(args.Target)
				if err != nil {
					return err
				}
				pkt, err := buildPlayerOptionPacket(target.GetIndex(), option, 0)
				if err != nil {
					return err
				}
				return rt.sendPackets(p, []protocol.Packet{pkt})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, ticksOr(args.Ticks, 3))
			return rt.statusOf(args.Player)
		})

	tool(s, "cast_spell",
		"Cast a spell by its spellbook name (e.g. \"Varrock Teleport\", \"Humidify\", \"Ice Barrage\"), on a player or NPC if given, otherwise as a self-cast. The spellbook must be the right one for the spell.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"spell":  schemaString("Spellbook spell name"),
			"target": targetSchema(),
			"ticks":  ticksSchema("Ticks to wait (default 3)"),
		}, "player", "spell"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string          `json:"player"`
				Spell  string          `json:"spell"`
				Target json.RawMessage `json:"target"`
				Ticks  *int            `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if rt.seams.Defs == nil {
					return fmt.Errorf("No spell named %q in the cache", args.Spell)
				}
				ref, ok := rt.seams.Defs.GetSpellByName(args.Spell)
				if !ok {
					return fmt.Errorf("No spell named %q in the cache", args.Spell)
				}
				if len(args.Target) == 0 || string(args.Target) == "null" {
					pkt := buildWidgetActionPacket(widgetActionInput{
						WidgetID: ref.WidgetID, GroupID: ref.WidgetID >> 16, ChildID: ref.WidgetID & 0xffff,
						Option: "Cast", ButtonNum: 1, Slot: -1, ItemID: ref.ItemID,
					})
					return rt.sendPackets(p, []protocol.Packet{pkt})
				}
				target, err := rt.resolveTarget(args.Target)
				if err != nil {
					return err
				}
				child := ref.WidgetID & 0xffff
				var pkt protocol.Packet
				if _, isPlayer := targetPlayer(target); isPlayer {
					pkt = buildSpellOnPlayerPacket(target.GetIndex(), ref.WidgetID, child, ref.ItemID, 0)
				} else {
					pkt = buildSpellOnNpcPacket(target.GetIndex(), ref.WidgetID, child, ref.ItemID, 0)
				}
				return rt.sendPackets(p, []protocol.Packet{pkt})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, ticksOr(args.Ticks, 3))
			return rt.statusOf(args.Player)
		})

	tool(s, "advance_time",
		"Skip a player's timed content forward by `minutes` (farming growth, seedlings, bird houses) instead of waiting. Plugins with timed state opt in through the agent:advance-time event; the result lists which ones moved.",
		schemaObject(map[string]any{
			"player":  playerSchema(),
			"minutes": schemaInt("Minutes to advance (1-10080)", intPtr(1), intPtr(10080)),
			"ticks":   ticksSchema("Ticks to wait after advancing (default 2)"),
		}, "player", "minutes"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player  string `json:"player"`
				Minutes int    `json:"minutes"`
				Ticks   *int   `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			var handledBy []string
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				req := &farming.AdvanceTimeRequest{
					Player: p,
					Ms:     int64(args.Minutes) * 60000,
				}
				if rt.api != nil {
					rt.api.EmitCustomEvent("agent:advance-time", req)
				}
				handledBy = req.HandledBy
				return nil
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, ticksOr(args.Ticks, 2))
			status, err := rt.statusOf(args.Player)
			if err != nil {
				return nil, err
			}
			if handledBy == nil {
				handledBy = []string{}
			}
			out := map[string]any{"advancedMinutes": args.Minutes, "handledBy": handledBy}
			return mergeStatus(out, status), nil
		})
}

// targetPlayer reports whether a resolved target mobile is a
// player (by world index lookup).
func targetPlayer(m *game.Mobile) (*game.Player, bool) {
	p, ok := rt.seams.World.Players().Get(m.GetIndex())
	if ok && p != nil && &p.Mobile == m {
		return p, true
	}
	return nil, false
}
