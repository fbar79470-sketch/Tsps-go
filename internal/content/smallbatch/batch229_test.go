package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 229: focus/sorcery pacts, Bounty Hunter
// scoreboard, Mage Training Arena scoreboard.

func TestLeaguePactFocusSorcery229(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase229pact")
	target := game.NewPlayer("phase229target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillRanged, game.SkillMagic} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactFocus229(event) != 0 || pactSorcery229(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "focus"); refusal != "" {
		t.Fatalf("focus pact refused: %s", refusal)
	}
	if got := pactFocus229(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillRanged) != 100 {
		t.Fatalf("focus boost = %d, ranged = %d", got,
			p.Skills().CurrentLevel(game.SkillRanged))
	}
	if pactSorcery229(event) != 0 {
		t.Fatal("sorcery fired under the focus pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillRanged,
		99+pactBoostCap228, true)
	if pactFocus229(event) != 0 {
		t.Fatal("focus past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillRanged, 120, true)
	if pactFocus229(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillRanged) != 120 {
		t.Fatal("focus lowered a higher boost")
	}
	if pactFocus229(hit225(p, target, 0)) != 0 {
		t.Fatal("focus from a zero hit")
	}

	if refusal := leagueSetPact223(p, "sorcery"); refusal != "" {
		t.Fatalf("sorcery pact refused: %s", refusal)
	}
	if got := pactSorcery229(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillMagic) != 100 {
		t.Fatalf("sorcery boost = %d, magic = %d", got,
			p.Skills().CurrentLevel(game.SkillMagic))
	}
	if pactSorcery229(hit225(p, target, 0)) != 0 {
		t.Fatal("sorcery from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "focus") ||
		!strings.Contains(refusal, "sorcery") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestBountyHunterScoreboard229(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{BountyHunterPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase229bh",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute(bhInsideAttr199, true)
	p.SetAttribute(bhTargetAttr199, "Phase229Victim")
	p.SetAttribute(bhTeleportUnlock, true)

	// Target kill: points, emblem, counters.
	if got := bhKill199(nil, p, "phase229victim"); got != 5 {
		t.Fatalf("target kill points = %d", got)
	}
	// Rogue kill: fewer points, kill counted only.
	if got := bhKill199(nil, p, "SomeoneElse"); got != 1 {
		t.Fatalf("rogue kill points = %d", got)
	}
	board := bhScoreboard229(p)
	if board["points"] != 6 || board["emblemTier"] != 1 ||
		board["emblemValue"] != 100000 ||
		board["target"] != "" || board["inside"] != true ||
		board["teleportUnlocked"] != true ||
		board["kills"] != 2 || board["targetKills"] != 1 ||
		board["deaths"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	p.SetAttribute(bhTargetAttr199, "NextTarget")
	line := bhScoreboardLine229(p)
	if !strings.Contains(line, "6 point(s)") ||
		!strings.Contains(line, "emblem tier 1 (100000 coins)") ||
		!strings.Contains(line, "2 kill(s) (1 target)") ||
		!strings.Contains(line, "Target: NextTarget") ||
		!strings.Contains(line, "in the crater") ||
		!strings.Contains(line, "teleport unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Death inside counts and clears the target; outside
	// is inert.
	if got := bhDeath229(p); got != 1 {
		t.Fatalf("deaths = %d", got)
	}
	if target, _ := p.GetAttribute(
		bhTargetAttr199).(string); target != "" {
		t.Fatalf("target after death = %q", target)
	}
	// Logout clears the crater state; repeat/nil inert.
	p.SetAttribute(bhTargetAttr199, "StaleTarget")
	if !bhLogout229(p) || bhLogout229(p) || bhLogout229(nil) {
		t.Fatal("logout clear not idempotent/inert")
	}
	board = bhScoreboard229(p)
	if board["inside"] != false || board["target"] != "" ||
		board["deaths"] != 1 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	if bhDeath229(p) != -1 || bhDeath229(nil) != -1 {
		t.Fatal("death outside crater counted")
	}
	if bhScoreboard229(nil)["points"] != 0 {
		t.Fatal("nil scoreboard not inert")
	}
}

func TestMageTrainingArenaScoreboard229(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{MageTrainingArenaPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase229mta",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("mage-training-arena:hat-given", true)
	// Enough for Bones to peaches only.
	mtaAddPoints196(p, "telekinetic", 200)
	mtaAddPoints196(p, "alchemist", 300)
	mtaAddPoints196(p, "enchantment", 2000)
	mtaAddPoints196(p, "graveyard", 600)

	board := mtaScoreboard229(p)
	points, _ := board["points"].(map[string]int)
	affordable, _ := board["affordable"].([]string)
	if board["totalPoints"] != 3100 ||
		points["telekinetic"] != 200 ||
		points["enchantment"] != 2000 ||
		board["hatGiven"] != true ||
		board["bonesToPeaches"] != false ||
		len(affordable) != 1 ||
		affordable[0] != "Bones to peaches" {
		t.Fatalf("scoreboard = %v", board)
	}
	line := mtaScoreboardLine229(p)
	if !strings.Contains(line, "telekinetic 200") ||
		!strings.Contains(line, "Total 3100 Pizazz Points") ||
		!strings.Contains(line, "Affordable: Bones to peaches") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Learned flag shows; a fresh player affords nothing.
	p.SetAttribute("mage-training-arena:bones-to-peaches", true)
	if !strings.Contains(mtaScoreboardLine229(p),
		"Bones to Peaches learned") {
		t.Fatal("learned flag not in line")
	}
	fresh := game.NewPlayer("phase229mtafresh",
		game.Location{X: 3222, Y: 3218})
	board = mtaScoreboard229(fresh)
	if board["totalPoints"] != 0 ||
		len(board["affordable"].([]string)) != 0 {
		t.Fatalf("fresh scoreboard = %v", board)
	}
	if mtaScoreboard229(nil)["totalPoints"] != 0 {
		t.Fatal("nil scoreboard not inert")
	}
}
