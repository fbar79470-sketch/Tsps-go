// Phase 164 worker A tests: A Tail of Two Cats, The Red
// Reef and Swan Song, registered directly on a fresh
// runtime (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p164aHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	cycle   int64
	stubs   map[string]*Quest
	tail    *tailOfTwoCats
	reef    *redReef
	swan    *swanSong
	spawned []*game.NPC
	starts  []*game.StartNamedRequest
}

func newP164aHarness(t *testing.T) *p164aHarness {
	t.Helper()
	h := &p164aHarness{rt: newRuntime(), stubs: map[string]*Quest{}}
	questsPlugin := plugins.Plugin{
		Name: "P164aQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			h.rt.npcsFunc = func() []*game.NPC { return h.spawned }
			for _, key := range []string{
				"ictlharins_little_helper", "troubled_tortugans",
				"one_small_favour", "garden_of_tranquillity",
				"legends_quest", "dragon_slayer_ii",
			} {
				h.stubs[key] = h.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100),
				})
			}
			h.tail = registerTailOfTwoCats(h.rt, api)
			h.reef = registerRedReef(h.rt, api)
			h.swan = registerSwanSong(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P164aPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.tasks = game.NewTaskManager()
	h.hub = plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(h.tasks)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	h.hub.Load()
	return h
}

func (h *p164aHarness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

func (h *p164aHarness) completeStub(p *game.Player, key string) {
	h.stubs[key].SetStage(p, 100)
}

func p164aVariant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func p164aSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

// p164aItemDefs names the items the name-driven branches
// read (logs, Saradomin gear).
type p164aItemDefs struct{ fakeItemDefs }

func (p164aItemDefs) ItemName(id int) string {
	switch id {
	case 1511:
		return "Logs"
	case 2661:
		return "Saradomin platebody"
	}
	return ""
}

func TestPhase164TailOfTwoCatsFullRun(t *testing.T) {
	h := newP164aHarness(t)
	p, session := newTestPlayer("tailtest")
	p.SetItemDefinitions(p164aItemDefs{})
	tail := h.tail

	// Start hook, Hild enchant (5 death runes + amulet).
	tail.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tocUnferthNPC, Hook: tocStartHook,
	})
	if tail.stage(p) != tocStageStarted {
		t.Fatalf("stage after start = %d", tail.stage(p))
	}
	if got := p164aVariant(tail.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: tocHildNPC,
	})); got != "starting-out-talking-to-hild" {
		t.Fatalf("Hild variant = %q", got)
	}
	p.Inventory().Adds(tocCatspeakItem, 1)
	p.Inventory().Adds(tocDeathRuneItem, 5)
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tocHildNPC, StepID: "XfUKZ6", Kind: "message",
	})
	if tail.stage(p) != tocStageEnchanted || !p81Has(p, tocCatspeakEItem, 1) ||
		p81Has(p, tocDeathRuneItem, 1) {
		t.Fatal("amulet not enchanted")
	}
	if got := session.GetVarbit(tocVarbitQuest); got != 15 {
		t.Fatalf("wire stage = %d, want 15", got)
	}

	// Bob -> Gertrude -> Reldo -> Bob -> Sphinx chores.
	p164aVariant(tail.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: tocBobNPC}))
	if tail.stage(p) != tocStageFoundBob {
		t.Fatalf("stage after Bob = %d", tail.stage(p))
	}
	if !tail.talkToGertrude(&plugins.NpcInteractionEvent{Player: p, NpcID: 7284}) {
		t.Fatal("Gertrude talk not claimed")
	}
	tail.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 7284, Option: "Ask about Bob's parents.",
	})
	if tail.stage(p) != tocStageGertrude {
		t.Fatalf("stage after Gertrude = %d", tail.stage(p))
	}
	tail.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 4242, Option: "I have a cat related question.",
	})
	if tail.stage(p) != tocStageReldo {
		t.Fatalf("stage after Reldo = %d", tail.stage(p))
	}
	p164aVariant(tail.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: tocBobNPC}))
	if tail.stage(p) != tocStageToldBob {
		t.Fatalf("stage after telling Bob = %d", tail.stage(p))
	}
	if !tail.talkToSphinx(&plugins.NpcInteractionEvent{Player: p, NpcID: 2637}) {
		t.Fatal("Sphinx talk not claimed")
	}
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 2637, StepID: "5-sEgA", Kind: "message",
	})
	if tail.stage(p) != tocStageChores || !p81Has(p, tocChoresItem, 1) {
		t.Fatal("chores not started")
	}

	// Chores: bed, fireplace, table, shears, patch.
	tail.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tocBedObject,
	})
	p.Inventory().Adds(1511, 1)
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 1511, ObjectID: tocFireplaceObject,
	})
	p.Inventory().Adds(tocTinderboxItem, 1)
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: tocTinderboxItem, ObjectID: tocFireplaceObject,
	})
	p.Inventory().Adds(1897, 1)
	p.Inventory().Adds(1927, 1)
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 1897, ObjectID: tocTableObject,
	})
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 1927, ObjectID: tocTableObject,
	})
	tail.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: tocUnferthNPC, ItemID: 1735,
	})
	p.Inventory().Adds(5341, 1)
	p.Inventory().Adds(5343, 1)
	p.Inventory().Adds(tocPotatoSeedItem, 4)
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 5341, ObjectID: tocPatchObject,
	})
	tail.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: tocPotatoSeedItem, ObjectID: tocPatchObject,
	})
	if tail.garden(p) != 4 {
		t.Fatalf("garden after planting = %d", tail.garden(p))
	}
	tail.handleAdvanceTime(map[string]any{
		"player": p, "ms": tocPatchGrowthMS + 1000,
	})
	if tail.stage(p) != tocStageChoresOK || !tail.choresDone(p) {
		t.Fatalf("stage after chores = %d", tail.stage(p))
	}

	// Unferth ill -> Apothecary hat -> cure in disguise.
	p164aVariant(tail.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: tocUnferthNPC,
	}))
	if tail.stage(p) != tocStageMedical {
		t.Fatalf("stage after chores report = %d", tail.stage(p))
	}
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tocApothecaryNPC, StepID: "nlTu2_", Kind: "message",
	})
	if tail.stage(p) != tocStageApoth || !p81Has(p, tocDoctorsHatItem, 1) {
		t.Fatal("doctor hat not given")
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(tocDoctorsHatItem, 1))
	p.Equipment().SetItem(game.BodySlot, game.NewItem(1833, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(1835, 1))
	p.Inventory().Adds(227, 1)
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: tocUnferthNPC},
		StepID:             "De2r23",
	}
	if answer := tail.answerCondition(cond); answer == nil || !*answer {
		t.Fatal("canCure condition false in disguise")
	}
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tocUnferthNPC, StepID: "Ijadj5", Kind: "message",
	})
	if tail.stage(p) != tocStageCured || p81Has(p, 227, 1) {
		t.Fatal("Unferth not cured")
	}

	// Bob back, complete, present + lamp.
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tocBobNPC, StepID: "EmFpdJ", Text: "back",
	})
	if tail.stage(p) != tocStageBobBack || p.Location() != tocBurthorpeTile {
		t.Fatal("Bob-back teleport/stage wrong")
	}
	pointsBefore := p81Attr(p, questPointsAttribute)
	tail.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tocUnferthNPC, StepID: "-5euge",
	})
	if tail.stage(p) != tocStageComplete || !p81Has(p, tocPresentItem, 1) {
		t.Fatal("quest not completed with present")
	}
	if got := p81Attr(p, questPointsAttribute) - pointsBefore; got != 2 {
		t.Fatalf("QP gained = %d, want 2", got)
	}
	if !tail.openPresent(&plugins.PluginItemActionEvent{
		Player: p, ItemID: tocPresentItem, Option: "Open",
	}) || p.Inventory().GetAmount(tocAntiqueLampItem) != 2 ||
		!p81Has(p, tocMouseToyItem, 1) {
		t.Fatal("present contents wrong")
	}
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == tocAntiqueLampItem {
			slot = i
			break
		}
	}
	if slot < 0 || !tail.rubLamp(&plugins.PluginItemActionEvent{
		Player: p, ItemID: tocAntiqueLampItem, Slot: slot, Option: "Rub",
	}) {
		t.Fatal("lamp rub not claimed")
	}
	xpBefore := p.Skills().Experience(game.SkillAttack)
	request := tail.lampPending[p]
	if text := tail.confirmLamp(p, request, game.SkillAttack, "Attack"); text == nil ||
		!strings.Contains(*text, "2500") {
		t.Fatalf("lamp confirm = %v", text)
	}
	if got := p.Skills().Experience(game.SkillAttack) - xpBefore; got != tocLampXP {
		t.Fatalf("lamp XP = %d, want %d", got, tocLampXP)
	}
	if lines := tail.buildJournal(p, tail.quest, tail.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}
}
