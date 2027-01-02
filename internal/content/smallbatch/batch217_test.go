package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 217: random-event emote unlocks, serpentine helm
// poison-clock protection, Wintertodt warmth/cold and the
// ring-of-life low-warmth ask.

func TestRandomEmote217(t *testing.T) {
	if len(randomEmoteVarbits217("mime")) != 4 ||
		len(randomEmoteVarbits217("drill-demon")) != 1 ||
		randomEmoteVarbits217("genie") != nil {
		t.Fatal("emote varbit table wrong")
	}
	// Stub Emotes answerer: first fresh varbit unlocks,
	// repeats answer nothing (the real answerer's shape).
	unlocked := map[string]bool{}
	stub := plugins.Plugin{
		Name: "EmotesStub217",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("emotes:unlock",
				func(payload any) {
					req, _ := payload.(map[string]any)
					varbit, _ := req["varbit"].(string)
					if varbit != "" && !unlocked[varbit] {
						unlocked[varbit] = true
						req["unlocked"] = true
					}
				})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{RandomEventsPlugin, stub},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase217mime",
		game.Location{X: 3222, Y: 3218})
	complete := func(kind string) bool {
		p.SetAttribute("random-events:active", true)
		p.SetAttribute("random-events:active-kind", kind)
		return completeRandom216(p, kind)
	}
	if !complete("mime") || !unlocked["emote_glassbox"] ||
		unlocked["emote_climbrope"] {
		t.Fatalf("first mime unlock wrong: %v", unlocked)
	}
	if !complete("mime") || !unlocked["emote_climbrope"] {
		t.Fatalf("second mime unlock wrong: %v", unlocked)
	}
	complete("mime")
	complete("mime")
	if len(unlocked) != 4 {
		t.Fatalf("mime emotes = %v", unlocked)
	}
	// Fifth mime and a genie unlock nothing new.
	complete("mime")
	complete("genie")
	if len(unlocked) != 4 {
		t.Fatalf("extra unlocks: %v", unlocked)
	}
	if !complete("drill-demon") ||
		!unlocked["emote_drilldemon"] {
		t.Fatalf("drill unlock wrong: %v", unlocked)
	}
}

func TestSerpentine217(t *testing.T) {
	p := game.NewPlayer("phase217serp",
		game.Location{X: 3222, Y: 3218})
	if serpentineProtection217(p) ||
		serpentineProtect217(p) {
		t.Fatal("bare head protected")
	}
	// Charged id but no scales: no protection.
	helm := game.NewItem(12931, 1)
	p.Equipment().Set(game.HeadSlot, helm)
	if serpentineProtection217(p) ||
		serpentineProtect217(p) {
		t.Fatal("uncharged helm protected")
	}
	if !p.GetCombat().PoisonClock().Finished() {
		t.Fatal("uncharged helm touched poison clock")
	}
	// Scales remaining: protection refreshes the clock
	// (poison Finished false, venom immune).
	setMetaInt188(&helm, serpentineMeta190, 500)
	p.Equipment().Set(game.HeadSlot, helm)
	if !serpentineProtection217(p) ||
		!serpentineProtect217(p) {
		t.Fatal("charged helm did not protect")
	}
	clock := p.GetCombat().PoisonClock()
	if clock.Finished() || !clock.IsVenomImmune() {
		t.Fatal("poison clock not protected")
	}
	// Through the hub answerer.
	hub := plugins.NewHub(
		[]plugins.Plugin{SerpentineHelmPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	req := map[string]any{"player": p, "active": false}
	instance.api("SerpentineHelm").EmitCustomEvent(
		"serpentine-helm:protection", req)
	if req["active"] != true {
		t.Fatalf("protection answer = %v", req)
	}
}

func TestWintertodt217(t *testing.T) {
	p := game.NewPlayer("phase217todt",
		game.Location{X: 1620, Y: 3980})
	// Outside: no drain, no bite.
	if wintertodtCold217(p) {
		t.Fatal("cold outside")
	}
	p.SetAttribute("wintertodt:inside", true)
	p.SetAttribute(wintertodtWarmthAttr217, 2)
	p.SetAttribute(wintertodtTicksAttr217, 0)
	// Nine ticks: nothing yet. Tenth: warmth drops.
	for i := 0; i < 9; i++ {
		if wintertodtCold217(p) {
			t.Fatal("early cold tick")
		}
	}
	if wintertodtCold217(p) ||
		attrInt194(p, wintertodtWarmthAttr217) != 1 {
		t.Fatal("warmth did not drain")
	}
	// Brazier warmth clamps at the cap.
	if wintertodtWarm217(p, 1000) != wintertodtMaxWarmth217 {
		t.Fatal("warmth cap wrong")
	}
	// Empty warmth bites every tenth tick.
	p.SetAttribute(wintertodtWarmthAttr217, 0)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 99)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 99)
	for i := 0; i < 9; i++ {
		wintertodtCold217(p)
	}
	if !wintertodtCold217(p) {
		t.Fatal("empty warmth did not bite")
	}
	// Low Hitpoints: the ring is asked and a save clears
	// inside instead of biting.
	saved := false
	stub := plugins.Plugin{
		Name: "RingStub217",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("ring-of-life:activate",
				func(payload any) {
					req, _ := payload.(map[string]any)
					req["activated"] = true
					saved = true
				})
		},
	}
	hub := plugins.NewHub(
		[]plugins.Plugin{WintertodtPlugin, stub},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p.SetAttribute("wintertodt:inside", true)
	p.SetAttribute(wintertodtWarmthAttr217, 0)
	p.SetAttribute(wintertodtTicksAttr217, 9)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 11)
	if wintertodtCold217(p) || !saved ||
		attrBool194(p, "wintertodt:inside") {
		t.Fatal("ring save did not clear inside")
	}
}
