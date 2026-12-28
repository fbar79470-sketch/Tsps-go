package quests

import (
	"math/rand/v2"
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Tower of Life (members), ported from
// TowerOfLife.Quest.js (1,215 lines) with its companions
// toweroflife/Puzzles.TowerOfLife.js (462) and
// toweroflife/Scenes.TowerOfLife.js (315), folded into
// this one file.
//
// The words come from the "Tower of Life" transcript page
// and the builders' own pages; this supplies the variant
// selector (Effigy, Bonafido, the alchemists, the
// Homunculus and the four builders), the prose-condition
// answers, the outfit gathering, the three machine builds
// and their repair puzzles (pressure 510, pipes 511, cage
// 509), the Homunculus mind overlay (508), and the three
// scenes (the alchemists heading up, the creation, the
// scare) through the shared QuestScenes factory.
//
// Stages are tol_prog's own values (varbit 3337, varp 977
// bits 0-4): 2 started, 4 outfit task, 6 builder (quiz
// passed), 8 entered the tower, 10 alchemists up top,
// 11 creation seen, 12 helping, 14 mind puzzle, 16 mind
// fixed, 17 scared (complete pending), 18 complete.
// Saves from before the tol_prog scale are moved onto it
// once, at login (migrate).
//
// Rewards: 2 Quest Points, 1,000 Construction, 500
// Crafting and 500 Thieving XP, and Creature Creation
// access (the dungeon below the tower).
//
// Go seams / approximations named:
//   - The machine build's transcript wait (upstream
//     event.wait) has no Go form: the build action ends
//     the conversation, and four ticks later the
//     materials go, the machine is built and the puzzle
//     opens directly (upstream resumes the transcript,
//     whose next step opens the puzzle).
//   - The mind overlay's camera and the creation/scare
//     scenes run through QuestScenes; a line's
//     pauseTicks is the line event's HoldTicks.
//   - Puzzle state is saved as a flat []any of ints (the
//     upstream object form does not survive the Go save
//     round-trip); the values are upstream's.
//   - The whistle's area sound goes through the sender's
//     SendAreaSound; the mind watch reads the dialogue
//     manager only (no MultiChatboxPrompt pending read),
//     so a question menu alone does not hold the overlay.

const (
	tolPage      = "Tower of Life"
	tolStartHook = "quest:tower-of-life:start"

	tolConstructionRequirement = 10

	tolVarp           = 977
	tolVarbitStage    = 3337
	tolVarbitCage     = 3354
	tolVarbitMind     = 3358
	tolVarbitHomon    = 3359
	tolVarbitTrapdoor = 3372
	tolVarbitNoFing   = 3376

	tolStageStarted   = 2
	tolStageOutfit    = 4
	tolStageBuilder   = 6
	tolStageEntered   = 8
	tolStageUpTop     = 10
	tolStageCreated   = 11
	tolStageHelping   = 12
	tolStageMind      = 14
	tolStageMindFixed = 16
	tolStageScared    = 17
	tolStageComplete  = 18

	// NPCs (the tower spawns multi ids 6154-6158 whose
	// tol_prog transform resolves to these).
	tolEffigyNPC     = 3585
	tolEffigy2NPC    = 3586
	tolBonafidoNPC   = 3587
	tolHomunculusNPC = 3588
	tolTransmuteNPC  = 3592
	tolCurrencyNPC   = 3594
	tolBlackEyeNPC   = 3596
	tolNoFingersNPC  = 3597
	tolGummyNPC      = 3598
	tolGunsNPC       = 3599

	// Objects.
	tolPressureMachineObj = 21873
	tolTowerDoorObj       = 21814
	tolStairsUpObj        = 21871
	tolStairsDownObj      = 21872
	tolLadderObj          = 17974
	tolPlantObj           = 21924

	// Items.
	tolHardHatItem    = 10862
	tolShirtItem      = 10863
	tolTrousersItem   = 10864
	tolBootsItem      = 10865
	tolMetalBarItem   = 10876
	tolPipeItem       = 10871
	tolPipeRingItem   = 10872
	tolRivetsItem     = 10866
	tolValveWheelItem = 10875
	tolMetalSheetItem = 10873
	tolBallItem       = 10874
	tolBindingItem    = 10870
	tolSandwichItem   = 6962

	tolAnimRummage     = 5819
	tolAnimYes         = 855
	tolAnimSearchPlant = 5216
	tolAnimShrug       = 2113
	tolAnimPickpocket  = 881
	tolAnimFixMachine  = 5846
	tolAnimPickUp      = 827
	tolAnimClimb       = 828
	tolRummageGFX      = 1025
	tolSoundPick       = 2581
	tolSoundFixMachine = 3421
	tolSoundTrapdoor   = 91

	tolCrateTicks    = 8
	tolPlantTicks    = 5
	tolBuildTicks    = 4
	tolPickpocketXP  = 8
	tolTrousersOdds  = 4 // upstream's rate: the capture found them on the seventh plant
	tolBeckonMessage = "Try the beckon emote while wearing an item of builders' clothing!"

	// Persisted state (the stage itself is the runtime's
	// stage attribute/varbit).
	tolFlagsAttr      = "quest.tower_of_life.flags"
	tolPressureAttr   = "quest.tower_of_life.pressure"
	tolPipeAttr       = "quest.tower_of_life.pipe"
	tolCageAttr       = "quest.tower_of_life.cage"
	tolMindAlignAttr  = "quest.tower_of_life.mind-align"
	tolStageScaleAttr = "quest.tower_of_life.stage-scale"
	tolPressurePuzzle = "tower-of-life:pressure-puzzle"
	tolPipePuzzle     = "tower-of-life:pipe-puzzle"
	tolCagePuzzle     = "tower-of-life:cage-puzzle"
	tolSceneExitAttr  = "tower-of-life:scene-exit"

	tolFlagHat        = 1 << 0
	tolFlagShirt      = 1 << 1
	tolFlagTrousers   = 1 << 2
	tolFlagBoots      = 1 << 3
	tolFlagOldEntered = 1 << 4 // pre-tol_prog saves only
	tolFlagOldScared  = 1 << 6 // pre-tol_prog saves only
	tolFlagTrapdoor   = 1 << 7
	tolFlagNoFingers  = 1 << 9

	tolMachineUnfinished = 0
	tolMachineBuilt      = 1
	tolMachineWorking    = 2

	// The Homunculus mind overlay.
	tolMindStart       = 7
	tolMindMagic       = 0
	tolMindLogic       = 14
	tolMindOverlay     = 508
	tolOverlayHUDUID   = (161 << 16) | 8
	tolMindVariant     = "finished-work-freeing-the-homunculus-returning-to-it"
	tolMindStartStepID = "CrIrBk"

	// Scenes.
	tolCreationVariant = "finished-work-going-to-the-top-of-the-tower"
	tolEffigyStillNPC  = 3586
	tolTransStillNPC   = 3593
	tolCurrStillNPC    = 3595
	tolHomunculusStill = 3589
	tolVarbitCageState = 3354
	tolVarbitHomonPres = 3359
)

var (
	tolEffigyNPCs     = map[int]bool{3585: true, 3586: true}
	tolHomunculusNPCs = map[int]bool{3588: true, 3589: true, 3590: true, 6155: true, 6156: true}
	tolTransmuteNPCs  = map[int]bool{3592: true, 3593: true}
	tolCurrencyNPCs   = map[int]bool{3594: true, 3595: true}
	tolPipeMachineObj = map[int]bool{21943: true, 21880: true, 21881: true}
	tolCageObj        = map[int]bool{21941: true, 21870: true, 21869: true}
	tolTrapdoorObj    = map[int]bool{21944: true, 21921: true, 21922: true}
	tolBeerItems      = []int{1917, 1918}
	tolTankardItems   = map[int]bool{3803: true, 3804: true, 3711: true, 3801: true, 3802: true}
	tolHammerItems    = []int{2347, 25644}
	tolSawItems       = []int{8794, 9625, 24880, 29774}

	tolTowerDoorTile     = game.Location{X: 2649, Y: 3225, Z: 0}
	tolTrapdoorTile      = game.Location{X: 2648, Y: 3212, Z: 0}
	tolTopLadderTile     = game.Location{X: 2647, Y: 3221, Z: 2}
	tolDungeonLadderTile = game.Location{X: 3038, Y: 4375, Z: 0}
	tolDungeonLanding    = game.Location{X: 3038, Y: 4376, Z: 0}
	tolDungeonExit       = game.Location{X: 2649, Y: 3212, Z: 0}

	// Crate object -> the material a search finds.
	tolCrateItems = map[int]int{
		21908: tolMetalBarItem, 21909: tolPipeItem, 21910: tolPipeRingItem,
		21911: tolRivetsItem, 21912: tolValveWheelItem, 21913: tolMetalSheetItem,
		21914: tolBallItem, 21915: tolBindingItem, 21916: tolSandwichItem,
		21917: tolMetalBarItem,
	}

	tolOutfitSlots = []struct{ slot, item int }{
		{game.HeadSlot, tolHardHatItem},
		{game.BodySlot, tolShirtItem},
		{game.LegSlot, tolTrousersItem},
		{game.FeetSlot, tolBootsItem},
	}

	// Condition step ids on the page.
	tolMissingConditions = map[string]bool{"KdbhRY": true, "se_YYh": true, "xyWpju": true}
	tolFalseConditions   = map[string]bool{
		"cyNoPv": true, "uQEvOW": true, "of5CSL": true,
		"Pnl7gq": true, "MEOTsm": true, "f0n0HT": true,
	}
	tolBuildActions = map[string]string{"GYrrRh": "pressure", "7-wU8Y": "pipe", "Dl3PuF": "cage"}
	tolOpenActions  = map[string]string{"VtcfG5": "pressure", "ZkpaiW": "pipe", "p7AQxw": "cage"}
	tolSkippedSteps = map[string]bool{"iKytxw": true, "9fATGa": true, "cL-nGr": true}
	tolBoxSteps     = map[string]bool{"mhG9nL": true, "HTQadB": true, "ofxoYE": true, "QPV2Jf": true}
	tolWhistleEmote = map[string]bool{"aOahpE": true, "RCkXwU": true, "13wIR1": true}
	tolWhistles     = map[string]struct{ animation, sound, hold int }{
		"TQBFKO": {866, 3437, 5},
		"e5x7Je": {862, 3438, 5},
		"Wyx8j-": {5845, 3426, 3},
	}

	tolMachines       = []string{"pressure", "pipe", "cage"}
	tolMachineVariant = map[string]string{
		"pressure": "unfinished-work-fixing-the-pressure-machine",
		"pipe":     "unfinished-work-fixing-the-pipe-system",
		"cage":     "unfinished-work-fixing-the-strange-cage",
	}
	tolMachineAttr = map[string]string{
		"pressure": tolPressureAttr, "pipe": tolPipeAttr, "cage": tolCageAttr,
	}
	tolMachineProgressVarbit = map[string]int{"pressure": 3338, "pipe": 3339, "cage": 3340}
	tolMachineExaminedVarbit = map[string]int{"pressure": 3374, "pipe": 3373, "cage": 3375}
	tolMachineExaminedFlag   = map[string]int{"pressure": 1 << 10, "pipe": 1 << 11, "cage": 1 << 12}

	// [item, count, the words "You need ..." uses].
	tolMachineMaterials = map[string][]struct {
		item, count int
		words       string
	}{
		"pressure": {
			{tolBallItem, 4, "4 coloured balls"},
			{tolMetalSheetItem, 3, "3 pieces of metal sheeting"},
			{tolValveWheelItem, 4, "4 valve wheels"},
		},
		"pipe": {
			{tolRivetsItem, 6, "6 rivets"},
			{tolPipeItem, 4, "4 metal pipes"},
			{tolPipeRingItem, 5, "5 metal rings"},
		},
		"cage": {
			{tolMetalBarItem, 5, "5 metal bars"},
			{tolBindingItem, 4, "4 bottles of binding fluid"},
		},
	}

	// neutral_arrow_0..14's components.
	tolMindArrows = []int{13, 15, 17, 19, 21, 23, 25, 11, 27, 29, 31, 33, 35, 37, 39}

	tolMachineMessage = regexp.MustCompile(
		`^(The (machine|cage) appears unfinished|You built the|\d+ (coloured balls|rivets|metal bars)|Looks like the pipes|Some of the bars|The pressure seems)`)
)

// tolMindQuestion is one Homunculus mind question: an
// answer moves the bar +1 (logic), -1 (magic) or not at
// all. In transcript order.
type tolMindQuestion struct {
	id      string
	answers map[string]int
}

var tolMindQuestions = []tolMindQuestion{
	{"97eltZ", map[string]int{"Get some logs and a tinderbox.": 1, "With the aid of 5 fire runes.": -1, "That's impossible! No one can do that!": 0}},
	{"ZpSk5O", map[string]int{"Not too sure, I've never seen it happen.": 0, "With the help of the magical dragonstones!": -1, "By ignition of gas in their belly as they exhale.": 1}},
	{"2Dr--Z", map[string]int{"Runecraft, enchant jewellery, perform alchemy.": -1, "Eat, sleep, nothing that exciting.": 0, "Fletching, Crafting, Smithing.": 1}},
	{"yu4sTZ", map[string]int{"Bury them.": 1, "I'd like to think you wouldn't be carrying bones around.": 0, "Turn them into bananas or peaches!": -1}},
	{"uV-kVf", map[string]int{"I'm not really much of a traveller, sorry.": 0, "Run, run as fast as you can.": 1, "Depends where you are headed, but teleport spells are a safe bet.": -1}},
	{"Qy-c4H", map[string]int{"Yes, you can make magic potions to boost your skills.": -1, "People mix together ingredients in vials. The nutrients will help you.": 1, "Yes, liquid-filled vials. Big deal.": 0}},
	{"tErHx-", map[string]int{"By harnessing the power of the gods!": -1, "Never seen one personally.": 0, "Take some essence to an altar and use a talisman.": 1}},
	{"UzEfko", map[string]int{"Perhaps. I've never seen it myself, though.": 0, "Yep, you can use the Telekinetic Grab spell.": -1, "Sure. Use your brain to tell someone to move it!": 1}},
	{"qUwTWj", map[string]int{"Through the power of alchemy.": -1, "It's beyond me!": 0, "It's a simple case of combining materials.": 1}},
	{"TCOCmh", map[string]int{"You have special powers - no surprise seeing how you were created.": -1, "Coincidence - there is a lot of loose metal around.": 1, "Yeah, they were cool! Nice one.": 0}},
	{"QHamRU", map[string]int{"Try some Mining followed by Smithing.": 1, "How about Magic and Runecrafting?": -1, "That's up to you; depends on what you find interesting.": 0}},
	{"BGjV-n", map[string]int{"Don't be silly! You'd get burnt!": 0, "Can't see why not, anything is possible.": -1, "Well the sun is not actually there, it's where it used to be!": 1}},
	{"VmKi9Z", map[string]int{"Everything has a reason, even if you don't know what it is.": 1, "Probably a bit of both.": 0, "Your very existense speaks of mystical forces.": -1}},
	{"xCAmQm", map[string]int{"Magic.": -1, "I'm too laid back to really care, mate.": 0, "Logic.": 1}},
}

var tolMindQuestionIndex = func() map[string]int {
	index := make(map[string]int, len(tolMindQuestions))
	for i, question := range tolMindQuestions {
		index[question.id] = i
	}
	return index
}()

// tolSender is the session surface this quest sends
// through beyond p81Sender.
type tolSender interface {
	p81Sender
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfacePosition(uid, x, y int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
}

func tolSenderOf(p *game.Player) tolSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(tolSender)
	return sender
}

func tolSendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func tolSound(p *game.Player, id, delay int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(id, 1, delay)
	}
}

// tolMindTalk is the transient mind-puzzle talk state.
type tolMindTalk struct{ answered, next int }

// tolSceneState is one playing scene (creation/scare).
type tolSceneState struct {
	name       string
	scene      *Scene
	actors     map[int]*game.NPC
	homunculus *game.NPC
}

type towerOfLife struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	scenes *QuestScenes
	// random is Math.random, injectable for tests.
	random func() float64

	gunsDrink       map[*game.Player]string
	pendingQuestion map[*game.Player]int
	mindTalk        map[*game.Player]*tolMindTalk
	busy            map[*game.Player]bool
	building        map[*game.Player]string
	openPuzzle      map[*game.Player]string
	playing         map[*game.Player]*tolSceneState
}

func (t *towerOfLife) stage(p *game.Player) int { return t.quest.GetStage(p) }

func (t *towerOfLife) flags(p *game.Player) int { return p81Attr(p, tolFlagsAttr) }

func (t *towerOfLife) hasFlag(p *game.Player, flag int) bool {
	return t.flags(p)&flag != 0
}

func (t *towerOfLife) setFlag(p *game.Player, flag int) {
	p.SetAttribute(tolFlagsAttr, t.flags(p)|flag)
}

func (t *towerOfLife) clearFlag(p *game.Player, flag int) {
	p.SetAttribute(tolFlagsAttr, t.flags(p)&^flag)
}

func (t *towerOfLife) later(p *game.Player, ticks int, fn func()) {
	t.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func tolAtTile(loc, tile game.Location, radius int) bool {
	return absInt(loc.X-tile.X) <= radius && absInt(loc.Y-tile.Y) <= radius && loc.Z == tile.Z
}

// tolStatements shows message boxes one after the other,
// as live sends them with their own continue.
func tolStatements(p *game.Player, texts []string, then func()) {
	chain := game.NewDialogueChainBuilder()
	for i, text := range texts {
		chain.Add(game.NewStatementDialogue(i, text))
	}
	if then != nil {
		chain.Add(game.NewActionDialogue(len(texts), game.DialogueActionFunc(func() {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			then()
		})))
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func tolGiveItem(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) < 1 && !p81Has(p, itemID, 1) {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func tolWearingOutfit(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	for _, piece := range tolOutfitSlots {
		if p.Equipment().ItemAt(piece.slot).ID() != piece.item {
			return false
		}
	}
	return true
}

// tolHasOutfitPiece: a builder's piece counts as kept
// while it is in the inventory or worn.
func tolHasOutfitPiece(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	if p.Equipment() == nil {
		return false
	}
	for _, piece := range tolOutfitSlots {
		if piece.item == itemID && p.Equipment().ItemAt(piece.slot).ID() == itemID {
			return true
		}
	}
	return false
}

// ---- machines ----

func (t *towerOfLife) machineProgress(p *game.Player, machine string) int {
	return p81Attr(p, tolMachineAttr[machine])
}

func (t *towerOfLife) setMachineProgress(p *game.Player, machine string, value int) {
	p.SetAttribute(tolMachineAttr[machine], value)
	tolSendVarbit(p, tolMachineProgressVarbit[machine], value)
	if machine == "cage" {
		cageState := 0
		if value >= tolMachineWorking && t.stage(p) < tolStageCreated {
			cageState = 1
		}
		tolSendVarbit(p, tolVarbitCageState, cageState)
	}
}

func (t *towerOfLife) allMachinesWorking(p *game.Player) bool {
	for _, machine := range tolMachines {
		if t.machineProgress(p, machine) < tolMachineWorking {
			return false
		}
	}
	return true
}

// machineWorking: the puzzle's last move landed.
func (t *towerOfLife) machineWorking(p *game.Player, machine string) {
	if t.machineProgress(p, machine) >= tolMachineWorking {
		return
	}
	t.setMachineProgress(p, machine, tolMachineWorking)
	words := "The machine is working!"
	if machine == "cage" {
		words = "The cage is complete!"
	}
	p.SendMessage(words)
	t.closePuzzle(p)
	boxes := []string{words}
	if t.allMachinesWorking(p) {
		boxes = append(boxes, "The tower should be in working order now! Best go and tell Effigy!")
	}
	tolStatements(p, boxes, nil)
}

func tolHasHammer(p *game.Player) bool {
	for _, id := range tolHammerItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

// tolHasSaw is items/Saws.js's one rule: the saw, the
// crystal saw or Amy's saw, carried or wielded.
func tolHasSaw(p *game.Player) bool {
	for _, id := range tolSawItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	if p.Equipment() != nil {
		for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
			wielded := p.Equipment().ItemAt(slot).ID()
			for _, id := range tolSawItems {
				if wielded == id {
					return true
				}
			}
		}
	}
	return false
}

// tolMissingMaterial is the first thing missing, as the
// capture's "You need 5 metal bars to fix the machine."
// names it; "" when nothing is missing.
func tolMissingMaterial(p *game.Player, machine string) string {
	for _, material := range tolMachineMaterials[machine] {
		if !p81Has(p, material.item, material.count) {
			return material.words
		}
	}
	if !tolHasHammer(p) {
		return "a hammer"
	}
	if !tolHasSaw(p) {
		return "a saw"
	}
	return ""
}

// buildMachine runs a transcript build action. See the
// header for the wait approximation.
func (t *towerOfLife) buildMachine(event *game.NpcDialogueActionEvent, machine string) {
	p := event.Player
	event.Handled = true
	event.End = true
	if _, building := t.building[p]; building ||
		t.machineProgress(p, machine) != tolMachineUnfinished {
		return
	}
	if missing := tolMissingMaterial(p, machine); missing != "" {
		tolStatements(p, []string{"You need " + missing + " to fix the machine."}, nil)
		return
	}
	p.PerformAnimation(tolAnimFixMachine, 0)
	if machine != "cage" {
		tolSound(p, tolSoundFixMachine, 0)
	}
	t.building[p] = machine
	t.later(p, tolBuildTicks, func() {
		if t.building[p] != machine {
			return
		}
		delete(t.building, p)
		if t.machineProgress(p, machine) != tolMachineUnfinished {
			return
		}
		if short := tolMissingMaterial(p, machine); short != "" {
			tolStatements(p, []string{"You need " + short + " to fix the machine."}, nil)
			return
		}
		for _, material := range tolMachineMaterials[machine] {
			p81Delete(p, material.item, material.count)
		}
		t.setMachineProgress(p, machine, tolMachineBuilt)
		t.openMachinePuzzle(p, machine)
	})
}

func tolMachineFor(objectID int) string {
	switch {
	case objectID == tolPressureMachineObj:
		return "pressure"
	case tolPipeMachineObj[objectID]:
		return "pipe"
	case tolCageObj[objectID]:
		return "cage"
	}
	return ""
}

func (t *towerOfLife) handleMachineFix(event *plugins.ObjectInteractionEvent) bool {
	machine := tolMachineFor(event.ObjectID)
	if machine == "" {
		return false
	}
	p := event.Player
	if t.stage(p) < tolStageEntered {
		return true
	}
	if _, building := t.building[p]; building {
		return true
	}
	progress := t.machineProgress(p, machine)
	if progress >= tolMachineWorking || t.stage(p) >= tolStageUpTop {
		if machine == "cage" {
			p.SendMessage("The cage is complete!")
		} else {
			p.SendMessage("The machine is working!")
		}
		return true
	}
	if progress == tolMachineBuilt {
		if t.puzzleFinished(p, machine) {
			t.machineWorking(p, machine)
			return true
		}
		t.openMachinePuzzle(p, machine)
		return true
	}
	if !t.hasFlag(p, tolMachineExaminedFlag[machine]) {
		t.setFlag(p, tolMachineExaminedFlag[machine])
		tolSendVarbit(p, tolMachineExaminedVarbit[machine], 1)
	}
	t.rt.startTranscript(p, tolBonafidoNPC, tolPage, tolMachineVariant[machine], nil)
	return true
}

// ---- repair puzzles (Puzzles.TowerOfLife.js) ----
//
// Pressure (510): four balls start at levels 3, 4, 1, 1.
// The left lever frees wheel 2 when pulled and wheel 1
// when not; the right lever does the same for wheels 4
// and 3. An unplugged ball cannot rise past its hole's
// pressure (3, 4, 3, 4) and plugs the hole when lowered
// onto it (1, 2, 2, 3); a plugged ball rises to 5, and
// four plugged balls at 5 make the machine work three
// ticks later.
// Pipes (511): five pieces, moved 8 pixels a press,
// turned through four rotations; a piece in its solved
// rotation locks onto its target from up to 9 pixels away
// on both axes, and none goes above y 58. The machine
// works four ticks after the last lock.
// Cage (509): four sides of three bars, opened on the
// second side. A bar of the right direction and size
// fills the first open slot that takes it on the side
// shown. The finished cage turns once round, a side a
// tick, and is complete five ticks after the last bar.

const (
	tolPressureGroup = 510
	tolPipeGroup     = 511
	tolCageGroup     = 509
)

func tolUID(group, child int) int { return (group << 16) | child }

// tolInts reads a saved flat int list ([]any after a save
// round-trip, []int in tests); nil when the shape is off.
func tolInts(value any, length int) []int {
	var raw []any
	switch v := value.(type) {
	case []any:
		raw = v
	case []int:
		if len(v) != length {
			return nil
		}
		return append([]int(nil), v...)
	default:
		return nil
	}
	if len(raw) != length {
		return nil
	}
	out := make([]int, length)
	for i, entry := range raw {
		out[i] = attrInt(entry)
	}
	return out
}

func tolSaveInts(p *game.Player, key string, values []int) {
	raw := make([]any, len(values))
	for i, value := range values {
		raw[i] = value
	}
	p.SetAttribute(key, raw)
}

func tolBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// -- pressure --

var (
	tolPressureStart   = []int{3, 4, 1, 1}
	tolPressurePlug    = []int{1, 2, 2, 3}
	tolPressureCap     = []int{3, 4, 3, 4}
	tolPressureLever   = [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}} // [lever, freed position]
	tolPressureLevels  = []int{3351, 3352, 3353, 3355}
	tolPressurePlugged = []int{3347, 3348, 3349, 3350}
	tolPressureLevers  = []int{3356, 3357}
	tolPressureWheels  = map[int][2]int{
		128: {0, -1}, 129: {0, 1}, 130: {1, -1}, 131: {1, 1},
		132: {2, -1}, 133: {2, 1}, 134: {3, -1}, 135: {3, 1},
	}
	tolPressureLeverButtons = map[int]int{136: 0, 141: 1}
)

const (
	tolPressureVersion = 2
	tolPressureInit    = 7982
	tolPressureTicks   = 3
)

// tolPressureState is [version, done, levels x4, plugged
// x4, levers x2].
type tolPressureState struct {
	done    bool
	levels  [4]int
	plugged [4]bool
	levers  [2]int
}

func (t *towerOfLife) pressureState(p *game.Player, create bool) *tolPressureState {
	if values := tolInts(p.GetAttribute(tolPressurePuzzle), 12); values != nil &&
		values[0] == tolPressureVersion {
		state := &tolPressureState{done: values[1] == 1}
		copy(state.levels[:], values[2:6])
		for i := 0; i < 4; i++ {
			state.plugged[i] = values[6+i] == 1
		}
		copy(state.levers[:], values[10:12])
		return state
	}
	if !create {
		return nil
	}
	state := &tolPressureState{}
	copy(state.levels[:], tolPressureStart)
	t.savePressure(p, state)
	return state
}

func (t *towerOfLife) savePressure(p *game.Player, state *tolPressureState) {
	values := []int{tolPressureVersion, tolBoolInt(state.done)}
	values = append(values, state.levels[:]...)
	for _, plugged := range state.plugged {
		values = append(values, tolBoolInt(plugged))
	}
	values = append(values, state.levers[:]...)
	tolSaveInts(p, tolPressurePuzzle, values)
}

func (t *towerOfLife) sendPressure(p *game.Player, state *tolPressureState) {
	if state == nil {
		return
	}
	for i, level := range state.levels {
		tolSendVarbit(p, tolPressureLevels[i], level)
	}
	for i, plugged := range state.plugged {
		tolSendVarbit(p, tolPressurePlugged[i], tolBoolInt(plugged))
	}
	for i, lever := range state.levers {
		tolSendVarbit(p, tolPressureLevers[i], lever)
	}
	tolSendVarbit(p, tolPressureInit, 1)
}

func tolPressureSolved(state *tolPressureState) bool {
	for i, level := range state.levels {
		if !state.plugged[i] || level != 5 {
			return false
		}
	}
	return true
}

func (t *towerOfLife) pressureWheel(p *game.Player, state *tolPressureState, ball, delta int) {
	pipe := "Pipe " + itoa(ball+1)
	lever, freed := tolPressureLever[ball][0], tolPressureLever[ball][1]
	if state.levers[lever] != freed {
		p.SendMessage(pipe + ": The wheel won't budge. A lever will release it.")
		return
	}
	level := state.levels[ball]
	if delta < 0 {
		if level <= 1 {
			p.SendMessage(pipe + ": You can't lower the pressure any further.")
			return
		}
		state.levels[ball] = level - 1
		if !state.plugged[ball] && state.levels[ball] == tolPressurePlug[ball] {
			state.plugged[ball] = true
			p.SendMessage(pipe + ": The leak is blocked!")
		}
	} else {
		if !state.plugged[ball] && level >= tolPressureCap[ball] {
			p.SendMessage(pipe + ": There isn't enough pressure because of the hole!")
			return
		}
		if level >= 5 {
			return
		}
		state.levels[ball] = level + 1
	}
	t.savePressure(p, state)
	t.sendPressure(p, state)
	if tolPressureSolved(state) {
		t.finishPuzzle(p, "pressure", tolPressureTicks)
	}
}

func (t *towerOfLife) pressureButton(p *game.Player, child int) {
	state := t.pressureState(p, false)
	if state == nil || state.done {
		return
	}
	if lever, ok := tolPressureLeverButtons[child]; ok {
		state.levers[lever] ^= 1
		t.savePressure(p, state)
		t.sendPressure(p, state)
		return
	}
	if wheel, ok := tolPressureWheels[child]; ok {
		t.pressureWheel(p, state, wheel[0], wheel[1])
	}
}

// -- pipes --

type tolPipePieceDef struct {
	child, varbit  int
	startX, startY int
	targetX        int
	targetY        int
	rotation       int
	green          int
	grey           [2]int
	rotationVarbit bool
}

var tolPipePieces = []tolPipePieceDef{
	{10, 3341, 356, 58, 83, 80, 0, 22531, [2]int{22526, 22528}, false},
	{13, 3342, 327, 171, 126, 64, 0, 22539, [2]int{22530, 22536}, false},
	{9, 3343, 402, 153, 159, 69, 2, 22547, [2]int{22538, 22544}, false},
	{11, 3344, 323, 229, 256, 60, 0, 22555, [2]int{22546, 22552}, false},
	{12, 3345, 449, 64, 237, 155, 0, 22562, [2]int{22554, 22560}, true},
}

var tolPipeMoves = map[int][2]int{17: {-1, 0}, 19: {1, 0}, 21: {0, -1}, 23: {0, 1}}

const (
	tolPipeVersion   = 3
	tolPipeStep      = 8
	tolPipeSnap      = 9
	tolPipeMinY      = 58
	tolPipeTicks     = 4
	tolPipeRotate    = 15
	tolPipeRotVarbit = 7981
)

// tolPipeState is [version, done, active+1, then per
// piece x, y, rotation, placed].
type tolPipeState struct {
	done   bool
	active int // -1 none
	pieces [5]struct {
		x, y, rotation int
		placed         bool
	}
}

func (t *towerOfLife) pipeState(p *game.Player, create bool) *tolPipeState {
	if values := tolInts(p.GetAttribute(tolPipePuzzle), 23); values != nil &&
		values[0] == tolPipeVersion {
		state := &tolPipeState{done: values[1] == 1, active: values[2] - 1}
		for i := 0; i < 5; i++ {
			base := 3 + i*4
			state.pieces[i].x = values[base]
			state.pieces[i].y = values[base+1]
			state.pieces[i].rotation = values[base+2]
			state.pieces[i].placed = values[base+3] == 1
		}
		return state
	}
	if !create {
		return nil
	}
	state := &tolPipeState{active: -1}
	for i, def := range tolPipePieces {
		state.pieces[i].x = def.startX
		state.pieces[i].y = def.startY
		state.pieces[i].rotation = def.rotation
	}
	t.savePipe(p, state)
	return state
}

func (t *towerOfLife) savePipe(p *game.Player, state *tolPipeState) {
	values := []int{tolPipeVersion, tolBoolInt(state.done), state.active + 1}
	for _, piece := range state.pieces {
		values = append(values, piece.x, piece.y, piece.rotation, tolBoolInt(piece.placed))
	}
	tolSaveInts(p, tolPipePuzzle, values)
}

func tolPipeModel(index, rotation int, inHand bool) int {
	def := tolPipePieces[index]
	if inHand {
		return def.green + rotation
	}
	return def.grey[(rotation>>1)&1]
}

func (t *towerOfLife) sendPipes(p *game.Player, state *tolPipeState) {
	sender := tolSenderOf(p)
	if state == nil || sender == nil {
		return
	}
	for i, piece := range state.pieces {
		sender.SendInterfacePosition(tolUID(tolPipeGroup, tolPipePieces[i].child), piece.x, piece.y)
	}
	for i, piece := range state.pieces {
		sender.SendPacket(protocol.EncodeWidgetSetModel(
			tolUID(tolPipeGroup, tolPipePieces[i].child),
			tolPipeModel(i, piece.rotation, state.active == i)))
	}
}

func (t *towerOfLife) setPipeActive(p *game.Player, state *tolPipeState, index int) {
	if state.active >= 0 {
		tolSendVarbit(p, tolPipePieces[state.active].varbit, 0)
	}
	state.active = index
	if index >= 0 {
		tolSendVarbit(p, tolPipePieces[index].varbit, 1)
	}
}

func (t *towerOfLife) pipeButton(p *game.Player, child int) {
	state := t.pipeState(p, false)
	if state == nil || state.done {
		return
	}
	selected := -1
	for i, def := range tolPipePieces {
		if def.child == child {
			selected = i
		}
	}
	if selected >= 0 {
		if state.pieces[selected].placed {
			p.SendMessage("You've already solved that piece!")
			return
		}
		t.setPipeActive(p, state, selected)
		t.savePipe(p, state)
		t.sendPipes(p, state)
		return
	}
	if state.active < 0 {
		p.SendMessage("Please select a piece of pipe first.")
		return
	}
	index := state.active
	piece := &state.pieces[index]
	def := tolPipePieces[index]
	if child == tolPipeRotate {
		piece.rotation = (piece.rotation + 1) % 4
		if def.rotationVarbit {
			tolSendVarbit(p, tolPipeRotVarbit, piece.rotation)
		}
	} else {
		move, ok := tolPipeMoves[child]
		if !ok {
			return
		}
		if piece.y+move[1]*tolPipeStep < tolPipeMinY {
			return
		}
		piece.x += move[0] * tolPipeStep
		piece.y += move[1] * tolPipeStep
	}
	if piece.rotation == 0 &&
		absInt(piece.x-def.targetX) <= tolPipeSnap &&
		absInt(piece.y-def.targetY) <= tolPipeSnap {
		piece.x, piece.y, piece.placed = def.targetX, def.targetY, true
		t.setPipeActive(p, state, -1)
	}
	t.savePipe(p, state)
	t.sendPipes(p, state)
	for _, entry := range state.pieces {
		if !entry.placed {
			return
		}
	}
	t.finishPuzzle(p, "pipe", tolPipeTicks)
}

// -- cage --

// tolCageSlots: each side's [component, direction
// (0 h, 1 v), size, model].
var tolCageSlots = [4][3][4]int{
	{{7, 0, 2, 22469}, {8, 0, 2, 22472}, {9, 1, 2, 22475}},
	{{12, 1, 2, 22480}, {13, 0, 3, 22483}, {14, 0, 2, 22486}},
	{{17, 1, 2, 22491}, {18, 1, 4, 22494}, {19, 0, 2, 22497}},
	{{22, 0, 4, 22502}, {23, 1, 2, 22505}, {24, 1, 3, 22508}},
}

var tolCageSides = []int{5, 10, 15, 20}

const (
	tolCageVersion   = 2
	tolCageStartSide = 1
	tolCageTicks     = 5
	tolCageFixSound  = 3420
	tolCageMaxSize   = 4

	tolCageHorizPipes = 37
	tolCageHorizBar   = 38
	tolCageVertPipes  = 39
	tolCageVertBar    = 40
	tolCageSizeChild  = 56

	tolCageBtnLeft  = 26
	tolCageBtnRight = 29
	tolCageBtnOK    = 32
	tolCageBtnHoriz = 41
	tolCageBtnVert  = 44
	tolCageBtnMinus = 49
	tolCageBtnPlus  = 52
)

// tolCageState is [version, done, side, direction
// (0 none, 1 h, 2 v), size, solved x12].
type tolCageState struct {
	done      bool
	side      int
	direction int
	size      int
	solved    [4][3]bool
}

func (t *towerOfLife) cageState(p *game.Player, create bool) *tolCageState {
	if values := tolInts(p.GetAttribute(tolCagePuzzle), 17); values != nil &&
		values[0] == tolCageVersion {
		state := &tolCageState{
			done: values[1] == 1, side: values[2],
			direction: values[3], size: values[4],
		}
		for side := 0; side < 4; side++ {
			for bar := 0; bar < 3; bar++ {
				state.solved[side][bar] = values[5+side*3+bar] == 1
			}
		}
		return state
	}
	if !create {
		return nil
	}
	state := &tolCageState{side: tolCageStartSide, size: 1}
	t.saveCage(p, state)
	return state
}

func (t *towerOfLife) saveCage(p *game.Player, state *tolCageState) {
	values := []int{tolCageVersion, tolBoolInt(state.done), state.side, state.direction, state.size}
	for side := 0; side < 4; side++ {
		for bar := 0; bar < 3; bar++ {
			values = append(values, tolBoolInt(state.solved[side][bar]))
		}
	}
	tolSaveInts(p, tolCagePuzzle, values)
}

func tolCageHideBars(sender tolSender) {
	sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageHorizPipes), true)
	sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageVertPipes), true)
}

func tolCageShowSide(sender tolSender, from, to int) {
	if from >= 0 && from != to {
		sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageSides[from]), true)
	}
	sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageSides[to]), false)
}

func tolCageSendBar(sender tolSender, state *tolCageState) {
	sender.SendString(itoa(state.size), tolUID(tolCageGroup, tolCageSizeChild))
	bar, model := tolCageVertBar, 22459
	if state.direction == 1 {
		bar, model = tolCageHorizBar, 22446
	}
	sender.SendPacket(protocol.EncodeWidgetSetModel(
		tolUID(tolCageGroup, bar), model+2*(state.size-1)))
}

func (t *towerOfLife) renderCage(p *game.Player, state *tolCageState) {
	sender := tolSenderOf(p)
	if sender == nil {
		return
	}
	for side, child := range tolCageSides {
		sender.SendInterfaceDisplayState(tolUID(tolCageGroup, child), side != state.side)
	}
	for side := 0; side < 4; side++ {
		for bar := 0; bar < 3; bar++ {
			if state.solved[side][bar] {
				sender.SendPacket(protocol.EncodeWidgetSetModel(
					tolUID(tolCageGroup, tolCageSlots[side][bar][0]),
					tolCageSlots[side][bar][3]))
			}
		}
	}
	tolCageHideBars(sender)
}

func tolCageChooseDirection(sender tolSender, state *tolCageState, direction int) {
	if state.direction == direction {
		state.direction = 0
		state.size = 1
		sender.SendString("1", tolUID(tolCageGroup, tolCageSizeChild))
		tolCageHideBars(sender)
		return
	}
	state.direction = direction
	state.size = 1
	tolCageSendBar(sender, state)
	sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageHorizPipes), direction != 1)
	sender.SendInterfaceDisplayState(tolUID(tolCageGroup, tolCageVertPipes), direction != 2)
}

func (t *towerOfLife) cageConfirmBar(p *game.Player, state *tolCageState) {
	if state.direction == 0 {
		return
	}
	sender := tolSenderOf(p)
	if sender == nil {
		return
	}
	fit := -1
	for bar, slot := range tolCageSlots[state.side] {
		if !state.solved[state.side][bar] && slot[1]+1 == state.direction && slot[2] == state.size {
			fit = bar
			break
		}
	}
	if fit < 0 {
		p.SendMessage("That's not going to work.")
	} else {
		state.solved[state.side][fit] = true
		p.SendMessage("You fix the part of the cage!")
		sender.SendPacket(protocol.EncodeWidgetSetModel(
			tolUID(tolCageGroup, tolCageSlots[state.side][fit][0]),
			tolCageSlots[state.side][fit][3]))
		sender.SendSound(tolCageFixSound, 1, 0)
	}
	state.direction = 0
	state.size = 1
	tolCageHideBars(sender)
	sender.SendString("1", tolUID(tolCageGroup, tolCageSizeChild))
	if fit < 0 {
		return
	}
	for side := 0; side < 4; side++ {
		for bar := 0; bar < 3; bar++ {
			if !state.solved[side][bar] {
				return
			}
		}
	}
	p.SendMessage("It's complete!")
	state.done = true
	for turn := 1; turn < tolCageTicks; turn++ {
		t.later(p, turn, func() {
			if t.openPuzzle[p] != "cage" {
				return
			}
			from := state.side
			state.side = (state.side + 3) % 4
			tolCageShowSide(sender, from, state.side)
			t.saveCage(p, state)
		})
	}
	t.finishPuzzle(p, "cage", tolCageTicks)
}

func (t *towerOfLife) cageButton(p *game.Player, child int) {
	state := t.cageState(p, false)
	if state == nil || state.done {
		return
	}
	sender := tolSenderOf(p)
	if sender == nil {
		return
	}
	switch child {
	case tolCageBtnLeft, tolCageBtnRight:
		from := state.side
		if child == tolCageBtnRight {
			state.side = (state.side + 1) % 4
		} else {
			state.side = (state.side + 3) % 4
		}
		tolCageShowSide(sender, from, state.side)
	case tolCageBtnHoriz:
		tolCageChooseDirection(sender, state, 1)
	case tolCageBtnVert:
		tolCageChooseDirection(sender, state, 2)
	case tolCageBtnMinus:
		if state.direction == 0 {
			return
		}
		if state.size <= 1 {
			p.SendMessage("You can't make bars smaller than that.")
			return
		}
		state.size--
		tolCageSendBar(sender, state)
	case tolCageBtnPlus:
		if state.direction == 0 || state.size >= tolCageMaxSize {
			return
		}
		state.size++
		tolCageSendBar(sender, state)
	case tolCageBtnOK:
		t.cageConfirmBar(p, state)
	default:
		return
	}
	t.saveCage(p, state)
}

// -- shared puzzle plumbing --

// finishPuzzle: the machine works ticks after its last
// move (and its puzzle closes then), unless the player
// left it; a finished puzzle still completes on re-click.
func (t *towerOfLife) finishPuzzle(p *game.Player, machine string, ticks int) {
	switch machine {
	case "pressure":
		if state := t.pressureState(p, false); state != nil {
			state.done = true
			t.savePressure(p, state)
		}
	case "pipe":
		if state := t.pipeState(p, false); state != nil {
			state.done = true
			t.savePipe(p, state)
		}
	case "cage":
		if state := t.cageState(p, false); state != nil {
			state.done = true
			t.saveCage(p, state)
		}
	}
	t.later(p, ticks, func() { t.machineWorking(p, machine) })
}

func (t *towerOfLife) openMachinePuzzle(p *game.Player, machine string) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	switch machine {
	case "pressure":
		t.sendPressure(p, t.pressureState(p, true))
		sender.SendInterface(tolPressureGroup)
	case "pipe":
		sender.SendInterface(tolPipeGroup)
		t.sendPipes(p, t.pipeState(p, true))
	default:
		sender.SendInterface(tolCageGroup)
		t.renderCage(p, t.cageState(p, true))
	}
	t.openPuzzle[p] = machine
}

func (t *towerOfLife) puzzleFinished(p *game.Player, machine string) bool {
	switch machine {
	case "pressure":
		state := t.pressureState(p, false)
		return state != nil && state.done
	case "pipe":
		state := t.pipeState(p, false)
		return state != nil && state.done
	default:
		state := t.cageState(p, false)
		return state != nil && state.done
	}
}

func tolPuzzleButtons() []int {
	var buttons []int
	for child := range tolPressureWheels {
		buttons = append(buttons, tolUID(tolPressureGroup, child))
	}
	for child := range tolPressureLeverButtons {
		buttons = append(buttons, tolUID(tolPressureGroup, child))
	}
	for _, def := range tolPipePieces {
		buttons = append(buttons, tolUID(tolPipeGroup, def.child))
	}
	buttons = append(buttons, tolUID(tolPipeGroup, tolPipeRotate))
	for child := range tolPipeMoves {
		buttons = append(buttons, tolUID(tolPipeGroup, child))
	}
	for _, child := range []int{
		tolCageBtnLeft, tolCageBtnRight, tolCageBtnOK, tolCageBtnHoriz,
		tolCageBtnVert, tolCageBtnMinus, tolCageBtnPlus,
	} {
		buttons = append(buttons, tolUID(tolCageGroup, child))
	}
	return buttons
}

func (t *towerOfLife) handlePuzzleButton(event *plugins.InterfaceActionClickEvent) bool {
	group := event.ButtonID >> 16
	machine := ""
	switch group {
	case tolPressureGroup:
		machine = "pressure"
	case tolPipeGroup:
		machine = "pipe"
	case tolCageGroup:
		machine = "cage"
	}
	if machine == "" || t.openPuzzle[event.Player] != machine {
		return false
	}
	child := event.ButtonID & 0xffff
	switch machine {
	case "pressure":
		t.pressureButton(event.Player, child)
	case "pipe":
		t.pipeButton(event.Player, child)
	default:
		t.cageButton(event.Player, child)
	}
	return true
}

func (t *towerOfLife) handlePuzzleClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if pointer, ok := payload.(*game.InterfaceClosedEvent); ok && pointer != nil {
			event = *pointer
		} else {
			return
		}
	}
	switch event.InterfaceID {
	case tolPressureGroup, tolPipeGroup, tolCageGroup:
		delete(t.openPuzzle, event.Player)
	}
}

func (t *towerOfLife) closePuzzle(p *game.Player) {
	if _, open := t.openPuzzle[p]; open {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
	delete(t.openPuzzle, p)
}

// restorePuzzles resends the pressure varbits the client
// draws the machine from, as at login.
func (t *towerOfLife) restorePuzzles(p *game.Player) {
	delete(t.openPuzzle, p)
	if state := t.pressureState(p, false); state != nil {
		t.sendPressure(p, state)
	}
}

// resetPuzzles clears the puzzle varbits and state (at
// completion, and when reconciling an early stage).
func (t *towerOfLife) resetPuzzles(p *game.Player) {
	for _, id := range tolPressureLevels {
		tolSendVarbit(p, id, 0)
	}
	for _, id := range tolPressurePlugged {
		tolSendVarbit(p, id, 0)
	}
	for _, id := range tolPressureLevers {
		tolSendVarbit(p, id, 0)
	}
	p.SetAttribute(tolPressurePuzzle, nil)
	p.SetAttribute(tolPipePuzzle, nil)
	p.SetAttribute(tolCagePuzzle, nil)
}

// ---- the Homunculus's mind ----

func (t *towerOfLife) mindAlign(p *game.Player) int {
	align := p81Attr(p, tolMindAlignAttr)
	if align < tolMindMagic {
		return tolMindMagic
	}
	if align > tolMindLogic {
		return tolMindLogic
	}
	return align
}

func (t *towerOfLife) mindFixed(p *game.Player) bool {
	align := t.mindAlign(p)
	return align == tolMindMagic || align == tolMindLogic
}

// sendMind sends tol_homon_align and the overlay's one
// shown arrow: live hides all fifteen, then shows the one.
func (t *towerOfLife) sendMind(p *game.Player) {
	align := t.mindAlign(p)
	tolSendVarbit(p, tolVarbitMind, align)
	sender := tolSenderOf(p)
	if sender == nil {
		return
	}
	for _, child := range tolMindArrows {
		sender.SendInterfaceDisplayState(tolUID(tolMindOverlay, child), true)
	}
	sender.SendInterfaceDisplayState(tolUID(tolMindOverlay, tolMindArrows[align]), false)
}

// closeMind: the overlay and the puzzle's camera go
// together.
func (t *towerOfLife) closeMind(p *game.Player) {
	delete(t.mindTalk, p)
	if sender := tolSenderOf(p); sender != nil {
		sender.CloseSubInterface(tolOverlayHUDUID)
		sender.SendCameraReset()
	}
}

// watchMind: the overlay goes when the talk does.
func (t *towerOfLife) watchMind(p *game.Player, talk *tolMindTalk) {
	t.rt.p81Later(p, 1, func() {
		if t.mindTalk[p] != talk {
			return
		}
		chatOpen := p.GetDialogueManager() != nil && p.GetDialogueManager().IsActive()
		if !p.IsRegistered() || !chatOpen {
			t.closeMind(p)
			return
		}
		t.watchMind(p, talk)
	})
}

// startMind: tol_prog 14, the bar at 7 and the overlay up.
func (t *towerOfLife) startMind(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if t.stage(p) == tolStageHelping {
		t.quest.SetStage(p, tolStageMind)
	}
	p.SetAttribute(tolMindAlignAttr, tolMindStart)
	tolSendVarbit(p, tolVarbitMind, tolMindStart)
	if sender := tolSenderOf(p); sender != nil {
		sender.SendSubInterface(tolOverlayHUDUID, tolMindOverlay, 1)
		motion := protocol.CameraMotionRates(10, 10, false)
		sender.SendCameraLookAt(2648, 3221, 75, motion)
		sender.SendCameraMoveTo(2651, 3212, 550, motion)
	}
	talk := &tolMindTalk{}
	t.mindTalk[p] = talk
	t.watchMind(p, talk)
	event.Box = &game.NpcDialogueBox{Statement: true}
}

func (t *towerOfLife) answerMind(p *game.Player, index int, option string) {
	delete(t.pendingQuestion, p)
	delta, ok := tolMindQuestions[index].answers[strings.TrimSpace(option)]
	if !ok {
		return
	}
	talk := t.mindTalk[p]
	if talk != nil {
		talk.next = (index + 1) % len(tolMindQuestions)
		if talk.answered == 0 {
			if sender := tolSenderOf(p); sender != nil {
				motion := protocol.CameraMotionRates(100, 100, false)
				sender.SendCameraLookAt(2649, 3220, 75, motion)
				sender.SendCameraMoveTo(2647, 3213, 550, motion)
			}
		}
		talk.answered++
	}
	align := t.mindAlign(p) + delta
	if align < tolMindMagic {
		align = tolMindMagic
	}
	if align > tolMindLogic {
		align = tolMindLogic
	}
	p.SetAttribute(tolMindAlignAttr, align)
	t.sendMind(p)
}

// mindFixedAction: the questions run on in a loop until
// the bar reaches an end.
func (t *towerOfLife) mindFixedAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	event.Handled = true
	if t.stage(p) != tolStageMind {
		event.End = true
		return
	}
	if t.mindFixed(p) {
		t.closeMind(p)
		return
	}
	if t.mindTalk[p] == nil {
		event.End = true
		return
	}
	t.rt.startTranscriptSelect(p, event.NPCID, tolPage, tolMindVariant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == tolMindQuestions[0].id {
					return steps[i:]
				}
			}
			return steps
		})
}

// ---- stage moves on lines ----

func (t *towerOfLife) advanceOn(p *game.Player, from, to int) {
	if t.stage(p) == from {
		t.quest.SetStage(p, to)
	}
}

// handleLine: the capture moves tol_prog with these
// lines, as they are shown.
func (t *towerOfLife) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text, npcID := event.Player, event.Text, event.NPCID
	if t.sceneLine(event) {
		return
	}
	switch {
	case npcID == tolBonafidoNPC && strings.HasPrefix(text, "Okay. Come to me kitted out"):
		t.advanceOn(p, tolStageStarted, tolStageOutfit)
	case npcID == tolBonafidoNPC && strings.HasPrefix(text, "Cosmic!"):
		t.advanceOn(p, tolStageOutfit, tolStageBuilder)
	case tolEffigyNPCs[npcID] && strings.HasPrefix(text, "Good on you! I knew you would help us!"):
		t.advanceOn(p, tolStageCreated, tolStageHelping)
	case tolEffigyNPCs[npcID] && strings.HasPrefix(text, "Wait! What about-") &&
		t.stage(p) == tolStageEntered:
		t.sceneToTheTop(event)
	case tolHomunculusNPCs[npcID] && strings.HasPrefix(text, "Easy. You run down"):
		t.advanceOn(p, tolStageMind, tolStageMindFixed)
	case text == "Stay calm, let's do this." && t.stage(p) == tolStageMind:
		event.After = func() {
			t.rt.startTranscriptSelect(p, npcID, tolPage, tolMindVariant, event.NPC,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					for i, step := range steps {
						if step.ID == tolMindStartStepID {
							return steps[i:]
						}
					}
					return steps
				})
		}
	case tolHomunculusNPCs[npcID] && text == "I decided to root for magic." &&
		t.mindAlign(p) == tolMindLogic:
		event.Text = "I decided to root for logic."
	case npcID == tolNoFingersNPC &&
		strings.HasPrefix(text, "But there's no way I'm giving any to you"):
		t.setFlag(p, tolFlagNoFingers)
		tolSendVarbit(p, tolVarbitNoFing, 1)
	}
}

// protectScene: a scene ends from its last line's
// continue; a close or world click that dropped the chat
// would leave the player in it.
func (t *towerOfLife) protectSceneWorldInput(payload any) {
	event, ok := payload.(*plugins.WorldInputEvent)
	if ok && event != nil && event.Player != nil && t.playing[event.Player] != nil {
		event.Handled = true
	}
}

func (t *towerOfLife) protectSceneInterfaceClose(payload any) {
	event, ok := payload.(*plugins.InterfaceCloseEvent)
	if ok && event != nil && event.Player != nil && t.playing[event.Player] != nil {
		event.Handled = true
	}
}

// ---- variant selection ----

func (t *towerOfLife) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	switch {
	case tolEffigyNPCs[ctx.NpcID]:
		if variant := t.effigyVariant(p); variant != "" {
			return p81Variant(tolPage, variant)
		}
	case ctx.NpcID == tolBonafidoNPC:
		return t.bonafidoVariant(p)
	case tolTransmuteNPCs[ctx.NpcID]:
		if variant := t.alchemistVariant(p, true); variant != "" {
			return p81Variant(tolPage, variant)
		}
	case tolCurrencyNPCs[ctx.NpcID]:
		if variant := t.alchemistVariant(p, false); variant != "" {
			return p81Variant(tolPage, variant)
		}
	case tolHomunculusNPCs[ctx.NpcID]:
		if variant := t.homunculusVariant(p, ctx.NPC); variant != "" {
			return p81Variant(tolPage, variant)
		}
	case ctx.NpcID == tolBlackEyeNPC:
		return t.blackEyeVariant(p)
	case ctx.NpcID == tolNoFingersNPC:
		return t.noFingersVariant(p)
	case ctx.NpcID == tolGummyNPC:
		return t.builderVariant(p, tolTrousersItem,
			"accessing-the-tower-obtaining-builder-s-trousers", "Gummy")
	case ctx.NpcID == tolGunsNPC:
		return t.builderVariant(p, tolShirtItem,
			"accessing-the-tower-obtaining-builder-s-shirt", "The Guns")
	}
	return nil
}

// builderVariant: a builder's own page before and after
// their piece; their quest talk while it is still to get.
func (t *towerOfLife) builderVariant(p *game.Player, itemID int, questVariant, page string) *plugins.NpcDialogueVariantChoice {
	stage := t.stage(p)
	if stage < tolStageOutfit {
		return p81Variant(page, "standard-dialogue-before-tower-of-life")
	}
	if stage < tolStageComplete && !tolHasOutfitPiece(p, itemID) {
		return p81Variant(tolPage, questVariant)
	}
	return p81Variant(page, "standard-dialogue-after-tower-of-life")
}

func (t *towerOfLife) effigyVariant(p *game.Player) string {
	stage := t.stage(p)
	switch {
	case stage >= tolStageScared || stage == tolStageUpTop:
		return ""
	case stage == tolStageMindFixed:
		if t.sceneScare(p) {
			return "finished-work-freeing-the-homunculus-effigy"
		}
		return ""
	case stage >= tolStageHelping:
		return "finished-work-confronting-the-alchemists-effigy-talking-to-effigy-again"
	case stage == tolStageCreated:
		return "finished-work-confronting-the-alchemists-effigy"
	case stage == tolStageEntered:
		if t.allMachinesWorking(p) {
			return "finished-work-returning-to-the-alchemists"
		}
		return "unfinished-work-entering-the-tower-of-life-talking-to-effigy-after-entering-the-tower"
	case stage >= tolStageStarted:
		return "getting-started-the-builders-on-strike-talking-to-effigy-again"
	}
	return "getting-started-the-builders-on-strike"
}

func (t *towerOfLife) bonafidoVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := t.stage(p)
	switch {
	case stage >= tolStageComplete:
		return p81Variant("Bonafido", "standard-dialogue-after-tower-of-life")
	case stage >= tolStageMindFixed:
		return p81Variant(tolPage, "finished-work-freeing-the-homunculus-talking-to-bonafido-again")
	case stage >= tolStageCreated:
		return p81Variant(tolPage, "finished-work-talking-to-bonafido-again")
	case stage == tolStageUpTop:
		return p81Variant(tolPage, "finished-work-talking-to-bonafido")
	case stage == tolStageEntered:
		return p81Variant(tolPage, "unfinished-work-entering-the-tower-of-life-talking-to-bonafido-after-entering-the-tower")
	case stage == tolStageBuilder:
		return p81Variant(tolPage, "accessing-the-tower-talking-to-bonafido-again-with-the-full-outfit-talking-to-bonafido-again")
	case stage == tolStageOutfit:
		return p81Variant(tolPage, "accessing-the-tower-talking-to-bonafido-again-with-the-full-outfit")
	case stage == tolStageStarted:
		return p81Variant(tolPage, "getting-started-speaking-with-bonafido-the-head-builder")
	}
	return p81Variant("Bonafido", "standard-dialogue-before-tower-of-life")
}

func (t *towerOfLife) alchemistVariant(p *game.Player, transmute bool) string {
	who := "currency"
	if transmute {
		who = "transmute"
	}
	stage := t.stage(p)
	switch {
	case stage >= tolStageScared || stage == tolStageUpTop:
		return ""
	case stage == tolStageMindFixed:
		return "finished-work-freeing-the-homunculus-scaring-the-alchemists-" + who + "-the-alchemist"
	case stage >= tolStageHelping:
		return "finished-work-confronting-the-alchemists-effigy-talking-to-" + who + "-the-alchemist-again"
	case stage == tolStageCreated:
		return "finished-work-confronting-the-alchemists-" + who + "-the-alchemist"
	case stage == tolStageEntered:
		return "unfinished-work-entering-the-tower-of-life-talking-to-" + who + "-the-alchemist-after-entering-the-tower"
	case stage >= tolStageStarted:
		if transmute {
			return "getting-started-the-builders-on-strike-talking-to-transmute-the-alchemist-after-starting"
		}
		return "getting-started-the-builders-on-strike-talking-to-currency-the-alchemist"
	}
	return "getting-started-the-builders-on-strike-talking-to-" + who + "-the-alchemist-before-starting"
}

func (t *towerOfLife) homunculusVariant(p *game.Player, npc *game.NPC) string {
	basement := npc != nil && npc.Location().Y > 4000
	stage := t.stage(p)
	if basement {
		if stage == tolStageScared {
			return "finished-work-finishing-off-talking-to-the-homunculus-in-the-basement"
		}
		return ""
	}
	switch {
	case stage >= tolStageMindFixed && stage < tolStageComplete:
		return "finished-work-freeing-the-homunculus-talking-to-the-homunculus-again"
	case stage == tolStageMind:
		return "finished-work-freeing-the-homunculus-leaving-and-talking-to-the-homunculus-before-helping-it"
	case stage == tolStageHelping:
		return tolMindVariant
	}
	return ""
}

func (t *towerOfLife) blackEyeVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := t.stage(p)
	if stage < tolStageOutfit {
		return p81Variant("Black Eye", "standard-dialogue-before-tower-of-life")
	}
	if !tolHasOutfitPiece(p, tolHardHatItem) {
		t.clearFlag(p, tolFlagHat)
	}
	if stage >= tolStageComplete ||
		(stage > tolStageOutfit && tolHasOutfitPiece(p, tolHardHatItem)) {
		return p81Variant("Black Eye", "standard-dialogue-after-tower-of-life")
	}
	if t.hasFlag(p, tolFlagHat) {
		return p81Variant(tolPage, "accessing-the-tower-obtaining-hard-hat-talking-to-black-eye-again")
	}
	return p81Variant(tolPage, "accessing-the-tower-obtaining-hard-hat")
}

func (t *towerOfLife) noFingersVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := t.stage(p)
	if stage < tolStageOutfit {
		return p81Variant("'No fingers'", "standard-dialogue-before-tower-of-life")
	}
	if stage > tolStageOutfit || tolHasOutfitPiece(p, tolBootsItem) {
		if stage >= tolStageComplete {
			return p81Variant("'No fingers'", "standard-dialogue-after-tower-of-life")
		}
		return p81Variant(tolPage, "accessing-the-tower-obtaining-builder-s-boots-talking-to-no-fingers-again")
	}
	return p81Variant(tolPage, "accessing-the-tower-obtaining-builder-s-boots")
}

// ---- conditions, choices and actions ----

func tolHasRegularBeer(p *game.Player) bool {
	for _, id := range tolBeerItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (t *towerOfLife) makingHistoryComplete(p *game.Player) bool {
	if quest := t.rt.questByKey("making_history"); quest != nil {
		return quest.IsComplete(p)
	}
	return p81Attr(p, stageAttribute("making_history")) >= 2
}

func (t *towerOfLife) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.StepID == "" {
		return nil
	}
	p := event.Player
	if tolMissingConditions[event.StepID] || tolFalseConditions[event.StepID] {
		return p81Answer(false)
	}
	switch event.StepID {
	case "Ezpv06": // Making History complete
		return p81Answer(t.makingHistoryComplete(p))
	case "6orzAo": // Guns: no beer
		return p81Answer(!tolHasRegularBeer(p))
	case "KQQFN1": // Guns: has beer
		return p81Answer(tolHasRegularBeer(p))
	case "8iScoh":
		return p81Answer(t.gunsDrink[p] == "again")
	case "2ksBt5":
		return p81Answer(t.gunsDrink[p] == "nonregular")
	case "jst0Is":
		return p81Answer(t.gunsDrink[p] == "tankard")
	case "wn0foC":
		return p81Answer(t.gunsDrink[p] == "noted")
	case "dkneOx": // Bonafido: not wearing the outfit
		return p81Answer(!tolWearingOutfit(p))
	}
	index, ok := tolMindQuestionIndex[event.StepID]
	if !ok {
		return nil
	}
	// The questions sit in a condition run that plays the
	// first true one: each answer moves on to the next,
	// round and round, until the bar reaches an end.
	talk := t.mindTalk[p]
	if t.stage(p) != tolStageMind || t.mindFixed(p) || talk == nil || index != talk.next {
		return p81Answer(false)
	}
	t.pendingQuestion[p] = index
	return p81Answer(true)
}

func (t *towerOfLife) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if index, pending := t.pendingQuestion[event.Player]; pending {
		t.answerMind(event.Player, index, event.Option)
	}
}

func (t *towerOfLife) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != tolStartHook || !tolEffigyNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if t.stage(p) != 0 {
		return
	}
	if p.Skills().CurrentLevel(game.SkillConstruction) < tolConstructionRequirement {
		p.SendMessage("You need a Construction level of " +
			itoa(tolConstructionRequirement) + " to start this quest.")
		return
	}
	t.quest.SetStage(p, tolStageStarted)
}

func (t *towerOfLife) whistle(event *game.NpcDialogueActionEvent, animation, sound, hold int) {
	p := event.Player
	at := p.Location()
	p.PerformAnimation(animation, 0)
	if sender := tolSenderOf(p); sender != nil {
		sender.SendAreaSound(sound, at.X, at.Y, at.Z, 1, 0, 10, 0)
	}
	event.Box = &game.NpcDialogueBox{Statement: true, HoldTicks: hold, Advance: true}
}

func (t *towerOfLife) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID
	if event.Kind == "message" {
		if stepID == tolMindStartStepID {
			t.startMind(event)
			return
		}
		if whistle, ok := tolWhistles[stepID]; ok {
			t.whistle(event, whistle.animation, whistle.sound, whistle.hold)
			return
		}
		if tolBoxSteps[stepID] || tolMachineMessage.MatchString(event.Text) {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		return
	}
	if tolSkippedSteps[stepID] || tolWhistleEmote[stepID] {
		event.Handled = true
		return
	}
	switch stepID {
	case "g0D-tI": // receive the hard hat
		event.Handled = true
		if !p81Has(p, tolHardHatItem, 1) && tolGiveItem(p, tolHardHatItem) {
			t.setFlag(p, tolFlagHat)
		}
	case "d8nl3j": // receive the shirt (the beer goes)
		event.Handled = true
		if !p81Has(p, tolShirtItem, 1) && tolGiveItem(p, tolShirtItem) {
			for _, beer := range tolBeerItems {
				if p81Has(p, beer, 1) {
					p81Delete(p, beer, 1)
					break
				}
			}
			t.setFlag(p, tolFlagShirt)
		}
	case "uGmjY6": // the mind bar opens
		event.Handled = true
		t.sendMind(p)
	case "yA27Qt":
		t.mindFixedAction(event)
	case "mwkqoc": // complete
		event.Handled = true
		event.End = true
		if t.stage(p) == tolStageScared {
			t.completeQuest(p)
		}
	default:
		if machine, ok := tolBuildActions[stepID]; ok {
			t.buildMachine(event, machine)
			return
		}
		if machine, ok := tolOpenActions[stepID]; ok {
			event.Handled = true
			event.End = true
			t.later(p, 1, func() { t.openMachinePuzzle(p, machine) })
		}
	}
}

func (t *towerOfLife) completeQuest(p *game.Player) {
	t.resetPuzzles(p)
	p.SetAttribute(tolMindAlignAttr, 0)
	tolSendVarbit(p, tolVarbitMind, 0)
	t.quest.Complete(p, CompleteOptions{})
}

// ---- gathering the costume ----

func (t *towerOfLife) searchPlant(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != tolPlantObj {
		return false
	}
	p := event.Player
	if t.busy[p] {
		return true
	}
	t.busy[p] = true
	p.SendMessage("You search the plant...")
	p.PerformAnimation(tolAnimSearchPlant, 0)
	stage := t.stage(p)
	wanted := stage >= tolStageOutfit && stage < tolStageComplete &&
		!tolHasOutfitPiece(p, tolTrousersItem)
	found := wanted && int(t.random()*tolTrousersOdds) == 0
	t.later(p, tolPlantTicks, func() {
		delete(t.busy, p)
		if !found {
			p.SendMessage("Nope, nothing here.")
			p.PerformAnimation(tolAnimShrug, 0)
			return
		}
		if !tolGiveItem(p, tolTrousersItem) {
			return
		}
		t.setFlag(p, tolFlagTrousers)
		p.SendMessage(tolBeckonMessage)
		tolStatements(p, []string{"Aha! You find some trousers!"}, nil)
	})
	return true
}

func (t *towerOfLife) pickpocketNoFingers(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := t.stage(p)
	if stage < tolStageOutfit || stage >= tolStageComplete ||
		tolHasOutfitPiece(p, tolBootsItem) {
		return false // the ordinary pickpocket
	}
	if t.busy[p] {
		return true
	}
	t.busy[p] = true
	p.SendMessage("You attempt to pick the man's pocket.")
	t.later(p, 1, func() {
		delete(t.busy, p)
		if !tolGiveItem(p, tolBootsItem) {
			return
		}
		t.setFlag(p, tolFlagBoots)
		p.SendMessage("You pick the man's pocket...and find some boots!")
		p.SendMessage(tolBeckonMessage)
		p.PerformAnimation(tolAnimPickpocket, 0)
		tolSound(p, tolSoundPick, 0)
		p.Skills().AddExperiences(game.SkillThieving, tolPickpocketXP)
	})
	return true
}

func (t *towerOfLife) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if event.NpcID == tolNoFingersNPC && event.ItemID == tolBootsItem {
		event.Handled = true
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if event.NpcID != tolGunsNPC {
		return
	}
	event.Handled = true
	noted := false
	if defs := p.ItemDefinitions(); defs != nil {
		noted = defs.IsNoted(event.ItemID)
	}
	stage := t.stage(p)
	isBeer := event.ItemID == tolBeerItems[0] || event.ItemID == tolBeerItems[1]
	if !noted && isBeer && stage >= tolStageOutfit && stage < tolStageComplete &&
		!tolHasOutfitPiece(p, tolShirtItem) {
		t.clearFlag(p, tolFlagShirt)
		t.rt.startTranscript(p, tolGunsNPC, tolPage,
			"accessing-the-tower-obtaining-builder-s-shirt", event.Target)
		return
	}
	context := "nonregular"
	switch {
	case noted && isBeer:
		context = "noted"
	case tolTankardItems[event.ItemID]:
		context = "tankard"
	case tolHasOutfitPiece(p, tolShirtItem) && isBeer:
		context = "again"
	}
	t.gunsDrink[p] = context
	t.rt.startTranscript(p, tolGunsNPC, tolPage,
		"accessing-the-tower-obtaining-builder-s-shirt-attempting-to-give-other-beverages",
		event.Target)
	delete(t.gunsDrink, p)
}

// ---- the tower ----

func (t *towerOfLife) searchCrate(event *plugins.ObjectInteractionEvent) bool {
	itemID, ok := tolCrateItems[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	if t.allMachinesWorking(p) || t.stage(p) >= tolStageUpTop {
		p.SendMessage("You have no need to search the crates.")
		return true
	}
	if t.busy[p] {
		return true
	}
	t.busy[p] = true
	p.PerformAnimation(tolAnimRummage, 0)
	if sender := p81SenderOf(p); sender != nil {
		loc := event.Location
		sender.SendGraphic(tolRummageGFX, 20, 20, loc.X, loc.Y, loc.Z)
	}
	t.later(p, tolCrateTicks, func() {
		delete(t.busy, p)
		if !tolGiveItem(p, itemID) {
			return
		}
		p.SendMessage("You found something!")
		p.PerformAnimation(tolAnimYes, 0)
	})
	return true
}

func (t *towerOfLife) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	option := p81OptionOf(event)
	switch {
	case tolMachineFor(event.ObjectID) != "" && option == "fix":
		event.Handled = t.handleMachineFix(event)
	case tolCrateItems[event.ObjectID] != 0 && option == "search":
		event.Handled = t.searchCrate(event)
	case event.ObjectID == tolPlantObj && option == "search":
		event.Handled = t.searchPlant(event)
	case tolTrapdoorObj[event.ObjectID] && tolAtTile(event.Location, tolTrapdoorTile, 0):
		if option == "open" {
			event.Handled = t.trapdoorOpen(event.Player)
		} else if option == "close" {
			event.Handled = t.trapdoorClose(event.Player)
		}
	}
}

// handleTowerDoorToggle: the Doors plugin asks door:toggle
// first; on a pass it lets this player through and shuts.
func (t *towerOfLife) handleTowerDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != tolTowerDoorObj || !tolAtTile(event.Location, tolTowerDoorTile, 0) {
		return
	}
	p := event.Player
	stage := t.stage(p)
	if stage < tolStageBuilder {
		event.Handled = true
		tolStatements(p, []string{"You're going to need permission to enter this building."}, nil)
		return
	}
	inside := p.Location().Y < tolTowerDoorTile.Y
	if stage < tolStageComplete && !inside && !tolWearingOutfit(p) {
		event.Handled = true
		p.SendMessage("Come back to me wearin' a hard hat, some scruffy trousers, a good top and some hard boots. Yow shud fand some around 'ere.")
		return
	}
	if stage == tolStageBuilder && !inside {
		t.quest.SetStage(p, tolStageEntered)
		t.later(p, 1, func() {
			t.rt.startTranscript(p, tolEffigyNPC, tolPage,
				"unfinished-work-entering-the-tower-of-life", nil)
		})
	}
}

func tolTrapdoorLocked(p *game.Player) {
	tolStatements(p, []string{"It seems to be locked."}, nil)
}

// handleTrapdoorToggle: the Doors plugin would swing the
// trapdoor like a door; the quest owns its Open and Close.
func (t *towerOfLife) handleTrapdoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if !tolTrapdoorObj[event.ObjectID] || !tolAtTile(event.Location, tolTrapdoorTile, 0) {
		return
	}
	event.Handled = true
	if t.hasFlag(event.Player, tolFlagTrapdoor) {
		t.trapdoorClose(event.Player)
	} else {
		t.trapdoorOpen(event.Player)
	}
}

func (t *towerOfLife) trapdoorOpen(p *game.Player) bool {
	if t.stage(p) < tolStageScared {
		tolTrapdoorLocked(p)
		return true
	}
	if t.hasFlag(p, tolFlagTrapdoor) {
		return true
	}
	p.PerformAnimation(tolAnimPickUp, 0)
	tolSound(p, tolSoundTrapdoor, 40)
	t.later(p, 1, func() {
		t.setFlag(p, tolFlagTrapdoor)
		tolSendVarbit(p, tolVarbitTrapdoor, 1)
	})
	return true
}

func (t *towerOfLife) trapdoorClose(p *game.Player) bool {
	if t.hasFlag(p, tolFlagTrapdoor) {
		t.clearFlag(p, tolFlagTrapdoor)
		tolSendVarbit(p, tolVarbitTrapdoor, 0)
	}
	return true
}

// handleClimbClaim: the tower's stairs, its top ladder,
// the trapdoor and the dungeon's exit ladder.
func (t *towerOfLife) handleClimbClaim(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled || event.Object == nil {
		return
	}
	p, location := event.Player, event.Object.Location()
	if event.ObjectID == tolLadderObj && tolAtTile(location, tolDungeonLadderTile, 1) {
		event.Handled = true
		destination := tolDungeonExit
		t.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
			Player: p, Object: event.Object, Destination: &destination,
		})
		return
	}
	if event.ObjectID == tolLadderObj && tolAtTile(location, tolTopLadderTile, 0) {
		switch t.stage(p) {
		case tolStageUpTop:
			event.Handled = true
			t.sceneCreation(p)
			return
		case tolStageCreated:
			event.Handled = true
			tolStatements(p, []string{"I should go and talk to Effigy outside first."}, nil)
			return
		}
	}
	if event.ObjectID == tolStairsUpObj || event.ObjectID == tolStairsDownObj {
		event.Handled = true
		name := "ladders:climbUp"
		if event.ObjectID == tolStairsDownObj {
			name = "ladders:climbDown"
		}
		animate := false
		t.api.EmitCustomEvent(name, &ladders.ClimbEvent{
			Player: p, Object: event.Object, Animate: &animate,
		})
		return
	}
	if !tolTrapdoorObj[event.ObjectID] || !tolAtTile(location, tolTrapdoorTile, 0) {
		return
	}
	event.Handled = true
	if t.stage(p) < tolStageScared || !t.hasFlag(p, tolFlagTrapdoor) {
		tolTrapdoorLocked(p)
		return
	}
	if t.busy[p] {
		return
	}
	t.busy[p] = true
	p.PerformAnimation(tolAnimPickUp, 0)
	t.later(p, 1, func() {
		delete(t.busy, p)
		p81Move(p, tolDungeonLanding)
	})
}

// ---- scenes (Scenes.TowerOfLife.js) ----
//
// - Off to the top (Effigy at tol_prog 8, all machines
//   working): on "Wait! What about-" the chat closes as
//   the screen fades; two ticks later tol_prog is 10 and
//   the screen fades back in.
// - The creation (the top ladder at tol_prog 10): climb
//   and fade; five ticks later a copy of the tower with
//   the player on (2648,3221,3), the still alchemists at
//   their places, camera pans, the talk at +21. The
//   Homunculus is summoned after "It begins!", breaks
//   the cage on "Arghhh!", and the screen fades on "Flee
//   for your lives!"; tol_prog 11 two ticks after the
//   player is back on (2648,3221,2).
// - The scare (Effigy at tol_prog 16): tabs close, the
//   camera frames Effigy, the Homunculus appears with
//   its "Boo."; after its last line the screen fades and
//   three ticks later tol_prog is 17.

const (
	tolAnimPushMagic  = 4411
	tolAnimSummon     = 5833
	tolAnimBreak      = 5834
	tolGFXEnergy      = 736
	tolGFXMagic       = 1026
	tolSoundAppear    = 3422
	tolSoundCry       = 3424
	tolSoundExplode   = 3428
	tolSoundBreakCage = 3418
	tolSoundBoo       = 3423
)

var (
	tolTopFloorBounds  = []SceneBounds{{MinX: 2636, MaxX: 2662, MinY: 3205, MaxY: 3235, Z: 3}}
	tolTopFloorArrival = SourceTile{X: 2648, Y: 3221, Z: 3}
	tolTopFloorExit    = game.Location{X: 2648, Y: 3221, Z: 2}
	tolCageTile        = SourceTile{X: 2649, Y: 3218, Z: 3}
	tolStillActors     = []struct {
		id   int
		tile SourceTile
	}{
		{tolEffigyStillNPC, SourceTile{X: 2652, Y: 3217, Z: 3}},
		{tolTransStillNPC, SourceTile{X: 2647, Y: 3215, Z: 3}},
		{tolCurrStillNPC, SourceTile{X: 2650, Y: 3215, Z: 3}},
	}
	tolSummonTiles = []SourceTile{
		{X: 2649, Y: 3216, Z: 3}, {X: 2649, Y: 3220, Z: 3},
		{X: 2651, Y: 3218, Z: 3}, {X: 2651, Y: 3220, Z: 3},
		{X: 2651, Y: 3216, Z: 3}, {X: 2647, Y: 3218, Z: 3},
		{X: 2647, Y: 3216, Z: 3}, {X: 2647, Y: 3220, Z: 3},
	}
	tolBlastWaves = []struct {
		ticks int
		tiles []SourceTile
	}{
		{2, []SourceTile{{X: 2651, Y: 3221, Z: 3}, {X: 2651, Y: 3216, Z: 3}, {X: 2647, Y: 3219, Z: 3}}},
		{5, []SourceTile{{X: 2649, Y: 3221, Z: 3}, {X: 2651, Y: 3219, Z: 3}, {X: 2646, Y: 3216, Z: 3}}},
		{8, []SourceTile{{X: 2648, Y: 3216, Z: 3}, {X: 2652, Y: 3218, Z: 3}, {X: 2647, Y: 3217, Z: 3}}},
		{11, []SourceTile{{X: 2648, Y: 3220, Z: 3}, {X: 2650, Y: 3220, Z: 3}, {X: 2650, Y: 3215, Z: 3}}},
		{14, []SourceTile{{X: 2652, Y: 3220, Z: 3}, {X: 2647, Y: 3220, Z: 3}}},
	}
)

func (t *towerOfLife) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	state := t.playing[p]
	if state == nil || (state.scene != nil && state.scene != scene) {
		return
	}
	if logout {
		delete(t.playing, p)
		t.scenes.Controls(p, false, false)
	}
}

func (t *towerOfLife) endPlaying(p *game.Player) {
	delete(t.playing, p)
	t.scenes.Controls(p, false, false)
	t.scenes.RestoreTabs(p)
	if sender := tolSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func tolRate(rate int) CameraRates { return CameraRates{Rate: rate, Rate2: rate} }

func (t *towerOfLife) sceneCameraMove(p *game.Player, tile SourceTile, height, rate int) {
	sender := tolSenderOf(p)
	if sender == nil {
		return
	}
	at := t.scenes.TileFor(t.scenes.Get(p), tile)
	sender.SendCameraMoveTo(at.X, at.Y, height, protocol.CameraMotionRates(rate, rate, false))
}

func (t *towerOfLife) sceneEnergy(p *game.Player, tiles []SourceTile, height int) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for _, tile := range tiles {
		at := t.scenes.TileFor(t.scenes.Get(p), tile)
		sender.SendGraphic(tolGFXEnergy, height, 0, at.X, at.Y, at.Z)
	}
}

// sceneToTheTop hangs the fade and stage on the line's
// continue: started as the chain was built, a slow reader
// got the fade in before the fade out.
func (t *towerOfLife) sceneToTheTop(event *game.NpcDialogueLineEvent) {
	p := event.Player
	event.After = func() {
		t.scenes.Later(p, 1, func() { t.scenes.FadeWith(p, true, 15, 255) })
		t.scenes.Later(p, 3, func() {
			t.quest.SetStage(p, tolStageUpTop)
			t.scenes.Fade(p, false)
		})
	}
	event.HoldTicks = 3
}

// sceneCreation is the ladder to the top floor at
// tol_prog 10.
func (t *towerOfLife) sceneCreation(p *game.Player) {
	if t.playing[p] != nil {
		return
	}
	state := &tolSceneState{name: "creation", actors: map[int]*game.NPC{}}
	t.playing[p] = state
	t.scenes.Controls(p, true, false)
	p.PerformAnimation(tolAnimClimb, 0)
	t.scenes.Fade(p, true)
	t.scenes.Later(p, 5, func() {
		if t.playing[p] != state {
			return
		}
		exit := tolTopFloorExit
		at := tolTopFloorArrival
		state.scene = t.scenes.Open(p, "creation", tolTopFloorBounds, SceneRules{},
			OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 325, SourceChunkY: 396, Size: 13},
				At:       &at, Exit: &exit,
			})
		t.scenes.Controls(p, true, true)
		t.scenes.HideTabs(p)
		t.scenes.Face(p, tolCageTile)
		face := tolCageTile
		for _, actor := range tolStillActors {
			state.actors[actor.id] = t.scenes.Actor(state.scene, actor.id, actor.tile, &face)
		}
		t.scenes.Later(state.scene, 1, func() {
			t.scenes.Camera(p, CameraTile{X: 2632, Y: 3231, Height: 1450},
				CameraTile{X: 2651, Y: 3219, Height: 300}, tolRate(100))
		})
		t.scenes.Later(state.scene, 6, func() {
			t.scenes.Fade(p, false)
			t.sceneCameraMove(p, SourceTile{X: 2663, Y: 3231, Z: 3}, 1450, 4)
		})
		t.scenes.Later(state.scene, 11, func() {
			t.sceneCameraMove(p, SourceTile{X: 2663, Y: 3207, Z: 3}, 1450, 4)
		})
		t.scenes.Later(state.scene, 16, func() {
			t.sceneCameraMove(p, SourceTile{X: 2647, Y: 3207, Z: 3}, 1450, 4)
		})
		t.scenes.Later(state.scene, 21, func() {
			t.scenes.Camera(p, CameraTile{X: 2642, Y: 3211, Height: 1275},
				CameraTile{X: 2650, Y: 3218, Height: 25}, tolRate(4))
			t.rt.startTranscript(p, tolEffigyStillNPC, tolPage, tolCreationVariant, nil)
		})
	})
}

func (t *towerOfLife) sceneSummon(p *game.Player, state *tolSceneState) {
	for _, id := range []int{tolEffigyStillNPC, tolTransStillNPC, tolCurrStillNPC} {
		if actor := state.actors[id]; actor != nil {
			actor.PerformAnimation(tolAnimPushMagic, 0)
		}
	}
	t.scenes.Later(state.scene, 3, func() {
		t.sceneEnergy(p, tolSummonTiles, 126)
		tolSound(p, tolSoundAppear, 0)
	})
	t.scenes.Later(state.scene, 7, func() {
		face := SourceTile{X: 2648, Y: 3216, Z: 3}
		state.homunculus = t.scenes.Actor(state.scene, tolHomunculusStill,
			SourceTile{X: 2648, Y: 3217, Z: 3}, &face)
		if state.homunculus != nil {
			state.homunculus.PerformAnimation(tolAnimSummon, 0)
		}
		t.sceneCameraMove(p, SourceTile{X: 2642, Y: 3218, Z: 3}, 1275, 1)
	})
}

func (t *towerOfLife) sceneBlast(p *game.Player, state *tolSceneState) {
	if state.homunculus != nil {
		state.homunculus.PerformGraphic(tolGFXMagic, 102, 0)
		state.homunculus.PerformAnimation(tolAnimBreak, 0)
	}
	tolSound(p, tolSoundExplode, 0)
	tolSound(p, tolSoundBreakCage, 0)
	for _, wave := range tolBlastWaves {
		wave := wave
		t.scenes.Later(state.scene, wave.ticks, func() {
			t.sceneEnergy(p, wave.tiles, 80)
		})
	}
}

func (t *towerOfLife) sceneFlee(event *game.NpcDialogueLineEvent, state *tolSceneState) {
	p := event.Player
	event.Before = func() { tolSound(p, tolSoundExplode, 0) }
	event.After = func() {
		if t.playing[p] != state {
			return
		}
		t.scenes.Later(p, 1, func() { t.scenes.Fade(p, true) })
		t.scenes.Later(p, 4, func() {
			t.scenes.End(p, false)
			t.scenes.Place(p, SourceTile{X: tolTopFloorExit.X, Y: tolTopFloorExit.Y, Z: tolTopFloorExit.Z})
			t.scenes.Controls(p, true, true)
		})
		t.scenes.Later(p, 6, func() {
			if t.playing[p] != state {
				return
			}
			t.quest.SetStage(p, tolStageCreated)
			t.endPlaying(p)
			t.scenes.Fade(p, false)
		})
	}
	event.HoldTicks = 6
}

// sceneLine runs the playing scene's line hooks; true
// when a scene is playing (the line is the scene's).
func (t *towerOfLife) sceneLine(event *game.NpcDialogueLineEvent) bool {
	p, text := event.Player, event.Text
	state := t.playing[p]
	if state == nil {
		return false
	}
	if state.name == "scare" {
		t.scareLine(event, state)
		return true
	}
	if state.name != "creation" || state.scene == nil {
		return true
	}
	sounds := func(ids ...int) func() {
		return func() {
			for _, id := range ids {
				tolSound(p, id, 0)
			}
		}
	}
	switch {
	case strings.HasPrefix(text, "It begins!"):
		event.After = func() { t.sceneSummon(p, state) }
		event.HoldTicks = 12
	case text == "It's alive!":
		event.Before = func() {
			t.scenes.Camera(p, CameraTile{X: 2649, Y: 3224, Height: 1275},
				CameraTile{X: 2649, Y: 3218, Height: 25}, tolRate(1))
		}
	case strings.HasPrefix(text, "Nwwooo!") || strings.HasPrefix(text, "Where me?") ||
		strings.HasPrefix(text, "Whyeee cage?"):
		event.Before = sounds(tolSoundCry)
	case strings.HasPrefix(text, "This is terrible"):
		event.Before = func() { t.sceneCameraMove(p, SourceTile{X: 2654, Y: 3218, Z: 3}, 1275, 1) }
	case text == "Silence, creature!":
		event.Before = func() { t.sceneCameraMove(p, SourceTile{X: 2646, Y: 3213, Z: 3}, 1275, 1) }
	case strings.HasPrefix(text, "Stop this!"):
		event.Before = func() { t.sceneCameraMove(p, SourceTile{X: 2645, Y: 3222, Z: 3}, 1275, 1) }
	case text == "Arghhh!":
		event.Before = func() {
			t.scenes.Camera(p, CameraTile{X: 2653, Y: 3222, Height: 975},
				CameraTile{X: 2649, Y: 3218, Height: 150}, tolRate(1))
		}
	case text == "Oh no...":
		event.Before = func() { t.sceneBlast(p, state) }
	case strings.HasPrefix(text, "Get out of the tower"):
		event.Before = func() {
			t.sceneCameraMove(p, SourceTile{X: 2644, Y: 3222, Z: 3}, 975, 1)
			tolSound(p, tolSoundExplode, 0)
		}
	case text == "Run away!":
		event.Before = func() {
			tolSendVarbit(p, tolVarbitCageState, 0)
			tolSound(p, tolSoundExplode, 0)
		}
	case text == "Flee for your lives!":
		t.sceneFlee(event, state)
	}
	return true
}

// sceneScare: Effigy at tol_prog 16, a cutscene on the
// ground floor. False when a scene already plays.
func (t *towerOfLife) sceneScare(p *game.Player) bool {
	if t.playing[p] != nil {
		return false
	}
	t.playing[p] = &tolSceneState{name: "scare"}
	t.scenes.Controls(p, true, true)
	t.scenes.HideTabs(p)
	t.scenes.Camera(p, CameraTile{X: 2641, Y: 3213, Height: 650},
		CameraTile{X: 2639, Y: 3220, Height: 25}, tolRate(100))
	return true
}

func (t *towerOfLife) scareLine(event *game.NpcDialogueLineEvent, state *tolSceneState) {
	p, text := event.Player, event.Text
	switch {
	case text == "Boo.":
		event.Before = func() {
			tolSendVarbit(p, tolVarbitHomonPres, 1)
			tolSound(p, tolSoundBoo, 0)
		}
	case strings.HasPrefix(text, "Me look dungeon"):
		event.After = func() {
			if t.playing[p] != state {
				return
			}
			t.scenes.Fade(p, true)
			t.scenes.Later(p, 3, func() {
				if t.playing[p] != state {
					return
				}
				t.quest.SetStage(p, tolStageScared)
				tolSendVarbit(p, tolVarbitHomonPres, 0)
				t.endPlaying(p)
				t.scenes.Fade(p, false)
			})
		}
		event.HoldTicks = 3
	}
}

func (t *towerOfLife) sceneLogout(p *game.Player) {
	if t.playing[p] == nil {
		return
	}
	t.scenes.Cancel(p)
	if t.scenes.Get(p) != nil {
		t.scenes.End(p, true)
	}
	delete(t.playing, p)
}

func (t *towerOfLife) sceneDied(p *game.Player) {
	if t.playing[p] == nil {
		return
	}
	t.scenes.Cancel(p)
	if t.scenes.Get(p) != nil {
		t.scenes.End(p, false)
	}
	tolSendVarbit(p, tolVarbitHomonPres, 0)
	t.endPlaying(p)
	t.scenes.CloseFade(p)
}

// ---- journal ----

func tolRed(text string) string  { return "<col=800000>" + text }
func tolBlue(text string) string { return "<col=000080>" + text }
func tolStr(text string) string  { return "<str>" + text }

func (t *towerOfLife) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by talking to " + tolRed("Effigy") + " " + tolBlue("at the tower south-"),
			tolBlue("east of Ardougne."),
			"",
			"I need a " + tolRed("Construction level of 10") + tolBlue(" to begin."),
		}
	}
	lines := []string{
		tolStr("I can start this quest by talking to Effigy at the tower south-"),
		tolStr("east of Ardougne."),
	}
	if stage == tolStageStarted {
		return append(lines,
			tolRed("Effigy ")+tolBlue("told me the tower has ceased construction because of"),
			tolBlue("the builders' strike. Hopefully, talking to")+tolRed(" Bonafido ")+tolBlue(", the head"),
			tolBlue("builder, will sort things out."))
	}
	lines = append(lines,
		tolStr("Effigy told me the tower has ceased construction because of"),
		tolStr("the builders' strike. Hopefully, talking to Bonafido, the head"),
		tolStr("builder, will sort things out."))
	outfit := []struct {
		flag, item int
		words      string
	}{
		{tolFlagHat, tolHardHatItem, "A hardhat."},
		{tolFlagShirt, tolShirtItem, "A shirt."},
		{tolFlagTrousers, tolTrousersItem, "Some trousers."},
		{tolFlagBoots, tolBootsItem, "A pair of boots."},
	}
	if stage == tolStageOutfit {
		lines = append(lines,
			tolRed("Bonafido ")+tolBlue("says I can go into the tower if I dress up like a"),
			tolBlue("builder before speaking with him again. The other ")+tolRed("builders"),
			tolRed("around the tower")+tolBlue(" should be able to help me find:"),
			"")
		all := true
		for _, piece := range outfit {
			got := t.hasFlag(p, piece.flag) || tolHasOutfitPiece(p, piece.item)
			if !got {
				all = false
			}
			if got {
				lines = append(lines, tolStr(piece.words))
			} else {
				lines = append(lines, tolRed(piece.words))
			}
		}
		const wear = "I must be wearing all my outfit to enter the tower."
		if all {
			lines = append(lines, tolStr(wear))
		} else {
			lines = append(lines, tolRed(wear))
		}
		return lines
	}
	lines = append(lines,
		tolStr("Bonafido says I can go into the tower if I dress up like a"),
		tolStr("builder. I should be able to find some clothing around the"),
		tolStr("tower."))
	kit := []string{
		"I got my kit together and passed an initiation ritual. Time to",
		"venture into the tower!",
	}
	if stage == tolStageBuilder {
		lines = append(lines, tolBlue(kit[0]),
			tolBlue("venture into the ")+tolRed("tower")+tolBlue("!"))
	} else {
		lines = append(lines, tolStr(kit[0]), tolStr(kit[1]))
	}
	for _, piece := range outfit {
		lines = append(lines, tolStr(piece.words))
	}
	lines = append(lines, tolStr("I must be wearing all my outfit to enter the tower."))
	if stage == tolStageBuilder {
		return lines
	}
	if stage == tolStageEntered {
		lines = append(lines,
			tolBlue("This place is amazing! Time to fix things and then tell ")+tolRed("Effigy")+tolBlue("."))
		for _, machine := range []struct{ key, name, last string }{
			{"pressure", "pressure machine", "configure the pressure machine"},
			{"pipe", "pipe machine", "configure the pipe machine"},
			{"cage", "cage", "finish the cage"},
		} {
			progress := t.machineProgress(p, machine.key)
			if progress < tolMachineBuilt {
				continue
			}
			lines = append(lines, tolStr(" - I need to fix the "+machine.name+"."))
			if progress >= tolMachineWorking {
				lines = append(lines, tolStr(" - I need to "+machine.last+"."))
			} else {
				lines = append(lines, tolBlue(" - I need to "+machine.last+"."))
			}
		}
		return lines
	}
	lines = append(lines, tolStr("This place is amazing! Time to fix things and tell Effigy."))
	told := []string{
		"I told Effigy about fixing the tower and he ran inside. I should",
		"go look for him.",
	}
	if stage == tolStageUpTop {
		return append(lines, tolBlue(told[0]), tolBlue(told[1]))
	}
	lines = append(lines, tolStr(told[0]), tolStr(told[1]))
	if stage == tolStageCreated {
		return append(lines,
			tolBlue("I saw the creation of life! The ")+tolRed("alchemists")+tolBlue(" ran outside - best I"),
			tolBlue("go talk to them."))
	}
	lines = append(lines,
		tolStr("I saw the creation of life! The alchemists ran outside - best I"),
		tolStr("go talk to them."))
	if stage >= tolStageComplete {
		return append(lines,
			tolStr("I helped the Homunculus order its mind, and it scared the"),
			tolStr("alchemists away. I met it in the dungeon below the tower."),
			"", "<col=ff0000>QUEST COMPLETE!")
	}
	if stage <= tolStageMind {
		return append(lines,
			tolBlue("Effigy wants me to talk to the ")+tolRed("Homunculus")+tolBlue(" at the top of"),
			tolBlue("the tower and help it make sense of its mind."))
	}
	if stage == tolStageMindFixed {
		return append(lines,
			tolBlue("The Homunculus's mind is in order. I should speak to ")+tolRed("Effigy")+tolBlue("."))
	}
	return append(lines,
		tolBlue("The Homunculus scared the alchemists away. I should meet it in"),
		tolBlue("the ")+tolRed("dungeon")+tolBlue(" below the tower."))
}

// ---- login / state ----

// migrate moves saves from before tol_prog's scale (their
// stages 2-16 and flags) onto it, once.
func (t *towerOfLife) migrate(p *game.Player) {
	if p81Attr(p, tolStageScaleAttr) == 1 {
		return
	}
	p.SetAttribute(tolStageScaleAttr, 1)
	old := t.stage(p)
	if old <= 2 {
		return
	}
	entered := t.hasFlag(p, tolFlagOldEntered)
	scared := t.hasFlag(p, tolFlagOldScared)
	moved := map[int]int{
		3: tolStageOutfit, 6: tolStageEntered, 8: tolStageUpTop,
		11: tolStageCreated, 12: tolStageHelping, 16: tolStageComplete,
	}
	if entered {
		moved[4] = tolStageEntered
	} else {
		moved[4] = tolStageBuilder
	}
	if scared {
		moved[14] = tolStageScared
	} else {
		moved[14] = tolStageMindFixed
	}
	if value, ok := moved[old]; ok {
		p.SetAttribute(stageAttribute(t.quest.Key()), value)
		if value >= tolStageMindFixed && value < tolStageComplete {
			p.SetAttribute(tolMindAlignAttr, tolMindLogic)
		} else {
			p.SetAttribute(tolMindAlignAttr, 0)
		}
	}
}

// reconcileState puts sibling attributes back after a
// quest reset (or an old save).
func (t *towerOfLife) reconcileState(p *game.Player) {
	stage := t.stage(p)
	if stage < tolStageEntered {
		for _, machine := range tolMachines {
			p.SetAttribute(tolMachineAttr[machine], tolMachineUnfinished)
		}
		t.resetPuzzles(p)
	}
	if stage < tolStageOutfit {
		for _, flag := range []int{tolFlagHat, tolFlagShirt, tolFlagTrousers, tolFlagBoots} {
			t.clearFlag(p, flag)
		}
	} else {
		for _, piece := range []struct{ flag, item int }{
			{tolFlagHat, tolHardHatItem}, {tolFlagShirt, tolShirtItem},
			{tolFlagTrousers, tolTrousersItem}, {tolFlagBoots, tolBootsItem},
		} {
			if !tolHasOutfitPiece(p, piece.item) {
				t.clearFlag(p, piece.flag)
			}
		}
	}
	if stage < tolStageMind || stage >= tolStageComplete {
		p.SetAttribute(tolMindAlignAttr, 0)
	}
	if stage < tolStageScared {
		t.clearFlag(p, tolFlagTrapdoor)
	}
}

func (t *towerOfLife) restoreVarbits(p *game.Player) {
	stage := t.stage(p)
	tolSendVarbit(p, tolVarbitStage, stage)
	for _, machine := range tolMachines {
		tolSendVarbit(p, tolMachineProgressVarbit[machine], t.machineProgress(p, machine))
		tolSendVarbit(p, tolMachineExaminedVarbit[machine],
			tolBoolInt(t.hasFlag(p, tolMachineExaminedFlag[machine])))
	}
	cageState := 0
	if t.machineProgress(p, "cage") >= tolMachineWorking && stage < tolStageCreated {
		cageState = 1
	}
	tolSendVarbit(p, tolVarbitCageState, cageState)
	tolSendVarbit(p, tolVarbitMind, t.mindAlign(p))
	tolSendVarbit(p, tolVarbitHomonPres, 0)
	tolSendVarbit(p, tolVarbitTrapdoor, tolBoolInt(t.hasFlag(p, tolFlagTrapdoor)))
	tolSendVarbit(p, tolVarbitNoFing, tolBoolInt(t.hasFlag(p, tolFlagNoFingers)))
	t.restorePuzzles(p)
}

func (t *towerOfLife) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil {
		return
	}
	t.migrate(p)
	t.reconcileState(p)
	t.rt.refreshQuestList(p, false)
	t.restoreVarbits(p)
}

func (t *towerOfLife) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	if p == nil {
		return
	}
	delete(t.building, p)
	t.sceneLogout(p)
	delete(t.mindTalk, p)
}

func (t *towerOfLife) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event.Player != nil {
		t.sceneDied(event.Player)
	}
}

func registerTowerOfLife(rt *runtime, api *plugins.Api) *towerOfLife {
	t := &towerOfLife{
		rt: rt, api: api,
		random:          rand.Float64,
		gunsDrink:       map[*game.Player]string{},
		pendingQuestion: map[*game.Player]int{},
		mindTalk:        map[*game.Player]*tolMindTalk{},
		busy:            map[*game.Player]bool{},
		building:        map[*game.Player]string{},
		openPuzzle:      map[*game.Player]string{},
		playing:         map[*game.Player]*tolSceneState{},
	}
	t.scenes = NewQuestScenes(api, SceneOptions{
		RecoveryAttribute: tolSceneExitAttr,
		OnEnd:             t.sceneEnded,
	})
	api.PersistAttribute(tolFlagsAttr, 0)
	api.PersistAttribute(tolPressureAttr, 0)
	api.PersistAttribute(tolPipeAttr, 0)
	api.PersistAttribute(tolCageAttr, 0)
	api.PersistAttribute(tolMindAlignAttr, 0)
	api.PersistAttribute(tolStageScaleAttr, 0)
	api.PersistAttribute(tolPressurePuzzle, nil)
	api.PersistAttribute(tolPipePuzzle, nil)
	api.PersistAttribute(tolCagePuzzle, nil)
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tower_of_life",
		Name:            tolPage,
		VarpID:          tolVarp,
		HasVarp:         true,
		VarbitID:        tolVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(tolStageStarted),
		CompletionValue: intPtr(tolStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillConstruction, Amount: 1000, Label: "Construction"},
			{SkillID: game.SkillCrafting, Amount: 500, Label: "Crafting"},
			{SkillID: game.SkillThieving, Amount: 500, Label: "Thieving"},
		},
		OtherRewards: []string{"Creature Creation Access"},
		ScrollItemID: intPtr(tolShirtItem),
		BuildJournal: t.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillConstruction, 1000)
			p.Skills().AddExperiences(game.SkillCrafting, 500)
			p.Skills().AddExperiences(game.SkillThieving, 500)
		},
	})

	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", t.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnCustomEvent("interface:close", t.protectSceneInterfaceClose)
	api.OnCustomEvent("player:world-input", t.protectSceneWorldInput)
	api.OnNpcInteraction("'No fingers'", map[string]plugins.NpcInteractionHandler{
		"Pickpocket": t.pickpocketNoFingers,
	})
	api.OnObjectInteraction(t.handleObjectInteraction)
	api.OnInterfaceActionButton(tolPuzzleButtons(), t.handlePuzzleButton)
	api.OnCustomEvent("interface:closed", t.handlePuzzleClosed)
	api.OnCustomEvent("door:toggle", t.handleTowerDoorToggle)
	api.OnCustomEvent("door:toggle", t.handleTrapdoorToggle)
	api.OnCustomEvent("ladders:climb", t.handleClimbClaim)
	api.OnItemOnNpc(t.handleItemOnNpc, nil)
	api.OnPlayerLogin(t.handleLogin)
	api.OnPlayerLogout(t.handleLogout)
	api.OnPlayerDeath(t.handlePlayerDeath)
	return t
}
