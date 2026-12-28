package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Zogre Flesh Eaters (members), ported from
// ZogreFleshEaters.Quest.js (1,397 lines).
//
// The words come from the "Zogre Flesh Eaters" transcript
// page plus the indexed Grish/Zavistic Rarve/Sithik Ints/
// Irwin Feaselbaum/Uglug Nar/Bartender (Dragon Inn) pages;
// this selects the variant for Grish, the ogre guards, the
// zombie, Uglug Nar, Zavistic and Sithik, answers the
// prose/step-id conditions, runs the start/complete
// actions, the evidence hand-ins and the tomb gameplay
// (lectern, skeleton, coffin, plinth).
//
// Stages (varbit 487): 2 investigate, 3 barricade smashed,
// 4 Sithik (evidence in, potion received), 6 potion (tea
// poisoned), 8 permanent spell, 10 given key, 12 killed
// Slash Bash, 14 complete. Coffin/evidence sub-progress
// and one-shot flags live in persisted attributes, mirrored
// to varbits 488-500/503 as upstream.
//
// Rewards: 1 Quest point, 2,000 Fletching/Ranged/Herblore
// XP, 3 ourg bones and 2 zogre bones (the reward item plus
// the grant's two of each), the Relicym's
// balm / comp ogre bow / brutal arrow unlocks and Uglug
// Nar's shop.
//
// Gaps (upstream's own, kept): the Jiggig cutscene camera
// and blackened-area entry are not played; the cup of tea
// is a ground item, so pouring is item-on-ground-item (plus
// a raw 4838 object fallback); Relicym's balm mixing and
// brutal-arrow fletching are not reproduced (only the
// unlocks); Slash Bash spawns owner-only with no
// disease/despawn simulation; the "grows weary" message is
// not triggered; the black-prism 2,000-coin sale is not
// wired. The guard's crush swaps the mapped Barricade locs
// for Crushed barricades and the climb teleports over; the
// locked Ogre stone doors are removed once the key is held.

const (
	zfePage          = "Zogre Flesh Eaters"
	zfeVarbit        = 487
	zfeStageStarted  = 2
	zfeStageBarric   = 3
	zfeStageSithik   = 4
	zfeStagePotion   = 6
	zfeStagePerm     = 8
	zfeStageKey      = 10
	zfeStageKilled   = 12
	zfeStageComplete = 14

	zfeGrishNPC     = 860
	zfeUglugNPC     = 861
	zfeZombieNPC    = 880
	zfeZavisticNPC  = 881
	zfeSlashBashNPC = 882
	zfeSithikNPC    = 883
	zfeIrwinNPC     = 888
	zfeBartenderNPC = 1320

	zfeBrokenLecternObj = 6846
	zfeBellObj          = 6847
	zfeDrawersObj       = 6875
	zfeCupboardObj      = 6876
	zfeWardrobeObj      = 6877
	zfeSkeletonObj      = 6893
	zfeStandObj         = 6897
	zfeTeaObjectID      = 4838
	zfeCrushedID        = 6881
	zfeCrushedID2       = 6882

	zfeTornPage       = 4809
	zfeBlackPrism     = 4808
	zfeBackpack       = 4810
	zfeTankard        = 4811
	zfePortraitGood   = 4814
	zfePortraitBad    = 4815
	zfeSignedPortrait = 4816
	zfePortraitBook   = 4817
	zfeArtefact       = 4818
	zfeHamBook        = 4829
	zfeZogreBones     = 4812
	zfeOurgBones      = 4834
	zfeStrangePotion  = 4836
	zfeNecroBook      = 4837
	zfeCupOfTea       = 4838
	zfeGateKey        = 4839
	zfeSampleBottle   = 3377
	zfePapyrus        = 970
	zfeCharcoal       = 973
	zfeKnife          = 946
	zfeRottenFood     = 2959
	zfeCookedChompy   = 2878
	zfeSuperRestore3  = 3026
	zfeCoins          = 995

	zfeSearchAttr       = "quest.zogre_flesh_eaters.search"
	zfeDeclinedAttr     = "quest.zogre_flesh_eaters.declined"
	zfeAskedLookAttr    = "quest.zogre_flesh_eaters.asked_look"
	zfeAskedRemoveAttr  = "quest.zogre_flesh_eaters.asked_remove"
	zfeMakeBrutalAttr   = "quest.zogre_flesh_eaters.make_brutal"
	zfeMakeCureAttr     = "quest.zogre_flesh_eaters.make_cure"
	zfeTankardShownAttr = "zogre-flesh-eaters:zavistic-tankard-shown"
	zfeNecroShownAttr   = "quest.zogre_flesh_eaters.necro_shown"
	zfeHamShownAttr     = "quest.zogre_flesh_eaters.ham_shown"
	zfePortraitShown    = "quest.zogre_flesh_eaters.portrait_shown"
	zfeInnkeeperSigned  = "quest.zogre_flesh_eaters.innkeeper_signed"
	zfeInnkeeperMug     = "zogre-flesh-eaters:innkeeper-mug-shown"
	zfeInnkeeperPort    = "zogre-flesh-eaters:innkeeper-portrait-shown"
	zfeMakeBowAttr      = "zogre-flesh-eaters:make-composite-bow"
	zfeSoldBalmAttr     = "quest.zogre_flesh_eaters.sold_balm"
	zfeSkeletonAttr     = "quest.zogre_flesh_eaters.skeleton"
	zfeTransformedAttr  = "quest.zogre_flesh_eaters.transformed"
	zfePotionUsedAttr   = "quest.zogre_flesh_eaters.potion_used"
	zfeDoorLeavingAttr  = "quest.zogre_flesh_eaters.door_leaving"

	zfeEvidenceVariant = "investigating-b-vahn-talking-to-zavistic-rarve-after-gathering-evidence"
)

var (
	zfeGuardNPCs    = map[int]bool{864: true, 865: true}
	zfeSithikNPCs   = map[int]bool{883: true, 884: true}
	zfeJohanhusNPCs = map[int]bool{2535: true, 4330: true}
	zfeCoffinObjs   = map[int]bool{6844: true, 6845: true, 6843: true}
	zfeTombDoorObjs = map[int]bool{6871: true, 6872: true}
	zfeBedObjs      = map[int]bool{6888: true, 6889: true, 6887: true}
	zfeBalmItems    = []int{4842, 4844, 4846, 4848}
	zfeBarricade    = []struct{ id, x, y, face int }{
		{6858, 2456, 3044, 1}, {6856, 2456, 3045, 3}, {6856, 2456, 3046, 3},
		{6856, 2456, 3047, 3}, {6878, 2456, 3048, 3}, {6879, 2456, 3049, 3},
		{6856, 2456, 3050, 3}, {6856, 2456, 3051, 3}, {6857, 2456, 3052, 3},
		{6858, 2458, 3046, 1}, {6856, 2458, 3047, 3}, {6856, 2458, 3048, 3},
		{6856, 2458, 3049, 3}, {6857, 2458, 3050, 3},
	}
	zfeStairs = []struct {
		id, x, y, z int
		up          bool
		to          game.Location
	}{
		{6841, 2485, 3042, 0, false, game.Location{X: 2477, Y: 9436, Z: 2}},
		{6842, 2478, 9437, 2, true, game.Location{X: 2484, Y: 3041, Z: 0}},
		{6841, 2443, 9417, 2, false, game.Location{X: 2446, Y: 9418, Z: 0}},
		{6842, 2443, 9417, 0, true, game.Location{X: 2442, Y: 9417, Z: 2}},
	}
	zfeDoorLeaves = []struct{ id, x, y int }{
		{6871, 2440, 9426}, {6872, 2441, 9426},
		{6871, 2441, 9433}, {6872, 2442, 9433},
	}
	zfeAuxFlags = []struct {
		varbit int
		attr   string
	}{
		{489, zfeInnkeeperMug}, {490, zfeInnkeeperPort},
		{491, zfeNecroShownAttr}, {492, zfeHamShownAttr},
		{493, zfeTankardShownAttr}, {494, zfePortraitShown},
		{495, zfeTransformedAttr}, {498, zfeMakeCureAttr},
		{499, zfeMakeBrutalAttr}, {500, zfeMakeBowAttr},
	}
	zfePersisted = []string{
		zfeSearchAttr, zfeDeclinedAttr, zfeAskedLookAttr, zfeAskedRemoveAttr,
		zfeMakeBrutalAttr, zfeMakeCureAttr, zfeNecroShownAttr, zfeHamShownAttr,
		zfePortraitShown, zfeInnkeeperSigned, zfeSoldBalmAttr, zfeSkeletonAttr,
		zfeTransformedAttr, zfePotionUsedAttr,
	}
)

type zogreFleshEaters struct {
	rt              *runtime
	api             *plugins.Api
	quest           *Quest
	liftRoll        bool
	paintRoll       bool
	barricadeCrush  bool
	slashBashByPlay map[*game.Player]*game.NPC
	zombieByPlayer  map[*game.Player]*game.NPC
}

func (z *zogreFleshEaters) flag(p *game.Player, key string) bool {
	return p81Flag(p, key)
}

func (z *zogreFleshEaters) setFlag(p *game.Player, key string, value bool) {
	p81SetFlag(p, key, value)
	z.syncAuxiliary(p)
}

func (z *zogreFleshEaters) progress(p *game.Player) int { return p81Attr(p, zfeSearchAttr) }

func (z *zogreFleshEaters) setProgress(p *game.Player, value int) {
	if value > z.progress(p) {
		p.SetAttribute(zfeSearchAttr, value)
	}
	z.syncAuxiliary(p)
}

func (z *zogreFleshEaters) syncAuxiliary(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for _, aux := range zfeAuxFlags {
		value := 0
		if z.flag(p, aux.attr) {
			value = 1
		}
		sender.SendVarbit(aux.varbit, value)
	}
	search := z.progress(p)
	if z.flag(p, zfeAskedLookAttr) {
		search = 5
	}
	sender.SendVarbit(488, search)
	sender.SendVarbit(503, p81Attr(p, zfeSkeletonAttr))
}

func (z *zogreFleshEaters) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		z.syncAuxiliary(p)
	}
}

func zfeTakeAll(p *game.Player, itemID int) {
	if amount := p.Inventory().GetAmount(itemID); amount > 0 {
		p81Delete(p, itemID, amount)
	}
}

func (z *zogreFleshEaters) requirementsMet(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillRanged) < 30 ||
		p.Skills().CurrentLevel(game.SkillFletching) < 30 ||
		p.Skills().CurrentLevel(game.SkillSmithing) < 4 ||
		p.Skills().CurrentLevel(game.SkillHerblore) < 8 {
		return false
	}
	return k132aQuestStage(z.rt, p, "jungle_potion") >= 12 &&
		k132aQuestStage(z.rt, p, "big_chompy_bird_hunting") >= 65
}

func (z *zogreFleshEaters) allEvidence(p *game.Player) bool {
	return z.flag(p, zfeTankardShownAttr) && z.flag(p, zfeNecroShownAttr) &&
		z.flag(p, zfeHamShownAttr) && z.flag(p, zfePortraitShown)
}

func (z *zogreFleshEaters) consumeBalm(p *game.Player) {
	for _, itemID := range zfeBalmItems {
		if p81Has(p, itemID, 1) {
			p81Delete(p, itemID, 1)
			return
		}
	}
}

// ---- variant selection ----

func (z *zogreFleshEaters) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := z.quest.GetStage(p)
	page, variant := zfePage, ""
	switch {
	case npcID == zfeGrishNPC:
		switch {
		case stage >= zfeStageComplete:
			page, variant = "Grish", "standard-dialogue-after-zogre-flesh-eaters"
		case stage >= zfeStageKilled:
			variant = "defeating-the-zogres-talking-to-grish-after-killing-slash-bash"
		case stage >= zfeStageKey:
			if !p81Has(p, zfeGateKey, 1) {
				p81Give(p, zfeGateKey, 1)
				p.SendMessage("Grish gives you another ogre gate key.")
				variant = "defeating-the-zogres-talking-to-grish-talking-to-grish-after-losing-the-ogre-gate-key"
			} else {
				variant = "defeating-the-zogres-talking-to-grish-after-getting-the-ogre-gate-key"
			}
		case stage >= zfeStagePerm:
			variant = "defeating-the-zogres-talking-to-grish"
		case stage >= zfeStageStarted:
			variant = "getting-started-talking-to-grish-after-starting-the-quest"
		case z.flag(p, zfeDeclinedAttr):
			variant = "getting-started-talking-to-grish-after-declining-to-start-the-quest"
		default:
			variant = "getting-started-talking-to-grish"
		}
	case zfeGuardNPCs[npcID]:
		if stage == zfeStageStarted {
			variant = "getting-started-talking-to-the-ogre-guard"
		}
	case npcID == zfeZombieNPC:
		if stage >= zfeStageStarted {
			variant = "entering-jiggig-talking-to-the-zombie"
		}
	case npcID == zfeUglugNPC:
		if stage >= zfeStageStarted {
			variant = "defeating-the-zogres-talking-to-uglug-nar-before-using-relicym-s-balm-on-him"
		}
	case npcID == zfeZavisticNPC:
		switch {
		case stage < zfeStageStarted:
		case stage >= zfeStagePotion:
			variant = "investigating-b-vahn-talking-to-zavistic-rarve-after-giving-sithik-the-potion"
		case stage >= zfeStageSithik:
			variant = "investigating-b-vahn-talking-to-zavistic-rarve-after-getting-the-potion"
		case z.progress(p) >= 4:
			variant = zfeEvidenceVariant
		}
	case zfeSithikNPCs[npcID]:
		variant = z.sithikVariant(p)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(page, variant)
}

func (z *zogreFleshEaters) sithikVariant(p *game.Player) string {
	stage := z.quest.GetStage(p)
	if stage < zfeStageStarted {
		return ""
	}
	if !z.flag(p, zfeTransformedAttr) && stage == zfeStagePotion &&
		z.flag(p, zfePotionUsedAttr) {
		z.setFlag(p, zfeTransformedAttr, true)
	}
	if z.flag(p, zfeTransformedAttr) {
		if stage >= zfeStagePerm {
			return "investigating-b-vahn-talking-to-ogre-sithik-again"
		}
		return "investigating-b-vahn-talking-to-sithik-ints-in-ogre-form"
	}
	if stage >= zfeStageSithik {
		return "investigating-b-vahn-talking-to-sithik-ints-after-convincing-zavistic-rarve"
	}
	if z.progress(p) >= 4 {
		return "investigating-b-vahn-talking-to-sithik-ints"
	}
	return "investigating-b-vahn-talking-to-sithik-ints-before-talking-to-zavistic-rarve"
}

// ---- conditions ----

func (z *zogreFleshEaters) conditionByStepID(p *game.Player, stepID string) *bool {
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	switch stepID {
	case "toG5S7":
		return p81Answer(!z.requirementsMet(p))
	case "GT4F6A", "Ob27cX":
		return p81Answer(p81FreeSlots(p) < 3)
	case "czaQnN", "Ljpqrr", "twNelb":
		return p81Answer(p81FreeSlots(p) < 1)
	case "rckqX2":
		z.liftRoll = p81RandInt(2) == 0
		return p81Answer(z.liftRoll)
	case "ddiH2D":
		return p81Answer(!z.liftRoll)
	case "9k8sn2":
		z.paintRoll = p81RandInt(2) == 0
		return p81Answer(z.paintRoll)
	case "66ZRpQ":
		return p81Answer(!z.paintRoll)
	case "tLq07i":
		return p81Answer(has(zfeBlackPrism) && !has(zfeTornPage))
	case "68lhGh":
		return p81Answer(has(zfeTornPage) && !has(zfeBlackPrism))
	case "Hssvbr":
		return p81Answer(has(zfeBlackPrism) && has(zfeTornPage))
	case "MtHBKX", "6aBsZ9", "Wkh1-k":
		return p81Answer(has(zfeTankard))
	case "t-PJT_":
		return p81Answer(k132aQuestStage(z.rt, p, "hand_in_the_sand") > 0)
	case "-LI826":
		return p81Answer(k132aQuestStage(z.rt, p, "hand_in_the_sand") <= 0)
	case "lv5Jxg":
		return p81Answer(!z.flag(p, zfeAskedLookAttr))
	case "LZ6MaG":
		return p81Answer(z.flag(p, zfeAskedLookAttr))
	case "t38Fjy":
		return p81Answer(has(zfePapyrus) && !has(zfeCharcoal))
	case "6c9Ccd":
		return p81Answer(has(zfeCharcoal) && !has(zfePapyrus))
	case "9Yhl46":
		return p81Answer(!has(zfePapyrus) && !has(zfeCharcoal))
	case "eckvkY":
		return p81Answer(!has(zfeCharcoal))
	case "dNfjE1":
		return p81Answer(has(zfeCharcoal))
	case "ToSRHJ":
		return p81Answer(has(zfeNecroBook))
	case "r_ML9k":
		return p81Answer(z.flag(p, zfeNecroShownAttr))
	case "BB0Rho":
		return p81Answer(has(zfeHamBook))
	case "zgnhIQ":
		return p81Answer(z.flag(p, zfeHamShownAttr))
	case "AF2zp6":
		return p81Answer(z.flag(p, zfeTankardShownAttr))
	case "u1Dkcd":
		return p81Answer(has(zfeSignedPortrait))
	case "1h6l2m":
		return p81Answer(z.flag(p, zfePortraitShown))
	case "uE6dyG":
		return p81Answer(!z.allEvidence(p))
	case "oBTnmc":
		return p81Answer(z.allEvidence(p))
	case "Rkj_LO":
		return p81Answer(!has(zfeStrangePotion) && !z.flag(p, zfePotionUsedAttr))
	case "QodAi6":
		return p81Answer(!z.flag(p, zfeAskedRemoveAttr))
	case "84F4T8":
		return p81Answer(z.flag(p, zfeAskedRemoveAttr))
	case "uKFksI":
		return p81Answer(!z.flag(p, zfeMakeBrutalAttr))
	case "7KzANk":
		return p81Answer(z.flag(p, zfeMakeBrutalAttr))
	case "ZT09es":
		return p81Answer(!z.flag(p, zfeMakeCureAttr))
	case "at84Cb":
		return p81Answer(z.flag(p, zfeMakeCureAttr) && z.flag(p, zfeTransformedAttr))
	case "9HAA4w":
		return p81Answer(z.flag(p, zfeMakeCureAttr) && !z.flag(p, zfeTransformedAttr))
	case "VNrY6X":
		return p81Answer(has(zfeGateKey) && !z.flag(p, zfeDoorLeavingAttr))
	case "ugvauV":
		return p81Answer(!has(zfeGateKey) && !z.flag(p, zfeDoorLeavingAttr))
	case "_u1zNb":
		return p81Answer(z.flag(p, zfeDoorLeavingAttr))
	case "qO0PC_":
		return p81Answer(has(zfeArtefact))
	case "1KSrVG":
		return p81Answer(!has(zfeArtefact))
	}
	return nil
}

func (z *zogreFleshEaters) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	npcID := event.NpcID
	if !zfeSithikNPCs[npcID] && !zfeGuardNPCs[npcID] &&
		npcID != zfeGrishNPC && npcID != zfeZombieNPC &&
		npcID != zfeUglugNPC && npcID != zfeZavisticNPC {
		return nil
	}
	p := event.Player
	if byID := z.conditionByStepID(p, event.StepID); byID != nil {
		return byID
	}
	value := strings.ToLower(event.Text)
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	switch {
	case strings.Contains(value, "doesn't have the requirements to start the quest"):
		return p81Answer(!z.requirementsMet(p))
	case strings.Contains(value, "does not have 3 inventory spaces"):
		return p81Answer(p81FreeSlots(p) < 3)
	case strings.Contains(value, "does not have enough inventory space"),
		strings.Contains(value, "if the player has no inventory space"):
		return p81Answer(p81FreeSlots(p) < 1)
	case strings.Contains(value, "fails at painting"):
		z.paintRoll = p81RandInt(2) == 0
		return p81Answer(z.paintRoll)
	case strings.Contains(value, "succeeds at painting"):
		return p81Answer(!z.paintRoll)
	case strings.Contains(value, "if the player fails"):
		z.liftRoll = p81RandInt(2) == 0
		return p81Answer(z.liftRoll)
	case strings.Contains(value, "if the player succeeds"):
		return p81Answer(!z.liftRoll)
	case strings.Contains(value, "black prism but not the torn page"):
		return p81Answer(has(zfeBlackPrism) && !has(zfeTornPage))
	case strings.Contains(value, "torn page but not the black prism"):
		return p81Answer(has(zfeTornPage) && !has(zfeBlackPrism))
	case strings.Contains(value, "black prism and torn page"):
		return p81Answer(has(zfeBlackPrism) && has(zfeTornPage))
	case strings.Contains(value, "shown zavistic the dragon inn tankard"):
		return p81Answer(z.flag(p, zfeTankardShownAttr))
	case strings.Contains(value, "dragon inn tankard"):
		return p81Answer(has(zfeTankard))
	case strings.Contains(value, "not started the hand in the sand"):
		return p81Answer(k132aQuestStage(z.rt, p, "hand_in_the_sand") <= 0)
	case strings.Contains(value, "started the hand in the sand"):
		return p81Answer(k132aQuestStage(z.rt, p, "hand_in_the_sand") > 0)
	case strings.Contains(value, "papyrus but not charcoal"):
		return p81Answer(has(zfePapyrus) && !has(zfeCharcoal))
	case strings.Contains(value, "charcoal but not papyrus"):
		return p81Answer(has(zfeCharcoal) && !has(zfePapyrus))
	case strings.Contains(value, "has neither"):
		return p81Answer(!has(zfePapyrus) && !has(zfeCharcoal))
	case strings.Contains(value, "doesn't have charcoal"):
		return p81Answer(!has(zfeCharcoal))
	case strings.Contains(value, "has charcoal"):
		return p81Answer(has(zfeCharcoal))
	case strings.Contains(value, "shown zavistic the necromancy book"):
		return p81Answer(z.flag(p, zfeNecroShownAttr))
	case strings.Contains(value, "has the necromancy book"):
		return p81Answer(has(zfeNecroBook))
	case strings.Contains(value, "shown zavistic the book of 'h.a.m'"):
		return p81Answer(z.flag(p, zfeHamShownAttr))
	case strings.Contains(value, "book of 'h.a.m'"):
		return p81Answer(has(zfeHamBook))
	case strings.Contains(value, "shown zavistic the signed portrait"):
		return p81Answer(z.flag(p, zfePortraitShown))
	case strings.Contains(value, "has the signed portrait"):
		return p81Answer(has(zfeSignedPortrait))
	case strings.Contains(value, "not yet shown all 4 pieces of evidence"):
		return p81Answer(!z.allEvidence(p))
	case strings.Contains(value, "shown all 4 pieces of evidence"):
		return p81Answer(z.allEvidence(p))
	case strings.Contains(value, "lost the potion"):
		return p81Answer(!has(zfeStrangePotion) && !z.flag(p, zfePotionUsedAttr))
	case strings.Contains(value, "does not have the ogre gate key"):
		return p81Answer(!has(zfeGateKey))
	case strings.Contains(value, "has the ogre gate key"):
		return p81Answer(has(zfeGateKey))
	case strings.Contains(value, "if the player is leaving"):
		return p81Answer(z.flag(p, zfeDoorLeavingAttr))
	case strings.Contains(value, "still has the artefact"),
		strings.Contains(value, "has the ogre artefact"):
		return p81Answer(has(zfeArtefact))
	case strings.Contains(value, "lost the ogre artefact"):
		return p81Answer(!has(zfeArtefact))
	case strings.Contains(value, "asking him again as an ogre"):
		return p81Answer(z.flag(p, zfeMakeCureAttr) && z.flag(p, zfeTransformedAttr))
	case strings.Contains(value, "asking him again as a human"):
		return p81Answer(z.flag(p, zfeMakeCureAttr) && !z.flag(p, zfeTransformedAttr))
	case strings.Contains(value, "asking for the first time"):
		return p81Answer(false)
	case strings.Contains(value, "asking him again"):
		return p81Answer(true)
	}
	return nil
}

// ---- choice / condition / action ----

func (z *zogreFleshEaters) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != zfeGrishNPC || z.quest.GetStage(event.Player) >= zfeStageStarted {
		return
	}
	text := strings.ToLower(event.Option)
	if strings.Contains(text, "too dangerous") || strings.Contains(text, "sorry, i have to go") {
		z.setFlag(event.Player, zfeDeclinedAttr, true)
	} else if strings.Contains(text, "yes, i want to help") {
		z.setFlag(event.Player, zfeDeclinedAttr, false)
	}
}

func (z *zogreFleshEaters) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "ddiH2D":
		z.setProgress(p, 3)
		return
	case "lv5Jxg":
		z.setFlag(p, zfeAskedLookAttr, true)
		return
	case "QodAi6", "84F4T8":
		z.setFlag(p, zfeAskedRemoveAttr, true)
	case "uKFksI", "7KzANk":
		z.setFlag(p, zfeMakeBrutalAttr, true)
	case "ZT09es", "at84Cb", "9HAA4w":
		z.setFlag(p, zfeMakeCureAttr, true)
	default:
		return
	}
	if z.flag(p, zfeTransformedAttr) && z.quest.GetStage(p) < zfeStagePerm {
		z.quest.SetStage(p, zfeStagePerm)
	}
}

func (z *zogreFleshEaters) handleMessageStep(p *game.Player, stepID string) {
	giveIfMissing := func(itemID int) {
		if !p81Has(p, itemID, 1) {
			p81Give(p, itemID, 1)
		}
	}
	switch stepID {
	case "CEI1zE", "WX1Eih", "thEwXi":
		z.setProgress(p, 4)
	case "tFIOsZ":
		z.setFlag(p, zfeNecroShownAttr, true)
	case "QZF9jm":
		z.setFlag(p, zfeHamShownAttr, true)
	case "m5Yh81", "piuCKA", "jrf_wW":
		z.setFlag(p, zfeTankardShownAttr, true)
	case "OG1g5U", "ukw5TP":
		z.setFlag(p, zfeInnkeeperMug, true)
	case "FoOT6Z":
		z.setFlag(p, zfeInnkeeperPort, true)
	case "aItbm4":
		z.setFlag(p, zfeMakeBowAttr, true)
	case "5liwsa":
		z.setFlag(p, zfePortraitShown, true)
	case "luhaXl": // quest start
		z.setFlag(p, zfeDeclinedAttr, false)
		if z.quest.GetStage(p) < zfeStageStarted {
			z.quest.SetStage(p, zfeStageStarted)
			giveReward(p, zfeCookedChompy, 3)
			giveReward(p, zfeSuperRestore3, 2)
		}
	case "uZirGH":
		giveIfMissing(zfeGateKey)
		if z.quest.GetStage(p) < zfeStageKey {
			z.quest.SetStage(p, zfeStageKey)
		}
	case "_QKSlE":
		giveIfMissing(zfeStrangePotion)
	case "VDahRD":
		giveIfMissing(zfeStrangePotion)
		zfeTakeAll(p, zfeTankard)
		zfeTakeAll(p, zfeNecroBook)
		zfeTakeAll(p, zfeHamBook)
		zfeTakeAll(p, zfeSignedPortrait)
		if z.quest.GetStage(p) < zfeStageSithik {
			z.quest.SetStage(p, zfeStageSithik)
		}
	case "ZOOxFx":
		z.setProgress(p, 5)
	case "rOCE25":
		if p81Has(p, zfePortraitGood, 1) {
			p81Delete(p, zfePortraitGood, 1)
			p81Give(p, zfeSignedPortrait, 1)
		}
		z.setFlag(p, zfeInnkeeperSigned, true)
	case "JNza8B":
		if !p81Has(p, zfePortraitGood, 1) && !p81Has(p, zfePortraitBad, 1) &&
			!p81Has(p, zfeSignedPortrait, 1) {
			p81Give(p, zfePortraitBad, 1)
		}
	case "YBgMW7":
		if !p81Has(p, zfePortraitGood, 1) && !p81Has(p, zfePortraitBad, 1) &&
			!p81Has(p, zfeSignedPortrait, 1) {
			p81Give(p, zfePortraitGood, 1)
		}
	case "lKO3pR": // the sketch roll
		if p81Has(p, zfePapyrus, 1) {
			p81Delete(p, zfePapyrus, 1)
		}
		if !p81Has(p, zfePortraitGood, 1) && !p81Has(p, zfePortraitBad, 1) &&
			!p81Has(p, zfeSignedPortrait, 1) {
			if p81RandInt(2) == 0 {
				p81Give(p, zfePortraitGood, 1)
			} else {
				p81Give(p, zfePortraitBad, 1)
			}
		}
		p.SendMessage("You get a portrait of Sithik.")
	case "3b2CAk", "-7JGGv", "yHgbza":
		giveIfMissing(zfePapyrus)
		giveIfMissing(zfeCharcoal)
	case "-5TCGA":
		giveIfMissing(zfePortraitBook)
	case "UZ09e5":
		giveIfMissing(zfeHamBook)
	case "3joCI-":
		giveIfMissing(zfeNecroBook)
	case "VIcEvT":
		giveIfMissing(zfeTornPage)
	case "6ce-Aa", "j2cFmu":
		giveIfMissing(zfeTankard)
	case "f6No5O", "DdQesI":
		giveIfMissing(zfeKnife)
		giveIfMissing(zfeRottenFood)
	case "pGrhyb":
		giveIfMissing(zfeBlackPrism)
	case "Yzp9st":
		giveIfMissing(zfeArtefact)
	case "JRpLrN":
		if !z.flag(p, zfeSoldBalmAttr) {
			z.consumeBalm(p)
			p81Give(p, zfeCoins, 650)
			z.setFlag(p, zfeSoldBalmAttr, true)
		}
	}
}

func (z *zogreFleshEaters) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	if event.Kind == "message" {
		z.handleMessageStep(p, event.StepID)
		return
	}
	switch event.StepID {
	case "izwjnR":
		if z.quest.GetStage(p) < zfeStageBarric {
			z.quest.SetStage(p, zfeStageBarric)
		}
		z.crushBarricade()
		event.Handled = true
	case "yn-UXu":
		if z.quest.GetStage(p) >= zfeStageKilled && p81Has(p, zfeArtefact, 1) {
			p81Delete(p, zfeArtefact, 1)
			z.quest.Complete(p, CompleteOptions{})
			event.Handled = true
			event.End = true
		}
	case "1NqRbI":
		z.spawnSlashBash(p)
		event.Handled = true
	case "VHXgZ8":
		z.spawnBrentleZombie(p)
		event.Handled = true
	}
}

// ---- items ----

func (z *zogreFleshEaters) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	option := strings.ToLower(event.Option)
	variant := ""
	switch option {
	case "read":
		switch event.ItemID {
		case zfeTornPage:
			variant = "entering-jiggig-read-torn-page"
		case zfeNecroBook:
			variant = "investigating-b-vahn-read-necromancy-book"
		case zfePortraitBook:
			variant = "investigating-b-vahn-read-the-book-of-portraiture"
		case zfeHamBook:
			variant = "investigating-b-vahn-read-book-of-h-a-m"
		}
	case "look-at":
		switch event.ItemID {
		case zfeBlackPrism:
			variant = "entering-jiggig-look-at-black-prism"
		case zfeTankard:
			variant = "entering-jiggig-look-at-dragon-inn-tankard"
		case zfeSignedPortrait:
			variant = "investigating-b-vahn-look-at-signed-portrait"
		}
	case "open":
		if event.ItemID == zfeBackpack {
			p81Delete(p, zfeBackpack, 1)
			z.rt.startTranscript(p, zfeGrishNPC, zfePage,
				"entering-jiggig-open-ruined-backpack", nil)
			event.Handled = true
			return
		}
	}
	if variant == "" {
		return
	}
	z.rt.startTranscript(p, zfeGrishNPC, zfePage, variant, nil)
	event.Handled = true
}

func (z *zogreFleshEaters) itemOnNpcChoice(npcID, itemID int, p *game.Player) (string, string) {
	switch {
	case npcID == zfeZavisticNPC:
		if z.quest.GetStage(p) < zfeStageStarted {
			return "", ""
		}
		switch itemID {
		case zfeBlackPrism:
			return zfePage, "investigating-b-vahn-use-the-black-prism-on-zavistic-rarve-after-he-has-already-it"
		case zfeTornPage:
			return zfePage, "investigating-b-vahn-use-the-torn-page-on-zavistic-rarve"
		case zfePortraitBad:
			return zfePage, "investigating-b-vahn-using-the-bad-portrait-on-zavistic-rarve"
		case zfePortraitGood:
			return zfePage, "investigating-b-vahn-using-the-good-portrait-on-zavistic-rarve"
		case zfeSignedPortrait, zfeNecroBook, zfeHamBook, zfeTankard:
			return zfePage, zfeEvidenceVariant
		}
	case zfeSithikNPCs[npcID]:
		if z.quest.GetStage(p) < zfeStageStarted {
			return "", ""
		}
		variants := map[int]string{
			zfePapyrus:        "investigating-b-vahn-use-papyrus-on-sithik-ints",
			zfeBlackPrism:     "investigating-b-vahn-use-black-prism-on-sithik-ints",
			zfeTornPage:       "investigating-b-vahn-use-torn-page-on-sithik-ints",
			zfeTankard:        "investigating-b-vahn-use-dragon-inn-tankard-on-sithik-ints",
			zfeHamBook:        "investigating-b-vahn-using-the-book-of-h-a-m-on-sithik-ints",
			zfeNecroBook:      "investigating-b-vahn-use-necromancy-book-on-sithik-ints",
			zfePortraitBook:   "investigating-b-vahn-use-book-of-portraiture-on-sithik-ints",
			zfePortraitBad:    "investigating-b-vahn-using-the-bad-portrait-on-sithik-ints",
			zfePortraitGood:   "investigating-b-vahn-using-the-good-portrait-on-sithik-ints",
			zfeSignedPortrait: "investigating-b-vahn-using-the-signed-portrait-on-sithik-ints",
			zfeStrangePotion:  "investigating-b-vahn-using-strange-potion-on-sithik-ints",
		}
		if variant, ok := variants[itemID]; ok {
			return zfePage, variant
		}
	case npcID == zfeBartenderNPC:
		switch itemID {
		case zfeTankard:
			if z.flag(p, zfeTankardShownAttr) {
				return zfePage, "investigating-b-vahn-using-the-dragon-inn-tankard-on-the-dragon-inn-bartender-using-the-dragon-inn-tankard-on-the-dragon-inn-bartender-again"
			}
			return zfePage, "investigating-b-vahn-using-the-dragon-inn-tankard-on-the-dragon-inn-bartender"
		case zfeTornPage:
			return zfePage, "investigating-b-vahn-using-the-torn-page-on-the-dragon-inn-bartender"
		case zfeBlackPrism:
			return zfePage, "investigating-b-vahn-using-the-black-prism-on-the-dragon-inn-bartender"
		case zfePortraitBad:
			return zfePage, "investigating-b-vahn-using-the-bad-portrait-on-the-dragon-inn-bartender"
		case zfePortraitGood:
			return zfePage, "investigating-b-vahn-using-the-good-portrait-on-the-dragon-inn-bartender"
		}
	case npcID == zfeIrwinNPC:
		switch itemID {
		case zfeTornPage:
			return "Irwin Feaselbaum", "using-the-torn-page-on-him"
		case zfeNecroBook:
			return "Irwin Feaselbaum", "using-the-necromancy-book-on-him"
		}
	case zfeJohanhusNPCs[npcID]:
		if itemID == zfeHamBook {
			return zfePage, "investigating-b-vahn-using-the-book-of-h-a-m-on-johanhus-ulsbrecht"
		}
	case npcID == zfeUglugNPC:
		for _, balm := range zfeBalmItems {
			if itemID == balm {
				if z.flag(p, zfeSoldBalmAttr) {
					return "Uglug Nar", "after-zogre-flesh-eaters"
				}
				return zfePage, "defeating-the-zogres-use-relicym-s-balm-on-uglug-nar"
			}
		}
	case npcID == zfeGrishNPC && itemID == zfeArtefact:
		if z.quest.GetStage(p) >= zfeStageKilled {
			return zfePage, "defeating-the-zogres-talking-to-grish-after-killing-slash-bash"
		}
	}
	return "", ""
}

func (z *zogreFleshEaters) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil {
		return
	}
	page, variant := z.itemOnNpcChoice(event.NpcID, event.ItemID, p)
	if variant == "" {
		return
	}
	event.Handled = true
	if event.NpcID == zfeZavisticNPC && variant == zfeEvidenceVariant {
		z.rt.startTranscriptSelect(p, event.NpcID, page, variant, event.Target,
			z.zavisticEvidenceSelect(p))
		return
	}
	z.rt.startTranscript(p, event.NpcID, page, variant, event.Target)
}

func (z *zogreFleshEaters) pourPotion(p *game.Player) {
	if z.quest.GetStage(p) < zfeStageSithik || !p81Has(p, zfeStrangePotion, 1) {
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if z.flag(p, zfePotionUsedAttr) {
		p.SendMessage("You have already poured the potion into the tea.")
		return
	}
	p81Delete(p, zfeStrangePotion, 1)
	if !p81Has(p, zfeSampleBottle, 1) {
		p81Give(p, zfeSampleBottle, 1)
	}
	z.setFlag(p, zfePotionUsedAttr, true)
	if z.quest.GetStage(p) < zfeStagePotion {
		z.quest.SetStage(p, zfeStagePotion)
	}
	z.rt.startTranscript(p, zfeSithikNPC, zfePage,
		"investigating-b-vahn-using-strange-potion-on-cup-of-tea", nil)
}

func (z *zogreFleshEaters) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if zfeCoffinObjs[event.ObjectID] && event.ItemID == zfeKnife {
		event.Handled = true
		if z.progress(p) != 1 {
			p.SendMessage("Nothing interesting happens.")
			return
		}
		z.setProgress(p, 2)
		z.rt.startTranscript(p, zfeGrishNPC, zfePage,
			"entering-jiggig-use-knife-on-ogre-coffin", nil)
		return
	}
	if zfeBedObjs[event.ObjectID] && event.ItemID == zfePapyrus {
		event.Handled = true
		z.rt.startTranscript(p, zfeSithikNPC, zfePage,
			"investigating-b-vahn-use-papyrus-on-sithik-ints", nil)
		return
	}
	if event.ObjectID == zfeTeaObjectID && event.ItemID == zfeStrangePotion {
		event.Handled = true
		z.pourPotion(p)
	}
}

func (z *zogreFleshEaters) handleItemOnGroundItem(event *plugins.PluginItemOnGroundItemEvent) {
	if event.InventoryItemID != zfeStrangePotion || event.GroundItemID != zfeCupOfTea {
		return
	}
	event.Handled = true
	z.pourPotion(event.Player)
}

// ---- Jiggig access ----

func (z *zogreFleshEaters) crushBarricade() {
	if z.barricadeCrush {
		return
	}
	z.barricadeCrush = true
	manager := z.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, tile := range zfeBarricade {
		loc := game.Location{X: tile.x, Y: tile.y, Z: 0}
		crushedID := zfeCrushedID
		if tile.x == 2458 {
			crushedID = zfeCrushedID2
		}
		manager.Register(game.NewGameObject(crushedID, loc, 10, tile.face, nil), true)
		if original := manager.Get(tile.id, loc); original != nil {
			manager.Deregister(original, true)
		}
	}
}

func (z *zogreFleshEaters) freeTileNear(x, y, zLevel int, p *game.Player) (game.Location, bool) {
	for _, dy := range []int{0, 1, -1, 2, -2, 3, -3} {
		tile := game.Location{X: x, Y: y + dy, Z: zLevel}
		if z.rt.clipping == nil || z.rt.clipping(tile.X, tile.Y, tile.Z)&game.BlockedMask == 0 {
			return tile, true
		}
	}
	return game.Location{}, false
}

func (z *zogreFleshEaters) climbOverBarricade(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.Location.Z != 0 {
		return
	}
	targetX := 2453
	if p.Location().X < event.Location.X {
		targetX = 2459
	}
	if target, ok := z.freeTileNear(targetX, p.Location().Y, 0, p); ok {
		p81Move(p, target)
	}
}

func (z *zogreFleshEaters) useJiggigStairs(event *plugins.ObjectInteractionEvent) bool {
	for _, stair := range zfeStairs {
		if stair.id == event.ObjectID && stair.x == event.Location.X &&
			stair.y == event.Location.Y && stair.z == event.Location.Z {
			event.Handled = true
			destination := stair.to
			name := "ladders:climbDown"
			if stair.up {
				name = "ladders:climbUp"
			}
			z.api.EmitCustomEvent(name, &ladders.ClimbEvent{
				Player: event.Player, Destination: &destination,
			})
			return true
		}
	}
	return false
}

func (z *zogreFleshEaters) openOgreStoneDoor(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	p.SetAttribute(zfeDoorLeavingAttr, p.Location().Y < event.Location.Y)
	z.rt.startTranscript(p, zfeGrishNPC, zfePage,
		"defeating-the-zogres-open-ogre-stone-door", nil)
	p.SetAttribute(zfeDoorLeavingAttr, false)
	if !p81Has(p, zfeGateKey, 1) || z.quest.GetStage(p) < zfeStageKey {
		return
	}
	manager := z.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, leaf := range zfeDoorLeaves {
		if leaf.y != event.Location.Y {
			continue
		}
		loc := game.Location{X: leaf.x, Y: leaf.y, Z: event.Location.Z}
		if door := manager.Get(leaf.id, loc); door != nil {
			manager.Deregister(door, true)
		}
	}
}

// ---- Zavistic evidence rewrite ----

func (z *zogreFleshEaters) holdsAllEvidence(p *game.Player) bool {
	return p81Has(p, zfeNecroBook, 1) && p81Has(p, zfeHamBook, 1) &&
		p81Has(p, zfeTankard, 1) && p81Has(p, zfeSignedPortrait, 1)
}

func zfeRewriteEvidenceOption(steps []definition.DialogueStep, all bool) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.ID == "uE6dyG" {
			if !all {
				out = append(out, step.Steps...)
			}
			continue
		}
		if step.ID == "oBTnmc" {
			if all {
				out = append(out, step.Steps...)
			}
			continue
		}
		if step.Type == "condition" && len(out) > 0 && out[len(out)-1].Type == "condition" {
			out = append(out, definition.DialogueStep{Type: "action", ID: "zogre:evidence-separator"})
		}
		out = append(out, step)
	}
	return out
}

func (z *zogreFleshEaters) zavisticEvidenceSelect(p *game.Player) func([]definition.DialogueStep) []definition.DialogueStep {
	all := z.holdsAllEvidence(p)
	var rewrite func([]definition.DialogueStep) []definition.DialogueStep
	rewrite = func(steps []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, 0, len(steps))
		for _, step := range steps {
			copyStep := step
			if len(copyStep.Options) > 0 {
				options := make([]definition.DialogueOptionStep, len(copyStep.Options))
				for i, option := range copyStep.Options {
					options[i] = option
					if option.ID == "wsqayT" {
						options[i].Steps = zfeRewriteEvidenceOption(option.Steps, all)
					} else {
						options[i].Steps = rewrite(option.Steps)
					}
				}
				copyStep.Options = options
			} else if len(copyStep.Steps) > 0 {
				copyStep.Steps = rewrite(copyStep.Steps)
			}
			out = append(out, copyStep)
		}
		return out
	}
	return rewrite
}

func (z *zogreFleshEaters) talkToZavistic(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := z.quest.GetStage(p)
	if stage < zfeStageStarted || stage >= zfeStageSithik || z.progress(p) < 4 {
		return false
	}
	event.Handled = true
	z.rt.startTranscriptSelect(p, event.NpcID, zfePage, zfeEvidenceVariant,
		event.NPC, z.zavisticEvidenceSelect(p))
	return true
}

// ---- objects ----

func (z *zogreFleshEaters) searchDrawersOrCupboard(event *plugins.ObjectInteractionEvent, variant string) {
	p := event.Player
	event.Handled = true
	if z.quest.GetStage(p) >= zfeStageSithik {
		z.rt.startTranscript(p, zfeSithikNPC, zfePage,
			"investigating-b-vahn-searching-the-drawers-wardrobe-or-cupboard-after-convincing-zavistic-rarve", nil)
		return
	}
	z.rt.startTranscript(p, zfeSithikNPC, zfePage, variant, nil)
}

func (z *zogreFleshEaters) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	op := p81OptionOf(event)
	if event.ObjectID == zfeCrushedID || event.ObjectID == zfeCrushedID2 {
		if op != "climb-over" {
			return
		}
		event.Handled = true
		z.climbOverBarricade(event)
		return
	}
	if z.useJiggigStairs(event) {
		return
	}
	switch event.ObjectID {
	case zfeBrokenLecternObj:
		if op != "search" {
			return
		}
		event.Handled = true
		if z.progress(p) >= 4 || z.quest.GetStage(p) >= zfeStageSithik {
			p.SendMessage("You search the lectern, but find nothing.")
			return
		}
		if p81Has(p, zfeTornPage, 1) {
			p.SendMessage("You find nothing here this time.")
			return
		}
		z.rt.startTranscript(p, zfeGrishNPC, zfePage,
			"entering-jiggig-search-broken-lecturn", nil)
	case zfeSkeletonObj:
		if op != "search" {
			return
		}
		event.Handled = true
		if p81Attr(p, zfeSkeletonAttr) >= 2 {
			if z.quest.GetStage(p) >= zfeStageSithik ||
				p81Has(p, zfeBackpack, 1) || p81Has(p, zfeTankard, 1) {
				p.SendMessage("You find nothing on the corpse.")
				return
			}
			p81Give(p, zfeBackpack, 1)
			p.SendMessage("You find a backpack on the corpse.")
			return
		}
		if z.zombieByPlayer[p] != nil {
			p.SendMessage("You're in mortal danger, you don't have time to search!")
			return
		}
		p.SetAttribute(zfeSkeletonAttr, 1)
		z.syncAuxiliary(p)
		z.rt.startTranscript(p, zfeGrishNPC, zfePage,
			"entering-jiggig-search-skeleton", nil)
	case zfeDrawersObj:
		if op == "search" {
			z.searchDrawersOrCupboard(event, "investigating-b-vahn-search-drawers")
		}
	case zfeCupboardObj:
		if op == "search" {
			z.searchDrawersOrCupboard(event, "investigating-b-vahn-search-cupboard")
		}
	case zfeWardrobeObj:
		if op == "search" {
			z.searchDrawersOrCupboard(event, "investigating-b-vahn-search-wardrobe")
		}
	case zfeBellObj:
		if op != "ring" {
			return
		}
		event.Handled = true
		z.rt.startTranscript(p, zfeZavisticNPC, zfePage,
			"investigating-b-vahn-ringing-the-bell-outside-the-wizards-guild", nil)
	case zfeStandObj:
		if op != "search" {
			return
		}
		event.Handled = true
		if z.slashBashByPlay[p] != nil {
			p.SendMessage("You're in mortal danger, you don't have time to search!")
			return
		}
		stage := z.quest.GetStage(p)
		switch {
		case stage >= zfeStageKilled:
			if !p81Has(p, zfeArtefact, 1) {
				z.rt.startTranscript(p, zfeGrishNPC, zfePage,
					"defeating-the-zogres-search-stand-search-the-stand-again", nil)
			} else {
				p.SendMessage("You find nothing in particular.")
			}
		case stage >= zfeStageKey:
			z.rt.startTranscript(p, zfeGrishNPC, zfePage,
				"defeating-the-zogres-search-stand", nil)
		default:
			p.SendMessage("You find nothing in particular.")
		}
	default:
		if zfeCoffinObjs[event.ObjectID] {
			if op != "search" {
				return
			}
			event.Handled = true
			switch state := z.progress(p); {
			case state >= 3:
				if p81Has(p, zfeBlackPrism, 1) {
					p.SendMessage("You find nothing inside this time.")
					return
				}
				z.rt.startTranscript(p, zfeGrishNPC, zfePage,
					"entering-jiggig-search-the-ogre-coffin-after-it-is-opened", nil)
			case state == 2:
				z.rt.startTranscript(p, zfeGrishNPC, zfePage,
					"entering-jiggig-search-ogre-coffin-after-unlocking-it", nil)
			default:
				z.setProgress(p, 1)
				z.rt.startTranscript(p, zfeGrishNPC, zfePage,
					"entering-jiggig-search-ogre-coffin", nil)
			}
			return
		}
		if zfeTombDoorObjs[event.ObjectID] {
			if op != "open" {
				return
			}
			event.Handled = true
			z.openOgreStoneDoor(event)
			return
		}
		if zfeBedObjs[event.ObjectID] {
			if op != "talk-to" {
				return
			}
			event.Handled = true
			if variant := z.sithikVariant(p); variant != "" {
				z.rt.startTranscript(p, zfeSithikNPC, zfePage, variant, nil)
			} else if z.quest.GetStage(p) >= zfeStageComplete {
				z.rt.startTranscript(p, zfeSithikNPC, "Sithik Ints",
					"standard-dialogue-after-completion-of-zogre-flesh-eaters", nil)
			} else {
				z.rt.startTranscript(p, zfeSithikNPC, "Sithik Ints",
					"standard-dialogue-before-starting-zogre-flesh-eaters", nil)
			}
		}
	}
}

// ---- spawns, journal, reward ----

func (z *zogreFleshEaters) spawnSlashBash(p *game.Player) {
	if z.slashBashByPlay[p] != nil {
		return
	}
	if npc := p81SpawnOwner(z.api, zfeSlashBashNPC,
		game.Location{X: 2477, Y: 9444, Z: 0}, p); npc != nil {
		z.slashBashByPlay[p] = npc
	}
}

func (z *zogreFleshEaters) spawnBrentleZombie(p *game.Player) {
	if z.zombieByPlayer[p] != nil {
		return
	}
	if npc := p81SpawnOwner(z.api, zfeZombieNPC,
		game.Location{X: 2442, Y: 9458, Z: 2}, p); npc != nil {
		z.zombieByPlayer[p] = npc
	}
}

func (z *zogreFleshEaters) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	if event.NpcID == zfeSlashBashNPC {
		delete(z.slashBashByPlay, p)
		if z.quest.GetStage(p) < zfeStageKilled {
			z.quest.SetStage(p, zfeStageKilled)
		}
		if !p81Has(p, zfeArtefact, 1) {
			p81Give(p, zfeArtefact, 1)
		}
		return
	}
	if event.NpcID == zfeZombieNPC && event.NPC != nil &&
		event.NPC == z.zombieByPlayer[p] {
		delete(z.zombieByPlayer, p)
		p.SetAttribute(zfeSkeletonAttr, 2)
		z.syncAuxiliary(p)
	}
}

func (z *zogreFleshEaters) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= zfeStageComplete:
		return []string{
			"<str>Grish asked me to find out why the Zogres had appeared at</str>",
			"<str>Jiggig. I found that the wizard Sithik Ints was responsible,</str>",
			"<str>but the necromantic spell could not be removed.</str>",
			"<str>I recovered the ogre artefacts so Grish can move the</str>",
			"<str>ceremonial grounds.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= zfeStageKilled:
		if p81Has(p, zfeArtefact, 1) {
			return []string{
				"<str>I defeated Slash Bash.</str>",
				"I have the <col=800000>ogre artefact</col>; I should take it to Grish.",
			}
		}
		return []string{
			"<str>I defeated Slash Bash.</str>",
			"I lost the artefact; searching the <col=800000>stand</col> may find another.",
		}
	case stage >= zfeStageKey:
		return []string{
			"<str>Sithik admitted the spell is permanent.</str>",
			"Grish gave me the <col=800000>ogre gate key</col>.",
			"I should search the tomb for the <col=800000>ogre artefacts</col>.",
		}
	case stage >= zfeStagePerm:
		return []string{
			"<str>Sithik told me the curse cannot be removed.</str>",
			"I should tell <col=800000>Grish</col> what I have learned.",
		}
	case stage >= zfeStagePotion:
		return []string{
			"<str>I poured Zavistic's potion into Sithik's tea.</str>",
			"I should check on <col=800000>Sithik</col> and see what happened.",
		}
	case stage >= zfeStageSithik:
		if p81Has(p, zfeStrangePotion, 1) {
			return []string{
				"<str>Zavistic gave me a strange potion for Sithik.</str>",
				"I should pour it into <col=800000>Sithik's cup of tea</col>.",
			}
		}
		return []string{
			"<str>Zavistic gave me a strange potion, but I lost it.</str>",
			"I should ask <col=800000>Zavistic Rarve</col> for another.",
		}
	case stage >= zfeStageBarric:
		lines := []string{
			"<str>An ogre guard smashed the barricade for me.</str>",
			"I should explore the tomb under Jiggig:",
		}
		switch search := z.progress(p); {
		case search >= 4:
			lines = append(lines, "I have shown the <col=800000>prism</col> and the <col=800000>torn page</col> to the wizards.")
		case search >= 3:
			lines = append(lines, "I recovered a <col=800000>black prism</col> and a <col=800000>torn page</col> from the tomb.")
		case search >= 1:
			lines = append(lines, "I have searched the coffin; the lock looks like it could be forced.")
		default:
			lines = append(lines, "Search the <col=800000>lectern</col> and the <col=800000>skeleton</col> for clues.")
		}
		return lines
	case stage >= zfeStageStarted:
		return []string{
			"Grish asked me to learn why the <col=800000>Zogres</col> have",
			"appeared at <col=800000>Jiggig</col> and to deal with them.",
			"I need to get past the <col=800000>ogre guard</col>.",
		}
	}
	lines := []string{
		"I can start this quest by speaking to <col=800000>Grish</col>",
		"at <col=800000>Jiggig</col>, south of Castle Wars.",
		"",
		"To start this quest I must complete:",
	}
	if k132aQuestStage(z.rt, p, "jungle_potion") >= 12 {
		lines = append(lines, "<str>Jungle Potion</str>")
	} else {
		lines = append(lines, "Jungle Potion")
	}
	if k132aQuestStage(z.rt, p, "big_chompy_bird_hunting") >= 65 {
		lines = append(lines, "<str>Big Chompy Bird Hunting</str>")
	} else {
		lines = append(lines, "Big Chompy Bird Hunting")
	}
	lines = append(lines, "", "It would help if I had 30 Ranged, 30 Fletching, 4 Smithing and 8 Herblore.")
	return lines
}

func (z *zogreFleshEaters) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p81Give(p, zfeOurgBones, 2)
	p81Give(p, zfeZogreBones, 2)
	p.Skills().AddExperiences(game.SkillFletching, 2000)
	p.Skills().AddExperiences(game.SkillRanged, 2000)
	p.Skills().AddExperiences(game.SkillHerblore, 2000)
}

func (z *zogreFleshEaters) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	z.syncAuxiliary(p)
	delete(z.slashBashByPlay, p)
	delete(z.zombieByPlayer, p)
	if z.quest.GetStage(p) >= zfeStageBarric {
		z.crushBarricade()
	}
	z.rt.refreshQuestList(p, false)
}

func registerZogreFleshEaters(rt *runtime, api *plugins.Api) *zogreFleshEaters {
	z := &zogreFleshEaters{
		rt: rt, api: api,
		slashBashByPlay: map[*game.Player]*game.NPC{},
		zombieByPlayer:  map[*game.Player]*game.NPC{},
	}
	for _, attribute := range zfePersisted {
		api.PersistAttribute(attribute)
	}
	api.PersistAttribute(zfeTankardShownAttr, false)
	api.PersistAttribute(zfeInnkeeperMug, false)
	api.PersistAttribute(zfeInnkeeperPort, false)
	api.PersistAttribute(zfeMakeBowAttr, false)

	z.quest = rt.registerQuest(api, QuestDef{
		Key:             "zogre_flesh_eaters",
		Name:            zfePage,
		VarbitID:        zfeVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(zfeStageStarted),
		CompletionValue: intPtr(zfeStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillFletching, Amount: 2000, Label: "Fletching"},
			{SkillID: game.SkillRanged, Amount: 2000, Label: "Ranged"},
			{SkillID: game.SkillHerblore, Amount: 2000, Label: "Herblore"},
		},
		RewardItemID:    intPtr(zfeOurgBones),
		RewardItemLabel: "3 Ourg bones and 2 Zogre bones",
		OtherRewards: []string{
			"Ability to make Relicym's balm",
			"Ability to fletch comp ogre bows and brutal arrows",
			"Uglug Nar's shop",
		},
		BuildJournal: z.buildJournal,
		OnReward:     z.grantReward,
	})

	api.OnNpcDialogueVariant(z.selectVariant)
	api.OnNpcInteraction("Zavistic Rarve", map[string]plugins.NpcInteractionHandler{
		"Talk-to": z.talkToZavistic,
	})
	api.OnNpcDialogueCondition(z.answerCondition)
	api.OnCustomEvent("player:bootstrap-complete", z.handleBootstrap)
	api.OnCustomEvent("npc-dialogue:choice", z.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", z.handleCondition)
	api.OnCustomEvent("npc-dialogue:action", z.handleAction)
	api.OnItemAction(z.handleItemAction)
	api.OnItemOnNpc(z.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(z.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnGroundItem(z.handleItemOnGroundItem, nil)
	api.OnObjectInteraction(z.handleObjectInteraction)
	api.OnNpcDeath(z.handleNpcDeath)
	api.OnPlayerLogin(z.handleLogin)
	return z
}
