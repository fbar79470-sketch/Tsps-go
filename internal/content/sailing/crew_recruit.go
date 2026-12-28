package sailing

// Recruiting crewmates through their Wiki transcripts
// (crew/Recruit.Crew.js): the variant each crewmate plays,
// the transcript's prose conditions (levels, quests, a free
// crew slot, a ghostspeak amulet) and its recruit messages,
// which run the recruitment as live does: the met varbit as
// the offer is reached; then after the crewmate's last line
// the unlocked varbit, "You have recruited X as a crew
// member." (highlighted green), the crew slot, and a
// message box over a fade while the crewmate leaves their
// recruit spot. With no crew slot free they depart for the
// Pandemonium instead.

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Recruit.Crew.js:11-17.
var (
	crewRecruitedPattern     = regexp.MustCompile(`^You recruit (.+?) as a crew member\.(?: (?:He|She) (heads off in search of your boat|departs for the Pandemonium)\.)?$`)
	crewHaveRecruitedPattern = regexp.MustCompile(`^You have recruited .+ as a crew member\.$`)
	crewPronounPattern       = regexp.MustCompile(`\. (He|She) `)
)

const (
	crewRecruitLeaveTicks = 3  // Recruit.Crew.js:14
	crewRecruitFadeTicks  = 4  // Recruit.Crew.js:15
	crewRecruitFadeCycles = 50 // Recruit.Crew.js:16
)

// crewAt is the crewmate a dialogue is with and where they
// are: recruit spot, Pandemonium or dock
// (Recruit.Crew.js:26-31). A ship form is not a dialogue.
func (s *shared) crewAt(p *game.Player, npcID int) (*CrewRow, string) {
	crew, at := s.crewByNPC(npcID)
	if crew == nil || at == "ship" || at == "cargo" {
		return nil, ""
	}
	if at != "world" {
		return crew, at
	}
	if s.crewIsRecruited(p, crew.ID) {
		return crew, "pandemonium"
	}
	return crew, "recruit"
}

// crewRuleMatches matches a variant rule against the facts
// (Recruit.Crew.js:33-45). The transcribed rule keeps
// recruited/met/quests as plain bools: upstream only ever
// sets them true (an absent key is unconstrained), so a
// true rule value requires the fact, and false is
// unconstrained; pandemonium/ghostspeak/sailing40 are
// pointers where an explicit false is a real condition.
func (s *shared) crewRuleMatches(p *game.Player, crew *CrewRow, at string, rule CrewVariantRow) bool {
	if rule.At != "" && rule.At != at {
		return false
	}
	if rule.Recruited && !s.crewIsRecruited(p, crew.ID) {
		return false
	}
	if rule.Met && !s.crewHasMet(p, crew.ID) {
		return false
	}
	if rule.Quests {
		for _, key := range crewQuestRequirements[crew.ID] {
			if !s.crewQuestComplete(p, key) {
				return false
			}
		}
	}
	if rule.Pandemonium != nil && *rule.Pandemonium != s.crewPandemoniumDone(p) {
		return false
	}
	if rule.Sailing40 != nil && *rule.Sailing40 != (sailingLevel(p) >= 40) {
		return false
	}
	if rule.Ghostspeak != nil && *rule.Ghostspeak != s.crewHearsGhosts(p) {
		return false
	}
	return true
}

// crewSelectVariant picks which transcript variant a
// crewmate plays (Recruit.Crew.js:47-54), first match.
func (s *shared) crewSelectVariant(p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	crew, at := s.crewAt(p, npcID)
	if crew == nil {
		return nil
	}
	for _, rule := range crew.Variants {
		if !s.crewRuleMatches(p, crew, at, rule) {
			continue
		}
		page := rule.Page
		if page == "" {
			page = crew.Page
		}
		return plugins.DialogueVariantOnPage(page, rule.Variant)
	}
	return nil
}

var (
	crewNegativePattern   = regexp.MustCompile(`\b(not|without|before|under|less than|doesn't)\b`)
	crewFullPattern       = regexp.MustCompile(`crew is full|crew slot|space in their crew`)
	crewFullNegPattern    = regexp.MustCompile(`full|does not have`)
	crewLevelPattern      = regexp.MustCompile(`(\d+)\s*sailing|sailing level is (?:under|at least) (\d+)`)
	crewGhostspeakPattern = regexp.MustCompile(`ghostspeak`)
	crewCargoHoldPattern  = regexp.MustCompile(`cargo hold`)
	crewPandemoniumPat    = regexp.MustCompile(`pandemonium`)
)

// crewAnswerCondition answers a crewmate transcript's prose
// conditions (Recruit.Crew.js:56-82). A level of 40 is the
// crew management level (and reaching that offer is meeting
// them); the crewmate's own level stands for all their
// requirements.
func (s *shared) crewAnswerCondition(p *game.Player, npcID int, text string) *bool {
	crew, _ := s.crewAt(p, npcID)
	if crew == nil {
		return nil
	}
	condition := strings.ToLower(text)
	negative := crewNegativePattern.MatchString(condition)
	answer := func(value bool) *bool {
		if negative {
			value = !value
		}
		return &value
	}
	if crewFullPattern.MatchString(condition) {
		free := s.crewFreeSlot(p) >= 0
		value := free
		if crewFullNegPattern.MatchString(condition) {
			value = !free
		}
		return &value
	}
	if crewGhostspeakPattern.MatchString(condition) {
		return answer(s.crewHearsGhosts(p))
	}
	if crewCargoHoldPattern.MatchString(condition) {
		return nil
	}
	if level := crewLevelPattern.FindStringSubmatch(condition); level != nil {
		required, _ := strconv.Atoi(level[1])
		if level[1] == "" {
			required, _ = strconv.Atoi(level[2])
		}
		if required == 40 {
			if s.crewPandemoniumDone(p) {
				s.crewSetMet(p, crew.ID)
			}
			return answer(sailingLevel(p) >= 40)
		}
		return answer(s.crewMeetsRequirements(p, crew))
	}
	if crewPandemoniumPat.MatchString(condition) {
		return answer(s.crewPandemoniumDone(p))
	}
	return nil
}

// crewHighlightGreen colours a highlighted message by
// chatbox transparency (Recruit.Crew.js:19-22).
func (s *shared) crewHighlightGreen(p *game.Player, text string) string {
	colour := "06600c"
	if getVarbit(p, varbitChatboxTransparency) == 1 {
		colour = "229628"
	}
	return "<col=" + colour + ">" + text + "</col>"
}

// crewShowRecruitment shows the recruitment's message box
// over a fade: without "Click here to continue" while the
// crewmate leaves, then again with it as the screen fades
// back in (Recruit.Crew.js:84-100).
func (s *shared) crewShowRecruitment(p *game.Player, text string) {
	s.fade(p, true, crewRecruitFadeCycles, true)
	waiting := game.NewActionDialogue(0, game.DialogueActionFunc(func() {
		game.SendStatementDialogue(p, text, false)
	})).WithSelfAdvancing(true)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(waiting))
	s.crewCountdown(crewRecruitLeaveTicks, func() { s.crewSendVarbits(p) })
	s.crewCountdown(crewRecruitFadeTicks, func() {
		if p.GetDialogueManager().GetCurrent() != game.Dialogue(waiting) {
			return
		}
		s.fade(p, false, crewRecruitFadeCycles, true)
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
	})
}

// crewRecruitFromMessage runs a transcript's recruit
// message (Recruit.Crew.js:102-116): recruits the crewmate
// and shows it as live does. They take a free slot if there
// is one; the name is the one the message gives.
func (s *shared) crewRecruitFromMessage(event *game.NpcDialogueActionEvent, crew *CrewRow, match []string) {
	p := event.Player
	event.Handled = true
	if !s.crewMeetsRequirements(p, crew) {
		event.End = true
		return
	}
	name := match[1]
	slot := s.crewRecruit(p, crew, true)
	p.SendMessage(s.crewHighlightGreen(p, "You have recruited "+name+" as a crew member."))
	pronoun := ""
	if found := crewPronounPattern.FindStringSubmatch(event.Text); found != nil {
		pronoun = found[1]
	}
	destination := "departs for the Pandemonium"
	if slot >= 0 {
		destination = "heads off in search of your boat"
	}
	text := event.Text
	if pronoun != "" {
		text = "You recruit " + name + " as a crew member. " + pronoun + " " + destination + "."
	}
	s.crewShowRecruitment(p, text)
}

// crewStepKey identifies a transcript step for the skipped
// set. Upstream keys a WeakSet by step object identity
// (Recruit.Crew.js:118-127); Go steps are values, so the
// key is the step's anchor and text within its crewmate's
// page — the copies a below40 marker replays share the key
// with the originals, which the end step makes harmless
// (the originals sit after the end and never play).
func crewStepKey(crewID int, step definition.DialogueStep) string {
	return itoa(crewID) + "|" + step.ID + "|" + step.Type + "|" + step.Text + "|" + step.NPCText + "|" + step.PlayerText
}

// crewSkipAll marks a step and its nested steps skipped
// (Recruit.Crew.js:122-127).
func (s *shared) crewSkipAll(crewID int, steps []definition.DialogueStep) {
	for _, step := range steps {
		s.crewState.skipped[crewStepKey(crewID, step)] = true
		s.crewSkipAll(crewID, step.Steps)
		for _, option := range step.Options {
			s.crewSkipAll(crewID, option.Steps)
		}
	}
}

// crewResolveMarker resolves a Wiki-export marker
// (Recruit.Crew.js:129-140): play lets its steps play, skip
// (and an unlisted marker) drops them, below40 plays them
// and ends the conversation only before 40 Sailing.
func (s *shared) crewResolveMarker(event *game.NpcDialogueActionEvent, crew *CrewRow, marker string) {
	children := event.Step.Steps
	event.Handled = true
	if marker == "play" {
		return
	}
	s.crewSkipAll(crew.ID, children)
	if marker == "below40" && sailingLevel(event.Player) < 40 {
		steps := append([]definition.DialogueStep(nil), children...)
		steps = append(steps, definition.DialogueStep{Type: "end"})
		event.Steps = steps
	}
}

// crewOnLine drops a skipped step's speech line
// (Recruit.Crew.js:142-144).
func (s *shared) crewOnLine(event *game.NpcDialogueLineEvent) {
	crew, _ := s.crewAt(event.Player, event.NPCID)
	if crew == nil {
		return
	}
	if s.crewState.skipped[crewStepKey(crew.ID, event.Step)] {
		event.Skip = true
	}
}

// crewOnAction runs transcript steps for crewmates: the
// recruit messages and the export's markers
// (Recruit.Crew.js:146-162).
func (s *shared) crewOnAction(event *game.NpcDialogueActionEvent) {
	crew, _ := s.crewAt(event.Player, event.NPCID)
	if crew == nil {
		return
	}
	if s.crewState.skipped[crewStepKey(crew.ID, event.Step)] {
		event.Handled = true
		return
	}
	if event.Kind == "message" {
		if match := crewRecruitedPattern.FindStringSubmatch(event.Text); match != nil {
			s.crewRecruitFromMessage(event, crew, match)
			return
		}
		if crewHaveRecruitedPattern.MatchString(event.Text) {
			// Sent with the recruitment, highlighted.
			event.Handled = true
			event.End = true
			return
		}
	}
	if event.Step.Type != "missing" && event.Step.Type != "unavailable" {
		return
	}
	s.crewResolveMarker(event, crew, crew.Markers[event.StepID])
}

// registerCrewRecruit wires Recruit.Crew.js. The dialogue
// variant/condition hooks and the npc-dialogue events are
// shared with the Registrar and BankCargo units, dispatched
// in crew_dialogue.go.
func (s *shared) registerCrewRecruit() {
	s.registerCrewDialogue()
}
