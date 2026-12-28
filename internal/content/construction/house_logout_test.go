package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Regression (Tyler, 2026-12-14): the disconnect hook logged
// "[plugins] disconnect hook failed (Construction): runtime
// error: invalid memory address or nil pointer dereference".
// endAdvert dereferenced s.tables.BoardAdvertisingVarbit with
// no tablesOK() guard, so in NoCache mode (s.tables == nil)
// every logout/disconnect panicked. The whole login/logout
// path must degrade to a no-op without tables, and must not
// move the player to (0, 0) trying to resolve a house exit.
func TestLogoutHouseNoCacheNoPanic(t *testing.T) {
	s := newShared() // tables nil: NoCache mode
	if s.tablesOK() {
		t.Fatal("tablesOK: true, want false without tables")
	}

	// Player not in a house, at spawn.
	p := game.NewPlayer("tester", game.Location{X: 3089, Y: 3524, Z: 0})
	s.logoutHouse(&plugins.PlayerLogoutEvent{Player: p})
	s.loginHouse(&plugins.PlayerLoginEvent{Player: p})
	if got := p.Location(); got != (game.Location{X: 3089, Y: 3524, Z: 0}) {
		t.Errorf("location = %v, want unchanged spawn", got)
	}

	// Player inside the allocation grid (logged out in a
	// house before a restart): no exit tile can resolve
	// without tables, so login/logout must leave them put
	// rather than panic or drop them at (0, 0).
	inAlloc := game.NewPlayer("alloc", game.Location{X: 8300, Y: 2000, Z: 0})
	if !s.isAllocationLocation(inAlloc.Location()) {
		t.Fatal("test location is not in the allocation grid")
	}
	s.loginHouse(&plugins.PlayerLoginEvent{Player: inAlloc})
	s.logoutHouse(&plugins.PlayerLogoutEvent{Player: inAlloc})
	if got := inAlloc.Location(); got != (game.Location{X: 8300, Y: 2000, Z: 0}) {
		t.Errorf("allocation location = %v, want unchanged", got)
	}

	// Nil-event and nil-player forms stay no-ops.
	s.logoutHouse(nil)
	s.logoutHouse(&plugins.PlayerLogoutEvent{})
	s.loginHouse(nil)
	s.endAdvert(nil)
	s.releaseHouse(nil, true)
}
