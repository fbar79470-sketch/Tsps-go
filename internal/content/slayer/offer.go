package slayer

// Offer (Offer.Slayer.js): a choice of tasks with a kill
// count the player picks, where content offers one in place
// of a master's assignment (Demonic Pacts' Culling Spree
// relic, Wiki: Culling_Spree_(Demonic_Pacts_League)).
//
// `slayer:task-offer` { player, master, wilderness, choices:
// 0, amount: null, boss: false, bossAllowed: null }
// (`wilderness`: Krystilia, whose kills count only in the
// Wilderness) is asked whenever a master (not Mortimer, who
// has his own choice: Choice.Slayer.js) would assign. An
// answer sets `choices` (how many tasks), `amount` ({ min,
// max }: the kill count the player types), and with `boss`
// one of the choices is a boss task where the master could
// assign one (its "Boss" row eligible, so Like a Boss
// bought), the boss even odds among those the player has the
// levels for and `bossAllowed(task)` lets through (the
// relic: in an unlocked area). The other choices are the
// master's eligible tasks by weight, none twice, never the
// Boss row.
//
// The roll is kept (OFFER_ATTRIBUTE) until a task is assigned
// (picked, or got any other way), so closing the menu,
// cancelling the count or talking again offers the same
// tasks; another master rolls his own. Picking asks for the
// count; one outside the range assigns nothing and says so.
// The task is then set as the master would set it
// (Tasks.assignPicked: Konar's area, streaks, boss task) and
// the master says its line.
//
// Ours: no Leagues VI recording shows the relic's choice.
// The cache keeps it in Mortimer's varbits
// (slayer_choose_task_*, on varp
// slayer_league_relic_culling_spree), but today's
// slayer_task_choice interface is Mortimer's: it reads his
// rows for each task's amounts and icon (and errors on a task
// he lacks, the boss task among them). So the choice is a
// chatbox menu, the count an amount prompt, and the menu
// title, prompt and range line are our words.
//
// No Go producer answers slayer:task-offer today, so
// offerFor returns nil and masters assign as usual until
// one does.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	// offerAttribute is the offered tasks (OFFER_ATTRIBUTE).
	offerAttribute = "slayer:offered-tasks"
	// offerNPCAttribute is the NPC the player talked to, for
	// the line after the pick (not saved).
	offerNPCAttribute = "slayer:offer-npc"
	// offerMenuTitle is the choice menu's title (our words).
	offerMenuTitle = "Choose a Slayer task"
)

// offeredTask is one offered choice: master and slayer_task
// ids, boss id or 0.
type offeredTask struct {
	Master int
	Task   int
	Boss   int
}

// offerFor returns the offer content makes for this master,
// or nil when it makes none.
func (s *shared) offerFor(p *game.Player, master *Master) *SlayerTaskOfferEvent {
	if p == nil || master == nil || master.ID == mortimerID {
		return nil
	}
	req := &SlayerTaskOfferEvent{
		Player:     p,
		MasterID:   master.ID,
		Wilderness: master.Wilderness,
	}
	s.ask("slayer:task-offer", req)
	if req.Amount == nil || req.Choices <= 0 || req.Amount.Min < 1 || req.Amount.Max < req.Amount.Min {
		return nil
	}
	return req
}

// rollOffer is the tasks offered: `choices` of them, one a
// boss where the offer asks and one can be had.
func (s *shared) rollOffer(p *game.Player, master *Master, offer *SlayerTaskOfferEvent) []offeredTask {
	blocked := make(map[int]bool)
	for _, id := range s.blockedTaskIDs(p, master) {
		blocked[id] = true
	}
	var eligible []*MasterTaskRow
	for _, entry := range master.Tasks {
		if s.eligible(p, master, entry, blocked) {
			eligible = append(eligible, entry)
		}
	}
	var pool []*MasterTaskRow
	for _, entry := range eligible {
		if entry.Task == nil || entry.Task.ID != bossTaskID {
			pool = append(pool, entry)
		}
	}
	var bossRow *MasterTaskRow
	for _, entry := range eligible {
		if entry.Task != nil && entry.Task.ID == bossTaskID {
			bossRow = entry
			break
		}
	}
	bossID := 0
	if offer.Boss && bossRow != nil {
		bossID = s.rollBoss(p, offer.BossAllowed, master)
	}
	var rolled []offeredTask
	want := offer.Choices
	if bossID != 0 {
		want--
	}
	for len(rolled) < want && len(pool) > 0 {
		entry := s.weightedPick(pool)
		if entry == nil {
			break
		}
		for i, e := range pool {
			if e == entry {
				pool = append(pool[:i], pool[i+1:]...)
				break
			}
		}
		rolled = append(rolled, offeredTask{Master: master.ID, Task: entry.Task.ID, Boss: 0})
	}
	if bossID != 0 {
		rolled = append(rolled, offeredTask{Master: master.ID, Task: bossTaskID, Boss: bossID})
	}
	return rolled
}

// storedOffer returns the waiting offered tasks, or none.
//
// The stored shape is []map[string]int: a slice of structs
// fails the persist layer's cloneAttribute rule (structs are
// not plain objects), so a pending offer stored as
// []offeredTask would abort the whole player save, and a
// loaded value decodes as []any of map[string]any. The
// in-memory []offeredTask shape is accepted too, for values
// set before the stored shape landed.
func storedOffer(p *game.Player) []offeredTask {
	switch value := attr(p, offerAttribute).(type) {
	case []offeredTask:
		return value
	case []map[string]int:
		out := make([]offeredTask, 0, len(value))
		for _, m := range value {
			out = append(out, offeredTask{Master: m["Master"], Task: m["Task"], Boss: m["Boss"]})
		}
		return out
	case []any:
		out := make([]offeredTask, 0, len(value))
		for _, raw := range value {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, offeredTask{Master: offerInt(m["Master"]), Task: offerInt(m["Task"]), Boss: offerInt(m["Boss"])})
		}
		return out
	}
	return nil
}

// offerInt reads one offer field from a loaded map: a JSON
// number decodes as float64, an in-memory value as int.
func offerInt(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// toStoredOffer converts rolled choices to the stored shape.
func toStoredOffer(rolled []offeredTask) []map[string]int {
	out := make([]map[string]int, 0, len(rolled))
	for _, choice := range rolled {
		out = append(out, map[string]int{"Master": choice.Master, "Task": choice.Task, "Boss": choice.Boss})
	}
	return out
}

// clearOffer clears the waiting offer.
func clearOffer(p *game.Player) { setAttr(p, offerAttribute, []map[string]int{}) }

// entryForOffer is the master's row for an offered choice,
// while the player could still get it; else nil.
func (s *shared) entryForOffer(p *game.Player, master *Master, choice offeredTask, blocked map[int]bool) *MasterTaskRow {
	if choice.Master != master.ID {
		return nil
	}
	var entry *MasterTaskRow
	for _, row := range master.Tasks {
		if row.Task != nil && row.Task.ID == choice.Task {
			entry = row
			break
		}
	}
	if entry == nil || !s.eligible(p, master, entry, blocked) {
		return nil
	}
	// A saved boss the master no longer gives (Krystilia's
	// are the Wilderness ones) is rolled again.
	if choice.Boss != 0 {
		found := false
		for _, bossID := range s.bossChoices(p, master) {
			if bossID == choice.Boss {
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return entry
}

// currentOffer is the waiting offer for this master if every
// choice still stands, else a new roll (saved).
func (s *shared) currentOffer(p *game.Player, master *Master, offer *SlayerTaskOfferEvent) []offeredTask {
	waiting := storedOffer(p)
	blocked := make(map[int]bool)
	for _, id := range s.blockedTaskIDs(p, master) {
		blocked[id] = true
	}
	if len(waiting) > 0 {
		allStand := true
		for _, choice := range waiting {
			if s.entryForOffer(p, master, choice, blocked) == nil {
				allStand = false
				break
			}
		}
		if allStand {
			return waiting
		}
	}
	rolled := s.rollOffer(p, master, offer)
	setAttr(p, offerAttribute, toStoredOffer(rolled))
	return rolled
}

// offerLabel is a choice's name in the menu: the boss's or
// the task's, as the masters' lines name them.
func (s *shared) offerLabel(choice offeredTask) string {
	if s.tables == nil {
		return ""
	}
	if choice.Boss != 0 {
		if row, ok := s.tables.Bosses[choice.Boss]; ok && row != nil {
			return row.DisplayName
		}
		return ""
	}
	if row, ok := s.tables.TaskByID[choice.Task]; ok && row != nil {
		return row.DisplayName
	}
	return ""
}

// offerSay says the master's line from the NPC the player
// talked to, or as a message when there was none (a remote
// task).
func (s *shared) offerSay(p *game.Player, text string) {
	if p == nil {
		return
	}
	npcID, _ := attr(p, offerNPCAttribute).(int)
	if npcID == 0 {
		s.message(p, text)
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewNpcDialogue(0, npcID, text))
	builder.Add(game.NewEndDialogue(1))
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// openOffer offers the tasks instead of the master's
// assignment, when content makes an offer. Returns false
// when there is none (the master assigns as usual); true
// once handled, the menu shown or the master's refusal said.
func (s *shared) openOffer(p *game.Player, master *Master, npcID int) bool {
	offer := s.offerFor(p, master)
	if offer == nil {
		return false
	}
	setAttr(p, offerNPCAttribute, npcID)
	choices := s.currentOffer(p, master, offer)
	if len(choices) == 0 {
		clearOffer(p)
		s.offerSay(p, fmt.Sprintf("%s was unable to give you a Slayer task. Please try again later.", master.Names[0]))
		return true
	}
	var pairs []any
	for _, choice := range choices {
		choice := choice
		pairs = append(pairs, s.offerLabel(choice), plugins.PromptCallback(func(_ *game.Player, _ int, _ string) {
			s.pickOffer(p, master, choice)
		}))
	}
	s.api.SendMultiChatboxPrompt(p, offerMenuTitle, pairs...)
	return true
}

// pickOffer is a menu pick: ask how many, then set the task
// (or say why not).
func (s *shared) pickOffer(p *game.Player, master *Master, choice offeredTask) {
	offer := s.offerFor(p, master)
	if offer == nil || s.current(p).Row != nil {
		return
	}
	held := false
	for _, c := range storedOffer(p) {
		if c == choice {
			held = true
			break
		}
	}
	if !held || s.entryForOffer(p, master, choice, s.blockedSet(p, master)) == nil {
		return
	}
	min, max := offer.Amount.Min, offer.Amount.Max
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero:     true,
		AcceptsNegative: true,
		Execute: func(count int) {
			s.chosenOfferAmount(p, master, choice, count)
		},
	})
	if p.Session != nil {
		p.Session.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{
			protocol.ScriptArgString(fmt.Sprintf("How many would you like to slay? (%d-%d)", min, max)),
		}))
	}
}

// blockedSet is the blocked task ids as a set.
func (s *shared) blockedSet(p *game.Player, master *Master) map[int]bool {
	set := make(map[int]bool)
	for _, id := range s.blockedTaskIDs(p, master) {
		set[id] = true
	}
	return set
}

// chosenOfferAmount sets the task for a picked count, or
// says why not.
func (s *shared) chosenOfferAmount(p *game.Player, master *Master, choice offeredTask, count int) {
	offer := s.offerFor(p, master)
	if offer == nil || s.current(p).Row != nil {
		return
	}
	held := false
	for _, c := range storedOffer(p) {
		if c == choice {
			held = true
			break
		}
	}
	if !held {
		return
	}
	entry := s.entryForOffer(p, master, choice, s.blockedSet(p, master))
	if entry == nil {
		return
	}
	min, max := offer.Amount.Min, offer.Amount.Max
	if count < min || count > max {
		s.message(p, fmt.Sprintf("You must choose an amount between %d and %d.", min, max))
		return
	}
	clearOffer(p)
	s.offerSay(p, s.assignPicked(p, master, entry, choice.Boss, count))
}

// taskAssignedOffer spends the waiting offer on any task
// assigned (an offered pick, Mortimer's choice, a quest's).
func (s *shared) taskAssignedOffer(payload any) {
	req, ok := payload.(*SlayerTaskAssignedEvent)
	if !ok || req == nil || req.Player == nil {
		return
	}
	clearOffer(req.Player)
}

// registerOffer wires Offer.
func (s *shared) registerOffer() {
	// The offered tasks persist (Offer.Slayer.js:169, default
	// []) in the stored []map[string]int shape: a struct
	// slice fails the persist layer's cloneAttribute rule.
	s.api.PersistAttribute(offerAttribute, []map[string]int{})
	s.api.OnCustomEvent("slayer:task-assigned", s.taskAssignedOffer)
}
