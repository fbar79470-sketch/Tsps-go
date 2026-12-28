package tearsofguthix

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Juna after the quest: her transcript words, with this file
// answering the conditions and running the stage directions.
// Entry needs the quest, empty hands, a week since the last
// drink (from the start of the 7th day) and either a quest
// point or 100,000 XP gained since entering then; the first
// visit is free. Right-click "Story" goes straight to her
// verdict, and is only on her multiloc once the quest is
// done (varbit 451).
//
// The transcript's own step ids name the branches: they are
// stable across dumps of the page.

const (
	junaLocName           = "<col=ffff00>Juna</col>"
	questCompleteVarbit   = 451
	questCompleteValue    = 2
	storiesVarbit         = 452 // tog_juna_stories, 0-3
	storiesAttribute      = "tears-of-guthix:stories"
	remindersAttribute    = "tears-of-guthix:reminders"
	lastReminderAttribute = "tears-of-guthix:last-reminder"
	// viaStoryAttribute is set while a conversation came from
	// right-click "Story" rather than Talk-to.
	viaStoryAttribute = "tears-of-guthix:via-story"

	cooldownDays       = 7
	xpSinceLastVisit   = 100000
	guthixianIconID    = 24217 // ItemIdentifiers.GUTHIXIAN_ICON
	standardVariant    = "standard-dialogue"
	inCaveVariant      = "standard-dialogue-talking-to-juna-while-collecting-tears"
	storyInCaveVariant = "right-click-story-option-story-option-while-collecting-tears"

	stepHands              = "xVIAF8"
	stepNoAdventuresTalk   = "PlgV_M"
	stepTooSoon            = "ZcrLIs"
	stepNoAdventuresStory  = "gbeW2g"
	stepNoAdventuresTooOld = "OHiPEk"
	stepEligible           = "xCJjUs"
	stepSailingEmbargo     = "FM5Dok"
	stepEnter              = "1SFGWK"
	stepLeave              = "2mFJse"
	stepFirstStory         = "ucFMWH"
	stepHasIcon            = "AsLW9B"

	okayOption         = "Okay..."
	newStoryOption     = "Tell me a new story."
	remindersOnOption  = "I'd like to receive messages prompting me to return here."
	remindersOffOption = "I don't want any messages reminding me to return here."
)

// notEnoughXPSteps are the "[experience due]" message steps.
var notEnoughXPSteps = map[string]bool{"mr8z1y": true, "Y7mXMq": true, "3rfO2n": true}

func questDone(p *game.Player) bool {
	snd := senderOf(p)
	return snd != nil && snd.GetVarbit(questCompleteVarbit) >= questCompleteValue
}

func stories(p *game.Player) int { return attrNumber(p, storiesAttribute) }

type eligibility struct {
	daysLeft   int
	adventures bool
	xpDue      int
}

// eligibilityOf is what Juna weighs: days to wait and XP
// still due since the last visit.
func (s *state) eligibilityOf(p *game.Player) eligibility {
	last, ok := p.GetAttribute(lastVisitAttribute).(map[string]any)
	if !ok {
		return eligibility{daysLeft: 0, adventures: true, xpDue: 0}
	}
	day, _ := attrInt(last["day"])
	lastQP, _ := attrInt(last["questPoints"])
	lastXP, _ := attrInt(last["totalXp"])
	daysLeft := max(0, cooldownDays-int(s.today()-int64(day)))
	gained := totalXP(p) - lastXP
	adventures := questPoints(p) > lastQP || gained >= xpSinceLastVisit
	return eligibility{
		daysLeft:   daysLeft,
		adventures: adventures,
		xpDue:      max(0, xpSinceLastVisit-gained),
	}
}

func emptyHands(p *game.Player) bool {
	equipment := p.Equipment()
	if equipment == nil {
		return true
	}
	return equipment.ItemAt(game.WeaponSlot).ID() == -1 &&
		equipment.ItemAt(game.ShieldSlot).ID() == -1
}

// --- Variant and conditions

func (s *state) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != junaNPCID {
		return nil
	}
	// Death to the Dorgeshuun's own collecting run has its own
	// words for Juna.
	if s.isQuestRun(ctx.Player) {
		return nil
	}
	if s.isPlaying(ctx.Player) {
		return plugins.DialogueVariant(inCaveVariant)
	}
	return nil
}

func boolPtr(v bool) *bool { return &v }

func (s *state) answerCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil || e.NpcID != junaNPCID || !questDone(e.Player) {
		return nil
	}
	p := e.Player
	viaStory, _ := p.GetAttribute(viaStoryAttribute).(bool)
	elig := s.eligibilityOf(p)
	switch e.StepID {
	case stepHands:
		return boolPtr(!emptyHands(p))
	case stepNoAdventuresTalk:
		return boolPtr(!viaStory && !elig.adventures)
	case stepTooSoon:
		return boolPtr(elig.adventures && elig.daysLeft > 0)
	case stepNoAdventuresStory:
		return boolPtr(!elig.adventures && elig.daysLeft == 0)
	case stepNoAdventuresTooOld:
		return boolPtr(!elig.adventures && elig.daysLeft > 0)
	case stepEligible:
		return boolPtr(elig.adventures && elig.daysLeft == 0)
	case stepSailingEmbargo:
		return boolPtr(false)
	case stepHasIcon:
		return boolPtr(p.Inventory() != nil && p.Inventory().Contains(guthixianIconID))
	}
	return s.answerProse(p, e.Text)
}

var (
	storyNeverPattern  = regexp.MustCompile(`has not asked Juna to tell them a story before`)
	storyOncePattern   = regexp.MustCompile(`tell them a story once before`)
	storyTwicePattern  = regexp.MustCompile(`tell them a new story twice before`)
	storyThricePattern = regexp.MustCompile(`tell them a new story thrice before`)
	remindersOffPat    = regexp.MustCompile(`turned off the weekly reminders`)
	remindersOnPat     = regexp.MustCompile(`turned on the weekly reminders`)
)

// answerProse: her own stories ("asked ... once before") and
// the reminder toggle.
func (s *state) answerProse(p *game.Player, text string) *bool {
	told := stories(p)
	switch {
	case storyNeverPattern.MatchString(text):
		return boolPtr(told == 0)
	case storyOncePattern.MatchString(text):
		return boolPtr(told == 1)
	case storyTwicePattern.MatchString(text):
		return boolPtr(told == 2)
	case storyThricePattern.MatchString(text):
		return boolPtr(told >= 3)
	}
	reminders, _ := p.GetAttribute(remindersAttribute).(bool)
	switch {
	case remindersOffPat.MatchString(text):
		return boolPtr(!reminders)
	case remindersOnPat.MatchString(text):
		return boolPtr(reminders)
	}
	return nil
}

// --- What the conversation does

func setStories(p *game.Player, count int) {
	p.SetAttribute(storiesAttribute, count)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(storiesVarbit, count)
	}
}

func (s *state) onChoice(payload any) {
	e, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || e == nil || e.NPCID != junaNPCID || e.Player == nil {
		return
	}
	switch e.Option {
	case okayOption:
		e.Player.SetAttribute(viaStoryAttribute, false)
	case newStoryOption:
		setStories(e.Player, min(3, stories(e.Player)+1))
	case remindersOnOption:
		e.Player.SetAttribute(remindersAttribute, true)
	case remindersOffOption:
		e.Player.SetAttribute(remindersAttribute, false)
	}
}

func (s *state) onConditionChosen(payload any) {
	e, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || e == nil || e.Player == nil {
		return
	}
	if e.NPCID == junaNPCID && e.StepID == stepFirstStory && stories(e.Player) == 0 {
		setStories(e.Player, 1)
	}
}

func (s *state) onAction(payload any) {
	e, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || e == nil || e.NPCID != junaNPCID || e.Player == nil {
		return
	}
	p := e.Player
	switch {
	case e.StepID == stepEnter:
		e.Handled = true
		e.End = true
		elig := s.eligibilityOf(p)
		if s.isPlaying(p) {
			return
		}
		if !questDone(p) || elig.daysLeft > 0 || !elig.adventures {
			p.SendMessage("You are not yet eligible to collect the Tears of Guthix.")
			return
		}
		if !emptyHands(p) {
			p.SendMessage("You must have both hands free to hold the bowl.")
			return
		}
		s.enter(p, Options{})
	case e.StepID == stepLeave:
		s.finish(p)
		e.Handled = true
		e.End = true
	case notEnoughXPSteps[e.StepID]:
		elig := s.eligibilityOf(p)
		p.SendMessage(strings.Replace(e.Text, "[experience due]",
			formatThousands(elig.xpDue), 1))
		e.Handled = true
	}
}

// fillLine: "Come back [tomorrow/in [amount] days]."
func (s *state) fillLine(payload any) {
	e, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || e == nil || e.NPCID != junaNPCID || e.Player == nil {
		return
	}
	if !strings.Contains(e.Text, "[tomorrow/in [amount] days]") {
		return
	}
	daysLeft := s.eligibilityOf(e.Player).daysLeft
	when := fmt.Sprintf("in %d days", daysLeft)
	if daysLeft == 1 {
		when = "tomorrow"
	}
	e.Text = strings.Replace(e.Text, "[tomorrow/in [amount] days]", when, 1)
}

func formatThousands(n int) string {
	text := fmt.Sprintf("%d", n)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	out := strings.Join(parts, ",")
	if negative {
		return "-" + out
	}
	return out
}

// --- Right-click Story

// verdictSteps is the verdict half of "Okay...": every
// condition after the stories are told.
func verdictSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text != okayOption {
				continue
			}
			var out []definition.DialogueStep
			for _, nested := range option.Steps {
				if nested.Type == "condition" {
					out = append(out, nested)
				}
			}
			return out
		}
		return nil
	}
	return nil
}

func (s *state) tellStory(e *plugins.ObjectInteractionEvent) bool {
	p := e.Player
	if p == nil {
		return true
	}
	if s.isPlaying(p) {
		s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
			Player: p, NPCID: junaNPCID, HasNPCID: true,
			DefinitionName: "Juna", DefinitionID: junaNPCID,
			Variant: storyInCaveVariant, HasVariant: true,
		})
		return true
	}
	p.SetAttribute(viaStoryAttribute, true)
	s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player: p, NPCID: junaNPCID, HasNPCID: true,
		DefinitionName: "Juna", DefinitionID: junaNPCID,
		Variant: standardVariant, HasVariant: true,
		Select: verdictSteps,
	})
	return true
}

func (s *state) junaLogin(p *game.Player) {
	if p == nil {
		return
	}
	if stories(p) > 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(storiesVarbit, stories(p))
		}
	}
	reminders, _ := p.GetAttribute(remindersAttribute).(bool)
	lastReminder, _ := attrInt(p.GetAttribute(lastReminderAttribute))
	if !questDone(p) || !reminders || int64(lastReminder) == s.today() {
		return
	}
	elig := s.eligibilityOf(p)
	if elig.daysLeft > 0 || !elig.adventures {
		return
	}
	p.SendMessage("You are eligible to drink from the Tears of Guthix.")
	p.SetAttribute(lastReminderAttribute, s.today())
}

// journal answers "tears-of-guthix:journal" {player, lines}
// for the quest journal's post-quest lines.
func (s *state) journal(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	lines, _ := request["lines"].([]string)
	elig := s.eligibilityOf(p)
	if elig.daysLeft == 0 && elig.adventures {
		request["lines"] = append(lines, "I am eligible to collect the Tears of Guthix again.")
		return
	}
	if elig.daysLeft > 0 {
		unit := "days"
		if elig.daysLeft == 1 {
			unit = "day"
		}
		lines = append(lines, fmt.Sprintf("I can collect the Tears again in %d %s.", elig.daysLeft, unit))
	}
	if !elig.adventures {
		lines = append(lines, fmt.Sprintf(
			"I must gain 1 Quest Point or %s XP before my next visit.", formatThousands(elig.xpDue)))
	}
	request["lines"] = lines
}
