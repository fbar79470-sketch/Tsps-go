package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Forsaken Tower (ForsakenTower.Quest.js, 1,084
// lines, members). Words from "The Forsaken Tower"
// transcript page; variant selectors for Lady Vulcana
// Lovakengj, Councillor Unkar and Undor, requirements/
// reward condition answers, and the tower machinery
// (display case, generator crank, steam generator, power
// grid, coolant/furnace, refinery, energy pylons, Dinh's
// Hammer hand-in).
//
// Stages (varbit 7796 "lovaquest", varp 2066 bits 0-3):
// 1 accepted, 2 Undor -> Ignisia, 3 find Dinh's Hammer,
// 8 puzzles solved / case unlocked, 9 took hammer, 10
// gave hammer, 11 complete. Puzzle varbits 7797
// electricity, 7798 furnace, 7799 refinery, 7800 altar,
// 7801/7802 reward/favour, 7804-7810 found flags,
// 7847-7849 pylon disks. Requirements: Client of
// Kourend. Rewards: 1 QP, 500 Mining/Smithing XP, 6,000
// coins, minecart network, Jewellery of Jubilation page.
//
// Gaps/approximations (upstream's, kept): no four-locks
// interface; power grid is Inspect -> Align; coolant is
// jug contents with a 4-gallon requirement (no damage
// roll); fluid riddle simplified (wrong fluid consumed,
// no damage); pylon Rebalance picks up/places top disk;
// altar inspect unhandled; Undor stage/briefing marked
// on variant selection; authored object feedback lines.

const (
	ftPage           = "The Forsaken Tower"
	ftVarp           = 2066
	ftVarbitStage    = 7796
	ftStageStarted   = 1
	ftStageUndor     = 2
	ftStageIgnisia   = 3
	ftStageCase      = 8
	ftStageHasHammer = 9
	ftStageGiven     = 10
	ftStageComplete  = 11

	ftElectricityAligned   = 4
	ftFurnaceCooled        = 3
	ftFurnaceLit           = 4
	ftRefineryNeedsCleanse = 2
	ftRefineryCleansed     = 3
	ftRefineryActive       = 4
	ftAltarCharged         = 2

	ftLadyID    = 11035
	ftUnkarID   = 11036
	ftUndorID   = 8544
	ftUndor2ID  = 8545
	ftIgnisiaID = 7374

	ftHammerID        = 22761
	ftCrankID         = 22762
	ftJug8ID          = 22763
	ftJug5ID          = 22764
	ftOldNotesID      = 22774
	ftAncientLetterID = 22775
	ftTinderboxID     = 590
	ftCoinsID         = 995

	ftCoolantDispenserMulti = 34593
	ftFurnaceCoolantMulti   = 34594
	ftRefineryMulti         = 34595

	ftNoReqCondition  = "9LU1OH"
	ftHasReqCondition = "WDsS9P"
	ftStartMarker     = "5ceuGp"
	ftAcceptOption    = "I'm looking for a quest."

	ftElectricityAttr = "quest.the_forsaken_tower.electricity"
	ftFurnaceAttr     = "quest.the_forsaken_tower.furnace"
	ftRefineryAttr    = "quest.the_forsaken_tower.refinery"
	ftAltarAttr       = "quest.the_forsaken_tower.altar"
	ftFlagsAttr       = "quest.the_forsaken_tower.flags"
	ftPylonAttr       = "quest.the_forsaken_tower.pylons"
	ftHeldDiskAttr    = "quest.the_forsaken_tower.held-disk"
	ftJug5Attr        = "quest.the_forsaken_tower.jug-5"
	ftJug8Attr        = "quest.the_forsaken_tower.jug-8"
	ftFluidAttr       = "quest.the_forsaken_tower.fluid"
	ftFluidTakenAttr  = "quest.the_forsaken_tower.fluid-taken"

	ftFlagCrank   = 1 << 0
	ftFlagJugs    = 1 << 1
	ftFlagNotes   = 1 << 2
	ftFlagHammer  = 1 << 3
	ftFlagLetter  = 1 << 4
	ftFlagBriefed = 1 << 5
	ftFlagPylons  = 1 << 6
)

var ftFluidIDs = []int{22769, 22770, 22771, 22772, 22773}
var ftPylonMulti = []int{34598, 34599, 34600}
var ftJugCupboards = map[int]bool{33513: true, 33514: true, 33515: true}
var ftCrankCrates = map[int]bool{33496: true, 33497: true, 33498: true}

const (
	ftAssemblyVariant      = "the-assembly-talking-to-lady-lovakengj"
	ftAssemblyAgainVariant = "the-assembly-talking-to-lady-lovakengj-talking-to-councillor-unkar-again"
	ftUndorBeforeVariant   = "the-quest-for-the-hammer-talking-to-undor-before-talking-to-ignisia"
	ftUndorAfterVariant    = "the-quest-for-the-hammer-talking-to-undor-after-talking-to-ignisia"
	ftUndorAgainVariant    = "the-quest-for-the-hammer-talking-to-undor-after-talking-to-ignisia-talking-to-undor-again"
	ftDisplayCaseVariant   = "the-quest-for-the-hammer-the-forsaken-tower-inspecting-the-display-case"
	ftCrankVariant         = "the-quest-for-the-hammer-the-forsaken-tower-finding-the-generator-crank"
	ftSteamVariant         = "the-quest-for-the-hammer-the-forsaken-tower-inspecting-the-steam-generator"
	ftPowerGridVariant     = "the-quest-for-the-hammer-the-forsaken-tower-inspecting-the-power-grid"
	ftCupboardVariant      = "the-quest-for-the-hammer-the-forsaken-tower-searching-the-cupboard"
	ftRefineryVariant      = "the-quest-for-the-hammer-the-forsaken-tower-inspecting-the-refinery"
	ftHammerVariant        = "the-quest-for-the-hammer-the-forsaken-tower-taking-dinh-s-hammer"
	ftUndorHandoverVariant = "finishing-up-returning-to-undor"
	ftUndorHandoverAgain   = "finishing-up-returning-to-undor-talking-to-undor-again"
	ftRewardVariant        = "finishing-up-returning-to-lady-lovakengj"
)

type forsakenTower struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func ftResolvedID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		return event.Definition.ID()
	}
	return event.ObjectID
}

func (f *forsakenTower) electricity(p *game.Player) int { return p81Attr(p, ftElectricityAttr) }
func (f *forsakenTower) furnace(p *game.Player) int     { return p81Attr(p, ftFurnaceAttr) }
func (f *forsakenTower) refinery(p *game.Player) int    { return p81Attr(p, ftRefineryAttr) }
func (f *forsakenTower) altar(p *game.Player) int       { return p81Attr(p, ftAltarAttr) }
func (f *forsakenTower) flags(p *game.Player) int       { return p81Attr(p, ftFlagsAttr) }
func (f *forsakenTower) hasFlag(p *game.Player, flag int) bool {
	return f.flags(p)&flag != 0
}
func (f *forsakenTower) setFlag(p *game.Player, flag int) {
	p.SetAttribute(ftFlagsAttr, f.flags(p)|flag)
}
func (f *forsakenTower) hasCrank(p *game.Player) bool {
	return f.hasFlag(p, ftFlagCrank) || p81Has(p, ftCrankID, 1)
}

func ftSendVarbit(p *game.Player, id, value int) { tgSetVarbit(p, id, value) }

func (f *forsakenTower) setElectricity(p *game.Player, value int) {
	p.SetAttribute(ftElectricityAttr, value)
	ftSendVarbit(p, 7797, value)
	f.maybeUnlockCase(p)
}
func (f *forsakenTower) setFurnace(p *game.Player, value int) {
	p.SetAttribute(ftFurnaceAttr, value)
	ftSendVarbit(p, 7798, value)
	f.maybeUnlockCase(p)
}
func (f *forsakenTower) setRefinery(p *game.Player, value int) {
	p.SetAttribute(ftRefineryAttr, value)
	ftSendVarbit(p, 7799, value)
	f.maybeUnlockCase(p)
}
func (f *forsakenTower) setAltar(p *game.Player, value int) {
	p.SetAttribute(ftAltarAttr, value)
	ftSendVarbit(p, 7800, value)
	f.maybeUnlockCase(p)
}

func (f *forsakenTower) requirementsMet(p *game.Player) bool {
	return k132aQuestComplete(f.rt, p, "client_of_kourend")
}

func (f *forsakenTower) maybeUnlockCase(p *game.Player) {
	stage := f.quest.GetStage(p)
	if stage < ftStageStarted || stage >= ftStageCase {
		return
	}
	if f.electricity(p) < ftElectricityAligned || f.furnace(p) < ftFurnaceLit ||
		f.refinery(p) < ftRefineryActive || f.altar(p) < ftAltarCharged {
		return
	}
	f.quest.SetStage(p, ftStageCase)
	p.SendMessage("You hear the locks on the display case click open.")
}

func (f *forsakenTower) pylonMasks(p *game.Player) [3]int {
	packed := p81Attr(p, ftPylonAttr)
	return [3]int{packed & 0x1f, (packed >> 5) & 0x1f, (packed >> 10) & 0x1f}
}

func (f *forsakenTower) savePylons(p *game.Player, masks [3]int) {
	p.SetAttribute(ftPylonAttr,
		(masks[0]&0x1f)|((masks[1]&0x1f)<<5)|((masks[2]&0x1f)<<10))
	ftSendVarbit(p, 7847, masks[0])
	ftSendVarbit(p, 7848, masks[1])
	ftSendVarbit(p, 7849, masks[2])
}

func ftTopDisk(mask int) int {
	for disk := 1; disk <= 4; disk++ {
		if mask&(1<<(disk-1)) != 0 {
			return disk
		}
	}
	return 0
}

func (f *forsakenTower) jugAmount(p *game.Player, itemID int) int {
	if itemID == ftJug5ID {
		return p81Attr(p, ftJug5Attr)
	}
	return p81Attr(p, ftJug8Attr)
}

func (f *forsakenTower) setJugAmount(p *game.Player, itemID, value int) {
	if itemID == ftJug5ID {
		p.SetAttribute(ftJug5Attr, value)
	} else {
		p.SetAttribute(ftJug8Attr, value)
	}
}

func (f *forsakenTower) fillJug(p *game.Player) {
	if !p81Has(p, ftJug5ID, 1) {
		p.SendMessage("You need a 5-gallon jug to collect coolant.")
		return
	}
	f.setJugAmount(p, ftJug5ID, 5)
	p.SendMessage("You fill the 5-gallon jug with coolant.")
}

func (f *forsakenTower) pourJug(p *game.Player) {
	five := f.jugAmount(p, ftJug5ID)
	if !p81Has(p, ftJug5ID, 1) || five < 4 {
		p.SendMessage("The coolant mechanism needs 4 gallons of coolant.")
		return
	}
	f.setJugAmount(p, ftJug5ID, five-4)
	f.setFurnace(p, ftFurnaceCooled)
	p.SendMessage("You pour the coolant into the mechanism.")
}

func (f *forsakenTower) cleansingFluidID(p *game.Player) int {
	itemID := p81Attr(p, ftFluidAttr)
	if itemID == 0 {
		itemID = ftFluidIDs[p81RandInt(len(ftFluidIDs))]
		p.SetAttribute(ftFluidAttr, itemID)
		ftSendVarbit(p, 7809, 1)
	}
	return itemID
}

func (f *forsakenTower) cleanseRefinery(p *game.Player) bool {
	cleansing := f.cleansingFluidID(p)
	if p81Has(p, cleansing, 1) {
		p81Delete(p, cleansing, 1)
		f.setRefinery(p, ftRefineryCleansed)
		return true
	}
	for _, id := range ftFluidIDs {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			p.SendMessage("The refinery splutters and rejects the fluid. That wasn't the cleansing fluid.")
			return false
		}
	}
	p.SendMessage("You need cleansing fluid to cleanse the refinery.")
	return false
}

// ---- dialogue ----

func (f *forsakenTower) selectUndorVariant(p *game.Player, stage int) string {
	switch {
	case stage < ftStageStarted || stage >= ftStageComplete:
		return ""
	case stage == ftStageStarted:
		f.quest.SetStage(p, ftStageUndor)
		return ftUndorBeforeVariant
	case stage == ftStageUndor:
		return ftUndorBeforeVariant
	case stage < ftStageHasHammer:
		if !f.hasFlag(p, ftFlagBriefed) {
			f.setFlag(p, ftFlagBriefed)
			return ftUndorAfterVariant
		}
		return ftUndorAgainVariant
	case stage == ftStageHasHammer:
		if p81Has(p, ftHammerID, 1) {
			return ftUndorHandoverVariant
		}
		return ftUndorAgainVariant
	case stage == ftStageGiven:
		return ftUndorHandoverAgain
	}
	return ""
}

func (f *forsakenTower) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := f.quest.GetStage(p)
	switch npcID {
	case ftLadyID, ftUnkarID:
		if stage >= ftStageComplete {
			if npcID == ftLadyID {
				return p81Variant("Lady Vulcana Lovakengj", "standard-dialogue-after-the-forsaken-tower")
			}
			return p81Variant("Councillor Unkar", "after-completing-the-forsaken-tower-quest")
		}
		if stage >= ftStageGiven {
			return p81Variant(ftPage, ftRewardVariant)
		}
		if stage >= ftStageStarted && npcID == ftUnkarID {
			return p81Variant(ftPage, ftAssemblyAgainVariant)
		}
		return p81Variant(ftPage, ftAssemblyVariant)
	case ftUndorID, ftUndor2ID:
		if variant := f.selectUndorVariant(p, stage); variant != "" {
			return p81Variant(ftPage, variant)
		}
	}
	return nil
}

func (f *forsakenTower) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if event.NpcID != ftLadyID && event.NpcID != ftUnkarID {
		return nil
	}
	switch event.StepID {
	case ftNoReqCondition:
		return p81Answer(!f.requirementsMet(event.Player))
	case ftHasReqCondition:
		return p81Answer(f.requirementsMet(event.Player))
	}
	return nil
}

var (
	ftPlayerNamePattern = regexp.MustCompile(`(?i)\[player name\]`)
	ftLaddiePattern     = regexp.MustCompile(`(?i)\[laddie/(lass(?:ie)?)\]`)
)

func (f *forsakenTower) fillBlanks(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	switch event.NPCID {
	case ftLadyID, ftUnkarID, ftIgnisiaID, ftUndorID, ftUndor2ID:
	default:
		return
	}
	text := event.Text
	if strings.Contains(strings.ToLower(text), "[player name]") {
		text = ftPlayerNamePattern.ReplaceAllString(text, event.Player.GetDisplayName())
	}
	if ftLaddiePattern.MatchString(text) {
		female := event.Player.Appearance() != nil && !event.Player.Appearance().IsMale()
		text = ftLaddiePattern.ReplaceAllStringFunc(text, func(match string) string {
			if female {
				return ftLaddiePattern.FindStringSubmatch(match)[1]
			}
			return "laddie"
		})
	}
	event.Text = text
}

func (f *forsakenTower) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ftLadyID && event.NPCID != ftUnkarID {
		return
	}
	if event.Option != ftAcceptOption {
		return
	}
	if f.quest.GetStage(event.Player) == 0 && f.requirementsMet(event.Player) {
		f.quest.SetStage(event.Player, ftStageStarted)
		f.maybeUnlockCase(event.Player)
	}
}

func (f *forsakenTower) takeJug(p *game.Player, itemID int) {
	if p81Has(p, itemID, 1) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Give(p, itemID, 1)
	f.setFlag(p, ftFlagJugs)
	ftSendVarbit(p, 7806, 1)
}

func (f *forsakenTower) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case ftStartMarker:
		event.Handled = true
	case "2MQOZ8": // crank found
		if !f.hasFlag(p, ftFlagCrank) {
			if p81FreeSlots(p) < 1 {
				event.Handled = true
				p.SendMessage("You don't have enough inventory space to take the crank.")
				return
			}
			p81Give(p, ftCrankID, 1)
			f.setFlag(p, ftFlagCrank)
			f.setElectricity(p, 1)
			ftSendVarbit(p, 7805, 1)
		}
	case "PqSVRg": // steam crank missing
		if f.hasCrank(p) || f.electricity(p) >= 1 {
			event.Handled = true
		}
	case "MwFIA_": // steam has crank
		if !f.hasCrank(p) && f.electricity(p) < 1 {
			event.Handled = true
		}
	case "Xny7cb": // steam start
		if !f.hasCrank(p) {
			event.Handled = true
			p.SendMessage("You need a crank to start the generator.")
			return
		}
		f.setElectricity(p, 2)
	case "BVZpTq": // grid not aligned
		if f.electricity(p) < 2 {
			event.Handled = true
		}
	case "ZLKoQ9": // grid aligned
		if f.electricity(p) < 2 {
			event.Handled = true
			return
		}
		f.setElectricity(p, ftElectricityAligned)
	case "Rk9njm": // cupboard base
		if f.hasFlag(p, ftFlagJugs) {
			event.Handled = true
		}
	case "mxjnCR": // cupboard 5-gallon jug
		if p81Has(p, ftJug5ID, 1) {
			event.Handled = true
			return
		}
		f.takeJug(p, ftJug5ID)
	case "TT5lMq": // cupboard 8-gallon jug
		if p81Has(p, ftJug8ID, 1) {
			event.Handled = true
			return
		}
		f.takeJug(p, ftJug8ID)
	case "a9L9Cu": // cupboard both jugs
		f.takeJug(p, ftJug5ID)
		f.takeJug(p, ftJug8ID)
	case "-ddJDi": // refinery base
	case "lSMgpK": // refinery dirty
		if f.refinery(p) < ftRefineryCleansed {
			f.setRefinery(p, ftRefineryNeedsCleanse)
		}
	case "XvLqj1": // refinery cleansed
		event.Handled = !f.cleanseRefinery(p)
	case "iJCaaU": // hammer taken
		if !f.hasFlag(p, ftFlagHammer) || !p81Has(p, ftHammerID, 1) {
			if p81FreeSlots(p) < 1 {
				event.Handled = true
				p.SendMessage("You need more inventory space to take the hammer.")
				return
			}
			p81Give(p, ftHammerID, 1)
			f.setFlag(p, ftFlagHammer)
			ftSendVarbit(p, 7804, 1)
			if f.quest.GetStage(p) < ftStageHasHammer {
				f.quest.SetStage(p, ftStageHasHammer)
			}
		}
	case "w9a81Y": // hammer given
		p81Delete(p, ftHammerID, 1)
		if f.quest.GetStage(p) < ftStageGiven {
			f.quest.SetStage(p, ftStageGiven)
		}
	case "g4UeAw": // complete
		event.Handled = true
		if !f.quest.IsComplete(p) {
			f.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (f *forsakenTower) handleIgnisiaTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ftIgnisiaID {
		return false
	}
	if f.quest.GetStage(event.Player) == ftStageUndor {
		f.quest.SetStage(event.Player, ftStageIgnisia)
	}
	return false
}

// ---- tower objects ----

func (f *forsakenTower) playVariant(p *game.Player, variant string) {
	f.rt.startTranscript(p, ftLadyID, ftPage, variant, nil)
}

func (f *forsakenTower) displayCaseInspect(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33487 {
		return false
	}
	f.cleansingFluidID(event.Player)
	f.playVariant(event.Player, ftDisplayCaseVariant)
	return true
}

func (f *forsakenTower) displayCaseSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	switch ftResolvedID(event) {
	case 33488:
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need more inventory space.")
			return true
		}
		f.playVariant(p, ftHammerVariant)
		return true
	case 33489:
		if !p81Has(p, ftHammerID, 1) {
			p81Give(p, ftHammerID, 1)
			p.SendMessage("The display case contains an old ornate hammer made of some strange metal. You take it.")
			return true
		}
		p.SendMessage("The display case is empty.")
		return true
	}
	return false
}

func (f *forsakenTower) steamInspect(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33493 {
		return false
	}
	f.playVariant(event.Player, ftSteamVariant)
	return true
}

func (f *forsakenTower) steamStart(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.electricity(p) < 1 || !f.hasCrank(p) {
		return false
	}
	f.setElectricity(p, 2)
	p.SendMessage("You use the crank to start up the generator.")
	return true
}

func (f *forsakenTower) powerGridInspect(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33499 {
		return false
	}
	p := event.Player
	if f.electricity(p) < 2 {
		p.SendMessage("It's an old power grid. It doesn't seem to be receiving any power.")
		return true
	}
	f.setElectricity(p, 3)
	f.playVariant(p, ftPowerGridVariant)
	return true
}

func (f *forsakenTower) powerGridAlign(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33500 {
		return false
	}
	f.setElectricity(event.Player, ftElectricityAligned)
	event.Player.SendMessage("You successfully align the power grid.")
	return true
}

func (f *forsakenTower) furnaceInspect(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33502 {
		return false
	}
	event.Player.SendMessage("It's an old furnace. There's a coolant mechanism attached to it.")
	return true
}

func (f *forsakenTower) furnaceLight(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33503 {
		return false
	}
	p := event.Player
	if f.furnace(p) < ftFurnaceCooled {
		p.SendMessage("The furnace isn't ready to be lit yet.")
		return true
	}
	if !p81Has(p, ftTinderboxID, 1) {
		p.SendMessage("You need a tinderbox to light the furnace.")
		return true
	}
	f.setFurnace(p, ftFurnaceLit)
	p.SendMessage("You light the furnace.")
	return true
}

func (f *forsakenTower) coolantFill(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33506 {
		return false
	}
	f.fillJug(event.Player)
	return true
}

func (f *forsakenTower) cupboardSearch(event *plugins.ObjectInteractionEvent) bool {
	childID := ftResolvedID(event)
	p := event.Player
	if ftJugCupboards[childID] {
		if f.hasFlag(p, ftFlagJugs) {
			p.SendMessage("The cupboard is empty.")
			return true
		}
		if !p81Has(p, ftTinderboxID, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need more inventory space.")
				return true
			}
			p81Give(p, ftTinderboxID, 1)
			p.SendMessage("You also find a tinderbox in the cupboard.")
		}
		f.playVariant(p, ftCupboardVariant)
		return true
	}
	if childID == 33522 {
		if !f.hasFlag(p, ftFlagNotes) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need more inventory space.")
				return true
			}
			p81Give(p, ftOldNotesID, 1)
			f.setFlag(p, ftFlagNotes)
			ftSendVarbit(p, 7808, 1)
			p.SendMessage("You search the cupboard and find some old notes.")
			return true
		}
		p.SendMessage("The cupboard is empty.")
		return true
	}
	return false
}

func (f *forsakenTower) crateSearch(event *plugins.ObjectInteractionEvent) bool {
	childID := ftResolvedID(event)
	p := event.Player
	if ftCrankCrates[childID] {
		if !f.hasFlag(p, ftFlagCrank) && f.electricity(p) == 0 {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need more inventory space.")
				return true
			}
			f.playVariant(p, ftCrankVariant)
			return true
		}
		p.SendMessage("You search the crate but find nothing.")
		return true
	}
	if childID == 33565 {
		if !f.hasFlag(p, ftFlagLetter) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need more inventory space.")
				return true
			}
			p81Give(p, ftAncientLetterID, 1)
			f.setFlag(p, ftFlagLetter)
			ftSendVarbit(p, 7810, 1)
			p.SendMessage("You search the crate and find an ancient letter.")
			return true
		}
		p.SendMessage("You search the crate but find nothing.")
		return true
	}
	return false
}

func (f *forsakenTower) refineryInspect(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33516 {
		return false
	}
	f.playVariant(event.Player, ftRefineryVariant)
	return true
}

func (f *forsakenTower) refineryCleanse(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33517 {
		return false
	}
	if f.cleanseRefinery(event.Player) {
		event.Player.SendMessage("You pour the fluid into the refinery. The warning on the control panel disappears.")
	}
	return true
}

func (f *forsakenTower) refineryActivate(event *plugins.ObjectInteractionEvent) bool {
	if ftResolvedID(event) != 33518 {
		return false
	}
	p := event.Player
	if f.refinery(p) >= ftRefineryCleansed {
		f.setRefinery(p, ftRefineryActive)
		p.SendMessage("You activate the refinery.")
		return true
	}
	f.setRefinery(p, ftRefineryNeedsCleanse)
	p.SendMessage("You attempt to activate the refinery but nothing happens. A warning on the control panel reads 'Foreign objects detected, refinery must be cleansed.'")
	return true
}

func (f *forsakenTower) tableTakeFrom(event *plugins.ObjectInteractionEvent) bool {
	// TABLE_270
	if ftResolvedID(event) != ftTableID {
		return false
	}
	p := event.Player
	if f.quest.GetStage(p) < ftStageStarted {
		return false
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need more inventory space.")
		return true
	}
	index := p81Attr(p, ftFluidTakenAttr) % len(ftFluidIDs)
	p81Give(p, ftFluidIDs[index], 1)
	p.SetAttribute(ftFluidTakenAttr, index+1)
	f.cleansingFluidID(p)
	p.SendMessage("You take a bottle of unknown fluid from the table.")
	return true
}

func (f *forsakenTower) pylonRebalance(event *plugins.ObjectInteractionEvent) bool {
	index := -1
	for i, id := range ftPylonMulti {
		if event.ObjectID == id {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	p := event.Player
	if f.quest.GetStage(p) < ftStageStarted {
		return false
	}
	if !f.hasFlag(p, ftFlagPylons) {
		f.setFlag(p, ftFlagPylons)
		ftSendVarbit(p, 7807, 1)
		f.savePylons(p, [3]int{0b1111, 0, 0})
	}
	masks := f.pylonMasks(p)
	carried := p81Attr(p, ftHeldDiskAttr)
	if carried != 0 {
		top := ftTopDisk(masks[index])
		if top != 0 && carried > top {
			p.SendMessage("That energy disk is too large to place there.")
			return true
		}
		masks[index] |= 1 << (carried - 1)
		p.SetAttribute(ftHeldDiskAttr, 0)
	} else {
		disk := ftTopDisk(masks[index])
		if disk == 0 {
			p.SendMessage("There are no energy disks on this pylon.")
			return true
		}
		masks[index] &^= 1 << (disk - 1)
		p.SetAttribute(ftHeldDiskAttr, disk)
	}
	f.savePylons(p, masks)
	if masks[0] == 0 && masks[1] == 0b1111 && masks[2] == 0 {
		f.setAltar(p, ftAltarCharged)
		p.SendMessage("The pylons hum with power, and the runic altar glows.")
	}
	return true
}

func (f *forsakenTower) pylonReset(event *plugins.ObjectInteractionEvent) bool {
	for _, id := range ftPylonMulti {
		if event.ObjectID == id {
			f.savePylons(event.Player, [3]int{0b1111, 0, 0})
			event.Player.SetAttribute(ftHeldDiskAttr, 0)
			event.Player.SendMessage("The pylons reset to their original positions.")
			return true
		}
	}
	return false
}

func (f *forsakenTower) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == ftJug5ID && event.ObjectID == ftCoolantDispenserMulti:
		event.Handled = true
		f.fillJug(p)
	case event.ItemID == ftJug5ID && event.ObjectID == ftFurnaceCoolantMulti:
		event.Handled = true
		f.pourJug(p)
	case event.ObjectID == ftRefineryMulti:
		for _, id := range ftFluidIDs {
			if event.ItemID == id {
				event.Handled = true
				if f.cleanseRefinery(p) {
					p.SendMessage("You pour the fluid into the refinery. The warning on the control panel disappears.")
				}
			}
		}
	}
}

func (f *forsakenTower) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[ftJug5ID] || !pair[ftJug8ID] {
		return
	}
	event.Handled = true
	p := event.Player
	five := f.jugAmount(p, ftJug5ID)
	eight := f.jugAmount(p, ftJug8ID)
	if event.UsedItemID == ftJug5ID {
		poured := min(five, 8-eight)
		f.setJugAmount(p, ftJug5ID, five-poured)
		f.setJugAmount(p, ftJug8ID, eight+poured)
	} else {
		poured := min(eight, 5-five)
		f.setJugAmount(p, ftJug8ID, eight-poured)
		f.setJugAmount(p, ftJug5ID, five+poured)
	}
	p.SendMessage("You pour the coolant between the jugs.")
}

func (f *forsakenTower) jugCheck(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != ftJug5ID && event.ItemID != ftJug8ID {
		return false
	}
	p, itemID := event.Player, event.ItemID
	label := "8-gallon"
	if itemID == ftJug5ID {
		label = "5-gallon"
	}
	f.api.SendMultiChatboxPrompt(p,
		"The "+label+" jug contains "+itoa(f.jugAmount(p, itemID))+" gallons.",
		"Empty the jug.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			f.setJugAmount(player, itemID, 0)
			player.SendMessage("You empty the jug.")
		}),
		"Leave it.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}))
	return true
}

func (f *forsakenTower) readOldNotes(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != ftOldNotesID {
		return false
	}
	index := 1
	for i, id := range ftFluidIDs {
		if id == f.cleansingFluidID(event.Player) {
			index = i + 1
		}
	}
	event.Player.SendMessage("The old notes describe a cleansing fluid: it is potion number " + itoa(index) + ".")
	return true
}

func ftMachineLine(label string, done bool, remaining string) string {
	if done {
		return "<str>" + label + "</str>"
	}
	return remaining
}

func (f *forsakenTower) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= ftStageComplete {
		return []string{
			"<str>Lady Lovakengj asked me to help Undor investigate</str>",
			"<str>the failing Doors of Dinh.</str>",
			"<str>I recovered Dinh's Hammer from the Forsaken Tower and</str>",
			"<str>gave it to Undor so he could repair the Doors.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by talking to <col=800000>Lady Vulcana",
			"Lovakengj</col> in the <col=800000>Lovakengj Assembly</col>.",
			"",
			"I must have completed <col=800000>Client of Kourend</col>.",
		}
	}
	lines := []string{
		"<str>Lady Lovakengj asked me to help Undor investigate</str>",
		"<str>the failing Doors of Dinh.</str>",
		"",
	}
	switch {
	case stage == ftStageStarted:
		return append(lines, "I should speak to <col=800000>Undor</col> outside the",
			"<col=800000>Doors of Dinh</col>, north of Arceuus.")
	case stage == ftStageUndor:
		return append(lines, "Undor is finishing a job; I should talk to",
			"<col=800000>Ignisia</col> at the Wintertodt Camp while I wait.")
	}
	if stage <= ftStageHasHammer {
		lines = append(lines,
			"Undor needs <col=800000>Dinh's Hammer</col> from the",
			"<col=800000>Forsaken Tower</col> west of Lovakengj.", "",
			ftMachineLine("I have powered the steam generator and aligned the power grid.",
				f.electricity(p) >= ftElectricityAligned, "The power grid still needs aligning."),
			ftMachineLine("I have cooled and lit the furnace.",
				f.furnace(p) >= ftFurnaceLit, "The furnace still needs coolant and lighting."),
			ftMachineLine("I have cleansed and activated the refinery.",
				f.refinery(p) >= ftRefineryActive, "The refinery still needs cleansing."),
			ftMachineLine("I have solved the energy pylons.",
				f.altar(p) >= ftAltarCharged, "The energy pylons still need solving."))
	}
	if stage == ftStageCase {
		lines = append(lines, "", "The display case is unlocked. I should take",
			"<col=800000>Dinh's Hammer</col> from it.")
	}
	if stage == ftStageHasHammer {
		lines = append(lines, "", "I should bring <col=800000>Dinh's Hammer</col> to <col=800000>Undor</col>",
			"outside the Doors of Dinh.")
	}
	if stage >= ftStageGiven {
		lines = append(lines, "", "I should return to <col=800000>Lady Lovakengj</col> and tell her",
			"that Undor can repair the Doors.")
	}
	return lines
}

func (f *forsakenTower) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillMining, 500)
	p.Skills().AddExperiences(game.SkillSmithing, 500)
	giveReward(p, ftCoinsID, 5999)
	ftSendVarbit(p, 7801, 1)
	ftSendVarbit(p, 7802, 1)
}

func (f *forsakenTower) restoreVarbits(p *game.Player) {
	ftSendVarbit(p, ftVarbitStage, f.quest.GetStage(p))
	ftSendVarbit(p, 7797, f.electricity(p))
	ftSendVarbit(p, 7798, f.furnace(p))
	ftSendVarbit(p, 7799, f.refinery(p))
	ftSendVarbit(p, 7800, f.altar(p))
	masks := f.pylonMasks(p)
	ftSendVarbit(p, 7847, masks[0])
	ftSendVarbit(p, 7848, masks[1])
	ftSendVarbit(p, 7849, masks[2])
	flagVarbit := func(id, flag int) {
		value := 0
		if f.hasFlag(p, flag) {
			value = 1
		}
		ftSendVarbit(p, id, value)
	}
	flagVarbit(7805, ftFlagCrank)
	flagVarbit(7806, ftFlagJugs)
	flagVarbit(7808, ftFlagNotes)
	flagVarbit(7804, ftFlagHammer)
	flagVarbit(7810, ftFlagLetter)
	flagVarbit(7807, ftFlagPylons)
	fluidSetup := 0
	if p81Attr(p, ftFluidAttr) != 0 {
		fluidSetup = 1
	}
	ftSendVarbit(p, 7809, fluidSetup)
}

const ftTableID = 33520 // TABLE_270

func registerForsakenTower(rt *runtime, api *plugins.Api) *forsakenTower {
	f := &forsakenTower{rt: rt, api: api}
	for _, attr := range []string{
		ftElectricityAttr, ftFurnaceAttr, ftRefineryAttr, ftAltarAttr,
		ftFlagsAttr, ftPylonAttr, ftHeldDiskAttr, ftJug5Attr, ftJug8Attr,
		ftFluidAttr, ftFluidTakenAttr,
	} {
		api.PersistAttribute(attr)
	}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_forsaken_tower",
		Name:            ftPage,
		VarpID:          ftVarp,
		HasVarp:         true,
		VarbitID:        ftVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(ftStageStarted),
		CompletionValue: intPtr(ftStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: 500, Label: "Mining"},
			{SkillID: game.SkillSmithing, Amount: 500, Label: "Smithing"},
		},
		RewardItemID:    intPtr(ftCoinsID),
		RewardItemLabel: "6,000 Coins",
		OtherRewards: []string{
			"Free use of the Lovakengj Minecart Network",
			"Jewellery of Jubilation page for Kharedst's memoirs",
		},
		BuildJournal: f.journal,
		OnReward:     f.grantReward,
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", f.fillBlanks)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", f.handleDialogueAction)
	api.OnNpcInteraction("Ignisia", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleIgnisiaTalk,
	})
	api.OnObjectInteractionNamed("Display Case", map[string]plugins.ObjectInteractionHandler{
		"Inspect": f.displayCaseInspect, "Search": f.displayCaseSearch,
	})
	api.OnObjectInteractionNamed("Steam Generator", map[string]plugins.ObjectInteractionHandler{
		"Inspect": f.steamInspect, "Start": f.steamStart,
	})
	api.OnObjectInteractionNamed("Power Grid", map[string]plugins.ObjectInteractionHandler{
		"Inspect": f.powerGridInspect, "Align": f.powerGridAlign,
	})
	api.OnObjectInteractionNamed("Furnace", map[string]plugins.ObjectInteractionHandler{
		"Inspect": f.furnaceInspect, "Light": f.furnaceLight,
	})
	api.OnObjectInteractionNamed("Coolant Dispenser", map[string]plugins.ObjectInteractionHandler{
		"Fill-jug": f.coolantFill,
	})
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Search": f.cupboardSearch,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": f.crateSearch,
	})
	api.OnObjectInteractionNamed("Crates", map[string]plugins.ObjectInteractionHandler{
		"Search": f.crateSearch,
	})
	api.OnObjectInteractionNamed("Refinery", map[string]plugins.ObjectInteractionHandler{
		"Inspect": f.refineryInspect, "Cleanse": f.refineryCleanse, "Activate": f.refineryActivate,
	})
	api.OnObjectInteractionNamed("Table", map[string]plugins.ObjectInteractionHandler{
		"Take-from": f.tableTakeFrom,
	})
	api.OnObjectInteractionNamed("Energy Pylon", map[string]plugins.ObjectInteractionHandler{
		"Rebalance": f.pylonRebalance, "Reset": f.pylonReset,
	})
	api.OnItemOnObject(f.handleItemOnObject, nil)
	api.OnItemOnItem(f.handleItemOnItem, nil)
	api.OnItemActionNamed("5-gallon jug", map[string]plugins.ItemActionHandler{"Check": f.jugCheck}, nil)
	api.OnItemActionNamed("8-gallon jug", map[string]plugins.ItemActionHandler{"Check": f.jugCheck}, nil)
	api.OnItemActionNamed("Old notes", map[string]plugins.ItemActionHandler{"Read": f.readOldNotes}, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			f.rt.refreshQuestList(event.Player, false)
			f.restoreVarbits(event.Player)
		}
	})
	return f
}
