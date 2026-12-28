package quests

import (
	"math/rand/v2"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Troubled Tortugans (members), ported from
// TroubledTortugans.Quest.js (1,661 lines).
//
// Floopa, injured on a Remote Island, is bandaged and sailed
// home to the Great Conch; the player repairs the gryphon
// damage, tracks the cave gryphon, then defends the Little
// Pearl from the Shellbane gryphon. Words come from the
// "Troubled Tortugans" transcript page; this file supplies
// variant/condition answers, dialogue side effects, repairs,
// tracking, the cave, sailing legs and the Pearl fight.
//
// Stages live in varbit 18321 (varp 4961): 2 started, 4
// bandages made, 6 bandages used, 7 Floopa introduced, 8 she
// boards, 10 docks, 12 disembarked, 13 Elder Korel, 14 sent
// to Raley, 16 Elder Raley met, 18 repairs given, 20 repairs
// done, 22 tracking, 24 trail found, 26 unblock the cave, 28
// cave cleared, 30 fighting the cave Gryphon, 32 cave
// Gryphon dead, 34 Little Pearl briefing, 36 reached the
// Little Pearl, 38 Shellbane dead, 40 Korel talked, 42
// leaving the Pearl, 44 complete. Sibling varbits: trail
// 18322-18326, repairs 18327-18332, free shield 18333;
// persisted in "troubled-tortugans:*" attributes and re-sent
// on login and bootstrap-complete.
//
// Rewards: 1 Quest point, 10,000 Sailing XP, 8,000 Slayer
// XP, Great Conch access.
//
// Gaps / fail-closed seams:
//   - Woodcutting's findBestUsableAxe is unexported in Go;
//     the local axe table covers the standard axes (level
//     gate + chop animation). Felling/infernal/crystal
//     variants and the "woodcutting:tool" fallback are not
//     recognised, so those players read as axeless here.
//   - The shield's cape-slot equip gate and weight are not
//     enforced (as upstream).
//   - Repair/bandage materials are owner-only ground spawns
//     through the ground-item manager; with no manager
//     installed they do not appear (fail closed).

const (
	trtPage        = "Troubled Tortugans"
	trtStartHook   = "quest:troubled-tortugans:start"
	trtVarbitStage = 18321
	trtVarp        = 4961

	trtStageStarted       = 2
	trtStageBandagesMade  = 4
	trtStageBandagesUsed  = 6
	trtStageFloopaMet     = 7
	trtStageSailing       = 8
	trtStageArrived       = 10
	trtStageDisembarked   = 12
	trtStageKorelTalked   = 13
	trtStageKorelSent     = 14
	trtStageRaleyMet      = 16
	trtStageRepairsGiven  = 18
	trtStageRepairsDone   = 20
	trtStageTracking      = 22
	trtStageTrailFound    = 24
	trtStageUnblockCave   = 26
	trtStageCaveOpen      = 28
	trtStageGryphonFight  = 30
	trtStageGryphonDead   = 32
	trtStagePearlBriefed  = 34
	trtStagePearlArrived  = 36
	trtStageShellbaneDead = 38
	trtStageKorelPearl    = 40
	trtStageLeavingPearl  = 42
	trtStageComplete      = 44

	trtTrailSteps      = 5
	trtRepairXP        = 80
	trtSailingRewardXP = 10000
	trtSlayerRewardXP  = 8000

	// NPCs (cache ids).
	trtIslandRawNPC    = 14986 // tt_floopa_injured base spawn
	trtKorelDocksRaw   = 14995
	trtBoatFloopaNPC   = 14987
	trtDockFloopaNPC   = 14988
	trtGryphonNPC      = 15009
	trtShellbaneNPC    = 15010
	trtPearlSailorNPC  = 15001
	trtPearlKorelNPC   = 14999
	trtPearlKorelDone  = 15000
	trtPearlHubberNPC  = 15004
	trtPearlRootNPC    = 15007
	trtElderKorelNPC   = 14998
	trtVarbitBoarded   = 19136
	trtCutsceneVarbit  = 542
	trtFreeShieldVarb  = 18333
	trtShieldBlockAnim = 1156
	trtStaffAnim       = 12596

	// Items.
	trtSeaweedItem  = 401
	trtPalmLeafItem = 2339
	trtBandagesItem = 31392
	trtScuteItem    = 31393
	trtSeaShellItem = 31395
	trtListItem     = 31397
	trtShieldItem   = 31398
	trtJatobaItem   = 32902
	trtHammerItem   = 2347

	// Objects (base placement ids of the varbit multilocs).
	trtCaveEntranceObj = 58439
	trtCaveExitObj     = 58442
	trtMonumentObj     = 58445

	trtAttrRepairs    = "troubled-tortugans:repairs"
	trtAttrTrail      = "troubled-tortugans:trail"
	trtAttrFreeShield = "troubled-tortugans:free-shield"
	trtAttrStageV2    = "troubled-tortugans:stage-v2"
	trtFloorDespawn   = 6000
	trtSpecialTicks   = 8
	trtAtSeaDistance  = 60
	trtGangplankDist  = 14
	trtPearlApproach  = 20
	trtFinePerTile    = 128
	trtStartMessage   = "You've started a new quest: <col=081190>Troubled Tortugans</col>"
)

var (
	trtInjuredNPCs = map[int]bool{14986: true, 14990: true, 14991: true}
	trtFloopaNPCs  = map[int]bool{14992: true, 14993: true, 14994: true, 15012: true}
	trtKorelNPCs   = map[int]bool{14995: true, 14998: true, 14999: true, 15000: true}
	trtRaleyNPCs   = map[int]bool{15002: true}
	trtBlunnNPCs   = map[int]bool{14837: true, 14838: true}
	trtKrillNPCs   = map[int]bool{14834: true, 14835: true}
	trtStromNPCs   = map[int]bool{14831: true, 14832: true}
	trtCocoNPCs    = map[int]bool{14828: true, 14829: true}
	trtMagNPCs     = map[int]bool{14840: true, 14841: true}
	trtReggleNPCs  = map[int]bool{14843: true, 14844: true}

	trtTrailVarbits = []int{18322, 18323, 18324, 18325, 18326}
	trtPalmObjs     = map[int]bool{58415: true, 58416: true, 58417: true}
	trtTrackPlants  = map[int]bool{58449: true, 58452: true, 58455: true, 58458: true, 58461: true, 58464: true}
	trtTrackSlides  = map[int]bool{58467: true, 58470: true}
	trtJatobaObjs   = map[int]bool{58555: true}

	trtIslandZone = k132aZone{minX: 2946, maxX: 2975, minY: 2588, maxY: 2625, levels: []int{0}}
	trtPearlZone  = k132aZone{minX: 3338, maxX: 3378, minY: 2183, maxY: 2223, levels: []int{0}}

	trtIslandSpawn   = game.Location{X: 2962, Y: 2605, Z: 0}
	trtConchDocks    = game.Location{X: 3185, Y: 2371, Z: 0}
	trtPearlMooring  = game.Location{X: 3354, Y: 2216, Z: 0}
	trtDockSpawn     = game.Location{X: 3186, Y: 2370, Z: 0}
	trtPearlKorelAt  = game.Location{X: 3352, Y: 2211, Z: 0}
	trtPearlHubberAt = game.Location{X: 3359, Y: 2213, Z: 0}
	trtPearlRootAt   = game.Location{X: 3361, Y: 2208, Z: 0}
	trtCaveEntry     = game.Location{X: 3168, Y: 8874, Z: 0}
	trtCaveGryphonAt = game.Location{X: 3178, Y: 8873, Z: 0}
	trtCaveExit      = game.Location{X: 3175, Y: 2478, Z: 0}
	trtShellbaneAt   = game.Location{X: 3356, Y: 2208, Z: 0}

	trtSeaweedSpawns  = []trtSpawn{{trtSeaweedItem, 2962, 2600}}
	trtMaterialSpawns = []trtSpawn{
		{trtScuteItem, 3110, 2430}, {trtScuteItem, 3118, 2419},
		{trtScuteItem, 3119, 2443}, {trtScuteItem, 3102, 2415},
		{trtScuteItem, 3115, 2407}, {trtScuteItem, 3131, 2398},
		{trtSeaShellItem, 3161, 2389}, {trtSeaShellItem, 3168, 2388},
		{trtSeaShellItem, 3179, 2384}, {trtSeaShellItem, 3190, 2379},
		{trtSeaShellItem, 3191, 2383}, {trtSeaShellItem, 3197, 2376},
	}

	// Saw ids (Saws.js: saw, crystal saw, Amy's saw + off-hand).
	trtSawItems = []int{8794, 9625, 24880, 29774}
	// Standard axes best-first: item, Woodcutting level, chop anim.
	trtAxes = []trtAxe{
		{6739, 61, 2846}, {1359, 41, 867}, {1357, 31, 869},
		{1355, 21, 871}, {1361, 11, 873}, {1353, 6, 875},
		{1349, 1, 877}, {1351, 1, 879},
	}
)

type trtSpawn struct{ itemID, x, y int }
type trtAxe struct{ itemID, level, anim int }

type trtRepair struct {
	objectID, varbit, bit int
	label                 string
	scutes, shells, logs  int
}

var trtRepairs = []trtRepair{
	{58420, 18327, 1 << 0, "the fish stall", 1, 1, 2},
	{58424, 18328, 1 << 1, "the wall", 2, 0, 2},
	{58425, 18329, 1 << 2, "the wall", 2, 0, 2},
	{58422, 18330, 1 << 3, "the crate", 0, 2, 1},
	{58421, 18331, 1 << 4, "the stall", 1, 1, 2},
	{58423, 18332, 1 << 5, "the crate", 0, 2, 1},
}

// Variant slugs (transcript page).
const (
	trtVStart        = "part-1-talking-to-injured-tortugan"
	trtVIslandAgain  = "part-1-talking-to-injured-tortugan-talking-to-injured-tortugan-again"
	trtVBandages     = "part-1-talking-to-injured-tortugan-with-the-makeshift-bandages"
	trtVBoat         = "part-1-talking-to-injured-tortugan-with-the-makeshift-bandages-talking-to-floopa-again"
	trtVArrival      = "part-1-arrival-at-the-great-conch"
	trtVArrivalAgain = "part-1-arrival-at-the-great-conch-talking-to-korel-again"
	trtVRaleyMeet    = "part-2-talking-to-floopa-or-elder-raley"
	trtVRaleyRepairs = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-raley-again"
	trtVRaleyTrack   = "part-2-talking-to-floopa-or-elder-raley-2"
	trtVRaleyTrackAg = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-raley-again-2"
	trtVFloopaAgain  = "part-2-talking-to-floopa-or-elder-raley-talking-to-floopa-again"
	trtVFloopaRest   = "part-2-talking-to-floopa-or-elder-raley-talking-to-floopa-again-2"
	trtVKorelTourist = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-korel"
	trtVPearlBrief   = "part-3-talking-to-elder-korel-elder-raley-or-floopa"
	trtVPearlHurry   = "part-3-talking-to-elder-korel-elder-raley-or-floopa-talking-to-floopa-again"
	trtVKorelPearl   = "part-3-talking-to-elder-korel"
	trtVKorelPearlAg = "part-3-talking-to-elder-korel-talking-to-elder-korel-again"
	trtVFinal        = "part-3-talking-to-floopa-or-elder-raley"
	trtVTerrain      = "part-3-tracking-the-gryphon-inspecting-terrain"
	trtVCave         = "part-3-tracking-the-gryphon-entering-the-cave"
	trtVEastCave     = "part-1-arrival-at-the-great-conch-attempting-to-enter-the-east-gryphon-caves"
	trtVBlunnShield  = "part-3-talking-to-elder-blunn"
	trtVBlunnRetry   = "part-3-talking-to-elder-blunn-talking-to-elder-blunn-after-failing-to-take-the-shield"
	trtVBlunnBusy    = "part-1-arrival-at-the-great-conch-talking-to-elder-blunn"
	trtVKrillBusy    = "part-1-arrival-at-the-great-conch-talking-to-elder-krill"
	trtVKrillWelcome = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-krill"
	trtVKrillThanks  = "part-2-finishing-repairs-talking-to-elder-krill"
	trtVStromBusy    = "part-1-arrival-at-the-great-conch-talking-to-elder-strom"
	trtVStromWelcome = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-strom"
	trtVStromThanks  = "part-2-finishing-repairs-talking-to-elder-strom"
	trtVCocoBusy     = "part-1-arrival-at-the-great-conch-talking-to-elder-coco"
	trtVCocoWelcome  = "part-2-talking-to-floopa-or-elder-raley-talking-to-elder-coco"
	trtVCocoThanks   = "part-2-finishing-repairs-talking-to-elder-coco"
	trtVPearlArrive  = "part-3-upon-arriving-at-the-little-pearl"
	trtVFloopaAtSea  = "part-1-talking-to-injured-tortugan-with-the-makeshift-bandages-talking-to-floopa-whilst-at-sea"
	trtVFloopaClose  = "part-1-talking-to-injured-tortugan-with-the-makeshift-bandages-talking-to-floopa-when-close-to-the-island"
	trtVFloopaGang   = "part-1-talking-to-injured-tortugan-with-the-makeshift-bandages-talking-to-floopa-near-the-gangplank"
	trtVMag          = "part-1-arrival-at-the-great-conch-talking-to-mag"
	trtVReggle       = "part-1-arrival-at-the-great-conch-talking-to-elder-reggle"
)

// Condition / action step ids on the page.
const (
	trtCondRequirements = "I3ziiG"
	trtCondListFull     = "-XPhbk"
	trtCondHasList      = "jh9OIt"
	trtCondNoList       = "O3HP_w"
	trtCondPlantTracks  = "2DTdAY"
	trtCondSlideTracks  = "gC7t1D"
	trtCondNoTracks     = "0keXDh"
	trtCondHasAxe       = "Qmm2Q9"
	trtCondNoAxe        = "0nQvSc"
	trtCondShieldRoom   = "nU5GwF"
	trtCondShieldNoRoom = "5n9wu4"

	trtActionHeadsHome   = "bRB9K_"
	trtActionListGiven   = "8dFZ4e"
	trtActionListReplace = "mhOS7H"
	trtActionShieldGiven = "D0cMlA"
	trtActionShieldAgain = "CE8o3_"
	trtActionCaveCleared = "_IAdC-"
	trtActionPearlCut    = "vF0eLx"
)

func trtIsTranscriptNPC(id int) bool {
	return trtInjuredNPCs[id] || trtFloopaNPCs[id] || trtKorelNPCs[id] ||
		trtRaleyNPCs[id] || trtBlunnNPCs[id] || trtKrillNPCs[id] ||
		trtStromNPCs[id] || trtCocoNPCs[id] || trtMagNPCs[id] ||
		trtReggleNPCs[id] || id == trtBoatFloopaNPC || id == trtDockFloopaNPC ||
		id == trtPearlSailorNPC
}

// trtSender is the session surface this quest sends through.
type trtSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendCameraUnlock(unlock bool)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendPacket(packet []byte)
}

func trtSenderOf(p *game.Player) trtSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(trtSender)
	return sender
}

type trtPearlActors struct {
	korel, hubber, root, sailor *game.NPC
}

type troubledTortugans struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	mu             sync.Mutex
	trackingAnswer map[*game.Player]string
	cavePrompt     map[*game.Player]bool
	islandNPC      map[*game.Player]*game.NPC
	caveGryphon    map[*game.Player]*game.NPC
	shellbane      map[*game.Player]*game.NPC
	boatFloopa     map[*game.Player]*game.NPC
	dockFloopa     map[*game.Player]*game.NPC
	pearlActors    map[*game.Player]*trtPearlActors
	fightKeys      map[*game.Player]*int
	cutscenes      map[*game.Player]bool
	cameraKeys     map[*game.Player]*int
	approachKeys   map[*game.Player]*int
}

func (t *troubledTortugans) stage(p *game.Player) int { return t.quest.GetStage(p) }

func (t *troubledTortugans) repairsDone(p *game.Player) int { return p81Attr(p, trtAttrRepairs) }
func (t *troubledTortugans) trail(p *game.Player) int       { return p81Attr(p, trtAttrTrail) }
func (t *troubledTortugans) freeShield(p *game.Player) bool { return p81Flag(p, trtAttrFreeShield) }

// aboard: the boarded varbit, or the active boat at sea.
func (t *troubledTortugans) aboard(p *game.Player) bool {
	if sender := trtSenderOf(p); sender != nil && sender.GetVarbit(trtVarbitBoarded) == 1 {
		return true
	}
	boat := trtActiveBoat(p)
	return boat != nil && boat.Location.Kind == game.BoatLocationAtSea
}

func trtActiveBoat(p *game.Player) *game.OwnedBoat {
	if p == nil || p.GetSailing() == nil || p.GetSailing().ActiveBoatSlot == nil {
		return nil
	}
	slot := *p.GetSailing().ActiveBoatSlot
	for i := range p.GetSailing().Boats {
		if p.GetSailing().Boats[i].Slot == slot {
			return &p.GetSailing().Boats[i]
		}
	}
	return nil
}

// worldTile is the boat's world tile at sea, else the player's.
func (t *troubledTortugans) worldTile(p *game.Player) game.Location {
	if boat := trtActiveBoat(p); t.aboard(p) && boat != nil &&
		boat.Location.Kind == game.BoatLocationAtSea {
		return game.Location{
			X: boat.Location.FineX / trtFinePerTile,
			Y: boat.Location.FineY / trtFinePerTile,
		}
	}
	return p.Location()
}

func trtDistance(a, b game.Location) int {
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

func (t *troubledTortugans) nearConch(p *game.Player) bool {
	return trtDistance(t.worldTile(p), trtConchDocks) <= 40
}

func (t *troubledTortugans) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return skills.MaxLevel(game.SkillSlayer) >= 51 &&
		skills.MaxLevel(game.SkillConstruction) >= 48 &&
		skills.MaxLevel(game.SkillSailing) >= 45 &&
		skills.MaxLevel(game.SkillHunter) >= 45 &&
		skills.CurrentLevel(game.SkillWoodcutting) >= 40 &&
		skills.CurrentLevel(game.SkillCrafting) >= 34 &&
		k132aQuestComplete(t.rt, p, "pandemonium")
}

func trtBestAxe(p *game.Player) *trtAxe {
	if p == nil {
		return nil
	}
	wielded := -1
	if p.Equipment() != nil {
		wielded = p.Equipment().ItemAt(game.WeaponSlot).ID()
	}
	for i := range trtAxes {
		axe := &trtAxes[i]
		if (wielded == axe.itemID || p81Has(p, axe.itemID, 1)) &&
			p.Skills().CurrentLevel(game.SkillWoodcutting) >= axe.level {
			return axe
		}
	}
	return nil
}

func trtHasAxe(p *game.Player) bool { return trtBestAxe(p) != nil }

func trtHoldsSaw(p *game.Player) bool {
	for _, id := range trtSawItems {
		if p81Has(p, id, 1) {
			return true
		}
		if p.Equipment() != nil &&
			(p.Equipment().ItemAt(game.WeaponSlot).ID() == id ||
				p.Equipment().ItemAt(game.ShieldSlot).ID() == id) {
			return true
		}
	}
	return false
}

// ---- variant selection ----

func (t *troubledTortugans) conchFloopaVariant(p *game.Player) string {
	stage := t.stage(p)
	if t.quest.IsComplete(p) {
		return ""
	}
	if stage < trtStageFloopaMet || stage == trtStageArrived {
		return ""
	}
	if stage < trtStageRepairsGiven {
		return trtVFloopaAgain
	}
	if stage <= trtStageCaveOpen {
		return trtVFloopaRest
	}
	if stage == trtStageGryphonDead {
		return trtVPearlBrief
	}
	if stage <= trtStageShellbaneDead {
		return trtVPearlHurry
	}
	return trtVFinal
}

func (t *troubledTortugans) islandVariant(p *game.Player, npc *game.NPC) string {
	if npc != nil && !trtIslandZone.contains(npc.Location()) {
		return t.conchFloopaVariant(p)
	}
	stage := t.stage(p)
	if t.quest.IsComplete(p) {
		return ""
	}
	if stage == 0 {
		return trtVStart
	}
	if stage < trtStageFloopaMet {
		return trtVIslandAgain
	}
	return trtVBoat
}

func (t *troubledTortugans) raleyVariant(p *game.Player) string {
	stage := t.stage(p)
	if t.quest.IsComplete(p) || stage < trtStageKorelTalked {
		return ""
	}
	switch {
	case stage < trtStageRepairsGiven:
		return trtVRaleyMeet
	case stage == trtStageRepairsGiven:
		return trtVRaleyRepairs
	case stage < trtStageTracking:
		return trtVRaleyTrack
	case stage <= trtStageCaveOpen:
		return trtVRaleyTrackAg
	case stage == trtStageGryphonDead:
		return trtVPearlBrief
	case stage < trtStageKorelPearl:
		return trtVPearlBrief
	case stage < trtStageComplete:
		return trtVFinal
	}
	return ""
}

func (t *troubledTortugans) korelVariant(p *game.Player) string {
	stage := t.stage(p)
	if t.quest.IsComplete(p) || stage == 0 {
		return ""
	}
	switch {
	case stage <= trtStageArrived:
		return trtVArrival
	case stage < trtStageRepairsGiven:
		return trtVArrivalAgain
	case stage < trtStagePearlBriefed:
		return trtVKorelTourist
	case stage == trtStagePearlBriefed:
		return trtVPearlBrief
	case stage == trtStageShellbaneDead:
		return trtVKorelPearl
	case stage == trtStageKorelPearl:
		return trtVKorelPearlAg
	}
	return ""
}

func (t *troubledTortugans) blunnVariant(p *game.Player) string {
	stage := t.stage(p)
	if t.quest.IsComplete(p) || stage == 0 {
		return ""
	}
	if stage < trtStagePearlBriefed {
		return trtVBlunnBusy
	}
	if p81Has(p, trtShieldItem, 1) {
		return ""
	}
	if t.freeShield(p) {
		return trtVBlunnRetry
	}
	return trtVBlunnShield
}

func (t *troubledTortugans) workerVariant(p *game.Player, busy, welcome, thanks string) string {
	stage := t.stage(p)
	if t.quest.IsComplete(p) || stage < trtStageKorelTalked {
		return ""
	}
	if stage < trtStageRaleyMet {
		return busy
	}
	if stage < trtStageRepairsDone {
		return welcome
	}
	return thanks
}

func (t *troubledTortugans) seaFloopaVariant(p *game.Player) string {
	distance := trtDistance(t.worldTile(p), trtConchDocks)
	if distance <= trtGangplankDist {
		return trtVFloopaGang
	}
	if distance <= trtAtSeaDistance {
		return trtVFloopaClose
	}
	return trtVFloopaAtSea
}

func (t *troubledTortugans) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, id := ctx.Player, ctx.NpcID
	variant := ""
	switch {
	case id == trtBoatFloopaNPC:
		variant = t.seaFloopaVariant(p)
	case id == trtDockFloopaNPC:
		if t.stage(p) == trtStageDisembarked {
			variant = trtVArrival
		} else {
			variant = t.conchFloopaVariant(p)
		}
	case trtInjuredNPCs[id]:
		variant = t.islandVariant(p, ctx.NPC)
	case trtFloopaNPCs[id]:
		variant = t.conchFloopaVariant(p)
	case trtRaleyNPCs[id]:
		variant = t.raleyVariant(p)
	case trtKorelNPCs[id]:
		variant = t.korelVariant(p)
	case trtBlunnNPCs[id]:
		variant = t.blunnVariant(p)
	case trtKrillNPCs[id]:
		variant = t.workerVariant(p, trtVKrillBusy, trtVKrillWelcome, trtVKrillThanks)
	case trtStromNPCs[id]:
		variant = t.workerVariant(p, trtVStromBusy, trtVStromWelcome, trtVStromThanks)
	case trtCocoNPCs[id]:
		variant = t.workerVariant(p, trtVCocoBusy, trtVCocoWelcome, trtVCocoThanks)
	case trtMagNPCs[id] || trtReggleNPCs[id]:
		stage := t.stage(p)
		if t.quest.IsComplete(p) || stage < trtStageKorelTalked || stage >= trtStageRepairsDone {
			return nil
		}
		if trtMagNPCs[id] {
			variant = trtVMag
		} else {
			variant = trtVReggle
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(trtPage, variant)
}

func (t *troubledTortugans) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !trtIsTranscriptNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case trtCondRequirements:
		return p81Answer(!t.meetsRequirements(p))
	case trtCondListFull:
		return p81Answer(p81FreeSlots(p) < 1)
	case trtCondHasList:
		return p81Answer(p81Has(p, trtListItem, 1))
	case trtCondNoList:
		return p81Answer(!p81Has(p, trtListItem, 1))
	case trtCondPlantTracks:
		t.mu.Lock()
		answer := t.trackingAnswer[p]
		t.mu.Unlock()
		return p81Answer(answer == "plant")
	case trtCondSlideTracks:
		t.mu.Lock()
		answer := t.trackingAnswer[p]
		t.mu.Unlock()
		return p81Answer(answer == "rockslide")
	case trtCondNoTracks:
		t.mu.Lock()
		answer := t.trackingAnswer[p]
		t.mu.Unlock()
		return p81Answer(answer == "none")
	case trtCondHasAxe:
		return p81Answer(trtHasAxe(p))
	case trtCondNoAxe:
		return p81Answer(!trtHasAxe(p))
	case trtCondShieldRoom:
		return p81Answer(p81FreeSlots(p) >= 1)
	case trtCondShieldNoRoom:
		return p81Answer(p81FreeSlots(p) < 1)
	}
	return nil
}

// ---- dialogue side effects ----

func (t *troubledTortugans) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != trtStartHook || !trtInjuredNPCs[event.NPCID] {
		return
	}
	if t.stage(event.Player) == 0 {
		t.quest.SetStage(event.Player, trtStageStarted)
		event.Player.SendMessage(trtStartMessage)
		t.ensureMaterialSpawns(event.Player)
	}
}

func (t *troubledTortugans) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.StepID == "" || !trtIsTranscriptNPC(event.NPCID) {
		return
	}
	p := event.Player
	switch event.StepID {
	case trtActionHeadsHome:
		t.removeDockFloopa(p)
		if t.stage(p) == trtStageDisembarked {
			t.quest.SetStage(p, trtStageKorelTalked)
		}
	case trtActionListGiven, trtActionListReplace:
		if !p81Has(p, trtListItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, trtListItem, 1)
		}
		if t.stage(p) < trtStageRepairsGiven {
			t.quest.SetStage(p, trtStageRepairsGiven)
		}
		t.enableRepairs(p)
		t.ensureMaterialSpawns(p)
	case trtActionShieldGiven, trtActionShieldAgain:
		t.giveShield(p)
	case trtActionCaveCleared:
		if t.stage(p) < trtStageCaveOpen {
			t.quest.SetStage(p, trtStageCaveOpen)
		}
	case trtActionPearlCut:
		t.beginPearlAssault(p)
	}
}

func (t *troubledTortugans) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	t.mu.Lock()
	prompt := t.cavePrompt[p]
	if prompt && (event.Option == "Yes." || event.Option == "No.") {
		delete(t.cavePrompt, p)
	}
	t.mu.Unlock()
	if prompt && (event.Option == "Yes." || event.Option == "No.") {
		if event.Option == "Yes." {
			if t.stage(p) < trtStageCaveOpen {
				t.quest.SetStage(p, trtStageCaveOpen)
			}
			t.spawnCaveGryphon(p)
			p81Move(p, trtCaveEntry)
		}
		return
	}
	if event.Option == "I'd better get to it." && trtRaleyNPCs[event.NPCID] &&
		t.stage(p) == trtStageRepairsDone {
		t.quest.SetStage(p, trtStageTracking)
	}
}

func (t *troubledTortugans) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !trtIsTranscriptNPC(event.NPCID) {
		return
	}
	p, text := event.Player, event.Text
	if trtRaleyNPCs[event.NPCID] {
		if before := t.stage(p); before >= trtStageKorelSent && before < trtStageRaleyMet {
			t.quest.SetStage(p, trtStageRaleyMet)
		}
	}
	stage := t.stage(p)
	if stage == trtStageStarted && strings.HasPrefix(text, "Right, you take it easy.") {
		t.quest.SetStage(p, trtStageBandagesMade)
		stage = trtStageBandagesMade
	}
	if stage == trtStageBandagesUsed && strings.HasPrefix(text, "Don't mention it.") {
		t.quest.SetStage(p, trtStageFloopaMet)
		return
	}
	if stage == trtStageFloopaMet && strings.HasPrefix(text, "The Great Conch, to the south east.") {
		t.quest.SetStage(p, trtStageSailing)
		return
	}
	if trtKorelNPCs[event.NPCID] && stage == trtStageDisembarked {
		t.quest.SetStage(p, trtStageKorelTalked)
		stage = trtStageKorelTalked
	}
	if (trtKorelNPCs[event.NPCID] || event.NPCID == trtDockFloopaNPC) &&
		stage == trtStageKorelTalked &&
		strings.HasPrefix(text, "Very well. I will see that it is done.") {
		t.quest.SetStage(p, trtStageKorelSent)
		return
	}
	if stage == trtStageRepairsDone &&
		strings.HasPrefix(text, "Will do. I'm sure I'll have it dealt with in no time!") {
		t.quest.SetStage(p, trtStageTracking)
		return
	}
	if strings.HasPrefix(text, "Alright. I'll head back right away.") && stage == trtStageKorelPearl {
		t.quest.SetStage(p, trtStageLeavingPearl)
		return
	}
	if stage == trtStageGryphonDead && text == "I will meet you there, human." {
		t.quest.SetStage(p, trtStagePearlBriefed)
		return
	}
	if stage == trtStageShellbaneDead && trtKorelNPCs[event.NPCID] &&
		strings.HasPrefix(text, "Very good work, human!") {
		t.quest.SetStage(p, trtStageKorelPearl)
		return
	}
	if stage >= trtStageLeavingPearl && !t.quest.IsComplete(p) &&
		strings.HasPrefix(text, "No, no, no! Thank you") &&
		(trtRaleyNPCs[event.NPCID] || trtInjuredNPCs[event.NPCID] || trtFloopaNPCs[event.NPCID]) {
		t.quest.Complete(p, CompleteOptions{})
		t.syncProgressVarbits(p) // the capture clears the trail flags
	}
}

// ---- items and objects ----

func (t *troubledTortugans) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case trtPalmObjs[event.ObjectID]:
		if t.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		if p81Has(p, trtPalmLeafItem, 1) {
			p.SendMessage("You already have a palm leaf.")
			return
		}
		p81Give(p, trtPalmLeafItem, 1)
		p.SendMessage("You shake the tree and a palm leaf falls into your hands.")
	case trtJatobaObjs[event.ObjectID]:
		if t.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		axe := trtBestAxe(p)
		if axe == nil {
			p.SendMessage("You need an axe to chop down this tree.")
			return
		}
		p.PerformAnimation(axe.anim, 0)
		if p.Inventory() != nil && p.Inventory().IsFull() {
			return
		}
		p81Give(p, trtJatobaItem, 1)
		p.SendMessage("You get some jatoba logs.")
	case event.ObjectID == trtMonumentObj:
		event.Handled = t.inspectMonument(p)
	case trtTrackPlants[event.ObjectID] || trtTrackSlides[event.ObjectID]:
		event.Handled = t.inspectTerrain(p, event.ObjectID)
	case event.ObjectID == trtCaveEntranceObj:
		// Unblock before the cave opens, Enter after; the
		// option text decides when present.
		option := p81OptionOf(event)
		if option == "enter" {
			event.Handled = t.enterCave(p)
		} else if option == "unblock" {
			event.Handled = t.unblockCave(p)
		} else if t.stage(p) >= trtStageCaveOpen {
			event.Handled = t.enterCave(p)
		} else {
			event.Handled = t.unblockCave(p)
		}
	case event.ObjectID == trtCaveExitObj:
		if t.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		p81Move(p, trtCaveExit)
	default:
		for i := range trtRepairs {
			if trtRepairs[i].objectID == event.ObjectID {
				event.Handled = t.repairObject(p, &trtRepairs[i])
				return
			}
		}
	}
}

func (t *troubledTortugans) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[trtSeaweedItem] || !pair[trtPalmLeafItem] {
		return
	}
	p := event.Player
	stage := t.stage(p)
	if stage < trtStageStarted || stage >= trtStageBandagesUsed || t.quest.IsComplete(p) {
		return
	}
	if !p81Has(p, trtSeaweedItem, 1) || !p81Has(p, trtPalmLeafItem, 1) ||
		p81Has(p, trtBandagesItem, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, trtSeaweedItem, 1)
	p81Delete(p, trtPalmLeafItem, 1)
	p81Give(p, trtBandagesItem, 1)
	p.SendMessage("You make some makeshift bandages.")
	if stage < trtStageBandagesMade {
		t.quest.SetStage(p, trtStageBandagesMade)
	}
}

func (t *troubledTortugans) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		!trtInjuredNPCs[event.NpcID] || event.ItemID != trtBandagesItem {
		return
	}
	p := event.Player
	stage := t.stage(p)
	if stage < trtStageStarted || stage >= trtStageBandagesUsed ||
		t.quest.IsComplete(p) || !p81Has(p, trtBandagesItem, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, trtBandagesItem, 1)
	t.quest.SetStage(p, trtStageBandagesUsed)
	t.rt.startTranscript(p, event.NpcID, trtPage, trtVBandages, event.Target)
}

// ---- repairs ----

func (t *troubledTortugans) repairObject(p *game.Player, repair *trtRepair) bool {
	stage := t.stage(p)
	if stage < trtStageRepairsGiven || stage >= trtStageRepairsDone || t.quest.IsComplete(p) {
		return false
	}
	if t.repairsDone(p)&repair.bit != 0 {
		return true
	}
	if !p81Has(p, trtHammerItem, 1) || !trtHoldsSaw(p) {
		p.SendMessage("You need a hammer and a saw to repair this.")
		return true
	}
	if (repair.scutes > 0 && !p81Has(p, trtScuteItem, repair.scutes)) ||
		(repair.shells > 0 && !p81Has(p, trtSeaShellItem, repair.shells)) ||
		(repair.logs > 0 && !p81Has(p, trtJatobaItem, repair.logs)) {
		p.SendMessage("You don't have the materials needed for this repair.")
		return true
	}
	p81Delete(p, trtScuteItem, repair.scutes)
	p81Delete(p, trtSeaShellItem, repair.shells)
	p81Delete(p, trtJatobaItem, repair.logs)
	p.SetAttribute(trtAttrRepairs, t.repairsDone(p)|repair.bit)
	if sender := trtSenderOf(p); sender != nil {
		sender.SendVarbit(repair.varbit, 2)
	}
	p.Skills().AddExperiences(game.SkillConstruction, trtRepairXP)
	p.SendMessage("You repair " + repair.label + ".")
	done := true
	for i := range trtRepairs {
		if t.repairsDone(p)&trtRepairs[i].bit == 0 {
			done = false
		}
	}
	if done {
		t.quest.SetStage(p, trtStageRepairsDone)
	}
	return true
}

func (t *troubledTortugans) enableRepairs(p *game.Player) {
	sender := trtSenderOf(p)
	if sender == nil {
		return
	}
	done := t.repairsDone(p)
	for i := range trtRepairs {
		if done&trtRepairs[i].bit == 0 {
			sender.SendVarbit(trtRepairs[i].varbit, 1)
		}
	}
}

// ---- tracking and the cave ----

func (t *troubledTortugans) inspectMonument(p *game.Player) bool {
	stage := t.stage(p)
	if stage < trtStageTracking || stage > trtStageGryphonDead || t.quest.IsComplete(p) {
		return false
	}
	if t.trail(p) == 0 && stage < trtStageTrailFound {
		p.SetAttribute(trtAttrTrail, 1)
		t.quest.SetStage(p, trtStageTrailFound)
		t.syncProgressVarbits(p)
		p.SendMessage("You notice a set of tracks leading west from the monument.")
		return true
	}
	p.SendMessage("You can't see any more tracks here.")
	return true
}

func (t *troubledTortugans) inspectTerrain(p *game.Player, objectID int) bool {
	stage := t.stage(p)
	if stage < trtStageTrailFound || stage > trtStageGryphonDead || t.quest.IsComplete(p) {
		return false
	}
	kind := "rockslide"
	if trtTrackPlants[objectID] {
		kind = "plant"
	}
	trail := t.trail(p)
	t.mu.Lock()
	if trail >= 1 && trail < trtTrailSteps {
		p.SetAttribute(trtAttrTrail, trail+1)
		t.trackingAnswer[p] = kind
	} else {
		t.trackingAnswer[p] = "none"
	}
	t.mu.Unlock()
	if trail >= 1 && trail < trtTrailSteps {
		if trail+1 >= trtTrailSteps {
			t.quest.SetStage(p, trtStageUnblockCave)
		}
		t.syncProgressVarbits(p)
	}
	t.rt.startTranscript(p, trtElderKorelNPC, trtPage, trtVTerrain, nil)
	return true
}

func (t *troubledTortugans) unblockCave(p *game.Player) bool {
	if t.quest.IsComplete(p) {
		return false
	}
	stage := t.stage(p)
	if stage >= trtStageCaveOpen {
		return false
	}
	if stage < trtStageTrailFound || t.trail(p) < trtTrailSteps {
		t.rt.startTranscript(p, trtElderKorelNPC, trtPage, trtVEastCave, nil)
		return true
	}
	if !trtHasAxe(p) {
		p.SendMessage("You need an axe to clear the path.")
		return true
	}
	t.mu.Lock()
	t.cavePrompt[p] = true
	t.mu.Unlock()
	t.rt.startTranscript(p, trtElderKorelNPC, trtPage, trtVCave, nil)
	return true
}

func (t *troubledTortugans) enterCave(p *game.Player) bool {
	if t.stage(p) < trtStageCaveOpen || t.quest.IsComplete(p) {
		return false
	}
	t.spawnCaveGryphon(p)
	p81Move(p, trtCaveEntry)
	return true
}

// ---- spawns ----

func (t *troubledTortugans) trackedNPC(m map[*game.Player]*game.NPC, p *game.Player) *game.NPC {
	t.mu.Lock()
	defer t.mu.Unlock()
	return m[p]
}

func (t *troubledTortugans) setTracked(m map[*game.Player]*game.NPC, p *game.Player, npc *game.NPC) {
	t.mu.Lock()
	if npc == nil {
		delete(m, p)
	} else {
		m[p] = npc
	}
	t.mu.Unlock()
}

func (t *troubledTortugans) removeTracked(m map[*game.Player]*game.NPC, p *game.Player) {
	npc := t.trackedNPC(m, p)
	t.setTracked(m, p, nil)
	if npc != nil {
		t.detachFromArea(npc)
		t.api.RemoveNpc(npc)
	}
}

func (t *troubledTortugans) ensureIslandTortugan(p *game.Player) {
	if t.quest.IsComplete(p) || t.stage(p) >= trtStageArrived {
		return
	}
	if existing := t.trackedNPC(t.islandNPC, p); existing != nil && existing.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(t.api, trtIslandRawNPC, trtIslandSpawn, p); npc != nil {
		t.setTracked(t.islandNPC, p, npc)
	}
}

func (t *troubledTortugans) spawnCaveGryphon(p *game.Player) {
	if stage := t.stage(p); stage >= trtStageCaveOpen && stage < trtStageGryphonFight {
		t.quest.SetStage(p, trtStageGryphonFight)
	}
	if existing := t.trackedNPC(t.caveGryphon, p); existing != nil && existing.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(t.api, trtGryphonNPC, trtCaveGryphonAt, p); npc != nil {
		t.setTracked(t.caveGryphon, p, npc)
	}
}

func (t *troubledTortugans) addToPlayerArea(p *game.Player, npc *game.NPC) {
	if npc == nil || p == nil {
		return
	}
	if area := p.PrivateArea(); area != nil {
		area.Add(npc)
	}
}

func (t *troubledTortugans) detachFromArea(npc *game.NPC) {
	if npc != nil {
		if area := npc.PrivateArea(); area != nil {
			area.Detach(npc)
		}
	}
}

func (t *troubledTortugans) spawnShellbane(p *game.Player, onboard bool) *game.NPC {
	if existing := t.trackedNPC(t.shellbane, p); existing != nil && existing.IsRegistered() {
		return existing
	}
	at := trtShellbaneAt
	if onboard {
		loc := p.Location()
		at = game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}
	}
	npc := p81SpawnOwner(t.api, trtShellbaneNPC, at, p)
	if npc != nil {
		if onboard {
			t.addToPlayerArea(p, npc)
		}
		t.setTracked(t.shellbane, p, npc)
	}
	return npc
}

func (t *troubledTortugans) spawnBoatFloopa(p *game.Player) {
	if existing := t.trackedNPC(t.boatFloopa, p); existing != nil && existing.IsRegistered() {
		return
	}
	npc := t.api.SpawnNpc(trtBoatFloopaNPC, p.Location(), p)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(2)
		}
		t.addToPlayerArea(p, npc)
		t.setTracked(t.boatFloopa, p, npc)
	}
}

func (t *troubledTortugans) removeBoatFloopa(p *game.Player) { t.removeTracked(t.boatFloopa, p) }
func (t *troubledTortugans) removeDockFloopa(p *game.Player) { t.removeTracked(t.dockFloopa, p) }

func (t *troubledTortugans) spawnDockFloopa(p *game.Player) {
	if existing := t.trackedNPC(t.dockFloopa, p); existing != nil && existing.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(t.api, trtDockFloopaNPC, trtDockSpawn, p); npc != nil {
		t.setTracked(t.dockFloopa, p, npc)
	}
}

// ---- sailing legs ----

func trtSailingPlayer(payload any) (*game.Player, string, *game.Boat) {
	switch event := payload.(type) {
	case *game.SailingBoardedPayload:
		if event != nil {
			return event.Player, "", event.Boat
		}
	case *game.SailingLeftPayload:
		if event != nil {
			return event.Player, string(event.Reason), event.Boat
		}
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		reason, _ := event["reason"].(string)
		boat, _ := event["boat"].(*game.Boat)
		return p, reason, boat
	}
	return nil, "", nil
}

func (t *troubledTortugans) handleBoarded(payload any) {
	p, _, _ := trtSailingPlayer(payload)
	if p == nil || t.quest.IsComplete(p) {
		return
	}
	stage := t.stage(p)
	if stage >= trtStageSailing && stage < trtStageDisembarked {
		t.removeTracked(t.islandNPC, p)
		if stage == trtStageSailing {
			t.quest.SetStage(p, trtStageArrived)
		}
		t.spawnBoatFloopa(p)
		return
	}
	if stage == trtStagePearlBriefed {
		t.startPearlApproachWatch(p)
	}
}

func (t *troubledTortugans) handleLeft(payload any) {
	p, reason, boat := trtSailingPlayer(payload)
	if p == nil || reason != "disembark" || t.quest.IsComplete(p) {
		return
	}
	t.removeBoatFloopa(p)
	stage := t.stage(p)
	tile := t.worldTile(p)
	if boat != nil {
		tile = game.Location{X: boat.FineX / trtFinePerTile, Y: boat.FineY / trtFinePerTile}
	}
	if stage == trtStageArrived && trtDistance(tile, trtConchDocks) <= 40 {
		t.quest.SetStage(p, trtStageDisembarked)
		t.spawnDockFloopa(p)
		return
	}
	if stage == trtStagePearlBriefed && trtDistance(tile, trtPearlMooring) <= trtPearlApproach {
		t.stopPearlApproachWatch(p)
		t.startPearlCutscene(p)
		return
	}
	if stage == trtStagePearlArrived && trtDistance(tile, trtPearlMooring) <= 40 {
		boss := t.trackedNPC(t.shellbane, p)
		if boss != nil && boss.CurrentHitpoints() > 0 {
			hitpoints := boss.CurrentHitpoints()
			t.removeTracked(t.shellbane, p)
			if moved := t.spawnShellbane(p, false); moved != nil {
				moved.SetHitpoints(hitpoints)
			}
			t.scheduleShellbaneSpecials(p)
		}
	}
}

// ---- the Little Pearl ----

func (t *troubledTortugans) actors(p *game.Player) *trtPearlActors {
	t.mu.Lock()
	defer t.mu.Unlock()
	actors := t.pearlActors[p]
	if actors == nil {
		actors = &trtPearlActors{}
		t.pearlActors[p] = actors
	}
	return actors
}

func (t *troubledTortugans) spawnPearlActors(p *game.Player) *trtPearlActors {
	actors := t.actors(p)
	place := func(current **game.NPC, id int, at game.Location) {
		if *current != nil && (*current).IsRegistered() {
			return
		}
		*current = p81SpawnOwner(t.api, id, at, p)
	}
	t.mu.Lock()
	place(&actors.korel, trtPearlKorelNPC, trtPearlKorelAt)
	place(&actors.hubber, trtPearlHubberNPC, trtPearlHubberAt)
	place(&actors.root, trtPearlRootNPC, trtPearlRootAt)
	t.mu.Unlock()
	return actors
}

func (t *troubledTortugans) clearPearlActors(p *game.Player) {
	t.mu.Lock()
	actors := t.pearlActors[p]
	delete(t.pearlActors, p)
	t.mu.Unlock()
	if actors == nil {
		return
	}
	for _, npc := range []*game.NPC{actors.korel, actors.hubber, actors.root, actors.sailor} {
		if npc != nil {
			t.detachFromArea(npc)
			t.api.RemoveNpc(npc)
		}
	}
}

func (t *troubledTortugans) transformPearlKorel(p *game.Player) {
	actors := t.actors(p)
	t.mu.Lock()
	korel := actors.korel
	t.mu.Unlock()
	if korel != nil && korel.IsRegistered() {
		korel.SetNpcTransformationID(trtPearlKorelDone)
	}
}

func (t *troubledTortugans) nearPearl(p *game.Player) bool {
	return trtDistance(t.worldTile(p), trtPearlMooring) <= 40
}

func (t *troubledTortugans) nearPearlMooring(p *game.Player) bool {
	return trtDistance(t.worldTile(p), trtPearlMooring) <= trtPearlApproach
}

func (t *troubledTortugans) shellbaneFightActive(p *game.Player, boss *game.NPC) bool {
	return boss != nil && boss.IsRegistered() &&
		t.stage(p) == trtStagePearlArrived && !t.quest.IsComplete(p) &&
		t.nearPearl(p) && p.Skills().CurrentLevel(game.SkillHitpoints) > 0
}

func trtShieldDamage(kind string, shielded bool) int {
	if shielded {
		switch kind {
		case "whirlwind", "ranged":
			return 2
		default:
			return 1
		}
	}
	switch kind {
	case "whirlwind", "ranged":
		return 6
	default:
		return 4
	}
}

func (t *troubledTortugans) hasShield(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.CapeSlot).ID() == trtShieldItem
}

func (t *troubledTortugans) applyBossHit(p *game.Player, kind string, shielded bool) {
	if shielded {
		p.PerformAnimation(trtShieldBlockAnim, 0)
	}
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(trtShieldDamage(kind, shielded), game.HitMaskRed),
		})
	}
}

func (t *troubledTortugans) shellbaneSpecial(p *game.Player, boss *game.NPC, kind string) {
	if !t.shellbaneFightActive(p, boss) {
		return
	}
	anims := map[string]int{"whirlwind": 12555, "ranged": 12554, "spit": 12553}
	boss.PerformAnimation(anims[kind], 0)
	shielded := t.hasShield(p)
	at := p.Location()
	if kind == "whirlwind" {
		p.SendMessage("The gryphon aggressively flaps its wings...")
	}
	delay := 2
	if kind == "spit" {
		delay = 3
	}
	key := new(int)
	t.scenes.Later(key, delay, func() {
		if !t.shellbaneFightActive(p, boss) {
			return
		}
		switch kind {
		case "spit":
			now := p.Location()
			if now.X == at.X && now.Y == at.Y {
				t.applyBossHit(p, kind, shielded)
			} else {
				p.SendMessage("You move clear of the gryphon's spit.")
			}
		case "whirlwind":
			if trtDistance(p.Location(), boss.Location()) <= 2 {
				t.applyBossHit(p, kind, shielded)
			} else {
				p.SendMessage("You stand clear of the gryphon's whirlwind.")
			}
		default:
			t.applyBossHit(p, kind, shielded)
		}
	})
}

func (t *troubledTortugans) scheduleShellbaneSpecials(p *game.Player) {
	t.mu.Lock()
	if t.fightKeys[p] != nil {
		t.mu.Unlock()
		return
	}
	key := new(int)
	t.fightKeys[p] = key
	t.mu.Unlock()
	var tick func()
	tick = func() {
		t.mu.Lock()
		current := t.fightKeys[p] == key
		t.mu.Unlock()
		if !current {
			return
		}
		boss := t.trackedNPC(t.shellbane, p)
		if !t.shellbaneFightActive(p, boss) {
			t.mu.Lock()
			delete(t.fightKeys, p)
			t.mu.Unlock()
			return
		}
		actors := t.actors(p)
		t.mu.Lock()
		cast := []*game.NPC{actors.korel, actors.hubber, actors.root}
		t.mu.Unlock()
		for _, npc := range cast {
			if npc != nil {
				npc.PerformAnimation(trtStaffAnim, 0)
			}
		}
		kinds := []string{"whirlwind", "ranged", "spit"}
		t.shellbaneSpecial(p, boss, kinds[rand.IntN(len(kinds))])
		t.scenes.Later(key, trtSpecialTicks, tick)
	}
	t.scenes.Later(key, trtSpecialTicks, tick)
}

func (t *troubledTortugans) cancelKey(m map[*game.Player]*int, p *game.Player) {
	t.mu.Lock()
	key := m[p]
	delete(m, p)
	t.mu.Unlock()
	if key != nil {
		if tasks := t.rt.taskManager(); tasks != nil {
			tasks.CancelTasks(key)
		}
	}
}

func (t *troubledTortugans) endPearlCutscene(p *game.Player) {
	t.mu.Lock()
	delete(t.cutscenes, p)
	t.mu.Unlock()
	t.cancelKey(t.cameraKeys, p)
	t.scenes.CloseFade(p)
	if sender := trtSenderOf(p); sender != nil {
		sender.SendCameraUnlock(false)
		sender.SendCameraReset()
	}
	t.scenes.Controls(p, false, true)
}

func (t *troubledTortugans) stopPearlFight(p *game.Player) {
	t.cancelKey(t.fightKeys, p)
	t.endPearlCutscene(p)
	t.clearPearlActors(p)
}

func (t *troubledTortugans) beginPearlAssault(p *game.Player) {
	stage := t.stage(p)
	if stage < trtStagePearlBriefed || t.quest.IsComplete(p) {
		return
	}
	if stage == trtStagePearlBriefed {
		t.quest.SetStage(p, trtStagePearlArrived)
	}
	t.spawnShellbane(p, t.aboard(p))
	t.spawnPearlActors(p)
	t.scheduleShellbaneSpecials(p)
	t.mu.Lock()
	_, filming := t.cameraKeys[p]
	var key *int
	if !filming {
		key = new(int)
		t.cameraKeys[p] = key
	}
	t.mu.Unlock()
	if key != nil {
		t.scenes.Fade(p, false)
		t.playPearlCamera(p, key)
	}
}

func (t *troubledTortugans) playPearlCamera(p *game.Player, key *int) {
	sender := trtSenderOf(p)
	camera := func(move, look CameraTile) {
		t.scenes.Camera(p, move, look, DefaultCameraRates)
	}
	camera(CameraTile{3336, 2207, 1024}, CameraTile{3336, 2192, 1023})
	if sender != nil {
		for axis := 0; axis < 5; axis++ {
			sender.SendCameraShake(axis, 0, 0, 0)
		}
	}
	rotate := func(x, y, height, cycles int) {
		if sender == nil {
			return
		}
		if packet, err := protocol.EncodeCameraRotateToCoordinate(
			x, y, height, cycles, protocol.CameraEasingEaseOutSine); err == nil {
			sender.SendPacket(packet)
		}
	}
	timedMove := func(x, y, height, cycles int) {
		if sender != nil {
			sender.SendCameraMoveTo(x, y, height, protocol.CameraMotionCycles(
				cycles, protocol.CameraEasingEaseOutSine, false, true, false))
		}
	}
	live := func() bool {
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.cameraKeys[p] == key
	}
	t.scenes.Later(key, 6, func() {
		if !live() {
			return
		}
		camera(CameraTile{3366, 2232, 1024}, CameraTile{3336, 2197, 1023})
		timedMove(3369, 2225, 1024, 300)
		rotate(3336, 2223, 1023, 300)
	})
	t.scenes.Later(key, 16, func() {
		if live() {
			camera(CameraTile{3372, 2223, 1536}, CameraTile{3367, 2223, 1023})
		}
	})
	t.scenes.Later(key, 21, func() {
		if !live() {
			return
		}
		timedMove(3377, 2228, 1536, 150)
		rotate(3356, 2208, 1023, 150)
	})
	t.scenes.Later(key, 30, func() {
		if !live() {
			return
		}
		t.mu.Lock()
		delete(t.cameraKeys, p)
		t.mu.Unlock()
		t.endPearlCutscene(p)
	})
}

func (t *troubledTortugans) stopPearlApproachWatch(p *game.Player) {
	t.cancelKey(t.approachKeys, p)
}

func (t *troubledTortugans) startPearlApproachWatch(p *game.Player) {
	t.mu.Lock()
	if t.approachKeys[p] != nil {
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	if t.stage(p) != trtStagePearlBriefed || !t.aboard(p) {
		return
	}
	key := new(int)
	t.mu.Lock()
	t.approachKeys[p] = key
	t.mu.Unlock()
	var tick func()
	tick = func() {
		t.mu.Lock()
		current := t.approachKeys[p] == key
		t.mu.Unlock()
		if !current {
			return
		}
		if t.stage(p) != trtStagePearlBriefed || !t.aboard(p) {
			t.mu.Lock()
			delete(t.approachKeys, p)
			t.mu.Unlock()
			return
		}
		if t.nearPearlMooring(p) {
			t.stopPearlApproachWatch(p)
			t.startPearlCutscene(p)
			return
		}
		t.scenes.Later(key, 2, tick)
	}
	t.scenes.Later(key, 2, tick)
}

func (t *troubledTortugans) startPearlCutscene(p *game.Player) {
	t.stopPearlApproachWatch(p)
	t.mu.Lock()
	if t.cutscenes[p] {
		t.mu.Unlock()
		return
	}
	t.cutscenes[p] = true
	t.mu.Unlock()
	t.quest.SetStage(p, trtStagePearlArrived)
	t.scenes.Controls(p, true, true)
	t.scenes.Fade(p, true)
	sailor := p81SpawnOwner(t.api, trtPearlSailorNPC, p.Location(), p)
	t.addToPlayerArea(p, sailor)
	actors := t.actors(p)
	t.mu.Lock()
	actors.sailor = sailor
	t.mu.Unlock()
	key := new(int)
	t.scenes.Later(key, 3, func() {
		t.mu.Lock()
		live := t.cutscenes[p]
		t.mu.Unlock()
		if !live {
			return
		}
		t.rt.startTranscript(p, trtPearlSailorNPC, trtPage, trtVPearlArrive, sailor)
		t.scenes.Later(key, 1, func() {
			t.mu.Lock()
			live := t.cutscenes[p]
			t.mu.Unlock()
			boss := t.trackedNPC(t.shellbane, p)
			if live && (boss == nil || !boss.IsRegistered()) {
				t.beginPearlAssault(p)
			}
		})
	})
}

func (t *troubledTortugans) handlePearlZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if t.quest.IsComplete(p) {
		return
	}
	if t.stage(p) == trtStageShellbaneDead && t.nearPearl(p) {
		t.spawnPearlActors(p)
		t.transformPearlKorel(p)
		return
	}
	if t.stage(p) == trtStagePearlArrived && !t.aboard(p) && t.nearPearl(p) {
		boss := t.trackedNPC(t.shellbane, p)
		if boss == nil || !boss.IsRegistered() {
			t.beginPearlAssault(p)
		} else {
			t.scheduleShellbaneSpecials(p)
		}
	}
}

func (t *troubledTortugans) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if event.NpcID == trtGryphonNPC && t.trackedNPC(t.caveGryphon, p) == event.NPC {
		t.setTracked(t.caveGryphon, p, nil)
		if t.stage(p) == trtStageGryphonFight {
			t.quest.SetStage(p, trtStageGryphonDead)
		}
		return
	}
	if event.NpcID == trtShellbaneNPC && t.trackedNPC(t.shellbane, p) == event.NPC {
		t.stopPearlApproachWatch(p)
		t.detachFromArea(event.NPC)
		t.setTracked(t.shellbane, p, nil)
		t.cancelKey(t.fightKeys, p)
		t.endPearlCutscene(p)
		if t.stage(p) == trtStagePearlArrived {
			t.quest.SetStage(p, trtStageShellbaneDead)
		}
		t.transformPearlKorel(p)
	}
}

// ---- progress varbits, spawns, lifecycle ----

func (t *troubledTortugans) giveShield(p *game.Player) {
	if p81Has(p, trtShieldItem, 1) || p81FreeSlots(p) < 1 {
		return
	}
	p81Give(p, trtShieldItem, 1)
	p.SetAttribute(trtAttrFreeShield, true)
	t.syncProgressVarbits(p)
}

func (t *troubledTortugans) syncProgressVarbits(p *game.Player) {
	sender := trtSenderOf(p)
	if sender == nil {
		return
	}
	stage := t.stage(p)
	done := t.repairsDone(p)
	repairsActive := stage >= trtStageRepairsGiven
	trail := t.trail(p)
	if t.quest.IsComplete(p) {
		trail = 0
	}
	for i := range trtRepairs {
		value := 0
		if done&trtRepairs[i].bit != 0 {
			value = 2
		} else if repairsActive {
			value = 1
		}
		sender.SendVarbit(trtRepairs[i].varbit, value)
	}
	for step, varbit := range trtTrailVarbits {
		value := 0
		if trail > step {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
	shield := 0
	if t.freeShield(p) {
		shield = 1
	}
	sender.SendVarbit(trtFreeShieldVarb, shield)
}

func (t *troubledTortugans) registerGroundSpawns(p *game.Player, spawns []trtSpawn) {
	manager := t.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	for _, spawn := range spawns {
		at := game.Location{X: spawn.x, Y: spawn.y, Z: 0}
		if manager.GetGroundItem(p.Username, spawn.itemID, at) != nil {
			continue
		}
		ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, at,
			spawn.itemID, 1, nil, false, -1, false, nil)
		ground.SetDespawnDelay(trtFloorDespawn)
		manager.Register(ground)
	}
}

func (t *troubledTortugans) ensureMaterialSpawns(p *game.Player) {
	if t.quest.IsComplete(p) {
		return
	}
	stage := t.stage(p)
	if stage >= trtStageStarted && stage < trtStageFloopaMet {
		t.registerGroundSpawns(p, trtSeaweedSpawns)
	}
	if stage >= trtStageRepairsGiven && stage < trtStageRepairsDone {
		t.registerGroundSpawns(p, trtMaterialSpawns)
	}
}

// migrateStage moves the old 1-33 ladder to the captured 2-44.
func (t *troubledTortugans) migrateStage(p *game.Player) {
	if p81Flag(p, trtAttrStageV2) {
		return
	}
	p81SetFlag(p, trtAttrStageV2, true)
	legacy := t.stage(p)
	if legacy == 0 {
		return
	}
	mapped := map[int]int{
		1: 2, 2: 4, 3: 6, 4: 12, 5: 13, 6: 16, 7: 18, 8: 20,
		22: 22, 24: 24, 27: 28, 28: 32, 29: 34, 30: 36, 31: 38,
		32: 40, 33: 44,
	}
	if value, ok := mapped[legacy]; ok {
		t.quest.SetStage(p, value)
	}
}

func (t *troubledTortugans) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	t.migrateStage(p)
	t.rt.refreshQuestList(p, false)
	t.syncProgressVarbits(p)
	t.ensureIslandTortugan(p)
	t.ensureMaterialSpawns(p)
	if sender := trtSenderOf(p); sender != nil {
		sender.SendVarbit(trtCutsceneVarbit, 0)
	}
	switch stage := t.stage(p); {
	case stage == trtStageArrived:
		if t.aboard(p) {
			t.spawnBoatFloopa(p)
		} else if t.nearConch(p) {
			t.quest.SetStage(p, trtStageDisembarked)
			t.spawnDockFloopa(p)
		}
	case stage == trtStageDisembarked:
		t.spawnDockFloopa(p)
	case stage == trtStagePearlArrived && t.nearPearl(p):
		t.beginPearlAssault(p)
	case stage == trtStageShellbaneDead && t.nearPearl(p):
		t.spawnPearlActors(p)
		t.transformPearlKorel(p)
	case stage == trtStagePearlBriefed && t.aboard(p):
		if t.nearPearlMooring(p) {
			t.startPearlCutscene(p)
		} else {
			t.startPearlApproachWatch(p)
		}
	}
}

func (t *troubledTortugans) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		t.syncProgressVarbits(p)
	}
}

func (t *troubledTortugans) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	t.removeTracked(t.islandNPC, p)
	t.removeBoatFloopa(p)
	t.removeDockFloopa(p)
	t.stopPearlApproachWatch(p)
	t.removeTracked(t.caveGryphon, p)
	t.removeTracked(t.shellbane, p)
	t.stopPearlFight(p)
	if sender := trtSenderOf(p); sender != nil {
		sender.SendVarbit(trtCutsceneVarbit, 0)
	}
	t.mu.Lock()
	delete(t.trackingAnswer, p)
	delete(t.cavePrompt, p)
	t.mu.Unlock()
}

// ---- journal and rewards ----

func (t *troubledTortugans) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= trtStageComplete:
		return []string{
			"<str>I helped Floopa get home and repaid the village's kindness by</str>",
			"<str>repairing the gryphon damage and killing the gryphon in its lair.</str>",
			"<str>I helped Elder Korel defend the Little Pearl and told him about</str>",
			"<str>the strange ship with red sails.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= trtStageLeavingPearl:
		return []string{
			"<str>I killed the Shellbane gryphon and told Elder Korel about the</str>",
			"<str>strange ship with red sails.</str>",
			"",
			"I should return to <col=800000>Elder Raley</col> and <col=800000>Floopa</col> on the Great Conch.",
		}
	case stage >= trtStageShellbaneDead:
		return []string{
			"<str>I helped kill the gryphon on the Little Pearl.</str>",
			"",
			"I should talk to <col=800000>Elder Korel</col> about the strange ship.",
		}
	case stage >= trtStagePearlArrived:
		return []string{
			"<str>I reached the Little Pearl and saw a strange ship with red sails</str>",
			"<str>sailing away.</str>",
			"",
			"I should help deal with the <col=800000>gryphon</col>.",
		}
	case stage >= trtStagePearlBriefed:
		return []string{
			"<str>Another gryphon is attacking the Little Pearl, where the tortugans</str>",
			"<str>lay their eggs.</str>",
			"",
			"I should get a <col=800000>shield</col> from <col=800000>Elder Blunn</col> in the market",
			"and sail to the <col=800000>Little Pearl</col> south east of the Conch.",
		}
	case stage >= trtStageGryphonDead:
		return []string{
			"<str>I dealt with the Gryphon in its lair.</str>",
			"",
			"I should return to <col=800000>Elder Raley</col> and let him know.",
		}
	case stage >= trtStageCaveOpen:
		return []string{
			"<str>I cleared the growth blocking the cave entrance.</str>",
			"",
			"I should head inside and deal with the <col=800000>Gryphon</col>.",
		}
	case stage >= trtStageUnblockCave:
		return []string{
			"<str>I followed the gryphon's tracks to a blocked cave entrance.</str>",
			"",
			"I should clear the growth with an <col=800000>axe</col>.",
		}
	case stage >= trtStageTrailFound:
		return []string{
			"<str>I found the gryphon's tracks in the middle of town.</str>",
			"",
			"I should follow the trail to its lair.",
		}
	case stage >= trtStageTracking:
		return []string{
			"<str>I offered to track down the gryphon.</str>",
			"",
			"I should pick up its trail somewhere in the middle of town.",
		}
	case stage >= trtStageRepairsDone:
		return []string{
			"<str>I helped Raley by repairing the damage around town.</str>",
			"",
			"I should see if <col=800000>Elder Raley</col> needs help with anything else.",
		}
	case stage >= trtStageRepairsGiven:
		return []string{
			"<str>Raley gave me a list of repairs detailing the work to do.</str>",
			"",
			"I need <col=800000>jatoba logs</col>, <col=800000>sea shells</col> and",
			"<col=800000>tortugan scutes</col> to repair the damaged spots around town.",
		}
	case stage >= trtStageKorelTalked:
		return []string{
			"<str>I took Floopa to the Great Conch, where Elder Korel met us.</str>",
			"<str>He sent her to Elder Raley and allowed me to stay as a tourist.</str>",
			"",
			"I should check on <col=800000>Floopa</col> at <col=800000>Elder Raley's</col> home in",
			"the south east of the Summer Shore.",
		}
	case stage >= trtStageFloopaMet:
		return []string{
			"<str>I patched up the injured tortugan, who introduced herself as</str>",
			"<str>Floopa, and she agreed to let me take her home.</str>",
			"",
			"I should use my <col=800000>Boat</col> to take Floopa to the Great Conch,",
			"south east of the Remote Island.",
		}
	case stage >= trtStageBandagesMade:
		return []string{
			"<str>I gathered seaweed and a palm leaf and made makeshift bandages.</str>",
			"",
			"I should see how the <col=800000>Injured Tortugan</col> is doing.",
		}
	case stage >= trtStageStarted:
		return []string{
			"<str>I encountered an Injured Tortugan on a Remote Island in the</str>",
			"<str>Unquiet Ocean.</str>",
			"",
			"Despite her reluctance, I convinced her to let me help. She asked",
			"for <col=800000>bandages</col> made from <col=800000>seaweed</col> and a",
			"<col=800000>palm leaf</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to an <col=800000>Injured Tortugan</col> on a",
		"<col=800000>Remote Island</col> in the Unquiet Ocean.",
		"",
		"I need completion of <col=800000>Pandemonium</col> and level 51 Slayer,",
		"48 Construction, 45 Sailing, 45 Hunter, 40 Woodcutting and",
		"34 Crafting.",
	}
}

func registerTroubledTortugans(rt *runtime, api *plugins.Api) *troubledTortugans {
	t := &troubledTortugans{
		rt: rt, api: api, scenes: NewQuestScenes(api, SceneOptions{}),
		trackingAnswer: map[*game.Player]string{},
		cavePrompt:     map[*game.Player]bool{},
		islandNPC:      map[*game.Player]*game.NPC{},
		caveGryphon:    map[*game.Player]*game.NPC{},
		shellbane:      map[*game.Player]*game.NPC{},
		boatFloopa:     map[*game.Player]*game.NPC{},
		dockFloopa:     map[*game.Player]*game.NPC{},
		pearlActors:    map[*game.Player]*trtPearlActors{},
		fightKeys:      map[*game.Player]*int{},
		cutscenes:      map[*game.Player]bool{},
		cameraKeys:     map[*game.Player]*int{},
		approachKeys:   map[*game.Player]*int{},
	}
	api.PersistAttribute(trtAttrRepairs, 0)
	api.PersistAttribute(trtAttrTrail, 0)
	api.PersistAttribute(trtAttrFreeShield, false)
	api.PersistAttribute(trtAttrStageV2, false)
	t.quest = rt.registerQuest(api, QuestDef{
		Key: "troubled_tortugans", Name: "Troubled Tortugans",
		VarpID: trtVarp, HasVarp: true,
		VarbitID: trtVarbitStage, HasVarbit: true,
		StartedValue: intPtr(trtStageStarted), CompletionValue: intPtr(trtStageComplete),
		QuestPoints:        1,
		CompletionJingleID: intPtr(152),
		ScrollItemID:       intPtr(trtSeaShellItem),
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: trtSailingRewardXP, Label: "Sailing"},
			{SkillID: game.SkillSlayer, Amount: trtSlayerRewardXP, Label: "Slayer"},
		},
		OtherRewards: []string{"Great Conch Access"},
		RewardOrder:  []string{"other", "xp"},
		BuildJournal: t.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillSailing, trtSailingRewardXP)
			p.Skills().AddExperiences(game.SkillSlayer, trtSlayerRewardXP)
		},
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnItemOnItem(t.handleItemOnItem, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnNpc(t.handleItemOnNpc, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnObjectInteraction(t.handleObject)
	api.OnNpcDeath(t.handleNpcDeath)
	api.OnZoneEnter(trtPearlZone.pluginZone(), t.handlePearlZoneEnter)
	api.OnCustomEvent("sailing:boarded", t.handleBoarded)
	api.OnCustomEvent("sailing:left", t.handleLeft)
	api.OnPlayerLogin(t.handleLogin)
	api.OnPlayerLogout(t.handleLogout)
	api.OnCustomEvent("player:bootstrap-complete", t.handleBootstrap)
	return t
}
