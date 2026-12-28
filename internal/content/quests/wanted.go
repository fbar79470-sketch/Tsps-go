package quests

import (
	"math/rand/v2"
	"reflect"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Wanted! (members), transcribed from upstream
// Wanted.Quest.js (1,585 lines) + wanted/Scenes.Wanted.js
// (749 lines). Words come from the "Wanted!" transcript
// page; this file supplies the variant selectors / Talk-to
// claims for Sir Tiffy Cashien (4687), Sir Amik Varze
// (4771, shared) and Lord Daquarius (4929), the prose
// conditions, the CommOrb (6635) Scan/Contact/Playback
// actions, the seven-stop trail, and the completion
// hand-in. Scenes live in wanted_scenes.go.
//
// Stages (durable; transmitted through varbit 1051
// "wanted_main", bits 0-10 of varp 571; cache quest 156
// completes at varbit >= 11, so wireStage maps the finer
// durable stages onto Quest Helper keys, 11 only on
// completion):
//   0 not started, 1 Tiffy briefed (see Amik),
//   2 squireship answered (see Tiffy for a crisis),
//   3 crisis arranged, 4 deputised (see Tiffy for
//   equipment), 5 CommOrb obtained (contact Savant),
//   6 Savant briefed (see Daquarius), 7 Daquarius
//   refuses (kill a Black Knight), 8 fur clue (see the
//   Zamorakian mage), 9 mage's price (20 essence),
//   10 Solus went east (go to Canifis), 11 scanning the
//   trail, 12 Solus defeated (hat to Amik), 13 complete.
// Wire map by stage: [0,3,4,5,6,8,8,8,8,8,9,9,10,11];
// stage 2 with the squire joke reads 3; inside Tiffy's
// briefing varbit steps 1/2/3 and 6->7 as the orb talk
// starts (per-player override, cleared on stage change).
//
// Trail: persisted "quest.wanted.mission" is the 1..7
// chase position, "wanted:destination" the current QH
// mission id. Positions 1 Canifis, 3 Champions' Guild,
// 5 Dorgesh-Kaan mine, 7 rune essence mine are fixed;
// 2/4/6 are picked from the fifteen random destinations.
// Mission varbits 1065..1101 (odd) name the destination,
// +1 the visited stops. The clue at a stop points at
// the next: random items at 1/3/5, blue cape at 2, bone
// spear at 4, 20 noted pure essence at 6.
//
// Start requires 32 quest points, The Lost Tribe,
// Recruitment Drive and Priest in Peril. The mage leg
// needs only the partial Abyss discovery (varp 492 >= 1)
// earned at the wilderness meeting; no miniquest
// completion is granted.
//
// Rewards: 1 QP, 5,000 Slayer XP, White Knight Armoury
// access; scroll item is Solus's hat (6636).
//
// Named gaps (upstream's, kept): grey toy horsey colour
// uncaptured; Playback dossiers unexpandable in the
// transcript dump; the Daquarius Black Knight kill counts
// anywhere, not only in his Taverley room; decline-branch
// wire values are Quest Helper keys. Go presentation gap:
// scan/finale scenes play the transcript variant through
// the normal dialogue runner with the captured timeline's
// trail/clue/teleport/spawn events scheduled alongside,
// instead of upstream's held-line chathead reconstruction
// (see wanted_scenes.go).

const (
	wnPage          = "Wanted!"
	wnVarp          = 571
	wnVarbitMain    = 1051
	wnVarbitSquire  = 1052
	wnVarbitIntel   = 1053
	wnVarbitDaquar  = 1055
	wnVarbitMage    = 1056
	wnVarbitKnight  = 1057 // summoned knight dead
	wnVarbitExposit = 1058
	wnVarpAbyss     = 492

	wnRequiredQP = 32

	wnStageStarted   = 1
	wnStageDeclined  = 2
	wnStageCrisis    = 3
	wnStageMission   = 4
	wnStageCommOrb   = 5
	wnStageContacted = 6
	wnStageDaquarius = 7
	wnStageFur       = 8
	wnStageMageDeal  = 9
	wnStageEast      = 10
	wnStageHunt      = 11
	wnStageDefeated  = 12
	wnStageComplete  = 13

	wnTiffyID          = 4687
	wnAmikID           = 4771
	wnDaquariusID      = 4929
	wnWildernessMageID = 2580
	wnVarrockMageID    = 2582
	wnSavantID         = 4931

	wnCommOrbItemID     = 6635
	wnSolusHatItemID    = 6636
	wnCoinsItemID       = 995
	wnLawRuneItemID     = 563
	wnEnchantedGemID    = 4155
	wnMoltenGlassID     = 1775
	wnRuneEssenceID     = 1436
	wnPureEssenceID     = 7936
	wnNotedPureID       = 7937
	wnOrbPriceCoins     = 10000
	wnEssencePrice      = 20
	wnRewardSlayerXP    = 5000
	wnStartHook         = "quest:wanted:start"
	wnTiffyJobsActionID = "jx2XNl"
	wnAmikCompleteID    = "iDVsvn"
)

var wnWireByStage = []int{0, 3, 4, 5, 6, 8, 8, 8, 8, 8, 9, 9, 10, 11}

var wnBlackKnightIDs = map[int]bool{516: true, 517: true, 4331: true}
var wnInitiateArmourIDs = map[int]bool{5574: true, 5575: true, 5576: true}

const (
	wnMissionAttr       = "quest.wanted.mission"
	wnDestinationAttr   = "wanted:destination"
	wnPendingAttr       = "wanted:pending-destination"
	wnCompletedAttr     = "wanted:completed-missions"
	wnSquireAttr        = "quest.wanted.squire"
	wnKnightDeadAttr    = "quest.wanted.black-knight-dead"
	wnIntelAttr         = "wanted:commorb-intel"
	wnDaquariusAttr     = "wanted:daquarius-hint"
	wnExpositionAttr    = "wanted:lord-d-exposition"
	wnMageHintAttr      = "wanted:zammy-mage-hint"
	wnMageInvitationAtt = "mage-of-zamorak:varrock-invitation"
	wnQuestPointsAttr   = "quest.points"
)

var wnInvestigationFlags = []struct {
	attr   string
	varbit int
}{
	{wnIntelAttr, wnVarbitIntel},
	{wnDaquariusAttr, wnVarbitDaquar},
	{wnExpositionAttr, wnVarbitExposit},
	{wnMageHintAttr, wnVarbitMage},
}

// Transcript variants on the "Wanted!" page.
const (
	wnVTiffyStart     = "starting-off"
	wnVTiffyContinue  = "starting-off-continuing-the-dialogue"
	wnVTiffySquireFix = "falador-park-the-crisis-talking-to-sir-tiffy-after-agreeing-to-be-amik-s-squire"
	wnVTiffyCrisis    = "falador-park-the-crisis-talking-to-sir-tiffy-after-declining-to-be-amik-s-squire"
	wnVTiffyBeforeAm  = "falador-park-the-crisis-talking-to-sir-tiffy-before-revisiting-sir-amik"
	wnVTiffyMission   = "falador-park-mission-details"
	wnVTiffyBeforeUse = "falador-park-mission-details-talking-to-tiffy-before-using-the-communication-orb"
	wnVTiffyOrbLost   = "falador-park-mission-details-claiming-another-communication-orb-from-tiffy"
	wnVTiffyDone      = "completing-the-quest-talking-to-tiffy"
	wnVAmikFirst      = "falador-castle-first-visit-to-sir-amik"
	wnVAmikRefused    = "falador-castle-first-visit-to-sir-amik-talking-to-sir-amik-after-refusing-to-become-his-squire"
	wnVAmikSquire     = "falador-castle-first-visit-to-sir-amik-talking-to-sir-amik-after-becoming-his-squire"
	wnVAmikSecond     = "falador-castle-second-visit-to-sir-amik"
	wnVAmikMission    = "falador-castle-second-visit-to-sir-amik-talking-to-sir-amik-after-agreeing-to-go-after-solus"
	wnVAmikDone       = "completing-the-quest-talking-to-sir-amik"
	wnVSavantFirst    = "falador-park-mission-details-contacting-savant"
	wnVSavantAgain    = "falador-park-mission-details-contacting-savant-again"
	wnVSavantPlayback = "commorb-files-playback"
	wnVRecord1        = "commorb-files-playback-solus-observation-record-1"
	wnVRecord2        = "commorb-files-playback-solus-observation-record-2"
	wnVRecordDossier  = "commorb-files-playback-dossier-of-solus-dellagar"
	wnVSavantCanifis  = "approaching-canifis"
	wnVSavantFailing  = "approaching-canifis-failing-scans"
	wnVSavantHint     = "approaching-canifis-talking-to-savant-again"
	wnVSavantHintCan  = "approaching-canifis-talking-to-savant-again-afterwards"
	wnVSavantHat      = "rune-essence-mine-ending-the-hunt-communicating-with-savant-after-defeating-solus"
	wnVDaquarius      = "lord-daquarius"
	wnVDaquariusBefor = "lord-daquarius-talking-to-lord-daquarius-again-before-killing-any-knights"
	wnVDaquariusStop  = "lord-daquarius-after-killing-a-black-knight"
	wnVDaquariusAfter = "lord-daquarius-talking-to-lord-daquarius-after-killing-a-black-knight"
	wnVDaquariusLearn = "lord-daquarius-talking-to-lord-daquarius-after-learning-about-solus"
	wnVMage           = "zamorakian-mage"
	wnVMageDeal       = "zamorakian-mage-the-essence-deal"
	wnVMageAgain      = "zamorakian-mage-talking-to-the-mage-of-zamorak-again"
)

type wnZone struct {
	minX, maxX, minY, maxY int
	levels                 []int
}

func (z wnZone) contains(loc game.Location) bool {
	levelOK := false
	for _, level := range z.levels {
		if loc.Z == level {
			levelOK = true
		}
	}
	return levelOK && loc.X >= z.minX && loc.X <= z.maxX &&
		loc.Y >= z.minY && loc.Y <= z.maxY
}

func wnZone0(minX, maxX, minY, maxY int) wnZone {
	return wnZone{minX, maxX, minY, maxY, []int{0}}
}

var (
	wnCanifisZone      = wnZone0(3456, 3530, 3455, 3520)
	wnWhiteKnightsZone = wnZone{2964, 2997, 3333, 3356, []int{0, 1, 2}}
)

type wnMission struct {
	name       string
	zones      []wnZone
	clueItem   int
	clueAmount int
	boxItem    int
	firstCond  string
	recapCond  string
}

// Missions 1..19 (Quest Helper ids); varbit 1065+2*(id-1),
// complete bit +1.
var wnMissions = map[int]wnMission{
	1:  {name: "Canifis", zones: []wnZone{wnCanifisZone}},
	2:  {name: "Champions' Guild", zones: []wnZone{wnZone0(3185, 3206, 3351, 3371)}, clueItem: 1021},
	3:  {name: "Dorgesh-Kaan mine", zones: []wnZone{wnZone0(3280, 3390, 9580, 9660)}, clueItem: 5016},
	4:  {name: "Rune essence mine", zones: []wnZone{wnZone0(2880, 2950, 4800, 4865)}, clueItem: wnNotedPureID, clueAmount: 20, boxItem: wnPureEssenceID},
	5:  {name: "Musa Point", zones: []wnZone{wnZone0(2913, 2919, 3158, 3166)}, clueItem: 1963, firstCond: "j5Pacg", recapCond: "HFiKqm"},
	6:  {name: "Draynor Market", zones: []wnZone{wnZone0(3077, 3085, 3246, 3254)}, clueItem: 2526, firstCond: "fvpmF5", recapCond: "LDNa0G"},
	7:  {name: "Goblin Village", zones: []wnZone{wnZone0(2947, 2967, 3499, 3516)}, clueItem: 288, firstCond: "xsrPZk", recapCond: "VfLdkk"},
	8:  {name: "Ardougne Market", zones: []wnZone{wnZone0(2655, 2668, 3301, 3313)}, clueItem: 948, firstCond: "TgXuG7", recapCond: "CXVORn"},
	9:  {name: "Grand Tree", zones: []wnZone{wnZone0(2463, 2469, 3493, 3499)}, clueItem: 662, firstCond: "ORbz7w", recapCond: "54UVrf"},
	10: {name: "Shrine of Scorpius", zones: []wnZone{wnZone0(2461, 2470, 3225, 3231)}, clueItem: 1724, firstCond: "A4f-N_", recapCond: "ZjlBeQ"},
	11: {name: "Ali Morrisane", zones: []wnZone{wnZone0(3300, 3306, 3209, 3216)}, clueItem: 4593, firstCond: "HZgS0z", recapCond: "7vXk1y"},
	12: {name: "Wizards' Tower", zones: []wnZone{{3098, 3120, 3153, 3178, []int{0, 1, 2}}}, clueItem: 579, firstCond: "YnbS1i", recapCond: "A8CgM8"},
	13: {name: "Brimhaven pub", zones: []wnZone{wnZone0(2791, 2800, 3154, 3170)}, clueItem: 1025, firstCond: "CAIvwn", recapCond: "ISP8Fl"},
	14: {name: "Castle Wars", zones: []wnZone{wnZone0(2420, 2460, 3075, 3105)}, clueItem: 4067, firstCond: "DPRk5N", recapCond: "DjhHrd"},
	15: {name: "Rellekka", zones: []wnZone{wnZone0(2630, 2700, 3635, 3690)}, clueItem: 3785, firstCond: "Xhbln-", recapCond: "z3YtI9"},
	16: {name: "McGrubor's Wood", zones: []wnZone{wnZone0(2624, 2654, 3470, 3502), wnZone0(2662, 2677, 3484, 3504)}, clueItem: 25, firstCond: "ErFows", recapCond: "bUhFQQ"},
	17: {name: "Slayer Tower", zones: []wnZone{wnZone0(3405, 3453, 3534, 3580)}, clueItem: 4166, firstCond: "jdDxg7", recapCond: "wtbH4I"},
	18: {name: "Yanille pub", zones: []wnZone{wnZone0(2548, 2557, 3077, 3082)}, clueItem: 1909, firstCond: "WhEdiy", recapCond: "4znMoL"},
	19: {name: "Lumbridge Swamp Caves", zones: []wnZone{wnZone0(3216, 3239, 9540, 9555)}, clueItem: 4517, firstCond: "2ZR-Ny", recapCond: "JAC5WU"},
}

var wnRandomMissions = []int{5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}

var wnFixedByPosition = map[int]int{1: 1, 3: 2, 5: 3, 7: 4}
var wnOldByPosition = map[int]int{1: 1, 2: 15, 3: 2, 4: 12, 5: 3, 6: 14, 7: 4}

func wnMissionVarbit(mission int) int { return 1065 + 2*(mission-1) }

var wnRecapMission = func() map[string]int {
	out := map[string]int{
		"Nx6niM": 2, "pLYUGv": 3, "lTnXsm": 4, "uEBRbB": 8,
	}
	for id, mission := range wnMissions {
		if mission.recapCond != "" {
			out[mission.recapCond] = id
		}
	}
	return out
}()

type wnWireOverride struct{ stage, value int }

type wanted struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	random       func() float64
	wireOverride map[*game.Player]wnWireOverride
	orbPath      map[*game.Player]string
	otherTopics  map[*game.Player]bool
	knight       map[*game.Player]*game.NPC
	solus        map[*game.Player]*game.NPC
	scenes       *wnScenes
}

func (q *wanted) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, wnPage, variant, nil)
}

func (q *wanted) later(p *game.Player, ticks int, fn func()) {
	q.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func (q *wanted) questComplete(p *game.Player, key string) bool {
	if other := q.rt.questByKey(key); other != nil {
		return other.IsComplete(p)
	}
	return false
}

func (q *wanted) bankHasHat(p *game.Player) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(wnSolusHatItemID) > 0 {
			return true
		}
	}
	return false
}

func (q *wanted) writeVarbit(p *game.Player, varbit, value int) {
	if sender := wnSenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

func (q *wanted) readVarbit(p *game.Player, varbit int) int {
	if sender := wnSenderOf(p); sender != nil {
		return sender.GetVarbit(varbit)
	}
	return 0
}

// wnSender is the session surface Wanted sends through.
type wnSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	GetVarp(id int) int
	SendInterfaceRemoval()
	SendSound(soundID, volume, delay int)
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
	SendGraphic(id, height, delay, x, y, level int)
	SendCameraReset()
}

func wnSenderOf(p *game.Player) wnSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(wnSender)
	return sender
}

// ---- trail state ----

func (q *wanted) position(p *game.Player) int { return p81Attr(p, wnMissionAttr) }
func (q *wanted) setPosition(p *game.Player, v int) {
	p.SetAttribute(wnMissionAttr, v)
}
func (q *wanted) destination(p *game.Player) int { return p81Attr(p, wnDestinationAttr) }
func (q *wanted) setDestination(p *game.Player, v int) {
	p.SetAttribute(wnDestinationAttr, v)
}
func (q *wanted) pending(p *game.Player) int { return p81Attr(p, wnPendingAttr) }
func (q *wanted) setPending(p *game.Player, v int) {
	p.SetAttribute(wnPendingAttr, v)
}
func (q *wanted) completedMask(p *game.Player) int { return p81Attr(p, wnCompletedAttr) }
func (q *wanted) setCompletedMask(p *game.Player, v int) {
	p.SetAttribute(wnCompletedAttr, v)
}
func (q *wanted) missionComplete(p *game.Player, mission int) bool {
	return q.completedMask(p)&(1<<(mission-1)) != 0
}
func (q *wanted) markMissionComplete(p *game.Player, mission int) {
	q.setCompletedMask(p, q.completedMask(p)|(1<<(mission-1)))
}

func wnIsRandom(mission int) bool {
	for _, id := range wnRandomMissions {
		if id == mission {
			return true
		}
	}
	return false
}

func (q *wanted) syncCompleted(p *game.Player) {
	mask := q.completedMask(p)
	for mission := 1; mission <= 19; mission++ {
		if q.readVarbit(p, wnMissionVarbit(mission)+1) == 1 {
			mask |= 1 << (mission - 1)
		}
	}
	q.setCompletedMask(p, mask)
}

func (q *wanted) missionFromVarbits(p *game.Player) int {
	for mission := 1; mission <= 19; mission++ {
		if q.readVarbit(p, wnMissionVarbit(mission)) == 1 {
			return mission
		}
	}
	return 0
}

func wnNormalizePosition(v int) int {
	if v >= 1 && v <= 7 {
		return v
	}
	return 1
}

func (q *wanted) chooseRandom(p *game.Player) int {
	var available []int
	for _, mission := range wnRandomMissions {
		if !q.missionComplete(p, mission) {
			available = append(available, mission)
		}
	}
	pool := available
	if len(pool) == 0 {
		pool = wnRandomMissions
	}
	random := q.random
	if random == nil {
		random = rand.Float64
	}
	index := int(random() * float64(len(pool)))
	if index < 0 {
		index = 0
	}
	if index >= len(pool) {
		index = len(pool) - 1
	}
	return pool[index]
}

func (q *wanted) ensurePending(p *game.Player) int {
	if pending := q.pending(p); wnIsRandom(pending) && !q.missionComplete(p, pending) {
		return pending
	}
	choice := q.chooseRandom(p)
	q.setPending(p, choice)
	return choice
}

// ensureHuntState keeps the seven-position trail and the
// QH mission varbits canonical; old saves (position only)
// migrate positions 2/4/6 to Rellekka/Wizards'/Castle Wars.
func (q *wanted) ensureHuntState(p *game.Player) (int, int) {
	raw := q.position(p)
	position := wnNormalizePosition(raw)
	if position != raw {
		q.setPosition(p, position)
	}
	q.syncCompleted(p)
	stored := q.destination(p)
	native := q.missionFromVarbits(p)
	oldSave := stored == 0 && native == 0
	destination := stored
	if fixed, ok := wnFixedByPosition[position]; ok {
		destination = fixed
	} else if !wnIsRandom(destination) || q.missionComplete(p, destination) {
		switch {
		case wnIsRandom(native) && !q.missionComplete(p, native):
			destination = native
		case oldSave:
			destination = wnOldByPosition[position]
		default:
			destination = q.chooseRandom(p)
		}
	}
	if _, ok := wnMissions[destination]; !ok {
		destination = 1
	}
	q.setDestination(p, destination)
	for mission := 1; mission <= 19; mission++ {
		want := 0
		if mission == destination {
			want = 1
		}
		if q.readVarbit(p, wnMissionVarbit(mission)) != want {
			q.writeVarbit(p, wnMissionVarbit(mission), want)
		}
	}
	if oldSave {
		for prior := 1; prior < position; prior++ {
			if mission := wnOldByPosition[prior]; mission != 0 {
				q.markMissionComplete(p, mission)
			}
		}
	}
	for mission := 1; mission <= 19; mission++ {
		q.writeVarbit(p, wnMissionVarbit(mission)+1,
			boolInt(q.missionComplete(p, mission)))
	}
	return position, destination
}

func (q *wanted) advanceTrail(p *game.Player, position, next int) {
	if current := q.destination(p); current != 0 {
		q.writeVarbit(p, wnMissionVarbit(current), 0)
		q.writeVarbit(p, wnMissionVarbit(current)+1, 1)
		q.markMissionComplete(p, current)
	}
	q.setDestination(p, next)
	q.writeVarbit(p, wnMissionVarbit(next), 1)
	q.setPending(p, 0)
	q.setPosition(p, position+1)
}

func (q *wanted) completeMission(p *game.Player, mission int) {
	q.writeVarbit(p, wnMissionVarbit(mission), 0)
	q.writeVarbit(p, wnMissionVarbit(mission)+1, 1)
	q.markMissionComplete(p, mission)
}

func (q *wanted) sendMissionVarbits(p *game.Player) {
	current := 0
	if q.quest.GetStage(p) == wnStageHunt {
		current = q.destination(p)
	}
	for mission := 1; mission <= 19; mission++ {
		q.writeVarbit(p, wnMissionVarbit(mission), boolInt(mission == current))
		q.writeVarbit(p, wnMissionVarbit(mission)+1,
			boolInt(q.missionComplete(p, mission)))
	}
}

func (q *wanted) nextMission(p *game.Player, position int) int {
	switch position {
	case 1, 3, 5:
		return q.ensurePending(p)
	case 2:
		return 2
	case 4:
		return 3
	case 6:
		return 4
	}
	return 0
}

func (q *wanted) grantClue(p *game.Player, itemID, amount int) {
	if amount <= 0 {
		amount = 1
	}
	if p81FreeSlots(p) < 1 && !p81Has(p, itemID, 1) {
		p.SendMessage("Savant transfers the item, but you have no room for it.")
		return
	}
	p81Give(p, itemID, amount)
}

// sceneClue / sceneAdvance are the scenes' trail hooks.
func (q *wanted) sceneClue(p *game.Player, position, next int) {
	if q.quest.GetStage(p) != wnStageHunt {
		return
	}
	if next == 0 {
		next = q.nextMission(p, position)
	}
	if mission, ok := wnMissions[next]; ok && mission.clueItem != 0 {
		q.grantClue(p, mission.clueItem, mission.clueAmount)
	}
}

func (q *wanted) sceneAdvance(p *game.Player, position, next int) {
	if q.quest.GetStage(p) != wnStageHunt || q.position(p) != position {
		return
	}
	if position == 7 {
		if p81FreeSlots(p) > 0 {
			p81Give(p, wnSolusHatItemID, 1)
		} else {
			p.SendMessage("You have no room for Solus's hat.")
		}
		q.completeMission(p, 4)
		q.quest.SetStage(p, wnStageDefeated)
		return
	}
	if position == 6 {
		q.writeVarbit(p, wnVarbitKnight, 1)
	}
	if next == 0 {
		next = q.nextMission(p, position)
	}
	q.advanceTrail(p, position, next)
}

// ---- investigation / wire ----

func (q *wanted) squireJoke(p *game.Player) bool {
	return p81Attr(p, wnSquireAttr) == 1
}
func (q *wanted) setSquireJoke(p *game.Player, value bool) {
	p.SetAttribute(wnSquireAttr, boolInt(value))
	q.writeVarbit(p, wnVarbitSquire, boolInt(value))
}
func (q *wanted) blackKnightDead(p *game.Player) bool {
	return p81Attr(p, wnKnightDeadAttr) == 1
}
func (q *wanted) setBlackKnightDead(p *game.Player, value bool) {
	p.SetAttribute(wnKnightDeadAttr, boolInt(value))
	if value {
		q.earnInvestigation(p, wnDaquariusAttr, wnVarbitDaquar, 2)
	}
}
func (q *wanted) earnInvestigation(p *game.Player, attr string, varbit, value int) {
	earned := p81Attr(p, attr)
	if value > earned {
		earned = value
	}
	p.SetAttribute(attr, earned)
	q.writeVarbit(p, varbit, earned)
}
func (q *wanted) syncMageInvitation(p *game.Player) {
	if p81Attr(p, wnMageInvitationAtt) == 1 {
		if sender := wnSenderOf(p); sender != nil && sender.GetVarp(wnVarpAbyss) == 0 {
			sender.SendVarp(wnVarpAbyss, 1)
		}
	}
}
func (q *wanted) syncInvestigation(p *game.Player) {
	q.writeVarbit(p, wnVarbitSquire, boolInt(q.squireJoke(p)))
	for _, flag := range wnInvestigationFlags {
		q.writeVarbit(p, flag.varbit, p81Attr(p, flag.attr))
	}
	q.syncMageInvitation(p)
}

func (q *wanted) setWireOverride(p *game.Player, value int) {
	q.wireOverride[p] = wnWireOverride{stage: q.quest.GetStage(p), value: value}
	q.writeVarbit(p, wnVarbitMain, value)
}

func (q *wanted) wireStage(stage int, p *game.Player) int {
	if p != nil {
		if override, ok := q.wireOverride[p]; ok {
			if override.stage == stage {
				return override.value
			}
			delete(q.wireOverride, p)
		}
	}
	if stage <= 0 {
		return 0
	}
	if stage >= wnStageComplete {
		return 11
	}
	if stage == wnStageDeclined && p != nil && q.squireJoke(p) {
		return 3
	}
	if stage < len(wnWireByStage) {
		return wnWireByStage[stage]
	}
	return 10
}

func (q *wanted) meetsRequirements(p *game.Player) bool {
	return p81Attr(p, wnQuestPointsAttr) >= wnRequiredQP &&
		q.questComplete(p, "the_lost_tribe") &&
		q.questComplete(p, "recruitment_drive") &&
		q.questComplete(p, "priest_in_peril")
}

func wnInZones(p *game.Player, zones []wnZone) bool {
	for _, zone := range zones {
		if zone.contains(p.Location()) {
			return true
		}
	}
	return false
}

// ---- selectors and Talk-to claims ----

func (q *wanted) amikVariant(p *game.Player) string {
	switch stage := q.quest.GetStage(p); {
	case stage < wnStageStarted || stage >= wnStageComplete:
		return ""
	case stage == wnStageStarted:
		return wnVAmikFirst
	case stage == wnStageDeclined:
		if q.squireJoke(p) {
			return wnVAmikSquire
		}
		return wnVAmikRefused
	case stage == wnStageCrisis:
		return wnVAmikSecond
	case stage < wnStageDefeated:
		return wnVAmikMission
	default:
		return wnVAmikDone
	}
}

func (q *wanted) tiffyVariant(p *game.Player) string {
	stage := q.quest.GetStage(p)
	switch {
	case stage >= wnStageComplete || stage == 0:
		return ""
	case stage == wnStageStarted:
		return wnVTiffyContinue
	case stage == wnStageDeclined:
		q.quest.SetStage(p, wnStageCrisis)
		if q.squireJoke(p) {
			q.setSquireJoke(p, false)
			return wnVTiffySquireFix
		}
		return wnVTiffyCrisis
	case stage == wnStageCrisis:
		return wnVTiffyBeforeAm
	case stage == wnStageMission:
		if p81Has(p, wnCommOrbItemID, 1) {
			return wnVTiffyBeforeUse
		}
		return wnVTiffyMission
	case !p81Has(p, wnCommOrbItemID, 1):
		return wnVTiffyOrbLost
	case stage >= wnStageDefeated:
		return wnVTiffyDone
	default:
		return wnVTiffyBeforeUse
	}
}

func (q *wanted) daquariusVariant(p *game.Player) string {
	stage := q.quest.GetStage(p)
	switch {
	case stage < wnStageContacted || stage >= wnStageComplete:
		return ""
	case stage == wnStageContacted:
		q.quest.SetStage(p, wnStageDaquarius)
		return wnVDaquarius
	case stage == wnStageDaquarius:
		if q.blackKnightDead(p) {
			q.quest.SetStage(p, wnStageFur)
			return wnVDaquariusAfter
		}
		return wnVDaquariusBefor
	default:
		return wnVDaquariusLearn
	}
}

func (q *wanted) selectVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	if q.quest.GetStage(p) >= wnStageComplete {
		return nil
	}
	var variant string
	switch event.NpcID {
	case wnAmikID:
		variant = q.amikVariant(p)
	case wnTiffyID:
		variant = q.tiffyVariant(p)
	case wnDaquariusID:
		variant = q.daquariusVariant(p)
	case wnVarrockMageID:
		if q.quest.GetStage(p) >= wnStageEast {
			variant = wnVMageAgain
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(wnPage, variant)
}

func (q *wanted) talkClaimed(p *game.Player, npcID int, variant string) bool {
	if variant == "" {
		return false
	}
	return q.play(p, npcID, variant)
}

func (q *wanted) talkAmik(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != wnAmikID ||
		!q.quest.IsStarted(event.Player) || q.quest.IsComplete(event.Player) {
		return false
	}
	return q.talkClaimed(event.Player, event.NpcID, q.amikVariant(event.Player))
}

func (q *wanted) talkTiffy(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != wnTiffyID ||
		q.quest.IsComplete(event.Player) || q.quest.GetStage(event.Player) == 0 {
		return false
	}
	return q.talkClaimed(event.Player, event.NpcID, q.tiffyVariant(event.Player))
}

func (q *wanted) talkDaquarius(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != wnDaquariusID {
		return false
	}
	return q.talkClaimed(event.Player, event.NpcID, q.daquariusVariant(event.Player))
}

func (q *wanted) talkWildernessMage(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != wnWildernessMageID {
		return false
	}
	stage := q.quest.GetStage(event.Player)
	if stage < wnStageFur || stage > wnStageMageDeal {
		return false
	}
	return q.rt.startTranscript(event.Player, event.NpcID,
		"Mage of Zamorak", "standard-dialogue-wilderness", event.NPC)
}

func (q *wanted) magePaid(p *game.Player) bool {
	return p81Attr(p, wnMageHintAttr) >= 2
}

// beforeVarrockMage claims the Varrock mage's Talk-to at
// stages 8-9 (Temple of the Eye claims it otherwise);
// stage 9's menu swaps the Solus option's steps for the
// deal variant's.
func (q *wanted) beforeVarrockMage(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NpcID != wnVarrockMageID ||
		q.otherTopics[event.Player] {
		return
	}
	if event.Action != "" && event.Action != "Talk-to" {
		return
	}
	p := event.Player
	if q.quest.GetStage(p) == wnStageMageDeal && q.magePaid(p) {
		q.quest.SetStage(p, wnStageEast)
	}
	stage := q.quest.GetStage(p)
	if stage < wnStageFur || stage > wnStageMageDeal {
		return
	}
	var selectFn func([]definition.DialogueStep) []definition.DialogueStep
	if stage == wnStageMageDeal {
		selectFn = q.mageDealMenu
	}
	if q.rt.startTranscriptSelect(p, wnVarrockMageID, wnPage, wnVMage,
		event.NPC, selectFn) {
		event.Handled = true
	}
}

func (q *wanted) mageDealMenu(steps []definition.DialogueStep) []definition.DialogueStep {
	record := q.rt.transcriptRecord(wnPage)
	if record == nil {
		return steps
	}
	deal := record.Variants[wnVMageDeal]
	out := make([]definition.DialogueStep, len(steps))
	copy(out, steps)
	for i := range out {
		for j := range out[i].Options {
			if out[i].Options[j].Text == "Solus Dellagar." {
				options := make([]definition.DialogueOptionStep, len(out[i].Options))
				copy(options, out[i].Options)
				options[j].Steps = deal
				out[i].Options = options
			}
		}
	}
	return out
}

// ---- conditions ----

func (q *wanted) commOrbComponents(p *game.Player) int {
	count := 0
	for _, id := range []int{wnLawRuneItemID, wnEnchantedGemID, wnMoltenGlassID} {
		if p81Has(p, id, 1) {
			count++
		}
	}
	return count
}

func (q *wanted) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, stepID := event.Player, event.StepID
	switch event.NpcID {
	case wnAmikID:
		switch stepID {
		case "ANzKYK":
			return p81Answer(false)
		case "w_d7ap":
			wears := false
			if p.Equipment() != nil {
				for _, item := range p.Equipment().GetValidItems() {
					if wnInitiateArmourIDs[item.ID()] {
						wears = true
					}
				}
			}
			return p81Answer(wears)
		case "OUdNKz":
			return p81Answer(p81Has(p, wnSolusHatItemID, 1))
		case "T0nCk0":
			return p81Answer(!p81Has(p, wnSolusHatItemID, 1) && q.bankHasHat(p))
		case "bv_oxV":
			return p81Answer(!p81Has(p, wnSolusHatItemID, 1) && !q.bankHasHat(p))
		}
	case wnTiffyID:
		components := q.commOrbComponents(p)
		full := p81FreeSlots(p) < 1
		switch stepID {
		case "Pih8D4":
			return p81Answer(full)
		case "vV_n5V":
			return p81Answer(!full && p81Has(p, wnCoinsItemID, wnOrbPriceCoins))
		case "MklfQk":
			return p81Answer(components == 0)
		case "r7GxEv", "bre0MU":
			return p81Answer(components > 0 && components < 3)
		case "WCsTWQ":
			return p81Answer(components == 3)
		}
	case wnVarrockMageID:
		essence := 0
		if p.Inventory() != nil {
			essence = p.Inventory().GetAmount(wnRuneEssenceID) +
				p.Inventory().GetAmount(wnPureEssenceID)
		}
		stack := p81Has(p, wnRuneEssenceID, wnEssencePrice) ||
			p81Has(p, wnPureEssenceID, wnEssencePrice)
		switch stepID {
		case "_jNeLm":
			return p81Answer(essence == 0)
		case "7EAVsM":
			return p81Answer(essence > 0 && !stack)
		case "V6Gbp-":
			return p81Answer(stack)
		}
	case wnSavantID:
		if stepID == "6G5sML" {
			return p81Answer(!p81Has(p, wnSolusHatItemID, 1) && !q.bankHasHat(p))
		}
		if mission, ok := wnRecapMission[stepID]; ok {
			return p81Answer(mission == q.destination(p))
		}
	}
	return nil
}

// ---- dialogue side effects ----

func (q *wanted) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != wnTiffyID || event.Hook != wnStartHook ||
		q.quest.GetStage(event.Player) != 0 {
		return
	}
	if !q.meetsRequirements(event.Player) {
		return
	}
	q.wireOverride[event.Player] = wnWireOverride{stage: wnStageStarted, value: 1}
	q.quest.SetStage(event.Player, wnStageStarted)
}

const wnTiffyNoSpace = "Well we in the Temple Knights have some specific equipment for situations such as this dontchaknow, but you'll need to free up some inventory space first!"

func (q *wanted) roomForCommOrb(p *game.Player, path string) bool {
	if p81FreeSlots(p) > 0 {
		return true
	}
	if path == "make" {
		return true
	}
	return path != "" && p.Inventory() != nil &&
		p.Inventory().GetAmount(wnCoinsItemID) == wnOrbPriceCoins
}

func (q *wanted) grantCommOrb(p *game.Player) {
	stage := q.quest.GetStage(p)
	if stage < wnStageMission || q.quest.IsComplete(p) ||
		p81Has(p, wnCommOrbItemID, 1) {
		return
	}
	path := ""
	if stage == wnStageMission {
		path = q.orbPath[p]
	}
	if !q.roomForCommOrb(p, path) {
		p.SendMessage(wnTiffyNoSpace)
		return
	}
	if stage == wnStageMission {
		delete(q.orbPath, p)
		if path == "make" {
			p81Delete(p, wnLawRuneItemID, 1)
			p81Delete(p, wnEnchantedGemID, 1)
			p81Delete(p, wnMoltenGlassID, 1)
		} else if p81Has(p, wnCoinsItemID, wnOrbPriceCoins) {
			p81Delete(p, wnCoinsItemID, wnOrbPriceCoins)
		}
	}
	p81Give(p, wnCommOrbItemID, 1)
	if stage == wnStageMission {
		q.quest.SetStage(p, wnStageCommOrb)
	}
}

func (q *wanted) grantLostHat(p *game.Player) {
	if q.quest.GetStage(p) != wnStageDefeated ||
		p81Has(p, wnSolusHatItemID, 1) || q.bankHasHat(p) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory slot for Solus's hat.")
		return
	}
	p81Give(p, wnSolusHatItemID, 1)
}

func (q *wanted) takeEssencePrice(p *game.Player) {
	if q.quest.GetStage(p) != wnStageMageDeal || q.magePaid(p) {
		return
	}
	switch {
	case p81Has(p, wnPureEssenceID, wnEssencePrice):
		p81Delete(p, wnPureEssenceID, wnEssencePrice)
	case p81Has(p, wnRuneEssenceID, wnEssencePrice):
		p81Delete(p, wnRuneEssenceID, wnEssencePrice)
	default:
		return
	}
	q.earnInvestigation(p, wnMageHintAttr, wnVarbitMage, 2)
}

func (q *wanted) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	stage := q.quest.GetStage(p)
	// Wire steps inside Tiffy's briefing / orb talk.
	switch {
	case npcID == wnTiffyID && stage == wnStageStarted &&
		text == "I guess... I don't really like blindly following orders though...":
		q.setWireOverride(p, 2)
	case npcID == wnTiffyID && stage == wnStageStarted && text == "Okaaaay....":
		q.setWireOverride(p, 3)
	case npcID == wnTiffyID && stage == wnStageMission &&
		strings.HasPrefix(text, "Well old ") &&
		strings.Contains(text, "we will need to equip you for the task"):
		q.setWireOverride(p, 7)
	}
	switch {
	case npcID == wnAmikID &&
		text == "As you wish, from this day forth you are my Squire!" &&
		stage == wnStageDeclined && q.squireJoke(p):
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			q.play(p, wnAmikID, wnVAmikSquire)
		}
	case npcID == wnSavantID && text == "So I should try a scan here in Canifis?" &&
		stage == wnStageHunt && q.position(p) == 1:
		q.writeVarbit(p, wnMissionVarbit(1), 1)
	case npcID == wnVarrockMageID && stage == wnStageMageDeal &&
		strings.HasPrefix(text, "Wow, that's some good thinking"):
		q.quest.SetStage(p, wnStageEast)
	case npcID == wnWildernessMageID && stage >= wnStageFur &&
		stage <= wnStageMageDeal &&
		strings.HasPrefix(text, "This isn't the place to talk. Visit me in Varrock's Chaos Temple"):
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			p.SetAttribute(wnMageInvitationAtt, 1)
			q.syncMageInvitation(p)
		}
	case npcID == wnSavantID &&
		(text == "From the look of the record, he would be worth talking to as well." ||
			strings.HasPrefix(text, "Record 1 shows Lord Daquarius")):
		q.earnInvestigation(p, wnIntelAttr, wnVarbitIntel, 1)
	case npcID == wnDaquariusID &&
		strings.HasPrefix(text, "You're going to have to find some other way to intimidate him"):
		q.earnInvestigation(p, wnDaquariusAttr, wnVarbitDaquar, 1)
	case npcID == wnDaquariusID &&
		(strings.HasPrefix(text, "All I know is that he left behind some fur") ||
			strings.HasPrefix(text, "I have already told you, I know nothing except that he left some fur")):
		q.earnInvestigation(p, wnExpositionAttr, wnVarbitExposit, 1)
	case npcID == wnVarrockMageID &&
		(strings.HasPrefix(text, "Twenty parts of rune essence is my price") ||
			text == "I do indeed. My price for this information is 20 pieces of rune essence."):
		q.earnInvestigation(p, wnMageHintAttr, wnVarbitMage, 1)
	case npcID == wnTiffyID &&
		(strings.Contains(text, "Here, take this Communications Orb") ||
			strings.Contains(text, "Here, take another")):
		q.grantCommOrb(p)
	case npcID == wnSavantID && strings.Contains(text, "I have sent you a duplicate"):
		q.grantLostHat(p)
	case npcID == wnVarrockMageID &&
		strings.Contains(text, "I have your essences right here"):
		q.takeEssencePrice(p)
	}
}

func (q *wanted) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	text := strings.ToLower(event.Option)
	switch event.NPCID {
	case wnAmikID:
		switch stage := q.quest.GetStage(p); {
		case stage == wnStageStarted && strings.Contains(text, "yes please"):
			q.setSquireJoke(p, true)
			q.quest.SetStage(p, wnStageDeclined)
		case stage == wnStageStarted && strings.Contains(text, "no, not right now"):
			q.setSquireJoke(p, false)
			q.quest.SetStage(p, wnStageDeclined)
		case stage == wnStageCrisis && strings.Contains(text, "sure, i'll help you"):
			q.quest.SetStage(p, wnStageMission)
		}
	case wnTiffyID:
		if q.quest.GetStage(p) != wnStageMission {
			return
		}
		switch {
		case strings.Contains(text, "buy one"):
			q.orbPath[p] = "buy"
		case strings.Contains(text, "have one made"):
			q.orbPath[p] = "make"
		case strings.HasPrefix(text, "yes"):
			switch q.orbPath[p] {
			case "make":
				q.grantCommOrb(p)
			case "buy":
				q.orbPath[p] = "buy-confirm"
			case "buy-confirm":
				q.grantCommOrb(p)
			}
		}
	case wnVarrockMageID:
		onPage := false
		for _, page := range event.Pages {
			if page.Page == wnPage {
				onPage = true
			}
		}
		if !onPage {
			return
		}
		stage := q.quest.GetStage(p)
		if stage < wnStageFur || stage > wnStageMageDeal {
			return
		}
		if text == "solus dellagar." && stage == wnStageFur {
			q.quest.SetStage(p, wnStageMageDeal)
		}
		if text == "something else." && event.NPC != nil {
			q.openOtherMageTopics(event)
		}
	}
}

func (q *wanted) openOtherMageTopics(event *game.NpcDialogueChoiceEvent) {
	p := event.Player
	event.End = true
	q.otherTopics[p] = true
	defer delete(q.otherTopics, p)
	clickType := 1
	if event.NPC != nil {
		// Talk-to is the mage's first option in the cache;
		// the re-emit carries the action text explicitly.
		clickType = 1
	}
	q.api.EmitNpcInteraction(&plugins.NpcInteractionEvent{
		Player:    p,
		NPC:       event.NPC,
		NpcID:     wnVarrockMageID,
		ClickType: clickType,
		Action:    "Talk-to",
		Location:  event.NPC.Location(),
	})
}

func (q *wanted) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NPCID == wnTiffyID && event.StepID == wnTiffyJobsActionID &&
		q.quest.GetStage(p) == 0 && q.meetsRequirements(p):
		event.Handled = true
		event.End = true
		q.rt.startTranscriptSelect(p, wnTiffyID, wnPage, wnVTiffyStart, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for _, step := range steps {
					if step.Type != "choice" {
						continue
					}
					for _, option := range step.Options {
						if option.Text == "Do you have any jobs for me yet?" {
							return option.Steps
						}
					}
				}
				return []definition.DialogueStep{}
			})
	case event.NPCID == wnAmikID && event.StepID == wnAmikCompleteID:
		event.Handled = true
		if q.quest.GetStage(p) >= wnStageDefeated &&
			p81Has(p, wnSolusHatItemID, 1) && !q.quest.IsComplete(p) {
			p81Delete(p, wnSolusHatItemID, 1)
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- CommOrb ----

func (q *wanted) beginHunt(p *game.Player) {
	if q.quest.GetStage(p) != wnStageEast {
		return
	}
	q.quest.SetStage(p, wnStageHunt)
	q.setPosition(p, 1)
	q.setDestination(p, 1)
	q.setPending(p, 0)
	q.setCompletedMask(p, 0)
	for mission := 1; mission <= 19; mission++ {
		q.writeVarbit(p, wnMissionVarbit(mission), 0)
		q.writeVarbit(p, wnMissionVarbit(mission)+1, 0)
	}
	q.later(p, 1, func() { q.play(p, wnSavantID, wnVSavantCanifis) })
}

func (q *wanted) handleScan(p *game.Player) {
	stage := q.quest.GetStage(p)
	if q.scenes.active(p) {
		return
	}
	if stage == wnStageEast && wnCanifisZone.contains(p.Location()) {
		q.beginHunt(p)
		return
	}
	if stage < wnStageHunt {
		p.SendMessage("There is nothing nearby to scan.")
		return
	}
	q.scenes.playScanEffect(p)
	if stage > wnStageHunt {
		q.later(p, 2, func() { p.SendMessage("You have nothing to scan for...") })
		return
	}
	position, destination := q.ensureHuntState(p)
	mission := wnMissions[destination]
	if position != 7 && wnInZones(p, mission.zones) {
		next := q.nextMission(p, position)
		nextMission := wnMissions[next]
		boxItem := nextMission.boxItem
		if boxItem == 0 {
			boxItem = nextMission.clueItem
		}
		q.scenes.playScan(p, position, destination, next,
			nextMission.firstCond, boxItem)
		return
	}
	q.later(p, 2, func() { q.play(p, wnSavantID, wnVSavantFailing) })
}

func (q *wanted) handleContact(p *game.Player) {
	stage := q.quest.GetStage(p)
	if q.quest.IsComplete(p) {
		p.SendMessage("Your Comm Orb remains dark.")
		return
	}
	if q.scenes.active(p) {
		return
	}
	switch {
	case stage < wnStageMission:
		p.SendMessage("You have no Temple Knight contact to reach yet.")
	case stage == wnStageMission:
		p.SendMessage("You should ask Sir Tiffy Cashien about your equipment first.")
	case stage == wnStageCommOrb:
		q.quest.SetStage(p, wnStageContacted)
		q.play(p, wnSavantID, wnVSavantFirst)
	case stage < wnStageHunt:
		q.play(p, wnSavantID, wnVSavantAgain)
	case stage == wnStageHunt:
		_, destination := q.ensureHuntState(p)
		variant := wnVSavantHint
		if destination == 1 {
			variant = wnVSavantHintCan
		}
		q.play(p, wnSavantID, variant)
	default:
		q.play(p, wnSavantID, wnVSavantHat)
	}
}

func (q *wanted) handlePlayback(p *game.Player) {
	if q.quest.GetStage(p) < wnStageCommOrb {
		p.SendMessage("There is nothing recorded on the CommOrb yet.")
		return
	}
	if !wnWhiteKnightsZone.contains(p.Location()) {
		q.rt.startTranscriptSelect(p, wnSavantID, wnPage, wnVSavantPlayback, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return []definition.DialogueStep{{Type: "call", Branch: "gqybR2"}}
			})
		return
	}
	q.api.SendMultiChatboxPrompt(p, "Select Information",
		"Dossier on Solus Dellagar", func() { q.play(p, wnSavantID, wnVRecordDossier) },
		"Solus Observation Record 1", func() { q.play(p, wnSavantID, wnVRecord1) },
		"Solus Observation Record 2", func() { q.play(p, wnSavantID, wnVRecord2) },
		"Cancel", func() {
			if sender := wnSenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
		})
}

func (q *wanted) handleCommOrbAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != wnCommOrbItemID {
		return
	}
	switch event.ClickType {
	case 1:
		event.Handled = true
		q.handleScan(event.Player)
	case 2:
		event.Handled = true
		q.handleContact(event.Player)
	case 4:
		event.Handled = true
		q.handlePlayback(event.Player)
	}
}

// ---- world events ----

func (q *wanted) clearFightSpawns(p *game.Player) {
	if knight := q.knight[p]; knight != nil {
		if knight.IsRegistered() {
			q.api.RemoveNpc(knight)
		}
		delete(q.knight, p)
	}
	delete(q.solus, p)
}

func (q *wanted) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	for owner, knight := range q.knight {
		if event.NPC != knight {
			continue
		}
		delete(q.knight, owner)
		if q.quest.GetStage(owner) == wnStageHunt && q.position(owner) == 6 {
			q.scenes.knightDefeated(owner)
		}
		return
	}
	for owner, solus := range q.solus {
		if event.NPC != solus {
			continue
		}
		delete(q.solus, owner)
		if q.quest.GetStage(owner) == wnStageHunt && q.position(owner) == 7 {
			q.scenes.finaleWon(owner)
		}
		return
	}
	killer := event.Killer
	if killer == nil {
		return
	}
	if wnBlackKnightIDs[event.NpcID] &&
		q.quest.GetStage(killer) == wnStageDaquarius &&
		!q.blackKnightDead(killer) {
		q.setBlackKnightDead(killer, true)
		q.play(killer, wnDaquariusID, wnVDaquariusStop)
	}
}

// handleEssenceTeleport claims the runecrafting teleport
// claim (unexported payload; fields set by reflection,
// the Enter the Abyss precedent) at the hunt's last stop.
func (q *wanted) handleEssenceTeleport(payload any) {
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return
	}
	playerField := value.FieldByName("Player")
	if !playerField.IsValid() {
		return
	}
	p, _ := playerField.Interface().(*game.Player)
	if p == nil || q.quest.GetStage(p) != wnStageHunt {
		return
	}
	if position, _ := q.ensureHuntState(p); position != 7 || q.scenes.active(p) {
		return
	}
	var from [3]int
	if fromField := value.FieldByName("From"); fromField.IsValid() {
		if arr, ok := fromField.Interface().([3]int); ok {
			from = arr
		}
	}
	exit := game.Location{X: from[0], Y: from[1], Z: from[2]}
	stepsField := value.FieldByName("Steps")
	landField := value.FieldByName("Land")
	if !stepsField.IsValid() || !landField.IsValid() ||
		!stepsField.CanSet() || !landField.CanSet() {
		return
	}
	steps, _ := stepsField.Interface().(map[int]func())
	if steps == nil {
		steps = map[int]func(){}
	}
	steps[1] = func() { q.scenes.fade(p, true) }
	stepsField.Set(reflect.ValueOf(steps))
	landField.Set(reflect.ValueOf(func() { q.scenes.openFinale(p, exit) }))
}

func (q *wanted) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	if q.quest.GetStage(p) == wnStageHunt {
		q.ensureHuntState(p)
	}
	q.syncInvestigation(p)
	q.rt.refreshQuestList(p, false)
}

func (q *wanted) handleBootstrap(payload any) {
	if p := wnPayloadPlayer(payload); p != nil {
		q.sendMissionVarbits(p)
		q.syncInvestigation(p)
	}
}

func wnPayloadPlayer(payload any) *game.Player {
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	field := value.FieldByName("Player")
	if !field.IsValid() {
		return nil
	}
	p, _ := field.Interface().(*game.Player)
	return p
}

func (q *wanted) handleLogout(p *game.Player) {
	if p == nil {
		return
	}
	q.scenes.abort(p)
	q.clearFightSpawns(p)
	delete(q.orbPath, p)
}

func (q *wanted) handlePlayerDied(payload any) {
	if p := wnPayloadPlayer(payload); p != nil {
		q.scenes.abort(p)
		q.clearFightSpawns(p)
	}
}

// ---- journal and rewards ----

func (q *wanted) huntJournal(p *game.Player) []string {
	position := wnNormalizePosition(q.position(p))
	destination := q.destination(p)
	current := "the location Savant's clue points to"
	if mission, ok := wnMissions[destination]; ok {
		current = mission.name
	}
	randomStop := func(index int, future string) string {
		switch {
		case position == index:
			return current
		case position > index:
			return "a previous clue's location"
		default:
			return future
		}
	}
	stops := []struct {
		index int
		label string
	}{
		{1, "Canifis"},
		{2, randomStop(2, "the location Savant's clue points to")},
		{3, "Champions' Guild"},
		{4, randomStop(4, "a location indicated by Savant's clue")},
		{5, "Dorgesh-Kaan mine"},
		{6, randomStop(6, "a location indicated by Savant's clue")},
		{7, "Rune essence mine"},
	}
	lines := []string{"I am chasing Solus Dellagar across Gielinor:"}
	for _, stop := range stops {
		line := "- Scan for Solus at " + stop.label
		switch {
		case stop.index < position:
			lines = append(lines, "<str>"+line+"</str>")
		case stop.index == position:
			lines = append(lines, "<col=800000>"+line+"</col>")
		default:
			lines = append(lines, line)
		}
	}
	return lines
}

func (q *wanted) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= wnStageComplete:
		return []string{
			"<str>I was deputised into the White Knights and tracked down the</str>",
			"<str>murder-mage Solus Dellagar.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= wnStageDefeated:
		return []string{
			"I have defeated Solus Dellagar and taken his hat.",
			"",
			"I should take <col=800000>Solus's hat</col> to <col=800000>Sir Amik Varze</col>",
			"in the <col=800000>White Knights' Castle</col> to become a",
			"White Knight.",
		}
	case stage >= wnStageHunt:
		return q.huntJournal(p)
	case stage >= wnStageEast:
		return []string{
			"Solus Dellagar went east, and the fur clue points to the werewolves.",
			"",
			"I should search for him in <col=800000>Canifis</col> and use the",
			"<col=800000>Scan</col> option of my CommOrb.",
		}
	case stage >= wnStageMageDeal:
		return []string{
			"The Mage of Zamorak in Varrock will sell me information about",
			"Solus for <col=800000>20 unnoted rune or pure essence</col>.",
		}
	case stage >= wnStageFur:
		return []string{
			"Lord Daquarius told me Solus left some fur behind, but it was",
			"not bear fur.",
			"",
			"Savant suggests the <col=800000>Zamorakian mage</col> in south-east",
			"<col=800000>Varrock</col> may know more.",
		}
	case stage >= wnStageDaquarius:
		return []string{
			"Lord Daquarius refuses to talk.",
			"",
			"Kill one of his <col=800000>Black Knights</col> in the",
			"<col=800000>Taverley Dungeon</col> to make him bargain.",
		}
	case stage >= wnStageContacted:
		return []string{
			"Savant sent me two observation records through the CommOrb.",
			"",
			"Investigate <col=800000>Lord Daquarius</col> in the",
			"<col=800000>Taverley Dungeon</col> and the <col=800000>Zamorakian",
			"mage</col> in south-east Varrock.",
		}
	case stage >= wnStageCommOrb:
		return []string{
			"Sir Tiffy gave me a <col=800000>CommOrb</col>.",
			"",
			"Use its <col=800000>Contact</col> option to speak to",
			"<col=800000>Savant</col>.",
		}
	case stage >= wnStageMission:
		return []string{
			"Sir Amik deputised me to hunt Solus Dellagar.",
			"",
			"I should ask <col=800000>Sir Tiffy Cashien</col> in",
			"<col=800000>Falador Park</col> for my equipment.",
		}
	case stage >= wnStageCrisis:
		return []string{
			"Sir Tiffy has arranged a crisis to force Sir Amik's hand.",
			"",
			"Report to <col=800000>Sir Amik Varze</col> in the",
			"<col=800000>White Knights' Castle</col>.",
		}
	case stage >= wnStageDeclined:
		return []string{
			"<str>I told Sir Amik Varze I have quit the Temple Knights.</str>",
			"",
			"Report back to <col=800000>Sir Tiffy Cashien</col> in",
			"<col=800000>Falador Park</col>.",
		}
	case stage >= wnStageStarted:
		return []string{
			"Sir Tiffy wants me to tell Sir Amik that I have quit the",
			"Temple Knights and to decline his offer of a squireship.",
			"",
			"Speak to <col=800000>Sir Amik Varze</col> in the",
			"<col=800000>White Knights' Castle</col>.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Sir Tiffy Cashien</col>",
		"in <col=800000>Falador Park</col>.",
		"",
		"I need to have completed <col=800000>The Lost Tribe</col> and",
		"<col=800000>Recruitment Drive</col>.",
	}
}

func (q *wanted) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillSlayer, wnRewardSlayerXP)
	}
}

func registerWanted(rt *runtime, api *plugins.Api) *wanted {
	q := &wanted{
		rt: rt, api: api,
		random:       rand.Float64,
		wireOverride: map[*game.Player]wnWireOverride{},
		orbPath:      map[*game.Player]string{},
		otherTopics:  map[*game.Player]bool{},
		knight:       map[*game.Player]*game.NPC{},
		solus:        map[*game.Player]*game.NPC{},
	}
	q.scenes = newWnScenes(q)
	api.PersistAttribute(wnMissionAttr, 0)
	api.PersistAttribute(wnDestinationAttr, 0)
	api.PersistAttribute(wnPendingAttr, 0)
	api.PersistAttribute(wnCompletedAttr, 0)
	api.PersistAttribute(wnSquireAttr, 0)
	api.PersistAttribute(wnKnightDeadAttr, 0)
	for _, flag := range wnInvestigationFlags {
		api.PersistAttribute(flag.attr, 0)
	}
	api.PersistAttribute(wnMageInvitationAtt, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "wanted",
		Name:            "Wanted!",
		VarpID:          wnVarp,
		HasVarp:         true,
		VarbitID:        wnVarbitMain,
		HasVarbit:       true,
		StartedValue:    intPtr(wnStageStarted),
		CompletionValue: intPtr(wnStageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			return q.wireStage(stage, p)
		},
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillSlayer, Amount: wnRewardSlayerXP, Label: "Slayer"},
		},
		OtherRewards: []string{"Access to the", "White Knight Armoury"},
		ScrollItemID: intPtr(wnSolusHatItemID),
		BuildJournal: q.journal,
		OnReward:     q.grantReward,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	talk := func(handler func(*plugins.NpcInteractionEvent) bool) map[string]plugins.NpcInteractionHandler {
		return map[string]plugins.NpcInteractionHandler{"Talk-to": handler}
	}
	api.OnNpcInteraction("Sir Tiffy Cashien", talk(q.talkTiffy))
	api.OnNpcInteraction("Sir Amik Varze", talk(q.talkAmik))
	api.OnNpcInteraction("Lord Daquarius", talk(q.talkDaquarius))
	api.OnBeforeNpcInteraction(q.beforeVarrockMage)
	api.OnNpcInteraction("Mage of Zamorak", talk(q.talkWildernessMage))
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnItemAction(q.handleCommOrbAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{
		MinX: wnCanifisZone.minX, MaxX: wnCanifisZone.maxX,
		MinY: wnCanifisZone.minY, MaxY: wnCanifisZone.maxY,
		Levels: []int{0},
	}, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil &&
			q.quest.GetStage(event.Player) == wnStageEast {
			q.beginHunt(event.Player)
		}
	})
	api.OnCustomEvent("runecrafting:essence-teleport", q.handleEssenceTeleport)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.handleLogin(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", q.handleBootstrap)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.handleLogout(event.Player)
		}
	})
	api.OnCustomEvent("player:died", q.handlePlayerDied)
	rt.wanted = q
	return q
}
