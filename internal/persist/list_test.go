package persist

import (
	"path/filepath"
	"testing"
)

// Phase 76 (WorldAdmin): save listing across backends.
func TestSaveListBackends(t *testing.T) {
	save := func(name string) *PlayerSave {
		return &PlayerSave{
			DisplayName: name,
			Position:    &Location{X: 3089, Y: 3524},
			Inventory:   make([]Item, InventorySize),
			Equipment:   make([]Item, EquipmentSize),
			Skills:      DefaultSkills(),
			Rights:      RightsByID(2),
		}
	}
	memory := NewMemoryStore()
	for _, name := range []string{"Bob", "Alice"} {
		if err := memory.Save(save(name), "test"); err != nil {
			t.Fatal(err)
		}
	}
	league := save("Alice")
	league.Profile = ProfileLeague
	if err := memory.Save(league, "test"); err != nil {
		t.Fatal(err)
	}
	list, err := memory.List(ProfileMain)
	if err != nil || len(list) != 2 || list[0].DisplayName != "Alice" || list[0].Rights.ID != 2 {
		t.Errorf("memory list = %v %v", list, err)
	}

	jsonStore := NewJSONFileStore(t.TempDir())
	if err := jsonStore.Save(save("Carol"), "test"); err != nil {
		t.Fatal(err)
	}
	list, err = jsonStore.List(ProfileMain)
	if err != nil || len(list) != 1 || list[0].DisplayName != "Carol" {
		t.Errorf("json list = %v %v", list, err)
	}
	if list, err = NewJSONFileStore(filepath.Join(t.TempDir(), "missing")).List(ProfileMain); err != nil || len(list) != 0 {
		t.Errorf("missing dir list = %v %v", list, err)
	}

	sqlite, err := NewSQLiteStore(filepath.Join(t.TempDir(), "players.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlite.Close()
	if err := sqlite.Save(save("Dave"), "test"); err != nil {
		t.Fatal(err)
	}
	list, err = sqlite.List(ProfileMain)
	if err != nil || len(list) != 1 || list[0].DisplayName != "Dave" {
		t.Errorf("sqlite list = %v %v", list, err)
	}
	if RightsByID(9).ID != 0 || RightsByID(3).SpriteID != 620 {
		t.Errorf("RightsByID wrong")
	}
}
