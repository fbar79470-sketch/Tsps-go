package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 212: the Arceuus Library hand-in producer sends
// the customer name, not the NPC id.
func TestKourendBookHandedInCustomer212(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 1630, Y: 3830, Z: 0})
	s.kourendBookHandedIn(map[string]any{
		"player": p, "customer": "Professor Gracklebone", "book": 1})
	if !s.hasTask(p, "kourend", "hand-in-a-book-at-the-arceuus-library") {
		t.Fatal("customer-name hand-in not credited")
	}
	p2 := lumbridgePlayer(game.Location{X: 1630, Y: 3830, Z: 0})
	s.kourendBookHandedIn(map[string]any{
		"player": p2, "customer": "Not A Customer", "book": 1})
	if s.hasTask(p2, "kourend", "hand-in-a-book-at-the-arceuus-library") {
		t.Fatal("unknown customer credited")
	}
}
