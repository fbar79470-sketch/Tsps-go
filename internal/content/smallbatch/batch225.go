package smallbatch

// Phase 225 gap fixes: siphon/momentum Demonic Pacts and
// the Trouble Brewing scoreboard.
//
//   - Only echo/leech/sparing pacts existed (Phases
//     223-224); ::league pact refused the rest. Siphon
//     (Prayer restore) and momentum (special-attack
//     energy) join them on the same landed-hit seam.
//   - Trouble Brewing gained a shared team score
//     (Phase 221) but no scoreboard: players could not
//     see either team's score or player count mid-game.
//     ::trouble and trouble-brewing:scoreboard now report
//     it; the vat scene remains a named gap.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Siphon / momentum pacts ------------------------------------------------

// pactSiphonRestore225 is the siphon pact's Prayer
// restore (core table): a tenth of the landed hit's
// total, at least 1.
func pactSiphonRestore225(total int) int {
	return pactLeechHeal224(total)
}

// pactMomentumGain225 is the momentum pact's special
// energy gain per landed hit (core table).
const pactMomentumGain225 = 5

// pactHit225 extracts the attacker and landed hit shared
// by the Phase 225 pacts. Echo hits never trigger them.
func pactHit225(event *plugins.CombatHitResolvedEvent,
	pact string) (*game.Player, *game.PendingHit) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return nil, nil
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || !hit.IsAccurate() ||
		leaguePact223(p) != pact {
		return nil, nil
	}
	if _, echo := pactEchoHits223.Load(hit); echo {
		return nil, nil
	}
	return p, hit
}

// pactSiphon225 restores Prayer for a siphon-pact league
// character's landed accurate hit, capped at max Prayer
// (an overheal is never lowered). Returns the restore.
func pactSiphon225(event *plugins.CombatHitResolvedEvent) int {
	p, hit := pactHit225(event, "siphon")
	if p == nil {
		return 0
	}
	restore := pactSiphonRestore225(hit.TotalDamage())
	skills := p.Skills()
	if restore <= 0 || skills == nil {
		return 0
	}
	max := skills.MaxLevel(game.SkillPrayer)
	before := skills.CurrentLevel(game.SkillPrayer)
	if before >= max {
		return 0
	}
	skills.IncreaseCurrentLevel(game.SkillPrayer, restore, max)
	return skills.CurrentLevel(game.SkillPrayer) - before
}

// pactMomentum225 adds special-attack energy for a
// momentum-pact league character's landed accurate hit,
// capped at 100. Returns the energy gained.
func pactMomentum225(event *plugins.CombatHitResolvedEvent) int {
	p, hit := pactHit225(event, "momentum")
	if p == nil || hit.TotalDamage() <= 0 {
		return 0
	}
	combat := p.GetCombat()
	if combat == nil {
		return 0
	}
	before := combat.SpecialPercentage()
	combat.SetSpecialPercentage(before + pactMomentumGain225)
	return combat.SpecialPercentage() - before
}

func registerLeaguePacts225(api *plugins.Api) {
	api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
		pactSiphon225(event)
		pactMomentum225(event)
	})
}

// --- Trouble Brewing scoreboard ---------------------------------------------

// troubleScoreboard225 is the scoreboard snapshot: both
// teams' scores and in-game counts, the leader ("" for
// level), and the asking player's team/brews.
func troubleScoreboard225(p *game.Player) map[string]any {
	troubleMu221.Lock()
	red, blue := troubleScore221["red"], troubleScore221["blue"]
	redPlayers := troublePlayers221["red"]
	bluePlayers := troublePlayers221["blue"]
	troubleMu221.Unlock()
	leader := ""
	switch {
	case red > blue:
		leader = "red"
	case blue > red:
		leader = "blue"
	}
	board := map[string]any{
		"red": red, "blue": blue,
		"redPlayers": redPlayers, "bluePlayers": bluePlayers,
		"leader": leader, "team": "", "brews": 0,
	}
	if p != nil {
		board["team"] = troubleInGame218(p)
		board["brews"] = attrInt194(p, troubleBrewsAttr218)
	}
	return board
}

// troubleScoreboardLine225 renders the scoreboard for chat.
func troubleScoreboardLine225(p *game.Player) string {
	board := troubleScoreboard225(p)
	line := fmt.Sprintf(
		"Trouble Brewing: red %d (%d playing), blue %d (%d playing).",
		board["red"], board["redPlayers"],
		board["blue"], board["bluePlayers"])
	switch board["leader"] {
	case "red", "blue":
		line += fmt.Sprintf(" The %s team leads.", board["leader"])
	default:
		line += " The teams are level."
	}
	if team, _ := board["team"].(string); team != "" {
		line += fmt.Sprintf(" You are on the %s team with %d brew(s).",
			team, board["brews"])
	}
	return line
}

func registerTroubleScoreboard225(api *plugins.Api) {
	api.RegisterCommand("trouble", func(event *game.CommandEvent) bool {
		event.Player.SendMessage(troubleScoreboardLine225(event.Player))
		return true
	}, game.RightsNone, "Trouble Brewing scoreboard")
	// trouble-brewing:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("trouble-brewing:scoreboard", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		for key, value := range troubleScoreboard225(p) {
			req[key] = value
		}
	})
}
