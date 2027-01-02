package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 232: delver/forager pacts, Fishing Trawler
// scoreboard, Shades of Mort'ton scoreboard.

func TestLeaguePactDelverForager232(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase232pact")
	target := game.NewPlayer("phase232target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillMining, game.SkillWoodcutting} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactDelver232(event) != 0 ||
		pactForager232(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "delver"); refusal != "" {
		t.Fatalf("delver pact refused: %s", refusal)
	}
	if got := pactDelver232(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillMining) != 100 {
		t.Fatalf("delver boost = %d, mining = %d", got,
			p.Skills().CurrentLevel(game.SkillMining))
	}
	if pactForager232(event) != 0 {
		t.Fatal("forager fired under the delver pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillMining,
		99+pactBoostCap228, true)
	if pactDelver232(event) != 0 {
		t.Fatal("delver past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 120, true)
	if pactDelver232(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillMining) != 120 {
		t.Fatal("delver lowered a higher boost")
	}
	if pactDelver232(hit225(p, target, 0)) != 0 {
		t.Fatal("delver from a zero hit")
	}

	if refusal := leagueSetPact223(p, "forager"); refusal != "" {
		t.Fatalf("forager pact refused: %s", refusal)
	}
	if got := pactForager232(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillWoodcutting) != 100 {
		t.Fatalf("forager boost = %d, woodcutting = %d", got,
			p.Skills().CurrentLevel(game.SkillWoodcutting))
	}
	if pactForager232(hit225(p, target, 0)) != 0 {
		t.Fatal("forager from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "delver") ||
		!strings.Contains(refusal, "forager") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestFishingTrawlerScoreboard232(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{FishingTrawlerPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase232trawler",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("fishing-trawler:at-sea", true)
	p.SetAttribute("fishing-trawler:points", 80)
	p.SetAttribute("fishing-trawler:reward", 100)

	board := trawlerScoreboard232(p)
	if board["points"] != 80 || board["atSea"] != true ||
		board["shareEarned"] != true ||
		board["reward"] != 100 || board["fishInNet"] != 9 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := trawlerScoreboardLine232(p)
	if !strings.Contains(line, "9 fish waiting") ||
		!strings.Contains(line, "80 contribution point(s)") ||
		!strings.Contains(line, "a catch share earned") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Below the share minimum the board says so.
	p.SetAttribute("fishing-trawler:points", 30)
	if board := trawlerScoreboard232(p); board["shareEarned"] != false {
		t.Fatalf("share below minimum = %v", board)
	}
	if line := trawlerScoreboardLine232(p); !strings.Contains(
		line, "not yet a catch share") {
		t.Fatalf("scoreboard line below minimum = %q", line)
	}
	// Logout mid-voyage below the minimum clears the ghost
	// voyage and keeps the already-banked reward.
	if !trawlerLogout232(p) ||
		attrBool194(p, "fishing-trawler:at-sea") ||
		attrInt194(p, "fishing-trawler:points") != 0 ||
		attrInt194(p, "fishing-trawler:reward") != 100 {
		t.Fatal("logout kept the ghost voyage or lost the reward")
	}
	if trawlerLogout232(p) {
		t.Fatal("logout ended a voyage that was not active")
	}
	// Logout with a share earned banks it like the
	// gangplank return.
	p.SetAttribute("fishing-trawler:at-sea", true)
	p.SetAttribute("fishing-trawler:points", 75)
	if !trawlerLogout232(p) ||
		attrInt194(p, "fishing-trawler:reward") != 75 {
		t.Fatal("logout did not bank the earned share")
	}
	board = trawlerScoreboard232(p)
	if board["atSea"] != false || board["fishInNet"] != 8 {
		t.Fatalf("scoreboard after logout = %v", board)
	}
	if board := trawlerScoreboard232(nil); board["points"] != 0 ||
		board["atSea"] != false || board["fishInNet"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestShadesScoreboard232(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{ShadesOfMorttonPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase232shades",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("shades-of-mortton:pyres-lit", 12)
	shadesChestOpened232(p, 1500)
	shadesChestOpened232(p, 2500)

	board := shadesScoreboard232(p)
	if board["pyresLit"] != 12 ||
		board["chestsOpened"] != 2 ||
		board["chestCoins"] != 4000 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := shadesScoreboardLine232(p)
	if !strings.Contains(line, "12 funeral pyre(s) lit") ||
		!strings.Contains(line, "2 catacomb chest(s) opened") ||
		!strings.Contains(line, "4000 coin(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	shadesChestOpened232(nil, 500)
	if board := shadesScoreboard232(nil); board["pyresLit"] != 0 ||
		board["chestsOpened"] != 0 || board["chestCoins"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
