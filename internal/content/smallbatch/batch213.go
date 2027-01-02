package smallbatch

// Phase 213 gap fixes: the byEvent Combat Achievements
// producers Phase 212 left missing, plus the kill-count
// restore answerer.
//
// CA counts its byEvent monsters only from
// combat-achievements:kill, but Tempoross, the Gauntlet,
// the Colosseum and the Inferno only bumped their own
// persisted counters, and the Fight Caves / Ket-Rak had
// no completion counter at all — none of those kills
// ever counted. restoreKills likewise asks
// combat-achievements:kill-count and only Barrows and
// the giant lairs answered, so pre-existing smallbatch
// tallies never restored into CA on login.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// caCompletion213 tells Combat Achievements about a
// byEvent completion. count is the post-increment
// persisted tally: CA adds one kill and raises its
// total to count, so a synced tally is exact and
// pre-existing completions are not lost.
func caCompletion213(api *plugins.Api, p *game.Player,
	monster string, count int) {
	if p == nil || monster == "" {
		return
	}
	payload := map[string]any{"player": p, "monster": monster}
	if count > 0 {
		payload["count"] = count
	}
	if api != nil {
		api.EmitCustomEvent("combat-achievements:kill", payload)
		return
	}
	if p.EmitCustomEvent != nil {
		p.EmitCustomEvent("combat-achievements:kill", payload)
		return
	}
	emitAny212("combat-achievements:kill", payload)
}

// gauntletMonster213 names the Hunllef CA monster for a
// Gauntlet run mode.
func gauntletMonster213(corrupted bool) string {
	if corrupted {
		return "Corrupted Hunllef"
	}
	return "Crystalline Hunllef"
}

// caKillCountAttrs213 maps each smallbatch byEvent CA
// monster to the persisted attribute holding its tally.
// Wilderness bosses answer from their per-boss tallies
// in batch220.go (group sums), not this table.
var caKillCountAttrs213 = map[string]string{
	"Zulrah":            "zulrah:kills",
	"Scurrius":          "scurrius:kills",
	"Skotizo":           "skotizo:kills",
	"Vardorvis":         "vardorvis:kills",
	"Nex":               "nex:kills",
	"Amoxliatl":         "amoxliatl:kills",
	"Abyssal Sire":      "abyssal-sire:kills",
	"Araxxor":           "araxxor:kills",
	"Doom of Mokhaiotl": "doom:kills",
	"Royal Titans":      "royal-titans:kills",
	"Wintertodt":        "wintertodt:kills",
	"Moons of Peril":    "moons-of-peril:chests",
	"Chambers of Xeric": "chambers-of-xeric:completions",
	"Theatre of Blood":  "theatre-of-blood:completions",
	"Tombs of Amascut":  "tombs-of-amascut:completions",
	// Phase 221: raid mode tallies restore too.
	"Chambers of Xeric: Challenge Mode": "chambers-of-xeric:completions:mode:challenge",
	"Theatre of Blood: Entry Mode":      "theatre-of-blood:completions:mode:entry",
	"Theatre of Blood: Hard Mode":       "theatre-of-blood:completions:mode:hard",
	"Tombs of Amascut: Entry Mode":      "tombs-of-amascut:completions:mode:entry",
	"Tombs of Amascut: Expert Mode":     "tombs-of-amascut:completions:mode:expert",
	"Tempoross":                         "tempoross:subdued",
	"TzTok-Jad":                         "tzhaar:fight-cave-completions",
	"TzKal-Zuk":                         "inferno:completions",
	"TzHaar-Ket-Rak":                    "tzhaar-ket-rak:completions",
	"Crystalline Hunllef":               "gauntlet:completions",
	"Corrupted Hunllef":                 "gauntlet:corrupted-completions",
	"Fortis Colosseum":                  "colosseum:sol-kills",
}

// answerCAKillCount213 fills counts from the persisted
// tallies, never lowering a count another answerer set.
func answerCAKillCount213(payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	p, _ := req["player"].(*game.Player)
	counts, _ := req["counts"].(map[string]any)
	if p == nil || counts == nil {
		return
	}
	for monster, attr := range caKillCountAttrs213 {
		n := attrInt194(p, attr)
		if n <= 0 {
			continue
		}
		if existing, ok := counts[monster].(int); !ok || n > existing {
			counts[monster] = n
		}
	}
}

// registerCAKillCount213 wires the kill-count answerer
// into TzhaarFightCaves, like earlier register* seams
// ride their owner plugin.
func registerCAKillCount213(api *plugins.Api) {
	api.OnCustomEvent("combat-achievements:kill-count",
		answerCAKillCount213)
}
