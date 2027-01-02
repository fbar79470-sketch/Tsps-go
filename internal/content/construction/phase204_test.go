package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 204 gap fix: construction:in-menagerie (the
// Fremennik diary pet-rock task).

func TestInMenagerie204(t *testing.T) {
	owner := newC2Player("keeper204")
	house := newC2House(t, owner, "MENAGERIE_INDOORS", nil)
	s := &shared{instances: map[*House]*PlayerHouseInstance{
		house: {house: house},
	}}
	// Cell (0,0,0) with a zero instance base: tiles 16..23.
	owner.SetLocation(game.Location{X: 18, Y: 18, Z: 0})
	if !s.inMenagerie(owner) {
		t.Fatal("owner in menagerie room not reported")
	}
	house.BuildingMode = true
	if s.inMenagerie(owner) {
		t.Fatal("building mode reported as in-menagerie")
	}
	house.BuildingMode = false
	owner.SetLocation(game.Location{X: 40, Y: 18, Z: 0})
	if s.inMenagerie(owner) {
		t.Fatal("outside the menagerie cell reported in-menagerie")
	}
	guest := newC2Player("guest204")
	guest.SetLocation(game.Location{X: 18, Y: 18, Z: 0})
	setActiveHouse(guest, house)
	defer setActiveHouse(guest, nil)
	if s.inMenagerie(guest) {
		t.Fatal("guest reported in own menagerie")
	}
	if s.inMenagerie(nil) {
		t.Fatal("nil player reported in-menagerie")
	}
}
