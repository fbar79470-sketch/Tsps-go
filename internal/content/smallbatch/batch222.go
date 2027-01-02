package smallbatch

// Phase 222 gap fixes: raid mode reward scaling, Moons
// camp supplies and league region gating.
//
//   - Phase 221 tracked raid modes but a mode completion
//     rolled the normal reward; entry paid full and
//     challenge/hard/expert paid no more than normal.
//   - Phase 220's Neypotzli camp only restored run
//     energy; the camps' supplies had no core.
//   - ::league unlock granted any region free at zero
//     points and nothing answered region-unlocked queries,
//     so no content could gate on regions.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Raid mode reward scaling --------------------------------------------

// raidRewardScale222 is the mode reward multiplier as a
// numerator/denominator pair (core table): entry pays
// half, challenge/hard pay 3/2, expert pays double, a
// normal run pays the base reward.
func raidRewardScale222(mode string) (num, den int) {
	switch mode {
	case "entry":
		return 1, 2
	case "challenge", "hard":
		return 3, 2
	case "expert":
		return 2, 1
	}
	return 1, 1
}

// raidScaledCoins222 scales a coin reward by run mode.
func raidScaledCoins222(coins int, mode string) int {
	num, den := raidRewardScale222(mode)
	return coins * num / den
}

// raidScaledUnique222 scales a unique-drop chance by run
// mode, capped at certainty.
func raidScaledUnique222(chance float64, mode string) float64 {
	num, den := raidRewardScale222(mode)
	scaled := chance * float64(num) / float64(den)
	if scaled > 1 {
		return 1
	}
	return scaled
}

// --- Moons camp supplies ---------------------------------------------------

const moonsSuppliesAttr222 = "moons-of-peril:supplies-claims"

// moonsSupplies222 hands over the Neypotzli camp supplies:
// Hitpoints, Prayer and run energy restored, a prayer
// potion and two monkfish. One claim per lunar-chest
// cycle — the first claim is free, the next needs another
// chest opened — so the camp cannot be farmed. False
// outside Neypotzli, while the camps are shut, or when
// this cycle's supplies are already claimed.
func moonsSupplies222(api *plugins.Api, p *game.Player) bool {
	if p == nil || !inNeypotzli220(p) {
		return false
	}
	if !moonsCampsOpen220(api, p) {
		p.SendMessage("The camps are not open to you yet.")
		return false
	}
	claims := attrInt194(p, moonsSuppliesAttr222)
	if claims > attrInt194(p, "moons-of-peril:chests") {
		p.SendMessage("You have already taken this cycle's camp supplies. Open the lunar chest for more.")
		return false
	}
	p.SetAttribute(moonsSuppliesAttr222, claims+1)
	if skills := p.Skills(); skills != nil {
		for _, skill := range []int{game.SkillHitpoints, game.SkillPrayer} {
			if max := skills.MaxLevel(skill); skills.CurrentLevel(skill) < max {
				skills.IncreaseCurrentLevel(skill, max, max)
			}
		}
	}
	p.SetRunEnergy(100)
	give194(p, 2434, 1) // prayer potion (4)
	give194(p, 7946, 2) // monkfish
	p.SendMessage("You take the camp supplies and recover.")
	if api != nil {
		api.EmitCustomEvent("moons-of-peril:supplies",
			map[string]any{"player": p, "claims": claims + 1})
	}
	return true
}

// --- League region gating --------------------------------------------------

// leagueRegionCost222 is the league-points threshold for
// unlocking the next region, by how many regions are
// already unlocked (core table; the two starters are
// free). Points gate the unlock, they are not spent.
// Zero past the last region.
func leagueRegionCost222(unlocked int) int {
	costs := []int{0, 0, 500, 1500, 3000, 5000, 7500,
		10000, 15000, 20000, 30000}
	if unlocked < 0 {
		return costs[0]
	}
	if unlocked >= len(costs) {
		return 0
	}
	return costs[unlocked]
}

// leagueRegionUnlocked222 reports whether a region is
// unlocked for p: starters always, unknown regions never.
func leagueRegionUnlocked222(p *game.Player, region string) bool {
	if p == nil {
		return false
	}
	known := false
	for _, name := range leagueRegions199 {
		if strings.EqualFold(name, region) {
			known = true
			region = name
			break
		}
	}
	if !known {
		return false
	}
	for _, have := range leagueUnlocked199(p) {
		if have == region {
			return true
		}
	}
	return false
}

// leagueUnlockRegion222 is the ::league unlock core: the
// region must exist, not already be unlocked, and the
// player's league points must meet the unlock-order
// threshold. Returns "" on success, else the refusal.
func leagueUnlockRegion222(p *game.Player, region string) string {
	if p == nil {
		return "No player."
	}
	for _, name := range leagueRegions199 {
		if !strings.EqualFold(name, region) {
			continue
		}
		unlocked := leagueUnlocked199(p)
		for _, have := range unlocked {
			if have == name {
				return name + " is already unlocked."
			}
		}
		cost := leagueRegionCost222(len(unlocked))
		if points := attrInt194(p, "league:points"); points < cost {
			return fmt.Sprintf(
				"Unlocking %s needs %d league points; you have %d.",
				name, cost, points)
		}
		unlocked = append(unlocked, name)
		p.SetAttribute("league:regions", strings.Join(unlocked, ","))
		return ""
	}
	return "Unknown region. Regions: " +
		strings.Join(leagueRegions199, ", ")
}

// registerLeagueRegion222 answers league:region
// {player, region, unlocked} so content can gate on
// region unlocks.
func registerLeagueRegion222(api *plugins.Api) {
	api.OnCustomEvent("league:region", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		region, _ := req["region"].(string)
		req["unlocked"] = leagueRegionUnlocked222(p, region)
	})
}
