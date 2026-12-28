package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Haunted Mine (HauntedMine.Quest.js, 1,224 lines,
// members). A Saradominist Zealot outside the Abandoned
// Mine sends the player after the Salve crystals: steal
// his key, send a glowing fungus across the mine-cart
// track by lever puzzle, open the water valve before the
// mischievous ghost shuts it, ride the lift down, kill
// Treus Dayth, take the crystal-mine key and cut a salve
// shard. Words come from the "Haunted Mine" transcript
// page.
//
// Stages (varp 382 "hauntedmine"; sibling state varp 383
// "hauntedmine_bits"): 1 started, 3 second entrance
// found, 5 lift down, 7 Dayth room, 8 Treus appeared, 9
// Treus killed, 10 crystal-mine key taken, 11 shard
// cut/complete. Legacy saves (old mapping 1-8) migrate
// once on login under "haunted-mine:schema". The
// lever/cart/lift sub-state persists in
// "quest.haunted_mine.bits" and mirrors to varbits
// 2393-2397; lever varbits 2385-2392 carry the points.
//
// Requirements: Priest in Peril and 35 Crafting.
// Rewards: 2 Quest points, 22,000 Strength XP, a salve
// shard, and the ability to make the Salve amulet.
//
// Gaps (upstream's own, kept): the Zealot pickpocket /
// post-quest key-back lines are not in the transcript
// dump (pickpocketing gives the key silently; a completed
// player replays the after-killing-Treus variant);
// walking the fungus out the main stairs reuses the
// cart-tunnel crumble line; a few system lines are
// authored (unpowered lift, Agility/chisel/Crafting and
// full-inventory refusals); damp tinderboxes never dry;
// the level-4 chisel crate has no placement, so the
// chisel must be brought.
// Go-side gap: no region-loaded hook exists yet, so the
// flooded-channel clipping fix (one BLOCKED tile at
// 2725,4453) cannot be installed; that crossing tile
// stays clipped until the seam lands.

const (
	hmPage      = "Haunted Mine"
	hmStartHook = "quest:haunted-mine:start"

	hmZealotNPC   = 3611
	hmTreusNPC    = 3616
	hmKeyNPC      = 3619 // innocent-looking key
	hmGhostNPC    = 3627
	hmMineCartNPC = 3610 // moving cart actor (tutorial)
	hmZealotsKey  = 4078
	hmFungusItem  = 4075
	hmCrystalKey  = 4077
	hmSalveShard  = 4082
	hmSalveAmulet = 4081
	hmChisel      = 1755
	hmTinderbox   = 590
	hmDampTinder  = 4073
	hmDoorOpenSnd = 62

	hmClimbCartObject   = 4918
	hmWaterValveObject  = 4924
	hmFloodedLiftObject = 4942
	hmDaythStairsObject = 4971
	hmSearchCartObject  = 4974
	hmPointsObject      = 4949
	hmBossDoorObject    = 4962
	hmCrystalExitObject = 29333

	hmVarp            = 382
	hmVarbitLiftOnce  = 2393
	hmVarbitLiftNow   = 2394
	hmVarbitBeginCart = 2395
	hmVarbitEndCart   = 2396
	hmVarbitHeardKey  = 2397

	hmStageStarted   = 1
	hmStageSecond    = 3
	hmStageLiftDown  = 5
	hmStageTreusRoom = 7
	hmStageTreusSeen = 8
	hmStageTreusDead = 9
	hmStageKeyTaken  = 10
	hmStageComplete  = 11

	hmBitsAttr   = "quest.haunted_mine.bits"
	hmSchemaAttr = "haunted-mine:schema"
	hmSchemaVer  = 1
	hmLeversAttr = "haunted-mine:levers"

	hmBitFungusCartStart = 1 << 0
	hmBitFungusCartEnd   = 1 << 1
	hmBitValveKeyUsed    = 1 << 2
	hmBitValveOpen       = 1 << 3
	hmBitLiftPoweredOnce = 1 << 4
	hmBitReachedDepths   = 1 << 5
	hmBitGhostSeen       = 1 << 6
	hmBitPuzzleStarted   = 1 << 7
	hmBitCartTutorial    = 1 << 8

	hmAgilityCartReq   = 15
	hmCraftingShardReq = 35
	hmCraftingStartReq = 35
	hmGhostCloseTicks  = 21
	hmGhostAppearTicks = 20
	hmLiftMessageTicks = 4

	// Interface 144 is the points/track panel; component
	// 155 is its Start button. The mount is the modern
	// main modal (161:16).
	hmPointsGroup       = 144
	hmPointsTargetUID   = (161 << 16) | 16
	hmPointsStartButton = (hmPointsGroup << 16) | 155
)

var (
	hmCartTunnels = map[int]bool{
		4913: true, 4914: true, 4915: true, 4920: true,
		4921: true, 4922: true, 29332: true, 29333: true,
	}
	hmMineExits = map[int]bool{
		4920: true, 4921: true, 4922: true, 29333: true, 4923: true,
	}
	hmMineEntrances = map[int]bool{
		4913: true, 4914: true, 4915: true, 4919: true,
	}
	hmFungusObjects   = map[int]bool{4932: true, 4933: true}
	hmCrystalObjects  = map[int]bool{4926: true, 4927: true, 4928: true}
	hmLiftDownObjects = map[int]bool{4937: true, 4938: true, 4940: true}
	hmLeverObjects    = map[int]bool{
		4950: true, 4951: true, 4952: true, 4953: true, 4954: true,
		4955: true, 4956: true, 4957: true, 4959: true, 4960: true,
		4961: true,
	}
	hmLargeDoors = map[int]bool{4963: true, 4964: true}

	// Levers A-H toggle their junction varbit; the
	// physical A/B levers are crossed in the cache.
	hmLeverVarbitByObject = map[int]int{
		4950: 2385, 4951: 2386, 4952: 2387, 4953: 2388,
		4954: 2389, 4955: 2390, 4956: 2391, 4957: 2392,
	}
	// The lever route: A, B, E and I on; C, D, J, K off.
	hmLeverSolution = map[int]int{
		2386: 1, 2385: 1, 2387: 0, 2388: 0,
		2389: 1, 2390: 1, 2391: 0, 2392: 0,
	}

	hmCartStartTile = game.Location{X: 2778, Y: 4506, Z: 0}
	hmCartEndTile   = game.Location{X: 2774, Y: 4537, Z: 0}
	hmLiftRoomTile  = game.Location{X: 2807, Y: 4492, Z: 0}
	hmTreusTile     = game.Location{X: 2788, Y: 4458, Z: 0}
	hmGhostStart    = game.Location{X: 2802, Y: 4516, Z: 0}
	hmGhostValve    = game.Location{X: 2807, Y: 4496, Z: 0}

	// Same-plane ladder landings the generic climb links
	// cannot pair: tile -> {up, down} destinations.
	hmLadderLinks = map[[2]int]hmClimbLink{
		{3422, 9625}: {down: &game.Location{X: 2783, Y: 4569}},
		{2782, 4569}: {up: &game.Location{X: 3421, Y: 9625}},
		{2798, 4567}: {down: &game.Location{X: 2734, Y: 4504}},
		{2734, 4503}: {up: &game.Location{X: 2798, Y: 4568}},
		{2725, 4486}: {down: &game.Location{X: 2789, Y: 4487}},
		{2789, 4486}: {up: &game.Location{X: 2725, Y: 4487}},
		{3413, 9633}: {down: &game.Location{X: 2772, Y: 4577}},
		{2797, 4599}: {down: &game.Location{X: 2733, Y: 4534}},
		{2733, 4535}: {up: &game.Location{X: 2798, Y: 4599}},
		{2710, 4540}: {down: &game.Location{X: 2774, Y: 4539}},
		{2774, 4540}: {up: &game.Location{X: 2710, Y: 4539}},
		{2732, 4529}: {down: &game.Location{X: 2796, Y: 4528}},
	}
	hmStairLinks = map[string]hmClimbLink{
		"4971:2746,4436": {down: &game.Location{X: 2811, Y: 4454}},
		"4971:2692,4436": {down: &game.Location{X: 2758, Y: 4454}},
		"4973:2812,4452": {up: &game.Location{X: 2750, Y: 4437}},
	}
	hmLegacyStage = map[int]int{
		1: 1, 2: 1, 3: 3, 4: 3, 5: 8, 6: 9, 7: 10, 8: 11,
	}
)

type hmClimbLink struct {
	up, down *game.Location
}

// Zealot and inside-the-mine variants.
const (
	hmVStart          = "starting-out"
	hmVTalkAgain      = "starting-out-talking-to-the-zealot-again"
	hmVSecondEntrance = "starting-out-talking-to-the-zealot-after-finding-the-second-entrance"
	hmVMetTreus       = "starting-out-talking-to-the-zealot-after-encountering-treus-dayth"
	hmVKilledTreus    = "starting-out-talking-to-the-zealot-after-killing-treus-dayth"
	hmVFungusPick     = "inside-the-mine-picking-the-glowing-fungus"
	hmVFungusDrop     = "inside-the-mine-dropping-the-glowing-fungus"
	hmVFungusExit     = "inside-the-mine-exiting-the-mine-via-the-cart-tunnel-with-the-glowing-fungus"
	hmVFungusTeleport = "inside-the-mine-teleporting-out-with-the-glowing-fungus"
	hmVLever          = "inside-the-mine-pulling-track-levers"
	hmVCartMoved      = "inside-the-mine-after-moving-the-cart-with-glowing-fungus-to-the-correct-position"
	hmVLargeDoor      = "inside-the-mine-attempting-to-open-the-large-door"
	hmVRetrieve       = "inside-the-mine-retrieving-the-glowing-fungus"
	hmVPlaceBack      = "inside-the-mine-retrieving-the-glowing-fungus-attempting-to-place-the-fungus-back-in-the-minecart"
	hmVValve          = "inside-the-mine-turning-the-water-valve"
	hmVGhostWins      = "inside-the-mine-mischievous-ghost-appearing-losing-the-race-to-the-ghost"
	hmVLift           = "inside-the-mine-taking-the-lift"
	hmVLiftTinderbox  = "inside-the-mine-taking-the-lift-if-the-player-has-a-tinderbox-in-their-inventory"
	hmVLiftNoFungus   = "inside-the-mine-taking-the-lift-going-down-to-the-sixth-level-without-the-fungus"
	hmVTakeKey        = "inside-the-mine-attempting-to-take-the-innocent-looking-key"
	hmVKeyWhileTreus  = "inside-the-mine-attempting-to-take-the-innocent-looking-key-trying-to-take-the-key-while-treus-dayth-is-present"
	hmVTreusKilled    = "inside-the-mine-upon-killing-treus-dayth"
	hmVTakeCrystalKey = "inside-the-mine-taking-the-crystal-mine-key"
	hmVKeyAgain       = "inside-the-mine-taking-the-crystal-mine-key-trying-to-take-the-key-again"
	hmVLeaveBefore    = "inside-the-mine-taking-the-crystal-mine-key-trying-to-leave-through-the-cart-tunnel-before-cutting-a-shard"
	hmVCut            = "inside-the-mine-chiseling-a-crystal-outcrop"
)

// Condition and action step ids.
const (
	hmCBeforeSixth   = "ZMc1L2"
	hmCAfterSixth    = "qfcjFk"
	hmCAfterValve    = "1XvLbS"
	hmCValveLocked   = "9rwlRu"
	hmCValveOpen     = "u2Bebu"
	hmCValveClosed   = "Pqa1M3"
	hmCNoLight       = "6VVRI1"
	hmCHasLight      = "cq3L1v"
	hmAReceiveFungus = "Rx786B"
	hmAKeyFloats     = "gGSELk"
	hmATreusAppears  = "jQG-HE"
	hmAValveOpened   = "TbCdkn"
	hmAComplete      = "mFurEC"
)

type hmSender interface {
	SendVarbit(id, value int)
	SendCameraReset()
	SendSound(soundID, volume, delay int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
}

func hmSenderOf(p *game.Player) hmSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(hmSender)
	return sender
}

type hauntedMine struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	liveTreus  map[*game.Player]*game.NPC
	liveGhost  map[*game.Player]*game.NPC
	ghostTimer map[*game.Player]any // p81Later cancel token
	liveCarts  map[*game.Player][]*game.NPC
}

func (h *hauntedMine) bits(p *game.Player) int { return p81Attr(p, hmBitsAttr) }

func (h *hauntedMine) hasBit(p *game.Player, bit int) bool {
	return h.bits(p)&bit != 0
}

func (h *hauntedMine) setBit(p *game.Player, bit int) {
	p.SetAttribute(hmBitsAttr, h.bits(p)|bit)
}

func (h *hauntedMine) clearBit(p *game.Player, bit int) {
	p.SetAttribute(hmBitsAttr, h.bits(p)&^bit)
}

func (h *hauntedMine) levers(p *game.Player) int { return p81Attr(p, hmLeversAttr) }

func (h *hauntedMine) leverOn(p *game.Player, varbitID int) bool {
	return h.levers(p)&(1<<(varbitID-2385)) != 0
}

func (h *hauntedMine) toggleLever(p *game.Player, varbitID int) {
	p.SetAttribute(hmLeversAttr, h.levers(p)^(1<<(varbitID-2385)))
	if sender := hmSenderOf(p); sender != nil {
		value := 0
		if h.leverOn(p, varbitID) {
			value = 1
		}
		sender.SendVarbit(varbitID, value)
	}
}

func (h *hauntedMine) leversSolved(p *game.Player) bool {
	for varbitID, value := range hmLeverSolution {
		on := 0
		if h.leverOn(p, varbitID) {
			on = 1
		}
		if on != value {
			return false
		}
	}
	return true
}

func (h *hauntedMine) migrateSave(p *game.Player) {
	if p81Attr(p, hmSchemaAttr) >= hmSchemaVer {
		return
	}
	stage := h.quest.GetStage(p)
	if migrated, ok := hmLegacyStage[stage]; ok && migrated != stage {
		h.quest.SetStage(p, migrated)
	}
	p.SetAttribute(hmSchemaAttr, hmSchemaVer)
}

func hmHasFungus(p *game.Player) bool     { return p81Has(p, hmFungusItem, 1) }
func hmHasCrystalKey(p *game.Player) bool { return p81Has(p, hmCrystalKey, 1) }

func (h *hauntedMine) liftPowered(p *game.Player) bool {
	return h.hasBit(p, hmBitValveOpen) || h.hasBit(p, hmBitLiftPoweredOnce)
}

// giveItem adds one item, dropping it at the player's
// feet when there is no space.
func hmGiveItem(p *game.Player, itemID int) {
	if p81FreeSlots(p) > 0 {
		p81Give(p, itemID, 1)
		return
	}
	p81Drop(p, itemID, 1, p.Location())
	p.SendMessage("You don't have enough inventory space, so it drops to the ground.")
}

func (h *hauntedMine) sendStateVarps(p *game.Player) {
	sender := hmSenderOf(p)
	if sender == nil {
		return
	}
	bit := func(b int) int {
		if h.hasBit(p, b) {
			return 1
		}
		return 0
	}
	sender.SendVarbit(hmVarbitLiftOnce, bit(hmBitLiftPoweredOnce))
	sender.SendVarbit(hmVarbitLiftNow, bit(hmBitValveOpen))
	sender.SendVarbit(hmVarbitBeginCart, bit(hmBitFungusCartStart))
	sender.SendVarbit(hmVarbitEndCart, bit(hmBitFungusCartEnd))
	heard := 0
	if h.quest.GetStage(p) >= hmStageStarted {
		heard = 1
	}
	sender.SendVarbit(hmVarbitHeardKey, heard)
	for varbitID := range hmLeverSolution {
		value := 0
		if h.leverOn(p, varbitID) {
			value = 1
		}
		sender.SendVarbit(varbitID, value)
	}
}

func (h *hauntedMine) play(p *game.Player, npcID int, variant string) {
	h.rt.startTranscript(p, npcID, hmPage, variant, nil)
}

// ---- Zealot dialogue ----

func (h *hauntedMine) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != hmZealotNPC {
		return nil
	}
	p := ctx.Player
	stage := h.quest.GetStage(p)
	if stage >= hmStageStarted {
		h.sendStateVarps(p)
	}
	variant := hmVStart
	switch {
	case stage >= hmStageTreusDead:
		variant = hmVKilledTreus // no post-quest variant
	case stage >= hmStageTreusSeen:
		variant = hmVMetTreus
	case stage >= hmStageSecond:
		variant = hmVSecondEntrance
	case stage >= hmStageStarted:
		variant = hmVTalkAgain
	}
	return plugins.DialogueVariant(variant)
}

func (h *hauntedMine) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case hmCBeforeSixth:
		return p81Answer(!h.hasBit(p, hmBitReachedDepths))
	case hmCAfterSixth:
		return p81Answer(h.hasBit(p, hmBitReachedDepths))
	case hmCAfterValve:
		return p81Answer(h.hasBit(p, hmBitValveKeyUsed) && !h.hasBit(p, hmBitReachedDepths))
	case hmCValveLocked:
		return p81Answer(!h.hasBit(p, hmBitValveKeyUsed))
	case hmCValveOpen:
		return p81Answer(h.hasBit(p, hmBitValveKeyUsed))
	case hmCValveClosed:
		return p81Answer(false)
	case hmCNoLight:
		return p81Answer(!p81Has(p, hmTinderbox, 1))
	case hmCHasLight:
		return p81Answer(p81Has(p, hmTinderbox, 1))
	}
	return nil
}

func (h *hauntedMine) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	h.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func (h *hauntedMine) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event == nil || event.Player == nil || event.NPCID != hmZealotNPC ||
		event.Hook != hmStartHook {
		return
	}
	p := event.Player
	if h.quest.GetStage(p) != 0 {
		return
	}
	if p.Skills().MaxLevel(game.SkillCrafting) < hmCraftingStartReq {
		event.End = true
		p.SendMessage("You need a Crafting level of at least 35 to start this quest.")
		return
	}
	if !h.questComplete(p, "priest_in_peril") {
		event.End = true
		p.SendMessage("You must complete Priest in Peril to start this quest.")
		return
	}
	h.quest.SetStage(p, hmStageStarted)
	p.SetAttribute(hmSchemaAttr, hmSchemaVer)
	h.sendStateVarps(p)
}

// ---- Treus Dayth and the ghost ----

func (h *hauntedMine) spawnTreus(p *game.Player) {
	if h.liveTreus[p] != nil {
		return
	}
	treus := h.api.SpawnNpc(hmTreusNPC, hmTreusTile, p)
	if treus == nil {
		return
	}
	treus.SetOwnerOnly(true)
	if coordinator := treus.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(6)
	}
	h.liveTreus[p] = treus
	treus.PerformAnimation(1437, 0)
	h.scenes.Camera(p, CameraTile{X: 2788, Y: 4454, Height: 400},
		CameraTile{X: 2788, Y: 4458, Height: 80}, CameraRates{Rate: 0, Rate2: 100})
	h.scenes.Later(p, 2, func() {
		h.scenes.Camera(p, CameraTile{X: 2788, Y: 4454, Height: 400},
			CameraTile{X: 2788, Y: 4455, Height: 80}, CameraRates{Rate: 1, Rate2: 50})
	})
	h.scenes.Later(p, 4, func() {
		h.scenes.Camera(p, CameraTile{X: 2782, Y: 4455, Height: 800},
			CameraTile{X: 2788, Y: 4455, Height: 80}, CameraRates{Rate: 1, Rate2: 50})
	})
	h.scenes.Later(p, 10, func() {
		if sender := hmSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
	})
}

func (h *hauntedMine) removeTreus(p *game.Player) {
	if treus := h.liveTreus[p]; treus != nil {
		h.api.RemoveNpc(treus)
	}
	delete(h.liveTreus, p)
	if sender := hmSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (h *hauntedMine) stopGhost(p *game.Player) {
	if token := h.ghostTimer[p]; token != nil {
		h.rt.p81Cancel(token)
		delete(h.ghostTimer, p)
	}
	h.scenes.Cancel(p)
	if ghost := h.liveGhost[p]; ghost != nil {
		h.api.RemoveNpc(ghost)
	}
	delete(h.liveGhost, p)
}

// hmGhostPath: 15 tiles north, then 5 diagonal steps to
// the valve.
func hmGhostPath() []game.Location {
	var path []game.Location
	diagonalStartY := hmGhostValve.Y + 5
	for y := hmGhostStart.Y - 1; y >= diagonalStartY; y-- {
		path = append(path, game.Location{X: hmGhostStart.X, Y: y, Z: 0})
	}
	for step := 1; step <= 5; step++ {
		path = append(path, game.Location{
			X: hmGhostStart.X + step, Y: diagonalStartY - step, Z: 0,
		})
	}
	return path
}

func (h *hauntedMine) spawnGhost(p *game.Player) {
	ghost := p81SpawnOwner(h.api, hmGhostNPC, hmGhostStart, p)
	if ghost == nil {
		return
	}
	h.liveGhost[p] = ghost
	ghost.ForceChat("Ooooo Wooooo Woo")
	ghost.PerformAnimation(5478, 0)
	for index, tile := range hmGhostPath() {
		index, tile := index, tile
		h.scenes.Later(p, index+1, func() {
			if h.liveGhost[p] != ghost {
				return
			}
			p81MoveNPC(ghost, tile)
			if index%4 == 3 {
				anim := 5795
				if index%8 == 3 {
					anim = 5794
				}
				ghost.PerformAnimation(anim, 0)
			}
		})
	}
}

// scheduleGhost starts the valve race.
func (h *hauntedMine) scheduleGhost(p *game.Player) {
	h.stopGhost(p)
	h.spawnGhost(p)
	if !h.hasBit(p, hmBitGhostSeen) {
		h.setBit(p, hmBitGhostSeen)
	}
	token := &struct{}{}
	h.ghostTimer[p] = token
	h.rt.p81Later(token, hmGhostCloseTicks, func() { h.closeValve(p) })
}

// scheduleGhostSoon waits for the valve's own messages.
func (h *hauntedMine) scheduleGhostSoon(p *game.Player) {
	h.rt.p81Later(&struct{}{}, hmGhostAppearTicks, func() { h.scheduleGhost(p) })
}

func (h *hauntedMine) closeValve(p *game.Player) {
	delete(h.ghostTimer, p)
	if ghost := h.liveGhost[p]; ghost != nil {
		h.api.RemoveNpc(ghost)
	}
	delete(h.liveGhost, p)
	if !p.IsRegistered() || h.hasBit(p, hmBitReachedDepths) {
		return
	}
	h.clearBit(p, hmBitValveOpen)
	h.sendStateVarps(p)
	h.play(p, hmGhostNPC, hmVGhostWins)
}

func (h *hauntedMine) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != hmTreusNPC || event.Killer == nil {
		return
	}
	killer := event.Killer
	if h.liveTreus[killer] != event.NPC {
		return
	}
	delete(h.liveTreus, killer)
	if h.quest.GetStage(killer) < hmStageTreusDead {
		h.quest.SetStage(killer, hmStageTreusDead)
	}
	h.play(killer, hmTreusNPC, hmVTreusKilled)
}

// ---- NPC interactions ----

func (h *hauntedMine) pickpocketZealot(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hmZealotNPC {
		return false
	}
	p := event.Player
	if !h.quest.IsStarted(p) || h.quest.IsComplete(p) {
		return false
	}
	if h.hasBit(p, hmBitValveKeyUsed) || p81Has(p, hmZealotsKey, 1) {
		return false
	}
	hmGiveItem(p, hmZealotsKey)
	if sender := hmSenderOf(p); sender != nil {
		sender.SendVarbit(hmVarbitHeardKey, 1)
	}
	return true
}

func (h *hauntedMine) takeInnocentKey(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != hmKeyNPC {
		return false
	}
	p := event.Player
	switch {
	case hmHasCrystalKey(p) || h.quest.IsComplete(p):
		h.play(p, hmKeyNPC, hmVKeyAgain)
	case h.liveTreus[p] != nil:
		h.play(p, hmKeyNPC, hmVKeyWhileTreus)
	case h.quest.GetStage(p) >= hmStageTreusDead:
		hmGiveItem(p, hmCrystalKey)
		if h.quest.GetStage(p) < hmStageKeyTaken {
			h.quest.SetStage(p, hmStageKeyTaken)
		}
		h.play(p, hmKeyNPC, hmVTakeCrystalKey)
	default:
		h.play(p, hmKeyNPC, hmVTakeKey)
	}
	return true
}

// ---- transcript action steps ----

func (h *hauntedMine) handleDialogueAction(event *game.NpcDialogueActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Message steps keep their text; side effects only.
	if event.Kind == "message" {
		if event.StepID == hmAValveOpened {
			h.setBit(p, hmBitValveOpen)
			h.sendStateVarps(p)
			if !h.hasBit(p, hmBitReachedDepths) {
				h.scheduleGhostSoon(p)
			}
		}
		return
	}
	switch event.StepID {
	case hmAReceiveFungus:
		event.Handled = true
		h.clearBit(p, hmBitFungusCartStart)
		h.clearBit(p, hmBitFungusCartEnd)
		h.sendStateVarps(p)
		hmGiveItem(p, hmFungusItem)
	case hmAKeyFloats:
		event.Handled = true
		p.SendMessage(event.Text)
	case hmATreusAppears:
		event.Handled = true
		p.SendMessage(event.Text)
		h.spawnTreus(p)
		if h.quest.GetStage(p) < hmStageTreusSeen {
			h.quest.SetStage(p, hmStageTreusSeen)
		}
	case hmAComplete:
		event.Handled = true
		if !h.quest.IsComplete(p) && h.quest.GetStage(p) < hmStageKeyTaken {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You don't have enough inventory space to cut a shard.")
			return
		}
		// The outcrop stays cuttable after the quest.
		p81Give(p, hmSalveShard, 1)
		if !h.quest.IsComplete(p) {
			h.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- objects ----

// stepPast mirrors the player to the tile past a blocking
// object (the mine cart).
func hmStepPast(p *game.Player, location game.Location) {
	current := p.Location()
	dx := current.X - location.X
	dy := current.Y - location.Y
	var destination game.Location
	if absInt(dx) >= absInt(dy) {
		step := 1
		if dx < 0 {
			step = -1
		}
		destination = game.Location{X: location.X - step, Y: location.Y, Z: current.Z}
	} else {
		step := 1
		if dy < 0 {
			step = -1
		}
		destination = game.Location{X: location.X, Y: location.Y - step, Z: current.Z}
	}
	p81Move(p, destination)
}

func (h *hauntedMine) climbOverCart(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillAgility) < hmAgilityCartReq {
		p.SendMessage("You need an Agility level of 15 to climb over this cart.")
		return
	}
	hmStepPast(p, event.Location)
}

func (h *hauntedMine) pickFungus(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space to pick the fungus.")
		return
	}
	p81Give(p, hmFungusItem, 1)
	h.play(p, hmZealotNPC, hmVFungusPick)
}

func (h *hauntedMine) cutCrystal(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if !h.quest.IsComplete(p) &&
		(!h.quest.IsStarted(p) || h.quest.GetStage(p) < hmStageKeyTaken) {
		return
	}
	if !p81Has(p, hmChisel, 1) {
		p.SendMessage("You need a chisel to cut a shard from the crystal.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < hmCraftingShardReq {
		p.SendMessage("You need a Crafting level of 35 to cut a shard from the crystal.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space to cut a shard.")
		return
	}
	h.play(p, hmZealotNPC, hmVCut)
}

func (h *hauntedMine) pullLever(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	varbitID, ok := hmLeverVarbitByObject[event.ObjectID]
	if !ok {
		return
	}
	if !h.quest.IsStarted(p) || h.quest.IsComplete(p) ||
		h.quest.GetStage(p) >= hmStageLiftDown {
		return
	}
	event.Handled = true
	h.toggleLever(p, varbitID)
	p.SendMessage("You pull the lever. The old points creak into place.")
	h.tryMoveCart(p)
	h.play(p, hmZealotNPC, hmVLever)
}

func (h *hauntedMine) checkPointsSettings(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !h.quest.IsStarted(p) || h.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	if sender := hmSenderOf(p); sender != nil {
		sender.SendSubInterface(hmPointsTargetUID, hmPointsGroup, 0)
	}
}

func (h *hauntedMine) startPointsPuzzle(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !h.quest.IsStarted(p) || h.quest.IsComplete(p) {
		return false
	}
	h.setBit(p, hmBitPuzzleStarted)
	if !h.hasBit(p, hmBitCartTutorial) {
		h.startCartTutorial(p)
		return true
	}
	p.CloseInterface(hmPointsGroup)
	p.SendMessage("You start the track: pull the levers until the points line up.")
	h.tryMoveCart(p)
	return true
}

func (h *hauntedMine) spawnCart(p *game.Player, tile game.Location) *game.NPC {
	cart := p81SpawnOwner(h.api, hmMineCartNPC, tile, p)
	if cart != nil {
		h.liveCarts[p] = append(h.liveCarts[p], cart)
	}
	return cart
}

func (h *hauntedMine) removeCarts(p *game.Player) {
	for _, cart := range h.liveCarts[p] {
		if cart.IsRegistered() {
			h.api.RemoveNpc(cart)
		}
	}
	delete(h.liveCarts, p)
}

// startCartTutorial plays the captured interface-144
// tutorial: two cart actors, camera at each track end.
func (h *hauntedMine) startCartTutorial(p *game.Player) {
	h.setBit(p, hmBitCartTutorial)
	h.scenes.Camera(p, CameraTile{X: 2777, Y: 4511, Height: 400},
		CameraTile{X: 2778, Y: 4506, Height: 100}, CameraRates{Rate: 0, Rate2: 100})
	first := h.spawnCart(p, game.Location{X: 2778, Y: 4507, Z: 0})
	if first != nil && first.MovementQueue() != nil {
		first.MovementQueue().AddSteps(game.Location{X: 2778, Y: 4510, Z: 0})
	}
	h.scenes.Later(p, 2, func() {
		h.scenes.Camera(p, CameraTile{X: 2777, Y: 4514, Height: 400},
			CameraTile{X: 2778, Y: 4509, Height: 100}, CameraRates{Rate: 1, Rate2: 10})
	})
	h.scenes.Later(p, 5, func() {
		if first != nil && first.IsRegistered() {
			h.api.RemoveNpc(first)
		}
		h.scenes.Camera(p, CameraTile{X: 2776, Y: 4539, Height: 400},
			CameraTile{X: 2779, Y: 4535, Height: 100}, CameraRates{Rate: 0, Rate2: 100})
		second := h.spawnCart(p, game.Location{X: 2779, Y: 4535, Z: 0})
		if second != nil && second.MovementQueue() != nil {
			second.MovementQueue().AddSteps(game.Location{X: 2776, Y: 4535, Z: 0})
		}
		h.scenes.Later(p, 1, func() {
			h.scenes.Camera(p, CameraTile{X: 2776, Y: 4539, Height: 400},
				CameraTile{X: 2776, Y: 4535, Height: 100}, CameraRates{Rate: 1, Rate2: 10})
		})
	})
	h.scenes.Later(p, 9, func() {
		h.removeCarts(p)
		if sender := hmSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
		p.CloseInterface(hmPointsGroup)
		h.play(p, hmZealotNPC, hmVCartMoved)
		h.tryMoveCart(p)
	})
}

// tryMoveCart sends a loaded cart across once the panel
// is started and the levers match.
func (h *hauntedMine) tryMoveCart(p *game.Player) bool {
	if !h.hasBit(p, hmBitPuzzleStarted) {
		return false
	}
	if !h.hasBit(p, hmBitFungusCartStart) || h.hasBit(p, hmBitFungusCartEnd) {
		return false
	}
	if !h.leversSolved(p) {
		return false
	}
	h.clearBit(p, hmBitFungusCartStart)
	h.setBit(p, hmBitFungusCartEnd)
	h.sendStateVarps(p)
	h.play(p, hmZealotNPC, hmVCartMoved)
	return true
}

func hmObjectTile(event *plugins.ObjectInteractionEvent) game.Location {
	if event.Object != nil {
		return event.Object.Location()
	}
	return event.Location
}

func (h *hauntedMine) searchCart(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	atEnd := hmObjectTile(event) == hmCartEndTile
	laden := h.hasBit(p, hmBitFungusCartStart)
	if atEnd {
		laden = h.hasBit(p, hmBitFungusCartEnd)
	}
	if !laden {
		return
	}
	event.Handled = true
	h.play(p, hmZealotNPC, hmVRetrieve)
}

func (h *hauntedMine) turnValve(event *plugins.ObjectInteractionEvent) {
	event.Handled = true
	h.play(event.Player, hmZealotNPC, hmVValve)
}

func (h *hauntedMine) useKeyOnValve(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	if h.hasBit(p, hmBitValveKeyUsed) {
		return
	}
	p81Delete(p, hmZealotsKey, 1)
	h.setBit(p, hmBitValveKeyUsed)
	h.play(p, hmZealotNPC, hmVValve)
}

func (h *hauntedMine) takeLiftDown(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if !h.liftPowered(p) {
		p.SendMessage("The lift doesn't seem to be working. Water must need to flow through the mechanism.")
		return
	}
	if !hmHasFungus(p) {
		h.play(p, hmZealotNPC, hmVLiftNoFungus)
		return
	}
	h.stopGhost(p)
	h.setBit(p, hmBitReachedDepths)
	h.setBit(p, hmBitLiftPoweredOnce)
	h.clearBit(p, hmBitValveOpen)
	h.sendStateVarps(p)
	if h.quest.GetStage(p) < hmStageLiftDown {
		h.quest.SetStage(p, hmStageLiftDown)
	}
	h.play(p, hmZealotNPC, hmVLift)
	if p81Has(p, hmTinderbox, 1) {
		p81Delete(p, hmTinderbox, 1)
		p81Give(p, hmDampTinder, 1)
		h.rt.p81Later(&struct{}{}, hmLiftMessageTicks, func() {
			h.play(p, hmZealotNPC, hmVLiftTinderbox)
		})
	}
	// LocTeleports owns the movement; leave unhandled.
	event.Handled = false
}

// handleCartTunnel marks the second entrance on the way
// in and crumbles a carried fungus on the way out, then
// lets LocTeleports move the player.
func (h *hauntedMine) handleCartTunnel(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !hmCartTunnels[event.ObjectID] && !hmMineEntrances[event.ObjectID] &&
		!hmMineExits[event.ObjectID] {
		return
	}
	stage := h.quest.GetStage(p)
	if hmMineEntrances[event.ObjectID] && stage >= hmStageStarted && stage < hmStageSecond {
		h.quest.SetStage(p, hmStageSecond)
	}
	if !hmMineExits[event.ObjectID] {
		return
	}
	if event.ObjectID == hmCrystalExitObject &&
		h.quest.GetStage(p) >= hmStageKeyTaken && !h.quest.IsComplete(p) {
		event.Handled = true
		h.play(p, hmZealotNPC, hmVLeaveBefore)
		return
	}
	if !hmHasFungus(p) {
		return
	}
	p81Delete(p, hmFungusItem, 1)
	h.play(p, hmZealotNPC, hmVFungusExit)
}

// claimHauntedLadder claims the same-plane ladders
// before the generic climb links guess.
func (h *hauntedMine) claimHauntedLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Object == nil {
		return
	}
	location := request.Object.Location()
	down := false
	if definition := h.api.ObjectDefinition(request.ObjectID, request.Player); definition != nil {
		for _, action := range definition.Interactions() {
			if strings.Contains(strings.ToLower(action), "down") {
				down = true
			}
		}
	}
	link, ok := hmStairLinks[itoa(request.ObjectID)+":"+itoa(location.X)+","+itoa(location.Y)]
	if !ok {
		link, ok = hmLadderLinks[[2]int{location.X, location.Y}]
		if !ok {
			return
		}
	}
	destination := link.up
	eventName := "ladders:climbUp"
	if down {
		destination = link.down
		eventName = "ladders:climbDown"
	}
	if destination == nil {
		return
	}
	request.Handled = true
	dest := *destination
	h.api.EmitCustomEvent(eventName, &ladders.ClimbEvent{
		Player: request.Player, Object: request.Object, Destination: &dest,
	})
}

func (h *hauntedMine) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == hmClimbCartObject:
		h.climbOverCart(event)
	case hmFungusObjects[event.ObjectID]:
		h.pickFungus(event)
	case hmCrystalObjects[event.ObjectID]:
		h.cutCrystal(event)
	case event.ObjectID == hmWaterValveObject:
		h.turnValve(event)
	case event.ObjectID == hmDaythStairsObject:
		if h.quest.IsStarted(p) && !h.quest.IsComplete(p) &&
			h.hasBit(p, hmBitReachedDepths) &&
			h.quest.GetStage(p) >= hmStageLiftDown &&
			h.quest.GetStage(p) < hmStageTreusRoom {
			h.quest.SetStage(p, hmStageTreusRoom)
		}
		// LocTeleports owns the descent.
	case event.ObjectID == hmFloodedLiftObject:
		event.Handled = true
		p81Move(p, hmLiftRoomTile)
	case hmLiftDownObjects[event.ObjectID]:
		h.takeLiftDown(event)
	case event.ObjectID == hmSearchCartObject:
		h.searchCart(event)
	case event.ObjectID == hmPointsObject:
		h.checkPointsSettings(event)
	case hmLeverObjects[event.ObjectID]:
		h.pullLever(event)
	default:
		h.handleCartTunnel(event)
	}
}

func (h *hauntedMine) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == hmZealotsKey && event.ObjectID == hmWaterValveObject {
		h.useKeyOnValve(event)
		return
	}
	if event.ItemID != hmFungusItem || event.ObjectID != hmSearchCartObject {
		return
	}
	event.Handled = true
	atEnd := event.Location == hmCartEndTile
	if event.Object != nil {
		atEnd = event.Object.Location() == hmCartEndTile
	}
	if atEnd || h.hasBit(p, hmBitFungusCartEnd) {
		h.play(p, hmZealotNPC, hmVPlaceBack)
		return
	}
	if h.hasBit(p, hmBitFungusCartStart) {
		return
	}
	p81Delete(p, hmFungusItem, 1)
	h.setBit(p, hmBitFungusCartStart)
	h.sendStateVarps(p)
	h.tryMoveCart(p)
}

// handleDoorToggle: the crystal-mine key unlocks the
// large doors; the boss door has no open variant and is
// swung out of the way here. Runs before Doors.
func (h *hauntedMine) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	if hmLargeDoors[event.ObjectID] {
		if h.hasKey(p, hmCrystalKey) {
			return // let Doors open the leaf normally
		}
		event.Handled = true
		h.play(p, hmZealotNPC, hmVLargeDoor)
		return
	}
	if event.ObjectID != hmBossDoorObject || event.Object == nil {
		return
	}
	event.Handled = true
	if manager := h.api.GetObjectManager(); manager != nil {
		manager.Deregister(event.Object, true)
	}
	if sender := hmSenderOf(p); sender != nil {
		sender.SendSound(hmDoorOpenSnd, 1, 0)
	}
}

// hasKey is KeyAvailability.hasKey: carried, or stored in
// a carried steel key ring.
func (h *hauntedMine) hasKey(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	h.api.EmitCustomEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

// ---- items ----

func (h *hauntedMine) dropFungus(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p81Delete(event.Player, hmFungusItem, 1)
	h.play(event.Player, hmZealotNPC, hmVFungusDrop)
	return true
}

func hmInsideMine(x, y int) bool {
	return (x >= 2600 && x <= 3020 && y >= 4300 && y <= 4720) ||
		(x >= 3300 && x <= 3520 && y >= 9500 && y <= 9750) ||
		(x >= 3340 && x <= 3560 && y >= 3140 && y <= 3310)
}

func (h *hauntedMine) crumbleOnTeleport(event *plugins.CanTeleportEvent) {
	if event == nil || event.Player == nil || !hmHasFungus(event.Player) {
		return
	}
	if hmInsideMine(event.Destination.X, event.Destination.Y) {
		return
	}
	p81Delete(event.Player, hmFungusItem, 1)
	h.play(event.Player, hmZealotNPC, hmVFungusTeleport)
}

// ---- lifecycle / journal / reward ----

func (h *hauntedMine) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	h.migrateSave(event.Player)
	h.rt.refreshQuestList(event.Player, false)
	h.sendStateVarps(event.Player)
}

func (h *hauntedMine) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	h.scenes.Cancel(p)
	h.removeCarts(p)
	h.stopGhost(p)
	h.removeTreus(p)
	if sender := hmSenderOf(p); sender != nil {
		sender.SendCameraReset()
		sender.CloseSubInterface((161 << 16) | 1)
	}
}

func (h *hauntedMine) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= hmStageComplete {
		return []string{
			"<str>I spoke to a Saradominist Zealot outside the abandoned Mort Ridge mines.</str>",
			"<str>I stole his key and made my way through the haunted mine.</str>",
			"<str>I used a glowing fungus to light the deepest level and defeated</str>",
			"<str>Treus Dayth, the ghost bound to guard the Salve crystals.</str>",
			"<str>I cut a shard from the crystal outcrop and completed the quest.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= hmStageStarted {
		lines := []string{
			"<str>I spoke to the Zealot outside the Abandoned Mine and agreed to help</str>",
			"<str>him reach the Salve crystals deep in the haunted mine.</str>",
			"",
		}
		switch {
		case stage < hmStageSecond:
			lines = append(lines,
				"I should pickpocket the <col=800000>Zealot</col> for his key, then",
				"find the second entrance into the mine.")
		case stage < hmStageLiftDown:
			lines = append(lines,
				"I should send a <col=800000>glowing fungus</col> across the mine cart track",
				"to light the deepest level.")
		case stage < hmStageTreusRoom:
			lines = append(lines,
				"I should take the <col=800000>lift</col> down into the flooded mine.")
		case stage < hmStageTreusDead:
			lines = append(lines,
				"I should defeat <col=800000>Treus Dayth</col> and take the key he guards.")
		case stage < hmStageKeyTaken:
			lines = append(lines,
				"I should take the <col=800000>crystal-mine key</col> from the crate.")
		default:
			lines = append(lines,
				"I should cut a shard from a <col=800000>crystal outcrop</col> with a chisel.")
		}
		return lines
	}
	return []string{
		"I can start this quest by talking to the <col=800000>Zealot</col> outside",
		"the <col=800000>Abandoned Mine</col>, south of the Mort Myre swamp.",
	}
}

func (h *hauntedMine) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillStrength, 22000)
}

func registerHauntedMine(rt *runtime, api *plugins.Api) *hauntedMine {
	h := &hauntedMine{
		rt: rt, api: api,
		liveTreus:  map[*game.Player]*game.NPC{},
		liveGhost:  map[*game.Player]*game.NPC{},
		ghostTimer: map[*game.Player]any{},
		liveCarts:  map[*game.Player][]*game.NPC{},
	}
	h.scenes = NewQuestScenes(api, SceneOptions{})
	api.PersistAttribute(hmBitsAttr)
	api.PersistAttribute(hmLeversAttr, 0)
	api.PersistAttribute(hmSchemaAttr, 0)
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "haunted_mine",
		Name:            hmPage,
		VarpID:          hmVarp,
		HasVarp:         true,
		StartedValue:    intPtr(hmStageStarted),
		CompletionValue: intPtr(hmStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillStrength, Amount: 22000, Label: "Strength"},
		},
		ScrollItemID: intPtr(hmSalveAmulet),
		OtherRewards: []string{
			"Ability to make the Salve amulet",
			"Access to the crystal outcrop shortcut",
			"Access to Tarn's Lair",
		},
		BuildJournal: h.buildJournal,
		OnReward:     h.grantReward,
	})

	noted := false
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			h.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			h.handleDialogueAction(event)
		}
	})
	api.OnCustomEvent("door:toggle", h.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", h.claimHauntedLadder)
	api.OnObjectInteraction(h.handleObjectInteraction)
	api.OnItemOnObject(h.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnInterfaceActionButton([]int{hmPointsStartButton}, h.startPointsPuzzle)
	api.OnItemActionNamed("Glowing fungus", map[string]plugins.ItemActionHandler{
		"Drop": h.dropFungus,
	}, nil)
	api.OnNpcInteraction("Zealot", map[string]plugins.NpcInteractionHandler{
		"Pickpocket": h.pickpocketZealot,
	})
	api.OnNpcInteraction("Innocent-looking key", map[string]plugins.NpcInteractionHandler{
		"Take": h.takeInnocentKey,
	})
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnCanTeleport(h.crumbleOnTeleport)
	api.OnPlayerLogin(h.handleLogin)
	api.OnPlayerLogout(h.handleLogout)
	return h
}
