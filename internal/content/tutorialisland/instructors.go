package tutorialisland

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Instructors unit: transcript variant picking, prose-condition
// answers and hand-outs (with the Ironman tutor).

const (
	itemSmallFishingNet = 303
	itemBronzeAxe       = 1351
	itemTinderbox       = 590
	itemPotOfFlour      = 1933
	itemPotOfFlour3     = 2516
	itemBucketOfWater   = 1929
	itemBronzePickaxe   = 1265
	itemHammer          = 2347
	itemBronzeShort     = 1277
	itemWoodenShield    = 1171
	itemShortbow        = 841
	itemBronzeArrow     = 882
	itemAirRune         = 556
	itemMindRune        = 558
	itemLogs3           = 2511
	itemRawShrimps3     = 2514
	itemBreadDough      = 2307
	itemTinOre          = 438
	itemCopperOre       = 436
	itemBronzeBar       = 2349
	itemBronzeDagger    = 1205
	itemShrimps         = 315
	itemBucket          = 1925
	itemPot             = 1931
	itemBread           = 2309
	itemWaterRune       = 555
	itemEarthRune       = 557
	itemBodyRune        = 559
)

// ironmanQuery is the "ironman:mode" query; unanswered (Ironman
// unported) reads as mode "none", the upstream no-plugin answer.
type ironmanQuery struct {
	Player *game.Player
	Mode   string
	Label  string
}

func (s *state) ironman(p *game.Player) *ironmanQuery {
	q := &ironmanQuery{Player: p, Mode: "none"}
	s.emit("ironman:mode", q)
	return q
}

func (s *state) tabFallback(p *game.Player, to int) {
	if !tabsClickable(p) {
		s.setProgress(p, to)
	}
}

func (s *state) variantFor(p *game.Player, npcID int) string {
	if !s.isActive(p) {
		return ""
	}
	current := s.progress(p)

	switch {
	case inIDs(idsGielinor, npcID):
		if current <= stepGielinorTalk {
			s.setProgress(p, stepOpenSettings)
			return "gielinor-guide"
		}
		if current <= stepSettingsOpened {
			if current == stepSettingsOpened || !tabsClickable(p) {
				s.setProgress(p, stepGielinorDoor)
				return "gielinor-guide-after-opening-settings-menu"
			}
			return "gielinor-guide-talking-to-the-gielinor-guide-again"
		}
		return "gielinor-guide-talking-to-the-gielinor-guide-again"

	case inIDs(idsSurvival, npcID):
		switch {
		case current <= stepSurvivalTalk:
			return "survival-expert-talking-to-the-survival-expert"
		case current <= stepFish:
			if current == stepOpenInventory {
				s.tabFallback(p, stepFish)
			}
			return "survival-expert-before-fishing"
		case current == stepOpenSkills:
			s.tabFallback(p, stepSkillsOpened)
			return "survival-expert-before-opening-skills-menu"
		case current == stepSkillsOpened:
			return "survival-expert-after-fishing"
		case current == stepChopTree:
			return "survival-expert-before-cutting-a-tree"
		case current == stepLightFire:
			return "survival-expert-before-lighting-a-fire"
		case current == stepCookShrimp:
			return "survival-expert-before-cooking-the-shrimp"
		default:
			return "survival-expert-speaking-to-the-survival-expert-again"
		}

	case inIDs(idsChef, npcID):
		if current <= stepChefTalk {
			s.setProgress(p, stepMakeDough)
			return "master-chef-talking-to-the-master-chef"
		}
		if current == stepMakeDough {
			return "master-chef-talking-to-the-master-chef-before-cooking-the-dough"
		}
		return "master-chef-talking-to-the-master-chef-again"

	case inIDs(idsQuest, npcID):
		if current <= stepQuestTalk {
			s.setProgress(p, stepOpenQuests)
			return "quest-guide-talking-to-the-quest-guide"
		}
		if current == stepQuestsOpened || (current == stepOpenQuests && !tabsClickable(p)) {
			s.setProgress(p, stepQuestLadder)
			return "quest-guide-talking-to-the-quest-guide-after-viewing-the-quest-journal"
		}
		return "quest-guide-talking-to-the-quest-guide-again"

	case inIDs(idsMining, npcID):
		switch {
		case current <= stepMiningTalk:
			return "mining-instructor-talking-to-the-mining-instructor"
		case current <= stepMineCopper:
			return "mining-instructor-before-obtaining-both-ores"
		case current == stepSmelt:
			return "mining-instructor-after-obtaining-both-ores"
		case current == stepBarSmelted:
			return "mining-instructor-talking-to-the-mining-instructor-after-smelting-a-bronze-bar"
		case current <= stepSmithDagger:
			return "mining-instructor-before-making-the-dagger"
		default:
			return "mining-instructor-talking-to-the-mining-instructor-again"
		}

	case inIDs(idsCombat, npcID):
		switch {
		case current <= stepCombatTalk:
			s.setProgress(p, stepOpenEquipment)
			return "combat-instructor-talking-to-the-combat-instructor"
		case current <= stepEquipDagger:
			if current == stepOpenEquipment {
				s.tabFallback(p, stepOpenEquipmentStat)
			}
			return "combat-instructor-talking-to-the-combat-instructor-before-equipping-a-weapon"
		case current <= stepEquipSwordShield:
			return "combat-instructor-talking-to-the-combat-instructor-after-equipping-a-bronze-dagger"
		case current == stepOpenCombat:
			s.tabFallback(p, stepEnterRatPen)
			return "combat-instructor-talking-to-the-combat-instructor-before-opening-the-combat-interface"
		case current <= stepFightingRat:
			return "combat-instructor-talking-to-the-combat-instructor-before-killing-a-giant-rat"
		case current == stepRatKilled || (current == stepRangeRat && !hasItem(p, itemShortbow)):
			return "combat-instructor-talking-to-the-combat-instructor-after-killing-the-first-giant-rat"
		case current <= stepRangingRat:
			return "combat-instructor-talking-to-the-combat-instructor-before-killing-the-second-giant-rat"
		default:
			return "combat-instructor-talking-to-the-combat-instructor-again"
		}

	case inIDs(idsAccount, npcID):
		if current <= stepAccountTalk {
			s.setProgress(p, stepOpenAccount)
			return "banking-tutorial-talking-to-the-account-guide"
		}
		if current == stepAccountOpened || (current == stepOpenAccount && !tabsClickable(p)) {
			s.setProgress(p, stepAccountDoor)
			return "banking-tutorial-talking-to-the-account-guide-after-opening-the-account-management-menu"
		}
		if current == stepOpenAccount {
			return "banking-tutorial-talking-to-the-account-guide"
		}
		return "banking-tutorial-talking-to-the-account-guide-again"

	case inIDs(idsPrayer, npcID):
		if current <= stepPrayerTalk {
			s.setProgress(p, stepOpenPrayer)
			return "prayer-tutorial-talking-to-brother-brace"
		}
		if current == stepPrayerOpened || (current == stepOpenPrayer && !tabsClickable(p)) {
			s.setProgress(p, stepPrayerDoor)
			return "prayer-tutorial-talking-to-brother-brace-after-opening-the-prayer-menu"
		}
		if current == stepOpenPrayer {
			return "prayer-tutorial-talking-to-brother-brace"
		}
		return "prayer-tutorial-talking-to-brother-brace-again"

	case inIDs(idsMagic, npcID):
		switch {
		case current <= stepMagicTalk:
			s.setProgress(p, stepOpenMagic)
			return "magic-instructor-talking-to-the-magic-instructor"
		case current == stepMagicOpened || (current == stepOpenMagic && !tabsClickable(p)):
			return "magic-instructor-talking-to-the-magic-instructor-after-opening-the-magic-interface"
		case current == stepOpenMagic:
			return "magic-instructor-talking-to-the-magic-instructor"
		case current < stepLeaveTalk:
			return "magic-instructor-talking-to-the-magic-instructor-before-casting-air-strike"
		default:
			return "after-casting-wind-strike"
		}

	case inIDs(idsIronman, npcID):
		return "ironman-tutor-speaking-to-the-ironman-tutor"
	}
	return ""
}

type stepTool struct {
	id   int
	name string
}

type stepToolsEntry struct {
	instructor string
	npcs       []int
	from, to   int
	tools      []stepTool
}

func stepTools() []stepToolsEntry {
	return []stepToolsEntry{
		{instructor: "survival expert", npcs: idsSurvival, from: stepOpenInventory, to: stepFish,
			tools: []stepTool{{itemSmallFishingNet, "a small fishing net"}}},
		{instructor: "survival expert", npcs: idsSurvival, from: stepChopTree, to: stepCookShrimp,
			tools: []stepTool{{itemBronzeAxe, "a bronze axe"}, {itemTinderbox, "a tinderbox"}}},
		{instructor: "mining instructor", npcs: idsMining, from: stepMineTin, to: stepMineCopper,
			tools: []stepTool{{itemBronzePickaxe, "a bronze pickaxe"}}},
	}
}

// replaceStepTools gives back the current step's missing tools.
func (s *state) replaceStepTools(p *game.Player, npcID int) {
	if !s.isActive(p) {
		return
	}
	current := s.progress(p)
	for _, entry := range stepTools() {
		if !inIDs(entry.npcs, npcID) || current < entry.from || current > entry.to {
			continue
		}
		var given []string
		for _, tool := range entry.tools {
			if hasItem(p, tool.id) || p.Inventory().GetFreeSlots() <= 0 {
				continue
			}
			p.Inventory().Adds(tool.id, 1)
			given = append(given, tool.name)
		}
		if len(given) > 0 {
			p.SendMessage("The " + entry.instructor + " gives you " + strings.Join(given, " and ") + ".")
		}
		return
	}
}

func addArrows(p *game.Player, target int) {
	if amount := target - p.Inventory().GetAmount(itemBronzeArrow); amount > 0 {
		p.Inventory().Adds(itemBronzeArrow, amount)
	}
}

// grantNamed runs a transcript hand-out by its wording.
func (s *state) grantNamed(p *game.Player, text string) []int {
	value := strings.ToLower(text)
	inv := p.Inventory()
	given := func(ids ...int) []int {
		for _, id := range ids {
			inv.Adds(id, 1)
		}
		return ids
	}
	switch {
	case strings.Contains(value, "small fishing net"):
		s.advanceFrom(p, stepSurvivalTalk, stepOpenInventory)
		if hasItem(p, itemSmallFishingNet) {
			return nil
		}
		return given(itemSmallFishingNet)
	case strings.Contains(value, "bronze axe and a tinderbox"):
		ids := given(itemBronzeAxe, itemTinderbox)
		s.advanceFrom(p, stepSkillsOpened, stepChopTree)
		return ids
	case strings.Contains(value, "pot of flour") || strings.Contains(value, "bucket of water"):
		var ids []int
		if strings.Contains(value, "pot of flour") {
			ids = append(ids, given(itemPotOfFlour3)...)
		}
		if strings.Contains(value, "bucket of water") {
			ids = append(ids, given(itemBucketOfWater)...)
		}
		s.render(p, s.progress(p))
		return ids
	case strings.Contains(value, "bronze pickaxe"):
		ids := given(itemBronzePickaxe)
		s.advanceFrom(p, stepMiningTalk, stepMineTin)
		return ids
	case strings.Contains(value, "hammer"):
		var ids []int
		if inv.GetAmount(itemHammer) <= 0 {
			ids = given(itemHammer)
		}
		s.advanceFrom(p, stepBarSmelted, stepUseAnvil)
		return ids
	case strings.Contains(value, "bronze sword and a wooden shield"):
		ids := given(itemBronzeShort, itemWoodenShield)
		s.advanceFrom(p, stepDaggerEquipped, stepEquipSwordShield)
		return ids
	case strings.Contains(value, "wooden shield"):
		return given(itemWoodenShield)
	case strings.Contains(value, "bronze sword"):
		return given(itemBronzeShort)
	case strings.Contains(value, "shortbow") || strings.Contains(value, "arrows"):
		var ids []int
		if strings.Contains(value, "shortbow") && inv.GetAmount(itemShortbow) <= 0 {
			ids = append(ids, given(itemShortbow)...)
		}
		if strings.Contains(value, "arrows") {
			addArrows(p, 50)
			ids = append(ids, itemBronzeArrow)
		}
		if !s.advanceFrom(p, stepRatKilled, stepRangeRat) {
			s.render(p, s.progress(p))
		}
		return ids
	case strings.Contains(value, "air and mind runes") || strings.Contains(value, "air runes and mind runes"):
		for _, runeID := range []int{itemAirRune, itemMindRune} {
			if missing := tutorialRunesTopUp - inv.GetAmount(runeID); missing > 0 {
				inv.Adds(runeID, missing)
			}
		}
		if s.progress(p) == stepOpenMagic || s.progress(p) == stepMagicOpened {
			s.setProgress(p, stepCastWindStrike)
		}
		return []int{itemAirRune, itemMindRune}
	}
	return nil
}

// boxItems is the item box for a "gives you" line.
func boxItems(text string) []int {
	value := strings.ToLower(text)
	pairs := []struct {
		words string
		items []int
	}{
		{"bronze axe", []int{itemBronzeAxe, itemTinderbox}},
		{"flour and some water", []int{itemPotOfFlour3, itemBucketOfWater}},
		{"some water", []int{itemBucketOfWater}},
		{"some flour", []int{itemPotOfFlour3}},
		{"bronze pickaxe", []int{itemBronzePickaxe}},
		{"hammer", []int{itemHammer}},
		{"bronze sword and a wooden shield", []int{itemBronzeShort, itemWoodenShield}},
		{"bronze sword", []int{itemBronzeShort}},
		{"wooden shield", []int{itemWoodenShield}},
		{"shortbow and some bronze arrows", []int{itemShortbow, itemBronzeArrow}},
		{"shortbow", []int{itemShortbow}},
		{"bronze arrows", []int{itemBronzeArrow}},
		{"air runes and mind runes", []int{itemAirRune, itemMindRune}},
	}
	for _, pair := range pairs {
		if strings.Contains(value, pair.words) {
			return pair.items
		}
	}
	return nil
}

var stepTitles = func() []string {
	seen := map[string]bool{}
	var titles []string
	for i := range steps {
		if len(steps[i].text) > 0 && !seen[steps[i].text[0]] {
			seen[steps[i].text[0]] = true
			titles = append(titles, steps[i].text[0])
		}
	}
	return titles
}()

// isStepText: transcript messages that are really the step text.
func isStepText(text string) bool {
	for _, title := range stepTitles {
		if strings.HasPrefix(text, title) && len(text) > len(title) {
			c := text[len(title)]
			if c >= 'A' && c <= 'Z' {
				return true
			}
		}
	}
	return strings.HasPrefix(text, "Please wait") || strings.HasPrefix(text, "Your character is now")
}

var messageHandOuts = []string{"bronze axe and a tinderbox", "air runes and mind runes"}

// ironmanSetupRequest is the "ironman:open-setup" payload.
type ironmanSetupRequest struct {
	Player   *game.Player
	Upgrades bool
	Handled  bool
	OnClosed func()
}

func (s *state) onDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || !tutorialNPCs[event.NPCID] || !s.isActive(event.Player) {
		return
	}
	p := event.Player
	if event.Action == "receive" && event.Kind == "" {
		text := event.Text
		if text == "" {
			text = event.Step.Text
		}
		s.grantNamed(p, text)
		return
	}
	if event.Action == "open_interface" && event.Target == "Ironman" && event.Kind == "" {
		event.Handled = true
		event.End = true
		s.later(1, func() {
			s.emit("ironman:open-setup", &ironmanSetupRequest{Player: p, Upgrades: true})
		})
		return
	}
	if event.Kind != "message" || event.Step.Text == "" {
		return
	}
	text := event.Step.Text
	if isStepText(text) {
		event.Handled = true
		return
	}
	if !strings.Contains(text, " gives you ") {
		return
	}
	for _, words := range messageHandOuts {
		if strings.Contains(strings.ToLower(text), words) {
			s.grantNamed(p, text)
		}
	}
	if items := boxItems(text); items != nil {
		event.Box = &game.NpcDialogueBox{Items: items}
	} else {
		event.Handled = true
	}
}

func (s *state) onDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || !inIDs(idsIronman, event.NPCID) || !strings.Contains(event.Text, "[Ironman type]") {
		return
	}
	label := s.ironman(event.Player).Label
	if label == "" {
		label = "Ironman"
	}
	event.Text = strings.Replace(event.Text, "[Ironman type]", label, 1)
}

func freeSpace(p *game.Player) int { return p.Inventory().GetFreeSlots() }

func (s *state) answerCondition(p *game.Player, npcID int, text string) *bool {
	if !tutorialNPCs[npcID] || !s.isActive(p) {
		return nil
	}
	value := strings.ToLower(text)
	inv := p.Inventory()
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "playing on desktop"):
		return answer(true)
	case strings.Contains(value, "playing on mobile") || strings.Contains(value, "plying on mobile"):
		return answer(false)
	case strings.Contains(value, "successfully cooked") || strings.Contains(value, "successfully cooks") || strings.Contains(value, "player is successful"):
		return answer(true)
	case strings.Contains(value, "shrimp burned") || strings.Contains(value, "burns the bread"):
		return answer(false)
	}
	flour := inv.GetAmount(itemPotOfFlour3) > 0 || inv.GetAmount(itemPotOfFlour) > 0
	water := inv.GetAmount(itemBucketOfWater) > 0
	switch {
	case strings.Contains(value, "neither flour nor water"):
		return answer(!flour && !water)
	case strings.Contains(value, "only has flour"):
		return answer(flour && !water)
	case strings.Contains(value, "only has water"):
		return answer(!flour && water)
	case strings.Contains(value, "does not have enough inventory space"):
		return answer(freeSpace(p) <= 0)
	case strings.Contains(value, "not have a hammer and has inventory space"):
		return answer(!hasItem(p, itemHammer) && freeSpace(p) > 0)
	case strings.Contains(value, "not have a hammer and has no inventory space"):
		return answer(!hasItem(p, itemHammer) && freeSpace(p) <= 0)
	case strings.Contains(value, "no free inventory spaces"):
		return answer(freeSpace(p) <= 0)
	case strings.Contains(value, "does not have two free inventory spaces"):
		return answer(freeSpace(p) == 0)
	case strings.Contains(value, "exactly one free inventory space"):
		return answer(freeSpace(p) == 1)
	}
	sword := hasItem(p, itemBronzeShort)
	shield := hasItem(p, itemWoodenShield)
	switch {
	case strings.Contains(value, "missing a sword or shield"):
		return answer(!sword || !shield)
	case strings.Contains(value, "one free inventory space and does not have a sword or shield"):
		return answer(freeSpace(p) == 1 && !sword && !shield)
	case strings.Contains(value, "one free inventory space and has a sword but not a shield"):
		return answer(freeSpace(p) == 1 && sword && !shield)
	case strings.Contains(value, "one free inventory space and has a shield but not a sword"):
		return answer(freeSpace(p) == 1 && shield && !sword)
	case strings.Contains(value, "two free inventory space and does not have a sword or shield"):
		return answer(freeSpace(p) >= 2 && !sword && !shield)
	}
	bow := hasItem(p, itemShortbow)
	arrows := inv.GetAmount(itemBronzeArrow) + p.Equipment().GetAmount(itemBronzeArrow)
	switch {
	case strings.Contains(value, "does not have a shortbow and has less than 50 arrows"):
		return answer(!bow && arrows < 50)
	case strings.Contains(value, "has a shortbow but less than 50 arrows"):
		return answer(bow && arrows < 50)
	case strings.Contains(value, "does not have a shortbow but has 50 arrows"):
		return answer(!bow && arrows >= 50)
	case strings.Contains(value, "enough runes"):
		enough := inv.GetAmount(itemAirRune) >= 5 && inv.GetAmount(itemMindRune) >= 5
		if strings.Contains(value, "doesn't have enough runes") {
			return answer(!enough)
		}
		return answer(enough)
	}
	iron := s.ironman(p).Mode != "none"
	experience, _ := p.GetAttribute(experienceAttribute).(string)
	if experience == "" {
		experience = "new"
	}
	switch {
	case strings.Contains(value, "brand new") && strings.Contains(value, "first time here"):
		switch {
		case strings.Contains(value, "has not chosen"):
			return answer(experience == "new" && !iron)
		case strings.Contains(value, "has chosen"):
			return answer(experience == "new" && iron)
		default:
			return answer(experience == "new")
		}
	case strings.Contains(value, "played in the past") || strings.Contains(value, "experienced player"):
		return answer(experience != "new")
	case strings.Contains(value, "regular account"):
		return answer(!iron)
	case strings.Contains(value, "has not chosen to be an ironman"):
		return answer(!iron)
	case strings.Contains(value, "has chosen to be an ironman"):
		return answer(iron)
	case strings.Contains(value, "is an ironman"):
		return answer(iron)
	case strings.Contains(value, "world that does not allow polls"):
		return answer(false)
	case strings.Contains(value, "free world"):
		return answer(!s.membersWorld)
	case strings.Contains(value, "members"):
		return answer(s.membersWorld)
	case strings.Contains(value, "poll booth before talking to the banker"):
		return answer(false)
	}
	return nil
}

func (s *state) onDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || !inIDs(idsMagic, event.NPCID) || !s.isActive(event.Player) {
		return
	}
	if s.progress(event.Player) == stepLeaveTalk && event.Option == "Yes." {
		s.setProgress(event.Player, stepHomeTeleport)
	}
}

func (s *state) registerInstructors(api *plugins.Api) {
	api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
		s.replaceStepTools(ctx.Player, ctx.NpcID)
		return plugins.DialogueVariant(s.variantFor(ctx.Player, ctx.NpcID))
	})
	api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
		return s.answerCondition(event.Player, event.NpcID, event.Text)
	})
	api.OnCustomEvent("npc-dialogue:action", s.onDialogueAction)
	api.OnCustomEvent("npc-dialogue:choice", s.onDialogueChoice)
	api.OnCustomEvent("npc-dialogue:line", s.onDialogueLine)
}
