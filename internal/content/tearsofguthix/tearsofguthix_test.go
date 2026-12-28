package tearsofguthix

import (
	"fmt"
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	calls    []string
	varbits  map[int]int
}

func (f *fakeSession) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}
func (f *fakeSession) CloseSubInterface(uid int) { f.record("close %d", uid) }
func (f *fakeSession) SendTabInterface(tabID, interfaceID int) {
	f.record("tab %d %d", tabID, interfaceID)
}
func (f *fakeSession) SendInterfaceScriptArgs(scriptID int, args []int) {
	f.record("script %d %v", scriptID, args)
}
func (f *fakeSession) SendGameframeTabSetup(group int) { f.record("tabsetup %d", group) }
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
	f.record("varbit %d=%d", id, value)
}
func (f *fakeSession) GetVarbit(id int) int  { return f.varbits[id] }
func (f *fakeSession) SendInterfaceRemoval() { f.record("removal") }
func (f *fakeSession) SendObjectAnimation(objID, x, y, z, objType, objFace, animID int) {
	f.record("objanim %d %d,%d,%d %d", objID, x, y, z, animID)
}
func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}
func (f *fakeSession) called(substr string) bool {
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

type fakeObjects struct{ registered []plugins.GameObject }

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.registered = append(f.registered, obj)
}
func (f *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	return game.NewGameObject(id, loc, 10, 0, nil)
}

type emitted struct {
	name    string
	payload any
}

func testState() (*state, *[]emitted) {
	s := newState()
	s.randFloat = func() float64 { return 0 }
	s.tasks = game.NewTaskManager()
	s.objects = &fakeObjects{}
	var emits []emitted
	s.emit = func(name string, payload any) {
		emits = append(emits, emitted{name, payload})
		// Answer the cross-plugin queries the way their owners do.
		if m, ok := payload.(map[string]any); ok {
			switch name {
			case "construction:owns-house":
				m["owns"] = true
			}
		}
	}
	return s, &emits
}

func testPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, outsideTile)
	sess := &fakeSession{varbits: map[int]int{questCompleteVarbit: questCompleteValue}}
	p.Session = sess
	p.SetAttribute(questPointsAttribute, 100)
	return p, sess
}

// enterCave puts the player inside, past the walk-in queue.
func enterCave(t *testing.T, s *state, p *game.Player, options Options) *visit {
	t.Helper()
	s.enter(p, options)
	g := s.games[p]
	if g == nil {
		t.Fatal("enter did not start a visit")
	}
	p.MovementQueue().Reset(true)
	p.SetLocation(centreTile)
	return g
}

func processTick(g *visit, p *game.Player) { g.area.Area.Process(p) }

func collectAt(s *state, p *game.Player, x, y int) {
	s.collectFrom(&plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: x, Y: y, Z: cavePlane},
	})
}

func TestPluginRegistration(t *testing.T) {
	if Plugin.Name != "TearsOfGuthix" || !Plugin.Members {
		t.Fatalf("plugin = %+v", Plugin)
	}
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{
		Logger: log.New(io.Discard, "", 0), MembersWorld: true,
	})
	hub.Load()
}

func TestStreams(t *testing.T) {
	changes := 0
	st := newStreams(func() float64 { return 0 }, func(int, colour) { changes++ })
	counts := map[colour]int{}
	for i := range walls {
		counts[st.colourAt(i)]++
	}
	if counts[blue] != 3 || counts[green] != 3 || counts[none] != 3 {
		t.Fatalf("initial counts = %v", counts)
	}
	if len(st.sequence()) != 6 {
		t.Fatalf("sequence = %v", st.sequence())
	}
	for tick := 0; tick < 16*4; tick++ {
		st.tickStreams()
		counts = map[colour]int{}
		for i := range walls {
			counts[st.colourAt(i)]++
		}
		if counts[blue] != 3 || counts[green] != 3 || counts[none] != 3 {
			t.Fatalf("tick %d counts = %v", tick, counts)
		}
	}
	// Six streams move per 16 ticks, two redraws each.
	if changes != 6*4*2 {
		t.Fatalf("redraws = %d, want %d", changes, 6*4*2)
	}
	if wallAt(3257, 9520) != 0 || wallAt(3261, 9516) != 5 || wallAt(3257, 9514) != 6 ||
		wallAt(3252, 9516) != -1 {
		t.Fatal("wallAt mismatch")
	}
}

func TestXPPerTearAndLowestSkill(t *testing.T) {
	for xp, want := range map[int]float64{0: 10, 26: 10, 27: 10.1, 2700: 20, 135000: 60, 200000000: 60} {
		if got := xpPerTear(xp); got != want {
			t.Errorf("xpPerTear(%d) = %v, want %v", xp, got, want)
		}
	}
	s, _ := testState()
	p, _ := testPlayer("p")
	// Everything at 0 XP: Attack wins the tie, but Herblore,
	// Runecrafting and Sailing are gated and Construction
	// needs a house (the fake emit answers owns=true).
	lowest, xp, ok := s.lowestSkill(p)
	if !ok || lowest.id != game.SkillAttack || xp != 0 {
		t.Fatalf("lowest = %+v xp=%d ok=%v", lowest, xp, ok)
	}
	for _, info := range skillOrder {
		p.Skills().SetExperience(info.id, 1000)
	}
	p.Skills().SetExperience(game.SkillHerblore, 0)
	p.Skills().SetExperience(game.SkillSailing, 0)
	lowest, _, _ = s.lowestSkill(p)
	if lowest.id == game.SkillHerblore || lowest.id == game.SkillSailing {
		t.Fatalf("gated skill picked: %d", lowest.id)
	}
	p.SetAttribute("quest.druidic_ritual.stage", 4)
	lowest, _, _ = s.lowestSkill(p)
	if lowest.id != game.SkillHerblore {
		t.Fatalf("lowest after Druidic Ritual = %d, want Herblore", lowest.id)
	}
}

func TestEligibility(t *testing.T) {
	s, _ := testState()
	s.nowMs = func() int64 { return 100 * 86400000 }
	p, _ := testPlayer("p")
	if e := s.eligibilityOf(p); e.daysLeft != 0 || !e.adventures {
		t.Fatalf("first visit = %+v", e)
	}
	p.SetAttribute(lastVisitAttribute, map[string]any{
		"day": int64(100), "questPoints": 100, "totalXp": totalXP(p),
	})
	if e := s.eligibilityOf(p); e.daysLeft != 7 || e.adventures || e.xpDue != 100000 {
		t.Fatalf("same day = %+v", e)
	}
	s.nowMs = func() int64 { return 107 * 86400000 }
	if e := s.eligibilityOf(p); e.daysLeft != 0 || e.adventures {
		t.Fatalf("day 7 no adventures = %+v", e)
	}
	p.SetAttribute(questPointsAttribute, 101)
	if e := s.eligibilityOf(p); !e.adventures {
		t.Fatalf("quest point gained = %+v", e)
	}
	p.SetAttribute(questPointsAttribute, 100)
	p.Skills().SetExperience(game.SkillAttack, p.Skills().Experience(game.SkillAttack)+100000)
	if e := s.eligibilityOf(p); !e.adventures || e.xpDue != 0 {
		t.Fatalf("100k XP gained = %+v", e)
	}
}

func TestEnterCollectDrink(t *testing.T) {
	s, emits := testState()
	s.nowMs = func() int64 { return 100 * 86400000 }
	p, sess := testPlayer("p")
	for _, info := range skillOrder {
		p.Skills().SetExperience(info.id, 2700)
	}
	p.Skills().SetExperience(game.SkillFishing, 0)
	g := enterCave(t, s, p, Options{})
	if p.Equipment().ItemAt(game.WeaponSlot).ID() != stoneBowlID {
		t.Fatal("bowl not held")
	}
	if sess.varbits[collectingVarbit] != 1 || sess.varbits[countdownVarbit] != 100 {
		t.Fatalf("varbits = %v", sess.varbits)
	}
	if !sess.called(fmt.Sprintf("tab %d %d", equipmentTab, tearsPanelGroup)) {
		t.Fatalf("tears panel not shown: %v", sess.calls)
	}
	if objs := s.objects.(*fakeObjects); len(objs.registered) != 9 {
		t.Fatalf("wall decorations drawn = %d, want 9", len(objs.registered))
	}
	// Blue wall (3257,9520 starts blue): a tear a tick.
	collectAt(s, p, 3257, 9520)
	processTick(g, p)
	processTick(g, p)
	if g.tears != 2 || sess.varbits[tearsVarbit] != 2 {
		t.Fatalf("tears = %d varbit %d", g.tears, sess.varbits[tearsVarbit])
	}
	if sess.varbits[countdownVarbit] != 98 {
		t.Fatalf("countdown = %d, want 98", sess.varbits[countdownVarbit])
	}
	// Green wall takes one away; moving stops collecting.
	collectAt(s, p, 3257, 9514)
	processTick(g, p)
	if g.tears != 1 {
		t.Fatalf("tears after green = %d", g.tears)
	}
	p.SetLocation(game.Location{X: 3258, Y: 9517, Z: cavePlane})
	processTick(g, p)
	if g.wall != -1 || g.tears != 1 {
		t.Fatalf("collecting did not stop on move: wall=%d tears=%d", g.wall, g.tears)
	}
	// Ask to leave, walk out, drink.
	s.finish(p)
	p.MovementQueue().Reset(true)
	p.SetLocation(outsideTile)
	processTick(g, p) // leaving at outside: area leave -> drink scheduled
	s.tasks.Process(1)
	s.tasks.Process(2)
	s.tasks.Process(3)
	if s.isPlaying(p) {
		t.Fatal("visit not cleaned up after drink")
	}
	if got := p.Skills().Experience(game.SkillFishing); got != 10 {
		t.Fatalf("fishing XP = %d, want 10 (1 tear at 10/tear)", got)
	}
	if !sess.has("You feel more healthy.") && !sess.has("You gain a deep understanding of the creatures of the sea.") {
		t.Fatalf("skill message missing: %v", sess.messages)
	}
	if attrNumber(p, personalBestAttribute) != 1 {
		t.Fatal("personal best not saved")
	}
	if _, ok := p.GetAttribute(lastVisitAttribute).(map[string]any); !ok {
		t.Fatal("last visit not saved")
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() != -1 {
		t.Fatal("bowl not removed")
	}
	if !sess.called(fmt.Sprintf("tab %d %d", equipmentTab, equipmentGroup)) {
		t.Fatalf("tabs not restored: %v", sess.calls)
	}
	_ = emits
}

func TestTimerExpiryAndGoalRun(t *testing.T) {
	s, _ := testState()
	p, _ := testPlayer("p")
	p.SetAttribute(questPointsAttribute, 2)
	g := enterCave(t, s, p, Options{})
	processTick(g, p)
	if g.leaving {
		t.Fatal("left early")
	}
	processTick(g, p)
	if !g.leaving {
		t.Fatal("timer expiry did not finish")
	}
	// Logout mid-leave drinks nothing, visit unused.
	s.logout(p)
	if s.isPlaying(p) || p.GetAttribute(lastVisitAttribute) != nil {
		t.Fatal("logout kept the visit")
	}
	if p.Location() != outsideTile {
		t.Fatalf("logout location = %v", p.Location())
	}

	// Quest-goal run.
	p2, _ := testPlayer("p2")
	reached := false
	g2 := enterCave(t, s, p2, Options{Goal: 2, OnGoal: func(*game.Player) { reached = true }})
	if !s.isQuestRun(p2) {
		t.Fatal("not a quest run")
	}
	collectAt(s, p2, 3257, 9520)
	processTick(g2, p2)
	processTick(g2, p2)
	if !g2.reached || !g2.leaving {
		t.Fatalf("goal not reached: %+v", g2)
	}
	p2.MovementQueue().Reset(true)
	p2.SetLocation(outsideTile)
	processTick(g2, p2)
	if !reached || s.isPlaying(p2) {
		t.Fatal("onGoal not called / visit kept")
	}
	if p2.GetAttribute(lastVisitAttribute) != nil {
		t.Fatal("quest run used the weekly visit")
	}
}

func TestDeathAndLoginCleanup(t *testing.T) {
	s, _ := testState()
	p, sess := testPlayer("p")
	enterCave(t, s, p, Options{})
	s.death(p)
	if s.isPlaying(p) || p.Equipment().ItemAt(game.WeaponSlot).ID() != -1 {
		t.Fatal("death did not clean up")
	}
	// Login inside the cave with a bowl: moved out, bowl gone,
	// personal best resent.
	p.SetLocation(centreTile)
	holdBowl(p, true)
	p.SetAttribute(personalBestAttribute, 42)
	s.caveLogin(p)
	if p.Location() != outsideTile || p.Equipment().ItemAt(game.WeaponSlot).ID() != -1 {
		t.Fatal("login cleanup failed")
	}
	if sess.varbits[personalBestVarbit] != 42 {
		t.Fatalf("PB varbit = %d", sess.varbits[personalBestVarbit])
	}
}

func TestJunaConditionsAndChoices(t *testing.T) {
	s, _ := testState()
	s.nowMs = func() int64 { return 100 * 86400000 }
	p, sess := testPlayer("p")
	cond := func(stepID, text string) *bool {
		return s.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: junaNPCID},
			StepID:             stepID, Text: text,
		})
	}
	if got := cond(stepEligible, ""); got == nil || !*got {
		t.Fatal("first visit not eligible")
	}
	if got := cond(stepHands, ""); got == nil || *got {
		t.Fatal("empty hands answered full")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(4151, 1))
	if got := cond(stepHands, ""); got == nil || !*got {
		t.Fatal("full hands not answered")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))
	if got := cond(stepSailingEmbargo, ""); got == nil || *got {
		t.Fatal("sailing embargo not false")
	}
	if got := cond(stepHasIcon, ""); got == nil || *got {
		t.Fatal("icon answered without icon")
	}
	p.Inventory().Adds(guthixianIconID, 1)
	if got := cond(stepHasIcon, ""); got == nil || !*got {
		t.Fatal("icon not answered")
	}
	// Stories prose + choices.
	if got := cond("", "If the player has not asked Juna to tell them a story before:"); got == nil || !*got {
		t.Fatal("never-asked prose")
	}
	s.onConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: junaNPCID, StepID: stepFirstStory,
	})
	if stories(p) != 1 || sess.varbits[storiesVarbit] != 1 {
		t.Fatal("first story not recorded")
	}
	s.onChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: junaNPCID, Option: newStoryOption})
	s.onChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: junaNPCID, Option: newStoryOption})
	s.onChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: junaNPCID, Option: newStoryOption})
	if stories(p) != 3 {
		t.Fatalf("stories = %d, want capped 3", stories(p))
	}
	s.onChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: junaNPCID, Option: remindersOnOption})
	if got := cond("", "If the player has turned on the weekly reminders:"); got == nil || !*got {
		t.Fatal("reminders prose")
	}
	// Quest not done: no answers at all.
	sess.varbits[questCompleteVarbit] = 1
	if got := cond(stepEligible, ""); got != nil {
		t.Fatal("answered before quest complete")
	}
	sess.varbits[questCompleteVarbit] = questCompleteValue
	// Variant: only in-cave answers.
	if v := s.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: junaNPCID}); v != nil {
		t.Fatalf("variant outside cave = %+v", v)
	}
	enterCave(t, s, p, Options{})
	if v := s.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: junaNPCID}); v == nil || v.Variant != inCaveVariant {
		t.Fatalf("variant in cave = %+v", v)
	}
	s.logout(p)
}

func TestJunaActionsStoryJournalReminder(t *testing.T) {
	s, emits := testState()
	s.nowMs = func() int64 { return 100 * 86400000 }
	p, sess := testPlayer("p")
	// Enter action with full hands refuses.
	p.Equipment().SetItem(game.ShieldSlot, game.NewItem(1201, 1))
	act := &game.NpcDialogueActionEvent{Player: p, NPCID: junaNPCID, StepID: stepEnter}
	s.onAction(act)
	if !act.Handled || !act.End || s.isPlaying(p) ||
		!sess.has("You must have both hands free to hold the bowl.") {
		t.Fatalf("full-hands enter: %+v %v", act, sess.messages)
	}
	p.Equipment().SetItem(game.ShieldSlot, game.NewItem(-1, 0))
	s.onAction(&game.NpcDialogueActionEvent{Player: p, NPCID: junaNPCID, StepID: stepEnter})
	if !s.isPlaying(p) {
		t.Fatal("enter action did not enter")
	}
	// Leave action finishes.
	p.MovementQueue().Reset(true)
	p.SetLocation(centreTile)
	s.onAction(&game.NpcDialogueActionEvent{Player: p, NPCID: junaNPCID, StepID: stepLeave})
	if g := s.games[p]; g == nil || !g.leaving {
		t.Fatal("leave action did not finish")
	}
	s.logout(p)
	// Story right-click emits the verdict start.
	*emits = nil
	s.tellStory(&plugins.ObjectInteractionEvent{Player: p})
	if len(*emits) != 1 || (*emits)[0].name != "npc-dialogue:start" {
		t.Fatalf("story emits = %+v", *emits)
	}
	req := (*emits)[0].payload.(*game.StartNamedRequest)
	if req.Variant != standardVariant || req.Select == nil {
		t.Fatalf("story request = %+v", req)
	}
	if via, _ := p.GetAttribute(viaStoryAttribute).(bool); !via {
		t.Fatal("via-story not set")
	}
	// verdictSteps keeps only the Okay... conditions.
	steps := []definition.DialogueStep{{Type: "choice", Options: []definition.DialogueOptionStep{
		{Text: okayOption, Steps: []definition.DialogueStep{
			{Type: "condition", ID: "a"}, {Type: "line"}, {Type: "condition", ID: "b"},
		}},
		{Text: "No.", Steps: []definition.DialogueStep{{Type: "condition", ID: "c"}}},
	}}}
	if got := verdictSteps(steps); len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("verdictSteps = %+v", got)
	}
	// Journal + reminder + xp-due message + fill line.
	p.SetAttribute(lastVisitAttribute, map[string]any{
		"day": int64(99), "questPoints": 100, "totalXp": totalXP(p),
	})
	request := map[string]any{"player": p, "lines": []string{}}
	s.journal(request)
	lines := request["lines"].([]string)
	if len(lines) != 2 || !strings.Contains(lines[0], "in 6 days") ||
		!strings.Contains(lines[1], "100,000 XP") {
		t.Fatalf("journal lines = %v", lines)
	}
	msg := &game.NpcDialogueActionEvent{
		Player: p, NPCID: junaNPCID, StepID: "mr8z1y",
		Text: "You need [experience due] more experience.",
	}
	s.onAction(msg)
	if !msg.Handled || !sess.has("You need 100,000 more experience.") {
		t.Fatalf("xp due message: %v", sess.messages)
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: junaNPCID, Text: "Come back [tomorrow/in [amount] days].",
	}
	s.fillLine(line)
	if line.Text != "Come back in 6 days." {
		t.Fatalf("fillLine = %q", line.Text)
	}
	// Reminder fires once when eligible.
	p.SetAttribute(lastVisitAttribute, nil)
	p.SetAttribute(remindersAttribute, true)
	s.junaLogin(p)
	if !sess.has("You are eligible to drink from the Tears of Guthix.") {
		t.Fatalf("reminder missing: %v", sess.messages)
	}
	count := len(sess.messages)
	s.junaLogin(p)
	if len(sess.messages) != count {
		t.Fatal("reminder repeated same day")
	}
}
