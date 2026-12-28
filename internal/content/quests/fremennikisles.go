package quests

import (
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Fremennik Isles (members), ported from
// TheFremennikIsles.Quest.js (2,044 lines).
//
// Mord Gunnars ferries the player to Jatizso and Neitiznot:
// King Sorvott's tuna and ore tasks, the jester spy mission
// for Slug, ropes and split logs for the bridges, the
// window and beard tax rounds, yakhide armour and the
// Neitiznot shield, then ten frenzied trolls and the Ice
// Troll King. Words come from the "The Fremennik Isles"
// transcript page.
//
// Stages (varbit 3311 on varp 970): 1 started, 2 tuna task,
// 3 ore task, 4 ores delivered, 5 jester mission, 6
// performed, 7 spy reported, 8 ropes delivered, 9 split
// logs delivered, 10 bridges repaired, 11 window tax, 12
// window taxes returned, 13 beard taxes returned, 14 second
// performance reported, 15 decree, 16 decree delivered, 17
// armour made, 18 champion, 19 ten trolls, 20 head taken,
// 340 complete.
//
// Rewards: 1 Quest point, 5,000 Construction, 5,000
// Crafting and 10,000 Woodcutting XP, two lots of 10,000
// combat XP (Attack, Strength, Defence or Hitpoints) and
// the Helm of Neitiznot.
//
// Gaps (upstream's, carried): the jester control panel does
// not exist, so performances play as chained cutscenes and
// always succeed; the tax number-entry step is absent, so
// the right amount wins; Thorkel's alternative ore hand-in
// does not consume ore; the Troll King is spawned
// owner-only in his lair and the head is granted on death;
// bridges keep their broken appearance after Repair and
// Walk-across moves the player over; rope spinning enforces
// Crafting 30 with a system message. Go-side: the
// woodcutting stump (split logs / Neitiznot shield menu,
// "woodcutting:stump-shield") has no Go producer yet, so
// the shield handler below is registered but unreachable
// in play and split logs must come from another source
// until that seam lands; the catspeak query is answered
// only by a worn catspeak amulet.

const (
	friPage = "The Fremennik Isles"

	friVarp        = 970
	friVarbitStage = 3311

	friStageStarted   = 1
	friStageTuna      = 2
	friStageOre       = 3
	friStageOres      = 4
	friStageMission   = 5
	friStagePerformed = 6
	friStageSpy       = 7
	friStageRopes     = 8
	friStageLogs      = 9
	friStageBridges   = 10
	friStageWindowTax = 11
	friStageWindowPay = 12
	friStageBeardPay  = 13
	friStageAgain     = 14
	friStageDecree    = 15
	friStageDecreeDel = 16
	friStageArmour    = 17
	friStageChampion  = 18
	friStageTenTrolls = 19
	friStageHead      = 20
	friStageComplete  = 340

	friAttrChest    = "quest.the_fremennik_isles.chest"
	friAttrPerfs    = "quest.the_fremennik_isles.performances"
	friAttrMission  = "quest.the_fremennik_isles.mission"
	friAttrMission2 = "quest.the_fremennik_isles.mission2"
	friAttrQuiz1    = "quest.the_fremennik_isles.quiz1"
	friAttrQuiz2    = "quest.the_fremennik_isles.quiz2"
	friAttrBridges  = "quest.the_fremennik_isles.bridges"
	friAttrTax      = "quest.the_fremennik_isles.tax"
	friAttrWindow   = "quest.the_fremennik_isles.window-taxes"
	friAttrBeard    = "quest.the_fremennik_isles.beard-taxes"
	friAttrVanligga = "quest.the_fremennik_isles.vanligga"
	friAttrBork     = "quest.the_fremennik_isles.bork"
	friAttrKills    = "quest.the_fremennik_isles.troll-kills"

	friTaxFlosi    = 1 << 0
	friTaxKeepa    = 1 << 1
	friTaxVanligga = 1 << 2
	friTaxSkuli    = 1 << 3
	friTaxRaum     = 1 << 4
	friTaxHring    = 1 << 5
	friWindowMask  = friTaxFlosi | friTaxKeepa | friTaxVanligga | friTaxSkuli | friTaxRaum
	friBeardMask   = friTaxFlosi | friTaxKeepa | friTaxSkuli | friTaxRaum | friTaxHring

	friBridgeWest   = 1
	friBridgeMiddle = 2

	friBorkFood     = 1
	friBorkStrength = 2
	friBorkPrayer   = 4

	friStartHook = "quest:the-fremennik-isles:start"

	// NPCs.
	friMawnisNPC    = 1878
	friMariaRellNPC = 1883
	friMariaNeitNPC = 1882
	friMordRellNPC  = 1900
	friMordJatNPC   = 1940
	friSlugNPC      = 1895
	friKingNPC      = 1897
	friHrafnNPC     = 1898
	friThorkelNPC   = 1899
	friKjedeligNPC  = 1893
	friTrogenNPC    = 1894
	friHringNPC     = 1941
	friFlosiNPC     = 1942
	friRaumNPC      = 1943
	friSkuliNPC     = 1944
	friKeepaNPC     = 1945
	friVanliggaNPC  = 1990
	friEricNPC      = 1997
	friBrendtNPC    = 1999
	friGrundtNPC    = 2000
	friBorkNPC      = 5827
	friTrollKingNPC = 5822

	// Items.
	friRawTunaItem    = 359
	friTunaItem       = 361
	friTinOreItem     = 438
	friCoalItem       = 453
	friMithrilOreItem = 447
	friRopeItem       = 954
	friKnifeItem      = 946
	friSplitLogItem   = 10812
	friPineLogItem    = 10810
	friHairItem       = 10814
	friYakHideItem    = 10818
	friCuredHideItem  = 10820
	friYakBodyItem    = 10822
	friYakLegsItem    = 10824
	friShieldItem     = 10826
	friHelmItem       = 10828
	friHelmPrice      = 50000
	friDecreeItem     = 10830
	friEmptyBagItem   = 10831
	friLightBagItem   = 10832
	friNormalBagItem  = 10833
	friHeftyBagItem   = 10834
	friBulgingBagItem = 10835
	friJesterHatItem  = 10836
	friJesterTopItem  = 10837
	friJesterLegItem  = 10838
	friJesterBootItem = 10839
	friHeadItem       = 10842
	friCabbageItem    = 1965
	friNeedleItem     = 1733
	friThreadItem     = 1734
	friHammerItem     = 2347
	friNailsItem      = 4819
	friStrengthPot    = 113
	friPrayerPot      = 139
	friOreRewardCoins = 5000
	friYakArmourXP    = 32
	friShieldCraftXP  = 34
	friShieldWCLevel  = 56
	friShieldSound    = 2101

	// Objects.
	friJesterChestObj = 21299
	friWheelObj       = 21304
	friEastCaveObj    = 21584
	friWestCaveObj    = 21585
	friMiddleCaveObj  = 21586
)

var (
	friMawnisIDs   = map[int]bool{1878: true, 1879: true, 2980: true, 2979: true}
	friFridleifIDs = map[int]bool{1880: true, 2983: true}
	friThakkradIDs = map[int]bool{1881: true, 2984: true}
	friMordIDs     = map[int]bool{friMordRellNPC: true, friMordJatNPC: true}
	friGuardIDs    = map[int]bool{1949: true, 1950: true, 7437: true, 7438: true}
	friHonourIDs   = map[int]bool{1889: true, 1890: true, 1891: true, 1892: true}
	friFrenziedIDs = map[int]bool{5823: true, 5824: true, 5825: true, 5826: true}
	friTaxNPCIDs   = map[int]bool{
		friHringNPC: true, friFlosiNPC: true, friRaumNPC: true,
		friSkuliNPC: true, friKeepaNPC: true, friVanliggaNPC: true,
		friEricNPC: true, friBrendtNPC: true, friGrundtNPC: true,
	}
	friJesterMerchants = map[int]bool{friSkuliNPC: true, friRaumNPC: true, friHringNPC: true}
	friTaxBagIDs       = []int{friEmptyBagItem, friLightBagItem, friNormalBagItem, friHeftyBagItem, friBulgingBagItem}
	friWestBridgeIDs   = map[int]bool{21310: true, 21311: true}
	friMiddleBridgeIDs = map[int]bool{21312: true, 21313: true}
	friRuniteBridgeIDs = map[int]bool{21314: true, 21315: true}
	friCaveBridgeIDs   = map[int]bool{21318: true, 21319: true}
	friCatspeakIDs     = map[int]bool{4677: true, 6544: true, 17002: true, 17040: true}

	friJatizsoLanding   = game.Location{X: 2419, Y: 3785, Z: 0}
	friRellekkaLanding  = game.Location{X: 2646, Y: 3712, Z: 0}
	friNeitiznotLanding = game.Location{X: 2314, Y: 3784, Z: 0}
	friCaveLanding      = game.Location{X: 2394, Y: 10288, Z: 1}
	friLairLanding      = game.Location{X: 2394, Y: 10252, Z: 1}
	friKingTile         = game.Location{X: 2392, Y: 10244, Z: 1}

	friWrongQuiz1 = map[string]bool{
		"They are ready now.": true, "They will be ready tomorrow.": true,
		"Sixteen militia have been trained.":  true,
		"Eighteen militia have been trained.": true,
		"There are three bridges to repair.":  true,
		"There are four bridges to repair.":   true,
	}
	friWrongQuiz2 = map[string]bool{
		"They are in a secluded bay, near Miscellania.":            true,
		"They are in a secluded bay, near Rellekka.":               true,
		"They will be given some fine ale and meat.":               true,
		"They will be given some party hats and balloons.":         true,
		"Chieftain Brundt of Rellekka has been helping Neitiznot.": true,
		"Advisor Ghrim of Miscellania has been helping Neitiznot.": true,
	}
)

type friTaxSpec struct {
	flag    int
	variant string
}

var (
	friWindowTax = map[int]friTaxSpec{
		friFlosiNPC:    {friTaxFlosi, "return-to-jatizso-tax-time-windows-flosi-dalksson"},
		friKeepaNPC:    {friTaxKeepa, "return-to-jatizso-tax-time-windows-keepa-kettilon"},
		friVanliggaNPC: {friTaxVanligga, "return-to-jatizso-tax-time-windows-vanligga-gastfrihet"},
		friSkuliNPC:    {friTaxSkuli, "return-to-jatizso-tax-time-windows-skuli-myrka"},
		friRaumNPC:     {friTaxRaum, "return-to-jatizso-tax-time-windows-raum-urda-stein"},
	}
	friBeardTax = map[int]friTaxSpec{
		friRaumNPC:  {friTaxRaum, "return-to-jatizso-tax-time-beards-raum-urda-stein"},
		friFlosiNPC: {friTaxFlosi, "return-to-jatizso-tax-time-beards-flosi-dalksson"},
		friHringNPC: {friTaxHring, "return-to-jatizso-tax-time-beards-hring-hring"},
		friSkuliNPC: {friTaxSkuli, "return-to-jatizso-tax-time-beards-skuli-myrka"},
		friKeepaNPC: {friTaxKeepa, "return-to-jatizso-tax-time-beards-keepa-kettilon"},
	}
	friAfterTax = map[int]string{
		friVanliggaNPC: "return-to-jatizso-returning-with-beard-taxes-talking-to-vanligga",
		friKeepaNPC:    "return-to-jatizso-returning-with-beard-taxes-talking-to-keepa",
		friSkuliNPC:    "return-to-jatizso-returning-with-beard-taxes-talking-to-skuli-flosi-raum-hring",
		friFlosiNPC:    "return-to-jatizso-returning-with-beard-taxes-talking-to-skuli-flosi-raum-hring",
		friRaumNPC:     "return-to-jatizso-returning-with-beard-taxes-talking-to-skuli-flosi-raum-hring",
		friHringNPC:    "return-to-jatizso-returning-with-beard-taxes-talking-to-skuli-flosi-raum-hring",
	}
)

type fremennikIsles struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu   sync.Mutex
	king map[*game.Player]*game.NPC
}

func (f *fremennikIsles) stage(p *game.Player) int { return f.quest.GetStage(p) }

func (f *fremennikIsles) setStage(p *game.Player, value int) {
	if f.stage(p) != value {
		f.quest.SetStage(p, value)
	}
}

func friFlag(p *game.Player, attr string, bit int) bool {
	return p81Attr(p, attr)&bit != 0
}

func friSetFlag(p *game.Player, attr string, bit int) {
	p.SetAttribute(attr, p81Attr(p, attr)|bit)
}

func friEquipped(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return 0
	}
	return p.Equipment().ItemAt(slot).ID()
}

func friJesterWorn(p *game.Player) bool {
	return friEquipped(p, game.HeadSlot) == friJesterHatItem &&
		friEquipped(p, game.BodySlot) == friJesterTopItem &&
		friEquipped(p, game.LegSlot) == friJesterLegItem &&
		friEquipped(p, game.FeetSlot) == friJesterBootItem
}

func friHandsFree(p *game.Player) bool {
	return friEquipped(p, game.WeaponSlot) < 1 &&
		friEquipped(p, game.ShieldSlot) < 1
}

func friCarriedOrWorn(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	if p == nil || p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == itemID {
			return true
		}
	}
	return false
}

func friIsFull(p *game.Player) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().IsFull()
}

func (f *fremennikIsles) performances(p *game.Player) int {
	return p81Attr(p, friAttrPerfs)
}

func (f *fremennikIsles) bridges(p *game.Player) int {
	return p81Attr(p, friAttrBridges) & (friBridgeWest | friBridgeMiddle)
}

func (f *fremennikIsles) bothBridges(p *game.Player) bool {
	return f.bridges(p) == friBridgeWest|friBridgeMiddle
}

func (f *fremennikIsles) windowDone(p *game.Player) bool {
	return p81Attr(p, friAttrWindow)&friWindowMask == friWindowMask
}

func (f *fremennikIsles) beardDone(p *game.Player) bool {
	return p81Attr(p, friAttrBeard)&friBeardMask == friBeardMask
}

func (f *fremennikIsles) taxAmount(p *game.Player) int {
	return p81Attr(p, friAttrTax)
}

func (f *fremennikIsles) hasTaxBag(p *game.Player) bool {
	for _, id := range friTaxBagIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (f *fremennikIsles) updateTaxBag(p *game.Player) {
	for _, id := range friTaxBagIDs {
		if amount := p.Inventory().GetAmount(id); amount > 0 {
			p81Delete(p, id, amount)
		}
	}
	amount := f.taxAmount(p)
	itemID := friEmptyBagItem
	switch {
	case amount >= 29000:
		itemID = friBulgingBagItem
	case amount >= 20000:
		itemID = friHeftyBagItem
	case amount >= 10000:
		itemID = friNormalBagItem
	case amount > 0:
		itemID = friLightBagItem
	}
	p81Give(p, itemID, 1)
}

func (f *fremennikIsles) collectTax(p *game.Player, amount int, attr string, flag int) {
	p.SetAttribute(friAttrTax, f.taxAmount(p)+amount)
	friSetFlag(p, attr, flag)
	f.updateTaxBag(p)
}

func (f *fremennikIsles) trollKills(p *game.Player) int {
	return p81Attr(p, friAttrKills)
}

func friBorkRoll(min, max int) int {
	return min + rand.IntN(max-min+1)
}

func (f *fremennikIsles) claimBorkSupply(p *game.Player, bit, itemID, amount int) {
	if friFlag(p, friAttrBork, bit) {
		return
	}
	granted := p.Inventory().GetAddableAmount(game.NewItem(itemID, amount))
	if granted > 0 {
		p81Give(p, itemID, granted)
	} else {
		p.Inventory().Full()
	}
	friSetFlag(p, friAttrBork, bit)
}

type friOreTier struct {
	itemID int
	amount int
	word   string
	ore    string
}

func friMiningTier(p *game.Player) friOreTier {
	switch mining := p.Skills().MaxLevel(game.SkillMining); {
	case mining >= 55:
		return friOreTier{friMithrilOreItem, 6, "six", "mithril"}
	case mining >= 2:
		return friOreTier{friCoalItem, 7, "seven", "coal"}
	}
	return friOreTier{friTinOreItem, 8, "eight", "tin"}
}

func (f *fremennikIsles) hasTaskOres(p *game.Player) bool {
	tier := friMiningTier(p)
	return p81Has(p, tier.itemID, tier.amount)
}

func (f *fremennikIsles) fillText(p *game.Player, text string) string {
	tier := friMiningTier(p)
	remaining := 10 - f.trollKills(p)
	if remaining < 0 {
		remaining = 0
	}
	return strings.NewReplacer(
		"[six/seven/eight]", tier.word,
		"[tin/coal/mithril]", tier.ore,
		"[amount]", strconv.Itoa(friOreRewardCoins),
		"[X]", strconv.Itoa(remaining),
		"[number]", "1",
	).Replace(text)
}

func friYakCraftingLevel(p *game.Player) int {
	max := p.Skills().MaxLevel(game.SkillCrafting)
	if current := p.Skills().CurrentLevel(game.SkillCrafting); current > max {
		return current
	}
	return max
}

func (f *fremennikIsles) ferry(p *game.Player, route string, fallback game.Location) {
	request := &FerriesTravelEvent{Player: p, Route: route}
	f.api.EmitCustomEvent("ferries:travel", request)
	if !request.Handled {
		p81Move(p, fallback)
	}
}

func (f *fremennikIsles) play(p *game.Player, npcID int, variant string) bool {
	if variant == "" {
		return false
	}
	f.rt.startTranscript(p, npcID, friPage, variant, nil)
	return true
}

func (f *fremennikIsles) waitChatbox(p *game.Player, run func()) {
	if f.rt.taskManager() == nil {
		run()
		return
	}
	var step func()
	step = func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			f.rt.p81Later(p, 1, step)
			return
		}
		run()
	}
	f.rt.p81Later(p, 1, step)
}

func (f *fremennikIsles) playChain(p *game.Player, npcID int, variants []string, onDone func()) {
	queue := append([]string(nil), variants...)
	var next func()
	next = func() {
		if !p.IsRegistered() {
			return
		}
		if len(queue) == 0 {
			if onDone != nil {
				onDone()
			}
			return
		}
		variant := queue[0]
		queue = queue[1:]
		f.play(p, npcID, variant)
		f.waitChatbox(p, next)
	}
	next()
}

func (f *fremennikIsles) performFirst(p *game.Player, npcID int) {
	f.playChain(p, npcID, []string{
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-talking-to-mawnis",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-mawnis-instructions",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-honour-guard-overhead-during-the-performance",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-friedleif-and-thakkrad-s-plans",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-after-a-successful-performance",
	}, func() {
		if f.stage(p) == friStageMission {
			p.SetAttribute(friAttrPerfs, f.performances(p)+1)
			f.setStage(p, friStagePerformed)
		}
	})
}

func (f *fremennikIsles) performAgain(p *game.Player, npcID int) {
	f.playChain(p, npcID, []string{
		"jestering-again-performing-for-the-burgher-again-talking-to-mawnis-burowgar",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-mawnis-instructions",
		"jestering-again-performing-for-the-burgher-again-friedleif-and-thakkrad-s-plans",
		"your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-after-a-successful-performance",
	}, func() {
		if f.stage(p) == friStageBeardPay {
			p.SetAttribute(friAttrPerfs, f.performances(p)+1)
			friSetFlag(p, friAttrMission2, 2)
			p.SendMessage("You finish entertaining the Burgher and overhear the plans.")
		}
	})
}

// ---- variant selection ----

func (f *fremennikIsles) mordVariant(p *game.Player, npcID int) string {
	stage := f.stage(p)
	if npcID == friMordRellNPC {
		if stage >= friStageHead {
			return "returning-victorious-talking-to-mord-gunnars"
		}
		return "starting-off-learning-about-jatizso-talking-to-mord-gunnars-in-rellekka"
	}
	switch {
	case stage >= friStageHead:
		return "returning-victorious-talking-to-mord-gunnars"
	case stage >= friStageWindowTax:
		return "return-to-jatizso-after-becoming-a-tax-collector-talking-to-mord-gunnars-on-jatizso"
	case stage >= friStageMission && stage <= friStagePerformed:
		return "jestering-around-before-departing-from-jatizso-talking-to-mord-gunnars"
	}
	return "starting-off-learning-about-jatizso-talking-to-mord-gunnars-in-jatizso"
}

func (f *fremennikIsles) mariaVariant(p *game.Player, npcID int) string {
	stage := f.stage(p)
	if npcID == friMariaRellNPC {
		switch {
		case stage >= friStageSpy:
			return "burgher-buddy-after-relaying-the-information-talking-to-maria-gunnars-in-relleka"
		case stage >= friStageOres:
			return "jestering-around-learning-about-neitiznot-talking-to-maria-gunnars-at-relleka"
		}
		return "starting-off-learning-about-jatizso-talking-to-maria-gunnars"
	}
	if stage >= friStageSpy {
		return "burgher-buddy-after-relaying-the-information-talking-to-maria-gunnars-in-neitiznot"
	}
	return "jestering-around-learning-about-neitiznot-talking-to-maria-gunnars-on-neitiznot"
}

func (f *fremennikIsles) thakkradVariant(p *game.Player) string {
	stage := f.stage(p)
	switch {
	case f.quest.IsComplete(p):
		return "post-quest-talking-to-thakkrad"
	case stage >= friStageChampion:
		return "gear-of-a-champion-swearing-your-oaths-talking-to-thakkrad"
	case stage >= friStageDecreeDel:
		if p81Has(p, friYakHideItem, 1) || p81Has(p, friCuredHideItem, 1) {
			return "gear-of-a-champion-making-yak-hide-armor-talking-with-thakkrad-or-maris-with-yak-hide"
		}
		return "gear-of-a-champion-learning-about-the-gear-talking-to-thakkrad"
	case stage >= friStageBridges:
		return "bridge-building-after-learning-about-mawnis-plans-talking-to-thakkrad"
	case stage == friStageLogs:
		return "bridge-building-repairing-the-bridges-talking-to-thakkrad"
	case stage == friStageRopes:
		return "bridge-building-split-log-delivery"
	case stage == friStageSpy:
		return "rope-gathering-talking-to-fridleif-or-thakkrad"
	case stage >= friStageOres:
		return "jestering-around-first-meetings-in-neitiznot-talking-to-thakkrad"
	}
	return ""
}

func (f *fremennikIsles) fridleifVariant(p *game.Player) string {
	stage := f.stage(p)
	switch {
	case f.quest.IsComplete(p):
		return "post-quest-talking-to-fridleif"
	case stage >= friStageChampion:
		return "gear-of-a-champion-swearing-your-oaths-talking-to-fridleif"
	case stage >= friStageDecreeDel:
		return "gear-of-a-champion-learning-about-the-gear-talking-to-fridleif"
	case stage >= friStageBridges:
		return "bridge-building-after-learning-about-mawnis-plans-talking-to-fridleif"
	case stage == friStageLogs:
		return "bridge-building-repairing-the-bridges-talking-to-fridleif-shieldson"
	case stage == friStageRopes:
		return "bridge-building-split-log-delivery"
	case stage == friStageSpy:
		return "rope-gathering-talking-to-fridleif-or-thakkrad"
	case stage >= friStageOres:
		return "jestering-around-first-meetings-in-neitiznot-talking-to-fridleif"
	}
	return ""
}

func (f *fremennikIsles) slugVariant(p *game.Player) string {
	stage := f.stage(p)
	switch {
	case f.quest.IsComplete(p):
		return ""
	case stage >= friStageAgain:
		return "jestering-again-reporting-in-talking-to-slug-again"
	case stage == friStageBeardPay:
		if !friFlag(p, friAttrMission2, 1) {
			friSetFlag(p, friAttrMission2, 1)
			return "jestering-again-meeting-with-slug-again"
		}
		if friFlag(p, friAttrMission2, 2) {
			return "jestering-again-reporting-in-talking-to-slug"
		}
		return "jestering-again-meeting-with-slug-again"
	case stage >= friStageSpy:
		if stage == friStageSpy {
			return "rope-gathering-talking-to-slug"
		}
		return "burgher-buddy-after-relaying-the-information-talking-to-slug-again"
	case stage == friStagePerformed:
		return "burgher-buddy-reporting-to-slug"
	case stage == friStageMission ||
		(stage == friStageOres && !friFlag(p, friAttrMission, 1)):
		if friFlag(p, friAttrMission, 1) {
			return "your-mission-should-you-choose-to-accept-it-after-discussing-the-mission-talking-to-slug-again"
		}
		return "your-mission-should-you-choose-to-accept-it-meeting-slug"
	}
	return ""
}

func (f *fremennikIsles) guardVariant(p *game.Player) string {
	switch stage := f.stage(p); {
	case stage == friStageStarted || stage == friStageTuna:
		return "starting-off-first-meetings-in-jatizso-talking-to-the-throne-room-guard"
	case stage == friStageOre:
		return "starting-off-tuna-delivery-talking-to-the-throne-room-guard"
	case stage >= friStageSpy && stage <= friStageBeardPay:
		return "burgher-buddy-after-relaying-the-information-speaking-to-the-throne-room-guard"
	}
	return ""
}

func (f *fremennikIsles) borkVariant(p *game.Player) string {
	if f.stage(p) < friStageChampion || f.quest.IsComplete(p) {
		return ""
	}
	if p81Attr(p, friAttrBork) == friBorkFood|friBorkStrength|friBorkPrayer {
		return "facing-the-trolls-talking-to-bork-after-claiming-all-supplies"
	}
	return "facing-the-trolls-talking-to-bork"
}

func (f *fremennikIsles) taxVariant(p *game.Player, npcID int) string {
	stage := f.stage(p)
	if npcID == friEricNPC {
		switch stage {
		case friStageWindowTax:
			return "return-to-jatizso-tax-time-windows-eric"
		case friStageWindowPay:
			return "return-to-jatizso-tax-time-beards-eric"
		}
		return ""
	}
	switch {
	case stage == friStageMission && friJesterMerchants[npcID]:
		return "jestering-around-before-departing-from-jatizso-talking-to-skuli-raum-or-hring"
	case stage == friStageWindowTax:
		spec, ok := friWindowTax[npcID]
		if !ok {
			return ""
		}
		if friFlag(p, friAttrWindow, spec.flag) {
			return "return-to-jatizso-tax-time-windows-talking-to-a-taxed-merchant-again"
		}
		return spec.variant
	case stage == friStageWindowPay:
		spec, ok := friBeardTax[npcID]
		if !ok {
			return ""
		}
		if friFlag(p, friAttrBeard, spec.flag) {
			return "return-to-jatizso-tax-time-beards-talking-to-a-taxed-merchant-again"
		}
		return spec.variant
	case stage == friStageBeardPay:
		return friAfterTax[npcID]
	case stage == friStageOre && npcID == friFlosiNPC:
		return "starting-off-ore-delivery-talking-to-flosi-dalksson"
	case stage < friStageOres && npcID == friKeepaNPC:
		return "starting-off-first-meetings-in-jatizso-talking-to-keepa-kettilon"
	case stage < friStageOres && npcID == friVanliggaNPC:
		return "starting-off-first-meetings-in-jatizso-talking-to-vanligga-gastfrihet"
	}
	return ""
}

func (f *fremennikIsles) thorkelVariant(p *game.Player) string {
	stage := f.stage(p)
	switch {
	case f.quest.IsComplete(p):
		return ""
	case stage == friStageStarted:
		return "starting-off-first-meetings-in-jatizso-talking-to-thorkel"
	case stage == friStageTuna:
		return "starting-off-tuna-delivery-talking-to-thorkel"
	case stage == friStageOre:
		return "starting-off-ore-delivery-talking-to-thorkel"
	case stage >= friStageOres && stage <= friStagePerformed:
		return "jestering-around-before-departing-from-jatizso-talking-to-thorkel"
	case stage == friStageBridges:
		return "return-to-jatizso-becoming-a-tax-collector-talking-to-thorkel"
	case stage == friStageWindowTax:
		return "return-to-jatizso-after-becoming-a-tax-collector-talking-to-thorkel"
	case stage == friStageWindowPay:
		return "return-to-jatizso-returning-with-the-window-taxes-talking-to-thorkel"
	case stage == friStageBeardPay:
		return "return-to-jatizso-returning-with-beard-taxes-talking-to-thorkel"
	}
	return ""
}

func (f *fremennikIsles) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	var variant string
	switch {
	case friMordIDs[npcID]:
		variant = f.mordVariant(p, npcID)
	case npcID == friMariaRellNPC || npcID == friMariaNeitNPC:
		variant = f.mariaVariant(p, npcID)
	case npcID == friThorkelNPC:
		variant = f.thorkelVariant(p)
	case friThakkradIDs[npcID]:
		variant = f.thakkradVariant(p)
	case friFridleifIDs[npcID]:
		variant = f.fridleifVariant(p)
	case npcID == friSlugNPC:
		variant = f.slugVariant(p)
	case friGuardIDs[npcID]:
		variant = f.guardVariant(p)
	case friHonourIDs[npcID]:
		if stage := f.stage(p); stage >= friStageOres && stage <= friStagePerformed {
			variant = "jestering-around-first-meetings-in-neitiznot-talking-to-an-honour-guard"
		}
	case npcID == friBorkNPC:
		variant = f.borkVariant(p)
	case friTaxNPCIDs[npcID]:
		variant = f.taxVariant(p, npcID)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(friPage, variant)
}

// ---- Talk-to interception ----

func (f *fremennikIsles) talkToKing(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != friKingNPC {
		return false
	}
	p, stage := event.Player, f.stage(event.Player)
	switch {
	case f.quest.IsComplete(p) || stage >= friStageHead:
		return f.play(p, friKingNPC, "post-quest-talking-to-king-sorvott")
	case stage >= friStageChampion:
		return f.play(p, friKingNPC, "facing-the-trolls-talking-to-king-sorvott-after-the-start-of-the-battle")
	case stage >= friStageDecreeDel:
		return f.play(p, friKingNPC, "gear-of-a-champion-learning-about-the-gear-talking-to-king-sorvott")
	case stage == friStageDecree:
		return f.play(p, friKingNPC, "jestering-again-reporting-in-talking-to-king-sorvott-again")
	case stage == friStageAgain:
		return f.play(p, friKingNPC, "jestering-again-reporting-in-returning-to-king-sorvott")
	case stage == friStageBeardPay:
		return f.play(p, friKingNPC, "jestering-again-after-discussing-the-new-mission-talking-to-king-sorvott")
	case stage == friStageWindowPay:
		if f.beardDone(p) {
			return f.play(p, friKingNPC, "return-to-jatizso-returning-with-beard-taxes-talking-to-king-sorvott-or-thorkel")
		}
		return f.play(p, friKingNPC, "return-to-jatizso-returning-with-the-window-taxes-talking-to-king-sorvott-again")
	case stage == friStageWindowTax:
		if !f.hasTaxBag(p) {
			if !friIsFull(p) {
				p.SetAttribute(friAttrTax, 0)
				p81Give(p, friEmptyBagItem, 1)
			}
			return f.play(p, friKingNPC, "return-to-jatizso-tax-bag-interactions-reclaiming-tax-bag-if-lost")
		}
		if f.windowDone(p) {
			return f.play(p, friKingNPC, "return-to-jatizso-returning-with-the-window-taxes-talking-to-king-sorvott")
		}
		return f.play(p, friKingNPC, "return-to-jatizso-after-becoming-a-tax-collector-talking-to-king-sorvott-again")
	case stage == friStageBridges:
		return f.play(p, friKingNPC, "return-to-jatizso-becoming-a-tax-collector-talking-to-king-sorvott")
	case stage == friStageOre:
		return f.play(p, friKingNPC, "starting-off-ore-delivery-talking-to-king-sorvott-iv")
	case stage == friStageTuna:
		return f.play(p, friKingNPC, "starting-off-tuna-delivery-talking-to-king-sorvott-iv")
	case stage >= friStageOres:
		return f.play(p, friKingNPC, "jestering-around-before-departing-from-jatizso-talking-to-king-sorvott")
	}
	f.setStage(p, friStageTuna)
	return f.play(p, friKingNPC, "starting-off-talking-to-king-sorvott-iv")
}

func (f *fremennikIsles) talkToMawnis(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !friMawnisIDs[event.NpcID] {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, f.stage(event.Player)
	switch {
	case f.quest.IsComplete(p):
		return f.play(p, npcID, "post-quest-talking-to-mawnis-burowgar")
	case stage >= friStageHead:
		return f.play(p, npcID, "returning-victorious-returning-to-mawnis-victorious")
	case stage >= friStageChampion:
		return f.play(p, npcID, "gear-of-a-champion-swearing-your-oaths-talking-to-mawnis")
	case stage == friStageArmour:
		if friCarriedOrWorn(p, friShieldItem) {
			f.setStage(p, friStageChampion)
			return f.play(p, npcID, "gear-of-a-champion-swearing-your-oaths-talking-to-mawnis")
		}
		return f.play(p, npcID, "gear-of-a-champion-making-the-neitiznot-shield-talking-to-mawnis-before-making-the-shield")
	case stage == friStageDecreeDel:
		switch {
		case friCarriedOrWorn(p, friYakBodyItem) && friCarriedOrWorn(p, friYakLegsItem):
			f.setStage(p, friStageArmour)
			return f.play(p, npcID, "gear-of-a-champion-making-yak-hide-armor-talking-to-mawnis-after-making-a-full-set-of-yak-hide")
		case friCarriedOrWorn(p, friYakBodyItem) || friCarriedOrWorn(p, friYakLegsItem):
			return f.play(p, npcID, "gear-of-a-champion-making-yak-hide-armor-talking-to-mawnis-after-having-made-one-piece-of-yak-hide-armour")
		}
		return f.play(p, npcID, "gear-of-a-champion-learning-about-the-gear-talking-to-mawnis-again")
	case stage == friStageDecree:
		return f.play(p, npcID, "gear-of-a-champion-learning-about-the-gear-talking-to-mawnis-burowgar")
	case stage >= friStageBeardPay:
		if friJesterWorn(p) && friHandsFree(p) && stage == friStageBeardPay &&
			friFlag(p, friAttrMission2, 1) && !friFlag(p, friAttrMission2, 2) {
			f.performAgain(p, npcID)
			return true
		}
		return f.play(p, npcID, "return-to-jatizso-after-becoming-a-tax-collector-talking-to-mawnis-burowgar")
	case stage >= friStageBridges:
		return f.play(p, npcID, "return-to-jatizso-after-becoming-a-tax-collector-talking-to-mawnis-burowgar")
	case stage == friStageLogs:
		if f.bothBridges(p) {
			return f.play(p, npcID, "bridge-building-talking-to-mawnis-after-repairing-both-bridges")
		}
		return f.play(p, npcID, "bridge-building-repairing-the-bridges-talking-to-mawnis")
	case stage == friStageRopes:
		return f.play(p, npcID, "bridge-building-split-log-delivery")
	case stage >= friStageSpy:
		return f.play(p, npcID, "burgher-buddy-talking-to-mawnis-burowgar")
	case stage >= friStageMission:
		switch {
		case friJesterWorn(p) && friHandsFree(p) && f.performances(p) == 0:
			f.performFirst(p, npcID)
			return true
		case friJesterWorn(p) && friHandsFree(p):
			return f.play(p, npcID, "burgher-buddy-talking-to-mawnis-burowgar")
		}
		return f.play(p, npcID, "jestering-around-first-meetings-in-neitiznot-talking-to-mawnis")
	case stage >= friStageOres:
		return f.play(p, npcID, "jestering-around-first-meetings-in-neitiznot-talking-to-mawnis")
	}
	return false
}

func (f *fremennikIsles) talkToKjedelig(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != friKjedeligNPC && event.NpcID != friTrogenNPC) {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, f.stage(event.Player)
	switch {
	case f.quest.IsComplete(p) || stage >= friStageHead:
		return f.play(p, npcID, "post-quest-talking-to-trogen-or-kjedelig")
	case stage >= friStageBeardPay:
		return f.play(p, npcID, "jestering-again-after-discussing-the-new-mission-talking-to-trogen-or-kjedelig")
	case stage >= friStageRopes:
		return f.play(p, npcID, "rope-gathering-talking-to-kjedelig-or-trogen")
	case stage == friStageSpy:
		return f.play(p, npcID, "burgher-buddy-after-relaying-the-information-talking-to-kjedelig-or-trogen")
	case stage == friStagePerformed:
		return f.play(p, npcID, "your-mission-should-you-choose-to-accept-it-performing-for-the-burgher-talking-to-kjedelig-or-trogen-after-the-performance")
	case stage == friStageMission:
		return f.play(p, npcID, "your-mission-should-you-choose-to-accept-it-after-discussing-the-mission-talking-to-kjedelig-or-trogen")
	case stage >= friStageOres:
		return f.play(p, npcID, "jestering-around-first-meetings-in-neitiznot-talking-to-kjedelig-or-trogen")
	}
	return false
}

// Tax merchants and post-quest Maria fall back to their own
// pages when the quest selector has no variant.
func (f *fremennikIsles) handleSpecialTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID := event.Player, event.NpcID
	if npcID == friMariaRellNPC || npcID == friMariaNeitNPC {
		if !f.quest.IsComplete(p) {
			return false
		}
		event.Handled = true
		f.rt.startTranscript(p, npcID, "Maria Gunnars", "after-the-fremennik-isles", nil)
		return true
	}
	if !friTaxNPCIDs[npcID] || npcID == friEricNPC {
		return false
	}
	if f.taxVariant(p, npcID) != "" {
		return false
	}
	stage := f.stage(p)
	var page, variant string
	switch npcID {
	case friKeepaNPC:
		page = "Keepa Kettilon"
		variant = "standard-dialogue-during-the-fremennik-isles"
		if f.quest.IsComplete(p) {
			variant = "standard-dialogue-after-completing-the-fremennik-isles"
		}
	case friVanliggaNPC:
		page = "Vanligga Gastfrihet"
		variant = "standard-dialogue-during-the-dwarves-visit-in-the-fremennik-isles"
		if f.quest.IsComplete(p) {
			variant = "standard-dialogue-after-completing-the-fremennik-isles"
		}
	case friBrendtNPC, friGrundtNPC:
		page = "Brendt"
		if npcID == friGrundtNPC {
			page = "Grundt"
		}
		variant = "standard-dialogue-before-delivering-their-ore-during-the-fremennik-isles"
		if stage >= friStageOres {
			variant = "standard-dialogue-after-delivering-their-ore-during-the-fremennik-isles"
		}
	default:
		switch npcID {
		case friHringNPC:
			page = "Hring Hring"
		case friFlosiNPC:
			page = "Flosi Dalksson"
		case friRaumNPC:
			page = "Raum Urda-Stein"
		default:
			page = "Skuli Myrka"
		}
		variant = "standard-dialogue-after-completing-the-fremennik-isles"
	}
	event.Handled = true
	f.rt.startTranscript(p, npcID, page, variant, nil)
	return true
}

func (f *fremennikIsles) requestBorkSupplies(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return f.play(event.Player, friBorkNPC, f.borkVariant(event.Player))
}

// ---- prose conditions (by anchor step id, as upstream) ----

func (f *fremennikIsles) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "pEn5t-", "Ihp3aT":
		return p81Answer(f.stage(p) == 0)
	case "0rRl59", "CHFIjB":
		return p81Answer(f.stage(p) >= friStageStarted)
	case "KDJ7LL":
		return p81Answer(!p81Has(p, friRawTunaItem, 1))
	case "Aa7pB6", "wJcHc0":
		return p81Answer(!f.hasTaskOres(p))
	case "NseFrF", "Qj6hNK", "uP2k1l", "YFprXs", "_9rRGH",
		"pYRUcM", "PreHMM", "ljfnvX":
		return p81Answer(false)
	case "nKdzca":
		return p81Answer(f.hasTaskOres(p))
	case "JEjU1i", "CrpWLp", "mCwnq6", "1BjIWa", "5iTF6h", "PKLYSc":
		return p81Answer(!friJesterWorn(p))
	case "O3J1XZ", "D1TxsH", "a-jUlK", "rsXsfL", "6vCR1K", "gLn0VV",
		"lbdY6-", "MUf_hf":
		return p81Answer(friJesterWorn(p))
	case "UyCdVb", "a7ZgpO":
		return p81Answer(!friJesterWorn(p) || !friHandsFree(p))
	case "oMZvSG", "4zwUdT":
		return p81Answer(friJesterWorn(p) && friHandsFree(p))
	case "Jn9dc7":
		return p81Answer(!friHandsFree(p))
	case "PPEKkE":
		return p81Answer(friHandsFree(p))
	case "MAaagt", "vbhvWF":
		return p81Answer(f.performances(p) == 0)
	case "XA0BKe", "oaDAxB":
		return p81Answer(f.performances(p) >= 1)
	case "NBJO9v":
		return p81Answer(friFlag(p, friAttrQuiz1, 1))
	case "ijpsrW":
		return p81Answer(!friFlag(p, friAttrQuiz1, 1))
	case "tYygYD":
		return p81Answer(friFlag(p, friAttrQuiz2, 1))
	case "287ies":
		return p81Answer(!friFlag(p, friAttrQuiz2, 1))
	case "kakqfB":
		return p81Answer(f.stage(p) == friStagePerformed)
	case "OXI8pU":
		return p81Answer(f.stage(p) >= friStageSpy)
	case "m_yatk":
		return p81Answer(!p81Has(p, friRopeItem, 8))
	case "6F5gJ8":
		return p81Answer(p81Has(p, friRopeItem, 8))
	case "0Xwlzn":
		return p81Answer(!p81Has(p, friSplitLogItem, 8))
	case "mbbV8v":
		return p81Answer(p81Has(p, friSplitLogItem, 8))
	case "bt6eVE", "Zt6EoJ", "BZnaLO", "vq3AEQ", "jMiinL", "GCHRv5",
		"nOYHTU", "NfJoRW", "nLcM2V", "L-f5Z-":
		return p81Answer(friIsFull(p))
	case "betCeN", "bOd05N", "5K-AD4", "44rIyz", "UlKKWs", "z0HNXe",
		"IlGs38", "vqsAhz", "eSUzAi", "2S1YkU":
		return p81Answer(!friIsFull(p))
	case "q_p22M", "9vmJbL", "AA2I5B", "736YVn", "W8BZBc", "H8zpqG":
		return p81Answer(true)
	case "Wyf_Jl", "bY8ffg", "bckxrK", "H3s5Mf", "_musjU", "xEmceu",
		"AJC842", "-LQCx1", "sRfY49":
		return p81Answer(false)
	case "lkRiBG", "J1kYcm":
		return p81Answer(!p81Has(p, coinsItemID, 5000))
	case "i5eQrG", "jPVtKK":
		return p81Answer(p81Has(p, coinsItemID, 5000))
	case "0wQ3r_":
		return p81Answer(friFlag(p, friAttrVanligga, 1))
	case "dGMcQh":
		return p81Answer(friFlag(p, friAttrVanligga, 2))
	case "BsZ_-S", "xcVcnH":
		return p81Answer(p81Has(p, friDecreeItem, 1))
	case "gEgCmn", "R7FqIP":
		return p81Answer(!p81Has(p, friDecreeItem, 1))
	case "lzWMaS":
		hides := p.Inventory().GetAmount(friYakHideItem)
		return p81Answer(p.Inventory().GetAmount(coinsItemID) < hides*5)
	case "FPmCig":
		return p81Answer(friYakCraftingLevel(p) < 43)
	case "i-PloP":
		return p81Answer(friYakCraftingLevel(p) < 46)
	case "gIFdLS":
		return p81Answer(!p81Has(p, friThreadItem, 1))
	case "x7_Wwx":
		return p81Answer(p81Has(p, friCuredHideItem, 1) &&
			!p81Has(p, friCuredHideItem, 2))
	case "KtQjLp":
		return p81Answer(p81Has(p, friCuredHideItem, 2) &&
			p81Has(p, friThreadItem, 1) && !p81Has(p, friYakBodyItem, 1) &&
			friYakCraftingLevel(p) >= 46)
	case "FfydyU":
		return p81Answer(p81Has(p, friCuredHideItem, 1) &&
			p81Has(p, friThreadItem, 1) && !p81Has(p, friYakLegsItem, 1) &&
			friYakCraftingLevel(p) >= 43)
	case "75_TlB":
		return p81Answer(!p81Has(p, friHeadItem, 1))
	case "M7cMyx":
		return p81Answer(p81Has(p, friHeadItem, 1))
	case "nZc9RC":
		return p81Answer(!p81Has(p, friHelmItem, 1))
	case "Rvj2pC":
		return p81Answer(p81Has(p, friHelmItem, 1))
	case "MQWKLI":
		return p81Answer(!p81Has(p, coinsItemID, friHelmPrice))
	}
	return nil
}

// ---- start hook / choices ----

var friRequiredSkills = []struct {
	skill int
	level int
	label string
}{
	{game.SkillAgility, 40, "Agility"},
	{game.SkillConstruction, 20, "Construction"},
}

func (f *fremennikIsles) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != friStartHook || !friMordIDs[event.NPCID] {
		return
	}
	p := event.Player
	if f.stage(p) != 0 {
		return
	}
	met := true
	for _, req := range friRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label + " level of at least " +
				strconv.Itoa(req.level) + " to start this quest.")
			met = false
		}
	}
	if !k132aQuestComplete(f.rt, p, "fremennik_trials") {
		p.SendMessage("You must complete The Fremennik Trials to start this quest.")
		met = false
	}
	if met {
		f.setStage(p, friStageStarted)
	}
}

func friMawnisRefusal(p *game.Player) string {
	coins := p.Inventory().GetAmount(coinsItemID)
	if coins < friHelmPrice {
		return "You don't have enough coins."
	}
	// Paying with the whole stack frees its slot.
	if p81FreeSlots(p) < 1 && coins != friHelmPrice {
		return "You don't have enough inventory space."
	}
	return ""
}

func (f *fremennikIsles) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	switch {
	case npcID == friSlugNPC:
		switch {
		case option == "Free stuff please.":
			friSetFlag(p, friAttrMission, 1)
			f.setStage(p, friStageMission)
		case option == "Yes I have.":
			p.SetAttribute(friAttrQuiz1, 1)
		case option == "Yes, I am.":
			p.SetAttribute(friAttrQuiz2, 1)
		case friWrongQuiz1[option]:
			p.SetAttribute(friAttrQuiz1, 0)
		case friWrongQuiz2[option]:
			p.SetAttribute(friAttrQuiz2, 0)
		}
	case npcID == friVanliggaNPC:
		switch option {
		case "I suppose I could pay the tax for you.":
			if p81Has(p, coinsItemID, 5000) {
				p81Delete(p, coinsItemID, 5000)
				f.collectTax(p, 5000, friAttrWindow, friTaxVanligga)
				friSetFlag(p, friAttrVanligga, 2)
			}
		case "Do you know what? I'll give you a refund.":
			if p81Has(p, coinsItemID, 5000) {
				p81Delete(p, coinsItemID, 5000)
				friSetFlag(p, friAttrVanligga, 4)
			}
		}
	case friThakkradIDs[npcID]:
		if option != "Cure all my hides." && option != "Cure one hide." {
			return
		}
		held := p.Inventory().GetAmount(friYakHideItem)
		count := held
		if option == "Cure one hide." && count > 1 {
			count = 1
		}
		if count <= 0 || p.Inventory().GetAmount(coinsItemID) < count*5 {
			p.SendMessage("You don't have enough gold to pay me!")
			return
		}
		p81Delete(p, coinsItemID, count*5)
		p81Delete(p, friYakHideItem, count)
		p81Give(p, friCuredHideItem, count)
		if count == 1 {
			p.SendMessage("Thakkrad cures the yak-hide for 5 coins.")
		} else {
			p.SendMessage("Thakkrad cures " + strconv.Itoa(count) +
				" yak-hides for " + strconv.Itoa(count*5) + " coins.")
		}
	case friMawnisIDs[npcID] && option == "Very well, I accept.":
		if refusal := friMawnisRefusal(p); refusal != "" {
			p.SendMessage(refusal)
			event.End = true
			return
		}
		p81Delete(p, coinsItemID, friHelmPrice)
		p81Give(p, friHelmItem, 1)
	}
}

// ---- actions / lines ----

func (f *fremennikIsles) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "itvaHf":
		f.ferry(p, "jatizso", friJatizsoLanding)
	case "ynQW7s", "BDz1Ek":
		route := "jatizso-back"
		if event.NPCID == friMariaNeitNPC {
			route = "neitiznot-back"
		}
		f.ferry(p, route, friRellekkaLanding)
	case "y8Zfde":
		f.ferry(p, "neitiznot", friNeitiznotLanding)
	case "Py3jqy":
		if p81Has(p, friRawTunaItem, 1) {
			p81Delete(p, friRawTunaItem, 1)
		}
		f.setStage(p, friStageOre)
	case "-UQEZy":
		if f.hasTaskOres(p) {
			tier := friMiningTier(p)
			p81Delete(p, tier.itemID, tier.amount)
		}
		event.Text = f.fillText(p, event.Text)
		event.Box = &game.NpcDialogueBox{Statement: true}
		f.setStage(p, friStageOres)
	case "02jNR_":
		p81Give(p, coinsItemID, friOreRewardCoins)
		event.Text = f.fillText(p, event.Text)
		event.Box = &game.NpcDialogueBox{Items: []int{coinsItemID}}
	case "U8RN0U":
		p81Give(p, coinsItemID, 2500)
		p.SetAttribute(friAttrQuiz1, 1)
		f.setStage(p, friStageSpy)
	case "30yZzw":
		// The rope is shown, not taken.
	case "UmIVU3", "2yLVYG":
		p81Give(p, coinsItemID, 1000)
		f.setStage(p, friStageRopes)
	case "ainyGK":
		p81Delete(p, friSplitLogItem, 8)
		p81Give(p, coinsItemID, 1500)
		f.setStage(p, friStageLogs)
	case "E92sz8":
		p81Give(p, coinsItemID, 1500)
		f.setStage(p, friStageBridges)
	case "lpQ4Zf":
		p81Give(p, friEmptyBagItem, 1)
		f.setStage(p, friStageWindowTax)
	case "x3P562":
		f.collectTax(p, 5000, friAttrWindow, friTaxFlosi)
	case "dskV53":
		f.collectTax(p, 5000, friAttrWindow, friTaxKeepa)
	case "wsGFGs":
		f.collectTax(p, 5000, friAttrWindow, friTaxVanligga)
		p.SetAttribute(friAttrVanligga, 1)
	case "IErB7_":
		f.collectTax(p, 6000, friAttrWindow, friTaxSkuli)
	case "DKkzB0":
		f.collectTax(p, 8000, friAttrWindow, friTaxRaum)
	case "oe4mzP":
		f.setStage(p, friStageWindowPay)
	case "Co4EZV":
		f.collectTax(p, 1000, friAttrBeard, friTaxRaum)
	case "ShJjk0":
		f.collectTax(p, 1000, friAttrBeard, friTaxFlosi)
	case "aMe04V":
		f.collectTax(p, 1000, friAttrBeard, friTaxHring)
	case "5OtiAA":
		f.collectTax(p, 1000, friAttrBeard, friTaxSkuli)
	case "5DLiYu":
		f.collectTax(p, 1000, friAttrBeard, friTaxKeepa)
	case "IH9HCp":
		for _, id := range friTaxBagIDs {
			if amount := p.Inventory().GetAmount(id); amount > 0 {
				p81Delete(p, id, amount)
			}
		}
		p.SetAttribute(friAttrTax, 0)
		f.setStage(p, friStageBeardPay)
	case "UIFAyO":
		p81Give(p, friCabbageItem, 1)
	case "7xNGn6":
		p81Give(p, coinsItemID, 2500)
		f.setStage(p, friStageAgain)
	case "Vwm25f", "Rp1aB3":
		if !friIsFull(p) {
			p81Give(p, friDecreeItem, 1)
		}
		f.setStage(p, friStageDecree)
	case "7DEjT7":
		if p81Has(p, friDecreeItem, 1) {
			p81Delete(p, friDecreeItem, 1)
		}
		f.setStage(p, friStageDecreeDel)
	case "1eVvoF":
		f.claimBorkSupply(p, friBorkFood, friTunaItem, friBorkRoll(8, 10))
	case "eJNB7e":
		f.claimBorkSupply(p, friBorkStrength, friStrengthPot, friBorkRoll(2, 4))
	case "eCZJLI":
		f.claimBorkSupply(p, friBorkPrayer, friPrayerPot, friBorkRoll(2, 4))
	case "57Z66s":
		if stage := f.stage(p); stage >= friStageChampion && stage < friStageTenTrolls {
			f.setStage(p, friStageTenTrolls)
		}
	case "3CHUQU", "m4TmXs":
		event.Handled = true
		remaining := 10 - f.trollKills(p)
		if remaining < 0 {
			remaining = 0
		}
		text := f.fillText(p, event.Text)
		text = regexp.MustCompile(`\bX\b`).ReplaceAllString(text, strconv.Itoa(remaining))
		p.SendMessage(text)
	case "xq4Jp-":
		if p81Has(p, friHeadItem, 1) {
			p81Delete(p, friHeadItem, 1)
		}
	case "fWsiWT":
		event.Handled = true
		event.End = true
		if !f.quest.IsComplete(p) {
			f.quest.Complete(p, CompleteOptions{})
		}
	}
}

var friBlankSpeakers = map[string]bool{
	"King Sorvott IV": true, "King Gjuki Sorvott IV": true,
	"Thorkel Silkbeard": true, "Mawnis Burowgar": true,
}

var friHrafnLine = regexp.MustCompile(`^(.*?)\s+\((.+)\)$`)

func (f *fremennikIsles) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.SpeakerID != nil && *event.SpeakerID == friHrafnNPC {
		match := friHrafnLine.FindStringSubmatch(event.Text)
		if match == nil {
			return
		}
		request := map[string]any{"player": p, "understands": false}
		f.api.EmitCustomEvent("catspeak:can-understand", request)
		understands, _ := request["understands"].(bool)
		if friCatspeakIDs[friEquipped(p, game.AmuletSlot)] || understands {
			event.Text = match[2]
		} else {
			event.Text = match[1]
		}
		return
	}
	if !friBlankSpeakers[event.DefinitionName] {
		return
	}
	for _, blank := range []string{
		"[six/seven/eight]", "[tin/coal/mithril]", "[amount]", "[X]", "[number]",
	} {
		if strings.Contains(event.Text, blank) {
			event.Text = f.fillText(p, event.Text)
			return
		}
	}
}

// ---- objects / items ----

func friBanked(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if p.Bank(tab).GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func (f *fremennikIsles) openJesterChest(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != friJesterChestObj ||
		!event.HasOption || event.Option != "Open" {
		return
	}
	p := event.Player
	event.Handled = true
	if f.stage(p) < friStageOres {
		p.SendMessage("You have no reason to open this chest.")
		return
	}
	var missing []int
	for _, itemID := range []int{friJesterHatItem, friJesterTopItem, friJesterLegItem, friJesterBootItem} {
		if !friCarriedOrWorn(p, itemID) && !friBanked(p, itemID) {
			missing = append(missing, itemID)
		}
	}
	if len(missing) == 0 {
		p.SetAttribute(friAttrChest, 1)
		p.SendMessage("You already have the full jester outfit.")
		return
	}
	if p81FreeSlots(p) < len(missing) {
		p.SendMessage("You need " + strconv.Itoa(len(missing)) +
			" free inventory spaces to take the jester outfit.")
		return
	}
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	p.SetAttribute(friAttrChest, 1)
	p.SendMessage("You take the jester outfit from the chest.")
}

func (f *fremennikIsles) bridgeInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	bit := 0
	runite := false
	switch {
	case friWestBridgeIDs[event.ObjectID]:
		bit = friBridgeWest
	case friMiddleBridgeIDs[event.ObjectID]:
		bit = friBridgeMiddle
	case friRuniteBridgeIDs[event.ObjectID]:
		runite = true
	default:
		return
	}
	p := event.Player
	if event.Definition == nil {
		return
	}
	option := ""
	if event.HasOption {
		option = event.Option
	} else if interactions := event.Definition.Interactions(); event.ClickType >= 0 && event.ClickType < len(interactions) {
		option = interactions[event.ClickType]
	}
	switch option {
	case "Repair":
		if runite {
			return
		}
		event.Handled = true
		if friFlag(p, friAttrBridges, bit) {
			f.play(p, friBorkNPC, "bridge-building-repairing-the-bridges-already-repaired")
			return
		}
		switch {
		case !p81Has(p, friKnifeItem, 1):
			p.SendMessage("You need a knife to trim the split logs to size.")
		case p.Skills().MaxLevel(game.SkillConstruction) < 20:
			p.SendMessage("You need a Construction level of at least 20 to repair this bridge.")
		case !p81Has(p, friSplitLogItem, 4) || !p81Has(p, friRopeItem, 4):
			p.SendMessage("You need four split logs and four ropes to repair this bridge.")
		default:
			p81Delete(p, friSplitLogItem, 4)
			p81Delete(p, friRopeItem, 4)
			friSetFlag(p, friAttrBridges, bit)
			p.SendMessage("You repair the bridge with the split logs and rope.")
			if f.bothBridges(p) {
				p.SendMessage("Both bridges are now repaired. You should report to Mawnis.")
			}
		}
	case "Walk-across":
		event.Handled = true
		if runite {
			if !f.quest.IsComplete(p) {
				f.play(p, friBorkNPC, "facing-the-trolls-trying-to-cross-the-runite-bridge")
				return
			}
		} else if !friFlag(p, friAttrBridges, bit) {
			f.play(p, friBorkNPC, "bridge-building-early-bridge-crossing")
			return
		}
		location := p.Location()
		location.Y += 8
		p81Move(p, location)
	}
}

func (f *fremennikIsles) caveEntrances(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case friEastCaveObj:
		event.Handled = true
		if f.stage(p) < friStageChampion {
			f.play(p, friBorkNPC, "facing-the-trolls-entering-the-troll-caves")
			return
		}
		f.playChain(p, friBorkNPC, []string{
			"facing-the-trolls-entering-the-troll-caves",
		}, func() { p81Move(p, friCaveLanding) })
	case friWestCaveObj, friMiddleCaveObj:
		event.Handled = true
		f.play(p, friBorkNPC, "facing-the-trolls-entering-the-troll-caves")
	}
}

func (f *fremennikIsles) caveBridge(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !friCaveBridgeIDs[event.ObjectID] {
		return
	}
	p := event.Player
	event.Handled = true
	switch stage := f.stage(p); {
	case stage >= friStageHead:
		p81Move(p, friLairLanding)
	case stage == friStageTenTrolls:
		f.spawnTrollKing(p)
		f.playChain(p, friTrollKingNPC, []string{
			"facing-the-trolls-facing-the-troll-king",
		}, func() { p81Move(p, friLairLanding) })
	default:
		p.SendMessage("Bork warns you that you must kill " +
			strconv.Itoa(10-f.trollKills(p)) +
			" more frenzied trolls before you can face their king.")
	}
}

func (f *fremennikIsles) spawnTrollKing(p *game.Player) {
	if p.IsBot {
		return
	}
	f.mu.Lock()
	current := f.king[p]
	f.mu.Unlock()
	if current != nil && current.IsRegistered() && current.CurrentHitpoints() > 0 {
		return
	}
	npc := p81SpawnOwner(f.api, friTrollKingNPC, friKingTile, p)
	if npc == nil {
		return
	}
	npc.SetMultiCombat(true)
	f.mu.Lock()
	f.king[p] = npc
	f.mu.Unlock()
}

func (f *fremennikIsles) spinningWheel(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != friWheelObj ||
		!p81Has(event.Player, friHairItem, 1) {
		return
	}
	p := event.Player
	event.Handled = true
	if p.Skills().MaxLevel(game.SkillCrafting) < 30 {
		p.SendMessage("You need a Crafting level of at least 30 to spin yak hair into rope.")
		return
	}
	hair := p.Inventory().GetAmount(friHairItem)
	p81Delete(p, friHairItem, hair)
	p81Give(p, friRopeItem, hair)
	p.SendMessage("You spin the yak hair into rope.")
}

func (f *fremennikIsles) handleObject(event *plugins.ObjectInteractionEvent) {
	f.openJesterChest(event)
	if event != nil && event.Handled {
		return
	}
	f.bridgeInteraction(event)
	if event != nil && event.Handled {
		return
	}
	f.caveEntrances(event)
	if event != nil && event.Handled {
		return
	}
	f.caveBridge(event)
	if event != nil && event.Handled {
		return
	}
	f.spinningWheel(event)
}

func (f *fremennikIsles) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled ||
		event.NpcID != friHrafnNPC || event.ItemID != friRawTunaItem {
		return
	}
	p := event.Player
	event.Handled = true
	if p81Has(p, friRawTunaItem, 1) {
		p81Delete(p, friRawTunaItem, 1)
	}
	f.play(p, friHrafnNPC, "starting-off-tuna-delivery-giving-hrafn-raw-tuna-directly")
}

func (f *fremennikIsles) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !ids[friNeedleItem] || !ids[friCuredHideItem] {
		return
	}
	p := event.Player
	if f.stage(p) < friStageDecreeDel {
		return
	}
	event.Handled = true
	if !p81Has(p, friThreadItem, 1) {
		p.SendMessage("You need some thread to sew the yak-hide together.")
		return
	}
	crafting := friYakCraftingLevel(p)
	switch {
	case p81Has(p, friCuredHideItem, 2) && !p81Has(p, friYakBodyItem, 1) && crafting >= 46:
		p81Delete(p, friCuredHideItem, 2)
		p81Give(p, friYakBodyItem, 1)
		p.Skills().AddExperience(game.SkillCrafting, friYakArmourXP)
		p.SendMessage("You make a yak-hide top.")
	case p81Has(p, friCuredHideItem, 1) && !p81Has(p, friYakLegsItem, 1) && crafting >= 43:
		p81Delete(p, friCuredHideItem, 1)
		p81Give(p, friYakLegsItem, 1)
		p.Skills().AddExperience(game.SkillCrafting, friYakArmourXP)
		p.SendMessage("You make some yak-hide legs.")
	case crafting < 43:
		p.SendMessage("You need a Crafting level of at least 43 to make yak-hide armour.")
	default:
		p.SendMessage("You already have a full set of yak-hide armour.")
	}
}

func (f *fremennikIsles) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled ||
		!strings.HasPrefix(event.Option, "Check") {
		return
	}
	for _, id := range friTaxBagIDs {
		if event.ItemID == id {
			event.Handled = true
			event.Player.SendMessage("The bag contains " +
				strconv.Itoa(f.taxAmount(event.Player)) + " coins in tax.")
			return
		}
	}
}

// Shield making, behind the (not yet produced in Go)
// woodcutting stump seam. The payload is the upstream
// {player, amount, handled, start} shape; accept the map
// form a producer would emit.
func (f *fremennikIsles) handleShield(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	amount, _ := request["amount"].(int)
	if amount < 1 {
		amount = 1
	}
	canMake := func() bool {
		return f.stage(p) >= friStageArmour &&
			p.Skills().CurrentLevel(game.SkillWoodcutting) >= friShieldWCLevel &&
			p81Has(p, friPineLogItem, 2) && p81Has(p, friRopeItem, 1) &&
			p81Has(p, friNailsItem, 1) && p81Has(p, friHammerItem, 1)
	}
	if !canMake() {
		return
	}
	request["handled"] = true
	if start, ok := request["start"].(func(int, func() bool, func())); ok && start != nil {
		start(amount, canMake, func() { f.makeShield(p) })
		return
	}
	for made := 0; made < amount && canMake(); made++ {
		f.makeShield(p)
	}
}

func (f *fremennikIsles) makeShield(p *game.Player) {
	p81Delete(p, friPineLogItem, 2)
	p81Delete(p, friRopeItem, 1)
	p81Delete(p, friNailsItem, 1)
	p81Give(p, friShieldItem, 1)
	p.Skills().AddExperience(game.SkillCrafting, friShieldCraftXP)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(friShieldSound, 1, 0)
	}
	p.SendMessage("You make a Neitiznot shield.")
	f.api.EmitCustomEvent("fremennik-isles:shield-made", map[string]any{"player": p})
}

func (f *fremennikIsles) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if friFrenziedIDs[event.NpcID] {
		if f.stage(p) < friStageChampion || f.quest.IsComplete(p) {
			return
		}
		kills := f.trollKills(p) + 1
		if kills > 10 {
			kills = 10
		}
		p.SetAttribute(friAttrKills, kills)
		if kills >= 10 && f.stage(p) == friStageChampion {
			f.setStage(p, friStageTenTrolls)
			p.SendMessage("You have killed ten frenzied trolls. You may now face the Ice Troll King.")
		}
		return
	}
	if event.NpcID == friTrollKingNPC {
		f.mu.Lock()
		if f.king[p] == event.NPC {
			delete(f.king, p)
		}
		f.mu.Unlock()
		if f.stage(p) >= friStageTenTrolls && !f.quest.IsComplete(p) {
			f.setStage(p, friStageHead)
			p81Give(p, friHeadItem, 1)
			p.SendMessage("You take the Ice Troll King's head.")
		}
	}
}

func (f *fremennikIsles) combatXPChoice(p *game.Player, lots int) {
	if lots <= 0 || !p.IsRegistered() {
		return
	}
	var pairs []any
	add := func(label string, skill int) {
		pairs = append(pairs, label, plugins.PromptCallback(
			func(*game.Player, int, string) {
				p.Skills().AddExperienceWithMultipliers(skill, 10000, true)
				f.combatXPChoice(p, lots-1)
			}))
	}
	add("Attack.", game.SkillAttack)
	add("Strength.", game.SkillStrength)
	add("Defence.", game.SkillDefence)
	add("Hitpoints.", game.SkillHitpoints)
	if !f.api.SendMultiChatboxPrompt(p,
		"Choose a skill to gain 10,000 experience in.", pairs...) {
		// No prompt registry: the combat XP cannot be
		// offered (fail closed, as noted in the header).
	}
}

// ---- registration ----

func registerTheFremennikIsles(rt *runtime, api *plugins.Api) *fremennikIsles {
	f := &fremennikIsles{
		rt: rt, api: api,
		king: make(map[*game.Player]*game.NPC),
	}
	def := QuestDef{
		Key: "the_fremennik_isles", Name: friPage,
		VarpID: friVarp, HasVarp: true,
		VarbitID: friVarbitStage, HasVarbit: true,
		StartedValue: intPtr(friStageStarted), CompletionValue: intPtr(friStageComplete),
		QuestPoints:     1,
		RewardItemID:    intPtr(friHelmItem),
		RewardItemLabel: "Helm of Neitiznot",
		XPRewards: []XPReward{
			{SkillID: game.SkillConstruction, Amount: 5000},
			{SkillID: game.SkillCrafting, Amount: 5000},
			{SkillID: game.SkillWoodcutting, Amount: 10000},
		},
		OtherRewards: []string{
			"10,000 experience in either Attack, Strength, Defence or Hitpoints",
			"Another 10,000 experience in either Attack, Strength, Defence or Hitpoints",
			"Ability to make Neitiznot shields and yak-hide armour",
			"Access to the yak pen and the Ice Troll King",
		},
		BuildJournal: f.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillConstruction, 5000)
			p.Skills().AddExperiences(game.SkillCrafting, 5000)
			p.Skills().AddExperiences(game.SkillWoodcutting, 10000)
			f.rt.p81Later(p, 1, func() { f.combatXPChoice(p, 2) })
		},
	}
	f.quest = rt.registerQuest(api, def)
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-dialogue:line", f.handleLine)
	api.OnCustomEvent("woodcutting:stump-shield", f.handleShield)
	api.OnNpcInteraction("King Gjuki Sorvott IV", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkToKing,
	})
	api.OnNpcInteraction("Mawnis Burowgar", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkToMawnis,
	})
	api.OnNpcInteraction("Kjedelig", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkToKjedelig,
	})
	api.OnNpcInteraction("Trogen", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkToKjedelig,
	})
	api.OnNpcInteraction("Bork", map[string]plugins.NpcInteractionHandler{
		"Request-supplies": f.requestBorkSupplies,
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleSpecialTalk,
	})
	api.OnObjectInteraction(f.handleObject)
	api.OnItemOnNpc(f.handleItemOnNpc, nil)
	api.OnItemOnItem(f.handleItemOnItem, nil)
	api.OnItemAction(f.handleItemAction)
	api.OnNpcDeath(f.handleNpcDeath)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		p := event.Player
		f.mu.Lock()
		king := f.king[p]
		delete(f.king, p)
		f.mu.Unlock()
		if king != nil && king.IsRegistered() {
			api.RemoveNpc(king)
		}
	})
	return f
}

func (f *fremennikIsles) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	_ = row
	if stage >= friStageComplete {
		return []string{
			"<str>I have completed The Fremennik Isles.",
			"",
			"<str>I gained 1 Quest point, 5,000 Construction XP,",
			"<str>5,000 Crafting XP and 10,000 Woodcutting XP.",
			"<str>I also gained two lots of 10,000 combat XP and",
			"<str>a Helm of Neitiznot.",
		}
	}
	lines := []string{"I need 40 Agility and 20 Construction, and I must",
		"have completed The Fremennik Trials."}
	if stage >= friStageStarted {
		lines = []string{"<str>Mord Gunnars ferried me to Jatizso."}
	}
	if stage >= friStageTuna {
		lines = append(lines, "<str>King Sorvott asked me to deliver raw tuna to Hrafn.")
	}
	if stage >= friStageOre {
		lines = append(lines, "<str>The King asked me to deliver ore to Brendt and Grundt.")
	}
	if stage >= friStageOres {
		lines = append(lines, "<str>I delivered the ore and was paid 5,000 coins.",
			"Slug has a mission for me on Neitiznot.")
	}
	if stage >= friStageMission {
		lines = append(lines, "I should dress as a jester and perform for",
			"Mawnis Burowgar to learn his plans.")
	}
	if stage >= friStagePerformed {
		lines = append(lines, "<str>I performed for Mawnis and overheard his plans.",
			"I should report back to Slug.")
	}
	if stage >= friStageSpy {
		lines = append(lines, "<str>I reported to Slug and passed his quiz.",
			"Mawnis needs eight ropes for the bridges.")
	}
	if stage >= friStageRopes {
		lines = append(lines, "<str>I delivered the ropes.",
			"Now Mawnis needs eight split logs.")
	}
	if stage >= friStageLogs {
		lines = append(lines, "<str>I delivered the split logs.",
			"I should repair the west and middle bridges.")
	}
	if stage >= friStageBridges {
		lines = append(lines, "<str>The bridges are repaired.",
			"King Sorvott wants me to collect the window tax.")
	}
	if stage >= friStageWindowTax {
		lines = append(lines, "I should collect window tax from Flosi, Keepa,",
			"Vanligga, Skuli and Raum.")
	}
	if stage >= friStageWindowPay {
		lines = append(lines, "<str>I returned the window tax.",
			"Now for the beard tax: Raum, Flosi, Hring, Skuli",
			"and Keepa owe 1,000 coins each.")
	}
	if stage >= friStageBeardPay {
		lines = append(lines, "<str>I returned the beard tax.",
			"Slug wants me to perform for Mawnis again.")
	}
	if stage >= friStageAgain {
		lines = append(lines, "<str>I reported in again.",
			"King Sorvott has a royal decree for Mawnis.")
	}
	if stage >= friStageDecree {
		lines = append(lines, "I should deliver the royal decree to Mawnis.")
	}
	if stage >= friStageDecreeDel {
		lines = append(lines, "<str>I delivered the decree.",
			"I need yak-hide armour: cured hides from Thakkrad,",
			"sewn with a needle and thread.")
	}
	if stage >= friStageArmour {
		lines = append(lines, "<str>I made the yak-hide armour.",
			"Now I need a Neitiznot shield.")
	}
	if stage >= friStageChampion {
		lines = append(lines, "<str>I swore the oaths of a champion.",
			"I must kill ten frenzied trolls, then face the",
			"Ice Troll King. Bork can supply me.")
	}
	if stage >= friStageTenTrolls {
		lines = append(lines, "<str>I killed ten frenzied trolls.",
			"Time to face the Ice Troll King.")
	}
	if stage >= friStageHead {
		lines = append(lines, "<str>I slew the Ice Troll King and took his head.",
			"I should return to Mawnis.")
	}
	return lines
}
