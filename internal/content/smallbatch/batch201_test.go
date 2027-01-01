package smallbatch

import "testing"

func TestLeagueProfileGapFix201(t *testing.T) {
	p, _ := testPlayer()
	if leagueOf201(p) != 0 {
		t.Fatal("main character read as league")
	}
	req := map[string]any{"player": p, "league": nil}
	answerLeagueProfile201(req, p)
	if req["league"] != nil {
		t.Fatal("main character league not nil")
	}
	p.Profile = "league"
	if leagueOf201(p) != 6 {
		t.Fatal("league character without type not default 6")
	}
	answerLeagueProfile201(req, p)
	if req["league"] != 6 {
		t.Fatalf("league = %v, want 6", req["league"])
	}
	p.SetAttribute(leagueTypeAttr201, 5)
	if leagueOf201(p) != 5 {
		t.Fatal("stored league type not read")
	}
	p.SetAttribute(leagueTypeAttr201, 99)
	if leagueOf201(p) != 6 {
		t.Fatal("unknown league type not defaulted")
	}
}

func TestColosseumHasRankGapFix201(t *testing.T) {
	p, _ := testPlayer()
	if colosseumHasRank201(p, "Challenger") {
		t.Fatal("fresh player has Challenger")
	}
	p.SetAttribute("colosseum:best-glory", 5000)
	if !colosseumHasRank201(p, "Challenger") ||
		colosseumHasRank201(p, "Hero") {
		t.Fatal("5000 glory rank wrong")
	}
	if colosseumTitle198(5000) != "Challenger" ||
		colosseumTitle198(12000) != "Hero" ||
		colosseumTitle198(20000) != "Grand Champion" ||
		colosseumTitle198(0) != "Rookie" {
		t.Fatal("title table wrong")
	}
	// Current run glory ahead of best counts.
	p.SetAttribute("colosseum:glory", 12000)
	if !colosseumHasRank201(p, "Hero") {
		t.Fatal("current run glory ignored")
	}
	if colosseumHasRank201(p, "Nope") {
		t.Fatal("unknown rank reached")
	}
}

func TestIronmanChatIconGapFix201(t *testing.T) {
	p, _ := testPlayer()
	if _, ok := ironmanChatIcon201(p); ok {
		t.Fatal("normal account has an icon")
	}
	for mode, want := range map[string]int{
		"ironman": 2, "ultimate": 3, "hardcore": 10,
		"group": 41, "group-hardcore": 42, "group-unranked": 43,
	} {
		p.SetAttribute(ironmanModeAttr194, mode)
		icon, ok := ironmanChatIcon201(p)
		if !ok || icon != want {
			t.Fatalf("%s icon = %d/%v, want %d", mode, icon, ok, want)
		}
	}
}

func TestEscapeCrystalGapFix201(t *testing.T) {
	p, _ := testPlayer()
	settings := escapeSettings201(p)
	if settings.afk || settings.ring || settings.delay != 30 {
		t.Fatal("default settings wrong")
	}
	p.SetAttribute(escapeAfkAttr201, true)
	p.SetAttribute(escapeDelayAttr201, 120)
	settings = escapeSettings201(p)
	if !settings.afk || settings.delay != 120 {
		t.Fatal("persisted settings not read")
	}
	if escapeClaimedByRaid201(p) {
		t.Fatal("claimed outside raids")
	}
	p.SetAttribute(tob199.attr+":inside", true)
	if !escapeClaimedByRaid201(p) {
		t.Fatal("not claimed inside Theatre of Blood")
	}
	p.SetAttribute(tob199.attr+":inside", false)
	p.SetAttribute(toa199.attr+":inside", true)
	if !escapeClaimedByRaid201(p) {
		t.Fatal("not claimed inside Tombs of Amascut")
	}
}

func TestGameUpdateShutdownHook201(t *testing.T) {
	ran := false
	SetGameUpdateShutdownHook(func() { ran = true })
	runGameUpdateShutdownHook201()
	SetGameUpdateShutdownHook(nil)
	if !ran {
		t.Fatal("shutdown hook not run")
	}
	runGameUpdateShutdownHook201() // nil hook is a no-op
}
