package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func regVariant(r *regicide, p *game.Player, npcID int) string {
	choice := r.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func TestRegicideFullRun(t *testing.T) {
	h := newP163cHarness(t)
	p, _ := newTestPlayer("regtest")
	r := h.reg

	// Messenger only after Underground Pass.
	r.ensureMessenger(p)
	if r.messengers[p] != nil {
		t.Fatal("messenger spawned without Underground Pass")
	}
	p163cCompleteStub(h, p, "underground_pass")
	r.ensureMessenger(p)
	if r.messengers[p] == nil {
		t.Fatal("messenger not spawned")
	}
	if got := regVariant(r, p, regKingsMessengerNPC); got != "starting-off-message-from-the-king" {
		t.Fatalf("messenger variant = %q", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "oJUE-4"})
	if r.stage(p) != regStageReceivedMessage || !p81Has(p, regKingsMessageItem, 1) {
		t.Fatal("king's message not received")
	}
	if r.messengers[p] != nil {
		t.Fatal("messenger not removed")
	}

	// Start hook skill gate, then stage 2.
	r.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 8046, Hook: regStartHook})
	if r.stage(p) != regStageReceivedMessage {
		t.Fatal("start hook passed without skills")
	}
	p163cSetLevel(p, game.SkillAgility, 56)
	p163cSetLevel(p, game.SkillCrafting, 10)
	if got := regVariant(r, p, 8046); got != "starting-off-talking-to-king-lathas" {
		t.Fatalf("Lathas variant = %q", got)
	}
	r.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 8046, Hook: regStartHook})
	if r.stage(p) != regStageSpokenLathas {
		t.Fatal("not stage 2 after Lathas")
	}

	// Idris spawns in Isafdar; scouts briefing kills him.
	p.SetLocation(game.Location{X: 2250, Y: 3200, Z: 0})
	r.ensureIdris(p, p.Location())
	if len(r.scouts[p]) != 1 || r.scouts[p][0].ContentID() != regIdrisNPC {
		t.Fatal("Idris not spawned")
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Ru0gbO"})
	if r.stage(p) != regStageSpokenScouts {
		t.Fatal("scouts stage not set")
	}
	if len(r.scouts[p]) != 2 {
		t.Fatalf("Morvran/Essyllt scouts = %d", len(r.scouts[p]))
	}

	// Iorwerth and tracker variant side effects.
	if got := regVariant(r, p, 8758); got != "entering-isafdar-speaking-with-lord-iorwerth" ||
		r.stage(p) != regStageSpokenIorwerth {
		t.Fatalf("Iorwerth variant=%q stage=%d", got, r.stage(p))
	}
	if got := regVariant(r, p, regElfTrackerNPC); got != "tracking-tyras-camp-speaking-with-the-elf-tracker" ||
		r.stage(p) != regStageSpokenTracker {
		t.Fatalf("tracker variant=%q stage=%d", got, r.stage(p))
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Yq0Mj5"})
	if !p81Has(p, regCrystalPendantItem, 1) {
		t.Fatal("pendant not given")
	}
	if got := regVariant(r, p, regElfTrackerNPC); got != "tracking-tyras-camp-returning-to-the-elf-tracker" {
		t.Fatalf("tracker return variant = %q", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "cZHYin"})
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "YP6KIU"})
	if r.stage(p) != regStageFoundFootprints {
		t.Fatal("footprints stage not set")
	}
	regVariant(r, p, regElfTrackerNPC)
	if r.stage(p) != regStageSpokenTracker2 {
		t.Fatal("tracker2 stage not set")
	}

	// Dense forest: guard, then camp.
	p.SetLocation(game.Location{X: 2290, Y: 3214, Z: 0})
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: 3937, Location: game.Location{X: 2291, Y: 3214, Z: 0}})
	if r.stage(p) != regStageDefeatedGuard {
		t.Fatal("guard stage not set")
	}
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: regDenseForest4, Location: game.Location{X: 2293, Y: 3214, Z: 0}})
	if r.stage(p) != regStageEnteredCamp {
		t.Fatal("camp stage not set")
	}

	// Book from Iorwerth, then the bomb chain.
	if got := regVariant(r, p, 8758); got != "making-a-bomb-speaking-with-lord-iorwerth" {
		t.Fatalf("bomb variant = %q", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "YFImo8"})
	if r.stage(p) != regStageSpokenIorwerth2 || !p81Has(p, regBigBookOfBangsItem, 1) {
		t.Fatal("book not given")
	}
	give := func(ids ...int) {
		for _, id := range ids {
			p.Inventory().Adds(id, 1)
		}
	}
	give(regEmptyBarrelItem)
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regEmptyBarrelItem, ObjectID: regCoalTarLoc})
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regBarrelOfCoalTarItem, ObjectID: regStillLoc})
	if !p81Has(p, regBarrelOfNaphthaItem, 1) {
		t.Fatal("naphtha not distilled")
	}
	give(regLimestoneItem)
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regLimestoneItem, ObjectID: regFurnaceLoc})
	give(regPestleAndMortarItem, regPotItem, regSulphurItem)
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: regPestleAndMortarItem, UsedWithItemID: regQuicklimeItem})
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: regSulphurItem, UsedWithItemID: regPestleAndMortarItem})
	if !p81Has(p, regPotOfQuicklimeItem, 1) || !p81Has(p, regGroundSulphurItem, 1) {
		t.Fatal("grinding failed")
	}
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: regBarrelOfNaphthaItem, UsedWithItemID: regPotOfQuicklimeItem})
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: regGroundSulphurItem, UsedWithItemID: regNaphthaQuicklimeMix})
	if !p81Has(p, regBarrelBombItem, 1) {
		t.Fatal("barrel bomb not sealed")
	}
	p.Inventory().Adds(regBallOfWoolItem, 4)
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regBallOfWoolItem, ObjectID: regLoomLoc})
	r.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: regBarrelBombItem, UsedWithItemID: regStripOfClothItem})
	if !p81Has(p, regFusedBarrelBombItem, 1) {
		t.Fatal("bomb not fused")
	}

	// Catapult refuses before the bribe, fires after.
	give(regTinderboxItem)
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regFusedBarrelBombItem, ObjectID: regCatapultLoc})
	if r.stage(p) != regStageSpokenIorwerth2 {
		t.Fatal("catapult fired without bribe")
	}
	give(regCookedRabbitItem)
	cond := &plugins.NpcDialogueConditionEvent{}
	cond.Player, cond.NpcID, cond.Text = p, regTyrasGuard5NPC, "Player with a cooked rabbit"
	if got := r.answerCondition(cond); got == nil || !*got {
		t.Fatal("cooked rabbit condition false")
	}
	r.handleDialogueCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "lv8Qfz"})
	if p81Attr(p, regGuardBribedAttr) != 1 || p81Has(p, regCookedRabbitItem, 1) {
		t.Fatal("guard not bribed")
	}
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: regFusedBarrelBombItem, ObjectID: regCatapultLoc})
	if r.stage(p) != regStageKilledTyras {
		t.Fatal("Tyras not killed")
	}

	// Scroll, Arianwyn, hand-over, rewards.
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "iCbSyT"})
	if r.stage(p) != regStageReportedIorwerth || !p81Has(p, regIorwerthsMessageItem, 1) {
		t.Fatal("scroll not given")
	}
	if got := regVariant(r, p, 3432); got != "reporting-to-king-lathas-meeting-arianwyn" {
		t.Fatalf("Arianwyn variant = %q", got)
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "cadgHq"})
	if r.stage(p) != regStageSpokenArianwyn {
		t.Fatal("Arianwyn stage not set")
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 8046, StepID: "HgxCWD"})
	if !r.quest.IsComplete(p) || r.stage(p) != regStageComplete {
		t.Fatal("not complete")
	}
	if coins := p.Inventory().GetAmount(regCoinsItem); coins != 15000 {
		t.Fatalf("coins = %d", coins)
	}
	if xp := p.Skills().Experience(game.SkillAgility); xp < 13750 {
		t.Fatalf("Agility XP = %d", xp)
	}
	if points := attrInt(p.GetAttribute(questPointsAttribute)); points != 3 {
		t.Fatalf("quest points = %d", points)
	}
	journal := strings.Join(r.buildJournal(p, r.quest, r.stage(p), nil), "\n")
	if !strings.Contains(journal, "QUEST COMPLETE!") {
		t.Fatalf("journal = %q", journal)
	}
}

func TestRegicideObstacles(t *testing.T) {
	h := newP163cHarness(t)
	p, session := newTestPlayer("regobs")
	r := h.reg
	p163cSetLevel(p, game.SkillAgility, 56)

	// Dense forest blocked before the tracker explains it.
	p.SetLocation(game.Location{X: 2290, Y: 3214, Z: 0})
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: 3937, Location: game.Location{X: 2291, Y: 3214, Z: 0}})
	if p.Location().X != 2290 {
		t.Fatal("crossed dense forest early")
	}

	// Tripwire snag: message + poison, still crosses.
	r.random = func() float64 { return 0.99 }
	p.SetLocation(game.Location{X: 2280, Y: 3200, Z: 0})
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 3920,
		Option: "Step-over", HasOption: true,
		Location: game.Location{X: 2281, Y: 3200, Z: 0}}
	r.handleObjectInteraction(event)
	if !event.Handled {
		t.Fatal("tripwire not handled")
	}
	snagged := false
	for _, message := range session.messages {
		if strings.Contains(message, "snag the trip wire") {
			snagged = true
		}
	}
	if !snagged {
		t.Fatalf("no snag message in %v", session.messages)
	}
	if p.Location().Y == 3200 {
		t.Fatal("tripwire did not cross")
	}

	// Tripwire clean step-over.
	r.random = func() float64 { return 0 }
	p2, session2 := newTestPlayer("regobs2")
	p163cSetLevel(p2, game.SkillAgility, 56)
	p2.SetLocation(game.Location{X: 2280, Y: 3200, Z: 0})
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p2, ObjectID: 3921,
		Option: "Step-over", HasOption: true,
		Location: game.Location{X: 2281, Y: 3200, Z: 0}})
	for _, message := range session2.messages {
		if strings.Contains(message, "snag") {
			t.Fatal("clean step-over snagged")
		}
	}

	// Arandar gate needs the scroll stage.
	p.SetLocation(game.Location{X: 2550, Y: 3300, Z: 0})
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: regHugeGate1, Location: game.Location{X: 2551, Y: 3300, Z: 0}})
	if p.Location().Y != 3300 {
		t.Fatal("gate passed early")
	}
	r.quest.SetStage(p, regStageReportedIorwerth)
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: regHugeGate1, Location: game.Location{X: 2551, Y: 3300, Z: 0}})
	if p.Location().Y == 3300 {
		t.Fatal("gate did not pass at stage 13")
	}

	// Well climb only mid-quest.
	p3, _ := newTestPlayer("regwell")
	p3.SetLocation(game.Location{X: 2312, Y: 3216, Z: 0})
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p3,
		ObjectID: regWell1, Location: game.Location{X: 2312, Y: 3216, Z: 0}})
	if p3.Location().Z != 0 {
		t.Fatal("well climbed before starting")
	}
	r.quest.SetStage(p3, regStageSpokenLathas)
	r.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p3,
		ObjectID: regWell1, Location: game.Location{X: 2312, Y: 3216, Z: 0}})
	if p3.Location() != (game.Location{X: 2343, Y: 9622, Z: 0}) {
		t.Fatalf("well landed at %v", p3.Location())
	}
}
