package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// A Kingdom Divided (members), ported from
// AKingdomDivided.Quest.js (~2,800 lines). The words come
// from the "A Kingdom Divided" transcript page plus the
// "Commander Fullore" and "Asteros Arceuus" pages; this
// plugin supplies the per-stage variant selectors, the
// prose-condition answers, the object/NPC puzzles, the
// fights, the rewards and the post-quest unlocks (Book of
// the Dead, antique lamps, Kourend Castle respawn and the
// Arceuus spellbook flag).
//
// Stage is varbit 12296 "akd" (varp 3063 bits 0-8); the
// thresholds are the cache's own multi-loc/NPC transform
// values, so the client resolves the correct furniture and
// NPC states: 1 started, 10 Hughes' house, 11 Fullore told
// of the Deeper Lode, 12 Fuggy, 18 Judge of Yama, 24 Judge
// defeated, 25 Fullore outside, 30 archive, 34 diary, 35
// note, 36 note read, 42 Forthos, 50 panel, 52 second note,
// 56 Settlement, 60 ice, 62 cold key, 64 panel, 66 Faun, 70
// statues, 74 final note/arrest, 78 shack trapdoor, 82
// basement, 84 Orson, 88 egg, 92 damp key, 94 Xamphur, 104
// table, 108/110 gather the Houses, 119 lookout trapdoor,
// 122 leaders gathered, 138 Rose's Accord, 146 arrest, 148
// coronation, 150 complete.
//
// Requirements: The Depths of Despair, The Queen of
// Thieves, The Ascent of Arceuus, The Forsaken Tower and
// Tale of the Righteous complete, plus 54 Agility, 52
// Thieving, 52 Woodcutting, 50 Herblore, 42 Mining, 38
// Crafting and 35 Magic (not boostable: MaxLevel reads).
// Rewards: 2 Quest Points, the Book of the Dead, two
// antique lamps (10,000 XP, level 40+), the Kourend Castle
// respawn via Asteros, varbit 9631 arceuus_spellbook_unlocked.
//
// Gaps / approximations (fail closed, named, upstream parity):
//   - Cutscenes play as transcript dialogue plus summary
//     messages; no cinematic camera/fade. The Judge and
//     Xamphur fights happen where their transcripts leave
//     the player, not in a scripted instance with the
//     special wave/hand mechanics. Boss protection prayers
//     have no NPC prayer setter in Go, so the same block is
//     enforced on OnCombatHitDamage (Judge: magic+ranged
//     zeroed; Xamphur: magic zeroed).
//   - The Forthos ROSE stone-pile combination is simplified
//     (inspect all four piles, then check the panel); the
//     Faun statue order is given by the panel and pressing
//     the statues in order advances the puzzle.
//   - Yama has no lair/boss implementation in this server;
//     the reward is the flag/ability only. The Architectural
//     Alliance miniquest does not exist here, so both lamps
//     are always claimable.
//   - The Xamphur lab research table is placed at startup
//     through the object manager when one is installed;
//     without it the table search cannot be clicked (the
//     handler still answers the id).

const (
	akdPage               = "A Kingdom Divided"
	akdFullorePage        = "Commander Fullore"
	akdAsterosPage        = "Asteros Arceuus"
	akdVarp               = 3063
	akdVarbitStage        = 12296
	akdVarbitDemon        = 12297
	akdVarbitReceipt      = 12298
	akdVarbitConfirm      = 12299
	akdVarbitMap          = 12300
	akdVarbitOrder        = 12301
	akdVarbitTomasLie     = 12302
	akdVarbitTomasLoc     = 12144
	akdVarbitQueenVis     = 12145
	akdVarbitOrsonLookout = 12311
	akdVarbitFuneral      = 12310
	akdVarbitSpellbook    = 9631

	akdStageStarted      = 1
	akdStageHouse        = 10
	akdStageFulloreTown  = 11
	akdStageFuggy        = 12
	akdStageJudge        = 18
	akdStageJudgeDead    = 24
	akdStageFulloreOut   = 25
	akdStageArchive      = 30
	akdStageDiary        = 34
	akdStageNote         = 35
	akdStageNoteRead     = 36
	akdStageForthos      = 42
	akdStageForthosPanel = 50
	akdStageForthosNote  = 52
	akdStageSettlement   = 56
	akdStageAssassin     = 57
	akdStageAssassinDead = 58
	akdStageIce          = 60
	akdStageColdKey      = 62
	akdStageSettlePanel  = 64
	akdStageSettleDone   = 65
	akdStageFaun         = 66
	akdStageFaunPanel    = 70
	akdStageFaunNote     = 74
	akdStageShack        = 78
	akdStageBasement     = 82
	akdStageOrson        = 84
	akdStageEgg          = 88
	akdStageEggTaken     = 90
	akdStageKey          = 92
	akdStageXamphur      = 94
	akdStageTable        = 104
	akdStageNotesRead    = 106
	akdStageHouses       = 110
	akdStageLookout      = 119
	akdStageMeeting      = 122
	akdStageAccord       = 138
	akdStageArrest       = 146
	akdStageCoronation   = 148
	akdStageComplete     = 150

	akdLampMinLevel = 40
	akdLampXP       = 10000
	akdLampClaims   = 2

	akdFuggyNPC          = 7090
	akdArcheioNPC        = 7614
	akdKahtNPC           = 11039
	akdJudgeNPC          = 10938
	akdAssassinSettleNPC = 10940
	akdAssassinShayNPC   = 10941
	akdXamphurNPC        = 10955
	akdWarlordNPC        = 10989
	akdBruteNPC          = 10947
	akdMartinNPC         = 10890
	akdFulloreNPC        = 10922
	akdAsterosNPC        = 10889
	akdTomasTalkNPC      = 10928
	akdHerbertTalkNPC    = 10934
	akdOrsonTalkNPC      = 10943
	akdMoriNPC           = 8501
	akdJorraTalkNPC      = 11037
	akdPhileasNPC        = 7999
	akdKandurBasementNPC = 10971

	akdReceiptItem       = 25793
	akdRoseItem          = 25795
	akdConfirmItem       = 25796
	akdOrderItem         = 25797
	akdDemonicItem       = 25798
	akdKnifeItem         = 25799
	akdRobeItem          = 25800
	akdMapItem           = 25801
	akdDiaryItem         = 25802
	akdBluishKeyItem     = 25803
	akdColdKeyItem       = 25804
	akdEggItem           = 25809
	akdDampKeyItem       = 25810
	akdRedirectorItem    = 25811
	akdSulphurPotionItem = 25812
	akdShieldingItem     = 25813
	akdDeclarationItem   = 25814
	akdNullifierItem     = 25815
	akdJournalItem       = 25816
	akdBookItem          = 25818
	akdLampItem          = 25820
	akdResearchItem      = 25824
	akdTattyItem         = 23007
	akdSulphurItem       = 13571
	akdMoltenGlassItem   = 1775
	akdDarkEssenceItem   = 13446
	akdMemoirItem        = 21770

	akdJudgePortalObj    = 42442
	akdArchiveDisplayObj = 42443
	akdVinesObj          = 42444
	akdForthosPanelObj   = 42445
	akdStonePileObj      = 42446
	akdSettlePanelObj    = 42447
	akdFaunPanelObj      = 42448
	akdPillarObj         = 42449
	akdBattlementObj     = 42450
	akdBasementEntryObj  = 42456
	akdBasementLadderObj = 41853
	akdTempleDoorObj     = 42459
	akdTableObj          = 42463
	akdLookoutTrapObj    = 42464
	akdOfficeEntryObj    = 42465
	akdOfficeChestObj    = 41931
	akdDoorsDinhObj      = 29322
	akdShackBedObj       = 34501

	akdStonePilesAttr  = "quest.a_kingdom_divided.stone-piles"
	akdVinesAttr       = "quest.a_kingdom_divided.vines-cut"
	akdStatuesAttr     = "quest.a_kingdom_divided.statues"
	akdRecruitedAttr   = "quest.a_kingdom_divided.recruited"
	akdHelpedAttr      = "quest.a_kingdom_divided.helped"
	akdLampsAttr       = "quest.a_kingdom_divided.lamps-rubbed"
	akdAsterosMetAttr  = "quest.a_kingdom_divided.asteros-met"
	akdRespawnAttr     = "quest.a_kingdom_divided.respawn"
	akdFuneralAttr     = "quest.a_kingdom_divided.funeral"
	akdEggAttr         = "quest.a_kingdom_divided.egg-searched"
	akdJorraTaskAttr   = "quest.a_kingdom_divided.jorra-task"
	akdJorraDoneAttr   = "quest.a_kingdom_divided.jorra-assassin-dead"
	akdHerbertAttr     = "quest.a_kingdom_divided.herbert-asked"
	akdFuggyAttr       = "quest.a_kingdom_divided.fuggy-told"
	akdKahtAttr        = "quest.a_kingdom_divided.kaht-asked"
	akdForthosNoteAttr = "quest.a_kingdom_divided.forthos-note-seen"
	akdSettleNoteAttr  = "quest.a_kingdom_divided.settlement-note-seen"
	akdPrisonAttr      = "quest.a_kingdom_divided.martin-prison-told"
	akdKandurAttr      = "quest.a_kingdom_divided.kandur-accord"
	akdFaunOrderAttr   = "quest.a_kingdom_divided.faun-order"
	akdCluesAttr       = "quest.a_kingdom_divided.clues"
	akdTattyAttr       = "quest.a_kingdom_divided.tatty-note"
	akdRespawnKourend  = "kourend"
	akdHelpedDone      = 14
)

var (
	akdMartinIDs      = map[int]bool{10890: true, 10891: true, 10892: true, 10893: true, 10894: true, 10895: true, 7609: true, 7017: true}
	akdFulloreIDs     = map[int]bool{10922: true, 10923: true, 11117: true, 11118: true, 11119: true, 11120: true, 11121: true, 11122: true, 11123: true}
	akdTomasIDs       = map[int]bool{7904: true, 10928: true, 10929: true, 10930: true}
	akdHerbertIDs     = map[int]bool{10932: true, 10933: true, 10934: true, 11125: true, 11126: true, 11127: true}
	akdIstoriaIDs     = map[int]bool{11112: true, 11113: true, 11151: true}
	akdOrsonIDs       = map[int]bool{10943: true, 11128: true}
	akdKahtIDs        = map[int]bool{11039: true, 11149: true}
	akdDiscipleIDs    = map[int]bool{7669: true, 7670: true, 14186: true, 14187: true}
	akdMoriIDs        = map[int]bool{8501: true, 8502: true}
	akdJorraIDs       = map[int]bool{11037: true, 11141: true, 11147: true}
	akdPhileasIDs     = map[int]bool{7999: true, 10990: true, 10991: true}
	akdTrobinIDs      = map[int]bool{8504: true, 8505: true, 10961: true, 10962: true, 11132: true}
	akdKandurIDs      = map[int]bool{10966: true, 10967: true, 10968: true, 10969: true, 10970: true, 10971: true, 11033: true, 11134: true, 11143: true}
	akdVulcanaIDs     = map[int]bool{10972: true, 10973: true, 11035: true, 11135: true}
	akdShaunaIDs      = map[int]bool{7908: true, 7909: true, 10974: true, 10975: true, 11136: true}
	akdShiroIDs       = map[int]bool{10963: true, 10964: true, 10965: true, 11038: true, 11133: true, 11148: true}
	akdAsterosIDs     = map[int]bool{10889: true, 10978: true, 10979: true, 11138: true}
	akdIceIDs         = map[int]bool{11028: true, 11029: true, 11030: true, 11031: true, 11142: true}
	akdEggObjIDs      = map[int]bool{42460: true, 42461: true, 42462: true}
	akdNoteItems      = []int{25805, 25806, 25807, 25808}
	akdDefencePotions = []int{2432, 133, 135, 137}
	// Statues in panel order: Lovakengj, Arceuus, Shayzien, Hosidius, Piscarilius.
	akdStatueIDs      = []int{42453, 42451, 42455, 42452, 42454}
	akdStoneTiles     = []game.Location{{X: 1670, Y: 3575}, {X: 1672, Y: 3571}, {X: 1678, Y: 3567}, {X: 1680, Y: 3576}}
	akdHouses         = []string{"piscarilius", "arceuus", "lovakengj", "hosidius", "shayzien"}
	akdRecruitVarbits = map[string]int{"piscarilius": 12313, "arceuus": 12314, "lovakengj": 12315, "hosidius": 12316, "shayzien": 12317}
	akdRecruitBits    = map[string]int{"piscarilius": 0, "arceuus": 1, "lovakengj": 2, "hosidius": 3, "shayzien": 4}
	akdHelpedVarbits  = map[string]int{"piscarilius": 12318, "arceuus": 12319, "lovakengj": 12320, "hosidius": 12321, "shayzien": 12322}
	akdHelpedStart    = map[string]int{"piscarilius": 2, "arceuus": 2, "lovakengj": 6, "hosidius": 2, "shayzien": 1}
	akdRequiredQuests = [][2]string{
		{"the_depths_of_despair", "The Depths of Despair"},
		{"the_queen_of_thieves", "The Queen of Thieves"},
		{"the_ascent_of_arceuus", "The Ascent of Arceuus"},
		{"the_forsaken_tower", "The Forsaken Tower"},
		{"tale_of_the_righteous", "Tale of the Righteous"},
	}
	akdHughesZone  = k132aZone{minX: 1665, maxX: 1690, minY: 3672, maxY: 3690, levels: []int{0, 1, 2}}
	akdShackZone   = k132aZone{minX: 1270, maxX: 1290, minY: 3752, maxY: 3772, levels: []int{0}}
	akdLookoutZone = k132aZone{minX: 1580, maxX: 1600, minY: 3515, maxY: 3535, levels: []int{0, 1}}
	akdZones       = []k132aZone{
		akdHughesZone,
		{minX: 1660, maxX: 1690, minY: 3560, maxY: 3590, levels: []int{0}},
		{minX: 1530, maxX: 1560, minY: 3880, maxY: 3905, levels: []int{0}},
		{minX: 1760, maxX: 1780, minY: 3672, maxY: 3692, levels: []int{0, 1}},
		akdShackZone,
		{minX: 1175, maxX: 1200, minY: 10255, maxY: 10275, levels: []int{0}},
		{minX: 1310, maxX: 1345, minY: 10065, maxY: 10095, levels: []int{0}},
		{minX: 3020, maxX: 3045, minY: 5930, maxY: 5960, levels: []int{0}},
		akdLookoutZone,
		{minX: 1555, maxX: 1580, minY: 9945, maxY: 9965, levels: []int{0}},
		{minX: 1890, maxX: 1910, minY: 9948, maxY: 9965, levels: []int{0}},
	}
	akdCampZone = k132aZone{minX: 1565, maxX: 1595, minY: 9815, maxY: 9850, levels: []int{0}}
)

type akdClue struct {
	slot   int
	item   int
	name   string
	varbit int
}

var akdHughesObjects = map[int]akdClue{
	42431: {0, akdRoseItem, "the roses", 0},
	42432: {1, akdOrderItem, "a cabinet", akdVarbitOrder},
	41784: {1, akdOrderItem, "a cabinet", akdVarbitOrder},
	42433: {2, akdConfirmItem, "a cabinet", akdVarbitConfirm},
	41785: {2, akdConfirmItem, "a cabinet", akdVarbitConfirm},
	42434: {3, akdMapItem, "the bath", akdVarbitMap},
	42435: {4, akdDemonicItem, "the desk", akdVarbitDemon},
	42436: {5, akdKnifeItem, "the dresser", 0},
	42437: {6, akdRobeItem, "the wardrobe", 0},
	41794: {6, akdRobeItem, "the wardrobe", 0},
	42438: {7, akdReceiptItem, "the drawers", akdVarbitReceipt},
	41797: {7, akdReceiptItem, "the drawers", akdVarbitReceipt},
	41798: {7, akdReceiptItem, "the drawers", akdVarbitReceipt},
	42439: {8, 0, "the bed", 0},
	42440: {9, 0, "the table", 0},
	42441: {10, 0, "the skeleton", 0},
}

type akdSender interface {
	p81Sender
	GetVarbit(id int) int
}

func akdSenderOf(p *game.Player) akdSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(akdSender)
	return sender
}

type aKingdomDivided struct {
	rt          *runtime
	api         *plugins.Api
	quest       *Quest
	tracked     map[*game.Player]map[string]*game.NPC
	tablePlaced bool
}

func (q *aKingdomDivided) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *aKingdomDivided) setStage(p *game.Player, value int) {
	q.quest.SetStage(p, value)
	q.syncStageVarbits(p)
	q.syncStoryNpcs(p)
}

func (q *aKingdomDivided) advance(p *game.Player, value int) {
	if q.stageOf(p) < value {
		q.setStage(p, value)
	}
}

func akdCount(p *game.Player, key string) int { return p81Attr(p, key) }

func akdBit(p *game.Player, key string, bit int) bool {
	return akdCount(p, key)&(1<<bit) != 0
}

func akdSetBit(p *game.Player, key string, bit int) {
	p.SetAttribute(key, akdCount(p, key)|(1<<bit))
}

func (q *aKingdomDivided) recruited(p *game.Player, house string) bool {
	return akdBit(p, akdRecruitedAttr, akdRecruitBits[house])
}

func (q *aKingdomDivided) markRecruited(p *game.Player, house string) {
	if q.recruited(p, house) {
		return
	}
	akdSetBit(p, akdRecruitedAttr, akdRecruitBits[house])
	pogSendVarbit(p, akdRecruitVarbits[house], 1)
}

func (q *aKingdomDivided) allRecruited(p *game.Player) bool {
	for _, house := range akdHouses {
		if !q.recruited(p, house) {
			return false
		}
	}
	return true
}

func (q *aKingdomDivided) helped(p *game.Player, house string) int {
	return akdCount(p, akdHelpedAttr+"."+house)
}

func (q *aKingdomDivided) setHelped(p *game.Player, house string, value int) {
	if q.helped(p, house) >= value {
		return
	}
	p.SetAttribute(akdHelpedAttr+"."+house, value)
	pogSendVarbit(p, akdHelpedVarbits[house], value)
}

func (q *aKingdomDivided) allHelped(p *game.Player) bool {
	for _, house := range akdHouses {
		if q.helped(p, house) < akdHelpedDone {
			return false
		}
	}
	return true
}

func akdRespawn(p *game.Player) string {
	if p == nil {
		return ""
	}
	value, _ := p.GetAttribute(akdRespawnAttr).(string)
	return value
}

// akdGive is upstream give(): a full inventory refuses
// with the message and hands nothing over.
func akdGive(p *game.Player, itemID int, message string) bool {
	if p.Inventory() == nil || p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p.Inventory().Adds(itemID, 1)
	if message != "" {
		p.SendMessage(message)
	}
	return true
}

func akdTake(p *game.Player, itemID int) bool {
	if !p81Has(p, itemID, 1) {
		return false
	}
	p81Delete(p, itemID, 1)
	return true
}

// akdOwned counts carried, worn and banked copies
// (amountOwned; bank tabs only, search tab mirrors them).
func akdOwned(p *game.Player, itemID int) int {
	total := 0
	if p.Inventory() != nil {
		total += p.Inventory().GetAmount(itemID)
	}
	if p.Equipment() != nil {
		total += p.Equipment().GetAmount(itemID)
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			total += bank.GetAmount(itemID)
		}
	}
	return total
}

func (q *aKingdomDivided) questStarted(p *game.Player, key string) bool {
	return k132aQuestStage(q.rt, p, key) >= 1
}

func (q *aKingdomDivided) missingRequirement(p *game.Player) string {
	checks := []struct {
		skill, level int
		name         string
	}{
		{game.SkillAgility, 54, "Agility"},
		{game.SkillThieving, 52, "Thieving"},
		{game.SkillWoodcutting, 52, "Woodcutting"},
		{game.SkillHerblore, 50, "Herblore"},
		{game.SkillMining, 42, "Mining"},
		{game.SkillCrafting, 38, "Crafting"},
		{game.SkillMagic, 35, "Magic"},
	}
	for _, check := range checks {
		if p.Skills().MaxLevel(check.skill) < check.level {
			return "You need at least level " + itoa(check.level) + " " + check.name + " to start this quest."
		}
	}
	for _, required := range akdRequiredQuests {
		if !k132aQuestComplete(q.rt, p, required[0]) {
			return "You need to complete " + required[1] + " before starting this quest."
		}
	}
	return ""
}

func (q *aKingdomDivided) meetsRequirements(p *game.Player) bool {
	return q.missingRequirement(p) == ""
}

// ---- dialogue variants ----

func (q *aKingdomDivided) martinVariant(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= akdStageComplete:
		return "standard-dialogue-after-a-kingdom-divided"
	case stage <= 0:
		return "the-disgraced-councillor-s-escape-talking-to-martin-holt"
	case stage < akdStageHouse:
		return "the-disgraced-councillor-s-escape-talking-to-martin-holt-talking-to-martin-holt-again"
	case stage == akdStageHouse:
		return "the-disgraced-councillor-s-escape-talking-to-martin-holt-after-beginning-the-investigation"
	case stage < akdStageJudgeDead:
		return ""
	case stage < akdStageFulloreOut:
		return "kourend-s-last-princess-talking-to-martin-holt-before-speaking-to-commander-fullore"
	case stage < akdStageArchive:
		return "kourend-s-last-princess-talking-to-martin-holt-after-speaking-to-commander-fullore"
	case stage < akdStageDiary:
		return "kourend-s-last-princess-talking-to-martin-holt-talking-to-martin-holt-again"
	case stage < akdStageNote:
		return "kourend-s-last-princess-returning-to-martin-holt"
	case stage < akdStageForthos:
		return "kourend-s-last-princess-talking-to-martin-holt-after-reading-rose-s-note"
	case stage < akdStageForthosNote:
		if akdCount(p, akdForthosNoteAttr) != 0 {
			return "kourend-s-last-princess-talking-to-martin-holt-at-the-forthos-ruin-talking-to-martin-holt-again-after-finding-rose-s-second-note"
		}
		return "kourend-s-last-princess-talking-to-martin-holt-at-the-forthos-ruin"
	case stage < akdStageSettlement:
		if akdCount(p, akdForthosNoteAttr) != 0 {
			return "kourend-s-last-princess-talking-to-martin-holt-at-the-forthos-ruin-talking-to-martin-holt-again-after-finding-rose-s-second-note"
		}
		return "kourend-s-last-princess-talking-to-martin-holt-at-the-forthos-ruin-talking-to-martin-holt-again-before-leaving"
	case stage < akdStageAssassinDead:
		return "kourend-s-last-princess-talking-to-martin-holt-at-the-settlement-ruins"
	case stage < akdStageFaun:
		if akdCount(p, akdSettleNoteAttr) != 0 {
			return "kourend-s-last-princess-talking-to-martin-holt-at-the-settlement-ruins-talking-to-martin-holt-again-before-leaving"
		}
		return "kourend-s-last-princess-talking-to-martin-holt-at-the-settlement-ruins-talking-to-martin-holt-again-after-defeating-the-assassin"
	case stage < akdStageFaunNote:
		return "kourend-s-last-princess-talking-to-martin-holt-at-the-legless-faun"
	case stage < akdStageArrest:
		if akdCount(p, akdPrisonAttr) != 0 {
			return "lady-lovakengj-s-favour-talking-to-martin-holt-talking-to-martin-holt-again"
		}
		return "lady-lovakengj-s-favour-talking-to-martin-holt"
	}
	return ""
}

func (q *aKingdomDivided) fulloreVariant(p *game.Player, npcID int) string {
	stage := q.stageOf(p)
	switch {
	case stage >= akdStageComplete:
		return ""
	case stage < akdStageHouse:
		if npcID == 11117 || npcID == akdFulloreNPC {
			return "the-disgraced-councillor-s-escape-talking-to-commander-fullore"
		}
		return ""
	case stage == akdStageHouse:
		return "the-disgraced-councillor-s-escape-talking-to-commander-fullore-in-kingstown"
	case stage < akdStageJudge:
		return ""
	case stage == akdStageJudge:
		return "the-disgraced-councillor-s-escape-talking-to-commander-fullore"
	case stage < akdStageFulloreOut:
		return "kourend-s-last-princess-talking-to-commander-fullore-outside-kourend-castle"
	case stage < akdStageArchive:
		return "kourend-s-last-princess-talking-to-commander-fullore-again"
	case stage < akdStageNotesRead:
		return ""
	case stage < akdStageHouses:
		return "the-mysterious-mage-returning-to-commander-fullore"
	case stage < akdStageMeeting:
		if q.allRecruited(p) {
			return "the-houses-of-kourend-talking-to-commander-fullore-after-gathering-the-leaders"
		}
		return "the-houses-of-kourend-talking-to-commander-fullore-at-xeric-s-lookout"
	case stage < akdStageAccord:
		lovakengj := q.helped(p, "lovakengj")
		if lovakengj >= akdHelpedStart["lovakengj"]-1 && lovakengj < akdHelpedDone {
			if lovakengj == akdHelpedStart["lovakengj"]-1 {
				return "lady-lovakengj-s-favour-talking-to-commander-fullore"
			}
			return "lady-lovakengj-s-favour-talking-to-commander-fullore-talking-to-commander-fullore-again"
		}
		if q.allHelped(p) {
			return "the-new-royal-accord-rose-s-accord"
		}
		return "the-houses-of-kourend-talking-to-commander-fullore-after-gathering-the-leaders-talking-to-commander-fullore-again"
	case stage < akdStageArrest:
		if akdCount(p, akdKandurAttr) != 0 {
			return "the-new-royal-accord-talking-to-commander-fullore-after-talking-to-lord-hosidius"
		}
		return "the-new-royal-accord-talking-to-commander-fullore-before-talking-to-lord-hosidius"
	}
	return "the-council-s-end-coronation-ceremony"
}

// akdLeaderVariant is the shared Houses/favour selector
// shape for the five leaders.
func (q *aKingdomDivided) akdLeaderVariant(p *game.Player, house, houses, favour, favourAgain, convincing, convincingAgain string) string {
	stage := q.stageOf(p)
	if stage >= akdStageHouses && stage < akdStageLookout {
		return houses
	}
	if stage >= akdStageMeeting && stage < akdStageAccord {
		helped := q.helped(p, house)
		switch {
		case helped >= akdHelpedDone:
			return favourAgain
		case helped >= akdHelpedStart[house]+1:
			return favour
		case helped >= akdHelpedStart[house]:
			return convincingAgain
		}
		return convincing
	}
	return ""
}

func (q *aKingdomDivided) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stageOf(ctx.Player)
	variant := ""
	page := akdPage
	switch {
	case akdMartinIDs[npcID]:
		variant = q.martinVariant(p)
	case akdFulloreIDs[npcID]:
		variant = q.fulloreVariant(p, npcID)
	case akdTomasIDs[npcID]:
		if stage == akdStageHouse {
			variant = "the-disgraced-councillor-s-escape-talking-to-tomas-lawry"
		}
	case npcID == akdFuggyNPC:
		if stage >= akdStageFulloreTown && stage < akdStageJudgeDead {
			if akdCount(p, akdFuggyAttr) != 0 {
				variant = "the-disgraced-councillor-s-escape-talking-to-fuggy-talking-to-fuggy-again"
			} else {
				variant = "the-disgraced-councillor-s-escape-talking-to-fuggy"
			}
		}
	case akdHerbertIDs[npcID]:
		if stage >= akdStageFuggy && stage < akdStageJudgeDead {
			variant = "the-disgraced-councillor-s-escape-talking-to-cabin-boy-herbert"
		}
	case akdIstoriaIDs[npcID]:
		if stage >= akdStageArchive && stage < akdStageHouses {
			variant = "kourend-s-last-princess-talking-to-istoria"
		}
	case akdOrsonIDs[npcID]:
		if stage >= akdStageBasement && stage < akdStageHouses {
			if stage >= akdStageOrson {
				variant = "kourend-s-last-princess-the-sleeping-princess-talking-to-councillor-orson"
			} else {
				variant = "kourend-s-last-princess-the-sleeping-princess"
			}
		}
	case akdKahtIDs[npcID]:
		if stage >= akdStageOrson && stage < akdStageXamphur {
			switch {
			case p81Has(p, akdEggItem, 1):
				variant = "the-mysterious-mage-talking-to-kaht-b-alam-with-his-egg"
			case akdCount(p, akdKahtAttr) != 0:
				variant = "the-mysterious-mage-talking-to-kaht-b-alam-talking-to-kaht-b-alam-again"
			default:
				variant = "the-mysterious-mage-talking-to-kaht-b-alam"
			}
		}
	case akdDiscipleIDs[npcID]:
		if stage >= akdStageMeeting && stage < akdStageAccord && p81Has(p, akdNullifierItem, 1) {
			variant = "lady-piscarilius-favour-entering-the-chasm-of-fire"
		}
	case akdMoriIDs[npcID]:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			switch {
			case p81Has(p, akdNullifierItem, 1):
				variant = "lady-piscarilius-favour-talking-to-mori-talking-to-mori-again-after-obtaining-the-nullifier"
			case p81Has(p, akdMoltenGlassItem, 1) && p81Has(p, akdDarkEssenceItem, 1):
				variant = "lady-piscarilius-favour-talking-to-mori-talking-to-mori-again-with-the-required-items"
			case q.helped(p, "piscarilius") >= 1:
				variant = "lady-piscarilius-favour-talking-to-mori-talking-to-mori-again-without-the-required-items"
			default:
				variant = "lady-piscarilius-favour-talking-to-mori"
			}
		}
	case akdJorraIDs[npcID]:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			if akdCount(p, akdJorraDoneAttr) != 0 {
				variant = "lady-lovakengj-s-favour-talking-to-jorra-talking-to-jorra-again-after-defeating-the-assassin"
			} else {
				variant = "lady-lovakengj-s-favour-talking-to-jorra"
			}
		}
	case akdPhileasIDs[npcID]:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			if q.helped(p, "hosidius") >= akdHelpedStart["hosidius"]+2 {
				variant = "lord-hosidius-favour-talking-to-phileas-rimor-talking-to-phileas-rimor-again"
			} else {
				variant = "lord-hosidius-favour-talking-to-phileas-rimor"
			}
		}
	case akdTrobinIDs[npcID]:
		// Arceuus' favour variant opens three helped steps in.
		if stage >= akdStageHouses && stage < akdStageLookout {
			variant = "the-houses-of-kourend-talking-to-lord-trobin-arceuus"
		} else if stage >= akdStageMeeting && stage < akdStageAccord {
			helped := q.helped(p, "arceuus")
			switch {
			case helped >= akdHelpedDone:
				variant = "lord-arceuus-favour-talking-to-lord-arceuus-talking-to-lord-arceuus-again"
			case helped >= akdHelpedStart["arceuus"]+3:
				variant = "lord-arceuus-favour-talking-to-lord-arceuus"
			case helped >= akdHelpedStart["arceuus"]:
				variant = "convincing-the-five-houses-talking-to-lord-arceuus-talking-to-lord-arceuus-again"
			default:
				variant = "convincing-the-five-houses-talking-to-lord-arceuus"
			}
		}
	case akdKandurIDs[npcID]:
		variant = q.akdLeaderVariant(p, "hosidius",
			"the-houses-of-kourend-talking-to-lord-kandur-hosidius",
			"lord-hosidius-favour-talking-to-lord-hosidius",
			"lord-hosidius-favour-talking-to-lord-hosidius-talking-to-lord-hosidius-again",
			"convincing-the-five-houses-talking-to-lord-hosidius",
			"convincing-the-five-houses-talking-to-lord-hosidius-talking-to-lord-hosidius-again")
		if variant == "" && stage >= akdStageAccord && stage < akdStageArrest {
			variant = "the-new-royal-accord-talking-to-lord-hosidius"
		}
		if variant == "" && stage >= akdStageArrest && stage < akdStageComplete {
			variant = "the-new-royal-accord-talking-to-lord-hosidius-talking-to-lord-hosidius-again"
		}
	case akdVulcanaIDs[npcID]:
		// Lovakengj's convincing-again window opens one step early.
		if stage >= akdStageHouses && stage < akdStageLookout {
			variant = "the-houses-of-kourend-talking-to-lady-vulcana-lovakengj"
		} else if stage >= akdStageMeeting && stage < akdStageAccord {
			helped := q.helped(p, "lovakengj")
			switch {
			case helped >= akdHelpedDone:
				variant = "lady-lovakengj-s-favour-talking-to-lady-lovakengj-talking-to-lady-lovakengj-again"
			case helped >= akdHelpedStart["lovakengj"]+1:
				variant = "lady-lovakengj-s-favour-talking-to-lady-lovakengj"
			case helped >= akdHelpedStart["lovakengj"]-1:
				variant = "convincing-the-five-houses-talking-to-lady-lovakengj-talking-to-lady-lovakengj-again"
			default:
				variant = "convincing-the-five-houses-talking-to-lady-lovakengj"
			}
		}
	case akdShaunaIDs[npcID]:
		variant = q.akdLeaderVariant(p, "piscarilius",
			"the-houses-of-kourend-talking-to-lady-shauna-piscarilius",
			"lady-piscarilius-favour-talking-to-lady-piscarilius",
			"lady-piscarilius-favour-talking-to-lady-piscarilius-talking-to-lady-piscarilius-again",
			"convincing-the-five-houses-talking-to-lady-piscarilius",
			"convincing-the-five-houses-talking-to-lady-piscarilius-talking-to-lady-piscarilius-again")
	case akdShiroIDs[npcID]:
		if stage >= akdStageHouses && stage < akdStageLookout {
			variant = "the-houses-of-kourend-talking-to-lord-shiro-shayzien"
		} else if stage >= akdStageMeeting && stage < akdStageAccord {
			switch {
			case q.helped(p, "shayzien") >= akdHelpedDone:
				variant = "lord-shayzien-s-favour-talking-to-lord-shayzien-talking-to-lord-shayzien-again"
			case p81Has(p, akdJournalItem, 1):
				variant = "lord-shayzien-s-favour-talking-to-lord-shayzien"
			case q.helped(p, "shayzien") >= akdHelpedStart["shayzien"]:
				variant = "convincing-the-five-houses-talking-to-lord-shayzien-talking-to-lord-shayzien-again"
			default:
				variant = "convincing-the-five-houses-talking-to-lord-shayzien"
			}
		}
	case npcID == 8602 || npcID == 8603 || npcID == 8604: // Tasakaal
		if stage >= akdStageMeeting && stage < akdStageAccord {
			helped := q.helped(p, "arceuus")
			switch {
			case p81Has(p, akdSulphurPotionItem, 1):
				variant = "lord-arceuus-favour-speaking-to-the-tasaskaal-after-making-the-potion"
			case helped >= akdHelpedStart["arceuus"]+2 && !p81Has(p, akdShieldingItem, 1):
				variant = "lord-arceuus-favour-speaking-to-the-tasaskaal-after-making-the-potion-speaking-to-the-tasaskaal-if-the-potion-is-lost"
			case helped <= akdHelpedStart["arceuus"]:
				variant = "lord-arceuus-favour-speaking-to-the-tasakaal"
			default:
				variant = "lord-arceuus-favour-speaking-to-the-tasakaal-speaking-to-the-tasaskaal-again"
			}
		}
	case akdAsterosIDs[npcID]:
		if stage >= akdStageComplete {
			page = akdAsterosPage
			if akdCount(p, akdAsterosMetAttr) != 0 {
				variant = "standard-dialogue-after-completing-a-kingdom-divided-subsequent-times"
			} else {
				variant = "standard-dialogue-after-completing-a-kingdom-divided-first-time"
			}
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(page, variant)
}

// ---- conditions ----

func (q *aKingdomDivided) conditionAnswer(p *game.Player, stepID string) (bool, bool) {
	switch stepID {
	case "TSrl_5":
		return !q.meetsRequirements(p), true
	case "XbjdFE":
		return q.meetsRequirements(p), true
	case "_Vitw1", "UjYANw", "ozExts":
		return !p81Has(p, akdMemoirItem, 1), true
	case "7v1NB0", "xgb3ZY":
		return p81Has(p, akdMemoirItem, 1), true
	case "ljMJ1O":
		return !(p81Has(p, akdMoltenGlassItem, 1) && p81Has(p, akdDarkEssenceItem, 1)), true
	case "j5_KeL":
		return p81Has(p, akdMoltenGlassItem, 1) && p81Has(p, akdDarkEssenceItem, 1), true
	case "AmPebY":
		return !q.questStarted(p, "client_of_kourend"), true
	case "9d4A3N":
		return !q.questStarted(p, "the_queen_of_thieves"), true
	case "yg-nvl":
		return !q.questStarted(p, "the_depths_of_despair"), true
	case "7C7nBW":
		return !q.questStarted(p, "tale_of_the_righteous"), true
	case "oOLDA1":
		return !q.questStarted(p, "the_forsaken_tower"), true
	case "5i_8x1":
		return !q.questStarted(p, "the_ascent_of_arceuus"), true
	case "B9iIjK":
		return !q.questStarted(p, "a_kingdom_divided"), true
	case "yydNAu":
		for _, key := range []string{"client_of_kourend", "the_queen_of_thieves", "the_depths_of_despair", "tale_of_the_righteous", "the_forsaken_tower", "the_ascent_of_arceuus"} {
			if !k132aQuestComplete(q.rt, p, key) {
				return false, true
			}
		}
		return true, true
	case "IB9NlH", "k0ZSJE", "pgLfyl":
		return akdRespawn(p) != akdRespawnKourend, true
	case "3vRQ9o", "nzefy4", "1jpzwD":
		return akdRespawn(p) == akdRespawnKourend, true
	}
	return false, false
}

func (q *aKingdomDivided) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if answer, ok := q.conditionAnswer(event.Player, event.StepID); ok {
		return p81Answer(answer)
	}
	return nil
}

// akdStripUnavailable drops empty unavailable markers the
// wiki dump leaves where a collapsible template sat.
func akdStripUnavailable(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, 0, len(steps))
	for _, step := range steps {
		if step.Type == "unavailable" && strings.TrimSpace(step.Text) == "" {
			continue
		}
		copyStep := step
		if step.Steps != nil {
			copyStep.Steps = akdStripUnavailable(step.Steps)
		}
		if step.Options != nil {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for i, option := range step.Options {
				options[i] = option
				options[i].Steps = akdStripUnavailable(option.Steps)
			}
			copyStep.Options = options
		}
		out = append(out, copyStep)
	}
	return out
}

// akdInlineConditions resolves the prose conditions this
// quest owns inside the steps it plays (first true wins,
// else the first unanswerable branch plays unchanged), and
// applies Asteros' respawn toggles.
func (q *aKingdomDivided) akdInlineConditions(p *game.Player, steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, 0, len(steps))
	for i := 0; i < len(steps); i++ {
		step := steps[i]
		if step.Type != "condition" {
			copyStep := step
			if step.Steps != nil {
				copyStep.Steps = q.akdInlineConditions(p, step.Steps)
			}
			if step.Options != nil {
				options := make([]definition.DialogueOptionStep, len(step.Options))
				for j, option := range step.Options {
					options[j] = option
					options[j].Steps = q.akdInlineConditions(p, option.Steps)
				}
				copyStep.Options = options
			}
			out = append(out, copyStep)
			continue
		}
		run := []definition.DialogueStep{step}
		for i+1 < len(steps) && steps[i+1].Type == "condition" {
			i++
			run = append(run, steps[i])
		}
		var chosen *definition.DialogueStep
		for j := range run {
			if answer, ok := q.conditionAnswer(p, run[j].ID); ok && answer {
				chosen = &run[j]
				break
			}
		}
		if chosen == nil {
			for j := range run {
				if _, ok := q.conditionAnswer(p, run[j].ID); !ok {
					chosen = &run[j]
					break
				}
			}
		}
		if chosen == nil {
			continue
		}
		if chosen.ID == "pgLfyl" {
			p.SetAttribute(akdRespawnAttr, akdRespawnKourend)
		}
		if chosen.ID == "1jpzwD" {
			p.SetAttribute(akdRespawnAttr, "")
		}
		out = append(out, q.akdInlineConditions(p, chosen.Steps)...)
	}
	return out
}

func (q *aKingdomDivided) play(p *game.Player, npcID int, variant string) bool {
	return q.playPage(p, npcID, akdPage, variant)
}

func (q *aKingdomDivided) playPage(p *game.Player, npcID int, page, variant string) bool {
	if variant == "" {
		return false
	}
	return q.rt.startTranscriptSelect(p, npcID, page, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return q.akdInlineConditions(p, akdStripUnavailable(steps))
		})
}

// ---- talk router ----

func akdIsStoryNPC(npcID int) bool {
	return akdMartinIDs[npcID] || akdFulloreIDs[npcID] || akdTomasIDs[npcID] ||
		npcID == akdFuggyNPC || akdHerbertIDs[npcID] || npcID == akdArcheioNPC ||
		akdIstoriaIDs[npcID] || akdOrsonIDs[npcID] || akdKahtIDs[npcID] ||
		akdDiscipleIDs[npcID] || akdMoriIDs[npcID] || akdJorraIDs[npcID] ||
		akdPhileasIDs[npcID] || akdTrobinIDs[npcID] || akdKandurIDs[npcID] ||
		akdVulcanaIDs[npcID] || akdShaunaIDs[npcID] || akdShiroIDs[npcID] ||
		akdAsterosIDs[npcID]
}

func (q *aKingdomDivided) handleTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !akdIsStoryNPC(event.NpcID) {
		return false
	}
	if event.ClickType != 0 && event.ClickType != 1 {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, q.stageOf(event.Player)
	switch {
	case akdMartinIDs[npcID]:
		variant := q.martinVariant(p)
		if variant == "" {
			return false
		}
		if stage == akdStageSettlement {
			q.setStage(p, akdStageAssassin)
			q.spawnAssassin(p, akdAssassinSettleNPC, 1541, 3893)
			p.SendMessage("An assassin bursts from the ruins!")
		} else if stage == akdStageAssassinDead {
			q.setStage(p, akdStageIce)
			p.SendMessage("The ice chunks south-west of Martin look suspicious. Melt them with a fire spell.")
		}
		event.Handled = true
		q.play(p, akdMartinNPC, variant)
		return true
	case akdFulloreIDs[npcID]:
		if stage >= akdStageComplete {
			event.Handled = true
			q.handleFullorePostQuest(p, npcID)
			return true
		}
		variant := q.fulloreVariant(p, npcID)
		if variant == "" {
			return false
		}
		event.Handled = true
		q.play(p, akdFulloreNPC, variant)
		return true
	case akdAsterosIDs[npcID]:
		if stage < akdStageComplete {
			return false
		}
		event.Handled = true
		variant := "standard-dialogue-after-completing-a-kingdom-divided-subsequent-times"
		if akdCount(p, akdAsterosMetAttr) == 0 {
			variant = "standard-dialogue-after-completing-a-kingdom-divided-first-time"
		}
		q.playPage(p, akdAsterosNPC, akdAsterosPage, variant)
		p.SetAttribute(akdAsterosMetAttr, 1)
		pogSendVarbit(p, 12304, 1)
		return true
	case akdTomasIDs[npcID]:
		if stage != akdStageHouse {
			return false
		}
		event.Handled = true
		q.play(p, akdTomasTalkNPC, "the-disgraced-councillor-s-escape-talking-to-tomas-lawry")
		return true
	case npcID == akdFuggyNPC:
		if stage < akdStageFulloreTown || stage >= akdStageJudgeDead {
			return false
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if choice != nil {
			q.play(p, npcID, choice.Variant)
		}
		return true
	case akdHerbertIDs[npcID]:
		if stage < akdStageFuggy || stage >= akdStageJudgeDead {
			return false
		}
		event.Handled = true
		q.play(p, akdHerbertTalkNPC, "the-disgraced-councillor-s-escape-talking-to-cabin-boy-herbert")
		return true
	case npcID == akdArcheioNPC || akdIstoriaIDs[npcID]:
		return false
	case akdOrsonIDs[npcID]:
		if stage < akdStageBasement || stage >= akdStageHouses {
			return false
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: akdOrsonTalkNPC})
		if choice != nil {
			q.play(p, akdOrsonTalkNPC, choice.Variant)
		}
		return true
	case akdKahtIDs[npcID]:
		if stage < akdStageOrson || stage >= akdStageXamphur {
			return false
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: akdKahtNPC})
		if choice != nil {
			q.play(p, akdKahtNPC, choice.Variant)
		}
		return true
	case akdDiscipleIDs[npcID]:
		if stage < akdStageMeeting || stage >= akdStageAccord || !p81Has(p, akdNullifierItem, 1) {
			return false
		}
		event.Handled = true
		q.play(p, 7669, "lady-piscarilius-favour-entering-the-chasm-of-fire")
		return true
	case akdMoriIDs[npcID]:
		if stage < akdStageMeeting || stage >= akdStageAccord || !q.recruited(p, "piscarilius") {
			return false
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: akdMoriNPC})
		if choice != nil {
			q.play(p, akdMoriNPC, choice.Variant)
		}
		return true
	case akdJorraIDs[npcID]:
		if stage < akdStageMeeting || stage >= akdStageAccord {
			return false
		}
		if akdCount(p, akdJorraTaskAttr) == 0 && q.helped(p, "lovakengj") < akdHelpedStart["lovakengj"] {
			event.Handled = true
			p.SendMessage("You have no reason to talk to Jorra yet.")
			return true
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: akdJorraTalkNPC})
		if choice != nil {
			q.play(p, akdJorraTalkNPC, choice.Variant)
		}
		return true
	case akdPhileasIDs[npcID]:
		if stage < akdStageMeeting || stage >= akdStageAccord || q.helped(p, "hosidius") < akdHelpedStart["hosidius"] {
			return false
		}
		event.Handled = true
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: akdPhileasNPC})
		if choice != nil {
			q.play(p, akdPhileasNPC, choice.Variant)
		}
		return true
	case akdTrobinIDs[npcID] || akdKandurIDs[npcID] || akdVulcanaIDs[npcID] ||
		akdShaunaIDs[npcID] || akdShiroIDs[npcID]:
		choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if choice == nil {
			return false
		}
		event.Handled = true
		q.play(p, npcID, choice.Variant)
		return true
	}
	return false
}

// handleFullorePostQuest hands out the Book of the Dead
// and the two antique lamps (reclaimable until rubbed).
func (q *aKingdomDivided) handleFullorePostQuest(p *game.Player, npcID int) {
	q.playPage(p, npcID, akdFullorePage, "standard-dialogue-after-completing-a-kingdom-divided")
	if akdOwned(p, akdBookItem) == 0 {
		akdGive(p, akdBookItem, "Lydia gives you the Book of the Dead.")
	}
	if q.quest.ExperienceWithheld(p) {
		return
	}
	claimed := akdCount(p, akdLampsAttr) + akdOwned(p, akdLampItem)
	for claimed < akdLampClaims {
		if !akdGive(p, akdLampItem, "") {
			break
		}
		claimed++
		if claimed == 1 {
			p.SendMessage("Lydia gives you an antique lamp. Rub it to claim 10,000 experience in a skill level 40 or above.")
		} else {
			p.SendMessage("Lydia gives you a second antique lamp.")
		}
	}
}

// ---- dialogue events ----

func (q *aKingdomDivided) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == "pgLfyl" {
		event.Player.SetAttribute(akdRespawnAttr, akdRespawnKourend)
	}
	if event.StepID == "1jpzwD" {
		event.Player.SetAttribute(akdRespawnAttr, "")
	}
}

var (
	akdShipChoice        = regexp.MustCompile(`(?i)Ship|which`)
	akdCouncillorChoice  = regexp.MustCompile(`(?i)looking for a councillor`)
	akdSeeSoonChoice     = regexp.MustCompile(`(?i)Alright\. I'll see you soon\.`)
	akdLookAroundChoice  = regexp.MustCompile(`(?i)I'll have a look around`)
	akdHelpVulcanaChoice = regexp.MustCompile(`(?i)help with Lady Lovakengj`)
	akdEvilChoice        = regexp.MustCompile(`(?i)Evil only triumphs`)
)

func (q *aKingdomDivided) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option, stage := event.Player, event.NPCID, event.Option, q.stageOf(event.Player)
	switch {
	case akdMartinIDs[npcID] && option == "Yes." && stage <= 0 && q.meetsRequirements(p):
		q.setStage(p, akdStageStarted)
		p.SendMessage("You agree to help Martin Holt investigate the disappearance of Councillor Hughes.")
	case akdFulloreIDs[npcID] && option == "Let's get going." && stage < akdStageHouse:
		p81Move(p, game.Location{X: 1677, Y: 3686, Z: 0})
		q.setStage(p, akdStageHouse)
		p.SendMessage("Commander Fullore leads you to Councillor Hughes' house.")
	case npcID == akdFuggyNPC && akdShipChoice.MatchString(option):
		p.SetAttribute(akdFuggyAttr, 1)
		if stage < akdStageFuggy {
			q.setStage(p, akdStageFuggy)
		}
	case akdHerbertIDs[npcID] && akdCouncillorChoice.MatchString(option):
		p.SetAttribute(akdHerbertAttr, 1)
	case akdMartinIDs[npcID] && akdSeeSoonChoice.MatchString(option):
		if stage >= akdStageForthosNote && stage < akdStageSettlement && akdCount(p, akdForthosNoteAttr) != 0 {
			q.setStage(p, akdStageSettlement)
			p.SendMessage("Meet Martin at the Settlement Ruins, south-west of Wintertodt.")
		} else if stage >= akdStageAssassinDead && stage < akdStageFaun && akdCount(p, akdSettleNoteAttr) != 0 {
			q.setStage(p, akdStageFaun)
			p.SendMessage("Meet Martin at The Legless Faun in southern Port Piscarilius.")
		}
	case akdMartinIDs[npcID] && akdLookAroundChoice.MatchString(option) && stage == akdStageFaun:
		q.setStage(p, akdStageFaunPanel)
	case akdFulloreIDs[npcID] && stage >= akdStageMeeting && stage < akdStageAccord && akdHelpVulcanaChoice.MatchString(option):
		q.setHelped(p, "lovakengj", akdHelpedStart["lovakengj"])
		p.SendMessage("Fullore suggests speaking to Martin Holt, imprisoned in Shayzien.")
	case akdJorraIDs[npcID] && akdEvilChoice.MatchString(option):
		p.SetAttribute(akdJorraTaskAttr, 1)
		q.setHelped(p, "lovakengj", akdHelpedStart["lovakengj"])
		q.spawnAssassin(p, akdAssassinShayNPC, 1496, 3554)
		p.SendMessage("You speak the passphrase. An assassin leaps from the shadows!")
	}
}

func (q *aKingdomDivided) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text, stage := event.Player, event.NPCID, event.Text, q.stageOf(event.Player)
	if strings.Contains(text, "[player name]") {
		text = strings.ReplaceAll(text, "[player name]", p.GetDisplayName())
		event.Text = text
	}
	if stage >= akdStageHouses && stage < akdStageMeeting {
		switch {
		case akdTrobinIDs[npcID] && strings.Contains(text, "I will join you there soon"):
			q.markRecruited(p, "arceuus")
			return
		case akdKandurIDs[npcID] && strings.Contains(text, "I will depart for Xeric's Lookout shortly"):
			q.markRecruited(p, "hosidius")
			return
		case akdVulcanaIDs[npcID] && strings.Contains(text, "I will come at once, but first"):
			q.markRecruited(p, "lovakengj")
			return
		case akdShaunaIDs[npcID] && strings.Contains(text, "you will seriously regret it"):
			q.markRecruited(p, "piscarilius")
			return
		case akdShiroIDs[npcID] && strings.Contains(text, "I will depart soon"):
			q.markRecruited(p, "shayzien")
			return
		}
	}
	switch {
	case akdMartinIDs[npcID]:
		switch {
		case strings.Contains(text, "We should split up. The Council could be watching us") && stage >= akdStageNoteRead && stage < akdStageForthos:
			q.setStage(p, akdStageForthos)
			p.SendMessage("You agree to meet Martin at the Forthos Ruins, north-east of the Woodcutting Guild.")
		case strings.Contains(text, "Talk to Archeio in the Arceuus Library") && stage < akdStageArchive:
			q.setStage(p, akdStageArchive)
		case strings.Contains(text, "I'll see you soon"):
			if stage >= akdStageForthosNote && stage < akdStageSettlement {
				q.setStage(p, akdStageSettlement)
				p.SendMessage("Meet Martin at the Settlement Ruins, south-west of Wintertodt.")
			} else if stage >= akdStageSettleDone && stage < akdStageFaun {
				q.setStage(p, akdStageFaun)
				p.SendMessage("Meet Martin at The Legless Faun in southern Port Piscarilius.")
			}
		case strings.Contains(text, "Evil only triumphs when the good do nothing") && stage >= akdStageMeeting && stage < akdStageAccord:
			p.SetAttribute(akdPrisonAttr, 1)
		case strings.Contains(text, "Rose can take her rightful place on the throne.") && stage >= akdStageMeeting && stage < akdStageAccord:
			q.markRecruited(p, "hosidius")
		}
	case akdFulloreIDs[npcID]:
		switch {
		case strings.Contains(text, "It's the pub in Lovakengj, north west of here.") && stage < akdStageFulloreTown:
			q.setStage(p, akdStageFulloreTown)
			p.SendMessage("The Deeper Lode is the pub in Lovakengj, north-west of Kingstown.")
		case strings.Contains(text, "Rose. If she's still alive, then she's the key to the truth."):
			q.advance(p, akdStageFulloreOut)
		}
	case npcID == akdFuggyNPC && strings.Contains(text, "catching a ship at Port Piscarilius"):
		p.SetAttribute(akdFuggyAttr, 1)
		if stage < akdStageFuggy {
			q.setStage(p, akdStageFuggy)
			p.SendMessage("Sophia booked passage on Veos' ship in Port Piscarilius.")
		}
	case akdHerbertIDs[npcID] && strings.Contains(text, "Now, in the name of Yama, let us begin."):
		if stage < akdStageJudge {
			q.setStage(p, akdStageJudge)
			q.spawnJudge(p)
			p.SendMessage("The Judge of Yama attacks! It is immune to magic and ranged - use melee.")
		}
	case akdKahtIDs[npcID]:
		if strings.Contains(text, "lassst egg") && stage < akdStageEgg {
			p.SetAttribute(akdKahtAttr, 1)
			q.setStage(p, akdStageEgg)
			p.SendMessage("Search the lizardman egg piles south-west of the temple, across the stone bridge.")
		}
	case akdMoriIDs[npcID]:
		if strings.Contains(text, "molten glass") && strings.Contains(text, "dark essence block") && stage >= akdStageMeeting &&
			p81Has(p, akdMoltenGlassItem, 1) && p81Has(p, akdDarkEssenceItem, 1) {
			akdTake(p, akdMoltenGlassItem)
			akdTake(p, akdDarkEssenceItem)
			akdGive(p, akdNullifierItem, "Mori gives you a dark nullifier. Plant it in the Chasm of Fire.")
			q.setHelped(p, "piscarilius", akdHelpedStart["piscarilius"])
		}
	case akdTrobinIDs[npcID] && stage >= akdStageMeeting && stage < akdStageAccord:
		switch {
		case strings.Contains(text, "the Tasakaal at Mount Karuulm") && q.helped(p, "arceuus") < akdHelpedStart["arceuus"]:
			if !p81Has(p, akdRedirectorItem, 1) {
				akdGive(p, akdRedirectorItem, "")
			}
			q.setHelped(p, "arceuus", akdHelpedStart["arceuus"])
		case strings.Contains(text, "I will. While I have no desire to rule myself"):
			q.setHelped(p, "arceuus", akdHelpedDone)
		}
	case akdKandurIDs[npcID]:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			switch {
			case strings.Contains(text, "I can go and take a look around this camp") && q.helped(p, "hosidius") < akdHelpedStart["hosidius"]:
				q.setHelped(p, "hosidius", akdHelpedStart["hosidius"])
			case strings.Contains(text, "King Shayzien VII's journal") && q.helped(p, "hosidius") >= akdHelpedStart["hosidius"]+1:
				q.setHelped(p, "hosidius", akdHelpedDone)
			}
		} else if stage >= akdStageAccord && stage < akdStageArrest &&
			strings.Contains(text, "You should speak with Commander Fullore") {
			p.SetAttribute(akdKandurAttr, 1)
		}
	case akdVulcanaIDs[npcID] && stage >= akdStageMeeting && stage < akdStageAccord:
		switch {
		case strings.Contains(text, "Let me chat to Commander Fullore about this") && q.helped(p, "lovakengj") < akdHelpedStart["lovakengj"]-1:
			q.setHelped(p, "lovakengj", akdHelpedStart["lovakengj"]-1)
		case strings.Contains(text, "sign the accord"):
			q.setHelped(p, "lovakengj", akdHelpedDone)
			p.SendMessage("Lady Lovakengj agrees to sign the new accord.")
		}
	case akdShaunaIDs[npcID] && stage >= akdStageMeeting && stage < akdStageAccord:
		switch {
		case strings.Contains(text, "Mori") && q.helped(p, "piscarilius") < akdHelpedStart["piscarilius"]:
			q.markRecruited(p, "piscarilius")
		case strings.Contains(text, "still a stupid idea"):
			q.setHelped(p, "piscarilius", akdHelpedDone)
		}
	case akdShiroIDs[npcID] && stage >= akdStageMeeting && stage < akdStageAccord:
		if strings.Contains(text, "private office") {
			q.setHelped(p, "shayzien", akdHelpedStart["shayzien"])
			p.SendMessage("The journal is hidden in Lord Hosidius' private office at the Hosidius Vinery.")
		}
	default:
		if strings.Contains(text, "I name this declaration Rose's Accord.") {
			q.advance(p, akdStageAccord)
		}
	}
}

func (q *aKingdomDivided) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	switch event.StepID {
	case "8TtRNo": // Asteros replaces a lost A Dark Disposition
		if !p81Has(p, akdMemoirItem, 1) {
			akdGive(p, akdMemoirItem, "Asteros gives you a replacement page.")
		}
	case "NJKmeD": // Tomas departs for Mount Quidamortem
		pogSendVarbit(p, akdVarbitTomasLie, 1)
		p.SendMessage("Tomas sets off for Mount Quidamortem, none the wiser.")
	case "m0I43E": // diary handed to Martin
		akdTake(p, akdDiaryItem)
	case "b__Eq6": // Martin gives you the note
		event.Handled = true
		q.setStage(p, akdStageNote)
		if !p81Has(p, akdNoteItems[0], 1) {
			q.giveNote(p, 0, "Martin gives you a note he found hidden in the diary's cover.")
		}
	case "l6apnj": // Martin is taken away
		q.setStage(p, akdStageShack)
		p.SendMessage("Martin is arrested by Tomas Lawry. Read the note - it points to a shack west of fairy ring CIR.")
	case "I2Qmi5": // basement cutscene ends
		q.setStage(p, akdStageOrson)
		p.SendMessage("You leave Orson and Rose. Head to the Lizardman Temple in Molch.")
	case "fJgRkX":
		akdTake(p, akdEggItem)
	case "q_znuf":
		event.Handled = true
		if akdGive(p, akdDampKeyItem, "Kaht B'alam gives you a damp key.") {
			q.setStage(p, akdStageKey)
		}
	case "ffoI7M":
		if !p81Has(p, akdResearchItem, 1) {
			akdGive(p, akdResearchItem, "You take a research note from the table.")
		}
	case "WVk15p": // funeral cutscene begins
		p.SetAttribute(akdFuneralAttr, 1)
		pogSendVarbit(p, akdVarbitFuneral, 1)
		q.setStage(p, akdStageHouses)
		p.SendMessage("You and Fullore bury Rose. Gather the five House leaders and send them to Xeric's Lookout.")
	case "NNKsTw":
		q.setStage(p, akdStageMeeting)
		p.SendMessage("The five leaders have gathered. Speak to each of them at the lookout.")
	case "k3QL50":
		q.advance(p, akdStageAccord)
	case "1V4vkQ":
		if stage >= akdStageAccord {
			q.setStage(p, akdStageArrest)
		}
	case "C4IzdV":
		if stage >= akdStageArrest {
			q.setStage(p, akdStageCoronation)
		}
	case "ba1Q60": // Congratulations! Quest complete!
		event.Handled = true
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
			q.syncStageVarbits(p)
			q.syncStoryNpcs(p)
		}
	case "UrYt0S":
		event.Handled = true
		if akdGive(p, akdDeclarationItem, "Jorra gives you a declaration from the Kourend Council.") {
			p.SetAttribute(akdJorraDoneAttr, 1)
			q.setHelped(p, "lovakengj", akdHelpedStart["lovakengj"]+1)
			p.SendMessage("Read the declaration, then show it to Lady Lovakengj.")
		}
	case "imB3VC":
		akdTake(p, akdDeclarationItem)
		q.setHelped(p, "lovakengj", akdHelpedDone)
	case "oVzVj1":
		if akdTake(p, akdJournalItem) {
			q.setHelped(p, "shayzien", akdHelpedDone)
		}
	case "nZUFpX":
		q.setHelped(p, "arceuus", akdHelpedStart["arceuus"]+1)
		p.SendMessage("Use volcanic sulphur on a defence potion ((3) or (4)), then speak to the Tasakaal again.")
	case "FiTFVv":
		if akdTake(p, akdSulphurPotionItem) {
			akdGive(p, akdShieldingItem, "The Tasakaal enchant your potion into a shielding potion.")
		}
		q.setHelped(p, "arceuus", akdHelpedStart["arceuus"]+2)
		p.SendMessage("Pour the shielding potion on the Doors of Dinh at the Wintertodt Camp.")
	case "Tro_e8":
		if !p81Has(p, akdShieldingItem, 1) {
			akdGive(p, akdShieldingItem, "The Tasakaal replace your lost shielding potion.")
		}
		q.setHelped(p, "arceuus", akdHelpedStart["arceuus"]+2)
	case "0nbQ54", "D_G41B":
		if !p81Has(p, akdRedirectorItem, 1) {
			akdGive(p, akdRedirectorItem, "")
		}
		q.setHelped(p, "arceuus", akdHelpedStart["arceuus"])
	case "plj3LC", "K21EBD":
		akdTake(p, akdMoltenGlassItem)
		akdTake(p, akdDarkEssenceItem)
	case "Ixqm1f", "gDPQYV", "pbYYih":
		if !p81Has(p, akdNullifierItem, 1) {
			akdGive(p, akdNullifierItem, "")
		}
		q.setHelped(p, "piscarilius", akdHelpedStart["piscarilius"])
	case "jmDwK4": // you wake in the forest
		event.Handled = true
		akdTake(p, akdNullifierItem)
		q.setHelped(p, "piscarilius", akdHelpedStart["piscarilius"]+1)
		p81Move(p, game.Location{X: 1404, Y: 3660, Z: 0})
		p.SendMessage("You wake up in the forest south of the chasm, believing the nullifier was planted.")
	}
}

// ---- tracked spawns, fights, deaths ----

func (q *aKingdomDivided) trackedFor(p *game.Player) map[string]*game.NPC {
	tracked := q.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		q.tracked[p] = tracked
	}
	return tracked
}

func (q *aKingdomDivided) ensureNPC(p *game.Player, key string, npcID int, loc game.Location) *game.NPC {
	tracked := q.trackedFor(p)
	if existing := tracked[key]; existing != nil && existing.IsRegistered() && existing.CurrentHitpoints() > 0 {
		return existing
	}
	npc := p81SpawnOwner(q.api, npcID, loc, p)
	if npc != nil {
		npc.SetSkipDefaultRespawn(true)
		tracked[key] = npc
	}
	return npc
}

func (q *aKingdomDivided) removeNPC(p *game.Player, key string) {
	tracked := q.tracked[p]
	if tracked == nil || tracked[key] == nil {
		return
	}
	q.api.RemoveNpc(tracked[key])
	delete(tracked, key)
}

func (q *aKingdomDivided) clearNPCs(p *game.Player) {
	for key := range q.tracked[p] {
		q.removeNPC(p, key)
	}
	delete(q.tracked, p)
}

func (q *aKingdomDivided) worldHasNPCNear(id, x, y, z, radius int) bool {
	if q.rt.npcsFunc == nil {
		return false
	}
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || npc.ID != id {
			continue
		}
		loc := npc.Location()
		dx, dy := loc.X-x, loc.Y-y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= radius && dy <= radius && loc.Z == z {
			return true
		}
	}
	return false
}

func (q *aKingdomDivided) spawnJudge(p *game.Player) {
	loc := p.Location()
	x := loc.X - 1
	if x < 0 {
		x = 0
	}
	q.ensureNPC(p, "judge", akdJudgeNPC, game.Location{X: x, Y: loc.Y, Z: loc.Z})
}

func (q *aKingdomDivided) spawnAssassin(p *game.Player, id, x, y int) {
	key := "assassin-settlement"
	if id == akdAssassinShayNPC {
		key = "assassin-shayzien"
	}
	q.ensureNPC(p, key, id, game.Location{X: x, Y: y, Z: 0})
}

// syncStoryNpcs keeps the owner-only story spawns the world
// does not place: Lord Hosidius in the lookout basement
// (transform goes null at 145), plus resumable Judge and
// Xamphur fights.
func (q *aKingdomDivided) syncStoryNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := q.stageOf(p)
	if stage >= akdStageArrest && stage < akdStageComplete {
		if q.tracked[p]["kandur-basement"] == nil &&
			!q.worldHasNPCNear(akdKandurBasementNPC, 1568, 9955, 0, 12) {
			q.ensureNPC(p, "kandur-basement", akdKandurBasementNPC, game.Location{X: 1568, Y: 9955, Z: 0})
		}
	} else {
		q.removeNPC(p, "kandur-basement")
	}
	if stage == akdStageJudge {
		q.spawnJudge(p)
	} else {
		q.removeNPC(p, "judge")
	}
	if stage == akdStageXamphur {
		q.ensureNPC(p, "xamphur", akdXamphurNPC, game.Location{X: 3031, Y: 5938, Z: 0})
	} else {
		q.removeNPC(p, "xamphur")
	}
	if stage != akdStageMeeting && stage != akdStageAccord {
		q.removeNPC(p, "warlord")
	}
}

// syncStageVarbits drives the cache-transform varbits the
// world NPCs read (Tomas at the castle, Shauna unmasked,
// Orson at the lookout).
func (q *aKingdomDivided) syncStageVarbits(p *game.Player) {
	stage := q.stageOf(p)
	tomas := 0
	if stage == akdStageHouse {
		tomas = 2
	}
	pogSendVarbit(p, akdVarbitTomasLoc, tomas)
	appearance := 0
	if stage >= akdStageHouses || k132aQuestStage(q.rt, p, "the_queen_of_thieves") >= 8 {
		appearance = 1
	}
	if sender := akdSenderOf(p); sender != nil && sender.GetVarbit(akdVarbitQueenVis) > appearance {
		appearance = sender.GetVarbit(akdVarbitQueenVis)
	}
	pogSendVarbit(p, akdVarbitQueenVis, appearance)
	orson := 0
	if stage >= akdStageMeeting && stage < akdStageAccord {
		orson = 1
	}
	pogSendVarbit(p, akdVarbitOrsonLookout, orson)
}

func (q *aKingdomDivided) sendProgressVarbits(p *game.Player) {
	for _, house := range akdHouses {
		pogSendVarbit(p, akdRecruitVarbits[house], boolInt(q.recruited(p, house)))
		pogSendVarbit(p, akdHelpedVarbits[house], q.helped(p, house))
	}
	pogSendVarbit(p, akdVarbitFuneral, boolInt(akdCount(p, akdFuneralAttr) != 0))
	q.syncStageVarbits(p)
}

// handleBossProtection zeroes the styles the bosses pray
// against (no NPC prayer setter exists in Go; see header).
func (q *aKingdomDivided) handleBossProtection(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	blocked := (npc.ContentID() == akdJudgeNPC &&
		(event.CombatType == plugins.CombatTypeMagic || event.CombatType == plugins.CombatTypeRanged)) ||
		(npc.ContentID() == akdXamphurNPC && event.CombatType == plugins.CombatTypeMagic)
	if blocked {
		if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
			damage.SetDamage(0)
		}
	}
}

func (q *aKingdomDivided) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, stage := event.Killer, q.stageOf(event.Killer)
	switch event.NpcID {
	case akdJudgeNPC:
		q.removeNPC(p, "judge")
		if stage >= akdStageJudge && stage < akdStageJudgeDead {
			q.setStage(p, akdStageJudgeDead)
			pogSendVarbit(p, akdVarbitDemon, 1)
			p.SendMessage("The Judge of Yama is defeated. Councillor Andrews will want to hear of this.")
			p81Move(p, game.Location{X: 1634, Y: 3684, Z: 0})
		}
	case akdAssassinSettleNPC:
		if stage >= akdStageAssassin && stage < akdStageAssassinDead {
			q.removeNPC(p, "assassin-settlement")
			q.setStage(p, akdStageAssassinDead)
			p.SendMessage("The assassin is dead. Search the melted ice chunks, then the panel.")
		}
	case akdAssassinShayNPC:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			q.removeNPC(p, "assassin-shayzien")
			p.SetAttribute(akdJorraDoneAttr, 1)
			p.SendMessage("The assassin is dead. Speak to Jorra again.")
		}
	case akdXamphurNPC:
		if stage >= akdStageXamphur && stage < akdStageTable {
			q.removeNPC(p, "xamphur")
			q.setStage(p, akdStageTable)
			p.SendMessage("Xamphur is defeated. Search the table in the north of the room.")
		}
	case akdWarlordNPC:
		if stage >= akdStageMeeting && stage < akdStageAccord {
			q.removeNPC(p, "warlord")
			q.setHelped(p, "hosidius", akdHelpedStart["hosidius"]+1)
			p.SendMessage("The Barbarian Warlord is dead. Speak to Phileas.")
		}
	case akdBruteNPC:
		q.removeNPC(p, "egg-brute")
		p.SendMessage("The lizardman brute is dead. Search the egg pile again.")
	}
}

// ---- objects ----

func (q *aKingdomDivided) searchHughesObject(p *game.Player, objectID int) {
	if q.stageOf(p) != akdStageHouse {
		p.SendMessage("You have no reason to search through this.")
		return
	}
	clue, ok := akdHughesObjects[objectID]
	if !ok {
		return
	}
	if akdBit(p, akdCluesAttr, clue.slot) {
		p.SendMessage("You have already searched this.")
		return
	}
	akdSetBit(p, akdCluesAttr, clue.slot)
	if clue.varbit != 0 {
		pogSendVarbit(p, clue.varbit, 1)
	}
	if clue.slot == 7 {
		akdGive(p, akdReceiptItem, "You search the drawers and find a receipt. There is an order for a bed at The Deeper Lode.")
		p.SendMessage("Read the receipt, then tell Tomas Lawry what you found.")
		return
	}
	if clue.item != 0 {
		akdGive(p, clue.item, "You search "+clue.name+" and find something.")
		return
	}
	p.SendMessage("You search " + clue.name + " but find nothing useful.")
}

func (q *aKingdomDivided) searchArchiveDisplay(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageArchive || stage >= akdStageDiary {
		p.SendMessage("The display case is already empty.")
		return
	}
	if !p81Has(p, akdBluishKeyItem, 1) {
		p.SendMessage("The display case is locked. Istoria must have the key.")
		return
	}
	akdTake(p, akdBluishKeyItem)
	if akdGive(p, akdDiaryItem, "You unlock the display case and take Rose's diary.") {
		q.setStage(p, akdStageDiary)
		p.SendMessage("Take the diary to Martin Holt.")
	}
}

func (q *aKingdomDivided) cutVines(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageForthos || stage >= akdStageForthosNote {
		p.SendMessage("You have no reason to cut these vines.")
		return
	}
	if akdCount(p, akdVinesAttr) != 0 {
		p.SendMessage("The vines are already cut.")
		p81Move(p, game.Location{X: 1671, Y: 3579, Z: p.Location().Z})
		return
	}
	p.SetAttribute(akdVinesAttr, 1)
	p.SendMessage("You cut through the vines and squeeze into the hidden room.")
	p81Move(p, game.Location{X: 1671, Y: 3579, Z: p.Location().Z})
}

func (q *aKingdomDivided) searchStonePile(p *game.Player, tile game.Location) {
	stage := q.stageOf(p)
	if stage < akdStageForthos || stage >= akdStageForthosPanel {
		p.SendMessage("You search the stone pile but find nothing.")
		return
	}
	index := -1
	for i, entry := range akdStoneTiles {
		if entry.X == tile.X && entry.Y == tile.Y {
			index = i
		}
	}
	if index < 0 {
		return
	}
	if akdBit(p, akdStonePilesAttr, index) {
		p.SendMessage("You have already read this stone pile.")
		return
	}
	akdSetBit(p, akdStonePilesAttr, index)
	letters := []string{"R", "O", "S", "E"}
	p.SendMessage("The inscription reads: " + letters[index] + " - " + itoa(1+index) + ".")
	if akdCount(p, akdStonePilesAttr) == (1<<len(akdStoneTiles))-1 {
		p.SendMessage("The word ROSE is clear now. Check the panel behind the vines.")
	}
}

func (q *aKingdomDivided) checkForthosPanel(p *game.Player) {
	stage := q.stageOf(p)
	switch {
	case stage < akdStageForthos || stage >= akdStageForthosNote:
		p.SendMessage("The panel is closed and silent.")
	case stage >= akdStageForthosPanel:
		p.SendMessage("You have already taken the note.")
	case akdCount(p, akdVinesAttr) == 0:
		p.SendMessage("The panel is behind the vines to the south.")
	default:
		q.setStage(p, akdStageForthosPanel)
		if !p81Has(p, akdNoteItems[1], 1) {
			q.giveNote(p, 1, "You set the dials to ROSE. The panel opens and you take a note.")
		}
		p.SendMessage("Read the note, then talk to Martin.")
	}
}

func (q *aKingdomDivided) searchSettlementPanel(p *game.Player) {
	stage := q.stageOf(p)
	switch {
	case stage < akdStageSettlement || stage >= akdStageFaun:
		p.SendMessage("The panel is sealed.")
	case stage >= akdStageSettlePanel:
		if akdCount(p, akdSettleNoteAttr) == 0 && !p81Has(p, akdNoteItems[2], 1) {
			q.giveNote(p, 2, "You take the note from the open panel.")
		} else {
			p.SendMessage("You have already taken the note.")
		}
	case !p81Has(p, akdColdKeyItem, 1):
		p.SendMessage("The panel needs a key. The ice chunks south-west of Martin look suspicious.")
	default:
		akdTake(p, akdColdKeyItem)
		q.setStage(p, akdStageSettlePanel)
		if q.giveNote(p, 2, "You unlock the panel and find a note.") {
			p.SetAttribute(akdSettleNoteAttr, 1)
			p.SendMessage("Read the note, then talk to Martin.")
		}
	}
}

func (q *aKingdomDivided) searchFaunPanel(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageFaun || stage >= akdStageFaunNote {
		p.SendMessage("The panel is closed.")
		return
	}
	if akdCount(p, akdFaunOrderAttr) == 0 {
		p.SetAttribute(akdFaunOrderAttr, 1)
		if stage < akdStageFaunPanel {
			q.setStage(p, akdStageFaunPanel)
		}
		p.SendMessage("The panel names the cities in order: Lovakengj, Arceuus, Shayzien, Hosidius, Piscarilius. Press the matching statues below.")
		return
	}
	if akdCount(p, akdStatuesAttr) < 5 {
		p.SendMessage("You must press the five statues in the order shown first.")
		return
	}
	if !p81Has(p, akdNoteItems[3], 1) {
		q.giveNote(p, 3, "Something clicks. You climb back up and take the final note from the panel.")
	}
	q.setStage(p, akdStageFaunNote)
	q.play(p, akdMartinNPC, "kourend-s-last-princess-martin-s-arrest")
}

func (q *aKingdomDivided) pressStatue(p *game.Player, objectID int) {
	stage := q.stageOf(p)
	if stage < akdStageFaunPanel || stage >= akdStageFaunNote {
		p.SendMessage("The statue is fixed in place.")
		return
	}
	pressed := akdCount(p, akdStatuesAttr)
	if pressed >= 5 {
		p.SendMessage("You have already pressed all five statues.")
		return
	}
	if akdStatueIDs[pressed] != objectID {
		if objectID == akdStatueIDs[0] {
			p.SetAttribute(akdStatuesAttr, 1)
			p.SendMessage("The first statue sinks with a click. (1/5)")
		} else {
			p.SetAttribute(akdStatuesAttr, 0)
			p.SendMessage("The statue doesn't move. The panel named the cities in a specific order.")
		}
		return
	}
	p.SetAttribute(akdStatuesAttr, pressed+1)
	if pressed+1 >= 5 {
		p.SendMessage("The fifth statue sinks with a click. Climb up and check the panel again.")
	} else {
		p.SendMessage("The statue sinks with a click. (" + itoa(pressed+1) + "/5)")
	}
}

func (q *aKingdomDivided) searchTattyBed(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageShack || stage >= akdStageBasement {
		p.SendMessage("The bed is damp and unremarkable.")
		return
	}
	if akdCount(p, akdTattyAttr) == 0 {
		p.SetAttribute(akdTattyAttr, 1)
		akdGive(p, akdTattyItem, "You find a tatty note under the bed.")
		p.SendMessage("Read the note, then inspect the crates in the north-western corner.")
		return
	}
	p.SendMessage("You have already searched the bed.")
}

func (q *aKingdomDivided) enterBasement(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageShack || stage >= akdStageOrson {
		p.SendMessage("The trapdoor is locked.")
		return
	}
	if akdCount(p, akdTattyAttr) == 0 {
		p.SendMessage("The crates hide a trapdoor, but you should search the bed first.")
		return
	}
	p81Move(p, game.Location{X: 1186, Y: 10264, Z: 0})
	if stage < akdStageBasement {
		q.setStage(p, akdStageBasement)
	}
	p.SendMessage("You climb down into the basement beneath the shack.")
	if q.stageOf(p) < akdStageOrson {
		q.play(p, akdOrsonTalkNPC, "kourend-s-last-princess-the-sleeping-princess")
	}
}

func (q *aKingdomDivided) openTempleDoor(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageKey || stage >= akdStageTable {
		p.SendMessage("The door is locked tight.")
		return
	}
	if stage < akdStageXamphur {
		if !p81Has(p, akdDampKeyItem, 1) {
			p.SendMessage("The door needs a key.")
			return
		}
		akdTake(p, akdDampKeyItem)
		q.setStage(p, akdStageXamphur)
		q.play(p, 10951, "the-mysterious-mage-through-the-doorway")
	}
	p81Move(p, game.Location{X: 3031, Y: 5940, Z: 0})
	q.ensureNPC(p, "xamphur", akdXamphurNPC, game.Location{X: 3031, Y: 5938, Z: 0})
	p.SendMessage("Xamphur attacks! Protect from Magic and kill the phantom hands.")
}

func (q *aKingdomDivided) searchEggs(p *game.Player) {
	stage := q.stageOf(p)
	if stage < akdStageEgg || stage >= akdStageEggTaken {
		p.SendMessage("The eggs are unremarkable.")
		return
	}
	if akdCount(p, akdEggAttr) == 0 {
		p.SetAttribute(akdEggAttr, 1)
		q.ensureNPC(p, "egg-brute", akdBruteNPC, game.Location{X: 1237, Y: 3617, Z: 0})
		p.SendMessage("You disturb a lizardman brute! It attacks.")
		return
	}
	if akdGive(p, akdEggItem, "You find the correct egg.") {
		q.setStage(p, akdStageEggTaken)
		p.SendMessage("Take the egg to Kaht B'alam.")
	}
}

func (q *aKingdomDivided) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID, tile := event.Player, event.ObjectID, event.Location
	if _, ok := akdHughesObjects[objectID]; ok {
		if akdHughesZone.contains(tile) {
			event.Handled = true
			q.searchHughesObject(p, objectID)
		}
		return
	}
	for _, statueID := range akdStatueIDs {
		if objectID == statueID {
			event.Handled = true
			q.pressStatue(p, objectID)
			return
		}
	}
	if akdEggObjIDs[objectID] {
		event.Handled = true
		q.searchEggs(p)
		return
	}
	claim := func() { event.Handled = true }
	switch objectID {
	case akdJudgePortalObj:
		claim()
		p81Move(p, game.Location{X: 1690, Y: 5918, Z: 0})
		p.SendMessage("You step through the portal.")
	case akdArchiveDisplayObj:
		claim()
		q.searchArchiveDisplay(p)
	case akdVinesObj:
		claim()
		q.cutVines(p)
	case akdForthosPanelObj:
		claim()
		q.checkForthosPanel(p)
	case akdStonePileObj:
		claim()
		q.searchStonePile(p, tile)
	case akdSettlePanelObj:
		claim()
		q.searchSettlementPanel(p)
	case akdFaunPanelObj:
		claim()
		q.searchFaunPanel(p)
	case akdPillarObj:
		claim()
		p81Move(p, game.Location{X: 1772, Y: 3680, Z: 1})
		p.SendMessage("You climb up the pillar onto the pub's upper floor.")
	case akdBattlementObj:
		claim()
		p81Move(p, game.Location{X: 1772, Y: 3679, Z: 0})
		p.SendMessage("You climb back down to the ground floor.")
	case akdBasementEntryObj:
		if akdShackZone.contains(tile) {
			claim()
			q.enterBasement(p)
		}
	case akdBasementLadderObj:
		claim()
		p81Move(p, game.Location{X: 1280, Y: 3764, Z: 0})
		p.SendMessage("You climb up out of the basement.")
	case akdShackBedObj:
		if akdShackZone.contains(tile) {
			claim()
			q.searchTattyBed(p)
		}
	case akdTempleDoorObj:
		claim()
		q.openTempleDoor(p)
	case akdTableObj:
		claim()
		stage := q.stageOf(p)
		if stage < akdStageTable || stage >= akdStageHouses {
			p.SendMessage("The table is covered in rubble.")
		} else {
			q.play(p, 10951, "the-mysterious-mage-searching-the-table-in-the-lab")
		}
	case akdLookoutTrapObj:
		if !akdLookoutZone.contains(tile) {
			return
		}
		claim()
		stage := q.stageOf(p)
		if stage >= akdStageArrest && stage < akdStageComplete {
			p81Move(p, game.Location{X: 1565, Y: 9952, Z: 0})
		}
		p.SendMessage("You climb down into the lookout basement.")
	case akdOfficeEntryObj:
		claim()
		stage := q.stageOf(p)
		if stage >= akdStageMeeting && stage < akdStageAccord && q.helped(p, "shayzien") >= akdHelpedStart["shayzien"] {
			p81Move(p, game.Location{X: 1903, Y: 9955, Z: 0})
			p.SendMessage("You slip into Lord Hosidius' hidden office.")
		} else {
			p.SendMessage("The wine barrel is fixed in place.")
		}
	case akdOfficeChestObj:
		claim()
		stage := q.stageOf(p)
		if stage >= akdStageMeeting && stage < akdStageAccord && q.helped(p, "shayzien") >= akdHelpedStart["shayzien"] {
			if !p81Has(p, akdJournalItem, 1) {
				akdGive(p, akdJournalItem, "You pick the lock and find King Shayzien VII's journal.")
			} else {
				p.SendMessage("The chest is empty.")
			}
		} else {
			p.SendMessage("You have no reason to open this chest.")
		}
	}
}

func (q *aKingdomDivided) handleStatue(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	stage := q.stageOf(event.Player)
	if stage < akdStageFaunPanel || stage >= akdStageFaunNote {
		return false
	}
	event.Handled = true
	q.pressStatue(event.Player, event.ObjectID)
	return true
}

// ---- items ----

func (q *aKingdomDivided) giveNote(p *game.Player, index int, message string) bool {
	for _, id := range akdNoteItems {
		akdTake(p, id)
	}
	return akdGive(p, akdNoteItems[index], message)
}

func (q *aKingdomDivided) readNotes(p *game.Player, itemID int) {
	switch itemID {
	case akdReceiptItem:
		p.SendMessage("The receipt is for a bed, ordered to The Deeper Lode in Lovakengj.")
	case akdDiaryItem:
		p.SendMessage("You flick through Rose's diary, but find nothing of note.")
	case akdNoteItems[0]:
		p.SendMessage("The note is a riddle about a place Rose and her father loved.")
		if q.stageOf(p) < akdStageNoteRead {
			q.setStage(p, akdStageNoteRead)
		}
	case akdNoteItems[1]:
		p.SendMessage("The second note points to the Settlement Ruins, south-west of Wintertodt.")
		p.SetAttribute(akdForthosNoteAttr, 1)
		if q.stageOf(p) < akdStageForthosNote {
			q.setStage(p, akdStageForthosNote)
		}
	case akdNoteItems[2]:
		p.SendMessage("The third note points to The Legless Faun in Port Piscarilius.")
		p.SetAttribute(akdSettleNoteAttr, 1)
		if q.stageOf(p) < akdStageSettleDone {
			q.setStage(p, akdStageSettleDone)
		}
	case akdNoteItems[3]:
		p.SendMessage("The final note points to a shack west of fairy ring CIR, south of Mount Karuulm.")
	case akdResearchItem:
		p.SendMessage("The note reveals Xamphur was behind the events of The Ascent of Arceuus.")
		q.setStage(p, akdStageNotesRead)
		p.SendMessage("Return to Fullore in the shack basement.")
	case akdJournalItem:
		p.SendMessage("King Shayzien VII's journal links his house to Xeric.")
	case akdDeclarationItem:
		p.SendMessage("The declaration shows Unkar planned to overthrow Lady Lovakengj.")
	case akdTattyItem:
		p.SendMessage("The tatty note is a letter to Rose signed L.O. It mentions the shack.")
	}
}

func (q *aKingdomDivided) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, action := event.Player, strings.ToLower(event.Option)
	if event.ItemID == akdLampItem {
		if action != "rub" {
			return
		}
		event.Handled = true
		if akdCount(p, akdLampsAttr) >= akdLampClaims {
			p.SendMessage("You have already had the experience from both of your lamps.")
			return
		}
		q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
			Player:   p,
			MinLevel: akdLampMinLevel,
			Title:    "Choose the stat you wish to be advanced!",
			OnConfirm: func(skill int, name string) *string {
				if akdCount(p, akdLampsAttr) >= akdLampClaims {
					return nil
				}
				before := p.Skills().Experience(skill)
				p.Skills().AddExperienceWithMultipliers(skill, akdLampXP, true)
				if p.Skills().Experience(skill) == before {
					p.SendMessage("You cannot gain experience in that skill right now.")
					return nil
				}
				p81Delete(p, akdLampItem, 1)
				p.SetAttribute(akdLampsAttr, akdCount(p, akdLampsAttr)+1)
				text := "You rub the lamp and feel more experienced. You have been awarded 10,000 " + name + " XP!"
				return &text
			},
		})
		return
	}
	readable := map[int]bool{
		akdReceiptItem: true, akdDiaryItem: true, akdResearchItem: true,
		akdJournalItem: true, akdDeclarationItem: true, akdTattyItem: true,
	}
	for _, id := range akdNoteItems {
		readable[id] = true
	}
	if readable[event.ItemID] && (action == "read" || action == "check" || action == "inspect") {
		event.Handled = true
		q.readNotes(p, event.ItemID)
	}
}

func (q *aKingdomDivided) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	hasSulphur := pair[0] == akdSulphurItem || pair[1] == akdSulphurItem
	if !hasSulphur {
		return
	}
	potionID, doses := 0, -1
	for i, id := range akdDefencePotions {
		if pair[0] == id || pair[1] == id {
			potionID, doses = id, i
		}
	}
	if doses < 0 {
		return
	}
	if doses > 1 {
		p.SendMessage("The potion needs at least 3 doses.")
		return
	}
	event.Handled = true
	akdTake(p, akdSulphurItem)
	akdTake(p, potionID)
	akdGive(p, akdSulphurPotionItem, "You mix the volcanic sulphur into the defence potion.")
	p.SendMessage("Take the sulphur potion to the Tasakaal at Mount Karuulm.")
}

func (q *aKingdomDivided) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID != akdDoorsDinhObj || event.ItemID != akdShieldingItem {
		return
	}
	stage := q.stageOf(p)
	if stage < akdStageMeeting || stage >= akdStageAccord {
		p.SendMessage("The Doors of Dinh do not need this potion.")
		return
	}
	event.Handled = true
	akdTake(p, akdShieldingItem)
	q.setHelped(p, "arceuus", akdHelpedStart["arceuus"]+3)
	q.play(p, 7374, "lord-arceuus-favour-pouring-the-shielding-potion")
	p.SendMessage("You pour the shielding potion over the Doors of Dinh. Return to Lord Arceuus.")
}

// handleIceChunks melts/searches the Settlement ice NPCs.
func (q *aKingdomDivided) handleIceChunks(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !akdIceIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	if stage < akdStageAssassinDead || stage >= akdStageColdKey || stage > akdStageIce {
		return false
	}
	event.Handled = true
	if stage < akdStageIce {
		q.setStage(p, akdStageIce)
		p.SendMessage("You melt the ice with fire. Search the chunks for anything inside.")
		return true
	}
	if akdGive(p, akdColdKeyItem, "You find a cold key inside the melted chunks.") {
		q.setStage(p, akdStageColdKey)
		p.SendMessage("Open the panel on the western wall.")
	}
	return true
}

// ---- zone / login / logout / death ----

func (q *aKingdomDivided) onZoneEnter(p *game.Player) {
	if p != nil {
		q.syncStoryNpcs(p)
	}
}

func (q *aKingdomDivided) onCampEnter(p *game.Player) {
	if p == nil {
		return
	}
	q.syncStoryNpcs(p)
	stage := q.stageOf(p)
	if stage >= akdStageMeeting && stage < akdStageAccord &&
		q.helped(p, "hosidius") == akdHelpedStart["hosidius"] {
		q.ensureNPC(p, "warlord", akdWarlordNPC, game.Location{X: 1582, Y: 9828, Z: 0})
		p.SendMessage("The Barbarian Warlord attacks!")
	}
}

func (q *aKingdomDivided) onLogin(p *game.Player) {
	if p == nil {
		return
	}
	q.syncStoryNpcs(p)
	q.sendProgressVarbits(p)
	q.installLabTable()
}

func (q *aKingdomDivided) onLogout(p *game.Player) {
	if p != nil {
		q.clearNPCs(p)
	}
}

func (q *aKingdomDivided) onPlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.HasItemsLost && !event.ItemsLost {
		return
	}
	if akdRespawn(p) == akdRespawnKourend && !p.IsBot {
		event.Handled = true
		p81Move(p, game.Location{X: 1634, Y: 3679, Z: 0})
		p.SendMessage("You wake in Kourend Castle, brought back by Asteros.")
	}
}

// ---- post-quest NPC services ----

func (q *aKingdomDivided) pickpocketIstoria(p *game.Player) bool {
	stage := q.stageOf(p)
	if stage < akdStageArchive || stage >= akdStageHouses {
		return false
	}
	if p81Has(p, akdBluishKeyItem, 1) || stage >= akdStageDiary {
		p.SendMessage("Istoria has nothing else worth stealing.")
		return true
	}
	if !akdGive(p, akdBluishKeyItem, "You pickpocket the bluish key from Istoria.") {
		return true
	}
	p.SendMessage("Use it on the display case at the north end of the archives.")
	return true
}

func (q *aKingdomDivided) teleportArcheio(p *game.Player) bool {
	stage := q.stageOf(p)
	if stage < akdStageFulloreOut || stage >= akdStageHouses {
		return false
	}
	p81Move(p, game.Location{X: 1553, Y: 10219, Z: 0})
	p.SendMessage("Archeio teleports you to the library's basement archives.")
	return true
}

// installLabTable places the searchable lab table once the
// object manager is up (it is not in the world data).
func (q *aKingdomDivided) installLabTable() {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	loc := game.Location{X: 3031, Y: 5943, Z: 0}
	for _, object := range manager.ObjectsAt(loc) {
		if object.ID() == akdTableObj {
			return
		}
	}
	manager.Register(game.NewGameObject(akdTableObj, loc, 10, 0, nil), true)
}

// ---- journal ----

func (q *aKingdomDivided) journal(p *game.Player, _ *Quest, _ int, _ *Row) []string {
	stage := q.stageOf(p)
	if stage <= 0 {
		return []string{
			"I can start this quest by talking to Martin Holt at his house in the north of Great Kourend.",
			"Martin wants help investigating the disappearance of Councillor Hughes. I need:",
			"54 Agility, 52 Thieving, 52 Woodcutting, 50 Herblore, 42 Mining, 38 Crafting and 35 Magic.",
		}
	}
	line := func(text string) []string { return []string{text} }
	switch {
	case stage < akdStageHouse:
		return line("I have agreed to help Martin investigate Councillor Hughes' disappearance. I should go with Commander Fullore to Hughes' house.")
	case stage < akdStageFulloreTown:
		return line("I have investigated Hughes' house. I should report my findings to Commander Fullore in the Kingstown pub.")
	case stage < akdStageFuggy:
		return line("Fullore believes Sophia Hughes went to Port Piscarilius. I should talk to Fuggy there.")
	case stage < akdStageJudge:
		return line("Sophia left on Veos' ship with a man called Councillor Andrews. I should question Cabin Boy Herbert about them.")
	case stage < akdStageJudgeDead:
		return line("The Judge of Yama has appeared! I must kill it - it is immune to magic and ranged.")
	case stage < akdStageFulloreOut:
		return line("I defeated the Judge. I should tell Councillor Andrews in Kourend Castle what happened.")
	case stage < akdStageArchive:
		return line("Fullore says Rose may be alive. I should ask Martin about her.")
	case stage < akdStageDiary:
		return line("Martin sent me to Archeio in the Arceuus Library archives, where Rose's diary is kept.")
	case stage < akdStageNote:
		return line("I have Rose's diary. I should take it to Martin Holt.")
	case stage < akdStageNoteRead:
		return line("Martin found a note hidden in the diary. I should read it.")
	case stage < akdStageForthos:
		return line("The note describes the Forthos Ruins. I should tell Martin.")
	case stage < akdStageForthosPanel:
		return line("I am investigating the Forthos Ruins with Martin. I should search the area for clues.")
	case stage < akdStageForthosNote:
		return line("I found a second note in the panel. I should read it.")
	case stage < akdStageSettlement:
		return line("The second note points to the Settlement Ruins. I should meet Martin there.")
	case stage < akdStageIce:
		return line("An assassin attacked us at the Settlement Ruins. I must kill him.")
	case stage < akdStageColdKey:
		return line("The assassin is dead. I should search the ice chunks for a key.")
	case stage < akdStageSettlePanel:
		return line("I found a cold key in the ice. I should open the panel on the western wall.")
	case stage < akdStageSettleDone:
		return line("I found a third note in the panel. I should read it.")
	case stage < akdStageFaun:
		return line("The third note points to The Legless Faun. I should meet Martin there.")
	case stage < akdStageFaunPanel:
		return line("I am investigating The Legless Faun with Martin. I should check the panel.")
	case stage < akdStageFaunNote:
		return line("The panel names five cities. I should press the statues below in that order.")
	case stage < akdStageShack:
		return line("I found the final note. I should speak to Martin at the Faun.")
	case stage < akdStageBasement:
		return line("Martin has been arrested. The note points to a shack west of fairy ring CIR, south of Mount Karuulm.")
	case stage < akdStageOrson:
		return line("I found a basement beneath the shack. I should speak to Orson and Rose there.")
	case stage < akdStageEgg:
		return line("I must speak to Kaht B'alam at the Lizardman Temple on Molch.")
	case stage < akdStageEggTaken:
		return line("Kaht wants his stolen egg back. I should search the egg piles south-west of the temple.")
	case stage < akdStageKey:
		return line("I have the egg. I should take it back to Kaht.")
	case stage < akdStageXamphur:
		return line("Kaht gave me a damp key. I should unlock the temple door and enter the lab.")
	case stage < akdStageTable:
		return line("Xamphur has attacked me in the lab! I must kill him.")
	case stage < akdStageNotesRead:
		return line("Xamphur is dead. I should search the table in the lab and read his research notes.")
	case stage < akdStageHouses:
		return line("I have read Xamphur's notes. I should return to Fullore in the shack basement.")
	case stage < akdStageLookout:
		var remaining []string
		for _, house := range akdHouses {
			if !q.recruited(p, house) {
				remaining = append(remaining, house)
			}
		}
		if len(remaining) == 0 {
			return line("All five leaders are on their way to Xeric's Lookout. I should tell Commander Fullore.")
		}
		return line("Rose is dead, and the five House leaders must meet at Xeric's Lookout. I still need to convince: " + strings.Join(remaining, ", ") + ".")
	case stage < akdStageMeeting:
		return line("The five leaders have arrived at Xeric's Lookout. I should speak to Commander Fullore to begin the meeting.")
	case stage < akdStageAccord:
		var remaining []string
		for _, house := range akdHouses {
			if q.helped(p, house) < akdHelpedDone {
				remaining = append(remaining, house)
			}
		}
		if len(remaining) == 0 {
			return line("All five leaders have agreed to sign. I should tell Commander Fullore.")
		}
		return line("Each House leader needs my help before they will sign Rose's Accord. I still need to help: " + strings.Join(remaining, ", ") + ".")
	case stage < akdStageArrest:
		return line("The accord is signed. I should speak to Lord Hosidius in the lookout basement.")
	case stage < akdStageCoronation:
		return line("Lord Hosidius has been arrested. I should speak to Commander Fullore to finish.")
	case stage < akdStageComplete:
		return line("Rose's Accord is in place. I should attend the coronation ceremony.")
	}
	return []string{
		"I helped Martin Holt investigate Councillor Hughes' disappearance and uncover Xamphur's plot.",
		"Queen Rose now rules Great Kourend, and the five Houses have signed Rose's Accord.",
		"I can claim the Book of the Dead and two antique lamps from Lydia in Kourend Castle, and set my respawn point with Asteros.",
	}
}

// ---- registration ----

func registerAKingdomDivided(rt *runtime, api *plugins.Api) *aKingdomDivided {
	q := &aKingdomDivided{rt: rt, api: api, tracked: map[*game.Player]map[string]*game.NPC{}}

	for _, key := range []string{
		akdRecruitedAttr, akdHelpedAttr, akdLampsAttr, akdAsterosMetAttr,
		akdRespawnAttr, akdFuneralAttr, akdPrisonAttr, akdKandurAttr,
		akdCluesAttr, akdTattyAttr, akdStonePilesAttr, akdVinesAttr,
		akdStatuesAttr, akdFuggyAttr, akdHerbertAttr, akdKahtAttr,
		akdEggAttr, akdJorraTaskAttr, akdJorraDoneAttr, akdForthosNoteAttr,
		akdSettleNoteAttr, akdFaunOrderAttr,
	} {
		api.PersistAttribute(key, 0)
	}
	for _, house := range akdHouses {
		api.PersistAttribute(akdHelpedAttr+"."+house, 0)
	}

	bookItem := akdBookItem
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "a_kingdom_divided",
		Name:            "A Kingdom Divided",
		VarpID:          akdVarp,
		HasVarp:         true,
		VarbitID:        akdVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(akdStageStarted),
		CompletionValue: intPtr(akdStageComplete),
		QuestPoints:     2,
		RewardItemID:    &bookItem,
		RewardItemLabel: "Book of the Dead",
		OtherRewards: []string{
			"2x Antique lamp (10,000 XP in any skill above 40)",
			"Kourend respawn point (speak to Asteros)",
			"New spells for the Book of the Dead",
			"Access to Yama",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, _ *Quest, _ CompleteOptions) {
			pogSendVarbit(p, akdVarbitSpellbook, 1)
			p.SendMessage("Speak to Asteros in the Arceuus Library to set your respawn point to Kourend Castle.")
			p.SendMessage("Lydia in Kourend Castle has your Book of the Dead and two antique lamps.")
		},
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool { return q.handleTalk(event) },
		"Pickpocket": func(event *plugins.NpcInteractionEvent) bool {
			if q.handleIceChunks(event) {
				return true
			}
			if event != nil && event.Player != nil && akdIstoriaIDs[event.NpcID] && q.pickpocketIstoria(event.Player) {
				event.Handled = true
				return true
			}
			return false
		},
		"Search": func(event *plugins.NpcInteractionEvent) bool { return q.handleIceChunks(event) },
	})
	api.OnNpcInteraction("Istoria", map[string]plugins.NpcInteractionHandler{
		"Pickpocket": func(event *plugins.NpcInteractionEvent) bool {
			if event != nil && event.Player != nil && q.pickpocketIstoria(event.Player) {
				event.Handled = true
				return true
			}
			return false
		},
	})
	api.OnNpcInteraction("Archeio", map[string]plugins.NpcInteractionHandler{
		"Teleport": func(event *plugins.NpcInteractionEvent) bool {
			if event != nil && event.Player != nil && q.teleportArcheio(event.Player) {
				event.Handled = true
				return true
			}
			return false
		},
	})
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnObjectInteraction(q.handleObject)
	api.OnObjectInteractionNamed("Statue", map[string]plugins.ObjectInteractionHandler{
		"Inspect":      func(event *plugins.ObjectInteractionEvent) bool { return q.handleStatue(event) },
		"Push":         func(event *plugins.ObjectInteractionEvent) bool { return q.handleStatue(event) },
		"Press":        func(event *plugins.ObjectInteractionEvent) bool { return q.handleStatue(event) },
		"Press statue": func(event *plugins.ObjectInteractionEvent) bool { return q.handleStatue(event) },
	})
	api.OnItemAction(q.handleItemAction)
	noted := false
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnCombatHitDamage(q.handleBossProtection)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.onLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.onLogout(event.Player)
		}
	})
	api.OnPlayerDeath(q.onPlayerDeath)
	for _, zone := range akdZones {
		api.OnZoneEnter(zone.pluginZone(), func(event *plugins.ZoneEvent) {
			if event != nil {
				q.onZoneEnter(event.Player)
			}
		})
	}
	api.OnZoneEnter(akdCampZone.pluginZone(), func(event *plugins.ZoneEvent) {
		if event != nil {
			q.onCampEnter(event.Player)
		}
	})
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { q.installLabTable() })
	return q
}
