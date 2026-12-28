package construction

import (
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — CapeHanger.Construction.js (165 lines): the
// skill hall cape hanger — mount capes.
//
// The hanger shows the skillcape's own teleport, perks,
// spellbook, commune and search from skillcape:operate, and
// the mythical cape's Myths' Guild teleport. Capes are
// identified by the mounted loc's cache name (poh_mounted_*)
// and mounted by their plain cape + hood pair. Untrimmed
// capes trim themselves when the owner has two or more 99s
// (the skillcape:trimmed-check producer is unported, so the
// count is read from the owner's own max levels). There is
// no capeDoc in Slice A; the mapping below is transcribed
// from the TS file (CapeHanger.Construction.js:16-27).

// capeHangerLoc is the blank cape stand's loc gameval name
// (CapeHanger.Construction.js:8).
const capeHangerLoc = "poh_mounted_capestand_blank"

// mountedCape is one mounted cape's loc.
type mountedCape struct {
	loc  string
	cape int
	hood int
}

// mountedCapes caches the mounted-cape locs, built from the
// cache loc names (CapeHanger.Construction.js:16-27).
// trimmed maps an untrimmed cape id to its trimmed form:
// poh_mounted_<x>_cape -> poh_mounted_<x>_cape_trim are
// consecutive loc ids with the same hood (CapeHanger
// .Construction.js:30-35).
var mountedCapes struct {
	sync.Mutex
	loaded  bool
	byLoc   map[int]*mountedCape
	byCape  map[int]*mountedCape
	byHood  map[int]*mountedCape
	trimmed map[int]int
}

// capeIDOf resolves a cape / hood item id by gameval name.
func (s *shared) capeIDOf(name string) int {
	return s.objID(name, "")
}

// mountedCapesFor builds the mounted-cape map
// (CapeHanger.Construction.js:16-27).
func (s *shared) mountedCapesFor() map[int]*mountedCape {
	mountedCapes.Lock()
	defer mountedCapes.Unlock()
	if mountedCapes.loaded {
		return mountedCapes.byLoc
	}
	mountedCapes.loaded = true
	mountedCapes.byLoc = map[int]*mountedCape{}
	mountedCapes.byCape = map[int]*mountedCape{}
	mountedCapes.byHood = map[int]*mountedCape{}
	defs := s.defs()
	if defs == nil {
		return mountedCapes.byLoc
	}
	names, _ := defs.GetLocNames()
	for _, name := range names {
		if !strings.HasPrefix(name, "poh_mounted_") || name == capeHangerLoc {
			continue
		}
		loc, ok, _ := defs.GetLocId(name)
		if !ok || loc <= 0 {
			continue
		}
		cape, hood := capePairFor(s, name)
		if cape <= 0 {
			continue
		}
		entry := &mountedCape{loc: name, cape: cape, hood: hood}
		mountedCapes.byLoc[loc] = entry
		mountedCapes.byCape[cape] = entry
		mountedCapes.byHood[hood] = entry
	}
	// Consecutive <x>_cape / <x>_cape_trim locs with the
	// same hood name the trimmed form (CapeHanger
	// .Construction.js:30-35).
	mountedCapes.trimmed = map[int]int{}
	for loc, entry := range mountedCapes.byLoc {
		if next, ok := mountedCapes.byLoc[loc+1]; ok && entry.hood > 0 && next.hood == entry.hood && next.cape != entry.cape {
			mountedCapes.trimmed[entry.cape] = next.cape
		}
	}
	return mountedCapes.byLoc
}

// c1MaxCapeRe / c1SkillCapeRe parse a mounted loc suffix
// (CapeHanger.Construction.js:16-27): max_cape[_<variant>]
// and <skill>_cape[_trim].
var (
	c1MaxCapeRe   = regexp.MustCompile(`^max_cape(?:_(.+))?$`)
	c1SkillCapeRe = regexp.MustCompile(`^([a-z]+)_cape(_trim)?$`)
)

// capePairFor returns a mounted loc's cape + hood item ids
// (CapeHanger.Construction.js:28-58). A hood of -1 means
// the cape has no hood (plain capes, or an unresolvable
// hood gameval — TS keeps those as cape-only entries).
func capePairFor(s *shared, loc string) (cape, hood int) {
	name := strings.TrimPrefix(loc, "poh_mounted_")
	switch name {
	case "fire_cape":
		return s.capeIDOf("tzhaar_cape_fire"), -1
	case "infernal_cape":
		return s.capeIDOf("infernal_cape"), -1
	case "championscape":
		return s.capeIDOf("champion_cape"), -1
	case "mythicalcape":
		return s.capeIDOf("mythical_cape"), -1
	}
	if m := c1MaxCapeRe.FindStringSubmatch(name); m != nil {
		variant := m[1]
		switch variant {
		case "fire":
			variant = "firecape"
		case "ava":
			variant = "anma"
		}
		suffix := ""
		if variant != "" {
			suffix = "_" + variant
		}
		cape = s.capeIDOf("skillcape_max" + suffix)
		if cape <= 0 {
			return 0, -1
		}
		if h := s.capeIDOf("skillcape_max_hood" + suffix); h > 0 {
			return cape, h
		}
		return cape, -1
	}
	if m := c1SkillCapeRe.FindStringSubmatch(name); m != nil {
		skill, trim := m[1], m[2]
		if skill == "music" {
			capeName := "music_cape"
			if trim != "" {
				capeName = "music_cape_trimmed"
			}
			cape = s.capeIDOf(capeName)
			if cape <= 0 {
				return 0, -1
			}
			if h := s.capeIDOf("music_cape_hood"); h > 0 {
				return cape, h
			}
			return cape, -1
		}
		switch skill {
		case "ranged":
			skill = "ranging"
		case "diary":
			skill = "ad"
		case "quest":
			skill = "qp"
		}
		base := "skillcape_" + skill
		capeName := base
		if trim != "" {
			capeName = base + "_trimmed"
		}
		cape = s.capeIDOf(capeName)
		if cape <= 0 {
			return 0, -1
		}
		if h := s.capeIDOf(base + "_hood"); h > 0 {
			return cape, h
		}
		return cape, -1
	}
	return 0, -1
}

// capeOf returns the mounted cape for an event, when the
// player is in a house (CapeHanger.Construction.js:60-62).
func (s *shared) capeOf(ev *plugins.ObjectInteractionEvent) *mountedCape {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil
	}
	return s.mountedCapesFor()[ev.ObjectID]
}

// count99s counts the player's 99 max levels
// (CapeHanger.Construction.js:92-93).
func count99s(p *game.Player) int {
	count := 0
	for skill := 0; skill < 23; skill++ {
		if maxSkillLevel(p, skill) >= 99 {
			count++
		}
	}
	return count
}

// mountCape mounts a cape on the hanger: an item-on-object
// use on the blank stand or a mounted cape loc
// (CapeHanger.Construction.js:87-103). The used item is the
// cape or its hood; the plain (non-preset) copy is mounted,
// since Go has no preset-item tracking.
func (s *shared) mountCape(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil {
		return false
	}
	// TS attach: only the blank stand or a mounted cape loc.
	if ev.ObjectID != s.locID(capeHangerLoc) && s.mountedCapesFor()[ev.ObjectID] == nil {
		return false
	}
	p := ev.Player
	house, pos, hotspot := s.hangerFurniture(p, ev.ObjectID)
	if house == nil {
		return false
	}
	entry := s.capeEntryForItem(ev.ItemID)
	if entry == nil {
		p.SendMessage("You can't display that here.")
		return true
	}
	if _, ok := s.mountedCapeIDs(house, pos, hotspot); ok {
		p.SendMessage("There's something there already.")
		return true
	}
	if house.Owner != p {
		p.SendMessage("You can only do that in your own house.")
		return true
	}
	// Resolve the cape: the used item names it, or (hood
	// used) a carried cape with that hood.
	capeID := 0
	if entry.cape == ev.ItemID {
		capeID = entry.cape
	} else {
		for _, c := range s.mountedCapesFor() {
			if c.hood == ev.ItemID && p.Inventory().Contains(c.cape) {
				capeID = c.cape
				break
			}
		}
	}
	if capeID <= 0 || !p.Inventory().Contains(capeID) {
		p.SendMessage("You need both the cape and the hood for display.")
		return true
	}
	hoodID := -1
	if e := s.capeEntryForItem(capeID); e != nil {
		hoodID = e.hood
	}
	if hoodID > 0 && !p.Inventory().Contains(hoodID) {
		p.SendMessage("You need both the cape and the hood for display.")
		return true
	}
	p.Inventory().Delete(capeID, 1)
	if hoodID > 0 {
		p.Inventory().Delete(hoodID, 1)
	}
	p.Inventory().RefreshItems()
	extraMap(house.Save, "c1-cape")[furnitureKey(pos, hotspot)] = []any{capeID, hoodID}
	p.PerformAnimation(s.seqID("human_pickuptable"), 0)
	if hoodID > 0 {
		p.SendMessage("You mount your cape and hood for display.")
	} else {
		p.SendMessage("You mount your cape for display.")
	}
	return true
}

// takeCape takes a mounted cape off the hanger
// (CapeHanger.Construction.js:105-115). The cape handed
// back is the shown cape: trimmed when the owner has two
// or more 99s.
func (s *shared) takeCape(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || s.capeOf(ev) == nil {
		return false
	}
	p := ev.Player
	house, pos, hotspot := s.hangerFurniture(p, ev.ObjectID)
	if house == nil {
		return false
	}
	ids, ok := s.mountedCapeIDs(house, pos, hotspot)
	if !ok {
		return false
	}
	if house.Owner != p {
		p.SendMessage("You can only do that in your own house.")
		return true
	}
	capeID := numInt(ids[0])
	hoodID := -1
	if len(ids) > 1 {
		hoodID = numInt(ids[1])
	}
	need := 1
	if hoodID > 0 {
		need = 2
	}
	if p.Inventory().GetFreeSlots() < need {
		if need == 2 {
			p.SendMessage("You don't have space to take the cape and hood.")
		} else {
			p.SendMessage("You don't have space to take the cape.")
		}
		return true
	}
	p.Inventory().Adds(s.ShownCape(house, capeID), 1)
	if hoodID > 0 {
		p.Inventory().Adds(hoodID, 1)
	}
	p.Inventory().RefreshItems()
	delete(extraMap(house.Save, "c1-cape"), furnitureKey(pos, hotspot))
	p.PerformAnimation(s.seqID("human_pickuptable"), 0)
	p.SendMessage("You remove your cape from the hanger.")
	return true
}

// admireCape admires a mounted cape
// (CapeHanger.Construction.js:117-119). No message in TS:
// just the animation, and only when a cape is mounted.
func (s *shared) admireCape(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || s.capeOf(ev) == nil {
		return false
	}
	house, pos, hotspot := s.hangerFurniture(ev.Player, ev.ObjectID)
	if house == nil {
		return false
	}
	if _, ok := s.mountedCapeIDs(house, pos, hotspot); !ok {
		return false
	}
	ev.Player.PerformAnimation(s.seqID("castlewars_pray_start"), 0)
	return true
}

// operateCape forwards a mounted cape's option to the
// skillcape plugin (CapeHanger.Construction.js:121-130).
func (s *shared) operateCape(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || s.capeOf(ev) == nil {
		return false
	}
	p := ev.Player
	house, pos, hotspot := s.hangerFurniture(p, ev.ObjectID)
	if house == nil {
		return false
	}
	ids, ok := s.mountedCapeIDs(house, pos, hotspot)
	if !ok {
		return false
	}
	if house.Owner != p {
		p.SendMessage("Only the owner of the house can use the cape's powers.")
		return true
	}
	capeID := s.ShownCape(house, numInt(ids[0]))
	option := ev.Option
	if option == "Teleport" && capeID == s.capeIDOf("mythical_cape") {
		s.mountedTeleport(p, mountedMythsGuild, nil)
		return true
	}
	if option == "Perks" {
		option = "Features"
	}
	request := map[string]any{
		"player": p, "itemId": capeID, "option": option,
		"clickType": 1, "handled": false,
	}
	s.emitEvent("skillcape:operate", request)
	if handled, _ := request["handled"].(bool); handled {
		ev.Handled = true
		return true
	}
	p.SendMessage("Nothing interesting happens.")
	return true
}

// hangerFurniture finds the cape-hanger furniture for a
// click on the blank stand or a mounted cape loc
// (CapeHanger.Construction.js hangerAt:62-65): the placed
// furniture must be the CAPE_HANGER buildable. The mounted
// loc is drawn by the instance in place of the stand, so
// the save still holds the stand buildable — fall back to
// it when the clicked loc has no furniture of its own.
func (s *shared) hangerFurniture(p *game.Player, objectID int) (*House, RoomPosition, string) {
	house, pos, _, b, hotspot := s.findFurniture(p, objectID)
	if house != nil && hotspot != "" && b != nil && b.Key == "CAPE_HANGER" {
		return house, pos, hotspot
	}
	if standID := s.locID(capeHangerLoc); standID > 0 && standID != objectID {
		house, pos, _, b, hotspot = s.findFurniture(p, standID)
		if house != nil && hotspot != "" && b != nil && b.Key == "CAPE_HANGER" {
			return house, pos, hotspot
		}
	}
	return nil, RoomPosition{}, ""
}

// mountedCapeIDs returns the mounted cape + hood ids stored
// for a hanger furniture piece, if any.
func (s *shared) mountedCapeIDs(house *House, pos RoomPosition, hotspot string) ([]any, bool) {
	stored := extraMap(house.Save, "c1-cape")[furnitureKey(pos, hotspot)]
	ids, ok := stored.([]any)
	return ids, ok && len(ids) >= 1
}

// capeEntryForItem finds the mounted-cape entry for a cape
// or hood item id.
func (s *shared) capeEntryForItem(itemID int) *mountedCape {
	s.mountedCapesFor()
	mountedCapes.Lock()
	defer mountedCapes.Unlock()
	if e := mountedCapes.byCape[itemID]; e != nil {
		return e
	}
	return mountedCapes.byHood[itemID]
}

// ShownCape returns the cape id the hanger displays for a
// mounted cape: the trimmed form when the house owner has
// two or more 99s (CapeHanger.Construction.js:74-77).
// Exported for Slice B's furniture redraw.
func (s *shared) ShownCape(house *House, capeID int) int {
	if house != nil && house.Owner != nil && count99s(house.Owner) > 1 {
		mountedCapes.Lock()
		trimmed, ok := mountedCapes.trimmed[capeID]
		mountedCapes.Unlock()
		if ok && trimmed > 0 {
			return trimmed
		}
	}
	return capeID
}

// registerCapeHanger wires the cape hanger
// (CapeHanger.Construction.js attachCapeHanger:131-165).
// Named registration matches the object's display name, so
// the loc gameval names are resolved to display names here.
func (s *shared) registerCapeHanger(api *plugins.Api) {
	displayName := func(locName string) string {
		defs := s.defs()
		if defs == nil {
			return ""
		}
		id, ok, _ := defs.GetLocId(locName)
		if !ok || id <= 0 {
			return ""
		}
		if obj := defs.GetObject(id); obj != nil {
			return obj.Name
		}
		return ""
	}
	for _, cape := range s.mountedCapesFor() {
		name := displayName(cape.loc)
		if name == "" {
			continue
		}
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Take":      func(ev *plugins.ObjectInteractionEvent) bool { return s.takeCape(ev) },
			"Admire":    func(ev *plugins.ObjectInteractionEvent) bool { return s.admireCape(ev) },
			"Teleport":  func(ev *plugins.ObjectInteractionEvent) bool { return s.operateCape(ev) },
			"Perks":     func(ev *plugins.ObjectInteractionEvent) bool { return s.operateCape(ev) },
			"Spellbook": func(ev *plugins.ObjectInteractionEvent) bool { return s.operateCape(ev) },
			"Commune":   func(ev *plugins.ObjectInteractionEvent) bool { return s.operateCape(ev) },
			"Search":    func(ev *plugins.ObjectInteractionEvent) bool { return s.operateCape(ev) },
		})
	}
	// Mounting is item-on-object on the blank stand or a
	// mounted cape loc (attachCapeHanger:161-164).
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if ev == nil {
			return
		}
		if ev.ObjectID != s.locID(capeHangerLoc) && s.mountedCapesFor()[ev.ObjectID] == nil {
			return
		}
		ev.Handled = s.mountCape(ev)
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
