package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// The Restless Ghost (RestlessGhost.Quest.js, 461
// lines). Words come from npc-dialogues.json; this file
// supplies the Aereck/Urhney/ghost variant selectors and
// Urhney's condition answers, the start hook, the amulet
// hand-out, the coffin open/search/close with the
// private ghost rising, the skull altar and its
// skeleton, putting the skull in the coffin, the
// hand-rolled release scene (a 4x4-chunk templated
// instance of the graveyard, fade, camera, ghost
// chathead and spirit projectile), the skull inspect
// and drop-destroy policy prompt, and the login state
// restore (a release left pending by a logout completes
// at login).
//
// Named gap: the altar skeleton's 0.025 combat-XP
// multiplier has no Go seam (no setCombatXpMultiplier),
// so it pays full XP.

const (
	restlessGhostVarp          = 107
	restlessStageStarted       = 1
	restlessStageSpokenUrhney  = 2
	restlessStageSpokenGhost   = 3
	restlessStageObtainedSkull = 4
	restlessStageComplete      = 5

	ghostspeakAmuletID = 552
	ghostsSkullID      = 553

	fatherAereckNPCID  = 2812
	fatherUrhneyNPCID  = 923
	restlessGhostNPCID = 922
	skeletonNPCID      = 924

	coffinClosedObjectID = 2145 // Coffin
	coffinOpenObjectID   = 15061
	coffinOpen2ObjectID  = 15052
	coffinOpen3ObjectID  = 15053
	// 2146 has no generated ObjectIdentifiers member; the
	// skull altar is a varbit loc resolving to one of
	// these three.
	skullAltarObjectID  = 2146
	skullAltar2ObjectID = 15050
	skullAltar3ObjectID = 15051

	restlessSkeletonHiddenVarbit = 2128
	restlessCoffinSkullVarbit    = 2129
	restlessSkullTakenVarbit     = 2130
	restlessMinimapVarbit        = 6719
	restlessCutsceneVarbit       = 12393

	restlessPage       = "The Restless Ghost"
	restlessStartHook  = "quest:the-restless-ghost:start"
	restlessFinishAttr = "restless-ghost:release-pending"
	restlessJingle     = 152
	restlessPrayerXP   = 1125

	// Where the ghost rises: south of the coffin
	// (3249, 3192).
	restlessGhostSpawnX       = 3250
	restlessGhostSpawnY       = 3195
	restlessGhostWanderRadius = 2

	urhneyGiveAmuletMessageID = "Nn953X"
	urhneySighStepID          = "d7Bg2n"
	urhneyGiveAmuletStepID    = "xk28r_"
)

// urhneyGiveAmuletActionIDs are the lost-amulet action
// steps on both Urhney pages.
var urhneyGiveAmuletActionIDs = map[string]bool{"TkNeQZ": true, "z2bQM2": true}

var restlessOpenCoffinIDs = []int{
	coffinOpenObjectID, coffinOpen2ObjectID, coffinOpen3ObjectID,
}

var restlessSkullAltarIDs = []int{
	skullAltarObjectID, skullAltar2ObjectID, skullAltar3ObjectID,
}

// restlessGhost is the quest content state.
type restlessGhost struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// ghostByPlayer is each player's private coffin ghost.
	ghostByPlayer map[*game.Player]*game.NPC
	// scenes is each player's playing release scene.
	scenes map[*game.Player]*restlessReleaseScene
	// opening marks a coffin mid-open per player; the
	// token keys its countdown tasks.
	opening map[*game.Player]*restlessOpening
	// skeleton is the shared altar skeleton (one at a
	// time, as upstream's module-level slot).
	skeleton *game.NPC
}

type restlessOpening struct{}

// restlessSender is the session surface the quest sends
// through.
type restlessSender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendString(text string, uid int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendInterfaceRemoval()
	SendChatboxInterface(id int, scrollable bool)
	SendNpcHeadOnInterface(npcID, uid int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraUnlock(unlock bool)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func restlessSenderOf(p *game.Player) restlessSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(restlessSender)
	return sender
}

func (g *restlessGhost) later(key any, ticks int, fn func()) {
	tasks := g.rt.taskManager()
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

func restlessStatement(p *game.Player, text string, itemID *int) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	if itemID != nil {
		chain.Add(game.NewItemStatementDialogue(0, *itemID, text))
	} else {
		chain.Add(game.NewStatementDialogue(0, text))
	}
	manager.StartDialogues(chain)
}

func restlessBankedAmulet(p *game.Player) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(ghostspeakAmuletID) > 0 {
			return true
		}
	}
	return false
}

func restlessWearingAmulet(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().Get(game.AmuletSlot).ID() == ghostspeakAmuletID
}

func restlessOwnsAmulet(p *game.Player) bool {
	if p.Inventory() != nil && p.Inventory().GetAmount(ghostspeakAmuletID) > 0 {
		return true
	}
	return restlessWearingAmulet(p)
}

func (g *restlessGhost) giveGhostspeakAmulet(p *game.Player) bool {
	if restlessOwnsAmulet(p) || restlessBankedAmulet(p) {
		return false
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need some free inventory space before Father Urhney can give you the amulet.")
		return false
	}
	p.Inventory().Adds(ghostspeakAmuletID, 1)
	return true
}

// ensureGhost rises the ghost from the coffin for this
// player, once, until the quest ends.
func (g *restlessGhost) ensureGhost(p *game.Player) {
	if g.quest.GetStage(p) >= restlessStageComplete {
		return
	}
	if g.ghostByPlayer[p] != nil {
		return
	}
	npc := g.api.SpawnNpc(restlessGhostNPCID,
		game.Location{X: restlessGhostSpawnX, Y: restlessGhostSpawnY, Z: 0}, p)
	if npc == nil {
		return
	}
	g.ghostByPlayer[p] = npc
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(restlessGhostWanderRadius)
	}
	npc.PerformAnimation(4019, 0)
	game.SendSoundEffect(p, 1595, 1, 0, 1)
	g.later(npc, 100, func() {
		if g.ghostByPlayer[p] == npc {
			g.removeGhost(p)
		}
	})
}

func (g *restlessGhost) removeGhost(p *game.Player) {
	npc := g.ghostByPlayer[p]
	if npc == nil {
		return
	}
	delete(g.ghostByPlayer, p)
	if tasks := g.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(npc)
	}
	g.api.RemoveNpc(npc)
}

// handleLogout drops the private ghost, leaves any
// release scene, and cancels a coffin opening.
func (g *restlessGhost) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	g.removeGhost(p)
	if scene := g.scenes[p]; scene != nil {
		delete(g.scenes, p)
		scene.leave(p, true)
	}
	if pending := g.opening[p]; pending != nil {
		if tasks := g.rt.taskManager(); tasks != nil {
			tasks.CancelTasks(pending)
		}
	}
	delete(g.opening, p)
}

func (g *restlessGhost) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage < restlessStageStarted {
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Father Aereck</col> in the <col=800000>church</col>",
			"next to <col=800000>Lumbridge Castle</col>.",
			"",
			"I must be unafraid of a <col=800000>level 13 Skeleton</col>.",
		}
	}
	lines := []string{
		"<str>Father Aereck asked me to help him deal with</str>",
		"<str>the ghost in the graveyard next to the church.</str>",
		"",
	}
	if stage < restlessStageSpokenUrhney {
		return append(lines,
			"I should find <col=800000>Father Urhney</col>, an expert on ghosts.",
			"He lives in a <col=800000>shack</col> in <col=800000>Lumbridge Swamp</col>.")
	}
	lines = append(lines,
		"<str>Father Urhney gave me an Amulet of Ghostspeak</str>",
		"<str>so I can talk to the ghost.</str>",
		"")
	if stage < restlessStageSpokenGhost {
		return append(lines,
			"I should wear the amulet and talk to the <col=800000>Ghost</col>.")
	}
	lines = append(lines,
		"<str>The Ghost told me an evil warlock stole his skull.</str>",
		"")
	if stage < restlessStageObtainedSkull {
		return append(lines,
			"I should search the <col=800000>Wizards' Tower</col> south-west of",
			"Lumbridge for the <col=800000>Ghost's Skull</col>.")
	}
	lines = append(lines,
		"<str>I found the Ghost's Skull in the Wizards' Tower.</str>",
		"")
	if stage < restlessStageComplete {
		return append(lines,
			"I should put the <col=800000>Skull</col> in the Ghost's coffin.")
	}
	return append(lines,
		"<str>I placed the Skull in the coffin and allowed the</str>",
		"<str>Ghost to rest in peace.</str>",
		"",
		"<col=ff0000>QUEST COMPLETE!</col>")
}

func (g *restlessGhost) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillPrayer, restlessPrayerXP)
}

// selectVariant picks the conversation by NPC and stage
// (selectVariant).
func (g *restlessGhost) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, stage := ctx.Player, g.quest.GetStage(ctx.Player)
	onPage := plugins.DialogueVariantOnPage
	switch ctx.NpcID {
	case fatherAereckNPCID:
		switch {
		case stage >= restlessStageComplete:
			return onPage("Father Aereck", "after-completion-of-the-restless-ghost")
		case stage == restlessStageStarted:
			return onPage(restlessPage, "starting-out-talking-to-father-aereck-again")
		case stage == restlessStageSpokenUrhney:
			return onPage(restlessPage, "talking-to-father-urhney-talking-to-father-aereck")
		case stage == restlessStageSpokenGhost:
			return onPage(restlessPage, "talking-to-the-restless-ghost-talking-to-father-aereck")
		case stage >= restlessStageObtainedSkull:
			// No dump variant for "skull found but not
			// carried"; use the found branch.
			return onPage(restlessPage, "after-retrieving-the-skull-talking-to-father-aereck-with-the-skull")
		}
		return onPage(restlessPage, "starting-out")
	case fatherUrhneyNPCID:
		switch {
		case stage == restlessStageStarted:
			return onPage(restlessPage, "talking-to-father-urhney")
		case stage >= restlessStageComplete:
			return onPage("Father Urhney", "after-the-restless-ghost")
		case stage >= restlessStageSpokenUrhney:
			return onPage(restlessPage, "talking-to-father-urhney-if-the-ghostspeak-amulet-is-ever-lost")
		}
		return onPage("Father Urhney", "before-the-restless-ghost")
	case restlessGhostNPCID:
		if stage == 0 || stage >= restlessStageComplete {
			// Stage 0 = the dump's only ghost page;
			// completion has no variant.
			return onPage("Restless ghost", "before-the-restless-ghost")
		}
		if !restlessWearingAmulet(player) {
			variant := "talking-to-the-restless-ghost-without-wearing-the-amulet-of-ghostspeak"
			if stage > restlessStageSpokenUrhney {
				variant = "talking-to-the-restless-ghost-talking-to-the-restless-ghost-again-without-the-amulet-of-ghostspeak"
			}
			return onPage(restlessPage, variant)
		}
		switch stage {
		case restlessStageSpokenUrhney:
			return onPage(restlessPage, "talking-to-the-restless-ghost-while-wearing-the-amulet-of-ghostspeak")
		case restlessStageSpokenGhost:
			return onPage(restlessPage, "talking-to-the-restless-ghost-talking-to-the-restless-ghost-again-with-the-amulet-of-ghostspeak")
		}
		return onPage(restlessPage, "after-retrieving-the-skull-talking-to-the-restless-ghost")
	}
	return nil
}

// answerCondition answers Urhney's prose conditions.
func (g *restlessGhost) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != fatherUrhneyNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "currently has it in their inventory"):
		return answer(restlessOwnsAmulet(event.Player))
	case strings.Contains(value, "stored in a bank"):
		// Death's Office/retrieval storage has no common
		// lookup upstream either.
		return answer(restlessBankedAmulet(event.Player))
	case strings.Contains(value, "does not have inventory space"):
		return answer(event.Player.Inventory().IsFull())
	case strings.Contains(value, "has inventory space"):
		return answer(!event.Player.Inventory().IsFull())
	}
	return nil
}

func (g *restlessGhost) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == fatherAereckNPCID &&
		event.Prompt == "Start The Restless Ghost quest?" &&
		event.Player.Skills().CombatLevel() < 10 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 10."
	}
}

func (g *restlessGhost) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != fatherAereckNPCID || event.Hook != restlessStartHook {
		return
	}
	if g.quest.GetStage(event.Player) >= restlessStageStarted {
		return
	}
	g.quest.SetStage(event.Player, restlessStageStarted)
}

// handleAction runs Urhney's amulet hand-out steps.
func (g *restlessGhost) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != fatherUrhneyNPCID {
		return
	}
	if event.StepID == urhneySighStepID {
		event.Text = "Father Urhney sighs."
		event.Box = statementBox()
		return
	}
	if event.StepID == urhneyGiveAmuletMessageID ||
		event.StepID == urhneyGiveAmuletStepID ||
		urhneyGiveAmuletActionIDs[event.StepID] {
		event.Handled = true
		if event.StepID == urhneyGiveAmuletStepID {
			event.Text = "Father Urhney hands you an amulet of ghostspeak."
		}
		if g.giveGhostspeakAmulet(event.Player) {
			if g.quest.GetStage(event.Player) == restlessStageStarted {
				g.quest.SetStage(event.Player, restlessStageSpokenUrhney)
			}
			event.Box = &game.NpcDialogueBox{Items: []int{ghostspeakAmuletID}}
		}
	}
}

func (g *restlessGhost) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != restlessGhostNPCID ||
		event.Text != "Ooh, thank you. That would be such a great relief!" {
		return
	}
	player := event.Player
	event.After = func() {
		if g.quest.GetStage(player) == restlessStageSpokenUrhney {
			g.quest.SetStage(player, restlessStageSpokenGhost)
		}
	}
}

// ---- coffin / altar ----

func restlessAtCoffin(object plugins.GameObject) bool {
	if object == nil {
		return false
	}
	at := object.Location()
	return at.X == 3249 && at.Y == 3192 && at.Z == 0
}

// replaceRestlessObject swaps a coffin object for
// another id in place (replaceObject).
func (g *restlessGhost) replaceObject(object plugins.GameObject, newID int) {
	manager := g.api.GetObjectManager()
	if manager == nil || object == nil {
		return
	}
	var area *game.PrivateArea
	if withArea, ok := object.(interface{ PrivateArea() *game.PrivateArea }); ok {
		area = withArea.PrivateArea()
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), object.Face(), area), true)
}

func (g *restlessGhost) openCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !restlessAtCoffin(event.Object) ||
		g.opening[event.Player] != nil {
		return false
	}
	player := event.Player
	pending := &restlessOpening{}
	g.opening[player] = pending
	player.SendMessage("You open the coffin.")
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	object := event.Object
	g.later(pending, 1, func() {
		player.PerformAnimation(536, 0)
		game.SendSoundEffect(player, 54, 1, 0, 1)
	})
	g.later(pending, 2, func() {
		g.replaceObject(object, coffinOpenObjectID)
		game.SendSoundEffect(player, 1743, 1, 0, 1)
	})
	g.later(pending, 4, func() {
		delete(g.opening, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if player.IsRegistered() {
			g.ensureGhost(player)
		}
	})
	return true
}

func (g *restlessGhost) searchOpenCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !restlessAtCoffin(event.Object) {
		return false
	}
	g.ensureGhost(event.Player)
	text := "There's a skeleton without a skull in here."
	if g.quest.IsComplete(event.Player) {
		text = "There's a nice and complete skeleton in here!"
	}
	restlessStatement(event.Player, text, nil)
	return true
}

func (g *restlessGhost) closeCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !restlessAtCoffin(event.Object) {
		return false
	}
	event.Player.SendMessage("You close the coffin.")
	g.replaceObject(event.Object, coffinClosedObjectID)
	return true
}

// takeSkullFromAltar takes the skull and wakes the
// skeleton (takeSkullFromAltar).
func (g *restlessGhost) takeSkullFromAltar(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	stage := g.quest.GetStage(player)
	if player.Inventory().GetAmount(ghostsSkullID) > 0 {
		restlessStatement(player, "You already have the Ghost's skull.", nil)
		return true
	}
	if stage >= restlessStageComplete {
		restlessStatement(player,
			"Surprisingly, this altar is empty. Probably because you took the skull off it earlier.", nil)
		return true
	}
	if stage < restlessStageSpokenGhost {
		restlessStatement(player, "That skull looks scary. You have no reason to take it.", nil)
		return true
	}
	if player.Inventory().IsFull() {
		player.SendMessage("You don't have enough inventory space for the skull.")
		return true
	}
	player.Inventory().Adds(ghostsSkullID, 1)
	g.quest.SetStage(player, restlessStageObtainedSkull)
	if sender := restlessSenderOf(player); sender != nil {
		sender.SendVarbit(restlessSkullTakenVarbit, 1)
		sender.SendVarbit(restlessSkeletonHiddenVarbit, 1)
	}
	game.SendSoundEffect(player, 1746, 1, 0, 1)
	player.SendMessage("The skeleton in the corner suddenly comes to life!")
	if g.skeleton != nil {
		g.api.RemoveNpc(g.skeleton)
		g.skeleton = nil
	}
	npc := g.api.SpawnNpc(skeletonNPCID, game.Location{X: 3120, Y: 9569, Z: 0}, nil)
	g.skeleton = npc
	if npc == nil {
		return true
	}
	npc.SetSkipDefaultRespawn(true)
	// Upstream setCombatXpMultiplier(0.025): no Go seam.
	npc.PerformAnimation(4017, 0)
	g.later(npc, 2, func() {
		if npc.IsRegistered() {
			npc.GetCombat().Attack(&player.Mobile)
		}
	})
	g.later(npc, 100, func() {
		if g.skeleton == npc {
			g.api.RemoveNpc(npc)
			g.skeleton = nil
		}
	})
	return true
}

// ---- release scene ----

// restlessReleaseScene is the hand-rolled release scene
// (ReleaseScene extends TemplatedInstanceArea): a 4x4
// chunk copy of the graveyard (source chunks 404/397).
type restlessReleaseScene struct {
	owner *game.Player
	tia   *game.TemplatedInstanceArea
	ghost *game.NPC
	quest *restlessGhost
}

func newRestlessReleaseScene(g *restlessGhost, player *game.Player) *restlessReleaseScene {
	tia := game.NewTemplatedInstanceArea(4, 4)
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			tia.SetChunk(0, x, y, &game.TemplateChunk{
				SourceChunkX: 404 + x, SourceChunkY: 397 + y,
				SourcePlane: 0, Rotation: 0,
			})
		}
	}
	scene := &restlessReleaseScene{owner: player, tia: tia, quest: g}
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

// sourceTile translates a graveyard tile into the copy.
func (s *restlessReleaseScene) sourceTile(x, y int) game.Location {
	return s.tia.Tile(x-3232, y-3176, 0)
}

func (s *restlessReleaseScene) enter(actor game.AreaActor) {
	s.tia.PrivateArea.Area.Enter(actor)
}

func (s *restlessReleaseScene) leave(player *game.Player, logout bool) {
	s.tia.PrivateArea.Area.Leave(player, logout)
}

// postLeave restores the owner (ReleaseScene.postLeave);
// the private area's own postLeave (destroy when empty)
// runs after, as super.postLeave does.
func (s *restlessReleaseScene) postLeave(actor game.AreaActor, logout bool) {
	if actor == nil || actor.AsPlayer() != s.owner {
		return
	}
	g := s.quest
	delete(g.scenes, s.owner)
	if tasks := g.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(s)
	}
	if queue := s.owner.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := s.owner.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	if sender := restlessSenderOf(s.owner); sender != nil {
		sender.SendVarbit(restlessMinimapVarbit, 0)
		sender.SendVarbit(restlessCutsceneVarbit, 0)
		sender.SendCameraUnlock(false)
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
	if s.ghost != nil {
		g.api.RemoveNpc(s.ghost)
		s.ghost = nil
	}
}

func (g *restlessGhost) sceneCamera(player *game.Player, scene *restlessReleaseScene,
	camera, look [3]int, rate int) {
	sender := restlessSenderOf(player)
	if sender == nil {
		return
	}
	c := scene.sourceTile(camera[0], camera[1])
	l := scene.sourceTile(look[0], look[1])
	motion := protocol.CameraMotionRates(rate, rate, false)
	sender.SendCameraMoveTo(c.X, c.Y, camera[2], motion)
	sender.SendCameraLookAt(l.X, l.Y, look[2], motion)
}

// fade is the scene's hand-rolled fade (50 cycles, no
// auto-close; postLeave closes the overlay).
func (g *restlessGhost) fade(player *game.Player, out bool) {
	sender := restlessSenderOf(player)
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

// releaseSpirit plays the release scene (releaseSpirit).
func (g *restlessGhost) releaseSpirit(player *game.Player) {
	scene := newRestlessReleaseScene(g, player)
	g.scenes[player] = scene
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if sender := restlessSenderOf(player); sender != nil {
		sender.SendVarbit(restlessMinimapVarbit, 2)
		sender.SendVarbit(restlessCutsceneVarbit, 1)
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	g.fade(player, true)
	game.MovePlayerTo(player, scene.sourceTile(3248, 3192))
	scene.enter(player)
	g.later(scene, 2, func() {
		tile := scene.sourceTile(3248, 3193)
		ghost := g.api.SpawnNpc(restlessGhostNPCID, tile, player)
		scene.ghost = ghost
		if ghost != nil {
			scene.enter(ghost)
			ghost.ForceChat("Release! Thank you")
		}
		g.fade(player, false)
		g.sceneCamera(player, scene, [3]int{3252, 3193, 350}, [3]int{3246, 3193, 200}, 100)
		if sender := restlessSenderOf(player); sender != nil {
			sender.SendChatboxInterface(231, false)
			sender.SendNpcHeadOnInterface(restlessGhostNPCID, (231<<16)|2)
			sender.SendString("Restless ghost", (231<<16)|4)
			sender.SendString("Release! Thank you stranger..", (231<<16)|6)
			sender.SendString("", (231<<16)|5)
			sender.SendInterfaceFlagsRange((231<<16)|5, -1, -1, 0)
		}
	})
	g.later(scene, 6, func() {
		if scene.ghost != nil {
			scene.ghost.ForceChat("stranger..")
		}
	})
	for _, flight := range []struct {
		tick   int
		from   [2]int
		to     [2]int
		cycles int
	}{
		{10, [2]int{3248, 3193}, [2]int{3244, 3193}, 60},
		{12, [2]int{3244, 3193}, [2]int{3244, 3190}, 60},
		{14, [2]int{3244, 3190}, [2]int{3253, 3181}, 95},
	} {
		flight := flight
		g.later(scene, flight.tick, func() {
			if flight.tick == 10 {
				if scene.ghost != nil {
					scene.ghost.PerformAnimation(4018, 0)
				}
				game.SendSoundEffect(player, 748, 1, 0, 1)
			}
			if sender := restlessSenderOf(player); sender != nil {
				sender.SendProjectile(
					scene.sourceTile(flight.from[0], flight.from[1]),
					scene.sourceTile(flight.to[0], flight.to[1]),
					0, flight.cycles, 668, 50, 50, -1, 0, 30, 0, -1)
			}
			if flight.tick == 12 {
				g.sceneCamera(player, scene, [3]int{3240, 3193, 900}, [3]int{3243, 3191, 25}, 100)
			}
			if flight.tick == 14 {
				if sender := restlessSenderOf(player); sender != nil {
					l := scene.sourceTile(3253, 3181)
					sender.SendCameraLookAt(l.X, l.Y, 25,
						protocol.CameraMotionRates(5, 5, false))
				}
			}
		})
	}
	g.later(scene, 19, func() {
		if scene.ghost != nil {
			g.api.RemoveNpc(scene.ghost)
			scene.ghost = nil
		}
		scene.leave(player, false)
		game.MovePlayerTo(player, game.Location{X: 3247, Y: 3193, Z: 0})
		if sender := restlessSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		g.later(player, 3, func() { g.finishRelease(player) })
	})
}

func (g *restlessGhost) finishRelease(player *game.Player) {
	if attrInt(player.GetAttribute(restlessFinishAttr)) == 0 {
		return
	}
	player.SetAttribute(restlessFinishAttr, 0)
	g.quest.Complete(player, CompleteOptions{})
}

// putSkullInCoffin puts the skull in and starts the
// release (putSkullInCoffin).
func (g *restlessGhost) putSkullInCoffin(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ItemID != ghostsSkullID ||
		!restlessAtCoffin(event.Object) {
		return
	}
	player := event.Player
	if event.ObjectID == coffinClosedObjectID {
		restlessStatement(player, "Maybe I should open it first.", nil)
		event.Handled = true
		return
	}
	open := false
	for _, id := range restlessOpenCoffinIDs {
		if event.ObjectID == id {
			open = true
		}
	}
	if !open {
		return
	}
	event.Handled = true
	if g.quest.GetStage(player) != restlessStageObtainedSkull ||
		attrInt(player.GetAttribute(restlessFinishAttr)) != 0 ||
		player.Inventory().GetAmount(ghostsSkullID) <= 0 {
		return
	}
	player.SendMessage("You put the skull in the coffin.")
	player.PerformAnimation(832, 0)
	game.SendSoundEffect(player, 1744, 1, 0, 1)
	player.Inventory().DeleteNumber(ghostsSkullID, 1)
	player.SetAttribute(restlessFinishAttr, 1)
	if sender := restlessSenderOf(player); sender != nil {
		sender.SendVarp(restlessGhostVarp, restlessStageComplete)
		sender.SendVarbit(restlessCoffinSkullVarbit, 1)
	}
	g.removeGhost(player)
	g.later(player, 1, func() {
		if player.IsRegistered() {
			g.releaseSpirit(player)
		}
	})
}

func (g *restlessGhost) inspectSkull(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	skull := ghostsSkullID
	restlessStatement(event.Player,
		"It's the skull of the ghost that is haunting Lumbridge graveyard. Maybe I should return this back to the ghost's coffin.",
		&skull)
	return true
}

// dropSkull is the drop policy: dropping the skull
// destroys it, after the confirm prompt (dropSkull).
func (g *restlessGhost) dropSkull(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil || event.ItemID != ghostsSkullID {
		return
	}
	event.Handled = true
	player := event.Player
	manager := player.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, ghostsSkullID,
			"Dropping this skull here will destroy it!")).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			if m := player.GetDialogueManager(); m != nil {
				m.Reset()
			}
			g.api.SendMultiChatboxPrompt(player,
				"Are you sure you want to drop the skull?",
				"Yes.", plugins.PromptCallback(func(p *game.Player, optionIndex int, optionText string) {
					if p.Inventory().GetAmount(ghostsSkullID) > 0 {
						p.Inventory().DeleteNumber(ghostsSkullID, 1)
					}
					if sender := restlessSenderOf(p); sender != nil {
						sender.SendVarbit(restlessSkullTakenVarbit, 0)
						sender.SendInterfaceRemoval()
					}
				}),
				"No.", plugins.PromptCallback(func(p *game.Player, optionIndex int, optionText string) {
					if sender := restlessSenderOf(p); sender != nil {
						sender.SendInterfaceRemoval()
					}
				}))
		})))
	manager.StartDialogues(chain)
}

// restoreState re-sends the coffin/skull varbits at
// login and completes a pending release (restoreState).
func (g *restlessGhost) restoreState(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if sender := restlessSenderOf(player); sender != nil {
		skullTaken := 0
		if g.quest.IsComplete(player) ||
			player.Inventory().GetAmount(ghostsSkullID) > 0 {
			skullTaken = 1
		}
		coffinSkull := 0
		if g.quest.IsComplete(player) ||
			attrInt(player.GetAttribute(restlessFinishAttr)) != 0 {
			coffinSkull = 1
		}
		sender.SendVarbit(restlessSkullTakenVarbit, skullTaken)
		sender.SendVarbit(restlessCoffinSkullVarbit, coffinSkull)
		sender.SendVarbit(restlessSkeletonHiddenVarbit, 0)
	}
	g.finishRelease(player)
}

func (g *restlessGhost) giveSkullToGhost(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != ghostsSkullID {
		return
	}
	if event.NpcID != restlessGhostNPCID {
		return
	}
	event.Player.SendMessage("I can't give it to him. It goes right through him.")
	event.Handled = true
}

// registerRestlessGhost registers The Restless Ghost
// and its hooks (registerRestlessGhostQuest).
func registerRestlessGhost(rt *runtime, api *plugins.Api) *restlessGhost {
	jingle := restlessJingle
	scrollItem := ghostsSkullID
	g := &restlessGhost{
		rt: rt, api: api,
		ghostByPlayer: make(map[*game.Player]*game.NPC),
		scenes:        make(map[*game.Player]*restlessReleaseScene),
		opening:       make(map[*game.Player]*restlessOpening),
	}
	rt.restlessGhost = g
	g.quest = rt.registerQuest(api, QuestDef{
		Key:                "the_restless_ghost",
		Name:               "The Restless Ghost",
		VarpID:             restlessGhostVarp,
		HasVarp:            true,
		StartedValue:       intPtr(restlessStageStarted),
		CompletionValue:    intPtr(restlessStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		VarpValue: func(stage int, p *game.Player) int {
			if p != nil && attrInt(p.GetAttribute(restlessFinishAttr)) != 0 {
				return restlessStageComplete
			}
			return stage
		},
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: restlessPrayerXP, Label: "Prayer"},
		},
		ScrollItemID: &scrollItem,
		OtherRewards: []string{"Amulet of ghostspeak"},
		BuildJournal: g.journal,
		OnReward:     g.onReward,
	})
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:menu", g.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnCustomEvent("npc-dialogue:line", g.handleDialogueLine)
	api.PersistAttribute(restlessFinishAttr, 0)
	api.OnPlayerLogin(g.restoreState)
	api.OnPlayerLogout(g.handleLogout)
	api.OnObjectFirstClick([]int{coffinClosedObjectID}, g.openCoffin)
	api.OnObjectFirstClick(restlessOpenCoffinIDs, g.searchOpenCoffin)
	api.OnObjectSecondClick(restlessOpenCoffinIDs, g.closeCoffin)
	api.OnObjectFirstClick(restlessSkullAltarIDs, g.takeSkullFromAltar)
	api.OnItemOnObject(g.putSkullInCoffin, nil)
	api.OnItemOnNpc(g.giveSkullToGhost, nil)
	api.OnItemActionNamed("Ghost's skull", map[string]plugins.ItemActionHandler{
		"Inspect": g.inspectSkull,
	}, nil)
	api.OnItemDropPolicy(g.dropSkull)
	return g
}
