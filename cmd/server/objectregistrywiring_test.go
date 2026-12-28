package main

import (
	"testing"

	"osrs-go-server/internal/game"
)

// readingWiringPort is a SessionPort that also reads vars, the
// shape the real *session.Session has: GetVarbit/GetVarp over
// its varp store.
type readingWiringPort struct {
	fakeWiringPort
	varbits map[int]int
	varps   map[int]int
}

func (r *readingWiringPort) GetVarbit(id int) int { return r.varbits[id] }
func (r *readingWiringPort) GetVarp(id int) int   { return r.varps[id] }

func TestSessionVarsReader(t *testing.T) {
	// No player / no session: nil reader.
	if got := sessionVarsReader(nil); got != nil {
		t.Fatal("nil player must read nil")
	}
	plain := game.NewPlayer("alice", game.Location{X: 3200, Y: 3200})
	if got := sessionVarsReader(plain); got != nil {
		t.Fatal("player with no session must read nil")
	}
	// A port that only implements SessionPort: nil reader.
	plain.Session = &fakeWiringPort{open: true}
	if got := sessionVarsReader(plain); got != nil {
		t.Fatal("SessionPort-only port must read nil")
	}
	// A reading port: the reader reflects its vars.
	reading := &readingWiringPort{
		fakeWiringPort: fakeWiringPort{open: true},
		varbits:        map[int]int{235: 1},
		varps:          map[int]int{7: 42},
	}
	plain.Session = reading
	got := sessionVarsReader(plain)
	if got == nil {
		t.Fatal("reading port must yield a reader")
	}
	if got.GetVarbit(235) != 1 || got.GetVarp(7) != 42 || got.GetVarbit(999) != 0 {
		t.Fatalf("reader = varbit 235 %d, varp 7 %d, varbit 999 %d", got.GetVarbit(235), got.GetVarp(7), got.GetVarbit(999))
	}
}
