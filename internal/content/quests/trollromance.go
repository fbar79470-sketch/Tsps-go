package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Troll Romance (TrollRomance.Quest.js, 594 lines,
// members). The words come from the "Troll Romance"
// transcript page; this plugin supplies the variant
// selector for Ug, Aga, Arrg, Tenzing and Dunstan, the
// start hook, the sled-making and waxing hand-ins, the
// Trollweiss cave/slope route, the flower pickups, the
// Arrg arena fight and the completion reward.
//
// Stages (varp 385, "troll_love" in the cache varp
// dump; the wiki publishes no per-stage values, so
// these follow Quest Helper's varp-driven guide): 5
// started (Aga next), 10 Aga told (Tenzing next), 15
// Tenzing told (Dunstan next), 20 Dunstan agreed (bring
// materials), 22 sled made, 25 sled waxed (ride the
// slope), 30 Trollweiss picked (give it to Ug), 35
// given to Ug (defeat Arrg), 40 Arrg defeated (return
// to Ug), 45 complete. 45 is our completion value; the
// last value Quest Helper guides on is 40.
//
// Requirements per the OSRS Wiki: Troll Stronghold
// (and so Death Plateau) complete, 28 Agility to
// descend the slope (enforced at the slope, and at the
// start hook as upstream does). Rewards per the wiki:
// 2 QP, 8,000 Agility XP, 4,000 Strength XP, 1 uncut
// diamond, 2 uncut rubies, 4 uncut emeralds and a sled.
//
// Approximations (upstream's, kept): the sled ride is a
// moveTo cutscene over collision-checked tiles rather
// than real slide physics; the ice troll cave is walked
// for real, but its two ends are teleported (5007 ->
// 2803,10190; crevasse 5025 -> 2773,3837) because
// nothing else wires the crevasse; Arrg is spawned
// owner-only in the real Troll arena (2905,3621 /
// 2908,3621) and killed, not trapped; the bucket of
// wax is consumed by the wax mix, as the wiki lists no
// empty-bucket byproduct; "getting-started-talking-to-
// aga-again" is used from stage 10 (after the love-life
// talk).
//
// Fidelity fixes for two dump defects: the "I need a
// sled!!" -> "Yes." branch's jump (b4PZnn) has no
// target and NpcDialogues' fallback splices Ug's start
// lines in, so the answer is replayed with the material
// lines the "No." branch shares; and a refused start
// (Troll Stronghold incomplete) drops Ug's acceptance
// lines so only the refusal message is seen.

const (
	trmPage      = "Troll Romance"
	trmVarp      = 385 // troll_love
	trmStartHook = "quest:troll-romance:start"

	trmStageStarted       = 5
	trmStageAgaTold       = 10
	trmStageTenzingTold   = 15
	trmStageDunstanAgreed = 20
	trmStageSled          = 22
	trmStageSledWaxed     = 25
	trmStageFlower        = 30
	trmStageFlowerGiven   = 35
	trmStageArrgDefeated  = 40
	trmStageComplete      = 45

	// NPC ids (NpcIdentifiers in the cache dump).
	trmUgNPCID       = 640  // UG
	trmUg2NPCID      = 644  // UG_2
	trmAgaNPCID      = 641  // AGA
	trmArrgNPCID     = 642  // ARRG
	trmArrg2NPCID    = 643  // ARRG_2, the attackable one
	trmTenzingNPCID  = 4094 // TENZING
	trmDunstanNPCID  = 4105 // DUNSTAN
	trmRareFlowersID = 5006 // ObjectIdentifiers.RARE_FLOWERS
	trmCaveEntrance  = 5007 // ObjectIdentifiers.CAVE_ENTRANCE_26
	trmSlopeID       = 5015 // ObjectIdentifiers.SLOPE
	trmCrevasseID    = 5025 // ObjectIdentifiers.CREVASSE

	// Item ids (ItemIdentifiers in the cache dump).
	trmSledID          = 4083 // SLED
	trmWaxedSledID     = 4084 // SLED_2
	trmWaxID           = 4085 // WAX
	trmTrollweissID    = 4086 // TROLLWEISS
	trmBucketOfWaxID   = 30   // BUCKET_OF_WAX
	trmCakeTinID       = 1887 // CAKE_TIN
	trmSwampTarID      = 1939 // SWAMP_TAR
	trmMapleLogsID     = 1517 // MAPLE_LOGS
	trmYewLogsID       = 1515 // YEW_LOGS
	trmIronBarID       = 2351 // IRON_BAR
	trmRopeID          = 954  // ROPE
	trmUncutDiamondID  = 1617 // UNCUT_DIAMOND
	trmUncutRubyID     = 1619 // UNCUT_RUBY
	trmUncutEmeraldID  = 1621 // UNCUT_EMERALD
	trmAgilityReq      = 28
	trmTobogganMoveSeq = 1462 // toboggan moving
	trmTobogganCrash   = 1464 // toboggan crashing

	// Dunstan's first-talk variant, whose "Yes." jump
	// lost its target in the dump.
	trmDunstanIntroVariant = "finding-the-flowers-talking-to-dunstan"
	// Dunstan's transcript message that hands over the
	// sled.
	trmSledHandedOverID = "-LrN_g"
	// Ug's "Congratulations! Quest complete!" action.
	trmCompleteActionID = "ri6lci"
)

// The lines the "Yes." options play before the missing
// jump, dropped when the start was refused.
var trmAcceptanceLines = []string{
	"Don't worry now, I'll see what I can do.",
	"You help Ug? You nice, maybe Ug not eat you!",
	"Errrr... thanks... I think?",
	"I will go and talk to Aga.",
}

var (
	trmUgIDs   = map[int]bool{trmUgNPCID: true, trmUg2NPCID: true}
	trmArrgIDs = map[int]bool{trmArrgNPCID: true, trmArrg2NPCID: true}
	// The summit run: first slide at 2772/2773,3835 down
	// to the crash site by the flowers.
	trmSlopeTiles    = map[[2]int]bool{{2772, 3835}: true, {2773, 3835}: true}
	trmSledMidpoint1 = game.Location{X: 2771, Y: 3818, Z: 0}
	trmSledMidpoint2 = game.Location{X: 2785, Y: 3807, Z: 0}
	trmSledLanding   = game.Location{X: 2803, Y: 3786, Z: 0}
	trmCaveInterior  = game.Location{X: 2803, Y: 10190, Z: 0}
	trmSummitExit    = game.Location{X: 2773, Y: 3837, Z: 0}
	trmArenaTeleport = game.Location{X: 2905, Y: 3621, Z: 0}
	trmArenaSpawn    = game.Location{X: 2908, Y: 3621, Z: 0}
)

type trollRomance struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	// The arena Arrg spawned for each challenger.
	arenaArrg map[*game.Player]*game.NPC
	// Players whose quest-start refusal must drop Ug's
	// acceptance lines (upstream's WeakSet).
	refusingStart map[*game.Player]bool
}

func trmHasMaterials(p *game.Player) bool {
	logs := p81Has(p, trmMapleLogsID, 1) || p81Has(p, trmYewLogsID, 1)
	return logs && p81Has(p, trmIronBarID, 1) && p81Has(p, trmRopeID, 1)
}

func trmHasWaxedSled(p *game.Player) bool {
	if p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == trmWaxedSledID {
		return true
	}
	return p81Has(p, trmWaxedSledID, 1)
}

// trollStrongholdComplete queries Troll Stronghold
// through the quest:is-complete contract; unregistered
// reads false, as upstream unanswered.
func (t *trollRomance) trollStrongholdComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "troll_stronghold"}
	t.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

// later schedules fn after ticks, or runs it at once
// with no task manager (upstream's CountdownTask
// fallback).
func (t *trollRomance) later(ticks int, fn func()) {
	if t.rt.taskManager() == nil {
		fn()
		return
	}
	t.rt.p81Later(new(int), ticks, fn)
}

func (t *trollRomance) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= trmStageComplete:
		return []string{
			"<str>I helped Ug win the heart of Aga.</str>",
			"<str>I fetched Trollweiss from Trollweiss Mountain.</str>",
			"<str>I defeated Arrg in the Troll arena.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= trmStageArrgDefeated:
		return []string{"I have defeated Arrg.", "I should tell <col=800000>Ug</col> the good news."}
	case stage >= trmStageFlowerGiven:
		return []string{"Ug has the Trollweiss.", "I must defeat <col=800000>Arrg</col> in the Troll arena."}
	case stage >= trmStageFlower:
		return []string{"I picked the Trollweiss.", "I should give it to <col=800000>Ug</col> in the Troll Stronghold."}
	case stage >= trmStageSledWaxed:
		return []string{
			"My sled is waxed.",
			"I should ride down the Trollweiss Mountain slope and pick the flowers.",
		}
	case stage >= trmStageSled:
		return []string{
			"Dunstan made me a sled.",
			"It needs waxing: use swamp tar on a bucket of wax with a cake tin, then use the wax on the sled.",
		}
	case stage >= trmStageDunstanAgreed:
		return []string{
			"Dunstan will make me a sled for a maple or yew log, an iron bar and some rope.",
		}
	case stage >= trmStageTenzingTold:
		return []string{"Tenzing told me a sled is the only way down.", "I should ask <col=800000>Dunstan</col> in Burthorpe to make one."}
	case stage >= trmStageAgaTold:
		return []string{
			"Aga wants a Trollweiss flower.",
			"Someone who has lived in the mountains might know where it grows - Tenzing the sherpa.",
		}
	case stage >= trmStageStarted:
		return []string{"Ug is in love with Aga.", "I should talk to <col=800000>Aga</col> north of Ug."}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Ug</col> in the Troll Stronghold.",
		"It requires completion of Troll Stronghold and 28 Agility.",
	}
}

func trmReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillAgility, 8000)
	p.Skills().AddExperiences(game.SkillStrength, 4000)
	giveReward(p, trmUncutDiamondID, 1)
	giveReward(p, trmUncutRubyID, 2)
	giveReward(p, trmUncutEmeraldID, 4)
}

// selectVariant picks which transcript variant each
// speaker plays, by quest stage. Bare answers are
// upstream's bare variant names; page-qualified ones
// its {page, variant} objects.
func (t *trollRomance) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := t.quest.GetStage(p)
	switch {
	case trmUgIDs[ctx.NpcID]:
		switch {
		case stage >= trmStageComplete:
			return p81Variant("Ug", "after-troll-romance")
		case stage >= trmStageArrgDefeated:
			return plugins.DialogueVariant("returning-to-ug-talking-to-ug-after-defeating-arrg")
		case stage >= trmStageFlowerGiven:
			return plugins.DialogueVariant("returning-to-ug-talking-to-ug-before-defeating-argg")
		case stage >= trmStageFlower && p81Has(p, trmTrollweissID, 1):
			p81Delete(p, trmTrollweissID, 1)
			t.quest.SetStage(p, trmStageFlowerGiven)
			return plugins.DialogueVariant("returning-to-ug-talking-to-ug")
		case stage >= trmStageTenzingTold:
			return plugins.DialogueVariant("finding-the-flowers-talking-to-ug")
		case stage >= trmStageAgaTold:
			return plugins.DialogueVariant("getting-started-returning-to-ug")
		case stage >= trmStageStarted:
			return plugins.DialogueVariant("getting-started-talking-to-ug-again")
		}
		return plugins.DialogueVariant("getting-started-talking-to-ug")
	case ctx.NpcID == trmAgaNPCID:
		switch {
		case stage >= trmStageComplete:
			return p81Variant("Aga", "after-troll-romance")
		case stage >= trmStageAgaTold:
			return plugins.DialogueVariant("getting-started-talking-to-aga-again")
		case stage >= trmStageStarted:
			return plugins.DialogueVariant("getting-started-talking-to-aga")
		}
	case trmArrgIDs[ctx.NpcID]:
		switch {
		case stage >= trmStageComplete:
			return p81Variant("Arrg", "after-troll-romance")
		case stage >= trmStageArrgDefeated:
			return plugins.DialogueVariant("returning-to-ug-talking-to-arrg-after-defeating-him")
		case stage >= trmStageFlowerGiven:
			return plugins.DialogueVariant("returning-to-ug-challenging-argg")
		case stage >= trmStageStarted:
			return plugins.DialogueVariant("getting-started-talking-to-arrg")
		}
	case ctx.NpcID == trmTenzingNPCID:
		if stage >= trmStageAgaTold && stage < trmStageTenzingTold {
			return plugins.DialogueVariant("finding-the-flowers-talking-to-tenzing")
		}
		// Once Troll Romance owns Tenzing, keep Troll
		// Stronghold's stale variant away.
		if stage >= trmStageStarted {
			return p81Variant("Tenzing", "after-death-plateau")
		}
	case ctx.NpcID == trmDunstanNPCID:
		switch {
		case stage == trmStageTenzingTold:
			return plugins.DialogueVariant(trmDunstanIntroVariant)
		case stage >= trmStageComplete:
			if trmHasMaterials(p) {
				return plugins.DialogueVariant("finding-the-flowers-talking-to-dunstan-with-materials")
			}
			return p81Variant("Dunstan", "standard-dialogue")
		case stage >= trmStageDunstanAgreed:
			if trmHasMaterials(p) {
				return plugins.DialogueVariant("finding-the-flowers-talking-to-dunstan-with-materials")
			}
			if !p81Has(p, trmSledID, 1) && !p81Has(p, trmWaxedSledID, 1) {
				return plugins.DialogueVariant("finding-the-flowers-talking-to-dunstan-again-without-materials")
			}
			return plugins.DialogueVariant("finding-the-flowers-talking-to-dunstan-again-before-waxing-the-sled")
		case stage >= trmStageStarted:
			return p81Variant("Dunstan", "standard-dialogue")
		}
	}
	return nil
}

// handleChoice moves the stage along on the "what do I
// do next" choices, mid-conversation.
func (t *trollRomance) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.Option == "" {
		return
	}
	stage := t.quest.GetStage(event.Player)
	switch {
	case event.NPCID == trmAgaNPCID && stage == trmStageStarted &&
		event.Option == "So... how's your... um... love life?":
		t.quest.SetStage(event.Player, trmStageAgaTold)
	case event.NPCID == trmTenzingNPCID && stage == trmStageAgaTold &&
		event.Option == "What would I need to make such a sled?":
		t.quest.SetStage(event.Player, trmStageTenzingTold)
	case event.NPCID == trmDunstanNPCID && stage == trmStageTenzingTold &&
		event.Option == "I need a sled!!":
		t.quest.SetStage(event.Player, trmStageDunstanAgreed)
	}
}

func (t *trollRomance) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !trmUgIDs[event.NPCID] || event.Hook != trmStartHook {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) != 0 {
		return
	}
	if !t.trollStrongholdComplete(p) {
		t.refusingStart[p] = true
		p.SendMessage("You must complete Troll Stronghold before you can help Ug.")
		return
	}
	if p.Skills().MaxLevel(game.SkillAgility) < trmAgilityReq {
		p.SendMessage("You need an Agility level of at least 28 to start this quest.")
		return
	}
	t.quest.SetStage(p, trmStageStarted)
}

// handleLine drops the acceptance lines when the chosen
// "Yes." could not start the quest.
func (t *trollRomance) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !trmUgIDs[event.NPCID] || !t.refusingStart[event.Player] {
		return
	}
	for i, line := range trmAcceptanceLines {
		if event.Text != line {
			continue
		}
		event.Skip = true
		if i == len(trmAcceptanceLines)-1 {
			delete(t.refusingStart, event.Player)
		}
		return
	}
}

// trmOptionSteps is the first option with this text,
// searching nested (line-attached) steps too; nil when
// absent.
func trmOptionSteps(steps []definition.DialogueStep, text string) []definition.DialogueStep {
	for _, step := range steps {
		for _, option := range step.Options {
			if option.Text == text {
				return option.Steps
			}
		}
		if nested := trmOptionSteps(step.Steps, text); nested != nil {
			return nested
		}
	}
	return nil
}

// trmDunstanAgreementSteps is what Dunstan should say
// after "I need a sled!!" -> "Yes.": his question, then
// the material request taken from the shared lines of
// the "No." branch, since the dump's jump target is
// missing and the fallback lands in Ug's start.
func trmDunstanAgreementSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	replies := trmOptionSteps(steps, "I need a sled!!")
	if replies == nil {
		return nil
	}
	accepted := trmOptionSteps(replies, "Yes.")
	declined := trmOptionSteps(replies, "No.")
	if accepted == nil || declined == nil {
		return nil
	}
	var out []definition.DialogueStep
	for _, step := range accepted {
		if step.Type != "jump" {
			out = append(out, step)
		}
	}
	const marker = "I need the sled to get to a certain location in the mountains."
	for i, step := range declined {
		if step.HasPlayer && step.PlayerText == marker {
			return append(out, declined[i+1:]...)
		}
	}
	return nil
}

// fixDunstanSledAnswer replays the answer a tick later,
// replacing the branch the broken jump starts.
func (t *trollRomance) fixDunstanSledAnswer(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != trmDunstanNPCID || event.Option != "Yes." {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) != trmStageDunstanAgreed {
		return
	}
	t.later(1, func() {
		if !p.IsRegistered() {
			return
		}
		t.rt.startTranscriptSelect(p, trmDunstanNPCID, trmPage,
			trmDunstanIntroVariant, nil, trmDunstanAgreementSteps)
	})
}

func (t *trollRomance) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == trmCompleteActionID {
		event.Handled = true
		event.End = true
		if t.quest.GetStage(p) >= trmStageArrgDefeated && !t.quest.IsComplete(p) {
			t.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if event.Kind == "message" && event.StepID == trmSledHandedOverID {
		if !trmHasMaterials(p) {
			return
		}
		logs := trmYewLogsID
		if p81Has(p, trmMapleLogsID, 1) {
			logs = trmMapleLogsID
		}
		p81Delete(p, logs, 1)
		p81Delete(p, trmIronBarID, 1)
		p81Delete(p, trmRopeID, 1)
		p81Give(p, trmSledID, 1)
		if t.quest.GetStage(p) < trmStageSled {
			t.quest.SetStage(p, trmStageSled)
		}
		return
	}
	if event.Action == "teleport" && trmArrgIDs[event.NPCID] {
		event.Handled = true
		t.startArenaFight(p)
	}
}

// handleItemOnItem: swamp tar + bucket of wax (with a
// cake tin) makes wax; wax turns the sled into a waxed
// sled.
func (t *trollRomance) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := func(a, b int) bool {
		return (event.UsedItemID == a && event.UsedWithItemID == b) ||
			(event.UsedItemID == b && event.UsedWithItemID == a)
	}
	p := event.Player
	if pair(trmSwampTarID, trmBucketOfWaxID) {
		if t.quest.GetStage(p) < trmStageTenzingTold {
			return
		}
		event.Handled = true
		if !p81Has(p, trmCakeTinID, 1) {
			p.SendMessage("You need a cake tin to store the wax in.")
			return
		}
		p81Delete(p, trmSwampTarID, 1)
		p81Delete(p, trmBucketOfWaxID, 1)
		p81Give(p, trmWaxID, 1)
		p.SendMessage("You make some sled wax.")
		return
	}
	if pair(trmWaxID, trmSledID) {
		event.Handled = true
		p81Delete(p, trmWaxID, 1)
		p81Delete(p, trmSledID, 1)
		p81Give(p, trmWaxedSledID, 1)
		p.SendMessage("You wax the sled. You're now ready to go.")
		if t.quest.GetStage(p) == trmStageSled {
			t.quest.SetStage(p, trmStageSledWaxed)
		}
	}
}

// handleItemOnNpc: using Trollweiss on Aga is always
// refused.
func (t *trollRomance) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	npcID := event.NpcID
	if npcID == 0 && event.Target != nil {
		npcID = event.Target.ID
	}
	if event.ItemID != trmTrollweissID || npcID != trmAgaNPCID {
		return
	}
	event.Handled = true
	event.Player.SendMessage("That's probably not a good idea...")
}

func (t *trollRomance) pickFlower(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("I know it's only a flower, but I haven't got enough space...")
		return
	}
	p81Give(p, trmTrollweissID, 1)
	if stage := t.quest.GetStage(p); stage >= trmStageSledWaxed && stage < trmStageFlower {
		t.quest.SetStage(p, trmStageFlower)
	}
}

// rideSled is the first slide down to the flower patch,
// as a three-hop moveTo cutscene.
func (t *trollRomance) rideSled(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if !trmSlopeTiles[[2]int{event.Location.X, event.Location.Y}] {
		return
	}
	if !t.quest.IsComplete(p) && t.quest.GetStage(p) < trmStageSledWaxed {
		return
	}
	if !trmHasWaxedSled(p) {
		p.SendMessage("You need a waxed sled to slide down here.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillAgility) < trmAgilityReq {
		p.SendMessage("You need an Agility level of 28 to slide down the slope.")
		return
	}
	p.PerformAnimation(trmTobogganMoveSeq, 0)
	p.ForceChat("Here we go!")
	if t.rt.taskManager() == nil {
		p81Move(p, trmSledLanding)
		return
	}
	moves := []struct {
		ticks int
		move  func()
	}{
		{2, func() { p81Move(p, trmSledMidpoint1) }},
		{4, func() { p81Move(p, trmSledMidpoint2) }},
		{6, func() {
			p81Move(p, trmSledLanding)
			p.PerformAnimation(trmTobogganCrash, 0)
		}},
		{7, func() { p.ForceChat("O-oh, this doesn't look good!") }},
		{9, func() { p.ForceChat("And I thought snow was soft...") }},
		{11, func() { p.ForceChat("Although it was a little softer than the rock I hit.") }},
	}
	for _, step := range moves {
		move := step.move
		t.later(step.ticks, func() {
			if p.IsRegistered() {
				move()
			}
		})
	}
}

func (t *trollRomance) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch event.ObjectID {
	case trmRareFlowersID:
		t.pickFlower(event)
	case trmSlopeID:
		t.rideSled(event)
	case trmCaveEntrance:
		event.Handled = true
		p81Move(event.Player, trmCaveInterior)
	case trmCrevasseID:
		event.Handled = true
		p81Move(event.Player, trmSummitExit)
	}
}

// startArenaFight spawns the owner-only Arrg (once per
// challenger) and places the player in the arena.
func (t *trollRomance) startArenaFight(p *game.Player) {
	if _, ok := t.arenaArrg[p]; !ok {
		if npc := p81SpawnOwner(t.api, trmArrg2NPCID, trmArenaSpawn, p); npc != nil {
			t.arenaArrg[p] = npc
		}
	}
	p81Move(p, trmArenaTeleport)
}

func (t *trollRomance) removeArenaArrg(p *game.Player) {
	if npc, ok := t.arenaArrg[p]; ok {
		t.api.RemoveNpc(npc)
		delete(t.arenaArrg, p)
	}
}

func (t *trollRomance) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != trmArrg2NPCID || event.Killer == nil {
		return
	}
	delete(t.arenaArrg, event.Killer)
	if event.NPC != nil {
		event.NPC.ForceChat("Arrg!")
	}
	if stage := t.quest.GetStage(event.Killer); stage >= trmStageFlowerGiven &&
		stage < trmStageArrgDefeated {
		t.quest.SetStage(event.Killer, trmStageArrgDefeated)
	}
}

func (t *trollRomance) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.removeArenaArrg(event.Player)
	delete(t.refusingStart, event.Player)
}

func (t *trollRomance) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		t.rt.refreshQuestList(event.Player, false)
	}
}

func registerTrollRomance(rt *runtime, api *plugins.Api) *trollRomance {
	t := &trollRomance{
		rt: rt, api: api,
		arenaArrg:     make(map[*game.Player]*game.NPC),
		refusingStart: make(map[*game.Player]bool),
	}
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "troll_romance",
		Name:            trmPage,
		VarpID:          trmVarp,
		HasVarp:         true,
		StartedValue:    intPtr(trmStageStarted),
		CompletionValue: intPtr(trmStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 8000, Label: "Agility"},
			{SkillID: game.SkillStrength, Amount: 4000, Label: "Strength"},
		},
		RewardItemID:    intPtr(trmSledID),
		RewardItemLabel: "A sled",
		OtherRewards: []string{
			"1 uncut diamond, 2 uncut rubies, 4 uncut emeralds",
			"Sledding route from Trollweiss Mountain",
		},
		BuildJournal: t.journal,
		OnReward:     trmReward,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:choice", t.fixDunstanSledAnswer)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnItemOnItem(t.handleItemOnItem, nil)
	api.OnItemOnNpc(t.handleItemOnNpc, nil)
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnNpcDeath(t.handleNpcDeath)
	api.OnPlayerLogout(t.handleLogout)
	api.OnPlayerLogin(t.handleLogin)
	return t
}
