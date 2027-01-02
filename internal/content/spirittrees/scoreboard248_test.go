package spirittrees

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 248: Spirit Trees scoreboard.

func TestSpiritScoreboard248(t *testing.T) {
	s := &spiritTrees{
		menus: map[*game.Player]*menuState{},
		trips: map[*game.Player]int{},
	}
	complete := map[string]bool{}
	var captured *plugins.Api
	answerer := plugins.Plugin{
		Name: "QuestAnswerer248",
		Register: func(api *plugins.Api) {
			captured = api
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if req, ok := payload.(*game.QuestStateRequest); ok {
					if req.Key == tgvQuest || req.Key == grandTreeQuest {
						req.Answered = true
						req.Complete = complete[req.Key]
					}
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{answerer},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	s.api = captured

	p := game.NewPlayer("spirit248", trees[0].at)
	p.SetRegistered(true)
	p.Session = &fakeSender{}
	board := s.spiritScoreboard248(p)
	if board["trips"] != 0 || board["treesTotal"] != 14 ||
		board["treesAvailable"] != 8 ||
		board["grownTotal"] != 5 || board["grownAvailable"] != 0 ||
		board["houseTreeBuilt"] != false ||
		board["networkUnlocked"] != false ||
		board["currentTree"] != "Tree Gnome Village" ||
		board["atTree"] != true ||
		board["lastDestinationIndex"] != -1 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused departures (already here, ungrown patch)
	// count nothing.
	complete[tgvQuest] = true
	complete[grandTreeQuest] = true
	s.openMenu(p, 0, trees[0].at, false)
	s.travel(p, 0)
	s.travel(p, 6)
	if board = s.spiritScoreboard248(p); board["trips"] != 0 ||
		board["networkUnlocked"] != true ||
		board["strongholdLeaveUnlocked"] != true ||
		board["menuOpen"] != true {
		t.Fatalf("refused counted: %v", board)
	}
	// Departure counts the trip and origin.
	s.travel(p, 3)
	board = s.spiritScoreboard248(p)
	if board["trips"] != 1 ||
		board["lastFrom"] != "Tree Gnome Village" ||
		board["lastDestination"] != "Grand Exchange" ||
		board["lastDestinationIndex"] != 3 ||
		board["menuOpen"] != false {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.spiritScoreboardLine248(p)
	if !strings.Contains(line, "1 trip(s) lifetime") ||
		!strings.Contains(line, "8 of 14 tree(s) available") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.spiritScoreboard248(nil); board["trips"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
