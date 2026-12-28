package quests

import (
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Making Friends with My Arm (members), ported from
// MakingFriendsWithMyArm.Quest.js (1,503 lines).
//
// Transcript page: "Making Friends with My Arm" (35 named
// variants). Every word played comes from that page; the
// optional post-quest hand-in to Burntmeat replays
// "standard-dialogue-after-making-friends-with-my-arm-and-delivering-fire-notes"
// from the "Burntmeat" page.
//
// Stages (varbit 6528 "my2arm_status", varp 1785
// "my2arm_perm_1"; RuneLite's quest dbrow - table 0 row 91
// - stores started 2 / complete 200, and QuestHelper's
// MakingFriendsWithMyArm step map pins the in-progress
// values): 0 not started, 5 agreed to help Burntmeat
// (Wolfbone describes the sea route), 10 My Arm asked to
// meet at Larry's boat, 20 My Arm arrived, frightening
// Larry, 25 Larry agreed to lend the boat, 30/35 sailed to
// Weiss / reached the coast, 40/41 searched the wreck
// (rope, pickaxe) / rope tied to the tree, 45 spoken to
// Boulder, 50 squeezed through the broken fence, 60
// descended the hole into the cave, 65/70 crossed the
// water / stepping stone path made, 76 cave exit mined
// (the entrance loc transform turns clear at 76+), 80 met
// Mother and heard the tribe out, 85 learned the Wise Old
// Man plan from My Arm outside, 110 asked the Wise Old
// Man for the favour, 120 he asked for a mahogany coffin
// and a reduced cadava potion, 122 coffin built, 127
// potion received from the Apothecary, 132 coffin and
// potion ready together, 135 the Wise Old Man drank the
// potion and is in the coffin, 140 gave the coffin to My
// Arm (the "corpse" shown to Mother), 145 thrown into the
// Weiss prison, 150 Odd Mushroom dies; Snowflake wants
// revenge, 155/160 Don't Know What attacks / is killed,
// 165/170 bucket filled / Fire of Domination doused, 175
// Mother killed and Snowflake becomes leader (the
// wedding), 178/180 the Wise Old Man leaves / Snowflake
// asks for goat dung, 185 goat dung picked up, 190 dung
// handed over; Weiss fire notes received, 195 Weiss fire
// notes read, 200 quest complete.
//
// Source: OSRS Wiki quest page + transcript, QuestHelper's
// makingfriendswithmyarm helper for the stage values, and
// the cache dump for the loc/NPC ids.
//
// Gaps / approximations (upstream's own, kept):
//   - The instanced sneak through Weiss, the rockslide
//     agility rolls, the swimming evade minigame and the
//     boss AI are not simulated: object interactions move
//     the player and advance the stage, and the
//     "fails/succeeds to hide" prose conditions always
//     answer that the player hid successfully.
//   - Using the rope auto-climbs to the ledge; the cache's
//     ropetrail multi only exposes its Climb option once
//     varbit 6528 reaches a later value.
//   - Coffin construction is triggered by using a
//     plank/cloth on the coffin multi (33332); the client
//     shows the wiki hotspot transform from varbit 6536.
//   - Wolfbone speaks with Burntmeat's chathead (the
//     transcript variant is flat and Wolfbone has no
//     static spawn in this build).
//   - Wolfbone's burnt-meat reward for the post-quest note
//     hand-in is not given (the transcript does not show
//     it) and the reward scroll uses the runtime's standard
//     wording rather than the quest's "You have Made
//     Friends with My Arm!".
//   - The fight with Mother starts by dousing the Fire of
//     Domination; the prison escort upstairs is a move
//     rather than a walk.
//
// Go seams named: the coastal boat multiloc is matched by
// resolving its gameval names (peng_boat_rell /
// peng_boat_3ops) through the runtime gameval seam;
// unresolved, the boat options fail closed. Larry's
// sailings emit "ferries:travel" (the Sea Slug payload);
// no Go ferries producer answers yet, so the trip is the
// emit alone, as upstream without the Ferries plugin.

const (
	mfwmaPage = "Making Friends with My Arm"

	mfwmaVarp         = 1785
	mfwmaStatusVarbit = 6528
	// varp 1319 bits 18-19 "my2arm_client_coffin": 1
	// hotspot, 2 built, 3 occupied.
	mfwmaCoffinVarbit = 6536

	mfwmaMyArmPrisonNPC    = 8411
	mfwmaMyArmVoiceNPC     = 8411 // chathead for played variants
	mfwmaBurntmeatNPC      = 4157
	mfwmaLarryRellekkaNPC  = 828
	mfwmaBoulderNPC        = 8442
	mfwmaMotherBattleNPC   = 8428
	mfwmaSnowflakeNPC      = 8431
	mfwmaOddMushroomNPC    = 8434
	mfwmaOddMushroomDying  = 8435
	mfwmaDKWBattleNPC      = 8439
	mfwmaWiseOldManSpawn   = 2108
	mfwmaApothecaryNPC     = 5036
	mfwmaSquirrelNPC       = 8464
	mfwmaCaveEntranceBlock = 33193
	mfwmaCaveEntranceClear = 33194
	mfwmaCaveEntranceMulti = 33329
	mfwmaWreckedBoatObj    = 33195
	mfwmaRopetrailMultiObj = 33328
	mfwmaRopeTreeMultiObj  = 33327
	mfwmaRopeTreeObj       = 33186
	mfwmaRopedTreeObj      = 33187
	mfwmaLedgeObj          = 33190
	mfwmaFallenTreeObj     = 33192
	mfwmaFenceObj          = 33219
	mfwmaBrokenFenceObj    = 46817
	mfwmaBrokenFenceMulti  = 46815
	mfwmaHoleObj           = 33227
	mfwmaNarrowGapObj      = 33237
	mfwmaWaterlineHintObj  = 33331
	mfwmaCaveExitBlockObj  = 33247
	mfwmaStepsObj          = 33261
	mfwmaSmellyHoleObj     = 33262
	mfwmaPileOfBucketsObj  = 33309
	mfwmaBarrelOfWaterObj  = 33308
	mfwmaCoffinMultiObj    = 33332
	mfwmaCoffinHotspotObj  = 33263
	mfwmaOccupiedCoffinObj = 33265
	mfwmaGoatPooObj        = 33214
	mfwmaFireOfDomObj      = 33333

	mfwmaRopeItem         = 954
	mfwmaBucketItem       = 1925
	mfwmaBucketWaterItem  = 1929
	mfwmaHammerItem       = 2347
	mfwmaSawItem          = 8794
	mfwmaMahoganyPlank    = 8782
	mfwmaBoltOfClothItem  = 8790
	mfwmaCadavaBerries    = 753
	mfwmaOldMansCoffin    = 22588
	mfwmaReducedCadava    = 22589
	mfwmaGoatDungItem     = 22590
	mfwmaWeissFireNotes   = 22591
	mfwmaBronzePickaxe    = 1265
	mfwmaCoffinPlanks     = 5
	mfwmaCoffinConstrXP   = 715
	mfwmaFiremakingReq    = 66
	mfwmaLarryCoastTileX  = 2708
	mfwmaLarryCoastTileY  = 3732
	mfwmaConditionHidFail = "dkWznb"
	mfwmaConditionHidOK   = "yx4eNy"
	mfwmaConditionNoCad   = "6saERH"
	mfwmaConditionHasCad  = "k5V3WL"
	mfwmaConditionNoDung  = "PPCT01"
	mfwmaConditionHasDung = "weuXow"

	mfwmaActionWolfboneRoute   = "NRWlS-"
	mfwmaActionReachCoast      = "fuVT-O"
	mfwmaActionSnowflakeLeaves = "ghM57Z"
	mfwmaActionHandBerries     = "maJPZY"
	mfwmaActionBrewDuplicate   = "z20Cm6"
	mfwmaActionHandPotion      = "0l5dDl"
	mfwmaActionWOMDrinks       = "s0mVHr"
	mfwmaActionMotherImprisons = "4VR7SQ"
	mfwmaActionPrisonBreak     = "iOToZL"
	mfwmaActionAncientDance    = "zT2GfK"
	mfwmaActionReceiveNotes    = "pKPCCq"
	mfwmaActionQuestComplete   = "d0d9eU"

	mfwmaStageStarted      = 5
	mfwmaStageMyArm        = 10
	mfwmaStageLarry        = 20
	mfwmaStageLarryAgain   = 25
	mfwmaStageSailed       = 30
	mfwmaStageArrived      = 35
	mfwmaStageWreck        = 40
	mfwmaStageRoped        = 41
	mfwmaStageBoulder      = 45
	mfwmaStageSneak        = 50
	mfwmaStageCave         = 60
	mfwmaStageWater        = 65
	mfwmaStageStones       = 70
	mfwmaStageMined        = 76
	mfwmaStageMother       = 80
	mfwmaStagePlan         = 85
	mfwmaStageWOMAsked     = 110
	mfwmaStageWOMTasks     = 120
	mfwmaStageCoffinBuilt  = 122
	mfwmaStagePotion       = 127
	mfwmaStageWOMReady     = 132
	mfwmaStageCoffin       = 135
	mfwmaStageImpress      = 140
	mfwmaStagePrison       = 145
	mfwmaStageOddDied      = 150
	mfwmaStageDKW          = 155
	mfwmaStageDKWDead      = 160
	mfwmaStageFire         = 165
	mfwmaStageFireOut      = 170
	mfwmaStageMotherDead   = 175
	mfwmaStageWOMAfter     = 178
	mfwmaStageSnowflakeAft = 180
	mfwmaStageDung         = 185
	mfwmaStageNotes        = 190
	mfwmaStageNotesRead    = 195
	mfwmaStageComplete     = 200

	mfwmaCoffinBuiltAttr   = "making-friends-with-my-arm:coffin-built"
	mfwmaPotionAttr        = "making-friends-with-my-arm:potion-obtained"
	mfwmaRopeTiedAttr      = "making-friends-with-my-arm:rope-tied"
	mfwmaPlanSeenAttr      = "making-friends-with-my-arm:plan-seen"
	mfwmaClimbWarnedAttr   = "making-friends-with-my-arm:climb-warned"
	mfwmaWaterCrossingsAtt = "making-friends-with-my-arm:water-crossings"
)

var (
	mfwmaMyArmNPCs = map[int]bool{
		742: true, 8411: true, 8412: true, 8413: true,
		8414: true, 8415: true, 8416: true, 8417: true,
	}
	mfwmaLarryNPCs       = map[int]bool{827: true, 828: true, 829: true}
	mfwmaMotherNPCs      = map[int]bool{8425: true, 8426: true, 8427: true}
	mfwmaSnowflakeNPCs   = map[int]bool{8431: true, 8432: true, 8433: true}
	mfwmaOddMushroomNPCs = map[int]bool{
		8434: true, 8435: true, 8436: true, 8437: true,
	}
	mfwmaWiseOldManNPCs = map[int]bool{
		2108: true, 2109: true, 2110: true, 2111: true,
		2112: true, 2113: true, 4306: true, 4307: true,
		8052: true, 8154: true, 8162: true, 8170: true,
		8407: true, 8409: true,
	}
	mfwmaRockslideObjs  = map[int]bool{33184: true, 33185: true, 33191: true}
	mfwmaWatersEdgeObjs = map[int]bool{33238: true, 33239: true}
	mfwmaMotherOfferIDs = map[string]bool{
		"jwPI3l": true, "TI4JoW": true, "lWZF__": true, "s-4tE-": true,
	}
	mfwmaMyArmArrivesActions = map[string]bool{"ab1e9r": true, "kK1f5V": true}
	mfwmaApothecaryBrews     = map[string]bool{"C_sOnO": true, "z20Cm6": true}
	mfwmaLarryCoastBoats     = []string{"peng_boat_rell", "peng_boat_3ops"}
	// Recordings 1767 and 1768 show all three lines; their
	// selection weights are not known.
	mfwmaLarryIcebergLines = []string{
		"Did I ever tell you about this one time...",
		"On the way I'll tell you how I got this great rucksack. I had this paper hat lying around...",
		"On the way I'll tell you how I learned to teleport. Well, this one time I got stuck in a wall...",
	}

	mfwmaWeissArrival = game.Location{X: 2851, Y: 3965, Z: 0}
	mfwmaCliff2       = game.Location{X: 2855, Y: 3964, Z: 0}
	mfwmaCliff3       = game.Location{X: 2856, Y: 3962, Z: 0}
	mfwmaCliff4       = game.Location{X: 2858, Y: 3961, Z: 0}
	mfwmaCliff5       = game.Location{X: 2858, Y: 3958, Z: 0}
	mfwmaAboveWeiss   = game.Location{X: 2858, Y: 3952, Z: 0}
	mfwmaSneak        = game.Location{X: 2887, Y: 3935, Z: 0}
	mfwmaCave         = game.Location{X: 2705, Y: 5795, Z: 0}
	mfwmaWaterWest    = game.Location{X: 2714, Y: 5781, Z: 0}
	mfwmaWaterEast    = game.Location{X: 2733, Y: 5781, Z: 0}
	mfwmaWeissTown    = game.Location{X: 2870, Y: 3936, Z: 0}
	mfwmaThroneRoom   = game.Location{X: 2868, Y: 3933, Z: 0}
	mfwmaPrison       = game.Location{X: 2852, Y: 10333, Z: 0}
	mfwmaPrisonOdd    = game.Location{X: 2852, Y: 10332, Z: 0}
	mfwmaPrisonSnow   = game.Location{X: 2851, Y: 10335, Z: 0}
	mfwmaPrisonMyArm  = game.Location{X: 2849, Y: 10333, Z: 0}
	mfwmaPrisonWOM    = game.Location{X: 2855, Y: 10333, Z: 0}
	mfwmaDKW          = game.Location{X: 2852, Y: 10330, Z: 0}
	mfwmaMotherBattle = game.Location{X: 2873, Y: 3932, Z: 0}
	mfwmaPrisonZone   = &plugins.Zone{MinX: 2830, MaxX: 2858, MinY: 10320, MaxY: 10355, Levels: []int{0}}
)

type makingFriendsWithMyArm struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	offers  map[*game.Player]map[string]bool
	tracked map[*game.Player]map[string]*game.NPC
}

// ---- helpers ----

func mfwmaGive(p *game.Player, itemID, amount int) {
	if !p81Has(p, itemID, amount) {
		p81Give(p, itemID, amount)
	}
}

// hasPickaxe is any pickaxe the player can use, as Mining
// judges them (crystal, infernal, 3rd age... not only
// bronze to rune).
func (m *makingFriendsWithMyArm) hasPickaxe(p *game.Player) bool {
	request := &mining.BestPickaxeRequest{Player: p}
	m.rt.emitEvent("mining:best-pickaxe", request)
	return request.Pickaxe != nil
}

func (m *makingFriendsWithMyArm) isQuestComplete(p *game.Player, key string) bool {
	if key == "" {
		return false
	}
	return k132aQuestComplete(m.rt, p, key)
}

// Wiki: 72 Mining, 68 Agility, 66 Firemaking and 35
// Construction.
var mfwmaSkillRequirements = []struct {
	skill int
	level int
	label string
}{
	{game.SkillMining, 72, "Mining"},
	{game.SkillAgility, 68, "Agility"},
	{game.SkillFiremaking, mfwmaFiremakingReq, "Firemaking"},
	{game.SkillConstruction, 35, "Construction"},
}

func (m *makingFriendsWithMyArm) missingSkillRequirements(p *game.Player) []int {
	var missing []int
	for i, requirement := range mfwmaSkillRequirements {
		if p.Skills().MaxLevel(requirement.skill) < requirement.level {
			missing = append(missing, i)
		}
	}
	return missing
}

func (m *makingFriendsWithMyArm) notifySkillRequirements(p *game.Player) {
	for _, i := range m.missingSkillRequirements(p) {
		requirement := mfwmaSkillRequirements[i]
		p.SendMessage("You need a " + requirement.label + " level of at least " +
			itoa(requirement.level) + " to start this quest.")
	}
}

func (m *makingFriendsWithMyArm) meetsRequirements(p *game.Player) bool {
	if len(m.missingSkillRequirements(p)) > 0 {
		return false
	}
	return m.isQuestComplete(p, "my_arms_big_adventure") &&
		m.isQuestComplete(p, "swan_song") &&
		m.isQuestComplete(p, "cold_war") &&
		m.isQuestComplete(p, "romeo_and_juliet")
}

func (m *makingFriendsWithMyArm) advanceTo(p *game.Player, stage int) {
	if m.quest.GetStage(p) < stage {
		m.quest.SetStage(p, stage)
	}
	m.syncCoffinVarbit(p)
	m.syncPrisonNpcs(p)
}

func (m *makingFriendsWithMyArm) play(p *game.Player, variant string) bool {
	return m.playAs(p, variant, mfwmaMyArmVoiceNPC)
}

func (m *makingFriendsWithMyArm) playAs(p *game.Player, variant string, npcID int) bool {
	return m.rt.startTranscript(p, npcID, mfwmaPage, variant, nil)
}

func (m *makingFriendsWithMyArm) coffinBuilt(p *game.Player) bool {
	return p81Flag(p, mfwmaCoffinBuiltAttr)
}
func (m *makingFriendsWithMyArm) setCoffinBuilt(p *game.Player, v bool) {
	p81SetFlag(p, mfwmaCoffinBuiltAttr, v)
}
func (m *makingFriendsWithMyArm) potionObtained(p *game.Player) bool {
	return p81Flag(p, mfwmaPotionAttr)
}
func (m *makingFriendsWithMyArm) setPotionObtained(p *game.Player, v bool) {
	p81SetFlag(p, mfwmaPotionAttr, v)
}
func (m *makingFriendsWithMyArm) ropeTied(p *game.Player) bool {
	return p81Flag(p, mfwmaRopeTiedAttr)
}
func (m *makingFriendsWithMyArm) setRopeTied(p *game.Player, v bool) {
	p81SetFlag(p, mfwmaRopeTiedAttr, v)
}
func (m *makingFriendsWithMyArm) planSeen(p *game.Player) bool {
	return p81Flag(p, mfwmaPlanSeenAttr)
}
func (m *makingFriendsWithMyArm) setPlanSeen(p *game.Player, v bool) {
	p81SetFlag(p, mfwmaPlanSeenAttr, v)
}
func (m *makingFriendsWithMyArm) climbWarned(p *game.Player) bool {
	return p81Flag(p, mfwmaClimbWarnedAttr)
}
func (m *makingFriendsWithMyArm) setClimbWarned(p *game.Player, v bool) {
	p81SetFlag(p, mfwmaClimbWarnedAttr, v)
}
func (m *makingFriendsWithMyArm) waterCrossings(p *game.Player) int {
	return p81Attr(p, mfwmaWaterCrossingsAtt)
}
func (m *makingFriendsWithMyArm) setWaterCrossings(p *game.Player, v int) {
	p.SetAttribute(mfwmaWaterCrossingsAtt, v)
}

func (m *makingFriendsWithMyArm) resetRunState(p *game.Player) {
	m.setCoffinBuilt(p, false)
	m.setPotionObtained(p, false)
	m.setRopeTied(p, false)
	m.setPlanSeen(p, false)
	m.setClimbWarned(p, false)
	m.setWaterCrossings(p, 0)
	delete(m.offers, p)
	m.clearTracked(p)
	m.syncCoffinVarbit(p)
}

func (m *makingFriendsWithMyArm) startQuest(p *game.Player) {
	if m.quest.GetStage(p) >= mfwmaStageStarted {
		return
	}
	if !m.meetsRequirements(p) {
		m.notifySkillRequirements(p)
		return
	}
	m.resetRunState(p)
	m.advanceTo(p, mfwmaStageStarted)
}

// syncCoffinVarbit: varbit 6536 drives the Draynor coffin
// multi's hotspot/built/occupied states.
func (m *makingFriendsWithMyArm) syncCoffinVarbit(p *game.Player) {
	stage := m.quest.GetStage(p)
	value := 0
	switch {
	case p81Has(p, mfwmaOldMansCoffin, 1) || stage >= mfwmaStagePrison:
		value = 0
	case stage >= mfwmaStageCoffin:
		value = 3
	case m.coffinBuilt(p):
		value = 2
	case stage >= mfwmaStageWOMTasks:
		value = 1
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mfwmaCoffinVarbit, value)
	}
}

// ---- per-player quest spawns (prison cast, the two bosses) ----

func (m *makingFriendsWithMyArm) ensureTracked(p *game.Player, key string, id int, loc game.Location) *game.NPC {
	tracked := m.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		m.tracked[p] = tracked
	}
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		return existing
	}
	delete(tracked, key)
	npc := p81SpawnOwner(m.api, id, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}

func (m *makingFriendsWithMyArm) removeTracked(p *game.Player, key string) {
	tracked := m.tracked[p]
	npc := tracked[key]
	if npc == nil {
		return
	}
	m.api.RemoveNpc(npc)
	delete(tracked, key)
}

func (m *makingFriendsWithMyArm) clearTracked(p *game.Player) {
	for _, npc := range m.tracked[p] {
		m.api.RemoveNpc(npc)
	}
	delete(m.tracked, p)
}

func (m *makingFriendsWithMyArm) syncPrisonNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := m.quest.GetStage(p)
	inPrison := stage >= mfwmaStagePrison && stage < mfwmaStageMotherDead
	if inPrison {
		m.ensureTracked(p, "mfwma:my-arm", mfwmaMyArmPrisonNPC, mfwmaPrisonMyArm)
		m.ensureTracked(p, "mfwma:snowflake", mfwmaSnowflakeNPC, mfwmaPrisonSnow)
		m.ensureTracked(p, "mfwma:wom", mfwmaWiseOldManSpawn, mfwmaPrisonWOM)
		if stage < mfwmaStageOddDied {
			m.ensureTracked(p, "mfwma:odd-mushroom", mfwmaOddMushroomDying, mfwmaPrisonOdd)
		} else {
			m.removeTracked(p, "mfwma:odd-mushroom")
		}
	} else {
		m.removeTracked(p, "mfwma:my-arm")
		m.removeTracked(p, "mfwma:snowflake")
		m.removeTracked(p, "mfwma:wom")
		m.removeTracked(p, "mfwma:odd-mushroom")
	}
	if stage >= mfwmaStageDKW && stage < mfwmaStageDKWDead {
		m.ensureTracked(p, "mfwma:dont-know-what", mfwmaDKWBattleNPC, mfwmaDKW)
	} else {
		m.removeTracked(p, "mfwma:dont-know-what")
	}
	if stage >= mfwmaStageFireOut && stage < mfwmaStageMotherDead {
		m.ensureTracked(p, "mfwma:mother", mfwmaMotherBattleNPC, mfwmaMotherBattle)
	} else {
		m.removeTracked(p, "mfwma:mother")
	}
}

// ---- variant selection ----

// planVariant is My Arm's shared "the Wise Old Man plan"
// scene: the first telling, then the recap.
func (m *makingFriendsWithMyArm) planVariant(p *game.Player) string {
	if !m.planSeen(p) {
		m.setPlanSeen(p, true)
		return "the-wise-dead-man-talking-to-my-arm-snowflake-or-odd-mushroom"
	}
	return "the-wise-dead-man-talking-to-my-arm-snowflake-or-odd-mushroom-talking-to-any-of-them-again"
}

func (m *makingFriendsWithMyArm) myArmVariant(p *game.Player, stage int) string {
	switch {
	case stage < mfwmaStageMyArm:
		m.advanceTo(p, mfwmaStageMyArm)
		return "starting-out-talking-to-my-arm"
	case stage < mfwmaStageLarry:
		return "starting-out-talking-to-my-arm-talking-to-my-arm-again"
	case stage < mfwmaStagePlan:
		return "troll-diplomacy-talking-to-my-arm"
	case stage < mfwmaStageWOMTasks:
		return m.planVariant(p)
	case stage < mfwmaStagePrison:
		if !p81Has(p, mfwmaOldMansCoffin, 1) {
			return m.planVariant(p)
		}
		m.advanceTo(p, mfwmaStageImpress)
		return "the-wise-dead-man-impressing-mother"
	case stage < mfwmaStageMotherDead:
		return "matricide-talking-to-my-arm-snowflake-or-odd-mushroom"
	case stage < mfwmaStageWOMAfter:
		m.advanceTo(p, mfwmaStageWOMAfter)
		return "a-new-leader"
	case stage < mfwmaStageSnowflakeAft:
		m.advanceTo(p, mfwmaStageSnowflakeAft)
		return "a-new-leader-wedding-ceremony"
	case stage < mfwmaStageNotesRead:
		return "a-new-leader-talking-to-snowflake-before-reading-odd-mushroom-s-notes"
	}
	return "a-new-leader-talking-to-snowflake-after-reading-odd-mushroom-s-notes"
}

// ---- NPC Talk-to handlers ----

func (m *makingFriendsWithMyArm) talkToBurntmeat(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if npcID != mfwmaBurntmeatNPC {
		return false
	}
	stage := m.quest.GetStage(p)
	if stage == 0 {
		if !m.meetsRequirements(p) {
			return false // My Arm's Big Adventure/Eadgar still own him
		}
		event.Handled = true
		m.rt.startTranscript(p, npcID, mfwmaPage, "starting-out-talking-to-burntmeat", event.NPC)
		return true
	}
	if stage >= mfwmaStageStarted && !m.quest.IsComplete(p) {
		event.Handled = true
		m.rt.startTranscript(p, npcID, "Burntmeat", "standard-dialogue", event.NPC)
		return true
	}
	if m.quest.IsComplete(p) && p81Has(p, mfwmaWeissFireNotes, 1) {
		event.Handled = true
		p81Delete(p, mfwmaWeissFireNotes, 1)
		m.rt.startTranscript(p, npcID, "Burntmeat",
			"standard-dialogue-after-making-friends-with-my-arm-and-delivering-fire-notes", event.NPC)
		return true
	}
	return false
}

func (m *makingFriendsWithMyArm) talkToMyArm(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaMyArmNPCs[npcID] {
		return false
	}
	// Secrets of the North stages 12-14 own My Arm for its
	// Weiss information scene.
	sotnStage := attrInt(p.GetAttribute("quest.secrets_of_the_north.stage"))
	if sotnStage >= 12 && sotnStage <= 14 {
		return false
	}
	stage := m.quest.GetStage(p)
	if npcID == mfwmaMyArmPrisonNPC {
		// 8411 is My Arm's Big Adventure's spawn id too:
		// only own it in the prison cell.
		if stage < mfwmaStagePrison || stage >= mfwmaStageSnowflakeAft {
			return false
		}
		if p.Location().Y < 10000 {
			return false
		}
		event.Handled = true
		m.rt.startTranscript(p, npcID, mfwmaPage, m.myArmVariant(p, stage), event.NPC)
		return true
	}
	if stage < mfwmaStageStarted || m.quest.IsComplete(p) {
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, m.myArmVariant(p, stage), event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToLarry(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaLarryNPCs[npcID] {
		return false
	}
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageMyArm || m.quest.IsComplete(p) {
		return false
	}
	if npcID != mfwmaLarryRellekkaNPC {
		return false
	}
	var variant string
	switch {
	case stage < mfwmaStageLarry:
		variant = "starting-out-talking-to-larry"
	case stage < mfwmaStageLarryAgain:
		m.advanceTo(p, mfwmaStageLarryAgain)
		variant = "starting-out-talking-to-larry-after-my-arm-arrives"
	case stage >= mfwmaStageCoffin:
		variant = "troll-diplomacy-sailing-to-weiss" // ferry the coffin back to Weiss
	case stage < mfwmaStageArrived:
		m.advanceTo(p, mfwmaStageSailed)
		variant = "troll-diplomacy-sailing-to-weiss"
	default:
		variant = "starting-out-talking-to-larry-after-my-arm-arrives"
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, variant, event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToBoulder(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if npcID != mfwmaBoulderNPC {
		return false
	}
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageArrived || stage >= mfwmaStageBoulder {
		return false
	}
	event.Handled = true
	m.advanceTo(p, mfwmaStageBoulder)
	m.rt.startTranscript(p, npcID, mfwmaPage, "troll-diplomacy-talking-to-boulder", event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToMother(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaMotherNPCs[npcID] {
		return false
	}
	stage := m.quest.GetStage(p)
	var variant string
	switch {
	case stage >= mfwmaStagePrison:
		variant = "matricide-mother-knows-best"
	case stage >= mfwmaStageMother:
		variant = "troll-diplomacy-talking-business-with-mother"
	case stage >= mfwmaStageMined:
		variant = "troll-diplomacy-meeting-with-mother"
	default:
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, variant, event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToSnowflake(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaSnowflakeNPCs[npcID] {
		return false
	}
	stage := m.quest.GetStage(p)
	if m.quest.IsComplete(p) {
		return false
	}
	var variant string
	switch {
	case stage >= mfwmaStageNotesRead:
		variant = "a-new-leader-talking-to-snowflake-after-reading-odd-mushroom-s-notes"
	case stage >= mfwmaStageNotes:
		variant = "a-new-leader-talking-to-snowflake-before-reading-odd-mushroom-s-notes"
	case stage >= mfwmaStageDung:
		variant = "a-new-leader-talking-to-snowflake-again"
	case stage >= mfwmaStageSnowflakeAft:
		m.advanceTo(p, mfwmaStageDung)
		variant = "a-new-leader-wedding-ceremony"
	case stage >= mfwmaStageMotherDead:
		m.advanceTo(p, mfwmaStageSnowflakeAft)
		variant = "a-new-leader"
	case stage >= mfwmaStageDKW:
		return false // Don't Know What, then Mother
	case stage >= mfwmaStageOddDied:
		variant = "matricide-grand-escape"
	case stage >= mfwmaStagePrison:
		m.advanceTo(p, mfwmaStageOddDied)
		variant = "matricide-talking-to-my-arm-snowflake-or-odd-mushroom"
	case stage >= mfwmaStagePlan:
		variant = m.planVariant(p)
	case stage >= mfwmaStageMined:
		variant = "troll-diplomacy-meeting-with-mother"
	default:
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, variant, event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToOddMushroom(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaOddMushroomNPCs[npcID] {
		return false
	}
	stage := m.quest.GetStage(p)
	var variant string
	switch {
	case stage >= mfwmaStagePrison && stage < mfwmaStageOddDied:
		m.advanceTo(p, mfwmaStageOddDied)
		variant = "matricide-talking-to-my-arm-snowflake-or-odd-mushroom"
	case stage >= mfwmaStagePlan && stage < mfwmaStagePrison:
		variant = m.planVariant(p)
	case stage >= mfwmaStageMined && stage < mfwmaStagePlan:
		variant = "troll-diplomacy-meeting-with-mother"
	default:
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, variant, event.NPC)
	return true
}

func mfwmaIsInDraynor(loc game.Location) bool {
	return loc.X >= 3060 && loc.X <= 3120 && loc.Y >= 3220 && loc.Y <= 3280
}

func (m *makingFriendsWithMyArm) talkToWiseOldMan(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if !mfwmaWiseOldManNPCs[npcID] {
		return false
	}
	stage := m.quest.GetStage(p)
	location := p.Location()
	var variant string
	switch {
	case stage >= mfwmaStagePrison && stage < mfwmaStageOddDied:
		if location.Y < 10000 {
			return false
		}
		variant = "matricide-talking-to-the-wise-old-man"
	case stage >= mfwmaStageMotherDead && stage < mfwmaStageSnowflakeAft:
		if location.Y < 3900 || location.Y > 3960 {
			return false
		}
		m.advanceTo(p, mfwmaStageSnowflakeAft)
		variant = "a-new-leader"
	case stage >= mfwmaStagePlan && stage < mfwmaStageWOMAsked:
		if !mfwmaIsInDraynor(location) {
			return false
		}
		m.advanceTo(p, mfwmaStageWOMAsked)
		variant = "the-wise-dead-man-talking-to-the-wise-old-man"
	case stage >= mfwmaStageWOMAsked && stage < mfwmaStageCoffin:
		if !mfwmaIsInDraynor(location) {
			return false
		}
		if m.coffinBuilt(p) && m.potionObtained(p) {
			variant = "the-wise-dead-man-talking-to-the-wise-old-man-after-all-is-prepared"
		} else {
			variant = "the-wise-dead-man-talking-to-the-wise-old-man-talking-to-the-wise-old-man-again"
		}
	default:
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, variant, event.NPC)
	return true
}

func (m *makingFriendsWithMyArm) talkToApothecary(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	if npcID != mfwmaApothecaryNPC {
		return false
	}
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageWOMAsked || stage >= mfwmaStageCoffin || m.potionObtained(p) {
		return false
	}
	event.Handled = true
	m.rt.startTranscript(p, npcID, mfwmaPage, "the-wise-dead-man-talking-to-the-apothecary", event.NPC)
	return true
}

// ---- transcript conditions, choices and stage directions ----

func (m *makingFriendsWithMyArm) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.StepID == "" {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case mfwmaConditionHidFail:
		return p81Answer(false)
	case mfwmaConditionHidOK:
		return p81Answer(true)
	case mfwmaConditionNoCad:
		return p81Answer(!p81Has(p, mfwmaCadavaBerries, 1))
	case mfwmaConditionHasCad:
		return p81Answer(p81Has(p, mfwmaCadavaBerries, 1))
	case mfwmaConditionNoDung:
		return p81Answer(!p81Has(p, mfwmaGoatDungItem, 1))
	case mfwmaConditionHasDung:
		return p81Answer(p81Has(p, mfwmaGoatDungItem, 1))
	}
	if mfwmaMotherOfferIDs[event.StepID] {
		stage := m.quest.GetStage(p)
		if stage >= mfwmaStagePlan && stage < mfwmaStageWOMAsked {
			return p81Answer(true)
		}
		if stage != mfwmaStageMother {
			return p81Answer(false)
		}
		if len(m.offers[p]) < 4 {
			return p81Answer(false)
		}
		m.advanceTo(p, mfwmaStagePlan)
		return p81Answer(true)
	}
	return nil
}

func (m *makingFriendsWithMyArm) handleTranscriptChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.Option == "" {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	if mfwmaMotherNPCs[npcID] && m.quest.GetStage(p) == mfwmaStageMother {
		offers := m.offers[p]
		if offers == nil {
			offers = map[string]bool{}
			m.offers[p] = offers
		}
		offers[option] = true
		return
	}
	if option == "You owe me a favour after the Fishing Colony quest." {
		stage := m.quest.GetStage(p)
		if stage >= mfwmaStagePlan && stage < mfwmaStageWOMTasks {
			m.advanceTo(p, mfwmaStageWOMTasks)
			m.syncCoffinVarbit(p)
		}
		return
	}
	if option == "Yes, I'll take your quest." && npcID == mfwmaBurntmeatNPC {
		m.startQuest(p)
	}
}

func (m *makingFriendsWithMyArm) handleTranscriptAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID
	switch {
	case stepID == mfwmaActionWolfboneRoute:
		m.startQuest(p)
	case mfwmaMyArmArrivesActions[stepID]:
		m.advanceTo(p, mfwmaStageLarry)
	case stepID == mfwmaActionReachCoast:
		m.arriveAtWeiss(p)
	case stepID == mfwmaActionSnowflakeLeaves:
		delete(m.offers, p)
		m.advanceTo(p, mfwmaStageMother)
	case stepID == mfwmaActionHandBerries:
		p81Delete(p, mfwmaCadavaBerries, 1)
	case mfwmaApothecaryBrews[stepID]:
		if stepID == mfwmaActionBrewDuplicate {
			event.Handled = true
		}
		if !m.potionObtained(p) {
			m.setPotionObtained(p, true)
			mfwmaGive(p, mfwmaReducedCadava, 1)
			if m.coffinBuilt(p) {
				m.advanceTo(p, mfwmaStageWOMReady)
			} else {
				m.advanceTo(p, mfwmaStagePotion)
			}
		}
	case stepID == mfwmaActionHandPotion:
		p81Delete(p, mfwmaReducedCadava, 1)
	case stepID == mfwmaActionWOMDrinks:
		m.advanceTo(p, mfwmaStageCoffin)
		m.syncCoffinVarbit(p)
	case stepID == mfwmaActionMotherImprisons:
		m.imprison(p)
	case stepID == mfwmaActionPrisonBreak:
		m.advanceTo(p, mfwmaStageDKW)
		p.SendMessage("Don't Know What charges at you!")
	case stepID == mfwmaActionAncientDance:
		m.advanceTo(p, mfwmaStageSnowflakeAft)
	case stepID == mfwmaActionReceiveNotes:
		mfwmaGive(p, mfwmaWeissFireNotes, 1)
		m.advanceTo(p, mfwmaStageNotes)
	case stepID == mfwmaActionQuestComplete:
		if !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
		m.syncPrisonNpcs(p)
	}
}

// ---- environment interactions ----

func (m *makingFriendsWithMyArm) arriveAtWeiss(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageArrived {
		m.advanceTo(p, mfwmaStageArrived)
		p81Move(p, mfwmaWeissArrival)
		return
	}
	if stage >= mfwmaStageCoffin && stage < mfwmaStageComplete {
		p81Move(p, mfwmaWeissTown)
	}
}

func (m *makingFriendsWithMyArm) searchWreck(p *game.Player) {
	var found []string
	if !p81Has(p, mfwmaRopeItem, 1) {
		p81Give(p, mfwmaRopeItem, 1)
		found = append(found, "a rope")
	}
	if !m.hasPickaxe(p) {
		p81Give(p, mfwmaBronzePickaxe, 1)
		found = append(found, "a bronze pickaxe")
	}
	if !p81Has(p, mfwmaHammerItem, 1) {
		p81Give(p, mfwmaHammerItem, 1)
		found = append(found, "a hammer")
	}
	if len(found) > 0 {
		message := "You salvage "
		for i, item := range found {
			if i > 0 {
				message += ", "
			}
			message += item
		}
		p.SendMessage(message + " from the wrecked boat.")
	} else {
		p.SendMessage("There is nothing else useful in the wrecked boat.")
	}
	if m.quest.GetStage(p) < mfwmaStageWreck {
		m.advanceTo(p, mfwmaStageWreck)
	}
}

func (m *makingFriendsWithMyArm) climbRockslide(p *game.Player, objectID int) {
	if m.quest.GetStage(p) < mfwmaStageArrived {
		return
	}
	if objectID == 33191 { // ROCKSLIDE_52
		p81Move(p, mfwmaCliff5)
		return
	}
	if !m.ropeTied(p) && !m.climbWarned(p) {
		m.setClimbWarned(p, true)
		m.play(p, "troll-diplomacy-talking-to-my-arm-attempting-to-climb-rockslide")
	}
	p81Move(p, mfwmaCliff2)
}

func (m *makingFriendsWithMyArm) tieRope(p *game.Player) {
	if m.ropeTied(p) || m.quest.GetStage(p) < mfwmaStageArrived {
		return
	}
	if !p81Has(p, mfwmaRopeItem, 1) {
		p.SendMessage("You need a rope for this.")
		return
	}
	p81Delete(p, mfwmaRopeItem, 1)
	m.setRopeTied(p, true)
	m.advanceTo(p, mfwmaStageRoped)
	p81Move(p, mfwmaCliff3)
	p.SendMessage("You tie the rope to the tree and climb down to the ledge.")
}

func (m *makingFriendsWithMyArm) crossFence(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageBoulder {
		m.playAs(p, "troll-diplomacy-crossing-the-fence-before-talking-to-boulder", mfwmaBoulderNPC)
		return
	}
	if stage < mfwmaStageCave {
		m.advanceTo(p, mfwmaStageSneak)
	}
	p81Move(p, mfwmaSneak)
	p.SendMessage("You slip through the gap in the fence and creep along the edge of Weiss.")
}

func (m *makingFriendsWithMyArm) descendHole(p *game.Player) {
	if m.quest.GetStage(p) < mfwmaStageSneak {
		return
	}
	m.advanceTo(p, mfwmaStageCave)
	p81Move(p, mfwmaCave)
	m.rt.startTranscript(p, mfwmaSquirrelNPC, mfwmaPage,
		"troll-diplomacy-home-invasion-descending-hole-after-evading-all-the-trolls", nil)
}

func (m *makingFriendsWithMyArm) crossWater(p *game.Player) {
	if m.quest.GetStage(p) < mfwmaStageCave {
		return
	}
	switch m.waterCrossings(p) {
	case 0:
		m.setWaterCrossings(p, 1)
		m.advanceTo(p, mfwmaStageWater)
		p81Move(p, mfwmaWaterWest)
		m.play(p, "troll-diplomacy-home-invasion-upon-walking-close-enough-to-the-cave-exit")
	case 1:
		m.setWaterCrossings(p, 2)
		m.advanceTo(p, mfwmaStageStones)
		p81Move(p, mfwmaWaterEast)
		m.play(p, "troll-diplomacy-home-invasion-upon-creating-a-long-enough-stepping-stone-path")
	default:
		if p.Location().X > mfwmaWaterWest.X+10 {
			p81Move(p, mfwmaWaterWest)
		} else {
			p81Move(p, mfwmaWaterEast)
		}
	}
}

func (m *makingFriendsWithMyArm) mineCaveEntrance(p *game.Player) {
	if m.quest.GetStage(p) >= mfwmaStageMined {
		p.SendMessage("The cave entrance is already clear.")
		return
	}
	m.play(p, "troll-diplomacy-talking-to-my-arm-attempting-to-mine-cave-entrance")
}

func (m *makingFriendsWithMyArm) mineCaveExit(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageWater {
		m.mineCaveEntrance(p)
		return
	}
	if stage < mfwmaStageStones {
		p.SendMessage("My Arm cannot cross the water yet - the trolls above need to throw more rocks.")
		return
	}
	if !m.hasPickaxe(p) {
		p.SendMessage("You need a pickaxe to clear the rubble.")
		return
	}
	m.advanceTo(p, mfwmaStageMined)
	p81Move(p, mfwmaWeissTown)
	m.play(p, "troll-diplomacy-home-invasion-upon-clearing-the-obstruction")
	p.SendMessage("You clear the rubble and My Arm strides in. The trolls take you to Mother.")
}

func (m *makingFriendsWithMyArm) passFallenTree(p *game.Player) {
	p81Move(p, mfwmaAboveWeiss)
	if !m.climbWarned(p) {
		m.setClimbWarned(p, true)
		m.play(p, "troll-diplomacy-upon-climbing-up-all-the-rocks")
	}
}

func (m *makingFriendsWithMyArm) takeBucket(p *game.Player) {
	if p81Has(p, mfwmaBucketItem, 1) || p81Has(p, mfwmaBucketWaterItem, 1) {
		p.SendMessage("You already have a bucket.")
		return
	}
	p81Give(p, mfwmaBucketItem, 1)
	p.SendMessage("You take a bucket from the pile.")
}

func (m *makingFriendsWithMyArm) fillBucket(p *game.Player) {
	if !p81Has(p, mfwmaBucketItem, 1) {
		p.SendMessage("You need an empty bucket first.")
		return
	}
	p81Delete(p, mfwmaBucketItem, 1)
	p81Give(p, mfwmaBucketWaterItem, 1)
	if m.quest.GetStage(p) < mfwmaStageFire {
		m.advanceTo(p, mfwmaStageFire)
	}
	p.SendMessage("You fill the bucket with water.")
}

func (m *makingFriendsWithMyArm) douseFire(p *game.Player) {
	if !p81Has(p, mfwmaBucketWaterItem, 1) {
		return
	}
	p81Delete(p, mfwmaBucketWaterItem, 1)
	p81Give(p, mfwmaBucketItem, 1)
	m.advanceTo(p, mfwmaStageFireOut)
	p.SendMessage("You douse the Fire of Domination.")
}

func (m *makingFriendsWithMyArm) tryBuildCoffin(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < mfwmaStageWOMTasks || stage >= mfwmaStageCoffin {
		return
	}
	if m.coffinBuilt(p) {
		p.SendMessage("The coffin is already built.")
		return
	}
	if !p81Has(p, mfwmaHammerItem, 1) || !p81Has(p, mfwmaSawItem, 1) {
		p.SendMessage("You need a hammer and a saw to build the coffin.")
		return
	}
	if !p81Has(p, mfwmaMahoganyPlank, mfwmaCoffinPlanks) || !p81Has(p, mfwmaBoltOfClothItem, 1) {
		p.SendMessage("You need five mahogany planks and a bolt of cloth to build the coffin.")
		return
	}
	p81Delete(p, mfwmaMahoganyPlank, mfwmaCoffinPlanks)
	p81Delete(p, mfwmaBoltOfClothItem, 1)
	p.Skills().AddExperiences(game.SkillConstruction, mfwmaCoffinConstrXP)
	m.setCoffinBuilt(p, true)
	if m.potionObtained(p) {
		m.advanceTo(p, mfwmaStageWOMReady)
	} else {
		m.advanceTo(p, mfwmaStageCoffinBuilt)
	}
	m.syncCoffinVarbit(p)
	p.SendMessage("You build the mahogany coffin.")
}

func (m *makingFriendsWithMyArm) takeCoffin(p *game.Player) {
	if p81Has(p, mfwmaOldMansCoffin, 1) {
		p.SendMessage("You already have the coffin.")
		return
	}
	if m.coffinBuilt(p) {
		m.setCoffinBuilt(p, false)
	}
	p81Give(p, mfwmaOldMansCoffin, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mfwmaCoffinVarbit, 0)
	}
	p.SendMessage("You pick up the Old Man's coffin.")
}

func (m *makingFriendsWithMyArm) pickGoatDung(p *game.Player) {
	if m.quest.GetStage(p) < mfwmaStageSnowflakeAft {
		return
	}
	if !p81Has(p, mfwmaBucketItem, 1) {
		m.rt.startTranscript(p, mfwmaSnowflakeNPC, mfwmaPage,
			"a-new-leader-attempting-to-pick-up-goat-dung-without-a-bucket", nil)
		return
	}
	if p81Has(p, mfwmaGoatDungItem, 1) {
		p.SendMessage("You already have some goat dung.")
		return
	}
	p81Give(p, mfwmaGoatDungItem, 1)
	m.advanceTo(p, mfwmaStageDung)
	p.SendMessage("You scoop some goat dung into your bucket.")
}

func (m *makingFriendsWithMyArm) imprison(p *game.Player) {
	if m.quest.GetStage(p) >= mfwmaStageMotherDead {
		return
	}
	m.advanceTo(p, mfwmaStagePrison)
	p81Delete(p, mfwmaOldMansCoffin, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mfwmaCoffinVarbit, 0)
	}
	p81Move(p, mfwmaPrison)
	m.syncPrisonNpcs(p)
	p.SendMessage("Mother batters the group and throws you into the cells below Weiss.")
}

func (m *makingFriendsWithMyArm) escapePrison(p *game.Player) {
	p81Move(p, mfwmaWeissArrival)
	p.SendMessage("You squeeze out of the smelly hole by the coast.")
}

func (m *makingFriendsWithMyArm) climbToThroneRoom(p *game.Player) {
	p81Move(p, mfwmaThroneRoom)
	p.SendMessage("You climb the steps into Mother's throne room.")
}

// isLarryCoastBoat: the coastal boat is a multiloc; its
// Weiss/Iceberg options appear after the first trip.
func (m *makingFriendsWithMyArm) isLarryCoastBoat(event *plugins.ObjectInteractionEvent) bool {
	matched := false
	for _, name := range mfwmaLarryCoastBoats {
		if id, ok := m.rt.gamevalID("loc", name); ok && id == event.ObjectID {
			matched = true
		}
	}
	return matched &&
		event.Location.X == mfwmaLarryCoastTileX && event.Location.Y == mfwmaLarryCoastTileY &&
		m.quest.GetStage(event.Player) >= mfwmaStageArrived
}

func (m *makingFriendsWithMyArm) larryBoat(event *plugins.ObjectInteractionEvent, route string) bool {
	if !m.isLarryCoastBoat(event) {
		return false
	}
	event.Handled = true
	m.api.EmitCustomEvent("ferries:travel", &FerriesTravelEvent{Player: event.Player, Route: route})
	return true
}

func (m *makingFriendsWithMyArm) sailToWeiss(event *plugins.ObjectInteractionEvent) bool {
	return m.larryBoat(event, "larry-weiss")
}

func (m *makingFriendsWithMyArm) sailToIceberg(event *plugins.ObjectInteractionEvent) bool {
	if !m.isLarryCoastBoat(event) {
		return false
	}
	event.Handled = true
	p := event.Player
	line := mfwmaLarryIcebergLines[p81RandInt(len(mfwmaLarryIcebergLines))]
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, mfwmaLarryRellekkaNPC, line)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				m.api.EmitCustomEvent("ferries:travel",
					&FerriesTravelEvent{Player: p, Route: "larry-iceberg"})
			}))))
	}
	return true
}

func (m *makingFriendsWithMyArm) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p, objectID := event.Player, event.ObjectID
	if p == nil {
		return
	}
	claim := func() { event.Handled = true }
	switch {
	case objectID == mfwmaWreckedBoatObj:
		claim()
		m.searchWreck(p)
	case mfwmaRockslideObjs[objectID]:
		claim()
		m.climbRockslide(p, objectID)
	case objectID == mfwmaLedgeObj:
		claim()
		if m.ropeTied(p) {
			p81Move(p, mfwmaCliff4)
		} else {
			p.SendMessage("You can't reach the ledge from here.")
		}
	case objectID == mfwmaFallenTreeObj:
		claim()
		m.passFallenTree(p)
	case objectID == mfwmaCaveEntranceBlock || objectID == mfwmaCaveEntranceClear ||
		objectID == mfwmaCaveEntranceMulti:
		claim()
		m.mineCaveEntrance(p)
	case objectID == mfwmaFenceObj || objectID == mfwmaBrokenFenceMulti ||
		objectID == mfwmaBrokenFenceObj:
		claim()
		m.crossFence(p)
	case objectID == mfwmaHoleObj:
		claim()
		m.descendHole(p)
	case objectID == mfwmaNarrowGapObj:
		claim()
		p81Move(p, mfwmaCave)
	case mfwmaWatersEdgeObjs[objectID] || objectID == mfwmaWaterlineHintObj:
		claim()
		m.crossWater(p)
	case objectID == mfwmaCaveExitBlockObj:
		claim()
		m.mineCaveExit(p)
	case objectID == mfwmaPileOfBucketsObj:
		claim()
		m.takeBucket(p)
	case objectID == mfwmaCoffinMultiObj || objectID == mfwmaCoffinHotspotObj:
		claim()
		// The placed multi is one object: Build before the
		// Old Man is in it, Take after.
		if m.quest.GetStage(p) >= mfwmaStageCoffin && !p81Has(p, mfwmaOldMansCoffin, 1) {
			m.takeCoffin(p)
		} else {
			m.tryBuildCoffin(p)
		}
	case objectID == mfwmaOccupiedCoffinObj:
		claim()
		m.takeCoffin(p)
	case objectID == mfwmaGoatPooObj:
		claim()
		m.pickGoatDung(p)
	case objectID == mfwmaStepsObj:
		claim()
		m.climbToThroneRoom(p)
	case objectID == mfwmaSmellyHoleObj:
		claim()
		m.escapePrison(p)
	}
}

func (m *makingFriendsWithMyArm) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	if p == nil {
		return
	}
	switch {
	case itemID == mfwmaRopeItem && (objectID == mfwmaRopetrailMultiObj ||
		objectID == mfwmaRopeTreeMultiObj || objectID == mfwmaRopeTreeObj ||
		objectID == mfwmaRopedTreeObj):
		event.Handled = true
		m.tieRope(p)
	case (objectID == mfwmaCoffinMultiObj || objectID == mfwmaCoffinHotspotObj) &&
		(itemID == mfwmaMahoganyPlank || itemID == mfwmaBoltOfClothItem ||
			itemID == mfwmaHammerItem || itemID == mfwmaSawItem):
		event.Handled = true
		m.tryBuildCoffin(p)
	case itemID == mfwmaBucketItem && objectID == mfwmaBarrelOfWaterObj:
		event.Handled = true
		m.fillBucket(p)
	case itemID == mfwmaBucketWaterItem && objectID == mfwmaFireOfDomObj:
		event.Handled = true
		m.douseFire(p)
	case itemID == mfwmaBucketItem && objectID == mfwmaGoatPooObj:
		event.Handled = true
		m.pickGoatDung(p)
	}
}

func (m *makingFriendsWithMyArm) readNotes(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil || m.quest.GetStage(p) < mfwmaStageNotes {
		return false
	}
	event.Handled = true
	m.advanceTo(p, mfwmaStageNotesRead)
	p.SendMessage("You read Odd Mushroom's notes on the salts and fires of Weiss.")
	return true
}

func (m *makingFriendsWithMyArm) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	switch event.NpcID {
	case mfwmaDKWBattleNPC:
		m.advanceTo(p, mfwmaStageDKWDead)
		p81Move(p, mfwmaThroneRoom)
		p.SendMessage("Don't Know What collapses. You climb the steps to the throne room.")
	case mfwmaMotherBattleNPC:
		m.advanceTo(p, mfwmaStageMotherDead)
		p.SendMessage("Mother falls. Snowflake calls the trolls of Weiss to her.")
	}
}

func (m *makingFriendsWithMyArm) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	m.syncPrisonNpcs(event.Player)
	m.syncCoffinVarbit(event.Player)
	m.rt.refreshQuestList(event.Player, false)
}

func (m *makingFriendsWithMyArm) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		m.clearTracked(event.Player)
	}
}

func (m *makingFriendsWithMyArm) handleZoneEnter(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		m.syncPrisonNpcs(event.Player)
	}
}

// ---- journal and rewards ----

func (m *makingFriendsWithMyArm) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= mfwmaStageComplete:
		return []string{
			"<str>I helped My Arm travel to Weiss and win Snowflake's hand.</str>",
			"<str>The Wise Old Man and I helped overthrow Mother, and Snowflake</str>",
			"<str>became leader of Weiss. I fetched goat dung for the new herb</str>",
			"<str>patches and read Odd Mushroom's fire notes.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= mfwmaStageNotes:
		return []string{
			"<str>Snowflake and My Arm rule Weiss together, and I fetched the goat dung</str>",
			"<str>for the new herb patches. Snowflake gave me Odd Mushroom's notes.</str>",
			"",
			"I should read the <col=800000>Weiss fire notes</col> and speak to <col=800000>Snowflake</col>.",
		}
	case stage >= mfwmaStageDung:
		return []string{
			"<str>Mother is dead and Snowflake is leader of Weiss; she and My Arm are married.</str>",
			"",
			"I should fetch some <col=800000>goat dung</col> for Snowflake from the goat pen outside.",
		}
	case stage >= mfwmaStageMotherDead:
		return []string{
			"<str>Mother is dead and Snowflake is leader of Weiss.</str>",
			"",
			"I should speak to <col=800000>My Arm</col> in Weiss.",
		}
	case stage >= mfwmaStageDKW:
		return []string{
			"<str>We are imprisoned under Weiss. Odd Mushroom is dead and Snowflake wants revenge.</str>",
			"",
			"I must kill <col=800000>Don't Know What</col>, douse the <col=800000>Fire of Domination</col>",
			"and then kill <col=800000>Mother</col>.",
		}
	case stage >= mfwmaStagePrison:
		return []string{
			"<str>Mother saw through the Wise Old Man's disguise and threw us in the cells.</str>",
			"",
			"I should talk to <col=800000>Odd Mushroom</col>.",
		}
	case stage >= mfwmaStageImpress:
		return []string{
			"<str>The Wise Old Man is disguised as a corpse in his coffin.</str>",
			"",
			"I should give the <col=800000>coffin</col> to <col=800000>My Arm</col> in Weiss.",
		}
	case stage >= mfwmaStageCoffin:
		return []string{
			"<str>The Wise Old Man has drunk the reduced cadava potion and is in his coffin.</str>",
			"",
			"I should pick up the <col=800000>coffin</col> and take it to <col=800000>My Arm</col> in Weiss.",
		}
	case stage >= mfwmaStageWOMTasks:
		lines := []string{
			"<str>The Wise Old Man agreed to pretend to be dead for My Arm.</str>",
			"",
		}
		if m.coffinBuilt(p) {
			lines = append(lines, "<str>I built the mahogany coffin.</str>")
		} else {
			lines = append(lines, "I should build a <col=800000>mahogany coffin</col> in the Wise Old Man's house.")
		}
		if m.potionObtained(p) {
			lines = append(lines, "<str>I got the reduced cadava potion from the Apothecary.</str>")
		} else {
			lines = append(lines, "I should get a <col=800000>reduced cadava potion</col> from the Apothecary in Varrock.")
		}
		if m.coffinBuilt(p) && m.potionObtained(p) {
			lines = append(lines, "", "I should talk to the <col=800000>Wise Old Man</col>.")
		}
		return lines
	case stage >= mfwmaStagePlan:
		return []string{
			"<str>My Arm wants to impress Mother by pretending to kill his old enemy.</str>",
			"",
			"I should ask the <col=800000>Wise Old Man</col> in Draynor Village for help.",
		}
	case stage >= mfwmaStageMother:
		return []string{
			"<str>Mother dismissed My Arm's offer. Odd Mushroom knows a way to impress him.</str>",
			"",
			"I should talk to <col=800000>My Arm</col> outside Mother's hall.",
		}
	case stage >= mfwmaStageMined:
		return []string{
			"<str>My Arm is inside the cave under Weiss.</str>",
			"",
			"I should talk to <col=800000>Mother</col> in the town.",
		}
	case stage >= mfwmaStageCave:
		lines := []string{"<str>I am sneaking through the cave under Weiss.</str>", ""}
		if stage < mfwmaStageStones {
			lines = append(lines, "I should swim across the water and make a stepping stone path for My Arm.")
		} else {
			lines = append(lines, "I should mine the <col=800000>cave exit</col> to let My Arm in.")
		}
		return lines
	case stage >= mfwmaStageBoulder:
		return []string{
			"<str>Boulder refused me entry to Weiss.</str>",
			"",
			"I should sneak in through the <col=800000>broken fence</col> east of Boulder.",
		}
	case stage >= mfwmaStageArrived:
		return []string{
			"<str>I arrived on the coast north of Weiss with My Arm.</str>",
			"",
			"I should find a way up the cliff and talk to <col=800000>Boulder</col>.",
		}
	case stage >= mfwmaStageMyArm:
		return []string{
			"<str>Burntmeat is sending My Arm to Weiss as an ambassador.</str>",
			"",
			"I should meet <col=800000>My Arm</col> at <col=800000>Larry's boat</col> near Rellekka.",
		}
	case stage >= mfwmaStageStarted:
		return []string{
			"<str>I agreed to help Burntmeat send My Arm to Weiss.</str>",
			"",
			"I should talk to <col=800000>My Arm</col> on the roof of the Troll Stronghold.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Burntmeat</col> in the",
		"<col=800000>Troll Stronghold</col> kitchen.",
	}
}

func (m *makingFriendsWithMyArm) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillConstruction, 10000)
	p.Skills().AddExperiences(game.SkillFiremaking, 40000)
	p.Skills().AddExperiences(game.SkillMining, 50000)
	p.Skills().AddExperiences(game.SkillAgility, 50000)
}

func registerMakingFriendsWithMyArm(rt *runtime, api *plugins.Api) *makingFriendsWithMyArm {
	m := &makingFriendsWithMyArm{
		rt: rt, api: api,
		offers:  map[*game.Player]map[string]bool{},
		tracked: map[*game.Player]map[string]*game.NPC{},
	}

	api.PersistAttribute(mfwmaCoffinBuiltAttr)
	api.PersistAttribute(mfwmaPotionAttr)
	api.PersistAttribute(mfwmaRopeTiedAttr)
	api.PersistAttribute(mfwmaPlanSeenAttr)
	api.PersistAttribute(mfwmaClimbWarnedAttr)
	api.PersistAttribute(mfwmaWaterCrossingsAtt)

	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "making_friends_with_my_arm",
		Name:            mfwmaPage,
		VarpID:          mfwmaVarp,
		HasVarp:         true,
		VarbitID:        mfwmaStatusVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(mfwmaStageStarted),
		CompletionValue: intPtr(mfwmaStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillConstruction, Amount: 10000, Label: "Construction"},
			{SkillID: game.SkillFiremaking, Amount: 40000, Label: "Firemaking"},
			{SkillID: game.SkillMining, Amount: 50000, Label: "Mining"},
			{SkillID: game.SkillAgility, Amount: 50000, Label: "Agility"},
		},
		OtherRewards: []string{
			"Access to the Salt Mines",
			"Ability to build fire pits",
			"A disease-free herb patch in Weiss",
			"Ability to tune a house portal to Troll Stronghold",
		},
		BuildJournal: m.buildJournal,
		OnReward:     m.grantReward,
	})

	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", m.handleTranscriptAction)
	api.OnCustomEvent("npc-dialogue:choice", m.handleTranscriptChoice)
	talk := func(handler func(*plugins.NpcInteractionEvent) bool) map[string]plugins.NpcInteractionHandler {
		return map[string]plugins.NpcInteractionHandler{"Talk-to": handler}
	}
	api.OnNpcInteraction("Burntmeat", talk(m.talkToBurntmeat))
	api.OnNpcInteraction("My Arm", talk(m.talkToMyArm))
	api.OnNpcInteraction("Larry", talk(m.talkToLarry))
	api.OnNpcInteraction("Boulder", talk(m.talkToBoulder))
	api.OnNpcInteraction("Mother", talk(m.talkToMother))
	api.OnNpcInteraction("Snowflake", talk(m.talkToSnowflake))
	api.OnNpcInteraction("Odd Mushroom", talk(m.talkToOddMushroom))
	api.OnNpcInteraction("Wise Old Man", talk(m.talkToWiseOldMan))
	api.OnNpcInteraction("Apothecary", talk(m.talkToApothecary))
	api.OnObjectInteractionNamed("Boat", map[string]plugins.ObjectInteractionHandler{
		"Weiss":   m.sailToWeiss,
		"Iceberg": m.sailToIceberg,
	})
	api.OnObjectInteraction(m.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Weiss fire notes", map[string]plugins.ItemActionHandler{
		"Read": m.readNotes,
	}, nil)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(m.handleLogout)
	api.OnZoneEnter(mfwmaPrisonZone, m.handleZoneEnter)
	return m
}
