// Shadow Veil pickpocket tests (Pickpocket.Thieving.js:375,
// Phase 63 Slice C: the veil the Arceuus self-cast stamps).
package thieving

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

func hasLine(lines []string, want string) bool {
	for _, m := range lines {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

// TestShadowVeilProtectsRoll: a live veil avoids ~15% of
// the time; an expired or absent veil never does.
func TestShadowVeilProtectsRoll(t *testing.T) {
	s, _, _ := newTestThieving()
	s.cycleFunc = func() int64 { return 100 }
	p := newTestPlayer("veiled")

	// No veil: never protects.
	for i := 0; i < 100; i++ {
		if shadowVeilProtects(s, p) {
			t.Fatal("protected without a veil")
		}
	}
	// An expired veil (until == cycle is not > cycle).
	p.SetAttribute(game.ArceuusShadowVeilUntilAttribute, int64(100))
	for i := 0; i < 100; i++ {
		if shadowVeilProtects(s, p) {
			t.Fatal("protected with an expired veil")
		}
	}
	// A live veil: 15% of 2000 rolls, loosely bounded.
	p.SetAttribute(game.ArceuusShadowVeilUntilAttribute, int64(200))
	avoids := 0
	for i := 0; i < 2000; i++ {
		if shadowVeilProtects(s, p) {
			avoids++
		}
	}
	if avoids < 150 || avoids > 450 {
		t.Errorf("avoids = %d/2000, want ~300 (15%%)", avoids)
	}
}

// TestFailShadowVeilPreventsNotice: a veiled failure sends
// only the veil line — no fail line, no caughtAt stamp, no
// caught task (Pickpocket.Thieving.js:375-378).
func TestFailShadowVeilPreventsNotice(t *testing.T) {
	s, _, _ := newTestThieving()
	s.cycleFunc = func() int64 { return 100 }
	p := newTestPlayer("unnoticed")
	sess := &fakeSession{}
	p.Session = sess
	p.SetAttribute(game.ArceuusShadowVeilUntilAttribute, int64(200))

	avoided := false
	for i := 0; i < 500 && !avoided; i++ {
		delete(s.caughtAt, p)
		beforeSpam := len(sess.spam)
		s.fail(p, nil, nil, "Man")
		if hasLine(sess.messages, "Your shadow veil prevents you from being noticed.") {
			avoided = true
			if len(sess.spam) != beforeSpam {
				t.Errorf("fail line sent on a veiled failure; spam %v", sess.spam)
			}
			if _, ok := s.caughtAt[p]; ok {
				t.Error("caughtAt stamped on a veiled failure")
			}
		} else {
			// Not avoided: the ordinary failure ran.
			if !hasLine(sess.spam, "You fail to pick Man's pocket.") {
				t.Fatalf("neither veil line nor fail line; spam %v messages %v", sess.spam, sess.messages)
			}
			if _, ok := s.caughtAt[p]; !ok {
				t.Fatal("caughtAt not stamped on an ordinary failure")
			}
		}
	}
	if !avoided {
		t.Fatal("veil never avoided in 500 failures")
	}
}

// TestFailShadowVeilBeforeDodgyNecklace: the veil rolls in
// fail(), before the caught task's dodgy necklace — a
// veiled failure spends no necklace charge (Wiki: Shadow
// Veil is rolled before the necklace,
// Pickpocket.Thieving.js:44).
func TestFailShadowVeilBeforeDodgyNecklace(t *testing.T) {
	s, _, _ := newTestThieving()
	s.cycleFunc = func() int64 { return 100 }
	p := newTestPlayer("veilfirst")
	p.SetItemDefinitions(fakeItemDefs{
		stackable: map[int]bool{fxCoins: true},
		names:     map[int]string{fxCoins: "Coins", 21143: "Dodgy necklace"},
	})
	sess := &fakeSession{}
	p.Session = sess
	p.Equipment().Set(game.AmuletSlot, game.NewItem(21143, 1))
	p.SetAttribute(game.ArceuusShadowVeilUntilAttribute, int64(200))

	avoided := false
	for i := 0; i < 500 && !avoided; i++ {
		delete(s.caughtAt, p)
		s.fail(p, nil, nil, "Man")
		if hasLine(sess.messages, "Your shadow veil prevents you from being noticed.") {
			avoided = true
		}
	}
	if !avoided {
		t.Fatal("veil never avoided in 500 failures")
	}
	// The necklace was never consulted: full charges, still worn.
	if got := dodgyChargesLeft(p); got != dodgyNecklaceCharges {
		t.Errorf("dodgy charges = %d, want %d (veil rolls first)", got, dodgyNecklaceCharges)
	}
	if wornName(p, game.AmuletSlot) != "dodgy necklace" {
		t.Error("dodgy necklace gone after a veiled failure")
	}
	if hasLine(sess.messages, "dodgy necklace protects you") {
		t.Error("dodgy necklace line sent on a veiled failure")
	}
}
