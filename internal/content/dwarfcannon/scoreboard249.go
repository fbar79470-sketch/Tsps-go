package dwarfcannon

// Phase 249 gap fix: Dwarf Cannon scoreboard.
//
// Setups, shots and cannon damage left no record — the
// placed cannon's stage, load and decay were visible
// only at the cannon, and balls spent were gone without
// a trace. ::cannon / dwarf-cannon:scoreboard now report
// the standing anywhere; a completed setup, each shot
// fired and the Ranged XP a resolved hit pays count
// lifetime (a refused setup counts nothing). Read-only
// otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime dwarf-cannon totals (Phase 249).
const (
	setupsAttr249       = "dwarf-cannon:setups"
	shotsAttr249        = "dwarf-cannon:shots"
	steelShotsAttr249   = "dwarf-cannon:steel-shots"
	graniteShotsAttr249 = "dwarf-cannon:granite-shots"
	damageAttr249       = "dwarf-cannon:damage-dealt"
	rangedXPAttr249     = "dwarf-cannon:ranged-xp-earned"
	lastKindAttr249     = "dwarf-cannon:last-kind"
)

func attr249(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n := attrInt(p.GetAttribute(key))
	if n < 0 {
		return 0
	}
	return n
}

// recordSetup249 counts one completed (whole) setup.
func recordSetup249(p *game.Player, k *kind) {
	if p == nil {
		return
	}
	p.SetAttribute(setupsAttr249, attr249(p, setupsAttr249)+1)
	if k != nil {
		p.SetAttribute(lastKindAttr249, k.name)
	}
}

// recordShot249 counts one ball fired and the damage it
// rolled (capped at the target's hitpoints, as fired).
func recordShot249(p *game.Player, granite bool, damage int) {
	if p == nil {
		return
	}
	p.SetAttribute(shotsAttr249, attr249(p, shotsAttr249)+1)
	if granite {
		p.SetAttribute(graniteShotsAttr249,
			attr249(p, graniteShotsAttr249)+1)
	} else {
		p.SetAttribute(steelShotsAttr249,
			attr249(p, steelShotsAttr249)+1)
	}
	if damage > 0 {
		p.SetAttribute(damageAttr249, attr249(p, damageAttr249)+damage)
	}
}

// cannonScoreboard249 is the scoreboard snapshot:
// lifetime setups/shots/damage/XP, the placed cannon's
// kind, stage, load, capacity and decay, and balls and
// parts held. Read-only.
func (s *shared) cannonScoreboard249(p *game.Player) map[string]any {
	board := map[string]any{
		"setups": 0, "shots": 0, "steelShots": 0, "graniteShots": 0,
		"damageDealt": 0, "rangedXpEarned": 0, "lastKind": "",
		"placed": false, "kind": "", "stage": 0,
		"broken": false, "firing": false,
		"ballsLoaded": 0, "steelLoaded": 0, "graniteLoaded": 0,
		"capacity": capacityBase, "loadX": 0,
		"steelBallsHeld": 0, "graniteBallsHeld": 0, "partsHeld": 0,
		"ticksToBreak": 0,
	}
	if p == nil {
		return board
	}
	board["setups"] = attr249(p, setupsAttr249)
	board["shots"] = attr249(p, shotsAttr249)
	board["steelShots"] = attr249(p, steelShotsAttr249)
	board["graniteShots"] = attr249(p, graniteShotsAttr249)
	board["damageDealt"] = attr249(p, damageAttr249)
	board["rangedXpEarned"] = attr249(p, rangedXPAttr249)
	if kind, ok := p.GetAttribute(lastKindAttr249).(string); ok {
		board["lastKind"] = kind
	}
	board["capacity"] = s.capacity(p)
	board["loadX"] = attrInt(p.GetAttribute(loadXAttr))
	if inv := p.Inventory(); inv != nil {
		board["steelBallsHeld"] = inv.GetAmount(steelBallItem)
		board["graniteBallsHeld"] = inv.GetAmount(graniteBallItem)
		parts := 0
		for _, k := range kinds {
			for _, part := range k.parts {
				parts += inv.GetAmount(part)
			}
		}
		board["partsHeld"] = parts
	}
	if c := s.cannonOf(p); c != nil {
		board["placed"] = true
		if c.kind != nil {
			board["kind"] = c.kind.name
		}
		board["stage"] = c.stage
		board["broken"] = c.broken
		board["firing"] = c.firing
		board["ballsLoaded"] = c.balls()
		board["steelLoaded"] = c.steel
		board["graniteLoaded"] = c.granite
		if !c.broken && c.stage >= 4 {
			left := breakTicks - c.age
			if left < 0 {
				left = 0
			}
			board["ticksToBreak"] = left
		}
	}
	return board
}

// cannonScoreboardLine249 renders the scoreboard.
func (s *shared) cannonScoreboardLine249(p *game.Player) string {
	board := s.cannonScoreboard249(p)
	return fmt.Sprintf(
		"Dwarf Cannon: %d setup(s), %d shot(s) lifetime; "+
			"%d ball(s) loaded of %d.",
		board["setups"], board["shots"],
		board["ballsLoaded"], board["capacity"])
}

func (s *shared) registerCannonScoreboard249(api *plugins.Api) {
	api.PersistAttribute(setupsAttr249, 0)
	api.PersistAttribute(shotsAttr249, 0)
	api.PersistAttribute(steelShotsAttr249, 0)
	api.PersistAttribute(graniteShotsAttr249, 0)
	api.PersistAttribute(damageAttr249, 0)
	api.PersistAttribute(rangedXPAttr249, 0)
	api.PersistAttribute(lastKindAttr249, "")
	api.RegisterCommand("cannon",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.cannonScoreboardLine249(event.Player))
			return true
		}, game.RightsNone, "Dwarf Cannon scoreboard")
	// dwarf-cannon:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("dwarf-cannon:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.cannonScoreboard249(p) {
				req[key] = value
			}
		})
}
