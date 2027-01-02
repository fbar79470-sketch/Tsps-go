package smallbatch

// Phase 228 gap fixes: aegis/precision Demonic Pacts, the
// TzHaar Fight Pits scoreboard and the Barbarian Assault
// scoreboard.
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward pacts existed (Phases 223-227);
//     ::league pact refused the rest. Aegis (Defence
//     boost) and precision (Attack boost) join them on
//     the same landed-hit seam.
//   - Fight Pits tracked participants/champion in-process
//     with no scoreboard and no wins counter, and a
//     logout mid-round left a ghost participant blocking
//     the champion. ::fightpits / fight-pits:scoreboard
//     now report the round, crowns count wins, and logout
//     removes the fighter; the arena scene remains a
//     named gap.
//   - Barbarian Assault tracked per-role honour points/
//     levels and queen kills with no scoreboard outside
//     the reward dialogue. ::ba /
//     barbarian-assault:scoreboard now report them; the
//     private arena scene remains a named gap.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Aegis / precision pacts ------------------------------------------------

// pactBoostCap228 is the aegis/precision boost cap above
// max level (core table, beside fury's Phase 227 cap).
const pactBoostCap228 = 5

// pactBoost228 raises one skill by 1 for a pact league
// character's landed accurate hit, capped at
// max+pactBoostCap228 and never lowering a higher boost.
// Returns the boost gained.
func pactBoost228(event *plugins.CombatHitResolvedEvent,
	pact string, skill int) int {
	p, hit := pactHit225(event, pact)
	if p == nil || hit.TotalDamage() <= 0 {
		return 0
	}
	skills := p.Skills()
	if skills == nil {
		return 0
	}
	capLevel := skills.MaxLevel(skill) + pactBoostCap228
	before := skills.CurrentLevel(skill)
	if before >= capLevel {
		return 0
	}
	skills.IncreaseCurrentLevel(skill, 1, capLevel)
	return skills.CurrentLevel(skill) - before
}

// pactAegis228 is the aegis pact: Defence +1 per landed
// hit.
func pactAegis228(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "aegis", game.SkillDefence)
}

// pactPrecision228 is the precision pact: Attack +1 per
// landed hit.
func pactPrecision228(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "precision", game.SkillAttack)
}

func registerLeaguePacts228(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactAegis228(event)
			pactPrecision228(event)
		})
}

// --- TzHaar Fight Pits scoreboard -------------------------------------------

const fightPitsWinsAttr228 = "fight-pits:wins"

// fightPitsScoreboard228 is the scoreboard snapshot: the
// champion, participants waiting/fighting, whether a
// round is active, and the asking player's standing.
func fightPitsScoreboard228(p *game.Player) map[string]any {
	fightPits194.Lock()
	board := map[string]any{
		"champion":     fightPits194.champion,
		"participants": len(fightPits194.participants),
		"active":       fightPits194.active,
		"inside":       false,
		"wins":         0,
	}
	if p != nil {
		board["inside"] = fightPits194.participants[p]
	}
	fightPits194.Unlock()
	if p != nil {
		board["wins"] = attrInt194(p, fightPitsWinsAttr228)
	}
	return board
}

// fightPitsScoreboardLine228 renders the scoreboard.
func fightPitsScoreboardLine228(p *game.Player) string {
	board := fightPitsScoreboard228(p)
	state := "waiting"
	if active, _ := board["active"].(bool); active {
		state = "fighting"
	}
	line := fmt.Sprintf(
		"Fight Pits: champion %s, %d participant(s) %s. Your wins: %d.",
		board["champion"], board["participants"], state,
		board["wins"])
	if inside, _ := board["inside"].(bool); inside {
		line += " You are in the round."
	}
	return line
}

// fightPitsLogout228 removes a participant who logs out
// mid-round, so no ghost blocks the champion: a lone
// survivor of an active round is crowned, an emptied
// round deactivates. Returns the remaining participants,
// or -1 when not a participant.
func fightPitsLogout228(p *game.Player) int {
	if p == nil {
		return -1
	}
	fightPits194.Lock()
	if !fightPits194.participants[p] {
		fightPits194.Unlock()
		return -1
	}
	delete(fightPits194.participants, p)
	remaining := make([]*game.Player, 0,
		len(fightPits194.participants))
	for participant := range fightPits194.participants {
		remaining = append(remaining, participant)
	}
	active := fightPits194.active
	if len(remaining) == 0 {
		fightPits194.active = false
	}
	fightPits194.Unlock()
	if active && len(remaining) == 1 {
		fightPitsChampion194(remaining[0])
	}
	return len(remaining)
}

func registerFightPits228(api *plugins.Api) {
	api.PersistAttribute(fightPitsWinsAttr228, 0)
	api.RegisterCommand("fightpits",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				fightPitsScoreboardLine228(event.Player))
			return true
		}, game.RightsNone, "Fight Pits scoreboard")
	// fight-pits:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("fight-pits:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range fightPitsScoreboard228(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			fightPitsLogout228(event.Player)
		}
	})
}

// --- Barbarian Assault scoreboard -------------------------------------------

// baScoreboard228 is the scoreboard snapshot: the asking
// player's current role/wave, queen kills, and per-role
// honour points/levels with the points total.
func baScoreboard228(p *game.Player) map[string]any {
	points := map[string]int{}
	levels := map[string]int{}
	total := 0
	for _, role := range baRoles197 {
		levels[role] = 1
		if p != nil {
			points[role] = baPoints197(p, role)
			if level := attrInt194(p,
				"barbarian-assault:level-"+role); level > 0 {
				levels[role] = level
			}
		}
		total += points[role]
	}
	board := map[string]any{
		"role": "", "wave": 0, "queenKills": 0,
		"totalPoints": total, "points": points,
		"levels": levels,
	}
	if p != nil {
		role, _ := p.GetAttribute(
			"barbarian-assault:role").(string)
		board["role"] = role
		board["wave"] = attrInt194(p, "barbarian-assault:wave")
		board["queenKills"] = attrInt194(p,
			"barbarian-assault:queen-kills")
	}
	return board
}

// baScoreboardLine228 renders the scoreboard for chat.
func baScoreboardLine228(p *game.Player) string {
	board := baScoreboard228(p)
	points, _ := board["points"].(map[string]int)
	levels, _ := board["levels"].(map[string]int)
	parts := make([]string, 0, len(baRoles197))
	for _, role := range baRoles197 {
		parts = append(parts, fmt.Sprintf("%s %d (level %d)",
			role, points[role], levels[role]))
	}
	line := fmt.Sprintf(
		"Barbarian Assault: %s. Total %d honour points, %d queen kill(s).",
		strings.Join(parts, ", "), board["totalPoints"],
		board["queenKills"])
	if role, _ := board["role"].(string); role != "" {
		line += fmt.Sprintf(" You are the %s on wave %d.",
			role, board["wave"])
	}
	return line
}

func registerBarbarianAssault228(api *plugins.Api) {
	api.RegisterCommand("ba",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				baScoreboardLine228(event.Player))
			return true
		}, game.RightsNone, "Barbarian Assault scoreboard")
	// barbarian-assault:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("barbarian-assault:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range baScoreboard228(p) {
				req[key] = value
			}
		})
}
