package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Desert Treasure I (DesertTreasureI.Quest.js, 1,533
// lines). Words come from the "Desert Treasure I"
// transcript page; this file supplies variant selection
// (Asgarnia Smith, Terry Balando, the Bedabin bartender,
// Eblis, Rasolo, Malak, Ruantun, the High Priest, the
// troll child/parents, Azzanadra), the start hook, prose
// conditions, etchings/translation hand-ins, Eblis mirror
// materials, garlic powder, the gilded-cross trade, the
// bandit chest, the four diamond bosses and the
// Azzanadra completion.
//
// Stages: 1 started, 2 translation received, 3
// translation delivered, 4 agreed to hunt, 6 learned of
// the bandits, 7 asked about the diamonds, 8 Eblis
// found, 9 materials needed, 10 mirrors made, 11 hunting
// the diamonds, 12 all four diamonds placed, 13 inside
// the pyramid, 15 complete. The stage rides varbit 358
// (varp 440 bits 0-14) so the native column bits 15-31
// (fire/shadow/ice/blood, staff, mirror, ladder, pyramid
// timer) survive stage writes.
//
// Ancient Magicks access is SpellbookLocks' quest gate:
// completion answers quest:is-complete, which the Lunar
// Spellbook Swap lock already reads. The switch points
// upstream Altars.plugin.js owns for this book — the
// Ancient Altar (Venerate) and the Jaldraocht pyramid
// altar (6552, which Go prayer falls through for the
// Magic follow-up) — are wired here with the same lock
// refusal; the Occult/Lunar/Dark altars stay out.
//
// Gaps (upstream, carried): the cold/smoke stat drain,
// the torch burn-out timer and the pyramid's traps are
// not modelled. Go seams absent: MapObjects.clear for
// the thawed ice cave (scenery deregistered instead, so
// clipping may linger), onWalkRoute passage cancel (the
// passage task self-cancels on deviation), and a
// blocked-tile read for Damis' split spot (first spot).

const (
	dtPage      = "Desert Treasure I"
	dtVarp      = 440
	dtVarbit    = 358
	dtStartHook = "quest:desert-treasure-i:start"

	dtStageStarted   = 1
	dtStageTransRecv = 2
	dtStageTransDel  = 3
	dtStageAgreed    = 4
	dtStageBandits   = 6
	dtStageAsked     = 7
	dtStageEblis     = 8
	dtStageMaterials = 9
	dtStageMirrors   = 10
	dtStageHunt      = 11
	dtStagePlaced    = 12
	dtStageEntered   = 13
	dtStageComplete  = 15

	dtVarbitColumnFire   = 387
	dtVarbitColumnShadow = 388
	dtVarbitColumnIce    = 389
	dtVarbitColumnBlood  = 390

	dtTerryNPC     = 3639
	dtBartenderNPC = 687
	dtRasoloNPC    = 679
	dtMalakNPC     = 686
	dtRuantunNPC   = 3461
	dtFatherNPC    = 708
	dtMotherNPC    = 709
	dtDamisNPC     = 682
	dtDamis2NPC    = 683
	dtDessousNPC   = 3459
	dtKamilNPC     = 3458
	dtFareedNPC    = 3456

	dtEtchingsItem    = 4654
	dtTranslationItem = 4655
	dtRingItem        = 4657
	dtSilverPotItem   = 4658
	dtBlessedPotItem  = 4659
	dtBloodPotItem    = 4661
	dtGarlicPotItem   = 4663
	dtCompletePotItem = 4665
	dtSpicedPotItem   = 4667
	dtGarlicItem      = 1550
	dtGarlicPowder    = 4668
	dtSpiceItem       = 2007
	dtPestleItem      = 233
	dtBloodDiamond    = 4670
	dtIceDiamond      = 4671
	dtSmokeDiamond    = 4672
	dtShadowDiamond   = 4673
	dtGildedCross     = 4674
	dtAncientStaff    = 4675
	dtBanditsBrew     = 4627
	dtWarmKeyItem     = 4656
	dtSilverBarItem   = 2355
	dtCoinsItem       = 995
	dtLockpickItem    = 1523
	dtTinderboxItem   = 590
	dtSpikedBootsItem = 3107

	dtBanditChestObject   = 6448
	dtSmokeyWellObject    = 6279
	dtBurntChestObject    = 6420
	dtIceLedgeObject      = 6455
	dtIceLedgeTopObject   = 6456
	dtPyramidLadderObject = 6497 // LADDER_69 entrance
	dtPyramidDoorObject   = 6553
	dtDessousTombObject   = 6437
	dtShadowLadderObject  = 6560
	dtLadderUpObject      = 16683
	dtJaldraochtAltar     = 6552
	dtPyramidEntranceY    = 2899
	dtCompleteStep        = "y8-TJV"
	dtMagicXP             = 20000
	dtPrayAnimation       = 645

	dtMalakMetAttr     = "desert-treasure-i:malak-met"
	dtPotBloodedAttr   = "desert-treasure-i:pot-blooded"
	dtPotGarlicAttr    = "desert-treasure-i:pot-garlic"
	dtPotSpiceAttr     = "desert-treasure-i:pot-spice"
	dtIceSweetAttr     = "desert-treasure-i:ice-sweet"
	dtIceAgreedAttr    = "desert-treasure-i:ice-agreed"
	dtIceTrollsAttr    = "desert-treasure-i:ice-trolls"
	dtIceParentsAttr   = "desert-treasure-i:ice-parents"
	dtTorchesAttr      = "desert-treasure-i:torches"
	dtPlacedAttr       = "desert-treasure-i:placed"
	dtPlacedMaskAttr   = "desert-treasure-i:placed-mask"
	dtDessousKilledAtt = "desert-treasure-i:dessous-killed"
	dtBloodClaimedAttr = "desert-treasure-i:blood-claimed"
	dtKamilKilledAttr  = "desert-treasure-i:kamil-killed"
	dtSmokeKilledAttr  = "desert-treasure-i:smoke-killed"
	dtShadowKilledAttr = "desert-treasure-i:shadow-killed"
)

var (
	dtAsgarniaNPCs   = map[int]bool{12162: true, 12291: true, 12292: true, 684: true}
	dtEblisNPCs      = map[int]bool{688: true, 689: true, 1966: true, 1967: true}
	dtHighPriestNPCs = map[int]bool{4062: true, 4565: true}
	dtTrollChildNPCs = map[int]bool{696: true, 697: true, 1968: true}
	dtAzzanadraNPCs  = map[int]bool{
		730: true, 12305: true, 12306: true, 12307: true, 12308: true, 1973: true,
	}
	dtIceBlockNPCs   = map[int]bool{1969: true, 1970: true}
	dtIceTrollNPCs   = map[int]bool{698: true, 699: true, 700: true, 701: true, 702: true, 703: true, 704: true, 705: true}
	dtSmokeGateObjs  = map[int]bool{6451: true, 6452: true}
	dtIceGateObjs    = map[int]bool{5043: true, 5044: true}
	dtIcePathGateObj = map[int]bool{6461: true, 6462: true}
	dtObeliskObjs    = map[int]bool{6482: true, 6485: true, 6488: true, 6491: true}
	dtTorchObjs      = map[int]bool{6405: true, 6407: true, 6409: true, 6411: true}
	dtTorchOrder     = []int{6405, 6407, 6409, 6411}
	dtBlessedPots    = map[int]bool{
		dtBlessedPotItem: true, dtBloodPotItem: true, dtGarlicPotItem: true,
		dtCompletePotItem: true, dtSpicedPotItem: true,
	}
	dtSweetFoods = map[int]bool{
		1891: true, 1893: true, 1895: true, 1897: true, 1899: true,
		1901: true, 1973: true, 1955: true, 2301: true, 2303: true,
	}
	dtDiamondItems = []int{dtBloodDiamond, dtIceDiamond, dtSmokeDiamond, dtShadowDiamond}
	dtPlacedBits   = map[int]int{
		dtSmokeDiamond: 1, dtShadowDiamond: 2, dtIceDiamond: 4, dtBloodDiamond: 8,
	}
	dtColumnVarbits = map[int]int{
		dtSmokeDiamond: dtVarbitColumnFire, dtShadowDiamond: dtVarbitColumnShadow,
		dtIceDiamond: dtVarbitColumnIce, dtBloodDiamond: dtVarbitColumnBlood,
	}
	dtObeliskDiamond = map[int]int{
		6482: dtBloodDiamond, 6485: dtSmokeDiamond, 6488: dtIceDiamond, 6491: dtShadowDiamond,
	}
	dtEblisSupplies = []struct {
		itemID, quantity int
		label            string
	}{
		{1513, 12, "12 magic logs"},
		{2353, 6, "6 steel bars"},
		{1775, 6, "6 molten glass"},
		{592, 1, "Ashes"},
		{973, 1, "Charcoal"},
		{565, 1, "A blood rune"},
		{526, 1, "Bones"},
	}
	dtPrereqKeys = []string{
		"the_dig_site", "temple_of_ikov", "the_tourist_trap",
		"troll_stronghold", "priest_in_peril", "waterfall_quest",
	}
	// Wiki: 50 Magic, 50 Firemaking, 53 Thieving, 10 Slayer.
	dtRequiredSkills = []struct {
		skill, level int
		label        string
	}{
		{game.SkillMagic, 50, "Magic"},
		{game.SkillFiremaking, 50, "Firemaking"},
		{game.SkillThieving, 53, "Thieving"},
		{game.SkillSlayer, 10, "Slayer"},
	}

	dtShadowLadderSurface = game.Location{X: 2547, Y: 3421, Z: 0}
	dtShadowLadderStand   = game.Location{X: 2547, Y: 3420, Z: 0}
	dtShadowLanding       = game.Location{X: 2688, Y: 5088, Z: 0}
	dtShadowExit          = game.Location{X: 2705, Y: 5088, Z: 0}
	dtSmokeLanding        = game.Location{X: 3248, Y: 9356, Z: 0}
	dtSmokeExit           = game.Location{X: 3253, Y: 9364, Z: 0}
	dtSmokeSurface        = game.Location{X: 3310, Y: 2963, Z: 0}
	dtFareedArena         = game.Location{X: 3310, Y: 9375, Z: 0}
	dtIceLedgeLanding     = game.Location{X: 2840, Y: 3806, Z: 1}
	dtIceLedgeBottom      = game.Location{X: 2840, Y: 3805, Z: 0}
	dtDessousSpawn        = game.Location{X: 3565, Y: 3401, Z: 0}
	dtSmokeRecoveryTile   = game.Location{X: 3307, Y: 9376, Z: 0}
	dtShadowRecoveryTile  = game.Location{X: 2745, Y: 5115, Z: 0}
	dtPyramidLanding      = game.Location{X: 2912, Y: 4953, Z: 3}
	dtPyramidDoorLanding  = game.Location{X: 3234, Y: 9323, Z: 0}

	dtPyramidLadderDown = map[int]struct {
		from game.Location
		to   game.Location
	}{
		6498: {game.Location{X: 2909, Y: 4964, Z: 3}, game.Location{X: 2844, Y: 4964, Z: 2}},
		6499: {game.Location{X: 2846, Y: 4973, Z: 2}, game.Location{X: 2781, Y: 4973, Z: 1}},
		6500: {game.Location{X: 2784, Y: 4941, Z: 1}, game.Location{X: 3231, Y: 9293, Z: 0}},
	}
	dtPyramidLadderUp = map[int]struct {
		from game.Location
		to   game.Location
	}{
		6504: {game.Location{X: 2913, Y: 4953, Z: 3}, game.Location{X: 3232, Y: 2897, Z: 0}},
		6503: {game.Location{X: 2845, Y: 4964, Z: 2}, game.Location{X: 2908, Y: 4964, Z: 3}},
		6502: {game.Location{X: 2782, Y: 4973, Z: 1}, game.Location{X: 2845, Y: 4973, Z: 2}},
		6501: {game.Location{X: 3232, Y: 9293, Z: 0}, game.Location{X: 2783, Y: 4941, Z: 1}},
	}
	// Pyramid entrance leaves: object id -> leaf x, opened id.
	dtPyramidLeaves = map[int]struct{ x, openedID int }{
		6545: {3233, 6546},
		6547: {3232, 6548},
	}
)

type desertTreasure struct {
	rt       *runtime
	api      *plugins.Api
	quest    *Quest
	passages map[*game.Player]*dtPassage
}

type dtPassage struct {
	object           plugins.GameObject
	direction        int
	area             *game.PrivateArea
	started          bool
	opened           *game.GameObject
	previousClipping bool
	task             *game.Task
	cancelled        bool
}

func (q *desertTreasure) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *desertTreasure) attr(p *game.Player, key string) int {
	return p83AttrInt(p, key)
}
func (q *desertTreasure) setAttr(p *game.Player, key string, value int) {
	p.SetAttribute(key, value)
}

func (q *desertTreasure) hasAllSupplies(p *game.Player) bool {
	for _, entry := range dtEblisSupplies {
		if !p83Held(p, entry.itemID, entry.quantity) {
			return false
		}
	}
	return true
}

func (q *desertTreasure) hasAllDiamonds(p *game.Player) bool {
	for _, id := range dtDiamondItems {
		if !p83Held(p, id, 1) {
			return false
		}
	}
	return true
}

func (q *desertTreasure) wearingRing(p *game.Player) bool {
	return ttEquipped(p, game.RingSlot, dtRingItem)
}

func (q *desertTreasure) hasRingAnywhere(p *game.Player) bool {
	return p83Held(p, dtRingItem, 1) || q.wearingRing(p) || p83InBank(p, dtRingItem)
}

func (q *desertTreasure) questComplete(p *game.Player, key string) bool {
	other := q.rt.byKey[key]
	return other != nil && other.IsComplete(p)
}

func (q *desertTreasure) questActive(p *game.Player, key string) bool {
	other := q.rt.byKey[key]
	return other != nil && other.IsStarted(p) && !other.IsComplete(p)
}

func (q *desertTreasure) missingSkills(p *game.Player) []struct {
	skill, level int
	label        string
} {
	var missing []struct {
		skill, level int
		label        string
	}
	for _, req := range dtRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			missing = append(missing, req)
		}
	}
	return missing
}

func (q *desertTreasure) meetsPrerequisites(p *game.Player) bool {
	if len(q.missingSkills(p)) > 0 {
		return false
	}
	for _, key := range dtPrereqKeys {
		// An unregistered prereq does not block (upstream
		// fails open for a quest the server does not have).
		if other := q.rt.byKey[key]; other != nil && !other.IsComplete(p) {
			return false
		}
	}
	return true
}

func (q *desertTreasure) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	strike := func(label string, held bool) string {
		if held {
			return "<str>" + label + "</str>"
		}
		return label
	}
	switch {
	case stage >= dtStageComplete:
		return []string{
			"<str>I freed Azzanadra from the desert pyramid.</str>",
			"<str>I can now use the Ancient Magicks spellbook.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dtStagePlaced:
		return []string{
			"I placed the four diamonds in their obelisks.",
			"I must reach <col=800000>Azzanadra</col> at the heart of the pyramid.",
		}
	case stage >= dtStageHunt:
		return []string{
			"I must recover the four Diamonds of Azzanadra:",
			strike("Blood diamond", p83Held(p, dtBloodDiamond, 1)),
			strike("Ice diamond", p83Held(p, dtIceDiamond, 1)),
			strike("Smoke diamond", p83Held(p, dtSmokeDiamond, 1)),
			strike("Shadow diamond", p83Held(p, dtShadowDiamond, 1)),
		}
	case stage >= dtStageMirrors:
		return []string{
			"I gave Eblis the materials for the scrying glasses.",
			"I should meet him at the mirrors in the desert <col=800000>east of the Bandit Camp</col>.",
		}
	case stage >= dtStageMaterials:
		lines := []string{"Eblis needs materials to make scrying mirrors:"}
		for _, entry := range dtEblisSupplies {
			lines = append(lines, strike(entry.label, p83Held(p, entry.itemID, entry.quantity)))
		}
		return lines
	case stage >= dtStageEblis:
		return []string{"I found Eblis in the Bandit Camp.", "I should ask him how to locate Azzanadra's diamonds."}
	case stage >= dtStageBandits:
		return []string{"The translation points to the Bandit Camp.", "I should buy a <col=800000>Bandit's brew</col> and question the bartender."}
	case stage >= dtStageAgreed:
		return []string{"Asgarnia Smith and I agreed to hunt the treasure together.", "I should head to the <col=800000>Bandit Camp</col> south of the Bedabin Camp."}
	case stage >= dtStageTransDel:
		return []string{"I showed Asgarnia Smith the translation.", "I should speak to him again about the treasure."}
	case stage >= dtStageTransRecv:
		return []string{"Terry Balando translated the desert etchings.", "I should show the translation to the <col=800000>Asgarnia Smith</col>."}
	case stage >= dtStageStarted:
		return []string{"The Asgarnia Smith found ancient etchings in the desert.", "I should take them to <col=800000>Terry Balando</col> at the Dig Site."}
	default:
		return []string{"I can start this quest by talking to <col=800000>Asgarnia Smith</col> at the <col=800000>Bedabin Camp</col>."}
	}
}

// --- Variant selection ---

func (q *desertTreasure) asgarniaVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "after-desert-treasure-i"
	case stage >= dtStagePlaced:
		return "the-ancient-pyramid-after-replacing-the-diamonds-before-going-inside-asgarnia-smith"
	case stage >= dtStageEblis:
		if q.hasAllDiamonds(p) {
			return "the-ancient-pyramid-talking-to-asgarnia-with-all-the-diamonds"
		}
		return "enchanting-the-mirrors-talking-to-asgarnia-after-learning-about-the-diamonds-of-azzanadra"
	case stage >= dtStageAgreed:
		return "enchanting-the-mirrors-talking-to-asgarnia-after-agreeing-to-hunt-for-treasure"
	case stage == dtStageTransDel:
		return "enchanting-the-mirrors-talking-to-asgarnia-after-delivering-the-translation"
	case stage == dtStageTransRecv:
		return "enchanting-the-mirrors-talking-to-asgarnia-after-receiving-the-translation"
	case stage >= dtStageStarted:
		return "enchanting-the-mirrors-talking-to-asgarnia-after-starting-the-quest"
	case q.meetsPrerequisites(p):
		return "enchanting-the-mirrors-talking-to-asgarnia-with-the-required-quests"
	default:
		return "enchanting-the-mirrors-talking-to-asgarnia-without-the-required-quests"
	}
}

// terryVariant: Terry is The Dig Site's expert until it
// is finished; DT only needs him once its etchings chain
// has started. DigSite's selector yields conversely.
func (q *desertTreasure) terryVariant(p *game.Player) string {
	stage := q.stage(p)
	if stage < dtStageStarted || stage >= dtStageComplete ||
		q.questActive(p, "the_dig_site") {
		return ""
	}
	switch stage {
	case dtStageStarted:
		if p83Held(p, dtEtchingsItem, 1) {
			return "enchanting-the-mirrors-talking-to-terry"
		}
		return "enchanting-the-mirrors-talking-to-terry-after-delivering-the-etchings"
	case dtStageTransRecv:
		if p83Held(p, dtTranslationItem, 1) {
			return "enchanting-the-mirrors-talking-to-terry-after-receiving-the-translation"
		}
		return "enchanting-the-mirrors-talking-to-terry-after-losing-the-translation"
	default:
		return "enchanting-the-mirrors-talking-to-terry-after-delivering-his-translation"
	}
}

func (q *desertTreasure) bartenderVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "after-completing-desert-treasure-i"
	case stage < dtStageAgreed:
		return ""
	case stage <= dtStageBandits:
		if p83Held(p, dtBanditsBrew, 1) {
			if stage < dtStageBandits {
				q.quest.SetStage(p, dtStageBandits)
			}
			return "enchanting-the-mirrors-talking-to-the-bartender-after-buying-a-drink"
		}
		return "enchanting-the-mirrors-talking-to-the-bartender"
	case stage <= dtStageMirrors:
		return "enchanting-the-mirrors-talking-to-the-bartender-after-asking-about-the-diamonds-and-before-talking-to-eblis"
	default:
		return "enchanting-the-mirrors-talking-to-the-bartender-after-buying-a-drink"
	}
}

func (q *desertTreasure) eblisVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "post-quest-eblis"
	case stage >= dtStagePlaced:
		return "the-ancient-pyramid-after-replacing-the-diamonds-before-going-inside-eblis"
	case stage >= dtStageHunt:
		if q.hasAllDiamonds(p) {
			return "the-ancient-pyramid-talking-to-eblis-with-four-diamonds"
		}
		owned := 0
		for _, id := range dtDiamondItems {
			if p83Held(p, id, 1) {
				owned++
			}
		}
		switch owned {
		case 1:
			return "the-ancient-pyramid-talking-to-eblis-with-one-diamond"
		case 2:
			return "the-ancient-pyramid-talking-to-eblis-with-two-diamonds"
		case 3:
			return "the-ancient-pyramid-talking-to-eblis-with-three-diamonds"
		}
		return "enchanting-the-mirrors-talking-to-eblis-again-after-giving-all-ingredients"
	case stage == dtStageMirrors:
		q.quest.SetStage(p, dtStageHunt)
		return "enchanting-the-mirrors-talking-to-eblis-at-the-mirrors"
	case stage == dtStageMaterials:
		if q.hasAllSupplies(p) {
			for _, entry := range dtEblisSupplies {
				p.Inventory().DeleteNumber(entry.itemID, entry.quantity)
			}
			q.quest.SetStage(p, dtStageMirrors)
			return "enchanting-the-mirrors-talking-to-eblis-after-giving-all-ingredients"
		}
		return "enchanting-the-mirrors-talking-to-eblis-after-agreeing-to-get-ingredients"
	case stage == dtStageAsked:
		q.quest.SetStage(p, dtStageEblis)
		return "enchanting-the-mirrors-talking-to-eblis-after-asking-the-bartender-about-the-diamonds"
	case stage == dtStageEblis:
		return "enchanting-the-mirrors-talking-to-eblis-after-asking-the-bartender-about-the-diamonds"
	case stage >= dtStageBandits:
		return "enchanting-the-mirrors-talking-to-eblis-before-asking-the-bartender-about-the-diamonds"
	}
	return ""
}

func (q *desertTreasure) rasoloVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "standard-dialogue-after-desert-treasure-i"
	case stage < dtStageHunt:
		return ""
	case p83Held(p, dtShadowDiamond, 1):
		return "shadow-diamond-talking-to-rasolo-again"
	case stage < dtStagePlaced && p83Held(p, dtGildedCross, 1):
		p.Inventory().DeleteNumber(dtGildedCross, 1)
		if !p83Held(p, dtRingItem, 1) {
			p.Inventory().Adds(dtRingItem, 1)
		}
		p.SendMessage("Rasolo trades you the Ring of Visibility.")
		return "shadow-diamond-returning-to-rasolo"
	case p83Held(p, dtRingItem, 1) || q.wearingRing(p):
		return "shadow-diamond-talking-to-rasolo-again"
	default:
		return "shadow-diamond-talking-to-rasolo"
	}
}

func (q *desertTreasure) malakVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "standard-dialogue-after-desert-treasure-i"
	case stage < dtStageHunt:
		return ""
	case p83Held(p, dtBloodDiamond, 1):
		return "blood-diamond-talking-to-malak-after-obtaining-the-blood-diamond"
	case q.attr(p, dtDessousKilledAtt) != 0:
		if !p83Held(p, dtBloodDiamond, 1) {
			p.Inventory().Adds(dtBloodDiamond, 1)
			if p83Held(p, dtBloodDiamond, 1) {
				p.SendMessage("Malak hands you the Diamond of Blood.")
			}
		}
		if q.attr(p, dtBloodClaimedAttr) == 0 && p83Held(p, dtBloodDiamond, 1) {
			q.setAttr(p, dtBloodClaimedAttr, 1)
			return "blood-diamond-talking-to-malak-after-defeating-dessous"
		}
		if q.attr(p, dtBloodClaimedAttr) != 0 {
			return "blood-diamond-talking-to-malak-after-losing-the-blood-diamond"
		}
		return "blood-diamond-talking-to-malak-after-defeating-dessous"
	case p83Held(p, dtBlessedPotItem, 1) && q.attr(p, dtPotBloodedAttr) == 0:
		p.Inventory().DeleteNumber(dtBlessedPotItem, 1)
		p.Inventory().Adds(dtBloodPotItem, 1)
		q.setAttr(p, dtPotBloodedAttr, 1)
		p.SendMessage("Malak cuts you and pours some of your blood into the pot.")
		return "blood-diamond-talking-to-malak-with-the-blessed-pot"
	case q.attr(p, dtMalakMetAttr) != 0:
		return "blood-diamond-talking-to-malak-after-agreeing-to-kill-dessous"
	default:
		q.setAttr(p, dtMalakMetAttr, 1)
		return "blood-diamond-talking-to-malak"
	}
}

func (q *desertTreasure) resetPotAttrs(p *game.Player) {
	q.setAttr(p, dtPotBloodedAttr, 0)
	q.setAttr(p, dtPotGarlicAttr, 0)
	q.setAttr(p, dtPotSpiceAttr, 0)
}

func (q *desertTreasure) highPriestVariant(p *game.Player) string {
	stage := q.stage(p)
	if stage >= dtStageComplete || stage < dtStageHunt ||
		q.questActive(p, "holy_grail") {
		return ""
	}
	if devious := q.rt.byKey["devious_minds"]; devious != nil {
		if s := devious.GetStage(p); s >= 6 && s < 9 {
			return ""
		}
	}
	if p83Held(p, dtSilverPotItem, 1) {
		p.Inventory().DeleteNumber(dtSilverPotItem, 1)
		if !p83Held(p, dtBlessedPotItem, 1) {
			p.Inventory().Adds(dtBlessedPotItem, 1)
		}
		q.resetPotAttrs(p)
		p.SendMessage("The High Priest blesses your silver pot.")
		return "blood-diamond-talking-to-the-high-priest-with-a-silver-pot-of-your-own-blood"
	}
	return "blood-diamond-talking-to-the-high-priest"
}

func (q *desertTreasure) trollChildVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "standard-dialogue-after-desert-treasure-i"
	case stage < dtStageHunt:
		return ""
	case p83Held(p, dtIceDiamond, 1):
		return "ice-diamond-talking-to-the-troll-child-after-receiving-the-ice-diamond"
	case q.attr(p, dtIceParentsAttr) != 0:
		p.Inventory().Adds(dtIceDiamond, 1)
		p.SendMessage("The troll child gives you another Diamond of Ice.")
		return "ice-diamond-talking-to-the-troll-child-after-losing-the-ice-diamond"
	case q.attr(p, dtIceAgreedAttr) != 0:
		return "ice-diamond-talking-to-the-troll-child-after-agreeing-to-help"
	case q.attr(p, dtIceSweetAttr) != 0:
		return "ice-diamond-talking-to-the-troll-child-after-giving-them-sweet-food"
	default:
		return "ice-diamond-talking-to-the-troll-child"
	}
}

func (q *desertTreasure) trollParentVariant(p *game.Player) string {
	stage := q.stage(p)
	switch {
	case stage >= dtStageComplete:
		return "standard-dialogue-after-desert-treasure-i"
	case stage < dtStageHunt || q.attr(p, dtIceParentsAttr) == 0:
		return ""
	}
	if !p83Held(p, dtIceDiamond, 1) {
		p.Inventory().Adds(dtIceDiamond, 1)
		p.SendMessage("The troll parents give you the Diamond of Ice.")
	}
	return "ice-diamond-talking-to-the-troll-parents-after-freeing-them"
}

func (q *desertTreasure) ruantunVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := q.stage(p)
	if stage >= dtStageComplete {
		return plugins.DialogueVariantOnPage("Ruantun", "")
	}
	if stage < dtStageHunt {
		return nil
	}
	hasPot := p83Held(p, dtSilverPotItem, 1)
	for id := range dtBlessedPots {
		if p83Held(p, id, 1) {
			hasPot = true
		}
	}
	if !hasPot && p83Held(p, dtSilverBarItem, 1) {
		p.Inventory().DeleteNumber(dtSilverBarItem, 1)
		p.Inventory().Adds(dtSilverPotItem, 1)
		q.resetPotAttrs(p)
		p.SendMessage("Ruantun crafts you a silver pot.")
	}
	return plugins.DialogueVariant("blood-diamond-talking-to-ruantun")
}

func (q *desertTreasure) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	var name string
	switch {
	case dtAsgarniaNPCs[ctx.NpcID]:
		name = q.asgarniaVariant(p)
	case ctx.NpcID == dtTerryNPC:
		name = q.terryVariant(p)
	case ctx.NpcID == dtBartenderNPC:
		name = q.bartenderVariant(p)
	case dtEblisNPCs[ctx.NpcID]:
		name = q.eblisVariant(p)
	case ctx.NpcID == dtRasoloNPC:
		name = q.rasoloVariant(p)
	case ctx.NpcID == dtMalakNPC:
		name = q.malakVariant(p)
	case ctx.NpcID == dtRuantunNPC:
		return q.ruantunVariant(p)
	case dtHighPriestNPCs[ctx.NpcID]:
		name = q.highPriestVariant(p)
	case dtTrollChildNPCs[ctx.NpcID]:
		name = q.trollChildVariant(p)
	case ctx.NpcID == dtFatherNPC || ctx.NpcID == dtMotherNPC:
		name = q.trollParentVariant(p)
	case dtAzzanadraNPCs[ctx.NpcID]:
		if q.stage(p) >= dtStagePlaced {
			name = "the-ancient-pyramid-talking-to-azzanadra"
		}
	default:
		return nil
	}
	if name == "" {
		return nil
	}
	return plugins.DialogueVariant(name)
}

// --- Conditions, choices, hooks, actions ---

func (q *desertTreasure) dialogueNPC(npcID int) bool {
	return dtAsgarniaNPCs[npcID] || npcID == dtTerryNPC ||
		npcID == dtBartenderNPC || dtEblisNPCs[npcID] ||
		npcID == dtRasoloNPC || npcID == dtMalakNPC ||
		npcID == dtRuantunNPC || dtHighPriestNPCs[npcID] ||
		dtTrollChildNPCs[npcID] || npcID == dtFatherNPC ||
		npcID == dtMotherNPC || dtAzzanadraNPCs[npcID]
}

func (q *desertTreasure) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !q.dialogueNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "without the required skill levels"):
		return answer(!q.meetsPrerequisites(p))
	case strings.Contains(value, "650 coins"):
		if strings.Contains(value, "doesn't") {
			return answer(!p83Held(p, dtCoinsItem, 650))
		}
		return answer(p83Held(p, dtCoinsItem, 650))
	case strings.Contains(value, "without all standing torches lit"):
		return answer(q.attr(p, dtTorchesAttr)&0xf != 0xf)
	case strings.Contains(value, "with all standing torches lit"):
		return answer(q.attr(p, dtTorchesAttr)&0xf == 0xf)
	case strings.Contains(value, "without the warm key"):
		return answer(!p83Held(p, dtWarmKeyItem, 1))
	case strings.Contains(value, "with the warm key"):
		return answer(p83Held(p, dtWarmKeyItem, 1))
	case strings.Contains(value, "doesn't have the etchings"),
		strings.Contains(value, "lost the etchings"):
		return answer(!p83Held(p, dtEtchingsItem, 1))
	case strings.Contains(value, "etchings"):
		return answer(p83Held(p, dtEtchingsItem, 1))
	case strings.Contains(value, "doesn't have the translation"),
		strings.Contains(value, "lost the translation"):
		return answer(!p83Held(p, dtTranslationItem, 1))
	case strings.Contains(value, "translation"):
		return answer(p83Held(p, dtTranslationItem, 1))
	case strings.Contains(value, "has a silver bar"):
		return answer(p83Held(p, dtSilverBarItem, 1))
	case strings.Contains(value, "doesn't have a silver bar"):
		return answer(!p83Held(p, dtSilverBarItem, 1))
	case strings.Contains(value, "ring of visibility") &&
		strings.Contains(value, "inventory or bank"):
		hasRing := q.hasRingAnywhere(p)
		if strings.Contains(value, "does not have") {
			full := p.Inventory().IsFull()
			if strings.Contains(value, "inventory is full") {
				return answer(!hasRing && full)
			}
			return answer(!hasRing && !full)
		}
		return answer(hasRing)
	case strings.Contains(value, "lost the ring"):
		return answer(!q.hasRingAnywhere(p))
	case strings.Contains(value, "ring of charos"):
		return answer(false)
	case strings.Contains(value, "blood moon rises"):
		return answer(strings.Contains(value, "not completed"))
	case strings.Contains(value, "vampyre slayer"):
		if strings.Contains(value, "not completed") {
			return answer(!q.questComplete(p, "vampyre_slayer"))
		}
		return answer(q.questComplete(p, "vampyre_slayer"))
	case strings.Contains(value, "full inventory"):
		return answer(p.Inventory().IsFull())
	}
	return nil
}

var (
	dtHelpHimRe  = regexp.MustCompile(`(?i)help him`)
	dtGetThoseRe = regexp.MustCompile(`(?i)will go get those`)
	dtDiamondsRe = regexp.MustCompile(`(?i)four diamonds`)
	dtYesRe      = regexp.MustCompile(`(?i)^yes`)
	dtEtchingsRe = regexp.MustCompile(`(?i)has the etchings`)
)

func (q *desertTreasure) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case dtAsgarniaNPCs[event.NPCID]:
		if q.stage(p) == dtStageTransDel && dtHelpHimRe.MatchString(event.Option) {
			q.quest.SetStage(p, dtStageAgreed)
		}
	case dtEblisNPCs[event.NPCID]:
		if dtGetThoseRe.MatchString(event.Option) && q.stage(p) == dtStageEblis {
			q.quest.SetStage(p, dtStageMaterials)
		}
	case event.NPCID == dtBartenderNPC:
		if dtDiamondsRe.MatchString(event.Option) && q.stage(p) == dtStageBandits {
			q.quest.SetStage(p, dtStageAsked)
		}
	case dtTrollChildNPCs[event.NPCID]:
		if dtYesRe.MatchString(event.Option) &&
			q.attr(p, dtIceSweetAttr) != 0 && q.stage(p) >= dtStageHunt {
			q.setAttr(p, dtIceAgreedAttr, 1)
		}
	}
}

func (q *desertTreasure) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !dtAsgarniaNPCs[event.NPCID] || event.Hook != dtStartHook {
		return
	}
	p := event.Player
	if q.stage(p) < dtStageStarted {
		if !q.meetsPrerequisites(p) {
			for _, req := range q.missingSkills(p) {
				p.SendMessage("You need a " + req.label +
					" level of at least " + itoa(req.level) + " to start this quest.")
			}
			return
		}
		q.quest.SetStage(p, dtStageStarted)
	}
}

// handleConditionChosen runs the hand-in a chosen
// transcript condition represents (Terry's etchings).
func (q *desertTreasure) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == dtTerryNPC && dtEtchingsRe.MatchString(event.Text) {
		event.Player.Inventory().DeleteNumber(dtEtchingsItem, 1)
	}
}

func (q *desertTreasure) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "aHOat3":
		if p83Held(p, dtCompletePotItem, 1) {
			p.Inventory().DeleteNumber(dtCompletePotItem, 1)
		}
		q.spawnDessous(p)
		event.Handled = true
	case "7b8J8F":
		p.SendMessage("There is nothing in the pot to pour onto the grave.")
		event.Handled = true
	case "cuuk36":
		q.reclaimSmokeDiamond(p)
		event.Handled = true
	case "QDAL6X":
		if !p83Held(p, dtSmokeDiamond, 1) {
			p.Inventory().Adds(dtSmokeDiamond, 1)
			p.SendMessage("You take the Diamond of Smoke from the ashes of the warrior.")
		}
		event.Handled = true
	case "RdQo2r":
		if event.NPCID != dtRasoloNPC {
			return
		}
		if !q.hasRingAnywhere(p) && !p.Inventory().IsFull() {
			p.Inventory().Adds(dtRingItem, 1)
			p.SendMessage("Rasolo gives you another Ring of Visibility.")
		}
		event.Handled = true
	case "n513zs", "PoD0Nh":
		if !p83Held(p, dtEtchingsItem, 1) {
			p.Inventory().Adds(dtEtchingsItem, 1)
		}
		event.Handled = true
	case "4k_Mh4", "sAesSI":
		if !p83Held(p, dtTranslationItem, 1) {
			p.Inventory().Adds(dtTranslationItem, 1)
		}
		if q.stage(p) < dtStageTransRecv {
			q.quest.SetStage(p, dtStageTransRecv)
		}
		event.Handled = true
	case "SV5eWc", "PGjjqb":
		if event.StepID == "PGjjqb" {
			p.SendMessage("You read the translation: 'The great Mahjarrat Azzanadra lies bound within the pyramid...'")
		}
		if p83Held(p, dtTranslationItem, 1) {
			p.Inventory().DeleteNumber(dtTranslationItem, 1)
		}
		if q.stage(p) < dtStageTransDel {
			q.quest.SetStage(p, dtStageTransDel)
		}
		event.Handled = true
	case "sRlaoo":
		if !p83Held(p, dtBanditsBrew, 1) {
			p.Inventory().Adds(dtBanditsBrew, 1)
		}
		if q.stage(p) < dtStageBandits {
			q.quest.SetStage(p, dtStageBandits)
		}
		event.Handled = true
	case "vIMkMd":
		p.Inventory().DeleteNumber(dtCoinsItem, 650)
		event.Handled = true
	case dtCompleteStep:
		if dtAzzanadraNPCs[event.NPCID] && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
	}
}

// --- Item hand-ins ---

func (q *desertTreasure) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case dtEblisNPCs[event.NpcID] && q.stage(p) >= dtStageMaterials:
		isSupply := false
		for _, entry := range dtEblisSupplies {
			if entry.itemID == event.ItemID {
				isSupply = true
			}
		}
		if !isSupply {
			return
		}
		event.Handled = true
		if q.stage(p) == dtStageMaterials && q.hasAllSupplies(p) {
			for _, entry := range dtEblisSupplies {
				p.Inventory().DeleteNumber(entry.itemID, entry.quantity)
			}
			q.quest.SetStage(p, dtStageMirrors)
			p.SendMessage("Eblis accepts the ingredients and begins enchanting the scrying glasses.")
		} else {
			var missing []string
			for _, entry := range dtEblisSupplies {
				if !p83Held(p, entry.itemID, entry.quantity) {
					missing = append(missing, entry.label)
				}
			}
			p.SendMessage("Eblis still needs: " + strings.Join(missing, ", ") + ".")
		}
	case dtTrollChildNPCs[event.NpcID] && q.stage(p) >= dtStageHunt &&
		dtSweetFoods[event.ItemID]:
		p.Inventory().DeleteNumber(event.ItemID, 1)
		q.setAttr(p, dtIceSweetAttr, 1)
		p.SendMessage("You give the troll child some sweet food. He stops crying.")
		event.Handled = true
	case event.NpcID == dtRuantunNPC && event.ItemID == dtSilverBarItem &&
		q.stage(p) >= dtStageHunt && !p83Held(p, dtSilverPotItem, 1) &&
		!q.holdsBlessedPot(p):
		p.Inventory().DeleteNumber(dtSilverBarItem, 1)
		p.Inventory().Adds(dtSilverPotItem, 1)
		q.resetPotAttrs(p)
		p.SendMessage("Ruantun crafts you a silver pot.")
		event.Handled = true
	case dtHighPriestNPCs[event.NpcID] && event.ItemID == dtSilverPotItem &&
		q.stage(p) >= dtStageHunt:
		p.Inventory().DeleteNumber(dtSilverPotItem, 1)
		if !p83Held(p, dtBlessedPotItem, 1) {
			p.Inventory().Adds(dtBlessedPotItem, 1)
		}
		q.resetPotAttrs(p)
		p.SendMessage("The High Priest blesses your silver pot.")
		event.Handled = true
	case event.NpcID == dtMalakNPC && event.ItemID == dtBlessedPotItem &&
		q.stage(p) >= dtStageHunt && q.attr(p, dtPotBloodedAttr) == 0:
		p.Inventory().DeleteNumber(dtBlessedPotItem, 1)
		p.Inventory().Adds(dtBloodPotItem, 1)
		q.setAttr(p, dtPotBloodedAttr, 1)
		p.SendMessage("Malak cuts you and pours some of your blood into the pot.")
		event.Handled = true
	}
}

func (q *desertTreasure) holdsBlessedPot(p *game.Player) bool {
	for id := range dtBlessedPots {
		if p83Held(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *desertTreasure) placedMask(p *game.Player) int {
	// Older saves recorded only a count; preserve it
	// without inventing column identities.
	if q.attr(p, dtPlacedAttr) >= 4 || q.stage(p) >= dtStagePlaced {
		return 0xf
	}
	return q.attr(p, dtPlacedMaskAttr)
}

func (q *desertTreasure) worldNPCs() []*game.NPC {
	if q.rt.npcsFunc == nil {
		return nil
	}
	return q.rt.npcsFunc()
}

func (q *desertTreasure) spawnPrivate(p *game.Player, id int, tile game.Location) *game.NPC {
	npc := q.api.SpawnNpc(id, tile, p)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
	return npc
}

func (q *desertTreasure) spawnDessous(p *game.Player) {
	p.SendMessage("You pour the blood from the pot onto the tomb. Dessous rises from his grave!")
	alive := false
	for _, npc := range q.worldNPCs() {
		if npc == nil || npc.ID != dtDessousNPC {
			continue
		}
		loc := npc.Location()
		if absInt(loc.X-dtDessousSpawn.X) <= 10 && absInt(loc.Y-dtDessousSpawn.Y) <= 10 {
			alive = true
		}
	}
	if !alive {
		q.spawnPrivate(p, dtDessousNPC, dtDessousSpawn)
	}
}

func (q *desertTreasure) ensureGroundItem(p *game.Player, itemID int, tile game.Location) {
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, itemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		itemID, 1, nil, false, -1, false, nil))
}

// A lost smoke diamond reappears in Fareed's chamber; a
// lost shadow diamond on the Damis room floor.
func (q *desertTreasure) reclaimSmokeDiamond(p *game.Player) {
	if q.attr(p, dtSmokeKilledAttr) == 0 || p83Held(p, dtSmokeDiamond, 1) {
		return
	}
	q.ensureGroundItem(p, dtSmokeDiamond, dtSmokeRecoveryTile)
}

func (q *desertTreasure) reclaimShadowDiamond(p *game.Player) {
	if q.attr(p, dtShadowKilledAttr) == 0 || p83Held(p, dtShadowDiamond, 1) {
		return
	}
	q.ensureGroundItem(p, dtShadowDiamond, dtShadowRecoveryTile)
}

func (q *desertTreasure) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case dtTorchObjs[event.ObjectID] && event.ItemID == dtTinderboxItem:
		event.Handled = true
		if q.stage(p) < dtStageHunt {
			return
		}
		bit := 0
		for i, id := range dtTorchOrder {
			if id == event.ObjectID {
				bit = 1 << i
			}
		}
		mask := q.attr(p, dtTorchesAttr) | bit
		q.setAttr(p, dtTorchesAttr, mask)
		p.SendMessage("You light the torch.")
		if mask&0xf == 0xf {
			p.SendMessage("The path is lit, now claim the key...")
		}
	case dtObeliskObjs[event.ObjectID] && dtPlacedBits[event.ItemID] != 0:
		event.Handled = true
		if q.stage(p) < dtStageHunt {
			p.SendMessage("The pillar seems to repel the diamond.")
			return
		}
		bit := dtPlacedBits[event.ItemID]
		if dtObeliskDiamond[event.ObjectID] != event.ItemID {
			p.SendMessage("The diamond does not fit this pillar.")
			return
		}
		mask := q.placedMask(p)
		if mask&bit != 0 {
			p.SendMessage("There is already a diamond in this pillar.")
			return
		}
		p.Inventory().DeleteNumber(event.ItemID, 1)
		placed := min(4, q.attr(p, dtPlacedAttr)+1)
		q.setAttr(p, dtPlacedAttr, placed)
		q.setAttr(p, dtPlacedMaskAttr, mask|bit)
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(dtColumnVarbits[event.ItemID], 1)
		}
		p.SendMessage("The diamond is absorbed into the pillar...")
		if placed >= 4 {
			if q.stage(p) < dtStagePlaced {
				q.quest.SetStage(p, dtStagePlaced)
			}
			p.SendMessage("The force preventing access to the Pyramid has now vanished.")
		}
	case event.ObjectID == dtDessousTombObject && dtBlessedPots[event.ItemID]:
		event.Handled = true
		if q.stage(p) < dtStageHunt {
			return
		}
		if event.ItemID != dtCompletePotItem {
			p.SendMessage("There is nothing in the pot to pour onto the grave.")
			return
		}
		p.Inventory().DeleteNumber(dtCompletePotItem, 1)
		q.spawnDessous(p)
	case dtSmokeGateObjs[event.ObjectID] && event.ItemID == dtWarmKeyItem:
		event.Handled = true
		if q.stage(p) < dtStageHunt {
			return
		}
		p.SendMessage("You unlock the gate and enter the room.")
		p83MoveTo(p, game.Location{X: dtFareedArena.X, Y: dtFareedArena.Y + 2, Z: dtFareedArena.Z})
		q.reclaimSmokeDiamond(p)
	}
}

func (q *desertTreasure) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if ids[dtGarlicItem] && ids[dtPestleItem] {
		p.Inventory().DeleteNumber(dtGarlicItem, 1)
		p.Inventory().Adds(dtGarlicPowder, 1)
		p.SendMessage("You grind the garlic into a fine powder.")
		event.Handled = true
		return
	}
	if !dtBlessedPots[event.UsedItemID] && !dtBlessedPots[event.UsedWithItemID] {
		return
	}
	swap := func(from, to int) {
		p.Inventory().DeleteNumber(from, 1)
		p.Inventory().Adds(to, 1)
	}
	switch {
	case ids[dtGarlicPowder]:
		switch {
		case p83Held(p, dtBloodPotItem, 1):
			swap(dtBloodPotItem, dtGarlicPotItem)
		case p83Held(p, dtSpicedPotItem, 1):
			swap(dtSpicedPotItem, dtCompletePotItem)
		default:
			return
		}
		p.Inventory().DeleteNumber(dtGarlicPowder, 1)
		q.setAttr(p, dtPotGarlicAttr, 1)
		p.SendMessage("You add some crushed garlic to the pot.")
		event.Handled = true
	case ids[dtSpiceItem]:
		switch {
		case p83Held(p, dtGarlicPotItem, 1):
			swap(dtGarlicPotItem, dtCompletePotItem)
		case p83Held(p, dtBloodPotItem, 1):
			swap(dtBloodPotItem, dtSpicedPotItem)
		default:
			return
		}
		p.Inventory().DeleteNumber(dtSpiceItem, 1)
		q.setAttr(p, dtPotSpiceAttr, 1)
		p.SendMessage("You add some spices to the pot.")
		event.Handled = true
	}
}

// --- Objects ---

func (q *desertTreasure) climbSmokeyWell(p *game.Player) bool {
	if q.stage(p) < dtStageHunt {
		p.SendMessage("You can see a lot of foul looking smoke at the bottom of this well.")
		p.SendMessage("I don't think breathing it in directly would be very good for my health.")
		return false
	}
	p83MoveTo(p, dtSmokeLanding)
	return true
}

func (q *desertTreasure) openBurntChest(p *game.Player) bool {
	if q.stage(p) < dtStageHunt {
		return false
	}
	if q.attr(p, dtTorchesAttr)&0xf != 0xf {
		p.SendMessage("There seems to be no way to open this chest. The torches must all be lit.")
		return true
	}
	if p83Held(p, dtWarmKeyItem, 1) {
		p.SendMessage("The chest is empty.")
		return true
	}
	p.Inventory().Adds(dtWarmKeyItem, 1)
	p.SendMessage("You open the chest and take a key.")
	return true
}

func (q *desertTreasure) goThroughIceGate(p *game.Player) bool {
	if q.stage(p) < dtStageHunt {
		return false
	}
	if q.attr(p, dtIceSweetAttr) == 0 {
		p.SendMessage("The bars are frozen tightly shut and a sturdy layer of ice prevents you from slipping through.")
		return true
	}
	if q.attr(p, dtIceAgreedAttr) == 0 {
		p.SendMessage("Oh, I'm sorry. My mommy says that we ice trolls are so cold we can freeze the air around us.")
		p.SendMessage("I'm afraid I must have frozen those gates too much when I was crying.")
		return true
	}
	if p.Location().X <= 2838 {
		p83MoveTo(p, game.Location{X: 2843, Y: 3736, Z: 0})
	} else {
		p83MoveTo(p, game.Location{X: 2835, Y: 3736, Z: 0})
	}
	return true
}

func (q *desertTreasure) useIceLedge(p *game.Player) bool {
	if q.stage(p) < dtStageHunt {
		return false
	}
	if !ttEquipped(p, game.FeetSlot, dtSpikedBootsItem) {
		p.SendMessage("I don't think I'll make much headway along that icy slope without some spiked boots...")
		return true
	}
	if p.Location().Z == 0 {
		p83MoveTo(p, dtIceLedgeLanding)
	} else {
		p83MoveTo(p, dtIceLedgeBottom)
	}
	return true
}

func (q *desertTreasure) handleSmokeGate(p *game.Player) {
	if q.stage(p) < dtStageHunt {
		return
	}
	if !p83Held(p, dtWarmKeyItem, 1) {
		p.SendMessage("This gate is locked.")
		return
	}
	p.SendMessage("You unlock the gate and enter the room.")
	loc := p.Location()
	if loc.X <= 3305 {
		p83MoveTo(p, game.Location{X: 3307, Y: loc.Y, Z: loc.Z})
	} else {
		p83MoveTo(p, game.Location{X: 3304, Y: loc.Y, Z: loc.Z})
	}
	q.reclaimSmokeDiamond(p)
}

func (q *desertTreasure) openSecureChest(p *game.Player) bool {
	if q.stage(p) < dtStageHunt || p83Held(p, dtGildedCross, 1) {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < 53 ||
		!p83Held(p, dtLockpickItem, 1) {
		p.SendMessage("You need 53 Thieving and a lockpick to open this secure chest.")
		return true
	}
	p.Inventory().Adds(dtGildedCross, 1)
	p.SendMessage("You pick the lock and find a gilded cross.")
	return true
}

func (q *desertTreasure) handlePyramidObject(p *game.Player, objectID int, loc game.Location) bool {
	if objectID == dtPyramidLadderObject &&
		loc == (game.Location{X: 3233, Y: 2897, Z: 0}) {
		if q.stage(p) < dtStagePlaced {
			p.SendMessage("A powerful force prevents you from entering the pyramid.")
			return true
		}
		p83MoveTo(p, dtPyramidLanding)
		if q.stage(p) < dtStageEntered {
			q.quest.SetStage(p, dtStageEntered)
		}
		return true
	}
	if ladder, ok := dtPyramidLadderDown[objectID]; ok && loc == ladder.from {
		p83MoveTo(p, ladder.to)
		if q.stage(p) >= dtStagePlaced && q.stage(p) < dtStageEntered {
			q.quest.SetStage(p, dtStageEntered)
		}
		return true
	}
	if ladder, ok := dtPyramidLadderUp[objectID]; ok && loc == ladder.from {
		p83MoveTo(p, ladder.to)
		return true
	}
	if objectID == dtPyramidDoorObject &&
		loc == (game.Location{X: 3234, Y: 9324, Z: 0}) {
		p83MoveTo(p, dtPyramidDoorLanding)
		return true
	}
	return false
}

// claimPyramidClimb claims the pyramid ladders before
// the generic climb guesses a destination.
func (q *desertTreasure) claimPyramidClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil ||
		request.Object == nil {
		return
	}
	if request.ObjectID != dtPyramidLadderObject &&
		dtPyramidLadderDown[request.ObjectID].from == (game.Location{}) &&
		dtPyramidLadderUp[request.ObjectID].from == (game.Location{}) {
		return
	}
	request.Handled = q.handlePyramidObject(
		request.Player, request.ObjectID, request.Object.Location())
}

// handleDoorToggle: the Smoke Dungeon's east gate is
// named "Gate", so Doors asks quests first.
func (q *desertTreasure) handleDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil ||
		!dtSmokeGateObjs[request.ObjectID] {
		return
	}
	request.Handled = true
	q.handleSmokeGate(request.Player)
}

// --- Pyramid entrance passage ---

func (q *desertTreasure) pyramidLeaf(objectID int, loc game.Location) (struct{ x, openedID int }, bool) {
	leaf, ok := dtPyramidLeaves[objectID]
	if !ok || loc.X != leaf.x || loc.Y != dtPyramidEntranceY || loc.Z != 0 {
		return leaf, false
	}
	return leaf, true
}

func (q *desertTreasure) restorePyramidLeaf(p *game.Player, passage *dtPassage) {
	if passage.opened == nil {
		return
	}
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(passage.opened, true)
	}
	passage.opened = nil
	// sendObject(original): re-send the closed leaf.
	if sender, ok := p.Session.(interface {
		SendObject(id, x, y, z, typ, face int)
	}); ok && passage.object != nil {
		loc := passage.object.Location()
		sender.SendObject(passage.object.ID(), loc.X, loc.Y, loc.Z,
			passage.object.Type(), passage.object.Face())
	}
}

func (q *desertTreasure) cancelPyramidPassage(p *game.Player) {
	passage := q.passages[p]
	if passage == nil {
		return
	}
	delete(q.passages, p)
	passage.cancelled = true
	if passage.task != nil {
		passage.task.Stop()
	}
	p.MovementQueue().Reset(true)
	q.restorePyramidLeaf(p, passage)
	if passage.started && !passage.previousClipping {
		p.MovementQueue().SetIgnoreClipping(false)
	}
}

// routePyramidEntrance approaches the clicked column
// from the current side, never through its closed tile.
func (q *desertTreasure) routePyramidEntrance(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	previous := q.passages[event.Player]
	q.cancelPyramidPassage(event.Player)
	leaf, ok := q.pyramidLeaf(event.ObjectID, event.Object.Location())
	if !ok || event.ClickType != 1 {
		return
	}
	side := 0
	switch {
	case event.SourceLocation.Y > dtPyramidEntranceY:
		side = 1
	case event.SourceLocation.Y < dtPyramidEntranceY:
		side = -1
	default:
		direction := -1
		if previous != nil {
			direction = previous.direction
		}
		side = -direction
	}
	dest := game.Location{X: leaf.x, Y: dtPyramidEntranceY + side, Z: 0}
	event.Destination = &dest
}

// openPyramidEntrance walks onto the leaf, then exits
// and closes two ticks later (RSProx captures).
func (q *desertTreasure) openPyramidEntrance(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	leaf, ok := q.pyramidLeaf(event.ObjectID, event.Location)
	if !ok {
		return false
	}
	if q.stage(p) < dtStagePlaced {
		p.SendMessage("A powerful force prevents you from entering the pyramid.")
		return true
	}
	start := p.Location()
	direction := 1
	if start.Y > dtPyramidEntranceY {
		direction = -1
	}
	if start.X != leaf.x || absInt(start.Y-dtPyramidEntranceY) != 1 || start.Z != 0 {
		return true
	}
	q.cancelPyramidPassage(p)
	passage := &dtPassage{
		object: event.Object, direction: direction, area: p.PrivateArea(),
	}
	q.passages[p] = passage
	tick := 0
	task := game.NewTask(1, func(cycle int64) bool {
		if passage.cancelled {
			return true
		}
		at := p.Location()
		expectedY := dtPyramidEntranceY + direction
		switch tick {
		case 0:
			expectedY = start.Y
		case 1, 2:
			expectedY = dtPyramidEntranceY
		}
		if !p.IsRegistered() || p.PrivateArea() != passage.area ||
			at.X != leaf.x || at.Y != expectedY || at.Z != 0 ||
			!p.MovementQueue().CanMove() || tick == 3 {
			q.cancelPyramidPassage(p)
			return true
		}
		switch tick {
		case 0:
			passage.started = true
			p.MovementQueue().SetIgnoreClipping(true)
			if event.Object != nil {
				opened := game.NewGameObject(leaf.openedID, event.Object.Location(),
					event.Object.Type(), event.Object.Face(), passage.area)
				opened.SetOwner(p)
				passage.opened = opened
				if manager := q.api.GetObjectManager(); manager != nil {
					manager.Register(opened, true)
				}
			}
			game.SendSound(p, game.SoundDoorOpen)
			p.MovementQueue().Reset(true)
			p.MovementQueue().AddSteps(game.Location{X: leaf.x, Y: dtPyramidEntranceY, Z: 0})
		case 2:
			p.MovementQueue().Reset(true)
			p.MovementQueue().AddSteps(game.Location{
				X: leaf.x, Y: dtPyramidEntranceY + direction, Z: 0})
			q.restorePyramidLeaf(p, passage)
		}
		tick++
		return false
	})
	passage.task = task
	if tasks := q.rt.taskManager(); tasks != nil {
		tasks.Schedule(task)
	}
	return true
}

// --- Ancient spellbook altars (Altars.plugin.js slice) ---

// ancientLocked is SpellbookLocks.lockingQuest for the
// Ancients: Desert Treasure I, unless the equipment-
// requirements config switch lifts it.
func (q *desertTreasure) ancientLocked(p *game.Player) bool {
	if q.api != nil &&
		q.api.GetPluginConfig(equipmentRequirementsConfig, true) == false {
		return false
	}
	return !q.quest.IsComplete(p)
}

func (q *desertTreasure) refuseLockedAncient(p *game.Player) bool {
	if p.Spellbook() == game.SpellbookAncient || !q.ancientLocked(p) {
		return false
	}
	p.SendMessage("You need to complete Desert Treasure I to use that spellbook.")
	return true
}

func (q *desertTreasure) ancientAltar(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if q.refuseLockedAncient(p) {
		return true
	}
	p.PerformAnimation(dtPrayAnimation, 0)
	game.SendSound(p, game.SoundPrayerRecharge)
	book := game.SpellbookAncient
	if p.Spellbook() == game.SpellbookAncient {
		book = game.SpellbookNormal
	}
	game.ChangeSpellbook(p, book, false, nil)
	return true
}

func (q *desertTreasure) jaldraochtAltar(p *game.Player) bool {
	if q.refuseLockedAncient(p) {
		return true
	}
	// No animation/sound; Prayer drains to 0 and the
	// book toggles with its own line.
	if skills := p.Skills(); skills != nil {
		skills.SetCurrentLevels(game.SkillPrayer, 0)
		skills.UpdateSkill(game.SkillPrayer)
	}
	if p.Spellbook() == game.SpellbookAncient {
		msg := "You feel a strange drain upon your memory..."
		game.ChangeSpellbook(p, game.SpellbookNormal, false, &msg)
	} else {
		msg := "You feel a strange wisdom fill your mind..."
		if game.ChangeSpellbook(p, game.SpellbookAncient, false, &msg) {
			q.api.EmitCustomEvent("diary:task", map[string]any{
				"player": p,
				"diary":  "desert",
				"task":   "activate-ancient-magicks-at-the-altar-in-the-jal",
			})
		}
	}
	return true
}

func (q *desertTreasure) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == dtJaldraochtAltar:
		event.Handled = q.jaldraochtAltar(p)
	case event.ObjectID == dtSmokeyWellObject:
		event.Handled = true
		q.climbSmokeyWell(p)
	case event.ObjectID == dtBurntChestObject:
		event.Handled = q.openBurntChest(p)
	case dtSmokeGateObjs[event.ObjectID]:
		event.Handled = true
		q.handleSmokeGate(p)
	case dtIceGateObjs[event.ObjectID]:
		event.Handled = q.goThroughIceGate(p)
	case dtIcePathGateObj[event.ObjectID]:
		if q.stage(p) >= dtStageHunt && p.Location().Z == 1 {
			p83MoveTo(p, game.Location{X: 2854, Y: 3810, Z: 2})
			event.Handled = true
		}
	case event.ObjectID == dtIceLedgeObject:
		event.Handled = q.useIceLedge(p)
	case event.ObjectID == dtIceLedgeTopObject:
		p83MoveTo(p, dtIceLedgeBottom)
		event.Handled = true
	case event.ObjectID == dtPyramidLadderObject ||
		dtPyramidLadderDown[event.ObjectID].from != (game.Location{}) ||
		dtPyramidLadderUp[event.ObjectID].from != (game.Location{}) ||
		event.ObjectID == dtPyramidDoorObject:
		event.Handled = q.handlePyramidObject(p, event.ObjectID, event.Location)
	case event.ObjectID == dtBanditChestObject:
		event.Handled = q.openSecureChest(p)
	case event.ObjectID == dtShadowLadderObject &&
		event.Location.X == dtShadowLadderSurface.X &&
		event.Location.Y == dtShadowLadderSurface.Y:
		event.Handled = true
		if !q.wearingRing(p) {
			p.SendMessage("You cannot see a ladder there.")
			return
		}
		p83MoveTo(p, dtShadowLanding)
	case event.ObjectID == dtLadderUpObject &&
		event.Location.X == dtShadowExit.X && event.Location.Y == dtShadowExit.Y:
		event.Handled = true
		p83MoveTo(p, dtShadowLadderStand)
	case event.ObjectID == dtLadderUpObject &&
		event.Location.X == dtSmokeExit.X && event.Location.Y == dtSmokeExit.Y:
		event.Handled = true
		p83MoveTo(p, dtSmokeSurface)
	}
}

func (q *desertTreasure) smashIceBlock(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	if !dtIceBlockNPCs[event.NpcID] && event.DefinitionName != "Ice block" {
		return false
	}
	if q.stage(p) < dtStageHunt {
		return false
	}
	q.api.RemoveNpc(event.NPC)
	lower := event.NPC.Location().Y <= 3809
	bit := 1
	if lower {
		bit = 2
	}
	freed := q.attr(p, dtIceParentsAttr) | bit
	q.setAttr(p, dtIceParentsAttr, freed)
	p.SendMessage("You smash the ice block, freeing a troll!")
	if freed&3 == 3 {
		parentsAlive := false
		for _, npc := range q.worldNPCs() {
			if npc == nil || (npc.ID != dtFatherNPC && npc.ID != dtMotherNPC) {
				continue
			}
			at := npc.Location()
			if at.Z == 2 && absInt(at.X-2830) <= 10 && absInt(at.Y-3809) <= 10 {
				parentsAlive = true
			}
		}
		if !parentsAlive {
			q.spawnPrivate(p, dtFatherNPC, game.Location{X: 2830, Y: 3807, Z: 2})
			q.spawnPrivate(p, dtMotherNPC, game.Location{X: 2830, Y: 3811, Z: 2})
		}
	}
	return true
}

// --- NPC deaths ---

// openIceCave thaws the cave mouth (2868-2873,
// 3718-3719) open; safe to call more than once. Go has
// no MapObjects.clear, so scenery is deregistered.
func (q *desertTreasure) openIceCave() {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	for x := 2868; x <= 2873; x++ {
		for y := 3718; y <= 3719; y++ {
			tile := game.Location{X: x, Y: y, Z: 0}
			for _, object := range manager.MapObjectsAt(tile) {
				manager.Deregister(object, true)
			}
		}
	}
}

func (q *desertTreasure) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if q.stage(p) < dtStageHunt {
		return
	}
	killedID := event.NpcID
	switch {
	case dtIceTrollNPCs[killedID] ||
		(event.NPC != nil && dtIceTrollNPCs[event.NPC.ID]):
		killed := q.attr(p, dtIceTrollsAttr) + 1
		q.setAttr(p, dtIceTrollsAttr, killed)
		if killed <= 5 {
			p.SendMessage("A chunk of ice falls away from the cave entrance...")
		}
		if killed == 5 {
			p.SendMessage("The cave entrance has thawed open!")
			q.openIceCave()
		}
	case killedID == dtDessousNPC:
		q.setAttr(p, dtDessousKilledAtt, 1)
		p.SendMessage("Well that's Dessous dead, but where is the Diamond he was supposed to have?")
	case killedID == dtKamilNPC:
		q.setAttr(p, dtKamilKilledAttr, 1)
	case killedID == dtDamis2NPC:
		q.setAttr(p, dtShadowKilledAttr, 1)
		if !p83Held(p, dtShadowDiamond, 1) {
			tile := dtShadowRecoveryTile
			if event.NPC != nil {
				tile = event.NPC.Location()
			}
			q.ensureGroundItem(p, dtShadowDiamond, tile)
		}
	case killedID == dtFareedNPC:
		// The smoke diamond appears in the inventory.
		q.setAttr(p, dtSmokeKilledAttr, 1)
		if !p83Held(p, dtSmokeDiamond, 1) && !p.Inventory().IsFull() {
			p.Inventory().Adds(dtSmokeDiamond, 1)
			p.SendMessage("You take one of the Diamonds of Azzanadra.")
		}
	}
}

// handleNpcBeforeDeath: Damis' first form splits into
// his second form, once.
func (q *desertTreasure) handleNpcBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ID != dtDamisNPC {
		return
	}
	loc := event.NPC.Location()
	for _, npc := range q.worldNPCs() {
		if npc == nil || npc.ID != dtDamis2NPC {
			continue
		}
		other := npc.Location()
		if absInt(other.X-loc.X) <= 20 && absInt(other.Y-loc.Y) <= 20 {
			return
		}
	}
	// Upstream picks the first unblocked of six spots;
	// Go has no blocked-tile read here, so the first.
	spot := game.Location{X: loc.X, Y: loc.Y + 1, Z: loc.Z}
	npc := q.api.SpawnNpc(dtDamis2NPC, spot, nil)
	if npc != nil {
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
}

func (q *desertTreasure) handleLogin(p *game.Player) {
	q.rt.refreshQuestList(p, false)
	// The thaw is world state, lost on restart.
	if q.stage(p) >= dtStageHunt && q.attr(p, dtIceTrollsAttr) >= 5 {
		q.openIceCave()
	}
	// Replay obelisk column varbits from the placement
	// mask without touching the stage half of varp 440.
	placed := q.placedMask(p)
	if sender := questSenderOf(p); sender != nil {
		for itemID, bit := range dtPlacedBits {
			if placed&bit != 0 {
				sender.SendVarbit(dtColumnVarbits[itemID], 1)
			}
		}
	}
}

// installQuestObjects places the ladders the cache map
// lacks (shadow ladder + two dungeon exits).
func (q *desertTreasure) installQuestObjects() {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	ensure := func(id int, tile game.Location, typ, face int) {
		for _, object := range manager.ObjectsAt(tile) {
			if object.ID() == id {
				return
			}
		}
		manager.Register(game.NewGameObject(id, tile, typ, face, nil), true)
	}
	ensure(dtShadowLadderObject, dtShadowLadderSurface, 10, 0)
	ensure(dtLadderUpObject, dtShadowExit, 10, 2)
	ensure(dtLadderUpObject, dtSmokeExit, 10, 0)
}

func registerDesertTreasure(rt *runtime, api *plugins.Api) *desertTreasure {
	q := &desertTreasure{
		rt: rt, api: api, passages: make(map[*game.Player]*dtPassage),
	}
	rt.desertTreasure = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "desert_treasure_i",
		Name:            "Desert Treasure I",
		VarpID:          dtVarp,
		HasVarp:         true,
		VarbitID:        dtVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(dtStageStarted),
		CompletionValue: intPtr(dtStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: dtMagicXP, Label: "Magic"},
		},
		RewardItemID:    intPtr(dtAncientStaff),
		RewardItemLabel: "An Ancient staff",
		OtherRewards: []string{
			"Access to the Ancient Magicks spellbook",
			"The ability to purchase an Ancient staff",
			"Access to the Smoke Dungeon",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillMagic, dtMagicXP)
			}
		},
	})
	for _, attr := range []string{
		dtMalakMetAttr, dtPotBloodedAttr, dtPotGarlicAttr, dtPotSpiceAttr,
		dtIceSweetAttr, dtIceAgreedAttr, dtIceTrollsAttr, dtIceParentsAttr,
		dtTorchesAttr, dtPlacedAttr,
	} {
		api.PersistAttribute(attr)
	}
	api.PersistAttribute(dtPlacedMaskAttr, 0)
	api.PersistAttribute(dtDessousKilledAtt, 0)
	api.PersistAttribute(dtBloodClaimedAttr, 0)
	api.PersistAttribute(dtKamilKilledAttr, 0)
	api.PersistAttribute(dtSmokeKilledAttr, 0)
	api.PersistAttribute(dtShadowKilledAttr, 0)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", q.claimPyramidClimb)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnNpcBeforeDeath(q.handleNpcBeforeDeath)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Smash-ice": q.smashIceBlock,
	})
	api.OnObjectInteraction(q.handleObject)
	api.OnObjectInteractionNamed("Pyramid entrance",
		map[string]plugins.ObjectInteractionHandler{"Open": q.openPyramidEntrance})
	api.OnObjectInteractionNamed("Ancient Altar",
		map[string]plugins.ObjectInteractionHandler{"Venerate": q.ancientAltar})
	api.OnObjectRoute(q.routePyramidEntrance)
	api.OnNpcRoute(func(event *plugins.NpcRouteEvent) {
		if event != nil && event.Player != nil {
			q.cancelPyramidPassage(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil && event.Player != nil {
			q.cancelPyramidPassage(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.cancelPyramidPassage(event.Player)
		}
	})
	api.OnZoneEnter(&plugins.Zone{
		MinX: 3305, MaxX: 3326, MinY: 9360, MaxY: 9393, Levels: []int{0},
	}, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.reclaimSmokeDiamond(event.Player)
		}
	})
	api.OnZoneEnter(&plugins.Zone{
		MinX: 2700, MaxX: 2757, MinY: 5080, MaxY: 5125, Levels: []int{0},
	}, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.reclaimShadowDiamond(event.Player)
		}
	})
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		q.installQuestObjects()
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.handleLogin(event.Player)
		}
	})
	return q
}
