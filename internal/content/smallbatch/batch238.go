package smallbatch

// Phase 238 gap fixes: grove/mason Demonic Pacts (the
// Barrows and Tears of Guthix scoreboards land in their
// own packages, barrows/scoreboard238.go and
// tearsofguthix/scoreboard238.go).
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager/angler/
//     trapper/pilferer/runesmith/alchemist/artisan/chef/
//     forger/pyre/fletcher pacts existed (Phases 223-237);
//     ::league pact refused the rest, and Farming and
//     Construction were the last skills with no boost
//     pact. Grove (Farming) and mason (Construction) join
//     them on the same landed-hit seam, completing the
//     boost-pact table for every skill.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Grove / mason pacts ----------------------------------------------------

// pactGrove238 is the grove pact: Farming +1 per landed
// hit, capped like aegis/precision (Phase 228), so it
// tops current Farming up to at most max+5 and never
// lowers a higher boost.
func pactGrove238(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "grove", game.SkillFarming)
}

// pactMason238 is the mason pact: Construction +1 per
// landed hit.
func pactMason238(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "mason", game.SkillConstruction)
}

func registerLeaguePacts238(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactGrove238(event)
			pactMason238(event)
		})
}
