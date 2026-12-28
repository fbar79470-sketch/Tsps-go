package prot

import "testing"

var allTables = map[string]Table{
	"GameClientProt":    GameClientProt,
	"GameServerProt":    GameServerProt,
	"Js5ClientProt":     Js5ClientProt,
	"Js5ServerProt":     Js5ServerProt,
	"LoginClientProt":   LoginClientProt,
	"LoginServerProt":   LoginServerProt,
	"GameClientProtID":  GameClientProtID,
	"GameServerProtID":  GameServerProtID,
	"Js5ClientProtID":   Js5ClientProtID,
	"LoginClientProtID": LoginClientProtID,
	"LoginServerProtID": LoginServerProtID,
	"ZoneProtID":        ZoneProtID,
}

func TestCounts(t *testing.T) {
	want := map[string]int{
		"GameClientProt":    109,
		"GameServerProt":    161,
		"Js5ClientProt":     5,
		"Js5ServerProt":     1,
		"LoginClientProt":   8,
		"LoginServerProt":   58,
		"GameClientProtID":  109,
		"GameServerProtID":  153,
		"Js5ClientProtID":   5,
		"LoginClientProtID": 8,
		"LoginServerProtID": 58,
		"ZoneProtID":        16,
	}
	for name, table := range allTables {
		if len(table) != want[name] {
			t.Errorf("%s: %d rows, want %d", name, len(table), want[name])
		}
	}
}

func TestSpotValues(t *testing.T) {
	cases := []struct {
		table  Table
		name   string
		opcode int
		size   int
	}{
		{GameClientProt, "IF_BUTTOND", 19, 16},
		{GameClientProt, "MOVE_GAMECLICK", 55, VarByte},
		{GameServerProt, "REBUILD_NORMAL_V2", 7, VarShort},
		{GameServerProt, "PLAYER_INFO", 108, VarShort},
		{GameClientProtID, "IF_BUTTOND", 19, SizeUnknown},
		{GameClientProtID, "MOVE_GAMECLICK", 55, SizeUnknown},
		{GameServerProtID, "REBUILD_NORMAL_V2", 7, SizeUnknown},
		{GameServerProtID, "PLAYER_INFO", 108, SizeUnknown},
		{Js5ClientProt, "URGENT_REQUEST", 1, 3},
		{Js5ServerProt, "JS5_GROUP_RESPONSE", 0, VarShort},
		{LoginClientProt, "GAMELOGIN", 16, VarShort},
		{LoginServerProt, "OK", 2, VarByte},
		{ZoneProtID, "OBJ_ADD", 4, SizeUnknown},
	}
	for _, c := range cases {
		p, ok := c.table.ByName(c.name)
		if !ok {
			t.Errorf("%s: not found", c.name)
			continue
		}
		if p.Opcode != c.opcode || p.Size != c.size {
			t.Errorf("%s: opcode %d size %d, want opcode %d size %d",
				c.name, p.Opcode, p.Size, c.opcode, c.size)
		}
		if c.opcode >= 0 {
			byOpcode, ok := c.table.ByOpcode(c.opcode)
			if !ok || byOpcode.Name != c.name {
				t.Errorf("ByOpcode(%d): %+v, %v; want %s", c.opcode, byOpcode, ok, c.name)
			}
		}
	}
}

func TestNamesAndOpcodesUnique(t *testing.T) {
	for name, table := range allTables {
		names := map[string]bool{}
		opcodes := map[int]string{}
		for _, p := range table {
			if p.Name == "" {
				t.Errorf("%s: empty name", name)
			}
			if names[p.Name] {
				t.Errorf("%s: duplicate name %s", name, p.Name)
			}
			names[p.Name] = true
			if p.Opcode < NoOpcode {
				t.Errorf("%s %s: opcode %d below NoOpcode", name, p.Name, p.Opcode)
			}
			if p.Opcode >= 0 {
				if prev, dup := opcodes[p.Opcode]; dup {
					t.Errorf("%s: opcode %d used by both %s and %s", name, p.Opcode, prev, p.Name)
				}
				opcodes[p.Opcode] = p.Name
			}
		}
	}
}

func TestSizeSemantics(t *testing.T) {
	enumTables := []Table{GameClientProt, GameServerProt, Js5ClientProt, Js5ServerProt, LoginClientProt, LoginServerProt}
	for _, table := range enumTables {
		for _, p := range table {
			if p.Size < VarShort {
				t.Errorf("%s: size %d, want >= 0, VarByte, or VarShort", p.Name, p.Size)
			}
		}
	}
	idTables := []Table{GameClientProtID, GameServerProtID, Js5ClientProtID, LoginClientProtID, LoginServerProtID, ZoneProtID}
	for _, table := range idTables {
		for _, p := range table {
			if p.Size != SizeUnknown {
				t.Errorf("%s: ProtId size %d, want SizeUnknown", p.Name, p.Size)
			}
			if p.Opcode < 0 {
				t.Errorf("%s: ProtId opcode %d, want >= 0", p.Name, p.Opcode)
			}
		}
	}
}

// Enum and ProtId tables must agree on opcode wherever a name is in both,
// and the only names in just one table are the documented anomalies.
func TestEnumProtIDAgreement(t *testing.T) {
	pairs := []struct {
		enum, id Table
		enumOnly []string
		idOnly   []string
	}{
		{GameClientProt, GameClientProtID, nil, nil},
		{GameServerProt, GameServerProtID,
			[]string{"OBJ_ADD", "OBJ_DEL", "OBJ_COUNT", "OBJ_ENABLED_OPS", "OBJ_CUSTOMISE",
				"OBJ_UNCUSTOMISE", "MAP_PROJANIM_V2", "SCRIPTEDPROJ_ADD", "SCRIPTEDPROJ_CHANGE"},
			[]string{"UNHANDLED"}},
		{Js5ClientProt, Js5ClientProtID, nil, nil},
		{LoginClientProt, LoginClientProtID,
			[]string{"REMAINING_BETA_ARCHIVE_CRCS"},
			[]string{"REMAINING_BETA_ARCHIVE_HASHES"}},
		{LoginServerProt, LoginServerProtID, nil, nil},
	}
	for _, pair := range pairs {
		enumOnly := map[string]bool{}
		for _, n := range pair.enumOnly {
			enumOnly[n] = true
		}
		idOnly := map[string]bool{}
		for _, n := range pair.idOnly {
			idOnly[n] = true
		}
		for _, p := range pair.enum {
			other, ok := pair.id.ByName(p.Name)
			if !ok {
				if !enumOnly[p.Name] {
					t.Errorf("%s: in enum table only, not a documented anomaly", p.Name)
				}
				continue
			}
			if other.Opcode != p.Opcode {
				t.Errorf("%s: enum opcode %d, ProtId opcode %d", p.Name, p.Opcode, other.Opcode)
			}
		}
		for _, p := range pair.id {
			if _, ok := pair.enum.ByName(p.Name); !ok && !idOnly[p.Name] {
				t.Errorf("%s: in ProtId table only, not a documented anomaly", p.Name)
			}
		}
	}
}

func TestAnomalies(t *testing.T) {
	// Nine GameServerProt zone sub-packets have no top-level opcode; each
	// is named in ZoneProtID with a real sub-opcode.
	zoneRows := GameServerProt.AllByOpcode(NoOpcode)
	if len(zoneRows) != 9 {
		t.Fatalf("GameServerProt NoOpcode rows: %d, want 9", len(zoneRows))
	}
	for _, p := range zoneRows {
		zone, ok := ZoneProtID.ByName(p.Name)
		if !ok {
			t.Errorf("%s: NoOpcode server row missing from ZoneProtID", p.Name)
		} else if zone.Opcode < 0 || zone.Opcode > 15 {
			t.Errorf("%s: zone sub-opcode %d out of 0-15", p.Name, zone.Opcode)
		}
	}
	if _, ok := GameServerProt.ByOpcode(NoOpcode); ok {
		t.Error("ByOpcode(NoOpcode) matched; negative opcodes must not match")
	}

	// Opcode 137 is named only by the ProtId table.
	if p, ok := GameServerProtID.ByOpcode(137); !ok || p.Name != "UNHANDLED" {
		t.Errorf("GameServerProtID.ByOpcode(137) = %+v, %v; want UNHANDLED", p, ok)
	}
	if _, ok := GameServerProt.ByOpcode(137); ok {
		t.Error("GameServerProt.ByOpcode(137) matched; want no enum entry")
	}

	// Game client opcode 5 is unused.
	if _, ok := GameClientProt.ByOpcode(5); ok {
		t.Error("GameClientProt.ByOpcode(5) matched; want unused")
	}
	if _, ok := GameClientProtID.ByOpcode(5); ok {
		t.Error("GameClientProtID.ByOpcode(5) matched; want unused")
	}

	// Opcode 32 of the login client protocol has two spellings.
	if p, ok := LoginClientProt.ByOpcode(32); !ok || p.Name != "REMAINING_BETA_ARCHIVE_CRCS" {
		t.Errorf("LoginClientProt.ByOpcode(32) = %+v, %v", p, ok)
	}
	if p, ok := LoginClientProtID.ByOpcode(32); !ok || p.Name != "REMAINING_BETA_ARCHIVE_HASHES" {
		t.Errorf("LoginClientProtID.ByOpcode(32) = %+v, %v", p, ok)
	}
}

func TestLookupMisses(t *testing.T) {
	if _, ok := GameClientProt.ByName("NO_SUCH_PACKET"); ok {
		t.Error("ByName matched a nonexistent name")
	}
	if _, ok := GameClientProt.ByOpcode(1000); ok {
		t.Error("ByOpcode matched a nonexistent opcode")
	}
	if got := GameClientProt.AllByOpcode(1000); got != nil {
		t.Errorf("AllByOpcode(1000) = %v, want nil", got)
	}
}
