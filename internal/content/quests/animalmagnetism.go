package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Animal Magnetism (members), ported from
// AnimalMagnetism.Quest.js (1,592 lines).
//
// The words come from the "Animal Magnetism" transcript
// page; this supplies the variant selector for Ava, Alice,
// Malcolm, the Old crone, the Witch and Turael/Aya, the
// prose-condition answers, the item hand-ins, the
// crone-made-amulet equip refusal, the Rimmington-mine
// hammer, the undead-tree chop, the chicken-catching
// cutscene, the research-notes switch puzzle and Ava's
// Devices shop interface.
//
// Stage is varbit 3185 ("anma_main", varp 939 bits 0-7);
// the values are the real OSRS stages (NPC transforms key
// on them), so the quest only ever sits on: 0 not started,
// 10 Ava asks for chickens, 20 Malcolm told of love, 30
// Alice hears it, 40 Malcolm says the cash is in the bank,
// 50 Alice wants the bank pass, 60 Malcolm refuses it, 70
// Alice points to the crone, 73 crone took a hair, 76
// crone-made amulet made, 80 amulet delivered (cutscene),
// 90 chickens for sale, 100 chickens bought, 110 one handed
// to Ava, 120 Ava wants the magnet, 130 Witch asked for 5
// iron bars, 140 selected iron, 150 magnet delivered, 160
// tree bounce, 170 Turael told, 180 blessed axe, 190 twigs
// delivered, 200 notes translated, 210 notes delivered,
// 220 pattern combined, 230 container delivered, 240
// complete.
//
// Rewards: 1 Quest Point, 1,000 Crafting/Fletching/Slayer
// and 2,500 Woodcutting XP, Ava's attractor (accumulator
// at 50 Ranged). 50 Crafting XP when the magnet is handed
// to Ava. Requirements: The Restless Ghost, Ernest the
// Chicken and Priest in Peril complete; Slayer 18,
// Crafting 19, Ranged 30, Woodcutting 35 (base levels).
//
// Gaps/approximations (upstream's own, kept):
// - The chicken-catching cutscene chains the setup and
//   cutscene transcript variants; Alice/Cow31337Killer/
//   Sneaky undead fowl lines get their chatheads through
//   the line hook's speaker remap. Bessie and the cutscene
//   props are not spawned.
// - The Burthorpe Slayer Master transforms Turael->Aya on
//   While Guthix Sleeps varbit 10782; reused here.
// - Ava with unmet requirements plays the busy line and
//   the requirement messages.
// - The ecto-token shortfall, the silent container combine
//   and the requirement warnings use plain game messages.
//
// Go seam named: there is no npc:added hook, so the undead
// trees' combat stats/blocking/aggression upstream set on
// spawn are not applied; the Chop interaction itself is
// fully wired. The diary:task event is emitted as a map
// payload, as other Go quests do.

const (
	anmaPage = "Animal Magnetism"

	anmaVarp   = 939
	anmaVarbit = 3185

	anmaStageStarted       = 10
	anmaStageMalcolmLove   = 20
	anmaStageAliceLove     = 30
	anmaStageMalcolmSave   = 40
	anmaStageAliceSave     = 50
	anmaStageMalcolmBank   = 60
	anmaStageCrone         = 70
	anmaStageCroneHair     = 73
	anmaStageAmulet        = 76
	anmaStageMalcolmAmulet = 80
	anmaStageCutscene      = 90
	anmaStageChickens      = 100
	anmaStageChickenOne    = 110
	anmaStageWitch         = 120
	anmaStageWitchBars     = 130
	anmaStageMagnet        = 140
	anmaStageTree          = 150
	anmaStageTurael        = 160
	anmaStageTuraelAxe     = 170
	anmaStageTwigs         = 180
	anmaStageNotes         = 190
	anmaStageTranslate     = 200
	anmaStageGiveNotes     = 210
	anmaStageBuild         = 220
	anmaStageContainer     = 230
	anmaStageComplete      = 240

	anmaAvaNPC       = 4407
	anmaAliceNPC     = 504
	anmaAlice2NPC    = 4422
	anmaOldCroneNPC  = 2996
	anmaWitchNPC     = 4409
	anmaMalcolmNPC   = 4411
	anmaMalcolm2NPC  = 4412
	anmaTuraelNPC    = 13618
	anmaAyaNPC       = 13619
	anmaTreeNPC      = 4417
	anmaCowKillerNPC = 4420
	anmaFowlNPC      = 4419

	anmaWGSVarbit = 10782

	anmaUndeadChickenItem = 10487
	anmaSelectedIronItem  = 10488
	anmaBarMagnetItem     = 10489
	anmaUndeadTwigsItem   = 10490
	anmaBlessedAxeItem    = 10491
	anmaResearchNotesItem = 10492
	anmaTranslatedItem    = 10493
	anmaPatternItem       = 10494
	anmaContainerItem     = 10495
	anmaButtonsItem       = 10496
	anmaAttractorItem     = 10498
	anmaAccumulatorItem   = 10499
	anmaCroneAmuletItem   = 10500
	anmaCroneAmulet2Item  = 17110
	anmaAssemblerItem     = 22109
	anmaVorkathHeadItem   = 21907
	anmaSteelArrowItem    = 886
	anmaMithrilArrowItem  = 888
	anmaCoinsItem         = 995
	anmaEctoTokenItem     = 4278
	anmaHammerItem        = 2347
	anmaIronBarItem       = 2351
	anmaMithrilAxeItem    = 1355
	anmaHolySymbolItem    = 1718
	anmaHardLeatherItem   = 1743
	anmaFeatherItem       = 314
	anmaRawChickenItem    = 2138
	anmaCookedChickenItem = 2140

	anmaDevicesInterface  = 67
	anmaDevicesName       = "Ava's Devices"
	anmaDeviceArrowCost   = 75
	anmaNotesPuzzleGroup  = 480
	anmaChickenTokenCost  = 10
	anmaMagnetCraftingXP  = 50
	anmaTwigWoodcuttingXP = 5

	anmaCondNoGhostspeak = "ja2aUm"
	anmaCondGhostspeak   = "11YShB"
	anmaCondGhostsAhoy   = "ZI3Id0"
	anmaCondAxeSymbol    = "PTKy3J"
	anmaCondOnlyAxe      = "BLdtuR"
	anmaCondOnlySymbol   = "hzUTkI"
	anmaCondNeither      = "xPbdc5"
	anmaCondRanged50     = "uU4Wlj"

	anmaActionOneChicken  = "mK7Q-a"
	anmaActionTwoChickens = "haQZnJ"
	anmaActionContinue    = "b_F1lm"
	anmaActionCroneHair   = "-6EpYR"
	anmaActionMagnetXP    = "G9W0YI"
	anmaActionNotesSolved = "Bi6_MY"
)

var (
	anmaAliceNPCs   = map[int]bool{anmaAliceNPC: true, anmaAlice2NPC: true}
	anmaMalcolmNPCs = map[int]bool{anmaMalcolmNPC: true, anmaMalcolm2NPC: true}
	anmaMasterNPCs  = map[int]bool{anmaTuraelNPC: true, anmaAyaNPC: true}

	anmaGhostspeakItems = map[int]bool{552: true, 4250: true, 16918: true, 17771: true}
	anmaGoodAxeItems    = map[int]bool{
		1355: true, 1357: true, 1359: true, 6739: true, 23673: true,
	}
	anmaContainerParts = map[int]bool{
		anmaPatternItem: true, anmaHardLeatherItem: true, anmaButtonsItem: true,
	}
	anmaAvaItemVariants = map[int]string{
		anmaFeatherItem:       "starting-out-using-items-on-ava-feather",
		anmaRawChickenItem:    "starting-out-using-items-on-ava-raw-chicken",
		anmaCookedChickenItem: "starting-out-using-items-on-ava-cooked-chicken",
		anmaUndeadChickenItem: "starting-out-using-items-on-ava-raw-chicken-undead",
	}
	anmaCutsceneSpeakers = map[string]int{
		"Alice":              anmaAliceNPC,
		"Cow31337Killer":     anmaCowKillerNPC,
		"Sneaky undead fowl": anmaFowlNPC,
	}
	anmaNotesSwitchesOff = map[int]bool{
		26: true, 31: true, 34: true, 40: true, 43: true, 46: true,
	}
)

// anmaNotesSwitch is one notes-puzzle switch: its root and
// the alternate (initially hidden) root the cache pairs it
// with.
type anmaNotesSwitch struct{ root, alternateRoot int }

var anmaNotesSwitches = []anmaNotesSwitch{
	{26, 50}, {28, 51}, {31, 52}, {34, 53}, {37, 54},
	{40, 55}, {43, 56}, {46, 57}, {49, 58},
}

// anmaNotesSwitchByWidget maps every clickable widget
// child (roots, model children and alternates) to its
// switch root.
var anmaNotesSwitchByWidget = func() map[int]int {
	models := [][2]int{
		{24, 23}, {27, 25}, {30, 29}, {33, 32}, {36, 35},
		{39, 38}, {42, 41}, {45, 44}, {48, 47},
	}
	out := map[int]int{}
	for i, sw := range anmaNotesSwitches {
		out[sw.root] = sw.root
		out[sw.alternateRoot] = sw.root
		out[models[i][0]] = sw.root
		out[models[i][1]] = sw.root
	}
	return out
}()

func anmaNotesPuzzleButtons() []int {
	buttons := make([]int, 0, len(anmaNotesSwitchByWidget))
	for child := range anmaNotesSwitchByWidget {
		buttons = append(buttons, (anmaNotesPuzzleGroup<<16)|child)
	}
	return buttons
}

// anmaDeviceRow is one Ava's Devices shop row.
type anmaDeviceRow struct {
	button, info, itemID int
	name                 string
	coins                int
	arrows               int // 0 = none
	arrowsName           string
	head                 bool
	tradeIn              int // 0 = none
	tradeInName          string
	refusal              string
	rangedLevel          int
	quest                string
	questName            string
	diary                bool
}

var anmaDeviceRows = []anmaDeviceRow{
	{
		button: 2, info: 6, itemID: anmaAttractorItem, name: "Ava's attractor",
		coins: 999, refusal: "You need <col=ef1020>999 coins</col>.",
	},
	{
		button: 7, info: 11, itemID: anmaAccumulatorItem, name: "Ava's accumulator",
		coins: 999, arrows: anmaSteelArrowItem, arrowsName: "steel arrows",
		tradeIn: anmaAttractorItem, tradeInName: "Attractor",
		refusal:     "You need either <col=ef1020>999 coins or an Attractor</col>, and also <col=ef1020>75 steel arrows</col>.",
		rangedLevel: 50, diary: true,
	},
	{
		button: 12, info: 16, itemID: anmaAssemblerItem, name: "Ava's assembler",
		coins: 4999, arrows: anmaMithrilArrowItem, arrowsName: "mithril arrows",
		head: true, tradeIn: anmaAccumulatorItem, tradeInName: "Accumulator",
		refusal:   "You need either <col=ef1020>4999 coins or an Accumulator, Vorkath's head and also 75 mithril arrows</col>.",
		quest:     "dragon_slayer_ii",
		questName: "Dragon Slayer II", diary: true,
	},
}

func anmaDeviceButtons() []int {
	buttons := make([]int, 0, len(anmaDeviceRows))
	for _, row := range anmaDeviceRows {
		buttons = append(buttons, (anmaDevicesInterface<<16)|row.button)
	}
	return buttons
}

type anmaRequirement struct {
	key, name string
	skill     int
	level     int
	label     string
}

var anmaRequiredQuests = []anmaRequirement{
	{key: "the_restless_ghost", name: "The Restless Ghost"},
	{key: "ernest_the_chicken", name: "Ernest the Chicken"},
	{key: "priest_in_peril", name: "Priest in Peril"},
}

var anmaRequiredSkills = []anmaRequirement{
	{skill: game.SkillSlayer, level: 18, label: "Slayer"},
	{skill: game.SkillCrafting, level: 19, label: "Crafting"},
	{skill: game.SkillRanged, level: 30, label: "Ranged"},
	{skill: game.SkillWoodcutting, level: 35, label: "Woodcutting"},
}

type animalMagnetism struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// notePuzzles holds the switches currently off in an
	// open notes puzzle; absent means closed/reset.
	notePuzzles map[*game.Player]map[int]bool
	// notesAwaiting marks a solved puzzle waiting for the
	// transcript's Bi6_MY message to finish it.
	notesAwaiting map[*game.Player]bool
}

func (a *animalMagnetism) hasCroneAmulet(p *game.Player) bool {
	return p81Has(p, anmaCroneAmuletItem, 1) || p81Has(p, anmaCroneAmulet2Item, 1)
}

func (a *animalMagnetism) deleteCroneAmulet(p *game.Player) {
	if p81Has(p, anmaCroneAmuletItem, 1) {
		p81Delete(p, anmaCroneAmuletItem, 1)
	} else {
		p81Delete(p, anmaCroneAmulet2Item, 1)
	}
}

func anmaWearingGhostspeak(p *game.Player) bool {
	return p.Equipment() != nil &&
		anmaGhostspeakItems[p.Equipment().ItemAt(game.AmuletSlot).ID()]
}

func anmaWieldingChicken(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == anmaUndeadChickenItem
}

func anmaHasGoodAxe(p *game.Player) bool {
	for id := range anmaGoodAxeItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (a *animalMagnetism) variantSteps(variant string) []definition.DialogueStep {
	if record := a.rt.transcriptRecord(anmaPage); record != nil {
		return record.Variants[variant]
	}
	return nil
}

func (a *animalMagnetism) meetsRequirements(p *game.Player) bool {
	for _, req := range anmaRequiredQuests {
		if !k132aQuestComplete(a.rt, p, req.key) {
			return false
		}
	}
	for _, req := range anmaRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	return true
}

func (a *animalMagnetism) notifyRequirements(p *game.Player) {
	for _, req := range anmaRequiredQuests {
		if !k132aQuestComplete(a.rt, p, req.key) {
			p.SendMessage("You must have completed " + req.name + " to start this quest.")
		}
	}
	for _, req := range anmaRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label + " level of at least " +
				itoa(req.level) + " to start this quest.")
		}
	}
}

func anmaIsAyaMaster(p *game.Player) bool {
	sender := questSenderOf(p)
	return sender != nil && sender.GetVarbit(anmaWGSVarbit) > 0
}

// setStage only ever moves forward.
func (a *animalMagnetism) setStage(p *game.Player, value int) {
	if current := a.quest.GetStage(p); value > current {
		a.quest.SetStage(p, value)
	}
}

// ---- variant selection ----

func (a *animalMagnetism) avaVariant(p *game.Player, stage int) string {
	switch {
	case stage >= anmaStageComplete:
		return "" // the "Ava" page's standard dialogue
	case stage <= 0:
		return "starting-out-talking-to-ava"
	case stage < anmaStageChickens:
		return "starting-out-talking-to-ava-again"
	case stage <= anmaStageChickenOne:
		chickens := p.Inventory().GetAmount(anmaUndeadChickenItem)
		switch {
		case chickens >= 2:
			return "magnetism-the-next-task"
		case chickens == 1 && anmaWieldingChicken(p):
			return "magnetism-the-next-task-speaking-to-ava-while-wielding-an-undead-chicken"
		case chickens == 1 && stage == anmaStageChickens:
			return "magnetism-the-next-task-speaking-to-ava-with-one-undead-chicken"
		case chickens == 1:
			return "magnetism-the-next-task-handing-over-the-second-chicken-to-ava"
		case stage == anmaStageChickens:
			return "magnetism-the-next-task-speaking-to-ava-without-undead-chickens"
		default:
			return "magnetism-the-next-task-speaking-to-ava-before-giving-her-another-chicken"
		}
	case stage == anmaStageWitch:
		return "magnetism-the-next-task-talking-to-ava-again-before-talking-to-the-witch"
	case stage == anmaStageWitchBars:
		return "magnetism-helpful-witch-talking-to-ava-before-giving-the-iron-bars-to-the-witch"
	case stage == anmaStageMagnet:
		if p81Has(p, anmaBarMagnetItem, 1) {
			return "the-bark-has-bite-handing-the-magnet-to-ava"
		}
		return "magnetism-helpful-witch-talking-to-ava-before-making-the-magnet"
	case stage == anmaStageTree:
		return "the-bark-has-bite-handing-the-magnet-to-ava-talking-to-ava-before-chopping-at-undead-trees"
	case stage == anmaStageTurael:
		return "the-bark-has-bite-returning-to-ava"
	case stage == anmaStageTuraelAxe:
		if p81Has(p, anmaBlessedAxeItem, 1) {
			return "the-bark-has-bite-a-slayer-s-perspective-talking-to-ava-after-obtaining-a-blessed-axe"
		}
		return "the-bark-has-bite-a-slayer-s-perspective-talking-to-ava-before-obtaining-a-blessed-axe"
	case stage == anmaStageTwigs:
		if p81Has(p, anmaUndeadTwigsItem, 1) {
			return "research-and-development-delivering-the-twigs"
		}
		return "the-bark-has-bite-a-slayer-s-perspective-talking-to-ava-after-obtaining-a-blessed-axe"
	case stage == anmaStageNotes:
		return "research-and-development-talking-to-ava-again"
	case stage == anmaStageTranslate:
		switch {
		case p81Has(p, anmaTranslatedItem, 1):
			return "the-final-component-handing-in-the-notes"
		case p81Has(p, anmaResearchNotesItem, 1):
			return "research-and-development-talking-to-ava-again-talking-to-ava-with-the-notes"
		default:
			return "research-and-development-talking-to-ava-again-talking-to-ava-after-losing-the-research-notes"
		}
	case stage == anmaStageGiveNotes:
		return "the-final-component-handing-in-the-notes"
	case stage == anmaStageBuild:
		switch {
		case p81Has(p, anmaContainerItem, 1):
			return "the-final-component-delivering-the-container"
		case p81Has(p, anmaPatternItem, 1):
			return "the-final-component-handing-in-the-notes-talking-to-ava-again-with-the-pattern"
		default:
			return "the-final-component-handing-in-the-notes-talking-to-ava-after-losing-the-pattern"
		}
	case stage == anmaStageContainer:
		if p81Has(p, anmaContainerItem, 1) {
			return "the-final-component-delivering-the-container"
		}
		return "the-final-component-handing-in-the-notes-talking-to-ava-having-lost-the-container-or-having-it-in-the-bank"
	}
	return ""
}

func (a *animalMagnetism) aliceVariant(stage int) *plugins.NpcDialogueVariantChoice {
	const love = "the-alive-undead-chickens-the-problem-a-matter-of-love-"
	const savings = "the-alive-undead-chickens-the-problem-a-matter-of-savings-"
	const bank = "the-alive-undead-chickens-the-problem-a-matter-of-bank-accounts-"
	switch {
	case stage <= 0:
		return nil // the "Alice" page's standard dialogue
	case stage >= anmaStageComplete:
		return p81Variant("Alice", "after-completion-of-animal-magnetism")
	case stage <= anmaStageStarted:
		return p81Variant(anmaPage, love+"talking-to-alice")
	case stage == anmaStageMalcolmLove:
		return p81Variant(anmaPage, love+"talking-to-alice-again")
	case stage == anmaStageAliceLove:
		return p81Variant(anmaPage, love+"talking-to-alice-again-before-talking-to-her-husband-again")
	case stage == anmaStageMalcolmSave:
		return p81Variant(anmaPage, savings+"talking-to-alice")
	case stage == anmaStageAliceSave:
		return p81Variant(anmaPage, savings+"talking-to-alice-again-before-talking-to-her-husband-again")
	case stage == anmaStageMalcolmBank:
		return p81Variant(anmaPage, bank+"talking-to-alice-again")
	case stage <= anmaStageMalcolmAmulet:
		return p81Variant(anmaPage, bank+"talking-to-alice-before-obtaining-the-amulet")
	}
	return p81Variant(anmaPage, "the-alive-undead-chickens-returning-to-alice-speaking-to-alice")
}

func (a *animalMagnetism) malcolmVariant(p *game.Player, stage int) string {
	const love = "the-alive-undead-chickens-the-problem-a-matter-of-love-"
	const savings = "the-alive-undead-chickens-the-problem-a-matter-of-savings-"
	const bank = "the-alive-undead-chickens-the-problem-a-matter-of-bank-accounts-"
	switch {
	case stage >= anmaStageComplete || stage <= 0:
		return "" // the "Malcolm" page's standard dialogue
	case stage <= anmaStageStarted:
		return love + "talking-to-malcolm"
	case stage == anmaStageMalcolmLove:
		return love + "talking-to-malcolm-again-before-talking-to-alice"
	case stage == anmaStageAliceLove:
		return savings + "talking-to-malcolm"
	case stage == anmaStageMalcolmSave:
		return savings + "talking-to-malcolm-before-talking-to-alice-again"
	case stage == anmaStageAliceSave:
		return bank + "talking-to-malcolm-again"
	case stage == anmaStageMalcolmBank:
		return bank + "talking-to-malcolm-again-before-talking-to-alice-again"
	case stage < anmaStageAmulet:
		return bank + "talking-to-malcolm-again-before-talking-to-alice-again"
	case stage == anmaStageAmulet:
		if a.hasCroneAmulet(p) {
			return "the-alive-undead-chickens-returning-to-alice-speaking-to-malcolm"
		}
		return bank + "talking-to-malcolm-again-before-talking-to-alice-again"
	case stage == anmaStageMalcolmAmulet:
		return "the-alive-undead-chickens-returning-to-alice-speaking-to-malcolm-again"
	}
	return "the-alive-undead-chickens-returning-to-alice-speaking-to-malcolm-after-catching-the-chicken"
}

func (a *animalMagnetism) croneVariant(p *game.Player, stage int) string {
	const base = "the-alive-undead-chickens-obtaining-the-amulet-"
	switch {
	case stage < anmaStageCrone:
		return "" // the "Old crone" page's standard dialogue
	case stage == anmaStageCrone:
		return base + "speaking-to-the-old-crone"
	case stage == anmaStageCroneHair:
		switch {
		case !anmaWearingGhostspeak(p):
			return base + "speaking-to-the-old-crone-without-a-ghostspeak-amulet"
		case p81FreeSlots(p) == 0:
			return base + "speaking-to-the-old-crone-without-inventory-space"
		default:
			return base + "speaking-to-the-old-crone-again"
		}
	case stage == anmaStageAmulet:
		if a.hasCroneAmulet(p) {
			return base + "speaking-to-the-old-crone-before-delivering-the-amulet-to-alice"
		}
		return base + "speaking-to-the-old-crone-after-losing-the-ghostspeak-amulet"
	}
	// Outside her amulet window the Old crone belongs to
	// Ghosts Ahoy.
	return ""
}

func (a *animalMagnetism) witchVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage < anmaStageWitch:
		return nil // the "Witch" page's after-Ernest dialogue
	case stage == anmaStageWitch:
		return p81Variant(anmaPage, "magnetism-helpful-witch")
	case stage == anmaStageWitchBars:
		switch {
		case p81Has(p, anmaIronBarItem, 5):
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-again")
		case p81Has(p, anmaIronBarItem, 1):
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-with-less-than-five-iron-bars")
		default:
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-again-without-iron-bars")
		}
	case stage == anmaStageMagnet:
		switch {
		case p81Has(p, anmaBarMagnetItem, 1):
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-after-creating-the-magnet")
		case p81Has(p, anmaSelectedIronItem, 1):
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-before-making-the-magnet")
		default:
			return p81Variant(anmaPage, "magnetism-helpful-witch-talking-to-the-witch-after-losing-the-selected-iron")
		}
	case stage >= anmaStageComplete:
		return p81Variant("Witch", "standard-dialogue-after-the-completion-of-animal-magnetism")
	}
	return p81Variant("Witch", "standard-dialogue-after-the-completion-of-ernest-the-chicken")
}

func (a *animalMagnetism) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := a.quest.GetStage(p)
	switch {
	case ctx.NpcID == anmaAvaNPC:
		if variant := a.avaVariant(p, stage); variant != "" {
			return p81Variant(anmaPage, variant)
		}
	case anmaAliceNPCs[ctx.NpcID]:
		return a.aliceVariant(stage)
	case anmaMalcolmNPCs[ctx.NpcID]:
		if variant := a.malcolmVariant(p, stage); variant != "" {
			return p81Variant(anmaPage, variant)
		}
	case ctx.NpcID == anmaOldCroneNPC:
		if variant := a.croneVariant(p, stage); variant != "" {
			return p81Variant(anmaPage, variant)
		}
	case ctx.NpcID == anmaWitchNPC:
		return a.witchVariant(p, stage)
	case anmaMasterNPCs[ctx.NpcID]:
		switch stage {
		case anmaStageTurael:
			if ctx.NpcID == anmaAyaNPC {
				return p81Variant(anmaPage, "the-bark-has-bite-a-slayer-s-perspective-aya")
			}
			return p81Variant(anmaPage, "the-bark-has-bite-a-slayer-s-perspective-turael")
		case anmaStageTuraelAxe:
			return p81Variant(anmaPage,
				"the-bark-has-bite-a-slayer-s-perspective-talking-to-turael-or-aya-again")
		}
	}
	return nil
}

// ---- prose conditions ----

func (a *animalMagnetism) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	switch {
	case anmaMalcolmNPCs[event.NpcID]:
		switch event.StepID {
		case anmaCondNoGhostspeak:
			return p81Answer(!anmaWearingGhostspeak(p))
		case anmaCondGhostspeak:
			return p81Answer(anmaWearingGhostspeak(p))
		}
	case event.NpcID == anmaOldCroneNPC:
		if event.StepID == anmaCondGhostsAhoy {
			return p81Answer(k132aQuestComplete(a.rt, p, "ghosts_ahoy"))
		}
	case anmaMasterNPCs[event.NpcID]:
		axe := p81Has(p, anmaMithrilAxeItem, 1)
		symbol := p81Has(p, anmaHolySymbolItem, 1)
		switch event.StepID {
		case anmaCondAxeSymbol:
			return p81Answer(axe && symbol)
		case anmaCondOnlyAxe:
			return p81Answer(axe && !symbol)
		case anmaCondOnlySymbol:
			return p81Answer(!axe && symbol)
		case anmaCondNeither:
			return p81Answer(!axe && !symbol)
		}
	case event.NpcID == anmaAvaNPC && event.StepID == anmaCondRanged50:
		return p81Answer(p.Skills().MaxLevel(game.SkillRanged) >= 50)
	}
	return nil
}

// ---- dialogue side effects ----

func (a *animalMagnetism) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == anmaAvaNPC && a.quest.GetStage(p) == 0 {
		if event.Option != "I would be happy to make your home a better place." {
			return
		}
		if !a.meetsRequirements(p) {
			a.notifyRequirements(p)
			return
		}
		a.setStage(p, anmaStageStarted)
		return
	}
	if anmaMalcolmNPCs[event.NPCID] && a.quest.GetStage(p) == anmaStageAmulet {
		if event.Option != "Okay, you need it more than I do, I suppose." {
			return
		}
		if !a.hasCroneAmulet(p) {
			return
		}
		a.deleteCroneAmulet(p)
		a.setStage(p, anmaStageMalcolmAmulet)
	}
}

func (a *animalMagnetism) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if anmaMalcolmNPCs[event.NPCID] && event.StepID == anmaCondGhostspeak {
		if a.quest.GetStage(p) == anmaStageStarted {
			a.setStage(p, anmaStageMalcolmLove)
		}
		return
	}
	if anmaMasterNPCs[event.NPCID] && event.StepID == anmaCondAxeSymbol {
		if a.quest.GetStage(p) != anmaStageTuraelAxe {
			return
		}
		if !p81Has(p, anmaMithrilAxeItem, 1) || !p81Has(p, anmaHolySymbolItem, 1) {
			return
		}
		p81Delete(p, anmaMithrilAxeItem, 1)
		p81Delete(p, anmaHolySymbolItem, 1)
		p81Give(p, anmaBlessedAxeItem, 1)
		a.setStage(p, anmaStageTwigs)
	}
}

func (a *animalMagnetism) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// "Devices, please." ends on the transcript's
	// "(Ava's Devices interface opens.)".
	if event.NPCID == anmaAvaNPC && strings.HasPrefix(event.Target, anmaDevicesName) {
		event.Handled = true
		event.End = true
		a.openDevices(p)
		return
	}
	if anmaMalcolmNPCs[event.NPCID] {
		switch event.StepID {
		case anmaActionOneChicken:
			event.Handled = true
			a.buyUndeadChickens(p, 1)
			return
		case anmaActionTwoChickens:
			event.Handled = true
			a.buyUndeadChickens(p, 2)
			return
		}
	}
	if event.NPCID == anmaAvaNPC && event.StepID == anmaActionContinue {
		// The second chicken's hand-in continues straight
		// into the "Amazing! Success!" variant.
		event.Handled = true
		a.setStage(p, anmaStageWitch)
		event.Steps = a.variantSteps("magnetism-the-next-task")
		return
	}
	if event.StepID == anmaActionCroneHair && event.NPCID == anmaOldCroneNPC {
		if a.quest.GetStage(p) == anmaStageCrone {
			a.setStage(p, anmaStageCroneHair)
		}
		return
	}
	if event.NPCID == anmaAvaNPC && event.StepID == anmaActionMagnetXP {
		// XP is paid when Ava accepts the magnet (the line
		// hook); keep the imported message action inert.
		return
	}
	if event.NPCID == anmaAvaNPC && event.StepID == anmaActionNotesSolved {
		if a.quest.GetStage(p) != anmaStageTranslate || !a.notesAwaiting[p] {
			return
		}
		if !p81Has(p, anmaResearchNotesItem, 1) {
			delete(a.notesAwaiting, p)
			return
		}
		p81Delete(p, anmaResearchNotesItem, 1)
		if !p81Has(p, anmaTranslatedItem, 1) {
			p81Give(p, anmaTranslatedItem, 1)
		}
		delete(a.notesAwaiting, p)
		a.setStage(p, anmaStageGiveNotes)
	}
}

func (a *animalMagnetism) buyUndeadChickens(p *game.Player, count int) {
	stage := a.quest.GetStage(p)
	if stage < anmaStageCutscene || stage > anmaStageChickenOne {
		return
	}
	cost := count * anmaChickenTokenCost
	if !p81Has(p, anmaEctoTokenItem, cost) {
		what := "a chicken"
		if count != 1 {
			what = "two chickens"
		}
		p.SendMessage("You need " + itoa(cost) + " ecto-tokens to buy " + what + ".")
		return
	}
	// Undead chickens do not stack. Spending the whole
	// token stack frees its slot.
	freed := 0
	if p.Inventory().GetAmount(anmaEctoTokenItem) == cost {
		freed = 1
	}
	if p81FreeSlots(p)+freed < count {
		what := "a free inventory slot"
		if count != 1 {
			what = "two free inventory slots"
		}
		buy := "a chicken"
		if count != 1 {
			buy = "two chickens"
		}
		p.SendMessage("You need " + what + " to buy " + buy + ".")
		return
	}
	p81Delete(p, anmaEctoTokenItem, cost)
	p81Give(p, anmaUndeadChickenItem, count)
	if stage == anmaStageCutscene {
		a.setStage(p, anmaStageChickens)
	}
}

// handleLine keys the prose hand-ins off the exact lines
// of the variant the selector chose.
func (a *animalMagnetism) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := a.quest.GetStage(p)
	text := event.Text

	// Cutscene speakers get their own chatheads.
	if id, ok := anmaCutsceneSpeakers[event.Step.Speaker]; ok &&
		anmaMalcolmNPCs[event.NPCID] {
		speaker := id
		event.SpeakerID = &speaker
	}
	if anmaMasterNPCs[event.NPCID] && event.Step.Type == "line" {
		name := "Turael"
		if event.NPCID == anmaAyaNPC {
			name = "Aya"
		}
		id := event.NPCID
		event.SpeakerName = &name
		event.SpeakerID = &id
	}

	switch {
	case event.NPCID == anmaAvaNPC:
		a.avaLine(event, p, stage, text)
	case anmaAliceNPCs[event.NPCID]:
		switch {
		case text == "I have a message from your husband. He wants you to know that he still loves you, despite his ghostly state." &&
			stage == anmaStageMalcolmLove:
			a.setStage(p, anmaStageAliceLove)
		case text == "Your husband says he put the cash in the bank." &&
			stage == anmaStageMalcolmSave:
			a.setStage(p, anmaStageAliceSave)
		case text == "What if I gave some sort of altered ghostspeak amulet to him - surely that would work?" &&
			stage == anmaStageMalcolmBank:
			a.setStage(p, anmaStageCrone)
		}
	case anmaMalcolmNPCs[event.NPCID]:
		switch {
		case text == "Your wife says she needs the family cash and wants to know what you did with it." &&
			stage == anmaStageAliceLove:
			a.setStage(p, anmaStageMalcolmSave)
		case text == "You may not believe me, but she wants me to find your bank pass now." &&
			stage == anmaStageAliceSave:
			a.setStage(p, anmaStageMalcolmBank)
		}
	case event.NPCID == anmaOldCroneNPC:
		switch {
		case text == "I most certainly am; there you go." && stage == anmaStageCroneHair:
			if !a.hasCroneAmulet(p) && p81FreeSlots(p) > 0 {
				p81Give(p, anmaCroneAmuletItem, 1)
			}
			a.setStage(p, anmaStageAmulet)
		case text == "Here you are; lucklily, I saved some of Alice's hair in case you were careless. Which you were." &&
			stage == anmaStageAmulet:
			if !a.hasCroneAmulet(p) && p81FreeSlots(p) > 0 {
				p81Give(p, anmaCroneAmuletItem, 1)
			}
		}
	case event.NPCID == anmaWitchNPC:
		switch {
		case text == "I'll be back." && stage == anmaStageWitch:
			a.setStage(p, anmaStageWitchBars)
		case text == "Great, you'll go far! I made some nice painted metal toys for you, snookums." &&
			stage == anmaStageWitchBars:
			if p81Has(p, anmaIronBarItem, 5) {
				p81Delete(p, anmaIronBarItem, 5)
				if !p81Has(p, anmaSelectedIronItem, 1) {
					p81Give(p, anmaSelectedIronItem, 1)
				}
				a.setStage(p, anmaStageMagnet)
			}
		case text == "I can't say that I didn't expect this; you'd lose your head if it weren't glued on. Lucky I made some replacements. Take this one and leave me in peace." &&
			stage == anmaStageMagnet:
			if !p81Has(p, anmaSelectedIronItem, 1) {
				p81Give(p, anmaSelectedIronItem, 1)
			}
		}
	case anmaMasterNPCs[event.NPCID]:
		if text == "Okay, so I'll see whether I can spare an axe and a symbol. Thanks." &&
			stage == anmaStageTurael {
			a.setStage(p, anmaStageTuraelAxe)
		}
	}
}

func (a *animalMagnetism) avaLine(event *game.NpcDialogueLineEvent, p *game.Player, stage int, text string) {
	if strings.Contains(text, "[Turael/Aya]") || strings.Contains(text, "[he's/she's]") {
		aya := anmaIsAyaMaster(p)
		pick := func(ayaText, turaelText string) string {
			if aya {
				return ayaText
			}
			return turaelText
		}
		replaced := strings.NewReplacer(
			"[Turael/Aya]", pick("Aya", "Turael"),
			"[He's/She's]", pick("She's", "He's"),
			"[he's/she's]", pick("she's", "he's"),
			"[his/her]", pick("her", "his"),
			"[him/her]", pick("her", "him"),
			"[he/she]", pick("she", "he"),
		).Replace(text)
		event.Text = replaced
		return
	}
	switch {
	case text == "Here they are." && stage >= anmaStageChickens && stage <= anmaStageChickenOne:
		if p81Has(p, anmaUndeadChickenItem, 2) {
			p81Delete(p, anmaUndeadChickenItem, 2)
			a.setStage(p, anmaStageWitch)
		}
	case text == "Here's one." && stage == anmaStageChickens:
		if p81Has(p, anmaUndeadChickenItem, 1) {
			p81Delete(p, anmaUndeadChickenItem, 1)
			a.setStage(p, anmaStageChickenOne)
		}
	case text == "Here's the second one for my reward." && stage == anmaStageChickenOne:
		if p81Has(p, anmaUndeadChickenItem, 1) {
			p81Delete(p, anmaUndeadChickenItem, 1)
		}
	case text == "I've manufactured the magnet; here it is." && stage == anmaStageMagnet:
		if p81Has(p, anmaBarMagnetItem, 1) {
			p81Delete(p, anmaBarMagnetItem, 1)
			p.Skills().AddExperiences(game.SkillCrafting, anmaMagnetCraftingXP)
			a.setStage(p, anmaStageTree)
		}
	case text == "I have that undead wood at last. Well, twigs anyway." && stage == anmaStageTwigs:
		if p81Has(p, anmaUndeadTwigsItem, 1) {
			p81Delete(p, anmaUndeadTwigsItem, 1)
			a.setStage(p, anmaStageNotes)
		}
	case text == "They are still stumping me. Here are the notes; I really hope your head doesn't explode from reading them." &&
		stage == anmaStageNotes:
		if !p81Has(p, anmaResearchNotesItem, 1) {
			p81Give(p, anmaResearchNotesItem, 1)
		}
		a.setStage(p, anmaStageTranslate)
	case text == "Don't tell me, your cat ate them? You won't get out of the job that easily; here are some copies I made." &&
		stage == anmaStageTranslate:
		if !p81Has(p, anmaResearchNotesItem, 1) {
			p81Give(p, anmaResearchNotesItem, 1)
		}
	case text == "I've given you a pattern for the container; you'll need to combine them with some polished buttons and hard leather. Then we're almost done. Good news, eh?" &&
		stage == anmaStageGiveNotes:
		p81Delete(p, anmaTranslatedItem, 1)
		if !p81Has(p, anmaPatternItem, 1) {
			p81Give(p, anmaPatternItem, 1)
		}
		a.setStage(p, anmaStageBuild)
	case text == "Here's a replacement; perhaps if I charged for them, you'd be more careful." &&
		stage == anmaStageBuild:
		if !p81Has(p, anmaPatternItem, 1) {
			p81Give(p, anmaPatternItem, 1)
		}
	case text == "It's only the final, vital step in your quest that you decided to leave who-knows-where. Don't worry, I have plenty of spares." &&
		stage == anmaStageContainer:
		if !p81Has(p, anmaPatternItem, 1) {
			p81Give(p, anmaPatternItem, 1)
		}
	case text == "Wow, great, now the arrow manufacturer is ready for use...there you are! Talk to me if you need more information later." &&
		stage == anmaStageContainer:
		if p81Has(p, anmaContainerItem, 1) {
			p81Delete(p, anmaContainerItem, 1)
			a.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- Ava's Devices ----

// anmaPlainAmount counts unrestricted copies only: a
// preset (untradeable, unbankable) copy never buys a fresh
// device.
func anmaPlainAmount(p *game.Player, itemID int) int {
	total := 0
	for _, item := range p.Inventory().Items() {
		if item.ID() == itemID && !item.IsPresetItem() &&
			!item.IsUntradeable() && !item.IsUnbankable() {
			total += item.Amount()
		}
	}
	return total
}

func anmaTakePlain(p *game.Player, itemID, amount int) {
	inv := p.Inventory()
	for slot, item := range inv.Items() {
		if amount <= 0 {
			break
		}
		if item.ID() != itemID || item.IsPresetItem() ||
			item.IsUntradeable() || item.IsUnbankable() {
			continue
		}
		take := min(amount, item.Amount())
		amount -= take
		if take >= item.Amount() {
			inv.SetItem(slot, game.NewItem(-1, 0))
		} else {
			item.SetAmount(item.Amount() - take)
			inv.SetItem(slot, item)
		}
	}
	inv.RefreshItems()
}

func (a *animalMagnetism) openDevices(p *game.Player) {
	if a.quest.GetStage(p) < anmaStageComplete {
		p.SendMessage("You need to complete Animal Magnetism before Ava will make you a device.")
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(anmaDevicesInterface)
	}
	// The device models are the cache's own; only the cost
	// text is sent.
	a.refreshDeviceCosts(p)
}

func anmaCanTradeIn(p *game.Player, row anmaDeviceRow) bool {
	return row.tradeIn != 0 && anmaPlainAmount(p, row.tradeIn) > 0
}

func (a *animalMagnetism) deviceCostText(p *game.Player, row anmaDeviceRow) string {
	part := func(text string, payable bool) string {
		if payable {
			return text
		}
		return "<str>" + text + "</str>"
	}
	first := part(itoa(row.coins)+" coins",
		anmaPlainAmount(p, anmaCoinsItem) >= row.coins)
	if row.tradeIn != 0 {
		first += " OR an " + part(row.tradeInName, anmaCanTradeIn(p, row))
	}
	lines := []string{first}
	if row.arrows != 0 {
		lines = append(lines, "AND "+part(
			itoa(anmaDeviceArrowCost)+" "+row.arrowsName,
			anmaPlainAmount(p, row.arrows) >= anmaDeviceArrowCost))
	}
	if row.head {
		lines = append(lines, "AND "+part("the head of Vorkath",
			anmaPlainAmount(p, anmaVorkathHeadItem) >= 1))
	}
	return strings.Join(lines, ",<br>")
}

func (a *animalMagnetism) refreshDeviceCosts(p *game.Player) {
	if p.GetInterfaceId() != anmaDevicesInterface {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for _, row := range anmaDeviceRows {
		sender.SendString(a.deviceCostText(p, row),
			(anmaDevicesInterface<<16)|row.info)
	}
}

func (a *animalMagnetism) deviceRefusal(p *game.Player, row anmaDeviceRow) string {
	if row.rangedLevel > 0 &&
		p.Skills().MaxLevel(game.SkillRanged) < row.rangedLevel {
		return "You need a Ranged level of at least " + itoa(row.rangedLevel) +
			" for " + row.name + "."
	}
	if row.quest != "" && !k132aQuestComplete(a.rt, p, row.quest) {
		return "You need to complete " + row.questName + " before Ava can make " +
			row.name + "."
	}
	return ""
}

func (a *animalMagnetism) deviceShortfall(p *game.Player, row anmaDeviceRow) string {
	tradeIn := anmaCanTradeIn(p, row)
	missing := (row.head && anmaPlainAmount(p, anmaVorkathHeadItem) < 1) ||
		(row.arrows != 0 && anmaPlainAmount(p, row.arrows) < anmaDeviceArrowCost) ||
		(!tradeIn && anmaPlainAmount(p, anmaCoinsItem) < row.coins)
	if missing {
		return row.refusal
	}
	if !tradeIn && !row.head && p81FreeSlots(p) < 1 {
		return "You don't have enough inventory space."
	}
	return ""
}

func (a *animalMagnetism) buyDevices(p *game.Player, row anmaDeviceRow, wanted int) {
	if p.GetInterfaceId() != anmaDevicesInterface || wanted <= 0 {
		return
	}
	if refusal := a.deviceRefusal(p, row); refusal != "" {
		p.SendMessage(refusal)
		return
	}
	bought := 0
	for bought < wanted {
		if shortfall := a.deviceShortfall(p, row); shortfall != "" {
			if bought == 0 {
				p.SendMessage(shortfall)
			}
			break
		}
		if row.head {
			anmaTakePlain(p, anmaVorkathHeadItem, 1)
		}
		if row.arrows != 0 {
			anmaTakePlain(p, row.arrows, anmaDeviceArrowCost)
		}
		if anmaCanTradeIn(p, row) {
			anmaTakePlain(p, row.tradeIn, 1)
		} else {
			anmaTakePlain(p, anmaCoinsItem, row.coins)
		}
		p81Give(p, row.itemID, 1)
		bought++
	}
	if bought == 0 {
		return
	}
	if row.diary {
		a.api.EmitCustomEvent("diary:task", map[string]any{
			"player": p,
			"diary":  "lumbridge",
			"task":   "purchase-an-upgraded-device-from-ava",
		})
	}
	a.refreshDeviceCosts(p)
}

func (a *animalMagnetism) handleDevicesButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	var row *anmaDeviceRow
	for i := range anmaDeviceRows {
		if (anmaDevicesInterface<<16)|anmaDeviceRows[i].button == event.ButtonID {
			row = &anmaDeviceRows[i]
			break
		}
	}
	if row == nil || p.GetInterfaceId() != anmaDevicesInterface {
		return true
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	switch op {
	case 3: // Buy-X
		r := *row
		p.SetEnteredAmountAction(&game.EnteredAmountAction{
			Execute: func(amount int) {
				if amount < 0 {
					amount = 0
				}
				a.buyDevices(p, r, amount)
			},
		})
		if sender := p81SenderOf(p); sender != nil {
			sender.SendClientScript(108, game.ClientScriptString("Enter amount:"))
		}
	case 1:
		a.buyDevices(p, *row, 1)
	case 2:
		a.buyDevices(p, *row, 5)
	default: // Buy-All
		a.buyDevices(p, *row, 28)
	}
	return true
}

// ---- interactions ----

func (a *animalMagnetism) handleNpcInteraction(event *plugins.NpcInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	option := p81NpcOptionOf(event)
	if event.NpcID == anmaAvaNPC && strings.EqualFold(option, "Devices") {
		event.Handled = true
		a.openDevices(p)
		return
	}
	if event.NpcID == anmaAvaNPC && a.quest.GetStage(p) == 0 &&
		!a.meetsRequirements(p) {
		if !strings.EqualFold(option, "Talk-to") {
			return
		}
		event.Handled = true
		a.notifyRequirements(p)
		a.rt.startTranscript(p, anmaAvaNPC, anmaPage,
			"starting-out-trying-to-trade-ava", event.NPC)
		return
	}
	if !anmaMalcolmNPCs[event.NpcID] ||
		a.quest.GetStage(p) != anmaStageMalcolmAmulet ||
		!strings.EqualFold(option, "Talk-to") {
		return
	}
	event.Handled = true
	a.setStage(p, anmaStageCutscene)
	a.playCutscene(p, event.NpcID, event.NPC)
}

// playCutscene chains the setup and catching-the-chicken
// variants in one conversation.
func (a *animalMagnetism) playCutscene(p *game.Player, npcID int, npc *game.NPC) {
	const setup = "the-alive-undead-chickens-returning-to-alice-speaking-to-malcolm-again"
	cutscene := a.variantSteps(
		"the-alive-undead-chickens-returning-to-alice-catching-the-chicken")
	if len(cutscene) == 0 {
		a.rt.startTranscript(p, npcID, anmaPage, setup, npc)
		return
	}
	a.rt.startTranscriptSelect(p, npcID, anmaPage, setup, npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return append(append([]definition.DialogueStep(nil), steps...), cutscene...)
		})
}

func (a *animalMagnetism) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event.NpcID != anmaAvaNPC ||
		a.quest.GetStage(event.Player) >= anmaStageWitch {
		return
	}
	event.Handled = true
	variant, ok := anmaAvaItemVariants[event.ItemID]
	if !ok {
		variant = "starting-out-using-items-on-ava-other-items"
	}
	a.rt.startTranscript(event.Player, anmaAvaNPC, anmaPage, variant, event.Target)
}

func (a *animalMagnetism) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if ids[anmaHammerItem] && ids[anmaSelectedIronItem] {
		if a.quest.GetStage(p) != anmaStageMagnet ||
			!p81Has(p, anmaSelectedIronItem, 1) {
			return
		}
		event.Handled = true
		loc := p.Location()
		inMine := loc.Z == 0 && loc.X >= 2971 && loc.X <= 2987 &&
			loc.Y >= 3234 && loc.Y <= 3248
		switch {
		case !inMine:
			a.rt.startTranscript(p, anmaWitchNPC, anmaPage,
				"magnetism-helpful-witch-using-hammer-on-selected-iron-without-being-in-rimmington-mine", nil)
		case p.Facing != game.DirNorth:
			a.rt.startTranscript(p, anmaWitchNPC, anmaPage,
				"magnetism-helpful-witch-using-hammer-on-selected-iron-without-facing-north", nil)
		default:
			p81Delete(p, anmaSelectedIronItem, 1)
			p81Give(p, anmaBarMagnetItem, 1)
			a.rt.startTranscript(p, anmaWitchNPC, anmaPage,
				"magnetism-helpful-witch-using-hammer-on-selected-iron-as-intended", nil)
		}
		return
	}

	if !anmaContainerParts[event.UsedItemID] ||
		!anmaContainerParts[event.UsedWithItemID] {
		return
	}
	stage := a.quest.GetStage(p)
	if stage != anmaStageBuild && stage != anmaStageContainer {
		return
	}
	event.Handled = true
	hasPattern := p81Has(p, anmaPatternItem, 1)
	hasLeather := p81Has(p, anmaHardLeatherItem, 1)
	hasButtons := p81Has(p, anmaButtonsItem, 1)
	if hasPattern && hasLeather && hasButtons {
		p81Delete(p, anmaPatternItem, 1)
		p81Delete(p, anmaHardLeatherItem, 1)
		p81Delete(p, anmaButtonsItem, 1)
		p81Give(p, anmaContainerItem, 1)
		a.setStage(p, anmaStageContainer)
		return
	}
	variant := "the-final-component-handing-in-the-notes-trying-to-combine-buttons-and-leather-without-a-pattern"
	if hasPattern && !hasLeather {
		variant = "the-final-component-handing-in-the-notes-trying-to-combine-buttons-with-pattern-without-hard-leather"
	} else if hasPattern {
		variant = "the-final-component-handing-in-the-notes-trying-to-combine-hard-leather-with-pattern-without-buttons"
	}
	a.rt.startTranscript(p, anmaAvaNPC, anmaPage, variant, nil)
}

// ---- research-notes puzzle ----

type anmaDisplaySender interface {
	SendInterfaceDisplayState(uid int, hide bool)
}

func (a *animalMagnetism) renderNotesPuzzle(p *game.Player, state map[int]bool) {
	sender, _ := p.Session.(anmaDisplaySender)
	if sender == nil {
		return
	}
	for _, sw := range anmaNotesSwitches {
		off := state[sw.root]
		sender.SendInterfaceDisplayState((anmaNotesPuzzleGroup<<16)|sw.root, off)
		sender.SendInterfaceDisplayState((anmaNotesPuzzleGroup<<16)|sw.alternateRoot, !off)
	}
}

func (a *animalMagnetism) handleTranslateNotes(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != anmaResearchNotesItem ||
		a.quest.GetStage(p) != anmaStageTranslate ||
		!p81Has(p, anmaResearchNotesItem, 1) {
		return false
	}
	event.Handled = true
	a.notePuzzles[p] = map[int]bool{}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(anmaNotesPuzzleGroup)
	}
	a.renderNotesPuzzle(p, a.notePuzzles[p])
	return true
}

func (a *animalMagnetism) handleNotesPuzzleButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	if event.ButtonID>>16 != anmaNotesPuzzleGroup {
		return true
	}
	if a.quest.GetStage(p) != anmaStageTranslate {
		delete(a.notePuzzles, p)
		return true
	}
	if !p81Has(p, anmaResearchNotesItem, 1) {
		delete(a.notePuzzles, p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		return true
	}
	if p.GetInterfaceId() != anmaNotesPuzzleGroup {
		return true
	}
	state := a.notePuzzles[p]
	if state == nil {
		return true
	}
	root, ok := anmaNotesSwitchByWidget[event.ButtonID&0xffff]
	if !ok {
		return true
	}
	event.Handled = true
	if state[root] {
		delete(state, root)
	} else {
		state[root] = true
	}
	a.renderNotesPuzzle(p, state)
	solved := len(state) == len(anmaNotesSwitchesOff)
	if solved {
		for root := range anmaNotesSwitchesOff {
			if !state[root] {
				solved = false
				break
			}
		}
	}
	if !solved {
		return true
	}
	delete(a.notePuzzles, p)
	a.notesAwaiting[p] = true
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	a.rt.startTranscript(p, anmaAvaNPC, anmaPage,
		"research-and-development-talking-to-ava-again-successfully-translating-the-notes", nil)
	return true
}

func (a *animalMagnetism) handleInterfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if pointer, isPointer := payload.(*game.InterfaceClosedEvent); isPointer && pointer != nil {
			event, ok = *pointer, true
		}
	}
	if ok && event.InterfaceID == anmaNotesPuzzleGroup {
		delete(a.notePuzzles, event.Player)
	}
}

func (a *animalMagnetism) clearNotesPuzzle(p *game.Player) {
	delete(a.notePuzzles, p)
	delete(a.notesAwaiting, p)
}

// handleCanEquip: the crone-made amulet is ghost-only wear.
func (a *animalMagnetism) handleCanEquip(event *plugins.CanEquipEvent) {
	if event.Item.ID() != anmaCroneAmuletItem &&
		event.Item.ID() != anmaCroneAmulet2Item {
		return
	}
	allow := false
	event.Allow = &allow
	a.rt.startTranscript(event.Player, anmaOldCroneNPC, anmaPage,
		"the-alive-undead-chickens-obtaining-the-amulet-trying-to-equip-the-crone-made-amulet", nil)
}

// handleChopUndeadTree: chopping progress is independent
// of the tree's ordinary attacks; a blessed axe cuts twigs
// during or after the quest once the notes stage is
// reached.
func (a *animalMagnetism) handleChopUndeadTree(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := a.quest.GetStage(p)
	if stage < anmaStageTree {
		return false
	}
	event.Handled = true
	if stage >= anmaStageTwigs && p81Has(p, anmaBlessedAxeItem, 1) {
		if rand.Float64() < 0.5 {
			if !p81Has(p, anmaUndeadTwigsItem, 1) &&
				p.Inventory().GetAddableAmount(game.NewItem(anmaUndeadTwigsItem, 1)) > 0 {
				p81Give(p, anmaUndeadTwigsItem, 1)
				p.Skills().AddExperiences(game.SkillWoodcutting, anmaTwigWoodcuttingXP)
				a.rt.startTranscript(p, anmaTreeNPC, anmaPage,
					"the-bark-has-bite-a-slayer-s-perspective-successfully-chopping-an-undead-tree", event.NPC)
			}
		} else {
			a.rt.startTranscript(p, anmaTreeNPC, anmaPage,
				"the-bark-has-bite-a-slayer-s-perspective-failing-to-chop-an-undead-tree", event.NPC)
		}
		return true
	}
	if stage == anmaStageTree {
		a.setStage(p, anmaStageTurael)
	}
	variant := "the-bark-has-bite-handing-the-magnet-to-ava-trying-to-chop-an-undead-tree-without-mithril-axe-or-better-or-without-carrying-an-axe"
	if anmaHasGoodAxe(p) {
		variant = "the-bark-has-bite-handing-the-magnet-to-ava-trying-to-chop-an-undead-tree-with-mithril-axe-or-better"
	}
	a.rt.startTranscript(p, anmaTreeNPC, anmaPage, variant, event.NPC)
	return true
}

func (a *animalMagnetism) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= anmaStageComplete:
		return []string{
			"<str>I fetched two undead chickens for Ava and helped Malcolm</str>",
			"<str>and Alice talk again with a crone-made amulet.</str>",
			"<str>I built her arrow-making device and she rewarded me.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage <= 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Ava</col> in the",
			"<col=800000>Draynor Manor</col> west wing.",
			"",
			"I must have completed <col=800000>The Restless Ghost</col>,",
			"<col=800000>Ernest the Chicken</col> and <col=800000>Priest in Peril</col>.",
		}
	case stage <= anmaStageCroneHair:
		return []string{
			"Ava wants two <col=800000>undead chickens</col> from the farm west",
			"of the Ectofuntus. Alice said to speak to her dead husband",
			"<col=800000>Malcolm</col>, and Alice now wants a witch to make",
			"an amulet so she can speak to him herself.",
		}
	case stage <= anmaStageMalcolmAmulet:
		return []string{
			"The <col=800000>Old crone</col> made a <col=800000>crone-made amulet</col> from",
			"Alice's hair. I should give it to <col=800000>Malcolm</col>.",
		}
	case stage <= anmaStageChickenOne:
		return []string{
			"Malcolm can talk to Alice now. I should buy two",
			"<col=800000>undead chickens</col> from him for 10 ecto-tokens each",
			"and take them to <col=800000>Ava</col>.",
		}
	case stage <= anmaStageWitchBars:
		return []string{
			"Ava needs a <col=800000>magnet</col> next. She told me to ask the",
			"<col=800000>Witch</col> in Draynor Manor, who wants 5 iron bars.",
		}
	case stage <= anmaStageMagnet:
		return []string{
			"The Witch gave me a <col=800000>selected iron</col>. I must hammer it",
			"in the <col=800000>Rimmington mine</col> to make a magnet, then",
			"give it to <col=800000>Ava</col>.",
		}
	case stage <= anmaStageTuraelAxe:
		return []string{
			"Ava needs <col=800000>undead twigs</col> from the trees around the",
			"manor. My axe bounces off, so I should ask",
			"<col=800000>Turael</col> in Burthorpe for a blessed axe.",
		}
	case stage <= anmaStageNotes:
		return []string{
			"I have the <col=800000>blessed axe</col>. I should cut an",
			"<col=800000>undead tree</col> and bring the twigs to <col=800000>Ava</col>.",
		}
	case stage <= anmaStageTranslate:
		return []string{
			"Ava gave me <col=800000>research notes</col>. I should translate them.",
		}
	case stage <= anmaStageGiveNotes:
		return []string{
			"I translated the notes. I should take them back to <col=800000>Ava</col>.",
		}
	case stage <= anmaStageBuild:
		return []string{
			"Ava gave me a <col=800000>pattern</col>. I should combine it with",
			"<col=800000>hard leather</col> and <col=800000>polished buttons</col>.",
		}
	}
	return []string{
		"I have made <col=800000>a container</col>. I should give it to",
		"<col=800000>Ava</col> to finish her device.",
	}
}

func (a *animalMagnetism) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCrafting, 1000)
	p.Skills().AddExperiences(game.SkillFletching, 1000)
	p.Skills().AddExperiences(game.SkillSlayer, 1000)
	p.Skills().AddExperiences(game.SkillWoodcutting, 2500)
	itemID := anmaAttractorItem
	if p.Skills().MaxLevel(game.SkillRanged) >= 50 {
		itemID = anmaAccumulatorItem
	}
	giveReward(p, itemID, 1)
}

func registerAnimalMagnetism(rt *runtime, api *plugins.Api) *animalMagnetism {
	a := &animalMagnetism{
		rt: rt, api: api,
		notePuzzles:   map[*game.Player]map[int]bool{},
		notesAwaiting: map[*game.Player]bool{},
	}
	a.quest = rt.registerQuest(api, QuestDef{
		Key:             "animal_magnetism",
		Name:            anmaPage,
		VarpID:          anmaVarp,
		HasVarp:         true,
		VarbitID:        anmaVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(anmaStageStarted),
		CompletionValue: intPtr(anmaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 1000, Label: "Crafting"},
			{SkillID: game.SkillFletching, Amount: 1000, Label: "Fletching"},
			{SkillID: game.SkillSlayer, Amount: 1000, Label: "Slayer"},
			{SkillID: game.SkillWoodcutting, Amount: 2500, Label: "Woodcutting"},
		},
		ScrollItemID:    intPtr(anmaAttractorItem),
		RewardItemLabel: "Ava's attractor (or accumulator at 50 Ranged)",
		BuildJournal:    a.buildJournal,
		OnReward:        a.grantReward,
	})

	api.OnNpcDialogueVariant(a.selectVariant)
	api.OnNpcDialogueCondition(a.answerCondition)
	api.OnBeforeNpcInteraction(a.handleNpcInteraction)
	api.OnNpcInteraction("<col=00ffff>Undead tree</col>",
		map[string]plugins.NpcInteractionHandler{"Chop": a.handleChopUndeadTree})
	api.OnCustomEvent("npc-dialogue:choice", a.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", a.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", a.handleAction)
	api.OnCustomEvent("npc-dialogue:line", a.handleLine)
	api.OnItemOnNpc(a.handleItemOnNpc, nil)
	api.OnItemOnItem(a.handleItemOnItem, nil)
	api.OnItemActionNamed("Research notes",
		map[string]plugins.ItemActionHandler{"Translate": a.handleTranslateNotes}, nil)
	api.OnInterfaceActionButton(anmaNotesPuzzleButtons(), a.handleNotesPuzzleButton)
	api.OnInterfaceActionButton(anmaDeviceButtons(), a.handleDevicesButton)
	api.OnCustomEvent("interface:closed", a.handleInterfaceClosed)
	api.OnCanEquip(a.handleCanEquip)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			a.clearNotesPuzzle(event.Player)
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			a.clearNotesPuzzle(event.Player)
		}
	})
	return a
}
