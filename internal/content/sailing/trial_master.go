// The trials' ships, masters, intros and dev command:
// Ships.BarracudaTrials.js (the Barracudas' boats),
// Master.BarracudaTrials.js (Rum-dashed Ralph, Gurtob with
// Ros, and Gwyna), Cutscene.BarracudaTrials.js (the first
// talks' tours of the courses) and Dev.BarracudaTrials.js
// (::bt).
package sailing

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ---------------------------------------------------------------------------
// The Barracudas' boats (Ships.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// trialRosStepTicks is ROS_STEP_TICKS: Ros steps between
// her two tiles now and then (Ships).
const trialRosStepTicks = 8

// trialShipRecord is a spawned trial ship and the NPCs on
// it (Ships spawned).
type trialShipRecord struct {
	ship      *staticShip
	npcs      []*game.NPC
	master    *game.NPC
	assistant *game.NPC
}

// trialSpawnShip is Ships spawnShip.
func (s *shared) trialSpawnShip(entry TrialShipRow) *trialShipRecord {
	fineX, fineY := entry.FineX, entry.FineY
	ship := s.spawnStaticShip(entry.ID, nil, false, nil, &fineX, &fineY, 0, entry.Angle)
	if ship == nil {
		return nil
	}
	record := &trialShipRecord{ship: ship}
	for _, npc := range entry.NPCs {
		record.npcs = append(record.npcs, s.addDeckNpc(ship, npc.ID, npc.Tile[0], npc.Tile[1], nil, true, nil))
	}
	s.trialState.ships[entry.ID] = record
	return record
}

// trialSpawnAllShips is Ships spawnAll.
func (s *shared) trialSpawnAllShips() {
	for i := range s.trialRows() {
		trial := &s.trialRows()[i]
		for _, entry := range trial.Ships {
			record := s.trialSpawnShip(entry)
			if record == nil {
				continue
			}
			if entry.ID == trial.Master.Ship {
				record.master = s.addDeckNpc(record.ship, trial.Master.NPC, trial.Master.Tile[0], trial.Master.Tile[1], nil, true, nil)
				if assistant, ok := trialAssistants[trial.Key]; ok {
					record.assistant = s.addDeckNpc(record.ship, assistant.npc, assistant.tiles[0][0], assistant.tiles[0][1], nil, true, nil)
					s.trialPaceAssistant(record, assistant.tiles)
				}
			}
		}
	}
}

// trialPaceAssistant is the assistant's idle steps between
// her tiles (Ships pace).
func (s *shared) trialPaceAssistant(record *trialShipRecord, tiles [][2]int) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	next := 1
	task := game.NewTask(trialRosStepTicks, func(cycle int64) bool {
		npc := record.assistant
		if npc == nil || !npc.IsRegistered() {
			return true
		}
		to := s.deckLocation(record.ship, tiles[next][0], tiles[next][1])
		npc.SetSpawnPosition(to)
		npc.MovementQueue().RequestWalk(to, nil)
		next = (next + 1) % len(tiles)
		return false
	})
	task.Name = "barracuda-trials:assistant"
	tm.Schedule(task)
}

// trialShipEntityIndex is a spawned ship's world entity
// index (hint arrows, camera targets), by its data id
// (Ships entityIndex).
func (s *shared) trialShipEntityIndex(id string) (int, bool) {
	record := s.trialState.ships[id]
	if record == nil || record.ship == nil {
		return 0, false
	}
	return record.ship.boat.EntityIndex, true
}

// trialShipOf is Ships shipOf.
func (s *shared) trialShipOf(id string) *staticShip {
	if record := s.trialState.ships[id]; record != nil {
		return record.ship
	}
	return nil
}

// trialMasterOf is Ships masterOf.
func (s *shared) trialMasterOf(trial *TrialRow) *game.NPC {
	if record := s.trialState.ships[trial.Master.Ship]; record != nil {
		return record.master
	}
	return nil
}

// ---------------------------------------------------------------------------
// The trial masters (Master.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Master constants (Master.BarracudaTrials.js).
const (
	trialHelmNotManned   = "You should make sure your helm is manned before starting the trial."
	trialNoCrew          = "For this Barracuda Trial you are not allowed to bring any crewmates."
	trialWhirlpoolItem   = 31811
	trialFirstTalk       = "first-talk-after-completing-pandemonium"
	trialGwynaRefusal    = "when-spoken-to-from-land-or-from-a-boat-without-having-completed-regicide"
	trialWhirlpoolVarbit = "sailing_bt_tempor_tantrum_collected_whirlpool_surprise"
)

// trialAboard is Master aboard.
func (s *shared) trialAboard(p *game.Player) *game.Boat {
	return s.trialOwnBoat(p)
}

// trialAtHelm is Master atHelm.
func (s *shared) trialAtHelm(p *game.Player) bool {
	boat := s.trialAboard(p)
	return boat != nil && boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex()
}

// trialHasCrew is Master hasCrew.
func (s *shared) trialHasCrew(p *game.Player) bool {
	boat := s.trialAboard(p)
	return boat != nil && len(s.crewAboard(boat)) > 0
}

// trialRefusal is what stops a trial before any
// conversation: the Sailing level, Regicide and the boat
// (Master refusal; ours).
func (s *shared) trialRefusal(p *game.Player, trial *TrialRow) string {
	if sailingMaxLevel(p) < trial.Level {
		return "You require a Sailing level of " + strconv.Itoa(trial.Level) + " to take on the " + trial.Name + "."
	}
	if quest := trialQuest[trial.Key]; quest != "" && !s.trialQuestDone(p, quest) {
		return "You need to complete the Regicide quest to take part in the " + trial.Name + " Barracuda Trial."
	}
	owned := s.trialActiveBoat(p)
	if s.trialAboard(p) == nil || owned == nil {
		return ""
	}
	if owned.Type != "skiff" {
		return "Only a skiff may take part in the Barracuda Trials."
	}
	stats := BoatStats{}
	if s.ready() {
		stats = s.tables.boatStats(owned)
	}
	if stats.StormResistance < trial.Requires.StormResistance {
		return "Your boat's sails aren't strong enough to withstand the storm."
	}
	if stats.RapidResistance < trial.Requires.RapidResistance {
		return "Your boat's helm isn't strong enough for the rapids here."
	}
	if stats.CrystalFleckedResistance < trialExtraRequires[trial.Key] {
		return "Your boat's keel isn't strong enough for the crystal-flecked waters here."
	}
	return ""
}

// trialSpeaker is who answers for the trial: Ros for
// Gurtob, else the master (Master speaker).
func trialSpeaker(trial *TrialRow) (int, string) {
	if assistant, ok := trialAssistants[trial.Key]; ok {
		return assistant.npc, assistant.name
	}
	return trial.Master.NPC, trial.Master.Name
}

// trialSay is Master say.
func (s *shared) trialSay(p *game.Player, trial *TrialRow, text string) {
	npcID, name := trialSpeaker(trial)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewNpcDialogue(0, npcID, text).WithSpeakerName(name),
	))
}

// trialAttempt is the trial's checks, then the selection
// (or the previous rank) (Master attempt).
func (s *shared) trialAttempt(p *game.Player, trial *TrialRow, previous bool) {
	if !s.trialAtHelm(p) {
		s.trialSay(p, trial, trialHelmNotManned)
		return
	}
	s.trialAskEffects(p, trial, func() { s.trialProceed(p, trial, previous) })
}

// trialAskEffects is the Gwenith Glide's question before
// every attempt while its effects are on, unless told not
// to ask (Master askEffects).
func (s *shared) trialAskEffects(p *game.Player, trial *TrialRow, next func()) {
	if !trialEffectsPrompt[trial.Key] {
		next()
		return
	}
	if s.trialEffectsOff(p) || trialBool(s.trialProgressOf(p, trial).extra["dontAskEffects"]) {
		next()
		return
	}
	answer := func(off, dontAsk bool) plugins.PromptCallback {
		return func(player *game.Player, optionIndex int, optionText string) {
			// "Disable colourful fade effects" in All
			// Settings: the same setting, saved with the
			// others.
			if off {
				s.emitEvent("settings:set", map[string]any{"player": p, "settingId": trialColourfulFadeSetting, "value": 1})
			}
			if dontAsk {
				s.trialUpdateProgress(p, trial, func(saved *trialProgress) {
					extra := map[string]any{}
					for key, value := range saved.extra {
						extra[key] = value
					}
					extra["dontAskEffects"] = true
					saved.extra = extra
				})
			}
			next()
		}
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, "This Barracuda Trial uses full screen effects which may be distressing to some players.")).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.api.SendMultiChatboxPrompt(p, "Would you like to disable these effects?",
				"Yes.", answer(true, false),
				"Yes, and don't ask again.", answer(true, true),
				"No.", answer(false, false),
				"No, and don't ask again.", answer(false, true))
		}))))
}

// trialProceed is Master proceed.
func (s *shared) trialProceed(p *game.Player, trial *TrialRow, previous bool) {
	if s.trialHasCrew(p) {
		s.trialRefuseCrew(p, trial)
		return
	}
	if refused := s.trialRefusal(p, trial); refused != "" {
		p.SendMessage(refused)
		return
	}
	last := s.trialProgressOf(p, trial).previous
	if previous && last > 0 && s.trialRankBeaten(p, trial, last-2) {
		s.trialStart(p, trial, last-1, false)
		return
	}
	s.trialOpenSelection(p, trial)
}

// trialRefuseCrew is Master refuseCrew.
func (s *shared) trialRefuseCrew(p *game.Player, trial *TrialRow) {
	npcID, name := trialSpeaker(trial)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewNpcDialogue(0, npcID, trialNoCrew).WithSpeakerName(name)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.trialCrewMenu(p, trial, npcID, name)
		}))))
}

// trialCrewMenu is Master crewMenu.
func (s *shared) trialCrewMenu(p *game.Player, trial *TrialRow, npcID int, name string) {
	s.api.SendMultiChatboxPrompt(p, "Select an option",
		"Can you help me transfer my crew away?", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			// The crew management opens once "Yes, I
			// suppose so." is continued past.
			p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
				Add(game.NewPlayerDialogue(0, "Can you help me transfer my crew away?")).
				Add(game.NewNpcDialogue(1, npcID, "Yes, I suppose so.").WithSpeakerName(name)).
				Add(game.NewActionDialogue(2, game.DialogueActionFunc(func() {
					s.trialClearCrew(p, trial)
				}))))
		}),
		"I'll come back another time.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewPlayerDialogue(0, "I'll come back another time."),
			))
		}))
}

// trialClearCrew is Master clearCrew.
func (s *shared) trialClearCrew(p *game.Player, trial *TrialRow) {
	s.trialState.clearingCrew[p] = trial
	s.crewOpenManagement(p)
}

// trialOwns reports an item owned anywhere: worn, carried
// or banked (Master owns).
func (s *shared) trialOwns(p *game.Player, itemID int) bool {
	if p.Inventory().ContainsNumber(itemID) {
		return true
	}
	if p.Equipment().ContainsNumber(itemID) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if p.Bank(tab).ContainsNumber(itemID) {
			return true
		}
	}
	return false
}

// trialLostReward is a rank reward the player earned and
// no longer has (Master lostReward).
func (s *shared) trialLostReward(p *game.Player, trial *TrialRow, rank int) bool {
	reward := s.trialRanksOf(trial)[rank].reward
	return s.trialRankBeaten(p, trial, rank) && reward > 0 && !s.trialOwns(p, reward)
}

// trialWhirlpoolDue is Master whirlpoolDue.
func (s *shared) trialWhirlpoolDue(p *game.Player, trial *TrialRow) bool {
	return trial.Key == "tempor_tantrum" && s.trialRankBeaten(p, trial, 2) &&
		!trialBool(s.trialProgressOf(p, trial).extra["whirlpool"])
}

// trialOf is the trial an NPC answers for: a master, or
// Ros in her forms (Master trialOf).
func (s *shared) trialOf(npcID int) *TrialRow {
	if trial := s.trialByMaster(npcID); trial != nil {
		return trial
	}
	for i := range s.trialRows() {
		trial := &s.trialRows()[i]
		if assistant, ok := trialAssistants[trial.Key]; ok {
			if npcID == assistant.npc || npcID == assistant.npc+1 || npcID == assistant.npc+2 {
				return trial
			}
		}
	}
	return nil
}

// trialSelectVariant is the transcript variant a Talk-to
// plays (Master selectVariant).
func (s *shared) trialSelectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	trial := s.trialOf(ctx.NpcID)
	if trial == nil {
		return nil
	}
	p := ctx.Player
	page := trial.Master.Page
	if trial.Key == "tempor_tantrum" && !s.crewPandemoniumDone(p) {
		return plugins.DialogueVariantOnPage(page, "before-finishing-pandemonium")
	}
	if trial.Key == "gwenith_glide" && (sailingMaxLevel(p) < trial.Level || !s.trialQuestDone(p, trialQuest[trial.Key])) {
		return plugins.DialogueVariantOnPage(page, trialGwynaRefusal)
	}
	if trial.Key == "jubbly_jive" && s.trialAboard(p) == nil {
		return plugins.DialogueVariantOnPage(page, "while-on-land-standard-dialogue")
	}
	if !s.trialProgressOf(p, trial).intro {
		// The intro's lines; its tour of the course
		// (Cutscene) unlocks the trial.
		s.emitEvent("barracuda-trials:intro", map[string]any{"player": p, "trial": trial})
		return plugins.DialogueVariantOnPage(page, trialFirstTalk)
	}
	return plugins.DialogueVariantOnPage(page, "subsequent-dialogue")
}

// The condition prose Master answers (Master
// answerCondition).
var (
	trialCondBelowLevel = regexp.MustCompile(`below (\d+) sailing|does not have (\d+) sailing`)
	trialCondLevelPlus  = regexp.MustCompile(`(\d+)\+ sailing`)
	trialCondRegicide   = regexp.MustCompile(`regicide hasn't been completed`)
	trialCondManning    = regexp.MustCompile(`is manning the helm`)
	trialCondNotManning = regexp.MustCompile(`is not manning the helm`)
	trialCondCrewmates  = regexp.MustCompile(`has crewmates`)
	trialCondNoRewards  = regexp.MustCompile(`does not have any rewards to reclaim`)
	trialCondShark      = regexp.MustCompile(`upon reaching shark rank`)
	trialCondLost       = regexp.MustCompile(`lost`)
	trialRewardHanded   = regexp.MustCompile(`hands you a trial reward: (.+)\.$`)
	trialAlcoholHanded  = regexp.MustCompile(`hands you two glasses of alcohol`)
)

func trialBoolPtr(v bool) *bool { return &v }

// trialRewardCondition is a rank reward condition by its
// item name (Master rewardCondition).
func (s *shared) trialRewardCondition(p *game.Player, trial *TrialRow, condition string) *bool {
	ranks := s.trialRanksOf(trial)
	for rank := 1; rank <= 3; rank++ {
		name := strings.ToLower(s.trialItemName(ranks[rank].reward))
		if name != "" && strings.Contains(condition, name) {
			return trialBoolPtr(s.trialLostReward(p, trial, rank))
		}
	}
	return nil
}

// trialAnswerCondition answers the transcripts' conditions
// (Master answerCondition).
func (s *shared) trialAnswerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	trial := s.trialOf(event.NpcID)
	if trial == nil {
		return nil
	}
	p := event.Player
	condition := strings.ToLower(event.Text)
	level := sailingMaxLevel(p)
	if match := trialCondBelowLevel.FindStringSubmatch(condition); match != nil {
		n := match[1]
		if n == "" {
			n = match[2]
		}
		needed, _ := strconv.Atoi(n)
		return trialBoolPtr(level < needed)
	}
	if match := trialCondLevelPlus.FindStringSubmatch(condition); match != nil {
		needed, _ := strconv.Atoi(match[1])
		return trialBoolPtr(level >= needed)
	}
	if trialCondRegicide.MatchString(condition) {
		return trialBoolPtr(!s.trialQuestDone(p, "regicide"))
	}
	if trialCondManning.MatchString(condition) {
		return trialBoolPtr(s.trialAtHelm(p) && !s.trialHasCrew(p))
	}
	if trialCondNotManning.MatchString(condition) {
		return trialBoolPtr(!s.trialAtHelm(p))
	}
	if trialCondCrewmates.MatchString(condition) {
		return trialBoolPtr(s.trialAtHelm(p) && s.trialHasCrew(p))
	}
	if trialCondNoRewards.MatchString(condition) {
		for rank := 1; rank <= 3; rank++ {
			if s.trialLostReward(p, trial, rank) {
				return trialBoolPtr(false)
			}
		}
		return trialBoolPtr(!s.trialWhirlpoolDue(p, trial))
	}
	if trialCondShark.MatchString(condition) {
		return trialBoolPtr(s.trialWhirlpoolDue(p, trial))
	}
	if trialCondLost.MatchString(condition) {
		return s.trialRewardCondition(p, trial, condition)
	}
	return nil
}

// trialDialogueAction is the transcripts' interfaces and
// hand-outs (Master onAction).
func (s *shared) trialDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	trial := s.trialOf(event.NPCID)
	if trial == nil {
		return
	}
	p := event.Player
	if event.Action == "open_interface" && event.Target == "The "+trial.Name {
		event.Handled = true
		event.End = true
		s.later(p, 1, func() { s.trialAttempt(p, trial, false) })
		return
	}
	if event.Action == "open_interface" && event.Target == "Crew Management" {
		event.Handled = true
		event.End = true
		s.later(p, 1, func() { s.trialClearCrew(p, trial) })
		return
	}
	if event.Kind != "message" {
		return
	}
	if match := trialRewardHanded.FindStringSubmatch(event.Text); match != nil {
		for _, rank := range s.trialRanksOf(trial)[1:] {
			if s.trialItemName(rank.reward) == match[1] {
				p.Inventory().AddItem(game.NewItem(rank.reward, 1))
				break
			}
		}
		return
	}
	if trialAlcoholHanded.MatchString(event.Text) {
		s.trialUpdateProgress(p, trial, func(saved *trialProgress) {
			extra := map[string]any{}
			for key, value := range saved.extra {
				extra[key] = value
			}
			extra["whirlpool"] = true
			saved.extra = extra
		})
		s.sendTrialVarbit(p, trialWhirlpoolVarbit, 1)
		p.Inventory().AddItem(game.NewItem(trialWhirlpoolItem, 2))
	}
}

// trialGwynaTalk is Gwyna after her first talk: the
// captured greeting and her menu, answered from the first
// talk (Master gwynaTalk).
func (s *shared) trialGwynaTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	trial := s.trialByKey("gwenith_glide")
	if trial == nil {
		return false
	}
	if !s.trialProgressOf(p, trial).intro || sailingMaxLevel(p) < trial.Level || !s.trialQuestDone(p, trialQuest[trial.Key]) {
		return false
	}
	req := &game.StartNamedRequest{
		Player:         p,
		NPC:            event.NPC,
		NPCID:          event.NpcID,
		HasNPCID:       true,
		DefinitionName: trial.Master.Page,
		Variant:        trialFirstTalk,
		HasVariant:     true,
		Exact:          true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			return s.trialGwynaSteps(steps)
		},
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

// trialGwynaSteps builds Gwyna's later conversation from
// her first talk (Master gwynaSteps).
func (s *shared) trialGwynaSteps(firstTalk []definition.DialogueStep) []definition.DialogueStep {
	choiceAt := -1
	for i, step := range firstTalk {
		if step.Type == "choice" {
			choiceAt = i
			break
		}
	}
	option := func(text string) *definition.DialogueOptionStep {
		if choiceAt < 0 {
			return nil
		}
		for i := range firstTalk[choiceAt].Options {
			if firstTalk[choiceAt].Options[i].Text == text {
				found := firstTalk[choiceAt].Options[i]
				return &found
			}
		}
		return nil
	}
	tipsAt := -1
	for i, step := range firstTalk {
		if step.HasPlayer && step.PlayerText == trialIntroEndLine {
			tipsAt = i
			break
		}
	}
	var tips []definition.DialogueStep
	if tipsAt >= 0 && choiceAt > tipsAt {
		tips = firstTalk[tipsAt:choiceAt]
	}
	var rewards []definition.DialogueStep
	for _, rank := range s.trialRanksOf(s.trialByKey("gwenith_glide"))[1:] {
		name := s.trialItemName(rank.reward)
		rewards = append(rewards, definition.DialogueStep{
			Type:     "condition",
			Text:     "If the player lost " + strings.ToLower(name) + ":",
			HasText:  true,
			Steps:    []definition.DialogueStep{{Type: "message", Text: "Gwyna hands you a trial reward: " + name + ".", HasText: true}},
			HasSteps: true,
		})
	}
	// The two menus; "Previous options..." goes back, a
	// few times over (the steps are a tree).
	var menu func(depth int) definition.DialogueStep
	menu = func(depth int) definition.DialogueStep {
		options := []definition.DialogueOptionStep{
			{Text: "I'd like to attempt the Gwenith Glide.", Steps: []definition.DialogueStep{
				{PlayerText: "I'd like to attempt the Gwenith Glide.", HasPlayer: true},
				{Type: "action", Action: "open_interface", Target: "The Gwenith Glide"},
			}},
		}
		if found := option("Can you tell me about the Gwenith Glide?"); found != nil {
			options = append(options, *found)
		}
		tipSteps := []definition.DialogueStep{{PlayerText: trialIntroEndLine, HasPlayer: true}}
		if len(tips) > 1 {
			tipSteps = append(tipSteps, tips[1:]...)
		}
		options = append(options, definition.DialogueOptionStep{Text: trialIntroEndLine, Steps: tipSteps})
		rewardSteps := []definition.DialogueStep{
			{PlayerText: "Do I have any rewards to claim?", HasPlayer: true},
			{Type: "condition", Text: "If the player does not have any rewards to reclaim:", HasText: true,
				Steps: []definition.DialogueStep{{NPCText: "Sorry, but I don't have anything for you at the moment.", HasNPC: true}}, HasSteps: true},
		}
		rewardSteps = append(rewardSteps, rewards...)
		options = append(options, definition.DialogueOptionStep{Text: "Do I have any rewards to claim?", Steps: rewardSteps})
		more := []definition.DialogueOptionStep{}
		for _, text := range []string{"Who are you?", "Who are the Barracudas?", "I'd best be off."} {
			if found := option(text); found != nil {
				more = append(more, *found)
			}
		}
		if depth > 0 {
			more = append(more, definition.DialogueOptionStep{Text: "Previous options...", Steps: []definition.DialogueStep{menu(depth - 1)}})
		}
		options = append(options, definition.DialogueOptionStep{Text: "More options...", Steps: []definition.DialogueStep{{Type: "choice", Options: more}}})
		return definition.DialogueStep{Type: "choice", Options: options}
	}
	return []definition.DialogueStep{
		{NPCText: "   ", HasNPC: true},
		{PlayerText: "Hello?", HasPlayer: true},
		{NPCText: "Oh! Sorry, sailor, I didn't see you there.", HasNPC: true},
		menu(3),
	}
}

// trialStartTrial is Start-trial on a master (Master
// startTrial).
func (s *shared) trialStartTrial(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	trial := s.trialOf(event.NpcID)
	if trial == nil {
		return false
	}
	s.trialStopBoat(event.Player)
	s.trialAttempt(event.Player, trial, false)
	return true
}

// trialStartPrevious is Start-previous-rank on a master
// (Master startPrevious).
func (s *shared) trialStartPrevious(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	trial := s.trialOf(event.NpcID)
	if trial == nil {
		return false
	}
	s.trialStopBoat(event.Player)
	s.trialAttempt(event.Player, trial, true)
	return true
}

// trialRankChosen is Master rankChosen.
func (s *shared) trialRankChosen(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	trial, _ := m["trial"].(*TrialRow)
	if p == nil || trial == nil {
		return
	}
	rank := trialNum(m["rank"])
	if !s.trialAtHelm(p) {
		s.trialSay(p, trial, trialHelmNotManned)
		return
	}
	if s.trialHasCrew(p) {
		s.trialRefuseCrew(p, trial)
		return
	}
	s.trialStart(p, trial, rank, false)
}

// trialCrewCleared is the crew management closed after
// "Can you help me transfer my crew away?": the attempt
// again (Master crewCleared).
func (s *shared) trialCrewCleared(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.Player == nil {
		return
	}
	trial := s.trialState.clearingCrew[event.Player]
	if trial == nil || event.InterfaceID != crewRegistrarGroup {
		return
	}
	delete(s.trialState.clearingCrew, event.Player)
	p := event.Player
	s.later(p, 1, func() { s.trialAttempt(p, trial, false) })
}

// trialMasterForget is Master forget.
func (s *shared) trialMasterForget(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		delete(s.trialState.clearingCrew, event.Player)
	}
}

// ---------------------------------------------------------------------------
// The intros (Cutscene.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// Cutscene constants (Cutscene.BarracudaTrials.js).
const (
	trialIntroEndLine   = "I see. Do you have any tips or tricks for me?"
	trialIntroHoldFor   = 3
	trialIntroPortalFor = 5
)

// trialHintPositions is POSITIONS (Cutscene).
var trialHintPositions = map[string]int{"centre": 2, "west": 3, "east": 4, "south": 5, "north": 6}

// trialTour is a player about to see an intro or in one
// (Cutscene tours).
type trialTour struct {
	trial   *TrialRow
	started bool
}

// trialOnIntro is Cutscene onIntro.
func (s *shared) trialOnIntro(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	trial, _ := m["trial"].(*TrialRow)
	if p == nil || trial == nil || len(trial.Intro.Steps) == 0 {
		return
	}
	s.trialState.tours[p] = &trialTour{trial: trial}
}

// trialIntroForget is Cutscene forget.
func (s *shared) trialIntroForget(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		delete(s.trialState.tours, event.Player)
	}
}

// trialIntroLater is Cutscene later: a tour timer that
// only fires while its tour is still the player's.
func (s *shared) trialIntroLater(p *game.Player, tour *trialTour, ticks int, action func()) {
	s.later(p, ticks, func() {
		if s.trialState.tours[p] == tour {
			action()
		}
	})
}

// trialIntroHint is Cutscene hint.
func (s *shared) trialIntroHint(p *game.Player, extra trialIntroEventExtra) {
	s.sendTrialVarbit(p, "current_hint_arrow", trialHintSlot)
	if extra.hintShip != "" {
		if index, ok := s.trialShipEntityIndex(extra.hintShip); ok {
			trialSendWorldEntityHint(p, index, extra.hintHeight)
		}
		return
	}
	if extra.hintTile != nil {
		position := trialHintPositions[extra.hintPosition]
		if position == 0 {
			position = 2
		}
		trialSendPositionalHint(p, extra.hintTile[0], extra.hintTile[1], position, extra.hintHeight, 1)
	}
}

// trialIntroPortal is the Gwenith Glide's portal shown:
// the HUD off, the portal's effect, the HUD back 5 ticks
// on (Cutscene portal).
func (s *shared) trialIntroPortal(p *game.Player, tour *trialTour) {
	s.trialCloseHud(p)
	s.trialPortalEffect(p, "")
	s.trialIntroLater(p, tour, trialIntroPortalFor, func() {
		closeSubInterface(p, overlayAtmosphereUID)
		s.trialOpenHud(p)
	})
}

// trialIntroPlay is one intro event (Cutscene play): the
// tables' camera, and the transcribed extras.
func (s *shared) trialIntroPlay(p *game.Player, tour *trialTour, stepIndex, eventIndex int) {
	intro := tour.trial.Intro
	if stepIndex < 0 || stepIndex >= len(intro.Steps) {
		return
	}
	events := intro.Steps[stepIndex].Events
	if eventIndex < 0 || eventIndex >= len(events) {
		return
	}
	if camera := events[eventIndex].Camera; len(camera) >= 2 {
		cycles := 0
		if len(camera) > 2 {
			cycles = camera[2]
		}
		trialSendPacket(p, protocol.EncodeCameraTarget(protocol.CameraTarget{
			Kind:   protocol.CameraTargetTile,
			X:      camera[0],
			Y:      camera[1],
			Level:  0,
			Glide:  cycles > 0,
			Cycles: cycles,
		}))
	}
	extra := trialIntroExtras[tour.trial.Key][[2]int{stepIndex, eventIndex}]
	if extra.clearHint {
		s.sendTrialVarbit(p, "current_hint_arrow", 0)
		trialClearHintArrow(p)
	}
	if extra.hintShip != "" || extra.hintTile != nil {
		s.trialIntroHint(p, extra)
	}
	for name, value := range extra.varbits {
		s.sendTrialVarbit(p, name, value)
	}
	if extra.portal {
		s.trialIntroPortal(p, tour)
	}
	if extra.graphic != nil {
		g := extra.graphic
		trialSendGraphic(p, g[0], g[3], 0, game.Location{X: g[1], Y: g[2], Z: 0})
	}
}

// trialIntroStep is Cutscene step.
func (s *shared) trialIntroStep(p *game.Player, tour *trialTour, stepIndex int) {
	for i, event := range tour.trial.Intro.Steps[stepIndex].Events {
		eventIndex := i
		if event.At > 0 {
			s.trialIntroLater(p, tour, event.At, func() { s.trialIntroPlay(p, tour, stepIndex, eventIndex) })
		} else {
			s.trialIntroPlay(p, tour, stepIndex, eventIndex)
		}
	}
}

// trialIntroDemoHud is the demo's HUD (Cutscene demoHud).
func (s *shared) trialIntroDemoHud(p *game.Player) {
	sendClientScript(p, trialScriptHUD,
		game.ClientScriptInt(-1), game.ClientScriptInt(0), game.ClientScriptInt(0),
		game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(0),
		game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(0),
		game.ClientScriptString(""), game.ClientScriptInt(s.trialClock()))
}

// trialIntroBegin is the tour's start at the first course
// line (Cutscene begin).
func (s *shared) trialIntroBegin(p *game.Player, tour *trialTour) {
	trial := tour.trial
	intro := trial.Intro
	tour.started = true
	s.trialUpdateProgress(p, trial, func(saved *trialProgress) { saved.intro = true })
	s.sendTrialVarbit(p, "sailing_bt_in_trial", 1)
	s.sendTrialVarp(p, "sailing_bt_time_generated", s.trialClock())
	for k := 0; k < intro.Objectives; k++ {
		s.sendTrialVarbit(p, trialObjectiveVarbit(k), 1)
	}
	for name, value := range trialIntroVarbits[trial.Key] {
		s.sendTrialVarbit(p, name, value)
	}
	if len(intro.Camera) >= 2 {
		trialSendPacket(p, protocol.EncodeCameraTarget(protocol.CameraTarget{
			Kind: protocol.CameraTargetTile, X: intro.Camera[0], Y: intro.Camera[1], Level: 0,
		}))
	}
	s.trialOpenHud(p)
	s.trialIntroDemoHud(p)
	s.trialIntroWatch(p, tour)
}

// trialIntroDemoVarbits is every demo varbit an intro
// sets (Cutscene demoVarbits).
func trialIntroDemoVarbits(trial *TrialRow) []string {
	names := map[string]bool{}
	for name := range trialIntroVarbits[trial.Key] {
		names[name] = true
	}
	for _, extra := range trialIntroExtras[trial.Key] {
		for name := range extra.varbits {
			names[name] = true
		}
	}
	var out []string
	for name := range names {
		out = append(out, name)
	}
	return out
}

// trialIntroFinish is the tour's end, as live: the demo
// off, the camera back, the master's new form (Cutscene
// finish).
func (s *shared) trialIntroFinish(p *game.Player, tour *trialTour) {
	if s.trialState.tours[p] != tour {
		return
	}
	delete(s.trialState.tours, p)
	if !tour.started {
		return
	}
	intro := tour.trial.Intro
	s.sendTrialVarbit(p, "sailing_bt_in_trial", 0)
	for k := 0; k < intro.Objectives; k++ {
		s.sendTrialVarbit(p, trialObjectiveVarbit(k), 0)
	}
	for _, name := range trialIntroDemoVarbits(tour.trial) {
		s.sendTrialVarbit(p, name, 0)
	}
	s.sendTrialVarbit(p, "current_hint_arrow", 0)
	trialClearHintArrow(p)
	s.trialCloseHud(p)
	closeSubInterface(p, overlayAtmosphereUID)
	trialSendPacket(p, protocol.EncodeCameraReset())
	s.trialSendProgress(p)
}

// trialIntroWatch ends a tour whose conversation closed
// mid-tour (Cutscene watch).
func (s *shared) trialIntroWatch(p *game.Player, tour *trialTour) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		if s.trialState.tours[p] != tour {
			return true
		}
		if !p.IsRegistered() || p.GetDialogueManager().GetCurrent() == nil {
			s.trialIntroFinish(p, tour)
			return true
		}
		s.trialIntroDemoHud(p)
		return false
	})
	task.Name = "barracuda-trials:intro"
	tm.Schedule(task)
}

// trialIntroLine is Cutscene onLine.
func (s *shared) trialIntroLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	tour := s.trialState.tours[p]
	if tour == nil {
		return
	}
	intro := tour.trial.Intro
	text := event.Text
	if text == trialIntroEndLine {
		event.Before = func() { s.trialIntroFinish(p, tour) }
		return
	}
	stepIndex := -1
	for i, step := range intro.Steps {
		if strings.HasPrefix(text, step.Line) {
			stepIndex = i
			break
		}
	}
	if stepIndex < 0 {
		return
	}
	// While the camera moves the line shows without
	// "Click here to continue", which comes 3 ticks later.
	hasCamera := false
	for _, e := range intro.Steps[stepIndex].Events {
		if len(e.Camera) > 0 {
			hasCamera = true
		}
	}
	if hasCamera && (tour.started || strings.HasPrefix(text, intro.Start)) {
		event.HoldTicks = trialIntroHoldFor
	}
	event.Before = func() {
		if s.trialState.tours[p] != tour {
			return
		}
		if !tour.started {
			if !strings.HasPrefix(text, intro.Start) {
				return
			}
			s.trialIntroBegin(p, tour)
		}
		s.trialIntroStep(p, tour, stepIndex)
	}
}

// ---------------------------------------------------------------------------
// ::bt (Dev.BarracudaTrials.js)
// ---------------------------------------------------------------------------

// trialDevUsage is USAGE (Dev).
const trialDevUsage = "::bt start <tempor|jubbly|gwenith> <0-3> | complete | intro <trial> | go <trial> | tp <x> <y> | npcs"

// trialNamed finds a trial by the start of its key (Dev
// trialNamed).
func (s *shared) trialNamed(name string) *TrialRow {
	if name == "" {
		return nil
	}
	name = strings.ToLower(name)
	for i := range s.trialRows() {
		if strings.HasPrefix(s.trialRows()[i].Key, name) {
			return &s.trialRows()[i]
		}
	}
	return nil
}

// trialDevCommand is Dev command.
func (s *shared) trialDevCommand(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	part := func(i int) string {
		if i < len(event.Parts) {
			return event.Parts[i]
		}
		return ""
	}
	action, name, rankText := part(1), part(2), part(3)
	trial := s.trialNamed(name)
	boat := s.trialOwnBoat(p)
	if action == "start" && trial != nil && boat != nil {
		rank, _ := strconv.Atoi(rankText)
		rank = max(0, min(3, rank))
		s.trialStart(p, trial, rank, false)
		return true
	}
	if action == "complete" {
		run := s.trialState.runs[p]
		if run == nil {
			p.SendMessage("You aren't in a Barracuda Trial.")
		} else {
			run.remaining = map[int]bool{}
			s.trialFinish(p, run)
		}
		return true
	}
	if action == "intro" && trial != nil {
		s.trialUpdateProgress(p, trial, func(saved *trialProgress) { saved.intro = false })
		s.trialSendProgress(p)
		p.SendMessage("The " + trial.Name + "'s intro plays on the next Talk-to.")
		return true
	}
	if action == "npcs" {
		for i := range s.trialRows() {
			each := &s.trialRows()[i]
			if master := s.trialMasterOf(each); master != nil {
				p.SendMessage(each.Master.Name + ": index " + strconv.Itoa(master.GetIndex()))
			} else {
				p.SendMessage(each.Master.Name + ": not spawned")
			}
		}
		// What this player is sent: each local NPC's
		// index, id and the boat it stands on.
		var sent []string
		manager := s.boatManager()
		for _, npc := range p.LocalNPCs() {
			entry := strconv.Itoa(npc.GetIndex()) + ":" + strconv.Itoa(npc.ContentID())
			if manager != nil {
				if aboard := manager.GetBoatAboard(&npc.Mobile); aboard != nil {
					entry += "@" + strconv.Itoa(aboard.EntityIndex)
				}
			}
			sent = append(sent, entry)
		}
		text := "none"
		if len(sent) > 0 {
			text = strings.Join(sent, ", ")
		}
		p.SendMessage("Sent to you: " + text)
		return true
	}
	if action == "tp" && boat != nil {
		x, errX := strconv.Atoi(name)
		y, errY := strconv.Atoi(rankText)
		if errX == nil && errY == nil {
			if manager := s.boatManager(); manager != nil {
				manager.Teleport(boat, game.BoatTeleportTarget{FineX: x*128 + 64, FineY: y*128 + 64})
			}
			return true
		}
	}
	if action == "go" && trial != nil && boat != nil {
		if manager := s.boatManager(); manager != nil {
			angle := trial.Start.Angle
			manager.Teleport(boat, game.BoatTeleportTarget{FineX: trial.Start.FineX, FineY: trial.Start.FineY, Angle: &angle})
		}
		return true
	}
	if boat != nil || trial == nil {
		p.SendMessage(trialDevUsage)
	} else {
		p.SendMessage("You need to be aboard your boat.")
	}
	return true
}
