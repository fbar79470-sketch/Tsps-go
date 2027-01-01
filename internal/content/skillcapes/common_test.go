package skillcapes

// Tests for Common + Perks, mirroring upstream
// tests/skillcapes.test.cjs where it covers them (perk
// answers, combined perks, carried cape, daily allowances).

import (
	"testing"

	"osrs-go-server/internal/game"
)

// set99s gives the player 99 in the named skills ("ALL" for
// every skill), 50 elsewhere like the upstream fixture.
func set99s(p *game.Player, keys ...string) {
	for key, index := range skillIndexes {
		level := 50
		for _, want := range keys {
			if want == "ALL" || want == key {
				level = 99
			}
		}
		p.Skills().SetMaxLevels(index, level, false)
	}
}

func TestCapeTablesShape(t *testing.T) {
	if len(capes) != 24 {
		t.Fatalf("capes = %d, want 24", len(capes))
	}
	if len(combined) != 22 {
		t.Fatalf("combined = %d, want 22", len(combined))
	}
	for i := range capes {
		c := &capes[i]
		if capeBySkill[c.SkillKey] != c {
			t.Errorf("capeBySkill[%s] mismatch", c.SkillKey)
		}
		for _, id := range []int{c.Cape, c.Trimmed, c.Worn, c.TrimmedWorn} {
			if id > 0 && capeByItem[id] != c {
				t.Errorf("capeByItem[%d] mismatch for %s", id, c.SkillKey)
			}
		}
		if !hoodIDs[c.Hood] {
			t.Errorf("hoodIDs missing %s hood %d", c.SkillKey, c.Hood)
		}
	}
	if capeBySkill["CONSTRUCTION"].Masters == nil ||
		len(capeBySkill["CONSTRUCTION"].Masters) != 0 {
		t.Errorf("construction masters = %v, want empty (upstream data)", capeBySkill["CONSTRUCTION"].Masters)
	}
	if maxSellBack != 1900800 {
		t.Errorf("maxSellBack = %d, want 1900800", maxSellBack)
	}
	locked := 0
	for i := range combined {
		if combined[i].Locked {
			locked++
		}
		if combinedByCape[combined[i].Cape] != &combined[i] {
			t.Errorf("combinedByCape[%d] mismatch", combined[i].Cape)
		}
	}
	if locked != 8 {
		t.Errorf("locked combined = %d, want 8", locked)
	}
}

func TestHasPerkOwnMaxAndWorn(t *testing.T) {
	for _, tc := range []struct {
		skill string
		cape  int
	}{
		{"COOKING", capeBySkill["COOKING"].Cape},
		{"COOKING", capeBySkill["COOKING"].Trimmed},
		{"AGILITY", capeBySkill["AGILITY"].Worn},
		{"AGILITY", capeBySkill["AGILITY"].TrimmedWorn},
		{"THIEVING", maxCapeID},
		{"THIEVING", maxWornID},
	} {
		p := newCapeTestPlayer()
		equipCape(p, tc.cape)
		if !hasPerk(p, tc.skill, false) {
			t.Errorf("cape %d should give %s perk", tc.cape, tc.skill)
		}
	}
	p := newCapeTestPlayer()
	equipCape(p, capeBySkill["ATTACK"].Cape)
	if hasPerk(p, "COOKING", false) {
		t.Error("attack cape should not give cooking perk")
	}
	if hasPerk(newCapeTestPlayer(), "COOKING", false) {
		t.Error("bare player should have no perk")
	}
}

func TestHasPerkCombinedSubset(t *testing.T) {
	p := newCapeTestPlayer()
	equipCape(p, combinedByItem[21295].Cape) // infernal max cape
	for _, skill := range []string{"COOKING", "CRAFTING", "RUNECRAFTING", "FIREMAKING"} {
		if !hasPerk(p, skill, false) {
			t.Errorf("combined max cape should keep %s perk", skill)
		}
	}
	for _, skill := range []string{"THIEVING", "SLAYER", "DEFENCE"} {
		if hasPerk(p, skill, false) {
			t.Errorf("combined max cape should not give %s perk", skill)
		}
	}
}

func TestHasPerkInventoryAndAnswer(t *testing.T) {
	p := newCapeTestPlayer()
	giveItem(p, capeBySkill["PRAYER"].Cape, 1)
	if hasPerk(p, "PRAYER", false) {
		t.Error("carried cape should not count without inventory flag")
	}
	if !hasPerk(p, "PRAYER", true) {
		t.Error("carried cape should count with inventory flag")
	}
	request := &game.SkillcapePerkRequest{Player: p, Skill: "PRAYER", Inventory: true}
	answerPerk(request)
	if !request.Result {
		t.Error("answerPerk should answer true for carried prayer cape")
	}
	// Lower-case keys and already-true results.
	request = &game.SkillcapePerkRequest{Player: p, Skill: "prayer", Inventory: true}
	answerPerk(request)
	if !request.Result {
		t.Error("answerPerk should accept lower-case skill keys")
	}
	request = &game.SkillcapePerkRequest{Player: newCapeTestPlayer(), Skill: "PRAYER", Result: true}
	answerPerk(request)
	if !request.Result {
		t.Error("answerPerk should leave an already-true result")
	}
	// Map payload shape (Phase 202 gap fix).
	req := map[string]any{"player": p, "skill": "PRAYER", "inventory": true, "result": false}
	answerPerk(req)
	if req["result"] != true {
		t.Error("answerPerk should answer the map payload")
	}
	req = map[string]any{"player": p, "skill": "PRAYER", "inventory": false, "result": false}
	answerPerk(req)
	if req["result"] != false {
		t.Error("map payload without inventory flag should not count a carried cape")
	}
	answerPerk(nil)
	answerPerk("not a request")
}

func TestCount99sMaxedBaseLevel(t *testing.T) {
	p := newCapeTestPlayer()
	set99s(p, "MINING", "COOKING")
	if got := count99s(p); got != 2 {
		t.Errorf("count99s = %d, want 2", got)
	}
	if maxed(p) {
		t.Error("two 99s is not maxed")
	}
	if baseLevel(p, "MINING") != 99 || baseLevel(p, "ATTACK") != 50 {
		t.Errorf("baseLevels = %d/%d, want 99/50", baseLevel(p, "MINING"), baseLevel(p, "ATTACK"))
	}
	if baseLevel(p, "NOPE") != 0 {
		t.Error("unknown skill baseLevel should be 0")
	}
	set99s(p, "ALL")
	if !maxed(p) || count99s(p) != 24 {
		t.Errorf("all 99: maxed=%v count=%d, want true/24", maxed(p), count99s(p))
	}
}

func TestDailyAllowances(t *testing.T) {
	old := todayFn
	todayFn = func() string { return "2026-12-17" }
	defer func() { todayFn = old }()

	p := newCapeTestPlayer()
	if dailyUses(p, "spellbook") != 0 {
		t.Fatal("fresh dailyUses should be 0")
	}
	useDaily(p, "spellbook")
	if got := useDaily(p, "spellbook"); got != 2 {
		t.Fatalf("useDaily = %d, want 2", got)
	}
	if dailyUses(p, "spellbook") != 2 || dailyUses(p, "grapple") != 0 {
		t.Errorf("dailyUses = %d/%d, want 2/0", dailyUses(p, "spellbook"), dailyUses(p, "grapple"))
	}
	// A new day resets.
	todayFn = func() string { return "2026-12-18" }
	if dailyUses(p, "spellbook") != 0 {
		t.Error("dailyUses should reset on a new day")
	}
	if got := useDaily(p, "spellbook"); got != 1 {
		t.Errorf("useDaily on new day = %d, want 1", got)
	}
	// The JSON-reloaded shape (counts as float64) reads back.
	p.SetAttribute(dailyAttr, map[string]any{
		"day":    "2026-12-18",
		"counts": map[string]any{"spellbook": float64(5)},
	})
	if dailyUses(p, "spellbook") != 5 {
		t.Errorf("reloaded dailyUses = %d, want 5", dailyUses(p, "spellbook"))
	}
	// An old day in the save reads as no uses (upstream test).
	p.SetAttribute(dailyAttr, map[string]any{
		"day":    "2000-01-01",
		"counts": map[string]any{"spellbook": float64(5)},
	})
	if dailyUses(p, "spellbook") != 0 {
		t.Error("stale daily attribute should read 0")
	}
}

func TestItemNameFallback(t *testing.T) {
	p := newCapeTestPlayer()
	if got := itemName(p, capeBySkill["MINING"].Cape); got != "Mining cape" {
		t.Errorf("itemName(mining cape) = %q, want Mining cape", got)
	}
	if got := itemName(p, 999999); got != "item" {
		t.Errorf("itemName(unknown) = %q, want item", got)
	}
}
