package quests

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Feud (members), ported from TheFeud.Quest.js
// (2,007 lines).
//
// The words come from the "The Feud" transcript page
// (plus the "Bandit (Pollnivneach)", "Drunken Ali",
// "Menaphite Thug", "Ali the Kebab seller" and "Ali the
// Snake Charmer" pages the dump splits it across); this
// supplies the variant selector per NPC/stage, the
// prose-condition answers, every item hand-in, the
// gang-receipt and pickpocket progression, the
// mayor's-house safe, the snake charm, the camel trough,
// the Tough Guy/Bandit champion fights and the completion
// reward.
//
// Stages (varbit 334 "feud_var", varp 435 bits 0-5; the
// client's varbit value differs for some stages, see
// feudVarByStage): 1 asked by Ali Morrisane, 2 learnt of
// the feud, 3 bought-camels agreed, 4 receipts handed
// over, 5 joined the Menaphites, 6 first pocket failed,
// 7 urchin distracted, 8 second pocket done, 9 got the
// oak blackjack, 10 villager knocked out, 11 third pocket
// done, 12 second job: the safe, 13 hid behind the
// cactus, 14 in the mayor's house, 15 have the jewels,
// 16 looking for the traitor, 17 told Ali the Operator,
// 18 the Hag wants a snake, 19 gave the Hag the snake,
// 20 gave the Hag the dung, got poison, 22 poisoned
// Traitorous Ali's drink, 23 reported to Ali the
// Operator, 24 defeat the Tough Guy, 25 defeat the
// Bandit champion, 26 spoke to Ali the Mayor, 27 report
// back to Ali Morrisane, 28 complete. Sibling varbits
// mirrored where the cache reads them: 315 talk-gangs,
// 316 comp-gangs, 318 drink (beers), 320 mayorsdoor, 321
// drink-found, 335/336 boss visibility, 338 bandit boss
// visibility, 340 npc-multi, 342 found-traitor, 343
// talk-villager, 14604 mayor multivar.
//
// Rewards: 1 Quest point, 15,000 Thieving XP, 500 coins
// (499 in onReward plus the scroll's reward coin), an oak
// blackjack, a desert disguise, a willow blackjack (Tough
// Guy/champion drop) and an adamant scimitar (champion
// drop).
//
// Gaps (upstream's own, kept): the safe dial, the red hot
// sauce on the trough, the bucket on the dung, a
// successful pickpocket/knock-out and the money pot play
// short messages instead of invented dialogue; the safe
// is a two-page chatbox dial requiring 1,1,2,3,5,8. The
// shared Doors plugin opens the mayor's house door; this
// refuses it before the stake-out and without the keys,
// then lets the shared plugin perform the open. The
// journal's three ordered objectives are derived from the
// canonical stage; quest-only leftovers are destroyed on
// completion or on the next login of a completed save.
// Damage/stun and the "thug attacks you" directions are
// applied (2 damage + stun on a failed pocket); the
// shared gang NPCs are not made aggressive, so the
// summoned Tough Guy / champion are the fights. The
// urchin's distracted villager is any villager near you;
// the lured/knocked-out state is per player, not per NPC.
// Beneath Cursed Sands' completion changes the Menaphite
// Leader's lore branch, answered through the registered
// quest table (unported = not complete, fail-closed).

const (
	feudPage      = "The Feud"
	feudStartHook = "quest:the-feud:start"

	feudVarp            = 435
	feudVarbit          = 334
	feudVarbitTalkGangs = 315
	feudVarbitCompGangs = 316
	feudVarbitDrink     = 318
	feudVarbitMayorDoor = 320
	feudVarbitDrinkFnd  = 321
	feudVarbitBossVis   = 335
	feudVarbitBossVis2  = 336
	feudVarbitBanditVis = 338
	feudVarbitNpcMulti  = 340
	feudVarbitFoundTr   = 342
	feudVarbitTalkVill  = 343
	feudVarbitMayorMV   = 14604

	feudStageStarted     = 1
	feudStageDrunk       = 2
	feudStageGangs       = 3
	feudStageReceipts    = 4
	feudStageJoined      = 5
	feudStagePocketOne   = 6
	feudStageDistracted  = 7
	feudStagePocketTwo   = 8
	feudStageBlackjack   = 9
	feudStageKnockedOut  = 10
	feudStagePocketThree = 11
	feudStageSafeJob     = 12
	feudStageStakedOut   = 13
	feudStageInside      = 14
	feudStageJewels      = 15
	feudStageTraitor     = 16
	feudStageTraitorTold = 17
	feudStagePoisonPlan  = 18
	feudStageSnakeGiven  = 19
	feudStagePoisonMade  = 20
	feudStagePoisoned    = 22
	feudStageReported    = 23
	feudStageToughGuy    = 24
	feudStageChampion    = 25
	feudStageMayor       = 26
	feudStageFinal       = 27
	feudStageComplete    = 28

	feudAliMorrisaneNPC = 3533
	feudDrunkenAliNPC   = 3534
	feudBarmanNPC       = 3535
	feudCamelManNPC     = 3538
	feudUrchinNPC       = 3539
	feudMayorNPC        = 3540
	feudHagNPC          = 3541
	feudSnakeCharmerNPC = 3542
	feudMenaphiteLead   = 3547
	feudOperatorNPC     = 3548
	feudToughGuyNPC     = 3551
	feudBanditLeaderNPC = 733
	feudBanditChampNPC  = 738
	feudCowardlyNPC     = 739
	feudMayorPostNPC    = 11879

	feudBeerItem       = 1917
	feudCoinsItem      = 995
	feudKeysItem       = 4589
	feudJewelsItem     = 4590
	feudHeadpieceItem  = 4591
	feudFakeBeardItem  = 4593
	feudKaridianItem   = 4595
	feudNoteFibItem    = 4597
	feudNoteNumsItem   = 4598
	feudOakBlackjack   = 4599
	feudWillowBlackj   = 4600
	feudAdamantScim    = 1331
	feudDungItem       = 4601
	feudReceiptItem    = 4603
	feudPoisonItem     = 4604
	feudSnakeCharmItem = 4605
	feudBasketItem     = 4606
	feudBasketFullItem = 4607
	feudSauceItem      = 4610
	feudDisguiseItem   = 4611
	feudBucketItem     = 1925

	feudMoneyPotObj  = 6230
	feudDoorLeftObj  = 6238
	feudDoorRightObj = 6240
	feudTableObj     = 6246
	feudDungObj      = 6257
	feudBedObj       = 6274
	feudDeskObj      = 6275
	feudLandscapeObj = 6276
	feudCactusObj    = 6277

	feudBeersAttr    = "quest.the_feud.beers"
	feudGangsAttr    = "quest.the_feud.gangs"
	feudReceiptsAttr = "quest.the_feud.receipts"
	feudFlagsAttr    = "quest.the_feud.flags"

	feudGangMenaphite    = 1
	feudGangBandit       = 2
	feudReceiptMenaphite = 1
	feudReceiptBandit    = 2

	feudFlagToughSpawned = 1 << 0
	feudFlagToughDead    = 1 << 1
	feudFlagChampSpawned = 1 << 2
	feudFlagChampDead    = 1 << 3
	feudFlagUrchinPaid   = 1 << 4
	feudFlagUrchinDenied = 1 << 5
	feudFlagSafeUnlocked = 1 << 6
	feudFlagDistracted   = 1 << 7
	feudFlagKnockedOut   = 1 << 8
	feudFlagHagAsked     = 1 << 9
)

// feudVarByStage is the feud_var value the client sees
// per saved stage, where it differs: the stages name the
// step just finished, feud_var the step to do next.
// Unlisted stages are sent as they are.
var feudVarByStage = map[int]int{
	feudStagePocketTwo:   9,
	feudStagePocketThree: 12,
	feudStageSafeJob:     13,
	feudStageStakedOut:   14,
	feudStageInside:      14,
	feudStageTraitorTold: 16,
	feudStagePoisonPlan:  17,
	feudStageSnakeGiven:  18,
	feudStagePoisonMade:  22,
	feudStagePoisoned:    23,
	feudStageReported:    24,
	feudStageToughGuy:    25,
	feudStageChampion:    26,
	feudStageMayor:       27,
}

var (
	feudMayorIDs     = map[int]bool{feudMayorNPC: true, feudMayorPostNPC: true}
	feudSnakeIDs     = map[int]bool{3544: true, 12084: true}
	feudThugIDs      = map[int]bool{3549: true, 3550: true}
	feudBanditIDs    = map[int]bool{734: true, 735: true, 736: true, 737: true}
	feudVillagerIDs  = map[int]bool{3552: true, 3553: true, 3554: true, 3555: true, 3556: true, 3557: true, 3558: true, 3559: true, 3560: true}
	feudTroughIDs    = map[int]bool{6255: true, 6256: true}
	feudDungTile     = game.Location{X: 3342, Y: 2959, Z: 0}
	feudSafeSequence = []int{1, 1, 2, 3, 5, 8}
	// Quest-only leftovers; they do not survive completion.
	feudLeftoverItems = []int{
		feudKeysItem, feudJewelsItem, feudReceiptItem,
		feudNoteFibItem, feudNoteNumsItem, feudDungItem,
		feudPoisonItem, feudSauceItem, feudBasketFullItem,
	}
)

type feudSafeDial struct {
	index int
	page  int
}

type theFeud struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	dungInstalled bool
	safeDials     map[*game.Player]*feudSafeDial
	snakeAttempts map[*game.Player]bool
	snakeTried    map[*game.Player]bool
}

func (f *theFeud) flags(p *game.Player) int { return p81Attr(p, feudFlagsAttr) }
func (f *theFeud) hasFlag(p *game.Player, flag int) bool {
	return f.flags(p)&flag != 0
}
func (f *theFeud) setFlag(p *game.Player, flag int) {
	p.SetAttribute(feudFlagsAttr, f.flags(p)|flag)
}
func (f *theFeud) clearFlag(p *game.Player, flag int) {
	p.SetAttribute(feudFlagsAttr, f.flags(p)&^flag)
}
func (f *theFeud) beers(p *game.Player) int    { return p81Attr(p, feudBeersAttr) }
func (f *theFeud) gangs(p *game.Player) int    { return p81Attr(p, feudGangsAttr) }
func (f *theFeud) receipts(p *game.Player) int { return p81Attr(p, feudReceiptsAttr) }
func (f *theFeud) stage(p *game.Player) int    { return f.quest.GetStage(p) }
func (f *theFeud) active(p *game.Player) bool {
	return f.quest.IsStarted(p) && !f.quest.IsComplete(p)
}

func feudRemoveAll(p *game.Player, itemID int) {
	if p == nil || p.Inventory() == nil {
		return
	}
	if amount := p.Inventory().GetAmount(itemID); amount > 0 {
		p.Inventory().DeleteNumber(itemID, amount)
	}
}

func (f *theFeud) clearQuestItems(p *game.Player) {
	for _, itemID := range feudLeftoverItems {
		feudRemoveAll(p, itemID)
	}
}

func feudEquippedID(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(slot).ID()
}

func (f *theFeud) wearingGloves(p *game.Player) bool {
	id := feudEquippedID(p, game.HandsSlot)
	return id > 0
}

func (f *theFeud) wearingDisguise(p *game.Player) bool {
	id := feudEquippedID(p, game.HeadSlot)
	return id == feudDisguiseItem || id == feudKaridianItem
}

func (f *theFeud) hasDesertDisguise(p *game.Player) bool {
	return p81Has(p, feudDisguiseItem, 1) ||
		feudEquippedID(p, game.HeadSlot) == feudDisguiseItem
}

func (f *theFeud) wearingOakBlackjack(p *game.Player) bool {
	return feudEquippedID(p, game.WeaponSlot) == feudOakBlackjack
}

func (f *theFeud) villagerNear(p *game.Player) bool {
	if f.rt.npcsFunc == nil || p == nil {
		return false
	}
	here := p.Location()
	for _, npc := range f.rt.npcsFunc() {
		if npc == nil || !feudVillagerIDs[npc.ID] {
			continue
		}
		at := npc.Location()
		if feudAbs(at.X-here.X) <= 12 && feudAbs(at.Y-here.Y) <= 12 {
			return true
		}
	}
	return false
}

func feudAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// talkGangsValue: cache feud_var_talk_gangs mapping
// (0 none, 2 menaphite, 3 bandit/both).
func (f *theFeud) talkGangsValue(p *game.Player) int {
	switch f.gangs(p) {
	case 0:
		return 0
	case feudGangMenaphite:
		return 2
	}
	return 3
}

func feudBoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// syncVarbits re-derives the sibling varbits the cache
// transforms read.
func (f *theFeud) syncVarbits(p *game.Player) {
	current := f.stage(p)
	fmpSendVarbit(p, feudVarbitDrink, min(3, f.beers(p)))
	fmpSendVarbit(p, feudVarbitTalkGangs, f.talkGangsValue(p))
	fmpSendVarbit(p, feudVarbitCompGangs,
		feudBoolInt(f.receipts(p) == feudReceiptMenaphite|feudReceiptBandit))
	fmpSendVarbit(p, feudVarbitMayorDoor, feudBoolInt(current >= feudStageInside))
	fmpSendVarbit(p, feudVarbitDrinkFnd, feudBoolInt(current >= feudStagePoisonPlan))
	fmpSendVarbit(p, feudVarbitFoundTr, feudBoolInt(current >= feudStageTraitorTold))
	talkVill := 0
	if current >= feudStageMayor {
		talkVill = 2
	} else if current >= feudStageChampion {
		talkVill = 1
	}
	fmpSendVarbit(p, feudVarbitTalkVill, talkVill)
	npcMulti := 0
	if current >= feudStageJoined {
		npcMulti = 2
	}
	fmpSendVarbit(p, feudVarbitNpcMulti, npcMulti)
	bossVis := feudBoolInt(current >= feudStageReported && current < feudStageChampion)
	fmpSendVarbit(p, feudVarbitBossVis, bossVis)
	fmpSendVarbit(p, feudVarbitBossVis2, bossVis)
	fmpSendVarbit(p, feudVarbitBanditVis, feudBoolInt(current >= feudStageChampion))
	fmpSendVarbit(p, feudVarbitMayorMV, feudBoolInt(f.quest.IsComplete(p)))
}

func (f *theFeud) talk(p *game.Player, variant string, npcID int) bool {
	if variant == "" {
		return false
	}
	return f.rt.startTranscript(p, npcID, feudPage, variant, nil)
}

// meetsStartRequirements: 30 Thieving (current and base);
// a transcript hook must not bypass it.
func (f *theFeud) meetsStartRequirements(p *game.Player) bool {
	return p.Skills().CurrentLevel(game.SkillThieving) >= 30 &&
		p.Skills().MaxLevel(game.SkillThieving) >= 30
}

func (f *theFeud) damageAndStun(p *game.Player) {
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(2, game.HitMaskRed)})
	}
	game.StunTicks(&p.Mobile, 8, false, true)
}

// ---- transcript variants per NPC and stage ----

// feudChoice is a selector answer: page "" is the quest
// page.
type feudChoice struct {
	page    string
	variant string
}

func (f *theFeud) selectAliMorrisane(p *game.Player) string {
	switch current := f.stage(p); {
	case current >= feudStageComplete:
		return ""
	case current == 0:
		return "getting-started"
	case current >= feudStageFinal:
		return "reporting-back-to-ali-morrisane-talking-to-ali-morrisane"
	}
	return "asking-the-locals-talking-to-ali-morrisane-before-any-other-progress"
}

func (f *theFeud) selectDrunkenAli(p *game.Player) string {
	switch f.beers(p) {
	case 1:
		return "asking-the-locals-talking-to-drunken-ali-after-the-first-beer"
	case 2:
		return "asking-the-locals-talking-to-drunken-ali-after-the-second-beer"
	default:
		if f.beers(p) >= 3 {
			return "asking-the-locals-talking-to-drunken-ali-after-the-third-beer"
		}
	}
	return "asking-the-locals-talking-to-drunken-ali-initial-dialogue"
}

func (f *theFeud) selectCamelMan(p *game.Player) string {
	switch current := f.stage(p); {
	case current >= feudStageComplete:
		return ""
	case current == feudStageFinal:
		return "reporting-back-to-ali-morrisane-talking-to-ali-the-camel-man"
	case current >= feudStageJoined:
		return "joining-a-gang-talking-to-ali-the-camel-man"
	case current == feudStageReceipts:
		return "now-we-have-camels-talking-to-ali-the-camel-man-again"
	}
	return "acquiring-some-camels-talking-to-ali-the-camel-man"
}

func (f *theFeud) selectUrchin(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageMayor:
		return "celebrating-your-victory-talking-to-a-street-urchin"
	case current == feudStagePocketTwo:
		if f.hasFlag(p, feudFlagUrchinDenied) {
			return "pickpocketing-part-three-talking-to-a-street-urchin-after-denying-them-the-money-earlier"
		}
		if !f.hasFlag(p, feudFlagUrchinPaid) {
			return "pickpocketing-part-three-talking-to-a-street-urchin-first-time-after-the-distraction"
		}
		return "pickpocketing-part-three-talking-to-a-street-urchin-after-failing-the-distraction-again"
	case current == feudStageDistracted:
		return "picking-another-pocket-talking-to-a-street-urchin"
	case current >= feudStageBlackjack:
		return "pickpocketing-part-three-talking-to-a-street-urchin-trying-the-distraction-again"
	}
	return "asking-the-locals-talking-to-a-street-urchin"
}

func (f *theFeud) selectMayor(p *game.Player) string {
	switch current := f.stage(p); {
	case current >= feudStageComplete:
		return "after-the-feud"
	case current >= feudStageFinal:
		return "reporting-back-to-ali-morrisane-talking-to-ali-the-mayor"
	case current >= feudStageMayor:
		return "finishing-up-talking-to-ali-the-mayor"
	case current >= feudStageChampion:
		return "celebrating-your-victory-talking-to-ali-the-mayor"
	case current == feudStageJewels:
		return "now-you-ve-stolen-the-jewels-talking-to-ali-the-mayor"
	case current >= feudStageJoined:
		return "joining-a-gang-talking-to-ali-the-mayor"
	}
	return "asking-the-locals-talking-to-ali-the-mayor"
}

func (f *theFeud) selectBarman(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageFinal:
		return "reporting-back-to-ali-morrisane-talking-to-ali-the-barman"
	case current >= feudStagePoisonPlan && current <= feudStagePoisoned:
		return "planning-a-murder-talking-to-ali-the-barman"
	}
	return ""
}

func (f *theFeud) selectOperator(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageComplete:
		return ""
	case current >= feudStageChampion:
		return "celebrating-your-victory-talking-to-ali-the-operator"
	case current >= feudStageReported:
		return "meeting-the-leader-talking-to-ali-the-operator"
	case current == feudStagePoisoned:
		return "reporting-the-deed-talking-to-ali-the-operator"
	case current >= feudStagePoisonPlan:
		return "planning-a-murder-talking-to-ali-the-operator"
	case current == feudStageTraitorTold:
		return "searching-for-the-traitor-talking-to-ali-the-operator-again"
	case current == feudStageTraitor:
		return "searching-for-the-traitor-talking-to-ali-the-operator"
	case current == feudStageJewels:
		return "now-you-ve-stolen-the-jewels-talking-to-ali-the-operator"
	case current == feudStageInside:
		return "breaking-and-entering-speaking-to-ali-the-operator-again"
	case current == feudStageStakedOut:
		return "breaking-and-entering-talking-to-ali-the-operator"
	case current == feudStageSafeJob:
		return "staking-out-the-house-talking-to-ali-the-operator"
	case current == feudStageBlackjack || current == feudStageKnockedOut ||
		current == feudStagePocketThree:
		return "learning-to-steal-talking-to-ali-the-operator-again"
	case current == feudStagePocketTwo:
		return "pickpocketing-part-three-talking-to-ali-the-operator"
	case current == feudStageDistracted:
		return "learning-to-steal-talking-to-ali-the-operator-again"
	case current == feudStagePocketOne:
		return "picking-another-pocket-talking-to-ali-the-operator"
	case current == feudStageJoined || current == feudStageReceipts:
		return "joining-a-gang-talking-to-ali-the-operator"
	}
	return ""
}

// operatorVariant: stage 11 talks to the operator for
// the second job.
func (f *theFeud) operatorVariant(p *game.Player) string {
	if f.stage(p) == feudStagePocketThree {
		return "welcome-to-the-menaphites-talking-to-ali-the-operator"
	}
	return f.selectOperator(p)
}

func (f *theFeud) selectThug(p *game.Player) feudChoice {
	current := f.stage(p)
	switch {
	case current >= feudStageComplete:
		return feudChoice{"Menaphite Thug", "after-the-feud"}
	case current >= feudStageChampion:
		return feudChoice{"", "celebrating-your-victory-talking-to-a-menaphite-thug"}
	case current >= feudStageReported:
		return feudChoice{"", "meeting-the-leader-talking-to-a-menaphite-thug"}
	case current == feudStageTraitor:
		return feudChoice{"", "searching-for-the-traitor-talking-to-a-menaphite-thug"}
	case current >= feudStageDistracted && current <= feudStageTraitorTold:
		return feudChoice{"", "learning-to-steal-talking-to-a-menaphite-thug"}
	case current == feudStageReceipts && p81Has(p, feudReceiptItem, 1):
		return feudChoice{"", "now-we-have-camels-talking-to-a-menaphite-thug"}
	case current >= feudStageJoined && current <= feudStagePocketOne:
		return feudChoice{"", "joining-a-gang-talking-to-a-menaphite-thug"}
	case current >= feudStageDrunk:
		return feudChoice{"", "asking-the-gangs-talking-to-a-menaphite-thug"}
	}
	return feudChoice{"", "before-the-feud"}
}

func (f *theFeud) selectBandit(p *game.Player) feudChoice {
	current := f.stage(p)
	switch {
	case current >= feudStageComplete:
		return feudChoice{"Bandit (Pollnivneach)",
			"after-killing-the-bandit-champion-during-the-feud-quest"}
	case current >= feudStageFinal:
		return feudChoice{"", "finishing-up-talking-to-a-bandit"}
	case current >= feudStageMayor:
		return feudChoice{"", "running-the-bandits-out-of-town-talking-to-a-bandit"}
	case current >= feudStageChampion:
		return feudChoice{"", "celebrating-your-victory-talking-to-a-bandit"}
	case current == feudStageReceipts && p81Has(p, feudReceiptItem, 1):
		return feudChoice{"", "now-we-have-camels-talking-to-a-bandit"}
	case current >= feudStageDistracted && current <= feudStageTraitorTold:
		return feudChoice{"", "learning-to-steal-talking-to-a-bandit"}
	case current >= feudStageJoined:
		return feudChoice{"", "joining-a-gang-talking-to-a-bandit"}
	case current >= feudStageDrunk:
		return feudChoice{"", "asking-the-gangs-talking-to-a-bandit"}
	}
	return feudChoice{"Bandit (Pollnivneach)", "before-any-quest-progression"}
}

func (f *theFeud) selectBanditLeader(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageFinal:
		return "finishing-up-talking-to-the-bandit-leader"
	case current >= feudStageMayor:
		return "running-the-bandits-out-of-town-upon-defeating-the-bandit-champion"
	case f.hasFlag(p, feudFlagChampSpawned) && !f.hasFlag(p, feudFlagChampDead):
		return "running-the-bandits-out-of-town-talking-to-the-bandit-leader-again"
	}
	return "running-the-bandits-out-of-town-talking-to-the-bandit-leader"
}

func (f *theFeud) selectCowardlyBandit(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageFinal:
		return "finishing-up-talking-to-the-cowardly-bandit"
	case current >= feudStageChampion:
		return "celebrating-your-victory-talking-to-the-cowardly-bandit"
	case current >= feudStageDistracted && current <= feudStagePocketThree:
		return "learning-to-steal-talking-to-the-cowardly-bandit"
	}
	return ""
}

func (f *theFeud) selectMenaphiteLeader(p *game.Player) string {
	switch {
	case f.hasFlag(p, feudFlagToughDead):
		return "meeting-the-leader-after-defeating-the-tough-guy"
	case f.hasFlag(p, feudFlagToughSpawned):
		return "meeting-the-leader-talking-to-the-menaphite-leader-again"
	case f.stage(p) >= feudStageReported:
		return "meeting-the-leader-talking-to-the-menaphite-leader"
	}
	return ""
}

func (f *theFeud) selectHag(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageMayor:
		return "reporting-the-deed-talking-to-ali-the-hag"
	case current >= feudStagePoisonMade:
		return "the-end-of-traitorous-ali-talking-to-ali-the-hag"
	case current == feudStageSnakeGiven:
		if p81Has(p, feudDungItem, 1) {
			return "planning-a-murder-talking-to-ali-the-hag-with-ughthanki-dung"
		}
		return "planning-a-murder-talking-to-ali-the-hag-again-2"
	case current == feudStagePoisonPlan:
		if p81Has(p, feudBasketFullItem, 1) {
			return "planning-a-murder-talking-to-ali-the-hag-with-a-snake-basket-full"
		}
		if f.hasFlag(p, feudFlagHagAsked) {
			return "planning-a-murder-talking-to-ali-the-hag-again"
		}
		return "planning-a-murder-talking-to-ali-the-hag"
	}
	return ""
}

func (f *theFeud) selectVillager(p *game.Player) string {
	current := f.stage(p)
	switch {
	case current >= feudStageMayor:
		return "finishing-up-talking-to-a-villager"
	case current >= feudStageToughGuy:
		return "celebrating-your-victory-talking-to-a-villager"
	}
	return ""
}

// ---- prose conditions ----

func (f *theFeud) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	held := func(itemID, amount int) bool { return p81Has(p, itemID, amount) }
	free := p81FreeSlots(p)
	switch event.StepID {
	case "fUE8zu": // combat level below the recommended 40
		return p81Answer(p.Skills().CombatLevel() < 40)
	case "1vrJkf", "0mVAz6":
		return p81Answer(free < 2)
	case "j4AL20":
		return p81Answer(!held(feudCoinsItem, 500))
	case "pafRPJ":
		return p81Answer(!held(feudCoinsItem, 1000))
	case "CqJAFW":
		return p81Answer(free >= 2 && held(feudCoinsItem, 500))
	case "JRWDga":
		return p81Answer(free >= 2 && held(feudCoinsItem, 1000))
	case "46-_RR":
		return p81Answer(held(feudReceiptItem, 2))
	case "TLlnSM", "KY4SjA", "PS9Zkl", "xODpAG", "nL1D1D", "jmu8Rb":
		return p81Answer(free < 1)
	case "Ur8WRb", "-o41LU", "7B6v3w", "JkeIGq", "vJnv1A":
		return p81Answer(free >= 1)
	case "lwtOr1", "DISQTW":
		return p81Answer(!held(feudReceiptItem, 1))
	case "qd_-9p", "s9HTiy":
		return p81Answer(held(feudReceiptItem, 1))
	case "hfoWpv", "nwXKn8":
		return p81Answer(!f.villagerNear(p))
	case "ZKPcrT":
		return p81Answer(f.villagerNear(p))
	case "Ckg-pN":
		return p81Answer(!held(feudCoinsItem, 20))
	case "9hcB0P":
		return p81Answer(held(feudCoinsItem, 20))
	case "Xi_BRp":
		return p81Answer(held(feudOakBlackjack, 1))
	case "r7Fk13":
		return p81Answer(free >= 1 && !held(feudOakBlackjack, 1))
	case "oLi_g5", "jAxBry":
		return p81Answer(!held(feudKeysItem, 1))
	case "vKoALD":
		return p81Answer(held(feudKeysItem, 1))
	case "SN-vhR":
		return p81Answer(f.stage(p) < feudStageSafeJob || f.stage(p) > feudStageJewels)
	case "25LRX8":
		return p81Answer(!f.wearingGloves(p))
	case "4lxqMw":
		return p81Answer(!f.wearingDisguise(p))
	case "3PO7Fj":
		return p81Answer(f.wearingGloves(p) && f.wearingDisguise(p))
	case "VFou1d", "C6OcPG":
		// The safe transcript only plays once the dial is solved.
		return p81Answer(false)
	case "-DPpJR":
		return p81Answer(true)
	case "j-BBPh":
		return p81Answer(!held(feudJewelsItem, 1))
	case "2sXVLI":
		return p81Answer(held(feudJewelsItem, 1))
	case "XaDmLM":
		return p81Answer(f.snakeTried[p] && !f.snakeAttempts[p])
	case "GwLkqx":
		return p81Answer(f.snakeTried[p] && f.snakeAttempts[p])
	case "PJBV8l":
		return p81Answer(held(feudPoisonItem, 1))
	case "AM3jTo":
		return p81Answer(!held(feudPoisonItem, 1))
	case "qu_Dx2":
		return p81Answer(!k132aQuestComplete(f.rt, p, "beneath_cursed_sands"))
	case "_DkAxL":
		return p81Answer(k132aQuestComplete(f.rt, p, "beneath_cursed_sands"))
	case "Y8ytAH": // kebab seller: full inventory
		return p81Answer(free < 1)
	case "tNA2KV": // kebab seller: otherwise
		return p81Answer(free >= 1)
	case "R-ZW5K": // snake charmer: no room for the kit
		return p81Answer(free < 2)
	case "nJAtvc": // snake charmer: has the charm, lost the basket
		return p81Answer(held(feudSnakeCharmItem, 1) && !held(feudBasketItem, 1))
	case "8yZQDi": // snake charmer: has the basket, lost the charm
		return p81Answer(!held(feudSnakeCharmItem, 1) && held(feudBasketItem, 1))
	case "18_JZ8": // snake charmer: neither
		return p81Answer(!held(feudSnakeCharmItem, 1) && !held(feudBasketItem, 1))
	case "bQculI": // snake charmer: both
		return p81Answer(held(feudSnakeCharmItem, 1) && held(feudBasketItem, 1))
	}
	return nil
}

// ---- NPC conversations ----

func (f *theFeud) talkAliMorrisane(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != feudAliMorrisaneNPC {
		return false
	}
	if !f.talk(event.Player, f.selectAliMorrisane(event.Player), event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkDrunkenAli(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != feudDrunkenAliNPC || f.stage(event.Player) > feudStageDrunk {
		return false
	}
	if !f.talk(event.Player, f.selectDrunkenAli(event.Player), event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkBarman(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != feudBarmanNPC {
		return false
	}
	variant := f.selectBarman(event.Player)
	if variant == "" || !f.talk(event.Player, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkCamelMan(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != feudCamelManNPC {
		return false
	}
	if !f.talk(event.Player, f.selectCamelMan(event.Player), event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkUrchin(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudUrchinNPC || !f.active(p) {
		return false
	}
	if !f.talk(p, f.selectUrchin(p), event.NpcID) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageDistracted && f.villagerNear(p) {
		f.setFlag(p, feudFlagDistracted)
	}
	return true
}

func (f *theFeud) talkMayor(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudMayorIDs[event.NpcID] || event.NpcID == feudMayorPostNPC {
		return false
	}
	if !f.talk(p, f.selectMayor(p), event.NpcID) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageMayor {
		f.quest.SetStage(p, feudStageFinal)
	}
	return true
}

func (f *theFeud) talkOperator(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudOperatorNPC {
		return false
	}
	current := f.stage(p)
	variant := f.operatorVariant(p)
	if variant == "" || !f.talk(p, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	switch {
	case current == feudStagePocketOne:
		f.quest.SetStage(p, feudStageDistracted)
	case current == feudStagePocketThree:
		f.quest.SetStage(p, feudStageSafeJob)
	case current == feudStageTraitorTold &&
		variant == "searching-for-the-traitor-talking-to-ali-the-operator-again":
		f.quest.SetStage(p, feudStagePoisonPlan)
	case current == feudStagePoisoned &&
		variant == "reporting-the-deed-talking-to-ali-the-operator":
		f.quest.SetStage(p, feudStageReported)
		f.syncVarbits(p)
	}
	return true
}

func (f *theFeud) talkMenaphiteLeader(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudMenaphiteLead || f.stage(p) < feudStageReported {
		return false
	}
	variant := f.selectMenaphiteLeader(p)
	if variant == "" || !f.talk(p, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageReported {
		f.quest.SetStage(p, feudStageToughGuy)
	}
	return true
}

func (f *theFeud) talkThug(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudThugIDs[event.NpcID] {
		return false
	}
	choice := f.selectThug(p)
	page := choice.page
	if page == "" {
		page = feudPage
	}
	if !f.rt.startTranscript(p, event.NpcID, page, choice.variant, event.NPC) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageDrunk &&
		choice.variant == "asking-the-gangs-talking-to-a-menaphite-thug" {
		f.markGangTalked(p, feudGangMenaphite)
	}
	if f.stage(p) == feudStageTraitor &&
		choice.variant == "searching-for-the-traitor-talking-to-a-menaphite-thug" {
		f.quest.SetStage(p, feudStageTraitorTold)
		fmpSendVarbit(p, feudVarbitFoundTr, 1)
	}
	return true
}

func (f *theFeud) talkBandit(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudBanditIDs[event.NpcID] {
		return false
	}
	choice := f.selectBandit(p)
	page := choice.page
	if page == "" {
		page = feudPage
	}
	if !f.rt.startTranscript(p, event.NpcID, page, choice.variant, event.NPC) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageDrunk &&
		choice.variant == "asking-the-gangs-talking-to-a-bandit" {
		f.markGangTalked(p, feudGangBandit)
	}
	return true
}

func (f *theFeud) talkBanditLeader(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudBanditLeaderNPC || f.stage(p) < feudStageChampion {
		return false
	}
	if !f.talk(p, f.selectBanditLeader(p), event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkCowardlyBandit(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudCowardlyNPC || !f.active(p) {
		return false
	}
	variant := f.selectCowardlyBandit(p)
	if variant == "" || !f.talk(p, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

func (f *theFeud) talkHag(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != feudHagNPC || !f.active(p) {
		return false
	}
	variant := f.selectHag(p)
	if variant == "" || !f.talk(p, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	if variant == "planning-a-murder-talking-to-ali-the-hag" {
		f.setFlag(p, feudFlagHagAsked)
	}
	return true
}

func (f *theFeud) talkVillager(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudVillagerIDs[event.NpcID] || !f.active(p) {
		return false
	}
	variant := f.selectVillager(p)
	if variant == "" || !f.talk(p, variant, event.NpcID) {
		return false
	}
	event.Handled = true
	if f.stage(p) == feudStageToughGuy && f.hasFlag(p, feudFlagToughDead) {
		f.quest.SetStage(p, feudStageChampion)
		f.syncVarbits(p)
	}
	return true
}

func (f *theFeud) markGangTalked(p *game.Player, gang int) {
	p.SetAttribute(feudGangsAttr, f.gangs(p)|gang)
	fmpSendVarbit(p, feudVarbitTalkGangs, f.talkGangsValue(p))
	if f.gangs(p) == feudGangMenaphite|feudGangBandit &&
		f.stage(p) == feudStageDrunk {
		f.quest.SetStage(p, feudStageGangs)
	}
}

// talkRugMerchant: not part of the objective chain, but
// the wiki page owns a Feud branch.
func (f *theFeud) talkRugMerchant(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	current := f.stage(p)
	if !f.active(p) || current < feudStageStarted || current > feudStageGangs {
		return false
	}
	if !f.talk(p, "asking-the-locals-talking-to-the-rug-merchant", event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

// ---- pickpocketing the villagers ----

func (f *theFeud) failPocket(p *game.Player, npcID int) {
	f.rt.startTranscript(p, npcID, feudPage,
		"picking-another-pocket-trying-to-pickpocket-a-villager-again", nil)
}

func (f *theFeud) pickpocketVillager(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudVillagerIDs[event.NpcID] || !f.active(p) {
		return false
	}
	current := f.stage(p)
	if current < feudStageJoined || current > feudStagePocketThree {
		event.Handled = true
		return true
	}
	event.Handled = true
	switch {
	case current == feudStageJoined:
		p.SendMessage("You should speak to Ali the Operator before robbing anyone.")
	case current == feudStagePocketOne || current == feudStageBlackjack:
		f.failPocket(p, event.NpcID)
	case current == feudStageDistracted && f.hasFlag(p, feudFlagDistracted):
		f.clearFlag(p, feudFlagDistracted)
		f.quest.SetStage(p, feudStagePocketTwo)
		p81Give(p, feudCoinsItem, 15)
		p.SendMessage("You pick the villager's pocket.")
	case current == feudStageKnockedOut && f.hasFlag(p, feudFlagKnockedOut):
		f.clearFlag(p, feudFlagKnockedOut)
		f.quest.SetStage(p, feudStagePocketThree)
		p81Give(p, feudCoinsItem, 15)
		p.SendMessage("You pick the villager's pocket.")
	default:
		f.failPocket(p, event.NpcID)
	}
	return true
}

func (f *theFeud) knockOutVillager(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudVillagerIDs[event.NpcID] || !f.active(p) {
		return false
	}
	event.Handled = true
	if f.stage(p) != feudStageBlackjack {
		return true
	}
	if !f.wearingOakBlackjack(p) {
		p.SendMessage("You need to equip a blackjack to knock the villager out.")
		return true
	}
	f.setFlag(p, feudFlagKnockedOut)
	f.quest.SetStage(p, feudStageKnockedOut)
	p.SendMessage("You knock the villager unconscious.")
	return true
}

func (f *theFeud) lureVillager(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !feudVillagerIDs[event.NpcID] || !f.active(p) {
		return false
	}
	current := f.stage(p)
	if current < feudStageBlackjack || current > feudStagePocketThree {
		return false
	}
	if !f.talk(p, "pickpocketing-part-three-luring-a-villager", event.NpcID) {
		return false
	}
	event.Handled = true
	return true
}

// ---- items on NPCs ----

func (f *theFeud) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if event.NpcID == feudDrunkenAliNPC && f.stage(p) == feudStageStarted {
		event.Handled = true
		if event.ItemID != feudBeerItem || !p81Has(p, feudBeerItem, 1) {
			f.talk(p,
				"asking-the-locals-talking-to-drunken-ali-using-an-item-other-than-a-beer-on-him",
				event.NpcID)
			return
		}
		count := min(3, f.beers(p)+1)
		p81Delete(p, feudBeerItem, 1)
		p.SetAttribute(feudBeersAttr, count)
		fmpSendVarbit(p, feudVarbitDrink, count)
		variant := "asking-the-locals-talking-to-drunken-ali-using-the-first-beer-on-him"
		if count == 2 {
			variant = "asking-the-locals-talking-to-drunken-ali-using-the-second-beer-on-him"
		} else if count == 3 {
			variant = "asking-the-locals-talking-to-drunken-ali-using-the-third-beer-on-him"
		}
		f.talk(p, variant, event.NpcID)
		if count == 3 {
			f.quest.SetStage(p, feudStageDrunk)
		}
		return
	}
	if feudSnakeIDs[event.NpcID] && event.ItemID == feudSnakeCharmItem {
		current := f.stage(p)
		if !f.active(p) || current < feudStagePoisonPlan ||
			current > feudStageSnakeGiven {
			return
		}
		event.Handled = true
		if !p81Has(p, feudBasketItem, 1) {
			p.SendMessage("You need an empty snake basket for the snake.")
			return
		}
		f.snakeTried[p] = true
		f.snakeAttempts[p] = p81RandInt(100) < 60
		f.talk(p, "planning-a-murder-charming-a-snake", event.NpcID)
	}
}

// ---- dialogue side effects ----

func (f *theFeud) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != feudStartHook || event.NPCID != feudAliMorrisaneNPC {
		return
	}
	p := event.Player
	if f.stage(p) == 0 {
		if !f.meetsStartRequirements(p) {
			p.SendMessage("You need a Thieving level of 30 to start this quest.")
			return
		}
		f.quest.SetStage(p, feudStageStarted)
		p.SetAttribute(feudBeersAttr, 0)
		p.SetAttribute(feudGangsAttr, 0)
		p.SetAttribute(feudReceiptsAttr, 0)
	}
}

func (f *theFeud) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == feudOperatorNPC &&
		event.Option == "Yes, of course, those bandits should be taught a lesson." {
		if f.stage(p) == feudStageJoined {
			f.quest.SetStage(p, feudStagePocketOne)
			fmpSendVarbit(p, feudVarbitNpcMulti, 2)
		}
		return
	}
	if event.NPCID == feudUrchinNPC {
		current := f.stage(p)
		if current != feudStageDistracted && current != feudStagePocketTwo {
			return
		}
		switch event.Option {
		case "Here you go, thanks.":
			if p81Has(p, feudCoinsItem, 10) {
				p81Delete(p, feudCoinsItem, 10)
				f.setFlag(p, feudFlagUrchinPaid)
			}
		case "What money?":
			f.setFlag(p, feudFlagUrchinDenied)
		}
	}
}

func (f *theFeud) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == "9hcB0P" && p81Has(p, feudCoinsItem, 20) {
		current := f.stage(p)
		if current != feudStageDistracted && current != feudStagePocketTwo {
			return
		}
		p81Delete(p, feudCoinsItem, 20)
		f.setFlag(p, feudFlagUrchinPaid)
	}
}

func (f *theFeud) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Step.Type == "end" && event.NPCID == feudBanditLeaderNPC &&
		f.stage(p) == feudStageChampion {
		f.spawnLeaderGuard(p, feudBanditLeaderNPC, feudBanditChampNPC,
			feudFlagChampSpawned)
	}
	switch event.StepID {
	case "1JYri1", "8PdnLd": // camel purchase: coins for two receipts
		if f.stage(p) != feudStageGangs {
			return
		}
		price := 500
		if event.StepID == "8PdnLd" {
			price = 1000
		}
		if !p81Has(p, feudCoinsItem, price) || p81FreeSlots(p) < 2 {
			return
		}
		p81Delete(p, feudCoinsItem, price)
		p81Give(p, feudReceiptItem, 2)
		f.quest.SetStage(p, feudStageReceipts)
		event.Handled = true
	case "KfEJLa": // camel man tops up missing receipts
		if f.stage(p) != feudStageReceipts {
			return
		}
		if !p81Has(p, feudReceiptItem, 2) && p81FreeSlots(p) >= 1 {
			p81Give(p, feudReceiptItem,
				min(2, 2-p.Inventory().GetAmount(feudReceiptItem)))
		}
		event.Handled = true
	case "-Jb-bz", "pHGlPz": // hand a receipt to a gang
		if f.stage(p) != feudStageReceipts || !p81Has(p, feudReceiptItem, 1) {
			return
		}
		p81Delete(p, feudReceiptItem, 1)
		bit := feudReceiptMenaphite
		if event.StepID == "pHGlPz" {
			bit = feudReceiptBandit
		}
		next := f.receipts(p) | bit
		p.SetAttribute(feudReceiptsAttr, next)
		fmpSendVarbit(p, feudVarbitCompGangs,
			feudBoolInt(next == feudReceiptMenaphite|feudReceiptBandit))
		if next == feudReceiptMenaphite|feudReceiptBandit {
			f.quest.SetStage(p, feudStageJoined)
		}
		event.Handled = true
	case "z89WnM":
		if f.stage(p) != feudStagePocketOne {
			return
		}
		f.damageAndStun(p)
		event.Handled = true
	case "S1K0jh":
		if f.stage(p) != feudStagePocketTwo {
			return
		}
		if !p81Has(p, feudOakBlackjack, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for the oak blackjack.")
				return
			}
			p81Give(p, feudOakBlackjack, 1)
		}
		f.quest.SetStage(p, feudStageBlackjack)
		event.Handled = true
	case "GnwMcX", "eI3U9S", "Bbwgr6":
		if f.stage(p) < feudStageSafeJob || f.stage(p) > feudStageStakedOut {
			return
		}
		if !p81Has(p, feudKeysItem, 1) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for the keys.")
				return
			}
			p81Give(p, feudKeysItem, 1)
		}
		event.Handled = true
	case "KMB_VR":
		if f.stage(p) != feudStageSafeJob {
			return
		}
		if !f.wearingGloves(p) || !f.wearingDisguise(p) {
			p.SendMessage("You need gloves and a desert disguise before staking out the house.")
			return
		}
		f.quest.SetStage(p, feudStageStakedOut)
		event.Handled = true
	case "sxI5_2":
		if f.stage(p) != feudStageStakedOut || !p81Has(p, feudKeysItem, 1) {
			return
		}
		f.quest.SetStage(p, feudStageInside)
		fmpSendVarbit(p, feudVarbitMayorDoor, 1)
		event.Handled = true
	case "zEZ9VR": // study desk note
		if f.stage(p) != feudStageInside || p81FreeSlots(p) < 1 {
			return
		}
		if !p81Has(p, feudNoteNumsItem, 1) {
			p81Give(p, feudNoteNumsItem, 1)
		}
		event.Handled = true
	case "xacVn3": // bed note
		if f.stage(p) != feudStageInside || p81FreeSlots(p) < 1 {
			return
		}
		if !p81Has(p, feudNoteFibItem, 1) {
			p81Give(p, feudNoteFibItem, 1)
		}
		event.Handled = true
	case "Tj1PIq": // the safe opens with the jewels
		if f.stage(p) != feudStageInside || p81FreeSlots(p) < 1 {
			return
		}
		if !p81Has(p, feudJewelsItem, 1) {
			p81Give(p, feudJewelsItem, 1)
		}
		f.setFlag(p, feudFlagSafeUnlocked)
		f.quest.SetStage(p, feudStageJewels)
		event.Handled = true
	case "9K8uBx":
		if f.stage(p) != feudStageJewels || !p81Has(p, feudJewelsItem, 1) {
			return
		}
		p81Delete(p, feudJewelsItem, 1)
		f.quest.SetStage(p, feudStageTraitor)
		event.Handled = true
	case "MzP-E3": // snake charmed into the basket
		if f.stage(p) < feudStagePoisonPlan || f.stage(p) > feudStageSnakeGiven ||
			!p81Has(p, feudBasketItem, 1) {
			return
		}
		p81Delete(p, feudBasketItem, 1)
		p81Give(p, feudBasketFullItem, 1)
		event.Handled = true
	case "nEt0jL":
		if f.stage(p) != feudStagePoisonPlan || !p81Has(p, feudBasketFullItem, 1) {
			return
		}
		p81Delete(p, feudBasketFullItem, 1)
		f.quest.SetStage(p, feudStageSnakeGiven)
		event.Handled = true
	case "TiFd_S":
		if f.stage(p) != feudStageSnakeGiven || !p81Has(p, feudDungItem, 1) {
			return
		}
		p81Delete(p, feudDungItem, 1)
		if p81FreeSlots(p) < 1 && !p81Has(p, feudPoisonItem, 1) {
			p.SendMessage("You need a free inventory space for the poison.")
			return
		}
		if !p81Has(p, feudPoisonItem, 1) {
			p81Give(p, feudPoisonItem, 1)
		}
		f.quest.SetStage(p, feudStagePoisonMade)
		event.Handled = true
	case "d72gnq":
		if f.stage(p) < feudStagePoisonMade || f.stage(p) >= feudStageComplete ||
			p81Has(p, feudPoisonItem, 1) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the poison.")
			return
		}
		p81Give(p, feudPoisonItem, 1)
		event.Handled = true
	case "rQTsZU":
		if f.stage(p) != feudStagePoisonMade || !p81Has(p, feudPoisonItem, 1) {
			return
		}
		p81Delete(p, feudPoisonItem, 1)
		f.quest.SetStage(p, feudStagePoisoned)
		fmpSendVarbit(p, feudVarbitDrinkFnd, 1)
		event.Handled = true
	case "AsCtr4":
		if f.stage(p) != feudStageToughGuy {
			return
		}
		f.spawnLeaderGuard(p, feudMenaphiteLead, feudToughGuyNPC, feudFlagToughSpawned)
		event.Handled = true
	case "byv5b1", "YLtyn7":
		if f.stage(p) != feudStageChampion {
			return
		}
		f.spawnLeaderGuard(p, feudBanditLeaderNPC, feudBanditChampNPC,
			feudFlagChampSpawned)
		event.Handled = true
	case "6eHv81", "Nhv81S":
		event.Handled = true
	case "hV9lSG": // the barman's free beer
		if f.stage(p) < feudStageMayor || p81FreeSlots(p) < 1 {
			return
		}
		p81Give(p, feudBeerItem, 1)
		event.Handled = true
	case "_jFbux": // Ali Morrisane's reward: complete
		if f.stage(p) != feudStageFinal {
			return
		}
		event.Handled = true
		event.End = true
		if !f.quest.IsComplete(p) {
			f.clearQuestItems(p)
			f.quest.Complete(p, CompleteOptions{})
			f.syncVarbits(p)
		}
	case "ekGbm6": // kebab seller gives the red hot sauce
		if f.stage(p) < feudStageSnakeGiven || f.stage(p) >= feudStagePoisonMade ||
			p81Has(p, feudSauceItem, 1) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the sauce.")
			return
		}
		p81Give(p, feudSauceItem, 1)
		event.Handled = true
	case "Y3IL4b": // snake charmer replacement basket
		if f.stage(p) < feudStagePoisonPlan || f.stage(p) >= feudStagePoisonMade ||
			p81Has(p, feudBasketItem, 1) || p81FreeSlots(p) < 1 {
			return
		}
		p81Give(p, feudBasketItem, 1)
		event.Handled = true
	case "YJYlWt": // snake charmer replacement charm
		if f.stage(p) < feudStagePoisonPlan || f.stage(p) >= feudStagePoisonMade ||
			p81Has(p, feudSnakeCharmItem, 1) || p81FreeSlots(p) < 1 {
			return
		}
		p81Give(p, feudSnakeCharmItem, 1)
		event.Handled = true
	case "wXgto_": // snake charmer replacement kit
		if f.stage(p) < feudStagePoisonPlan || f.stage(p) >= feudStagePoisonMade ||
			(p81Has(p, feudSnakeCharmItem, 1) && p81Has(p, feudBasketItem, 1)) ||
			p81FreeSlots(p) < 2 {
			return
		}
		if !p81Has(p, feudSnakeCharmItem, 1) {
			p81Give(p, feudSnakeCharmItem, 1)
		}
		if !p81Has(p, feudBasketItem, 1) {
			p81Give(p, feudBasketItem, 1)
		}
		event.Handled = true
	}
}

// spawnLeaderGuard spawns a leader's summoned champion
// next to them, owner-only. Another player's guard does
// not fulfil this player's encounter, but a guard that
// survived this player's relog must not be duplicated.
func (f *theFeud) spawnLeaderGuard(p *game.Player, leaderID, guardID, spawnedFlag int) {
	var leader *game.NPC
	if f.rt.npcsFunc != nil {
		for _, npc := range f.rt.npcsFunc() {
			if npc == nil {
				continue
			}
			if npc.ID == guardID && npc.Owner() == p {
				return
			}
			if npc.ID == leaderID {
				leader = npc
			}
		}
	} else if f.hasFlag(p, spawnedFlag) {
		return
	}
	at := p.Location()
	if leader != nil {
		at = leader.Location()
	}
	f.setFlag(p, spawnedFlag)
	p81SpawnOwner(f.api, guardID, at, p)
}

// ---- object and item interactions ----

func (f *theFeud) hideBehindCactus(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != feudCactusObj {
		return false
	}
	// Every stage plays the transcript: its first branch
	// is the "I'd feel a little silly" line before the safe
	// job and after the robbery.
	event.Handled = true
	f.talk(event.Player,
		"staking-out-the-house-hiding-behind-the-cactus", feudOperatorNPC)
	return true
}

func (f *theFeud) searchMayorDesk(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != feudDeskObj || f.stage(event.Player) != feudStageInside {
		return false
	}
	event.Handled = true
	f.talk(event.Player,
		"breaking-and-entering-searching-the-mayor-s-study-desk", feudOperatorNPC)
	return true
}

func (f *theFeud) searchMayorBed(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != feudBedObj || f.stage(event.Player) != feudStageInside {
		return false
	}
	event.Handled = true
	f.talk(event.Player,
		"breaking-and-entering-searching-the-mayor-s-bed", feudOperatorNPC)
	return true
}

func (f *theFeud) searchMayorLandscape(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != feudLandscapeObj || f.stage(p) != feudStageInside {
		return false
	}
	event.Handled = true
	if f.hasFlag(p, feudFlagSafeUnlocked) {
		// The safe stays open once the dial is solved.
		if !p81Has(p, feudJewelsItem, 1) {
			p81Give(p, feudJewelsItem, 1)
		}
		f.quest.SetStage(p, feudStageJewels)
		return true
	}
	p.SendMessage("On the wall hangs a rather nondescript picture. On closer inspection you notice that it's covering something: a safe.")
	f.openSafeDial(p)
	return true
}

// openMayorDoor: the shared Doors plugin owns the actual
// open; this only refuses the mayor's door before the
// stake-out, so the keys cannot be skipped.
func (f *theFeud) openMayorDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != feudDoorLeftObj && event.ObjectID != feudDoorRightObj {
		return false
	}
	current := f.stage(p)
	if current >= feudStageInside {
		return false // already through / post-quest
	}
	if current < feudStageStakedOut {
		p.SendMessage("The door is locked.")
		event.Handled = true
		return true
	}
	if !p81Has(p, feudKeysItem, 1) {
		p.SendMessage("You need the mayor's keys to unlock the door.")
		event.Handled = true
		return true
	}
	return false // let the shared Doors plugin open it
}

func (f *theFeud) pickUpDung(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !f.active(p) || f.stage(p) < feudStageSnakeGiven ||
		f.stage(p) > feudStagePoisonMade {
		return false
	}
	event.Handled = true
	if p81Has(p, feudDungItem, 1) {
		p.SendMessage("You already have some camel dung.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough room in your inventory to take the dung.")
		return true
	}
	p81Give(p, feudDungItem, 1)
	p.SendMessage("You pick up the camel dung.")
	return true
}

func (f *theFeud) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	option := p81OptionOf(event)
	switch {
	case event.ObjectID == feudCactusObj && option == "hide-behind":
		f.hideBehindCactus(event)
	case event.ObjectID == feudDeskObj && option == "search":
		f.searchMayorDesk(event)
	case event.ObjectID == feudBedObj && option == "search":
		f.searchMayorBed(event)
	case event.ObjectID == feudLandscapeObj && option == "search":
		f.searchMayorLandscape(event)
	case event.ObjectID == feudDungObj && option == "pick-up":
		f.pickUpDung(event)
	case (event.ObjectID == feudDoorLeftObj || event.ObjectID == feudDoorRightObj) &&
		option == "open":
		f.openMayorDoor(event)
	}
}

func (f *theFeud) coinOnMoneyPot(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ObjectID != feudMoneyPotObj {
		return false
	}
	current := f.stage(p)
	if !f.active(p) || current < feudStagePoisonPlan || current > feudStageSnakeGiven {
		return false
	}
	event.Handled = true
	if !p81Has(p, feudCoinsItem, 1) {
		p.SendMessage("You need a coin to put in the money pot.")
		return true
	}
	if p81FreeSlots(p) < 2 {
		p.SendMessage("You need two free inventory spaces for the snake charmer's kit.")
		return true
	}
	if f.rt.startTranscript(p, feudSnakeCharmerNPC, "Ali the Snake Charmer",
		"standard-dialogue-using-a-coin-on-the-money-pot", nil) {
		p81Delete(p, feudCoinsItem, 1)
	}
	return true
}

func (f *theFeud) sauceOnTrough(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if !feudTroughIDs[event.ObjectID] {
		return false
	}
	current := f.stage(p)
	if !f.active(p) || current < feudStageSnakeGiven || current >= feudStagePoisonMade {
		return false
	}
	event.Handled = true
	if !p81Has(p, feudSauceItem, 1) {
		p.SendMessage("You need the red hot sauce.")
		return true
	}
	p81Delete(p, feudSauceItem, 1)
	f.installDung()
	p.SendMessage("You pour the red hot sauce into the trough.")
	return true
}

func (f *theFeud) bucketOnDung(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ObjectID != feudDungObj {
		return false
	}
	if !f.active(p) || f.stage(p) < feudStageSnakeGiven ||
		f.stage(p) > feudStagePoisonMade {
		return false
	}
	event.Handled = true
	if !p81Has(p, feudBucketItem, 1) {
		p.SendMessage("You need a bucket to collect the dung.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough room in your inventory for the dung.")
		return true
	}
	p81Delete(p, feudBucketItem, 1)
	p81Give(p, feudDungItem, 1)
	p.SendMessage("You scoop the dung into the bucket.")
	return true
}

func (f *theFeud) poisonOnTable(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ObjectID != feudTableObj || !f.active(p) {
		return false
	}
	event.Handled = true
	if f.stage(p) != feudStagePoisonMade || !p81Has(p, feudPoisonItem, 1) {
		if f.stage(p) >= feudStagePoisoned {
			f.talk(p,
				"the-end-of-traitorous-ali-using-an-item-on-the-drink-after-poisoning-it",
				feudOperatorNPC)
			return true
		}
		p.SendMessage("You shouldn't poison that drink yet.")
		return true
	}
	f.talk(p, "the-end-of-traitorous-ali-using-the-hag-s-poison-on-the-table",
		feudOperatorNPC)
	return true
}

func (f *theFeud) itemOnPoisonedDrink(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ObjectID != feudTableObj || !f.active(p) ||
		f.stage(p) < feudStagePoisoned {
		return false
	}
	event.Handled = true
	f.talk(p,
		"the-end-of-traitorous-ali-using-an-item-on-the-drink-after-poisoning-it",
		feudOperatorNPC)
	return true
}

func (f *theFeud) keysOnMayorDoor(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ObjectID != feudDoorLeftObj && event.ObjectID != feudDoorRightObj {
		return false
	}
	if !f.active(p) || f.stage(p) != feudStageStakedOut {
		return false
	}
	event.Handled = true
	if !p81Has(p, feudKeysItem, 1) {
		p.SendMessage("You need the mayor's keys.")
		return true
	}
	f.talk(p, "breaking-and-entering-using-the-keys-on-the-mayor-s-house-door",
		feudOperatorNPC)
	return true
}

func (f *theFeud) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	switch {
	case event.ObjectID == feudMoneyPotObj && event.ItemID == feudCoinsItem:
		f.coinOnMoneyPot(event)
	case feudTroughIDs[event.ObjectID] && event.ItemID == feudSauceItem:
		f.sauceOnTrough(event)
	case event.ObjectID == feudDungObj && event.ItemID == feudBucketItem:
		f.bucketOnDung(event)
	case event.ObjectID == feudTableObj && event.ItemID == feudPoisonItem:
		f.poisonOnTable(event)
	case event.ObjectID == feudTableObj:
		f.itemOnPoisonedDrink(event)
	case (event.ObjectID == feudDoorLeftObj || event.ObjectID == feudDoorRightObj) &&
		event.ItemID == feudKeysItem:
		f.keysOnMayorDoor(event)
	}
}

func (f *theFeud) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[feudHeadpieceItem] || !pair[feudFakeBeardItem] {
		return
	}
	if !p81Has(p, feudHeadpieceItem, 1) || !p81Has(p, feudFakeBeardItem, 1) {
		return
	}
	event.Handled = true
	if f.hasDesertDisguise(p) {
		p.SendMessage("You already have a desert disguise.")
		return
	}
	p81Delete(p, feudHeadpieceItem, 1)
	p81Delete(p, feudFakeBeardItem, 1)
	p81Give(p, feudDisguiseItem, 1)
	p.SendMessage("You combine the headpiece and the fake beard into a desert disguise.")
}

// wieldBlackjack points out the Knock-Out option; it
// never swallows the Wield action itself.
func (f *theFeud) wieldBlackjack(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != feudOakBlackjack && event.ItemID != feudWillowBlackj {
		return false
	}
	if f.stage(event.Player) != feudStageBlackjack {
		return false
	}
	event.Player.SendMessage(
		"With the blackjack equipped, a villager can be lured and then knocked out.")
	return false
}

// wearDesertDisguise reminds about gloves; never swallows
// the Wear action itself.
func (f *theFeud) wearDesertDisguise(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != feudDisguiseItem {
		return false
	}
	if f.stage(p) < feudStageSafeJob || f.stage(p) >= feudStageInside {
		return false
	}
	if !f.wearingGloves(p) {
		p.SendMessage("You also need to wear gloves before staking out the mayor's house.")
	}
	return false
}

// playSnakeCharm: the cache "Play" action is not the
// quest route; the charm is used on a snake.
func (f *theFeud) playSnakeCharm(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if f.stage(p) < feudStagePoisonPlan || f.stage(p) > feudStageSnakeGiven {
		return false
	}
	event.Handled = true
	p.SendMessage("Use the snake charm on a desert snake to catch one.")
	return true
}

// ---- the safe dial ----

func (f *theFeud) openSafeDial(p *game.Player) {
	f.safeDials[p] = &feudSafeDial{}
	f.showSafePrompt(p)
}

func (f *theFeud) showSafePrompt(p *game.Player) {
	state := f.safeDials[p]
	if state == nil {
		return
	}
	digits := []int{1, 2, 3, 4}
	if state.page != 0 {
		digits = []int{5, 6, 7, 8}
	}
	var pairs []any
	for _, digit := range digits {
		digit := digit
		pairs = append(pairs, itoa(digit), func() { f.pickSafeDigit(p, digit) })
	}
	if state.page == 0 {
		pairs = append(pairs, "More...", func() {
			if current := f.safeDials[p]; current != nil {
				current.page = 1
				f.showSafePrompt(p)
			}
		})
	} else {
		pairs = append(pairs, "Reset", func() {
			current := f.safeDials[p]
			if current == nil {
				return
			}
			current.index = 0
			current.page = 0
			p.SendMessage("Clank!! That must be the safe resetting itself.")
			f.showSafePrompt(p)
		})
	}
	f.api.SendMultiChatboxPrompt(p, "Safe", pairs...)
}

func (f *theFeud) closeSafeDial(p *game.Player) {
	delete(f.safeDials, p)
	if sender := questSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

func (f *theFeud) pickSafeDigit(p *game.Player, digit int) {
	state := f.safeDials[p]
	if state == nil {
		return
	}
	if !f.active(p) || f.stage(p) != feudStageInside {
		f.closeSafeDial(p)
		return
	}
	if feudSafeSequence[state.index] != digit {
		f.closeSafeDial(p)
		p.SendMessage("A rather loud clank reverberates from the safe. It sounds as if you've gotten the combination wrong. You wonder how many more attempts you have before the safe permanently locks itself.")
		return
	}
	state.index++
	if state.index >= len(feudSafeSequence) {
		f.closeSafeDial(p)
		f.talk(p, "breaking-and-entering-searching-the-mayor-s-landscape",
			feudOperatorNPC)
		return
	}
	if state.index >= 4 {
		state.page = 1
	} else {
		state.page = 0
	}
	f.showSafePrompt(p)
}

func (f *theFeud) installDung() {
	if f.dungInstalled {
		return
	}
	f.dungInstalled = true
	if manager := f.api.GetObjectManager(); manager != nil {
		manager.Register(game.NewGameObject(feudDungObj, feudDungTile, 10, 0, nil), true)
	}
}

// ---- deaths, login and journal ----

func (f *theFeud) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	switch event.NpcID {
	case feudToughGuyNPC:
		if f.stage(p) == feudStageToughGuy {
			f.setFlag(p, feudFlagToughDead)
		}
	case feudBanditChampNPC:
		// The drop is owned by this handler whichever event
		// order the drops plugin uses; only the objective
		// edge is gated on the champion stage.
		f.setFlag(p, feudFlagChampDead)
		reward := feudWillowBlackj
		if p81Has(p, feudWillowBlackj, 1) {
			reward = feudAdamantScim
		}
		// A full inventory must not lose it: it lands under
		// the player.
		giveReward(p, reward, 1)
		if f.stage(p) == feudStageChampion {
			f.quest.SetStage(p, feudStageMayor)
			f.syncVarbits(p)
		}
	}
}

// handleDropContext: the death handler already awards
// exactly one of these conditional rewards.
func (f *theFeud) handleDropContext(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || event.NpcID != feudBanditChampNPC ||
		event.Context == nil {
		return
	}
	if event.Context.HandledItemIDs == nil {
		event.Context.HandledItemIDs = map[int]bool{}
	}
	event.Context.HandledItemIDs[feudWillowBlackj] = true
	event.Context.HandledItemIDs[feudAdamantScim] = true
}

func (f *theFeud) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Saves completed before the cleanup hook may still
	// hold quest leftovers.
	if f.quest.IsComplete(p) {
		f.clearQuestItems(p)
	}
	f.rt.refreshQuestList(p, false)
	f.syncVarbits(p)
}

func (f *theFeud) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil && f.quest.IsStarted(p) {
		f.syncVarbits(p)
	}
}

func (f *theFeud) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	line := func(text string, complete bool) string {
		if complete {
			return "<str>" + text + "</str>"
		}
		return text
	}
	lines := []string{
		line("Travel to Pollnivneach and question Drunken Ali.",
			stage >= feudStageDrunk),
		line("Infiltrate the Pollnivneach gangs and complete the blackjack and Thieving tasks.",
			stage >= feudStageSafeJob),
		line("Enter the mayor's house in the desert disguise and steal the jewels.",
			stage >= feudStageJewels),
		"",
	}
	switch {
	case stage >= feudStageComplete:
		return append(lines,
			"<str>Ali Morrisane asked me to find his nephew Ali in Pollnivneach.</str>",
			"<str>I got involved in the feud between the Menaphites and the bandits,</str>",
			"<str>robbed the mayor's jewels and poisoned Traitorous Ali for Ali the</str>",
			"<str>Operator, then defeated the Tough Guy and the Bandit champion.</str>",
			"<str>The Mayor explained Ali's nephew had been smuggled out of town, and</str>",
			"<str>Ali Morrisane rewarded me for the news.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>")
	case stage <= 0:
		return append(lines,
			"I can start this quest by talking to <col=800000>Ali Morrisane</col>",
			"in northern Al Kharid.",
			"",
			"I need level 30 Thieving to start it.")
	}
	lines = append(lines,
		"<str>Ali Morrisane asked me to find his nephew Ali in Pollnivneach.</str>",
		"")
	hints := map[int][]string{
		feudStageStarted: {
			"I should travel to <col=800000>Pollnivneach</col> and look for Ali.",
			"Drunken Ali in the bar may know something.",
		},
		feudStageDrunk: {
			"Drunken Ali says Ali's nephew is in trouble with the gangs.",
			"I should ask both the <col=800000>Menaphites</col> and the",
			"<col=800000>bandits</col> about the feud.",
		},
		feudStageGangs: {
			"Both gangs blame the other for stealing a camel.",
			"I should buy two camels from <col=800000>Ali the Camel Man</col>",
			"and offer one to each gang.",
		},
		feudStageReceipts: {
			"I have the camel receipts; I should show one to each gang.",
		},
		feudStageJoined: {
			"I've joined <col=800000>Ali the Operator</col>'s gang.",
			"He wants me to pickpocket a villager to prove myself.",
		},
		feudStagePocketOne: {
			"The villager caught me. Ali the Operator may have advice.",
		},
		feudStageDistracted: {
			"The street urchin is distracting a villager.",
			"I should pick the distracted villager's pocket.",
		},
		feudStagePocketTwo: {
			"I've picked two pockets. Ali the Operator may have",
			"another idea for the third.",
		},
		feudStageBlackjack: {
			"Ali the Operator gave me an <col=800000>oak blackjack</col>.",
			"I should equip it and knock a villager out.",
		},
		feudStageKnockedOut: {
			"The villager is knocked out; I should pick their pocket.",
		},
		feudStagePocketThree: {
			"I've proved myself. I should talk to Ali the Operator",
			"for my next job.",
		},
		feudStageSafeJob: {
			"Ali the Operator wants the mayor's wife's jewels.",
			"I need a <col=800000>desert disguise</col>, gloves and to hide",
			"behind the <col=800000>cactus</col> by the mayor's house.",
		},
		feudStageStakedOut: {
			"The coast is clear. I should use the <col=800000>keys</col>",
			"on the mayor's front door.",
		},
		feudStageInside: {
			"I'm in the mayor's house. Search the desk, bed and the",
			"<col=800000>landscape</col> for the safe (1-1-2-3-5-8).",
		},
		feudStageJewels: {
			"I have the jewels. I should take them to Ali the Operator.",
		},
		feudStageTraitor: {
			"Ali the Operator wants a traitor rooted out.",
			"A <col=800000>Menaphite Thug</col> may know who it is.",
		},
		feudStageTraitorTold: {
			"I know it was Traitorous Ali. I should tell Ali the Operator.",
		},
		feudStagePoisonPlan: {
			"Ali the Operator wants Traitorous Ali killed. Ali the Barman",
			"knows where his drink is, and <col=800000>Ali the Hag</col> will",
			"make the poison if I bring her a snake.",
		},
		feudStageSnakeGiven: {
			"The Hag needs fresh <col=800000>camel dung</col> from the",
			"camel trough. Ali the Kebab seller has red hot sauce.",
		},
		feudStagePoisonMade: {
			"I have the <col=800000>Hag's poison</col>. I should use it on",
			"Traitorous Ali's drink in the bar.",
		},
		feudStagePoisoned: {
			"The drink is poisoned. I should tell Ali the Operator.",
		},
		feudStageReported: {
			"I should meet the <col=800000>Menaphite Leader</col> outside",
			"the tent; he will set his Tough Guy on me.",
		},
		feudStageToughGuy: {
			"The Tough Guy is defeated. The villagers say the bandits now",
			"rule the town - I should see the <col=800000>Bandit Leader</col>.",
		},
		feudStageChampion: {
			"I've broken the bandits' grip. I should talk to the",
			"<col=800000>Mayor</col> by the well.",
		},
		feudStageMayor: {
			"The Mayor explained Ali's nephew was smuggled out of town.",
			"I should report back to <col=800000>Ali Morrisane</col>.",
		},
		feudStageFinal: {
			"I should report back to <col=800000>Ali Morrisane</col>",
			"in Al Kharid.",
		},
	}
	hint := hints[stage]
	if hint == nil {
		hint = hints[feudStageFinal]
	}
	return append(lines, hint...)
}

func (f *theFeud) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillThieving, 15000)
	giveReward(p, feudCoinsItem, 499)
	// The disguise is one of the quest's rewards; a player
	// who entered with a Karidian disguise (or lost it)
	// still receives their own.
	if !f.hasDesertDisguise(p) {
		giveReward(p, feudDisguiseItem, 1)
	}
}

func registerTheFeud(rt *runtime, api *plugins.Api) *theFeud {
	f := &theFeud{
		rt: rt, api: api,
		safeDials:     map[*game.Player]*feudSafeDial{},
		snakeAttempts: map[*game.Player]bool{},
		snakeTried:    map[*game.Player]bool{},
	}
	api.PersistAttribute(feudBeersAttr, 0)
	api.PersistAttribute(feudGangsAttr, 0)
	api.PersistAttribute(feudReceiptsAttr, 0)
	api.PersistAttribute(feudFlagsAttr, 0)
	f.quest = rt.registerQuest(api, QuestDef{
		Key:       "the_feud",
		Name:      feudPage,
		VarpID:    feudVarp,
		HasVarp:   true,
		VarbitID:  feudVarbit,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if value, ok := feudVarByStage[stage]; ok {
				return value
			}
			return stage
		},
		StartedValue:    intPtr(feudStageStarted),
		CompletionValue: intPtr(feudStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 15000, Label: "Thieving"},
		},
		RewardItemID:    intPtr(feudCoinsItem),
		RewardItemLabel: "500 Coins",
		OtherRewards: []string{
			"Oak blackjack", "Desert disguise",
			"Willow blackjack", "Adamant scimitar",
		},
		BuildJournal: f.buildJournal,
		OnReward:     f.grantReward,
	})

	api.OnNpcInteraction("Ali Morrisane", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkAliMorrisane,
	})
	api.OnNpcInteraction("Drunken Ali", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkDrunkenAli,
	})
	api.OnNpcInteraction("Ali the Barman", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkBarman,
	})
	api.OnNpcInteraction("Ali the Camel Man", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkCamelMan,
	})
	api.OnNpcInteraction("Street urchin", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkUrchin,
	})
	api.OnNpcInteraction("Ali the Mayor", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkMayor,
	})
	api.OnNpcInteraction("Ali the Hag", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkHag,
	})
	api.OnNpcInteraction("Ali the Operator", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkOperator,
	})
	api.OnNpcInteraction("Menaphite Leader", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkMenaphiteLeader,
	})
	api.OnNpcInteraction("Menaphite Thug", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkThug,
	})
	api.OnNpcInteraction("Bandit", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkBandit,
	})
	api.OnNpcInteraction("Bandit Leader", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkBanditLeader,
	})
	api.OnNpcInteraction("Cowardly Bandit", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkCowardlyBandit,
	})
	api.OnNpcInteraction("Rug Merchant", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkRugMerchant,
	})
	api.OnNpcInteraction("Villager", map[string]plugins.NpcInteractionHandler{
		"Talk-to":    f.talkVillager,
		"Pickpocket": f.pickpocketVillager,
		"Knock-Out":  f.knockOutVillager,
		"Lure":       f.lureVillager,
	})

	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", f.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("player:bootstrap-complete", f.handleBootstrap)
	api.OnCustomEvent("npc-drops:context", f.handleDropContext)

	noted := false
	api.OnItemOnNpc(f.handleItemOnNpc, nil)
	// Named forms first; the id-based handler stays as the
	// fallback for transformed locs whose cache name is
	// not the base one.
	api.OnItemOnObjectNamed("Coins", "Money Pot", f.coinOnMoneyPot, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Red hot sauce", "Trough", f.sauceOnTrough, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Bucket", "Dung", f.bucketOnDung, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Hag's poison", "Table", f.poisonOnTable, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Keys", "Door", f.keysOnMayorDoor, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(f.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(f.handleItemOnItem, nil)
	api.OnObjectInteractionNamed("Cactus", map[string]plugins.ObjectInteractionHandler{
		"Hide-behind": f.hideBehindCactus,
	})
	api.OnObjectInteractionNamed("Study desk", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchMayorDesk,
	})
	api.OnObjectInteractionNamed("Bed", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchMayorBed,
	})
	api.OnObjectInteractionNamed("Landscape", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchMayorLandscape,
	})
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Open": f.openMayorDoor,
	})
	api.OnObjectInteractionNamed("Dung", map[string]plugins.ObjectInteractionHandler{
		"Pick-up": f.pickUpDung,
	})
	api.OnObjectInteraction(f.handleObjectInteraction)
	api.OnItemActionNamed("Oak blackjack", map[string]plugins.ItemActionHandler{
		"Wield": f.wieldBlackjack,
	}, nil)
	api.OnItemActionNamed("Willow blackjack", map[string]plugins.ItemActionHandler{
		"Wield": f.wieldBlackjack,
	}, nil)
	api.OnItemActionNamed("Desert disguise", map[string]plugins.ItemActionHandler{
		"Wear": f.wearDesertDisguise,
	}, nil)
	api.OnItemActionNamed("Snake charm", map[string]plugins.ItemActionHandler{
		"Play": f.playSnakeCharm,
	}, nil)
	api.OnNpcDeath(f.handleNpcDeath)
	api.OnPlayerLogin(f.handleLogin)
	return f
}
