package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Sleeping Giants (SleepingGiants.Quest.js, 997 lines;
// recording 96 evidence upstream). The words come from
// the "Sleeping Giants" transcript page; this file
// supplies the Kovac variant selector, the intro cutscene
// into the Giants' Foundry workshop (a per-player private
// area), the three tool repairs, the supply crate, and
// the tutorial-sword stage chain driven by the foundry's
// own giants-foundry:* custom events.
//
// Stages (saved; varbit 13902 "sleeping_giants" of varp
// 3428 shows the live values 0/15/20/25/30, tutorial
// progress in varbit 13903, repaired tools in varbits
// 13904-13906): 1 started, 2 tools repaired, 3 commission
// (Flat Broad sword), 4 crate looted, 5 crucible full, 6
// mould set, 7 poured, 9 preform taken, 10 hammered, 11
// ground, 12 polished, 13 complete. Requirement: 15
// Smithing to strike the surface Hill Giant. Rewards: 1
// QP, 6,000 Smithing XP, access to the Giants' Foundry.
//
// The foundry minigame itself is a separate plugin
// upstream and is not ported yet: this quest emits and
// answers the same giants-foundry:* events (access,
// mould-access, start-commission, step, tool-check,
// discard-preform, process, leave) with the typed payloads
// below, so the foundry port can plug in without touching
// the quest; until then the tutorial sword cannot be
// worked past the commission in real play. The
// player:movement-input / player:interaction-stop scene
// guards likewise have no Go producer yet and answer the
// map payload shape; player:world-input is live.

const (
	sgPage      = "Sleeping Giants"
	sgStartHook = "quest:sleeping-giants:start"

	sgHillGiantID = 11467 // "Strike" surface Kovac
	sgKovacID     = 11468
	sgKovac2ID    = 11469
	sgKovac3ID    = 11470
	sgKovac4ID    = 11472

	sgTripHammerID     = 44619
	sgGrindstoneID     = 44620
	sgPolishingWheelID = 44621
	sgLavaPoolID       = 44631
	sgWaterfallID      = 44632
	sgBucketPileID     = 33309
	sgCaveID           = 44635
	sgExitID           = 44636
	sgSupplyBoxID      = 44779 // giants_foundry_supply_box_multi

	sgOakLogsID       = 1521
	sgWoolID          = 1737 // a ball of wool will not do
	sgChiselID        = 1755
	sgHammerID        = 2347
	sgImcandoHammerID = 25644
	sgBucketID        = 1925
	sgBucketWaterID   = 1929

	sgVarpID           = 3428 // giants_foundry_main
	sgStageVarbit      = 13902
	sgTutorialVarbit   = 13903
	sgRepairedValue    = 2
	sgMetalFirstVarbit = 13931 // bronze..rune counts, 13931-13936
	sgQualityVarbit    = 13939
	sgCompletionVarbit = 13949
	sgMouldStateVarbit = 13914 // 2 poured, 3 cooled
	sgMouldCooled      = 3

	sgStageStarted       = 1
	sgStageToolsRepaired = 2
	sgStageCommission    = 3
	sgStageCrateLooted   = 4
	sgStageCrucibleFull  = 5
	sgStageMouldSet      = 6
	sgStagePoured        = 7
	sgStagePreformTaken  = 9
	sgStageHammered      = 10
	sgStageGround        = 11
	sgStagePolished      = 12
	sgStageComplete      = 13

	sgSmithingReq = 15

	sgIntroAttr    = "sleeping-giants:introduction"
	sgBitsAttr     = "quest.sleeping_giants.bits"
	sgTutorialAttr = "quest.sleeping_giants.tutorial"
	sgOborAttr     = "giant-lairs:obor-chests-opened"

	sgBitTripRepaired   = 1
	sgBitGrindRepaired  = 2
	sgBitPolishRepaired = 4
	sgBitBriefed        = 8  // heard "all the tools repaired / make a sword"
	sgBitMouldBriefed   = 16 // heard "set up a mould"
	sgBitCrateLooted    = 32
	sgBitMouldChecked   = 64 // Kovac looked over the mould
)

// Tutorial varbit values (only ever moves forward).
const (
	sgTutorialCommission    = 10
	sgTutorialCrateLooted   = 15
	sgTutorialFirstMetal    = 20
	sgTutorialCrucibleFull  = 25
	sgTutorialMouldBriefed  = 30
	sgTutorialMouldSet      = 35
	sgTutorialMouldChecked  = 40
	sgTutorialPoured        = 45
	sgTutorialPreformTaken  = 50
	sgTutorialPreformBroken = 55
	sgTutorialDiscarded     = 60
	sgTutorialHandedIn      = 65
)

var sgKovacIDs = map[int]bool{
	sgKovacID: true, sgKovac2ID: true, sgKovac3ID: true, sgKovac4ID: true,
}

// Broken-tool multi-loc parents resolving to the tool.
var sgRepairObjectIDs = map[int]int{
	43857: sgTripHammerID, 44773: sgTripHammerID,
	43860: sgGrindstoneID, 44774: sgGrindstoneID,
	43862: sgPolishingWheelID, 44775: sgPolishingWheelID,
}

var sgToolObjectIDs = map[int]bool{
	sgTripHammerID: true, sgGrindstoneID: true, sgPolishingWheelID: true,
}

var sgQuestObjectIDs = map[int]bool{
	sgTripHammerID: true, sgGrindstoneID: true, sgPolishingWheelID: true,
	sgLavaPoolID: true, sgWaterfallID: true, sgBucketPileID: true,
	sgCaveID: true, sgExitID: true, sgSupplyBoxID: true,
}

var sgNailIDs = []int{1539, 4819, 4820, 4821, 4822, 4823, 4824}

// The supply crate's metal: 20 items worth the crucible's
// 28 bars, 16 bronze and 12 iron.
var sgCrateItems = [][2]int{
	{2349, 8}, // bronze bar
	{2351, 6}, // iron bar
	{1375, 2}, // bronze battleaxe
	{1293, 2}, // iron longsword
	{1117, 1}, // bronze platebody
	{1115, 1}, // iron platebody
}

const sgCrateSlotsRequired = 20

// The Flat Broad sword (commission words Broad 4 and
// Flat 3, enum 4372).
var sgTutorialCommissionWords = []int{3, 4}

var sgSurfaceKovacTile = game.Location{X: 3362, Y: 3146, Z: 0}
var sgFoundryLanding = game.Location{X: 3366, Y: 11483, Z: 0}
var sgSurfaceReturn = game.Location{X: 3368, Y: 3152, Z: 0}

// 33309 is also the My Arm throne room's pile (2867,3934);
// only this one is ours.
var sgBucketPileTile = game.Location{X: 3361, Y: 11483, Z: 0}

var sgRepairVariantByTool = map[int]string{
	sgTripHammerID:     "what-is-this-a-workshop-for-giants-reparing-the-trip-hammer",
	sgGrindstoneID:     "what-is-this-a-workshop-for-giants-reparing-the-grindstone",
	sgPolishingWheelID: "what-is-this-a-workshop-for-giants-reparing-the-polishing-wheel",
}
var sgRepairBitByTool = map[int]int{
	sgTripHammerID: sgBitTripRepaired, sgGrindstoneID: sgBitGrindRepaired,
	sgPolishingWheelID: sgBitPolishRepaired,
}
var sgRepairVarbitByTool = map[int]int{
	sgTripHammerID: 13904, sgGrindstoneID: 13905, sgPolishingWheelID: 13906,
}

// Clicks that would route the player (or start an action)
// during the intro cutscene.
var sgSceneBlockedInput = map[string]bool{
	"move": true, "world_map_click": true, "npc_option": true,
	"object_option": true, "world_entity_option": true,
	"player_option": true, "ground_item_action": true,
	"item_on_player": true, "item_on_npc": true,
	"item_on_object": true, "item_on_ground": true,
	"spell_on_npc": true, "spell_on_player": true,
	"spell_on_object": true, "spell_on_ground": true,
}

// ---- giants-foundry:* event payloads ----

// GiantsFoundryPlayerEvent is the "giants-foundry:process"
// / "giants-foundry:leave" payload.
type GiantsFoundryPlayerEvent struct {
	Player *game.Player
}

// GiantsFoundryAccessEvent is the "giants-foundry:access"
// / "giants-foundry:mould-access" payload: the foundry
// asks, handlers set Allowed.
type GiantsFoundryAccessEvent struct {
	Player  *game.Player
	Allowed bool
}

// GiantsFoundryStartCommissionEvent is the
// "giants-foundry:start-commission" payload.
type GiantsFoundryStartCommissionEvent struct {
	Player   *game.Player
	Words    []int
	Tutorial bool
}

// GiantsFoundryStepEvent is the "giants-foundry:step"
// payload (metal-added, crucible-full, mould-set, poured,
// preform-taken, hammered, ground, finished).
type GiantsFoundryStepEvent struct {
	Player *game.Player
	Step   string
}

// GiantsFoundryToolCheckEvent is the
// "giants-foundry:tool-check" payload: a preform worked
// on the wrong tool or at the wrong temperature; a
// handler sets Stop to interrupt with Kovac's line.
type GiantsFoundryToolCheckEvent struct {
	Player           *game.Player
	RightTool        bool
	RightTemperature bool
	RequiredTool     int
	Tool             int
	Temperature      int
	Minimum          int
	Stop             bool
}

// GiantsFoundryDiscardPreformEvent is the
// "giants-foundry:discard-preform" payload.
type GiantsFoundryDiscardPreformEvent struct {
	Player          *game.Player
	PreserveQuality bool
}

// sgSender is the session surface the cutscene and fade
// use.
type sgSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func sgSenderOf(p *game.Player) sgSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(sgSender)
	return sender
}

// sgWorkshop is one player's foundry private area.
type sgWorkshop struct {
	area      *game.PrivateArea
	owner     *game.Player
	scene     bool
	kovac     *game.NPC
	walkID    int
	target    *game.Location
	walkTicks int
}

type sleepingGiants struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// Transient dialogue/workshop context (never persisted).
	repairTool    map[*game.Player]int
	repairHad     map[*game.Player]bool
	pendingRepair map[*game.Player]int
	workshops     map[*game.Player]*sgWorkshop
	surfaceKovacs map[*game.Player]*game.NPC
}

func (s *sleepingGiants) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// liveStage is what the client sees for a stage (varbit
// 13902).
func (s *sleepingGiants) liveStage(stage int, p *game.Player) int {
	switch {
	case stage >= sgStageComplete:
		return 30
	case stage >= sgStageCommission:
		return 25
	case stage >= sgStageToolsRepaired:
		if s.hasBit(p, sgBitBriefed) {
			return 20
		}
		return 15
	case stage >= sgStageStarted:
		if intro := p81Attr(p, sgIntroAttr); intro != 0 {
			return intro
		}
		return 15
	}
	return 0
}

// ---- persisted state ----

func (s *sleepingGiants) bits(p *game.Player) int { return p81Attr(p, sgBitsAttr) }

func (s *sleepingGiants) hasBit(p *game.Player, bit int) bool {
	return s.bits(p)&bit != 0
}

func (s *sleepingGiants) setBit(p *game.Player, bit int) {
	p.SetAttribute(sgBitsAttr, s.bits(p)|bit)
}

func (s *sleepingGiants) tutorial(p *game.Player) int {
	return p81Attr(p, sgTutorialAttr)
}

// setTutorial moves the tutorial varbit forward only.
func (s *sleepingGiants) setTutorial(p *game.Player, value int) {
	if s.tutorial(p) >= value {
		return
	}
	p.SetAttribute(sgTutorialAttr, value)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(sgTutorialVarbit, value)
	}
}

func sgFoundryVarbit(p *game.Player, varbit int) int {
	if sender := questSenderOf(p); sender != nil {
		return sender.GetVarbit(varbit)
	}
	return 0
}

func sgCrucibleTotal(p *game.Player) int {
	total := 0
	for metal := 0; metal < 6; metal++ {
		total += sgFoundryVarbit(p, sgMetalFirstVarbit+metal)
	}
	return total
}

func sgQuality(p *game.Player) int { return sgFoundryVarbit(p, sgQualityVarbit) }

func sgHasHammer(p *game.Player) bool {
	if p81Has(p, sgHammerID, 1) || p81Has(p, sgImcandoHammerID, 1) {
		return true
	}
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == sgImcandoHammerID
}

func sgNails(p *game.Player) int {
	total := 0
	for _, itemID := range sgNailIDs {
		total += p.Inventory().GetAmount(itemID)
	}
	return total
}

func sgRemoveNails(p *game.Player, amount int) {
	remaining := amount
	for _, itemID := range sgNailIDs {
		if remaining <= 0 {
			return
		}
		take := p.Inventory().GetAmount(itemID)
		if take > remaining {
			take = remaining
		}
		if take > 0 {
			p81Delete(p, itemID, take)
			remaining -= take
		}
	}
}

func sgHasRepairMaterials(p *game.Player, toolID int) bool {
	switch toolID {
	case sgTripHammerID:
		return p81Has(p, sgOakLogsID, 1) && sgNails(p) >= 5 && sgHasHammer(p)
	case sgGrindstoneID:
		return p81Has(p, sgChiselID, 1)
	default:
		return p81Has(p, sgOakLogsID, 2) && sgNails(p) >= 5 &&
			p81Has(p, sgWoolID, 1) && sgHasHammer(p)
	}
}

func sgConsumeRepairMaterials(p *game.Player, toolID int) {
	switch toolID {
	case sgTripHammerID:
		p81Delete(p, sgOakLogsID, 1)
		sgRemoveNails(p, 5)
	case sgGrindstoneID:
		// The chisel is kept.
	default:
		p81Delete(p, sgOakLogsID, 2)
		sgRemoveNails(p, 5)
		p81Delete(p, sgWoolID, 1)
	}
}

func (s *sleepingGiants) allRepaired(p *game.Player) bool {
	return s.hasBit(p, sgBitTripRepaired) &&
		s.hasBit(p, sgBitGrindRepaired) &&
		s.hasBit(p, sgBitPolishRepaired)
}

func (s *sleepingGiants) markRepaired(p *game.Player, toolID int) {
	s.setBit(p, sgRepairBitByTool[toolID])
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(sgRepairVarbitByTool[toolID], sgRepairedValue)
	}
	if s.allRepaired(p) {
		s.quest.SetStage(p, sgStageToolsRepaired)
	}
}

func (s *sleepingGiants) resetProgress(p *game.Player) {
	p.SetAttribute(sgBitsAttr, 0)
	p.SetAttribute(sgTutorialAttr, 0)
	p.SetAttribute(sgIntroAttr, 5)
}

// ---- workshop (private area) ----

func (s *sleepingGiants) later(key any, ticks int, fn func()) {
	s.rt.p81Later(key, ticks, fn)
}

func sgControls(p *game.Player, active bool) {
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(active)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
	if sender := questSenderOf(p); sender != nil {
		hide, lock := 0, 0
		if active {
			hide, lock = 2, 1
		}
		sender.SendVarbit(6719, hide)
		sender.SendVarbit(12393, lock)
	}
}

func sgCamera(p *game.Player, move, look []int) {
	sender := sgSenderOf(p)
	if sender == nil {
		return
	}
	if move != nil {
		sender.SendCameraMoveTo(move[0], move[1], move[2],
			protocol.CameraMotionRates(move[3], move[4], false))
	}
	if look != nil {
		sender.SendCameraLookAt(look[0], look[1], look[2],
			protocol.CameraMotionRates(look[3], look[4], false))
	}
}

func (s *sleepingGiants) placeTools(p *game.Player, workshop *sgWorkshop) {
	manager := s.api.GetObjectManager()
	if manager == nil {
		return
	}
	tools := []struct {
		id, x, y, face, parent int
	}{
		{sgTripHammerID, 3363, 11496, 3, 44773},
		{sgGrindstoneID, 3361, 11491, 0, 44774},
		{sgPolishingWheelID, 3362, 11484, 0, 44775},
	}
	for _, tool := range tools {
		objectID := tool.parent
		if s.hasBit(p, sgRepairBitByTool[tool.id]) {
			objectID = tool.id
		}
		object := game.NewGameObject(objectID,
			game.Location{X: tool.x, Y: tool.y, Z: 0}, 10, tool.face, workshop.area)
		manager.Register(object, true)
	}
}

func (s *sleepingGiants) enterWorkshop(p *game.Player) *sgWorkshop {
	if workshop := s.workshops[p]; workshop != nil && !workshop.area.Destroyed() {
		return workshop
	}
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(3328, 3391, 11456, 11519, 0),
	})
	workshop := &sgWorkshop{area: area, owner: p}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		no := false
		return &no
	}
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		if workshop.scene {
			no := false
			return &no
		}
		return nil
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.AsPlayer() == workshop.owner {
			s.emit("giants-foundry:process", &GiantsFoundryPlayerEvent{Player: workshop.owner})
		}
	}
	// SleepingWorkshop.postLeave: the owner's leave tears
	// the workshop down (PrivateArea's own postLeave only
	// removes and destroys).
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == workshop.owner {
			delete(s.workshops, workshop.owner)
			s.rt.p81Cancel(workshop)
			delete(s.pendingRepair, workshop.owner)
			s.emit("giants-foundry:leave", &GiantsFoundryPlayerEvent{Player: workshop.owner})
			sgControls(workshop.owner, false)
			workshop.owner.SetForceMovement(nil)
			workshop.owner.PerformAnimation(-1, 0)
			if sender := sgSenderOf(workshop.owner); sender != nil {
				sender.SendCameraReset()
			}
		}
		area.Remove(actor)
		if len(area.GetPlayers()) == 0 {
			area.Destroy()
		}
	}
	s.workshops[p] = workshop
	area.Enter(p)
	npcID := sgKovacID
	if s.quest.GetStage(p) >= sgStageCommission {
		npcID = sgKovac3ID
	}
	workshop.kovac = k132aSpawnOwner(s.api, npcID,
		game.Location{X: 3368, Y: 11483, Z: 0}, p)
	if workshop.kovac != nil {
		area.Enter(workshop.kovac)
	}
	s.placeTools(p, workshop)
	return workshop
}

func (s *sleepingGiants) leaveWorkshop(p *game.Player, logout bool) {
	if workshop := s.workshops[p]; workshop != nil {
		workshop.area.Leave(p, logout)
	}
}

// syncSurfaceKovac: Kovac waits on the plateau as a Hill
// Giant only until the intro walks him into the foundry
// with the player; his copy belongs to the player and
// goes with the cutscene, and a started quest never gets
// one back (login re-syncs). A world spawn would stay
// outside for everyone after the quest was over.
func (s *sleepingGiants) syncSurfaceKovac(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	waiting := s.quest.GetStage(p) == 0
	npc := s.surfaceKovacs[p]
	switch {
	case waiting && npc == nil:
		if spawned := k132aSpawnOwner(s.api, sgHillGiantID, sgSurfaceKovacTile, p); spawned != nil {
			s.surfaceKovacs[p] = spawned
		}
	case !waiting && npc != nil:
		s.api.RemoveNpc(npc)
		delete(s.surfaceKovacs, p)
	}
}

func (s *sleepingGiants) clearSurfaceKovac(p *game.Player) {
	if p == nil {
		return
	}
	if npc := s.surfaceKovacs[p]; npc != nil {
		s.api.RemoveNpc(npc)
		delete(s.surfaceKovacs, p)
	}
}

// ---- intro cutscene walk ----

// stepTowards queues the next tile of a straight walk;
// false once the player is on the target.
func sgStepTowards(p *game.Player, target game.Location) bool {
	queue := p.MovementQueue()
	at := p.Location()
	dx, dy := 0, 0
	if target.X > at.X {
		dx = 1
	} else if target.X < at.X {
		dx = -1
	}
	if target.Y > at.Y {
		dy = 1
	} else if target.Y < at.Y {
		dy = -1
	}
	if dx == 0 && dy == 0 {
		if queue != nil {
			queue.SetBlockMovement(true)
		}
		return false
	}
	if queue != nil {
		queue.SetBlockMovement(false)
		queue.RequestWalk(game.Location{X: at.X + dx, Y: at.Y + dy, Z: 0}, nil)
	}
	return true
}

// sceneWalk walks the player tile by tile at walking
// speed, as the server does in recording 96 (one step
// per tick). The player's own routing clicks are dropped
// (blockSceneInput) and the queue is blocked again on
// arrival.
func (s *sleepingGiants) sceneWalk(p *game.Player, x, y int) {
	workshop := s.workshops[p]
	if workshop == nil {
		return
	}
	workshop.walkID++
	walk := workshop.walkID
	target := game.Location{X: x, Y: y, Z: 0}
	workshop.target = &target
	workshop.walkTicks = 0
	if !sgStepTowards(p, target) {
		workshop.target = nil
		return
	}
	s.rt.p81Every(workshop, func() bool {
		if workshop.walkID != walk || !workshop.scene {
			return false
		}
		workshop.walkTicks++
		// A blocked tile must not hold the scene forever.
		if workshop.walkTicks > 12 || !sgStepTowards(p, target) {
			if workshop.walkID == walk {
				workshop.target = nil
			}
			return false
		}
		return true
	})
}

// resumeSceneWalk: the client's interaction_stop clears
// the queue at the start of the turn, after this tick's
// step was queued and before movement runs: queue it
// again. (No Go producer emits player:interaction-stop
// yet; the map shape is upstream's.)
func (s *sleepingGiants) resumeSceneWalk(payload any) {
	player := sgPayloadPlayer(payload)
	if player == nil {
		return
	}
	if workshop := s.workshops[player]; workshop != nil &&
		workshop.scene && workshop.target != nil {
		sgStepTowards(player, *workshop.target)
	}
}

func sgPayloadPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.Player:
		return event
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		return player
	}
	return nil
}

func (s *sleepingGiants) blockSceneInput(payload any) {
	event, ok := payload.(*plugins.WorldInputEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if workshop := s.workshops[event.Player]; workshop != nil &&
		workshop.scene && sgSceneBlockedInput[event.PacketType] {
		event.Handled = true
	}
}

// blockSceneKeyboard: keyboard movement would take the
// player over from the scripted walk. (No Go producer
// emits player:movement-input yet; the map shape is
// upstream's {player, packet:{active}}.)
func (s *sleepingGiants) blockSceneKeyboard(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := event["player"].(*game.Player)
	if player == nil {
		return
	}
	if workshop := s.workshops[player]; workshop != nil && workshop.scene {
		if packet, ok := event["packet"].(map[string]any); ok {
			packet["active"] = false
		}
	}
}

// sgYesSteps returns the "Yes." option's branch of the
// variant's first choice step.
func sgYesSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text == "Yes." {
				return option.Steps
			}
		}
	}
	return nil
}

func (s *sleepingGiants) workshopIntroduction(p *game.Player) {
	workshop := s.enterWorkshop(p)
	workshop.scene = true
	if workshop.kovac != nil {
		workshop.kovac.SetNpcTransformationID(sgKovac2ID)
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	sgControls(p, true)
	p81Move(p, sgFoundryLanding)
	p.SetAttribute(sgIntroAttr, 10)
	s.quest.SetStage(p, sgStageStarted)
	s.syncSurfaceKovac(p)
	s.later(workshop, 3, func() { s.sceneWalk(p, 3367, 11484) })
	s.later(workshop, 4, func() { s.sceneWalk(p, 3367, 11489) })
	s.later(workshop, 1, func() {
		sgCamera(p, []int{3367, 11487, 500, 232, 232}, []int{3367, 11479, 300, 232, 232})
	})
	s.later(workshop, 2, func() {
		sgCamera(p, []int{3367, 11492, 500, 4, 4}, []int{3367, 11484, 280, 3, 3})
	})
	s.later(workshop, 7, func() {
		sgCamera(p, []int{3369, 11477, 700, 4, 4}, []int{3364, 11493, 300, 4, 4})
	})
	s.later(workshop, 15, func() {
		sgCamera(p, []int{3384, 11490, 700, 4, 4}, []int{3364, 11491, 400, 4, 4})
		p.PerformAnimation(857, 0)
	})
	s.later(workshop, 23, func() {
		sgCamera(p, []int{3380, 11504, 900, 4, 4}, []int{3366, 11489, 400, 2, 2})
		p.PerformAnimation(857, 0)
	})
	s.later(workshop, 31, func() {
		s.rt.startTranscriptSelect(p, sgKovacID, sgPage,
			"starting-out-talking-to-kovac", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				yes := sgYesSteps(steps)
				for index, step := range yes {
					if step.ID == "Y4oYGg" {
						return yes[index+1:]
					}
				}
				return yes
			})
	})
}

// ---- dialogue lines ----

func sgLineBefore(event *game.NpcDialogueLineEvent, fn func()) {
	previous := event.Before
	event.Before = func() {
		if previous != nil {
			previous()
		}
		fn()
	}
}

func sgLineAfter(event *game.NpcDialogueLineEvent, fn func()) {
	previous := event.After
	event.After = func() {
		if previous != nil {
			previous()
		}
		fn()
	}
}

func (s *sleepingGiants) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !sgKovacIDs[event.NPCID] && event.NPCID != sgHillGiantID {
		return
	}
	player, text := event.Player, event.Text
	switch text {
	case "Kovac agree. Ready to make sword?":
		sgLineBefore(event, func() {
			s.setBit(player, sgBitBriefed)
			s.quest.SetStage(player, sgStageToolsRepaired)
		})
	case "then we can start.":
		sgLineAfter(event, func() {
			s.quest.SetStage(player, sgStageCommission)
			workshop := s.workshops[player]
			if workshop == nil {
				return
			}
			if sender := sgSenderOf(player); sender != nil {
				sender.SendSubInterface((161<<16)|1, 174, 1)
				sender.SendString("", (174<<16)|4)
				sender.SendClientScript(948,
					game.ClientScriptInt(0), game.ClientScriptInt(255),
					game.ClientScriptInt(0), game.ClientScriptInt(0),
					game.ClientScriptInt(50))
			}
			s.later(workshop, 2, func() {
				s.leaveWorkshop(player, false)
				p81Move(player, game.Location{X: 3366, Y: 11495, Z: 0})
				if sender := sgSenderOf(player); sender != nil {
					sender.SendSubInterface((161<<16)|1, 174, 1)
					sender.SendClientScript(948,
						game.ClientScriptInt(0), game.ClientScriptInt(0),
						game.ClientScriptInt(0), game.ClientScriptInt(255),
						game.ClientScriptInt(50))
				}
				s.later(player, 2, func() {
					if sender := sgSenderOf(player); sender != nil {
						sender.CloseSubInterface((161 << 16) | 1)
					}
				})
			})
		})
	case "Kovac need a Flat Broad sword.":
		sgLineBefore(event, func() { s.startTutorialSword(player) })
	case "Load metals into crucible until it looks full.":
		sgLineBefore(event, func() { s.setTutorial(player, sgTutorialCommission) })
	case "a forte, a blade and a tip.":
		sgLineBefore(event, func() {
			s.setBit(player, sgBitMouldBriefed)
			s.setTutorial(player, sgTutorialMouldBriefed)
		})
	case "Well done little one. We are ready.":
		sgLineBefore(event, func() {
			s.setBit(player, sgBitMouldChecked)
			s.setTutorial(player, sgTutorialMouldChecked)
		})
	case "Woah... What is this place?":
		if workshop := s.workshops[player]; workshop != nil && workshop.scene {
			sgLineAfter(event, func() {
				workshop := s.workshops[player]
				if manager := player.GetDialogueManager(); manager != nil {
					manager.Reset()
				}
				sgCamera(player, []int{3371, 11493, 700, 232, 232},
					[]int{3368, 11486, 400, 232, 232})
				s.sceneWalk(player, 3367, 11485)
				s.later(workshop, 2, func() {
					s.rt.startTranscriptSelect(player, sgKovacID, sgPage,
						"starting-out-talking-to-kovac", nil,
						func(steps []definition.DialogueStep) []definition.DialogueStep {
							yes := sgYesSteps(steps)
							for index, step := range yes {
								if step.PlayerText == "Did you build this?" {
									return yes[index:]
								}
							}
							return yes
						})
				})
			})
		}
	case "We fix tools...":
		sgLineAfter(event, func() {
			if workshop := s.workshops[player]; workshop != nil {
				workshop.scene = false
				if workshop.kovac != nil {
					workshop.kovac.SetNpcTransformationID(sgKovacID)
				}
			}
			player.SetAttribute(sgIntroAttr, 15)
			s.quest.SetStage(player, sgStageStarted)
			sgControls(player, false)
			if sender := sgSenderOf(player); sender != nil {
				sender.SendCameraReset()
			}
		})
	case "Kovac take care of it.":
		sgLineBefore(event, func() {
			s.emit("giants-foundry:discard-preform",
				&GiantsFoundryDiscardPreformEvent{Player: player})
			s.setTutorial(player, sgTutorialDiscarded)
		})
	}
	if repair, ok := s.pendingRepair[player]; ok {
		switch text {
		case "That looks like it'll do the trick. What do you think?",
			"Well that required a bit of elbow grease. It should be good to go now.",
			"Not my finest work, but I think it will do.":
			sgLineBefore(event, func() { s.performRepair(player, repair) })
		}
	}
}

func (s *sleepingGiants) performRepair(p *game.Player, toolID int) {
	delete(s.pendingRepair, p)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if !sgHasRepairMaterials(p, toolID) {
		if toolID == sgGrindstoneID {
			p.SendMessage("You need a chisel to repair the grindstone.")
		} else {
			p.SendMessage("You do not have the materials to repair this tool.")
		}
		return
	}
	workshop := s.enterWorkshop(p)
	sgControls(p, true)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(sgRepairVarbitByTool[toolID], 1)
	}
	grind := toolID == sgGrindstoneID
	ticks := 8
	if grind {
		ticks = 12
	} else if toolID == sgTripHammerID {
		ticks = 5
	}
	animDelay, animation := 1, 7197
	if grind {
		animDelay, animation = 3, 827
	}
	s.later(workshop, animDelay, func() { p.PerformAnimation(animation, 0) })
	if grind {
		s.later(workshop, 7, func() { p.PerformAnimation(9442, 0) })
	}
	s.later(workshop, ticks, func() {
		if !sgHasRepairMaterials(p, toolID) {
			sgControls(p, false)
			return
		}
		sgConsumeRepairMaterials(p, toolID)
		s.markRepaired(p, toolID)
		s.placeTools(p, workshop)
		sgControls(p, false)
		p.PerformAnimation(-1, 0)
		s.rt.startTranscriptSelect(p, sgKovacID, sgPage,
			sgRepairVariantByTool[toolID], nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				yes := sgYesSteps(steps)
				if len(yes) > 1 {
					return yes[1:]
				}
				return nil
			})
	})
}

func (s *sleepingGiants) handlePlayerGone(p *game.Player) {
	s.clearSurfaceKovac(p)
	s.leaveWorkshop(p, true)
}

// handlePlayerDeath: a death only leaves the foundry:
// Kovac waits on the plateau until the cutscene, so a
// stage-1 player can retry.
func (s *sleepingGiants) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.leaveWorkshop(event.Player, true)
}

func (s *sleepingGiants) answerToolCheck(payload any) {
	var check *GiantsFoundryToolCheckEvent
	switch event := payload.(type) {
	case *GiantsFoundryToolCheckEvent:
		check = event
	case map[string]any:
		check = &GiantsFoundryToolCheckEvent{}
		check.Player, _ = event["player"].(*game.Player)
		check.RightTool, _ = event["rightTool"].(bool)
		check.RightTemperature, _ = event["rightTemperature"].(bool)
		check.RequiredTool = attrInt(event["requiredTool"])
		check.Tool = attrInt(event["tool"])
		check.Temperature = attrInt(event["temperature"])
		check.Minimum = attrInt(event["minimum"])
		defer func() { event["stop"] = check.Stop }()
	default:
		return
	}
	if check == nil || check.Player == nil {
		return
	}
	player := check.Player
	if s.quest.GetStage(player) < sgStagePreformTaken || s.quest.IsComplete(player) {
		return
	}
	if check.RightTool && check.RightTemperature {
		return
	}
	var variant string
	if !check.RightTool {
		switch check.RequiredTool {
		case 0:
			variant = "make-a-sword-using-a-preform-that-has-not-been-completely-hammered-on-the-grindstone-or-polishing-wheel"
		case 1:
			variant = "make-a-sword-using-a-preform-on-the-trip-hammer-after-its-been-hammered-enough"
		default:
			variant = "make-a-sword-using-a-preform-on-the-grindstone-after-its-been-ground-enough"
		}
	} else {
		tool := "polishing-wheel"
		if check.Tool == 0 {
			tool = "trip-hammer"
		} else if check.Tool == 1 {
			tool = "grindstone"
		}
		heat := "hot"
		if check.Temperature < check.Minimum {
			heat = "cold"
		}
		variant = "make-a-sword-using-a-preform-that-is-too-" + heat + "-on-the-" + tool
	}
	check.Stop = true
	s.startKovacVariant(player, variant)
}

// ---- the tutorial sword ----

func (s *sleepingGiants) startTutorialSword(p *game.Player) {
	s.quest.SetStage(p, sgStageCommission)
	if workshop := s.workshops[p]; workshop != nil && workshop.kovac != nil {
		workshop.kovac.SetNpcTransformationID(sgKovac3ID)
	}
	s.setTutorial(p, 5)
	s.emit("giants-foundry:start-commission", &GiantsFoundryStartCommissionEvent{
		Player: p, Words: sgTutorialCommissionWords, Tutorial: true,
	})
}

// foundryAccessPlayer205 reads the typed quest payload
// and the foundry's map payload ({player, access}).
func foundryAccessPlayer205(payload any) (*game.Player, func(bool)) {
	switch request := payload.(type) {
	case *GiantsFoundryAccessEvent:
		if request == nil {
			return nil, nil
		}
		return request.Player, func(allowed bool) {
			request.Allowed = allowed
		}
	case map[string]any:
		player, _ := request["player"].(*game.Player)
		return player, func(allowed bool) {
			request["access"] = allowed
			request["allowed"] = allowed
		}
	}
	return nil, nil
}

// answerMouldAccess: the foundry lets the player work
// once Kovac has given the Flat Broad commission.
func (s *sleepingGiants) answerMouldAccess(payload any) {
	player, set := foundryAccessPlayer205(payload)
	if player == nil {
		return
	}
	if s.quest.IsStarted(player) && !s.quest.IsComplete(player) &&
		s.tutorial(player) < sgTutorialMouldBriefed {
		set(false)
	}
}

func (s *sleepingGiants) answerAccess(payload any) {
	player, set := foundryAccessPlayer205(payload)
	if player == nil {
		return
	}
	if s.quest.GetStage(player) >= sgStageCommission {
		set(true)
	}
}

// handleFoundryStep: the foundry's steps move the quest
// along.
func (s *sleepingGiants) handleFoundryStep(payload any) {
	var player *game.Player
	var step string
	switch event := payload.(type) {
	case *GiantsFoundryStepEvent:
		if event != nil {
			player, step = event.Player, event.Step
		}
	case map[string]any:
		player, _ = event["player"].(*game.Player)
		step, _ = event["step"].(string)
	}
	if player == nil {
		return
	}
	stage := s.quest.GetStage(player)
	if stage < sgStageCommission || stage >= sgStageComplete {
		return
	}
	advance := func(to int) {
		if stage < to {
			s.quest.SetStage(player, to)
		}
	}
	switch step {
	case "metal-added":
		s.setTutorial(player, sgTutorialFirstMetal)
	case "crucible-full":
		advance(sgStageCrucibleFull)
		s.setTutorial(player, sgTutorialCrucibleFull)
	case "mould-set":
		advance(sgStageMouldSet)
		s.setTutorial(player, sgTutorialMouldSet)
	case "poured":
		advance(sgStagePoured)
		s.setTutorial(player, sgTutorialPoured)
	case "preform-taken":
		advance(sgStagePreformTaken)
		s.setTutorial(player, sgTutorialPreformTaken)
	case "hammered":
		advance(sgStageHammered)
	case "ground":
		advance(sgStageGround)
	case "finished":
		advance(sgStagePolished)
	}
}

// ---- variant selection and conditions ----

func (s *sleepingGiants) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !sgKovacIDs[ctx.NpcID] {
		return nil
	}
	player := ctx.Player
	switch s.quest.GetStage(player) {
	case sgStageStarted:
		return plugins.DialogueVariant("what-is-this-a-workshop-for-giants-talking-to-kovac")
	case sgStageToolsRepaired:
		return plugins.DialogueVariant("what-is-this-a-workshop-for-giants-talking-to-kovac-after-all-the-tools-are-repaired")
	case sgStageCommission:
		return plugins.DialogueVariant("make-a-sword-talking-to-kovac")
	case sgStageCrateLooted:
		if sgCrucibleTotal(player) > 0 {
			return plugins.DialogueVariant("make-a-sword-talking-to-kovac-after-partially-filling-the-crucible")
		}
		return plugins.DialogueVariant("make-a-sword-talking-to-kovac-after-looting-the-crate")
	case sgStageCrucibleFull:
		if !s.hasBit(player, sgBitMouldBriefed) {
			return plugins.DialogueVariant("make-a-sword-talking-to-kovac-after-filling-the-crucible")
		}
		return plugins.DialogueVariant("make-a-sword-talking-to-kovac-before-setting-the-mould")
	case sgStageMouldSet:
		return plugins.DialogueVariant("make-a-sword-talking-to-kovac-after-setting-the-mould")
	case sgStagePoured:
		if sgFoundryVarbit(player, sgMouldStateVarbit) == sgMouldCooled {
			return plugins.DialogueVariant("make-a-sword-talk-to-kovac-after-using-a-bucket-of-water")
		}
		return plugins.DialogueVariant("make-a-sword-before-picking-up-the-preform")
	case sgStagePreformTaken:
		if sgFoundryVarbit(player, sgCompletionVarbit) > 0 {
			return plugins.DialogueVariant("make-a-sword-before-completing-the-use-of-the-trip-hammer")
		}
		return plugins.DialogueVariant("make-a-sword-after-picking-up-the-preform")
	case sgStageHammered:
		return plugins.DialogueVariant("make-a-sword-talking-to-him-after-hammering-the-preform-enough")
	case sgStageGround:
		return plugins.DialogueVariant("make-a-sword-talking-to-him-after-hammering-the-preform-enough-2")
	case sgStagePolished:
		return plugins.DialogueVariant("make-a-sword-handing-in-the-sword")
	}
	return nil
}

func (s *sleepingGiants) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !sgKovacIDs[event.NpcID] && event.NpcID != sgHillGiantID {
		return nil
	}
	player := event.Player
	switch event.StepID {
	case "FNsqM2", "Vj9gMa": // trip hammer / polishing wheel materials
		if had, ok := s.repairHad[player]; ok {
			delete(s.repairHad, player)
			return p81Answer(!had)
		}
		toolID := sgTripHammerID
		if event.StepID == "Vj9gMa" {
			toolID = sgPolishingWheelID
		}
		return p81Answer(!sgHasRepairMaterials(player, toolID))
	case "jYd0Ih": // crate: fewer than 20 open inventory spaces
		return p81Answer(p81FreeSlots(player) < sgCrateSlotsRequired)
	case "qSPkVz": // hand-in: quality at 0
		return p81Answer(sgQuality(player) <= 0)
	case "z6vfKd": // hand-in: quality above 0
		return p81Answer(sgQuality(player) > 0)
	case "udi3Mo": // hand-in: 0 Obor kill count
		return p81Answer(p81Attr(player, sgOborAttr) == 0)
	case "GTJR2P": // hand-in: at least 1 Obor kill count
		return p81Answer(p81Attr(player, sgOborAttr) >= 1)
	}
	return nil
}

// ---- NPC interaction: strike the surface Hill Giant ----

func (s *sleepingGiants) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID != sgHillGiantID || event.ClickType != 1 {
		return false
	}
	event.Handled = true
	player := event.Player
	if s.quest.GetStage(player) != 0 {
		if s.quest.GetStage(player) == sgStageStarted {
			s.rt.startTranscriptSelect(player, sgHillGiantID, sgPage,
				"starting-out-talking-to-kovac", event.NPC, sgYesSteps)
		}
		return true
	}
	if player.Skills().MaxLevel(game.SkillSmithing) < sgSmithingReq {
		player.SendMessage("You need a Smithing level of 15 to help Kovac.")
		return true
	}
	s.rt.startTranscript(player, sgHillGiantID, sgPage,
		"starting-out-talking-to-kovac", event.NPC)
	return true
}

// ---- dialogue hooks ----

func (s *sleepingGiants) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != sgStartHook {
		return
	}
	if s.quest.GetStage(event.Player) != 0 {
		return
	}
	s.resetProgress(event.Player)
	s.quest.SetStage(event.Player, sgStageStarted)
}

// handleChoice: the wiki repair menus: "Yes." consumes
// the materials and repairs the tool.
func (s *sleepingGiants) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != sgKovacID && !sgKovacIDs[event.NPCID] {
		return
	}
	toolID, ok := s.repairTool[event.Player]
	if !ok {
		return
	}
	delete(s.repairTool, event.Player)
	if event.Option != "Yes." {
		return
	}
	hadMaterials := sgHasRepairMaterials(event.Player, toolID)
	s.repairHad[event.Player] = hadMaterials
	if !hadMaterials {
		return // the transcript's condition message plays
	}
	s.pendingRepair[event.Player] = toolID
}

func (s *sleepingGiants) startRepair(p *game.Player, toolID int) {
	workshop := s.enterWorkshop(p)
	if toolID == sgTripHammerID && workshop.kovac != nil {
		if queue := workshop.kovac.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.AddSteps(game.Location{X: 3368, Y: 11490, Z: 0})
			queue.AddSteps(game.Location{X: 3365, Y: 11493, Z: 0})
		}
	}
	s.repairTool[p] = toolID
	s.rt.startTranscript(p, sgKovacID, sgPage, sgRepairVariantByTool[toolID], nil)
}

func (s *sleepingGiants) startKovacVariant(p *game.Player, variant string) {
	s.rt.startTranscript(p, sgKovacID, sgPage, variant, nil)
}

func (s *sleepingGiants) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !sgKovacIDs[event.NPCID] && event.NPCID != sgHillGiantID {
		return
	}
	player := event.Player
	if event.Kind == "message" {
		event.Box = &game.NpcDialogueBox{Statement: true}
		switch event.StepID {
		case "RydkiD":
			s.emit("giants-foundry:discard-preform",
				&GiantsFoundryDiscardPreformEvent{Player: player, PreserveQuality: true})
			s.setTutorial(player, sgTutorialPreformBroken)
		case "BkbGGN":
			// "You take a selection of bars and weapons..."
			// still shows; the items are the side effect.
			s.takeCrateItems(player)
		}
		return
	}
	switch event.StepID {
	case "Y4oYGg": // "A cutscene plays..." -> into the workshop
		event.Handled = true
		if s.quest.GetStage(player) >= sgStageStarted {
			s.workshopIntroduction(player)
		}
	case "Y7bMs-": // "Congratulations! Quest complete!"
		event.Handled = true
		event.End = true
		s.emit("giants-foundry:discard-preform",
			&GiantsFoundryDiscardPreformEvent{Player: player})
		s.setTutorial(player, sgTutorialHandedIn)
		s.leaveWorkshop(player, false)
		if !s.quest.IsComplete(player) {
			s.quest.Complete(player, CompleteOptions{})
		}
	}
}

// ---- objects ----

func (s *sleepingGiants) pushThroughCave(p *game.Player) {
	if s.quest.GetStage(p) < sgStageCommission {
		s.enterWorkshop(p)
	}
	p81Move(p, sgFoundryLanding)
}

func (s *sleepingGiants) takeCrateItems(p *game.Player) {
	if s.hasBit(p, sgBitCrateLooted) {
		return
	}
	// Room was asked when the crate was searched; worn gear
	// taken off since can fill it, and the crate is looted
	// once only, so ask again before anything is given.
	if p81FreeSlots(p) < sgCrateSlotsRequired {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	s.setBit(p, sgBitCrateLooted)
	for _, item := range sgCrateItems {
		for i := 0; i < item[1]; i++ {
			p81Give(p, item[0], 1)
		}
	}
	s.setTutorial(p, sgTutorialCrateLooted)
	if s.quest.GetStage(p) < sgStageCrateLooted {
		s.quest.SetStage(p, sgStageCrateLooted)
	}
}

func (s *sleepingGiants) searchCrate(p *game.Player) {
	if s.hasBit(p, sgBitCrateLooted) {
		p.SendMessage("The crate is empty.")
		return
	}
	if s.quest.GetStage(p) >= sgStageCommission {
		s.startKovacVariant(p, "make-a-sword-searching-crate")
		return
	}
	s.startKovacVariant(p, "what-is-this-a-workshop-for-giants-inspecting-objects-crate")
}

func (s *sleepingGiants) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	objectID := event.ObjectID
	if resolved, ok := sgRepairObjectIDs[objectID]; ok {
		objectID = resolved
	}
	if !sgQuestObjectIDs[objectID] {
		return
	}
	switch {
	case objectID == sgCaveID:
		if event.ClickType != 1 {
			return
		}
		event.Handled = true
		if s.quest.GetStage(player) == 0 {
			s.rt.startTranscript(player, sgHillGiantID, sgPage,
				"starting-out-entering-the-cave-before-starting-the-quest", nil)
			return
		}
		s.pushThroughCave(player)
	case objectID == sgExitID:
		if event.ClickType != 1 {
			return
		}
		event.Handled = true
		s.leaveWorkshop(player, false)
		p81Move(player, sgSurfaceReturn)
	case sgToolObjectIDs[objectID]:
		if event.ClickType != 1 {
			return
		}
		if s.quest.GetStage(player) == sgStageStarted &&
			!s.hasBit(player, sgRepairBitByTool[objectID]) {
			event.Handled = true
			s.startRepair(player, objectID)
		}
	case objectID == sgLavaPoolID || objectID == sgWaterfallID:
		if event.ClickType != 1 && event.ClickType != 2 {
			return
		}
		if stage := s.quest.GetStage(player); stage > 0 && stage < sgStageCommission {
			event.Handled = true
			variant := "what-is-this-a-workshop-for-giants-inspecting-objects-lava-pool"
			if objectID == sgWaterfallID {
				variant = "what-is-this-a-workshop-for-giants-inspecting-objects-waterfall"
			}
			s.startKovacVariant(player, variant)
		}
	case objectID == sgBucketPileID:
		if event.ClickType != 1 ||
			event.Location.X != sgBucketPileTile.X ||
			event.Location.Y != sgBucketPileTile.Y {
			return
		}
		event.Handled = true
		if p81FreeSlots(player) < 1 {
			player.SendMessage("You need some free inventory space for a bucket.")
			return
		}
		p81Give(player, sgBucketID, 1)
	case objectID == sgSupplyBoxID:
		if event.ClickType != 1 || s.quest.GetStage(player) <= 0 {
			return
		}
		event.Handled = true
		s.searchCrate(player)
	}
}

func (s *sleepingGiants) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID == sgWaterfallID && event.ItemID == sgBucketID {
		event.Handled = true
		p81Delete(event.Player, sgBucketID, 1)
		p81Give(event.Player, sgBucketWaterID, 1)
	}
}

// ---- journal, rewards, login ----

func (s *sleepingGiants) repairLine(p *game.Player, toolID int, label string) string {
	if s.hasBit(p, sgRepairBitByTool[toolID]) {
		return "<str>I have repaired the " + label + ".</str>"
	}
	return "I should repair the <col=800000>" + label + "</col>."
}

func (s *sleepingGiants) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= sgStageComplete {
		return []string{
			"<str>I struck a talking Hill Giant on the Giants' Plateau and met</str>",
			"<str>Kovac, who asked me to help restore the Giants' Foundry.</str>",
			"<str>I repaired the foundry tools and forged a giant sword for</str>",
			"<str>Kovac's old friend, Obor.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= sgStageStarted {
		lines := []string{
			"<str>Kovac asked me to help him restore the Giants' Foundry so his</str>",
			"<str>kin remember what giants once were.</str>",
			"",
		}
		switch {
		case stage < sgStageToolsRepaired:
			if !s.allRepaired(p) {
				lines = append(lines,
					s.repairLine(p, sgTripHammerID, "trip hammer"),
					s.repairLine(p, sgGrindstoneID, "grindstone"),
					s.repairLine(p, sgPolishingWheelID, "polishing wheel"))
			}
		case stage == sgStageToolsRepaired:
			lines = append(lines, "I should speak to <col=800000>Kovac</col> about making a sword.")
		case stage == sgStageCommission:
			lines = append(lines, "I should search the <col=800000>crate</col> by the cave exit for metal.")
		case stage == sgStageCrateLooted:
			lines = append(lines, "I should load the metal into the <col=800000>crucible</col>.")
		case stage == sgStageCrucibleFull:
			lines = append(lines, "I should set up the <col=800000>mould jig</col> for a flat broad sword.")
		case stage == sgStageMouldSet:
			lines = append(lines, "I should pour the metal from the <col=800000>crucible</col> into the mould.")
		case stage == sgStagePoured:
			lines = append(lines, "I should take the <col=800000>preform</col> from the mould jig.")
		case stage < sgStagePolished:
			lines = append(lines,
				"I should work the <col=800000>preform</col> with the trip hammer,",
				"the grindstone and the polishing wheel.")
		default:
			lines = append(lines, "I should give the finished sword to <col=800000>Kovac</col>.")
		}
		return lines
	}
	return []string{
		"I can start this quest by striking the strange",
		"<col=800000>Hill Giant</col> on the <col=800000>Giants' Plateau</col>, east of Al Kharid.",
		"",
		"I need a Smithing level of 15 to help him.",
	}
}

func sgReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillSmithing, 6000)
}

// sendTutorialVarbits: the tutorial and repair varbits
// share the quest's varp; the runtime sends only its
// stage.
func (s *sleepingGiants) sendTutorialVarbits(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(sgTutorialVarbit, s.tutorial(p))
	for toolID, varbit := range sgRepairVarbitByTool {
		value := 0
		if s.hasBit(p, sgRepairBitByTool[toolID]) {
			value = sgRepairedValue
		}
		sender.SendVarbit(varbit, value)
	}
}

func (s *sleepingGiants) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	s.sendTutorialVarbits(player)
	s.rt.refreshQuestList(player, false)
	s.syncSurfaceKovac(player)
	loc := player.Location()
	if loc.Y >= 11456 && loc.Y <= 11519 &&
		s.quest.IsStarted(player) && s.quest.GetStage(player) < sgStageCommission {
		s.enterWorkshop(player)
	}
}

func (s *sleepingGiants) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.handlePlayerGone(event.Player)
}

func registerSleepingGiants(rt *runtime, api *plugins.Api) *sleepingGiants {
	s := &sleepingGiants{
		rt: rt, api: api,
		repairTool:    map[*game.Player]int{},
		repairHad:     map[*game.Player]bool{},
		pendingRepair: map[*game.Player]int{},
		workshops:     map[*game.Player]*sgWorkshop{},
		surfaceKovacs: map[*game.Player]*game.NPC{},
	}
	s.quest = rt.registerQuest(api, QuestDef{
		Key:             "sleeping_giants",
		Name:            sgPage,
		VarpID:          sgVarpID,
		HasVarp:         true,
		VarbitID:        sgStageVarbit,
		HasVarbit:       true,
		VarpValue:       s.liveStage,
		StartedValue:    intPtr(sgStageStarted),
		CompletionValue: intPtr(sgStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillSmithing, Amount: 6000, Label: "Smithing"},
		},
		OtherRewards: []string{"Access to the Giants' Foundry"},
		BuildJournal: s.journal,
		OnReward:     sgReward,
	})
	api.PersistAttribute(sgIntroAttr, 0)
	api.PersistAttribute(sgBitsAttr)
	api.PersistAttribute(sgTutorialAttr)
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnNpcClick([]int{sgHillGiantID}, 1, s.handleNpcInteraction)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:line", s.handleLine)
	api.OnCustomEvent("giants-foundry:tool-check", s.answerToolCheck)
	api.OnCustomEvent("giants-foundry:access", s.answerAccess)
	api.OnCustomEvent("giants-foundry:mould-access", s.answerMouldAccess)
	api.OnCustomEvent("giants-foundry:step", s.handleFoundryStep)
	api.OnObjectInteraction(s.handleObject)
	noted := false
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnCustomEvent("player:world-input", s.blockSceneInput)
	api.OnCustomEvent("player:movement-input", s.blockSceneKeyboard)
	api.OnCustomEvent("player:interaction-stop", s.resumeSceneWalk)
	api.OnPlayerLogin(s.handleLogin)
	api.OnPlayerLogout(s.handleLogout)
	api.OnPlayerDeath(s.handlePlayerDeath)
	return s
}
