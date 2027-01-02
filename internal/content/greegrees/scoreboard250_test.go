package greegrees

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 250: Greegrees scoreboard.

func TestGreegreeScoreboard250(t *testing.T) {
	g := &greegrees{bootstrapped: map[*game.Player]bool{}}
	p := game.NewPlayer("monkey", game.Location{X: 2800, Y: 2760, Z: 0})
	p.SetRegistered(true)
	p.Session = &fakeSender{}
	g.bootstrapped[p] = true
	p.Inventory().Adds(4026, 1) // gorilla greegree held
	board := g.greegreeScoreboard250(p)
	if board["transforms"] != 0 || board["formsTotal"] != 9 ||
		board["transformed"] != false ||
		board["inTransformZone"] != true ||
		board["inApeAtoll"] != true ||
		board["greegreesHeld"] != 1 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused equip off-island counts a refusal, no transform.
	offIsland := game.NewPlayer("off", game.Location{X: 3200, Y: 3200, Z: 0})
	offIsland.Session = &fakeSender{}
	event := &plugins.CanEquipEvent{Player: offIsland, Item: game.NewItem(4031, 1)}
	g.canEquip(event)
	if board = g.greegreeScoreboard250(offIsland); board["equipRefusals"] != 1 ||
		board["transforms"] != 0 {
		t.Fatalf("refusal scoreboard = %v", board)
	}
	// Wielding on Ape Atoll transforms and counts.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(4031, 1))
	g.sync(p)
	board = g.greegreeScoreboard250(p)
	if board["transforms"] != 1 || board["form"] != "karamjan-monkey" ||
		board["lastForm"] != "karamjan-monkey" ||
		board["transformed"] != true || board["npcID"] != 1469 ||
		board["wornGreegreeID"] != 4031 ||
		board["wornForm"] != "karamjan-monkey" {
		t.Fatalf("transformed scoreboard = %v", board)
	}
	// Re-syncing the same form counts nothing more.
	g.sync(p)
	if board = g.greegreeScoreboard250(p); board["transforms"] != 1 {
		t.Fatalf("re-sync counted: %v", board)
	}
	// Leaving the zone wrenches it off: wrench + revert.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	g.areaHooks().PostLeaveHook(p, false)
	board = g.greegreeScoreboard250(p)
	if board["wrenches"] != 1 || board["reverts"] != 1 ||
		board["transformed"] != false || board["form"] != "" ||
		board["greegreesHeld"] != 2 {
		t.Fatalf("wrenched scoreboard = %v", board)
	}
	// Silent bootstrap re-apply counts nothing.
	zombie := game.NewPlayer("zombie", game.Location{X: 2800, Y: 2760, Z: 0})
	zombie.Session = &fakeSender{}
	g.transform(zombie, forms[4030], true)
	board = g.greegreeScoreboard250(zombie)
	if board["transforms"] != 0 || board["walkOnly"] != true ||
		board["form"] != "large-zombie-monkey" {
		t.Fatalf("silent scoreboard = %v", board)
	}
	line := g.greegreeScoreboardLine250(p)
	if !strings.Contains(line, "1 transform(s) lifetime") ||
		!strings.Contains(line, "current form: human") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := g.greegreeScoreboard250(nil); board["transforms"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
