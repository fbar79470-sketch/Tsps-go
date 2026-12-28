// Worship tests, mirroring ectofuntus-worship.test.cjs.
// XP asserts the Go whole-XP truncation (bat 21 per
// worship) where TS retains tenths (21.2); the residual is
// recorded in worship.go.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// worshipFixture builds a worship-ready player: meal pots
// and slime buckets interleaved, optional worn zealot
// pieces, prayer level and unclaimed tokens.
func worshipFixture(t *testing.T, e *ectofuntus, meal string, count int, worn int, prayer, tokens int, slime bool) (*game.Player, *fakeSession) {
	t.Helper()
	p, sess := newTestPlayer("worshipper", game.Location{X: 3659, Y: 3522, Z: 0})
	setLevel(p, game.SkillPrayer, prayer)
	for i := 0; i < count; i++ {
		if meal != "" {
			give(p, fixtureID(meal), 1)
		}
		if slime {
			give(p, BucketOfSlimeID, 1)
		}
	}
	slots := []int{game.HeadSlot, game.BodySlot, game.LegSlot, game.FeetSlot}
	for i := 0; i < worn && i < len(e.tables.ZealotPieces); i++ {
		p.Equipment().SetItem(slots[i], game.NewItem(e.tables.ZealotPieces[i], 1))
	}
	e.setTokens(p, tokens)
	sess.varbits = nil
	return p, sess
}

func TestWorshipBatXPAndRewards(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := worshipFixture(t, e, "pot_bonemeal_bat", 5, 0, 70, 0, true)
	for i := 1; i <= 5; i++ {
		tickTo(e, int64(i))
		if !e.worship(p) {
			t.Fatalf("worship %d not claimed", i)
		}
		// Go truncation: 21 whole XP per worship (TS: 21.2
		// retained, 106 over five).
		if got := prayerXP(p); got != 21*i {
			t.Errorf("XP after %d worships = %d, want %d", i, got, 21*i)
		}
	}
	if got := countItem(p, PotID); got != 5 {
		t.Errorf("pots = %d, want 5", got)
	}
	if got := countItem(p, BucketID); got != 5 {
		t.Errorf("buckets = %d, want 5", got)
	}
	if got := e.tokens(p); got != 25 {
		t.Errorf("tokens = %d, want 25", got)
	}
}

func TestWorshipSameTickOnce(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := worshipFixture(t, e, "pot_bonemeal_bat", 5, 0, 70, 0, true)
	tickTo(e, 1)
	for i := 0; i < 5; i++ {
		e.worship(p)
	}
	if got := prayerXP(p); got != 21 {
		t.Errorf("XP = %d, want 21 (one worship)", got)
	}
	if got := countItem(p, PotID); got != 1 {
		t.Errorf("pots = %d, want 1", got)
	}
	if got := e.tokens(p); got != 5 {
		t.Errorf("tokens = %d, want 5", got)
	}
	// The next tick worships again.
	tickTo(e, 2)
	e.worship(p)
	if got := e.tokens(p); got != 10 {
		t.Errorf("tokens after next tick = %d, want 10", got)
	}
}

func TestWorshipSwapsAndFeedback(t *testing.T) {
	e, emitted := newTestEctofuntus(t)
	p, sess := worshipFixture(t, e, "pot_bonemeal_big", 3, 0, 70, 0, true)
	before := make([]int, 6)
	for i := 0; i < 6; i++ {
		before[i] = p.Inventory().Items()[i].ID()
	}
	tickTo(e, 1)
	e.worship(p)
	tickTo(e, 2)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocEctofuntus, ItemID: fixtureID("pot_bonemeal_big")}
	e.useOnEctofuntus(ev)
	if !ev.Handled {
		t.Fatalf("bonemeal use not handled")
	}
	tickTo(e, 3)
	ev2 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocEctofuntus, ItemID: BucketOfSlimeID}
	e.useOnEctofuntus(ev2)
	if !ev2.Handled {
		t.Fatalf("slime use not handled")
	}
	if got := prayerXP(p); got != 180 {
		t.Errorf("XP = %d, want 180 (3 x 60)", got)
	}
	if got := e.tokens(p); got != 15 {
		t.Errorf("tokens = %d, want 15", got)
	}
	for i := 0; i < 6; i++ {
		want := BucketID
		if before[i] == fixtureID("pot_bonemeal_big") {
			want = PotID
		}
		if got := p.Inventory().Items()[i].ID(); got != want {
			t.Errorf("slot %d = %d, want %d (in-slot swap)", i, got, want)
		}
	}
	if anim := p.Animation(); anim == nil || anim.ID != e.tables.SeqPrayer {
		t.Errorf("animation = %v, want ahoy_prayer", anim)
	}
	if got := sess.soundCount(worshipSound); got != 3 {
		t.Errorf("worship sounds = %d, want 3", got)
	}
	if got := sess.typedCount(spamChatType, "You put some ectoplasm and bonemeal into the Ectofuntus, and worship it."); got != 3 {
		t.Errorf("worship spam lines = %d, want 3", got)
	}
	events := emitted.find(WorshippedEventName)
	if len(events) != 3 {
		t.Fatalf("worshipped events = %d, want 3", len(events))
	}
	if ev, ok := events[0].(*WorshippedEvent); !ok || ev.ItemID != fixtureID("pot_bonemeal_big") || ev.Player != p {
		t.Errorf("worshipped payload = %+v, want big pot + player", events[0])
	}
}

func TestWorshipZealotBoundaries(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	for pieces := 1; pieces <= 4; pieces++ {
		chance := float64(pieces) * saveChancePerPiece
		for _, tc := range []struct {
			roll  float64
			saved bool
		}{{chance - 0.00001, true}, {chance, false}} {
			roll := tc.roll
			e.randFloat = func() float64 { return roll }
			p, _ := worshipFixture(t, e, "pot_bonemeal_bat", 1, pieces, 70, 0, true)
			tickTo(e, e.tick+1)
			e.worship(p)
			wantMeal, wantSlime, wantPot, wantBucket := 0, 0, 1, 1
			if tc.saved {
				wantMeal, wantSlime, wantPot, wantBucket = 1, 1, 0, 0
			}
			if got := countItem(p, fixtureID("pot_bonemeal_bat")); got != wantMeal {
				t.Errorf("%d pieces roll %v: meal = %d, want %d", pieces, roll, got, wantMeal)
			}
			if got := countItem(p, BucketOfSlimeID); got != wantSlime {
				t.Errorf("%d pieces roll %v: slime = %d, want %d", pieces, roll, got, wantSlime)
			}
			if got := countItem(p, PotID); got != wantPot {
				t.Errorf("%d pieces roll %v: pot = %d, want %d", pieces, roll, got, wantPot)
			}
			if got := countItem(p, BucketID); got != wantBucket {
				t.Errorf("%d pieces roll %v: bucket = %d, want %d", pieces, roll, got, wantBucket)
			}
			if got := prayerXP(p); got != 21 {
				t.Errorf("%d pieces roll %v: XP = %d, want 21 (award either way)", pieces, roll, got)
			}
			if got := e.tokens(p); got != 5 {
				t.Errorf("%d pieces roll %v: tokens = %d, want 5", pieces, roll, got)
			}
		}
	}
}

func TestWorshipCarriedRobesDoNotSave(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	e.randFloat = func() float64 { return 0 }
	p, _ := worshipFixture(t, e, "pot_bonemeal_bat", 1, 0, 70, 0, true)
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(9999, 1)) // unrelated worn piece
	for _, id := range e.tables.ZealotPieces {
		give(p, id, 1)
	}
	tickTo(e, 1)
	e.worship(p)
	if got := countItem(p, fixtureID("pot_bonemeal_bat")); got != 0 {
		t.Errorf("meal = %d, want 0 (carried robes do not save)", got)
	}
	if got := countItem(p, BucketOfSlimeID); got != 0 {
		t.Errorf("slime = %d, want 0", got)
	}
}

func TestWorshipRefusalsDoNotRoll(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	rolls := 0
	e.randFloat = func() float64 { rolls++; return 0 }
	cases := []struct {
		meal   string
		slime  bool
		prayer int
		tokens int
		box    string
	}{
		{"", false, 70, 0, "You don't have any ectoplasm or crushed bones to put into the<br>Ectofuntus."},
		{"pot_bonemeal_bat", false, 70, 0, "You need a bucket of ectoplasm to put into the Ectofuntus."},
		{"", true, 70, 0, "You need a pot of crushed bones to put into the Ectofuntus."},
		{"pot_bonemeal_dragon_superior", true, 69, 0, "You need a pot of crushed bones to put into the Ectofuntus."},
		{"pot_bonemeal_bat", true, 70, 1000, "There isn't room to put any more in."},
	}
	for i, tc := range cases {
		p, sess := worshipFixture(t, e, tc.meal, 1, 4, tc.prayer, tc.tokens, tc.slime)
		before := make([]int, len(p.Inventory().Items()))
		for j, item := range p.Inventory().Items() {
			before[j] = item.ID()
		}
		tickTo(e, e.tick+1)
		e.worship(p)
		if got := prayerXP(p); got != 0 {
			t.Errorf("case %d: XP = %d, want 0", i, got)
		}
		if got := e.tokens(p); got != tc.tokens {
			t.Errorf("case %d: tokens = %d, want %d", i, got, tc.tokens)
		}
		for j, item := range p.Inventory().Items() {
			if item.ID() != before[j] {
				t.Errorf("case %d: slot %d changed %d -> %d on refusal", i, j, before[j], item.ID())
			}
		}
		if !sess.hasStatement(tc.box) {
			t.Errorf("case %d: statements = %v, want %q", i, sess.strings, tc.box)
		}
	}
	if rolls != 0 {
		t.Errorf("zealot rolls = %d, want 0 (checks fail before the roll)", rolls)
	}
}

func TestWorshipCapBoundary(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	e.randFloat = func() float64 { return 0 } // saved offering
	p, sess := worshipFixture(t, e, "pot_bonemeal_bat", 1, 4, 70, 995, true)
	tickTo(e, 1)
	e.worship(p)
	tickTo(e, 2)
	e.worship(p)
	if got := e.tokens(p); got != 1000 {
		t.Errorf("tokens = %d, want 1000 (995 + 5 reaches the cap)", got)
	}
	if got := prayerXP(p); got != 21 {
		t.Errorf("XP = %d, want 21 (one worship)", got)
	}
	if got := countItem(p, fixtureID("pot_bonemeal_bat")); got != 1 {
		t.Errorf("meal = %d, want 1 (saved, then refused)", got)
	}
	if !sess.hasStatement("There isn't room to put any more in.") {
		t.Errorf("statements = %v, want the cap box", sess.strings)
	}

	// 996 refuses outright; 995 without a save also lands.
	p2, _ := worshipFixture(t, e, "pot_bonemeal_bat", 1, 0, 70, 996, true)
	tickTo(e, 3)
	e.worship(p2)
	if got := e.tokens(p2); got != 996 {
		t.Errorf("tokens at 996 = %d, want 996 (refused)", got)
	}
	if got := countItem(p2, fixtureID("pot_bonemeal_bat")); got != 1 {
		t.Errorf("meal at 996 = %d, want 1 (untouched)", got)
	}
}

func TestWorshipSuperiorPassedOver(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := worshipFixture(t, e, "", 0, 0, 69, 0, false)
	give(p, fixtureID("pot_bonemeal_dragon_superior"), 1)
	give(p, fixtureID("pot_bonemeal_bat"), 1)
	give(p, BucketOfSlimeID, 1)
	tickTo(e, 1)
	e.worship(p)
	if got := prayerXP(p); got != 21 {
		t.Errorf("XP = %d, want 21 (bat worshipped, superior passed over)", got)
	}
	if got := countItem(p, fixtureID("pot_bonemeal_dragon_superior")); got != 1 {
		t.Errorf("superior pots = %d, want 1 (kept)", got)
	}
	// At 70 the superior is worshipped first (earlier slot).
	setLevel(p, game.SkillPrayer, 70)
	give(p, BucketOfSlimeID, 1)
	tickTo(e, 2)
	e.worship(p)
	if got := prayerXP(p); got != 21+600 {
		t.Errorf("XP at 70 = %d, want %d", got, 21+600)
	}
}

func TestWorshipUseFallThroughs(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := worshipFixture(t, e, "pot_bonemeal_bat", 1, 0, 70, 0, true)
	// A bone on the Ectofuntus claims nothing.
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocEctofuntus, ItemID: fixtureID("big_bones")}
	e.useOnEctofuntus(ev)
	if ev.Handled {
		t.Errorf("bone use handled, want fall-through")
	}
	// Bonemeal on another object claims nothing.
	ev2 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: e.tables.LocLoader, ItemID: fixtureID("pot_bonemeal_bat")}
	e.useOnEctofuntus(ev2)
	if ev2.Handled {
		t.Errorf("bonemeal-on-loader handled, want fall-through")
	}
	if got := e.tokens(p); got != 0 {
		t.Errorf("tokens = %d, want 0", got)
	}
}
