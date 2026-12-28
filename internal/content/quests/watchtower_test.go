package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestWatchtowerVariantsAndStart(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("wtstart")
	q := env.wt

	if got := q.variantFor(p, wtWizardNPC); got !=
		"getting-started-speaking-to-the-watchtower-wizard" {
		t.Fatalf("wizard stage 0 variant = %q", got)
	}
	// The start line moves stage 0 → 1 through Before.
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: wtWizardNPC, Text: wtLineStartSearch,
		Pages: []game.TranscriptPageRef{{Page: wtPage}},
	}
	q.handleLine(event)
	if event.Before == nil {
		t.Fatalf("start line set no Before")
	}
	event.Before()
	if q.stage(p) != wtStageStarted {
		t.Fatalf("stage after start = %d", q.stage(p))
	}
	// Fingernails line: takes the nails, stage → 2.
	p81Give(p, wtFingernailsItem, 1)
	event = &game.NpcDialogueLineEvent{
		Player: p, NPCID: wtWizardNPC, Text: wtLineNailsThrown,
		Pages: []game.TranscriptPageRef{{Page: wtPage}},
	}
	q.handleLine(event)
	event.Before()
	if q.stage(p) != wtStageFingernails || wtHeld(p, wtFingernailsItem) {
		t.Fatalf("stage/nails after hand-in = %d/%v",
			q.stage(p), wtHeld(p, wtFingernailsItem))
	}
	if got := q.variantFor(p, wtOgNPC); got != "ogre-investigations-og" {
		t.Fatalf("og variant = %q", got)
	}
}

func TestWatchtowerConditionsAndTeleportLock(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("wtcond")
	q := env.wt

	cond := func(text string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: wtWizardNPC,
				Pages: []plugins.NpcDialoguePage{{Page: wtPage}},
			},
			Text: text,
		})
	}
	if got := cond("With the fingernails:"); got == nil || *got {
		t.Fatalf("fingernails condition = %v", got)
	}
	p81Give(p, wtFingernailsItem, 1)
	if got := cond("With the fingernails:"); got == nil || !*got {
		t.Fatalf("fingernails condition held = %v", got)
	}
	if got := cond("If the player has 20 coins:"); got == nil || *got {
		t.Fatalf("coins condition = %v", got)
	}
	// Teleport lock until the scroll is read (stage 14).
	tele := &plugins.CanTeleportEvent{
		Player: p, SpellName: "Watchtower Teleport",
	}
	q.canCastTeleport(tele)
	if tele.Allow == nil || *tele.Allow {
		t.Fatalf("teleport not denied before scroll read")
	}
	q.quest.SetStage(p, wtStageReadScroll)
	tele = &plugins.CanTeleportEvent{
		Player: p, SpellName: "Watchtower Teleport",
	}
	q.canCastTeleport(tele)
	if tele.Allow != nil {
		t.Fatalf("teleport denied after scroll read")
	}
}

func TestWatchtowerStateMigrationAndReward(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("wtstate")
	q := env.wt

	// Old completion 12 migrates to 13 with pillar
	// varbits lit.
	q.quest.SetStage(p, 12)
	// An old save arrives with no version stamp; the
	// test's SetStage fired the outside-jump hook, which
	// stamps it, so clear it back.
	p.SetAttribute(wtSaveVersionAttr, 0)
	q.migrate(p)
	if q.stage(p) != wtStageComplete {
		t.Fatalf("migrated stage = %d", q.stage(p))
	}
	for _, pillar := range wtPillars {
		if q.getVar(p, pillar.varbit) != 2 {
			t.Fatalf("pillar varbit %d = %d", pillar.varbit,
				q.getVar(p, pillar.varbit))
		}
	}
	// Outside jump resets varbits to the stage's implied set.
	q.handleStageChanged(&game.QuestStageChangedEvent{
		Player: p, Key: "watchtower", Stage: wtStageStarted,
	})
	if q.getVar(p, wtPillars[0].varbit) != 0 {
		t.Fatalf("pillar varbit not reset on outside jump")
	}
	// Reward: coins and scroll.
	q.grantReward(p, q.quest, CompleteOptions{})
	if got := p.Inventory().GetAmount(wtCoinsItem); got != wtCoins {
		t.Fatalf("reward coins = %d", got)
	}
	if !wtHeld(p, wtScrollItem) {
		t.Fatalf("reward scroll missing")
	}
	// Journal at stage 1 mentions the bushes.
	lines := q.buildJournal(p, q.quest, wtStageStarted, nil)
	joined := strings.Join(lines, " ")
	if !strings.Contains(joined, "bushes") {
		t.Fatalf("stage 1 journal = %v", lines)
	}
}

func TestWatchtowerPotionMixing(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("wtpotion")
	q := env.wt
	p.Skills().SetCurrentLevel(game.SkillHerblore, 14, true)
	q.quest.SetStage(p, wtStageRecipe)

	p81Give(p, wtGuamPotionItem, 1)
	p81Give(p, wtJangerberriesItem, 1)
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: wtGuamPotionItem,
		UsedWithItemID: wtJangerberriesItem,
	}
	q.handleItemOnItem(event)
	if !event.Handled || !wtHeld(p, wtGuamJangerItem) {
		t.Fatalf("guam+janger mix failed")
	}
	// Wrong order explodes instead of producing the potion.
	p81Give(p, wtGuamPotionItem, 1)
	p81Give(p, wtGroundBatItem, 1)
	event = &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: wtGuamPotionItem,
		UsedWithItemID: wtGroundBatItem,
	}
	q.handleItemOnItem(event)
	if !event.Handled || wtHeld(p, wtPotionItem) || !wtHeld(p, wtVialItem) {
		t.Fatalf("exploding mix wrong: handled=%v", event.Handled)
	}
}
