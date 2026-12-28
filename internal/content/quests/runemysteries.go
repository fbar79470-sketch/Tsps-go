package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rune Mysteries (RuneMysteries.Quest.js, 506 lines).
// The words come from npc-dialogues.json (page "Rune
// Mysteries", plus the "Archmage Sedridor" and "Aubury"
// general pages): the Duke starts it, Sedridor takes
// the talisman and issues the research package, Aubury
// takes the package and returns his notes, and handing
// the notes back completes it. This file supplies the
// variant selector, the condition answers, the start
// hook, the item hand-ins/recoveries (with the
// conversation resumes after interrupted handovers),
// and the completion. Registering under rune_mysteries
// makes the runtime's stage attribute match
// runecrafting's quest.rune_mysteries.stage, so the
// essence-mine teleports flip with no migration.

const (
	runeMysteriesVarp          = 63
	runeStageNotStarted        = 0
	runeStageStarted           = 1
	runeStageGivenTalisman     = 2
	runeStageReceivedPackage   = 3
	runeStageGivenPackage      = 4
	runeStageReceivedNotes     = 5
	runeStageComplete          = 6
	dukeHoracioNPCID           = 815
	airTalismanItemID          = 1438
	researchPackageItemID      = 290
	researchNotesItemID        = 291
	runeRunecraftXP            = 500
	runeJingle                 = 154
	runeTalismanVarbit         = 13720
	runeStartHook              = "quest:rune-mysteries:start"
	runeTalismanAttribute      = "rune-mysteries:talisman-received"
	runeDoubtedAttribute       = "rune-mysteries:doubted-sedridor"
	runePackageAttribute       = "rune-mysteries:package-issued"
	runeNotesAttribute         = "rune-mysteries:notes-issued"
	runeDeliveredAttribute     = "rune-mysteries:notes-delivered"
	runeTempleStageAttribute   = "quest.temple_of_the_eye.stage"
	runeTempleTowerStage       = 60
	runeTempleCompleteStage    = 130
	runePage                   = "Rune Mysteries"
	runeVariantTalismanDeliver = "delivering-the-talisman-talking-to-archmage-sedridor"
	runeVariantPackageDeliver  = "delivering-the-research-package-talking-to-aubury"
	runeVariantAuburyDefault   = "standard-dialogue-if-the-player-isn-t-carrying-a-combat-path-voucher-or-is-carrying-a-combat-path-voucher-and-has-received-all-possible-rewards-already"
)

var runeSedridorNPCIDs = map[int]bool{5034: true, 11432: true, 11433: true}
var runeAuburyNPCIDs = map[int]bool{2886: true, 11434: true, 11435: true}

var runeHandTalismanSteps = map[string]bool{"DvfTKd": true, "5_dl0N": true}
var runeGivePackageSteps = map[string]bool{"-N0E2K": true, "UDdwCx": true, "786vQx": true}
var runeGiveNotesSteps = map[string]bool{"INsogy": true, "3o9zfG": true, "5g64gx": true}

// runeMysteries is the Rune Mysteries content state.
type runeMysteries struct {
	rt           *runtime
	quest        *Quest
	pendingStart map[*game.Player]bool
}

func runeHasItem(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

func runeIsQuestNPC(npcID int) bool {
	return npcID == dukeHoracioNPCID || runeSedridorNPCIDs[npcID] || runeAuburyNPCIDs[npcID]
}

// runeReward grants the completion reward: 500
// Runecraft XP, withheld when the completion withholds
// experience (grantRunecraftExperience).
func runeReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.Experience != nil && !*opts.Experience {
		return
	}
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillRunecrafting, runeRunecraftXP)
	}
}

var runeDukeLines = []string{
	"<str>I spoke to Duke Horacio and he showed me a strange</str>",
	"<str>talisman found by one of his subjects.</str>",
	"<str>I agreed to take it to the Wizards' Tower.</str>",
}

var runeSedridorLines = []string{
	"<str>I gave the talisman to Archmage Sedridor and</str>",
	"<str>agreed to help with his research into rune stones.</str>",
}

var runeAuburyLines = []string{
	"<str>I took Sedridor's research package to Aubury</str>",
	"<str>in Varrock.</str>",
}

// runeJournal renders the journal lines by stage
// (buildJournal).
func runeJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	join := func(parts ...[]string) []string {
		var lines []string
		for _, part := range parts {
			lines = append(lines, part...)
		}
		return lines
	}
	if stage >= runeStageComplete {
		return join(runeDukeLines, []string{""}, runeSedridorLines, []string{""}, runeAuburyLines, []string{
			"<str>I delivered Aubury's notes to Sedridor and learned</str>",
			"<str>the secret of the Rune Essence.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		})
	}
	if stage >= runeStageReceivedNotes {
		last := "I should ask <col=800000>Aubury</col> for another copy of his notes."
		if runeHasItem(p, researchNotesItemID) {
			last = "I should take <col=800000>Aubury's notes</col> to <col=800000>Sedridor</col>."
		}
		return join(runeDukeLines, []string{""}, runeSedridorLines, []string{""}, runeAuburyLines, []string{last})
	}
	if stage >= runeStageGivenPackage {
		return join(runeDukeLines, []string{""}, runeSedridorLines, []string{""}, runeAuburyLines, []string{
			"I should speak to <col=800000>Aubury</col> again after he",
			"has examined the research package.",
		})
	}
	if stage >= runeStageReceivedPackage {
		first := "I should ask <col=800000>Sedridor</col> to recover the lost package."
		if runeHasItem(p, researchPackageItemID) {
			first = "I should take the <col=800000>research package</col> to <col=800000>Aubury</col>"
		}
		return join(runeDukeLines, []string{""}, runeSedridorLines, []string{""}, []string{
			first,
			"Aubury owns the rune shop in <col=800000>Varrock</col>.",
		})
	}
	if stage >= runeStageGivenTalisman {
		return join(runeDukeLines, []string{""}, []string{
			"<str>I gave the talisman to Archmage Sedridor.</str>",
			"I should speak to <col=800000>Sedridor</col> again and offer",
			"to help with his research.",
		})
	}
	if stage >= runeStageStarted {
		return join(runeDukeLines, []string{""}, []string{
			"I need to find <col=800000>Archmage Sedridor</col> in the cellar",
			"of the <col=800000>Wizards' Tower</col> and give him the talisman.",
		})
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Duke Horacio</col>, upstairs in",
		"<col=800000>Lumbridge Castle</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// templeOfTheEyeUsesSedridor reports whether Temple of
// the Eye owns Sedridor's dialogue (its tower/portal
// stages); the quest is unported, so the attribute
// reads 0 until it lands (templeOfTheEyeUsesSedridor).
func templeOfTheEyeUsesSedridor(p *game.Player) bool {
	stage := attrInt(p.GetAttribute(runeTempleStageAttribute))
	return stage >= runeTempleTowerStage && stage < runeTempleCompleteStage
}

// selectVariant picks each NPC's conversation by stage,
// carried items and the recovery attributes
// (selectVariant).
func (r *runeMysteries) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	stage := r.quest.GetStage(player)

	if ctx.NpcID == dukeHoracioNPCID {
		// The Duke is shared with other quests. Rune
		// Mysteries only owns his dialogue before/at the
		// talisman handover; after that its "again" page
		// has no valid branch.
		if stage >= runeStageComplete {
			return nil
		}
		if stage == runeStageNotStarted {
			return plugins.DialogueVariantOnPage(runePage, "starting-off-talking-to-duke-horacio")
		}
		if stage >= runeStageGivenTalisman {
			return nil
		}
		return plugins.DialogueVariantOnPage(runePage, "starting-off-talking-to-duke-horacio-talking-to-duke-horacio-again")
	}

	if runeSedridorNPCIDs[ctx.NpcID] {
		if stage == runeStageNotStarted {
			return plugins.DialogueVariantOnPage("Archmage Sedridor", "standard-dialogue-before-rune-mysteries")
		}
		if stage >= runeStageComplete {
			if templeOfTheEyeUsesSedridor(player) {
				return nil
			}
			return plugins.DialogueVariantOnPage("Archmage Sedridor", "standard-dialogue-after-rune-mysteries")
		}
		if stage == runeStageStarted {
			if runeHasItem(player, airTalismanItemID) {
				return plugins.DialogueVariantOnPage(runePage, runeVariantTalismanDeliver)
			}
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-again-after-not-having-the-talisman-when-first-going-through-the-dialogue")
		}
		if stage == runeStageGivenTalisman {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-after-giving-him-the-talisman-but-before-agreeing-to-go-see-aubury")
		}
		if stage == runeStageReceivedPackage && attrInt(player.GetAttribute(runePackageAttribute)) == 0 && !runeHasItem(player, researchPackageItemID) {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-after-agreeing-to-go-see-aubury-but-before-receiving-the-package")
		}
		if stage == runeStageReceivedPackage || stage == runeStageGivenPackage {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-again")
		}
		return plugins.DialogueVariantOnPage(runePage, "delivering-the-research-notes-talking-to-sedridor")
	}

	if runeAuburyNPCIDs[ctx.NpcID] {
		if stage == runeStageReceivedPackage {
			return plugins.DialogueVariantOnPage(runePage, runeVariantPackageDeliver)
		}
		if stage == runeStageGivenPackage {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-research-package-talking-to-aubury-talking-to-aubury-after-giving-him-the-package-but-before-he-goes-through-it")
		}
		if stage == runeStageReceivedNotes && attrInt(player.GetAttribute(runeNotesAttribute)) == 0 && !runeHasItem(player, researchNotesItemID) {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-research-package-talking-to-aubury-talking-to-aubury-after-he-looked-through-the-package-but-before-he-hands-you-the-research-notes")
		}
		if stage == runeStageReceivedNotes {
			return plugins.DialogueVariantOnPage(runePage, "delivering-the-research-package-talking-to-aubury-talking-to-aubury-again")
		}
		return plugins.DialogueVariantOnPage("Aubury", runeVariantAuburyDefault)
	}

	return nil
}

// answerCondition answers the delivery prose conditions
// (answerCondition). The doubted pair prefers the clean
// "end" branch over the dangling "call" continuation.
func (r *runeMysteries) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !runeIsQuestNPC(event.NpcID) {
		return nil
	}
	player := event.Player
	stage := r.quest.GetStage(player)
	value := strings.ToLower(event.Text)
	inDelivery := stage == runeStageStarted
	talisman := runeHasItem(player, airTalismanItemID)
	pkg := runeHasItem(player, researchPackageItemID)
	notes := runeHasItem(player, researchNotesItemID) || attrInt(player.GetAttribute(runeDeliveredAttribute)) != 0
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "lost the talisman"):
		return answer(inDelivery && !talisman)
	case strings.Contains(value, "does not have the talisman"), strings.Contains(value, "doesn't have the talisman"):
		return answer(inDelivery && !talisman)
	case strings.Contains(value, "does have the talisman"):
		return answer(inDelivery && talisman)
	case strings.Contains(value, "has the talisman"):
		return answer(inDelivery && talisman)
	case strings.Contains(value, "lost the package"):
		return answer(stage == runeStageReceivedPackage && !pkg)
	case strings.Contains(value, "does not have the package"):
		return answer(stage == runeStageReceivedPackage && !pkg)
	case strings.Contains(value, "has the package"):
		return answer(stage == runeStageReceivedPackage && pkg)
	case strings.Contains(value, "lost the notes"):
		return answer(stage == runeStageReceivedNotes && !notes)
	case strings.Contains(value, "does not have the notes"):
		return answer(stage == runeStageReceivedNotes && !notes)
	case strings.Contains(value, "has the notes"):
		return answer(stage == runeStageReceivedNotes && notes)
	case strings.Contains(value, "without doubting"):
		return answer(attrInt(player.GetAttribute(runeDoubtedAttribute)) == 0)
	case strings.Contains(value, "while doubting"):
		return answer(attrInt(player.GetAttribute(runeDoubtedAttribute)) != 0)
	}
	return nil
}

// handleStartHook records the accepted start
// (handleStartHook).
func (r *runeMysteries) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == dukeHoracioNPCID && event.Hook == runeStartHook && r.quest.GetStage(event.Player) == 0 {
		r.pendingStart[event.Player] = true
	}
}

// handleChoice records doubting Sedridor's identity
// (handleChoice).
func (r *runeMysteries) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if runeSedridorNPCIDs[event.NPCID] && strings.HasPrefix(event.Option, "No,") && strings.Contains(event.Option, "Sedridor") {
		event.Player.SetAttribute(runeDoubtedAttribute, 1)
	}
}

// handleLine commits the quest start and the two
// stage advances, and plays Aubury's tea (handleLine).
// TS sends no start message for this quest.
func (r *runeMysteries) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if event.NPCID == dukeHoracioNPCID && event.Text == "Sure, no problem." && r.pendingStart[player] {
		event.After = func() {
			delete(r.pendingStart, player)
			if !r.quest.IsStarted(player) {
				r.quest.SetStage(player, runeStageStarted)
			}
		}
	}
	if runeSedridorNPCIDs[event.NPCID] && event.Text == "Yes, certainly." {
		event.After = func() {
			if r.quest.GetStage(player) == runeStageGivenTalisman {
				r.quest.SetStage(player, runeStageReceivedPackage)
			}
		}
	}
	if runeAuburyNPCIDs[event.NPCID] && strings.HasPrefix(event.Text, "Here, take these notes back to Sedridor.") {
		event.Before = func() {
			if r.quest.GetStage(player) == runeStageGivenPackage {
				r.quest.SetStage(player, runeStageReceivedNotes)
			}
		}
	}
	if runeAuburyNPCIDs[event.NPCID] && event.Text == "I'd love a cup of tea." {
		event.After = func() {
			player.SendMessage("Aubury hands you a cup of tea.")
			player.PerformAnimation(829, 0)
			game.SendSoundEffect(player, 2401, 1, 0, 1)
		}
	}
}

// runeTailAfter resumes a conversation after the step
// with the given id: the anchor's own nested steps plus
// the following siblings (tailAfter). Returns nil when
// the anchor is missing.
func runeTailAfter(steps []definition.DialogueStep, id string) []definition.DialogueStep {
	for i := range steps {
		if steps[i].ID == id {
			tail := append([]definition.DialogueStep(nil), steps[i].Steps...)
			return append(tail, steps[i+1:]...)
		}
		if found := runeTailAfter(steps[i].Steps, id); found != nil {
			return found
		}
		for _, option := range steps[i].Options {
			if found := runeTailAfter(option.Steps, id); found != nil {
				return found
			}
		}
	}
	return nil
}

// handleAction runs the item hand-ins, recoveries and
// conversation resumes (handleAction).
func (r *runeMysteries) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !runeIsQuestNPC(event.NPCID) {
		return
	}
	player := event.Player
	stage := r.quest.GetStage(player)
	inv := player.Inventory()

	if event.StepID == "3lxHRr" {
		event.Box = &game.NpcDialogueBox{Items: []int{airTalismanItemID}}
		return
	}
	if event.StepID == "EpfUcz" || event.StepID == "134Rji" || event.StepID == "5g64gx" {
		variant := runeVariantPackageDeliver
		anchor := "44bs50"
		if event.StepID == "EpfUcz" {
			variant = runeVariantTalismanDeliver
			anchor = "DvfTKd"
		}
		stepID := event.StepID
		selectFn := func(steps []definition.DialogueStep) []definition.DialogueStep {
			if stepID == "5g64gx" {
				return []definition.DialogueStep{{Type: "message", Text: "Aubury hands you some research notes.", HasText: true, ID: "INsogy"}}
			}
			return runeTailAfter(steps, anchor)
		}
		r.rt.startTranscriptSelect(player, event.NPCID, runePage, variant, event.NPC, selectFn)
		event.Handled = true
		return
	}
	if event.StepID == "G8M8tV" {
		event.Handled = true
		if stage != runeStageStarted || runeHasItem(player, airTalismanItemID) || inv == nil {
			return
		}
		if inv.IsFull() {
			player.SendMessage("You need a free inventory space for the talisman.")
			event.End = true
			return
		}
		inv.Adds(airTalismanItemID, 1)
		player.SetAttribute(runeTalismanAttribute, 1)
		if sender := questSenderOf(player); sender != nil {
			sender.SendVarbit(runeTalismanVarbit, 1)
		}
		event.Box = &game.NpcDialogueBox{Items: []int{airTalismanItemID}}
		return
	}
	// The Duke replaces a lost talisman (the hand-over
	// message still prints).
	if event.StepID == "iRfiOS" {
		event.Box = &game.NpcDialogueBox{Items: []int{airTalismanItemID}}
		if stage == runeStageStarted && !runeHasItem(player, airTalismanItemID) && inv != nil {
			if inv.IsFull() {
				player.SendMessage("Make some room and I will replace the talisman for you.")
			} else {
				inv.Adds(airTalismanItemID, 1)
			}
		}
		return
	}
	// Handing the talisman to Sedridor.
	if runeHandTalismanSteps[event.StepID] {
		event.Box = &game.NpcDialogueBox{Items: []int{airTalismanItemID}}
		if stage == runeStageStarted && runeHasItem(player, airTalismanItemID) && inv != nil {
			inv.DeleteNumber(airTalismanItemID, 1)
			r.quest.SetStage(player, runeStageGivenTalisman)
		}
		return
	}
	if event.StepID == "Lq9FZ3" || event.StepID == "K0zo47" {
		event.Box = &game.NpcDialogueBox{Items: []int{airTalismanItemID}}
		game.SendSoundEffect(player, 142, 1, 0, 1)
		return
	}
	if event.StepID == "FAcf6y" {
		event.Box = &game.NpcDialogueBox{Items: []int{researchPackageItemID}}
		return
	}
	// Sedridor hands over (or recovers) the research package.
	if runeGivePackageSteps[event.StepID] {
		if stage < runeStageGivenTalisman || stage > runeStageReceivedPackage {
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{researchPackageItemID}}
		if !runeHasItem(player, researchPackageItemID) && inv != nil {
			if inv.IsFull() {
				player.SendMessage("Make some room in your inventory and speak to me again for the package.")
			} else {
				inv.Adds(researchPackageItemID, 1)
				player.SetAttribute(runePackageAttribute, 1)
				if stage < runeStageReceivedPackage {
					r.quest.SetStage(player, runeStageReceivedPackage)
				}
			}
		}
		return
	}
	// Handing the package to Aubury.
	if event.StepID == "44bs50" {
		event.Box = &game.NpcDialogueBox{Items: []int{researchPackageItemID}}
		if stage == runeStageReceivedPackage && runeHasItem(player, researchPackageItemID) && inv != nil {
			inv.DeleteNumber(researchPackageItemID, 1)
			r.quest.SetStage(player, runeStageGivenPackage)
		}
		return
	}
	// Aubury hands over (or recovers) his research notes.
	if runeGiveNotesSteps[event.StepID] {
		if stage < runeStageGivenPackage || stage > runeStageReceivedNotes || attrInt(player.GetAttribute(runeDeliveredAttribute)) != 0 {
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{researchNotesItemID}}
		if !runeHasItem(player, researchNotesItemID) && inv != nil {
			if inv.IsFull() {
				player.SendMessage("Make some room in your inventory and speak to me again for the notes.")
			} else {
				inv.Adds(researchNotesItemID, 1)
				player.SetAttribute(runeNotesAttribute, 1)
				if stage < runeStageReceivedNotes {
					r.quest.SetStage(player, runeStageReceivedNotes)
				}
			}
		}
		return
	}
	if event.StepID == "XMgO9a" {
		event.Box = &game.NpcDialogueBox{Items: []int{researchNotesItemID}}
		if stage == runeStageReceivedNotes && runeHasItem(player, researchNotesItemID) && attrInt(player.GetAttribute(runeDeliveredAttribute)) == 0 && inv != nil {
			inv.DeleteNumber(researchNotesItemID, 1)
			player.SetAttribute(runeDeliveredAttribute, 1)
		}
		return
	}
	// Completion follows the entire explanation, after
	// the notes handover. The transcript stays open: the
	// wiki continues into Sedridor's teleport menu.
	if event.StepID == "3-8qg3" {
		if stage == runeStageReceivedNotes && attrInt(player.GetAttribute(runeDeliveredAttribute)) != 0 {
			r.quest.Complete(player, CompleteOptions{})
		}
		event.Handled = true
		return
	}
}

// restoreTalismanFlag re-sends the talisman varbit on
// login (restoreTalismanFlag).
func (r *runeMysteries) restoreTalismanFlag(p *game.Player) {
	if p == nil {
		return
	}
	value := 0
	if attrInt(p.GetAttribute(runeTalismanAttribute)) != 0 || r.quest.IsStarted(p) {
		value = 1
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(runeTalismanVarbit, value)
	}
}

// registerRuneMysteries registers Rune Mysteries and
// its hooks (registerRuneMysteriesQuest). The XP reward
// row carries no skill id in TS (the XP itself is
// granted by OnReward, withheld-aware); Go's scroll
// row renders from the label.
func registerRuneMysteries(rt *runtime, api *plugins.Api) *runeMysteries {
	jingle := runeJingle
	rewardItem := airTalismanItemID
	r := &runeMysteries{rt: rt, pendingStart: make(map[*game.Player]bool)}
	r.quest = rt.registerQuest(api, QuestDef{
		Key:                "rune_mysteries",
		Name:               "Rune Mysteries",
		VarpID:             runeMysteriesVarp,
		HasVarp:            true,
		StartedValue:       intPtr(runeStageStarted),
		CompletionValue:    intPtr(runeStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillRunecrafting, Amount: runeRunecraftXP, Label: "Runecraft"}},
		RewardItemID:       &rewardItem,
		RewardItemLabel:    "An Air Talisman",
		OtherRewards:       []string{"Rune Essence Mine Access"},
		BuildJournal:       runeJournal,
		OnReward:           runeReward,
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:line", r.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			r.restoreTalismanFlag(event.Player)
		}
	})
	api.PersistAttribute(runeTalismanAttribute, 0)
	api.PersistAttribute(runeDoubtedAttribute, 0)
	api.PersistAttribute(runePackageAttribute, 0)
	api.PersistAttribute(runeNotesAttribute, 0)
	api.PersistAttribute(runeDeliveredAttribute, 0)
	return r
}
