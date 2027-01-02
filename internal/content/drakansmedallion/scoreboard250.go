package drakansmedallion

// Phase 250 gap fix: Drakan's medallion scoreboard.
//
// Medallion teleports left no record — which destinations
// were unlocked was visible only in the Teleport prompt,
// and tablets inspected or crumbled were gone without a
// trace. ::drakan / drakan-medallion:scoreboard now
// report the standing anywhere; a teleport that proceeds
// past the confirm flow, a Slepe unlock, a tablet
// inspection and a crumbled spare count lifetime (a
// refused or locked teleport counts no teleport).
// Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime medallion totals (Phase 250).
const (
	teleportsAttr250    = "drakans-medallion:teleports"
	lastDestAttr250     = "drakans-medallion:last-destination"
	slepeUnlocks250     = "drakans-medallion:slepe-unlocks"
	tabletsInspected250 = "drakans-medallion:tablets-inspected"
	sparesCrumbled250   = "drakans-medallion:spares-crumbled"
	lockedAttempts250   = "drakans-medallion:locked-attempts"
)

func attr250(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump250(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr250(p, key)+1)
	}
}

// recordTeleport250 counts one medallion teleport that
// proceeded past the confirm flow.
func recordTeleport250(p *game.Player, dest destination) {
	if p == nil {
		return
	}
	bump250(p, teleportsAttr250)
	p.SetAttribute(lastDestAttr250, dest.label)
}

// drakanScoreboard250 is the scoreboard snapshot:
// lifetime teleports, unlocked destinations of four,
// and medallion/tablet held or worn. Read-only.
func (s *state) drakanScoreboard250(p *game.Player) map[string]any {
	board := map[string]any{
		"teleports": 0, "lastDestination": "",
		"slepeUnlocks": 0, "tabletsInspected": 0,
		"sparesCrumbled": 0, "lockedAttempts": 0,
		"destinationsUnlocked": 0,
		"destinationsTotal":    len(destinationOrder),
		"unlocked":             []string{},
		"slepeUnlocked":        false,
		"castleShrinePrayed":   false,
		"medallionHeld":        false, "medallionWorn": false,
		"tabletsHeld": 0, "wildernessLimit": wildernessLimit,
	}
	if p == nil {
		return board
	}
	board["teleports"] = attr250(p, teleportsAttr250)
	if last, ok := p.GetAttribute(lastDestAttr250).(string); ok {
		board["lastDestination"] = last
	}
	board["slepeUnlocks"] = attr250(p, slepeUnlocks250)
	board["tabletsInspected"] = attr250(p, tabletsInspected250)
	board["sparesCrumbled"] = attr250(p, sparesCrumbled250)
	board["lockedAttempts"] = attr250(p, lockedAttempts250)
	unlocked := []string{}
	for _, dest := range s.destinationsFor(p) {
		unlocked = append(unlocked, dest.label)
	}
	board["unlocked"] = unlocked
	board["destinationsUnlocked"] = len(unlocked)
	board["slepeUnlocked"] = slepeUnlocked(p)
	board["castleShrinePrayed"] =
		p.GetAttribute(castleShrineAttr) == true
	if inv := p.Inventory(); inv != nil {
		board["medallionHeld"] = inv.Contains(medallionItem) ||
			inv.Contains(medallionItem2)
		board["tabletsHeld"] = inv.GetAmount(slepeyTablet)
	}
	if eq := p.Equipment(); eq != nil {
		amulet := eq.ItemAt(game.AmuletSlot)
		board["medallionWorn"] = amulet.Amount() > 0 &&
			(amulet.ID() == medallionItem ||
				amulet.ID() == medallionItem2)
	}
	return board
}

// drakanScoreboardLine250 renders the scoreboard.
func (s *state) drakanScoreboardLine250(p *game.Player) string {
	board := s.drakanScoreboard250(p)
	return fmt.Sprintf(
		"Drakan's medallion: %d teleport(s) lifetime; "+
			"%d of %d destinations unlocked.",
		board["teleports"], board["destinationsUnlocked"],
		board["destinationsTotal"])
}

func (s *state) registerDrakanScoreboard250(api *plugins.Api) {
	for _, key := range []string{
		teleportsAttr250, slepeUnlocks250,
		tabletsInspected250, sparesCrumbled250,
		lockedAttempts250,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastDestAttr250, "")
	api.RegisterCommand("drakan",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.drakanScoreboardLine250(event.Player))
			return true
		}, game.RightsNone, "Drakan's medallion scoreboard")
	// drakan-medallion:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("drakan-medallion:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.drakanScoreboard250(p) {
				req[key] = value
			}
		})
}
