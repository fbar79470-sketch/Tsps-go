package gnomegliders

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 248: Gnome Gliders scoreboard.

func TestGliderScoreboard248(t *testing.T) {
	g := &gliders{states: map[*game.Player]*state{}}
	questDone := false
	var captured *plugins.Api
	answerer := plugins.Plugin{
		Name: "QuestAnswerer248",
		Register: func(api *plugins.Api) {
			captured = api
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if req, ok := payload.(*game.QuestStateRequest); ok {
					req.Answered = true
					req.Complete = questDone && req.Key == grandTreeQuest
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{answerer},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	g.api = captured

	p := game.NewPlayer("glider248", destinations[0].landing)
	p.SetRegistered(true)
	p.Session = newFakeSender()
	board := g.gliderScoreboard248(p)
	if board["flights"] != 0 || board["destinationsTotal"] != 7 ||
		board["destinationsUnlocked"] != 5 ||
		board["destinationsLocked"] != 2 ||
		board["grandTreeComplete"] != false ||
		board["currentStop"] != "Ta Quir Priw" ||
		board["atStop"] != true {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused departure (locked Ape Atoll) counts nothing.
	questDone = true
	g.fly(p, 0, 6, false)
	if board = g.gliderScoreboard248(p); board["flights"] != 0 ||
		board["grandTreeComplete"] != true {
		t.Fatalf("refused counted: %v", board)
	}
	// Quick departure counts the flight and route.
	g.fly(p, 0, 1, true)
	board = g.gliderScoreboard248(p)
	if board["flights"] != 1 || board["quickFlights"] != 1 ||
		board["lastFrom"] != "Ta Quir Priw" ||
		board["lastTo"] != "Gandius" ||
		board["flying"] != true {
		t.Fatalf("scoreboard = %v", board)
	}
	line := g.gliderScoreboardLine248(p)
	if !strings.Contains(line, "1 flight(s) lifetime (1 quick)") ||
		!strings.Contains(line, "5 of 7 stop(s) unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := g.gliderScoreboard248(nil); board["flights"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
