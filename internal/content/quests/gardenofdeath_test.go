package quests

// The Garden of Death tests (phase 132 worker B):
// start/journal, dungeon travel, tablet reading, the
// translation puzzle, clue scenery, vines, the warning
// note completion and the legacy-save migration.

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// godTestSession adds the enter-input prompt recording
// the shared fakeSession lacks.
type godTestSession struct {
	*fakeSession
	prompts []string
}

func (s *godTestSession) SendEnterInputPrompt(title string) {
	s.prompts = append(s.prompts, title)
}

func godObject(p *game.Player, objectID, x, y int, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objectID,
		Location:  game.Location{X: x, Y: y, Z: 0},
		Option:    option,
		HasOption: option != "",
	}
}

func TestGardenOfDeathFlow(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.garden
	p, fake := newTestPlayer("gardenFlow")
	session := &godTestSession{fakeSession: fake}
	p.Session = session
	p.SetLocation(game.Location{X: 1313, Y: 3468, Z: 0})

	if !p132bJournalHas(quest.journal(p, quest.quest, 0, nil), "level 20 Farming") {
		t.Fatal("stage 0 journal lacks the Farming requirement")
	}
	// Tent refuses under 20 Farming.
	quest.handleObject(godObject(p, godTentID, 1313, 3469, "search"))
	if !session.hasMessage("You need a Farming level of 20 to start this quest.") {
		t.Fatal("tent did not refuse under 20 Farming")
	}
	p.Skills().SetMaxLevels(game.SkillFarming, 20, false)
	p.Skills().SetCurrentLevels(game.SkillFarming, 20)
	quest.handleObject(godObject(p, godTentID, 1313, 3469, "search"))
	if len(env.starts) != 1 || env.starts[0].Variant != "starting-the-quest-searching-the-tent" {
		t.Fatal("tent search did not start the tent transcript")
	}
	// Start hook, journal hand-out, reading the journal.
	quest.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: godKasondeNPCID, Hook: godStartHook})
	if quest.quest.GetStage(p) != godStageStarted {
		t.Fatalf("stage = %d, want %d", quest.quest.GetStage(p), godStageStarted)
	}
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: godKasondeNPCID, StepID: "FLIJGW",
		Text: "You search the tent and find a journal. You take it."})
	if !p81Has(p, godJournalItemID, 1) {
		t.Fatal("journal not handed out")
	}
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godJournalItemID})
	if quest.quest.GetStage(p) != 4 {
		t.Fatalf("stage after reading journal = %d, want 4", quest.quest.GetStage(p))
	}
	if env.rt.bookOf(p) == nil {
		t.Fatal("journal book not opened")
	}
	// Conditions: secateurs and free slots.
	if got, ok := p132bCondition(quest.answerCondition, p, godKasondeNPCID, "", "OooLjQ"); !ok || !got {
		t.Fatalf("no-secateurs condition = %v,%v, want true,true", got, ok)
	}
	// Hole 1 travel (stage 4 meets the requirement).
	quest.handleObject(godObject(p, 46326, 1308, 3467, "climb-down"))
	env.processTicks(2)
	if p.Location() != (game.Location{X: 1309, Y: 9869, Z: 0}) {
		t.Fatalf("hole landing = %v, want 1309,9869,0", p.Location())
	}
	if quest.quest.GetStage(p) != 6 {
		t.Fatalf("stage after entering = %d, want 6", quest.quest.GetStage(p))
	}
	// Stone table gives tablet 1; reading it opens the
	// captured layout and advances to the read stage.
	quest.handleObject(godObject(p, godTableObjectIDs[0], 1306, 9885, "search"))
	if !p81Has(p, godTabletItemIDs[0], 1) || quest.quest.GetStage(p) != 8 {
		t.Fatal("first tablet not found at stage 8")
	}
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godTabletItemIDs[0]})
	if quest.quest.GetStage(p) != 10 {
		t.Fatalf("stage after reading tablet = %d, want 10", quest.quest.GetStage(p))
	}
	if quest.openedAs(p) != "first-tablet" {
		t.Fatalf("opened = %q, want first-tablet", quest.openedAs(p))
	}
	if text, ok := session.stringAt((godTabletGroup << 16) | 8); !ok ||
		!strings.Contains(text, "Amok miki") {
		t.Fatalf("tablet line 8 = %q, want the captured original", text)
	}
	// Closing the first tablet plays the reading
	// transcript (no translations item yet).
	quest.handleClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: godTabletGroup})
	last := env.starts[len(env.starts)-1]
	if last.Variant != "the-first-dungeon-reading-the-stone-tablet" {
		t.Fatalf("close variant = %q", last.Variant)
	}
	// Clue scenery is synced owner-only after reading.
	if len(env.objects) == 0 {
		t.Fatal("searchable scenery not synced")
	}
	// Search the dungeon-1 vase (first vase sibling)
	// for the dirty note.
	quest.handleObject(godObject(p, godVaseSearchID, 1304, 9882, "search"))
	if !p81Has(p, godDirtyNoteID, 1) {
		t.Fatal("dirty note not found by the vase")
	}
	// Translations hand-out advances to 12; opening the
	// interface to 14 and lists visible words.
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: godKasondeNPCID, StepID: "fBeqSs",
		Text: "You take the word translations."})
	if quest.quest.GetStage(p) != 12 || !p81Has(p, godTranslationsID, 1) {
		t.Fatal("translations not handed out at stage 12")
	}
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godTranslationsID})
	if quest.quest.GetStage(p) != 14 || quest.openedAs(p) != "translations" {
		t.Fatal("translations interface did not open at stage 14")
	}
	// The translate button prompts for a meaning.
	if !quest.handleButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (godTranslationsGroup << 16) | 5}) {
		t.Fatal("translate button not claimed")
	}
	if len(session.prompts) != 1 || p.GetEnteredSyntaxAction() == nil {
		t.Fatal("translation prompt not armed")
	}
	// Unknown and not-yet-visible meanings refuse.
	quest.translate(p, "banana")
	if !session.hasMessage("You can't think of any suitable translations for that word.") {
		t.Fatal("unknown meaning not refused")
	}
	quest.translate(p, "home") // Antil, dungeon 4 word
	if !session.hasMessage("You feel like that word has potential, but you can't think of any suitable translations for it at the moment.") {
		t.Fatal("invisible meaning not refused")
	}
	// Learn dungeon 1's required words; the last solves.
	for _, meaning := range []string{"island", "water", "time", "vessel"} {
		quest.translate(p, meaning)
	}
	if quest.quest.GetStage(p) != 14 {
		t.Fatalf("stage before solving = %d, want 14", quest.quest.GetStage(p))
	}
	quest.translate(p, "north")
	if quest.quest.GetStage(p) != 16 {
		t.Fatalf("stage after solving dungeon 1 = %d, want 16", quest.quest.GetStage(p))
	}
	if !session.hasMessage("You've discovered a new translation: North = Makt") {
		t.Fatal("translation discovery message not sent")
	}
	// Re-entering a known meaning refuses.
	quest.translate(p, "north")
	if !session.hasMessage("You've already discovered that translation.") {
		t.Fatal("known meaning not refused")
	}
	// Translated tablet text colours correct meanings.
	known := quest.translations(p)
	rendered := godTranslatedTablet(0, known)
	if !strings.Contains(rendered, "<col=33cc59>north</col>") ||
		!strings.Contains(rendered, "<col=33cc59>time</col>") {
		t.Fatalf("translated tablet = %q", rendered)
	}
	// A non-contextual accepted meaning renders blue.
	blue := godTranslatedTablet(0, map[string]bool{"death": true})
	if !strings.Contains(blue, "<col=32b5ff>death</col>") {
		t.Fatalf("blue translated tablet = %q", blue)
	}
	// Rope exit claims and travels out.
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: 46327}
	quest.rope(claim)
	if !claim.Handled {
		t.Fatal("rope climb not claimed")
	}
	env.processTicks(2)
	if p.Location() != (game.Location{X: 1309, Y: 3469, Z: 0}) {
		t.Fatalf("rope landing = %v, want 1309,3469,0", p.Location())
	}
}

func TestGardenOfDeathVinesAndCompletion(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.garden
	p, fake := newTestPlayer("gardenVines")
	session := &godTestSession{fakeSession: fake}
	p.Session = session
	quest.quest.SetStage(p, 20)
	p.SetLocation(game.Location{X: 1375, Y: 10023, Z: 0})

	// Inspecting the vines finds dirty note 2 (stage 22).
	quest.handleObject(godObject(p, godVinesTransformID, 1375, 10024, "inspect"))
	if !p81Has(p, godDirtyNote2ID, 1) || quest.quest.GetStage(p) != 22 {
		t.Fatal("dirty note 2 not found at stage 22")
	}
	// Cutting without secateurs refuses; with, advances
	// after 3 ticks.
	quest.handleObject(godObject(p, 46380, 1375, 10024, "cut"))
	if !session.hasMessage("You need some secateurs to cut through these vines.") {
		t.Fatal("vine cut without secateurs not refused")
	}
	p81Give(p, godSecateursID, 1)
	quest.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: godVinesTransformID, ItemID: godSecateursID,
		Location: game.Location{X: 1375, Y: 10024, Z: 0}})
	env.processTicks(4)
	if quest.quest.GetStage(p) != 24 {
		t.Fatalf("stage after cutting vines = %d, want 24", quest.quest.GetStage(p))
	}
	// Squeeze through.
	quest.handleObject(godObject(p, godVinesTransformID, 1375, 10024, "squeeze-through"))
	env.processTicks(2)
	if p.Location().Y != 10025 {
		t.Fatalf("squeeze landing y = %d, want 10025", p.Location().Y)
	}
	// Warning note: hand-out to 54, reading and closing
	// completes with Farming XP and 1 QP.
	quest.quest.SetStage(p, 52)
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: godKasondeNPCID, StepID: "YBLHVE",
		Text: "You take the warning note."})
	if quest.quest.GetStage(p) != 54 || !p81Has(p, godWarningNoteID, 1) {
		t.Fatal("warning note not handed out at stage 54")
	}
	xpBefore := p.Skills().Experience(game.SkillFarming)
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godWarningNoteID})
	if quest.openedAs(p) != "warning" {
		t.Fatal("warning note interface not opened")
	}
	quest.handleClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: godNoteGroup})
	if !quest.quest.IsComplete(p) {
		t.Fatal("closing the warning note did not complete the quest")
	}
	if got := p.Skills().Experience(game.SkillFarming) - xpBefore; got != 10000 {
		t.Fatalf("farming XP = %d, want 10000", got)
	}
	if got := p81Attr(p, questPointsAttribute); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if !p132bJournalHas(quest.journal(p, quest.quest, godStageComplete, nil), "QUEST COMPLETE!") {
		t.Fatal("complete journal missing")
	}
	env.processTicks(4)
	if !session.hasMessage("Although you've now discovered the fate of the Old Ones, you feel that there could be more to find. Perhaps you should continue exploring and see if you can fully translate the stone tablets.") {
		t.Fatal("post-completion statement not sent")
	}
}

func TestGardenOfDeathLegacyMigration(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.garden
	p, _ := newTestPlayer("gardenLegacy")
	// Old stage 3 (odd) with legacy word bits for
	// island|water migrates to stage 16.
	quest.quest.SetStage(p, 3)
	p.SetAttribute(godLegacyWordsAttr, 0b11)
	quest.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if quest.quest.GetStage(p) != 16 {
		t.Fatalf("migrated stage = %d, want 16", quest.quest.GetStage(p))
	}
	known := quest.translations(p)
	if !known["island"] || !known["water"] || known["time"] {
		t.Fatalf("migrated words = %v", known)
	}
	if p81Attr(p, godVersionAttr) != 1 {
		t.Fatal("stage version not stamped")
	}
	// A second login does not re-migrate.
	quest.quest.SetStage(p, 20)
	quest.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if quest.quest.GetStage(p) != 20 {
		t.Fatal("second login re-migrated the stage")
	}
}

func TestGardenOfDeathCarvingAndCompass(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.garden
	p, fake := newTestPlayer("gardenCarving")
	session := &godTestSession{fakeSession: fake}
	p.Session = session
	quest.quest.SetStage(p, 10)
	// Carving 5 reveals Ayak/Ehke/Tepat and opens its
	// reading interface.
	p81Give(p, godCarvingItemIDs[4], 1)
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godCarvingItemIDs[4]})
	visible := map[string]bool{}
	for _, word := range quest.visibleWords(p) {
		visible[word[0]] = true
	}
	if !visible["Ayak"] || !visible["Ehke"] || !visible["Tepat"] {
		t.Fatal("carving words not revealed")
	}
	found := false
	for _, id := range session.interfaces {
		if id == godCarvingGroups[4] {
			found = true
		}
	}
	if !found {
		t.Fatal("carving interface not opened")
	}
	// Compass statement.
	p81Give(p, godCompassID, 1)
	quest.handleItem(&plugins.PluginItemActionEvent{Player: p, ItemID: godCompassID})
	if !session.hasMessage("Rather than the usual labels, the compass points are instead marked as 'Makt', 'Uitt', 'Takam' and 'Silam'.") {
		t.Fatal("compass statement not sent")
	}
	// Fully translated: every context meaning known.
	quest.quest.SetStage(p, 50)
	for _, words := range godContextWords {
		for _, word := range words {
			if word == "Zema-Tal" {
				continue
			}
			base := godContextBase[strings.ToLower(word)]
			if base == "" {
				base = strings.ToLower(word)
			}
			p.SetAttribute(godWordsAttr, storedWords(p, base))
		}
	}
	if !quest.fullyTranslated(p) {
		t.Fatal("fully translated not detected")
	}
	if session.GetVarbit(godFullyVarbit) != 1 {
		t.Fatal("fully-translated varbit not sent")
	}
	if quest.fullyTranslated(p) {
		t.Fatal("fully translated reported twice")
	}
}

func storedWords(p *game.Player, add string) string {
	stored, _ := p.GetAttribute(godWordsAttr).(string)
	if stored == "" {
		return add
	}
	return stored + "|" + add
}
