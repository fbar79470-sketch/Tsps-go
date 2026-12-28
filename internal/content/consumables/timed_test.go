package consumables

// Timed-processor tests: divine pin/warn/expire/shock,
// overload damage/refresh/expire, prayer regeneration,
// stamina, boost decay with Preserve, pause/resume time
// shifting, menaphite, and prayer enhance. The harness
// clock is fake; h.now is advanced directly.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// TestDivineLifecycle: pin, warn at 30 ticks, expire to
// base, the shock, and the pending-shock canUse.
func TestDivineLifecycle(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("DIVINE_SUPER_ATTACK_POTION_4_"))
	h.drink(p, slot)
	if got := current(p, game.SkillAttack); got != 118 {
		t.Fatalf("Attack = %d, want 118", got)
	}
	if graphic := p.Graphic(); graphic == nil || graphic.ID != divineShockGraphic {
		t.Errorf("graphic = %v, want %d", graphic, divineShockGraphic)
	}
	// The shock: 10 damage and the player's own hurt voice.
	h.applyHits(p)
	if got := current(p, game.SkillHitpoints); got != 89 {
		t.Errorf("HP = %d, want 89 after the shock", got)
	}
	hurtHeard := false
	for _, sound := range sess.sounds {
		for _, id := range []int{518, 519, 520, 521, 509, 510} {
			if sound == id {
				hurtHeard = true
			}
		}
	}
	if !hurtHeard {
		t.Errorf("sounds = %v, want a hurt voice", sess.sounds)
	}
	// A drain lowers the held target (noteDivineDrain):
	// the pin then holds the drained level.
	setCurrent(p, game.SkillAttack, 110)
	h.process(p)
	if got := current(p, game.SkillAttack); got != 110 {
		t.Errorf("Attack = %d, want 110 (drain lowered the target)", got)
	}
	// The pin holds against boost decay: a full decay
	// cycle leaves the drained-but-held level alone.
	h.process(p) // starts the boost cycle
	h.now += boostDecayMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 110 {
		t.Errorf("Attack = %d, want 110 (held against decay)", got)
	}
	h.now = start
	// Warn 30 ticks (18s) out.
	h.now = start + divineDurationMs - divineWarningMs
	h.process(p)
	if !sess.hasMessage(divineWarning) {
		t.Errorf("messages = %v, want the divine warning", sess.messages)
	}
	// Expire: back to base, worn-off line, state gone.
	h.now = start + divineDurationMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 99 {
		t.Errorf("Attack = %d, want 99 at expiry", got)
	}
	if !sess.hasMessage(divineWornOff) {
		t.Errorf("messages = %v, want the worn-off line", sess.messages)
	}
	if attrMap(p, attrDivineState) != nil {
		t.Error("divine state survived expiry")
	}

	// Pending shock counts against canUse.
	p2, sess2 := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 20)
	slot = give(t, p2, itemID("DIVINE_SUPER_ATTACK_POTION_4_"))
	h.drink(p2, slot)
	for i := 0; i < 3; i++ {
		h.tick(p2)
	}
	slot = give(t, p2, itemID("DIVINE_SUPER_STRENGTH_POTION_4_"))
	h.drink(p2, slot)
	if !sess2.hasMessage("You need more than 10 hitpoints to survive the power of a divine potion.") {
		t.Errorf("messages = %v, want the pending-shock refusal", sess2.messages)
	}
	if got := current(p2, game.SkillStrength); got != 99 {
		t.Errorf("Strength = %d, want 99 (refused)", got)
	}
	h.applyHits(p2) // shock lands: HP 10
	setCurrent(p2, game.SkillHitpoints, 25)
	h.drink(p2, slot)
	if got := current(p2, game.SkillStrength); got != 118 {
		t.Errorf("Strength = %d, want 118 after the shock cleared", got)
	}

	// Ranging-only warning wording, and death clears
	// silently.
	p3, sess3 := h.player("carol")
	maxed(p3)
	start = h.now
	slot = give(t, p3, itemID("DIVINE_RANGING_POTION_4_"))
	h.drink(p3, slot)
	h.now = start + divineDurationMs - divineWarningMs
	h.process(p3)
	if !sess3.hasMessage(divineRangingWarn) {
		t.Errorf("messages = %v, want the ranging warning", sess3.messages)
	}
	h.hub.EmitCustomEvent("player:died", &game.PlayerDiedEvent{Player: p3})
	if attrMap(p3, attrDivineState) != nil {
		t.Error("divine state survived death")
	}
	if sess3.hasMessage(divineWornOff) {
		t.Error("death sent the worn-off line")
	}
}

// TestOverloadLifecycle: five damage ticks, the 15s
// refresh, expiry heal, and boost-decay pinning.
func TestOverloadLifecycle(t *testing.T) {
	h := newHarness(t)
	h.areaInside[raidArea] = true
	p, sess := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("OVERLOAD_4__5")) // Overload (+) gourd
	h.drink(p, slot)
	for _, skill := range overloadSkills {
		if got := current(p, skill); got != 120 {
			t.Fatalf("%s = %d, want 120 (99+6+floor(99*0.16))", skillName(skill), got)
		}
	}
	for hit := 1; hit <= 5; hit++ {
		h.now += overloadDamageIntervalMs
		h.process(p)
		h.applyHits(p)
		if want := 99 - 10*hit; current(p, game.SkillHitpoints) != want {
			t.Errorf("HP after hit %d = %d, want %d", hit, current(p, game.SkillHitpoints), want)
		}
	}
	h.now += overloadDamageIntervalMs
	h.process(p)
	h.applyHits(p)
	if got := current(p, game.SkillHitpoints); got != 49 {
		t.Errorf("HP = %d, want 49 (no sixth hit)", got)
	}
	// Refresh restores drained skills.
	setCurrent(p, game.SkillAttack, 100)
	h.now = start + overloadRefreshMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 120 {
		t.Errorf("Attack = %d, want 120 after the refresh", got)
	}
	// Boost decay leaves overload skills pinned.
	h.process(p) // starts the cycle
	h.now += boostDecayMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 120 {
		t.Errorf("Attack = %d, want 120 (pinned under overload)", got)
	}
	// Expiry: skills to base, heal 50, the line.
	h.now = start + overloadDurationMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 99 {
		t.Errorf("Attack = %d, want 99 at expiry", got)
	}
	if got := current(p, game.SkillHitpoints); got != 99 {
		t.Errorf("HP = %d, want 99 (49+50)", got)
	}
	if !sess.hasMessage(overloadWornOff) {
		t.Errorf("messages = %v, want the overload worn-off line", sess.messages)
	}
}

// TestPrayerRegenerationLifecycle: steps, the varbit,
// the warning, expiry, and death.
func TestPrayerRegenerationLifecycle(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillPrayer, 50)
	slot := give(t, p, itemID("PRAYER_REGENERATION_POTION_4_"))
	h.drink(p, slot)
	if got := sess.varbits[h.s.tables.prayerRegenVarbit]; got != prayerRegenSteps {
		t.Errorf("varbit = %d, want %d", got, prayerRegenSteps)
	}
	h.now += prayerRegenIntervalMs
	h.process(p)
	if got := current(p, game.SkillPrayer); got != 51 {
		t.Errorf("Prayer = %d, want 51 after one step", got)
	}
	if got := sess.varbits[h.s.tables.prayerRegenVarbit]; got != prayerRegenSteps-1 {
		t.Errorf("varbit = %d, want %d", got, prayerRegenSteps-1)
	}
	// Jump to the warning step.
	state := attrMap(p, attrPrayerRegenState)
	state["left"] = int64(prayerRegenWarningSteps + 1)
	p.SetAttribute(attrPrayerRegenState, state)
	h.now += prayerRegenIntervalMs
	h.process(p)
	if !sess.hasMessage(prayerRegenWarning) {
		t.Errorf("messages = %v, want the regen warning", sess.messages)
	}
	state = attrMap(p, attrPrayerRegenState)
	state["left"] = int64(1)
	p.SetAttribute(attrPrayerRegenState, state)
	h.now += prayerRegenIntervalMs
	h.process(p)
	if !sess.hasMessage(prayerRegenWornOff) {
		t.Errorf("messages = %v, want the regen worn-off line", sess.messages)
	}
	if attrMap(p, attrPrayerRegenState) != nil {
		t.Error("regen state survived expiry")
	}
	if got := sess.varbits[h.s.tables.prayerRegenVarbit]; got != 0 {
		t.Errorf("varbit = %d, want 0 at expiry", got)
	}
	// Death ends it with the line.
	for i := 0; i < 3; i++ {
		h.tick(p)
	}
	slot = give(t, p, itemID("PRAYER_REGENERATION_POTION_4_"))
	h.drink(p, slot)
	h.hub.EmitCustomEvent("player:died", &game.PlayerDiedEvent{Player: p})
	if attrMap(p, attrPrayerRegenState) != nil {
		t.Error("regen state survived death")
	}
	if sess.countMessage(prayerRegenWornOff) != 2 {
		t.Errorf("worn-off lines = %d, want 2 (expiry + death)", sess.countMessage(prayerRegenWornOff))
	}
}

// TestStaminaLifecycle: drain modifier, status, the ring
// double seam, and expiry.
func TestStaminaLifecycle(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("STAMINA_POTION_4_"))
	h.drink(p, slot)
	endsAt, _ := attrInt(p.GetAttribute(attrStaminaEnd))
	if endsAt != start+staminaDurationMs {
		t.Errorf("stamina end = %d, want %d", endsAt, start+staminaDurationMs)
	}
	if got := h.s.staminaDrainModifier(p, 100); got != 30 {
		t.Errorf("drain modifier = %v, want 30", got)
	}
	var status game.RunEnergyStatus
	h.s.staminaStatus(p, &status)
	if status.StaminaTicks <= 0 {
		t.Errorf("status ticks = %d, want > 0", status.StaminaTicks)
	}
	// Ring double through the stamina-effect seam.
	h.staminaEffect = func(req *PotionsStaminaEffectRequest) {
		if req.RingDoubles {
			req.DurationMs *= 2
		}
	}
	p2, _ := h.player("bob")
	maxed(p2)
	slot = give(t, p2, itemID("STAMINA_POTION_4_"))
	h.drink(p2, slot)
	endsAt, _ = attrInt(p2.GetAttribute(attrStaminaEnd))
	if endsAt != start+2*staminaDurationMs {
		t.Errorf("doubled stamina end = %d, want %d", endsAt, start+2*staminaDurationMs)
	}
	h.staminaEffect = nil
	// Expiry clears and re-sends run energy.
	sendsBefore := len(sess.energy)
	h.now = start + staminaDurationMs
	h.process(p)
	if _, ok := attrInt(p.GetAttribute(attrStaminaEnd)); ok {
		t.Error("stamina end survived expiry")
	}
	if len(sess.energy) <= sendsBefore {
		t.Error("expiry did not re-send run energy")
	}
	if got := h.s.staminaDrainModifier(p, 100); got != 100 {
		t.Errorf("drain modifier after expiry = %v, want 100", got)
	}
}

// TestBoostDecayAndPreserve: the 60s cycle, the Preserve
// stretch and grace, and the drain-timer script.
func TestBoostDecayAndPreserve(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("SUPER_ATTACK_4_"))
	h.drink(p, slot)
	h.process(p) // starts the cycle at start+60000
	h.now = start + boostDecayMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 117 {
		t.Errorf("Attack = %d, want 117 after one decay", got)
	}
	h.now = start + 2*boostDecayMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 116 {
		t.Errorf("Attack = %d, want 116 after two decays", got)
	}
	// The drain timer: period 100, remaining within it.
	h.hub.EmitCustomEvent("stats:restore-timer-sent", &game.RestoreTimerSentEvent{Player: p})
	script, ok := sess.lastScript(restoreDownTimerScript)
	if !ok {
		t.Fatal("no drain-timer script sent")
	}
	if period := script.args[0]; period != 100 {
		t.Errorf("drain period = %d, want 100", period)
	}

	// Preserve stretches the cycle to 90s once.
	p2, sess2 := h.player("bob")
	maxed(p2)
	start = h.now
	game.ActivatePrayer(p2, game.PrayerPreserve)
	h.hub.EmitCustomEvent("prayer:activated", &game.PrayerActivatedEvent{Player: p2, PrayerID: game.PrayerPreserve})
	slot = give(t, p2, itemID("SUPER_ATTACK_4_"))
	h.drink(p2, slot)
	h.process(p2)
	h.now = start + boostDecayMs
	h.process(p2)
	if got := current(p2, game.SkillAttack); got != 118 {
		t.Errorf("Attack = %d, want 118 (Preserve stretched)", got)
	}
	h.now = start + boostDecayMs + preserveExtensionMs
	h.process(p2)
	if got := current(p2, game.SkillAttack); got != 117 {
		t.Errorf("Attack = %d, want 117 at the stretched end", got)
	}
	h.hub.EmitCustomEvent("stats:restore-timer-sent", &game.RestoreTimerSentEvent{Player: p2})
	script, ok = sess2.lastScript(restoreDownTimerScript)
	if !ok || script.args[0] != 150 {
		t.Errorf("preserve drain period = %v, want 150", script.args)
	}

	// Grace: Preserve off 10s before the cycle ends
	// still stretches it.
	p3, _ := h.player("carol")
	maxed(p3)
	start = h.now
	game.ActivatePrayer(p3, game.PrayerPreserve)
	h.hub.EmitCustomEvent("prayer:activated", &game.PrayerActivatedEvent{Player: p3, PrayerID: game.PrayerPreserve})
	slot = give(t, p3, itemID("SUPER_ATTACK_4_"))
	h.drink(p3, slot)
	h.process(p3)
	h.now = start + 50000
	h.process(p3) // records the warm moment
	game.DeactivatePrayer(p3, game.PrayerPreserve)
	h.now = start + boostDecayMs
	h.process(p3)
	if got := current(p3, game.SkillAttack); got != 118 {
		t.Errorf("Attack = %d, want 118 (grace stretch)", got)
	}
	h.now = start + boostDecayMs + preserveExtensionMs
	h.process(p3)
	if got := current(p3, game.SkillAttack); got != 117 {
		t.Errorf("Attack = %d, want 117 after the grace stretch", got)
	}
}

// TestPauseResumeShift: logout pauses, login shifts the
// divine end by the offline time.
func TestPauseResumeShift(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("DIVINE_SUPER_ATTACK_POTION_4_"))
	h.drink(p, slot)
	h.hub.EmitPlayerLogout(&plugins.PlayerLogoutEvent{Player: p, Username: "alice"})
	h.now = start + 60000
	h.hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: "alice"})
	// At the unshifted end the effect still runs.
	h.now = start + divineDurationMs
	h.process(p)
	if attrMap(p, attrDivineState) == nil {
		t.Error("divine expired at the unshifted end (offline shift missing)")
	}
	if got := current(p, game.SkillAttack); got != 118 {
		t.Errorf("Attack = %d, want 118 (end shifted by offline time)", got)
	}
	h.now = start + divineDurationMs + 60000
	h.process(p)
	if got := current(p, game.SkillAttack); got != 99 {
		t.Errorf("Attack = %d, want 99 at the shifted end", got)
	}
}

// TestMenaphiteLifecycle: clears divine, restores on
// drink and every 15s, expires.
func TestMenaphiteLifecycle(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)
	start := h.now
	slot := give(t, p, itemID("DIVINE_SUPER_ATTACK_POTION_4_"))
	h.drink(p, slot)
	for i := 0; i < 3; i++ {
		h.tick(p)
	}
	setCurrent(p, game.SkillAttack, 50)
	slot = give(t, p, itemID("MENAPHITE_REMEDY_4_"))
	h.drink(p, slot)
	if attrMap(p, attrDivineState) != nil {
		t.Error("menaphite did not clear the divine state")
	}
	if got := current(p, game.SkillAttack); got != 71 {
		t.Errorf("Attack = %d, want 71 (50+floor(99*0.16)+6)", got)
	}
	setCurrent(p, game.SkillAttack, 50)
	h.now += menaphiteRestoreMs
	h.process(p)
	if got := current(p, game.SkillAttack); got != 71 {
		t.Errorf("Attack = %d, want 71 after the 15s restore", got)
	}
	h.now = start + menaphiteDurationMs + 10000
	h.process(p)
	if attrMap(p, attrMenaphiteState) != nil {
		t.Error("menaphite state survived expiry")
	}
}

// TestPrayerEnhanceLifecycle: +1 per 6 ticks, silent
// area exit, the expiry line.
func TestPrayerEnhanceLifecycle(t *testing.T) {
	h := newHarness(t)
	h.areaInside[raidArea] = true
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillPrayer, 50)
	slot := give(t, p, 20972) // Prayer enhance (+) (4)
	h.drink(p, slot)
	h.now += prayerEnhanceIntervalMs
	h.process(p)
	if got := current(p, game.SkillPrayer); got != 51 {
		t.Errorf("Prayer = %d, want 51 after one step", got)
	}
	// Leaving the raid ends it silently.
	h.areaInside[raidArea] = false
	h.process(p)
	if attrMap(p, attrPrayerEnhance) != nil {
		t.Error("prayer enhance survived leaving the raid")
	}
	if sess.hasMessage(prayerEnhanceWornOff) {
		t.Error("area exit sent the worn-off line")
	}
	// Expiry sends the line.
	h.areaInside[raidArea] = true
	for i := 0; i < 3; i++ {
		h.tick(p)
	}
	slot = give(t, p, 20972)
	h.drink(p, slot)
	state := attrMap(p, attrPrayerEnhance)
	state["endsAt"] = h.now
	p.SetAttribute(attrPrayerEnhance, state)
	h.process(p)
	if !sess.hasMessage(prayerEnhanceWornOff) {
		t.Errorf("messages = %v, want the enhance worn-off line", sess.messages)
	}
}
