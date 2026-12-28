package quests

import (
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Swan Song (members), ported from SwanSong.Quest.js
// (1,464 lines).
//
// Stages (varbit 2098; completion publishes 200): 5 Herman
// asked, 10 runes requested, 30 colony, 40 sea-troll battle,
// 55 inside, 65 odd jobs, 80 jobs done, 90 army, 110
// Malignius, 120 crafter consulted, 130 bone seeds, 140 Sea
// Troll Queen, 150 queen dead, 190 complete. Rewards: 2 QP,
// 25,000 coins, 15,000 Magic / 10,000 Prayer / 50,000
// Fishing XP, colony access and monkfish fishing.
//
// Gaps (upstream's, kept): cutscenes play as transcript
// dialogue only; the metal press/firebox/broken walls are
// registered at runtime near the furnace/west wall; the
// colony gate steps the player across; the Wise Old Man's
// strikes and rune hand-ins are not simulated and the "out
// of runes" variant is unreachable; fresh-monkfish fishing
// is one per click with no level roll or Fishing XP and
// cooking always succeeds with no Cooking XP; Franklin
// lends the hammer when the sheets branch is chosen;
// Malignius takes every carried bone in one hand-in; the
// queen spawns outside the gate; Arnold's bank/trade/collect
// refusals and poll booth/deposit box lines are not wired.
// Go-side: none known beyond those (object registration
// goes through the object manager seam; with no manager the
// press/firebox/walls are absent and Franklin's job cannot
// be finished — fail-closed).

const (
	swanPage = "Swan Song"

	swanVarp          = 723
	swanVarbit        = 2098
	swanRequiredQP    = 100
	swanStageStarted  = 5
	swanStageRunes    = 10
	swanStageColony   = 30
	swanStageBattle   = 40
	swanStageInside   = 55
	swanStageJobs     = 65
	swanStageJobsDone = 80
	swanStageArmy     = 90
	swanStageMalign   = 110
	swanStageCrafter  = 120
	swanStageSeeds    = 130
	swanStageQueen    = 140
	swanStageQueenOK  = 150
	swanStageComplete = 190

	swanHermanNPC    = 4291
	swanFranklinNPC  = 4292
	swanArnoldNPC    = 4293
	swanRamaraNPC    = 4296
	swanMaligniusNPC = 1783
	swanFrumsconeNPC = 3246
	swanCrafterNPC   = 5811 // helpful, door side
	swanWOMChathead  = 2112
	swanFishingSpot  = 4316
	swanTrollNPC     = 4308
	swanTroll65NPC   = 4309
	swanTroll87NPC   = 4310
	swanTroll101NPC  = 4311
	swanQueenNPC     = 4315

	swanMistRuneItem  = 4695
	swanLavaRuneItem  = 4699
	swanBloodRuneItem = 565
	swanBonesItem     = 526
	swanIronBarItem   = 2351
	swanIronSheetItem = 7941
	swanHammerItem    = 2347
	swanLogsItem      = 1511
	swanTinderboxItem = 590
	swanFreshFishItem = 7942
	swanCookedFishItm = 7943
	swanRawMonkItem   = 7944
	swanMonkfishItem  = 7946
	swanNetItem       = 303
	swanApronItem     = 1757
	swanPotItem       = 1931
	swanPotLidItem    = 4440
	swanAirtightItem  = 4436
	swanBoneSeedsItem = 7950
	swanBookItem      = 7951
	swanCoinsItem     = 995

	swanDeskObject   = 13607
	swanRangeObject  = 12611
	swanPressObject  = 13592
	swanFireboxObj   = 13594
	swanWallObject   = 13583
	swanFishingAnim  = 621
	swanBonesVariant = "talking-to-malignius-mortifer-giving-bones-to-malignius"
	swanFinalVariant = "the-final-battle-final-battle-cutscene"

	swanFranklinMetAttr = "quest.swan_song.franklin-met"
	swanFireboxLoadAttr = "quest.swan_song.firebox-loaded"
	swanFireboxLitAttr  = "quest.swan_song.firebox-lit"
	swanSheetsAttr      = "quest.swan_song.sheets-made"
	swanWallBitsAttr    = "quest.swan_song.wall-bits"
	swanArnoldMetAttr   = "quest.swan_song.arnold-met"
	swanFishGivenAttr   = "quest.swan_song.monkfish-given"
	swanCatchAttr       = "quest.swan_song.catch-count"
	swanMalignMetAttr   = "quest.swan_song.malignius-met"
	swanBonesGivenAttr  = "quest.swan_song.bones-given"
	swanCrafterAskAttr  = "quest.swan_song.crafter-asked"
	swanCrafterToldAttr = "quest.swan_song.crafter-told"
	swanDeclinedAttr    = "quest.swan_song.frumscone-declined"
	swanEnteredAttr     = "quest.swan_song.entered-colony"
	swanTrollsLeftAttr  = "quest.swan_song.trolls-left"
)

var (
	swanCrafterNPCs = map[int]bool{5810: true, 5811: true, 5812: true}
	swanWOMNPCs     = map[int]bool{
		2108: true, 2110: true, 2111: true, 2112: true, 2113: true,
	}
	swanGateObjects = map[int]bool{12723: true, 12725: true}
	swanPressTile   = game.Location{X: 2334, Y: 3674, Z: 0}
	swanFireboxTile = game.Location{X: 2335, Y: 3674, Z: 0}
	swanWallTiles   = []game.Location{
		{X: 2312, Y: 3665, Z: 0}, {X: 2314, Y: 3667, Z: 0},
		{X: 2313, Y: 3669, Z: 0}, {X: 2314, Y: 3671, Z: 0},
		{X: 2312, Y: 3673, Z: 0},
	}
	swanBattleTiles = []game.Location{
		{X: 2335, Y: 3648, Z: 0}, {X: 2329, Y: 3650, Z: 0},
		{X: 2324, Y: 3653, Z: 0}, {X: 2331, Y: 3655, Z: 0},
		{X: 2338, Y: 3655, Z: 0}, {X: 2343, Y: 3657, Z: 0},
		{X: 2346, Y: 3658, Z: 0}, {X: 2340, Y: 3660, Z: 0},
	}
	swanQueenTile   = game.Location{X: 2345, Y: 3645, Z: 0}
	swanLandingTile = game.Location{X: 2345, Y: 3664, Z: 0}
	swanGateSouth   = game.Location{X: 2345, Y: 3663, Z: 0}
	swanGateNorth   = game.Location{X: 2343, Y: 3661, Z: 0}
	swanColonyZone  = k132aZone{minX: 2311, maxX: 2360, minY: 3663, maxY: 3700, levels: []int{0}}

	swanRequiredSkills = []struct {
		skill, level int
		label        string
	}{
		{game.SkillMagic, 66, "Magic"},
		{game.SkillCooking, 62, "Cooking"},
		{game.SkillFishing, 62, "Fishing"},
		{game.SkillSmithing, 45, "Smithing"},
		{game.SkillFiremaking, 42, "Firemaking"},
		{game.SkillCrafting, 40, "Crafting"},
	}
	swanStageDirectionSteps = map[string]bool{
		"u5jAzl": true, "hNciWY": true, "L5g_xg": true, "rXW_xf": true,
		"HgNl4Z": true, "W04stv": true, "SKN5gZ": true, "bFjvLe": true,
		"7_fNz5": true, "DtMdnH": true, "U_qTlY": true, "NOSOn4": true,
		"gluoD6": true, "k5z-2w": true, "zcv-s8": true, "JTr54B": true,
		"L-Xlyw": true, "evQhgd": true, "nhBFeR": true,
	}
)

type swanSong struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu        sync.Mutex
	battle    map[*game.Player][]*game.NPC
	fishing   map[*game.Player][]*game.NPC
	queens    map[*game.Player]*game.NPC
	installed bool
}

func (s *swanSong) stage(p *game.Player) int { return s.quest.GetStage(p) }
func (s *swanSong) flag(p *game.Player, attr string) int {
	return p81Attr(p, attr)
}
func (s *swanSong) setFlag(p *game.Player, attr string, value int) {
	p.SetAttribute(attr, value)
}

func (s *swanSong) meetsRequirements(p *game.Player) bool {
	if p81Attr(p, questPointsAttribute) < swanRequiredQP ||
		!k132aQuestComplete(s.rt, p, "one_small_favour") ||
		!k132aQuestComplete(s.rt, p, "garden_of_tranquillity") {
		return false
	}
	for _, req := range swanRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	return true
}

func (s *swanSong) notifySkills(p *game.Player) {
	for _, req := range swanRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label + " level of at least " +
				strconv.Itoa(req.level) + " to start this quest.")
		}
	}
}

func swanHasRunes(p *game.Player) bool {
	return p81Has(p, swanBloodRuneItem, 5) &&
		p81Has(p, swanLavaRuneItem, 10) && p81Has(p, swanMistRuneItem, 10)
}

func swanConsumeRunes(p *game.Player) bool {
	if !swanHasRunes(p) {
		return false
	}
	p81Delete(p, swanBloodRuneItem, 5)
	p81Delete(p, swanLavaRuneItem, 10)
	p81Delete(p, swanMistRuneItem, 10)
	return true
}

func (s *swanSong) wallsRepaired(p *game.Player) int {
	return reefPopcount(s.flag(p, swanWallBitsAttr))
}
func (s *swanSong) franklinDone(p *game.Player) bool {
	return s.wallsRepaired(p) >= len(swanWallTiles)
}
func (s *swanSong) arnoldDone(p *game.Player) bool {
	return s.flag(p, swanFishGivenAttr) >= 5
}
func swanSheetCount(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(swanIronSheetItem)
}
func swanFreshCount(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(swanFreshFishItem)
}
func swanCookedCount(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(swanCookedFishItm)
}

func (s *swanSong) pendingBones(p *game.Player) int {
	carried := 0
	if p.Inventory() != nil {
		carried = p.Inventory().GetAmount(swanBonesItem)
	}
	wanted := 7 - s.flag(p, swanBonesGivenAttr)
	if wanted < 0 {
		wanted = 0
	}
	if carried < wanted {
		return carried
	}
	return wanted
}

func swanHasPotAndLid(p *game.Player) bool {
	return p81Has(p, swanAirtightItem, 1) ||
		(p81Has(p, swanPotItem, 1) && p81Has(p, swanPotLidItem, 1))
}

func swanWearingSaradomin(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot <= 13; slot++ {
		id := p.Equipment().ItemAt(slot).ID()
		if id <= 0 {
			continue
		}
		name := strings.ToLower(p.ItemName(id))
		if strings.Contains(name, "saradomin") && !strings.Contains(name, "cape") {
			return true
		}
	}
	return false
}

func (s *swanSong) variantSteps(name string) []definition.DialogueStep {
	if record := s.rt.transcriptRecord(swanPage); record != nil {
		return record.Variants[name]
	}
	return nil
}

func (s *swanSong) play(p *game.Player, npcID int, variant string) {
	s.rt.startTranscript(p, npcID, swanPage, variant, nil)
}

func (s *swanSong) bothJobsDone(p *game.Player) {
	if s.stage(p) == swanStageJobs && s.franklinDone(p) && s.arnoldDone(p) {
		s.quest.SetStage(p, swanStageJobsDone)
	}
}

// ---- variants ----

func (s *swanSong) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, s.stage(ctx.Player)
	variant := func(name string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(swanPage, name)
	}
	switch {
	case ctx.NpcID == swanHermanNPC:
		switch stage {
		case 0:
			return variant("starting-out")
		case swanStageStarted, swanStageRunes, swanStageColony, swanStageBattle:
			return variant("starting-out-talking-to-herman-again")
		case swanStageInside:
			return variant("inside-the-colony-talking-to-herman")
		case swanStageJobs:
			return variant("inside-the-colony-talking-to-herman-again")
		case swanStageJobsDone:
			return variant("back-to-herman-talking-to-the-herman")
		case swanStageArmy:
			return variant("back-to-herman-talking-to-the-herman-again")
		case swanStageMalign, swanStageCrafter:
			return variant("talking-to-wizard-frumscone-talking-to-herman-again-before-talking-to-malignius")
		case swanStageSeeds:
			return variant("the-final-battle")
		case swanStageQueen:
			return variant("the-final-battle-entering-the-colony-without-defeating-the-queen")
		case swanStageQueenOK:
			return variant("finishing-up-talking-to-herman-one-last-time")
		}
		return nil
	case swanWOMNPCs[ctx.NpcID]:
		switch {
		case stage == swanStageStarted:
			return variant("talking-to-the-wise-old-man")
		case stage == swanStageRunes:
			return variant("talking-to-the-wise-old-man-talking-to-the-wise-old-man-again-if-the-player-didn-t-bring-the-runes-before")
		case stage == swanStageColony:
			return variant("returning-to-the-colony")
		case stage == swanStageBattle:
			if s.flag(p, swanTrollsLeftAttr) > 0 {
				return variant("outside-the-colony-attempting-to-talk-to-him-during-the-battle")
			}
			return variant("outside-the-colony-speaking-to-the-wise-old-man-after-defeating-the-sea-trolls")
		case stage == swanStageInside:
			return variant("returning-to-the-colony-talking-to-the-wise-old-man-again")
		case stage >= swanStageJobs && stage < swanStageComplete:
			return variant("back-to-herman-talking-to-the-wise-old-man")
		}
		return nil
	case ctx.NpcID == swanFranklinNPC:
		if stage >= swanStageArmy && stage < swanStageComplete {
			return variant("back-to-herman-talking-to-franklin-again")
		}
		if stage != swanStageJobs && stage != swanStageJobsDone {
			return nil
		}
		switch {
		case s.flag(p, swanFranklinMetAttr) == 0:
			return variant("helping-franklin")
		case s.franklinDone(p):
			return variant("helping-franklin-talking-to-franklin-after-fixing-the-wall")
		case s.flag(p, swanFireboxLitAttr) == 0:
			return variant("helping-franklin-talking-to-franklin-before-lighting-the-firebox")
		default:
			return variant("helping-franklin-talking-to-franklin-after-lighting-the-firebox-and-before-fixing-the-wall")
		}
	case ctx.NpcID == swanArnoldNPC:
		if stage >= swanStageArmy && stage < swanStageComplete {
			return variant("back-to-herman-talking-to-arnold-again")
		}
		if stage != swanStageJobs && stage != swanStageJobsDone {
			return nil
		}
		switch {
		case s.flag(p, swanArnoldMetAttr) == 0:
			return variant("helping-arnold")
		case s.arnoldDone(p):
			if s.franklinDone(p) {
				return variant("helping-arnold-talking-to-arnold-after-helping-franklin")
			}
			return variant("helping-arnold-talking-to-arnold-before-helping-franklin")
		case swanFreshCount(p) > 0 || swanCookedCount(p) > 0:
			return variant("helping-arnold-talking-to-arnold-after-fishing")
		default:
			return variant("helping-arnold-talking-to-arnold-again")
		}
	case ctx.NpcID == swanRamaraNPC:
		if stage >= swanStageSeeds && stage < swanStageComplete {
			return variant("finishing-up-talking-to-ramara-du-croissant")
		}
		return nil
	case ctx.NpcID == swanFrumsconeNPC:
		if stage == swanStageArmy {
			if s.flag(p, swanDeclinedAttr) != 0 {
				return variant("talking-to-wizard-frumscone-talking-to-frumscone-after-declining-originally")
			}
			return variant("talking-to-wizard-frumscone")
		}
		if stage == swanStageMalign && s.flag(p, swanBonesGivenAttr) < 7 {
			return variant("talking-to-wizard-frumscone-talking-to-frumscone-again")
		}
		return nil
	case ctx.NpcID == swanMaligniusNPC:
		if stage < swanStageMalign || stage >= swanStageSeeds {
			return nil
		}
		if s.flag(p, swanBonesGivenAttr) >= 7 {
			if s.flag(p, swanCrafterToldAttr) != 0 {
				return variant("back-to-malignius-mortifer")
			}
			return variant("talking-to-malignius-mortifer-talking-to-malignius-again-before-speaking-to-master-crafter")
		}
		if s.flag(p, swanMalignMetAttr) != 0 {
			if p81Has(p, swanBonesItem, 1) {
				return variant(swanBonesVariant)
			}
			return variant("talking-to-malignius-mortifer-talking-to-malignius-again-if-bones-haven-t-been-given-yet")
		}
		return variant("talking-to-malignius-mortifer")
	case swanCrafterNPCs[ctx.NpcID]:
		if stage != swanStageMalign || s.flag(p, swanBonesGivenAttr) < 7 ||
			s.flag(p, swanCrafterToldAttr) != 0 {
			return nil
		}
		if ctx.NpcID != swanCrafterNPC {
			return variant("talking-to-a-master-crafter-talking-to-any-other-master-crafter-including-the-one-with-a-skillcape")
		}
		if s.flag(p, swanCrafterAskAttr) != 0 {
			return variant("talking-to-a-master-crafter-talking-to-the-master-crafter-near-the-door-again")
		}
		return variant("talking-to-a-master-crafter-talking-to-the-non-descript-master-crafter-closest-to-the-door")
	}
	return nil
}

// ---- conditions ----

func (s *swanSong) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "5oNrjZ":
		if event.NpcID == swanHermanNPC {
			return answer(!s.meetsRequirements(p))
		}
	case "i58RVR":
		if event.NpcID == swanHermanNPC {
			return answer(!k132aQuestComplete(s.rt, p, "legends_quest"))
		}
	case "Nh4IiY":
		if event.NpcID == swanHermanNPC {
			return answer(k132aQuestComplete(s.rt, p, "legends_quest"))
		}
	case "FVui5_", "qGO-sR":
		if event.NpcID == swanHermanNPC {
			return answer(true)
		}
	case "2UtCWp", "t-IZuF":
		if event.NpcID == swanHermanNPC {
			return answer(false)
		}
	case "X9X27D", "AfEkRD":
		return answer(swanHasRunes(p))
	case "HPERL1", "dLGcYH":
		return answer(!swanHasRunes(p))
	case "G5F32F":
		return answer(!s.franklinDone(p) && !s.arnoldDone(p))
	case "5w0HRa":
		return answer(s.franklinDone(p) || s.arnoldDone(p))
	case "9eQGwY":
		return answer(!p81Has(p, swanTinderboxItem, 1))
	case "5C-ylb":
		return answer(p81Has(p, swanTinderboxItem, 1))
	case "3mJNZe":
		return answer(s.wallsRepaired(p) == 0 && swanSheetCount(p) == 0)
	case "On3BEQ":
		return answer(!p81Has(p, swanHammerItem, 1))
	case "3mtt9Q", "xkBhJa":
		return answer(false)
	case "v4BY3N":
		return answer(s.wallsRepaired(p) > 0 || swanSheetCount(p) > 0 ||
			s.flag(p, swanSheetsAttr) > 0)
	case "9KFPTE":
		return answer(s.wallsRepaired(p) < len(swanWallTiles) &&
			swanSheetCount(p) >= len(swanWallTiles)-s.wallsRepaired(p))
	case "ZkXjEJ":
		return answer(!p81Has(p, swanNetItem, 1))
	case "lQlQDc":
		return answer(swanFreshCount(p) == 0 && swanCookedCount(p) == 0)
	case "1ZCW1F":
		return answer(p81Has(p, swanRawMonkItem, 1) || p81Has(p, swanMonkfishItem, 1))
	case "BzJxEc":
		return answer(s.flag(p, swanCatchAttr) == 1)
	case "5blqR_":
		return answer(s.flag(p, swanCatchAttr) == 3)
	case "ELjkDo":
		return answer(s.flag(p, swanCatchAttr) == 4)
	case "bahNbb":
		return answer(swanCookedCount(p) == 0 && swanFreshCount(p) > 0)
	case "H3mchg":
		return answer(swanCookedCount(p) > 0 &&
			s.flag(p, swanFishGivenAttr)+swanCookedCount(p) < 5)
	case "QvhCb6":
		return answer(s.flag(p, swanFishGivenAttr) >= 5 ||
			(swanCookedCount(p) > 0 &&
				s.flag(p, swanFishGivenAttr)+swanCookedCount(p) >= 5))
	case "d9xaQv":
		return answer(!s.franklinDone(p))
	case "Of3V37":
		return answer(s.franklinDone(p))
	case "zzi72z", "DATAJE":
		if event.NpcID == swanMaligniusNPC {
			return answer(swanWearingSaradomin(p))
		}
	case "XaV7zM":
		return answer(!p81Has(p, swanBonesItem, 1))
	case "S5TuMT":
		return answer(p81Has(p, swanBonesItem, 1))
	case "g6IK0L":
		return answer(s.flag(p, swanBonesGivenAttr)+s.pendingBones(p) < 7)
	case "s6AEM7":
		return answer(s.flag(p, swanBonesGivenAttr)+s.pendingBones(p) >= 7)
	case "rk1uo7":
		return answer(p81Has(p, swanApronItem, 1))
	case "7M59Tm":
		return answer(!p81Has(p, swanApronItem, 1))
	case "fef4yN":
		return answer(!swanHasPotAndLid(p))
	case "-ie56h":
		return answer(swanHasPotAndLid(p))
	}
	return nil
}

// ---- dialogue events ----

func (s *swanSong) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil || event.NPCID != swanFrumsconeNPC {
		return
	}
	switch event.Option {
	case "Enough of this - I'm off.":
		s.setFlag(event.Player, swanDeclinedAttr, 1)
	case "I'll see what the necromancer needs me to do.":
		if s.stage(event.Player) == swanStageArmy {
			s.quest.SetStage(event.Player, swanStageMalign)
		}
	}
}

func (s *swanSong) fillPlaceholders(event *game.NpcDialogueLineEvent) {
	p, text := event.Player, event.Text
	switch event.NPCID {
	case swanFranklinNPC:
		if strings.Contains(text, "[the broken sections/") {
			remaining := len(swanWallTiles) - s.wallsRepaired(p)
			label := strconv.Itoa(remaining) + " more bits of wall"
			if remaining >= len(swanWallTiles) {
				label = "the broken sections"
			} else if remaining == 1 {
				label = "the last piece of wall"
			}
			text = strings.Replace(text,
				"[the broken sections/[Amount] more bits of wall/the last piece of wall]",
				label, 1)
		}
		if strings.Contains(text, "[[Amount] more/another]") {
			missing := len(swanWallTiles) - s.wallsRepaired(p) - swanSheetCount(p)
			if missing < 1 {
				missing = 1
			}
			label := strconv.Itoa(missing) + " more iron sheets"
			short := strconv.Itoa(missing) + " more"
			if missing == 1 {
				label, short = "another iron sheet", "another"
			}
			text = strings.Replace(text,
				"[[Amount] more/another] iron [sheets/sheet]", label, 1)
			text = strings.Replace(text, "[[Amount] more/another]", short, 1)
		}
	case swanArnoldNPC:
		if strings.Contains(text, "[amount]") {
			remaining := 5 - s.flag(p, swanFishGivenAttr) - swanCookedCount(p)
			if remaining < 0 {
				remaining = 0
			}
			text = strings.Replace(text, "[amount]", strconv.Itoa(remaining), 1)
		}
	case swanMaligniusNPC:
		remaining := 7 - s.flag(p, swanBonesGivenAttr)
		if remaining < 0 {
			remaining = 0
		}
		text = strings.ReplaceAll(text, "[Amount]", strconv.Itoa(remaining))
		text = strings.ReplaceAll(text, "[amount]", strconv.Itoa(remaining))
	}
	event.Text = text
}

func (s *swanSong) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil {
		return
	}
	s.fillPlaceholders(event)
	p, stage, text := event.Player, s.stage(event.Player), event.Text
	switch {
	case event.NPCID == swanHermanNPC:
		switch {
		case stage == 0 && text == "Yes, that's right. And do watch out for the sea trolls!":
			if !s.meetsRequirements(p) {
				s.notifySkills(p)
				return
			}
			s.quest.SetStage(p, swanStageStarted)
		case stage == swanStageInside && text == "Yes, yes... now please excuse us.":
			s.quest.SetStage(p, swanStageJobs)
		case stage == swanStageJobsDone && text == "Yes, please hurry!":
			s.quest.SetStage(p, swanStageArmy)
		}
	case event.NPCID == swanFranklinNPC:
		if strings.HasPrefix(text, "Anyway,") {
			s.setFlag(p, swanFranklinMetAttr, 1)
		}
	case event.NPCID == swanArnoldNPC:
		if strings.Contains(text, "You go catch 5 fresh monkfish") {
			s.setFlag(p, swanArnoldMetAttr, 1)
		}
	case event.NPCID == swanMaligniusNPC:
		if strings.HasPrefix(text, "Firstly, I need 7 bones") {
			s.setFlag(p, swanMalignMetAttr, 1)
		}
	case swanCrafterNPCs[event.NPCID]:
		if text == "Yeah?" ||
			strings.HasPrefix(text, "Hello, and welcome to the Crafting Guild") {
			s.setFlag(p, swanCrafterAskAttr, 1)
		}
		if event.NPCID == swanCrafterNPC &&
			text == "Yeah, yeah. You need to chill out more, dude." {
			s.setFlag(p, swanCrafterToldAttr, 1)
			if stage == swanStageMalign {
				s.quest.SetStage(p, swanStageCrafter)
			}
		}
	case swanWOMNPCs[event.NPCID]:
		if stage == swanStageStarted &&
			text == "Right, 5 Blood runes, 10 Lava runes and 10 Mist runes." {
			s.quest.SetStage(p, swanStageRunes)
		}
		if stage == swanStageColony &&
			text == "Excellent. I think this little tunnel will lead us there..." {
			s.startColonyBattle(p)
		}
	}
}

func (s *swanSong) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if (event.StepID == "v4BY3N" || event.StepID == "9KFPTE") &&
		!p81Has(p, swanHammerItem, 1) {
		p81Give(p, swanHammerItem, 1)
	}
	switch event.StepID {
	case "H3mchg", "QvhCb6":
		s.handInMonkfish(p)
	case "BzJxEc":
		s.spawnFishingTroll(p, swanTroll65NPC)
	case "5blqR_":
		s.spawnFishingTroll(p, swanTroll87NPC)
	case "ELjkDo":
		s.spawnFishingTroll(p, swanTroll101NPC)
	}
}

func (s *swanSong) handInMonkfish(p *game.Player) {
	given := s.flag(p, swanFishGivenAttr)
	hand := swanCookedCount(p)
	if hand > 5-given {
		hand = 5 - given
	}
	if hand > 0 {
		p81Delete(p, swanCookedFishItm, hand)
	}
	total := given + hand
	if total > 5 {
		total = 5
	}
	s.setFlag(p, swanFishGivenAttr, total)
	s.bothJobsDone(p)
}

func (s *swanSong) giveBoneSeeds(p *game.Player) {
	switch {
	case p81Has(p, swanAirtightItem, 1):
		p81Delete(p, swanAirtightItem, 1)
	case p81Has(p, swanPotItem, 1) && p81Has(p, swanPotLidItem, 1):
		p81Delete(p, swanPotItem, 1)
		p81Delete(p, swanPotLidItem, 1)
	default:
		return
	}
	p81Give(p, swanBoneSeedsItem, 1)
	if stage := s.stage(p); stage == swanStageCrafter || stage == swanStageMalign {
		s.quest.SetStage(p, swanStageSeeds)
	}
}

func (s *swanSong) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if swanStageDirectionSteps[event.StepID] {
		event.Handled = true
		return
	}
	switch event.StepID {
	case "wRvY4K", "jATJSI":
		if !swanWOMNPCs[event.NPCID] {
			return
		}
		event.Handled = true
		if swanConsumeRunes(p) {
			s.quest.SetStage(p, swanStageColony)
		}
	case "Wa5fJu":
		event.Handled = true
		if !p81Has(p, swanBookItem, 1) {
			p81Give(p, swanBookItem, 1)
		}
	case "0s9YAn":
		if event.NPCID != swanFranklinNPC {
			return
		}
		event.Handled = true
		s.setFlag(p, swanFranklinMetAttr, 1)
		if !p81Has(p, swanTinderboxItem, 1) {
			p81Give(p, swanTinderboxItem, 1)
		}
	case "OH9j54":
		if event.NPCID != swanFranklinNPC {
			return
		}
		event.Handled = true
		if !p81Has(p, swanHammerItem, 1) {
			p81Give(p, swanHammerItem, 1)
		}
	case "49LcQc":
		if event.NPCID != swanArnoldNPC {
			return
		}
		event.Handled = true
		s.setFlag(p, swanArnoldMetAttr, 1)
		if !p81Has(p, swanNetItem, 1) {
			p81Give(p, swanNetItem, 1)
		}
	case "MpGLgS":
		if event.NPCID != swanMaligniusNPC {
			return
		}
		event.Handled = true
		s.setFlag(p, swanMalignMetAttr, 1)
		if taken := s.pendingBones(p); taken > 0 {
			p81Delete(p, swanBonesItem, taken)
			s.setFlag(p, swanBonesGivenAttr, s.flag(p, swanBonesGivenAttr)+taken)
		}
	case "KIxcN0":
		if event.NPCID != swanMaligniusNPC {
			return
		}
		event.Handled = true
		if !p81Has(p, swanApronItem, 1) {
			p81Give(p, swanApronItem, 1)
		}
	case "v_BJCt":
		if event.NPCID != swanMaligniusNPC {
			return
		}
		event.Handled = true
		s.giveBoneSeeds(p)
	case "wy4re3":
		if event.NPCID != swanMaligniusNPC {
			return
		}
		event.Handled = true
		p81Move(p, swanLandingTile)
	case "WrdUdz":
		event.Handled = true
		if p81Has(p, swanBoneSeedsItem, 1) {
			p81Delete(p, swanBoneSeedsItem, 1)
		}
	case "3yw1h6":
		if event.NPCID != swanHermanNPC {
			return
		}
		event.Handled = true
		s.startQueenFight(p)
		event.Steps = s.variantSteps(swanFinalVariant)
	case "JFCRQM":
		event.Handled = true
		s.ensureQueen(p)
		s.moveToQueen(p)
	case "RV_XI6":
		if event.NPCID != swanHermanNPC {
			return
		}
		event.Handled = true
		event.End = true
		if !s.quest.IsComplete(p) {
			s.quest.Complete(p, CompleteOptions{})
		}
	case "u8lbvG":
		event.Handled = true
		event.Steps = s.variantSteps(swanBonesVariant)
	}
}

// ---- items and objects ----

func (s *swanSong) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		event.NpcID != swanFranklinNPC || event.ItemID != swanIronSheetItem {
		return
	}
	event.Handled = true
	s.play(event.Player, swanFranklinNPC, "helping-franklin-using-iron-sheet-on-franklin")
}

func swanWallIndexAt(loc game.Location) int {
	for i, tile := range swanWallTiles {
		if tile.X == loc.X && tile.Y == loc.Y {
			return i
		}
	}
	return -1
}

func (s *swanSong) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, s.stage(event.Player)
	switch event.ObjectID {
	case swanFireboxObj:
		if stage < swanStageJobs || stage >= swanStageComplete {
			return
		}
		event.Handled = true
		switch event.ItemID {
		case swanLogsItem:
			if s.flag(p, swanFireboxLoadAttr) != 0 || !p81Has(p, swanLogsItem, 1) {
				return
			}
			p81Delete(p, swanLogsItem, 1)
			s.setFlag(p, swanFireboxLoadAttr, 1)
			s.play(p, swanFranklinNPC, "helping-franklin-using-the-logs-on-the-firebox")
		case swanTinderboxItem:
			if s.flag(p, swanFireboxLitAttr) != 0 {
				s.play(p, swanFranklinNPC, "helping-franklin-using-the-tinderbox-on-the-firebox-again")
				return
			}
			if s.flag(p, swanFireboxLoadAttr) == 0 {
				p.SendMessage("There is nothing in the firebox to light.")
				return
			}
			s.setFlag(p, swanFireboxLitAttr, 1)
			s.play(p, swanFranklinNPC, "helping-franklin-using-the-tinderbox-on-the-firebox")
		case swanIronBarItem:
			s.play(p, swanFranklinNPC, "helping-franklin-using-the-iron-bars-on-the-firebox")
		default:
			s.play(p, swanFranklinNPC, "helping-franklin-using-any-other-item-on-the-metal-press-or-firebox")
		}
	case swanPressObject:
		if stage < swanStageJobs || stage >= swanStageComplete {
			return
		}
		event.Handled = true
		switch event.ItemID {
		case swanIronSheetItem:
			s.play(p, swanFranklinNPC, "helping-franklin-using-an-iron-sheet-on-the-metal-press")
		case swanLogsItem, swanTinderboxItem:
			s.play(p, swanFranklinNPC, "helping-franklin-using-the-tinderbox-or-logs-on-the-metal-press")
		case swanIronBarItem:
			if s.flag(p, swanFireboxLitAttr) == 0 {
				s.play(p, swanFranklinNPC, "helping-franklin-attempting-to-flatten-iron-bars-before-lighting-the-firebox")
				return
			}
			p81Delete(p, swanIronBarItem, 1)
			p81Give(p, swanIronSheetItem, 1)
			s.setFlag(p, swanSheetsAttr, s.flag(p, swanSheetsAttr)+1)
			s.play(p, swanFranklinNPC, "helping-franklin-using-an-iron-bar-on-the-metal-press")
		default:
			s.play(p, swanFranklinNPC, "helping-franklin-using-any-other-item-on-the-metal-press-or-firebox")
		}
	case swanWallObject:
		index := swanWallIndexAt(event.Location)
		if index < 0 {
			return
		}
		event.Handled = true
		repaired := s.flag(p, swanWallBitsAttr)&(1<<index) != 0
		switch event.ItemID {
		case swanIronSheetItem:
			if repaired {
				s.play(p, swanFranklinNPC, "helping-franklin-using-iron-sheet-on-an-already-repaired-wall")
				return
			}
			if stage < swanStageJobs || stage >= swanStageComplete ||
				!p81Has(p, swanIronSheetItem, 1) {
				return
			}
			p81Delete(p, swanIronSheetItem, 1)
			s.setFlag(p, swanWallBitsAttr, s.flag(p, swanWallBitsAttr)|(1<<index))
			s.play(p, swanFranklinNPC, "helping-franklin-using-iron-sheet-on-the-broken-wall")
			s.bothJobsDone(p)
		case swanHammerItem:
			if repaired {
				s.play(p, swanFranklinNPC, "helping-franklin-using-hammer-on-an-already-repaired-wall")
			} else {
				s.play(p, swanFranklinNPC, "helping-franklin-using-hammer-on-the-broken-wall")
			}
		default:
			s.play(p, swanFranklinNPC, "helping-franklin-using-any-other-item-on-the-broken-wall")
		}
	case swanRangeObject:
		if event.ItemID != swanFreshFishItem ||
			stage < swanStageJobs || stage >= swanStageJobsDone {
			return
		}
		event.Handled = true
		if !p81Has(p, swanFreshFishItem, 1) {
			return
		}
		p81Delete(p, swanFreshFishItem, 1)
		p81Give(p, swanCookedFishItm, 1)
		p.SendMessage("You cook the fresh monkfish.")
	}
}

func (s *swanSong) handleFishingSpot(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != swanFishingSpot ||
		p81NpcOptionOf(event) != "Net" {
		return false
	}
	p := event.Player
	if s.stage(p) != swanStageJobs || s.flag(p, swanArnoldMetAttr) == 0 {
		return false
	}
	event.Handled = true
	if !p81Has(p, swanNetItem, 1) {
		p.SendMessage("You don't have the right tool to fish there.")
		return true
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p81Give(p, swanFreshFishItem, 1)
	p.PerformAnimation(swanFishingAnim, 0)
	p.SendMessage("You catch a fresh monkfish.")
	s.setFlag(p, swanCatchAttr, s.flag(p, swanCatchAttr)+1)
	s.play(p, swanWOMChathead, "helping-arnold-while-fishing")
	return true
}

func (s *swanSong) spawnFishingTroll(p *game.Player, npcID int) {
	loc := p.Location()
	npc := p81SpawnOwner(s.api, npcID,
		game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p)
	if npc == nil {
		return
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(2)
	}
	s.mu.Lock()
	s.fishing[p] = append(s.fishing[p], npc)
	s.mu.Unlock()
}

func (s *swanSong) installObjects() {
	s.mu.Lock()
	if s.installed {
		s.mu.Unlock()
		return
	}
	s.installed = true
	s.mu.Unlock()
	manager := s.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Register(game.NewGameObject(swanPressObject, swanPressTile, 10, 0, nil), true)
	manager.Register(game.NewGameObject(swanFireboxObj, swanFireboxTile, 10, 0, nil), true)
	for _, tile := range swanWallTiles {
		manager.Register(game.NewGameObject(swanWallObject, tile, 10, 0, nil), true)
	}
}

func (s *swanSong) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if swanGateObjects[event.ObjectID] {
		if p81OptionOf(event) != "open" {
			return
		}
		event.Handled = true
		if p.Location().Y > event.Location.Y {
			p81Move(p, swanGateNorth)
		} else {
			p81Move(p, swanGateSouth)
		}
		return
	}
	if event.ObjectID == swanDeskObject {
		if p81OptionOf(event) != "search" {
			return
		}
		event.Handled = true
		if stage := s.stage(p); stage < swanStageInside || stage >= swanStageComplete {
			return
		}
		if p81Has(p, swanBookItem, 1) {
			p.SendMessage("There is nothing else of interest on the desk.")
			return
		}
		s.play(p, swanWOMChathead, "inside-the-colony-searching-herman-s-desk")
	}
}

// ---- battles ----

func (s *swanSong) startColonyBattle(p *game.Player) {
	if s.stage(p) != swanStageColony {
		return
	}
	s.quest.SetStage(p, swanStageBattle)
	s.setFlag(p, swanTrollsLeftAttr, len(swanBattleTiles))
	s.spawnBattleTrolls(p, len(swanBattleTiles))
}

func (s *swanSong) spawnBattleTrolls(p *game.Player, count int) {
	var spawns []*game.NPC
	for i := 0; i < count && i < len(swanBattleTiles); i++ {
		if npc := p81SpawnOwner(s.api, swanTrollNPC, swanBattleTiles[i], p); npc != nil {
			spawns = append(spawns, npc)
		}
	}
	s.mu.Lock()
	s.battle[p] = spawns
	s.mu.Unlock()
}

func (s *swanSong) ensureBattleTrolls(p *game.Player) {
	left := s.flag(p, swanTrollsLeftAttr)
	s.mu.Lock()
	_, tracked := s.battle[p]
	s.mu.Unlock()
	if left <= 0 || tracked {
		return
	}
	s.spawnBattleTrolls(p, left)
}

func (s *swanSong) startQueenFight(p *game.Player) {
	s.quest.SetStage(p, swanStageQueen)
	s.ensureQueen(p)
}

func (s *swanSong) ensureQueen(p *game.Player) {
	s.mu.Lock()
	_, tracked := s.queens[p]
	s.mu.Unlock()
	if tracked {
		return
	}
	if npc := p81SpawnOwner(s.api, swanQueenNPC, swanQueenTile, p); npc != nil {
		s.mu.Lock()
		s.queens[p] = npc
		s.mu.Unlock()
	}
}

func (s *swanSong) moveToQueen(p *game.Player) {
	s.mu.Lock()
	queen := s.queens[p]
	s.mu.Unlock()
	loc := swanQueenTile
	if queen != nil {
		loc = queen.Location()
	}
	offset := 3
	if p.Location().X > loc.X {
		offset = -3
	}
	p81Move(p, game.Location{X: loc.X + offset, Y: loc.Y, Z: 0})
}

func (s *swanSong) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	switch {
	case event.NpcID == swanTrollNPC && s.stage(p) == swanStageBattle:
		s.mu.Lock()
		spawns := s.battle[p]
		for i, npc := range spawns {
			if npc == event.NPC {
				spawns = append(spawns[:i], spawns[i+1:]...)
				break
			}
		}
		s.battle[p] = spawns
		s.mu.Unlock()
		left := s.flag(p, swanTrollsLeftAttr) - 1
		if left < 0 {
			left = 0
		}
		s.setFlag(p, swanTrollsLeftAttr, left)
		if left == 0 {
			for _, npc := range spawns {
				s.api.RemoveNpc(npc)
			}
			s.mu.Lock()
			delete(s.battle, p)
			s.mu.Unlock()
		}
	case event.NpcID == swanQueenNPC && s.stage(p) == swanStageQueen:
		s.mu.Lock()
		delete(s.queens, p)
		s.mu.Unlock()
		s.quest.SetStage(p, swanStageQueenOK)
		s.play(p, swanWOMChathead, "finishing-up-after-killing-the-sea-troll-queen")
	default:
		s.mu.Lock()
		spawns := s.fishing[p]
		for i, npc := range spawns {
			if npc == event.NPC {
				s.fishing[p] = append(spawns[:i], spawns[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
	}
}

// ---- zones / login ----

func (s *swanSong) handleZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || event.Player.IsPlayerBot() {
		return
	}
	p := event.Player
	if s.stage(p) != swanStageBattle || s.flag(p, swanTrollsLeftAttr) > 0 ||
		s.flag(p, swanEnteredAttr) != 0 {
		return
	}
	s.setFlag(p, swanEnteredAttr, 1)
	s.quest.SetStage(p, swanStageInside)
	s.play(p, swanWOMChathead, "inside-the-colony-after-entering-the-colony")
}

func (s *swanSong) removeTracked(p *game.Player) {
	s.mu.Lock()
	battle, fishing, queen := s.battle[p], s.fishing[p], s.queens[p]
	delete(s.battle, p)
	delete(s.fishing, p)
	delete(s.queens, p)
	s.mu.Unlock()
	for _, npc := range battle {
		s.api.RemoveNpc(npc)
	}
	for _, npc := range fishing {
		s.api.RemoveNpc(npc)
	}
	if queen != nil {
		s.api.RemoveNpc(queen)
	}
}

func (s *swanSong) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.installObjects()
	p := event.Player
	s.rt.refreshQuestList(p, false)
	if p.IsPlayerBot() {
		return
	}
	switch s.stage(p) {
	case swanStageBattle:
		s.ensureBattleTrolls(p)
	case swanStageQueen:
		s.ensureQueen(p)
	}
}

// ---- journal ----

func (s *swanSong) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= swanStageComplete:
		return []string{
			"<str>Herman Caranos asked me to bring the Wise Old Man to the</str>",
			"<str>Piscatoris Fishing Colony to save it from sea trolls.</str>",
			"<str>I fought the trolls, helped repair the Colony, raised an army</str>",
			"<str>of skeleton magi with Malignius Mortifer, and slew the</str>",
			"<str>Sea Troll Queen.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage == 0:
		return []string{
			"I can start this quest by talking to <col=800000>Herman Caranos</col>",
			"at the <col=800000>Piscatoris Fishing Colony</col>.",
			"",
			"I need to have completed <col=800000>One Small Favour</col> and",
			"<col=800000>Garden of Tranquillity</col>.",
		}
	case stage == swanStageStarted:
		return []string{
			"Herman Caranos asked me to fetch the <col=800000>Wise Old Man</col>",
			"from Draynor Village to save the Colony from sea trolls.",
		}
	case stage == swanStageRunes:
		return []string{
			"The <col=800000>Wise Old Man</col> will help, but he needs",
			"<col=800000>5 blood runes</col>, <col=800000>10 lava runes</col> and",
			"<col=800000>10 mist runes</col> first.",
		}
	case stage == swanStageColony:
		return []string{
			"The <col=800000>Wise Old Man</col> is waiting outside the Colony.",
			"",
			"I should talk to him and get ready to fight the sea trolls.",
		}
	case stage == swanStageBattle:
		if left := s.flag(p, swanTrollsLeftAttr); left > 0 {
			return []string{"I am fighting the sea trolls outside the Colony. " +
				strconv.Itoa(left) + " are still alive."}
		}
		return []string{"The sea trolls are dead. I should talk to the",
			"<col=800000>Wise Old Man</col> and enter the Colony."}
	case stage == swanStageInside:
		return []string{
			"I entered the Colony. The <col=800000>Wise Old Man</col> asked me",
			"to find <col=800000>Herman Caranos</col> in his office in the",
			"eastern building.",
		}
	case stage == swanStageJobs:
		lines := []string{"Herman asked me to make myself useful around the Colony.", ""}
		if s.franklinDone(p) {
			lines = append(lines, "<str>I repaired the Colony's western wall with iron sheets.</str>")
		} else {
			lines = append(lines, "I should help <col=800000>Franklin</col> repair the western wall ("+
				strconv.Itoa(s.wallsRepaired(p))+"/5 sections).")
		}
		if s.arnoldDone(p) {
			lines = append(lines, "<str>I gave Arnold the five cooked fresh monkfish.</str>")
		} else {
			lines = append(lines, "I should bring <col=800000>Arnold</col> five cooked fresh monkfish ("+
				strconv.Itoa(s.flag(p, swanFishGivenAttr))+"/5).")
		}
		return lines
	case stage == swanStageJobsDone:
		return []string{
			"I helped both <col=800000>Franklin</col> and <col=800000>Arnold</col>.",
			"",
			"I should report back to <col=800000>Herman Caranos</col>.",
		}
	case stage == swanStageArmy:
		return []string{
			"The Wise Old Man needs an army to wipe out the trolls.",
			"",
			"I should ask <col=800000>Wizard Frumscone</col> in the basement of",
			"the Wizards' Guild in Yanille for help.",
		}
	case stage == swanStageMalign:
		return []string{
			"Wizard Frumscone sent me to the necromancer",
			"<col=800000>Malignius Mortifer</col>, south of Falador.",
			"",
			"He needs 7 normal bones (" + strconv.Itoa(s.flag(p, swanBonesGivenAttr)) +
				"/7) and I",
			"must ask the <col=800000>master crafters</col> in the Crafting Guild",
			"how to carry his bone seeds.",
		}
	case stage == swanStageCrafter:
		return []string{
			"The master crafter said the bone seeds must be carried in a",
			"<col=800000>pot with a pot lid</col>.",
			"",
			"I should take an airtight pot back to <col=800000>Malignius Mortifer</col>.",
		}
	case stage == swanStageSeeds:
		return []string{
			"Malignius Mortifer gave me the <col=800000>bone seeds</col> and",
			"teleported me back to the Colony.",
			"",
			"I should talk to <col=800000>Herman Caranos</col> and open the pot.",
		}
	case stage == swanStageQueen:
		return []string{
			"The skeleton magi defeated the trolls, but the",
			"<col=800000>Sea Troll Queen</col> struck down the Wise Old Man.",
			"",
			"I must defeat her myself.",
		}
	case stage == swanStageQueenOK:
		return []string{
			"I defeated the <col=800000>Sea Troll Queen</col>!",
			"",
			"I should talk to <col=800000>Herman Caranos</col> for my reward.",
		}
	}
	return nil
}

func registerSwanSong(rt *runtime, api *plugins.Api) *swanSong {
	s := &swanSong{
		rt: rt, api: api,
		battle:  map[*game.Player][]*game.NPC{},
		fishing: map[*game.Player][]*game.NPC{},
		queens:  map[*game.Player]*game.NPC{},
	}
	for _, attr := range []string{
		swanFranklinMetAttr, swanFireboxLoadAttr, swanFireboxLitAttr,
		swanSheetsAttr, swanWallBitsAttr, swanArnoldMetAttr,
		swanFishGivenAttr, swanCatchAttr, swanMalignMetAttr,
		swanBonesGivenAttr, swanCrafterAskAttr, swanCrafterToldAttr,
		swanDeclinedAttr, swanEnteredAttr, swanTrollsLeftAttr,
	} {
		api.PersistAttribute(attr, 0)
	}
	coins := swanCoinsItem
	s.quest = rt.registerQuest(api, QuestDef{
		Key: "swan_song", Name: swanPage,
		VarpID: swanVarp, HasVarp: true,
		VarbitID: swanVarbit, HasVarbit: true,
		VarpValue: func(stage int, p *game.Player) int {
			if stage >= swanStageComplete {
				return 200
			}
			return stage
		},
		StartedValue:    intPtr(swanStageStarted),
		CompletionValue: intPtr(swanStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: 15000, Label: "Magic"},
			{SkillID: game.SkillPrayer, Amount: 10000, Label: "Prayer"},
			{SkillID: game.SkillFishing, Amount: 50000, Label: "Fishing"},
		},
		RewardItemID:    &coins,
		RewardItemLabel: "25,000 Coins",
		OtherRewards: []string{
			"Access to the Piscatoris Fishing Colony",
			"Ability to fish monkfish",
			"Free passage on Kathy Corkat's boat",
		},
		BuildJournal: s.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			// registerQuest adds one coin; top up to 25,000.
			giveReward(p, swanCoinsItem, 24999)
			p.Skills().AddExperiences(game.SkillMagic, 15000)
			p.Skills().AddExperiences(game.SkillPrayer, 10000)
			p.Skills().AddExperiences(game.SkillFishing, 50000)
		},
	})
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", s.handleLine)
	api.OnCustomEvent("npc-dialogue:condition", s.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	noted := false
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(s.handleItemOnNpc, nil)
	api.OnNpcInteraction("Fishing spot", map[string]plugins.NpcInteractionHandler{
		"Net": s.handleFishingSpot,
	})
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnZoneEnter(swanColonyZone.pluginZone(), s.handleZoneEnter)
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		s.installObjects()
	})
	api.OnPlayerLogin(s.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			s.removeTracked(event.Player)
		}
	})
	return s
}
