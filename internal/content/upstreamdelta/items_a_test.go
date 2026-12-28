package upstreamdelta

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type itemsAFakeSession struct {
	messages []string
	typed    []string
}

func (f *itemsAFakeSession) SendChatboxInterface(int, bool)  {}
func (f *itemsAFakeSession) SendNpcHeadOnInterface(int, int) {}
func (f *itemsAFakeSession) SendPlayerHeadOnInterface(int)   {}
func (f *itemsAFakeSession) SendInterfaceAnimation(int, int) {}
func (f *itemsAFakeSession) SendString(string, int)          {}
func (f *itemsAFakeSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (f *itemsAFakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *itemsAFakeSession) SendItemOnInterfaces(int, int, int)         {}
func (f *itemsAFakeSession) SendInterfaceScript(int)                    {}
func (f *itemsAFakeSession) SendInterface(int)                          {}
func (f *itemsAFakeSession) SendInterfaceRemoval()                      {}
func (f *itemsAFakeSession) IsChatboxInterface(int) bool                { return false }
func (f *itemsAFakeSession) WithChatboxOwner(_ any, present func())     { present() }
func (f *itemsAFakeSession) SendPacket([]byte)                          {}
func (f *itemsAFakeSession) SendVarbit(int, int)                        {}
func (f *itemsAFakeSession) GetVarbit(int) int                          { return 0 }
func (f *itemsAFakeSession) SendRunEnergy(int, bool, int, int)          {}
func (f *itemsAFakeSession) SendDestination(int, int)                   {}
func (f *itemsAFakeSession) SendVarp(int, int)                          {}
func (f *itemsAFakeSession) FlushTick(int64) error                      { return nil }
func (f *itemsAFakeSession) Close(int, string)                          {}
func (f *itemsAFakeSession) IsOpen() bool                               { return true }
func (f *itemsAFakeSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *itemsAFakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.typed = append(f.typed, m)
}
func (f *itemsAFakeSession) SendSoundEffect(int, int, int, int) {}
func (f *itemsAFakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type itemsAFakeDefs struct{}

func (itemsAFakeDefs) IsStackable(id int) bool {
	return id == blueDragonScaleNoteID || id == scrollOfImbuing ||
		id == scrollOfImbuing2
}
func (itemsAFakeDefs) IsNoted(id int) bool       { return id == blueDragonScaleNoteID }
func (itemsAFakeDefs) WeightGrams(int) int       { return 0 }
func (itemsAFakeDefs) EquipmentSlot(int) int     { return -1 }
func (itemsAFakeDefs) IsDoubleHanded(int) bool   { return false }
func (itemsAFakeDefs) Requirements(int) []int    { return nil }
func (itemsAFakeDefs) CombatRequirement(int) int { return 0 }
func (itemsAFakeDefs) IsTradeable(int) bool      { return true }
func (itemsAFakeDefs) IsSellable(int) bool       { return true }
func (itemsAFakeDefs) IsDropable(int) bool       { return true }
func (itemsAFakeDefs) UnNote(id int) int         { return id }
func (itemsAFakeDefs) PlaceholderID(int) int     { return -1 }
func (itemsAFakeDefs) ItemName(int) string       { return "" }
func (itemsAFakeDefs) IsMembersItem(int) bool    { return false }

func itemsATestPlayer() (*game.Player, *itemsAFakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(itemsAFakeDefs{})
	fs := &itemsAFakeSession{}
	p.Session = fs
	return p, fs
}

func itemsAGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func itemsAUse(p *game.Player, usedID, usedSlot, withID, withSlot int) *plugins.PluginItemOnItemEvent {
	return &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: usedID, UsedItemSlot: usedSlot,
		UsedWithItemID: withID, UsedWithItemSlot: withSlot,
	}
}

func TestItemsAPluginFlags(t *testing.T) {
	for _, plugin := range []plugins.Plugin{
		SalveAmuletPlugin, MagicShortbowScrollPlugin, EctoplasmatorPlugin,
		NecklaceOfFaithPlugin, MagicFangPlugin, ScalyBlueDragonhidePlugin,
	} {
		if !plugin.Members {
			t.Errorf("%s: Members = false, want true (upstream members: true)", plugin.Name)
		}
	}
	if DyeMixingPlugin.Members {
		t.Error("DyeMixing: Members = true, want false (no upstream members flag)")
	}
}

func TestSalveImbueAndRemove(t *testing.T) {
	s := &itemsAState{}
	p, fs := itemsATestPlayer()
	itemsAGive(p, 0, salveAmuletEID, 1)
	itemsAGive(p, 1, scrollOfImbuing2, 2)
	event := itemsAUse(p, scrollOfImbuing2, 1, salveAmuletEID, 0)
	s.salveImbue(event)
	if !event.Handled || p.Inventory().ItemAt(0).ID() != salveAmuletEIID ||
		p.Inventory().GetAmount(scrollOfImbuing2) != 1 ||
		!fs.has("You imbue the salve amulet with the scroll.") {
		t.Fatalf("imbue: handled=%v slot0=%d scrolls=%d msgs=%v",
			event.Handled, p.Inventory().ItemAt(0).ID(),
			p.Inventory().GetAmount(scrollOfImbuing2), fs.messages)
	}
	// Scroll on scroll and scroll on a non-salve do nothing.
	itemsAGive(p, 2, salveAmuletIID, 1)
	event = itemsAUse(p, scrollOfImbuing2, 1, salveAmuletIID, 2)
	s.salveImbue(event)
	if event.Handled {
		t.Fatal("scroll on imbued amulet claimed")
	}
	// Uncharge removal returns the plain scroll and reverts.
	s.salveRemoveImbue(p, 0, salveAmuletEIID, salveAmuletEID)
	if p.Inventory().ItemAt(0).ID() != salveAmuletEID ||
		p.Inventory().GetAmount(scrollOfImbuing) != 1 {
		t.Fatalf("remove: slot0=%d scrolls=%d",
			p.Inventory().ItemAt(0).ID(), p.Inventory().GetAmount(scrollOfImbuing))
	}
	// Nightmare Zone ids are not unchargeable here.
	if _, ok := salveBaseFor(12017); ok {
		t.Fatal("NMZ salve (i) 12017 in conversions")
	}
	if s.salveUncharge(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 12017, Slot: 2}) {
		t.Fatal("uncharge claimed NMZ id")
	}
}

func TestMagicShortbowScroll(t *testing.T) {
	s := &itemsAState{}
	p, fs := itemsATestPlayer()
	itemsAGive(p, 0, magicShortbowID, 1)
	itemsAGive(p, 1, magicShortbowScrollID, 1)
	if !s.magicShortbowImbue(itemsAUse(p, magicShortbowID, 0, magicShortbowScrollID, 1)) {
		t.Fatal("imbue not claimed")
	}
	if p.Inventory().ItemAt(0).ID() != magicShortbowIID ||
		p.Inventory().GetAmount(magicShortbowScrollID) != 0 ||
		!fs.has("You imbue your magic shortbow.") {
		t.Fatalf("slot0=%d scrolls=%d msgs=%v", p.Inventory().ItemAt(0).ID(),
			p.Inventory().GetAmount(magicShortbowScrollID), fs.messages)
	}
	// A restricted bow is refused and kept.
	p2, fs2 := itemsATestPlayer()
	p2.Inventory().SetItem(0, game.NewItemWithMeta(magicShortbowID, 1,
		map[string]json.RawMessage{"preset": json.RawMessage("true")}))
	itemsAGive(p2, 1, magicShortbowScrollID, 1)
	if !s.magicShortbowImbue(itemsAUse(p2, magicShortbowScrollID, 1, magicShortbowID, 0)) {
		t.Fatal("restricted imbue not claimed")
	}
	if p2.Inventory().ItemAt(0).ID() != magicShortbowID ||
		p2.Inventory().GetAmount(magicShortbowScrollID) != 1 ||
		!fs2.has("You cannot use restricted items") {
		t.Fatalf("restricted: slot0=%d scrolls=%d msgs=%v",
			p2.Inventory().ItemAt(0).ID(),
			p2.Inventory().GetAmount(magicShortbowScrollID), fs2.messages)
	}
}

type itemsANPCDef struct {
	hitpoints int
	spectral  bool
}

func (d itemsANPCDef) Size() int                         { return 1 }
func (d itemsANPCDef) IsAggressive() bool                { return false }
func (d itemsANPCDef) BuildsAggressionTolerance() bool   { return true }
func (d itemsANPCDef) CombatFollowDistance() int         { return 7 }
func (d itemsANPCDef) AggressionRange(float64) int       { return 8 }
func (d itemsANPCDef) HuntRange() int                    { return 3 }
func (d itemsANPCDef) CombatLevel() int                  { return 10 }
func (d itemsANPCDef) Respawn() int                      { return 25 }
func (d itemsANPCDef) Hitpoints() int                    { return d.hitpoints }
func (d itemsANPCDef) AttackType() definition.CombatType { return definition.CombatTypeMelee }
func (d itemsANPCDef) HasAttribute(name string) bool {
	return name == "spectral" && d.spectral
}

func TestEctoplasmator(t *testing.T) {
	s := &itemsAState{}
	p, _ := itemsATestPlayer()
	itemsAGive(p, 0, ectoplasmatorID, 1)
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200})
	npc.SetDefinition(itemsANPCDef{hitpoints: 99, spectral: true})
	if xp := ectoplasmatorXP(npc); xp != 19 {
		t.Fatalf("xp = %d, want floor(99*0.2)=19", xp)
	}
	before := p.Skills().Experience(game.SkillPrayer)
	s.ectoplasmatorHarvest(&plugins.NpcDeathEvent{Killer: p, NPC: npc})
	if got := p.Skills().Experience(game.SkillPrayer) - before; got != 19 {
		t.Fatalf("prayer xp gained = %d, want 19", got)
	}
	// Non-spectral and no-ectoplasmator kills give nothing.
	npc.SetDefinition(itemsANPCDef{hitpoints: 99})
	before = p.Skills().Experience(game.SkillPrayer)
	s.ectoplasmatorHarvest(&plugins.NpcDeathEvent{Killer: p, NPC: npc})
	p2, _ := itemsATestPlayer()
	npc.SetDefinition(itemsANPCDef{hitpoints: 99, spectral: true})
	s.ectoplasmatorHarvest(&plugins.NpcDeathEvent{Killer: p2, NPC: npc})
	if p.Skills().Experience(game.SkillPrayer) != before ||
		p2.Skills().Experience(game.SkillPrayer) != 0 {
		t.Fatal("xp granted without spectral kill / ectoplasmator")
	}
}

func TestNecklaceOfFaith(t *testing.T) {
	if necklaceOfFaithLow(20, 99) || !necklaceOfFaithLow(19, 99) ||
		necklaceOfFaithLow(0, 99) {
		t.Fatal("20% boundary wrong")
	}
	s := &itemsAState{}
	p, fs := itemsATestPlayer()
	p.GetCombat() // bind the Mobile identity AsPlayer reads
	p.Equipment().Set(game.AmuletSlot, game.NewItem(necklaceOfFaithID, 1))
	skills := p.Skills()
	skills.SetMaxLevel(game.SkillHitpoints, 99)
	skills.SetCurrentLevels(game.SkillHitpoints, 19)
	skills.SetMaxLevel(game.SkillPrayer, 99)
	skills.SetCurrentLevels(game.SkillPrayer, 0)
	s.necklaceOfFaithDamage(&game.CombatDamageAppliedEvent{Target: &p.Mobile})
	if p.Equipment().ItemAt(game.AmuletSlot).ID() == necklaceOfFaithID ||
		skills.CurrentLevel(game.SkillPrayer) != 24 ||
		!fs.has("Your necklace of faith restores some prayer") {
		t.Fatalf("amulet=%d prayer=%d msgs=%v",
			p.Equipment().ItemAt(game.AmuletSlot).ID(),
			skills.CurrentLevel(game.SkillPrayer), fs.messages)
	}
	// At exactly 20% nothing happens.
	p.Equipment().Set(game.AmuletSlot, game.NewItem(necklaceOfFaithID, 1))
	skills.SetCurrentLevels(game.SkillHitpoints, 20)
	skills.SetCurrentLevels(game.SkillPrayer, 0)
	s.necklaceOfFaithDamage(&game.CombatDamageAppliedEvent{Target: &p.Mobile})
	if p.Equipment().ItemAt(game.AmuletSlot).ID() != necklaceOfFaithID ||
		skills.CurrentLevel(game.SkillPrayer) != 0 {
		t.Fatal("necklace fired at 20 of 99")
	}
}

func TestMagicFang(t *testing.T) {
	s := &itemsAState{}
	p, fs := itemsATestPlayer()
	itemsAGive(p, 0, magicFangID, 1)
	itemsAGive(p, 1, unchargedTridentEID, 1)
	// Level gate first.
	if !s.magicFangAttach(itemsAUse(p, magicFangID, 0, unchargedTridentEID, 1)) ||
		!fs.has("You need level 59 Crafting") {
		t.Fatalf("level gate: msgs=%v", fs.messages)
	}
	p.Skills().SetCurrentLevels(game.SkillCrafting, 59)
	// Then the chisel gate.
	if !s.magicFangAttach(itemsAUse(p, magicFangID, 0, unchargedTridentEID, 1)) ||
		!fs.has("You need a chisel") {
		t.Fatalf("chisel gate: msgs=%v", fs.messages)
	}
	itemsAGive(p, 2, jewellersChiselID, 1)
	if !s.magicFangAttach(itemsAUse(p, unchargedTridentEID, 1, magicFangID, 0)) {
		t.Fatal("attach not claimed")
	}
	if p.Inventory().ItemAt(1).ID() != unchargedToxicTridE ||
		p.Inventory().GetAmount(magicFangID) != 0 ||
		!fs.has("You attach the magic fang to the weapon.") {
		t.Fatalf("weapon=%d fangs=%d msgs=%v", p.Inventory().ItemAt(1).ID(),
			p.Inventory().GetAmount(magicFangID), fs.messages)
	}
}

func TestScalyBlueDragonhide(t *testing.T) {
	p, fs := itemsATestPlayer()
	itemsAGive(p, 0, knifeID, 1)
	itemsAGive(p, 3, scalyBlueDragonhideID, 1)
	itemsAGive(p, 5, scalyBlueDragonhideID, 1)
	itemsAGive(p, 7, blueDragonScaleNoteID, 10)
	// No near-bank answer: refuses, hide kept.
	s := &itemsAState{}
	if !s.scalyKnifeOnHide(itemsAUse(p, knifeID, 0, scalyBlueDragonhideID, 5)) ||
		!fs.has("You can only do this whilst in a bank.") ||
		p.Inventory().GetAmount(scalyBlueDragonhideID) != 2 {
		t.Fatalf("refusal: hides=%d msgs=%v",
			p.Inventory().GetAmount(scalyBlueDragonhideID), fs.messages)
	}
	// Near a bank: first hide goes, scales join the stack.
	var events []string
	s.emitEvent = func(name string, payload any) {
		events = append(events, name)
		if name == "league:near-bank" {
			payload.(map[string]any)["near"] = true
		}
	}
	if !s.scalyKnifeOnHide(itemsAUse(p, scalyBlueDragonhideID, 5, knifeID, 0)) {
		t.Fatal("scrape not claimed")
	}
	if p.Inventory().ItemAt(3).ID() == scalyBlueDragonhideID ||
		p.Inventory().GetAmount(scalyBlueDragonhideID) != 1 ||
		p.Inventory().GetAmount(blueDragonScaleNoteID) != 60 ||
		!fs.has("You scrape the scales off of the dragonhide.") {
		t.Fatalf("slot3=%d hides=%d scales=%d msgs=%v",
			p.Inventory().ItemAt(3).ID(),
			p.Inventory().GetAmount(scalyBlueDragonhideID),
			p.Inventory().GetAmount(blueDragonScaleNoteID), fs.messages)
	}
	if len(events) != 2 || events[1] != "scaly-dragonhide:scraped" {
		t.Fatalf("events = %v", events)
	}
}

func TestDyeMixing(t *testing.T) {
	s := &itemsAState{}
	// Captured layout: red 8 on yellow 16 spends the first
	// yellow (14) and puts orange in 8.
	p, fs := itemsATestPlayer()
	for slot := 0; slot < 28; slot++ {
		itemsAGive(p, slot, 995, 1)
	}
	itemsAGive(p, 8, redDyeID, 1)
	itemsAGive(p, 14, yellowDyeID, 1)
	itemsAGive(p, 16, yellowDyeID, 1)
	if !s.dyeMixing(dyeMixOrange, itemsAUse(p, redDyeID, 8, yellowDyeID, 16)) {
		t.Fatal("mix not claimed")
	}
	if p.Inventory().ItemAt(8).ID() != orangeDyeID ||
		p.Inventory().ItemAt(14).ID() == yellowDyeID ||
		p.Inventory().ItemAt(16).ID() != yellowDyeID ||
		len(fs.typed) != 1 ||
		fs.typed[0] != "You mix the two dyes and make an orange one." {
		t.Fatalf("slots 8=%d 14=%d 16=%d typed=%v",
			p.Inventory().ItemAt(8).ID(), p.Inventory().ItemAt(14).ID(),
			p.Inventory().ItemAt(16).ID(), fs.typed)
	}
	// Green and purple results and lines.
	for _, tc := range []struct {
		mix    dyeMix
		a, b   int
		result int
		line   string
	}{
		{dyeMixGreen, blueDyeID, yellowDyeID, greenDyeID,
			"You mix the two dyes and make a green one."},
		{dyeMixPurple, redDyeID, blueDyeID, purpleDyeID,
			"You mix the two dyes and make a purple one."},
	} {
		p, fs := itemsATestPlayer()
		itemsAGive(p, 0, tc.a, 1)
		itemsAGive(p, 1, tc.b, 1)
		s.dyeMixing(tc.mix, itemsAUse(p, tc.b, 1, tc.a, 0))
		if p.Inventory().GetAmount(tc.result) != 1 ||
			len(fs.typed) != 1 || fs.typed[0] != tc.line {
			t.Fatalf("result %d: amount=%d typed=%v",
				tc.result, p.Inventory().GetAmount(tc.result), fs.typed)
		}
	}
}

// TestItemsACacheLeg reads the real rev-242 cache
// (ITEMS_A_CACHE_DIR): the transcribed item ids carry the
// upstream names, the noted scale id is the scale's note, and
// the dye mixing sequences resolve to the transcribed ids.
func TestItemsACacheLeg(t *testing.T) {
	dir := os.Getenv("ITEMS_A_CACHE_DIR")
	if dir == "" {
		t.Skip("no cache dir")
	}
	store, err := cache.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{}, store)
	if err != nil {
		t.Fatal(err)
	}
	for id, name := range map[int]string{
		salveAmuletID: "Salve amulet", salveAmuletEID: "Salve amulet (e)",
		salveAmuletIID: "Salve amulet(i)", salveAmuletEIID: "Salve amulet(ei)",
		scrollOfImbuing: "Scroll of Imbuing",
		magicShortbowID: "Magic shortbow", magicShortbowScrollID: "Magic shortbow scroll",
		magicShortbowIID: "Magic shortbow (i)", ectoplasmatorID: "Ectoplasmator",
		necklaceOfFaithID: "Necklace of faith", magicFangID: "Magic fang",
		scalyBlueDragonhideID: "Scaly blue dragonhide", knifeID: "Knife",
		blueDragonScaleID: "Blue dragon scale",
		redDyeID:          "Red dye", yellowDyeID: "Yellow dye", blueDyeID: "Blue dye",
		orangeDyeID: "Orange dye", greenDyeID: "Green dye", purpleDyeID: "Purple dye",
	} {
		if obj := defs.GetItem(id); obj == nil || obj.Name != name {
			t.Errorf("item %d = %+v, want %q", id, obj, name)
		}
	}
	if obj := defs.GetItem(blueDragonScaleID); obj == nil ||
		obj.Note != blueDragonScaleNoteID {
		t.Errorf("scale noted id = %+v, want %d", obj, blueDragonScaleNoteID)
	}
	for name, want := range map[string]int{
		"mixing_dyes_red+yellow":  dyeMixSeqRedYellow,
		"mixing_dyes_blue+yellow": dyeMixSeqBlueYellow,
		"mixing_dyes_red+blue":    dyeMixSeqRedBlue,
	} {
		id, ok, err := defs.GetSeqId(name)
		t.Logf("seq %s = %d ok=%v err=%v", name, id, ok, err)
		if err != nil || !ok || id != want {
			t.Errorf("seq %s = %d ok=%v err=%v, want %d", name, id, ok, err, want)
		}
	}
	for name, want := range map[string]int{
		"orangedye": orangeDyeID, "greendye": greenDyeID, "purpledye": purpleDyeID,
	} {
		id, ok, err := defs.GetObjId(name)
		if err != nil || !ok || id != want {
			t.Errorf("obj %s = %d ok=%v err=%v, want %d", name, id, ok, err, want)
		}
	}
}
