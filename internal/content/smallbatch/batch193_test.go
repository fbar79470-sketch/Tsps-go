package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

func pinRand193(t *testing.T, value float64) {
	t.Helper()
	previous := randFloat193
	randFloat193 = func() float64 { return value }
	t.Cleanup(func() { randFloat193 = previous })
}

func TestGameUpdateParse193(t *testing.T) {
	for token, want := range map[string]int{
		"30": 30, "30s": 30, "20m": 1200, "1h": 3600,
	} {
		got, ok := parseGameUpdate193(token)
		if !ok || got != want {
			t.Fatalf("parse %q = %d/%v, want %d", token, got, ok, want)
		}
	}
	for _, token := range []string{"", "0", "-5", "25h", "abc", "1.5m"} {
		if _, ok := parseGameUpdate193(token); ok {
			t.Fatalf("parse %q accepted", token)
		}
	}
	if formatCountdown193(125) != "02:05" {
		t.Fatalf("countdown = %q", formatCountdown193(125))
	}
	startGameUpdate193(3600, "test", nil)
	if !gameUpdateScheduled193() || gameUpdateRemaining193() <= 0 {
		t.Fatal("update not scheduled")
	}
	if !cancelGameUpdate193() || gameUpdateScheduled193() {
		t.Fatal("update not cancelled")
	}
}

func TestFishingCraneChance193(t *testing.T) {
	if craneChance193(1) >= craneChance193(99) {
		t.Fatal("chance does not rise with level")
	}
	p, _ := testPlayer()
	if plank := craneSupplies193(p, 0); plank != 0 {
		t.Fatalf("supplies without levels = %d", plank)
	}
	p.Skills().SetMaxLevel(game.SkillCrafting, 30)
	p.Skills().SetCurrentLevels(game.SkillCrafting, 30)
	p.Skills().SetMaxLevel(game.SkillConstruction, 30)
	p.Skills().SetCurrentLevels(game.SkillConstruction, 30)
	p.Inventory().Adds(2347, 1)
	p.Inventory().Adds(960, 3)
	p.Inventory().Adds(4819, 9)
	if plank := craneSupplies193(p, 0); plank != 960 {
		t.Fatalf("plank = %d, want 960", plank)
	}
}

func TestHolidayUnlock193(t *testing.T) {
	p, _ := testPlayer()
	req := map[string]any{"player": p, "items": []string{"wwf_toy_tiger"}}
	holidayUnlock193(req)
	if accepted, _ := req["accepted"].(bool); !accepted {
		t.Fatal("unlock refused")
	}
	if !containsString193(holidayUnlocked193(p), "wwf_toy_tiger") {
		t.Fatalf("unlocked = %v", holidayUnlocked193(p))
	}
	// Second unlock is idempotent.
	holidayUnlock193(req)
	if len(holidayUnlocked193(p)) != 1 {
		t.Fatalf("unlocked = %v", holidayUnlocked193(p))
	}
}

func TestDecantPool193(t *testing.T) {
	if full, rest := decantPool193(10, 4); full != 2 || rest != 2 {
		t.Fatalf("pool 10/4 = %d/%d", full, rest)
	}
	if full, rest := decantPool193(3, 4); full != 0 || rest != 3 {
		t.Fatalf("pool 3/4 = %d/%d", full, rest)
	}
	if len(jewelleryFamilies193) != 8 {
		t.Fatalf("jewellery families = %d", len(jewelleryFamilies193))
	}
}

func TestBarnabyFare193(t *testing.T) {
	p, _ := testPlayer()
	if fare := barnabyFare193(p); fare != 30 {
		t.Fatalf("fare = %d, want 30", fare)
	}
	wear(p, game.HandsSlot, 11136)
	if fare := barnabyFare193(p); fare != 15 {
		t.Fatalf("gloves fare = %d, want 15", fare)
	}
	if len(barnabyPorts193) != 3 {
		t.Fatalf("ports = %d", len(barnabyPorts193))
	}
}

func TestArchery193(t *testing.T) {
	if archeryTickets193(95) != 9 {
		t.Fatalf("tickets = %d", archeryTickets193(95))
	}
	score, caption := archeryScoreShot193(100000, func() float64 { return 0 })
	if score != 100 || caption != "Bulls-Eye!" {
		t.Fatalf("bullseye = %d %q", score, caption)
	}
	score, caption = archeryScoreShot193(0, func() float64 { return 1 })
	if score != 0 || caption != "You missed!" {
		t.Fatalf("miss = %d %q", score, caption)
	}
	if archeryScoreMessage193(0) == "" || archeryScoreMessage193(95) == "" {
		t.Fatal("score messages empty")
	}
}

func TestHolidayToys193(t *testing.T) {
	if treeHuggingTitle193(0) != "What's a tree?" ||
		treeHuggingTitle193(75) != "At One With Trees" {
		t.Fatal("tree titles wrong")
	}
	if len(holidayToys193) < 10 {
		t.Fatalf("toys = %d", len(holidayToys193))
	}
}

func TestChargeWeapons193(t *testing.T) {
	p, _ := testPlayer()
	item := game.NewItem(28919, 1)
	tonalztics193.setCharges(&item, 100)
	if item.ID() != 28922 || tonalztics193.charges(item) != 100 {
		t.Fatalf("tonalztics = %d/%d", item.ID(), tonalztics193.charges(item))
	}
	tonalztics193.setCharges(&item, 0)
	if item.ID() != 28919 {
		t.Fatalf("tonalztics uncharged id = %d", item.ID())
	}
	// Ether weapons: activation deposit tracked in meta.
	bow := game.NewItem(27652, 1)
	if webweaver193.activated(bow) {
		t.Fatal("fresh bow activated")
	}
	setMetaInt188(&bow, webweaver193.paidMeta, 1)
	if !webweaver193.activated(bow) {
		t.Fatal("paid bow not activated")
	}
	// Pharaoh capacity defaults to 3 without diary answers.
	if capacity := pharaohCapacity193(p); capacity != 3 {
		t.Fatalf("pharaoh capacity = %d", capacity)
	}
	if charges := pharaohCharges193(p); charges != 0 {
		t.Fatalf("pharaoh charges = %d", charges)
	}
	// Ring of elements charge pool clamps.
	p.SetAttribute(ringElementsAttr193, 20000)
	if charges := ringElementsCharges193(p); charges != 10000 {
		t.Fatalf("ring charges = %d", charges)
	}
	// Dragonfire shield charge id swap.
	shield := game.NewItem(11284, 1)
	if dfsCharges193(shield) != 0 {
		t.Fatal("uncharged shield has charges")
	}
	dfsSetCharges193(&shield, 50)
	if shield.ID() != 11283 || dfsCharges193(shield) != 50 {
		t.Fatalf("shield = %d/%d", shield.ID(), dfsCharges193(shield))
	}
	dfsSetCharges193(&shield, 0)
	if shield.ID() != 11284 {
		t.Fatalf("shield empty id = %d", shield.ID())
	}
	// Lithic stacks clamp.
	p.SetAttribute(lithicStacksAttr193, 99)
	if stacks := lithicStacks193(p); stacks != 14 {
		t.Fatalf("lithic stacks = %d", stacks)
	}
}

func TestElvargDragonfire193(t *testing.T) {
	if maxHit, _ := elvargDragonfireMax193(false, false, false, false); maxHit != 70 {
		t.Fatalf("unprotected max = %d", maxHit)
	}
	if maxHit, _ := elvargDragonfireMax193(true, true, true, false); maxHit != 4 {
		t.Fatalf("full protection max = %d", maxHit)
	}
	if maxHit, _ := elvargDragonfireMax193(false, false, false, true); maxHit != 0 {
		t.Fatalf("super antifire max = %d", maxHit)
	}
}

func TestGiantMoleBurrow193(t *testing.T) {
	if !moleShouldBurrow193(50, 200, 0.1) {
		t.Fatal("mole should burrow at 25%")
	}
	if moleShouldBurrow193(190, 200, 0.1) {
		t.Fatal("mole burrows at 95%")
	}
	if moleShouldBurrow193(10, 200, 0.1) {
		t.Fatal("mole burrows at 10 hp")
	}
	if moleShouldBurrow193(50, 200, 0.9) {
		t.Fatal("mole burrows on failed roll")
	}
	if len(moleBurrowSpots193) != 13 {
		t.Fatalf("burrow spots = %d", len(moleBurrowSpots193))
	}
}

func TestLeversAndMusic193(t *testing.T) {
	if len(levers193) != 5 {
		t.Fatalf("levers = %d", len(levers193))
	}
	p, _ := testPlayer()
	if !musicUnlock193(p, 39, true) {
		t.Fatal("music unlock failed")
	}
	if musicUnlock193(p, 39, true) {
		t.Fatal("music unlock not idempotent")
	}
	if len(musicUnlocked193(p)) != 1 {
		t.Fatalf("unlocked tracks = %v", musicUnlocked193(p))
	}
}
