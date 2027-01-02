package smallbatch

// Phase 224 gap fixes: leech and sparing Demonic Pacts,
// melee/magic charge sparing and league region travel.
//
//   - Only the echo pact existed (Phase 223); ::league pact
//     refused every other pact. Leech and sparing join it.
//   - Crystal halberd / Arclight / tentacle / powered-staff
//     charges asked combat:melee-charge +
//     combat:consume-charge with no answerer for the
//     melee/magic half (Ava's devices own the ranged half,
//     Phase 223). Every asker emits both names with the
//     same query map, so the sparing pact answers only the
//     first name: one roll per swing, never two.
//   - league:region answered (Phase 222) but nothing
//     consumed it; unlocking a region changed nothing a
//     player could use. ::league travel is the consumer.

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// randFloat224 is the batch's random source; tests pin it.
var randFloat224 = rand.Float64

// --- Leech pact -------------------------------------------------------------

// pactLeechHeal224 is the leech pact's heal (core table):
// a tenth of the landed hit's total, at least 1.
func pactLeechHeal224(total int) int {
	if total <= 0 {
		return 0
	}
	if tenth := total / 10; tenth > 0 {
		return tenth
	}
	return 1
}

// pactLeech224 heals a leech-pact league character for a
// landed accurate hit, capped at max Hitpoints (an
// overheal is never lowered). Echo hits never leech.
// Returns the heal applied.
func pactLeech224(event *plugins.CombatHitResolvedEvent) int {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return 0
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || !hit.IsAccurate() ||
		leaguePact223(p) != "leech" {
		return 0
	}
	if _, echo := pactEchoHits223.Load(hit); echo {
		return 0
	}
	heal := pactLeechHeal224(hit.TotalDamage())
	skills := p.Skills()
	if heal <= 0 || skills == nil {
		return 0
	}
	max := skills.MaxLevel(game.SkillHitpoints)
	before := skills.CurrentLevel(game.SkillHitpoints)
	if before >= max {
		return 0
	}
	skills.IncreaseCurrentLevel(game.SkillHitpoints, heal, max)
	return skills.CurrentLevel(game.SkillHitpoints) - before
}

// --- Sparing pact -----------------------------------------------------------

// pactSparingChance224 is the sparing pact's charge-spare
// rate (core table).
const pactSparingChance224 = 25

// answerMeleeCharge224 answers combat:melee-charge
// {player, itemId, skip, extra}: a sparing-pact league
// character may spare a melee/magic weapon's charge.
// Ava's ranged charged weapons are excluded; Phase 223's
// answerer owns those and a swing must not roll twice.
func answerMeleeCharge224(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil || req["skip"] == true {
		return
	}
	p, _ := req["player"].(*game.Player)
	if p == nil || leaguePact223(p) != "sparing" ||
		avaChargeWeapons223[attrNumber(req["itemId"])] {
		return
	}
	if randFloat224()*100 < pactSparingChance224 {
		req["skip"] = true
	}
}

func registerLeaguePacts224(api *plugins.Api) {
	api.OnCustomEvent("combat:melee-charge", answerMeleeCharge224)
	api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
		pactLeech224(event)
	})
}

// --- League region travel ---------------------------------------------------

// leagueCapitals224 is the region travel table (core
// table): each region's capital tile.
var leagueCapitals224 = map[string]game.Location{
	"Misthalin":        {X: 3222, Y: 3218}, // Lumbridge
	"Karamja":          {X: 2924, Y: 3176}, // Musa Point
	"Asgarnia":         {X: 2965, Y: 3380}, // Falador
	"Kandarin":         {X: 2662, Y: 3305}, // Ardougne
	"Kharidian Desert": {X: 3293, Y: 3183}, // Al Kharid
	"Morytania":        {X: 3497, Y: 3487}, // Canifis
	"Tirannwn":         {X: 2348, Y: 3162}, // Lletya
	"Fremennik":        {X: 2660, Y: 3631}, // Rellekka
	"Wilderness":       {X: 3087, Y: 3496}, // Edgeville border
	"Kourend":          {X: 1643, Y: 3671}, // Great Kourend
	"Varlamore":        {X: 1690, Y: 3100}, // Civitas illa Fortis
}

// leagueTravel224 is the ::league travel core: a league
// character teleports to an unlocked region's capital.
// Returns "" on success, else the refusal. Walking across
// a locked region's border is not gated (named gap).
func leagueTravel224(api *plugins.Api, p *game.Player, region string) string {
	if p == nil || leagueOf201(p) == 0 {
		return "League progression only applies to league characters."
	}
	for _, name := range leagueRegions199 {
		if !strings.EqualFold(name, strings.TrimSpace(region)) {
			continue
		}
		if !leagueRegionUnlocked222(p, name) {
			return name + " is locked. Unlock it first: ::league unlock " + name
		}
		p.SetLocation(leagueCapitals224[name])
		p.SendMessage("You travel to " + name + ".")
		if api != nil {
			api.EmitCustomEvent("league:travelled",
				map[string]any{"player": p, "region": name})
		}
		return ""
	}
	return "Unknown region. Regions: " + strings.Join(leagueRegions199, ", ")
}
