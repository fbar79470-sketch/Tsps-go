package quests

import (
	"math"
	"math/rand"
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Witch's House (WitchsHouse.Quest.js, 1005 lines,
// members). The words come from the "Witch's House" and
// "Boy" transcript pages; the Boy is indexed, so this
// plugin selects his variant by stage, answers the
// combat-level gate, runs the start hook and turns the
// final "Quest complete!" action into the ball hand-in.
// The garden items (door key, magnet, shed key, diary)
// and the shapeshifter are driven by object/item
// interactions.
//
// Stages (varp 226): 1 started, 2 magnet found, 3 back
// door unlocked, 5 diary read, 6 experiment defeated,
// 7 complete. 4 quest points, 6,325 Hitpoints XP.
//
// The doors and the basement gate are Doors pass-through
// gates; this plugin only refuses them (door:toggle)
// and spawns the shapeshifter on the way into the shed.
// Nora never changes the stage: a catch only costs the
// ball and the shed key, and the hand-in takes only the
// ball. The diary (2408) and ball (2407) are world
// ground spawns; this plugin only consumes/reads them.
// The basement boxes supply in-quest leather gloves;
// the east-room boxes are reachable straight after the
// ladder, so the pair can be found before the electric
// gate.
//
// Nora walks the garden's middle row, 2904-2930 on
// y 3463, a tile a tick, turning at both ends without a
// pause. She sees a player at most 3 tiles away when no
// tall hedge (a projectile-blocking tile) stands on the
// line between them, or between the player and her row;
// the low hedge stretches don't hide anyone.
//
// The cache item named SHED_KEY (4186) is not the
// quest's shed key; the quest's is 2411 (KEY_9).

const (
	whPage                 = "Witch's House"
	whVarp                 = 226
	whStageStarted         = 1
	whStageFoundMagnet     = 2
	whStageUnlockedBack    = 3
	whStageReadDiary       = 5
	whStageDefeated        = 6
	whStageComplete        = 7
	whStartHook            = "quest:witch-s-house:start"
	whCompleteActionID     = "uyv8q6"
	whBoyNPCID             = 3994
	whMouseNPCID           = 4000
	whNoraNPCID            = 3995
	whBallItemID           = 2407
	whDiaryItemID          = 2408
	whDoorKeyItemID        = 2409
	whMagnetItemID         = 2410
	whShedKeyItemID        = 2411 // KEY_9; SHED_KEY is 4186
	whCheeseItemID         = 1985
	whGlovesItemID         = 1059
	whFrontDoorObjectID    = 2861 // DOOR_102
	whBackDoorObjectID     = 2862 // DOOR_103
	whShedDoorObjectID     = 2863 // DOOR_104
	whFountainObjectID     = 2864 // FOUNTAIN_4
	whGateObjectID         = 2865 // GATE_66
	whGate2ObjectID        = 2866 // GATE_67
	whPottedPlantObjectID  = 2867 // POTTED_PLANT_3
	whCupboardShutObjectID = 2868 // CUPBOARD_24
	whCupboardOpenObjectID = 2869 // CUPBOARD_25
	whMouseHoleObjectID    = 2870 // no identifier constant
	whMouseHole2ObjectID   = 15518
	whMouseHole3ObjectID   = 15519
	whLadderDownObjectID   = 24718 // LADDER_322
	whLadderUpObjectID     = 24717 // LADDER_321
	whBoxesObjectID        = 24692
	whDrawersShutObjectID  = 24681 // DRAWERS_33
	whDrawersOpenObjectID  = 24682 // DRAWERS_34

	// The drawers shut themselves 100 ticks after opening.
	whShutByItselfTicks = 100
	whFullInventoryMsg  = "You couldn't hold all those items."
	whBoxesNothingMsg   = "You search the boxes but find nothing."

	// Live tiles: the front door's outside is west of
	// x 2901, the garden south of y 3466, the shed east
	// of x 2933.
	whHouseInsideMinX = 2901
	whGardenMaxY      = 3465
	whShedInsideMinX  = 2934

	whExperimentWanderRadius = 2
	whPickupFloorAnim        = 827 // human_pickupfloor
	whOpenCupboardAnim       = 542 // human_openhighcupboard
	whCupboardOpenSound      = 58  // cupboard_open
	whGateShockSound         = 575 // killerwatt_ball_attack
	whGateShockDelay         = 1   // the shock lands a tick after the message
	whGateShockFraction      = 0.2 // of max Hitpoints
	whCupboardOpenDelay      = 1
	whMouseDelay             = 1 // the mouse runs out a tick after the cheese
	whGlareDrainBase         = 1
	whGlareDrainPercent      = 6

	whNoraRow               = 3463
	whNoraWestX             = 2904
	whNoraEastX             = 2930
	whNoraSight             = 3
	whCaughtCastTicks       = 2
	whCaughtTeleportTicks   = 6
	whNoraCastGraphic       = 108 // curse_casting
	whNoraCastGraphicHeight = 92
	whNoraCurseProjectile   = 109 // curse_travel
	whNoraCurseStart        = 61
	whNoraCurseEnd          = 100
	whNoraCurseAngle        = 16
	whNoraCurseProgress     = 128
	// Projectile heights are quarter units here (the
	// packet sends them x4): 124 on the wire.
	whNoraCurseHeight   = 31
	whNoraImpactHeight  = 124
	whNoraImpactGraphic = 110 // curse_impact
	whNoraCastSound     = 127 // curse_cast_and_fire
	whNoraHitSound      = 126 // curse_hit
	whNoraSoundRadius   = 10
	whFoundDoorKeyMsg   = "You find a key hidden under the flower pot."
	whFoundMagnetMsg    = "You find a magnet in the cupboard."
	whFoundShedKeyMsg   = "You search for the secret compartment mentioned in the diary. Inside it you find a small key. You take the key."
	whHaveShedKeyMsg    = "You already have the key that was in the secret compartment in this fountain."
	whDiaryTitle        = "Witches' Diary"
	whRewardHitpointsXP = 6325
)

var whExperimentNPCIDs = []int{3996, 3997, 3998, 3999}

var whMouseHoleObjectIDs = map[int]bool{
	whMouseHoleObjectID: true, whMouseHole2ObjectID: true,
	whMouseHole3ObjectID: true,
}

var (
	whMouseTile       = game.Location{X: 2903, Y: 3466, Z: 0}
	whExperimentTile  = game.Location{X: 2935, Y: 3462, Z: 0}
	whBallSpawnTile   = game.Location{X: 2935, Y: 3460, Z: 0}
	whBasementTile    = game.Location{X: 2906, Y: 9876, Z: 0}
	whGroundFloorTile = game.Location{X: 2906, Y: 3476, Z: 0}
	whCaughtTile      = game.Location{X: 2929, Y: 3456, Z: 0} // beside the Boy
)

// whBoxesTable is the basement boxes' roll (wiki,
// estimated from 750 searches): nothing 1/2, cabbage
// 1/6.67, needle 1/7, thread 1/12, boots 1/10, gloves
// 1/26. Item 0 is nothing.
var whBoxesTable = []struct {
	itemID int
	name   string
	weight float64
}{
	{0, "", 1.0 / 2},
	{1965, "an old cabbage", 1.0 / 6.67},
	{1733, "a sewing needle", 1.0 / 7},
	{1734, "some sewing thread", 1.0 / 12},
	{1061, "a pair of leather boots", 1.0 / 10},
	{whGlovesItemID, "a pair of leather gloves", 1.0 / 26},
}

// whBasementBoxes are the cache Boxes (24692) placements
// in the basement: the first three in the west room
// behind the electric gate, the rest in the east room
// the ladder drops into.
var whBasementBoxes = []game.Location{
	{X: 2899, Y: 9871, Z: 0},
	{X: 2899, Y: 9872, Z: 0},
	{X: 2900, Y: 9872, Z: 0},
	{X: 2905, Y: 9872, Z: 0},
	{X: 2906, Y: 9872, Z: 0},
	{X: 2908, Y: 9873, Z: 0},
}

// whFormMessages are the game messages as each
// shapeshifter form dies.
var whFormMessages = [][]string{
	{"The shapeshifters' body begins to deform!", "The shapeshifter turns into a spider!"},
	{"The shapeshifters' body begins to twist!", "The shapeshifter turns into a bear!"},
	{"The shapeshifters' body pulses!", "The shapeshifter turns into a wolf!"},
	{"You finally kill the shapeshifter once and for all."},
}

// whDiaryPages are the Witches' Diary book 392 spreads,
// keyed by text component.
var whDiaryPages = []BookPage{
	{Lines: map[int]string{
		44: "<col=ff0000>2nd of Pentember", 45: "Experiment is growing larger", 46: "daily. Making excellent",
		47: "progress now. I am", 48: "currently feeding it on a", 49: "mixture of fungus, tar and", 50: "clay.",
		51: "It seems to like this", 52: "combination a lot!",
		60: "<col=ff0000>3rd of Pentember", 61: "Experiment still going", 62: "extremely well. Moved it to",
		63: "the wooden garden shed; it", 64: "does too much damage in the", 65: "house! It is getting very",
		66: "strong now, but", 67: "unfortunately is not too", 68: "intelligent yet. It has a really",
		69: "mean stare too!", 70: "<col=ff0000>4th of Pentember", 71: "Sausages for dinner tonight!",
		72: "Lovely!", 74: "<col=ff0000>5th of Pentember",
	}},
	{Lines: map[int]string{
		44: "A guy called Professor", 45: "Oddenstein installed a new", 46: "security system for me in",
		47: "the basement. He seems to", 48: "have a lot of good security", 49: "ideas.",
		60: "<col=ff0000>6th of Pentember", 61: "Don't want people getting", 62: "into my back garden to see",
		63: "the experiment. Professor", 64: "Oddenstein is fitting me a", 65: "new security system, after",
		66: "his successful installation in", 67: "the cellar.",
	}},
	{Lines: map[int]string{
		44: "<col=ff0000>7th of Pentember", 45: "That pesky kid keeps kicking", 46: "his ball into my garden. I",
		47: "swear, if he does it AGAIN,", 48: "I'm going to lock his ball", 49: "away in the shed.",
		51: "<col=ff0000>8th of Pentember", 52: "The security system is done.", 53: "By Zamorak! Wow, is it",
		54: "contrived! Now, to open my", 55: "own back door, I lure a", 56: "mouse out of a hole in the",
		57: "back porch, I fit a magic", 58: "curved piece of metal to the",
		60: "harness on its back, the", 61: "mouse goes back in the hole,", 62: "and the door unlocks! The",
		63: "prof tells me that this is", 64: "cutting edge technology! As", 65: "an added precaution I have",
		66: "hidden the key to the shed in", 67: "a secret compartment of the", 68: "fountain in the garden. No",
		69: "one will ever look there!", 71: "<col=ff0000>9th of Pentember", 72: "Still can't think of a good",
		73: "name for 'The Experiment'.", 74: "Leaning towards 'Fritz'...",
	}},
	{Lines: map[int]string{
		44: "Although am considering", 45: "Lucy as it reminds me of", 46: "my mother!",
	}},
}

type witchsHouse struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	area  *game.Area
	// random is the boxes roll (Math.random upstream);
	// injectable for tests.
	random func() float64

	mu           sync.Mutex
	experimentBy map[*game.Player]*game.NPC
	mouseBy      map[*game.Player]*game.NPC
	caught       map[*game.Player]bool
	// openFurniture is open furniture by tile, so a manual
	// shut cancels the shut-by-itself timer. The token
	// identifies the opening.
	openFurniture map[game.Location]any
	// noraPatrol is Nora's shared patrol state.
	noraDirection int
	noraWait      int
}

func (w *witchsHouse) held(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1)
}

func (w *witchsHouse) wearingGloves(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.HandsSlot).ID() == whGlovesItemID
}

func (w *witchsHouse) later(ticks int, fn func()) {
	scheduleLater(w.rt, ticks, fn)
}

func whObjectBox(p *game.Player, itemID int, text string) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewItemStatementDialogue(0, itemID, text))
	p.GetDialogueManager().StartDialogues(builder)
}

func (w *witchsHouse) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to the <col=800000>little boy</col>",
			"standing by the long garden just <col=800000>north of Taverley</col>.",
			"",
			"I must be able to defeat a <col=800000>level 53 enemy</col>.",
		}
	}
	history := []string{
		"<str>A small boy kicked his ball into the nearby garden.</str>",
		"<str>I agreed to retrieve it for him.</str>",
		"",
	}
	switch {
	case stage == whStageStarted:
		return append(history, "I should find a way into the <col=800000>garden</col> where the ball is.")
	case stage == whStageFoundMagnet:
		return append(history, "I found a <col=800000>magnet</col> in a basement cupboard.")
	case stage >= whStageUnlockedBack && stage < whStageDefeated:
		return append(history,
			"<str>I found a magnet in a basement cupboard.</str>",
			"<str>I worked out how to unlock the back door to the garden.</str>",
			"",
			"The boy's ball is locked in the <col=800000>garden shed</col>.")
	case stage == whStageDefeated:
		return append(history,
			"Now the <col=800000>shapeshifter</col> is dead, I should return the boy's <col=800000>ball</col>.")
	default:
		return append(history,
			"<str>I defeated the witch's strange experiment.</str>",
			"<str>I returned the child's ball to him.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
}

func whReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillHitpoints, whRewardHitpointsXP)
	}
}

func (w *witchsHouse) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != whBoyNPCID {
		return nil
	}
	p := ctx.Player
	stage := w.quest.GetStage(p)
	switch {
	case stage >= whStageComplete:
		return p81Variant("Boy", "after-witch-s-house")
	case stage >= whStageStarted && w.held(p, whBallItemID):
		return p81Variant(whPage, "finishing-up")
	case stage >= whStageStarted:
		return p81Variant(whPage, "getting-started-talking-to-him-again")
	default:
		return p81Variant(whPage, "getting-started")
	}
}

func (w *witchsHouse) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(event.Text), "below level 10 combat") {
		return p81Answer(event.Player.Skills().CombatLevel() < 10)
	}
	return nil
}

func (w *witchsHouse) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != whBoyNPCID || event.Hook != whStartHook {
		return
	}
	if w.quest.GetStage(event.Player) < whStageStarted {
		w.quest.SetStage(event.Player, whStageStarted)
	}
}

// handleAction: the speech's "Quest complete!" action
// takes the ball only; the keys and diary stay.
func (w *witchsHouse) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != whBoyNPCID || event.StepID != whCompleteActionID {
		return
	}
	p := event.Player
	if !w.held(p, whBallItemID) || w.quest.IsComplete(p) {
		return
	}
	p81Delete(p, whBallItemID, 1)
	w.quest.Complete(p, CompleteOptions{})
}

// searchPottedPlant: with a full bag the key lands on
// the player's own tile instead.
func (w *witchsHouse) searchPottedPlant(p *game.Player) {
	if w.held(p, whDoorKeyItemID) {
		w.rt.startTranscript(p, whBoyNPCID, whPage,
			"the-witch-s-house-searching-the-plant-pot-for-the-key-searching-the-plant-pot-with-a-key-already", nil)
		return
	}
	p.PerformAnimation(whPickupFloorAnim, 0)
	if p81FreeSlots(p) > 0 {
		p81Give(p, whDoorKeyItemID, 1)
	} else if manager := w.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, p.Location(),
			whDoorKeyItemID, 1, nil, false, -1, false, nil))
	}
	whObjectBox(p, whDoorKeyItemID, whFoundDoorKeyMsg)
}

// whBasementRoom: the gate column splits the basement;
// the west room holds the cupboard.
func whBasementRoom(x int) string {
	if x <= 2902 {
		return "west"
	}
	return "east"
}

// searchBoxes: both basement rooms serve the handout;
// only the room the player is standing in can be
// searched. Searching with a full inventory always
// yields nothing.
func (w *witchsHouse) searchBoxes(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != whBoxesObjectID {
		return
	}
	p, location := event.Player, event.Location
	if location.Z != 0 {
		return
	}
	known := false
	for _, box := range whBasementBoxes {
		if box.X == location.X && box.Y == location.Y {
			known = true
			break
		}
	}
	if !known {
		return
	}
	at := p.Location()
	if at.Z != 0 || at.X < 2897 || at.X > 2909 || at.Y < 9870 || at.Y > 9878 {
		return
	}
	if whBasementRoom(at.X) != whBasementRoom(location.X) {
		return
	}
	event.Handled = true
	if p81FreeSlots(p) <= 0 {
		p.SendMessage(whBoxesNothingMsg)
		return
	}
	roll := w.random
	if roll == nil {
		roll = rand.Float64
	}
	found := whRollBoxes(roll())
	if found == nil {
		p.SendMessage(whBoxesNothingMsg)
		return
	}
	p81Give(p, found.itemID, 1)
	p.SendMessage("You find " + found.name + " in the bottom of one of the boxes!")
}

// whRollBoxes is one roll on the boxes' table: nil for
// nothing.
func whRollBoxes(roll float64) *struct {
	itemID int
	name   string
	weight float64
} {
	total := 0.0
	for _, row := range whBoxesTable {
		total += row.weight
	}
	at := roll * total
	for i := range whBoxesTable {
		row := &whBoxesTable[i]
		if at < row.weight {
			if row.itemID == 0 {
				return nil
			}
			return row
		}
		at -= row.weight
	}
	return nil
}

func (w *witchsHouse) replaceObject(object plugins.GameObject, newID int) plugins.GameObject {
	if object == nil || w.api == nil {
		return nil
	}
	manager := w.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	at := object.Location()
	manager.Deregister(object, true)
	next := game.NewGameObject(newID, at, object.Type(), object.Face(), nil)
	manager.Register(next, true)
	return next
}

// openFurnitureLoc swaps in the open loc and shuts it
// again by itself, unless someone shuts it first.
func (w *witchsHouse) openFurnitureLoc(object plugins.GameObject, openID, shutID int) {
	opened := w.replaceObject(object, openID)
	if opened == nil {
		return
	}
	key := opened.Location()
	token := new(int)
	w.mu.Lock()
	w.openFurniture[key] = token
	w.mu.Unlock()
	w.later(whShutByItselfTicks, func() {
		w.mu.Lock()
		if w.openFurniture[key] != token {
			w.mu.Unlock()
			return
		}
		delete(w.openFurniture, key)
		w.mu.Unlock()
		w.replaceObject(opened, shutID)
	})
}

func (w *witchsHouse) shutFurnitureLoc(object plugins.GameObject, shutID int) {
	if object != nil {
		w.mu.Lock()
		delete(w.openFurniture, object.Location())
		w.mu.Unlock()
	}
	w.replaceObject(object, shutID)
}

// handleDrawers: the house's drawers open on arrival and
// hold nothing.
func (w *witchsHouse) handleDrawers(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID == whDrawersShutObjectID {
		w.openFurnitureLoc(event.Object, whDrawersOpenObjectID, whDrawersShutObjectID)
		return
	}
	if p81OptionOf(event) == "close" {
		w.shutFurnitureLoc(event.Object, whDrawersShutObjectID)
		return
	}
	event.Player.SendMessage("The drawers are empty.")
}

// takeMagnet: a full bag must not advance the durable
// stage; the magnet is only found once it is actually
// in the inventory, so the player can retry later.
func (w *witchsHouse) takeMagnet(p *game.Player) bool {
	if p81FreeSlots(p) <= 0 {
		p.SendMessage(whFullInventoryMsg)
		return false
	}
	p81Give(p, whMagnetItemID, 1)
	if !w.held(p, whMagnetItemID) {
		p.SendMessage(whFullInventoryMsg)
		return false
	}
	if w.quest.GetStage(p) == whStageStarted {
		w.quest.SetStage(p, whStageFoundMagnet)
	}
	whObjectBox(p, whMagnetItemID, whFoundMagnetMsg)
	return true
}

// openCupboard: the reach and sound first; the open
// cupboard and the magnet a tick later.
func (w *witchsHouse) openCupboard(event *plugins.ObjectInteractionEvent) {
	p, object := event.Player, event.Object
	p.PerformAnimation(whOpenCupboardAnim, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(whCupboardOpenSound, 1, 0)
	}
	w.later(whCupboardOpenDelay, func() {
		w.openFurnitureLoc(object, whCupboardOpenObjectID, whCupboardShutObjectID)
		if !w.held(p, whMagnetItemID) {
			w.takeMagnet(p)
		}
	})
}

func (w *witchsHouse) searchOpenCupboard(p *game.Player) {
	if w.held(p, whMagnetItemID) {
		w.rt.startTranscript(p, whBoyNPCID, whPage,
			"the-witch-s-house-searching-the-cupboard-for-the-magnet-searching-the-cupboard-again-with-a-magnet-already", nil)
		return
	}
	w.takeMagnet(p)
}

func (w *witchsHouse) handleCupboard(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID == whCupboardShutObjectID {
		w.openCupboard(event)
		return
	}
	if p81OptionOf(event) == "shut" {
		w.shutFurnitureLoc(event.Object, whCupboardShutObjectID)
		return
	}
	w.searchOpenCupboard(event.Player)
}

func (w *witchsHouse) searchFountain(p *game.Player) {
	w.mu.Lock()
	caught := w.caught[p]
	w.mu.Unlock()
	if caught {
		return
	}
	if w.held(p, whShedKeyItemID) {
		whObjectBox(p, whShedKeyItemID, whHaveShedKeyMsg)
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage(whFullInventoryMsg)
		return
	}
	p81Give(p, whShedKeyItemID, 1)
	if !w.held(p, whShedKeyItemID) {
		return
	}
	whObjectBox(p, whShedKeyItemID, whFoundShedKeyMsg)
}

func (w *witchsHouse) spawnExperiment(p *game.Player) {
	npc := p81SpawnOwner(w.api, whExperimentNPCIDs[0], whExperimentTile, p)
	if npc == nil {
		return
	}
	npc.SetOwner(p)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(whExperimentWanderRadius)
	}
	// Quest spawn: without this its death queues the
	// definition's own respawn, leaving an untracked
	// shapeshifter behind in the shed.
	npc.SetSkipDefaultRespawn(true)
	w.mu.Lock()
	w.experimentBy[p] = npc
	w.mu.Unlock()
}

func (w *witchsHouse) ensureExperiment(p *game.Player) {
	w.mu.Lock()
	_, tracked := w.experimentBy[p]
	w.mu.Unlock()
	if !tracked {
		w.spawnExperiment(p)
	}
}

// enterShed: every way in brings out a fresh
// shapeshifter, the old one gone, even once it has been
// beaten.
func (w *witchsHouse) enterShed(p *game.Player) {
	if w.quest.GetStage(p) >= whStageComplete {
		return
	}
	w.mu.Lock()
	old := w.experimentBy[p]
	delete(w.experimentBy, p)
	w.mu.Unlock()
	if old != nil && w.api != nil {
		w.api.RemoveNpc(old)
	}
	w.spawnExperiment(p)
}

// dropBall drops the ball on the crate, where the shed's
// own ball lies.
func (w *witchsHouse) dropBall(p *game.Player) {
	if manager := w.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, whBallSpawnTile,
			whBallItemID, 1, nil, false, -1, false, nil))
	}
}

// ballSpawnPresent: the shed's ball is a ground spawn
// (back 100 ticks after a pickup); only drop one if it
// is gone.
func (w *witchsHouse) ballSpawnPresent() bool {
	manager := w.api.GetItemOnGroundManager()
	if manager == nil {
		return false
	}
	for _, ground := range manager.Items() {
		if ground != nil && ground.ItemID == whBallItemID &&
			ground.Position == whBallSpawnTile {
			return true
		}
	}
	return false
}

// weaken is the glare: 1 + 6% off the current Attack,
// Strength and Defence.
func whWeaken(p *game.Player) {
	skills := p.Skills()
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		level := skills.CurrentLevel(skill)
		drain := whGlareDrainBase + level*whGlareDrainPercent/100
		skills.SetCurrentLevel(skill, max(0, level-drain), true)
	}
}

// handleBallPickup: taking the shed's ball before the
// experiment dies leaves the player weakened and the
// ball where it is; the attempt also brings out an
// experiment that is missing (after a relog inside the
// shed).
func (w *witchsHouse) handleBallPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != whBallItemID {
		return
	}
	loc := event.Location
	if absInt(loc.X-whBallSpawnTile.X) > 2 || absInt(loc.Y-whBallSpawnTile.Y) > 2 ||
		loc.Z != whBallSpawnTile.Z {
		return
	}
	p := event.Player
	if w.quest.GetStage(p) >= whStageDefeated {
		return
	}
	event.Handled = true
	w.ensureExperiment(p)
	p.SendMessage("The shapeshifter glares at you. You feel slightly weakened.")
	whWeaken(p)
	// Until now it only wandered; the glare turns it on
	// the player.
	w.mu.Lock()
	experiment := w.experimentBy[p]
	w.mu.Unlock()
	if experiment != nil && experiment.GetCombat() != nil {
		experiment.GetCombat().Attack(&p.Mobile)
	}
}

// handleExperimentBeforeDeath: each shapeshifter form
// dies into the next; the fourth one stays dead.
func (w *witchsHouse) handleExperimentBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	index := -1
	for i, id := range whExperimentNPCIDs {
		if npc.ContentID() == id {
			index = i
			break
		}
	}
	if index == -1 {
		return
	}
	owner := npc.Owner()
	if owner == nil {
		return
	}
	w.mu.Lock()
	tracked := w.experimentBy[owner] == npc
	if tracked {
		delete(w.experimentBy, owner)
	}
	w.mu.Unlock()
	if !tracked {
		return
	}
	if index == len(whExperimentNPCIDs)-1 {
		if w.quest.GetStage(owner) < whStageDefeated {
			w.quest.SetStage(owner, whStageDefeated)
		}
		owner.SendMessage(whFormMessages[index][0])
		if !w.ballSpawnPresent() {
			w.dropBall(owner)
		}
		return
	}
	location := npc.Location()
	if w.api != nil {
		w.api.RemoveNpc(npc)
	}
	next := p81SpawnOwner(w.api, whExperimentNPCIDs[index+1], location, owner)
	if next != nil {
		next.SetOwner(owner)
		if coordinator := next.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(whExperimentWanderRadius)
		}
		next.SetSkipDefaultRespawn(true)
		w.mu.Lock()
		w.experimentBy[owner] = next
		w.mu.Unlock()
		// Each new form fights on at once.
		if next.GetCombat() != nil {
			next.GetCombat().Attack(&owner.Mobile)
		}
	}
	for _, line := range whFormMessages[index] {
		owner.SendMessage(line)
	}
	event.PreventDeath = true
}

// refuseFrontDoor: the front door wants the door key
// going in; leaving is always free.
func (w *witchsHouse) refuseFrontDoor(p *game.Player) bool {
	if p.Location().X >= whHouseInsideMinX {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < whStageStarted || stage >= whStageComplete {
		p.SendMessage("It would be rude to break into this house.")
		return true
	}
	if w.held(p, whDoorKeyItemID) {
		return false
	}
	p.SendMessage("This door is locked.")
	return true
}

// refuseBackDoor: the back door stays locked until the
// mouse carries the magnet.
func (w *witchsHouse) refuseBackDoor(p *game.Player) bool {
	if w.quest.GetStage(p) >= whStageUnlockedBack {
		return false
	}
	p.SendMessage("The door is locked.")
	w.rt.startTranscript(p, whBoyNPCID, whPage,
		"the-witch-s-house-attempting-to-open-the-garden-door-without-unlocking-it", nil)
	return true
}

// refuseShedDoor: the shed door wants the shed key on
// every way in, the experiment beaten or not.
func (w *witchsHouse) refuseShedDoor(p *game.Player) bool {
	if p.Location().X >= whShedInsideMinX {
		return false
	}
	if w.held(p, whShedKeyItemID) {
		return false
	}
	p.SendMessage("The shed door is locked.")
	return true
}

// shock: bare hands on the gate — the message, then a
// fifth of the player's Hitpoints a tick later.
func (w *witchsHouse) shock(p *game.Player) {
	p.SendMessage("As your hands touch the gate you feel a shock.")
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(whGateShockSound, 1, 0)
	}
	damage := int(math.Floor(float64(p.Skills().MaxLevel(game.SkillHitpoints)) * whGateShockFraction))
	w.later(whGateShockDelay, func() {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
		}
	})
}

// handleDoorToggle: Doors asks here before opening a
// door; a refusal is handled here and an allowed
// crossing is left to its pass-through gate, which
// walks the player across.
func (w *witchsHouse) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case whFrontDoorObjectID:
		if w.refuseFrontDoor(p) {
			event.Handled = true
		}
	case whBackDoorObjectID:
		if p.Location().Y > whGardenMaxY && w.refuseBackDoor(p) {
			event.Handled = true
		}
	case whShedDoorObjectID:
		if w.refuseShedDoor(p) {
			event.Handled = true
			return
		}
		if p.Location().X < whShedInsideMinX {
			w.enterShed(p)
		}
	case whGateObjectID, whGate2ObjectID:
		if !w.wearingGloves(p) {
			event.Handled = true
			w.shock(p)
		}
	}
}

// claimBasementLadder: the basement ladders land where
// live does, not on the map's other end. Ladders asks
// first, then climbs with its animation and timing to
// the given tile.
func (w *witchsHouse) claimBasementLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	down := request.ObjectID == whLadderDownObjectID
	if !down && request.ObjectID != whLadderUpObjectID {
		return
	}
	request.Handled = true
	tile := whGroundFloorTile
	name := "ladders:climbUp"
	if down {
		tile = whBasementTile
		name = "ladders:climbDown"
	}
	if w.api != nil {
		w.api.EmitCustomEvent(name, &ladders.ClimbEvent{
			Player: request.Player, Destination: &tile,
		})
	}
}

func (w *witchsHouse) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch event.ObjectID {
	case whBoxesObjectID:
		w.searchBoxes(event)
	case whPottedPlantObjectID:
		event.Handled = true
		w.searchPottedPlant(event.Player)
	case whDrawersShutObjectID, whDrawersOpenObjectID:
		event.Handled = true
		w.handleDrawers(event)
	case whCupboardShutObjectID, whCupboardOpenObjectID:
		event.Handled = true
		w.handleCupboard(event)
	case whFountainObjectID:
		event.Handled = true
		w.searchFountain(event.Player)
	}
}

// useCheeseOnHole: the player bends down and the
// owner-only mouse runs out a tick later.
func (w *witchsHouse) useCheeseOnHole(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	p81Delete(p, whCheeseItemID, 1)
	p.PerformAnimation(whPickupFloorAnim, 0)
	w.later(whMouseDelay, func() {
		w.mu.Lock()
		tracked := w.mouseBy[p]
		delete(w.mouseBy, p)
		w.mu.Unlock()
		if tracked != nil && w.api != nil {
			w.api.RemoveNpc(tracked)
		}
		mouse := p81SpawnOwner(w.api, whMouseNPCID, whMouseTile, p)
		if mouse != nil {
			mouse.SetOwner(p)
			if coordinator := mouse.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(1)
			}
			w.mu.Lock()
			w.mouseBy[p] = mouse
			w.mu.Unlock()
		}
		w.rt.startTranscript(p, whBoyNPCID, whPage,
			"the-witch-s-house-after-dropping-cheese-in-front-of-the-mouse-hole", nil)
	})
}

// useShedKeyOnDoor: the shed key on the shed door opens
// it like Open with the key held.
func (w *witchsHouse) useShedKeyOnDoor(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	if p.Location().X < whShedInsideMinX {
		w.enterShed(p)
	}
	if w.api != nil {
		w.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
			Player: p, Object: event.Object,
		})
	}
}

func (w *witchsHouse) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == whShedKeyItemID && event.ObjectID == whShedDoorObjectID {
		w.useShedKeyOnDoor(event)
		return
	}
	if event.ItemID == whCheeseItemID && whMouseHoleObjectIDs[event.ObjectID] {
		w.useCheeseOnHole(event)
	}
}

func (w *witchsHouse) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != whMagnetItemID {
		return
	}
	p := event.Player
	w.mu.Lock()
	tracked := w.mouseBy[p]
	w.mu.Unlock()
	if tracked == nil || event.Target != tracked {
		return
	}
	event.Handled = true
	stage := w.quest.GetStage(p)
	if stage >= whStageUnlockedBack {
		w.rt.startTranscript(p, whBoyNPCID, whPage,
			"the-witch-s-house-using-a-magnet-on-the-mouse-using-a-magnet-on-a-mouse-while-the-door-is-unlocked", nil)
		return
	}
	if stage < whStageFoundMagnet {
		w.rt.startTranscript(p, whBoyNPCID, whPage,
			"the-witch-s-house-using-a-magnet-on-the-mouse-using-a-magnet-without-previously-searching-the-cupboard", nil)
		return
	}
	p81Delete(p, whMagnetItemID, 1)
	if w.api != nil {
		w.api.RemoveNpc(tracked)
	}
	w.mu.Lock()
	delete(w.mouseBy, p)
	w.mu.Unlock()
	w.quest.SetStage(p, whStageUnlockedBack)
	w.rt.startTranscript(p, whBoyNPCID, whPage,
		"the-witch-s-house-using-a-magnet-on-the-mouse", nil)
}

var whReadOption = regexp.MustCompile(`(?i)read`)

// handleItemAction: reading the diary opens the book and
// counts as read straight away.
func (w *witchsHouse) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != whDiaryItemID {
		return
	}
	if event.Option != "" && !whReadOption.MatchString(event.Option) {
		return
	}
	event.Handled = true
	p := event.Player
	if w.quest.GetStage(p) == whStageUnlockedBack {
		w.quest.SetStage(p, whStageReadDiary)
	}
	w.rt.openBook(p, whDiaryTitle, whDiaryPages, nil)
}

// ---- Nora and the garden ----

// walkNora is her own patrol, every tick: the area may
// never see her enter (she spawns inside it), so the
// wander and walk-home logic is switched off here, and a
// step that cannot be taken, or a tile off her row, is
// dropped and walked back from rather than left to stall
// the patrol for good.
func (w *witchsHouse) walkNora(npc *game.NPC) {
	npc.SetScriptedMovement(true)
	w.mu.Lock()
	if w.noraWait > 0 {
		w.noraWait--
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	queue := npc.MovementQueue()
	if queue == nil {
		return
	}
	if queue.IsStepBlocked() {
		queue.Reset(true)
	}
	at := npc.Location()
	if at.Y != whNoraRow {
		w.stepBackToRow(npc, queue)
		return
	}
	if queue.Size() > 0 {
		return
	}
	w.mu.Lock()
	if at.X >= whNoraEastX {
		w.noraDirection = -1
	} else if at.X <= whNoraWestX {
		w.noraDirection = 1
	}
	direction := w.noraDirection
	w.mu.Unlock()
	queue.AddSteps(game.Location{X: at.X + direction, Y: at.Y, Z: at.Z})
}

// stepBackToRow: off her row, she heads for its nearest
// patrol tile one walkable step at a time: straight at
// it, else along one axis.
func (w *witchsHouse) stepBackToRow(npc *game.NPC, queue *game.MovementQueue) {
	queue.Reset(true)
	at := npc.Location()
	targetX := min(max(at.X, whNoraWestX), whNoraEastX)
	dx := signInt(targetX - at.X)
	dy := signInt(whNoraRow - at.Y)
	for _, step := range [][2]int{{dx, dy}, {dx, 0}, {0, dy}, {-1, 0}, {1, 0}} {
		if step[0] == 0 && step[1] == 0 {
			continue
		}
		next := game.Location{X: at.X + step[0], Y: at.Y + step[1], Z: at.Z}
		if queue.CanWalkTo(next, at) {
			queue.AddSteps(next)
			return
		}
	}
}

func signInt(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// noraHunts: only a player on the quest's way through
// the garden; the back door opens at this stage.
func (w *witchsHouse) noraHunts(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	return stage >= whStageUnlockedBack && stage < whStageComplete
}

func (w *witchsHouse) tallHedge(x, y, z int) bool {
	if w.rt.clipping == nil {
		return false
	}
	return w.rt.clipping(x, y, z)&game.ProjectileTileBlocked != 0
}

// whTilesBetween are the tiles strictly between two
// tiles, along the straight line from one to the other.
func whTilesBetween(fromX, fromY, toX, toY int) [][2]int {
	steps := max(absInt(toX-fromX), absInt(toY-fromY))
	var tiles [][2]int
	for i := 1; i < steps; i++ {
		tiles = append(tiles, [2]int{
			int(math.Round(float64(fromX) + float64(toX-fromX)*float64(i)/float64(steps))),
			int(math.Round(float64(fromY) + float64(toY-fromY)*float64(i)/float64(steps))),
		})
	}
	return tiles
}

// noraSees: within 3 tiles, with no tall hedge between
// the player and her, nor between the player and her
// row.
func (w *witchsHouse) noraSees(npc *game.NPC, p *game.Player) bool {
	from := npc.Location()
	to := p.Location()
	if from.Z != to.Z {
		return false
	}
	if max(absInt(to.X-from.X), absInt(to.Y-from.Y)) > whNoraSight {
		return false
	}
	towardRow := signInt(from.Y - to.Y)
	for y := to.Y + towardRow; towardRow != 0 && y != from.Y; y += towardRow {
		if w.tallHedge(to.X, y, to.Z) {
			return false
		}
	}
	for _, tile := range whTilesBetween(to.X, to.Y, from.X, from.Y) {
		if w.tallHedge(tile[0], tile[1], to.Z) {
			return false
		}
	}
	return true
}

// sendToBoy: out next to the Boy with the ball and the
// shed key taken; the stage stays.
func (w *witchsHouse) sendToBoy(p *game.Player) {
	w.mu.Lock()
	if !w.caught[p] {
		w.mu.Unlock()
		return // already finished by a logout mid-catch
	}
	delete(w.caught, p)
	w.mu.Unlock()
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if !p.IsRegistered() {
		return
	}
	w.finishCatch(p)
}

func (w *witchsHouse) finishCatch(p *game.Player) {
	p81Move(p, whCaughtTile)
	for _, itemID := range []int{whBallItemID, whShedKeyItemID} {
		if p.Inventory() != nil {
			p81Delete(p, itemID, p.Inventory().GetAmount(itemID))
		}
	}
}

func (w *witchsHouse) castCurse(npc *game.NPC, p *game.Player) {
	npc.ForceChat("Klarata... Sepptento... Valkan!")
	npc.PerformGraphic(whNoraCastGraphic, whNoraCastGraphicHeight, 0)
	game.CreateProjectile(npc, p, whNoraCurseProjectile,
		whNoraCurseStart, whNoraCurseEnd, whNoraCurseHeight, whNoraCurseHeight).
		WithAngle(whNoraCurseAngle).WithProgress(whNoraCurseProgress).SendProjectile()
	p.PerformGraphic(whNoraImpactGraphic, whNoraImpactHeight, whNoraCurseEnd)
	at := npc.Location()
	target := p.Location()
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: whNoraCastSound, X: at.X, Y: at.Y, Level: at.Z,
		Radius: whNoraSoundRadius, Source: npc,
	})
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: whNoraHitSound, X: target.X, Y: target.Y, Level: target.Z,
		Delay: whNoraCurseEnd, Radius: whNoraSoundRadius, Source: npc,
	})
}

// catchPlayer: she stops for the whole catch and walks
// on the tick after the teleport.
func (w *witchsHouse) catchPlayer(npc *game.NPC, p *game.Player) {
	w.mu.Lock()
	w.caught[p] = true
	w.noraWait = whCaughtTeleportTicks
	w.mu.Unlock()
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	loc := p.Location()
	npc.SetPositionToFace(&loc)
	npc.ForceChat("Stop! Thief!")
	w.later(whCaughtCastTicks, func() { w.castCurse(npc, p) })
	w.later(whCaughtTeleportTicks, func() { w.sendToBoy(p) })
}

// processGarden is the WitchsGarden area process: Nora's
// patrol and catch check, once per tick she is a member.
func (w *witchsHouse) processGarden(actor game.AreaActor) {
	if actor == nil || !actor.IsNPC() {
		return
	}
	npc := actor.AsNPC()
	if npc == nil || npc.ContentID() != whNoraNPCID {
		return
	}
	w.walkNora(npc)
	if w.area == nil {
		return
	}
	for _, p := range w.area.GetPlayers() {
		w.mu.Lock()
		caught := w.caught[p]
		w.mu.Unlock()
		if caught || !w.noraHunts(p) || !w.noraSees(npc, p) {
			continue
		}
		w.catchPlayer(npc, p)
		break
	}
}

func (w *witchsHouse) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Logging out mid-catch still ends the catch before
	// the logout save: the ball and the shed key are
	// taken and the player is saved next to the Boy, as
	// the teleport would have left them.
	w.mu.Lock()
	caught := w.caught[p]
	delete(w.caught, p)
	experiment := w.experimentBy[p]
	mouse := w.mouseBy[p]
	delete(w.experimentBy, p)
	delete(w.mouseBy, p)
	w.mu.Unlock()
	if caught {
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		w.finishCatch(p)
	}
	if w.api != nil {
		if experiment != nil {
			w.api.RemoveNpc(experiment)
		}
		if mouse != nil {
			w.api.RemoveNpc(mouse)
		}
	}
}

func registerWitchsHouse(rt *runtime, api *plugins.Api) *witchsHouse {
	w := &witchsHouse{
		rt: rt, api: api,
		experimentBy:  map[*game.Player]*game.NPC{},
		mouseBy:       map[*game.Player]*game.NPC{},
		caught:        map[*game.Player]bool{},
		openFurniture: map[game.Location]any{},
		noraDirection: 1,
	}
	w.quest = rt.registerQuest(api, QuestDef{
		Key:             "witchs_house",
		Name:            whPage,
		VarpID:          whVarp,
		HasVarp:         true,
		StartedValue:    intPtr(whStageStarted),
		CompletionValue: intPtr(whStageComplete),
		QuestPoints:     4,
		XPRewards: []XPReward{
			{SkillID: game.SkillHitpoints, Amount: whRewardHitpointsXP, Label: "Hitpoints"},
		},
		BuildJournal: w.journal,
		OnReward:     whReward,
	})
	rt.witchsHouse = w
	// The row Nora walks and the paths around its hedges,
	// as far as the shed door.
	w.area = game.NewArea("WitchsGarden",
		[]game.Boundary{game.NewBoundary(2901, 2933, 3460, 3466, 0)})
	w.area.ProcessHook = w.processGarden
	api.RegisterArea(w.area)
	api.OnNpcDialogueVariant(w.selectVariant)
	api.OnNpcDialogueCondition(w.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", w.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", w.handleAction)
	api.OnCustomEvent("door:toggle", w.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", w.claimBasementLadder)
	api.OnObjectInteraction(w.handleObjectInteraction)
	api.OnNpcBeforeDeath(w.handleExperimentBeforeDeath)
	noted := false
	api.OnItemOnObject(w.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(w.handleItemOnNpc, nil)
	api.OnItemAction(w.handleItemAction)
	api.OnGroundItemPickup(w.handleBallPickup)
	api.OnPlayerLogout(w.handleLogout)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	return w
}
