package quests

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func iskAddPages(t *testing.T, q *inSearchOfKnowledge, p *game.Player, entry *iskTome, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		p81Give(p, entry.page, 1)
		q.usePageOnTome(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: entry.page, UsedWithItemID: entry.tome})
	}
}

func TestInSearchOfKnowledgeFeedAndStart(t *testing.T) {
	env := newP133Env(t)
	q := env.isk
	p, session := p133Player("iskfeed")
	aimeri := game.NewNPC(iskAimeriInjuredID, p.Location())

	variant := func(npcID int) string {
		return p133Variant(q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
	}
	if got := variant(iskAimeriInjuredID); got != iskAimeriPage+"/injured" {
		t.Fatalf("Aimeri unfed = %q", got)
	}
	if got, _ := p133Condition(q.answerCondition, p, iskAimeriInjuredID,
		"If the player has no food in inventory:", ""); !got {
		t.Fatal("no-food condition false with an empty pack")
	}
	// Cake is edible but not fish/meat/vegetables.
	p81Give(p, 9002, 1)
	if got, _ := p133Condition(q.answerCondition, p, iskAimeriInjuredID,
		"If the player has food in inventory:", ""); got {
		t.Fatal("has-food true with only cake")
	}
	use := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: aimeri, NpcID: iskAimeriInjuredID, ItemID: 9002, Slot: -1}
	q.useItemOnAimeri(use)
	if !use.Handled || !p81Has(p, 9002, 1) || iskFedOf(p) != 0 {
		t.Fatal("cake was accepted as Aimeri food")
	}
	p81Give(p, 9001, 6) // cooked manta rays
	if got, _ := p133Condition(q.answerCondition, p, iskAimeriInjuredID,
		"If the player has food in inventory:", ""); !got {
		t.Fatal("has-food false with manta rays")
	}
	for fed := 1; fed <= iskAimeriFed; fed++ {
		q.useItemOnAimeri(&plugins.PluginItemOnNpcEvent{
			Player: p, Target: aimeri, NpcID: iskAimeriInjuredID, ItemID: 9001, Slot: -1})
		if iskFedOf(p) != fed || session.varbitStat[iskVarbitAimeri] != fed {
			t.Fatalf("fed/varbit = %d/%d, want %d", iskFedOf(p), session.varbitStat[iskVarbitAimeri], fed)
		}
	}
	if got := variant(iskAimeriInjuredID); got != iskAimeriPage+"/healed" {
		t.Fatalf("Aimeri fed = %q", got)
	}
	// A sixth piece is refused and kept.
	q.useItemOnAimeri(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: aimeri, NpcID: iskAimeriHealedID, ItemID: 9001, Slot: -1})
	if iskFedOf(p) != iskAimeriFed || !p81Has(p, 9001, 1) {
		t.Fatal("sixth feed was eaten")
	}

	// The start line starts the miniquest.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: iskAimeriHealedID, Text: "I'll keep my eyes open."})
	if q.quest.GetStage(p) != iskStageStarted || session.varbitStat[iskVarbitStage] != iskStageStarted {
		t.Fatal("miniquest not started by the line")
	}
	if !p133JournalHas(q.journal(p, q.quest, iskStageStarted, nil), "musty bookshelves") {
		t.Fatal("started journal lacks the bookshelf line")
	}
}

func TestInSearchOfKnowledgeTomesAndPages(t *testing.T) {
	env := newP133Env(t)
	q := env.isk
	p, session := p133Player("isktomes")
	q.quest.SetStage(p, iskStageStarted)

	shelf := func(objectID int) bool {
		return q.searchBookshelf(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID})
	}
	if !shelf(iskEmptyShelfID) ||
		!session.hasMessage("You search the bookshelf but find nothing useful.") {
		t.Fatal("empty bookshelf message missing")
	}
	for i := range iskTomes {
		entry := &iskTomes[i]
		if !shelf(entry.bookshelf) || !p81Has(p, entry.tome, 1) ||
			!session.hasMessage(entry.found) {
			t.Fatalf("%s not found on its shelf", entry.name)
		}
		if !shelf(entry.bookshelf) || !session.hasMessage("Logosia already has that tome.") &&
			!session.hasMessage("You already have that tome.") {
			t.Fatalf("%s shelf re-search not refused", entry.name)
		}
	}
	// Check reports the missing count.
	sun := iskTomeByID(iskSunTomeID)
	if !q.checkTome(&plugins.PluginItemActionEvent{Player: p, ItemID: iskSunTomeID}) ||
		!session.hasMessage("There are 4 pages missing.") {
		t.Fatal("check with 0 pages wrong")
	}
	// A page in the wrong tome is refused.
	p81Give(p, iskMoonPageID, 1)
	q.usePageOnTome(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: iskMoonPageID, UsedWithItemID: iskSunTomeID})
	if !session.hasMessage("That page does not belong in the Tome of the Sun.") ||
		!p81Has(p, iskMoonPageID, 1) {
		t.Fatal("wrong-tome page not refused")
	}
	p81Delete(p, iskMoonPageID, 1)

	iskAddPages(t, q, p, sun, 3)
	if !session.hasMessage("You add a missing sun page to the Tome of the Sun.") {
		t.Fatal("missing-page message missing")
	}
	if !q.checkTome(&plugins.PluginItemActionEvent{Player: p, ItemID: iskSunTomeID}) ||
		!session.hasMessage("There is 1 page missing.") {
		t.Fatal("check with 3 pages wrong")
	}
	iskAddPages(t, q, p, sun, 1)
	if !session.hasMessage("You add the final sun page to the Tome of the Sun. Perhaps Logosia would be interested in this?") {
		t.Fatal("final-page message missing")
	}
	if session.varbitStat[sun.pagesVarbit] != iskPagesRequired {
		t.Fatalf("sun pages varbit = %d, want 4", session.varbitStat[sun.pagesVarbit])
	}
	if !q.checkTome(&plugins.PluginItemActionEvent{Player: p, ItemID: iskSunTomeID}) ||
		!session.hasMessage("There are 0 pages missing. Perhaps Logosia would be interested in this?") {
		t.Fatal("check with 4 pages wrong")
	}
	p81Give(p, iskSunPageID, 1)
	q.usePageOnTome(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: iskSunPageID, UsedWithItemID: iskSunTomeID})
	if !session.hasMessage("The Tome of the Sun already has all of its pages.") ||
		!p81Has(p, iskSunPageID, 1) {
		t.Fatal("fifth page not refused")
	}
	p81Delete(p, iskSunPageID, 1)

	// Showing a tome to healed Aimeri arms its
	// page-count conditions.
	iskSetFed(p, iskAimeriFed)
	aimeri := game.NewNPC(iskAimeriHealedID, p.Location())
	q.useItemOnAimeri(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: aimeri, NpcID: iskAimeriHealedID, ItemID: iskMoonTomeID, Slot: -1})
	if got := env.lastStart(t).Variant; got != "showing-temple-artifacts-tome-of-the-moon" {
		t.Fatalf("showing variant = %q", got)
	}
	if got, _ := p133Condition(q.answerCondition, p, iskAimeriHealedID,
		"If the tome is missing pages:", ""); !got {
		t.Fatal("missing-pages condition false for the moon tome")
	}
	if got, _ := p133Condition(q.answerCondition, p, iskAimeriHealedID,
		"If the final temple page has been added to the tome:", ""); got {
		t.Fatal("final-page condition true for the moon tome")
	}
}

func TestInSearchOfKnowledgeHandInAndLamp(t *testing.T) {
	env := newP133Env(t)
	q := env.isk
	p, session := p133Player("iskhandin")
	logosia := game.NewNPC(iskLogosiaID, p.Location())

	// Gates: not started, then missing pages.
	for i := range iskTomes {
		p81Give(p, iskTomes[i].tome, 1)
	}
	q.useItemOnLogosia(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: logosia, NpcID: iskLogosiaID, ItemID: iskSunTomeID})
	if !session.hasMessage("You should speak to Brother Aimeri before donating the tomes.") {
		t.Fatal("hand-in before start not refused")
	}
	q.quest.SetStage(p, iskStageStarted)
	q.useItemOnLogosia(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: logosia, NpcID: iskLogosiaID, ItemID: iskSunTomeID})
	if !session.hasMessage("The Tome of the Sun is missing pages. You should find them before showing it to Logosia.") {
		t.Fatal("incomplete hand-in not refused")
	}
	for i := range iskTomes {
		iskAddPages(t, q, p, &iskTomes[i], iskPagesRequired)
	}
	if !p133JournalHas(q.journal(p, q.quest, iskStageStarted, nil), "Logosia") {
		t.Fatal("journal lacks the Logosia line with complete tomes")
	}

	// Hand in all three at once: show, settle on the
	// conditions, two-other box, Again line settles.
	q.useItemOnLogosia(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: logosia, NpcID: iskLogosiaID, ItemID: iskSunTomeID})
	start := env.lastStart(t)
	if start.Variant != "using-a-forthos-tome-on-logosia" || start.Select == nil {
		t.Fatalf("hand-in start = %+v", start)
	}
	// The jump stripper removes nested jumps.
	stripped := start.Select([]definition.DialogueStep{
		{Type: "condition", ID: iskCondAll, Steps: []definition.DialogueStep{
			{Type: "jump", Reference: "below"},
			{NPCText: "reward", HasNPC: true},
		}},
	})
	if len(stripped) != 1 || len(stripped[0].Steps) != 1 {
		t.Fatalf("stripped steps = %+v", stripped)
	}
	action := func(stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, NPCID: iskLogosiaID, StepID: stepID}
		q.handleAction(event)
		return event
	}
	show := action(iskMsgShow)
	if !show.Handled || show.Box == nil || len(show.Box.Items) != 1 || show.Box.Items[0] != iskSunTomeID {
		t.Fatalf("show box = %+v", show.Box)
	}
	condition := func(stepID string) bool {
		got, ok := p133Condition(q.answerCondition, p, iskLogosiaID, "", stepID)
		if !ok {
			t.Fatalf("condition %s unanswered", stepID)
		}
		return got
	}
	if !condition(iskCondNotAll) {
		t.Fatal("not-all false after settling the sun tome")
	}
	if p81Has(p, iskSunTomeID, 1) || iskReturnedOf(p)["sun"] != 1 {
		t.Fatal("sun tome not settled on the condition")
	}
	if condition(iskCondOneOther) {
		t.Fatal("one-other true with two tomes left")
	}
	if !condition(iskCondTwoOther) {
		t.Fatal("two-other false with two tomes left")
	}
	two := action(iskMsgTwo)
	if !two.Handled || two.Box == nil || len(two.Box.Items) != 2 {
		t.Fatalf("two box = %+v", two.Box)
	}
	again := &game.NpcDialogueLineEvent{
		Player: p, NPCID: iskLogosiaID,
		Text: "Again, your donation to the library is appreciated"}
	q.handleLine(again)
	if !again.Skip || iskReturnedCount(p) != 3 || q.quest.GetStage(p) != iskStageHandedIn {
		t.Fatalf("again line skip=%v returned=%d stage=%d",
			again.Skip, iskReturnedCount(p), q.quest.GetStage(p))
	}
	if !condition(iskCondAll) {
		t.Fatal("all-returned condition false")
	}
	lamp := action(iskMsgLamp)
	if !lamp.Handled || lamp.Box == nil || lamp.Box.Items[0] != iskLampID {
		t.Fatalf("lamp box = %+v", lamp.Box)
	}
	if !q.quest.IsComplete(p) || p.Inventory().GetAmount(iskLampID) != 1 {
		t.Fatal("miniquest not complete with exactly one lamp")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 0 {
		t.Fatalf("quest points = %d, want 0", got)
	}
	if session.varbitStat[iskVarbitStage] != iskStageComplete {
		t.Fatalf("stage varbit = %d, want 3", session.varbitStat[iskVarbitStage])
	}
	if !p133JournalHas(q.journal(p, q.quest, iskStageComplete, nil), "MINIQUEST COMPLETE!") {
		t.Fatal("complete journal missing")
	}
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: iskLogosiaID})); got != iskLogosiaPage+"/standard-dialogue-if-the-player-has-completed-the-in-search-of-knowledge-miniquest" {
		t.Fatalf("Logosia complete variant = %q", got)
	}

	// Spare pages sell for 1,000 coins each.
	p81Give(p, iskSunPageID, 3)
	q.useItemOnLogosia(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: logosia, NpcID: iskLogosiaID, ItemID: iskSunPageID})
	if p.Inventory().GetAmount(iskCoinsID) != 3000 || p81Has(p, iskSunPageID, 1) ||
		!session.hasMessage("You sell 3 sun pages to Logosia for 3,000 coins.") {
		t.Fatal("spare-page sale wrong")
	}

	// Prevention toggle messages.
	action(iskMsgStopPages)
	if iskPreventionOf(p) != 1 || session.varbitStat[iskVarbitPrevention] != 1 {
		t.Fatal("page prevention not set")
	}
	if got, _ := p133Condition(q.answerCondition, p, iskLogosiaID,
		"If the player is currently not looking for more tome pages:", ""); !got {
		t.Fatal("not-looking condition false while prevention on")
	}
	action(iskMsgStartPages)
	if iskPreventionOf(p) != 0 {
		t.Fatal("page prevention not cleared")
	}

	// Rub the lamp: 10,000 XP, consumed once.
	if !q.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: iskLampID}) {
		t.Fatal("lamp rub not claimed")
	}
	if len(env.lampOpens) != 1 || env.lampOpens[0].MinLevel != iskLampMinLevel {
		t.Fatalf("lamp opens = %+v", env.lampOpens)
	}
	before := p.Skills().Experience(game.SkillAttack)
	text := env.lampOpens[0].OnConfirm(game.SkillAttack, "Attack")
	if text == nil || *text != "<col=0000ff>Your wish has been granted!</col> You have been awarded 10,000 Attack experience!" {
		t.Fatalf("lamp confirm text = %v", text)
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got != iskLampXP {
		t.Fatalf("lamp XP = %d, want 10000", got)
	}
	if p81Has(p, iskLampID, 1) {
		t.Fatal("lamp not consumed")
	}
	if again := env.lampOpens[0].OnConfirm(game.SkillAttack, "Attack"); again != nil {
		t.Fatal("second lamp confirm paid out")
	}
}

func TestInSearchOfKnowledgeSingleOtherAndResume(t *testing.T) {
	env := newP133Env(t)
	q := env.isk
	p, _ := p133Player("isksingle")
	q.quest.SetStage(p, iskStageStarted)
	// Sun already returned; moon + temple complete.
	iskMarkReturned(p, iskTomeByID(iskSunTomeID))
	for _, id := range []int{iskMoonTomeID, iskTempleTomeID} {
		entry := iskTomeByID(id)
		p81Give(p, entry.tome, 1)
		iskAddPages(t, q, p, entry, iskPagesRequired)
	}
	logosia := game.NewNPC(iskLogosiaID, p.Location())
	q.useItemOnLogosia(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: logosia, NpcID: iskLogosiaID, ItemID: iskMoonTomeID})
	action := func(stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, NPCID: iskLogosiaID, StepID: stepID}
		q.handleAction(event)
		return event
	}
	action(iskMsgShow)
	condition := func(stepID string) bool {
		got, _ := p133Condition(q.answerCondition, p, iskLogosiaID, "", stepID)
		return got
	}
	if !condition(iskCondNotAll) || !condition(iskCondOneOther) || condition(iskCondTwoOther) {
		t.Fatal("single-other conditions wrong")
	}
	one := action(iskMsgOne)
	if !one.Handled || one.Box == nil || one.Box.Items[0] != iskTempleTomeID {
		t.Fatalf("one box = %+v", one.Box)
	}
	if condition(iskCondStillNotAll) {
		t.Fatal("still-not-all true after settling the last tome")
	}
	if iskReturnedCount(p) != 3 || q.quest.GetStage(p) != iskStageHandedIn {
		t.Fatal("single-other settle did not hand in both tomes")
	}

	// Interrupted before the lamp: Talk-to resumes the
	// reward instead of the library menu.
	if !q.handleLogosiaTalk(&plugins.NpcInteractionEvent{
		Player: p, NPC: logosia, NpcID: iskLogosiaID, Action: "Talk-to"}) {
		t.Fatal("Logosia talk did not resume the reward")
	}
	if got := env.lastStart(t).Variant; got != "using-a-forthos-tome-on-logosia" {
		t.Fatalf("resume variant = %q", got)
	}
	action(iskMsgLamp)
	if !q.quest.IsComplete(p) || !p81Has(p, iskLampID, 1) {
		t.Fatal("resumed lamp did not complete the miniquest")
	}
	// After completion Talk-to falls through again.
	if q.handleLogosiaTalk(&plugins.NpcInteractionEvent{
		Player: p, NPC: logosia, NpcID: iskLogosiaID, Action: "Talk-to"}) {
		t.Fatal("post-complete Logosia talk claimed")
	}

	// A failed resume (no playback) reports and clears.
	p2, session2 := p133Player("iskresume")
	q.quest.SetStage(p2, iskStageHandedIn)
	for i := range iskTomes {
		iskMarkReturned(p2, &iskTomes[i])
	}
	env.startHandled = false
	if !q.handleLogosiaTalk(&plugins.NpcInteractionEvent{
		Player: p2, NPC: logosia, NpcID: iskLogosiaID, Action: "Talk-to"}) {
		t.Fatal("failed resume not claimed")
	}
	if !session2.hasMessage("Logosia is not ready to reward you.") || q.pendingHandIn[p2] != nil {
		t.Fatal("failed resume did not report/clear pending")
	}
	env.startHandled = true
}

func TestInSearchOfKnowledgeDropsAndLoginReplay(t *testing.T) {
	env := newP133Env(t)
	q := env.isk
	p, session := p133Player("iskdrops")
	iskSetPageCount(p, iskTomeByID(iskSunTomeID), 4)
	iskSetPageCount(p, iskTomeByID(iskMoonTomeID), 1)
	iskSetPageCount(p, iskTomeByID(iskTempleTomeID), 2)
	forthos := game.NewNPC(1234, game.Location{X: 1800, Y: 9900, Z: 0})
	surface := game.NewNPC(1234, game.Location{X: 1800, Y: 3500, Z: 0})

	// One page per Forthos kill, of the fewest kind.
	event := &npcdrops.RollEvent{
		Killer: p, NPC: forthos, NpcID: 1234,
		Drops: []npcdrops.Drop{
			{ItemID: iskSunPageID, Amount: 1},
			{ItemID: iskTemplePageID, Amount: 1},
			{ItemID: iskCoinsID, Amount: 50},
		},
	}
	q.filterPageDrops(event)
	if len(event.Drops) != 2 || event.Drops[0].ItemID != iskMoonPageID ||
		event.Drops[0].Amount != 1 || event.Drops[1].ItemID != iskCoinsID {
		t.Fatalf("filtered drops = %+v", event.Drops)
	}
	// Surface kills and prevention strip pages entirely.
	for _, tc := range []struct {
		npc        *game.NPC
		prevention int
	}{
		{surface, 0},
		{forthos, 1},
	} {
		iskSetPrevention(p, tc.prevention)
		event := &npcdrops.RollEvent{
			Killer: p, NPC: tc.npc, NpcID: 1234,
			Drops: []npcdrops.Drop{{ItemID: iskMoonPageID, Amount: 1}, {ItemID: iskCoinsID, Amount: 5}},
		}
		q.filterPageDrops(event)
		if len(event.Drops) != 1 || event.Drops[0].ItemID != iskCoinsID {
			t.Fatalf("stripped drops = %+v", event.Drops)
		}
	}
	iskSetPrevention(p, 0)

	// Login/bootstrap replay of every mirrored varbit.
	iskSetFed(p, 3)
	iskMarkReturned(p, iskTomeByID(iskSunTomeID))
	session.varbitStat = map[int]int{}
	q.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	want := map[int]int{
		8399: 4, 8400: 1, 8401: 2, // pages sun/moon/temple
		8405: 1, 8404: 0, 8406: 0, // returned sun/moon/temple
		iskVarbitAimeri: 3, iskVarbitPrevention: 0,
	}
	for id, value := range want {
		if session.varbitStat[id] != value {
			t.Fatalf("login varbit %d = %d, want %d", id, session.varbitStat[id], value)
		}
	}
	session.varbitStat = map[int]int{}
	q.handleBootstrap(p)
	if session.varbitStat[8399] != 4 || session.varbitStat[iskVarbitAimeri] != 3 {
		t.Fatal("bootstrap varbit replay missing")
	}
	// Logout clears transient hand-in state.
	q.pendingHandIn[p] = &iskPending{}
	q.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if q.pendingHandIn[p] != nil {
		t.Fatal("logout kept pending hand-in")
	}
}
