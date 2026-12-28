package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// At First Light (members), ported from
// AtFirstLight.Quest.js (905 lines). Behaviour follows
// the complete quest in RSProx recording 1695 (revision
// 226, ticks 5134-5763); the words come from the "At
// First Light" transcript page.
//
// Stage lives in varbit 9835 "afl" (varp 4151, bits
// 0-4), as captured: 1 started, 2 Verity named Wolf, 3
// Wolf lent the mouse, 4 Wolf's pyre fox hint, 5 found
// Fox, 6 Fox has the poultice, 7 Fox asked for the sample
// to go to Atza, 8 Atza has the sample, 9 Atza gave the
// trimmed fur, 10 Fox gave his report, 11 Kiko's bed
// repaired, 12 complete. The sibling varbits on varp
// 4151 are mirrored as captured: afl_report 9836,
// afl_bedcheck 9837, afl_bedrepair 9838, afl_catdistract
// 9839, afl_housetrapped 9840 (1 asked to assemble the
// pile, 2 assembled), afl_mastermet 9841, afl_sampletaken
// 9842 and afl_mousetaken 9843; they pack into the
// persisted "at-first-light:vars" attribute at their
// varp bit positions.
//
// Saves from the old 1-12 model (bed check at 4, report
// delivered at 11) are mapped once at bootstrap.
//
// Requirements: 46 Hunter, 30 Herblore, 27 Construction,
// Children of the Sun and Eagles' Peak (the transcript's
// requirement condition refuses otherwise; the start hook
// itself is unconditional, as upstream).
//
// Rewards per the capture: 1 Quest point, 4,500 Hunter,
// 800 Construction and 500 Herblore XP, and access to
// Master Tier Hunters' Rumours (scroll icon: trimmed
// fur).
//
// Gaps: winding the toy mouse is ClockworkToys'
// (construction), as upstream; the leaf pick's item box
// is a DialogueChainBuilder item statement, as upstream.

const (
	aflPage      = "At First Light"
	aflStartHook = "quest:at-first-light:start"
	aflVarp      = 4151
	aflVarbit    = 9835

	aflStageStarted     = 1
	aflStageVerity      = 2
	aflStageMouse       = 3
	aflStagePyreFoxes   = 4
	aflStageFoxFound    = 5
	aflStagePoultice    = 6
	aflStageSample      = 7
	aflStageSampleGiven = 8
	aflStageTrimmedFur  = 9
	aflStageReport      = 10
	aflStageBedRepaired = 11
	aflStageComplete    = 12

	aflApaturaNPC = 13120
	aflWolfNPC    = 13126
	aflVerityNPC  = 13127
	aflKikoNPC    = 12934
	aflAtzaNPC    = 12933
	aflFoxNPC     = 12932 // the injured Fox

	aflToyMouse      = 7767
	aflWoundMouse    = 7769
	aflSmoothLeaf    = 28978
	aflStickyLeaf    = 28979
	aflPoultice      = 28980
	aflFurSample     = 28981
	aflTrimmedFur    = 28982
	aflFoxsReport    = 28983
	aflJerboaTail    = 29166
	aflNeedle        = 1733
	aflCostumeNeedle = 29920

	aflCatBedCheck  = 53011
	aflCatBedNoop   = 53012
	aflLeafyBush    = 53020
	aflRoughBush    = 53022
	aflEquipmentObj = 50880

	aflPickAnimation     = 10094
	aflPickSound         = 2581
	aflPoulticeAnimation = 10097
	aflAssembleAnimation = 3676
	aflRepairAnimation   = 10794
	aflRepairCraftingXP  = 10
	aflPickTicks         = 2
	aflAssembleLineTicks = 2

	aflVarsAttr         = "at-first-light:vars"
	aflStageVersionAttr = "at-first-light:stage-version"
	aflOldFlagsAttr     = "quest.at_first_light.flags"
	aflStageVersion     = 1

	aflVerityLeadLine  = "If anyone did, it would've been Wolf. She's always getting Fox into some kind of trouble."
	aflWolfMouseLine   = "He's very easy to distract. We have a little fake mouse we use sometimes."
	aflWolfPyreLine    = "He'll have stopped off for a bit of hunting first. There are some pyre foxes about halfway between here and the Locus Oasis that he was eyeing up. I bet that's where you'll find him."
	aflFoxTrapsLine    = "Don't forget... your traps for the jerboa... they're boxy..."
	aflFoxSampleLine   = "Well it's your lucky day! Take this sample to a woman called Atza in Outer Fortis. She'll have exactly what we need."
	aflAtzaPileLine    = "It's all in that pile on the floor there. You can work it out, I'm sure."
	aflAssembledLine   = "All done!"
	aflApaturaDoneLine = "Actually... I think I'll just read the report."
)

var aflFoxSpawn = game.Location{X: 1623, Y: 2982, Z: 0}

// Sibling varbits of varp 4151: name -> {varbit, first
// bit, width}.
var aflVars = map[string][3]int{
	"report":       {9836, 5, 1},
	"bedCheck":     {9837, 6, 1},
	"bedRepair":    {9838, 7, 1},
	"catDistract":  {9839, 8, 1},
	"housetrapped": {9840, 9, 2},
	"masterMet":    {9841, 11, 1},
	"sampleTaken":  {9842, 12, 1},
	"mouseTaken":   {9843, 13, 1},
}

var aflHammerIDs = []int{2347, 25644, 29775}
var aflCatspeakIDs = []int{4677, 6544, 17002, 17040}

// "If the player has no inventory space:" and its friends.
var aflNoSpaceConditions = map[string]bool{
	"e8Gw-V": true, "nG-8od": true, "I-q-Xd": true,
	"6bjit4": true, "44YziC": true, "etZ1L7": true,
}

// Item boxes the capture shows for the page's message
// steps.
var aflMessageBoxes = map[string]int{
	"NIGwV0": aflToyMouse, "FAtnvh": aflToyMouse,
	"EU-hSW": aflPoultice,
	"PGRj0H": aflFurSample, "rc_N8o": aflFurSample, "-cQ3L8": aflFurSample,
	"a-lgm5": aflFurSample,
	"CTBIaF": aflTrimmedFur, "KG819o": aflTrimmedFur, "DbDMlx": aflTrimmedFur,
	"L7f8Yj": aflFoxsReport, "LUIK9t": aflFoxsReport, "qTFJ7n": aflFoxsReport,
	"akPfwh": aflPoultice,
}

// Text-only message boxes.
var aflStatements = map[string]bool{
	"MdlNBh": true, "LNk3X1": true, "fZnlnI": true, "AFxMNH": true, "oSl9ut": true,
}

var aflAssembleLines = map[string]bool{
	"Well, he actually got attacked on his way over here.":     true,
	"Oh he'll be alright. He was on the mend when I left him.": true,
}

type atFirstLight struct {
	rt         *runtime
	api        *plugins.Api
	quest      *Quest
	spawnedFox map[*game.Player]*game.NPC
}

func aflHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func aflHasTool(p *game.Player, itemIDs []int) bool {
	for _, id := range itemIDs {
		if aflHeld(p, id) {
			return true
		}
	}
	if p.Equipment() != nil {
		for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
			worn := p.Equipment().ItemAt(slot).ID()
			for _, id := range itemIDs {
				if worn == id {
					return true
				}
			}
		}
	}
	return false
}

func aflInventoryFull(p *game.Player) bool { return p81FreeSlots(p) == 0 }

func aflHoldsMouse(p *game.Player) bool {
	return aflHeld(p, aflToyMouse) || aflHeld(p, aflWoundMouse)
}

func (a *atFirstLight) packed(p *game.Player) int { return p81Attr(p, aflVarsAttr) }

func (a *atFirstLight) sub(p *game.Player, name string) int {
	v := aflVars[name]
	return (a.packed(p) >> v[1]) & ((1 << v[2]) - 1)
}

func (a *atFirstLight) setSub(p *game.Player, name string, value int) {
	v := aflVars[name]
	mask := ((1 << v[2]) - 1) << v[1]
	p.SetAttribute(aflVarsAttr, (a.packed(p)&^mask)|((value<<v[1])&mask))
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(v[0], value)
	}
}

func (a *atFirstLight) stage(p *game.Player) int { return a.quest.GetStage(p) }

func (a *atFirstLight) later(p *game.Player, ticks int, fn func()) {
	a.rt.p81Later(&struct{}{}, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func (a *atFirstLight) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	a.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func (a *atFirstLight) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return skills.MaxLevel(game.SkillHunter) >= 46 &&
		skills.MaxLevel(game.SkillHerblore) >= 30 &&
		skills.MaxLevel(game.SkillConstruction) >= 27 &&
		a.questComplete(p, "children_of_the_sun") &&
		a.questComplete(p, "eagles_peak")
}

func aflHasCatspeak(p *game.Player) bool {
	for _, id := range aflCatspeakIDs {
		if aflHeld(p, id) {
			return true
		}
	}
	if p.Equipment() != nil {
		worn := p.Equipment().ItemAt(game.AmuletSlot).ID()
		for _, id := range aflCatspeakIDs {
			if worn == id {
				return true
			}
		}
	}
	return false
}

func (a *atFirstLight) understandsCats(p *game.Player) bool {
	return aflHasCatspeak(p) || a.questComplete(p, "dragon_slayer_ii")
}

func aflCanRepairBed(p *game.Player) bool {
	return aflHeld(p, aflTrimmedFur) && aflHeld(p, aflJerboaTail) &&
		(aflHeld(p, aflNeedle) || aflHeld(p, aflCostumeNeedle))
}

// advance moves the stage (and Fox's presence) without
// ever regressing.
func (a *atFirstLight) advance(p *game.Player, stage int) {
	if a.stage(p) >= stage {
		return
	}
	a.quest.SetStage(p, stage)
	a.syncFox(p)
}

func aflTake(p *game.Player, itemID int) {
	if aflHeld(p, itemID) {
		p81Delete(p, itemID, 1)
	}
}

func aflGive(p *game.Player, itemID int) {
	if !aflHeld(p, itemID) && !aflInventoryFull(p) {
		p81Give(p, itemID, 1)
	}
}

// ---- variant selection ----

func (a *atFirstLight) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	switch ctx.NpcID {
	case aflApaturaNPC:
		return plugins.DialogueVariant(a.selectApaturaVariant(ctx.Player))
	case aflVerityNPC:
		return plugins.DialogueVariant(a.selectVerityVariant(ctx.Player))
	case aflWolfNPC:
		variant := a.selectWolfVariant(ctx.Player)
		if variant == "" {
			return nil
		}
		if a.stage(ctx.Player) >= aflStageComplete {
			return plugins.DialogueVariantOnPage("Guild Hunter Wolf (Master)", variant)
		}
		return plugins.DialogueVariant(variant)
	case aflFoxNPC:
		return plugins.DialogueVariant(a.selectFoxVariant(ctx.Player))
	}
	return nil
}

func (a *atFirstLight) selectApaturaVariant(p *game.Player) string {
	stage := a.stage(p)
	switch {
	case stage >= aflStageComplete:
		return "" // her standard-dialogue-subsequent-dialogue
	case stage >= aflStageBedRepaired:
		if a.sub(p, "report") == 1 {
			return "finishing-up-talking-to-apatura"
		}
		return ""
	case stage >= aflStagePoultice:
		return "fox-tracking-talking-to-guildmaster-apatura-after-giving-guild-hunter-fox-the-poultice"
	case stage >= aflStageFoxFound:
		return "fox-tracking-talking-to-guildmaster-apatura-after-finding-guild-hunter-fox"
	case stage >= aflStagePyreFoxes || a.sub(p, "bedCheck") == 1:
		return "a-missing-fox-talking-to-guildmaster-apatura-after-checking-the-cat-bed"
	case stage >= aflStageVerity:
		return "a-missing-fox-talking-to-guildmaster-apatura-after-talking-to-verity"
	case stage >= aflStageStarted:
		return "a-missing-fox-talking-to-guildmaster-apatura-talking-to-apatura-again"
	default:
		return "a-missing-fox-talking-to-guildmaster-apatura"
	}
}

func (a *atFirstLight) selectVerityVariant(p *game.Player) string {
	stage := a.stage(p)
	switch {
	case stage >= aflStageComplete:
		return "" // her standard-dialogue
	case a.sub(p, "report") == 1:
		if a.sub(p, "bedRepair") == 1 {
			return "finishing-up-talking-to-guild-scribe-verity-after-repairing-the-bed"
		}
		return "finishing-up-talking-to-verity-before-repairing-the-bed"
	case stage >= aflStageReport:
		if aflHeld(p, aflFoxsReport) {
			return "finishing-up-talking-to-verity"
		}
		return ""
	case stage >= aflStagePoultice:
		return "fox-tracking-talking-to-guild-scribe-verity-after-giving-fox-the-poultice"
	case stage >= aflStageFoxFound:
		return "fox-tracking-talking-to-guild-scribe-verity-after-talking-to-fox"
	case stage >= aflStageMouse:
		return "a-missing-fox-talking-to-verity-after-speaking-to-wolf"
	case stage >= aflStageVerity:
		return "a-missing-fox-talking-to-guild-scribe-verity-talking-to-verity-again"
	case stage >= aflStageStarted:
		return "a-missing-fox-talking-to-guild-scribe-verity"
	default:
		return ""
	}
}

func (a *atFirstLight) selectWolfVariant(p *game.Player) string {
	stage := a.stage(p)
	switch {
	case stage >= aflStageComplete:
		return "standard-dialogue-after-talking-to-verity"
	case a.sub(p, "report") == 1 || stage >= aflStageBedRepaired:
		if a.sub(p, "bedRepair") == 1 {
			return "finishing-up-talking-to-guild-hunter-wolf-after-repairing-the-bed"
		}
		return "finishing-up-talking-to-guild-hunter-wolf-after-turning-in-the-report"
	case stage >= aflStagePoultice:
		return "fox-tracking-talking-to-guild-hunter-wolf-after-giving-fox-the-poultice"
	case stage >= aflStageFoxFound:
		return "fox-tracking-talking-to-guild-hunter-wolf-after-talking-to-fox"
	case stage >= aflStagePyreFoxes:
		return "a-missing-fox-talking-to-wolf-after-inspecting-the-cat-bed-talking-to-wolf-again"
	case stage == aflStageMouse && a.sub(p, "bedCheck") == 1:
		return "a-missing-fox-talking-to-wolf-after-inspecting-the-cat-bed"
	case stage >= aflStageMouse:
		return "a-missing-fox-talking-to-guild-hunter-wolf-talking-to-wolf-again"
	case stage >= aflStageVerity:
		return "a-missing-fox-talking-to-guild-hunter-wolf"
	default:
		return ""
	}
}

func (a *atFirstLight) selectFoxVariant(p *game.Player) string {
	stage := a.stage(p)
	switch {
	case stage >= aflStageComplete:
		return ""
	case a.sub(p, "report") == 1:
		return "finishing-up-talking-to-guild-hunter-fox-after-turning-in-the-report"
	case stage >= aflStageReport:
		return "fox-tracking-reading-fox-s-report-talking-to-fox-again"
	case stage >= aflStageTrimmedFur:
		return "fox-tracking-talking-to-fox"
	case stage >= aflStageSampleGiven:
		return "fox-tracking-talking-to-fox-after-giving-atza-the-material"
	case stage >= aflStageSample:
		if !aflHeld(p, aflFurSample) && !aflInventoryFull(p) {
			return "fox-tracking-talking-to-fox-before-getting-the-fur-sample-with-inventory-space"
		}
		return "fox-tracking-talking-to-fox-before-getting-the-fur-sample-with-inventory-space-talking-to-fox-again"
	case stage >= aflStagePoultice:
		return "fox-tracking-talking-to-fox-with-the-makeshift-poultice"
	case stage >= aflStageFoxFound:
		if aflHeld(p, aflPoultice) {
			return "fox-tracking-talking-to-fox-with-the-makeshift-poultice"
		}
		return "fox-tracking-talking-to-guild-hunter-fox-talking-to-fox-again"
	case stage >= aflStagePyreFoxes:
		return "fox-tracking-talking-to-guild-hunter-fox"
	default:
		return ""
	}
}

// aflFromRecovery: after the poultice, the conversation
// picks up from Fox's recovery (the Wiki's "above").
func aflFromRecovery(steps []definition.DialogueStep) []definition.DialogueStep {
	for i, step := range steps {
		if step.Text == "Kuani! That's making a difference already." {
			return steps[i:]
		}
	}
	return steps
}

// ---- prose conditions ----

func (a *atFirstLight) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	stage := a.stage(p)
	if aflNoSpaceConditions[event.StepID] {
		return p81Answer(aflInventoryFull(p))
	}
	switch event.StepID {
	case "X-9CI3": // does not meet the quest's requirements
		return p81Answer(!a.meetsRequirements(p))
	case "2AzwyN": // never talked to Verity
		return p81Answer(stage <= aflStageStarted)
	case "dgY8x-": // previously talked to Verity
		return p81Answer(stage > aflStageStarted)
	case "iOxnjg": // space and has not yet gotten the mouse
		return p81Answer(!aflInventoryFull(p) && a.sub(p, "mouseTaken") == 0)
	case "SHkSHB": // has the toy mouse in their inventory
		return p81Answer(aflHoldsMouse(p))
	case "vL-AZN": // lost the toy mouse
		return p81Answer(a.sub(p, "mouseTaken") == 1 && !aflHoldsMouse(p) && a.sub(p, "catDistract") == 0)
	case "SdFoGP": // no catspeak amulet or Dragon Slayer II
		return p81Answer(!a.understandsCats(p))
	case "xAmw_A": // has a toy mouse (wound)
		return p81Answer(aflHeld(p, aflWoundMouse) || a.sub(p, "catDistract") == 1)
	case "c-avW4": // does not have a smooth leaf
		return p81Answer(!aflHeld(p, aflSmoothLeaf))
	case "aXen1A": // already has a smooth leaf
		return p81Answer(aflHeld(p, aflSmoothLeaf))
	case "khCtCH": // does not have a sticky leaf
		return p81Answer(!aflHeld(p, aflStickyLeaf))
	case "DM1ufw": // already has a sticky leaf
		return p81Answer(aflHeld(p, aflStickyLeaf))
	case "W8dord": // still has the fur sample, or full and not yet received
		return p81Answer(aflHeld(p, aflFurSample) || aflInventoryFull(p))
	case "XRTAlW": // lost the fur sample and has a full inventory
		return p81Answer(!aflHeld(p, aflFurSample) && aflInventoryFull(p))
	case "obG97l": // lost the fur sample
		return p81Answer(!aflHeld(p, aflFurSample))
	case "SVFxAS": // Atza: lost the sample
		return p81Answer(stage >= aflStageSample && !aflHeld(p, aflFurSample))
	case "t0t5aX": // lost the trimmed fur
		return p81Answer(stage >= aflStageTrimmedFur && !aflHeld(p, aflTrimmedFur) && a.sub(p, "bedRepair") == 0)
	case "zL_kax": // still has the trimmed fur
		return p81Answer(aflHeld(p, aflTrimmedFur))
	case "z0q-oA": // lost Fox's report
		return p81Answer(stage >= aflStageReport && a.sub(p, "report") == 0 && !aflHeld(p, aflFoxsReport))
	case "PUZnFQ": // still has Fox's report
		return p81Answer(aflHeld(p, aflFoxsReport))
	case "cAMLzj": // does not have the items to repair the bed
		return p81Answer(!aflCanRepairBed(p))
	case "QfBega": // has the items to repair the bed
		return p81Answer(aflCanRepairBed(p))
	}
	return nil
}

// ---- dialogue side effects ----

func (a *atFirstLight) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != aflApaturaNPC || event.Hook != aflStartHook || a.stage(p) != 0 {
		return
	}
	p.SetAttribute(aflVarsAttr, 0) // a ::quest reset keeps stale flags otherwise
	p.SetAttribute(aflStageVersionAttr, aflStageVersion)
	a.advance(p, aflStageStarted)
	a.setSub(p, "masterMet", 1)
	p.SendMessage("You've started a new quest: <col=081190>At First Light</col>")
}

// handleLine: line events fire as a run of lines is
// queued; captured changes as a line appears go in
// Before.
func (a *atFirstLight) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	text := event.Text
	at := func(expected string, action func()) {
		if text == expected {
			previous := event.Before
			event.Before = func() {
				if previous != nil {
					previous()
				}
				action()
			}
		}
	}
	stage := a.stage(p)
	if event.NPCID == aflVerityNPC && stage == aflStageStarted {
		at(aflVerityLeadLine, func() { a.advance(p, aflStageVerity) })
	}
	if event.NPCID == aflWolfNPC {
		if stage == aflStageVerity {
			at(aflWolfMouseLine, func() { a.advance(p, aflStageMouse) })
		}
		if stage == aflStageMouse {
			at(aflWolfPyreLine, func() { a.advance(p, aflStagePyreFoxes) })
		}
	}
	if event.NPCID == aflFoxNPC {
		if stage == aflStagePyreFoxes {
			at(aflFoxTrapsLine, func() { a.advance(p, aflStageFoxFound) })
		}
		if stage == aflStagePoultice {
			at(aflFoxSampleLine, func() { a.advance(p, aflStageSample) })
		}
	}
	if event.NPCID == aflAtzaNPC {
		if stage == aflStageSampleGiven && a.sub(p, "housetrapped") == 0 {
			at(aflAtzaPileLine, func() { a.setSub(p, "housetrapped", 1) })
		}
		if aflAssembleLines[text] {
			previous := event.Before
			event.Before = func() {
				if previous != nil {
					previous()
				}
				a.later(p, 1, func() { p.PerformAnimation(aflAssembleAnimation, 10) })
			}
		}
		at(aflAssembledLine, func() { a.setSub(p, "housetrapped", 2) })
	}
	if event.NPCID == aflApaturaNPC && stage == aflStageBedRepaired && text == aflApaturaDoneLine {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			a.quest.Complete(p, CompleteOptions{})
			a.syncFox(p)
		}
	}
}

func (a *atFirstLight) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Kind == "message" {
		if itemID, ok := aflMessageBoxes[event.StepID]; ok {
			event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
		}
		if aflStatements[event.StepID] {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
	}
	switch event.StepID {
	case "NIGwV0", "FAtnvh": // Wolf hands you a small toy mouse.
		if !aflHoldsMouse(p) {
			aflGive(p, aflToyMouse)
		}
		a.setSub(p, "mouseTaken", 1)
	case "MdlNBh": // You check the cat's bed...
		aflTake(p, aflWoundMouse)
		a.setSub(p, "catDistract", 1)
		a.setSub(p, "bedCheck", 1)
	case "LNk3X1": // Kiko happily starts playing with the toy mouse.
		aflTake(p, aflWoundMouse)
		a.setSub(p, "catDistract", 1)
	case "EU-hSW": // You give the poultice to Fox.
		aflTake(p, aflPoultice)
		a.advance(p, aflStagePoultice)
	case "PGRj0H", "rc_N8o", "-cQ3L8": // Fox gives you a fur sample.
		aflGive(p, aflFurSample)
		a.setSub(p, "sampleTaken", 1)
	case "a-lgm5": // You give the fur sample to Atza.
		aflTake(p, aflFurSample)
		a.advance(p, aflStageSampleGiven)
	case "CTBIaF", "KG819o", "DbDMlx": // Atza gives you some trimmed fur.
		aflGive(p, aflTrimmedFur)
		a.advance(p, aflStageTrimmedFur)
	case "L7f8Yj", "LUIK9t": // Fox gives you a report / writes another.
		aflGive(p, aflFoxsReport)
		if event.StepID == "L7f8Yj" {
			a.advance(p, aflStageReport)
		}
	case "qTFJ7n": // You give Fox's report to Guild Scribe Verity.
		aflTake(p, aflFoxsReport)
		a.setSub(p, "report", 1)
	case "fZnlnI": // You carefully fix up Kiko's bed.
		aflTake(p, aflTrimmedFur)
		aflTake(p, aflJerboaTail)
		p.PerformAnimation(aflRepairAnimation, 0)
		p.Skills().AddExperiences(game.SkillCrafting, aflRepairCraftingXP)
		a.setSub(p, "bedRepair", 1)
		a.advance(p, aflStageBedRepaired)
	}
}

// ---- NPCs ----

func (a *atFirstLight) handleAtzaTalk(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != aflAtzaNPC {
		return false
	}
	p := event.Player
	stage := a.stage(p)
	switch {
	case stage >= aflStageComplete:
		a.rt.startTranscript(p, aflAtzaNPC, "Atza", "standard-dialogue-after-finishing-at-first-light", event.NPC)
	case stage < aflStageSample:
		a.rt.startTranscript(p, aflAtzaNPC, "Atza", "standard-dialogue-before-at-first-light", event.NPC)
	case stage >= aflStageTrimmedFur:
		// The "talking to Atza again" variant carries the
		// imported guards: t0t5aX only replaces the trimmed
		// fur while the bed is unrepaired and zL_kax points
		// the player back to Fox.
		a.rt.startTranscript(p, aflAtzaNPC, aflPage,
			"fox-tracking-talking-to-atza-after-setting-up-the-equipment-talking-to-atza-again", event.NPC)
	case stage >= aflStageSampleGiven:
		trapped := a.sub(p, "housetrapped")
		if trapped == 2 {
			// The pile was assembled, but the trimmed fur
			// hand-out never reached the player.
			a.rt.startTranscript(p, aflAtzaNPC, aflPage,
				"fox-tracking-talking-to-atza-after-setting-up-the-equipment", event.NPC)
			return true
		}
		if trapped == 0 {
			a.setSub(p, "housetrapped", 1)
		}
		a.rt.startTranscript(p, aflAtzaNPC, aflPage,
			"fox-tracking-talking-to-atza-after-she-asks-to-set-up-the-equipment", event.NPC)
	default:
		a.rt.startTranscript(p, aflAtzaNPC, aflPage, "fox-tracking-talking-to-atza", event.NPC)
	}
	return true
}

func (a *atFirstLight) handlePetKiko(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != aflKikoNPC {
		return false
	}
	p := event.Player
	stage := a.stage(p)
	if stage >= aflStageMouse && stage < aflStageComplete {
		a.rt.startTranscript(p, aflKikoNPC, aflPage, "a-missing-fox-petting-kiko", event.NPC)
		return true
	}
	variant := "petting-kiko-without-a-catspeak-amulet"
	if a.understandsCats(p) {
		variant = "petting-kiko-with-a-catspeak-amulet"
	}
	a.rt.startTranscript(p, aflKikoNPC, "Guild Hunter Kiko", variant, event.NPC)
	return true
}

// talkFor claims Verity/Wolf back from Hunter's rumour
// Talk-to while the quest needs them.
func (a *atFirstLight) talkFor(npcID int, selectFn func(*game.Player) string) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		if event.NpcID != npcID {
			return false
		}
		variant := selectFn(event.Player)
		if variant == "" {
			return false
		}
		a.rt.startTranscript(event.Player, npcID, aflPage, variant, event.NPC)
		return true
	}
}

func (a *atFirstLight) handleFoxTalk(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != aflFoxNPC {
		return false
	}
	p := event.Player
	variant := a.selectFoxVariant(p)
	if variant == "" {
		return false
	}
	event.Handled = true
	if variant == "fox-tracking-talking-to-fox-with-the-makeshift-poultice" && a.stage(p) >= aflStagePoultice {
		a.rt.startTranscriptSelect(p, aflFoxNPC, aflPage, variant, event.NPC, aflFromRecovery)
	} else {
		a.rt.startTranscript(p, aflFoxNPC, aflPage, variant, event.NPC)
	}
	return true
}

// ---- objects ----

// pickLeaf: the pick, then the leaf two ticks on, in an
// item box.
func (a *atFirstLight) pickLeaf(p *game.Player, itemID int, message string) {
	if a.stage(p) != aflStageFoxFound {
		return
	}
	if aflHeld(p, itemID) {
		variant := "fox-tracking-picking-the-rough-looking-bush"
		if itemID == aflSmoothLeaf {
			variant = "fox-tracking-picking-the-leafy-bush"
		}
		a.rt.startTranscriptSelect(p, aflFoxNPC, aflPage, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				out := []definition.DialogueStep{}
				for _, step := range steps {
					if step.Type == "condition" {
						out = append(out, step)
					}
				}
				return out
			})
		return
	}
	if aflInventoryFull(p) {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p.PerformAnimation(aflPickAnimation, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(aflPickSound, 1, 15)
	}
	a.later(p, aflPickTicks, func() {
		if aflHeld(p, itemID) || aflInventoryFull(p) {
			return
		}
		p81Give(p, itemID, 1)
		if manager := p.GetDialogueManager(); manager != nil {
			manager.StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewItemStatementDialogue(0, itemID, message)))
		}
	})
}

func (a *atFirstLight) checkCatBed(p *game.Player) {
	stage := a.stage(p)
	if stage < aflStageMouse || stage > aflStageReport {
		return
	}
	if a.sub(p, "bedCheck") == 1 {
		a.rt.startTranscript(p, aflKikoNPC, aflPage,
			"a-missing-fox-using-a-wound-toy-mouse-on-kiko-or-the-cat-bed-checking-the-bed-again", nil)
		return
	}
	// A distracted Kiko lets the player straight at the
	// bed, as captured.
	if a.sub(p, "catDistract") == 1 {
		a.rt.startTranscriptSelect(p, aflKikoNPC, aflPage, "a-missing-fox-checking-the-cat-bed", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				out := []definition.DialogueStep{}
				for _, step := range steps {
					if step.ID == "xAmw_A" {
						for _, inner := range step.Steps {
							if inner.Type == "message" {
								out = append(out, inner)
							}
						}
					}
				}
				return out
			})
		return
	}
	a.rt.startTranscript(p, aflKikoNPC, aflPage, "a-missing-fox-checking-the-cat-bed", nil)
}

// setUpEquipment: the pile is worked on while Atza chats
// (two ticks before her first line), as captured.
func (a *atFirstLight) setUpEquipment(p *game.Player) {
	if a.stage(p) != aflStageSampleGiven || a.sub(p, "housetrapped") != 1 {
		return
	}
	if !aflHasTool(p, aflHammerIDs) {
		a.rt.startTranscript(p, aflAtzaNPC, aflPage,
			"fox-tracking-setting-up-the-pile-of-equipment-without-a-hammer", nil)
		return
	}
	p.PerformAnimation(aflAssembleAnimation, 10)
	a.later(p, aflAssembleLineTicks, func() {
		a.rt.startTranscript(p, aflAtzaNPC, aflPage, "fox-tracking-setting-up-the-pile-of-equipment", nil)
	})
}

func (a *atFirstLight) resolvedObjectID(event *plugins.ObjectInteractionEvent) (int, string) {
	resolvedID := event.ObjectID
	action := ""
	if event.Definition != nil {
		resolvedID = event.Definition.ID()
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			action = interactions[event.ClickType-1]
		}
	}
	if event.HasOption && event.Option != "" {
		action = event.Option
	}
	return resolvedID, action
}

func (a *atFirstLight) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	resolvedID, action := a.resolvedObjectID(event)
	switch {
	case resolvedID == aflLeafyBush && action == "Pick":
		event.Handled = true
		a.pickLeaf(p, aflSmoothLeaf, "You pull a smooth leaf off the bush.")
	case resolvedID == aflRoughBush && action == "Pick":
		event.Handled = true
		a.pickLeaf(p, aflStickyLeaf, "You pull a sticky leaf off the bush.")
	case (resolvedID == aflCatBedCheck || resolvedID == aflCatBedNoop) && action == "Check":
		event.Handled = true
		a.checkCatBed(p)
	case resolvedID == aflEquipmentObj && action == "Set-up":
		event.Handled = true
		a.setUpEquipment(p)
	}
}

// ---- items ----

func (a *atFirstLight) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	resolvedID := event.ObjectID
	if definition := a.api.ObjectDefinition(event.ObjectID, p); definition != nil {
		resolvedID = definition.ID()
	}
	if resolvedID != aflCatBedCheck && resolvedID != aflCatBedNoop {
		return
	}
	// The capture repairs with the jerboa tail used on the
	// bed; the trimmed fur works too.
	if event.ItemID == aflTrimmedFur || event.ItemID == aflJerboaTail {
		event.Handled = true
		if a.stage(p) < aflStageTrimmedFur {
			return
		}
		if a.sub(p, "bedRepair") == 1 {
			p.SendMessage("You have already repaired this bed.")
			return
		}
		a.rt.startTranscript(p, aflKikoNPC, aflPage, "finishing-up-repairing-kiko-s-bed", nil)
		return
	}
	if event.ItemID == aflWoundMouse && a.stage(p) == aflStageMouse {
		event.Handled = true
		a.distractKiko(p)
	}
}

// distractKiko: the wound mouse given to Kiko, as
// captured.
func (a *atFirstLight) distractKiko(p *game.Player) {
	aflTake(p, aflWoundMouse)
	a.setSub(p, "catDistract", 1)
	steps := aflLocateSteps(a.variantSteps("a-missing-fox-checking-the-cat-bed"), "xAmw_A")
	a.rt.startTranscriptSelect(p, aflKikoNPC, aflPage, "a-missing-fox-checking-the-cat-bed", nil,
		func([]definition.DialogueStep) []definition.DialogueStep {
			out := []definition.DialogueStep{}
			for _, step := range steps {
				if step.Type != "message" {
					out = append(out, step)
				}
			}
			return out
		})
}

func (a *atFirstLight) variantSteps(variant string) []definition.DialogueStep {
	if record := a.rt.transcriptRecord(aflPage); record != nil {
		return record.Variants[variant]
	}
	return nil
}

// aflLocateSteps finds a step id anywhere in a variant
// and returns its nested steps.
func aflLocateSteps(steps []definition.DialogueStep, id string) []definition.DialogueStep {
	for _, step := range steps {
		if step.ID == id {
			return step.Steps
		}
		if found := aflLocateSteps(step.Steps, id); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := aflLocateSteps(option.Steps, id); found != nil {
				return found
			}
		}
	}
	return nil
}

func (a *atFirstLight) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if a.stage(p) != aflStageFoxFound || aflHeld(p, aflPoultice) {
		return
	}
	ingredients := []int{aflSmoothLeaf, aflStickyLeaf, aflJerboaTail}
	used := 0
	for _, id := range ingredients {
		if event.UsedItemID == id || event.UsedWithItemID == id {
			used++
		}
	}
	if used < 2 {
		return
	}
	event.Handled = true
	for _, id := range ingredients {
		if !aflHeld(p, id) {
			a.rt.startTranscript(p, aflFoxNPC, aflPage,
				"fox-tracking-using-two-poultice-ingredients-together-without-the-third", nil)
			return
		}
	}
	for _, id := range ingredients {
		p81Delete(p, id, 1)
	}
	p81Give(p, aflPoultice, 1)
	p.PerformAnimation(aflPoulticeAnimation, 0)
	a.rt.startTranscript(p, aflFoxNPC, aflPage,
		"fox-tracking-using-two-poultice-ingredients-together-while-holding-all-three", nil)
}

func (a *atFirstLight) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := a.stage(p)
	switch event.NpcID {
	case aflFoxNPC:
		if event.ItemID == aflPoultice && stage == aflStageFoxFound {
			event.Handled = true
			a.rt.startTranscript(p, aflFoxNPC, aflPage,
				"fox-tracking-talking-to-fox-with-the-makeshift-poultice", event.Target)
		} else if event.ItemID == aflTrimmedFur && stage == aflStageTrimmedFur {
			event.Handled = true
			a.rt.startTranscript(p, aflFoxNPC, aflPage, "fox-tracking-talking-to-fox", event.Target)
		}
	case aflAtzaNPC:
		if event.ItemID == aflFurSample && stage == aflStageSample {
			event.Handled = true
			a.rt.startTranscript(p, aflAtzaNPC, aflPage, "fox-tracking-talking-to-atza", event.Target)
		}
	case aflVerityNPC:
		if event.ItemID == aflFoxsReport && aflHeld(p, aflFoxsReport) {
			event.Handled = true
			a.rt.startTranscript(p, aflVerityNPC, aflPage, "finishing-up-talking-to-verity", event.Target)
		}
	case aflKikoNPC:
		if event.ItemID == aflToyMouse {
			event.Handled = true
			a.rt.startTranscript(p, aflKikoNPC, aflPage,
				"a-missing-fox-using-an-unwound-toy-mouse-on-kiko", event.Target)
		} else if event.ItemID == aflWoundMouse {
			event.Handled = true
			a.distractKiko(p)
		}
	}
}

func (a *atFirstLight) handleReadReport(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != aflFoxsReport {
		return false
	}
	a.rt.startTranscript(event.Player, aflFoxNPC, aflPage, "fox-tracking-reading-fox-s-report", nil)
	return true
}

// ---- Fox, saves, login/logout and journal ----

func (a *atFirstLight) syncFox(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := a.stage(p)
	wanted := stage >= aflStagePyreFoxes && stage < aflStageComplete
	fox := a.spawnedFox[p]
	if wanted && fox == nil {
		if npc := p81SpawnOwner(a.api, aflFoxNPC, aflFoxSpawn, p); npc != nil {
			a.spawnedFox[p] = npc
		}
	} else if !wanted && fox != nil {
		a.api.RemoveNpc(fox)
		delete(a.spawnedFox, p)
	}
}

// migrate maps old stages 1-12 onto the captured values
// (and their flags onto the varbits), once.
func (a *atFirstLight) migrate(p *game.Player) {
	if p81Attr(p, aflStageVersionAttr) == aflStageVersion {
		return
	}
	p.SetAttribute(aflStageVersionAttr, aflStageVersion)
	old := a.stage(p)
	if old <= 0 {
		return
	}
	flags := p81Attr(p, aflOldFlagsAttr)
	repaired := flags&1 != 0
	sampleStage := 6
	if aflHeld(p, aflFurSample) {
		sampleStage = 7
	}
	reportStage := 10
	if repaired {
		reportStage = 11
	}
	mappedByOld := []int{0, 1, 2, 3, 3, 4, 5, sampleStage, 8, 9, 10, reportStage, 12}
	mapped := old
	if old < len(mappedByOld) {
		mapped = mappedByOld[old]
	}
	a.setSub(p, "masterMet", 1)
	if old >= 3 {
		a.setSub(p, "mouseTaken", 1)
	}
	if old >= 4 || flags&2 != 0 {
		a.setSub(p, "catDistract", 1)
	}
	if old >= 4 {
		a.setSub(p, "bedCheck", 1)
	}
	if old >= 7 && mapped >= 7 {
		a.setSub(p, "sampleTaken", 1)
	}
	if old >= 8 {
		if old >= 9 {
			a.setSub(p, "housetrapped", 2)
		} else {
			a.setSub(p, "housetrapped", 1)
		}
	}
	if old >= 11 {
		a.setSub(p, "report", 1)
	}
	if repaired {
		a.setSub(p, "bedRepair", 1)
	}
	a.quest.SetStage(p, mapped)
}

func (a *atFirstLight) syncVars(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil || p.IsBot {
		return
	}
	a.migrate(p)
	if sender := p81SenderOf(p); sender != nil {
		for name, v := range aflVars {
			sender.SendVarbit(v[0], a.sub(p, name))
		}
	}
	a.syncFox(p)
}

func (a *atFirstLight) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		a.rt.refreshQuestList(event.Player, false)
	}
}

func (a *atFirstLight) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if fox := a.spawnedFox[event.Player]; fox != nil {
		a.api.RemoveNpc(fox)
		delete(a.spawnedFox, event.Player)
	}
}

func (a *atFirstLight) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= aflStageComplete:
		return []string{
			"<str>Guildmaster Apatura asked me to help Guild Scribe Verity,</str>",
			"<str>who was worried about the missing Guild Hunter Fox.</str>",
			"<str>I found Fox, delivered his report and repaired Kiko's bed.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= aflStageReport:
		lines := []string{}
		if a.sub(p, "report") == 1 {
			lines = append(lines, "I delivered Fox's report to Guild Scribe Verity.")
		} else {
			lines = append(lines, "Fox gave me a report to take back to the guild.")
		}
		if a.sub(p, "bedRepair") == 1 {
			lines = append(lines, "I repaired Kiko's bed with the trimmed fur.")
		}
		lines = append(lines, "")
		if a.sub(p, "report") == 0 {
			lines = append(lines, "I should deliver it to <col=800000>Guild Scribe Verity</col> in the Burrow.")
		}
		if a.sub(p, "bedRepair") == 0 {
			lines = append(lines, "I should use the trimmed fur along with a jerboa tail to", "repair <col=800000>Kiko's bed</col>.")
		}
		if a.sub(p, "report") == 1 && a.sub(p, "bedRepair") == 1 {
			lines = append(lines, "I should speak to <col=800000>Guildmaster Apatura</col>.")
		}
		return lines
	case stage >= aflStageTrimmedFur:
		return []string{"I set up Atza's equipment and she gave me the trimmed fur.", "", "I should take it back to <col=800000>Fox</col> in the savannah."}
	case stage >= aflStageSampleGiven:
		return []string{"I gave Atza the fur sample. She asked me to set up the", "<col=800000>pile of equipment</col> on her floor first."}
	case stage >= aflStageSample:
		if aflHeld(p, aflFurSample) {
			return []string{"I gave Fox the poultice and he gave me a fur sample.", "", "I should take it to <col=800000>Atza</col> near the south western", "gate of Civitas illa Fortis."}
		}
		return []string{"I gave Fox the poultice but still need his sample of the", "fur from <col=800000>Kiko's bed</col>."}
	case stage >= aflStagePoultice:
		return []string{"I gave <col=800000>Fox</col> the poultice. I should see what he needs now."}
	case stage >= aflStageFoxFound:
		if aflHeld(p, aflPoultice) {
			return []string{"I found <col=800000>Fox</col> injured in the savannah.", "", "I should give him the makeshift poultice."}
		}
		return []string{"I found <col=800000>Fox</col> injured in the savannah.", "", "He needs a poultice of two kinds of leaves tied together", "with an embertailed jerboa tail."}
	case stage >= aflStagePyreFoxes:
		return []string{"Wolf thinks Fox stopped to hunt <col=800000>pyre foxes</col> on his way", "to the Locus Oasis. I should look for him in the savannah."}
	case stage >= aflStageMouse:
		if a.sub(p, "bedCheck") == 1 {
			return []string{"I distracted <col=800000>Kiko</col> and checked his bed.", "", "Some of the fur was deliberately cut off. I should tell", "<col=800000>Wolf</col> about it."}
		}
		return []string{"Wolf explained Fox was repairing <col=800000>Kiko's bed</col>.", "", "I should wind up the <col=800000>toy mouse</col> and distract Kiko", "so I can check the bed."}
	case stage >= aflStageVerity:
		return []string{"Guild Scribe Verity is worried about Guild Hunter Fox.", "", "She suggested I speak to <col=800000>Guild Hunter Wolf</col>."}
	case stage >= aflStageStarted:
		return []string{"Guildmaster Apatura asked me to help Guild Scribe Verity", "in <col=800000>The Burrow</col> below the Hunter Guild."}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Guildmaster",
			"Apatura</col> in the <col=800000>Hunter Guild</col>.",
			"",
			"I need level 46 Hunter, 30 Herblore and 27 Construction, and",
			"the Children of the Sun and Eagles' Peak quests.",
		}
	}
}

func registerAtFirstLight(rt *runtime, api *plugins.Api) *atFirstLight {
	a := &atFirstLight{rt: rt, api: api, spawnedFox: map[*game.Player]*game.NPC{}}
	api.PersistAttribute(aflVarsAttr, 0)
	api.PersistAttribute(aflStageVersionAttr)
	api.PersistAttribute(aflOldFlagsAttr)
	a.quest = rt.registerQuest(api, QuestDef{
		Key:             "at_first_light",
		Name:            aflPage,
		VarpID:          aflVarp,
		HasVarp:         true,
		VarbitID:        aflVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(aflStageStarted),
		CompletionValue: intPtr(aflStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillHunter, Amount: 4500, Label: "Hunter"},
			{SkillID: game.SkillConstruction, Amount: 800, Label: "Construction"},
			{SkillID: game.SkillHerblore, Amount: 500, Label: "Herblore"},
		},
		ScrollItemID: intPtr(aflTrimmedFur),
		OtherRewards: []string{"Access to Master Tier Hunters' Rumours"},
		BuildJournal: a.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			skills := p.Skills()
			skills.AddExperiences(game.SkillHunter, 4500)
			skills.AddExperiences(game.SkillConstruction, 800)
			skills.AddExperiences(game.SkillHerblore, 500)
		},
	})
	api.OnNpcDialogueVariant(a.selectVariant)
	api.OnNpcDialogueCondition(a.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", a.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", a.handleLine)
	api.OnCustomEvent("npc-dialogue:action", a.handleDialogueAction)
	api.OnNpcInteraction("Atza", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.handleAtzaTalk,
	})
	api.OnNpcInteraction("Guild Hunter Kiko", map[string]plugins.NpcInteractionHandler{
		"Pet": a.handlePetKiko,
	})
	api.OnNpcInteraction("Guild Scribe Verity", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkFor(aflVerityNPC, a.selectVerityVariant),
	})
	api.OnNpcInteraction("Guild Hunter Wolf (Master)", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkFor(aflWolfNPC, func(p *game.Player) string {
			// Post-quest Wolf answers from his own page via
			// the variant selector, as upstream's object
			// return falls through talkFor.
			if a.stage(p) >= aflStageComplete {
				return ""
			}
			return a.selectWolfVariant(p)
		}),
	})
	api.OnNpcInteraction("Guild Hunter Fox", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.handleFoxTalk,
	})
	api.OnObjectInteraction(a.handleObjectInteraction)
	api.OnItemOnObject(a.handleItemOnObject, nil)
	api.OnItemOnItem(a.handleItemOnItem, nil)
	api.OnItemOnNpc(a.handleItemOnNpc, nil)
	// Wind on the toy mouse: ClockworkToys (all clockwork toys).
	api.OnItemActionNamed("Fox's report", map[string]plugins.ItemActionHandler{
		"Read": a.handleReadReport,
	}, nil)
	api.OnCustomEvent("player:bootstrap-complete", a.syncVars)
	api.OnPlayerLogin(a.handleLogin)
	api.OnPlayerLogout(a.handleLogout)
	return a
}
