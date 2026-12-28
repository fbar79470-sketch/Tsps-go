package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// A Ruff Situation (members), ported from
// ARuffSituation.Quest.js (1,357 lines).
//
// Every word comes from the "A Ruff Situation" transcript
// page. Stages (varbit 15889 on varp 5742 "dogquest"): 5
// accepted, 10 started, 15 Gertrude, 20 leading the dog,
// 25 at the den, 30 inspected, 35 den scent, 40 first
// scene, 45 first pickup, 50 first puppy safe, 55 first
// puppy returned, 60 stuffed dog needed, 65 crafted, 66
// trade, 70 goblins gone, 75 second puppy, 80 third
// search, 85 outlaw scene, 90 outlaws, 95 rescue, 100
// third pickup, 105 third puppy, 110 shelter, 115 final
// scene, 120 complete. Requirements (15 Crafting and
// Gertrude's Cat complete) are transcript conditions; the
// start hook itself checks Crafting only, as upstream.
// Rewards: 1 Quest point, 1,000 Crafting XP, and access
// to puppies, which can be grown into dogs.
//
// The route tiles and per-line dialogue metadata
// (expression/head/side) are transcribed below from
// data/a-ruff-situation.json (sha256
// 2150e609565a73df1a69d3c208b4bb07fd5b6fe49ccfdacd838903c43de0a09c):
// 233 dialogue entries, routes den 13 / cook 44 / third
// 43 tiles.
//
// Named gap: the post-quest Puppies submodule
// (ruff/Puppies.Quests.js — Chase's adoption interface
// and puppy pet/release/ageing) is NOT ported. It rides
// the pets system (pets:definitions / pets:current /
// pets:interact / pets:release), which has no Go
// provider yet, so it would fail closed at every step.
// Chase's post-quest Talk-to/Adopt therefore falls
// through (returns false) instead of opening the
// adoption interface; the quest itself is complete
// without it. The follower condition answers through the
// same pets:current seam other content uses (unanswered
// = no follower).
//
// Go seams where the runtime differs from upstream:
//   - The scene private area is built directly (bounds,
//     canAttack/canTeleport false, postLeave cleanup)
//     rather than through QuestScenes, whose controls
//     varbits differ from this quest's captured
//     12393/6719 pair.
//   - Login recovery's wilderness bypass has no exported
//     zone-boundary reader in reach of this package, so a
//     wilderness login waits for the Welcome play button
//     like a desktop login instead of resuming at
//     bootstrap.
//   - Recovery resumes immediately instead of on a
//     microtask (no observable difference: both run
//     before the next tick's interactions).
//   - quest:is-complete / quest:get-stage custom events
//     are the runtime's k132aQuestComplete /
//     k132aQuestStage helpers (same answers).

const (
	arsPage      = "A Ruff Situation"
	arsStartHook = "quest:a-ruff-situation:start"

	arsVarp        = 5742 // "dogquest"
	arsStageVarbit = 15889

	arsStageAccepted    = 5
	arsStageStarted     = 10
	arsStageGertrude    = 15
	arsStageLeading     = 20
	arsStageDog         = 25
	arsStageInspected   = 30
	arsStageDen         = 35
	arsStageFirstScene  = 40
	arsStageFirstPickup = 45
	arsStageFirstSafe   = 50
	arsStageFirstPuppy  = 55
	arsStageStuffedDog  = 60
	arsStageCrafted     = 65
	arsStageTrade       = 66
	arsStageGoblinsGone = 70
	arsStageSecondPuppy = 75
	arsStageThirdSearch = 80
	arsStageOutlawScene = 85
	arsStageOutlaws     = 90
	arsStageRescue      = 95
	arsStageThirdPickup = 100
	arsStageThirdPuppy  = 105
	arsStageShelter     = 110
	arsStageFinalScene  = 115
	arsStageComplete    = 120

	arsCraftingRequirement = 15
	arsGertrudesCatKey     = "gertrudes_cat"

	arsTaliaNPC          = 16486
	arsChaseNPC          = 16488
	arsChaseSpawnNPC     = 16487
	arsChaseAltNPC       = 16489
	arsGertrudeNPC       = 7284
	arsGertrude2NPC      = 7723
	arsGuardNPC          = 16493
	arsStrayDogNPC       = 16504 // Interact
	arsStrayDogFollowNPC = 16505 // Interact|Dismiss
	arsPicklenoseNPC     = 16523
	arsToetallerNPC      = 16524
	arsOutlaw23NPC       = 16527 // level 23
	arsOutlaw22NPC       = 16528 // level 22

	arsGrainItem         = 1947
	arsFurItem           = 6814
	arsBearFurItem       = 948
	arsGreyWolfFurItem   = 958
	arsFoxFurItem        = 29163
	arsJaguarFurItem     = 29218
	arsNeedleItem        = 1733
	arsThreadItem        = 1734
	arsCostumeNeedleItem = 29920
	arsStuffedDogItem    = 34602

	arsFadeUID              = (161 << 16) | 1
	arsWelcomePlayButtonUID = (378 << 16) | 72

	arsVersionAttr      = "a-ruff-situation:stage-version"
	arsTaliaOfferedAttr = "quest.a_ruff_situation.talia-offered"
	arsInspectedAttr    = "quest.a_ruff_situation.inspected"
	arsDogWaitingAttr   = "quest.a_ruff_situation.dog-waiting"
	arsThirdHuntAttr    = "quest.a_ruff_situation.third-hunt"
	arsGoblinsLeftAttr  = "quest.a_ruff_situation.goblins-left"
	arsOutlawsKilled    = "quest.a_ruff_situation.outlaws-killed"

	arsBitNewspaper = 1 << 0
	arsBitChewedBox = 1 << 1
	arsBitBedding   = 1 << 2
	arsAllInspected = arsBitNewspaper | arsBitChewedBox | arsBitBedding
	arsAllOutlaws   = (1 << 0) | (1 << 1)
)

var (
	arsGertrudeNPCs = map[int]bool{arsGertrudeNPC: true, arsGertrude2NPC: true}
	arsStrayDogNPCs = map[int]bool{
		arsStrayDogNPC: true, arsStrayDogFollowNPC: true, 16529: true, 16530: true,
	}
	arsFurItems = map[int]bool{
		arsFurItem: true, arsBearFurItem: true, arsGreyWolfFurItem: true,
		arsFoxFurItem: true, arsJaguarFurItem: true,
	}
	arsPuppies    = [3]int{34598, 34599, 34600} // stray puppy 1/2/3
	arsDenFlags   = [3]int{15894, 15895, 15896}
	arsOutlawBits = map[int]int{
		arsOutlaw23NPC: 1 << 0,
		arsOutlaw22NPC: 1 << 1,
	}

	arsTaliaTile      = game.Location{X: 3036, Y: 3456}
	arsChaseTile      = game.Location{X: 3037, Y: 3457}
	arsGuardTile      = game.Location{X: 3179, Y: 3425}
	arsBankDogTile    = game.Location{X: 3180, Y: 3425}
	arsDenDogTile     = game.Location{X: 3197, Y: 3414}
	arsCookDogTile    = game.Location{X: 3148, Y: 3456}
	arsGoblinDogTile  = game.Location{X: 3132, Y: 3436}
	arsCampDogTile    = game.Location{X: 3136, Y: 3467}
	arsPicklenoseTile = game.Location{X: 3130, Y: 3437}
	arsToetallerTile  = game.Location{X: 3130, Y: 3435}
	arsOutlawTiles    = map[int]game.Location{
		arsOutlaw23NPC: {X: 3136, Y: 3474},
		arsOutlaw22NPC: {X: 3135, Y: 3475},
	}
)

type arsScene struct {
	player   *game.Player
	name     string
	returnTo game.Location
	actors   map[string]*game.NPC
	area     *game.PrivateArea
}

type arsRoute struct {
	name   string
	path   [][2]int
	index  int
	dog    *game.NPC
	moving bool
}

type arsRecovery struct {
	waitForWelcome bool
	scheduled      bool
}

type aRuffSituation struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	tracked  map[*game.Player]map[string]*game.NPC
	scenes   map[*game.Player]*arsScene
	routes   map[*game.Player]*arsRoute
	actions  map[*game.Player]any // action lock token per player
	recovery map[*game.Player]*arsRecovery
}

// ---- state helpers ----

func (a *aRuffSituation) trackedMap(p *game.Player) map[string]*game.NPC {
	m := a.tracked[p]
	if m == nil {
		m = map[string]*game.NPC{}
		a.tracked[p] = m
	}
	return m
}

func (a *aRuffSituation) spawnTracked(p *game.Player, key string, id int, tile game.Location) *game.NPC {
	m := a.trackedMap(p)
	if npc := m[key]; npc != nil {
		return npc
	}
	npc := p81SpawnOwner(a.api, id, tile, p)
	if npc != nil {
		m[key] = npc
	}
	return npc
}

func (a *aRuffSituation) removeTracked(p *game.Player, key string) {
	m := a.tracked[p]
	if m == nil {
		return
	}
	if npc := m[key]; npc != nil {
		a.api.RemoveNpc(npc)
		delete(m, key)
	}
}

func (a *aRuffSituation) removeAllTracked(p *game.Player) {
	for _, npc := range a.tracked[p] {
		a.api.RemoveNpc(npc)
	}
	delete(a.tracked, p)
}

func arsAtTile(npc *game.NPC, tile game.Location) bool {
	if npc == nil {
		return false
	}
	loc := npc.Location()
	return loc.X == tile.X && loc.Y == tile.Y && loc.Z == 0
}

func (a *aRuffSituation) setStage(p *game.Player, stage int) {
	if a.quest.GetStage(p) == stage {
		return
	}
	a.quest.SetStage(p, stage)
	a.syncNpcs(p)
	a.syncFlags(p)
}

func arsCraftingLevel(p *game.Player) int {
	return p.Skills().MaxLevel(game.SkillCrafting)
}

func arsHasAnyFur(p *game.Player) bool {
	for id := range arsFurItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func arsHasNeedle(p *game.Player) bool {
	return p81Has(p, arsNeedleItem, 1) || p81Has(p, arsCostumeNeedleItem, 1)
}

func arsHasThread(p *game.Player) bool {
	return p81Has(p, arsThreadItem, 1) || p81Has(p, arsCostumeNeedleItem, 1)
}

func arsHasCraftItems(p *game.Player) bool {
	return p81Has(p, arsGrainItem, 1) && arsHasAnyFur(p) &&
		arsHasNeedle(p) && arsHasThread(p)
}

func (a *aRuffSituation) hasFollower(p *game.Player) bool {
	request := map[string]any{"player": p, "pet": nil}
	a.api.EmitCustomEvent("pets:current", request)
	return request["pet"] != nil
}

func arsInspectedMask(p *game.Player) int { return p81Attr(p, arsInspectedAttr) }
func arsDogWaiting(p *game.Player) bool   { return p81Flag(p, arsDogWaitingAttr) }
func arsThirdHunt(p *game.Player) bool    { return p81Flag(p, arsThirdHuntAttr) }

func (a *aRuffSituation) isDogFollowing(p *game.Player) bool {
	return !arsDogWaiting(p) && !a.quest.IsComplete(p)
}

func arsIsQuestPage(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == arsPage {
			return true
		}
	}
	return false
}

// arsSender is the session surface the scenes send
// through (fade mount, camera, varbits).
type arsSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendVarbit(id, value int)
	SendInterfaceRemoval()
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendCameraUnlock(unlock bool)
}

func arsSenderOf(p *game.Player) arsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(arsSender)
	return sender
}

func arsCamera(p *game.Player, move, look *[3]int, motion protocol.CameraMotion) {
	sender := arsSenderOf(p)
	if sender == nil {
		return
	}
	if move != nil {
		sender.SendCameraMoveTo(move[0], move[1], move[2], motion)
	}
	if look != nil {
		sender.SendCameraLookAt(look[0], look[1], look[2], motion)
	}
}

func arsDefaultMotion() protocol.CameraMotion {
	return protocol.CameraMotionRates(232, 100, false)
}

func arsControls(p *game.Player, blocked bool) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(blocked)
	}
	p.GetCombat().SetUntargetable(blocked)
	if sender := arsSenderOf(p); sender != nil {
		v1, v2 := 0, 0
		if blocked {
			v1, v2 = 1, 2
		}
		sender.SendVarbit(12393, v1)
		sender.SendVarbit(6719, v2)
	}
}

func arsFade(p *game.Player, out bool) {
	sender := arsSenderOf(p)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(255), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(50),
	}
	if out {
		args = []protocol.ScriptArg{
			protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
			protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
			protocol.ScriptArgInt(50),
		}
	}
	sender.MountSubInterfaceWithOptions(arsFadeUID, 174, 1, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: 948, Args: args}},
	})
}

func arsFreeze(p *game.Player) {
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewActionDialogue(0, game.DialogueActionFunc(func() {
			game.SendStatementDialogue(p, "", false)
		})).WithSelfAdvancing(true)))
}

// ---- scenes ----

var arsSceneVariants = map[string]string{
	"first":   "cutscene",
	"outlaws": "looking-for-the-third-puppy-cutscene",
	"rescue":  "looking-for-the-third-puppy-after-killing-the-outlaws",
	"shelter": "looking-for-the-third-puppy-back-at-the-shelter",
}

func (a *aRuffSituation) newSceneArea(p *game.Player, scene *arsScene) *game.PrivateArea {
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(3008, 3210, 3392, 3500, 0),
	})
	denied := false
	area.Area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &denied
	}
	area.Area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		return &denied
	}
	prevPostLeave := area.Area.PostLeaveHook
	area.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == p {
			if current := a.scenes[p]; current != nil && current.area == area {
				a.cleanupScene(p, false)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return area
}

func (a *aRuffSituation) spawnSceneActor(scene *arsScene, key string, id, x, y int) *game.NPC {
	if scene == nil {
		return nil
	}
	if npc := scene.actors[key]; npc != nil {
		return npc
	}
	npc := p81SpawnOwner(a.api, id, game.Location{X: x, Y: y}, scene.player)
	if npc != nil {
		scene.actors[key] = npc
		if scene.area != nil {
			scene.area.Enter(npc)
		}
	}
	return npc
}

func (a *aRuffSituation) cleanupScene(p *game.Player, returnPlayer bool) {
	scene := a.scenes[p]
	if scene == nil {
		return
	}
	delete(a.scenes, p)
	a.rt.p81Cancel(scene)
	for _, npc := range scene.actors {
		a.api.RemoveNpc(npc)
	}
	arsControls(p, false)
	if sender := arsSenderOf(p); sender != nil {
		sender.SendCameraUnlock(false)
		sender.SendCameraReset()
		sender.CloseSubInterface(arsFadeUID)
	}
	if scene.area != nil && returnPlayer {
		if p.Area() == scene.area.Area {
			scene.area.Leave(p, false)
			p81Move(p, scene.returnTo)
		}
	}
}

func (a *aRuffSituation) playScene(p *game.Player, anchor string) {
	scene := a.scenes[p]
	if scene == nil {
		return
	}
	a.rt.startTranscriptSelect(p, arsStrayDogNPC, arsPage, arsSceneVariants[scene.name], nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if anchor == "" {
				return steps
			}
			for i, step := range steps {
				if step.ID == anchor {
					return steps[i+1:]
				}
			}
			return steps
		})
}

func (a *aRuffSituation) beginScene(p *game.Player, name string) {
	if a.scenes[p] != nil {
		return
	}
	if name == "shelter" && !arsHasAllPuppies(p) {
		a.rt.startTranscript(p, arsStrayDogNPC, arsPage,
			"looking-for-the-third-puppy-talking-to-the-stray-dog-with-the-puppies", nil)
		return
	}
	delete(a.routes, p)
	a.removeTracked(p, "dog")
	returnTo := game.Location{X: 3041, Y: 3458}
	stage := arsStageShelter
	switch name {
	case "first":
		returnTo = game.Location{X: 3148, Y: 3455}
		stage = arsStageFirstScene
	case "outlaws":
		returnTo = game.Location{X: 3136, Y: 3469}
		stage = arsStageOutlawScene
	case "rescue":
		returnTo = game.Location{X: 3136, Y: 3475}
		stage = arsStageRescue
	}
	scene := &arsScene{
		player: p, name: name, returnTo: returnTo,
		actors: map[string]*game.NPC{},
	}
	a.scenes[p] = scene
	a.setStage(p, stage)
	arsControls(p, true)
	arsFreeze(p)
	if name != "rescue" {
		arsFade(p, true)
	}
	place := func() {
		scene.area = a.newSceneArea(p, scene)
		scene.area.Enter(p)
		p81Move(p, returnTo)
		switch name {
		case "first":
			a.spawnSceneActor(scene, "dog", 16530, 3148, 3456)
			a.spawnSceneActor(scene, "goblin", 16534, 3136, 3449)
			a.spawnSceneActor(scene, "puppy", 16531, 3136, 3450)
		case "outlaws":
			p81Move(p, game.Location{X: 3136, Y: 3464})
			a.spawnSceneActor(scene, "dog", 16530, 3136, 3465)
			a.spawnSceneActor(scene, "puppy", 16533, 3137, 3476)
			a.spawnSceneActor(scene, "outlaw-one", 16535, 3134, 3475)
			a.spawnSceneActor(scene, "outlaw-two", 16536, 3134, 3477)
		case "rescue":
			a.spawnSceneActor(scene, "dog", 16530, 3136, 3477)
			a.spawnSceneActor(scene, "puppy", 16533, 3137, 3476)
		default: // shelter
			a.setStage(p, arsStageFinalScene)
			a.spawnSceneActor(scene, "dog", 16530, 3043, 3457)
			a.spawnSceneActor(scene, "talia", 16537, 3038, 3458)
			a.spawnSceneActor(scene, "chase", 16538, 3037, 3458)
		}
		loc := p.Location()
		for _, npc := range scene.actors {
			npc.SetPositionToFace(&loc)
		}
	}
	setCamera := func() {
		if sender := arsSenderOf(p); sender != nil {
			sender.SendCameraUnlock(false)
		}
		switch name {
		case "first":
			arsCamera(p, &[3]int{3152, 3451, 400}, &[3]int{3148, 3456, 250}, arsDefaultMotion())
		case "outlaws":
			arsCamera(p, &[3]int{3132, 3470, 600}, &[3]int{3137, 3476, 600}, arsDefaultMotion())
		case "rescue":
			arsCamera(p, &[3]int{3131, 3476, 500}, &[3]int{3137, 3476, 600}, arsDefaultMotion())
		case "shelter":
			arsCamera(p, &[3]int{3044, 3461, 500}, &[3]int{3038, 3458, 350}, arsDefaultMotion())
		}
	}
	if name == "rescue" {
		place()
		setCamera()
		a.rt.p81Later(scene, 1, func() { a.playScene(p, "") })
		return
	}
	a.rt.p81Later(scene, 2, place)
	a.rt.p81Later(scene, 3, setCamera)
	a.rt.p81Later(scene, 4, func() { arsFade(p, false) })
	playAt := 6
	if name == "shelter" {
		playAt = 7
	}
	a.rt.p81Later(scene, playAt, func() { a.playScene(p, "") })
}

func (a *aRuffSituation) pauseScene(p *game.Player, stepID string, ticks int) {
	scene := a.scenes[p]
	if scene == nil {
		return
	}
	arsFreeze(p)
	a.rt.p81Later(scene, ticks, func() { a.playScene(p, stepID) })
}

func (a *aRuffSituation) leaveScene(p *game.Player, resetDelay int, callback func()) {
	scene := a.scenes[p]
	if scene == nil {
		if callback != nil {
			callback()
		}
		return
	}
	arsFreeze(p)
	arsFade(p, true)
	a.rt.p81Later(scene, resetDelay, func() {
		area := scene.area
		scene.area = nil
		if area != nil {
			area.Leave(p, false)
			p81Move(p, scene.returnTo)
		}
		if sender := arsSenderOf(p); sender != nil {
			sender.SendCameraUnlock(false)
			sender.SendCameraReset()
		}
	})
	a.rt.p81Later(scene, resetDelay+2, func() {
		a.cleanupScene(p, true)
		a.syncNpcs(p)
		arsFade(p, false)
		if callback != nil {
			callback()
		}
	})
}

func arsHasAllPuppies(p *game.Player) bool {
	for _, id := range arsPuppies {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (a *aRuffSituation) givePuppy(p *game.Player, index int) bool {
	if p81Has(p, arsPuppies[index], 1) {
		return true
	}
	if p81FreeSlots(p) == 0 {
		if scene := a.scenes[p]; scene != nil {
			name := scene.name
			a.cleanupScene(p, true)
			if name == "first" {
				a.setStage(p, arsStageFirstScene)
			} else {
				a.setStage(p, arsStageRescue)
			}
		}
		a.syncNpcs(p)
		p.SendMessage("You don't have room to take the stray puppy right now.")
		return false
	}
	p81Give(p, arsPuppies[index], 1)
	if sender := arsSenderOf(p); sender != nil {
		sender.SendVarbit(arsDenFlags[index], 0)
	}
	a.removeTracked(p, "den-puppy-"+itoa(index))
	a.removeTracked(p, "goblin-puppy")
	if scene := a.scenes[p]; scene != nil {
		if npc := scene.actors["puppy"]; npc != nil {
			a.api.RemoveNpc(npc)
			delete(scene.actors, "puppy")
		}
	}
	return true
}

func (a *aRuffSituation) pickupAfterPause(p *game.Player, stepID string, index int, after func()) {
	scene := a.scenes[p]
	var key any = scene
	if scene == nil {
		key = &struct{}{}
	}
	if a.actions[p] != nil {
		return
	}
	a.actions[p] = key
	arsFreeze(p)
	a.rt.p81Later(key, 1, func() {
		p.PerformAnimation(827, 0)
		var puppy *game.NPC
		if scene != nil {
			puppy = scene.actors["puppy"]
		}
		if puppy == nil {
			puppy = a.trackedMap(p)["goblin-puppy"]
		}
		if puppy != nil {
			puppy.ForceChat([]string{"Yip yip!", "Yop yop!", "Yap yap!"}[index])
		}
	})
	a.rt.p81Later(key, 2, func() {
		delete(a.actions, p)
		if !a.givePuppy(p, index) {
			return
		}
		after()
	})
	_ = stepID
}

// ---- flags, migration, routes ----

func (a *aRuffSituation) syncFlags(p *game.Player) {
	stage := a.quest.GetStage(p)
	mask := arsInspectedMask(p)
	sender := arsSenderOf(p)
	if sender == nil {
		return
	}
	bit := func(b int) int {
		if mask&b != 0 {
			return 1
		}
		return 0
	}
	flag := func(cond bool) int {
		if cond {
			return 1
		}
		return 0
	}
	sender.SendVarbit(15890, bit(arsBitBedding))
	sender.SendVarbit(15891, bit(arsBitNewspaper))
	sender.SendVarbit(15893, bit(arsBitChewedBox))
	sender.SendVarbit(15899, flag(stage > 0 && stage < arsStageComplete))
	sender.SendVarbit(15897, flag(stage >= arsStageFirstSafe && stage < arsStageTrade && !arsDogWaiting(p)))
	sender.SendVarbit(15898, flag(arsDogWaiting(p)))
	earned := [3]int{arsStageFirstSafe, arsStageSecondPuppy, arsStageThirdPuppy}
	for i, threshold := range earned {
		sender.SendVarbit(arsDenFlags[i],
			flag(stage >= threshold && stage < arsStageShelter && !p81Has(p, arsPuppies[i], 1)))
	}
}

func (a *aRuffSituation) syncPuppies(p *game.Player, stage int) {
	thresholds := [3]int{arsStageFirstSafe, arsStageSecondPuppy, arsStageThirdPuppy}
	for i, threshold := range thresholds {
		key := "den-puppy-" + itoa(i)
		if stage >= threshold && stage < arsStageShelter && !p81Has(p, arsPuppies[i], 1) {
			a.spawnTracked(p, key, 16515+i, game.Location{X: 3196 + i, Y: 3414})
		} else {
			a.removeTracked(p, key)
		}
	}
	if stage >= arsStageFirstSafe && stage <= arsStageGoblinsGone {
		a.spawnTracked(p, "goblin-puppy", 16516, game.Location{X: 3131, Y: 3435})
	} else {
		a.removeTracked(p, "goblin-puppy")
	}
}

func (a *aRuffSituation) handleStageChanged(payload any) {
	if event, ok := payload.(*game.QuestStageChangedEvent); ok && event != nil &&
		event.Key == "a_ruff_situation" && event.Player != nil {
		event.Player.SetAttribute(arsVersionAttr, 1)
	}
}

func (a *aRuffSituation) migrateStage(p *game.Player) {
	previous := a.quest.GetStage(p)
	migrated := []int{0, 10, 15, 25, 35, 55, 60, 75, 90, 105, 120}
	if p81Attr(p, arsVersionAttr) != 1 && previous > 0 && previous <= 10 {
		a.quest.SetStage(p, migrated[previous])
	}
	p.SetAttribute(arsVersionAttr, 1)
	// A disconnect during placement must not require
	// puppies already removed from inventory.
	if a.quest.GetStage(p) == arsStageTrade && !p81Has(p, arsStuffedDogItem, 1) {
		p.SetAttribute(arsGoblinsLeftAttr, true)
		a.quest.SetStage(p, arsStageGoblinsGone)
	}
	if a.quest.GetStage(p) == arsStageFinalScene {
		for _, id := range arsPuppies {
			if !p81Has(p, id, 1) && p81FreeSlots(p) > 0 {
				p81Give(p, id, 1)
			}
		}
		a.quest.SetStage(p, arsStageThirdPuppy)
	}
}

func (a *aRuffSituation) beginRoute(p *game.Player, name string) {
	if a.scenes[p] != nil || a.routes[p] != nil {
		return
	}
	path := arsRoutes[name]
	if len(path) == 0 {
		return
	}
	dog := a.trackedMap(p)["dog"]
	if dog == nil {
		return
	}
	dog.SetFollowing(nil)
	dog.SetMovementSteps(2)
	a.routes[p] = &arsRoute{name: name, path: path, dog: dog}
}

// processRoute is DogQuestArea.process (area 3010-3210,
// 3392-3500): the dog walks the recorded route while the
// player stays within 10 tiles.
func (a *aRuffSituation) processRoute(actor game.AreaActor) {
	if actor == nil {
		return
	}
	p := actor.AsPlayer()
	if p == nil || a.scenes[p] != nil {
		return
	}
	route := a.routes[p]
	if route == nil {
		return
	}
	// shortcut (upstream's own): the route records pauses
	// but not the script's exact follow-distance
	// threshold.
	if !route.dog.Location().IsWithinDistance(p.Location(), 10) {
		return
	}
	if route.moving {
		tile := game.Location{X: route.path[route.index][0], Y: route.path[route.index][1]}
		if !arsAtTile(route.dog, tile) {
			return
		}
		route.index++
	}
	if route.index >= len(route.path) {
		delete(a.routes, p)
		if route.name == "den" {
			a.setStage(p, arsStageDog)
		} else if route.name == "cook" {
			a.beginScene(p, "first")
		} else {
			a.beginScene(p, "outlaws")
		}
		return
	}
	next := route.path[route.index]
	if queue := route.dog.MovementQueue(); queue != nil {
		queue.AddSteps(game.Location{X: next[0], Y: next[1]})
	}
	route.moving = true
}

// ---- dialogue line effects ----

func (a *aRuffSituation) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !arsIsQuestPage(event.Pages) {
		return
	}
	p, text := event.Player, event.Text
	scene := a.scenes[p]
	metadata, hasMetadata := arsDialogueMetadata[text]
	if hasMetadata {
		expression := metadata.expression
		event.Expression = &expression
		if metadata.head != 0 {
			head := metadata.head
			event.SpeakerID = &head
		}
		if metadata.side != "" {
			event.Side = metadata.side
			event.HasSide = true
		}
	}
	speaker := event.Step.Speaker
	if text == "..." && speaker == "Picklenose" {
		head := 16521
		event.SpeakerID = &head
	}
	if text == "..." && speaker == "Toetaller" {
		head := 16522
		event.SpeakerID = &head
	}
	if speaker == "Stray puppy" || (scene != nil && !hasMetadata &&
		(speaker == "Picklenose" || speaker == "Stray dog" || speaker == "Stray Dog")) {
		event.Skip = true
		return
	}
	advance := func(stage int, after func()) {
		event.Before = func() { a.setStage(p, stage) }
		if after != nil {
			event.After = after
		}
	}
	if text == "Gertrude." && a.quest.GetStage(p) == arsStageAccepted {
		advance(arsStageStarted, nil)
	}
	if strings.HasPrefix(text, "Well, it would be nice for someone to do something about those mangy stray dogs") {
		advance(arsStageGertrude, nil)
	}
	if text == "Of course I can! Where did you want to go, girl?" {
		advance(arsStageLeading, nil)
	}
	if text == "You'd better be quick! She's already on the move." {
		event.After = func() { a.beginRoute(p, "den") }
	}
	if text == "What's wrong? Have you caught their scent?" {
		advance(arsStageDen, func() { a.beginRoute(p, "cook") })
	}
	if text == "... Then a needle and thread to put it together..." {
		advance(arsStageStuffedDog, nil)
	}
	if scene != nil && scene.name == "first" && text == "Bark bark." {
		event.Before = func() {
			arsCamera(p, &[3]int{3152, 3454, 400}, &[3]int{3145, 3456, 380},
				protocol.CameraMotionRates(3, 30, false))
		}
	}
	if scene != nil && scene.name == "outlaws" && text == "Look what we got 'ere." {
		event.Before = func() {
			arsCamera(p, &[3]int{3128, 3476, 400}, nil,
				protocol.CameraMotionCycles(210, protocol.CameraEasingEaseInOutSine, false, true, false))
		}
	}
	if scene != nil && scene.name == "outlaws" && text == "You'll 'av to take 'em from us." {
		event.After = func() {
			a.cleanupScene(p, true)
			a.setStage(p, arsStageOutlaws)
		}
	}
	if scene != nil && scene.name == "shelter" &&
		text == "Wonderful, you will all be happy and safe here!" {
		event.After = func() {
			arsCamera(p, &[3]int{3034, 3450, 400}, &[3]int{3039, 3458, 350}, arsDefaultMotion())
		}
	}
	if text == "You seem enthusiastic enough. Let's head out." {
		event.After = func() { a.beginScene(p, "shelter") }
	}
	if scene != nil && scene.name == "shelter" && text == "Business is business." {
		event.After = func() {
			a.quest.Complete(p, CompleteOptions{})
			active := a.scenes[p]
			var key any = active
			if active == nil {
				key = &struct{}{}
			}
			a.rt.p81Later(key, 2, func() {
				a.cleanupScene(p, true)
				a.syncNpcs(p)
				a.syncFlags(p)
			})
		}
	}
}

func (a *aRuffSituation) pickupPuppy(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	stage := a.quest.GetStage(p)
	m := a.trackedMap(p)
	if npc != nil && m["goblin-puppy"] == npc && stage == arsStageGoblinsGone {
		if a.givePuppy(p, 1) {
			a.setStage(p, arsStageSecondPuppy)
			a.syncNpcs(p)
		}
		return true
	}
	for i := 0; i < 3; i++ {
		if npc != nil && m["den-puppy-"+itoa(i)] == npc {
			if a.givePuppy(p, i) {
				a.syncFlags(p)
			}
			return true
		}
	}
	return false
}

func (a *aRuffSituation) puppyItemAction(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil {
		return
	}
	index := -1
	for i, id := range arsPuppies {
		if id == event.ItemID {
			index = i
		}
	}
	if index < 0 || !p81Has(event.Player, event.ItemID, 1) {
		return
	}
	event.Handled = true
	p81Delete(event.Player, event.ItemID, 1)
	event.Player.SendMessage("The stray puppy runs back to its den.")
	a.syncFlags(event.Player)
	a.syncPuppies(event.Player, a.quest.GetStage(event.Player))
}

// ---- NPC spawns ----

func arsDogTileFor(p *game.Player, stage int) (game.Location, bool) {
	switch {
	case arsDogWaiting(p):
		return arsDenDogTile, true
	case stage == arsStageGertrude || stage == arsStageLeading:
		return arsBankDogTile, true
	case stage == arsStageFirstScene:
		return arsCookDogTile, true
	case stage == arsStageRescue || stage == arsStageOutlawScene:
		return arsCampDogTile, true
	case stage == arsStageDog || stage == arsStageInspected || stage == arsStageDen:
		return arsDenDogTile, true
	case stage >= arsStageFirstSafe && stage <= arsStageSecondPuppy:
		return arsGoblinDogTile, true
	case stage == arsStageThirdSearch:
		return arsGoblinDogTile, true
	case stage > arsStageThirdSearch && stage <= arsStageThirdPuppy:
		return arsCampDogTile, true
	}
	return game.Location{}, false
}

func (a *aRuffSituation) syncDog(p *game.Player, stage int) {
	if a.scenes[p] != nil {
		return
	}
	tile, ok := arsDogTileFor(p, stage)
	existing := a.trackedMap(p)["dog"]
	if !ok {
		a.removeTracked(p, "dog")
		return
	}
	if a.routes[p] != nil && existing != nil {
		return
	}
	follows := !arsDogWaiting(p) && stage >= arsStageFirstPuppy && stage < arsStageTrade
	wanted := arsStrayDogNPC
	if follows {
		wanted = arsStrayDogFollowNPC
	}
	if existing == nil || existing.ID != wanted {
		a.removeTracked(p, "dog")
		a.spawnTracked(p, "dog", wanted, tile)
	}
	dog := a.trackedMap(p)["dog"]
	if dog != nil {
		if follows {
			dog.SetFollowing(p)
			dog.SetMobileInteraction(p)
		} else {
			dog.SetFollowing(nil)
		}
	}
}

func arsOutlawsKilledMask(p *game.Player) int { return p81Attr(p, arsOutlawsKilled) }

func (a *aRuffSituation) syncOutlaws(p *game.Player, stage int) {
	if stage != arsStageOutlaws {
		a.removeTracked(p, "outlaw-23")
		a.removeTracked(p, "outlaw-22")
		return
	}
	mask := arsOutlawsKilledMask(p)
	for npcID, bit := range arsOutlawBits {
		key := "outlaw-22"
		if npcID == arsOutlaw23NPC {
			key = "outlaw-23"
		}
		if mask&bit != 0 {
			a.removeTracked(p, key)
			continue
		}
		a.spawnTracked(p, key, npcID, arsOutlawTiles[npcID])
	}
}

func (a *aRuffSituation) syncGoblins(p *game.Player, stage int) {
	wanted := stage >= arsStageFirstPuppy && stage < arsStageSecondPuppy &&
		!p81Flag(p, arsGoblinsLeftAttr)
	if !wanted {
		a.removeTracked(p, "picklenose")
		a.removeTracked(p, "toetaller")
		return
	}
	a.spawnTracked(p, "picklenose", arsPicklenoseNPC, arsPicklenoseTile)
	a.spawnTracked(p, "toetaller", arsToetallerNPC, arsToetallerTile)
}

func (a *aRuffSituation) syncNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	a.spawnTracked(p, "talia", arsTaliaNPC, arsTaliaTile)
	a.spawnTracked(p, "chase", arsChaseSpawnNPC, arsChaseTile)
	stage := a.quest.GetStage(p)
	if stage < arsStageStarted || stage > arsStageGertrude {
		// The canonical Varrock Gertrude supplies the
		// stage 10-15 interaction.
		a.removeTracked(p, "gertrude")
	}
	if stage >= arsStageGertrude && stage < arsStageComplete {
		a.spawnTracked(p, "guard", arsGuardNPC, arsGuardTile)
	} else {
		a.removeTracked(p, "guard")
	}
	a.syncDog(p, stage)
	a.syncGoblins(p, stage)
	a.syncOutlaws(p, stage)
	a.syncPuppies(p, stage)
}

// ---- Talk-to handlers ----

func (a *aRuffSituation) talkTalia(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != arsTaliaNPC {
		return false
	}
	p := event.Player
	event.Handled = true
	if a.quest.IsComplete(p) {
		a.rt.startTranscript(p, event.NpcID, arsPage, "post-quest-dialogue", event.NPC)
		return true
	}
	switch stage := a.quest.GetStage(p); {
	case stage == 0:
		variant := "starting-off-talking-to-talia"
		if p81Flag(p, arsTaliaOfferedAttr) {
			variant = "starting-off-talking-to-talia-again"
		}
		a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
	case stage == arsStageAccepted || stage == arsStageStarted:
		a.rt.startTranscript(p, event.NpcID, arsPage,
			"starting-off-talking-to-talia-after-starting-the-quest", event.NPC)
	case stage == arsStageGertrude:
		a.rt.startTranscript(p, event.NpcID, arsPage, "gertrude-talking-to-talia-again", event.NPC)
	case stage == arsStageSecondPuppy:
		a.rt.startTranscript(p, event.NpcID, arsPage,
			"back-to-the-goblins-with-the-stuffed-dog-talking-to-talia-again-with-two-puppies", event.NPC)
	case stage >= arsStageThirdPuppy:
		a.beginScene(p, "shelter")
	default:
		a.rt.startTranscript(p, event.NpcID, arsPage, "cutscene-talking-to-talia-again", event.NPC)
	}
	return true
}

func (a *aRuffSituation) talkChase(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.NpcID != arsChaseNPC && event.NpcID != arsChaseSpawnNPC && event.NpcID != arsChaseAltNPC {
		return false
	}
	p := event.Player
	if a.quest.IsComplete(p) {
		// Puppies submodule gap (see header): the
		// adoption interface is not ported, so fall
		// through.
		return false
	}
	event.Handled = true
	variant := "starting-off-talking-to-chase-after-starting-the-quest"
	if a.quest.GetStage(p) == 0 {
		variant = "starting-off-talking-to-chase"
	}
	a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
	return true
}

func (a *aRuffSituation) talkGertrude(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !arsGertrudeNPCs[event.NpcID] {
		return false
	}
	p := event.Player
	if tailStage := k132aQuestStage(a.rt, p, "a_tail_of_two_cats"); tailStage == 3 || tailStage == 4 {
		return false
	}
	if catStage := k132aQuestStage(a.rt, p, arsGertrudesCatKey); catStage > 0 && catStage < 6 {
		return false
	}
	stage := a.quest.GetStage(p)
	if stage != arsStageStarted && stage != arsStageGertrude {
		return false
	}
	event.Handled = true
	variant := "gertrude-talking-to-gertrude-again"
	if stage == arsStageStarted {
		variant = "gertrude"
	}
	a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
	return true
}

func (a *aRuffSituation) talkQuestGuard(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != arsGuardNPC ||
		a.quest.IsComplete(event.Player) {
		return false
	}
	p := event.Player
	switch stage := a.quest.GetStage(p); {
	case stage == arsStageGertrude:
		event.Handled = true
		a.rt.startTranscript(p, event.NpcID, arsPage,
			"stray-dog-talking-to-the-guard-or-interacting-with-the-stray-dog", event.NPC)
	case stage == arsStageDog || stage == arsStageDen:
		event.Handled = true
		a.rt.startTranscript(p, event.NpcID, arsPage,
			"at-the-dog-s-house-talking-to-the-guard", event.NPC)
	case stage >= arsStageFirstPuppy && stage <= arsStageSecondPuppy:
		event.Handled = true
		variant := "cutscene-talking-to-the-guard-again"
		if arsDogWaiting(p) {
			variant = "back-to-the-goblins-with-the-stuffed-dog-talking-to-the-guard-while-the-stray-dog-is-with-the-goblins"
		}
		a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
	default:
		return false
	}
	return true
}

func (a *aRuffSituation) talkGoblins(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.NpcID != arsPicklenoseNPC && event.NpcID != arsToetallerNPC {
		return false
	}
	p := event.Player
	stage := a.quest.GetStage(p)
	switch {
	case stage == arsStageFirstPuppy:
		event.Handled = true
		a.rt.startTranscript(p, event.NpcID, arsPage, "goblins", event.NPC)
	case stage >= arsStageStuffedDog && stage <= arsStageTrade:
		event.Handled = true
		variant := "back-to-the-goblins-with-the-stuffed-dog-talking-to-the-goblins-with-the-stray-dog"
		if !p81Has(p, arsStuffedDogItem, 1) {
			variant = "goblins-talking-to-the-goblins-again-or-trying-to-pick-up-the-stray-puppy-without-the-stuffed-dog"
		} else if arsDogWaiting(p) {
			variant = "back-to-the-goblins-with-the-stuffed-dog-talking-to-the-goblins-without-the-stray-dog"
		}
		a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
	default:
		return false
	}
	return true
}

func (a *aRuffSituation) interactStrayDog(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !arsStrayDogNPCs[event.NpcID] ||
		a.quest.IsComplete(event.Player) {
		return false
	}
	p := event.Player
	stage := a.quest.GetStage(p)
	if stage < arsStageGertrude {
		return false
	}
	play := func(variant string) bool {
		event.Handled = true
		a.rt.startTranscript(p, event.NpcID, arsPage, variant, event.NPC)
		return true
	}
	if arsDogWaiting(p) && stage >= arsStageDog {
		p.SetAttribute(arsDogWaitingAttr, false)
		a.syncDog(p, stage)
		return play("cutscene-returning-to-the-dog-after-leaving-her")
	}
	switch {
	case stage == arsStageGertrude:
		return play("stray-dog-talking-to-the-guard-or-interacting-with-the-stray-dog")
	case stage == arsStageDog:
		return play("at-the-dog-s-house-interacting-with-the-dog")
	case stage == arsStageInspected:
		// Closing the post-inspection conversation
		// leaves the saved stage here; the dog
		// interaction is the only way back to its final
		// line, which starts the Cooks' Guild route.
		return play("at-the-dog-s-house-after-inspecting-all-three-objects")
	case stage == arsStageDen:
		event.Handled = true
		a.beginRoute(p, "cook")
		return true
	case stage == arsStageFirstScene || stage == arsStageRescue:
		event.Handled = true
		if stage == arsStageFirstScene {
			a.beginScene(p, "first")
		} else {
			a.beginScene(p, "rescue")
		}
		return true
	case stage == arsStageFirstSafe || stage == arsStageFirstPuppy:
		return play("cutscene-after-the-cutscene")
	case stage >= arsStageStuffedDog && stage <= arsStageTrade:
		if arsThirdHunt(p) {
			return play("looking-for-the-third-puppy-cutscene")
		}
		return play("cutscene-interacting-with-the-stray-dog")
	case stage == arsStageSecondPuppy:
		if arsThirdHunt(p) {
			return play("looking-for-the-third-puppy-cutscene")
		}
		return play("looking-for-the-third-puppy")
	case stage == arsStageOutlaws:
		return play("looking-for-the-third-puppy-periodically-while-fighting")
	case stage == arsStageThirdPuppy:
		return play("looking-for-the-third-puppy-talking-to-the-stray-dog-with-the-puppies")
	}
	return false
}

func (a *aRuffSituation) dismissStrayDog(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !arsStrayDogNPCs[event.NpcID] ||
		a.quest.IsComplete(event.Player) {
		return false
	}
	p := event.Player
	stage := a.quest.GetStage(p)
	if stage < arsStageDog {
		return false
	}
	event.Handled = true
	p.SetAttribute(arsDogWaitingAttr, true)
	a.syncDog(p, stage)
	a.rt.startTranscript(p, event.NpcID, arsPage, "cutscene-dismissing-the-stray-dog", event.NPC)
	return true
}

// ---- den objects ----

func (a *aRuffSituation) inspectDenObject(event *plugins.ObjectInteractionEvent, bit int) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if a.quest.GetStage(p) != arsStageDog || a.actions[p] != nil {
		return false
	}
	event.Handled = true
	descriptions := map[int]struct {
		first, second string
		ticks, flag   int
	}{
		arsBitNewspaper: {"You inspect the scraps on the floor...",
			"They've been ripped up by something with small teeth.", 4, 15891},
		arsBitChewedBox: {"You inspect the crate...",
			"You notice some chew marks on the corner.", 2, 15893},
		arsBitBedding: {"You inspect the bed...",
			"You notice a large indentation and three smaller ones.", 2, 15890},
	}
	desc := descriptions[bit]
	key := &struct{}{}
	a.actions[p] = key
	game.SendStatementDialogue(p, desc.first, false)
	a.rt.p81Later(key, desc.ticks, func() {
		delete(a.actions, p)
		mask := arsInspectedMask(p) | bit
		p.SetAttribute(arsInspectedAttr, mask)
		if sender := arsSenderOf(p); sender != nil {
			sender.SendVarbit(desc.flag, 1)
		}
		chain := game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, desc.second)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				if mask == arsAllInspected {
					a.setStage(p, arsStageInspected)
					a.rt.startTranscript(p, arsStrayDogNPC, arsPage,
						"at-the-dog-s-house-after-inspecting-all-three-objects", nil)
				} else if sender := arsSenderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
			})))
		p.GetDialogueManager().StartDialogues(chain)
	})
	return true
}

// ---- transcript conditions ----

func (a *aRuffSituation) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == arsPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "L94gv4": // requirements not met
		return p81Answer(arsCraftingLevel(p) < arsCraftingRequirement)
	case "HETyUu": // requirements met
		return p81Answer(arsCraftingLevel(p) >= arsCraftingRequirement)
	case "8Dawwp", "K0h0go": // Gertrude's Cat not done
		return p81Answer(!k132aQuestComplete(a.rt, p, arsGertrudesCatKey))
	case "Kxe_wx", "uj8cWF": // Gertrude's Cat done
		return p81Answer(k132aQuestComplete(a.rt, p, arsGertrudesCatKey))
	case "nBi_OT", "yApHLl", "7ZjmSz", "2DRYza": // no space
		return p81Answer(p81FreeSlots(p) == 0)
	case "XjUT9d": // has space (spaniel)
		return p81Answer(p81FreeSlots(p) > 0)
	case "HB4vku": // no follower
		return p81Answer(!a.hasFollower(p))
	case "LSUSeA": // has follower
		return p81Answer(a.hasFollower(p))
	case "LCq_B6": // dog following
		return p81Answer(a.isDogFollowing(p))
	case "8YcOp_": // dog not following
		return p81Answer(!a.isDogFollowing(p))
	case "TmJIzl":
		return p81Answer(p81Has(p, arsGrainItem, 1))
	case "t9Ur6J":
		return p81Answer(!p81Has(p, arsGrainItem, 1))
	case "rVWHFC":
		return p81Answer(arsHasAnyFur(p))
	case "1IDQ_T":
		return p81Answer(!arsHasAnyFur(p))
	case "sV_vTi":
		return p81Answer(arsHasNeedle(p))
	case "h8Xi6t":
		return p81Answer(!arsHasNeedle(p))
	case "zopo9g":
		return p81Answer(arsHasThread(p))
	case "JRfGJi":
		return p81Answer(!arsHasThread(p))
	case "tSYWmu": // missing craft items
		return p81Answer(!arsHasCraftItems(p))
	case "o7fqus": // has craft items
		return p81Answer(arsHasCraftItems(p))
	case "38Af3Z": // missing puppies
		return p81Answer(!arsHasAllPuppies(p))
	case "w58Zw0": // has puppies
		return p81Answer(arsHasAllPuppies(p))
	}
	return nil
}

// ---- dialogue events ----

func (a *aRuffSituation) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != arsStartHook || event.NPCID != arsTaliaNPC {
		return
	}
	p := event.Player
	if a.quest.GetStage(p) != 0 || arsCraftingLevel(p) < arsCraftingRequirement {
		return
	}
	a.setStage(p, arsStageAccepted)
	p.SetAttribute(arsVersionAttr, 1)
	if sender := arsSenderOf(p); sender != nil {
		sender.SendVarbit(15899, 1)
	}
}

func (a *aRuffSituation) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != arsTaliaNPC || event.Option != "No." {
		return
	}
	if a.quest.GetStage(event.Player) != 0 {
		return
	}
	event.Player.SetAttribute(arsTaliaOfferedAttr, true)
}

func (a *aRuffSituation) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !arsIsQuestPage(event.Pages) {
		return
	}
	p, stepID := event.Player, event.StepID
	scene := a.scenes[p]
	if event.Kind == "message" {
		event.Box = statementBox()
	}
	actor := func(key string) *game.NPC {
		if scene == nil {
			return nil
		}
		return scene.actors[key]
	}
	walkActor := func(key string, x, y int) {
		if npc := actor(key); npc != nil && npc.MovementQueue() != nil {
			npc.MovementQueue().AddSteps(game.Location{X: x, Y: y})
		}
	}
	switch stepID {
	case "FcFo5X": // puppy appears
		event.Handled = true
		if puppy := actor("puppy"); puppy != nil {
			puppy.ForceChat("Yelp!")
		}
		a.pauseScene(p, stepID, 6)
	case "0JYuUr": // puppy approaches
		event.Handled = true
		walkActor("puppy", 3147, 3456)
		walkActor("goblin", 3144, 3456)
		if scene != nil {
			a.rt.p81Later(scene, 3, func() {
				if goblin := actor("goblin"); goblin != nil {
					goblin.ForceChat("Get back 'ere!")
				}
			})
		}
		a.pauseScene(p, stepID, 13)
	case "9rWUTo": // goblin runs
		event.Handled = true
		walkActor("goblin", 3135, 3440)
		a.pauseScene(p, stepID, 2)
	case "sZmmAX": // first puppy pickup
		event.Handled = true
		a.pickupAfterPause(p, stepID, 0, func() {
			a.setStage(p, arsStageFirstPickup)
			a.setStage(p, arsStageFirstSafe)
			a.leaveScene(p, 4, func() {
				a.rt.startTranscript(p, arsStrayDogNPC, arsPage, "cutscene-after-the-cutscene", nil)
			})
		})
	case "dsJOoa": // give stuffed dog
		if !p81Has(p, arsStuffedDogItem, 1) {
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, arsStuffedDogItem, 1)
		a.setStage(p, arsStageTrade)
		event.Box = &game.NpcDialogueBox{Items: []int{arsStuffedDogItem}}
	case "AsGBaf": // goblins leave
		event.Handled = true
		arsControls(p, true)
		arsFade(p, true)
		key := &struct{}{}
		a.actions[p] = key
		arsFreeze(p)
		npcID := event.NPCID
		a.rt.p81Later(key, 4, func() {
			p.SetAttribute(arsGoblinsLeftAttr, true)
			a.setStage(p, arsStageGoblinsGone)
			arsFade(p, false)
		})
		a.rt.p81Later(key, 6, func() {
			delete(a.actions, p)
			arsControls(p, false)
			if sender := arsSenderOf(p); sender != nil {
				sender.CloseSubInterface(arsFadeUID)
			}
			a.rt.startTranscriptSelect(p, npcID, arsPage,
				"back-to-the-goblins-with-the-stuffed-dog-talking-to-the-goblins-with-the-stray-dog", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					for i, step := range steps {
						if step.ID == stepID {
							return steps[i+1:]
						}
					}
					return steps
				})
		})
	case "9aHrpW": // second puppy pickup
		event.Handled = true
		a.pickupAfterPause(p, stepID, 1, func() {
			a.setStage(p, arsStageSecondPuppy)
			if sender := arsSenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
		})
	case "WaE4-O", "VHbybd": // outlaws approach / continue
		event.Handled = true
		move := [3]int{3129, 3476, 450}
		cycles := 60
		if stepID == "VHbybd" {
			move = [3]int{3131, 3476, 500}
			cycles = 90
		}
		arsCamera(p, &move, nil, protocol.CameraMotionCycles(
			cycles, protocol.CameraEasingEaseOutCubic, false, true, false))
		a.pauseScene(p, stepID, 1)
	case "SwYquA": // run in
		event.Handled = true
		if scene != nil {
			a.rt.p81Later(scene, 1, func() {
				arsCamera(p, &[3]int{3130, 3481, 700}, nil, protocol.CameraMotionCycles(
					90, protocol.CameraEasingEaseOutCubic, false, true, false))
				arsCamera(p, nil, &[3]int{3136, 3469, 300}, protocol.CameraMotionCycles(
					150, protocol.CameraEasingEaseOutCubic, false, false, false))
				if queue := p.MovementQueue(); queue != nil {
					queue.SetBlockMovement(false)
					queue.AddSteps(game.Location{X: 3136, Y: 3469})
				}
				walkActor("dog", 3136, 3470)
			})
		}
		a.pauseScene(p, stepID, 8)
	case "61xr7U": // third puppy pickup
		event.Handled = true
		a.pickupAfterPause(p, stepID, 2, func() {
			a.setStage(p, arsStageThirdPickup)
			a.setStage(p, arsStageThirdPuppy)
			a.leaveScene(p, 4, func() {
				a.rt.startTranscriptSelect(p, arsStrayDogNPC, arsPage,
					"looking-for-the-third-puppy-after-killing-the-outlaws", nil,
					func(steps []definition.DialogueStep) []definition.DialogueStep {
						for i, step := range steps {
							if step.ID == stepID {
								return steps[i+1:]
							}
						}
						return steps
					})
			})
		})
	case "9JXyoS": // place puppies
		event.Handled = true
		if !arsHasAllPuppies(p) {
			return
		}
		chats := []string{"Yip!", "Yop!", "Yap yap!"}
		for i := 0; i < 3; i++ {
			p81Delete(p, arsPuppies[i], 1)
			if pup := a.spawnSceneActor(scene, "puppy-"+itoa(i), 16531+i, 3039-i, 3460); pup != nil {
				pup.ForceChat(chats[i])
			}
		}
		arsCamera(p, &[3]int{3044, 3455, 480}, &[3]int{3038, 3459, 330}, arsDefaultMotion())
		a.pauseScene(p, stepID, 7)
	case "Darl0H": // dog leaves
		event.Handled = true
		walkActor("dog", 3038, 3457)
		a.pauseScene(p, stepID, 4)
	case "XTGJ4B": // guard walks in
		event.Handled = true
		if guard := a.spawnSceneActor(scene, "guard", arsGuardNPC, 3037, 3455); guard != nil &&
			guard.MovementQueue() != nil {
			guard.MovementQueue().AddSteps(game.Location{X: 3039, Y: 3458})
		}
		a.pauseScene(p, stepID, 4)
	case "sCG0ie": // quest complete marker
		// The transcript's end marker precedes this;
		// finish on Chase's final line.
		return
	default:
		if event.Text == "The stray dog barks in the direction the goblin ran off in." {
			a.setStage(p, arsStageFirstPuppy)
		}
		// This line also appears in the "which way did
		// the goblins go?" reminder. Only the
		// second-puppy conversation may advance the
		// hunt; otherwise the reminder would skip the
		// goblin trade.
		if event.Text == "The stray dog sniffs the air..." &&
			a.quest.GetStage(p) == arsStageSecondPuppy {
			event.Handled = true
			game.SendStatementDialogue(p, event.Text, false)
			key := &struct{}{}
			a.actions[p] = key
			a.rt.p81Later(key, 3, func() {
				delete(a.actions, p)
				a.setStage(p, arsStageThirdSearch)
				a.beginRoute(p, "third")
				if sender := arsSenderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
			})
		}
	}
}

// ---- outlaw fight ----

func (a *aRuffSituation) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	p := event.NPC.Owner()
	bit, ok := arsOutlawBits[event.NpcID]
	if p == nil || !ok || a.quest.GetStage(p) != arsStageOutlaws {
		return
	}
	key := "outlaw-22"
	if event.NpcID == arsOutlaw23NPC {
		key = "outlaw-23"
	}
	if a.trackedMap(p)[key] != event.NPC {
		return
	}
	mask := arsOutlawsKilledMask(p) | bit
	p.SetAttribute(arsOutlawsKilled, mask)
	a.removeTracked(p, key)
	if mask == arsAllOutlaws {
		a.beginScene(p, "rescue")
	}
}

// ---- stuffed dog crafting ----

func (a *aRuffSituation) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[arsGrainItem] {
		return
	}
	furID := 0
	for id := range pair {
		if arsFurItems[id] {
			furID = id
		}
	}
	if furID == 0 {
		return
	}
	event.Handled = true
	p := event.Player
	stage := a.quest.GetStage(p)
	if stage < arsStageStuffedDog || stage > arsStageTrade {
		return
	}
	if p81Has(p, arsStuffedDogItem, 1) {
		a.rt.startTranscript(p, arsStrayDogNPC, arsPage,
			"stuffed-dog-trying-to-craft-another-stuffed-dog", nil)
		return
	}
	if !arsHasCraftItems(p) {
		a.rt.startTranscript(p, arsStrayDogNPC, arsPage,
			"stuffed-dog-trying-to-make-the-stuffed-dog-with-one-or-more-items-missing", nil)
		return
	}
	noop := plugins.PromptCallback(func(*game.Player, int, string) {})
	if furID == arsFoxFurItem {
		a.api.SendMultiChatboxPrompt(p, "Which item would you like to craft?",
			"Stuffed dog.", plugins.PromptCallback(func(*game.Player, int, string) {
				a.craftStuffedDog(p, furID)
			}),
			"Small meat pouch.", noop)
		return
	}
	a.api.SendMultiChatboxPrompt(p, "Craft a stuffed dog?",
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
			a.craftStuffedDog(p, furID)
		}),
		"No.", noop)
}

func (a *aRuffSituation) craftStuffedDog(p *game.Player, furID int) {
	stage := a.quest.GetStage(p)
	if stage < arsStageStuffedDog || stage > arsStageTrade || p81Has(p, arsStuffedDogItem, 1) {
		return
	}
	if !arsHasCraftItems(p) {
		p.SendMessage("You do not have the required items to make a stuffed dog. " +
			"You need grain, some fur, a needle and some thread.")
		return
	}
	p81Delete(p, arsGrainItem, 1)
	p81Delete(p, furID, 1)
	// The recorded single craft leaves the needle and
	// thread in the inventory.
	p81Give(p, arsStuffedDogItem, 1)
	p.PerformAnimation(8839, 0)
	if stage < arsStageCrafted {
		a.setStage(p, arsStageCrafted)
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, arsStuffedDogItem,
			"You create a stuffed dog. It will probably convince the goblins.")))
}

// ---- session lifecycle ----

func (a *aRuffSituation) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	a.migrateStage(p)
	a.syncFlags(p)
	a.syncNpcs(p)
	// Login bootstrap and desktop Welcome both replace
	// the root, clearing early scene UI. Match
	// WelcomeScreen's bypasses; only resume once the
	// final gameframe is mounted. (Wilderness bypass:
	// see header gap.)
	a.recovery[p] = &arsRecovery{
		waitForWelcome: !(event.IsNewAccount || p.IsBot ||
			p.GetAttribute("mobile-client") == true),
	}
	a.rt.refreshQuestList(p, false)
}

func (a *aRuffSituation) scheduleRecovery(p *game.Player, fromWelcome bool) {
	pending := a.recovery[p]
	if pending == nil || pending.waitForWelcome != fromWelcome || pending.scheduled {
		return
	}
	pending.scheduled = true
	if a.recovery[p] != pending {
		return
	}
	delete(a.recovery, p)
	a.resumeRecovery(p)
}

func (a *aRuffSituation) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		a.scheduleRecovery(p, false)
	}
}

func (a *aRuffSituation) handleWelcomeReady(event *plugins.InterfaceActionClickEvent) bool {
	if event != nil && event.Player != nil {
		a.scheduleRecovery(event.Player, true)
	}
	return false
}

func (a *aRuffSituation) resumeRecovery(p *game.Player) {
	switch a.quest.GetStage(p) {
	case arsStageLeading:
		a.beginRoute(p, "den")
	case arsStageDen:
		a.beginRoute(p, "cook")
	case arsStageThirdSearch:
		a.beginRoute(p, "third")
	case arsStageFirstScene:
		a.beginScene(p, "first")
	case arsStageOutlawScene:
		a.beginScene(p, "outlaws")
	case arsStageRescue:
		a.beginScene(p, "rescue")
	case arsStageShelter, arsStageFinalScene:
		a.beginScene(p, "shelter")
	}
}

func (a *aRuffSituation) handleLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(a.recovery, p)
	a.cleanupScene(p, false)
	delete(a.routes, p)
	if key := a.actions[p]; key != nil {
		a.rt.p81Cancel(key)
		delete(a.actions, p)
	}
	arsControls(p, false)
	if sender := arsSenderOf(p); sender != nil {
		sender.CloseSubInterface(arsFadeUID)
	}
	a.removeAllTracked(p)
}

// ---- journal and rewards ----

func (a *aRuffSituation) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= arsStageComplete:
		return []string{
			"<str>Talia asked me to find stray dogs for the shelter and Gertrude pointed</str>",
			"<str>me to a stray dog in Varrock whose puppies had been stolen.</str>",
			"<str>I rescued all three puppies from the goblins and the outlaws and</str>",
			"<str>reunited them with their mother at the Dog Shelter.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= arsStageThirdPuppy:
		return []string{
			"I rescued the last of the stray dog's puppies from the outlaws.",
			"",
			"I should bring them to <col=800000>Talia</col> at the Dog Shelter.",
		}
	case stage >= arsStageOutlaws:
		return []string{
			"The stray dog led me to the outlaw camp north of the Cooks' Guild,",
			"where outlaws have cornered her last puppy.",
			"",
			"I must defeat the <col=800000>outlaws</col>.",
		}
	case stage >= arsStageSecondPuppy:
		return []string{
			"<str>The goblins traded me the second puppy for a stuffed dog.</str>",
			"",
			"Follow the <col=800000>stray dog</col> to find her last puppy.",
		}
	case stage >= arsStageStuffedDog:
		return []string{
			"<str>The goblins west of the Cooks' Guild took a puppy and want a</str>",
			"<str>stuffed dog in exchange.</str>",
			"",
			"Make a <col=800000>stuffed dog</col> from grain, fur, a needle",
			"and thread, then show it to <col=800000>Picklenose</col>.",
		}
	case stage >= arsStageFirstPuppy:
		return []string{
			"<str>I rescued one of the stray dog's puppies from a goblin near the</str>",
			"<str>Cooks' Guild. The goblins have taken the others.</str>",
			"",
			"I should talk to <col=800000>Picklenose</col> west of the Cooks' Guild.",
		}
	case stage >= arsStageDen:
		return []string{
			"<str>I followed the stray dog to her den and found her puppies are</str>",
			"<str>missing. She has caught their scent.</str>",
			"",
			"Follow the <col=800000>stray dog</col> to find her puppies.",
		}
	case stage >= arsStageDog:
		return []string{
			"<str>The guard said I should follow the stray dog.</str>",
			"",
			"Follow the <col=800000>stray dog</col> from the Varrock west bank",
			"to her den, then inspect the mess she shows you.",
		}
	case stage >= arsStageGertrude:
		return []string{
			"Gertrude said there are stray dogs near the west entrance to Varrock.",
			"",
			"I should find one and see how I can help it.",
		}
	case stage >= arsStageStarted:
		return []string{
			"Talia asked me to find stray dogs for the shelter.",
			"",
			"She suggested I speak to <col=800000>Gertrude</col>, whose house is",
			"near the western entrance to Varrock.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Talia</col> at the",
		"<col=800000>Dog Shelter</col>, south-west of the Edgeville Monastery.",
		"I need 15 Crafting.",
	}
}

// ---- registration ----

func registerARuffSituation(rt *runtime, api *plugins.Api) *aRuffSituation {
	a := &aRuffSituation{
		rt: rt, api: api,
		tracked:  map[*game.Player]map[string]*game.NPC{},
		scenes:   map[*game.Player]*arsScene{},
		routes:   map[*game.Player]*arsRoute{},
		actions:  map[*game.Player]any{},
		recovery: map[*game.Player]*arsRecovery{},
	}
	api.PersistAttribute(arsVersionAttr, 0)
	api.PersistAttribute(arsTaliaOfferedAttr, false)
	api.PersistAttribute(arsInspectedAttr, 0)
	api.PersistAttribute(arsDogWaitingAttr, false)
	api.PersistAttribute(arsThirdHuntAttr, false)
	api.PersistAttribute(arsGoblinsLeftAttr, false)
	api.PersistAttribute(arsOutlawsKilled, 0)

	a.quest = rt.registerQuest(api, QuestDef{
		Key:             "a_ruff_situation",
		Name:            arsPage,
		VarpID:          arsVarp,
		HasVarp:         true,
		VarbitID:        arsStageVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(arsStageAccepted),
		CompletionValue: intPtr(arsStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 1000, Label: "Crafting"},
		},
		OtherRewards: []string{"Access to puppies, which can be grown into dogs"},
		BuildJournal: a.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCrafting, 1000)
		},
	})

	// Puppies submodule: named gap (see header).
	area := game.NewArea("DogQuestArea", []game.Boundary{
		game.NewBoundary(3010, 3210, 3392, 3500, 0),
	})
	area.ProcessHook = a.processRoute
	api.RegisterArea(area)
	api.OnNpcDialogueCondition(a.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", a.handleLine)
	api.OnCustomEvent("quest:stage-changed", a.handleStageChanged)
	api.OnCustomEvent("npc-dialogue:hook", a.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", a.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", a.handleAction)
	api.OnNpcInteraction("Talia", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkTalia,
	})
	api.OnNpcInteraction("Chase", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkChase, "Adopt": a.talkChase,
	})
	api.OnNpcInteraction("Gertrude", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkGertrude,
	})
	api.OnNpcInteraction("Guard", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkQuestGuard,
	})
	api.OnNpcInteraction("Picklenose", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkGoblins,
	})
	api.OnNpcInteraction("Toetaller", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkGoblins,
	})
	api.OnNpcInteraction("Stray dog", map[string]plugins.NpcInteractionHandler{
		"Interact": a.interactStrayDog, "Dismiss": a.dismissStrayDog,
	})
	api.OnObjectInteractionNamed("Torn newspaper", map[string]plugins.ObjectInteractionHandler{
		"Inspect": func(event *plugins.ObjectInteractionEvent) bool {
			return a.inspectDenObject(event, arsBitNewspaper)
		},
	})
	api.OnObjectInteractionNamed("Chewed box", map[string]plugins.ObjectInteractionHandler{
		"Inspect": func(event *plugins.ObjectInteractionEvent) bool {
			return a.inspectDenObject(event, arsBitChewedBox)
		},
	})
	api.OnObjectInteractionNamed("Rough bedding", map[string]plugins.ObjectInteractionHandler{
		"Inspect": func(event *plugins.ObjectInteractionEvent) bool {
			return a.inspectDenObject(event, arsBitBedding)
		},
	})
	api.OnItemOnItem(a.handleItemOnItem, nil)
	api.OnNpcInteraction("Stray puppy", map[string]plugins.NpcInteractionHandler{
		"Pick-up": a.pickupPuppy,
	})
	api.OnItemDropPolicy(a.puppyItemAction)
	api.OnNpcDeath(a.handleNpcDeath)
	api.OnPlayerLogin(a.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", a.handleBootstrap)
	api.OnInterfaceActionButton([]int{arsWelcomePlayButtonUID}, a.handleWelcomeReady)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			a.handleLogout(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			a.handleLogout(event.Player)
		}
	})
	return a
}

// ---- transcribed data (data/a-ruff-situation.json) ----

type arsDialogueMeta struct {
	expression int
	head       int // 0 = keep the speaking NPC head
	side       string
}

// arsDialogueMetadata is the per-line expression/head/side
// table keyed by exact line text (233 entries).
var arsDialogueMetadata = map[string]arsDialogueMeta{
	"...": {expression: 13959, head: 16522},
	"... Then I suppose I'd need to stuff it with something, maybe grain...?": {expression: 555},
	"... Then a needle and thread to put it together...":                      {expression: 554},
	"A goblin?!":                            {expression: 571},
	"A little mangy mutt. Can we keep 'em?": {expression: 592, head: 16536, side: "right"},
	"Adventurer! Who's this beautiful girl you've got with you?": {expression: 568, head: 16537},
	"After all I've done?":                {expression: 1182},
	"Ahem!":                               {expression: 614},
	"And the shelter doesn't run itself.": {expression: 13958, head: 16488},
	"Are there any more puppies we need to find?":  {expression: 588},
	"Are you okay, little guy? Did they hurt you?": {expression: 567},
	"Are you sure they want to stay with us?":      {expression: 554, head: 16537},
	"Are you two okay?":                            {expression: 554},
	"Arf arf!":                                     {expression: 567, head: 16530},
	"Arf arf.":                                     {expression: 567, head: 16530},
	"Arf!":                                         {expression: 13958, head: 16530},
	"Bark bark bark!":                              {expression: 13956, head: 16504},
	"Bark bark!":                                   {expression: 614, head: 16505},
	"Bark bark.":                                   {expression: 610, head: 16500},
	"Big, strong, scary dog keep village safe.":    {expression: 588, head: 16521},
	"Bigger than Nosorog.":                         {expression: 571, head: 16521, side: "right"},
	"Business is business.":                        {expression: 13956, head: 16538},
	"But belief, sadly, won't help keep us open.":  {expression: 610, head: 16486},
	"But they're gone now and you don't seem too happy about it.":                                                   {expression: 555},
	"But we managed to save them all!":                                                                              {expression: 588},
	"By the time we got back, we'd still need to clean the kennels, feed the dogs we do have, repair the fences...": {expression: 589, head: 16486},
	"Can't you go out to look for strays then?":                                                                     {expression: 554},
	"Chase has been keeping a log of all the reports. If you speak with him, he'll show you.":                       {expression: 568, head: 16486},
	"Cute, aren't they.":                          {expression: 567},
	"Dog intimidate invaders, save goblin lives.": {expression: 567, head: 16522},
	"Easy girl! Calm down!":                       {expression: 571, head: 16491},
	"Excellent idea. I've helped her out before. I can check in with her.": {expression: 589},
	"Excuse me!":                         {expression: 13965},
	"Fair enough.":                       {expression: 588, head: 16538},
	"Finally. Picklenose bored waiting.": {expression: 562, head: 16521},
	"For a small fee.":                   {expression: 13956, head: 16538},
	"For now, but don't get too attached. Heard tale some folk down in Morytania buy 'em when they're fully grown.": {expression: 594, head: 16535},
	"Free?": {expression: 13956, head: 16538},
	"General Toetaller and General Picklenose have good ring to them.": {expression: 13954, head: 16522},
	"Gertrude.":                          {expression: 588, head: 16488},
	"Goblins amazed at size of big dog.": {expression: 13958, head: 16521},
	"Goblins.":                           {expression: 13956},
	"Good. Toetaller no want human show up to village and cry in front of Generals.": {expression: 589, head: 16522},
	"Great! That's two puppies saved. Is that all of them?":                          {expression: 554},
	"Grrr!":                   {expression: 614, head: 16505},
	"Grrrrr...":               {expression: 614, head: 16530},
	"Hang on, get back here!": {expression: 614},
	"Happy to help!":          {expression: 567},
	"Hello there, Gertrude.":  {expression: 588},
	"Hello, adventurer! How can I help you today?": {expression: 567, head: 3500},
	"Hello, human. What you want?":                 {expression: 554, head: 16522},
	"Hello, what is this place?":                   {expression: 554},
	"Hey, is that one of your puppies?":            {expression: 554},
	"Hmm...":                                       {expression: 13958, head: 16522},
	"Hmm... This is the kind of situation Talia would have me intervene with...": {expression: 555},
	"How big?":     {expression: 554, head: 16522},
	"How do that?": {expression: 554, head: 16521},
	"Huh?":         {expression: 575},
	"Human be quick. Goblins low attention span.": {expression: 588, head: 16522},
	"Human even listen to goblins now?":           {expression: 554, head: 16521, side: "right"},
	"Human find goblins dog that no need all that... extra stuff, then goblins give human this useless dog.": {expression: 13954, head: 16521},
	"Human has returned.":                                                                {expression: 567, head: 16522},
	"Human own idea fail?":                                                               {expression: 605, head: 16521},
	"Human rude. Goblins busy. Speak quick.":                                             {expression: 13956, head: 16522},
	"Human, you do good. Goblins return to village heroes.":                              {expression: 567, head: 16522},
	"I can smell it.":                                                                    {expression: 13956, head: 16488},
	"I do my best.":                                                                      {expression: 13968},
	"I don't think a dog like that exists...":                                            {expression: 13954},
	"I don't think she likes it here...":                                                 {expression: 610, head: 16537},
	"I don't think you'll be able to convince her, she's quite stubborn.":                {expression: 589},
	"I found her in Varrock. She's one of the stray dogs.":                               {expression: 588},
	"I have no idea. She just started barking at me.":                                    {expression: 596, head: 16491},
	"I like her already.":                                                                {expression: 13954, head: 16538},
	"I might be able to help with that.":                                                 {expression: 588, head: 16539},
	"I promise.":                                                                         {expression: 13956},
	"I think I'm starting to understand what's got you so upset.":                        {expression: 589},
	"I thought this was a dog shelter?":                                                  {expression: 554},
	"I wish I could tell you they'd all been adopted... but I'd be lying to myself.":     {expression: 611, head: 16486},
	"I wouldn't call them mangy... They just need some love.":                            {expression: 611},
	"I wouldn't expect a dog to sit and guard your village all day either.":              {expression: 589},
	"I'd be happy to see them go. I always see them near the west entrance to the city.": {expression: 589, head: 3500},
	"I'd be happy to. Any ideas where I could start?":                                    {expression: 567},
	"I'd say she's happy to see you.":                                                    {expression: 588},
	"I'll start my search there then. You've been a great help!":                         {expression: 589},
	"I'm afraid puppies don't work like that.":                                           {expression: 605},
	"I'm inclined to believe that's a no. Any clue where they could be?":                 {expression: 555},
	"I'm one of the Varrock guards. We've grown fond of this old girl.":                  {expression: 589, head: 16539},
	"I'm pretty sure that means yes at this point.":                                      {expression: 588},
	"I've come to ask a favour, if you don't mind?":                                      {expression: 554},
	"If you don't feed it, it will die.":                                                 {expression: 614},
	"If you would ever like to adopt one of these puppies yourself, just talk to Chase and he'll help you out.": {expression: 589, head: 16537},
	"Is that all of them?": {expression: 554},
	"It appears some puppies were playing here at one point...": {expression: 555},
	"It bigger before.": {expression: 588, head: 16521, side: "right"},
	"It can take one of us hours just to coerce a puppy out of hiding.":                                                                      {expression: 611, head: 16486},
	"It not big as Nosorog... Picklenose lie.":                                                                                               {expression: 575, head: 16522},
	"It's a dog. It needs attention and caring for. It won't just sit still for hours.":                                                      {expression: 589},
	"It's just a dog shelter now? I don't blame them... They had trouble keeping the cats and dogs separate. How have they been getting on?": {expression: 556, head: 3500},
	"It's not far from here. Follow me.":                                                                                                     {expression: 588},
	"It's okay girl, you'll be safe here and well cared for.":                                                                                {expression: 588, head: 16537},
	"It's the least we can do.":                                                                                                              {expression: 567, head: 16537},
	"Let's go find them then! Follow me!":                                                                                                    {expression: 588},
	"Look what we got 'ere.":                                                                                                                 {expression: 592, head: 16535},
	"Looks like you're all in one piece. Let's get you somewhere safe.":                                                                      {expression: 568},
	"Lucky for you, I enjoy wandering.":                                                                                                      {expression: 567},
	"Maybe I could make something with some fur...?":                                                                                         {expression: 554},
	"Maybe a guard dog isn't the best idea?":                                                                                                 {expression: 554},
	"Maybe she wants one of us to follow her. I can't leave my post. Could you go?":                                                          {expression: 555, head: 16491},
	"Mmm?": {expression: 554, head: 16502},
	"More like Picklenose not worth listening to.": {expression: 588, head: 16522},
	"Mrrph...":                       {expression: 588, head: 16497},
	"No no, I have them right here.": {expression: 588},
	"No, Toetaller still want guard dog. We make this one guard dog without all that.":  {expression: 589, head: 16522},
	"No, normally she's very friendly, although we haven't seen her for a few weeks...": {expression: 597, head: 16491},
	"No.":   {expression: 13958, head: 16488},
	"No...": {expression: 575, head: 16522},
	"Nobody stop us with big dog on our side.": {expression: 588, head: 16521},
	"Not always.": {expression: 13956, head: 16488},
	"Not for us to know. All I care about is the runes they'll give us.": {expression: 13963, head: 16535},
	"Not much for dogs.": {expression: 13956, head: 16488},
	"Not on my watch.":   {expression: 614},
	"Not well. They barely have any dogs in for adoption.":              {expression: 610},
	"Of course I can! Where did you want to go, girl?":                  {expression: 554},
	"Of course, anything for the hero who returned Fluffs to me.":       {expression: 568, head: 3500},
	"Oh Chase, this is exactly what we need to keep the shelter going!": {expression: 568, head: 16537},
	"Oh dear... I suppose that's why you're here?":                      {expression: 13980, head: 3500},
	"Oh my goodness!":                                            {expression: 571, head: 16537},
	"Oh, here we go...":                                          {expression: 13956},
	"Oh, that's very kind of you. Thank you.":                    {expression: 567},
	"Oi, leave that puppy alone!":                                {expression: 614},
	"Okay, I think I can make something better for you.":         {expression: 588},
	"Ooh, big big! Toetaller understand now.":                    {expression: 588, head: 16522},
	"Picklenose have idea.":                                      {expression: 567, head: 16521},
	"Picklenose jumped by big dog.":                              {expression: 596, head: 16521, side: "right"},
	"Picklenose no know, can you?":                               {expression: 575, head: 16521},
	"Picklenose not lie! Dog bigger before.":                     {expression: 614, head: 16521, side: "right"},
	"Picklenose think Picklenose go now.":                        {expression: 571, head: 16534},
	"Plus, there was no one to keep the cats and dogs separate.": {expression: 589, head: 16486},
	"Poor girl.": {expression: 588, head: 16538},
	"Precisely! They thought you might know of some dogs in the city I could rescue.": {expression: 13954},
	"Puppies will keep your village safe?":                                            {expression: 554},
	"Quite the selection.":                                                            {expression: 13968, head: 16538},
	"Really? What happened?":                                                          {expression: 554, head: 16537},
	"Remember dog need be big... huge!":                                               {expression: 567, head: 16522},
	"Right, but I'm sure she can point you in the right direction. You'll find her house near the western entrance to Varrock.": {expression: 569, head: 16486},
	"Runes? We can sell them for a good bit of coin.":                          {expression: 13963, head: 16536, side: "right"},
	"She's not staying.":                                                       {expression: 13954, head: 16538},
	"She's proven her bravery, we'd be delighted to bring her into our ranks.": {expression: 589, head: 16539},
	"Silly human.":                           {expression: 605, head: 16521},
	"So they were never here to begin with?": {expression: 13951},
	"So you'll help us out?":                 {expression: 554, head: 16486},
	"So, what do you think?":                 {expression: 554},
	"Something has her upset. Has she ever been like this before?":                 {expression: 555},
	"Sorry, human. We have big plan. Keep village safe.":                           {expression: 588, head: 16522},
	"Sounds like the kind of rescue Talia would be looking for...":                 {expression: 13980},
	"Talia sent me to you. She said you helped them with their dog shelter?":       {expression: 589},
	"Talia, Chase! I have returned.":                                               {expression: 588},
	"Thank you once again, adventurer. You've really given us hope to keep going.": {expression: 568, head: 16486},
	"Thank you! We'll get you set up with some things for her, free of charge!":    {expression: 568, head: 16537},
	"Thank you, adventurer, this is just what the shelter needed!":                 {expression: 568, head: 16537},
	"That sound boring.": {expression: 562, head: 16521},
	"That was a close call. That's the second time we got lucky and arrived just in time.": {expression: 589},
	"That's big dog...":       {expression: 571, head: 16521},
	"Then we do goblin plan.": {expression: 588, head: 16522},
	"There! Big dog!":         {expression: 596, head: 16521},
	"They also have a lot of energy they need to burn off.":                                                   {expression: 588},
	"They're covered in fleas and they're everywhere. They always beg for food when I walk through the city.": {expression: 13956, head: 3500},
	"They're finally gone. Come with us, little guy. We'll keep you safe.":                                    {expression: 568},
	"This dog?": {expression: 575, head: 16522},
	"Toetaller accept trade, no takesies backsies. Human promise.": {expression: 13954, head: 16522},
	"Toetaller don't think so.":                                    {expression: 588, head: 16522},
	"Toetaller doubt that.":                                        {expression: 588, head: 16522},
	"Toetaller have idea.":                                         {expression: 13954, head: 16522},
	"Toetaller no see huge dog?":                                   {expression: 575, head: 16522},
	"Uh oh! Big dog!":                                              {expression: 571, head: 16534},
	"Very big.":                                                    {expression: 13958, head: 16521},
	"Very silly. Puppy too weak. We wait 'till puppy big, strong.":                                                  {expression: 606, head: 16522},
	"Village never attacked again with this dog guarding.":                                                          {expression: 571, head: 16522},
	"Wait, wait! Could I make you something?":                                                                       {expression: 554},
	"We arrived at the right time.":                                                                                 {expression: 567},
	"We can't let something like that happen again. I can take you and your puppies somewhere safe, if you'd like?": {expression: 556},
	"We found 'em first. They're ours.":                                                                             {expression: 614, head: 16536},
	"We need more strays to rescue. If people know they can find a companion here, they'll come.":                   {expression: 13954, head: 16486},
	"We tried.":                      {expression: 610, head: 16486},
	"We're here to save that puppy.": {expression: 614},
	"We're trying. The monks from the Monastery believe in our cause. That's why they granted us this land.": {expression: 611, head: 16486},
	"We've been on quite the adventure together.":                                                            {expression: 588},
	"We've met so many people that might be able to...":                                                      {expression: 554, head: 16486},
	"Welcome to our dog shelter! I'm Talia and I run it alongside my husband, Chase.":                        {expression: 568, head: 16486},
	"Well, it would be nice for someone to do something about those mangy stray dogs you see in Varrock.":    {expression: 589, head: 3500},
	"Well, you'll be able to adopt any puppies you bring back.":                                              {expression: 589, head: 16486},
	"What do they use 'em for?": {expression: 592, head: 16536, side: "right"},
	"What happened?":            {expression: 554},
	"What human mean?":          {expression: 575, head: 16521},
	"What is it, girl?":         {expression: 554},
	"What kind of shelter would we be if we let a dog stay as a stray?":        {expression: 611, head: 16537},
	"What mean Picklenose lose other dog?":                                     {expression: 614, head: 16522},
	"What we really need is someone worldly who can bring strays back for us.": {expression: 589, head: 16486},
	"What would you need to keep the shelter open?":                            {expression: 554},
	"What's going on here?":                                                    {expression: 554},
	"What's in it for me?":                                                     {expression: 554},
	"What's the matter, girl?":                                                 {expression: 571},
	"What's wrong? Have you caught their scent?":                               {expression: 554},
	"Whatever it is, she is being very persistent.":                            {expression: 554},
	"When I found her, she was distraught. Her puppies had been stolen.":       {expression: 611},
	"Whimper.":                   {expression: 588, head: 16497},
	"Whine.":                     {expression: 588, head: 16530},
	"Who are you?":               {expression: 571, head: 16535},
	"Who would do such a thing?": {expression: 614, head: 16538},
	"Why did you steal these puppies? You need to give them back.": {expression: 615},
	"Why not?":              {expression: 554, head: 16522},
	"Wonderful! Good luck!": {expression: 567, head: 16486},
	"Wonderful, because our work has just begun!":     {expression: 567, head: 16486},
	"Wonderful, you will all be happy and safe here!": {expression: 567, head: 16537},
	"Woof woof!": {expression: 588, head: 16498},
	"Woof!":      {expression: 567, head: 16530},
	"Woof.":      {expression: 588, head: 16497},
	"Word has spread of our shelter and we've received letters about stray dogs across the world.": {expression: 568, head: 16486},
	"Would you be willing to adopt her for us?":                                                    {expression: 554, head: 16537},
	"Yes of course, let's get you out of danger first, little guy.":                                {expression: 568},
	"Yes, Gertrude! She was a great help with the cats.":                                           {expression: 567, head: 16486},
	"Yes, huge and scary. Defend village from outsiders.":                                          {expression: 567, head: 16521},
	"Yes.":                                {expression: 596, head: 16521},
	"Yes. Not take long Toetaller think.": {expression: 588, head: 16522},
	"You allowed visit village, see dog if want.":                   {expression: 567, head: 16521},
	"You don't seem to have many dogs. Where are the rest?":         {expression: 555},
	"You have my word. Here...":                                     {expression: 13956},
	"You know you have to feed dogs to keep them alive?":            {expression: 588},
	"You need to play with them, take them for walks...":            {expression: 588},
	"You seem enthusiastic enough. Let's head out.":                 {expression: 588},
	"You'd better be quick! She's already on the move.":             {expression: 571, head: 16491},
	"You'll 'av to take 'em from us.":                               {expression: 13963, head: 16535},
	"You're just going to wait here till the puppy is fully grown?": {expression: 576},
}

// arsRoutes are the recorded dog routes (den 13, cook 44,
// third 43 tiles).
var arsRoutes = map[string][][2]int{
	"den":   {{3180, 3423}, {3180, 3421}, {3180, 3419}, {3182, 3417}, {3184, 3415}, {3186, 3415}, {3188, 3415}, {3190, 3415}, {3191, 3415}, {3192, 3413}, {3194, 3414}, {3196, 3414}, {3197, 3414}},
	"cook":  {{3198, 3415}, {3198, 3417}, {3198, 3419}, {3198, 3421}, {3198, 3423}, {3198, 3425}, {3198, 3427}, {3197, 3428}, {3195, 3428}, {3193, 3428}, {3191, 3428}, {3189, 3429}, {3188, 3430}, {3186, 3430}, {3184, 3430}, {3182, 3432}, {3182, 3434}, {3182, 3436}, {3182, 3438}, {3182, 3440}, {3182, 3442}, {3182, 3444}, {3182, 3446}, {3182, 3448}, {3180, 3449}, {3178, 3451}, {3178, 3453}, {3176, 3455}, {3174, 3457}, {3172, 3457}, {3170, 3458}, {3168, 3460}, {3166, 3462}, {3165, 3463}, {3163, 3462}, {3161, 3462}, {3159, 3462}, {3158, 3461}, {3156, 3460}, {3154, 3460}, {3152, 3459}, {3151, 3458}, {3150, 3456}, {3148, 3456}},
	"third": {{3131, 3437}, {3131, 3439}, {3129, 3441}, {3127, 3441}, {3125, 3443}, {3124, 3444}, {3122, 3444}, {3120, 3446}, {3119, 3447}, {3119, 3449}, {3117, 3449}, {3115, 3448}, {3117, 3449}, {3119, 3449}, {3120, 3447}, {3122, 3447}, {3124, 3447}, {3126, 3447}, {3128, 3447}, {3130, 3447}, {3132, 3447}, {3134, 3446}, {3136, 3444}, {3138, 3444}, {3140, 3443}, {3142, 3443}, {3143, 3442}, {3141, 3442}, {3139, 3443}, {3137, 3443}, {3136, 3444}, {3136, 3446}, {3136, 3448}, {3136, 3450}, {3136, 3452}, {3136, 3454}, {3136, 3456}, {3136, 3458}, {3136, 3460}, {3136, 3462}, {3136, 3464}, {3136, 3466}, {3136, 3467}},
}
