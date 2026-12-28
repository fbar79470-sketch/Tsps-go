package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rum Deal (members), ported from RumDeal.Quest.js
// (1,344 lines).
//
// The words come from the "Rum Deal" transcript page; this
// selects the variant for Pirate Pete, Captain Braindeath,
// 50% Luke, Davey, Captain Donnie, the zombie
// protesters/swabs and the brewers, answers the prose
// conditions, runs the start (the page has no quest hook,
// so the knock-out action and the "Keep the money" choice
// start it), the zombie-pirate 'rum' brewing (blindweed
// patch -> intake hopper -> stagnant water ->
// sluglings/Karamthulhu -> pressure barrel -> possessed
// brewing controls -> fever spider), the Holy Wrench
// blessing, the Evil Spirit fight and the completion
// action.
//
// Stages (varp 600, real OSRS stage map): 1 agreed to
// help Pete, 2 knocked out on the island, 3 met
// Braindeath (no room for seed), 4 given seeds, 5 grown
// blindweed, 6 shown blindweed, 7 blindweed added, 8
// fetch water, 9 water collected, 10 water added, 11
// catch creatures, 12 pressurised, 13 bless wrench, 14
// spirit banished, 15 kill spider, 16 spider added, 17
// collect swill, 18 told Donnie, 19 complete.
//
// Rewards: 2 Quest points, 7,000 Prayer/Fishing/Farming
// XP and the Holy wrench (Davey's blessing hands it over;
// the scroll shows it).
//
// Gaps (upstream's own, kept): the intro cutscene is a
// knockout teleport plus the cutscene-1/meeting
// transcript (no camera change); the grow-cutscene is
// text/state only, while the slugling roll loops the
// cache's deal_bowl_fish animation with a catch every
// five ticks (Void's 1/3 Karamthulhu split) and stops on
// movement, lost gear or a full inventory rather than
// using the skill's success charts; the blindweed growth
// is a flat 60s timer instead of the real farming tick
// cycle, and its patch stage rides varbit 1366 (children
// 10097-10102, grown = 10102); the client only resolves
// that transform when it builds the scene, so every stage
// change also sends a per-player loc swap of the child;
// 50% Luke and the gate are handled by NPC dialogue + a
// one-tile pass-through rather than the reference's
// object swap; zombie swabs only play the six insult
// variants (roam-away/re-intimidate are not fired); the
// Fishing spot uses NPC 635 (the only spot spawned on
// Braindeath Island in this cache).
//
// Go seams named: the patch loc swap needs a sender with
// SendObject/SendObjectRemoval/IsTileInScene (absent =
// varbit only, fail-closed presentation); the fishing
// session re-checks the spot through the player's local
// NPCs (no world NPC index reaches this package).

const (
	rumPage      = "Rum Deal"
	rumVarp      = 600
	rumStartHook = "quest:rum-deal:start"

	rumStageStarted        = 1
	rumStageKnockedOut     = 2
	rumStageMetBraindeath  = 3
	rumStageGivenSeeds     = 4
	rumStageGrownBlindweed = 5
	rumStageShowBlindweed  = 6
	rumStageBlindweedAdded = 7
	rumStageFetchWater     = 8
	rumStageCollectedWater = 9
	rumStageWaterAdded     = 10
	rumStageCatchCreatures = 11
	rumStagePressurised    = 12
	rumStageBlessWrench    = 13
	rumStageSpiritBanished = 14
	rumStageKillSpider     = 15
	rumStageSpiderAdded    = 16
	rumStageCollectSwill   = 17
	rumStageToldDonnie     = 18
	rumStageComplete       = 19

	rumBlindweedSeed    = 6710
	rumBlindweed        = 6711
	rumStagnantWater    = 6712
	rumWrench           = 6713
	rumHolyWrench       = 6714
	rumSluglings        = 6715
	rumKaramthulhu      = 6716
	rumFeverSpiderBody  = 6718
	rumUnsanitarySwill  = 6719
	rumBucket           = 1925
	rumFishbowl         = 6668
	rumBigFishingNet    = 305
	rumFishbowlAndNet   = 6673
	rumRake             = 5341
	rumWeeds            = 6055
	rumSeedDibber       = 5343
	rumWateringCan      = 5331
	rumSlayerGloves     = 6708
	rumBraindeathNPC    = 603
	rumLukeNPC          = 604
	rumDaveyNPC         = 605
	rumDonnieNPC        = 606
	rumEvilSpiritNPC    = 625
	rumFeverSpiderNPC   = 626
	rumFishingSpotNPC   = 635
	rumFishingAnimation = 2813 // deal_bowl_fish
	rumFishingInterval  = 5

	rumIntakeHopperObj   = 10170
	rumPressureBarrelObj = 10171
	rumStagnantLakeObj   = 10105
	rumOutputTapObj      = 10148
	rumTrashedPatchObj   = 10103
	rumPatchVarbit       = 1366
	rumPatchShape        = 10
	rumPatchRotation     = 1
	rumSouthStairObj     = 10137
	rumGrowthMillis      = 60000
	rumCupboardVariant   = "getting-your-beer-ings-searching-the-basement-cupboard-for-farming-supplies"
	rumIntroAttr         = "quest.rum_deal.intro"
	rumWeededAttr        = "quest.rum_deal.weeded"
	rumPlantedAttr       = "quest.rum_deal.planted"
	rumSluglingsAttr     = "quest.rum_deal.slugs"
	rumKaramthulhuAttr   = "quest.rum_deal.karam"
	rumSpiritAttr        = "quest.rum_deal.spirit"
)

var (
	rumPeteNPCs       = map[int]bool{601: true, 602: true, 3389: true, 4814: true, 4816: true}
	rumProtesterNPCs  = map[int]bool{607: true, 608: true, 609: true, 610: true, 611: true, 612: true}
	rumSwabNPCs       = map[int]bool{619: true, 620: true, 621: true, 622: true, 623: true, 624: true}
	rumBrewerNPCs     = map[int]bool{627: true, 628: true, 629: true, 630: true, 631: true, 632: true, 633: true, 634: true}
	rumPressureLevers = map[int]bool{10164: true, 10165: true, 10166: true}
	rumBrewingControl = map[int]bool{10104: true, 10142: true, 10143: true, 10144: true}
	rumToolCupboards  = map[int]bool{10162: true, 10163: true}
	rumPatchObjects   = map[int]bool{
		10096: true, 10097: true, 10098: true, 10099: true,
		10100: true, 10101: true, 10102: true,
	}
	rumGateObjects   = map[int]bool{10172: true, 11771: true}
	rumPatchChildren = []int{10097, 10098, 10099, 10100, 10101, 10102}
	rumPatchTile     = game.Location{X: 2162, Y: 5069, Z: 0}
	rumWakeTile      = game.Location{X: 2144, Y: 5108, Z: 1}
	rumSouthStair    = game.Location{X: 2153, Y: 5109, Z: 1}
	rumSouthLanding  = game.Location{X: 2153, Y: 5110, Z: 0}
	rumRequired      = []struct {
		skill, level int
		name         string
	}{
		{game.SkillFarming, 40, "Farming"},
		{game.SkillFishing, 50, "Fishing"},
		{game.SkillPrayer, 47, "Prayer"},
		{game.SkillCrafting, 42, "Crafting"},
		{game.SkillSlayer, 42, "Slayer"},
	}
)

type rumFishing struct {
	npc     *game.NPC
	spot    game.Location
	stopped bool
}

type rumDeal struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	spirits map[*game.Player]*game.NPC
	fishing map[*game.Player]*rumFishing
}

func rumIsDialogueNPC(npcID int) bool {
	return rumPeteNPCs[npcID] || rumProtesterNPCs[npcID] ||
		rumSwabNPCs[npcID] || rumBrewerNPCs[npcID] ||
		npcID == rumBraindeathNPC || npcID == rumLukeNPC ||
		npcID == rumDaveyNPC || npcID == rumDonnieNPC
}

func (r *rumDeal) level(p *game.Player, skill int) int {
	return p.Skills().CurrentLevel(skill)
}

func (r *rumDeal) meetsRequirements(p *game.Player) bool {
	for _, req := range rumRequired {
		if r.level(p, req.skill) < req.level {
			return false
		}
	}
	return k132aQuestComplete(r.rt, p, "zogre_flesh_eaters") &&
		k132aQuestComplete(r.rt, p, "priest_in_peril")
}

func (r *rumDeal) notifyRequirements(p *game.Player) {
	for _, req := range rumRequired {
		if r.level(p, req.skill) < req.level {
			p.SendMessage("You need " + itoa(req.level) + " " + req.name + " to start this quest.")
		}
	}
	if !k132aQuestComplete(r.rt, p, "zogre_flesh_eaters") {
		p.SendMessage("You must complete Zogre Flesh Eaters to start this quest.")
	}
	if !k132aQuestComplete(r.rt, p, "priest_in_peril") {
		p.SendMessage("You must complete Priest in Peril to start this quest.")
	}
}

func rumWearingSlayerGloves(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.HandsSlot).ID() == rumSlayerGloves
}

func rumPlantedAt(p *game.Player) int64 {
	switch v := p.GetAttribute(rumPlantedAttr).(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

func rumWeeded(p *game.Player) bool { return p81Attr(p, rumWeededAttr) == 1 }

func rumBlindweedGrown(p *game.Player) bool {
	planted := rumPlantedAt(p)
	return planted > 0 && time.Now().UnixMilli()-planted >= rumGrowthMillis
}

func rumGiveIfMissing(p *game.Player, itemID int) {
	if !p81Has(p, itemID, 1) && p81FreeSlots(p) > 0 {
		p81Give(p, itemID, 1)
	}
}

func (r *rumDeal) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	requiredLine := func(skill, amount int, label string) string {
		if r.level(p, skill) >= amount {
			return "<str>" + label + "</str>"
		}
		return "<col=800000>" + label + "</col>"
	}
	switch {
	case stage <= 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Pirate Pete</col>",
			"in <col=800000>Port Phasmatys</col>.",
			"",
			"To complete this quest I need:",
			requiredLine(game.SkillFarming, 40, "40 Farming"),
			requiredLine(game.SkillFishing, 50, "50 Fishing"),
			requiredLine(game.SkillPrayer, 47, "47 Prayer"),
			requiredLine(game.SkillCrafting, 42, "42 Crafting"),
			requiredLine(game.SkillSlayer, 42, "42 Slayer"),
			"To have completed <col=800000>Zogre Flesh Eaters</col>.",
			"To be able to defeat a level 150 monster.",
		}
	case stage >= rumStageComplete:
		return []string{
			"<str>I spoke to Pirate Pete and agreed to find his family sword.</str>",
			"<str>I helped Captain Braindeath brew a batch of 'rum' for the</str>",
			"<str>zombie pirates, banished the Evil Spirit from the brewing</str>",
			"<str>controls and got Captain Donnie drunk.</str>",
			"",
			"<str>Braindeath decided to stay on the island and keep the</str>",
			"<str>pirates drunk. I was rewarded with the Holy wrench.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= rumStageToldDonnie:
		return []string{
			"I have spoken to <col=800000>Captain Donnie</col> and learned of",
			"<col=800000>Rabid Jack</col>. I should tell Captain Braindeath.",
		}
	case stage >= rumStageCollectSwill:
		return []string{
			"I have added the Fever Spider body to the hopper and the",
			"vat is full of 'rum'. I should fill my bucket from the",
			"<col=800000>Output Tap</col> and take it to <col=800000>Captain Donnie</col>.",
		}
	case stage >= rumStageSpiderAdded:
		return []string{"I have added the Fever Spider body; I should speak to Captain Braindeath."}
	case stage >= rumStageKillSpider:
		return []string{
			"I must kill a <col=800000>Fever Spider</col> (wearing Slayer gloves)",
			"and cram its body into the <col=800000>Intake Hopper</col>.",
		}
	case stage >= rumStageSpiritBanished:
		return []string{"I banished the Evil Spirit; Captain Braindeath wants one more ingredient."}
	case stage >= rumStageBlessWrench:
		if p81Has(p, rumHolyWrench, 1) {
			return []string{"I have the <col=800000>Holy Wrench</col>; I should strike the Brewing Controls."}
		}
		return []string{"I should get my <col=800000>Wrench</col> blessed by one of the brewers."}
	case stage >= rumStagePressurised:
		return []string{
			"I have pressurised the sea creatures. The brewing equipment",
			"is possessed; Captain Braindeath gave me a wrench to sort it out.",
		}
	case stage >= rumStageCatchCreatures:
		return []string{
			"I must fish five sea creatures (Sluglings/Karamthulhu) with the",
			"fishbowl and big net, stuff them into the <col=800000>Pressure Barrel</col>",
			"in the attic and pressurise them.",
		}
	case stage >= rumStageWaterAdded:
		return []string{"I poured the water into the hopper; Captain Braindeath wants more ingredients."}
	case stage >= rumStageCollectedWater:
		return []string{"I have the stagnant water; I should pour it into the Intake Hopper."}
	case stage >= rumStageFetchWater:
		return []string{
			"I must get past <col=800000>50% Luke</col> and fetch a bucket of",
			"stagnant water from the lake on the volcano to the north.",
		}
	case stage >= rumStageBlindweedAdded:
		return []string{"I added the Blindweed to the hopper; I should speak to Captain Braindeath."}
	case stage >= rumStageShowBlindweed:
		return []string{"I should shove my <col=800000>Blindweed</col> into the <col=800000>Intake Hopper</col>."}
	case stage >= rumStageGrownBlindweed:
		if p81Has(p, rumBlindweed, 1) {
			return []string{"I have grown some Blindweed; I should show it to Captain Braindeath."}
		}
		return []string{"I lost my Blindweed; Captain Braindeath may have some put aside."}
	case stage >= rumStageGivenSeeds:
		return []string{
			"I must grow some <col=800000>Blindweed</col> in the patch outside.",
			"Captain Braindeath said to intimidate the Zombie swabs guarding it.",
		}
	case stage >= rumStageMetBraindeath:
		return []string{"Captain Braindeath tried to give me a Blindweed seed, but I had no room."}
	case stage >= rumStageKnockedOut:
		return []string{"Pirate Pete knocked me out and had me taken to Braindeath Island."}
	}
	return []string{"I agreed to help <col=800000>Pirate Pete</col> find his family sword."}
}

func (r *rumDeal) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillPrayer, 7000)
	p.Skills().AddExperiences(game.SkillFishing, 7000)
	p.Skills().AddExperiences(game.SkillFarming, 7000)
	p.SetAttribute(rumPlantedAttr, 0)
	p.SetAttribute(rumSluglingsAttr, 0)
	p.SetAttribute(rumKaramthulhuAttr, 0)
	p.SetAttribute(rumSpiritAttr, 0)
	r.clearSpirit(p)
}

func (r *rumDeal) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := r.quest.GetStage(p)
	variant := ""
	switch {
	case rumPeteNPCs[npcID]:
		if stage >= rumStageStarted {
			variant = "setting-out-talking-to-pirate-pete-talking-to-pete-again"
		} else {
			variant = "setting-out-talking-to-pirate-pete"
		}
	case npcID == rumBraindeathNPC:
		switch {
		case stage < rumStageKnockedOut:
			return nil
		case stage == rumStageKnockedOut:
			if p81Attr(p, rumIntroAttr) != 0 {
				variant = "setting-out-meeting-captain-braindeath"
			} else {
				variant = "setting-out-cutscene-1"
			}
		case stage <= rumStageMetBraindeath:
			variant = "setting-out-meeting-captain-braindeath"
		case stage == rumStageGivenSeeds:
			variant = "getting-your-beer-ings-talking-to-captain-braindeath-again"
		case stage == rumStageGrownBlindweed:
			if p81Has(p, rumBlindweed, 1) {
				variant = "brewing-rum-talking-to-captain-braindeath-after-getting-blindweed"
			} else {
				variant = "brewing-rum-if-the-player-has-lost-the-blindweed"
			}
		case stage == rumStageShowBlindweed:
			variant = "brewing-rum-before-putting-blindweed-in-the-hopper"
		case stage == rumStageBlindweedAdded:
			variant = "stagnant-water-talking-to-captain-braindeath-after-using-blindweed-on-the-hopper"
		case stage == rumStageFetchWater:
			variant = "stagnant-water-talking-to-captain-braindeath-again-before-getting-stagnant-water"
		case stage == rumStageCollectedWater:
			variant = "stagnant-water-talking-to-captain-braindeath-before-pouring-in-the-stagnant-in-the-hopper"
		case stage == rumStageWaterAdded:
			variant = "sluglings-talking-to-captain-braindeath-after-using-the-water-on-the-hopper"
		case stage == rumStageCatchCreatures:
			variant = "sluglings-talking-to-captain-braindeath-again-before-catching-the-sluglings"
		case stage == rumStagePressurised:
			variant = "evil-spirit-talking-to-captain-braindeath-after-filling-the-pressure-barrel"
		case stage == rumStageBlessWrench:
			if p81Has(p, rumHolyWrench, 1) {
				variant = "evil-spirit-talking-to-captain-braindeath-with-the-holy-wrench"
			} else {
				variant = "evil-spirit-talking-to-captain-braindeath-again"
			}
		case stage == rumStageSpiritBanished:
			variant = "fever-spider-talking-to-captain-braindeath-after-killing-the-evil-spirit"
		case stage == rumStageKillSpider:
			variant = "fever-spider-talking-to-captain-braindeath-again-before-getting-the-spider-corpse"
		case stage == rumStageSpiderAdded:
			variant = "dissolving-the-protest-talking-to-captain-braindeath-after-using-the-spider-carcass-on-the-hopper"
		case stage == rumStageCollectSwill:
			variant = "dissolving-the-protest-talking-to-captain-braindeath-before-talking-to-captain-donnie"
		case stage == rumStageToldDonnie:
			variant = "dissolving-the-protest-talking-to-captain-braindeath-after-talking-to-captain-donnie"
		default:
			return nil
		}
	case npcID == rumLukeNPC:
		switch {
		case stage >= rumStageCollectedWater:
			variant = "stagnant-water-returning-through-the-gate"
		case stage >= rumStageFetchWater:
			variant = "stagnant-water-sneaking-past-50-luke"
		default:
			variant = "getting-your-beer-ings-trying-to-sneak-past-50-luke-too-early"
		}
	case npcID == rumDaveyNPC:
		switch {
		case stage >= rumStageBlessWrench && p81Has(p, rumHolyWrench, 1):
			variant = "evil-spirit-talking-to-davey-after-getting-the-holy-wrench"
		case stage >= rumStageBlessWrench:
			variant = "evil-spirit-talking-to-davey"
		default:
			variant = "getting-your-beer-ings-talking-to-davey"
		}
	case npcID == rumDonnieNPC:
		switch {
		case stage >= rumStageToldDonnie:
			variant = "dissolving-the-protest-talking-to-captain-donnie-again-while-having-rum-with-you"
		case stage >= rumStageCollectSwill && p81Has(p, rumUnsanitarySwill, 1):
			variant = "dissolving-the-protest-talking-to-captain-donnie"
		default:
			variant = "getting-your-beer-ings-talking-to-captain-donnie"
		}
	case rumProtesterNPCs[npcID]:
		variant = "getting-your-beer-ings-talking-to-zombie-protesters"
	case rumSwabNPCs[npcID]:
		variant = "blinding-the-weed-intimidating-the-zombie-swabs-zombie-swab-" + itoa(stage%6+1)
	case rumBrewerNPCs[npcID]:
		variant = "getting-your-beer-ings-talking-to-brewers-around-the-facility-brewer-" + itoa((npcID-627)%8+1)
	default:
		return nil
	}
	return p81Variant(rumPage, variant)
}

func (r *rumDeal) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !rumIsDialogueNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	switch {
	case strings.Contains(value, "one or more levels less"):
		return p81Answer(!r.meetsRequirements(p))
	case strings.Contains(value, "second thoughts"):
		return p81Answer(r.quest.GetStage(p) >= rumStageStarted && !r.quest.IsComplete(p))
	case strings.Contains(value, "lost the blindweed seed"):
		return p81Answer(!has(rumBlindweedSeed))
	case strings.Contains(value, "free inventory space") ||
		strings.Contains(value, "inventory space") ||
		strings.Contains(value, "room in their inventory"):
		negative := strings.Contains(value, "no inventory") ||
			strings.Contains(value, "no free") ||
			strings.Contains(value, "does not have") ||
			strings.Contains(value, "doesn't have") ||
			strings.Contains(value, "don't have")
		if negative {
			return p81Answer(p81FreeSlots(p) == 0)
		}
		return p81Answer(p81FreeSlots(p) > 0)
	case strings.Contains(value, "lost the blindweed") || strings.Contains(value, "loses the blindweed"):
		return p81Answer(!has(rumBlindweed))
	case strings.Contains(value, "already has a rake"):
		return p81Answer(has(rumRake))
	case strings.Contains(value, "already has a seed dibber"):
		return p81Answer(has(rumSeedDibber))
	case strings.Contains(value, "already has a watering can"):
		return p81Answer(has(rumWateringCan))
	case strings.Contains(value, "already has all the tools"):
		return p81Answer(has(rumRake) && has(rumSeedDibber) && has(rumWateringCan))
	case strings.Contains(value, "not planted the seed"):
		return p81Answer(rumPlantedAt(p) == 0)
	case strings.Contains(value, "already planted the seed"):
		return p81Answer(rumPlantedAt(p) != 0)
	case strings.Contains(value, "not have level 40 farming"):
		return p81Answer(r.level(p, game.SkillFarming) < 40)
	case strings.Contains(value, "has level 40 farming"):
		return p81Answer(r.level(p, game.SkillFarming) >= 40)
	case strings.Contains(value, "lost the bucket of water"):
		return p81Answer(!has(rumStagnantWater))
	case strings.Contains(value, "completed sea slug"):
		return p81Answer(k132aQuestStage(r.rt, p, "sea_slug") >= 12)
	case strings.Contains(value, "fishbowl and net"):
		return p81Answer(!has(rumFishbowlAndNet))
	case strings.Contains(value, "lost the wrench"), strings.Contains(value, "without the wrench"):
		return p81Answer(!has(rumWrench) && !has(rumHolyWrench))
	case strings.Contains(value, "47 prayer"):
		return p81Answer(r.level(p, game.SkillPrayer) < 47)
	case strings.Contains(value, "not wearing slayer gloves"):
		return p81Answer(!rumWearingSlayerGloves(p))
	case strings.Contains(value, "wearing slayer gloves"):
		return p81Answer(rumWearingSlayerGloves(p))
	case strings.Contains(value, "gotten 'rum'"):
		return p81Answer(!has(rumUnsanitarySwill))
	case strings.Contains(value, "empty bucket"):
		negative := strings.Contains(value, "doesn't have") || strings.Contains(value, "does not have")
		if negative {
			return p81Answer(!has(rumBucket))
		}
		return p81Answer(has(rumBucket))
	}
	return nil
}

func (r *rumDeal) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !rumPeteNPCs[event.NPCID] || r.quest.GetStage(event.Player) != 0 {
		return
	}
	if strings.Contains(strings.ToLower(event.Option), "keep the money") {
		if !r.meetsRequirements(event.Player) {
			event.End = true
			r.notifyRequirements(event.Player)
			return
		}
		r.quest.SetStage(event.Player, rumStageStarted)
	}
}

func (r *rumDeal) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !rumPeteNPCs[event.NPCID] || event.Hook != rumStartHook {
		return
	}
	if r.quest.GetStage(event.Player) < rumStageStarted {
		if !r.meetsRequirements(event.Player) {
			event.End = true
			r.notifyRequirements(event.Player)
			return
		}
		r.quest.SetStage(event.Player, rumStageStarted)
	}
}

func (r *rumDeal) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "XU0tPW": // Pirate Pete knocks the player out
		if r.quest.GetStage(p) < rumStageKnockedOut {
			r.quest.SetStage(p, rumStageKnockedOut)
		}
		event.Handled = true
	case "ZTlTFa": // cutscene 1 begins: wake on Braindeath Island
		if rumPeteNPCs[event.NPCID] && !r.quest.IsComplete(p) {
			p81Move(p, rumWakeTile)
		}
		event.Handled = true
	case "3cIEz2": // cutscene 1 ends; meeting continues below
		event.Handled = true
		if event.NPCID != rumBraindeathNPC {
			return
		}
		p.SetAttribute(rumIntroAttr, 1)
		if record := r.rt.transcriptRecord(rumPage); record != nil {
			if meeting := record.Variants["setting-out-meeting-captain-braindeath"]; meeting != nil {
				event.Steps = meeting
			}
		}
	case "c5zoBJ":
		rumGiveIfMissing(p, rumBlindweedSeed)
		event.Handled = true
	case "vALbPI":
		rumGiveIfMissing(p, rumBlindweed)
		event.Handled = true
	case "tiEDJT":
		rumGiveIfMissing(p, rumBucket)
		event.Handled = true
	case "NVQ0oi": // cupboard message steps print themselves
		rumGiveIfMissing(p, rumRake)
	case "YTdGv2":
		rumGiveIfMissing(p, rumSeedDibber)
	case "KPb5Bu":
		rumGiveIfMissing(p, rumWateringCan)
	case "GtypMi":
		rumGiveIfMissing(p, rumRake)
		rumGiveIfMissing(p, rumSeedDibber)
		rumGiveIfMissing(p, rumWateringCan)
	case "JGzwnf": // Davey blesses the wrench
		if p81Has(p, rumWrench, 1) {
			p81Delete(p, rumWrench, 1)
			if !p81Has(p, rumHolyWrench, 1) {
				p81Give(p, rumHolyWrench, 1)
			}
		}
		event.Handled = true
	case "jG2mdt": // output tap: receive unsanitary swill
		if r.quest.GetStage(p) == rumStageCollectSwill && p81Has(p, rumBucket, 1) {
			p81Delete(p, rumBucket, 1)
			if !p81Has(p, rumUnsanitarySwill, 1) {
				p81Give(p, rumUnsanitarySwill, 1)
			}
		}
		event.Handled = true
	case "YrOgJF": // brewing control rumbles; vat ready
		if r.quest.GetStage(p) == rumStageSpiderAdded {
			r.quest.SetStage(p, rumStageCollectSwill)
			rumGiveIfMissing(p, rumBucket)
		}
	case "fVhhrc": // Captain Donnie drinks the 'rum'
		if r.quest.GetStage(p) == rumStageCollectSwill {
			if p81Has(p, rumUnsanitarySwill, 1) {
				p81Delete(p, rumUnsanitarySwill, 1)
			}
			r.quest.SetStage(p, rumStageToldDonnie)
		}
	case "8lDSvO":
		if !r.quest.IsComplete(p) {
			r.quest.Complete(p, CompleteOptions{})
			event.Handled = true
			event.End = true
		}
	}
}

func (r *rumDeal) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "fpIHBF":
		rumGiveIfMissing(p, rumBlindweedSeed)
	case "10SD9l":
		rumGiveIfMissing(p, rumBlindweed)
	case "NF2-Cx":
		rumGiveIfMissing(p, rumWrench)
	case "3l4uRi":
		if r.quest.GetStage(p) == rumStageFetchWater {
			rumGiveIfMissing(p, rumBucket)
		}
	case "rI6fDF":
		if r.quest.GetStage(p) == rumStageCollectedWater {
			rumGiveIfMissing(p, rumStagnantWater)
		}
	case "WUSdZp":
		if r.quest.GetStage(p) == rumStageCatchCreatures {
			rumGiveIfMissing(p, rumFishbowlAndNet)
		}
	case "at2XLU":
		if r.quest.GetStage(p) == rumStageWaterAdded && !r.quest.IsComplete(p) {
			r.quest.SetStage(p, rumStageCatchCreatures)
			if p81FreeSlots(p) > 0 {
				rumGiveIfMissing(p, rumFishbowlAndNet)
			}
		}
	case "Sy3jOe":
		if r.quest.GetStage(p) == rumStageWaterAdded && !r.quest.IsComplete(p) {
			r.quest.SetStage(p, rumStageCatchCreatures)
			rumGiveIfMissing(p, rumFishbowlAndNet)
		}
	}
}

func (r *rumDeal) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != rumBraindeathNPC {
		return
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "try hecklin'"):
		if p81FreeSlots(p) > 0 {
			rumGiveIfMissing(p, rumBlindweedSeed)
			if r.quest.GetStage(p) < rumStageGivenSeeds {
				r.quest.SetStage(p, rumStageGivenSeeds)
			}
		} else if r.quest.GetStage(p) < rumStageMetBraindeath {
			r.quest.SetStage(p, rumStageMetBraindeath)
		}
	case strings.Contains(value, "splendid") && r.quest.GetStage(p) == rumStageGrownBlindweed:
		r.quest.SetStage(p, rumStageShowBlindweed)
	case strings.Contains(value, "savin' some fer an emergency"):
		rumGiveIfMissing(p, rumBlindweed)
		if r.quest.GetStage(p) == rumStageGrownBlindweed {
			r.quest.SetStage(p, rumStageShowBlindweed)
		}
	case strings.Contains(value, "savin' a little fer an emergency"):
		if r.quest.GetStage(p) == rumStageShowBlindweed {
			rumGiveIfMissing(p, rumBlindweed)
		}
	case strings.Contains(value, "ferget the 'rum'") && r.quest.GetStage(p) == rumStageCollectSwill:
		rumGiveIfMissing(p, rumBucket)
	case strings.Contains(value, "shoved the blindweed into the mix") &&
		r.quest.GetStage(p) == rumStageBlindweedAdded:
		r.quest.SetStage(p, rumStageFetchWater)
	case strings.Contains(value, "give the controls a couple of belts") &&
		r.quest.GetStage(p) == rumStagePressurised:
		r.quest.SetStage(p, rumStageBlessWrench)
		rumGiveIfMissing(p, rumWrench)
	case strings.Contains(value, "we need the body of a diseased fever spider") &&
		r.quest.GetStage(p) == rumStageSpiritBanished:
		r.quest.SetStage(p, rumStageKillSpider)
	}
}

// ---- world interactions ----

type rumPatchSender interface {
	SendVarbit(id, value int)
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
	IsTileInScene(x, y, z int) bool
}

func (r *rumDeal) setPatchStage(p *game.Player, stage int) {
	if stage < 0 || stage >= len(rumPatchChildren) {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(rumPatchVarbit, stage)
	}
	sender, ok := p.Session.(rumPatchSender)
	if !ok || p.Session == nil {
		return
	}
	if !sender.IsTileInScene(rumPatchTile.X, rumPatchTile.Y, rumPatchTile.Z) {
		return
	}
	sender.SendObjectRemoval(rumPatchChildren[0], rumPatchTile.X, rumPatchTile.Y,
		rumPatchTile.Z, rumPatchShape, rumPatchRotation)
	sender.SendObject(rumPatchChildren[stage], rumPatchTile.X, rumPatchTile.Y,
		rumPatchTile.Z, rumPatchShape, rumPatchRotation)
}

func (r *rumDeal) syncPatchStage(p *game.Player) {
	stage := 0
	if rumPlantedAt(p) == 0 {
		if rumWeeded(p) {
			stage = 3
		}
	} else if rumBlindweedGrown(p) {
		stage = 5
	} else {
		stage = 4
	}
	r.setPatchStage(p, stage)
}

func (r *rumDeal) growBlindweed(p *game.Player) {
	ticks := (rumGrowthMillis + 599) / 600
	r.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() && rumPlantedAt(p) != 0 {
			r.setPatchStage(p, 5)
		}
	})
}

func (r *rumDeal) rakePatch(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	if rumPlantedAt(p) != 0 {
		p.SendMessage("This patch already has something growing in it.")
		return
	}
	if rumWeeded(p) {
		p.SendMessage("This patch doesn't need weeding right now.")
		return
	}
	p.SetAttribute(rumWeededAttr, 1)
	r.setPatchStage(p, 3)
	p.PerformAnimation(2273, 0)
	p81Give(p, rumWeeds, 1)
	p.Skills().AddExperiences(game.SkillFarming, 4)
	p.SendMessage("You rake the weeds from the patch.")
}

func (r *rumDeal) plantBlindweed(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	event.Handled = true
	if rumPlantedAt(p) != 0 {
		p.SendMessage("This patch already has something growing in it.")
		return
	}
	if !rumWeeded(p) {
		p.SendMessage("You need to rake the weeds out first.")
		return
	}
	if r.level(p, game.SkillFarming) < 40 {
		p.SendMessage("You must be a Level 40 Farmer to plant those.")
		return
	}
	p81Delete(p, rumBlindweedSeed, 1)
	p.SetAttribute(rumPlantedAttr, time.Now().UnixMilli())
	r.setPatchStage(p, 4)
	r.growBlindweed(p)
	p.SendMessage("You plant a seed in the blindweed patch.")
}

func (r *rumDeal) inspectPatch(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	r.syncPatchStage(p)
	switch {
	case rumPlantedAt(p) == 0:
		if rumWeeded(p) {
			p.SendMessage("This is a blindweed patch. The soil has not been treated.")
		} else {
			p.SendMessage("This is a blindweed patch. The soil has not been treated. The patch needs weeding.")
		}
	case !rumBlindweedGrown(p):
		p.SendMessage("This is a blindweed patch. The soil has not been treated. The patch has something growing in it.")
	default:
		p.SendMessage("This is a blindweed patch. The soil has not been treated. The patch is fully grown.")
	}
}

func (r *rumDeal) harvestPatch(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	switch {
	case rumPlantedAt(p) == 0:
		p.SendMessage("This is a blindweed patch. The soil has not been treated. The patch needs weeding.")
		return
	case !rumBlindweedGrown(p):
		p.SendMessage("This is a blindweed patch. The soil has not been treated. The patch has something growing in it.")
		return
	case p81FreeSlots(p) == 0:
		p.SendMessage("You do not have any free space for the Blindweed.")
		return
	}
	p.SetAttribute(rumPlantedAttr, 0)
	p.SetAttribute(rumWeededAttr, 0)
	r.setPatchStage(p, 0)
	p81Give(p, rumBlindweed, 1)
	if r.quest.GetStage(p) == rumStageGivenSeeds {
		r.quest.SetStage(p, rumStageGrownBlindweed)
	}
	p.SendMessage("You pick the Blindweed.")
}

func (r *rumDeal) stuffSeaCreature(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != rumSluglings && event.ItemID != rumKaramthulhu {
		return
	}
	event.Handled = true
	if r.quest.GetStage(p) != rumStageCatchCreatures {
		if !r.quest.IsComplete(p) {
			p.SendMessage("Nothing interesting happens.")
		}
		return
	}
	slugs := p81Attr(p, rumSluglingsAttr)
	karam := p81Attr(p, rumKaramthulhuAttr)
	if slugs+karam >= 5 {
		p.SendMessage("You don't think you can stuff any more Sluglings in there.")
		return
	}
	name := "Sluglings"
	if event.ItemID == rumKaramthulhu {
		name = "Karamthultu"
	}
	p81Delete(p, event.ItemID, 1)
	if event.ItemID == rumSluglings {
		p.SetAttribute(rumSluglingsAttr, slugs+1)
	} else {
		p.SetAttribute(rumKaramthulhuAttr, karam+1)
	}
	p.SendMessage("You stuff the squirming " + name + " into the barrel.")
}

func (r *rumDeal) fillSwill(p *game.Player, emptyMessage string) {
	stage := r.quest.GetStage(p)
	switch {
	case stage >= rumStageToldDonnie:
		p.SendMessage("You thankfully have no need to do that any more.")
	case stage != rumStageCollectSwill:
		p.SendMessage(emptyMessage)
	case !p81Has(p, rumBucket, 1):
		p.SendMessage("Nothing interesting happens.")
	default:
		p81Delete(p, rumBucket, 1)
		p81Give(p, rumUnsanitarySwill, 1)
		p.SendMessage("You carefully fill the bucket with the foul-smelling swill.")
	}
}

func (r *rumDeal) smiteControls(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != rumWrench && event.ItemID != rumHolyWrench {
		return
	}
	event.Handled = true
	if r.quest.GetStage(p) != rumStageBlessWrench {
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if event.ItemID == rumWrench {
		p.SendMessage("Well, it seems that this wrench is just not holy enough to work. You should go and get it blessed.")
		return
	}
	if p81Attr(p, rumSpiritAttr) == 1 {
		p.SendMessage("The Evil Spirit has already manifested!")
		return
	}
	p.SendMessage("You raise your wrench on high and smite the controls mightily!")
	p.SendMessage("The Evil Spirit is forced from the controls!")
	p.SetAttribute(rumSpiritAttr, 1)
	spirit := p81SpawnOwner(r.api, rumEvilSpiritNPC,
		game.Location{X: 2144, Y: 5102, Z: 1}, p)
	if spirit != nil {
		if coordinator := spirit.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(3)
		}
		r.spirits[p] = spirit
	}
}

func (r *rumDeal) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil {
		return
	}
	switch {
	case event.ObjectID == rumIntakeHopperObj:
		stage := r.quest.GetStage(p)
		switch {
		case event.ItemID == rumBlindweed && stage == rumStageShowBlindweed:
			event.Handled = true
			p81Delete(p, rumBlindweed, 1)
			r.quest.SetStage(p, rumStageBlindweedAdded)
			p.SendMessage("You stuff the Blindweed into the Hopper.")
		case event.ItemID == rumStagnantWater && stage == rumStageCollectedWater:
			event.Handled = true
			p81Delete(p, rumStagnantWater, 1)
			p81Give(p, rumBucket, 1)
			r.quest.SetStage(p, rumStageWaterAdded)
			p.SendMessage("You dump the water into the hopper.")
		case event.ItemID == rumFeverSpiderBody && stage == rumStageKillSpider:
			event.Handled = true
			p81Delete(p, rumFeverSpiderBody, 1)
			r.quest.SetStage(p, rumStageSpiderAdded)
			p.SendMessage("You cram the diseased Fever Spider body into the hopper.")
		case stage >= rumStageStarted && !r.quest.IsComplete(p):
			event.Handled = true
			p.SendMessage("Nothing interesting happens.")
		}
	case event.ObjectID == rumPressureBarrelObj:
		r.stuffSeaCreature(event)
	case event.ObjectID == rumStagnantLakeObj:
		if event.ItemID != rumBucket {
			return
		}
		event.Handled = true
		if r.quest.GetStage(p) != rumStageFetchWater {
			p.SendMessage("Nothing interesting happens.")
			return
		}
		p81Delete(p, rumBucket, 1)
		p81Give(p, rumStagnantWater, 1)
		r.quest.SetStage(p, rumStageCollectedWater)
		p.SendMessage("You scoop up a bucket of stagnant water.")
	case event.ObjectID == rumOutputTapObj:
		if event.ItemID != rumBucket {
			return
		}
		event.Handled = true
		r.fillSwill(p, "The vat is empty.")
	case rumBrewingControl[event.ObjectID]:
		r.smiteControls(event)
	case rumPatchObjects[event.ObjectID] && event.ItemID == rumRake:
		r.rakePatch(event)
	case rumPatchObjects[event.ObjectID] && event.ItemID == rumBlindweedSeed:
		r.plantBlindweed(event)
	}
}

func (r *rumDeal) pullPressureLever(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if r.quest.GetStage(p) != rumStageCatchCreatures {
		return
	}
	if p81Attr(p, rumSluglingsAttr)+p81Attr(p, rumKaramthulhuAttr) < 5 {
		p.SendMessage("You do not yet have five sea creatures in the barrel!")
		return
	}
	p.SetAttribute(rumSluglingsAttr, 0)
	p.SetAttribute(rumKaramthulhuAttr, 0)
	r.quest.SetStage(p, rumStagePressurised)
	p.SendMessage("You pressurise the assorted sea creatures.")
}

func (r *rumDeal) useGate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := r.quest.GetStage(p)
	if stage < rumStageFetchWater || r.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	dy := -1
	if p.Location().Y <= event.Location.Y {
		dy = 1
	}
	p81Move(p, game.Location{X: event.Location.X, Y: event.Location.Y + dy, Z: event.Location.Z})
}

func (r *rumDeal) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	switch {
	case rumPressureLevers[event.ObjectID]:
		r.pullPressureLever(event)
	case rumToolCupboards[event.ObjectID]:
		event.Handled = true
		r.rt.startTranscript(p, rumBraindeathNPC, rumPage, rumCupboardVariant, nil)
	case rumPatchObjects[event.ObjectID]:
		option := p81OptionOf(event)
		if option == "" && r.api != nil {
			if def := r.api.ObjectDefinition(event.ObjectID, p); def != nil {
				interactions := def.Interactions()
				if event.ClickType >= 1 && event.ClickType <= len(interactions) {
					option = strings.ToLower(interactions[event.ClickType-1])
				}
			}
		}
		if option == "inspect" {
			r.inspectPatch(event)
		} else {
			r.harvestPatch(event)
		}
	case event.ObjectID == rumTrashedPatchObj:
		event.Handled = true
		p.SendMessage("The soil here is too poor to farm on.")
	case event.ObjectID == rumOutputTapObj:
		event.Handled = true
		r.fillSwill(p, "Nothing interesting happens.")
	case rumGateObjects[event.ObjectID]:
		r.useGate(event)
	case event.ObjectID == rumSouthStairObj:
		if event.Location != rumSouthStair {
			return
		}
		event.Handled = true
		landing := rumSouthLanding
		r.api.EmitCustomEvent("ladders:climbDown", &ladders.ClimbEvent{
			Player: p, Destination: &landing,
		})
	}
}

func (r *rumDeal) clearSpirit(p *game.Player) {
	if spirit := r.spirits[p]; spirit != nil {
		r.api.RemoveNpc(spirit)
	}
	delete(r.spirits, p)
}

func (r *rumDeal) handleNpcDeath(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	if killer == nil {
		return
	}
	switch event.NpcID {
	case rumEvilSpiritNPC:
		killer.SetAttribute(rumSpiritAttr, 0)
		r.clearSpirit(killer)
		if r.quest.GetStage(killer) == rumStageBlessWrench {
			r.quest.SetStage(killer, rumStageSpiritBanished)
			killer.SendMessage("You have banished the Evil Spirit!")
		}
	case rumFeverSpiderNPC:
		if r.quest.GetStage(killer) == rumStageKillSpider &&
			!p81Has(killer, rumFeverSpiderBody, 1) && p81FreeSlots(killer) > 0 {
			p81Give(killer, rumFeverSpiderBody, 1)
			killer.SendMessage("You take the fever spider's body.")
		}
	}
}

// ---- slugling fishing ----

func (r *rumDeal) stillFishing(p *game.Player, session *rumFishing) bool {
	if session.stopped || !p.IsRegistered() ||
		p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return false
	}
	if r.quest.GetStage(p) != rumStageCatchCreatures {
		return false
	}
	if !p81Has(p, rumFishbowlAndNet, 1) {
		return false
	}
	if queue := p.MovementQueue(); queue != nil && queue.Size() > 0 {
		return false
	}
	npc := session.npc
	if npc == nil || !npc.IsRegistered() || npc.ContentID() != rumFishingSpotNPC ||
		npc.Location() != session.spot {
		return false
	}
	return p.Location().IsWithinDistance(npc.Location(), 2)
}

func (r *rumDeal) stopFishing(p *game.Player) {
	if session := r.fishing[p]; session != nil {
		session.stopped = true
		delete(r.fishing, p)
	}
}

func (r *rumDeal) startFishing(p *game.Player, npc *game.NPC) {
	r.stopFishing(p)
	p.SendMessage("You dunk the bowl in the water...")
	p.PerformAnimation(rumFishingAnimation, 0)
	session := &rumFishing{npc: npc, spot: npc.Location()}
	r.fishing[p] = session
	var tick func()
	tick = func() {
		r.rt.p81Later(session, rumFishingInterval, func() {
			if r.fishing[p] != session {
				return
			}
			if !r.stillFishing(p, session) {
				r.stopFishing(p)
				return
			}
			p.PerformAnimation(rumFishingAnimation, 0)
			if p81RandInt(3) == 0 {
				p81Give(p, rumKaramthulhu, 1)
				p.SendMessage("...and you catch a Karamthulhu!")
			} else {
				p81Give(p, rumSluglings, 1)
				p.SendMessage("...and you catch some Sluglings!")
			}
			if p81FreeSlots(p) == 0 {
				r.stopFishing(p)
				return
			}
			tick()
		})
	}
	tick()
}

func (r *rumDeal) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != rumFishingSpotNPC {
		return false
	}
	p := event.Player
	if r.quest.GetStage(p) != rumStageCatchCreatures {
		return false
	}
	event.Handled = true
	switch {
	case !p81Has(p, rumFishbowlAndNet, 1):
		p.SendMessage("You do not have the correct equipment to fish here.")
	case r.level(p, game.SkillFishing) < 50:
		// Upstream's own wording (40 for a 50 gate), kept.
		p.SendMessage("You must be a Level 40 Fisherman to fish here.")
	case p81FreeSlots(p) == 0:
		p.SendMessage("You do not have any free space for anything that you will catch!")
	default:
		r.startFishing(p, event.NPC)
	}
	return true
}

func (r *rumDeal) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || event.NpcID != rumBraindeathNPC {
		return
	}
	variant := ""
	switch event.ItemID {
	case rumSluglings:
		variant = "sluglings-using-sluglings-on-captain-braindeath"
	case rumKaramthulhu:
		variant = "sluglings-using-karamthultu-on-captain-braindeath"
	case rumFeverSpiderBody:
		variant = "fever-spider-using-the-spider-corpse-on-captain-braindeath"
	default:
		return
	}
	event.Handled = true
	r.rt.startTranscript(p, rumBraindeathNPC, rumPage, variant, event.Target)
}

func (r *rumDeal) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	fb := event.UsedItemID == rumFishbowl || event.UsedWithItemID == rumFishbowl
	net := event.UsedItemID == rumBigFishingNet || event.UsedWithItemID == rumBigFishingNet
	if !fb || !net {
		return
	}
	if !p81Has(p, rumFishbowl, 1) || !p81Has(p, rumBigFishingNet, 1) {
		return
	}
	p81Delete(p, rumFishbowl, 1)
	p81Delete(p, rumBigFishingNet, 1)
	p81Give(p, rumFishbowlAndNet, 1)
	p.SendMessage("You wrap the net around the empty bowl.")
	event.Handled = true
}

func (r *rumDeal) unwrapFishbowl(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if !p81Has(p, rumFishbowlAndNet, 1) {
		return false
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You do not have enough space to unwrap the net from the fishbowl.")
		return true
	}
	p81Delete(p, rumFishbowlAndNet, 1)
	p81Give(p, rumFishbowl, 1)
	p81Give(p, rumBigFishingNet, 1)
	p.SendMessage("You unwrap the net from the fishbowl.")
	return true
}

func (r *rumDeal) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	r.rt.refreshQuestList(p, false)
	if rumWeeded(p) || rumPlantedAt(p) != 0 {
		r.syncPatchStage(p)
	}
}

func (r *rumDeal) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player == nil {
		return
	}
	r.clearSpirit(event.Player)
	r.stopFishing(event.Player)
}

func registerRumDeal(rt *runtime, api *plugins.Api) *rumDeal {
	r := &rumDeal{
		rt: rt, api: api,
		spirits: map[*game.Player]*game.NPC{},
		fishing: map[*game.Player]*rumFishing{},
	}
	api.PersistAttribute(rumIntroAttr)
	api.PersistAttribute(rumWeededAttr)
	api.PersistAttribute(rumPlantedAttr)
	api.PersistAttribute(rumSluglingsAttr)
	api.PersistAttribute(rumKaramthulhuAttr)
	api.PersistAttribute(rumSpiritAttr)
	r.quest = rt.registerQuest(api, QuestDef{
		Key:             "rum_deal",
		Name:            rumPage,
		VarpID:          rumVarp,
		HasVarp:         true,
		StartedValue:    intPtr(rumStageStarted),
		CompletionValue: intPtr(rumStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 7000, Label: "Prayer"},
			{SkillID: game.SkillFishing, Amount: 7000, Label: "Fishing"},
			{SkillID: game.SkillFarming, Amount: 7000, Label: "Farming"},
		},
		ScrollItemID:    intPtr(rumHolyWrench),
		RewardItemLabel: "A holy wrench",
		OtherRewards:    []string{"Access to Braindeath Island"},
		BuildJournal:    r.buildJournal,
		OnReward:        r.grantReward,
	})

	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("npc-dialogue:hook", r.handleHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", r.handleCondition)
	api.OnCustomEvent("npc-dialogue:line", r.handleDialogueLine)
	noted := false
	api.OnItemOnObject(r.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(r.handleItemOnNpc, nil)
	api.OnItemOnItem(r.handleItemOnItem, nil)
	api.OnItemActionNamed("Fishbowl and net", map[string]plugins.ItemActionHandler{
		"Untangle": r.unwrapFishbowl,
	}, nil)
	api.OnObjectInteraction(r.handleObjectInteraction)
	// Upstream claims any option on the spot; Go keys NPC
	// handlers by option text, so the fishing options are
	// enumerated (the spot's cache actions are among these).
	fishingOptions := map[string]plugins.NpcInteractionHandler{}
	for _, option := range []string{
		"Small Net", "Net", "Big Net", "Bait", "Lure",
		"Cage", "Harpoon", "Use-rod", "Fish", "Cast",
	} {
		fishingOptions[option] = r.handleNpcInteraction
	}
	api.OnAnyNpcInteraction(fishingOptions)
	api.OnNpcDeath(r.handleNpcDeath)
	api.OnPlayerLogin(r.handleLogin)
	api.OnPlayerLogout(r.handleLogout)
	return r
}
