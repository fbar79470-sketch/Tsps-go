package construction

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Kitchen.Construction.js (217 lines): larders,
// shelves, barrels and the spice rack, from kitchen.json
// (kitchenDoc in tables_data.go).
//
// rsprox captures: filling a glass plays poh_barrel_use1,
// then the barrel's pour animation with the glass changing
// two ticks later.

// kitchenMenuSize is the chatbox menu page size
// (Kitchen.Construction.js:12).
const kitchenMenuSize = 5

// kitchenBarrelUse is the glass-fill animation
// (Kitchen.Construction.js:11).
const kitchenBarrelUseSeq = "poh_barrel_use1"

// kitchenSpiceRack is the spice-rack buildable key
// (Kitchen.Construction.js:66).
const kitchenSpiceRack = "SPICE_RACK"

// kitchenMaxStoredDoses is the rack's per-spice cap
// (Kitchen.Construction.js:67).
const kitchenMaxStoredDoses = 2147483647

// kitchenShakerDoses is the doses in a full shaker
// (Kitchen.Construction.js:68).
const kitchenShakerDoses = 4

// kitchenSpice is one spice-rack spice: its name, colour, the
// four shaker item ids by dose, and its persisted attribute
// (Kitchen.Construction.js:69-76). Shaker ids resolve by
// display name ("Red spice (1)" .. "(4)") at first use.
type kitchenSpice struct {
	name      string
	colour    string
	attribute string
	shakers   [4]int
	resolved  bool
}

var kitchenSpices = []*kitchenSpice{
	{name: "Red", colour: "red", attribute: "construction:spice-rack-red"},
	{name: "Brown", colour: "brown", attribute: "construction:spice-rack-brown"},
	{name: "Yellow", colour: "yellow", attribute: "construction:spice-rack-yellow"},
	{name: "Orange", colour: "orange", attribute: "construction:spice-rack-orange"},
}

func (s *shared) resolveSpice(spice *kitchenSpice) {
	if spice.resolved {
		return
	}
	spice.resolved = true
	for dose := 1; dose <= 4; dose++ {
		spice.shakers[dose-1] = s.objID("", fmt.Sprintf("%s spice (%d)", spice.name, dose))
	}
}

// kitchenFurniture returns the clicked kitchen furniture's
// buildable (Kitchen.Construction.js:14-18).
func (s *shared) kitchenFurniture(ev *plugins.ObjectInteractionEvent) *Buildable {
	if ev == nil || ev.Player == nil {
		return nil
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	return b
}

// kitchenOffer shows "Select an option" over the items, four
// at a time with More... (Kitchen.Construction.js:20-26).
func (s *shared) kitchenOffer(p *game.Player, items []KitchenItem) {
	if len(items) == 0 {
		return
	}
	page := items
	rest := []KitchenItem(nil)
	if len(items) > kitchenMenuSize {
		page = items[:kitchenMenuSize-1]
		rest = items[len(page):]
	}
	pairs := make([]any, 0, len(page)*2+2)
	for _, item := range page {
		item := item
		pairs = append(pairs, item.Name, func() { s.kitchenTake(p, item.ItemID) })
	}
	if len(rest) > 0 {
		pairs = append(pairs, "More...", func() { s.kitchenOffer(p, rest) })
	}
	s.multiPrompt(p, "Select an option", pairs...)
}

// kitchenTake takes one unlimited item from a larder or shelf
// (Kitchen.Construction.js:28-35).
func (s *shared) kitchenTake(p *game.Player, itemID int) {
	if houseFor(p) == nil {
		return
	}
	inv := p.Inventory()
	if inv.GetFreeSlots() == 0 && !inv.Contains(itemID) {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	inv.Adds(itemID, 1)
	inv.RefreshItems()
}

// kitchenSearch searches a larder or shelf
// (Kitchen.Construction.js:37-43).
func (s *shared) kitchenSearch(ev *plugins.ObjectInteractionEvent) bool {
	b := s.kitchenFurniture(ev)
	if b == nil {
		return false
	}
	items, ok := kitchenDoc.Larders[b.Key]
	if !ok {
		items, ok = kitchenDoc.Shelves[b.Key]
	}
	if !ok {
		return false
	}
	s.kitchenOffer(ev.Player, items)
	return true
}

// kitchenFillGlass fills a beer glass at a barrel
// (Kitchen.Construction.js:45-64). KitchenBarrel.SoundID is
// the pour *animation* id in the JSON (the third triple
// element, e.g. 3661) — TS plays it as an animation, and so
// does this port; the Slice A field name is left alone.
func (s *shared) kitchenFillGlass(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	barrel, ok := kitchenDoc.Barrels[b.Key]
	if !ok {
		return false
	}
	p := ev.Player
	beerGlass := s.objID("beer_glass", "Beer glass")
	if ev.ItemID != beerGlass {
		return false
	}
	p.PerformAnimation(s.seqID(kitchenBarrelUseSeq), 0)
	s.schedule(2, func() {
		if !p.Inventory().Contains(beerGlass) {
			return
		}
		p.PerformAnimation(barrel.SoundID, 0)
		inv := p.Inventory()
		inv.Delete(beerGlass, 1)
		inv.Adds(barrel.ItemID, 1)
		inv.RefreshItems()
		p.SendMessage(fmt.Sprintf("You fill the glass with %s.", barrel.Name))
	})
	return true
}

// --- spice rack (Kitchen.Construction.js:66-201) ---

// spiceRackHouse returns the rack's house when the clicked
// furniture is a spice rack (Kitchen.Construction.js:78-83).
func (s *shared) spiceRackHouse(ev *plugins.ObjectInteractionEvent) *House {
	if ev == nil || ev.Player == nil {
		return nil
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != kitchenSpiceRack {
		return nil
	}
	return house
}

// ownSpiceRack returns the rack's house when the player owns
// it; a visitor gets the captured refusal
// (Kitchen.Construction.js:85-93). It returns nil, false when
// the furniture is not a rack at all.
func (s *shared) ownSpiceRack(ev *plugins.ObjectInteractionEvent) (*House, bool) {
	house := s.spiceRackHouse(ev)
	if house == nil {
		return nil, false
	}
	if house.Owner != ev.Player {
		ev.Player.SendMessage("You can only use this in your own house.")
		return house, false
	}
	return house, true
}

// storedDoses reads the rack's stored doses of a spice
// (Kitchen.Construction.js:99-101).
func storedDoses(p *game.Player, spice *kitchenSpice) int {
	doses := numInt(p.GetAttribute(spice.attribute))
	if doses < 0 {
		return 0
	}
	return doses
}

// carriedDoses counts the doses the player carries of a spice
// (Kitchen.Construction.js:103-106).
func (s *shared) carriedDoses(p *game.Player, spice *kitchenSpice) int {
	s.resolveSpice(spice)
	total := 0
	for i, id := range spice.shakers {
		if id > 0 {
			total += p.Inventory().GetAmount(id) * (i + 1)
		}
	}
	return total
}

// storeSpice moves every shaker of a spice onto the rack
// (Kitchen.Construction.js:108-121).
func (s *shared) storeSpice(p *game.Player, spice *kitchenSpice) {
	s.resolveSpice(spice)
	inv := p.Inventory()
	stored := storedDoses(p, spice)
	for i, id := range spice.shakers {
		if id <= 0 {
			continue
		}
		doses := i + 1
		shakers := inv.GetAmount(id)
		if max := (kitchenMaxStoredDoses - stored) / doses; shakers > max {
			shakers = max
		}
		if shakers <= 0 {
			continue
		}
		inv.Delete(id, shakers)
		stored += shakers * doses
	}
	inv.RefreshItems()
	p.SetAttribute(spice.attribute, stored)
}

// stillHome reports whether the player is still in the rack's
// house as its owner (Kitchen.Construction.js:123-125).
func stillHome(p *game.Player, house *House) bool {
	return houseFor(p) == house && house != nil && house.Owner == p
}

// spiceBox shows a rack message box (Kitchen.Construction.js
// box:95-97 — Menu.messageBox; a statement dialogue here).
func spiceBox(p *game.Player, text string) {
	say(p, text)
}

// storeOnRack handles the rack's Store option
// (Kitchen.Construction.js:140-151).
func (s *shared) storeOnRack(ev *plugins.ObjectInteractionEvent) bool {
	house, owned := s.ownSpiceRack(ev)
	if house == nil {
		return false
	}
	if !owned {
		return true
	}
	p := ev.Player
	hasAny := false
	for _, spice := range kitchenSpices {
		if s.carriedDoses(p, spice) > 0 {
			hasAny = true
			break
		}
	}
	if !hasAny {
		spiceBox(p, "You don't have any spices to store on the spice rack.")
		return true
	}
	pairs := make([]any, 0, len(kitchenSpices)*2+2)
	for _, spice := range kitchenSpices {
		spice := spice
		pairs = append(pairs, spice.name+".", func() {
			if !stillHome(p, house) {
				return
			}
			if s.carriedDoses(p, spice) == 0 {
				spiceBox(p, fmt.Sprintf("You have no %s spice to store.", spice.colour))
				return
			}
			s.storeSpice(p, spice)
			spiceBox(p, "Your spices have been stored.")
		})
	}
	pairs = append(pairs, "All.", func() {
		if !stillHome(p, house) {
			return
		}
		for _, spice := range kitchenSpices {
			s.storeSpice(p, spice)
		}
		spiceBox(p, "Your spices have been stored.")
	})
	s.multiPrompt(p, "Which Spice would you like to store?", pairs...)
	return true
}

// takeSpice takes up to amount doses off the rack, as full
// shakers plus one smaller shaker
// (Kitchen.Construction.js:159-170).
func (s *shared) takeSpice(p *game.Player, house *House, spice *kitchenSpice, amount int) {
	if !stillHome(p, house) {
		return
	}
	s.resolveSpice(spice)
	inv := p.Inventory()
	doses := amount
	if stored := storedDoses(p, spice); doses > stored {
		doses = stored
	}
	if max := inv.GetFreeSlots() * kitchenShakerDoses; doses > max {
		doses = max
	}
	if doses <= 0 {
		return
	}
	full := doses / kitchenShakerDoses
	rest := doses % kitchenShakerDoses
	if full > 0 {
		inv.Adds(spice.shakers[kitchenShakerDoses-1], full)
	}
	if rest > 0 {
		inv.Adds(spice.shakers[rest-1], 1)
	}
	inv.RefreshItems()
	p.SetAttribute(spice.attribute, storedDoses(p, spice)-doses)
}

// takeFromRack handles the rack's Take option
// (Kitchen.Construction.js:174-182).
func (s *shared) takeFromRack(ev *plugins.ObjectInteractionEvent) bool {
	house, owned := s.ownSpiceRack(ev)
	if house == nil {
		return false
	}
	if !owned {
		return true
	}
	p := ev.Player
	pairs := make([]any, 0, len(kitchenSpices)*2)
	for _, spice := range kitchenSpices {
		spice := spice
		pairs = append(pairs, spice.name+".", func() {
			if !stillHome(p, house) {
				return
			}
			if storedDoses(p, spice) == 0 {
				spiceBox(p, fmt.Sprintf("You don't have any %s spice on the shelf to take.", spice.colour))
				return
			}
			promptAmount(p, "How much spice would you like to take?:", func(amount int) {
				s.takeSpice(p, house, spice, amount)
			})
		})
	}
	s.multiPrompt(p, "Which Spice would you like to take?", pairs...)
	return true
}

// checkRack handles the rack's Check option
// (Kitchen.Construction.js:184-190).
func (s *shared) checkRack(ev *plugins.ObjectInteractionEvent) bool {
	house, owned := s.ownSpiceRack(ev)
	if house == nil {
		return false
	}
	if owned {
		p := ev.Player
		lines := ""
		for i, spice := range kitchenSpices {
			if i > 0 {
				lines += "<br>"
			}
			lines += fmt.Sprintf("%d x %s Spice.", storedDoses(p, spice), spice.name)
		}
		spiceBox(p, lines)
	}
	return true
}

// spiceByShaker finds the spice a shaker item belongs to
// (Kitchen.Construction.js:76-77).
func (s *shared) spiceByShaker(itemID int) (*kitchenSpice, int) {
	for _, spice := range kitchenSpices {
		s.resolveSpice(spice)
		for i, id := range spice.shakers {
			if id == itemID {
				return spice, i + 1
			}
		}
	}
	return nil, 0
}

// useOnSpiceRack stores a shaker used on the rack
// (Kitchen.Construction.js:192-201).
func (s *shared) useOnSpiceRack(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != kitchenSpiceRack {
		return false
	}
	ev.Handled = true
	p := ev.Player
	spice, _ := s.spiceByShaker(ev.ItemID)
	if spice == nil {
		p.SendMessage("You can't store this in the spice rack.")
		return true
	}
	house := houseFor(p)
	if house == nil || house.Owner != p {
		p.SendMessage("You can only use this in your own house.")
		return true
	}
	s.storeSpice(p, spice)
	spiceBox(p, "Your spices have been stored.")
	return true
}

// registerKitchen wires the larders, shelves, spice rack and
// barrels (Kitchen.Construction.js attachKitchen:204-211).
func (s *shared) registerKitchen(api *plugins.Api) {
	for _, spice := range kitchenSpices {
		api.PersistAttribute(spice.attribute, 0)
	}
	api.OnObjectInteractionNamed("Larder", map[string]plugins.ObjectInteractionHandler{
		"Search": func(ev *plugins.ObjectInteractionEvent) bool { return s.kitchenSearch(ev) },
	})
	api.OnObjectInteractionNamed("Shelves", map[string]plugins.ObjectInteractionHandler{
		"Search": func(ev *plugins.ObjectInteractionEvent) bool { return s.kitchenSearch(ev) },
	})
	api.OnObjectInteractionNamed("Spice Rack", map[string]plugins.ObjectInteractionHandler{
		"Store": func(ev *plugins.ObjectInteractionEvent) bool { return s.storeOnRack(ev) },
		"Take":  func(ev *plugins.ObjectInteractionEvent) bool { return s.takeFromRack(ev) },
		"Check": func(ev *plugins.ObjectInteractionEvent) bool { return s.checkRack(ev) },
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if s.kitchenFillGlass(ev) {
			ev.Handled = true
			return
		}
		if s.useOnSpiceRack(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
