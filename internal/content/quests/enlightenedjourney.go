package quests

import (
	"reflect"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Enlightened Journey (EnlightenedJourney.Quest.js, 1,204
// lines, members). Auguste on Entrana tests his balloon
// design: an origami balloon first experiment, a second
// experiment, then the real balloon's materials (dyes,
// sandbags, silk, bowl, willow branches from his sapling),
// the basket frame, and a first flight to Taverley flown
// through the balloon controls (the "taverley" route).
// Words come from the "Enlightened Journey" transcript
// page; post-quest chatter from the "Auguste" page.
//
// Stages (durable plugin stages; varbit 2866 "zep_quest",
// varp 912 bits 0-7, carries the native phases
// 0/20/40/60/70/80/90/100/200): 1 accepted, 2 first
// experiment done, 3 second experiment done, 4 sapling
// handed over (gathering materials), 5 basket built,
// 6 balloon assembled, 7 landed in Taverley, 8 complete.
// Sibling varbits 2867 (basket/balloon Entrana locs) and
// 2868 (Taverley Auguste/Assistant Stan multi) are
// mirrored at the beats the objects change and on login.
//
// Requirements: 20 Quest points, 20 Firemaking, 30
// Farming, 36 Crafting (all boostable, current level).
// Rewards: 1 Quest point, 2,000 Crafting, 3,000 Farming,
// 1,500 Woodcutting and 4,000 Firemaking XP, the bomber
// jacket and cap, and the balloon transport system.
//
// Gaps (upstream's own, kept): no recording of the quest
// flight exists (screens/crash tiles calibrated); the
// construction diagram step is owned silently; the
// post-quest balloon transport interface is not
// implemented (only the Taverley->Entrana return leg
// teleports); the sapling grows on this plugin's own
// clock (4h, then 6 branches per 30min; agent:advance-time
// moves it); cutscenes are words only; the bomber
// jacket/cap reclaim option is hidden.
// Go-side gap: no BalloonTransport producer exists yet, so
// "balloon-transport:can-pay" / ":quest-flight" are
// emitted as upstream-shaped map payloads and the flight
// cannot start until that module lands (the landed/crashed
// consumers below are ready for it); storage logs therefore
// never count toward the fuel check yet.

const (
	ejPage        = "Enlightened Journey"
	ejAugustePage = "Auguste"
	ejStartHook   = "quest:enlightened-journey:start"

	ejVarp               = 912
	ejVarbitQuest        = 2866 // zep_quest
	ejVarbitMultiBasket  = 2867 // 0 frame, 1 basket, 2 balloon
	ejVarbitMultiPiccard = 2868 // 1 Auguste, 2 Assistant Stan

	ejStageStarted          = 1
	ejStageFirstExperiment  = 2
	ejStageSecondExperiment = 3
	ejStageMaterials        = 4
	ejStageBasketBuilt      = 5
	ejStageBalloonReady     = 6
	ejStageLanded           = 7
	ejStageComplete         = 8

	ejAugusteNPC       = 4715 // Entrana
	ejAugusteCutscene  = 4716
	ejAugusteCrashSea  = 4717
	ejAugusteCrashWood = 4718

	ejPapyrus         = 970
	ejPapyrusNoted    = 971
	ejBallOfWool      = 1759
	ejBallOfWoolNoted = 1760
	ejPotatoes        = 5438 // sack of potatoes (10)
	ejPotatoesNoted   = 5439
	ejCandle          = 36 // unlit
	ejCandleNoted     = 37
	ejBlackCandle     = 38
	ejRedDye          = 1763
	ejYellowDye       = 1765
	ejSandbag         = 9943
	ejSilk            = 950
	ejSilkNoted       = 951
	ejBowl            = 1923
	ejBowlNoted       = 1924
	ejUnfiredBowl     = 1791
	ejBalloonStruct   = 9933
	ejOrigamiBalloon  = 9934
	ejAugusteSapling  = 9932
	ejApples          = 5386 // basket of apples (5)
	ejWillowBranch    = 5933
	ejSecateurs       = 5329
	ejLogs            = 1511
	ejTinderbox       = 590
	ejCoins           = 995
	ejEmptySack       = 5418
	ejBomberJacket    = 9944
	ejBomberCap       = 9945

	// The Entrana basket multi-loc 19133 transforms on
	// varbit 2867 to the frame (19132) / basket (19128);
	// item-on-object sees the map loc id.
	ejBasketFrameChild = 19132
	ejBasketMultiLoc   = 19133
	ejPlankObject      = 19126 // zep_plank, sea crash exit
	ejDirtObject       = 19125 // zep_dirt_exit, woods crash exit

	ejFlagsAttr   = "quest.enlightened_journey.flags"
	ejSaplingAttr = "quest.enlightened_journey.sapling"
	// Set once Auguste has flown the player back to
	// Entrana: Assistant Stan keeps Taverley's balloon.
	ejStanAttr = "quest.enlightened_journey.taverley_stan"

	ejBitRedDye       = 1 << 0
	ejBitYellowDye    = 1 << 1
	ejBitSandbags     = 1 << 2
	ejBitSilk         = 1 << 3
	ejBitBowl         = 1 << 4
	ejBitSaplingGiven = 1 << 5

	ejWillowGrowthMs       = 4 * 60 * 60 * 1000
	ejBranchRegrowMs       = 30 * 60 * 1000
	ejSaplingReplaceCost   = 30000
	ejQuestPointReq        = 20
	ejFiremakingReq        = 20
	ejFarmingReq           = 30
	ejCraftingReq          = 36
	ejTestPapyrus          = 3
	ejExperimentTwoPapyrus = 2
	ejRequiredSandbags     = 8
	ejRequiredSilk         = 10
	ejRequiredBranches     = 12
	ejBranchesPerCut       = 6
	ejFlightLogs           = 10
	ejMaxFlightWeightKg    = 40
	ejPiccardAuguste       = 1
	ejPiccardStan          = 2
	ejFlightStation        = "taverley"
	ejTaverleyRadius       = 20
)

var (
	ejAugusteNPCIDs = map[int]bool{
		ejAugusteNPC: true, ejAugusteCutscene: true,
		ejAugusteCrashSea: true, ejAugusteCrashWood: true,
	}
	// Dyed origami balloons, yellow through black.
	ejDyedBalloons = []int{9935, 9936, 9937, 9938, 9939, 9940, 9941, 9942}
	ejSandPits     = map[int]bool{
		36563: true, 14890: true, 37391: true, 37392: true, 50733: true,
	}
	ejBasketFrames = map[int]bool{ejBasketFrameChild: true, ejBasketMultiLoc: true}

	ejTaverleyLanding = game.Location{X: 2938, Y: 3421, Z: 0}
	ejEntranaArrival  = game.Location{X: 2808, Y: 3354, Z: 0}
	ejFaladorEast     = game.Location{X: 3058, Y: 3374, Z: 0}

	ejCrashVariant = map[int]string{
		ejAugusteCrashSea:  "getting-ready-for-first-flight-failing-on-the-second-stage",
		ejAugusteCrashWood: "getting-ready-for-first-flight-failing-on-the-final-stage",
	}
	ejContrabandSlots = []int{
		game.HeadSlot, game.WeaponSlot, game.BodySlot,
		game.ShieldSlot, game.LegSlot,
	}
)

// ejSapling is the planted sapling's persisted record.
type ejSapling struct {
	X, Y, Z      int
	PlantedAt    int64
	BranchesAt   int64
	NextBranches int64
}

type enlightenedJourney struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// materialCheck holds the matching material-check
	// branch line per player (has=false is the "none of
	// the materials" branch, whose words stand).
	materialCheck map[*game.Player]ejMaterialLine
}

type ejMaterialLine struct {
	line string
	has  bool
}

func (e *enlightenedJourney) flags(p *game.Player) int { return p81Attr(p, ejFlagsAttr) }

func (e *enlightenedJourney) hasFlag(p *game.Player, bit int) bool {
	return e.flags(p)&bit != 0
}

func (e *enlightenedJourney) setFlag(p *game.Player, bit int) {
	p.SetAttribute(ejFlagsAttr, e.flags(p)|bit)
}

func ejHasUnlitCandle(p *game.Player) bool {
	return p81Has(p, ejCandle, 1) || p81Has(p, ejBlackCandle, 1)
}

func (e *enlightenedJourney) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return p81Attr(p, questPointsAttribute) >= ejQuestPointReq &&
		skills.CurrentLevel(game.SkillFiremaking) >= ejFiremakingReq &&
		skills.CurrentLevel(game.SkillFarming) >= ejFarmingReq &&
		skills.CurrentLevel(game.SkillCrafting) >= ejCraftingReq
}

func ejHasTestMaterials(p *game.Player) bool {
	return p81Has(p, ejPotatoes, 1) && ejHasUnlitCandle(p) &&
		p81Has(p, ejBallOfWool, 1) && p81Has(p, ejPapyrus, ejTestPapyrus)
}

func ejHasNotedTestMaterials(p *game.Player) bool {
	return p81Has(p, ejPotatoesNoted, 1) && p81Has(p, ejCandleNoted, 1) &&
		p81Has(p, ejBallOfWoolNoted, 1) && p81Has(p, ejPapyrusNoted, ejTestPapyrus)
}

func ejAttrInt64(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	}
	return 0
}

func (e *enlightenedJourney) saplingRecord(p *game.Player) *ejSapling {
	raw, ok := p.GetAttribute(ejSaplingAttr).(map[string]any)
	if !ok || raw == nil {
		return nil
	}
	return &ejSapling{
		X: int(ejAttrInt64(raw["x"])), Y: int(ejAttrInt64(raw["y"])),
		Z:            int(ejAttrInt64(raw["z"])),
		PlantedAt:    ejAttrInt64(raw["plantedAt"]),
		BranchesAt:   ejAttrInt64(raw["branchesAt"]),
		NextBranches: ejAttrInt64(raw["nextBranchesAt"]),
	}
}

func (e *enlightenedJourney) saveSapling(p *game.Player, record *ejSapling) {
	if record == nil {
		p.SetAttribute(ejSaplingAttr, nil)
		return
	}
	p.SetAttribute(ejSaplingAttr, map[string]any{
		"x": record.X, "y": record.Y, "z": record.Z,
		"plantedAt": record.PlantedAt, "branchesAt": record.BranchesAt,
		"nextBranchesAt": record.NextBranches,
	})
}

func (e *enlightenedJourney) hasFollower(p *game.Player) bool {
	if e.rt.npcsFunc == nil {
		return false
	}
	for _, npc := range e.rt.npcsFunc() {
		if npc != nil && npc.IsPet() && npc.Owner() == p {
			return true
		}
	}
	return false
}

// carriedWeightKg is inventory + worn weight in kg: the
// cache weights are grams and a stack counts once.
func ejCarriedWeightKg(p *game.Player) float64 {
	src := p.ItemDefinitions()
	if src == nil {
		return 0
	}
	grams := 0
	add := func(items []game.Item) {
		for _, item := range items {
			if item.ID() > 0 && item.Amount() > 0 {
				grams += src.WeightGrams(item.ID())
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		add(inv.Items())
	}
	if equip := p.Equipment(); equip != nil {
		add(equip.Items())
	}
	return float64(grams) / 1000
}

func ejHasContraband(p *game.Player) bool {
	equip := p.Equipment()
	if equip == nil {
		return false
	}
	for _, slot := range ejContrabandSlots {
		if equip.ItemAt(slot).ID() > 0 {
			return true
		}
	}
	return false
}

func ejNearTaverley(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == ejTaverleyLanding.Z &&
		max(absInt(loc.X-ejTaverleyLanding.X), absInt(loc.Y-ejTaverleyLanding.Y)) <= ejTaverleyRadius
}

func (e *enlightenedJourney) allMaterialsHanded(p *game.Player) bool {
	value := e.flags(p)
	return value&(ejBitRedDye|ejBitYellowDye) == ejBitRedDye|ejBitYellowDye &&
		value&(ejBitSandbags|ejBitSilk|ejBitBowl) == ejBitSandbags|ejBitSilk|ejBitBowl
}

func ejBankHas(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

// ---- transcript selection ----

func (e *enlightenedJourney) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !ejAugusteNPCIDs[ctx.NpcID] {
		return nil
	}
	p := ctx.Player
	// Auguste at a crash site talks about the crash.
	if variant, ok := ejCrashVariant[ctx.NpcID]; ok {
		return p81Variant(ejPage, variant)
	}
	stage := e.quest.GetStage(p)
	switch {
	case stage >= ejStageComplete:
		if ejNearTaverley(p) {
			return p81Variant(ejPage,
				"landing-in-taverley-talking-to-auguste-again-before-he-is-replaced-with-assistant-stan")
		}
		return p81Variant(ejAugustePage, "subsequent-dialogues-after-enlightened-journey")
	case stage >= ejStageLanded:
		return p81Variant(ejPage, "landing-in-taverley-talking-to-auguste")
	case stage >= ejStageBalloonReady:
		return p81Variant(ejPage, "getting-ready-for-first-flight")
	case stage >= ejStageBasketBuilt:
		return p81Variant(ejPage, "making-the-basket-frame")
	case stage >= ejStageMaterials:
		planted := e.saplingRecord(p) != nil
		switch {
		case e.allMaterialsHanded(p) && planted:
			return p81Variant(ejPage, "preparing-for-the-expedition-talking-to-him-after-planting-his-sapling-and-handing-in-all-the-ingredients")
		case e.allMaterialsHanded(p):
			return p81Variant(ejPage, "preparing-for-the-expedition-talking-to-him-before-planting-his-sapling-but-after-delivering-all-the-required-materials")
		case planted:
			return p81Variant(ejPage, "preparing-for-the-expedition-talking-to-him-after-planting-his-sapling")
		default:
			return p81Variant(ejPage, "preparing-for-the-expedition")
		}
	case stage >= ejStageSecondExperiment:
		return p81Variant(ejPage, "talking-to-him-after-the-second-experiment")
	case stage >= ejStageFirstExperiment:
		return p81Variant(ejPage, "second-experiment")
	case stage < ejStageStarted:
		// The requirements condition lives in this variant.
		return p81Variant(ejPage, "starting-off")
	}
	// Stage 1: explanation until the player carries
	// something, then the material check tree; a crafted
	// test balloon jumps straight to the hand-in.
	for _, dyed := range ejDyedBalloons {
		if p81Has(p, dyed, 1) {
			return p81Variant(ejPage, "making-the-origami-balloon-giving-auguste-a-dyed-origami-balloon")
		}
	}
	if p81Has(p, ejOrigamiBalloon, 1) {
		return p81Variant(ejPage, "showing-auguste-the-finished-origami-balloon")
	}
	if p81Has(p, ejBalloonStruct, 1) {
		if ejHasUnlitCandle(p) {
			return p81Variant(ejPage, "returning-to-auguste-talking-to-auguste-with-the-required-materials-before-making-an-origami-balloon")
		}
		return p81Variant(ejPage, "returning-to-auguste-talking-to-auguste-after-losing-the-required-materials-before-finishing-origami-balloon")
	}
	if p81Has(p, ejPotatoes, 1) || ejHasUnlitCandle(p) ||
		p81Has(p, ejBallOfWool, 1) || p81Has(p, ejPapyrus, 1) {
		return p81Variant(ejPage, "returning-to-auguste")
	}
	return p81Variant(ejPage, "talking-to-auguste-a-second-time")
}

// ejHandedAfter reads the hand-in flags plus the hand-in
// being offered now (the "all handed in" prose runs
// during flatten, before the branch's side effect).
func ejAllHanded(value int, offering string) bool {
	red := value&ejBitRedDye != 0 || offering == "red" || offering == "both"
	yellow := value&ejBitYellowDye != 0 || offering == "yellow" || offering == "both"
	sandbags := value&ejBitSandbags != 0 || offering == "sandbags"
	silk := value&ejBitSilk != 0 || offering == "silk"
	bowl := value&ejBitBowl != 0 || offering == "bowl"
	return red && yellow && sandbags && silk && bowl
}

// The "returning-to-auguste" material check is one linear
// run of action steps; only the first branch would ever
// play, so the matching branch's line replaces it and the
// second line is skipped.
const (
	ejMaterialFirstLine  = "You don't seem to have any of the materials."
	ejMaterialSecondLine = "You need a ball of wool, three sheets of papyrus, an unlit candle, and a full sack of potatoes."
)

var ejMaterialCheckSteps = map[string]bool{
	"z6RQyn": true, "-UmZ63": true, "5cwqWQ": true, "a2qEIY": true,
	"bgfFnU": true, "ttK5jE": true, "JZix1q": true, "pZQt5d": true,
	"jiG0jf": true, "bX_rGF": true, "wAEHdD": true, "IWdusE": true,
	"g2Pkk7": true, "vzelP9": true, "uXESbf": true, "jB3Ip-": true,
	"FREc6N": true, "t8v67i": true,
}

func ejMaterialCheckLine(p *game.Player) ejMaterialLine {
	potatoes := p81Has(p, ejPotatoes, 1)
	candle := ejHasUnlitCandle(p)
	wool := p81Has(p, ejBallOfWool, 1)
	papyrus := 0
	if inv := p.Inventory(); inv != nil {
		papyrus = inv.GetAmount(ejPapyrus)
	}
	three := papyrus >= 3
	oneOrTwo := papyrus >= 1 && papyrus <= 2
	low := papyrus <= 2
	line := func(text string) ejMaterialLine { return ejMaterialLine{line: text, has: true} }
	switch {
	case !potatoes && !candle && !wool && papyrus == 0:
		return ejMaterialLine{}
	case potatoes && candle && wool && low:
		return line("You need more papyrus.")
	case potatoes && candle && three && !wool:
		return line("You need a ball of wool.")
	case potatoes && candle && low && !wool:
		return line("You need more papyrus and a ball of wool.")
	case potatoes && three && wool && !candle:
		return line("You need an unlit candle.")
	case potatoes && oneOrTwo && wool && !candle:
		return line("You need papyrus and an unlit candle.")
	case candle && three && wool && !potatoes:
		return line("You need a full sack of potatoes.")
	case candle && oneOrTwo && wool && !potatoes:
		return line("You need more papyrus and a full sack of potatoes.")
	case potatoes && three && !candle && !wool:
		return line("You need a ball of wool and an unlit candle.")
	case potatoes && wool && !candle && low:
		return line("You need papyrus and an unlit candle.")
	case candle && three && !potatoes && !wool:
		return line("You need a ball of wool and a full sack of potatoes.")
	case candle && wool && !potatoes && low:
		return line("You need more papyrus and a full sack of potatoes.")
	case wool && !potatoes && !candle && low:
		return line("You need more papyrus, a full sack of potatoes, and an unlit candle.")
	case three && wool && !potatoes && !candle:
		return line("You need an unlit candle and a full sack of potatoes.")
	case potatoes && !candle && !wool && low:
		return line("You need a ball of wool, an unlit candle, and papyrus.")
	case candle && !potatoes && !wool && low:
		return line("You need a ball of wool, papyrus, and a full sack of potatoes.")
	case !potatoes && !candle && !wool && oneOrTwo:
		return line("You need more papyrus, a full sack of potatoes, and an unlit candle.")
	default:
		return line("You need a ball of wool, an unlit candle, and a full sack of potatoes.")
	}
}

func (e *enlightenedJourney) handleLine(event *game.NpcDialogueLineEvent) {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NPCID] {
		return
	}
	replacement, ok := e.materialCheck[event.Player]
	if !ok {
		return
	}
	switch event.Text {
	case ejMaterialFirstLine:
		if replacement.has {
			event.Text = replacement.line
			return // keep the marker so line two drops
		}
		delete(e.materialCheck, event.Player)
	case ejMaterialSecondLine:
		if replacement.has {
			event.Skip = true
		}
		delete(e.materialCheck, event.Player)
	}
}

func (e *enlightenedJourney) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	value := e.flags(p)
	saplingHeld := p81Has(p, ejAugusteSapling, 1)
	saplingBanked := ejBankHas(p, ejAugusteSapling)
	switch event.StepID {
	case "c0LchB": // without the requirements
		return p81Answer(!e.meetsRequirements(p))
	case "rCPuDJ":
		return p81Answer(ejHasTestMaterials(p))
	case "8VDUe9":
		return p81Answer(ejHasNotedTestMaterials(p))
	case "bhVUCf":
		return p81Answer(p81Has(p, ejPotatoes, 1) && p81Has(p, ejPapyrus, ejExperimentTwoPapyrus))
	case "_OGIzV":
		return p81Answer(!p81Has(p, ejPotatoes, 1) && !p81Has(p, ejPapyrus, ejExperimentTwoPapyrus))
	case "e-wFDO":
		return p81Answer(!p81Has(p, ejPotatoes, 1))
	case "iBZETA":
		return p81Answer(!p81Has(p, ejPapyrus, ejExperimentTwoPapyrus))
	case "gxuWQU":
		return p81Answer(!e.hasFlag(p, ejBitSaplingGiven) && p81FreeSlots(p) >= 2)
	case "j8tHw1":
		return p81Answer(!e.hasFlag(p, ejBitSaplingGiven) && p81FreeSlots(p) < 2)
	case "2_FjSs":
		return p81Answer(p81Has(p, ejRedDye, 1) && p81Has(p, ejYellowDye, 1))
	case "ONkEG7":
		return p81Answer(p81Has(p, ejYellowDye, 1) && !p81Has(p, ejRedDye, 1))
	case "tLaQYR":
		return p81Answer(p81Has(p, ejRedDye, 1) && !p81Has(p, ejYellowDye, 1))
	case "nP0BFo":
		return p81Answer(!p81Has(p, ejRedDye, 1) && !p81Has(p, ejYellowDye, 1) &&
			value&(ejBitRedDye|ejBitYellowDye) == 0)
	case "jNUi7l":
		return p81Answer(!p81Has(p, ejRedDye, 1) && value&ejBitYellowDye != 0)
	case "tV-rCx":
		return p81Answer(!p81Has(p, ejYellowDye, 1) && value&ejBitRedDye != 0)
	case "PVHUCg":
		return p81Answer(value&ejBitRedDye == 0)
	case "OGBDtg":
		return p81Answer(value&ejBitYellowDye == 0)
	case "KCORxa":
		return p81Answer(ejAllHanded(value, "both"))
	case "ltShnW":
		return p81Answer(!ejAllHanded(value, "both"))
	case "z-fS6X":
		return p81Answer(ejAllHanded(value, "yellow"))
	case "Qt5SsF":
		return p81Answer(!ejAllHanded(value, "yellow"))
	case "xtOk6w":
		return p81Answer(ejAllHanded(value, "red"))
	case "UZueD-":
		return p81Answer(!ejAllHanded(value, "red"))
	case "KNd89K":
		return p81Answer(p81Has(p, ejSandbag, ejRequiredSandbags))
	case "ty-ocK":
		return p81Answer(ejAllHanded(value, "sandbags"))
	case "ID2g2e":
		return p81Answer(!ejAllHanded(value, "sandbags"))
	case "UITbMi":
		return p81Answer(!p81Has(p, ejSandbag, ejRequiredSandbags))
	case "2WwGtt":
		return p81Answer(p81Has(p, ejSilkNoted, ejRequiredSilk))
	case "Ce6dky":
		return p81Answer(p81Has(p, ejSilk, ejRequiredSilk))
	case "mkBxOa":
		return p81Answer(ejAllHanded(value, "silk"))
	case "jn7GNV":
		return p81Answer(!ejAllHanded(value, "silk"))
	case "IjQl8E":
		return p81Answer(!p81Has(p, ejSilk, ejRequiredSilk))
	case "80uM5R":
		return p81Answer(p81Has(p, ejBowlNoted, 1))
	case "9EWfX7":
		return p81Answer(p81Has(p, ejUnfiredBowl, 1))
	case "sf6qdG":
		return p81Answer(p81Has(p, ejBowl, 1))
	case "ILKLjD":
		return p81Answer(ejAllHanded(value, "bowl"))
	case "tvIsTj":
		return p81Answer(!ejAllHanded(value, "bowl"))
	case "_jqWMv":
		return p81Answer(!p81Has(p, ejBowl, 1))
	case "j60R6_":
		return p81Answer(saplingHeld)
	case "kuyqhV":
		return p81Answer(saplingBanked)
	case "KYWowe":
		return p81Answer(!saplingHeld && !saplingBanked &&
			!p81Has(p, ejCoins, ejSaplingReplaceCost))
	case "SDC5qf":
		return p81Answer(!saplingHeld && !saplingBanked &&
			p81Has(p, ejCoins, ejSaplingReplaceCost) && p81FreeSlots(p) < 1)
	case "m-HkIL":
		return p81Answer(!saplingHeld && !saplingBanked &&
			p81Has(p, ejCoins, ejSaplingReplaceCost) && p81FreeSlots(p) >= 1)
	case "eett8T":
		return p81Answer(e.hasFollower(p))
	case "G1OzvY":
		return p81Answer(ejCarriedWeightKg(p) > ejMaxFlightWeightKg)
	case "pgRm3-":
		return p81Answer(e.hasFlightFuel(p) && p81Has(p, ejTinderbox, 1))
	case "z2wZOR":
		return p81Answer(!p81Has(p, ejTinderbox, 1))
	case "Kjqrcm":
		return p81Answer(!e.hasFlightFuel(p))
	case "2DszCS":
		return p81Answer(p81FreeSlots(p) >= 2)
	case "M-nwQB":
		return p81Answer(p81FreeSlots(p) < 2)
	case "y5hUFB":
		return p81Answer(ejHasContraband(p))
	case "r4ZOdj":
		return p81Answer(!ejHasContraband(p))
	}
	// Option-level conditions carry no step id; match
	// their wiki prose.
	prose := strings.ToLower(event.Text)
	switch {
	case strings.Contains(prose, "does not have all of the required materials"):
		return p81Answer(!ejHasTestMaterials(p))
	case strings.Contains(prose, "has not handed in both dyes"):
		return p81Answer(value&ejBitRedDye == 0 || value&ejBitYellowDye == 0)
	case strings.Contains(prose, "has not handed in 8 sandbags"):
		return p81Answer(value&ejBitSandbags == 0)
	case strings.Contains(prose, "has not handed in 10 silk"):
		return p81Answer(value&ejBitSilk == 0)
	case strings.Contains(prose, "has not handed in a bowl"):
		return p81Answer(value&ejBitBowl == 0)
	case strings.Contains(prose, "hasn't been planted"),
		strings.Contains(prose, "has not been planted"):
		return p81Answer(e.saplingRecord(p) == nil)
	case strings.Contains(prose, "bomber jacket or cap has been lost"):
		return p81Answer(false) // reclaim not implemented
	}
	return nil
}

// ---- dialogue side effects ----

func (e *enlightenedJourney) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NPCID] ||
		event.Hook != ejStartHook {
		return
	}
	p := event.Player
	if e.quest.GetStage(p) != 0 || !e.meetsRequirements(p) {
		return
	}
	// A from-scratch run after a quest reset must not
	// inherit old hand-ins or a planted sapling.
	p.SetAttribute(ejFlagsAttr, 0)
	e.saveSapling(p, nil)
	e.quest.SetStage(p, ejStageStarted)
}

// handleCondition runs the chosen branch's hand-in side
// effects (npc-dialogue:condition).
func (e *enlightenedJourney) handleCondition(event *game.NpcDialogueConditionEvent) {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NPCID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "2_FjSs":
		p81Delete(p, ejRedDye, 1)
		p81Delete(p, ejYellowDye, 1)
		e.setFlag(p, ejBitRedDye|ejBitYellowDye)
	case "ONkEG7":
		p81Delete(p, ejYellowDye, 1)
		e.setFlag(p, ejBitYellowDye)
	case "tLaQYR":
		p81Delete(p, ejRedDye, 1)
		e.setFlag(p, ejBitRedDye)
	case "KNd89K":
		if !p81Has(p, ejSandbag, ejRequiredSandbags) {
			return
		}
		p81Delete(p, ejSandbag, ejRequiredSandbags)
		e.setFlag(p, ejBitSandbags)
	case "Ce6dky":
		if !p81Has(p, ejSilk, ejRequiredSilk) {
			return
		}
		p81Delete(p, ejSilk, ejRequiredSilk)
		e.setFlag(p, ejBitSilk)
	case "sf6qdG":
		if !p81Has(p, ejBowl, 1) {
			return
		}
		p81Delete(p, ejBowl, 1)
		e.setFlag(p, ejBitBowl)
	case "gxuWQU": // sapling and basket of apples handout
		if e.hasFlag(p, ejBitSaplingGiven) || p81FreeSlots(p) < 2 {
			return
		}
		p81Give(p, ejAugusteSapling, 1)
		p81Give(p, ejApples, 1)
		e.setFlag(p, ejBitSaplingGiven)
		if e.quest.GetStage(p) < ejStageMaterials {
			e.quest.SetStage(p, ejStageMaterials)
		}
	case "m-HkIL": // 30,000gp sapling replacement
		if !p81Has(p, ejCoins, ejSaplingReplaceCost) {
			return
		}
		p81Delete(p, ejCoins, ejSaplingReplaceCost)
		p81Give(p, ejAugusteSapling, 1)
	}
}

// hasFlightFuel: storage owns eligibility — ten unnoted
// inventory logs OR ten stored logs, never a mix.
func (e *enlightenedJourney) hasFlightFuel(p *game.Player) bool {
	request := map[string]any{
		"player": p, "station": ejFlightStation, "logs": ejFlightLogs,
		"canPay": p81Has(p, ejLogs, ejFlightLogs),
	}
	e.api.EmitCustomEvent("balloon-transport:can-pay", request)
	canPay, _ := request["canPay"].(bool)
	return canPay
}

func (e *enlightenedJourney) canStartFlight(p *game.Player) bool {
	if e.quest.GetStage(p) != ejStageBalloonReady {
		return false
	}
	refusal := ""
	switch {
	case e.hasFollower(p):
		refusal = "You need to put your pet into your inventory before the flight."
	case ejCarriedWeightKg(p) > ejMaxFlightWeightKg:
		refusal = "You have too much weight in your bag. You may only bring 40kg of weight."
	case !p81Has(p, ejTinderbox, 1):
		refusal = "You need a tinderbox."
	case !e.hasFlightFuel(p):
		refusal = "You don't have enough logs. You need ten normal logs."
	}
	if refusal != "" {
		p.SendMessage(refusal)
	}
	return refusal == ""
}

func (e *enlightenedJourney) startFlight(p *game.Player, source string) {
	if !e.canStartFlight(p) {
		return
	}
	origin := p.Location()
	e.api.EmitCustomEvent("balloon-transport:quest-flight", map[string]any{
		"player": p, "station": ejFlightStation, "logs": ejFlightLogs,
		"source": source,
		"canStart": func() bool {
			return p.Location() == origin && e.canStartFlight(p)
		},
	})
}

func ejBalloonPayload(payload any) (*game.Player, string, string, bool) {
	request, ok := payload.(map[string]any)
	if !ok {
		return nil, "", "", false
	}
	player, _ := request["player"].(*game.Player)
	station, _ := request["station"].(string)
	site, _ := request["site"].(string)
	return player, station, site, player != nil
}

func (e *enlightenedJourney) flightLanded(payload any) {
	p, station, _, ok := ejBalloonPayload(payload)
	if !ok || station != ejFlightStation || e.quest.GetStage(p) != ejStageBalloonReady {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(ejVarbitMultiPiccard, ejPiccardAuguste)
	}
	e.quest.SetStage(p, ejStageLanded)
}

func (e *enlightenedJourney) flightCrashed(payload any) {
	p, station, site, ok := ejBalloonPayload(payload)
	if !ok || station != ejFlightStation || e.quest.GetStage(p) != ejStageBalloonReady {
		return
	}
	npcID := 0
	switch site {
	case "ocean":
		npcID = ejAugusteCrashSea
	case "woods":
		npcID = ejAugusteCrashWood
	default:
		return
	}
	e.rt.startTranscript(p, npcID, ejPage, ejCrashVariant[npcID], nil)
}

func (e *enlightenedJourney) usePlank(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ejPlankObject {
		return false
	}
	e.rt.startTranscript(event.Player, ejAugusteCrashSea, ejPage,
		ejCrashVariant[ejAugusteCrashSea]+"-using-the-plank-to-return-to-land", nil)
	return true
}

func (e *enlightenedJourney) leaveCrashSite(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ejDirtObject {
		return false
	}
	e.rt.startTranscript(event.Player, ejAugusteCrashWood, ejPage,
		ejCrashVariant[ejAugusteCrashWood]+"-leaving-the-crash-site", nil)
	return true
}

func (e *enlightenedJourney) handleAction(event *game.NpcDialogueActionEvent) {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NPCID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "0rJowj": // construction diagram: no such interface
		event.Handled = true
	case "JiMggG": // Auguste takes the origami balloon
		event.Handled = true
		p81Delete(p, ejOrigamiBalloon, 1)
		if e.quest.GetStage(p) < ejStageFirstExperiment {
			e.quest.SetStage(p, ejStageFirstExperiment)
		}
	case "_ZdYV3": // end of cutscene
		event.Handled = true
	case "1JQEmc": // second experiment hand-in
		event.Handled = true
		if !p81Has(p, ejPotatoes, 1) || !p81Has(p, ejPapyrus, ejExperimentTwoPapyrus) {
			return
		}
		p81Delete(p, ejPapyrus, ejExperimentTwoPapyrus)
		p81Delete(p, ejPotatoes, 1)
		if e.quest.GetStage(p) < ejStageSecondExperiment {
			e.quest.SetStage(p, ejStageSecondExperiment)
		}
	case "Sk2xez": // Auguste assembles the balloon
		event.Handled = true
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(ejVarbitMultiBasket, 2)
		}
		p.SendMessage("The balloon is constructed and waiting for departure.")
		if e.quest.GetStage(p) < ejStageBalloonReady {
			e.quest.SetStage(p, ejStageBalloonReady)
		}
	case "_G1qps", "XJPKij": // fly, logs from the inventory
		event.Handled = true
		event.End = true
		e.startFlight(p, "inventory")
	case "UrzuZs", "RS5ufp": // fly, logs from storage
		event.Handled = true
		event.End = true
		e.startFlight(p, "storage")
	case "vxF1CK", "hBVZFm": // "The balloon crashes."
		event.Handled = true
	case "o9tHqW": // climb back onto land (Entrana)
		event.Handled = true
		p81Move(p, ejEntranaArrival)
	case "NWvWY2": // outside Falador's eastern wall
		event.Handled = true
		p81Move(p, ejFaladorEast)
	case "kV2c6g": // Quest complete!
		event.Handled = true
		event.End = true
		if !e.quest.IsComplete(p) {
			e.quest.Complete(p, CompleteOptions{})
		}
	case "LQAzz1": // searched before boarding back
		event.Handled = true
		p.SendMessage("You are quickly searched.")
	case "NUo2gd": // post-quest travel back to Entrana
		event.Handled = true
		event.End = true
		p81Move(p, ejEntranaArrival)
		p.SetAttribute(ejStanAttr, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(ejVarbitMultiPiccard, ejPiccardStan)
		}
	default:
		if ejMaterialCheckSteps[event.StepID] {
			e.materialCheck[p] = ejMaterialCheckLine(p)
		}
	}
}

// ---- items, objects and NPCs ----

func (e *enlightenedJourney) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := [2]int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return pair[0] == id || pair[1] == id }
	if has(ejPapyrus) && has(ejBallOfWool) {
		event.Handled = true
		if e.quest.GetStage(p) < ejStageStarted {
			return
		}
		if !p81Has(p, ejPapyrus, 1) || !p81Has(p, ejBallOfWool, 1) {
			return
		}
		p81Delete(p, ejPapyrus, 1)
		p81Delete(p, ejBallOfWool, 1)
		p81Give(p, ejBalloonStruct, 1)
		e.rt.startTranscript(p, ejAugusteNPC, ejPage,
			"making-the-origami-balloon-using-papyrus-on-the-ball-of-wool", nil)
		return
	}
	if has(ejBalloonStruct) && (has(ejCandle) || has(ejBlackCandle)) {
		event.Handled = true
		if e.quest.GetStage(p) < ejStageStarted || !p81Has(p, ejBalloonStruct, 1) {
			return
		}
		if p.Skills().CurrentLevel(game.SkillCrafting) < ejCraftingReq {
			p.SendMessage("You need a Crafting level of 36 to add the heat source.")
			return
		}
		candleID := ejBlackCandle
		if has(ejCandle) {
			candleID = ejCandle
		}
		p81Delete(p, candleID, 1)
		p81Delete(p, ejBalloonStruct, 1)
		p81Give(p, ejOrigamiBalloon, 1)
		e.rt.startTranscript(p, ejAugusteNPC, ejPage,
			"making-the-origami-balloon-using-the-unlit-candle-on-the-balloon-structure", nil)
	}
}

func (e *enlightenedJourney) isTreePatch(event *plugins.ItemOnObjectEvent) bool {
	definition := e.api.ObjectDefinition(event.ObjectID, event.Player)
	return definition != nil && strings.EqualFold(definition.Name(), "tree patch")
}

func (e *enlightenedJourney) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == ejEmptySack && ejSandPits[event.ObjectID]:
		event.Handled = true
		if e.quest.GetStage(p) < ejStageStarted {
			return
		}
		p81Delete(p, ejEmptySack, 1)
		p81Give(p, ejSandbag, 1)
		p.SendMessage("You fill the sack with sand.")
	case event.ItemID == ejAugusteSapling && e.isTreePatch(event):
		event.Handled = true
		if !e.hasFlag(p, ejBitSaplingGiven) || e.saplingRecord(p) != nil {
			return
		}
		if !p81Has(p, ejAugusteSapling, 1) {
			return
		}
		now := time.Now().UnixMilli()
		p81Delete(p, ejAugusteSapling, 1)
		e.saveSapling(p, &ejSapling{
			X: event.Location.X, Y: event.Location.Y, Z: event.Location.Z,
			PlantedAt: now, BranchesAt: now + ejWillowGrowthMs,
			NextBranches: now + ejWillowGrowthMs,
		})
		e.rt.startTranscript(p, ejAugusteNPC, ejPage,
			"preparing-for-the-expedition-planting-the-sapling", nil)
	case event.ItemID == ejSecateurs && e.cutSaplingBranches(p, event.Location):
		event.Handled = true
	case event.ItemID == ejWillowBranch && ejBasketFrames[event.ObjectID]:
		// The 12 branches may be bought; what the basket
		// needs is everything handed to Auguste.
		if e.quest.GetStage(p) != ejStageMaterials || !e.allMaterialsHanded(p) {
			return
		}
		event.Handled = true
		if !p81Has(p, ejWillowBranch, ejRequiredBranches) {
			e.rt.startTranscript(p, ejAugusteNPC, ejPage,
				"preparing-for-the-expedition-talking-to-him-after-planting-his-sapling-and-handing-in-all-the-ingredients-using-a-willow-branch-on-the-basket-frame-with-less-than-12-of-them", nil)
			return
		}
		p81Delete(p, ejWillowBranch, ejRequiredBranches)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(ejVarbitMultiBasket, 1)
		}
		e.quest.SetStage(p, ejStageBasketBuilt)
	}
}

func (e *enlightenedJourney) cutSaplingBranches(p *game.Player, location game.Location) bool {
	record := e.saplingRecord(p)
	if record == nil || location.Z != record.Z {
		return false
	}
	if max(absInt(location.X-record.X), absInt(location.Y-record.Y)) > 1 {
		return false
	}
	if !p81Has(p, ejSecateurs, 1) {
		return false
	}
	now := time.Now().UnixMilli()
	if now < record.BranchesAt {
		p.SendMessage("The willow tree has not finished growing yet.")
		return true
	}
	next := record.NextBranches
	if next == 0 {
		next = record.BranchesAt
	}
	if now < next {
		p.SendMessage("There are no branches ready to cut yet.")
		return true
	}
	amount := min(ejBranchesPerCut, p81FreeSlots(p))
	if amount <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p81Give(p, ejWillowBranch, amount)
	record.NextBranches = now + ejBranchRegrowMs
	e.saveSapling(p, record)
	if amount == 1 {
		p.SendMessage("You cut a willow branch from the tree.")
	} else {
		p.SendMessage("You cut " + itoa(amount) + " willow branches from the tree.")
	}
	return true
}

func (e *enlightenedJourney) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !ejAugusteNPCIDs[event.NpcID] ||
		event.ItemID != ejWillowBranch {
		return
	}
	p := event.Player
	if e.quest.GetStage(p) != ejStageMaterials || !e.allMaterialsHanded(p) {
		return
	}
	event.Handled = true
	e.rt.startTranscript(p, event.NpcID, ejPage,
		"preparing-for-the-expedition-talking-to-him-after-planting-his-sapling-and-handing-in-all-the-ingredients-using-a-willow-branch-on-auguste", nil)
}

// advanceTime moves the sapling's growth clock (the
// agent:advance-time test hook; payload read by reflection
// like Hunter's, plus the map form).
func (e *enlightenedJourney) advanceTime(payload any) {
	var player *game.Player
	var ms int64
	var mark func()
	if request, ok := payload.(map[string]any); ok {
		player, _ = request["player"].(*game.Player)
		ms = ejAttrInt64(request["ms"])
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() == reflect.Struct {
			if field := value.FieldByName("Player"); field.IsValid() {
				player, _ = field.Interface().(*game.Player)
			}
			if field := value.FieldByName("Ms"); field.IsValid() {
				ms = ejAttrInt64(field.Interface())
			}
			if field := value.FieldByName("HandledBy"); field.IsValid() && field.CanAddr() {
				if slice, ok := field.Addr().Interface().(*[]string); ok && slice != nil {
					mark = func() { *slice = append(*slice, "EnlightenedJourney") }
				}
			}
		}
	}
	if player == nil {
		return
	}
	record := e.saplingRecord(player)
	if record == nil {
		return
	}
	record.PlantedAt -= ms
	record.BranchesAt -= ms
	record.NextBranches -= ms
	e.saveSapling(player, record)
	if mark != nil {
		mark()
	}
}

// sendWorldVarbits recomputes the basket/balloon locs and
// the Taverley Auguste/Stan multi from the stage.
func (e *enlightenedJourney) sendWorldVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := e.quest.GetStage(p)
	basket := 0
	switch {
	case stage >= ejStageBalloonReady:
		basket = 2
	case stage >= ejStageBasketBuilt:
		basket = 1
	}
	sender.SendVarbit(ejVarbitMultiBasket, basket)
	piccard := 0
	switch {
	case stage < ejStageLanded:
		piccard = 0
	case e.quest.IsComplete(p) && p81Attr(p, ejStanAttr) != 0:
		piccard = ejPiccardStan
	default:
		piccard = ejPiccardAuguste
	}
	sender.SendVarbit(ejVarbitMultiPiccard, piccard)
}

func (e *enlightenedJourney) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.rt.refreshQuestList(event.Player, false)
	e.sendWorldVarbits(event.Player)
}

// ---- journal and reward ----

func (e *enlightenedJourney) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ejStageComplete:
		return []string{
			"<str>I helped Auguste of Entrana build his hot air balloon.</str>",
			"<str>We flew from Entrana and landed safely in Taverley, and he</str>",
			"<str>rewarded me with a bomber jacket and cap.</str>",
			"",
			"I have access to the balloon transport system.",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ejStageLanded:
		return []string{
			"We landed safely in <col=800000>Taverley</col>.",
			"I should speak to <col=800000>Auguste</col> about my reward.",
		}
	case stage >= ejStageBalloonReady:
		return []string{
			"The balloon is built and waiting on the platform.",
			"To fly it I need <col=800000>10 normal logs</col> and a",
			"<col=800000>tinderbox</col>, weigh under 40kg and have no pet out.",
		}
	case stage >= ejStageBasketBuilt:
		return []string{
			"I have woven the willow branches into the basket.",
			"I should speak to <col=800000>Auguste</col> so he can",
			"assemble the finished balloon.",
		}
	case stage >= ejStageMaterials:
		value := e.flags(p)
		mark := func(bit int, label string) string {
			if value&bit != 0 {
				return "<str>" + label + "</str>"
			}
			return label
		}
		lines := []string{
			"Auguste is building a real balloon. I need to bring him:",
			mark(ejBitYellowDye, "Yellow dye"),
			mark(ejBitRedDye, "Red dye"),
			mark(ejBitSilk, "Ten pieces of silk"),
			mark(ejBitBowl, "A clay bowl"),
			mark(ejBitSandbags, "Eight sandbags"),
		}
		if e.saplingRecord(p) != nil {
			lines = append(lines, "I have planted Auguste's sapling; cut 12 willow branches with secateurs.")
		} else {
			lines = append(lines, "I need to plant Auguste's sapling in a tree patch.")
		}
		return lines
	case stage >= ejStageSecondExperiment:
		return []string{
			"Both of Auguste's experiments are done.",
			"I should speak to him about building the real balloon.",
		}
	case stage >= ejStageFirstExperiment:
		return []string{
			"I gave Auguste a plain origami balloon and we watched it burn.",
			"He wants a second experiment: two more papyrus and a sack of potatoes.",
		}
	case stage >= ejStageStarted:
		line := func(itemID, amount int, label string) string {
			if p81Has(p, itemID, amount) {
				return "<str>" + label + "</str>"
			}
			return label
		}
		candle := "An unlit candle"
		if ejHasUnlitCandle(p) {
			candle = "<str>An unlit candle</str>"
		}
		return []string{
			"Auguste asked me to help test his balloon design.",
			"I need to bring him:",
			line(ejPapyrus, ejTestPapyrus, "Three sheets of papyrus"),
			line(ejBallOfWool, 1, "A ball of wool"),
			line(ejPotatoes, 1, "A full sack of potatoes"),
			candle,
			"",
			"Then use papyrus on the wool and a candle on the structure.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Auguste</col>",
			"on <col=800000>Entrana</col>.",
			"",
			"I need 20 Quest points, 20 Firemaking,",
			"30 Farming and 36 Crafting.",
		}
	}
}

func (e *enlightenedJourney) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillCrafting, 2000)
	skills.AddExperiences(game.SkillFarming, 3000)
	skills.AddExperiences(game.SkillWoodcutting, 1500)
	skills.AddExperiences(game.SkillFiremaking, 4000)
	giveReward(p, ejBomberCap, 1)
}

// ejNativeProgress maps durable stages to the native
// zep_quest phases; the cache DB completes at 200.
func ejNativeProgress(stage int, p *game.Player) int {
	phases := []int{0, 20, 40, 60, 70, 80, 90, 100, 200}
	return phases[max(0, min(stage, ejStageComplete))]
}

func registerEnlightenedJourney(rt *runtime, api *plugins.Api) *enlightenedJourney {
	e := &enlightenedJourney{
		rt: rt, api: api, materialCheck: map[*game.Player]ejMaterialLine{},
	}
	api.PersistAttribute(ejFlagsAttr)
	api.PersistAttribute(ejSaplingAttr)
	api.PersistAttribute(ejStanAttr, 0)
	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "enlightened_journey",
		Name:            ejPage,
		VarpID:          ejVarp,
		HasVarp:         true,
		VarbitID:        ejVarbitQuest,
		HasVarbit:       true,
		VarbitValue:     ejNativeProgress,
		StartedValue:    intPtr(ejStageStarted),
		CompletionValue: intPtr(ejStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 2000, Label: "Crafting"},
			{SkillID: game.SkillFarming, Amount: 3000, Label: "Farming"},
			{SkillID: game.SkillWoodcutting, Amount: 1500, Label: "Woodcutting"},
			{SkillID: game.SkillFiremaking, Amount: 4000, Label: "Firemaking"},
		},
		RewardItemID:    intPtr(ejBomberJacket),
		RewardItemLabel: "Bomber jacket and cap",
		OtherRewards:    []string{"Access to the balloon transport system"},
		BuildJournal:    e.buildJournal,
		OnReward:        e.grantReward,
	})

	noted := false
	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			e.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:condition", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueConditionEvent); ok {
			e.handleCondition(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			e.handleAction(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			e.handleLine(event)
		}
	})
	api.OnItemOnItem(e.handleItemOnItem, nil)
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(e.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteractionNamed("Plank", map[string]plugins.ObjectInteractionHandler{
		"Use": e.usePlank,
	})
	api.OnObjectInteractionNamed("Dirt", map[string]plugins.ObjectInteractionHandler{
		"Leave": e.leaveCrashSite,
	})
	api.OnCustomEvent("balloon-transport:flight-landed", e.flightLanded)
	api.OnCustomEvent("balloon-transport:flight-crashed", e.flightCrashed)
	api.OnPlayerLogin(e.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if player := bootstrapPlayer(payload); player != nil {
			e.sendWorldVarbits(player)
		}
	})
	api.OnCustomEvent("agent:advance-time", e.advanceTime)
	return e
}
