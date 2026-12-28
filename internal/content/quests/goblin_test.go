// Goblin Diplomacy tests: variant matrix, armour
// conditions, start line, mid-quest menu construction,
// dyes and crates, the fitting scene end to end
// (orange), the brown completion, and login/logout
// recovery.
package quests

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// goblinFixtureRecord is a miniature Goblin Diplomacy
// transcript page: a start variant with two openings
// and the questions menu, and the three armour
// hand-in variants.
func goblinFixtureRecord() *definition.TranscriptRecord {
	line := func(speaker, text string) definition.DialogueStep {
		return definition.DialogueStep{Type: "line", Speaker: speaker, HasSpeaker: true, Text: text, HasText: true}
	}
	handIn := func(id, colour, startID, changeID, endID string) []definition.DialogueStep {
		return []definition.DialogueStep{{
			Type: "condition", ID: id,
			Steps: []definition.DialogueStep{
				{PlayerText: "I have some " + colour + " armour here.", HasPlayer: true},
				{Type: "message", ID: startID, Text: "scene start", HasText: true},
				line("General Wartface", "Grubfoot!"),
				line("Grubfoot", "Yes General Wartface?"),
				line("General Wartface", "Put on this armour!"),
				{Type: "message", ID: changeID, Text: "changing", HasText: true},
				line("Grubfoot", "What do you think?"),
				{Type: "message", ID: endID, Text: "scene end", HasText: true},
			},
		}}
	}
	questions := definition.DialogueStep{Type: "choice", Options: []definition.DialogueOptionStep{
		{Text: goblinMenuQuestions[0], Steps: []definition.DialogueStep{{Type: "call", Branch: "why"}}},
		{Text: goblinMenuQuestions[1], Steps: []definition.DialogueStep{
			line("General Bentnoze", "Peace?"),
			{Type: "choice"},
		}},
		{Text: goblinMenuQuestions[2], Steps: []definition.DialogueStep{
			line("General Wartface", "Bye."),
		}},
		{Text: "Do you want me to pick an armour colour for you?", Steps: []definition.DialogueStep{
			line("General Wartface", "No."),
		}},
	}}
	return &definition.TranscriptRecord{
		Name: goblinPageQuest,
		Variants: map[string][]definition.DialogueStep{
			goblinVariantStart: {{
				Type: "random",
				Options: []definition.DialogueOptionStep{
					{Steps: []definition.DialogueStep{
						line("General Wartface", "Opening one."),
						questions,
					}},
					{Steps: []definition.DialogueStep{
						line("General Bentnoze", "Opening two."),
						{Type: "jump", Reference: "above"},
					}},
				},
			}},
			goblinVariantOrange: handIn("mZ3adF", "orange", "tpOU6M", "7xpvaw", "C7D_Q0"),
			goblinVariantBlue:   handIn("bypXXZ", "blue", "W3sSt5", "UNwweE", "0v3cKx"),
			goblinVariantBrown:  handIn("IEyrMp", "brown", "qn3xcl", "", goblinCompleteStepID),
		},
		Branches: map[string][]definition.DialogueStep{
			"why": {
				line("General Bentnoze", "Because green is best."),
				{Type: "choice"},
			},
		},
	}
}

var goblinFixtureGamevals = map[string]int{
	"npc/general_bentnoze_red_noop":                  9001,
	"npc/general_wartface_green_noop":                9002,
	"npc/catwalk_goblin_brown_noop":                  9010,
	"npc/catwalk_goblin_orange_noop":                 9011,
	"npc/catwalk_goblin_blue_noop":                   9012,
	"loc/xmas20_goblin_cave_entrance_noop":           9101,
	"loc/goblin_outpost_poordoor_double_inner_noop":  9102,
	"loc/goblin_outpost_poordoor_doubler_inner_noop": 9103,
	"seq/curtain_open":                               9201,
	"seq/curtain_closing":                            9202,
	"varbit/fov_clamp":                               9301,
	"varbit/draw_distance_max_override":              9302,
	"varp/option_areasounds_override":                9401,
	"varp/areasounds_override":                       9402,
}

// goblinHarness installs the transcript + gameval
// fixtures and a recording playback that applies the
// request's Select to the fixture variant.
func goblinHarness(t *testing.T) (*harness, *[]definition.DialogueStep) {
	t.Helper()
	h := newHarness(t)
	record := goblinFixtureRecord()
	h.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page == goblinPageQuest {
			return record
		}
		return nil
	}
	h.rt.gamevals = func(kind, name string) (int, bool) {
		id, ok := goblinFixtureGamevals[kind+"/"+name]
		return id, ok
	}
	h.rt.goblin.randFloat = func() float64 { return 0 }
	var played []definition.DialogueStep
	h.startHandled = func(req *game.StartNamedRequest) {
		steps := record.Variants[req.Variant]
		if req.Select != nil {
			steps = req.Select(steps)
		}
		played = steps
		req.Handled = true
	}
	return h, &played
}

func TestGoblinVariantMatrixAndConditions(t *testing.T) {
	h, _ := goblinHarness(t)
	g := h.rt.goblin
	p, _ := newTestPlayer("goblinvariant")
	general := func() *plugins.NpcDialogueVariantChoice {
		return g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: generalWartfaceNPCID})
	}
	grubfoot := func() *plugins.NpcDialogueVariantChoice {
		return g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 671})
	}
	if got := general(); got == nil || got.Variant != goblinVariantStart {
		t.Fatalf("stage 0 general = %+v", got)
	}
	if got := grubfoot(); got == nil || got.Variant != goblinVariantGrubStart {
		t.Fatalf("stage 0 grubfoot = %+v", got)
	}
	for _, tc := range []struct {
		stage   int
		general string
		grub    string
	}{
		{goblinStageStarted, goblinVariantOrange, goblinVariantGrubStart},
		{goblinStageOrangeRejected, goblinVariantBlue, goblinVariantGrubOrange},
		{goblinStageBlueRejected, goblinVariantBrown, goblinVariantGrubBlue},
		{goblinStageBrownAccepted, goblinVariantStart, goblinVariantGrubAfter},
		{goblinStageComplete, goblinVariantStart, goblinVariantGrubAfter},
	} {
		g.quest.SetStage(p, tc.stage)
		if got := general(); got == nil || got.Variant != tc.general {
			t.Fatalf("stage %d general = %+v, want %s", tc.stage, got, tc.general)
		}
		if got := grubfoot(); got == nil || got.Variant != tc.grub {
			t.Fatalf("stage %d grubfoot = %+v, want %s", tc.stage, got, tc.grub)
		}
	}
	// Wire values: 3/4/5/6.
	for stage, want := range map[int]int{0: 0, 1: 3, 3: 4, 4: 5, 5: 6, 6: 6} {
		if got := g.quest.VarbitValue(stage, p); got != want {
			t.Fatalf("varbit stage %d = %d, want %d", stage, got, want)
		}
	}
	g.quest.SetStage(p, goblinStageStarted)
	p.Inventory().Add(game.NewItem(orangeGoblinMailID, 1), true)
	ask := func(text string) *bool {
		return g.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: generalBentnozeNPCID},
			Text:               text,
		})
	}
	if got := ask("orange-painted armour"); got == nil || !*got {
		t.Fatalf("orange-painted = %v", got)
	}
	if got := ask("non-orange armour"); got == nil || *got {
		t.Fatalf("non-orange = %v, want false", got)
	}
	if got := ask("a painted goblin armour"); got == nil || !*got {
		t.Fatalf("painted = %v", got)
	}
	if got := ask("uses regular goblin armour"); got == nil || *got {
		t.Fatalf("regular = %v, want false", got)
	}
	if got := ask("orange dye on the goblin mail"); got == nil || *got {
		t.Fatalf("dye prose = %v, want false", got)
	}
}

func TestGoblinStartLineAndMidQuestMenu(t *testing.T) {
	h, played := goblinHarness(t)
	g := h.rt.goblin
	p, session := newTestPlayer("goblinstart")
	p.SetLocation(game.Location{X: 2956, Y: 3510, Z: 0})

	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: generalWartfaceNPCID,
		Text: "Yep, bring us orange armour.",
	}
	g.handleLine(line)
	if line.Before == nil {
		t.Fatal("start line set no Before")
	}
	line.Before()
	if got := g.quest.GetStage(p); got != goblinStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if !session.hasMessage("You've started a new quest: <col=081190>Goblin Diplomacy</col>") {
		t.Fatalf("start message missing: %v", session.messages)
	}
	if got := session.GetVarbit(goblinMainVarbit); got != 3 {
		t.Fatalf("varbit 2378 = %d, want 3", got)
	}

	// Mid-quest talk without the armour: opening + the
	// three questions, answers returning to the menu.
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: generalWartfaceNPCID}
	if !g.handleGeneralTalk(event) || !event.Handled {
		t.Fatal("general talk not claimed mid-quest")
	}
	steps := *played
	if len(steps) != 2 || steps[0].Text != "Opening one." || steps[1].Type != "choice" {
		t.Fatalf("mid-quest steps = %+v", steps)
	}
	options := steps[1].Options
	if len(options) != 3 {
		t.Fatalf("menu options = %d, want 3 questions", len(options))
	}
	for i, want := range goblinMenuQuestions {
		if options[i].Text != want {
			t.Fatalf("option %d = %q, want %q", i, options[i].Text, want)
		}
	}
	// The branch answer is inlined and returns via the
	// previous-menu jump; the leave option does not.
	why := options[0].Steps
	if len(why) != 2 || why[0].Text != "Because green is best." ||
		why[1].Type != "jump" || why[1].Reference != "previous" {
		t.Fatalf("why answer = %+v", why)
	}
	if got := options[2].Steps; len(got) != 1 || got[0].Text != "Bye." {
		t.Fatalf("leave answer = %+v", got)
	}

	// With the armour carried the hand-in leads.
	p.Inventory().Add(game.NewItem(orangeGoblinMailID, 1), true)
	g.handleGeneralTalk(&plugins.NpcInteractionEvent{Player: p, NpcID: generalBentnozeNPCID})
	options = (*played)[1].Options
	if len(options) != 4 || options[0].Text != "I have some orange armour here." {
		t.Fatalf("menu with armour = %+v", options)
	}
}

func TestGoblinDyesAndCrates(t *testing.T) {
	h, _ := goblinHarness(t)
	g := h.rt.goblin
	p, session := newTestPlayer("goblindyes")

	p.Inventory().Add(game.NewItem(redDyeID, 1), true)
	p.Inventory().Add(game.NewItem(yellowDyeID, 1), true)
	mix := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: redDyeID, UsedWithItemID: yellowDyeID}
	g.handleItemOnItem(mix)
	if !mix.Handled || p.Inventory().GetAmount(orangeDyeID) != 1 {
		t.Fatalf("mix handled=%v orange dye=%d", mix.Handled, p.Inventory().GetAmount(orangeDyeID))
	}
	if !session.hasMessage("You mix the red and yellow dyes to make orange dye.") {
		t.Fatalf("mix message missing: %v", session.messages)
	}

	p.Inventory().Add(game.NewItem(goblinMailID, 1), true)
	dye := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: goblinMailID, UsedWithItemID: orangeDyeID}
	g.handleItemOnItem(dye)
	if !dye.Handled || p.Inventory().GetAmount(orangeGoblinMailID) != 1 ||
		p.Inventory().GetAmount(goblinMailID) != 0 {
		t.Fatalf("dye handled=%v orange=%d plain=%d", dye.Handled,
			p.Inventory().GetAmount(orangeGoblinMailID), p.Inventory().GetAmount(goblinMailID))
	}
	if !session.hasMessage("You dye the goblin mail orange.") {
		t.Fatalf("dye message missing: %v", session.messages)
	}

	// Crates: each once, varbits sync.
	crate := func(id int) *plugins.ObjectInteractionEvent {
		event := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: id, ClickType: 1,
			Definition: &fakeQuestObjectDef{id: id, interactions: []string{"Search"}},
		}
		g.handleObjectInteraction(event)
		return event
	}
	if event := crate(16559); !event.Handled {
		t.Fatal("crate search not handled")
	}
	if got := p.Inventory().GetAmount(goblinMailID); got != 1 {
		t.Fatalf("crate mail = %d, want 1", got)
	}
	if got := session.GetVarbit(2379); got != 1 {
		t.Fatalf("crate varbit 2379 = %d, want 1", got)
	}
	crate(16559)
	if got := p.Inventory().GetAmount(goblinMailID); got != 1 {
		t.Fatalf("second search mail = %d, want 1", got)
	}
	if !session.hasMessage("You search the crate, but find nothing of interest.") {
		t.Fatalf("empty crate message missing: %v", session.messages)
	}
	if event := crate(9999); event.Handled {
		t.Fatal("foreign object handled")
	}
}

func TestGoblinFittingOrangeEndToEnd(t *testing.T) {
	h, played := goblinHarness(t)
	g := h.rt.goblin
	p, session := newTestPlayer("goblinfitting")
	p.SetLocation(game.Location{X: 2956, Y: 3510, Z: 0})
	g.quest.SetStage(p, goblinStageStarted)
	p.Inventory().Add(game.NewItem(orangeGoblinMailID, 1), true)

	// The hand-in continue starts the scene.
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: generalWartfaceNPCID, StepID: "tpOU6M"}
	g.handleAction(event)
	if !event.Handled || event.End {
		t.Fatalf("scene start handled=%v end=%v", event.Handled, event.End)
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement not blocked at scene start")
	}

	// Tick 1: the instance copy, cast, locs, tabs,
	// scene vars, stopping shakes.
	h.processTicks(1)
	fitting := g.fittings[p]
	if fitting == nil || fitting.scene == nil {
		t.Fatal("fitting scene not open at tick 1")
	}
	scene := fitting.scene
	if scene.Instance() == nil || !scene.Instance().Contains(p.Location()) {
		t.Fatalf("player at %v, want inside the copy", p.Location())
	}
	if got := g.scenes.ToSource(p, p.Location()); got != (game.Location{X: 2957, Y: 3513, Z: 0}) {
		t.Fatalf("player source tile = %v, want 2957,3513,0", got)
	}
	if len(scene.Actors) != 3 {
		t.Fatalf("actors = %d, want generals + Grubfoot", len(scene.Actors))
	}
	if fitting.grubfoot == nil || fitting.grubfoot.ID != 9010 {
		t.Fatalf("grubfoot = %+v, want brown look 9010", fitting.grubfoot)
	}
	if len(h.objects) != 5 {
		t.Fatalf("scene locs registered = %d, want 5 (3 goblin + 2 phase-137 quest scene locs)", len(h.objects))
	}
	if got := session.GetVarbit(9301); got != 3 {
		t.Fatalf("fov_clamp varbit = %d, want 3", got)
	}
	if got := session.GetVarp(9401); got != 30 {
		t.Fatalf("areasounds varp = %d, want 30", got)
	}
	if len(session.cameraShakes) != 5 {
		t.Fatalf("camera shakes = %v, want 5 stopping axes", session.cameraShakes)
	}
	if got := p.GetAttribute(goblinSceneExitAttribute); got == nil {
		t.Fatal("recovery attribute not saved while fitting plays")
	}

	// Ticks 2-3: camera + fade in, hand-in resumes
	// after the scene-start marker.
	h.processTicks(2)
	if len(session.cameraMoves) != 1 || len(session.cameraLooks) != 1 {
		t.Fatalf("camera moves/looks = %d/%d", len(session.cameraMoves), len(session.cameraLooks))
	}
	if len(*played) == 0 || (*played)[0].Text != "Grubfoot!" {
		t.Fatalf("carry-on steps = %+v", *played)
	}

	// Grubfoot answers, then the changing sequence.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: generalWartfaceNPCID, Text: "Yes General Wartface?",
		Step: definition.DialogueStep{Speaker: "Grubfoot", HasSpeaker: true},
	}
	g.handleLine(line)
	if line.SpeakerID == nil || *line.SpeakerID != 9010 {
		t.Fatalf("grubfoot chathead = %v, want 9010", line.SpeakerID)
	}
	if line.Before == nil {
		t.Fatal("answer line set no Before walk")
	}
	line.Before()

	change := &game.NpcDialogueActionEvent{Player: p, NPCID: generalWartfaceNPCID, StepID: "7xpvaw"}
	g.handleAction(change)
	if !change.Handled {
		t.Fatal("change step not handled")
	}
	// He walks back (or is put back) and changes: by
	// tick 8 of the sequence he wears orange; by 11 the
	// hand-in resumes at "What do you think?".
	h.processTicks(20)
	if got := fitting.grubfoot.ContentID(); got != 9011 {
		t.Fatalf("grubfoot look after change = %d, want orange 9011", got)
	}
	if len(*played) == 0 || (*played)[0].Text != "What do you think?" {
		t.Fatalf("speak carry-on = %+v", *played)
	}

	// The verdict line turns the generals to the player.
	verdict := &game.NpcDialogueLineEvent{
		Player: p, NPCID: generalWartfaceNPCID, Text: "Human! Get us blue armour!",
		Step: definition.DialogueStep{Speaker: "General Wartface", HasSpeaker: true},
	}
	g.handleLine(verdict)
	if verdict.SpeakerID == nil || *verdict.SpeakerID != generalWartface7NPCID {
		t.Fatalf("wartface chathead = %v", verdict.SpeakerID)
	}
	if verdict.Before == nil {
		t.Fatal("verdict line set no Before turn")
	}
	verdict.Before()

	// The last continue: armour goes, stage advances,
	// fade out; next tick back at the exit, tabs and
	// client state restored; then fade in + chat close.
	end := &game.NpcDialogueActionEvent{Player: p, NPCID: generalWartfaceNPCID, StepID: "C7D_Q0"}
	g.handleAction(end)
	if !end.Handled {
		t.Fatal("scene end step not handled")
	}
	if got := g.quest.GetStage(p); got != goblinStageOrangeRejected {
		t.Fatalf("stage = %d, want 3", got)
	}
	if p.Inventory().GetAmount(orangeGoblinMailID) != 0 {
		t.Fatal("orange mail not consumed")
	}
	if got := session.GetVarbit(goblinMainVarbit); got != 4 {
		t.Fatalf("varbit 2378 = %d, want 4", got)
	}
	if got := session.GetVarbit(goblinGrubfootVarbit); got != 1 {
		t.Fatalf("grubfoot varbit = %d, want 1", got)
	}
	h.processTicks(1)
	if g.scenes.Get(p) != nil || g.fittings[p] != nil {
		t.Fatal("scene/fitting still live after way out")
	}
	if p.Location() != (game.Location{X: 2956, Y: 3510, Z: 0}) {
		t.Fatalf("player at %v, want the exit tile", p.Location())
	}
	if got := session.GetVarbit(9301); got != 0 {
		t.Fatalf("fov_clamp after = %d, want 0", got)
	}
	if len(session.tabInterfaces) == 0 {
		t.Fatal("tabs not restored")
	}
	if len(session.cameraUnlocks) != 1 || session.cameraUnlocks[0] {
		t.Fatalf("camera unlocks = %v, want [false]", session.cameraUnlocks)
	}
	if p.GetAttribute(goblinSceneExitAttribute) != nil {
		t.Fatal("recovery attribute not cleared at scene end")
	}
	h.processTicks(2)
	if session.removals == 0 {
		t.Fatal("chat not closed after fade in")
	}
}

func TestGoblinBrownFittingCompletes(t *testing.T) {
	h, _ := goblinHarness(t)
	g := h.rt.goblin
	p, session := newTestPlayer("goblinbrown")
	p.SetLocation(game.Location{X: 2956, Y: 3510, Z: 0})
	g.quest.SetStage(p, goblinStageBlueRejected)
	p.Inventory().Add(game.NewItem(goblinMailID, 1), true)

	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: generalBentnozeNPCID, StepID: "qn3xcl"})
	h.processTicks(3)
	fitting := g.fittings[p]
	if fitting == nil || fitting.scene == nil {
		t.Fatal("brown fitting scene not open")
	}
	if fitting.grubfoot.ID != 9012 {
		t.Fatalf("grubfoot look = %d, want blue 9012", fitting.grubfoot.ID)
	}
	// Brown changes on the "Put on this armour!" line
	// continue, not a message step.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: generalBentnozeNPCID, Text: "Put on this armour!",
		Step: definition.DialogueStep{Speaker: "General Bentnoze", HasSpeaker: true},
	}
	g.handleLine(line)
	if line.After == nil {
		t.Fatal("brown change line set no After")
	}
	line.After()
	h.processTicks(20)
	if got := fitting.grubfoot.ContentID(); got != 9010 {
		t.Fatalf("grubfoot look after brown change = %d, want brown 9010", got)
	}
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: generalBentnozeNPCID, StepID: goblinCompleteStepID})
	if got := g.quest.GetStage(p); got != goblinStageBrownAccepted {
		t.Fatalf("stage = %d, want 5", got)
	}
	h.processTicks(3)
	if !g.quest.IsComplete(p) {
		t.Fatal("quest not complete a tick after the way out")
	}
	if got := session.GetVarp(questPointsVarp); got != 5 {
		t.Fatalf("quest points = %d, want 5", got)
	}
	if got := p.Inventory().GetAmount(goldBarID); got != 1 {
		t.Fatalf("gold bar = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got < goblinCraftingXP {
		t.Fatalf("crafting XP = %d, want >= 200", got)
	}
	if got := session.GetVarbit(goblinMainVarbit); got != 6 {
		t.Fatalf("varbit 2378 = %d, want 6", got)
	}
	lines := g.journal(p, g.quest, goblinStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestGoblinLogoutAndLoginRecovery(t *testing.T) {
	h, _ := goblinHarness(t)
	g := h.rt.goblin
	p, _ := newTestPlayer("goblinrecovery")
	p.SetLocation(game.Location{X: 2956, Y: 3510, Z: 0})
	g.quest.SetStage(p, goblinStageStarted)
	p.Inventory().Add(game.NewItem(orangeGoblinMailID, 1), true)

	// Logout during the first tick's fade: controls back,
	// no scene, fitting dropped.
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: generalWartfaceNPCID, StepID: "tpOU6M"})
	g.handleLogout(&plugins.PlayerLogoutEvent{Player: p, Username: p.Username})
	if g.fittings[p] != nil {
		t.Fatal("fitting kept after pre-scene logout")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement blocked after pre-scene logout")
	}
	h.processTicks(5)
	if g.scenes.Get(p) != nil {
		t.Fatal("scene opened after logout")
	}

	// Logout inside the copy saves at the exit.
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: generalWartfaceNPCID, StepID: "tpOU6M"})
	h.processTicks(1)
	if g.scenes.Get(p) == nil {
		t.Fatal("scene not open")
	}
	g.handleLogout(&plugins.PlayerLogoutEvent{Player: p, Username: p.Username})
	if g.scenes.Get(p) != nil || g.fittings[p] != nil {
		t.Fatal("scene/fitting kept after in-scene logout")
	}
	if p.Location() != (game.Location{X: 2956, Y: 3510, Z: 0}) {
		t.Fatalf("logout location = %v, want exit", p.Location())
	}

	// A save inside a copy recovers at login through
	// the factory's recovery attribute, and a brown
	// stage left a tick short completes.
	p.SetLocation(game.Location{X: 100, Y: 100, Z: 0})
	p.SetAttribute(goblinSceneExitAttribute, []any{float64(2956), float64(3510), float64(0)})
	g.quest.SetStage(p, goblinStageBrownAccepted)
	h.hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if p.Location() != (game.Location{X: 2956, Y: 3510, Z: 0}) {
		t.Fatalf("recovered location = %v, want exit", p.Location())
	}
	if !g.quest.IsComplete(p) {
		t.Fatal("brown-accepted login did not complete")
	}

	// The legacy dressing-room marker puts the player
	// outside the hut once.
	p2, _ := newTestPlayer("goblinlegacy")
	p2.SetAttribute(goblinLegacySceneAttribute, 1)
	g.refreshQuestsOnLogin(&plugins.PlayerLoginEvent{Player: p2, Username: p2.Username})
	if p2.Location() != goblinLegacySceneExit {
		t.Fatalf("legacy location = %v, want %v", p2.Location(), goblinLegacySceneExit)
	}
	if attrInt(p2.GetAttribute(goblinLegacySceneAttribute)) != 0 {
		t.Fatal("legacy marker not cleared")
	}
}
