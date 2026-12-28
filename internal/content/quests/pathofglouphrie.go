package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Path of Glouphrie (members), ported from
// PathOfGlouphrie.Quest.js (~2,050 lines).
//
// Stages are the cache's own (varbit 15288 "pog", varp
// 3992): 0 not started, 2 started, 4 Golrie asked,
// 6 storeroom, 8/10/12 monolith puzzle, 14 diary read,
// 16 chime made + diary read (machine ready), 18 machine
// activated, 20 evil creature killed, 22 find Longramble,
// 24 coordinates, 26 Longramble met, 28 traded, 30/32/34
// spirit-tree talks, 36 tree healed (chime used), 38 tree
// chimed/healed stage, 40 tree thanked, 42 sewers,
// 44 warped depths, 46 terrorbirds defeated, 48 final
// cutscene, 50 complete. Sibling varbits 15289-15298 and
// lamp varbits 15305-15308 are sent alongside.
//
// Requirements: The Eyes of Glouphrie, Waterfall Quest and
// Tree Gnome Village complete; 60 Strength, 56 Slayer,
// 56 Thieving, 47 Ranged, 45 Agility (unboosted maxima).
// Rewards: 2 Quest Points and four magic lamps (30,000
// Strength / 20,000 Slayer / 5,000 Thieving / 5,000 Magic
// XP), claimed from Hazelmere if the inventory was full.
//
// Gaps / approximations (fail closed, named):
//   - Monoliths are not simulated as pushable owner NPCs
//     with captured anchors/clipping; each Talk-to/click on
//     a monolith NPC during the puzzle advances a persisted
//     push counter (6 pushes: stages 8 -> 10 -> 12), and
//     the chest gates read that counter exactly as upstream
//     reads monolithProgress. Positions are not validated.
//   - The storeroom is not instanced and the strongroom
//     gate loc is not removed from the shared map; unlocking
//     records the earned bit and advances the stage.
//   - Yewnock's machine keeps upstream's random puzzle
//     (first-slot target + two-slot sum, discs inserted by
//     using them on the machine, exchanger splits discs),
//     but the 848 interface is only opened/rendered through
//     the sender seam when present; targets are also sent
//     as a chat message so the puzzle is solvable without
//     it. The disc-picker sub-interface has no hook (as
//     upstream notes).
//   - Cutscene camera/fade tracks are not played; the
//     transcript lines play and the final action teleports
//     to Hazelmere's house. Dumpling/terrorbirds are
//     owner-spawned through the api seam when available;
//     without a spawn seam their deaths cannot occur and
//     the stage does not advance (fail closed).
//   - Destroyed magic lamps cannot be reclaimed (upstream).

const (
	pogPage      = "The Path of Glouphrie"
	pogGolriePg  = "Golrie"
	pogStartHook = "quest:the-path-of-glouphrie:start"

	pogVarp          = 3992
	pogVarbitStage   = 15288
	pogVarbitBowl    = 15289
	pogVarbitChime   = 15290
	pogVarbitDiary1  = 15291
	pogVarbitWatcher = 15294
	pogVarbitGolrie  = 15295
	pogVarbitLong    = 15296
	pogVarbitDeliver = 15297
	pogVarbitBolren  = 15298

	pogStageStarted   = 2
	pogStageGolrie    = 4
	pogStageStoreroom = 6
	pogStageMonoStart = 8
	pogStageMonoMid   = 10
	pogStageMonoDone  = 12
	pogStageDiary     = 14
	pogStageChime     = 16
	pogStageMachine   = 18
	pogStageKilled    = 20
	pogStageFindLong  = 22
	pogStageCoords    = 24
	pogStageLongMet   = 26
	pogStageTraded    = 28
	pogStageTree1     = 30
	pogStageTree2     = 32
	pogStageTreeReady = 34
	pogStageTreeHeal  = 36
	pogStageTreeChime = 38
	pogStageTreeThank = 40
	pogStageSewer     = 42
	pogStageWarped    = 44
	pogStageBirds     = 46
	pogStageFinal     = 48
	pogStageComplete  = 50

	pogBolren      = 4963
	pogGolrie      = 892
	pogGolrie2     = 4183
	pogGianne      = 2547
	pogLongramble  = 12466
	pogHazelmere   = 1422
	pogHazelmere2  = 4647
	pogBolrie      = 12471
	pogCute        = 12476
	pogEvil        = 12477
	pogBigMono     = 12486
	pogSmallMono   = 12487
	pogToadsLegs   = 2187
	pogMintCake    = 9475
	pogChestKey    = 28573
	pogStrongKey   = 28574
	pogChimeSeed   = 28575
	pogChime       = 28577
	pogNotes       = 28579
	pogFirstDisc   = 9597
	pogLastDisc    = 9624
	pogDyingTree   = 49592
	pogHealthyTree = 49595
	pogBowlParent  = 49910
	pogBowlInspect = 49610
	pogBowlSing    = 49611
	pogWoodChest   = 49612
	pogKeyChest    = 49615
	pogSearchChest = 49617
	pogTunnelIn    = 49619
	pogTunnelOut   = 49623
	pogGate        = 49657
	pogMachine     = 49662
	pogExchanger   = 49663
	pogLectern     = 49673
	pogHeavyDoor   = 49600
	pogSewerEntry  = 49868

	pogBitsAttr  = "quest.the_path_of_glouphrie.bits"
	pogLampsAttr = "quest.the_path_of_glouphrie.lamps"
	pogMonoAttr  = "quest.the_path_of_glouphrie.monolith-pushes"

	pogBitBowl     = 1 << 0
	pogBitChime    = 1 << 1
	pogBitGate     = 1 << 2
	pogBitTreeTalk = 1 << 3
	pogBitTreeHeal = 1 << 4
	pogBitLongMet  = 1 << 5
	pogBitTraded   = 1 << 6
	pogBitBolren   = 1 << 7
	pogBitMachine  = 1 << 22
	pogBitKilled   = 1 << 23
)

var (
	pogDiaryBits = []int{1 << 8, 1 << 9, 1 << 10}
	pogBirdBits  = []int{1 << 19, 1 << 20, 1 << 21}
	pogBirdIDs   = []int{12491, 12492, 12493}
	pogLampIDs   = []int{28587, 28588, 28589, 28590}
	pogLampVarb  = []int{15305, 15306, 15307, 15308}
	pogLampXP    = map[int]struct {
		skill  int
		amount int
		label  string
	}{
		28587: {game.SkillStrength, 30000, "Strength"},
		28588: {game.SkillSlayer, 20000, "Slayer"},
		28589: {game.SkillThieving, 5000, "Thieving"},
		28590: {game.SkillMagic, 5000, "Magic"},
	}
	pogChestBits = map[string]int{
		"2791,4249": 1 << 13, "2788,4262": 1 << 12,
		"2785,4261": 1 << 24, "2789,4258": 1 << 11,
		"2793,4253": 1 << 14,
	}
	pogChestLoot = map[string][]int{
		"2791,4249": {9597, 9598, 9599},
		"2788,4262": {9611, 9603, 9606},
		"2785,4261": {pogChestKey, pogNotes},
		"2789,4258": {pogStrongKey, pogChimeSeed},
		"2793,4253": {9613, 9614, 9615}, // blue circle/triangle/square
	}
	// progress = monolith pushes required; chest = prior chest tile.
	pogChestReq = map[string]struct {
		progress int
		chest    string
	}{
		"2791,4249": {1, ""}, "2788,4262": {3, ""},
		"2785,4261": {3, "2788,4262"}, "2789,4258": {5, "2785,4261"},
		"2793,4253": {0, "2789,4258"},
	}
	pogContinueSteps = map[string]bool{
		"5lkTkp": true, "0wqCOz": true, "UoUSjz": true,
		"GcmILY": true, "QyHx26": true, "AocdR6": true, "3ZrkVR": true,
	}
	pogHazelmereTile = game.Location{X: 2678, Y: 3086, Z: 1}
	pogStoreroomTile = game.Location{X: 2789, Y: 4243, Z: 0}
	pogTunnelBack    = game.Location{X: 2544, Y: 9570, Z: 0}
	pogSewerTile     = game.Location{X: 1472, Y: 4238, Z: 0}
	pogBossTile      = game.Location{X: 1507, Y: 4324, Z: 1}
	pogCuteTile      = game.Location{X: 2541, Y: 3169, Z: 0}
	pogBirdTiles     = []game.Location{
		{X: 1508, Y: 4322, Z: 1}, {X: 1512, Y: 4324, Z: 1}, {X: 1516, Y: 4326, Z: 1},
	}
)

type pathOfGlouphrie struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	machine map[*game.Player]*pogMachineState
	spawned map[*game.Player][]*game.NPC
}

type pogMachineState struct {
	target1 int
	target2 int
	slots   [3]int // item ids, 0 = empty
}

func (q *pathOfGlouphrie) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func pogSendVarbit(p *game.Player, id, value int) {
	if s := p81SenderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

func (q *pathOfGlouphrie) bits(p *game.Player) int { return p81Attr(p, pogBitsAttr) }
func (q *pathOfGlouphrie) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}
func (q *pathOfGlouphrie) setBit(p *game.Player, bit int) {
	p.SetAttribute(pogBitsAttr, q.bits(p)|bit)
}

func (q *pathOfGlouphrie) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "the_eyes_of_glouphrie") &&
		k132aQuestComplete(q.rt, p, "waterfall_quest") &&
		k132aQuestComplete(q.rt, p, "tree_gnome_village") &&
		p.Skills().MaxLevel(game.SkillStrength) >= 60 &&
		p.Skills().MaxLevel(game.SkillSlayer) >= 56 &&
		p.Skills().MaxLevel(game.SkillThieving) >= 56 &&
		p.Skills().MaxLevel(game.SkillRanged) >= 47 &&
		p.Skills().MaxLevel(game.SkillAgility) >= 45
}

func (q *pathOfGlouphrie) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, pogPage, variant, nil)
}

// ---- variant selection ----

func (q *pathOfGlouphrie) bolrenVariant(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= pogStageComplete:
		return "post-quest-talking-to-king-bolren-after-the-quest"
	case stage >= pogStageLongMet:
		return "arbor-incomitata-talking-to-king-bolren-after-talking-to-longramble"
	case stage >= pogStageFindLong:
		return "yewnock-s-legacy-talking-to-king-bolren-after-killing-the-evil-creature-talking-to-king-bolren-again"
	case stage == pogStageKilled:
		return "yewnock-s-legacy-talking-to-king-bolren-after-killing-the-evil-creature"
	case stage == pogStageMachine:
		return "yewnock-s-legacy-talking-to-king-bolren-after-activating-yewnock-s-machine"
	case stage >= pogStageGolrie:
		return "the-king-s-little-dumpling-talking-to-king-bolren-after-talking-to-golrie"
	case stage >= pogStageStarted:
		return "the-king-s-little-dumpling-talking-to-king-bolren-talking-to-bolren-again"
	case q.meetsRequirements(p):
		return "the-king-s-little-dumpling-talking-to-king-bolren"
	}
	return ""
}

func (q *pathOfGlouphrie) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, q.stageOf(ctx.Player)
	var variant string
	switch ctx.NpcID {
	case pogBolren:
		variant = q.bolrenVariant(p)
	case pogGolrie, pogGolrie2:
		switch {
		case stage >= pogStageComplete:
			return p81Variant(pogGolriePg, "standard-dialogue-after-the-path-of-glouphrie")
		case stage >= pogStageMachine:
			variant = "yewnock-s-legacy-talking-to-golrie-after-activating-yewnock-s-machine"
		case stage >= pogStageDiary:
			variant = "yewnock-s-legacy-talking-to-golrie-after-telling-him-you-found-the-device"
		case stage >= pogStageGolrie:
			variant = "the-king-s-little-dumpling-talking-to-golrie-talking-to-golrie-again"
		}
	case pogGianne:
		if stage >= pogStageCoords && stage < pogStageComplete {
			variant = "yewnock-s-legacy-talking-to-gianne-jnr-again"
		} else if stage == pogStageFindLong {
			variant = "yewnock-s-legacy-talking-to-gianne-jnr"
		}
	case pogLongramble:
		switch {
		case stage >= pogStageComplete:
			variant = "post-quest-talking-to-longramble-after-the-quest"
		case stage >= pogStageTreeChime:
			variant = "arbor-incomitata-talking-to-longramble-after-healing-the-spirit-tree"
		case stage >= pogStageCoords && q.hasBit(p, pogBitLongMet):
			variant = "arbor-incomitata-talking-to-longramble-talking-to-longramble-again"
		case stage >= pogStageCoords:
			variant = "arbor-incomitata-talking-to-longramble"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(pogPage, variant)
}

func (q *pathOfGlouphrie) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	hasChime := p81Has(p, pogChime, 1)
	switch event.StepID {
	case "f30JUB":
		return p81Answer(p81Has(p, pogToadsLegs, 1))
	case "0ge934", "SGuWuR":
		return p81Answer(hasChime)
	case "f37U6O":
		return p81Answer(!hasChime && q.hasBit(p, pogBitChime))
	case "tsyuaC":
		return p81Answer(!hasChime && !q.hasBit(p, pogBitChime))
	case "vbBzqR":
		return p81Answer(!hasChime)
	case "7wS26R":
		return p81Answer(q.lampsRemaining(p) > 1)
	case "801q-d":
		return p81Answer(q.lampsRemaining(p) == 1)
	}
	return nil
}

// ---- dialogue events ----

func (q *pathOfGlouphrie) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != pogBolren || event.Hook != pogStartHook {
		return
	}
	p := event.Player
	if q.stageOf(p) != 0 || !q.meetsRequirements(p) {
		return // fail closed: unmet requirements never start
	}
	q.quest.SetStage(p, pogStageStarted)
	q.spawnOwner(p, pogCute, pogCuteTile)
}

func (q *pathOfGlouphrie) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	choice := strings.ToLower(event.Option)
	if (event.NPCID == pogGolrie || event.NPCID == pogGolrie2) &&
		strings.Contains(choice, "i need your help with a device") {
		if q.stageOf(p) == pogStageGolrie {
			q.quest.SetStage(p, pogStageStoreroom)
		}
		return
	}
	if event.NPCID == pogGianne &&
		strings.Contains(choice, "i need your help finding a certain gnome") {
		if q.stageOf(p) == pogStageFindLong {
			q.quest.SetStage(p, pogStageCoords)
		}
	}
}

func (q *pathOfGlouphrie) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text := event.Player, event.Text
	if strings.Contains(text, "[player name]") {
		event.Text = strings.ReplaceAll(text, "[player name]", p.GetDisplayName())
	}
	switch {
	case event.NPCID == pogBolren && strings.Contains(text, "Did you have a look down in the caves?"):
		if q.stageOf(p) == pogStageStarted {
			q.quest.SetStage(p, pogStageGolrie)
		}
	case event.NPCID == pogLongramble && strings.HasPrefix(text, "Mr Longramble, I presume?"):
		if q.stageOf(p) == pogStageCoords {
			q.quest.SetStage(p, pogStageLongMet)
		}
		q.setBit(p, pogBitLongMet)
		pogSendVarbit(p, pogVarbitLong, 1)
	case event.NPCID == pogBolren && strings.HasPrefix(text, "Thank you for dealing with that"):
		if q.stageOf(p) == pogStageKilled {
			q.quest.SetStage(p, pogStageFindLong)
		}
		q.setBit(p, pogBitBolren)
		pogSendVarbit(p, pogVarbitBolren, 1)
	}
}

func (q *pathOfGlouphrie) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case pogContinueSteps[event.StepID]:
		event.Handled = true
	case event.StepID == "fVX5us": // give tangled toad's legs
		event.Handled = true
		if !p81Has(p, pogToadsLegs, 1) {
			return
		}
		p81Delete(p, pogToadsLegs, 1)
		q.setBit(p, pogBitTraded)
		if q.stageOf(p) < pogStageTraded {
			q.quest.SetStage(p, pogStageTraded)
		}
		pogSendVarbit(p, pogVarbitDeliver, 1)
	case event.StepID == "HDplvK": // receive mint cake
		event.Handled = true
		if !p81Has(p, pogMintCake, 1) && q.hasBit(p, pogBitTraded) {
			p81Give(p, pogMintCake, 1)
		}
	case event.StepID == "QJ5K9p": // chime on the spirit tree (transcript)
		event.Handled = true
		q.healTree(p)
	case event.StepID == "HCknfU" || event.StepID == "dydZII": // lamp hand-out lines
		q.grantLamps(p)
	case event.StepID == "05g2kM" || event.StepID == "5N6PuB": // final cutscene ready
		event.Handled = true
		p81Move(p, pogHazelmereTile)
		if q.stageOf(p) < pogStageFinal {
			q.quest.SetStage(p, pogStageFinal)
		}
	case event.StepID == "Lv5xyo": // completion line
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) && q.stageOf(p) >= pogStageFinal {
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- Hazelmere / tree / bowl ----

func (q *pathOfGlouphrie) talkHazelmere(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != pogHazelmere && event.NpcID != pogHazelmere2) {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < pogStageLongMet {
		return false // Eyes of Glouphrie answers for him first
	}
	if stage >= pogStageComplete {
		if q.lampsRemaining(p) > 0 && p81FreeSlots(p) < 1 {
			p.SendMessage("You need more inventory space for Hazelmere's lamps.")
			return q.play(p, event.NpcID, "post-quest-talking-to-hazelmere-after-the-quest")
		}
		if q.lampsRemaining(p) > 0 {
			return q.play(p, event.NpcID,
				"post-quest-talking-to-hazelmere-to-receive-unused-lamps-if-the-player-has-sufficient-inventory-space")
		}
		return q.play(p, event.NpcID, "post-quest-talking-to-hazelmere-after-the-quest")
	}
	return q.play(p, event.NpcID,
		"arbor-incomitata-talking-to-hazelmere-at-his-house-after-talking-to-the-spirit-tree")
}

func (q *pathOfGlouphrie) healTree(p *game.Player) {
	if q.stageOf(p) < pogStageTreeChime {
		q.quest.SetStage(p, pogStageTreeChime)
	}
	q.setBit(p, pogBitTreeHeal)
}

func (q *pathOfGlouphrie) handleTreeTalk(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != pogDyingTree && event.ObjectID != pogHealthyTree {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	switch {
	case stage == pogStageTreeChime:
		q.quest.SetStage(p, pogStageTreeThank)
		return q.play(p, pogLongramble,
			"arbor-incomitata-talking-to-the-spirit-tree-after-talking-to-longramble-talking-to-the-spirit-tree-again")
	case stage < pogStageTraded:
		p.SendMessage("The tree doesn't look very well, or talkative.")
		return true
	case !q.hasBit(p, pogBitTreeTalk):
		q.setBit(p, pogBitTreeTalk)
		if stage < pogStageTree1 {
			q.quest.SetStage(p, pogStageTree1)
		}
		return q.play(p, pogLongramble,
			"arbor-incomitata-talking-to-the-spirit-tree-after-talking-to-longramble")
	case stage < pogStageTree2:
		q.quest.SetStage(p, pogStageTree2)
		return q.play(p, pogLongramble,
			"arbor-incomitata-talking-to-the-spirit-tree-after-talking-to-longramble-talking-to-the-spirit-tree-again")
	case stage < pogStageTreeReady:
		q.quest.SetStage(p, pogStageTreeReady)
		return q.play(p, pogLongramble,
			"arbor-incomitata-talking-to-the-spirit-tree-after-talking-to-longramble-talking-to-the-spirit-tree-again")
	default:
		return q.play(p, pogLongramble,
			"arbor-incomitata-talking-to-the-spirit-tree-after-talking-to-longramble-talking-to-the-spirit-tree-again")
	}
}

func (q *pathOfGlouphrie) makeChime(p *game.Player) {
	if !p81Has(p, pogChimeSeed, 1) {
		p.SendMessage("You have nothing to sing into the bowl.")
		return
	}
	p81Delete(p, pogChimeSeed, 1)
	p81Give(p, pogChime, 1)
	q.setBit(p, pogBitChime)
	pogSendVarbit(p, pogVarbitChime, 1)
	p.SendMessage("You sing to the crystal seed and it forms into a crystal chime.")
	q.advanceMachineReady(p)
}

func (q *pathOfGlouphrie) advanceMachineReady(p *game.Player) {
	if q.stageOf(p) >= pogStageChime || !q.hasBit(p, pogBitChime) {
		return
	}
	for _, bit := range pogDiaryBits {
		if !q.hasBit(p, bit) {
			return
		}
	}
	q.quest.SetStage(p, pogStageChime)
}

// ---- storeroom: monoliths, chests, gate, lectern ----

func (q *pathOfGlouphrie) monolithPushes(p *game.Player) int {
	return p81Attr(p, pogMonoAttr)
}

func (q *pathOfGlouphrie) handleMonolith(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != pogBigMono && event.NpcID != pogSmallMono) {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < pogStageStoreroom || stage >= pogStageMonoDone {
		return true
	}
	pushes := q.monolithPushes(p) + 1
	if pushes > 6 {
		pushes = 6
	}
	p.SetAttribute(pogMonoAttr, pushes)
	switch {
	case pushes >= 6:
		q.quest.SetStage(p, pogStageMonoDone)
	case pushes >= 3 && stage < pogStageMonoMid:
		q.quest.SetStage(p, pogStageMonoMid)
	case stage < pogStageMonoStart:
		q.quest.SetStage(p, pogStageMonoStart)
	}
	p.SendMessage("You push the monolith; it grinds across the floor.")
	return true
}

func (q *pathOfGlouphrie) handleChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != pogWoodChest && event.ObjectID != pogKeyChest &&
		event.ObjectID != pogSearchChest {
		return false
	}
	p := event.Player
	key := itoa(event.Location.X) + "," + itoa(event.Location.Y)
	bit, ok := pogChestBits[key]
	if !ok {
		return false
	}
	if q.stageOf(p) == 0 {
		p.SendMessage("The chest is empty.")
		return true
	}
	if q.hasBit(p, bit) {
		if key == "2789,4258" && !p81Has(p, pogChimeSeed, 1) && !p81Has(p, pogChime, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need more inventory space.")
				return true
			}
			p81Give(p, pogChimeSeed, 1)
			p.SendMessage("You search the chest and find some old elven artefacts.")
			return true
		}
		p.SendMessage("The chest is empty.")
		return true
	}
	req := pogChestReq[key]
	if q.monolithPushes(p) < req.progress ||
		(req.chest != "" && !q.hasBit(p, pogChestBits[req.chest])) {
		p.SendMessage("The monoliths block the way to the chest.")
		return true
	}
	loot := pogChestLoot[key]
	if p81FreeSlots(p) < len(loot) {
		p.SendMessage("You need more inventory space.")
		return true
	}
	for _, id := range loot {
		p81Give(p, id, 1)
	}
	q.setBit(p, bit)
	p.SendMessage("You search the chest and find some old elven artefacts.")
	return true
}

func (q *pathOfGlouphrie) unlockGate(p *game.Player) {
	if q.hasBit(p, pogBitGate) {
		p.SendMessage("The strongroom gate is already open.")
		return
	}
	if !p81Has(p, pogStrongKey, 1) {
		p.SendMessage("The gate is locked; you need a key.")
		return
	}
	q.setBit(p, pogBitGate)
	if q.stageOf(p) < pogStageDiary {
		q.quest.SetStage(p, pogStageDiary)
	}
	p.SendMessage("You unlock the strongroom gate.")
}

func (q *pathOfGlouphrie) handleLectern(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != pogLectern {
		return false
	}
	p := event.Player
	if q.stageOf(p) < pogStageMonoDone {
		p.SendMessage("The lectern is blocked by the monoliths for now.")
		return true
	}
	// Read the next unread chapter in order (854 widgets
	// 5/9/13 upstream; the button seam is also wired).
	for chapter, bit := range pogDiaryBits {
		if !q.hasBit(p, bit) {
			q.readDiaryChapter(p, chapter)
			return true
		}
	}
	p.SendMessage("You have already read Bolrie's diary.")
	return true
}

func (q *pathOfGlouphrie) readDiaryChapter(p *game.Player, chapter int) {
	if chapter < 0 || chapter >= len(pogDiaryBits) {
		return
	}
	if chapter > 0 && !q.hasBit(p, pogDiaryBits[chapter-1]) {
		p.SendMessage("Read the earlier chapters first.")
		return
	}
	if q.hasBit(p, pogDiaryBits[chapter]) {
		p.SendMessage("You have already read that chapter.")
		return
	}
	q.setBit(p, pogDiaryBits[chapter])
	pogSendVarbit(p, pogVarbitDiary1+chapter, 1)
	if q.stageOf(p) < pogStageDiary {
		q.quest.SetStage(p, pogStageDiary)
	}
	variants := []string{
		"yewnock-s-legacy-bolrie-s-diary-chapter-1-bad-advice",
		"yewnock-s-legacy-bolrie-s-diary-chapter-2-the-king-is-dead",
		"yewnock-s-legacy-bolrie-s-diary-chapter-3-eyes-opened",
	}
	q.play(p, pogBolrie, variants[chapter])
	q.advanceMachineReady(p)
}

// ---- machine / exchanger / discs ----

func pogDiscValue(itemID int) int {
	if itemID < pogFirstDisc || itemID > pogLastDisc {
		return 0
	}
	shapes := []int{1, 3, 4, 5}
	offset := itemID - pogFirstDisc
	return ((offset >> 2) + 1) * shapes[offset&3]
}

func pogDiscByValue(value int) int {
	for id := pogFirstDisc; id <= pogLastDisc; id++ {
		if pogDiscValue(id) == value {
			return id
		}
	}
	return 0
}

func (q *pathOfGlouphrie) machineState(p *game.Player) *pogMachineState {
	if st, ok := q.machine[p]; ok {
		return st
	}
	values := []int{1, 3, 4, 8, 9, 16}
	pick := func() int {
		i := p81RandInt(len(values))
		v := values[i]
		values = append(values[:i], values[i+1:]...)
		return v
	}
	st := &pogMachineState{target1: pick()}
	st.target2 = pick() + pick()
	q.machine[p] = st
	return st
}

func (q *pathOfGlouphrie) handleMachine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != pogMachine {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < pogStageChime {
		p.SendMessage("The machine sits dormant.")
		return true
	}
	if stage >= pogStageMachine {
		p.SendMessage("The machine is already working.")
		return true
	}
	st := q.machineState(p)
	if s := p81SenderOf(p); s != nil {
		s.SendInterface(848)
	}
	p.SendMessage("The machine shows " + itoa(st.target1) +
		" for the first slot and " + itoa(st.target2) + " for the other two.")
	return true
}

func (q *pathOfGlouphrie) insertDisc(p *game.Player, itemID int) {
	stage := q.stageOf(p)
	if stage < pogStageChime {
		p.SendMessage("The machine doesn't seem to be ready yet.")
		return
	}
	if stage >= pogStageMachine {
		p.SendMessage("The machine is already working.")
		return
	}
	if pogDiscValue(itemID) == 0 || !p81Has(p, itemID, 1) {
		return
	}
	st := q.machineState(p)
	slot := -1
	for i, held := range st.slots {
		if held == 0 {
			slot = i
			break
		}
	}
	if slot < 0 {
		p.SendMessage("All three slots are full. Reset the machine or submit it.")
		return
	}
	p81Delete(p, itemID, 1)
	st.slots[slot] = itemID
	p.SendMessage("You slot the disc into the machine.")
}

func (q *pathOfGlouphrie) submitMachine(p *game.Player) {
	st, ok := q.machine[p]
	if !ok {
		return
	}
	for _, held := range st.slots {
		if held == 0 {
			p.SendMessage("The machine still has empty slots.")
			return
		}
	}
	if pogDiscValue(st.slots[0]) == st.target1 &&
		pogDiscValue(st.slots[1])+pogDiscValue(st.slots[2]) == st.target2 {
		delete(q.machine, p)
		q.setBit(p, pogBitMachine)
		pogSendVarbit(p, pogVarbitWatcher, 1)
		q.quest.SetStage(p, pogStageMachine)
		p.SendMessage("The machine shudders into life and Dumpling is revealed for what it is!")
		q.spawnOwner(p, pogEvil, pogCuteTile)
		return
	}
	for i, held := range st.slots {
		p81Give(p, held, 1)
		st.slots[i] = 0
	}
	p.SendMessage("The discs clunk back out of the machine.")
}

func (q *pathOfGlouphrie) exchangeDisc(p *game.Player, itemID int) {
	value := pogDiscValue(itemID)
	if value == 0 || !p81Has(p, itemID, 1) {
		return
	}
	for high := value - 1; high > 0; high-- {
		low := value - high
		hiID, loID := pogDiscByValue(high), pogDiscByValue(low)
		if hiID != 0 && loID != 0 {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory slot for the exchange.")
				return
			}
			p81Delete(p, itemID, 1)
			p81Give(p, hiID, 1)
			p81Give(p, loID, 1)
			p.SendMessage("The exchanger hums and returns two smaller discs.")
			return
		}
	}
	p.SendMessage("The exchanger can't break that disc down any further.")
}

func (q *pathOfGlouphrie) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case pogBowlParent, pogBowlSing, pogBowlInspect:
		if event.ItemID == pogChimeSeed {
			event.Handled = true
			q.makeChime(p)
		}
	case pogDyingTree, pogHealthyTree:
		if event.ItemID != pogChime {
			return
		}
		event.Handled = true
		if q.stageOf(p) < pogStageTreeReady {
			p.SendMessage("The spirit tree hasn't finished speaking to you yet.")
			return
		}
		q.healTree(p)
		q.play(p, pogLongramble, "arbor-incomitata-using-the-crystal-chime-on-the-spirit-tree")
	case pogGate:
		if event.ItemID == pogStrongKey {
			event.Handled = true
			q.unlockGate(p)
		}
	case pogMachine:
		if pogDiscValue(event.ItemID) > 0 {
			event.Handled = true
			q.insertDisc(p, event.ItemID)
		}
	case pogExchanger:
		if pogDiscValue(event.ItemID) > 0 {
			event.Handled = true
			q.exchangeDisc(p, event.ItemID)
		}
	}
}

// ---- tunnels, sewer, heavy door, deaths ----

func (q *pathOfGlouphrie) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case pogTunnelIn:
		event.Handled = true
		if stage := q.stageOf(p); stage >= pogStageStoreroom && stage < pogStageMonoStart {
			q.quest.SetStage(p, pogStageMonoStart)
		}
		p81Move(p, pogStoreroomTile)
	case pogTunnelOut:
		event.Handled = true
		p81Move(p, pogTunnelBack)
	case pogSewerEntry:
		event.Handled = true
		if q.stageOf(p) < pogStageTreeThank {
			p.SendMessage("It wouldn't be wise to go wandering into strange tunnels without some idea of what's inside.")
			return
		}
		if q.stageOf(p) < pogStageSewer {
			q.quest.SetStage(p, pogStageSewer)
		}
		p81Move(p, pogSewerTile)
	case pogHeavyDoor:
		event.Handled = true
		if q.stageOf(p) < pogStageBirds {
			p.SendMessage("You can hear muffled squawking beyond the heavy door.")
			return
		}
		if !q.quest.IsComplete(p) {
			q.play(p, pogHazelmere, "the-warped-depths")
		}
	case pogBowlInspect, pogBowlParent:
		event.Handled = true
		q.setBit(p, pogBitBowl)
		pogSendVarbit(p, pogVarbitBowl, 1)
		p.SendMessage("The singing bowl hums faintly. Perhaps a crystal seed could be sung into it.")
	case pogBowlSing:
		event.Handled = true
		q.makeChime(p)
	case pogGate:
		event.Handled = true
		q.unlockGate(p)
	}
}

func (q *pathOfGlouphrie) spawnOwner(p *game.Player, id int, loc game.Location) {
	if npc := p81SpawnOwner(q.api, id, loc, p); npc != nil {
		q.spawned[p] = append(q.spawned[p], npc)
	}
}

func (q *pathOfGlouphrie) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if event.NpcID == pogEvil && q.stageOf(p) == pogStageMachine {
		q.setBit(p, pogBitKilled)
		q.quest.SetStage(p, pogStageKilled)
		return
	}
	for i, id := range pogBirdIDs {
		if event.NpcID != id {
			continue
		}
		if !p81Has(p, pogChime, 1) {
			return // chime required to harm them (upstream gate)
		}
		q.setBit(p, pogBirdBits[i])
		all := true
		for _, bit := range pogBirdBits {
			if !q.hasBit(p, bit) {
				all = false
			}
		}
		if all && q.stageOf(p) >= pogStageTreeChime && q.stageOf(p) < pogStageComplete {
			q.quest.SetStage(p, pogStageBirds)
			p.SendMessage("The last terrorbird falls. The heavy door to the east is unguarded.")
		}
	}
}

// enterWarpedDepths is the boss-door zone transition.
func (q *pathOfGlouphrie) enterWarpedDepths(p *game.Player) {
	if q.stageOf(p) == pogStageSewer {
		q.quest.SetStage(p, pogStageWarped)
	}
	if q.stageOf(p) >= pogStageWarped && q.stageOf(p) < pogStageBirds {
		for i, id := range pogBirdIDs {
			if !q.hasBit(p, pogBirdBits[i]) {
				q.spawnOwner(p, id, pogBirdTiles[i])
			}
		}
	}
	p81Move(p, pogBossTile)
}

// ---- lamps / rewards / journal / login ----

func (q *pathOfGlouphrie) lampsRemaining(p *game.Player) int {
	left := len(pogLampIDs) - p81Attr(p, pogLampsAttr)
	if left < 0 {
		return 0
	}
	return left
}

func (q *pathOfGlouphrie) grantLamps(p *game.Player) {
	granted := p81Attr(p, pogLampsAttr)
	for granted < len(pogLampIDs) {
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You have no room for all the magic lamps; speak to Hazelmere to claim the rest.")
			break
		}
		p81Give(p, pogLampIDs[granted], 1)
		pogSendVarbit(p, pogLampVarb[granted], 1)
		granted++
		p.SetAttribute(pogLampsAttr, granted)
	}
}

func (q *pathOfGlouphrie) handleLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	reward, ok := pogLampXP[event.ItemID]
	if !ok {
		return false
	}
	event.Handled = true
	p := event.Player
	before := p.Skills().Experience(reward.skill)
	p.Skills().AddExperiences(reward.skill, reward.amount)
	if p.Skills().Experience(reward.skill) == before {
		p.SendMessage("Your experience cannot be increased right now.")
		return true
	}
	p81Delete(p, event.ItemID, 1)
	p.SendMessage("You rub the lamp and gain " + itoa(reward.amount) + " " + reward.label + " experience.")
	return true
}

func (q *pathOfGlouphrie) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= pogStageComplete:
		return []string{
			"<str>King Bolren's new pet was another of Glouphrie's spies.</str>",
			"<str>I unmasked it with Yewnock's machine, healed the spirit</str>",
			"<str>tree Incomitatus, and was rescued from the sewers beneath</str>",
			"<str>Arposandra by Hazelmere.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= pogStageBirds:
		return []string{"The terrorbirds are dead. I should look beyond the heavy door to the east."}
	case stage >= pogStageTreeChime:
		return []string{"Incomitatus is healed. I should find the source of the",
			"poison in the <col=800000>Poison Waste Dungeon</col>."}
	case stage >= pogStageLongMet:
		return []string{"I found <col=800000>Longramble</col> by the Poison Waste. He told me of",
			"a waste outlet patrolled by a warped creature, and a sick",
			"spirit tree, <col=800000>Incomitatus</col>, needs my crystal chime."}
	case stage >= pogStageCoords:
		return []string{"<col=800000>Gianne jnr.</col> gave me Longramble's coordinates; I should find him."}
	case stage >= pogStageFindLong:
		return []string{"King Bolren asked me to find the explorer <col=800000>Longramble</col>.",
			"Aluft <col=800000>Gianne jnr.</col> at the Grand Tree knows where he is."}
	case stage >= pogStageKilled:
		return []string{"I killed the evil creature. I should speak to <col=800000>King Bolren</col>."}
	case stage >= pogStageMachine:
		return []string{"<col=800000>Dumpling</col> was revealed as an evil creature. I must kill it."}
	case stage >= pogStageDiary:
		return []string{"I read Bolrie's diary. I should operate <col=800000>Yewnock's machine</col>."}
	case stage >= pogStageChime:
		return []string{"I made the <col=800000>crystal chime</col>. I should read Bolrie's diary on the lectern."}
	case stage >= pogStageGolrie:
		return []string{"Golrie told me to search the storeroom past the small tunnel",
			"in the eastern chamber of the village dungeon."}
	case stage >= pogStageStarted:
		return []string{"King Bolren has another of Glouphrie's spies for a pet.",
			"I need an anti-illusion device; Golrie may know of one."}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>King Bolren</col>",
		"in the <col=800000>Tree Gnome Village</col>.", "",
		"Requirements: The Eyes of Glouphrie, Waterfall Quest, Tree",
		"Gnome Village, 60 Strength, 56 Slayer, 56 Thieving, 47",
		"Ranged, 45 Agility.",
	}
}

func (q *pathOfGlouphrie) syncVarbits(p *game.Player) {
	pogSendVarbit(p, pogVarbitBowl, boolInt(q.hasBit(p, pogBitBowl)))
	pogSendVarbit(p, pogVarbitChime, boolInt(q.hasBit(p, pogBitChime)))
	for i, bit := range pogDiaryBits {
		pogSendVarbit(p, pogVarbitDiary1+i, boolInt(q.hasBit(p, bit)))
	}
	pogSendVarbit(p, pogVarbitWatcher, boolInt(q.hasBit(p, pogBitMachine)))
	pogSendVarbit(p, pogVarbitLong, boolInt(q.hasBit(p, pogBitLongMet)))
	pogSendVarbit(p, pogVarbitDeliver, boolInt(q.hasBit(p, pogBitTraded)))
	pogSendVarbit(p, pogVarbitBolren, boolInt(q.hasBit(p, pogBitBolren)))
	granted := p81Attr(p, pogLampsAttr)
	for i, id := range pogLampVarb {
		pogSendVarbit(p, id, boolInt(granted > i))
	}
}

func registerPathOfGlouphrie(rt *runtime, api *plugins.Api) *pathOfGlouphrie {
	q := &pathOfGlouphrie{
		rt: rt, api: api,
		machine: map[*game.Player]*pogMachineState{},
		spawned: map[*game.Player][]*game.NPC{},
	}
	for _, attr := range []string{pogBitsAttr, pogLampsAttr, pogMonoAttr} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "the_path_of_glouphrie", Name: pogPage,
		VarpID: pogVarp, HasVarp: true,
		VarbitID: pogVarbitStage, HasVarbit: true,
		StartedValue: intPtr(pogStageStarted), CompletionValue: intPtr(pogStageComplete),
		QuestPoints:  2,
		ScrollItemID: intPtr(pogChime),
		OtherRewards: []string{
			"Poison Waste Dungeon", "Access",
			"30,000 Strength XP Lamp", "20,000 Slayer XP Lamp",
			"5,000 Thieving XP Lamp", "5,000 Magic XP Lamp",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, _ CompleteOptions) {
			q.grantLamps(p)
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Hazelmere", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkHazelmere,
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleMonolith,
	})
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnObjectInteractionNamed("Spirit Tree", map[string]plugins.ObjectInteractionHandler{
		"Talk-to": q.handleTreeTalk,
	})
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": q.handleChest, "Search": q.handleChest,
	})
	api.OnObjectInteractionNamed("Lectern", map[string]plugins.ObjectInteractionHandler{
		"Read": q.handleLectern,
	})
	api.OnObjectInteractionNamed("Yewnock's machine", map[string]plugins.ObjectInteractionHandler{
		"Operate": q.handleMachine,
	})
	api.OnObjectInteractionNamed("Yewnock's exchanger", map[string]plugins.ObjectInteractionHandler{
		"Use": func(event *plugins.ObjectInteractionEvent) bool {
			if event != nil && event.Player != nil && event.ObjectID == pogExchanger {
				event.Player.SendMessage("Use a crystal disc on the exchanger.")
				return true
			}
			return false
		},
	})
	api.OnObjectInteraction(q.handleObject)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemFirstAction(q.handleLamp)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.syncVarbits(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(q.machine, event.Player)
			delete(q.spawned, event.Player)
		}
	})
	return q
}
