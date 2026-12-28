package construction

import (
	"encoding/json"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
)

// State tests: the default house shape, the active-house
// registry, map round-trips, and the persist-attribute
// validation (the house save must pass validateAttributeValue —
// persist/attributes.go — so it must stay a map[string]any,
// never a Go struct).

func TestDefaultHouseShape(t *testing.T) {
	house := defaultHouse()
	if owned, _ := house["owned"].(bool); owned {
		t.Error("default house: owned is true, want false")
	}
	if mode, _ := house["defaultBuildingMode"].(bool); mode {
		t.Error("default house: defaultBuildingMode is true, want false")
	}
	rooms, ok := house["rooms"].([]any)
	if !ok || len(rooms) != 3 {
		t.Fatalf("default house rooms: got %T len %d, want [3] floors", house["rooms"], len(rooms))
	}
	for floor, grid := range rooms {
		xs, ok := grid.([]any)
		if !ok || len(xs) != 8 {
			t.Fatalf("default house floor %d: got %T len %d, want [8]", floor, grid, len(xs))
		}
		for x, row := range xs {
			ys, ok := row.([]any)
			if !ok || len(ys) != 8 {
				t.Fatalf("default house floor %d x %d: got %T len %d, want [8]", floor, x, row, len(ys))
			}
		}
	}
	garden := RoomAt(house, 1, 4, 4)
	if garden == nil || garden.Key() != "GARDEN" {
		t.Fatalf("default house garden: got %+v, want GARDEN at (1,4,4)", garden)
	}
	if garden.Rotation() != 0 {
		t.Errorf("default house garden rotation: got %d, want 0", garden.Rotation())
	}
	if got := garden.Furniture("CENTERPIECE"); got != "EXIT_PORTAL" {
		t.Errorf("default house garden centrepiece: got %q, want EXIT_PORTAL", got)
	}
	parlour := RoomAt(house, 1, 4, 5)
	if parlour == nil || parlour.Key() != "PARLOUR" {
		t.Fatalf("default house parlour: got %+v, want PARLOUR at (1,4,5)", parlour)
	}
	if parlour.Rotation() != 0 {
		t.Errorf("default house parlour rotation: got %d, want 0", parlour.Rotation())
	}
	if len(parlour.FurnitureMap()) != 0 {
		t.Errorf("default house parlour furniture: got %v, want empty", parlour.FurnitureMap())
	}
	// Every other cell is empty.
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				if (floor == 1 && x == 4 && y == 4) || (floor == 1 && x == 4 && y == 5) {
					continue
				}
				if got := RoomAt(house, floor, x, y); got != nil {
					t.Errorf("default house cell (%d,%d,%d): got %+v, want nil", floor, x, y, got)
				}
			}
		}
	}
	// Out-of-range cells are nil.
	if got := RoomAt(house, 3, 0, 0); got != nil {
		t.Errorf("RoomAt floor 3: got %+v, want nil", got)
	}
	if got := RoomAt(house, 1, 8, 0); got != nil {
		t.Errorf("RoomAt x 8: got %+v, want nil", got)
	}
	if got := RoomAt(nil, 1, 4, 4); got != nil {
		t.Errorf("RoomAt nil save: got %+v, want nil", got)
	}
}

func TestDefaultHousePersistValidation(t *testing.T) {
	// The default house must pass the persist layer's
	// validateAttributeValue (persist/attributes.go): maps,
	// slices, strings, bools and numbers only.
	if _, err := persist.MarshalAttributeValue(HOUSE_ATTRIBUTE, defaultHouse()); err != nil {
		t.Errorf("default house fails persist validation: %v", err)
	}
	if _, err := persist.MarshalAttributeValue(DECORATIONS_ATTRIBUTE, map[string]any{}); err != nil {
		t.Errorf("empty decorations fail persist validation: %v", err)
	}
	// The constraint is real: a struct save is rejected, which
	// is why the house save must stay a map[string]any.
	if _, err := persist.MarshalAttributeValue(HOUSE_ATTRIBUTE, struct{ Owned bool }{Owned: true}); err == nil {
		t.Error("struct house save passes persist validation, want rejection")
	}
}

func TestDefaultHouseJSONRoundTrip(t *testing.T) {
	house := defaultHouse()
	raw, err := json.Marshal(house)
	if err != nil {
		t.Fatalf("marshal default house: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal default house: %v", err)
	}
	// Loaded saves decode numbers as float64; the accessors
	// must still read them (the farming num-helper precedent).
	garden := RoomAt(decoded, 1, 4, 4)
	if garden == nil || garden.Key() != "GARDEN" || garden.Rotation() != 0 {
		t.Errorf("round-tripped garden: got %+v", garden)
	}
	if got := garden.Furniture("CENTERPIECE"); got != "EXIT_PORTAL" {
		t.Errorf("round-tripped centrepiece: got %q, want EXIT_PORTAL", got)
	}
	h := &House{Save: decoded}
	if h.Owned() || h.DefaultBuildingMode() {
		t.Errorf("round-tripped flags: owned %v defaultBuildingMode %v", h.Owned(), h.DefaultBuildingMode())
	}
}

func TestHouseSaveFor(t *testing.T) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	save := houseSaveFor(p)
	if save == nil {
		t.Fatal("houseSaveFor: nil")
	}
	if RoomAt(save, 1, 4, 4) == nil {
		t.Error("houseSaveFor: default garden missing")
	}
	// The same map is returned on a second call (a mutation
	// through it is visible through the first), and it is the
	// stored attribute value.
	again := houseSaveFor(p)
	again["owned"] = true
	if owned, _ := save["owned"].(bool); !owned {
		t.Error("houseSaveFor: second call returned a different map")
	}
	save["owned"] = false
	if raw := p.GetAttribute(HOUSE_ATTRIBUTE); raw == nil {
		t.Error("houseSaveFor: attribute not stored on the player")
	}
	// A malformed stored value is replaced with the default.
	p.SetAttribute(HOUSE_ATTRIBUTE, "not a house")
	if fixed := houseSaveFor(p); RoomAt(fixed, 1, 4, 4) == nil {
		t.Error("houseSaveFor: malformed save not replaced with the default")
	}
	if got := houseSaveFor(nil); got != nil {
		t.Errorf("houseSaveFor(nil): got %+v, want nil", got)
	}
}

func TestRoomSaveFurniture(t *testing.T) {
	house := defaultHouse()
	parlour := RoomAt(house, 1, 4, 5)
	parlour.SetFurniture("CHAIR_SPACE_1", "OAK_CHAIR")
	if got := parlour.Furniture("CHAIR_SPACE_1"); got != "OAK_CHAIR" {
		t.Errorf("SetFurniture: got %q, want OAK_CHAIR", got)
	}
	if got := parlour.FurnitureMap(); got["CHAIR_SPACE_1"] != "OAK_CHAIR" {
		t.Errorf("FurnitureMap: got %v", got)
	}
	parlour.SetFurniture("CHAIR_SPACE_1", "")
	if got := parlour.Furniture("CHAIR_SPACE_1"); got != "" {
		t.Errorf("SetFurniture remove: got %q, want empty", got)
	}
	// SetRoomAt places a new cell.
	room := SetRoomAt(house, 1, 3, 4, "KITCHEN", 2)
	if room == nil || room.Key() != "KITCHEN" || room.Rotation() != 2 {
		t.Errorf("SetRoomAt: got %+v, want KITCHEN rotation 2", room)
	}
	if got := RoomAt(house, 1, 3, 4); got == nil || got.Key() != "KITCHEN" {
		t.Errorf("RoomAt after SetRoomAt: got %+v", got)
	}
	if got := SetRoomAt(house, 9, 0, 0, "KITCHEN", 0); got != nil {
		t.Errorf("SetRoomAt out of range: got %+v, want nil", got)
	}
	var nilRoom *RoomSave
	if nilRoom.Key() != "" || nilRoom.Rotation() != 0 || nilRoom.Furniture("X") != "" {
		t.Error("nil RoomSave accessors: want zero values")
	}
	nilRoom.SetFurniture("X", "Y") // must not panic
}

func TestHouseAccessors(t *testing.T) {
	h := &House{Save: map[string]any{
		"owned": true, "location": 2, "style": 3, "defaultBuildingMode": true,
		"rooms": defaultHouse()["rooms"],
	}}
	if !h.Owned() {
		t.Error("Owned: got false, want true")
	}
	if h.Location() != 2 {
		t.Errorf("Location: got %d, want 2", h.Location())
	}
	if h.Style() != 3 {
		t.Errorf("Style: got %d, want 3", h.Style())
	}
	if !h.DefaultBuildingMode() {
		t.Error("DefaultBuildingMode: got false, want true")
	}
	if h.RoomAt(1, 4, 4) == nil {
		t.Error("House.RoomAt: garden missing")
	}
	var nilHouse *House
	if nilHouse.Owned() || nilHouse.Location() != 0 || nilHouse.Style() != 0 ||
		nilHouse.DefaultBuildingMode() || nilHouse.RoomAt(1, 4, 4) != nil {
		t.Error("nil House accessors: want zero values")
	}
}

func TestActiveHouseRegistry(t *testing.T) {
	p := game.NewPlayer("owner", game.Location{X: 3200, Y: 3200, Z: 0})
	other := game.NewPlayer("guest", game.Location{X: 3200, Y: 3200, Z: 0})
	if got := houseFor(p); got != nil {
		t.Errorf("houseFor before set: got %+v, want nil", got)
	}
	house := &House{Save: defaultHouse(), Owner: p, BuildingMode: true}
	setActiveHouse(p, house)
	if got := houseFor(p); got != house {
		t.Errorf("houseFor after set: got %+v, want the house", got)
	}
	if !isBuildingMode(p) {
		t.Error("isBuildingMode: got false, want true (owner, building mode)")
	}
	// A guest in the same house is not in building mode.
	setActiveHouse(other, house)
	if isBuildingMode(other) {
		t.Error("isBuildingMode: guest reports building mode")
	}
	// Building mode off: not building mode.
	house.BuildingMode = false
	if isBuildingMode(p) {
		t.Error("isBuildingMode: building mode off but reports true")
	}
	// Clearing removes the entry.
	setActiveHouse(p, nil)
	if got := houseFor(p); got != nil {
		t.Errorf("houseFor after clear: got %+v, want nil", got)
	}
	if isBuildingMode(p) {
		t.Error("isBuildingMode after clear: got true, want false")
	}
	// Nil player is a no-op, not a panic.
	setActiveHouse(nil, house)
	if got := houseFor(nil); got != nil {
		t.Errorf("houseFor(nil): got %+v, want nil", got)
	}
	if isBuildingMode(nil) {
		t.Error("isBuildingMode(nil): got true, want false")
	}
}
