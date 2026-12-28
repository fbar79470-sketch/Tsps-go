package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p133Condition(answer func(*plugins.NpcDialogueConditionEvent) *bool,
	p *game.Player, npcID int, text, stepID string) (bool, bool) {
	got := answer(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text,
		StepID:             stepID,
	})
	if got == nil {
		return false, false
	}
	return *got, true
}

func TestDeviousMindsStartGateAndCrafting(t *testing.T) {
	env := newP133Env(t)
	d := env.devious
	p, session := p133Player("dvmstart")

	variant := func(npcID int) string {
		return p133Variant(d.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
	}
	// Unqualified: the Monk requirements page (flat).
	if got := variant(dvmMonkNPCID); got != dvmMonkPage+"/" {
		t.Fatalf("monk unqualified = %q", got)
	}
	if got, ok := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondNotSpoken); !ok || !got {
		t.Fatalf("not-spoken first = %v,%v, want true,true", got, ok)
	}
	if got, ok := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondSpoken); !ok || !got {
		t.Fatalf("spoken after met = %v,%v, want true,true", got, ok)
	}
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondMeetsReq); got {
		t.Fatal("meets-requirements true for a fresh player")
	}
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondMissingGate); !got {
		t.Fatal("missing-requirements false for a fresh player")
	}
	if !p133JournalHas(d.journal(p, d.quest, 0, nil), "Enter the Abyss") {
		t.Fatal("stage 0 journal lacks requirements")
	}

	// Skills alone do not open the gate; all four
	// prerequisite quests are needed.
	p133SetSkill(p, game.SkillRunecrafting, 50)
	p133SetSkill(p, game.SkillFletching, 50)
	p133SetSkill(p, game.SkillSmithing, 65)
	for _, key := range []string{"enter_the_abyss", "wanted", "troll_stronghold"} {
		env.completePrereq(p, key)
	}
	if got := variant(dvmMonkNPCID); got != dvmMonkPage+"/" {
		t.Fatalf("monk missing Doric's = %q", got)
	}
	env.completePrereq(p, "dorics_quest")
	if got := variant(dvmMonkNPCID); got != dvmVStart {
		t.Fatalf("monk qualified = %q", got)
	}
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondMissingReq); got {
		t.Fatal("missing-skills true at 65/50/50")
	}
	// 65 Smithing may be missing at the start: the
	// transcript only warns.
	p.Skills().SetCurrentLevels(game.SkillSmithing, 60)
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondMissingReq); !got {
		t.Fatal("missing-skills false at 60 Smithing")
	}
	d.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: dvmMonkNPCID, Hook: dvmStartHook})
	if d.quest.GetStage(p) != dvmStageStarted {
		t.Fatalf("stage after start = %d, want 1", d.quest.GetStage(p))
	}
	if session.varbitStat[dvmMainVarbit] != dvmWireStarted {
		t.Fatalf("main varbit = %d, want 10", session.varbitStat[dvmMainVarbit])
	}
	if got := variant(dvmMonkNPCID); got != dvmVMonkAgain {
		t.Fatalf("monk stage 1 = %q", got)
	}

	// Whetstone: 65 Smithing enforced there.
	p81Give(p, 1315, 1) // mithril 2h sword
	grind := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dvmWhetstoneID, ItemID: 1315}
	d.handleItemOnObject(grind)
	if !grind.Handled || !session.hasMessage("You need a Smithing level of 65 to grind this blade.") {
		t.Fatal("whetstone under 65 Smithing not refused")
	}
	p.Skills().SetCurrentLevels(game.SkillSmithing, 65)
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dvmWhetstoneID, ItemID: 1315})
	if got := env.lastStart(t).Variant; got != dvmVGrind {
		t.Fatalf("grind variant = %q", got)
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmMonkNPCID, StepID: dvmActGrindDone})
	if d.quest.GetStage(p) != dvmStageSlender || !p81Has(p, dvmSlenderBladeID, 1) || p81Has(p, 1315, 1) {
		t.Fatal("grind did not produce the slender blade")
	}

	// Stringing: 50 Fletching (current, boostable).
	p81Give(p, 1777, 1) // bow string
	p.Skills().SetCurrentLevels(game.SkillFletching, 40)
	stringUse := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 1777, UsedWithItemID: dvmSlenderBladeID}
	d.handleItemOnItem(stringUse)
	if !stringUse.Handled || !session.hasMessage("You need a Fletching level of 50 to string this blade.") {
		t.Fatal("stringing under 50 Fletching not refused")
	}
	p.Skills().SetCurrentLevels(game.SkillFletching, 50)
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dvmSlenderBladeID, UsedWithItemID: 1777})
	if d.quest.GetStage(p) != dvmStageBowSword || !p81Has(p, dvmBowSwordID, 1) {
		t.Fatal("bow-sword not strung")
	}
	if got := env.lastStart(t).Variant; got != dvmVString {
		t.Fatalf("string variant = %q", got)
	}
	// The transcript's string-done step then no-ops.
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmMonkNPCID, StepID: dvmActStringDone})
	if p.Inventory().GetAmount(dvmBowSwordID) != 1 {
		t.Fatal("string-done action duplicated the bow-sword")
	}
	if got := variant(dvmMonkNPCID); got != dvmVBringSword {
		t.Fatalf("monk with bow-sword = %q", got)
	}
}

func TestDeviousMindsPlaythrough(t *testing.T) {
	env := newP133Env(t)
	d := env.devious
	p, session := p133Player("dvmplay")
	d.quest.SetStage(p, dvmStageBowSword)
	p81Give(p, dvmBowSwordID, 1)

	// Hand in the bow-sword (wire 20), receive the orb.
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmMonkNPCID, StepID: dvmActGiveSword})
	if p81Has(p, dvmBowSwordID, 1) || session.varbitStat[dvmMainVarbit] != dvmWireBowSword {
		t.Fatal("bow-sword hand-in / wire 20 missing")
	}
	if got := d.stageWire(dvmStageBowSword, p); got != dvmWireBowSword {
		t.Fatalf("stageWire bow-sword given = %d, want 20", got)
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmMonkNPCID, StepID: dvmActReceiveOrb})
	if d.quest.GetStage(p) != dvmStageOrbGiven || !p81Has(p, dvmOrbID, 1) ||
		session.varbitStat[dvmMainVarbit] != dvmWireOrbGiven {
		t.Fatal("orb not received / stage not 4 / wire not 30")
	}
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondHasOrb); !got {
		t.Fatal("has-orb false while carrying the orb")
	}
	if got := p133Variant(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dvmMonkNPCID})); got != dvmVAfterOrb {
		t.Fatalf("monk after orb = %q", got)
	}

	// Wrong pouches play their refusals; a degraded
	// large pouch is left unhandled.
	for _, tc := range []struct {
		pouch   int
		variant string
	}{
		{dvmSmallPouchID, dvmVOrbSmall},
		{5510, dvmVOrbMedium},
		{5514, dvmVOrbGiant},
	} {
		p81Give(p, tc.pouch, 1)
		use := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: dvmOrbID, UsedWithItemID: tc.pouch}
		d.handleItemOnItem(use)
		if !use.Handled || env.lastStart(t).Variant != tc.variant || !p81Has(p, dvmOrbID, 1) {
			t.Fatalf("pouch %d variant = %q handled=%v", tc.pouch, env.lastStart(t).Variant, use.Handled)
		}
		p81Delete(p, tc.pouch, 1)
	}
	degraded := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: dvmOrbID, UsedWithItemID: 5513}
	d.handleItemOnItem(degraded)
	if degraded.Handled {
		t.Fatal("degraded large pouch claimed the orb")
	}

	// Large pouch hides the orb; Check/Empty round-trip.
	p81Give(p, dvmLargePouchID, 1)
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dvmLargePouchID, UsedWithItemID: dvmOrbID})
	if d.quest.GetStage(p) != dvmStageOrbInPouch || !p81Has(p, dvmOrbPouchID, 1) ||
		p81Has(p, dvmOrbID, 1) || env.lastStart(t).Variant != dvmVOrbLarge {
		t.Fatal("orb not hidden in the large pouch")
	}
	if !d.handlePouchCheck(&plugins.PluginItemActionEvent{Player: p, ItemID: dvmOrbPouchID}) ||
		env.lastStart(t).Variant != dvmVOrbCheck {
		t.Fatal("pouch check variant missing")
	}
	if !d.handlePouchEmpty(&plugins.PluginItemActionEvent{Player: p, ItemID: dvmOrbPouchID}) {
		t.Fatal("pouch empty not claimed")
	}
	if d.quest.GetStage(p) != dvmStageOrbGiven || !p81Has(p, dvmOrbID, 1) ||
		!p81Has(p, dvmLargePouchID, 1) || env.lastStart(t).Variant != dvmVOrbEmpty {
		t.Fatal("pouch empty did not restore orb + pouch / stage 4")
	}
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dvmOrbID, UsedWithItemID: dvmLargePouchID})
	if d.quest.GetStage(p) != dvmStageOrbInPouch {
		t.Fatal("orb not re-hidden")
	}

	// Bare orb on the altar is refused in dialogue; the
	// pouch triggers the cutscene placement.
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dvmEntranaAltarID, ItemID: dvmOrbID})
	if got := env.lastStart(t).Variant; got != dvmVOrbOnAltar {
		t.Fatalf("orb-on-altar variant = %q", got)
	}
	place := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dvmEntranaAltarID, ItemID: dvmOrbPouchID}
	d.handleItemOnObject(place)
	if !place.Handled || d.quest.GetStage(p) != dvmStageAltar || p81Has(p, dvmOrbPouchID, 1) {
		t.Fatal("pouch placement did not advance to stage 6")
	}
	if session.varbitStat[dvmMonkVarbit] != 1 || session.varbitStat[dvmAltarVarbit] != dvmAltarPouch ||
		session.varbitStat[dvmMainVarbit] != dvmWireCutscene {
		t.Fatalf("varbits monk/altar/main = %d/%d/%d, want 1/1/40",
			session.varbitStat[dvmMonkVarbit], session.varbitStat[dvmAltarVarbit],
			session.varbitStat[dvmMainVarbit])
	}
	if got := env.lastStart(t).Variant; got != dvmVPlacePouch {
		t.Fatalf("place-pouch variant = %q", got)
	}
	// Cutscene lines land in the chatbox; the last one
	// scorches the altar.
	d.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dvmHighPriestNPCID, StepID: "gQKdJg", Text: "The orb glows..."})
	if !session.hasMessage("The orb glows...") {
		t.Fatal("cutscene line not sent")
	}
	d.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dvmHighPriestNPCID, StepID: dvmActCutsceneEnd, Text: "Boom."})
	if session.varbitStat[dvmAltarVarbit] != dvmAltarScorch {
		t.Fatal("altar not scorched at cutscene end")
	}

	// High Priest surprise, dead monk, report, Tiffy.
	variant := func(npcID int) string {
		return p133Variant(d.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
	}
	if got := variant(dvmHighPriestNPCID); got != dvmVSurprise || d.quest.GetStage(p) != dvmStagePriestTold {
		t.Fatalf("priest surprise = %q stage %d", got, d.quest.GetStage(p))
	}
	if got := variant(dvmHighPriest3ID); got != dvmVPriestAgain {
		t.Fatalf("priest again = %q", got)
	}
	dead := game.NewNPC(dvmDeadMonkNPCID, p.Location())
	if !d.handleDeadMonkSearch(&plugins.NpcInteractionEvent{
		Player: p, NPC: dead, NpcID: dvmDeadMonkNPCID, Action: "Search"}) ||
		env.lastStart(t).Variant != dvmVFindDeadMonk {
		t.Fatal("dead monk search variant missing")
	}
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmDeadMonkNPCID, StepID: dvmActFindDead})
	if d.quest.GetStage(p) != dvmStageDeadMonk || session.varbitStat[dvmMainVarbit] != dvmWireDeadMonk {
		t.Fatal("dead monk stage/wire not 8/60")
	}
	if got := variant(dvmHighPriestNPCID); got != dvmVReturnPriest || d.quest.GetStage(p) != dvmStageReturned {
		t.Fatalf("return to priest = %q stage %d", got, d.quest.GetStage(p))
	}
	if got := variant(4687); got != dvmVTiffyReport {
		t.Fatalf("Sir Tiffy report = %q", got)
	}

	fletchXP := p.Skills().Experience(game.SkillFletching)
	rcXP := p.Skills().Experience(game.SkillRunecrafting)
	smithXP := p.Skills().Experience(game.SkillSmithing)
	complete := &game.NpcDialogueActionEvent{Player: p, NPCID: 4687, StepID: dvmActComplete}
	d.handleAction(complete)
	if !complete.Handled || !complete.End || !d.quest.IsComplete(p) {
		t.Fatal("completion action did not complete the quest")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if p.Skills().Experience(game.SkillFletching)-fletchXP != 5000 ||
		p.Skills().Experience(game.SkillRunecrafting)-rcXP != 5000 ||
		p.Skills().Experience(game.SkillSmithing)-smithXP != 6500 {
		t.Fatal("XP rewards wrong")
	}
	if session.varbitStat[dvmMainVarbit] != dvmWireComplete {
		t.Fatalf("main varbit = %d, want 80", session.varbitStat[dvmMainVarbit])
	}
	if !p133JournalHas(d.journal(p, d.quest, dvmStageComplete, nil), "QUEST COMPLETE!") {
		t.Fatal("complete journal missing")
	}
	// Dead monk keeps its search variant after the quest.
	if !d.handleDeadMonkSearch(&plugins.NpcInteractionEvent{
		Player: p, NPC: dead, NpcID: dvmDeadMonkNPCID, Action: "Search"}) {
		t.Fatal("post-quest dead monk search refused")
	}
}

func TestDeviousMindsColossalPouchAndLoginReplay(t *testing.T) {
	env := newP133Env(t)
	d := env.devious
	p, session := p133Player("dvmcolossal")
	d.quest.SetStage(p, dvmStageOrbGiven)
	p81Give(p, dvmOrbID, 1)
	p81Give(p, 26786, 1) // colossal pouch variant

	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dvmOrbID, UsedWithItemID: 26786})
	if d.quest.GetStage(p) != dvmStageOrbInPouch || !p81Has(p, dvmColossalOrbPouchID, 1) ||
		!session.hasMessage("You hide the orb in the pouch.") {
		t.Fatal("colossal orb pouch not made")
	}
	// Empty returns the exact base pouch.
	if !d.handlePouchEmpty(&plugins.PluginItemActionEvent{Player: p, ItemID: dvmColossalOrbPouchID}) {
		t.Fatal("colossal empty not claimed")
	}
	if !p81Has(p, 26786, 1) || !p81Has(p, dvmOrbID, 1) || d.quest.GetStage(p) != dvmStageOrbGiven {
		t.Fatal("colossal empty did not restore 26786 + orb")
	}
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 26786, UsedWithItemID: dvmOrbID})
	// The colossal pouch survives the altar blast.
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dvmEntranaAltarID, ItemID: dvmColossalOrbPouchID})
	if d.quest.GetStage(p) != dvmStageAltar || !p81Has(p, dvmColossalOrbPouchID, 1) ||
		!session.hasMessage("The colossal pouch was so strong that it survived the blast from the glowing orb.") {
		t.Fatal("colossal pouch did not survive the altar")
	}

	// Login/bootstrap replay of the sibling varbits.
	session.varbitStat = map[int]int{}
	d.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if session.varbitStat[dvmMonkVarbit] != 1 || session.varbitStat[dvmAltarVarbit] != dvmAltarScorch {
		t.Fatalf("login varbits monk/altar = %d/%d, want 1/2",
			session.varbitStat[dvmMonkVarbit], session.varbitStat[dvmAltarVarbit])
	}
	session.varbitStat = map[int]int{}
	d.handleBootstrap(p)
	if session.varbitStat[dvmMonkVarbit] != 1 || session.varbitStat[dvmAltarVarbit] != dvmAltarScorch {
		t.Fatal("bootstrap varbit replay missing")
	}
	// Stage-changed mirror (the ::quest jump path).
	p2, session2 := p133Player("dvmstagechange")
	d.handleStageChanged(&game.QuestStageChangedEvent{Player: p2, Key: "devious_minds", Stage: 6})
	if session2.varbitStat[dvmMonkVarbit] != 0 {
		t.Fatal("stage-changed sent monk=1 before the altar stage")
	}
	d.quest.SetStage(p2, dvmStageAltar)
	if session2.varbitStat[dvmMonkVarbit] != 1 {
		t.Fatal("SetStage did not mirror the monk varbit")
	}
}

func TestDeviousMindsLostOrbAndWire(t *testing.T) {
	env := newP133Env(t)
	d := env.devious
	p, session := p133Player("dvmlost")
	d.quest.SetStage(p, dvmStageOrbInPouch)
	// Lost the orb pouch: the monk reissues the orb and
	// the orb-in-pouch leg reopens.
	d.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: dvmMonkNPCID, StepID: dvmActReceiveOrb2})
	if !p81Has(p, dvmOrbID, 1) || d.quest.GetStage(p) != dvmStageOrbGiven {
		t.Fatal("replacement orb / stage reset missing")
	}
	if got, _ := p133Condition(d.answerCondition, p, dvmMonkNPCID, "", dvmCondLostOrb); got {
		t.Fatal("lost-orb true while carrying the orb")
	}
	// Full pack refuses the orb.
	p2, session2 := p133Player("dvmfull")
	d.quest.SetStage(p2, dvmStageBowSword)
	k132aFillPack(p2)
	d.handleAction(&game.NpcDialogueActionEvent{Player: p2, NPCID: dvmMonkNPCID, StepID: dvmActReceiveOrb})
	if d.quest.GetStage(p2) != dvmStageBowSword ||
		!session2.hasMessage("You need a free inventory slot to take the orb.") {
		t.Fatal("full-pack orb not refused")
	}
	_ = session

	// Wire mapping for every durable stage.
	want := map[int]int{
		0: 0, 1: 10, 2: 10, 3: 10, 4: 30, 5: 30,
		6: 40, 7: 50, 8: 60, 9: 70, 10: 80,
	}
	for stage, wire := range want {
		if got := d.stageWire(stage, p); got != wire {
			t.Fatalf("stageWire(%d) = %d, want %d", stage, got, wire)
		}
	}
}
