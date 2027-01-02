package interfaces

import (
	"testing"

	"osrs-go-server/internal/game"
)

type advanceTime210Request struct {
	Player    *game.Player
	Ms        int64
	HandledBy []string
}

// Phase 210: agent:advance-time typed shape beside the map.
func TestAdvanceTime210(t *testing.T) {
	p := game.NewPlayer("phase210", game.Location{X: 3222, Y: 3218})
	req := &advanceTime210Request{Player: p, Ms: 3600000}
	got, ms, mark := advanceTime210(req)
	if got != p || ms != 3600000 || mark == nil {
		t.Fatalf("typed shape = %v %d %v", got, ms, mark != nil)
	}
	mark()
	if len(req.HandledBy) != 1 || req.HandledBy[0] != "BankPin" {
		t.Fatalf("HandledBy = %v", req.HandledBy)
	}
	handled := []string{}
	got, ms, mark = advanceTime210(map[string]any{
		"player": p, "ms": 60000, "handledBy": &handled})
	if got != p || ms != 60000 || mark == nil {
		t.Fatalf("map shape = %v %d %v", got, ms, mark != nil)
	}
	mark()
	if len(handled) != 1 || handled[0] != "BankPin" {
		t.Fatalf("map HandledBy = %v", handled)
	}
	if got, _, _ := advanceTime210(nil); got != nil {
		t.Fatal("nil payload named a player")
	}
}
