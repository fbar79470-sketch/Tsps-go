package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Legends' Quest (members), ported from
// LegendsQuest.Quest.js (~2,279 lines).
//
// Stages are the real OSRS varp 139 values: 0 not
// started, 1 started (Radimus notes), 2 jungle mapped,
// 3 got bullroarer, 4 swung bullroarer, 5 agreed to free
// Ungadulu, 6 found cave entrance, 7 spoke Ungadulu, 8
// Gujuo told of sacred water, 10 sacred water in bowl,
// 11 Binding Book used, 12 Nezikchened beaten at the
// fire wall, 13 seeds germinated, 14 pool dried, 15
// bravery potion learned, 16 entered lower caves, 17
// heart crystal fused, 18 heart in recess, 19 boulder
// pushed, 20 dark dagger received, 22 Nezikchened beaten
// at the spring, 25 sacred water collected, 30 Yommi
// totem carved, 32 final Nezikchened summoned, 35 final
// Nezikchened beaten, 40 totem replaced, 45 gilded totem
// received, 50 returned to Radimus, 55/60/65 guild
// training, 70 complete (varp publishes 75 then).
//
// Requirements: 107 quest points, Family Crest, Heroes'
// Quest, Shilo Village, Underground Pass, Waterfall
// Quest, and 50 Agility/Crafting/Smithing/Strength/
// Thieving/Woodcutting, 45 Herblore, 56 Magic, 52
// Mining, 42 Prayer. Unregistered prerequisites fail
// closed (stage attributes are also read, as upstream).
// Rewards: 4 Quest Points; Legends' Guild access;
// 30,000 XP in four skills of your choice (guild
// training, stages 50-70).
//
// Gaps / approximations (fail closed, named; upstream's
// documented simplifications kept):
//   - The cave trials are compressed: outer/mining/
//     strength/magic gates and the marked wall are wired,
//     the gem puzzle is skipped; inserting the five
//     S.M.E.L.L. runes in order grants the Book of
//     Binding directly. The magic gate accepts any orb
//     item instead of the Charge Orb spell.
//   - The Yommi tree rot timers are not reproduced; the
//     tree stays at its current form until used.
//   - Nezikchened/Echned/Viyeldi/Gujuo are spawned
//     owner-only when reached; hero crystal pieces are
//     granted on the heroes' death. NPCs whose cache ids
//     upstream read from generated identifiers are also
//     matched by definition name, so a spawn with a
//     sibling id still routes (anti-softlock).
//   - Guild gate/door leaves are not animated; crossing
//     is a teleport across the gate line with the same
//     allowance checks and refusal messages.

const (
	legendsPage      = "Legends' Quest"
	legendsStartHook = "quest:legends-quest:start"
	legendsVarp      = 139

	legendsStageStarted     = 1
	legendsStageMapped      = 2
	legendsStageBullroarer  = 3
	legendsStageSwung       = 4
	legendsStageAccepted    = 5
	legendsStageEntrance    = 6
	legendsStageUngadulu    = 7
	legendsStageHolyWater   = 8
	legendsStageFilledBowl  = 10
	legendsStageSummoned    = 11
	legendsStageFireBeaten  = 12
	legendsStageGerminated  = 13
	legendsStagePoolDried   = 14
	legendsStageBravery     = 15
	legendsStageLower       = 16
	legendsStageCrystal     = 17
	legendsStageRecess      = 18
	legendsStageBoulder     = 19
	legendsStageDagger      = 20
	legendsStageWaterBeaten = 22
	legendsStageSacredWater = 25
	legendsStageTotem       = 30
	legendsStageFinalSpawn  = 32
	legendsStageFinalBeaten = 35
	legendsStageReplaced    = 40
	legendsStageGilded      = 45
	legendsStageReturned    = 50
	legendsStageComplete    = 70

	legendsRadimusNPC     = 3953
	legendsRadimusSpawn1  = 10712
	legendsRadimusSpawn2  = 10713
	legendsUngaduluNPC    = 3957
	legendsUngaduluPoss   = 3958
	legendsNezikchenedNPC = 3962
	legendsViyeldiNPC     = 3963

	legendsNotesItem       = 714
	legendsNotesDoneItem   = 715
	legendsBullroarerItem  = 716
	legendsSketchItem      = 720
	legendsGoldBowlItem    = 721
	legendsBlessedBowlItem = 722
	legendsBowlWaterItem   = 723
	legendsBowlPureItem    = 724
	legendsBowlBlessedItem = 725
	legendsBowlPureBlessed = 726
	legendsReedItem        = 727
	legendsReedSoggyItem   = 728
	legendsTomeItem        = 729
	legendsBindingBookItem = 730
	legendsEnchantedVial   = 731
	legendsHolyWaterItem   = 732
	legendsSeedsItem       = 735
	legendsSeedsGermItem   = 736
	legendsSnakeMixItem    = 737
	legendsArdrigMixItem   = 738
	legendsBraveryItem     = 739
	legendsChunkItem       = 741
	legendsHunkItem        = 742
	legendsLumpItem        = 743
	legendsHeartItem       = 744
	legendsHeartGlowItem   = 745
	legendsDarkDaggerItem  = 746
	legendsGlowDaggerItem  = 747
	legendsHolyForceItem   = 748
	legendsTotemItem       = 749
	legendsGildedTotemItem = 750
	legendsPapyrusItem     = 970
	legendsCharcoalItem    = 973
	legendsMacheteItem     = 975
	legendsKnifeItem       = 946
	legendsRopeItem        = 954
	legendsVialItem        = 229
	legendsSnakeWeedItem   = 1526
	legendsArdrigalItem    = 1528
	legendsGoldBarItem     = 2357
	legendsHammerItem      = 2347
	legendsSoulRune        = 566
	legendsMindRune        = 558
	legendsEarthRune       = 557
	legendsLawRune         = 563
	legendsLockpickItem    = 1523
	legendsCoinsItem       = 995
	legendsOrbItem         = 567

	legendsAttrMap      = "quest.legends_quest.map"
	legendsAttrBowlUses = "quest.legends_quest.bowl_uses"
	legendsAttrRunes    = "quest.legends_quest.runes"
	legendsAttrRope     = "quest.legends_quest.winch_rope"
	legendsAttrBravery  = "quest.legends_quest.bravery"
	legendsAttrViyeldi  = "quest.legends_quest.viyeldi"
	legendsAttrCrystals = "quest.legends_quest.crystals"
	legendsAttrSoaked   = "quest.legends_quest.soaked"
	legendsAttrTraining = "quest.legends_quest.training"
)

var (
	legendsRadimusIDs = map[int]bool{
		legendsRadimusNPC: true, legendsRadimusSpawn1: true, legendsRadimusSpawn2: true,
	}
	legendsUngaduluIDs    = map[int]bool{legendsUngaduluNPC: true, legendsUngaduluPoss: true}
	legendsRequiredSkills = []struct {
		skill int
		level int
		name  string
	}{
		{game.SkillAgility, 50, "Agility"}, {game.SkillCrafting, 50, "Crafting"},
		{game.SkillHerblore, 45, "Herblore"}, {game.SkillMagic, 56, "Magic"},
		{game.SkillMining, 52, "Mining"}, {game.SkillPrayer, 42, "Prayer"},
		{game.SkillSmithing, 50, "Smithing"}, {game.SkillStrength, 50, "Strength"},
		{game.SkillThieving, 50, "Thieving"}, {game.SkillWoodcutting, 50, "Woodcutting"},
	}
	legendsRequiredQuests = []struct {
		key      string
		complete int
		name     string
	}{
		{"family_crest", 11, "Family Crest"}, {"heroes_quest", 15, "Heroes' Quest"},
		{"shilo_village", 15, "Shilo Village"}, {"underground_pass", 10, "Underground Pass"},
	}
	legendsTrainingSkills = map[string]struct {
		label string
		skill int
	}{
		"attack": {"Attack", game.SkillAttack}, "defence": {"Defence", game.SkillDefence},
		"strength": {"Strength", game.SkillStrength}, "hitpoints": {"Hitpoints", game.SkillHitpoints},
		"prayer": {"Prayer", game.SkillPrayer}, "magic": {"Magic", game.SkillMagic},
		"woodcutting": {"Woodcutting", game.SkillWoodcutting},
		"crafting":    {"Crafting", game.SkillCrafting}, "smithing": {"Smithing", game.SkillSmithing},
		"herblore": {"Herblore", game.SkillHerblore}, "agility": {"Agility", game.SkillAgility},
		"thieving": {"Thieving", game.SkillThieving},
	}
	legendsRuneOrder = []int{
		legendsSoulRune, legendsMindRune, legendsEarthRune, legendsLawRune, legendsLawRune,
	}
	legendsHeroCrystals = map[string]int{
		"san tojalon": legendsChunkItem, "irvig senay": legendsHunkItem,
		"ranalph devere": legendsLumpItem,
	}
	legendsCaveEntrance = game.Location{X: 2773, Y: 9341, Z: 0}
	legendsCaveExit     = game.Location{X: 2781, Y: 2934, Z: 0}
	legendsLowerCaves   = game.Location{X: 2377, Y: 4712, Z: 0}
)

type legendsQuest struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	tracked map[*game.Player]map[string]*game.NPC
}

func (q *legendsQuest) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *legendsQuest) setStage(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
}

func (q *legendsQuest) questStageAttr(p *game.Player, key string, completeAt int) bool {
	if quest := q.rt.questByKey(key); quest != nil {
		return quest.IsComplete(p)
	}
	return p81Attr(p, "quest."+key+".stage") >= completeAt
}

func (q *legendsQuest) meetsQuestRequirements(p *game.Player) bool {
	if p == nil || p81Attr(p, questPointsAttribute) < 107 {
		return false
	}
	if !k132aQuestComplete(q.rt, p, "waterfall_quest") &&
		p81Attr(p, "quest.waterfall_quest.stage") < 10 {
		return false
	}
	for _, req := range legendsRequiredQuests {
		if !q.questStageAttr(p, req.key, req.complete) {
			return false
		}
	}
	return true
}

func (q *legendsQuest) meetsRequirements(p *game.Player) bool {
	if p == nil {
		return false
	}
	for _, req := range legendsRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	return q.meetsQuestRequirements(p)
}

func (q *legendsQuest) missingText(p *game.Player) []string {
	var lines []string
	if p81Attr(p, questPointsAttribute) < 107 {
		lines = append(lines, "You need 107 quest points to start Legends' Quest.")
	}
	for _, req := range legendsRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			lines = append(lines, "You need level "+legendsItoa(req.level)+" "+req.name+".")
		}
	}
	for _, req := range legendsRequiredQuests {
		if !q.questStageAttr(p, req.key, req.complete) {
			lines = append(lines, "You need to complete "+req.name+".")
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "You do not meet the requirements for Legends' Quest.")
	}
	return lines
}

func legendsItoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}

func (q *legendsQuest) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, legendsPage, variant, nil)
}

func (q *legendsQuest) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= legendsStageComplete:
		return []string{
			"<str>I mapped the Kharazi Jungle, freed Ungadulu, defeated</str>",
			"<str>Nezikchened and replaced the Yommi totem.</str>",
			"",
			"<str>I am a member of the Legends' Guild.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= legendsStageReturned:
		return []string{"<str>I returned the gilded totem to Radimus Erkle.</str>", "",
			"I should claim my <col=800000>guild training</col> from Radimus."}
	case stage >= legendsStageGilded:
		return []string{"<str>Gujuo gave me the gilded totem.</str>", "",
			"I should return to <col=800000>Radimus Erkle</col> at the Legends' Guild."}
	case stage >= legendsStageTotem:
		return []string{"<str>I carved a Yommi totem.</str>", "",
			"I should replace the corrupt totem in the lower caves."}
	case stage >= legendsStageSacredWater:
		return []string{"<str>I collected sacred water.</str>", "",
			"I should grow a <col=800000>Yommi tree</col> and carve a totem."}
	case stage >= legendsStageDagger:
		return []string{"<str>Echned Zekin gave me a dark dagger.</str>", "",
			"I should deal with <col=800000>Viyeldi</col> and Nezikchened at the spring."}
	case stage >= legendsStageLower:
		return []string{"<str>I entered the lower caves.</str>", "",
			"The heroes' crystal pieces can be fused into a heart crystal."}
	case stage >= legendsStageBravery:
		return []string{"<str>Gujuo taught me the bravery potion.</str>", "",
			"I should drink it and enter the lower caves."}
	case stage >= legendsStageFireBeaten:
		return []string{"<str>I defeated Nezikchened at the fire wall.</str>", "",
			"I should germinate the Yommi seeds and dry the sacred pool."}
	case stage >= legendsStageUngadulu:
		return []string{"<str>I found Ungadulu possessed in the shaman cave.</str>", "",
			"Gujuo may know how to free him with sacred water."}
	case stage >= legendsStageAccepted:
		return []string{"<str>Gujuo asked me to free Ungadulu.</str>", "",
			"I should find the shaman cave entrance in the jungle."}
	case stage >= legendsStageMapped:
		return []string{"<str>I mapped the Kharazi Jungle.</str>", "",
			"A jungle forester can give me a bullroarer to contact the tribe."}
	case stage >= legendsStageStarted:
		bits := p81Attr(p, legendsAttrMap)
		mark := func(bit int) string {
			if bits&bit != 0 {
				return "mapped"
			}
			return "not mapped"
		}
		return []string{
			"Radimus Erkle wants me to map the Kharazi Jungle",
			"and bring back a token from the Kharazi tribe.",
			"",
			"Eastern Kharazi Jungle - " + mark(4),
			"Middle Kharazi Jungle - " + mark(2),
			"Western Kharazi Jungle - " + mark(1),
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Radimus Erkle</col>",
		"at the Legends' Guild north of Ardougne.",
		"",
		"I need 107 Quest Points, 50 in ten skills, and the",
		"following quests: Family Crest, Heroes' Quest,",
		"Shilo Village and Underground Pass.",
	}
}

func (q *legendsQuest) startQuest(p *game.Player) {
	if !q.meetsRequirements(p) {
		for _, line := range q.missingText(p) {
			p.SendMessage(line)
		}
		return
	}
	q.setStage(p, legendsStageStarted)
	if !p81Has(p, legendsNotesItem, 1) && !p81Has(p, legendsNotesDoneItem, 1) &&
		p81FreeSlots(p) >= 1 {
		p81Give(p, legendsNotesItem, 1)
	}
}

func (q *legendsQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != legendsStartHook {
		return
	}
	if q.stage(event.Player) == 0 {
		q.startQuest(event.Player)
	}
}

func (q *legendsQuest) claimGuildTraining(p *game.Player, option string) bool {
	stage := q.stage(p)
	if stage < legendsStageReturned || stage >= legendsStageComplete {
		return false
	}
	key := strings.TrimSpace(strings.TrimRight(strings.ToLower(option), "* "))
	entry, ok := legendsTrainingSkills[key]
	if !ok {
		return false
	}
	p.Skills().AddExperiences(entry.skill, 30000)
	p.SendMessage("The training increases your " + entry.label + " experience.")
	claims := p81Attr(p, legendsAttrTraining) + 1
	p.SetAttribute(legendsAttrTraining, claims)
	if stage+5 >= legendsStageComplete || claims >= 4 {
		q.quest.Complete(p, CompleteOptions{})
	} else {
		q.quest.SetStage(p, stage+5)
	}
	return true
}

func legendsNameIs(name string, wants ...string) bool {
	lower := strings.ToLower(name)
	for _, want := range wants {
		if lower == want {
			return true
		}
	}
	return false
}

func (q *legendsQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stage(ctx.Player)
	name := ""
	if ctx.Definition != nil {
		name = ctx.Definition.Name()
	}
	variant := ""
	switch {
	case legendsRadimusIDs[npcID] || legendsNameIs(name, "radimus erkle"):
		switch {
		case stage >= legendsStageComplete:
			variant = "finishing-up-talking-to-radimus-inside-the-guild"
		case stage >= legendsStageGilded && stage < legendsStageReturned:
			if p81Has(p, legendsGildedTotemItem, 1) {
				p81Delete(p, legendsGildedTotemItem, 1)
			}
			q.setStage(p, legendsStageReturned)
			variant = "finishing-up-returning-to-radimus-erkle"
		case stage == 0:
			variant = "starting-off-talking-to-radimus-erkle"
		default:
			variant = "starting-off-talking-to-radimus-again"
		}
	case legendsNameIs(name, "legends guard", "guard") && stage >= legendsStageStarted:
		if stage >= legendsStageComplete {
			variant = "standard-dialogue-after-legends-quest"
		} else {
			variant = "starting-off-talking-to-a-guard-or-entering-exiting-the-guild-after-starting-the-quest"
		}
	case legendsNameIs(name, "jungle forester"):
		if stage >= legendsStageMapped && stage < legendsStageBullroarer {
			if !p81Has(p, legendsBullroarerItem, 1) && p81FreeSlots(p) >= 1 {
				p81Give(p, legendsBullroarerItem, 1)
			}
			q.setStage(p, legendsStageBullroarer)
			variant = "mapping-the-jungle-using-the-completed-notes-on-a-jungle-forester"
		} else {
			variant = "mapping-the-jungle-talking-to-a-jungle-forester"
		}
	case legendsNameIs(name, "gujuo"):
		switch {
		case stage >= legendsStageReplaced && stage < legendsStageGilded:
			if !p81Has(p, legendsGildedTotemItem, 1) {
				p81Give(p, legendsGildedTotemItem, 1)
			}
			q.setStage(p, legendsStageGilded)
			variant = "finishing-up-talking-to-gujuo-again"
		case stage >= legendsStageSwung && stage < legendsStageAccepted:
			variant = "contacting-the-kharazi-tribe-swinging-the-bullroarer-inside-the-kharazi-jungle"
		case stage >= legendsStageAccepted && stage < legendsStageUngadulu:
			variant = "contacting-the-kharazi-tribe-talking-to-gujuo-after-agreeing-to-help-find-ungadulu"
		case stage >= legendsStageUngadulu && stage < legendsStageHolyWater:
			q.setStage(p, legendsStageHolyWater)
			if !p81Has(p, legendsSketchItem, 1) && p81FreeSlots(p) >= 1 {
				p81Give(p, legendsSketchItem, 1)
			}
			variant = "metal-of-the-sun-talking-to-gujou-with-a-golden-bowl"
		case stage >= legendsStagePoolDried && stage < legendsStageBravery:
			q.setStage(p, legendsStageBravery)
			variant = "growing-a-yommi-tree-talking-to-gujou-again-after-learning-how-to-make-a-bravery-potion"
		case stage >= legendsStageGerminated && stage < legendsStagePoolDried:
			variant = "growing-a-yommi-tree-talking-to-gujuo-after-germinating-the-seeds"
		default:
			variant = "growing-a-yommi-tree-talking-to-gujuo"
		}
	case legendsUngaduluIDs[npcID] || legendsNameIs(name, "ungadulu"):
		switch {
		case stage >= legendsStageEntrance && stage < legendsStageUngadulu:
			q.setStage(p, legendsStageUngadulu)
			variant = "metal-of-the-sun-talking-to-ungadulu"
		case stage >= legendsStageWaterBeaten && stage < legendsStageSacredWater:
			variant = "the-source-of-the-spring-talking-to-ungadulu-after-reaching-the-source"
		case stage >= legendsStageReplaced:
			variant = "finishing-up-talking-to-ungadulu"
		default:
			variant = "growing-a-yommi-tree-talking-to-ungadulu"
		}
	case legendsNameIs(name, "echned zekin"):
		switch {
		case stage >= legendsStageRecess && stage < legendsStageDagger:
			if !p81Has(p, legendsDarkDaggerItem, 1) {
				p81Give(p, legendsDarkDaggerItem, 1)
			}
			q.setStage(p, legendsStageDagger)
			variant = "the-source-of-the-spring-talking-to-echned-again-after-agreeing-to-kill-viyeldi"
		case p81Has(p, legendsGlowDaggerItem, 1):
			variant = "the-source-of-the-spring-talking-to-echned-with-the-glowing-dagger-dark-path"
		case p81Has(p, legendsHolyForceItem, 1):
			variant = "the-source-of-the-spring-talking-to-echned-with-the-holy-force-spell-light-path"
		default:
			variant = "the-source-of-the-spring"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(legendsPage, variant)
}

func (q *legendsQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "107 quest points"):
		return p81Answer(p81Attr(p, questPointsAttribute) >= 107)
	case strings.Contains(text, "completed the quest") || strings.Contains(text, "quest complete"):
		return p81Answer(q.quest.IsComplete(p))
	case strings.Contains(text, "gilded totem"):
		return p81Answer(p81Has(p, legendsGildedTotemItem, 1))
	case strings.Contains(text, "bullroarer"):
		return p81Answer(p81Has(p, legendsBullroarerItem, 1))
	case strings.Contains(text, "inventory") && strings.Contains(text, "space"):
		return p81Answer(p81FreeSlots(p) >= 1)
	}
	return nil
}

func (q *legendsQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if legendsRadimusIDs[event.NPCID] {
		q.claimGuildTraining(p, event.Option)
		return
	}
	text := strings.ToLower(event.Option)
	if strings.Contains(text, "go find ungadulu") && q.stage(p) >= legendsStageSwung {
		q.setStage(p, legendsStageAccepted)
	}
}

func (q *legendsQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "7BEgA_": // quest complete line
		if q.stage(p) >= legendsStageReturned && !q.quest.IsComplete(p) {
			q.claimGuildTraining(p, "attack")
		}
	case "ESPQzk": // Radimus takes totem/map
		p81Delete(p, legendsGildedTotemItem, 1)
		q.setStage(p, legendsStageReturned)
	case "PkIGcg": // Gujuo draws sketch
		if !p81Has(p, legendsSketchItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, legendsSketchItem, 1)
		}
	case "fV9en4": // bowl blessed
		q.blessBowl(p)
	case "RvfARj", "-SsmZ2": // forester bullroarer
		if !p81Has(p, legendsBullroarerItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, legendsBullroarerItem, 1)
		}
		q.setStage(p, legendsStageBullroarer)
	case "ZqAjeH": // Echned gives dark dagger
		if !p81Has(p, legendsDarkDaggerItem, 1) {
			p81Give(p, legendsDarkDaggerItem, 1)
		}
		q.setStage(p, legendsStageDagger)
	case "PrLJcc": // Gujuo offers gilded totem
		if !p81Has(p, legendsGildedTotemItem, 1) {
			p81Give(p, legendsGildedTotemItem, 1)
		}
		q.setStage(p, legendsStageGilded)
	}
}

func (q *legendsQuest) blessBowl(p *game.Player) {
	switch {
	case p81Has(p, legendsGoldBowlItem, 1):
		p81Delete(p, legendsGoldBowlItem, 1)
		p81Give(p, legendsBlessedBowlItem, 1)
	case p81Has(p, legendsBowlWaterItem, 1):
		p81Delete(p, legendsBowlWaterItem, 1)
		p81Give(p, legendsBowlBlessedItem, 1)
	case p81Has(p, legendsBowlPureItem, 1):
		p81Delete(p, legendsBowlPureItem, 1)
		p81Give(p, legendsBowlPureBlessed, 1)
	}
}

func (q *legendsQuest) mapJungle(p *game.Player) {
	if q.stage(p) < legendsStageStarted || q.stage(p) >= legendsStageMapped {
		return
	}
	if !p81Has(p, legendsPapyrusItem, 1) || !p81Has(p, legendsCharcoalItem, 1) {
		p.SendMessage("You need papyrus and charcoal to map the jungle.")
		return
	}
	loc := p.Location()
	if loc.X < 2720 || loc.X > 2980 || loc.Y < 2880 || loc.Y > 2960 {
		p.SendMessage("You need to be in the Kharazi Jungle to map it.")
		return
	}
	bit, name := 1, "Western"
	if loc.X >= 2880 {
		bit, name = 4, "Eastern"
	} else if loc.X >= 2810 {
		bit, name = 2, "Middle"
	}
	p81Delete(p, legendsPapyrusItem, 1)
	bits := p81Attr(p, legendsAttrMap) | bit
	p.SetAttribute(legendsAttrMap, bits)
	p.SendMessage("You map the " + name + " Kharazi Jungle.")
	if bits&7 == 7 {
		p81Delete(p, legendsNotesItem, 1)
		if !p81Has(p, legendsNotesDoneItem, 1) {
			p81Give(p, legendsNotesDoneItem, 1)
		}
		q.setStage(p, legendsStageMapped)
	}
}

func (q *legendsQuest) useBullroarer(p *game.Player) {
	if q.stage(p) < legendsStageBullroarer {
		return
	}
	loc := p.Location()
	if loc.X < 2720 || loc.X > 2980 || loc.Y < 2880 || loc.Y > 2960 {
		p.SendMessage("You swing the bullroarer, but nothing happens here.")
		return
	}
	q.setStage(p, legendsStageSwung)
	q.play(p, 0, "contacting-the-kharazi-tribe-swinging-the-bullroarer-inside-the-kharazi-jungle")
}

func (q *legendsQuest) spawnTracked(p *game.Player, key string, npcID int, tile game.Location) {
	if q.tracked[p] == nil {
		q.tracked[p] = map[string]*game.NPC{}
	}
	if q.tracked[p][key] != nil {
		return
	}
	if npc := p81SpawnOwner(q.api, npcID, tile, p); npc != nil {
		q.tracked[p][key] = npc
	}
}

func (q *legendsQuest) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ItemID {
	case legendsNotesItem:
		q.mapJungle(p)
		event.Handled = true
	case legendsBullroarerItem:
		q.useBullroarer(p)
		event.Handled = true
	case legendsBindingBookItem:
		if q.stage(p) >= legendsStageFilledBowl && q.stage(p) < legendsStageSummoned {
			q.setStage(p, legendsStageSummoned)
			q.spawnTracked(p, "nezikchened", legendsNezikchenedNPC, p.Location())
			event.Handled = true
		}
	case legendsBraveryItem:
		p81Delete(p, legendsBraveryItem, 1)
		p81SetFlag(p, legendsAttrBravery, true)
		p.SendMessage("You drink the bravery potion.")
		event.Handled = true
	case legendsHolyWaterItem:
		// Used on possessed Ungadulu via item-on-NPC; a
		// plain click explains itself.
		p.SendMessage("You should use the holy water on Ungadulu.")
		event.Handled = true
	}
}

func (q *legendsQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[legendsGoldBarItem] && pair[legendsHammerItem]:
		if q.stage(p) < legendsStageHolyWater {
			return
		}
		p81Delete(p, legendsGoldBarItem, 1)
		p81Give(p, legendsGoldBowlItem, 1)
		p.Skills().AddExperiences(game.SkillSmithing, 100)
		p.SendMessage("You smith a golden bowl.")
		event.Handled = true
	case pair[legendsSnakeWeedItem] && pair[legendsVialItem]:
		p81Delete(p, legendsSnakeWeedItem, 1)
		p81Delete(p, legendsVialItem, 1)
		p81Give(p, legendsSnakeMixItem, 1)
		event.Handled = true
	case pair[legendsArdrigalItem] && pair[legendsVialItem]:
		p81Delete(p, legendsArdrigalItem, 1)
		p81Delete(p, legendsVialItem, 1)
		p81Give(p, legendsArdrigMixItem, 1)
		event.Handled = true
	case pair[legendsSnakeMixItem] && pair[legendsArdrigMixItem]:
		p81Delete(p, legendsSnakeMixItem, 1)
		p81Delete(p, legendsArdrigMixItem, 1)
		p81Give(p, legendsBraveryItem, 1)
		p.Skills().AddExperiences(game.SkillHerblore, 120)
		p.SendMessage("You make a bravery potion.")
		event.Handled = true
	case pair[legendsKnifeItem] && pair[legendsReedItem]:
		p81Delete(p, legendsReedItem, 1)
		p81Give(p, legendsReedSoggyItem, 1)
		event.Handled = true
	}
}

func (q *legendsQuest) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	name := strings.ToLower(event.DefinitionName)
	switch {
	case legendsRadimusIDs[event.NpcID] && event.ItemID == legendsGildedTotemItem:
		p81Delete(p, legendsGildedTotemItem, 1)
		q.setStage(p, legendsStageReturned)
		q.play(p, legendsRadimusNPC, "finishing-up-returning-to-radimus-erkle")
		event.Handled = true
	case name == "jungle forester" && event.ItemID == legendsNotesDoneItem:
		if !p81Has(p, legendsBullroarerItem, 1) {
			p81Give(p, legendsBullroarerItem, 1)
		}
		q.setStage(p, legendsStageBullroarer)
		event.Handled = true
	case legendsUngaduluIDs[event.NpcID] && event.ItemID == legendsHolyWaterItem:
		p81Delete(p, legendsHolyWaterItem, 1)
		if q.stage(p) >= legendsStageSummoned && q.stage(p) < legendsStageFireBeaten {
			q.spawnTracked(p, "nezikchened", legendsNezikchenedNPC, p.Location())
		}
		event.Handled = true
	case legendsUngaduluIDs[event.NpcID] && event.ItemID == legendsBindingBookItem:
		if q.stage(p) >= legendsStageFilledBowl {
			q.setStage(p, legendsStageSummoned)
			q.spawnTracked(p, "nezikchened", legendsNezikchenedNPC, p.Location())
		}
		event.Handled = true
	case name == "viyeldi" && event.ItemID == legendsDarkDaggerItem:
		p81Delete(p, legendsDarkDaggerItem, 1)
		p81Give(p, legendsGlowDaggerItem, 1)
		p81SetFlag(p, legendsAttrViyeldi, true)
		event.Handled = true
	case name == "echned zekin" && event.ItemID == legendsGlowDaggerItem:
		p81Delete(p, legendsGlowDaggerItem, 1)
		q.setStage(p, legendsStageWaterBeaten)
		event.Handled = true
	case name == "echned zekin" && event.ItemID == legendsHolyForceItem:
		p81Delete(p, legendsHolyForceItem, 1)
		q.setStage(p, legendsStageWaterBeaten)
		event.Handled = true
	case name == "gujuo" && (event.ItemID == legendsBowlWaterItem ||
		event.ItemID == legendsBowlPureItem || event.ItemID == legendsBowlBlessedItem ||
		event.ItemID == legendsBowlPureBlessed):
		q.setStage(p, legendsStageHolyWater)
		event.Handled = true
	}
}

func (q *legendsQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == 2942: // sacred pool
		switch event.ItemID {
		case legendsBlessedBowlItem:
			p81Delete(p, legendsBlessedBowlItem, 1)
			p81Give(p, legendsBowlPureBlessed, 1)
			q.setStage(p, legendsStageFilledBowl)
			event.Handled = true
		case legendsGoldBowlItem:
			p81Delete(p, legendsGoldBowlItem, 1)
			p81Give(p, legendsBowlPureItem, 1)
			q.setStage(p, legendsStageFilledBowl)
			event.Handled = true
		case legendsEnchantedVial:
			p81Delete(p, legendsEnchantedVial, 1)
			p81Give(p, legendsHolyWaterItem, 1)
			event.Handled = true
		case legendsSeedsItem:
			p81Delete(p, legendsSeedsItem, 1)
			p81Give(p, legendsSeedsGermItem, 1)
			q.setStage(p, legendsStageGerminated)
			event.Handled = true
		}
	case event.ObjectID == 2927: // marked wall: S.M.E.L.L. runes
		count := p81Attr(p, legendsAttrRunes)
		if count < len(legendsRuneOrder) && event.ItemID == legendsRuneOrder[count] &&
			p81Has(p, event.ItemID, 1) {
			p81Delete(p, event.ItemID, 1)
			count++
			p.SetAttribute(legendsAttrRunes, count)
			if count >= len(legendsRuneOrder) {
				if !p81Has(p, legendsBindingBookItem, 1) {
					p81Give(p, legendsBindingBookItem, 1)
				}
				p.SendMessage("The wall opens and you find the Book of Binding.")
			} else {
				p.SendMessage("The rune fits into the wall.")
			}
		} else {
			p.SendMessage("That rune does not fit here.")
		}
		event.Handled = true
	case event.ObjectID == 2966: // legends furnace: fuse crystal
		if p81Has(p, legendsChunkItem, 1) && p81Has(p, legendsHunkItem, 1) &&
			p81Has(p, legendsLumpItem, 1) {
			p81Delete(p, legendsChunkItem, 1)
			p81Delete(p, legendsHunkItem, 1)
			p81Delete(p, legendsLumpItem, 1)
			p81Give(p, legendsHeartItem, 1)
			q.setStage(p, legendsStageCrystal)
			p.SendMessage("The crystal pieces fuse into a heart crystal.")
		} else {
			p.SendMessage("You need all three crystal pieces.")
		}
		event.Handled = true
	case event.ObjectID == 2969: // recess
		if event.ItemID == legendsHeartItem || event.ItemID == legendsHeartGlowItem {
			p81Delete(p, event.ItemID, 1)
			q.setStage(p, legendsStageRecess)
			p.SendMessage("You place the heart crystal in the recess.")
			event.Handled = true
		}
	case event.ObjectID == 2934: // winch without rope
		if event.ItemID == legendsRopeItem {
			p81Delete(p, legendsRopeItem, 1)
			p81SetFlag(p, legendsAttrRope, true)
			p.SendMessage("You tie the rope to the winch.")
			event.Handled = true
		}
	case event.ObjectID == 2956 || event.ObjectID == 2957: // fertile soil
		if event.ItemID == legendsSeedsGermItem {
			p81Delete(p, legendsSeedsGermItem, 1)
			p.SendMessage("You plant the germinated Yommi seeds.")
			event.Handled = true
		} else if event.ItemID == legendsBowlPureBlessed || event.ItemID == legendsBowlPureItem {
			p.SendMessage("You water the Yommi tree.")
			event.Handled = true
		}
	}
}

func (q *legendsQuest) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case 2900, 2901, 2902: // entrance rocks
		if q.stage(p) >= legendsStageAccepted {
			q.setStage(p, legendsStageEntrance)
			p81Move(p, legendsCaveEntrance)
			event.Handled = true
		}
	case 2903, 2904: // cave exits
		p81Move(p, legendsCaveExit)
		event.Handled = true
	case 2908, 2909: // fire walls
		if q.stage(p) >= legendsStageSummoned {
			q.spawnTracked(p, "nezikchened", legendsNezikchenedNPC, p.Location())
			event.Handled = true
		}
	case 2912, 2913: // outer gates
		event.Handled = true
	case 2919, 2920, 2921: // mining boulders
		if p.Skills().MaxLevel(game.SkillMining) >= 52 {
			p.SendMessage("You mine through the boulder.")
		} else {
			p.SendMessage("You need 52 Mining to mine this boulder.")
		}
		event.Handled = true
	case 2922, 2923, 2924, 2925: // strength gates
		if p.Skills().MaxLevel(game.SkillStrength) >= 50 {
			p.SendMessage("You force the gate open.")
		} else {
			p.SendMessage("You need 50 Strength to force this gate.")
		}
		event.Handled = true
	case 2930, 2931: // magic gates (any orb, upstream gap)
		if p81Has(p, legendsOrbItem, 1) {
			p.SendMessage("The orb's magic opens the gate.")
		} else {
			p.SendMessage("You need an orb to pass this gate.")
		}
		event.Handled = true
	case 2905, 2906, 2907, 2910, 2911: // search furniture
		if !p81Has(p, legendsTomeItem, 1) && q.stage(p) >= legendsStageUngadulu {
			p81Give(p, legendsTomeItem, 1)
			p.SendMessage("You find the shaman's tome.")
		} else {
			p.SendMessage("You search but find nothing.")
		}
		event.Handled = true
	case 2918, 53242: // crevices
		p81Move(p, legendsCaveEntrance)
		event.Handled = true
	case 2944: // reeds
		if p81FreeSlots(p) >= 1 {
			p81Give(p, legendsReedItem, 1)
			p.SendMessage("You cut a hollow reed.")
		}
		event.Handled = true
	case 2945, 2946: // yommi baby/sapling: water
		p.SendMessage("The Yommi tree grows.")
		event.Handled = true
	case 2948: // adult yommi: chop
		p.SendMessage("You chop down the Yommi tree.")
		event.Handled = true
	case 2950, 2952: // felled/trimmed: carve totem
		if !p81Has(p, legendsTotemItem, 1) {
			p81Give(p, legendsTotemItem, 1)
		}
		q.setStage(p, legendsStageTotem)
		p.SendMessage("You carve a Yommi totem.")
		event.Handled = true
	case 2936, 2938: // corrupt totems: replace
		if p81Has(p, legendsTotemItem, 1) && q.stage(p) >= legendsStageFinalBeaten {
			p81Delete(p, legendsTotemItem, 1)
			q.setStage(p, legendsStageReplaced)
			p.SendMessage("You replace the corrupt totem with the Yommi totem.")
		} else if p81Has(p, legendsTotemItem, 1) && q.stage(p) >= legendsStageTotem {
			q.setStage(p, legendsStageFinalSpawn)
			q.spawnTracked(p, "nezikchened", legendsNezikchenedNPC, p.Location())
			p.SendMessage("Nezikchened appears!")
		}
		event.Handled = true
	case 2935: // winch with rope: climb down
		if p81Flag(p, legendsAttrBravery) || q.stage(p) >= legendsStageLower {
			q.setStage(p, legendsStageLower)
			p81Move(p, legendsLowerCaves)
		} else {
			p.SendMessage("You are too scared to climb down. A bravery potion might help.")
		}
		event.Handled = true
	case 2971: // shimmering field / barrier
		if q.stage(p) >= legendsStageRecess {
			q.setStage(p, legendsStageBoulder)
			event.Handled = true
		}
	case 2391, 2392: // guild grounds gate
		if q.quest.IsComplete(p) || q.meetsQuestRequirements(p) {
			p.SendMessage("The guards salute you as you walk past.")
		} else {
			p.SendMessage("You need 107 quest points and to have completed Family Crest, Heroes' Quest, Shilo Village, Underground Pass and Waterfall Quest to enter.")
		}
		event.Handled = true
	}
}

func (q *legendsQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if event.NpcID == legendsNezikchenedNPC {
		delete(q.tracked[p], "nezikchened")
		switch {
		case q.stage(p) >= legendsStageFinalSpawn && q.stage(p) < legendsStageFinalBeaten:
			q.setStage(p, legendsStageFinalBeaten)
		case q.stage(p) >= legendsStageDagger && q.stage(p) < legendsStageWaterBeaten:
			q.setStage(p, legendsStageWaterBeaten)
			q.setStage(p, legendsStageSacredWater)
		case q.stage(p) >= legendsStageSummoned && q.stage(p) < legendsStageFireBeaten:
			q.setStage(p, legendsStageFireBeaten)
			if !p81Has(p, legendsSeedsItem, 1) {
				p81Give(p, legendsSeedsItem, 1)
			}
		}
		return
	}
	if event.NpcID == legendsViyeldiNPC {
		p81SetFlag(p, legendsAttrViyeldi, true)
		if !p81Has(p, legendsHolyForceItem, 1) {
			p81Give(p, legendsHolyForceItem, 1)
		}
		return
	}
	// Heroes grant their crystal piece on death; matched
	// by the tracked spawn name when available.
	if event.NPC != nil {
		if item, ok := legendsHeroCrystals[strings.ToLower(q.rt.npcDefinitionName(event.NpcID, p))]; ok {
			if !p81Has(p, item, 1) {
				p81Give(p, item, 1)
			}
			p.SetAttribute(legendsAttrCrystals, p81Attr(p, legendsAttrCrystals)|1)
		}
	}
}

func registerLegendsQuest(rt *runtime, api *plugins.Api) *legendsQuest {
	q := &legendsQuest{rt: rt, api: api, tracked: map[*game.Player]map[string]*game.NPC{}}
	for _, attr := range []string{
		legendsAttrMap, legendsAttrBowlUses, legendsAttrRunes, legendsAttrRope,
		legendsAttrBravery, legendsAttrViyeldi, legendsAttrCrystals,
		legendsAttrSoaked, legendsAttrTraining,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "legends_quest", Name: legendsPage,
		VarpID: legendsVarp, HasVarp: true,
		VarpValue: func(stage int, _ *game.Player) int {
			if stage >= legendsStageComplete {
				return 75
			}
			return stage
		},
		StartedValue:    intPtr(legendsStageStarted),
		CompletionValue: intPtr(legendsStageComplete),
		QuestPoints:     4,
		OtherRewards: []string{
			"Access to the Legends' Guild",
			"30,000 XP in four skills of your choice",
		},
		BuildJournal: q.buildJournal,
		OnReward:     func(_ *game.Player, _ *Quest, _ CompleteOptions) {},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnItemAction(q.handleItemAction)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(q.handleObject)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			for _, npc := range q.tracked[event.Player] {
				q.api.RemoveNpc(npc)
			}
			delete(q.tracked, event.Player)
		}
	})
	return q
}
