package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Imp Catcher (ImpCatcher.Quest.js, 251 lines). Words
// come from npc-dialogues.json; this file supplies the
// Wizard Mizgog variant selector, the bead condition
// answers, the start hook, the hand-in / spare-amulet
// dialogue actions, and the captured bead ritual: a
// QuestScenes private scene over the Wizards' Tower top
// floor with a Mizgog actor, fades, camera, the bead
// deletion + pending attribute at tick 7, the reward at
// tick 17 and completion at tick 19. A logout inside
// the ritual unlocks it; a login with the pending
// attribute set completes the quest (the beads are
// already gone).
//
// The ritual's fade and camera are hand-rolled exactly
// as upstream (not Scenes.FadeWith/Camera): the fade
// cycles differ per direction (15 out, 50 in) with no
// fade-in auto-close, and the camera sends look-at
// before move-to. The scene itself, its actor and its
// end are the batch-0 factory's.

const (
	impVarp          = 160
	impStageStarted  = 1
	impStageComplete = 2

	blackBeadItemID       = 1474
	redBeadItemID         = 1470
	whiteBeadItemID       = 1476
	yellowBeadItemID      = 1472
	amuletOfAccuracyID    = 1478
	impMagicXP            = 875
	impCompletionJingle   = 153
	impRitualJingle       = 133
	mizgogTransformedID   = 5005 // no enum member upstream either
	wizardMizgogNPCID     = 7746
	wizardMizgog2NPCID    = 7747
	wizardGrayzagNPCID    = 5006
	impRitualVarbit       = 12393
	impMinimapVarbit      = 6719
	impFadeOutCycles      = 15
	impFadeInCycles       = 50
	impPlaceAnimation     = 4285
	impPlaceSound         = 1632
	impGraphicID          = 714
	impGraphicHeight      = 100
	impGraphicSound       = 1633
	impPendingAttribute   = "imp-catcher:ritual-pending"
	impRewardedAttribute  = "imp-catcher:amulet-issued"
	impStartHook          = "quest:imp-catcher:start"
	impSpareAmuletStepID  = "jxPdQz"
	impRitualStepID       = "XpTtp9"
	impPageQuest          = "Imp Catcher"
	impPageMizgog         = "Wizard Mizgog"
	impVariantStart       = "starting-out-talking-to-wizard-mizgog"
	impVariantNoBeads     = "finding-the-beads-speaking-to-wizard-mizgog-with-no-beads"
	impVariantSomeBeads   = "finding-the-beads-speaking-to-wizard-mizgog-with-some-beads"
	impVariantHandIn      = "finishing-up-giving-the-beads-to-wizard-mizgog"
	impVariantAfter       = "after-imp-catcher"
	impVariantGrayzag     = "finding-the-beads-speaking-to-wizard-grayzag"
	impVariantQuestDone   = "finishing-up-quest-complete"
	impBeadsStatementText = "You give four coloured beads to Wizard Mizgog."
)

// Wizard Mizgog spawns as transformed NPC 5005
// (-> 7746/7747); handle all forms.
var impMizgogNPCIDs = map[int]bool{
	mizgogTransformedID: true,
	wizardMizgogNPCID:   true,
	wizardMizgog2NPCID:  true,
}

// impRequiredItems are the four beads, in journal order.
var impRequiredItems = []struct {
	itemID int
	label  string
}{
	{blackBeadItemID, "1 Black Bead."},
	{redBeadItemID, "1 Red Bead."},
	{whiteBeadItemID, "1 White Bead."},
	{yellowBeadItemID, "1 Yellow Bead."},
}

// Hand-in actions: "finishing up" and the
// start-with-all-beads branch.
var impHandInStepIDs = map[string]bool{"k5b4d5": true, "_JySdu": true}

// impSwallowedStepIDs are consumed with no effect.
var impSwallowedStepIDs = map[string]bool{"DUX9vV": true, "6fGWGv": true, "2TvFXa": true}

// impRitualBounds is the ritual scene's private box
// (the tower top floor).
var impRitualBounds = []SceneBounds{{MinX: 3096, MaxX: 3112, MinY: 3152, MaxY: 3176, Z: 2}}

// impCatcher is the Imp Catcher content state.
type impCatcher struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	scenes  *QuestScenes
	rituals map[*game.Player]*impRitual
}

// impRitual is one playing bead ritual; its identity
// keys the ritual's countdown tasks, as upstream keys
// them on the ritual object.
type impRitual struct {
	npc *game.NPC
}

// impSender is the session surface the ritual sends
// through (PacketSender).
type impSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendJingle(id, delay int)
	SendCameraReset()
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendGraphic(graphicID, height, delay, x, y, level int)
	SendInterfaceRemoval()
}

func impSenderOf(p *game.Player) impSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(impSender)
	return sender
}

func impHasAllBeads(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, requirement := range impRequiredItems {
		if inv.GetAmount(requirement.itemID) <= 0 {
			return false
		}
	}
	return true
}

func impHasAnyBead(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, requirement := range impRequiredItems {
		if inv.GetAmount(requirement.itemID) > 0 {
			return true
		}
	}
	return false
}

func impAttrSet(p *game.Player, key string) bool {
	return attrInt(p.GetAttribute(key)) != 0
}

// journal renders the journal lines by stage
// (buildJournal).
func (i *impCatcher) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= impStageComplete {
		return []string{
			"<str>I have spoken to Wizard Mizgog.</str>",
			"",
			"<str>I have collected all the beads.</str>",
			"",
			"<str>Wizard Mizgog thanked me for finding his beads and gave me an</str>",
			"<str>Amulet of Accuracy.</str>",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= impStageStarted {
		if impHasAllBeads(p) {
			return []string{
				"<str>I have spoken to Wizard Mizgog.</str>",
				"",
				"I have collected all the missing beads and need to return",
				"them to <col=800000>Wizard Mizgog</col>.",
			}
		}
		lines := []string{
			"<str>I have spoken to Wizard Mizgog.</str>",
			"",
			"I need to collect some items by killing <col=800000>Imps</col>, I can",
			"find Imps all over the kingdom.",
			"",
		}
		for _, requirement := range impRequiredItems {
			if p.Inventory() != nil && p.Inventory().GetAmount(requirement.itemID) > 0 {
				lines = append(lines, "<str>"+requirement.label+"</str>")
			} else {
				lines = append(lines, "<col=800000>"+requirement.label+"</col>")
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by talking to",
		"<col=800000>Wizard Mizgog</col> in the",
		"<col=800000>Wizards' Tower</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// reward grants the amulet, its line and the Magic XP,
// once (reward; the rewarded attribute guards the
// ritual's tick-17 grant against complete()'s OnReward
// re-entry).
func (i *impCatcher) reward(p *game.Player) {
	if impAttrSet(p, impRewardedAttribute) {
		return
	}
	p.SetAttribute(impRewardedAttribute, 1)
	giveReward(p, amuletOfAccuracyID, 1)
	p.SendMessage("The wizard hands you an amulet.")
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMagic, impMagicXP)
	}
}

func (i *impCatcher) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	i.reward(p)
}

// selectVariant picks Mizgog's (or Grayzag's)
// conversation by stage and carried beads
// (selectVariant).
func (i *impCatcher) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	if ctx.NpcID == wizardGrayzagNPCID && i.quest.GetStage(player) == impStageStarted {
		return plugins.DialogueVariantOnPage(impPageQuest, impVariantGrayzag)
	}
	if !impMizgogNPCIDs[ctx.NpcID] {
		return nil
	}
	stage := i.quest.GetStage(player)
	if stage >= impStageComplete {
		return plugins.DialogueVariantOnPage(impPageMizgog, impVariantAfter)
	}
	if stage >= impStageStarted {
		if impHasAllBeads(player) {
			return plugins.DialogueVariantOnPage(impPageQuest, impVariantHandIn)
		}
		if impHasAnyBead(player) {
			return plugins.DialogueVariantOnPage(impPageQuest, impVariantSomeBeads)
		}
		return plugins.DialogueVariantOnPage(impPageQuest, impVariantNoBeads)
	}
	return plugins.DialogueVariantOnPage(impPageQuest, impVariantStart)
}

// answerCondition answers the transcript's prose
// conditions (answerCondition; negative checks first:
// the "does not have all four beads" prose contains
// "has all four beads").
func (i *impCatcher) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !impMizgogNPCIDs[event.NpcID] {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "does not have all four beads"):
		return answer(!impHasAllBeads(event.Player))
	case strings.Contains(value, "already has all four beads"):
		return answer(impHasAllBeads(event.Player))
	case strings.Contains(value, "without all four beads"):
		return answer(!impHasAllBeads(event.Player))
	case strings.Contains(value, "has all four beads"):
		return answer(impHasAllBeads(event.Player))
	}
	return nil
}

// handleStartHook starts the quest on the accepted
// start hook.
func (i *impCatcher) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !impMizgogNPCIDs[event.NPCID] || event.Hook != impStartHook {
		return
	}
	if i.quest.GetStage(event.Player) >= impStageStarted {
		return
	}
	i.quest.SetStage(event.Player, impStageStarted)
}

// handleAction runs the hand-in, ritual and
// spare-amulet dialogue actions (handleDialogueAction).
func (i *impCatcher) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !impMizgogNPCIDs[event.NPCID] {
		return
	}
	player := event.Player
	if impHandInStepIDs[event.StepID] {
		if !impHasAllBeads(player) || i.quest.GetStage(player) != impStageStarted {
			return
		}
		i.rt.startTranscript(player, event.NPCID, impPageQuest, impVariantQuestDone, event.NPC)
		event.Handled = true
		return
	}
	if event.StepID == impRitualStepID {
		event.Handled = true
		i.beginRitual(player)
		return
	}
	if impSwallowedStepIDs[event.StepID] {
		event.Handled = true
		return
	}
	// Post-quest: swap a spare set of beads for another
	// amulet. Do not consume the step so the transcript's
	// own "Mizgog removes the beads..." line plays.
	if event.StepID == impSpareAmuletStepID && i.quest.IsComplete(player) && impHasAllBeads(player) {
		inv := player.Inventory()
		for _, requirement := range impRequiredItems {
			inv.DeleteNumber(requirement.itemID, 1)
		}
		inv.Adds(amuletOfAccuracyID, 1)
	}
}

// later schedules fn after ticks keyed on the ritual
// (later: CountdownTask(ritual, ...)); releasing the
// ritual cancels what is left of it.
func (i *impCatcher) later(ritual *impRitual, ticks int, fn func()) {
	tasks := i.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = ritual
	tasks.Schedule(task)
}

// fade fades the screen out (15 cycles) or in (50),
// upstream's hand-rolled form (fade): the overlay 174
// mount with script 948, no fade-in auto-close.
func (i *impCatcher) fade(player *game.Player, out bool) {
	sender := impSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(impFadeInCycles),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
		args[4] = protocol.ScriptArgInt(impFadeOutCycles)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: sceneFadeScript, Args: args}},
	})
}

// releaseRitual drops a ritual's tasks and restores
// movement, targetability, varbits, camera and the fade
// overlay (releaseRitual; also the scene factory's
// OnEnd).
func (i *impCatcher) releaseRitual(player *game.Player) {
	if ritual := i.rituals[player]; ritual != nil {
		if tasks := i.rt.taskManager(); tasks != nil {
			tasks.CancelTasks(ritual)
		}
	}
	delete(i.rituals, player)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if sender := impSenderOf(player); sender != nil {
		sender.SendVarbit(impRitualVarbit, 0)
		sender.SendVarbit(impMinimapVarbit, 0)
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
}

func (i *impCatcher) sceneEnded(player *game.Player, scene *Scene, logout bool) {
	i.releaseRitual(player)
}

// unlock ends the ritual scene (or releases a ritual
// that never opened one) (unlock).
func (i *impCatcher) unlock(player *game.Player, logout bool) {
	if i.scenes.Get(player) != nil {
		i.scenes.End(player, logout)
	} else {
		i.releaseRitual(player)
	}
}

// beginRitual plays the bead ritual (beginRitual): the
// statement, the scene + Mizgog actor at tick 1, the
// placing animation, the bead deletion + pending flag
// at tick 7, the graphic, the reward at tick 17 and
// completion + unlock at tick 19.
func (i *impCatcher) beginRitual(player *game.Player) {
	if i.rituals[player] != nil || i.quest.IsComplete(player) || !impHasAllBeads(player) {
		return
	}
	ritual := &impRitual{}
	i.rituals[player] = ritual
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if sender := impSenderOf(player); sender != nil {
		sender.SendVarbit(impRitualVarbit, 1)
	}
	i.fade(player, true)
	if manager := player.GetDialogueManager(); manager != nil {
		chain := game.NewDialogueChainBuilder().Add(game.NewActionDialogue(0,
			game.DialogueActionFunc(func() {
				game.SendStatementDialogue(player, impBeadsStatementText, false)
			})))
		manager.StartDialogues(chain)
	}
	i.later(ritual, 1, func() {
		scene := i.scenes.Open(player, "bead-ritual", impRitualBounds, SceneRules{}, OpenOptions{})
		ritual.npc = i.scenes.Actor(scene, mizgogTransformedID, SourceTile{X: 3103, Y: 3163, Z: 2}, nil)
		if ritual.npc != nil && ritual.npc.MovementQueue() != nil {
			ritual.npc.MovementQueue().Reset(true)
			ritual.npc.MovementQueue().SetBlockMovement(true)
		}
		if sender := impSenderOf(player); sender != nil {
			sender.SendJingle(impRitualJingle, 0)
			motion := protocol.CameraMotionRates(232, 100, false)
			sender.SendCameraLookAt(3103, 3162, 350, motion)
			sender.SendCameraMoveTo(3103, 3161, 775, motion)
		}
	})
	i.later(ritual, 2, func() { i.fade(player, false) })
	// Capture t3827 faces the table; the placing
	// sequence follows at t3828.
	i.later(ritual, 4, func() {
		if ritual.npc != nil {
			ritual.npc.SetMobileInteraction(nil)
			target := game.Location{X: 3102, Y: 3163, Z: 2}
			ritual.npc.SetPositionToFace(&target)
		}
	})
	i.later(ritual, 5, func() {
		if ritual.npc != nil {
			ritual.npc.PerformAnimation(impPlaceAnimation, 0)
		}
		game.SendSoundEffect(player, impPlaceSound, 1, 0, 1)
	})
	i.later(ritual, 7, func() {
		if !impHasAllBeads(player) {
			i.unlock(player, false)
			return
		}
		inv := player.Inventory()
		for _, requirement := range impRequiredItems {
			inv.DeleteNumber(requirement.itemID, 1)
		}
		player.SetAttribute(impPendingAttribute, 1)
		if sender := impSenderOf(player); sender != nil {
			sender.SendVarp(impVarp, impStageComplete)
		}
	})
	i.later(ritual, 8, func() {
		if sender := impSenderOf(player); sender != nil {
			sender.SendGraphic(impGraphicID, impGraphicHeight, 0, 3102, 3163, 2)
		}
		game.SendSoundEffect(player, impGraphicSound, 1, 0, 1)
	})
	i.later(ritual, 16, func() { i.fade(player, true) })
	i.later(ritual, 17, func() {
		if !impAttrSet(player, impPendingAttribute) {
			return
		}
		i.reward(player)
		if sender := impSenderOf(player); sender != nil {
			sender.SendCameraReset()
		}
		i.fade(player, false)
	})
	i.later(ritual, 19, func() {
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := impSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if impAttrSet(player, impPendingAttribute) {
			player.SetAttribute(impPendingAttribute, 0)
			i.quest.Complete(player, CompleteOptions{})
		}
		i.unlock(player, false)
	})
}

// restoreRitual completes a ritual left pending by a
// logout or stop after the beads went (restoreRitual).
func (i *impCatcher) restoreRitual(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if impAttrSet(player, impPendingAttribute) {
		player.SetAttribute(impPendingAttribute, 0)
		i.quest.Complete(player, CompleteOptions{})
	}
}

func (i *impCatcher) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	i.unlock(event.Player, true)
}

// registerImpCatcher registers Imp Catcher and its
// hooks (registerImpCatcherQuest).
func registerImpCatcher(rt *runtime, api *plugins.Api) *impCatcher {
	jingle := impCompletionJingle
	scrollItem := amuletOfAccuracyID
	i := &impCatcher{rt: rt, api: api, rituals: make(map[*game.Player]*impRitual)}
	rt.imp = i
	i.scenes = NewQuestScenes(api, SceneOptions{OnEnd: i.sceneEnded})
	i.quest = rt.registerQuest(api, QuestDef{
		Key:                "imp_catcher",
		Name:               "Imp Catcher",
		VarpID:             impVarp,
		HasVarp:            true,
		StartedValue:       intPtr(impStageStarted),
		CompletionValue:    intPtr(impStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		VarpValue: func(stage int, p *game.Player) int {
			if p != nil && impAttrSet(p, impPendingAttribute) {
				return impStageComplete
			}
			return stage
		},
		XPRewards:       []XPReward{{SkillID: game.SkillMagic, Amount: impMagicXP, Label: "Magic"}},
		ScrollItemID:    &scrollItem,
		RewardItemLabel: "An Amulet of Accuracy",
		BuildJournal:    i.journal,
		OnReward:        i.onReward,
	})
	api.PersistAttribute(impPendingAttribute, 0)
	api.PersistAttribute(impRewardedAttribute, 0)
	api.OnPlayerLogin(i.restoreRitual)
	api.OnPlayerLogout(i.handleLogout)
	api.OnNpcDialogueVariant(i.selectVariant)
	api.OnNpcDialogueCondition(i.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", i.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", i.handleAction)
	return i
}
