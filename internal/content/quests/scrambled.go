package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Scrambled! (members), ported from Scrambled.Quest.js
// (1,392 lines).
//
// The words come from the "Scrambled!" transcript page; this
// selects the variant for Alan, King, the blacksmith and
// King's men (Nezketi/Kauayotl/Acatzin), answers the
// step-id conditions, runs the egg-fall scene, the three
// men's tasks (whetstone/axe, damiana tea, cart), the three
// replacement-egg piles and their guardians, the judging,
// the cache egg jigsaw (interface 922) and the finale.
//
// Stages (varbit 16758 in varp 4748, the captured scale):
// 2 started, 4 confirmed, 6 egg fell, 8 inspected, 10/12
// king rallied/briefed, 14 rally the men, 16 gathered, 18
// plan (gather eggs), 19 two eggs given, 20 all given, 22
// judged, 24 fixing (jigsaw), 26 fixed, 28 finale, 30
// complete. The men's states ride varbits 16759/16764/16765,
// the eggs 16766/16769/16770, egg visibility 16994 and the
// workbench nails 16995, all mirrored from persisted
// attributes exactly as upstream.
//
// Rewards: 1 Quest point, 5,000 Construction/Cooking/
// Smithing XP; the pet Egg from the egg on the wall and
// Alan's bones afterwards.
//
// Gaps (upstream's own, kept): the egg piles, whetstone,
// cart, damiana and workbench are the cache locs upstream
// names; searching a pile spawns its guardian owner-only.
// Go seams named: the jigsaw's already-open check needs a
// sender with IsSubInterfaceOpen (absent = reopen, which
// re-locks solved pieces); item-on-object tea/water routes
// key on the object definition name (Oven/Stove/Water
// Pump/Fountain) through the api definition resolver, so
// with no resolver those two routes stay closed while the
// rest of the quest runs.

const (
	scrPage         = "Scrambled!"
	scrVarbitStage  = 16758
	scrVarp         = 4748
	scrStageStarted = 2
	scrStageConfirm = 4
	scrStageEggFell = 6
	scrStageInspect = 8
	scrStageRallied = 10
	scrStageBriefed = 12
	scrStageMen     = 14
	scrStageGather  = 16
	scrStagePlan    = 18
	scrStageTwoEggs = 19
	scrStageGiven   = 20
	scrStageJudged  = 22
	scrStageFixing  = 24
	scrStageFixed   = 26
	scrStageFinale  = 28
	scrStageDone    = 30

	scrVarbitEggVisible = 16994
	scrVarbitNails      = 16995

	scrAlanNPC        = 14475
	scrAlanCutNPC     = 14476
	scrEggVisibleNPC  = 14487
	scrFallenEggNPC   = 14479
	scrEggSplatAnim   = 12308
	scrBrokenEggNPC   = 14488
	scrEggFixNPC      = 14489
	scrKingNPC        = 14496
	scrBlacksmithNPC  = 14509
	scrScrollItem     = 30972
	scrPetEggItem     = 30970
	scrAlansBonesItem = 30973
	scrDamianaLeaves  = 30977
	scrDamianaWater   = 30979
	scrDamianaTeaBowl = 30981
	scrDamianaTeaCup  = 30985
	scrDamagedAxe     = 30989
	scrFixedAxe       = 30990
	scrEmptyCup       = 1980
	scrBowl           = 1923
	scrBowlWater      = 1921
	scrBowlHotWater   = 4456
	scrCupOfTea       = 1978
	scrHammer         = 2347
	scrSaw            = 8794
	scrPlank          = 960
	scrIronNails      = 4820

	scrWhetstoneObj = 56936
	scrCartObj      = 56941
	scrWorkbenchObj = 56945
	scrDamianaObj   = 56935

	scrBitsAttr    = "quest.scrambled.bits"
	scrVersionAttr = "scrambled:version"
	scrVersion     = 2
	scrJigsawAttr  = "scrambled:jigsaw"

	scrBitCitizenMet = 1
	scrBitWorkbench  = 1 << 1
	scrBitPetEgg     = 1 << 2
	scrBitAxe        = 1 << 3
	scrBitKauayotl   = 1 << 4
	scrBitAcatzin    = 1 << 5

	scrJigsawGroup    = 922
	scrJigsawChild    = 7
	scrJigsawDBRow    = 5397
	scrJigsawVarp     = 4756
	scrJigsawProgVarp = 4749
	scrJigsawLock     = 7970
	scrJigsawPieces   = 26
	scrJigsawTrigger  = 1 << 23
)

var scrJigsawPositions = [][2]int{
	{194, 121}, {217, 27}, {260, 22}, {250, 41}, {175, 58}, {198, 60},
	{288, 71}, {231, 71}, {231, 99}, {257, 113}, {273, 115}, {306, 119},
	{243, 149}, {309, 160}, {269, 177}, {297, 217}, {252, 213}, {244, 255},
	{199, 248}, {222, 199}, {187, 210}, {149, 179}, {209, 160}, {165, 141},
	{157, 103}, {196, 105},
}

type scrEgg struct {
	key, giveMan, setupStep, pileVariant string
	giveVariant, giveAgainVariant        string
	varbit, itemID, objectID, guardianID int
	objectTile, guardianTile             game.Location
}

var scrEggs = []scrEgg{
	{
		key: "chicken", varbit: 16770, itemID: 30967, objectID: 56926,
		objectTile: game.Location{X: 1238, Y: 3137}, guardianID: 14510,
		guardianTile: game.Location{X: 1239, Y: 3137},
		pileVariant:  "talking-to-king-after-gathering-all-her-men-interacting-with-the-pile-of-eggs-large-chicken-s-egg-pile",
		giveMan:      "acatzin", setupStep: "0pMMZD",
		giveVariant:      "after-collecting-the-three-eggs-talking-to-acatzin",
		giveAgainVariant: "after-collecting-the-three-eggs-talking-to-acatzin-talking-to-acatzin-again",
	},
	{
		key: "jaguar", varbit: 16766, itemID: 30969, objectID: 56932,
		objectTile: game.Location{X: 1332, Y: 3122}, guardianID: 14512,
		guardianTile: game.Location{X: 1329, Y: 3122},
		pileVariant:  "talking-to-king-after-gathering-all-her-men-interacting-with-the-pile-of-eggs-jaguar-s-egg-pile",
		giveMan:      "nezketi", setupStep: "NXRXMq",
		giveVariant:      "after-collecting-the-three-eggs-nezketi",
		giveAgainVariant: "after-collecting-the-three-eggs-nezketi-talking-to-nezketi-again",
	},
	{
		key: "dragon", varbit: 16769, itemID: 30968, objectID: 56929,
		objectTile: game.Location{X: 1259, Y: 9482}, guardianID: 14511,
		guardianTile: game.Location{X: 1257, Y: 9482},
		pileVariant:  "talking-to-king-after-gathering-all-her-men-interacting-with-the-pile-of-eggs-red-dragon-s-egg-pile",
		giveMan:      "kauayotl", setupStep: "teOflj",
		giveVariant:      "after-collecting-the-three-eggs-kauayotl",
		giveAgainVariant: "after-collecting-the-three-eggs-kauayotl-talking-to-kauayotl-again",
	},
}

type scrMan struct {
	key        string
	varbit     int
	npcID      int
	townTile   game.Location
	templeTile game.Location
	remindVar  string
}

var scrMen = []scrMan{
	{key: "nezketi", varbit: 16759, npcID: 14503,
		townTile: game.Location{X: 1224, Y: 3104}, templeTile: game.Location{X: 1246, Y: 3167},
		remindVar: "talking-to-king-after-gathering-all-her-men-talking-to-king-s-men-again-talking-to-nezketi"},
	{key: "kauayotl", varbit: 16764, npcID: 14504,
		townTile: game.Location{X: 1252, Y: 3107}, templeTile: game.Location{X: 1248, Y: 3165},
		remindVar: "talking-to-king-after-gathering-all-her-men-talking-to-king-s-men-again-talking-to-kauayotl"},
	{key: "acatzin", varbit: 16765, npcID: 14505,
		townTile: game.Location{X: 1228, Y: 3117}, templeTile: game.Location{X: 1246, Y: 3165},
		remindVar: "talking-to-king-after-gathering-all-her-men-talking-to-king-s-men-again-talking-to-acatzin"},
}

func scrManByKey(key string) *scrMan {
	for i := range scrMen {
		if scrMen[i].key == key {
			return &scrMen[i]
		}
	}
	return nil
}

func scrManByNPC(npcID int) *scrMan {
	for i := range scrMen {
		if scrMen[i].npcID == npcID {
			return &scrMen[i]
		}
	}
	return nil
}

var scrCitizenNPCs = map[int]bool{
	14763: true, 14764: true, 14765: true, 14766: true,
	14767: true, 14768: true, 14769: true, 14770: true, 14773: true,
}

var scrOldStageMap = map[int]int{1: 6, 2: 8, 3: 14, 4: 16, 5: 18, 6: 20, 7: 24, 8: 30}

type scrambled struct {
	rt        *runtime
	api       *plugins.Api
	quest     *Quest
	scenes    *QuestScenes
	tracked   map[*game.Player]map[string]*game.NPC
	teaAction map[*game.Player]string
}

// ---- state helpers ----

func (s *scrambled) bits(p *game.Player) int { return p81Attr(p, scrBitsAttr) }

func (s *scrambled) hasBit(p *game.Player, bit int) bool { return s.bits(p)&bit != 0 }

func (s *scrambled) setBit(p *game.Player, bit int) {
	p.SetAttribute(scrBitsAttr, s.bits(p)|bit)
}

func scrStateKey(kind, key string) string { return "scrambled:" + kind + "-" + key }

func (s *scrambled) sendVarbit(p *game.Player, varbit, value int, kind, key string) {
	p.SetAttribute(scrStateKey(kind, key), value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

func (s *scrambled) man(p *game.Player, key string) int {
	return p81Attr(p, scrStateKey("man", key))
}

func (s *scrambled) setMan(p *game.Player, key string, value int) {
	s.sendVarbit(p, scrManByKey(key).varbit, value, "man", key)
}

func (s *scrambled) eggValue(p *game.Player, egg *scrEgg) int {
	return p81Attr(p, scrStateKey("egg", egg.key))
}

func (s *scrambled) setEgg(p *game.Player, egg *scrEgg, value int) {
	s.sendVarbit(p, egg.varbit, value, "egg", egg.key)
}

func (s *scrambled) nailsTaken(p *game.Player) bool {
	return p81Attr(p, scrStateKey("misc", "nails")) > 0
}

func scrFull(p *game.Player) bool { return p81FreeSlots(p) < 1 }

func scrHasAnyBowl(p *game.Player) bool {
	return p81Has(p, scrBowl, 1) || p81Has(p, scrBowlWater, 1) ||
		p81Has(p, scrBowlHotWater, 1) || p81Has(p, scrDamianaWater, 1) ||
		p81Has(p, scrDamianaTeaBowl, 1)
}

func scrHasAnyTea(p *game.Player) bool {
	return p81Has(p, scrDamianaTeaBowl, 1) || p81Has(p, scrDamianaTeaCup, 1) ||
		p81Has(p, scrCupOfTea, 1)
}

func scrHasAllCartItems(p *game.Player) bool {
	return p81Has(p, scrPlank, 2) && p81Has(p, scrIronNails, 6) &&
		p81Has(p, scrHammer, 1) && p81Has(p, scrSaw, 1)
}

func (s *scrambled) meetsRequirements(p *game.Player) bool {
	if !k132aQuestComplete(s.rt, p, "children_of_the_sun") {
		return false
	}
	return p.Skills().MaxLevel(game.SkillConstruction) >= 38 &&
		p.Skills().MaxLevel(game.SkillCooking) >= 36 &&
		p.Skills().MaxLevel(game.SkillSmithing) >= 35
}

func (s *scrambled) notifyRequirements(p *game.Player) {
	if !k132aQuestComplete(s.rt, p, "children_of_the_sun") {
		p.SendMessage("You must have completed Children of the Sun to start this quest.")
	}
	if p.Skills().MaxLevel(game.SkillConstruction) < 38 {
		p.SendMessage("You need a Construction level of at least 38 to start this quest.")
	}
	if p.Skills().MaxLevel(game.SkillCooking) < 36 {
		p.SendMessage("You need a Cooking level of at least 36 to start this quest.")
	}
	if p.Skills().MaxLevel(game.SkillSmithing) < 35 {
		p.SendMessage("You need a Smithing level of at least 35 to start this quest.")
	}
}

func (s *scrambled) setStage(p *game.Player, stage int) {
	if s.quest.GetStage(p) != stage {
		s.quest.SetStage(p, stage)
	}
}

// ---- owner-only spawns and ground items ----

func (s *scrambled) spawnTracked(p *game.Player, key string, id int, tile game.Location) {
	m := s.tracked[p]
	if m == nil {
		m = map[string]*game.NPC{}
		s.tracked[p] = m
	}
	if m[key] != nil {
		return
	}
	if npc := p81SpawnOwner(s.api, id, tile, p); npc != nil {
		m[key] = npc
	}
}

func (s *scrambled) removeTracked(p *game.Player, key string) {
	m := s.tracked[p]
	if m == nil {
		return
	}
	if npc := m[key]; npc != nil {
		s.api.RemoveNpc(npc)
		delete(m, key)
	}
}

func (s *scrambled) removeAllTracked(p *game.Player) {
	for _, npc := range s.tracked[p] {
		s.api.RemoveNpc(npc)
	}
	delete(s.tracked, p)
}

func (s *scrambled) ensureSpawns(p *game.Player) {
	if p == nil || p.IsBot || s.quest == nil {
		return
	}
	stage := s.quest.GetStage(p)
	if stage < scrStageEggFell {
		s.spawnTracked(p, "alan", scrAlanNPC, game.Location{X: 1247, Y: 3167})
	} else {
		s.removeTracked(p, "alan")
	}
	s.removeTracked(p, "egg-ground")
	s.removeTracked(p, "egg-temple")
	s.removeTracked(p, "egg-fix")
	switch {
	case stage >= scrStageEggFell && stage <= scrStagePlan:
		s.spawnTracked(p, "egg-ground", scrBrokenEggNPC, game.Location{X: 1247, Y: 3170})
	case stage >= scrStageTwoEggs && stage < scrStageFixing:
		s.spawnTracked(p, "egg-temple", scrBrokenEggNPC, game.Location{X: 1244, Y: 3168})
	case stage >= scrStageFixing && stage < scrStageFinale:
		s.spawnTracked(p, "egg-fix", scrEggFixNPC, game.Location{X: 1244, Y: 3168})
	}
	for i := range scrMen {
		s.removeTracked(p, "man-town-"+scrMen[i].key)
		s.removeTracked(p, "man-temple-"+scrMen[i].key)
	}
	if stage >= scrStageMen && stage < scrStageGather {
		for i := range scrMen {
			s.spawnTracked(p, "man-town-"+scrMen[i].key, scrMen[i].npcID, scrMen[i].townTile)
		}
	} else if stage >= scrStageGather {
		for i := range scrMen {
			s.spawnTracked(p, "man-temple-"+scrMen[i].key, scrMen[i].npcID, scrMen[i].templeTile)
		}
	}
	for i := range scrEggs {
		key := "guardian-" + scrEggs[i].key
		if s.eggValue(p, &scrEggs[i]) == 2 {
			s.spawnTracked(p, key, scrEggs[i].guardianID, scrEggs[i].guardianTile)
		} else {
			s.removeTracked(p, key)
		}
	}
	if stage >= scrStageFinale {
		s.spawnTracked(p, "pet-egg", scrEggVisibleNPC, game.Location{X: 1247, Y: 3170})
	} else {
		s.removeTracked(p, "pet-egg")
	}
}

func (s *scrambled) ensureGroundItem(p *game.Player, itemID, amount int, tile game.Location) {
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, itemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		itemID, amount, nil, false, -1, false, nil))
}

func (s *scrambled) ensureGroundItems(p *game.Player) {
	if p == nil || s.quest == nil {
		return
	}
	stage := s.quest.GetStage(p)
	if stage >= scrStageInspect && stage < scrStagePlan && !scrHasAnyBowl(p) {
		s.ensureGroundItem(p, scrBowl, 1, game.Location{X: 1229, Y: 3119})
	}
	if stage >= scrStageMen && stage < scrStagePlan && !p81Has(p, scrPlank, 2) {
		s.ensureGroundItem(p, scrPlank, 2, game.Location{X: 1238, Y: 3076})
	}
	if stage >= scrStageInspect && stage < scrStagePlan && !p81Has(p, scrHammer, 1) {
		s.ensureGroundItem(p, scrHammer, 1, game.Location{X: 1207, Y: 3108})
	}
	if stage >= scrStageInspect && stage < scrStagePlan && !p81Has(p, scrSaw, 1) {
		s.ensureGroundItem(p, scrSaw, 1, game.Location{X: 1212, Y: 3093})
	}
}

func (s *scrambled) handleZoneEnter(event *plugins.ZoneEvent) {
	s.ensureSpawns(event.Player)
	s.ensureGroundItems(event.Player)
}

// ---- dialogue selection ----

func (s *scrambled) selectGatherVariant(p *game.Player, egg *scrEgg) string {
	stage := s.quest.GetStage(p)
	if stage >= scrStageFixed {
		return "judging-the-eggs-talking-to-any-of-king-s-men-before-putting-humphrey-dumphrey-back-together"
	}
	if stage >= scrStageFixing {
		return ""
	}
	if stage >= scrStageGiven {
		return "judging-the-eggs"
	}
	if stage < scrStagePlan {
		return "talking-to-king-after-gathering-all-her-men-talking-to-any-of-king-s-men-at-the-temple"
	}
	if s.eggValue(p, egg) >= 4 {
		return egg.giveAgainVariant
	}
	if p81Has(p, egg.itemID, 1) {
		return egg.giveVariant
	}
	return scrManByKey(egg.giveMan).remindVar
}

func (s *scrambled) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	variant := ""
	switch npcID {
	case scrAlanNPC:
		if s.quest.GetStage(p) < scrStageEggFell {
			variant = "starting-off"
		}
	case scrKingNPC:
		stage := s.quest.GetStage(p)
		switch {
		case stage >= scrStageDone:
			variant = "post-quest-dialogue-king"
		case stage >= scrStageGather:
			variant = "talking-to-king-after-gathering-all-her-men"
		case stage >= scrStageMen:
			variant = "starting-off-the-great-fall-talking-to-king-again"
		case stage >= scrStageInspect:
			if s.hasBit(p, scrBitCitizenMet) {
				variant = "starting-off-the-great-fall-talking-to-the-king-the-bartender"
			} else {
				variant = "starting-off-the-great-fall-talking-to-king-first-without-talking-to-anyone-else"
			}
		}
	case scrBlacksmithNPC:
		if s.man(p, "acatzin") >= 3 && s.man(p, "acatzin") < 7 {
			if s.man(p, "acatzin") >= 4 {
				variant = "all-the-king-s-men-talking-to-the-blacksmith-talking-to-the-blacksmith-after-repairing-the-whetstone"
			} else {
				variant = "all-the-king-s-men-talking-to-the-blacksmith"
			}
		}
	case 14505: // Acatzin
		switch {
		case s.quest.IsComplete(p):
			variant = "post-quest-dialogue-acatzin"
		case s.quest.GetStage(p) >= scrStageFinale || s.man(p, "acatzin") >= 7:
			variant = s.selectGatherVariant(p, &scrEggs[0])
		case s.man(p, "acatzin") == 0:
			variant = "all-the-king-s-men-talking-to-acatzin"
		case p81Has(p, scrFixedAxe, 1) || p81Has(p, scrDamagedAxe, 1):
			variant = "all-the-king-s-men-talking-to-the-blacksmith-talking-to-acatzin-after-receiving-the-axe"
		default:
			variant = "all-the-king-s-men-talking-to-acatzin-subsequent-dialogue-with-acatzin"
		}
	case 14503: // Nezketi
		switch {
		case s.quest.IsComplete(p):
			variant = "post-quest-dialogue-nezketi"
		case s.quest.GetStage(p) >= scrStageFinale || s.man(p, "nezketi") >= 7:
			variant = s.selectGatherVariant(p, &scrEggs[1])
		case s.man(p, "nezketi") == 0:
			variant = "all-the-king-s-men-talking-to-nezketi"
		case scrHasAnyTea(p):
			variant = "all-the-king-s-men-talking-to-nezketi-talking-to-nezketi-with-brewed-tea"
		default:
			variant = "all-the-king-s-men-talking-to-nezketi-subsequent-dialogue-with-nezketi"
		}
	case 14504: // Kauayotl
		switch {
		case s.quest.IsComplete(p):
			variant = "post-quest-dialogue-kauayotl"
		case s.quest.GetStage(p) >= scrStageFinale || s.man(p, "kauayotl") >= 7:
			variant = s.selectGatherVariant(p, &scrEggs[2])
		case s.man(p, "kauayotl") == 0:
			variant = "all-the-king-s-men-talking-to-kauayotl"
		case s.man(p, "kauayotl") >= 3:
			variant = "all-the-king-s-men-talking-to-kauayotl-talking-to-kauayotl-after-fixing-the-cart"
		default:
			variant = "all-the-king-s-men-talking-to-kauayotl-subsequent-dialogue-with-kauayotl"
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(scrPage, variant)
}

func (s *scrambled) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.StepID == "" {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "XIV3xs", "8wyNJx", "HpBDKB": // profanity on
		return p81Answer(false)
	case "31iRqs", "7O2bIU", "4D6mHx": // profanity off
		return p81Answer(true)
	case "nqU4Qn":
		return p81Answer(true)
	case "jd3uiy":
		return p81Answer(p.Skills().MaxLevel(game.SkillSmithing) < 35)
	case "sX4CDu":
		return p81Answer(p.Skills().MaxLevel(game.SkillSmithing) >= 35)
	case "iqpELc":
		return p81Answer(!p81Has(p, scrHammer, 1))
	case "81aaOL":
		return p81Answer(p81Has(p, scrHammer, 1))
	case "wJL8nr", "m0_j_t", "WjYKqn":
		return p81Answer(scrFull(p))
	case "bq8dgW":
		return p81Answer(!scrFull(p))
	case "DRj_is":
		return p81Answer(p81Has(p, scrDamagedAxe, 1))
	case "j7DTpN":
		return p81Answer(p81Has(p, scrFixedAxe, 1))
	case "0GmlhG":
		return p81Answer(p81Has(p, scrEmptyCup, 1))
	case "nFi8iD":
		return p81Answer(!p81Has(p, scrEmptyCup, 1))
	case "1cNTsz":
		return p81Answer(s.teaAction[p] == "leaves-on-cup")
	case "oZjb1-":
		return p81Answer(s.teaAction[p] == "leaves-on-bowl")
	case "jHtr8H":
		return p81Answer(s.teaAction[p] == "leaves-on-water")
	case "_4z3lk":
		return p81Answer(s.teaAction[p] == "leaves-on-hot")
	case "SINu3i":
		return p81Answer(s.teaAction[p] == "boil")
	case "aLq4lu":
		return p81Answer(p81Has(p, scrDamianaTeaBowl, 1))
	case "2Lt2Ms":
		return p81Answer(p81Has(p, scrCupOfTea, 1))
	case "Xng0jB":
		return p81Answer(p81Has(p, scrDamianaTeaCup, 1))
	case "SAFyQ6":
		return p81Answer(p.Skills().MaxLevel(game.SkillConstruction) < 38)
	case "YBtv6Z":
		return p81Answer(p.Skills().MaxLevel(game.SkillConstruction) >= 38)
	case "L_ogIR":
		return p81Answer(!scrHasAllCartItems(p))
	case "5uVvuD":
		return p81Answer(scrHasAllCartItems(p))
	}
	// Egg-pile conditions: attempt / take / full, per pile.
	pileSteps := []struct {
		eggIdx                   int
		attempt, take, fullSpace string
	}{
		{0, "spety9", "2UjyxQ", "-HzjUb"},
		{1, "JuFOIQ", "470ssp", "4Gi17J"},
		{2, "tGBrGi", "Q8GqFE", "CWV8aX"},
	}
	for _, pile := range pileSteps {
		value := s.eggValue(p, &scrEggs[pile.eggIdx])
		switch event.StepID {
		case pile.attempt:
			return p81Answer(value == 1)
		case pile.take:
			return p81Answer(value == 3 && !scrFull(p))
		case pile.fullSpace:
			return p81Answer(value == 3 && scrFull(p))
		}
	}
	return nil
}

func (s *scrambled) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	switch event.NPCID {
	case scrAlanNPC:
		if event.Option == "Yes." && stage == 0 {
			if !s.meetsRequirements(p) {
				s.notifyRequirements(p)
				return
			}
			p.SetAttribute(scrVersionAttr, scrVersion)
			s.setStage(p, scrStageStarted)
			p.SendMessage("You've started a new quest: <col=0ab0ff>Scrambled!</col>")
		} else if event.Option == "Of course!" && stage == scrStageStarted {
			s.setStage(p, scrStageConfirm)
		}
	case 14505:
		if event.Option == "I can talk to the blacksmith." && s.man(p, "acatzin") < 3 {
			s.setMan(p, "acatzin", 3)
		}
	case 14503:
		if event.Option == "I can get you some tea." && s.man(p, "nezketi") < 2 {
			s.setMan(p, "nezketi", 2)
		}
	case 14504:
		if event.Option == "I see. Well, maybe I can help out with that?" && s.man(p, "kauayotl") < 2 {
			s.setMan(p, "kauayotl", 2)
		}
	}
}

func (s *scrambled) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, line := event.Player, event.Text
	stage := s.quest.GetStage(p)
	if stage == scrStageFinale && (line == "Bollocks." || line == ".") {
		if !s.quest.IsComplete(p) {
			s.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if event.NPCID == scrKingNPC {
		if stage == scrStageInspect && strings.Contains(line, "They'll be up to the task") {
			s.setStage(p, scrStageRallied)
			s.setStage(p, scrStageBriefed)
		} else if stage == scrStageBriefed &&
			strings.Contains(line, "Nezketi should be in the temple just south of here") {
			s.setStage(p, scrStageMen)
			s.ensureSpawns(p)
		}
		return
	}
	if strings.Contains(line, "No, it's necessary") && stage == scrStageJudged {
		s.setStage(p, scrStageFixing)
		s.ensureSpawns(p)
		s.rt.p81Later(p, 1, func() {
			if p.IsRegistered() && s.quest.GetStage(p) == scrStageFixing {
				s.openJigsaw(p)
			}
		})
		return
	}
	if scrManByNPC(event.NPCID) != nil &&
		strings.Contains(line, "I'll be back once I have some eggs") &&
		stage == scrStageGather {
		s.setStage(p, scrStagePlan)
		for i := range scrEggs {
			if s.eggValue(p, &scrEggs[i]) == 0 {
				s.setEgg(p, &scrEggs[i], 1)
			}
		}
	}
}

func (s *scrambled) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == "nqU4Qn" && s.quest.GetStage(event.Player) == scrStageEggFell {
		s.setStage(event.Player, scrStageInspect)
	}
}

// ---- egg-fall scene ----

func (s *scrambled) playEggFallScene(p *game.Player) {
	if s.scenes.Get(p) != nil {
		return
	}
	s.scenes.Controls(p, true, true)
	s.scenes.Fade(p, true)
	s.scenes.Later(p, 2, func() {
		if s.quest.GetStage(p) != scrStageConfirm {
			return
		}
		s.removeTracked(p, "alan")
		p81Move(p, game.Location{X: 1247, Y: 3167})
		scene := s.scenes.Open(p, "scrambled-egg-fall",
			[]SceneBounds{{MinX: 1244, MaxX: 1250, MinY: 3163, MaxY: 3172, Z: 0}},
			SceneRules{}, OpenOptions{})
		face := SourceTile{X: 1247, Y: 3170}
		s.scenes.Actor(scene, scrAlanCutNPC, SourceTile{X: 1247, Y: 3166}, &face)
		egg := s.scenes.Actor(scene, scrEggVisibleNPC, SourceTile{X: 1247, Y: 3170}, nil)
		s.scenes.Camera(p, CameraTile{X: 1251, Y: 3165, Height: 340},
			CameraTile{X: 1246, Y: 3168, Height: 140}, CameraRates{})
		s.scenes.Fade(p, false)
		s.scenes.Later(scene, 44, func() {
			if egg != nil {
				egg.PerformAnimation(scrEggSplatAnim, 0)
			}
		})
		s.scenes.Later(scene, 49, func() {
			if egg != nil {
				s.scenes.RemoveActor(scene, egg)
			}
			s.scenes.Actor(scene, scrFallenEggNPC, SourceTile{X: 1247, Y: 3170}, nil)
		})
		s.scenes.Later(scene, 56, func() { s.scenes.Fade(p, true) })
		s.scenes.Later(scene, 58, func() {
			s.scenes.End(p, false)
			s.scenes.CloseFade(p)
			p81Move(p, game.Location{X: 1247, Y: 3167})
			s.setStage(p, scrStageEggFell)
			s.ensureSpawns(p)
		})
	})
}

func (s *scrambled) allMenDeparted(p *game.Player) bool {
	for i := range scrMen {
		if s.man(p, scrMen[i].key) < 7 {
			return false
		}
	}
	return true
}

func (s *scrambled) advanceIfAllMenDeparted(p *game.Player) {
	if s.allMenDeparted(p) && s.quest.GetStage(p) == scrStageMen {
		s.setStage(p, scrStageGather)
		s.ensureSpawns(p)
	}
}

func (s *scrambled) finishEggHandIn(p *game.Player, egg *scrEgg) {
	p81Delete(p, egg.itemID, 1)
	s.setEgg(p, egg, 4)
	stage := s.quest.GetStage(p)
	if stage != scrStagePlan && stage != scrStageTwoEggs {
		return
	}
	given := 0
	for i := range scrEggs {
		if s.eggValue(p, &scrEggs[i]) >= 4 {
			given++
		}
	}
	if given >= 3 {
		s.setStage(p, scrStageGiven)
	} else if given == 2 {
		s.setStage(p, scrStageTwoEggs)
	}
}

func (s *scrambled) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Step.Type == "end" && scrManByNPC(event.NPCID) != nil &&
		s.quest.GetStage(p) == scrStageFinale {
		event.Handled = true
		event.End = true
		if !s.quest.IsComplete(p) {
			s.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	switch event.StepID {
	case "2DUXLf": // egg falls
		if s.quest.GetStage(p) == scrStageConfirm {
			s.playEggFallScene(p)
		}
	case "RjBq3R": // whetstone fixed
		if s.man(p, "acatzin") == 3 {
			s.setMan(p, "acatzin", 4)
		}
	case "cXz59o": // receive damaged axe
		event.Handled = true
		if !p81Has(p, scrDamagedAxe, 1) {
			p81Give(p, scrDamagedAxe, 1)
		}
		s.setBit(p, scrBitAxe)
	case "vP_T1a": // hand fixed axe over
		if p81Has(p, scrFixedAxe, 1) {
			p81Delete(p, scrFixedAxe, 1)
		}
		s.setMan(p, "acatzin", 7)
		s.advanceIfAllMenDeparted(p)
	case "Ycv_sH": // Acatzin leaves
		s.setMan(p, "acatzin", 7)
		s.advanceIfAllMenDeparted(p)
	case "MKmsN9", "GZ5xmp": // cup given
		if s.man(p, "nezketi") < 2 {
			s.setMan(p, "nezketi", 2)
		}
		if !scrFull(p) && !p81Has(p, scrEmptyCup, 1) {
			p81Give(p, scrEmptyCup, 1)
		}
	case "Q7zTx5": // leaves added
		p81Delete(p, scrDamianaLeaves, 1)
		p81Delete(p, scrBowlWater, 1)
		p81Give(p, scrDamianaWater, 1)
	case "8UQD6q": // tea brewed
		p81Delete(p, scrDamianaWater, 1)
		p81Give(p, scrDamianaTeaBowl, 1)
	case "EQiiPp":
		p.Skills().AddExperiences(game.SkillCooking, 68)
	case "mLipel": // tea handed over
		if p81Has(p, scrDamianaTeaCup, 1) {
			p81Delete(p, scrDamianaTeaCup, 1)
		}
		s.setMan(p, "nezketi", 7)
		s.advanceIfAllMenDeparted(p)
	case "hRq_q5": // cart fixed
		s.setMan(p, "kauayotl", 3)
	case "i-UzgE": // Kauayotl departed
		s.setMan(p, "kauayotl", 7)
		s.advanceIfAllMenDeparted(p)
	case "pR1dDX": // egg broken
		if s.quest.GetStage(p) < scrStageInspect {
			s.setStage(p, scrStageInspect)
		}
	case "dPmRwZ": // all eggs fall
		if s.quest.GetStage(p) == scrStageGiven {
			s.setStage(p, scrStageJudged)
			for i := range scrEggs {
				if s.eggValue(p, &scrEggs[i]) >= 4 {
					s.setEgg(p, &scrEggs[i], 5)
				}
			}
		}
	case "QzLEE2": // fix attempt: no-op upstream
	case "R85gy5": // men leave
		for i := range scrMen {
			s.removeTracked(p, "man-temple-"+scrMen[i].key)
		}
	case "Txl_sf": // Alan dies
		if !s.quest.IsComplete(p) {
			s.setStage(p, scrStageFinale)
			s.removeTracked(p, "egg-ground")
			s.removeTracked(p, "egg-temple")
			s.removeTracked(p, "egg-fix")
			for i := range scrMen {
				s.removeTracked(p, "man-temple-"+scrMen[i].key)
				s.setMan(p, scrMen[i].key, 0)
			}
			for i := range scrEggs {
				s.setEgg(p, &scrEggs[i], 0)
			}
			s.sendStateVarbits(p)
			s.ensureGroundItem(p, scrAlansBonesItem, 1, game.Location{X: 1247, Y: 3163})
			s.ensureSpawns(p)
		}
	default:
		for i := range scrEggs {
			if scrEggs[i].setupStep == event.StepID {
				s.finishEggHandIn(p, &scrEggs[i])
				return
			}
		}
	}
}

// ---- world interactions ----

func (s *scrambled) handleCitizenTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !scrCitizenNPCs[event.NpcID] {
		return false
	}
	if s.quest.GetStage(p) != scrStageInspect || s.hasBit(p, scrBitCitizenMet) {
		return false
	}
	event.Handled = true
	s.setBit(p, scrBitCitizenMet)
	s.rt.startTranscript(p, event.NpcID, scrPage,
		"starting-off-the-great-fall-talking-to-the-nearby-farmer-or-citizen", event.NPC)
	return true
}

func (s *scrambled) inspectEgg(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != scrBrokenEggNPC {
		return false
	}
	stage := s.quest.GetStage(p)
	if stage < scrStageEggFell || stage > scrStageJudged {
		return false
	}
	event.Handled = true
	s.rt.startTranscript(p, scrBrokenEggNPC, scrPage, "starting-off-the-great-fall", event.NPC)
	return true
}

func (s *scrambled) fixEgg(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != scrEggFixNPC || s.quest.GetStage(event.Player) != scrStageFixing {
		return false
	}
	event.Handled = true
	s.openJigsaw(event.Player)
	return true
}

func (s *scrambled) petEggTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != scrEggVisibleNPC || !s.quest.IsComplete(p) {
		return false
	}
	event.Handled = true
	if !s.hasBit(p, scrBitPetEgg) {
		before := p.Inventory().GetAmount(scrPetEggItem)
		p81Give(p, scrPetEggItem, 1)
		if p.Inventory().GetAmount(scrPetEggItem) <= before {
			return true
		}
		s.setBit(p, scrBitPetEgg)
		p.SendMessage("The egg wibbles fondly. You gain an egg.")
	}
	return true
}

// ---- jigsaw ----

type scrJigsawSender interface {
	IsSubInterfaceOpen(groupID int) bool
}

func (s *scrambled) jigsawMask(p *game.Player) int { return p81Attr(p, scrJigsawAttr) }

func (s *scrambled) jigsawComplete(p *game.Player) bool {
	return s.jigsawMask(p) == (1<<scrJigsawPieces)-1
}

func (s *scrambled) sendJigsawLock(sender p81Sender, piece int) {
	pos := scrJigsawPositions[piece]
	sender.SendInterfaceScriptWithArgs(scrJigsawLock,
		game.ClientScriptInt(scrJigsawDBRow), game.ClientScriptInt(piece),
		game.ClientScriptInt(pos[0]), game.ClientScriptInt(pos[1]))
}

func (s *scrambled) openJigsaw(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	if open, ok := p.Session.(scrJigsawSender); ok && open.IsSubInterfaceOpen(scrJigsawGroup) {
		return
	}
	sender.SendVarp(scrJigsawVarp, scrJigsawDBRow)
	sender.SendSubInterface((161<<16)|16, scrJigsawGroup, 0)
	sender.SendInterfaceFlagsRange((scrJigsawGroup<<16)|scrJigsawChild,
		0, scrJigsawPieces-1, scrJigsawTrigger)
	sender.SendVarp(scrJigsawProgVarp, s.jigsawMask(p))
	for piece := 0; piece < scrJigsawPieces; piece++ {
		if s.jigsawMask(p)&(1<<piece) != 0 {
			s.sendJigsawLock(sender, piece)
		}
	}
	if s.jigsawComplete(p) {
		s.finishJigsaw(p)
	}
}

func (s *scrambled) handleJigsawTrigger(event *plugins.InterfaceActionClickEvent) {
	p := event.Player
	if p == nil || !event.ScriptTrigger || event.GroupID != scrJigsawGroup ||
		event.ChildID != scrJigsawChild {
		return
	}
	if s.quest.GetStage(p) != scrStageFixing {
		return
	}
	piece := event.Slot
	if piece < 0 || piece >= scrJigsawPieces {
		return
	}
	event.Handled = true
	mask := s.jigsawMask(p)
	if mask&(1<<piece) != 0 {
		return
	}
	next := mask | (1 << piece)
	p.SetAttribute(scrJigsawAttr, next)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(scrJigsawProgVarp, next)
		s.sendJigsawLock(sender, piece)
	}
	if next == (1<<scrJigsawPieces)-1 {
		s.finishJigsaw(p)
	}
}

func (s *scrambled) finishJigsaw(p *game.Player) {
	p.CloseInterface(scrJigsawGroup)
	s.setStage(p, scrStageFixed)
	s.ensureSpawns(p)
}

// ---- items and objects ----

func (s *scrambled) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || event.NpcID != scrBlacksmithNPC {
		return
	}
	if event.ItemID == scrHammer && s.man(p, "acatzin") == 3 {
		event.Handled = true
		s.setMan(p, "acatzin", 4)
		p.SendMessage("You fix the blacksmith's whetstone.")
		return
	}
	if event.ItemID == scrDamagedAxe && s.man(p, "acatzin") >= 4 {
		event.Handled = true
		p81Delete(p, scrDamagedAxe, 1)
		p81Give(p, scrFixedAxe, 1)
		p.SendMessage("You repair Acatzin's axe using the whetstone.")
	}
}

func (s *scrambled) startTeaTranscript(p *game.Player, action string) {
	s.teaAction[p] = action
	s.rt.startTranscript(p, 14503, scrPage,
		"all-the-king-s-men-talking-to-nezketi-making-the-tea", nil)
	delete(s.teaAction, p)
}

func (s *scrambled) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil {
		return
	}
	used, with := event.UsedItemID, event.UsedWithItemID
	if used == scrDamianaLeaves || with == scrDamianaLeaves {
		other := with
		if used != scrDamianaLeaves {
			other = used
		}
		action := ""
		switch other {
		case scrEmptyCup:
			action = "leaves-on-cup"
		case scrBowl:
			action = "leaves-on-bowl"
		case scrBowlWater:
			action = "leaves-on-water"
		case scrBowlHotWater:
			action = "leaves-on-hot"
		}
		if action == "" {
			return
		}
		event.Handled = true
		s.startTeaTranscript(p, action)
		return
	}
	if (used == scrDamianaTeaBowl && with == scrEmptyCup) ||
		(used == scrEmptyCup && with == scrDamianaTeaBowl) {
		event.Handled = true
		p81Delete(p, scrDamianaTeaBowl, 1)
		p81Delete(p, scrEmptyCup, 1)
		p81Give(p, scrDamianaTeaCup, 1)
		p81Give(p, scrBowl, 1)
		p.SendMessage("You pour the damiana tea into the cup.")
	}
}

func (s *scrambled) objectName(event *plugins.ItemOnObjectEvent) string {
	if def := s.api.ObjectDefinition(event.ObjectID, event.Player); def != nil {
		return def.Name()
	}
	return ""
}

func (s *scrambled) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if event.ObjectID == scrWhetstoneObj && event.ItemID == scrDamagedAxe {
		if s.man(p, "acatzin") < 4 {
			return
		}
		event.Handled = true
		p81Delete(p, scrDamagedAxe, 1)
		p81Give(p, scrFixedAxe, 1)
		p.SendMessage("You repair Acatzin's axe using the whetstone.")
		return
	}
	name := s.objectName(event)
	if event.ItemID == scrDamianaWater && (name == "Oven" || name == "Stove") {
		if !p81Has(p, scrDamianaWater, 1) {
			return
		}
		event.Handled = true
		s.startTeaTranscript(p, "boil")
		return
	}
	if event.ItemID == scrBowl && (name == "Water Pump" || name == "Fountain") {
		event.Handled = true
		p81Delete(p, scrBowl, 1)
		p81Give(p, scrBowlWater, 1)
		p.SendMessage("You fill the bowl with water.")
	}
}

func (s *scrambled) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	option := p81OptionOf(event)
	optionOK := func(want string) bool { return option == "" || option == want }
	switch event.ObjectID {
	case scrDamianaObj:
		if !optionOK("pick") {
			return
		}
		event.Handled = true
		if scrFull(p) {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p81Give(p, scrDamianaLeaves, 1)
		p.SendMessage("You pick some damiana leaves.")
	case scrWorkbenchObj:
		if !optionOK("search") {
			return
		}
		event.Handled = true
		if s.nailsTaken(p) {
			p.SendMessage("You have already taken the nails from the workbench.")
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		s.sendVarbit(p, scrVarbitNails, 1, "misc", "nails")
		p81Give(p, scrIronNails, 20)
		p.SendMessage("You take some iron nails from the workbench.")
	case scrWhetstoneObj:
		if !optionOK("repair") || s.man(p, "acatzin") != 3 {
			return
		}
		event.Handled = true
		if !p81Has(p, scrHammer, 1) {
			p.SendMessage("You need a hammer to repair the whetstone.")
			return
		}
		s.setMan(p, "acatzin", 4)
		p.SendMessage("You fix the blacksmith's whetstone.")
	case scrCartObj:
		if !optionOK("repair") || s.man(p, "kauayotl") != 2 {
			return
		}
		event.Handled = true
		if !scrHasAllCartItems(p) {
			p.SendMessage("You need two planks, six nails, a hammer and a saw to repair the cart.")
			return
		}
		p81Delete(p, scrPlank, 2)
		p81Delete(p, scrIronNails, 6)
		s.setMan(p, "kauayotl", 3)
		p.SendMessage("You repair the cart.")
	default:
		for i := range scrEggs {
			if scrEggs[i].objectID == event.ObjectID {
				if optionOK("search") {
					s.searchEggPile(event, &scrEggs[i])
				}
				return
			}
		}
	}
}

func (s *scrambled) searchEggPile(event *plugins.ObjectInteractionEvent, egg *scrEgg) {
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < scrStagePlan || stage >= scrStageJudged {
		return
	}
	event.Handled = true
	value := s.eggValue(p, egg)
	if value == 0 && stage >= scrStagePlan {
		s.setEgg(p, egg, 1)
		value = 1
	}
	if value == 1 {
		s.rt.startTranscript(p, egg.guardianID, scrPage, egg.pileVariant, nil)
		s.setEgg(p, egg, 2)
		s.ensureSpawns(p)
		return
	}
	if value == 3 {
		s.rt.startTranscript(p, egg.guardianID, scrPage, egg.pileVariant, nil)
		if scrFull(p) {
			return
		}
		p81Give(p, egg.itemID, 1)
	}
}

func (s *scrambled) handleNpcDeath(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	if killer == nil {
		return
	}
	for i := range scrEggs {
		if scrEggs[i].guardianID != event.NpcID {
			continue
		}
		s.setEgg(killer, &scrEggs[i], 3)
		if m := s.tracked[killer]; m != nil {
			for key, npc := range m {
				if npc == event.NPC {
					delete(m, key)
				}
			}
		}
		return
	}
}

// ---- lifecycle, journal, reward ----

func (s *scrambled) migrate(p *game.Player) {
	if p81Attr(p, scrVersionAttr) >= scrVersion {
		return
	}
	if mapped, ok := scrOldStageMap[s.quest.GetStage(p)]; ok {
		s.quest.SetStage(p, mapped)
	}
	p.SetAttribute(scrVersionAttr, scrVersion)
}

func (s *scrambled) sendStateVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i := range scrMen {
		sender.SendVarbit(scrMen[i].varbit, s.man(p, scrMen[i].key))
	}
	for i := range scrEggs {
		sender.SendVarbit(scrEggs[i].varbit, s.eggValue(p, &scrEggs[i]))
	}
	nails := 0
	if s.nailsTaken(p) {
		nails = 1
	}
	sender.SendVarbit(scrVarbitNails, nails)
	stage := s.quest.GetStage(p)
	visible := 0
	if stage < scrStageEggFell || stage >= scrStageFinale {
		visible = 1
	}
	sender.SendVarbit(scrVarbitEggVisible, visible)
}

func (s *scrambled) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	s.migrate(p)
	if s.quest.GetStage(p) == scrStageConfirm {
		s.setStage(p, scrStageEggFell)
	}
	s.sendStateVarbits(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(scrJigsawProgVarp, s.jigsawMask(p))
	}
	if s.quest.GetStage(p) == scrStageFixing && s.jigsawComplete(p) {
		s.finishJigsaw(p)
	}
	s.ensureSpawns(p)
	s.ensureGroundItems(p)
	s.rt.refreshQuestList(p, false)
}

func (s *scrambled) handleTransitionInterrupted(p *game.Player) {
	if p == nil {
		return
	}
	s.scenes.Cancel(p)
	if s.scenes.Get(p) != nil {
		s.scenes.End(p, true)
		return
	}
	s.scenes.CloseFade(p)
	s.scenes.Controls(p, false, false)
}

func (s *scrambled) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player == nil {
		return
	}
	s.handleTransitionInterrupted(event.Player)
	s.removeAllTracked(event.Player)
}

func (s *scrambled) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event.Player != nil {
		s.handleTransitionInterrupted(event.Player)
	}
}

func (s *scrambled) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	manLine := func(key, label string) string {
		if s.man(p, key) >= 7 {
			return "<str>" + label + " has gone to the temple.</str>"
		}
		return label + " still needs my help."
	}
	switch {
	case stage >= scrStageDone:
		return []string{
			"<str>Alan left me to look after his egg while he gathered food,</str>",
			"<str>but it fell from the wall and smashed. I rallied King's men,</str>",
			"<str>gathered replacement eggs and put Alan's egg back together.</str>",
			"<str>Alan finally found himself, then had a great fall of his own.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= scrStageFixed:
		return []string{
			"<str>I rallied King's men and rebuilt the broken egg.</str>",
			"",
			"I should speak to one of <col=800000>King's men</col> at the temple.",
		}
	case stage >= scrStageFixing:
		return []string{
			"<str>All of the replacement eggs broke, so the only option is to</str>",
			"<str>put Humphrey Dumphrey back together again.</str>",
			"",
			"I should fix the <col=800000>broken egg</col> at the temple.",
		}
	case stage >= scrStageJudged:
		return []string{
			"<str>I gathered eggs from a large chicken, a red dragon and a jaguar,</str>",
			"<str>but every replacement broke too.</str>",
			"",
			"I should speak to one of <col=800000>King's men</col> at the temple.",
		}
	case stage >= scrStageGiven:
		return []string{
			"<str>King's men have prepared all three replacement eggs.</str>",
			"",
			"I should speak to one of <col=800000>King's men</col> at the temple.",
		}
	case stage >= scrStagePlan:
		eggLine := func(egg *scrEgg, done, todo string) string {
			if s.eggValue(p, egg) >= 3 {
				return done
			}
			return todo
		}
		return []string{
			"<str>There is no way to put the broken egg back together, so King's</str>",
			"<str>men want to find a replacement egg to judge.</str>",
			"",
			eggLine(&scrEggs[0], "<str>A large chicken egg.</str>",
				"A large chicken egg from the farm south of <col=800000>Tal Teok</col>."),
			eggLine(&scrEggs[2], "<str>A dragon egg.</str>",
				"A dragon egg from the <col=800000>Dragon Nest</col> to the east."),
			eggLine(&scrEggs[1], "<str>A jaguar egg.</str>",
				"A jaguar egg from the campsite by the mine east of town."),
		}
	case stage >= scrStageGather:
		return []string{
			"<str>King's men have all agreed to help.</str>",
			"",
			"I should meet them at the temple of <col=800000>Tal Teok</col>.",
		}
	case stage >= scrStageMen:
		return []string{
			"King asked me to rally her men to help the broken egg:",
			"",
			manLine("acatzin", "Acatzin (in the inn)"),
			manLine("nezketi", "Nezketi (in the temple south of the inn)"),
			manLine("kauayotl", "Kauayotl (at the eastern entrance)"),
		}
	case stage >= scrStageInspect:
		return []string{
			"<str>Alan left me to look after his egg while he gathered food,</str>",
			"<str>but it fell from the wall and smashed.</str>",
			"",
			"I should look for help in <col=800000>Tal Teklan</col>.",
		}
	case stage >= scrStageEggFell:
		return []string{
			"<str>Alan left me to look after his egg while he gathered food,</str>",
			"<str>but it fell from the wall and smashed.</str>",
			"",
			"I should inspect the <col=800000>broken egg</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Alan</col> at the",
		"temple of <col=800000>Tal Teok</col>, north of Tal Teklan.",
	}
}

func (s *scrambled) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillConstruction, 5000)
	p.Skills().AddExperiences(game.SkillCooking, 5000)
	p.Skills().AddExperiences(game.SkillSmithing, 5000)
}

func registerScrambled(rt *runtime, api *plugins.Api) *scrambled {
	s := &scrambled{
		rt: rt, api: api,
		scenes:    NewQuestScenes(api, SceneOptions{}),
		tracked:   map[*game.Player]map[string]*game.NPC{},
		teaAction: map[*game.Player]string{},
	}
	api.PersistAttribute(scrBitsAttr, 0)
	api.PersistAttribute(scrVersionAttr, 0)
	api.PersistAttribute(scrJigsawAttr, 0)
	for i := range scrMen {
		api.PersistAttribute(scrStateKey("man", scrMen[i].key), 0)
	}
	for i := range scrEggs {
		api.PersistAttribute(scrStateKey("egg", scrEggs[i].key), 0)
	}
	api.PersistAttribute(scrStateKey("misc", "nails"), 0)

	jingle := 154
	s.quest = rt.registerQuest(api, QuestDef{
		Key:                    "scrambled",
		Name:                   scrPage,
		VarpID:                 scrVarp,
		HasVarp:                true,
		VarbitID:               scrVarbitStage,
		HasVarbit:              true,
		StartedValue:           intPtr(scrStageStarted),
		CompletionValue:        intPtr(scrStageDone),
		QuestPoints:            1,
		CompletionJingleID:     &jingle,
		CompletionMessageColor: "0ab0ff",
		XPRewards: []XPReward{
			{SkillID: game.SkillConstruction, Amount: 5000, Label: "Construction"},
			{SkillID: game.SkillCooking, Amount: 5000, Label: "Cooking"},
			{SkillID: game.SkillSmithing, Amount: 5000, Label: "Smithing"},
		},
		ScrollItemID:    intPtr(scrScrollItem),
		RewardItemLabel: "Your very own egg",
		BuildJournal:    s.buildJournal,
		OnReward:        s.grantReward,
	})

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", s.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", s.handleCondition)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnInterfaceActionClick(s.handleJigsawTrigger)
	api.OnNpcInteraction("Citizen", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.handleCitizenTalk,
	})
	api.OnNpcInteraction("Farmer", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.handleCitizenTalk,
	})
	api.OnNpcInteraction("Humphrey Dumphrey", map[string]plugins.NpcInteractionHandler{
		"Inspect": s.inspectEgg,
		"Fix":     s.fixEgg,
		"Talk-to": s.petEggTalk,
	})
	api.OnItemOnNpc(s.handleItemOnNpc, nil)
	api.OnItemOnItem(s.handleItemOnItem, nil)
	api.OnItemOnObject(s.handleItemOnObject, nil)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 1200, MaxX: 1265, MinY: 3075, MaxY: 3180, Levels: []int{0},
	}, s.handleZoneEnter)
	api.OnPlayerLogin(s.handleLogin)
	api.OnPlayerLogout(s.handleLogout)
	api.OnPlayerDeath(s.handlePlayerDeath)
	return s
}
