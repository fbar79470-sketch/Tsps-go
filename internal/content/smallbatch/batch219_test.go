package smallbatch

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 219: Maze/Pillory completion cores, book viewer.

func TestMaze219(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{RandomEventsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase219maze",
		game.Location{X: 3222, Y: 3218})
	if got := randomEventStart199(nil, p, 3); got != "started" {
		t.Fatalf("maze start = %q", got)
	}
	tx := attrInt194(p, mazeTargetXAttr219)
	ty := attrInt194(p, mazeTargetYAttr219)
	if tx == 0 && ty == 0 {
		t.Fatal("maze target not set")
	}
	now := time.Now().Unix()
	if mazeProcess219(p, now) {
		t.Fatal("maze completed away from shrine")
	}
	p.SetLocation(game.Location{X: tx, Y: ty})
	if !mazeProcess219(p, now) {
		t.Fatal("maze did not complete at shrine")
	}
	if attrBool194(p, "random-events:active") {
		t.Fatal("maze still active after completion")
	}
	if held194(p, 995) <= 0 {
		t.Fatal("maze coin bonus not paid")
	}
	// Expiry clears unpaid.
	p2 := game.NewPlayer("phase219maze2",
		game.Location{X: 3222, Y: 3218})
	randomEventStart199(nil, p2, 3)
	deadline := int64(attrInt194(p2, mazeDeadlineAttr219))
	if !mazeProcess219(p2, deadline+1) ||
		attrBool194(p2, "random-events:active") {
		t.Fatal("maze expiry did not clear the event")
	}
	if held194(p2, 995) != 0 {
		t.Fatal("expired maze paid a bonus")
	}
}

func TestPillory219(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{RandomEventsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase219pillory",
		game.Location{X: 3222, Y: 3218})
	if got := randomEventStart199(nil, p, 4); got != "started" {
		t.Fatalf("pillory start = %q", got)
	}
	if answerPillory219(p, "hexagon") {
		t.Fatal("wrong pillory shape completed")
	}
	for i := 0; i < pilloryLocks219; i++ {
		shape, _ := p.GetAttribute(pilloryShapeAttr219).(string)
		done := answerPillory219(p, shape)
		if i < pilloryLocks219-1 && done {
			t.Fatal("pillory completed early")
		}
		if i == pilloryLocks219-1 && !done {
			t.Fatal("pillory did not complete on third lock")
		}
	}
	if attrBool194(p, "random-events:active") {
		t.Fatal("pillory still active after completion")
	}
}

func TestBookViewer219(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{ReadingBooksPlugin, GoblinBookPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase219book",
		game.Location{X: 3222, Y: 3218})
	req := map[string]any{
		"player": p, "title": "Goblin book",
		"summary": "a history.", "handled": false,
	}
	if !answerBook219(req) {
		t.Fatal("book viewer did not claim book:open")
	}
	if handled, _ := req["handled"].(bool); !handled {
		t.Fatal("handled not set by viewer")
	}
	// readBook198 succeeds through the viewer.
	api := instance.api("ReadingBooks")
	if api == nil || !readBook198(api, p, "Goblin book", "a history.") {
		t.Fatal("readBook198 failed")
	}
}
