package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestRumourMastersResolve(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	masters := s.rumourMasters()
	if len(masters) != 6 {
		t.Fatalf("rumour masters: got %d, want 6", len(masters))
	}
	wantNames := []string{
		"Huntmaster Gilman (Novice)", "Guild Hunter Cervus (Adept)", "Guild Hunter Ornus (Adept)",
		"Guild Hunter Aco (Expert)", "Guild Hunter Teco (Expert)", "Guild Hunter Wolf (Master)",
	}
	for i, m := range masters {
		if m.npc <= 0 {
			t.Errorf("master %d did not resolve", i)
			continue
		}
		def := defs.GetNpc(m.npc)
		if def == nil || def.Name != wantNames[i] {
			name := ""
			if def != nil {
				name = def.Name
			}
			t.Errorf("master %d: got NPC %d (%q), want %q", i, m.npc, name, wantNames[i])
		}
	}
	if def := defs.GetNpc(s.resolveNPCIDD("GUILD_SCRIBE_VERITY")); def == nil || def.Name != "Guild Scribe Verity" {
		t.Error("Guild Scribe Verity did not resolve")
	}
}

func TestRumourPartPhrase(t *testing.T) {
	cases := []struct {
		name, want string
	}{
		{"Tailfeathers", "some of its feathers"},
		{"Kebbity tuft", "some of its fur"},
		{"Swamp lizard claw", "one of its claws"},
		{"Larupia ear", "one of its ears"},
		{"Graahk horn spur", "its horn"},
		{"Large jerboa tail", "its tail"},
		{"Blue butterfly wing", "one of its wings"},
		{"Red chinchompa tooth", "one of its teeth"},
	}
	for _, c := range cases {
		if got := rumourPartPhrase(c.name); got != c.want {
			t.Errorf("rumourPartPhrase(%q): got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRumourAssignAndCheck(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour")
	setHunterLevel(p, 99)
	state := s.rumourStateOf(p)
	state["unlocked"] = true
	masters := s.rumourMasters()
	s.rumourAssign(p, 0, masters[0].npc)
	if rumourActiveIndex(state) != 0 {
		t.Fatalf("assign did not activate master 0 (active %d)", rumourActiveIndex(state))
	}
	a := rumourAssignment(state, 0)
	if a == nil {
		t.Fatal("assign left no assignment for master 0")
	}
	taskIdx := attrInt(a["task"])
	if taskIdx < 0 || taskIdx >= len(tables.RumourTasks) {
		t.Fatalf("assignment task index %d out of range", taskIdx)
	}
	row := tables.RumourTasks[taskIdx]
	if row.Level > 99 {
		t.Errorf("assigned task %q needs Hunter %d", row.Name, row.Level)
	}
	// The whistle check reports the current target without error.
	s.rumourCheckPlayer(p)
	// Handing in with no part found only reminds.
	s.rumourAssign(p, 0, masters[0].npc)
	if rumourAssignment(state, 0) == nil {
		t.Error("remind click cleared the assignment")
	}
}

func TestRumourSuccessDropsPartOnPity(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour2")
	setHunterLevel(p, 99)
	state := s.rumourStateOf(p)
	state["unlocked"] = true
	masters := s.rumourMasters()
	s.rumourAssign(p, 0, masters[0].npc)
	a := rumourAssignment(state, 0)
	if a == nil {
		t.Skip("no assignment was made; cannot test the part drop")
	}
	row := tables.RumourTasks[attrInt(a["task"])]
	// Force the pity threshold for the bird category.
	a["count"] = 40
	s.rumourSuccess(map[string]any{
		"player": p, "method": "bird", "npcId": row.NPC,
	})
	if row.Part > 0 && !p.Inventory().Contains(row.Part) {
		t.Errorf("pity success did not deliver part %d", row.Part)
	}
	if !attrBool(a["found"]) {
		t.Error("pity success did not mark the assignment found")
	}
}

func TestRumourSackRewards(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour3")
	for tier, rolls := range rumourSackRolls {
		rewards := s.rumourSackRewards(p, tier)
		if len(rewards) < rolls {
			t.Errorf("sack %s: got %d rewards, want at least %d rolls", tier, len(rewards), rolls)
		}
		for _, r := range rewards {
			if r.ID <= 0 || r.Amount <= 0 {
				t.Errorf("sack %s: bad reward %+v", tier, r)
			}
		}
	}
}

func TestRumourCompletedCount(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour4")
	s.rumourStateOf(p)["completed"] = 3
	req := map[string]any{"player": p}
	s.rumourCompletedCount(req)
	if attrInt(req["completed"]) != 3 {
		t.Errorf("completedCount: got %v, want 3", req["completed"])
	}
	// Phase 206: Cooking's typed request shape.
	typed := &struct {
		Player    *game.Player
		Completed int
	}{Player: p}
	s.rumourCompletedCount(typed)
	if typed.Completed != 3 {
		t.Errorf("typed completedCount: got %d, want 3", typed.Completed)
	}
}

func TestRumourOpenRejectsNonSack(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour5")
	ev := &plugins.PluginItemActionEvent{Player: p, ItemID: 1}
	if got := s.rumourOpen(ev); got {
		t.Error("rumourOpen accepted a non-sack item")
	}
}

func TestRumourEligibleQuestGates(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("rumour6")
	setHunterLevel(p, 99)
	p.Skills().SetCurrentLevel(game.SkillHerblore, 99, true)
	p.Skills().SetMaxLevel(game.SkillHerblore, 99)
	for _, row := range tables.RumourTasks {
		key := rumourTaskKey(row)
		if key == "HERBIBOAR" && s.rumourEligible(p, row) {
			t.Error("herbiboar task eligible without Bone Voyage")
		}
		if key == "SWAMP_LIZARD" && s.rumourEligible(p, row) {
			t.Error("swamp lizard task eligible without Priest in Peril")
		}
	}
	p.SetAttribute("quest.bone_voyage.stage", 2)
	p.SetAttribute("quest.priest_in_peril.stage", 2)
	for _, row := range tables.RumourTasks {
		key := rumourTaskKey(row)
		if (key == "HERBIBOAR" || key == "SWAMP_LIZARD") && !s.rumourEligible(p, row) {
			t.Errorf("%s task not eligible after its quest", key)
		}
	}
}
