package smallbatch

// Phase 227 gap fixes: Last Man Standing alive registry
// and last-standing win, fury/ward Demonic Pacts and the
// Clan Wars battle scoreboard.
//
//   - Last Man Standing tracked no shared alive count and
//     never ended: joining set a flag, defeat cleared it,
//     but last-man-standing:wins was never incremented.
//     Joins now register, defeat/logout removes, the last
//     fighter standing wins, and ::lms score /
//     last-man-standing:scoreboard report the game; the
//     fog/load-out scene remains a named gap.
//   - Only echo/leech/sparing/siphon/momentum/swift/greed
//     pacts existed (Phases 223-226); ::league pact
//     refused the rest. Fury (Strength boost) and ward
//     (brief poison/venom protection) join them on the
//     same landed-hit seam.
//   - Clan Wars tracked per-clan fighters and clan wins
//     with no scoreboard, and a logout mid-battle left a
//     ghost fighter blocking the win. ::clanwars score /
//     clan-wars:scoreboard now report the battle and
//     logout removes the fighter; the arena scene remains
//     a named gap.

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Last Man Standing alive registry / win ---------------------------------

var (
	lmsMu227    sync.Mutex
	lmsAlive227 = map[string]*game.Player{} // username -> fighter
	lmsPeak227  int                         // most fighters this game
)

// lmsWinPoints227 is the last-standing win bonus (core
// table), beside the 10 points per kill.
const lmsWinPoints227 = 50

// lmsJoin227 registers a lobby join in the shared alive
// count; a rejoin is idempotent. Returns the alive count.
func lmsJoin227(p *game.Player) int {
	if p == nil {
		return 0
	}
	lmsMu227.Lock()
	defer lmsMu227.Unlock()
	lmsAlive227[p.Username] = p
	if len(lmsAlive227) > lmsPeak227 {
		lmsPeak227 = len(lmsAlive227)
	}
	return len(lmsAlive227)
}

// lmsLeave227 removes a fighter (defeat or logout). When
// the removal leaves exactly one fighter from a game that
// peaked at two or more, that survivor is returned as the
// winner and the registry resets; a solo entrant who
// leaves wins nothing and the peak resets with the empty
// registry.
func lmsLeave227(p *game.Player) *game.Player {
	if p == nil {
		return nil
	}
	lmsMu227.Lock()
	defer lmsMu227.Unlock()
	if _, ok := lmsAlive227[p.Username]; !ok {
		return nil
	}
	delete(lmsAlive227, p.Username)
	if len(lmsAlive227) == 0 {
		lmsPeak227 = 0
		return nil
	}
	if len(lmsAlive227) == 1 && lmsPeak227 >= 2 {
		for _, survivor := range lmsAlive227 {
			lmsAlive227 = map[string]*game.Player{}
			lmsPeak227 = 0
			return survivor
		}
	}
	return nil
}

// lmsAwardWin227 pays the last-standing win: wins counter,
// points bonus, inside flag cleared, event emitted.
func lmsAwardWin227(api *plugins.Api, winner *game.Player) {
	if winner == nil {
		return
	}
	winner.SetAttribute("last-man-standing:inside", false)
	points := attrInt194(winner, "last-man-standing:points") +
		lmsWinPoints227
	winner.SetAttribute("last-man-standing:points", points)
	killCount195(winner, "last-man-standing:wins",
		"Last Man Standing")
	winner.SendMessage(fmt.Sprintf(
		"You are the last one standing. Points: %d (%s).",
		points, lmsRank199(points)))
	if api != nil {
		api.EmitCustomEvent("last-man-standing:won",
			map[string]any{"player": winner, "points": points})
	}
}

// lmsDefeated227 is the defeat hook: the victim leaves
// the registry and a lone survivor wins the game.
func lmsDefeated227(api *plugins.Api, victim *game.Player) {
	if winner := lmsLeave227(victim); winner != nil {
		lmsAwardWin227(api, winner)
	}
}

// lmsScoreboard227 is the scoreboard snapshot: fighters
// alive, and the asking player's standing.
func lmsScoreboard227(p *game.Player) map[string]any {
	lmsMu227.Lock()
	alive := len(lmsAlive227)
	inside := false
	if p != nil {
		_, inside = lmsAlive227[p.Username]
	}
	lmsMu227.Unlock()
	board := map[string]any{
		"alive": alive, "inside": inside,
		"points": 0, "wins": 0, "rank": lmsRank199(0),
	}
	if p != nil {
		points := attrInt194(p, "last-man-standing:points")
		board["points"] = points
		board["wins"] = attrInt194(p, "last-man-standing:wins")
		board["rank"] = lmsRank199(points)
	}
	return board
}

// lmsScoreboardLine227 renders the scoreboard for chat.
func lmsScoreboardLine227(p *game.Player) string {
	board := lmsScoreboard227(p)
	line := fmt.Sprintf(
		"Last Man Standing: %d fighter(s) alive. You have %d points (%s), %d wins.",
		board["alive"], board["points"], board["rank"],
		board["wins"])
	if inside, _ := board["inside"].(bool); inside {
		line += " You are in the game."
	}
	return line
}

// lmsReset227 clears the registry (tests).
func lmsReset227() {
	lmsMu227.Lock()
	defer lmsMu227.Unlock()
	lmsAlive227 = map[string]*game.Player{}
	lmsPeak227 = 0
}

func registerLMS227(api *plugins.Api) {
	// last-man-standing:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("last-man-standing:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range lmsScoreboard227(p) {
				req[key] = value
			}
		})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		event.Player.SetAttribute(
			"last-man-standing:inside", false)
		lmsDefeated227(api, event.Player)
	})
}

// lmsCommand227 is the ::lms core: "score" (or
// "scoreboard") reports the scoreboard, anything else the
// points/rank line. True when the scoreboard was reported.
func lmsCommand227(p *game.Player, tail string) bool {
	switch strings.ToLower(strings.TrimSpace(tail)) {
	case "score", "scoreboard":
		p.SendMessage(lmsScoreboardLine227(p))
		return true
	}
	return false
}

// --- Fury / ward pacts ------------------------------------------------------

// pactFuryCap227 is the fury pact's Strength boost cap
// above max level (core table).
const pactFuryCap227 = 5

// pactFury227 raises current Strength by 1 for a
// fury-pact league character's landed accurate hit,
// capped at max+pactFuryCap227 and never lowering a
// higher boost. Returns the boost gained.
func pactFury227(event *plugins.CombatHitResolvedEvent) int {
	p, hit := pactHit225(event, "fury")
	if p == nil || hit.TotalDamage() <= 0 {
		return 0
	}
	skills := p.Skills()
	if skills == nil {
		return 0
	}
	capLevel := skills.MaxLevel(game.SkillStrength) +
		pactFuryCap227
	before := skills.CurrentLevel(game.SkillStrength)
	if before >= capLevel {
		return 0
	}
	skills.IncreaseCurrentLevel(game.SkillStrength, 1, capLevel)
	return skills.CurrentLevel(game.SkillStrength) - before
}

// pactWardSeconds227 is the ward pact's brief poison and
// venom protection per landed hit (core table).
const pactWardSeconds227 = 10

// pactWard227 grants brief poison+venom protection for a
// ward-pact league character's landed accurate hit. True
// when protection was granted.
func pactWard227(event *plugins.CombatHitResolvedEvent) bool {
	p, hit := pactHit225(event, "ward")
	if p == nil || hit.TotalDamage() <= 0 || p.GetCombat() == nil {
		return false
	}
	p.GetCombat().PoisonClock().ProtectBriefly(
		pactWardSeconds227, true)
	return true
}

func registerLeaguePacts227(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactFury227(event)
			pactWard227(event)
		})
}

// --- Clan Wars battle scoreboard --------------------------------------------

// clanWarsScoreboard227 is the scoreboard snapshot:
// clans in battle, total fighters, the leading clan (""
// on a tie or no battle), and the asking player's clan,
// its fighters/wins, and their personal wins.
func clanWarsScoreboard227(p *game.Player) map[string]any {
	clanWars199.mu.Lock()
	counts := map[string]int{}
	total := 0
	for clan, members := range clanWars199.members {
		if len(members) == 0 {
			continue
		}
		counts[clan] = len(members)
		total += len(members)
	}
	wins := map[string]int{}
	for clan, n := range clanWars199.wins {
		wins[clan] = n
	}
	clanWars199.mu.Unlock()
	leader, best, tied := "", 0, false
	names := make([]string, 0, len(counts))
	for clan := range counts {
		names = append(names, clan)
	}
	sort.Strings(names)
	for _, clan := range names {
		switch {
		case counts[clan] > best:
			leader, best, tied = clan, counts[clan], false
		case counts[clan] == best:
			tied = true
		}
	}
	if tied {
		leader = ""
	}
	board := map[string]any{
		"clan": "", "fighting": 0, "clans": len(counts),
		"totalFighting": total, "leader": leader,
		"clanWins": 0, "wins": 0,
	}
	if p != nil {
		clan, _ := p.GetAttribute("clans:own").(string)
		board["clan"] = clan
		board["fighting"] = counts[clan]
		board["clanWins"] = wins[clan]
		board["wins"] = attrInt194(p, "clan-wars:wins")
	}
	return board
}

// clanWarsScoreboardLine227 renders the scoreboard.
func clanWarsScoreboardLine227(p *game.Player) string {
	board := clanWarsScoreboard227(p)
	line := fmt.Sprintf(
		"Clan Wars: %d clan(s), %d fighting.",
		board["clans"], board["totalFighting"])
	if leader, _ := board["leader"].(string); leader != "" {
		line += fmt.Sprintf(" %s leads.", leader)
	} else if board["totalFighting"].(int) > 0 {
		line += " The clans are level."
	}
	if clan, _ := board["clan"].(string); clan != "" {
		line += fmt.Sprintf(
			" Your clan %s: %d fighting, %d clan wins; your wins: %d.",
			clan, board["fighting"], board["clanWins"],
			board["wins"])
	}
	return line
}

// clanWarsLogout227 removes a fighter who logs out
// mid-battle, so no ghost blocks the win. Returns the
// clan's remaining fighters, or -1 when not in battle.
func clanWarsLogout227(p *game.Player) int {
	if p == nil || !attrBool194(p, "clan-wars:inside") {
		return -1
	}
	p.SetAttribute("clan-wars:inside", false)
	clan, _ := p.GetAttribute("clans:own").(string)
	if clan == "" {
		return -1
	}
	return clanWars199.leave(clan, p.Username)
}

func registerClanWars227(api *plugins.Api) {
	// clan-wars:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("clan-wars:scoreboard", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		for key, value := range clanWarsScoreboard227(p) {
			req[key] = value
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			clanWarsLogout227(event.Player)
		}
	})
}

// clanWarsCommand227 is the ::clanwars core: "score" (or
// "scoreboard") reports the scoreboard, anything else the
// modes/wins line. True when the scoreboard was reported.
func clanWarsCommand227(p *game.Player, tail string) bool {
	switch strings.ToLower(strings.TrimSpace(tail)) {
	case "score", "scoreboard":
		p.SendMessage(clanWarsScoreboardLine227(p))
		return true
	}
	return false
}
