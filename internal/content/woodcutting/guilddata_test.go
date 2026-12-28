package woodcutting

import (
	"testing"

	"osrs-go-server/internal/game"
)

// TestGuildDataTables pins the transcribed ents + shrine tables
// (guilddata.go; woodcutting-guild.json:23-67): every value the
// units read, hand-checked against the JSON lines cited in the
// table comments. Cache resolution of every id is the temporary
// probe's job (zz_temp_ent_probe_test.go, deleted after use),
// not this test's.
func TestGuildDataTables(t *testing.T) {
	// Ents (JSON:23-48).
	if got := Ents.TrunkID; got != 9474 {
		t.Errorf("Ents.TrunkID = %d, want 9474", got)
	}
	if got := Ents.TransformTicks; got != 4 {
		t.Errorf("Ents.TransformTicks = %d, want 4", got)
	}
	if got := Ents.TrunkTicks; got != 101 {
		t.Errorf("Ents.TrunkTicks = %d, want 101", got)
	}
	if got := Ents.ChopTicks; got != 3 {
		t.Errorf("Ents.ChopTicks = %d, want 3", got)
	}
	if got := Ents.XP; got != 25 {
		t.Errorf("Ents.XP = %d, want 25", got)
	}
	guild, ok := Ents.NPCs[7234]
	if !ok || guild.Where != "Woodcutting Guild" || guild.LogsPerSuccess != 1 || guild.RespawnTicks != 50 {
		t.Errorf("Ents.NPCs[7234] = %+v, want guild/1/50", guild)
	}
	wild, ok := Ents.NPCs[6594]
	if !ok || wild.Where != "Wilderness" || wild.LogsPerSuccess != 2 || wild.RespawnTicks != 15 {
		t.Errorf("Ents.NPCs[6594] = %+v, want wilderness/2/15", wild)
	}
	if len(Ents.NPCs) != 2 {
		t.Errorf("len(Ents.NPCs) = %d, want 2", len(Ents.NPCs))
	}
	// Cut chance rows (JSON:33).
	wantRows := [8][2]int{{12, 37}, {18, 56}, {24, 75}, {27, 84}, {30, 94}, {36, 112}, {42, 131}, {45, 140}}
	for tier, want := range wantRows {
		if row := Ents.CutChance[tier]; !row.Has || row.Low != want[0] || row.High != want[1] {
			t.Errorf("Ents.CutChance[%d] = %+v, want [%d %d]", tier, row, want[0], want[1])
		}
	}
	// Logs (JSON:35-40).
	wantLogs := []EntLog{
		{ID: 1511, Name: "Logs", MinLevel: 1, MaxLevel: 44, Weight: 4},
		{ID: 1521, Name: "Oak logs", MinLevel: 15, MaxLevel: 99, Weight: 4},
		{ID: 1519, Name: "Willow logs", MinLevel: 30, MaxLevel: 99, Weight: 1},
		{ID: 1517, Name: "Maple logs", MinLevel: 45, MaxLevel: 99, Weight: 1},
		{ID: 1515, Name: "Yew logs", MinLevel: 61, MaxLevel: 99, Weight: 1},
		{ID: 1513, Name: "Magic logs", MinLevel: 75, MaxLevel: 99, Weight: 1, WeightPerAxeTier: 1},
	}
	if len(Ents.Logs) != len(wantLogs) {
		t.Fatalf("len(Ents.Logs) = %d, want %d", len(Ents.Logs), len(wantLogs))
	}
	for i, want := range wantLogs {
		if got := Ents.Logs[i]; got != want {
			t.Errorf("Ents.Logs[%d] = %+v, want %+v", i, got, want)
		}
	}
	if got := Ents.Messages.Swing; got != "You swing your axe at the Ent trunk." {
		t.Errorf("Ents.Messages.Swing = %q", got)
	}
	if got := Ents.Messages.NoAxe; got != "You don't have an axe which you can use." {
		t.Errorf("Ents.Messages.NoAxe = %q", got)
	}
	if got := Ents.Messages.Full; got != "Your inventory is too full to carry any more logs." {
		t.Errorf("Ents.Messages.Full = %q", got)
	}
	if got := Ents.Messages.Yield; got != "The ent carcass yields: {amount} x {log}" {
		t.Errorf("Ents.Messages.Yield = %q", got)
	}

	// Shrine (JSON:49-67).
	if got := Shrine.ID; got != 29088 {
		t.Errorf("Shrine.ID = %d, want 29088", got)
	}
	if got := Shrine.Anim; got != 3705 {
		t.Errorf("Shrine.Anim = %d, want 3705", got)
	}
	if got := Shrine.XP; got != 100 {
		t.Errorf("Shrine.XP = %d, want 100", got)
	}
	if got := Shrine.Nest; got != 22798 {
		t.Errorf("Shrine.Nest = %d, want 22798", got)
	}
	wantProj := ShrineProjectile{FromX: 1, FromY: 1, ToX: 2, ToY: 1, StartCycle: 0, EndCycle: 140, Angle: 50, StartHeight: 25, EndHeight: 112}
	if got := Shrine.Projectile; got != wantProj {
		t.Errorf("Shrine.Projectile = %+v, want %+v", got, wantProj)
	}
	wantEggs := map[int]ShrineEgg{
		5076: {Colour: "red", Projectile: 1308, Sound: 3047},
		5077: {Colour: "blue", Projectile: 1307, Sound: 1984},
		5078: {Colour: "green", Projectile: 1309, Sound: 1986},
	}
	for id, want := range wantEggs {
		if got, ok := Shrine.Eggs[id]; !ok || got != want {
			t.Errorf("Shrine.Eggs[%d] = %+v, want %+v", id, got, want)
		}
	}
	if got := Shrine.EvilChickenChance; got != 1200 {
		t.Errorf("Shrine.EvilChickenChance = %d, want 1200", got)
	}
	wantPieces := []int{20433, 20436, 20439, 20442}
	for i, want := range wantPieces {
		if got := Shrine.EvilChickenPieces[i]; got != want {
			t.Errorf("Shrine.EvilChickenPieces[%d] = %d, want %d", i, got, want)
		}
	}
	if got := Shrine.Messages.Offer; got != "You offer your bird's egg to the shrine and receive a reward." {
		t.Errorf("Shrine.Messages.Offer = %q", got)
	}
	if got := Shrine.Messages.CountOne; got != "You have made <col=ff0000>one</col> offering." {
		t.Errorf("Shrine.Messages.CountOne = %q", got)
	}
	if got := Shrine.Messages.Count; got != "You have made <col=ff0000>{count}</col> offerings." {
		t.Errorf("Shrine.Messages.Count = %q", got)
	}
	if ShrineOfferingsAttribute != "woodcutting-guild:shrine-offerings" {
		t.Errorf("ShrineOfferingsAttribute = %q", ShrineOfferingsAttribute)
	}
}

// TestGuildDataGuildSections pins the transcribed gates,
// cave, vine, roots, and diary tables (guilddata.go;
// woodcutting-guild.json:5-22, 68-71): every value the Guild
// unit reads, hand-checked against the JSON lines cited in
// the table comments.
func TestGuildDataGuildSections(t *testing.T) {
	// Gates (JSON:5-19).
	if len(Gates.IDs) != 2 || Gates.IDs[0] != 28851 || Gates.IDs[1] != 28852 {
		t.Errorf("Gates.IDs = %v, want [28851 28852]", Gates.IDs)
	}
	wantOpen := map[int]int{28851: 28853, 28852: 28854}
	for id, want := range wantOpen {
		if got := Gates.Open[id]; got != want {
			t.Errorf("Gates.Open[%d] = %d, want %d", id, got, want)
		}
	}
	wantFace := map[int]int{28851: 1, 28852: 3}
	for id, want := range wantFace {
		if got := Gates.OpenFace[id]; got != want {
			t.Errorf("Gates.OpenFace[%d] = %d, want %d", id, got, want)
		}
	}
	if got := Gates.InvisibleWall; got != 38848 {
		t.Errorf("Gates.InvisibleWall = %d, want 38848", got)
	}
	if got := Gates.Face; got != 2 {
		t.Errorf("Gates.Face = %d, want 2", got)
	}
	if got := Gates.Sound; got != 62 {
		t.Errorf("Gates.Sound = %d, want 62", got)
	}
	if got := Gates.ShutTicks; got != 2 {
		t.Errorf("Gates.ShutTicks = %d, want 2", got)
	}
	if got := Gates.Guard; got != 7235 {
		t.Errorf("Gates.Guard = %d, want 7235", got)
	}
	if got := Gates.Welcome; got != "Welcome to the Woodcutting Guild, adventurer." {
		t.Errorf("Gates.Welcome = %q", got)
	}
	wantPairs := []GatePair{
		{Name: "east", X: 1657, Halves: []GateHalf{{ID: 28852, Y: 3504}, {ID: 28851, Y: 3505}}, InsideX: 1657, OutsideX: 1658, OpenX: 1658},
		{Name: "west", X: 1562, Halves: []GateHalf{{ID: 28852, Y: 3487}, {ID: 28851, Y: 3488}}, InsideX: 1563, OutsideX: 1562, OpenX: 1563},
	}
	if len(Gates.Pairs) != len(wantPairs) {
		t.Fatalf("len(Gates.Pairs) = %d, want %d", len(Gates.Pairs), len(wantPairs))
	}
	for i, want := range wantPairs {
		got := Gates.Pairs[i]
		if got.Name != want.Name || got.X != want.X || got.InsideX != want.InsideX || got.OutsideX != want.OutsideX || got.OpenX != want.OpenX {
			t.Errorf("Gates.Pairs[%d] = %+v, want %+v", i, got, want)
		}
		if len(got.Halves) != len(want.Halves) {
			t.Fatalf("Gates.Pairs[%d].Halves = %v, want %v", i, got.Halves, want.Halves)
		}
		for j, wantHalf := range want.Halves {
			if got.Halves[j] != wantHalf {
				t.Errorf("Gates.Pairs[%d].Halves[%d] = %+v, want %+v", i, j, got.Halves[j], wantHalf)
			}
		}
	}

	// Cave (JSON:20) and vine (JSON:21).
	if got := Cave.ID; got != 28855 {
		t.Errorf("Cave.ID = %d, want 28855", got)
	}
	if want := (game.Location{X: 1596, Y: 9900, Z: 0}); Cave.To != want {
		t.Errorf("Cave.To = %+v, want %+v", Cave.To, want)
	}
	if got := Vine.ID; got != 28856 {
		t.Errorf("Vine.ID = %d, want 28856", got)
	}
	if got := Vine.Anim; got != 828 {
		t.Errorf("Vine.Anim = %d, want 828", got)
	}
	if want := (game.Location{X: 1606, Y: 3508, Z: 0}); Vine.To != want {
		t.Errorf("Vine.To = %+v, want %+v", Vine.To, want)
	}

	// Roots (JSON:22).
	if len(Roots.IDs) != 2 || Roots.IDs[0] != 26720 || Roots.IDs[1] != 26721 {
		t.Errorf("Roots.IDs = %v, want [26720 26721]", Roots.IDs)
	}
	if got := Roots.Anim; got != 1603 {
		t.Errorf("Roots.Anim = %d, want 1603", got)
	}
	if got := Roots.Sound; got != 2461 {
		t.Errorf("Roots.Sound = %d, want 2461", got)
	}
	if want := [2]int{15, 30}; Roots.Cycles != want {
		t.Errorf("Roots.Cycles = %v, want %v", Roots.Cycles, want)
	}

	// Diary (JSON:68-71).
	if want := (DiaryTaskRef{Diary: "kourend", Task: "enter-the-woodcutting-guild"}); Diary.Enter != want {
		t.Errorf("Diary.Enter = %+v, want %+v", Diary.Enter, want)
	}
	if want := (DiaryTaskRef{Diary: "kourend", Task: "chop-some-redwood-logs"}); Diary.Redwood != want {
		t.Errorf("Diary.Redwood = %+v, want %+v", Diary.Redwood, want)
	}
	if got := Diary.RedwoodLog; got != 19669 {
		t.Errorf("Diary.RedwoodLog = %d, want 19669", got)
	}
	if DiaryTaskEventName != "diary:task" {
		t.Errorf("DiaryTaskEventName = %q", DiaryTaskEventName)
	}
}
