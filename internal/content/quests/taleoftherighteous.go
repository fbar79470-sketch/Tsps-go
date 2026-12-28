package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tale of the Righteous (TaleOfTheRighteous.Quest.js, 712
// lines). Words come from the "Tale of the Righteous"
// transcript page (with "Archeio" for his archive teleport
// and the "Historian Duffy"/"Gnosi" post-quest variants);
// this file supplies the per-stage variant selectors, the
// start hook, the four prose-condition answers, the crevice
// rope/entry, the Corrupt Lizardman fight, the unstable
// altar, the trashed house and the completion reward.
//
// Stages (varp 1729 shayzienquest_main, varbit 6358
// shayzienquest): 1 started, 2 Pagida teleported me into
// the prison, 3 read the skeleton writing, 4 reported to
// Phileas, 5 Lord Shayzien approved, 6 Duffy told me about
// the crevice, 7 inspected the crevice, 9 rope attached /
// entered Quidamortem Cave (8 intentionally unused: the
// cave-mouth multi-loc turns roped at index 9), 10 killed
// the Corrupt Lizardman, 11 inspected the unstable altar,
// 12 told Duffy, 13 spoke to Duffy in the cave, 14 spoke
// to Gnosi, 15 reported to Lord Shayzien, 16 entered the
// trashed house, 17 complete. Durable 3-7 send wire
// 5,6,7,8,8; 9+ already match the cache indices. Varbit
// 6359 reward is set on completion; 6360 favour untouched.
//
// Requirements: Client of Kourend, 16 Strength, 10 Mining
// (not boostable). Rewards: 1 QP, 1,500 Mining XP, 8,000
// coins, History and Hearsay memoir page, Shayzien
// graceful recolour, NMZ Corrupt Lizardman unlock.
//
// Gaps/approximations (upstream's, kept): the prison
// puzzle is not simulated (skeleton reachable directly);
// Phileas is a per-player owner-only spawn removed once
// the house is trashed; searching the skeleton gives the
// dusty note silently; no post-quest Phileas variant
// exists; killing the lizardman without inspecting the
// altar closes the Duffy conversation empty.

const (
	totrPage      = "Tale of the Righteous"
	totrStartHook = "quest:tale-of-the-righteous:start"

	totrVarpID       = 1729 // shayzienquest_main
	totrStageVarbit  = 6358 // shayzienquest, bits 0-5
	totrRewardVarbit = 6359 // shayzienquest_reward
	totrStrengthReq  = 16
	totrMiningReq    = 10
	totrMiningXP     = 1500
	totrCoinsReward  = 8000

	totrStageStarted        = 1
	totrStagePrison         = 2
	totrStageSkeletonFound  = 3
	totrStagePhileasReport  = 4
	totrStagePermission     = 5
	totrStageDuffyTold      = 6
	totrStageCreviceFound   = 7
	totrStageRopeAttached   = 9
	totrStageLizardKilled   = 10
	totrStageAltarInspected = 11
	totrStageDuffyReturned  = 12
	totrStageDuffyCave      = 13
	totrStageGnosiTold      = 14
	totrStageLordTold       = 15
	totrStageHomeTrashed    = 16
	totrStageComplete       = 17

	totrPagidaNPCID   = 7608
	totrArcheioNPCID  = 7614
	totrLizardNPCID   = 8000
	totrVoiceNPCID    = 8022 // Mysterious Voice, object narrator
	totrPhileasSpawn  = 7999
	totrRopeItemID    = 954
	totrDustyNoteID   = 25706
	totrHistoryPageID = 21766

	totrCaveMouthID    = 32502
	totrCreviceNoRope  = 31965
	totrCreviceRoped   = 31966
	totrCaveRopeID     = 31967
	totrSkeletonCellID = 31962
	totrSkeletonSrchID = 41422
	totrMagicGateID    = 32507
	totrAltarID        = 32508
	totrPrisonPortalID = 31961

	totrNoReqCondition  = "wEQnk0"
	totrHasReqCondition = "JlgSJ-"
	totrNotKilledCond   = "z8e6e8"
	totrAltarCondition  = "RnxTcK"
	totrSkeletonMsg     = "oYSkWr"
	totrAltarVoiceMsg   = "7bxu8Q"
	totrCompleteAction  = "Iz9UXn"
	totrArcheioTeleport = "CggcE8"
)

var (
	totrPhileasTile      = game.Location{X: 1542, Y: 3571, Z: 0}
	totrCreviceSurface   = game.Location{X: 1213, Y: 3560, Z: 0}
	totrCaveLanding      = game.Location{X: 1168, Y: 9972, Z: 0}
	totrGateNorthTile    = game.Location{X: 1171, Y: 9945, Z: 0}
	totrLizardTile       = game.Location{X: 1171, Y: 9950, Z: 0}
	totrPrisonLanding    = game.Location{X: 1577, Y: 10199, Z: 0}
	totrArchiveLanding   = game.Location{X: 1552, Y: 10221, Z: 0}
	totrPhileasHouseZone = k132aZone{minX: 1538, maxX: 1547, minY: 3567, maxY: 3574, levels: []int{0}}
	totrCaveZone         = k132aZone{minX: 1158, maxX: 1210, minY: 9920, maxY: 9985, levels: []int{0}}
	totrPhileasNPCIDs    = map[int]bool{7999: true, 10991: true}
	totrIstoriaNPCIDs    = map[int]bool{11112: true, 11113: true}
	totrDuffyNPCIDs      = map[int]bool{8007: true, 8163: true}
	totrGnosiNPCIDs      = map[int]bool{8006: true, 8023: true}
	totrLordShiroNPCIDs  = map[int]bool{10963: true, 10964: true, 10965: true, 11038: true}
	totrWireByStage      = map[int]int{
		totrStageSkeletonFound: 5,
		totrStagePhileasReport: 6,
		totrStagePermission:    7,
		totrStageDuffyTold:     8,
		totrStageCreviceFound:  8,
	}
)

func totrWireValue(stage int, p *game.Player) int {
	if wire, ok := totrWireByStage[stage]; ok {
		return wire
	}
	return stage
}

type taleOfTheRighteous struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	phileasSpawns       map[*game.Player]*game.NPC
	caveLizards         map[*game.Player]*game.NPC
	pendingCreviceEntry map[*game.Player]bool
}

func (t *taleOfTheRighteous) clientComplete(p *game.Player) bool {
	return k132aQuestComplete(t.rt, p, "client_of_kourend")
}

func (t *taleOfTheRighteous) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	if skills.MaxLevel(game.SkillStrength) < totrStrengthReq {
		return false
	}
	if skills.MaxLevel(game.SkillMining) < totrMiningReq {
		return false
	}
	return t.clientComplete(p)
}

func totrNormText(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---- dialogue ----

func (t *taleOfTheRighteous) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := t.quest.GetStage(ctx.Player)
	switch {
	case totrPhileasNPCIDs[ctx.NpcID]:
		switch stage {
		case 0:
			return plugins.DialogueVariant("getting-started-talking-to-phileas")
		case totrStageStarted:
			return plugins.DialogueVariant("getting-started-talking-to-phileas-talking-to-phileas-again")
		case totrStageSkeletonFound:
			return plugins.DialogueVariant("another-expedition-talking-to-phileas")
		default:
			return plugins.DialogueVariant("another-expedition-talking-to-phileas-talking-to-phileas-again")
		}
	case ctx.NpcID == totrPagidaNPCID:
		if stage >= totrStageStarted && stage < totrStageComplete {
			return plugins.DialogueVariant("perhaps-the-archives-are-incomplete-talking-to-pagida")
		}
	case totrIstoriaNPCIDs[ctx.NpcID]:
		if stage >= totrStageStarted && stage < totrStageComplete {
			return plugins.DialogueVariant("perhaps-the-archives-are-incomplete-talking-to-istoria")
		}
	case totrDuffyNPCIDs[ctx.NpcID]:
		switch {
		case stage == totrStagePermission:
			return plugins.DialogueVariant("another-expedition-talking-to-historian-duffy")
		case stage >= totrStageDuffyTold && stage <= totrStageAltarInspected:
			return plugins.DialogueVariant("another-expedition-returning-to-duffy")
		case stage >= totrStageDuffyReturned && stage < totrStageComplete:
			return plugins.DialogueVariant("another-expedition-talking-to-duffy-in-the-cave")
		case stage >= totrStageComplete:
			return plugins.DialogueVariant("after-completion-of-tale-of-the-righteous")
		}
	case totrGnosiNPCIDs[ctx.NpcID]:
		switch {
		case stage >= totrStageDuffyCave && stage < totrStageComplete:
			return plugins.DialogueVariant("another-expedition-talking-to-gnosi")
		case stage >= totrStageComplete:
			return plugins.DialogueVariant("after-completion-of-tale-of-the-righteous")
		}
	case totrLordShiroNPCIDs[ctx.NpcID]:
		switch {
		case stage <= totrStageSkeletonFound:
			return plugins.DialogueVariant("standard-dialogue-prior-to-starting-tale-of-the-righteous")
		case stage == totrStagePhileasReport:
			return plugins.DialogueVariant("another-expedition-talking-to-lord-shayzien")
		case stage <= totrStageDuffyCave:
			return plugins.DialogueVariant("another-expedition-talking-to-lord-shayzien-talking-to-lord-shayzien-again")
		case stage == totrStageGnosiTold:
			return plugins.DialogueVariant("finishing-up-reporting-to-lord-shayzien")
		case stage == totrStageLordTold:
			return plugins.DialogueVariant("finishing-up-reporting-to-lord-shayzien-talking-to-lord-shayzien-again")
		case stage == totrStageHomeTrashed:
			return plugins.DialogueVariant("finishing-up-returning-to-lord-shayzien")
		}
	}
	return nil
}

func (t *taleOfTheRighteous) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	answer := func(b bool) *bool { return &b }
	switch event.StepID {
	case totrNoReqCondition:
		return answer(!t.meetsRequirements(event.Player))
	case totrHasReqCondition:
		return answer(t.meetsRequirements(event.Player))
	case totrNotKilledCond:
		return answer(t.quest.GetStage(event.Player) < totrStageLizardKilled)
	case totrAltarCondition:
		return answer(t.quest.GetStage(event.Player) >= totrStageAltarInspected)
	}
	return nil
}

func (t *taleOfTheRighteous) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != totrStartHook || !totrPhileasNPCIDs[event.NPCID] {
		return
	}
	if t.quest.GetStage(event.Player) != 0 || !t.meetsRequirements(event.Player) {
		return
	}
	t.quest.SetStage(event.Player, totrStageStarted)
}

func (t *taleOfTheRighteous) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, text := event.Player, event.Text
	stage := t.quest.GetStage(player)
	switch {
	case totrPhileasNPCIDs[event.NPCID]:
		if stage == totrStageSkeletonFound && text == "I guess I'll be on my way then." {
			t.quest.SetStage(player, totrStagePhileasReport)
		}
	case totrLordShiroNPCIDs[event.NPCID]:
		if stage == totrStagePhileasReport && text == "Good luck citizen." {
			t.quest.SetStage(player, totrStagePermission)
		} else if stage == totrStageGnosiTold &&
			text == "Eugh, so much walking. Fine, I'll go see Phileas." {
			t.quest.SetStage(player, totrStageLordTold)
		}
	case totrDuffyNPCIDs[event.NPCID]:
		if stage == totrStagePermission && text == "Alright, I'll start there." {
			t.quest.SetStage(player, totrStageDuffyTold)
		} else if stage == totrStageAltarInspected &&
			text == "Well in that case, we'll go take a look." {
			t.quest.SetStage(player, totrStageDuffyReturned)
		} else if stage == totrStageDuffyReturned &&
			strings.Contains(text, "I'd recommend you talk to Gnosi") {
			t.quest.SetStage(player, totrStageDuffyCave)
		}
	case totrGnosiNPCIDs[event.NPCID]:
		if stage == totrStageDuffyCave && text == "Will do, see you later." {
			t.quest.SetStage(player, totrStageGnosiTold)
		}
	}
}

func (t *taleOfTheRighteous) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch event.StepID {
	case totrSkeletonMsg:
		if stage := t.quest.GetStage(player); stage >= totrStageStarted &&
			stage < totrStageSkeletonFound {
			t.quest.SetStage(player, totrStageSkeletonFound)
		}
	case totrAltarVoiceMsg:
		if stage := t.quest.GetStage(player); stage >= totrStageLizardKilled &&
			stage < totrStageAltarInspected {
			t.quest.SetStage(player, totrStageAltarInspected)
		}
	case totrCompleteAction:
		event.Handled = true
		if t.quest.GetStage(player) >= totrStageHomeTrashed && !t.quest.IsComplete(player) {
			t.quest.Complete(player, CompleteOptions{})
		}
	case totrArcheioTeleport:
		event.Handled = true
		k132aMove(player, totrArchiveLanding)
	}
}

func (t *taleOfTheRighteous) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	choice := totrNormText(event.Option)
	if event.NPCID == totrPagidaNPCID && choice == "yesplease" {
		if t.quest.GetStage(player) >= totrStageStarted && !t.quest.IsComplete(player) {
			if t.quest.GetStage(player) < totrStagePrison {
				t.quest.SetStage(player, totrStagePrison)
			}
			k132aMove(player, totrPrisonLanding)
		}
		return
	}
	if t.pendingCreviceEntry[player] {
		if event.NPCID != totrVoiceNPCID {
			return
		}
		delete(t.pendingCreviceEntry, player)
		if choice == "yes" {
			t.enterCave(player)
		}
	}
}

// ---- cave ----

func (t *taleOfTheRighteous) enterCave(p *game.Player) {
	if t.quest.GetStage(p) < totrStageRopeAttached || t.quest.IsComplete(p) {
		return
	}
	k132aMove(p, totrCaveLanding)
	t.ensureCaveNpcs(p)
}

func (t *taleOfTheRighteous) ensureCaveNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := t.quest.GetStage(p)
	if stage < totrStageRopeAttached || stage >= totrStageLizardKilled {
		t.clearCaveNpcs(p)
		return
	}
	if t.caveLizards[p] != nil {
		return
	}
	if npc := k132aSpawnOwner(t.api, totrLizardNPCID, totrLizardTile, p); npc != nil {
		t.caveLizards[p] = npc
	}
}

func (t *taleOfTheRighteous) clearCaveNpcs(p *game.Player) {
	if npc := t.caveLizards[p]; npc != nil {
		t.api.RemoveNpc(npc)
		delete(t.caveLizards, p)
	}
}

func (t *taleOfTheRighteous) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != totrLizardNPCID || event.Killer == nil {
		return
	}
	owner := event.Killer
	if t.caveLizards[owner] == nil || t.caveLizards[owner] != event.NPC {
		return
	}
	delete(t.caveLizards, owner)
	if stage := t.quest.GetStage(owner); stage >= totrStageRopeAttached &&
		stage < totrStageLizardKilled {
		t.quest.SetStage(owner, totrStageLizardKilled)
	}
}

// claimCaveRope: the generic Ladders plugin owns objects
// named "Rope"; claim the cave rope climb.
func (t *taleOfTheRighteous) claimCaveRope(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != totrCaveRopeID {
		return
	}
	request.Handled = true
	k132aMove(request.Player, totrCreviceSurface)
	t.clearCaveNpcs(request.Player)
}

// ---- Phileas ----

func (t *taleOfTheRighteous) ensurePhileas(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	if t.quest.GetStage(p) >= totrStageLordTold {
		t.removePhileas(p)
		return
	}
	if t.phileasSpawns[p] != nil {
		return
	}
	if npc := k132aSpawnOwner(t.api, totrPhileasSpawn, totrPhileasTile, p); npc != nil {
		t.phileasSpawns[p] = npc
	}
}

func (t *taleOfTheRighteous) removePhileas(p *game.Player) {
	if npc := t.phileasSpawns[p]; npc != nil {
		t.api.RemoveNpc(npc)
		delete(t.phileasSpawns, p)
	}
}

func (t *taleOfTheRighteous) handleHouseZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if t.quest.GetStage(player) != totrStageLordTold {
		return
	}
	t.removePhileas(player)
	t.quest.SetStage(player, totrStageHomeTrashed)
	t.rt.startTranscript(player, totrVoiceNPCID, totrPage,
		"finishing-up-entering-phileas-home", nil)
}

// ---- objects ----

func (t *taleOfTheRighteous) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	locID := event.ObjectID
	if event.Definition != nil {
		locID = event.Definition.ID()
	}
	switch locID {
	case totrCreviceNoRope:
		stage := t.quest.GetStage(player)
		if stage < totrStageDuffyTold || t.quest.IsComplete(player) {
			return
		}
		event.Handled = true
		if stage == totrStageDuffyTold {
			t.quest.SetStage(player, totrStageCreviceFound)
		}
		t.rt.startTranscript(player, totrVoiceNPCID, totrPage,
			"another-expedition-investigating-the-crevice", nil)
	case totrCreviceRoped:
		if t.quest.GetStage(player) < totrStageRopeAttached || t.quest.IsComplete(player) {
			return
		}
		event.Handled = true
		t.enterCave(player)
	case totrSkeletonCellID:
		if t.quest.GetStage(player) < totrStageStarted || t.quest.IsComplete(player) {
			return
		}
		event.Handled = true
		t.rt.startTranscript(player, totrVoiceNPCID, totrPage,
			"perhaps-the-archives-are-incomplete-investigating-the-skeleton", nil)
	case totrSkeletonSrchID:
		if t.quest.GetStage(player) < totrStageStarted || t.quest.IsComplete(player) {
			return
		}
		event.Handled = true
		if !k132aHeld(player, totrDustyNoteID) {
			if player.Inventory().IsFull() {
				player.SendMessage("You need more inventory space.")
			} else {
				player.Inventory().Adds(totrDustyNoteID, 1)
			}
		}
	case totrAltarID:
		if t.quest.GetStage(player) < totrStageLizardKilled || t.quest.IsComplete(player) {
			return
		}
		event.Handled = true
		t.rt.startTranscript(player, totrVoiceNPCID, totrPage,
			"another-expedition-inspecting-the-unstable-altar", nil)
	case totrMagicGateID:
		event.Handled = true
		if t.quest.GetStage(player) >= totrStageLizardKilled {
			k132aMove(player, totrGateNorthTile)
		} else {
			t.ensureCaveNpcs(player)
		}
	case totrCaveRopeID:
		event.Handled = true
		k132aMove(player, totrCreviceSurface)
		t.clearCaveNpcs(player)
	case totrPrisonPortalID:
		event.Handled = true
		k132aMove(player, totrArchiveLanding)
	}
}

// handleItemOnObject: rope onto the multi-loc cave mouth.
func (t *taleOfTheRighteous) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID != totrRopeItemID || event.ObjectID != totrCaveMouthID {
		return
	}
	event.Handled = true
	player := event.Player
	stage := t.quest.GetStage(player)
	if stage < totrStageDuffyTold || stage >= totrStageRopeAttached ||
		t.quest.IsComplete(player) {
		return
	}
	player.Inventory().DeleteNumber(totrRopeItemID, 1)
	t.quest.SetStage(player, totrStageRopeAttached)
	t.pendingCreviceEntry[player] = true
	t.rt.startTranscript(player, totrVoiceNPCID, totrPage,
		"another-expedition-using-a-rope-on-the-crevice", nil)
}

func (t *taleOfTheRighteous) handleArcheioTeleport(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	k132aMove(event.Player, totrArchiveLanding)
	return true
}

// ---- journal / reward / login ----

func (t *taleOfTheRighteous) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= totrStageComplete {
		return []string{
			"<str>Phileas Rimor asked me to find out what happened to the</str>",
			"<str>expedition his ancestor led to Mount Quidamortem.</str>",
			"<str>I retraced the expedition's route and found an ancient temple</str>",
			"<str>beneath the mountain, but Phileas has since vanished.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage < totrStageStarted {
		return []string{
			"I can start this quest by speaking to <col=800000>Phileas Rimor</col>",
			"in his house in <col=800000>Shayzien</col>.",
			"",
			"I must have completed <col=800000>Client of Kourend</col>, and have",
			"<col=800000>16 Strength</col> and <col=800000>10 Mining</col>.",
		}
	}
	lines := []string{
		"<str>Phileas Rimor asked me to find out what happened to the</str>",
		"<str>expedition his ancestor led to Mount Quidamortem.</str>",
	}
	if stage >= totrStageSkeletonFound {
		lines = append(lines,
			"<str>In the Tower of Magic prison I found writing warning of</str>",
			"<str>lizards on the mountain and not to trust the King.</str>")
	}
	if stage >= totrStagePhileasReport {
		lines = append(lines,
			"<str>Phileas sent me to get Lord Shayzien's permission to investigate.</str>")
	}
	if stage >= totrStageDuffyTold {
		lines = append(lines,
			"<str>Lord Shayzien approved my research. Historian Duffy told me</str>",
			"<str>about a crevice on the western face of the mountain.</str>")
	}
	if stage >= totrStageLizardKilled {
		lines = append(lines,
			"<str>I entered the cave and killed the corrupt lizardman guarding it.</str>")
	}
	if stage >= totrStageAltarInspected {
		lines = append(lines,
			"<str>I found an unstable altar that gives off the same power as the</str>",
			"<str>Dark Altar.</str>")
	}
	if stage >= totrStageDuffyCave {
		lines = append(lines,
			"<str>Duffy and Gnosi travelled into the cave to study the altar.</str>")
	}
	if stage >= totrStageGnosiTold {
		lines = append(lines,
			"<str>Gnosi believes the altar let Xeric live far beyond a normal life.</str>")
	}
	if stage >= totrStageLordTold {
		lines = append(lines, "", "I should search <col=800000>Phileas' house</col> for the parcel.")
	}
	if stage >= totrStageHomeTrashed {
		lines = append(lines, "",
			"Phileas is missing and his house has been trashed. I should tell <col=800000>Lord Shayzien</col>.")
	}
	return lines
}

func (t *taleOfTheRighteous) sendRewardVarbit(p *game.Player) {
	if t.quest != nil && t.quest.IsComplete(p) {
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(totrRewardVarbit, 1)
		}
	}
}

func (t *taleOfTheRighteous) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, totrCoinsReward)
	p.Skills().AddExperiences(game.SkillMining, totrMiningXP)
	t.sendRewardVarbit(p)
}

func (t *taleOfTheRighteous) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	t.ensurePhileas(player)
	if totrCaveZone.contains(player.Location()) {
		t.ensureCaveNpcs(player)
	}
	t.sendRewardVarbit(player)
	t.rt.refreshQuestList(player, false)
}

func (t *taleOfTheRighteous) bootstrapComplete(payload any) {
	if player := bootstrapPlayer(payload); player != nil {
		t.sendRewardVarbit(player)
	}
}

func (t *taleOfTheRighteous) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(t.pendingCreviceEntry, event.Player)
	t.removePhileas(event.Player)
	t.clearCaveNpcs(event.Player)
}

func registerTaleOfTheRighteous(rt *runtime, api *plugins.Api) *taleOfTheRighteous {
	t := &taleOfTheRighteous{
		rt: rt, api: api,
		phileasSpawns:       make(map[*game.Player]*game.NPC),
		caveLizards:         make(map[*game.Player]*game.NPC),
		pendingCreviceEntry: make(map[*game.Player]bool),
	}
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tale_of_the_righteous",
		Name:            totrPage,
		VarpID:          totrVarpID,
		HasVarp:         true,
		VarbitID:        totrStageVarbit,
		HasVarbit:       true,
		VarpValue:       totrWireValue,
		StartedValue:    intPtr(totrStageStarted),
		CompletionValue: intPtr(totrStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: totrMiningXP, Label: "Mining"},
		},
		RewardItemID:    intPtr(totrHistoryPageID),
		RewardItemLabel: "History and Hearsay (Kharedst's memoirs page)",
		OtherRewards: []string{
			"8,000 Coins", "Shayzien graceful outfit recolour",
			"Nightmare Zone: Corrupt Lizardman",
		},
		BuildJournal: t.journal,
		OnReward:     t.onReward,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", t.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("ladders:climb", t.claimCaveRope)
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnItemOnObject(t.handleItemOnObject, nil)
	api.OnNpcClick([]int{totrArcheioNPCID}, 3, t.handleArcheioTeleport)
	api.OnNpcDeath(t.handleNpcDeath)
	api.OnZoneEnter(totrPhileasHouseZone.pluginZone(), t.handleHouseZoneEnter)
	api.OnZoneEnter(totrCaveZone.pluginZone(), func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			t.ensureCaveNpcs(event.Player)
		}
	})
	api.OnZoneExit(totrCaveZone.pluginZone(), func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			t.clearCaveNpcs(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", t.bootstrapComplete)
	api.OnPlayerLogin(t.handleLogin)
	api.OnPlayerLogout(t.handleLogout)
	return t
}
