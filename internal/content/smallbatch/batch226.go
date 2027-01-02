package smallbatch

// Phase 226 gap fixes: locked league region walking gate,
// swift/greed Demonic Pacts and the Soul Wars souls
// scoreboard.
//
//   - ::league travel refused locked regions (Phase 224)
//     but walking across a locked border was ungated.
//   - Only echo/leech/sparing/siphon/momentum pacts existed
//     (Phases 223-225); ::league pact refused the rest.
//     Swift (run energy) and greed (coins) join them on
//     the same landed-hit seam.
//   - Soul Wars tracked no team souls score and no in-game
//     counts, so neither side could see the game state.
//     Portal joins now register, souls can be offered, and
//     ::soulwars score / soul-wars:scoreboard report it;
//     the avatar/graveyard scene remains a named gap.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Locked league region walking gate --------------------------------------

// leagueRegionBox226 is one region's surface bounding box
// (core table, approximate borders). Boxes are checked in
// order; the first match wins, so overlaps resolve toward
// the region listed first. Tiles in no box (underground,
// instances, unlisted islands) classify as "" and stay
// open.
type leagueRegionBox226 struct {
	region     string
	minX, maxX int
	minY, maxY int
}

var leagueRegionBoxes226 = []leagueRegionBox226{
	{"Wilderness", 2940, 3399, 3490, 3968},
	{"Fremennik", 2300, 2939, 3550, 3968},
	{"Tirannwn", 2050, 2399, 3000, 3450},
	{"Kourend", 1200, 1899, 3400, 3968},
	{"Varlamore", 1200, 1899, 2850, 3399},
	{"Morytania", 3400, 3968, 3100, 3968},
	{"Karamja", 2700, 3079, 2700, 3219},
	{"Kandarin", 2400, 2950, 3000, 3549},
	{"Kharidian Desert", 3270, 3968, 2550, 3249},
	{"Asgarnia", 2900, 3080, 3220, 3519},
	{"Misthalin", 3081, 3399, 3100, 3519},
}

// leagueRegionAt226 classifies a surface tile into its
// league region, or "" when unclassified (including every
// non-surface plane).
func leagueRegionAt226(loc game.Location) string {
	if loc.Z != 0 {
		return ""
	}
	for _, box := range leagueRegionBoxes226 {
		if loc.X >= box.minX && loc.X <= box.maxX &&
			loc.Y >= box.minY && loc.Y <= box.maxY {
			return box.region
		}
	}
	return ""
}

// leagueBorder226 is the walking gate core: a league
// character crossing into a locked region from an unlocked
// or unclassified tile is put back on the tile they crossed
// from, their route is cleared and league:region-blocked
// is emitted. A character already inside a locked region
// is never trapped — crossings out of it, or between locked
// regions, stay open. Non-league characters are never
// gated. True when the crossing was blocked.
func leagueBorder226(api *plugins.Api,
	event *plugins.PlayerMapSquareChangeEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if leagueOf201(p) == 0 {
		return false
	}
	region := leagueRegionAt226(event.Location)
	if region == "" || leagueRegionUnlocked222(p, region) {
		return false
	}
	if from := leagueRegionAt226(event.Previous); from != "" &&
		!leagueRegionUnlocked222(p, from) {
		return false // already inside locked ground: no trap
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.SetLocation(event.Previous)
	p.SendMessage(region + " is locked. Unlock it first: " +
		"::league unlock " + region)
	if api != nil {
		api.EmitCustomEvent("league:region-blocked",
			map[string]any{"player": p, "region": region})
	}
	return true
}

// --- Swift / greed pacts ----------------------------------------------------

// pactSwiftGain226 is the swift pact's run-energy restore
// per landed hit, in percent (core table).
const pactSwiftGain226 = 5

// pactSwift226 restores run energy for a swift-pact league
// character's landed accurate hit, capped at 100. Returns
// the percent restored.
func pactSwift226(event *plugins.CombatHitResolvedEvent) int {
	p, hit := pactHit225(event, "swift")
	if p == nil || hit.TotalDamage() <= 0 {
		return 0
	}
	before := p.GetRunEnergy()
	if before >= 100 {
		return 0
	}
	p.SetRunEnergy(before + pactSwiftGain226)
	return int(p.GetRunEnergy() - before)
}

// pactGreedCoins226 is the greed pact's coin payout (core
// table): a tenth of the landed hit's total, at least 1.
func pactGreedCoins226(total int) int {
	return pactLeechHeal224(total)
}

// pactGreed226 pays coins for a greed-pact league
// character's landed accurate hit. Returns the coins paid.
func pactGreed226(event *plugins.CombatHitResolvedEvent) int {
	p, hit := pactHit225(event, "greed")
	if p == nil {
		return 0
	}
	coins := pactGreedCoins226(hit.TotalDamage())
	if coins <= 0 {
		return 0
	}
	give194(p, 995, coins)
	return coins
}

func registerLeague226(api *plugins.Api) {
	api.OnPlayerMapSquareChange(
		func(event *plugins.PlayerMapSquareChangeEvent) {
			leagueBorder226(api, event)
		})
	api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
		pactSwift226(event)
		pactGreed226(event)
	})
}

// --- Soul Wars souls scoreboard ---------------------------------------------

var (
	soulWarsMu226      sync.Mutex
	soulWarsSouls226   = map[string]int{}    // team -> souls offered
	soulWarsPlayers226 = map[string]int{}    // team -> players inside
	soulWarsTeam226    = map[string]string{} // username -> team
)

// soulWarsJoin226 registers a portal join in the shared
// counts; a rejoin moves the registration to the new team.
func soulWarsJoin226(p *game.Player, team string) {
	if p == nil || (team != "red" && team != "blue") {
		return
	}
	soulWarsMu226.Lock()
	defer soulWarsMu226.Unlock()
	if old := soulWarsTeam226[p.Username]; old != "" &&
		old != team && soulWarsPlayers226[old] > 0 {
		soulWarsPlayers226[old]--
	}
	if soulWarsTeam226[p.Username] != team {
		soulWarsPlayers226[team]++
		soulWarsTeam226[p.Username] = team
	}
}

// soulWarsLeave226 removes a registration; the souls score
// resets when the last registered player leaves.
func soulWarsLeave226(p *game.Player) {
	if p == nil {
		return
	}
	soulWarsMu226.Lock()
	defer soulWarsMu226.Unlock()
	team := soulWarsTeam226[p.Username]
	if team == "" {
		return
	}
	delete(soulWarsTeam226, p.Username)
	if soulWarsPlayers226[team] > 0 {
		soulWarsPlayers226[team]--
	}
	if len(soulWarsTeam226) == 0 {
		soulWarsSouls226 = map[string]int{}
		soulWarsPlayers226 = map[string]int{}
	}
}

// soulWarsOffer226 offers one soul for the player's team
// while inside Soul Wars. Returns the team's new souls
// total, or -1 when the offer is refused.
func soulWarsOffer226(p *game.Player) int {
	if p == nil || !attrBool194(p, "soul-wars:inside") {
		return -1
	}
	team, _ := p.GetAttribute("soul-wars:team").(string)
	if team != "red" && team != "blue" {
		return -1
	}
	soulWarsMu226.Lock()
	defer soulWarsMu226.Unlock()
	soulWarsSouls226[team]++
	return soulWarsSouls226[team]
}

// soulWarsScoreboard226 is the scoreboard snapshot: both
// teams' souls and in-game counts, the leader ("" for
// level), and the asking player's team.
func soulWarsScoreboard226(p *game.Player) map[string]any {
	soulWarsMu226.Lock()
	red, blue := soulWarsSouls226["red"], soulWarsSouls226["blue"]
	redPlayers := soulWarsPlayers226["red"]
	bluePlayers := soulWarsPlayers226["blue"]
	soulWarsMu226.Unlock()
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
		"leader": leader, "team": "",
	}
	if p != nil && attrBool194(p, "soul-wars:inside") {
		board["team"], _ = p.GetAttribute("soul-wars:team").(string)
	}
	return board
}

// soulWarsScoreboardLine226 renders the scoreboard for chat.
func soulWarsScoreboardLine226(p *game.Player) string {
	board := soulWarsScoreboard226(p)
	line := fmt.Sprintf(
		"Soul Wars: red %d soul(s) (%d playing), blue %d soul(s) (%d playing).",
		board["red"], board["redPlayers"],
		board["blue"], board["bluePlayers"])
	switch board["leader"] {
	case "red", "blue":
		line += fmt.Sprintf(" The %s team leads.", board["leader"])
	default:
		line += " The teams are level."
	}
	if team, _ := board["team"].(string); team != "" {
		line += fmt.Sprintf(" You are on the %s team.", team)
	}
	return line
}

// soulWarsReset226 clears the shared score (tests).
func soulWarsReset226() {
	soulWarsMu226.Lock()
	defer soulWarsMu226.Unlock()
	soulWarsSouls226 = map[string]int{}
	soulWarsPlayers226 = map[string]int{}
	soulWarsTeam226 = map[string]string{}
}

func registerSoulWars226(api *plugins.Api) {
	// soul-wars:offer-soul {player, accepted, red, blue}:
	// offers a soul for the player's team while inside.
	api.OnCustomEvent("soul-wars:offer-soul", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		req["accepted"] = soulWarsOffer226(p) >= 0
		board := soulWarsScoreboard226(p)
		req["red"], req["blue"] = board["red"], board["blue"]
	})
	// soul-wars:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("soul-wars:scoreboard", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		for key, value := range soulWarsScoreboard226(p) {
			req[key] = value
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			soulWarsLeave226(event.Player)
		}
	})
}

// soulWarsCommand226 is the ::soulwars core: "score" (or
// "scoreboard") reports the scoreboard, anything else the
// zeal/wins line. True when the scoreboard was reported.
func soulWarsCommand226(p *game.Player, tail string) bool {
	switch strings.ToLower(strings.TrimSpace(tail)) {
	case "score", "scoreboard":
		p.SendMessage(soulWarsScoreboardLine226(p))
		return true
	}
	return false
}
