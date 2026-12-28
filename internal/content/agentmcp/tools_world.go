package agentmcp

// World tools: list_players, observe, plan_route, walk_to,
// interact, npc_option, object_option, ground_item_option,
// inventory_option, use_item, close_interface, chat,
// send_packet, wait_ticks (World.AgentMcp.js).

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

func registerWorldTools(s *Server) {
	tool(s, "list_players", "Online players and where they are.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				out := []map[string]any{}
				for _, p := range rt.seams.World.Players().All() {
					if p == nil {
						continue
					}
					loc := p.Location()
					out = append(out, map[string]any{
						"index": p.GetIndex(), "username": p.GetDisplayName(), "bot": p.IsBot,
						"x": loc.X, "y": loc.Y, "z": loc.Z,
					})
				}
				return out, nil
			})
		})

	tool(s, "observe",
		"Snapshot of a player: position, area, visible world entities (boats/ships), stats, inventory, equipment, nearby NPCs/objects/ground items, game messages and client updates (varbits, varps, interface opens/closes/hides) since the last call. Pass varbits/varps to read their current values, and widgets (packed group << 16 | child) to read the last text sent to each widget.",
		schemaObject(map[string]any{
			"player":  playerSchema(),
			"radius":  schemaInt("Nearby radius in tiles (default 15)", intPtr(1), intPtr(32)),
			"varbits": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}, "maxItems": 50, "description": "Varbit ids to read current values for"},
			"varps":   map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}, "maxItems": 50, "description": "Varp ids to read current values for"},
			"widgets": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}, "maxItems": 100, "description": "Packed widget ids (group << 16 | child) to read last-sent text for"},
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player  string `json:"player"`
				Radius  *int   `json:"radius"`
				Varbits []int  `json:"varbits"`
				Varps   []int  `json:"varps"`
				Widgets []int  `json:"widgets"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			radius := intOr(args.Radius, 15)
			if radius < 1 {
				radius = 1
			}
			if radius > 32 {
				radius = 32
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				loc := p.Location()
				nb := rt.nearby(p, radius)
				skills := map[string]any{}
				levels, maxLevels, xps := p.Skills().Snapshot()
				for i := 0; i < game.SkillCount && i < len(levels); i++ {
					skills[game.SkillName(i)] = map[string]any{
						"level": levels[i], "max": maxLevels[i], "xp": xps[i],
					}
				}
				out := map[string]any{
					"worldTick":       rt.cycle(),
					"x":               loc.X,
					"y":               loc.Y,
					"z":               loc.Z,
					"area":            rt.areaMap(p),
					"worldEntities":   rt.worldEntities(p),
					"hitpoints":       p.Skills().CurrentLevel(game.SkillHitpoints),
					"movementBlocked": movementBlocked(p),
					"runEnergy":       p.GetRunEnergy(),
					"skills":          skills,
					"inventory":       rt.itemsOf(p.Inventory().Items()),
					"equipment":       rt.itemsOf(p.Equipment().Items()),
					"npcs":            nb.npcMaps(),
					"objects":         nb.objMaps(),
					"groundItems":     nb.groundMaps(),
					"messages":        rt.takeMessages(p),
					"client":          rt.drainClient(p),
				}
				if units := p.GetRunEnergyUnits(); units >= 0 {
					out["runEnergyUnits"] = units
				}
				out["weightKg"] = p.GetWeightKg()
				if sess := concreteSession(p); sess != nil {
					if len(args.Varbits) > 0 {
						m := map[string]int{}
						for _, id := range args.Varbits {
							m[fmt.Sprint(id)] = sess.GetVarbit(id)
						}
						out["varbitValues"] = m
					}
					if len(args.Varps) > 0 {
						m := map[string]int{}
						for _, id := range args.Varps {
							m[fmt.Sprint(id)] = sess.GetVarp(id)
						}
						out["varpValues"] = m
					}
				}
				if len(args.Widgets) > 0 {
					m := map[string]any{}
					for _, uid := range args.Widgets {
						if text, ok := rt.widgetText(p, uid); ok {
							m[fmt.Sprint(uid)] = text
						} else {
							m[fmt.Sprint(uid)] = nil
						}
					}
					out["widgetTexts"] = m
				}
				return out, nil
			})
		})

	tool(s, "plan_route",
		"Read-only same-plane walking plan using the existing long-distance collision planner. Returns waypoints and closed door/gate candidates; follow with walk_to and normal object interactions. Door locks, quest requirements, ladders and transports are not solved. Main world only; destination within 319 tiles.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"x":      schemaInt("Destination x", intPtr(0), intPtr(16383)),
			"y":      schemaInt("Destination y", intPtr(0), intPtr(16383)),
			"exact":  schemaBool("Require the exact destination tile (default false)"),
		}, "player", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				X      int    `json:"x"`
				Y      int    `json:"y"`
				Exact  *bool  `json:"exact"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				if p.PrivateArea() != nil {
					return nil, fmt.Errorf("Plan main-world routes outside private areas.")
				}
				from := tileOf(p.Location())
				dest := Tile{X: args.X, Y: args.Y, Z: from.Z}
				if from.Chebyshev(dest) > 319 {
					return nil, fmt.Errorf("Choose an intermediate destination within 319 tiles.")
				}
				exact := boolOr(args.Exact, false)
				goalReach := 2
				if exact {
					goalReach = 0
				}
				doorAt := rt.doorAtFor(p)
				isDoor := func(t Tile) bool { return doorAt(t) != nil }
				plan := planRouteLong(from, dest, rt.clipAt, isDoor, exact, goalReach)
				if plan == nil {
					return map[string]any{
						"result":      "no-route",
						"from":        from,
						"destination": dest,
						"waypoints":   []any{},
					}, nil
				}
				waypoints := []map[string]any{}
				for i, wp := range plan.Waypoints {
					entry := map[string]any{"x": wp.X, "y": wp.Y, "z": wp.Z}
					if wp.Door {
						entry["door"] = true
						doors := rt.doorCandidates(p, wp.Tile)
						prev := from
						if i > 0 {
							prev = plan.Waypoints[i-1].Tile
						}
						doors = append(doors, rt.doorCandidates(p, prev)...)
						entry["doors"] = doors
					}
					waypoints = append(waypoints, entry)
				}
				return map[string]any{
					"result":      "planned",
					"from":        from,
					"destination": dest,
					"tiles":       plan.Tiles,
					"waypoints":   waypoints,
				}, nil
			})
		})

	tool(s, "walk_to",
		"Walk to a world tile (like a minimap click) and wait until the player arrives or gets stuck. run=true forces running. Returns result (arrived/stuck/timeout), position, hitpoints and new game messages.",
		schemaObject(map[string]any{
			"player":   playerSchema(),
			"x":        schemaInt("Destination x", intPtr(0), intPtr(16383)),
			"y":        schemaInt("Destination y", intPtr(0), intPtr(16383)),
			"run":      schemaBool("Force running (default false)"),
			"maxTicks": schemaInt("Ticks to wait (default 50)", intPtr(1), intPtr(50)),
		}, "player", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player   string `json:"player"`
				X        int    `json:"x"`
				Y        int    `json:"y"`
				Run      *bool  `json:"run"`
				MaxTicks *int   `json:"maxTicks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				return rt.sendPackets(p, []protocol.Packet{buildMovePacket(args.X, args.Y, boolOr(args.Run, false), 0)})
			})
			if err != nil {
				return nil, err
			}
			target := Tile{X: args.X, Y: args.Y}
			return rt.settle(args.Player, intOr(args.MaxTicks, 50), &target)
		})

	tool(s, "interact",
		"Click an option on the nearest NPC, object or ground item with this name, then wait until the player is idle (done walking, fighting and skilling) or a dialogue/interface opens. E.g. target \"Guard\" option \"Attack\", \"Tree\"/\"Chop down\", \"Bones\"/\"Take\". Returns what was clicked, result (idle/dialogue/interface/timeout), position, hitpoints, busy reasons and new game messages.",
		schemaObject(map[string]any{
			"player":   playerSchema(),
			"target":   schemaString("Name of the NPC, object or ground item"),
			"option":   schemaString("Menu option to click"),
			"radius":   schemaInt("Search radius (default 15)", intPtr(1), intPtr(32)),
			"maxTicks": schemaInt("Ticks to wait (default 20)", intPtr(1), intPtr(50)),
		}, "player", "target", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player   string `json:"player"`
				Target   string `json:"target"`
				Option   string `json:"option"`
				Radius   *int   `json:"radius"`
				MaxTicks *int   `json:"maxTicks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			clicked, err := valueOnTick(func() (map[string]any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				hit, err := rt.nearest(p, args.Target, args.Option, intOr(args.Radius, 15))
				if err != nil {
					return nil, err
				}
				switch hit.Kind {
				case "npc":
					pkt, _, err := rt.npcClick(hit.NPC, args.Option)
					if err != nil {
						return nil, err
					}
					if err := rt.sendPackets(p, []protocol.Packet{pkt}); err != nil {
						return nil, err
					}
					return map[string]any{"kind": "npc", "name": hit.NPC.Name, "x": hit.NPC.X, "y": hit.NPC.Y}, nil
				case "object":
					action := canonicalOption(hit.Object.Options, args.Option)
					pkt := buildObjectOptionPacket(hit.Object.ID, hit.Object.X, hit.Object.Y, action, 0)
					if err := rt.sendPackets(p, []protocol.Packet{pkt}); err != nil {
						return nil, err
					}
					return map[string]any{"kind": "object", "name": hit.Object.Name, "x": hit.Object.X, "y": hit.Object.Y}, nil
				default:
					pkt := buildGroundItemPacket(hit.Ground.StackID, hit.Ground.X, hit.Ground.Y, hit.Ground.ID, args.Option, 0)
					if err := rt.sendPackets(p, []protocol.Packet{pkt}); err != nil {
						return nil, err
					}
					return map[string]any{"kind": "ground item", "name": hit.Ground.Name, "x": hit.Ground.X, "y": hit.Ground.Y}, nil
				}
			})
			if err != nil {
				return nil, err
			}
			settled, err := rt.settle(args.Player, intOr(args.MaxTicks, 20), nil)
			if err != nil {
				return nil, err
			}
			settled["clicked"] = clicked
			return settled, nil
		})

	tool(s, "npc_option",
		"Click a menu option (e.g. Talk-to, Attack, Pickpocket) on an NPC by its index from observe.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"index":  schemaInt("NPC world index", intPtr(0), nil),
			"option": schemaString("Menu option to click"),
		}, "player", "index", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Index  int    `json:"index"`
				Option string `json:"option"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				n, ok := rt.seams.World.NPCs().Get(args.Index)
				if !ok || n == nil {
					return nil, fmt.Errorf("No NPC at index %d", args.Index)
				}
				entry := rt.buildNPCEntry(p, n)
				pkt, echo, err := rt.npcClick(entry, args.Option)
				if err != nil {
					return nil, err
				}
				return rt.sendOne(p, pkt, echo)
			})
		})

	tool(s, "object_option",
		"Click a menu option (e.g. Chop down, Open, Climb-up) on an object at a tile.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"id":     schemaInt("Object id", intPtr(0), nil),
			"x":      schemaInt("Object x", intPtr(0), intPtr(16383)),
			"y":      schemaInt("Object y", intPtr(0), intPtr(16383)),
			"option": schemaString("Menu option to click"),
		}, "player", "id", "x", "y", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				ID     int    `json:"id"`
				X      int    `json:"x"`
				Y      int    `json:"y"`
				Option string `json:"option"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				pkt := buildObjectOptionPacket(args.ID, args.X, args.Y, args.Option, 0)
				return rt.sendOne(p, pkt, map[string]any{
					"type": "object_option", "id": args.ID, "x": args.X, "y": args.Y, "action": args.Option,
				})
			})
		})

	tool(s, "ground_item_option",
		"Click a menu option (default Take) on a ground item.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"itemId": schemaInt("Ground item id", intPtr(0), nil),
			"x":      schemaInt("Item x", intPtr(0), intPtr(16383)),
			"y":      schemaInt("Item y", intPtr(0), intPtr(16383)),
			"option": schemaString("Menu option to click (default Take)"),
		}, "player", "itemId", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				ItemID int    `json:"itemId"`
				X      int    `json:"x"`
				Y      int    `json:"y"`
				Option string `json:"option"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			option := args.Option
			if option == "" {
				option = "Take"
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				// The high-level packet names a ground stack; find
				// the live stack for this id/tile when one exists.
				var stackID int32
				if gm := rt.seams.GroundItems; gm != nil {
					for _, it := range gm.Items() {
						if it.ItemID == args.ItemID && it.Position.X == args.X && it.Position.Y == args.Y && it.Position.Z == p.Location().Z {
							stackID = int32(it.ID())
							break
						}
					}
				}
				pkt := buildGroundItemPacket(stackID, args.X, args.Y, args.ItemID, option, 0)
				return rt.sendOne(p, pkt, map[string]any{
					"type": "ground_item_action", "itemId": args.ItemID, "x": args.X, "y": args.Y, "option": option,
				})
			})
		})

	tool(s, "inventory_option",
		"Click a menu option (e.g. Eat, Wield, Drop, Bury) on an inventory item, chosen by item name or slot. A subOption picks an entry from the option's submenu (e.g. option \"Empty\" subOption ...).",
		schemaObject(map[string]any{
			"player":    playerSchema(),
			"option":    schemaString("Menu option to click"),
			"item":      schemaString("Inventory item name"),
			"slot":      schemaInt("Inventory slot (0-27)", intPtr(0), intPtr(27)),
			"subOption": schemaString("Submenu entry under the option"),
		}, "player", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player    string `json:"player"`
				Option    string `json:"option"`
				Item      string `json:"item"`
				Slot      *int   `json:"slot"`
				SubOption string `json:"subOption"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				slot := -1
				var item game.Item
				if args.Item != "" {
					slot, item, err = rt.inventorySlot(p, args.Item, -1)
					if err != nil {
						return nil, err
					}
				} else if args.Slot != nil {
					slot = *args.Slot
					items := p.Inventory().Items()
					if slot < 0 || slot >= len(items) || !items[slot].IsValid() {
						return nil, fmt.Errorf("Inventory slot %d is empty", slot)
					}
					item = items[slot]
				} else {
					return nil, fmt.Errorf("item or slot is required")
				}
				if args.SubOption != "" {
					return rt.inventorySubOption(p, slot, item, args.Option, args.SubOption)
				}
				pkt := buildInventoryActionPacket(slot, item.ID(), args.Option)
				return rt.sendOne(p, pkt, map[string]any{
					"type": "inventory_action", "slot": slot, "itemId": item.ID(), "widgetId": 3214, "option": args.Option,
				})
			})
		})

	tool(s, "use_item",
		"Use an inventory item on something, then wait until the player is idle or a dialogue/interface opens. By name: item \"Tinderbox\" with targetItem \"Logs\" (another inventory item) or target \"Fire\" (nearest NPC, object or ground item). Raw form: slot plus on=inventory/npc/loc/ground/player with targetSlot or id (+ x, y).",
		schemaObject(map[string]any{
			"player":     playerSchema(),
			"item":       schemaString("Inventory item name to use"),
			"slot":       schemaInt("Inventory slot of the item to use", intPtr(0), intPtr(27)),
			"targetItem": schemaString("Inventory item name to use it on"),
			"target":     schemaString("Nearest NPC/object/ground item name to use it on"),
			"on":         schemaEnum("Raw target kind", "inventory", "npc", "loc", "ground", "player"),
			"targetSlot": schemaInt("Target inventory slot (on=inventory)", intPtr(0), intPtr(27)),
			"id":         schemaInt("Target id (npc index, object id, ground item id, player index)", intPtr(0), nil),
			"x":          schemaInt("Target x (loc/ground)", intPtr(0), intPtr(16383)),
			"y":          schemaInt("Target y (loc/ground)", intPtr(0), intPtr(16383)),
			"maxTicks":   schemaInt("Ticks to wait (default 20)", intPtr(1), intPtr(50)),
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player     string `json:"player"`
				Item       string `json:"item"`
				Slot       *int   `json:"slot"`
				TargetItem string `json:"targetItem"`
				Target     string `json:"target"`
				On         string `json:"on"`
				TargetSlot *int   `json:"targetSlot"`
				ID         *int   `json:"id"`
				X          *int   `json:"x"`
				Y          *int   `json:"y"`
				MaxTicks   *int   `json:"maxTicks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				slot := -1
				var item game.Item
				if args.Item != "" {
					slot, item, err = rt.inventorySlot(p, args.Item, -1)
					if err != nil {
						return err
					}
				} else if args.Slot != nil {
					slot = *args.Slot
					items := p.Inventory().Items()
					if slot < 0 || slot >= len(items) || !items[slot].IsValid() {
						return fmt.Errorf("Inventory slot %d is empty", slot)
					}
					item = items[slot]
				} else {
					return fmt.Errorf("item or slot is required")
				}
				var target useOnTarget
				switch {
				case args.TargetItem != "":
					ts, tItem, err := rt.inventorySlot(p, args.TargetItem, slot)
					if err != nil {
						return err
					}
					target = useOnTarget{Kind: "inventory", Slot: ts, ItemID: tItem.ID()}
				case args.Target != "":
					hit, err := rt.nearest(p, args.Target, "", 15)
					if err != nil {
						return err
					}
					switch hit.Kind {
					case "npc":
						target = useOnTarget{Kind: "npc", ID: hit.NPC.Index}
					case "object":
						target = useOnTarget{Kind: "loc", ID: hit.Object.ID, HasTile: true, X: hit.Object.X, Y: hit.Object.Y, Level: hit.Object.Z}
					default:
						target = useOnTarget{Kind: "ground", ID: hit.Ground.ID, HasTile: true, X: hit.Ground.X, Y: hit.Ground.Y, Level: hit.Ground.Z}
					}
				case args.On == "inventory":
					if args.TargetSlot == nil {
						return fmt.Errorf("targetSlot is required")
					}
					items := p.Inventory().Items()
					ts := *args.TargetSlot
					if ts < 0 || ts >= len(items) || !items[ts].IsValid() {
						return fmt.Errorf("Inventory slot %d is empty", ts)
					}
					target = useOnTarget{Kind: "inventory", Slot: ts, ItemID: items[ts].ID()}
				case args.On != "":
					if args.ID == nil {
						return fmt.Errorf("id is required")
					}
					target = useOnTarget{Kind: args.On, ID: *args.ID, Level: p.Location().Z}
					if args.X != nil && args.Y != nil {
						target.HasTile = true
						target.X = *args.X
						target.Y = *args.Y
					}
				default:
					return fmt.Errorf("Give targetItem, target, or on")
				}
				pkt := buildInventoryUseOnPacket(slot, item.ID(), target)
				return rt.sendPackets(p, []protocol.Packet{pkt})
			})
			if err != nil {
				return nil, err
			}
			return rt.settle(args.Player, intOr(args.MaxTicks, 20), nil)
		})

	tool(s, "close_interface",
		"Close the open interface or dialogue (bank, shop, ...), like pressing Esc.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				return rt.sendOne(p, buildInterfaceClosePacket(), map[string]any{"type": "interface_close"})
			})
		})

	tool(s, "chat",
		"Say something in public chat. Text starting with :: runs a command (e.g. ::tele 3222 3218, ::item 1351) if the player has the rights.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"text":   schemaString("Chat text (1-200 characters)"),
		}, "player", "text"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Text   string `json:"text"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				pkt := buildChatPacket(args.Text, "public", 0)
				return rt.sendOne(p, pkt, map[string]any{"type": "chat", "text": args.Text, "messageType": "public"})
			})
		})

	tool(s, "send_packet",
		"Escape hatch: send any decoded client message (see ClientMessage in net/protocol/ClientProtocol.ts), e.g. {\"type\":\"dialogue_continue\",\"widgetId\":15138821,\"childIndex\":-1}.",
		schemaObject(map[string]any{
			"player":  playerSchema(),
			"message": map[string]any{"type": "object", "description": "Decoded client message with a string \"type\""},
		}, "player", "message"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player  string         `json:"player"`
				Message map[string]any `json:"message"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			pkt, err := buildMessage(args.Message)
			if err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				return rt.sendOne(p, pkt, args.Message)
			})
		})

	tool(s, "wait_ticks",
		"Wait some game ticks (0.6s each), then return position, hitpoints, busy reasons, any open dialogue/interface and new game messages.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"ticks":  schemaInt("Ticks to wait (default 3)", intPtr(1), intPtr(50)),
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Ticks  *int   `json:"ticks"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if _, err := valueOnTick(func() (bool, error) {
				_, err := rt.findPlayer(args.Player)
				return err == nil, err
			}); err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, intOr(args.Ticks, 3))
			return rt.statusOf(args.Player)
		})
}

func movementBlocked(p *game.Player) bool {
	if mq := p.MovementQueue(); mq != nil {
		return mq.IsMovementBlocked()
	}
	return false
}

// worldEntities builds observe's boat list: boats aboard first,
// then visible boats within 32 tiles of the player's root tile,
// sorted aboard-first then by distance (TS World observe).
func (rt *runtime) worldEntities(p *game.Player) []map[string]any {
	out := []map[string]any{}
	bm := rt.seams.World.BoatManager()
	if bm == nil {
		return out
	}
	here := tileOf(p.Location())
	root := tileOf(bm.RootLocation(&p.Mobile))
	aboard := bm.GetBoatAboard(&p.Mobile)
	type entry struct {
		m      map[string]any
		aboard bool
		dist   int
	}
	var entries []entry
	for _, b := range bm.All() {
		if b == nil {
			continue
		}
		isAboard := aboard != nil && b.EntityIndex == aboard.EntityIndex
		bt := Tile{X: b.TileX(), Y: b.TileY(), Z: b.Level}
		if !isAboard {
			if bt.Z != root.Z || bt.Chebyshev(root) > 32 || !bm.CanSeeBoat(&p.Mobile, b) {
				continue
			}
		}
		owner := ""
		if op, ok := rt.seams.World.Players().Get(b.OwnerPlayerID); ok && op != nil {
			owner = op.GetDisplayName()
		}
		entries = append(entries, entry{
			m: map[string]any{
				"entityIndex": b.EntityIndex,
				"configId":    b.ConfigID,
				"x":           bt.X,
				"y":           bt.Y,
				"z":           bt.Z,
				"sizeX":       b.SizeX,
				"sizeZ":       b.SizeZ,
				"fineX":       b.FineX,
				"fineY":       b.FineY,
				"angle":       b.Angle,
				"heading":     b.Heading,
				"moveMode":    int(b.MoveMode),
				"aboard":      isAboard,
				"owner":       owner,
			},
			aboard: isAboard,
			dist:   bt.Chebyshev(here),
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].aboard != entries[j].aboard {
			return entries[i].aboard
		}
		return entries[i].dist < entries[j].dist
	})
	for _, e := range entries {
		out = append(out, e.m)
	}
	return out
}

// inventorySubOption handles inventory_option's submenu form:
// the option's widget op comes from the cache inventory
// actions, the sub-op index from the cache subops table. The
// native IfButtonSub packet is wire-faithful; sub-op effects
// are unported in Go content (PORT_STATUS gap 53).
func (rt *runtime) inventorySubOption(p *game.Player, slot int, item game.Item, option, subOption string) (any, error) {
	if rt.seams.Defs == nil {
		return nil, fmt.Errorf("Item %d has no inventory option %s", item.ID(), option)
	}
	obj := rt.seams.Defs.GetItem(item.ID())
	if obj == nil {
		return nil, fmt.Errorf("Item %d has no inventory option %s", item.ID(), option)
	}
	opIndex := -1
	for i, a := range obj.InventoryActions {
		if strings.EqualFold(a, option) {
			opIndex = i
			break
		}
	}
	if opIndex < 0 {
		return nil, fmt.Errorf("Item %d has no inventory option %s", item.ID(), option)
	}
	widgetOps := []int{2, 3, 4, 6, 7}
	if opIndex >= len(widgetOps) {
		return nil, fmt.Errorf("Item %d has no inventory option %s", item.ID(), option)
	}
	var subs []string
	subIndex := -1
	if opIndex < len(obj.Subops) {
		for i, sp := range obj.Subops[opIndex] {
			if sp == nil {
				continue
			}
			subs = append(subs, *sp)
			if strings.EqualFold(*sp, subOption) {
				subIndex = i
			}
		}
	}
	if subIndex < 0 {
		return nil, fmt.Errorf("%s has no submenu entry %s (has: %s)", option, subOption, strings.Join(subs, ", "))
	}
	pkt := buildWidgetActionSubPacket(149<<16, slot, item.ID(), widgetOps[opIndex], subIndex+1)
	return rt.sendOne(p, pkt, map[string]any{
		"type": "widget_action", "widgetId": 149 << 16, "groupId": 149, "childId": 0,
		"buttonNum": widgetOps[opIndex], "subOpId": subIndex + 1, "slot": slot, "itemId": item.ID(),
	})
}
