package magearena

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	varbits  map[int]int
	menu     *game.CreationMenu
	graphics []int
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
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) SendInterfaceRemoval() {}
func (f *fakeSession) SendGraphic(id, _, _, _, _, _ int) {
	f.graphics = append(f.graphics, id)
}
func (f *fakeSession) CloseCreationMenu() {}
func (f *fakeSession) SendCreationMenu(menu *game.CreationMenu, _ func(int) string, _ int, _ bool) {
	f.menu = menu
}

func newPlayer(loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc)
	sess := &fakeSession{}
	p.Session = sess
	p.GetCombat()
	return p, sess
}

// testShared builds a shared with fake seams and both quests
// registered (nil Api: PersistAttribute no-ops).
func testShared(t *testing.T) *shared {
	t.Helper()
	s := newShared()
	s.rand = func(n int) int { return 0 }
	s.cycle = func() int64 { return 1000 }
	s.emit = func(string, any) {}
	started, complete := stageStarted, stageCompleteI
	s.questI = quests.RegisterQuest(nil, quests.QuestDef{
		Key: "mage_arena_i", Name: "Mage Arena I", VarpID: progressVarpI, HasVarp: true,
		StartedValue: &started, CompletionValue: &complete, BuildJournal: s.buildJournalI,
	})
	startedII, completeII := stageIIStarted, stageIIComplete
	s.questII = quests.RegisterQuest(nil, quests.QuestDef{
		Key: "mage_arena_ii", Name: "Mage Arena II", VarbitID: progressVarbitII, HasVarbit: true,
		StartedValue: &startedII, CompletionValue: &completeII, BuildJournal: buildJournalII,
	})
	return s
}

func TestSpellsChargingAndGate(t *testing.T) {
	s := testShared(t)
	arena := game.Location{X: 3100, Y: 3930, Z: 0}
	p, sess := newPlayer(arena)
	g := godByKey("saradomin")

	// Locked outside the arena, throttled message.
	outside, outSess := newPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	event := &plugins.SpellDisabledEvent{Player: outside, SpellID: g.spellID}
	s.spellDisabled(event)
	if event.Disabled == nil || !*event.Disabled || len(outSess.messages) != 1 {
		t.Fatalf("locked cast: disabled=%v messages=%v", event.Disabled, outSess.messages)
	}
	event2 := &plugins.SpellDisabledEvent{Player: outside, SpellID: g.spellID}
	s.spellDisabled(event2)
	if len(outSess.messages) != 1 {
		t.Fatalf("refusal not throttled: %v", outSess.messages)
	}
	// Inside the arena the cast is allowed.
	inside := &plugins.SpellDisabledEvent{Player: p, SpellID: g.spellID}
	s.spellDisabled(inside)
	if inside.Disabled != nil {
		t.Fatal("arena cast disabled")
	}

	// 100 awards unlock; the 100th announces.
	p.SetAttribute(g.counter, 99)
	if !s.awardCast(p, g) || chargeOf(p, g) != 100 {
		t.Fatal("100th cast did not count")
	}
	if len(sess.messages) != 1 || !strings.Contains(sess.messages[0], "outside of the Mage Arena") {
		t.Fatalf("unlock message = %v", sess.messages)
	}
	if s.awardCast(p, g) {
		t.Fatal("cast counted past 100")
	}
	unlocked := &plugins.SpellDisabledEvent{Player: p, SpellID: g.spellID}
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	s.spellDisabled(unlocked)
	if unlocked.Disabled != nil {
		t.Fatal("unlocked cast disabled outside")
	}
}

func TestJournals(t *testing.T) {
	s := testShared(t)
	p, _ := newPlayer(game.Location{})
	if got := s.buildJournalI(p, nil, 0, nil); len(got) != 2 {
		t.Fatalf("journal stage 0 = %v", got)
	}
	if got := s.buildJournalI(p, nil, 3, nil); len(got) != 4 {
		t.Fatalf("journal stage 3 = %v", got)
	}
	done := s.buildJournalI(p, nil, stageCompleteI, nil)
	if done[len(done)-1] != "<col=ff0000>MINIQUEST COMPLETE!" {
		t.Fatalf("journal complete = %v", done)
	}
	if got := buildJournalII(p, nil, stageIIHunting, nil); len(got) != 1 || got[0] != journalIIHunt {
		t.Fatalf("journal II hunting = %v", got)
	}
	if got := buildJournalII(p, nil, stageIIComplete, nil); len(got) != 4 {
		t.Fatalf("journal II complete = %v", got)
	}
}

func TestDuelAdvanceAndProtection(t *testing.T) {
	s := testShared(t)
	p, _ := newPlayer(arenaArrival)
	s.questI.SetStage(p, stageStarted)
	var spawned []*game.NPC
	s.spawn = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		spawned = append(spawned, npc)
		return npc
	}
	var tasks []*game.Task
	s.submit = func(task *game.Task) { tasks = append(tasks, task) }
	s.remove = func(*game.NPC) bool { return true }
	p.SetRegistered(true)

	s.startFight(&plugins.ZoneEvent{Player: p})
	if len(spawned) != 1 || spawned[0].ID != 1605 {
		t.Fatalf("duel spawn = %v", spawned)
	}
	npc := spawned[0]

	// Non-magic damage from the owner is zeroed; magic passes.
	damage := game.NewHitDamage(10, game.HitMaskRed)
	s.protectDuel(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &npc.Mobile,
		CombatType: plugins.CombatTypeMelee, Damage: damage,
	})
	if damage.Damage() != 0 {
		t.Fatal("melee hit on Kolodion not zeroed")
	}
	damage2 := game.NewHitDamage(10, game.HitMaskRed)
	s.protectDuel(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &npc.Mobile,
		CombatType: plugins.CombatTypeMagic, Damage: damage2,
	})
	if damage2.Damage() != 10 {
		t.Fatal("magic hit on Kolodion zeroed")
	}

	// Each form death advances and transforms; the fifth ends
	// the duel back at the bank.
	for form := 0; form < 5; form++ {
		event := &plugins.NpcBeforeDeathEvent{NPC: npc}
		s.advanceForm(event)
		if !event.PreventDeath {
			t.Fatal("form death not prevented")
		}
	}
	if s.stageI(p) != stageDuelWon {
		t.Fatalf("stage after duel = %d", s.stageI(p))
	}
	if p.Location() != bankReturn {
		t.Fatalf("player not returned to bank: %v", p.Location())
	}
	if len(s.duels) != 0 {
		t.Fatal("duel not cleared")
	}
}

func TestStatues(t *testing.T) {
	s := testShared(t)
	p, sess := newPlayer(game.Location{X: 2500, Y: 4719, Z: 0})
	var tasks []*game.Task
	s.submit = func(task *game.Task) { tasks = append(tasks, task) }
	runTasks := func() {
		for len(tasks) > 0 {
			task := tasks[0]
			tasks = tasks[1:]
			task.Action(0)
		}
	}

	// Before the duel: refused.
	if !s.prayAt(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 2873}) {
		t.Fatal("statue click not claimed")
	}
	if len(sess.messages) != 1 {
		t.Fatalf("refusal messages = %v", sess.messages)
	}

	// After the duel: first cape on the floor, stage 7.
	s.questI.SetStage(p, stageDuelWon)
	var dropped []game.Item
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, _ game.Location, _ *game.Player) {
		dropped = append(dropped, item)
	}
	defer func() { game.Hooks.DropGroundItem = old }()
	s.prayAt(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 2873})
	runTasks()
	if len(dropped) != 1 || dropped[0].ID() != saradominCapeID {
		t.Fatalf("floor cape = %v", dropped)
	}
	if s.stageI(p) != stageCapeChosen {
		t.Fatalf("stage after cape = %d", s.stageI(p))
	}
	query := &game.MageArenaCapeReceivedPayload{Player: p}
	s.capeReceived(query)
	if query.Received == nil || !*query.Received {
		t.Fatal("cape-received not answered true")
	}

	// Later prayers ask how many; the menu pays into the pack.
	s.prayAt(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 2874})
	runTasks()
	if sess.menu == nil {
		t.Fatal("take menu not sent")
	}
	if sess.menu.Options().Mode != takeMenuMode {
		t.Fatalf("menu mode = %d", sess.menu.Options().Mode)
	}
	sess.menu.Execute(zamorakCapeID, 3)
	if p.Inventory().GetAmount(zamorakCapeID) != 3 {
		t.Fatalf("pack capes = %d", p.Inventory().GetAmount(zamorakCapeID))
	}
}

func TestLeversAndPools(t *testing.T) {
	s := testShared(t)
	p, sess := newPlayer(game.Location{X: 3105, Y: 3957, Z: 0})

	// Arena lever refuses before the duel is started (dialogue
	// opens; no teleport).
	if !s.pullLever(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: arenaLeverToInside,
		Location: game.Location{X: 3105, Y: 3958, Z: 0},
	}) {
		t.Fatal("lever click not claimed")
	}
	// Bank pool refuses before Kolodion is beaten.
	s.stepIntoPool(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: bankPool, Location: game.Location{X: 2541, Y: 4717, Z: 0},
	})
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "defeat Kolodion") {
			found = true
		}
	}
	if !found {
		t.Fatalf("pool refusal missing: %v", sess.messages)
	}
	// Unknown lever/pool fall through.
	if s.pullLever(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 5959}) {
		t.Fatal("bank lever claimed by Mage Arena")
	}
	if s.stepIntoPool(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 1234}) {
		t.Fatal("unknown pool claimed")
	}
	// Step shapes carry the destinations.
	steps := leverSteps(arenaLevers[arenaLeverToInside], game.Location{})
	if len(steps) != 12 {
		t.Fatalf("lever steps = %d", len(steps))
	}
	if got := poolSteps(bankPool, game.Location{X: 2541, Y: 4717, Z: 0}); len(got) != 8 {
		t.Fatalf("pool steps = %d", len(got))
	}
}

func TestBattleMages(t *testing.T) {
	s := testShared(t)
	p, _ := newPlayer(game.Location{X: 3100, Y: 3930, Z: 0})
	mage := game.NewNPC(battleMageSaradomin, game.Location{X: 3101, Y: 3930, Z: 0})
	mage.GetCombat()

	// Patching installs aggression once.
	s.patchBattleMage(mage)
	if !mage.Definition().IsAggressive() || mage.Definition().BuildsAggressionTolerance() {
		t.Fatal("battle mage not aggressive after patch")
	}
	s.patchBattleMage(mage)

	// Wearing the Saradomin cape excludes aggression.
	p.Equipment().Set(game.CapeSlot, game.NewItem(saradominCapeID, 1))
	event := &plugins.CanAttackEvent{Attacker: &mage.Mobile, Target: &p.Mobile}
	s.keepDuelSeparate(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("cape wearer still aggressed")
	}
	// Without the cape (and no duel) it may attack.
	p.Equipment().Set(game.CapeSlot, game.NewItem(-1, 0))
	event2 := &plugins.CanAttackEvent{Attacker: &mage.Mobile, Target: &p.Mobile}
	s.keepDuelSeparate(event2)
	if event2.Allow != nil {
		t.Fatal("battle mage blocked without cape/duel")
	}
	// An unfinished duel excludes both directions.
	s.questI.SetStage(p, stageStarted)
	event3 := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &mage.Mobile}
	s.keepDuelSeparate(event3)
	if event3.Allow == nil || *event3.Allow {
		t.Fatal("duellist may attack battle mage")
	}
}

type fakeDefinition struct{ name string }

func (d fakeDefinition) ID() int            { return kolodionNPCID }
func (d fakeDefinition) Name() string       { return d.name }
func (d fakeDefinition) Actions() []string  { return nil }
func (d fakeDefinition) Size() int          { return 1 }
func (d fakeDefinition) IsAttackable() bool { return true }

func TestKolodionVariantsAndConditions(t *testing.T) {
	s := testShared(t)
	p, sess := newPlayer(game.Location{})
	ctx := &plugins.NpcDialogueContext{
		Player: p, NpcID: kolodionNPCID, Definition: fakeDefinition{kolodionName},
	}
	// No cape yet: no variant (MageArenaI owns the talk).
	if s.pickVariant(ctx) != nil {
		t.Fatal("variant picked before cape")
	}
	p.SetAttribute(capeReceivedAttribute, true)
	if got := s.pickVariant(ctx); got == nil || got.Variant != variantStart {
		t.Fatalf("start variant = %+v", got)
	}
	s.chooseOption(&game.NpcDialogueChoiceEvent{
		Player: p, DefinitionName: kolodionName, Option: acceptOption,
	})
	if s.stageII(p) != stageIIStarted {
		t.Fatal("accept did not start MA2")
	}
	if got := s.pickVariant(ctx); got.Variant != variantAgain {
		t.Fatalf("again variant = %s", got.Variant)
	}

	// Symbol hand-out moves to hunting with an item box.
	action := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: kolodionName, Kind: "message", Text: symbolHanded,
	}
	s.runAction(action)
	if !action.Handled || action.Box == nil || p.Inventory().GetAmount(enchantedSymbol) != 1 {
		t.Fatal("symbol not handed over")
	}
	if s.stageII(p) != stageIIHunting {
		t.Fatal("symbol did not start the hunt")
	}

	// Conditions: cast tiers and mastery.
	cond := func(text string) *bool {
		return s.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: *ctx, Text: text,
		})
	}
	if got := cond("If player has cast Saradomin Strike less than 51 times:"); got == nil || !*got {
		t.Fatal("cast tier condition wrong at 0")
	}
	p.SetAttribute(godByKey("saradomin").counter, 95)
	if got := cond("If player has cast Saradomin Strike at least 90 times:"); got == nil || !*got {
		t.Fatal("cast tier 90 wrong at 95")
	}
	if got := cond("If player has cast Saradomin Strike at least 51 times:"); got == nil || *got {
		t.Fatal("cast tier ladder wrong at 95")
	}
	if got := cond(condNotMastered); got == nil || !*got {
		t.Fatal("not-mastered condition wrong")
	}
	if got := cond(condNoSymbol); got == nil || *got {
		t.Fatal("no-symbol condition wrong while carrying it")
	}

	// Remains hand-in: variant, take, components + varbits.
	justiciar := followerByKey("saradomin")
	p.Inventory().Adds(justiciar.remainsID, 2)
	if got := s.pickVariant(ctx); got.Variant != justiciar.handInVariant {
		t.Fatalf("hand-in variant = %s", got.Variant)
	}
	handIn := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: kolodionName, Kind: "message",
		Text: "Kolodion takes the Justiciar's hand.", NPCID: kolodionNPCID,
	}
	s.runAction(handIn)
	if !handIn.Handled || p.Inventory().GetAmount(justiciar.remainsID) != 0 {
		t.Fatal("remains not taken (both copies)")
	}
	if !holdsRemains(p, justiciar) || sess.varbits[6063] != 1 || sess.varbits[6066] != 1 {
		t.Fatalf("components/varbits wrong: %v", sess.varbits)
	}

	// All remains + cape imbue completes the miniquest.
	s.setComponents(p, allComponents)
	s.setStageII(p, stageIIAllRemains)
	p.Inventory().Adds(saradominCapeID, 1)
	s.pending[p] = justiciar
	s.usedCape[p] = saradominCapeID
	imbue := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: kolodionName, Kind: "message", Text: capeImbued,
	}
	s.runAction(imbue)
	if p.Inventory().GetAmount(justiciar.imbuedID) != 1 ||
		p.Inventory().GetAmount(saradominCapeID) != 0 {
		t.Fatal("cape not imbued")
	}
	if s.stageII(p) != stageIIComplete || componentsOf(p) != 0 {
		t.Fatal("first imbue did not complete/clear")
	}

	// Holding line lists held capes only.
	s.setComponents(p, followerByKey("guthix").bit)
	line := &game.NpcDialogueLineEvent{
		Player: p, DefinitionName: kolodionName,
		Text: "You may currently have a Saradomin cape imbued, just hand over the cape when you're ready.",
	}
	s.fillHoldingLine(line)
	if !strings.Contains(line.Text, "a Guthix cape") || strings.Contains(line.Text, "Saradomin") {
		t.Fatalf("holding line = %q", line.Text)
	}
}

func TestSymbol(t *testing.T) {
	s := testShared(t)
	if temperature(10) != "visibly shaking and burns to the touch" ||
		temperature(100) != "warm" || temperature(600) != "ice cold" {
		t.Fatal("temperature bands wrong")
	}
	p, sess := newPlayer(game.Location{X: 3100, Y: 3900, Z: 0})
	s.setStageII(p, stageIIHunting)
	if len(s.trackable(p)) != 3 {
		t.Fatal("trackable should be all three while hunting")
	}
	s.setComponents(p, followerByKey("saradomin").bit)
	if len(s.trackable(p)) != 2 {
		t.Fatal("handed-in follower still tracked")
	}
	// Rotate assigns distinct points and starts the timer.
	var tasks []*game.Task
	s.submit = func(task *game.Task) { tasks = append(tasks, task) }
	s.rotate(p)
	seen := map[int]bool{}
	for i := range followers {
		loc, ok := locationOf(p, &followers[i])
		if !ok || seen[loc.point] {
			t.Fatalf("rotate locations wrong: %+v", loc)
		}
		seen[loc.point] = true
	}
	if timerOf(p) != timerStart || sess.varbits[timerVarbit] != timerStart {
		t.Fatal("timer not started/sent")
	}
	// A reading at the spawn tile hurts and summons.
	f := followerByKey("guthix")
	loc, _ := locationOf(p, f)
	p.SetLocation(game.Location{X: loc.tile[0] + 1, Y: loc.tile[1] + 1, Z: 0})
	var spawned []*game.NPC
	s.spawn = func(id int, at game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, at)
		npc.SetRegistered(true)
		spawned = append(spawned, npc)
		return npc
	}
	s.remove = func(*game.NPC) bool { return true }
	p.SetRegistered(true)
	s.locate(p, f)
	if len(sess.messages) < 2 || !strings.Contains(sess.messages[len(sess.messages)-1], "hurts you") {
		t.Fatalf("locate messages = %v", sess.messages)
	}
	if len(spawned) != 1 || spawned[0].ID != f.npcID {
		t.Fatalf("follower not summoned: %v", spawned)
	}
	// Second summon of the same follower is refused.
	if s.summon(p, f, loc.point, loc.tile) != nil {
		t.Fatal("duplicate follower summoned")
	}
	// Dismiss on logout path.
	s.dismissFor(p)
	if len(s.active) != 0 {
		t.Fatal("follower not dismissed")
	}
}

func TestFollowerHooks(t *testing.T) {
	s := testShared(t)
	p, sess := newPlayer(game.Location{X: 3100, Y: 3900, Z: 0})
	p.SetRegistered(true)
	var tasks []*game.Task
	s.submit = func(task *game.Task) { tasks = append(tasks, task) }
	s.spawn = func(id int, at game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, at)
		npc.SetRegistered(true)
		return npc
	}
	s.remove = func(*game.NPC) bool { return true }

	f := followerByKey("zamorak")
	npc := s.summon(p, f, 3, [2]int{3105, 3905})
	if npc == nil {
		t.Fatal("summon failed")
	}
	// Only Flames of Zamorak hurts Porazdir.
	damage := game.NewHitDamage(20, game.HitMaskRed)
	s.godSpellOnly(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &npc.Mobile, Damage: damage,
	})
	if damage.Damage() != 0 {
		t.Fatal("non-god-spell hit not zeroed")
	}
	// Remains drop: announced; removed when already carried.
	roll := &npcdrops.RollEvent{
		Killer: p, NPC: npc,
		Drops: []npcdrops.Drop{{ItemID: f.remainsID, Amount: 1}},
	}
	s.remainsDrop(roll)
	if len(roll.Drops) != 1 || len(sess.messages) == 0 ||
		!strings.Contains(sess.messages[len(sess.messages)-1], "Untradeable drop:") {
		t.Fatalf("remains drop = %v messages %v", roll.Drops, sess.messages)
	}
	p.Inventory().Adds(f.remainsID, 1)
	s.remainsDrop(roll)
	if len(roll.Drops) != 0 {
		t.Fatal("carried remains still dropped")
	}
	// Remains can't be banked and are lost on death.
	bank := &plugins.CanBankItemEvent{Player: p, Item: game.NewItem(f.remainsID, 1)}
	s.refuseBank(bank)
	if bank.Allow == nil || *bank.Allow {
		t.Fatal("remains bankable")
	}
	keep := &plugins.ShouldKeepItemOnDeathEvent{Player: p, Item: game.NewItem(f.remainsID, 1)}
	s.loseOnDeath(keep)
	if keep.Keep == nil || *keep.Keep {
		t.Fatal("remains kept on death")
	}
	// Destroy prompts.
	prompt := map[string]any{"itemId": f.remainsID, "warning": ""}
	s.remainsDestroyPrompt(prompt)
	if !strings.Contains(prompt["warning"].(string), "Zamorakian Demon") {
		t.Fatalf("remains prompt = %v", prompt)
	}
	symbolPrompt := map[string]any{"itemId": enchantedSymbol, "warning": ""}
	s.symbolDestroyPrompt(symbolPrompt)
	if !strings.Contains(symbolPrompt["warning"].(string), "Kolodion") {
		t.Fatalf("symbol prompt = %v", symbolPrompt)
	}
	// Derwen's second attack summons a healer (no hit).
	derwen := followerByKey("guthix")
	dnpc := s.summon(p, derwen, 4, [2]int{3110, 3910})
	state := s.stateOf(dnpc)
	state.attacks = 1
	if attack := s.chooseAttack(dnpc, &p.Mobile, state); attack != nil {
		t.Fatal("healer summon turn produced a hit")
	}
	// handInTail / capeSteps selects.
	steps := []definition.DialogueStep{
		{Type: "line"}, {Type: "message"}, {Type: "line"}, {Type: "jump"},
	}
	if tail := handInTail(steps); len(tail) != 1 || tail[0].Type != "line" {
		t.Fatalf("handInTail = %v", tail)
	}
	cape := []definition.DialogueStep{
		{Type: "condition", Steps: []definition.DialogueStep{{Type: "line"}}},
		{Type: "choice"},
	}
	if got := s.capeSteps(p, f, cape); len(got) != 1 || got[0].Type != "line" {
		t.Fatalf("capeSteps locked = %v", got)
	}
}
