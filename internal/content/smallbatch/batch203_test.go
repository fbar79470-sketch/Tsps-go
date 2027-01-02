package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 203 gap fixes: HUD-only instance registration,
// solo-boss instance wiring shape, blighted PvP-world term.

func TestHudOnlyInstance203(t *testing.T) {
	p, _ := testPlayer()
	// A real private area already holds the player (a
	// house, a boat deck): entering a boss core must not
	// steal them, but exit must still clear the flag.
	loc := p.Location()
	house := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(loc.X-8, loc.X+8, loc.Y-8, loc.Y+8, loc.Z),
	})
	house.Enter(p)
	defer house.Leave(p, false)

	p.SetAttribute("whisperer:inside", true)
	enterInstance202(nil, p, "whisperer", "The Whisperer", 1, 1)
	if p.PrivateArea() != house {
		t.Fatal("boss entry stole the player from their private area")
	}
	if !instanceLive202(p, "whisperer") {
		t.Fatal("HUD-only entry not registered")
	}
	exitInstance202(p, "whisperer")
	if instanceLive202(p, "whisperer") {
		t.Fatal("HUD-only entry live after exit")
	}
	if attrBool194(p, "whisperer:inside") {
		t.Fatal("inside flag still set after HUD-only exit")
	}
	if p.PrivateArea() != house {
		t.Fatal("exit removed the player from their private area")
	}
}

func TestSoloBossInstance203(t *testing.T) {
	for _, attr := range []string{
		"tzhaar-ket-rak", "whisperer", "phantom-muspah",
		"yama", "nightmare", "nex",
	} {
		p, _ := testPlayer()
		p.SetAttribute(attr+":inside", true)
		enterInstance202(nil, p, attr, attr, 1, 1)
		if !instanceLive202(p, attr) || p.PrivateArea() == nil {
			t.Fatalf("%s: no instance on entry", attr)
		}
		exitInstance202(p, attr)
		if instanceLive202(p, attr) || p.PrivateArea() != nil {
			t.Fatalf("%s: instance live after exit", attr)
		}
		if attrBool194(p, attr+":inside") {
			t.Fatalf("%s: inside flag set after exit", attr)
		}
	}
}

func TestBlightedPvpWorld203(t *testing.T) {
	defer game.SetGlobalWorldTags(nil)
	p, _ := testPlayer() // Lumbridge: no Wilderness, no area
	game.SetGlobalWorldTags(nil)
	if allowsBlighted189(p) {
		t.Fatal("blighted allowed in Lumbridge on a normal world")
	}
	game.SetGlobalWorldTags([]string{"pvp"})
	if !allowsBlighted189(p) {
		t.Fatal("blighted refused on a PvP-tagged world")
	}
	if allowsBlighted189(nil) {
		t.Fatal("blighted allowed for nil player")
	}
}
