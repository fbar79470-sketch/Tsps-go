package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	typed    []string
	varbits  map[int]int
}

func (f *fakeSession) SendChatboxInterface(int, bool)  {}
func (f *fakeSession) SendNpcHeadOnInterface(int, int) {}
func (f *fakeSession) SendPlayerHeadOnInterface(int)   {}
func (f *fakeSession) SendInterfaceAnimation(int, int) {}
func (f *fakeSession) SendString(string, int)          {}
func (f *fakeSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *fakeSession) SendItemOnInterfaces(int, int, int)         {}
func (f *fakeSession) SendInterfaceScript(int)                    {}
func (f *fakeSession) SendInterface(int)                          {}
func (f *fakeSession) SendInterfaceRemoval()                      {}
func (f *fakeSession) IsChatboxInterface(int) bool                { return false }
func (f *fakeSession) WithChatboxOwner(_ any, present func())     { present() }
func (f *fakeSession) SendPacket([]byte)                          {}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) GetVarbit(id int) int              { return f.varbits[id] }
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
func (f *fakeSession) SendSoundEffect(int, int, int, int) {}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type fakeDefs struct{ names map[int]string }

func (d fakeDefs) IsStackable(id int) bool   { return id == 995 } // coins stack
func (d fakeDefs) IsNoted(int) bool          { return false }
func (d fakeDefs) WeightGrams(int) int       { return 0 }
func (d fakeDefs) EquipmentSlot(int) int     { return -1 }
func (d fakeDefs) IsDoubleHanded(int) bool   { return false }
func (d fakeDefs) Requirements(int) []int    { return nil }
func (d fakeDefs) CombatRequirement(int) int { return 0 }
func (d fakeDefs) IsTradeable(int) bool      { return true }
func (d fakeDefs) IsSellable(int) bool       { return true }
func (d fakeDefs) IsDropable(int) bool       { return true }
func (d fakeDefs) UnNote(id int) int         { return id }
func (d fakeDefs) PlaceholderID(int) int     { return -1 }
func (d fakeDefs) ItemName(id int) string    { return d.names[id] }
func (d fakeDefs) IsMembersItem(int) bool    { return false }

func testPlayer() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeDefs{names: map[int]string{
		1079: "Rune platebody", 1127: "Rune platebody", 2581: "Robe top",
	}})
	fs := &fakeSession{varbits: map[int]int{}}
	p.Session = fs
	return p, fs
}

func wear(p *game.Player, slot, id int) {
	p.Equipment().Set(slot, game.NewItem(id, 1))
}

func setHP(p *game.Player, level, current int) {
	p.Skills().SetMaxLevel(game.SkillHitpoints, level)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, current)
}

func TestDragonboneNecklace(t *testing.T) {
	p, _ := testPlayer()
	event := &prayer.BoneRestoreRequest{Player: p, Points: 5}
	boneRestore(event)
	if event.Restore != 0 {
		t.Fatalf("unworn restore = %d, want 0", event.Restore)
	}
	wear(p, game.AmuletSlot, dragonboneNecklaceID)
	boneRestore(event)
	if event.Restore != 5 {
		t.Fatalf("worn restore = %d, want 5", event.Restore)
	}
	event.Restore = 7 // another subscriber granted more
	boneRestore(event)
	if event.Restore != 7 {
		t.Fatalf("restore lowered to %d, want 7", event.Restore)
	}
}

func TestRingVisibilityValue(t *testing.T) {
	p, _ := testPlayer()
	if got := visibilityValue(p); got != 0 {
		t.Fatalf("bare = %d, want 0", got)
	}
	wear(p, game.RingSlot, ringOfVisibilityID)
	if got := visibilityValue(p); got != 1 {
		t.Fatalf("visibility ring = %d, want 1", got)
	}
	wear(p, game.RingSlot, ringOfShadowsUncharge)
	if got := visibilityValue(p); got != 2 {
		t.Fatalf("shadows ring = %d, want 2", got)
	}
}

func TestBraceletOfClay(t *testing.T) {
	p, fs := testPlayer()
	wear(p, game.HandsSlot, braceletOfClayID)
	event := &mining.OreYieldEvent{Player: p, Rock: "Clay rocks", OreID: clayID, Amount: 1}
	braceletOreYield(event)
	if event.OreID != softClayID || event.Spend == nil {
		t.Fatalf("clay not softened: %+v", event)
	}
	event.Spend()
	if got := chargesLeft(p); got != braceletMax-1 {
		t.Fatalf("charges = %d, want %d", got, braceletMax-1)
	}
	soft := &mining.OreYieldEvent{Player: p, Rock: "Soft clay rocks", OreID: softClayID, Amount: 1}
	braceletOreYield(soft)
	if soft.Amount != 2 {
		t.Fatalf("soft clay amount = %d, want 2", soft.Amount)
	}
	other := &mining.OreYieldEvent{Player: p, Rock: "Iron rocks", OreID: 440, Amount: 1}
	braceletOreYield(other)
	if other.Spend != nil {
		t.Fatal("iron ore claimed a charge")
	}
	// Last charge crumbles the bracelet and resets charges.
	p.SetAttribute(braceletCharges, 1)
	spendBraceletCharge(p)
	if wornID(p, game.HandsSlot) != -1 {
		t.Fatal("bracelet not crumbled")
	}
	if got := chargesLeft(p); got != braceletMax {
		t.Fatalf("charges after crumble = %d, want %d", got, braceletMax)
	}
	if !fs.has("crumbles to dust") {
		t.Fatalf("no crumble message: %v", fs.messages)
	}
}

func TestGoblinMail(t *testing.T) {
	p, fs := testPlayer()
	event := &plugins.CanEquipEvent{Player: p, Slot: game.BodySlot, Item: game.NewItem(288, 1)}
	canWearGoblinMail(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("human allowed goblin mail")
	}
	if !fs.has("too small for you") {
		t.Fatalf("no refusal message: %v", fs.messages)
	}
	fs.varbits[goblinFormVarbit] = 1
	event.Allow = nil
	canWearGoblinMail(event)
	if event.Allow != nil {
		t.Fatal("goblin form refused goblin mail")
	}
	// Repair: human wearing mail, no inventory room.
	fs.varbits[goblinFormVarbit] = 0
	wear(p, game.BodySlot, 288)
	for i := 0; i < 28; i++ {
		p.Inventory().SetItem(i, game.NewItem(995, 1))
	}
	repairGoblinMail(p)
	if wornID(p, game.BodySlot) != 288 {
		t.Fatal("mail removed despite full inventory")
	}
	if !fs.has("Make an inventory space") {
		t.Fatalf("no space message: %v", fs.messages)
	}
}

func TestRockCake(t *testing.T) {
	p, fs := testPlayer()
	setHP(p, 99, 50)
	if !guzzleRockCake(&plugins.PluginItemActionEvent{Player: p, ItemID: rockCakeCoolID}) {
		t.Fatal("guzzle unhandled")
	}
	if len(fs.typed) != 2 || !strings.Contains(fs.typed[0], "guzzle") {
		t.Fatalf("guzzle messages = %v", fs.typed)
	}
	// Eat at 2 HP: no hit queued, messages only.
	setHP(p, 99, 2)
	fs.typed = nil
	if !eatRockCake(&plugins.PluginItemActionEvent{Player: p, ItemID: rockCakeHotID}) {
		t.Fatal("eat unhandled")
	}
	if len(fs.typed) != 2 || !strings.Contains(fs.typed[0], "hot") {
		t.Fatalf("hot eat messages = %v", fs.typed)
	}
}

func TestAvaRecovery(t *testing.T) {
	p, _ := testPlayer()
	if got := avaRecovery(p); got != 0 {
		t.Fatalf("bare = %d, want 0", got)
	}
	wear(p, game.CapeSlot, 10498)
	if got := avaRecovery(p); got != 60 {
		t.Fatalf("attractor = %d, want 60", got)
	}
	wear(p, game.CapeSlot, 10499)
	if got := avaRecovery(p); got != 72 {
		t.Fatalf("accumulator = %d, want 72", got)
	}
	wear(p, game.CapeSlot, 22109)
	if got := avaRecovery(p); got != 80 {
		t.Fatalf("assembler = %d, want 80", got)
	}
	// Metal torso blocks (name fallback, no cache in tests).
	wear(p, game.BodySlot, 1127)
	if got := avaRecovery(p); got != 0 {
		t.Fatalf("metal torso = %d, want 0", got)
	}
	wear(p, game.BodySlot, 2581)
	if got := avaRecovery(p); got != 80 {
		t.Fatalf("robe top = %d, want 80", got)
	}
}

func TestPhoenixNecklace(t *testing.T) {
	if !phoenixLow(19, 99) || phoenixLow(20, 99) || phoenixLow(0, 99) {
		t.Fatal("phoenixLow boundaries wrong")
	}
	p, fs := testPlayer()
	p.GetCombat() // bind Mobile identity AsPlayer reads
	setHP(p, 99, 19)
	wear(p, game.AmuletSlot, 11090)
	phoenixDamage(&game.CombatDamageAppliedEvent{Target: &p.Mobile})
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got != 19+29 {
		t.Fatalf("hp after phoenix = %d, want 48", got)
	}
	if wornID(p, game.AmuletSlot) != -1 {
		t.Fatal("necklace not destroyed")
	}
	if !fs.has("phoenix necklace heals you") {
		t.Fatalf("no activation message: %v", fs.messages)
	}
	// Above threshold: nothing.
	setHP(p, 99, 50)
	wear(p, game.AmuletSlot, 11090)
	phoenixDamage(&game.CombatDamageAppliedEvent{Target: &p.Mobile})
	if wornID(p, game.AmuletSlot) != 11090 {
		t.Fatal("necklace fired above threshold")
	}
	// Will-trigger answer.
	setHP(p, 99, 50)
	request := map[string]any{"player": p, "remaining": 10}
	phoenixWillTrigger(request)
	if request["active"] != true {
		t.Fatal("will-trigger not active")
	}
}

func TestBananaTree(t *testing.T) {
	p, fs := testPlayer()
	tree := game.NewGameObject(bananaTreeFullID, game.Location{X: 2900, Y: 3150}, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{Player: p, Object: tree, ObjectID: bananaTreeFullID}
	if !pickBanana(event) {
		t.Fatal("pick unhandled")
	}
	if !p.Inventory().Contains(bananaID) {
		t.Fatal("no banana given")
	}
	if len(fs.typed) != 1 || fs.typed[0] != "You pick a banana." {
		t.Fatalf("pick messages = %v", fs.typed)
	}
	empty := game.NewGameObject(bananaTreeEmptyID, game.Location{X: 2900, Y: 3150}, 10, 0, nil)
	if pickBanana(&plugins.ObjectInteractionEvent{Player: p, Object: empty}) {
		t.Fatal("empty tree picked")
	}
	if !searchBananaTree(&plugins.ObjectInteractionEvent{Player: p, Object: empty}) {
		t.Fatal("search unhandled")
	}
	// Full inventory refuses.
	for i := 0; i < 28; i++ {
		p.Inventory().SetItem(i, game.NewItem(995, 1))
	}
	if !pickBanana(event) || !fs.has("enough room") {
		t.Fatalf("full inventory not refused: %v", fs.messages)
	}
	delete(instance.trees, treeKey(tree.Location()))
}

func TestMythicalCapeCatalogue(t *testing.T) {
	request := map[string]any{"list": []any{}}
	describeMythicalTeleport(request)
	list := request["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("catalogue list = %v", list)
	}
	entry := list[0].(map[string]any)
	if entry["key"] != "myths-guild" || entry["tile"] != [3]int{2458, 2850, 0} {
		t.Fatalf("catalogue entry = %v", entry)
	}
}
