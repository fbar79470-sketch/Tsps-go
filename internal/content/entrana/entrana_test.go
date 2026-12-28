package entrana

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeDefs struct {
	names   map[int]string
	slots   map[int]int
	noted   map[int]bool
	bonuses map[int][]float64
}

func (f fakeDefs) IsStackable(id int) bool { return false }
func (f fakeDefs) IsNoted(id int) bool     { return f.noted[id] }
func (f fakeDefs) WeightGrams(id int) int  { return 0 }
func (f fakeDefs) EquipmentSlot(id int) int {
	if slot, ok := f.slots[id]; ok {
		return slot
	}
	return -1
}
func (f fakeDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeDefs) Requirements(id int) []int    { return nil }
func (f fakeDefs) CombatRequirement(id int) int { return 0 }
func (f fakeDefs) IsTradeable(id int) bool      { return false }
func (f fakeDefs) IsSellable(id int) bool       { return false }
func (f fakeDefs) IsDropable(id int) bool       { return false }
func (f fakeDefs) UnNote(id int) int            { return id }
func (f fakeDefs) PlaceholderID(id int) int     { return -1 }
func (f fakeDefs) ItemName(id int) string       { return f.names[id] }
func (f fakeDefs) ItemBonuses(id int) []float64 { return f.bonuses[id] }

func newEntranaPlayer() (*game.Player, *entrana) {
	p := game.NewPlayer("entrana", game.Location{X: 3048, Y: 3231, Z: 0})
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeDefs{
		names: map[int]string{
			1: "Bronze axe", 2: "Black robe", 3: "Dragon impling jar",
			4: "Extra supply crate", 5: "Saradomin banner",
			6: "Amulet of glory", 7: "Looting bag", 8: "Coins",
			9: "Team-17 cape", 10: "Bronze sword",
		},
		slots:   map[int]int{1: 3, 6: 2, 10: 3},
		noted:   map[int]bool{10: true},
		bonuses: map[int][]float64{1: {0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	})
	return p, &entrana{boarded: make(map[*game.Player]bool)}
}

func TestEntranaSearch(t *testing.T) {
	p, e := newEntranaPlayer()
	if allowed, _ := e.admission(p); !allowed {
		t.Fatal("empty inventory refused")
	}
	p.Inventory().Adds(2, 1) // black robe: allowed name
	p.Inventory().Adds(6, 1) // amulet slot exception
	p.Inventory().Adds(9, 1) // team cape exception
	p.Inventory().Adds(10, 1)
	// noted sword exempt
	p.Inventory().Adds(8, 100)
	if allowed, reason := e.admission(p); !allowed {
		t.Fatalf("allowed loadout refused: %s", reason)
	}
	p.Inventory().Adds(1, 1) // bronze axe: forbidden id? no, bonus-less weapon slot
	// Axe has no bonuses in fixture and no forbidden name:
	// upstream admits it on bonus check alone; give it a
	// bonus to model the real cache.
	if allowed, _ := e.admission(p); !allowed {
		t.Fatal("bonus-less fixture axe should pass the bonus check")
	}
}

func TestEntranaRefusals(t *testing.T) {
	cases := []struct {
		item   int
		reason string
	}{
		{3, "jar"},
		{4, "supply"},
		{5, "saradomin"},
		{7, "gear"}, // uninspectable looting bag
		{6821, "gear"},
	}
	for _, tc := range cases {
		p, e := newEntranaPlayer()
		p.Inventory().Adds(tc.item, 1)
		allowed, reason := e.admission(p)
		if allowed || reason != tc.reason {
			t.Fatalf("item %d: allowed %v reason %q, want %q",
				tc.item, allowed, reason, tc.reason)
		}
	}
	// Bonus-carrying gear refused as gear.
	p, e := newEntranaPlayer()
	defs := p.ItemDefinitions().(fakeDefs)
	defs.bonuses[1] = []float64{1}
	p.SetItemDefinitions(defs)
	p.Inventory().Adds(1, 1)
	if allowed, reason := e.admission(p); allowed || reason != "gear" {
		t.Fatalf("bonus axe: allowed %v reason %q", allowed, reason)
	}
}

func TestEntranaBoardReturn(t *testing.T) {
	p, e := newEntranaPlayer()
	if got := e.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 1165}); got == nil ||
		got.Page != page || got.Variant != "standard-dialogue-port-sarim" {
		t.Fatalf("port variant = %+v", got)
	}
	board := &game.NpcDialogueActionEvent{Player: p, NPCID: 1165, StepID: boardAction}
	e.dialogueAction(board)
	if !board.Handled || p.Location() != (game.Location{X: 2834, Y: 3331, Z: 1}) {
		t.Fatalf("board: handled %v at %v", board.Handled, p.Location())
	}
	// Search condition now answers boarded.
	answer := e.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 1165},
		StepID:             searchStep, HasStepID: true,
	})
	if answer == nil || *answer {
		t.Fatal("search condition should be false once boarded")
	}
	ret := &game.NpcDialogueActionEvent{Player: p, NPCID: 1168, StepID: returnAction}
	e.dialogueAction(ret)
	if !ret.Handled || p.Location() != (game.Location{X: 3048, Y: 3231, Z: 1}) {
		t.Fatalf("return: handled %v at %v", ret.Handled, p.Location())
	}
	// Forbidden loadout cannot board.
	p.Inventory().Adds(3, 1)
	board = &game.NpcDialogueActionEvent{Player: p, NPCID: 1166, StepID: boardAction}
	e.dialogueAction(board)
	if !board.End || p.Location().X == 2834 {
		t.Fatal("jar loadout boarded")
	}
}
