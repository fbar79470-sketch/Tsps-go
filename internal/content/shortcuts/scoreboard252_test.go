package shortcuts

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 252: entries, descents, portal uses/refusals and
// first-time claims count lifetime; the scoreboard
// reports floors claimed and sceptre standing.
func TestStrongholdScoreboard252(t *testing.T) {
	setup(t)
	s := &shared{}
	p, _ := playerAt(3081, 3421, 0)
	board := s.strongholdScoreboard252(p)
	if board["entries"] != 0 || board["floorsClaimed"] != 0 ||
		board["complete"] != false || board["floorsTotal"] != 4 {
		t.Fatalf("fresh board = %v", board)
	}
	// Entrance counts an entry.
	if !s.sosEnter(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sosEntranceObject,
	}) {
		t.Fatal("entrance refused")
	}
	// Portal on an unclaimed floor at low combat refuses.
	if !s.sosPortal(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sosFloors[0].portal,
	}) {
		t.Fatal("portal click unclaimed")
	}
	// Claim floor 1 (twice: second claim counts nothing),
	// then the portal lets the player through.
	sosClaim(p, 0)
	sosClaim(p, 0)
	if !s.sosPortal(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sosFloors[0].portal,
	}) {
		t.Fatal("portal after claim unclaimed")
	}
	// Descent with no api schedules nothing, counts nothing;
	// with a TaskManager it schedules and counts.
	s.sosDescend(p, 0)
	var api *plugins.Api
	stub := plugins.Plugin{Name: "Stub252", Register: func(a *plugins.Api) { api = a }}
	hub := plugins.NewHub([]plugins.Plugin{stub},
		plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	(&shared{api: api}).sosDescend(p, 0)
	p.Inventory().Adds(sceptreID, 1)
	p.Inventory().Adds(sosBoots[0].item, 1)
	board = s.strongholdScoreboard252(p)
	if board["entries"] != 1 || board["portalRefusals"] != 1 ||
		board["portalUses"] != 1 || board["claims"] != 1 ||
		board["floorsClaimed"] != 1 || board["descents"] != 1 ||
		board["sceptreHeld"] != true || board["bootsHeld"] != 1 ||
		board["sceptreMax"] != 10 || board["sceptreCharges"] != 10 {
		t.Fatalf("after board = %v", board)
	}
	if line := s.strongholdScoreboardLine252(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := s.strongholdScoreboard252(nil); nilBoard["entries"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}
