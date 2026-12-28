package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Vampyre Slayer (VampyreSlayer.Quest.js, 330 lines).
// Words come from npc-dialogues.json. The "Vampyre
// Slayer" page mixes the quest NPCs, so each branch is
// selected by the speaker's cache id: Morgan, Dr Harlow,
// Count Draynor. Stage 0 plays Morgan starting-off,
// stage 1 Morgan again / Harlow, stage 2 Morgan
// returning (until garlic held) / Harlow after the
// stake, complete Morgan's page / Harlow generic. This
// file supplies the variant selector, the condition
// answers, the start hook, the beer/stake hand-overs,
// the garlic cupboard and the Count Draynor kill
// resolution.
//
// Not covered here (as upstream): Count Draynor's
// spawn/coffin and the garlic cupboard placement are
// map content; no stake shop exists (Harlow hands out
// the stake); Harlow has no post-quest transcript
// variant. Go also has no showHitsplat seam, so the
// regeneration heal lands without its heal hitsplat.

const (
	vampyreVarp          = 178
	vampyreStageStarted  = 1
	vampyreStageHarlow   = 2
	vampyreStageComplete = 3

	stakeItemID  = 1549
	garlicItemID = 1550
	beerItemID   = 1917
	hammerItemID = 2347

	// Morgan's garlic cupboard (CUPBOARD_18/19).
	garlicCupboardClosedID = 2612
	garlicCupboardOpenID   = 2613

	vampyreAttackXP = 4825
	vampyreJingle   = 154

	vampyreMorganGreetAttribute   = "vampyre-slayer:morgan-greeted"
	vampyreStakeReceivedAttribute = "vampyre-slayer:stake-received"

	vampyreStartHook       = "quest:vampyre-slayer:start"
	vampyreBeerMessageID   = "BokFvm" // "You give a beer to Dr Harlow."
	vampyreStartMessage    = "You've started a new quest: <col=081190>Vampyre Slayer</col>"
	vampyreRegenerateHP    = 20
	vampyreBeerAnimation   = 3116
	vampyreHammerAnimation = 806
)

// Rev 241 moved Morgan's and Harlow's names into NPC
// transforms: the world spawns the nameless parents and
// interactions resolve to these variants. Content is
// handed the resolved id, so accept every variant.
var vampyreMorganNPCIDs = map[int]bool{3479: true, 16274: true, 16275: true}
var vampyreHarlowNPCIDs = map[int]bool{3480: true, 16277: true}

const countDraynorNPCID = 3481

// "Dr Harlow hands you a stake." (both the beer and
// lost-stake branches).
var vampyreStakeMessageIDs = map[string]bool{"jJK9QV": true, "Za1uIb": true}

// vampyreSlayer is the Vampyre Slayer content state.
type vampyreSlayer struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func vampyreHasItem(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

// vampyreOwnsStake reports whether the player holds a
// stake in inventory or any bank tab (ownsStake).
func vampyreOwnsStake(p *game.Player) bool {
	if vampyreHasItem(p, stakeItemID) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(stakeItemID) > 0 {
			return true
		}
	}
	return false
}

func vampyreAttrBool(p *game.Player, key string) bool {
	value, _ := p.GetAttribute(key).(bool)
	return value
}

// vampyreWrap word-wraps journal prose to the journal's
// width; colour tags take no space (wrap).
func vampyreWrap(text string, strike bool) []string {
	visible := func(value string) int {
		length := 0
		inTag := false
		for _, r := range value {
			switch {
			case r == '<':
				inTag = true
			case r == '>':
				inTag = false
			case !inTag:
				length++
			}
		}
		return length
	}
	strip := func(value string) string {
		var b strings.Builder
		inTag := false
		for _, r := range value {
			switch {
			case r == '<':
				inTag = true
			case r == '>':
				inTag = false
			case !inTag:
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	var lines []string
	line := ""
	for _, word := range strings.Split(text, " ") {
		if line != "" && visible(line)+1+visible(word) > 58 {
			lines = append(lines, line)
			line = word
		} else if line != "" {
			line += " " + word
		} else {
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	if strike {
		for i, value := range lines {
			lines[i] = "<str>" + strip(value) + "</str>"
		}
	}
	return lines
}

const vampyreJournalSpoke = "I spoke to <col=800000>Morgan</col> at his home in <col=800000>Draynor Village</col>. He told me about <col=800000>Count Draynor</col>, a vampyre living in <col=800000>Draynor Manor</col> north of the village. At his request, I agreed to try and kill <col=800000>Count Draynor</col>. <col=800000>Morgan</col> suggested I begin by seeking out <col=800000>Dr Harlow</col>, a retired vampyre hunter, at the <col=800000>Blue Moon Inn</col> in <col=800000>Varrock</col>."
const vampyreJournalFound = "I travelled to the <col=800000>Blue Moon Inn</col> in <col=800000>Varrock</col> and found <col=800000>Dr Harlow</col>."
const vampyreJournalStake = vampyreJournalFound + " He told me that vampyres are hard to kill due to their ability to regenerate. However, he gave me a <col=800000>Stake</col> and told me I could use it to prevent the regeneration."
const vampyreJournalGarlic = "<col=800000>Dr Harlow</col> also suggested I carry some <col=800000>Garlic</col> on me. <col=800000>Morgan</col> might have some."

// vampyreJournal renders the journal lines by stage
// (buildJournal, Transcript:Vampyre_Slayer/Journal).
func (v *vampyreSlayer) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	join := func(parts ...[]string) []string {
		var lines []string
		for _, part := range parts {
			lines = append(lines, part...)
		}
		return lines
	}
	if stage >= vampyreStageComplete {
		return join(
			vampyreWrap(vampyreJournalSpoke, true), []string{""},
			vampyreWrap(vampyreJournalStake, true), []string{""},
			vampyreWrap("I entered Draynor Manor and found Count Draynor in the basement. However, I was able to use the Stake that Dr Harlow gave me to kill him for good.", true),
			[]string{"", "<col=ff0000>QUEST COMPLETE!</col>"},
		)
	}
	if stage >= vampyreStageHarlow && vampyreAttrBool(p, vampyreStakeReceivedAttribute) {
		hunt := "I'll now need to head to <col=800000>Draynor Manor</col>, find <col=800000>Count Draynor</col> and kill him."
		tools := "I should make sure to take the <col=800000>Stake</col> with me. If I lose it, I'll need to ask <col=800000>Dr Harlow</col> for another. I'll also need a <col=800000>Hammer</col>. Most <col=800000>General Stores</col> should stock one."
		if vampyreOwnsStake(p) {
			tools = "I should make sure to take the <col=800000>Stake</col> with me, along with a <col=800000>Hammer</col>. Most <col=800000>General Stores</col> should stock a <col=800000>Hammer</col>."
		}
		return join(
			vampyreWrap(vampyreJournalSpoke, true), []string{""},
			vampyreWrap(vampyreJournalStake+" "+hunt+" "+tools+" "+vampyreJournalGarlic, false),
		)
	}
	if stage >= vampyreStageHarlow {
		return join(
			vampyreWrap(vampyreJournalSpoke, true), []string{""},
			vampyreWrap(vampyreJournalFound+" However, he doesn't seem willing to talk to me unless I buy him a <col=800000>Beer</col> first.", false),
		)
	}
	if stage >= vampyreStageStarted {
		return vampyreWrap(vampyreJournalSpoke, false)
	}
	return vampyreWrap("I can start this quest by talking to <col=800000>Morgan</col> at his home in <col=800000>Draynor Village</col>.", false)
}

// vampyreReward grants the completion reward: 4,825
// Attack XP (reward).
func vampyreReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillAttack, vampyreAttackXP)
	}
}

// selectVariant picks each NPC's conversation by stage
// (selectVariant).
func (v *vampyreSlayer) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	stage := v.quest.GetStage(player)

	if vampyreMorganNPCIDs[ctx.NpcID] {
		if stage >= vampyreStageComplete {
			greeted := vampyreAttrBool(player, vampyreMorganGreetAttribute)
			if !greeted {
				player.SetAttribute(vampyreMorganGreetAttribute, true)
			}
			variant := "after-vampyre-slayer-first-time"
			if greeted {
				variant = "after-vampyre-slayer-subsequent-times"
			}
			return plugins.DialogueVariantOnPage("Morgan", variant)
		}
		if stage >= vampyreStageHarlow && !vampyreHasItem(player, garlicItemID) {
			return plugins.DialogueVariantOnPage("Vampyre Slayer", "dr-harlow-returning-to-morgan")
		}
		if stage >= vampyreStageStarted {
			return plugins.DialogueVariantOnPage("Vampyre Slayer", "starting-off-talking-to-morgan-again")
		}
		return plugins.DialogueVariantOnPage("Vampyre Slayer", "starting-off")
	}

	if vampyreHarlowNPCIDs[ctx.NpcID] {
		if stage >= vampyreStageComplete {
			// No post-quest Harlow transcript exists;
			// fall back to his generic page.
			return plugins.DialogueVariantOnPage("Dr Harlow", "standard-dialogue")
		}
		if stage >= vampyreStageHarlow {
			if vampyreOwnsStake(player) {
				player.SetAttribute(vampyreStakeReceivedAttribute, true)
			}
			variant := "dr-harlow-talking-to-him-again"
			if vampyreAttrBool(player, vampyreStakeReceivedAttribute) {
				variant = "dr-harlow-talking-to-dr-harlow-after-getting-the-stake"
			}
			return plugins.DialogueVariantOnPage("Vampyre Slayer", variant)
		}
		if stage >= vampyreStageStarted {
			return plugins.DialogueVariantOnPage("Vampyre Slayer", "dr-harlow")
		}
		return plugins.DialogueVariantOnPage("Dr Harlow", "standard-dialogue")
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (v *vampyreSlayer) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil ||
		(!vampyreMorganNPCIDs[event.NpcID] && !vampyreHarlowNPCIDs[event.NpcID]) {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	answer := func(b bool) *bool { return &b }
	switch {
	case strings.Contains(value, "combat level less than 20"):
		// The start menu shows this as a box
		// (warnBeforeStart), so the transcript's line
		// is skipped.
		return answer(false)
	case strings.Contains(value, "lost the stake"):
		return answer(!vampyreOwnsStake(player))
	case strings.Contains(value, "has the stake"):
		return answer(vampyreOwnsStake(player))
	case strings.Contains(value, "does not have a beer"):
		return answer(!vampyreHasItem(player, beerItemID))
	case strings.Contains(value, "has a beer"):
		return answer(vampyreHasItem(player, beerItemID))
	}
	return nil
}

// handleStartHook starts the quest on the accepted
// start hook.
func (v *vampyreSlayer) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !vampyreMorganNPCIDs[event.NPCID] || event.Hook != vampyreStartHook {
		return
	}
	if v.quest.GetStage(event.Player) >= vampyreStageStarted {
		return
	}
	v.quest.SetStage(event.Player, vampyreStageStarted)
	event.Player.SendMessage(vampyreStartMessage)
}

// warnBeforeStart warns below combat 20 before the
// start menu (warnBeforeStart).
func (v *vampyreSlayer) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	combat := 20
	if skills := event.Player.Skills(); skills != nil {
		combat = skills.CombatLevel()
	}
	if strings.Contains(event.Prompt, "Start the Vampyre Slayer quest") && combat < 20 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 20."
	}
}

// handleAction runs the beer and stake hand-overs
// (handleDialogueAction).
func (v *vampyreSlayer) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !vampyreHarlowNPCIDs[event.NPCID] {
		return
	}
	player := event.Player
	inv := player.Inventory()

	if event.StepID == vampyreBeerMessageID {
		if !vampyreHasItem(player, beerItemID) || v.quest.GetStage(player) != vampyreStageHarlow {
			event.Handled = true
			event.End = true
			return
		}
		if inv != nil {
			inv.DeleteNumber(beerItemID, 1)
		}
		player.PerformAnimation(vampyreBeerAnimation, 0)
		event.Box = &game.NpcDialogueBox{Items: []int{beerItemID}}
		return
	}

	if vampyreStakeMessageIDs[event.StepID] {
		if vampyreOwnsStake(player) || v.quest.GetStage(player) != vampyreStageHarlow {
			event.Handled = true
			return
		}
		if inv == nil || inv.IsFull() {
			player.SendMessage("You need a free inventory slot for the stake.")
			event.Handled = true
			event.End = true
			return
		}
		inv.Adds(stakeItemID, 1)
		player.SetAttribute(vampyreStakeReceivedAttribute, true)
		event.Box = &game.NpcDialogueBox{Items: []int{stakeItemID}}
		if v.quest.GetStage(player) < vampyreStageHarlow {
			v.quest.SetStage(player, vampyreStageHarlow)
		}
		// Transcript prints "Dr Harlow hands you a stake."
	}
}

// handleLine advances to the Harlow stage on his beer
// request line (handleDialogueLine).
func (v *vampyreSlayer) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !vampyreHarlowNPCIDs[event.NPCID] {
		return
	}
	if v.quest.GetStage(event.Player) != vampyreStageStarted {
		return
	}
	if event.Text == "Huh? No, I don't think ssho. Now, buy ush a beer." {
		player := event.Player
		event.After = func() { v.quest.SetStage(player, vampyreStageHarlow) }
	}
}

// replaceQuestObject swaps a clicked object for another
// id in place (ObjectManager deregister + register).
func replaceQuestObject(api *plugins.Api, object plugins.GameObject, newID int) {
	if api == nil || object == nil {
		return
	}
	manager := api.GetObjectManager()
	if manager == nil {
		return
	}
	var area *game.PrivateArea
	if withArea, ok := object.(interface{ PrivateArea() *game.PrivateArea }); ok {
		area = withArea.PrivateArea()
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(), object.Type(), object.Face(), area), true)
}

// useGarlicCupboard searches/opens/closes Morgan's
// garlic cupboard (useGarlicCupboard).
func (v *vampyreSlayer) useGarlicCupboard(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil ||
		(event.ObjectID != garlicCupboardClosedID && event.ObjectID != garlicCupboardOpenID) {
		return
	}
	player := event.Player
	action := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			action = interactions[event.ClickType-1]
		}
	}
	switch action {
	case "Search":
		if inv := player.Inventory(); inv == nil || inv.IsFull() {
			player.SendMessage("You need a free inventory slot for the garlic.")
		} else {
			inv.Adds(garlicItemID, 1)
			player.SendMessage("The cupboard contains garlic. You take a clove.")
		}
	case "Open":
		replaceQuestObject(v.api, event.Object, garlicCupboardOpenID)
	case "Close":
		replaceQuestObject(v.api, event.Object, garlicCupboardClosedID)
	default:
		return
	}
	event.Handled = true
}

// handleNpcBeforeDeath regenerates Count Draynor
// without a stake (or a hammer to drive it in)
// (handleNpcBeforeDeath).
func (v *vampyreSlayer) handleNpcBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil || event.NPC.ContentID() != countDraynorNPCID {
		return
	}
	npc := event.NPC
	var killer *game.Player
	if combat := npc.GetCombat(); combat != nil {
		killer = combat.GetKiller(false)
	}
	if killer == nil {
		return
	}
	stage := v.quest.GetStage(killer)
	if stage < vampyreStageStarted || stage >= vampyreStageComplete {
		return
	}
	hasStake := vampyreHasItem(killer, stakeItemID)
	hasHammer := vampyreHasItem(killer, hammerItemID)
	if hasStake && hasHammer {
		// The message and the hammering come the tick
		// after the last hit, with the Count's death
		// animation; completion follows with the death
		// (onNpcDeath).
		scheduleLater(v.rt, 1, func() {
			killer.SendMessage("<col=ff3045>You hammer the stake into the vampyre's chest!")
			killer.PerformAnimation(vampyreHammerAnimation, 0)
		})
		return
	}
	if hasStake {
		killer.SendMessage("<col=ff3045>You're unable to push the stake far enough in!")
	}
	killer.SendMessage("<col=ff3045>The vampyre seems to regenerate!")
	// A heal of 20, not a full heal. No heal-hitsplat
	// seam exists in Go yet (see the file header).
	healed := min(vampyreRegenerateHP, npc.Definition().Hitpoints())
	npc.SetHitpoints(healed)
	event.PreventDeath = true
}

// handleNpcDeath completes the quest on the staking
// kill (handleNpcDeath).
func (v *vampyreSlayer) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != countDraynorNPCID || event.Killer == nil {
		return
	}
	killer := event.Killer
	stage := v.quest.GetStage(killer)
	if stage < vampyreStageStarted || stage >= vampyreStageComplete {
		return
	}
	if !vampyreHasItem(killer, stakeItemID) || !vampyreHasItem(killer, hammerItemID) {
		return
	}
	if inv := killer.Inventory(); inv != nil {
		inv.DeleteNumber(stakeItemID, 1)
	}
	v.quest.Complete(killer, CompleteOptions{})
}

// registerVampyreSlayer registers Vampyre Slayer and
// its hooks (registerVampyreSlayerQuest).
func registerVampyreSlayer(rt *runtime, api *plugins.Api) *vampyreSlayer {
	jingle := vampyreJingle
	scrollItem := stakeItemID
	v := &vampyreSlayer{rt: rt, api: api}
	v.quest = rt.registerQuest(api, QuestDef{
		Key:                "vampyre_slayer",
		Name:               "Vampyre Slayer",
		VarpID:             vampyreVarp,
		HasVarp:            true,
		StartedValue:       intPtr(vampyreStageStarted),
		CompletionValue:    intPtr(vampyreStageComplete),
		QuestPoints:        3,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillAttack, Amount: vampyreAttackXP, Label: "Attack"}},
		ScrollItemID:       &scrollItem,
		BuildJournal:       v.journal,
		OnReward:           vampyreReward,
	})
	api.PersistAttribute(vampyreMorganGreetAttribute, false)
	api.PersistAttribute(vampyreStakeReceivedAttribute, false)
	api.OnNpcDialogueVariant(v.selectVariant)
	api.OnNpcDialogueCondition(v.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", v.handleStartHook)
	api.OnCustomEvent("npc-dialogue:menu", v.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:action", v.handleAction)
	api.OnCustomEvent("npc-dialogue:line", v.handleLine)
	api.OnObjectInteraction(v.useGarlicCupboard)
	api.OnNpcBeforeDeath(v.handleNpcBeforeDeath)
	api.OnNpcDeath(v.handleNpcDeath)
	return v
}
