package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 223: league pact echo, Ava's charge/ammo sparing,
// per-event random-event rewards.

func TestLeaguePactEcho223(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{LeagueModePlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase223pact", game.Location{X: 3222, Y: 3218})
	p.Profile = "league"
	target := game.NewPlayer("phase223target", game.Location{X: 3223, Y: 3218})
	setHP(target, 99, 99)
	p.GetCombat()
	target.GetCombat()

	dmg := 20
	hit := game.NewPendingHitConfig(&p.Mobile, &target.Mobile,
		game.MeleeMethod, game.PendingHitConfig{Damage: &dmg, StatusDamage: true})
	event := &plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, Hit: hit}

	// No pact: no echo, answerer reads false.
	if pactEchoProduce223(event) {
		t.Fatal("echo without a pact")
	}
	req := map[string]any{"hit": hit, "echo": false}
	answerPactEcho223(req)
	if req["echo"] != false {
		t.Fatal("plain hit answered as echo")
	}
	if refusal := leagueSetPact223(p, "bogus"); refusal == "" {
		t.Fatal("bogus pact accepted")
	}
	if refusal := leagueSetPact223(p, "echo"); refusal != "" {
		t.Fatalf("echo pact refused: %s", refusal)
	}
	if !pactEchoProduce223(event) {
		t.Fatal("echo pact produced no echo")
	}
	var echo *game.PendingHit
	pactEchoHits223.Range(func(k, _ any) bool {
		echo, _ = k.(*game.PendingHit)
		return false
	})
	if echo == nil {
		t.Fatal("echo hit not marked")
	}
	if echo.TotalDamage() != 10 || echo.RewardsExperience() {
		t.Fatalf("echo damage/xp = %d/%v", echo.TotalDamage(),
			echo.RewardsExperience())
	}
	req = map[string]any{"hit": echo, "echo": false}
	answerPactEcho223(req)
	if req["echo"] != true {
		t.Fatal("echo hit not answered as echo")
	}
	// The echo itself never echoes again, and its marker
	// is dropped on resolve.
	echoEvent := &plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, Hit: echo}
	if pactEchoProduce223(echoEvent) {
		t.Fatal("echo re-echoed")
	}
	if _, marked := pactEchoHits223.Load(echo); marked {
		t.Fatal("echo marker not dropped")
	}
	// Non-league characters hold no pact.
	plain := game.NewPlayer("phase223plain", game.Location{X: 3222, Y: 3218})
	if leagueSetPact223(plain, "echo") == "" || leaguePact223(plain) != "" {
		t.Fatal("non-league pact accepted")
	}
	if pactEchoDamage223(0) != 0 || pactEchoDamage223(1) != 1 ||
		pactEchoDamage223(21) != 10 {
		t.Fatal("echo damage table wrong")
	}
}

func TestAvaSaving223(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{AvasAccumulatorPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	old := randFloat223
	defer func() { randFloat223 = old }()
	p := game.NewPlayer("phase223ava", game.Location{X: 3222, Y: 3218})

	// No device: nothing spared even on a zero roll.
	randFloat223 = func() float64 { return 0 }
	req := map[string]any{"player": p, "itemId": 27610, "skip": false}
	answerConsumeCharge223(req)
	if req["skip"] != false {
		t.Fatal("charge spared without a device")
	}

	wear(p, game.CapeSlot, 10499) // Ava's accumulator, 72%
	answerConsumeCharge223(req)
	if req["skip"] != true {
		t.Fatal("venator charge not spared at roll 0")
	}
	// Melee/magic charged weapons are never spared.
	req = map[string]any{"player": p, "itemId": 22323, "skip": false}
	answerConsumeCharge223(req)
	if req["skip"] != false {
		t.Fatal("sanguinesti charge spared")
	}
	// A high roll spends the charge.
	randFloat223 = func() float64 { return 0.99 }
	req = map[string]any{"player": p, "itemId": 27610, "skip": false}
	answerConsumeCharge223(req)
	if req["skip"] != false {
		t.Fatal("charge spared on a failed roll")
	}
	// Thrown ammo: each unit rolls independently.
	randFloat223 = func() float64 { return 0 }
	saving := map[string]any{"player": p, "itemId": 11959,
		"amount": 3, "saved": 0, "extra": 0}
	answerAmmoSaving223(saving)
	if saving["saved"] != 3 {
		t.Fatalf("ammo saved = %v, want 3", saving["saved"])
	}
	randFloat223 = func() float64 { return 0.99 }
	saving = map[string]any{"player": p, "itemId": 11959,
		"amount": 3, "saved": 0, "extra": 0}
	answerAmmoSaving223(saving)
	if saving["saved"] != 0 {
		t.Fatalf("ammo saved = %v, want 0", saving["saved"])
	}
}

func TestRandomReward223(t *testing.T) {
	for kind, want := range map[string]int{
		"maze": 2000, "pillory": 1500, "evil-bob": 1500,
		"mime": 1000, "genie": 750, "rick-turpentine": 500,
		"bogus": 500,
	} {
		if got := randomRewardCoins223(kind); got != want {
			t.Fatalf("coins %q = %d, want %d", kind, got, want)
		}
	}
	old := randFloat196
	randFloat196 = func() float64 { return 0.99 } // no mystery box
	defer func() { randFloat196 = old }()
	p := game.NewPlayer("phase223random", game.Location{X: 3222, Y: 3218})
	p.SetItemDefinitions(fakeDefs{})
	randomEventReward196("RandomEvents", p, "maze")
	if coins194(p) != 2000 {
		t.Fatalf("maze coins = %d, want 2000", coins194(p))
	}
	randomEventReward196("RandomEvents", p, "genie")
	if coins194(p) != 2750 {
		t.Fatalf("coins after genie = %d, want 2750", coins194(p))
	}
	if attrInt194(p, "random-events:completed") != 2 {
		t.Fatal("completion count wrong")
	}
}
