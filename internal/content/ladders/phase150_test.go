package ladders

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Staircases are walked (no climb animation); ladders keep
// it. The brewery Wooden Stairs send their climb message on
// landing.
func TestStaircaseNoAnimationAndClimbMessage(t *testing.T) {
	engine := &ladderEngine{}
	p := newTestPlayer("alice", 2150, 5109, 0)
	stairs := engine.requestFromEvent(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 10136,
		Definition: fakeObjectDef{id: 10136, name: "Wooden Stairs"},
	}, +1, false)
	if stairs.Animate {
		t.Fatal("staircase animated")
	}
	ladder := engine.requestFromEvent(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 16675,
		Definition: fakeObjectDef{id: 16675, name: "Ladder"},
	}, +1, false)
	if !ladder.Animate {
		t.Fatal("ladder not animated")
	}
	if climbMessage(10136) != "You climb up the stairs." ||
		climbMessage(10137) != "You climb down the stairs." ||
		climbMessage(16675) != "" {
		t.Fatal("climb messages wrong")
	}
	if stairs.OnArrival == nil {
		t.Fatal("brewery stairs carry no arrival message")
	}
	_ = game.Location{}
}
