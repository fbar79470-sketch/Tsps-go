package smallbatch

// Phase 201 gap fixes (docs/phases/PHASE201_PLAN.md):
// answerers for asks whose owning core landed in an
// earlier phase without wiring the seam — league:profile
// and world:map-flags (LeagueMode, 199), colosseum:has-rank
// (Colosseum, 198), account:chat-icon and ironman:set-mode
// (Ironman, 194), escape-crystal:settings/-claimed
// (EscapeCrystal, 191), and the GameUpdate shutdown hook
// cmd/server consumes. toa:in-tombs is answered in
// batch199_raids.go beside the raid core. Ids/thresholds
// transcribed; logic reimplemented, nothing verbatim.

import (
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- LeagueMode ---------------------------------------------------------

// leagueTypeAttr201 is the persisted league number
// (upstream league:type; leagues 1-6, default 6, the
// Demonic Pacts league the Phase 187/190/191 gear gates on).
const (
	leagueTypeAttr201    = "league:type"
	leagueDefault201     = 6
	leagueMapFlag201     = 1073741824 // bit 30, map_flags_cached
	leagueProfileName201 = "league"
)

// leagueOf201 is the player's league number, or 0 for a
// non-league character. A league character with no stored
// type reads the default league.
func leagueOf201(p *game.Player) int {
	if p == nil || p.Profile != leagueProfileName201 {
		return 0
	}
	if league := attrInt194(p, leagueTypeAttr201); league >= 1 && league <= 6 {
		return league
	}
	return leagueDefault201
}

// answerLeagueProfile201 fills a league:profile query:
// league is the number or nil, plus the progression core's
// points/regions/relics for askers that read them.
func answerLeagueProfile201(req map[string]any, p *game.Player) {
	if league := leagueOf201(p); league != 0 {
		req["league"] = league
	} else {
		req["league"] = nil
	}
	req["profile"] = p.Profile
	req["points"] = attrInt194(p, "league:points")
	req["regions"] = leagueUnlocked199(p)
	req["relics"] = leagueRelics199
}

// --- Colosseum ----------------------------------------------------------

// colosseumRanks201 is the Glory rank table (threshold,
// title), highest first. Shared by the title display and
// the colosseum:has-rank answerer.
var colosseumRanks201 = []struct {
	glory int
	title string
}{
	{20000, "Grand Champion"},
	{16000, "Champion"},
	{12000, "Hero"},
	{8000, "Gladiator"},
	{5000, "Challenger"},
	{2000, "Brawler"},
	{0, "Rookie"},
}

// colosseumGloryOf201 is the Glory has-rank reads: the
// best completed run, or the current run if it is ahead.
func colosseumGloryOf201(p *game.Player) int {
	if p == nil {
		return 0
	}
	best := attrInt194(p, "colosseum:best-glory")
	if current := attrInt194(p, "colosseum:glory"); current > best {
		return current
	}
	return best
}

// colosseumHasRank201 answers colosseum:has-rank. An
// unknown rank reads false, as upstream.
func colosseumHasRank201(p *game.Player, rank string) bool {
	for _, row := range colosseumRanks201 {
		if row.title == rank {
			return colosseumGloryOf201(p) >= row.glory
		}
	}
	return false
}

// --- Ironman ------------------------------------------------------------

// ironmanChatIcons201 maps a mode to its chat icon id
// (transcribed); "none" has no icon.
var ironmanChatIcons201 = map[string]int{
	"ironman":        2,
	"ultimate":       3,
	"hardcore":       10,
	"group":          41,
	"group-hardcore": 42,
	"group-unranked": 43,
}

// ironmanChatIcon201 answers account:chat-icon.
func ironmanChatIcon201(p *game.Player) (int, bool) {
	icon, ok := ironmanChatIcons201[ironmanMode194(p)]
	return icon, ok
}

// --- EscapeCrystal ------------------------------------------------------

// Persisted escape-crystal settings (the settings core;
// upstream the Theatre of Blood settings interface owns
// these, here ::escapecrystal drives them, chatbox
// precedent).
const (
	escapeAfkAttr201       = "escape-crystal:afk"
	escapeRingAttr201      = "escape-crystal:ring"
	escapeTeammatesAttr201 = "escape-crystal:teammates"
	escapeDelayAttr201     = "escape-crystal:delay"
)

// escapeSettings201 reads the persisted settings; delay
// defaults to 30 seconds.
func escapeSettings201(p *game.Player) escapeSettings191 {
	settings := escapeSettings191{delay: 30}
	if p == nil {
		return settings
	}
	settings.afk = attrBool194(p, escapeAfkAttr201)
	settings.ring = attrBool194(p, escapeRingAttr201)
	settings.teammates = attrBool194(p, escapeTeammatesAttr201)
	if delay := attrInt194(p, escapeDelayAttr201); delay > 0 {
		settings.delay = delay
	}
	return settings
}

// escapeClaimedByRaid201 reports whether a raid core
// currently claims the crystal (inside Theatre of Blood,
// Chambers of Xeric, Tombs of Amascut or the Fractured
// Archive).
func escapeClaimedByRaid201(p *game.Player) bool {
	if p == nil {
		return false
	}
	for _, attr := range []string{
		tob199.attr, cox199.attr, toa199.attr, fractured199.attr,
	} {
		if attrBool194(p, attr+":inside") {
			return true
		}
	}
	return false
}

// registerEscapeCrystal201 wires the settings/claimed
// answerers and the settings command into EscapeCrystal.
func registerEscapeCrystal201(api *plugins.Api) {
	api.PersistAttribute(escapeAfkAttr201, false)
	api.PersistAttribute(escapeRingAttr201, false)
	api.PersistAttribute(escapeTeammatesAttr201, false)
	api.PersistAttribute(escapeDelayAttr201, 30)
	api.OnCustomEvent("escape-crystal:settings", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		settings := escapeSettings201(p)
		req["afk"] = settings.afk
		req["ring"] = settings.ring
		req["teammates"] = settings.teammates
		req["delay"] = settings.delay
	})
	// Gap fix (Phase 202): anywhere works where a raid
	// core claims the crystal.
	api.OnCustomEvent("escape-crystal:anywhere", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		req["allowed"] = escapeAnywhere202(p)
	})
	api.OnCustomEvent("escape-crystal:claimed", func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		p, _ := req["player"].(*game.Player)
		req["claimed"] = escapeClaimedByRaid201(p)
	})
	api.RegisterCommand("escapecrystal", func(event *game.CommandEvent) bool {
		if event == nil || event.Player == nil {
			return false
		}
		p := event.Player
		fields := strings.Fields(commandTail194(event))
		if len(fields) == 0 {
			settings := escapeSettings201(p)
			p.SendMessage("Escape crystal: afk " + onOff201(settings.afk) +
				", ring " + onOff201(settings.ring) +
				", teammates " + onOff201(settings.teammates) +
				", delay " + strconv.Itoa(settings.delay) +
				"s. ::escapecrystal afk|ring|teammates|delay <seconds>")
			return true
		}
		switch strings.ToLower(fields[0]) {
		case "afk":
			p.SetAttribute(escapeAfkAttr201, !attrBool194(p, escapeAfkAttr201))
		case "ring":
			p.SetAttribute(escapeRingAttr201, !attrBool194(p, escapeRingAttr201))
		case "teammates":
			p.SetAttribute(escapeTeammatesAttr201,
				!attrBool194(p, escapeTeammatesAttr201))
		case "delay":
			if len(fields) < 2 {
				p.SendMessage("Usage: ::escapecrystal delay <seconds>")
				return true
			}
			delay, err := strconv.Atoi(fields[1])
			if err != nil || delay < 1 || delay > 3600 {
				p.SendMessage("Delay must be 1-3600 seconds.")
				return true
			}
			p.SetAttribute(escapeDelayAttr201, delay)
		default:
			p.SendMessage("Usage: ::escapecrystal afk|ring|teammates|delay <seconds>")
			return true
		}
		settings := escapeSettings201(p)
		p.SendMessage("Escape crystal: afk " + onOff201(settings.afk) +
			", ring " + onOff201(settings.ring) +
			", teammates " + onOff201(settings.teammates) +
			", delay " + strconv.Itoa(settings.delay) + "s.")
		return true
	}, game.RightsNone, "Escape crystal settings")
}

func onOff201(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// --- GameUpdate ---------------------------------------------------------

// gameUpdateShutdownHook201 is installed by cmd/server;
// GameUpdate calls it when the countdown reaches zero, in
// addition to emitting GameUpdate:shutdown-due.
var (
	gameUpdateShutdownMu201   sync.Mutex
	gameUpdateShutdownHook201 func()
)

// SetGameUpdateShutdownHook installs (or clears, with nil)
// the shutdown consumer for GameUpdate's countdown.
func SetGameUpdateShutdownHook(hook func()) {
	gameUpdateShutdownMu201.Lock()
	gameUpdateShutdownHook201 = hook
	gameUpdateShutdownMu201.Unlock()
}

func runGameUpdateShutdownHook201() {
	gameUpdateShutdownMu201.Lock()
	hook := gameUpdateShutdownHook201
	gameUpdateShutdownMu201.Unlock()
	if hook != nil {
		hook()
	}
}
