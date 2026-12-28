package interfaces

import (
	"testing"

	"osrs-go-server/internal/game"
)

// TestBeginHomeCastReplaces: a recast stops the previous
// uncommitted cast; a committed cast refuses a new one.
func TestBeginHomeCastReplaces(t *testing.T) {
	p := game.NewPlayer("caster", game.Location{X: 3222, Y: 3218})
	first := beginHomeCast(p)
	if first == nil {
		t.Fatal("first cast refused")
	}
	second := beginHomeCast(p)
	if second == nil || !first.stopped {
		t.Fatalf("recast = %+v first stopped = %v", second, first.stopped)
	}
	second.committed = true
	if third := beginHomeCast(p); third != nil {
		t.Fatalf("committed cast allowed a recast: %+v", third)
	}
	if second.stopped {
		t.Fatal("committed cast was stopped by the refused recast")
	}
	endHomeCast(p, second)
	if fourth := beginHomeCast(p); fourth == nil {
		t.Fatal("cast after landing refused")
	} else {
		endHomeCast(p, fourth)
	}
}
