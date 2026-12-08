package agentmcp

import "testing"

func TestCheckTile(t *testing.T) {
	if err := checkTile(0, 16383, 3); err != nil {
		t.Errorf("checkTile(0,16383,3) = %v, want nil", err)
	}
	cases := []struct {
		x, y, z int
		want    string
	}{
		{-1, 0, 0, "Tile x=-1 is outside the world (0-16383)"},
		{0, 16384, 0, "Tile y=16384 is outside the world (0-16383)"},
		{0, 0, 4, "Plane z=4 is outside 0-3"},
		{0, 0, -1, "Plane z=-1 is outside 0-3"},
	}
	for _, c := range cases {
		err := checkTile(c.x, c.y, c.z)
		if err == nil || err.Error() != c.want {
			t.Errorf("checkTile(%d,%d,%d) = %v, want %q", c.x, c.y, c.z, err, c.want)
		}
	}
}

func TestNpcSearchMatch(t *testing.T) {
	// Numeric: exact id or id prefix.
	if !npcSearchMatch(123, "Guard", "12", 12, true) {
		t.Error("numeric prefix 12 should match id 123")
	}
	if !npcSearchMatch(12, "Guard", "12", 12, true) {
		t.Error("numeric 12 should match id 12")
	}
	if npcSearchMatch(123, "Guard", "13", 13, true) {
		t.Error("numeric 13 should not match id 123")
	}
	// Text: case-insensitive substring on the name.
	if !npcSearchMatch(1, "Varrock Guard", "guard", 0, false) {
		t.Error("substring guard should match Varrock Guard")
	}
	if npcSearchMatch(1, "Goblin", "guard", 0, false) {
		t.Error("substring guard should not match Goblin")
	}
	// Empty numeric query (Number("") === 0 in JS): prefix ""
	// matches every id.
	if !npcSearchMatch(777, "Goblin", "", 0, true) {
		t.Error("empty numeric query should match any id")
	}
}
