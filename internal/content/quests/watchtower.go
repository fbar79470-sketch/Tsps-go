package quests

import (
	"math/rand"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Watchtower (Watchtower.Quest.js 2,003 lines plus
// watchtower/{State,Journal,Scenes,Ogres}, members).
// The words live in the "Watchtower" (and "Ogre guard")
// transcript pages; this file supplies the variant
// selector, the prose-condition answers, the line /
// choice / action edges, the tower ladder and trellis,
// the evidence bushes, the relic hand-in, Og/Grew/Toban/
// Gorad, the Gu'Tanoth gates, rock-cake stall,
// battlement and gap, the skavid caves and language,
// the enclave (nightshade, warning screen, the shaman
// and dragon scene in an instance copy), the potion,
// the shamans, the Rock of Dalgroth, the pillars and
// lever, the spell scroll and its teleport lock, the
// capture journal, and the chiefs'-ogre camps area
// (ogre2 does not hunt there).
//
// Stages are varp 212 (1 started … 11 all crystals,
// 13 complete on the lever, 14 scroll read; live never
// sends 12). The quest's varbits (bits of varp 936:
// guard/gate chats/puzzle/rock/nightshade/scene/tooth,
// the four pillars 3127-3130, the six shamans
// 3131-3136) persist in "watchtower:varbits" and are
// re-sent at login; the old bit-packed attribute
// "quest.watchtower.bits" keeps who was spoken to /
// helped, the relic parts the wizard holds, the skavid
// words and the gate/toll payments. Old saves migrate
// once (stage 12 → 13, legacy bits → varbits), and an
// outside stage jump (::quest) resets the varbits to
// what live had by that stage; this quest's own stage
// changes are marked so they do not.
//
// Seams and approximations (named gaps):
//   - ObstacleRunner is the agility package's exported
//     runner (shared busy lock and timings); its fade
//     step is not exported, so the mapless cave circuit
//     fades through the quest-scene fade overlay.
//   - The enclave scene plays in the quest-scene
//     instance copy exactly as upstream (actors, camera,
//     projectile via the packet sender, hits, sounds);
//     the projectile lock-on indices are approximate
//     (tile-to-tile, no lock-on).
//   - Darkness.hasLightSource is the shared light-source
//     table (ltHasLightSource).
//   - The warning screen is "warning-screen:show"
//     (warning 12) with a proceed callback; unanswered,
//     the run past proceeds at once, as upstream.
//   - Pickaxe choice is "mining:best-pickaxe"; its
//     animation is the pickaxe's cache seq key resolved
//     through the gameval seam when possible.
//   - Click-delay throttling on the rock-cake counter
//     is the empty-counter window only.
//   - Quest start/completion announcements use the
//     runtime's wording; the lever completes with the
//     scroll and announcement held until the wizard's
//     thanks close, as upstream.

const (
	wtPage      = "Watchtower"
	wtGuardPage = "Ogre guard"

	wtVarpQuest = 212

	wtStageStarted     = 1
	wtStageFingernails = 2
	wtStageRelic       = 3
	wtStageGutanoth    = 4
	wtStageRiddle      = 5
	wtStageMap         = 6
	wtStageSkavidCryst = 7
	wtStageNightshade  = 8
	wtStageRecipe      = 9
	wtStageMagicPotion = 10
	wtStageAllCrystals = 11
	wtStageComplete    = 13
	wtStageReadScroll  = 14

	wtVarbitGuard       = 3117
	wtVarbitGateEast    = 3118
	wtVarbitGateNW      = 3119
	wtVarbitGateBattle  = 3120
	wtVarbitPuzzle      = 3121
	wtVarbitRockMined   = 3124
	wtVarbitNightshade  = 3125
	wtVarbitEnclaveSeen = 3137
	wtVarbitToothGot    = 3138

	wtBitsAttr         = "quest.watchtower.bits"
	wtVarbitsAttr      = "watchtower:varbits"
	wtSaveVersionAttr  = "watchtower:save-version"
	wtSceneExitAttr    = "watchtower:scene-exit"
	wtLegacySceneAttr  = "watchtower:enclave-scene-seen"
	wtSaveVersion      = 1
	wtEnclaveSceneName = "watchtower-enclave"

	wtMagicXP    = 15250
	wtCoins      = 5000
	wtMaxShamans = 6
)

// Server-side bits in the old attribute.
const (
	wtBitSpokenToban = 0
	wtBitHelpedToban = 1
	wtBitSpokenGrew  = 2
	wtBitHelpedGrew  = 3
	wtBitSpokenOg    = 4
	wtBitHelpedOg    = 5
	// 6,7,8: the wizard holds relic part 1/2/3.
	wtBitMarketGiven    = 11
	wtBitLearningSkavid = 12
	wtBitLearnedAr      = 13
	wtBitLearnedIg      = 14
	wtBitLearnedCur     = 15
	wtBitLearnedNod     = 16
	wtBitEastGatePaid   = 25
	wtBitTollPaid       = 26
)

// Legacy bits older saves set that the varbits now hold.
const (
	wtLegacyMarketWants = 10
	wtLegacyGoradDead   = 17
	wtLegacyKillsShift  = 18
	// 21-24: pillars placed (yellow, grey, cyan, magenta).
)

const (
	wtWizardNPC        = 4397
	wtTowerGuardNPC    = 4405
	wtOgNPC            = 4364
	wtGrewNPC          = 4365
	wtTobanNPC         = 4366
	wtGoradNPC         = 4367
	wtEastGuardNPC     = 4369
	wtNWGuardNPC       = 4370
	wtBattlementNPC    = 4371
	wtBridgeGuardNPC   = 4372
	wtCityGuardNPC     = 4373
	wtScaredSkavidNPC  = 4374
	wtMadSkavidNPC     = 4375
	wtEnclaveGuardNPC  = 4381
	wtOgreChieftainNPC = 4362
	wtSceneShamanNPC   = 4384
	wtSceneDragonNPC   = 4385
	wtChiefsOgreNPC    = 2096
)

var wtOtherWizardNPCs = []int{4398, 4399, 4400}

const (
	wtFingernailsItem   = 2384
	wtOldRobeItem       = 2385
	wtUnusualArmourItem = 2386
	wtDamagedDaggerItem = 2387
	wtEyePatchItem      = 2388
	wtRelicItem         = 2372
	wtMapItem           = 2376
	wtToothItem         = 2377
	wtKeyItem           = 2378
	wtGoldItem          = 2393
	wtRockCakeItem      = 2379
	wtCrystalYellow     = 2380
	wtCrystalMagenta    = 2381
	wtCrystalCyan       = 2382
	wtCrystalGrey       = 2383
	wtNightshadeItem    = 2398
	wtMagicPotionItem   = 2395
	wtScrollItem        = 2396
	wtDragonBonesItem   = 536
	wtDeathRuneItem     = 560
	wtCoinsItem         = 995
	wtTinderboxItem     = 590
	wtVialOfWaterItem   = 227
	wtJangerberriesItem = 247
	wtGuamLeafItem      = 249
	wtGuamPotionItem    = 91
	wtJangerVialItem    = 2389
	wtGuamJangerItem    = 2390
	wtPotionItem        = 2394
	wtGroundBatItem     = 2391
	wtBatBonesItem      = 530
	wtPestleItem        = 233
	wtGoldBarItem       = 2357
	wtVialItem          = 229
	wtShamanRobeItem    = 2397
	wtRopeItem          = 954
)

var wtRelicParts = []int{2373, 2374, 2375}
var wtCrystals = []int{wtCrystalYellow, wtCrystalMagenta, wtCrystalCyan, wtCrystalGrey}

// The decoy evidence, in the wizard's naming order.
var wtDecoys = []struct {
	item int
	name string
}{
	{wtOldRobeItem, "robe"}, {wtDamagedDaggerItem, "dagger"},
	{wtUnusualArmourItem, "armour"}, {wtEyePatchItem, "eyepatch"},
}

const (
	wtTowerLadderObj   = 2833
	wtTopLadderUpObj   = 2796
	wtTrellisObj       = 20056
	wtRopeTreeObj      = 23638
	wtRopeSwingBackObj = 23570
	wtRopeSwingRoped   = 23571
	wtTobanCaveObj     = 2811
	wtTobanLadderObj   = 2812
	wtTobanChestObj    = 2790
	wtCakeCounterObj   = 2793
	wtCakeEmptyObj     = 2792
	wtBattlementObj    = 2832
	wtGapNorthObj      = 2830
	wtGapSouthObj      = 2831
	wtEnclaveInObj     = 2804
	wtEnclaveExitObj   = 2813
	wtEnclaveGateObj   = 2815
	wtRockObj          = 2816
	wtLeverObj         = 2794
	wtYanilleHoleObj   = 2823
)

var wtEastGateObjs = []int{2786, 2787}
var wtNWGateObjs = []int{2788, 2789}

// Bush object → the evidence it holds (0 = nothing).
var wtBushes = map[int]int{
	2798: 0, 2799: wtFingernailsItem, 2800: wtDamagedDaggerItem,
	2801: wtEyePatchItem, 2802: wtOldRobeItem, 2803: wtUnusualArmourItem,
}

var wtBushConditions = []struct {
	item  int
	label string
}{
	{wtOldRobeItem, "old robe:"}, {wtUnusualArmourItem, "unusual armour:"},
	{wtDamagedDaggerItem, "damaged dagger:"}, {wtEyePatchItem, "tattered eye patch:"},
	{wtFingernailsItem, "fingernails:"},
}

// The four pillars (multilocs: 0 empty, 1 crystal, 2 lit).
type wtPillar struct {
	loc, varbit, crystal, x, y int
}

var wtPillars = []wtPillar{
	{20029, 3128, wtCrystalYellow, 2545, 3113},
	{20033, 3129, wtCrystalMagenta, 2548, 3116},
	{20025, 3127, wtCrystalCyan, 2545, 3116},
	{20037, 3130, wtCrystalGrey, 2548, 3113},
}

// The six enclave shamans (multinpcs on 3131-3136).
type wtShaman struct {
	npc, varbit int
	ids         [2]int
}

var wtShamans = []wtShaman{
	{6208, 3131, [2]int{6208, 4383}},
	{6209, 3132, [2]int{6209, 4387}},
	{6210, 3133, [2]int{6210, 4389}},
	{6211, 3134, [2]int{6211, 4391}},
	{6212, 3135, [2]int{6212, 4393}},
	{6213, 3136, [2]int{6213, 4395}},
}

// The four teaching skavids: word, learned bit, variant.
type wtSkavid struct {
	word, variant string
	bit           int
}

var wtSkavids = map[int]wtSkavid{
	4376: {"Ig.", "skavid-search-learning-skavid-skavid-2", wtBitLearnedIg},
	4377: {"Ar.", "skavid-search-learning-skavid-skavid-4", wtBitLearnedAr},
	4378: {"Cur.", "skavid-search-learning-skavid-skavid-1", wtBitLearnedCur},
	4379: {"Nod.", "skavid-search-learning-skavid-skavid-3", wtBitLearnedNod},
}

var (
	wtTrellisTop     = game.Location{X: 2548, Y: 3117, Z: 1}
	wtTowerFirst     = game.Location{X: 2545, Y: 3111, Z: 1}
	wtTopFloorCopy   = game.Location{X: 2933, Y: 4712, Z: 2}
	wtLeverLanding   = game.Location{X: 2928, Y: 4715, Z: 2}
	wtTobanIsland    = game.Location{X: 2576, Y: 3029, Z: 0}
	wtTobanTunnelOut = game.Location{X: 2500, Y: 2988, Z: 0}
	wtEnclaveInside  = game.Location{X: 2588, Y: 9410, Z: 0}
	wtEnclaveExit    = game.Location{X: 2540, Y: 3054, Z: 0}
	wtYanilleHole    = game.Location{X: 2585, Y: 3108, Z: 0}
	wtGapNorth       = game.Location{X: 2530, Y: 3029, Z: 0}
	wtGapSouth       = game.Location{X: 2531, Y: 3026, Z: 0}
	wtEnclaveDoor    = game.Location{X: 2506, Y: 3038, Z: 0}
)

// Skavid caves: entrance → inside, exit → outside, and
// the mapless circuit's surface route.
var wtCaves = map[int]game.Location{
	2805: {X: 2498, Y: 9418}, 2806: {X: 2530, Y: 9467},
	2807: {X: 2518, Y: 9454}, 2808: {X: 2498, Y: 9451},
	2809: {X: 2504, Y: 9440}, 2810: {X: 2522, Y: 9411},
}
var wtCaveExits = map[int]game.Location{
	2817: {X: 2563, Y: 3024}, 2818: {X: 2523, Y: 3070},
	2819: {X: 2540, Y: 3054}, 2820: {X: 2553, Y: 3054},
	2821: {X: 2552, Y: 3034}, 2822: {X: 2529, Y: 3012},
}
var wtMaplessRoutes = map[int]game.Location{
	2805: {X: 2523, Y: 3070}, 2806: {X: 2540, Y: 3055},
	2807: {X: 2553, Y: 3055}, 2808: {X: 2552, Y: 3034},
	2809: {X: 2563, Y: 3024}, 2810: {X: 2523, Y: 3070},
}

const (
	wtSeqSearchBush  = 5216
	wtSeqClimb       = 828
	wtSeqRopeThrow   = 775
	wtSeqRopeSwing   = 751
	wtSeqRopeSwingLo = 497
	wtSeqChest       = 832
	wtSeqBattlement  = 839
	wtSeqGapJump     = 5355
	wtSeqGrind       = 364
	wtSeqExplode     = 365
	wtSeqPourPotion  = 5361
	wtSeqPickup      = 827
	wtSeqLever       = 835
	wtSeqReadScroll  = 5354
	wtSeqWizardRelic = 5352
	wtSeqSkavidHit   = 5356
	wtSeqOgreStrike  = 359
	wtSeqFirebreath  = 81
	wtSeqShamanCast  = 5357
	wtSeqDragonDeath = 92

	wtSpotExplode    = 176
	wtSpotRelic      = 969
	wtSpotSmoke      = 86
	wtSpotFirebreath = 1
	wtSpotSpellHit   = 971
	wtProjSpell      = 970

	wtSoundRopeSwing   = 2494
	wtSoundUnlock      = 2419
	wtSoundChestOpen   = 52
	wtSoundChestClose  = 51
	wtSoundClimbWall   = 2453
	wtSoundJump        = 2461
	wtSoundGrind       = 2608
	wtSoundVialMix     = 2611
	wtSoundExplode     = 1486
	wtSoundShamanCry   = 3268
	wtSoundPick        = 2581
	wtSoundPillar      = 975
	wtSoundLever       = 2400
	wtSoundRelic       = 3267
	wtSoundSmoke       = 1930
	wtSoundOgreStrike  = 448
	wtSoundDragonAtk   = 3266
	wtSoundDragonHit   = 410
	wtSoundSpellCast   = 3270
	wtSoundSpellHit    = 3271
	wtSoundDragonDeath = 409

	wtJingleMachineOn = 234
)

type watchtower struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	ownChange     map[*game.Player]bool
	relicQueue    map[*game.Player][]int
	searchingBush map[*game.Player]int // item, -1 = nothing
	pendingCave   map[*game.Player]wtPendingCave
	emptyCounter  map[*game.Player]bool
	distracted    map[*game.Player]bool
	silencers     map[*game.Player]*game.NPC
	sceneStarting map[*game.Player]any
	sceneFinished map[*game.Player]bool
}

type wtPendingCave struct {
	objectID int
	inside   game.Location
}

func (q *watchtower) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *watchtower) complete(p *game.Player) bool {
	return q.quest.IsComplete(p)
}

func wtHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }
func wtBankHas(p *game.Player, itemID int) bool {
	return k132aBanked(p, itemID)
}
func wtOwns(p *game.Player, itemID int) bool {
	return wtHeld(p, itemID) || wtBankHas(p, itemID)
}
func wtGive(p *game.Player, itemID int) {
	if !wtHeld(p, itemID) {
		p81Give(p, itemID, 1)
	}
}
func wtTake(p *game.Player, itemID, amount int) {
	if wtHeld(p, itemID) {
		p81Delete(p, itemID, amount)
	}
}
func wtLevel(p *game.Player, skill int) int {
	return p.Skills().CurrentLevel(skill)
}

func (q *watchtower) sound(p *game.Player, id, delay int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(id, 1, delay)
	}
}

func (q *watchtower) later(p *game.Player, ticks int, fn func()) {
	q.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func (q *watchtower) play(p *game.Player, npcID int, variant string, npc *game.NPC) {
	q.rt.startTranscript(p, npcID, wtPage, variant, npc)
}
func (q *watchtower) playSelect(p *game.Player, npcID int, variant string, npc *game.NPC,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	q.rt.startTranscriptSelect(p, npcID, wtPage, variant, npc, selectFn)
}

func (q *watchtower) variantSteps(variant string) []definition.DialogueStep {
	if record := q.rt.transcriptRecord(wtPage); record != nil {
		return record.Variants[variant]
	}
	return nil
}

func (q *watchtower) conditionSteps(variant, id string) []definition.DialogueStep {
	for _, step := range q.variantSteps(variant) {
		if step.ID == id {
			return step.Steps
		}
	}
	return nil
}

// messageText finds a dump message's text by step id.
func (q *watchtower) messageText(variant, id string) string {
	var find func(steps []definition.DialogueStep) string
	find = func(steps []definition.DialogueStep) string {
		for _, step := range steps {
			if step.ID == id {
				return step.Text
			}
			if text := find(step.Steps); text != "" {
				return text
			}
			for _, option := range step.Options {
				if text := find(option.Steps); text != "" {
					return text
				}
			}
		}
		return ""
	}
	return find(q.variantSteps(variant))
}

func (q *watchtower) itemBox(p *game.Player, text string, first int, second *int) {
	builder := game.NewDialogueChainBuilder()
	if second == nil {
		builder.Add(game.NewItemStatementDialogue(0, first, text))
	} else {
		builder.Add(game.NewDoubleItemStatementDialogue(0, first, *second, text))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func wtNearestNpc(q *watchtower, p *game.Player, test func(*game.NPC) bool, rng int) *game.NPC {
	var best *game.NPC
	bestDistance := rng + 1
	at := p.Location()
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || !npc.IsRegistered() || !test(npc) {
			continue
		}
		there := npc.Location()
		if there.Z != at.Z {
			continue
		}
		distance := max(feudAbs(there.X-at.X), feudAbs(there.Y-at.Y))
		if distance <= rng && distance < bestDistance {
			best, bestDistance = npc, distance
		}
	}
	return best
}

func wtAttack(npc *game.NPC, p *game.Player) {
	if npc != nil && npc.GetCombat() != nil {
		npc.GetCombat().Attack(&p.Mobile)
	}
}

func wtDamage(p *game.Player, amount int) {
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
	}
}

func wtNear(p *game.Player, tile game.Location, rng int) bool {
	at := p.Location()
	return max(feudAbs(at.X-tile.X), feudAbs(at.Y-tile.Y)) <= rng
}

func wtInBox(p *game.Player, minX, maxX, minY, maxY int) bool {
	at := p.Location()
	return at.X >= minX && at.X <= maxX && at.Y >= minY && at.Y <= maxY
}

// ---- saved state ----

func (q *watchtower) vars(p *game.Player) map[string]int {
	vars := map[string]int{}
	fmpJSONAttr(p, wtVarbitsAttr, &vars)
	return vars
}

func (q *watchtower) getVar(p *game.Player, varbit int) int {
	return q.vars(p)[strconv.Itoa(varbit)]
}

// setVar sets, saves and sends a quest varbit.
func (q *watchtower) setVar(p *game.Player, varbit, value int) {
	next := q.vars(p)
	if value == 0 {
		delete(next, strconv.Itoa(varbit))
	} else {
		next[strconv.Itoa(varbit)] = value
	}
	p.SetAttribute(wtVarbitsAttr, fmpJSONValue(next))
	fmpSendVarbit(p, varbit, value)
}

func (q *watchtower) bits(p *game.Player) int { return p81Attr(p, wtBitsAttr) }
func (q *watchtower) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&(1<<bit) != 0
}
func (q *watchtower) setBit(p *game.Player, bit int, on ...bool) {
	value := q.bits(p)
	if len(on) == 0 || on[0] {
		value |= 1 << bit
	} else {
		value &^= 1 << bit
	}
	p.SetAttribute(wtBitsAttr, value)
}

// ownStage marks a stage change as this quest's own, so
// the stage-changed hook can tell an outside jump.
func (q *watchtower) ownStage(p *game.Player, value int) {
	q.ownChange[p] = true
	q.quest.SetStage(p, value)
	delete(q.ownChange, p)
}

func (q *watchtower) advance(p *game.Player, value int) bool {
	if q.stage(p) >= value {
		return false
	}
	q.ownStage(p, value)
	return true
}

func (q *watchtower) replayVars(p *game.Player) {
	for key, value := range q.vars(p) {
		if varbit, err := strconv.Atoi(key); err == nil {
			fmpSendVarbit(p, varbit, value)
		}
	}
}

func (q *watchtower) relicPartsHeld(p *game.Player) int {
	count := 0
	for i := range wtRelicParts {
		if q.hasBit(p, 6+i) {
			count++
		}
	}
	return count
}

func (q *watchtower) shamansDead(p *game.Player) int {
	count := 0
	for _, shaman := range wtShamans {
		if q.getVar(p, shaman.varbit) == 1 {
			count++
		}
	}
	return count
}

func (q *watchtower) learnedWords(p *game.Player) int {
	count := 0
	for _, skavid := range wtSkavids {
		if q.hasBit(p, skavid.bit) {
			count++
		}
	}
	return count
}

func wtAllCrystals(p *game.Player) bool {
	for _, itemID := range wtCrystals {
		if !wtHeld(p, itemID) {
			return false
		}
	}
	return true
}

func (q *watchtower) allPlaced(p *game.Player) bool {
	for _, pillar := range wtPillars {
		if q.getVar(p, pillar.varbit) < 1 {
			return false
		}
	}
	return true
}

// impliedVarbits: the varbits live had set by each stage.
func wtImpliedVarbits(stage int) map[string]int {
	vars := map[string]int{}
	set := func(varbit, value int) { vars[strconv.Itoa(varbit)] = value }
	if stage >= wtStageFingernails {
		set(wtVarbitGuard, 1)
	}
	if stage >= wtStageRelic {
		set(wtVarbitToothGot, 1)
	}
	if stage >= wtStageGutanoth {
		set(wtVarbitGateNW, 1)
	}
	if stage >= wtStageRiddle {
		set(wtVarbitGateBattle, 1)
		set(wtVarbitPuzzle, 1)
	}
	if stage >= wtStageSkavidCryst {
		set(wtVarbitGateEast, 1)
	}
	if stage >= wtStageRecipe {
		set(wtVarbitNightshade, 1)
		set(wtVarbitEnclaveSeen, 1)
	}
	if stage >= wtStageAllCrystals {
		set(wtVarbitRockMined, 1)
		for _, shaman := range wtShamans {
			set(shaman.varbit, 1)
		}
	}
	if stage >= wtStageComplete {
		for _, pillar := range wtPillars {
			set(pillar.varbit, 2)
		}
	}
	return vars
}

// migrate brings a pre-alignment save onto live's stages
// and varbits, once.
func (q *watchtower) migrate(p *game.Player) {
	if p81Attr(p, wtSaveVersionAttr) >= wtSaveVersion {
		return
	}
	p.SetAttribute(wtSaveVersionAttr, wtSaveVersion)
	old := q.stage(p)
	if old <= 0 {
		return
	}
	mapped := old
	if old == 12 {
		mapped = wtStageComplete
	}
	legacy := q.bits(p)
	next := wtImpliedVarbits(mapped)
	for key, value := range q.vars(p) {
		next[key] = value
	}
	set := func(varbit, value int) { next[strconv.Itoa(varbit)] = value }
	if legacy&(1<<wtLegacyMarketWants) != 0 {
		set(wtVarbitGateBattle, 1)
	}
	if legacy&(1<<wtLegacyGoradDead) != 0 {
		set(wtVarbitToothGot, 1)
	}
	kills := (legacy >> wtLegacyKillsShift) & 0x7
	for i := 0; i < kills && i < len(wtShamans); i++ {
		set(wtShamans[i].varbit, 1)
	}
	if mapped < wtStageComplete {
		// The old bits were yellow, grey, cyan, magenta.
		order := []wtPillar{wtPillars[0], wtPillars[3], wtPillars[2], wtPillars[1]}
		for i, pillar := range order {
			if legacy&(1<<(21+i)) != 0 {
				set(pillar.varbit, 1)
			}
		}
	}
	if p81Flag(p, wtLegacySceneAttr) {
		set(wtVarbitEnclaveSeen, 1)
		p.SetAttribute(wtLegacySceneAttr, false)
	}
	p.SetAttribute(wtVarbitsAttr, fmpJSONValue(next))
	if mapped != old {
		q.ownStage(p, mapped)
	}
}

// handleStageChanged: an outside jump resets the varbits
// to what live had by that stage.
func (q *watchtower) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Key != "watchtower" || q.ownChange[event.Player] {
		return
	}
	p := event.Player
	next := wtImpliedVarbits(event.Stage)
	for key := range q.vars(p) {
		if _, kept := next[key]; !kept {
			if varbit, err := strconv.Atoi(key); err == nil {
				fmpSendVarbit(p, varbit, 0)
			}
		}
	}
	p.SetAttribute(wtVarbitsAttr, fmpJSONValue(next))
	p.SetAttribute(wtSaveVersionAttr, wtSaveVersion)
	q.replayVars(p)
}

// ---- journal (the capture's) ----

func (q *watchtower) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return nil
	}
	const blue, red = "<col=000080>", "<col=800000>"
	struck := func(lines ...string) []string {
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = "<str>" + line
		}
		return out
	}
	out := []string{""}
	push := func(lines ...string) { out = append(out, lines...) }

	if stage == wtStageStarted {
		push(blue + "I accepted the challenge of finding the lost " + red + "crystals" + blue + ".")
		if wtHeld(p, wtFingernailsItem) {
			push(blue+"I found some "+red+"fingernails"+blue+" as evidence. I should take them to",
				blue+"the "+red+"Watchtower wizard"+blue+" in the Watchtower.")
		} else {
			push(blue+"I need to "+red+"find evidence"+blue+" of what's happened. It has been",
				blue+"suggested I try searching the "+red+"bushes"+blue+" near the Watchtower.")
		}
		return out
	}
	push(append(struck("I accepted the challenge of finding the lost crystals.",
		"I found some fingernails as evidence. I should take them to",
		"the Watchtower wizard."), "")...)

	if stage <= wtStageRiddle {
		push(blue+"Now I need to "+red+"deal with the tribal ogres.", "",
			blue+"I should search the area to see if I can find any ogres and try",
			blue+"and communicate with the leaders.")
		switch {
		case q.hasBit(p, wtBitHelpedOg):
			push(struck("I returned Og's stolen gold.")...)
		case wtHeld(p, wtGoldItem):
			push(blue + "I have Og's " + red + "stolen gold" + blue + "; I should give it to him for a reward.")
		case q.hasBit(p, wtBitSpokenOg):
			push(blue + "Og wants me to " + red + "retrieve his stolen gold" + blue + " from Toban.")
		}
		switch {
		case q.hasBit(p, wtBitHelpedGrew):
			push(struck("I knocked out one of Gorad's teeth and gave it to Grew.")...)
		case wtHeld(p, wtToothItem):
			push(blue+"I have "+red+"one of Gorad's teeth"+blue+"; I should give it to "+red+"Grew"+blue+" for a",
				blue+"reward.")
		case q.hasBit(p, wtBitSpokenGrew):
			push(blue + "Grew wants me to give him " + red + "one of Gorad's teeth.")
		}
		if q.hasBit(p, wtBitHelpedToban) {
			push(struck("I gave the dragon bones to Toban.")...)
		}
		if q.hasBit(p, wtBitEastGatePaid) {
			push(struck("I gave the gold to the east guard.")...)
		}
		if stage >= wtStageGutanoth {
			push(struck("I gave the ogre relic to the north west guard.")...)
		}
		return out
	}

	if stage == wtStageMap {
		push(append(struck("I have solved the guard's puzzle."),
			blue+"I was given "+red+"a map"+blue+" by the guard.")...)
		if wtHeld(p, wtMapItem) {
			push(blue + "I have it with me now, so I can navigate the skavid caves.")
		}
		push(blue + "I need to " + red + "search the skavid caves.")
		if q.hasBit(p, wtBitLearningSkavid) {
			push("", blue+"I have been taught a few words of the skavid language:", "",
				blue+"ar, nod, gor, ig, cur")
			words := []struct {
				bit  int
				line string
			}{
				{wtBitLearnedIg, "'Cur bidith' - 'Ig'"},
				{wtBitLearnedAr, "'Gor cur' - 'Ar'"},
				{wtBitLearnedCur, "'Bidith tanath' - 'Cur'"},
				{wtBitLearnedNod, "'Tanath gor' - 'Nod'"},
			}
			for _, word := range words {
				if q.hasBit(p, word.bit) {
					push("", red+word.line)
				}
			}
		}
		return out
	}
	push(append(append(struck("I was given a map by the guard.",
		"I need to search the skavid caves."), ""),
		struck("I found my way into the skavid caves.")...)...)

	if stage == wtStageSkavidCryst {
		push(blue+"I have been told that the other crystals are in the "+red+"shamans'",
			red+"enclave"+blue+". I should speak to the "+red+"Watchtower wizard"+blue+" to find out",
			blue+"how to get in.")
		return out
	}
	push(append(struck("I used some cave nightshade to distract the enclave guard."), "")...)

	if stage == wtStageNightshade {
		push(blue+"I need to "+red+"defeat the ogre shamans "+blue+"and "+red+"find the other",
			red+"crystals.")
		return out
	}
	push(struck("I need to defeat the ogre shamans and find the other",
		"crystals.",
		"I tried to defeat the shamans, but they are protected by",
		"powerful magics! I should speak with the Watchtower wizard to",
		"see if he has any advice for me.")...)

	if stage == wtStageRecipe {
		push(blue + "I need to make the " + red + "potion" + blue + " that will " + red + "defeat the ogre shamans" + blue + ".")
		return out
	}
	push(append(append([]string{""},
		struck("I have made the ogre potion.", "I gave the potion to the wizard.",
			"He infused it into a magic ogre potion.", "I need to defeat the ogre shamans.")...),
		"")...)

	left := wtMaxShamans - q.shamansDead(p)
	if stage == wtStageMagicPotion && left > 0 {
		push(blue + "Now I need to " + red + "kill " + itoa(left) + " ogre shaman(s).")
		return out
	}
	push(struck("Now I need to kill 6 ogre shaman(s).")...)
	if stage == wtStageMagicPotion {
		push(blue+"I have destroyed the ogre shamans. I should take the "+red+"crystals"+blue+" to the",
			red+"Watchtower wizard"+blue+".")
		return out
	}
	if stage < wtStageComplete {
		push("", blue+"I need to put the "+red+"crystals"+blue+" on the "+red+"pillars"+blue+" and pull the "+red+"lever"+blue+".")
		return out
	}
	push("", "<str>I need to put the crystals on the pillars and pull the lever.</str>", "",
		"<col=ff0000>QUEST COMPLETE!</col>")
	return out
}

// ---- the spell lock ----

func (q *watchtower) hasReadScroll(p *game.Player) bool {
	return q.stage(p) >= wtStageReadScroll
}

func (q *watchtower) canCastTeleport(event *plugins.CanTeleportEvent) {
	if !strings.EqualFold(strings.TrimSpace(event.SpellName), "watchtower teleport") ||
		q.hasReadScroll(event.Player) {
		return
	}
	deny := false
	event.Allow = &deny
	event.Player.SendMessage(
		"You need to read the Watchtower spell scroll before casting this spell.")
}

// portalLock answers "magic:teleport-quest-lock".
func (q *watchtower) portalLock(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	name, _ := req["name"].(string)
	p, _ := req["player"].(*game.Player)
	if p == nil || !strings.EqualFold(strings.TrimSpace(name), "watchtower teleport") ||
		q.hasReadScroll(p) {
		return
	}
	if _, set := req["refusal"]; !set {
		action, _ := req["action"].(string)
		if action == "" {
			action = "cast this spell"
		}
		req["refusal"] = "You need to read the Watchtower spell scroll to " + action + "."
	}
}

// ---- which conversation plays ----

func (q *watchtower) needsNewPotion(p *game.Player) bool {
	return q.stage(p) == wtStageMagicPotion &&
		q.shamansDead(p) < wtMaxShamans &&
		!wtOwns(p, wtMagicPotionItem) && wtHeld(p, wtPotionItem)
}

func (q *watchtower) wizardVariant(p *game.Player) string {
	switch value := q.stage(p); {
	case value <= 0:
		return "getting-started-speaking-to-the-watchtower-wizard"
	case value == wtStageStarted:
		return "searching-for-evidence-talking-to-the-watchtower-wizard"
	case value == wtStageFingernails:
		return "ogre-investigations-talking-to-the-watchtower-wizard"
	case value == wtStageRelic:
		return "ogre-investigations-talking-to-the-watchtower-wizard-again"
	case value <= wtStageRiddle:
		return "entering-gu-tanoth-talking-to-the-watchtower-wizard-after-gaining-access-to-the-city"
	case value == wtStageMap:
		return "skavid-search-talking-to-the-watchtower-wizard-after-getting-the-skavid-map"
	case value == wtStageSkavidCryst:
		return "skavid-search-talking-to-the-watchtower-wizard-after-learning-to-navigate-the-skavid-caves"
	case value == wtStageNightshade:
		return "entering-the-enclave-talking-to-the-watchtower-wizard-after-discovering-the-shamans-are-invincible"
	case value == wtStageRecipe:
		if wtHeld(p, wtPotionItem) {
			return "entering-the-enclave-talking-to-the-watchtower-wizard-after-making-the-potion"
		}
		return "entering-the-enclave-talking-to-the-watchtower-wizard-after-discovering-the-shamans-are-invincible-talking-to-the-watchtower-wizard-again"
	case value == wtStageMagicPotion:
		if q.needsNewPotion(p) {
			return "entering-the-enclave-talking-to-the-watchtower-wizard-after-making-the-potion"
		}
		if wtAllCrystals(p) {
			return "reviving-the-watchtower-talking-to-the-watchtower-wizard-with-all-the-crystals"
		}
		if q.shamansDead(p) >= wtMaxShamans {
			return "entering-the-enclave-returning-to-the-watchtower-wizard-after-killing-the-shamans-without-mining-the-rock"
		}
		return "entering-the-enclave-talking-to-the-watchtower-wizard-before-killing-the-shamans"
	case value == wtStageAllCrystals:
		return "reviving-the-watchtower-talking-to-the-watchtower-wizard-again"
	}
	return "post-quest-talking-to-the-watchtower-wizard"
}

func wtOtherWizardVariant(value int) string {
	switch {
	case value <= 0:
		return "getting-started-speaking-to-a-wizard"
	case value == wtStageStarted:
		return "searching-for-evidence-speaking-to-a-wizard"
	case value == wtStageFingernails:
		return "ogre-investigations-talking-to-a-wizard"
	case value == wtStageRelic:
		return "ogre-investigations-talking-to-a-wizard-2"
	case value <= wtStageRiddle:
		return "entering-gu-tanoth-talking-to-the-wizards-after-gaining-access-to-the-city"
	case value == wtStageMap:
		return "skavid-search-talking-to-the-wizards-after-getting-the-skavid-map"
	case value == wtStageSkavidCryst:
		return "skavid-search-talking-to-the-wizards-after-learning-to-navigate-the-skavid-caves"
	case value == wtStageNightshade:
		return "entering-the-enclave-talking-to-the-wizards-after-discovering-the-shamans-are-invincible"
	case value == wtStageRecipe:
		return "entering-the-enclave-talking-to-the-watchtower-wizard-after-discovering-the-shamans-are-invincible-talking-to-the-wizards-after-learning-the-potion-recipe"
	case value == wtStageMagicPotion:
		return "reviving-the-watchtower-talking-to-a-wizard"
	case value == wtStageAllCrystals:
		return "reviving-the-watchtower-talking-to-a-wizard-before-activating-the-generator"
	}
	return "post-quest-talking-to-a-wizard"
}

func (q *watchtower) ogVariant(p *game.Player) string {
	value := q.stage(p)
	if value < wtStageFingernails || value >= wtStageRelic {
		return ""
	}
	if q.hasBit(p, wtBitHelpedOg) {
		return "ogre-investigations-og-speaking-to-og-after-giving-him-toban-s-gold"
	}
	if q.hasBit(p, wtBitSpokenOg) {
		return "ogre-investigations-og-speaking-to-og-again"
	}
	return "ogre-investigations-og"
}

func (q *watchtower) grewVariant(p *game.Player) string {
	value := q.stage(p)
	if q.hasBit(p, wtBitHelpedGrew) && value >= wtStageFingernails && value < wtStageComplete {
		return "ogre-investigations-grew-speaking-to-grew-after-giving-him-gorad-s-tooth"
	}
	if value < wtStageFingernails || value >= wtStageRelic {
		return ""
	}
	if q.hasBit(p, wtBitSpokenGrew) {
		return "ogre-investigations-grew-speaking-to-grew-again"
	}
	return "ogre-investigations-grew"
}

func (q *watchtower) tobanVariant(p *game.Player) string {
	value := q.stage(p)
	if value < wtStageFingernails || value >= wtStageRelic {
		return ""
	}
	if q.hasBit(p, wtBitHelpedToban) {
		return "ogre-investigations-toban-speaking-to-toban-after-giving-him-dragon-bones"
	}
	if q.hasBit(p, wtBitSpokenToban) {
		return "ogre-investigations-toban-speaking-to-toban-again"
	}
	return "ogre-investigations-toban"
}

func (q *watchtower) cityGuardVariant(p *game.Player) string {
	switch value := q.stage(p); {
	case value < wtStageGutanoth:
		return ""
	case value == wtStageGutanoth:
		return "entering-gu-tanoth-seeking-passage"
	case value == wtStageRiddle:
		if wtHeld(p, wtDeathRuneItem) {
			return "entering-gu-tanoth-seeking-passage-using-the-death-rune-on-the-guard-or-talking-to-him-with-it"
		}
		return "entering-gu-tanoth-seeking-passage-talking-to-the-city-guard-again"
	}
	return "entering-gu-tanoth-seeking-passage-talking-to-him-after-having-given-him-the-rune"
}

func (q *watchtower) battlementVariant(p *game.Player) string {
	if q.getVar(p, wtVarbitGateBattle) == 1 {
		return "entering-gu-tanoth-ogre-guard-talking-to-the-ogre-guard-again"
	}
	return "entering-gu-tanoth-ogre-guard"
}

func (q *watchtower) scaredSkavidVariant(p *game.Player) string {
	if q.stage(p) < wtStageMap {
		return ""
	}
	if !q.hasBit(p, wtBitLearningSkavid) {
		return "skavid-search-scared-skavid"
	}
	if q.learnedWords(p) >= len(wtSkavids) {
		return "skavid-search-talking-to-the-scared-skavid-after-learning-skavid"
	}
	return "skavid-search-scared-skavid-talking-to-the-scared-skavid-again"
}

func (q *watchtower) toothDone(p *game.Player) bool {
	return wtOwns(p, wtToothItem) || q.hasBit(p, wtBitHelpedGrew) ||
		q.stage(p) >= wtStageRelic
}

func (q *watchtower) variantFor(p *game.Player, npcID int) string {
	value := q.stage(p)
	switch {
	case npcID == wtWizardNPC:
		return q.wizardVariant(p)
	case npcID == wtOtherWizardNPCs[0] || npcID == wtOtherWizardNPCs[1] ||
		npcID == wtOtherWizardNPCs[2]:
		return wtOtherWizardVariant(value)
	case npcID == wtTowerGuardNPC:
		return "getting-started-speaking-to-a-tower-guard"
	case npcID == wtOgNPC:
		return q.ogVariant(p)
	case npcID == wtGrewNPC:
		return q.grewVariant(p)
	case npcID == wtTobanNPC:
		return q.tobanVariant(p)
	case npcID == wtGoradNPC:
		if q.toothDone(p) {
			return "ogre-investigations-grew-talking-to-gorad-after-getting-his-tooth"
		}
		return "ogre-investigations-grew-facing-gorad"
	case npcID == wtBattlementNPC:
		return q.battlementVariant(p)
	case npcID == wtBridgeGuardNPC:
		return "entering-gu-tanoth-talking-to-the-southern-ogre-guard"
	case npcID == wtCityGuardNPC:
		return q.cityGuardVariant(p)
	case npcID == wtScaredSkavidNPC:
		return q.scaredSkavidVariant(p)
	case npcID == wtMadSkavidNPC:
		if value >= wtStageSkavidCryst {
			return "skavid-search-the-mad-skavid-talking-to-the-mad-skavid-again"
		}
		if value == wtStageMap && q.learnedWords(p) >= len(wtSkavids) {
			return "skavid-search-the-mad-skavid"
		}
		return ""
	case npcID == wtEnclaveGuardNPC:
		if value < wtStageSkavidCryst {
			return "entering-the-enclave-talking-to-an-enclave-guard-before-getting-the-mad-skavid-s-crystal"
		}
		return "entering-the-enclave-talking-to-an-enclave-guard"
	case npcID == wtOgreChieftainNPC && wtInBox(p, 2560, 2623, 9408, 9471):
		return "entering-the-enclave-inside-the-enclave-talking-to-an-ogre-chieftain"
	}
	if skavid, ok := wtSkavids[npcID]; ok {
		if value >= wtStageMap {
			return skavid.variant
		}
		return ""
	}
	for _, shaman := range wtShamans {
		if npcID == shaman.ids[0] || npcID == shaman.ids[1] {
			return "entering-the-enclave-inside-the-enclave-talking-to-an-ogre-shaman"
		}
	}
	return ""
}

func (q *watchtower) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if variant := q.variantFor(ctx.Player, ctx.NpcID); variant != "" {
		return p81Variant(wtPage, variant)
	}
	return nil
}

// ---- prose conditions ----

func (q *watchtower) eastGateOpen(p *game.Player) bool {
	return q.hasBit(p, wtBitEastGatePaid)
}

func (q *watchtower) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !conditionPagesHas(event.Pages, wtPage) &&
		!conditionPagesHas(event.Pages, wtGuardPage) {
		return nil
	}
	p, npcID, stepID := event.Player, event.NpcID, event.StepID
	value := strings.ToLower(event.Text)
	has := func(itemID int) bool { return wtHeld(p, itemID) }
	bank := func(itemID int) bool { return wtBankHas(p, itemID) }
	owns := func(itemID int) bool { return wtOwns(p, itemID) }
	answer := func(v bool) *bool { return p81Answer(v) }
	contains := func(s string) bool { return strings.Contains(value, s) }

	// The newer transcript wording first.
	bush, searching := q.searchingBush[p]
	if contains("before starting the quest, the bush with the fingernails") {
		return answer(q.stage(p) <= 0 && searching && bush == wtFingernailsItem)
	}
	if contains("before starting the quest") {
		return answer(q.stage(p) <= 0 && (!searching || bush != wtFingernailsItem))
	}
	if contains("the first time after starting the quest") {
		return answer(q.stage(p) >= wtStageStarted)
	}
	if contains("looking at the broken bridge") {
		return answer(false)
	}
	if contains("entering the tunnel") {
		return answer(true)
	}
	if npcID == wtOgNPC && contains("if the player has the gold") {
		return answer(has(wtGoldItem))
	}
	if npcID == wtOgNPC && value == "otherwise:" {
		return answer(!has(wtGoldItem))
	}
	if contains("the first part he takes") {
		return answer(q.relicPartsHeld(p) == 1)
	}
	if contains("each later part") {
		return answer(q.relicPartsHeld(p) >= 2)
	}
	if value == "the first time:" {
		return answer(q.getVar(p, wtVarbitGateEast) == 0 && !q.eastGateOpen(p))
	}
	if contains("afterwards, without a gold bar") {
		return answer(q.getVar(p, wtVarbitGateEast) == 1 &&
			!q.eastGateOpen(p) && !has(wtGoldBarItem))
	}
	if contains("afterwards, with a gold bar") {
		return answer(q.getVar(p, wtVarbitGateEast) == 1 &&
			!q.eastGateOpen(p) && has(wtGoldBarItem))
	}
	if contains("after giving him the gold") {
		return answer(q.eastGateOpen(p))
	}
	if contains("with a relic part") {
		return answer(has(wtRelicParts[0]) || has(wtRelicParts[1]) || has(wtRelicParts[2]))
	}
	if contains("with nothing") {
		return answer(!has(wtRelicParts[0]) && !has(wtRelicParts[1]) && !has(wtRelicParts[2]))
	}
	if contains("after giving him the rock cake") {
		return answer(q.hasBit(p, wtBitMarketGiven))
	}
	if contains("without an ogre rockcake") {
		return answer(!has(wtRockCakeItem) && !q.hasBit(p, wtBitMarketGiven))
	}
	if contains("with an ogre rockcake") {
		return answer(has(wtRockCakeItem) && !q.hasBit(p, wtBitMarketGiven))
	}
	if contains("with no space for the map") {
		return answer(p.Inventory() != nil && p.Inventory().IsFull() &&
			p.Inventory().GetAmount(wtDeathRuneItem) != 1)
	}
	if contains("without the skavid map") {
		return answer(!has(wtMapItem))
	}
	if contains("without a light source or a tinderbox") {
		return answer(!ltHasLightSource(p) && !has(wtTinderboxItem))
	}
	if contains("before the scared skavid has taught") {
		return answer(!q.hasBit(p, wtBitLearningSkavid))
	}
	if contains("searching the shaman robe before killing all the shamans") {
		return answer(q.shamansDead(p) < wtMaxShamans)
	}

	// The older wording.
	if contains("with no evidence to show him") {
		any := has(wtFingernailsItem)
		for _, decoy := range wtDecoys {
			any = any || has(decoy.item)
		}
		return answer(!any)
	}
	if contains("with any of the evidence besides fingernails") {
		any := false
		for _, decoy := range wtDecoys {
			any = any || has(decoy.item)
		}
		return answer(!has(wtFingernailsItem) && any)
	}
	if contains("with the fingernails") {
		return answer(has(wtFingernailsItem))
	}
	for _, cond := range wtBushConditions {
		if contains(cond.label) {
			return answer(searching && bush == cond.item && !has(cond.item))
		}
	}
	if contains("searching the same bush after finding an item in it") {
		return answer(searching && bush > 0 && has(bush))
	}
	if contains("finding nothing") {
		return answer(searching && bush == 0)
	}
	if contains("without dragon bones") {
		return answer(!has(wtDragonBonesItem))
	}
	if contains("with dragon bones") {
		return answer(has(wtDragonBonesItem))
	}
	if contains("with toban's key") {
		return answer(has(wtKeyItem))
	}
	if contains("without toban's key") {
		return answer(!has(wtKeyItem))
	}
	if contains("if the player no longer has the key") {
		return answer(!owns(wtKeyItem))
	}
	if contains("if the player has the key on them") {
		return answer(has(wtKeyItem))
	}
	if contains("if the player has the key stored somewhere") {
		return answer(bank(wtKeyItem))
	}
	if contains("if the player has the relic part on them") {
		switch stepID {
		case "9Vr3sO":
			return answer(has(wtRelicParts[2]))
		case "rnvWxa":
			return answer(has(wtRelicParts[0]))
		case "_zSkbp":
			return answer(has(wtRelicParts[1]))
		}
		return answer(has(wtRelicParts[0]) || has(wtRelicParts[1]) || has(wtRelicParts[2]))
	}
	if contains("if the player lost the relic part") ||
		contains("if the player doesn't have the relic part") {
		switch stepID {
		case "dgZQL8":
			return answer(!owns(wtRelicParts[1]))
		case "qlelFq":
			return answer(!owns(wtRelicParts[0]))
		}
		return answer(!owns(wtRelicParts[0]) && !owns(wtRelicParts[1]) && !owns(wtRelicParts[2]))
	}
	if contains("if the relic part is stored somewhere") {
		switch stepID {
		case "U7LsnZ":
			return answer(bank(wtRelicParts[1]))
		case "JvNuhW":
			return answer(bank(wtRelicParts[0]))
		}
		return answer(bank(wtRelicParts[0]) || bank(wtRelicParts[1]) || bank(wtRelicParts[2]))
	}
	if contains("without the ogre tooth") {
		return answer(!has(wtToothItem))
	}
	if contains("with the ogre tooth") {
		return answer(has(wtToothItem))
	}
	if contains("after killing gorad") {
		return answer(q.getVar(p, wtVarbitToothGot) == 1)
	}
	if contains("if the player has the relic in their inventory") {
		return answer(has(wtRelicItem))
	}
	if contains("if the player lost the relic") {
		return answer(!owns(wtRelicItem))
	}
	if contains("if the player stored the relic somewhere") {
		return answer(bank(wtRelicItem))
	}
	if contains("if the player is not carrying the relic") {
		return answer(!has(wtRelicItem))
	}
	if contains("if the player is carrying the relic") {
		return answer(has(wtRelicItem))
	}
	if contains("if the player doesn't have 20 coins") {
		return answer(p.Inventory().GetAmount(wtCoinsItem) < 20)
	}
	if contains("if the player has 20 coins") {
		return answer(p.Inventory().GetAmount(wtCoinsItem) >= 20)
	}
	if contains("if the player does not have a skavid map in their inventory or bank") {
		return answer(!owns(wtMapItem))
	}
	if contains("if the player has a skavid map in their bank") {
		return answer(bank(wtMapItem))
	}
	if contains("if the player has a skavid map in their inventory") {
		return answer(has(wtMapItem))
	}
	if contains("with a light source but no tinderbox") {
		return answer(ltHasLightSource(p) && !has(wtTinderboxItem))
	}
	if contains("if the player has the crystal on them") {
		return answer(has(wtCrystalYellow))
	}
	if contains("if the player doesn't have the crystal") {
		return answer(!owns(wtCrystalYellow))
	}
	if contains("if the crystal is stored somewhere") {
		if stepID == "Sm4F0t" {
			return answer(bank(wtCrystalMagenta))
		}
		return answer(bank(wtCrystalYellow))
	}
	if contains("if the player lost the crystal") {
		return answer(!q.complete(p) && !owns(wtCrystalMagenta))
	}
	if contains("if the player has the crystal") {
		return answer(q.complete(p) || has(wtCrystalMagenta))
	}
	kills := q.shamansDead(p)
	for word, count := range map[string]int{
		"after killing one shaman": 1, "after killing two shamans": 2,
		"after killing three shamans": 3, "after killing four shamans": 4,
		"after killing five shamans": 5,
	} {
		if contains(word) {
			return answer(kills == count)
		}
	}
	if contains("after killing the last shaman") {
		return answer(kills >= wtMaxShamans && !owns(wtCrystalCyan))
	}
	if contains("searching the shaman robe while already having the crystal") {
		return answer(q.complete(p) || owns(wtCrystalCyan))
	}
	if contains("searching the shaman robe while not having the crystal") {
		return answer(!q.complete(p) && !owns(wtCrystalCyan))
	}
	if contains("if the player has read the spell scroll") {
		return answer(q.hasReadScroll(p))
	}
	if contains("if the player has not read the spell scroll") {
		return answer(!q.hasReadScroll(p))
	}
	if contains("if the player lost the spell scroll") {
		return answer(!owns(wtScrollItem))
	}
	if contains("if the player has the spell scroll") {
		return answer(has(wtScrollItem))
	}
	return nil
}

// ---- lines: what live does as each shows ----

const (
	wtLineStartSearch   = "Try searching the surrounding area."
	wtLineNailsThrown   = "You could start by checking out the ogre settlements around here."
	wtLineDecoy         = "I have this [robe/dagger/armour/eyepatch]..."
	wtLineOgKey         = "Here is a key to the chest it's in."
	wtLineOgGold        = "Well, well, the little t'ing has got it!"
	wtLineOgPartAgain   = "Grrr, why do I bother?"
	wtLineOgKeyAgain    = "Stoopid! Take another and don't lose it!"
	wtLineMadAgain      = "Alright, take this one then..."
	wtLineGrewAgain     = "I suppose you want another?"
	wtLineGrewPartAgain = "Stupid morsel, I have another."
	wtLineGorad         = "You shut your face! I smack you till you dead and sorry!"
	wtLineRelicFirst    = "Ah, it's part of an old ogre statue."
	wtLineRelicMore     = "Ah, it's more of that old ogre statue."
	wtLineRelicAssemble = "Well, if you ever want to make friends with an ogre"
	wtLineNWStop        = "Stop, creature! Only ogres and their friends allowed in this city."
	wtLineNWWelcome     = "It's got the statue of Dalgroth."
	wtLineNWPass        = "It's the small creature; you may pass."
	wtLineEastAsks      = "You will be my friend only with gold."
	wtLineEastTakes     = "It's brought it! On your way."
	wtLineEastPass      = "I know you, creature; you may pass."
	wtLineGiftAsked     = "Prove it to us with a gift."
	wtLineCakeTaken     = "Well, well, look at this. My favourite: rock cake!"
	wtLineRiddle        = "I want you to bring me an item: I will give you all the letters of this item"
	wtLineSkavidTeach   = "You will have to learn skavid, otherwise they will not talks to you."
	wtLineSkavidShout   = "You shut your mouth! Don't tell them anything!"
	wtLineSkavidCry     = "Tanath cur, tanath cur!"
	wtLineMadCrystal    = "The others are with the shamans in the enclave"
	wtLineNightshade    = "What is this? Arrrrgh! I cannot stand this plant!"
	wtLineRecipe        = "Collect a guam leaf, add jangerberries, then mix in some ground bat bones."
	wtLineInfuse        = "That's great news; let me infuse it with magic..."
	wtLineInfused       = "Here it is - a dangerous substance."
	wtLinePillars       = "Put the crystals on the pillars there and throw the lever"
)

func wtPagesHas(pages []game.TranscriptPageRef) bool {
	for _, ref := range pages {
		if ref.Page == wtPage || ref.Page == wtGuardPage {
			return true
		}
	}
	return false
}

func (q *watchtower) startQuest(p *game.Player) {
	if q.stage(p) >= wtStageStarted {
		return
	}
	q.ownStage(p, wtStageStarted)
	p.SendMessage("You've started a new quest: <col=081190>Watchtower</col>")
}

func (q *watchtower) handInNextPart(p *game.Player) {
	queue := q.relicQueue[p]
	if len(queue) == 0 {
		return
	}
	index := queue[0]
	q.relicQueue[p] = queue[1:]
	itemID := wtRelicParts[index]
	if !wtHeld(p, itemID) || q.hasBit(p, 6+index) {
		return
	}
	wtTake(p, itemID, 1)
	q.setBit(p, 6+index)
}

func (q *watchtower) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !wtPagesHas(event.Pages) {
		return
	}
	p, npc, text := event.Player, event.NPC, event.Text
	starts := func(line string) bool { return strings.HasPrefix(text, line) }

	switch {
	case starts(wtLineStartSearch):
		event.Before = func() { q.startQuest(p) }
	case starts(wtLineNailsThrown):
		event.Before = func() {
			if q.stage(p) != wtStageStarted || !wtHeld(p, wtFingernailsItem) {
				return
			}
			wtTake(p, wtFingernailsItem, 1)
			q.ownStage(p, wtStageFingernails)
		}
	case text == wtLineDecoy:
		for _, decoy := range wtDecoys {
			if wtHeld(p, decoy.item) {
				event.Text = "I have this " + decoy.name + "..."
				break
			}
		}
	case starts(wtLineOgKey):
		event.Before = func() {
			q.setBit(p, wtBitSpokenOg)
			wtGive(p, wtKeyItem)
		}
	case starts(wtLineOgGold):
		event.Before = func() {
			if !wtHeld(p, wtGoldItem) {
				return
			}
			wtTake(p, wtGoldItem, 1)
			wtGive(p, wtRelicParts[0])
			q.setBit(p, wtBitHelpedOg)
		}
	case starts(wtLineOgKeyAgain):
		event.Before = func() { wtGive(p, wtKeyItem) }
	case starts(wtLineMadAgain):
		event.Before = func() { wtGive(p, wtCrystalMagenta) }
	case starts(wtLineOgPartAgain):
		event.Before = func() { wtGive(p, wtRelicParts[0]) }
	case starts(wtLineGrewAgain):
		event.Before = func() { wtGive(p, wtCrystalYellow) }
	case starts(wtLineGrewPartAgain):
		event.Before = func() { wtGive(p, wtRelicParts[1]) }
	case text == wtLineGorad:
		event.After = func() { wtAttack(npc, p) }
	case starts(wtLineRelicFirst) || starts(wtLineRelicMore):
		event.Before = func() { q.handInNextPart(p) }
	case starts(wtLineRelicAssemble):
		event.HoldTicks = 3
		event.After = func() { q.assembleRelic(p, npc) }
	case starts(wtLineNWStop):
		event.Before = func() { q.setVar(p, wtVarbitGateNW, 1) }
	case starts(wtLineNWWelcome):
		event.Before = func() {
			if !wtHeld(p, wtRelicItem) {
				return
			}
			wtTake(p, wtRelicItem, 1)
			q.setVar(p, wtVarbitGateNW, 1)
			q.advance(p, wtStageGutanoth)
		}
		event.After = func() { q.walkThroughGate(p, wtNWGate) }
	case text == wtLineNWPass:
		event.After = func() { q.walkThroughGate(p, wtNWGate) }
	case starts(wtLineEastAsks):
		event.Before = func() { q.setVar(p, wtVarbitGateEast, 1) }
	case text == wtLineEastTakes || text == wtLineEastPass:
		if text == wtLineEastTakes {
			event.Before = func() {
				if !wtHeld(p, wtGoldBarItem) {
					return
				}
				wtTake(p, wtGoldBarItem, 1)
				q.setBit(p, wtBitEastGatePaid)
			}
		}
		event.After = func() { q.walkThroughGate(p, wtEastGate) }
	case starts(wtLineGiftAsked):
		event.Before = func() { q.setVar(p, wtVarbitGateBattle, 1) }
	case starts(wtLineCakeTaken):
		event.Before = func() {
			if !wtHeld(p, wtRockCakeItem) {
				return
			}
			wtTake(p, wtRockCakeItem, 1)
			q.setBit(p, wtBitMarketGiven)
		}
	case starts(wtLineRiddle) && q.stage(p) == wtStageGutanoth:
		event.Before = func() {
			q.setVar(p, wtVarbitPuzzle, 1)
			q.advance(p, wtStageRiddle)
		}
	case starts(wtLineSkavidTeach):
		event.HoldTicks = 6
		event.After = func() {
			q.silenceSkavid(p, npc, wtLineSkavidShout, wtLineSkavidCry)
		}
	case (text == wtLineSkavidShout || text == wtLineSkavidCry) &&
		event.Step.Presentation == "overhead":
		event.Skip = true
	case starts(wtLineMadCrystal):
		event.Before = func() {
			wtGive(p, wtCrystalMagenta)
			q.advance(p, wtStageSkavidCryst)
		}
	case starts(wtLineRecipe):
		event.Before = func() { q.advance(p, wtStageRecipe) }
	case text == wtLineInfuse:
		event.HoldTicks = 4
		event.After = func() {
			p.SendMessage("The wizard mutters strange words over the liquid...")
		}
	case starts(wtLineInfused):
		event.Before = func() {
			if !wtHeld(p, wtPotionItem) {
				return
			}
			wtTake(p, wtPotionItem, 1)
			wtGive(p, wtMagicPotionItem)
			q.advance(p, wtStageMagicPotion)
		}
	case starts(wtLinePillars):
		event.Before = func() { q.advance(p, wtStageAllCrystals) }
	default:
		q.skavidLine(event)
	}
	// The scared skavid's placeholder and the nightshade
	// line run alongside, as upstream's lines() does.
	if event.NPCID == 4378 && event.Text == "[Cur tanath!/Gor nod!/...]" {
		event.Text = "Cur tanath!"
	}
	if starts(wtLineNightshade) && q.distracted[p] {
		event.After = func() {
			delete(q.distracted, p)
			q.later(p, 1, func() { q.runPastGuards(p) })
		}
	}
}

// skavidLine marks a teaching skavid's word learned as
// the right reply shows.
func (q *watchtower) skavidLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	skavid, ok := wtSkavids[event.NPCID]
	if !ok {
		return
	}
	steps := q.variantSteps(skavid.variant)
	if !q.hasBit(p, wtBitLearningSkavid) && event.Step.Type == "line" &&
		event.Text == "Bidith tanath..." && len(steps) > 0 {
		event.Text = steps[0].Text
		return
	}
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text != skavid.word {
				continue
			}
			for _, reply := range option.Steps {
				if reply.Type == "line" && event.Text == reply.Text {
					bit := skavid.bit
					event.Before = func() { q.setBit(p, bit) }
				}
			}
		}
	}
}

func (q *watchtower) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.caveChoice(p, event.Option)
	switch {
	case event.NPCID == wtTobanNPC && event.Option == "I could do something for you...":
		q.setBit(p, wtBitSpokenToban)
	case event.NPCID == wtGrewNPC && event.Option == "Don't eat me; I can help you.":
		q.setBit(p, wtBitSpokenGrew)
	case event.NPCID == wtScaredSkavidNPC &&
		event.Option == "Okay, okay, I'm not going to hurt you.":
		q.setBit(p, wtBitLearningSkavid)
	case event.NPCID == wtTobanNPC &&
		event.Option == "I can't find the relic part you gave me.":
		if !wtOwns(p, wtRelicParts[2]) && q.hasBit(p, wtBitHelpedToban) &&
			!q.hasBit(p, 8) {
			q.later(p, 1, func() { wtGive(p, wtRelicParts[2]) })
		}
	}
}

// ---- dialogue actions and messages ----

func (q *watchtower) handleMessage(event *game.NpcDialogueActionEvent) {
	p := event.Player
	box := func(items ...int) { event.Box = &game.NpcDialogueBox{Items: items} }
	switch event.StepID {
	case "0-eoVh": // Toban's relic part for the dragon bones
		wtTake(p, wtDragonBonesItem, 1)
		wtGive(p, wtRelicParts[2])
		q.setBit(p, wtBitHelpedToban)
		box(wtRelicParts[2])
	case "qdm4Oz": // Toban's chest: the chest opens it
	case "EGhmsB":
		box(wtRelicParts[0])
	case "g2LcFM": // Grew: the part and the yellow crystal
		wtTake(p, wtToothItem, 1)
		wtGive(p, wtRelicParts[1])
		if !wtHeld(p, wtCrystalYellow) {
			giveReward(p, wtCrystalYellow, 1)
		}
		q.setBit(p, wtBitHelpedGrew)
		box(wtRelicParts[1], wtCrystalYellow)
	case "kS6m_z": // the wizard's assembled relic
		if q.stage(p) != wtStageFingernails || q.relicPartsHeld(p) < 3 {
			return
		}
		wtGive(p, wtRelicItem)
		q.ownStage(p, wtStageRelic)
		box(wtRelicItem)
	case "KRA6Uf":
		wtGive(p, wtRelicItem)
		box(wtRelicItem)
	case "WGTZbp":
		box(wtRockCakeItem)
	case "WySYmL": // the death rune for the map
		wtTake(p, wtDeathRuneItem, 1)
		wtGive(p, wtMapItem)
		q.advance(p, wtStageMap)
		box(wtMapItem)
	case "F_ChuY":
		wtGive(p, wtMapItem)
		box(wtMapItem)
	case "-ZqDtE":
		box(wtCrystalMagenta)
	case "KXRXHc":
		giveReward(p, wtCrystalCyan, 1)
		box(wtCrystalCyan)
	case "LGWwUr":
		box(wtShamanRobeItem, wtCrystalCyan)
	case "BOIu3d":
		wtGive(p, wtCrystalCyan)
		box(wtShamanRobeItem, wtCrystalCyan)
	case "55Yxf-":
		box(wtCrystalGrey)
	case "kRiiBJ": // talking to a shaman: the blast
		wtDamage(p, 20)
	case "MPH1Oe": // attacking a shaman
		wtDamage(p, 30)
	case "a11a16": // city guard: "You are under attack!"
		wtAttack(event.NPC, p)
	case "Hc4rny", "QGCKsr", "qpwWbO", "VSYvDt", "EAAUUD", "UT4_jQ", "Z7N4ZW", "zrDead":
		event.Handled = true
		event.End = true
	}
}

var wtAttackSteps = map[string]bool{
	"7Todw2": true, "fPxWjU": true, "0AF8qI": true, "n72ZBl": true,
	"qS75F0": true, "LvlTzx": true, "WdYOsW": true,
}
var wtPushbackSteps = map[string]bool{"ECbzBh": true, "yOnYb4": true}

func (q *watchtower) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" ||
		!wtPagesHas(event.Pages) {
		return
	}
	p := event.Player
	if q.caveAnswer(event) {
		event.Handled = true
		return
	}
	if event.Kind == "message" {
		q.handleMessage(event)
		return
	}
	switch {
	case wtAttackSteps[event.StepID]:
		event.Handled = true
		attacker := event.NPC
		if event.StepID == "7Todw2" || event.StepID == "fPxWjU" {
			// Og's and Grew's "Guards!": one of their ogres.
			attacker = wtNearestNpc(q, p, func(npc *game.NPC) bool {
				id := npc.ContentID()
				return id == 136 || id == 2095 || id == wtChiefsOgreNPC
			}, 12)
		}
		wtAttack(attacker, p)
	case wtPushbackSteps[event.StepID]:
		event.Handled = true
		wtDamage(p, 3)
	case event.StepID == "rEZMuS": // the toll paid: the jump
		event.Handled = true
		q.payToll(p)
	case event.StepID == "DdGVML": // the gate line's after walks
		event.Handled = true
	case event.StepID == "ZA8RuD": // Gorad hits for 12
		event.Handled = true
		if event.NPC != nil {
			event.NPC.PerformAnimation(wtSeqOgreStrike, 0)
		}
		wtDamage(p, 12)
	case event.StepID == "IAWRsb":
		event.Handled = true
		wtGive(p, wtScrollItem)
	case event.StepID == "-QBFep":
		event.Handled = true
		wtGive(p, wtMapItem)
	default:
		items := map[string]int{
			"dQ-zw3": wtFingernailsItem, "C8UbfC": wtOldRobeItem,
			"Xje1jx": wtUnusualArmourItem, "Bt1nR2": wtDamagedDaggerItem,
			"h6thcG": wtEyePatchItem,
		}
		if itemID, ok := items[event.StepID]; ok {
			event.Handled = true
			wtGive(p, itemID)
			return
		}
		switch event.StepID {
		case "dd7KHH", "v-vEZl", "ATVVrG", "wq3K7d", "tTts4h":
			event.Handled = true
		}
	}
}

// ---- the Watchtower itself ----

func (q *watchtower) climbTo(p *game.Player, tile game.Location) {
	destination := tile
	q.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: p, Destination: &destination,
	})
}

// climbAfterChat climbs once the guard's line closes,
// unless the player walked off meanwhile.
func (q *watchtower) climbAfterChat(p *game.Player, tile game.Location) {
	from := p.Location()
	ticks := 0
	var step func()
	step = func() {
		ticks++
		if !p.IsRegistered() || ticks > 100 || p.Location() != from {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			q.rt.p81Later(p, 1, step)
			return
		}
		q.climbTo(p, tile)
	}
	q.rt.p81Later(p, 1, step)
}

func (q *watchtower) climbTowerLadder(p *game.Player, at game.Location) bool {
	if at.X != 2544 || at.Y != 3111 {
		return false
	}
	if q.stage(p) <= 0 {
		q.play(p, wtTowerGuardNPC, "getting-started-attempting-to-climb-the-ladder", nil)
		return true
	}
	if q.getVar(p, wtVarbitGuard) == 0 {
		q.setVar(p, wtVarbitGuard, 1)
		q.play(p, wtTowerGuardNPC, "getting-started-attempting-to-climb-the-ladder", nil)
		q.climbAfterChat(p, wtTowerFirst)
		return true
	}
	q.climbTo(p, wtTowerFirst)
	return true
}

func (q *watchtower) climbToTopFloor(p *game.Player, at game.Location) bool {
	if !q.complete(p) || at.X != 2549 || at.Y != 3111 || at.Z != 1 {
		return false
	}
	q.climbTo(p, wtTopFloorCopy)
	return true
}

// claimLadder answers "ladders:climb".
func (q *watchtower) claimLadder(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	at := game.Location{}
	if event.Object != nil {
		at = event.Object.Location()
	}
	switch event.ObjectID {
	case wtTowerLadderObj:
		if q.climbTowerLadder(event.Player, at) {
			event.Handled = true
		}
	case wtTopLadderUpObj:
		if q.climbToTopFloor(event.Player, at) {
			event.Handled = true
		}
	case wtTobanLadderObj:
		event.Handled = true
		q.tobanLadder(event.Player)
	}
}

func (q *watchtower) climbTrellis(p *game.Player) bool {
	if wtLevel(p, game.SkillAgility) < 18 {
		p.SendMessage("You need an Agility level of 18 to climb this wall.")
		return true
	}
	if agility.IsBusy(p) {
		return true
	}
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.MsgStep("You climb up the wall..."),
		agility.MsgStep("...and squeeze in through the window."),
		agility.AnimStep(wtSeqClimb, 0),
		agility.WaitStep(2),
		agility.TeleStep(wtTrellisTop),
		agility.RunStep(func(p *game.Player) {
			p.Skills().AddExperiences(game.SkillAgility, 31)
		}),
	}, true)
	return true
}

func (q *watchtower) searchBush(p *game.Player, objectID int) bool {
	item, ok := wtBushes[objectID]
	if !ok {
		return false
	}
	p.PerformAnimation(wtSeqSearchBush, 0)
	q.searchingBush[p] = item
	q.play(p, wtTowerGuardNPC, "searching-for-evidence-searching-the-bushes", nil)
	q.later(p, 1, func() { delete(q.searchingBush, p) })
	return true
}

// ---- the wizard's relic ----

func (q *watchtower) relicSteps(p *game.Player) ([]definition.DialogueStep, []int) {
	variant := "ogre-investigations-assembling-the-relic"
	partLines := [][]definition.DialogueStep{
		q.conditionSteps(variant, "c6SUn4"),
		q.conditionSteps(variant, "XLwHKL"),
		q.conditionSteps(variant, "Dp7Zpc"),
	}
	first := q.conditionSteps(variant, "SjAiJr")
	more := q.conditionSteps(variant, "uNxIgi")
	done := q.conditionSteps(variant, "HQGBKU")
	var steps []definition.DialogueStep
	var queue []int
	count := q.relicPartsHeld(p)
	for index, itemID := range wtRelicParts {
		if q.hasBit(p, 6+index) || !wtHeld(p, itemID) {
			continue
		}
		queue = append(queue, index)
		steps = append(steps, partLines[index]...)
		count++
		if count == 1 {
			steps = append(steps, first...)
		} else {
			steps = append(steps, more...)
		}
	}
	if count == len(wtRelicParts) {
		steps = append(steps, done...)
	} else if len(steps) > 0 {
		steps = append(steps,
			q.variantSteps("ogre-investigations-talking-to-the-watchtower-wizard")...)
	}
	return steps, queue
}

func (q *watchtower) startRelicTalk(p *game.Player, npc *game.NPC) bool {
	steps, queue := q.relicSteps(p)
	if len(steps) == 0 {
		return false
	}
	q.relicQueue[p] = queue
	q.playSelect(p, wtWizardNPC, "ogre-investigations-assembling-the-relic", npc,
		func([]definition.DialogueStep) []definition.DialogueStep { return steps })
	return true
}

func (q *watchtower) talkWizard(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wtWizardNPC || q.stage(p) != wtStageFingernails {
		return false
	}
	toHandIn := false
	for index, itemID := range wtRelicParts {
		if wtHeld(p, itemID) && !q.hasBit(p, 6+index) {
			toHandIn = true
		}
	}
	if !toHandIn && q.relicPartsHeld(p) < len(wtRelicParts) {
		return false
	}
	return q.startRelicTalk(p, event.NPC)
}

// ---- Og, Grew, Toban and Gorad ----

func (q *watchtower) crossGrewRiver(event *plugins.ObjectInteractionEvent, entering bool) {
	p := event.Player
	if event.Object == nil {
		return
	}
	at := event.Object.Location()
	x, y := 2511, 3090
	if entering {
		x, y = 2499, 3087
	}
	if at.X != x || at.Y != y || at.Z != 0 {
		return
	}
	event.Handled = true
	from := p.Location()
	if agility.IsBusy(p) || from.Z != 0 ||
		(entering && from.X > 2501) || (!entering && from.Y > 3092) {
		return
	}
	if entering && !wtHeld(p, wtRopeItem) {
		return
	}
	start := game.Location{X: 2511, Y: 3091}
	end := game.Location{X: 2511, Y: 3096}
	if entering {
		start = game.Location{X: 2501, Y: 3087}
		end = game.Location{X: 2505, Y: 3087}
	}
	if max(feudAbs(from.X-start.X), feudAbs(from.Y-start.Y)) > 3 {
		return
	}
	ropeConsumed := false
	steps := []agility.ObstacleStep{
		agility.WalkStep(start),
	}
	if entering {
		steps = append(steps, agility.FaceDirStep("east"))
	} else {
		steps = append(steps, agility.FaceDirStep("north"))
	}
	if entering {
		steps = append(steps,
			agility.MsgStep("You tie the rope to the tree..."),
			agility.AnimStep(wtSeqRopeThrow, 0),
			agility.WaitStep(1),
			agility.RunStep(func(p *game.Player) {
				if !wtHeld(p, wtRopeItem) {
					return
				}
				wtTake(p, wtRopeItem, 1)
				ropeConsumed = true
				q.sendObject(p, wtRopeSwingRoped, at,
					event.Object.Type(), event.Object.Face())
			}),
			agility.WaitStep(1),
		)
	}
	dir := "north"
	if entering {
		dir = "east"
	}
	steps = append(steps,
		agility.ObjAnimStep(wtSeqRopeSwingLo),
		agility.MoveAnimStep(end, wtSeqRopeSwing, 20, [2]int{45, 70}, 0),
		agility.WaitStep(1),
		agility.MsgStep("You skillfully swing across."),
		agility.SoundStep(wtSoundRopeSwing, 0),
	)
	_ = dir
	if !entering {
		steps = append(steps, agility.RunStep(func(p *game.Player) {
			p.Skills().AddExperiences(game.SkillAgility, 3)
		}))
	}
	steps = append(steps, agility.WaitStep(2), agility.TeleStep(end))
	object := event.Object
	agility.RunObstacleOnFinish(p, object, steps, true, func(completed bool) {
		if !entering {
			return
		}
		if completed && !ropeConsumed {
			if wtHeld(p, wtRopeItem) {
				wtTake(p, wtRopeItem, 1)
			} else {
				p81Move(p, start)
			}
		}
		q.sendObject(p, object.ID(), at, object.Type(), object.Face())
	})
}

type wtObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
}

func (q *watchtower) sendObject(p *game.Player, id int, at game.Location, typ, face int) {
	if p == nil || p.Session == nil {
		return
	}
	if sender, ok := p.Session.(wtObjectSender); ok {
		sender.SendObject(id, at.X, at.Y, at.Z, typ, face)
	}
}

func (q *watchtower) enterTobanCave(p *game.Player) bool {
	p81Move(p, wtTobanIsland)
	q.playSelect(p, wtTobanNPC, "ogre-investigations-toban-toban-s-island", nil,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return q.conditionSteps(
				"ogre-investigations-toban-toban-s-island", "6oNe9n")
		})
	return true
}

func (q *watchtower) tobanLadder(p *game.Player) {
	p.SendMessage("You climb down the ladder.")
	p81Move(p, wtTobanTunnelOut)
}

func (q *watchtower) openTobanChest(p *game.Player) bool {
	if !wtHeld(p, wtKeyItem) {
		q.play(p, wtTobanNPC, "ogre-investigations-toban-looting-toban-s-chest", nil)
		return true
	}
	if agility.IsBusy(p) {
		return true
	}
	p.PerformAnimation(wtSeqChest, 5)
	q.sound(p, wtSoundUnlock, 10)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	q.later(p, 1, func() {
		if !wtHeld(p, wtKeyItem) {
			return
		}
		wtTake(p, wtKeyItem, 1)
		wtGive(p, wtGoldItem)
		q.sound(p, wtSoundChestOpen, 0)
		q.sound(p, wtSoundChestClose, 60)
		text := q.messageText(
			"ogre-investigations-toban-looting-toban-s-chest", "qdm4Oz")
		if text == "" {
			text = "You find a stash of gold inside."
		}
		q.itemBox(p, text, wtGoldItem, nil)
	})
	return true
}

func (q *watchtower) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NpcID != wtGoradNPC {
		return
	}
	p := event.Killer
	value := q.stage(p)
	if value < wtStageFingernails || value >= wtStageRelic ||
		q.hasBit(p, wtBitHelpedGrew) {
		return
	}
	q.later(p, 3, func() {
		if wtHeld(p, wtToothItem) ||
			(p.Inventory() != nil && p.Inventory().IsFull()) {
			return
		}
		wtGive(p, wtToothItem)
		q.setVar(p, wtVarbitToothGot, 1)
		text := q.messageText("ogre-investigations-grew-facing-gorad", "Hc4rny")
		if text == "" {
			text = "He's dropped a tooth. You grab it quickly."
		}
		q.itemBox(p, text, wtToothItem, nil)
	})
}

// ---- Gu'Tanoth ----

type wtGate struct {
	leafID int
	leafAt game.Location
	inside game.Location
}

var wtEastGate = wtGate{2787, game.Location{X: 2549, Y: 3028},
	game.Location{X: 2549, Y: 3028}}
var wtNWGate = wtGate{2788, game.Location{X: 2504, Y: 3062},
	game.Location{X: 2504, Y: 3062}}

func (q *watchtower) walkThroughGate(p *game.Player, gate wtGate) {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	object := manager.Get(gate.leafID, gate.leafAt)
	if object == nil {
		return
	}
	queue := p.MovementQueue()
	if queue == nil {
		return
	}
	queue.Reset(true)
	queue.AddSteps(gate.inside)
	ticks := 0
	var step func()
	step = func() {
		ticks++
		if !p.IsRegistered() || ticks > 12 {
			return
		}
		if !wtNear(p, gate.inside, 0) && queue.Size() > 0 {
			q.rt.p81Later(p, 1, step)
			return
		}
		if wtNear(p, gate.inside, 1) {
			q.api.EmitCustomEvent("door:open",
				&doors.DoorOpenEvent{Player: p, Object: object})
		}
	}
	q.rt.p81Later(p, 1, step)
}

func wtGateEast(objectID int) (east, isGate bool) {
	for _, id := range wtEastGateObjs {
		if objectID == id {
			return true, true
		}
	}
	for _, id := range wtNWGateObjs {
		if objectID == id {
			return false, true
		}
	}
	return false, false
}

// cityGate says who may pass; refused, the guards talk.
// Returns whether it refused.
func (q *watchtower) cityGate(p *game.Player, objectID int) bool {
	east, isGate := wtGateEast(objectID)
	if !isGate {
		return false
	}
	allowed := q.complete(p) ||
		(east && q.eastGateOpen(p)) ||
		(!east && q.stage(p) >= wtStageGutanoth)
	if allowed {
		return false
	}
	p.SendMessage("A nearby guard calls you over.")
	guardID := wtNWGuardNPC
	if east {
		guardID = wtEastGuardNPC
	}
	guard := wtNearestNpc(q, p, func(npc *game.NPC) bool {
		return npc.ContentID() == guardID
	}, 8)
	if east {
		q.talkEastGuard(p, guard)
	} else {
		q.talkNWGuard(p, guard)
	}
	return true
}

func (q *watchtower) openCityGate(event *plugins.ObjectInteractionEvent) bool {
	if _, isGate := wtGateEast(event.ObjectID); !isGate {
		return false
	}
	if q.cityGate(event.Player, event.ObjectID) || event.Object == nil {
		return true
	}
	q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
		Player: event.Player, Object: event.Object,
	})
	return true
}

// handleDoorToggle answers "door:toggle".
func (q *watchtower) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if q.cityGate(event.Player, event.ObjectID) {
		event.Handled = true
	}
}

func (q *watchtower) talkEastGuard(p *game.Player, npc *game.NPC) bool {
	q.play(p, wtEastGuardNPC, "entering-gu-tanoth-east-gate-guard", npc)
	return true
}

func (q *watchtower) talkNWGuard(p *game.Player, npc *game.NPC) bool {
	if q.stage(p) >= wtStageGutanoth || q.complete(p) {
		q.play(p, wtNWGuardNPC,
			"entering-gu-tanoth-city-guard-talking-to-the-city-guard-after-giving-him-the-relic", npc)
		return true
	}
	carrying := wtHeld(p, wtRelicItem)
	first := q.getVar(p, wtVarbitGateNW) == 0
	if carrying || first {
		q.play(p, wtNWGuardNPC, "entering-gu-tanoth-city-guard", npc)
		return true
	}
	q.play(p, wtNWGuardNPC,
		"entering-gu-tanoth-city-guard-talking-to-the-city-guard-again", npc)
	return true
}

func (q *watchtower) talkBattlementGuard(p *game.Player, npc *game.NPC) bool {
	q.play(p, wtBattlementNPC, q.battlementVariant(p), npc)
	return true
}

func (q *watchtower) stealRockCake(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) < wtStageGutanoth && !q.complete(p) {
		return true
	}
	if q.emptyCounter[p] {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	if wtLevel(p, game.SkillThieving) < 15 {
		p.SendMessage("You need a Thieving level of at least 15 to steal a rock cake.")
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.Inventory().Full()
		return true
	}
	p81Give(p, wtRockCakeItem, 1)
	p.Skills().AddExperiences(game.SkillThieving, 6) // upstream 6.4; whole-XP int
	p.SendMessage("You cautiously grab a cake from the stall.")
	if event.Object != nil {
		object := event.Object
		at := object.Location()
		q.emptyCounter[p] = true
		q.sendObject(p, wtCakeEmptyObj, at, object.Type(), object.Face())
		q.later(p, 12, func() {
			delete(q.emptyCounter, p)
			q.sendObject(p, object.ID(), at, object.Type(), object.Face())
		})
	}
	return true
}

func (q *watchtower) climbBattlement(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.Object == nil {
		return false
	}
	at := event.Object.Location()
	if at.X != 2507 || at.Z != 0 {
		return false
	}
	if agility.IsBusy(p) {
		return true
	}
	from := p.Location()
	fromWest := from.X < 2507
	if fromWest && !q.complete(p) && !q.hasBit(p, wtBitMarketGiven) {
		guard := wtNearestNpc(q, p, func(npc *game.NPC) bool {
			return npc.ContentID() == wtBattlementNPC
		}, 8)
		return q.talkBattlementGuard(p, guard)
	}
	y := min(3012, max(3011, from.Y))
	startX, endX := 2508, 2506
	if fromWest {
		startX, endX = 2506, 2508
	}
	agility.RunObstacle(p, event.Object, []agility.ObstacleStep{
		agility.WalkStep(game.Location{X: startX, Y: y}),
		agility.WaitStep(2),
		agility.MoveAnimStep(game.Location{X: endX, Y: y},
			wtSeqBattlement, 30, [2]int{30, 90}, 2),
	}, true)
	q.later(p, 2, func() { q.sound(p, wtSoundClimbWall, 0) })
	return true
}

func (q *watchtower) jumpGap(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if agility.IsBusy(p) {
		return true
	}
	if event.ObjectID == wtGapSouthObj {
		q.setBit(p, wtBitTollPaid, false)
		q.jumpAcross(p, false)
		q.play(p, wtBridgeGuardNPC,
			"entering-gu-tanoth-crossing-back-across-the-bridge", nil)
		return true
	}
	if q.stage(p) < wtStageGutanoth {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	if wtLevel(p, game.SkillAgility) < 25 {
		p.SendMessage("You need an Agility level of 25 to jump this gap.")
		return true
	}
	if q.hasBit(p, wtBitTollPaid) {
		q.jumpAcross(p, true)
		return true
	}
	guard := wtNearestNpc(q, p, func(npc *game.NPC) bool {
		return npc.ContentID() == wtBridgeGuardNPC
	}, 12)
	q.play(p, wtBridgeGuardNPC, "entering-gu-tanoth-crossing-the-bridge", guard)
	return true
}

func (q *watchtower) payToll(p *game.Player) {
	here := p.Location()
	if here.Z != 0 || here.Y > 3026 ||
		!wtNear(p, game.Location{X: 2530, Y: 3026}, 1) {
		return
	}
	if p.Inventory().GetAmount(wtCoinsItem) < 20 {
		return
	}
	p81Delete(p, wtCoinsItem, 20)
	q.setBit(p, wtBitTollPaid)
	p.SendMessage("You daringly jump across the chasm.")
	q.jumpAcross(p, true)
}

func (q *watchtower) jumpAcross(p *game.Player, northward bool) {
	end := wtGapSouth
	if northward {
		end = wtGapNorth
		p.Skills().AddExperiences(game.SkillAgility, 5)
	}
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.MoveAnimStep(end, wtSeqGapJump, 0, [2]int{0, 45}, 0),
		agility.SoundStep(wtSoundJump, 0),
	}, true)
}

// ---- the skavid caves ----

const wtCaveVariant = "skavid-search-entering-the-caves"

func (q *watchtower) enterSkavidCave(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	inside, ok := wtCaves[event.ObjectID]
	if !ok {
		return false
	}
	q.pendingCave[p] = wtPendingCave{objectID: event.ObjectID, inside: inside}
	light, tinderbox := ltHasLightSource(p), wtHeld(p, wtTinderboxItem)
	prompt := func(id string) {
		q.playSelect(p, wtScaredSkavidNPC, wtCaveVariant, nil,
			func([]definition.DialogueStep) []definition.DialogueStep {
				return q.conditionSteps(wtCaveVariant, id)
			})
	}
	switch {
	case !wtHeld(p, wtMapItem):
		prompt("1FNZaU")
	case !light && !tinderbox:
		prompt("nyQebD")
	case !light:
		p.SendMessage("It is far too dark in there. I will need a light source.")
	case !tinderbox:
		prompt("bQJSWe")
	default:
		q.intoCave(p, inside, true)
	}
	return true
}

func (q *watchtower) intoCave(p *game.Player, inside game.Location, message bool) {
	delete(q.pendingCave, p)
	if message {
		p.SendMessage("You enter the cave...")
	}
	p81Move(p, inside)
}

func (q *watchtower) maplessCircuit(p *game.Player) {
	cave, ok := q.pendingCave[p]
	delete(q.pendingCave, p)
	route, routed := wtMaplessRoutes[cave.objectID]
	if !ok || !routed {
		return
	}
	q.scenes.Fade(p, true)
	q.later(p, 3, func() {
		p81Move(p, route)
		q.later(p, 2, func() { q.scenes.Fade(p, false) })
	})
}

func (q *watchtower) caveAnswer(event *game.NpcDialogueActionEvent) bool {
	p := event.Player
	cave, ok := q.pendingCave[p]
	if !ok {
		return false
	}
	if event.StepID == "porSMW" {
		q.maplessCircuit(p)
		return true
	}
	if event.Kind == "message" && event.StepID == "-9KBp5" {
		q.intoCave(p, cave.inside, false)
		return false
	}
	return false
}

func (q *watchtower) caveChoice(p *game.Player, option string) {
	if cave, ok := q.pendingCave[p]; ok &&
		option == "I'll be fine without a tinderbox." {
		q.intoCave(p, cave.inside, true)
	}
}

func (q *watchtower) leaveSkavidCave(event *plugins.ObjectInteractionEvent) bool {
	exit, ok := wtCaveExits[event.ObjectID]
	if !ok {
		return false
	}
	p81Move(event.Player, exit)
	return true
}

// ---- the enclave ----

func (q *watchtower) runPastGuards(p *game.Player) {
	proceed := func() {
		p.SendMessage("You run past the guard while he's busy.")
		if q.getVar(p, wtVarbitNightshade) == 0 {
			q.setVar(p, wtVarbitNightshade, 1)
		}
		if !q.complete(p) && q.getVar(p, wtVarbitEnclaveSeen) == 0 {
			q.playEnclaveScene(p, func() bool {
				return wtNear(p, wtEnclaveDoor, 6)
			})
			return
		}
		q.later(p, 3, func() {
			if wtNear(p, wtEnclaveDoor, 6) {
				p81Move(p, wtEnclaveInside)
			}
		})
	}
	warning := map[string]any{
		"player": p, "warning": 12, "proceed": proceed,
	}
	q.rt.emitEvent("warning-screen:show", warning)
	if handled, _ := warning["handled"].(bool); !handled {
		proceed()
	}
}

func (q *watchtower) nightshadeOnGuard(p *game.Player, npc *game.NPC) {
	if q.stage(p) < wtStageSkavidCryst {
		p.SendMessage("I think I had better deal with those skavids first...")
		return
	}
	wtTake(p, wtNightshadeItem, 1)
	q.advance(p, wtStageNightshade)
	q.distracted[p] = true
	q.playSelect(p, wtEnclaveGuardNPC,
		"entering-the-enclave-using-cave-nightshade-on-an-enclave-guard", npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) > 1 {
				return steps[:1]
			}
			return steps
		})
}

func (q *watchtower) enterEnclave(p *game.Player) bool {
	if q.complete(p) {
		q.runPastGuards(p)
		return true
	}
	guard := wtNearestNpc(q, p, func(npc *game.NPC) bool {
		return npc.ContentID() == wtEnclaveGuardNPC
	}, 8)
	q.play(p, wtEnclaveGuardNPC,
		"entering-the-enclave-attempting-to-enter-the-ogre-enclave-before-distracting-the-guards",
		guard)
	return true
}

func (q *watchtower) potionOnShaman(p *game.Player, npcID int) bool {
	var shaman *wtShaman
	for i := range wtShamans {
		if npcID == wtShamans[i].ids[0] || npcID == wtShamans[i].ids[1] {
			shaman = &wtShamans[i]
		}
	}
	if shaman == nil || q.stage(p) < wtStageMagicPotion ||
		!wtHeld(p, wtMagicPotionItem) {
		return false
	}
	if q.getVar(p, shaman.varbit) == 1 {
		return true
	}
	if wtLevel(p, game.SkillMagic) < 14 {
		p.SendMessage("You need a Magic level of 14 or over to use this potion.")
		return true
	}
	if agility.IsBusy(p) {
		return true
	}
	from := p.Location()
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.AnimStep(wtSeqPourPotion, 0),
		agility.WaitStep(8),
		agility.RunStep(func(p *game.Player) {
			here := p.Location()
			if p.IsDying() ||
				!wtHeld(p, wtMagicPotionItem) || here.Z != from.Z ||
				max(feudAbs(here.X-from.X), feudAbs(here.Y-from.Y)) > 1 {
				return
			}
			q.shamanDestroyed(p, *shaman)
		}),
	}, false)
	return true
}

func (q *watchtower) shamanDestroyed(p *game.Player, shaman wtShaman) {
	p.SendMessage("There is a bright flash!")
	p.SendMessage("The ogre dissolves into spirit form.")
	q.setVar(p, shaman.varbit, 1)
	if q.shamansDead(p) >= wtMaxShamans {
		p.SendMessage("You hear a scream...<br>The shaman dissolves before your eyes.")
		wtTake(p, wtMagicPotionItem, 1)
		wtGive(p, wtVialItem)
		p.PerformAnimation(wtSeqPickup, 1)
		q.sound(p, wtSoundShamanCry, 0)
		q.sound(p, wtSoundPick, 0)
	}
	q.playSelect(p, wtWizardNPC, "entering-the-enclave-killing-the-ogre-shamans", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var kept []definition.DialogueStep
			for _, step := range steps {
				if !strings.Contains(strings.ToLower(step.Text), "shaman robe") {
					kept = append(kept, step)
				}
			}
			return kept
		})
}

func (q *watchtower) searchShamanRobe(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil {
		return false
	}
	event.Handled = true
	if q.shamansDead(p) < wtMaxShamans {
		q.playSelect(p, wtWizardNPC, "entering-the-enclave-killing-the-ogre-shamans", nil,
			func([]definition.DialogueStep) []definition.DialogueStep {
				return q.conditionSteps(
					"entering-the-enclave-killing-the-ogre-shamans", "D7pWK9")
			})
		return true
	}
	q.playSelect(p, wtWizardNPC, "entering-the-enclave-killing-the-ogre-shamans", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var kept []definition.DialogueStep
			for _, step := range steps {
				if strings.Contains(strings.ToLower(step.Text), "shaman robe while") {
					kept = append(kept, step)
				}
			}
			return kept
		})
	return true
}

func (q *watchtower) prospectRock(p *game.Player) bool {
	if agility.IsBusy(p) {
		return true
	}
	if q.complete(p) ||
		(q.getVar(p, wtVarbitRockMined) == 1 && wtOwns(p, wtCrystalGrey)) {
		steps := q.variantSteps(
			"entering-the-enclave-prospecting-the-rock-of-dalgroth-after-mining-it")
		var first, second string
		if len(steps) > 0 {
			first = steps[0].Text
		}
		if len(steps) > 1 {
			second = steps[1].Text
		}
		agility.RunObstacle(p, nil, []agility.ObstacleStep{
			agility.MsgStep(first), agility.WaitStep(4), agility.MsgStep(second),
		}, false)
		return true
	}
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.MsgStep("You examine the rock for ores..."),
		agility.WaitStep(4),
		agility.MsgStep("The rock contains a crystal!"),
	}, false)
	return true
}

func (q *watchtower) mineRock(p *game.Player) bool {
	if q.complete(p) {
		q.play(p, wtWizardNPC,
			"entering-the-enclave-attempting-to-mine-the-rock-of-dalgroth-again", nil)
		return true
	}
	if q.stage(p) < wtStageMagicPotion || q.shamansDead(p) < wtMaxShamans {
		variant := "entering-the-enclave-inside-the-enclave-the-rock-of-dalgroth-before-killing-the-shamans"
		q.playSelect(p, wtWizardNPC, variant, nil,
			func([]definition.DialogueStep) []definition.DialogueStep {
				return q.conditionSteps(variant, "w1gpgY")
			})
		return true
	}
	if wtOwns(p, wtCrystalGrey) {
		q.play(p, wtWizardNPC,
			"entering-the-enclave-attempting-to-mine-the-rock-of-dalgroth-again", nil)
		return true
	}
	if wtLevel(p, game.SkillMining) < 40 {
		p.SendMessage("You need a Mining level of 40 to mine this rock.")
		return true
	}
	request := &mining.BestPickaxeRequest{Player: p}
	q.rt.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		p.SendMessage("You need a pickaxe to mine this rock. You do not have a pickaxe which you have the Mining level to use.")
		return true
	}
	if agility.IsBusy(p) ||
		(p.Inventory() != nil && p.Inventory().IsFull()) {
		if p.Inventory() != nil && p.Inventory().IsFull() {
			p.Inventory().Full()
		}
		return true
	}
	p.SendMessage("You swing your pick at the rock...")
	anim := wtSeqChest
	if id, ok := q.rt.gamevalID("seq", "human_"+request.Pickaxe.Key+"_pickaxe"); ok {
		anim = id
	}
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.AnimStep(anim, 0),
		agility.WaitStep(4),
		agility.RunStep(func(p *game.Player) {
			if p.Inventory() != nil && p.Inventory().IsFull() {
				p.Inventory().Full()
				return
			}
			wtGive(p, wtCrystalGrey)
			q.setVar(p, wtVarbitRockMined, 1)
			q.play(p, wtWizardNPC,
				"entering-the-enclave-mining-the-rock-of-dalgroth", nil)
		}),
	}, false)
	return true
}

// ---- scenes ----

func (q *watchtower) assembleRelic(p *game.Player, wizard *game.NPC) {
	if wizard != nil {
		wizard.PerformAnimation(wtSeqWizardRelic, 0)
		wizard.PerformGraphic(wtSpotRelic, 50, 0)
	}
	q.sound(p, wtSoundRelic, 0)
}

func (q *watchtower) smoke(p *game.Player, at game.Location) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendGraphic(wtSpotSmoke, 12, 0, at.X, at.Y, at.Z)
	}
	q.sound(p, wtSoundSmoke, 0)
}

func (q *watchtower) removeSilencer(p *game.Player) {
	ogre := q.silencers[p]
	delete(q.silencers, p)
	if ogre == nil || !ogre.IsRegistered() {
		return
	}
	q.smoke(p, ogre.Location())
	q.api.RemoveNpc(ogre)
}

func (q *watchtower) silenceSkavid(p *game.Player, skavid *game.NPC, shout, cry string) {
	if skavid == nil {
		return
	}
	at := skavid.Location()
	q.removeSilencer(p)
	ogre := p81SpawnOwner(q.api, wtSceneShamanNPC,
		game.Location{X: at.X, Y: at.Y - 1, Z: at.Z}, p)
	if ogre != nil {
		q.silencers[p] = ogre
		q.smoke(p, ogre.Location())
	}
	q.later(p, 2, func() {
		skavid.PerformAnimation(wtSeqSkavidHit, 0)
		if cry != "" {
			skavid.ForceChat(cry)
		}
		if ogre != nil {
			ogre.PerformAnimation(wtSeqOgreStrike, 0)
			if shout != "" {
				ogre.ForceChat(shout)
			}
		}
		q.sound(p, wtSoundOgreStrike, 0)
	})
	q.later(p, 6, func() { q.removeSilencer(p) })
}

func (q *watchtower) sceneEnded(p *game.Player, scene *Scene, logout bool) {
	q.scenes.CloseFade(p)
	if scene.Name != wtEnclaveSceneName {
		return
	}
	if !logout && scene.Exit != nil {
		p81Move(p, *scene.Exit)
	}
	if q.sceneFinished[p] {
		q.setVar(p, wtVarbitEnclaveSeen, 1)
	}
	delete(q.sceneFinished, p)
}

func (q *watchtower) playEnclaveScene(p *game.Player, stillThere func() bool) {
	steps := q.variantSteps("entering-the-enclave-inside-the-enclave")
	message := ""
	var said []string
	for _, step := range steps {
		if step.Type == "message" && message == "" {
			message = step.Text
		}
		if step.Type == "line" {
			said = append(said, step.Text)
		}
	}
	token := &struct{}{}
	q.sceneStarting[p] = token
	q.later(p, 3, func() {
		if q.sceneStarting[p] != token || !p.IsRegistered() || !stillThere() {
			if q.sceneStarting[p] == token {
				delete(q.sceneStarting, p)
			}
			return
		}
		p81Move(p, wtEnclaveInside)
		q.scenes.Controls(p, true, true)
		q.scenes.Fade(p, true)
		q.later(p, 3, func() {
			ours := q.sceneStarting[p] == token
			delete(q.sceneStarting, p)
			if !ours || !p.IsRegistered() || p.IsDying() ||
				p.Location() != wtEnclaveInside {
				q.scenes.Controls(p, false, true)
				q.scenes.Fade(p, false)
				return
			}
			q.startEnclaveCopy(p, message, said)
		})
	})
}

func (q *watchtower) startEnclaveCopy(p *game.Player, message string, said []string) {
	if !p.IsRegistered() {
		return
	}
	at := SourceTile{X: 2585, Y: 9425, Z: 0}
	exit := wtEnclaveInside
	scene := q.scenes.Open(p, wtEnclaveSceneName,
		[]SceneBounds{{MinX: 2560, MaxX: 2623, MinY: 9408, MaxY: 9471, Z: 0}},
		SceneRules{}, OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 320, SourceChunkY: 1176, Size: 8},
			At:       &at,
			Exit:     &exit,
		})
	q.scenes.Controls(p, true, true)
	var shaman, dragon *game.NPC
	later := func(ticks int, fn func()) { q.scenes.Later(scene, ticks, fn) }
	later(2, func() {
		shamanAt := SourceTile{X: 2592, Y: 9434}
		dragonAt := SourceTile{X: 2594, Y: 9432}
		shaman = q.scenes.Actor(scene, wtSceneShamanNPC, shamanAt, &dragonAt)
		dragon = q.scenes.Actor(scene, wtSceneDragonNPC, dragonAt, &shamanAt)
		q.scenes.Camera(p, CameraTile{X: 2589, Y: 9427, Height: 500},
			CameraTile{X: 2597, Y: 9438, Height: 200},
			CameraRates{Rate: 232, Rate2: 0})
	})
	later(5, func() { q.scenes.Fade(p, false) })
	later(8, func() {
		if message != "" {
			p.GetDialogueManager().StartDialogues(
				game.NewDialogueChainBuilder().Add(
					game.NewStatementDialogue(0, message)))
		}
	})
	later(12, func() {
		if dragon != nil {
			dragon.PerformGraphic(wtSpotFirebreath, 92, 0)
			dragon.PerformAnimation(wtSeqFirebreath, 0)
		}
		q.sound(p, wtSoundDragonAtk, 0)
	})
	hit := func(npc *game.NPC, amount int) {
		if npc != nil && npc.GetCombat() != nil && npc.GetCombat().HitQueue() != nil {
			npc.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
		}
	}
	later(15, func() {
		hit(dragon, 30)
		q.sound(p, wtSoundDragonHit, 0)
	})
	later(16, func() {
		if len(said) > 0 && shaman != nil {
			shaman.ForceChat(said[0])
		}
	})
	later(20, func() {
		if shaman != nil {
			shaman.PerformAnimation(wtSeqShamanCast, 0)
			if len(said) > 1 {
				shaman.ForceChat(said[1])
			}
		}
		if shaman != nil && dragon != nil {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendProjectile(shaman.Location(), dragon.Location(),
					0, 50, wtProjSpell, 92, 92, -1, 0, 30, 10, -1)
			}
		}
		q.sound(p, wtSoundSpellCast, 0)
	})
	later(21, func() {
		if len(said) > 2 && shaman != nil {
			shaman.ForceChat(said[2])
		}
		if dragon != nil {
			dragon.PerformGraphic(wtSpotSpellHit, 92, 0)
		}
		q.sound(p, wtSoundSpellHit, 0)
		q.sound(p, wtSoundDragonDeath, 20)
	})
	later(22, func() {
		hit(dragon, 75)
		q.sound(p, wtSoundDragonHit, 0)
	})
	later(23, func() {
		if dragon != nil {
			dragon.PerformAnimation(wtSeqDragonDeath, 0)
		}
		q.sound(p, wtSoundDragonDeath, 0)
	})
	later(24, func() { q.scenes.Fade(p, true) })
	later(27, func() {
		q.sceneFinished[p] = true
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		q.scenes.End(p, false)
		q.scenes.Controls(p, true, true)
		q.later(p, 2, func() {
			q.scenes.Controls(p, false, true)
			q.scenes.Fade(p, false)
		})
	})
}

func (q *watchtower) cancelScenes(p *game.Player) {
	if p == nil {
		return
	}
	if _, starting := q.sceneStarting[p]; starting {
		delete(q.sceneStarting, p)
		q.scenes.Controls(p, false, true)
		q.scenes.CloseFade(p)
	}
	if _, ok := q.silencers[p]; ok {
		q.removeSilencer(p)
	}
	if q.scenes.Get(p) != nil {
		q.scenes.End(p, true)
	}
}

// ---- the potion ----

func (q *watchtower) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil {
		return
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	both := func(a, b int) bool {
		return (ids[0] == a && ids[1] == b) || (ids[0] == b && ids[1] == a)
	}
	isPart := func(id int) bool {
		return id == wtRelicParts[0] || id == wtRelicParts[1] || id == wtRelicParts[2]
	}
	if isPart(ids[0]) && isPart(ids[1]) {
		event.Handled = true
		steps := q.variantSteps("ogre-investigations-using-the-relic-parts-on-each-other")
		if len(steps) > 0 && steps[0].Text != "" {
			p.SendMessage(steps[0].Text)
		}
		return
	}
	if both(wtBatBonesItem, wtPestleItem) {
		event.Handled = true
		wtTake(p, wtBatBonesItem, 1)
		p81Give(p, wtGroundBatItem, 1)
		p.PerformAnimation(wtSeqGrind, 0)
		q.sound(p, wtSoundGrind, 0)
		p.SendMessage("You grind the bones to a powder.")
		return
	}
	type mixStep struct {
		a, b, result int
		messages     []string
	}
	steps := []mixStep{
		{wtGuamPotionItem, wtJangerberriesItem, wtGuamJangerItem,
			[]string{"You mix the jangerberries into your potion."}},
		{wtGuamJangerItem, wtGroundBatItem, wtPotionItem,
			[]string{"You mix the ground bones into the liquid.",
				"You produce a strong potion."}},
		{wtVialOfWaterItem, wtJangerberriesItem, wtJangerVialItem,
			[]string{"You mix the jangerberries into the water."}},
	}
	var step *mixStep
	for i := range steps {
		if both(steps[i].a, steps[i].b) {
			step = &steps[i]
		}
	}
	leafExplodes := both(wtJangerVialItem, wtGuamLeafItem)
	explodes := leafExplodes || both(wtGuamPotionItem, wtGroundBatItem)
	evaporates := both(wtVialOfWaterItem, wtGroundBatItem)
	if step == nil && !explodes && !evaporates {
		return
	}
	event.Handled = true
	if step != nil && q.stage(p) < wtStageRecipe {
		p.SendMessage("Hmm, perhaps I shouldn't mix these together. It might have unpredictable results.")
		return
	}
	if wtLevel(p, game.SkillHerblore) < 14 {
		p.SendMessage("You need a Herblore level of 14 or above to make this potion.")
		return
	}
	switch {
	case evaporates:
		wtTake(p, wtVialOfWaterItem, 1)
		wtTake(p, wtGroundBatItem, 1)
		p81Give(p, wtVialItem, 1)
		mixing := "entering-the-enclave-talking-to-the-watchtower-wizard-after-discovering-the-shamans-are-invincible-mixing-the-potion"
		for _, branch := range q.variantSteps(mixing) {
			if strings.Contains(strings.ToLower(branch.Text), "vial of water") {
				steps := branch.Steps
				q.playSelect(p, wtWizardNPC, mixing, nil,
					func([]definition.DialogueStep) []definition.DialogueStep {
						return steps
					})
				break
			}
		}
	case explodes:
		if leafExplodes {
			wtTake(p, wtJangerVialItem, 1)
			wtTake(p, wtGuamLeafItem, 1)
		} else {
			wtTake(p, wtGuamPotionItem, 1)
			wtTake(p, wtGroundBatItem, 1)
			p.SendMessage("You mix the ground bones into the liquid.")
		}
		p81Give(p, wtVialItem, 1)
		p.SendMessage("You mixed the ingredients incorrectly and the mixture exploded.")
		p.PerformAnimation(wtSeqExplode, 0)
		p.PerformGraphic(wtSpotExplode, 92, 0)
		q.sound(p, wtSoundVialMix, 0)
		q.sound(p, wtSoundExplode, 0)
		wtDamage(p, 5)
	default:
		wtTake(p, step.a, 1)
		wtTake(p, step.b, 1)
		p81Give(p, step.result, 1)
		p.Skills().AddExperiences(game.SkillHerblore, 10)
		q.sound(p, wtSoundVialMix, 0)
		for _, message := range step.messages {
			p.SendMessage(message)
		}
	}
}

// ---- the shield generator ----

func (q *watchtower) crystalOnPillar(p *game.Player, pillar wtPillar, itemID int) bool {
	if q.stage(p) < wtStageAllCrystals || q.complete(p) {
		return false
	}
	if q.getVar(p, pillar.varbit) >= 1 {
		return true
	}
	if pillar.crystal != itemID {
		q.play(p, wtWizardNPC,
			"reviving-the-watchtower-placing-a-crystal-on-the-wrong-pillar", nil)
		return true
	}
	if agility.IsBusy(p) {
		return true
	}
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.AnimStep(wtSeqChest, 0),
		agility.WaitStep(1),
		agility.RunStep(func(p *game.Player) {
			if !wtHeld(p, itemID) {
				return
			}
			wtTake(p, itemID, 1)
			q.setVar(p, pillar.varbit, 1)
			q.sound(p, wtSoundPillar, 0)
		}),
	}, false)
	return true
}

func (q *watchtower) pullLever(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.Object != nil && event.Object.Location().X != 2543 {
		return false
	}
	if q.complete(p) {
		return false
	}
	if q.stage(p) < wtStageAllCrystals || !q.allPlaced(p) {
		q.play(p, wtWizardNPC,
			"reviving-the-watchtower-pulling-the-lever-before-placing-the-crystals", nil)
		return true
	}
	if agility.IsBusy(p) {
		return true
	}
	p.PerformAnimation(wtSeqLever, 0)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	q.later(p, 1, func() { q.activateShield(p) })
	return true
}

func (q *watchtower) activateShield(p *game.Player) {
	if q.complete(p) {
		return
	}
	variant := "reviving-the-watchtower-activating-the-shield-generator"
	for _, itemID := range wtCrystals {
		wtTake(p, itemID, p.Inventory().GetAmount(itemID))
	}
	p81Move(p, wtLeverLanding)
	noScroll, noAnnounce := false, false
	q.ownChange[p] = true
	q.quest.Complete(p, CompleteOptions{Scroll: &noScroll, Announce: &noAnnounce})
	delete(q.ownChange, p)
	text := q.messageText(variant, "EAAUUD")
	if text == "" {
		text = "The magic force field activates."
	}
	p.SendMessage(text)
	for _, pillar := range wtPillars {
		q.setVar(p, pillar.varbit, 2)
	}
	q.sound(p, wtSoundLever, 0)
	if sender, ok := p.Session.(interface{ SendJingle(id, delay int) }); ok {
		sender.SendJingle(wtJingleMachineOn, 0)
	}
	q.later(p, 4, func() {
		wizard := wtNearestNpc(q, p, func(npc *game.NPC) bool {
			return npc.ContentID() == wtWizardNPC
		}, 12)
		q.playSelect(p, wtWizardNPC, variant, wizard,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var lines []definition.DialogueStep
				for _, step := range steps {
					if step.Type == "line" {
						lines = append(lines, step)
					}
				}
				return lines
			})
		q.completionAfterChat(p)
	})
}

func (q *watchtower) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillMagic, wtMagicXP)
	}
	giveReward(p, wtCoinsItem, wtCoins)
	giveReward(p, wtScrollItem, 1)
}

func (q *watchtower) completionAfterChat(p *game.Player) {
	ticks := 0
	var step func()
	step = func() {
		ticks++
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil &&
			manager.IsActive() && ticks <= 200 {
			q.rt.p81Later(p, 1, step)
			return
		}
		q.later(p, 2, func() {
			points := attrInt(p.GetAttribute(questPointsAttribute))
			p.SendMessage("Congratulations, you've completed a quest: <col=" +
				q.quest.Def().messageColor() + ">Watchtower</col>")
			if sender, ok := p.Session.(interface{ SendJingle(id, delay int) }); ok {
				sender.SendJingle(q.quest.Def().jingleID(), 0)
			}
			q.rt.showCompletedScroll(p, q.quest, points)
		})
	}
	q.rt.p81Later(p, 1, step)
}

func (q *watchtower) readSpellScroll(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil || !wtHeld(p, wtScrollItem) {
		return false
	}
	event.Handled = true
	if !q.complete(p) {
		return true
	}
	if q.hasReadScroll(p) {
		p.SendMessage("You have already learnt the Watchtower teleport spell.")
		return true
	}
	steps := q.variantSteps("post-quest-reading-the-spell-scroll")
	texts := make([]string, 3)
	for i, step := range steps {
		if i < 3 {
			texts[i] = step.Text
		}
	}
	wtTake(p, wtScrollItem, 1)
	q.ownStage(p, wtStageReadScroll)
	p.PerformAnimation(wtSeqReadScroll, 0)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewStatementDialogue(0, texts[0])))
	q.later(p, 2, func() {
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewStatementDialogue(0, texts[1])))
		q.later(p, 1, func() { p.SendMessage(texts[2]) })
	})
	return true
}

// ---- object / item / npc hooks ----

func (q *watchtower) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	done := func(result bool) {
		if result {
			event.Handled = true
		}
	}
	switch {
	case event.ObjectID == wtBattlementObj:
		done(q.climbBattlement(event))
	case event.ObjectID == wtGapNorthObj || event.ObjectID == wtGapSouthObj:
		done(q.jumpGap(event))
	case event.ObjectID == wtRopeSwingBackObj &&
		(p81OptionOf(event) == "swing-on" || event.ClickType == 1):
		q.crossGrewRiver(event, false)
	case wtBushes[event.ObjectID] != 0 || event.ObjectID == 2798:
		done(q.searchBush(p, event.ObjectID))
	case event.ObjectID == wtTrellisObj:
		done(q.climbTrellis(p))
	case event.ObjectID == wtTobanChestObj:
		done(q.openTobanChest(p))
	case event.ObjectID == wtTobanCaveObj:
		done(q.enterTobanCave(p))
	case event.ObjectID == wtTobanLadderObj:
		q.tobanLadder(p)
		done(true)
	case event.ObjectID == wtYanilleHoleObj:
		p.SendMessage("You enter the tunnel.")
		p.SendMessage("So that's how the skavids are getting into Yanille!")
		p81Move(p, wtYanilleHole)
		done(true)
	case event.ObjectID == wtCakeCounterObj:
		done(q.stealRockCake(event))
	case event.ObjectID == wtLeverObj:
		done(q.pullLever(event))
	case event.ObjectID == wtRockObj:
		if strings.Contains(p81OptionOf(event), "prospect") {
			done(q.prospectRock(p))
		} else {
			done(q.mineRock(p))
		}
	case event.ObjectID == wtEnclaveInObj:
		done(q.enterEnclave(p))
	case event.ObjectID == wtEnclaveExitObj:
		p81Move(p, wtEnclaveExit)
		done(true)
	case event.ObjectID == wtEnclaveGateObj:
		p.SendMessage("The gate is locked tight.<br>You'll have to find another way out.")
		done(true)
	default:
		if _, isGate := wtGateEast(event.ObjectID); isGate {
			done(q.openCityGate(event))
			return
		}
		if _, ok := wtCaves[event.ObjectID]; ok {
			done(q.enterSkavidCave(event))
			return
		}
		if _, ok := wtCaveExits[event.ObjectID]; ok {
			done(q.leaveSkavidCave(event))
		}
	}
}

func (q *watchtower) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == wtRopeTreeObj && event.ItemID == wtRopeItem {
		q.crossGrewRiver(&plugins.ObjectInteractionEvent{
			Player: p, Object: event.Object, ObjectID: event.ObjectID,
			ClickType: 1, Handled: event.Handled,
		}, true)
		return
	}
	if event.ObjectID == wtTobanChestObj && event.ItemID == wtKeyItem {
		event.Handled = true
		q.openTobanChest(p)
		return
	}
	for _, pillar := range wtPillars {
		if pillar.loc != event.ObjectID {
			continue
		}
		for _, crystal := range wtCrystals {
			if crystal == event.ItemID &&
				q.crystalOnPillar(p, pillar, event.ItemID) {
				event.Handled = true
			}
		}
	}
}

func (q *watchtower) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.NpcID == 0 {
		return
	}
	p, npcID, itemID, npc := event.Player, event.NpcID, event.ItemID, event.Target
	stop := func() { event.Handled = true }
	isCrystal := false
	for _, crystal := range wtCrystals {
		isCrystal = isCrystal || crystal == itemID
	}
	isPart := itemID == wtRelicParts[0] || itemID == wtRelicParts[1] ||
		itemID == wtRelicParts[2]

	switch {
	case npcID == wtWizardNPC:
		value := q.stage(p)
		isDecoy := false
		for _, decoy := range wtDecoys {
			isDecoy = isDecoy || decoy.item == itemID
		}
		switch {
		case value == wtStageStarted && isDecoy:
			q.play(p, wtWizardNPC,
				"searching-for-evidence-using-evidence-other-than-the-fingernails-on-the-watchtower-wizard", npc)
			stop()
		case isCrystal && value >= wtStageFingernails && value < wtStageAllCrystals:
			q.play(p, wtWizardNPC,
				"ogre-investigations-using-a-crystal-on-the-watchtower-wizard", npc)
			stop()
		case value == wtStageStarted && itemID == wtFingernailsItem:
			q.play(p, wtWizardNPC,
				"searching-for-evidence-talking-to-the-watchtower-wizard", npc)
			stop()
		case value == wtStageFingernails && isPart:
			if q.startRelicTalk(p, npc) {
				stop()
			}
		case (value == wtStageRecipe || q.needsNewPotion(p)) &&
			itemID == wtPotionItem:
			q.play(p, wtWizardNPC,
				"entering-the-enclave-talking-to-the-watchtower-wizard-after-making-the-potion", npc)
			stop()
		}
	case npcID == wtTobanNPC && itemID == wtDragonBonesItem &&
		q.hasBit(p, wtBitSpokenToban) && !q.hasBit(p, wtBitHelpedToban):
		q.play(p, wtTobanNPC, "ogre-investigations-toban-speaking-to-toban-again", npc)
		stop()
	case npcID == wtOgNPC && itemID == wtGoldItem &&
		q.hasBit(p, wtBitSpokenOg) && !q.hasBit(p, wtBitHelpedOg):
		q.play(p, wtOgNPC, "ogre-investigations-og-speaking-to-og-again", npc)
		stop()
	case npcID == wtGrewNPC && itemID == wtToothItem &&
		q.hasBit(p, wtBitSpokenGrew) && !q.hasBit(p, wtBitHelpedGrew):
		q.play(p, wtGrewNPC, "ogre-investigations-grew-speaking-to-grew-again", npc)
		stop()
	case npcID == wtEastGuardNPC && itemID == wtGoldBarItem:
		q.talkEastGuard(p, npc)
		stop()
	case npcID == wtNWGuardNPC && itemID == wtRelicItem:
		p.SendMessage("The ogre has not asked you for anything.")
		stop()
	case npcID == wtNWGuardNPC:
		q.play(p, wtNWGuardNPC,
			"entering-gu-tanoth-city-guard-using-another-item-on-the-city-guard", npc)
		stop()
	case npcID == wtBattlementNPC && itemID == wtRockCakeItem &&
		q.getVar(p, wtVarbitGateBattle) == 1 && !q.hasBit(p, wtBitMarketGiven):
		q.play(p, wtBattlementNPC,
			"entering-gu-tanoth-ogre-guard-talking-to-the-ogre-guard-again", npc)
		stop()
	case npcID == wtCityGuardNPC && q.stage(p) == wtStageRiddle:
		variant := "entering-gu-tanoth-seeking-passage-using-the-wrong-item-on-the-guard"
		if itemID == wtDeathRuneItem {
			variant = "entering-gu-tanoth-seeking-passage-using-the-death-rune-on-the-guard-or-talking-to-him-with-it"
		}
		q.play(p, wtCityGuardNPC, variant, npc)
		stop()
	case npcID == wtEnclaveGuardNPC && itemID == wtNightshadeItem:
		q.nightshadeOnGuard(p, npc)
		stop()
	case itemID == wtMagicPotionItem && q.potionOnShaman(p, npcID):
		stop()
	}
}

// talkSkavid: the teaching skavids before the words, and
// the already-talked line.
func (q *watchtower) talkSkavid(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	skavid, ok := wtSkavids[event.NpcID]
	if !ok || q.stage(p) < wtStageMap {
		return false
	}
	if !q.hasBit(p, wtBitLearningSkavid) {
		q.play(p, event.NpcID, "skavid-search-learning-skavid", event.NPC)
		return true
	}
	if q.hasBit(p, skavid.bit) {
		again := event.NpcID == 4378
		q.playSelect(p, event.NpcID,
			"skavid-search-learning-skavid-talking-to-a-skavid-again", event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if again {
					return steps
				}
				var kept []definition.DialogueStep
				for _, step := range steps {
					if step.Type != "line" {
						kept = append(kept, step)
					}
				}
				return kept
			})
		return true
	}
	return false
}

var wtMadPhrases = [][2]string{
	{"Ar cur...", "Gor."}, {"Bidith ig...", "Cur."},
	{"Cur tanath...", "Bidith."}, {"Gor nod...", "Tanath."},
}

// madSkavidSteps rebuilds the greeting with a random
// phrase and its one right answer.
func (q *watchtower) madSkavidSteps() []definition.DialogueStep {
	steps := q.variantSteps("skavid-search-the-mad-skavid")
	var greeting, choice *definition.DialogueStep
	for i := range steps {
		if steps[i].Type == "line" && greeting == nil {
			greeting = &steps[i]
		}
		if steps[i].Type == "choice" && choice == nil {
			choice = &steps[i]
		}
	}
	if greeting == nil || choice == nil {
		return nil
	}
	var reward []definition.DialogueStep
	for _, option := range choice.Options {
		if option.Text != "Tanath." {
			continue
		}
		for _, step := range option.Steps {
			if !step.HasPlayer {
				reward = append(reward, step)
			}
		}
	}
	if len(reward) == 0 {
		return nil
	}
	phrase := wtMadPhrases[rand.Intn(len(wtMadPhrases))]
	greet := *greeting
	greet.Text = phrase[0]
	out := []definition.DialogueStep{greet}
	menu := *choice
	menu.Options = nil
	for _, option := range choice.Options {
		next := option
		if option.Text == phrase[1] {
			next.Steps = append([]definition.DialogueStep{
				{PlayerText: option.Text, HasPlayer: true},
			}, reward...)
		} else {
			wrong := *greeting
			wrong.Text = "???"
			next.Steps = []definition.DialogueStep{
				{PlayerText: option.Text, HasPlayer: true},
				{Type: "message", Text: "The response was wrong.", HasText: true},
				wrong,
			}
		}
		menu.Options = append(menu.Options, next)
	}
	return append(out, menu)
}

// talkQuestOgre claims Og/Grew/Toban/Mad skavid talks
// with no Wiki conversation at this stage (nothing
// happens), and plays the mad skavid's greeting.
func (q *watchtower) talkQuestOgre(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID == wtMadSkavidNPC &&
		q.variantFor(p, event.NpcID) == "skavid-search-the-mad-skavid" {
		if steps := q.madSkavidSteps(); steps != nil {
			q.playSelect(p, event.NpcID, "skavid-search-the-mad-skavid", event.NPC,
				func([]definition.DialogueStep) []definition.DialogueStep {
					return steps
				})
			return true
		}
	}
	var variant string
	switch event.NpcID {
	case wtOgNPC:
		variant = q.ogVariant(p)
	case wtGrewNPC:
		variant = q.grewVariant(p)
	case wtTobanNPC:
		variant = q.tobanVariant(p)
	case wtMadSkavidNPC:
		variant = q.variantFor(p, event.NpcID)
	default:
		return false
	}
	return variant == ""
}

func (q *watchtower) talkOgreGuard(event *plugins.NpcInteractionEvent) bool {
	switch event.NpcID {
	case wtEastGuardNPC:
		return q.talkEastGuard(event.Player, event.NPC)
	case wtNWGuardNPC:
		return q.talkNWGuard(event.Player, event.NPC)
	case wtBattlementNPC:
		return q.talkBattlementGuard(event.Player, event.NPC)
	}
	return false
}

func (q *watchtower) attackOption(event *plugins.NpcAttackOptionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil {
		return
	}
	p := event.Player
	for _, shaman := range wtShamans {
		if event.NpcID == shaman.ids[0] || event.NpcID == shaman.ids[1] {
			if q.shamansDead(p) >= wtMaxShamans {
				return
			}
			q.play(p, event.NpcID,
				"entering-the-enclave-inside-the-enclave-attacking-an-ogre-shaman",
				event.NPC)
			event.Handled = true
			return
		}
	}
	if event.NpcID == wtGoradNPC && q.toothDone(p) {
		q.play(p, wtGoradNPC,
			"ogre-investigations-grew-attacking-gorad-after-getting-his-tooth",
			event.NPC)
		event.Handled = true
	}
}

func (q *watchtower) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.migrate(event.Player)
	q.replayVars(event.Player)
	q.rt.refreshQuestList(event.Player, false)
}

func registerWatchtower(rt *runtime, api *plugins.Api) *watchtower {
	q := &watchtower{
		rt: rt, api: api,
		ownChange:     map[*game.Player]bool{},
		relicQueue:    map[*game.Player][]int{},
		searchingBush: map[*game.Player]int{},
		pendingCave:   map[*game.Player]wtPendingCave{},
		emptyCounter:  map[*game.Player]bool{},
		distracted:    map[*game.Player]bool{},
		silencers:     map[*game.Player]*game.NPC{},
		sceneStarting: map[*game.Player]any{},
		sceneFinished: map[*game.Player]bool{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd:             q.sceneEnded,
		RecoveryAttribute: wtSceneExitAttr,
	})
	api.PersistAttribute(wtBitsAttr, 0)
	api.PersistAttribute(wtVarbitsAttr, map[string]any{})
	api.PersistAttribute(wtSaveVersionAttr, 0)
	api.PersistAttribute(wtLegacySceneAttr, false)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "watchtower",
		Name:            wtPage,
		VarpID:          wtVarpQuest,
		HasVarp:         true,
		StartedValue:    intPtr(wtStageStarted),
		CompletionValue: intPtr(wtStageComplete),
		QuestPoints:     4,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: wtMagicXP, Label: "Magic"},
		},
		ScrollItemID: intPtr(wtRelicItem),
		OtherRewards: []string{"5,000 Coins", "The Watchtower Teleport Spell"},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})

	// The chiefs' ogres do not hunt in their camps.
	area := game.NewArea("WatchtowerOgreCamps", []game.Boundary{
		game.NewBoundary(2489, 2521, 3095, 3132, 0),
		game.NewBoundary(2496, 2527, 3068, 3100, 0),
		game.NewBoundary(2495, 2591, 3005, 3065, 0),
	})
	area.NpcAggressionHook = func(p *game.Player, npc *game.NPC) *bool {
		if npc != nil && npc.ContentID() == wtChiefsOgreNPC {
			no := false
			return &no
		}
		return nil
	}
	api.RegisterArea(area)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCanTeleport(q.canCastTeleport)
	api.OnCustomEvent("magic:teleport-quest-lock", q.portalLock)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("quest:stage-changed", q.handleStageChanged)
	api.OnCustomEvent("ladders:climb", q.claimLadder)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnNpcInteraction("Watchtower Wizard", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkWizard,
	})
	api.OnNpcInteraction("Skavid", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkSkavid,
	})
	api.OnNpcInteraction("Ogre guard", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkOgreGuard,
	})
	for _, name := range []string{"Og", "Grew", "Toban", "Mad skavid"} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": q.talkQuestOgre,
		})
	}
	api.OnNpcAttackOption(q.attackOption)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Spell scroll",
		map[string]plugins.ItemActionHandler{"Read": q.readSpellScroll}, nil)
	api.OnItemActionNamed("Shaman robe",
		map[string]plugins.ItemActionHandler{"Search": q.searchShamanRobe}, nil)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.cancelScenes(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			q.cancelScenes(event.Player)
		}
	})
	return q
}
