package sailing

// Phase 62 slice F (Charting) tests: spot XP and sea
// bonus completion, charted-set persistence with the
// tutor's ocean bonus, the mermaid riddle flow, the
// current duck route and run, and the drink crate gate.

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type chartTicks struct {
	s     *shared
	cycle int64
}

func (d *chartTicks) run(n int) {
	for i := 0; i < n; i++ {
		d.cycle++
		d.s.tasks.Process(d.cycle)
	}
}

func chartTestWorld(t *testing.T) (*shared, *game.Sailing, *plugins.Hub, *chartTicks) {
	t.Helper()
	s, core, hub := newSailingTestWorld(t)
	if !s.chartData() {
		t.Fatal("chartData did not build from the real tables")
	}
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		npc.SetHitpoints(100)
		return npc
	})
	return s, core, hub, &chartTicks{s: s}
}

func sailingXP(p *game.Player) int {
	return p.Skills().Experience(game.SkillSailing)
}

func setSailingLevel(p *game.Player, level int) {
	p.Skills().SetMaxLevels(game.SkillSailing, level, false)
	p.Skills().SetCurrentLevel(game.SkillSailing, level, false)
}

func messagesContain(session *fakeSession, text string) bool {
	for _, message := range session.messages {
		if strings.Contains(message, text) {
			return true
		}
	}
	return false
}

// dialogueTexts advances the player's dialogue to its
// end, collecting the lines shown.
func dialogueTexts(p *game.Player) []string {
	var texts []string
	for i := 0; i < 40; i++ {
		current := p.GetDialogueManager().GetCurrent()
		if current == nil {
			break
		}
		if withText, ok := current.(interface{ GetText() string }); ok {
			texts = append(texts, withText.GetText())
		}
		p.GetDialogueManager().Advance()
	}
	return texts
}

func textsContain(texts []string, part string) bool {
	for _, text := range texts {
		if strings.Contains(text, part) {
			return true
		}
	}
	return false
}

// advanceToPrompt advances the dialogue until a
// multi-chatbox prompt is pending.
func advanceToPrompt(t *testing.T, hub *plugins.Hub, p *game.Player) {
	t.Helper()
	prompts := hub.MultiChatboxPrompt()
	for i := 0; i < 40; i++ {
		if _, _, ok := prompts.GetPending(p); ok {
			return
		}
		p.GetDialogueManager().Advance()
	}
	t.Fatal("no prompt became pending")
}

func answerPrompt(t *testing.T, hub *plugins.Hub, p *game.Player, option int) {
	t.Helper()
	if !hub.MultiChatboxPrompt().HandleInterfaceActionClick(p, game.OptionsWidgetID, option+1, 219) {
		t.Fatalf("prompt option %d was not consumed", option)
	}
}

func smallestSea(s *shared) *chartSea {
	var best *chartSea
	for _, sea := range s.chartState.seasByRow {
		if len(sea.spots) == 0 {
			continue
		}
		hasPlain := false
		for _, spot := range sea.spots {
			if !spot.repeatXP {
				hasPlain = true
			}
		}
		if !hasPlain {
			continue
		}
		if best == nil || len(sea.spots) < len(best.spots) {
			best = sea
		}
	}
	return best
}

func TestChartSpotXPAndSeaBonus(t *testing.T) {
	s, _, _, _ := chartTestWorld(t)
	p, session := newSailingTestPlayer("charter")
	sea := smallestSea(s)
	if sea == nil {
		t.Fatal("no sea with spots")
	}
	var last *chartSpot
	for _, spot := range sea.spots {
		if !spot.repeatXP {
			last = spot
		}
	}
	for _, spot := range sea.spots {
		if spot != last {
			s.markChart(p, spot)
		}
	}
	before := sailingXP(p)
	if !s.completeChart(p, last, nil) {
		t.Fatal("completeChart did not newly chart the last spot")
	}
	want := int(s.chartXPFor(last) + s.seaBonusXp(sea))
	if got := sailingXP(p) - before; got != want {
		t.Fatalf("XP delta = %d, want spot %v + sea bonus %v = %d", got, s.chartXPFor(last), s.seaBonusXp(sea), want)
	}
	for _, text := range []string{
		"Charting complete: ",
		sea.name + " charting completion:",
		"You have completed charting a sea:",
		"You are awarded an additional",
	} {
		if !messagesContain(session, text) {
			t.Fatalf("messages missing %q: %v", text, session.messages)
		}
	}
	if session.varps[varpChartSpots+(last.uid>>5)]&(1<<uint(last.uid&31)) == 0 {
		t.Fatal("spot varp bit not set")
	}
	if session.varps[varpChartSeaComplete+(sea.uid>>5)*2]&(1<<uint(sea.uid&31)) == 0 {
		t.Fatal("sea completion varp bit not set")
	}
	if session.varps[varpChartTotalEntries] != len(sea.spots) {
		t.Fatalf("total entries = %d, want %d", session.varps[varpChartTotalEntries], len(sea.spots))
	}
	// A charted spot with no repeat XP pays nothing again.
	before = sailingXP(p)
	if s.completeChart(p, last, nil) {
		t.Fatal("re-charting reported newly charted")
	}
	if sailingXP(p) != before {
		t.Fatal("re-charting a plain spot paid XP")
	}
}

func TestChartDuckRepeatXP(t *testing.T) {
	s, _, _, _ := chartTestWorld(t)
	p, _ := newSailingTestPlayer("repeater")
	var duck *chartSpot
	for _, spot := range s.spotsOfType("current_duck") {
		if spot.repeatXP {
			duck = spot
			break
		}
	}
	if duck == nil {
		t.Fatal("no current duck spot carries repeat XP")
	}
	before := sailingXP(p)
	if !s.completeChart(p, duck, []string{}) {
		t.Fatal("first duck chart failed")
	}
	if got := sailingXP(p) - before; got != 125 {
		t.Fatalf("first duck XP = %d, want 125", got)
	}
	before = sailingXP(p)
	if s.completeChart(p, duck, []string{}) {
		t.Fatal("second duck chart reported newly charted")
	}
	if got := sailingXP(p) - before; got != 125 {
		t.Fatalf("repeat duck XP = %d, want 125", got)
	}
}

func TestChartPersistenceAndTutor(t *testing.T) {
	s, _, _, _ := chartTestWorld(t)
	p1, _ := newSailingTestPlayer("saver")
	spot := s.spotsOfType("generic")[0]
	if !s.completeChart(p1, spot, nil) {
		t.Fatal("completeChart failed")
	}
	// The saved attribute survives a JSON round trip.
	raw, err := json.Marshal(p1.GetAttribute(chartProgressAttribute))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	p2, session2 := newSailingTestPlayer("loader")
	p2.SetAttribute(chartProgressAttribute, saved)
	if !s.isCharted(p2, spot) {
		t.Fatal("charted spot did not survive the save round trip")
	}
	s.sendChartProgress(p2)
	if session2.varps[varpChartTotalEntries] != 1 {
		t.Fatalf("total entries after load = %d, want 1", session2.varps[varpChartTotalEntries])
	}
	if session2.varps[varpChartSpots+(spot.uid>>5)]&(1<<uint(spot.uid&31)) == 0 {
		t.Fatal("spot bit not resent after load")
	}

	// A fully charted ocean owes its bonus; Charles pays it.
	var ocean *chartSea
	for _, sea := range s.chartState.seasByRow {
		if sea.typ != seaTypeOcean && sea.typ != seaTypeMiscellaneous {
			continue
		}
		if spots := s.oceanSpots(sea); len(spots) > 0 && (ocean == nil || len(spots) < len(s.oceanSpots(ocean))) {
			ocean = sea
		}
	}
	if ocean == nil {
		t.Fatal("no ocean with spots")
	}
	p3, session3 := newSailingTestPlayer("claimer")
	spots := s.oceanSpots(ocean)
	for _, each := range spots[:len(spots)-1] {
		s.markChart(p3, each)
	}
	if !s.completeChart(p3, spots[len(spots)-1], nil) {
		t.Fatal("ocean's last spot did not chart")
	}
	progress := chartProgressOf(p3)
	if !intIn(progress.owed, ocean.row) {
		t.Fatalf("owed = %v, want ocean row %d", progress.owed, ocean.row)
	}
	if session3.varps[varpChartXPOwed]&(1<<uint(ocean.oceanID)) == 0 {
		t.Fatal("owed varp bit not set")
	}
	p3.Inventory().Add(game.NewItem(itemCaptainsLog, 1), true)
	setSailingLevel(p3, 99)
	owed, _, _, xp := s.tutorClaimable(p3)
	if !owed || xp != s.tables.Charting.OceanBonusXP[ocean.key] {
		t.Fatalf("claimable = owed %v xp %v, want %v", owed, xp, s.tables.Charting.OceanBonusXP[ocean.key])
	}
	condition := s.tutorAnswerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p3, NpcID: npcCharles},
		StepID:             tutorStepOwed,
		HasStepID:          true,
	})
	if condition == nil || !*condition {
		t.Fatal("owed condition did not answer true")
	}
	before := sailingXP(p3)
	s.tutorPay(p3)
	if got := sailingXP(p3) - before; got != int(xp) {
		t.Fatalf("tutor paid %d XP, want %d", got, int(xp))
	}
	progress = chartProgressOf(p3)
	if !intIn(progress.paid, ocean.row) || intIn(progress.owed, ocean.row) {
		t.Fatalf("after pay: paid %v owed %v", progress.paid, progress.owed)
	}
	if session3.varps[varpChartXPOwed]&(1<<uint(ocean.oceanID)) != 0 {
		t.Fatal("owed varp bit not cleared after pay")
	}
	if !messagesContain(session3, "You are awarded") {
		t.Fatal("award message missing")
	}
}

func TestMermaidRiddleAnswers(t *testing.T) {
	spot := &chartSpot{
		row: &ChartSpotRow{Mermaid: &ChartMermaidRow{
			Answers: MermaidAnswers{{1137, 1147}, {9444}},
		}},
		counts: []int{2, 1},
	}
	cases := []struct {
		given []mermaidAnswer
		want  bool
	}{
		{[]mermaidAnswer{{1137, 2}, {9444, 1}}, true},
		{[]mermaidAnswer{{9444, 1}, {1147, 2}}, true},  // any order, alternative id
		{[]mermaidAnswer{{1137, 1}, {9444, 1}}, false}, // wrong count
		{[]mermaidAnswer{{9999, 2}, {9444, 1}}, false}, // wrong item
		{[]mermaidAnswer{{1137, 2}}, false},            // missing answer
		{[]mermaidAnswer{{1137, 2}, {1137, 2}}, false}, // same answer twice
	}
	for i, tc := range cases {
		if got := mermaidIsRight(spot, tc.given); got != tc.want {
			t.Fatalf("case %d: isRight(%v) = %v, want %v", i, tc.given, got, tc.want)
		}
	}
	uncounted := &chartSpot{row: &ChartSpotRow{Mermaid: &ChartMermaidRow{Answers: MermaidAnswers{{42}}}}}
	if !mermaidIsRight(uncounted, []mermaidAnswer{{42, 0}}) {
		t.Fatal("uncounted single answer rejected")
	}
}

func mermaidTestGuide(t *testing.T, s *shared, spot *chartSpot) *game.NPC {
	t.Helper()
	guide := spot.row.Mermaid.Guide
	npc := game.NewNPC(npcMermaidFirst+guide-1, game.Location{X: spot.row.Mermaid.At[0], Y: spot.row.Mermaid.At[1], Z: 0})
	npc.SetRegistered(true)
	return npc
}

func equipDivingGear(p *game.Player) {
	p.Equipment().Set(0, game.NewItem(7534, 1))
	p.Equipment().Set(1, game.NewItem(7535, 1))
}

// chartItemDefs is a test item-definition source with
// names from the real cache (the coordinator's store
// adapter in production): the mermaid's count prompt
// reads the answer's name.
type chartItemDefs struct{ defs *cache.CacheDefinitions }

func (chartItemDefs) IsStackable(int) bool      { return false }
func (chartItemDefs) IsNoted(int) bool          { return false }
func (chartItemDefs) WeightGrams(int) int       { return 0 }
func (chartItemDefs) EquipmentSlot(int) int     { return -1 }
func (chartItemDefs) IsDoubleHanded(int) bool   { return false }
func (chartItemDefs) Requirements(int) []int    { return nil }
func (chartItemDefs) CombatRequirement(int) int { return 0 }
func (chartItemDefs) IsTradeable(int) bool      { return false }
func (chartItemDefs) IsSellable(int) bool       { return false }
func (chartItemDefs) IsDropable(int) bool       { return false }
func (chartItemDefs) UnNote(id int) int         { return id }
func (chartItemDefs) PlaceholderID(int) int     { return -1 }
func (d chartItemDefs) ItemName(id int) string {
	if id <= 0 || d.defs == nil {
		return ""
	}
	if item := d.defs.GetItem(id); item != nil {
		return item.Name
	}
	return ""
}

func installItemNames(s *shared, p *game.Player) {
	p.SetItemDefinitions(chartItemDefs{defs: s.tables.defs})
}

// diveToAsk drives a dive to the riddle prompt.
func diveToAsk(t *testing.T, s *shared, p *game.Player, npc *game.NPC) {
	t.Helper()
	if !s.mermaidDive(p, npc) {
		t.Fatal("mermaidDive refused")
	}
	for i := 0; i < 40; i++ {
		if p.GetEnteredSyntaxAction() != nil {
			return
		}
		p.GetDialogueManager().Advance()
	}
	t.Fatal("riddle prompt never armed")
}

func TestMermaidDiveFlow(t *testing.T) {
	s, _, _, ticks := chartTestWorld(t)
	spot := s.spotByKey("mermaid_guide_strait_of_khazard")
	if spot == nil || len(spot.counts) != 1 || spot.counts[0] != 5 {
		t.Fatalf("strait of khazard spot = %+v", spot)
	}
	answerID := spot.row.Mermaid.Answers[0][0]
	npc := mermaidTestGuide(t, s, spot)

	// Level gate.
	low, _ := newSailingTestPlayer("lowdiver")
	equipDivingGear(low)
	if !s.mermaidDive(low, npc) {
		t.Fatal("low-level dive not handled")
	}
	if texts := dialogueTexts(low); !textsContain(texts, "practised enough") {
		t.Fatalf("low-level dive lines = %v", texts)
	}
	if low.GetEnteredSyntaxAction() != nil {
		t.Fatal("low-level dive armed the riddle")
	}

	// Gear gate.
	bare, _ := newSailingTestPlayer("barediver")
	setSailingLevel(bare, mermaidLevel)
	if !s.mermaidDive(bare, npc) {
		t.Fatal("gearless dive not handled")
	}
	if texts := dialogueTexts(bare); !textsContain(texts, "diving equipment") {
		t.Fatalf("gearless dive lines = %v", texts)
	}

	// Wrong count: the riddle is asked again, nothing charts.
	wrong, _ := newSailingTestPlayer("wrongdiver")
	setSailingLevel(wrong, mermaidLevel)
	equipDivingGear(wrong)
	installItemNames(s, wrong)
	diveToAsk(t, s, wrong, npc)
	wrong.GetEnteredSyntaxAction().Execute(strconv.Itoa(answerID))
	if wrong.GetEnteredAmountAction() == nil {
		t.Fatal("count prompt not armed")
	}
	wrong.GetEnteredAmountAction().Execute(4)
	for i := 0; i < 40 && wrong.GetEnteredSyntaxAction() == nil; i++ {
		wrong.GetDialogueManager().Advance()
	}
	if wrong.GetEnteredSyntaxAction() == nil {
		t.Fatal("riddle not re-asked after a wrong answer")
	}
	ticks.run(12)
	if s.isCharted(wrong, spot) {
		t.Fatal("wrong answer charted the spot")
	}

	// Right answer: the escort charts it for 175 XP.
	p, _ := newSailingTestPlayer("diver")
	setSailingLevel(p, mermaidLevel)
	equipDivingGear(p)
	installItemNames(s, p)
	before := sailingXP(p)
	diveToAsk(t, s, p, npc)
	p.GetEnteredSyntaxAction().Execute(strconv.Itoa(answerID))
	p.GetEnteredAmountAction().Execute(5)
	ticks.run(12)
	if !s.isCharted(p, spot) {
		t.Fatal("right answer did not chart the spot")
	}
	if got := sailingXP(p) - before; got != 175 {
		t.Fatalf("dive XP = %d, want 175", got)
	}
}

func TestDuckRoute(t *testing.T) {
	route := [][2]int{{0, 0}, {3, 0}, {3, 3}, {5, 5}}
	steps := duckRouteSteps(route)
	want := [][2]int{{1, 0}, {2, 0}, {3, 0}, {3, 1}, {3, 2}, {3, 3}, {4, 4}, {5, 5}}
	if len(steps) != len(want) {
		t.Fatalf("steps = %v, want %v", steps, want)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("step %d = %v, want %v", i, steps[i], want[i])
		}
	}
	legs := duckLegStarts(route, steps)
	if len(legs) != 2 || !legs[3] || !legs[6] {
		t.Fatalf("leg starts = %v, want {3, 6}", legs)
	}

	s, _, _, _ := chartTestWorld(t)
	spot := s.spotByKey("current_duck_catherby_bay")
	if spot == nil || len(spot.row.Route) == 0 {
		t.Fatal("catherby duck spot missing")
	}
	steps = duckRouteSteps(spot.row.Route)
	end := spot.row.Route[len(spot.row.Route)-1]
	if steps[len(steps)-1] != end {
		t.Fatalf("route ends at %v, want %v", steps[len(steps)-1], end)
	}
	total := 0
	for i := 1; i < len(spot.row.Route); i++ {
		total += chebyshev(spot.row.Route[i][0], spot.row.Route[i][1], spot.row.Route[i-1][0], spot.row.Route[i-1][1])
	}
	if len(steps) != total {
		t.Fatalf("steps = %d, want %d", len(steps), total)
	}
}

func TestDuckRun(t *testing.T) {
	s, _, _, ticks := chartTestWorld(t)
	spot := s.spotByKey("current_duck_catherby_bay")
	p, session := newSailingTestPlayer("duckman")
	if !s.duckCanTrack(p, spot) {
		t.Fatal("catherby current should be trackable without the quest")
	}
	for _, other := range s.spotsOfType("current_duck") {
		if other.key != spot.key && s.duckCanTrack(p, other) {
			t.Fatalf("%s trackable without Current Affairs", other.key)
		}
	}
	p.Inventory().Add(game.NewItem(itemCurrentDuck, 1), true)
	s.duckRelease(p, spot)
	duck := s.ensureChart().ducks[p]
	if duck == nil {
		t.Fatal("duck was not released")
	}
	if p.Inventory().Contains(itemCurrentDuck) {
		t.Fatal("duck item still held after release")
	}
	if session.varbits[varbitHintArrow] != hintArrowDuck {
		t.Fatalf("hint arrow varbit = %d, want %d", session.varbits[varbitHintArrow], hintArrowDuck)
	}
	if s.duckResetAt(p) <= s.nowMillis() {
		t.Fatal("duck reset deadline not in the future")
	}
	toolHeld := false
	for _, slot := range p.GetSailing().Tools {
		if slot == duckToolSlot {
			toolHeld = true
		}
	}
	if !toolHeld {
		t.Fatal("duck tool slot not recorded")
	}

	ticks.run(2) // quack + swim start
	end := duck.steps[len(duck.steps)-1]
	duck.npc.SetLocation(game.Location{X: end[0], Y: end[1], Z: 0})
	ticks.run(3)
	if !duck.stopped {
		t.Fatal("duck did not stop at the route's end")
	}
	if duck.npc.ContentID() != npcDuckStopped {
		t.Fatalf("stopped duck id = %d, want %d", duck.npc.ContentID(), npcDuckStopped)
	}
	if !messagesContain(session, "comes to a stop") {
		t.Fatal("stopped message missing")
	}

	before := sailingXP(p)
	s.duckClimbAboard(p, duck)
	if !s.isCharted(p, spot) {
		t.Fatal("collecting the duck did not chart the current")
	}
	if got := sailingXP(p) - before; got != 125 {
		t.Fatalf("duck XP = %d, want 125", got)
	}
	if !p.Inventory().Contains(itemCurrentDuck) {
		t.Fatal("duck item not returned on collect")
	}
	if session.varps[varpDuckReset] != 0 {
		t.Fatalf("reset varp = %d, want 0", session.varps[varpDuckReset])
	}
	if s.ensureChart().ducks[p] != nil {
		t.Fatal("duck still out after collect")
	}

	// The tool slot is refused while a duck is out.
	p2, session2 := newSailingTestPlayer("waiter")
	p2.SetAttribute(attrDuckResetAt, s.nowMillis()+60000)
	event := &canTakeToolEvent{Player: p2, Slot: duckToolSlot, Allowed: true}
	s.duckCanTakeTool(event)
	if event.Allowed {
		t.Fatal("duck tool slot allowed while a duck is out")
	}
	if !messagesContain(session2, "current duck out at sea") {
		t.Fatal("can-take-tool refusal message missing")
	}
	other := &canTakeToolEvent{Player: p2, Slot: duckToolSlot + 1, Allowed: true}
	s.duckCanTakeTool(other)
	if !other.Allowed {
		t.Fatal("another tool slot was refused")
	}
}

func drinkTestSpot(s *shared) *chartSpot {
	for _, spot := range s.spotsOfType("drink_crate") {
		if spot.item <= 0 || spot.key == pryingTimesDrink || spot.key == fishierKey || spot.key == poteenDrink {
			continue
		}
		if spot.row.Drink != nil && spot.row.Drink.Effect == "" {
			return spot
		}
	}
	return nil
}

func TestDrinkCrateGateAndSwallow(t *testing.T) {
	s, _, hub, ticks := chartTestWorld(t)
	spot := drinkTestSpot(s)
	if spot == nil {
		t.Fatal("no plain drink spot")
	}
	loc := game.Location{X: spot.row.Location[0], Y: spot.row.Location[1], Z: 0}

	p, session := newSailingTestPlayer("drinker")
	pry := &plugins.ObjectInteractionEvent{Player: p, ObjectID: locDrinkCrate, ClickType: 1, Location: loc}
	s.drinkPryOpen(pry)
	if !pry.Handled {
		t.Fatal("pry-open not handled")
	}
	if !messagesContain(session, noCrowbarText) {
		t.Fatalf("no-crowbar box missing: %v", session.messages)
	}
	// With a crowbar the Prying Times gate still fails closed.
	p.Inventory().Add(game.NewItem(itemCrowbar, 1), true)
	session.messages = nil
	s.drinkPryOpen(&plugins.ObjectInteractionEvent{Player: p, ObjectID: locDrinkCrate, ClickType: 1, Location: loc})
	if !messagesContain(session, noCrowbarText) {
		t.Fatal("quest gate did not answer the no-crowbar box")
	}
	if p.Inventory().Contains(spot.item) || s.isCharted(p, spot) {
		t.Fatal("crate opened under the quest gate")
	}

	// Drinking with the warning dismissed charts for 75 XP.
	p.Inventory().Add(game.NewItem(spot.item, 1), true)
	p.SetAttribute(attrDrinkNoWarning, true)
	slot := p.Inventory().GetSlotForItemID(spot.item)
	before := sailingXP(p)
	drink := &plugins.PluginItemActionEvent{Player: p, ItemID: spot.item, Slot: slot, ClickType: 1, Option: "Drink"}
	s.drinkAction(drink)
	if !drink.Handled {
		t.Fatal("drink not handled")
	}
	if !s.isCharted(p, spot) {
		t.Fatal("drink did not chart")
	}
	if got := sailingXP(p) - before; got != 75 {
		t.Fatalf("drink XP = %d, want 75", got)
	}
	if p.Inventory().Contains(spot.item) {
		t.Fatal("bottle not consumed")
	}

	// The warning choice: No leaves the bottle; "don't ask
	// again" drinks and dismisses the warning for good.
	p2, session2 := newSailingTestPlayer("warner")
	p2.Inventory().Add(game.NewItem(spot.item, 1), true)
	slot = p2.Inventory().GetSlotForItemID(spot.item)
	s.drinkAction(&plugins.PluginItemActionEvent{Player: p2, ItemID: spot.item, Slot: slot, ClickType: 1, Option: "Drink"})
	if s.isCharted(p2, spot) {
		t.Fatal("drink charted before the warning was answered")
	}
	advanceToPrompt(t, hub, p2)
	answerPrompt(t, hub, p2, 2) // No.
	if s.isCharted(p2, spot) || !p2.Inventory().Contains(spot.item) {
		t.Fatal("answering No drank the bottle")
	}
	s.drinkAction(&plugins.PluginItemActionEvent{Player: p2, ItemID: spot.item, Slot: slot, ClickType: 1, Option: "Drink"})
	advanceToPrompt(t, hub, p2)
	answerPrompt(t, hub, p2, 1) // Yes, and don't ask again.
	if !s.isCharted(p2, spot) {
		t.Fatal("don't-ask-again did not drink")
	}
	if session2.varbits[varbitNoWarning] != 1 {
		t.Fatal("no-warning varbit not sent")
	}

	// Prying Times' own bottle stays the quest's.
	prying := s.spotByKey(pryingTimesDrink)
	p3, _ := newSailingTestPlayer("quester")
	p3.Inventory().Add(game.NewItem(prying.item, 1), true)
	slot = p3.Inventory().GetSlotForItemID(prying.item)
	questDrink := &plugins.PluginItemActionEvent{Player: p3, ItemID: prying.item, Slot: slot, ClickType: 1, Option: "Drink"}
	s.drinkAction(questDrink)
	if questDrink.Handled || s.isCharted(p3, prying) || !p3.Inventory().Contains(prying.item) {
		t.Fatal("prying times bottle was drunk under its quest gate")
	}

	// The fishier stout blacks out into the arena.
	fishier := s.spotByKey(fishierKey)
	p4, _ := newSailingTestPlayer("blackout")
	p4.Inventory().Add(game.NewItem(fishier.item, 1), true)
	slot = p4.Inventory().GetSlotForItemID(fishier.item)
	s.drinkAction(&plugins.PluginItemActionEvent{Player: p4, ItemID: fishier.item, Slot: slot, ClickType: 1, Option: "Drink"})
	advanceToPrompt(t, hub, p4)
	answerPrompt(t, hub, p4, 0) // Yes.
	if !s.isCharted(p4, fishier) {
		t.Fatal("fishier stout did not chart")
	}
	scene := s.ensureChart().scenes[p4]
	if scene == nil {
		t.Fatal("fishier scene not started")
	}
	ticks.run(10)
	if scene.tia == nil {
		t.Fatal("fishier arena not entered")
	}
	if len(scene.npcs) != len(fishierTrolls) {
		t.Fatalf("arena trolls = %d, want %d", len(scene.npcs), len(fishierTrolls))
	}
	s.fishierEnd(p4, false)
	if s.ensureChart().scenes[p4] != nil {
		t.Fatal("fishier scene survived its end")
	}
}
