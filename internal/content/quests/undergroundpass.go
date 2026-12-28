package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Underground Pass (members), ported from
// UndergroundPass.Quest.js (1,965 lines). Words come from
// the "Underground Pass" transcript page; this file supplies
// the variant selector, start hook, prose-condition answers,
// fire-arrow bridge, cave objects, Doll of Iban elements,
// paladin badges/unicorn horn into the blood well, and the
// Well of Voyage doll throw.
//
// Stages (varp 161, completion publishes 11): 1 spoke
// Koftik, 2 crossed bridge, 3 below the well, 4 boulder
// dislodged, 5 Iban's lair, 6 spoke Niloof, 7 witch's chest,
// 8 Iban's temple, 9 doll thrown, 10 complete. Progress bits
// mirror varp 162 in "quest.underground_pass.bits".
//
// Requirements: Biohazard, 25 Ranged.
// Rewards: 5 QP, 3,000 Agility + 3,000 Attack XP, Iban's
// staff (kept), Iban Blast, Klank's gauntlets; quest junk
// cleared on completion.
//
// Gaps: grid-tile maze, Iban's bolt pattern and soulless
// bite damage not simulated; unicorn boulder folded into the
// smashed cage; ledge/bridge falls don't drop into pits.
// The upstream route table (data/underground-pass-route.json)
// is not imported (no verbatim data): key travel implemented
// from tiles named in the plugin (cave in/out, bridge banks,
// rockslide-over, platform jump across footprint, subcavern
// pile exit); pipe/tunnel/gate/lever route landings fail
// closed with their transcript/message but no move, so those
// legs need the route table transcribed by the coordinator.
// Diary of Randas text not imported; a summary book opens.

const (
	upPage      = "Underground Pass"
	upPrefix    = "the-underground-pass-"
	upStartHook = "quest:underground-pass:start"

	upVarp     = 161
	upVarpBits = 162

	upStageKoftik    = 1
	upStageBridge    = 2
	upStageSecond    = 3
	upStageUnicorn   = 4
	upStageMain      = 5
	upStageNiloof    = 6
	upStageDoll      = 7
	upStageTemple    = 8
	upStageDefeated  = 9
	upStageComplete  = 10
	upBitsAttr       = "quest.underground_pass.bits"
	upBitBlood       = 1
	upBitDove        = 2
	upBitAshes       = 3
	upBitShadow      = 4
	upBitDroppedCat  = 9
	upBitReadJournal = 10
	upBitStarted     = 11
	upBitSearched    = 12
	upBitSpokenJerro = 13
	upBitThrownJerro = 14
	upBitThrownCarl  = 15
	upBitThrownHarry = 16
	upBitKoftikMad   = 17
	upBitThrownHorn  = 18
	upBitReadHistory = 19
	upBitReadWell    = 20
	upBitPouredBrew  = 21
	upBitMetKoftik   = 22
	upBitKamenFood   = 30

	upKoftikChat = 3413

	// Items.
	upOilyCloth   = 1485
	upRailing     = 1486
	upUnicornHorn = 1487
	upDoll        = 1492
	upOldJournal  = 1493
	upHistory     = 1494
	upGauntlets   = 1495
	upDove        = 1496
	upWitchCat    = 1491
	upDwarfBrew   = 1501
	upAshes       = 1502
	upShadow      = 1500
	upStaff       = 1409
	upBucket      = 1925
	upTinderbox   = 590
	upRope        = 954
	upPlank       = 960
	upCoins       = 995
	upSpade       = 952
	upMeatPie     = 2327
	upStew        = 2003
	upBread       = 2309
	upAttackPot   = 123
	upRestorePot  = 127
	upSalmon      = 329
	upDeathRune   = 560
	upFireRune    = 554

	// Objects.
	upCaveEntrance  = 3213
	upCaveExit      = 3214
	upGuideRope     = 3340
	upGuideRope2    = 3341
	upWellOfIban    = 3264
	upBloodWell     = 3305
	upWellOfVoyage  = 3359
	upFurnace       = 3294
	upSmashedCage   = 3308
	upCrate         = 3360
	upShadowChest   = 3274
	upWitchWindow   = 3362
	upBrewBarrel    = 3344
	upAbandoned     = 35938
	upOrbTrapRock   = 3339
	upCellGate      = 3266
	upShortcutGate  = 3268
	upRockpile      = 3307
	upMudCave       = 3217
	upPostIbanCave  = 3224
	upLooseMud      = 3216
	upRopeSwing     = 23123
	upRopeSwingRock = 23125
	upPileOfRocks   = 3265
	upSwamp         = 3263
	upRockslide     = 3309
	upOneWayPipe    = 3235
	upPipeBlocked   = 3236
	upUnicornPipe   = 3237
	upMazePipe      = 35941
	upMazePipeBlock = 35942
)

var (
	upKoftikIDs  = map[int]bool{3413: true, 8976: true}
	upNiloofIDs  = map[int]bool{4551: true, 8941: true}
	upKlankIDs   = map[int]bool{4552: true, 8940: true}
	upKamenIDs   = map[int]bool{4553: true, 8942: true}
	upLathasIDs  = map[int]bool{8046: true, 8842: true, 8843: true, 9005: true, 11022: true}
	upPaladinIDs = map[int]bool{8987: true, 8988: true, 8989: true}
	upSlaveVars  = map[int]string{
		8979: upPrefix + "talking-to-the-slaves-slave-1",
		8980: upPrefix + "talking-to-the-slaves-slave-2",
		8981: upPrefix + "talking-to-the-slaves-slave-3",
		8982: upPrefix + "talking-to-the-slaves-slave-4",
		8983: upPrefix + "talking-to-the-slaves-slave-5",
		8984: upPrefix + "talking-to-the-slaves-slave-6",
		8985: upPrefix + "talking-to-the-slaves-slave-7",
	}
	upOrbIDs       = []int{1481, 1482, 1483, 1484}
	upOrbBits      = []int{5, 6, 7, 8}
	upAmuletIDs    = []int{1497, 1498, 1499}
	upBadgeBit     = map[int]int{1488: upBitThrownJerro, 1489: upBitThrownCarl, 1490: upBitThrownHarry}
	upKalragIDs    = map[int]bool{8993: true, 9216: true}
	upAmuletByNPC  = map[int]int{8994: 1497, 9217: 1497, 8995: 1498, 9218: 1498, 8996: 1499, 9219: 1499}
	upBadgeByNPC   = map[int]int{8987: 1488, 9210: 1488, 8988: 1489, 9211: 1489, 8989: 1490, 9212: 1490}
	upCatspeakIDs  = []int{4677, 6544, 17002, 17040}
	upZamorakTops  = map[int]bool{1035: true, 1036: true}
	upZamorakBots  = map[int]bool{1033: true, 1034: true}
	upArrowToFire  = map[int]int{882: 598, 884: 2532, 886: 2534, 888: 2536, 890: 2538, 892: 2540}
	upFireToLit    = map[int]int{598: 942, 2532: 2533, 2534: 2535, 2536: 2537, 2538: 2539, 2540: 2541}
	upBridgeLevers = map[int]bool{3241: true, 3242: true}
	upGuideRopes   = map[int]bool{upGuideRope: true, upGuideRope2: true}
	upUnicornDoors = map[int]bool{3220: true, 3221: true}
	upTempleDoors  = map[int]bool{3333: true, 3334: true}
	upWitchChests  = map[int]bool{3272: true, 3273: true}
	upWitchDoors   = map[int]bool{3270: true, 3271: true}
	upTombIDs      = map[int]bool{3353: true, 3354: true}
	upPlankRocks   = map[int]bool{3230: true, 3339: true}
	upOrbObjects   = map[int]int{37324: 1481, 37325: 1482, 37326: 1483}
	upPlatforms    = map[int]bool{3247: true, 3248: true, 3249: true, 3250: true, 3254: true, 3255: true, 3258: true, 3259: true, 3260: true, 3276: true, 3238: true}
	upTablets      = map[int]bool{3295: true, 3296: true, 3297: true, 3298: true, 3299: true, 3300: true, 3301: true, 3302: true}
	upTunnels      = map[int]bool{3218: true, 3219: true}

	upCaveInterior = game.Location{X: 2494, Y: 9716, Z: 0}
	upCaveSurface  = game.Location{X: 2435, Y: 3315, Z: 0}
	upBridgeWest   = game.Location{X: 2435, Y: 9716, Z: 0}
	upBridgeEast   = game.Location{X: 2447, Y: 9716, Z: 0}
	upFallTile     = game.Location{X: 2485, Y: 9649, Z: 0}
)

type undergroundPass struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu       sync.Mutex
	tiedRope map[*game.Player]bool
}

func (u *undergroundPass) stage(p *game.Player) int { return u.quest.GetStage(p) }
func (u *undergroundPass) bits(p *game.Player) int  { return p81Attr(p, upBitsAttr) }
func (u *undergroundPass) testBit(p *game.Player, bit int) bool {
	return u.bits(p)&(1<<uint(bit)) != 0
}
func (u *undergroundPass) setBit(p *game.Player, bit int) {
	next := u.bits(p) | (1 << uint(bit))
	p.SetAttribute(upBitsAttr, next)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(upVarpBits, next)
	}
}

func upHeld(p *game.Player, id int) bool { return p81Has(p, id, 1) }

func (u *undergroundPass) orbCount(p *game.Player) int {
	n := 0
	for _, bit := range upOrbBits {
		if u.testBit(p, bit) {
			n++
		}
	}
	return n
}

func (u *undergroundPass) elements(p *game.Player) int {
	n := 0
	for _, bit := range []int{upBitBlood, upBitDove, upBitAshes, upBitShadow} {
		if u.testBit(p, bit) {
			n++
		}
	}
	return n
}

func (u *undergroundPass) finishedDoll(p *game.Player) bool {
	return upHeld(p, upDoll) && u.elements(p) == 4
}

func (u *undergroundPass) doorUnlocked(p *game.Player) bool {
	return u.testBit(p, upBitThrownJerro) && u.testBit(p, upBitThrownCarl) &&
		u.testBit(p, upBitThrownHarry) && u.testBit(p, upBitThrownHorn)
}

func upEquipped(p *game.Player, slot int) int {
	if p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(slot).ID()
}

func upWearingRobes(p *game.Player) bool {
	return upZamorakTops[upEquipped(p, game.BodySlot)] && upZamorakBots[upEquipped(p, game.LegSlot)]
}
func upWearingGauntlets(p *game.Player) bool {
	return upEquipped(p, game.HandsSlot) == upGauntlets
}

func upHasBow(p *game.Player) bool {
	id := upEquipped(p, game.WeaponSlot)
	if id <= 0 {
		return false
	}
	name := strings.ToLower(p.ItemName(id))
	return strings.Contains(name, "bow") && !strings.Contains(name, "crossbow")
}

func upLitArrow(p *game.Player) (int, bool) {
	ammo := upEquipped(p, game.AmmunitionSlot)
	for _, lit := range upFireToLit {
		if ammo == lit {
			return lit, true
		}
	}
	for _, lit := range upFireToLit {
		if upHeld(p, lit) {
			return lit, true
		}
	}
	return 0, false
}

func upRoll(p *game.Player, skill int, base float64) bool {
	level := p.Skills().CurrentLevel(skill)
	if level < 1 {
		level = 1
	}
	chance := float64(level) / 99 * base
	if chance > 0.95 {
		chance = 0.95
	}
	if chance < 0.05 {
		chance = 0.05
	}
	return float64(p81RandInt(10000))/10000 < chance
}

func (u *undergroundPass) play(p *game.Player, variant string) bool {
	return u.rt.startTranscript(p, upKoftikChat, upPage, variant, nil)
}

func (u *undergroundPass) crossBridge(p *game.Player) {
	if p.Location().X >= 2444 {
		p81Move(p, upBridgeWest)
	} else {
		p81Move(p, upBridgeEast)
	}
}

func (u *undergroundPass) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := u.stage(p)
	variant := ""
	switch {
	case upLathasIDs[npcID]:
		switch {
		case stage >= upStageComplete:
			variant = "finishing-up-talking-to-king-lathas-again"
		case stage >= upStageDefeated:
			variant = "finishing-up"
		case stage >= upStageKoftik || u.testBit(p, upBitStarted):
			variant = "starting-off-talking-to-king-lathas-again"
		default:
			variant = "starting-off"
		}
	case upKoftikIDs[npcID]:
		switch {
		case stage >= upStageDefeated:
			variant = upPrefix + "talking-to-koftik"
		case stage >= upStageKoftik && !u.testBit(p, upBitMetKoftik):
			u.setBit(p, upBitMetKoftik)
			variant = upPrefix + "talking-to-koftik-or-attempting-to-enter-the-pass"
		case stage == upStageKoftik:
			if npcID == upKoftikChat {
				variant = upPrefix + "talking-to-koftik-outside-the-pass-again"
			} else {
				variant = upPrefix + "talking-to-koftik-at-the-bridge"
			}
		case stage < upStageKoftik:
			variant = upPrefix + "talking-to-koftik-outside-the-pass-again"
		case stage == upStageBridge:
			variant = upPrefix + "talking-to-koftik-after-lowering-the-bridge"
		case stage == upStageSecond:
			variant = upPrefix + "talking-to-koftik-at-the-grid-puzzle"
		case stage == upStageUnicorn:
			variant = upPrefix + "talking-to-koftik-after-the-stone-bridge-maze"
		case u.testBit(p, upBitKoftikMad):
			variant = upPrefix + "talking-to-koftik-again"
		default:
			variant = upPrefix + "talking-to-koftik-in-iban-s-lair"
		}
	case upNiloofIDs[npcID]:
		switch {
		case stage >= upStageDefeated:
			variant = upPrefix + "talking-to-niloof-after-killing-iban"
		case stage >= upStageTemple:
			variant = upPrefix + "talking-to-niloof-after-encountering-iban"
		case stage >= upStageDoll:
			variant = upPrefix + "returning-to-niloof"
		case stage >= upStageNiloof:
			variant = upPrefix + "talking-to-niloof-again"
		default:
			if stage >= upStageMain {
				u.quest.SetStage(p, upStageNiloof)
			}
			variant = upPrefix + "talking-to-niloof"
		}
	case upKlankIDs[npcID]:
		switch {
		case stage >= upStageTemple:
			variant = upPrefix + "talking-to-klank-again"
		case stage >= upStageDoll:
			variant = upPrefix + "talking-to-klank-unknown-conditions"
		default:
			variant = upPrefix + "talking-to-klank"
		}
	case upKamenIDs[npcID]:
		if u.testBit(p, upBitKamenFood) {
			variant = upPrefix + "talking-to-kamen-again-after-receiving-free-food"
		} else {
			variant = upPrefix + "talking-to-kamen"
		}
	case upSlaveVars[npcID] != "":
		variant = upSlaveVars[npcID]
	case upPaladinIDs[npcID]:
		switch {
		case stage >= upStageDefeated:
			variant = "historical-talking-to-any-of-the-paladins-post-quest"
		case u.testBit(p, upBitSpokenJerro):
			variant = upPrefix + "talking-to-the-paladins-again-after-receiving-supplies"
		default:
			variant = upPrefix + "speaking-to-any-of-the-paladins"
		}
	case npcID == 8991: // Kardia
		if stage >= upStageNiloof {
			variant = upPrefix + "opening-the-witch-s-door-or-searching-window"
		} else {
			variant = upPrefix + "attempting-to-open-the-door-or-search-the-window-of-the-witch-s-house-before-talking-to-niloof"
		}
	case npcID == 8992: // Witch's cat
		variant = upPrefix + "the-witch-s-cat"
	case npcID == 8997: // Disciple of Iban
		if upWearingRobes(p) {
			variant = upPrefix + "talking-to-the-disciples-of-iban-while-wearing-zamorak-robes"
		} else {
			variant = upPrefix + "talking-to-the-disciples-of-iban-if-not-wearing-zamorak-robes"
		}
	case npcID == 8998: // Iban
		if stage >= upStageTemple {
			variant = upPrefix + "facing-iban"
		} else {
			variant = upPrefix + "entering-iban-s-temple"
		}
	default:
		return nil
	}
	return p81Variant(upPage, variant)
}

func (u *undergroundPass) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	onPage := false
	for _, page := range event.Pages {
		if page.Page == upPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := u.stage(p)
	slots := p81FreeSlots(p)
	coins := p.Inventory().GetAmount(upCoins)
	answer := func(v bool) *bool { return p81Answer(v) }
	has := func(id int) bool { return upHeld(p, id) }

	if event.StepID == "_NEbY7" {
		return answer(u.testBit(p, upBitReadHistory) && !u.finishedDoll(p))
	}
	if strings.Contains(value, "requirements for regicide") {
		req := p.Skills().CurrentLevel(game.SkillAgility) >= 56 &&
			p.Skills().CurrentLevel(game.SkillCrafting) >= 10
		if strings.Contains(value, "does not") {
			req = !req
		}
		return answer(req)
	}
	if strings.Contains(value, "unknown condition") {
		return nil
	}
	_, lit := upLitArrow(p)
	switch {
	case strings.Contains(value, "without having a bow"):
		return answer(!upHasBow(p))
	case strings.Contains(value, "without fire arrows"):
		return answer(!lit)
	case strings.Contains(value, "from the right position"):
		return answer(p.Location().Y >= 9700)
	case strings.Contains(value, "from the wrong position"):
		return answer(p.Location().Y < 9700)
	case strings.Contains(value, "from the other side of the bridge"):
		return answer(false)
	case strings.Contains(value, "before talking to koftik"):
		return answer(!u.testBit(p, upBitMetKoftik))
	case strings.Contains(value, "after talking to koftik but with a full inventory"):
		return answer(u.testBit(p, upBitMetKoftik) && slots < 1)
	case strings.Contains(value, "taking one cloth"):
		return answer(slots >= 1 && !has(upOilyCloth))
	case strings.Contains(value, "taking more than one cloth"):
		return answer(slots >= 1 && has(upOilyCloth))
	case strings.Contains(value, "from the wrong side"):
		return answer(false)
	case strings.Contains(value, "from the right side"):
		return answer(true)
	case strings.Contains(value, "tying the rope"):
		u.mu.Lock()
		tied := u.tiedRope[p]
		u.mu.Unlock()
		return answer(tied)
	case strings.Contains(value, "swinging back the other way"):
		return answer(true)
	}
	if strings.Contains(value, "disarmed") {
		disarmed := upRoll(p, game.SkillThieving, 0.85)
		switch {
		case strings.Contains(value, "successfully disarmed with a full inventory"):
			return answer(disarmed && slots < 1)
		case strings.Contains(value, "successfully disarmed with free space"):
			return answer(disarmed && slots >= 1)
		case strings.Contains(value, "if successfully disarmed"):
			return answer(disarmed)
		case strings.Contains(value, "if unsuccessfully disarmed"):
			return answer(!disarmed)
		}
	}
	anyOrb := false
	for _, id := range upOrbIDs {
		anyOrb = anyOrb || has(id)
	}
	allAmulets := true
	for _, id := range upAmuletIDs {
		allAmulets = allAmulets && has(id)
	}
	catspeak := false
	for _, id := range upCatspeakIDs {
		catspeak = catspeak || has(id)
	}
	switch {
	case strings.Contains(value, "searching the rock"):
		return answer(true)
	case strings.Contains(value, "crossing the rock with a plank"):
		return answer(has(upPlank))
	case strings.Contains(value, "already having the orb in your inventory"):
		return answer(anyOrb)
	case strings.Contains(value, "failing to cross"):
		return answer(!upRoll(p, game.SkillAgility, 0.9))
	case strings.Contains(value, "successfully crossing"):
		return answer(upRoll(p, game.SkillAgility, 0.9))
	case strings.Contains(value, "while already having a railing piece"),
		strings.Contains(value, "with a railing piece"):
		return answer(has(upRailing))
	case strings.Contains(value, "without a railing piece"):
		return answer(!has(upRailing))
	case strings.Contains(value, "while already having the unicorn horn"):
		return answer(has(upUnicornHorn))
	case strings.Contains(value, "after dropping both the book and doll with only 1 open"):
		return answer(slots == 1)
	case strings.Contains(value, "after dropping both the book and doll with 2 or more open"):
		return answer(slots >= 2)
	case strings.Contains(value, "after dropping the doll and/or book while not having any open"):
		return answer(slots < 1)
	case strings.Contains(value, "after dropping the doll with open"):
		return answer(slots >= 1 && !has(upDoll))
	case strings.Contains(value, "after dropping the book with open"):
		return answer(slots >= 1 && !has(upHistory))
	case strings.Contains(value, "without 4 or more inventory"),
		strings.Contains(value, "without enough inventory spots open"):
		return answer(slots < 4)
	case strings.Contains(value, "4 or more inventory"):
		return answer(slots >= 4)
	case strings.Contains(value, "3 or more inventory spaces open"),
		strings.Contains(value, "with 3 or more inventory spaces"):
		return answer(slots >= 3)
	case strings.Contains(value, "without enough inventory space"):
		return answer(slots < 3)
	case strings.Contains(value, "7 or more free inventory slots"):
		return answer(slots >= 7)
	case strings.Contains(value, "enough room in their inventory"),
		strings.Contains(value, "enough room in the inventory"):
		return answer(slots < 7)
	case strings.Contains(value, "without room"), strings.Contains(value, "full inventory"),
		strings.Contains(value, "no room in"), strings.Contains(value, "don't have enough room"),
		strings.Contains(value, "doesn't have enough room for it"):
		return answer(slots < 1)
	case strings.Contains(value, "with open inventory"),
		strings.Contains(value, "has room in"):
		return answer(slots >= 1)
	case strings.Contains(value, "without enough coins"):
		if event.StepID == "eLjI7-" {
			return answer(coins < 5000)
		}
		return answer(coins < 75)
	case strings.Contains(value, "with enough coins and inventory space"):
		return answer(coins >= 75 && slots >= 3)
	case strings.Contains(value, "without a catspeak amulet"):
		return answer(!catspeak)
	case strings.Contains(value, "with a catspeak amulet"):
		return answer(catspeak)
	case strings.Contains(value, "trying to pick it up with a full inventory"):
		return answer(slots < 1)
	case strings.Contains(value, "picking it up with inventory space early"):
		return answer(stage < upStageNiloof)
	case strings.Contains(value, "trying to pick up a second cat"),
		strings.Contains(value, "dropping the cat"):
		return answer(has(upWitchCat))
	case strings.Contains(value, "searching the window"),
		strings.Contains(value, "opening the door"),
		strings.Contains(value, "trying to talk to the witch"):
		return answer(true)
	case strings.Contains(value, "filling bucket"):
		return answer(has(upBucket))
	case strings.Contains(value, "without a bucket"):
		return answer(!has(upBucket))
	case strings.Contains(value, "without the doll of iban or book"):
		return answer(!has(upDoll) || !has(upHistory))
	case strings.Contains(value, "with the doll and book"):
		return answer(has(upDoll) && has(upHistory))
	case strings.Contains(value, "without the doll of iban"):
		return answer(!has(upDoll))
	case strings.Contains(value, "throwing the doll into the well"):
		return answer(u.finishedDoll(p))
	case strings.Contains(value, "if the player lost the doll"):
		return answer(stage >= upStageTemple && !has(upDoll))
	case strings.Contains(value, "if the player also lost the book"):
		return answer(!has(upHistory))
	case strings.Contains(value, "attempting to use dwarf brew on the tomb before reading"):
		return answer(!u.testBit(p, upBitReadHistory))
	case strings.Contains(value, "after reading the history of iban and without the doll"):
		return answer(u.testBit(p, upBitReadHistory) && !has(upDoll))
	case strings.Contains(value, "after reading the history of iban and with the doll"):
		return answer(u.testBit(p, upBitReadHistory) && has(upDoll))
	case strings.Contains(value, "attempting to pour brew on the tomb a second time"):
		return answer(u.testBit(p, upBitPouredBrew))
	case strings.Contains(value, "lighting the tomb"):
		return answer(has(upTinderbox))
	case strings.Contains(value, "searching the tomb while already having iban's ashes"):
		return answer(has(upAshes))
	case strings.Contains(value, "after smearing the ashes on the doll"):
		return answer(u.testBit(p, upBitAshes))
	case strings.Contains(value, "before reading the history of iban"):
		return answer(!u.testBit(p, upBitReadHistory))
	case strings.Contains(value, "after reading the history of iban"):
		return answer(u.testBit(p, upBitReadHistory))
	case strings.Contains(value, "without all 3 amulets"):
		return answer(!allAmulets)
	case strings.Contains(value, "with all 3 amulets"):
		return answer(allAmulets)
	case strings.Contains(value, "searching again after getting iban's shadow"):
		return answer(has(upShadow))
	case strings.Contains(value, "without having klank's gauntlets in the inventory"):
		return answer(!has(upGauntlets) && !upWearingGauntlets(p))
	case strings.Contains(value, "with open inventory space while wearing the gauntlets"):
		return answer(slots >= 1 && upWearingGauntlets(p))
	case strings.Contains(value, "without wearing klank's gauntlets"):
		return answer(!upWearingGauntlets(p))
	case strings.Contains(value, "while wearing klank's gauntlets"):
		return answer(upWearingGauntlets(p))
	case strings.Contains(value, "without wearing zamorak robes"):
		return answer(!upWearingRobes(p))
	case strings.Contains(value, "while wearing zamorak robes with the finished doll"):
		return answer(upWearingRobes(p) && u.finishedDoll(p))
	case strings.Contains(value, "leaving the temple"):
		return answer(false)
	case strings.Contains(value, "after killing iban"):
		return answer(stage >= upStageDefeated)
	case strings.Contains(value, "before throwing all 4 items in"):
		return answer(!u.doorUnlocked(p))
	case strings.Contains(value, "after unlocking the doors"):
		return answer(u.doorUnlocked(p))
	}
	return nil
}

func (u *undergroundPass) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Hook != upStartHook {
		return
	}
	p := event.Player
	if event.NPCID != 0 && !upLathasIDs[event.NPCID] {
		return
	}
	if p.Skills().MaxLevel(game.SkillRanged) < 25 {
		p.SendMessage("You need a Ranged level of at least 25 to start this quest.")
		return
	}
	if !k132aQuestComplete(u.rt, p, "biohazard") {
		p.SendMessage("You must complete Biohazard to start this quest.")
		return
	}
	u.setBit(p, upBitStarted)
	if u.stage(p) < upStageKoftik {
		u.quest.SetStage(p, upStageKoftik)
	}
}

func (u *undergroundPass) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || !upLathasIDs[event.NPCID] || u.stage(event.Player) != upStageDefeated {
		return
	}
	u.quest.Complete(event.Player, CompleteOptions{})
}

func (u *undergroundPass) defeatIban(p *game.Player) {
	if u.stage(p) >= upStageDefeated {
		return
	}
	if upHeld(p, upDoll) {
		p81Delete(p, upDoll, 1)
	}
	if !upHeld(p, upStaff) {
		p81Give(p, upStaff, 1)
	}
	p81Give(p, upDeathRune, 15)
	p81Give(p, upFireRune, 30)
	u.quest.SetStage(p, upStageDefeated)
	p.SendMessage("Amongst Iban's remains you find his staff and some runes.")
}

func (u *undergroundPass) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok {
		return
	}
	p := event.Player
	if !event.Handled && event.Action == "open_interface" && event.Target == "Diary of Randas" {
		event.Handled = true
		u.rt.openBook(p, "The Diary of Randas", bookPagesFromSpreads([]BookSpread{
			{{{Text: "Randas' diary describes the"}, {Text: "Underground Pass, the spheres"}, {Text: "of light hidden in its caverns,"}, {Text: "and the dangers below."}}, {}},
		}), nil)
		return
	}
	switch event.StepID {
	case "MlOWGs":
		p81Move(p, upCaveInterior)
	case "MwPfuo", "MdOVEF":
		u.crossBridge(p)
	case "2FlXvw", "bqNjX5":
		// Route-table landings not ported (see header gap).
	case "dKjVQR", "JKl_wP", "6MKgFV":
		if !upHeld(p, upOilyCloth) {
			p81Give(p, upOilyCloth, 1)
		}
	case "5VMTyv":
		if p81FreeSlots(p) >= 7 {
			p81Give(p, upMeatPie, 2)
			p81Give(p, upStew, 1)
			p81Give(p, upBread, 2)
			p81Give(p, upAttackPot, 1)
			p81Give(p, upRestorePot, 1)
			u.setBit(p, upBitSpokenJerro)
		}
	case "togqjv", "Yjq1j1":
		if !upHeld(p, upGauntlets) && !upWearingGauntlets(p) {
			p81Give(p, upGauntlets, 1)
		}
	case "Vj8ttE":
		p81Give(p, upMeatPie, 1)
		p81Give(p, upStew, 1)
		p81Give(p, upBread, 1)
		u.setBit(p, upBitKamenFood)
	case "W5Jrt0":
		if p.Inventory().GetAmount(upCoins) >= 75 {
			p81Delete(p, upCoins, 75)
		}
		p81Give(p, upMeatPie, 1)
		p81Give(p, upStew, 1)
		p81Give(p, upBread, 1)
		u.setBit(p, upBitKamenFood)
	case "lzsRTE", "mQDqE_":
		if !upHeld(p, upDoll) {
			p81Give(p, upDoll, 1)
		}
	case "Ndmv27", "37Ws3c":
		if !upHeld(p, upOldJournal) {
			p81Give(p, upOldJournal, 1)
		}
	case "Y2Bdpv":
		if !upHeld(p, upAshes) {
			p81Give(p, upAshes, 1)
		}
	case "dZ4m5q":
		if !upHeld(p, upOrbIDs[3]) {
			p81Give(p, upOrbIDs[3], 1)
		}
	case "eL5hdF":
		u.defeatIban(p)
	case "CXdupU":
		if !upHeld(p, upDove) {
			p81Give(p, upDove, 1)
		}
	}
}

func (u *undergroundPass) pickUpCat(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	switch {
	case upHeld(p, upWitchCat):
		p.SendMessage("You already have a cat in your inventory. Trying to squeeze another in would just be plain cruel!")
	case p81FreeSlots(p) < 1:
		p.SendMessage("You don't have enough inventory space to hold the cat.")
	case u.stage(p) < upStageNiloof:
		p.SendMessage("You don't have any need to pick the cat up.")
	default:
		p81Give(p, upWitchCat, 1)
	}
	return true
}

func (u *undergroundPass) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	contains := func(id int) bool { return ids[0] == id || ids[1] == id }
	if contains(upOilyCloth) {
		for _, id := range ids {
			if fire, ok := upArrowToFire[id]; ok {
				if p81FreeSlots(p) < 1 && p.Inventory().GetAmount(id) <= 1 {
					p.SendMessage("You don't have space to do that.")
					event.Handled = true
					return
				}
				p81Delete(p, upOilyCloth, 1)
				p81Delete(p, id, 1)
				p81Give(p, fire, 1)
				p.SendMessage("You wrap the damp cloth around the arrow head.")
				event.Handled = true
				return
			}
		}
		return
	}
	if contains(upTinderbox) {
		for _, id := range ids {
			if lit, ok := upFireToLit[id]; ok {
				if p81FreeSlots(p) < 1 && p.Inventory().GetAmount(id) <= 1 {
					return
				}
				p81Delete(p, id, 1)
				p81Give(p, lit, 1)
				p.SendMessage("You light the cloth wrapped arrow head.")
				event.Handled = true
				return
			}
		}
		return
	}
	if !contains(upDoll) {
		return
	}
	for _, smear := range []struct {
		item int
		bit  int
		msg  string
	}{
		{upAshes, upBitAshes, "You smear the ashes onto the doll."},
		{upDove, upBitDove, "You smear the remains of the dove onto the doll."},
		{upShadow, upBitShadow, "You pour the strange liquid over the doll."},
	} {
		if contains(smear.item) && !u.testBit(p, smear.bit) {
			p81Delete(p, smear.item, 1)
			u.setBit(p, smear.bit)
			p.SendMessage(smear.msg)
			event.Handled = true
			return
		}
	}
}

func (u *undergroundPass) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	switch event.ItemID {
	case upHistory:
		u.setBit(p, upBitReadHistory)
		p.SendMessage("The book tells of the four elements that brought Iban back from the dead.")
		event.Handled = true
	case upOldJournal:
		u.setBit(p, upBitReadJournal)
		p.SendMessage("Randas' journal speaks of the Spheres of Light he hid in the caverns.")
		event.Handled = true
	case upSpade:
		here := p.Location()
		if strings.Contains(strings.ToLower(event.Option), "dig") &&
			absInt(here.X-2393) <= 1 && absInt(here.Y-9650) <= 1 {
			event.Handled = true
			u.play(p, upPrefix+"digging-the-loose-mud")
			// Route landing not ported (see header gap).
		}
	}
}

func (u *undergroundPass) swingAcross(p *game.Player) {
	// Without the route table the landing/direction is
	// unknown; fail closed after the rope check.
	if !upHeld(p, upRope) {
		p.SendMessage("You need a rope to swing across the pit.")
		return
	}
	level := min(max(p.Skills().CurrentLevel(game.SkillAgility), 1), 99)
	successes := 1 + (100*(99-level)/98 + 300*(level-1)/98)
	if p81RandInt(256) >= successes {
		p81Delete(p, upRope, 1)
		p.SendMessage("You tie the rope to the rock...")
		p81Move(p, upFallTile)
		return
	}
	u.mu.Lock()
	u.tiedRope[p] = true
	u.mu.Unlock()
	p81Delete(p, upRope, 1)
	u.play(p, upPrefix+"rope-swinging-across")
}

func (u *undergroundPass) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	stage := u.stage(p)
	switch {
	case event.ObjectID == upLooseMud && event.ItemID == upSpade:
		event.Handled = true
		u.play(p, upPrefix+"digging-the-loose-mud")
	case (event.ObjectID == upRopeSwing || event.ObjectID == upRopeSwingRock) && event.ItemID == upRope:
		event.Handled = true
		u.swingAcross(p)
	case event.ObjectID == upFurnace && orbBitOf(event.ItemID) > 0:
		event.Handled = true
		bit := orbBitOf(event.ItemID)
		if u.testBit(p, bit) {
			p.SendMessage("The light of that orb has already faded.")
			return
		}
		p81Delete(p, event.ItemID, 1)
		u.setBit(p, bit)
		p.SendMessage("You throw the glowing orb into the furnace...")
		p.SendMessage("You feel a cold shudder run down your spine as the light of the orb fades.")
	case event.ObjectID == upBloodWell && (upBadgeBit[event.ItemID] > 0 || event.ItemID == upUnicornHorn):
		event.Handled = true
		if event.ItemID == upUnicornHorn {
			p81Delete(p, upUnicornHorn, 1)
			u.setBit(p, upBitThrownHorn)
			p.SendMessage("You throw the unicorn horn into the well.")
		} else {
			p81Delete(p, event.ItemID, 1)
			u.setBit(p, upBadgeBit[event.ItemID])
			p.SendMessage("You throw the coat of arms into the well.")
		}
		p.SendMessage("You hear a howl in the distance as you do.")
		if u.doorUnlocked(p) {
			p.SendMessage("You hear a click from the skull above the door.")
		}
	case event.ObjectID == upBrewBarrel && event.ItemID == upBucket:
		event.Handled = true
		p81Delete(p, upBucket, 1)
		p81Give(p, upDwarfBrew, 1)
		p.SendMessage("You fill a bucket with dwarf brew.")
	case upTombIDs[event.ObjectID] && event.ItemID == upDwarfBrew:
		event.Handled = true
		switch {
		case !u.testBit(p, upBitReadHistory):
			p.SendMessage("You have no reason to do that.")
		case u.testBit(p, upBitPouredBrew):
			p.SendMessage("You have already poured brew over the tomb.")
		default:
			p81Delete(p, upDwarfBrew, 1)
			p81Give(p, upBucket, 1)
			u.setBit(p, upBitPouredBrew)
			p.SendMessage("You pour the brew over the tomb.")
		}
	case upTombIDs[event.ObjectID] && event.ItemID == upTinderbox:
		event.Handled = true
		if !u.testBit(p, upBitPouredBrew) {
			p.SendMessage("It will not light.")
			return
		}
		p.SendMessage("You light the tomb and it bursts into flames.")
		if upHeld(p, upAshes) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You find the ashes of Iban's corpse but you don't have enough room to take them.")
			return
		}
		p81Give(p, upAshes, 1)
		p.SendMessage("You search the remains and find the ashes of Iban's corpse.")
	case event.ObjectID == upWellOfVoyage && event.ItemID == upDoll:
		event.Handled = true
		switch {
		case !u.finishedDoll(p):
			p.SendMessage("The doll is still incomplete.")
		case stage < upStageTemple:
			p.SendMessage("You have no reason to do that yet.")
		default:
			u.play(p, upPrefix+"the-well-of-voyage")
			u.defeatIban(p)
		}
	case upPlankRocks[event.ObjectID] && event.ItemID == upPlank:
		event.Handled = true
		p81Delete(p, upPlank, 1)
		p.SendMessage("You place the plank across the flat rock...")
		p.SendMessage("...and quickly walk over.")
	case upWitchDoors[event.ObjectID] && event.ItemID == upWitchCat:
		event.Handled = true
		if u.testBit(p, upBitDroppedCat) {
			p.SendMessage("The witch is busy playing with her other cat...")
			return
		}
		p81Delete(p, upWitchCat, 1)
		u.setBit(p, upBitDroppedCat)
		u.play(p, upPrefix+"opening-the-witch-s-door-after-finding-the-cat")
	case event.ObjectID == upSmashedCage && event.ItemID == upRailing:
		event.Handled = true
		if stage < upStageSecond {
			return
		}
		if stage >= upStageUnicorn {
			p.SendMessage("The boulder has already fallen.")
			return
		}
		p81Delete(p, upRailing, 1)
		u.quest.SetStage(p, upStageUnicorn)
		p.SendMessage("You use the railing as leverage to dislodge the boulder...")
		p.SendMessage("You hear a loud crash as the boulder reaches the bottom.")
	}
}

func orbBitOf(itemID int) int {
	for i, id := range upOrbIDs {
		if id == itemID {
			return upOrbBits[i]
		}
	}
	return 0
}

func (u *undergroundPass) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	stage := u.stage(p)
	if upKalragIDs[event.NpcID] {
		switch {
		case stage < upStageDoll:
			p.SendMessage("Kalrag slumps to the floor...")
		case !upHeld(p, upDoll):
			p.SendMessage("...poisonous blood flows from the corpse over the soil.")
			p.SendMessage("But it seeps away into the earth. You can't collect it without the doll.")
		case !u.testBit(p, upBitBlood):
			u.setBit(p, upBitBlood)
			p.SendMessage("You smear the doll of Iban in the poisoned blood.")
		}
		return
	}
	if amulet, ok := upAmuletByNPC[event.NpcID]; ok && stage >= upStageDoll && !upHeld(p, amulet) {
		p81Give(p, amulet, 1)
		p.SendMessage("The demon leaves its amulet behind.")
		return
	}
	if badge, ok := upBadgeByNPC[event.NpcID]; ok && !upHeld(p, badge) && !u.quest.IsComplete(p) {
		p81Give(p, badge, 1)
		p.SendMessage("The paladin's badge clatters to the ground and you pick it up.")
	}
}

func (u *undergroundPass) useUnicornDoor(p *game.Player) {
	if !u.doorUnlocked(p) {
		p.SendMessage("The door is locked.")
		return
	}
	if u.stage(p) < upStageMain {
		u.quest.SetStage(p, upStageMain)
		u.setBit(p, upBitKoftikMad)
	}
	u.play(p, upPrefix+"opening-the-door")
}

func (u *undergroundPass) useTempleDoor(p *game.Player) {
	switch {
	case !u.testBit(p, upBitReadHistory):
		p.SendMessage("You have no reason to go in there.")
	case !u.finishedDoll(p):
		p.SendMessage("You should wait until you have the finished doll before going in there.")
	case !upWearingRobes(p):
		p.SendMessage("The door refuses to open. Only followers of Zamorak may enter.")
	default:
		if u.stage(p) < upStageTemple {
			u.quest.SetStage(p, upStageTemple)
		}
		u.play(p, upPrefix+"entering-iban-s-temple")
	}
}

func (u *undergroundPass) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event.Player == nil {
		return
	}
	if upUnicornDoors[event.ObjectID] {
		event.Handled = true
		u.useUnicornDoor(event.Player)
		return
	}
	if upTempleDoors[event.ObjectID] && !u.quest.IsComplete(event.Player) {
		event.Handled = true
		u.useTempleDoor(event.Player)
	}
}

func (u *undergroundPass) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := u.stage(p)
	claim := func() { event.Handled = true }
	switch {
	case event.ObjectID == upCaveEntrance:
		claim()
		if stage == 0 && !u.testBit(p, upBitStarted) {
			p.SendMessage("You must speak to King Lathas before you can enter the Underground Pass.")
			return
		}
		if stage == 0 {
			u.quest.SetStage(p, upStageKoftik)
		}
		u.play(p, upPrefix+"entering-the-cave-entrance")
	case event.ObjectID == upCaveExit:
		claim()
		u.play(p, upPrefix+"exiting-back-out-to-west-ardougne")
		p81Move(p, upCaveSurface)
	case upBridgeLevers[event.ObjectID]:
		claim()
		if stage < upStageBridge {
			u.quest.SetStage(p, upStageBridge)
		}
		u.play(p, upPrefix+"pulling-the-lever-to-lower-the-bridge")
	case upGuideRopes[event.ObjectID]:
		claim()
		litID, lit := upLitArrow(p)
		switch {
		case p.Location().X < 2444:
			p.SendMessage("You can't shoot the bridge from this side.")
		case !upHasBow(p):
			p.SendMessage("You'll need a bow to do that.")
		case !lit:
			p.SendMessage("You don't have anything suitable to fire. You need something that will make the bridge drop.")
		default:
			u.play(p, upPrefix+"firing-arrows-at-the-bridge")
			if upEquipped(p, game.AmmunitionSlot) == litID && p.Equipment() != nil {
				p.Equipment().DeleteNumber(litID, 1)
			} else {
				p81Delete(p, litID, 1)
			}
			u.quest.SetStage(p, upStageBridge)
		}
	case event.ObjectID == 3337: // portcullis lever
		claim()
		u.play(p, upPrefix+"pulling-the-lever-next-to-the-portcullis")
	case event.ObjectID == upWellOfIban:
		claim()
		if u.orbCount(p) == 4 {
			if stage < upStageSecond {
				u.quest.SetStage(p, upStageSecond)
			}
			u.play(p, upPrefix+"climbing-down-the-well")
		} else {
			u.play(p, upPrefix+"trying-to-climb-down-the-well-before-destroying-the-orbs")
		}
	case event.ObjectID == upBloodWell:
		claim()
		u.setBit(p, upBitReadWell)
		p.SendMessage("You search the stone structure and find an old inscription.")
		p.SendMessage("Feed me three crests, and a creature's remains.")
	case upUnicornDoors[event.ObjectID]:
		claim()
		u.useUnicornDoor(p)
	case upOrbObjects[event.ObjectID] != 0:
		claim()
		orb := upOrbObjects[event.ObjectID]
		if upHeld(p, orb) {
			u.play(p, upPrefix+"trying-to-pick-up-duplicate-orbs-of-light")
			return
		}
		p81Give(p, orb, 1)
	case event.ObjectID == upOrbTrapRock:
		claim()
		u.play(p, upPrefix+"flat-rock-beneath-an-orb")
	case event.ObjectID == upAbandoned:
		claim()
		u.play(p, upPrefix+"searching-the-abandoned-equipment")
	case upPlankRocks[event.ObjectID]:
		claim()
		u.play(p, upPrefix+"flat-rock")
	case event.ObjectID == 3352: // dove cage
		claim()
		switch {
		case upHeld(p, upDove) || u.testBit(p, upBitDove):
			p.SendMessage("You search through the bottom of the cage but find nothing.")
		case p81FreeSlots(p) >= 1 && !upWearingGauntlets(p):
			u.rt.startTranscript(p, 8990, upPage, upPrefix+"searching-half-soulless-cages", nil)
		default:
			u.play(p, upPrefix+"searching-the-cage-with-the-dove")
		}
	case event.ObjectID == 3267: // searchable cage
		claim()
		switch {
		case stage < upStageSecond, upHeld(p, upRailing):
			p.SendMessage("You search the cage but find nothing.")
		case p81FreeSlots(p) < 1:
			p.SendMessage("You find a broken piece of railing but you don't have enough room to take it.")
		default:
			p81Give(p, upRailing, 1)
			p.SendMessage("You find a broken piece of railing lying on the floor. You take it.")
		}
	case event.ObjectID == upSmashedCage:
		claim()
		switch {
		case stage < upStageUnicorn:
			p.SendMessage("A huge boulder rests against the broken cage.")
		case upHeld(p, upUnicornHorn):
			p.SendMessage("You search the cage remains but find nothing.")
		case p81FreeSlots(p) < 1:
			p.SendMessage("You find a damaged horn amongst the remains but you don't have enough room to take it.")
		default:
			p81Give(p, upUnicornHorn, 1)
			p.SendMessage("You find a damaged horn amongst the remains. You take it.")
		}
	case event.ObjectID == upCrate:
		claim()
		switch {
		case u.testBit(p, upBitSearched):
			p.SendMessage("You search the crate but find nothing of interest.")
		case p81FreeSlots(p) < 4:
			p.SendMessage("You search the crate and find some food but you don't have enough room to take it.")
		default:
			u.setBit(p, upBitSearched)
			p81Give(p, upSalmon, 2)
			p81Give(p, upMeatPie, 2)
			p.SendMessage("You search the crate and find some food.")
		}
	case upWitchChests[event.ObjectID]:
		claim()
		wantsDoll := !upHeld(p, upDoll)
		wantsBook := !upHeld(p, upHistory)
		need := 0
		if wantsDoll {
			need++
		}
		if wantsBook {
			need++
		}
		switch {
		case !u.testBit(p, upBitDroppedCat):
			p.SendMessage("Inside you hear a witch. She sounds angry.")
		case stage < upStageNiloof:
			p.SendMessage("You have no reason to search the witch's chest.")
		case !wantsDoll && !wantsBook:
			p.SendMessage("You search the chest... but the doll's gone.")
		case p81FreeSlots(p) < need:
			p.SendMessage("You search the chest and find a doll and a book. However, you don't have enough room.")
		default:
			if stage < upStageDoll {
				u.quest.SetStage(p, upStageDoll)
			}
			if wantsDoll {
				p81Give(p, upDoll, 1)
			}
			if wantsBook {
				p81Give(p, upHistory, 1)
			}
			if p81FreeSlots(p) >= 2 {
				p81Give(p, upAttackPot, 1)
				p81Give(p, upRestorePot, 1)
			}
			p.SendMessage("You search the chest and find a doll, a book and some potions.")
		}
	case event.ObjectID == upShadowChest:
		claim()
		all := true
		for _, id := range upAmuletIDs {
			all = all && upHeld(p, id)
		}
		switch {
		case upHeld(p, upShadow):
			p.SendMessage("The three amulets glow red so you place them on the chest. The chest opens but it contains nothing.")
		case !all:
			p.SendMessage("You attempt to open the chest but it's magically sealed.")
		default:
			for _, id := range upAmuletIDs {
				p81Delete(p, id, 1)
			}
			p81Give(p, upShadow, 1)
			p.SendMessage("The three amulets glow red so you place them on the chest.")
			p.SendMessage("The chest opens and inside you find a strange dark liquid.")
		}
	case upWitchDoors[event.ObjectID] || event.ObjectID == upWitchWindow:
		claim()
		switch {
		case u.testBit(p, upBitDroppedCat):
			p.SendMessage("The witch is busy talking to her cat.")
		case stage < upStageNiloof:
			p.SendMessage("Inside you hear a witch. She sounds angry.")
		default:
			p.SendMessage("Inside you hear a witch. It sounds like she's looking for something.")
		}
	case upTombIDs[event.ObjectID]:
		claim()
		p.SendMessage("You try to open the lid of the tomb but it refuses to open.")
		p.SendMessage("You hear a strange noise from below.")
	case event.ObjectID == upFurnace:
		claim()
		p.SendMessage("The furnace glows with a cold, unnatural light.")
	case upPlatforms[event.ObjectID]:
		claim()
		if stage < upStageSecond {
			p.SendMessage("You have no reason to cross there yet.")
			return
		}
		p.SendMessage("You attempt to jump over the gap...")
		if !upRoll(p, game.SkillAgility, 0.9) {
			p.SendMessage("...but you slip and tumble into the darkness.")
			return
		}
		// Footprint landing: one tile beyond the object away
		// from the approach side (route table not ported).
		here, at := p.Location(), event.Location
		dx, dy := signInt(at.X-here.X), signInt(at.Y-here.Y)
		p81Move(p, game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
		p.SendMessage("...you manage to cross safely.")
	case event.ObjectID == upOneWayPipe:
		claim()
		u.play(p, upPrefix+"squeezing-through-the-pipe")
	case event.ObjectID == upPipeBlocked:
		claim()
		p.SendMessage("The other end of the pipe is blocked by a grill.")
	case event.ObjectID == upUnicornPipe:
		claim()
		u.play(p, upPrefix+"crawling-through-the-pipe-into-the-unicorn-room")
	case event.ObjectID == upMazePipe:
		claim()
		p.SendMessage("You crawl through the pipe.")
	case event.ObjectID == upMazePipeBlock:
		claim()
		u.play(p, upPrefix+"attempting-to-use-the-pipe-shortcut")
	case upTunnels[event.ObjectID]:
		claim()
		u.play(p, upPrefix+"passing-through-the-unicorn-room-tunnel")
	case event.ObjectID == upCellGate || event.ObjectID == upShortcutGate:
		claim()
		if event.ObjectID == upShortcutGate && p.Skills().CurrentLevel(game.SkillThieving) < 50 {
			p.SendMessage("You need a Thieving level of 50 to pick this lock.")
		}
		// Route landing not ported (see header gap).
	case event.ObjectID == upRockpile:
		claim()
		u.play(p, upPrefix+"climbing-over-rockslides")
	case event.ObjectID == upMudCave:
		claim()
		u.play(p, upPrefix+"climbing-back-through-the-tunnel")
	case event.ObjectID == upPostIbanCave:
		claim()
	case event.ObjectID == upRopeSwing:
		claim()
		u.swingAcross(p)
	case event.ObjectID == upPileOfRocks && event.Location.X == 2443 && event.Location.Y == 9651:
		claim()
		p81Move(p, upCaveInterior)
	case event.ObjectID == upSwamp:
		claim()
		p.SendMessage("You try to cross the swamp...")
		p.SendMessage("...but you are pulled below.")
	case event.ObjectID == upRockslide:
		claim()
		here, at := p.Location(), event.Location
		dx, dy := signInt(at.X-here.X), signInt(at.Y-here.Y)
		p81Move(p, game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
		p.SendMessage("You climb over the rocks.")
	case upTablets[event.ObjectID]:
		claim()
		p.SendMessage("The writing seems to have been scratched into the rock with bare hands.")
	}
}

func (u *undergroundPass) grantReward(p *game.Player) {
	p.Skills().AddExperiences(game.SkillAgility, 3000)
	p.Skills().AddExperiences(game.SkillAttack, 3000)
	junk := []int{upOilyCloth, upRailing, upUnicornHorn, upDoll, upOldJournal,
		upHistory, upWitchCat, upDwarfBrew, upAshes, upDove, upShadow}
	junk = append(junk, upAmuletIDs...)
	junk = append(junk, upOrbIDs...)
	junk = append(junk, 1488, 1489, 1490)
	for _, id := range junk {
		if amount := p.Inventory().GetAmount(id); amount > 0 {
			p81Delete(p, id, amount)
		}
	}
}

func (u *undergroundPass) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= upStageComplete:
		return []string{
			"<str>I defeated Iban and destroyed the Doll of Iban in the",
			"<str>Well of Voyage. King Lathas will send mages to repair it.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= upStageDefeated:
		return []string{"Iban is destroyed and I have his staff.", "I must report back to <col=800000>King Lathas</col> in East Ardougne."}
	case stage >= upStageTemple:
		return []string{
			"I have confronted Iban in his temple.",
			"I must finish the <col=800000>Doll of Iban</col> and throw it into",
			"the <col=800000>Well of Voyage</col>.",
		}
	case stage >= upStageDoll:
		elements := []struct {
			label string
			bit   int
		}{{"Blood of Kalrag", upBitBlood}, {"Iban's dove", upBitDove},
			{"Iban's ashes", upBitAshes}, {"Iban's shadow", upBitShadow}}
		lines := []string{"The witch's book says the doll needs four elements:"}
		for _, e := range elements {
			if u.testBit(p, e.bit) {
				lines = append(lines, "<str>"+e.label+"</str>")
			} else {
				lines = append(lines, e.label)
			}
		}
		return append(lines, "", "Then I must use it on the Well of Voyage in Iban's temple.")
	case stage >= upStageNiloof:
		return []string{"Niloof told me to find the witch <col=800000>Kardia</col>,", "who lives on the platforms above."}
	case stage >= upStageMain:
		return []string{"I passed into Iban's lair through the double doors.", "I should look for the dwarves to the south."}
	case stage >= upStageUnicorn:
		return []string{"The boulder crushed the unicorn.", "I should pass through the tunnel to the east."}
	case stage >= upStageSecond:
		return []string{"I climbed down the well after destroying the orbs of light.", "Something is watching me; I must go deeper into the caverns."}
	case stage >= upStageBridge:
		return []string{"I crossed the underground bridge with a fire arrow.", "I must work my way deeper into these caverns."}
	case stage >= upStageKoftik:
		if !u.testBit(p, upBitMetKoftik) {
			return []string{
				"King Lathas asked me to meet a tracker named <col=800000>Koftik</col>.",
				"He waits by the <col=800000>cave entrance</col> in far West Ardougne.",
			}
		}
		return []string{
			"I met Koftik at the bridge. The bridge is up, held by ropes.",
			"Koftik found a damp cloth near some charred arrows.",
		}
	case u.testBit(p, upBitStarted):
		return []string{
			"King Lathas asked me to meet a tracker named <col=800000>Koftik</col>.",
			"He waits by the <col=800000>cave entrance</col> in far West Ardougne.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>King Lathas</col>",
		"in <col=800000>East Ardougne</col>.",
		"", "There aren't any requirements for this quest.",
	}
}

func registerUndergroundPass(rt *runtime, api *plugins.Api) *undergroundPass {
	u := &undergroundPass{rt: rt, api: api, tiedRope: map[*game.Player]bool{}}
	api.PersistAttribute(upBitsAttr)
	u.quest = rt.registerQuest(api, QuestDef{
		Key: "underground_pass", Name: upPage,
		VarpID: upVarp, HasVarp: true,
		VarpValue: func(stage int, p *game.Player) int {
			if stage >= upStageComplete {
				return 11
			}
			return stage
		},
		StartedValue: intPtr(upStageKoftik), CompletionValue: intPtr(upStageComplete),
		QuestPoints: 5,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 3000, Label: "Agility"},
			{SkillID: game.SkillAttack, Amount: 3000, Label: "Attack"},
		},
		ScrollItemID: intPtr(upStaff),
		OtherRewards: []string{"The Iban Blast spell", "Klank's gauntlets"},
		BuildJournal: u.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			u.grantReward(p)
		},
	})
	api.OnNpcDialogueVariant(u.selectVariant)
	api.OnNpcDialogueCondition(u.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", u.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", u.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", u.handleAction)
	api.OnItemOnItem(u.handleItemOnItem, nil)
	api.OnItemOnObject(u.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemAction(u.handleItemAction)
	api.OnNpcInteraction("Witch's cat", map[string]plugins.NpcInteractionHandler{
		"Pick-up": u.pickUpCat,
	})
	api.OnObjectInteraction(u.handleObjectInteraction)
	api.OnCustomEvent("door:toggle", u.handleDoorToggle)
	api.OnNpcDeath(u.handleNpcDeath)
	return u
}
