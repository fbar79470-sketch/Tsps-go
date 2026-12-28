package quests

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Goblin Diplomacy (GoblinDiplomacy.Quest.js, 679
// lines), as live plays it: revision 242 capture
// 20261112T150929-5ab63b4 (the start, the orange, blue
// and brown fittings and the reward) and the OSRS Wiki
// transcript. Words come from npc-dialogues.json; this
// file supplies the generals'/Grubfoot variant
// selector, the armour condition answers, the start
// line, the mid-quest general talk menu (built from
// the transcript page's start variant + branches, the
// loadTranscripts read), the armour hand-ins, the
// fitting scene on the batch-0 QuestScenes factory
// (instance copy of the hut chunks, generals + Grubfoot
// actors, curtain changing sequence, camera, tabs,
// scene varbits/varps), dye mixing/dyeing, and the
// village crates.
//
// The fitting actors/locs/seqs and the scene
// varbits/varps resolve by cache gameval name through
// the runtime seam (CacheDefinitions.getNpcId and
// friends upstream), throwing as upstream's gameval()
// does when a name is missing.

const (
	goblinMainVarbit     = 2378
	goblinGrubfootVarbit = 13594
	// Saved while a fitting plays: the tile the player
	// comes back to after a logout or a server stop
	// inside it (the scene factory's recovery attribute).
	goblinSceneExitAttribute = "goblin-diplomacy:scene-exit"
	// The old dressing room's marker; a save made inside
	// it is put back outside the hut once.
	goblinLegacySceneAttribute = "goblin-diplomacy:cutscene"
	goblinCratesAttribute      = "goblin-diplomacy:crates"

	goblinStageStarted        = 1
	goblinStageOrangeRejected = 3
	goblinStageBlueRejected   = 4
	goblinStageBrownAccepted  = 5
	goblinStageComplete       = 6

	generalBentnozeNPCID  = 669
	generalWartfaceNPCID  = 670
	generalBentnoze7NPCID = 11249
	generalWartface7NPCID = 11250

	orangeGoblinMailID = 286
	blueGoblinMailID   = 287
	goblinMailID       = 288
	redDyeID           = 1763
	yellowDyeID        = 1765
	blueDyeID          = 1767
	orangeDyeID        = 1769
	goldBarID          = 2357

	goblinCraftingXP       = 200
	goblinCompletionJingle = 153
	goblinCrateSound       = 2581
	goblinFadeCycles       = 25
	// Script 948's length in this scene's fades; the
	// draw-distance settings script live runs as the
	// override goes on and off.
	goblinDrawDistanceScript = 6021
	goblinWalkBackTicks      = 6

	goblinStartHook         = "quest:goblin-diplomacy:start"
	goblinCompleteStepID    = "QqWnqy"
	goblinPageQuest         = "Goblin Diplomacy"
	goblinPageGrubfoot      = "Grubfoot"
	goblinVariantStart      = "starting-off-talking-to-general-wartface-or-general-bentnoze"
	goblinVariantOrange     = "showing-the-generals-different-goblin-armours-orange-painted-goblin-armour"
	goblinVariantBlue       = "showing-the-generals-different-goblin-armours-blue-painted-goblin-armour"
	goblinVariantBrown      = "showing-the-generals-different-goblin-armours-brown-painted-goblin-armour"
	goblinVariantGrubAfter  = "standard-dialogue-after-goblin-diplomacy"
	goblinVariantGrubBlue   = "showing-the-generals-different-goblin-armours-blue-painted-goblin-armour-talking-to-grubfoot"
	goblinVariantGrubOrange = "showing-the-generals-different-goblin-armours-orange-painted-goblin-armour-talking-to-grubfoot"
	goblinVariantGrubStart  = "starting-off-talking-to-grubfoot"
)

var goblinLegacySceneExit = game.Location{X: 2957, Y: 3509, Z: 0}

var goblinGrubfootNPCIDs = map[int]bool{671: true, 672: true, 673: true}

var goblinGeneralNPCIDs = map[int]bool{
	generalBentnozeNPCID: true,
	generalWartfaceNPCID: true,
}

// Every goblin mail colour dyes orange or blue.
var goblinMailItemIDs = map[int]bool{
	goblinMailID: true, orangeGoblinMailID: true, blueGoblinMailID: true,
	9054: true, 9057: true, 9056: true, 9058: true, 9055: true, 26567: true,
}

// The village crates that hold spare goblin mail, in
// attribute-bit order.
var goblinMailCrateIDs = []int{16559, 16560, 16561}

// Condition step ids of the "showing the generals ...
// armour" hand-ins and wrong-colour answers.
var goblinHandInStepIDs = map[string]bool{"mZ3adF": true, "bypXXZ": true, "IEyrMp": true}
var goblinWrongColourStepIDs = map[string]bool{"wrZYpt": true, "HPfEZV": true, "M4wLnN": true}

var goblinSceneStartStepIDs = map[string]bool{"tpOU6M": true, "W3sSt5": true, "qn3xcl": true}
var goblinSceneEndStepIDs = map[string]bool{"C7D_Q0": true, "0v3cKx": true, goblinCompleteStepID: true}
var goblinSceneChangeStepIDs = map[string]bool{"7xpvaw": true, "UNwweE": true}

// The transcript's own questions, as the menu shows
// them once the quest is under way (capture ticks 224
// and 262: the hand-in first when the armour is
// carried, then these; "Do you want me to pick an
// armour colour for you?" is gone).
var goblinMenuQuestions = []string{
	"Why are you arguing about the colour of your armour?",
	"Wouldn't you prefer peace?",
	"I'll leave you to it.",
}

// Lines the generals turn to the player for, and the
// player to Wartface (ticks 213, 247, 286).
var goblinVerdictLines = map[string]bool{
	"Human! Get us blue armour!":                                      true,
	"Human! Get us brown armour!":                                     true,
	"Thank you for sorting out argument, human. You have reward now.": true,
}

// ---- the fitting, as the capture plays it (ticks
// 188-217, 227-251, 265-290) ----

// The scene is a copy of the 3 x 3 chunks from 2944,
// 3504 (rebuild_region at ticks 189, 228, 266).
var goblinSceneInstance = SceneInstance{SourceChunkX: 368, SourceChunkY: 438, Size: 3}
var goblinSceneBounds = []SceneBounds{{MinX: 2944, MaxX: 2967, MinY: 3504, MaxY: 3527, Z: 0}}

var (
	goblinPlayerTile       = SourceTile{X: 2957, Y: 3513, Z: 0}
	goblinPlayerFaces      = SourceTile{X: 2955, Y: 3511}
	goblinGeneralsFace     = SourceTile{X: 2953, Y: 3511}
	goblinWartfaceTile     = SourceTile{X: 2958, Y: 3511}
	goblinGrubfootTile     = SourceTile{X: 2954, Y: 3511, Z: 0}
	goblinGrubfootFaces    = SourceTile{X: 2956, Y: 3511}
	goblinGrubfootAnswers  = SourceTile{X: 2957, Y: 3511, Z: 0}
	goblinCurtainTile      = SourceTile{X: 2953, Y: 3511}
	goblinInFrontOfCurtain = SourceTile{X: 2954, Y: 3511}
	goblinOutOfCurtain     = SourceTile{X: 2955, Y: 3511}
)

// The generals face the curtain until the fitting is
// judged, then the player; the player then faces
// Wartface.
var goblinGenerals = []struct {
	name string
	tile SourceTile
}{
	{"general_bentnoze_red_noop", SourceTile{X: 2958, Y: 3512, Z: 0}},
	{"general_wartface_green_noop", SourceTile{X: 2958, Y: 3511, Z: 0}},
}

// Grubfoot wears the armour of the stage he is shown
// at, and the armour handed over after.
var goblinGrubfootLooks = map[int][2]string{
	goblinStageStarted:        {"catwalk_goblin_brown_noop", "catwalk_goblin_orange_noop"},
	goblinStageOrangeRejected: {"catwalk_goblin_orange_noop", "catwalk_goblin_blue_noop"},
	goblinStageBlueRejected:   {"catwalk_goblin_blue_noop", "catwalk_goblin_brown_noop"},
}

// The copy's cave entrance and hut doors are their
// op-less variants (loc_add_change at ticks 189, 228,
// 266).
var goblinSceneLocs = []struct {
	name string
	x, y int
	typ  int
	face int
}{
	{"xmas20_goblin_cave_entrance_noop", 2947, 3506, 10, 3},
	{"goblin_outpost_poordoor_double_inner_noop", 2957, 3509, 0, 1},
	{"goblin_outpost_poordoor_doubler_inner_noop", 2958, 3509, 0, 1},
}

var (
	goblinCameraMove  = CameraTile{X: 2961, Y: 3514, Height: 450}
	goblinCameraLook  = CameraTile{X: 2957, Y: 3512, Height: 150}
	goblinCameraRates = CameraRates{Rate: 232, Rate2: 232}
)

const (
	goblinCurtainOpen    = "curtain_open"
	goblinCurtainClosing = "curtain_closing"
)

// Ticks after Grubfoot is back at the curtain: [tick,
// step] (orange 194-205, blue 233-244, brown 272-283).
var goblinChanging = []struct {
	tick int
	step string
}{
	{1, "face-curtain"}, {2, "open"}, {3, "in"}, {4, "face-out"}, {4, "close"},
	{8, "change"}, {8, "open"}, {9, "out"}, {10, "out-again"}, {10, "close"}, {11, "speak"},
}

// The cutscene's own client state, set with
// cutscene_status and cleared with it (ticks 189 /
// 216).
var goblinSceneVarbits = []struct {
	name  string
	value int
}{{"fov_clamp", 3}, {"draw_distance_max_override", 1}}
var goblinSceneVarps = []struct {
	name  string
	value int
}{{"option_areasounds_override", 30}, {"areasounds_override", 1}}

// goblinDiplomacy is the Goblin Diplomacy content
// state.
type goblinDiplomacy struct {
	rt       *runtime
	api      *plugins.Api
	quest    *Quest
	scenes   *QuestScenes
	fittings map[*game.Player]*goblinFitting
	// randFloat picks the generals' opening line
	// (Math.random upstream); tests pin it.
	randFloat func() float64
}

// goblinFitting is one playing armour fitting.
type goblinFitting struct {
	stage    int
	npcID    int
	variant  string
	exit     game.Location
	scene    *Scene
	grubfoot *game.NPC
	finished bool
}

// goblinSender is the session surface the fitting
// sends through beyond the scene factory's own.
type goblinSender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendInterfaceScript(scriptID int)
	SendCameraUnlock(unlock bool)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendPacket(packet []byte)
	SendSound(soundID, volume, delay int)
	SendInterfaceRemoval()
}

func goblinSenderOf(p *game.Player) goblinSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(goblinSender)
	return sender
}

func goblinHas(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

// gameval resolves a cache gameval name, throwing as
// upstream's gameval() does when it is missing.
func (g *goblinDiplomacy) gameval(kind, name string) int {
	if id, ok := g.rt.gamevalID(kind, name); ok {
		return id
	}
	panic(fmt.Sprintf("Goblin Diplomacy: no %s %s in the cache.", kind, name))
}

// journal renders the journal lines by stage
// (buildJournal).
func (g *goblinDiplomacy) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= goblinStageComplete {
		return []string{
			"<str>I helped the Goblin Generals choose brown armour.</str>",
			"<str>The goblins have stopped arguing about colours.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= goblinStageBlueRejected {
		return []string{
			"<str>The generals rejected orange and blue armour.</str>",
			"They now want to try the original <col=800000>brown goblin mail</col>.",
		}
	}
	if stage >= goblinStageOrangeRejected {
		return []string{
			"<str>The generals rejected orange armour.</str>",
			"They now want a suit of <col=800000>blue goblin mail</col>.",
		}
	}
	if stage >= goblinStageStarted {
		return []string{
			"The Goblin Generals want a suit of",
			"<col=800000>orange goblin mail</col> to test on Grubfoot.",
			"Goblin mail can be found in crates around the village.",
			"<col=800000>Aggie</col> in Draynor Village knows about dyes.",
		}
	}
	return []string{
		"I can start this quest by speaking to either",
		"<col=800000>Goblin General</col> in the hut at",
		"<col=800000>Goblin Village</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// reward grants the Crafting XP (reward; the gold bar
// rides the definition's RewardItemID).
func (g *goblinDiplomacy) reward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillCrafting, goblinCraftingXP)
	}
}

// selectVariant picks the clicked NPC's conversation
// by stage (selectVariant).
func (g *goblinDiplomacy) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := g.quest.GetStage(ctx.Player)
	if goblinGeneralNPCIDs[ctx.NpcID] {
		switch stage {
		case goblinStageStarted:
			return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantOrange)
		case goblinStageOrangeRejected:
			return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantBlue)
		case goblinStageBlueRejected:
			return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantBrown)
		}
		// Before the start, and after completion: the
		// Wiki's "Talking to the Generals again" is the
		// same conversation as the start.
		return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantStart)
	}
	if goblinGrubfootNPCIDs[ctx.NpcID] {
		switch {
		case stage >= goblinStageBrownAccepted:
			return plugins.DialogueVariantOnPage(goblinPageGrubfoot, goblinVariantGrubAfter)
		case stage == goblinStageBlueRejected:
			return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantGrubBlue)
		case stage == goblinStageOrangeRejected:
			return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantGrubOrange)
		}
		return plugins.DialogueVariantOnPage(goblinPageQuest, goblinVariantGrubStart)
	}
	return nil
}

// answerCondition answers the "showing the generals
// ... armour" prose conditions from carried mail
// (answerCondition).
func (g *goblinDiplomacy) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !goblinGeneralNPCIDs[event.NpcID] {
		return nil
	}
	value := strings.ToLower(event.Text)
	orange := goblinHas(event.Player, orangeGoblinMailID)
	blue := goblinHas(event.Player, blueGoblinMailID)
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "non-orange"):
		return answer(!orange)
	case strings.Contains(value, "non-blue"):
		return answer(!blue)
	case strings.Contains(value, "orange-painted"):
		return answer(orange)
	case strings.Contains(value, "blue-painted"):
		return answer(blue)
	case strings.Contains(value, "orange dye on the goblin mail"):
		return answer(false)
	case strings.Contains(value, "blue dye on the goblin mail"):
		return answer(false)
	case strings.Contains(value, "a painted goblin armour"):
		return answer(orange || blue)
	case strings.Contains(value, "uses regular goblin armour"):
		return answer(goblinHas(event.Player, goblinMailID))
	}
	return nil
}

// handleStartHook is the start menu's hook: acceptance
// is recorded with "Yep, bring us orange armour", after
// the first two lines (handleStartHook is a no-op
// upstream; the line handler does the work).
func (g *goblinDiplomacy) handleStartHook(payload any) {
}

// fittingStage reports whether the player's stage has
// a fitting to play: orange, blue or brown wanted.
// Brown accepted (the tick before completion) has none.
func (g *goblinDiplomacy) fittingStage(player *game.Player) bool {
	_, ok := goblinGrubfootLooks[g.quest.GetStage(player)]
	return ok
}

func (g *goblinDiplomacy) armourFor(player *game.Player) int {
	switch g.quest.GetStage(player) {
	case goblinStageStarted:
		return orangeGoblinMailID
	case goblinStageOrangeRejected:
		return blueGoblinMailID
	}
	return goblinMailID
}

func (g *goblinDiplomacy) armourVariant(player *game.Player) string {
	switch g.quest.GetStage(player) {
	case goblinStageStarted:
		return goblinVariantOrange
	case goblinStageOrangeRejected:
		return goblinVariantBlue
	}
	return goblinVariantBrown
}

// handInSteps is the hand-in condition's body in one
// armour variant (handInSteps).
func (g *goblinDiplomacy) handInSteps(variant string) []definition.DialogueStep {
	record := g.rt.transcriptRecord(goblinPageQuest)
	if record == nil {
		return nil
	}
	for _, step := range record.Variants[variant] {
		if goblinHandInStepIDs[step.ID] {
			return step.Steps
		}
	}
	return nil
}

// handleAction runs the fitting scene's dialogue
// actions (handleDialogueAction).
func (g *goblinDiplomacy) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !goblinGeneralNPCIDs[event.NPCID] {
		return
	}
	if goblinSceneStartStepIDs[event.StepID] {
		g.startScene(event)
		return
	}
	fitting := g.fittings[event.Player]
	if goblinSceneChangeStepIDs[event.StepID] && fitting != nil {
		event.Handled = true
		g.changeArmour(event.Player, fitting, event.StepID)
	} else if goblinSceneEndStepIDs[event.StepID] {
		event.Handled = true
		g.finishScene(event.Player, fitting)
	}
}

// handleLine records acceptance, binds the fitting's
// chatheads, and choreographs its lines (handleLine).
func (g *goblinDiplomacy) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !goblinGeneralNPCIDs[event.NPCID] {
		return
	}
	player := event.Player
	if event.Text == "Yep, bring us orange armour." && g.quest.GetStage(player) == 0 {
		event.Before = func() {
			if g.quest.GetStage(player) != 0 {
				return
			}
			g.quest.SetStage(player, goblinStageStarted)
			player.SendMessage("You've started a new quest: <col=081190>Goblin Diplomacy</col>")
		}
		if goblinHas(player, orangeGoblinMailID) {
			npcID := event.NPCID
			event.After = func() { g.playArmour(player, npcID, nil) }
		}
	}
	fitting := g.fittings[player]
	if fitting == nil || fitting.scene == nil {
		return
	}
	switch event.Step.Speaker {
	case "General Wartface":
		id := generalWartface7NPCID
		event.SpeakerID = &id
	case "General Bentnoze":
		id := generalBentnoze7NPCID
		event.SpeakerID = &id
	case "Grubfoot":
		id := goblinLookOf(fitting.grubfoot)
		event.SpeakerID = &id
	}
	if event.Text == "Yes General Wartface?" {
		event.Before = func() { g.scenes.Walk(fitting.grubfoot, goblinGrubfootAnswers) }
	}
	if goblinVerdictLines[event.Text] {
		event.Before = func() { g.turnToPlayer(player, fitting) }
	}
	// The brown hand-in has no "goes into the changing
	// room" step: he changes once the line is continued.
	if event.Text == "Put on this armour!" && fitting.stage == goblinStageBlueRejected {
		text := event.Text
		event.After = func() { g.changeArmour(player, fitting, text) }
	}
}

// goblinLookOf is the chathead id an actor wears: its
// transformation when set, else its own id (lookOf).
func goblinLookOf(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	return npc.ContentID()
}

// playArmour plays the hand-in (or wrong-colour)
// branch of the wanted armour's variant (playArmour).
// usedItem nil is the talk path.
func (g *goblinDiplomacy) playArmour(player *game.Player, npcID int, usedItem *int) bool {
	wanted := g.armourFor(player)
	return g.rt.startTranscriptSelect(player, npcID, goblinPageQuest, g.armourVariant(player), nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			ids := goblinWrongColourStepIDs
			if usedItem == nil || *usedItem == wanted {
				ids = goblinHandInStepIDs
			}
			for _, step := range steps {
				if step.Type == "condition" && ids[step.ID] {
					return step.Steps
				}
			}
			return nil
		})
}

// handleItemOnNpc plays the armour hand-in when mail
// is used on a general (handleItemOnNpc).
func (g *goblinDiplomacy) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !goblinGeneralNPCIDs[event.NpcID] {
		return
	}
	if event.ItemID != orangeGoblinMailID && event.ItemID != blueGoblinMailID && event.ItemID != goblinMailID {
		return
	}
	if !g.fittingStage(event.Player) {
		return
	}
	event.Handled = true
	if !goblinHas(event.Player, event.ItemID) {
		return
	}
	itemID := event.ItemID
	g.playArmour(event.Player, event.NpcID, &itemID)
}

// handleGeneralTalk is talking to a general while the
// quest is under way: one of the start conversation's
// openings, then the menu live shows (capture ticks
// 221-224 and 253-262). False falls through to the
// transcript variant.
func (g *goblinDiplomacy) handleGeneralTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !g.fittingStage(event.Player) {
		return false
	}
	event.Handled = true
	player := event.Player
	record := g.rt.transcriptRecord(goblinPageQuest)
	var prefix []definition.DialogueStep
	if record != nil {
		if start := record.Variants[goblinVariantStart]; len(start) > 0 {
			intros := start[0].Options
			if len(intros) > 0 {
				intro := intros[int(g.randFloat()*float64(len(intros)))%len(intros)].Steps
				end := len(intro)
				for i, step := range intro {
					if step.Type == "choice" || step.Type == "jump" {
						end = i
						break
					}
				}
				prefix = intro[:end]
			}
		}
	}
	variant := g.armourVariant(player)
	menu := g.midQuestMenu(player, variant)
	g.rt.startTranscriptSelect(player, event.NpcID, goblinPageQuest, variant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return append(append([]definition.DialogueStep{}, prefix...), menu)
		})
	return true
}

// midQuestMenu is the menu after the opening. Ours (no
// capture picks a question under way): without the
// armour it is the same menu less the hand-in, and an
// answer comes back to this menu, not to the
// transcript's pre-quest menus that offer to start the
// quest again.
func (g *goblinDiplomacy) midQuestMenu(player *game.Player, variant string) definition.DialogueStep {
	menu := definition.DialogueStep{Type: "choice"}
	record := g.rt.transcriptRecord(goblinPageQuest)
	if goblinHas(player, g.armourFor(player)) {
		if handIn := g.handInSteps(variant); len(handIn) > 0 {
			menu.Options = append(menu.Options, definition.DialogueOptionStep{
				Text:  handIn[0].PlayerText,
				Steps: handIn,
			})
		}
	}
	if record == nil {
		return menu
	}
	var firstMenu *definition.DialogueStep
	if start := record.Variants[goblinVariantStart]; len(start) > 0 {
		for _, option := range start[0].Options {
			for i := range option.Steps {
				step := &option.Steps[i]
				if step.Type != "choice" {
					continue
				}
				for _, inner := range step.Options {
					if inner.Text == goblinMenuQuestions[0] {
						firstMenu = step
					}
				}
			}
		}
	}
	if firstMenu == nil {
		return menu
	}
	for _, text := range goblinMenuQuestions {
		for _, option := range firstMenu.Options {
			if option.Text != text {
				continue
			}
			steps := option.Steps
			if text != goblinMenuQuestions[len(goblinMenuQuestions)-1] {
				steps = append(append([]definition.DialogueStep{},
					goblinAnswerOf(steps, record.Branches)...),
					definition.DialogueStep{Type: "jump", Reference: "previous"})
			}
			menu.Options = append(menu.Options, definition.DialogueOptionStep{
				Text: text, Steps: steps,
			})
		}
	}
	return menu
}

// goblinAnswerOf is a question's answer: its lines, up
// to the menu the transcript follows them with
// (answerOf).
func goblinAnswerOf(steps []definition.DialogueStep, branches map[string][]definition.DialogueStep) []definition.DialogueStep {
	body := steps
	// An option's steps can be a call to the shared
	// branch, or a jump that wraps one.
	for len(body) == 1 && (body[0].Type == "call" ||
		(body[0].Type == "jump" && len(body[0].Steps) == 1)) {
		if body[0].Type == "call" {
			body = branches[body[0].Branch]
		} else {
			body = body[0].Steps
		}
	}
	for i, step := range body {
		if step.Type == "choice" || step.Type == "jump" || step.Type == "call" {
			return body[:i]
		}
	}
	return body
}

// ---- the fitting ----

// later runs callback after ticks keyed on the scene
// (or the player before it opens), so a logout or the
// scene ending drops what is left of it; the fitting
// identity and registration are re-checked (later).
func (g *goblinDiplomacy) later(player *game.Player, fitting *goblinFitting, ticks int, callback func()) {
	key := any(player)
	if fitting.scene != nil {
		key = fitting.scene
	}
	g.scenes.Later(key, ticks, func() {
		if g.fittings[player] == fitting && player.IsRegistered() {
			callback()
		}
	})
}

// carryOn resumes the hand-in after marker (a step id
// or a line) (carryOn).
func (g *goblinDiplomacy) carryOn(player *game.Player, fitting *goblinFitting, marker string) {
	g.rt.startTranscriptSelect(player, fitting.npcID, goblinPageQuest, fitting.variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if !goblinHandInStepIDs[step.ID] {
					continue
				}
				body := step.Steps
				for i, inner := range body {
					if inner.ID == marker || inner.Text == marker {
						return body[i+1:]
					}
				}
				return nil
			}
			return nil
		})
}

// sceneVars sends the cutscene's client state on or
// off (sceneVars).
func (g *goblinDiplomacy) sceneVars(player *game.Player, on bool) {
	sender := goblinSenderOf(player)
	if sender == nil {
		return
	}
	for _, entry := range goblinSceneVarbits {
		value := 0
		if on {
			value = entry.value
		}
		sender.SendVarbit(g.gameval("varbit", entry.name), value)
	}
	for _, entry := range goblinSceneVarps {
		value := 0
		if on {
			value = entry.value
		}
		sender.SendVarp(g.gameval("varp", entry.name), value)
	}
	// Live runs settings_set_draw_distance as the
	// override goes on and off (ticks 189, 216), so it
	// applies.
	sender.SendInterfaceScript(goblinDrawDistanceScript)
}

// startScene is the continue past "I have some
// <colour> armour here.": the chat is held and the
// screen fades out (tick 188); next tick the fitting
// room is a copy with the generals and Grubfoot in it,
// the cutscene's client state is on and the side tabs
// close (189); then the camera and the fade in (190),
// and Wartface calls Grubfoot (191).
func (g *goblinDiplomacy) startScene(event *game.NpcDialogueActionEvent) {
	player := event.Player
	event.Handled = true
	if g.fittings[player] != nil || !g.fittingStage(player) || !goblinHas(player, g.armourFor(player)) {
		event.End = true
		return
	}
	fitting := &goblinFitting{
		stage:   g.quest.GetStage(player),
		npcID:   event.NPCID,
		variant: g.armourVariant(player),
		exit:    player.Location(),
	}
	g.fittings[player] = fitting
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	g.scenes.FadeWith(player, true, goblinFadeCycles, 255)
	g.scenes.Hold(player)
	g.later(player, fitting, 1, func() { g.openScene(player, fitting) })
	g.later(player, fitting, 2, func() {
		g.scenes.Camera(player, goblinCameraMove, goblinCameraLook, goblinCameraRates)
		g.scenes.FadeWith(player, false, goblinFadeCycles, 255)
	})
	stepID := event.StepID
	g.later(player, fitting, 3, func() { g.carryOn(player, fitting, stepID) })
}

// openScene opens the fitting room copy and its cast
// (openScene).
func (g *goblinDiplomacy) openScene(player *game.Player, fitting *goblinFitting) {
	instance := goblinSceneInstance
	at := goblinPlayerTile
	exit := fitting.exit
	no := func() bool { return false }
	scene := g.scenes.Open(player, "Goblin armour fitting", goblinSceneBounds, SceneRules{
		CanTeleport: no,
		CanAttack: func(attacker, target game.AreaActor, method any) *bool {
			allowed := false
			return &allowed
		},
	}, OpenOptions{Instance: &instance, At: &at, Exit: &exit})
	fitting.scene = scene
	g.scenes.Face(player, goblinPlayerFaces)
	g.scenes.Controls(player, true, true)
	g.sceneVars(player, true)
	g.scenes.HideTabs(player)
	// CameraShake.send(sender, "atmospheric", axis, 0):
	// a stopping shake on every axis, always sent.
	if sender := goblinSenderOf(player); sender != nil {
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	face := goblinGeneralsFace
	for _, general := range goblinGenerals {
		g.scenes.Actor(scene, g.gameval("npc", general.name), general.tile, &face)
	}
	grubFace := goblinGrubfootFaces
	fitting.grubfoot = g.scenes.Actor(scene,
		g.gameval("npc", goblinGrubfootLooks[fitting.stage][0]), goblinGrubfootTile, &grubFace)
	for _, placement := range goblinSceneLocs {
		g.scenes.LocShape(scene, SceneLoc{
			ID:   g.gameval("loc", placement.name),
			Tile: SourceTile{X: placement.x, Y: placement.y, Z: 0},
			Type: placement.typ,
			Face: placement.face,
		}, nil)
	}
}

// curtain animates the changing-room curtain
// (curtain): the template loc at the curtain tile with
// shape 0, animated for the owner.
func (g *goblinDiplomacy) curtain(fitting *goblinFitting, animation string) {
	if fitting.scene == nil {
		return
	}
	for _, object := range fitting.scene.TemplateObjects(SourceTile{
		X: goblinCurtainTile.X, Y: goblinCurtainTile.Y, Z: 0,
	}) {
		if object.Type() != 0 {
			continue
		}
		if sender := goblinSenderOf(fitting.scene.Owner); sender != nil {
			loc := object.Location()
			sender.SendPacket(protocol.EncodeLocAnim(object.ID(), loc.X, loc.Y, loc.Z,
				object.Type(), object.Face(), g.gameval("seq", animation)))
		}
		return
	}
}

// changeArmour is the continue past "Put on this
// armour!": the chat is held and Grubfoot walks back
// to the curtain. From the tick he is there, the
// changing sequence: he turns to it, it opens, he is
// moved through it and it closes; four ticks on he
// wears the new armour (a transform), comes out a tile
// a tick and asks "What do you think?".
func (g *goblinDiplomacy) changeArmour(player *game.Player, fitting *goblinFitting, marker string) {
	grubfoot := fitting.grubfoot
	g.scenes.Hold(player)
	if grubfoot == nil {
		g.later(player, fitting, 1, func() { g.carryOn(player, fitting, marker) })
		return
	}
	g.scenes.Walk(grubfoot, SourceTile{X: goblinInFrontOfCurtain.X, Y: goblinInFrontOfCurtain.Y, Z: 0})
	waited := 0
	// Tasks run before NPCs move, so a check from a task
	// that finds him there means he arrived the tick
	// before.
	var back func(fromTask bool)
	back = func(fromTask bool) {
		// Ours: a walk that is somehow blocked ends with
		// him put there, so the scene never stalls.
		if !g.standsOn(grubfoot, goblinInFrontOfCurtain) && waited >= goblinWalkBackTicks {
			grubfoot.SetLocation(g.scenes.TileForMobile(grubfoot,
				SourceTile{X: goblinInFrontOfCurtain.X, Y: goblinInFrontOfCurtain.Y, Z: 0}))
		}
		waited++
		if !g.standsOn(grubfoot, goblinInFrontOfCurtain) {
			g.later(player, fitting, 1, func() { back(true) })
			return
		}
		lag := 0
		if fromTask {
			lag = 1
		}
		for _, entry := range goblinChanging {
			step := entry.step
			run := func() { g.changing(player, fitting, step, marker) }
			if entry.tick-lag <= 0 {
				run()
			} else {
				g.later(player, fitting, entry.tick-lag, run)
			}
		}
	}
	back(false)
}

func (g *goblinDiplomacy) standsOn(npc *game.NPC, tile SourceTile) bool {
	here := g.scenes.ToSource(npc, npc.Location())
	return here.X == tile.X && here.Y == tile.Y
}

// changing runs one step of the changing sequence.
func (g *goblinDiplomacy) changing(player *game.Player, fitting *goblinFitting, step, marker string) {
	grubfoot := fitting.grubfoot
	switch step {
	case "face-curtain":
		g.scenes.Face(grubfoot, goblinCurtainTile)
	case "face-out":
		g.scenes.Face(grubfoot, goblinInFrontOfCurtain)
	case "open":
		g.curtain(fitting, goblinCurtainOpen)
	case "close":
		g.curtain(fitting, goblinCurtainClosing)
	case "in":
		grubfoot.SetLocation(g.scenes.TileForMobile(grubfoot,
			SourceTile{X: goblinCurtainTile.X, Y: goblinCurtainTile.Y, Z: 0}))
	case "change":
		grubfoot.SetNpcTransformationID(g.gameval("npc", goblinGrubfootLooks[fitting.stage][1]))
	case "out":
		grubfoot.SetLocation(g.scenes.TileForMobile(grubfoot,
			SourceTile{X: goblinInFrontOfCurtain.X, Y: goblinInFrontOfCurtain.Y, Z: 0}))
	case "out-again":
		grubfoot.SetLocation(g.scenes.TileForMobile(grubfoot,
			SourceTile{X: goblinOutOfCurtain.X, Y: goblinOutOfCurtain.Y, Z: 0}))
	case "speak":
		g.carryOn(player, fitting, marker)
	}
}

// turnToPlayer turns the generals to the player and
// the player to Wartface for the verdict lines.
func (g *goblinDiplomacy) turnToPlayer(player *game.Player, fitting *goblinFitting) {
	g.scenes.Face(player, goblinWartfaceTile)
	if fitting.scene == nil {
		return
	}
	for _, npc := range fitting.scene.Actors {
		if npc != fitting.grubfoot {
			loc := player.Location()
			npc.SetPositionToFace(&loc)
		}
	}
}

// finishScene is the continue past the fitting's last
// line: the armour goes, the stage moves on, the chat
// is held and the screen fades out (ticks 215, 249,
// 287); next tick the player is back where they talked
// from with the client state and tabs restored (216,
// 250, 288); then the fade in and the chat closes
// (217, 251, 289), and the brown fitting completes the
// quest a tick later (290).
func (g *goblinDiplomacy) finishScene(player *game.Player, fitting *goblinFitting) {
	if fitting == nil || !goblinHas(player, g.armourFor(player)) ||
		g.quest.GetStage(player) != fitting.stage {
		return
	}
	player.Inventory().DeleteNumber(g.armourFor(player), 1)
	next := goblinStageBrownAccepted
	switch fitting.stage {
	case goblinStageStarted:
		next = goblinStageOrangeRejected
	case goblinStageOrangeRejected:
		next = goblinStageBlueRejected
	}
	g.quest.SetStage(player, next)
	g.sync(player)
	g.scenes.FadeWith(player, true, goblinFadeCycles, 255)
	g.scenes.Hold(player)
	fitting.finished = true
	g.later(player, fitting, 1, func() {
		g.scenes.End(player, false)
		game.MovePlayerTo(player, fitting.exit)
	})
	// The scene's own tasks went with it; what is left
	// of the way out is keyed on the player.
	g.scenes.Later(player, 2, func() {
		if !player.IsRegistered() {
			return
		}
		g.scenes.FadeWith(player, false, goblinFadeCycles, 255)
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := goblinSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
	})
	g.scenes.Later(player, 3, func() {
		// A logout before this completes it at the next
		// login.
		if player.IsRegistered() && fitting.stage == goblinStageBlueRejected &&
			g.quest.GetStage(player) == goblinStageBrownAccepted {
			g.quest.Complete(player, CompleteOptions{})
		}
	})
}

// sceneEnded is the scene factory's OnEnd: the scene
// ended (its way out, a logout or the player walking
// out of it), so its client state goes.
func (g *goblinDiplomacy) sceneEnded(player *game.Player, scene *Scene, logout bool) {
	if fitting := g.fittings[player]; fitting != nil && fitting.scene == scene {
		delete(g.fittings, player)
	}
	g.sceneVars(player, false)
	if !logout {
		g.scenes.RestoreTabs(player)
	}
	if sender := goblinSenderOf(player); sender != nil {
		sender.SendCameraUnlock(false)
	}
}

// handleLogout ends a fitting at logout; before the
// room opened (the first tick's fade) nothing was
// copied, only the controls are back.
func (g *goblinDiplomacy) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	fitting := g.fittings[player]
	if fitting == nil {
		return
	}
	if fitting.scene != nil {
		g.scenes.End(player, true)
		return
	}
	delete(g.fittings, player)
	g.scenes.Controls(player, false, false)
	g.scenes.CloseFade(player)
}

// sync sends Grubfoot's armour varbit and the searched
// crates varbits (sync).
func (g *goblinDiplomacy) sync(player *game.Player) {
	sender := goblinSenderOf(player)
	if sender == nil {
		return
	}
	stage := g.quest.GetStage(player)
	grubfoot := 0
	switch stage {
	case goblinStageOrangeRejected:
		grubfoot = 1
	case goblinStageBlueRejected:
		grubfoot = 2
	}
	sender.SendVarbit(goblinGrubfootVarbit, grubfoot)
	crates := attrInt(player.GetAttribute(goblinCratesAttribute))
	for i := 0; i < 3; i++ {
		sender.SendVarbit(2379+i, (crates>>i)&1)
	}
}

func (g *goblinDiplomacy) handleBootstrap(payload any) {
	if player := bootstrapPlayer(payload); player != nil {
		g.sync(player)
	}
}

func (g *goblinDiplomacy) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if ok && event != nil && event.Player != nil && event.Key == "goblin_diplomacy" {
		g.sync(event.Player)
	}
}

// handleItemOnItem mixes orange dye (the wiki's only
// source), then dyes an ordinary goblin mail orange or
// blue.
func (g *goblinDiplomacy) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	used, with := event.UsedItemID, event.UsedWithItemID
	if (used == redDyeID && with == yellowDyeID) ||
		(used == yellowDyeID && with == redDyeID) {
		event.Handled = true
		if !goblinHas(player, redDyeID) || !goblinHas(player, yellowDyeID) {
			return
		}
		inv := player.Inventory()
		inv.DeleteNumber(redDyeID, 1)
		inv.DeleteNumber(yellowDyeID, 1)
		inv.Adds(orangeDyeID, 1)
		player.SendMessage("You mix the red and yellow dyes to make orange dye.")
		return
	}
	mail := 0
	if goblinMailItemIDs[used] {
		mail = used
	} else if goblinMailItemIDs[with] {
		mail = with
	}
	pairsWith := func(dyeID int) bool {
		return mail != 0 && (used == dyeID || with == dyeID)
	}
	var dyeID, result int
	switch {
	case pairsWith(orangeDyeID):
		dyeID, result = orangeDyeID, orangeGoblinMailID
	case pairsWith(blueDyeID):
		dyeID, result = blueDyeID, blueGoblinMailID
	default:
		return
	}
	event.Handled = true
	if !goblinHas(player, dyeID) || !goblinHas(player, mail) {
		return
	}
	inv := player.Inventory()
	inv.DeleteNumber(dyeID, 1)
	inv.DeleteNumber(mail, 1)
	inv.Adds(result, 1)
	if result == orangeGoblinMailID {
		player.SendMessage("You dye the goblin mail orange.")
	} else {
		player.SendMessage("You dye the goblin mail blue.")
	}
}

// handleObjectInteraction searches the village crates
// for spare goblin mail.
func (g *goblinDiplomacy) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	index := -1
	for i, id := range goblinMailCrateIDs {
		if id == event.ObjectID {
			index = i
		}
	}
	if index < 0 {
		return
	}
	action := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			action = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	if action != "search" {
		return
	}
	event.Handled = true
	player := event.Player
	searched := attrInt(player.GetAttribute(goblinCratesAttribute))
	if searched&(1<<index) != 0 {
		player.SendMessage("You search the crate, but find nothing of interest.")
		return
	}
	inv := player.Inventory()
	if inv == nil || inv.IsFull() {
		if inv != nil {
			inv.Full()
		}
		return
	}
	player.SetAttribute(goblinCratesAttribute, searched|(1<<index))
	g.sync(player)
	inv.Adds(goblinMailID, 1)
	chain := game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, goblinMailID, "You find some goblin mail in the crate."))
	if sender := goblinSenderOf(player); sender != nil {
		sender.SendSound(goblinCrateSound, 1, 0)
	}
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

// refreshQuestsOnLogin restores the legacy dressing
// room save, completes a brown fitting left a tick
// short, and resyncs (refreshQuestsOnLogin).
func (g *goblinDiplomacy) refreshQuestsOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if attrInt(player.GetAttribute(goblinLegacySceneAttribute)) != 0 {
		player.SetAttribute(goblinLegacySceneAttribute, 0)
		game.MovePlayerTo(player, goblinLegacySceneExit)
	}
	// The brown fitting's stage is saved a tick before
	// the quest completes; a logout between them
	// completes it here.
	if g.quest.GetStage(player) == goblinStageBrownAccepted {
		g.quest.Complete(player, CompleteOptions{})
	}
	g.sync(player)
	g.rt.refreshQuestList(player, false)
}

// registerGoblinDiplomacy registers Goblin Diplomacy
// and its hooks (registerGoblinDiplomacyQuest).
func registerGoblinDiplomacy(rt *runtime, api *plugins.Api) *goblinDiplomacy {
	jingle := goblinCompletionJingle
	rewardItem := goldBarID
	scrollItem := goblinMailID
	g := &goblinDiplomacy{
		rt: rt, api: api,
		fittings:  make(map[*game.Player]*goblinFitting),
		randFloat: rand.Float64,
	}
	rt.goblin = g
	g.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd:             g.sceneEnded,
		RecoveryAttribute: goblinSceneExitAttribute,
	})
	g.quest = rt.registerQuest(api, QuestDef{
		Key:       "goblin_diplomacy",
		Name:      "Goblin Diplomacy",
		VarbitID:  goblinMainVarbit,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			switch stage {
			case goblinStageStarted:
				return 3
			case goblinStageOrangeRejected:
				return 4
			case goblinStageBlueRejected:
				return 5
			}
			if stage >= goblinStageBrownAccepted {
				return 6
			}
			return 0
		},
		StartedValue:       intPtr(goblinStageStarted),
		CompletionValue:    intPtr(goblinStageComplete),
		QuestPoints:        5,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillCrafting, Amount: goblinCraftingXP, Label: "Crafting"}},
		RewardItemID:       &rewardItem,
		RewardItemLabel:    "A Gold Bar",
		// The scroll shows the goblin armour
		// (questscroll:quest_model, tick 290).
		ScrollItemID: &scrollItem,
		BuildJournal: g.journal,
		OnReward:     g.reward,
	})
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", g.handleLine)
	api.OnCustomEvent("quest:stage-changed", g.handleStageChanged)
	api.OnCustomEvent("player:bootstrap-complete", g.handleBootstrap)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnItemOnNpc(g.handleItemOnNpc, nil)
	api.OnItemOnItem(g.handleItemOnItem, nil)
	api.OnObjectInteraction(g.handleObjectInteraction)
	api.OnPlayerLogin(g.refreshQuestsOnLogin)
	api.OnPlayerLogout(g.handleLogout)
	api.OnNpcInteraction("General Bentnoze", map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleGeneralTalk,
	})
	api.OnNpcInteraction("General Wartface", map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleGeneralTalk,
	})
	api.PersistAttribute(goblinCratesAttribute, 0)
	api.PersistAttribute(goblinLegacySceneAttribute, 0)
	return g
}
