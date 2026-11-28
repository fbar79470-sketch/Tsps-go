package game

import (
	"testing"
)

// Phase 52 coordinator tests: the altar drain reset
// (ResetPrayerDrain) and the Player-level dying accessor
// (Player.IsDying), both added at integration for the Prayer
// altar handlers. Fixtures only: combatTestPlayer and
// setPlayerLevels come from combat_test_helpers_test.go.
//
// ResetPrayerDrain grounds in PrayerHandler.ts
// setPrayerPointDrain(0) via Altars.plugin.js:96 ("praying
// at an altar resets the timer on Prayer point draining
// effects"); IsDying grounds in Altars.plugin.js:196
// (player.isDyingReturn?.() === true).

func TestResetPrayerDrain(t *testing.T) {
	p, _ := combatTestPlayer(t, "drain", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99})
	if !ActivatePrayer(p, PrayerThickSkin) {
		t.Fatal("ActivatePrayer(Thick Skin) = false, want true")
	}
	// Five drain ticks: the first is the free activation
	// tick; the next four accumulate drainEffect 1 each
	// against resistance 60, so no whole point is lost but
	// the accumulator is non-zero.
	for i := 0; i < 5; i++ {
		ProcessDrain(p)
	}
	s := prayerStateFor(&p.Mobile)
	if s.pointDrain <= 0 {
		t.Fatalf("pointDrain = %v after 5 ticks, want > 0", s.pointDrain)
	}
	ResetPrayerDrain(p)
	if s.pointDrain != 0 {
		t.Errorf("pointDrain = %v after ResetPrayerDrain, want 0", s.pointDrain)
	}
	// The loop itself keeps running while prayers are active
	// — only the accumulated fraction is cleared.
	if !s.draining || !PrayerActive(&p.Mobile, PrayerThickSkin) {
		t.Error("drain stopped or prayer deactivated by ResetPrayerDrain, want both still on")
	}
	// Nil player: no panic.
	ResetPrayerDrain(nil)
}

func TestPlayerIsDying(t *testing.T) {
	p, _ := combatTestPlayer(t, "dying", 3000, 3000)
	// A fresh player reads not-dying: the identity binds
	// through Player.GetCombat, not the bare Mobile (whose
	// unbound Combat would answer the unknown combatant's
	// fail-closed true).
	if p.IsDying() {
		t.Error("IsDying() = true for a fresh player, want false")
	}
	combatantFor(&p.Mobile).SetDying(true)
	if !p.IsDying() {
		t.Error("IsDying() = false after SetDying(true), want true")
	}
	combatantFor(&p.Mobile).SetDying(false)
	if p.IsDying() {
		t.Error("IsDying() = true after SetDying(false), want false")
	}
	if (*Player)(nil).IsDying() {
		t.Error("IsDying() = true for a nil player, want false")
	}
}
