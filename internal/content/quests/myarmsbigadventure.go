package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// My Arm's Big Adventure (members), ported from
// MyArmsBigAdventure.Quest.js (1,287 lines).
//
// The words come from the "My Arm's Big Adventure"
// transcript page; this file supplies the variant
// selection for Burntmeat, My Arm and Murcaily, the prose
// conditions, the goutweedy-lump pot, the fertiliser patch
// prep, the Karamja tubers, the tool hand-ins, the
// Baby/Giant Roc fight and the completion.
//
// Stages (varbit 2790 "myarm", varp 905 "myarm_quest"):
// the values are the canonical OSRS ones (RuneLite
// QuestHelper's step map, which the cache's NPC 743
// transform confirms - it renders My Arm at
// 20/30/40/50/60/70 and hides in between): 40 started, 60
// fetch lump, 70 return lump, 80 roof talk (manual), 90
// read manual, 100 talk after reading, 110 treat patch,
// 120-140 talk after treating, 150/160 Barnaby/boat, 170
// My Arm at Tai Bwo Wannai, 180-200 Murcaily, 210 back at
// the roof, 220/230 prepare, 240 plant, 250 Baby Roc, 260
// Giant Roc, 270 spade, 280 harvested, 290/300 Burntmeat,
// 310 final talk, 320 complete. Sibling varbits (same
// varp) are mirrored from persisted attributes: 2791 dung
// count, 2792 supercompost count, 2793 ship chat, 2794
// tubers given, 2795 rake joke, 2796 dwarf joke, 2797
// first Giant Roc, 2798 plant cure, 2799 fake patch (6
// raked, 7 compost, 8 tubers, 9 planted).
//
// Requirements (wiki): Eadgar's Ruse, Troll Stronghold
// (both implied by the former) and Jungle Potion complete,
// 29 Farming (boostable), 10 Woodcutting, and 60% Tai Bwo
// Wannai favour. The favour is the cleanup minigame's
// (asked through "tai-bwo-wannai-cleanup:favour" /
// ":spend-favour" / ":add-favour" map payloads); Murcaily
// takes the 60% for the tubers, matching the wiki. Favour
// this quest granted itself before the minigame existed
// is handed over to it at login. The Feud is also
// required by the wiki but has no plugin, so it is not
// gated (upstream's meetsRequirements still asks the
// registry, which reads false for the unregistered key
// only when a stub is absent in Go — see the note on
// meetsRequirements below).
//
// Rewards per the wiki: 1 Quest point, 10,000 Herblore
// XP, 5,000 Farming XP, 315 Farming XP at the harvest, 29
// burnt meat, the disease-free Troll Stronghold herb
// patch and the rocks shortcut (the shortcut already
// gates on quest key "my_arms_big_adventure").
//
// Gaps/approximations (upstream's own, kept, plus Go
// limits named last): no cutscene actors (Adventurer,
// Drunken Dwarf, unnamed troll child, Qutiedoll,
// Jagbakoba, the broodoo victim) are spawned - their
// lines play as typed transcript lines; the wiki's
// separate Captain Barnaby step is folded into My Arm's
// post-treating variant, which already contains the
// dock/ship scene, and the player is dropped at Brimhaven
// when it ends; the Roc fight has no instance (owner-only
// spawns on the roof); the rake always breaks once on the
// first hand-in (the real break is random); the quest
// patch is permanently disease-free in the farming model
// regardless of quest state; the post-quest My Arm
// repeats his final conversation (no post-quest variant
// in the dump); "attempting to pick the goutweed" and the
// banknote hand-in are covered only where the transcript
// provides a variant. Go limits: no Tai Bwo Wannai
// Cleanup producer answers the favour events yet, so
// favour reads 0 and Murcaily's tubers fail closed until
// that plugin lands (upstream without its cleanup plugin
// behaves the same); no item-definition seam reaches this
// package, so a noted item used on My Arm plays the
// irrelevant-item variant instead of the banknotes one;
// the boat trip rides game.Teleport (normal type) rather
// than upstream's TeleportHandler call, with the same
// two-tick delay and Brimhaven dock destination.

const (
	mabaPage      = "My Arm's Big Adventure"
	mabaStartHook = "quest:my-arm-s-big-adventure:start"

	mabaBurntmeatNPC  = 4157
	mabaMyArmSpawn    = 8411 // has Talk-to
	mabaMurcailySpawn = 6430 // has Talk-to
	mabaBabyRocNPC    = 762
	mabaGiantRocNPC   = 763

	mabaCookingPotObj = 3662  // Death Plateau
	mabaRoofPatchObj  = 18816 // farming-data id, varbit 4771; no generated identifier

	mabaBucket        = 1925
	mabaGoutweedyLump = 9901
	mabaFarmingManual = 9903
	mabaGoutTuber     = 6311
	mabaHardyTuber    = 4001
	mabaHardyTubers   = 9902
	mabaUgthankiDung  = 4601
	mabaSupercompost  = 6034
	mabaUltracompost  = 21483
	mabaCompost       = 6032
	mabaRake          = 5341
	mabaRakeHead      = 5348
	mabaRakeHandle    = 5347
	mabaSeedDibber    = 5343
	mabaSpade         = 952
	mabaPlantCure     = 6036
	mabaCamulet       = 6707
	mabaBurntMeat     = 2146
	mabaClimbingBoots = 3105

	mabaVarp            = 905
	mabaVarbitStage     = 2790
	mabaVarbitDung      = 2791
	mabaVarbitCompost   = 2792
	mabaVarbitShip      = 2793
	mabaVarbitTubers    = 2794
	mabaVarbitRake      = 2795
	mabaVarbitDwarf     = 2796
	mabaVarbitFirstRoc  = 2797
	mabaVarbitPlantCure = 2798
	mabaVarbitFakePatch = 2799

	mabaStageStarted    = 40
	mabaStageFetchLump  = 60
	mabaStageLumpGot    = 70
	mabaStageLumpGiven  = 80
	mabaStageManual     = 90
	mabaStageManualRead = 100
	mabaStagePatch      = 110
	mabaStageTreated    = 120
	mabaStageKaramja    = 170
	mabaStageMyArmTai   = 180
	mabaStageTubers     = 210
	mabaStageTools      = 240
	mabaStagePlanted    = 250
	mabaStageGiantRoc   = 260
	mabaStageSpade      = 270
	mabaStageHarvested  = 280
	mabaStageRewarded   = 310
	mabaStageComplete   = 320

	mabaPatchRaked   = 6
	mabaPatchCompost = 7
	mabaPatchTubers  = 8
	mabaPatchPlanted = 9

	mabaDungRequired    = 3
	mabaCompostRequired = 7
	mabaFavourRequired  = 60
	mabaBurntMeatReward = 29
	mabaHarvestXP       = 315 // 45 x 7 while My Arm harvests
	mabaHerbloreXP      = 10000
	mabaFarmingXP       = 5000
	mabaFarmingReq      = 29
	mabaWoodcuttingReq  = 10

	mabaToolRake   = 1 << 0
	mabaToolDibber = 1 << 1
	mabaToolSpade  = 1 << 2

	mabaTripEndLine    = "Oh, he's gone. I hope he knows the way to Tai Bwo Wannai Village."
	mabaBabyAliveLine  = "You're worried about that?"
	mabaGiantAliveLine = "Dat birdie behind you."
	mabaRakeReattach   = "You reattach the rake head to the handle."
	mabaManualReadMsg  = "The farming manual says to mix three buckets of camel dung and seven buckets of supercompost into the soil."
	mabaRakeBreakMsg   = "My Arm breaks the rake! The head lands on the ground."
	mabaRakeDoneMsg    = "My Arm rakes the weeds from the patch."
	mabaCompostMsg     = "My Arm mixes the supercompost into the soil."

	mabaDungAttr      = "my-arms-big-adventure:dung"
	mabaCompostAttr   = "my-arms-big-adventure:supercompost"
	mabaManualAttr    = "my-arms-big-adventure:manual-read"
	mabaTubersAttr    = "my-arms-big-adventure:tubers-given"
	mabaRakeJokeAttr  = "my-arms-big-adventure:rake-joke"
	mabaDwarfJokeAttr = "my-arms-big-adventure:dwarf-joke"
	mabaFirstRocAttr  = "my-arms-big-adventure:first-giant-roc"
	mabaPlantCureAttr = "my-arms-big-adventure:plant-cure"
	mabaFakePatchAttr = "my-arms-big-adventure:fake-patch"
	mabaFavourAttr    = "my-arms-big-adventure:tai-bwo-favour"
	mabaBabyDeadAttr  = "my-arms-big-adventure:baby-roc-dead"
	mabaGiantDeadAttr = "my-arms-big-adventure:giant-roc-dead"
	mabaToolsAttr     = "my-arms-big-adventure:tools-given"
)

var (
	// All My Arm cache variants: the kitchen NPC transforms
	// into 741/742/750/751/752, quest spawns use 8411.
	mabaMyArmIDs = map[int]bool{
		741: true, 742: true, 750: true, 751: true, 752: true, 8411: true,
	}
	mabaMurcailyIDs = map[int]bool{755: true, 6430: true, 6431: true}

	mabaMyArmRoofTile = game.Location{X: 2834, Y: 3695, Z: 0}
	mabaMyArmTaiTile  = game.Location{X: 2781, Y: 3123, Z: 0}
	mabaMurcailyTile  = game.Location{X: 2815, Y: 3083, Z: 0}
	mabaBabyRocTile   = game.Location{X: 2834, Y: 3692, Z: 0}
	mabaGiantRocTile  = game.Location{X: 2828, Y: 3690, Z: 0}
	mabaRakeHeadTile  = game.Location{X: 2837, Y: 3694, Z: 0}
	mabaBrimhavenDock = game.Location{X: 2768, Y: 3227, Z: 0}
	mabaRoofZone      = &plugins.Zone{MinX: 2822, MaxX: 2838, MinY: 3665, MaxY: 3701, Levels: []int{0}}
	mabaVillageZone   = &plugins.Zone{MinX: 2755, MaxX: 2825, MinY: 3045, MaxY: 3145, Levels: []int{0}}
	mabaPlayerNameRe  = regexp.MustCompile(`(?i)\[player name\]|<player name>`)
	mabaHouseNames    = map[int]string{
		1: "Rimmington", 2: "Taverley", 3: "Pollnivneach", 8: "Hosidius",
		4: "Rellekka", 13: "Aldarin", 5: "Brimhaven", 6: "Yanille",
		9: "Prifddinas",
	}
)

type myArmsBigAdventure struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// Owner-only quest NPCs by key ("my-arm-roof",
	// "my-arm-tai", "murcaily", "baby-roc", "giant-roc").
	tracked map[*game.Player]map[string]*game.NPC
}

func mabaHeld(p *game.Player, itemID, amount int) bool {
	return p81Has(p, itemID, amount)
}

// give adds amount only when the player does not already
// hold the item (upstream give()).
func mabaGive(p *game.Player, itemID, amount int) {
	if !mabaHeld(p, itemID, 1) {
		p81Give(p, itemID, amount)
	}
}

func mabaFlag(p *game.Player, key string) bool {
	return p != nil && p.GetAttribute(key) == true
}

func (m *myArmsBigAdventure) advanceTo(p *game.Player, stage int) {
	if m.quest.GetStage(p) < stage {
		m.quest.SetStage(p, stage)
	}
	m.syncNpcs(p)
}

func (m *myArmsBigAdventure) play(p *game.Player, variant string) {
	m.rt.startTranscript(p, mabaMyArmSpawn, mabaPage, variant, nil)
}

// fromLine narrows a variant to the tail that starts at a
// known line.
func mabaFromLine(text string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for i, step := range steps {
			if step.Text == text {
				return steps[i:]
			}
		}
		return steps
	}
}

func mabaIsRoofPatch(objectID int, location game.Location) bool {
	if objectID == mabaRoofPatchObj {
		return true
	}
	return location.Z == 0 &&
		location.X >= 2826 && location.X <= 2827 &&
		location.Y >= 3694 && location.Y <= 3695
}

func mabaWearingCamulet(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.AmuletSlot).ID() == mabaCamulet
}

func mabaHasClimbingBoots(p *game.Player) bool {
	if mabaHeld(p, mabaClimbingBoots, 1) {
		return true
	}
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		if p.Equipment().ItemAt(slot).ID() == mabaClimbingBoots {
			return true
		}
	}
	return false
}

func mabaBankAmount(p *game.Player, itemID int) int {
	if p == nil {
		return 0
	}
	total := 0
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			total += bank.GetAmount(itemID)
		}
	}
	return total
}

func (m *myArmsBigAdventure) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(m.rt, p, key)
}

// Wiki requirements: Eadgar's Ruse, The Feud, Jungle
// Potion, 29 Farming and 10 Woodcutting. The Feud has no
// plugin (upstream header), so its registry read is
// skipped when the key is unregistered rather than
// failing the start closed forever; a registered Feud
// (or a test stub) is honoured.
func (m *myArmsBigAdventure) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	if skills.CurrentLevel(game.SkillFarming) < mabaFarmingReq {
		return false
	}
	if skills.MaxLevel(game.SkillWoodcutting) < mabaWoodcuttingReq {
		return false
	}
	if !m.questComplete(p, "eadgars_ruse") || !m.questComplete(p, "jungle_potion") {
		return false
	}
	if m.rt.questByKey("the_feud") != nil && !m.questComplete(p, "the_feud") {
		return false
	}
	return true
}

// ---- persisted sub-state, mirrored to sibling varbits ----

func (m *myArmsBigAdventure) sendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (m *myArmsBigAdventure) dungCount(p *game.Player) int {
	return p81Attr(p, mabaDungAttr)
}
func (m *myArmsBigAdventure) setDungCount(p *game.Player, value int) {
	p.SetAttribute(mabaDungAttr, value)
	m.sendVarbit(p, mabaVarbitDung, value)
}
func (m *myArmsBigAdventure) compostCount(p *game.Player) int {
	return p81Attr(p, mabaCompostAttr)
}
func (m *myArmsBigAdventure) setCompostCount(p *game.Player, value int) {
	p.SetAttribute(mabaCompostAttr, value)
	m.sendVarbit(p, mabaVarbitCompost, value)
}
func (m *myArmsBigAdventure) manualRead(p *game.Player) bool {
	return mabaFlag(p, mabaManualAttr)
}
func (m *myArmsBigAdventure) setManualRead(p *game.Player, value bool) {
	p.SetAttribute(mabaManualAttr, value)
}
func (m *myArmsBigAdventure) tubersGiven(p *game.Player) bool {
	return mabaFlag(p, mabaTubersAttr)
}
func (m *myArmsBigAdventure) setTubersGiven(p *game.Player, value bool) {
	p.SetAttribute(mabaTubersAttr, value)
	m.sendVarbit(p, mabaVarbitTubers, mabaBoolInt(value))
}
func (m *myArmsBigAdventure) rakeJoke(p *game.Player) bool {
	return mabaFlag(p, mabaRakeJokeAttr)
}
func (m *myArmsBigAdventure) setRakeJoke(p *game.Player, value bool) {
	p.SetAttribute(mabaRakeJokeAttr, value)
	m.sendVarbit(p, mabaVarbitRake, mabaBoolInt(value))
}
func (m *myArmsBigAdventure) setDwarfJoke(p *game.Player, value bool) {
	p.SetAttribute(mabaDwarfJokeAttr, value)
	m.sendVarbit(p, mabaVarbitDwarf, mabaBoolInt(value))
}
func (m *myArmsBigAdventure) setFirstGiantRoc(p *game.Player, value bool) {
	p.SetAttribute(mabaFirstRocAttr, value)
	m.sendVarbit(p, mabaVarbitFirstRoc, mabaBoolInt(value))
}
func (m *myArmsBigAdventure) setPlantCureGiven(p *game.Player, value bool) {
	p.SetAttribute(mabaPlantCureAttr, value)
	m.sendVarbit(p, mabaVarbitPlantCure, mabaBoolInt(value))
}
func (m *myArmsBigAdventure) fakePatch(p *game.Player) int {
	return p81Attr(p, mabaFakePatchAttr)
}
func (m *myArmsBigAdventure) setFakePatch(p *game.Player, value int) {
	p.SetAttribute(mabaFakePatchAttr, value)
	m.sendVarbit(p, mabaVarbitFakePatch, value)
}
func (m *myArmsBigAdventure) babyRocDead(p *game.Player) bool {
	return mabaFlag(p, mabaBabyDeadAttr)
}
func (m *myArmsBigAdventure) giantRocDead(p *game.Player) bool {
	return mabaFlag(p, mabaGiantDeadAttr)
}
func (m *myArmsBigAdventure) addTool(p *game.Player, tool int) {
	p.SetAttribute(mabaToolsAttr, p81Attr(p, mabaToolsAttr)|tool)
}

func mabaBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// The Tai Bwo Wannai Cleanup favour percentage (0
// without that plugin).
func (m *myArmsBigAdventure) favour(p *game.Player) int {
	request := map[string]any{"player": p, "percentage": 0}
	m.api.EmitCustomEvent("tai-bwo-wannai-cleanup:favour", request)
	return attrInt(request["percentage"])
}

// Favour granted here before the cleanup was implemented
// goes to the cleanup once.
func (m *myArmsBigAdventure) handOverFavour(p *game.Player) {
	granted := p81Attr(p, mabaFavourAttr)
	if granted <= 0 {
		return
	}
	request := map[string]any{"player": p, "percentage": granted, "handled": false}
	m.api.EmitCustomEvent("tai-bwo-wannai-cleanup:add-favour", request)
	if request["handled"] == true {
		p.SetAttribute(mabaFavourAttr, 0)
	}
}

func (m *myArmsBigAdventure) hasFavour(p *game.Player) bool {
	return m.favour(p) >= mabaFavourRequired
}

func (m *myArmsBigAdventure) maybeFinishPatch(p *game.Player) {
	if m.dungCount(p) >= mabaDungRequired && m.compostCount(p) >= mabaCompostRequired {
		m.advanceTo(p, mabaStageTreated)
	}
}

// Clears the quest's sub-state so a reset quest can be
// run again.
func (m *myArmsBigAdventure) resetRunState(p *game.Player) {
	m.setDungCount(p, 0)
	m.setCompostCount(p, 0)
	m.setManualRead(p, false)
	m.setTubersGiven(p, false)
	m.setRakeJoke(p, false)
	m.setDwarfJoke(p, false)
	m.setFirstGiantRoc(p, false)
	m.setPlantCureGiven(p, false)
	m.setFakePatch(p, 0)
	p.SetAttribute(mabaBabyDeadAttr, false)
	p.SetAttribute(mabaGiantDeadAttr, false)
	p.SetAttribute(mabaToolsAttr, 0)
}

func (m *myArmsBigAdventure) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(mabaVarbitDung, m.dungCount(p))
	sender.SendVarbit(mabaVarbitCompost, m.compostCount(p))
	sender.SendVarbit(mabaVarbitTubers, mabaBoolInt(m.tubersGiven(p)))
	sender.SendVarbit(mabaVarbitRake, mabaBoolInt(m.rakeJoke(p)))
	sender.SendVarbit(mabaVarbitDwarf, mabaBoolInt(mabaFlag(p, mabaDwarfJokeAttr)))
	sender.SendVarbit(mabaVarbitFirstRoc, mabaBoolInt(mabaFlag(p, mabaFirstRocAttr)))
	sender.SendVarbit(mabaVarbitPlantCure, mabaBoolInt(mabaFlag(p, mabaPlantCureAttr)))
	sender.SendVarbit(mabaVarbitFakePatch, m.fakePatch(p))
	sender.SendVarbit(mabaVarbitShip, 0)
}

// ---- variant selection ----

// Which transcript variant each stage hands Murcaily (My
// Arm and Burntmeat are owned by name hooks).
func (m *myArmsBigAdventure) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if mabaMurcailyIDs[ctx.NpcID] {
		if variant := m.selectMurcailyVariant(ctx.Player); variant != "" {
			return p81Variant(mabaPage, variant)
		}
		return nil
	}
	// The Talk-to hooks own these NPCs; answering here too
	// keeps the selector complete for the id-indexed ids
	// (and the shared transcript resolver).
	if mabaMyArmIDs[ctx.NpcID] {
		if variant, _ := m.selectMyArmVariant(ctx.Player); variant != "" {
			return p81Variant(mabaPage, variant)
		}
	}
	return nil
}

// Burntmeat is shared with Eadgar's Ruse, whose variant
// selector has already answered by the time the id-index
// runs. Talk-to is owned here instead, and only once
// Eadgar's Ruse is complete (or this quest has started)
// so the Eadgar's Ruse conversations are never stolen.
func (m *myArmsBigAdventure) talkToBurntmeat(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if m.quest.GetStage(p) < mabaStageStarted && !m.questComplete(p, "eadgars_ruse") {
		return false
	}
	if !m.rt.startTranscript(p, event.NpcID, mabaPage, m.selectBurntmeatVariant(p), event.NPC) {
		return false
	}
	event.Handled = true
	return true
}

func (m *myArmsBigAdventure) selectBurntmeatVariant(p *game.Player) string {
	stage := m.quest.GetStage(p)
	switch {
	case stage >= mabaStageRewarded:
		return "the-rocs-talking-to-burntmeat-again"
	case stage >= mabaStageHarvested:
		return "the-rocs-talking-to-burntmeat"
	case stage >= mabaStageLumpGiven:
		return "starting-off-talking-to-burntmeat-after-my-arm-eats-the-goutweedy-lump"
	case stage >= mabaStageLumpGot:
		return "starting-off-talking-to-burntmeat-after-obtaining-the-goutweedy-lump"
	case stage >= mabaStageFetchLump:
		return "starting-off-talking-to-burntmeat-after-talking-to-my-arm"
	case stage >= mabaStageStarted:
		return "starting-off-talking-to-burntmeat-after-agreeing-to-help-my-arm"
	case m.meetsRequirements(p):
		return "starting-off-talking-to-burntmeat"
	default:
		return "starting-off-talking-to-burntmeat-without-meeting-the-requirements"
	}
}

func (m *myArmsBigAdventure) selectMurcailyVariant(p *game.Player) string {
	stage := m.quest.GetStage(p)
	if stage >= mabaStageMyArmTai && stage < mabaStageTubers {
		return "karamja-talking-to-murcaily-after-talking-to-my-arm"
	}
	if stage >= mabaStageKaramja && stage < mabaStageMyArmTai {
		return "karamja-talking-to-murcaily-before-talking-to-my-arm"
	}
	return ""
}

// My Arm's Talk-to is owned by this plugin (he is not
// indexed under the kitchen spawn id and is spawned by
// the quest on the roof), so the choice carries the
// select narrowing the wiki tail replays need.
func (m *myArmsBigAdventure) selectMyArmVariant(p *game.Player) (string, func([]definition.DialogueStep) []definition.DialogueStep) {
	stage := m.quest.GetStage(p)
	switch {
	case stage < mabaStageStarted:
		return "", nil
	case stage >= mabaStageRewarded:
		return "the-rocs-talking-to-my-arm-after-talking-to-burntmeat", nil
	case stage >= mabaStageHarvested:
		return "the-rocs-talking-to-my-arm-again-before-talking-to-burntmeat", nil
	case stage >= mabaStageSpade:
		return "the-rocs-talking-to-my-arm-after-defeating-the-giant-roc", nil
	case stage >= mabaStageGiantRoc:
		if !m.giantRocDead(p) {
			return "the-rocs-after-killing-the-baby-roc", mabaFromLine(mabaGiantAliveLine)
		}
		m.advanceTo(p, mabaStageSpade)
		return "the-rocs-talking-to-my-arm-after-defeating-the-giant-roc", nil
	case stage >= mabaStagePlanted:
		if !m.babyRocDead(p) {
			return "the-rocs-after-my-arm-plants-the-gout-tubers", mabaFromLine(mabaBabyAliveLine)
		}
		return "the-rocs-after-killing-the-baby-roc", nil
	case stage >= mabaStageTools:
		if m.fakePatch(p) < mabaPatchRaked {
			return "the-rocs-giving-my-arm-farming-items-talking-to-my-arm-before-weeding", nil
		}
		return "the-rocs-giving-my-arm-farming-items-talking-to-my-arm-after-weeding", nil
	case stage >= mabaStageTubers:
		m.advanceTo(p, mabaStageTools)
		return "the-rocs-talking-to-my-arm-at-the-patch", nil
	case stage >= mabaStageMyArmTai:
		return "karamja-talking-to-my-arm-again", nil
	case stage >= mabaStageKaramja:
		m.advanceTo(p, mabaStageMyArmTai)
		return "karamja-talking-to-my-arm-outside-tai-bwo-wannai", nil
	case stage >= mabaStageTreated:
		return "fertiliser-talking-to-my-arm-after-treating-the-patch", nil
	case stage >= mabaStagePatch:
		m.maybeFinishPatch(p)
		if m.quest.GetStage(p) >= mabaStageTreated {
			return "fertiliser-talking-to-my-arm-after-treating-the-patch", nil
		}
		return "fertiliser-talking-to-my-arm-after-being-told-to-fetch-camel-dung", nil
	case stage >= mabaStageManualRead:
		m.advanceTo(p, mabaStagePatch)
		return "fertiliser-talking-to-my-arm-again-after-reading-the-manual", nil
	case stage >= mabaStageManual:
		if !m.manualRead(p) && !mabaHeld(p, mabaFarmingManual, 1) {
			return "fertiliser-talking-to-my-arm-on-the-roof", nil
		}
		return "fertiliser-talking-to-my-arm-again-before-reading-the-manual", nil
	case stage >= mabaStageLumpGiven:
		return "fertiliser-talking-to-my-arm-on-the-roof", nil
	case stage >= mabaStageLumpGot:
		if !mabaHeld(p, mabaGoutweedyLump, 1) {
			return "starting-off-talking-to-my-arm-again", nil
		}
		return "starting-off-giving-the-goutweedy-lump-to-my-arm", nil
	case stage >= mabaStageFetchLump:
		return "starting-off-talking-to-my-arm-again", nil
	default:
		m.advanceTo(p, mabaStageFetchLump)
		return "starting-off-talking-to-my-arm", nil
	}
}

// Talk-to on the quest's My Arm spawns (name hook; the
// kitchen one transforms to an indexed id).
func (m *myArmsBigAdventure) talkToMyArm(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	// Secrets of the North stages 12-14 own My Arm for its
	// Weiss information scene.
	sotnStage := p81Attr(p, "quest.secrets_of_the_north.stage")
	if sotnStage >= 12 && sotnStage <= 14 {
		return false
	}
	variant, selectFn := m.selectMyArmVariant(p)
	if variant == "" {
		return false
	}
	if !m.rt.startTranscriptSelect(p, event.NpcID, mabaPage, variant, event.NPC, selectFn) {
		return false
	}
	event.Handled = true
	return true
}

// ---- prose conditions (answered by transcript step id) ----

// True while Murcaily's tuber handout is still in flight.
// The wiki transcript's closing condition is flattened
// when the menu option is picked, before the mid-branch
// handout runs, so it must be answered from the pending
// state.
func (m *myArmsBigAdventure) pendingTuberHandout(p *game.Player) bool {
	return m.quest.GetStage(p) >= mabaStageMyArmTai &&
		m.quest.GetStage(p) < mabaStageTubers &&
		m.hasFavour(p) &&
		p81FreeSlots(p) > 0
}

func (m *myArmsBigAdventure) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	full := p81FreeSlots(p) <= 0
	var value bool
	switch event.StepID {
	// Swan Song branches (Swan Song has no plugin here;
	// the registry read fails closed until it lands).
	case "Q37xrs":
		value = m.questComplete(p, "swan_song")
	case "AL_PFX":
		value = !m.questComplete(p, "swan_song")
	// The "recently spoke to another player" variant needs
	// a world-wide last speaker; play the shorter line.
	case "FoNSwH":
		value = false
	case "-PeE7u":
		value = true
	case "JB9zXr":
		value = mabaHeld(p, mabaGoutTuber, 1)
	case "oekBXW":
		value = !mabaHeld(p, mabaGoutTuber, 1)
	case "fB3WWn":
		value = mabaHasClimbingBoots(p)
	case "1GAdwU":
		value = !mabaHasClimbingBoots(p)
	case "ANCKhM":
		value = mabaHeld(p, mabaUgthankiDung, 1)
	case "fk8s4V":
		value = !mabaHeld(p, mabaUgthankiDung, 1)
	case "KomZNs":
		value = mabaHeld(p, mabaUgthankiDung, mabaDungRequired)
	case "_VQMNV":
		value = !mabaHeld(p, mabaUgthankiDung, mabaDungRequired)
	case "laSW5e":
		value = mabaWearingCamulet(p)
	case "RXVLvI":
		value = mabaHeld(p, mabaCamulet, 1)
	case "h7L84a":
		value = mabaBankAmount(p, mabaCamulet) > 0
	// Enakhra's Lament has no plugin here.
	case "YRODF9":
		value = false
	case "9oDldz":
		value = true
	case "EDPQwk":
		value = mabaHeld(p, mabaGoutTuber, 1)
	case "PKAkr_":
		value = false
	case "LrjXbd":
		value = true
	case "LCzCSs":
		value = m.hasFavour(p)
	case "U9iWZr":
		value = full
	case "2jcnpj":
		value = !full
	case "JwEK4I":
		value = mabaHeld(p, mabaHardyTubers, 1) || m.pendingTuberHandout(p)
	case "BFSVSd":
		value = !mabaHeld(p, mabaHardyTubers, 1) && !m.pendingTuberHandout(p)
	case "qkzWXp":
		value = !m.hasFavour(p)
	case "Y3aAX6":
		value = !m.hasFavour(p)
	case "RdAYao":
		value = m.hasFavour(p)
	case "H27GWA":
		value = !m.tubersGiven(p)
	case "W6tJ1M":
		value = m.tubersGiven(p)
	case "NgJQxH":
		value = m.questComplete(p, "gertrudes_cat")
	case "ohqhVv":
		value = false
	default:
		return nil
	}
	return p81Answer(value)
}

// ---- dialogue hooks and stage directions ----

func (m *myArmsBigAdventure) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != mabaBurntmeatNPC || event.Hook != mabaStartHook {
		return
	}
	p := event.Player
	if !m.meetsRequirements(p) {
		return
	}
	if m.quest.GetStage(p) < mabaStageStarted {
		// A fresh start clears a previous run's state
		// (e.g. after ::quest reset).
		m.resetRunState(p)
		m.advanceTo(p, mabaStageStarted)
	}
}

func mabaOwnNPC(npcID int) bool {
	return mabaMyArmIDs[npcID] || npcID == mabaBurntmeatNPC || mabaMurcailyIDs[npcID]
}

func (m *myArmsBigAdventure) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !mabaOwnNPC(event.NPCID) {
		return
	}
	p := event.Player
	switch event.StepID {
	case "FokcJz": // receive the goutweedy lump
		event.Handled = true
		mabaGive(p, mabaGoutweedyLump, 1)
		m.advanceTo(p, mabaStageLumpGot)
	case "Y2Vnf-": // give My Arm the goutweedy lump
		event.Handled = true
		p81Delete(p, mabaGoutweedyLump, 1)
		m.advanceTo(p, mabaStageLumpGiven)
	case "jAIKOr": // receive the farming manual
		event.Handled = true
		if !m.manualRead(p) {
			mabaGive(p, mabaFarmingManual, 1)
		}
		m.advanceTo(p, mabaStageManual)
	case "acPab2": // Murcaily gives one hardy gout tuber (leave the message showing)
		mabaGive(p, mabaHardyTuber, 1)
	case "zFrk_S": // Murcaily gives lots more (leave the message showing)
		mabaGive(p, mabaHardyTubers, 1)
		if m.hasFavour(p) {
			m.api.EmitCustomEvent("tai-bwo-wannai-cleanup:spend-favour",
				map[string]any{"player": p, "percentage": mabaFavourRequired})
		}
		m.advanceTo(p, mabaStageTubers)
	case "PU8zhD": // Baby Roc appears
		event.Handled = true
		m.advanceTo(p, mabaStagePlanted)
	case "fPseN2": // Giant Roc appears and attacks
		event.Handled = true
		m.setFirstGiantRoc(p, true)
		m.advanceTo(p, mabaStageGiantRoc)
	case "Ame-i9": // the Drunken Dwarf cutscene ends
		m.setDwarfJoke(p, true)
	case "TyG1h-": // the harvest grants 45 x 7 Farming XP (leave the message showing)
		p.Skills().AddExperiences(game.SkillFarming, mabaHarvestXP)
	case "9QjWHh": // "receive a full inventory of burnt meat"
		mabaGive(p, mabaBurntMeat, mabaBurntMeatReward)
		m.advanceTo(p, mabaStageRewarded)
	case "Q3LdZt":
		event.Handled = true
		if !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
		m.syncNpcs(p)
	}
}

// The boat trip ends on the last player line; move the
// player to Brimhaven then.
func (m *myArmsBigAdventure) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !mabaMyArmIDs[event.NPCID] {
		return
	}
	if event.Text != mabaTripEndLine {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) >= mabaStageKaramja {
		return
	}
	m.advanceTo(p, mabaStageKaramja)
	m.rt.p81Later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		game.Teleport(p, mabaBrimhavenDock, game.TeleportTypeNormal, nil, nil)
	})
}

// Fills the page's "[player name]"/"[location of
// player-owned house]" blanks (Forsaken Tower/Myreque
// pattern).
func (m *myArmsBigAdventure) fillTranscriptBlanks(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !mabaOwnNPC(event.NPCID) {
		return
	}
	text := event.Text
	if mabaPlayerNameRe.MatchString(text) {
		text = mabaPlayerNameRe.ReplaceAllString(text, event.Player.GetDisplayName())
	}
	if strings.Contains(text, "[location of player-owned house]") {
		text = strings.ReplaceAll(text, "[location of player-owned house]",
			mabaHouseLocation(event.Player))
	}
	event.Text = text
}

func mabaHouseLocation(p *game.Player) string {
	if save, ok := p.GetAttribute("construction:house").(map[string]any); ok {
		if name, ok := mabaHouseNames[attrInt(save["location"])]; ok {
			return name
		}
	}
	return "Rimmington"
}

// ---- item interactions ----

// Bucket on the Death Plateau cooking pot; fertiliser on
// the roof patch.
func (m *myArmsBigAdventure) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == mabaBucket && event.ObjectID == mabaCookingPotObj {
		event.Handled = true
		stage := m.quest.GetStage(p)
		if stage >= mabaStageFetchLump && stage < mabaStageLumpGot {
			m.rt.startTranscript(p, mabaMyArmSpawn, mabaPage,
				"starting-off-obtaining-the-goutweedy-lump", nil)
		} else if stage >= mabaStageStarted {
			m.rt.startTranscript(p, mabaMyArmSpawn, mabaPage,
				"starting-off-attempting-to-scoop-from-the-pot-again", nil)
		}
		return
	}
	if !mabaIsRoofPatch(event.ObjectID, event.Location) {
		return
	}
	if m.quest.GetStage(p) != mabaStagePatch {
		return
	}
	event.Handled = true
	switch event.ItemID {
	case mabaUgthankiDung:
		m.addDung(p)
	case mabaSupercompost:
		m.addSupercompost(p)
	case mabaCompost, mabaUltracompost:
		m.play(p, "fertiliser-preparing-the-patch-using-normal-compost-or-ultracompost-on-the-patch")
	default:
		m.play(p, "fertiliser-preparing-the-patch-using-an-irrelevant-item-on-the-patch")
	}
}

func (m *myArmsBigAdventure) addDung(p *game.Player) {
	if !mabaHeld(p, mabaSpade, 1) {
		m.play(p, "fertiliser-preparing-the-patch-using-ugthanki-dung-on-the-patch-without-a-spade")
		return
	}
	m.maybeFinishPatch(p)
	if m.dungCount(p) >= mabaDungRequired {
		m.play(p, "fertiliser-preparing-the-patch-adding-more-ugthanki-dung-than-needed")
		return
	}
	p81Delete(p, mabaUgthankiDung, 1)
	m.setDungCount(p, m.dungCount(p)+1)
	if m.dungCount(p) >= mabaDungRequired {
		m.play(p, "fertiliser-preparing-the-patch-adding-the-last-ugthanki-dung-to-the-patch")
	}
	m.maybeFinishPatch(p)
}

func (m *myArmsBigAdventure) addSupercompost(p *game.Player) {
	if !mabaHeld(p, mabaSpade, 1) {
		m.play(p, "fertiliser-preparing-the-patch-using-supercompost-on-the-patch-without-a-spade")
		return
	}
	m.maybeFinishPatch(p)
	if m.compostCount(p) >= mabaCompostRequired {
		m.play(p, "fertiliser-preparing-the-patch-adding-more-supercompost-than-needed")
		return
	}
	p81Delete(p, mabaSupercompost, 1)
	m.setCompostCount(p, m.compostCount(p)+1)
	if m.compostCount(p) >= mabaCompostRequired {
		m.play(p, "fertiliser-preparing-the-patch-adding-the-last-supercompost-to-the-patch")
	}
	m.maybeFinishPatch(p)
}

// Repairs the broken rake.
func (m *myArmsBigAdventure) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[mabaRakeHead] || !pair[mabaRakeHandle] {
		return
	}
	event.Handled = true
	p := event.Player
	p81Delete(p, mabaRakeHead, 1)
	p81Delete(p, mabaRakeHandle, 1)
	mabaGive(p, mabaRake, 1)
	p.SendMessage(mabaRakeReattach)
}

// Items used on My Arm: the planting sequence, the spade
// hand-in and the jokes.
func (m *myArmsBigAdventure) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !mabaMyArmIDs[event.NpcID] {
		return
	}
	p := event.Player
	stage := m.quest.GetStage(p)
	if stage < mabaStageStarted || stage >= mabaStageComplete {
		return
	}
	event.Handled = true
	itemID := event.ItemID
	if itemID == mabaGoutweedyLump && stage == mabaStageLumpGot {
		m.play(p, "starting-off-giving-the-goutweedy-lump-to-my-arm")
		return
	}
	if stage < mabaStageTools {
		return
	}
	switch itemID {
	case mabaRake:
		m.giveRake(p)
	case mabaSupercompost, mabaUltracompost:
		m.giveCompost(p, itemID)
	case mabaHardyTubers, mabaHardyTuber:
		m.giveTubers(p, itemID)
	case mabaSeedDibber:
		m.giveDibber(p)
	case mabaPlantCure:
		m.givePlantCure(p)
	case mabaSpade:
		m.giveSpade(p)
	default:
		// Noted items play the banknotes variant upstream;
		// no item-definition seam reaches this package, so
		// they fall through to the irrelevant-item lines.
		if stage >= mabaStageGiantRoc {
			m.play(p, "the-rocs-giving-my-arm-an-item-other-than-a-spade")
			return
		}
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-an-irrelevant-item")
	}
}

func (m *myArmsBigAdventure) dropRakeHead(p *game.Player) {
	if manager := m.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, mabaRakeHeadTile,
			mabaRakeHead, 1, nil, false, -1, false, nil))
	}
}

func (m *myArmsBigAdventure) giveRake(p *game.Player) {
	if m.fakePatch(p) >= mabaPatchRaked {
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-rake-or-spade-after-weeding")
		return
	}
	if !m.rakeJoke(p) {
		m.setRakeJoke(p, true)
		p81Delete(p, mabaRake, 1)
		mabaGive(p, mabaRakeHandle, 1)
		m.dropRakeHead(p)
		p.SendMessage(mabaRakeBreakMsg)
		return
	}
	p81Delete(p, mabaRake, 1)
	m.addTool(p, mabaToolRake)
	m.setFakePatch(p, mabaPatchRaked)
	p.SendMessage(mabaRakeDoneMsg)
}

func (m *myArmsBigAdventure) giveCompost(p *game.Player, itemID int) {
	if m.fakePatch(p) >= mabaPatchCompost {
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-compost-after-the-patch-is-already-treated")
		return
	}
	if m.fakePatch(p) < mabaPatchRaked {
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-an-irrelevant-item")
		return
	}
	p81Delete(p, itemID, 1)
	m.setFakePatch(p, mabaPatchCompost)
	p.SendMessage(mabaCompostMsg)
}

func (m *myArmsBigAdventure) giveTubers(p *game.Player, itemID int) {
	if !m.tubersGiven(p) {
		if m.fakePatch(p) < mabaPatchRaked {
			m.play(p, "the-rocs-giving-my-arm-farming-items-giving-an-irrelevant-item")
			return
		}
		p81Delete(p, itemID, 1)
		m.setTubersGiven(p, true)
		m.setFakePatch(p, max(m.fakePatch(p), mabaPatchTubers))
	}
	m.play(p, "the-rocs-giving-my-arm-farming-items-giving-hardy-gout-tubers")
}

func (m *myArmsBigAdventure) giveDibber(p *game.Player) {
	if !m.tubersGiven(p) {
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-seed-dibber-before-tubers")
		return
	}
	if m.fakePatch(p) >= mabaPatchPlanted {
		m.play(p, "the-rocs-giving-my-arm-farming-items-giving-rake-or-spade-after-weeding")
		return
	}
	p81Delete(p, mabaSeedDibber, 1)
	m.addTool(p, mabaToolDibber)
	m.setFakePatch(p, mabaPatchPlanted)
	m.play(p, "the-rocs-after-my-arm-plants-the-gout-tubers")
}

func (m *myArmsBigAdventure) givePlantCure(p *game.Player) {
	if m.fakePatch(p) < mabaPatchRaked {
		m.play(p, "the-rocs-giving-my-arm-farming-items-plant-cure-before-weeding")
		return
	}
	p81Delete(p, mabaPlantCure, 1)
	m.setPlantCureGiven(p, true)
}

func (m *myArmsBigAdventure) giveSpade(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage >= mabaStageSpade && stage < mabaStageHarvested {
		p81Delete(p, mabaSpade, 1)
		m.addTool(p, mabaToolSpade)
		m.advanceTo(p, mabaStageHarvested)
		m.play(p, "the-rocs-giving-my-arm-a-spade")
		return
	}
	m.play(p, "the-rocs-giving-my-arm-farming-items-giving-rake-or-spade-after-weeding")
}

// Reading the manual unlocks the fertiliser step.
func (m *myArmsBigAdventure) readManual(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Handled = true
	p := event.Player
	if m.quest.GetStage(p) < mabaStageManual {
		return true
	}
	m.setManualRead(p, true)
	m.advanceTo(p, mabaStageManualRead)
	p.SendMessage(mabaManualReadMsg)
	return true
}

// ---- combat, spawns and login ----

func (m *myArmsBigAdventure) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	killer := event.Killer
	if event.NpcID == mabaBabyRocNPC && m.quest.GetStage(killer) == mabaStagePlanted {
		killer.SetAttribute(mabaBabyDeadAttr, true)
		m.removeTracked(killer, "baby-roc")
		m.syncNpcs(killer)
		return
	}
	if event.NpcID == mabaGiantRocNPC && m.quest.GetStage(killer) == mabaStageGiantRoc {
		killer.SetAttribute(mabaGiantDeadAttr, true)
		m.removeTracked(killer, "giant-roc")
		m.syncNpcs(killer)
	}
}

func (m *myArmsBigAdventure) ensureTracked(p *game.Player, key string, id int, tile game.Location) *game.NPC {
	tracked := m.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		m.tracked[p] = tracked
	}
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		return existing
	}
	// Dead owner-only spawns stay dead; drop the stale
	// reference so the stage can respawn one.
	delete(tracked, key)
	npc := p81SpawnOwner(m.api, id, tile, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (m *myArmsBigAdventure) removeTracked(p *game.Player, key string) {
	tracked := m.tracked[p]
	if tracked == nil {
		return
	}
	if npc := tracked[key]; npc != nil {
		m.api.RemoveNpc(npc)
		delete(tracked, key)
	}
}

func (m *myArmsBigAdventure) clearNpcs(p *game.Player) {
	for _, npc := range m.tracked[p] {
		m.api.RemoveNpc(npc)
	}
	delete(m.tracked, p)
}

// Keeps the owner-only quest NPCs (My Arm, Murcaily, the
// Rocs) in step with the stage.
func (m *myArmsBigAdventure) syncNpcs(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := m.quest.GetStage(p)
	onRoof := (stage >= mabaStageLumpGiven && stage < mabaStageKaramja) || stage >= mabaStageTubers
	atVillage := stage >= mabaStageKaramja && stage < mabaStageTubers
	if onRoof {
		m.ensureTracked(p, "my-arm-roof", mabaMyArmSpawn, mabaMyArmRoofTile)
	} else {
		m.removeTracked(p, "my-arm-roof")
	}
	if atVillage {
		m.ensureTracked(p, "my-arm-tai", mabaMyArmSpawn, mabaMyArmTaiTile)
	} else {
		m.removeTracked(p, "my-arm-tai")
	}
	if atVillage {
		m.ensureTracked(p, "murcaily", mabaMurcailySpawn, mabaMurcailyTile)
	} else {
		m.removeTracked(p, "murcaily")
	}
	if stage == mabaStagePlanted && !m.babyRocDead(p) {
		m.ensureTracked(p, "baby-roc", mabaBabyRocNPC, mabaBabyRocTile)
	} else {
		m.removeTracked(p, "baby-roc")
	}
	if stage == mabaStageGiantRoc && !m.giantRocDead(p) {
		m.ensureTracked(p, "giant-roc", mabaGiantRocNPC, mabaGiantRocTile)
	} else {
		m.removeTracked(p, "giant-roc")
	}
}

func (m *myArmsBigAdventure) handleZoneEnter(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		m.syncNpcs(event.Player)
	}
}

func (m *myArmsBigAdventure) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	m.handOverFavour(p)
	m.syncNpcs(p)
	m.syncVarbits(p)
	m.rt.refreshQuestList(p, false)
	// A rake head lost to a logout before pickup is
	// re-placed on the roof.
	if m.quest.GetStage(p) == mabaStageTools &&
		m.rakeJoke(p) &&
		m.fakePatch(p) < mabaPatchRaked &&
		!mabaHeld(p, mabaRake, 1) &&
		!mabaHeld(p, mabaRakeHead, 1) {
		m.dropRakeHead(p)
	}
}

func (m *myArmsBigAdventure) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		m.clearNpcs(event.Player)
	}
}

func (m *myArmsBigAdventure) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event != nil && event.Player != nil {
		m.clearNpcs(event.Player)
	}
}

// ---- journal and reward ----

func (m *myArmsBigAdventure) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= mabaStageComplete:
		return []string{
			"<str>I helped My Arm grow goutweed on the roof of the Troll</str>",
			"<str>Stronghold, defeating the Baby and Giant Rocs that came for it.</str>",
			"<str>I now have access to the disease-free herb patch there.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage == 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Burntmeat</col> in",
			"the <col=800000>Troll Stronghold</col> kitchen.",
			"",
			"I need <col=800000>Eadgar's Ruse</col>, <col=800000>Jungle Potion</col>,",
			"29 <col=800000>Farming</col>, 10 <col=800000>Woodcutting</col> and 60%",
			"Tai Bwo Wannai favour.",
		}
	case stage >= mabaStageRewarded:
		return []string{
			"Burntmeat gave me his 'special' reward, a pile of burnt meat.",
			"",
			"I should speak to <col=800000>My Arm</col> on the roof for his",
			"better reward.",
		}
	case stage >= mabaStageHarvested:
		return []string{
			"The goutweed is harvested. My Arm sent me to speak to",
			"<col=800000>Burntmeat</col> in the kitchen for my reward.",
		}
	case stage >= mabaStageSpade:
		return []string{
			"The Giant Roc is dead. I should give <col=800000>My Arm</col> a",
			"spade so he can harvest the goutweed.",
		}
	case stage >= mabaStageGiantRoc:
		return []string{
			"A <col=800000>Giant Roc</col> attacked the goutweed.",
			"I should kill it and speak to <col=800000>My Arm</col>.",
		}
	case stage >= mabaStagePlanted:
		return []string{
			"A <col=800000>Baby Roc</col> swooped down to eat the goutweed.",
			"I should kill it and speak to <col=800000>My Arm</col>.",
		}
	case stage >= mabaStageTools:
		if m.fakePatch(p) >= mabaPatchPlanted {
			return []string{
				"My Arm is planting the hardy gout tubers in his patch.",
				"I should wait for the goutweed to grow.",
			}
		}
		if !m.rakeJoke(p) || m.fakePatch(p) < mabaPatchRaked {
			return []string{
				"I should give <col=800000>My Arm</col> a <col=800000>rake</col>",
				"so he can clear his farming patch. His rake may break.",
			}
		}
		lines := []string{
			"The patch is raked. I should give <col=800000>My Arm</col> the",
			"hardy gout tubers and a seed dibber, plus supercompost if I have it.",
		}
		if m.tubersGiven(p) {
			lines = append(lines, "<str>I gave My Arm the hardy gout tubers.</str>")
		}
		return lines
	case stage >= mabaStageTubers:
		return []string{
			"Murcaily gave me the hardy gout tubers.",
			"I should meet <col=800000>My Arm</col> by his patch on the roof of",
			"the <col=800000>Troll Stronghold</col>, ready for a fight.",
		}
	case stage >= mabaStageMyArmTai:
		return []string{
			"I should ask <col=800000>Murcaily</col> in <col=800000>Tai Bwo",
			"Wannai</col> for a hardy gout tuber.",
		}
	case stage >= mabaStageKaramja:
		return []string{
			"I arrived on Karamja. I should find <col=800000>My Arm</col>",
			"east of the general store in <col=800000>Tai Bwo Wannai</col>.",
		}
	case stage >= mabaStageTreated:
		return []string{
			"The soil patch is treated. I should speak to <col=800000>My Arm</col>",
			"about getting goutweed tubers from <col=800000>Tai Bwo Wannai</col>.",
		}
	case stage >= mabaStagePatch:
		return []string{
			"I should add <col=800000>3 buckets of ugthanki dung</col> and",
			"<col=800000>7 buckets of supercompost</col> to My Arm's patch with a spade.",
		}
	case stage >= mabaStageManualRead:
		return []string{
			"I have read the farming manual.",
			"I should speak to <col=800000>My Arm</col> about preparing the patch.",
		}
	case stage >= mabaStageManual:
		return []string{
			"My Arm gave me a <col=800000>farming manual</col>. I should read it.",
		}
	case stage >= mabaStageLumpGiven:
		return []string{
			"My Arm ate the goutweedy lump. I should meet him on the roof of",
			"the <col=800000>Troll Stronghold</col>.",
		}
	case stage >= mabaStageLumpGot:
		return []string{
			"I have the <col=800000>goutweedy lump</col>.",
			"I should give it to <col=800000>My Arm</col> in the Troll Stronghold.",
		}
	case stage >= mabaStageFetchLump:
		return []string{
			"My Arm wants the <col=800000>goutweedy lump</col> from the cooking",
			"pot on <col=800000>Death Plateau</col>.",
		}
	default:
		return []string{
			"I spoke to <col=800000>Burntmeat</col>, who wants me to help his",
			"assistant <col=800000>My Arm</col> learn to farm goutweed.",
		}
	}
}

func (m *myArmsBigAdventure) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillHerblore, mabaHerbloreXP)
	skills.AddExperiences(game.SkillFarming, mabaFarmingXP)
	// My Arm returns the tools he borrowed near the end of
	// the quest.
	tools := p81Attr(p, mabaToolsAttr)
	if tools&mabaToolRake != 0 {
		mabaGive(p, mabaRake, 1)
	}
	if tools&mabaToolDibber != 0 {
		mabaGive(p, mabaSeedDibber, 1)
	}
	if tools&mabaToolSpade != 0 {
		mabaGive(p, mabaSpade, 1)
	}
	p.SetAttribute(mabaToolsAttr, 0)
}

func registerMyArmsBigAdventure(rt *runtime, api *plugins.Api) *myArmsBigAdventure {
	m := &myArmsBigAdventure{
		rt: rt, api: api,
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	for _, key := range []string{
		mabaDungAttr, mabaCompostAttr, mabaManualAttr, mabaTubersAttr,
		mabaRakeJokeAttr, mabaDwarfJokeAttr, mabaFirstRocAttr,
		mabaPlantCureAttr, mabaFakePatchAttr, mabaFavourAttr,
		mabaBabyDeadAttr, mabaGiantDeadAttr, mabaToolsAttr,
	} {
		api.PersistAttribute(key)
	}
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "my_arms_big_adventure",
		Name:            mabaPage,
		VarpID:          mabaVarp,
		HasVarp:         true,
		VarbitID:        mabaVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(mabaStageStarted),
		CompletionValue: intPtr(mabaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillHerblore, Amount: mabaHerbloreXP, Label: "Herblore"},
			{SkillID: game.SkillFarming, Amount: mabaFarmingXP, Label: "Farming"},
		},
		ScrollItemID:    intPtr(mabaBurntMeat),
		RewardItemLabel: "29 Burnt meat",
		OtherRewards: []string{
			"Access to a disease-free herb patch on top of the Troll Stronghold",
			"Ability to use the Troll Stronghold rocks shortcut",
		},
		BuildJournal: m.buildJournal,
		OnReward:     m.grantReward,
	})
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnNpcInteraction("My Arm", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToMyArm,
	})
	api.OnNpcInteraction("Burntmeat", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkToBurntmeat,
	})
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:line", m.handleLine)
	api.OnCustomEvent("npc-dialogue:line", m.fillTranscriptBlanks)
	noted := false
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(m.handleItemOnItem, nil)
	api.OnItemOnNpc(m.handleItemOnNpc, nil)
	api.OnItemActionNamed("Farming manual", map[string]plugins.ItemActionHandler{
		"Read": m.readManual,
	}, nil)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(m.handleLogout)
	api.OnPlayerDeath(m.handlePlayerDeath)
	api.OnZoneEnter(mabaRoofZone, m.handleZoneEnter)
	api.OnZoneEnter(mabaVillageZone, m.handleZoneEnter)
	return m
}
