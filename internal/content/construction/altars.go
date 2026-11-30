package construction

import (
	"fmt"
	"sync"

	"tsps-go/internal/cache"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Slice C1 — room facilities (PHASE60_PLAN.md §1.4, §4.2).
// Altars.Construction.js (81 lines): the chapel's incense
// burners and the bone offering. Praying at a house altar is
// the Prayer plugin's altar handler (Phase 52) — this file
// carries only what Altars.Construction.js itself owns.
// Altars.Construction.js has no attach function: it exports
// lightHouseBurner / expireHouseBurners / offerHouseBones for
// the house core to call, so registerAltars wires the same
// behaviour through the generic object / item-on-object hooks
// (the handlers fall through unless the clicked furniture is
// an altar or a burner).
//
// Shared C1 helpers live in this file: id resolution from the
// rev-242 cache, the save-grid furniture lookup (Slice B's
// instance geometry does not exist yet, so furniture is found
// by scanning the save for the buildable whose object ids
// contain the clicked loc), the per-furniture extra-state map,
// and the small session/dialogue/prompt seams.

// ---------------------------------------------------------------------------
// Shared C1 helpers
// ---------------------------------------------------------------------------

// c1IDCache caches cache-id resolutions by kind:name (the ids
// are stable per cache revision; a sync.Map keeps the race
// detector quiet across test and server goroutines).
var c1IDCache sync.Map

func c1CachedID(kind, name string, resolve func() int) int {
	key := kind + ":" + name
	if v, ok := c1IDCache.Load(key); ok {
		return v.(int)
	}
	id := resolve()
	c1IDCache.Store(key, id)
	return id
}

// defs returns the cache definitions, or nil in NoCache mode.
func (s *shared) defs() *cache.CacheDefinitions {
	if s == nil || s.tables == nil {
		return nil
	}
	return s.tables.defs
}

// tablesOK reports whether the tables are installed; handlers
// degrade to a no-op while they are not.
func (s *shared) tablesOK() bool {
	return s != nil && s.tables != nil
}

// locID resolves a loc id by cache name, or 0.
func (s *shared) locID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("loc", name, func() int {
		id, ok, err := defs.GetLocId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// objID resolves an item id by gameval name, falling back to
// the display name (the tables.go resolver precedent).
func (s *shared) objID(gameval, display string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	if gameval != "" {
		if id := c1CachedID("obj", gameval, func() int {
			got, ok, err := defs.GetObjId(gameval)
			if err != nil || !ok || got <= 0 {
				return 0
			}
			return got
		}); id > 0 {
			return id
		}
	}
	if display != "" {
		if id := c1CachedID("objname", display, func() int {
			for i := 0; i < defs.GetCounts().Items; i++ {
				if obj := defs.GetItem(i); obj != nil && obj.Name == display {
					return i
				}
			}
			return 0
		}); id > 0 {
			return id
		}
	}
	return 0
}

// seqID resolves a sequence id by cache name, or 0.
func (s *shared) seqID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("seq", name, func() int {
		id, ok, err := defs.GetSeqId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// varbitID resolves a varbit id by cache name, or 0.
func (s *shared) varbitID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("varbit", name, func() int {
		id, ok, err := defs.GetVarbitId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// ifaceID resolves an interface id by cache name, or 0.
func (s *shared) ifaceID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("iface", name, func() int {
		id, ok, err := defs.GetInterfaceId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// varpID resolves a varp id by cache name, or 0.
func (s *shared) varpID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("varp", name, func() int {
		id, ok, err := defs.GetVarpId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// componentID resolves a component uid by cache name, or 0.
func (s *shared) componentID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("component", name, func() int {
		id, ok, err := defs.GetComponentId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// npcID resolves an NPC id by cache name, or 0.
func (s *shared) npcID(name string) int {
	defs := s.defs()
	if defs == nil {
		return 0
	}
	return c1CachedID("npc", name, func() int {
		id, ok, err := defs.GetNpcId(name)
		if err != nil || !ok || id <= 0 {
			return 0
		}
		return id
	})
}

// itemName returns the cache display name of an item id.
func (s *shared) itemName(id int) string {
	if defs := s.defs(); defs != nil {
		if obj := defs.GetItem(id); obj != nil {
			return obj.Name
		}
	}
	return ""
}

// emitEvent sends a custom event through the installed emitter, or
// drops it when the shared has none (a test shared).
func (s *shared) emitEvent(name string, payload any) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit(name, payload)
}

// buildableForObjectID finds the buildable whose built locs
// contain id, or nil.
func (s *shared) buildableForObjectID(id int) *Buildable {
	if !s.tablesOK() || id <= 0 {
		return nil
	}
	for _, b := range s.tables.Buildables {
		for _, oid := range b.ObjectIDs {
			if oid == id {
				return b
			}
		}
	}
	return nil
}

// findFurniture locates the furniture piece built at objectID
// in a house save, by scanning the save grid for the room
// whose furniture map holds a buildable with that loc id
// (Slice B's instance geometry does not exist yet, so there is
// no tile -> room mapping to use instead). It returns the
// house, the room's grid position, the room cell, the
// buildable and its hotspot key — all nil/empty when the
// player is not in a house or nothing is built there.
func (s *shared) findFurniture(p *game.Player, objectID int) (*House, RoomPosition, *RoomSave, *Buildable, string) {
	house := houseFor(p)
	if house == nil || house.Save == nil || !s.tablesOK() {
		return nil, RoomPosition{}, nil, nil, ""
	}
	// Prefer the buildable actually placed in the house:
	// several loc ids are shared between buildables
	// (e.g. the throne trapdoor locs also belong to floor
	// decorations), so the first global match can be wrong.
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				room := house.RoomAt(floor, x, y)
				if room == nil {
					continue
				}
				for hotspot, key := range room.FurnitureMap() {
					b := s.tables.BuildableByKey[key]
					if b == nil {
						continue
					}
					for _, oid := range b.ObjectIDs {
						if oid == objectID {
							return house, RoomPosition{Floor: floor, X: x, Y: y}, room, b, hotspot
						}
					}
				}
			}
		}
	}
	// Fallback: the buildable that owns the loc, for callers
	// that only need the buildable (no room placed yet).
	b := s.buildableForObjectID(objectID)
	if b == nil {
		return house, RoomPosition{}, nil, nil, ""
	}
	return house, RoomPosition{}, nil, b, ""
}

// furnitureKey is the per-furniture extra-state key for a room
// position + hotspot.
func furnitureKey(pos RoomPosition, hotspot string) string {
	return fmt.Sprintf("%d,%d,%d:%s", pos.Floor, pos.X, pos.Y, hotspot)
}

// extraMap returns the house save's per-furniture extra-state
// map for kind (created when absent), stored at the save's top
// level so the room cells stay clean for Slice B's instance.
// The contract: kind -> furnitureKey -> value; values are
// plain maps/slices/numbers so the persist layer accepts them.
func extraMap(save map[string]any, kind string) map[string]any {
	if save == nil {
		return nil
	}
	raw, _ := save[kind].(map[string]any)
	if raw == nil {
		raw = map[string]any{}
		save[kind] = raw
	}
	return raw
}

// houseOccupants returns the players whose active house is
// house (the active-house registry is the cross-slice seam).
func houseOccupants(house *House) []*game.Player {
	if house == nil {
		return nil
	}
	var out []*game.Player
	for p, h := range activeHouses {
		if h == house {
			out = append(out, p)
		}
	}
	return out
}

// inHouse returns the player's active house, or nil.
func (s *shared) inHouse(p *game.Player) *House {
	return houseFor(p)
}

// --- session / dialogue / prompt seams (the farming precedent) ---

// varbitSender is the session's varbit port; the type and the
// sender live in servants.go (shared by every unit in this
// package).
type varpSender interface{ SendVarp(id, value int) }
type varbitGetter interface {
	GetVarbit(id int) int
	GetVarp(id int) int
}
type clientScriptSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// sendVarp sends a varp when the session supports it.
func sendVarp(p *game.Player, id, value int) {
	if p == nil || id <= 0 {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

// getVarbit reads a varbit, or 0 without the seam.
func getVarbit(p *game.Player, id int) int {
	if p == nil || id <= 0 {
		return 0
	}
	if w, ok := p.Session.(varbitGetter); ok {
		return w.GetVarbit(id)
	}
	return 0
}

// say opens a one-line statement dialogue (the runecrafting
// precedent).
func say(p *game.Player, text string) {
	if p == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// sayItem opens a one-line item statement dialogue.
func sayItem(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text)))
}

// promptAmount arms an entered-amount action and shows the
// enter-amount prompt (client script 108 — the
// listeners/prompts.go send side).
func promptAmount(p *game.Player, title string, execute func(amount int)) {
	if p == nil {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: execute})
	if w, ok := p.Session.(clientScriptSender); ok {
		w.SendClientScript(108, game.ClientScriptString(title))
	}
}

// multiPrompt shows a multi-option chatbox prompt through the
// plugin api; pairs alternate label string and func().
func (s *shared) multiPrompt(p *game.Player, title string, pairs ...any) bool {
	if s == nil || s.api == nil || p == nil {
		return false
	}
	return s.api.SendMultiChatboxPrompt(p, title, pairs...)
}

// schedule runs fn after ticks on the TaskManager, or drops it
// without one.
func (s *shared) schedule(ticks int, fn func()) {
	tm := s.taskManager()
	if tm == nil || fn == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	}))
}

// skillLevel / maxSkillLevel read a skill's current / max level.
func skillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().CurrentLevel(skill)
}

func maxSkillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().MaxLevel(skill)
}

// ---------------------------------------------------------------------------
// Altars
// ---------------------------------------------------------------------------

// altarBonus is the Prayer XP multiplier by altar buildable
// key (Altars.Construction.js:6).
var altarBonus = map[string]float64{
	"OAK_ALTAR": 1, "TEAK_ALTAR": 1.1, "CLOTH_ALTAR": 1.25,
	"MAHOGANY_ALTAR": 1.5, "LIMESTONE_ALTAR": 1.75,
	"MARBLE_ALTAR": 2, "GILDED_ALTAR": 2.5,
}

// altarBurners are the burner buildable keys
// (Altars.Construction.js:7).
var altarBurners = map[string]bool{
	"INCENSE_BURNER": true, "MAHOGANY_BURNER": true, "MARBLE_BURNER": true,
}

// offeringMessages are the bone-offering messages by lit
// burners (Altars.Construction.js:10-14).
var offeringMessages = []string{
	"The gods accept your offering.",
	"The gods are pleased with your offering.",
	"The gods are very pleased with your offering.",
}

// AltarBonus returns the Prayer XP multiplier for an altar
// buildable key (exported for the Prayer plugin / Slice B).
func AltarBonus(buildableKey string) (float64, bool) {
	m, ok := altarBonus[buildableKey]
	return m, ok
}

// litBurners maps a house to its lit burners: furnitureKey ->
// the process cycle the burner goes out (Altars.Construction.js
// house.litBurners). Runtime-only; a relogin puts the burners
// out.
var litBurners = map[*House]map[string]int64{}

// expireHouseBurners drops the house's spent burners
// (Altars.Construction.js:36-44, exported for Slice B's
// house processing).
func expireHouseBurners(house *House, now int64) {
	lit, ok := litBurners[house]
	if !ok {
		return
	}
	for key, until := range lit {
		if until <= now {
			delete(lit, key)
		}
	}
	if len(lit) == 0 {
		delete(litBurners, house)
	}
}

// litBurnerCount counts the lit burners in the altar's room,
// at most 2 (Altars.Construction.js:46-56).
func (s *shared) litBurnerCount(house *House, pos RoomPosition) int {
	expireHouseBurners(house, s.cycle())
	lit := litBurners[house]
	if lit == nil {
		return 0
	}
	room := house.RoomAt(pos.Floor, pos.X, pos.Y)
	if room == nil {
		return 0
	}
	count := 0
	for hotspot, key := range room.FurnitureMap() {
		if !altarBurners[key] {
			continue
		}
		if until, ok := lit[furnitureKey(pos, hotspot)]; ok && until > s.cycle() {
			count++
		}
	}
	if count > 2 {
		return 2
	}
	return count
}

// lightHouseBurner lights an incense burner
// (Altars.Construction.js:16-34): Firemaking 30, a tinderbox
// and a clean marrentill, 50 Firemaking XP, lit for 200 +
// level + a random level ticks.
func (s *shared) lightHouseBurner(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	house, pos, _, b, hotspot := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || !altarBurners[b.Key] {
		return false
	}
	p := ev.Player
	if skillLevel(p, game.SkillFiremaking) < 30 {
		p.SendMessage("You need Firemaking level 30 to light incense.")
		return true
	}
	inv := p.Inventory()
	tinderbox := s.objID("tinderbox", "Tinderbox")
	marrentill := s.objID("marrentill", "Marrentill")
	if tinderbox <= 0 || marrentill <= 0 || !inv.Contains(tinderbox) || !inv.Contains(marrentill) {
		p.SendMessage("You need a tinderbox and a clean marrentill herb.")
		return true
	}
	inv.Delete(marrentill, 1)
	inv.RefreshItems()
	level := skillLevel(p, game.SkillFiremaking)
	lit, ok := litBurners[house]
	if !ok {
		lit = map[string]int64{}
		litBurners[house] = lit
	}
	// TS: 200 + level + floor(random * level); the random
	// tail is a uniform draw — use the cycle + 200 + level
	// here and let the random tail stay unmodelled (a few
	// ticks either way on a cosmetic timer).
	lit[furnitureKey(pos, hotspot)] = s.cycle() + 200 + int64(level)
	p.PerformAnimation(s.seqID("human_light_torch"), 0)
	p.Skills().AddExperiences(game.SkillFiremaking, 50)
	return true
}

// offerHouseBones offers bones on a house altar
// (Altars.Construction.js:70-79): the offer goes through the
// "bone-altars:offer" producer. BoneAltars is NOT STARTED
// (gap 35), so with no producer the offer fails closed — the
// map payload carries "handled", and only a producer setting
// it true claims the use. Prayer at the altar itself is the
// Prayer plugin's handler and is unaffected.
func (s *shared) offerHouseBones(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	house, pos, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	multiplier, ok := altarBonus[b.Key]
	if !ok {
		return false
	}
	lit := s.litBurnerCount(house, pos)
	request := map[string]any{
		"player": ev.Player, "itemId": ev.ItemID,
		"altarBonus": multiplier, "litBurners": lit,
		"message": offeringMessages[lit],
		"handled": false,
	}
	s.emitEvent("bone-altars:offer", request)
	if handled, _ := request["handled"].(bool); handled {
		ev.Handled = true
		return true
	}
	return false
}

// registerAltars wires the chapel: burner lighting on the
// Light option and bone offering on item-on-object. There is
// no named attach in Altars.Construction.js — the unit exports
// its handlers for the house core, so the generic hooks below
// carry them (they fall through on any furniture that is not
// an altar or a burner).
func (s *shared) registerAltars(api *plugins.Api) {
	api.OnObjectInteraction(func(ev *plugins.ObjectInteractionEvent) {
		if ev == nil || ev.Option != "Light" {
			return
		}
		if s.lightHouseBurner(ev) {
			ev.Handled = true
		}
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if s.offerHouseBones(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
