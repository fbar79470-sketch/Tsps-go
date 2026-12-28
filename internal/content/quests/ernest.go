package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Ernest the Chicken (ErnestTheChicken.Quest.js, 807
// lines). Words come from npc-dialogues.json; this file
// supplies the Veronica/Oddenstein/Ernest variant
// selectors (including the returning-parts matrix), the
// start hook and stage line, the parts hand-in and the
// machine transformation scene (a private area over the
// manor's top floor, professor and chicken actors), the
// manor doors/bookcases/closet crossings, the compost
// key dig, the fountain piranhas (poisoned fish food),
// and the basement lever/door puzzle: levers A-F in
// varp 33 bits 1-6, doors 1-9 in varp 668 bits 0-8,
// persisted in the levers attribute and restored at
// login. Completion pays 300 coins and an antique lamp
// through quest-lamps:give.
//
// Named gap: the per-player LOC_ADD_CHANGE variant sends
// (sendLocVariant) have no Go content seam; the varp
// 33/668 sync is what resolves the lever/door multilocs
// client-side, so the puzzle state still displays.

const (
	ernestVarp            = 32
	ernestLeversVarp      = 33
	ernestDoorsVarp       = 668
	ernestStageStarted    = 1
	ernestStageOddenstein = 2
	ernestStageComplete   = 3

	veronicaNPCID   = 3561
	oddensteinNPCID = 3562
	ernestNPCID     = 3563
	ernestChickenID = 10556

	pressureGaugeItemID    = 271
	fishFoodItemID         = 272
	poisonItemID           = 273
	poisonedFishFoodItemID = 274
	ernestKeyItemID        = 275
	rubberTubeItemID       = 276
	oilCanItemID           = 277
	featherItemID          = 314
	ernestRewardCoins      = 300

	closetDoorID       = 131   // Door
	ladderUpID         = 132   // Ladder
	ladderDownID       = 133   // Ladder
	manorEntranceDoor5 = 134   // Large door
	manorEntranceDoor6 = 135   // Large door
	manorExitDoorID    = 136   // Door
	compostHeapID      = 152   // Compost heap
	fountainID         = 153   // Fountain
	bookcaseID         = 155   // Bookcase
	bookcase2ID        = 156   // Bookcase
	secretRoomLeverID  = 160   // Lever
	puzzleDoorClosedID = 11449 // Door
	puzzleDoorOpenID   = 11450 // Door
	puzzleDoorSound    = 71
	secretRoomExitX    = 3098

	ernestFountainAttr    = "ernest-the-chicken.fountain"
	ernestLeversAttr      = "ernest-the-chicken.levers"
	ernestHandinAttr      = "ernest-the-chicken:parts-handed-in"
	ernestTransformedAttr = "ernest-the-chicken:transformed"
	ernestHandinVarbit    = 19655
	ernestStartHook       = "quest:ernest-the-chicken:start"
	ernestJingle          = 153

	ernestMachineStepID  = "7lApN_"
	ernestCompleteStepID = "2wle32"

	veronicaPage   = "Veronica"
	oddensteinPage = "Professor Oddenstein"
	ernestPage     = "Ernest the Chicken"

	veronicaPreVariant      = "standard-dialogue-pre-quest"
	veronicaPostVariant     = "standard-dialogue-post-quest"
	veronicaStartingVariant = "starting-off-veronica-during-quest"
	veronicaFindingVariant  = "the-mad-scientist-veronica-during-quest-after-finding-out-about-ernest"
	oddensteinStartVariant  = "the-mad-scientist"
	oddensteinBeforeVariant = "the-mad-scientist-before-returning-any-parts"
	oddensteinGaugeVariant  = "returning-the-parts-the-pressure-gauge"
	oddensteinTubeVariant   = "returning-the-parts-the-rubber-tube"
	oddensteinOilVariant    = "returning-the-parts-the-oil-can"
	oddensteinTubeGaugeVar  = "returning-the-parts-the-rubber-tube-and-pressure-gauge"
	oddensteinTubeOilVar    = "returning-the-parts-the-rubber-tube-and-oil-can"
	oddensteinGaugeOilVar   = "returning-the-parts-the-pressure-gauge-and-oil-can"
	ernestFinishingVariant  = "finishing-up"
	oddensteinStandardVar   = "standard-dialogue"
	oddensteinAfterVariant  = "after-ernest-the-chicken"
)

// puzzleLeverIDs: base, up, down per lever A-F. The base
// ids 146-151 are nameless in the cache, so they stay
// literals as upstream.
var puzzleLeverIDs = [6][3]int{
	{146, 11451, 11452},
	{147, 11453, 11454},
	{148, 11455, 11456},
	{149, 11457, 11458},
	{150, 11459, 11460},
	{151, 11461, 11462},
}

var puzzleLeverTiles = [6][2]int{
	{3108, 9745}, {3118, 9752}, {3112, 9760},
	{3108, 9767}, {3097, 9767}, {3096, 9765},
}

// puzzleDoorIDs are the 9 puzzle door base ids (137-145
// nameless), in puzzleDoorTiles order.
var puzzleDoorIDs = [9]int{137, 138, 139, 140, 141, 142, 143, 144, 145}

var puzzleDoorTiles = [9][2]int{
	{3105, 9765}, {3100, 9765}, {3105, 9760},
	{3100, 9760}, {3100, 9755}, {3102, 9763},
	{3097, 9763}, {3108, 9758}, {3102, 9758},
}

var leverIndexByID = func() map[int]int {
	out := make(map[int]int)
	for index, ids := range puzzleLeverIDs {
		for _, id := range ids {
			out[id] = index
		}
	}
	return out
}()

func ernestHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func ernestHasAllParts(p *game.Player) bool {
	return ernestHeld(p, pressureGaugeItemID) &&
		ernestHeld(p, rubberTubeItemID) && ernestHeld(p, oilCanItemID)
}

// ernestDoorStates is getErnestPuzzleDoorStates: the 9
// door states from the 6 lever bits.
func ernestDoorStates(bits int) [9]bool {
	lever := func(index int) bool { return bits&(1<<index) != 0 }
	a, b, c, d, e, f := lever(0), lever(1), lever(2), lever(3), lever(4), lever(5)
	return [9]bool{
		!a && !b && d && e && f,
		!b && d && f,
		a && !c && !e && !f,
		d && !e && !f,
		!a && !b && c && d && f,
		!a && !b && d && !e && f,
		!b && d && !f,
		a && b && !c && !e && !f,
		d && !e && (!c || (!a && !b && f)),
	}
}

// ernest is the quest content state; the maps are the TS
// WeakMaps.
type ernest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	scenes  map[*game.Player]*ernestScene
	actions map[*game.Player]*ernestAction
}

type ernestAction struct{}

// ernestScene is the transformation scene's private
// area over the manor top floor.
type ernestScene struct {
	owner *game.Player
	area  *game.PrivateArea
	quest *ernest
}

func (e *ernest) later(key any, ticks int, fn func()) {
	tasks := e.rt.taskManager()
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

func (e *ernest) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ernestStageComplete:
		return []string{
			"<str>I have spoken to Veronica", "",
			"<str>I have collected all the parts for the machine", "",
			"<str>Dr Oddenstein thanked me for helping fix his machine",
			"<str>We turned Ernest back to normal and he rewarded me",
			"<col=ff0000>QUEST COMPLETE!",
		}
	case stage >= ernestStageOddenstein:
		return []string{
			"<str>I have spoken to Veronica", "",
			"<str>I've spoken to Dr Oddenstein, and discovered Ernest is a",
			"<str>chicken", "",
			"<col=000080>I need to bring <col=800000>Dr Oddenstein<col=000080> parts for his machine",
			"<col=800000>1 Oil Can", "<col=800000>1 Pressure Gauge", "<col=800000>1 Rubber Tube",
			"<col=800000>Dr Oddenstein<col=000080> said to search the manor grounds for the",
			"<col=000080>items. Maybe there are some items laying around that could",
			"<col=000080>help me.",
		}
	case stage >= ernestStageStarted:
		return []string{
			"I should search Draynor Manor for Ernest",
			"and speak to <col=800000>Professor Oddenstein</col> upstairs.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Veronica</col> outside Draynor Manor.",
	}
}

// ---- variants / dialogue ----

func ernestVariant(page, variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, variant)
}

func (e *ernest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, stage := ctx.Player, e.quest.GetStage(ctx.Player)
	switch ctx.NpcID {
	case veronicaNPCID:
		switch {
		case stage >= ernestStageComplete:
			return ernestVariant(veronicaPage, veronicaPostVariant)
		case stage >= ernestStageOddenstein:
			return ernestVariant(ernestPage, veronicaFindingVariant)
		case stage >= ernestStageStarted:
			return ernestVariant(ernestPage, veronicaStartingVariant)
		}
		return ernestVariant(veronicaPage, veronicaPreVariant)
	case oddensteinNPCID:
		switch {
		case stage >= ernestStageComplete:
			return ernestVariant(oddensteinPage, oddensteinAfterVariant)
		case stage == ernestStageStarted:
			return ernestVariant(ernestPage, oddensteinStartVariant)
		case stage >= ernestStageOddenstein:
			gauge := ernestHeld(player, pressureGaugeItemID)
			tube := ernestHeld(player, rubberTubeItemID)
			oil := ernestHeld(player, oilCanItemID)
			switch {
			case gauge && tube && oil:
				return ernestVariant(ernestPage, ernestFinishingVariant)
			case tube && gauge:
				return ernestVariant(ernestPage, oddensteinTubeGaugeVar)
			case tube && oil:
				return ernestVariant(ernestPage, oddensteinTubeOilVar)
			case gauge && oil:
				return ernestVariant(ernestPage, oddensteinGaugeOilVar)
			case gauge:
				return ernestVariant(ernestPage, oddensteinGaugeVariant)
			case tube:
				return ernestVariant(ernestPage, oddensteinTubeVariant)
			case oil:
				return ernestVariant(ernestPage, oddensteinOilVariant)
			}
			return ernestVariant(ernestPage, oddensteinBeforeVariant)
		}
		return ernestVariant(oddensteinPage, oddensteinStandardVar)
	case ernestNPCID:
		return ernestVariant(ernestPage, ernestFinishingVariant)
	}
	return nil
}

func (e *ernest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != veronicaNPCID || event.Hook != ernestStartHook {
		return
	}
	if e.quest.GetStage(event.Player) >= ernestStageStarted {
		return
	}
	e.quest.SetStage(event.Player, ernestStageStarted)
	event.Player.SendMessage("You've started a new quest: <col=081190>Ernest the Chicken</col>")
}

func (e *ernest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != oddensteinNPCID && event.NPCID != ernestNPCID {
		return
	}
	player := event.Player
	if strings.HasPrefix(event.Text, "I'm missing the pressure gauge") {
		event.Before = func() {
			if e.quest.GetStage(player) < ernestStageOddenstein {
				e.quest.SetStage(player, ernestStageOddenstein)
			}
		}
	}
	if strings.HasPrefix(event.Text, "[Thank you") {
		thanks := "Thank you, sir"
		if player.Appearance() != nil && !player.Appearance().IsMale() {
			thanks = "Thank you, m'lady"
		}
		event.Text = strings.Replace(event.Text,
			"[Thank you sir/Thank you m'lady/Thank you]", thanks, 1)
	}
}

func (e *ernest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != oddensteinNPCID && event.NPCID != ernestNPCID {
		return
	}
	player := event.Player
	switch event.StepID {
	case "Y6CLr9":
		event.Handled = true
		if attrInt(player.GetAttribute(ernestHandinAttr)) == 0 {
			if !ernestHasAllParts(player) ||
				e.quest.GetStage(player) != ernestStageOddenstein {
				event.End = true
				return
			}
			for _, id := range []int{pressureGaugeItemID, rubberTubeItemID, oilCanItemID} {
				player.Inventory().DeleteNumber(id, 1)
			}
			player.SetAttribute(ernestHandinAttr, 1)
			if sender := questSenderOf(player); sender != nil {
				sender.SendVarbit(ernestHandinVarbit, 1)
			}
			player.SendMessage("You give a rubber tube, a pressure gauge, ")
		}
	case "ig6Dot":
		event.Handled = true
		event.End = true
		if attrInt(player.GetAttribute(ernestHandinAttr)) != 0 {
			e.transformErnest(player)
		}
	case ernestMachineStepID:
		event.Handled = true
	case ernestCompleteStepID:
		event.Handled = true
		event.End = true
		if attrInt(player.GetAttribute(ernestHandinAttr)) != 0 &&
			attrInt(player.GetAttribute(ernestTransformedAttr)) != 0 {
			e.quest.Complete(player, CompleteOptions{})
			e.leaveScene(player)
		}
	}
}

// handleOddensteinTalk resumes the finishing-up
// conversation once the parts are handed in.
func (e *ernest) handleOddensteinTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != oddensteinNPCID {
		return false
	}
	player := event.Player
	if e.quest.IsComplete(player) ||
		e.quest.GetStage(player) < ernestStageOddenstein ||
		attrInt(player.GetAttribute(ernestHandinAttr)) == 0 {
		return false
	}
	skip := 5
	if attrInt(player.GetAttribute(ernestTransformedAttr)) != 0 {
		skip = 9
	}
	e.rt.startTranscriptSelect(player, oddensteinNPCID, ernestPage,
		ernestFinishingVariant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if skip >= len(steps) {
				return []definition.DialogueStep{}
			}
			return steps[skip:]
		})
	return true
}

// ---- transformation scene ----

func (e *ernest) leaveScene(player *game.Player) {
	scene := e.scenes[player]
	if scene == nil {
		return
	}
	if player.Area() == scene.area.Area {
		scene.area.Leave(player, false)
		return
	}
	if tasks := e.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(scene)
	}
	scene.area.Destroy()
	delete(e.scenes, player)
}

func (e *ernest) transformErnest(player *game.Player) {
	if e.scenes[player] != nil || e.quest.IsComplete(player) {
		return
	}
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(3106, 3115, 3362, 3370, 2),
	})
	scene := &ernestScene{owner: player, area: area, quest: e}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == player {
			if tasks := e.rt.taskManager(); tasks != nil {
				tasks.CancelTasks(scene)
			}
			delete(e.scenes, player)
			if queue := player.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := player.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	no := false
	area.CanTeleportHook = func(p *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	e.scenes[player] = scene
	area.Enter(player)
	actor := func(id, x, y int) *game.NPC {
		npc := e.api.SpawnNpc(id, game.Location{X: x, Y: y, Z: 2}, player)
		if npc != nil {
			npc.SetOwnerOnly(true)
			if coordinator := npc.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			area.Enter(npc)
		}
		return npc
	}
	professor := actor(oddensteinNPCID, 3110, 3367)
	chicken := actor(ernestChickenID, 3110, 3365)
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	e.later(scene, 1, func() {
		if professor != nil {
			professor.SetLocation(game.Location{X: 3111, Y: 3367, Z: 2})
			professor.NeedsPlacement = true
		}
	})
	e.later(scene, 2, func() {
		player.SendMessage("Oddenstein starts up the machine.")
		if professor != nil {
			professor.PerformAnimation(832, 0)
		}
	})
	e.later(scene, 4, func() {
		player.SendMessage("The machine hums and shakes.")
		game.SendSoundEffect(player, 1790, 1, 0, 1)
	})
	e.later(scene, 7, func() {
		at := game.Location{X: 3111, Y: 3366, Z: 2}
		if sender := bkfSenderOf(player); sender != nil {
			sender.SendGraphic(173, 0, 0, at.X, at.Y, at.Z)
			if chicken != nil {
				sender.SendProjectile(at, chicken.Location(), 0, 45, 174, 12, 0, -1, 15, 0, 0, -1)
			}
		}
		if chicken != nil {
			chicken.PerformGraphic(80, 124, 0)
		}
		game.SendSoundEffect(player, 187, 2, 0, 1)
	})
	e.later(scene, 9, func() {
		if chicken != nil {
			e.api.RemoveNpc(chicken)
		}
		actor(ernestNPCID, 3110, 3365)
		player.SetAttribute(ernestTransformedAttr, 1)
		if sender := questSenderOf(player); sender != nil {
			sender.SendVarp(ernestVarp, ernestStageComplete)
		}
		game.SendSoundEffect(player, 1564, 1, 0, 1)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if combat := player.GetCombat(); combat != nil {
			combat.SetUntargetable(false)
		}
		e.rt.startTranscriptSelect(player, oddensteinNPCID, ernestPage,
			ernestFinishingVariant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) <= 9 {
					return []definition.DialogueStep{}
				}
				return steps[9:]
			})
	})
}

// ---- crossings ----

// ernestCrossDoor teleports the player to the far side
// of a door/bookcase tile; through says which side it
// opens to from the door tile itself.
func ernestCrossDoor(player *game.Player, tile game.Location, through *[2]int) {
	position := player.Location()
	dx, dy := position.X-tile.X, position.Y-tile.Y
	x, y := position.X, position.Y
	switch {
	case dx == 0 && dy == 0:
		if through == nil {
			return
		}
		x, y = tile.X+through[0], tile.Y+through[1]
	case abs(dx) > abs(dy):
		x = tile.X - sign(dx)
	default:
		y = tile.Y - sign(dy)
	}
	game.MovePlayerTo(player, game.Location{X: x, Y: y, Z: tile.Z})
}

func (e *ernest) routeClosetDoor(event *plugins.ObjectRouteEvent) {
	if event == nil || event.ObjectID != closetDoorID || event.Object == nil {
		return
	}
	tile := event.Object.Location()
	side := -1
	if event.SourceLocation.X > tile.X {
		side = 1
	}
	dest := game.Location{X: tile.X + side, Y: tile.Y, Z: tile.Z}
	event.Destination = &dest
}

func ernestManorEntrance(objectID int) bool {
	return objectID == manorEntranceDoor5 || objectID == manorEntranceDoor6
}

func (e *ernest) useManorDoor(player *game.Player, objectID int, location game.Location) bool {
	if !ernestManorEntrance(objectID) && objectID != manorExitDoorID {
		return false
	}
	if ernestManorEntrance(objectID) && player.Location().Y >= location.Y {
		player.SendMessage("The doors won't open. You need to find another way out.")
		return true
	}
	ernestCrossDoor(player, location, &[2]int{0, 1})
	if ernestManorEntrance(objectID) {
		player.SendMessage("The doors slam shut behind you.")
	}
	return true
}

func (e *ernest) routeManorDoor(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Object == nil {
		return
	}
	entrance := ernestManorEntrance(event.ObjectID)
	if !entrance && event.ObjectID != manorExitDoorID {
		return
	}
	tile := event.Object.Location()
	threshold := tile.Y
	if entrance {
		threshold++
	}
	north := event.SourceLocation.Y >= threshold
	y := tile.Y - 1
	if north {
		y = tile.Y + 1
	}
	dest := game.Location{X: tile.X, Y: y, Z: tile.Z}
	event.Destination = &dest
}

func (e *ernest) handleManorDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if !ernestManorEntrance(request.ObjectID) && request.ObjectID != manorExitDoorID {
		return
	}
	request.Handled = e.useManorDoor(request.Player, request.ObjectID, request.Location)
}

// ---- lever/door puzzle ----

// syncLevers persists the lever bits and sends varp 33
// (bits 1-6) and varp 668 (door bits 0-8).
func (e *ernest) syncLevers(player *game.Player, bits int) {
	value := bits & 0x3f
	player.SetAttribute(ernestLeversAttr, value)
	sender := questSenderOf(player)
	if sender == nil {
		return
	}
	sender.SendVarp(ernestLeversVarp, value<<1)
	doorBits := 0
	for index, open := range ernestDoorStates(value) {
		if open {
			doorBits |= 1 << index
		}
	}
	sender.SendVarp(ernestDoorsVarp, doorBits)
}

func (e *ernest) useLever(player *game.Player, index int) {
	bits := attrInt(player.GetAttribute(ernestLeversAttr)) ^ (1 << index)
	down := bits&(1<<index) != 0
	e.syncLevers(player, bits)
	direction := "up"
	animation := 2139
	if down {
		direction, animation = "down", 2140
	}
	player.SendMessage("You pull lever " + string("ABCDEF"[index]) + " " + direction + ".")
	player.SendMessage("You hear a clunk.")
	player.PerformAnimation(animation, 0)
	game.SendSoundEffect(player, 2400, 1, 0, 1)
	game.SendSoundEffect(player, 1565, 1, 5, 1)
}

func (e *ernest) inspectLever(player *game.Player, index int) {
	if attrInt(player.GetAttribute(ernestLeversAttr))&(1<<index) != 0 {
		player.SendMessage("The lever is down.")
	} else {
		player.SendMessage("The lever is up.")
	}
}

// puzzleDoorStep is the wall-edge step for a puzzle
// door face; other faces do not occur.
func puzzleDoorStep(object plugins.GameObject) ([2]int, bool) {
	if object == nil {
		return [2]int{}, false
	}
	switch object.Face() {
	case 0:
		return [2]int{-1, 0}, true
	case 3:
		return [2]int{0, -1}, true
	}
	return [2]int{}, false
}

func (e *ernest) usePuzzleDoor(player *game.Player, tile game.Location, object plugins.GameObject) {
	index := -1
	for i, doorTile := range puzzleDoorTiles {
		if doorTile[0] == tile.X && doorTile[1] == tile.Y {
			index = i
			break
		}
	}
	states := ernestDoorStates(attrInt(player.GetAttribute(ernestLeversAttr)))
	if index < 0 || !states[index] {
		player.SendMessage("The door is locked firmly in place.")
		return
	}
	step, ok := puzzleDoorStep(object)
	if !ok {
		return
	}
	position := player.Location()
	wallSide := (position.X-tile.X)*step[0]+(position.Y-tile.Y)*step[1] > 0
	direction := 1
	if wallSide {
		direction = -1
	}
	game.MovePlayerTo(player, game.Location{
		X: tile.X + direction*step[0], Y: tile.Y + direction*step[1], Z: tile.Z,
	})
	game.SendSoundEffect(player, puzzleDoorSound, 1, 0, 1)
}

func ernestPuzzleDoorID(objectID int) bool {
	if objectID == puzzleDoorOpenID {
		return true
	}
	for _, id := range puzzleDoorIDs {
		if id == objectID {
			return true
		}
	}
	return false
}

// routePuzzleDoor routes to the nearer walkable tile in
// front of the door on either side of its wall. The
// blocked check has no content seam, so both sides are
// candidates (the nearer wins, wall side on a tie).
func (e *ernest) routePuzzleDoor(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil ||
		!ernestPuzzleDoorID(event.ObjectID) {
		return
	}
	tile := event.Object.Location()
	step, ok := puzzleDoorStep(event.Object)
	if !ok {
		return
	}
	position := event.Player.Location()
	var best *game.Location
	bestDistance := 0
	for _, direction := range []int{-1, 1} {
		x, y := tile.X+direction*step[0], tile.Y+direction*step[1]
		distance := max(abs(x-position.X), abs(y-position.Y))
		if best == nil || distance < bestDistance {
			dest := game.Location{X: x, Y: y, Z: tile.Z}
			best, bestDistance = &dest, distance
		}
	}
	event.Destination = best
}

func (e *ernest) exitSecretRoom(player *game.Player) {
	if player.Location().X >= secretRoomExitX {
		return
	}
	player.SendMessage("The lever opens the secret door!")
	game.MovePlayerTo(player, game.Location{
		X: secretRoomExitX, Y: player.Location().Y, Z: 0,
	})
}

// claimPuzzleLadder claims the basement/secret-room
// ladders through the ladders module's content hook.
func (e *ernest) claimPuzzleLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if request.ObjectID != ladderUpID && request.ObjectID != ladderDownID {
		return
	}
	e.syncLevers(request.Player, 0)
	destination := game.Location{X: 3117, Y: 9754, Z: 0}
	eventName := "ladders:climbDown"
	if request.ObjectID == ladderUpID {
		destination = game.Location{X: 3092, Y: 3362, Z: 0}
		eventName = "ladders:climbUp"
	}
	e.api.EmitCustomEvent(eventName, &ladders.ClimbEvent{
		Player: request.Player, Destination: &destination,
	})
	request.Handled = true
}

// ---- compost / fountain ----

func ernestBite(player *game.Player, message string) {
	if message != "" {
		player.SendMessage(message)
	}
	if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(1, game.HitMaskRed)})
	}
}

func (e *ernest) searchCompost(player *game.Player) {
	player.SendMessage("You find nothing but rotting vegetables. Perhaps a spade would help.")
}

func (e *ernest) digCompost(player *game.Player) {
	if !ernestHeld(player, spadeItemID) {
		e.searchCompost(player)
		return
	}
	if e.actions[player] != nil {
		return
	}
	token := &ernestAction{}
	e.actions[player] = token
	player.PerformAnimation(830, 0)
	player.SendMessage("You dig through the compost...")
	e.later(player, 3, func() {
		if e.actions[player] != token {
			return
		}
		delete(e.actions, player)
		if ernestHeld(player, ernestKeyItemID) {
			player.SendMessage("... but you find nothing of interest.")
			return
		}
		if player.Inventory().IsFull() {
			player.SendMessage("You need a free inventory slot.")
			return
		}
		player.Inventory().Adds(ernestKeyItemID, 1)
		player.SendMessage("... and find a small key.")
	})
}

func (e *ernest) searchFountain(player *game.Player) {
	if e.actions[player] != nil {
		return
	}
	if ernestHeld(player, pressureGaugeItemID) {
		player.SendMessage("There is nothing else in the fountain.")
		return
	}
	token := &ernestAction{}
	e.actions[player] = token
	player.PerformAnimation(881, 0)
	e.later(player, 1, func() {
		if e.actions[player] != token {
			return
		}
		delete(e.actions, player)
		chain := game.NewDialogueChainBuilder().
			Add(game.NewPlayerDialogue(0, "There seems to be a pressure gauge in here...")).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				if attrInt(player.GetAttribute(ernestFountainAttr)) != 1 {
					ernestBite(player, "Something in the water bites you.")
					if manager := player.GetDialogueManager(); manager != nil {
						manager.StartDialogues(game.NewDialogueChainBuilder().
							Add(game.NewPlayerDialogue(0,
								"... and a lot of piranhas! I can't get the gauge out.")))
					}
					return
				}
				if !ernestHeld(player, pressureGaugeItemID) && !player.Inventory().IsFull() {
					player.Inventory().Adds(pressureGaugeItemID, 1)
					player.SendMessage("You get the pressure gauge from the fountain.")
				} else if player.Inventory().IsFull() {
					player.SendMessage("You need a free inventory slot.")
				}
				if manager := player.GetDialogueManager(); manager != nil {
					manager.Reset()
				}
				if sender := bkfSenderOf(player); sender != nil {
					sender.SendInterfaceRemoval()
				}
			})))
		if manager := player.GetDialogueManager(); manager != nil {
			manager.StartDialogues(chain)
		}
	})
}

func (e *ernest) feedFountain(player *game.Player, poisoned bool) {
	item := fishFoodItemID
	if poisoned {
		item = poisonedFishFoodItemID
	}
	if !ernestHeld(player, item) || e.actions[player] != nil {
		return
	}
	token := &ernestAction{}
	e.actions[player] = token
	player.Inventory().DeleteNumber(item, 1)
	player.PerformAnimation(881, 0)
	kind := ""
	if poisoned {
		kind = "poisoned "
	}
	player.SendMessage("You pour the " + kind + "fish food into the fountain.")
	if poisoned {
		player.SetAttribute(ernestFountainAttr, 1)
	}
	e.later(player, 2, func() {
		if e.actions[player] == token {
			player.SendMessage("The piranhas start eating the food...")
		}
	})
	e.later(player, 5, func() {
		if e.actions[player] != token {
			return
		}
		delete(e.actions, player)
		if poisoned {
			player.SendMessage("... then die and float to the surface.")
		} else {
			player.SendMessage("Now they seem hungrier than ever!")
		}
	})
}

func (e *ernest) poisonFishFood(player *game.Player) {
	if !ernestHeld(player, poisonItemID) || !ernestHeld(player, fishFoodItemID) {
		return
	}
	player.Inventory().DeleteNumber(fishFoodItemID, 1)
	player.Inventory().DeleteNumber(poisonItemID, 1)
	player.Inventory().Adds(poisonedFishFoodItemID, 1)
	player.SendMessage("You poison the fish food.")
}

// ---- object / item handlers ----

func (e *ernest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return ids[0] == id || ids[1] == id }
	if !has(poisonItemID) || !has(fishFoodItemID) {
		return
	}
	e.poisonFishFood(event.Player)
	event.Handled = true
}

func (e *ernest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case event.ObjectID == compostHeapID && event.ItemID == spadeItemID:
		e.digCompost(player)
		event.Handled = true
	case event.ObjectID == closetDoorID && event.ItemID == ernestKeyItemID:
		ernestCrossDoor(player, event.Location, &[2]int{1, 0})
		event.Handled = true
	case event.ObjectID == fountainID:
		switch event.ItemID {
		case fishFoodItemID:
			e.feedFountain(player, false)
		case poisonedFishFoodItemID:
			e.feedFountain(player, true)
		default:
			player.SendMessage("Something in the water bites you.")
			player.SendMessage("Ow!")
		}
		event.Handled = true
	}
}

func (e *ernest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player, objectID, location := event.Player, event.ObjectID, event.Location
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	if option == "" {
		option = strings.ToLower(event.Option)
	}

	if strings.Contains(option, "open") && e.useManorDoor(player, objectID, location) {
		event.Handled = true
		return
	}
	if index, ok := leverIndexByID[objectID]; ok {
		if event.ClickType == 2 {
			e.inspectLever(player, index)
		} else {
			e.useLever(player, index)
		}
		event.Handled = true
		return
	}
	if ernestPuzzleDoorID(objectID) {
		e.usePuzzleDoor(player, location, event.Object)
		event.Handled = true
		return
	}
	switch {
	case objectID == secretRoomLeverID && strings.Contains(option, "pull"):
		e.exitSecretRoom(player)
		event.Handled = true
	case objectID == compostHeapID && strings.Contains(option, "search"):
		if ernestHeld(player, spadeItemID) {
			e.digCompost(player)
		} else {
			e.searchCompost(player)
		}
		event.Handled = true
	case objectID == fountainID && strings.Contains(option, "search"):
		e.searchFountain(player)
		event.Handled = true
	case objectID == closetDoorID && strings.Contains(option, "open"):
		if !ernestHeld(player, ernestKeyItemID) {
			player.SendMessage("The door is locked.")
		} else {
			ernestCrossDoor(player, location, &[2]int{1, 0})
		}
		event.Handled = true
	case (objectID == bookcaseID || objectID == bookcase2ID) &&
		strings.Contains(option, "search"):
		player.SendMessage("You pull a book and the bookcase swings aside.")
		x := location.X - 1
		if player.Location().X < location.X {
			x = location.X + 1
		}
		game.MovePlayerTo(player, game.Location{X: x, Y: player.Location().Y, Z: location.Z})
		event.Handled = true
	}
}

// ---- login/logout, reward, register ----

func (e *ernest) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.leaveScene(event.Player)
	delete(e.actions, event.Player)
}

func (e *ernest) handleDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.leaveScene(event.Player)
	delete(e.actions, event.Player)
}

func (e *ernest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	e.syncLevers(player, attrInt(player.GetAttribute(ernestLeversAttr)))
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(ernestHandinVarbit,
			attrInt(player.GetAttribute(ernestHandinAttr)))
	}
}

func (e *ernest) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, ernestRewardCoins)
	if !opts.experience() {
		return
	}
	e.api.EmitCustomEvent(questrewardlamps.GiveEventName, &questrewardlamps.GiveRequest{
		Player: p, Lamp: "ERNEST_THE_CHICKEN", Count: 1,
	})
}

func registerErnestTheChicken(rt *runtime, api *plugins.Api) *ernest {
	jingle := ernestJingle
	scrollItem := featherItemID
	e := &ernest{
		rt: rt, api: api,
		scenes:  make(map[*game.Player]*ernestScene),
		actions: make(map[*game.Player]*ernestAction),
	}
	rt.ernest = e
	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "ernest_the_chicken",
		Name:            "Ernest the Chicken",
		VarpID:          ernestVarp,
		HasVarp:         true,
		StartedValue:    intPtr(ernestStageStarted),
		CompletionValue: intPtr(ernestStageComplete),
		VarpValue: func(stage int, p *game.Player) int {
			if stage == ernestStageOddenstein &&
				attrInt(p.GetAttribute(ernestTransformedAttr)) != 0 {
				return ernestStageComplete
			}
			return stage
		},
		QuestPoints:        4,
		CompletionJingleID: &jingle,
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "300 Coins",
		OtherRewards:       []string{"An antique lamp giving 500 XP"},
		BuildJournal:       e.journal,
		OnReward:           e.onReward,
	})
	api.PersistAttribute(ernestFountainAttr, 0)
	api.PersistAttribute(ernestHandinAttr, 0)
	api.PersistAttribute(ernestTransformedAttr, 0)
	api.PersistAttribute(ernestLeversAttr, 0)
	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnCustomEvent("npc-dialogue:hook", e.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", e.handleLine)
	api.OnCustomEvent("npc-dialogue:action", e.handleAction)
	api.OnCustomEvent("ladders:climb", e.claimPuzzleLadder)
	api.OnCustomEvent("door:toggle", e.handleManorDoorToggle)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": e.handleOddensteinTalk,
	})
	api.OnObjectRoute(e.routePuzzleDoor)
	api.OnObjectRoute(e.routeClosetDoor)
	api.OnObjectRoute(e.routeManorDoor)
	api.OnPlayerLogin(e.handleLogin)
	api.OnPlayerLogout(e.handleLogout)
	api.OnPlayerDisconnect(e.handleDisconnect)
	api.OnItemOnItem(e.handleItemOnItem, nil)
	api.OnItemOnObject(e.handleItemOnObject, nil)
	api.OnObjectInteraction(e.handleObjectInteraction)
	return e
}
