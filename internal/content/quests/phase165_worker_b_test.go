package quests

import (
	"testing"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 165 worker B: A Taste of Hope, The Fremennik Isles
// and One Small Favour, driven directly through their
// handlers on fresh runtimes (registration wiring is the
// coordinator's).

type p165bObjectDef struct {
	id           int
	name         string
	interactions []string
}

func (d p165bObjectDef) ID() int                   { return d.id }
func (d p165bObjectDef) Name() string              { return d.name }
func (d p165bObjectDef) SizeX() int                { return 1 }
func (d p165bObjectDef) SizeY() int                { return 1 }
func (d p165bObjectDef) BlockingMask() int         { return 0 }
func (d p165bObjectDef) Interactions() []string    { return d.interactions }
func (d p165bObjectDef) IsClippedDecoration() bool { return false }

func p165bStage(t *testing.T, q *Quest, p *game.Player, want int, what string) {
	t.Helper()
	if got := q.GetStage(p); got != want {
		t.Fatalf("%s: stage = %d, want %d", what, got, want)
	}
}

func p165bHas(t *testing.T, p *game.Player, itemID, amount int, what string) {
	t.Helper()
	if got := p.Inventory().GetAmount(itemID); got < amount {
		t.Fatalf("%s: item %d amount = %d, want >= %d", what, itemID, got, amount)
	}
}

func p165bLacks(t *testing.T, p *game.Player, itemID int, what string) {
	t.Helper()
	if got := p.Inventory().GetAmount(itemID); got != 0 {
		t.Fatalf("%s: item %d amount = %d, want 0", what, itemID, got)
	}
}

func p165bPoints(p *game.Player) int {
	return attrInt(p.GetAttribute(questPointsAttribute))
}

func p165bAdvanceTasks(h *questTestHarness, cycles int64) {
	for cycle := int64(1); cycle <= cycles; cycle++ {
		h.rt.tasks.Process(cycle)
	}
}

// ---- A Taste of Hope ----

func TestTasteOfHopePhase165(t *testing.T) {
	var toh *tasteOfHope
	h := newQuestTestHarness(t, []string{"darkness_of_hallowvale"},
		func(rt *runtime, api *plugins.Api) { toh = registerTasteOfHope(rt, api) })
	p, _ := newTestPlayer("toh165")

	def := toh.quest.Def()
	if toh.quest.Key() != "taste_of_hope" || def.Name != "A Taste of Hope" ||
		def.VarpID != 1736 || def.VarbitID != 6396 || def.QuestPoints != 1 ||
		*def.StartedValue != 1 || *def.CompletionValue != 166 {
		t.Fatalf("def = %+v", def)
	}
	if got := toh.wireStage(tohStageStarted, p); got != 15 {
		t.Fatalf("wire stage started = %d, want 15", got)
	}
	if got := toh.wireStage(tohStageComplete, p); got != 165 {
		t.Fatalf("wire stage complete = %d, want 165", got)
	}

	action := func(stepID, kind string) {
		toh.handleAction(&game.NpcDialogueActionEvent{
			Player: p, StepID: stepID, Kind: kind})
	}

	// Start gate: no prerequisite, no skills.
	action("O2i4uQ", "")
	p165bStage(t, toh.quest, p, 0, "unqualified start")
	h.completeDummy(t, p, "darkness_of_hallowvale")
	action("O2i4uQ", "")
	p165bStage(t, toh.quest, p, 0, "skill-less start")
	for skill, level := range map[int]int{
		game.SkillCrafting: 48, game.SkillAgility: 45, game.SkillAttack: 40,
		game.SkillHerblore: 40, game.SkillSlayer: 38,
	} {
		questTestSetLevel(p, skill, level)
	}
	action("O2i4uQ", "")
	p165bStage(t, toh.quest, p, tohStageStarted, "qualified start")

	// Harpert payment gate.
	toh.quest.SetStage(p, tohStageMercs)
	action("u67nbM", "message")
	p165bStage(t, toh.quest, p, tohStageMercs, "Harpert unpaid")
	p81Give(p, tohCoinsItem, tohHarpertPrice)
	action("u67nbM", "message")
	p165bStage(t, toh.quest, p, tohStageHarpert, "Harpert paid")
	p165bLacks(t, p, tohCoinsItem, "Harpert coins taken")

	// Spy completion heals and advances.
	action("Sf4pJy", "")
	p165bStage(t, toh.quest, p, tohStageSpied, "spied")

	// Potion combining chain.
	p81Give(p, tohHerbItem, 1)
	p81Give(p, tohVialWaterItem, 1)
	toh.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tohHerbItem, UsedWithItemID: tohVialWaterItem})
	p165bHas(t, p, tohUnfinPotionItem, 1, "unfinished potion")
	p81Give(p, tohMeatItem, 1)
	p81Give(p, tohPestleItem, 1)
	toh.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tohMeatItem, UsedWithItemID: tohPestleItem})
	p165bHas(t, p, tohCrushedMeatItem, 1, "crushed meat")
	toh.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tohCrushedMeatItem, UsedWithItemID: tohUnfinPotionItem})
	p165bHas(t, p, tohPotionItem, 1, "potion")

	// Notes hand-in, trap, abomination death.
	toh.quest.SetStage(p, tohStageAtHouse)
	p81Give(p, tohOldNotesItem, 1)
	action("nIsw3D", "message")
	p165bStage(t, toh.quest, p, tohStageNotes, "notes delivered")
	toh.quest.SetStage(p, tohStageAbom)
	toh.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 8260})
	p165bStage(t, toh.quest, p, tohStageAbandoned, "abomination dead")

	// Rod claim through Veliaf's condition step.
	toh.quest.SetStage(p, tohStageNotesRecv)
	toh.handleDialogueCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "J8N5DP"})
	p165bHas(t, p, tohRodItem, 1, "rod claimed")
	request := map[string]any{"player": p}
	toh.answerVeliafRodNeed(request)
	if needs, _ := request["needsRod"].(bool); needs {
		t.Fatal("needsRod true after claiming the rod")
	}

	// Flail creation gate: chain + enchanted sickle + rod.
	toh.quest.SetStage(p, tohStageNotesRead)
	p81Give(p, tohChainItem, 1)
	p81Give(p, tohEmeraldSickle, 1)
	p81Give(p, tohTabletItem, 1)
	toh.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tohEmeraldSickle, UsedWithItemID: tohTabletItem})
	p165bHas(t, p, tohEnchSickleItem, 1, "enchanted sickle")
	toh.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tohChainItem, UsedWithItemID: tohEnchSickleItem})
	p165bHas(t, p, tohFlailItem, 1, "flail made")
	p165bStage(t, toh.quest, p, tohStageFlail, "flail stage")
	p165bLacks(t, p, tohRodItem, "rod consumed")

	// Kael ready -> speech -> fight; Ranis weapon gate.
	toh.quest.SetStage(p, tohStageSent)
	toh.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 8230, Option: "I'm ready."})
	p165bStage(t, toh.quest, p, tohStageSpeech, "speech stage")
	p165bAdvanceTasks(h, 5)
	action("GRRtbS", "")
	p165bStage(t, toh.quest, p, tohStageFight, "fight stage")
	ranis := toh.fightState(p).ranis
	if ranis == nil {
		t.Fatal("Ranis not spawned for the fight")
	}
	// Bind combatant identities as real combat does.
	ranis.GetCombat()
	p.GetCombat()
	hit := func(damage int) *game.HitDamage {
		hitDamage := &game.HitDamage{}
		hitDamage.SetDamage(damage)
		toh.handleHitDamage(&plugins.CombatHitDamageEvent{
			Attacker: &p.Mobile, Target: &ranis.Mobile, Damage: hitDamage})
		return hitDamage
	}
	if got := hit(10).Damage(); got != 0 {
		t.Fatalf("Ranis hit without flail = %d, want 0", got)
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(tohFlailItem, 1))
	if got := hit(10).Damage(); got != 10 {
		t.Fatalf("Ranis hit with flail = %d, want 10", got)
	}

	// Ranis death, finishing, completion rewards.
	toh.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: ranis, NpcID: ranis.ID})
	p165bStage(t, toh.quest, p, tohStageRanisDead, "Ranis dead")
	toh.quest.SetStage(p, tohStageFinishing)
	action("4unz2S", "")
	p165bStage(t, toh.quest, p, tohStageComplete, "complete")
	p165bHas(t, p, tohTomeItem, 1, "tome reward")
	p165bHas(t, p, tohMedallionItem, 1, "medallion reward")
	if got := p165bPoints(p); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}

	// Tome chapter grants 2,500 XP.
	questTestSetLevel(p, game.SkillAttack, 40)
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().ItemAt(i).ID() == tohTomeItem {
			slot = i
		}
	}
	if slot < 0 {
		t.Fatal("tome not in inventory")
	}
	before := p.Skills().Experience(game.SkillAttack)
	if !toh.readTome(&plugins.PluginItemActionEvent{
		Player: p, ItemID: tohTomeItem, Slot: slot}) {
		t.Fatal("readTome not handled")
	}
	if h.xpReward == nil || h.xpReward.OnConfirm == nil {
		t.Fatal("xpreward:open not emitted for tome")
	}
	if text := h.xpReward.OnConfirm(game.SkillAttack, "Attack"); text == nil {
		t.Fatal("tome confirm returned nil")
	}
	if gained := p.Skills().Experience(game.SkillAttack) - before; gained != 2500 {
		t.Fatalf("tome XP gained = %d, want 2500", gained)
	}

	// Flail reclaim: needed only when complete and flail lost.
	reclaim := map[string]any{"player": p}
	toh.handleFlailReclaimRequest(reclaim)
	if needed, _ := reclaim["needed"].(bool); needed {
		t.Fatal("flail reclaim needed while flail held")
	}
	p81Delete(p, tohFlailItem, 1)
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(0, 0))
	toh.handleFlailReclaimRequest(reclaim)
	if needed, _ := reclaim["needed"].(bool); !needed {
		t.Fatal("flail reclaim not needed after losing flail")
	}
	toh.buyAnotherFlail(p)
	p165bLacks(t, p, tohFlailItem, "flail rebuy without coins")
	p81Give(p, tohCoinsItem, tohFlailPrice)
	toh.buyAnotherFlail(p)
	p165bHas(t, p, tohFlailItem, 1, "flail rebought")
}

// ---- The Fremennik Isles ----

func TestTheFremennikIslesPhase165(t *testing.T) {
	var fri *fremennikIsles
	h := newQuestTestHarness(t, []string{"fremennik_trials"},
		func(rt *runtime, api *plugins.Api) { fri = registerTheFremennikIsles(rt, api) })
	p, _ := newTestPlayer("fri165")

	def := fri.quest.Def()
	if fri.quest.Key() != "the_fremennik_isles" || def.VarpID != 970 ||
		def.VarbitID != 3311 || def.QuestPoints != 1 ||
		*def.StartedValue != 1 || *def.CompletionValue != 340 ||
		def.RewardItemID == nil || *def.RewardItemID != friHelmItem ||
		len(def.XPRewards) != 3 {
		t.Fatalf("def = %+v", def)
	}

	hook := func() {
		fri.handleStartHook(&game.NpcDialogueHookEvent{
			Player: p, NPCID: friMordRellNPC, Hook: friStartHook})
	}
	hook()
	p165bStage(t, fri.quest, p, 0, "unqualified start")
	h.completeDummy(t, p, "fremennik_trials")
	hook()
	p165bStage(t, fri.quest, p, 0, "skill-less start")
	questTestSetLevel(p, game.SkillAgility, 40)
	questTestSetLevel(p, game.SkillConstruction, 20)
	hook()
	p165bStage(t, fri.quest, p, friStageStarted, "qualified start")

	action := func(stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, StepID: stepID}
		fri.handleAction(event)
		return event
	}

	// King: tuna task, then ore tier by Mining.
	if !fri.talkToKing(&plugins.NpcInteractionEvent{Player: p, NpcID: friKingNPC}) {
		t.Fatal("king talk not claimed")
	}
	p165bStage(t, fri.quest, p, friStageTuna, "tuna task")
	p81Give(p, friRawTunaItem, 1)
	action("Py3jqy")
	p165bStage(t, fri.quest, p, friStageOre, "ore task")
	p165bLacks(t, p, friRawTunaItem, "tuna delivered")
	questTestSetLevel(p, game.SkillMining, 55)
	if tier := friMiningTier(p); tier.itemID != friMithrilOreItem || tier.amount != 6 {
		t.Fatalf("mining tier = %+v, want 6 mithril", tier)
	}
	p81Give(p, friMithrilOreItem, 6)
	action("-UQEZy")
	p165bStage(t, fri.quest, p, friStageOres, "ores delivered")
	p165bLacks(t, p, friMithrilOreItem, "ores taken")
	action("02jNR_")
	p165bHas(t, p, coinsItemID, 5000, "ore reward")

	// Jester chest and outfit gate.
	chest := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: friJesterChestObj, Option: "Open", HasOption: true}
	fri.handleObject(chest)
	if !chest.Handled {
		t.Fatal("jester chest not handled")
	}
	for _, itemID := range []int{friJesterHatItem, friJesterTopItem, friJesterLegItem, friJesterBootItem} {
		p165bHas(t, p, itemID, 1, "jester outfit")
	}
	if friJesterWorn(p) {
		t.Fatal("jester worn before equipping")
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(friJesterHatItem, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(friJesterTopItem, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(friJesterLegItem, 1))
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(friJesterBootItem, 1))
	if !friJesterWorn(p) || !friHandsFree(p) {
		t.Fatal("jester outfit/hands gate failed")
	}

	// Slug mission, first performance chain, quiz report.
	fri.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: friSlugNPC, Option: "Free stuff please."})
	p165bStage(t, fri.quest, p, friStageMission, "mission accepted")
	if !fri.talkToMawnis(&plugins.NpcInteractionEvent{Player: p, NpcID: friMawnisNPC}) {
		t.Fatal("Mawnis performance not claimed")
	}
	p165bAdvanceTasks(h, 20)
	p165bStage(t, fri.quest, p, friStagePerformed, "performed")
	if fri.performances(p) != 1 {
		t.Fatalf("performances = %d, want 1", fri.performances(p))
	}
	fri.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: friSlugNPC, Option: "They are ready now."})
	if friFlag(p, friAttrQuiz1, 1) {
		t.Fatal("wrong quiz answer set quiz1")
	}
	action("U8RN0U")
	p165bStage(t, fri.quest, p, friStageSpy, "spy reported")

	// Ropes, split logs, bridges.
	action("UmIVU3")
	p165bStage(t, fri.quest, p, friStageRopes, "ropes delivered")
	p81Give(p, friSplitLogItem, 8)
	action("ainyGK")
	p165bStage(t, fri.quest, p, friStageLogs, "logs delivered")
	bridge := func(objectID int, option string) *plugins.ObjectInteractionEvent {
		event := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID, Option: option, HasOption: true,
			Definition: p165bObjectDef{id: objectID, name: "Bridge",
				interactions: []string{"Repair", "Walk-across"}},
			Location: game.Location{X: 2400, Y: 3800, Z: 0}}
		fri.handleObject(event)
		return event
	}
	p81Move(p, game.Location{X: 2400, Y: 3800, Z: 0})
	bridge(21310, "Walk-across")
	if p.Location().Y == 3808 {
		t.Fatal("crossed unrepaired bridge")
	}
	p81Give(p, friKnifeItem, 1)
	p81Give(p, friSplitLogItem, 4)
	p81Give(p, friRopeItem, 4)
	bridge(21310, "Repair")
	if !friFlag(p, friAttrBridges, friBridgeWest) {
		t.Fatal("west bridge not repaired")
	}
	p81Give(p, friSplitLogItem, 4)
	p81Give(p, friRopeItem, 4)
	bridge(21312, "Repair")
	if !fri.bothBridges(p) {
		t.Fatal("both bridges not repaired")
	}
	bridge(21310, "Walk-across")
	if p.Location().Y != 3808 {
		t.Fatalf("bridge crossing y = %d, want 3808", p.Location().Y)
	}
	action("E92sz8")
	p165bStage(t, fri.quest, p, friStageBridges, "bridges reported")

	// Tax rounds and bag mirroring.
	action("lpQ4Zf")
	p165bStage(t, fri.quest, p, friStageWindowTax, "window tax")
	p165bHas(t, p, friEmptyBagItem, 1, "empty tax bag")
	for _, stepID := range []string{"x3P562", "dskV53", "wsGFGs", "IErB7_", "DKkzB0"} {
		action(stepID)
	}
	if !fri.windowDone(p) || fri.taxAmount(p) != 29000 {
		t.Fatalf("window tax amount = %d, done = %v", fri.taxAmount(p), fri.windowDone(p))
	}
	p165bHas(t, p, friBulgingBagItem, 1, "bulging tax bag")
	action("oe4mzP")
	p165bStage(t, fri.quest, p, friStageWindowPay, "window tax returned")
	for _, stepID := range []string{"Co4EZV", "ShJjk0", "aMe04V", "5OtiAA", "5DLiYu"} {
		action(stepID)
	}
	if !fri.beardDone(p) {
		t.Fatal("beard tax not done")
	}
	action("IH9HCp")
	p165bStage(t, fri.quest, p, friStageBeardPay, "beard tax returned")
	if fri.hasTaxBag(p) || fri.taxAmount(p) != 0 {
		t.Fatal("tax bag/amount not cleared")
	}

	// Second performance, decree, armour.
	friSetFlag(p, friAttrMission2, 1)
	if !fri.talkToMawnis(&plugins.NpcInteractionEvent{Player: p, NpcID: friMawnisNPC}) {
		t.Fatal("second performance not claimed")
	}
	p165bAdvanceTasks(h, 40)
	if !friFlag(p, friAttrMission2, 2) {
		t.Fatal("second performance did not set mission2")
	}
	action("7xNGn6")
	p165bStage(t, fri.quest, p, friStageAgain, "reported again")
	action("Vwm25f")
	p165bStage(t, fri.quest, p, friStageDecree, "decree")
	p165bHas(t, p, friDecreeItem, 1, "decree held")
	action("7DEjT7")
	p165bStage(t, fri.quest, p, friStageDecreeDel, "decree delivered")

	questTestSetLevel(p, game.SkillCrafting, 46)
	p81Give(p, friYakHideItem, 3)
	fri.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 1881, Option: "Cure all my hides."})
	p165bHas(t, p, friCuredHideItem, 3, "hides cured")
	p81Give(p, friNeedleItem, 1)
	p81Give(p, friThreadItem, 1)
	fri.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: friNeedleItem, UsedWithItemID: friCuredHideItem})
	p165bHas(t, p, friYakBodyItem, 1, "yak-hide top")
	fri.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: friNeedleItem, UsedWithItemID: friCuredHideItem})
	p165bHas(t, p, friYakLegsItem, 1, "yak-hide legs")
	if !fri.talkToMawnis(&plugins.NpcInteractionEvent{Player: p, NpcID: friMawnisNPC}) {
		t.Fatal("Mawnis armour talk not claimed")
	}
	p165bStage(t, fri.quest, p, friStageArmour, "armour stage")

	// Shield seam handler (no Go stump producer yet).
	questTestSetLevel(p, game.SkillWoodcutting, 56)
	p81Give(p, friPineLogItem, 2)
	p81Give(p, friRopeItem, 1)
	p81Give(p, friNailsItem, 1)
	p81Give(p, friHammerItem, 1)
	request := map[string]any{"player": p, "amount": 1}
	fri.handleShield(request)
	if handled, _ := request["handled"].(bool); !handled {
		t.Fatal("shield request not handled")
	}
	p165bHas(t, p, friShieldItem, 1, "shield made")
	if !fri.talkToMawnis(&plugins.NpcInteractionEvent{Player: p, NpcID: friMawnisNPC}) {
		t.Fatal("Mawnis champion talk not claimed")
	}
	p165bStage(t, fri.quest, p, friStageChampion, "champion")

	// Bork supplies claim once.
	action("1eVvoF")
	if !friFlag(p, friAttrBork, friBorkFood) {
		t.Fatal("Bork food not claimed")
	}
	p165bHas(t, p, friTunaItem, 1, "Bork tuna")

	// Ten trolls, Troll King, head, completion.
	for i := 0; i < 10; i++ {
		fri.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 5823})
	}
	p165bStage(t, fri.quest, p, friStageTenTrolls, "ten trolls")
	cave := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 21318,
		Location: game.Location{X: 2394, Y: 10260, Z: 1}}
	fri.handleObject(cave)
	p165bAdvanceTasks(h, 60)
	if p.Location() != friLairLanding {
		t.Fatalf("lair landing = %+v, want %+v", p.Location(), friLairLanding)
	}
	fri.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: friTrollKingNPC})
	p165bStage(t, fri.quest, p, friStageHead, "head taken")
	p165bHas(t, p, friHeadItem, 1, "troll head")
	action("xq4Jp-")
	p165bLacks(t, p, friHeadItem, "head handed in")
	before := p.Skills().Experience(game.SkillWoodcutting)
	action("fWsiWT")
	p165bStage(t, fri.quest, p, friStageComplete, "complete")
	p165bHas(t, p, friHelmItem, 1, "helm reward")
	if got := p165bPoints(p); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	p165bAdvanceTasks(h, 70)
	if gained := p.Skills().Experience(game.SkillWoodcutting) - before; gained != 10000 {
		t.Fatalf("woodcutting XP gained = %d, want 10000", gained)
	}
}

// ---- One Small Favour ----

func TestOneSmallFavourPhase165(t *testing.T) {
	var osf *oneSmallFavour
	h := newQuestTestHarness(t, []string{"shilo_village", "rune_mysteries"},
		func(rt *runtime, api *plugins.Api) { osf = registerOneSmallFavour(rt, api) })
	h.hub.SetObjectDefinitionResolver(func(id int, player *game.Player) plugins.ObjectDefinition {
		name := "Weathervane"
		if id == 2097 {
			name = "Anvil"
		}
		if id == 26118 {
			name = "Ladder"
		}
		return p165bObjectDef{id: id, name: name}
	})
	p, _ := newTestPlayer("osf165")

	def := osf.quest.Def()
	if osf.quest.Key() != "one_small_favour" || def.VarpID != 416 ||
		def.QuestPoints != 2 || *def.StartedValue != 1 ||
		*def.CompletionValue != 285 || def.RewardItemID == nil ||
		*def.RewardItemID != osfLampItem {
		t.Fatalf("def = %+v", def)
	}

	hook := func() {
		osf.handleHook(&game.NpcDialogueHookEvent{
			Player: p, NPCID: osfYanniNPC, Hook: osfStartHook})
	}
	hook()
	p165bStage(t, osf.quest, p, 0, "unqualified start")
	line := &game.NpcDialogueLineEvent{
		Player: p, Text: "Great, nice of you to do it for me."}
	osf.handleLine(line)
	if !line.Skip {
		t.Fatal("blocked start line not suppressed")
	}
	h.completeDummy(t, p, "shilo_village")
	h.completeDummy(t, p, "rune_mysteries")
	hook()
	p165bStage(t, osf.quest, p, 0, "skill-less start")
	for skill, level := range map[int]int{
		game.SkillAgility: 36, game.SkillCrafting: 25,
		game.SkillHerblore: 18, game.SkillSmithing: 30,
	} {
		questTestSetLevel(p, skill, level)
	}
	hook()
	p165bStage(t, osf.quest, p, osfStageStarted, "qualified start")

	action := func(stepID string) {
		osf.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: stepID})
	}
	choice := func(npcID int, option string) {
		osf.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: npcID, Option: option})
	}

	// Down the chain.
	action("RzuWDD")
	p165bStage(t, osf.quest, p, osfStageForester, "forester")
	p165bHas(t, p, osfBluntAxeItem, 1, "blunt axe")
	action("xC0PO1")
	p165bStage(t, osf.quest, p, osfStageBrian, "Brian")
	choice(120, "Oh, Ok, I'll see if I can find Jimmy.")
	p165bStage(t, osf.quest, p, osfStageAggie, "Aggie")
	choice(2535, "Ok, Jimmy has to be worth more than a few scrawny chickens!")
	p165bStage(t, osf.quest, p, osfStageJohanhus, "Johanhus")
	choice(osfFredNPC, "I need to talk to you about Jimmy.")
	p165bStage(t, osf.quest, p, osfStageFred, "Fred")
	choice(osfSethNPC, "Oh, ok! I guess it's not that much further to Varrock!")
	p165bStage(t, osf.quest, p, osfStageSeth, "Seth")
	p81Give(p, osfSteelBarItem, 3)
	action("bR3mg_")
	p165bStage(t, osf.quest, p, osfStageHorvik, "Horvik")
	action("ZnDUL6")
	p165bStage(t, osf.quest, p, osfStageApothecary, "Apothecary")
	p165bHas(t, p, osfTinctureItem, 1, "tincture")
	choice(osfTassieNPC, "Ok, I'll deal with Hammerspike!")
	p165bStage(t, osf.quest, p, osfStageHammerspike, "Hammerspike")
	choice(osfHammerspikeNPC, "Ok, another favour...I think I can manage that.")
	p165bStage(t, osf.quest, p, osfStageSanfew, "Sanfew")

	// Guthix rest: locked before the recipe line, learned after.
	drink := &consumables.PotionsValidateDrinkRequest{
		Player: p, ItemID: osfGuthixRest4Item, Allowed: true}
	osf.validateDrink(drink)
	if drink.Allowed {
		t.Fatal("Guthix rest drink allowed before learning")
	}
	recipe := &game.NpcDialogueLineEvent{
		Player: p, NPCID: osfSanfewNPC, Text: osfGuthixRecipeLine,
		Pages: []game.TranscriptPageRef{{Page: osfPage}}}
	osf.handleLine(recipe)
	if recipe.After == nil {
		t.Fatal("recipe line did not hook learning")
	}
	recipe.After()
	if !osf.knowsGuthixRest(p) {
		t.Fatal("Guthix rest not learned")
	}
	p81Give(p, osfHarralanderItem, 1)
	p81Give(p, osfGuamItem, 2)
	p81Give(p, osfMarrentillItem, 1)
	p81Give(p, osfCupHotItem, 1)
	osf.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: osfHarralanderItem, UsedWithItemID: osfCupHotItem})
	p165bHas(t, p, osfGuthixRest4Item, 1, "brewed Guthix rest")
	drink.Allowed = true
	osf.validateDrink(drink)
	if !drink.Allowed {
		t.Fatal("Guthix rest drink still locked after learning")
	}

	// Bleemadge tea hand-in, Arhein, Farsight, sculpture.
	osf.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 10459, StepID: "30_mgi"})
	p165bStage(t, osf.quest, p, osfStageBleemadge, "Bleemadge")
	p165bLacks(t, p, osfGuthixRest4Item, "tea handed in")
	choice(osfArheinNPC, "Yes, Ok, I'll do it!")
	p165bStage(t, osf.quest, p, osfStageArhein, "Arhein")
	choice(osfFarsightNPC, "Yes, Ok, I'll do it.")
	p165bStage(t, osf.quest, p, osfStageSeers, "Seers")
	action("HBrQGQ")
	p165bStage(t, osf.quest, p, osfStageMessage, "sculpture message")
	choice(8480, "Oh! Ok, one more 'small favour' isn't going to kill me...I hope!")
	p165bStage(t, osf.quest, p, osfStageCromperty, "Cromperty")
	choice(osfTindelNPC, "Okay, I'll do it!")
	p165bStage(t, osf.quest, p, osfStageTindel, "Tindel")
	action("QVgWFx")
	p165bHas(t, p, osfStodgyItem, 1, "stodgy mattress")
	choice(14793, "Ok, I'll see what I can do.")
	p165bStage(t, osf.quest, p, osfStageRantz, "Rantz")
	choice(7516, "Yes, I'll take a look at them.")
	p165bStage(t, osf.quest, p, osfStageLightsFixing, "lights fixing")

	// Landing lights: search, place, all fixed.
	for index, light := range osfLights {
		event := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: osfLandingLightObj,
			Location: game.Location{X: light.x, Y: light.y, Z: 0}}
		if !osf.searchLandingLight(event) {
			t.Fatalf("light %d search not handled", index)
		}
		p165bHas(t, p, light.uncut, 1, "uncut gem found")
		p81Delete(p, light.uncut, 1)
		p81Give(p, light.cut, 1)
		use := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: osfLandingLightObj, ItemID: light.cut,
			Location: game.Location{X: light.x, Y: light.y, Z: 0}}
		osf.handleItemOnObject(use)
		if !use.Handled {
			t.Fatalf("light %d gem placement not handled", index)
		}
	}
	if osf.lightsFixed(p) != 0xff {
		t.Fatalf("lights fixed bits = %#x, want 0xff", osf.lightsFixed(p))
	}
	choice(7516, "I've fixed all the lights!")
	p165bStage(t, osf.quest, p, osfStageLightsTold, "lights told")

	// Mattress, oxide, scroll, Slagilith, Petra.
	action("khx7U0")
	p165bStage(t, osf.quest, p, osfStageMattress, "mattress")
	action("bkR9OA")
	p165bStage(t, osf.quest, p, osfStageIronOxide, "iron oxide")
	action("TVeRFq")
	action("Bza02G")
	p165bStage(t, osf.quest, p, osfStageScroll, "scroll")
	p165bHas(t, p, osfScrollItem, 1, "scroll held")
	p81Move(p, osfSculptureTile)
	if !osf.readScroll(&plugins.PluginItemActionEvent{
		Player: p, ItemID: osfScrollItem}) {
		t.Fatal("scroll read not handled")
	}
	p165bStage(t, osf.quest, p, osfStageSlagilith, "Slagilith summoned")
	if !osf.readScroll(&plugins.PluginItemActionEvent{
		Player: p, ItemID: osfScrollItem}) {
		t.Fatal("scroll re-read not handled")
	}
	p165bStage(t, osf.quest, p, osfStageSlagilith, "Petra not freed early")
	osf.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: osfSlagilithNPC})
	if !osf.readScroll(&plugins.PluginItemActionEvent{
		Player: p, ItemID: osfScrollItem}) {
		t.Fatal("scroll freeing read not handled")
	}
	p165bStage(t, osf.quest, p, osfStagePetraFreed, "Petra freed")

	// Weather vane: search, loosen, grant, repair, install.
	choice(osfFarsightNPC, "Ok, show me where this weather vane is...I want to look at it.")
	p165bStage(t, osf.quest, p, osfStageVane, "vane")
	vane := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: osfBrokenVaneObj,
		Location: game.Location{X: 2702, Y: 3476, Z: 3}}
	if !osf.searchVane(vane) {
		t.Fatal("vane search not handled")
	}
	p81Give(p, osfHammerItem, 1)
	osf.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: osfBrokenVaneObj, ItemID: osfHammerItem,
		Location: game.Location{X: 2702, Y: 3476, Z: 3}})
	if !osfBoolAttr(p, osfAttrVaneLoosened) {
		t.Fatal("vane not loosened")
	}
	answer := osf.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: osfFarsightNPC},
		StepID:             "VDA6gD"})
	if answer == nil || !*answer {
		t.Fatal("vane parts condition not true")
	}
	for _, brokenID := range osfVaneOrder {
		p165bHas(t, p, brokenID, 1, "broken vane part")
	}
	p81Give(p, osfIronBarItem, 1)
	p81Give(p, osfBronzeBarItem, 1)
	p81Give(p, osfSteelBarItem, 1)
	for _, brokenID := range osfVaneOrder {
		use := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: 2097, ItemID: brokenID,
			Location: game.Location{X: 2700, Y: 3400, Z: 0}}
		osf.handleItemOnObject(use)
		if !use.Handled {
			t.Fatalf("anvil repair %d not handled", brokenID)
		}
		part := osfVaneParts[brokenID]
		p165bHas(t, p, part.fixed, 1, "fixed vane part")
		install := &plugins.ItemOnObjectEvent{
			Player: p, ObjectID: osfBrokenVaneObj, ItemID: part.fixed,
			Location: game.Location{X: 2702, Y: 3476, Z: 3}}
		osf.handleItemOnObject(install)
		if !install.Handled {
			t.Fatalf("vane install %d not handled", part.fixed)
		}
	}
	p165bStage(t, osf.quest, p, osfStageVaneFixed, "vane fixed")

	// Report and back down the chain.
	action("J0bzxQ")
	p165bStage(t, osf.quest, p, osfStageReport, "report")
	action("fItdaI")
	p165bStage(t, osf.quest, p, osfStageArheinDone, "Arhein done")
	choice(10459, "Hey there, did you get your T.R.A.S.H?")
	p165bStage(t, osf.quest, p, osfStageBleemadgeDone, "Bleemadge done")
	choice(osfSanfewNPC, "Hi there, the Gnome Pilot has agreed to take you to see the ogres!")
	p165bStage(t, osf.quest, p, osfStageSanfewDone, "Sanfew done")
	action("oBokWK")
	p165bStage(t, osf.quest, p, osfStageHammerFight, "gang fight")
	for i := 0; i < 3; i++ {
		osf.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 1354})
	}
	if got := osf.variantFor(p, osfHammerspikeNPC); got == "" {
		t.Fatal("Hammerspike post-fight variant empty")
	}
	p165bStage(t, osf.quest, p, osfStageHammerDone, "gang defeated")

	// Tassie lesson, salts, medicine, cages.
	action("r-WDZ7")
	action("CNZzA5")
	p165bStage(t, osf.quest, p, osfStageTassieDone, "Tassie done")
	p165bHas(t, p, osfUnfiredLidItem, 1, "unfired lid")
	p81Delete(p, osfUnfiredLidItem, 1)
	p81Give(p, osfPotLidItem, 1)
	p81Give(p, osfPotItem, 1)
	osf.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: osfPotLidItem, UsedWithItemID: osfPotItem})
	p165bHas(t, p, osfAirtightPotItem, 1, "airtight pot")
	action("HwUNbQ")
	action("2zkKoZ")
	p165bStage(t, osf.quest, p, osfStageSalts, "salts")
	choice(osfHorvikNPC, "I have the tincture and the breathing salts.")
	p165bStage(t, osf.quest, p, osfStageMedicineGiven, "medicine given")
	p81Give(p, osfPigeonCageItem, 5)
	action("rEm3R4")
	p165bStage(t, osf.quest, p, osfStageCages, "cages")
	p165bHas(t, p, osfChickenCageItem, 5, "chicken cages")
	action("0hbmgc")
	p165bStage(t, osf.quest, p, osfStageSethDone, "Seth done")
	choice(2535, "You're in luck, I've managed to swing that chicken deal for you.")
	p165bStage(t, osf.quest, p, osfStageJimmy, "Jimmy")
	choice(120, "Good news! Jimmy has been released!")
	p165bStage(t, osf.quest, p, osfStageWitness, "witness")
	action("unKHdm")
	p165bStage(t, osf.quest, p, osfStageAxe, "axe")
	action("f0A05v")
	action("tY7TjH")
	p165bStage(t, osf.quest, p, osfStageMahogany, "mahogany")
	choice(osfYanniNPC, "Here's the red mahogany you asked for.")
	p165bLacks(t, p, osfMahoganyItem, "mahogany handed in")
	action("-A_EOB")
	p165bHas(t, p, osfKeyRingItem, 1, "key ring")
	action("_KicpJ")
	p165bStage(t, osf.quest, p, osfStageComplete, "complete")
	p165bHas(t, p, osfLampItem, 2, "two antique lamps")
	if got := p165bPoints(p); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}

	// Lamp rub grants 10,000 XP and deletes the lamp.
	questTestSetLevel(p, game.SkillAttack, 40)
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().ItemAt(i).ID() == osfLampItem {
			slot = i
			break
		}
	}
	if slot < 0 {
		t.Fatal("lamp not in inventory")
	}
	before := p.Skills().Experience(game.SkillAttack)
	if !osf.rubLamp(&plugins.PluginItemActionEvent{
		Player: p, ItemID: osfLampItem, Slot: slot}) {
		t.Fatal("lamp rub not handled")
	}
	if h.xpReward == nil || h.xpReward.MinLevel != 30 || h.xpReward.OnConfirm == nil {
		t.Fatal("lamp xpreward:open not emitted")
	}
	if text := h.xpReward.OnConfirm(game.SkillAttack, "Attack"); text == nil {
		t.Fatal("lamp confirm returned nil")
	}
	if gained := p.Skills().Experience(game.SkillAttack) - before; gained != 10000 {
		t.Fatalf("lamp XP gained = %d, want 10000", gained)
	}
	p165bHas(t, p, osfLampItem, 1, "one lamp left")
}
