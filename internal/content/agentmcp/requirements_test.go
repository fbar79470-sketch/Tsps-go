package agentmcp

import "testing"

type fakeReqState struct {
	skills  map[string]int
	items   map[int]int
	quests  map[string]bool
	varbits map[int]int
	varps   map[int]int
	unlocks map[string]bool
}

func (f *fakeReqState) SkillLevel(name string) (int, bool) {
	for k, v := range f.skills {
		if equalFold(k, name) {
			return v, true
		}
	}
	return 0, false
}
func (f *fakeReqState) ItemCount(id int) int        { return f.items[id] }
func (f *fakeReqState) QuestComplete(n string) bool { return f.quests[n] }
func (f *fakeReqState) Varbit(id int) int           { return f.varbits[id] }
func (f *fakeReqState) Varp(id int) int             { return f.varps[id] }
func (f *fakeReqState) Unlock(n string) bool        { return f.unlocks[n] }

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func TestUnmetRequirements(t *testing.T) {
	ix := &TransportIndex{ItemGroups: map[string][]int{"AXE": {1351, 1355}, "COINS": {995}}}
	st := &fakeReqState{
		skills:  map[string]int{"Agility": 40, "Strength": 10},
		items:   map[int]int{995: 100},
		quests:  map[string]bool{"Doric's Quest": true},
		varbits: map[int]int{538: 1},
		varps:   map[int]int{},
		unlocks: map[string]bool{},
	}

	// All met.
	tr := &Transport{Skills: "30 Agility", Items: "COINS=30", Quests: "Doric's Quest", Varbits: "538=1"}
	if got := ix.unmetRequirements(tr, st); len(got) != 0 {
		t.Fatalf("met transport reasons = %v, want none", got)
	}

	// Skill short + unknown skill.
	tr = &Transport{Skills: "50 Agility;99 Basketweaving"}
	got := ix.unmetRequirements(tr, st)
	if len(got) != 2 || got[0] != "50 Agility" || got[1] != "skill 99 Basketweaving (unknown here)" {
		t.Fatalf("skill reasons = %v", got)
	}

	// Items: & requires all groups; | any option; qty 0 = none held.
	tr = &Transport{Items: "AXE=1&MACHETE=1"}
	if got := ix.unmetRequirements(tr, st); len(got) != 2 {
		t.Fatalf("items reasons = %v, want 2 groups unmet", got)
	}
	tr = &Transport{Items: "AXE=1|COINS=50"}
	if got := ix.unmetRequirements(tr, st); len(got) != 0 {
		t.Fatalf("any-of items reasons = %v, want none (coins held)", got)
	}
	tr = &Transport{Items: "COINS=0"}
	if got := ix.unmetRequirements(tr, st); len(got) != 1 {
		t.Fatalf("none-held reasons = %v, want 1 (coins held)", got)
	}

	// UNLOCK_ options in items.
	tr = &Transport{Items: "UNLOCK_CANOE_AXE|AXE=1"}
	if got := ix.unmetRequirements(tr, st); len(got) != 1 {
		t.Fatalf("unlock reasons = %v, want 1", got)
	}
	st.unlocks["CANOE_AXE"] = true
	if got := ix.unmetRequirements(tr, st); len(got) != 0 {
		t.Fatalf("unlock-met reasons = %v, want none", got)
	}

	// Quest + varbit/varp operators; @ skipped.
	tr = &Transport{Quests: "Dragon Slayer", Varbits: "9653>709;571@4", Varps: "101&2"}
	got = ix.unmetRequirements(tr, st)
	want := []string{"quest Dragon Slayer", "varbit 9653>709 (is 0)", "varp 101&2 (is 0)"}
	if len(got) != len(want) {
		t.Fatalf("reasons = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reason %d = %q, want %q", i, got[i], want[i])
		}
	}
	st.varps[101] = 3
	tr = &Transport{Varps: "101&2"}
	if got := ix.unmetRequirements(tr, st); len(got) != 0 {
		t.Fatalf("bitwise varp reasons = %v, want none", got)
	}
}
