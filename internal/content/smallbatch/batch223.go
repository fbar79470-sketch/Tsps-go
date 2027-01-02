package smallbatch

// Phase 223 gap fixes: league pact echo, Ava's charge/ammo
// sparing and per-event random-event rewards.
//
//   - league:pact-echo-hit was asked by Nature's recurve /
//     Drygore blowpipe (batch190) with no answerer and no
//     echo producer: the guard could never trip, and a
//     Demonic Pacts echo hit did not exist. LeagueMode now
//     holds the pact choice, produces the echo hit and
//     answers the query for marked hits.
//   - combat:consume-charge and ranged:ammo-saving were
//     asked (charged weapons, chinchompas) with no
//     answerer, so Ava's devices recovered fired arrows
//     but never spared a thrown chinchompa or a ranged
//     charged weapon's charge. AvasAccumulator answers
//     both at its recovery rate.
//   - Every random event paid the same reward core (a
//     mystery-box chance); Maze/Pillory and the rest now
//     pay a per-event coin table beside it.

import (
	"math/rand"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// randFloat223 is the batch's random source; tests pin it.
var randFloat223 = rand.Float64

// --- League pact echo -------------------------------------------------------

const leaguePactAttr223 = "league:pact"

// leaguePact223 is the player's chosen Demonic Pact (""
// for none). Only league characters hold a pact.
func leaguePact223(p *game.Player) string {
	if leagueOf201(p) == 0 {
		return ""
	}
	pact, _ := p.GetAttribute(leaguePactAttr223).(string)
	return strings.ToLower(strings.TrimSpace(pact))
}

// leagueSetPact223 is the ::league pact core: "echo",
// "leech", "sparing" (Phase 224), "siphon", "momentum"
// (Phase 225), "swift", "greed" (Phase 226), "fury",
// "ward" (Phase 227), "aegis", "precision" (Phase 228),
// "focus", "sorcery" (Phase 229), "devotion",
// "endurance" (Phase 230), "vitality", "reaper"
// (Phase 231), "delver", "forager" (Phase 232),
// "angler", "trapper" (Phase 233), "pilferer",
// "runesmith" (Phase 234), "alchemist", "artisan"
// (Phase 235), "chef", "forger" (Phase 236), "pyre", "fletcher"
// (Phase 237), "grove", "mason" (Phase 238), or "none".
// Returns ""
// on success, else the refusal.
func leagueSetPact223(p *game.Player, name string) string {
	if leagueOf201(p) == 0 {
		return "League progression only applies to league characters."
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "echo", "leech", "sparing", "siphon", "momentum", "swift", "greed", "fury", "ward", "aegis", "precision", "focus", "sorcery", "devotion", "endurance", "vitality", "reaper", "delver", "forager", "angler", "trapper", "pilferer", "runesmith", "alchemist", "artisan", "chef", "forger", "pyre", "fletcher", "grove", "mason":
		p.SetAttribute(leaguePactAttr223,
			strings.ToLower(strings.TrimSpace(name)))
		return ""
	case "none", "":
		p.SetAttribute(leaguePactAttr223, "")
		return ""
	}
	return "Unknown pact. Pacts: echo, leech, sparing, siphon, momentum, swift, greed, fury, ward, aegis, precision, focus, sorcery, devotion, endurance, vitality, reaper, delver, forager, angler, trapper, pilferer, runesmith, alchemist, artisan, chef, forger, pyre, fletcher, grove, mason, none."
}

// pactEchoHits223 marks queued echo hits so the
// league:pact-echo-hit answerer (and the producer's own
// no-re-echo guard) can recognise them. Entries are
// dropped when the echo resolves.
var pactEchoHits223 sync.Map // *game.PendingHit -> bool

// pactEchoDamage223 is the echo hit's fixed damage (core
// table): half the original hit's total, at least 1.
func pactEchoDamage223(total int) int {
	if total <= 0 {
		return 0
	}
	if half := total / 2; half > 0 {
		return half
	}
	return 1
}

// pactEchoProduce223 queues the echo of a landed hit for
// an echo-pact league character. Echo hits never echo
// again, and weapon procs that ask league:pact-echo-hit
// (Nature's recurve, Drygore blowpipe) skip them. True
// when an echo was queued.
func pactEchoProduce223(event *plugins.CombatHitResolvedEvent) bool {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return false
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || !hit.IsAccurate() ||
		leaguePact223(p) != "echo" {
		return false
	}
	if _, echo := pactEchoHits223.Load(hit); echo {
		pactEchoHits223.Delete(hit)
		return false
	}
	damage := pactEchoDamage223(hit.TotalDamage())
	if damage <= 0 || hit.CombatMethod() == nil {
		return false
	}
	noXP := false
	echo := game.NewPendingHitConfig(event.Attacker, event.Target,
		hit.CombatMethod(), game.PendingHitConfig{
			Delay:        1,
			Damage:       &damage,
			StatusDamage: true,
			Experience:   &noXP,
		})
	pactEchoHits223.Store(echo, true)
	game.AddPendingHit(echo)
	return true
}

// answerPactEcho223 answers league:pact-echo-hit {hit,
// echo}: echo is true only for a marked echo hit.
func answerPactEcho223(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	hit, _ := req["hit"].(*game.PendingHit)
	if hit == nil {
		return
	}
	_, echo := pactEchoHits223.Load(hit)
	req["echo"] = echo
}

func registerLeaguePact223(api *plugins.Api) {
	api.PersistAttribute(leaguePactAttr223, "")
	api.OnCustomEvent("league:pact-echo-hit", answerPactEcho223)
	api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
		pactEchoProduce223(event)
	})
}

// --- Ava's charge/ammo sparing ----------------------------------------------

// avaChargeWeapons223 are the ranged charged weapons whose
// charge Ava's devices can spare (venator bow, webweaver
// bow, Tonalztics of Ralos; charged ids from their
// chargeWeapon192 pairs). Melee/magic charges are not
// ammunition and are never spared.
var avaChargeWeapons223 = map[int]bool{
	27610: true, 30434: true, // venator bow
	27655: true, // webweaver bow
	28922: true, // Tonalztics of Ralos
}

// avaSpares223 rolls Ava's recovery rate for one unit.
func avaSpares223(p *game.Player) bool {
	recovery := avaRecovery(p)
	return recovery > 0 && randFloat223()*100 < float64(recovery)
}

// answerConsumeCharge223 answers combat:consume-charge
// {player, itemId, skip, extra}: a worn Ava's device may
// spare a ranged charged weapon's charge.
func answerConsumeCharge223(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	p, _ := req["player"].(*game.Player)
	if p == nil || !avaChargeWeapons223[attrNumber(req["itemId"])] {
		return
	}
	if avaSpares223(p) {
		req["skip"] = true
	}
}

// answerAmmoSaving223 answers ranged:ammo-saving {player,
// itemId, amount, saved, extra}: each thrown unit rolls
// Ava's recovery rate independently.
func answerAmmoSaving223(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	p, _ := req["player"].(*game.Player)
	amount := attrNumber(req["amount"])
	if p == nil || amount <= 0 {
		return
	}
	saved := 0
	for range amount {
		if avaSpares223(p) {
			saved++
		}
	}
	if saved > 0 {
		req["saved"] = attrNumber(req["saved"]) + saved
	}
}

func registerAvaSaving223(api *plugins.Api) {
	api.OnCustomEvent("combat:consume-charge", answerConsumeCharge223)
	api.OnCustomEvent("ranged:ammo-saving", answerAmmoSaving223)
}

// --- Per-event random-event rewards -----------------------------------------

// randomRewardCoins223 is the per-event coin table (core
// table): the scene events pay most, the talk-to events
// least. Unknown kinds pay the talk-to rate.
func randomRewardCoins223(kind string) int {
	switch kind {
	case "maze":
		return 2000
	case "pillory", "evil-bob":
		return 1500
	case "mime", "drill-demon", "gravedigger":
		return 1000
	case "genie", "plant":
		return 750
	}
	return 500
}

// randomReward223 pays the per-event coin reward beside
// the shared mystery-box core; returns the coins paid.
func randomReward223(p *game.Player, kind string) int {
	if p == nil {
		return 0
	}
	coins := randomRewardCoins223(kind)
	give194(p, 995, coins)
	return coins
}
