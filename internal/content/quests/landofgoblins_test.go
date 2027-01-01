package quests

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 186 gap fix: ending the goblin form emits
// goblin-form:ended {player} so GoblinMail repair runs;
// entering the form does not.
func TestSetGoblinFormEmitsEnded(t *testing.T) {
	var events []string
	var payloads []any
	q := &landOfTheGoblins{rt: &runtime{emit: func(name string, payload any) {
		events = append(events, name)
		payloads = append(payloads, payload)
	}}}
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200})
	q.setGoblinForm(p, true)
	if !q.goblinForm(p) {
		t.Fatal("goblin form not set")
	}
	if len(events) != 0 {
		t.Fatalf("entering form emitted %v", events)
	}
	q.setGoblinForm(p, false)
	if q.goblinForm(p) {
		t.Fatal("goblin form not cleared")
	}
	if len(events) != 1 || events[0] != "goblin-form:ended" {
		t.Fatalf("events = %v, want [goblin-form:ended]", events)
	}
	m, ok := payloads[0].(map[string]any)
	if !ok || m["player"] != p {
		t.Fatalf("payload = %v, want {player: p}", payloads[0])
	}
}
