package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Decorations.Construction.js (236 lines):
// holiday decorations — plant them in the garden, dig them
// up, rotate them.
//
// Saved per player under DECORATIONS_ATTRIBUTE
// ("construction:holiday-decorations", persisted by Slice A
// as a map): decoration key -> list of {x, y, face}. A
// decoration's tile is stored absolute — without Slice B's
// instance geometry the house origin corner is unknown, so
// drawing is Slice B's (RefreshDecorations, exported below).
// Planting, digging and rotating work on the save; the
// timers (PlantTicks / DigTicks) run as tasks.

// decorationEntry is one planted decoration in the save.
type decorationEntry struct {
	X    int
	Y    int
	Face int
	Key  string
}

// decorationsOf reads a player's planted decorations.
func decorationsOf(p *game.Player) []decorationEntry {
	out := []decorationEntry{}
	raw, _ := p.GetAttribute(DECORATIONS_ATTRIBUTE).(map[string]any)
	for key, v := range raw {
		list, _ := v.([]any)
		for _, entry := range list {
			m, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, decorationEntry{
				X: numInt(m["x"]), Y: numInt(m["y"]),
				Face: numInt(m["face"]), Key: key,
			})
		}
	}
	return out
}

// saveDecorations writes a player's planted decorations.
func saveDecorations(p *game.Player, entries []decorationEntry) {
	byKey := map[string]any{}
	for _, e := range entries {
		list, _ := byKey[e.Key].([]any)
		byKey[e.Key] = append(list, map[string]any{"x": e.X, "y": e.Y, "face": e.Face})
	}
	p.SetAttribute(DECORATIONS_ATTRIBUTE, byKey)
}

// decorationForItem returns the decoration definition for an
// item display name, if it is a holiday decoration item.
func (s *shared) decorationForItem(itemID int) (HolidayDecoration, bool) {
	for _, dec := range holidayDoc.Decorations {
		if s.objID(dec.Item, "") == itemID {
			return dec, true
		}
	}
	return HolidayDecoration{}, false
}

// decorationForLoc returns the decoration definition for a
// loc id, if it is a planted holiday decoration loc.
func (s *shared) decorationForLoc(locID int) (HolidayDecoration, bool) {
	for _, dec := range holidayDoc.Decorations {
		if s.locID(dec.Loc) == locID {
			return dec, true
		}
	}
	return HolidayDecoration{}, false
}

// decorationMessage reads a decoration message, or "".
func decorationMessage(dec HolidayDecoration, key string) string {
	if dec.Messages == nil {
		return ""
	}
	return dec.Messages[key]
}

// plantDecoration plants a holiday decoration
// (Decorations.Construction.js:40-90).
func (s *shared) plantDecoration(ev *plugins.PluginItemActionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	dec, ok := s.decorationForItem(ev.ItemID)
	if !ok {
		return false
	}
	p := ev.Player
	house := houseFor(p)
	if house.Owner != p {
		if msg := decorationMessage(dec, "notOwner"); msg != "" {
			p.SendMessage(msg)
		}
		return true
	}
	loc := p.Location()
	if loc.Z != 0 {
		if msg := decorationMessage(dec, "wrongPlace"); msg != "" {
			p.SendMessage(msg)
		}
		return true
	}
	entries := decorationsOf(p)
	for _, e := range entries {
		if e.X == loc.X && e.Y == loc.Y {
			if msg := decorationMessage(dec, "noSpace"); msg != "" {
				p.SendMessage(msg)
			}
			return true
		}
	}
	if !p.Inventory().Contains(ev.ItemID) {
		return false
	}
	p.Inventory().Delete(ev.ItemID, 1)
	p.Inventory().RefreshItems()
	entries = append(entries, decorationEntry{X: loc.X, Y: loc.Y, Face: 0, Key: dec.Key})
	saveDecorations(p, entries)
	s.emitEvent("holiday-rewards:used", map[string]any{"player": p, "itemId": ev.ItemID})
	p.PerformAnimation(s.seqID(dec.PlantSeq), 0)
	s.schedule(dec.PlantTicks, func() {
		if houseFor(p) == house {
			if msg := decorationMessage(dec, "planted"); msg != "" {
				p.SendMessage(msg)
			}
		}
	})
	return true
}

// decorationAtTile finds a planted decoration at a tile.
func decorationAtTile(p *game.Player, tile game.Location) (int, decorationEntry, bool) {
	entries := decorationsOf(p)
	for i, e := range entries {
		if e.X == tile.X && e.Y == tile.Y {
			return i, e, true
		}
	}
	return -1, decorationEntry{}, false
}

// digUpDecoration digs a planted decoration up
// (Decorations.Construction.js:92-130).
func (s *shared) digUpDecoration(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	dec, ok := s.decorationForLoc(ev.ObjectID)
	if !ok {
		return false
	}
	house := houseFor(ev.Player)
	p := ev.Player
	if house.Owner != p {
		return false
	}
	i, entry, found := decorationAtTile(p, ev.Location)
	if !found || entry.Key != dec.Key {
		return false
	}
	entries := decorationsOf(p)
	entries = append(entries[:i], entries[i+1:]...)
	saveDecorations(p, entries)
	if itemID := s.objID(dec.Item, ""); itemID > 0 {
		p.Inventory().Adds(itemID, 1)
		p.Inventory().RefreshItems()
	}
	p.PerformAnimation(s.seqID(dec.DigSeq), 0)
	s.schedule(dec.DigTicks, func() {
		if houseFor(p) == house {
			if msg := decorationMessage(dec, "dugUp"); msg != "" {
				p.SendMessage(msg)
			}
		}
	})
	return true
}

// rotateDecoration rotates a planted decoration
// (Decorations.Construction.js:132-160).
func (s *shared) rotateDecoration(ev *plugins.ObjectInteractionEvent, clockwise bool) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	dec, ok := s.decorationForLoc(ev.ObjectID)
	if !ok || !dec.Rotatable {
		return false
	}
	house := houseFor(ev.Player)
	p := ev.Player
	if house.Owner != p {
		return false
	}
	i, entry, found := decorationAtTile(p, ev.Location)
	if !found || entry.Key != dec.Key {
		return false
	}
	entries := decorationsOf(p)
	if clockwise {
		entries[i].Face = (entry.Face + 1) % 4
	} else {
		entries[i].Face = (entry.Face + 3) % 4
	}
	saveDecorations(p, entries)
	return true
}

// RefreshDecorations redraws a house's planted decorations.
// Exported for Slice B's instance rebuild: C1 stores
// absolute tiles + face, and Slice B draws them.
func RefreshDecorations(house *House) {
	_ = house
}

// registerDecorations wires the holiday decorations
// (Decorations.Construction.js attachDecorations:162-236).
func (s *shared) registerDecorations(api *plugins.Api) {
	for _, dec := range holidayDoc.Decorations {
		itemID := s.objID(dec.Item, "")
		if itemID <= 0 {
			continue
		}
		display := s.itemName(itemID)
		if display == "" {
			continue
		}
		api.OnItemActionNamed(display, map[string]plugins.ItemActionHandler{
			"Plant": func(ev *plugins.PluginItemActionEvent) bool { return s.plantDecoration(ev) },
		}, &plugins.ItemActionOptions{})
		locID := s.locID(dec.Loc)
		if locID <= 0 {
			continue
		}
		locName := ""
		if defs := s.defs(); defs != nil {
			if obj := defs.GetObject(locID); obj != nil {
				locName = obj.Name
			}
		}
		if locName == "" {
			continue
		}
		api.OnObjectInteractionNamed(locName, map[string]plugins.ObjectInteractionHandler{
			"Dig-up": func(ev *plugins.ObjectInteractionEvent) bool { return s.digUpDecoration(ev) },
			"Rotate-clockwise": func(ev *plugins.ObjectInteractionEvent) bool {
				return s.rotateDecoration(ev, true)
			},
			"Rotate-anticlockwise": func(ev *plugins.ObjectInteractionEvent) bool {
				return s.rotateDecoration(ev, false)
			},
		})
	}
}
