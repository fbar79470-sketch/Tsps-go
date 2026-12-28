package agentmcp

// Dialogue tools: dialogue, dialogue_continue,
// dialogue_choose, dialogue_amount (Dialogue.AgentMcp.js).

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// readDialogue is the TS readDialogue shape. Tick only.
func (rt *runtime) readDialogue(p *game.Player) map[string]any {
	if rt.seams.Prompts != nil {
		if title, options, ok := rt.seams.Prompts.GetPending(p); ok {
			return map[string]any{"kind": "options", "title": title, "options": options}
		}
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return nil
	}
	cur := dm.GetCurrent()
	if cur == nil {
		return nil
	}
	switch d := cur.(type) {
	case *game.NpcDialogue:
		speaker := ""
		if def := rt.npcDefFor(p, d.GetNpcID()); def != nil {
			speaker = strings.ReplaceAll(def.Name(), "_", " ")
		}
		return map[string]any{"kind": "npc", "speaker": speaker, "text": d.GetText()}
	case *game.PlayerDialogue:
		return map[string]any{"kind": "player", "speaker": p.GetDisplayName(), "text": d.GetText()}
	case *game.OptionDialogue:
		out := map[string]any{"kind": "options", "options": d.GetOptions()}
		if title := d.GetTitle(); title != "" {
			out["title"] = title
		}
		return out
	case *game.ItemStatementDialogue:
		return map[string]any{"kind": "item", "item": rt.itemName(d.GetItemID()), "text": d.GetText()}
	case *game.DoubleItemStatementDialogue:
		a, b := d.GetItemIDs()
		return map[string]any{"kind": "item", "item": rt.itemName(a) + " and " + rt.itemName(b), "text": d.GetText()}
	case *game.StatementDialogue:
		return map[string]any{"kind": "statement", "text": d.GetText()}
	case *game.ActionDialogue:
		return map[string]any{"kind": "other"}
	case *game.EndDialogue:
		return nil
	default:
		return map[string]any{"kind": "other"}
	}
}

func (rt *runtime) dialogueOptions(p *game.Player) (title string, options []string, ok bool) {
	d := rt.readDialogue(p)
	if d == nil || d["kind"] != "options" {
		return "", nil, false
	}
	opts, _ := d["options"].([]string)
	title, _ = d["title"].(string)
	return title, opts, true
}

func registerDialogueTools(s *Server) {
	tool(s, "dialogue",
		"Read the open dialogue: kind (npc/player/statement/item/options), speaker, text, and options to pick from. Returns null when no dialogue is open. Internal timed actions return kind=other; wait_ticks instead of continuing them.",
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
				return rt.readDialogue(p), nil
			})
		})

	tool(s, "dialogue_continue",
		"Click to continue the open dialogue (\"Click here to continue\"), then return the next dialogue (null if it ended) and player status.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				d := rt.readDialogue(p)
				if d == nil {
					return fmt.Errorf("No dialogue is open")
				}
				if d["kind"] == "options" {
					opts, _ := d["options"].([]string)
					return fmt.Errorf("Pick an option with dialogue_choose: %s", strings.Join(opts, " | "))
				}
				if d["kind"] == "other" {
					return fmt.Errorf("An automatic dialogue action is running; wait with wait_ticks.")
				}
				group := 0
				if sess := concreteSession(p); sess != nil {
					group = sess.GetChatboxGroupId()
				}
				pkt := buildDialogueContinuePacket(group<<16, -1)
				return rt.sendPackets(p, []protocol.Packet{pkt})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			return rt.dialogueAndStatus(args.Player, nil)
		})

	tool(s, "dialogue_choose",
		"Pick an option in the open options dialogue by its text (exact or partial, e.g. \"Yes\") or its 1-based number, then return the next dialogue and player status.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"option": map[string]any{"description": "Option text or 1-based number", "oneOf": []any{
				map[string]any{"type": "string"},
				map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
			}},
		}, "player", "option"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string          `json:"player"`
				Option json.RawMessage `json:"option"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			var optionText string
			var optionNum int
			isNum := false
			if err := json.Unmarshal(args.Option, &optionNum); err == nil {
				isNum = true
			} else if err := json.Unmarshal(args.Option, &optionText); err != nil {
				return nil, fmt.Errorf("option must be text or a 1-based number")
			}
			chose := ""
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if rt.readDialogue(p) == nil {
					return fmt.Errorf("No dialogue is open")
				}
				_, options, ok := rt.dialogueOptions(p)
				if !ok {
					return fmt.Errorf("This dialogue has no options; use dialogue_continue")
				}
				index := -1
				if isNum {
					index = optionNum - 1
				} else {
					for i, o := range options {
						if strings.EqualFold(o, optionText) {
							index = i
							break
						}
					}
					if index < 0 {
						for i, o := range options {
							if strings.Contains(strings.ToLower(o), strings.ToLower(optionText)) {
								index = i
								break
							}
						}
					}
				}
				if index < 0 || index >= len(options) {
					return fmt.Errorf("No option %q; options: %s", optionText, strings.Join(options, " | "))
				}
				chose = options[index]
				promptPending := false
				if rt.seams.Prompts != nil {
					_, _, promptPending = rt.seams.Prompts.GetPending(p)
				}
				group := 0
				if sess := concreteSession(p); sess != nil {
					group = sess.GetChatboxGroupId()
				}
				var pkt protocol.Packet
				if promptPending || group == 219 {
					pkt = buildDialogueContinuePacket((219<<16)|1, index+1)
				} else {
					pkt = buildWidgetActionPacket(widgetActionInput{
						WidgetID: group << 16, GroupID: group, ChildID: 0,
						ButtonNum: index + 1, Slot: -1, ItemID: -1,
					})
				}
				return rt.sendPackets(p, []protocol.Packet{pkt})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			return rt.dialogueAndStatus(args.Player, map[string]any{"chose": chose})
		})

	tool(s, "dialogue_amount",
		"Answer the open enter-amount prompt with a number (the native resume_countdialog).",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"amount": schemaInt("Amount to enter", intPtr(0), nil),
		}, "player", "amount"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Amount int    `json:"amount"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if p.GetEnteredAmountAction() == nil {
					return fmt.Errorf("No enter-amount prompt is open")
				}
				return rt.sendPackets(p, []protocol.Packet{buildDialogueAmountPacket(args.Amount)})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			return rt.dialogueAndStatus(args.Player, map[string]any{"amount": args.Amount})
		})
}

// dialogueAndStatus returns {dialogue: next, ...status} plus
// any extra fields (chose/amount).
func (rt *runtime) dialogueAndStatus(username string, extra map[string]any) (map[string]any, error) {
	return valueOnTick(func() (map[string]any, error) {
		p, err := rt.findPlayer(username)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"dialogue": rt.readDialogue(p)}
		for k, v := range extra {
			out[k] = v
		}
		return mergeStatus(out, rt.statusMap(p)), nil
	})
}
