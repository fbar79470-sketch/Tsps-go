package tutorialisland

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	varps    map[int]int
	varbits  map[int]int
	scripts  []int
	subs     []int
	closed   []int
	packets  int
	ifaces   []int
}

func (f *fakeSession) SendPacket([]byte)                 { f.packets++ }
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarp(id, value int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = value
}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) SendSubInterface(uid, group, typ int) { f.subs = append(f.subs, group) }
func (f *fakeSession) CloseSubInterface(uid int)            { f.closed = append(f.closed, uid) }
func (f *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) SendInterface(id int)                       { f.ifaces = append(f.ifaces, id) }
func (f *fakeSession) SendInterfaceDisplayState(int, bool)        {}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *fakeSession) SendGameframeTabSetup(int)                  {}
func (f *fakeSession) SendInterfaceRemoval()                      {}
func (f *fakeSession) SendSound(int, int, int)                    {}

func setup(t *testing.T) (*plugins.Hub, *game.TaskManager) {
	t.Helper()
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{
		MembersWorld: true,
		Switches:     map[string]bool{"TutorialIsland": true},
	})
	tm := game.NewTaskManager()
	hub.SetTaskManager(tm)
	hub.Load()
	if len(hub.Loaded()) != 1 {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	return hub, tm
}

type fakeItemDefs struct{}

func (fakeItemDefs) IsStackable(id int) bool {
	switch id {
	case itemBronzeArrow, itemAirRune, itemMindRune, itemWaterRune, itemEarthRune, itemBodyRune, coinsItem:
		return true
	}
	return false
}
func (fakeItemDefs) IsNoted(int) bool          { return false }
func (fakeItemDefs) WeightGrams(int) int       { return 0 }
func (fakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (fakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (fakeItemDefs) Requirements(int) []int    { return nil }
func (fakeItemDefs) CombatRequirement(int) int { return 0 }
func (fakeItemDefs) IsTradeable(int) bool      { return false }
func (fakeItemDefs) IsSellable(int) bool       { return false }
func (fakeItemDefs) IsDropable(int) bool       { return false }
func (fakeItemDefs) UnNote(id int) int         { return id }
func (fakeItemDefs) PlaceholderID(int) int     { return -1 }
func (fakeItemDefs) ItemName(int) string       { return "" }
func (fakeItemDefs) IsMembersItem(int) bool    { return false }
func (fakeItemDefs) ItemExamine(int) string    { return "" }

func newPlayer(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetItemDefinitions(fakeItemDefs{})
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

var testCycle int64

func tick(tm *game.TaskManager, n int) {
	for i := 0; i < n; i++ {
		testCycle++
		tm.Process(testCycle)
	}
}

func TestPluginOffByDefault(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	hub.Load()
	if len(hub.Loaded()) != 0 {
		t.Fatalf("loaded = %v, want none (upstream ships off)", hub.Loaded())
	}
}

func TestProgressLegacyMigrationAndAdvance(t *testing.T) {
	setup(t)
	p, _ := newPlayer("legacy", game.Location{X: 3094, Y: 3104})
	if shared.progress(p) != -1 || shared.isActive(p) {
		t.Fatal("no progress should be inactive")
	}
	p.SetAttribute(legacyStageAttr, 10)
	if got := shared.progress(p); got != 70 {
		t.Fatalf("legacy 10 -> %d, want 70", got)
	}
	if !shared.advance(p, stepLightFire) || shared.progress(p) != stepLightFire {
		t.Fatal("advance failed")
	}
	if shared.advance(p, stepChopTree) {
		t.Fatal("advance backwards should fail")
	}
	if !shared.advanceFrom(p, stepLightFire, stepCookShrimp) {
		t.Fatal("advanceFrom failed")
	}
	p.Profile = "league"
	if shared.progress(p) != -1 {
		t.Fatal("league should not participate")
	}
}

func TestNewAccountLoginAndExperience(t *testing.T) {
	_, tm := setup(t)
	p, sess := newPlayer("newbie", game.Location{X: 3089, Y: 3524})
	shared.onLogin(&plugins.PlayerLoginEvent{Player: p, Username: "newbie", IsNewAccount: true})
	if shared.progress(p) != stepPastExperience {
		t.Fatalf("progress = %d", shared.progress(p))
	}
	if p.Location() != (game.Location{X: tutorialSpawnX, Y: tutorialSpawnY}) {
		t.Fatalf("loc = %v", p.Location())
	}
	// First process tick applies UI: experience interface opens.
	shared.applyUI(p)
	found := false
	for _, id := range sess.ifaces {
		if id == ifaceExperience {
			found = true
		}
	}
	if !found {
		t.Fatalf("experience interface not opened, ifaces=%v", sess.ifaces)
	}
	shared.onExperience(&plugins.InterfaceActionClickEvent{Player: p, Action: 2})
	if shared.progress(p) != stepGielinorTalk {
		t.Fatalf("progress = %d, want GIELINOR_TALK", shared.progress(p))
	}
	if p.GetAttribute(experienceAttribute) != "returning" {
		t.Fatalf("experience = %v", p.GetAttribute(experienceAttribute))
	}
	if sess.varps[varpProgress] != stepGielinorTalk {
		t.Fatalf("varp 281 = %d", sess.varps[varpProgress])
	}
	tick(tm, 2)
}

func TestVariantAndHandOutFlow(t *testing.T) {
	setup(t)
	p, _ := newPlayer("flow", game.Location{X: 3094, Y: 3104})
	p.SetAttribute(progressAttribute, stepSurvivalTalk)
	if v := shared.variantFor(p, idsSurvival[0]); v != "survival-expert-talking-to-the-survival-expert" {
		t.Fatalf("variant = %q", v)
	}
	shared.grantNamed(p, "The Survival Expert gives you a small fishing net.")
	if shared.progress(p) != stepOpenInventory || !hasItem(p, itemSmallFishingNet) {
		t.Fatalf("progress=%d net=%v", shared.progress(p), hasItem(p, itemSmallFishingNet))
	}
	// Tab click completes OPEN_INVENTORY.
	shared.onTabClicked(p, inventoryTab)
	if shared.progress(p) != stepFish {
		t.Fatalf("progress = %d, want FISH", shared.progress(p))
	}
	// Chef flour/water hand-out + dough.
	p.SetAttribute(progressAttribute, stepMakeDough)
	shared.grantNamed(p, "gives you a pot of flour")
	shared.grantNamed(p, "gives you a bucket of water")
	if !shared.makeDough(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: itemPotOfFlour3, UsedWithItemID: itemBucketOfWater}) {
		t.Fatal("makeDough refused")
	}
	if shared.progress(p) != stepBakeBread || p.Inventory().GetAmount(itemBreadDough) != 1 {
		t.Fatalf("progress=%d dough=%d", shared.progress(p), p.Inventory().GetAmount(itemBreadDough))
	}
	// Conditions.
	p.SetAttribute(progressAttribute, stepMakeDough)
	if ans := shared.answerCondition(p, idsChef[0], "If the player only has flour:"); ans == nil || *ans {
		t.Fatalf("only-flour answer = %v", ans)
	}
	if ans := shared.answerCondition(p, idsChef[0], "unrelated prose"); ans != nil {
		t.Fatalf("unrelated answer = %v", ans)
	}
}

func TestSkillsActions(t *testing.T) {
	_, tm := setup(t)
	p, _ := newPlayer("skills", game.Location{X: 3094, Y: 3095})
	p.SetAttribute(progressAttribute, stepFish)
	p.Inventory().Adds(itemSmallFishingNet, 1)
	if !shared.fish(&plugins.NpcInteractionEvent{Player: p, NpcID: npcFishingSpot}) {
		t.Fatal("fish refused")
	}
	tick(tm, 8)
	if p.Inventory().GetAmount(itemRawShrimps3) != 1 || shared.progress(p) != stepOpenSkills {
		t.Fatalf("shrimp=%d progress=%d", p.Inventory().GetAmount(itemRawShrimps3), shared.progress(p))
	}
	// Chop + light + cook.
	p.SetAttribute(progressAttribute, stepChopTree)
	p.Inventory().Adds(itemBronzeAxe, 1)
	p.Inventory().Adds(itemTinderbox, 1)
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: objTree46, Location: game.Location{X: 3099, Y: 3095}}
	shared.chop(p, ev)
	tick(tm, 7)
	if p.Inventory().GetAmount(itemLogs3) != 1 || shared.progress(p) != stepLightFire {
		t.Fatalf("logs=%d progress=%d", p.Inventory().GetAmount(itemLogs3), shared.progress(p))
	}
	if !shared.lightFire(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: itemTinderbox, UsedWithItemID: itemLogs3}) {
		t.Fatal("lightFire refused")
	}
	tick(tm, 10)
	if shared.progress(p) != stepCookShrimp {
		t.Fatalf("progress=%d, want COOK_SHRIMP", shared.progress(p))
	}
	if !shared.cookShrimp(&plugins.ItemOnObjectEvent{Player: p, ItemID: itemRawShrimps3}) {
		t.Fatal("cookShrimp refused")
	}
	tick(tm, 5)
	if p.Inventory().GetAmount(itemShrimps) != 1 || shared.progress(p) != stepSurvivalGate {
		t.Fatalf("shrimps=%d progress=%d", p.Inventory().GetAmount(itemShrimps), shared.progress(p))
	}
	// Mine tin+copper, smelt.
	p.SetLocation(game.Location{X: 3075, Y: 9504})
	p.SetAttribute(progressAttribute, stepMineTin)
	p.Inventory().Adds(itemBronzePickaxe, 1)
	shared.mine(p, &plugins.ObjectInteractionEvent{Player: p, ObjectID: objTinRock, Location: p.Location()})
	tick(tm, 7)
	if shared.progress(p) != stepMineCopper {
		t.Fatalf("progress=%d, want MINE_COPPER", shared.progress(p))
	}
	shared.mine(p, &plugins.ObjectInteractionEvent{Player: p, ObjectID: objCopperRock, Location: p.Location()})
	tick(tm, 7)
	if shared.progress(p) != stepSmelt {
		t.Fatalf("progress=%d, want SMELT", shared.progress(p))
	}
	shared.smelt(p, &plugins.ObjectInteractionEvent{Player: p, ObjectID: objFurnace7, Location: p.Location()})
	tick(tm, 5)
	if p.Inventory().GetAmount(itemBronzeBar) != 1 || shared.progress(p) != stepBarSmelted {
		t.Fatalf("bar=%d progress=%d", p.Inventory().GetAmount(itemBronzeBar), shared.progress(p))
	}
}

func TestCombatStepsAndKeepAlive(t *testing.T) {
	hub, tm := setup(t)
	p, _ := newPlayer("fighter", game.Location{X: 3110, Y: 9518})
	p.SetAttribute(progressAttribute, stepAttackRat)
	rat := game.NewNPC(npcRat, game.Location{X: 3109, Y: 9518})
	hub.EmitNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: rat, NpcID: npcRat})
	if shared.progress(p) != stepRatKilled {
		t.Fatalf("progress=%d, want RAT_KILLED", shared.progress(p))
	}
	// Wind Strike on chicken -> LEAVE_TALK a tick later.
	p.SetAttribute(progressAttribute, stepCastWindStrike)
	chicken := game.NewNPC(npcChicken, game.Location{X: 3110, Y: 9518})
	p.GetCombat()
	chicken.GetCombat()
	hub.EmitCombatHitRoll(&plugins.CombatHitRollEvent{
		Attacker: &p.Mobile, Target: &chicken.Mobile, CombatType: plugins.CombatTypeMagic,
	})
	if shared.progress(p) != stepWindStrikeCast {
		t.Fatalf("progress=%d, want WIND_STRIKE_CAST", shared.progress(p))
	}
	tick(tm, 2)
	if shared.progress(p) != stepLeaveTalk {
		t.Fatalf("progress=%d, want LEAVE_TALK", shared.progress(p))
	}
	// Keep alive + level cap.
	ev := &plugins.PlayerBeforeDeathEvent{Player: p}
	if !hub.EmitPlayerBeforeDeath(ev) || !ev.PreventDeath {
		t.Fatal("keepAlive did not prevent death")
	}
	if p.Skills().CurrentLevel(game.SkillHitpoints) != 1 {
		t.Fatalf("hp = %d", p.Skills().CurrentLevel(game.SkillHitpoints))
	}
	p.Skills().SetCurrentLevel(game.SkillFishing, 3, false)
	allow, _ := hub.EmitCanGainExperience(p, game.SkillFishing, 10)
	if allow == nil || *allow {
		t.Fatal("level cap did not deny xp at level 3")
	}
	// Teleport blocked until HOME_TELEPORT.
	tpAllow := hub.EmitCanTeleport(p, 0, game.Location{X: 3222, Y: 3218}, "home")
	if tpAllow == nil || *tpAllow {
		t.Fatal("teleport not blocked on island")
	}
	p.SetAttribute(progressAttribute, stepHomeTeleport)
	tpAllow2 := hub.EmitCanTeleport(p, 0, game.Location{X: 3222, Y: 3218}, "home")
	if tpAllow2 != nil && !*tpAllow2 {
		t.Fatal("home teleport blocked at HOME_TELEPORT")
	}
}

func TestCompleteStarterKitAndBankCoins(t *testing.T) {
	setup(t)
	p, _ := newPlayer("leaver", game.Location{X: lumbridgeX, Y: lumbridgeY})
	p.SetAttribute(progressAttribute, stepHomeTeleport)
	p.Inventory().Adds(995, 500)
	shared.complete(p)
	if shared.progress(p) != stepCompleted {
		t.Fatalf("progress=%d", shared.progress(p))
	}
	if p.Inventory().GetAmount(995) != 0 {
		t.Fatal("coins not cleared")
	}
	for _, item := range []int{itemBronzeAxe, itemBronzePickaxe, itemTinderbox, itemSmallFishingNet,
		itemShrimps, itemBronzeDagger, itemBronzeShort, itemWoodenShield, itemShortbow, itemBucket, itemPot, itemBread} {
		if p.Inventory().GetAmount(item) != 1 {
			t.Fatalf("starter item %d amount = %d", item, p.Inventory().GetAmount(item))
		}
	}
	if p.Inventory().GetAmount(itemBronzeArrow) != 25 || p.Inventory().GetAmount(itemAirRune) != 25 ||
		p.Inventory().GetAmount(itemMindRune) != 15 || p.Inventory().GetAmount(itemWaterRune) != 6 {
		t.Fatal("starter stacks wrong")
	}
	if p.Bank(0).GetAmount(coinsItem) != bankCoins {
		t.Fatalf("bank coins = %d", p.Bank(0).GetAmount(coinsItem))
	}
	shared.giveBankCoins(p)
	if p.Bank(0).GetAmount(coinsItem) != bankCoins {
		t.Fatal("bank coins given twice")
	}
}

func TestDoorStepAndExits(t *testing.T) {
	setup(t)
	p, sess := newPlayer("doors", game.Location{X: 3098, Y: 3107})
	p.SetAttribute(progressAttribute, stepGielinorDoor)
	// Exit refusal before the step.
	p.SetAttribute(progressAttribute, stepGielinorTalk)
	doorLoc := game.Location{X: 3098, Y: 3107}
	ev := &plugins.ObjectInteractionEvent{Player: p, Object: game.NewGameObject(objDoor223, doorLoc, 0, 0, nil), ObjectID: objDoor223, Location: doorLoc}
	// registerPaths handler is on the hub; call the exit logic via emit.
	shared.api.EmitObjectInteraction(ev)
	if !ev.Handled || len(sess.messages) == 0 {
		t.Fatalf("exit not refused: handled=%v messages=%v", ev.Handled, sess.messages)
	}
	// marks() geometry.
	if !marks(stepGielinorDoor, game.Location{X: 3098, Y: 3107}) {
		t.Fatal("door tile not marked")
	}
	if marks(stepGielinorDoor, game.Location{X: 3105, Y: 3107}) {
		t.Fatal("far tile marked")
	}
	if len(steps) != 65 || len(passages) != 10 {
		t.Fatalf("steps=%d passages=%d", len(steps), len(passages))
	}
}
