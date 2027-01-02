package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 235: alchemist/artisan pacts, Brimhaven Agility
// Arena scoreboard, Blast Furnace scoreboard + permit
// expiry.

func TestLeaguePactAlchemistArtisan235(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := leaguePlayer224("phase235pact")
	target := game.NewPlayer("phase235target",
		game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()
	for _, skill := range []int{
		game.SkillHerblore, game.SkillCrafting} {
		p.Skills().SetLevel(skill, 99)
		p.Skills().SetCurrentLevel(skill, 99, true)
	}
	event := hit225(p, target, 40)

	if pactAlchemist235(event) != 0 ||
		pactArtisan235(event) != 0 {
		t.Fatal("pact effect without a pact")
	}
	if refusal := leagueSetPact223(p, "alchemist"); refusal != "" {
		t.Fatalf("alchemist pact refused: %s", refusal)
	}
	if got := pactAlchemist235(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillHerblore) != 100 {
		t.Fatalf("alchemist boost = %d, herblore = %d", got,
			p.Skills().CurrentLevel(game.SkillHerblore))
	}
	if pactArtisan235(event) != 0 {
		t.Fatal("artisan fired under the alchemist pact")
	}
	// Capped at max+5; a higher boost is never lowered.
	p.Skills().SetCurrentLevel(game.SkillHerblore,
		99+pactBoostCap228, true)
	if pactAlchemist235(event) != 0 {
		t.Fatal("alchemist past cap")
	}
	p.Skills().SetCurrentLevel(game.SkillHerblore, 120, true)
	if pactAlchemist235(event) != 0 ||
		p.Skills().CurrentLevel(game.SkillHerblore) != 120 {
		t.Fatal("alchemist lowered a higher boost")
	}
	if pactAlchemist235(hit225(p, target, 0)) != 0 {
		t.Fatal("alchemist from a zero hit")
	}

	if refusal := leagueSetPact223(p, "artisan"); refusal != "" {
		t.Fatalf("artisan pact refused: %s", refusal)
	}
	if got := pactArtisan235(event); got != 1 ||
		p.Skills().CurrentLevel(game.SkillCrafting) != 100 {
		t.Fatalf("artisan boost = %d, crafting = %d", got,
			p.Skills().CurrentLevel(game.SkillCrafting))
	}
	if pactArtisan235(hit225(p, target, 0)) != 0 {
		t.Fatal("artisan from a zero hit")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" ||
		!strings.Contains(refusal, "alchemist") ||
		!strings.Contains(refusal, "artisan") {
		t.Fatalf("unknown pact refusal = %q", refusal)
	}
}

func TestBrimhavenScoreboard235(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{BrimhavenAgilityArenaPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase235brimhaven",
		game.Location{X: 3222, Y: 3218})
	p.SetAttribute("brimhaven-agility-arena:laps", 12)
	p.SetAttribute("brimhaven-agility-arena:tickets", 10)
	// Tagging the pillar counts lifetime tickets earned;
	// the counter never moved before.
	brimhavenTicketEarned235(p)
	brimhavenTicketEarned235(p)

	board := brimhavenScoreboard235(p)
	if board["laps"] != 12 || board["tickets"] != 10 ||
		board["ticketsEarned"] != 2 ||
		board["xpValue"] != 2400 ||
		board["hookAffordable"] != false ||
		board["hookTicketsNeeded"] != 790 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := brimhavenScoreboardLine235(p)
	if !strings.Contains(line, "12 lap(s)") ||
		!strings.Contains(line, "10 ticket(s)") ||
		!strings.Contains(line, "worth 2400 Agility XP") ||
		!strings.Contains(line, "needs 790 more") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Spending tickets does not erase the lifetime total,
	// and a full hook purse flips affordability.
	p.SetAttribute("brimhaven-agility-arena:tickets", 800)
	if board := brimhavenScoreboard235(p); board["ticketsEarned"] != 2 ||
		board["hookAffordable"] != true ||
		board["hookTicketsNeeded"] != 0 {
		t.Fatalf("hook scoreboard = %v", board)
	}
	brimhavenTicketEarned235(nil)
	if board := brimhavenScoreboard235(nil); board["laps"] != 0 ||
		board["tickets"] != 0 || board["hookTicketsNeeded"] != 800 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

func TestBlastScoreboardPermit235(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{BlastFurnacePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase235blast",
		game.Location{X: 3222, Y: 3218})
	p.Skills().SetLevel(game.SkillSmithing, 50)
	setContents198(p, blastStateAttr198, []graveItem196{
		{id: 2351, amount: 20}, {id: 2353, amount: 8}})
	p.SetAttribute("blast-furnace:coffer", 30000)
	// Smelting counts lifetime bars; never counted before.
	blastBarsSmelted235(p, 28)
	blastBarsSmelted235(p, 0)

	now := int64(1_800_000_000)
	// A legacy boolean permit flag reads as expired: the
	// ten minutes were never enforced before.
	p.SetAttribute("blast-furnace:permit-until", 1)
	if blastPermitActive235(p, now) {
		t.Fatal("legacy permit flag still active")
	}
	if until := blastPermitGrant235(p, now); until != now+600 ||
		!blastPermitActive235(p, now) ||
		!blastPermitActive235(p, now+599) ||
		blastPermitActive235(p, now+600) {
		t.Fatalf("permit expiry = %d", until)
	}

	board := blastScoreboard235(p, now+61)
	if board["barsInDispenser"] != 28 ||
		board["barKinds"] != 2 ||
		board["coffer"] != 30000 ||
		board["permitActive"] != true ||
		board["permitMinutesLeft"] != 9 ||
		board["barsSmelted"] != 28 ||
		board["smithingLevel"] != 50 ||
		board["freeUse"] != false {
		t.Fatalf("scoreboard = %v", board)
	}
	line := blastScoreboardLine235(p, now+61)
	if !strings.Contains(line, "28 bar(s) in the dispenser") ||
		!strings.Contains(line, "28 smelted lifetime") ||
		!strings.Contains(line, "Permit: 9 minute(s) left") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Expired permit and 60+ Smithing free use.
	if board := blastScoreboard235(p, now+601); board["permitActive"] != false ||
		board["permitMinutesLeft"] != 0 {
		t.Fatalf("expired scoreboard = %v", board)
	}
	p.Skills().SetLevel(game.SkillSmithing, 60)
	if board := blastScoreboard235(p, now+601); board["freeUse"] != true {
		t.Fatalf("free-use scoreboard = %v", board)
	}
	if line := blastScoreboardLine235(p, now+601); !strings.Contains(
		line, "Free use") {
		t.Fatalf("free-use line = %q", line)
	}
	blastBarsSmelted235(nil, 5)
	if blastPermitActive235(nil, now) {
		t.Fatal("nil permit active")
	}
	if board := blastScoreboard235(nil, now); board["barsInDispenser"] != 0 ||
		board["permitActive"] != false || board["freeUse"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
