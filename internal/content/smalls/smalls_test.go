package smalls

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages  []string
	varbits   map[int]int
	chatboxID int
	iface     int
}

func (f *fakeSession) SendChatboxInterface(groupID int, _ bool)      { f.chatboxID = groupID }
func (f *fakeSession) SendNpcHeadOnInterface(int, int)               {}
func (f *fakeSession) SendPlayerHeadOnInterface(int)                 {}
func (f *fakeSession) SendInterfaceAnimation(int, int)               {}
func (f *fakeSession) SendString(string, int)                        {}
func (f *fakeSession) SendClientScript(int, ...game.ClientScriptArg) {}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int)    {}
func (f *fakeSession) SendItemOnInterfaces(int, int, int)            {}
func (f *fakeSession) SendInterfaceScript(int)                       {}
func (f *fakeSession) SendInterface(id int)                          { f.iface = id }
func (f *fakeSession) SendInterfaceRemoval()                         { f.chatboxID = 0; f.iface = 0 }
func (f *fakeSession) IsChatboxInterface(groupID int) bool           { return groupID == f.chatboxID }
func (f *fakeSession) WithChatboxOwner(_ any, present func())        { present() }
func (f *fakeSession) SendPacket([]byte)                             {}
func (f *fakeSession) SendVarbit(id, v int)                          { f.varbits[id] = v }
func (f *fakeSession) GetVarbit(id int) int                          { return f.varbits[id] }
func (f *fakeSession) SendRunEnergy(int, bool, int, int)             {}
func (f *fakeSession) SendDestination(int, int)                      {}
func (f *fakeSession) SendVarp(int, int)                             {}
func (f *fakeSession) FlushTick(int64) error                         { return nil }
func (f *fakeSession) Close(int, string)                             {}
func (f *fakeSession) IsOpen() bool                                  { return true }
func (f *fakeSession) SendGameMessage(m string)                      { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(int, string, string)      {}
func (f *fakeSession) SendSoundEffect(int, int, int, int)            {}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type fakeItemDefs struct{ names map[int]string }

func (f fakeItemDefs) IsStackable(id int) bool   { return id == 995 }
func (f fakeItemDefs) IsNoted(int) bool          { return false }
func (f fakeItemDefs) WeightGrams(int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (f fakeItemDefs) Requirements(int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(int) int { return 0 }
func (f fakeItemDefs) IsTradeable(int) bool      { return false }
func (f fakeItemDefs) IsSellable(int) bool       { return false }
func (f fakeItemDefs) IsDropable(int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int         { return id }
func (f fakeItemDefs) PlaceholderID(int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string    { return f.names[id] }
func (f fakeItemDefs) IsMembersItem(int) bool    { return false }

func testPlayer(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc)
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{names: map[int]string{
		526: "Bones", 8921: "Black mask", 11784: "Black mask (i)",
		11864: "Slayer helmet", 11865: "Slayer helmet (i)",
	}})
	fs := &fakeSession{varbits: map[int]int{}}
	p.Session = fs
	return p, fs
}

func give(p *game.Player, id, amount int) { p.Inventory().Adds(id, amount) }

func itemOnItem(p *game.Player, used, with int) *plugins.PluginItemOnItemEvent {
	return &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: used, UsedItemSlot: findSlot(p, used),
		UsedWithItemID: with, UsedWithItemSlot: findSlot(p, with),
	}
}

func TestLightTorchAndCandleLantern(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 3200})
	give(p, tinderboxID, 1)
	give(p, 596, 1)
	e := itemOnItem(p, tinderboxID, 596)
	instance.lightWithTinderbox(e)
	if !e.Handled || p.Inventory().GetAmount(594) != 1 || !fs.has("You light your torch.") {
		t.Fatalf("torch not lit: handled=%v lit=%d msgs=%v", e.Handled, p.Inventory().GetAmount(594), fs.messages)
	}
	give(p, emptyCandleLanternID, 1)
	give(p, 36, 1)
	instance.lightWithTinderbox(itemOnItem(p, emptyCandleLanternID, 36))
	if p.Inventory().GetAmount(4529) != 1 || p.Inventory().GetAmount(36) != 0 {
		t.Fatalf("candle lantern not assembled")
	}
}

func TestOilLightNeedsFillAndLevel(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 3200})
	give(p, tinderboxID, 1)
	give(p, 4525, 1)
	instance.lightWithTinderbox(itemOnItem(p, tinderboxID, 4525))
	if !fs.has("fill the lantern with lamp oil") {
		t.Fatalf("expected fill message, got %v", fs.messages)
	}
	give(p, 4522, 1)
	instance.lightWithTinderbox(itemOnItem(p, tinderboxID, 4522))
	if !fs.has("12 Firemaking") {
		t.Fatalf("expected level message, got %v", fs.messages)
	}
}

func TestDarknessTicks(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 9560})
	for i := 0; i < 15; i++ {
		instance.darknessProcess(p)
	}
	if !fs.has("tiny insects skittering") {
		t.Fatalf("no warning: %v", fs.messages)
	}
	give(p, 594, 1)
	instance.darknessProcess(p)
	if p.GetAttribute(darknessTicksAttr) != nil {
		t.Fatalf("timer not cleared with light")
	}
}

func TestTanning(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3274, Y: 3191})
	give(p, 1739, 3)
	give(p, coinsID, 10)
	instance.openTanning(p, nil, nil)
	ctx := instance.tanning[p]
	if ctx == nil {
		t.Fatal("no tanning context")
	}
	if n := instance.tan(p, 0, 5, ctx); n != 3 || p.Inventory().GetAmount(1741) != 3 ||
		p.Inventory().GetAmount(coinsID) != 7 {
		t.Fatalf("tan = %d leather=%d coins=%d", n, p.Inventory().GetAmount(1741), p.Inventory().GetAmount(coinsID))
	}
	// Sbott prices.
	give(p, 1739, 1)
	instance.openTanning(p, nil, sbottPrices)
	// 7 coins left; Sbott charges 2 for soft leather.
	if n := instance.tan(p, 0, 1, instance.tanning[p]); n != 1 ||
		p.Inventory().GetAmount(coinsID) != 5 {
		t.Fatalf("sbott tan = %d coins=%d", n, p.Inventory().GetAmount(coinsID))
	}
}

func TestGatePayToll(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3267, Y: 3227})
	gate := game.Location{X: 3268, Y: 3227}
	instance.payAndCross(p, gate, true)
	if !fs.has("enough coins") {
		t.Fatalf("expected refusal %v", fs.messages)
	}
	give(p, coinsID, 15)
	instance.payAndCross(p, gate, true)
	if p.Inventory().GetAmount(coinsID) != 5 || !fs.has("You pay the guard.") {
		t.Fatalf("toll not paid coins=%d msgs=%v", p.Inventory().GetAmount(coinsID), fs.messages)
	}
}

func TestFeedDogDiaryEmit(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3200, Y: 3400})
	give(p, 526, 1)
	var emitted []string
	orig := instance.emit
	instance.emit = func(name string, payload any) { emitted = append(emitted, name) }
	defer func() { instance.emit = orig }()
	npc := game.NewNPC(2790, game.Location{X: 3201, Y: 3400})
	npc.SetRegistered(true)
	e := &plugins.PluginItemOnNpcEvent{Player: p, Target: npc, DefinitionName: "Stray dog",
		ItemID: 526, Slot: findSlot(p, 526)}
	instance.feedDog(e)
	if !e.Handled || p.Inventory().GetAmount(526) != 0 {
		t.Fatal("dog not fed")
	}
	found := false
	for _, name := range emitted {
		if name == "diary:task" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diary:task not emitted: %v", emitted)
	}
}

func TestTentacleChargesAndCheck(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 3200})
	weapon := game.NewItem(abyssalTentacleID, 1)
	setTentacleCharges(&weapon, 3)
	p.Equipment().SetItem(game.WeaponSlot, weapon)
	target := game.NewNPC(1, game.Location{X: 3201, Y: 3200})
	_ = p.GetCombat() // bind combatant identity for AsPlayer
	instance.tentacleHitDamage(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, CombatType: plugins.CombatTypeMelee})
	if got := tentacleCharges(p.Equipment().ItemAt(game.WeaponSlot)); got != 2 {
		t.Fatalf("charges = %d, want 2", got)
	}
	checkTentacle(&plugins.PluginItemActionEvent{Player: p, ItemID: abyssalTentacleID, Slot: -1})
	if !fs.has("2 more attacks") {
		t.Fatalf("check message missing: %v", fs.messages)
	}
}

func TestSlayerHelmAssembleImbueDisassemble(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	p.Skills().SetLevel(game.SkillCrafting, 55)
	p.SetAttribute("slayer_helm_unlocked", true)
	for _, id := range append([]int{blackMaskID}, slayerParts...) {
		give(p, id, 1)
	}
	e := itemOnItem(p, blackMaskID, slayerParts[0])
	instance.assembleHelm(e)
	if p.Inventory().GetAmount(slayerHelmetID) != 1 {
		t.Fatalf("helm not assembled")
	}
	give(p, 26706, 1)
	instance.imbueHelm(itemOnItem(p, 26706, slayerHelmetID))
	if p.Inventory().GetAmount(slayerHelmetIID) != 1 {
		t.Fatalf("helm not imbued")
	}
	instance.disassembleHelm(&plugins.PluginItemActionEvent{Player: p, ItemID: slayerHelmetIID})
	if p.Inventory().GetAmount(blackMaskID) != 1 || p.Inventory().GetAmount(slayerParts[0]) != 1 {
		t.Fatalf("disassemble failed")
	}
}

func TestFaceguardAttach(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	give(p, helmNeitiznotID, 1)
	give(p, basiliskJawID, 1)
	e := itemOnItem(p, basiliskJawID, helmNeitiznotID)
	instance.combineFaceguard(e)
	if p.Inventory().GetAmount(faceguardID) != 0 {
		t.Fatal("attached without story")
	}
	p.SetAttribute(storyAttribute, true)
	instance.attachFaceguard(p)
	if p.Inventory().GetAmount(faceguardID) != 1 {
		t.Fatal("faceguard not attached")
	}
}

func TestSplitbarkAndHighwaymanCosts(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3100, Y: 3150})
	give(p, barkID, 1)
	give(p, fineClothID, 1)
	give(p, coinsID, 1000)
	instance.makeSplitbark(p, splitbarkPieces[3])
	if p.Inventory().GetAmount(3391) != 1 || p.Inventory().GetAmount(coinsID) != 0 {
		t.Fatal("splitbark gauntlets not made")
	}
}

func TestGertrudeGates(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 3400})
	if instance.canChooseKitten(p) {
		t.Fatal("kitten allowed without quest")
	}
	if !fs.has("Gertrude's Cat first") {
		t.Fatalf("gate message missing %v", fs.messages)
	}
}

// TestFeedVarlamoreDog: Chiribaya feeds like the other
// Varlamore dogs — one joined message, stray-dogs:fed.
func TestFeedVarlamoreDog(t *testing.T) {
	p, fs := testPlayer(game.Location{X: 3200, Y: 3400})
	give(p, 526, 1)
	var emitted []string
	orig := instance.emit
	instance.emit = func(name string, payload any) { emitted = append(emitted, name) }
	defer func() { instance.emit = orig }()
	npc := game.NewNPC(1, game.Location{X: 3201, Y: 3400})
	npc.SetRegistered(true)
	e := &plugins.PluginItemOnNpcEvent{Player: p, Target: npc, DefinitionName: "Chiribaya",
		ItemID: 526, Slot: findSlot(p, 526)}
	instance.feedDog(e)
	if !e.Handled || p.Inventory().GetAmount(526) != 0 {
		t.Fatal("Chiribaya not fed")
	}
	if !fs.has("You give the dog some nice bones.<br>It happily gnaws on them.") {
		t.Fatalf("joined feed message missing: %v", fs.messages)
	}
	found := false
	for _, name := range emitted {
		if name == "stray-dogs:fed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stray-dogs:fed not emitted: %v", emitted)
	}
}

// TestGertrudeQuickBuy: without the ring, Kitten sells a
// random kitten for 100 coins; a normal cat already held
// blocks the sale.
func TestGertrudeQuickBuy(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3200, Y: 3400})
	give(p, coinsID, 250)
	origEmit, origRand := instance.emit, instance.rand
	instance.emit = func(name string, payload any) {
		if q, ok := payload.(*game.QuestStateRequest); ok {
			q.Complete = true
		}
	}
	instance.rand = func() float64 { return 0 }
	defer func() { instance.emit, instance.rand = origEmit, origRand }()
	if !instance.gertrudeKitten(p) {
		t.Fatal("quick buy not handled")
	}
	if p.Inventory().GetAmount(coinsID) != 150 || p.Inventory().GetAmount(kittenIDs[0]) != 1 {
		t.Fatalf("coins=%d kitten=%d", p.Inventory().GetAmount(coinsID),
			p.Inventory().GetAmount(kittenIDs[0]))
	}
	// Still raising that kitten: no second sale.
	instance.gertrudeKitten(p)
	if p.Inventory().GetAmount(coinsID) != 150 {
		t.Fatal("sold a second kitten while raising one")
	}
	// A normal cat counts as still raising too.
	p2, _ := testPlayer(game.Location{X: 3200, Y: 3400})
	give(p2, coinsID, 100)
	give(p2, 1561, 1) // Pet cat
	if !instance.raisingKitten(p2) {
		t.Fatal("normal cat not counted as raising")
	}
	instance.gertrudeKitten(p2)
	if p2.Inventory().GetAmount(coinsID) != 100 {
		t.Fatal("sold a kitten to a normal-cat owner")
	}
}

// TestTanningCloseButton: component 90 closes the
// interface; 91 is its hover layer and does not.
func TestTanningCloseButton(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3274, Y: 3191})
	instance.openTanning(p, nil, nil)
	hover := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (tanningGroup << 16) | 91}
	if instance.tanningClick(hover) || instance.tanning[p] == nil {
		t.Fatal("hover layer closed the tanning interface")
	}
	close := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: tanningCloseButton}
	if !instance.tanningClick(close) || instance.tanning[p] != nil {
		t.Fatal("close button did not close the tanning interface")
	}
}
