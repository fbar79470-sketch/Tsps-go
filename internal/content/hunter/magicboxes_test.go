package hunter

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

// MagicBoxes tests: the refusals, the TeleBlock gate, the
// release and the Bank-form resolution.

func TestMagicBoxFormResolution(t *testing.T) {
	tables, defs := loadTablesWarmed(t)
	group, ok, err := defs.GetInterfaceId("bank_deposit_imp")
	if err != nil {
		t.Fatalf("GetInterfaceId: %v", err)
	}
	if !ok {
		t.Logf("bank_deposit_imp does not resolve from the cache — form button unregistered (fail closed)")
		return
	}
	if group != magicBoxFormInterface {
		t.Errorf("bank_deposit_imp group: got %d, want %d", group, magicBoxFormInterface)
	}
	_ = tables
}

func TestMagicBoxIsAndHeld(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	if !s.magicBoxIs(s.resolveItemID("IMP_IN_A_BOX_2_")) || !s.magicBoxIs(s.resolveItemID("IMP_IN_A_BOX_1_")) {
		t.Errorf("isBox: imp-in-a-box ids not recognised")
	}
	if s.magicBoxIs(s.resolveItemID("MAGIC_BOX")) {
		t.Errorf("isBox: magic box recognised as imp-in-a-box")
	}
	p := newTestPlayer("Box")
	if got := s.magicBoxHeld(p); got != -1 {
		t.Errorf("heldBox empty: got %d, want -1", got)
	}
	p.Inventory().Adds(s.resolveItemID("IMP_IN_A_BOX_1_"), 1)
	if got := s.magicBoxHeld(p); got != s.resolveItemID("IMP_IN_A_BOX_1_") {
		t.Errorf("heldBox: got %d, want imp-in-a-box(1)", got)
	}
}

func TestMagicBoxRefuses(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Refuse")
	// The magic box itself, the imp boxes, the named refusals
	// and the id-ambiguous refusals are all refused.
	for _, id := range []int{
		s.resolveItemID("MAGIC_BOX"),
		s.resolveItemID("IMP_IN_A_BOX_2_"),
		s.resolveItemID("LOOTING_BAG"),
		s.resolveItemID("STICK"),
		s.resolveItemID("UNHOLY_SYMBOL_3"),
		s.resolveItemID("LAMP"),
	} {
		if id <= 0 {
			t.Fatalf("refusal test item unresolved: %d", id)
		}
		if !s.magicBoxRefuses(p, id) {
			t.Errorf("refuses(%d %q): got false, want true", id, s.tables.itemName(id))
		}
	}
	// An ordinary item is not refused.
	if s.magicBoxRefuses(p, s.resolveItemID("BONES")) {
		t.Errorf("refuses(bones): got true, want false")
	}
}

func TestMagicBoxBlockedTeleblock(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Teleblocked")
	if s.magicBoxBlocked(p) {
		t.Errorf("blocked without teleblock: got true, want false")
	}
	p.SetAttribute("tele-block:until", int64(1<<40))
	if !s.magicBoxBlocked(p) {
		t.Errorf("blocked with teleblock: got false, want true")
	}
}

func TestMagicBoxRelease(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Release")
	box := s.resolveItemID("IMP_IN_A_BOX_2_")
	p.Inventory().Adds(box, 1)
	if !s.magicBoxRelease(&plugins.PluginItemActionEvent{Player: p, ItemID: box}) {
		t.Fatalf("release: got false, want true")
	}
	if p.Inventory().Contains(box) {
		t.Errorf("release left the box behind")
	}
	if !p.Inventory().Contains(s.resolveItemID("MAGIC_BOX")) {
		t.Errorf("release did not return a magic box")
	}
	if s.magicBoxRelease(&plugins.PluginItemActionEvent{Player: p, ItemID: s.resolveItemID("BONES")}) {
		t.Errorf("release of a non-box: got true, want false")
	}
}

func TestMagicBoxBankSlot(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Bank")
	// No box held: nothing banks.
	if s.magicBoxBankSlot(p, 0) {
		t.Errorf("bankSlot without a box: got true, want false")
	}
	// A box plus a refused item: nothing banks.
	p.Inventory().Adds(s.resolveItemID("IMP_IN_A_BOX_2_"), 1)
	p.Inventory().Adds(s.resolveItemID("LOOTING_BAG"), 1)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == s.resolveItemID("LOOTING_BAG") {
			slot = i
			break
		}
	}
	if slot < 0 {
		t.Fatalf("looting bag not in inventory")
	}
	if s.magicBoxBankSlot(p, slot) {
		t.Errorf("bankSlot refused item: got true, want false")
	}
	if !p.Inventory().Contains(s.resolveItemID("IMP_IN_A_BOX_2_")) {
		t.Errorf("refused bankSlot consumed the box")
	}
	// A box plus bones: one bone banks (TS deposits the
	// slot's amount — one, for non-stackable bones) and the
	// box steps down to imp-in-a-box(1).
	p2 := catchingPlayer("Bank2")
	p2.Inventory().Adds(s.resolveItemID("IMP_IN_A_BOX_2_"), 1)
	p2.Inventory().Adds(s.resolveItemID("BONES"), 5)
	boneSlot := -1
	for i, item := range p2.Inventory().Items() {
		if item.ID() == s.resolveItemID("BONES") {
			boneSlot = i
			break
		}
	}
	if !s.magicBoxBankSlot(p2, boneSlot) {
		t.Fatalf("bankSlot bones: got false, want true")
	}
	if got := p2.Inventory().GetAmount(s.resolveItemID("BONES")); got != 4 {
		t.Errorf("bankSlot banked the wrong count: %d bones left, want 4", got)
	}
	if !p2.Inventory().Contains(s.resolveItemID("IMP_IN_A_BOX_1_")) {
		t.Errorf("bankSlot did not step the box down to (1)")
	}
	if p2.Inventory().Contains(s.resolveItemID("IMP_IN_A_BOX_2_")) {
		t.Errorf("bankSlot left the (2) box behind")
	}
}

func TestMagicBoxUse(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Use")
	p.Inventory().Adds(s.resolveItemID("IMP_IN_A_BOX_2_"), 1)
	p.Inventory().Adds(s.resolveItemID("BONES"), 3)
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: s.resolveItemID("IMP_IN_A_BOX_2_"),
		UsedWithItemID: s.resolveItemID("BONES"),
	}
	if !s.magicBoxUse(event) {
		t.Fatalf("use: got false, want true")
	}
	if !event.Handled {
		t.Errorf("use: event not handled")
	}
	// One bone banks per use (the slot's amount, as TS).
	if got := p.Inventory().GetAmount(s.resolveItemID("BONES")); got != 2 {
		t.Errorf("use banked the wrong count: %d bones left, want 2", got)
	}
	// No box in the pair: not claimed.
	event2 := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: s.resolveItemID("BONES"),
		UsedWithItemID: s.resolveItemID("COINS"),
	}
	if s.magicBoxUse(event2) {
		t.Errorf("use without a box: got true, want false")
	}
}

func TestMagicBoxExplain(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("Explain")
	if !s.magicBoxExplain(&plugins.PluginItemActionEvent{Player: p, ItemID: s.resolveItemID("IMP_IN_A_BOX_2_")}) {
		t.Errorf("explain: got false, want true")
	}
}
