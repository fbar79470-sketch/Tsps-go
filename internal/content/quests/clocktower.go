package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Clock Tower (ClockTower.Quest.js, 635 lines, members).
// The words come from the "Clock Tower" transcript page;
// this plugin supplies the variant selector for Brother
// Kojo, the start hook, the prose-condition answers for
// the black-cog and white-cog gameplay branches, the cog
// gathering/placing loop, the rat-poison trough, the
// cage gates/levers and the completion reward.
//
// Stages (varp 10, "cogquest" in the cache varp dump): 1
// tasked, 2 one cog placed, 3 two placed, 4 three
// placed, 5 all four placed, 6 complete. The cooled/
// blue/black/white/red bits use the reference's cog_bits
// positions and are kept in the persisted
// "quest.clock_tower.bits" attribute.
//
// Cog mapping (cache loc dump): objects 29-32 are the
// brokeclockpole_* red/black/white/blue spindles that
// accept cogs; objects 25-28 are the clockpole_* decoys
// ("The cog doesn't seem to fit.").
//
// Lever A/B transform 33->35 and 34->36 (cache ids, QH's
// CTLEVERA2 check). The death-throes gate 39 is removed
// through the world object API once the player reads the
// post-poison condition; gates 37/38 stay with Doors.

const (
	clockPage              = "Clock Tower"
	clockVarp              = 10 // "cogquest"
	clockStageStarted      = 1
	clockStageOnePlaced    = 2
	clockStageTwoPlaced    = 3
	clockStageThreePlaced  = 4
	clockStageAllPlaced    = 5
	clockStageComplete     = 6
	clockWireComplete      = 8 // native list completes at varp 10 >= 8
	clockStartHook         = "quest:clock-tower:start"
	clockKojoNPCID         = 3606
	clockRatRespawnTicks   = 25 // wiki dungeon rat respawn
	clockWhiteCogID        = 20
	clockBlackCogID        = 21
	clockBlueCogID         = 22
	clockRedCogID          = 23
	clockRatPoisonID       = 24
	clockBucketOfWaterID   = 1929
	clockBucketID          = 1925
	clockJugOfWaterID      = 1937
	clockJugID             = 1935
	clockIceGlovesID       = 1580
	clockSmithsGlovesID    = 27031
	clockSextantID         = 2574
	clockWatchID           = 2575
	clockChartID           = 2576
	clockDeathGateObjectID = 39 // GATE_3
	clockTroughObjectID    = 40 // FOOD_TROUGH
	clockPushWallObjectID  = 1597
	clockExitLadderID      = 17385
	clockLeverAnimID       = 2141
	clockBitsAttr          = "quest.clock_tower.bits"
	clockBitCooled         = 1 << 0
	clockBitBlue           = 1 << 1
	clockBitBlack          = 1 << 2
	clockBitWhite          = 1 << 3
	clockBitRed            = 1 << 4
	clockBitRatsPoisoned   = 1 << 5
	clockBitLeverA         = 1 << 6 // preserved; old saves mean lever A pulled
	clockBitLeverB         = 1 << 7

	// Condition step ids on the "Clock Tower" page.
	clockRatDoorAfterConditionID = "D5rCfO"
	// Action step ids.
	clockBlackCogReceiveID = "PVgrzA"
	clockWatchReceiveID    = "-2P78v"
	clockCompleteActionID  = "ihG17v"
)

var clockCageRatIDs = map[int]bool{3607: true, 3608: true, 3609: true}

var clockCogIDs = map[int]bool{
	clockWhiteCogID: true, clockBlackCogID: true,
	clockBlueCogID: true, clockRedCogID: true,
}

var clockWaterContainers = map[int]int{
	clockBucketOfWaterID: clockBucketID,
	clockJugOfWaterID:    clockJugID,
}

// Correct cog -> spindle (brokeclockpole_red/black/
// white/blue, ids 29-32).
var clockSpindleByCog = map[int]int{
	clockRedCogID:   29,
	clockBlackCogID: 30,
	clockWhiteCogID: 31,
	clockBlueCogID:  32,
}

var clockCogBySpindle = func() map[int]int {
	out := make(map[int]int, len(clockSpindleByCog))
	for cog, spindle := range clockSpindleByCog {
		out[spindle] = cog
	}
	return out
}()

var clockLeverIDs = map[int]bool{33: true, 34: true, 35: true, 36: true}

var clockLeverBitByID = map[int]int{
	33: clockBitLeverA, 35: clockBitLeverA,
	34: clockBitLeverB, 36: clockBitLeverB,
}

var clockLeverTransforms = map[int]int{33: 35, 34: 36}

var clockLeverTiles = map[int]game.Location{
	33: {X: 2591, Y: 9661, Z: 0},
	34: {X: 2593, Y: 9661, Z: 0},
}

var clockCogBitByItem = map[int]int{
	clockBlueCogID:  clockBitBlue,
	clockBlackCogID: clockBitBlack,
	clockWhiteCogID: clockBitWhite,
	clockRedCogID:   clockBitRed,
}

var (
	clockPushWallTile    = game.Location{X: 2575, Y: 9631, Z: 0}
	clockExitLadderTile  = game.Location{X: 2575, Y: 9655, Z: 0}
	clockSurfaceTile     = game.Location{X: 2575, Y: 3255, Z: 0}
	clockTroughTile      = game.Location{X: 2586, Y: 9654, Z: 0}
	clockLeverACanonical = game.Location{X: 2591, Y: 9661, Z: 0}
)

type clockTower struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// Transient branch context for the condition prose
	// (never persisted).
	whiteCogAction  map[*game.Player]string
	ratGateLocation map[*game.Player]game.Location
	blackCogGround  map[*game.Player]*game.ItemOnGround
	dyingCageRats   map[*game.NPC]bool
	// leverUpOverride stands in for the shared lever
	// object check in tests (the harness object manager
	// holds no map objects); nil reads the world.
	leverUpOverride func() bool
}

func (c *clockTower) bits(p *game.Player) int { return p81Attr(p, clockBitsAttr) }

func (c *clockTower) hasBit(p *game.Player, bit int) bool {
	return c.bits(p)&bit != 0
}

func (c *clockTower) setBit(p *game.Player, bit int) {
	p.SetAttribute(clockBitsAttr, c.bits(p)|bit)
}

func clockCarryingCog(p *game.Player) bool {
	for cogID := range clockCogIDs {
		if p81Has(p, cogID, 1) {
			return true
		}
	}
	return false
}

func clockWearingIceGloves(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.HandsSlot).ID()
	return id == clockIceGlovesID || id == clockSmithsGlovesID
}

// waterContainer returns a held water container and its
// emptied form, bucket before jug as upstream's Map
// order.
func clockWaterContainer(p *game.Player) (waterID, emptyID int, ok bool) {
	for _, pair := range [][2]int{
		{clockBucketOfWaterID, clockBucketID},
		{clockJugOfWaterID, clockJugID},
	} {
		if p81Has(p, pair[0], 1) {
			return pair[0], pair[1], true
		}
	}
	return 0, 0, false
}

// The cooled cog is an extra item; the emptied container
// keeps its own slot.
func clockHasBlackCogSpace(p *game.Player) bool {
	if p81FreeSlots(p) > 0 {
		return true
	}
	p.Inventory().Full()
	return false
}

func (c *clockTower) questActive(p *game.Player) bool {
	return c.quest.GetStage(p) >= clockStageStarted && !c.quest.IsComplete(p)
}

func (c *clockTower) cogJournalLine(p *game.Player, label string, itemID int) string {
	if c.hasBit(p, clockCogBitByItem[itemID]) {
		return "<str>I have successfully placed the " + label + " Cog on its spindle.</str>"
	}
	return "I haven't placed the <col=800000>" + label + " Cog</col> on its spindle yet."
}

func (c *clockTower) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= clockStageComplete {
		return []string{
			"<str>I spoke to Brother Kojo at the Clock Tower South of</str>",
			"<str>Ardougne and agreed to help him repair the clock.</str>",
			"<str>I placed all four cogs successfully on the spindles.</str>",
			"<str>Brother Kojo was grateful for all my help and rewarded me.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= clockStageAllPlaced {
		return []string{
			"<str>I spoke to Brother Kojo at the Clock Tower South of</str>",
			"<str>Ardougne and agreed to help him repair the clock.</str>",
			"<str>I have placed all four cogs successfully on the spindles.</str>",
			"",
			"I should speak to <col=800000>Brother Kojo</col> and claim my reward.",
		}
	}
	if stage >= clockStageStarted {
		return []string{
			"<str>I spoke to Brother Kojo at the Clock Tower South of</str>",
			"<str>Ardougne and agreed to help him repair the clock.</str>",
			"",
			"To repair the clock I need to find the four coloured cogs",
			"and place them on the four correctly coloured spindles.",
			"",
			c.cogJournalLine(p, "Blue", clockBlueCogID),
			c.cogJournalLine(p, "Black", clockBlackCogID),
			c.cogJournalLine(p, "White", clockWhiteCogID),
			c.cogJournalLine(p, "Red", clockRedCogID),
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Brother Kojo</col>",
		"at the <col=800000>Clock Tower</col>, south of Ardougne.",
	}
}

// The whole 500-coin stack is handed over once. forceAdd
// merges into an existing coin stack or drops it at the
// reward tile when the bag is full. The 3 November 2026
// update's quest XP is held back for a completion not
// played through (experience: false).
func clockReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, 500)
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillFiremaking, 1000)
	}
}

// Which transcript variant Kojo plays, by stage.
func (c *clockTower) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != clockKojoNPCID {
		return nil
	}
	p := ctx.Player
	stage := c.quest.GetStage(p)
	// The watch is a separate Brother Kojo route that
	// shares the NPC page.
	if !c.questActive(p) && !p81Has(p, clockWatchID, 1) &&
		p81Has(p, clockSextantID, 1) && p81Has(p, clockChartID, 1) {
		return p81Variant("Brother Kojo", "with-a-chart-and-sextant-in-the-inventory")
	}
	if stage >= clockStageComplete {
		return p81Variant("Brother Kojo", "after-clock-tower")
	}
	bare := func(variant string) *plugins.NpcDialogueVariantChoice {
		return plugins.DialogueVariant(variant)
	}
	switch {
	case stage >= clockStageAllPlaced:
		return bare("finishing-up")
	case stage >= clockStageThreePlaced:
		return bare("placing-the-cogs-after-placing-three-cogs")
	case stage >= clockStageTwoPlaced:
		return bare("placing-the-cogs-after-placing-two-cogs")
	case stage >= clockStageOnePlaced:
		return bare("placing-the-cogs-after-placing-a-cog")
	case stage >= clockStageStarted:
		return bare("starting-out-talking-to-brother-kojo-again")
	}
	return bare("starting-out")
}

// Answer the black-cog and white-cog prose conditions.
func (c *clockTower) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != clockKojoNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	_, _, hasWater := clockWaterContainer(p)
	c.mu.Lock()
	action := c.whiteCogAction[p]
	c.mu.Unlock()
	switch {
	case strings.Contains(value, "does not have a bucket of water or ice gloves equipped"):
		return p81Answer(!hasWater && !clockWearingIceGloves(p))
	case strings.Contains(value, "has a bucket of water or ice gloves equipped"):
		return p81Answer(hasWater || clockWearingIceGloves(p))
	case strings.Contains(value, "trying to open the door before the rats have been poisoned"):
		return p81Answer(action == "door" && !c.hasBit(p, clockBitRatsPoisoned))
	case strings.Contains(value, "using the poison on the food trough"):
		return p81Answer(action == "trough")
	case strings.Contains(value, "opening the door after poisoning the rats"):
		return p81Answer(action == "door" && c.hasBit(p, clockBitRatsPoisoned))
	}
	return nil
}

func (c *clockTower) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != clockKojoNPCID || event.Hook != clockStartHook {
		return
	}
	if c.quest.GetStage(event.Player) == 0 {
		c.quest.SetStage(event.Player, clockStageStarted)
	}
}

func (c *clockTower) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case clockBlackCogReceiveID:
		c.mu.Lock()
		groundItem := c.blackCogGround[p]
		delete(c.blackCogGround, p)
		c.mu.Unlock()
		event.Handled = true
		if waterID, emptyID, ok := clockWaterContainer(p); ok {
			p81Delete(p, waterID, 1)
			p81Give(p, emptyID, 1)
		}
		c.setBit(p, clockBitCooled)
		if !p81Has(p, clockBlackCogID, 1) {
			p81Give(p, clockBlackCogID, 1)
		}
		if groundItem != nil && p81Has(p, clockBlackCogID, 1) {
			if manager := c.api.GetItemOnGroundManager(); manager != nil {
				manager.Deregister(groundItem)
			}
		}
	case clockWatchReceiveID:
		event.Handled = true
		if p81Has(p, clockWatchID, 1) {
			return
		}
		if p81FreeSlots(p) <= 0 {
			p.Inventory().Full()
		} else {
			p81Give(p, clockWatchID, 1)
		}
	case clockCompleteActionID:
		event.Handled = true
		event.End = true
		if !c.quest.IsComplete(p) && c.quest.GetStage(p) >= clockStageAllPlaced {
			c.quest.Complete(p, CompleteOptions{})
		}
	}
}

// The "door after poisoning" branch removes the unhinged
// gate for natural passage.
func (c *clockTower) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != clockKojoNPCID ||
		event.StepID != clockRatDoorAfterConditionID {
		return
	}
	c.mu.Lock()
	location, ok := c.ratGateLocation[event.Player]
	delete(c.ratGateLocation, event.Player)
	c.mu.Unlock()
	if ok {
		c.removeDeathThroesGate(location)
	}
}

func (c *clockTower) removeDeathThroesGate(location game.Location) {
	if c.api == nil {
		return
	}
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	if gate := manager.Get(clockDeathGateObjectID, location); gate != nil {
		manager.Deregister(gate, true)
	}
}

func (c *clockTower) transformLever(baseID, replacementID int, location game.Location) {
	if c.api == nil {
		return
	}
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	base := manager.Get(baseID, location)
	if base == nil {
		return
	}
	manager.Deregister(base, true)
	if manager.Get(replacementID, location) == nil {
		manager.Register(game.NewGameObject(replacementID, location,
			base.Type(), base.Face(), nil), true)
	}
}

// Replays durable lever states onto the world objects
// after login.
func (c *clockTower) syncLeverTransforms(p *game.Player) {
	value := c.bits(p)
	for baseID, replacementID := range clockLeverTransforms {
		tile := clockLeverTiles[baseID]
		bit := clockLeverBitByID[baseID]
		if value&bit != 0 {
			c.transformLever(baseID, replacementID, tile)
		}
	}
}

type clockDoomedRat struct {
	npc        *game.NPC
	id         int
	location   game.Location
	deathTicks int
}

func (c *clockTower) killCageRats() {
	if c.rt.npcsFunc == nil {
		return
	}
	var doomed []clockDoomedRat
	c.mu.Lock()
	for _, npc := range c.rt.npcsFunc() {
		if npc == nil || !clockCageRatIDs[npc.ContentID()] ||
			c.dyingCageRats[npc] {
			continue
		}
		c.dyingCageRats[npc] = true
		deathTicks := 2
		if definition := npc.Definition(); definition != nil {
			if ticks, ok := definition.(interface{ DeathTicks() int }); ok {
				deathTicks = ticks.DeathTicks()
			}
		}
		if deathTicks < 1 {
			deathTicks = 1
		}
		doomed = append(doomed, clockDoomedRat{
			npc: npc, id: npc.ContentID(),
			location: npc.Location(), deathTicks: deathTicks,
		})
	}
	c.mu.Unlock()
	if len(doomed) == 0 {
		return
	}
	deathTicks := 0
	for _, rat := range doomed {
		if anim := rat.npc.GetDeathAnim(); anim > 0 {
			rat.npc.PerformAnimation(anim, 0)
		}
		if queue := rat.npc.MovementQueue(); queue != nil {
			queue.SetBlockMovement(true)
			queue.Reset(true)
		}
		if combat := rat.npc.GetCombat(); combat != nil {
			combat.Reset()
		}
		if rat.deathTicks > deathTicks {
			deathTicks = rat.deathTicks
		}
	}
	scheduleLater(c.rt, deathTicks, func() {
		c.mu.Lock()
		for _, rat := range doomed {
			delete(c.dyingCageRats, rat.npc)
		}
		c.mu.Unlock()
		for _, rat := range doomed {
			if c.api != nil {
				c.api.RemoveNpc(rat.npc)
			}
		}
		respawn := func() {
			for _, rat := range doomed {
				if c.api == nil {
					return
				}
				if npc := c.api.SpawnNpc(rat.id, rat.location, nil); npc != nil {
					if coordinator := npc.MovementCoordinator(); coordinator != nil {
						coordinator.SetRadius(0)
					}
				}
			}
		}
		if ticks := clockRatRespawnTicks - deathTicks; ticks > 0 {
			scheduleLater(c.rt, ticks, respawn)
		} else {
			respawn()
		}
	})
}

func clockIsCanonicalTrough(location game.Location) bool {
	return location.Z == clockTroughTile.Z &&
		location.Y == clockTroughTile.Y &&
		(location.X == clockTroughTile.X || location.X == clockTroughTile.X+1)
}

// QH checks the shared transformed lever object
// CTLEVERA2 (35), not a player bit.
func (c *clockTower) canonicalLeverIsUp() bool {
	if c.leverUpOverride != nil {
		return c.leverUpOverride()
	}
	if c.api == nil {
		return false
	}
	manager := c.api.GetObjectManager()
	return manager != nil &&
		manager.Get(35, clockLeverACanonical) != nil
}

// Cogs onto their spindle, rat poison onto the trough.
func (c *clockTower) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == clockRatPoisonID &&
		event.ObjectID == clockTroughObjectID {
		if !clockIsCanonicalTrough(event.Location) {
			return
		}
		event.Handled = true
		if !c.questActive(p) || c.hasBit(p, clockBitRatsPoisoned) {
			return
		}
		if !c.canonicalLeverIsUp() {
			p.SendMessage("The rat cage is still closed. Pull the lever first.")
			return
		}
		p81Delete(p, clockRatPoisonID, 1)
		c.setBit(p, clockBitRatsPoisoned)
		c.killCageRats()
		c.mu.Lock()
		c.whiteCogAction[p] = "trough"
		c.mu.Unlock()
		c.rt.startTranscript(p, clockKojoNPCID, clockPage, "white-cog", nil)
		return
	}
	if !clockCogIDs[event.ItemID] {
		return
	}
	event.Handled = true
	expectedCog, ok := clockCogBySpindle[event.ObjectID]
	if !ok || expectedCog != event.ItemID {
		p.SendMessage("The cog doesn't seem to fit.")
		return
	}
	if !c.questActive(p) {
		return
	}
	if c.hasBit(p, clockCogBitByItem[event.ItemID]) {
		p.SendMessage("You have already placed a cog here.")
		return
	}
	p81Delete(p, event.ItemID, 1)
	c.setBit(p, clockCogBitByItem[event.ItemID])
	p.SendMessage("The cog fits perfectly.")
	if stage := c.quest.GetStage(p); stage >= clockStageStarted &&
		stage < clockStageAllPlaced {
		c.quest.SetStage(p, stage+1)
	}
}

// Bucket of water on the red-hot black cog.
func (c *clockTower) handleItemOnGroundItem(event *plugins.PluginItemOnGroundItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if _, ok := clockWaterContainers[event.InventoryItemID]; !ok ||
		event.GroundItemID != clockBlackCogID {
		return
	}
	p := event.Player
	event.Handled = true
	if !c.questActive(p) || c.hasBit(p, clockBitCooled) ||
		clockCarryingCog(p) {
		return
	}
	if !clockHasBlackCogSpace(p) {
		return
	}
	if manager := c.api.GetItemOnGroundManager(); manager != nil {
		if groundItem := manager.GetGroundItem(p.Username,
			clockBlackCogID, event.Location); groundItem != nil {
			c.mu.Lock()
			c.blackCogGround[p] = groundItem
			c.mu.Unlock()
		}
	}
	c.rt.startTranscript(p, clockKojoNPCID, clockPage, "black-cog", nil)
}

// The one-cog limit, the quest gates and the black cog's
// heat.
func (c *clockTower) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil ||
		!clockCogIDs[event.GroundItemID] {
		return
	}
	p := event.Player
	if !c.questActive(p) {
		event.Handled = true
		if c.quest.IsComplete(p) {
			p.SendMessage("You have already completed this quest.")
		} else {
			p.SendMessage("You must speak to Brother Kojo to begin this quest.")
		}
		return
	}
	if clockCarryingCog(p) {
		event.Handled = true
		p.SendMessage("The cogs are too heavy to carry more than one at a time.")
		return
	}
	if event.GroundItemID != clockBlackCogID || c.hasBit(p, clockBitCooled) {
		return
	}
	if clockWearingIceGloves(p) {
		c.setBit(p, clockBitCooled)
		p.SendMessage("The ice gloves cool down the cog. You can carry it now.")
		return
	}
	event.Handled = true
	if !clockHasBlackCogSpace(p) {
		return
	}
	c.mu.Lock()
	c.blackCogGround[p] = event.GroundItem
	c.mu.Unlock()
	c.rt.startTranscript(p, clockKojoNPCID, clockPage, "black-cog", nil)
}

// Levers transform; ordinary cage gates stay with Doors;
// gate 39 needs dead rats.
func (c *clockTower) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, location := event.Player, event.Location
	if event.ObjectID == clockExitLadderID && location == clockExitLadderTile {
		event.Handled = true
		destination := clockSurfaceTile
		if c.api != nil {
			c.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
				Player: p, Destination: &destination,
			})
		}
		return
	}
	if event.ObjectID == clockPushWallObjectID && location == clockPushWallTile {
		event.Handled = true
		x := clockPushWallTile.X + 1
		if p.Location().X >= clockPushWallTile.X {
			x = clockPushWallTile.X - 1
		}
		p81Move(p, game.Location{X: x, Y: clockPushWallTile.Y, Z: p.Location().Z})
		return
	}
	if clockLeverIDs[event.ObjectID] {
		event.Handled = true
		p.PerformAnimation(clockLeverAnimID, 0)
		if bit := clockLeverBitByID[event.ObjectID]; bit != 0 {
			c.setBit(p, bit)
		}
		if replacement, ok := clockLeverTransforms[event.ObjectID]; ok {
			c.transformLever(event.ObjectID, replacement, location)
		}
		return
	}
	// Gates 37/38 are ordinary Open gates owned by
	// Doors; only the unhinged death-throes gate 39 is
	// quest dialogue.
	if event.ObjectID != clockDeathGateObjectID {
		return
	}
	event.Handled = true
	if !c.questActive(p) {
		return
	}
	c.mu.Lock()
	c.whiteCogAction[p] = "door"
	c.ratGateLocation[p] = location
	c.mu.Unlock()
	c.rt.startTranscript(p, clockKojoNPCID, clockPage, "white-cog", nil)
}

func (c *clockTower) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	c.syncLeverTransforms(event.Player)
	c.rt.refreshQuestList(event.Player, false)
}

func (c *clockTower) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		c.syncLeverTransforms(p)
	}
}

func registerClockTower(rt *runtime, api *plugins.Api) *clockTower {
	c := &clockTower{
		rt: rt, api: api,
		whiteCogAction:  map[*game.Player]string{},
		ratGateLocation: map[*game.Player]game.Location{},
		blackCogGround:  map[*game.Player]*game.ItemOnGround{},
		dyingCageRats:   map[*game.NPC]bool{},
	}
	c.quest = rt.registerQuest(api, QuestDef{
		Key:     "clock_tower",
		Name:    "Clock Tower",
		VarpID:  clockVarp,
		HasVarp: true,
		// Durable saves stay on stage 6; the native
		// wire needs value 8.
		VarpValue: func(stage int, p *game.Player) int {
			if stage >= clockStageComplete {
				return clockWireComplete
			}
			return stage
		},
		StartedValue:    intPtr(clockStageStarted),
		CompletionValue: intPtr(clockStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillFiremaking, Amount: 1000, Label: "Firemaking"},
		},
		ScrollItemID:    intPtr(coinsItemID),
		RewardItemLabel: "500 Coins",
		BuildJournal:    c.journal,
		OnReward:        clockReward,
	})
	api.PersistAttribute(clockBitsAttr)
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", c.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", c.handleConditionStep)
	noted := false
	api.OnItemOnObject(c.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnGroundItem(c.handleItemOnGroundItem, nil)
	api.OnGroundItemPickup(c.handleGroundItemPickup)
	api.OnObjectInteraction(c.handleObject)
	api.OnPlayerLogin(c.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", c.handleBootstrap)
	return c
}
