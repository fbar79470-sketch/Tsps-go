package quests

import (
	"strings"

	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Black Knights' Fortress (BlackKnightsFortress.Quest.js,
// 776 lines). Words come from npc-dialogues.json; this
// file supplies the Sir Amik Varze / fortress guard
// variant selectors and condition answers, the 12-QP
// start gate and the shared-Amik post-quest greeting,
// the dossier hand-out/read/explosion, the disguise
// checks (guard and black-knight), the fortress passages
// (sturdy/banquet/guarded doors and the secret wall
// crossed for two ticks, the main doors that never open,
// the listening grill), the banquet-door warning and
// knight alert, the cabbage-on-hole variants, and the
// hand-rolled sabotage scene (4x4-chunk templated
// instance, cat/witch/captain actors on their captured
// step table, camera, fades, sounds, transcript pauses
// and resumes, recovery attribute). Completion pays
// 2,500 coins and two antique lamps through
// quest-lamps:give.
//
// Named gap: ObstacleRunner has no exported Go surface,
// so a passage crossing walks one queued step
// (AddSteps) instead of a runner run; the busy check
// reads the runner's "agility.obstacle" attribute.

const (
	blackKnightsVarp             = 130
	blackKnightsStageInvestigate = 1
	blackKnightsStageSabotage    = 2
	blackKnightsStageReturn      = 3
	blackKnightsStageComplete    = 4

	sirAmikVarzeNPCID       = 4771
	fortressGuard2NPCID     = 4773
	sturdyDoorGuardNPCID    = 4774 // Fortress Guard
	banquetDoorGuardNPCID   = 4775 // Fortress Guard
	fortressGuard5NPCID     = 4776
	blackKnightCaptainNPCID = 4777
	fortressWitchNPCID      = 4778
	blackCatNPCID           = 4780

	dossierItemID           = 9589
	bronzeMedHelmItemID     = 1139
	ironChainbodyItemID     = 1101
	blackFullHelmItemID     = 1165
	blackPlatebodyItemID    = 1125
	blackPlatelegsItemID    = 1077
	blackPlateskirtItemID   = 1089
	cabbageItemID           = 1965
	draynorCabbageItemID    = 1967
	brokenCauldronItemID    = 9591
	blackKnightsRewardCoins = 2500

	fortressEntranceDoorID = 2337 // Sturdy door
	banquetHallDoorID      = 2338 // Door
	guardedSturdyDoorID    = 2339 // Sturdy door
	secretWallID           = 2341 // Wall
	listeningGrillID       = 2342 // Grill
	largeDoor3ID           = 73   // Large door
	largeDoor4ID           = 74   // Large door
	cabbageHoleID          = 2336 // Hole

	blackKnightsMainDoorX    = 3007
	blackKnightsMainDoorYMin = 3515
	blackKnightsMainDoorYMax = 3516

	openPassageID      = 38848
	openDoorLeafID     = 2340
	openWallLeafID     = 17142
	passageShutTicks   = 2
	passageDoorSound   = 46
	passageWallSound   = 2410
	wallShape          = 0
	banquetKnightName  = "Black Knight"
	banquetKnightRange = 8

	listenAnimation         = 4195
	listeningAnimation      = 4552
	stopListeningAnimation  = 4197
	blackKnightsThrowSound  = 1420
	blackKnightsNoiseSound  = 1414
	blackKnightsSplashSound = 1416
	catMeowSound            = 333
	catMeowRange            = 5
	noiseSoundDelay         = 3
	sceneBusyDelay          = 1
	meowFadeOutTicks        = 3
	meowReturnTicks         = 5
	meowDoneTicks           = 8
	dossierExplosionSound   = 1418
	dossierExplosionDelay   = 22

	blackKnightsPage       = "Black Knights' Fortress"
	blackKnightsStartHook  = "quest:black-knights-fortress:start"
	blackKnightsSceneAttr  = "black-knights-fortress:cutscene"
	blackKnightsJingle     = 152
	blackKnightsRequiredQP = 12
	questCompleteStepID    = "uMmzNj"
	banquetGoingInLine     = "I don't care. I'm going in anyway."
	obstacleBusyAttribute  = "agility.obstacle"

	bkfVariantStart          = "starting-out-starting-the-quest"
	bkfVariantAmikAgain      = "starting-out-speaking-to-sir-amik-varze-again"
	bkfVariantReport         = "reporting-back-to-sir-amik-varze"
	bkfVariantReturn         = "returning-to-sir-amik-varze"
	bkfVariantGuardDisguised = "infiltrating-the-fortress-talking-to-the-guards-while-wearing-a-disguise"
	bkfVariantGuardPlain     = "infiltrating-the-fortress-talking-to-the-guards-while-not-wearing-a-disguise"
	bkfVariantGuardKnight    = "infiltrating-the-fortress-talking-to-the-guards-while-disguised-as-a-black-knight"
	bkfVariantDoorMain       = "infiltrating-the-fortress-trying-to-open-the-sturdy-door-while-not-wearing-a-disguise"
	bkfVariantDoorMeeting    = "sabotaging-the-potion-interrupting-the-black-knights-meeting"
	bkfVariantGrill          = "listen-at-grill"
	bkfVariantGrillRuined    = "sabotaging-the-potion-listen-at-grill-after-ruining-the-potion"
	bkfVariantCabbageBefore  = "sabotaging-the-potion-using-any-item-on-the-hole-or-a-cabbage-before-overhearing-the-witch"
	bkfVariantCabbageNormal  = "sabotaging-the-potion-using-a-normal-cabbage-on-the-hole"
	bkfVariantCabbageDraynor = "sabotaging-the-potion-using-a-draynor-cabbage-on-the-hole"
)

var fortressGuardNPCIDs = map[int]bool{
	fortressGuard2NPCID: true, sturdyDoorGuardNPCID: true,
	banquetDoorGuardNPCID: true, fortressGuard5NPCID: true,
}

var blackLegItemIDs = map[int]bool{
	blackPlatelegsItemID: true, blackPlateskirtItemID: true,
}

var passageObjectIDs = map[int]bool{
	fortressEntranceDoorID: true, banquetHallDoorID: true,
	guardedSturdyDoorID: true, secretWallID: true,
}

var dossierActionStepIDs = map[string]bool{"RQQGDa": true, "kI0dT0": true}

// sharedAmikActiveQuests are the other quests whose Sir
// Amik conversations win over the post-quest greeting.
var sharedAmikActiveQuests = []string{"dragon_slayer_ii", "recipe_for_disaster"}

// passageAcross maps a passage rotation to the tile
// across its edge from its own tile.
var passageAcross = [4][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

var cabbageHoleTile = game.Location{X: 3031, Y: 3507, Z: 1}

// blackKnights is the quest content state; the maps are
// the TS WeakMap/WeakSet.
type blackKnights struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	pendingCross map[*game.Player]plugins.GameObject
	reading      map[*game.Player]bool
	scenes       map[*game.Player]*sabotageScene
}

// bkfSender is the session surface the quest sends
// through.
type bkfSender interface {
	SendVarbit(id, value int)
	SendJingle(id, delay int)
	SendInterfaceRemoval()
	SendGraphic(id, height, delay, x, y, level int)
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraUnlock(unlock bool)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func bkfSenderOf(p *game.Player) bkfSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(bkfSender)
	return sender
}

func bkfHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func bkfWorn(p *game.Player, slot int) int {
	if p.Equipment() == nil {
		return -1
	}
	return p.Equipment().Get(slot).ID()
}

func bkfGuardDisguised(p *game.Player) bool {
	return bkfWorn(p, game.HeadSlot) == bronzeMedHelmItemID &&
		bkfWorn(p, game.BodySlot) == ironChainbodyItemID
}

// bkfBlackKnightDisguised is the alternative disguise:
// black full helm, platebody and platelegs or plateskirt.
func bkfBlackKnightDisguised(p *game.Player) bool {
	return bkfWorn(p, game.HeadSlot) == blackFullHelmItemID &&
		bkfWorn(p, game.BodySlot) == blackPlatebodyItemID &&
		blackLegItemIDs[bkfWorn(p, game.LegSlot)]
}

func bkfDisguised(p *game.Player) bool {
	return bkfGuardDisguised(p) || bkfBlackKnightDisguised(p)
}

func bkfGuardVariant(p *game.Player) string {
	if bkfBlackKnightDisguised(p) {
		return bkfVariantGuardKnight
	}
	if bkfGuardDisguised(p) {
		return bkfVariantGuardDisguised
	}
	return bkfVariantGuardPlain
}

func bkfVariant(variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(blackKnightsPage, variant)
}

func (b *blackKnights) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= blackKnightsStageComplete:
		// Verbatim, including the stray strike tags.
		return []string{
			"<str>Sir Amik Varze asked me to investigate the Black Knights'",
			"<str><str>Fortress. I sneaked inside disguised as a Guard.",
			"<str>I eavesdropped on a Witch and the Black Knight Captain and",
			"<str>discovered that their <str>invincibility potion could be destroyed",
			"<str>with a normal cabbage.",
			"<str>I found a cabbage, and used it to destroy the potion, <str>then",
			"<str>claimed my reward for a job well done.",
			"",
			"<col=ff0000>QUEST COMPLETE!",
			"<col=800000>Reward:",
			"3 Quest Points",
			"2500gp",
		}
	case stage >= blackKnightsStageReturn:
		return []string{
			"<str>Sir Amik Varze asked me to investigate the Black Knights'",
			"<str>Fortress. I sneaked inside disguised as a Guard.",
			"<str>I eavesdropped on a Witch and the Black Knight Captain and",
			"<str>discovered that their invincibility potion could be destroyed",
			"<str>with a normal cabbage.",
			"Now that I have sabotaged the witch's potion, I can claim my",
			"<col=800000>reward</col> from <col=800000>Sir Amik Varze</col> in <col=800000>Falador Castle</col>.",
		}
	case stage >= blackKnightsStageSabotage:
		return []string{
			"<str>Sir Amik Varze asked me to investigate the Black Knights'",
			"<str>Fortress. I sneaked inside disguised as a Guard.",
			"I eavesdropped on a Witch and the Black Knight Captain and",
			"discovered that their <col=800000>invincibility potion</col> can be destroyed",
			"with a normal <col=800000>cabbage</col>.",
		}
	case stage >= blackKnightsStageInvestigate:
		return []string{
			"Sir Amik asked me to infiltrate the <col=800000>Black Knights' Fortress</col>",
			"near Ice Mountain and sabotage their secret weapon.",
			"",
			"An <col=800000>iron chainbody</col> and <col=800000>bronze med helm</col>",
			"will let me pass as a fortress guard.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Sir Amik Varze</col>",
		"in the <col=800000>White Knights' Castle</col>.",
		"",
		"I need at least <col=800000>12 Quest Points</col>.",
	}
}

// questStarted/questComplete ask the runtime through
// the quest:is-started / quest:is-complete answerers;
// unregistered quests answer false, as upstream.
func (b *blackKnights) questStarted(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	b.api.EmitCustomEvent("quest:is-started", request)
	return request.Started
}

func (b *blackKnights) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	b.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

// sharedAmikQuestActive: Recruitment Drive always claims
// Sir Amik until complete; the members quests claim him
// when active.
func (b *blackKnights) sharedAmikQuestActive(p *game.Player) bool {
	if !b.rt.membersWorld {
		return false
	}
	if !b.questComplete(p, "recruitment_drive") {
		return true
	}
	for _, key := range sharedAmikActiveQuests {
		if b.questStarted(p, key) && !b.questComplete(p, key) {
			return true
		}
	}
	return false
}

func (b *blackKnights) later(key any, ticks int, fn func()) {
	tasks := b.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// ---- variant selectors / conditions ----

func (b *blackKnights) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if ctx.NpcID == sirAmikVarzeNPCID {
		stage := b.quest.GetStage(ctx.Player)
		switch {
		case stage >= blackKnightsStageComplete:
			return nil
		case stage >= blackKnightsStageReturn:
			return bkfVariant(bkfVariantReturn)
		case stage >= blackKnightsStageSabotage:
			return bkfVariant(bkfVariantReport)
		case stage >= blackKnightsStageInvestigate:
			return bkfVariant(bkfVariantAmikAgain)
		}
		return bkfVariant(bkfVariantStart)
	}
	if fortressGuardNPCIDs[ctx.NpcID] {
		return bkfVariant(bkfGuardVariant(ctx.Player))
	}
	return nil
}

func (b *blackKnights) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != sirAmikVarzeNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "lost their dossier"):
		return answer(!bkfHeld(event.Player, dossierItemID))
	case strings.Contains(value, "no inventory space"):
		return answer(event.Player.Inventory().IsFull())
	}
	return nil
}

// handleGuardInteraction intercepts the guards' Talk-to
// (4774-4776 have no index entry, so the dynamic hook
// never runs for them) and picks the disguise variant.
func (b *blackKnights) handleGuardInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !fortressGuardNPCIDs[event.NpcID] {
		return false
	}
	if !strings.EqualFold(event.Action, "talk-to") {
		return false
	}
	return b.rt.startTranscript(event.Player, event.NpcID, blackKnightsPage,
		bkfGuardVariant(event.Player), event.NPC)
}

// handleAmik is Sir Amik's Talk-to: the 12-QP gate, then
// the post-quest greeting once no shared quest claims
// him. Returning false lets the transcript variant play.
func (b *blackKnights) handleAmik(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if b.quest.GetStage(player) == 0 &&
		attrInt(player.GetAttribute(questPointsAttribute)) < blackKnightsRequiredQP {
		game.SendStatementDialogue(player,
			"You need at least 12 Quest Points to start Black Knights' Fortress.", true)
		return true
	}
	if !b.quest.IsComplete(player) {
		return false
	}
	if b.questStarted(player, "wanted") {
		return false
	}
	if b.sharedAmikQuestActive(player) {
		return false
	}
	b.rt.startTranscriptSelect(player, sirAmikVarzeNPCID, blackKnightsPage,
		bkfVariantStart, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return []definition.DialogueStep{
				{PlayerText: "Hello Sir Amik.", HasPlayer: true},
				{Type: "line", Speaker: "Sir Amik Varze", HasSpeaker: true,
					Text: "Hello, friend!", HasText: true},
				{PlayerText: "Do you have any other quests for me to do?", HasPlayer: true},
				{Type: "line", Speaker: "Sir Amik Varze", HasSpeaker: true,
					Text: "Nothing I can think of at the moment...", HasText: true},
			}
		})
	return true
}

func (b *blackKnights) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != sirAmikVarzeNPCID || event.Hook != blackKnightsStartHook {
		return
	}
	// The state changes with Sir Amik's dossier line,
	// after the player's acceptance (handleDialogueLine).
}

func (b *blackKnights) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == sirAmikVarzeNPCID &&
		strings.Contains(event.Prompt, "Start the Black Knights' Fortress") &&
		event.Player.Skills().CombatLevel() < 15 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 15."
	}
}

// ---- dialogue actions / lines ----

func (b *blackKnights) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, stepID := event.Player, event.StepID
	if stepID == "lUsX9u" && event.NPCID == fortressWitchNPCID {
		b.startSabotage(event)
		return
	}
	if stepID == "Ug7RZ1" && event.NPCID == fortressWitchNPCID {
		state := b.scenes[player]
		if state == nil {
			event.End = true
			event.Handled = true
			return
		}
		b.sceneLater(player, state, 2, func() {
			from := state.sourceTile(3032, 3507)
			to := state.sourceTile(3031, 3507)
			if sender := bkfSenderOf(player); sender != nil {
				sender.SendProjectile(from, to, 0, 100, 772, 500, 50, -1, 0, 192, 128, -1)
				sender.SendGraphic(773, 0, 100, to.X, to.Y, to.Z)
			}
			game.SendSoundEffect(player, blackKnightsSplashSound, 1, 0, 1)
		})
		b.sceneLater(player, state, 7, func() {
			if sender := bkfSenderOf(player); sender != nil {
				sender.SendVarbit(2494, 1)
			}
		})
		b.pauseSabotage(player, state, 7, stepID)
		event.Handled = true
		return
	}
	if stepID == "OIbGVl" {
		event.Box = statementBox()
	}
	if event.NPCID != sirAmikVarzeNPCID {
		return
	}
	if dossierActionStepIDs[stepID] {
		event.Handled = true
		if b.quest.GetStage(player) < blackKnightsStageInvestigate ||
			b.quest.IsComplete(player) {
			return
		}
		if !bkfHeld(player, dossierItemID) && !player.Inventory().IsFull() {
			player.Inventory().Adds(dossierItemID, 1)
		}
		return
	}
	if stepID == questCompleteStepID {
		if !b.quest.IsComplete(player) &&
			b.quest.GetStage(player) >= blackKnightsStageReturn {
			b.quest.Complete(player, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	}
}

func (b *blackKnights) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, text := event.Player, event.NPCID, event.Text
	if event.Step.PlayerText == banquetGoingInLine && b.pendingCross[player] != nil {
		event.After = func() { b.crossBanquetDoor(player) }
	}
	if npcID == sirAmikVarzeNPCID &&
		strings.HasPrefix(text, "Good luck! Let me know how you get on.") {
		event.Before = func() {
			if b.quest.GetStage(player) == 0 &&
				attrInt(player.GetAttribute(questPointsAttribute)) >= blackKnightsRequiredQP {
				b.quest.SetStage(player, blackKnightsStageInvestigate)
				player.SendMessage("You've started a new quest: <col=081190>Black Knights' Fortress</col>")
			}
			if b.quest.GetStage(player) == blackKnightsStageInvestigate &&
				!bkfHeld(player, dossierItemID) && !player.Inventory().IsFull() {
				player.Inventory().Adds(dossierItemID, 1)
			}
		}
	}
	if npcID != fortressWitchNPCID {
		return
	}
	if text == "Yeth, Mithtreth." {
		event.After = func() {
			if b.quest.GetStage(player) == blackKnightsStageInvestigate {
				b.quest.SetStage(player, blackKnightsStageSabotage)
			}
			player.PerformAnimation(stopListeningAnimation, 0)
		}
	}
	if text == "Purrr...." {
		event.After = func() { player.PerformAnimation(stopListeningAnimation, 0) }
	}
	state := b.scenes[player]
	if state == nil {
		return
	}
	switch text {
	case "My potion!":
		event.After = func() {
			if state.witch != nil {
				state.witch.PerformAnimation(860, 0)
			}
		}
	case "Oh boy, this doesn't look good!":
		event.After = func() {
			if state.captain != nil {
				state.captain.PerformAnimation(2105, 0)
			}
		}
	case "Where has Greldo got to with that magic cabbage!":
		event.After = func() {
			b.sceneLater(player, state, noiseSoundDelay, func() {
				game.SendSoundEffect(player, blackKnightsNoiseSound, 1, 0, 1)
			})
			b.pauseSabotage(player, state, 6, text)
		}
	case "Meow!":
		speaker := blackCatNPCID
		event.SpeakerID = &speaker
		event.After = func() {
			cat := state.sourceTile(3027, 3507)
			if sender := bkfSenderOf(player); sender != nil {
				sender.SendAreaSound(catMeowSound, cat.X, cat.Y, 0, 1, 0, catMeowRange, 0)
			}
			if manager := player.GetDialogueManager(); manager != nil {
				manager.Reset()
			}
			game.SendStatementDialogue(player, "", false)
			b.sceneLater(player, state, meowFadeOutTicks, func() { b.fade(player, true) })
			// The minimap comes back with the return, not
			// with the rest of the controls.
			b.sceneLater(player, state, meowReturnTicks, func() {
				b.returnFromScene(player, state)
				b.fade(player, false)
				if sender := bkfSenderOf(player); sender != nil {
					sender.SendVarbit(6719, 0)
				}
			})
			b.sceneLater(player, state, meowDoneTicks, func() {
				b.quest.SetStage(player, blackKnightsStageReturn)
				delete(b.scenes, player)
				player.SetAttribute(blackKnightsSceneAttr, 0)
				b.controls(player, false)
				if sender := bkfSenderOf(player); sender != nil {
					sender.SendCameraUnlock(false)
					sender.SendCameraReset()
				}
				b.resumeSabotage(player, "Meow!")
			})
		}
	}
}

// handleBanquetChoice: backing out of the guard's
// warning forgets the door.
func (b *blackKnights) handleBanquetChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "going in anyway") {
		delete(b.pendingCross, event.Player)
	}
}

// ---- passages ----

// passageTiles returns a passage's own tile and the one
// across its edge.
func passageTiles(object plugins.GameObject) (own, across game.Location) {
	own = object.Location()
	delta := passageAcross[object.Face()&3]
	across = game.Location{X: own.X + delta[0], Y: own.Y + delta[1], Z: own.Z}
	return own, across
}

func (b *blackKnights) placePassageLoc(id int, at game.Location, face int) plugins.GameObject {
	loc := game.NewGameObject(id, at, wallShape, face, nil)
	if manager := b.api.GetObjectManager(); manager != nil {
		manager.Register(loc, true)
	}
	return loc
}

// crossDoor opens the passage for two ticks and walks
// the player one tile through it.
func (b *blackKnights) crossDoor(player *game.Player, object plugins.GameObject) {
	if attrInt(player.GetAttribute(obstacleBusyAttribute)) != 0 {
		return
	}
	own, across := passageTiles(object)
	pos := player.Location()
	onAcross := pos.X == across.X && pos.Y == across.Y
	id, face := object.ID(), object.Face()
	isWall := id == secretWallID
	b.placePassageLoc(openPassageID, own, face)
	leafID := openDoorLeafID
	if isWall {
		leafID = openWallLeafID
	}
	leaf := b.placePassageLoc(leafID, across, (face+1)&3)
	sound := passageDoorSound
	if isWall {
		sound = passageWallSound
	}
	game.SendSoundEffect(player, sound, 1, 0, 1)
	b.later(leaf, passageShutTicks, func() {
		if manager := b.api.GetObjectManager(); manager != nil {
			manager.Deregister(leaf, true)
		}
		b.placePassageLoc(id, own, face)
	})
	dest := across
	if onAcross {
		dest = own
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.AddSteps(dest)
	}
}

// routeFortressPassage routes to whichever of the
// passage's two tiles is on the player's side; the
// grill listener stands on the grill's own tile.
func (b *blackKnights) routeFortressPassage(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Object == nil {
		return
	}
	if event.ObjectID == listeningGrillID {
		tile := event.Object.Location()
		event.Destination = &tile
		return
	}
	if !passageObjectIDs[event.ObjectID] {
		return
	}
	own, across := passageTiles(event.Object)
	from := event.SourceLocation
	side := 0
	if across.X != own.X {
		side = sign(from.X-own.X) * (across.X - own.X)
	} else {
		side = sign(from.Y-own.Y) * (across.Y - own.Y)
	}
	if side == 0 {
		return
	}
	dest := own
	if side > 0 {
		dest = across
	}
	event.Destination = &dest
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// alertBanquetKnight: walking in on the meeting, the
// nearest knight in the room shouts and attacks.
func (b *blackKnights) alertBanquetKnight(player *game.Player, door plugins.GameObject) {
	if b.rt.npcsFunc == nil {
		return
	}
	doorTile := door.Location()
	var nearest *game.NPC
	nearestDistance := banquetKnightRange + 1
	for _, npc := range b.rt.npcsFunc() {
		if npc == nil || b.rt.npcDefinitionName(npc.ID, player) != banquetKnightName {
			continue
		}
		at := npc.Location()
		if at.Z != doorTile.Z || at.X < doorTile.X {
			continue
		}
		distance := max(abs(at.X-doorTile.X), abs(at.Y-doorTile.Y))
		if distance < nearestDistance {
			nearest, nearestDistance = npc, distance
		}
	}
	if nearest == nil {
		return
	}
	nearest.ForceChat("Die, intruder!")
	if combat := nearest.GetCombat(); combat != nil {
		combat.Attack(&player.Mobile)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// crossBanquetDoor walks through the banquet door once
// the going-in line is continued past.
func (b *blackKnights) crossBanquetDoor(player *game.Player) {
	door := b.pendingCross[player]
	delete(b.pendingCross, player)
	if door == nil || !player.Location().IsWithinDistance(door.Location(), 2) {
		return
	}
	b.crossDoor(player, door)
	b.alertBanquetKnight(player, door)
}

func (b *blackKnights) handleFortressObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	player, objectID := event.Player, event.ObjectID
	action := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			action = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	if action == "" {
		action = strings.ToLower(event.Option)
	}
	pos, loc := player.Location(), event.Location

	switch objectID {
	case fortressEntranceDoorID:
		if !strings.Contains(action, "open") {
			return
		}
		if pos.Y > loc.Y || bkfDisguised(player) {
			b.crossDoor(player, event.Object)
		} else {
			b.rt.startTranscript(player, sturdyDoorGuardNPCID, blackKnightsPage,
				bkfVariantDoorMain, nil)
		}
		event.Handled = true
	case banquetHallDoorID:
		if !strings.Contains(action, "open") {
			return
		}
		if pos.X >= loc.X {
			b.crossDoor(player, event.Object)
		} else {
			b.pendingCross[player] = event.Object
			b.rt.startTranscript(player, banquetDoorGuardNPCID, blackKnightsPage,
				bkfVariantDoorMeeting, nil)
		}
		event.Handled = true
	case guardedSturdyDoorID:
		if !strings.Contains(action, "open") {
			return
		}
		b.crossDoor(player, event.Object)
		event.Handled = true
	case secretWallID:
		if !strings.Contains(action, "push") {
			return
		}
		player.SendMessage("You push against the wall. You find a secret passage.")
		b.crossDoor(player, event.Object)
		event.Handled = true
	case listeningGrillID:
		if !strings.Contains(action, "listen") {
			return
		}
		if b.quest.GetStage(player) < blackKnightsStageInvestigate {
			event.Handled = true
			return
		}
		variant := bkfVariantGrill
		if b.quest.GetStage(player) >= blackKnightsStageReturn {
			variant = bkfVariantGrillRuined
		}
		player.PerformAnimation(listenAnimation, 0)
		b.later(player, 2, func() {
			if !player.IsRegistered() {
				return
			}
			player.PerformAnimation(listeningAnimation, 0)
			b.rt.startTranscript(player, fortressWitchNPCID, blackKnightsPage, variant, nil)
		})
		event.Handled = true
	}
}

// handleMainDoor: the fortress's main doors never open,
// from either side.
func (b *blackKnights) handleMainDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID != largeDoor3ID && event.ObjectID != largeDoor4ID {
		return
	}
	loc := event.Location
	if loc.X != blackKnightsMainDoorX ||
		loc.Y < blackKnightsMainDoorYMin || loc.Y > blackKnightsMainDoorYMax {
		return
	}
	event.Player.SendMessage("You can't open this door.")
	event.Handled = true
}

func (b *blackKnights) handleItemOnHole(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != cabbageHoleID {
		return
	}
	player, stage := event.Player, b.quest.GetStage(event.Player)
	switch event.ItemID {
	case cabbageItemID:
		if stage != blackKnightsStageSabotage {
			b.rt.startTranscript(player, fortressWitchNPCID, blackKnightsPage,
				bkfVariantCabbageBefore, nil)
		} else if bkfHeld(player, cabbageItemID) {
			b.rt.startTranscript(player, fortressWitchNPCID, blackKnightsPage,
				bkfVariantCabbageNormal, nil)
		}
	case draynorCabbageItemID:
		variant := bkfVariantCabbageDraynor
		if stage != blackKnightsStageSabotage {
			variant = bkfVariantCabbageBefore
		}
		b.rt.startTranscript(player, fortressWitchNPCID, blackKnightsPage, variant, nil)
	default:
		b.rt.startTranscript(player, fortressWitchNPCID, blackKnightsPage,
			bkfVariantCabbageBefore, nil)
	}
	event.Handled = true
}

// ---- dossier ----

func (b *blackKnights) handleDossierRead(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != dossierItemID ||
		!strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	player := event.Player
	event.Handled = true
	if !bkfHeld(player, dossierItemID) || b.reading[player] {
		return
	}
	b.reading[player] = true
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if sender := bkfSenderOf(player); sender != nil {
		sender.SendVarbit(12393, 1)
	}
	player.PerformAnimation(4549, 0)
	show := func(n int) {
		game.SendStatementDialogue(player,
			"Infiltrate fortress...<br>sabotage secret weapon...<br>self destruct in "+
				string(rune('0'+n))+"...", false)
	}
	show(3)
	for _, beat := range []struct{ tick, count int }{{2, 3}, {4, 2}, {6, 1}} {
		beat := beat
		b.later(player, beat.tick, func() {
			if b.reading[player] && player.IsRegistered() {
				show(beat.count)
			}
		})
	}
	b.later(player, 8, func() {
		if !b.reading[player] {
			return
		}
		player.Inventory().DeleteNumber(dossierItemID, 1)
		player.PerformAnimation(4551, 0)
		player.PerformGraphic(770, 0, 0)
		if sender := bkfSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		game.SendSoundEffect(player, dossierExplosionSound, 1, dossierExplosionDelay, 1)
	})
	b.later(player, 9, func() {
		if !b.reading[player] {
			return
		}
		delete(b.reading, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if sender := bkfSenderOf(player); sender != nil {
			sender.SendVarbit(12393, 0)
		}
	})
}

// ---- sabotage scene ----

// sabotageScene is the hand-rolled sabotage scene
// (SabotageScene extends TemplatedInstanceArea): a
// 4x4-chunk copy from source chunks 376/436.
type sabotageScene struct {
	owner      *game.Player
	tia        *game.TemplatedInstanceArea
	returnTile game.Location
	returning  bool
	cat        *game.NPC
	witch      *game.NPC
	captain    *game.NPC
	quest      *blackKnights
}

func newSabotageScene(b *blackKnights, player *game.Player) *sabotageScene {
	tia := game.NewTemplatedInstanceArea(4, 4)
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			tia.SetChunk(0, x, y, &game.TemplateChunk{
				SourceChunkX: 376 + x, SourceChunkY: 436 + y,
				SourcePlane: 0, Rotation: 0,
			})
		}
	}
	scene := &sabotageScene{
		owner: player, tia: tia, returnTile: player.Location(), quest: b,
	}
	area := tia.PrivateArea.Area
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		scene.postLeave(actor, logout)
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	no := false
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	return scene
}

func (s *sabotageScene) sourceTile(x, y int) game.Location {
	return s.tia.Tile(x-3008, y-3488, 0)
}

func (s *sabotageScene) postLeave(actor game.AreaActor, logout bool) {
	if actor == nil || actor.AsPlayer() != s.owner || s.returning {
		return
	}
	s.quest.cleanup(s.owner)
}

// controls locks/unlocks the player for the scene.
// Starting leaves busy (12393) to the caller: live sets
// it a tick after the rest. Ending clears it.
func (b *blackKnights) controls(player *game.Player, active bool) {
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
	sender := bkfSenderOf(player)
	if sender == nil {
		return
	}
	value := 0
	if active {
		value = 1
	}
	for _, id := range []int{4606, 542, 12139, 18141} {
		sender.SendVarbit(id, value)
	}
	minimap := 0
	if active {
		minimap = 2
	}
	sender.SendVarbit(6719, minimap)
	if !active {
		sender.SendVarbit(12393, 0)
	}
}

func (b *blackKnights) fade(player *game.Player, out bool) {
	sender := bkfSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

// sceneLater runs fn after ticks while this scene is
// still the player's and the player is registered.
func (b *blackKnights) sceneLater(player *game.Player, state *sabotageScene, ticks int, fn func()) {
	b.later(state, ticks, func() {
		if b.scenes[player] == state && player.IsRegistered() {
			fn()
		}
	})
}

func (b *blackKnights) returnFromScene(player *game.Player, state *sabotageScene) {
	state.returning = true
	if player.Area() == state.tia.PrivateArea.Area {
		state.tia.PrivateArea.Area.Leave(player, false)
	}
	game.MovePlayerTo(player, state.returnTile)
	state.tia.Destroy()
	if sender := bkfSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
}

// resumeSabotage replays the normal-cabbage variant
// from after the anchor step (id or text).
func (b *blackKnights) resumeSabotage(player *game.Player, anchor string) {
	b.rt.startTranscriptSelect(player, fortressWitchNPCID, blackKnightsPage,
		bkfVariantCabbageNormal, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			rest := romeoTail(steps, anchor)
			if rest == nil {
				return []definition.DialogueStep{}
			}
			return rest
		})
}

// pauseSabotage holds a frozen statement, then resumes
// the variant after the anchor.
func (b *blackKnights) pauseSabotage(player *game.Player, state *sabotageScene, ticks int, anchor string) {
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	game.SendStatementDialogue(player, "", false)
	b.sceneLater(player, state, ticks, func() {
		b.resumeSabotage(player, anchor)
	})
}

// throwCabbage flies the cabbage from wherever the
// player stands to the hole.
func (b *blackKnights) throwCabbage(player *game.Player, hole game.Location) {
	player.PerformAnimation(4553, 0)
	game.SendSoundEffect(player, blackKnightsThrowSound, 1, 0, 1)
	player.PerformGraphic(771, 96, 0)
	if sender := bkfSenderOf(player); sender != nil {
		sender.SendProjectile(player.Location(), hole, 0, 196, 772, 130, 0, -1, 96, 55, 60, -1)
	}
}

// sabotageSteps is the captured actor step table:
// tick, actor, source x, source y.
var sabotageSteps = []struct {
	tick  int
	actor string
	x, y  int
}{
	{18, "witch", 3030, 3508}, {19, "witch", 3030, 3507},
	{21, "witch", 3030, 3508}, {22, "witch", 3030, 3509},
	{27, "witch", 3030, 3508}, {28, "witch", 3030, 3507},
	{29, "witch", 3030, 3506}, {31, "witch", 3030, 3507},
	{32, "witch", 3030, 3508}, {33, "witch", 3031, 3508},
	{37, "witch", 3030, 3508}, {38, "witch", 3030, 3507},
	{44, "captain", 3029, 3510}, {45, "captain", 3030, 3510},
	{52, "witch", 3030, 3506}, {54, "witch", 3030, 3505},
	{55, "witch", 3029, 3505}, {56, "witch", 3028, 3505},
	{57, "witch", 3027, 3505}, {59, "captain", 3030, 3509},
	{60, "captain", 3030, 3508}, {61, "captain", 3030, 3507},
	{62, "witch", 3028, 3505}, {62, "captain", 3030, 3506},
	{63, "witch", 3029, 3505}, {63, "captain", 3030, 3505},
	{65, "captain", 3031, 3505}, {66, "witch", 3030, 3505},
	{67, "witch", 3030, 3504}, {67, "captain", 3030, 3505},
	{68, "captain", 3031, 3505}, {71, "captain", 3030, 3505},
	{72, "captain", 3029, 3505}, {73, "captain", 3028, 3505},
	{74, "captain", 3027, 3505}, {75, "captain", 3027, 3506},
	{76, "captain", 3027, 3507}, {77, "witch", 3030, 3505},
	{78, "witch", 3030, 3506}, {78, "captain", 3027, 3506},
	{79, "witch", 3030, 3507}, {80, "witch", 3030, 3508},
	{81, "witch", 3031, 3508}, {84, "captain", 3027, 3507},
}

func (b *blackKnights) startSabotage(event *game.NpcDialogueActionEvent) {
	player := event.Player
	event.Handled = true
	if b.quest.GetStage(player) != blackKnightsStageSabotage ||
		!bkfHeld(player, cabbageItemID) || b.scenes[player] != nil {
		event.End = true
		return
	}
	player.Inventory().DeleteNumber(cabbageItemID, 1)
	state := newSabotageScene(b, player)
	b.scenes[player] = state
	player.SetAttribute(blackKnightsSceneAttr, 1)
	b.controls(player, true)
	b.throwCabbage(player, cabbageHoleTile)
	if sender := bkfSenderOf(player); sender != nil {
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	b.sceneLater(player, state, sceneBusyDelay, func() {
		if sender := bkfSenderOf(player); sender != nil {
			sender.SendVarbit(12393, 1)
		}
	})
	b.sceneLater(player, state, 5, func() { b.fade(player, true) })
	b.sceneLater(player, state, 7, func() {
		state.tia.PrivateArea.Area.Enter(player)
		game.MovePlayerTo(player, state.sourceTile(3017, 3497))
		if sender := bkfSenderOf(player); sender != nil {
			sender.SendJingle(5, 0)
		}
	})
	// The cat, witch and captain appear with the camera,
	// two ticks after the instance.
	b.sceneLater(player, state, 9, func() {
		for _, spawn := range []struct {
			actor string
			id    int
			x, y  int
		}{
			{"cat", blackCatNPCID, 3027, 3507},
			{"witch", fortressWitchNPCID, 3030, 3509},
			{"captain", blackKnightCaptainNPCID, 3028, 3509},
		} {
			npc := b.api.SpawnNpc(spawn.id, state.sourceTile(spawn.x, spawn.y), player)
			if npc == nil {
				continue
			}
			npc.SetOwnerOnly(true)
			npc.SetFace(game.DirSouth)
			if coordinator := npc.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			state.tia.PrivateArea.Area.Enter(npc)
			switch spawn.actor {
			case "cat":
				state.cat = npc
			case "witch":
				state.witch = npc
			case "captain":
				state.captain = npc
			}
		}
		if sender := bkfSenderOf(player); sender != nil {
			at := state.sourceTile(3035, 3499)
			look := state.sourceTile(3032, 3505)
			motion := protocol.CameraMotionRates(100, 100, false)
			sender.SendCameraMoveTo(at.X, at.Y, 1500, motion)
			sender.SendCameraLookAt(look.X, look.Y, 300, motion)
		}
	})
	for _, step := range sabotageSteps {
		step := step
		b.sceneLater(player, state, step.tick, func() {
			var npc *game.NPC
			switch step.actor {
			case "witch":
				npc = state.witch
			case "captain":
				npc = state.captain
			}
			if npc != nil && npc.MovementQueue() != nil {
				npc.MovementQueue().AddSteps(state.sourceTile(step.x, step.y))
			}
		})
	}
	b.sceneLater(player, state, 13, func() { b.fade(player, false) })
	b.pauseSabotage(player, state, 23, "lUsX9u")
}

func (b *blackKnights) cleanup(player *game.Player) {
	delete(b.pendingCross, player)
	delete(b.reading, player)
	state := b.scenes[player]
	delete(b.scenes, player)
	if state != nil {
		state.returning = true
		b.returnFromScene(player, state)
		for _, npc := range []*game.NPC{state.cat, state.witch, state.captain} {
			if npc != nil {
				b.api.RemoveNpc(npc)
			}
		}
	}
	player.SetAttribute(blackKnightsSceneAttr, 0)
	b.controls(player, false)
	if sender := bkfSenderOf(player); sender != nil {
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
}

func (b *blackKnights) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	b.cleanup(event.Player)
}

func (b *blackKnights) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if attrInt(player.GetAttribute(blackKnightsSceneAttr)) == 0 {
		return
	}
	game.MovePlayerTo(player, game.Location{X: 3031, Y: 3506, Z: 1})
	b.cleanup(player)
}

// onReward pays the coins (forceAdd: a full bag drops
// them at the reward tile) and the two antique lamps,
// held back for a completion not played through.
func (b *blackKnights) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, blackKnightsRewardCoins)
	if !opts.experience() {
		return
	}
	b.api.EmitCustomEvent(questrewardlamps.GiveEventName, &questrewardlamps.GiveRequest{
		Player: p, Lamp: "BLACK_KNIGHTS_FORTRESS", Count: 2,
	})
}

func registerBlackKnightsFortress(rt *runtime, api *plugins.Api) *blackKnights {
	jingle := blackKnightsJingle
	scrollItem := brokenCauldronItemID
	b := &blackKnights{
		rt: rt, api: api,
		pendingCross: make(map[*game.Player]plugins.GameObject),
		reading:      make(map[*game.Player]bool),
		scenes:       make(map[*game.Player]*sabotageScene),
	}
	rt.blackKnights = b
	b.quest = rt.registerQuest(api, QuestDef{
		Key:                "black_knights_fortress",
		Name:               "Black Knights' Fortress",
		VarpID:             blackKnightsVarp,
		HasVarp:            true,
		StartedValue:       intPtr(blackKnightsStageInvestigate),
		CompletionValue:    intPtr(blackKnightsStageComplete),
		QuestPoints:        3,
		CompletionJingleID: &jingle,
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "2,500 Coins",
		OtherRewards:       []string{"2 Antique Lamps"},
		RewardOrder:        []string{"other", "item"},
		BuildJournal:       b.journal,
		OnReward:           b.onReward,
	})
	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.handleGuardInteraction,
	})
	api.OnNpcInteraction("Sir Amik Varze", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.handleAmik,
	})
	api.OnCustomEvent("npc-dialogue:hook", b.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", b.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", b.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:menu", b.warnBeforeStart)
	api.OnItemAction(b.handleDossierRead)
	api.OnObjectRoute(b.routeFortressPassage)
	api.OnBeforeObjectInteraction(b.handleMainDoor)
	api.OnObjectInteraction(b.handleFortressObject)
	api.OnCustomEvent("npc-dialogue:choice", b.handleBanquetChoice)
	api.OnItemOnObject(b.handleItemOnHole, nil)
	api.OnPlayerLogout(b.handleLogout)
	api.OnPlayerLogin(b.handleLogin)
	api.PersistAttribute(blackKnightsSceneAttr, 0)
	return b
}
