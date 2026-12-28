package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Beneath Cursed Sands (members), ported from
// BeneathCursedSands.Quest.js (~2,280 lines).
//
// Key "beneath_cursed_sands", stage varbit 13841 on varp
// 3421; every milestone is an even value 2..108 (message,
// necropolis, Ruins of Ullek, tomb/urn riddle, Champion,
// cure, Akh, Sophanem finale, complete). Sibling varbits
// (lily type, owed partisan/circlet, investigated entry,
// found pillar/mould/tomb, emblem rotation, ToA entrance)
// are re-sent on every stage change and at login.
//
// Requirements: 62 Agility, 55 Crafting, 55 Firemaking,
// Contact! and Icthlarin's Little Helper complete.
// Rewards: 2 Quest Points, 50,000 Agility XP, Keris
// partisan and Circlet of water (owed and claimable later
// from the camp tent / Sophanem High Priest when the
// inventory is full at hand-over).
//
// Gaps / approximations (fail closed, named):
//   - Cutscene cameras use the captured move/look pairs
//     through QuestScenes; actor positions, sub-tick arcs
//     and fades are not reconstructed (upstream parity).
//   - The blocked-entry beat binds to the necropolis
//     rubble (44003) and blocked entry loc (44008), as
//     upstream; camp Maisa is a static world spawn plus
//     per-player tracked copies for her other chapters.
//   - Chest code, pillar rotation (interface 750, three
//     clicks 18 -> 15), urn riddle order, twin-lever
//     100-tick window with dart reset and the chemistry
//     heats are enforced as upstream. Boss specials
//     (shadow rift, lightning, prayer punishment) are not
//     scripted; the fights are real NPC kills.
//   - Roger is scenery; the stepping stone runs the
//     crossing conversation. Post-quest Selim claim and
//     the Pharaoh Kemesis cutscene are not implemented.
//   - Tomb lever locs are swapped to the clickable Pull
//     variant at server startup through the object
//     manager when one is installed; without it the
//     placed locs keep their cache options (fail closed:
//     the lever handler still answers both ids).

const (
	bcsPage      = "Beneath Cursed Sands"
	bcsStartHook = "quest:beneath-cursed-sands:start"

	bcsVarp                    = 3421
	bcsVarbitStage             = 13841
	bcsVarbitToaEntrance       = 13837
	bcsVarbitInvestigatedEntry = 13844
	bcsVarbitInvestigatedCit   = 13845
	bcsVarbitFoundPillar       = 13846
	bcsVarbitFoundMould        = 13847
	bcsVarbitFoundTomb         = 13848
	bcsVarbitEmblemRotation    = 13849
	bcsVarbitLily              = 13850
	bcsVarbitQuestCompleteType = 13851
	bcsVarbitOwedPartisan      = 13853
	bcsVarbitOwedCirclet       = 13854
	bcsVarbitBusy              = 12393
	bcsVarbitChemLeft          = 13863
	bcsVarbitChemMiddle        = 13864
	bcsVarbitChemRight         = 13865

	bcsStageStarted         = 2
	bcsStageMessage         = 4
	bcsStageMessageRead     = 6
	bcsStageMaisaIntro      = 8
	bcsStageCamp            = 10
	bcsStageDeparting       = 12
	bcsStageNecropolis      = 14
	bcsStageEntryInspected  = 16
	bcsStageGuardFight      = 18
	bcsStageGuardDefeated   = 20
	bcsStageCampLeads       = 22
	bcsStageCampTalked      = 24
	bcsStageRuins           = 26
	bcsStageFurnaceInspect  = 28
	bcsStageFurnaceRefuel   = 30
	bcsStageFurnaceLit      = 32
	bcsStageEmblem          = 34
	bcsStageTombOpen        = 36
	bcsStageEmblemConfirmed = 38
	bcsStageTombEntered     = 40
	bcsStageMagesDead       = 42
	bcsStageLeverOne        = 44
	bcsStageLeversDone      = 46
	bcsStageUrnPuzzle       = 48
	bcsStageSpiritMet       = 50
	bcsStageKeyKnown        = 54
	bcsStageKeyTaken        = 56
	bcsStageUpperOpen       = 58
	bcsStageChampionFight   = 60
	bcsStageChampionDead    = 62
	bcsStagePriestFreed     = 68
	bcsStageNardah          = 70
	bcsStageLilyHunt        = 72
	bcsStageCrocMet         = 74
	bcsStageRogerFed        = 76
	bcsStageLilyPicked      = 78
	bcsStageEquipment       = 82
	bcsStageChemistryDone   = 84
	bcsStageMaisaDeparts    = 86
	bcsStageCureTaken       = 88
	bcsStageCrateDelivered  = 90
	bcsStageFinale          = 92
	bcsStageCitizensFreed   = 94
	bcsStageAkhFight        = 98
	bcsStageAkhDead         = 100
	bcsStageSophanem        = 102
	bcsStageComplete        = 108

	bcsJamilaNPC        = 3892
	bcsMaisaNPC         = 11474
	bcsZahurNPC         = 4753
	bcsMehharNPC        = 11479
	bcsScabarasPriest   = 11480
	bcsPriestCutscene   = 11481
	bcsChampionCutscene = 11482
	bcsOsmanNPC         = 1809
	bcsOsmanBcsNPC      = 11486
	bcsAkhNPC           = 11492
	bcsScarabMageNPC    = 11508
	bcsChampionNPC      = 11483
	bcsHeadGuardNPC     = 11529
	bcsCitizenNPC       = 11537
	bcsRogerNPC         = 11514

	bcsMessageItem     = 26942
	bcsTabletItem      = 26954
	bcsChestItem       = 26955
	bcsMouldItem       = 26952
	bcsScarabEmblem    = 26953
	bcsHumanEmblem     = 26957
	bcsBaboonEmblem    = 26958
	bcsCrocEmblem      = 26959
	bcsRustyKeyItem    = 26960
	bcsLilyItem        = 26961
	bcsCureCrateItem   = 26962
	bcsPartisanItem    = 25979
	bcsCircletItem     = 26969
	bcsCoalItem        = 453
	bcsIronBarItem     = 2351
	bcsTinderboxItem   = 590
	bcsSpadeItem       = 952
	bcsChestCode       = 1118513
	bcsPillarInterface = 750
	bcsTabletInterface = 748
	bcsRiddleInterface = 749
	bcsChemInterface   = 751

	bcsCampTentObj       = 43887
	bcsCampEquipmentObj  = 43889
	bcsCampSpadeObj      = 43884
	bcsFurnaceUnlitObj   = 43891
	bcsFurnaceInspectObj = 43892
	bcsFurnaceRefuelObj  = 43893
	bcsFurnaceLightObj   = 43894
	bcsFurnaceLitObj     = 43895
	bcsPillarInspectObj  = 43898
	bcsPillarEmblemObj   = 43900
	bcsWellObj           = 43903
	bcsEntrySealedObj    = 43953
	bcsEntryOpenObj      = 43954
	bcsDoorChampionObj   = 43963
	bcsDoorLeversAObj    = 43961
	bcsDoorLeversBObj    = 43962
	bcsDoorUpperObj      = 43960
	bcsLeverTombOnObj    = 43967
	bcsLeverTombOffObj   = 43968
	bcsLeverUrnObj       = 43969
	bcsLeverUrnOnObj     = 43970
	bcsRiddlePlaqueObj   = 43971
	bcsEmblemPlaqueObj   = 43973
	bcsUrnInspectObj     = 43979
	bcsKeyUrnObj         = 43981
	bcsLilyObj           = 43984
	bcsLilyPickedObj     = 43986
	bcsLilyPlacedObj     = 44593
	bcsSteppingStoneObj  = 43988
	bcsChemTableObj      = 43991
	bcsChemTablePlaced   = 44594
	bcsRubbleObj         = 44003
	bcsBlockedEntryObj   = 44008

	bcsIntroAttr         = "beneath-cursed-sands:maisa-intro"
	bcsEntryAttr         = "beneath-cursed-sands:entry-inspected"
	bcsTabletFoundAttr   = "beneath-cursed-sands:tablet-found"
	bcsTabletReadAttr    = "beneath-cursed-sands:tablet-read"
	bcsMouldFoundAttr    = "beneath-cursed-sands:mould-found"
	bcsTalkedCitizenAttr = "beneath-cursed-sands:talked-citizen"
	bcsUrnsAttr          = "beneath-cursed-sands:urns"
	bcsLeversAttr        = "beneath-cursed-sands:levers"
	bcsEmblemsTakenAttr  = "beneath-cursed-sands:emblems-taken"
	bcsOwedPartisanAttr  = "beneath-cursed-sands:owed-partisan"
	bcsOwedCircletAttr   = "beneath-cursed-sands:owed-circlet"
	bcsPartisanGivenAttr = "beneath-cursed-sands:partisan-given"
	bcsCircletGivenAttr  = "beneath-cursed-sands:circlet-given"

	// Urn emblem types 1..4 (baboon/human/crocodile/scarab).
	bcsEmblemBaboon = 1
	bcsEmblemHuman  = 2
	bcsEmblemCroc   = 3
	bcsEmblemScarab = 4
)

var (
	bcsMaisaIDs = map[int]bool{11474: true, 11475: true, 11476: true, 11477: true}
	// Town High Priest of Sophanem transforms.
	bcsHighPriestIDs = map[int]bool{4206: true, 11502: true}
	bcsOsmanBcsIDs   = map[int]bool{11486: true, 11488: true}
	bcsCitizenIDs    = map[int]bool{
		11537: true, 11533: true, 11534: true, 11535: true,
		11536: true, 11538: true, 11539: true, 11540: true,
	}
	bcsMeatItems = []int{2132, 2133, 4287, 4288, 2142, 2143, 4293, 4294}
	bcsRawMeat   = []int{2132, 2133, 4287, 4288}
	bcsCooked    = []int{2142, 2143, 4293, 4294}
	bcsEmblems   = []int{bcsScarabEmblem, bcsHumanEmblem, bcsBaboonEmblem, bcsCrocEmblem}
	bcsFurnaces  = map[int]bool{
		bcsFurnaceUnlitObj: true, bcsFurnaceInspectObj: true,
		bcsFurnaceRefuelObj: true, bcsFurnaceLightObj: true,
		bcsFurnaceLitObj: true,
	}
	bcsDigPillars = map[int]bool{43994: true, 43995: true, 43996: true, 43997: true}
	// Urn slots 1 (northernmost) .. 4 (southernmost) and
	// the riddle's expected emblem type per slot.
	bcsUrnExpected = [5]int{0, bcsEmblemScarab, bcsEmblemHuman, bcsEmblemBaboon, bcsEmblemCroc}
	bcsEmblemItem  = [5]int{0, bcsBaboonEmblem, bcsHumanEmblem, bcsCrocEmblem, bcsScarabEmblem}
	bcsEmblemName  = [5]string{"", "baboon", "human", "crocodile", "scarab"}
	bcsUrnName     = [5]string{"", "northernmost", "centre-north", "centre-south", "southernmost"}

	bcsTabletLore = []string{
		"",
		"The Zamorakians are coming. We have no quarrel with them, but they",
		"won't care. We are already preparing our defences, but should Ullek",
		"fall, we can't let them defile Scabaras' precious artefacts. I've locked",
		"what I can in a chest and buried it to the south. If I don't make it",
		"through the coming storm, you'll find the chest under the",
		"southernmost ritual pillar. Your name hides the code to unlock it.",
		"",
		"With love,",
		"Sethos",
	}
	bcsRiddleLore = []string{
		"In the days that followed the great sacrifice, Osmumten was faced",
		"with the task of ruling without the guidance of his lord. From north and",
		"south the four avatars came, offering their support. To the one that",
		"arrived first, he offered some linen. The one that was offered a",
		"necklace came from just south of the goddess of companionship. The",
		"god of isolation arrived just before the god of health and was",
		"offered a carving. The one who arrived third came from north of the",
		"goddess of resourcefulness but south of another. The one from the",
		"far south arrived last, just after the one offered some wine. After",
		"receiving their gifts and offering their guidance, the avatars",
		"returned from whence they came. But where did they come from?",
	}
	bcsChestDigTile = game.Location{X: 3411, Y: 2786, Z: 0}
	bcsStoneTile    = game.Location{X: 3353, Y: 2923, Z: 0}
	bcsLilyTile     = game.Location{X: 3353, Y: 2927, Z: 0}
)

type bcsSender interface {
	p81Sender
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	GetVarbit(id int) int
}

func bcsSenderOf(p *game.Player) bcsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(bcsSender)
	return sender
}

type bcsChemState struct{ left, middle, right int }

type beneathCursedSands struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	now    func() int64

	tracked     map[*game.Player]map[string]*game.NPC
	urnSlot     map[*game.Player]int
	firstLever  map[*game.Player]int64
	cameraWatch map[*game.Player]*int
	chemistry   map[*game.Player]*bcsChemState
	leversIn    bool
}

func (q *beneathCursedSands) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *beneathCursedSands) setStage(p *game.Player, value int) {
	if q.stageOf(p) == value {
		return
	}
	q.quest.SetStage(p, value)
	q.syncNpcs(p)
	q.syncVarbits(p)
}

func (q *beneathCursedSands) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= 62 &&
		p.Skills().MaxLevel(game.SkillCrafting) >= 55 &&
		p.Skills().MaxLevel(game.SkillFiremaking) >= 55 &&
		k132aQuestComplete(q.rt, p, "contact") &&
		k132aQuestComplete(q.rt, p, "ictlharins_little_helper")
}

func bcsHasAny(p *game.Player, items []int) bool {
	for _, id := range items {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *beneathCursedSands) urnEmblem(p *game.Player, slot int) int {
	return (p81Attr(p, bcsUrnsAttr) >> ((slot - 1) * 4)) & 0xf
}

func (q *beneathCursedSands) setUrnEmblem(p *game.Player, slot, emblemType int) {
	shift := (slot - 1) * 4
	next := (p81Attr(p, bcsUrnsAttr) &^ (0xf << shift)) | ((emblemType & 0xf) << shift)
	p.SetAttribute(bcsUrnsAttr, next)
}

func (q *beneathCursedSands) urnPuzzleComplete(p *game.Player) bool {
	for slot := 1; slot <= 4; slot++ {
		if q.urnEmblem(p, slot) != bcsUrnExpected[slot] {
			return false
		}
	}
	return true
}

func (q *beneathCursedSands) lilyType(p *game.Player) int {
	stage := q.stageOf(p)
	switch {
	case stage >= bcsStageComplete:
		return 0
	case stage >= bcsStageLilyPicked:
		return 2
	case stage >= bcsStageRogerFed:
		return 1
	}
	return 0
}

// foundMouldState is the native bcs_found_mould value:
// 1 tablet found, 2 read, 3 chest held/banked, 4 mould.
func (q *beneathCursedSands) foundMouldState(p *game.Player) int {
	switch {
	case p81Flag(p, bcsMouldFoundAttr) || q.stageOf(p) >= bcsStageEmblem:
		return 4
	case p81Has(p, bcsChestItem, 1) || p83InBank(p, bcsChestItem):
		return 3
	case p81Flag(p, bcsTabletReadAttr):
		return 2
	case p81Flag(p, bcsTabletFoundAttr):
		return 1
	}
	return 0
}

func (q *beneathCursedSands) syncVarbits(p *game.Player) {
	stage := q.stageOf(p)
	pogSendVarbit(p, bcsVarbitToaEntrance, boolInt(stage >= bcsStageComplete))
	pogSendVarbit(p, bcsVarbitInvestigatedEntry,
		boolInt(p81Flag(p, bcsEntryAttr) || stage >= bcsStageEntryInspected))
	pogSendVarbit(p, bcsVarbitInvestigatedCit, boolInt(p81Flag(p, bcsTalkedCitizenAttr)))
	pogSendVarbit(p, bcsVarbitFoundPillar, boolInt(stage >= bcsStageEmblem))
	pogSendVarbit(p, bcsVarbitFoundMould, q.foundMouldState(p))
	pogSendVarbit(p, bcsVarbitFoundTomb, boolInt(stage >= bcsStageEmblemConfirmed))
	rotation := 0
	if stage >= bcsStageEmblemConfirmed {
		rotation = 15
	}
	pogSendVarbit(p, bcsVarbitEmblemRotation, rotation)
	pogSendVarbit(p, bcsVarbitLily, q.lilyType(p))
	completeType := 0
	if stage >= bcsStageComplete {
		completeType = 2
	}
	pogSendVarbit(p, bcsVarbitQuestCompleteType, completeType)
	pogSendVarbit(p, bcsVarbitOwedPartisan, boolInt(p81Flag(p, bcsOwedPartisanAttr)))
	pogSendVarbit(p, bcsVarbitOwedCirclet, boolInt(p81Flag(p, bcsOwedCircletAttr)))
}

// ---- tracked spawns ----

func (q *beneathCursedSands) trackedFor(p *game.Player) map[string]*game.NPC {
	tracked := q.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.tracked[p] = tracked
	}
	return tracked
}

func (q *beneathCursedSands) spawnTracked(p *game.Player, key string, npcID int, loc game.Location) *game.NPC {
	tracked := q.trackedFor(p)
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		return existing
	}
	npc := p81SpawnOwner(q.api, npcID, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (q *beneathCursedSands) removeTracked(p *game.Player, key string) {
	tracked := q.tracked[p]
	npc := tracked[key]
	if npc == nil {
		return
	}
	q.api.RemoveNpc(npc)
	delete(tracked, key)
}

func (q *beneathCursedSands) ensureNpc(p *game.Player, key string, npcID int, loc game.Location, wanted bool) {
	if wanted {
		q.spawnTracked(p, key, npcID, loc)
	} else {
		q.removeTracked(p, key)
	}
}

func (q *beneathCursedSands) syncNpcs(p *game.Player) {
	stage := q.stageOf(p)
	at := func(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }
	q.ensureNpc(p, "citizen", bcsCitizenNPC, at(3347, 2718, 0),
		stage >= bcsStageNecropolis && stage <= bcsStageCampLeads)
	q.ensureNpc(p, "necropolis-maisa", bcsMaisaNPC, at(3327, 2740, 0),
		(stage >= bcsStageGuardFight && stage <= bcsStageCampLeads) ||
			(stage >= bcsStageFinale && stage <= bcsStageAkhDead+1))
	q.ensureNpc(p, "nardah-maisa", bcsMaisaNPC, at(3421, 2906, 0),
		stage >= bcsStageNardah && stage <= bcsStageCrateDelivered)
	q.ensureNpc(p, "roger", bcsRogerNPC, at(3353, 2920, 0),
		stage >= bcsStageLilyHunt && stage <= bcsStageRogerFed)
	q.ensureNpc(p, "mehhar", bcsMehharNPC, at(3372, 9248, 0),
		stage >= bcsStageUrnPuzzle && stage <= bcsStagePriestFreed+3)
	q.ensureNpc(p, "scabaras-priest", bcsScabarasPriest, at(3407, 9248, 2),
		stage >= bcsStageChampionDead && stage <= bcsStagePriestFreed+3)
	q.ensureNpc(p, "osman", bcsOsmanBcsNPC, at(3371, 2801, 0),
		stage >= bcsStageAkhDead && stage <= bcsStageAkhDead+1)
	q.ensureNpc(p, "guard", bcsHeadGuardNPC, at(3348, 2740, 0), stage == bcsStageGuardFight)
	q.ensureNpc(p, "mage1", bcsScarabMageNPC, at(3438, 9247, 2), stage == bcsStageTombEntered)
	q.ensureNpc(p, "mage2", bcsScarabMageNPC, at(3438, 9249, 2), stage == bcsStageTombEntered)
	championIntro := stage >= bcsStageUpperOpen && stage < bcsStageChampionDead
	q.ensureNpc(p, "tomb-high-priest", bcsPriestCutscene, at(3410, 9248, 2),
		stage == bcsStageTombEntered || championIntro)
	q.ensureNpc(p, "tomb-champion", bcsChampionCutscene, at(3411, 9251, 2),
		stage == bcsStageTombEntered || stage == bcsStageUpperOpen)
	q.ensureNpc(p, "champion", bcsChampionNPC, at(3411, 9251, 2), stage == bcsStageChampionFight)
	q.ensureNpc(p, "akh", bcsAkhNPC, at(3369, 2805, 0), stage == bcsStageAkhFight)
}

// installTombLevers swaps the placed no-action lever locs
// for the clickable Pull variant, once, when an object
// manager is installed.
func (q *beneathCursedSands) installTombLevers() {
	if q.leversIn {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	q.leversIn = true
	for _, loc := range []game.Location{{X: 3439, Y: 9225, Z: 0}, {X: 3439, Y: 9271, Z: 0}} {
		for _, object := range manager.ObjectsAt(loc) {
			if object != nil && object.ID() == bcsLeverTombOffObj {
				manager.Deregister(object, true)
			}
		}
		manager.Register(game.NewGameObject(bcsLeverTombOnObj, loc, 10, 3, nil), true)
	}
}

// ---- transcripts / camera ----

func (q *beneathCursedSands) startDeferred(p *game.Player, npcID int, variant string) {
	q.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			q.rt.startTranscript(p, npcID, bcsPage, variant, nil)
		}
	})
}

func bcsSliceFromCondition(steps []definition.DialogueStep, conditionID string) []definition.DialogueStep {
	for i, step := range steps {
		if step.Type == "condition" && step.ID == conditionID {
			return steps[i:]
		}
	}
	return steps
}

func bcsSliceBeforeChoice(steps []definition.DialogueStep) []definition.DialogueStep {
	for i, step := range steps {
		if step.Type == "choice" {
			return steps[:i]
		}
	}
	return steps
}

type bcsCameraShot struct {
	move, look CameraTile
}

type bcsCameraOptions struct {
	poll    bool
	resetAt int // ticks, 0 = never
	next    []struct {
		ticks int
		shot  bcsCameraShot
	}
	shake []struct {
		ticks, axis, random int
	}
}

func bcsShot(mx, my, mh, lx, ly, lh int) bcsCameraShot {
	return bcsCameraShot{CameraTile{X: mx, Y: my, Height: mh}, CameraTile{X: lx, Y: ly, Height: lh}}
}

func (q *beneathCursedSands) showCamera(p *game.Player, shot bcsCameraShot, opts bcsCameraOptions) {
	q.stopCamera(p)
	// Controls lock as a cutscene (upstream default);
	// showCameraFree releases them for the fight beats.
	q.scenes.Controls(p, true, true)
	q.scenes.Camera(p, shot.move, shot.look, DefaultCameraRates)
	token := new(int)
	q.cameraWatch[p] = token
	for _, next := range opts.next {
		next := next
		q.scenes.Later(p, next.ticks, func() {
			if q.cameraWatch[p] == token {
				q.scenes.Camera(p, next.shot.move, next.shot.look, DefaultCameraRates)
			}
		})
	}
	for _, shake := range opts.shake {
		shake := shake
		q.scenes.Later(p, shake.ticks, func() {
			if q.cameraWatch[p] == token {
				if sender := bcsSenderOf(p); sender != nil {
					sender.SendCameraShake(shake.axis, shake.random, 0, 0)
				}
			}
		})
	}
	if opts.resetAt > 0 {
		q.scenes.Later(p, opts.resetAt, func() {
			if q.cameraWatch[p] == token {
				q.stopCamera(p)
			}
		})
	}
	if opts.poll {
		var poll func()
		poll = func() {
			if q.cameraWatch[p] != token {
				return
			}
			if q.scenes.ChatOpen(p) {
				q.scenes.Later(p, 1, poll)
				return
			}
			q.stopCamera(p)
		}
		q.scenes.Later(p, 1, poll)
	}
}

// showCameraFree is showCamera with controls left free
// (the guard/Akh fight beats).
func (q *beneathCursedSands) showCameraFree(p *game.Player, shot bcsCameraShot, opts bcsCameraOptions) {
	q.showCamera(p, shot, opts)
	q.scenes.Controls(p, false, false)
}

func (q *beneathCursedSands) stopCamera(p *game.Player) {
	if _, ok := q.cameraWatch[p]; !ok {
		return
	}
	delete(q.cameraWatch, p)
	q.scenes.Cancel(p)
	q.scenes.Controls(p, false, false)
	if sender := bcsSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

// ---- variant selection ----

func (q *beneathCursedSands) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stageOf(ctx.Player)
	variant := ""
	switch {
	case npcID == bcsJamilaNPC:
		switch {
		case stage == 0:
			variant = "starting-off-talking-to-jamila"
		case stage >= bcsStageNecropolis:
			variant = "starting-off-talking-to-jamila-after-talking-to-maisa"
		case p81Has(p, bcsMessageItem, 1):
			variant = "starting-off-talking-to-jamila-talking-to-jamila-after-getting-the-message-once"
		default:
			variant = "starting-off-talking-to-jamila-talking-to-jamilia-again-before-trying-on-the-ring"
		}
	case bcsMaisaIDs[npcID]:
		variant = q.maisaVariant(p, stage)
	case npcID == bcsZahurNPC:
		variant = q.zahurVariant(p, stage)
	case npcID == bcsMehharNPC:
		switch {
		case stage < bcsStageSpiritMet:
			variant = "the-ruins-of-ullek-talking-to-the-spirit"
		case stage < bcsStageKeyKnown:
			variant = "the-ruins-of-ullek-talking-to-the-spirit-talking-to-mehhar-again"
		case stage < bcsStagePriestFreed:
			variant = "the-ruins-of-ullek-talking-to-mehhar-after-killing-the-high-priest-of-scabaras"
		default:
			variant = "the-ruins-of-ullek-talking-to-mehhar-after-saying-the-incantation"
		}
	case npcID == bcsScabarasPriest:
		switch {
		case stage < bcsStageChampionDead:
			variant = "the-ruins-of-ullek-the-champion-of-scabaras"
		case stage < bcsStagePriestFreed:
			variant = "the-ruins-of-ullek-talking-to-the-high-priest-of-scabaras"
		default:
			variant = "the-ruins-of-ullek-talking-to-the-high-priest-of-scabaras-talking-to-the-high-priest-again"
		}
	case bcsHighPriestIDs[npcID]:
		switch {
		case stage >= bcsStageComplete:
			if p81Flag(p, bcsOwedCircletAttr) {
				variant = "fight-with-the-menaphite-akh-talking-to-maisa-or-the-high-priest-talking-to-high-priest-before-getting-the-reward"
			}
		case stage >= bcsStageSophanem:
			variant = "fight-with-the-menaphite-akh-talking-to-maisa-or-the-high-priest"
		case stage >= bcsStageCureTaken && p81Has(p, bcsCureCrateItem, 1):
			variant = "cure-me-pox-talking-to-the-high-priest-of-sophanem"
		case stage >= bcsStageCureTaken:
			variant = "cure-me-pox-talking-to-the-high-priest-of-sophanem-talking-to-the-high-priest-again"
		}
	case npcID == bcsOsmanNPC || bcsOsmanBcsIDs[npcID]:
		if stage >= bcsStageAkhDead && stage <= bcsStageAkhDead+1 {
			variant = "fight-with-the-menaphite-akh-defeating-the-menaphite-akh"
		}
	case bcsCitizenIDs[npcID]:
		variant = q.citizenVariant(stage)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(bcsPage, variant)
}

func (q *beneathCursedSands) maisaVariant(p *game.Player, stage int) string {
	switch {
	case stage >= bcsStageSophanem:
		return ""
	case stage < bcsStageNecropolis:
		if p81Flag(p, bcsIntroAttr) {
			return "starting-off-talking-to-maisa-talking-to-maisa-again-before-the-cutscene"
		}
		return "starting-off-talking-to-maisa"
	case stage == bcsStageGuardDefeated:
		return "starting-off-talking-to-maisa-after-defeating-the-head-menaphite-guard"
	case stage <= bcsStageCampLeads-1:
		return "starting-off-talking-to-maisa-at-the-necropolis"
	case stage <= bcsStagePriestFreed+3:
		return "the-ruins-of-ullek-talking-to-maisa"
	case stage <= bcsStageLilyPicked+5:
		return "cure-me-pox-talking-to-maisa-or-zahur"
	case stage <= bcsStageCureTaken:
		return "cure-me-pox-talking-to-maisa-after-zahur-explains-the-equipment"
	case stage < bcsStageFinale:
		return "" // the High Priest advances 90 -> 92
	case stage <= bcsStageAkhFight-1:
		return "fight-with-the-menaphite-akh-talking-to-maisa-at-the-necropolis"
	case stage <= bcsStageAkhDead+1:
		return "fight-with-the-menaphite-akh-talking-to-maisa-at-the-necropolis-escape-fire-during-the-fight-with-the-menaphite-akh"
	}
	return "fight-with-the-menaphite-akh-talking-to-maisa-or-the-high-priest"
}

func (q *beneathCursedSands) zahurVariant(p *game.Player, stage int) string {
	switch {
	case stage < bcsStagePriestFreed || stage >= bcsStageComplete:
		return ""
	case stage >= bcsStageChemistryDone && stage < bcsStageCureTaken:
		return "cure-me-pox-warming-up-the-equipment-talking-to-zahur-before-getting-the-crate"
	case stage >= bcsStageCureTaken:
		return "cure-me-pox-warming-up-the-equipment-talking-to-zahur-again"
	case stage == bcsStageEquipment:
		return "cure-me-pox-warming-up-the-equipment-talking-to-zahur-before-getting-the-crate"
	case stage >= bcsStageLilyPicked:
		return "cure-me-pox-returning-to-zahur"
	case stage >= bcsStageNardah:
		return "cure-me-pox-talking-to-maisa-or-zahur-talking-to-zahur-again"
	}
	// 64-67: first arrival in Nardah reveals Maisa.
	q.setStage(p, bcsStageNardah)
	return "cure-me-pox-talking-to-maisa-or-zahur"
}

func (q *beneathCursedSands) citizenVariant(stage int) string {
	if stage >= bcsStageNecropolis && stage <= bcsStageGuardFight {
		return "starting-off-talking-to-a-citizen"
	}
	return "starting-off-talking-to-maisa-after-defeating-the-head-menaphite-guard-talking-to-citizen-after-killing-the-head-menaphite-guard"
}

func (q *beneathCursedSands) handleCitizenTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !bcsCitizenIDs[event.NpcID] {
		return false
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "Talk-to") {
		return false
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, bcsCitizenNPC, bcsPage,
		q.citizenVariant(q.stageOf(event.Player)), event.NPC)
	return true
}

func (q *beneathCursedSands) handleOsmanTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !bcsOsmanBcsIDs[event.NpcID] {
		return false
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "Talk-to") {
		return false
	}
	stage := q.stageOf(event.Player)
	if stage < bcsStageAkhDead || stage > bcsStageAkhDead+1 {
		return false
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, bcsOsmanBcsNPC, bcsPage,
		"fight-with-the-menaphite-akh-defeating-the-menaphite-akh", event.NPC)
	return true
}

// ---- conditions ----

func (q *beneathCursedSands) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "EG72ae":
		return p81Answer(!q.meetsRequirements(p))
	case "176ymE", "aflncp", "Ht5ARY", "JIC2N1", "7ccfXt", "XKu47B", "ua-ZfM",
		"AWKbyb", "7q3z7C", "m--_AB", "SgNX8k", "XDgX9t", "lIK3NS", "C_iYsX",
		"HwxhdO", "ay1nNZ", "a3FBE8", "cAYF2b", "hdWHUJ":
		return p81Answer(p81FreeSlots(p) == 0)
	case "XRq9X9", "OUV0Vd", "nZBmJn", "sg2p6r", "GOB2aj", "8u604D", "9hvCES", "RUKNjm":
		return p81Answer(p81FreeSlots(p) > 0)
	case "0aobeO":
		return p81Answer(p.Skills().CombatLevel() < 85)
	case "M6NQTY":
		return p81Answer(!p81Has(p, bcsMessageItem, 1))
	case "DR6Lnb":
		return p81Answer(p81Has(p, bcsMessageItem, 1))
	case "pweUPy", "EwD3ed", "cXwwUr":
		return p81Answer(p81Flag(p, bcsTalkedCitizenAttr))
	case "6GtkAE", "Y9BVuZ":
		return p81Answer(!p81Flag(p, bcsEntryAttr))
	case "otoVHH", "csB9eU":
		return p81Answer(p81Flag(p, bcsEntryAttr))
	case "l_rzqL", "4rYAMe":
		return p81Answer(p81Has(p, bcsTinderboxItem, 1))
	case "YRqiPW":
		return p81Answer(!p81Has(p, bcsTinderboxItem, 1))
	case "cWPPhg":
		return p81Answer(p81Has(p, bcsCoalItem, 1))
	case "9x3Scj":
		return p81Answer(!p81Has(p, bcsCoalItem, 1))
	case "CxM9SO":
		return p81Answer(p81Has(p, bcsMouldItem, 1) && !p81Has(p, bcsIronBarItem, 1))
	case "KjOFbT":
		return p81Answer(p81Has(p, bcsMouldItem, 1) && p81Has(p, bcsIronBarItem, 1))
	case "1trNvq":
		return p81Answer(!p81Has(p, bcsMouldItem, 1))
	case "J92bm-":
		return p81Answer(p81Has(p, bcsTabletItem, 1))
	case "Kk61U_", "jQruRe":
		return p81Answer(false)
	case "9yObmB", "Svxtqy":
		return p81Answer(true)
	case "GFogDe":
		return p81Answer(!bcsHasAny(p, bcsEmblems))
	case "Ux0IjG":
		return p81Answer(!q.urnPuzzleComplete(p))
	case "vpecUI":
		return p81Answer(q.urnPuzzleComplete(p))
	case "-7Dfe4":
		return p81Answer(!p81Has(p, bcsRustyKeyItem, 1))
	case "xRL6nI":
		return p81Answer(p81Has(p, bcsRustyKeyItem, 1))
	case "JJI9Wx":
		return p81Answer(k132aQuestComplete(q.rt, p, "making_friends_with_my_arm"))
	case "snpALd":
		return p81Answer(bcsHasAny(p, bcsMeatItems))
	case "2DTyEf":
		return p81Answer(bcsHasAny(p, bcsRawMeat))
	case "6qxKzP":
		return p81Answer(bcsHasAny(p, bcsCooked))
	case "eAnITS":
		return p81Answer(q.lilyType(p) >= 2)
	case "1ER9T9":
		return p81Answer(!p81Has(p, bcsLilyItem, 1))
	case "INWKVN":
		return p81Answer(!p81Has(p, bcsCureCrateItem, 1))
	case "7LNV6Q", "LML8SH":
		return p81Answer(p81Has(p, bcsBaboonEmblem, 1))
	case "mFLiCX", "r2KX-h":
		return p81Answer(p81Has(p, bcsHumanEmblem, 1))
	case "j9c5d8", "7ODbS0":
		return p81Answer(p81Has(p, bcsCrocEmblem, 1))
	case "thAUeM", "AM3YM7":
		return p81Answer(p81Has(p, bcsScarabEmblem, 1))
	}
	own := false
	for _, page := range event.Pages {
		if page.Page == bcsPage {
			own = true
		}
	}
	if own && strings.Contains(strings.ToLower(event.Text),
		"does not meet all of the requirements") {
		return p81Answer(!q.meetsRequirements(p))
	}
	return nil
}

// ---- dialogue actions / lines / hook ----

func (q *beneathCursedSands) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	advance := func(to int) {
		if stage < to {
			q.setStage(p, to)
		}
	}
	switch event.StepID {
	case "e-KOmi": // Sophanem High Priest takes the crate
		p81Delete(p, bcsCureCrateItem, 1)
		advance(bcsStageCrateDelivered)
	case "BJhYfb", "L-uj6w": // Jamila slips you a message
		p81Grant(p, bcsMessageItem)
		advance(bcsStageMessage)
	case "xBeK96": // arriving at the necropolis
		q.setStage(p, bcsStageDeparting)
		q.showCamera(p, bcsShot(3322, 2743, 480, 3332, 2735, 290),
			bcsCameraOptions{poll: true})
	case "jclHjw":
		q.setStage(p, bcsStageNecropolis)
		p81Move(p, game.Location{X: 3348, Y: 2763, Z: 0})
	case "fyqclq", "QG4tPj", "tpcVMZ": // guard cutscene begins
		event.Handled = true
		p81SetFlag(p, bcsTalkedCitizenAttr, true)
		opts := bcsCameraOptions{poll: true}
		opts.next = append(opts.next, struct {
			ticks int
			shot  bcsCameraShot
		}{8, bcsShot(3341, 2721, 440, 3340, 2735, 140)})
		q.showCamera(p, bcsShot(3338, 2722, 390, 3343, 2732, 90), opts)
		q.startDeferred(p, bcsMaisaNPC, "starting-off-guard-cutscene")
	case "V9HUjH": // the fight begins
		event.Handled = true
		q.stopCamera(p)
		q.setStage(p, bcsStageGuardFight)
		q.showCameraFree(p, bcsShot(3331, 2730, 580, 3349, 2726, 280),
			bcsCameraOptions{poll: true})
	case "IDLAQq": // flee from the fight
		q.removeTracked(p, "guard")
		q.stopCamera(p)
	case "Jpi6NF": // Maisa leaves the camp
		advance(bcsStageRuins)
	case "LFeGB9":
		p81Grant(p, bcsTinderboxItem)
	case "C4FAas":
		event.Handled = true
		q.startDeferred(p, bcsMaisaNPC,
			"the-ruins-of-ullek-interacting-with-objects-furnace-refuel-furnace")
	case "g3vgUM":
		p81Delete(p, bcsCoalItem, 1)
		advance(bcsStageFurnaceRefuel)
	case "sY4_lV":
		event.Handled = true
		q.startDeferred(p, bcsMaisaNPC,
			"the-ruins-of-ullek-interacting-with-objects-furnace-light-furnace")
	case "e40eIt":
		advance(bcsStageFurnaceLit)
	case "_1f0Kx": // scarab emblem crafted
		p81Delete(p, bcsMouldItem, 1)
		p81Delete(p, bcsIronBarItem, 1)
		p81Grant(p, bcsScarabEmblem)
		advance(bcsStageEmblem)
	case "PCiLey": // stone tablet found in the well
		p81Grant(p, bcsTabletItem)
		p81SetFlag(p, bcsTabletFoundAttr, true)
		advance(bcsStageFurnaceLit)
		q.syncVarbits(p)
	case "D9NBz-": // dig up an old chest
		p81Grant(p, bcsChestItem)
		advance(bcsStageFurnaceLit)
		q.syncVarbits(p)
	case "aCMKC-": // emblem placed; rotation puzzle opens
		p81Delete(p, bcsScarabEmblem, 1)
		q.setStage(p, bcsStageTombOpen)
		q.openPillarPuzzle(p)
	case "dPVj3O":
		if stage == bcsStageTombOpen {
			q.setStage(p, bcsStageEmblemConfirmed)
		}
	case "KgmAbA": // four emblems from the plaque
		if p81FreeSlots(p) < 4 {
			p.SendMessage("There are four emblems slotted into the plaque, but you don't have enough room to take them.")
			return
		}
		for _, id := range []int{bcsHumanEmblem, bcsBaboonEmblem, bcsCrocEmblem, bcsScarabEmblem} {
			p81Give(p, id, 1)
		}
		p81SetFlag(p, bcsEmblemsTakenAttr, true)
	case "Gu8Ien":
		q.placeUrnEmblem(event, bcsEmblemBaboon)
	case "1VnAt1":
		q.placeUrnEmblem(event, bcsEmblemHuman)
	case "itrHbI":
		q.placeUrnEmblem(event, bcsEmblemCroc)
	case "s3vs8q":
		q.placeUrnEmblem(event, bcsEmblemScarab)
	case "RpCul3":
		event.Handled = true
		slot := q.urnSlot[p]
		if slot < 1 || slot > 4 {
			slot = 1
		}
		p.SendMessage("The " + bcsUrnName[slot] + " urn is empty.")
	case "T-XWqk":
		q.removeUrnEmblem(event)
	case "5n8so9":
		q.swapUrnEmblem(event, bcsEmblemBaboon)
	case "-ZAIcb":
		q.swapUrnEmblem(event, bcsEmblemHuman)
	case "PvgO3l":
		q.swapUrnEmblem(event, bcsEmblemCroc)
	case "OzGmtr":
		q.swapUrnEmblem(event, bcsEmblemScarab)
	case "vRtBKz": // lever by the urns
		event.Handled = true
		if !q.urnPuzzleComplete(p) {
			p.SendMessage("The lever doesn't budge. The four emblems are not in the right urns.")
			return
		}
		p.SendMessage("As you pull the lever, you hear a loud click from the door.")
		advance(bcsStageUrnPuzzle)
	case "MQFYdD": // rusty key opens the upper door
		event.Handled = true
		p81Delete(p, bcsRustyKeyItem, 1)
		advance(bcsStageUpperOpen)
		q.enterChampionArena(p)
	case "ppIMnm": // rusty key found in the urn
		p81Grant(p, bcsRustyKeyItem)
		advance(bcsStageKeyTaken)
	case "7-ND2G": // Roger meat dialogue
		event.Handled = true
		q.startDeferred(p, bcsMaisaNPC,
			"cure-me-pox-crossing-the-river-to-the-island-crossing-river-while-holding-meat")
	case "V1ApkO", "kg3k8k": // Roger fed
		for _, id := range bcsMeatItems {
			if p81Has(p, id, 1) {
				p81Delete(p, id, 1)
				break
			}
		}
		q.removeTracked(p, "roger")
		advance(bcsStageRogerFed)
		p81Move(p, game.Location{X: 3353, Y: 2926, Z: 0})
	case "L2Rz7X": // lily picked
		p81Grant(p, bcsLilyItem)
		advance(bcsStageLilyPicked)
		q.syncVarbits(p)
	case "EHRsdS": // Maisa departs for the venom
		q.removeTracked(p, "nardah-maisa")
		advance(bcsStageLilyHunt)
	case "sL-wqm", "K9LyD1", "qV0q-G": // Zahur's crate
		p81Grant(p, bcsCureCrateItem)
		advance(bcsStageCureTaken)
	case "PZPIrV": // walking to the citizens
		advance(bcsStageCitizensFreed)
		opts := bcsCameraOptions{poll: true}
		for _, next := range []struct {
			ticks int
			shot  bcsCameraShot
		}{
			{8, bcsShot(3339, 2730, 630, 3349, 2724, 310)},
			{16, bcsShot(3345, 2724, 1700, 3360, 2709, 700)},
			{28, bcsShot(3342, 2717, 390, 3351, 2731, 90)},
			{40, bcsShot(3366, 2786, 1000, 3370, 2794, 10)},
			{52, bcsShot(3367, 2810, 460, 3371, 2793, 260)},
			{64, bcsShot(3363, 2804, 300, 3374, 2800, 200)},
			{76, bcsShot(3368, 2797, 440, 3370, 2811, 340)},
		} {
			opts.next = append(opts.next, next)
		}
		opts.shake = append(opts.shake, struct {
			ticks, axis, random int
		}{84, 0, 5})
		q.showCamera(p, bcsShot(3331, 2731, 630, 3349, 2724, 310), opts)
	case "31LmTQ":
		p81Move(p, game.Location{X: 3368, Y: 2788, Z: 0})
	case "VNowdJ": // the Akh fight begins
		event.Handled = true
		p81Move(p, game.Location{X: 3369, Y: 2803, Z: 0})
		q.setStage(p, bcsStageAkhFight)
		opts := bcsCameraOptions{resetAt: 1}
		opts.shake = append(opts.shake, struct {
			ticks, axis, random int
		}{2, 0, 5})
		q.showCameraFree(p, bcsShot(3363, 2804, 300, 3374, 2800, 200), opts)
	case "1WDBi3": // Osman departs
		q.removeTracked(p, "osman")
		advance(bcsStageSophanem)
		q.sophanemCamera(p)
	case "aHisly": // Keris partisan shown
		if p81Flag(p, bcsPartisanGivenAttr) {
			return
		}
		if p81FreeSlots(p) > 0 {
			p81Grant(p, bcsPartisanItem)
			p81SetFlag(p, bcsPartisanGivenAttr, true)
			p81SetFlag(p, bcsOwedPartisanAttr, false)
		} else {
			p81SetFlag(p, bcsOwedPartisanAttr, true)
		}
		q.syncVarbits(p)
	case "VenWhi": // Circlet of water shown
		if p81Flag(p, bcsCircletGivenAttr) {
			return
		}
		if p81FreeSlots(p) > 0 {
			p81Grant(p, bcsCircletItem)
			p81SetFlag(p, bcsCircletGivenAttr, true)
			p81SetFlag(p, bcsOwedCircletAttr, false)
		} else {
			p81SetFlag(p, bcsOwedCircletAttr, true)
		}
		q.syncVarbits(p)
	case "MCAnTF": // High Priest hands over the circlet
		event.Handled = true
		switch {
		case p81Flag(p, bcsCircletGivenAttr):
			p81SetFlag(p, bcsOwedCircletAttr, false)
		case p81FreeSlots(p) > 0 && !p81Has(p, bcsCircletItem, 1):
			p81Give(p, bcsCircletItem, 1)
			p81SetFlag(p, bcsCircletGivenAttr, true)
			p.SendMessage("The High Priest hands you a Circlet of Water.")
			p81SetFlag(p, bcsOwedCircletAttr, false)
		default:
			p.SendMessage("The High Priest tries to hand you a Circlet of Water, but you don't have enough room for it.")
		}
		q.syncVarbits(p)
	case "n8xF8w": // chemistry complete; Maisa departs
		advance(bcsStageMaisaDeparts)
	case "eRrcx2": // partisan found in the tent
		event.Handled = true
		switch {
		case p81Flag(p, bcsPartisanGivenAttr):
			p81SetFlag(p, bcsOwedPartisanAttr, false)
		case p81FreeSlots(p) > 0 && !p81Has(p, bcsPartisanItem, 1):
			p81Give(p, bcsPartisanItem, 1)
			p81SetFlag(p, bcsPartisanGivenAttr, true)
			p.SendMessage("You find a Keris partisan in the tent.")
			p81SetFlag(p, bcsOwedPartisanAttr, false)
		default:
			p.SendMessage("You find a Keris partisan in the tent, but you don't have enough room to take it.")
		}
		q.syncVarbits(p)
	case "oyt_LF", "am2Oh5": // quest complete
		event.Handled = true
		q.stopCamera(p)
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
		q.syncNpcs(p)
		q.syncVarbits(p)
	}
}

func (q *beneathCursedSands) sophanemCamera(p *game.Player) {
	opts := bcsCameraOptions{poll: true}
	opts.next = append(opts.next,
		struct {
			ticks int
			shot  bcsCameraShot
		}{8, bcsShot(3273, 2796, 750, 3273, 2779, 700)},
		struct {
			ticks int
			shot  bcsCameraShot
		}{16, bcsShot(3280, 2786, 500, 3263, 2783, 340)})
	q.showCamera(p, bcsShot(3280, 2790, 400, 3288, 2777, 180), opts)
}

func (q *beneathCursedSands) placeUrnEmblem(event *game.NpcDialogueActionEvent, emblemType int) {
	p := event.Player
	slot := q.urnSlot[p]
	event.Handled = true
	if slot < 1 || slot > 4 || !p81Has(p, bcsEmblemItem[emblemType], 1) ||
		q.urnEmblem(p, slot) != 0 {
		return
	}
	p81Delete(p, bcsEmblemItem[emblemType], 1)
	q.setUrnEmblem(p, slot, emblemType)
	p.SendMessage("You put the " + bcsEmblemName[emblemType] +
		" emblem in the " + bcsUrnName[slot] + " urn.")
}

func (q *beneathCursedSands) removeUrnEmblem(event *game.NpcDialogueActionEvent) {
	p := event.Player
	slot := q.urnSlot[p]
	event.Handled = true
	if slot < 1 || slot > 4 {
		return
	}
	emblemType := q.urnEmblem(p, slot)
	if emblemType == 0 || p81FreeSlots(p) == 0 {
		return
	}
	p81Give(p, bcsEmblemItem[emblemType], 1)
	q.setUrnEmblem(p, slot, 0)
}

func (q *beneathCursedSands) swapUrnEmblem(event *game.NpcDialogueActionEvent, emblemType int) {
	p := event.Player
	slot := q.urnSlot[p]
	event.Handled = true
	if slot < 1 || slot > 4 {
		return
	}
	old := q.urnEmblem(p, slot)
	if old == 0 || old == emblemType || !p81Has(p, bcsEmblemItem[emblemType], 1) {
		return
	}
	p81Delete(p, bcsEmblemItem[emblemType], 1)
	q.setUrnEmblem(p, slot, emblemType)
	p81Give(p, bcsEmblemItem[old], 1)
}

func (q *beneathCursedSands) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text, stage := event.Player, event.NPCID, event.Text, q.stageOf(event.Player)
	switch {
	case bcsHighPriestIDs[npcID] &&
		strings.HasPrefix(text, "Hello again, friend. Your cure has worked wonderfully."):
		q.sophanemCamera(p)
	case bcsMaisaIDs[npcID] && stage == bcsStageMessageRead &&
		strings.HasPrefix(text, "My list of allies grows shorter every day"):
		q.setStage(p, bcsStageMaisaIntro)
	case bcsMaisaIDs[npcID] && stage == bcsStageCampLeads &&
		text == "Fair enough... so what are our leads?":
		q.setStage(p, bcsStageCampTalked)
	case text == "Well let me know when you're ready, and I'll take you down there.":
		p81SetFlag(p, bcsIntroAttr, true)
		q.setStage(p, bcsStageCamp)
	case text == "Hmm... this seems familiar..." ||
		text == "Hmm... this seems familiar... I'd better report back to Maisa.":
		if bcsCitizenIDs[npcID] {
			p81SetFlag(p, bcsTalkedCitizenAttr, true)
		}
	case bcsMaisaIDs[npcID] && text == "Will do." && stage == bcsStageGuardDefeated:
		q.setStage(p, bcsStageCampLeads)
	case npcID == bcsMehharNPC &&
		strings.HasPrefix(text, "You will find a key to the upper chamber") &&
		stage < bcsStageSpiritMet:
		q.setStage(p, bcsStageSpiritMet)
	case npcID == bcsMehharNPC &&
		strings.HasPrefix(text, "You will find a key in an urn at the back") &&
		stage < bcsStageKeyKnown:
		q.setStage(p, bcsStageKeyKnown)
	case text == "Fine. We'll do it your way." && stage == bcsStageUpperOpen &&
		(npcID == bcsPriestCutscene || npcID == bcsScabarasPriest):
		q.setStage(p, bcsStageChampionFight)
	case npcID == bcsScabarasPriest &&
		text == "Good luck in your fight, adventurer. May Scabaras guide you." &&
		stage < bcsStagePriestFreed:
		q.setStage(p, bcsStagePriestFreed)
	case npcID == bcsZahurNPC &&
		strings.HasPrefix(text, "Just adjust the individual heats") &&
		stage >= bcsStageLilyHunt && stage < bcsStageEquipment &&
		p81Has(p, bcsLilyItem, 1):
		q.setStage(p, bcsStageEquipment)
	case bcsHighPriestIDs[npcID] &&
		text == "Thank you, friend. You are once again our saviour!" &&
		stage < bcsStageFinale:
		q.setStage(p, bcsStageFinale)
	}
}

func (q *beneathCursedSands) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != bcsStartHook {
		return
	}
	if q.stageOf(event.Player) == 0 {
		q.setStage(event.Player, bcsStageStarted)
	}
}

// ---- items ----

func (q *beneathCursedSands) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == bcsMessageItem && event.Option == "Read":
		event.Handled = true
		p.SendMessage("Head east from Sophanem and you'll find a camp by the cliffs. Meet me there as soon as you can.")
		if q.stageOf(p) < bcsStageMessageRead {
			q.setStage(p, bcsStageMessageRead)
		}
	case event.ItemID == bcsTabletItem && event.Option == "Read":
		event.Handled = true
		p81SetFlag(p, bcsTabletReadAttr, true)
		q.openLorePanel(p, bcsTabletInterface, bcsTabletLore)
		q.syncVarbits(p)
	case event.ItemID == bcsChestItem && event.Option == "Open":
		event.Handled = true
		q.openChest(p)
	}
}

func (q *beneathCursedSands) digChest(p *game.Player) bool {
	if q.stageOf(p) != bcsStageFurnaceLit || q.foundMouldState(p) != 2 {
		return false
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("Your spade hits an old chest, but you don't have enough room to take it.")
		return true
	}
	q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
		"the-ruins-of-ullek-digging-under-the-ritual-pillar", nil)
	return true
}

func (q *beneathCursedSands) handleSpadeDig(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.Player.Location() != bcsChestDigTile {
		return false
	}
	return q.digChest(event.Player)
}

func (q *beneathCursedSands) openChest(p *game.Player) {
	if !p81Has(p, bcsChestItem, 1) {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(code int) { q.unlockChest(p, code) },
	})
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(108,
			game.ClientScriptString("The chest has a seven digit lock. What would you like to enter?"))
	}
}

func (q *beneathCursedSands) unlockChest(p *game.Player, code int) {
	if !p81Has(p, bcsChestItem, 1) {
		return
	}
	if code != bcsChestCode {
		p.SendMessage("The combination doesn't seem to work.")
		return
	}
	p81Delete(p, bcsChestItem, 1)
	p81Grant(p, bcsMouldItem)
	p.SendMessage("You unlock the chest and recover a scarab mould from within.")
	p81SetFlag(p, bcsMouldFoundAttr, true)
	q.syncVarbits(p)
}

func (q *beneathCursedSands) openLorePanel(p *game.Player, interfaceID int, lines []string) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i, line := range lines {
		sender.SendString(line, (interfaceID<<16)|(3+i))
	}
	sender.SendInterface(interfaceID)
}

func (q *beneathCursedSands) openPillarPuzzle(p *game.Player) {
	if q.stageOf(p) != bcsStageTombOpen {
		return
	}
	sender := bcsSenderOf(p)
	if sender == nil {
		return
	}
	current := sender.GetVarbit(bcsVarbitEmblemRotation)
	if current < 15 || current > 18 {
		current = 18
	}
	sender.SendVarbit(bcsVarbitEmblemRotation, current)
	sender.SendInterface(bcsPillarInterface)
}

func (q *beneathCursedSands) handlePillarButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || q.stageOf(event.Player) != bcsStageTombOpen {
		return false
	}
	p, child := event.Player, event.ButtonID&0xffff
	sender := bcsSenderOf(p)
	if sender == nil {
		return false
	}
	switch child {
	case 8:
		value := sender.GetVarbit(bcsVarbitEmblemRotation) - 1
		if value < 15 {
			value = 15
		}
		sender.SendVarbit(bcsVarbitEmblemRotation, value)
		return true
	case 9:
		if sender.GetVarbit(bcsVarbitEmblemRotation) == 15 {
			sender.SendInterfaceRemoval()
			p.SendMessage("You hear a click from the nearby entry.")
			q.setStage(p, bcsStageEmblemConfirmed)
		}
		return true
	}
	return false
}

func (q *beneathCursedSands) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID := event.Player, event.ObjectID
	if definition := q.api.ObjectDefinition(objectID, p); definition != nil {
		objectID = definition.ID()
	}
	if bcsFurnaces[objectID] {
		switch event.ItemID {
		case bcsCoalItem:
			event.Handled = true
			q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
				"the-ruins-of-ullek-interacting-with-objects-furnace-refuel-furnace", nil)
		case bcsTinderboxItem:
			event.Handled = true
			q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
				"the-ruins-of-ullek-interacting-with-objects-furnace-light-furnace", nil)
		case bcsMouldItem:
			event.Handled = true
			if !p81Has(p, bcsIronBarItem, 1) {
				p.SendMessage("You need an iron bar to use the scarab mould.")
				return
			}
			p81Delete(p, bcsMouldItem, 1)
			p81Delete(p, bcsIronBarItem, 1)
			p81Grant(p, bcsScarabEmblem)
			p.SendMessage("You craft a scarab emblem.")
			if q.stageOf(p) < bcsStageEmblem {
				q.setStage(p, bcsStageEmblem)
			}
		}
		return
	}
	if event.ItemID == bcsSpadeItem && bcsDigPillars[objectID] {
		event.Handled = q.digChest(p)
	}
}

// ---- objects ----

func (q *beneathCursedSands) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	objectID := event.ObjectID
	if event.Definition != nil {
		objectID = event.Definition.ID()
	}
	option := p81OptionOf(event)
	transcript := func(variant string) {
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage, variant, nil)
	}
	switch {
	case bcsFurnaces[objectID]:
		event.Handled = true
		switch option {
		case "inspect":
			if stage < bcsStageFurnaceInspect {
				q.setStage(p, bcsStageFurnaceInspect)
			}
			transcript("the-ruins-of-ullek-interacting-with-objects-furnace-inspect-furnace")
		case "refuel":
			transcript("the-ruins-of-ullek-interacting-with-objects-furnace-refuel-furnace")
		case "light":
			transcript("the-ruins-of-ullek-interacting-with-objects-furnace-light-furnace")
		case "smelt":
			transcript("the-ruins-of-ullek-interacting-with-objects-furnace-smelt-furnace")
		}
	case objectID == bcsPillarInspectObj:
		event.Handled = true
		if stage < bcsStageRuins {
			return
		}
		if p81Has(p, bcsScarabEmblem, 1) {
			transcript("the-ruins-of-ullek-interacting-with-objects-pillar")
		} else {
			q.rt.startTranscriptSelect(p, bcsMaisaNPC, bcsPage,
				"the-ruins-of-ullek-interacting-with-objects-pillar", nil,
				bcsSliceBeforeChoice)
		}
	case objectID == bcsPillarEmblemObj:
		event.Handled = true
		if stage == bcsStageTombOpen {
			q.openPillarPuzzle(p)
		} else {
			transcript("the-ruins-of-ullek-confirming-the-scarab-emblem-in-the-pillar")
		}
	case objectID == bcsWellObj:
		event.Handled = true
		if stage >= bcsStageRuins {
			transcript("the-ruins-of-ullek-interacting-with-objects-well")
		}
	case objectID == bcsEntrySealedObj:
		event.Handled = true
		transcript("the-ruins-of-ullek-interacting-with-objects-entry")
	case objectID == bcsEntryOpenObj:
		event.Handled = true
		q.enterTomb(p)
	case objectID == bcsCampEquipmentObj:
		event.Handled = true
		if stage >= bcsStageCampLeads {
			transcript("the-ruins-of-ullek-talking-to-maisa-searching-the-camping-equipment")
		}
	case objectID == bcsCampTentObj:
		event.Handled = true
		if p81Flag(p, bcsOwedPartisanAttr) {
			transcript("fight-with-the-menaphite-akh-talking-to-maisa-or-the-high-priest-search-tent-before-getting-the-reward")
		}
	case objectID == bcsCampSpadeObj:
		event.Handled = true
		p81Grant(p, bcsSpadeItem)
	case objectID == bcsBlockedEntryObj:
		event.Handled = true
		p81SetFlag(p, bcsEntryAttr, true)
		if stage < bcsStageEntryInspected {
			q.setStage(p, bcsStageEntryInspected)
		} else {
			q.syncVarbits(p)
		}
		transcript("starting-off-inspecting-the-blocked-entry-after-finishing-the-cutscene")
	case objectID == bcsRubbleObj:
		event.Handled = true
		q.climbRubble(p)
	case objectID == bcsLeverTombOnObj || objectID == bcsLeverTombOffObj:
		event.Handled = true
		q.pullTombLever(p, event.Location)
	case objectID == bcsLeverUrnObj || objectID == bcsLeverUrnOnObj:
		event.Handled = true
		if stage >= bcsStageLeversDone {
			transcript("the-ruins-of-ullek-pulling-the-lever-by-the-urns")
		}
	case objectID == bcsDoorLeversAObj || objectID == bcsDoorLeversBObj:
		event.Handled = q.openLeversDoor(p, objectID)
	case objectID == bcsDoorUpperObj:
		if stage >= bcsStageChampionDead {
			return // normal door handling
		}
		event.Handled = true
		if stage >= bcsStageUpperOpen {
			q.enterChampionArena(p)
		} else {
			transcript("the-ruins-of-ullek-opening-the-upstairs-locked-door")
		}
	case objectID == bcsDoorChampionObj:
		event.Handled = true
		q.openChampionDoor(p, event.Location)
	case objectID == bcsEmblemPlaqueObj:
		event.Handled = true
		if stage >= bcsStageLeversDone && !p81Flag(p, bcsEmblemsTakenAttr) {
			transcript("the-ruins-of-ullek-taking-emblems-from-the-plaque")
		}
	case objectID == bcsRiddlePlaqueObj:
		event.Handled = true
		q.openLorePanel(p, bcsRiddleInterface, bcsRiddleLore)
	case objectID == bcsUrnInspectObj:
		event.Handled = true
		q.urnInspect(p, event.Location)
	case objectID == bcsKeyUrnObj:
		event.Handled = true
		if stage >= bcsStageKeyKnown {
			transcript("the-ruins-of-ullek-searching-the-urn-by-mehhar")
		}
	case objectID == bcsLilyObj || objectID == bcsLilyPlacedObj:
		event.Handled = true
		if stage >= bcsStageRogerFed {
			transcript("cure-me-pox-crossing-the-river-to-the-island-picking-the-lily")
		}
	case objectID == bcsLilyPickedObj:
		event.Handled = true
		q.rt.startTranscriptSelect(p, bcsMaisaNPC, bcsPage,
			"cure-me-pox-crossing-the-river-to-the-island-picking-the-lily", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return bcsSliceFromCondition(steps, "eAnITS")
			})
	case objectID == bcsSteppingStoneObj:
		event.Handled = true
		q.crossSteppingStone(p)
	case objectID == bcsChemTableObj || objectID == bcsChemTablePlaced:
		event.Handled = true
		q.useChemistryTable(p)
	}
}

func (q *beneathCursedSands) climbRubble(p *game.Player) {
	if q.stageOf(p) < bcsStageNecropolis {
		return
	}
	fromX := 3347
	if p.Location().X > 3348 {
		fromX = 3349
	}
	from := game.Location{X: fromX, Y: 2759, Z: 0}
	if p.Location() != from {
		p81Move(p, from)
	}
	west := fromX == 3349
	delta, direction := 2, 1
	if west {
		delta, direction = -2, 3
	}
	pogSendVarbit(p, bcsVarbitBusy, 1)
	force := game.NewForceMovementTask(p, 2, &game.ForceMovement{
		Start: from, Delta: game.Location{X: delta, Y: 0, Z: 0},
		Speed: 0, ReverseSpeed: 60, Direction: direction, Animation: 839,
	})
	if tasks := q.rt.taskManager(); tasks != nil {
		tasks.Schedule(force.Task())
	}
	q.rt.p81Later(p, 2, func() { pogSendVarbit(p, bcsVarbitBusy, 0) })
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSoundEffect(2454, 3, 4, 1)
	}
	if !p81Flag(p, bcsEntryAttr) {
		p81SetFlag(p, bcsEntryAttr, true)
		if q.stageOf(p) < bcsStageEntryInspected {
			q.setStage(p, bcsStageEntryInspected)
		} else {
			q.syncVarbits(p)
		}
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"starting-off-inspecting-the-blocked-entry-after-finishing-the-cutscene", nil)
	}
}

func (q *beneathCursedSands) enterTomb(p *game.Player) {
	stage := q.stageOf(p)
	if stage < bcsStageTombOpen {
		variant := "the-ruins-of-ullek-interacting-with-objects-entry"
		if stage == bcsStageRuins {
			variant = "the-ruins-of-ullek-entering-the-ruins"
		}
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage, variant, nil)
		return
	}
	p81Move(p, game.Location{X: 3445, Y: 9248, Z: 2})
	q.showCameraFree(p, bcsShot(3420, 9241, 580, 3410, 9252, 380),
		bcsCameraOptions{resetAt: 12})
	if stage < bcsStageTombEntered {
		q.setStage(p, bcsStageTombEntered)
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"the-ruins-of-ullek-entering-the-ruins", nil)
	}
}

func (q *beneathCursedSands) pullTombLever(p *game.Player, loc game.Location) {
	stage := q.stageOf(p)
	if stage < bcsStageMagesDead || stage >= bcsStageUrnPuzzle {
		return
	}
	bit := 2
	if loc.Y <= 9248 {
		bit = 1
	}
	was := p81Attr(p, bcsLeversAttr)
	reset := func() {
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"the-ruins-of-ullek-pulling-levers-when-the-lever-resets", nil)
	}
	if was&bit != 0 {
		reset()
		return
	}
	now := q.now()
	if was != 0 {
		first, ok := q.firstLever[p]
		if !ok || now-first > 100*600 {
			delete(q.firstLever, p)
			p.SetAttribute(bcsLeversAttr, 0)
			p.PerformGraphic(1575, 0, 124)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSoundEffect(4195, 1, 0, 1)
			}
			p.SendMessage("A dart trap fires and the tomb levers reset. Pull them again quickly.")
			reset()
			return
		}
	}
	if was == 0 {
		q.firstLever[p] = now
	}
	next := was | bit
	p.SetAttribute(bcsLeversAttr, next)
	done := next&3 == 3
	if done {
		delete(q.firstLever, p)
		q.setStage(p, bcsStageLeversDone)
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"the-ruins-of-ullek-pulling-levers-pulling-the-second-lever", nil)
		return
	}
	q.setStage(p, bcsStageLeverOne)
	q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
		"the-ruins-of-ullek-pulling-levers-pulling-the-first-lever", nil)
}

func (q *beneathCursedSands) urnInspect(p *game.Player, loc game.Location) {
	if q.stageOf(p) < bcsStageLeversDone {
		return
	}
	slot := 4
	switch {
	case loc.Y >= 9251:
		slot = 1
	case loc.Y >= 9249:
		slot = 2
	case loc.Y >= 9247:
		slot = 3
	}
	q.urnSlot[p] = slot
	variant := "the-ruins-of-ullek-urns-inspecting-an-empty-urn"
	if q.urnEmblem(p, slot) != 0 {
		variant = "the-ruins-of-ullek-urns-inspecting-a-full-urn"
	}
	q.rt.startTranscript(p, bcsMaisaNPC, bcsPage, variant, nil)
}

func (q *beneathCursedSands) inChampionArena(p *game.Player) bool {
	at := p.Location()
	return at.Z == 2 && at.X >= 3404 && at.X <= 3420 && at.Y >= 9240 && at.Y <= 9256
}

func (q *beneathCursedSands) startChampionIntro(p *game.Player) {
	if q.stageOf(p) == bcsStageUpperOpen {
		q.startDeferred(p, bcsPriestCutscene, "the-ruins-of-ullek-the-champion-of-scabaras")
	}
}

func (q *beneathCursedSands) enterChampionArena(p *game.Player) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p81Move(p, game.Location{X: 3420, Y: 9248, Z: 2})
	q.startChampionIntro(p)
}

// openLeversDoor reports whether the click is claimed;
// allowed doors fall through to normal door handling.
func (q *beneathCursedSands) openLeversDoor(p *game.Player, objectID int) bool {
	stage := q.stageOf(p)
	allowed := stage >= bcsStageLeversDone
	if objectID == bcsDoorLeversBObj {
		allowed = stage >= bcsStageUrnPuzzle && q.urnPuzzleComplete(p)
	}
	if allowed {
		return false
	}
	q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
		"the-ruins-of-ullek-opening-the-downstairs-locked-door", nil)
	return true
}

func (q *beneathCursedSands) openChampionDoor(p *game.Player, loc game.Location) {
	current := p.Location()
	dx, dy := current.X-loc.X, current.Y-loc.Y
	dest := current
	if bcsAbs(dx) >= bcsAbs(dy) {
		dest = game.Location{X: loc.X - bcsSign(dx), Y: loc.Y, Z: current.Z}
	} else {
		dest = game.Location{X: loc.X, Y: loc.Y - bcsSign(dy), Z: current.Z}
	}
	p81Move(p, dest)
	// Stage 62 doubles as the altar beat upstream, so
	// crossing this door advances nothing.
}

func bcsAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func bcsSign(v int) int {
	if v >= 0 {
		return 1
	}
	return -1
}

func (q *beneathCursedSands) claimQuestDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	switch event.ObjectID {
	case bcsDoorLeversAObj, bcsDoorLeversBObj:
		event.Handled = q.openLeversDoor(p, event.ObjectID)
	case bcsDoorChampionObj:
		event.Handled = true
		q.openChampionDoor(p, event.Location)
	case bcsDoorUpperObj:
		if stage >= bcsStageChampionDead {
			return
		}
		event.Handled = true
		if stage >= bcsStageUpperOpen {
			q.enterChampionArena(p)
		} else {
			q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
				"the-ruins-of-ullek-opening-the-upstairs-locked-door", nil)
		}
	}
}

// routeSteppingStones lets the stone/lily clicks land in
// place from the captured bank/island tiles.
func (q *beneathCursedSands) routeSteppingStones(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || q.stageOf(event.Player) < bcsStageLilyHunt {
		return
	}
	at := event.Player.Location()
	if at.Z != 0 || event.Object == nil {
		return
	}
	objectAt := event.Object.Location()
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = strings.ToLower(interactions[event.ClickType-1])
		}
	}
	switch event.ObjectID {
	case bcsSteppingStoneObj:
		if objectAt != bcsStoneTile || option != "cross" {
			return
		}
		if at.X < 3351 || at.X > 3355 || at.Y < 2919 || at.Y > 2921 {
			return
		}
		if bcsMax(bcsAbs(at.X-3353), bcsAbs(at.Y-2923)) > 2 {
			return
		}
		dest := at
		event.Destination = &dest
	case bcsLilyObj, bcsLilyPlacedObj:
		if objectAt != bcsLilyTile || option != "pick" {
			return
		}
		if bcsMax(bcsAbs(at.X-3353), bcsAbs(at.Y-2927)) > 1 {
			return
		}
		dest := at
		event.Destination = &dest
	}
}

func bcsMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (q *beneathCursedSands) crossSteppingStone(p *game.Player) {
	stage := q.stageOf(p)
	withoutMeat := func() {
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"cure-me-pox-crossing-the-river-to-the-island-crossing-river-again-without-meat", nil)
	}
	switch {
	case stage < bcsStageLilyHunt:
		withoutMeat()
	case stage >= bcsStageRogerFed:
		p81Move(p, game.Location{X: 3353, Y: 2926, Z: 0})
	case !bcsHasAny(p, bcsMeatItems):
		withoutMeat()
	default:
		if stage < bcsStageCrocMet {
			q.setStage(p, bcsStageCrocMet)
		}
		q.rt.startTranscript(p, bcsMaisaNPC, bcsPage,
			"cure-me-pox-crossing-the-river-to-the-island-crossing-river-while-holding-meat", nil)
	}
}

// ---- chemistry ----

func (q *beneathCursedSands) useChemistryTable(p *game.Player) {
	stage := q.stageOf(p)
	if stage < bcsStageEquipment || stage >= bcsStageCureTaken {
		return
	}
	state := &bcsChemState{}
	q.chemistry[p] = state
	q.sendChemistryState(p, state)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(bcsChemInterface)
		sender.SendInterfaceScriptWithArgs(4517,
			game.ClientScriptInt(0), game.ClientScriptInt(100), game.ClientScriptInt(25))
		sender.SendInterfaceScriptWithArgs(4518,
			game.ClientScriptInt(100), game.ClientScriptInt(100))
	}
}

func (q *beneathCursedSands) sendChemistryState(p *game.Player, state *bcsChemState) {
	pogSendVarbit(p, bcsVarbitChemLeft, state.left)
	pogSendVarbit(p, bcsVarbitChemMiddle, state.middle)
	pogSendVarbit(p, bcsVarbitChemRight, state.right)
}

func (q *beneathCursedSands) handleChemistryButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	state := q.chemistry[p]
	if state == nil {
		return false
	}
	clamp := func(v int) int {
		if v > 45 {
			return 45
		}
		if v < 0 {
			return 0
		}
		return v
	}
	switch event.ButtonID & 0xffff {
	case 25:
		state.middle = clamp(state.middle + 3)
	case 27:
		state.right = clamp(state.right + 3)
	case 26:
		state.left = clamp(state.left + 3)
		state.middle = clamp(state.middle - 3)
		state.right = clamp(state.right + 3)
	case 28:
		state.left = clamp(state.left + 3)
		state.right = clamp(state.right - 3)
	default:
		return false
	}
	q.sendChemistryState(p, state)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceScriptWithArgs(4517,
			game.ClientScriptInt(0), game.ClientScriptInt(100), game.ClientScriptInt(25))
		sender.SendInterfaceScriptWithArgs(4518,
			game.ClientScriptInt(100), game.ClientScriptInt(100))
	}
	if state.left == 12 && state.middle == 39 && state.right == 45 {
		delete(q.chemistry, p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		q.setStage(p, bcsStageChemistryDone)
		q.rt.startTranscript(p, bcsZahurNPC, bcsPage,
			"cure-me-pox-warming-up-the-equipment", nil)
	}
	return true
}

// ---- deaths / lifecycle ----

func (q *beneathCursedSands) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	tracked := q.tracked[p]
	if tracked == nil {
		return
	}
	stage := q.stageOf(p)
	switch {
	case tracked["guard"] == event.NPC:
		delete(tracked, "guard")
		q.stopCamera(p)
		if stage == bcsStageGuardFight {
			q.setStage(p, bcsStageGuardDefeated)
		}
	case tracked["mage1"] == event.NPC || tracked["mage2"] == event.NPC:
		if tracked["mage1"] == event.NPC {
			delete(tracked, "mage1")
		} else {
			delete(tracked, "mage2")
		}
		if tracked["mage1"] == nil && tracked["mage2"] == nil &&
			stage == bcsStageTombEntered {
			q.setStage(p, bcsStageMagesDead)
		}
	case tracked["champion"] == event.NPC:
		delete(tracked, "champion")
		if stage == bcsStageChampionFight || stage == bcsStageUpperOpen {
			q.setStage(p, bcsStageChampionDead)
		}
	case tracked["akh"] == event.NPC:
		delete(tracked, "akh")
		q.stopCamera(p)
		if stage == bcsStageAkhFight {
			q.setStage(p, bcsStageAkhDead)
		}
	}
}

func (q *beneathCursedSands) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= bcsStageComplete:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>",
			"<str>I freed the High Priest of Scabaras and helped Zahur cure</str>",
			"<str>the pox, then defeated the Menaphite Akh.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= bcsStageFinale:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>",
			"<str>I freed the High Priest of Scabaras and helped Zahur cure</str>",
			"<str>the pox, and delivered the cure to Sophanem.</str>", "",
			"I should speak to <col=800000>Maisa</col> at the necropolis.",
		}
	case stage >= bcsStageNardah:
		lily := "I need a <col=800000>Lily of the Elid</col> from the island west of Nardah."
		if stage >= bcsStageLilyPicked {
			lily = "I have the <col=800000>Lily of the Elid</col>; I should take it to Zahur."
		}
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>", "",
			"I should help <col=800000>Zahur</col> in Nardah cure the pox.",
			lily,
		}
	case stage >= bcsStagePriestFreed:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>",
			"<str>I freed the High Priest of Scabaras from Amascut's control.</str>", "",
			"He told me to meet <col=800000>Maisa</col> in <col=800000>Nardah</col>.",
		}
	case stage >= bcsStageUrnPuzzle:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>", "",
			"I should free the <col=800000>High Priest of Scabaras</col>",
			"from Amascut's control in the upper chamber.",
		}
	case stage >= bcsStageRuins:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem. Together we uncovered Amascut's plot.</str>", "",
			"I should explore the <col=800000>Ruins of Ullek</col> east of the",
			"necropolis and find out what the scabarites are doing.",
		}
	case stage >= bcsStageNecropolis:
		return []string{
			"<str>Jamila slipped me a message from Maisa and I met her camp</str>",
			"<str>east of Sophanem.</str>", "",
			"I should inspect the blocked entry at the necropolis and",
			"question a <col=800000>citizen</col> or <col=800000>guard</col>.",
		}
	case stage >= bcsStageStarted:
		return []string{
			"<str>Jamila slipped me a message from Maisa.</str>", "",
			"I should read the <col=800000>message</col> and meet Maisa at",
			"her camp by the cliffs east of Sophanem.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Jamila</col>",
		"at her stall in <col=800000>Sophanem</col>.", "",
		"I must have completed Contact! and Icthlarin's Little Helper",
		"and have 62 Agility, 55 Crafting and 55 Firemaking.",
	}
}

func registerBeneathCursedSands(rt *runtime, api *plugins.Api) *beneathCursedSands {
	q := &beneathCursedSands{
		rt: rt, api: api,
		scenes:      NewQuestScenes(api, SceneOptions{}),
		now:         func() int64 { return time.Now().UnixMilli() },
		tracked:     map[*game.Player]map[string]*game.NPC{},
		urnSlot:     map[*game.Player]int{},
		firstLever:  map[*game.Player]int64{},
		cameraWatch: map[*game.Player]*int{},
		chemistry:   map[*game.Player]*bcsChemState{},
	}
	for _, attr := range []string{
		bcsIntroAttr, bcsPartisanGivenAttr, bcsCircletGivenAttr,
		bcsEntryAttr, bcsTabletFoundAttr, bcsTabletReadAttr,
		bcsMouldFoundAttr, bcsTalkedCitizenAttr, bcsUrnsAttr,
		bcsLeversAttr, bcsEmblemsTakenAttr, bcsOwedPartisanAttr,
		bcsOwedCircletAttr,
	} {
		api.PersistAttribute(attr)
	}
	rewards := []XPReward{{SkillID: game.SkillAgility, Amount: 50000, Label: "Agility"}}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "beneath_cursed_sands", Name: bcsPage,
		VarpID: bcsVarp, HasVarp: true,
		VarbitID: bcsVarbitStage, HasVarbit: true,
		StartedValue:    intPtr(bcsStageStarted),
		CompletionValue: intPtr(bcsStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		ScrollItemID:    intPtr(bcsPartisanItem),
		OtherRewards:    []string{"Keris partisan", "Circlet of water"},
		BuildJournal:    q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillAgility, 50000)
			}
			q.syncVarbits(p)
		},
	})
	api.OnObjectRoute(q.routeSteppingStones)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			return q.handleCitizenTalk(event) || q.handleOsmanTalk(event)
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("door:toggle", q.claimQuestDoor)
	api.OnItemAction(q.handleItemAction)
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": q.handleSpadeDig,
	}, nil)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(q.handleObject)
	chemButtons := []int{}
	for _, child := range []int{25, 26, 27, 28} {
		chemButtons = append(chemButtons, (bcsChemInterface<<16)|child)
	}
	api.OnInterfaceActionButton(chemButtons, q.handleChemistryButton)
	api.OnInterfaceActionButton([]int{
		(bcsPillarInterface << 16) | 8, (bcsPillarInterface << 16) | 9,
	}, q.handlePillarButton)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { q.installTombLevers() })
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.installTombLevers()
		q.syncNpcs(event.Player)
		q.syncVarbits(event.Player)
		if q.inChampionArena(event.Player) {
			q.startChampionIntro(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.stopCamera(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
		}
	})
	return q
}
