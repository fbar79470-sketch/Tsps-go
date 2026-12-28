package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// onCanTeleport tests: the registration method, the
// first-answer emit, and the registration-wrapper guard in
// teleport.go, grounded in PluginManager.emitCanTeleport
// (PluginManager.ts:1379-1392), the onCanTeleport
// registration (PluginManager.ts:3581-3593), and
// PluginCanTeleportEvent (PluginTypes.ts:323-331). Fixtures
// only: newTestHub and testPlayer come from api_test.go /
// hooks_test.go.

func TestOnCanTeleportFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("teleporter")
	dest := game.Location{X: 3200, Y: 3200, Z: 0}

	// No hooks: nil (TS returns null without building an event).
	if got := h.EmitCanTeleport(player, 0, dest, ""); got != nil {
		t.Fatalf("no hooks = %v, want nil", got)
	}

	// A deny short-circuits: the hook after it never runs.
	secondRan := false
	newApi(h, "Deny").OnCanTeleport(func(ev *CanTeleportEvent) { ev.Allow = BoolPtr(false) })
	newApi(h, "After").OnCanTeleport(func(ev *CanTeleportEvent) { secondRan = true })
	if got := h.EmitCanTeleport(player, 0, dest, ""); got == nil || *got {
		t.Fatalf("deny = %v, want false", got)
	}
	if secondRan {
		t.Fatal("hook after a deny must not run")
	}

	// An allow is also a first answer: a later deny never runs.
	h2, _ := newTestHub()
	newApi(h2, "Allow").OnCanTeleport(func(ev *CanTeleportEvent) { ev.Allow = BoolPtr(true) })
	newApi(h2, "Veto").OnCanTeleport(func(ev *CanTeleportEvent) { ev.Allow = BoolPtr(false) })
	if got := h2.EmitCanTeleport(player, 0, dest, ""); got == nil || !*got {
		t.Fatalf("allow then veto = %v, want true (first answer wins)", got)
	}

	// Silence from every hook is undecided.
	h3, _ := newTestHub()
	newApi(h3, "Silent").OnCanTeleport(func(ev *CanTeleportEvent) {})
	if got := h3.EmitCanTeleport(player, 0, dest, ""); got != nil {
		t.Fatalf("all silent = %v, want nil", got)
	}

	// A nil hub yields nil without panicking.
	var nilHub *Hub
	if got := nilHub.EmitCanTeleport(player, 0, dest, ""); got != nil {
		t.Fatalf("nil hub = %v, want nil", got)
	}
}

func TestOnCanTeleportAllowShortCircuits(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("teleporter")
	dest := game.Location{X: 3200, Y: 3200, Z: 0}

	// An allow is a first answer too: the hook after it never
	// runs (unlike the allow-veto gate, where an allow sticks
	// but later hooks still run).
	secondRan := false
	newApi(h, "Allow").OnCanTeleport(func(ev *CanTeleportEvent) { ev.Allow = BoolPtr(true) })
	newApi(h, "After").OnCanTeleport(func(ev *CanTeleportEvent) { secondRan = true })
	if got := h.EmitCanTeleport(player, 0, dest, ""); got == nil || !*got {
		t.Fatalf("emit = %v, want true", got)
	}
	if secondRan {
		t.Fatal("hook after an allow must not run")
	}
}

func TestOnCanTeleportWrapperGuardAndFields(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("teleporter")
	dest := game.Location{X: 3222, Y: 3222, Z: 0}

	// The registration wrapper skips player-less events.
	calls := 0
	var seenDest game.Location
	var seenSpell string
	var seenLimit int
	newApi(h, "Watch").OnCanTeleport(func(ev *CanTeleportEvent) {
		calls++
		seenDest = ev.Destination
		seenSpell = ev.SpellName
		seenLimit = ev.WildernessLevelLimit
	})
	if got := h.EmitCanTeleport(nil, 0, dest, ""); got != nil {
		t.Fatalf("player-less emit = %v, want nil", got)
	}
	if calls != 0 {
		t.Fatalf("calls after player-less emit = %d, want 0", calls)
	}
	if got := h.EmitCanTeleport(player, 20, dest, "Lumbridge Teleport"); got != nil {
		t.Fatalf("silent emit = %v, want nil", got)
	}
	if calls != 1 || seenDest != dest || seenSpell != "Lumbridge Teleport" || seenLimit != 20 {
		t.Fatalf("calls = %d dest = %v spell = %q limit = %d, want 1 call with the emit's fields", calls, seenDest, seenSpell, seenLimit)
	}
}

func TestOnCanTeleportNilHandlerIgnored(t *testing.T) {
	h, _ := newTestHub()
	newApi(h, "Nil").OnCanTeleport(nil)
	player := testPlayer("teleporter")
	if got := h.EmitCanTeleport(player, 0, game.Location{}, ""); got != nil {
		t.Fatalf("nil-handler emit = %v, want nil", got)
	}
}
