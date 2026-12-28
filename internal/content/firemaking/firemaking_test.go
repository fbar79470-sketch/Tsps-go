package firemaking

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Seam-stub tests (Worker E, phase 53): the
// SetRegisterGroundItem / SetDeregisterGroundItem installers
// and the lazy call-time resolution of RegisterGroundItem /
// DeregisterGroundItem. No content logic is tested here;
// Worker C owns the package's content tests.

func TestFiremakingGroundItemSeams(t *testing.T) {
	// Uninstalled: RegisterGroundItem is a no-op (no panic),
	// DeregisterGroundItem falls back to PendingRemoval.
	SetRegisterGroundItem(nil)
	SetDeregisterGroundItem(nil)
	if RegisterGroundItemInstalled() || DeregisterGroundItemInstalled() {
		t.Fatal("nil installers must report uninstalled")
	}
	RegisterGroundItem(game.NewItemOnGround(game.GroundItemSeenByEveryone, "", game.Location{X: 1, Y: 2}, 1511, 1, nil, false, -1, false, nil))
	item := game.NewItemOnGround(game.GroundItemSeenByEveryone, "", game.Location{X: 1, Y: 2}, 1511, 1, nil, false, -1, false, nil)
	DeregisterGroundItem(item)
	if !item.PendingRemoval {
		t.Fatal("uninstalled deregister must mark PendingRemoval")
	}
	DeregisterGroundItem(nil) // No panic on a nil item.

	// Installed: calls reach the installed funcs, resolved at
	// call time — swapping the installer after the first call
	// changes where the next call goes (no Load-time capture).
	var registered, deregistered []*game.ItemOnGround
	SetRegisterGroundItem(func(it *game.ItemOnGround) { registered = append(registered, it) })
	SetDeregisterGroundItem(func(it *game.ItemOnGround) { deregistered = append(deregistered, it) })
	if !RegisterGroundItemInstalled() || !DeregisterGroundItemInstalled() {
		t.Fatal("installed seams must report installed")
	}
	a := game.NewItemOnGround(game.GroundItemSeenByEveryone, "", game.Location{X: 1, Y: 2}, 1511, 1, nil, false, -1, false, nil)
	RegisterGroundItem(a)
	DeregisterGroundItem(a)
	if len(registered) != 1 || registered[0] != a {
		t.Fatalf("registered = %v, want [a]", registered)
	}
	if len(deregistered) != 1 || deregistered[0] != a {
		t.Fatalf("deregistered = %v, want [a]", deregistered)
	}
	// Re-installing redirects later calls (lazy resolution).
	var second []*game.ItemOnGround
	SetRegisterGroundItem(func(it *game.ItemOnGround) { second = append(second, it) })
	RegisterGroundItem(a)
	if len(registered) != 1 || len(second) != 1 || second[0] != a {
		t.Fatalf("re-install must redirect: first=%d second=%d", len(registered), len(second))
	}
	// Restore the uninstalled state for other tests.
	SetRegisterGroundItem(nil)
	SetDeregisterGroundItem(nil)
}
