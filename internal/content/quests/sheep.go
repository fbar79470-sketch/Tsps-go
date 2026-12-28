package quests

import (
	"math/rand/v2"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sheep Shearer (SheepShearer.Quest.js, 511 lines).
// Words come from npc-dialogues.json ("Sheep Shearer" /
// "Fred the Farmer" / "Sheep (penguins)" pages):
// stage 0 plays "Sheep Shearer"/starting-off, in
// progress the wool variants by carried balls and The
// Thing, and complete plays "Fred the Farmer"/
// after-sheep-shearer. This file supplies the variant
// selector, the condition answers, the start hook, the
// wool hand-ins (stage 1 + balls delivered, complete
// at 21), shearing sheep (the Shear option or shears
// used on a sheep, incl. Zanaris and The Thing), and
// the reward.

const (
	sheepVarp          = 179
	sheepStageStarted  = 1
	sheepStageComplete = 21
	sheepTotalBalls    = 20

	fredNPCID         = 732 // FRED_THE_FARMER
	strangeSheepNPCID = 731 // SHEEP ("The Thing")

	shearsItemID     = 1735
	woolItemID       = 1737
	ballOfWoolItemID = 1759
	// spinningWheelIconItemID is obj crafting_icon_dummy:
	// the Spinning Wheel map icon in Fred's object box.
	spinningWheelIconItemID = 7670

	shearAnimation         = 893
	theThingShearAnimation = 3570
	shearSound             = 761
	shearSoundDelay        = 10
	theThingShearSound     = 760
	theThingEscapeSound    = 686

	// Shearing: the wool, its message and the sheared
	// sheep come two ticks after the animation; The
	// Thing rears up a tick after it and gets away on
	// the third. Wool regrows after 50 ticks, 100 in
	// Zanaris, where a quarter of attempts fail.
	shearDelayTicks        = 2
	theThingRearTicks      = 1
	theThingEscapeTicks    = 3
	woolRegrowTicks        = 50
	zanarisWoolRegrowTicks = 100
	zanarisEscapeChance    = 0.25

	sheepCraftingXP = 150
	sheepCoins      = 60
	sheepJingle     = 154

	sheepSawThingAttribute      = "sheep-shearer:saw-thing"
	sheepFinalDeliveryAttribute = "sheep-shearer:final-delivery"

	sheepSpeedrunningStepID  = "br3A1e"
	sheepAlreadyWoolStepID   = "JlC38d"
	sheepNoShearsStepID      = "HK3p0J"
	sheepNoShearsStepID2     = "nCewYx"
	sheepHasShearsStepID     = "4-ne12"
	sheepHasShearsStepID2    = "MKY9UA"
	sheepGiveShearsStepID    = "H9GkGT"
	sheepStart20BallsStepID  = "MW-4c0"
	sheepFinishingUpStepID   = "l--V3R"
	sheepHandingInStepID     = "XaM2d6"
	sheepAfterThingStepID    = "0OkI2g"
	sheepWheelIconStepID     = "xlDu6G"
	sheepWheelReminderStepID = "ooEaXS"
	sheepFinishHandoverStep  = "sheep-shearer:finish-handover"

	sheepPageFred          = "Fred the Farmer"
	sheepPageQuest         = "Sheep Shearer"
	sheepVariantStarting   = "starting-off"
	sheepVariantAfter      = "after-sheep-shearer"
	sheepVariantFinishing  = "finishing-up"
	sheepVariantAfterThing = "after-interacting-with-the-the-thing"
	sheepVariantHandingIn  = "handing-in-any-balls-of-wool"
	sheepVariantWithWool   = "starting-off-with-regular-wool"
	sheepVariantBeforeDel  = "starting-off-before-delivering-any-balls-of-wool"

	sheepOptionShearing = "I need to talk to you about shearing these sheep!"
	sheepOptionThing    = "Fred! Fred! I've seen The Thing!"
	sheepStartHook      = "quest:sheep-shearer:start"
	sheepStartMessage   = "You've started a new quest: <col=081190>Sheep Shearer</col>"
)

// shearedSheepByID maps each shearable sheep to the
// sheared npc of the same wool colour (the cache
// gamevals' matching SHEEPUNSHEERED/SHEEPSHEERED names).
var shearedSheepByID = map[int]int{
	2693: 1178, // SHEEP_18 -> SHEEP_2
	2694: 1299, // SHEEP_19 -> SHEEP_4
	2695: 1300, // SHEEP_20 -> SHEEP_9
	2696: 1301, // SHEEP_21 -> SHEEP_10
	2697: 1302, // SHEEP_BALD_BLACK_HEAD -> SHEEP_11
	2698: 1303, // SHEEP_3 -> SHEEP_12
	2699: 1304, // SHEEP_BALD_WHITE_HEAD -> SHEEP_13
	2786: 1308, // SHEEP_5 -> SHEEP_14
	2787: 1309, // SHEEP_6 -> SHEEP_15
	2788: 2691, // SHEEP_7 -> SHEEP_16
	2789: 2692, // SHEEP_8 -> SHEEP_17
}

// zanarisShearedSheepByID maps Zanaris' sheep (no Shear
// option, shears only) to fairy_sheepsheered.
var zanarisShearedSheepByID = map[int]int{
	5843: 5845, // SHEEP_25 -> SHEEP_27
	5844: 5845, // SHEEP_26 -> SHEEP_27
}

const zanarisShearedSheepID = 5845 // SHEEP_27

// sheepShearer is the Sheep Shearer content state.
type sheepShearer struct {
	rt           *runtime
	quest        *Quest
	pendingStart map[*game.Player]bool
	// shearsHandedOut: players Fred handed shears to in
	// this talk; the shears they now hold are not
	// "already" theirs.
	shearsHandedOut map[*game.Player]bool
	shornSheep      map[*game.NPC]bool
	randFloat       func() float64
}

func sheepDelivered(stage int) int {
	if stage <= sheepStageStarted {
		return 0
	}
	if stage >= sheepStageComplete {
		return sheepTotalBalls
	}
	return stage - sheepStageStarted
}

func sheepRemaining(stage int) int { return sheepTotalBalls - sheepDelivered(stage) }

func sheepWoolBalls(p *game.Player) int {
	if inv := p.Inventory(); inv != nil {
		return inv.GetAmount(ballOfWoolItemID)
	}
	return 0
}

func sheepHasShears(p *game.Player) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(shearsItemID) > 0
}

func sheepSawThing(p *game.Player) bool {
	seen, _ := p.GetAttribute(sheepSawThingAttribute).(bool)
	return seen
}

func sheepFinalDelivery(p *game.Player) bool {
	final, _ := p.GetAttribute(sheepFinalDeliveryAttribute).(bool)
	return final
}

// scheduleLater runs fn after ticks on the quest task
// manager (TS CountdownTask); with no manager installed
// it runs now, the showCompletedScroll fallback.
func scheduleLater(rt *runtime, ticks int, fn func()) {
	if tm := rt.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
			fn()
			return true
		}))
		return
	}
	fn()
}

// sheepJournal renders the journal lines by stage
// (buildJournal).
func sheepJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= sheepStageComplete {
		return []string{
			"<str>I have spoken to Fred the Farmer.</str>",
			"<str>I have collected twenty balls of wool and</str>",
			"<str>given them to him.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= sheepStageStarted {
		remaining := sheepRemaining(stage)
		balls := "balls"
		if remaining == 1 {
			balls = "ball"
		}
		return []string{
			"I have spoken to <col=800000>Fred the Farmer</col>.",
			"",
			"I need to collect " + strconv.Itoa(remaining) + " more",
			"<col=800000>" + balls + " of wool</col>.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Fred the Farmer</col> who lives",
		"<col=800000>north-west of Lumbridge</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// shearSheep yields one wool from a normal sheep
// (shearSheep).
func (s *sheepShearer) shearSheep(p *game.Player, npc *game.NPC, zanaris bool) {
	if npc == nil {
		return
	}
	if s.shornSheep[npc] {
		s.alreadyShorn(p, npc)
		return
	}
	if !sheepHasShears(p) {
		p.SendMessage("You need a set of shears to do this.")
		return
	}
	if inv := p.Inventory(); inv != nil && inv.IsFull() {
		p.SendMessage("You don't have enough inventory space to hold the wool.")
		return
	}
	s.shornSheep[npc] = true
	p.PerformAnimation(shearAnimation, 0)
	game.SendSoundEffect(p, shearSound, 1, shearSoundDelay, 1)
	scheduleLater(s.rt, shearDelayTicks, func() { s.finishShearing(p, npc, zanaris) })
}

func (s *sheepShearer) finishShearing(p *game.Player, npc *game.NPC, zanaris bool) {
	if !p.IsRegistered() || !npc.IsRegistered() {
		delete(s.shornSheep, npc)
		return
	}
	if zanaris && s.randFloat() < zanarisEscapeChance {
		delete(s.shornSheep, npc)
		p.SendMessage("The sheep manages to get away from you!")
		return
	}
	inv := p.Inventory()
	if inv == nil || inv.IsFull() {
		delete(s.shornSheep, npc)
		p.SendMessage("You don't have enough inventory space to hold the wool.")
		return
	}
	inv.Adds(woolItemID, 1)
	p.SendMessage("You get some wool.")
	baseID := npc.ID
	shearedID := -1
	if zanaris {
		if id, ok := zanarisShearedSheepByID[baseID]; ok {
			shearedID = id
		}
	} else if id, ok := shearedSheepByID[baseID]; ok {
		shearedID = id
	}
	npc.SetNpcTransformationID(shearedID)
	regrow := woolRegrowTicks
	if zanaris {
		regrow = zanarisWoolRegrowTicks
	}
	scheduleLater(s.rt, regrow, func() {
		delete(s.shornSheep, npc)
		if npc.IsRegistered() {
			npc.SetNpcTransformationID(-1)
		}
	})
}

// alreadyShorn is shears on a sheep with no wool yet.
func (s *sheepShearer) alreadyShorn(p *game.Player, npc *game.NPC) {
	p.SendMessage("This sheep has already been shorn.")
	npc.ForceChat("Baa!")
}

// shearStrangeSheep shears "The Thing": it escapes and,
// once the quest is underway, flags it seen.
func (s *sheepShearer) shearStrangeSheep(p *game.Player, npc *game.NPC) {
	if !sheepHasShears(p) {
		p.SendMessage("You need a pair of shears to shear the sheep.")
		return
	}
	p.PerformAnimation(shearAnimation, 0)
	game.SendSoundEffect(p, theThingShearSound, 1, 0, 1)
	if npc != nil {
		scheduleLater(s.rt, theThingRearTicks, func() {
			npc.PerformAnimation(theThingShearAnimation, 0)
			if p.IsRegistered() {
				game.SendSoundEffect(p, theThingEscapeSound, 1, 0, 1)
			}
		})
	}
	scheduleLater(s.rt, theThingEscapeTicks, func() { s.theThingEscapes(p) })
}

func (s *sheepShearer) theThingEscapes(p *game.Player) {
	if !p.IsRegistered() {
		return
	}
	p.SendMessage("The... whatever it is... manages to get away from you!")
	stage := s.quest.GetStage(p)
	if stage >= sheepStageStarted && stage < sheepStageComplete {
		p.SetAttribute(sheepSawThingAttribute, true)
	}
}

// removeWoolBalls removes up to quantity balls of wool
// and returns how many were taken.
func sheepRemoveWoolBalls(p *game.Player, quantity int) int {
	removed := min(max(sheepWoolBalls(p), 0), quantity)
	if removed > 0 {
		if inv := p.Inventory(); inv != nil {
			inv.DeleteNumber(ballOfWoolItemID, removed)
		}
	}
	return removed
}

// sheepReward grants the completion reward: 60 coins +
// 150 Crafting XP (reward).
func sheepReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, sheepCoins)
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillCrafting, sheepCraftingXP)
	}
}

// selectVariant picks Fred's conversation by stage and
// inventory (selectVariant).
func (s *sheepShearer) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != fredNPCID {
		return nil
	}
	player := ctx.Player
	delete(s.shearsHandedOut, player)
	stage := s.quest.GetStage(player)
	if stage >= sheepStageComplete {
		return plugins.DialogueVariantOnPage(sheepPageFred, sheepVariantAfter)
	}
	if stage >= sheepStageStarted {
		remaining := sheepRemaining(stage)
		carried := sheepWoolBalls(player)
		if sheepFinalDelivery(player) {
			return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantFinishing)
		}
		if carried >= remaining {
			return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantFinishing)
		}
		if sheepSawThing(player) {
			return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantAfterThing)
		}
		if carried > 0 {
			return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantHandingIn)
		}
		if inv := player.Inventory(); inv != nil && inv.GetAmount(woolItemID) > 0 {
			return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantWithWool)
		}
		return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantBeforeDel)
	}
	return plugins.DialogueVariantOnPage(sheepPageQuest, sheepVariantStarting)
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (s *sheepShearer) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != fredNPCID {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case event.StepID == sheepSpeedrunningStepID || strings.Contains(value, "quest speedrunning"):
		return answer(false)
	case event.StepID == sheepAlreadyWoolStepID || strings.Contains(value, "already has 20 balls of wool"):
		return answer(sheepWoolBalls(player) >= sheepTotalBalls)
	case event.StepID == sheepNoShearsStepID || event.StepID == sheepNoShearsStepID2:
		return answer(!sheepHasShears(player))
	case event.StepID == sheepHasShearsStepID:
		// The no-shears hand-out continues to "Do you
		// know how to spin wool?"; the transcript
		// evaluates the has-shears branch after it, when
		// the new shears would otherwise count.
		return answer(sheepHasShears(player) && !s.shearsHandedOut[player])
	case event.StepID == sheepHasShearsStepID2:
		return answer(sheepHasShears(player))
	case strings.Contains(value, "doesn't have shears") || strings.Contains(value, "does not have shears"):
		return answer(!sheepHasShears(player))
	case strings.Contains(value, "has shears"):
		return answer(sheepHasShears(player))
	case strings.Contains(value, "interacted with the thing"):
		return answer(sheepSawThing(player))
	}
	return nil
}

// handleLine commits the quest start and fills the
// remaining-wool placeholders (updateDialogueLine).
func (s *sheepShearer) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != fredNPCID {
		return
	}
	player := event.Player
	if event.Text == "Yes, okay. I can do that." && s.pendingStart[player] {
		event.After = func() {
			delete(s.pendingStart, player)
			if s.quest.GetStage(player) != 0 {
				return
			}
			// Fred's start gives shears unless the
			// player already has them or has all 20
			// balls. Do not commit the start when that
			// handout cannot fit.
			if inv := player.Inventory(); !sheepHasShears(player) &&
				sheepWoolBalls(player) < sheepTotalBalls && inv != nil && inv.IsFull() {
				inv.Full()
				return
			}
			s.quest.SetStage(player, sheepStageStarted)
			player.SendMessage(sheepStartMessage)
		}
	}
	remaining := sheepRemaining(s.quest.GetStage(player))
	balls := "balls"
	if remaining == 1 {
		balls = "ball"
	}
	event.Text = strings.ReplaceAll(event.Text, "20 more balls of wool",
		strconv.Itoa(remaining)+" more "+balls+" of wool")
	event.Text = strings.ReplaceAll(event.Text, "[1-19]", strconv.Itoa(remaining))
	event.Text = strings.ReplaceAll(event.Text, "[#]", strconv.Itoa(remaining))
}

// handleAction runs the shears hand-out, the spinning
// wheel icon, and the wool hand-ins (handleDialogueAction).
func (s *sheepShearer) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != fredNPCID {
		return
	}
	player := event.Player
	switch event.StepID {
	case sheepGiveShearsStepID: // "Fred gives you a set of sharp shears."
		inv := player.Inventory()
		if !sheepHasShears(player) && inv != nil && inv.IsFull() {
			player.SendMessage("You need a free inventory slot for the shears.")
			event.Handled = true
			event.End = true
			return
		}
		if !sheepHasShears(player) && inv != nil {
			inv.Adds(shearsItemID, 1)
			s.shearsHandedOut[player] = true
		}
		event.Box = &game.NpcDialogueBox{Items: []int{shearsItemID}}
		// Leave unhandled so the message still shows.
	case sheepWheelIconStepID, sheepWheelReminderStepID:
		event.Box = &game.NpcDialogueBox{Items: []int{spinningWheelIconItemID}}
	case sheepFinishHandoverStep:
		if sheepFinalDelivery(player) {
			event.Handled = true
			return
		}
		remaining := sheepRemaining(s.quest.GetStage(player))
		if sheepWoolBalls(player) < remaining || s.quest.IsComplete(player) {
			event.Handled = true
			event.End = true
			return
		}
		// Live takes the wool with the reward, on the
		// last page, not at this box.
		player.SetAttribute(sheepFinalDeliveryAttribute, true)
		// After earlier deliveries, live goes from
		// "Give 'em here then." straight to "That's the
		// last of them." with no box. The start-with-20
		// branch keeps it.
		if s.quest.GetStage(player) > sheepStageStarted {
			event.Handled = true
			return
		}
		if remaining == 1 {
			event.Text = "You give Fred a ball of wool."
		} else {
			event.Text = "You give Fred " + strconv.Itoa(remaining) + " balls of wool."
		}
		event.Box = &game.NpcDialogueBox{Statement: true}
	case sheepStart20BallsStepID, sheepFinishingUpStepID:
		if sheepFinalDelivery(player) {
			player.SetAttribute(sheepFinalDeliveryAttribute, false)
			remaining := sheepRemaining(s.quest.GetStage(player))
			if sheepWoolBalls(player) >= remaining {
				sheepRemoveWoolBalls(player, remaining)
				s.quest.Complete(player, CompleteOptions{})
			}
		}
		event.Handled = true
		event.End = true
	case sheepHandingInStepID, sheepAfterThingStepID:
		stage := s.quest.GetStage(player)
		handIn := min(sheepWoolBalls(player), sheepRemaining(stage))
		removed := sheepRemoveWoolBalls(player, handIn)
		if removed > 0 {
			s.quest.SetStage(player, stage+removed)
		}
		if removed == 1 {
			event.Text = "You give Fred a ball of wool."
		} else {
			event.Text = "You give Fred " + strconv.Itoa(removed) + " balls of wool."
		}
		if removed > 0 {
			event.Box = &game.NpcDialogueBox{Statement: true}
		} else {
			event.Handled = true
		}
		event.End = false
	}
}

// routeShearingChoice routes Fred's shearing menu
// option into the wool talk that fits the inventory
// (routeShearingChoice). After The Thing, Fred's menu
// leads there; with no balls to hand in, live plays the
// wool-only or empty-handed conversation, not the
// hand-in.
func (s *sheepShearer) routeShearingChoice(payload any) {
	choice, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || choice == nil || choice.Player == nil || choice.NPCID != fredNPCID ||
		choice.Option != sheepOptionShearing {
		return
	}
	player := choice.Player
	stage := s.quest.GetStage(player)
	if stage < sheepStageStarted || stage >= sheepStageComplete || sheepWoolBalls(player) > 0 {
		return
	}
	variant := sheepVariantBeforeDel
	if inv := player.Inventory(); inv != nil && inv.GetAmount(woolItemID) > 0 {
		variant = sheepVariantWithWool
	}
	// Drop the variant's opening "What are you doing on
	// my land?"; the menu already followed it.
	if s.rt.startTranscriptSelect(player, fredNPCID, sheepPageQuest, variant, choice.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) == 0 {
				return steps
			}
			return steps[1:]
		}) {
		choice.End = true
	}
}

// skipUnmetThingOption skips the finishing-up menu's
// Thing option for players who never met it
// (skipUnmetThingOption): without it, the player goes
// straight into the shearing talk.
func (s *sheepShearer) skipUnmetThingOption(payload any) {
	notice, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || notice == nil || notice.Player == nil || notice.NPCID != fredNPCID || notice.Handled {
		return
	}
	player := notice.Player
	stage := s.quest.GetStage(player)
	if stage < sheepStageStarted || stage >= sheepStageComplete || sheepSawThing(player) {
		return
	}
	var shearing *definition.DialogueOptionStep
	hasThing := false
	for i := range notice.Options {
		switch notice.Options[i].Text {
		case sheepOptionShearing:
			shearing = &notice.Options[i]
		case sheepOptionThing:
			hasThing = true
		}
	}
	if shearing == nil || !hasThing {
		return
	}
	steps := shearing.Steps
	if s.rt.startTranscriptSelect(player, fredNPCID, sheepPageQuest, sheepVariantFinishing, nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return steps }) {
		notice.Handled = true
	}
}

// handleStartHook records the accepted start.
func (s *sheepShearer) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != fredNPCID || event.Hook != sheepStartHook ||
		s.quest.GetStage(event.Player) >= sheepStageStarted {
		return
	}
	s.pendingStart[event.Player] = true
}

// handleShearOption is the Shear menu option on sheep
// (handleNpcInteraction).
func (s *sheepShearer) handleShearOption(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !strings.EqualFold(event.Action, "shear") {
		return false
	}
	if event.NpcID == strangeSheepNPCID {
		s.shearStrangeSheep(event.Player, event.NPC)
		return true
	}
	if _, ok := shearedSheepByID[event.NpcID]; ok {
		s.shearSheep(event.Player, event.NPC, false)
		return true
	}
	return false
}

// handleItemOnNpc is shears used on a sheep.
func (s *sheepShearer) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != shearsItemID {
		return
	}
	npcID := event.NpcID
	if npcID == strangeSheepNPCID {
		s.shearStrangeSheep(event.Player, event.Target)
		event.Handled = true
		return
	}
	if _, ok := shearedSheepByID[npcID]; ok {
		s.shearSheep(event.Player, event.Target, false)
		event.Handled = true
		return
	}
	if _, ok := zanarisShearedSheepByID[npcID]; ok {
		s.shearSheep(event.Player, event.Target, true)
		event.Handled = true
		return
	}
	if event.Target == nil {
		return
	}
	for _, shearedID := range shearedSheepByID {
		if shearedID == npcID {
			s.alreadyShorn(event.Player, event.Target)
			event.Handled = true
			return
		}
	}
	if npcID == zanarisShearedSheepID {
		s.alreadyShorn(event.Player, event.Target)
		event.Handled = true
	}
}

// registerSheepShearer registers Sheep Shearer and its
// hooks (registerSheepShearerQuest).
func registerSheepShearer(rt *runtime, api *plugins.Api) *sheepShearer {
	jingle := sheepJingle
	scrollItem := shearsItemID
	s := &sheepShearer{
		rt:              rt,
		pendingStart:    make(map[*game.Player]bool),
		shearsHandedOut: make(map[*game.Player]bool),
		shornSheep:      make(map[*game.NPC]bool),
		randFloat:       rand.Float64,
	}
	s.quest = rt.registerQuest(api, QuestDef{
		Key:                "sheep_shearer",
		Name:               "Sheep Shearer",
		VarpID:             sheepVarp,
		HasVarp:            true,
		StartedValue:       intPtr(sheepStageStarted),
		CompletionValue:    intPtr(sheepStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillCrafting, Amount: sheepCraftingXP, Label: "Crafting"}},
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "60 Coins",
		BuildJournal:       sheepJournal,
		OnReward:           sheepReward,
	})
	api.PersistAttribute(sheepSawThingAttribute, false)
	api.PersistAttribute(sheepFinalDeliveryAttribute, false)
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", s.handleLine)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", s.routeShearingChoice)
	api.OnCustomEvent("npc-dialogue:menu", s.skipUnmetThingOption)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Shear": s.handleShearOption,
	})
	api.OnItemOnNpc(s.handleItemOnNpc, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	return s
}
