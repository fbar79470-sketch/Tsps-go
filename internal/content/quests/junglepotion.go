package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Jungle Potion (JunglePotion.Quest.js, 365 lines, members).
// Words come from the "Jungle Potion" transcript page indexed
// for Trufitus (4625); this file selects the variant by stage,
// answers the prose conditions, runs the start hook, converts
// the five clean-herb conditions into hand-ins, searches the
// jungle herb locations and cleans the grimy herbs.
//
// Stages (varp 175): 1-2 snake weed (asked/found), 3-4
// ardrigal, 5-6 sito foil, 7-8 volencia moss, 9-10 rogue's
// purse, 11 all handed in, 12 complete.
//
// Gaps (upstream's own): the Druidic Ritual requirement is
// enforced at the start hook; the "obtained from a monster
// drop" freshness branch always answers false (freshness is
// not tracked); cleaning is supplied here because the
// Herblore plugin does not list these herbs as cleanable.

const (
	junglePotionVarp          = 175
	junglePotionStageStarted  = 1
	junglePotionStageComplete = 12

	trufitusNPCID = 4625

	junglePotionPage         = "Jungle Potion"
	junglePotionStartHook    = "quest:jungle-potion:start"
	junglePotionCompleteStep = "WiofTb"
	junglePotionEnterCaveMsg = "LP0T9g"

	junglePotholeEntranceLoc = 2584 // Rocks
	junglePotholeExitLoc     = 2585 // Hand holds

	jungleHerbCleanLevel = 3
	// 2.5 XP, in tenths (the Herblore cleaning unit).
	jungleHerbCleanXPTenths = 25
)

// jungleHerb is one of the five jungle herbs (HERBS).
type jungleHerb struct {
	name           string
	grimy, clean   int
	locID          int
	requestedStage int
	foundStage     int
	nextStage      int
	searchVariant  string
	talkVariant    string
	handInStepID   string
}

var jungleHerbs = []jungleHerb{
	{"Snake weed", 1525, 1526, 2575, 1, 2, 3,
		"snake-weed-searching-the-marshy-jungle-vine",
		"snake-weed-talking-to-trufitus", "Z2U1Sk"},
	{"Ardrigal", 1527, 1528, 2577, 3, 4, 5,
		"ardrigal-search-palm-tree",
		"ardrigal-talking-to-trufitus", "1TUBY2"},
	{"Sito foil", 1529, 1530, 2579, 5, 6, 7,
		"sito-foil-searching-the-scorched-earth",
		"sito-foil-talking-to-trufitus", "4Qi9K-"},
	{"Volencia moss", 1531, 1532, 2581, 7, 8, 9,
		"volencia-moss-searching-the-rock",
		"volencia-moss-talking-to-trufitus", "l4gnZZ"},
	{"Rogue's purse", 1533, 1534, 2583, 9, 10, 11,
		"rogue-s-purse-search-fungus-covered-cavern-wall",
		"rogue-s-purse-talking-to-trufitus", "3UOzJ-"},
}

// The Herblore plugin's four herb cleaning sounds.
var jungleCleanSounds = []int{3920, 3921, 3922, 3923}

var (
	junglePotholeInterior = game.Location{X: 2830, Y: 9520, Z: 0}
	junglePotholeExterior = game.Location{X: 2823, Y: 3120, Z: 0}
)

type junglePotion struct {
	rt    *runtime
	quest *Quest
}

func jungleCurrentHerb(stage int) *jungleHerb {
	for i := range jungleHerbs {
		if stage == jungleHerbs[i].requestedStage || stage == jungleHerbs[i].foundStage {
			return &jungleHerbs[i]
		}
	}
	return nil
}

func jungleHerbByLoc(locID int) *jungleHerb {
	for i := range jungleHerbs {
		if jungleHerbs[i].locID == locID {
			return &jungleHerbs[i]
		}
	}
	return nil
}

func jungleHerbByHandIn(stepID string) *jungleHerb {
	for i := range jungleHerbs {
		if jungleHerbs[i].handInStepID == stepID {
			return &jungleHerbs[i]
		}
	}
	return nil
}

func jungleHerbByGrimy(itemID int) *jungleHerb {
	for i := range jungleHerbs {
		if jungleHerbs[i].grimy == itemID {
			return &jungleHerbs[i]
		}
	}
	return nil
}

func junglePotionJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Trufitus Shakaya</col> in <col=800000>Tai Bwo Wannai</col>.",
			"",
			"I must have completed <col=800000>Druidic Ritual</col>.",
		}
	}
	lines := []string{
		"<str>I spoke to Trufitus. He needs to commune with the gods</str>",
		"<str>and asked me to collect five special jungle herbs.</str>",
		"",
	}
	for _, herb := range jungleHerbs {
		if stage > herb.foundStage {
			lines = append(lines, "<str>I collected fresh "+herb.name+" for Trufitus.</str>")
			continue
		}
		if stage == herb.foundStage {
			carrying := p81Has(p, herb.grimy, 1) || p81Has(p, herb.clean, 1)
			if carrying {
				lines = append(lines, "<str>I found some fresh "+herb.name+".</str>",
					"I should clean it and give it to <col=800000>Trufitus</col>.")
			} else {
				lines = append(lines, "I need to collect more fresh <col=800000>"+herb.name+"</col>.")
			}
			break
		}
		if stage == herb.requestedStage {
			lines = append(lines, "I need to find fresh <col=800000>"+herb.name+"</col> for <col=800000>Trufitus</col>.")
			break
		}
	}
	if stage == 11 {
		lines = append(lines, "I should speak to <col=800000>Trufitus</col> to finish the potion.")
	}
	if stage >= junglePotionStageComplete {
		lines = append(lines, "", "<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

func junglePotionReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillHerblore, 775)
	}
}

func (j *junglePotion) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != trufitusNPCID {
		return nil
	}
	stage := j.quest.GetStage(ctx.Player)
	switch {
	case stage <= 0:
		return p81Variant(junglePotionPage, "starting-off")
	case stage >= junglePotionStageComplete:
		return p81Variant(junglePotionPage, "after-jungle-potion")
	case stage >= 11:
		return p81Variant(junglePotionPage, jungleHerbs[4].talkVariant)
	}
	if herb := jungleCurrentHerb(stage); herb != nil {
		return p81Variant(junglePotionPage, herb.talkVariant)
	}
	return p81Variant(junglePotionPage, "starting-off")
}

func (j *junglePotion) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != trufitusNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	// Stage 11 is the finish step: the fifth herb was already
	// handed in, so replay the hand-in branch's completion
	// tail instead of denying it.
	if j.quest.GetStage(event.Player) == 11 && strings.Contains(value, "rogue's purse") {
		return p81Answer(!strings.Contains(value, "no rogue's purse") &&
			!strings.Contains(value, "grimy"))
	}
	for _, herb := range jungleHerbs {
		name := strings.ToLower(herb.name)
		hasGrimy := p81Has(event.Player, herb.grimy, 1)
		hasClean := p81Has(event.Player, herb.clean, 1)
		switch {
		case strings.Contains(value, "does not have any "+name) ||
			strings.Contains(value, "has no "+name):
			return p81Answer(!hasGrimy && !hasClean)
		case strings.Contains(value, "has grimy "+name):
			return p81Answer(hasGrimy)
		case strings.Contains(value, "obtained from a monster drop"):
			return p81Answer(false)
		case strings.Contains(value, "has "+name):
			return p81Answer(hasClean)
		}
	}
	return nil
}

func (j *junglePotion) druidicRitualComplete(p *game.Player) bool {
	druidic := j.rt.questByKey("druidic_ritual")
	return druidic != nil && druidic.IsComplete(p)
}

func (j *junglePotion) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != trufitusNPCID || event.Hook != junglePotionStartHook {
		return
	}
	if j.quest.GetStage(event.Player) < junglePotionStageStarted {
		if !j.druidicRitualComplete(event.Player) {
			event.End = true
			event.Player.SendMessage("You must complete Druidic Ritual to start this quest.")
			return
		}
		j.quest.SetStage(event.Player, junglePotionStageStarted)
	}
}

// handleCondition consumes the clean herb on the chosen
// hand-in branch and advances.
func (j *junglePotion) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != trufitusNPCID {
		return
	}
	herb := jungleHerbByHandIn(event.StepID)
	if herb == nil || !p81Has(event.Player, herb.clean, 1) {
		return
	}
	// A replay after the hand-in must not consume another
	// herb or rewind progress.
	if j.quest.GetStage(event.Player) >= herb.nextStage {
		return
	}
	p81Delete(event.Player, herb.clean, 1)
	j.quest.SetStage(event.Player, herb.nextStage)
}

func (j *junglePotion) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != trufitusNPCID {
		return
	}
	if event.StepID == junglePotionCompleteStep {
		if j.quest.GetStage(event.Player) >= 11 && !j.quest.IsComplete(event.Player) {
			j.quest.Complete(event.Player, CompleteOptions{})
		}
		return
	}
	// The transcript's "you decide to enter the caves"
	// message moves the player into the pothole.
	if event.StepID == junglePotionEnterCaveMsg {
		p81Move(event.Player, junglePotholeInterior)
		event.Handled = true
	}
}

// handleObjectInteraction searches a herb location (handing
// over the grimy herb and replaying the search text) and
// works the pothole rocks / hand holds.
func (j *junglePotion) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if herb := jungleHerbByLoc(event.ObjectID); herb != nil {
		if p81OptionOf(event) != "search" {
			return
		}
		event.Handled = true
		stage := j.quest.GetStage(event.Player)
		if stage < herb.requestedStage {
			if herb == &jungleHerbs[0] {
				event.Player.SendMessage("Unfortunately, you find nothing of interest.")
			} else {
				event.Player.SendMessage("You find nothing of significance.")
			}
			return
		}
		if event.Player.Inventory() != nil && event.Player.Inventory().IsFull() {
			event.Player.SendMessage("You find a herb, but you have no room to store it.")
			return
		}
		p81Give(event.Player, herb.grimy, 1)
		if stage == herb.requestedStage {
			j.quest.SetStage(event.Player, herb.foundStage)
		}
		j.rt.startTranscript(event.Player, trufitusNPCID, junglePotionPage, herb.searchVariant, nil)
		return
	}
	if event.ObjectID == junglePotholeEntranceLoc {
		if p81OptionOf(event) != "search" {
			return
		}
		event.Handled = true
		j.rt.startTranscript(event.Player, trufitusNPCID, junglePotionPage,
			"rogue-s-purse-search-rocks", nil)
		return
	}
	if event.ObjectID == junglePotholeExitLoc {
		if !strings.Contains(p81OptionOf(event), "climb") {
			return
		}
		event.Handled = true
		event.Player.SendMessage("You climb the rocks back out of the cave.")
		p81Move(event.Player, junglePotholeExterior)
	}
}

// skillsLevelBoostRequest / skillsActionsPerCycleRequest /
// skillsProducedEvent are the skills:* query payloads (the
// fletching/cooking shapes); no Go answerer raises them yet,
// so the defaults stand, as upstream with no such content.
type skillsLevelBoostRequest struct {
	Player *game.Player
	Skill  int
	Boost  int
}

type skillsActionsPerCycleRequest struct {
	Player  *game.Player
	Skill   int
	Kind    string
	Actions int
}

type skillsProducedEvent struct {
	Player   *game.Player
	Skill    int
	ItemID   int
	Amount   int
	XPTenths int
	Kind     string
}

func (j *junglePotion) herbloreLevel(p *game.Player) int {
	request := &skillsLevelBoostRequest{Player: p, Skill: game.SkillHerblore}
	j.rt.emitEvent("skills:level-boost", request)
	boost := request.Boost
	if boost < 0 {
		boost = 0
	}
	return p.Skills().CurrentLevel(game.SkillHerblore) + boost
}

func (j *junglePotion) cleanActionsPerCycle(p *game.Player) int {
	request := &skillsActionsPerCycleRequest{Player: p, Skill: game.SkillHerblore, Kind: "clean", Actions: 1}
	j.rt.emitEvent("skills:actions-per-cycle", request)
	if request.Actions < 1 {
		return 1
	}
	return request.Actions
}

// handleItemAction cleans a grimy jungle herb as the
// Herblore plugin cleans a herb.
func (j *junglePotion) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	herb := jungleHerbByGrimy(event.ItemID)
	if herb == nil {
		return
	}
	if event.Option != "" && !strings.Contains(strings.ToLower(event.Option), "clean") {
		return
	}
	event.Handled = true
	p := event.Player
	inv := p.Inventory()
	if inv == nil || inv.Get(event.Slot).ID() != event.ItemID {
		return
	}
	grimyName := p.ItemName(event.ItemID)
	if j.herbloreLevel(p) < jungleHerbCleanLevel {
		p.SendMessage("You need level 3 Herblore to clean the " + grimyName + ".")
		return
	}
	// Content may clean every herb of the kind in one click.
	slots := []int{event.Slot}
	for index, item := range inv.Items() {
		if index != event.Slot && item.ID() == event.ItemID {
			slots = append(slots, index)
		}
	}
	if limit := j.cleanActionsPerCycle(p); len(slots) > limit {
		slots = slots[:limit]
	}
	for _, at := range slots {
		inv.SetItem(at, game.NewItem(herb.clean, 1))
		p.Skills().AddExperiences(game.SkillHerblore, jungleHerbCleanXPTenths/10)
		j.rt.emitEvent("skills:produced", &skillsProducedEvent{
			Player: p, Skill: game.SkillHerblore, ItemID: herb.clean,
			Amount: 1, XPTenths: jungleHerbCleanXPTenths, Kind: "clean",
		})
	}
	inv.RefreshItems()
	p83Sound(p, jungleCleanSounds[p81RandInt(len(jungleCleanSounds))], 0)
	p.SendTypedMessage(protocol.ChatTypeSpam, "You clean the "+grimyName+".", "")
}

func registerJunglePotion(rt *runtime, api *plugins.Api) *junglePotion {
	j := &junglePotion{rt: rt}
	j.quest = rt.registerQuest(api, QuestDef{
		Key:             "jungle_potion",
		Name:            "Jungle Potion",
		VarpID:          junglePotionVarp,
		HasVarp:         true,
		StartedValue:    intPtr(junglePotionStageStarted),
		CompletionValue: intPtr(junglePotionStageComplete),
		QuestPoints:     1,
		XPRewards:       []XPReward{{SkillID: game.SkillHerblore, Amount: 775, Label: "Herblore"}},
		BuildJournal:    junglePotionJournal,
		OnReward:        junglePotionReward,
	})
	api.OnNpcDialogueVariant(j.selectVariant)
	api.OnNpcDialogueCondition(j.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", j.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", j.handleCondition)
	api.OnCustomEvent("npc-dialogue:action", j.handleAction)
	api.OnObjectInteraction(j.handleObjectInteraction)
	api.OnItemAction(j.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	return j
}
