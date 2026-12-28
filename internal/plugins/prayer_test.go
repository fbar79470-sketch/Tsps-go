package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// onPrayerDisabled tests: the registration method, the
// first-answer emit with its message mapping, and the
// bare registration in prayer.go, grounded in
// PluginManager.emitPrayerDisabled (PluginManager.ts:
// 1689-1695), the onPrayerDisabled registration
// (PluginManager.ts:3841-3843), and
// PluginPrayerDisabledEvent (PluginTypes.ts:370-377).
// Fixtures only: newTestHub and testPlayer come from
// api_test.go / hooks_test.go.

func TestOnPrayerDisabledFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("pray-er")

	// No hooks: not disabled, no message (TS returns null
	// without building an event).
	if disabled, message, box := h.EmitPrayerDisabled(player, game.PrayerRigour); disabled || message != "" || box {
		t.Fatalf("no hooks = (%v, %q, %v), want (false, \"\", false)", disabled, message, box)
	}

	// A disable short-circuits: the hook after it never runs,
	// and its message + messageBox pass through.
	secondRan := false
	newApi(h, "Lock").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		ev.Disabled = BoolPtr(true)
		ev.Message = "You have not unlocked that prayer."
		ev.MessageBox = true
	})
	newApi(h, "After").OnPrayerDisabled(func(ev *PrayerDisabledEvent) { secondRan = true })
	disabled, message, box := h.EmitPrayerDisabled(player, game.PrayerRigour)
	if !disabled || message != "You have not unlocked that prayer." || !box {
		t.Fatalf("disable = (%v, %q, %v), want (true, lock message, true)", disabled, message, box)
	}
	if secondRan {
		t.Fatal("hook after a disable must not run")
	}

	// An explicit allow is also a first answer: a later
	// disable never runs.
	h2, _ := newTestHub()
	vetoRan := false
	newApi(h2, "Allow").OnPrayerDisabled(func(ev *PrayerDisabledEvent) { ev.Disabled = BoolPtr(false) })
	newApi(h2, "Veto").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		vetoRan = true
		ev.Disabled = BoolPtr(true)
	})
	if disabled, _, _ := h2.EmitPrayerDisabled(player, game.PrayerRigour); disabled {
		t.Fatal("allow then veto disabled the prayer, want the first answer (allow) to win")
	}
	if vetoRan {
		t.Fatal("hook after an allow must not run")
	}

	// Silence from the first hook passes to the second.
	h3, _ := newTestHub()
	newApi(h3, "Silent").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {})
	newApi(h3, "Decide").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		ev.Disabled = BoolPtr(true)
		ev.Message = "Complete King's Ransom to unlock Chivalry."
	})
	disabled, message, box = h3.EmitPrayerDisabled(player, game.PrayerChivalry)
	if !disabled || message != "Complete King's Ransom to unlock Chivalry." || box {
		t.Fatalf("silent then decide = (%v, %q, %v), want (true, KR message, false)", disabled, message, box)
	}

	// Silence from every hook is not-disabled.
	h4, _ := newTestHub()
	newApi(h4, "Silent").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {})
	if disabled, message, box := h4.EmitPrayerDisabled(player, game.PrayerPiety); disabled || message != "" || box {
		t.Fatalf("all silent = (%v, %q, %v), want (false, \"\", false)", disabled, message, box)
	}

	// A nil hub yields not-disabled without panicking.
	var nilHub *Hub
	if disabled, _, _ := nilHub.EmitPrayerDisabled(player, game.PrayerRigour); disabled {
		t.Fatal("nil hub disabled the prayer, want not-disabled")
	}
}

func TestOnPrayerDisabledDefaultMessage(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("pray-er")
	// A disable with no message takes the emit's default
	// (PluginManager.ts:1693).
	newApi(h, "Bare").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		ev.Disabled = BoolPtr(true)
	})
	disabled, message, box := h.EmitPrayerDisabled(player, game.PrayerPreserve)
	if !disabled || message != "You cannot use that prayer here." || box {
		t.Fatalf("bare disable = (%v, %q, %v), want (true, default message, false)", disabled, message, box)
	}
}

func TestOnPrayerDisabledEventFields(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("pray-er")
	var seenPlayer *game.Player
	var seenPrayer int
	newApi(h, "Watch").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		seenPlayer = ev.Player
		seenPrayer = ev.Prayer
	})
	h.EmitPrayerDisabled(player, game.PrayerAugury)
	if seenPlayer != player || seenPrayer != game.PrayerAugury {
		t.Fatalf("handler saw player %v prayer %d, want the emit's player and %d", seenPlayer, seenPrayer, game.PrayerAugury)
	}
}

func TestOnPrayerDisabledPanickingHookContinues(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("pray-er")
	// executeHook recovers the panic; the gate continues
	// with the next hook (gates.go).
	newApi(h, "Boom").OnPrayerDisabled(func(ev *PrayerDisabledEvent) { panic("boom") })
	newApi(h, "Decide").OnPrayerDisabled(func(ev *PrayerDisabledEvent) {
		ev.Disabled = BoolPtr(true)
		ev.Message = "Locked."
	})
	disabled, message, _ := h.EmitPrayerDisabled(player, game.PrayerRigour)
	if !disabled || message != "Locked." {
		t.Fatalf("after panic = (%v, %q), want (true, \"Locked.\")", disabled, message)
	}
}

func TestOnPrayerDisabledNilHandlerIgnored(t *testing.T) {
	h, _ := newTestHub()
	newApi(h, "Nil").OnPrayerDisabled(nil)
	player := testPlayer("pray-er")
	if disabled, _, _ := h.EmitPrayerDisabled(player, game.PrayerRigour); disabled {
		t.Fatal("nil-handler emit disabled the prayer, want not-disabled")
	}
}
