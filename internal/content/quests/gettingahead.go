package quests

// Getting Ahead: recorded dialogue boundaries, crafting, encounter and
// final inspection. RSProx1692 (rev226); current-cache ids.
//
// Stages are the ga varbit 693 values directly (2 started .. 34 complete);
// varbit 694 (ga_reward) tracks the 3,000-coin reward being claimed.
//
// Gaps/deviations from upstream: the Headless Beast's lair is not a
// private area here (the beast is owner-only, which keeps other players
// out of the fight, but the cave tiles themselves are shared); the final
// inspection uses a square 4x4-chunk instance copy where upstream templated
// 4x3 chunks; dialogue reset before the overnight/inspection sequences is
// left to the transcript player.

import (
	"math/rand/v2"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	gaPage       = "Getting Ahead"
	gaGordonPage = "Gordon"
	gaMaryPage   = "Mary (Getting Ahead)"
	gaStartHook  = "quest:getting-ahead:start"

	gaGordonNPC       = 10500
	gaGordon2NPC      = 10501
	gaHeadlessBeastID = 10506

	gaVarp        = 2851 // ga_main
	gaVarbit      = 693  // ga, bits 0-5
	gaVarbitCoins = 694  // ga_reward, varp 2851 bit 6

	gaStageStarted       = 2
	gaStageMaryTalk      = 4
	gaLegacyFlourPouring = 6
	gaStageFlourPoured   = 8
	gaStageFlourTrail    = 10
	gaStageLairEntered   = 12
	gaStageBeastKilled   = 14
	gaStageGordonRefused = 16
	gaStageMaryFake      = 18
	gaStageClayMade      = 20
	gaStageClayShown     = 22
	gaStageFurMade       = 24
	gaStageFurShown      = 26
	gaStageBloodyMade    = 28
	gaStageBloodyShown   = 30
	gaStageMounted       = 32
	gaStageComplete      = 34

	gaCraftingLevel     = 30
	gaConstructionLevel = 26
	gaCraftingXP        = 4000
	gaConstructionXP    = 3200
	gaCoinsReward       = 3000

	gaCoinsItem      = 995
	gaPotOfFlourItem = 1933
	gaPotItem        = 1931
	gaKnifeItem      = 946
	gaSoftClayItem   = 1761
	gaRedDyeItem     = 1763
	gaClayHeadItem   = 25145
	gaFurHeadItem    = 25146
	gaBloodyHeadItem = 25147
	gaJournalItem    = 25152
	gaJournal2Item   = 25153
	gaPlankItem      = 960
	gaNeedleItem     = 1733
	gaThreadItem     = 1734
	gaBronzePickaxe  = 1265
	gaIronNailsItem  = 4820

	gaMountedHeadObject = 20858 // ga_mounted_head
	gaCaveEnterObject   = 20852 // CAVE_55
	gaCaveExitObject    = 20853 // CAVE_56
	gaSkeletonObject    = 20855 // SKELETON_77
	gaShelvesObject     = 40362
	gaWorkbenchObject   = 40364
	gaRocksObject       = 40365
	gaFlourBarrelObject = 40367

	gaBeastStompAnim   = 8835
	gaBeastRockGraphic = 317
	gaBoulderTicks     = 4

	gaMetGordonAttr       = "quest.getting_ahead.met-gordon"
	gaCoinsPendingAttr    = "quest.getting_ahead.coins-pending"
	gaCoinsClaimedAttr    = "getting-ahead:coins-claimed"
	gaPickaxeTakenAttr    = "quest.getting_ahead.pickaxe-taken"
	gaNailsTakenAttr      = "getting-ahead:nails-taken"
	gaFinishPendingAttr   = "getting-ahead:inspection-pending"
	gaTanningUnlockedAttr = "getting-ahead:tanning-unlocked"
)

var (
	gaGordonNPCs   = map[int]bool{10500: true, 10501: true}
	gaMaryNPCs     = map[int]bool{10502: true, 10503: true, 10504: true}
	gaSergeantNPCs = map[int]bool{8600: true, 10505: true, 10725: true}

	gaFurItems    = []int{948, 958, 6814} // bear fur, grey wolf fur, fur
	gaBloodItems  = []int{22405, 24774}   // vial of blood, blood pint
	gaHammerItems = []int{2347, 25644, 29775}
	gaSawItems    = []int{8794, 9625, 24880, 29774}
	// Strongest carried nails first (dragon through bronze).
	gaNailItems    = []int{31406, 4824, 4823, 4822, 4821, 1539, 4820, 4819}
	gaNailBendBase = []int{5, 10, 15, 20, 25, 30, 35, 40} // estimated percent at level 1

	gaFenceGateObjects = map[int]bool{40427: true, 40428: true} // ga_fencegate_l/r

	gaHeadModelByStep = map[string]int{
		"wT3s4c": 25148, "jl91sv": 25148, "w0k-Ii": 25148,
		"9iNdir": 25149, "o0A-RH": 25149, "OPtAA-": 25149,
		"_RfAUL": 25150, "ILAeKi": 25150, "fvoksk": 25150,
	} // ga_clayhead_large / ga_furhead_large / ga_bloodhead_large

	gaStageByStep = map[string]int{
		"pL8hVR": gaStageFlourPoured, // You pour some flour over the gate.
		"wT3s4c": gaStageClayMade,    // You sculpt the clay into the shape of a head.
		"9iNdir": gaStageFurMade,     // You attach the fur to the clay head.
		"_RfAUL": gaStageBloodyMade,  // You dye the fur head red.
	}

	gaShowVariants = map[int]string{
		gaClayHeadItem:   "a-strange-fake-talking-to-gordon-after-making-the-clay-head",
		gaFurHeadItem:    "a-strange-fake-talking-to-gordon-after-making-the-fur-head",
		gaBloodyHeadItem: "a-strange-fake-talking-to-gordon-after-making-the-bloody-head",
		gaJournalItem:    "a-strange-beast-using-items-on-gordon-neilan-s-journal",
		gaJournal2Item:   "a-strange-beast-using-items-on-gordon-neilan-s-journal",
		532:              "a-strange-beast-using-items-on-gordon-big-bones",
		533:              "a-strange-beast-using-items-on-gordon-big-bones",
		13462:            "a-strange-beast-using-items-on-gordon-ensouled-bear-head",
		13463:            "a-strange-beast-using-items-on-gordon-ensouled-bear-head",
		13464:            "a-strange-beast-using-items-on-gordon-ensouled-bear-head",
		18524:            "a-strange-beast-using-items-on-gordon-ensouled-bear-head",
		4502:             "a-strange-beast-using-items-on-gordon-bearhead",
		17739:            "a-strange-beast-using-items-on-gordon-bearhead",
	}

	gaHeadShowWindow = map[int][2]int{
		gaClayHeadItem:   {gaStageClayMade, gaStageClayShown},
		gaFurHeadItem:    {gaStageFurMade, gaStageFurShown},
		gaBloodyHeadItem: {gaStageBloodyMade, gaStageBloodyShown},
	}

	gaStageByLine = map[string]int{
		"Oh! I have an idea! If this beast ended up getting coated in flour, it wouldn't be hard for you to track it back to its home.":                                                                 gaStageMaryTalk,
		"Well if you manage to get hold of the beast's head, let me know. Until then, I can't pay you.":                                                                                                 gaStageGordonRefused,
		"That's the spirit! I've tried my hand at clay modelling in the past. You can make all sorts of things. Just get some soft clay and a knife and I'm sure you'll be able to make a lovely head.": gaStageMaryFake,
		"Quite rare because they don't exist! I'm no fool, this is clearly a pretend head! It doesn't even have any fur!":                                                                               gaStageClayShown,
		"You must take me for an idiot! This is some head you bought from a taxidermist or something. It's clearly not a fresh kill!":                                                                   gaStageFurShown,
		"A head like this deserves a place of honour! My friend, please could you mount it in our home?":                                                                                                gaStageBloodyShown,
	}
)

type gaAction struct {
	nailed   int
	attempts int
}

type gettingAheadQuest struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	scenes  *QuestScenes
	beasts  map[*game.Player]*game.NPC
	actions map[*game.Player]*gaAction
}

func gaMeetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillCrafting) >= gaCraftingLevel &&
		p.Skills().MaxLevel(game.SkillConstruction) >= gaConstructionLevel
}

func (g *gettingAheadQuest) coinsPending(p *game.Player) bool {
	return p81Attr(p, gaCoinsPendingAttr) == 1
}

func (g *gettingAheadQuest) coinsClaimed(p *game.Player) bool {
	return p81Attr(p, gaCoinsClaimedAttr) == 1
}

/** Monotonic stage advance; never moves a quest-complete player back. */
func (g *gettingAheadQuest) advanceTo(p *game.Player, stage int) {
	current := g.quest.GetStage(p)
	if current < stage && current >= gaStageStarted && current < gaStageComplete {
		g.quest.SetStage(p, stage)
	}
}

func gaHasTool(p *game.Player, itemIDs []int) bool {
	for _, id := range itemIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
		worn := p.Equipment().ItemAt(slot).ID()
		for _, id := range itemIDs {
			if worn == id {
				return true
			}
		}
	}
	return false
}

func gaNailCount(p *game.Player) int {
	sum := 0
	for _, id := range gaNailItems {
		sum += p.Inventory().GetAmount(id)
	}
	return sum
}

func (g *gettingAheadQuest) confirm(p *game.Player, title string, yes func()) {
	g.api.SendMultiChatboxPrompt(p, title,
		"Yes.", plugins.PromptCallback(func(*game.Player, int, string) { yes() }),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
		}))
}

func (g *gettingAheadQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= gaStageComplete {
		return []string{
			"<str>Gordon asked me to kill the beast that was stealing his livestock.</str>",
			"<str>I killed the headless beast, then fooled Gordon with a fake head</str>",
			"<str>and mounted it in his house.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= gaStageStarted {
		lines := []string{
			"Gordon asked me to kill the beast that has been stealing his livestock and bring him its head.",
		}
		switch {
		case stage < gaStageMaryTalk:
			lines = append(lines, "", "I should ask his wife <col=800000>Mary</col> if she has seen anything.")
		case stage < gaStageFlourPoured:
			lines = append(lines, "", "Mary suggested pouring <col=800000>flour</col> over the cattle gate to track the beast.")
		case stage < gaStageBeastKilled:
			lines = append(lines, "", "I covered the gate in flour and followed the trail to the <col=800000>Headless Beast's lair</col>.")
		case stage < gaStageGordonRefused:
			lines = append(lines, "", "I killed the headless beast. I should tell <col=800000>Gordon</col>.")
		case stage < gaStageMaryFake:
			lines = append(lines, "", "Gordon won't pay without a head. I should talk to <col=800000>Mary</col> again.")
		case stage < gaStageClayMade:
			lines = append(lines, "", "Mary suggested making a fake head from <col=800000>soft clay</col> with a knife.")
		case stage < gaStageClayShown:
			lines = append(lines, "", "I should show my clay head to <col=800000>Gordon</col>.")
		case stage < gaStageFurMade:
			lines = append(lines, "", "Gordon wasn't fooled. He said it needs fur.")
		case stage < gaStageFurShown:
			lines = append(lines, "", "I should show my fur head to <col=800000>Gordon</col>.")
		case stage < gaStageBloodyMade:
			lines = append(lines, "", "Gordon said the head needs blood on it.")
		case stage < gaStageBloodyShown:
			lines = append(lines, "", "I should show my bloody head to <col=800000>Gordon</col>.")
		case stage < gaStageMounted:
			lines = append(lines, "", "Gordon wants the head mounted in his house.")
		default:
			lines = append(lines, "", "I should tell <col=800000>Gordon</col> the head is mounted.")
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Gordon</col> on his farm",
		"south of the <col=800000>Farming Guild</col>.",
		"",
		"I need level 30 Crafting and level 26 Construction to start.",
	}
}

func (g *gettingAheadQuest) grantRewards(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCrafting, gaCraftingXP)
	p.Skills().AddExperiences(game.SkillConstruction, gaConstructionXP)
	if p81FreeSlots(p) == 0 && p.Inventory().GetAmount(gaCoinsItem) == 0 {
		p.SetAttribute(gaCoinsPendingAttr, 1)
		p.SetAttribute(gaCoinsClaimedAttr, 0)
		return
	}
	p81Give(p, gaCoinsItem, gaCoinsReward)
	p.SetAttribute(gaCoinsPendingAttr, 0)
	p.SetAttribute(gaCoinsClaimedAttr, 1)
}

func (g *gettingAheadQuest) reclaimCoins(p *game.Player) {
	if !g.coinsPending(p) {
		return
	}
	if p81FreeSlots(p) == 0 && p.Inventory().GetAmount(gaCoinsItem) == 0 {
		p.SendMessage("You need a free inventory slot to take the coins.")
		return
	}
	p81Give(p, gaCoinsItem, gaCoinsReward)
	p.SetAttribute(gaCoinsPendingAttr, 0)
	p.SetAttribute(gaCoinsClaimedAttr, 1)
	if sender := p81SenderOf(p); sender != nil {
		claimed := 0
		if g.coinsClaimed(p) {
			claimed = 1
		}
		sender.SendVarbit(gaVarbitCoins, claimed)
	}
}

func (g *gettingAheadQuest) selectGordonVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := g.quest.GetStage(p)
	switch {
	case stage >= gaStageComplete:
		return p81Variant(gaGordonPage, "standard-dialogue-after-completing-getting-ahead")
	case stage >= gaStageMounted:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-mounting-the-bloody-head")
	case stage >= gaStageBloodyShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-bloody-head-talking-to-gordon-again-after-making-the-bloody-head")
	case stage >= gaStageBloodyMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-bloody-head")
	case stage >= gaStageFurShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-fur-head-talking-to-gordon-again-after-making-the-fur-head")
	case stage >= gaStageFurMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-fur-head")
	case stage >= gaStageClayShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-clay-head-talking-to-gordon-again-after-making-the-clay-head")
	case stage >= gaStageClayMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-gordon-after-making-the-clay-head")
	case stage >= gaStageGordonRefused:
		return p81Variant(gaPage, "a-strange-beast-talking-to-gordon-after-killing-the-headless-beast-talking-to-gordon-again-after-killing-the-headless-beast")
	case stage >= gaStageBeastKilled:
		return p81Variant(gaPage, "a-strange-beast-talking-to-gordon-after-killing-the-headless-beast")
	case stage >= gaStageFlourPoured:
		return p81Variant(gaPage, "a-strange-beast-talking-to-gordon-after-pouring-the-flour")
	case stage >= gaStageMaryTalk:
		return p81Variant(gaPage, "a-strange-event-talking-to-gordon-after-talking-to-mary")
	case stage >= gaStageStarted:
		return p81Variant(gaPage, "a-strange-event-talking-to-gordon-talking-to-gordon-again-after-starting-the-quest")
	case p81Attr(p, gaMetGordonAttr) == 1:
		return p81Variant(gaPage, "a-strange-event-talking-to-gordon-talking-to-gordon-again-before-starting-the-quest")
	default:
		return p81Variant(gaPage, "a-strange-event-talking-to-gordon")
	}
}

func (g *gettingAheadQuest) selectMaryVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := g.quest.GetStage(p)
	if stage < gaStageStarted {
		return nil
	}
	switch {
	case stage >= gaStageComplete:
		if p81Attr(p, gaTanningUnlockedAttr) != 0 {
			return p81Variant(gaMaryPage, "standard-dialogue-after-completing-getting-ahead-after-unlocking-tanning")
		}
		return p81Variant(gaMaryPage, "standard-dialogue-after-completing-getting-ahead")
	case stage >= gaStageMounted:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-mounting-the-bloody-head")
	case stage >= gaStageBloodyShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-showing-gordon-the-bloody-head")
	case stage >= gaStageBloodyMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-making-the-bloody-head")
	case stage >= gaStageFurShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-showing-gordon-the-fur-head")
	case stage >= gaStageFurMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-making-the-fur-head")
	case stage >= gaStageClayShown:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-showing-gordon-the-clay-head")
	case stage >= gaStageClayMade:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-making-the-clay-head")
	case stage >= gaStageMaryFake:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-killing-the-beast-talking-to-mary-again-after-killing-the-beast")
	case stage >= gaStageGordonRefused:
		return p81Variant(gaPage, "a-strange-fake-talking-to-mary-after-killing-the-beast")
	case stage >= gaStageBeastKilled:
		return p81Variant(gaPage, "a-strange-beast-talking-to-mary-after-killing-the-beast-but-before-talking-to-gordon")
	case stage >= gaStageFlourPoured:
		return p81Variant(gaPage, "a-strange-beast-talking-to-mary-after-pouring-the-flour")
	case stage >= gaStageMaryTalk:
		return p81Variant(gaPage, "a-strange-event-talking-to-mary-talking-to-mary-again")
	default:
		return p81Variant(gaPage, "a-strange-event-talking-to-mary")
	}
}

func (g *gettingAheadQuest) tradeMary(event *plugins.NpcInteractionEvent) bool {
	if !gaMaryNPCs[event.NpcID] {
		return false
	}
	p := event.Player
	if g.quest.IsComplete(p) && p81Attr(p, gaTanningUnlockedAttr) != 0 {
		g.api.EmitCustomEvent("tanning:open", map[string]any{"player": p, "npc": event.NPC})
	} else {
		variant := "standard-dialogue"
		if g.quest.IsComplete(p) {
			variant = "standard-dialogue-after-completing-getting-ahead"
		}
		g.rt.startTranscript(p, event.NpcID, gaMaryPage, variant, event.NPC)
	}
	return true
}

func (g *gettingAheadQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	switch {
	case gaGordonNPCs[ctx.NpcID]:
		return g.selectGordonVariant(ctx.Player)
	case gaMaryNPCs[ctx.NpcID]:
		return g.selectMaryVariant(ctx.Player)
	case gaSergeantNPCs[ctx.NpcID]:
		stage := g.quest.GetStage(ctx.Player)
		if stage < gaStageStarted || stage >= gaStageComplete {
			return nil
		}
		return p81Variant(gaPage, "a-strange-event-talking-to-the-sergeant")
	}
	return nil
}

func (g *gettingAheadQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !gaGordonNPCs[event.NpcID] {
		return nil
	}
	switch event.StepID {
	case "F1Rypv": // requirements missing
		return p81Answer(!gaMeetsRequirements(event.Player))
	case "-vnUdk": // requirements met
		return p81Answer(gaMeetsRequirements(event.Player))
	case "Ve-vo0": // coins received
		return p81Answer(!g.coinsPending(event.Player))
	case "ybriIj": // coins missing
		return p81Answer(g.coinsPending(event.Player))
	}
	return nil
}

func (g *gettingAheadQuest) handleStartHook(event *game.NpcDialogueHookEvent) {
	if !gaGordonNPCs[event.NPCID] || event.Hook != gaStartHook {
		return
	}
	if g.quest.GetStage(event.Player) != 0 || !gaMeetsRequirements(event.Player) {
		return
	}
	g.quest.SetStage(event.Player, gaStageStarted)
}

func (g *gettingAheadQuest) handleDialogueAction(event *game.NpcDialogueActionEvent) {
	if !gaGordonNPCs[event.NPCID] && !gaMaryNPCs[event.NPCID] && event.NPCID != gaHeadlessBeastID {
		return
	}
	p := event.Player
	switch event.StepID {
	case "cUU4Bn":
		if gaMaryNPCs[event.NPCID] && g.quest.IsComplete(p) {
			event.Handled = true
			event.End = true
			npc := event.NPC
			g.rt.p81Later(p, 1, func() {
				g.api.EmitCustomEvent("tanning:open", map[string]any{"player": p, "npc": npc})
			})
		}
		return
	case "ORkcay", "LJaElH", "FcajVO":
		event.Handled = true
		return
	case "7aXCpS":
		event.Handled = true
		event.End = true
		g.waitOvernight(p)
		return
	case "eJJth4": // reclaim coins
		event.Handled = true
		g.reclaimCoins(p)
		return
	}
	if model, ok := gaHeadModelByStep[event.StepID]; ok {
		event.Box = &game.NpcDialogueBox{Items: []int{model}}
	}
	if event.StepID == "pL8hVR" || event.StepID == "xQdlJY" {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	if stage, ok := gaStageByStep[event.StepID]; ok {
		event.Handled = true
		g.advanceTo(p, stage)
	}
}

/** Pot of flour on a cattle-gate leaf; the transcript sets the flour stage. */
func (g *gettingAheadQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gaPotOfFlourItem || !gaFenceGateObjects[event.ObjectID] {
		return
	}
	stage := g.quest.GetStage(p)
	if stage < gaStageMaryTalk || stage >= gaStageBeastKilled {
		return
	}
	event.Handled = true
	if stage >= gaStageFlourPoured {
		return
	}
	if !p81Has(p, gaPotOfFlourItem, 1) {
		return
	}
	p81Delete(p, gaPotOfFlourItem, 1)
	p81Give(p, gaPotItem, 1)
	p.PerformAnimation(8837, 0)
	g.quest.SetStage(p, gaStageFlourPoured)
	g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-event-pouring-the-flour-on-the-gate", nil)
}

func gaDeleteOneOf(p *game.Player, itemIDs []int) {
	for _, id := range itemIDs {
		if p.Inventory().GetAmount(id) > 0 {
			p81Delete(p, id, 1)
			return
		}
	}
}

func (g *gettingAheadQuest) makeClayHead(p *game.Player) {
	if g.quest.GetStage(p) < gaStageMaryFake || g.quest.GetStage(p) >= gaStageMounted ||
		!p81Has(p, gaSoftClayItem, 1) || !p81Has(p, gaKnifeItem, 1) {
		return
	}
	p.PerformAnimation(8838, 0)
	p81Delete(p, gaSoftClayItem, 1)
	p81Give(p, gaClayHeadItem, 1)
	g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-fake-making-the-clay-head", nil)
}

func (g *gettingAheadQuest) makeFurHead(p *game.Player) {
	if g.quest.GetStage(p) < gaStageClayShown || g.quest.GetStage(p) >= gaStageMounted ||
		!p81Has(p, gaClayHeadItem, 1) || !gaHasTool(p, gaFurItems) {
		return
	}
	if !p81Has(p, gaNeedleItem, 1) || !p81Has(p, gaThreadItem, 1) {
		p.SendMessage("You need a needle and some thread to attach the fur.")
		return
	}
	p.PerformAnimation(8839, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2592, 1, 0)
	}
	p81Delete(p, gaClayHeadItem, 1)
	gaDeleteOneOf(p, gaFurItems)
	p81Delete(p, gaThreadItem, 1)
	p81Give(p, gaFurHeadItem, 1)
	g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-fake-making-the-fur-head", nil)
}

func (g *gettingAheadQuest) makeBloodyHead(p *game.Player) {
	if g.quest.GetStage(p) < gaStageFurShown || g.quest.GetStage(p) >= gaStageMounted ||
		!p81Has(p, gaFurHeadItem, 1) || !p81Has(p, gaRedDyeItem, 1) {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2392, 1, 0)
	}
	p81Delete(p, gaFurHeadItem, 1)
	p81Delete(p, gaRedDyeItem, 1)
	p81Give(p, gaBloodyHeadItem, 1)
	g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-fake-making-the-bloody-head", nil)
}

func (g *gettingAheadQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	stage := g.quest.GetStage(p)
	if stage < gaStageStarted || stage >= gaStageComplete {
		return
	}
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	hasAny := func(list []int) bool {
		for _, id := range list {
			if ids[id] {
				return true
			}
		}
		return false
	}
	switch {
	case ids[gaKnifeItem] && ids[gaSoftClayItem]:
		if stage < gaStageMaryFake || stage >= gaStageMounted {
			return
		}
		event.Handled = true
		g.confirm(p, "Sculpt a clay head?", func() { g.makeClayHead(p) })
	case ids[gaClayHeadItem] && hasAny(gaFurItems):
		if stage < gaStageClayShown || stage >= gaStageMounted {
			return
		}
		event.Handled = true
		g.confirm(p, "Attach the fur to the clay head?", func() { g.makeFurHead(p) })
	case ids[gaFurHeadItem] && ids[gaRedDyeItem]:
		if stage < gaStageFurShown || stage >= gaStageMounted {
			return
		}
		event.Handled = true
		g.confirm(p, "Dye the fur head?", func() { g.makeBloodyHead(p) })
	case ids[gaFurHeadItem] && hasAny(gaBloodItems):
		if stage < gaStageFurShown || stage >= gaStageBloodyShown {
			return
		}
		event.Handled = true
		g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-fake-using-a-vial-of-blood-or-a-blood-pint-on-the-fur-head", nil)
	}
}

func (g *gettingAheadQuest) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if !gaGordonNPCs[event.NpcID] {
		return
	}
	variant, ok := gaShowVariants[event.ItemID]
	if !ok {
		return
	}
	stage := g.quest.GetStage(p)
	if stage < gaStageStarted || stage >= gaStageComplete {
		return
	}
	window, hasWindow := gaHeadShowWindow[event.ItemID]
	if hasWindow && (stage < window[0] || stage >= window[1]) {
		return
	}
	event.Handled = true
	if hasWindow {
		g.rt.startTranscriptSelect(p, gaGordonNPC, gaPage, variant, event.Target,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return steps
				}
				return steps[1:]
			})
		return
	}
	g.rt.startTranscript(p, gaGordonNPC, gaPage, variant, event.Target)
}

func (g *gettingAheadQuest) handleBeastDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != gaHeadlessBeastID {
		return
	}
	killer := event.Killer
	if killer == nil || g.beasts[killer] != event.NPC {
		return
	}
	delete(g.beasts, killer)
	stage := g.quest.GetStage(killer)
	if stage < gaStageFlourPoured || stage >= gaStageBeastKilled {
		return
	}
	g.quest.SetStage(killer, gaStageBeastKilled)
	g.rt.startTranscript(killer, gaHeadlessBeastID, gaPage, "a-strange-beast-upon-killing-the-headless-beast", nil)
}

func (g *gettingAheadQuest) removeBeast(p *game.Player) {
	if beast := g.beasts[p]; beast != nil {
		g.api.RemoveNpc(beast)
		delete(g.beasts, p)
	}
}

// gaBeastCombat is the Headless Beast's melee method with its boulder
// stomp: capture1692 shows five melee swings before a stomp; the 1/6
// selection and 4-tick impact need another capture (upstream shortcut).
type gaBeastCombat struct {
	game.CombatMethod
	quest   *gettingAheadQuest
	boulder map[*game.NPC]bool
}

func (m *gaBeastCombat) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if npc == nil || player == nil || m.quest.beasts[player] != npc || rand.Float64() >= 1.0/6.0 {
		if npc != nil {
			delete(m.boulder, npc)
		}
		m.CombatMethod.Start(attacker, target)
		return
	}
	m.boulder[npc] = true
	npc.PerformAnimation(gaBeastStompAnim, 0)
	tile := player.Location()
	if sender := p81SenderOf(player); sender != nil {
		sender.SendSound(2406, 1, 0)
	}
	active := func() bool {
		return m.quest.beasts[player] == npc &&
			player.Skills().CurrentLevel(game.SkillHitpoints) > 0
	}
	m.quest.rt.p81Later(npc, 1, func() {
		if active() {
			if sender := p81SenderOf(player); sender != nil {
				sender.SendGraphic(gaBeastRockGraphic, 0, 0, tile.X, tile.Y, tile.Z)
			}
		}
	})
	m.quest.rt.p81Later(npc, gaBoulderTicks, func() {
		if !active() || player.Location() != tile {
			return
		}
		damage := 12 + rand.IntN(5)
		player.GetCombat().HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	})
}

func (m *gaBeastCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if npc := attacker.AsNPC(); npc != nil && m.boulder[npc] {
		return nil
	}
	return m.CombatMethod.Hits(attacker, target)
}

func (m *gaBeastCombat) AttackSpeed(attacker *game.Mobile) int { return 4 }

func (g *gettingAheadQuest) ensureHeadlessBeast(p *game.Player) {
	if g.beasts[p] != nil || g.quest.GetStage(p) >= gaStageBeastKilled {
		return
	}
	beast := g.api.SpawnNpc(gaHeadlessBeastID, game.Location{X: 1187, Y: 10020, Z: 0}, p)
	if beast == nil {
		return
	}
	beast.SetOwnerOnly(true)
	if coordinator := beast.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(2)
	}
	g.beasts[p] = beast
	beast.GetCombat().Attack(&p.Mobile)
}

func (g *gettingAheadQuest) syncCoinReward(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		claimed := 0
		if g.coinsClaimed(p) {
			claimed = 1
		}
		sender.SendVarbit(gaVarbitCoins, claimed)
	}
}

func (g *gettingAheadQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	g.rt.refreshQuestList(p, false)
	if g.quest.IsComplete(p) && !g.coinsPending(p) {
		p.SetAttribute(gaCoinsClaimedAttr, 1)
	}
	g.syncCoinReward(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(696, p81Attr(p, gaTanningUnlockedAttr))
		sender.SendVarbit(697, p81Attr(p, gaMetGordonAttr))
		sender.SendVarbit(9684, p81Attr(p, gaNailsTakenAttr))
	}
	if p81Attr(p, gaFinishPendingAttr) != 0 && g.quest.GetStage(p) == gaStageMounted {
		p.SetAttribute(gaFinishPendingAttr, 0)
	}
	// Older builds saved 6 after consuming the flour, before its transcript
	// moved to 8.
	if g.quest.GetStage(p) == gaLegacyFlourPouring {
		g.quest.SetStage(p, gaStageFlourPoured)
	}
	if g.quest.GetStage(p) == gaStageFlourPoured {
		g.rt.p81Later(p, 1, func() { g.waitOvernight(p) })
	}
	loc := p.Location()
	if loc.X >= 1175 && loc.X <= 1205 && loc.Y >= 10010 && loc.Y <= 10040 &&
		g.quest.GetStage(p) >= gaStageLairEntered {
		g.ensureHeadlessBeast(p)
	}
}

func (g *gettingAheadQuest) cancelAction(p *game.Player) {
	if token := g.actions[p]; token != nil {
		g.rt.p81Cancel(token)
		delete(g.actions, p)
	}
	p.MovementQueue().SetBlockMovement(false)
}

func (g *gettingAheadQuest) handleCaveClick(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	loc := event.Location
	if event.ObjectID == gaCaveEnterObject && loc.X == 1211 && loc.Y == 3646 {
		event.Handled = true
		if g.quest.GetStage(p) < gaStageFlourTrail {
			p.SendMessage("You have no reason to enter this cave.")
			return true
		}
		g.confirm(p, "This cave looks dangerous. Are you sure you want to enter?", func() {
			if g.actions[p] != nil {
				return
			}
			token := &gaAction{}
			g.actions[p] = token
			p.MovementQueue().SetBlockMovement(true)
			g.scenes.Fade(p, true)
			g.rt.p81Later(token, 2, func() {
				if g.actions[p] != token {
					return
				}
				p81Move(p, game.Location{X: 1190, Y: 10028, Z: 0})
				g.advanceTo(p, gaStageLairEntered)
				g.ensureHeadlessBeast(p)
			})
			g.rt.p81Later(token, 3, func() {
				if g.actions[p] != token {
					return
				}
				delete(g.actions, p)
				g.scenes.Fade(p, false)
				p.MovementQueue().SetBlockMovement(false)
			})
		})
		return true
	}
	if event.ObjectID == gaCaveExitObject && loc.X == 1189 && loc.Y == 10029 {
		event.Handled = true
		g.removeBeast(p)
		p81Move(p, game.Location{X: 1212, Y: 3648, Z: 0})
		return true
	}
	return false
}

func (g *gettingAheadQuest) searchSkeleton(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	event.Handled = true
	if p81Has(p, gaJournalItem, 1) || p81Has(p, gaJournal2Item, 1) {
		p.SendMessage("You have already taken the journal.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space for the journal.")
		return true
	}
	p81Give(p, gaJournalItem, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(695, 1)
	}
	p.SendMessage("You search the skeleton and find a journal.")
	return true
}

/** ga_flourbarrel upstairs: fill an empty pot with flour. */
func (g *gettingAheadQuest) takeFlourFromBarrel(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	event.Handled = true
	if !p81Has(p, gaPotItem, 1) {
		p.SendMessage("You need an empty pot to hold the flour.")
		return true
	}
	p81Delete(p, gaPotItem, 1)
	p81Give(p, gaPotOfFlourItem, 1)
	p.SendMessage("You fill the pot with flour.")
	return true
}

/** ga_shelves by the stairs: some red dye for the fake head. */
func (g *gettingAheadQuest) searchShelves(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	event.Handled = true
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p81Give(p, gaRedDyeItem, 1)
	p.SendMessage("You take some red dye from the shelves.")
	return true
}

/** ga_workbench in the shed north of the house: nails for the mounting. */
func (g *gettingAheadQuest) searchWorkbench(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	event.Handled = true
	if p81Attr(p, gaNailsTakenAttr) != 0 {
		p.SendMessage("You have already taken all the nails here.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p81Give(p, gaIronNailsItem, 20)
	p.SetAttribute(gaNailsTakenAttr, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(9684, 1)
	}
	p.SendMessage("You take some iron nails from the workbench.")
	return true
}

/** ga_rocks_pickaxe at the Kebos mine: the stuck pickaxe, one per player. */
func (g *gettingAheadQuest) takePickaxe(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	event.Handled = true
	if p81Attr(p, gaPickaxeTakenAttr) == 1 {
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p.SetAttribute(gaPickaxeTakenAttr, 1)
	p81Give(p, gaBronzePickaxe, 1)
	p.SendMessage("You take a bronze pickaxe from the rocks.")
	return true
}

func gaCanMountHead(p *game.Player) bool {
	return p81Has(p, gaBloodyHeadItem, 1) &&
		p81Has(p, gaPlankItem, 2) &&
		gaNailCount(p) >= 6 &&
		gaHasTool(p, gaHammerItems) &&
		gaHasTool(p, gaSawItems)
}

func gaUseNail(p *game.Player) bool {
	index := -1
	for i, id := range gaNailItems {
		if p81Has(p, id, 1) {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}
	p81Delete(p, gaNailItems[index], 1)
	level := p.Skills().CurrentLevel(game.SkillConstruction)
	if level < 1 {
		level = 1
	}
	if level > 99 {
		level = 99
	}
	// Wiki confirms the quality/level trend, not rates; estimated roll.
	bent := rand.Float64() < float64(gaNailBendBase[index])/100*float64(100-level)/100
	if bent {
		p.SendMessage("You bend the nail.")
	} else {
		p.SendMessage("You use a nail.")
	}
	return !bent
}

func (g *gettingAheadQuest) buildMountedHead(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != gaMountedHeadObject {
		return false
	}
	event.Handled = true
	if g.quest.GetStage(p) != gaStageBloodyShown || g.actions[p] != nil {
		return true
	}
	if !gaCanMountHead(p) {
		p.SendMessage("You need the bloody head, two planks, six nails, a hammer and a saw.")
		return true
	}
	token := &gaAction{}
	origin := p.Location()
	g.actions[p] = token
	p.MovementQueue().SetBlockMovement(true)
	p.PerformAnimation(3676, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(938, 1, 0)
	}
	valid := func() bool {
		return g.actions[p] == token && p.Location() == origin &&
			g.quest.GetStage(p) == gaStageBloodyShown && p81Has(p, gaBloodyHeadItem, 1) &&
			p81Has(p, gaPlankItem, 2) && gaHasTool(p, gaHammerItems) && gaHasTool(p, gaSawItems)
	}
	var hammerNail func()
	hammerNail = func() {
		if g.actions[p] != token {
			return
		}
		if !valid() {
			g.cancelAction(p)
			return
		}
		if token.nailed == 6 {
			p81Delete(p, gaBloodyHeadItem, 1)
			p81Delete(p, gaPlankItem, 2)
			g.cancelAction(p)
			g.quest.SetStage(p, gaStageMounted)
			g.rt.startTranscript(p, gaGordonNPC, gaPage, "a-strange-fake-mounting-the-bloody-head", nil)
			return
		}
		if gaNailCount(p) == 0 {
			p.SendMessage("You don't have any nails left.")
			g.cancelAction(p)
			return
		}
		if gaUseNail(p) {
			token.nailed++
		}
		token.attempts++
		if token.nailed < 6 {
			p.PerformAnimation(3676, 0)
		}
		if token.attempts%2 == 0 {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSound(938, 1, 0)
			}
		}
		g.rt.p81Later(token, 1, hammerNail)
	}
	g.rt.p81Later(token, 1, hammerNail)
	return true
}

func (g *gettingAheadQuest) waitOvernight(p *game.Player) {
	if g.quest.GetStage(p) != gaStageFlourPoured || g.actions[p] != nil {
		return
	}
	token := &gaAction{}
	g.actions[p] = token
	p.MovementQueue().SetBlockMovement(true)
	g.scenes.Fade(p, true)
	g.rt.p81Later(token, 2, func() {
		if g.actions[p] == token {
			g.advanceTo(p, gaStageFlourTrail)
		}
	})
	g.rt.p81Later(token, 4, func() {
		if g.actions[p] != token {
			return
		}
		g.scenes.Fade(p, false)
		g.cancelAction(p)
		game.SendStatementDialogue(p, "You head off for the night and come back the next day.", true)
		g.scenes.CloseFade(p)
		g.rt.startTranscriptSelect(p, gaGordonNPC, gaPage, "a-strange-event-pouring-the-flour-on-the-gate", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) <= 3 {
					return steps
				}
				return steps[3:]
			})
	})
}

func (g *gettingAheadQuest) handleLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if !gaGordonNPCs[event.NPCID] && !gaMaryNPCs[event.NPCID] {
		return
	}
	if gaGordonNPCs[event.NPCID] && p81Attr(p, gaMetGordonAttr) == 0 {
		event.Before = func() {
			p.SetAttribute(gaMetGordonAttr, 1)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(697, 1)
			}
		}
	}
	if gaMaryNPCs[event.NPCID] && event.Text == "With the beast dealt with, I've been able to get back to tanning again." {
		event.Before = func() {
			p.SetAttribute(gaTanningUnlockedAttr, 1)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(696, 1)
			}
		}
	}
	if stage, ok := gaStageByLine[event.Text]; ok {
		event.Before = func() { g.advanceTo(p, stage) }
	}
	if event.Text == "That's great! I'd say it's about time for your reward. But first, let's have a look at this head..." {
		event.After = func() { g.inspectHead(p) }
	}
}

func (g *gettingAheadQuest) inspectHead(p *game.Player) {
	if g.quest.GetStage(p) != gaStageMounted || g.scenes.Get(p) != nil {
		return
	}
	p.SetAttribute(gaFinishPendingAttr, 1)
	g.scenes.Fade(p, true)
	g.scenes.Hold(p)
	g.scenes.Controls(p, true, true)
	exit := game.Location{X: 1249, Y: 3684, Z: 0}
	at := SourceTile{X: 1239, Y: 3681, Z: 0}
	scene := g.scenes.Open(p, "getting-ahead-inspection",
		[]SceneBounds{{1232, 1247, 3672, 3695, 0}},
		SceneRules{}, OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 154, SourceChunkY: 459, Size: 4},
			At:       &at,
			Exit:     &exit,
		})
	if scene == nil {
		return
	}
	var gordon, mary *game.NPC
	g.scenes.Later(scene, 3, func() {
		if g.scenes.Get(p) != scene {
			return
		}
		gordon = g.scenes.Actor(scene, gaGordon2NPC, SourceTile{X: 1239, Y: 3683, Z: 0}, nil)
		mary = g.scenes.Actor(scene, 10504, SourceTile{X: 1238, Y: 3677, Z: 0}, nil)
		for _, loc := range []SceneLoc{
			{ID: 40381, Tile: SourceTile{X: 1239, Y: 3685, Z: 0}, Type: 10, Face: 3},
			{ID: 40382, Tile: SourceTile{X: 1237, Y: 3683, Z: 0}, Type: 0, Face: 2},
			{ID: 40382, Tile: SourceTile{X: 1242, Y: 3682, Z: 0}, Type: 0, Face: 1},
			{ID: 40382, Tile: SourceTile{X: 1245, Y: 3685, Z: 0}, Type: 0, Face: 0},
			{ID: 40363, Tile: SourceTile{X: 1240, Y: 3688, Z: 0}, Type: 10, Face: 2},
		} {
			g.scenes.Loc(scene, loc, nil)
		}
	})
	g.scenes.Later(scene, 4, func() {
		if g.scenes.Get(p) != scene {
			return
		}
		g.scenes.Camera(p,
			CameraTile{X: 1238, Y: 3677, Height: 420},
			CameraTile{X: 1239, Y: 3683, Height: 40},
			CameraRates{Rate: 232, Rate2: 100})
		if gordon != nil {
			gordon.PerformAnimation(862, 0)
		}
	})
	g.scenes.Later(scene, 5, func() {
		if g.scenes.Get(p) == scene {
			g.scenes.Fade(p, false)
		}
	})
	for tick := 6; tick <= 9; tick++ {
		tick := tick
		g.scenes.Later(scene, tick, func() {
			if g.scenes.Get(p) == scene && mary != nil {
				g.scenes.Walk(mary, SourceTile{X: 1238, Y: 3677 + tick - 5, Z: 0})
			}
		})
	}
	g.scenes.Later(scene, 10, func() {
		if g.scenes.Get(p) == scene && mary != nil {
			face := SourceTile{X: 1239, Y: 3683, Z: 0}
			g.scenes.Face(mary, face)
		}
	})
	for _, step := range []struct{ tick, anim int }{{8, 861}, {11, 862}, {15, 861}, {18, 862}} {
		step := step
		g.scenes.Later(scene, step.tick, func() {
			if g.scenes.Get(p) == scene && gordon != nil {
				gordon.PerformAnimation(step.anim, 0)
			}
		})
	}
	g.scenes.Later(scene, 13, func() {
		if g.scenes.Get(p) != scene {
			return
		}
		p.PerformAnimation(4275, 0)
		if mary != nil {
			mary.PerformAnimation(4275, 12)
		}
	})
	g.scenes.Later(scene, 16, func() {
		if g.scenes.Get(p) == scene {
			g.scenes.Fade(p, true)
		}
	})
	g.scenes.Later(scene, 19, func() {
		if g.scenes.Get(p) != scene {
			return
		}
		g.scenes.End(p, false)
		p81Move(p, exit)
		token := &gaAction{}
		g.actions[p] = token
		g.rt.p81Later(token, 3, func() { g.scenes.Fade(p, false) })
		g.rt.p81Later(token, 5, func() {
			if g.actions[p] != token {
				return
			}
			g.cancelAction(p)
			p.SetAttribute(gaFinishPendingAttr, 0)
			g.quest.Complete(p, CompleteOptions{})
			g.syncCoinReward(p)
			g.scenes.CloseFade(p)
			g.scenes.Controls(p, false, false)
		})
	})
}

func (g *gettingAheadQuest) onSceneEnd(p *game.Player, scene *Scene, logout bool) {
	if scene == nil || scene.Name != "getting-ahead-inspection" {
		return
	}
	g.scenes.CloseFade(p)
	g.scenes.Controls(p, false, false)
}

func (g *gettingAheadQuest) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	g.cancelAction(p)
	g.removeBeast(p)
	if scene := g.scenes.Get(p); scene != nil {
		g.scenes.End(p, true)
		p81Move(p, game.Location{X: 1249, Y: 3684, Z: 0})
	}
}

func registerGettingAhead(rt *runtime, api *plugins.Api) *gettingAheadQuest {
	g := &gettingAheadQuest{
		rt: rt, api: api,
		beasts:  map[*game.Player]*game.NPC{},
		actions: map[*game.Player]*gaAction{},
	}
	g.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd:             g.onSceneEnd,
		RecoveryAttribute: "getting-ahead:inspection-exit",
	})

	api.PersistAttribute(gaMetGordonAttr)
	api.PersistAttribute(gaCoinsPendingAttr)
	api.PersistAttribute(gaCoinsClaimedAttr)
	api.PersistAttribute(gaPickaxeTakenAttr)
	api.PersistAttribute(gaNailsTakenAttr)
	api.PersistAttribute(gaFinishPendingAttr)
	api.PersistAttribute(gaTanningUnlockedAttr)

	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "getting_ahead",
		Name:            "Getting Ahead",
		VarpID:          gaVarp,
		HasVarp:         true,
		VarbitID:        gaVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(gaStageStarted),
		CompletionValue: intPtr(gaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: gaCraftingXP, Label: "Crafting"},
			{SkillID: game.SkillConstruction, Amount: gaConstructionXP, Label: "Construction"},
		},
		ScrollItemID:    intPtr(gaCoinsItem),
		RewardItemLabel: "3,000 Coins",
		OtherRewards:    []string{"Access to a tannery in the Kebos Lowlands"},
		BuildJournal:    g.buildJournal,
		OnReward:        g.grantRewards,
	})

	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcInteraction("Mary", map[string]plugins.NpcInteractionHandler{"Trade": g.tradeMary})
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			g.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			g.handleDialogueAction(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			g.handleLine(event)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			g.syncCoinReward(p)
		}
	})
	api.OnItemOnObject(g.handleItemOnObject, nil)
	api.OnItemOnItem(g.handleItemOnItem, nil)
	api.OnItemOnNpc(g.handleItemOnNpc, nil)
	api.OnObjectFirstClick([]int{gaCaveEnterObject, gaCaveExitObject}, g.handleCaveClick)
	api.OnObjectFirstClick([]int{gaSkeletonObject}, g.searchSkeleton)
	api.OnObjectFirstClick([]int{gaFlourBarrelObject}, g.takeFlourFromBarrel)
	api.OnObjectFirstClick([]int{gaShelvesObject}, g.searchShelves)
	api.OnObjectFirstClick([]int{gaWorkbenchObject}, g.searchWorkbench)
	api.OnObjectFirstClick([]int{gaRocksObject}, g.takePickaxe)
	api.OnObjectInteractionNamed("Mounted Head Space", map[string]plugins.ObjectInteractionHandler{
		"Build": g.buildMountedHead,
	})
	api.OnNpcDeath(g.handleBeastDeath)
	api.RegisterNpcCombatMethodProvider([]int{gaHeadlessBeastID},
		func(npc *game.NPC) any {
			return &gaBeastCombat{CombatMethod: game.MeleeMethod, quest: g, boulder: map[*game.NPC]bool{}}
		}, false)
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(g.handleLogout)
	return g
}
