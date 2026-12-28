package interfaces

import (
	"encoding/json"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DestroyItem (DestroyItem.plugin.js).

type destroyPending struct {
	kind    string
	itemID  int
	amount  int
	slot    int
	tab     int
	item    game.Item
	confirm func(*game.Player, game.Item)
}

var pendingDestroys = map[*game.Player]*destroyPending{}

var destroyNotes struct {
	Items map[string]json.RawMessage `json:"items"`
}
var destroyNotesOK = decodeData(destroyNotesJSON, &destroyNotes)
var destroyNotesByID map[int][2]string

func destroyNoteFor(itemID int) (question, note string, ok bool) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if destroyNotesByID == nil && destroyNotesOK && shared.defs != nil {
		destroyNotesByID = map[int][2]string{}
		for name, raw := range destroyNotes.Items {
			id, found, err := shared.defs.GetObjId(name)
			if err != nil || !found {
				continue
			}
			var text string
			if json.Unmarshal(raw, &text) == nil {
				destroyNotesByID[id] = [2]string{"", text}
				continue
			}
			var entry struct {
				Question string `json:"question"`
				Note     string `json:"note"`
			}
			if json.Unmarshal(raw, &entry) == nil {
				destroyNotesByID[id] = [2]string{entry.Question, entry.Note}
			}
		}
	}
	entry, ok := destroyNotesByID[itemID]
	return entry[0], entry[1], ok
}

type chatboxOwnerSender interface {
	WithChatboxOwner(owner any, present func())
	CloseChatboxFor(owner any) bool
}

func destroyPresent(p *game.Player, item game.Item, pending *destroyPending, owner any) {
	question, warning := "Are you sure you want to destroy this item?",
		"This item will be destroyed permanently."
	if ownQuestion, ownNote, ok := destroyNoteFor(item.ID()); ok {
		if ownQuestion != "" {
			question = ownQuestion
		}
		if ownNote != "" {
			warning = ownNote
		}
	}
	prompt := map[string]any{
		"player": p, "item": item, "itemId": item.ID(),
		"question": question, "warning": warning,
	}
	shared.emit("destroy-item:prompt", prompt)
	if text, ok := prompt["question"].(string); ok {
		question = text
	}
	if text, ok := prompt["warning"].(string); ok {
		warning = text
	}
	shared.mu.Lock()
	pendingDestroys[p] = pending
	shared.mu.Unlock()
	p.SetAttribute("destroy-item:pending", item.ID())
	s := senderOf(p)
	if s == nil {
		return
	}
	show := func() {
		s.SendChatboxInterface(584, false)
		s.SendClientScript(814,
			game.ClientScriptInt(item.ID()), game.ClientScriptInt(item.Amount()),
			game.ClientScriptString(question), game.ClientScriptString(warning))
	}
	if owner != nil {
		if owned, ok := p.Session.(chatboxOwnerSender); ok {
			owned.WithChatboxOwner(owner, show)
			return
		}
	}
	show()
}

func destroyClose(p *game.Player) {
	shared.mu.Lock()
	delete(pendingDestroys, p)
	shared.mu.Unlock()
	if s := senderOf(p); s != nil {
		s.SendInterfaceRemoval()
	}
}

func destroyCloseBankPrompt(p *game.Player, pending *destroyPending) bool {
	owned := false
	if sender, ok := p.Session.(chatboxOwnerSender); ok {
		owned = sender.CloseChatboxFor(pending)
	}
	shared.mu.Lock()
	delete(pendingDestroys, p)
	shared.mu.Unlock()
	return owned
}

func destroyAllowed(p *game.Player, item game.Item, source string) bool {
	request := map[string]any{
		"player": p, "item": item, "itemId": item.ID(),
		"source": source, "allowed": true, "message": nil,
	}
	shared.emit("destroy-item:allowed", request)
	if request["allowed"] != false {
		return true
	}
	if message, ok := request["message"].(string); ok && message != "" {
		p.SendMessage(message)
	}
	return false
}

func pendingDestroyOf(p *game.Player) *destroyPending {
	shared.mu.Lock()
	pending := pendingDestroys[p]
	shared.mu.Unlock()
	if pending == nil {
		return nil
	}
	if value, _ := attrInt(p.GetAttribute("destroy-item:pending")); value != pending.itemID {
		return nil
	}
	if s := senderOf(p); s == nil || !s.IsChatboxInterface(584) {
		return nil
	}
	return pending
}

// DestroyItemPlugin is DestroyItem.plugin.js.
var DestroyItemPlugin = plugins.Plugin{
	Name:        "DestroyItem",
	Description: "The destroy-item confirmation and its 1/Y and 2/N keys, with the destroy sound and each item's own warning; other options (Uncharge, Dismantle) can ask on it too.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnItemDropPolicy(func(event *plugins.ItemDropEvent) {
			p := event.Player
			if event.Item.IsPresetItem() {
				if inventory := p.Inventory(); inventory != nil {
					inventory.DeleteAtSlot(event.Slot, event.Item.Amount(), true)
				}
				event.Handled = true
				return
			}
			if event.Item.IsDropable(p.ItemDefinitions()) {
				return
			}
			if pending := pendingDestroyOf(p); pending != nil &&
				pending.kind == "inventory" && pending.itemID == event.ItemID {
				return
			}
			destroyPresent(p, event.Item, &destroyPending{
				kind: "inventory", itemID: event.Item.ID(),
				amount: event.Item.Amount(), slot: event.Slot,
			}, nil)
			event.Handled = true
		})
		api.OnCustomEvent("bank:incinerate", func(payload any) {
			event, ok := payload.(*game.BankIncinerateEvent)
			if !ok || event.Item.Amount() <= 0 {
				return
			}
			p := event.Player
			if !destroyAllowed(p, event.Item, "bank") {
				return
			}
			pending := &destroyPending{
				kind: "bank", itemID: event.Item.ID(), amount: event.Item.Amount(),
				tab: event.Tab, slot: event.Slot, item: event.Item.Clone(),
			}
			destroyPresent(p, event.Item, pending, pending)
		})
		api.OnCustomEvent("destroy-item:confirm", func(payload any) {
			m := payloadMap(payload)
			if m == nil {
				return
			}
			p := payloadPlayer(payload)
			item, _ := m["item"].(game.Item)
			slot, _ := attrInt(m["slot"])
			if p == nil || p.Inventory() == nil {
				return
			}
			if current := p.Inventory().ItemAt(slot); !current.Equals(item) {
				return
			}
			if s := senderOf(p); s != nil {
				s.SendInterfaceRemoval()
			}
			confirm, _ := m["confirm"].(func(*game.Player, game.Item))
			shared.mu.Lock()
			pendingDestroys[p] = &destroyPending{
				kind: "confirm", itemID: item.ID(), item: item, slot: slot, confirm: confirm,
			}
			shared.mu.Unlock()
			p.SetAttribute("destroy-item:pending", item.ID())
			question, _ := m["question"].(string)
			note, _ := m["note"].(string)
			if s := senderOf(p); s != nil {
				s.SendChatboxInterface(584, false)
				s.SendClientScript(814,
					game.ClientScriptInt(item.ID()), game.ClientScriptInt(item.Amount()),
					game.ClientScriptString(question), game.ClientScriptString(note))
			}
			m["opened"] = true
		})
		api.OnInterfaceActionButton([]int{584 << 16},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				action := event.Action
				if action != 0 && action != 1 {
					return false
				}
				pending := pendingDestroyOf(p)
				if pending == nil {
					return false
				}
				if action == 0 {
					if pending.kind == "bank" {
						destroyCloseBankPrompt(p, pending)
					} else {
						destroyClose(p)
					}
					return true
				}
				switch pending.kind {
				case "confirm":
					destroyClose(p)
					if inventory := p.Inventory(); inventory != nil {
						if item := inventory.ItemAt(pending.slot); item.Equals(pending.item) &&
							item.ID() == pending.itemID && pending.confirm != nil {
							pending.confirm(p, item)
						}
					}
					return true
				case "bank":
					if !destroyCloseBankPrompt(p, pending) {
						return true
					}
					if !game.BankIsOpen(p) {
						return true
					}
					bank := p.Bank(pending.tab)
					if bank == nil {
						return true
					}
					item := bank.ItemAt(pending.slot)
					if !item.Equals(pending.item) {
						return true
					}
					if !destroyAllowed(p, item, "bank") {
						return true
					}
					discarded := item.Clone()
					bank.DeleteAtSlot(pending.slot, pending.amount, true)
					if current := bank.ItemAt(pending.slot); current.ID() == pending.itemID &&
						current.Amount() >= pending.amount {
						return true
					}
					if s := senderOf(p); s != nil {
						s.SendSound(159, 100, 0)
					}
					api.EmitCustomEvent(game.ItemDiscardedEventName, &game.ItemDiscardedEvent{
						Player: p, Item: discarded,
					})
					api.EmitCustomEvent("destroy-item:destroyed", map[string]any{
						"player": p, "itemId": pending.itemID, "amount": pending.amount,
					})
					api.EmitCustomEvent("persistence:save", map[string]any{
						"player": p, "reason": "bank-incinerate",
					})
					return true
				}
				inventory := p.Inventory()
				if inventory == nil {
					destroyClose(p)
					return true
				}
				item := inventory.ItemAt(pending.slot)
				if item.ID() != pending.itemID {
					destroyClose(p)
					return true
				}
				dropEvent := &game.ItemDropPolicyRequest{
					Player: p, InterfaceID: 584, Item: item,
					ItemID: pending.itemID, Slot: pending.slot,
				}
				amount := item.Amount()
				api.EmitItemDropPolicy(dropEvent)
				if !dropEvent.Handled {
					discarded := item.Clone()
					inventory.DeleteAtSlot(pending.slot, pending.amount, true)
					api.EmitCustomEvent(game.ItemDiscardedEventName, &game.ItemDiscardedEvent{
						Player: p, Item: discarded,
					})
					api.EmitCustomEvent("destroy-item:destroyed", map[string]any{
						"player": p, "itemId": pending.itemID, "amount": pending.amount,
					})
				}
				remaining := inventory.ItemAt(pending.slot)
				if remaining.ID() != pending.itemID || remaining.Amount() < amount {
					if s := senderOf(p); s != nil {
						s.SendSound(2381, 100, 0)
					}
				}
				destroyClose(p)
				return true
			})
	},
}
