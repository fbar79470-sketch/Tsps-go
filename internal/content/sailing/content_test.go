package sailing

import (
	"os"
	"testing"

	"tsps-go/internal/game"
)

// The loader reads the real imported data files
// (data/definitions/), like the NpcDrops tests read their
// imported tables; these tests pin the mapping onto the
// engine's spec and dock types.

const defsDir = "../../../data/definitions"

func loadReal(t *testing.T) *Content {
	t.Helper()
	content, err := Load(defsDir)
	if err != nil {
		t.Fatalf("Load(%s): %v", defsDir, err)
	}
	return content
}

func TestLoadBoats(t *testing.T) {
	content := loadReal(t)
	if len(content.Boats) != 3 {
		t.Fatalf("boats = %d, want 3", len(content.Boats))
	}
	for _, want := range []string{"raft", "skiff", "sloop"} {
		if content.BoatType(want) == nil {
			t.Errorf("no boat type %q", want)
		}
	}
	if content.BoatType("galleon") != nil {
		t.Error("unknown type resolved")
	}
}

func TestLoadPortsMergesExtras(t *testing.T) {
	content := loadReal(t)
	// Every port and mooring point from the cache (61 at the
	// time of the import; the count is pinned loosely so a
	// cache update doesn't fail the port, but a merge that
	// drops ports does).
	if len(content.Ports) < 50 {
		t.Fatalf("ports = %d, want the cache's 61-ish", len(content.Ports))
	}
	pandemonium := content.Dock("the_pandemonium")
	if pandemonium == nil {
		t.Fatal("no the_pandemonium")
	}
	// From sailing-docks.json: the extras merged in.
	if pandemonium.Shipwright != "Junior Jim" {
		t.Errorf("pandemonium shipwright = %q, want %q", pandemonium.Shipwright, "Junior Jim")
	}
	if pandemonium.ShipyardReturn == nil || pandemonium.ShipyardReturn.X != 3058 {
		t.Errorf("pandemonium shipyardReturn = %+v, want x 3058", pandemonium.ShipyardReturn)
	}
	sarim := content.Dock("port_sarim")
	if sarim == nil {
		t.Fatal("no port_sarim")
	}
	if sarim.Gangplank == nil || sarim.Landing == nil || sarim.Buoy == nil {
		t.Fatalf("port_sarim tiles missing: %+v", sarim)
	}
	if _, ok := sarim.Moorings["sloop"]; !ok {
		t.Error("port_sarim has no sloop mooring")
	}
}

func TestInstallRegistersTypesAndDocks(t *testing.T) {
	content := loadReal(t)
	sailing := game.NewSailing(game.NewBoatManager(nil), game.Location{})
	content.Install(sailing)
	spec, ok := sailing.SpecFor(game.OwnedBoat{Type: "raft"})
	if !ok {
		t.Fatal("raft spec not registered")
	}
	if spec.Type != "raft" || spec.ConfigID != 1 || spec.DeckLevel != 1 {
		t.Errorf("raft spec = %+v", spec)
	}
	if len(spec.WalkableDeck) != 3 {
		t.Errorf("raft walkable deck = %d tiles, want 3", len(spec.WalkableDeck))
	}
	if len(spec.Locs) == 0 {
		t.Error("raft locs empty")
	}
	// A part-qualified loc keeps its opFlags: the 9-byte loc
	// form (the sail cloth's).
	var opFlags *int
	for _, loc := range spec.Locs {
		if loc.OpFlags != nil {
			opFlags = loc.OpFlags
		}
	}
	if opFlags == nil {
		t.Error("no opFlags survived the mapping")
	}
	dock, ok := sailing.GetDock("port_sarim")
	if !ok {
		t.Fatal("port_sarim not registered")
	}
	if dock.Landing.X != 3050 || dock.Landing.Y != 3193 {
		t.Errorf("port_sarim landing = %+v", dock.Landing)
	}
	if dock.Mooring.FineX != 391104 {
		t.Errorf("port_sarim mooring = %+v", dock.Mooring)
	}
	if dock.Moorings["skiff"].FineX != 391232 {
		t.Errorf("port_sarim skiff mooring = %+v", dock.Moorings["skiff"])
	}
}

func TestDockLookups(t *testing.T) {
	content := loadReal(t)
	sarim := content.Dock("port_sarim")
	gp := sarim.Gangplank
	at := game.Location{X: gp.X + 1, Y: gp.Y - 1, Z: gp.Z}
	if got := content.dockAtGangplank(at); got == nil || got.ID != "port_sarim" {
		t.Errorf("dockAtGangplank(+1,-1) = %v, want port_sarim", got)
	}
	if got := content.dockAtGangplank(game.Location{X: gp.X + 2, Y: gp.Y, Z: gp.Z}); got != nil {
		t.Errorf("dockAtGangplank(+2) = %v, want nil", got)
	}
	buoy := sarim.Buoy
	if got := content.dockAtBuoy(game.Location{X: buoy.X, Y: buoy.Y, Z: buoy.Z}); got == nil || got.ID != "port_sarim" {
		t.Errorf("dockAtBuoy = %v, want port_sarim", got)
	}
	if got := content.dockAtBuoy(game.Location{X: buoy.X + 1, Y: buoy.Y, Z: buoy.Z}); got != nil {
		t.Errorf("dockAtBuoy off-buoy = %v, want nil", got)
	}
}

func TestBoatNames(t *testing.T) {
	content := loadReal(t)
	if got := content.BoatName(game.BoatName{0, 1, 1}); got == "" {
		t.Error("named boat resolved empty")
	}
	if got := content.BoatName(game.BoatName{}); got != content.Names.Unnamed {
		t.Errorf("empty boat name = %q, want %q", got, content.Names.Unnamed)
	}
	// A slot index past its list is dropped, not a crash.
	if got := content.BoatName(game.BoatName{999999, 0, 0}); got != content.Names.Unnamed {
		t.Errorf("out-of-range slot = %q, want %q", got, content.Names.Unnamed)
	}
	for _, got := range content.RandomBoatName() {
		if got < 0 {
			t.Error("negative name slot")
		}
	}
}

func TestSetContentAndLoaded(t *testing.T) {
	content := loadReal(t)
	prev := current
	t.Cleanup(func() { current = prev })
	SetContent(content)
	if Loaded() != content {
		t.Error("Loaded() != the set content")
	}
	SetContent(nil)
	if Loaded() != nil {
		t.Error("Loaded() after SetContent(nil) is not nil")
	}
}

func TestLoadMissingDirFails(t *testing.T) {
	if _, err := Load(os.TempDir() + "/sailing-definitely-missing"); err == nil {
		t.Error("missing dir loaded without error")
	}
}
