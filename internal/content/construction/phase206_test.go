package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 206: construction:random-house (rotten potato
// Setup POH) grants a house at a random location/style
// when the player has none, and leaves an existing house
// alone. Handled either way.
type randomHouseRequest206 struct {
	Player  *game.Player
	Handled bool
}

func TestRandomHouse206(t *testing.T) {
	s := newShared()
	p := game.NewPlayer("random206", game.Location{X: 3089, Y: 3524, Z: 0})
	if houseStateFor(p)["owned"] != false {
		t.Fatal("fixture player already owns a house")
	}
	req := &randomHouseRequest206{Player: p}
	s.randomHouse(req)
	if !req.Handled {
		t.Fatal("random-house not handled")
	}
	save := houseStateFor(p)
	if save["owned"] != true {
		t.Fatalf("owned = %v, want true", save["owned"])
	}
	location, _ := save["location"].(int)
	valid := false
	for _, row := range houseLocationsRows {
		if row.ID == location {
			valid = true
		}
	}
	if !valid {
		t.Fatalf("location = %v, not a house location", save["location"])
	}

	// Existing house is left alone.
	req = &randomHouseRequest206{Player: p}
	s.randomHouse(req)
	if !req.Handled || houseStateFor(p)["location"] != location {
		t.Fatal("existing house moved")
	}
}
