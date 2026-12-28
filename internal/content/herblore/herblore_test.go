// Handler tests: cleaning, mixing, grinding, coconut and
// silver over fixture tables (no cache involved), plus the
// answerers and the XP truncation.
package herblore

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fake session (the slayer/prayer precedent) ----

type fakeSession struct {
	game.SessionPort
	varbits  map[int]int
	messages []string
	packets  int
	menu     *game.CreationMenu
	menuItem int
	sounds   []int
}

func newFakeSession() *fakeSession {
	return &fakeSession{varbits: make(map[int]int)}
}

func (s *fakeSession) GetVarbit(id int) int     { return s.varbits[id] }
func (s *fakeSession) SendVarbit(id, value int) { s.varbits[id] = value }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendPacket(packet []byte) { s.packets++ }
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendCreationMenu(menu *game.CreationMenu, itemName func(id int) string, lastItem int, hasLastItem bool) {
	s.menu = menu
	if menu != nil {
		if items := menu.Items(); len(items) > 0 {
			s.menuItem = items[0]
		}
	}
}
func (s *fakeSession) CloseCreationMenu() { s.menu = nil }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

// ---- fake item definitions ----

type fakeItemDefs struct {
	names     map[int]string
	stackable map[int]bool
}

func (s *fakeItemDefs) IsStackable(id int) bool      { return s.stackable[id] }
func (s *fakeItemDefs) IsNoted(id int) bool          { return false }
func (s *fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (s *fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (s *fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (s *fakeItemDefs) Requirements(id int) []int    { return nil }
func (s *fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (s *fakeItemDefs) IsTradeable(id int) bool      { return false }
func (s *fakeItemDefs) IsSellable(id int) bool       { return false }
func (s *fakeItemDefs) IsDropable(id int) bool       { return false }
func (s *fakeItemDefs) UnNote(id int) int            { return id }
func (s *fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (s *fakeItemDefs) ItemName(id int) string       { return s.names[id] }

var _ game.ItemDefinitionSource = (*fakeItemDefs)(nil)

// ---- fixture ids ----

const (
	idGrimyGuam     = 1001
	idCleanGuam     = 1002
	idGuamVial      = 1003
	idVialWater     = 1004
	idEyeOfNewt     = 1005
	idAttack3       = 1006
	idUnicornHorn   = 1007
	idUnicornDust   = 1008
	idPestle        = 1009
	idChocolateBar  = 1010
	idChocolateDust = 1011
	idKnife         = 1012
	idCrystalShard  = 1013
	idCrystalDust   = 1014
	idHammer        = 1015
	idCoconut       = 1016
	idCoconutHalf   = 1017
	idVialEmpty     = 1018
	idCoconutMilk   = 1019
	idCoconutShell  = 1020
	idSilverBar     = 1021
	idSilverDust    = 1022
	idVialBlood     = 1023
	idRestore4      = 1024
	idSanfewStep1   = 1025
	idGarlic        = 1026
	idGuthixUnf4    = 1027
	idGuthix4       = 1028
	idLavaScale     = 1029
	idLavaShard     = 1030
	idBrutalAttack  = 1031
	idAttack2       = 1032
	idRoe           = 1033
	idGrinder       = 16650
	idGrinderLoader = 16654
)

// fixtureTables builds a small deterministic Tables for
// logic tests (no cache involved): one herb, five recipes
// (unfinished guam, attack, sanfew step 1, two guthix
// balance) and four grind rows.
func fixtureTables() *Tables {
	guam := &HerbRow{Grimy: "unidentified_guam", Clean: "guam_leaf", Level: 3, XPTenths: 25, GrimyID: idGrimyGuam, CleanID: idCleanGuam}
	guamVial := &RecipeRow{Product: "guamvial", Level: 3, XPTenths: 0, Ticks: 1,
		Ingredients: []Ingredient{{Obj: "guam_leaf", Count: 1, ID: idCleanGuam}, {Obj: "vial_water", Count: 1, ID: idVialWater}},
		Message:     "You put the Guam Leaf into the vial of water.", ProductID: idGuamVial}
	attack := &RecipeRow{Product: "3dose1attack", Level: 3, XPTenths: 25, Ticks: 2,
		Ingredients: []Ingredient{{Obj: "guamvial", Count: 1, ID: idGuamVial}, {Obj: "eye_of_newt", Count: 1, ID: idEyeOfNewt}},
		Message:     "You mix the eye of newt into your potion.", ProductID: idAttack3}
	sanfew := &RecipeRow{Product: "sanfew_salve_step_1_4_dose", Level: 65, XPTenths: 57, Ticks: 2,
		Ingredients: []Ingredient{{Obj: "4dose2restore", Count: 1, ID: idRestore4}, {Obj: "unicorn_horn_dust", Count: 1, ID: idUnicornDust}},
		Message:     "You mix the unicorn horn dust into your potion.", Upgrade: true,
		Quest: "zogre_flesh_eaters:started", Manual: true,
		RepeatMessage: "I've already used this item in the mixture. I don't need to use it again.",
		ProductID:     idSanfewStep1}
	guthixUnf := &RecipeRow{Product: "burgh_unfinished_guthix_balance_4", Level: 22, XPTenths: 25, Ticks: 2,
		Ingredients: []Ingredient{{Obj: "4dosestatrestore", Count: 1, ID: idRestore4}, {Obj: "garlic", Count: 1, ID: idGarlic}},
		QuestKey:    "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true,
		Message: "You mix the garlic into your potion.", ProductID: idGuthixUnf4}
	guthix := &RecipeRow{Product: "burgh_guthix_balance_4", Level: 22, XPTenths: 25, Ticks: 2,
		Ingredients: []Ingredient{{Obj: "burgh_unfinished_guthix_balance_4", Count: 1, ID: idGuthixUnf4}, {Obj: "silver_dust", Count: 1, ID: idSilverDust}},
		QuestKey:    "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true,
		Message: "You mix the silver dust into your potion.", ProductID: idGuthix4}
	brutal := &RecipeRow{Product: "brutal_2dose1attack", Level: 4, XPTenths: 8, Ticks: 1,
		Ingredients: []Ingredient{{Obj: "2dose1attack", Count: 1, ID: idAttack2}, {Obj: "brut_roe", Count: 1, ID: idRoe}},
		Unlock:      "barbarian_herblore:started", Manual: true,
		Message: "You combine your potion with the fish eggs.", ProductID: idBrutalAttack}
	recipes := []*RecipeRow{guamVial, attack, sanfew, guthixUnf, guthix, brutal}
	byIngredient := make(map[int][]*RecipeRow)
	for _, row := range recipes {
		for _, ing := range row.Ingredients {
			byIngredient[ing.ID] = append(byIngredient[ing.ID], row)
		}
	}
	horn := &GrindRow{Item: "unicorn_horn", Product: "unicorn_horn_dust", Amount: [2]int{1, 1},
		Message: "You grind the unicorn horn to dust.", ItemID: idUnicornHorn, ProductID: idUnicornDust}
	chocolate := &GrindRow{Item: "chocolate_bar", Product: "chocolate_dust", Amount: [2]int{1, 1},
		Message: "You grind the chocolate to dust.", AlternateTool: "knife",
		ItemID: idChocolateBar, ProductID: idChocolateDust, AlternateToolID: idKnife}
	crystal := &GrindRow{Item: "prif_crystal_shard", Product: "prif_crystal_shard_crushed", Amount: [2]int{10, 10},
		QuantityPrompt: "How many shards would you like to crush? (0 - {count})",
		PartialMessage: "You crush some of your crystal shards down to a powdery form.",
		Message:        "You crush your crystal shards down to a powdery form.",
		ItemID:         idCrystalShard, ProductID: idCrystalDust}
	lava := &GrindRow{Item: "lava_scale", Product: "lava_shard", Amount: [2]int{3, 6},
		DiaryBonus: "wilderness:hard",
		Message:    "You grind the lava dragon scale into {count} shards.",
		ItemID:     idLavaScale, ProductID: idLavaShard}
	grinds := []*GrindRow{horn, chocolate, crystal, lava}
	grindsByItem := make(map[int]*GrindRow)
	for _, row := range grinds {
		grindsByItem[row.ItemID] = row
	}
	return &Tables{
		Herbs:               []*HerbRow{guam},
		HerbsByGrimy:        map[int]*HerbRow{idGrimyGuam: guam},
		Recipes:             recipes,
		RecipesByIngredient: byIngredient,
		UnfinishedByHerb: map[int]map[int]*RecipeRow{
			idCleanGuam: {idVialWater: guamVial},
		},
		Grinds:            grinds,
		GrindsByItem:      grindsByItem,
		MixSeqID:          363,
		GrindSeqID:        364,
		SilverSeqID:       1649,
		PestleID:          idPestle,
		HammerID:          idHammer,
		CoconutID:         idCoconut,
		CoconutHalfID:     idCoconutHalf,
		CoconutShellID:    idCoconutShell,
		SilverBarID:       idSilverBar,
		SilverDustID:      idSilverDust,
		VialWaterID:       idVialWater,
		VialBloodID:       idVialBlood,
		VialCoconutMilkID: idCoconutMilk,
		VialEmptyID:       idVialEmpty,
		GrinderLocIDs:     map[int]bool{idGrinder: true, idGrinderLoader: true},
	}
}

// ---- player fixture ----

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	sess := newFakeSession()
	p.Session = sess
	p.SetItemDefinitions(&fakeItemDefs{
		names: map[int]string{
			idGrimyGuam: "Grimy guam leaf", idCleanGuam: "Guam leaf",
			idGuamVial: "Guam potion (unf)", idVialWater: "Vial of water",
			idEyeOfNewt: "Eye of newt", idAttack3: "Attack potion(3)",
			idUnicornHorn: "Unicorn horn", idUnicornDust: "Unicorn horn dust",
			idPestle: "Pestle and mortar", idChocolateBar: "Chocolate bar",
			idChocolateDust: "Chocolate dust", idKnife: "Knife",
			idCrystalShard: "Crystal shard", idCrystalDust: "Crushed crystal shard",
			idHammer: "Hammer", idCoconut: "Coconut", idCoconutHalf: "Half coconut",
			idVialEmpty: "Vial", idCoconutMilk: "Coconut milk",
			idCoconutShell: "Coconut shell", idSilverBar: "Silver bar",
			idSilverDust: "Silver dust", idVialBlood: "Vial of blood",
			idRestore4: "Super restore(4)", idSanfewStep1: "Sanfew serum(4)",
			idGarlic: "Garlic", idGuthixUnf4: "Guthix balance (unf)",
			idGuthix4: "Guthix balance(4)", idLavaScale: "Lava dragon scale",
			idLavaShard: "Lava shard", idBrutalAttack: "Attack mix(2)",
			idAttack2: "Attack potion(2)", idRoe: "Roe",
		},
		stackable: map[int]bool{
			idUnicornDust: true, idChocolateDust: true, idCrystalDust: true,
			idSilverDust: true, idLavaShard: true,
		},
	})
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillHerblore, 3)
	return p, sess
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

// ---- test plugin ----

type emittedEvent struct {
	name    string
	payload any
}

func newTestHerblore() (*herblore, *[]emittedEvent, *game.TaskManager) {
	var emitted []emittedEvent
	tm := game.NewTaskManager()
	h := newHerblore(fixtureTables())
	h.emit = func(name string, payload any) {
		emitted = append(emitted, emittedEvent{name: name, payload: payload})
	}
	h.tasks = tm
	return h, &emitted, tm
}

func driveTicks(tm *game.TaskManager, n int) {
	for i := 1; i <= n; i++ {
		tm.Process(int64(i))
	}
}

func give(p *game.Player, id, amount int) {
	p.Inventory().AddItem(game.NewItem(id, amount))
}

func countOf(p *game.Player, id int) int {
	if inv := p.Inventory(); inv != nil {
		return inv.GetAmount(id)
	}
	return 0
}

// ---- cleaning ----

func TestCleanHerbSuccess(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idGrimyGuam, 1)
	handled := h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idGrimyGuam, Slot: 0})
	if !handled {
		t.Fatalf("clean: not handled")
	}
	if got := countOf(p, idCleanGuam); got != 1 {
		t.Errorf("clean guam: got %d, want 1", got)
	}
	if got := countOf(p, idGrimyGuam); got != 0 {
		t.Errorf("grimy guam left: got %d, want 0", got)
	}
	// Guam pays 2.5 XP in TS; Go truncates to 2 whole XP.
	if xp := p.Skills().Experience(game.SkillHerblore); xp != 2 {
		t.Errorf("clean XP: got %d, want 2", xp)
	}
	if !sess.hasMessage("You clean the Grimy guam leaf.") {
		t.Errorf("clean message missing: %v", sess.messages)
	}
	if len(sess.sounds) != 1 {
		t.Errorf("clean sounds: got %d, want 1", len(sess.sounds))
	} else if sess.sounds[0] < 3920 || sess.sounds[0] > 3923 {
		t.Errorf("clean sound: got %d, want 3920-3923", sess.sounds[0])
	}
}

func TestCleanHerbLevelGate(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 2)
	give(p, idGrimyGuam, 1)
	if !h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idGrimyGuam, Slot: 0}) {
		t.Fatalf("clean: not handled")
	}
	if got := countOf(p, idGrimyGuam); got != 1 {
		t.Errorf("grimy guam: got %d, want 1 (not cleaned)", got)
	}
	if !sess.hasMessage("You need level 3 Herblore to clean the Grimy guam leaf.") {
		t.Errorf("level message missing: %v", sess.messages)
	}
}

func TestCleanHerbNotAHerb(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	if h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idEyeOfNewt, Slot: 0}) {
		t.Errorf("clean eye of newt: handled, want fall-through")
	}
}

func TestCleanHerbWrongSlot(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idGrimyGuam, 1)
	// The herb is in slot 0; the click claims slot 1.
	if !h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idGrimyGuam, Slot: 1}) {
		t.Fatalf("clean: not handled")
	}
	if got := countOf(p, idGrimyGuam); got != 1 {
		t.Errorf("grimy guam: got %d, want 1 (slot mismatch, not cleaned)", got)
	}
}

func TestCleanHerbActionsPerCycle(t *testing.T) {
	h, _, _ := newTestHerblore()
	h.actionsPerCycleFn = func(player *game.Player, skill int, kind string) (int, bool) {
		return 2, true
	}
	p, _ := newTestPlayer("alice")
	give(p, idGrimyGuam, 3)
	if !h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idGrimyGuam, Slot: 0}) {
		t.Fatalf("clean: not handled")
	}
	if got := countOf(p, idCleanGuam); got != 2 {
		t.Errorf("cleaned with actions=2: got %d, want 2", got)
	}
	if got := countOf(p, idGrimyGuam); got != 1 {
		t.Errorf("grimy left: got %d, want 1", got)
	}
}

func TestCleanHerbDruidicRitualGate(t *testing.T) {
	h, _, _ := newTestHerblore()
	h.questIsComplete = func(player *game.Player, key string) (bool, bool) {
		return false, true
	}
	p, sess := newTestPlayer("alice")
	give(p, idGrimyGuam, 1)
	if !h.cleanHerb(&plugins.PluginItemActionEvent{Player: p, ItemID: idGrimyGuam, Slot: 0}) {
		t.Fatalf("clean: not handled")
	}
	if got := countOf(p, idGrimyGuam); got != 1 {
		t.Errorf("grimy guam: got %d, want 1 (quest gate)", got)
	}
	if !sess.hasMessage("You must complete the Druidic Ritual quest to unlock the Herblore skill.") {
		t.Errorf("druidic message missing: %v", sess.messages)
	}
}

// ---- mixing ----

func TestMixUnfinishedAtOnce(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idCleanGuam, 1)
	give(p, idVialWater, 1)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idCleanGuam, UsedWithItemID: idVialWater})
	if got := countOf(p, idGuamVial); got != 1 {
		t.Errorf("guamvial: got %d, want 1", got)
	}
	if got := countOf(p, idCleanGuam); got != 0 {
		t.Errorf("clean guam left: got %d, want 0", got)
	}
	if !sess.hasMessage("You put the Guam Leaf into the vial of water.") {
		t.Errorf("unfinished message missing: %v", sess.messages)
	}
}

func TestMixFinishedMenu(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idGuamVial, 3)
	give(p, idEyeOfNewt, 3)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idGuamVial, UsedWithItemID: idEyeOfNewt})
	if sess.menu == nil {
		t.Fatalf("no creation menu opened")
	}
	if got := sess.menu.Title(); got != "How many do you wish to make?" {
		t.Errorf("menu title: got %q", got)
	}
	if got := sess.menuItem; got != idAttack3 {
		t.Errorf("menu item: got %d, want attack potion %d", got, idAttack3)
	}
	if got := sess.menu.Options().MaxAmount; got == nil || *got != 3 {
		t.Errorf("menu max amount: got %v, want 3", got)
	}
	// Nothing is made until the menu is confirmed.
	if got := countOf(p, idAttack3); got != 0 {
		t.Errorf("attack potions before confirm: got %d, want 0", got)
	}
}

func TestMixFinishedBatch(t *testing.T) {
	h, _, tm := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idGuamVial, 3)
	give(p, idEyeOfNewt, 3)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idGuamVial, UsedWithItemID: idEyeOfNewt})
	if sess.menu == nil {
		t.Fatalf("no creation menu opened")
	}
	sess.menu.Execute(idAttack3, 3)
	// Ticks 2: potions on ticks 1, 3, 5.
	driveTicks(tm, 5)
	if got := countOf(p, idAttack3); got != 3 {
		t.Errorf("attack potions: got %d, want 3", got)
	}
	if got := countOf(p, idGuamVial); got != 0 {
		t.Errorf("guamvial left: got %d, want 0", got)
	}
	// 25 tenths per potion truncates to 2 XP each: 6 total.
	if xp := p.Skills().Experience(game.SkillHerblore); xp != 6 {
		t.Errorf("mix XP: got %d, want 6", xp)
	}
	if !sess.hasMessage("You mix the eye of newt into your potion.") {
		t.Errorf("mix message missing: %v", sess.messages)
	}
}

func TestMixSingleAtOnce(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idGuamVial, 1)
	give(p, idEyeOfNewt, 1)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idGuamVial, UsedWithItemID: idEyeOfNewt})
	if got := countOf(p, idAttack3); got != 1 {
		t.Errorf("attack potions: got %d, want 1 (made at once)", got)
	}
}

func TestMixLevelGate(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 2)
	give(p, idGuamVial, 1)
	give(p, idEyeOfNewt, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idGuamVial, UsedWithItemID: idEyeOfNewt}
	h.useItems(ev)
	if !ev.Handled {
		t.Errorf("use not handled")
	}
	if got := countOf(p, idAttack3); got != 0 {
		t.Errorf("attack potions: got %d, want 0", got)
	}
	if !sess.hasMessage("You need a Herblore level of 3 to combine those.") {
		t.Errorf("level message missing: %v", sess.messages)
	}
}

func TestMixRepeatMessage(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 65)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idUnicornDust, UsedWithItemID: idSanfewStep1}
	h.useItems(ev)
	if !ev.Handled {
		t.Errorf("use not handled")
	}
	if !sess.hasMessage("I've already used this item in the mixture. I don't need to use it again.") {
		t.Errorf("repeat message missing: %v", sess.messages)
	}
}

func TestMixNoRecipeFallsThrough(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idEyeOfNewt, UsedWithItemID: idGarlic}
	h.useItems(ev)
	if ev.Handled {
		t.Errorf("unrelated pair handled, want fall-through")
	}
}

func TestMixBarbarianManualAtOnce(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 4)
	give(p, idAttack2, 1)
	give(p, idRoe, 1)
	// The barbarian Make-X setting is off (varbit 5983 = 0),
	// so the manual mix is made at once.
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idAttack2, UsedWithItemID: idRoe})
	if got := countOf(p, idBrutalAttack); got != 1 {
		t.Errorf("brutal attack: got %d, want 1 (made at once)", got)
	}
	if sess.menu != nil {
		t.Errorf("menu opened, want none (manual + Make-X off)")
	}
}

func TestMixBarbarianMakeXMenu(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 4)
	sess.varbits[barbarianMakeXVarbit] = 1
	give(p, idAttack2, 3)
	give(p, idRoe, 3)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idAttack2, UsedWithItemID: idRoe})
	if sess.menu == nil {
		t.Fatalf("no creation menu opened (Make-X on)")
	}
	if got := sess.menu.Title(); got != "How many do you wish to make?" {
		t.Errorf("menu title: got %q", got)
	}
}

func TestMixCapePathDead(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idGrimyGuam, 1)
	give(p, idVialWater, 1)
	// No skillcape:has-perk answerer, so the grimy-herb
	// cape path never matches and the pair falls through.
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idGrimyGuam, UsedWithItemID: idVialWater}
	h.useItems(ev)
	if ev.Handled {
		t.Errorf("grimy guam + vial handled, want fall-through (cape path dead)")
	}
	if got := countOf(p, idGuamVial); got != 0 {
		t.Errorf("guamvial: got %d, want 0", got)
	}
}

func TestMixGuthixBalanceFailsClosed(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 22)
	give(p, idRestore4, 1)
	give(p, idGarlic, 1)
	// No quest system answers quest:get-stage, so the stage
	// reads 0 and the 280-gated recipe can never be chosen.
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idRestore4, UsedWithItemID: idGarlic}
	h.useItems(ev)
	if !ev.Handled {
		t.Errorf("use not handled")
	}
	if got := countOf(p, idGuthixUnf4); got != 0 {
		t.Errorf("guthix unfinished: got %d, want 0 (stage gate)", got)
	}
	if !sess.hasMessage("Nothing interesting happens.") {
		t.Errorf("gate message missing: %v", sess.messages)
	}
}

func TestMixGuthixBalanceWithStage(t *testing.T) {
	h, _, _ := newTestHerblore()
	h.questGetStage = func(player *game.Player, key string) (int, bool) {
		return 280, true
	}
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillHerblore, 22)
	give(p, idRestore4, 1)
	give(p, idGarlic, 1)
	h.useItems(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idRestore4, UsedWithItemID: idGarlic})
	if got := countOf(p, idGuthixUnf4); got != 1 {
		t.Errorf("guthix unfinished: got %d, want 1 (stage 280)", got)
	}
}

// ---- grinding ----

func TestGrindHornLoop(t *testing.T) {
	h, _, tm := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idUnicornHorn, 3)
	give(p, idPestle, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idPestle, UsedWithItemID: idUnicornHorn}
	h.grind(ev)
	if !ev.Handled {
		t.Errorf("grind not handled")
	}
	// First grind at once; the next 2 ticks on, then every 3.
	if got := countOf(p, idUnicornDust); got != 1 {
		t.Fatalf("dust after first grind: got %d, want 1", got)
	}
	driveTicks(tm, 2)
	if got := countOf(p, idUnicornDust); got != 2 {
		t.Fatalf("dust after tick 2: got %d, want 2", got)
	}
	driveTicks(tm, 3)
	if got := countOf(p, idUnicornDust); got != 3 {
		t.Errorf("dust after tick 5: got %d, want 3", got)
	}
	if got := countOf(p, idUnicornHorn); got != 0 {
		t.Errorf("horns left: got %d, want 0", got)
	}
	if !sess.hasMessage("You grind the unicorn horn to dust.") {
		t.Errorf("grind message missing: %v", sess.messages)
	}
}

func TestGrindKnifeNoFeedback(t *testing.T) {
	h, _, tm := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idChocolateBar, 2)
	give(p, idKnife, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idKnife, UsedWithItemID: idChocolateBar}
	h.grind(ev)
	if !ev.Handled {
		t.Errorf("knife grind not handled")
	}
	if got := countOf(p, idChocolateDust); got != 1 {
		t.Fatalf("dust after first grind: got %d, want 1", got)
	}
	// The knife converts without the pestle's feedback: no
	// message, no sound, no animation.
	if sess.hasMessage("You grind the chocolate to dust.") {
		t.Errorf("knife grind sent the message, want silence")
	}
	if len(sess.sounds) != 0 {
		t.Errorf("knife grind sounds: got %v, want none", sess.sounds)
	}
	driveTicks(tm, 2)
	if got := countOf(p, idChocolateDust); got != 2 {
		t.Errorf("dust after tick 2: got %d, want 2", got)
	}
}

func TestGrindCrystalPrompt(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idCrystalShard, 20)
	give(p, idPestle, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idPestle, UsedWithItemID: idCrystalShard}
	h.grind(ev)
	if !ev.Handled {
		t.Errorf("crystal grind not handled")
	}
	if got := countOf(p, idCrystalDust); got != 0 {
		t.Errorf("dust before prompt: got %d, want 0", got)
	}
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatalf("no entered-amount action armed")
	}
	if sess.packets == 0 {
		t.Errorf("no prompt packet sent")
	}
	action.Execute(5)
	// 5 shards x 10 dust each.
	if got := countOf(p, idCrystalDust); got != 50 {
		t.Errorf("crystal dust: got %d, want 50", got)
	}
	if got := countOf(p, idCrystalShard); got != 15 {
		t.Errorf("shards left: got %d, want 15", got)
	}
}

func TestGrindCrystalPromptClampsToHeld(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idCrystalShard, 3)
	give(p, idPestle, 1)
	h.grind(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idPestle, UsedWithItemID: idCrystalShard})
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatalf("no entered-amount action armed")
	}
	action.Execute(28)
	if got := countOf(p, idCrystalDust); got != 30 {
		t.Errorf("crystal dust: got %d, want 30 (clamped to 3 held)", got)
	}
}

func TestGrindLavaScaleDiaryBonus(t *testing.T) {
	h, _, _ := newTestHerblore()
	h.diaryIsComplete = func(player *game.Player, diary, tier string) (bool, bool) {
		return true, true
	}
	p, _ := newTestPlayer("alice")
	give(p, idLavaScale, 1)
	give(p, idPestle, 1)
	h.grind(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idPestle, UsedWithItemID: idLavaScale})
	got := countOf(p, idLavaShard)
	// One roll in [3,6], x1.5 floored: 4..9.
	if got < 4 || got > 9 {
		t.Errorf("lava shards with diary: got %d, want 4..9", got)
	}
}

// ---- coconut ----

func TestCoconutSplitLoop(t *testing.T) {
	h, _, tm := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idCoconut, 3)
	give(p, idHammer, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idHammer, UsedWithItemID: idCoconut}
	h.coconutUse(ev)
	if !ev.Handled {
		t.Errorf("coconut split not handled")
	}
	if got := countOf(p, idCoconutHalf); got != 1 {
		t.Fatalf("halves after first split: got %d, want 1", got)
	}
	driveTicks(tm, 2)
	if got := countOf(p, idCoconutHalf); got != 3 {
		t.Errorf("halves after 2 ticks: got %d, want 3", got)
	}
	if got := countOf(p, idCoconut); got != 0 {
		t.Errorf("coconuts left: got %d, want 0", got)
	}
}

func TestCoconutSplitFreeToPlayRefuses(t *testing.T) {
	h, _, _ := newTestHerblore()
	h.members = false
	p, sess := newTestPlayer("alice")
	give(p, idCoconut, 1)
	give(p, idHammer, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idHammer, UsedWithItemID: idCoconut}
	h.coconutUse(ev)
	if !ev.Handled {
		t.Errorf("coconut split not handled")
	}
	if got := countOf(p, idCoconutHalf); got != 0 {
		t.Errorf("halves: got %d, want 0 (F2P)", got)
	}
	if !sess.hasMessage("To use this item please login to a members' world.") {
		t.Errorf("members message missing: %v", sess.messages)
	}
}

func TestCoconutMilk(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idCoconutHalf, 1)
	give(p, idVialEmpty, 1)
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: idCoconutHalf, UsedWithItemID: idVialEmpty, UsedItemSlot: 0, UsedWithItemSlot: 1}
	h.coconutUse(ev)
	if !ev.Handled {
		t.Errorf("milk pour not handled")
	}
	if got := countOf(p, idCoconutMilk); got != 1 {
		t.Errorf("coconut milk: got %d, want 1", got)
	}
	if got := countOf(p, idCoconutShell); got != 1 {
		t.Errorf("coconut shell: got %d, want 1", got)
	}
}

// ---- silver ----

func TestSilverGrind(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, sess := newTestPlayer("alice")
	give(p, idSilverBar, 2)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: idGrinder, ItemID: idSilverBar}
	h.useOnGrinder(ev)
	if !ev.Handled {
		t.Errorf("silver grind not handled")
	}
	if got := countOf(p, idSilverDust); got != 1 {
		t.Errorf("silver dust: got %d, want 1", got)
	}
	if got := countOf(p, idSilverBar); got != 1 {
		t.Errorf("silver bars left: got %d, want 1", got)
	}
	if !sess.hasMessage("You grind the silver bar into dust.") {
		t.Errorf("silver message missing: %v", sess.messages)
	}
	// The loader object works too.
	ev2 := &plugins.ItemOnObjectEvent{Player: p, ObjectID: idGrinderLoader, ItemID: idSilverBar}
	h.useOnGrinder(ev2)
	if got := countOf(p, idSilverDust); got != 2 {
		t.Errorf("silver dust after loader: got %d, want 2", got)
	}
}

func TestSilverGrindWrongObject(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	give(p, idSilverBar, 1)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 1234, ItemID: idSilverBar}
	h.useOnGrinder(ev)
	if ev.Handled {
		t.Errorf("silver grind on another object handled, want fall-through")
	}
	if got := countOf(p, idSilverDust); got != 0 {
		t.Errorf("silver dust: got %d, want 0", got)
	}
}

// ---- answerers ----

func TestAnswerClean(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	ev := &HerbloreCleanEvent{Player: p, GrimyID: idGrimyGuam}
	h.answerClean(ev)
	if ev.Clean != idCleanGuam || ev.Level != 3 || ev.XPTenths != 25 {
		t.Errorf("clean answer: got clean=%d level=%d xp=%d, want %d/3/25", ev.Clean, ev.Level, ev.XPTenths, idCleanGuam)
	}
	unknown := &HerbloreCleanEvent{Player: p, GrimyID: idEyeOfNewt}
	h.answerClean(unknown)
	if unknown.Clean != 0 {
		t.Errorf("clean answer for a non-herb: got %d, want 0", unknown.Clean)
	}
	h.answerClean("not a request")
	h.answerClean(nil)
	h.answerClean((*HerbloreCleanEvent)(nil))
}

func TestAnswerUnfinished(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	water := &HerbloreUnfinishedEvent{Player: p, HerbID: idCleanGuam, BaseID: 0}
	h.answerUnfinished(water)
	if water.Potion != idGuamVial {
		t.Errorf("unfinished (default base): got %d, want %d", water.Potion, idGuamVial)
	}
	blood := &HerbloreUnfinishedEvent{Player: p, HerbID: idCleanGuam, BaseID: idVialBlood}
	h.answerUnfinished(blood)
	if blood.Potion != 0 {
		t.Errorf("unfinished (blood): got %d, want 0 (guam has no blood unfinished)", blood.Potion)
	}
	h.answerUnfinished("not a request")
	h.answerUnfinished(nil)
}

func TestAnswerHerbs(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	ev := &HerbloreHerbsEvent{Player: p}
	h.answerHerbs(ev)
	if len(ev.Herbs) != 1 {
		t.Fatalf("herbs answer: got %d, want 1", len(ev.Herbs))
	}
	if ev.Herbs[0].GrimyID != idGrimyGuam || ev.Herbs[0].CleanID != idCleanGuam {
		t.Errorf("herbs answer: got %+v", ev.Herbs[0])
	}
	h.answerHerbs("not a request")
	h.answerHerbs(nil)
}

// ---- XP truncation ----

func TestGrantXpTruncatesFractional(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("alice")
	// A divine potion pays 0.5 XP in TS; Go truncates to 0.
	h.grantXp(p, 5)
	if xp := p.Skills().Experience(game.SkillHerblore); xp != 0 {
		t.Errorf("grant 5 tenths: got %d XP, want 0", xp)
	}
	// 400 tenths at x1.025 reads 409.999... in float64; the
	// +1e-6 epsilon pays 41, not 40 (the Phase 53 fix).
	h.grantXp(p, 410)
	if xp := p.Skills().Experience(game.SkillHerblore); xp != 41 {
		t.Errorf("grant 410 tenths: got %d XP, want 41", xp)
	}
}

func TestDoses(t *testing.T) {
	p, _ := newTestPlayer("alice")
	if got := doses(p, idAttack3); got != 3 {
		t.Errorf("doses attack(3): got %d, want 3", got)
	}
	if got := doses(p, idGuamVial); got != 1 {
		t.Errorf("doses guamvial: got %d, want 1", got)
	}
}
