package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Fremennik Trials (FremennikTrials.Quest.js, 2,139
// lines, members). The words come from the "The Fremennik
// Trials" transcript page; this plugin supplies the
// variant selector for Brundt, Manni, Olaf, Lalli, Sigli,
// Sigmund, Swensen, Peer, Thorvald, Askeladden and the
// merchant-chain Fremennik, the prose-condition answers,
// the start hook, the seven trials and the completion.
//
// Stages (varp 347, the real OSRS "VIKING" varp): 1
// started, each completed trial advances a stage up to 7,
// and Brundt's acceptance sets 8 (complete). Per-trial
// progress (0 none / 1 started / 2 done) is kept in the
// persisted "quest.fremennik_trials.trials" attribute
// (three bits per trial), the merchant-chain step in
// "quest.fremennik_trials.merchant" and the small flags
// in "quest.fremennik_trials.flags".
//
// Source: LostCityRS/Content scripts/quests/quest_viking
// (pinned in issue #196). Maze and Seer puzzle:
// https://oldschool.runescape.wiki/w/The_Fremennik_Trials
//
// Gaps (upstream's own, kept): the Koschei fight is a
// plain owner-only spawn — the four-form chain is
// transcript prose answered false, so killing the one
// spawned Koschei completes the Warrior's trial; the
// strange object has no explosion timer; the party
// potion uses the transcript's 250 gp branch. The
// enchanted lyre's teleport is absent upstream (no item
// content claims it), so only Play/Perform on the
// longhall stage is claimed here and a Teleport click
// falls through unhandled, fail-closed. The Rellekka
// shop gates are the separate Shops quest content
// (data/quest-shops.json rows for this quest), not this
// plugin, and stay unported. Go experience is integral,
// so the 2812.4 XP rewards land as 2812 and golden
// wool's 2.5 Crafting XP as 2.

const (
	fremennikPage          = "The Fremennik Trials"
	fremennikVarp          = 347
	fremennikStageStarted  = 1
	fremennikStageComplete = 8
	fremennikVotesRequired = 7
	fremennikStartHook     = "quest:the-fremennik-trials:start"
	fremennikRewardXP      = 2812 // upstream 2812.4, truncated
	goldenWoolXP           = 2    // upstream 2.5, truncated

	fremennikTrialsAttr   = "quest.fremennik_trials.trials"
	fremennikMerchantAttr = "quest.fremennik_trials.merchant"
	fremennikFlagsAttr    = "quest.fremennik_trials.flags"

	// Trial indices, in council order.
	trialReveller  = 0
	trialBard      = 1
	trialMerchant  = 2
	trialNavigator = 3
	trialSeer      = 4
	trialWarrior   = 5
	trialHunter    = 6
)

var fremennikTrialNames = []string{
	"the Reveller's trial",
	"the Bard's trial",
	"the Merchant's trial",
	"the Navigator's trial",
	"the Seer's trial",
	"the Warrior's trial",
	"the Hunter's trial",
}

// Flag bits in fremennikFlagsAttr.
const (
	flagFirecracker = iota
	flagLowAlcohol
	flagSoupRock
	flagSoupCabbage
	flagSoupPotato
	flagSoupOnion
	flagDraugen
	flagNavigator
	flagLowAlcoholBought
	flagSeerRiddle
	flagMuralOldDisk
	flagMuralRedDisk
)

// Merchant-chain steps.
const (
	merchantNone = iota
	merchantStarted
	merchantSailor
	merchantOlaf
	merchantYrsa
	merchantChief
	merchantSigli
	merchantSkulgrimen
	merchantFisherman
	merchantSwensen
	merchantSeer
	merchantThorvald
	merchantManni
	merchantThora
	merchantNote
	merchantCocktail
	merchantToken
	merchantContract
	merchantForecast
	merchantSeamap
	merchantFish
	merchantBowstring
	merchantTracking
	merchantFiscal
	merchantBoots
	merchantBallad
	merchantFlower
)

// NPC ids (NpcIdentifiers, transcribed).
var (
	brundtNPCIDs = map[int]bool{
		8048: true, 8145: true, 8153: true, 8161: true,
		8169: true, 9263: true, 9265: true, 9266: true,
		9267: true, 9268: true, 9278: true, 9279: true,
	}
	olafNPCIDs        = map[int]bool{802: true, 9274: true}
	lalliNPCIDs       = map[int]bool{803: true}
	manniNPCIDs       = map[int]bool{3920: true, 9275: true} // 9275 = Manni the Reveller (rework)
	sigliNPCIDs       = map[int]bool{3924: true}
	sigmundNPCIDs     = map[int]bool{3894: true}
	thorvaldNPCIDs    = map[int]bool{3896: true, 8146: true, 9280: true}
	peerNPCIDs        = map[int]bool{3895: true, 8147: true}
	swensenNPCIDs     = map[int]bool{3925: true, 8148: true}
	askeladdenNPCIDs  = map[int]bool{8402: true, 8403: true, 8404: true, 8405: true}
	thoraNPCIDs       = map[int]bool{3932: true, 9264: true} // 9264 = Thora the Barkeep (rework)
	yrsaNPCIDs        = map[int]bool{3933: true}
	fishermanNPCIDs   = map[int]bool{3934: true}
	skulgrimenNPCIDs  = map[int]bool{3935: true}
	sailorNPCIDs      = map[int]bool{3680: true, 3936: true}
	koscheiNPCIDs     = map[int]bool{3897: true, 3898: true, 3899: true, 3900: true}
	fremennikStallIDs = map[int]bool{4277: true, 4278: true, 4276: true}
	peerLadderIDs     = map[int]bool{4163: true, 4164: true}
	peerTrapdoorIDs   = map[int]bool{4173: true, 4174: true}
)

const (
	councilWorkmanNPCID  = 3921
	poisonSalesmanNPCID  = 4227
	longhallBouncerNPCID = 813
	fossegrimenNPCID     = 808
	draugenNPCID         = 3922
	koscheiSpawnNPCID    = 3897

	swayingTreeObjectID   = 4142
	peerPuzzleFloor       = 2
	mazeEntranceLadderID  = 4158 // LADDER_32
	mazeEscapeLadderID    = 4159 // LADDER_33
	mazeFinishLadderID    = 4160 // LADDER_34
	mazeEscapeRopeID      = 4161
	longhallDoorObjectID  = 4148 // DOOR_118
	peerLeaveDoorID       = 4165 // DOOR_119
	peerLockedDoorID      = 4166 // DOOR_120
	seerScaleChestID      = 4170 // CHEST_33
	unicornsHeadObjectID  = 4181
	peerOpenTrapdoorID    = 4173 // TRAPDOOR_14
	peerClosedTrapdoorID  = 4174 // TRAPDOOR_15
	peerRiddleScriptID    = 110  // sendEnterInputPrompt
	fremennikBladeItemID  = 3757
	beerTankardItemID     = 3803
	kegOfBeerItemID       = 3711
	lowAlcoholKegItemID   = 3712
	strangeObjectItemID   = 3713
	litStrangeObjectID    = 3714
	petRockItemID         = 3695
	branchItemID          = 3692
	unstrungLyreItemID    = 3688
	lyreItemID            = 3689
	enchantedLyreItemID   = 3690
	goldenFleeceItemID    = 3693
	goldenWoolItemID      = 3694
	huntersTalismanID     = 3696 // charged
	huntersTalisman2ID    = 3697 // empty
	exoticFlowerItemID    = 3698
	fremennikBalladItemID = 3699
	sturdyBootsItemID     = 3700
	trackingMapItemID     = 3701
	customBowStringID     = 3702
	unusualFishItemID     = 3703
	seaFishingMapItemID   = 3704
	weatherForecastID     = 3705
	championsTokenID      = 3706
	legendaryCocktailID   = 3707
	fiscalStatementID     = 3708
	promissoryNoteID      = 3709
	warriorsContractID    = 3710
	knifeItemID           = 946
	rawSharkItemID        = 383
	rawMantaRayItemID     = 389
	rawSeaTurtleItemID    = 395
	rawBassItemID         = 363
	potatoItemID          = 1942
	vaseItemID            = 3734 // VASE_2
	vaseOfWaterItemID     = 3735
	frozenVaseItemID      = 3736
	vaseLidItemID         = 3737
	sealedVaseItemID      = 3738
	sealedVaseWaterID     = 3740 // SEALED_VASE_3
	frozenKeyItemID       = 3741
	seersKeyItemID        = 3745
	redHerringItemID      = 3742
	herringItemID         = 347
	oldRedDiskItemID      = 9947
	redDiskItemID         = 3743 // RED_DISK_3
	woodenDiskItemID      = 3744
	stickyRedGoopID       = 3746
	magnetItemID          = 3718 // MAGNET_2
	blueThreadItemID      = 3719
	smallPickItemID       = 3720
	toyShipItemID         = 3721
)

// Peer's house: the map only places the puzzle floor two
// planes up, with no ladder on the intermediate plane, so
// the generic climb handlers refuse them (peerLadderIDs /
// peerTrapdoorIDs above).
//
// The seven cache portal variants follow S-W-E-N-S-E-N;
// the eighth is a dead end.
var fremennikMazePortals = map[int]game.Location{
	4150: {X: 2642, Y: 10016, Z: 0}, // PORTAL
	4151: {X: 2653, Y: 10005, Z: 0}, // PORTAL_29
	4152: {X: 2665, Y: 10016, Z: 0}, // PORTAL_2
	4153: {X: 2630, Y: 10027, Z: 0}, // PORTAL_3
	4154: {X: 2653, Y: 10038, Z: 0}, // PORTAL_4
	4155: {X: 2666, Y: 10027, Z: 0}, // PORTAL_5
	4156: {X: 2665, Y: 10038, Z: 0}, // PORTAL_6
	4157: {X: 2631, Y: 10016, Z: 0}, // PORTAL_7
}

// fremennikDialogueNPCIDs: NPCs whose transcripts this
// plugin owns; dialogue conditions from anyone else are
// not ours.
var fremennikDialogueNPCIDs = func() map[int]bool {
	out := map[int]bool{}
	for _, set := range []map[int]bool{
		brundtNPCIDs, olafNPCIDs, lalliNPCIDs, manniNPCIDs,
		sigmundNPCIDs, sigliNPCIDs, swensenNPCIDs, peerNPCIDs,
		thorvaldNPCIDs, askeladdenNPCIDs, thoraNPCIDs, yrsaNPCIDs,
		fishermanNPCIDs, skulgrimenNPCIDs, sailorNPCIDs,
	} {
		for id := range set {
			out[id] = true
		}
	}
	for _, id := range []int{
		councilWorkmanNPCID, poisonSalesmanNPCID,
		longhallBouncerNPCID, fossegrimenNPCID,
	} {
		out[id] = true
	}
	return out
}()

// Transcript variant slugs (the V table upstream).
const (
	sigmundSlug       = "the-council-members-sigmund-the-merchant-s-small-favour"
	sailorFavorSlug   = sigmundSlug + "-the-sailor-s-favor"
	swensenFavorSlug  = sailorFavorSlug + "-talking-to-swensen-the-navigator"
	vBrundtStart      = "starting-off-talking-to-brundt-the-chieftain"
	vBrundtProgress   = "the-council-members-talking-to-brundt"
	vBrundtPost       = "post-quest-dialogue"
	vBrundtFlower     = sigmundSlug + "-finding-the-unique-flower-s-whereabouts-talking-to-brundt"
	vBrundtSailor     = sailorFavorSlug + "-talking-to-brundt"
	vBrundtMap        = swensenFavorSlug + "-giving-the-map-to-brundt"
	vBrundtMapAgain   = swensenFavorSlug + "-talking-to-brundt-again"
	vRevellerOffer    = "the-council-members-manni-the-reveller"
	vRevellerAgain    = "the-council-members-manni-the-reveller-talking-to-manni-the-reveller-again"
	vRevellerRetry    = "the-council-members-manni-the-reveller-talking-to-manni-the-reveller-again-talking-to-manni-after-the-player-s-loss"
	vRevellerWin      = "the-council-members-creating-a-distraction-talking-to-manni-after-switching-with-the-low-alcohol-beer"
	vRevellerDone     = "the-council-members-subsequent-dialogue-with-manni"
	vOlafOffer        = "the-council-members-olaf-the-bard"
	vOlafAgain        = "the-council-members-olaf-the-bard-talking-to-him-again"
	vOlafDone         = "the-council-members-olaf-the-bard-subsequent-dialogue-with-olaf"
	vLalliFirst       = "the-council-members-olaf-the-bard-talking-to-lalli"
	vLalliRock        = "the-council-members-olaf-the-bard-talking-to-lalli-again-with-the-pet-rock"
	vLalliSoup        = "the-council-members-olaf-the-bard-talking-to-lalli-again-with-the-pet-rock-making-rock-soup-talking-to-lalli-after-making-the-soup"
	vAskeladdenBase   = "the-non-council-members-askeladden"
	vAskeladdenOlaf   = "the-council-members-olaf-the-bard-talking-to-askeladden"
	vAskeladdenOlaf2  = "the-council-members-olaf-the-bard-talking-to-askeladden-talking-to-askeladden-again"
	vSigmundOffer     = sigmundSlug
	vSigmundAgain     = sigmundSlug + "-talking-to-sigmund-again"
	vSigmundFlowers   = sailorFavorSlug + "-giving-the-flowers-to-sigmund"
	vSigmundDone      = sailorFavorSlug + "-subsequent-dialogue-with-sigmund"
	vSigliOffer       = "the-council-members-sigli-the-huntsman"
	vSigliAgain       = "the-council-members-sigli-the-huntsman-talking-to-sigli-again"
	vSigliHuntDone    = "the-council-members-sigli-the-huntsman-talking-to-sigli-after-defeating-the-draugen"
	vSigliDone        = "the-council-members-sigli-the-huntsman-talking-to-sigli-after-defeating-the-draugen-subsequent-dialogue-with-sigli"
	vSigliBow         = sigmundSlug + "-the-sailor-s-favor-finding-sigli-s-bowstring"
	vSwensenOffer     = "the-council-members-swensen-s-trial-talking-to-swensen"
	vSwensenAgain     = "the-council-members-swensen-s-trial-talking-to-swensen-again"
	vSwensenDone      = "the-council-members-swensen-s-trial-talking-to-swensen-again-2"
	vPeerMenu         = "the-council-members-peer-the-seer"
	vPeerTrial        = "the-council-members-peer-the-seer-s-trial"
	vPeerTrialAgain   = "the-council-members-peer-the-seer-s-trial-talking-to-peer-the-seer-again"
	vPeerDone         = "the-council-members-peer-the-seer-s-trial-talking-to-peer-the-seer-again-2"
	vPeerBodyguard    = swensenFavorSlug + "-giving-peer-the-seer-the-bodyguard-contract"
	vThorvaldOffer    = "the-council-members-thorvald-the-warrior"
	vThorvaldAgain    = "the-council-members-thorvald-the-warrior-talking-to-thorvald-again"
	vThorvaldDone     = "the-council-members-peer-the-seer-after-defeating-koschei-talking-to-thorvald"
	vThorvaldBoots    = swensenFavorSlug + "-giving-thorvald-his-token"
	vThorvaldConvince = swensenFavorSlug + "-convincing-thorvald-to-be-a-bodyguard"
	vThorvaldAgain2   = swensenFavorSlug + "-talking-to-thorvald-again-2"
	vBouncerBlessed   = "the-council-members-olaf-the-bard-talking-to-the-longhall-with-the-blessed-lyre"
	vBouncerBackstage = "the-council-members-olaf-the-bard-entering-the-backstage"
	vWorkman          = "the-council-members-talking-to-the-council-workman"
	vWorkmanBeer      = "the-council-members-talking-to-the-council-workman-using-a-normal-beer-or-beer-tankard-on-the-council-workman"
	vPoison           = "the-council-members-talking-to-the-poison-salesman"
	vPoisonAgain      = "the-council-members-talking-to-the-poison-salesman-talking-to-the-poison-salesman-again"
	vFossegrimen      = "the-council-members-olaf-the-bard-talking-to-the-fossegrimen"
)

func flowerAsk(slug string) string {
	return sigmundSlug + "-finding-the-unique-flower-s-whereabouts-talking-to-" + slug
}
func bowAsk(slug string) string {
	return sailorFavorSlug + "-finding-sigli-s-bowstring-talking-to-" + slug
}
func swensenGiving(slug string) string { return swensenFavorSlug + "-giving-" + slug }
func swensenTalk(slug string) string   { return swensenFavorSlug + "-talking-to-" + slug }

// Seer puzzle vessels: item id -> units of water held.
var (
	seerBucketUnits = map[int]int{
		3727: 0, // empty bucket
		3726: 1, // 1/5ths full bucket
		3725: 2, // 2/5ths full bucket
		3724: 3, // 3/5ths full bucket
		3723: 4, // 4/5ths full bucket
		3722: 5, // full bucket
		3728: 0, // frozen bucket
	}
	seerJugUnits = map[int]int{
		3732: 0, // empty jug
		3731: 1, // 1/3rds full jug
		3730: 2, // 2/3rds full jug
		3729: 3, // full jug
		3733: 0, // frozen jug
	}
	seerBucketByUnits = []int{3727, 3726, 3725, 3724, 3723, 3722}
	seerJugByUnits    = []int{3732, 3731, 3730, 3729}
)

const (
	emptyBucketItemID  = 3727
	fullBucketItemID   = 3722
	fourFifthsBucketID = 3723
	frozenBucketItemID = 3728
	emptyJugItemID     = 3732
	fullJugItemID      = 3729
	frozenJugItemID    = 3733
)

var worthyFishIDs = []int{rawSharkItemID, rawMantaRayItemID, rawSeaTurtleItemID}

type fremennikTrials struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (f *fremennikTrials) trialState(p *game.Player, index int) int {
	return (p81Attr(p, fremennikTrialsAttr) >> (index * 3)) & 0x7
}

func (f *fremennikTrials) setTrialState(p *game.Player, index, value int) {
	shift := index * 3
	current := p81Attr(p, fremennikTrialsAttr)
	next := (current &^ (0x7 << shift)) | ((value & 0x7) << shift)
	p.SetAttribute(fremennikTrialsAttr, next)
}

func (f *fremennikTrials) merchantStep(p *game.Player) int {
	return p81Attr(p, fremennikMerchantAttr)
}

func (f *fremennikTrials) setMerchantStep(p *game.Player, value int) {
	p.SetAttribute(fremennikMerchantAttr, value)
}

func (f *fremennikTrials) flag(p *game.Player, bit int) bool {
	return (p81Attr(p, fremennikFlagsAttr)>>bit)&1 == 1
}

func (f *fremennikTrials) setFlag(p *game.Player, bit int, on bool) {
	current := p81Attr(p, fremennikFlagsAttr)
	next := current &^ (1 << bit)
	if on {
		next = current | (1 << bit)
	}
	p.SetAttribute(fremennikFlagsAttr, next)
}

func (f *fremennikTrials) votesFor(p *game.Player) int {
	count := 0
	for index := 0; index <= trialHunter; index++ {
		if f.trialState(p, index) == 2 {
			count++
		}
	}
	return count
}

func (f *fremennikTrials) soupDone(p *game.Player) bool {
	return f.flag(p, flagSoupRock) && f.flag(p, flagSoupCabbage) &&
		f.flag(p, flagSoupPotato) && f.flag(p, flagSoupOnion)
}

func (f *fremennikTrials) completeTrial(p *game.Player, index int) {
	if f.trialState(p, index) == 2 {
		return
	}
	f.setTrialState(p, index, 2)
	stage := f.quest.GetStage(p)
	if stage < fremennikStageComplete-1 {
		f.quest.SetStage(p, stage+1)
	} else if sender := questSenderOf(p); sender != nil {
		sender.SendVarp(fremennikVarp, f.nativeProgress(stage, p))
	}
	p.SendMessage("Congratulations! You have completed " + fremennikTrialNames[index] + ".")
}

func fremennikInBox(p *game.Player, minX, maxX, minY, maxY int) bool {
	loc := p.Location()
	return loc.X >= minX && loc.X <= maxX && loc.Y >= minY && loc.Y <= maxY
}

func fremennikInRellekka(p *game.Player) bool {
	return fremennikInBox(p, 2590, 2760, 3610, 3710)
}

func fremennikOnLonghallStage(p *game.Player) bool {
	return p.Location().Z == 0 && fremennikInBox(p, 2655, 2662, 3683, 3685)
}

func fremennikInPeerHouse(p *game.Player) bool {
	return fremennikInBox(p, 2624, 2648, 3658, 3680)
}

func fremennikCarryingAnything(p *game.Player) bool {
	return (p.Inventory() != nil && len(p.Inventory().GetValidItems()) > 0) ||
		(p.Equipment() != nil && len(p.Equipment().GetValidItems()) > 0)
}

func fremennikInTrollCave(p *game.Player) bool {
	return fremennikInBox(p, 2755, 2790, 3605, 3640)
}

func fremennikHasLevel99(p *game.Player) bool {
	for skill := 0; skill < game.SkillCount; skill++ {
		if p.Skills().CurrentLevel(skill) >= 99 {
			return true
		}
	}
	return false
}

func (f *fremennikTrials) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= fremennikStageComplete {
		return []string{
			"<str>I made my way to Rellekka and passed the trials of the</str>",
			"<str>Fremennik, earning seven council votes and a new name.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Brundt the Chieftain</col>",
			"in the <col=800000>Rellekka Longhall</col>.",
			"",
			"I may need 40 Woodcutting, 40 Crafting and 25 Fletching",
			"to make the lyre, and the courage to fight unarmed.",
		}
	}
	lines := []string{
		"I have " + itoa(f.votesFor(p)) + " of the " +
			itoa(fremennikVotesRequired) + " council votes I need.",
		"",
	}
	labels := [][2]string{
		{"the Reveller", "defeat Manni in a drinking contest"},
		{"the Bard", "make and play a lyre in the longhall"},
		{"the Merchant", "run Sigmund's trading errand"},
		{"the Navigator", "pass Swensen's maze"},
		{"the Seer", "solve Peer's house puzzle"},
		{"the Warrior", "face Koschei unarmed"},
		{"the Hunter", "track and defeat the Draugen"},
	}
	for index, label := range labels {
		switch f.trialState(p, index) {
		case 2:
			lines = append(lines, "<str>"+label[0]+": vote earned.</str>")
		case 1:
			lines = append(lines, label[0]+": I must "+label[1]+".")
		default:
			lines = append(lines, label[0]+": I have not started this trial.")
		}
	}
	return lines
}

func fremennikReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	for _, skill := range []int{
		game.SkillAgility, game.SkillAttack, game.SkillCrafting,
		game.SkillDefence, game.SkillFishing, game.SkillFletching,
		game.SkillHitpoints, game.SkillStrength, game.SkillThieving,
		game.SkillWoodcutting,
	} {
		p.Skills().AddExperiences(skill, fremennikRewardXP)
	}
}

// nativeProgress: viking 1..7 are trials, 8 awaits
// Brundt, and the cache completes at 10. Saved stage 7
// was capped before the seventh vote; its durable trial
// bits disambiguate it.
func (f *fremennikTrials) nativeProgress(stage int, p *game.Player) int {
	if stage >= fremennikStageComplete {
		return 10
	}
	if stage <= 0 {
		return 0
	}
	votes := 1 + f.votesFor(p)
	if votes > 8 {
		votes = 8
	}
	if stage > votes {
		return stage
	}
	return votes
}

// ---- variant selectors ----

func (f *fremennikTrials) brundtVariant(p *game.Player, stage int) string {
	if stage >= fremennikStageComplete {
		return vBrundtPost
	}
	if stage <= 0 {
		return vBrundtStart
	}
	if f.votesFor(p) >= fremennikVotesRequired || f.trialState(p, trialMerchant) == 2 {
		return vBrundtProgress
	}
	step := f.merchantStep(p)
	if step >= merchantTracking && p81Has(p, trackingMapItemID, 1) {
		return vBrundtMap
	}
	if p81Has(p, fiscalStatementID, 1) || step >= merchantFiscal {
		return vBrundtMapAgain
	}
	if step == merchantYrsa {
		f.setMerchantStep(p, merchantChief)
	}
	if step >= merchantYrsa {
		return vBrundtSailor
	}
	if step >= merchantStarted {
		return vBrundtFlower
	}
	return vBrundtProgress
}

func (f *fremennikTrials) olafVariant(p *game.Player, stage int) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, sturdyBootsItemID, 1) {
		return swensenGiving("the-boots-to-olaf")
	}
	if merchantActive && step == merchantSailor {
		f.setMerchantStep(p, merchantOlaf)
	}
	if merchantActive && step >= merchantBallad {
		return swensenTalk("olaf-again")
	}
	if merchantActive && step >= merchantBowstring {
		return bowAsk("olaf")
	}
	// He keeps asking for boots until he has them. The step moves when this variant is
	// picked, so a closed menu or "Ask about becoming a Fremennik" must not lose it.
	if merchantActive && step >= merchantSailor {
		return sailorFavorSlug + "-talking-to-olaf-the-bard"
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("olaf")
	}
	if f.trialState(p, trialBard) == 2 {
		return vOlafDone
	}
	if stage >= fremennikStageStarted {
		if f.trialState(p, trialBard) >= 1 {
			return vOlafAgain
		}
		return vOlafOffer
	}
	return ""
}

func (f *fremennikTrials) lalliVariant(p *game.Player) string {
	if f.trialState(p, trialBard) == 2 || f.soupDone(p) {
		return vLalliSoup
	}
	if f.trialState(p, trialBard) >= 1 && p81Has(p, petRockItemID, 1) {
		return vLalliRock
	}
	return vLalliFirst
}

// askeladdenTrialVariant is Askeladden's own talk: the
// pet rock once Olaf's trial is under way.
func (f *fremennikTrials) askeladdenTrialVariant(p *game.Player) string {
	if f.trialState(p, trialBard) < 1 {
		return vAskeladdenBase
	}
	if p81Has(p, petRockItemID, 1) {
		return vAskeladdenOlaf2
	}
	return vAskeladdenOlaf
}

func (f *fremennikTrials) askeladdenVariant(p *game.Player) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && step == merchantThora {
		return swensenTalk("askeladden")
	}
	if merchantActive && step >= merchantBowstring {
		return bowAsk("askeladden")
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("askeladden")
	}
	return f.askeladdenTrialVariant(p)
}

func (f *fremennikTrials) manniVariant(p *game.Player, stage int) string {
	state := f.trialState(p, trialReveller)
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, legendaryCocktailID, 1) {
		return swensenGiving("manni-his-legendary-cocktail")
	}
	if merchantActive && step == merchantThorvald {
		f.setMerchantStep(p, merchantManni)
		return swensenTalk("manni-the-reveller")
	}
	if merchantActive && step >= merchantCocktail {
		return swensenTalk("manni-again-2")
	}
	if merchantActive && step >= merchantManni {
		return swensenTalk("manni-again")
	}
	if merchantActive && step >= merchantBowstring {
		return bowAsk("manni")
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("manni")
	}
	if state == 2 {
		return vRevellerDone
	}
	if stage >= fremennikStageStarted {
		if state == 0 {
			return vRevellerOffer
		}
		if f.flag(p, flagLowAlcohol) && p81Has(p, kegOfBeerItemID, 1) {
			return vRevellerWin
		}
		if p81Has(p, kegOfBeerItemID, 1) {
			return vRevellerAgain
		}
		return vRevellerRetry
	}
	return ""
}

func (f *fremennikTrials) sigmundVariant(p *game.Player, stage int) string {
	if f.trialState(p, trialMerchant) == 2 {
		return vSigmundDone
	}
	if p81Has(p, exoticFlowerItemID, 1) {
		return vSigmundFlowers
	}
	if stage >= fremennikStageStarted && f.merchantStep(p) == merchantNone {
		return vSigmundOffer
	}
	return vSigmundAgain
}

func (f *fremennikTrials) sigliVariant(p *game.Player, stage int) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, customBowStringID, 1) {
		return swensenGiving("the-bowstring-to-sigli")
	}
	if merchantActive && step == merchantChief {
		f.setMerchantStep(p, merchantSigli)
	}
	if merchantActive && step >= merchantTracking {
		return swensenTalk("sigli-again")
	}
	if merchantActive && step >= merchantChief {
		return vSigliBow
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("sigli")
	}
	if f.trialState(p, trialHunter) == 2 {
		return vSigliDone
	}
	if f.trialState(p, trialHunter) == 1 {
		if f.flag(p, flagDraugen) {
			return vSigliHuntDone
		}
		return vSigliAgain
	}
	if stage >= fremennikStageStarted {
		return vSigliOffer
	}
	return ""
}

func (f *fremennikTrials) swensenVariant(p *game.Player, stage int) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, weatherForecastID, 1) {
		return swensenGiving("swensen-the-forecast")
	}
	if merchantActive && step == merchantFisherman {
		f.setMerchantStep(p, merchantSwensen)
		return swensenFavorSlug
	}
	if merchantActive && step >= merchantSwensen {
		return swensenTalk("swensen-again")
	}
	if merchantActive && step >= merchantStarted {
		return swensenFavorSlug
	}
	if f.trialState(p, trialNavigator) == 2 {
		return vSwensenDone
	}
	if stage >= fremennikStageStarted {
		if f.trialState(p, trialNavigator) == 1 {
			return vSwensenAgain
		}
		return vSwensenOffer
	}
	return ""
}

func (f *fremennikTrials) peerVariant(p *game.Player, stage int) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, warriorsContractID, 1) {
		return vPeerBodyguard
	}
	if merchantActive && step == merchantSwensen {
		f.setMerchantStep(p, merchantSeer)
		return swensenFavorSlug + "-peer-the-seer-s-favour"
	}
	if merchantActive && step >= merchantSeer {
		return swensenTalk("peer-the-seer-again")
	}
	if merchantActive && step >= merchantBowstring && step < merchantSwensen {
		return bowAsk("peer-the-seer")
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("peer-the-seer")
	}
	if f.trialState(p, trialSeer) == 2 {
		return vPeerDone
	}
	if stage >= fremennikStageStarted {
		if f.trialState(p, trialSeer) == 1 {
			return vPeerTrialAgain
		}
		return vPeerMenu
	}
	return ""
}

func (f *fremennikTrials) thorvaldVariant(p *game.Player, stage int) string {
	merchantActive := f.trialState(p, trialMerchant) != 2
	step := f.merchantStep(p)
	if merchantActive && p81Has(p, championsTokenID, 1) {
		return vThorvaldBoots
	}
	if merchantActive && step == merchantSeer {
		f.setMerchantStep(p, merchantThorvald)
		return vThorvaldConvince
	}
	if merchantActive && step >= merchantThorvald {
		return vThorvaldAgain2
	}
	if merchantActive && step >= merchantBowstring {
		return bowAsk("thorvald")
	}
	if merchantActive && step >= merchantStarted {
		return flowerAsk("thorvald")
	}
	if f.trialState(p, trialWarrior) == 2 {
		return vThorvaldDone
	}
	if stage >= fremennikStageStarted {
		if f.trialState(p, trialWarrior) == 1 {
			return vThorvaldAgain
		}
		return vThorvaldOffer
	}
	return ""
}

func (f *fremennikTrials) thoraVariant(p *game.Player) string {
	step := f.merchantStep(p)
	if p81Has(p, promissoryNoteID, 1) {
		return swensenFavorSlug + "-getting-thora-s-legendary-cocktail"
	}
	if step >= merchantCocktail {
		return swensenTalk("thora-again-2")
	}
	if step == merchantManni {
		f.setMerchantStep(p, merchantThora)
		return swensenTalk("thora")
	}
	if step >= merchantThora || step >= merchantBowstring {
		return swensenTalk("thora-again")
	}
	if step >= merchantStarted {
		return swensenTalk("thora")
	}
	return "the-non-council-members-thora-the-barkeep"
}

func (f *fremennikTrials) yrsaVariant(p *game.Player) string {
	if p81Has(p, fiscalStatementID, 1) {
		return swensenGiving("the-fiscal-statement-to-yrsa")
	}
	step := f.merchantStep(p)
	if step == merchantOlaf {
		f.setMerchantStep(p, merchantYrsa)
		return sailorFavorSlug + "-talking-to-yrsa"
	}
	if step >= merchantBowstring {
		return bowAsk("yrsa")
	}
	if step >= merchantStarted {
		return sailorFavorSlug + "-talking-to-yrsa-talking-to-yrsa-again"
	}
	return ""
}

func (f *fremennikTrials) fishermanVariant(p *game.Player) string {
	if p81Has(p, seaFishingMapItemID, 1) {
		return swensenGiving("the-fisherman-the-map")
	}
	step := f.merchantStep(p)
	if step == merchantSkulgrimen {
		f.setMerchantStep(p, merchantFisherman)
		return sailorFavorSlug + "-talking-to-the-fisherman"
	}
	if step >= merchantBowstring {
		return bowAsk("the-fisherman")
	}
	if step >= merchantFisherman {
		return sailorFavorSlug + "-talking-to-the-fisherman-talking-to-the-fisherman-again"
	}
	if step >= merchantStarted {
		return flowerAsk("the-fisherman")
	}
	return "the-non-council-members-fisherman"
}

func (f *fremennikTrials) skulgrimenVariant(p *game.Player) string {
	if p81Has(p, unusualFishItemID, 1) {
		return swensenGiving("the-fish-to-skulgrimen")
	}
	step := f.merchantStep(p)
	if step == merchantSigli {
		f.setMerchantStep(p, merchantSkulgrimen)
		return bowAsk("skulgrimen")
	}
	if step >= merchantSkulgrimen {
		return bowAsk("skulgrimen-again")
	}
	if step >= merchantStarted {
		return flowerAsk("skulgrimen")
	}
	return "the-non-council-members-skulgrimen"
}

func (f *fremennikTrials) sailorVariant(p *game.Player) string {
	if f.quest.GetStage(p) < fremennikStageStarted || f.quest.IsComplete(p) {
		return ""
	}
	step := f.merchantStep(p)
	if p81Has(p, fremennikBalladItemID, 1) {
		return swensenGiving("the-ballad-to-the-sailor")
	}
	if step == merchantStarted {
		f.setMerchantStep(p, merchantSailor)
		return sailorFavorSlug + "-talking-to-the-sailor"
	}
	if step >= merchantBowstring {
		return bowAsk("the-sailor")
	}
	if step >= merchantBallad {
		return swensenTalk("the-sailor-again")
	}
	return sailorFavorSlug + "-talking-to-the-sailor"
}

func (f *fremennikTrials) poisonVariant(p *game.Player, stage int) string {
	if stage < fremennikStageStarted {
		return ""
	}
	if f.flag(p, flagLowAlcoholBought) {
		return vPoisonAgain
	}
	return vPoison
}

func (f *fremennikTrials) bouncerVariant(p *game.Player, stage int) string {
	if p81Has(p, enchantedLyreItemID, 1) {
		return vBouncerBlessed
	}
	if f.trialState(p, trialBard) == 2 || stage >= fremennikStageComplete {
		return vBouncerBackstage
	}
	return ""
}

func (f *fremennikTrials) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := f.quest.GetStage(p)
	variant := ""
	switch {
	case brundtNPCIDs[npcID]:
		variant = f.brundtVariant(p, stage)
	case olafNPCIDs[npcID]:
		variant = f.olafVariant(p, stage)
	case lalliNPCIDs[npcID]:
		variant = f.lalliVariant(p)
	case manniNPCIDs[npcID]:
		variant = f.manniVariant(p, stage)
	case sigmundNPCIDs[npcID]:
		variant = f.sigmundVariant(p, stage)
	case sigliNPCIDs[npcID]:
		variant = f.sigliVariant(p, stage)
	case swensenNPCIDs[npcID]:
		variant = f.swensenVariant(p, stage)
	case peerNPCIDs[npcID]:
		variant = f.peerVariant(p, stage)
	case thorvaldNPCIDs[npcID]:
		variant = f.thorvaldVariant(p, stage)
	case askeladdenNPCIDs[npcID]:
		variant = f.askeladdenVariant(p)
	case thoraNPCIDs[npcID]:
		variant = f.thoraVariant(p)
	case yrsaNPCIDs[npcID]:
		variant = f.yrsaVariant(p)
	case fishermanNPCIDs[npcID]:
		variant = f.fishermanVariant(p)
	case skulgrimenNPCIDs[npcID]:
		variant = f.skulgrimenVariant(p)
	case sailorNPCIDs[npcID]:
		variant = f.sailorVariant(p)
	case npcID == councilWorkmanNPCID:
		if stage >= fremennikStageStarted {
			variant = vWorkman
		}
	case npcID == poisonSalesmanNPCID:
		variant = f.poisonVariant(p, stage)
	case npcID == longhallBouncerNPCID:
		variant = f.bouncerVariant(p, stage)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(fremennikPage, variant)
}

// answerCondition answers the transcript's prose
// conditions for this quest's NPCs, in upstream's order
// (first match wins).
func (f *fremennikTrials) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !fremennikDialogueNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if value == "" {
		return nil
	}
	has := func(itemID, amount int) bool { return p81Has(p, itemID, amount) }
	free := p81FreeSlots(p)
	coins := 0
	if p.Inventory() != nil {
		coins = p.Inventory().GetAmount(coinsItemID)
	}
	votes := f.votesFor(p)
	skill := func(id int) int { return p.Skills().CurrentLevel(id) }
	contains := func(s string) bool { return strings.Contains(value, s) }

	switch {
	case contains("missing at least one requirement"):
		return p81Answer(skill(game.SkillWoodcutting) < 40 ||
			skill(game.SkillCrafting) < 40 || skill(game.SkillFletching) < 25)
	case contains("does not already have the tankard and/or beer tankard"):
		return p81Answer(!has(beerTankardItemID, 1))
	case contains("does not have the beer tankards"):
		return p81Answer(!has(beerTankardItemID, 1))
	case contains("has the beer tankards"):
		return p81Answer(has(beerTankardItemID, 1))
	case contains("does not have a keg of beer"):
		return p81Answer(!has(kegOfBeerItemID, 1))
	case contains("has a regular keg of beer"):
		return p81Answer(has(kegOfBeerItemID, 1) && !f.flag(p, flagLowAlcohol))
	case contains("does not have 250 gp"):
		return p81Answer(coins < 250)
	case contains("has 250 gp"):
		return p81Answer(coins >= 250)
	case contains("does not have 5,000 gp"):
		return p81Answer(coins < 5000)
	case contains("has 5,000 gp"):
		return p81Answer(coins >= 5000)
	case contains("inventory is full"):
		return p81Answer(free <= 0)
	case contains("does not have inventory space") ||
		contains("no inventory space") || contains("not have inventory space"):
		return p81Answer(free <= 0)
	case contains("has inventory space"):
		return p81Answer(free > 0)
	case contains("does not have the pet rock"):
		return p81Answer(!has(petRockItemID, 1))
	case contains("has the pet rock"):
		return p81Answer(has(petRockItemID, 1))
	case contains("done adding the vegetables"):
		return p81Answer(f.soupDone(p))
	case contains("adds anything other than rock"):
		return p81Answer(false)
	case contains("adds a pet rock") || contains("adds vegetable"):
		return p81Answer(false)
	case contains("attempts to cut a swaying tree"):
		return p81Answer(false)
	case contains("uses a knife on the branch"):
		return p81Answer(false)
	case contains("uses a ball of wool to string the lyre"):
		return p81Answer(false)
	case contains("does not have the golden fleece"):
		return p81Answer(!has(goldenFleeceItemID, 1))
	case contains("already has golden fleece"):
		return p81Answer(has(goldenFleeceItemID, 1))
	case contains("unspun golden fleece or a regular ball of wool on the unstrung lyre"):
		return p81Answer(false)
	case contains("spinning wheel at rellekka"):
		return p81Answer(has(goldenFleeceItemID, 1) && fremennikInRellekka(p))
	case contains("spinning wheel anywhere else"):
		return p81Answer(has(goldenFleeceItemID, 1) && !fremennikInRellekka(p))
	case contains("without 25 fletching"):
		return p81Answer(skill(game.SkillFletching) < 25)
	case contains("with 25 fletching"):
		return p81Answer(skill(game.SkillFletching) >= 25)
	case contains("attempts to play the lyre"):
		return p81Answer(false)
	case contains("does not have a raw shark"):
		return p81Answer(!has(rawSharkItemID, 1))
	case contains("has a raw shark"):
		return p81Answer(has(rawSharkItemID, 1))
	case contains("does not have a raw manta ray"):
		return p81Answer(!has(rawMantaRayItemID, 1))
	case contains("has a manta ray"):
		return p81Answer(has(rawMantaRayItemID, 1))
	case contains("does not have a raw sea turtle"):
		return p81Answer(!has(rawSeaTurtleItemID, 1))
	case contains("has a raw sea turtle"):
		return p81Answer(has(rawSeaTurtleItemID, 1))
	case contains("does not have a raw bass"):
		return p81Answer(!has(rawBassItemID, 1))
	case contains("has a raw bass"):
		return p81Answer(has(rawBassItemID, 1))
	case contains("deposits a raw fish"):
		for _, fish := range worthyFishIDs {
			if has(fish, 1) {
				return p81Answer(true)
			}
		}
		return p81Answer(false)
	case contains("champions guild"):
		return p81Answer(false)
	case contains("heroes' guild") || contains("heroes guild"):
		return p81Answer(false)
	case contains("legends' guild") || contains("legends guild"):
		return p81Answer(false)
	case contains("level 99 in any skill"):
		return p81Answer(fremennikHasLevel99(p))
	case contains("doesn't have any achievements"):
		return p81Answer(!fremennikHasLevel99(p))
	case contains("does not have a talisman"):
		return p81Answer(!has(huntersTalismanID, 1) && !has(huntersTalisman2ID, 1))
	case contains("has the talisman"):
		return p81Answer(has(huntersTalismanID, 1) || has(huntersTalisman2ID, 1))
	case contains("draugen is defeated"):
		return p81Answer(f.flag(p, flagDraugen))
	case contains("locate feature"):
		return p81Answer(false)
	case contains("draugen moves"):
		return p81Answer(false)
	case contains("3 tiles near the draugen"):
		return p81Answer(false)
	case contains("of the draugen"):
		return p81Answer(false)
	case contains("sigmund other types of flowers"):
		return p81Answer(false)
	case contains("ballad on the ice queen"):
		return p81Answer(false)
	case contains("raw sardine on thorvald"):
		return p81Answer(false)
	case contains("bank is full") || contains("unbankable"):
		return p81Answer(false)
	case contains("bank is not full"):
		return p81Answer(true)
	case contains("4th form"):
		return p81Answer(false)
	case contains("in 10 minutes"):
		return p81Answer(false)
	case contains("manages to defeat koschei"):
		return p81Answer(false)
	case contains("does not manage to defeat"):
		return p81Answer(false)
	case contains("wield the blade"):
		return p81Answer(false)
	case contains("has any weapons or armour"):
		return p81Answer(false)
	case contains("does not have any weapons or armour"):
		return p81Answer(true)
	case contains("enters the arena"):
		return p81Answer(false)
	case contains("another player's koschei"):
		return p81Answer(false)
	case contains("prayer potion") || contains("nearly dead") || contains("phase"):
		return p81Answer(false)
	case contains("does not have any items in their inventory"):
		return p81Answer(!fremennikCarryingAnything(p))
	case contains("has items in their inventory"):
		return p81Answer(fremennikCarryingAnything(p))
	case contains("peer the seer's house on the east side"):
		return p81Answer(false)
	case contains("peer the seer's house on the west side"):
		return p81Answer(false)
	case contains("fails to solve the puzzle"):
		return p81Answer(false)
	case contains("solves the riddle"):
		return p81Answer(f.flag(p, flagSeerRiddle))
	case contains("enters the wrong code"):
		return p81Answer(false)
	case contains("enters the correct code"):
		return p81Answer(f.flag(p, flagSeerRiddle))
	case contains("enters the door and attempts to leave"):
		return p81Answer(false)
	case contains("presses continue") || contains("clicks anywhere else"):
		return p81Answer(false)
	case contains("trapdoors") || contains("climbs down the ladder"):
		return p81Answer(false)
	case contains("escape rope") || contains("climbs up the stairs"):
		return p81Answer(false)
	case contains("climb down into the maze again"):
		return p81Answer(false)
	case contains("has not gotten only one vote"):
		return p81Answer(votes == 1)
	case contains("has gotten 2-6 votes"):
		return p81Answer(votes >= 2 && votes <= 6)
	case contains("has gotten all 7 votes"):
		return p81Answer(votes >= fremennikVotesRequired)
	case contains("did not receive the money"):
		return p81Answer(!f.flag(p, flagLowAlcoholBought))
	case contains("free-to-play world"):
		return p81Answer(false)
	case contains("members' world"):
		return p81Answer(true)
	}
	for _, prefix := range []string{
		"if the player uses", "if the player searches",
		"if the player shakes", "if the player studies",
		"if the player places", "if the player adds",
		"if the player enters", "if the player climbs",
		"if the player leaves", "if the player tries",
	} {
		if strings.HasPrefix(value, prefix) {
			return p81Answer(false)
		}
	}
	return nil
}

// ---- dialogue events ----

func (f *fremennikTrials) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !brundtNPCIDs[event.NPCID] || event.Hook != fremennikStartHook {
		return
	}
	if f.quest.GetStage(event.Player) < fremennikStageStarted {
		f.quest.SetStage(event.Player, fremennikStageStarted)
	}
}

func (f *fremennikTrials) spawnKoschei(p *game.Player) {
	loc := p.Location()
	if npc := p81SpawnOwner(f.api, koscheiSpawnNPCID,
		game.Location{X: loc.X, Y: loc.Y + 1, Z: loc.Z}, p); npc != nil {
		npc.SetSkipDefaultRespawn(true)
	}
	p.SendMessage("Koschei the deathless steps forward. Fight him unarmed!")
}

// trialOfferVariant is the trial-acceptance dialogue for
// a council member. The transcript dump lost the wiki
// jump targets for the "Ask about becoming a Fremennik"
// option, so the option is replayed through the member's
// own trial variant instead.
func (f *fremennikTrials) trialOfferVariant(p *game.Player, npcID int) string {
	switch {
	case olafNPCIDs[npcID]:
		switch f.trialState(p, trialBard) {
		case 2:
			return vOlafDone
		case 1:
			return vOlafAgain
		}
		return vOlafOffer
	case peerNPCIDs[npcID]:
		switch f.trialState(p, trialSeer) {
		case 2:
			return vPeerDone
		case 1:
			return vPeerTrialAgain
		}
		return vPeerTrial
	case swensenNPCIDs[npcID]:
		switch f.trialState(p, trialNavigator) {
		case 2:
			return vSwensenDone
		case 1:
			return vSwensenAgain
		}
		return vSwensenOffer
	case thorvaldNPCIDs[npcID]:
		return vThorvaldOffer
	case sigliNPCIDs[npcID]:
		return vSigliOffer
	case manniNPCIDs[npcID]:
		return vRevellerOffer
	case askeladdenNPCIDs[npcID]:
		return f.askeladdenTrialVariant(p)
	}
	return ""
}

func (f *fremennikTrials) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	text := strings.ToLower(strings.TrimSpace(event.Option))
	if strings.HasPrefix(text, "ask about becoming a fremennik") {
		offer := f.trialOfferVariant(p, npcID)
		if offer != "" && f.quest.GetStage(p) >= fremennikStageStarted {
			// Let the option's dead branch close the chatbox first, then replay.
			scheduleLater(f.rt, 1, func() {
				if !p.IsRegistered() {
					return
				}
				f.rt.startTranscript(p, npcID, fremennikPage, offer, event.NPC)
			})
		}
		return
	}
	if text != "yes" && text != "yes." {
		return
	}
	if f.quest.GetStage(p) < fremennikStageStarted {
		return
	}
	if sigmundNPCIDs[npcID] && f.merchantStep(p) == merchantNone {
		f.setMerchantStep(p, merchantStarted)
		return
	}
	if olafNPCIDs[npcID] && f.trialState(p, trialBard) == 0 {
		f.setTrialState(p, trialBard, 1)
	}
	if swensenNPCIDs[npcID] && f.trialState(p, trialNavigator) == 0 {
		f.setTrialState(p, trialNavigator, 1)
	}
	if peerNPCIDs[npcID] && f.trialState(p, trialSeer) == 0 {
		f.setTrialState(p, trialSeer, 1)
	}
	if thorvaldNPCIDs[npcID] && f.trialState(p, trialWarrior) == 0 {
		f.setTrialState(p, trialWarrior, 1)
		f.spawnKoschei(p)
	}
}

func (f *fremennikTrials) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "KniVWy":
		if f.quest.GetStage(p) < fremennikStageStarted {
			return
		}
		if f.trialState(p, trialReveller) == 0 {
			f.setTrialState(p, trialReveller, 1)
		}
		f.giveRevellerKit(p)
	case "TneElg", "nHsqoq":
		if f.trialState(p, trialReveller) != 1 {
			return
		}
		f.giveRevellerKit(p)
	case "LZ_wQa", "D4d-wQ":
		if f.trialState(p, trialHunter) == 0 {
			f.setTrialState(p, trialHunter, 1)
		}
		if event.StepID == "LZ_wQa" && !p81Has(p, huntersTalismanID, 1) &&
			!p81Has(p, huntersTalisman2ID, 1) {
			p81Give(p, huntersTalisman2ID, 1)
		}
	}
}

func (f *fremennikTrials) giveRevellerKit(p *game.Player) {
	if !p81Has(p, beerTankardItemID, 1) {
		p81Give(p, beerTankardItemID, 1)
	}
	if !p81Has(p, kegOfBeerItemID, 1) && !f.flag(p, flagLowAlcohol) {
		p81Give(p, kegOfBeerItemID, 1)
		p.SendMessage("You take a keg of beer from the table near the bar.")
	}
}

// peerBankMenu finds the first-talk menu holding Peer's
// bank spell (its "Yes" runs deposit step -sJh9n).
func peerBankMenu(steps []definition.DialogueStep) []definition.DialogueStep {
	for i := range steps {
		step := steps[i]
		for _, option := range step.Options {
			for _, entry := range option.Steps {
				if entry.ID == "-sJh9n" {
					return []definition.DialogueStep{step}
				}
			}
		}
		for _, option := range step.Options {
			if found := peerBankMenu(option.Steps); found != nil {
				return found
			}
		}
	}
	return nil
}

var (
	sigmundCompleteLine = regexp.MustCompile(`(?i)incredible! your merchanting skills`)
	peerBankOfferLine   = regexp.MustCompile(`(?i)perform this small spell upon you`)
)

func (f *fremennikTrials) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	f.offerPeerBankAgain(event)
	if event.NPCID != 3894 { // SIGMUND_THE_MERCHANT
		return
	}
	if !sigmundCompleteLine.MatchString(event.Text) {
		return
	}
	p := event.Player
	if !p81Has(p, exoticFlowerItemID, 1) || f.trialState(p, trialMerchant) == 2 {
		return
	}
	p81Delete(p, exoticFlowerItemID, 1)
	f.completeTrial(p, trialMerchant)
}

// offerPeerBankAgain: talking to Peer again while
// carrying items: the dump lost the targets of the
// offer's Yes/No ({{tact|above}}, Peer's first-talk bank
// menu), so they fell back to Brundt's unrelated "Yes"/
// "No" and never banked anything. Replay that menu after
// the offer line.
func (f *fremennikTrials) offerPeerBankAgain(event *game.NpcDialogueLineEvent) {
	if !peerNPCIDs[event.NPCID] || !peerBankOfferLine.MatchString(event.Text) {
		return
	}
	p, npcID := event.Player, event.NPCID
	event.After = func() {
		f.rt.startTranscriptSelect(p, npcID, fremennikPage, vPeerTrial, event.NPC, peerBankMenu)
	}
}

// merchantActionTrade is one dialogue-action merchant
// exchange: held input and no output yet.
func (f *fremennikTrials) merchantActionTrade(p *game.Player, inputID, outputID, nextStep int) {
	if p81Has(p, inputID, 1) && !p81Has(p, outputID, 1) {
		p81Delete(p, inputID, 1)
		p81Give(p, outputID, 1)
		f.setMerchantStep(p, nextStep)
	}
}

func (f *fremennikTrials) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "-sJh9n", "-rbFGl":
		if !peerNPCIDs[event.NPCID] {
			return
		}
		game.BankDepositItems(p, p.Inventory(), true)
		game.BankDepositItems(p, p.Equipment(), true)
	case "Y--9Gn":
		if !p81Has(p, strangeObjectItemID, 1) && !p81Has(p, litStrangeObjectID, 1) {
			p81Give(p, strangeObjectItemID, 1)
		}
	case "PkDa1o":
		if p81Has(p, coinsItemID, 250) && !p81Has(p, lowAlcoholKegItemID, 1) {
			p81Delete(p, coinsItemID, 250)
			p81Give(p, lowAlcoholKegItemID, 1)
			f.setFlag(p, flagLowAlcoholBought, true)
		}
	case "rXjJ1K", "vLCBvq":
		if !p81Has(p, petRockItemID, 1) {
			p81Give(p, petRockItemID, 1)
		}
	case "-ZyXnW":
		if !p81Has(p, goldenFleeceItemID, 1) {
			p81Give(p, goldenFleeceItemID, 1)
		}
	case "-lHzb5":
		if f.trialState(p, trialHunter) == 0 {
			f.setTrialState(p, trialHunter, 1)
		}
		if !p81Has(p, huntersTalismanID, 1) && !p81Has(p, huntersTalisman2ID, 1) {
			p81Give(p, huntersTalisman2ID, 1)
		}
	case "gKEm-3":
		if !p81Has(p, huntersTalismanID, 1) && !p81Has(p, huntersTalisman2ID, 1) {
			p81Give(p, huntersTalisman2ID, 1)
		}
	case "atRour":
		if p81Has(p, coinsItemID, 5000) && !p81Has(p, promissoryNoteID, 1) {
			p81Delete(p, coinsItemID, 5000)
			p81Give(p, promissoryNoteID, 1)
			f.setMerchantStep(p, merchantNote)
		}
	case "QT__OZ":
		f.merchantActionTrade(p, promissoryNoteID, legendaryCocktailID, merchantCocktail)
	case "dkEO0D":
		f.merchantActionTrade(p, legendaryCocktailID, championsTokenID, merchantToken)
	case "TI-M0g":
		f.merchantActionTrade(p, championsTokenID, warriorsContractID, merchantContract)
	case "R0GVxE":
		f.merchantActionTrade(p, warriorsContractID, weatherForecastID, merchantForecast)
	case "998Hmd":
		f.merchantActionTrade(p, weatherForecastID, seaFishingMapItemID, merchantSeamap)
	case "uHd7UN":
		f.merchantActionTrade(p, seaFishingMapItemID, unusualFishItemID, merchantFish)
	case "s_MUAW":
		f.merchantActionTrade(p, unusualFishItemID, customBowStringID, merchantBowstring)
	case "aiidGO":
		f.merchantActionTrade(p, customBowStringID, trackingMapItemID, merchantTracking)
	case "Q1dOsa":
		f.merchantActionTrade(p, trackingMapItemID, fiscalStatementID, merchantFiscal)
	case "8iL98F":
		f.merchantActionTrade(p, fiscalStatementID, sturdyBootsItemID, merchantBoots)
	case "e1867B":
		f.merchantActionTrade(p, sturdyBootsItemID, fremennikBalladItemID, merchantBallad)
	case "cJx4A6":
		f.merchantActionTrade(p, fremennikBalladItemID, exoticFlowerItemID, merchantFlower)
	case "KrSm12":
		f.completeTrial(p, trialReveller)
	case "FNLh6a", "wGcoul":
		if p81Has(p, kegOfBeerItemID, 1) {
			p81Delete(p, kegOfBeerItemID, 1)
		}
	case "s66r1V":
		f.completeTrial(p, trialBard)
	case "a4NUvk":
		if p81Has(p, seersKeyItemID, 1) {
			p81Delete(p, seersKeyItemID, 1)
		}
		f.completeTrial(p, trialSeer)
	case "KVGiuL", "WSyuYN", "6Tdk9I":
		f.completeTrial(p, trialWarrior)
	case "Ked1GJ":
		f.setFlag(p, flagDraugen, true)
	case "3gWp4j":
		if f.votesFor(p) >= fremennikVotesRequired && !f.quest.IsComplete(p) {
			f.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	}
}

// ---- item handlers ----

func (f *fremennikTrials) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	used, with := event.UsedItemID, event.UsedWithItemID
	pair := map[int]bool{used: true, with: true}

	if f.trialState(p, trialSeer) == 1 && fremennikInPeerHouse(p) {
		if pair[stickyRedGoopID] && pair[woodenDiskItemID] {
			event.Handled = true
			p81Delete(p, stickyRedGoopID, 1)
			p81Delete(p, woodenDiskItemID, 1)
			p81Give(p, redDiskItemID, 1)
			p.SendMessage("You coat the wooden disk with the sticky red goop.")
			return
		}
		if pair[fullJugItemID] && pair[vaseItemID] {
			event.Handled = true
			p81Delete(p, fullJugItemID, 1)
			p81Delete(p, vaseItemID, 1)
			p81Give(p, emptyJugItemID, 1)
			p81Give(p, vaseOfWaterItemID, 1)
			return
		}
		vase := 0
		if pair[vaseOfWaterItemID] {
			vase = vaseOfWaterItemID
		} else if pair[vaseItemID] {
			vase = vaseItemID
		}
		if pair[vaseLidItemID] && vase != 0 {
			event.Handled = true
			p81Delete(p, vaseLidItemID, 1)
			p81Delete(p, vase, 1)
			if vase == vaseOfWaterItemID {
				p81Give(p, sealedVaseWaterID, 1)
			} else {
				p81Give(p, sealedVaseItemID, 1)
			}
			p.SendMessage("You screw the lid on tightly.")
			return
		}
	}

	if pair[branchItemID] && pair[knifeItemID] {
		event.Handled = true
		if f.trialState(p, trialBard) < 1 {
			return
		}
		if p.Skills().CurrentLevel(game.SkillCrafting) < 40 {
			p.SendMessage("You need a Crafting level of 40 to make a lyre.")
			return
		}
		p81Delete(p, branchItemID, 1)
		p81Give(p, unstrungLyreItemID, 1)
		p.SendMessage("You craft an unstrung lyre out of the branch.")
		return
	}
	if pair[goldenWoolItemID] && pair[unstrungLyreItemID] {
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillFletching) < 25 {
			p.SendMessage("You need to have a Fletching level of 25 to string the lyre.")
			return
		}
		p81Delete(p, goldenWoolItemID, 1)
		p81Delete(p, unstrungLyreItemID, 1)
		p81Give(p, lyreItemID, 1)
		p.SendMessage("You attach the golden strings to the lyre.")
		return
	}
	if pair[tinderboxItemID] && pair[strangeObjectItemID] {
		event.Handled = true
		p81Delete(p, strangeObjectItemID, 1)
		p81Give(p, litStrangeObjectID, 1)
		p.SendMessage("You light the string of the strange object. It starts to hiss slightly.")
		return
	}
	if pair[lowAlcoholKegItemID] && pair[kegOfBeerItemID] {
		event.Handled = true
		if !f.flag(p, flagFirecracker) {
			p.SendMessage("You need a distraction before you can switch the drinks.")
			return
		}
		p81Delete(p, lowAlcoholKegItemID, 1)
		f.setFlag(p, flagLowAlcohol, true)
		p.SendMessage("You empty the keg and refill it with low alcohol beer.")
		return
	}
	f.pourSeerWater(event, used, with)
}

func (f *fremennikTrials) pourSeerWater(event *plugins.PluginItemOnItemEvent, used, with int) {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 {
		return
	}
	usedJugUnits, jugUsed := seerJugUnits[used]
	usedBucketUnits, bucketUsed := seerBucketUnits[used]
	withJugUnits, jugWith := seerJugUnits[with]
	withBucketUnits, bucketWith := seerBucketUnits[with]
	if !(jugUsed || bucketUsed) || !(jugWith || bucketWith) || jugUsed == jugWith {
		return
	}
	sourceUnits, targetUnits := usedBucketUnits, withBucketUnits
	if jugUsed {
		sourceUnits = usedJugUnits
	}
	if jugWith {
		targetUnits = withJugUnits
	}
	targetCap := 5
	if jugWith {
		targetCap = 3
	}
	moved := sourceUnits
	if room := targetCap - targetUnits; moved > room {
		moved = room
	}
	if moved <= 0 {
		p.SendMessage("Nothing happens.")
		event.Handled = true
		return
	}
	sourceUnits -= moved
	targetUnits += moved
	sourceID, targetID := seerBucketByUnits[sourceUnits], seerBucketByUnits[targetUnits]
	if jugUsed {
		sourceID = seerJugByUnits[sourceUnits]
	}
	if jugWith {
		targetID = seerJugByUnits[targetUnits]
	}
	p81Delete(p, used, 1)
	p81Delete(p, with, 1)
	p81Give(p, sourceID, 1)
	p81Give(p, targetID, 1)
	event.Handled = true
	p.SendMessage("You pour the water between the vessels.")
}

// spinGoldenFleece: "Golden fleece" on "Spinning wheel".
func (f *fremennikTrials) spinGoldenFleece(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != goldenFleeceItemID {
		return true
	}
	p := event.Player
	if f.trialState(p, trialBard) < 1 {
		return true
	}
	if fremennikInRellekka(p) {
		p.SendMessage("Only Fremenniks may use this spinning wheel.")
		return true
	}
	// The click may land after a walk: spin only the fleece still in the used slot, in place.
	inventory := p.Inventory()
	if inventory == nil || inventory.ForSlot(event.ItemSlot).ID() != goldenFleeceItemID {
		return true
	}
	inventory.SetItem(event.ItemSlot, game.NewItem(goldenWoolItemID, 1))
	inventory.RefreshItems()
	// Wiki (Golden wool): "Level 1 is required, and the action grants 2.5 XP" (Crafting).
	p.Skills().AddExperiences(game.SkillCrafting, goldenWoolXP)
	p.SendMessage("You spin the golden fleece into golden wool.")
	return true
}

// offerLyre: "Lyre" on "Strange altar".
func (f *fremennikTrials) offerLyre(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != lyreItemID {
		return true
	}
	p := event.Player
	if f.trialState(p, trialBard) != 1 {
		return true
	}
	fish := 0
	for _, itemID := range worthyFishIDs {
		if p81Has(p, itemID, 1) {
			fish = itemID
			break
		}
	}
	if fish == 0 {
		p.SendMessage("Fossegrimen requires a greater offering to enchant your lyre.")
		return true
	}
	p81Delete(p, fish, 1)
	p81Delete(p, lyreItemID, 1)
	p81Give(p, enchantedLyreItemID, 1)
	p.SendMessage("Fossegrimen has enchanted your lyre so that you may play it.")
	return true
}

// placeFirecracker: "Lit strange object" on "Pipe".
func (f *fremennikTrials) placeFirecracker(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != litStrangeObjectID {
		return true
	}
	p := event.Player
	if !fremennikInRellekka(p) {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	p81Delete(p, litStrangeObjectID, 1)
	f.setFlag(p, flagFirecracker, true)
	p.SendMessage("You put the lit strange object into the pipe.")
	p.SendMessage("You hear a loud bang from outside. It echoes through the drain.")
	return true
}

// addToCauldron: soup ingredients on "Lalli's Stew".
func (f *fremennikTrials) addToCauldron(event *plugins.ItemOnObjectEvent) bool {
	bitByItem := map[int]int{
		petRockItemID: flagSoupRock,
		cabbageItemID: flagSoupCabbage,
		potatoItemID:  flagSoupPotato,
		onionItemID:   flagSoupOnion,
	}
	bit, ok := bitByItem[event.ItemID]
	if !ok {
		return true
	}
	p := event.Player
	if f.trialState(p, trialBard) < 1 || !fremennikInTrollCave(p) {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	if f.flag(p, bit) {
		p.SendMessage("You already put that in the soup.")
		return true
	}
	p81Delete(p, event.ItemID, 1)
	f.setFlag(p, bit, true)
	if bit == flagSoupRock {
		p.SendMessage("You put your pet rock into the cauldron.")
	} else {
		p.SendMessage("You put a vegetable into the cauldron.")
	}
	if f.soupDone(p) {
		p.SendMessage("Lalli's rock soup is ready to taste.")
	}
	return true
}

// fillAtTap: a vessel on "Tap".
func (f *fremennikTrials) fillAtTap(event *plugins.ItemOnObjectEvent) bool {
	p, itemID := event.Player, event.ItemID
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return true
	}
	switch itemID {
	case emptyBucketItemID, 3726, 3725, 3724, fourFifthsBucketID:
		p81Delete(p, itemID, 1)
		p81Give(p, fullBucketItemID, 1)
	case emptyJugItemID, 3731, 3730:
		p81Delete(p, itemID, 1)
		p81Give(p, fullJugItemID, 1)
	case vaseItemID:
		p81Delete(p, vaseItemID, 1)
		p81Give(p, vaseOfWaterItemID, 1)
	default:
		return true
	}
	p.SendMessage("You fill the vessel from the tap.")
	return true
}

// drainSeerVessel: a vessel on "Drain".
func (f *fremennikTrials) drainSeerVessel(event *plugins.ItemOnObjectEvent) bool {
	p, itemID := event.Player, event.ItemID
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return true
	}
	if units, ok := seerBucketUnits[itemID]; ok {
		if units == 0 {
			p.SendMessage("Your bucket is already empty.")
			return true
		}
		p81Delete(p, itemID, 1)
		p81Give(p, emptyBucketItemID, 1)
	} else if units, ok := seerJugUnits[itemID]; ok {
		if units == 0 {
			p.SendMessage("Your jug is already empty.")
			return true
		}
		p81Delete(p, itemID, 1)
		p81Give(p, emptyJugItemID, 1)
	} else if itemID == vaseOfWaterItemID {
		p81Delete(p, itemID, 1)
		p81Give(p, vaseItemID, 1)
	} else {
		return true
	}
	p.SendMessage("You empty the vessel down the drain.")
	return true
}

// freezeOnTable: a vessel on "Frozen table".
func (f *fremennikTrials) freezeOnTable(event *plugins.ItemOnObjectEvent) bool {
	p, itemID := event.Player, event.ItemID
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return true
	}
	switch itemID {
	case sealedVaseWaterID:
		p81Delete(p, itemID, 1)
		p81Give(p, frozenKeyItemID, 1)
		p.SendMessage("The water expands as it freezes, and shatters the vase.")
		p.SendMessage("You are left with a key encased in ice.")
	case vaseOfWaterItemID:
		p81Delete(p, vaseOfWaterItemID, 1)
		p81Give(p, frozenVaseItemID, 1)
		p.SendMessage("The icy table immediately freezes the water in your vase.")
	case fullBucketItemID:
		p81Delete(p, fullBucketItemID, 1)
		p81Give(p, frozenBucketItemID, 1)
		p.SendMessage("The icy table immediately freezes the water in your bucket.")
	case fullJugItemID:
		p81Delete(p, fullJugItemID, 1)
		p81Give(p, frozenJugItemID, 1)
		p.SendMessage("The icy table immediately freezes the water in your jug.")
	default:
		p.SendMessage("Nothing interesting happens.")
	}
	return true
}

// meltOnRange: a frozen item (or the red herring) on
// "Cooking range".
func (f *fremennikTrials) meltOnRange(event *plugins.ItemOnObjectEvent) bool {
	p, itemID := event.Player, event.ItemID
	if f.trialState(p, trialSeer) != 1 || !fremennikInPeerHouse(p) {
		return true
	}
	switch itemID {
	case redHerringItemID:
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need another free inventory space.")
			return true
		}
		p81Delete(p, redHerringItemID, 1)
		p81Give(p, stickyRedGoopID, 1)
		p81Give(p, herringItemID, 1)
		p.SendMessage("The colouring on the herring peels off as sticky red goop.")
	case frozenVaseItemID:
		p81Delete(p, frozenVaseItemID, 1)
		p81Give(p, vaseItemID, 1)
	case frozenKeyItemID:
		p81Delete(p, frozenKeyItemID, 1)
		p81Give(p, seersKeyItemID, 1)
		p.SendMessage("The heat of the range melts the ice around the key.")
	case frozenBucketItemID:
		p81Delete(p, frozenBucketItemID, 1)
		p81Give(p, emptyBucketItemID, 1)
		p.SendMessage("You place the frozen bucket on the range. The ice turns to steam.")
	case frozenJugItemID:
		p81Delete(p, frozenJugItemID, 1)
		p81Give(p, emptyJugItemID, 1)
		p.SendMessage("You place the frozen jug on the range. The ice turns to steam.")
	default:
		p.SendMessage("Nothing interesting happens.")
	}
	return true
}

// openScaleChest: "4/5ths full bucket" on "Chest".
func (f *fremennikTrials) openScaleChest(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != fourFifthsBucketID || event.ObjectID != seerScaleChestID {
		return true
	}
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return true
	}
	for _, id := range []int{
		vaseItemID, vaseOfWaterItemID, frozenVaseItemID, sealedVaseItemID,
		sealedVaseWaterID, frozenKeyItemID, seersKeyItemID,
	} {
		if p81Has(p, id, 1) {
			return true
		}
	}
	p81Give(p, vaseItemID, 1)
	p.SendMessage("You place the bucket on the scale.")
	p.SendMessage("It is a perfect counterweight and balances precisely.")
	p.SendMessage("You take a strange looking vase out of the chest.")
	return true
}

// unlockSeerDoor: "Seer's key" on "Door" (also reached
// from the door click holding the key).
func (f *fremennikTrials) unlockSeerDoor(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != seersKeyItemID || event.ObjectID != peerLockedDoorID {
		return true
	}
	p := event.Player
	if f.trialState(p, trialSeer) != 1 || !fremennikInPeerHouse(p) {
		return true
	}
	p81Delete(p, seersKeyItemID, 1)
	p.SendMessage("You unlock the door with your key.")
	p.SendMessage("You have successfully completed the Seer's Trial.")
	f.completeTrial(p, trialSeer)
	p81Move(p, game.Location{X: 2636, Y: 3668, Z: 0})
	return true
}

func (f *fremennikTrials) heldKind(p *game.Player, unitMap map[int]int) bool {
	for itemID := range unitMap {
		if p81Has(p, itemID, 1) {
			return true
		}
	}
	return false
}

// The Seer house searches. Each returns false outside
// the trial so the generic search handlers keep the
// click, as upstream.
func (f *fremennikTrials) searchSeerChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return false
	}
	if event.ObjectID == seerScaleChestID {
		p.SendMessage("This chest is locked. Its balance is marked with the number four.")
		return true
	}
	if !p81Has(p, emptyJugItemID, 1) && !f.heldKind(p, seerJugUnits) {
		p81Give(p, emptyJugItemID, 1)
		p.SendMessage("You search the chest...")
		p.SendMessage("You find a jug with a number three painted on it.")
		return true
	}
	p.SendMessage("You search the chest...")
	p.SendMessage("You find nothing of interest.")
	return true
}

func (f *fremennikTrials) searchSeerCupboard(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return false
	}
	if !p81Has(p, emptyBucketItemID, 1) && !f.heldKind(p, seerBucketUnits) {
		p81Give(p, emptyBucketItemID, 1)
		p.SendMessage("You search the cupboard...")
		p.SendMessage("You find a bucket with a number five painted on it.")
		return true
	}
	p.SendMessage("You search the cupboard...")
	p.SendMessage("You find nothing of interest.")
	return true
}

func (f *fremennikTrials) searchSeerBookcase(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return false
	}
	if !p81Has(p, redHerringItemID, 1) {
		p81Give(p, redHerringItemID, 1)
		p.SendMessage("You search the bookcase...")
		p.SendMessage("Hidden behind some old books, you find a red herring.")
		return true
	}
	p.SendMessage("You search the bookcase...")
	p.SendMessage("You find nothing of interest.")
	return true
}

func (f *fremennikTrials) searchSeerBoxes(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return false
	}
	if !p81Has(p, magnetItemID, 1) {
		p81Give(p, magnetItemID, 1)
		p.SendMessage("You search the boxes...")
		p.SendMessage("You find a magnet hidden inside.")
		return true
	}
	if !p81Has(p, blueThreadItemID, 1) {
		p81Give(p, blueThreadItemID, 1)
		p.SendMessage("You search the boxes...")
		p.SendMessage("You find some thread hidden inside.")
		return true
	}
	p.SendMessage("You search the boxes...")
	p.SendMessage("You find nothing of interest.")
	return true
}

func (f *fremennikTrials) searchSeerCrate(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) < 1 || !fremennikInPeerHouse(p) {
		return false
	}
	if !p81Has(p, toyShipItemID, 1) {
		p81Give(p, toyShipItemID, 1)
		p.SendMessage("You search the boxes...")
		p.SendMessage("You find a toy ship hidden inside.")
		return true
	}
	if !p81Has(p, smallPickItemID, 1) {
		p81Give(p, smallPickItemID, 1)
		p.SendMessage("You search the boxes...")
		p.SendMessage("You find a small pick hidden inside.")
		return true
	}
	p.SendMessage("You search the boxes...")
	p.SendMessage("You find nothing of interest.")
	return true
}

func (f *fremennikTrials) studySeerHead(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if f.trialState(p, trialSeer) != 1 || !fremennikInPeerHouse(p) {
		return false
	}
	oldDisk := event.ObjectID == unicornsHeadObjectID
	itemID := woodenDiskItemID
	alreadyTaken := p81Has(p, woodenDiskItemID, 1) || p81Has(p, redDiskItemID, 1) ||
		f.flag(p, flagMuralRedDisk)
	if oldDisk {
		itemID = oldRedDiskItemID
		alreadyTaken = p81Has(p, oldRedDiskItemID, 1) || f.flag(p, flagMuralOldDisk)
	}
	if alreadyTaken {
		return true
	}
	p81Give(p, itemID, 1)
	p.SendMessage("You take a disk from the head's eye.")
	return true
}

// addSeerDisk: a red disk on "Abstract mural".
func (f *fremennikTrials) addSeerDisk(event *plugins.ItemOnObjectEvent) bool {
	p, itemID := event.Player, event.ItemID
	if f.trialState(p, trialSeer) != 1 || !fremennikInPeerHouse(p) ||
		(itemID != oldRedDiskItemID && itemID != redDiskItemID) {
		return false
	}
	bit := flagMuralRedDisk
	if itemID == oldRedDiskItemID {
		bit = flagMuralOldDisk
	}
	if f.flag(p, bit) {
		return true
	}
	p81Delete(p, itemID, 1)
	f.setFlag(p, bit, true)
	p.SendMessage("You put the red disk into the empty hole on the mural. It is a perfect fit!")
	if f.flag(p, flagMuralOldDisk) && f.flag(p, flagMuralRedDisk) {
		p81Give(p, vaseLidItemID, 1)
		p.SendMessage("The centre of the mural falls out, revealing a vase lid.")
	}
	return true
}

func (f *fremennikTrials) merchantTrade(p *game.Player, inputID, outputID, nextStep int) bool {
	if !p81Has(p, inputID, 1) || p81Has(p, outputID, 1) {
		return false
	}
	p81Delete(p, inputID, 1)
	p81Give(p, outputID, 1)
	f.setMerchantStep(p, nextStep)
	return true
}

func (f *fremennikTrials) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, npcID := event.Player, event.ItemID, event.NpcID
	if itemID == beerItemID || itemID == beerTankardItemID {
		if npcID == councilWorkmanNPCID {
			event.Handled = true
			p81Delete(p, itemID, 1)
			f.rt.startTranscript(p, councilWorkmanNPCID, fremennikPage,
				vWorkmanBeer, event.Target)
		}
		return
	}
	trades := []struct {
		itemID   int
		npcs     map[int]bool
		outputID int
		nextStep int
	}{
		{promissoryNoteID, thoraNPCIDs, legendaryCocktailID, merchantCocktail},
		{legendaryCocktailID, manniNPCIDs, championsTokenID, merchantToken},
		{championsTokenID, thorvaldNPCIDs, warriorsContractID, merchantContract},
		{warriorsContractID, peerNPCIDs, weatherForecastID, merchantForecast},
		{weatherForecastID, swensenNPCIDs, seaFishingMapItemID, merchantSeamap},
		{seaFishingMapItemID, fishermanNPCIDs, unusualFishItemID, merchantFish},
		{unusualFishItemID, skulgrimenNPCIDs, customBowStringID, merchantBowstring},
		{customBowStringID, sigliNPCIDs, trackingMapItemID, merchantTracking},
		{trackingMapItemID, brundtNPCIDs, fiscalStatementID, merchantFiscal},
		{fiscalStatementID, yrsaNPCIDs, sturdyBootsItemID, merchantBoots},
		{sturdyBootsItemID, olafNPCIDs, fremennikBalladItemID, merchantBallad},
		{fremennikBalladItemID, sailorNPCIDs, exoticFlowerItemID, merchantFlower},
	}
	for _, trade := range trades {
		if itemID == trade.itemID && trade.npcs[npcID] {
			event.Handled = f.merchantTrade(p, trade.itemID, trade.outputID, trade.nextStep)
			return
		}
	}
	if itemID == exoticFlowerItemID && sigmundNPCIDs[npcID] {
		if f.trialState(p, trialMerchant) != 2 && p81Has(p, exoticFlowerItemID, 1) {
			p81Delete(p, exoticFlowerItemID, 1)
			f.completeTrial(p, trialMerchant)
		}
		event.Handled = true
		return
	}
	if itemID == huntersTalismanID && sigliNPCIDs[npcID] {
		event.Handled = true
		f.completeHunterTrial(p)
		return
	}
	if itemID == huntersTalisman2ID && sigliNPCIDs[npcID] {
		event.Handled = true
		p.SendMessage("The talisman is empty; the Draugen must be defeated first.")
	}
}

func (f *fremennikTrials) completeHunterTrial(p *game.Player) {
	if f.trialState(p, trialHunter) != 1 || !f.flag(p, flagDraugen) {
		return
	}
	if p81Has(p, huntersTalismanID, 1) {
		p81Delete(p, huntersTalismanID, 1)
	}
	if p81Has(p, huntersTalisman2ID, 1) {
		p81Delete(p, huntersTalisman2ID, 1)
	}
	p.SendMessage("Sigli takes the charged talisman.")
	f.completeTrial(p, trialHunter)
}

func (f *fremennikTrials) locateDraugen(p *game.Player) {
	if f.trialState(p, trialHunter) != 1 {
		return
	}
	if f.flag(p, flagDraugen) {
		p.SendMessage("You have already captured the Draugen.")
		return
	}
	loc := p.Location()
	if npc := p81SpawnOwner(f.api, draugenNPCID,
		game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p); npc != nil {
		npc.SetSkipDefaultRespawn(true)
	}
	p.SendMessage("The Draugen is here! Beware!")
}

func (f *fremennikTrials) performAtLonghall(p *game.Player) {
	if !fremennikOnLonghallStage(p) {
		p.SendMessage("You can only perform on the Rellekka longhall stage.")
		return
	}
	if f.trialState(p, trialBard) != 1 {
		p.SendMessage("You have no reason to perform here.")
		return
	}
	p.SendMessage("You withdraw your lyre.")
	p.SendMessage("Your lyre is perfectly tuned.")
	p.SendMessage("Wow! That was awesome! You are one of the greatest bards I have ever heard!")
	if p81Has(p, enchantedLyreItemID, 1) {
		p81Delete(p, enchantedLyreItemID, 1)
		p81Give(p, lyreItemID, 1)
	}
	f.completeTrial(p, trialBard)
}

func (f *fremennikTrials) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID := event.Player, event.ItemID
	option := strings.ToLower(event.Option)
	if (itemID == sealedVaseItemID || itemID == sealedVaseWaterID) && option == "remove-lid" {
		if f.trialState(p, trialSeer) != 1 || !fremennikInPeerHouse(p) {
			return
		}
		event.Handled = true
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need another free inventory space.")
			return
		}
		p81Delete(p, itemID, 1)
		if itemID == sealedVaseItemID {
			p81Give(p, vaseItemID, 1)
		} else {
			p81Give(p, vaseOfWaterItemID, 1)
		}
		p81Give(p, vaseLidItemID, 1)
		return
	}
	if itemID == huntersTalisman2ID && strings.Contains(option, "locate") {
		event.Handled = true
		f.locateDraugen(p)
		return
	}
	if itemID == huntersTalismanID && strings.Contains(option, "locate") {
		event.Handled = true
		p.SendMessage("You have already captured the Draugen.")
		return
	}
	if itemID == enchantedLyreItemID &&
		(strings.Contains(option, "play") || strings.Contains(option, "perform")) {
		event.Handled = true
		f.performAtLonghall(p)
	}
}

func (f *fremennikTrials) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if koscheiNPCIDs[event.NpcID] {
		if f.quest.GetStage(p) >= fremennikStageStarted {
			f.completeTrial(p, trialWarrior)
		}
		return
	}
	if event.NpcID == draugenNPCID {
		if f.trialState(p, trialHunter) != 1 {
			return
		}
		f.setFlag(p, flagDraugen, true)
		if p81Has(p, huntersTalisman2ID, 1) {
			p81Delete(p, huntersTalisman2ID, 1)
			p81Give(p, huntersTalismanID, 1)
		}
		p.SendMessage("You absorb the Draugen's essence into your talisman.")
	}
}

func (f *fremennikTrials) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ClickType != 1 {
		return false
	}
	p, npcID := event.Player, event.NpcID
	if brundtNPCIDs[npcID] && f.votesFor(p) >= fremennikVotesRequired &&
		!f.quest.IsComplete(p) {
		// The transcript's "I have seven votes" branch sits after a generic end, so it
		// can never play; replay just that branch.
		f.rt.startTranscriptSelect(p, npcID, fremennikPage, vBrundtProgress, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var out []definition.DialogueStep
				for _, step := range steps {
					if step.ID == "Ve_OpV" {
						out = append(out, step)
					}
				}
				return out
			})
		return true
	}
	if npcID == fossegrimenNPCID {
		f.rt.startTranscript(p, npcID, fremennikPage, vFossegrimen, event.NPC)
		return true
	}
	if swensenNPCIDs[npcID] && f.trialState(p, trialNavigator) == 1 &&
		f.flag(p, flagNavigator) {
		f.completeTrial(p, trialNavigator)
		return false
	}
	if sigliNPCIDs[npcID] && f.trialState(p, trialHunter) == 1 {
		f.completeHunterTrial(p)
	}
	return false
}

// ---- object handlers ----

// openPeerTrapdoor opens the east trapdoor by swapping
// in the already-open variant.
func (f *fremennikTrials) openPeerTrapdoor(event *plugins.ObjectInteractionEvent) {
	event.Handled = true
	object := event.Object
	if object == nil {
		return
	}
	manager := f.api.GetObjectManager()
	if manager == nil {
		return
	}
	var privateArea *game.PrivateArea
	if withArea, ok := object.(interface{ PrivateArea() *game.PrivateArea }); ok {
		privateArea = withArea.PrivateArea()
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(peerOpenTrapdoorID, object.Location(),
		object.Type(), object.Face(), privateArea), true)
}

func (f *fremennikTrials) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	if objectID == mazeEntranceLadderID && event.ClickType == 1 {
		event.Handled = true
		switch f.trialState(p, trialNavigator) {
		case 0:
			p.SendMessage("You must accept Swensen's challenge before entering his maze.")
		case 2:
			p.SendMessage("No way am I doing that maze again!")
		default:
			p81Move(p, game.Location{X: 2631, Y: 10006, Z: 0})
		}
		return
	}
	if fremennikInBox(p, 2625, 2671, 9999, 10044) && p.Location().Z == 0 &&
		event.ClickType == 1 {
		if destination, ok := fremennikMazePortals[objectID]; ok {
			event.Handled = true
			p81Move(p, destination)
			return
		}
		if objectID == mazeEscapeLadderID || objectID == mazeFinishLadderID ||
			objectID == mazeEscapeRopeID {
			event.Handled = true
			if objectID == mazeFinishLadderID && f.trialState(p, trialNavigator) == 1 {
				f.setFlag(p, flagNavigator, true)
				p.SendMessage("You have finished Swensen's maze. Tell him of your success.")
			}
			p81Move(p, game.Location{X: 2644, Y: 3658, Z: 0})
			return
		}
	}
	if (objectID == peerLeaveDoorID || objectID == peerLockedDoorID) &&
		event.ClickType == 1 {
		event.Handled = true
		location := p.Location()
		if location.Y < 3667 {
			if objectID == peerLockedDoorID {
				if p81Has(p, seersKeyItemID, 1) {
					f.unlockSeerDoor(&plugins.ItemOnObjectEvent{
						Player: p, ObjectID: peerLockedDoorID, ItemID: seersKeyItemID,
					})
				} else {
					p.SendMessage("This door is locked tightly shut.")
				}
			} else {
				f.api.SendMultiChatboxPrompt(p,
					"Leaving this way fails the trial. Leave?",
					"Leave", plugins.PromptCallback(func(*game.Player, int, string) {
						f.leaveSeerHouse(p)
					}),
					"Stay", plugins.PromptCallback(func(*game.Player, int, string) {}))
			}
			return
		}
		if f.trialState(p, trialSeer) != 1 || objectID == peerLockedDoorID {
			p.SendMessage("This door is locked tightly shut.")
			return
		}
		if fremennikCarryingAnything(p) {
			p.SendMessage("You must bank all your items and equipment before entering Peer's house.")
			return
		}
		// shortcut: the entrance uses the life riddle; add selection if varied riddles are needed.
		p.SendMessage("My first is in the well, but not at sea. My second in 'I', but not in 'me'.")
		p.SendMessage("My third is in flies, but insects not found. My last is in earth, but not in the ground.")
		p.SendMessage("My whole when stolen from you, causes you death. What am I?")
		p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(answer string) {
			if f.trialState(p, trialSeer) != 1 || !p.Location().Equals(location) {
				return
			}
			if strings.ToLower(strings.TrimSpace(answer)) != "life" {
				p.SendMessage("You have failed to solve the riddle.")
				return
			}
			if fremennikCarryingAnything(p) {
				return
			}
			f.setFlag(p, flagSeerRiddle, true)
			p.SendMessage("You have solved the riddle!")
			p81Move(p, game.Location{X: 2631, Y: 3666, Z: 0})
		}})
		if sender := p81SenderOf(p); sender != nil {
			sender.SendClientScript(peerRiddleScriptID,
				game.ClientScriptString("What is the four-letter answer?"),
				game.ClientScriptInt(0))
		}
		return
	}
	if fremennikInPeerHouse(p) && event.ClickType == 1 {
		location := p.Location()
		if peerLadderIDs[objectID] && location.Z == 0 {
			event.Handled = true
			p81Move(p, game.Location{X: location.X, Y: location.Y, Z: peerPuzzleFloor})
			return
		}
		if peerTrapdoorIDs[objectID] && location.Z == peerPuzzleFloor {
			if objectID == peerClosedTrapdoorID {
				f.openPeerTrapdoor(event)
				return
			}
			event.Handled = true
			p81Move(p, game.Location{X: location.X, Y: location.Y, Z: 0})
			return
		}
	}
	if objectID == swayingTreeObjectID {
		event.Handled = true
		if f.trialState(p, trialBard) != 1 {
			p.SendMessage("You have no reason to chop this tree.")
			return
		}
		if p.Skills().CurrentLevel(game.SkillWoodcutting) < 40 {
			p.SendMessage("You need a Woodcutting level of 40 to chop a branch from this tree.")
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You do not have enough free space in your inventory to chop this tree.")
			return
		}
		p81Give(p, branchItemID, 1)
		p.SendMessage("You cut a branch from the strangely musical tree.")
		return
	}
	if fremennikStallIDs[objectID] && !f.quest.IsComplete(p) {
		event.Handled = true
		p.SendMessage("The fishmonger is staring at you suspiciously. You cannot steal from his stall while he distrusts you.")
	}
}

func (f *fremennikTrials) handleLonghallDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, location := event.Player, event.Location
	if event.ObjectID != longhallDoorObjectID || event.ClickType != 1 ||
		location.X != 2667 || location.Y != 3683 || location.Z != 0 {
		return
	}
	event.Handled = true
	entering := p.Location().X >= 2667
	if entering && !p81Has(p, enchantedLyreItemID, 1) &&
		f.trialState(p, trialBard) != 2 && !f.quest.IsComplete(p) {
		p.SendMessage("The bouncer won't let you backstage without an enchanted lyre.")
		return
	}
	// This cache door has no open variant; cross its west-facing wall after the bouncer's check.
	destX := 2667
	if entering {
		destX = 2666
	}
	p81Move(p, game.Location{X: destX, Y: 3683, Z: 0})
}

// handlePeerDoor: these two puzzle doors must run before
// the generic wall-door opener.
func (f *fremennikTrials) handlePeerDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil {
		return
	}
	if event.ObjectID == peerLeaveDoorID || event.ObjectID == peerLockedDoorID {
		f.handleObjectInteraction(event)
	}
}

func (f *fremennikTrials) leaveSeerHouse(p *game.Player) {
	if !fremennikInPeerHouse(p) || p.Location().Z != 0 {
		return
	}
	itemIDs := []int{
		vaseItemID, vaseOfWaterItemID, frozenVaseItemID, vaseLidItemID,
		sealedVaseItemID, sealedVaseWaterID, frozenKeyItemID, seersKeyItemID,
		redHerringItemID, stickyRedGoopID, oldRedDiskItemID, woodenDiskItemID,
		redDiskItemID, magnetItemID, blueThreadItemID, smallPickItemID, toyShipItemID,
	}
	for itemID := range seerBucketUnits {
		itemIDs = append(itemIDs, itemID)
	}
	for itemID := range seerJugUnits {
		itemIDs = append(itemIDs, itemID)
	}
	for _, itemID := range itemIDs {
		if p.Inventory() != nil {
			if amount := p.Inventory().GetAmount(itemID); amount > 0 {
				p81Delete(p, itemID, amount)
			}
		}
	}
	f.setFlag(p, flagSeerRiddle, false)
	f.setFlag(p, flagMuralOldDisk, false)
	f.setFlag(p, flagMuralRedDisk, false)
	p81Move(p, game.Location{X: 2631, Y: 3668, Z: 0})
}

func registerFremennikTrials(rt *runtime, api *plugins.Api) *fremennikTrials {
	f := &fremennikTrials{rt: rt, api: api}
	api.PersistAttribute(fremennikTrialsAttr, 0)
	api.PersistAttribute(fremennikMerchantAttr, 0)
	api.PersistAttribute(fremennikFlagsAttr, 0)
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "fremennik_trials",
		Name:            "The Fremennik Trials",
		VarpID:          fremennikVarp,
		HasVarp:         true,
		VarpValue:       f.nativeProgress,
		StartedValue:    intPtr(fremennikStageStarted),
		CompletionValue: intPtr(fremennikStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: fremennikRewardXP, Label: "Agility"},
			{SkillID: game.SkillAttack, Amount: fremennikRewardXP, Label: "Attack"},
			{SkillID: game.SkillCrafting, Amount: fremennikRewardXP, Label: "Crafting"},
			{SkillID: game.SkillDefence, Amount: fremennikRewardXP, Label: "Defence"},
			{SkillID: game.SkillFishing, Amount: fremennikRewardXP, Label: "Fishing"},
			{SkillID: game.SkillFletching, Amount: fremennikRewardXP, Label: "Fletching"},
			{SkillID: game.SkillHitpoints, Amount: fremennikRewardXP, Label: "Hitpoints"},
			{SkillID: game.SkillStrength, Amount: fremennikRewardXP, Label: "Strength"},
			{SkillID: game.SkillThieving, Amount: fremennikRewardXP, Label: "Thieving"},
			{SkillID: game.SkillWoodcutting, Amount: fremennikRewardXP, Label: "Woodcutting"},
		},
		RewardItemID:    intPtr(fremennikBladeItemID),
		RewardItemLabel: "A Fremennik blade",
		OtherRewards: []string{
			"Access to Rellekka and the Fremennik facilities",
			"A Fremennik name",
			"The ability to wield the Fremennik blade",
		},
		BuildJournal: f.journal,
		OnReward:     fremennikReward,
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", f.handleConditionStep)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-dialogue:line", f.handleDialogueLine)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleNpcInteraction,
	})
	api.OnNpcDeath(f.handleNpcDeath)
	noted := false
	api.OnItemOnItem(f.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(f.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(f.handleItemAction)
	itemOnObject := []struct {
		item, object string
		handler      plugins.ItemOnObjectHandler
	}{
		{"Golden fleece", "Spinning wheel", f.spinGoldenFleece},
		{"Lyre", "Strange altar", f.offerLyre},
		{"Lit strange object", "Pipe", f.placeFirecracker},
		{"Pet rock", "Lalli's Stew", f.addToCauldron},
		{"Cabbage", "Lalli's Stew", f.addToCauldron},
		{"Potato", "Lalli's Stew", f.addToCauldron},
		{"Onion", "Lalli's Stew", f.addToCauldron},
		{"Empty bucket", "Tap", f.fillAtTap},
		{"Empty jug", "Tap", f.fillAtTap},
		{"Vase", "Tap", f.fillAtTap},
		{"1/5ths full bucket", "Tap", f.fillAtTap},
		{"2/5ths full bucket", "Tap", f.fillAtTap},
		{"3/5ths full bucket", "Tap", f.fillAtTap},
		{"4/5ths full bucket", "Tap", f.fillAtTap},
		{"1/3rds full jug", "Tap", f.fillAtTap},
		{"2/3rds full jug", "Tap", f.fillAtTap},
		{"Empty bucket", "Drain", f.drainSeerVessel},
		{"Empty jug", "Drain", f.drainSeerVessel},
		{"Full bucket", "Drain", f.drainSeerVessel},
		{"1/5ths full bucket", "Drain", f.drainSeerVessel},
		{"2/5ths full bucket", "Drain", f.drainSeerVessel},
		{"3/5ths full bucket", "Drain", f.drainSeerVessel},
		{"4/5ths full bucket", "Drain", f.drainSeerVessel},
		{"Full jug", "Drain", f.drainSeerVessel},
		{"1/3rds full jug", "Drain", f.drainSeerVessel},
		{"2/3rds full jug", "Drain", f.drainSeerVessel},
		{"Vase of water", "Drain", f.drainSeerVessel},
		{"4/5ths full bucket", "Chest", f.openScaleChest},
		{"Vase of water", "Frozen table", f.freezeOnTable},
		{"Sealed vase", "Frozen table", f.freezeOnTable},
		{"Full bucket", "Frozen table", f.freezeOnTable},
		{"Full jug", "Frozen table", f.freezeOnTable},
		{"Frozen key", "Cooking range", f.meltOnRange},
		{"Frozen bucket", "Cooking range", f.meltOnRange},
		{"Frozen jug", "Cooking range", f.meltOnRange},
		{"Frozen vase", "Cooking range", f.meltOnRange},
		{"Red herring", "Cooking range", f.meltOnRange},
		{"Old red disk", "Abstract mural", f.addSeerDisk},
		{"Red disk", "Abstract mural", f.addSeerDisk},
		{"Seer's key", "Door", f.unlockSeerDoor},
	}
	for _, pair := range itemOnObject {
		api.OnItemOnObjectNamed(pair.item, pair.object, pair.handler,
			&plugins.ItemUseFilter{Noted: &noted})
	}
	api.OnObjectInteraction(f.handleObjectInteraction)
	api.OnBeforeObjectInteraction(f.handleLonghallDoor)
	api.OnBeforeObjectInteraction(f.handlePeerDoor)
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": f.searchSeerChest, "Search": f.searchSeerChest,
	})
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Open": f.searchSeerCupboard, "Search": f.searchSeerCupboard,
	})
	api.OnObjectInteractionNamed("Bookcase", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchSeerBookcase,
	})
	api.OnObjectInteractionNamed("Boxes", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchSeerBoxes,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": f.searchSeerCrate,
	})
	api.OnObjectInteractionNamed("Unicorn's head", map[string]plugins.ObjectInteractionHandler{
		"Study": f.studySeerHead,
	})
	api.OnObjectInteractionNamed("Bull's head", map[string]plugins.ObjectInteractionHandler{
		"Study": f.studySeerHead,
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	return f
}
