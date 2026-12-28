package construction

import (
	"fmt"
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Study.Construction.js (145 lines): telescopes,
// the study's crystal ball (elemental staff switching),
// clocks and the achievement gallery's adventure logs.

// telescopeAccuracy is the shooting-star landing window in
// minutes by telescope buildable key
// (Study.Construction.js:21).
var telescopeAccuracy = map[string]int{
	"WOODEN_TELESCOPE": 24, "TEAK_TELESCOPE": 9, "MAHOGANY_TELESCOPE": 2,
}

// theRegions are the regions the telescope message names
// with "the" (Study.Construction.js:23).
var theRegions = map[string]bool{
	"Kharidian Desert": true, "Wilderness": true,
	"Feldip Hills and the Isle of Souls": true,
	"Fremennik Lands and Lunar Isle":     true, "Kebos Lowlands": true,
}

// studyElements are the staff-switch elements, in menu order
// (Study.Construction.js:50).
var studyElements = []string{"Earth", "Air", "Fire", "Water"}

// studyBallRefusals are the too-low-tier ball refusals
// (Study.Construction.js:61).
var studyBallRefusals = map[int]string{
	1: "That crystal ball can only change ordinary staffs.",
	2: "That sphere can only change ordinary staffs and battlestaffs.",
}

// studyBalls maps a crystal-ball buildable key to its tier
// (Study.Construction.js:60).
var studyBalls = map[string]int{
	"CRYSTAL_BALL": 1, "ELEMENTAL_SPHERE": 2, "CRYSTAL_OF_POWER": 3,
}

// studyStaves are the elemental staff tiers: ordinary (free),
// battlestaff (100 runes), mystic (1,000 runes)
// (Study.Construction.js:51-59). Staff item ids resolve by
// gameval name at first use.
type studyStaffTier struct {
	tier int
	cost int
	ids  map[string]int // element -> staff item id
}

var studyStaffTiers []*studyStaffTier

func (s *shared) studyStaves() []*studyStaffTier {
	if studyStaffTiers != nil {
		return studyStaffTiers
	}
	mk := func(prefix func(element string) string) map[string]int {
		out := map[string]int{}
		for _, element := range studyElements {
			out[element] = s.objID(prefix(strings.ToLower(element)), "")
		}
		return out
	}
	studyStaffTiers = []*studyStaffTier{
		{tier: 1, cost: 0, ids: mk(func(e string) string { return "staff_of_" + e })},
		{tier: 2, cost: 100, ids: mk(func(e string) string { return e + "_battlestaff" })},
		{tier: 3, cost: 1000, ids: mk(func(e string) string { return "mystic_" + e + "_staff" })},
	}
	return studyStaffTiers
}

// studyRuneIDs are the elemental rune item ids
// (Study.Construction.js:59).
func (s *shared) studyRuneID(element string) int {
	return s.runeID(element + "_RUNE")
}

// observe looks through a telescope
// (Study.Construction.js:25-48). The shooting-stars forecast
// is an emit-only map payload: ShootingStars is NOT STARTED,
// so with no producer the forecast stays empty and the
// telescope reports nothing interesting (the fail-closed
// branch — it never crashes and never invents a star).
func (s *shared) observe(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	accuracy, ok := telescopeAccuracy[b.Key]
	if !ok {
		return false
	}
	p := ev.Player
	// Basement check: TS reads the event tile's plane
	// (Study.Construction.js:28-33); the house's basement
	// floor is plane 0.
	if ev.Location.Z == 0 {
		say(p, "Hmm... This telescope doesn't seem to work underground.")
		return true
	}
	forecast := map[string]any{"player": p, "region": nil, "minutes": 0}
	s.emitEvent("shooting-stars:forecast", forecast)
	region, _ := forecast["region"].(string)
	if region == "" {
		say(p, "You look through the telescope, but you don't see anything interesting.")
		return true
	}
	minutes := numInt(forecast["minutes"])
	earliest := minutes - rand.Intn(accuracy+1)
	if earliest < 0 {
		earliest = 0
	}
	name := region
	if theRegions[region] {
		name = "the " + region
	}
	say(p, fmt.Sprintf("You see a shooting star! The star looks like it will land in %s in the next %d to %d minutes.", name, earliest, earliest+accuracy))
	return true
}

// staffOn switches an elemental staff's element on a crystal
// ball (Study.Construction.js:63-76).
func (s *shared) staffOn(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	ballTier, ok := studyBalls[b.Key]
	if !ok {
		return false
	}
	ev.Handled = true
	p := ev.Player
	staff := s.studyStaffOf(ev.ItemID)
	if staff == nil {
		say(p, "Only ordinary elemental staffs, elemental battlestaffs and elemental mystic staffs can be switched using the sphere.")
		return true
	}
	if staff.tier > ballTier {
		say(p, studyBallRefusals[ballTier])
		return true
	}
	pairs := make([]any, 0, len(studyElements)*2)
	for _, element := range studyElements {
		element := element
		pairs = append(pairs, element, func() {
			s.changeStaff(p, ev.ItemID, staff, element)
		})
	}
	s.multiPrompt(p, "Select an element", pairs...)
	return true
}

// studyStaffOf finds the staff tier an item id belongs to.
func (s *shared) studyStaffOf(itemID int) *studyStaffTier {
	for _, tier := range s.studyStaves() {
		for _, id := range tier.ids {
			if id == itemID {
				return tier
			}
		}
	}
	return nil
}

// changeStaff changes a staff to a new element
// (Study.Construction.js:97-115). Only plain runes pay.
func (s *shared) changeStaff(p *game.Player, itemID int, staff *studyStaffTier, element string) {
	into := staff.ids[element]
	if into == itemID || into <= 0 || !p.Inventory().Contains(itemID) {
		return
	}
	runeID := s.studyRuneID(element)
	if staff.cost > 0 {
		// Only plain runes pay (Study.Construction.js:100-104):
		// Go has no preset-item tracking, so the inventory
		// count is the plain count and the preset refusal
		// cannot fire.
		if p.Inventory().GetAmount(runeID) < staff.cost {
			say(p, fmt.Sprintf("You need %d %s runes to change that staff.", staff.cost, strings.ToLower(element)))
			return
		}
		p.Inventory().Delete(runeID, staff.cost)
	}
	inv := p.Inventory()
	// In place when possible: find the used staff's slot and
	// swap its id, else delete one and add the new staff.
	for slot := 0; slot < inv.Capacity(); slot++ {
		if item := inv.ForSlot(slot); item.ID() == itemID {
			inv.SetItem(slot, game.NewItem(into, item.Amount()))
			inv.RefreshItems()
			return
		}
	}
	inv.Delete(itemID, 1)
	inv.Adds(into, 1)
	inv.RefreshItems()
}

// readClock reads a study clock (Study.Construction.js:116-122).
func (s *shared) readClock(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	ev.Player.SendMessage("It's Rune o'clock.")
	return true
}

// adventureLogs are the achievement gallery's log furniture
// names (Study.Construction.js:125).
var adventureLogs = []string{"Mahogany Adventure Log", "Gilded Adventure Log", "Marble adventure log"}

// studyLogs are the adventure-log menu entries
// (Study.Construction.js:124).
var studyLogs = []string{"Slayer log", "Boss log", "Champions log", "Collection log", "Counters"}

// readLog opens an adventure log (Study.Construction.js
// :127-136). Only the collection log exists on this server
// so far; the rest report nothing interesting.
func (s *shared) readLog(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	house := houseFor(ev.Player)
	if house == nil {
		return false
	}
	p := ev.Player
	owner := "you"
	if house.Owner != nil {
		owner = house.Owner.GetDisplayName()
	}
	pairs := make([]any, 0, len(studyLogs)*2)
	for _, log := range studyLogs {
		log := log
		pairs = append(pairs, log, func() {
			if log == "Collection log" {
				s.emitEvent("collection-log:open", map[string]any{"player": p})
			} else {
				p.SendMessage("Nothing interesting happens.")
			}
		})
	}
	s.multiPrompt(p, fmt.Sprintf("The Exploits of %s", owner), pairs...)
	return true
}

// registerStudy wires the telescope, clock, adventure logs
// and the crystal ball (Study.Construction.js
// attachStudy:138-143).
func (s *shared) registerStudy(api *plugins.Api) {
	api.OnObjectInteractionNamed("Telescope", map[string]plugins.ObjectInteractionHandler{
		"Observe": func(ev *plugins.ObjectInteractionEvent) bool { return s.observe(ev) },
	})
	api.OnObjectInteractionNamed("Clock", map[string]plugins.ObjectInteractionHandler{
		"Read": func(ev *plugins.ObjectInteractionEvent) bool { return s.readClock(ev) },
	})
	for _, name := range adventureLogs {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Read": func(ev *plugins.ObjectInteractionEvent) bool { return s.readLog(ev) },
		})
	}
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if s.staffOn(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
