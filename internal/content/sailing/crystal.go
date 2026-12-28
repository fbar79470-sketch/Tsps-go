package sailing

// The crystal extractor (CrystalExtractor.Sailing.js):
// switched on, it harvests a crystal mote 105 ticks
// after it was enabled or last emptied, holding one
// mote; a progress-bar NPC stands on it meanwhile. It
// charges only while its owner is aboard.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	extractorOff      = 59703 // CrystalExtractor.Sailing.js:22
	extractorOn       = 59702
	seqActivate       = 13176
	seqCollect        = 13178
	locInactive       = 13174
	locActive         = 13175
	locExtracted      = 13177
	soundExtractorOn  = 10899
	soundHarvest      = 1298
	soundWindMote     = 10895
	crystalShard      = 23962
	songOfTheElvesKey = "song_of_the_elves"
	moteTicks         = 105
	headbarNPC        = 15111
	headbarID         = 82
	headbarWidth      = 40
	headbarEvery      = 5
	headbarTicks      = 100
	activateAnimTicks = 1
	harvestAnimTicks  = 1
	activateTicks     = 3
	harvestTicks      = 4
	harvestXP         = 250
	shardChance       = 1.0 / 6
	// CrystalExtractor.Sailing.js:23-46.

	extractorEnabledText  = "The crystal extractor is now enabled."
	extractorDisabledText = "The crystal extractor is now disabled."
	extractorHarvested    = "<col=00e6e6>Your crystal extractor has harvested a crystal mote!"
	extractorNoMotes      = "There are no motes in the crystal extractor."
	// CrystalExtractor.Sailing.js:48-51.
)

// crystalCharge is one mote being made: its boat,
// progress bar NPC and ticks so far
// (CrystalExtractor.Sailing.js:54-58).
type crystalCharge struct {
	boat  *game.Boat
	npc   *game.NPC
	ticks int
}

// extractorOf is the extractor's deck loc on the boat
// (CrystalExtractor.Sailing.js:72-74).
func (s *shared) extractorOf(boat *game.Boat) (game.BoatDeckLoc, bool) {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return game.BoatDeckLoc{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return game.BoatDeckLoc{}, false
	}
	for _, loc := range spec.Locs {
		if loc.ID == extractorOff || loc.ID == extractorOn {
			return loc, true
		}
	}
	return game.BoatDeckLoc{}, false
}

// stillAboard reports whether the player is still on the
// same boat, which still has its extractor
// (CrystalExtractor.Sailing.js:77-79).
func (s *shared) stillAboard(p *game.Player, boat *game.Boat) bool {
	aboard, _ := s.ownBoat(p)
	if aboard != boat {
		return false
	}
	_, ok := s.extractorOf(boat)
	return ok
}

// setExtractorLoc switches the extractor's loc
// (CrystalExtractor.Sailing.js:81-85).
func (s *shared) setExtractorLoc(boat *game.Boat, id int) (game.BoatDeckLoc, bool) {
	loc, ok := s.extractorOf(boat)
	if ok && loc.ID != id {
		switched := loc
		switched.ID = id
		if manager := s.boatManager(); manager != nil {
			manager.SetDeckLoc(boat, switched)
		}
	}
	return s.extractorOf(boat)
}

func extractorTile(boat *game.Boat, loc game.BoatDeckLoc) game.Location {
	return game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: loc.Level}
}

// spawnHeadbar puts the progress bar's NPC on the
// extractor's tile, on the boat's deck
// (CrystalExtractor.Sailing.js:92-99). Go's NPC sync
// carries no headbar state yet, so the NPC stands there
// without a visible bar; the mote's timing is unaffected.
func (s *shared) spawnHeadbar(boat *game.Boat) *game.NPC {
	loc, ok := s.extractorOf(boat)
	if !ok {
		return nil
	}
	npc := s.api.SpawnNpc(headbarNPC, game.Location{
		X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: 0,
	}, nil)
	if npc == nil {
		return nil
	}
	if manager := s.boatManager(); manager != nil {
		if deck := manager.GetDeck(boat); deck != nil {
			deck.Enter(npc)
		}
	}
	return npc
}

// stopCharging stops the player's charge, if any, and
// takes its progress bar away
// (CrystalExtractor.Sailing.js:102-108).
func (s *shared) stopCharging(p *game.Player) {
	state := s.helm()
	charge := state.crystal[p]
	if charge == nil {
		return
	}
	delete(state.crystal, p)
	if charge.npc != nil {
		s.removeDeckNpc(charge.boat, charge.npc)
	}
}

// headbarFill is the bar's fill ticks into the charge
// (CrystalExtractor.Sailing.js:111-114).
func headbarFill(ticks int) int {
	left := moteTicks - ticks
	fill := headbarWidth * (headbarTicks - left) / headbarTicks
	if fill < 0 {
		return 0
	}
	return fill
}

// crystalStep runs the charge on: the bar every 5 ticks,
// then the mote (CrystalExtractor.Sailing.js:117-127).
// The bar itself has no Go producer (see spawnHeadbar).
func (s *shared) crystalStep(p *game.Player, charge *crystalCharge) {
	ticks := headbarEvery
	if left := moteTicks - charge.ticks; left < ticks {
		ticks = left
	}
	s.later(p, ticks, func() {
		if s.helm().crystal[p] != charge {
			return
		}
		charge.ticks += ticks
		if charge.ticks >= moteTicks {
			s.moteReady(p, charge)
			return
		}
		s.crystalStep(p, charge)
	})
}

// moteReady is the mote being made done: it waits in the
// extractor until harvested
// (CrystalExtractor.Sailing.js:130-139).
func (s *shared) moteReady(p *game.Player, charge *crystalCharge) {
	if s.helm().crystal[p] != charge {
		return
	}
	s.stopCharging(p)
	boat, owned := s.ownBoat(p)
	if boat == nil {
		return
	}
	loc, ok := s.extractorOf(boat)
	if !ok || !owned.CrystalExtractorOn || owned.CrystalMote {
		return
	}
	owned.CrystalMote = true
	p.SendMessage(extractorHarvested)
	s.animateDeckLoc(p, boat, deckLocRow(loc), locExtracted)
}

// startCharging starts the extractor on its next mote,
// if it's on and empty (CrystalExtractor.Sailing.js:142-150).
func (s *shared) startCharging(p *game.Player, owned *game.OwnedBoat) {
	if owned == nil || !owned.CrystalExtractorOn || owned.CrystalMote {
		return
	}
	boat, _ := s.ownBoat(p)
	if boat == nil {
		return
	}
	s.stopCharging(p)
	charge := &crystalCharge{boat: boat, npc: s.spawnHeadbar(boat)}
	s.helm().crystal[p] = charge
	s.crystalStep(p, charge)
}

func (s *shared) faceExtractor(p *game.Player, boat *game.Boat, loc game.BoatDeckLoc) {
	tile := extractorTile(boat, loc)
	p.SetPositionToFace(&tile)
}

func (s *shared) activateExtractor(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, loc game.BoatDeckLoc) {
	s.faceExtractor(p, boat, loc)
	s.later(p, activateAnimTicks, func() {
		if s.stillAboard(p, boat) {
			p.PerformAnimation(seqActivate, 0)
		}
	})
	s.later(p, activateTicks, func() {
		if !s.stillAboard(p, boat) || owned.CrystalExtractorOn {
			return
		}
		owned.CrystalExtractorOn = true
		p.SendMessage(extractorEnabledText)
		playSound(p, soundExtractorOn, 0)
		on, _ := s.setExtractorLoc(boat, extractorOn)
		anim := locActive
		if owned.CrystalMote {
			anim = locExtracted
		}
		s.animateDeckLoc(p, boat, deckLocRow(on), anim)
		s.startCharging(p, owned)
	})
}

func (s *shared) deactivateExtractor(p *game.Player, boat *game.Boat, owned *game.OwnedBoat) {
	s.later(p, 1, func() {
		if !s.stillAboard(p, boat) || !owned.CrystalExtractorOn {
			return
		}
		owned.CrystalExtractorOn = false
		s.stopCharging(p)
		p.SendMessage(extractorDisabledText)
		off, _ := s.setExtractorLoc(boat, extractorOff)
		s.animateDeckLoc(p, boat, deckLocRow(off), locInactive)
	})
}

// songOfTheElvesComplete asks quest:is-complete; no
// quest system exists in Go, so it fails closed
// (CrystalExtractor.Sailing.js:176-180).
func (s *shared) songOfTheElvesComplete(p *game.Player) bool {
	request := &questCompleteRequest{Player: p, Key: songOfTheElvesKey}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func (s *shared) harvestExtractor(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, loc game.BoatDeckLoc) {
	if !owned.CrystalMote {
		s.later(p, harvestAnimTicks, func() {
			s.faceExtractor(p, boat, loc)
			p.SendMessage(extractorNoMotes)
		})
		return
	}
	from := p.Location()
	s.later(p, harvestAnimTicks, func() {
		if !s.stillAboard(p, boat) {
			return
		}
		s.faceExtractor(p, boat, loc)
		p.PerformAnimation(seqCollect, 0)
	})
	s.later(p, harvestTicks, func() {
		now := p.Location()
		if !s.stillAboard(p, boat) || !owned.CrystalMote {
			return
		}
		if now.X != from.X || now.Y != from.Y {
			return
		}
		s.collectMote(p, boat, owned)
	})
}

func (s *shared) collectMote(p *game.Player, boat *game.Boat, owned *game.OwnedBoat) {
	owned.CrystalMote = false
	playSound(p, soundHarvest, 0)
	grantSailingXP(p, harvestXP)
	if s.addCrystalMote(p) {
		playSound(p, soundWindMote, 0)
	}
	if s.songOfTheElvesComplete(p) && mathRandFloat64() < shardChance {
		if inv := p.Inventory(); inv != nil {
			inv.Add(game.NewItem(crystalShard, 1), true)
		}
	}
	if loc, ok := s.extractorOf(boat); ok {
		s.animateDeckLoc(p, boat, deckLocRow(loc), locActive)
	}
	s.startCharging(p, owned)
}

// clickedExtractor is the extractor on the player's own
// boat they're aboard (CrystalExtractor.Sailing.js:214-218).
func (s *shared) clickedExtractor(event *plugins.ObjectInteractionEvent) (boat *game.Boat, owned *game.OwnedBoat, loc game.BoatDeckLoc, ok bool) {
	boat, owned = s.ownBoat(event.Player)
	if boat == nil {
		return nil, nil, loc, false
	}
	loc, ok = s.extractorOf(boat)
	return boat, owned, loc, ok
}

func (s *shared) onActivateExtractor(event *plugins.ObjectInteractionEvent) bool {
	boat, owned, loc, ok := s.clickedExtractor(event)
	if !ok {
		return false
	}
	s.activateExtractor(event.Player, boat, owned, loc)
	return true
}

func (s *shared) onHarvestExtractor(event *plugins.ObjectInteractionEvent) bool {
	boat, owned, loc, ok := s.clickedExtractor(event)
	if !ok {
		return false
	}
	s.harvestExtractor(event.Player, boat, owned, loc)
	return true
}

func (s *shared) onDeactivateExtractor(event *plugins.ObjectInteractionEvent) bool {
	boat, owned, _, ok := s.clickedExtractor(event)
	if !ok {
		return false
	}
	s.deactivateExtractor(event.Player, boat, owned)
	return true
}

// crystalBoarded carries on making a mote aboard a boat
// whose extractor was left on
// (CrystalExtractor.Sailing.js:238-240).
func (s *shared) crystalBoarded(payload any) {
	var p *game.Player
	var boat *game.Boat
	switch boarded := payload.(type) {
	case game.SailingBoardedPayload:
		p, boat = boarded.Player, boarded.Boat
	case *game.SailingBoardedPayload:
		if boarded == nil {
			return
		}
		p, boat = boarded.Player, boarded.Boat
	default:
		return
	}
	aboard, owned := s.ownBoat(p)
	if aboard == nil || aboard != boat {
		return
	}
	if _, ok := s.extractorOf(boat); ok {
		s.startCharging(p, owned)
	}
}

func (s *shared) crystalLeft(payload any) {
	var p *game.Player
	switch left := payload.(type) {
	case game.SailingLeftPayload:
		p = left.Player
	case *game.SailingLeftPayload:
		if left == nil {
			return
		}
		p = left.Player
	default:
		return
	}
	if p != nil {
		s.stopCharging(p)
	}
}

// registerCrystal wires the crystal extractor
// (CrystalExtractor.Sailing.js:250-255).
func (s *shared) registerCrystal() {
	s.api.OnObjectInteractionNamed("Crystal extractor", map[string]plugins.ObjectInteractionHandler{
		"Activate":   s.onActivateExtractor,
		"Harvest":    s.onHarvestExtractor,
		"Deactivate": s.onDeactivateExtractor,
	})
	s.api.OnCustomEvent("sailing:boarded", s.crystalBoarded)
	s.api.OnCustomEvent("sailing:left", s.crystalLeft)
}
