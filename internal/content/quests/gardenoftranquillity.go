package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Garden of Tranquillity (members), ported from
// GardenOfTranquillity.Quest.js (1,930 lines).
//
// Stages (varbit 961, varp 553): 0 not started, 10 sent
// to the Wise Old Man, 20 bring the Ring of Charos, 30
// diplomacy test failed, 40 building the garden, 50 fetch
// King Roald, 60 complete. Sub-state lives in the cache
// varbits 963-988, mirrored from persisted attributes.
//
// Rewards: 2 QP, 5,000 Farming XP, Ring of Charos(a),
// acorn, apple tree seed, 5 guam seeds, compost potion(4).
//
// Gaps (mostly upstream's): the diplomacy test's first
// attempt fails and a retake passes (answers are not in
// the transcript); the trolley haul is item-on-statue /
// item-on-plinth rather than a pushed NPC with a guard
// recapture timer; gardener crop checks use this quest's
// planting timers, not the Farming plugin's patch state;
// the List interface and guard cutscene actors are not
// spawned.

const (
	gardenPage      = "Garden of Tranquillity"
	gardenStartHook = "quest:garden-of-tranquillity:start"
	gardenVarp      = 553
	gardenVarbit    = 961

	gardenStageSent     = 10
	gardenStageRing     = 20
	gardenStageFailed   = 30
	gardenStageBuilding = 40
	gardenStageFetch    = 50
	gardenStageComplete = 60

	gardenEllamariaNPC = 1390
	gardenEllamaria2   = 11025
	gardenBernaldNPC   = 1389
	gardenAlthricNPC   = 1397
	gardenElstanNPC    = 2663
	gardenDantaeraNPC  = 2664
	gardenKragenNPC    = 2665
	gardenLyraNPC      = 2666
	gardenAlainNPC     = 2678

	gardenListItem        = 6479
	gardenTrolleyItem     = 6478
	gardenRingItem        = 4202
	gardenRingAItem       = 6465
	gardenPlantCureItem   = 6036
	gardenStrongCureItem  = 6468
	gardenEssenceItem     = 1436
	gardenPureEssenceItem = 7936
	gardenShardsItem      = 6466
	gardenDustItem        = 6467
	gardenPestleItem      = 233
	gardenHammerItem      = 2347
	gardenMarigoldSeed    = 5096
	gardenMarigoldsItem   = 6010
	gardenOnionSeed       = 5319
	gardenCabbageSeed     = 5324
	gardenDelphiniumSeed  = 6457
	gardenSnowdropSeed    = 6460
	gardenOrchidPinkSeed  = 6458
	gardenOrchidYellSeed  = 6459
	gardenRoseWhiteSeed   = 6453
	gardenRoseRedSeed     = 6454
	gardenRosePinkSeed    = 6455
	gardenVineSeed        = 6456
	gardenShootItem       = 6461
	gardenShootPottedItem = 6462
	gardenShootWaterItem  = 6463
	gardenSaplingItem     = 6464
	gardenFruitItem       = 6469
	gardenFilledPotItem   = 5354
	gardenFishingRodItem  = 307
	gardenFlyRodItem      = 309
	gardenOilyRodItem     = 1585
	gardenAcornItem       = 5312
	gardenAppleSeedItem   = 5283
	gardenGuamSeedItem    = 5291
	gardenCompostPotItem  = 6470
	gardenSpadeItem       = 952

	// cache sub-varbits
	gvSaradomin = 963
	gvKing      = 964
	gvTrolley   = 965
	gvRingWell  = 966
	gvElstan    = 967
	gvLyra      = 968
	gvKragen    = 971
	gvDantaera  = 976
	gvAlthric   = 977
	gvRoseRed   = 979
	gvRoseWhite = 980
	gvRosePink  = 981
	gvDelph     = 982
	gvSnowdrop  = 983
	gvOrchidP   = 984
	gvWhiteTree = 985
	gvOrchidY   = 986
	gvVine      = 987
	gvBernald   = 988
)

var (
	gardenWomNPCs   = map[int]bool{2108: true, 2110: true, 2111: true, 2112: true, 2113: true, 4306: true, 4307: true, 8052: true, 8154: true, 8162: true, 8170: true, 8407: true, 8409: true, 8410: true}
	gardenRoaldNPCs = map[int]bool{1399: true, 5215: true, 8042: true, 11019: true, 12621: true}
	gardenGardeners = map[int]bool{gardenElstanNPC: true, gardenDantaeraNPC: true, gardenKragenNPC: true, gardenLyraNPC: true, gardenAlainNPC: true}
	gardenPatches   = []struct {
		varbit, object, seed, planted, grown int
		label                                string
	}{
		{gvDelph, 9165, gardenDelphiniumSeed, 4, 7, "delphiniums"},
		{gvSnowdrop, 9223, gardenSnowdropSeed, 4, 7, "snowdrops"},
		{gvRoseWhite, 9174, gardenRoseWhiteSeed, 5, 7, "the white rosebush"},
		{gvRoseRed, 9175, gardenRoseRedSeed, 5, 7, "the red rosebush"},
		{gvRosePink, 9176, gardenRosePinkSeed, 5, 7, "the pink rosebush"},
		{gvOrchidP, 9197, gardenOrchidPinkSeed, 4, 7, "the pink orchids"},
		{gvOrchidY, 9198, gardenOrchidYellSeed, 4, 7, "the yellow orchids"},
		{gvWhiteTree, 9209, gardenSaplingItem, 4, 8, "the white tree"},
		{gvVine, 9232, gardenVineSeed, 4, 7, "the Burthorpe vine"},
	}
	gardenGrowth = 15 * time.Minute
)

type gardenContext struct{ kind, target, seed, craft, bush string }

type gardenOfTranquillity struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	ctx   map[*game.Player]*gardenContext
	now   func() time.Time
}

func gardenAttr(varbit int) string {
	return "quest.garden_of_tranquillity.v" + itoa(varbit)
}
func (g *gardenOfTranquillity) stage(p *game.Player) int { return g.quest.GetStage(p) }
func (g *gardenOfTranquillity) vget(p *game.Player, varbit int) int {
	return p81Attr(p, gardenAttr(varbit))
}
func (g *gardenOfTranquillity) vset(p *game.Player, varbit, value int) {
	p.SetAttribute(gardenAttr(varbit), value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}
func (g *gardenOfTranquillity) flag(p *game.Player, name string) bool {
	return p81Attr(p, "quest.garden_of_tranquillity."+name) != 0
}
func (g *gardenOfTranquillity) setFlag(p *game.Player, name string, on bool) {
	p.SetAttribute("quest.garden_of_tranquillity."+name, boolInt(on))
}
func (g *gardenOfTranquillity) timer(p *game.Player, name string) int64 {
	return int64(p81Attr(p, "quest.garden_of_tranquillity.t-"+name))
}
func (g *gardenOfTranquillity) setTimer(p *game.Player, name string) {
	p.SetAttribute("quest.garden_of_tranquillity.t-"+name, int(g.now().Unix()))
}
func (g *gardenOfTranquillity) elapsed(p *game.Player, name string, d time.Duration) bool {
	start := g.timer(p, name)
	return start > 0 && g.now().Unix()-start >= int64(d.Seconds())
}
func (g *gardenOfTranquillity) ctxOf(p *game.Player) *gardenContext {
	if c := g.ctx[p]; c != nil {
		return c
	}
	return &gardenContext{}
}
func (g *gardenOfTranquillity) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillFarming) >= 25 &&
		k132aQuestComplete(g.rt, p, "creature_of_fenkenstrain")
}
func gardenWearing(p *game.Player, item int) bool {
	return p.Equipment() != nil && p.Equipment().ItemAt(game.RingSlot).ID() == item
}
func (g *gardenOfTranquillity) wearingCharosA(p *game.Player) bool {
	return gardenWearing(p, gardenRingAItem)
}
func (g *gardenOfTranquillity) hasRing(p *game.Player) bool {
	return gardenWearing(p, gardenRingItem) || gardenWearing(p, gardenRingAItem) ||
		p81Has(p, gardenRingItem, 1) || p81Has(p, gardenRingAItem, 1)
}
func (g *gardenOfTranquillity) hasCharosAnywhere(p *game.Player) bool {
	return g.hasRing(p) || k132aBanked(p, gardenRingItem) || k132aBanked(p, gardenRingAItem)
}
func (g *gardenOfTranquillity) hasShoot(p *game.Player) bool {
	return p81Has(p, gardenShootItem, 1) || p81Has(p, gardenShootPottedItem, 1) ||
		p81Has(p, gardenShootWaterItem, 1) || p81Has(p, gardenSaplingItem, 1)
}
func (g *gardenOfTranquillity) statuesPlaced(p *game.Player) bool {
	return g.vget(p, gvSaradomin) >= 2 && g.vget(p, gvKing) >= 2
}
func (g *gardenOfTranquillity) patchGrown(p *game.Player, varbit, grown int) bool {
	return g.vget(p, varbit) >= grown
}
func (g *gardenOfTranquillity) unfinished(p *game.Player) int {
	n := 0
	for _, patch := range gardenPatches {
		if !g.patchGrown(p, patch.varbit, patch.grown) {
			n++
		}
	}
	return n
}

// refreshGrowth promotes planted patches whose timer elapsed.
func (g *gardenOfTranquillity) refreshGrowth(p *game.Player) {
	for _, patch := range gardenPatches {
		v := g.vget(p, patch.varbit)
		if v >= patch.planted && v < patch.grown &&
			g.elapsed(p, "patch"+itoa(patch.varbit), gardenGrowth) {
			g.vset(p, patch.varbit, patch.grown)
		}
	}
	g.checkGarden(p)
}
func (g *gardenOfTranquillity) checkGarden(p *game.Player) {
	if g.stage(p) >= gardenStageBuilding && g.stage(p) < gardenStageFetch &&
		g.unfinished(p) == 0 && g.statuesPlaced(p) {
		g.quest.SetStage(p, gardenStageFetch)
	}
}
func (g *gardenOfTranquillity) activateRing(p *game.Player) {
	if gardenWearing(p, gardenRingItem) {
		p.Equipment().Set(game.RingSlot, game.NewItem(gardenRingAItem, 1))
	}
	if p81Has(p, gardenRingItem, 1) {
		p81Delete(p, gardenRingItem, 1)
		p81Give(p, gardenRingAItem, 1)
	}
}

func (g *gardenOfTranquillity) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	g.refreshGrowth(p)
	delete(g.ctx, p)
	stage := g.stage(p)
	variant := ""
	switch {
	case ctx.NpcID == gardenEllamariaNPC || ctx.NpcID == gardenEllamaria2:
		switch {
		case stage >= gardenStageComplete:
			variant = "post-quest-dialogue-talking-to-queen-ellamaria"
		case stage >= gardenStageFetch:
			variant = "planting-the-seeds-talking-to-ellamaria-before-fetching-roald"
		case stage >= gardenStageBuilding && g.statuesPlaced(p):
			variant = "planting-the-seeds-talking-to-ellamaria-after-planting-the-seeds"
		case stage >= gardenStageSent:
			variant = "starting-off-talking-to-queen-ellamaria-again"
		default:
			variant = "starting-off-talking-to-ellamaria"
		}
	case gardenWomNPCs[ctx.NpcID]:
		switch {
		case stage >= gardenStageComplete || stage < gardenStageSent:
			return nil
		case stage >= gardenStageBuilding:
			variant = "talking-to-the-wise-old-man-talking-to-the-wise-old-man-again-after-he-activates-the-ring-of-charos"
		case stage >= gardenStageFailed:
			variant = "talking-to-the-wise-old-man"
		case stage >= gardenStageRing && !g.hasRing(p):
			variant = "talking-to-the-wise-old-man-talking-to-the-wise-old-man-again-after-being-told-to-bring-him-the-ring-of-charos"
		default:
			variant = "talking-to-the-wise-old-man"
		}
	case gardenRoaldNPCs[ctx.NpcID]:
		if stage < gardenStageFetch || stage >= gardenStageComplete {
			return nil
		}
		if g.flag(p, "roald") {
			variant = "the-garden-of-tranquillity"
		} else {
			variant = "talking-to-king-roald"
		}
	case ctx.NpcID == gardenBernaldNPC:
		if stage < gardenStageBuilding {
			return nil
		}
		switch v := g.vget(p, gvBernald); {
		case v <= 1:
			variant = "talking-to-bernald"
		case v == 2:
			variant = "talking-to-bernald-talking-to-bernald-after-trying-to-cure-the-vines"
		case v <= 4:
			variant = "talking-to-alain-talking-to-bernald-with-the-stronger-plant-cure"
		default:
			variant = "talking-to-alain-subsequent-dialogue-with-bernald"
		}
	case ctx.NpcID == gardenAlthricNPC:
		if stage < gardenStageBuilding || stage >= gardenStageComplete {
			return nil
		}
		if g.vget(p, gvAlthric) < 1 {
			variant = "talking-to-brother-althric"
		} else {
			g.ctx[p] = &gardenContext{kind: "althric-talk"}
			variant = "talking-to-brother-althric-talking-to-brother-althric-again"
		}
	case gardenGardeners[ctx.NpcID]:
		variant = g.gardenerVariant(p, ctx.NpcID)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariantOnPage(gardenPage, variant)
}

func (g *gardenOfTranquillity) gardenerVariant(p *game.Player, npcID int) string {
	switch npcID {
	case gardenElstanNPC:
		if g.vget(p, gvElstan) >= 4 {
			return "talking-to-elstan-subsequent-dialogue-with-elstan"
		}
		if g.vget(p, gvElstan) >= 1 {
			return "talking-to-elstan-talking-to-elstan-again"
		}
		return "talking-to-elstan"
	case gardenLyraNPC:
		if g.vget(p, gvLyra) >= 3 {
			return "talking-to-lyra-subsequent-dialogue-with-lyra"
		}
		if g.vget(p, gvLyra) >= 1 {
			return "talking-to-lyra-talking-to-lyra-again"
		}
		return "talking-to-lyra"
	case gardenKragenNPC:
		if g.stage(p) < gardenStageBuilding {
			return ""
		}
		if g.vget(p, gvKragen) >= 3 {
			return "talking-to-kragen-subsequent-dialogue-with-kragen"
		}
		if g.vget(p, gvKragen) >= 1 {
			return "talking-to-kragen-talking-to-kragen-again"
		}
		return "talking-to-kragen"
	case gardenDantaeraNPC:
		if g.vget(p, gvDantaera) >= 2 && (g.hasShoot(p) || g.vget(p, gvWhiteTree) < 4) {
			return "talking-to-dantaera-getting-the-white-tree-shoot-talking-to-dantaera-again"
		}
		return "talking-to-dantaera"
	case gardenAlainNPC:
		return "talking-to-alain"
	}
	return ""
}

func (g *gardenOfTranquillity) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	ctx := g.ctxOf(p)
	full := p81FreeSlots(p) <= 0
	attempts := p81Attr(p, "quest.garden_of_tranquillity.attempts")
	switch event.StepID {
	case "H6HCCk":
		return p81Answer(!g.meetsRequirements(p))
	case "wUCFpU":
		return p81Answer(g.meetsRequirements(p))
	case "wakmKJ", "-GHnLE", "Y4dNZC", "DCxr1x", "747GEi", "YRgczq", "vKsv44", "PIfUWk", "ZyMUXw", "MjQth1":
		return p81Answer(full)
	case "Sgr3kt", "tr8vQ5", "NCs4Fo", "oCcygL", "VzVPy7", "poFE0R", "P5LnAu", "GtAu9-", "2SAIrr", "VsX4SB":
		return p81Answer(!full)
	case "1Jm_e8":
		return p81Answer(g.stage(p) >= gardenStageBuilding && full)
	case "rPj9J0":
		return p81Answer(g.stage(p) >= gardenStageBuilding && !full)
	case "cvWn-w", "CEvbLN":
		return p81Answer(!p81Has(p, gardenListItem, 1))
	case "gdOmTD":
		return p81Answer(!p81Has(p, gardenListItem, 1) && full)
	case "XQepny":
		return p81Answer(!p81Has(p, gardenListItem, 1) && !full)
	case "mdKMdt":
		return p81Answer(ctx.kind == "queen-use")
	case "IvLJx8", "ykJrJ-":
		return p81Answer(gardenWearing(p, gardenRingItem) || gardenWearing(p, gardenRingAItem))
	case "15eFr0", "HEQTi0":
		return p81Answer(p81Has(p, gardenRingItem, 1) || p81Has(p, gardenRingAItem, 1))
	case "vIsD1i", "KSSVCU":
		return p81Answer(!g.hasRing(p) && (k132aBanked(p, gardenRingItem) || k132aBanked(p, gardenRingAItem)))
	case "vNPoP6", "RlKECi", "aNbCRo":
		return p81Answer(!g.hasCharosAnywhere(p))
	case "IZc3nv":
		return p81Answer(!g.hasRing(p))
	case "uIAHcH", "KfmZlX":
		return p81Answer(g.hasRing(p))
	case "dz2FuV":
		return p81Answer(g.hasCharosAnywhere(p))
	case "INprox", "FE6n_t", "XaqLma", "6vva1d", "ciLJzE", "zPDfLG", "EjzGhc", "JNe-bm":
		return p81Answer(g.wearingCharosA(p))
	case "PJG3SE", "9jX7Nq", "0NoXjB", "5m3Bor", "pg3jbd", "lroBLx", "RV6jQC":
		// lroBLx is also an unfinished-count id upstream;
		// the count reading wins below via fallthrough check.
		if event.StepID == "lroBLx" {
			return p81Answer(g.unfinished(p) >= 6)
		}
		if event.StepID == "9jX7Nq" {
			return p81Answer(g.unfinished(p) >= 1)
		}
		if event.StepID == "RV6jQC" {
			return p81Answer(ctx.kind != "bernald-cure" && !g.wearingCharosA(p))
		}
		return p81Answer(!g.wearingCharosA(p))
	case "uBaVsz":
		return p81Answer(attempts == 0)
	case "p6_fVN":
		return p81Answer(attempts >= 1)
	case "XHGLQ6":
		return p81Answer(p81Has(p, gardenMarigoldsItem, 1))
	case "tv25x9":
		return p81Answer(!g.elapsed(p, "marigold", 20*time.Minute))
	case "SMBSOR":
		return p81Answer(g.elapsed(p, "marigold", 20*time.Minute))
	case "xx4rzY":
		return p81Answer(!p81Has(p, gardenDelphiniumSeed, 1))
	case "0rzTQg":
		return p81Answer(false)
	case "8f8ovQ":
		return p81Answer(!g.wearingCharosA(p))
	case "XlJx8":
		return p81Answer(false)
	case "gwlRoy":
		return p81Answer(g.elapsed(p, "onion", 40*time.Minute))
	case "jGaiJa":
		return p81Answer(g.elapsed(p, "cabbage", 40*time.Minute))
	case "RSBD4A":
		return p81Answer(!g.elapsed(p, "cabbage", 40*time.Minute))
	case "cjBRaq":
		return p81Answer(ctx.kind == "shoot" && ctx.target == "first")
	case "UWWBxf":
		return p81Answer(ctx.kind == "shoot" && ctx.target == "have")
	case "PZVJvu":
		return p81Answer(ctx.kind == "shoot" && ctx.target == "again")
	case "ewZkGk":
		return p81Answer(g.vget(p, gvDantaera) >= 2 && !g.hasShoot(p))
	case "-O8CtU":
		return p81Answer(g.hasShoot(p))
	case "7O53gr":
		return p81Answer(ctx.kind == "bernald-cure")
	case "UvOYOt":
		return p81Answer(ctx.kind == "bernald-strong")
	case "FGN0NU":
		return p81Answer(g.vget(p, gvBernald) == 4 && ctx.kind != "bernald-strong")
	case "IdCT0T":
		return p81Answer(g.vget(p, gvBernald) != 4 && ctx.kind != "bernald-strong")
	case "XWelxT":
		return p81Answer(!p81Has(p, gardenVineSeed, 1) && !k132aBanked(p, gardenVineSeed))
	case "-_9mwd":
		return p81Answer(p81Has(p, gardenVineSeed, 1) || k132aBanked(p, gardenVineSeed))
	case "PBebcs":
		return p81Answer(ctx.kind == "alain" && ctx.craft == "pestle-essence")
	case "Ce3SnJ":
		return p81Answer(ctx.kind == "alain" && ctx.craft == "hammer")
	case "ixshUo":
		return p81Answer(ctx.kind == "alain" && ctx.craft == "shards")
	case "Pgl-Rj":
		return p81Answer(ctx.kind == "alain" && ctx.craft == "dust")
	case "6Ke5IK":
		return p81Answer(ctx.kind == "plant" && ctx.target == "correct")
	case "A1V4Dc":
		return p81Answer(ctx.kind == "plant" && ctx.target == "wrong")
	case "biSWEe":
		return p81Answer(ctx.kind == "plant-water")
	case "QM3nkf":
		return p81Answer(ctx.kind == "plant-compost")
	case "2bZE3g":
		return p81Answer(ctx.kind == "plant-spade")
	case "yb-ee9":
		return p81Answer(g.unfinished(p) == 0 && g.statuesPlaced(p))
	case "7BOj2X":
		return p81Answer(g.unfinished(p) >= 2)
	case "e1a52L":
		return p81Answer(g.unfinished(p) >= 3)
	case "sXknco":
		return p81Answer(g.unfinished(p) >= 4)
	case "lMEGU5":
		return p81Answer(!g.wearingCharosA(p))
	case "Ks_-Uj", "l-NaJG":
		return p81Answer(ctx.kind == "statue-place" && ctx.target == "too-far")
	case "Pex-hM", "Jif1m0":
		return p81Answer(ctx.kind == "statue-place" && ctx.target == "wrong")
	case "Q2yvmr", "xxLtip":
		return p81Answer(ctx.kind == "statue-place" && ctx.target == "correct")
	case "fmSO5r":
		return p81Answer(ctx.kind == "althric-pick" && g.vget(p, gvRingWell) != 1)
	case "Ks4RFG":
		return p81Answer(ctx.kind == "althric-pick" && g.vget(p, gvRingWell) == 1)
	case "HAhsGB":
		return p81Answer(ctx.kind == "althric-pick" && ctx.bush == "red")
	case "Nj1EU9":
		return p81Answer(ctx.kind == "althric-pick" && ctx.bush == "white")
	case "RoQujd":
		return p81Answer(ctx.kind == "althric-pick" && ctx.bush == "pink")
	case "coo4GB", "ubdQWM", "_lru_g", "clXIIc", "Fp6Zr0", "zxpkbw":
		seeds := map[string]string{"coo4GB": "sapling", "ubdQWM": "delphinium", "_lru_g": "orchid",
			"clXIIc": "vine", "Fp6Zr0": "rose", "zxpkbw": "snowdrop"}
		return p81Answer(ctx.kind == "queen-seeds" && ctx.seed == seeds[event.StepID])
	}
	return nil
}

func (g *gardenOfTranquillity) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != gardenStartHook {
		return
	}
	if event.NPCID != gardenEllamariaNPC && event.NPCID != gardenEllamaria2 {
		return
	}
	if g.stage(event.Player) == 0 && g.meetsRequirements(event.Player) {
		g.quest.SetStage(event.Player, gardenStageSent)
	}
}

func (g *gardenOfTranquillity) handleConditionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "IvLJx8", "15eFr0", "vIsD1i", "vNPoP6":
		if g.stage(p) == gardenStageSent {
			g.quest.SetStage(p, gardenStageRing)
		}
	case "uBaVsz":
		p.SetAttribute("quest.garden_of_tranquillity.attempts",
			p81Attr(p, "quest.garden_of_tranquillity.attempts")+1)
		if g.stage(p) < gardenStageFailed {
			g.quest.SetStage(p, gardenStageFailed)
		}
	case "p6_fVN":
		g.activateRing(p)
		if g.stage(p) < gardenStageBuilding {
			g.quest.SetStage(p, gardenStageBuilding)
		}
	case "yb-ee9":
		g.checkGarden(p)
	}
}

func (g *gardenOfTranquillity) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	give := func(item, amount int) { p81Give(p, item, amount) }
	switch event.StepID {
	case "m-VVpe":
		event.Handled = true
		if !p81Has(p, gardenListItem, 1) {
			give(gardenListItem, 1)
		}
		if g.stage(p) == 0 && g.meetsRequirements(p) {
			g.quest.SetStage(p, gardenStageSent)
		}
	case "uPDn0-", "tvi1Yf":
		event.Handled = true
		if !p81Has(p, gardenListItem, 1) {
			give(gardenListItem, 1)
		}
	case "16ihMw":
		event.Handled = true
		if !p81Has(p, gardenTrolleyItem, 1) {
			give(gardenTrolleyItem, 1)
		}
		g.setFlag(p, "trolley", true)
	case "StZldH", "jkEsoU":
		event.Handled = true
		give(gardenDelphiniumSeed, 4)
		if p81Has(p, gardenMarigoldsItem, 1) {
			p81Delete(p, gardenMarigoldsItem, 1)
		}
		g.vset(p, gvElstan, 4)
	case "Raq_4r":
		event.Handled = true
		give(gardenDelphiniumSeed, 4)
	case "_FjB0S", "8xsMcL":
		event.Handled = true
		give(gardenOrchidPinkSeed, 3)
		give(gardenOrchidYellSeed, 3)
		g.vset(p, gvLyra, 3)
	case "b3RCCp", "G67zgV":
		event.Handled = true
		give(gardenSnowdropSeed, 4)
		g.vset(p, gvKragen, 3)
	case "TJjHns":
		event.Handled = true
		if p81Has(p, gardenPureEssenceItem, 1) {
			p81Delete(p, gardenPureEssenceItem, 1)
		} else if p81Has(p, gardenEssenceItem, 1) {
			p81Delete(p, gardenEssenceItem, 1)
		}
		give(gardenShardsItem, 1)
	case "1bplqz":
		event.Handled = true
		if p81Has(p, gardenShardsItem, 1) {
			p81Delete(p, gardenShardsItem, 1)
		}
		give(gardenDustItem, 1)
	case "yUlUJi":
		event.Handled = true
		if p81Has(p, gardenDustItem, 1) {
			p81Delete(p, gardenDustItem, 1)
		}
		if p81Has(p, gardenPlantCureItem, 1) {
			p81Delete(p, gardenPlantCureItem, 1)
		}
		give(gardenStrongCureItem, 1)
	case "i06M8V", "WFJQ9O":
		event.Handled = true
		give(gardenVineSeed, 4)
		g.vset(p, gvBernald, 5)
	case "qr_hUI":
		event.Handled = true
		if !g.hasShoot(p) {
			give(gardenShootItem, 1)
		}
		g.vset(p, gvDantaera, 2)
	case "eMqaFw":
		event.Handled = true
		give(gardenRoseRedSeed, 4)
	case "3mb09S":
		event.Handled = true
		give(gardenRoseWhiteSeed, 4)
	case "eYOoGS":
		event.Handled = true
		give(gardenRosePinkSeed, 4)
	case "SqRZd7":
		event.Handled = true
		if g.stage(p) >= gardenStageFetch && !g.quest.IsComplete(p) {
			g.quest.Complete(p, CompleteOptions{})
		}
	case "4QExCc", "T9Jhnk", "BlJddi", "ddEalu", "uwyKbH", "_y6evL", "hFKwLa":
		event.Handled = true
		if event.Text != "" {
			p.SendMessage(event.Text)
		}
	case "O-3q6x", "SOKMDa", "ASuVin", "UV3jly", "JSUqhR":
		event.Handled = true
	}
}

func (g *gardenOfTranquillity) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !gardenGardeners[event.NpcID] {
		return false
	}
	p := event.Player
	if g.stage(p) < gardenStageBuilding || g.stage(p) >= gardenStageComplete {
		return false
	}
	if !strings.Contains(strings.ToLower(p81NpcOptionOf(event)), "talk") {
		return false
	}
	// First talks start the gardener crop timers.
	switch event.NpcID {
	case gardenElstanNPC:
		if g.vget(p, gvElstan) < 1 {
			g.vset(p, gvElstan, 1)
			g.setTimer(p, "marigold")
		}
	case gardenLyraNPC:
		if g.vget(p, gvLyra) < 1 {
			g.vset(p, gvLyra, 1)
			g.setTimer(p, "onion")
		}
	case gardenKragenNPC:
		if g.vget(p, gvKragen) < 1 {
			g.vset(p, gvKragen, 1)
			g.setTimer(p, "cabbage")
		}
	case gardenDantaeraNPC:
		if g.vget(p, gvDantaera) < 1 {
			g.vset(p, gvDantaera, 1)
		}
	}
	variant := g.gardenerVariant(p, event.NpcID)
	if variant == "" {
		return false
	}
	g.rt.startTranscript(p, event.NpcID, gardenPage, variant, event.NPC)
	return true
}

func (g *gardenOfTranquillity) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, obj, item := event.Player, event.ObjectID, event.ItemID
	// Garden patches.
	for _, patch := range gardenPatches {
		if obj == patch.object {
			event.Handled = true
			if item != patch.seed {
				g.ctx[p] = &gardenContext{kind: "plant", target: "wrong"}
				p.SendMessage("That doesn't belong in this patch.")
				return
			}
			if g.vget(p, patch.varbit) >= patch.grown {
				p.SendMessage("The " + patch.label + " are already fully grown.")
				return
			}
			if !p81Has(p, item, 1) {
				return
			}
			p81Delete(p, item, 1)
			g.vset(p, patch.varbit, patch.planted)
			g.setTimer(p, "patch"+itoa(patch.varbit))
			g.ctx[p] = &gardenContext{kind: "plant", target: "correct"}
			p.SendMessage("You plant the seeds.")
			return
		}
	}
	switch {
	case obj == 884: // Edgeville well
		event.Handled = true
		if item == gardenRingItem || item == gardenRingAItem {
			if p81Has(p, item, 1) {
				p81Delete(p, item, 1)
				g.vset(p, gvRingWell, 1)
				g.ctx[p] = &gardenContext{kind: "althric-well", target: "ring"}
				g.rt.startTranscript(p, gardenAlthricNPC, gardenPage, "talking-to-brother-althric-the-edgeville-well", nil)
			}
			return
		}
		if item == gardenFishingRodItem || item == gardenFlyRodItem || item == gardenOilyRodItem {
			if g.vget(p, gvRingWell) == 1 {
				g.vset(p, gvRingWell, 2)
				p81Give(p, gardenRingAItem, 1)
				p.SendMessage("You fish the ring out of the well.")
			} else {
				p.SendMessage("You catch nothing.")
			}
		}
	case obj == 9254: // Burthorpe vines
		event.Handled = true
		if item == gardenPlantCureItem && p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			if g.vget(p, gvBernald) < 2 {
				g.vset(p, gvBernald, 2)
			}
			g.ctx[p] = &gardenContext{kind: "bernald-cure"}
			g.rt.startTranscript(p, gardenBernaldNPC, gardenPage, "talking-to-bernald", nil)
		}
		if item == gardenStrongCureItem && p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			g.vset(p, gvBernald, 4)
			g.ctx[p] = &gardenContext{kind: "bernald-strong"}
			g.rt.startTranscript(p, gardenBernaldNPC, gardenPage, "talking-to-alain-talking-to-bernald-with-the-stronger-plant-cure", nil)
		}
	case obj == 9250 || obj == 9251: // source statues
		event.Handled = true
		if item != gardenTrolleyItem {
			return
		}
		varbit, variant := gvSaradomin, "pushing-the-statues-statue-of-saradomin-falador"
		if obj == 9251 {
			varbit, variant = gvKing, "pushing-the-statues-lumbridge-king"
		}
		if g.vget(p, varbit) >= 2 {
			p.SendMessage("That statue is already in the garden.")
			return
		}
		g.vset(p, varbit, 1)
		g.vset(p, gvTrolley, varbit-962) // 1 saradomin, 2 king
		g.rt.startTranscript(p, gardenEllamariaNPC, gardenPage, variant, nil)
	case obj == 9252 || obj == 9253: // garden plinths
		event.Handled = true
		if item != gardenTrolleyItem {
			return
		}
		varbit := gvKing
		if obj == 9253 {
			varbit = gvSaradomin
		}
		if g.vget(p, varbit) != 1 {
			g.ctx[p] = &gardenContext{kind: "statue-place", target: "wrong"}
			p.SendMessage("This isn't the right plinth for that statue.")
			return
		}
		g.vset(p, varbit, 2)
		g.vset(p, gvTrolley, 0)
		g.ctx[p] = &gardenContext{kind: "statue-place", target: "correct"}
		p.SendMessage("You place the statue on its plinth.")
		g.checkGarden(p)
	case obj == 9263: // Ice Mountain white tree
		event.Handled = true
		if g.stage(p) >= gardenStageBuilding && !g.hasShoot(p) {
			g.ctx[p] = &gardenContext{kind: "shoot", target: "first"}
			g.rt.startTranscript(p, gardenDantaeraNPC, gardenPage, "talking-to-dantaera-getting-the-white-tree-shoot", nil)
		}
	}
}

func (g *gardenOfTranquillity) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	pair := func(x, y int) bool { return (a == x && b == y) || (a == y && b == x) }
	swap := func(from, to int, craft string) {
		event.Handled = true
		if p81Has(p, from, 1) {
			p81Delete(p, from, 1)
			p81Give(p, to, 1)
			g.ctx[p] = &gardenContext{kind: "alain", craft: craft}
		}
	}
	switch {
	case pair(gardenPestleItem, gardenEssenceItem):
		swap(gardenEssenceItem, gardenShardsItem, "pestle-essence")
	case pair(gardenPestleItem, gardenPureEssenceItem):
		swap(gardenPureEssenceItem, gardenShardsItem, "pestle-essence")
	case pair(gardenHammerItem, gardenShardsItem):
		swap(gardenShardsItem, gardenDustItem, "hammer")
	case pair(gardenDustItem, gardenPlantCureItem):
		event.Handled = true
		if p81Has(p, gardenDustItem, 1) && p81Has(p, gardenPlantCureItem, 1) {
			p81Delete(p, gardenDustItem, 1)
			p81Delete(p, gardenPlantCureItem, 1)
			p81Give(p, gardenStrongCureItem, 1)
			g.ctx[p] = &gardenContext{kind: "alain", craft: "dust"}
		}
	case pair(gardenShootItem, gardenFilledPotItem):
		event.Handled = true
		if p81Has(p, gardenShootItem, 1) && p81Has(p, gardenFilledPotItem, 1) {
			p81Delete(p, gardenShootItem, 1)
			p81Delete(p, gardenFilledPotItem, 1)
			p81Give(p, gardenShootPottedItem, 1)
		}
	case a == gardenShootPottedItem || b == gardenShootPottedItem:
		other := a
		if other == gardenShootPottedItem {
			other = b
		}
		if other >= 5331 && other <= 5340 { // watering cans
			event.Handled = true
			if p81Has(p, gardenShootPottedItem, 1) {
				p81Delete(p, gardenShootPottedItem, 1)
				p81Give(p, gardenSaplingItem, 1)
				p.SendMessage("The shoot grows into a sapling.")
			}
		}
	}
}

func (g *gardenOfTranquillity) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if (event.NpcID == gardenEllamariaNPC || event.NpcID == gardenEllamaria2) &&
		g.stage(p) >= gardenStageBuilding {
		seeds := map[int]string{gardenSaplingItem: "sapling", gardenDelphiniumSeed: "delphinium",
			gardenOrchidPinkSeed: "orchid", gardenOrchidYellSeed: "orchid", gardenVineSeed: "vine",
			gardenRoseRedSeed: "rose", gardenRoseWhiteSeed: "rose", gardenRosePinkSeed: "rose",
			gardenSnowdropSeed: "snowdrop"}
		if seed, ok := seeds[event.ItemID]; ok {
			event.Handled = true
			g.ctx[p] = &gardenContext{kind: "queen-seeds", seed: seed}
			g.rt.startTranscript(p, event.NpcID, gardenPage, "talking-to-ellamaria-with-the-seeds", nil)
		}
	}
	if event.NpcID == gardenElstanNPC && event.ItemID == gardenMarigoldsItem {
		event.Handled = true
		g.rt.startTranscript(p, event.NpcID, gardenPage, "talking-to-elstan-talking-to-elstan-again", nil)
	}
}

func (g *gardenOfTranquillity) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	g.refreshGrowth(p)
	roses := map[int]struct {
		seed, varbit int
		bush         string
	}{9260: {gardenRoseRedSeed, gvRoseRed, "red"}, 9261: {gardenRosePinkSeed, gvRosePink, "pink"},
		9262: {gardenRoseWhiteSeed, gvRoseWhite, "white"}}
	if rose, ok := roses[event.ObjectID]; ok {
		if g.stage(p) < gardenStageBuilding {
			return false
		}
		g.ctx[p] = &gardenContext{kind: "althric-pick", bush: rose.bush}
		if g.vget(p, rose.varbit) < 4 {
			g.vset(p, rose.varbit, 4)
		}
		g.rt.startTranscript(p, gardenAlthricNPC, gardenPage, "talking-to-brother-althric-talking-to-brother-althric-again", nil)
		return true
	}
	if event.ObjectID == 9209 && strings.Contains(strings.ToLower(event.Option), "fruit") {
		if g.vget(p, gvWhiteTree) >= 8 {
			p81Give(p, gardenFruitItem, 1)
			p.SendMessage("You pick a white tree fruit.")
			// Gap fix (Phase 209): Varrock diary task.
			if g.api != nil {
				g.api.EmitCustomEvent(
					"garden-of-tranquillity:white-tree-fruit",
					map[string]any{"player": p})
			}
		}
		return true
	}
	return false
}

func (g *gardenOfTranquillity) sendSubVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for varbit := 962; varbit <= 988; varbit++ {
		sender.SendVarbit(varbit, g.vget(p, varbit))
	}
}
func (g *gardenOfTranquillity) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		g.refreshGrowth(event.Player)
		g.sendSubVarbits(event.Player)
	}
}

func (g *gardenOfTranquillity) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= gardenStageComplete:
		return []string{"<str>I built Queen Ellamaria's garden and fetched King Roald.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= gardenStageFetch:
		return []string{"<str>The garden is finished.</str>", "",
			"I should fetch <col=800000>King Roald</col> to see it."}
	case stage >= gardenStageBuilding:
		return []string{"Queen Ellamaria wants her garden built: plant the seeds",
			"from the gardeners and haul both statues in with the trolley.",
			"Patches still to grow: " + itoa(g.unfinished(p)) + "."}
	case stage >= gardenStageFailed:
		return []string{"I failed the Wise Old Man's diplomacy test.",
			"I should retake it wearing the <col=800000>Ring of Charos</col>."}
	case stage >= gardenStageRing:
		return []string{"The Wise Old Man wants me to bring him the",
			"<col=800000>Ring of Charos</col> from Creature of Fenkenstrain."}
	case stage >= gardenStageSent:
		return []string{"Queen Ellamaria sent me to the <col=800000>Wise Old Man</col>",
			"in <col=800000>Draynor Village</col>."}
	}
	return []string{"I can start this quest by talking to <col=800000>Queen Ellamaria</col>",
		"in <col=800000>Varrock Palace</col>.", "",
		"I need 25 Farming and Creature of Fenkenstrain complete."}
}

func registerGardenOfTranquillity(rt *runtime, api *plugins.Api) *gardenOfTranquillity {
	g := &gardenOfTranquillity{rt: rt, api: api, ctx: map[*game.Player]*gardenContext{}, now: time.Now}
	g.quest = rt.registerQuest(api, QuestDef{
		Key: "garden_of_tranquillity", Name: gardenPage, VarpID: gardenVarp, HasVarp: true,
		VarbitID: gardenVarbit, HasVarbit: true,
		StartedValue: intPtr(gardenStageSent), CompletionValue: intPtr(gardenStageComplete),
		QuestPoints: 2,
		XPRewards:   []XPReward{{SkillID: game.SkillFarming, Amount: 5000, Label: "Farming"}},
		OtherRewards: []string{"The Ring of Charos(a) (the same ring, activated)", "An acorn",
			"An apple tree seed", "5 Guam seeds", "Compost potion(4)"},
		BuildJournal: g.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			g.activateRing(p)
			p.Skills().AddExperiences(game.SkillFarming, 5000)
			p81Give(p, gardenAcornItem, 1)
			p81Give(p, gardenAppleSeedItem, 1)
			p81Give(p, gardenGuamSeedItem, 5)
			p81Give(p, gardenCompostPotItem, 1)
		},
	})
	for varbit := 962; varbit <= 988; varbit++ {
		api.PersistAttribute(gardenAttr(varbit))
	}
	for _, name := range []string{"attempts", "roald", "trolley", "t-marigold", "t-onion", "t-cabbage"} {
		api.PersistAttribute("quest.garden_of_tranquillity." + name)
	}
	for _, patch := range gardenPatches {
		api.PersistAttribute("quest.garden_of_tranquillity.t-patch" + itoa(patch.varbit))
	}
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", g.handleConditionEvent)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	noted := false
	api.OnItemOnObject(g.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(g.handleItemOnItem, nil)
	api.OnItemOnNpc(g.handleItemOnNpc, nil)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		if g.handleObjectInteraction(event) {
			event.Handled = true
		}
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{"Talk-to": g.handleNpcInteraction})
	api.OnPlayerLogin(g.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p, ok := payload.(*game.Player); ok {
			g.sendSubVarbits(p)
		}
	})
	return g
}
