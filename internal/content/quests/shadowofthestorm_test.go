package quests

// Phase 169 worker B tests: Shadow of the Storm. Uses the
// shared p169bEnv from thefinaldawn_test.go.

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestShadowRegistration(t *testing.T) {
	env := newP169bEnv(t)
	def := env.shadow.quest.Def()
	if def.Key != "shadow_of_the_storm" || def.VarpID != 602 ||
		def.VarbitID != 1372 || def.QuestPoints != 1 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 10 || *def.CompletionValue != 130 {
		t.Fatalf("started/completion = %d/%d",
			*def.StartedValue, *def.CompletionValue)
	}
	p, _ := p169bPlayer("sotsreg")
	if got := def.VarbitValue(130, p); got != 125 {
		t.Fatalf("completion varbit = %d, want 125", got)
	}
	if got := def.VarbitValue(124, p); got != 124 {
		t.Fatalf("stage 124 varbit = %d", got)
	}
	journal := def.BuildJournal(p, env.shadow.quest, 0, nil)
	if len(journal) == 0 || !strings.Contains(strings.Join(journal, " "), "Father Reen") {
		t.Fatalf("journal = %v", journal)
	}
}

func TestShadowStartGating(t *testing.T) {
	env := newP169bEnv(t)
	p, session := p169bPlayer("sotsstart")
	// Without prerequisites the start hook refuses.
	env.shadow.startHook(p)
	if !session.hasMessage("You need to have completed The Golem and Demon Slayer to start Shadow of the Storm.") {
		t.Fatalf("messages = %v", session.messages)
	}
	if env.shadow.stage(p) != 0 {
		t.Fatalf("stage = %d", env.shadow.stage(p))
	}
	env.completeStub(p, "the_golem")
	env.completeStub(p, "demon_slayer")
	env.shadow.startHook(p)
	if len(env.starts) == 0 {
		t.Fatal("no transcript start after prerequisites")
	}
	last := env.starts[len(env.starts)-1]
	if last.Variant != "starting-off" {
		t.Fatalf("variant = %q", last.Variant)
	}
	// Reen's line starts the quest.
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 893,
		Step: definition.DialogueStep{Speaker: "Father Reen", HasSpeaker: true},
		Text: "You should go to Uzer and find Badden at once, and tell him everything.",
	}
	env.shadow.dialogueLine(event)
	if event.Before == nil {
		t.Fatal("no before trigger on start line")
	}
	event.Before()
	if env.shadow.stage(p) != sotsStageStarted {
		t.Fatalf("stage = %d", env.shadow.stage(p))
	}
	if !session.hasMessage("You've started a new quest: <col=081190>Shadow of the Storm</col>") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestShadowVariants(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotsvar")
	env.shadow.quest.SetStage(p, sotsStageStarted)
	if got := env.shadow.variantFor(p, 1986); got != "to-uzer-talking-to-father-badden" {
		t.Fatalf("badden variant = %q", got)
	}
	env.shadow.quest.SetStage(p, sotsStageInfiltrate)
	if got := env.shadow.variantFor(p, 902); got != "infiltrating-the-wizards" {
		t.Fatalf("dave variant = %q", got)
	}
	env.shadow.quest.SetStage(p, sotsStageMatthew)
	if got := env.shadow.variantFor(p, 917); got != "infiltrating-the-wizards-asking-around-about-last-night-clay-golem" {
		t.Fatalf("golem variant = %q", got)
	}
	env.shadow.quest.SetStage(p, sotsStageRitualDone)
	if got := env.shadow.variantFor(p, 917); got != "performing-the-ritual-talking-to-the-clay-golem" {
		t.Fatalf("golem ritual variant = %q", got)
	}
	env.shadow.setBits(p, env.shadow.bits(p)|sotsBitReprogram)
	if got := env.shadow.variantFor(p, 917); got != "performing-the-ritual-talking-to-the-golem-after-reprogramming" {
		t.Fatalf("golem reprogrammed variant = %q", got)
	}
}

func TestShadowConditionsAndBlackClothing(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotscond")
	answer := func(stepID string) *bool {
		return env.shadow.condition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: 903,
				Pages: []plugins.NpcDialoguePage{{Page: sotsPage}},
			},
			StepID: stepID, HasStepID: true,
		})
	}
	if got := answer("fllvV0"); got == nil || !*got {
		t.Fatal("lost-Silverlight condition should be true")
	}
	p81Give(p, sotsSilverlightItem, 1)
	if got := answer("svZZrt"); got == nil || !*got {
		t.Fatal("owns-Silverlight condition should be true")
	}
	if got := answer("JikimW"); got == nil || !*got {
		t.Fatal("black<3 condition should be true with no black clothing")
	}
	if !sotsBlackClothingName("Black robe") ||
		sotsBlackClothingName("Black mask") ||
		sotsBlackClothingName("Blue robe") ||
		!sotsBlackClothingName("Darklight") {
		t.Fatal("black clothing name rules wrong")
	}
	if got := answer("PEnb-0"); got == nil || !*got {
		t.Fatal("people-left 4 condition should be true")
	}
}

func TestShadowDyeAndKiln(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotsdye")
	env.shadow.quest.SetStage(p, sotsStageStarted)
	p81Give(p, sotsSilverlightItem, 1)
	p81Give(p, sotsMushroomItem, 1)
	env.shadow.itemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotsMushroomItem,
		UsedWithItemID: sotsSilverlightItem,
	})
	if !sotsHas(p, sotsDyedItem) || sotsHas(p, sotsSilverlightItem) {
		t.Fatal("Silverlight not dyed")
	}
	// Clothing dye swaps slots and returns the vial.
	p81Give(p, sotsInkItem, 1)
	p81Give(p, 1027, 1) // green cape
	env.shadow.dyeClothing(p, 1027)
	if !sotsHas(p, 1019) || !sotsHas(p, sotsVialItem) || sotsHas(p, sotsInkItem) {
		t.Fatal("cape not dyed black / vial not returned")
	}
	// Kiln: wrong kiln, then the hidden one.
	env.shadow.quest.SetStage(p, sotsStageGolemTold)
	p.SetAttribute(sotsKilnAttr, 2)
	env.shadow.objectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotsKilnObjects[0],
	})
	if sotsHas(p, sotsTomeItem) {
		t.Fatal("tome from wrong kiln")
	}
	env.shadow.objectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotsKilnObjects[2],
	})
	if !sotsHas(p, sotsTomeItem) {
		t.Fatal("tome not found in hidden kiln")
	}
}

func TestShadowIncantationAndRituals(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotsritual")
	env.shadow.assignIncantation(p)
	if env.shadow.packedIncantation(p) == 0 {
		t.Fatal("incantation not assigned")
	}
	seen := map[int]bool{}
	for i := 0; i < 5; i++ {
		word := env.shadow.wordAt(p, i)
		if word < 1 || word > 5 || seen[word] {
			t.Fatalf("word %d = %d", i, word)
		}
		seen[word] = true
	}
	// First ritual: reverse order is correct.
	env.shadow.quest.SetStage(p, sotsStageRitual)
	var reverse []int
	for i := 4; i >= 0; i-- {
		reverse = append(reverse, env.shadow.wordAt(p, i)-1)
	}
	env.shadow.picks[p] = reverse
	if !env.shadow.picksCorrect(p, true) {
		t.Fatal("reverse picks should be correct for first ritual")
	}
	env.shadow.resolveFirstRitual(p)
	if env.shadow.stage(p) != sotsStageRitualDone {
		t.Fatalf("stage = %d after first ritual", env.shadow.stage(p))
	}
	env.processTicks(20)
	if env.shadow.bits(p)&sotsBitDenath == 0 {
		t.Fatal("Denath bit not set after closing")
	}
	// Second ritual: book order is correct.
	env.shadow.quest.SetStage(p, sotsStageReady)
	var forward []int
	for i := 0; i < 5; i++ {
		forward = append(forward, env.shadow.wordAt(p, i)-1)
	}
	env.shadow.picks[p] = forward
	if !env.shadow.picksCorrect(p, false) {
		t.Fatal("forward picks should be correct for second ritual")
	}
	env.shadow.resolveSecondRitual(p)
	if env.shadow.stage(p) != sotsStageSummoned {
		t.Fatalf("stage = %d after second ritual", env.shadow.stage(p))
	}
	// Wrong order fails.
	env.shadow.picks[p] = reverse
	if env.shadow.picksCorrect(p, false) {
		t.Fatal("reverse picks should fail the second ritual")
	}
}

func TestShadowRecruitAndArrival(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotsrecruit")
	env.shadow.quest.SetStage(p, sotsStageRitualDone)
	env.shadow.recruitEvilDave(p)
	if env.shadow.bits(p)&sotsBitDave == 0 || !sotsHas(p, sotsSigilItem) {
		t.Fatal("Dave not recruited / no sigil")
	}
	env.shadow.recruitHelper(p, sotsBitBadden, nil)
	if env.shadow.bits(p)&sotsBitBadden == 0 || sotsHas(p, sotsSigilItem) {
		t.Fatal("Badden not recruited / sigil not consumed")
	}
	env.processTicks(40)
	bits := env.shadow.bits(p)
	if bits&sotsBitDaveArr == 0 || bits&sotsBitBaddenArr == 0 {
		t.Fatalf("arrivals not settled, bits = %b", bits)
	}
	if env.shadow.peopleLeft(p) != 2 {
		t.Fatalf("peopleLeft = %d", env.shadow.peopleLeft(p))
	}
}

func TestShadowGolemReprogram(t *testing.T) {
	env := newP169bEnv(t)
	p, session := p169bPlayer("sotsgolem")
	env.shadow.quest.SetStage(p, sotsStageRitualDone)
	env.shadow.setBits(p, sotsBitGolemRefuse)
	p81Give(p, sotsImplementItem, 1)
	event := &plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 917, ItemID: sotsImplementItem,
	}
	env.shadow.itemOnNpc(event)
	if !event.Handled {
		t.Fatal("implement on golem not handled")
	}
	// The reprogram action sets the bit.
	env.shadow.dialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 917, StepID: "Aha_-j",
	})
	if env.shadow.bits(p)&sotsBitReprogram == 0 {
		t.Fatal("reprogram bit not set")
	}
	if session.varbitStat[sotsGolemVarbit] != 2 {
		t.Fatalf("golem varbit = %d, want 2", session.varbitStat[sotsGolemVarbit])
	}
}

func TestShadowAgrithKillAndReward(t *testing.T) {
	env := newP169bEnv(t)
	p, _ := p169bPlayer("sotskill")
	env.shadow.quest.SetStage(p, sotsStageSummoned)
	demon := game.NewNPC(sotsAgrithNPCID, sotsDemonTile)
	demon.SetRegistered(true)
	demon.SetOwner(p)
	env.shadow.demon[p] = demon
	// No Silverlight equipped: death prevented, regen to 12.
	before := &plugins.NpcBeforeDeathEvent{NPC: demon}
	env.shadow.npcBeforeDeath(before)
	if !before.PreventDeath || demon.CurrentHitpoints() != sotsDemonRegen {
		t.Fatalf("prevent=%v hp=%d", before.PreventDeath, demon.CurrentHitpoints())
	}
	// Equip dyed Silverlight adjacent: death allowed.
	p.Equipment().SetItem(3, game.NewItem(sotsDyedItem, 1))
	p81Move(p, game.Location{X: 2718, Y: 4899, Z: 2})
	before = &plugins.NpcBeforeDeathEvent{NPC: demon}
	env.shadow.npcBeforeDeath(before)
	if before.PreventDeath {
		t.Fatal("death prevented despite equipped dyed Silverlight in reach")
	}
	env.shadow.npcDeath(&plugins.NpcDeathEvent{NPC: demon, NpcID: sotsAgrithNPCID})
	if env.shadow.stage(p) != sotsStageKilled {
		t.Fatalf("stage = %d after kill", env.shadow.stage(p))
	}
	equippedDarklight := false
	for _, item := range p.Equipment().Items() {
		if item.ID() == sotsDarklightItem {
			equippedDarklight = true
		}
	}
	if !equippedDarklight {
		t.Fatal("Silverlight not converted to Darklight")
	}
	// Choose Magic, then complete.
	env.shadow.dialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 903, Option: "* Magic *",
	})
	magicBefore := p.Skills().Experience(game.SkillMagic)
	env.shadow.completeQuest(p)
	if !env.shadow.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillMagic); got-magicBefore < sotsCombatXP {
		t.Fatalf("magic xp gain = %d", got-magicBefore)
	}
}
