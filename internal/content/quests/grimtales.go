package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Grim Tales (members), ported from GrimTales.Quest.js
// (1,416 lines).
//
// The words come from the "Grim Tales" transcript page;
// this selects the variant for Sylas, Grimgnash, Rupert and
// Miazrqa, answers the step-id conditions, registers the
// missing quest scenery, and runs the feather, tower,
// pendant (piano/mouse hole), beanstalk and Glod gameplay.
//
// Stages (varbit 2783 in varp 1016; the wire value is the
// Quest Helper scale 0/10/19/20/30/40/50/60): 1 started, 2
// feather given, 3 met Rupert, 4 pendant task, 5 pendant
// found, 6 Rupert freed, 7 beans obtained, 8 beans planted,
// 9 beanstalk grown, 10 Glod defeated, 11 goblin given, 12
// stalk shrunk, 13 stalk cut, 14 complete. Side varbits
// 3694-3721 mirror the bits/piano progress as upstream.
//
// Rewards: 1 Quest point, 60,000 Woodcutting, 25,000
// Agility/Thieving, 15,000 Herblore, 10,000 Farming and
// 5,000 Hitpoints XP, and the dwarven helmet.
//
// Gaps (upstream's own, kept): the cache map has no
// placement for the earth mound, beanstalks, piano, music
// stand, beard or pendant, so the plugin registers them at
// their wiki tiles on startup/first login and growing/
// shrinking/chopping swaps the shared world object; the
// piano is interface 535's keys; the music sheet is given
// silently; Grimgnash's lash-out drains 20% of current
// hitpoints floored at 1; drinking shrink-me-quick near
// the witch's house teleports into the mouse hole; the
// tower door/trapdoor stay locked for the whole quest; the
// crumbling-wall Thieving and beard Agility checks use
// current levels; Miazrqa's pendant menu jumps are
// rewritten (fixPendantSteps) so the key branch stays
// reachable; completion is driven by Sylas's last epilogue
// line. Go seam named: the axe check has no item-name
// resolver in this package, so it reads a transcribed set
// of the cache ids whose name ends in " axe" (the upstream
// name test, battleaxes/pickaxes excluded by construction).

const (
	gtlPage           = "Grim Tales"
	gtlSylasNPC       = 5118
	gtlGrimgnashNPC   = 5119
	gtlRupertNPC      = 5120
	gtlMiazrqaNPC     = 5125
	gtlGlodNPC        = 5129
	gtlDrainPipeNPC   = 5122
	gtlVarp           = 1016
	gtlVarbit         = 2783
	gtlStageStarted   = 1
	gtlStageFeather   = 2
	gtlStageRupertMet = 3
	gtlStagePendant   = 4
	gtlStageFound     = 5
	gtlStageFreed     = 6
	gtlStageBeans     = 7
	gtlStagePlanted   = 8
	gtlStageGrown     = 9
	gtlStageGoblin    = 10
	gtlStageGiven     = 11
	gtlStageShrunk    = 12
	gtlStageCut       = 13
	gtlStageComplete  = 14
	gtlCompleteWire   = 60

	gtlFeatherItem     = 11196
	gtlPendantItem     = 11197
	gtlMusicSheetItem  = 11198
	gtlRupertHelmet    = 11199
	gtlDwarvenHelmet   = 11200
	gtlRecipeItem      = 11202
	gtlToDoListItem    = 11203
	gtlShrinkItem      = 11204
	gtlOglerootItem    = 11205
	gtlGoldenGoblin    = 11210
	gtlMagicBeans      = 11211
	gtlDoorKeyItem     = 2409
	gtlSeedDibberItem  = 5343
	gtlPianoInterface  = 535
	gtlBitsAttr        = "quest.grim_tales.bits"
	gtlHelmetGivenAttr = "grim-tales:rupert-helmet-given"
	gtlPianoAttr       = "grim-tales:piano-progress"

	gtlBitRupertSpoken  = 1 << 0
	gtlBitRupertIntro   = 1 << 1
	gtlBitBeardDown     = 1 << 2
	gtlBitStoryIntro    = 1 << 3
	gtlBitGriffinAsleep = 1 << 4
	gtlBitPianoOpen     = 1 << 5
	gtlBitPianoSearched = 1 << 6

	gtlTowerDoorObj   = 24759
	gtlDrainPipeObj   = 24723
	gtlBeardObj       = 24767
	gtlTrapdoorObj    = 15523
	gtlFeathersObj    = 24841
	gtlSignpostObj    = 15522
	gtlPianoObj       = 24721
	gtlPianoOpenObj   = 24722
	gtlMusicStandObj  = 24728
	gtlEarthMoundObj  = 24730
	gtlBeanMoundObj   = 24731
	gtlBeanstalkObj   = 24733
	gtlShrunkStalkObj = 24735
	gtlBeanstumpObj   = 24738
	gtlCloudStalkObj  = 24819
	gtlPendantObj     = 24780
	gtlMouseHoleObj   = 24799
	gtlGrateObj       = 24802
	gtlNailsUpObj     = 24795
	gtlNailsDownObj   = 24796
	gtlWitchDoorObj   = 2861
)

var (
	gtlRupertNPCs      = map[int]bool{5120: true, 5121: true, 5123: true, 5124: true}
	gtlDialogueNPCs    = map[int]bool{5118: true, 5119: true, 5120: true, 5125: true, 5122: true}
	gtlCrumblingWalls  = map[int]bool{24749: true, 24880: true}
	gtlTarrominUnf     = map[int]bool{95: true, 96: true}
	gtlEarthMoundTile  = game.Location{X: 2920, Y: 3423, Z: 0}
	gtlBeardGroundTile = game.Location{X: 2966, Y: 3464, Z: 0}
	gtlBeardTopTile    = game.Location{X: 2966, Y: 3468, Z: 2}
	gtlTowerTopTile    = game.Location{X: 2968, Y: 3468, Z: 2}
	gtlPianoTile       = game.Location{X: 2907, Y: 9870, Z: 0}
	gtlMusicStandTile  = game.Location{X: 2900, Y: 9875, Z: 0}
	gtlPendantTile     = game.Location{X: 2262, Y: 5516, Z: 3}
	gtlMouseEntryTile  = game.Location{X: 2275, Y: 5530, Z: 0}
	gtlCellarTile      = game.Location{X: 2907, Y: 9876, Z: 0}
	gtlGlodTile        = game.Location{X: 2148, Y: 5528, Z: 3}
	gtlPianoTune       = []string{
		"upper-e", "upper-f", "upper-e", "upper-d", "upper-c", "a", "e", "g", "a",
	}
	gtlPianoButtons = map[int]string{
		(gtlPianoInterface << 16) | 77: "upper-e",
		(gtlPianoInterface << 16) | 78: "upper-f",
		(gtlPianoInterface << 16) | 76: "upper-d",
		(gtlPianoInterface << 16) | 75: "upper-c",
		(gtlPianoInterface << 16) | 73: "a",
		(gtlPianoInterface << 16) | 70: "e",
		(gtlPianoInterface << 16) | 72: "g",
	}
	gtlPianoNoteMsgs = []string{
		"ZNc_gU", "J4H8Je", "p6_WrQ", "YyCouY", "-KzTuA", "oItvCU", "DOh0JW", "_Xs4C4", "4kmCmc",
	}
	gtlGriffinSleepSteps = map[string]bool{
		"iJPYA9": true, "S259BU": true, "0aew0m": true, "aXvQHi": true,
	}
	gtlGriffinLashSteps = map[string]bool{
		"uTkcMa": true, "GWj6Rg": true, "rUuvyP": true, "5CqreZ": true,
		"EsUIwu": true, "9QZfVO": true, "qEadwe": true, "BmYTAz": true,
		"zZV-ZZ": true, "V0aEhm": true, "newYLJ": true, "kHapTe": true,
		"gzBAli": true, "rEGCdb": true, "JNKFvr": true, "c1fukz": true,
		"oIhtkX": true,
	}
	gtlWateringDoses = map[int]int{
		5340: 5339, 5339: 5338, 5338: 5337, 5337: 5336,
		5336: 5335, 5335: 5334, 5334: 5333, 5333: 5331,
	}
	// Cache ids whose item name ends in " axe" (see header).
	gtlAxeItems = map[int]bool{
		494: true, 495: true, 496: true, 497: true, 498: true, 499: true,
		500: true, 501: true, 502: true, 503: true, 504: true, 505: true,
		506: true, 507: true, 1349: true, 1350: true, 1351: true,
		1352: true, 1353: true, 1354: true, 1355: true, 1356: true,
		1357: true, 1358: true, 1359: true, 1360: true, 1361: true,
		1362: true, 4415: true, 4444: true, 6739: true, 6740: true,
		6741: true, 6742: true, 10491: true, 13241: true, 14028: true,
		14705: true, 14706: true, 14707: true, 14708: true, 14709: true,
		14710: true, 14711: true, 14712: true, 17102: true, 17683: true,
		17702: true, 20011: true, 20012: true, 20013: true, 22634: true,
		22635: true, 23279: true, 23280: true, 23281: true, 23673: true,
		23674: true, 23821: true, 23862: true, 25110: true, 25111: true,
		25484: true, 28196: true, 28197: true, 28198: true, 28199: true,
		28200: true, 28201: true, 28202: true, 28203: true, 28204: true,
		28205: true, 28206: true, 28207: true, 28208: true, 28209: true,
		28210: true, 28211: true, 28212: true, 28213: true, 28214: true,
		28215: true, 28216: true, 28217: true, 28218: true, 28219: true,
		28220: true, 28222: true, 28226: true, 28227: true, 28228: true,
		28338: true, 28339: true, 28340: true, 28773: true, 28774: true,
		28810: true, 28811: true, 28812: true, 28813: true, 28814: true,
		28815: true, 30320: true, 30989: true, 30990: true,
	}
)

type grimTales struct {
	rt             *runtime
	api            *plugins.Api
	quest          *Quest
	worldInstalled bool
	installed      []plugins.GameObject
	glodByPlayer   map[*game.Player]*game.NPC
	messageIndex   map[string]string
}

func (g *grimTales) bits(p *game.Player) int { return p81Attr(p, gtlBitsAttr) }

func (g *grimTales) hasBit(p *game.Player, bit int) bool { return g.bits(p)&bit != 0 }

func (g *grimTales) setBit(p *game.Player, bit int) {
	p.SetAttribute(gtlBitsAttr, g.bits(p)|bit)
	g.syncQuestHelperState(p)
}

func (g *grimTales) pianoProgress(p *game.Player) int {
	progress := p81Attr(p, gtlPianoAttr)
	if progress < 0 {
		return 0
	}
	if progress > len(gtlPianoTune) {
		return len(gtlPianoTune)
	}
	return progress
}

func (g *grimTales) wireValue(stage int, p *game.Player) int {
	switch {
	case stage >= gtlStageComplete:
		return gtlCompleteWire
	case stage >= gtlStageCut:
		return 50
	case stage >= gtlStageGiven:
		return 40
	case stage >= gtlStageGrown:
		return 30
	case stage >= gtlStageBeans:
		return 20
	case stage == gtlStageFreed && p != nil && p81Attr(p, gtlHelmetGivenAttr) != 0:
		return 19
	case stage >= gtlStageStarted:
		return 10
	}
	return 0
}

func (g *grimTales) syncQuestHelperState(p *game.Player) {
	if g.quest == nil || p == nil {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := g.quest.GetStage(p)
	dwarfQuest := 0
	switch {
	case stage >= gtlStageFreed:
		dwarfQuest = 25
	case stage >= gtlStagePendant:
		dwarfQuest = 20
	case stage >= gtlStageRupertMet:
		dwarfQuest = 15
	case g.hasBit(p, gtlBitBeardDown):
		dwarfQuest = 10
	case g.hasBit(p, gtlBitRupertSpoken):
		dwarfQuest = 5
	}
	stalkState := 0
	switch {
	case stage >= gtlStageShrunk:
		stalkState = 3
	case stage >= gtlStageGrown:
		stalkState = 2
	case stage >= gtlStagePlanted:
		stalkState = 1
	}
	flag := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	sender.SendVarbit(gtlVarbit, g.wireValue(stage, p))
	sender.SendVarbit(3717, flag(g.hasBit(p, gtlBitGriffinAsleep)))
	sender.SendVarbit(3694, dwarfQuest)
	sender.SendVarbit(3701, flag(stage >= gtlStageFreed))
	sender.SendVarbit(3714, stalkState)
	sender.SendVarbit(3715, flag(stage >= gtlStageGoblin))
	sender.SendVarbit(3716, flag(g.hasBit(p, gtlBitPianoSearched)))
	sender.SendVarbit(3697, g.pianoProgress(p))
	sender.SendVarbit(3698, flag(g.hasBit(p, gtlBitPianoOpen)))
	sender.SendVarbit(3711, flag(g.hasBit(p, gtlBitBeardDown)))
	sender.SendVarbit(3719, flag(stage >= gtlStageFeather))
	sender.SendVarbit(3721, flag(stage == gtlStageFound && p81Has(p, gtlPendantItem, 1)))
}

func (g *grimTales) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if ok && event != nil && event.Key == "grim_tales" {
		g.syncQuestHelperState(event.Player)
	}
}

func (g *grimTales) playVariant(p *game.Player, npcID int, variant string) {
	g.rt.startTranscript(p, npcID, gtlPage, variant, nil)
}

func (g *grimTales) pageMessage(stepID string) string {
	if g.messageIndex == nil {
		g.messageIndex = map[string]string{}
		var walk func([]definition.DialogueStep)
		walk = func(steps []definition.DialogueStep) {
			for _, step := range steps {
				if step.Type == "message" && step.ID != "" {
					g.messageIndex[step.ID] = step.Text
				}
				for _, option := range step.Options {
					walk(option.Steps)
				}
				walk(step.Steps)
			}
		}
		if record := g.rt.transcriptRecord(gtlPage); record != nil {
			for _, steps := range record.Variants {
				walk(steps)
			}
		}
	}
	return g.messageIndex[stepID]
}

func (g *grimTales) meetsRequirements(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillFarming) < 45 ||
		p.Skills().CurrentLevel(game.SkillHerblore) < 52 ||
		p.Skills().CurrentLevel(game.SkillThieving) < 58 ||
		p.Skills().CurrentLevel(game.SkillAgility) < 59 ||
		p.Skills().CurrentLevel(game.SkillWoodcutting) < 71 {
		return false
	}
	return k132aQuestComplete(g.rt, p, "witchs_house")
}

func gtlHasAxe(p *game.Player) bool {
	if p.Inventory() != nil {
		for slot := 0; slot < 28; slot++ {
			if gtlAxeItems[p.Inventory().ItemAt(slot).ID()] {
				return true
			}
		}
	}
	return p.Equipment() != nil && gtlAxeItems[p.Equipment().ItemAt(game.WeaponSlot).ID()]
}

func (g *grimTales) useWateringCan(p *game.Player) bool {
	// Dose order matters only for which can is spent; walk
	// fullest first, as upstream's map insertion order.
	for _, canID := range []int{5340, 5339, 5338, 5337, 5336, 5335, 5334, 5333} {
		if p81Has(p, canID, 1) {
			p81Delete(p, canID, 1)
			p81Give(p, gtlWateringDoses[canID], 1)
			return true
		}
	}
	return false
}

func gtlStepThrough(p *game.Player, location game.Location) {
	current := p.Location()
	dx, dy := current.X-location.X, current.Y-location.Y
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	var destination game.Location
	if abs(dx) >= abs(dy) {
		step := 1
		if dx < 0 {
			step = -1
		}
		destination = game.Location{X: location.X - step, Y: location.Y, Z: current.Z}
	} else {
		step := 1
		if dy < 0 {
			step = -1
		}
		destination = game.Location{X: location.X, Y: location.Y - step, Z: current.Z}
	}
	p81Move(p, destination)
}

func gtlNearArea(p *game.Player, minX, maxX, minY, maxY int) bool {
	loc := p.Location()
	return loc.X >= minX && loc.X <= maxX && loc.Y >= minY && loc.Y <= maxY
}

// ---- world setup ----

func (g *grimTales) registerQuestObject(objectID int, tile game.Location) {
	manager := g.api.GetObjectManager()
	if manager == nil {
		return
	}
	object := game.NewGameObject(objectID, tile, 10, 0, nil)
	manager.Register(object, true)
	g.installed = append(g.installed, object)
}

func (g *grimTales) swapQuestObject(oldID, newID int, tile game.Location) {
	manager := g.api.GetObjectManager()
	if manager == nil {
		return
	}
	for i := len(g.installed) - 1; i >= 0; i-- {
		object := g.installed[i]
		if object.ID() == oldID && object.Location() == tile {
			manager.Deregister(object, true)
			g.installed = append(g.installed[:i], g.installed[i+1:]...)
		}
	}
	g.registerQuestObject(newID, tile)
}

func (g *grimTales) installWorld() {
	if g.worldInstalled {
		return
	}
	g.worldInstalled = true
	g.registerQuestObject(gtlEarthMoundObj, gtlEarthMoundTile)
	g.registerQuestObject(gtlBeardObj, gtlBeardGroundTile)
	g.registerQuestObject(gtlBeardObj, gtlBeardTopTile)
	g.registerQuestObject(gtlMusicStandObj, gtlMusicStandTile)
	g.registerQuestObject(gtlPendantObj, gtlPendantTile)
}

func (g *grimTales) handleStartup(event *plugins.ServerLifecycleEvent) {
	g.installWorld()
}

func (g *grimTales) ensureGlod(p *game.Player) {
	if g.glodByPlayer[p] != nil {
		return
	}
	if npc := p81SpawnOwner(g.api, gtlGlodNPC, gtlGlodTile, p); npc != nil {
		g.glodByPlayer[p] = npc
	}
}

func (g *grimTales) removeGlod(p *game.Player) {
	if npc := g.glodByPlayer[p]; npc != nil {
		g.api.RemoveNpc(npc)
		delete(g.glodByPlayer, p)
	}
}

func (g *grimTales) syncNpcs(p *game.Player) {
	if g.quest.GetStage(p) == gtlStageGrown {
		g.ensureGlod(p)
	} else {
		g.removeGlod(p)
	}
}

// ---- dialogue ----

func gtlSelectBeanReceiptSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	lineIndex, actionIndex := -1, -1
	for i, step := range steps {
		if step.Type == "line" && step.Speaker == "Sylas" &&
			step.Text == "Here are the beans as promised." {
			lineIndex = i
		}
		if lineIndex >= 0 && i > lineIndex && step.Type == "action" && step.ID == "4ncaBB" {
			actionIndex = i
			break
		}
	}
	if lineIndex < 0 || actionIndex != lineIndex+1 {
		return nil
	}
	return steps[lineIndex : actionIndex+1]
}

func (g *grimTales) sylasVariant(p *game.Player, stage int) (string, string, func([]definition.DialogueStep) []definition.DialogueStep) {
	switch {
	case stage >= gtlStageComplete:
		return "Sylas", "after-grim-tales", nil
	case stage == 0:
		return gtlPage, "getting-started", nil
	case stage == gtlStageStarted:
		if p81Has(p, gtlFeatherItem, 1) {
			return gtlPage, "obtaining-grimgnash-s-feather-giving-sylas-the-feather", nil
		}
		return gtlPage, "getting-started-speaking-to-sylas-again", nil
	case stage == gtlStageFreed:
		if p81Has(p, gtlRupertHelmet, 1) || p81Attr(p, gtlHelmetGivenAttr) != 0 {
			return gtlPage, "getting-sylas-magic-bean-returning-to-sylas", nil
		}
		return gtlPage, "getting-started-speaking-to-sylas-again", nil
	case stage == gtlStageBeans && !p81Has(p, gtlMagicBeans, 1):
		return gtlPage, "getting-sylas-magic-bean-returning-to-sylas", gtlSelectBeanReceiptSteps
	case stage <= gtlStageFound:
		return gtlPage, "getting-started-speaking-to-sylas-again", nil
	case stage <= gtlStagePlanted:
		return gtlPage, "getting-sylas-magic-bean-asking-sylas-about-the-bean-again", nil
	case stage == gtlStageGrown || stage == gtlStageGoblin:
		if stage == gtlStageGoblin && p81Has(p, gtlGoldenGoblin, 1) {
			return gtlPage, "the-final-battle-speaking-to-sylas-after-defeating-glod", nil
		}
		return gtlPage, "the-final-battle-talking-to-sylas-after-growing-the-beanstalk", nil
	case stage <= gtlStageShrunk:
		return gtlPage, "the-final-battle-asking-sylas-how-to-cut-down-the-stock", nil
	case stage == gtlStageCut:
		if p.Inventory() != nil && p.Inventory().IsFull() {
			return gtlPage, "finishing-the-quest-talking-to-sylas-without-a-free-inventory-space", nil
		}
		return gtlPage, "finishing-the-quest-finishing-up", nil
	}
	return "", "", nil
}

func (g *grimTales) miazrqaVariant(p *game.Player, stage int) (string, string) {
	switch {
	case stage >= gtlStageComplete:
		return "Miazrqa", "standard-dialogue-after-completion-of-grim-tales"
	case stage <= gtlStageFeather:
		if g.hasBit(p, gtlBitRupertSpoken) {
			return gtlPage, "entering-the-tower-speaking-with-miazrqa-after-first-dialogue-with-rupert"
		}
		return gtlPage, "entering-the-tower-talking-to-miazrqa-before-speaking-with-rupert"
	case stage == gtlStageRupertMet:
		return gtlPage, "looking-for-miazrqa-s-pendant"
	case stage == gtlStagePendant:
		return gtlPage, "looking-for-miazrqa-s-pendant-talking-to-miazrqa-again-before-leaving"
	case stage == gtlStageFound:
		return gtlPage, "looking-for-miazrqa-s-pendant-returning-miazrqa-s-pendant"
	}
	return gtlPage, "looking-for-miazrqa-s-pendant-talking-to-miazrqa-again"
}

// gtlFixPendantSteps rewrites the cousin-guess menu jumps
// (see header).
func gtlFixPendantSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	clone := gtlCloneSteps(steps)
	var walk func([]definition.DialogueStep)
	walk = func(list []definition.DialogueStep) {
		for i := range list {
			step := &list[i]
			if step.Type == "choice" && len(step.Options) > 0 {
				var continuation, correct *definition.DialogueOptionStep
				for j := range step.Options {
					if strings.HasPrefix(step.Options[j].Text, "Your first-cousin, once removed?") {
						continuation = &step.Options[j]
					}
					if strings.HasPrefix(step.Options[j].Text, "Your second-cousin, twice removed?") {
						correct = &step.Options[j]
					}
				}
				if correct != nil && continuation != nil && len(continuation.Steps) > 0 {
					questions := continuation.Steps[len(continuation.Steps)-1]
					for j := range step.Options {
						option := &step.Options[j]
						jump := -1
						for k, entry := range option.Steps {
							if entry.Type == "jump" {
								jump = k
								break
							}
						}
						if jump < 0 {
							continue
						}
						if option == correct {
							option.Steps[jump] = gtlCloneSteps([]definition.DialogueStep{questions})[0]
						} else {
							option.Steps[jump] = definition.DialogueStep{Type: "jump", Reference: "other"}
						}
					}
				}
				for j := range step.Options {
					for k := range step.Options[j].Steps {
						entry := &step.Options[j].Steps[k]
						if entry.Type == "jump" && entry.Reference == "previous" {
							entry.Reference = "other"
						}
					}
				}
			}
			walk(step.Steps)
			for j := range step.Options {
				walk(step.Options[j].Steps)
			}
		}
	}
	walk(clone)
	return clone
}

func gtlCloneSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		out[i].Steps = gtlCloneSteps(step.Steps)
		if len(step.Options) > 0 {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				options[j] = option
				options[j].Steps = gtlCloneSteps(option.Steps)
			}
			out[i].Options = options
		}
	}
	return out
}

func (g *grimTales) talkToMiazrqa(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != gtlMiazrqaNPC || g.quest.GetStage(event.Player) != gtlStageRupertMet {
		return false
	}
	event.Handled = true
	g.rt.startTranscriptSelect(event.Player, event.NpcID, gtlPage,
		"looking-for-miazrqa-s-pendant", event.NPC, gtlFixPendantSteps)
	return true
}

func (g *grimTales) rupertVariant(p *game.Player, stage int) (string, string) {
	switch {
	case stage < gtlStageFeather:
		return "", ""
	case stage == gtlStageFeather:
		return gtlPage, "entering-the-tower-speaking-to-rupert-in-the-tower"
	case stage == gtlStageRupertMet:
		return gtlPage, "entering-the-tower-speaking-to-rupert-again-2"
	case stage == gtlStagePendant:
		return gtlPage, "looking-for-miazrqa-s-pendant-talking-to-rupert-before-looking-for-miazrqa-s-pendant"
	case stage == gtlStageFound:
		return gtlPage, "looking-for-miazrqa-s-pendant-talking-to-rupert-the-beard-before-handing-the-pendant"
	case stage == gtlStageFreed && !p81Has(p, gtlRupertHelmet, 1):
		return gtlPage, "looking-for-miazrqa-s-pendant-speaking-with-rupert"
	}
	return "Rupert the Beard", "after-grim-tales"
}

func (g *grimTales) grimgnashVariant(p *game.Player, stage int) (string, string) {
	if g.hasBit(p, gtlBitGriffinAsleep) {
		return gtlPage, "obtaining-grimgnash-s-feather-trying-to-talk-to-grimgnash-after-he-s-asleep"
	}
	if stage >= gtlStageStarted && stage < gtlStageComplete {
		if g.hasBit(p, gtlBitStoryIntro) {
			return gtlPage, "obtaining-grimgnash-s-feather-putting-grimgnash-to-sleep"
		}
		return gtlPage, "obtaining-grimgnash-s-feather-initial-conversation-with-grimgnash"
	}
	return "Grimgnash", "before-grim-tales"
}

func (g *grimTales) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	if p == nil {
		return nil
	}
	stage := g.quest.GetStage(p)
	page, variant := "", ""
	switch {
	case ctx.NpcID == gtlSylasNPC:
		var selectFn func([]definition.DialogueStep) []definition.DialogueStep
		page, variant, selectFn = g.sylasVariant(p, stage)
		if selectFn != nil && variant != "" {
			// The bean-reclaim tail needs its select; play it
			// directly and answer with an empty variant on the
			// page so no second conversation starts.
			g.rt.startTranscriptSelect(p, gtlSylasNPC, page, variant, nil, selectFn)
			return p81Variant(gtlPage, "")
		}
	case ctx.NpcID == gtlMiazrqaNPC:
		page, variant = g.miazrqaVariant(p, stage)
	case gtlRupertNPCs[ctx.NpcID]:
		page, variant = g.rupertVariant(p, stage)
	case ctx.NpcID == gtlGrimgnashNPC:
		page, variant = g.grimgnashVariant(p, stage)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(page, variant)
}

func (g *grimTales) talkToGrimgnash(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	page, variant := g.grimgnashVariant(p, g.quest.GetStage(p))
	g.rt.startTranscript(p, gtlGrimgnashNPC, page, variant, event.NPC)
	event.Handled = true
	return true
}

func (g *grimTales) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	if p == nil || event.StepID == "" || !gtlDialogueNPCs[event.NpcID] {
		return nil
	}
	switch event.StepID {
	case "7a_R6r":
		return p81Answer(!g.meetsRequirements(p))
	case "KTNiA9":
		return p81Answer(p81Has(p, gtlFeatherItem, 1))
	case "g_ZNbn":
		return p81Answer(!g.hasBit(p, gtlBitRupertSpoken))
	case "MDKJT6":
		return p81Answer(g.hasBit(p, gtlBitRupertSpoken))
	case "TpT0Oe":
		return p81Answer(!p81Has(p, gtlDoorKeyItem, 1))
	case "IwfacL":
		return p81Answer(p81Has(p, gtlDoorKeyItem, 1))
	}
	return nil
}

func (g *grimTales) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == gtlGrimgnashNPC &&
		event.Option == "I heard you were a great and mighty Griffin!" {
		g.setBit(p, gtlBitStoryIntro)
		return
	}
	if event.NPCID == gtlMiazrqaNPC &&
		strings.HasPrefix(event.Option, "I see there is an embarrassed-looking dwarf") &&
		g.quest.GetStage(p) == gtlStageRupertMet {
		g.quest.SetStage(p, gtlStagePendant)
	}
}

func (g *grimTales) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text := event.Player, event.Text
	stage := g.quest.GetStage(p)
	if event.NPCID == gtlSylasNPC {
		switch {
		case stage == 0 && strings.HasPrefix(text, "Ahhh, good day young adventurer. A good day indeed!"):
			g.quest.SetStage(p, gtlStageStarted)
		case stage == gtlStageStarted && strings.HasPrefix(text, "Ah! Good work. Let me take that from you then."):
			if p81Has(p, gtlFeatherItem, 1) {
				p81Delete(p, gtlFeatherItem, 1)
			}
			g.quest.SetStage(p, gtlStageFeather)
		case stage == gtlStageGoblin && strings.HasPrefix(text, "First, let me take that goblin from you."):
			if !p81Has(p, gtlGoldenGoblin, 1) {
				return
			}
			p81Delete(p, gtlGoldenGoblin, 1)
			g.quest.SetStage(p, gtlStageGiven)
		case stage == gtlStageCut && strings.HasPrefix(text, "Anyway, I have removed the potion now"):
			g.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if gtlRupertNPCs[event.NPCID] && stage == gtlStageFeather &&
		strings.HasPrefix(text, "Ah! Straight to the point, eh, what?") {
		g.quest.SetStage(p, gtlStageRupertMet)
	}
}

func (g *grimTales) lashOut(p *game.Player) {
	hitpoints := p.Skills().CurrentLevel(game.SkillHitpoints)
	damage := (hitpoints*20 + 99) / 100
	if damage < 1 {
		damage = 1
	}
	remaining := hitpoints - damage
	if remaining < 1 {
		remaining = 1
	}
	p.Skills().SetCurrentLevel(game.SkillHitpoints, remaining, true)
}

func (g *grimTales) givePianoLoot(p *game.Player) {
	if g.hasBit(p, gtlBitPianoSearched) {
		return
	}
	missingSlots := 0
	for _, itemID := range []int{gtlRecipeItem, gtlToDoListItem} {
		if !p81Has(p, itemID, 1) {
			missingSlots++
		}
	}
	rootsStack := p.ItemDefinitions() != nil && p.ItemDefinitions().IsStackable(gtlOglerootItem)
	missingRoots := 2 - p.Inventory().GetAmount(gtlOglerootItem)
	if missingRoots < 0 {
		missingRoots = 0
	}
	rootSlots := missingRoots
	if rootsStack {
		rootSlots = 0
		if !p81Has(p, gtlOglerootItem, 1) {
			rootSlots = 1
		}
	}
	if missingSlots+rootSlots > p81FreeSlots(p) {
		p.SendMessage("You need more inventory space to search the piano.")
		return
	}
	if !p81Has(p, gtlRecipeItem, 1) {
		p81Give(p, gtlRecipeItem, 1)
	}
	if !p81Has(p, gtlToDoListItem, 1) {
		p81Give(p, gtlToDoListItem, 1)
	}
	if missingRoots > 0 {
		p81Give(p, gtlOglerootItem, missingRoots)
	}
	g.setBit(p, gtlBitPianoSearched)
}

func (g *grimTales) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" ||
		!gtlDialogueNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if gtlGriffinSleepSteps[event.StepID] {
		g.setBit(p, gtlBitGriffinAsleep)
		return
	}
	if gtlGriffinLashSteps[event.StepID] {
		g.lashOut(p)
		return
	}
	switch event.StepID {
	case "aLgFIp":
		g.setBit(p, gtlBitBeardDown)
	case "CzhK4D":
		if !p81Has(p, gtlFeatherItem, 1) {
			p81Give(p, gtlFeatherItem, 1)
		}
	case "Q0UzpC":
		if !p81Has(p, gtlDoorKeyItem, 1) {
			p81Give(p, gtlDoorKeyItem, 1)
		}
		if g.quest.GetStage(p) == gtlStageRupertMet {
			g.quest.SetStage(p, gtlStagePendant)
		}
	case "1fP9ED":
		g.givePianoLoot(p)
	case "kF0r9w":
		if !p81Has(p, gtlRupertHelmet, 1) {
			p81Give(p, gtlRupertHelmet, 1)
		}
	case "scnFAs":
		if p81Has(p, gtlRupertHelmet, 1) {
			p81Delete(p, gtlRupertHelmet, 1)
			if g.quest.GetStage(p) == gtlStageFreed {
				p.SetAttribute(gtlHelmetGivenAttr, 1)
				g.syncQuestHelperState(p)
			}
		}
	case "4ncaBB":
		if !p81Has(p, gtlMagicBeans, 1) {
			if p81FreeSlots(p) < 1 {
				return
			}
			p81Give(p, gtlMagicBeans, 1)
			if !p81Has(p, gtlMagicBeans, 1) {
				return
			}
		}
		if g.quest.GetStage(p) == gtlStageFreed {
			p.SetAttribute(gtlHelmetGivenAttr, 0)
			g.quest.SetStage(p, gtlStageBeans)
		}
	case "6CrztP":
		if p81Has(p, gtlPendantItem, 1) {
			p81Delete(p, gtlPendantItem, 1)
		}
		if g.quest.GetStage(p) == gtlStageFound {
			g.quest.SetStage(p, gtlStageFreed)
		}
	case "i7lDh5":
		p81Move(p, gtlMouseEntryTile)
	case "kDhVWf":
		if g.quest.GetStage(p) == gtlStageCut {
			g.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- feather, tower, pendant ----

func (g *grimTales) takeFeather(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if !g.quest.IsStarted(p) || !g.hasBit(p, gtlBitGriffinAsleep) {
		g.rt.startTranscript(p, gtlGrimgnashNPC, "Grimgnash",
			"before-grim-tales-trying-to-take-from-the-pile-of-feathers", nil)
		return
	}
	if p81Has(p, gtlFeatherItem, 1) {
		if message := g.pageMessage("z2qI_4"); message != "" {
			p.SendMessage(message)
		}
		return
	}
	g.playVariant(p, gtlGrimgnashNPC, "obtaining-grimgnash-s-feather-taking-the-griffin-feather")
}

func (g *grimTales) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if event.NpcID == gtlGrimgnashNPC {
		event.Handled = true
		if !g.quest.IsStarted(p) {
			g.rt.startTranscript(p, gtlGrimgnashNPC, "Grimgnash",
				"before-grim-tales-using-an-item-on-grimgnash", event.Target)
			return
		}
		g.playVariant(p, gtlGrimgnashNPC, "obtaining-grimgnash-s-feather-using-any-item-on-grimgnash")
		return
	}
	if event.NpcID == gtlMiazrqaNPC {
		event.Handled = true
		g.playVariant(p, gtlMiazrqaNPC, "entering-the-tower-using-any-item-on-miazrqa")
	}
}

func (g *grimTales) talkIntoPipe(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	firstIntro := !g.hasBit(p, gtlBitRupertIntro)
	if firstIntro {
		g.setBit(p, gtlBitRupertIntro)
	}
	switch {
	case g.hasBit(p, gtlBitBeardDown):
		g.playVariant(p, gtlDrainPipeNPC,
			"entering-the-tower-speaking-to-rupert-through-the-drain-pipe-after-he-let-down-his-beard")
	case firstIntro:
		g.playVariant(p, gtlDrainPipeNPC, "entering-the-tower-speaking-to-rupert-through-the-pipe")
	default:
		g.playVariant(p, gtlDrainPipeNPC, "entering-the-tower-speaking-to-rupert-again")
	}
	g.setBit(p, gtlBitRupertSpoken)
}

func (g *grimTales) climbBeard(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if event.Location.Z >= 1 {
		g.playVariant(p, gtlRupertNPC, "entering-the-tower-climbing-down-rupert-s-beard")
		p81Move(p, game.Location{X: gtlBeardGroundTile.X, Y: gtlBeardGroundTile.Y - 1, Z: 0})
		return
	}
	if !g.hasBit(p, gtlBitBeardDown) {
		return
	}
	if p.Skills().CurrentLevel(game.SkillAgility) < 59 {
		p.SendMessage("You need an Agility level of 59 to climb up here.")
		return
	}
	g.playVariant(p, gtlRupertNPC, "entering-the-tower-climbing-up-rupert-s-beard")
	p81Move(p, gtlTowerTopTile)
}

func (g *grimTales) climbCrumblingWall(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillThieving) < 58 {
		g.playVariant(p, gtlMiazrqaNPC,
			"entering-the-tower-trying-to-climb-the-crumbled-wall-without-the-thieving-level")
		return
	}
	gtlStepThrough(p, event.Location)
}

func (g *grimTales) searchMusicStand(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if g.quest.GetStage(p) != gtlStagePendant || p81Has(p, gtlMusicSheetItem, 1) {
		p.SendMessage("You can't see anything of interest on the stand.")
		return
	}
	p81Give(p, gtlMusicSheetItem, 1)
}

func (g *grimTales) pressPianoNote(p *game.Player, note string) {
	progress := g.pianoProgress(p)
	if progress >= len(gtlPianoTune) || gtlPianoTune[progress] != note {
		p.SetAttribute(gtlPianoAttr, 0)
		g.syncQuestHelperState(p)
		return
	}
	if message := g.pageMessage(gtlPianoNoteMsgs[progress]); message != "" {
		p.SendMessage(message)
	}
	next := progress + 1
	if next >= len(gtlPianoTune) {
		p.SetAttribute(gtlPianoAttr, 0)
		g.setBit(p, gtlBitPianoOpen)
		if opened := g.pageMessage("j_cFAe"); opened != "" {
			p.SendMessage(opened)
		}
		return
	}
	p.SetAttribute(gtlPianoAttr, next)
	g.syncQuestHelperState(p)
}

func (g *grimTales) playPiano(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if g.quest.GetStage(p) != gtlStagePendant {
		p.SendMessage("You decide not to attract the attention of the witch by playing on the piano.")
		return
	}
	if g.hasBit(p, gtlBitPianoOpen) {
		return
	}
	p.SendInterface(gtlPianoInterface)
}

func (g *grimTales) handlePianoButton(event *plugins.InterfaceActionClickEvent) bool {
	note, ok := gtlPianoButtons[event.ButtonID]
	if !ok || event.Player == nil || event.Handled {
		return false
	}
	p := event.Player
	if g.quest.GetStage(p) != gtlStagePendant || g.hasBit(p, gtlBitPianoOpen) {
		return false
	}
	g.pressPianoNote(p, note)
	return true
}

func (g *grimTales) searchPiano(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if !g.hasBit(p, gtlBitPianoOpen) {
		return
	}
	if g.hasBit(p, gtlBitPianoSearched) {
		g.playVariant(p, gtlMiazrqaNPC, "looking-for-miazrqa-s-pendant-searching-the-piano-again")
		return
	}
	g.playVariant(p, gtlMiazrqaNPC, "looking-for-miazrqa-s-pendant-searching-the-piano")
}

func (g *grimTales) drinkShrinkPotion(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil {
		return false
	}
	if !gtlNearArea(p, 2895, 2915, 3455, 3480) && !gtlNearArea(p, 2890, 2940, 9855, 9885) {
		return false
	}
	if !p81Has(p, gtlShrinkItem, 1) {
		return true
	}
	p81Delete(p, gtlShrinkItem, 1)
	g.playVariant(p, gtlMiazrqaNPC, "looking-for-miazrqa-s-pendant-drinking-the-shrink-potion")
	return true
}

func (g *grimTales) mixShrinkPotion(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil {
		return
	}
	var other int
	if event.UsedItemID == gtlOglerootItem {
		other = event.UsedWithItemID
	} else if event.UsedWithItemID == gtlOglerootItem {
		other = event.UsedItemID
	} else {
		return
	}
	if !gtlTarrominUnf[other] {
		return
	}
	event.Handled = true
	if !p81Has(p, gtlOglerootItem, 1) || !p81Has(p, other, 1) {
		return
	}
	p81Delete(p, gtlOglerootItem, 1)
	p81Delete(p, other, 1)
	p81Give(p, gtlShrinkItem, 1)
	if message := g.pageMessage("d4Ft0u"); message != "" {
		p.SendMessage(message)
	}
}

func (g *grimTales) takePendant(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if g.quest.GetStage(p) != gtlStagePendant || p81Has(p, gtlPendantItem, 1) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space to take the pendant.")
		return
	}
	p81Give(p, gtlPendantItem, 1)
	g.quest.SetStage(p, gtlStageFound)
	g.playVariant(p, gtlMiazrqaNPC, "looking-for-miazrqa-s-pendant-taking-the-pendant")
}

// ---- beanstalk and Glod ----

func (g *grimTales) plantBeans(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gtlMagicBeans || event.ObjectID != gtlEarthMoundObj {
		return
	}
	if g.quest.GetStage(p) != gtlStageBeans || !p81Has(p, gtlSeedDibberItem, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, gtlMagicBeans, 1)
	g.playVariant(p, gtlSylasNPC, "the-final-battle-planting-the-bean-in-the-earth-mound")
	g.swapQuestObject(gtlEarthMoundObj, gtlBeanMoundObj, gtlEarthMoundTile)
	g.quest.SetStage(p, gtlStagePlanted)
}

func (g *grimTales) waterMound(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID == gtlBeanMoundObj {
		if g.quest.GetStage(p) != gtlStagePlanted || !g.useWateringCan(p) {
			return
		}
		event.Handled = true
		g.playVariant(p, gtlSylasNPC, "the-final-battle-watering-the-bean-mound")
		g.swapQuestObject(gtlBeanMoundObj, gtlBeanstalkObj, gtlEarthMoundTile)
		g.quest.SetStage(p, gtlStageGrown)
		g.ensureGlod(p)
		return
	}
	if event.ObjectID != gtlEarthMoundObj || !g.useWateringCan(p) {
		return
	}
	event.Handled = true
	g.playVariant(p, gtlSylasNPC, "the-final-battle-watering-the-mound-before-planting-the-bean")
}

func (g *grimTales) climbBeanstalk(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if g.quest.GetStage(p) < gtlStageGrown || g.quest.IsComplete(p) {
		return
	}
	if p.Skills().CurrentLevel(game.SkillAgility) < 59 {
		p.SendMessage("You need an Agility level of 59 to climb up here.")
		return
	}
	g.ensureGlod(p)
	p81Move(p, game.Location{X: gtlGlodTile.X, Y: gtlGlodTile.Y + 2, Z: gtlGlodTile.Z})
}

func (g *grimTales) shrinkBeanstalk(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gtlShrinkItem || event.ObjectID != gtlBeanstalkObj {
		return
	}
	if g.quest.GetStage(p) != gtlStageGiven {
		return
	}
	event.Handled = true
	p81Delete(p, gtlShrinkItem, 1)
	g.playVariant(p, gtlSylasNPC, "finishing-the-quest-shrinking-the-beanstalk")
	g.swapQuestObject(gtlBeanstalkObj, gtlShrunkStalkObj, gtlEarthMoundTile)
	g.quest.SetStage(p, gtlStageShrunk)
}

func (g *grimTales) chopBeanstalk(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if g.quest.GetStage(p) < gtlStageGiven {
		return
	}
	if g.quest.GetStage(p) < gtlStageShrunk {
		g.playVariant(p, gtlSylasNPC, "finishing-the-quest-chopping-the-beanstalk-without-shrinking-it")
		return
	}
	if !gtlHasAxe(p) {
		g.playVariant(p, gtlSylasNPC, "finishing-the-quest-trying-to-chop-down-the-stalk-without-an-axe")
		return
	}
	g.playVariant(p, gtlSylasNPC, "finishing-the-quest-chopping-down-the-beanstalk")
	g.swapQuestObject(gtlShrunkStalkObj, gtlBeanstumpObj, gtlEarthMoundTile)
	g.quest.SetStage(p, gtlStageCut)
}

func (g *grimTales) handleItemOnBeanstalk(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != gtlBeanstalkObj && event.ObjectID != gtlShrunkStalkObj &&
		event.ObjectID != gtlBeanstumpObj {
		return
	}
	if event.ItemID == gtlShrinkItem {
		g.shrinkBeanstalk(event)
		return
	}
	if gtlAxeItems[event.ItemID] {
		event.Handled = true
		if event.ObjectID == gtlBeanstumpObj || g.quest.GetStage(p) >= gtlStageCut {
			g.playVariant(p, gtlSylasNPC, "finishing-the-quest-using-axe-on-the-stalk-after-it-s-chopped")
			return
		}
		g.chopBeanstalk(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: event.ObjectID, Location: event.Location,
		})
		return
	}
	event.Handled = true
	g.playVariant(p, gtlSylasNPC, "finishing-the-quest-using-any-item-besides-axe-on-the-stalk")
}

func (g *grimTales) handleNpcDeath(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	if event.NpcID != gtlGlodNPC || killer == nil || event.NPC == nil {
		return
	}
	if g.glodByPlayer[killer] != event.NPC {
		return
	}
	delete(g.glodByPlayer, killer)
	if manager := g.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, killer.Username, event.NPC.Location(),
			gtlGoldenGoblin, 1, nil, false, -1, false, nil))
	}
	if g.quest.GetStage(killer) == gtlStageGrown {
		g.quest.SetStage(killer, gtlStageGoblin)
	}
}

// ---- objects ----

func (g *grimTales) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	switch {
	case event.ObjectID == gtlFeathersObj:
		g.takeFeather(event)
	case event.ObjectID == gtlTowerDoorObj:
		if g.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		g.playVariant(p, gtlMiazrqaNPC, "entering-the-tower-attempting-to-enter-the-tower-door")
	case gtlCrumblingWalls[event.ObjectID]:
		g.climbCrumblingWall(event)
	case event.ObjectID == gtlDrainPipeObj:
		if event.ClickType == 3 {
			if g.hasBit(p, gtlBitBeardDown) {
				g.climbBeard(event)
			}
			return
		}
		g.talkIntoPipe(event)
	case event.ObjectID == gtlBeardObj:
		g.climbBeard(event)
	case event.ObjectID == gtlTrapdoorObj:
		event.Handled = true
		g.playVariant(p, gtlRupertNPC, "entering-the-tower-attempting-to-leave-the-tower-through-the-trapdoor")
	case event.ObjectID == gtlSignpostObj && event.ClickType == 1:
		dx := event.Location.X - gtlEarthMoundTile.X
		dy := event.Location.Y - gtlEarthMoundTile.Y
		if dx < -2 || dx > 2 || dy < -2 || dy > 2 {
			return
		}
		event.Handled = true
		g.playVariant(p, gtlSylasNPC, "the-final-battle-reading-the-signpost-next-to-the-earth-mound")
	case (event.ObjectID == gtlPianoObj || event.ObjectID == gtlPianoOpenObj ||
		(event.Definition != nil && (event.Definition.ID() == gtlPianoObj ||
			event.Definition.ID() == gtlPianoOpenObj))) && event.Location == gtlPianoTile:
		if event.ClickType == 3 {
			g.searchPiano(event)
		} else {
			g.playPiano(event)
		}
	case (event.ObjectID == gtlMusicStandObj ||
		(event.Definition != nil && event.Definition.ID() == gtlMusicStandObj)) &&
		event.Location == gtlMusicStandTile:
		g.searchMusicStand(event)
	case event.ObjectID == gtlBeanstalkObj && event.ClickType == 1:
		g.climbBeanstalk(event)
	case event.ObjectID == gtlCloudStalkObj:
		event.Handled = true
		p81Move(p, game.Location{X: gtlEarthMoundTile.X + 1, Y: gtlEarthMoundTile.Y + 3, Z: 0})
	case event.ObjectID == gtlBeanstalkObj || event.ObjectID == gtlShrunkStalkObj:
		g.chopBeanstalk(event)
	case event.ObjectID == gtlPendantObj:
		g.takePendant(event)
	case event.ObjectID == gtlMouseHoleObj || event.ObjectID == gtlGrateObj:
		event.Handled = true
		p81Move(p, gtlCellarTile)
	case event.ObjectID == gtlNailsUpObj || event.ObjectID == gtlNailsDownObj:
		event.Handled = true
		delta := -1
		if event.ObjectID == gtlNailsUpObj {
			delta = 1
		}
		p81Move(p, game.Location{
			X: event.Location.X, Y: event.Location.Y, Z: event.Location.Z + delta,
		})
	case event.ObjectID == gtlWitchDoorObj:
		if !g.quest.IsStarted(p) || g.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		if !p81Has(p, gtlDoorKeyItem, 1) {
			p.SendMessage("This door appears to be securely locked.")
			return
		}
		gtlStepThrough(p, event.Location)
	}
}

func (g *grimTales) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event.Player == nil {
		return
	}
	if _, isCan := gtlWateringDoses[event.ItemID]; isCan &&
		(event.ObjectID == gtlEarthMoundObj || event.ObjectID == gtlBeanMoundObj) {
		g.waterMound(event)
		return
	}
	if event.ItemID == gtlMagicBeans {
		g.plantBeans(event)
		return
	}
	g.handleItemOnBeanstalk(event)
}

// ---- journal, reward, lifecycle ----

func (g *grimTales) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= gtlStageComplete:
		return []string{
			"<str>I collected a griffin feather and Rupert the Beard's helmet for Sylas.</str>",
			"<str>I found Miazrqa's pendant and freed Rupert from the tower.</str>",
			"<str>I grew a beanstalk, defeated the cloud giant Glod and took the</str>",
			"<str>golden goblin, then chopped the beanstalk down.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage == 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Sylas</col> in <col=800000>Taverley</col>.",
			"",
			"I must have completed <col=800000>Witch's House</col>, and have",
			"<col=800000>45 Farming</col>, <col=800000>52 Herblore</col>, <col=800000>58 Thieving</col>,",
			"<col=800000>59 Agility</col> and <col=800000>71 Woodcutting</col>.",
		}
	case stage == gtlStageStarted:
		return []string{
			"<str>I agreed to find two rare items for Sylas the collector:</str>",
			"<str>a feather from the griffin Grimgnash, and Rupert the Beard's helmet.</str>",
			"",
			"Grimgnash lairs on <col=800000>White Wolf Mountain</col>.",
		}
	}
	lines := []string{"<str>I gave Sylas Grimgnash's feather.</str>"}
	switch stage {
	case gtlStageFeather:
		return append(lines, "",
			"I still need <col=800000>Rupert the Beard's helmet</col> from the tower",
			"south of the <col=800000>Mind Altar</col>.")
	case gtlStageRupertMet:
		return append(lines,
			"<str>I met Rupert the Beard in the tower and agreed to help him.</str>",
			"",
			"I should speak to <col=800000>Princess Miazrqa</col> north of the tower.")
	case gtlStagePendant:
		return append(lines,
			"<str>Miazrqa will free Rupert if I find her pendant,</str>",
			"<str>lost in her cousin's house in Taverley.</str>",
			"",
			"I should search the <col=800000>witch's house</col> for the pendant.")
	case gtlStageFound:
		return append(lines,
			"<str>I found Miazrqa's pendant in the mouse hole.</str>",
			"",
			"I should return it to <col=800000>Princess Miazrqa</col>.")
	}
	lines = append(lines, "<str>Miazrqa freed Rupert and I have his helmet.</str>")
	if stage == gtlStageFreed {
		return append(lines, "", "I should take <col=800000>Rupert's helmet</col> back to Sylas.")
	}
	lines = append(lines,
		"<str>Sylas gave me magic beans to plant on the earth mound</str>",
		"<str>south-east of Taverley.</str>")
	if stage == gtlStageBeans {
		return append(lines, "", "I need a <col=800000>seed dibber</col> and a <col=800000>watering can</col>.")
	}
	if stage == gtlStagePlanted {
		return append(lines, "", "<str>I planted the beans; they need watering.</str>")
	}
	lines = append(lines, "<str>The beanstalk grew!</str>")
	if stage == gtlStageGrown {
		return append(lines, "", "I should climb the <col=800000>beanstalk</col> and find the golden goblin.")
	}
	lines = append(lines, "<str>I defeated Glod and have the golden goblin.</str>")
	if stage == gtlStageGoblin {
		return append(lines, "", "I should take it to <col=800000>Sylas</col>.")
	}
	lines = append(lines, "<str>Sylas took the golden goblin and wants the beanstalk cut down.</str>")
	if stage <= gtlStageShrunk {
		return append(lines, "",
			"I need to shrink the <col=800000>beanstalk</col> with a shrinking potion,",
			"then chop it with an <col=800000>axe</col>.")
	}
	return append(lines, "", "<str>I chopped down the beanstalk.</str>", "",
		"I should speak to <col=800000>Sylas</col>.")
}

func (g *grimTales) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillWoodcutting, 60000)
	p.Skills().AddExperiences(game.SkillAgility, 25000)
	p.Skills().AddExperiences(game.SkillThieving, 25000)
	p.Skills().AddExperiences(game.SkillHerblore, 15000)
	p.Skills().AddExperiences(game.SkillFarming, 10000)
	p.Skills().AddExperiences(game.SkillHitpoints, 5000)
}

func (g *grimTales) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	g.installWorld()
	g.syncNpcs(p)
	g.syncQuestHelperState(p)
	g.rt.refreshQuestList(p, false)
}

func (g *grimTales) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player != nil {
		g.removeGlod(event.Player)
	}
}

func registerGrimTales(rt *runtime, api *plugins.Api) *grimTales {
	g := &grimTales{
		rt: rt, api: api,
		glodByPlayer: map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(gtlBitsAttr)
	api.PersistAttribute(gtlHelmetGivenAttr, 0)
	api.PersistAttribute(gtlPianoAttr, 0)

	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "grim_tales",
		Name:            gtlPage,
		VarpID:          gtlVarp,
		HasVarp:         true,
		VarbitID:        gtlVarbit,
		HasVarbit:       true,
		VarbitValue:     g.wireValue,
		StartedValue:    intPtr(gtlStageStarted),
		CompletionValue: intPtr(gtlStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillWoodcutting, Amount: 60000, Label: "Woodcutting"},
			{SkillID: game.SkillAgility, Amount: 25000, Label: "Agility"},
			{SkillID: game.SkillThieving, Amount: 25000, Label: "Thieving"},
			{SkillID: game.SkillHerblore, Amount: 15000, Label: "Herblore"},
			{SkillID: game.SkillFarming, Amount: 10000, Label: "Farming"},
			{SkillID: game.SkillHitpoints, Amount: 5000, Label: "Hitpoints"},
		},
		RewardItemID:    intPtr(gtlDwarvenHelmet),
		RewardItemLabel: "Dwarven helmet",
		OtherRewards:    []string{"Glod is now available in the Nightmare Zone."},
		BuildJournal:    g.buildJournal,
		OnReward:        g.grantReward,
	})

	api.OnServerStartup(g.handleStartup)
	api.OnCustomEvent("quest:stage-changed", g.handleStageChanged)
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(g.handleLogout)
	pianoButtons := make([]int, 0, len(gtlPianoButtons))
	for buttonID := range gtlPianoButtons {
		pianoButtons = append(pianoButtons, buttonID)
	}
	api.OnInterfaceActionButton(pianoButtons, g.handlePianoButton)
	api.OnNpcInteraction("Grimgnash", map[string]plugins.NpcInteractionHandler{
		"Talk-To": g.talkToGrimgnash,
	})
	api.OnNpcInteraction("Miazrqa", map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.talkToMiazrqa,
	})
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", g.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", g.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnItemOnNpc(g.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(g.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(g.mixShrinkPotion, nil)
	api.OnItemActionNamed("Shrink-me-quick", map[string]plugins.ItemActionHandler{
		"Drink": g.drinkShrinkPotion,
	}, nil)
	api.OnObjectInteraction(g.handleObjectInteraction)
	api.OnNpcDeath(g.handleNpcDeath)
	return g
}
