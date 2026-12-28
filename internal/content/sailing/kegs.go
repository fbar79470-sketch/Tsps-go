package sailing

// A boat's keg (Kegs.Sailing.js): 25 of an ale pour in,
// a beer glass fills from it forever, and while its
// owner is aboard a filled keg's effect applies.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ale is one ale a keg takes, by the hotspot extra data
// that holds it (the filled keg's loc is the empty keg's
// plus this) (Kegs.Sailing.js:33-45).
type ale struct {
	data   int
	key    string
	name   string
	glass  int
	noted  int
	effect string
}

var ales = []ale{
	{3, "whirlpool_surprise", "whirlpool surprise", 31811, 31812,
		"gives your crew a minimum of 2 Deckhandiness and 2 Helmsmanship."},
	{4, "kraken_ink_stout", "kraken ink stout", 31814, 31815,
		"improves the chance of random encounters spawning at sea by 4%."},
	{5, "perildance_bitter", "perildance bitter", 31817, 31818,
		"increases the max hit of your cannons by one."},
	{6, "trawlers_trust", "trawler's trust", 31820, 31821,
		"gives a 5% chance to catch an extra fish whilst deep sea trawling."},
	{7, "horizons_lure", "horizon's lure", 31823, 31824,
		"gives a 2.5% boost to all Sailing experience gained."},
}

const (
	kegSize           = 25 // Kegs.Sailing.js:46
	beerGlass         = 1919
	seqPour           = 832
	seqFillGlass      = 3660
	seqFillGlassDelay = 11
	soundPour         = 2401
	soundPourDelay    = 5
	soundFillGlass    = 2609
	varbitWhirlpool   = 19180
	horizonsLureXP    = 1.025
	whirlpoolMin      = 2
	perildanceMaxHit  = 1
	// Kegs.Sailing.js:47-58.

	pouredText       = "You carefully pour all of the alcohol into the keg. Once done, you do a double take as somehow there appears to be far more inside the keg than you actually put in."
	emptyKegText     = "Unfortunately this keg is empty... On the bright side, it is now ready to be filled with some nice cold drinks."
	filledGlassText  = "You fill a glass from the keg."
	confirmEmptyText = "Are you sure you wish to empty the keg?<br>All of its contents will be lost."
	tooFewText       = "You need 25 of an ale, all noted or all unnoted, to fill the keg."
	// Kegs.Sailing.js:60-64.
)

// whirlpoolStats are the crew stats whirlpool surprise
// raises (Kegs.Sailing.js:58).
var whirlpoolStats = []int{1, 3}

func aleByData(data int) (ale, bool) {
	for _, candidate := range ales {
		if candidate.data == data {
			return candidate, true
		}
	}
	return ale{}, false
}

func aleByItem(itemID int) (ale, bool) {
	for _, candidate := range ales {
		if candidate.glass == itemID || candidate.noted == itemID {
			return candidate, true
		}
	}
	return ale{}, false
}

func isKegLoc(id int) bool {
	if id == kegEmpty {
		return true
	}
	for _, candidate := range ales {
		if candidate.data+kegEmpty == id {
			return true
		}
	}
	return false
}

// aleAt is the ale in a boat's keg on a hotspot, or none
// when it's empty (Kegs.Sailing.js:77-79).
func (s *shared) aleAt(owned *game.OwnedBoat, hotspot int) (ale, bool) {
	if owned == nil || hotspot < 0 || hotspot >= len(owned.HotspotData) {
		return ale{}, false
	}
	return aleByData(owned.HotspotData[hotspot])
}

// hasKeg reports whether a boat has a keg of an ale (by
// key) on any hotspot (Kegs.Sailing.js:82-84).
func (s *shared) hasKeg(owned *game.OwnedBoat, key string) bool {
	if owned == nil {
		return false
	}
	for _, data := range owned.HotspotData {
		if candidate, ok := aleByData(data); ok && candidate.key == key {
			return true
		}
	}
	return false
}

// aboardWithKeg reports whether the player is aboard
// their own boat with a keg of this ale on it
// (Kegs.Sailing.js:94-96).
func (s *shared) aboardWithKeg(p *game.Player, key string) bool {
	_, owned := s.ownBoat(p)
	return s.hasKeg(owned, key)
}

// clickedKeg is the keg the player clicked on their
// boat: its hotspot and deck loc (Kegs.Sailing.js:99-106).
func (s *shared) clickedKeg(p *game.Player, location game.Location) (boat *game.Boat, owned *game.OwnedBoat, hotspot int, loc game.BoatDeckLoc, ok bool) {
	boat, owned = s.ownBoat(p)
	if boat == nil {
		return nil, nil, 0, loc, false
	}
	x, y := location.X-boat.DeckBaseX(), location.Y-boat.DeckBaseY()
	manager := s.boatManager()
	if manager == nil {
		return nil, nil, 0, loc, false
	}
	spec, specOK := manager.GetSpec(boat)
	if !specOK {
		return nil, nil, 0, loc, false
	}
	for _, candidate := range spec.Locs {
		if candidate.X == x && candidate.Y == y && isKegLoc(candidate.ID) {
			hotspot = s.tables.hotspotAt(owned, x, y)
			if hotspot < 0 {
				return nil, nil, 0, loc, false
			}
			return boat, owned, hotspot, candidate, true
		}
	}
	return nil, nil, 0, loc, false
}

// sendWhirlpool sends the whirlpool surprise's sidepanel
// flag for the boat the player is aboard (0 ashore)
// (Kegs.Sailing.js:112-114).
func (s *shared) sendWhirlpool(p *game.Player, owned *game.OwnedBoat) {
	value := 0
	if s.hasKeg(owned, "whirlpool_surprise") {
		value = 1
	}
	sendVarbit(p, varbitWhirlpool, value)
}

// setKegContents puts an ale (or nothing) in the keg:
// the saved data, its varbit, the deck loc and the
// sidepanel (Kegs.Sailing.js:117-126).
func (s *shared) setKegContents(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, hotspot int, loc game.BoatDeckLoc, contents *ale) {
	data := 0
	if contents != nil {
		data = contents.data
	}
	for len(owned.HotspotData) <= hotspot {
		owned.HotspotData = append(owned.HotspotData, 0)
	}
	owned.HotspotData[hotspot] = data
	sendVarbit(p, hotspotDataVarbit(owned.Slot, hotspot), data)
	switched := loc
	switched.ID = kegEmpty + data
	if manager := s.boatManager(); manager != nil {
		manager.SetDeckLoc(boat, switched)
	}
	s.sendWhirlpool(p, owned)
}

// pourable is the 25 ales to pour, as the stack used
// (noted or not) if it has enough, else the other form
// (Kegs.Sailing.js:129-133).
func pourable(p *game.Player, candidate ale, usedID int) (int, bool) {
	inv := p.Inventory()
	if inv == nil {
		return 0, false
	}
	forms := []int{candidate.glass, candidate.noted}
	if usedID == candidate.noted {
		forms = []int{candidate.noted, candidate.glass}
	}
	for _, form := range forms {
		if inv.GetAmount(form) >= kegSize {
			return form, true
		}
	}
	return 0, false
}

func (s *shared) fillKeg(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, hotspot int, loc game.BoatDeckLoc, candidate ale, usedID int) {
	form, ok := pourable(p, candidate, usedID)
	if !ok {
		p.SendMessage(tooFewText)
		return
	}
	if inv := p.Inventory(); inv != nil {
		inv.DeleteNumber(form, kegSize)
	}
	s.setKegContents(p, boat, owned, hotspot, loc, &candidate)
	p.PerformAnimation(seqPour, 0)
	playSound(p, soundPour, soundPourDelay)
	messageBox(p, pouredText, &candidate.glass)
}

// fillGlass makes the beer glass the ale in its own slot
// (Kegs.Sailing.js:147-159).
func (s *shared) fillGlass(p *game.Player, candidate ale, slot int) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	items := inv.Items()
	heldInSlot := slot >= 0 && slot < len(items) && items[slot].ID() == beerGlass && items[slot].Amount() == 1
	if heldInSlot {
		inv.SetItem(slot, game.NewItem(candidate.glass, 1))
		inv.RefreshItems()
	} else {
		inv.DeleteNumber(beerGlass, 1)
		inv.Add(game.NewItem(candidate.glass, 1), true)
	}
	p.SendMessage(filledGlassText)
	p.PerformAnimation(seqFillGlass, seqFillGlassDelay)
	playSound(p, soundFillGlass, 0)
}

// useOnKeg is an ale or a beer glass used on a keg
// (Kegs.Sailing.js:162-177).
func (s *shared) useOnKeg(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !isKegLoc(event.ObjectID) {
		return
	}
	boat, owned, hotspot, loc, ok := s.clickedKeg(event.Player, event.Location)
	if !ok {
		return
	}
	inKeg, filled := s.aleAt(owned, hotspot)
	if !filled {
		candidate, isAle := aleByItem(event.ItemID)
		if !isAle {
			return
		}
		event.Handled = true
		s.fillKeg(event.Player, boat, owned, hotspot, loc, candidate, event.ItemID)
		return
	}
	if event.ItemID != beerGlass {
		return
	}
	event.Handled = true
	s.fillGlass(event.Player, inKeg, event.ItemSlot)
}

func (s *shared) checkKeg(p *game.Player, owned *game.OwnedBoat, hotspot int) {
	candidate, filled := s.aleAt(owned, hotspot)
	if !filled {
		glass := beerGlass
		messageBox(p, emptyKegText, &glass)
		return
	}
	messageBox(p, fmt.Sprintf("This keg is filled with %s. A keg of %s %s", candidate.name, candidate.name, candidate.effect), &candidate.glass)
}

// fillKegFromInventory is the empty keg's Fill: pours
// the first ale the player has enough of
// (Kegs.Sailing.js:186-193).
func (s *shared) fillKegFromInventory(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, hotspot int, loc game.BoatDeckLoc) {
	for _, candidate := range ales {
		if _, ok := pourable(p, candidate, candidate.glass); ok {
			s.fillKeg(p, boat, owned, hotspot, loc, candidate, candidate.glass)
			return
		}
	}
	p.SendMessage(tooFewText)
}

func (s *shared) confirmEmptyKeg(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, hotspot int, loc game.BoatDeckLoc) {
	s.api.SendMultiChatboxPrompt(p, confirmEmptyText,
		"Yes, empty the keg.", plugins.PromptCallback(func(*game.Player, int, string) {
			aboard, _ := s.ownBoat(p)
			if aboard != boat {
				return
			}
			if _, filled := s.aleAt(owned, hotspot); !filled {
				return
			}
			s.setKegContents(p, boat, owned, hotspot, loc, nil)
		}),
		"No, do not empty the keg.", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// kegClick is Check (op1) on any keg; Fill (op2) on the
// empty one and Empty (op2) on a filled one
// (Kegs.Sailing.js:204-212).
func (s *shared) kegClick(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !isKegLoc(event.ObjectID) {
		return
	}
	if event.ClickType != 1 && event.ClickType != 2 {
		return
	}
	boat, owned, hotspot, loc, ok := s.clickedKeg(event.Player, event.Location)
	if !ok {
		return
	}
	event.Handled = true
	if event.ClickType == 1 {
		s.checkKeg(event.Player, owned, hotspot)
	} else if _, filled := s.aleAt(owned, hotspot); filled {
		s.confirmEmptyKeg(event.Player, boat, owned, hotspot, loc)
	} else {
		s.fillKegFromInventory(event.Player, boat, owned, hotspot, loc)
	}
}

// horizonsLure is horizon's lure: +2.5% Sailing XP while
// aboard (Kegs.Sailing.js:215-218).
func (s *shared) horizonsLure(event *plugins.CanGainExperienceEvent) {
	if event == nil || event.Player == nil || event.Skill != game.SkillSailing {
		return
	}
	if !s.aboardWithKeg(event.Player, "horizons_lure") {
		return
	}
	multiplier := event.Multiplier
	if multiplier == 0 {
		multiplier = 1
	}
	event.Multiplier = multiplier * horizonsLureXP
}

// kegCrewStat is a crewmate's stat on a boat: whirlpool
// surprise raises Helmsmanship and Deckhandiness to 2
// (Kegs.Sailing.js:221-225).
func (s *shared) kegCrewStat(owned *game.OwnedBoat, base, stat int) int {
	for _, raised := range whirlpoolStats {
		if stat == raised && s.hasKeg(owned, "whirlpool_surprise") && base < whirlpoolMin {
			return whirlpoolMin
		}
	}
	return base
}

// cannonMaxHitBonus is what a keg adds to cannon max
// hits on the player's boat: perildance bitter's 1
// (Kegs.Sailing.js:228-230).
func (s *shared) cannonMaxHitBonus(p *game.Player) int {
	if s.aboardWithKeg(p, "perildance_bitter") {
		return perildanceMaxHit
	}
	return 0
}

func (s *shared) kegsBoarded(payload any) {
	var p *game.Player
	switch boarded := payload.(type) {
	case game.SailingBoardedPayload:
		p = boarded.Player
	case *game.SailingBoardedPayload:
		if boarded == nil {
			return
		}
		p = boarded.Player
	default:
		return
	}
	if p == nil {
		return
	}
	if core := s.sailingCore(); core != nil {
		if owned := core.ActiveBoat(p); owned != nil {
			s.sendWhirlpool(p, owned)
		}
	}
}

func (s *shared) kegsLeft(payload any) {
	var event game.SailingLeftPayload
	switch left := payload.(type) {
	case game.SailingLeftPayload:
		event = left
	case *game.SailingLeftPayload:
		if left == nil {
			return
		}
		event = *left
	default:
		return
	}
	if event.Reason != game.LeaveLogout && event.Player != nil {
		s.sendWhirlpool(event.Player, nil)
	}
}

// registerKegs wires the keg (Kegs.Sailing.js:244-251).
func (s *shared) registerKegs() {
	s.api.OnObjectInteraction(s.kegClick)
	s.api.OnItemOnObject(s.useOnKeg, nil)
	s.api.OnCanGainExperience(s.horizonsLure)
	s.api.OnCustomEvent("sailing:boarded", s.kegsBoarded)
	s.api.OnCustomEvent("sailing:left", s.kegsLeft)
}
