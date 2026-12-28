package museum

// Orlando Smith's natural history quiz, ported from
// upstream world/museum/NaturalHistoryQuiz.Museum.js:
// 14 plaques in the museum basement, three questions
// each, 2 Kudos a finished case (28 in all), and 1,000
// Slayer and Hunter XP handed in to Orlando afterwards.
//
// The case table is transcribed in quiz_data.go. The
// interface, component, varbit, sequence, NPC and plaque
// ids upstream reads from gamevals resolve through the
// cache seam; without it the plaques and answer buttons
// fail closed, while Orlando's variant selection and the
// reward state still run off the persisted record.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const quizStateAttr = "museum:natural-history"

const (
	quizVariantIntro      = "before-starting-the-natural-history-quiz"
	quizVariantNotStarted = "after-accepting-to-help-with-the-natural-history-quiz-prior-to-correcting-any-display-cases"
	quizVariantWrong      = "after-accepting-to-help-with-the-natural-history-quiz-upon-selecting-an-incorrect-answer-at-a-display-case"
	quizVariantRight      = "after-accepting-to-help-with-the-natural-history-quiz-upon-selecting-a-correct-answer-at-a-display-case"
	quizVariantCaseDone   = "after-accepting-to-help-with-the-natural-history-quiz-after-correcting-any-display-case"
	quizVariantInProgress = "after-accepting-to-help-with-the-natural-history-quiz-talking-to-him-after-correcting-at-least-one-display-case"
	quizVariantHandIn     = "after-accepting-to-help-with-the-natural-history-quiz-talking-to-him-after-completing-the-display-cases"
	quizVariantFinished   = "talking-to-him-after-completing-the-natural-history-quiz"
)

// The hand-in variant's fifth step is the "chat to me
// boss" line; the reward follows it, as captured upstream.
const quizRewardLineIndex = 4

type quizModel struct {
	component string
	model     int
}

type quizQuestion struct {
	question string
	answers  [3]string
	correct  int
}

type quizCase struct {
	number    int
	plaque    string
	varbit    string
	title     string
	models    []quizModel
	questions []quizQuestion
}

// quizIDs is the gameval resolution of one quiz case set.
type quizIDs struct {
	interfaceID  int
	title        int
	number       int
	quizText     int
	question     int
	answers      [3]int
	agreedVarbit int
	rewardVarbit int
	ponder       int
	orlando      int
	plaqueIDs    map[int]*quizCase
	varbitIDs    map[string]int
	modelUIDs    map[string][]int
}

// The vm_natural_history model components recording 1723
// rotates (xSpeed 0, ySpeed 5); the dragon (4-6) and
// seaslug (13-16) components got no rotate packet in the
// capture and are left still, as upstream.
var rotatedQuizComponents = map[int]bool{
	2: true, 3: true, 7: true, 8: true, 9: true, 10: true,
	11: true, 12: true, 17: true, 18: true, 19: true, 20: true,
}

func (s *state) resolveQuizIDs() *quizIDs {
	if s.quizIDs != nil {
		return s.quizIDs
	}
	if s.defs == nil {
		return nil
	}
	lookup := func(fn func(string) (int, bool, error), name string) (int, bool) {
		id, ok, err := fn(name)
		return id, ok && err == nil
	}
	ids := &quizIDs{
		plaqueIDs: map[int]*quizCase{},
		varbitIDs: map[string]int{},
		modelUIDs: map[string][]int{},
	}
	var ok bool
	if ids.interfaceID, ok = lookup(s.defs.GetInterfaceId, "vm_natural_history"); !ok {
		return nil
	}
	if ids.title, ok = lookup(s.defs.GetComponentId, "vm_natural_history:vm_nathis_text"); !ok {
		return nil
	}
	if ids.number, ok = lookup(s.defs.GetComponentId, "vm_natural_history:vm_nathis_display_num"); !ok {
		return nil
	}
	if ids.quizText, ok = lookup(s.defs.GetComponentId, "vm_natural_history:vm_nathis_quiz_text"); !ok {
		return nil
	}
	if ids.question, ok = lookup(s.defs.GetComponentId, "vm_natural_history:vm_nathis_question"); !ok {
		return nil
	}
	for i := 0; i < 3; i++ {
		name := "vm_natural_history:vm_nathis_answer_0" + string(rune('1'+i))
		if ids.answers[i], ok = lookup(s.defs.GetComponentId, name); !ok {
			return nil
		}
	}
	if ids.agreedVarbit, ok = lookup(s.defs.GetVarbitId, "vm_nathis_agreed"); !ok {
		return nil
	}
	if ids.rewardVarbit, ok = lookup(s.defs.GetVarbitId, "vm_nathis_reward_given"); !ok {
		return nil
	}
	if ids.ponder, ok = lookup(s.defs.GetSeqId, "vm_display_case_ponder"); !ok {
		return nil
	}
	if ids.orlando, ok = lookup(s.defs.GetNpcId, "vm_nathis_apprentice"); !ok {
		return nil
	}
	for i := range quizCases {
		entry := &quizCases[i]
		plaqueID, found := lookup(s.defs.GetLocId, entry.plaque)
		if !found {
			return nil
		}
		varbitID, found := lookup(s.defs.GetVarbitId, entry.varbit)
		if !found {
			return nil
		}
		ids.plaqueIDs[plaqueID] = entry
		ids.varbitIDs[entry.varbit] = varbitID
		for _, model := range entry.models {
			uid, found := lookup(s.defs.GetComponentId, model.component)
			if !found {
				return nil
			}
			ids.modelUIDs[entry.varbit] = append(ids.modelUIDs[entry.varbit], uid)
		}
	}
	s.quizIDs = ids
	return ids
}

func (s *state) orlandoID() int {
	if ids := s.resolveQuizIDs(); ids != nil {
		return ids.orlando
	}
	return orlandoNPCID
}

// quizState is the persisted quiz record, in upstream's
// attribute shape.
type quizState struct {
	Agreed    bool
	Rewarded  bool
	XPPending bool
	Cases     map[string]int
}

func (s *state) readQuizState(p *game.Player) quizState {
	out := quizState{Cases: map[string]int{}}
	raw, _ := p.GetAttribute(quizStateAttr).(map[string]any)
	if raw == nil {
		return out
	}
	out.Agreed = attrBool(raw["agreed"])
	out.Rewarded = attrBool(raw["rewarded"])
	out.XPPending = attrBool(raw["xpPending"])
	if cases, _ := raw["cases"].(map[string]any); cases != nil {
		for name, value := range cases {
			out.Cases[name] = attrInt(value)
		}
	}
	return out
}

func (s *state) writeQuizState(p *game.Player, st quizState) {
	cases := map[string]any{}
	for name, progress := range st.Cases {
		cases[name] = progress
	}
	p.SetAttribute(quizStateAttr, map[string]any{
		"agreed": st.Agreed, "rewarded": st.Rewarded,
		"xpPending": st.XPPending, "cases": cases,
	})
}

func (s *state) quizProgress(p *game.Player, entry *quizCase) int {
	return clamp(s.readQuizState(p).Cases[entry.varbit], 0, 3)
}

func (s *state) quizCasesDone(p *game.Player) int {
	st := s.readQuizState(p)
	done := 0
	for i := range quizCases {
		if clamp(st.Cases[quizCases[i].varbit], 0, 3) == 3 {
			done++
		}
	}
	return done
}

func (s *state) registerQuiz(api *plugins.Api) {
	api.OnObjectInteractionNamed("Plaque", map[string]plugins.ObjectInteractionHandler{
		"Study": func(event *plugins.ObjectInteractionEvent) bool {
			return s.studyPlaque(event.Player, event.ObjectID)
		},
	})
	// Upstream registers the three answer buttons by their
	// resolved component uids; the cache seam may not be
	// installed when this registers, so the clicks are
	// matched against the resolved uids as they arrive.
	api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
		ids := s.resolveQuizIDs()
		if ids == nil {
			return
		}
		for choice, uid := range ids.answers {
			if event.ButtonID == uid && s.answerQuiz(event.Player, choice) {
				event.Handled = true
				return
			}
		}
	})
	api.OnNpcDialogueVariant(func(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
		if event.NpcID != s.orlandoID() {
			return nil
		}
		st := s.readQuizState(event.Player)
		switch {
		case !st.Agreed:
			return plugins.DialogueVariant(quizVariantIntro)
		case st.Rewarded:
			return plugins.DialogueVariant(quizVariantFinished)
		}
		done := s.quizCasesDone(event.Player)
		switch {
		case done == len(quizCases):
			return plugins.DialogueVariant(quizVariantHandIn)
		case done > 0:
			return plugins.DialogueVariant(quizVariantInProgress)
		default:
			return plugins.DialogueVariant(quizVariantNotStarted)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		event, ok := payload.(*game.NpcDialogueChoiceEvent)
		if !ok || event == nil || event.NPCID != s.orlandoID() ||
			event.Option != "Sure thing." {
			return
		}
		st := s.readQuizState(event.Player)
		if st.Agreed {
			return
		}
		st.Agreed = true
		s.writeQuizState(event.Player, st)
		if ids := s.resolveQuizIDs(); ids != nil {
			if sender := senderOf(event.Player); sender != nil {
				sender.SendVarbit(ids.agreedVarbit, 1)
			}
		}
	})
	api.OnCustomEvent("npc-dialogue:line", s.quizRewardLine)
}

func (s *state) studyPlaque(p *game.Player, objectID int) bool {
	ids := s.resolveQuizIDs()
	if ids == nil {
		return false
	}
	entry := ids.plaqueIDs[objectID]
	if entry == nil {
		return false
	}
	p.PerformAnimation(ids.ponder, 0)
	if !s.readQuizState(p).Agreed {
		p.SendMessage("This looks like some sort of quiz. I wonder if I can take part...")
		return true
	}
	s.openQuizCase(p, entry)
	return true
}

func (s *state) openQuizCase(p *game.Player, entry *quizCase) {
	ids := s.resolveQuizIDs()
	sender := senderOf(p)
	if ids == nil || sender == nil {
		return
	}
	progress := s.quizProgress(p, entry)
	sender.SendInterface(ids.interfaceID)
	sender.SendString(entry.title, ids.title)
	sender.SendString(itoa(entry.number), ids.number)
	for i, model := range entry.models {
		uid := ids.modelUIDs[entry.varbit][i]
		sender.SendPacket(protocol.EncodeWidgetSetModel(uid, model.model))
		if rotatedQuizComponents[uid&0xffff] {
			sender.SendPacket(protocol.EncodeWidgetSetRotateSpeed(uid, 0, 5))
		}
	}
	if progress < 3 {
		question := entry.questions[progress]
		sender.SendString(question.question, ids.question)
		for i, answer := range question.answers {
			sender.SendString(answer, ids.answers[i])
		}
		sender.SendInterfaceDisplayState(ids.quizText, false)
		s.openQuiz[p] = entry
	} else {
		sender.SendInterfaceDisplayState(ids.quizText, true)
		delete(s.openQuiz, p)
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func (s *state) answerQuiz(p *game.Player, choice int) bool {
	ids := s.resolveQuizIDs()
	entry := s.openQuiz[p]
	if ids == nil || entry == nil || p.GetInterfaceId() != ids.interfaceID {
		return false
	}
	delete(s.openQuiz, p)
	progress := s.quizProgress(p, entry)
	if progress >= 3 {
		return true
	}
	sender := senderOf(p)
	p.PerformAnimation(-1, 0)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	if choice != entry.questions[progress].correct {
		s.orlandoSays(p, quizVariantWrong, func() { s.reopenQuizCase(p, entry) })
		return true
	}
	if sender != nil {
		sender.SendSound(3648, 255, 0)
	}
	st := s.readQuizState(p)
	st.Cases[entry.varbit] = progress + 1
	s.writeQuizState(p, st)
	if sender != nil {
		sender.SendVarbit(ids.varbitIDs[entry.varbit], progress+1)
	}
	if progress+1 < 3 {
		s.orlandoSays(p, quizVariantRight, func() { s.reopenQuizCase(p, entry) })
		return true
	}
	s.awardKudos(p, 2, "natural-history:"+entry.varbit)
	s.orlandoSays(p, quizVariantCaseDone, func() {
		if sender := senderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	})
	return true
}

func (s *state) reopenQuizCase(p *game.Player, entry *quizCase) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if sender := senderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	s.openQuizCase(p, entry)
}

// orlandoSays plays Orlando's transcript lines for a
// variant over the player's shoulder, then runs next once
// the player continues past them.
func (s *state) orlandoSays(p *game.Player, variant string, next func()) {
	var lines []string
	if s.transcripts != nil {
		if record := s.transcripts("Orlando Smith"); record != nil {
			for _, step := range record.Variants[variant] {
				if step.HasNPC {
					lines = append(lines, step.NPCText)
				}
			}
		}
	}
	builder := game.NewDialogueChainBuilder()
	for i, line := range lines {
		builder.Add(game.NewNpcDialogue(i, s.orlandoID(), line).
			WithExpression(game.DialogueExpressionHappy))
	}
	builder.Add(game.NewActionDialogue(len(lines), game.DialogueActionFunc(next)))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(builder)
	}
}

func (s *state) quizRewardLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != s.orlandoID() ||
		!event.Step.HasNPC || s.transcripts == nil {
		return
	}
	record := s.transcripts("Orlando Smith")
	if record == nil {
		return
	}
	handIn := record.Variants[quizVariantHandIn]
	if quizRewardLineIndex >= len(handIn) ||
		!handIn[quizRewardLineIndex].HasNPC ||
		event.Step.NPCText != handIn[quizRewardLineIndex].NPCText {
		return
	}
	player := event.Player
	event.After = func() { s.giveQuizReward(player) }
}

func (s *state) giveQuizReward(p *game.Player) {
	st := s.readQuizState(p)
	if !st.Agreed || st.Rewarded || s.quizCasesDone(p) != len(quizCases) {
		return
	}
	st.Rewarded = true
	st.XPPending = true
	s.writeQuizState(p, st)
	if ids := s.resolveQuizIDs(); ids != nil {
		if sender := senderOf(p); sender != nil {
			sender.SendVarbit(ids.rewardVarbit, 1)
		}
	}
	p.SendMessage("You have gained 1000xp in Slayer and Hunter.")
	// The XP waits until no dialogue is open, as upstream:
	// the level-up pop-up would replace Orlando's remaining
	// lines. xpPending survives a logout.
	if s.api != nil {
		if tasks := s.api.GetTaskManager(); tasks != nil {
			tasks.Schedule(game.NewTask(1, func(cycle int64) bool {
				if !p.IsRegistered() {
					return true
				}
				if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
					return false
				}
				s.grantPendingQuizXP(p)
				return true
			}))
			return
		}
	}
	s.grantPendingQuizXP(p)
}

func (s *state) grantPendingQuizXP(p *game.Player) {
	st := s.readQuizState(p)
	if !st.XPPending {
		return
	}
	st.XPPending = false
	s.writeQuizState(p, st)
	p.Skills().AddExperienceWithMultipliers(game.SkillSlayer, 1000, true)
	p.Skills().AddExperienceWithMultipliers(game.SkillHunter, 1000, true)
}

func (s *state) quizOnLogin(p *game.Player) {
	if ids := s.resolveQuizIDs(); ids != nil {
		if sender := senderOf(p); sender != nil {
			st := s.readQuizState(p)
			if st.Agreed {
				sender.SendVarbit(ids.agreedVarbit, 1)
			}
			if st.Rewarded {
				sender.SendVarbit(ids.rewardVarbit, 1)
			}
			for i := range quizCases {
				if progress := s.quizProgress(p, &quizCases[i]); progress > 0 {
					sender.SendVarbit(ids.varbitIDs[quizCases[i].varbit], progress)
				}
			}
		}
	}
	s.grantPendingQuizXP(p)
}

func (s *state) quizInterfaceClosed(p *game.Player, interfaceID int) {
	if ids := s.resolveQuizIDs(); ids != nil && interfaceID == ids.interfaceID {
		delete(s.openQuiz, p)
	}
}
