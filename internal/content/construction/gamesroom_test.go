package construction

import (
	"errors"
	"testing"

	"osrs-go-server/internal/game"
)

// Shared C2 test helpers: players, houses, and id overrides.
// The other *_test.go files in this package use them.

// newC2Player builds a test player at a house tile.
func newC2Player(name string) *game.Player {
	return game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
}

// newC2House builds a test house with one room cell holding
// the given furniture (hotspot -> buildable key), and makes it
// the player's active house.
func newC2House(t *testing.T, owner *game.Player, roomKey string, furniture map[string]string) *House {
	t.Helper()
	furn := map[string]any{}
	for k, v := range furniture {
		furn[k] = v
	}
	save := map[string]any{
		"rooms": []any{
			[]any{
				[]any{
					map[string]any{"roomKey": roomKey, "furniture": furn},
				},
			},
		},
	}
	h := &House{Save: save, Owner: owner}
	setActiveHouse(owner, h)
	t.Cleanup(func() { setActiveHouse(owner, nil) })
	return h
}

// installC2IDs installs a small deterministic id set and
// restores the previous override when the test ends.
func installC2IDs(t *testing.T) *c2IDs {
	t.Helper()
	ids := &c2IDs{
		dummyNPC:              1001,
		undeadDummyNPC:        1002,
		redGloves:             2001,
		blueGloves:            2002,
		woodenSword:           2003,
		woodenShield:          2004,
		pugel:                 2005,
		rangingIface:          3001,
		menagerieIface:        4001,
		menagerieVarps:        [3]int{864, 1416, 4718},
		menagerieClosedVarbit: 2013,
		treasureStone:         5001,
		treasureFairy:         5002,
		prizeKey:              6001,
		hangmanIface:          7001,
		jesterNPC:             8001,
		jesterEmotes:          []int{1, 2, 3},
		toyUnwound:            map[string]int{"soldier": 9001, "doll": 9002, "mouse": 9003},
		toyWound:              map[string]int{"soldier": 9011, "doll": 9012, "mouse": 9013},
		toyNPC:                map[string]int{"soldier": 9021, "doll": 9022, "mouse": 9023},
		clockworkRecentVarbit: 9025,
		monsterNPCs:           map[string]int{"SKELETON_GUARD": 9101},
		lockpick:              9102,
		balanceForms: map[string]balanceTierIDs{
			"LESSER":  {start: 3, white: 100},
			"MEDIUM":  {start: 5, white: 110},
			"GREATER": {start: 6, white: 120},
		},
		stoneForms: map[string]map[string]int{
			"CLAY": {"000": 9201, "100": 9202, "333": 9203},
		},
		stoneDestroyed: map[string]int{"CLAY": 9299},
		ringRopes:      map[string][]int{"BOXING": {9301}},
		ringInside:     map[string][]int{"BOXING": {9302}},
		doorOpen:       map[string][2]int{"OAK": {9401, 9402}},
		cageOpen:       map[string]int{"OAK": 9403},
	}
	old := c2IDsOverride
	c2IDsOverride = ids
	t.Cleanup(func() { c2IDsOverride = old })
	return ids
}

// installC2Tables installs the hand-data tables (no cache)
// and restores the previous tables when the test ends.
func installC2Tables(t *testing.T) *Tables {
	t.Helper()
	tables, err := LoadFromCache(nil)
	if err != nil {
		t.Fatalf("LoadFromCache(nil): %v", err)
	}
	old := plugin.tables
	plugin.tables = tables
	t.Cleanup(func() { plugin.tables = old })
	return tables
}

func TestItoa(t *testing.T) {
	for _, c := range []struct {
		in   int
		want string
	}{
		{0, "0"}, {42, "42"}, {100000, "100000"}, {-7, "-7"},
	} {
		if got := itoa(c.in); got != c.want {
			t.Errorf("itoa(%d): got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCacheID(t *testing.T) {
	if got := cacheID(5, true, nil); got != 5 {
		t.Errorf("cacheID hit: got %d, want 5", got)
	}
	if got := cacheID(5, false, nil); got != -1 {
		t.Errorf("cacheID miss: got %d, want -1", got)
	}
	if got := cacheID(5, true, errors.New("boom")); got != -1 {
		t.Errorf("cacheID error: got %d, want -1", got)
	}
}

func TestFurnitureCells(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "HANGMAN"})
	cells := furnitureCells(h.Save, "HANGMAN")
	if len(cells) != 1 {
		t.Fatalf("furnitureCells HANGMAN: got %d cells, want 1", len(cells))
	}
	if cells[0].roomKey != "GAMES_ROOM" {
		t.Errorf("cell roomKey: got %q, want GAMES_ROOM", cells[0].roomKey)
	}
	if got := furnitureCells(h.Save, "JESTER"); len(got) != 0 {
		t.Errorf("furnitureCells JESTER: got %d, want 0", len(got))
	}
	if !houseHasFurniture(h.Save, func(k string) bool { return k == "HANGMAN" }) {
		t.Error("houseHasFurniture HANGMAN: got false, want true")
	}
	if houseHasFurniture(h.Save, func(k string) bool { return k == "JESTER" }) {
		t.Error("houseHasFurniture JESTER: got true, want false")
	}
}

func TestBuildableKeyForObjectIDHandTables(t *testing.T) {
	installC2Tables(t)
	if got := buildableKeyForObjectID(13404); got != "HANGMAN" {
		t.Errorf("buildableKeyForObjectID(13404): got %q, want HANGMAN", got)
	}
	if got := buildableKeyForObjectID(13390); got != "JESTER" {
		t.Errorf("buildableKeyForObjectID(13390): got %q, want JESTER", got)
	}
	if got := buildableKeyForObjectID(999999); got != "" {
		t.Errorf("buildableKeyForObjectID unknown: got %q, want empty", got)
	}
}

func TestResolveC2IDsNoTables(t *testing.T) {
	old := plugin.tables
	plugin.tables = nil
	t.Cleanup(func() { plugin.tables = old })
	if got := resolveC2IDs(); got != nil {
		t.Errorf("resolveC2IDs with nil tables: got %+v, want nil", got)
	}
	// Deliberately do not call c2ids() here: it memoises
	// through sync.Once and a nil result would stick for
	// the rest of the package run.
}
