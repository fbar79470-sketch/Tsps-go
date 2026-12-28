package fishing

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
)

// doorToggle wraps the doors payload so the test can read
// Handled back after the emit-shaped call.
type doorToggle struct {
	*doors.DoorToggleEvent
}

func (d *doorToggle) event() *doors.DoorToggleEvent { return d.DoorToggleEvent }

// Guild tests: the guild bounds and the invisible +7
// (Guild.Fishing.js). Fixtures only.

func TestIsInGuild(t *testing.T) {
	f, _ := newTestFishing(t)
	cases := []struct {
		name    string
		x, y, z int
		want    bool
	}{
		{"middle of the guild", 2600, 3400, 0, true},
		{"south-west corner", 2560, 3394, 0, true},
		{"north-east corner", 2623, 3436, 0, true},
		{"door tile", 2611, 3394, 0, true},
		{"one west of the guild", 2559, 3400, 0, false},
		{"one east of the guild", 2624, 3400, 0, false},
		{"one south of the guild", 2600, 3393, 0, false},
		{"Kylie platform, y 3437", 2610, 3437, 0, false},
		{"first floor", 2600, 3400, 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := game.NewPlayer("alice", game.Location{X: c.x, Y: c.y, Z: c.z})
			if got := f.isInGuild(p); got != c.want {
				t.Fatalf("isInGuild(%d,%d,%d) = %v, want %v", c.x, c.y, c.z, got, c.want)
			}
		})
	}
	if f.isInGuild(nil) {
		t.Error("nil player must not be in the guild")
	}
}

func TestGuildInvisibleBoost(t *testing.T) {
	f, _ := newTestFishing(t)
	inside := newTestPlayer("alice", 2600, 3400)
	if got := f.guildInvisibleBoost(inside); got != 7 {
		t.Fatalf("inside boost = %d, want 7", got)
	}
	outside := newTestPlayer("bob", 3000, 3000)
	if got := f.guildInvisibleBoost(outside); got != 0 {
		t.Fatalf("outside boost = %d, want 0", got)
	}
	platform := newTestPlayer("carol", 2610, 3437)
	if got := f.guildInvisibleBoost(platform); got != 0 {
		t.Fatalf("platform boost = %d, want 0 (no boost above y 3436)", got)
	}
	if got := f.guildInvisibleBoost(nil); got != 0 {
		t.Fatalf("nil player boost = %d, want 0", got)
	}
}

func TestGuildDoorGate(t *testing.T) {
	f, _ := newTestFishing(t)
	door := game.NewGameObject(guildDoorID, guildDoorTile, 0, 3, nil)
	mk := func(p *game.Player, id int, loc game.Location) *doorToggle {
		return &doorToggle{&doors.DoorToggleEvent{Player: p, Object: door, ObjectID: id, Location: loc}}
	}
	// Below 68 entering: handled + message, stays outside.
	low := newTestPlayer("low", 2611, 3393)
	low.Skills().SetLevel(game.SkillFishing, 67)
	low.Skills().SetCurrentLevel(game.SkillFishing, 67, false)
	session := &testSession{}
	low.Session = session
	req := mk(low, guildDoorID, guildDoorTile)
	f.useGuildDoor(req.event())
	if !req.Handled || len(session.gameMessages) != 1 {
		t.Fatalf("low handled=%v messages=%v", req.Handled, session.gameMessages)
	}
	if low.Location().Y != 3393 {
		t.Fatalf("low moved to %v", low.Location())
	}
	// Boosted to 68: handled, no refusal (cross runs on the
	// agility runner's ticks).
	boosted := newTestPlayer("boosted", 2611, 3393)
	boosted.Skills().SetLevel(game.SkillFishing, 65)
	boosted.Skills().SetCurrentLevel(game.SkillFishing, 68, false)
	req2 := mk(boosted, guildDoorID, guildDoorTile)
	f.useGuildDoor(req2.event())
	if !req2.Handled {
		t.Fatal("boosted not handled")
	}
	// Leaving at level 1: handled, no refusal.
	leaver := newTestPlayer("leaver", 2611, 3394)
	req3 := mk(leaver, guildDoorID, guildDoorTile)
	f.useGuildDoor(req3.event())
	if !req3.Handled {
		t.Fatal("leaver not handled")
	}
	// Other doors / other tiles fall through.
	other := mk(low, 1234, guildDoorTile)
	f.useGuildDoor(other.event())
	if other.Handled {
		t.Fatal("foreign door handled")
	}
	elsewhere := mk(low, guildDoorID, game.Location{X: 2600, Y: 3394})
	f.useGuildDoor(elsewhere.event())
	if elsewhere.Handled {
		t.Fatal("same id elsewhere handled")
	}
	// Non-adjacent cross lands straight on the target.
	far := newTestPlayer("far", 2611, 3390)
	f.crossGuildDoor(far, door, guildDoorTile)
	if far.Location() != guildDoorTile {
		t.Fatalf("far at %v", far.Location())
	}
}
