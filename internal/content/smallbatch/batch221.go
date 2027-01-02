package smallbatch

// Phase 221 gap fixes: raid mode variants and the
// Trouble Brewing team score (grouping kicked/leaving
// removal is in interfaces/grouping.go).
//
//   - The CoX/ToB/ToA encounter cores tracked no mode, so
//     Challenge/Entry/Hard/Expert completions had no
//     tally and their Combat Achievements monsters never
//     counted. Modes now start from the raid commands,
//     persist a per-mode completion counter, emit the
//     mode CA kill and restore through batch213.
//   - Trouble Brewing brews were a per-player tally and
//     won was brews > 0. Red/blue now share a team score;
//     finishing compares it with the opposing score.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Raid modes -----------------------------------------------------------

type raidMode221 struct {
	key     string
	label   string
	monster string // Combat Achievements monster name
	aliases []string
}

// raidModes221 is the mode table per raid core, keyed by
// the core's completions attribute.
var raidModes221 = map[string][]raidMode221{
	"chambers-of-xeric:completions": {
		{"challenge", "Challenge Mode",
			"Chambers of Xeric: Challenge Mode",
			[]string{"cm", "challenge"}},
	},
	"theatre-of-blood:completions": {
		{"entry", "Entry Mode",
			"Theatre of Blood: Entry Mode",
			[]string{"em", "entry", "story"}},
		{"hard", "Hard Mode",
			"Theatre of Blood: Hard Mode",
			[]string{"hm", "hard"}},
	},
	"tombs-of-amascut:completions": {
		{"entry", "Entry Mode",
			"Tombs of Amascut: Entry Mode",
			[]string{"em", "entry"}},
		{"expert", "Expert Mode",
			"Tombs of Amascut: Expert Mode",
			[]string{"xm", "expert"}},
	},
}

// raidModeFor221 resolves a command tail to a raid mode.
func raidModeFor221(e encounter199, tail string) (raidMode221, bool) {
	tail = strings.ToLower(strings.TrimSpace(tail))
	for _, mode := range raidModes221[e.attr] {
		for _, alias := range mode.aliases {
			if tail == alias {
				return mode, true
			}
		}
	}
	return raidMode221{}, false
}

// raidModeByKey221 resolves a stored run-mode key.
func raidModeByKey221(e encounter199, key string) (raidMode221, bool) {
	for _, mode := range raidModes221[e.attr] {
		if mode.key == key {
			return mode, true
		}
	}
	return raidMode221{}, false
}

// raidModeAttr221 is the persisted per-mode counter.
func raidModeAttr221(e encounter199, mode raidMode221) string {
	return e.attr + ":mode:" + mode.key
}

// raidRunMode221 is the player's current run mode, "" for
// a normal run.
func raidRunMode221(e encounter199, p *game.Player) string {
	if p == nil {
		return ""
	}
	mode, _ := p.GetAttribute(e.attr + ":run-mode").(string)
	if _, ok := raidModeByKey221(e, mode); !ok {
		return ""
	}
	return mode
}

// startMode221 starts a run in the given mode ("" is a
// normal run, as the entry object starts).
func (e encounter199) startMode221(api *plugins.Api,
	p *game.Player, mode raidMode221) {
	if p == nil {
		return
	}
	p.SetAttribute(e.attr+":run-mode", mode.key)
	e.start(api, p)
	p.SendMessage(fmt.Sprintf("%s: %s.", e.label, mode.label))
}

// clearRunMode221 drops the run mode (leave/completion).
func clearRunMode221(e encounter199, p *game.Player) {
	if p != nil {
		p.SetAttribute(e.attr+":run-mode", "")
	}
}

// raidCompleteMode221 records a mode completion: bumps
// the persisted per-mode counter and emits the mode
// Combat Achievements kill with the count synced.
// Returns the mode key, "" for a normal completion.
func raidCompleteMode221(api *plugins.Api, e encounter199,
	p *game.Player) string {
	key := raidRunMode221(e, p)
	clearRunMode221(e, p)
	mode, ok := raidModeByKey221(e, key)
	if !ok {
		return ""
	}
	count := attrInt194(p, raidModeAttr221(e, mode)) + 1
	p.SetAttribute(raidModeAttr221(e, mode), count)
	p.SendMessage(fmt.Sprintf("Your %s (%s) kill count is: %d.",
		e.label, mode.label, count))
	caCompletion213(api, p, mode.monster, count)
	return mode.key
}

// raidModeStatus221 is the mode tally suffix for the raid
// status command, "" for cores without modes.
func raidModeStatus221(e encounter199, p *game.Player) string {
	modes := raidModes221[e.attr]
	if len(modes) == 0 || p == nil {
		return ""
	}
	parts := make([]string, 0, len(modes))
	for _, mode := range modes {
		parts = append(parts, fmt.Sprintf("%s: %d", mode.label,
			attrInt194(p, raidModeAttr221(e, mode))))
	}
	return " Modes: " + strings.Join(parts, ", ") + "."
}

// persistRaidModes221 registers the per-mode counters for
// persistence beside the core's completions counter.
func persistRaidModes221(api *plugins.Api, e encounter199) {
	if api == nil {
		return
	}
	for _, mode := range raidModes221[e.attr] {
		api.PersistAttribute(raidModeAttr221(e, mode), 0)
	}
}

// --- Trouble Brewing team score ------------------------------------------

var (
	troubleMu221      sync.Mutex
	troubleScore221   = map[string]int{} // team -> brews
	troublePlayers221 = map[string]int{} // team -> in game
)

// troubleOpposing221 is the other team.
func troubleOpposing221(team string) string {
	if team == "red" {
		return "blue"
	}
	return "red"
}

// troubleJoinScore221 registers a player in the game; a
// rejoin on the other team moves their registration.
func troubleJoinScore221(oldTeam, team string) {
	troubleMu221.Lock()
	defer troubleMu221.Unlock()
	if oldTeam != "" && troublePlayers221[oldTeam] > 0 {
		troublePlayers221[oldTeam]--
	}
	troublePlayers221[team]++
}

// troubleBrewScore221 adds one brew to the team score and
// returns the new score.
func troubleBrewScore221(team string) int {
	troubleMu221.Lock()
	defer troubleMu221.Unlock()
	troubleScore221[team]++
	return troubleScore221[team]
}

// troubleTeamScore221 reads a team's score.
func troubleTeamScore221(team string) int {
	troubleMu221.Lock()
	defer troubleMu221.Unlock()
	return troubleScore221[team]
}

// troubleFinishScore221 unregisters a finishing player
// and reports the team and opposing scores. The scores
// reset once the last participant has finished, so the
// next game starts level.
func troubleFinishScore221(team string) (own, opposing int) {
	troubleMu221.Lock()
	defer troubleMu221.Unlock()
	own = troubleScore221[team]
	opposing = troubleScore221[troubleOpposing221(team)]
	if troublePlayers221[team] > 0 {
		troublePlayers221[team]--
	}
	if troublePlayers221["red"]+troublePlayers221["blue"] == 0 {
		troubleScore221 = map[string]int{}
	}
	return own, opposing
}

// troubleResetScore221 clears the shared score (tests).
func troubleResetScore221() {
	troubleMu221.Lock()
	defer troubleMu221.Unlock()
	troubleScore221 = map[string]int{}
	troublePlayers221 = map[string]int{}
}
