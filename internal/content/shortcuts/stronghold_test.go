package shortcuts

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func doorClick(hub *plugins.Hub, p *game.Player, name string, at game.Location, face int) bool {
	return hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: game.NewGameObject(999001, at, 0, face, nil),
		Definition: fakeDef{999001, name, []string{"Open", "", "", "", ""}},
		ObjectID:   999001, ClickType: 1, Option: "Open", HasOption: true, Location: at,
	})
}

func TestStrongholdDoorQuestionAndPass(t *testing.T) {
	hub, tm := setup(t)
	registry := game.NewMultiChatboxPrompt(nil)
	hub.SetMultiChatboxPrompt(registry)
	// Partner door 2 tiles west along the passage axis (face 0 = west side).
	partner := game.NewGameObject(999002, loc(1898, 5243, 0), 0, 0, nil)
	SetObjectsAtTile(func(at game.Location) []plugins.GameObject {
		if at == partner.Location() {
			return []plugins.GameObject{partner}
		}
		return nil
	})
	SetObjectName(func(id int) string { return "Gate of War" })
	defer SetObjectsAtTile(nil)
	defer SetObjectName(nil)

	// Standing in the gap (door tile), leaving west... passage
	// from door tile goes across (west), away from partner at
	// 1898? Door at 1900, across=1899, partner 1898: distance
	// shrinks, so use partner east instead: rebuild.
	partner = game.NewGameObject(999002, loc(1902, 5243, 0), 0, 0, nil)
	p, s := playerAt(1900, 5243, 0)
	p.Session = &promptSession{fakeSession: s}
	if !doorClick(hub, p, "Gate of War", loc(1900, 5243, 0), 0) {
		t.Fatal("door not claimed")
	}
	// Advance past question line -> action shows prompt.
	p.GetDialogueManager().Advance()
	if _, options, ok := registry.GetPending(p); !ok || len(options) < 2 {
		t.Fatalf("pending prompt ok=%v options=%v", ok, options)
	}
	if !registry.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("answer pick not consumed")
	}
	// Response line, advance -> pass immediate to across tile.
	p.GetDialogueManager().Advance()
	if p.Location() != loc(1899, 5243, 0) {
		t.Fatalf("after answer loc = %v", p.Location())
	}
	tick(tm, 3)
	// Last-answered: same door again passes without question.
	p.SetLocation(loc(1900, 5243, 0))
	doorClick(hub, p, "Gate of War", loc(1900, 5243, 0), 0)
	tick(tm, 4)
	if p.Location() != loc(1899, 5243, 0) {
		t.Fatalf("re-pass loc = %v", p.Location())
	}
	if _, _, ok := registry.GetPending(p); ok {
		t.Fatal("prompt shown for last-answered door")
	}
}

type promptSession struct {
	*fakeSession
	chatboxID int
}

func (s *promptSession) SendChatboxInterface(groupID int, _ bool) { s.chatboxID = groupID }
func (s *promptSession) SendNpcHeadOnInterface(int, int)          {}
func (s *promptSession) SendPlayerHeadOnInterface(int)            {}
func (s *promptSession) SendInterfaceAnimation(int, int)          {}
func (s *promptSession) SendString(string, int)                   {}
func (s *promptSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (s *promptSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (s *promptSession) SendItemOnInterfaces(int, int, int)         {}
func (s *promptSession) SendInterfaceScript(int)                    {}
func (s *promptSession) IsChatboxInterface(groupID int) bool {
	return groupID == s.chatboxID
}
func (s *promptSession) WithChatboxOwner(_ any, present func()) { present() }
func (s *promptSession) SendJingle(int, int)                    {}

type stackableDefs struct{ game.ItemDefinitionSource }

func (stackableDefs) IsStackable(id int) bool { return id == coinsID || id == fragmentsID }

func TestStrongholdRewards(t *testing.T) {
	hub, _ := setup(t)
	p, s := playerAt(1914, 5222, 0)
	p.SetItemDefinitions(stackableDefs{})
	p.Session = &promptSession{fakeSession: s}
	if !click(hub, p, 20787, "Gift of Peace", "Open", loc(1914, 5222, 0)) {
		t.Fatal("gift not claimed")
	}
	p.GetDialogueManager().Advance() // action: claim + coins
	if got := p.Inventory().GetAmount(coinsID); got != 2000 {
		t.Fatalf("coins = %d", got)
	}
	if !sosClaimed(p, 0) {
		t.Fatal("floor 0 not claimed")
	}
	p.GetDialogueManager().Advance()
	// Second claim refused with statement, no more coins.
	click(hub, p, 20787, "Gift of Peace", "Open", loc(1914, 5222, 0))
	p.GetDialogueManager().Advance()
	if got := p.Inventory().GetAmount(coinsID); got != 2000 {
		t.Fatalf("coins after re-claim = %d", got)
	}
	// Box of Health restores stats.
	p.Skills().SetLevel(game.SkillAttack, 50)
	p.Skills().SetCurrentLevels(game.SkillAttack, 10)
	click(hub, p, 23708, "Box of Health", "Open", loc(2146, 5287, 0))
	p.GetDialogueManager().Advance()
	if p.Skills().CurrentLevel(game.SkillAttack) != 50 || p.Inventory().GetAmount(coinsID) != 7000 {
		t.Fatalf("box: atk=%d coins=%d", p.Skills().CurrentLevel(game.SkillAttack), p.Inventory().GetAmount(coinsID))
	}
	// Cradle boots claim via shared directly (menu sender absent).
	sh := &shared{}
	sh.sosClaimBoots(p, 3, 9006)
	if !p.Inventory().Contains(9006) || !sosClaimed(p, 3) {
		t.Fatal("boots not claimed")
	}
	sh.sosClaimBoots(p, 3, 9005) // repeatable
	if !p.Inventory().Contains(9005) {
		t.Fatal("repeat boots not claimed")
	}
}

func itemOnItem(hub *plugins.Hub, p *game.Player, a, b int) bool {
	inv := p.Inventory()
	return hub.EmitItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: a, UsedItemSlot: inv.GetSlotForItemID(a),
		UsedWithItemID: b, UsedWithItemSlot: inv.GetSlotForItemID(b),
	})
}

func TestSkullSceptreCombineChiselRecharge(t *testing.T) {
	hub, _ := setup(t)
	p, s := playerAt(3081, 3421, 0)
	p.Session = &promptSession{fakeSession: s}
	for _, id := range []int{9007, 9008, 9010, 9011} {
		p.Inventory().Adds(id, 1)
	}
	itemOnItem(hub, p, 9007, 9008)
	itemOnItem(hub, p, 9010, 9011)
	if !p.Inventory().Contains(9009) || !p.Inventory().Contains(9012) {
		t.Fatal("halves not combined")
	}
	itemOnItem(hub, p, 9009, 9012)
	if !p.Inventory().Contains(sceptreID) {
		t.Fatal("sceptre not combined")
	}
	sh := &shared{}
	if sh.sceptreCharges(p) != 10 {
		t.Fatalf("charges = %d, want 10", sh.sceptreCharges(p))
	}
	// Divine reports charges.
	hub.EmitItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: sceptreID, Option: "Divine", Slot: p.Inventory().GetSlotForItemID(sceptreID),
	})
	found := false
	for _, m := range s.messages {
		if m == "<col=7f00ff>Your Skull Sceptre has 10 charges left.</col>" {
			found = true
		}
	}
	if !found {
		t.Fatalf("divine msgs = %v", s.messages)
	}
	// Chisel whole sceptre: 3+5+3+3 = 14 fragments.
	p.Inventory().Adds(chiselID, 1)
	itemOnItem(hub, p, chiselID, sceptreID)
	if p.Inventory().Contains(sceptreID) || p.Inventory().GetAmount(fragmentsID) != 14 {
		t.Fatalf("chisel: fragments=%d", p.Inventory().GetAmount(fragmentsID))
	}
	// Imbue converts banked + carried; recharge with fragments.
	p.Inventory().Adds(sceptreID, 1)
	p.Bank(0).Adds(sceptreID, 1)
	sh.imbueSceptres(p)
	if !p.Inventory().Contains(sceptreImbuedID) || !p.Bank(0).Contains(sceptreImbuedID) {
		t.Fatal("imbue did not convert")
	}
	sh.setSceptreCharges(p, 5)
	itemOnItem(hub, p, fragmentsID, sceptreImbuedID)
	if sh.sceptreCharges(p) != 10 || p.Inventory().GetAmount(fragmentsID) != 9 {
		t.Fatalf("recharge: charges=%d fragments=%d", sh.sceptreCharges(p), p.Inventory().GetAmount(fragmentsID))
	}
	// Full: recharge refuses, consumes nothing.
	itemOnItem(hub, p, fragmentsID, sceptreImbuedID)
	if p.Inventory().GetAmount(fragmentsID) != 9 {
		t.Fatal("full recharge consumed fragments")
	}
}

type fakeNpcDef struct{ name string }

func (d fakeNpcDef) ID() int            { return 1 }
func (d fakeNpcDef) Name() string       { return d.name }
func (d fakeNpcDef) Actions() []string  { return nil }
func (d fakeNpcDef) Size() int          { return 1 }
func (d fakeNpcDef) IsAttackable() bool { return false }

func TestSolztunCondition(t *testing.T) {
	hub, _ := setup(t)
	_ = hub
	p, _ := playerAt(2358, 5215, 0)
	sh := &shared{}
	ev := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, Definition: fakeNpcDef{"Solztun"}},
		StepID:             "KfXhQ0",
	}
	if got := sh.solztunCondition(ev); got == nil || *got {
		t.Fatalf("no sceptre/boots = %v", got)
	}
	p.Inventory().Adds(sceptreID, 1)
	p.Inventory().Adds(9005, 1)
	if got := sh.solztunCondition(ev); got == nil || !*got {
		t.Fatalf("with sceptre+boots = %v", got)
	}
	ev.StepID = "unknown"
	if got := sh.solztunCondition(ev); got != nil {
		t.Fatalf("unknown step = %v, want nil", got)
	}
}
