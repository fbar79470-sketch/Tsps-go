package sawmill

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	typed    []string
	menu     *game.CreationMenu
}

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.typed = append(f.typed, m)
}
func (f *fakeSession) SendCreationMenu(menu *game.CreationMenu, _ func(int) string, _ int, _ bool) {
	f.menu = menu
}
func (f *fakeSession) CloseCreationMenu() {}

func setup(t *testing.T) (*plugins.Hub, *game.TaskManager, *[]map[string]any) {
	t.Helper()
	tm := game.NewTaskManager()
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(tm)
	hub.Load()
	if len(hub.Loaded()) != 1 {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	diary := &[]map[string]any{}
	// Capture diary emits by replacing the instance emit.
	orig := instance.emit
	instance.emit = func(name string, payload any) {
		if name == "diary:task" {
			if m, ok := payload.(map[string]any); ok {
				*diary = append(*diary, m)
			}
		}
		if orig != nil {
			orig(name, payload)
		}
	}
	t.Cleanup(func() { instance.emit = orig })
	return hub, tm, diary
}

type fakeItemDefs struct{ stackable map[int]bool }

func (f fakeItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f fakeItemDefs) IsNoted(id int) bool          { return false }
func (f fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeItemDefs) Requirements(id int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool      { return false }
func (f fakeItemDefs) IsSellable(id int) bool       { return false }
func (f fakeItemDefs) IsDropable(id int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int            { return id }
func (f fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string       { return "" }
func (f fakeItemDefs) IsMembersItem(id int) bool    { return false }

func player() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3302, Y: 3491})
	stackable := map[int]bool{coinsID: true, voucherID: true}
	for _, row := range planks {
		if row.coupon != 0 {
			stackable[row.coupon] = true
		}
	}
	p.SetItemDefinitions(fakeItemDefs{stackable: stackable})
	s := &fakeSession{}
	p.Session = s
	return p, s
}

func give(p *game.Player, id, amount int) { p.Inventory().Adds(id, amount) }

func TestConvertCoinsAndDiary(t *testing.T) {
	_, _, diary := setup(t)
	p, _ := player()
	give(p, 1511, 3)
	give(p, coinsID, 250)
	if made := instance.convert(p, 1, rowForLog(1511), 3); made != 2 {
		t.Fatalf("made = %d, want 2 (coins run out)", made)
	}
	if p.Inventory().GetAmount(960) != 2 || p.Inventory().GetAmount(1511) != 1 ||
		p.Inventory().GetAmount(coinsID) != 50 {
		t.Fatalf("inv planks/logs/coins = %d/%d/%d",
			p.Inventory().GetAmount(960), p.Inventory().GetAmount(1511), p.Inventory().GetAmount(coinsID))
	}
	if len(*diary) != 1 || (*diary)[0]["task"] != "make-a-normal-plank-at-the-sawmill" {
		t.Fatalf("diary = %v", *diary)
	}
	if dm := p.GetDialogueManager(); dm == nil || !dm.IsActive() {
		t.Fatal("no-coins dialogue not started")
	}
}

func TestConvertNoLogs(t *testing.T) {
	setup(t)
	p, _ := player()
	if made := instance.convert(p, 1, rowForLog(1511), 1); made != 0 {
		t.Fatalf("made = %d", made)
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("no-logs dialogue not started")
	}
}

func TestCouponBeforeVoucher(t *testing.T) {
	setup(t)
	p, s := player()
	give(p, 6332, 2)
	give(p, 34070, 1) // mahogany coupon
	give(p, voucherID, 1)
	give(p, coinsID, 1500)
	if made := instance.convert(p, 1, rowForLog(6332), 2); made != 3 {
		t.Fatalf("made = %d, want 3 (coupon 1 + voucher double)", made)
	}
	if p.Inventory().GetAmount(8782) != 3 || p.Inventory().GetAmount(voucherID) != 0 ||
		p.Inventory().GetAmount(34070) != 0 || p.Inventory().GetAmount(coinsID) != 0 {
		t.Fatal("coupon/voucher/coins wrong")
	}
	if len(s.typed) != 1 || !strings.Contains(s.typed[0], "redeem 1 sawmill coupons") {
		t.Fatalf("typed = %v", s.typed)
	}
}

func TestMahoganyDiary20(t *testing.T) {
	_, _, diary := setup(t)
	p, _ := player()
	give(p, 6332, 20)
	give(p, coinsID, 20*1500)
	if made := instance.convert(p, 1, rowForLog(6332), 20); made != 20 {
		t.Fatalf("made = %d", made)
	}
	if len(*diary) != 1 || (*diary)[0]["task"] != "make-20-mahogany-planks-in-one-go" {
		t.Fatalf("diary = %v", *diary)
	}
}

func TestMenuAndLastAmount(t *testing.T) {
	setup(t)
	p, s := player()
	give(p, 1511, 5)
	give(p, coinsID, 10000)
	instance.openPlankMenu(p, 1)
	if s.menu == nil {
		t.Fatal("menu not sent")
	}
	if s.menu.Title() != menuTitle || s.menu.EffectiveMaxAmount() != 5 ||
		s.menu.EffectiveLastAmount() != 5 {
		t.Fatalf("menu title/max/last = %q/%d/%d", s.menu.Title(),
			s.menu.EffectiveMaxAmount(), s.menu.EffectiveLastAmount())
	}
	labels := s.menu.Options().Labels
	if labels[0] != "Wood - 100gp" || labels[6] != "Rosewood - 7,500gp" {
		t.Fatalf("labels = %v", labels)
	}
	s.menu.Execute(1511, 2)
	if p.Inventory().GetAmount(960) != 2 {
		t.Fatal("menu execute did not convert")
	}
	if v, ok := attributeInt(p.GetAttribute(lastAmountAttribute)); !ok || v != 2 {
		t.Fatalf("last amount = %v", p.GetAttribute(lastAmountAttribute))
	}
	instance.openPlankMenu(p, 1)
	if s.menu.EffectiveLastAmount() != 2 {
		t.Fatalf("remembered last = %d", s.menu.EffectiveLastAmount())
	}
}

func TestUseLogOnOperator(t *testing.T) {
	setup(t)
	p, _ := player()
	give(p, 1521, 1)
	give(p, coinsID, 250)
	e := &plugins.PluginItemOnNpcEvent{
		Player: p, DefinitionName: "Sawmill Operator", NpcID: 1, ItemID: 1521,
	}
	instance.useLogOnOperator(e)
	if !e.Handled || p.Inventory().GetAmount(8778) != 1 {
		t.Fatal("log-on-operator did not convert")
	}
	e2 := &plugins.PluginItemOnNpcEvent{
		Player: p, DefinitionName: "Banker", NpcID: 1, ItemID: 1521,
	}
	instance.useLogOnOperator(e2)
	if e2.Handled {
		t.Fatal("non-operator claimed")
	}
}

func TestSawdustDedup(t *testing.T) {
	setup(t)
	var registered []*game.ItemOnGround
	SetRegisterGroundItem(func(it *game.ItemOnGround) { registered = append(registered, it) })
	SetGetGroundItem(func(_ string, id int, loc game.Location) *game.ItemOnGround {
		for _, it := range registered {
			if it.ItemID == id && it.Position == loc {
				return it
			}
		}
		return nil
	})
	t.Cleanup(func() { SetRegisterGroundItem(nil); SetGetGroundItem(nil) })
	p, _ := player()
	give(p, 1511, 2)
	give(p, coinsID, 10000)
	instance.convert(p, 1, rowForLog(1511), 1)
	instance.convert(p, 1, rowForLog(1511), 1)
	if len(registered) != 1 || registered[0].ItemID != sawdustID ||
		registered[0].EffectiveDespawnDelay() != sawdustLifetime {
		t.Fatalf("sawdust = %v", registered)
	}
}

func TestPlankMakingDeferred(t *testing.T) {
	_, tm, _ := setup(t)
	p, s := player()
	p.SetRegistered(true)
	give(p, 1511, 1)
	event := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 1, DefinitionName: "Sawmill operator",
		Action: "open_interface", Target: "Plank-making",
	}
	instance.plankMaking(event)
	if !event.Handled || !event.End {
		t.Fatal("plankMaking not handled/ended")
	}
	if s.menu != nil {
		t.Fatal("menu opened same tick")
	}
	tm.Process(1)
	if s.menu == nil {
		t.Fatal("menu not opened next tick")
	}
}
