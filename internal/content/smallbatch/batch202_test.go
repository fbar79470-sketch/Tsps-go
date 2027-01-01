package smallbatch

import "testing"

func TestEncounterInstanceHud202(t *testing.T) {
	p, _ := testPlayer()
	enc := encounter199{
		plugin: "Test", label: "Test Raid", attr: "test-raid:completions",
		rooms: []string{"One", "Two"},
	}
	enc.start(nil, p)
	if !instanceLive202(p, enc.attr) {
		t.Fatal("start did not create an instance")
	}
	if p.PrivateArea() == nil {
		t.Fatal("player not in a private area inside the encounter")
	}
	if !attrBool194(p, enc.attr+":inside") {
		t.Fatal("inside flag not set")
	}
	if !enc.advance(nil, p) {
		t.Fatal("advance to room two failed")
	}
	if !instanceLive202(p, enc.attr) {
		t.Fatal("instance torn down mid-encounter")
	}
	if !enc.advance(nil, p) {
		t.Fatal("completing advance failed")
	}
	if instanceLive202(p, enc.attr) {
		t.Fatal("instance live after completion")
	}
	if p.PrivateArea() != nil {
		t.Fatal("player still in private area after completion")
	}
	if attrBool194(p, enc.attr+":inside") {
		t.Fatal("inside flag still set after completion")
	}
}

func TestEncounterWalkOut202(t *testing.T) {
	p, _ := testPlayer()
	enc := encounter199{
		plugin: "Test", label: "Test Raid", attr: "test-raid2:completions",
		rooms: []string{"One"},
	}
	enc.start(nil, p)
	area := p.PrivateArea()
	if area == nil {
		t.Fatal("no instance area")
	}
	// AreaManager walk-out: Leave runs the teardown.
	area.Leave(p, false)
	if instanceLive202(p, enc.attr) {
		t.Fatal("instance live after walk-out")
	}
	if attrBool194(p, enc.attr+":inside") {
		t.Fatal("inside flag still set after walk-out")
	}
	if !area.Destroyed() {
		t.Fatal("instance area not destroyed after walk-out")
	}
	// Explicit exit after walk-out is a no-op.
	exitInstance202(p, enc.attr)
}

func TestEscapeAnywhere202(t *testing.T) {
	p, _ := testPlayer()
	if escapeAnywhere202(p) {
		t.Fatal("crystal works anywhere outside raids")
	}
	p.SetAttribute(cox199.attr+":inside", true)
	if !escapeAnywhere202(p) {
		t.Fatal("crystal refused inside Chambers of Xeric")
	}
}

func TestLeagueCompleteTask202(t *testing.T) {
	p, _ := testPlayer()
	if completeLeagueTask202(p, "assemble-a-slayer-helm") {
		t.Fatal("task recorded off the league profile")
	}
	p.Profile = "league"
	if !completeLeagueTask202(p, "assemble-a-slayer-helm") {
		t.Fatal("task not recorded on league profile")
	}
	if completeLeagueTask202(p, "assemble-a-slayer-helm") {
		t.Fatal("task recorded twice")
	}
	if !completeLeagueTask202(p, "set-a-mummy-ablaze") {
		t.Fatal("second task not recorded")
	}
	tasks := leagueTasks202(p)
	if len(tasks) != 2 || tasks[0] != "assemble-a-slayer-helm" {
		t.Fatalf("tasks = %v", tasks)
	}
	if completeLeagueTask202(p, "") {
		t.Fatal("empty task recorded")
	}
}
