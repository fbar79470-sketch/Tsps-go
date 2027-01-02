package smallbatch

// Phase 229 gap fixes: focus/sorcery Demonic Pacts, the
// Bounty Hunter scoreboard and the Mage Training Arena
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision pacts existed (Phases
//     223-228); ::league pact refused the rest, and the
//     Ranged/Magic boosts had no pact beside Strength/
//     Defence/Attack. Focus (Ranged) and sorcery (Magic)
//     join them on the same landed-hit seam.
//   - Bounty Hunter tracked points/emblem/target with no
//     scoreboard, no kill/death counters, and a logout
//     inside the crater left the inside flag and target
//     set for the next session. ::bountyhunter score /
//     bounty-hunter:scoreboard now report the standing,
//     kills/target kills/deaths count, and logout clears
//     the crater state; the crater scene remains a named
//     gap.
//   - Mage Training Arena tracked per-room Pizazz Points
//     with no scoreboard outside the rewards dialogue.
//     ::mta / mage-training-arena:scoreboard now report
//     them and which headline rewards are affordable; the
//     room scenes remain named gaps.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Focus / sorcery pacts --------------------------------------------------

// pactFocus229 is the focus pact: Ranged +1 per landed
// hit, capped like aegis/precision (Phase 228).
func pactFocus229(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "focus", game.SkillRanged)
}

// pactSorcery229 is the sorcery pact: Magic +1 per landed
// hit.
func pactSorcery229(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "sorcery", game.SkillMagic)
}

func registerLeaguePacts229(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactFocus229(event)
			pactSorcery229(event)
		})
}

// --- Bounty Hunter scoreboard -----------------------------------------------

const (
	bhKillsAttr229       = "bounty-hunter:kills"
	bhTargetKillsAttr229 = "bounty-hunter:target-kills"
	bhDeathsAttr229      = "bounty-hunter:deaths"
)

// bhScoreboard229 is the scoreboard snapshot: the asking
// player's points, emblem tier and its coin value, current
// target, crater standing, teleport unlock and counters.
func bhScoreboard229(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "emblemTier": 0, "emblemValue": 0,
		"target": "", "inside": false,
		"teleportUnlocked": false,
		"kills":            0, "targetKills": 0, "deaths": 0,
	}
	if p == nil {
		return board
	}
	tier := attrInt194(p, bhEmblemAttr199)
	target, _ := p.GetAttribute(bhTargetAttr199).(string)
	board["points"] = attrInt194(p, bhPointsAttr199)
	board["emblemTier"] = tier
	board["emblemValue"] = bhEmblemValue199(tier)
	board["target"] = target
	board["inside"] = attrBool194(p, bhInsideAttr199)
	board["teleportUnlocked"] = attrBool194(p, bhTeleportUnlock)
	board["kills"] = attrInt194(p, bhKillsAttr229)
	board["targetKills"] = attrInt194(p, bhTargetKillsAttr229)
	board["deaths"] = attrInt194(p, bhDeathsAttr229)
	return board
}

// bhScoreboardLine229 renders the scoreboard for chat.
func bhScoreboardLine229(p *game.Player) string {
	board := bhScoreboard229(p)
	line := fmt.Sprintf(
		"Bounty Hunter: %d point(s), emblem tier %d (%d coins), %d kill(s) (%d target), %d death(s).",
		board["points"], board["emblemTier"],
		board["emblemValue"], board["kills"],
		board["targetKills"], board["deaths"])
	if target, _ := board["target"].(string); target != "" {
		line += " Target: " + target + "."
	}
	if inside, _ := board["inside"].(bool); inside {
		line += " You are in the crater."
	}
	if unlocked, _ := board["teleportUnlocked"].(bool); unlocked {
		line += " Target teleport unlocked."
	}
	return line
}

// bhCommand229 is the ::bountyhunter core: "score" (or
// "scoreboard") reports the scoreboard, anything else the
// points/emblem line. True when the scoreboard was
// reported.
func bhCommand229(p *game.Player, tail string) bool {
	switch strings.ToLower(strings.TrimSpace(tail)) {
	case "score", "scoreboard":
		p.SendMessage(bhScoreboardLine229(p))
		return true
	}
	return false
}

// bhDeath229 counts a crater death for the victim and
// clears their target; returns the death total, or -1
// when the victim was not inside.
func bhDeath229(p *game.Player) int {
	if p == nil || !attrBool194(p, bhInsideAttr199) {
		return -1
	}
	deaths := attrInt194(p, bhDeathsAttr229) + 1
	p.SetAttribute(bhDeathsAttr229, deaths)
	p.SetAttribute(bhTargetAttr199, "")
	return deaths
}

// bhLogout229 clears the crater state on logout so no
// ghost inside flag or stale target survives the session.
// True when the player was inside.
func bhLogout229(p *game.Player) bool {
	if p == nil || !attrBool194(p, bhInsideAttr199) {
		return false
	}
	p.SetAttribute(bhInsideAttr199, false)
	p.SetAttribute(bhTargetAttr199, "")
	return true
}

func registerBountyHunter229(api *plugins.Api) {
	api.PersistAttribute(bhKillsAttr229, 0)
	api.PersistAttribute(bhTargetKillsAttr229, 0)
	api.PersistAttribute(bhDeathsAttr229, 0)
	// bounty-hunter:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("bounty-hunter:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range bhScoreboard229(p) {
				req[key] = value
			}
		})
	api.OnPlayerDefeated(
		func(event *plugins.PlayerDefeatedEvent) {
			if event != nil {
				bhDeath229(event.Victim)
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			bhLogout229(event.Player)
		}
	})
}

// --- Mage Training Arena scoreboard -----------------------------------------

// mtaScoreboard229 is the scoreboard snapshot: per-room
// Pizazz Points with the total, the progress-hat and
// Bones to Peaches flags, and which headline rewards the
// asking player can currently afford.
func mtaScoreboard229(p *game.Player) map[string]any {
	points := map[string]int{}
	total := 0
	for _, kind := range mtaPointTypes196 {
		if p != nil {
			points[kind] = mtaPoints196(p, kind)
		}
		total += points[kind]
	}
	affordable := []string{}
	if p != nil {
		for _, reward := range mtaRewards196 {
			if mtaCanAfford196(p, reward.costs) {
				affordable = append(affordable, reward.name)
			}
		}
	}
	board := map[string]any{
		"points": points, "totalPoints": total,
		"hatGiven": false, "bonesToPeaches": false,
		"affordable": affordable,
	}
	if p != nil {
		board["hatGiven"] = attrBool194(p,
			"mage-training-arena:hat-given")
		board["bonesToPeaches"] = attrBool194(p,
			"mage-training-arena:bones-to-peaches")
	}
	return board
}

// mtaScoreboardLine229 renders the scoreboard for chat.
func mtaScoreboardLine229(p *game.Player) string {
	board := mtaScoreboard229(p)
	points, _ := board["points"].(map[string]int)
	parts := make([]string, 0, len(mtaPointTypes196))
	for _, kind := range mtaPointTypes196 {
		parts = append(parts, fmt.Sprintf("%s %d",
			kind, points[kind]))
	}
	line := fmt.Sprintf(
		"Mage Training Arena: %s. Total %d Pizazz Points.",
		strings.Join(parts, ", "), board["totalPoints"])
	if affordable, _ := board["affordable"].([]string); len(affordable) > 0 {
		line += " Affordable: " +
			strings.Join(affordable, ", ") + "."
	}
	if learned, _ := board["bonesToPeaches"].(bool); learned {
		line += " Bones to Peaches learned."
	}
	return line
}

func registerMageTrainingArena229(api *plugins.Api) {
	api.RegisterCommand("mta",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				mtaScoreboardLine229(event.Player))
			return true
		}, game.RightsNone, "Mage Training Arena scoreboard")
	// mage-training-arena:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("mage-training-arena:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range mtaScoreboard229(p) {
				req[key] = value
			}
		})
}
