package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 215: port-task completion emits
// sailing:port-task-completed {player, task:{id,...}},
// the hook Prying Times counts its delivery task on.

func TestPortTaskCompleted215(t *testing.T) {
	var name string
	var payload map[string]any
	s := &shared{emit: func(n string, pl any) {
		name = n
		payload, _ = pl.(map[string]any)
	}}
	p := game.NewPlayer("phase215sailing",
		game.Location{X: 3222, Y: 3218})
	s.portTaskCompleted215(p, &PortTaskRow{
		ID: 600, Name: "Delivery", Type: "courier",
	})
	if name != "sailing:port-task-completed" {
		t.Fatalf("emit name = %q", name)
	}
	if payload["player"] != p {
		t.Fatalf("payload player = %v", payload["player"])
	}
	task, _ := payload["task"].(map[string]any)
	if task["id"] != 600 || task["name"] != "Delivery" ||
		task["type"] != "courier" {
		t.Fatalf("payload task = %v", task)
	}
	// Nil task/player/shared emit nothing.
	name = ""
	s.portTaskCompleted215(p, nil)
	s.portTaskCompleted215(nil, &PortTaskRow{ID: 600})
	(&shared{}).portTaskCompleted215(p, &PortTaskRow{ID: 600})
	if name != "" {
		t.Fatalf("nil emit fired %q", name)
	}
}
