package quests

// Phase 163 worker tests: Mourning's End Part II, The
// Heart of Darkness and Regicide, registered directly on
// a fresh runtime (quests.go wiring is the
// coordinator's). Prerequisite quests are stubs with
// completion value 100.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p163cHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	me2     *mourningsEndPartII
	hod     *heartOfDarkness
	reg     *regicide
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	starts  []*game.StartNamedRequest
	prompts *game.MultiChatboxPrompt
}

func newP163cHarness(t *testing.T) *p163cHarness {
	t.Helper()
	h := &p163cHarness{rt: newRuntime(), tasks: game.NewTaskManager()}
	h.rt.tasks = h.tasks
	questsPlugin := plugins.Plugin{
		Name: "P163cQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{"underground_pass", "twilights_promise", "perilous_moons"} {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			h.me2 = registerMourningsEndPartII(h.rt, api)
			h.hod = registerTheHeartOfDarkness(h.rt, api)
			h.reg = registerRegicide(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P163cPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(h.tasks)
	h.prompts = game.NewMultiChatboxPrompt(nil)
	h.hub.SetMultiChatboxPrompt(h.prompts)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(harnessObjectManager{h: &harness{objects: nil}})
	h.hub.SetItemOnGroundManager(game.NewGroundItemManager(game.GroundItemManagerConfig{}))
	h.hub.Load()
	return h
}

func (h *p163cHarness) ticks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		h.tasks.Process(cycle)
	}
}

func (h *p163cHarness) lastVariant() string {
	if len(h.starts) == 0 {
		return ""
	}
	return h.starts[len(h.starts)-1].Variant
}

func p163cSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p163cCompleteStub(h *p163cHarness, p *game.Player, key string) {
	if quest := h.rt.questByKey(key); quest != nil {
		quest.SetStage(p, 100)
	}
}

func TestMourningsEndPartIIFullRun(t *testing.T) {
	h := newP163cHarness(t)
	p, session := newTestPlayer("me2test")
	m := h.me2
	m.random = func(int) int { return 0 }

	// Start hook only from Arianwyn, only once.
	m.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3415, Hook: me2StartHook})
	if m.stage(p) != 0 {
		t.Fatal("start hook fired for Essyllt")
	}
	m.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 3432, Hook: me2StartHook})
	if m.stage(p) != me2StageStarted {
		t.Fatalf("stage after start = %d", m.stage(p))
	}
	if !m.talkToArianwyn(&plugins.NpcInteractionEvent{Player: p, NpcID: 3432}) ||
		h.lastVariant() != "starting-the-quest-talking-to-arianwyn-again" {
		t.Fatalf("Arianwyn variant = %q", h.lastVariant())
	}

	// Essyllt's key via the condition side effect.
	if !m.talkToEssyllt(&plugins.NpcInteractionEvent{Player: p, NpcID: 3415}) ||
		h.lastVariant() != "talking-to-essylt" {
		t.Fatalf("Essyllt variant = %q", h.lastVariant())
	}
	cond := &plugins.NpcDialogueConditionEvent{}
	cond.Player, cond.StepID, cond.HasStepID = p, "mQu-Pn", true
	if got := m.answerCondition(cond); got == nil || !*got {
		t.Fatal("key condition should be true before the key")
	}
	m.handleCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "mQu-Pn"})
	if m.stage(p) != me2StageTunnelAccess || !p81Has(p, me2NewKeyItem, 1) {
		t.Fatalf("key stage=%d held=%v", m.stage(p), p81Has(p, me2NewKeyItem, 1))
	}
	if got := m.answerCondition(cond); got == nil || *got {
		t.Fatal("key condition should be false with the key")
	}

	// Temple found, journal + notes, chisel sample.
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Vm3Uax"})
	if m.stage(p) != me2StageTempleFound {
		t.Fatal("temple not found")
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "RkA8UR"})
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "oF2-c3"})
	if !p81Has(p, me2EdernsJournalItem, 1) || !p81Has(p, me2ColourWheelItem, 1) ||
		!p81Has(p, me2ScrawledNotesItem, 1) {
		t.Fatal("journal/notes not given")
	}
	p.Inventory().Adds(me2ChiselItem, 1)
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: me2ChiselItem, ObjectID: me2BlackenedCrystalLoc})
	if m.stage(p) != me2StageSample || !p81Has(p, me2BlackenedCrystal, 1) {
		t.Fatal("sample not chipped")
	}

	// Arianwyn makes the new crystal.
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "sbwN7P"})
	if m.stage(p) != me2StageCrystalMade || !p81Has(p, me2NewlyMadeCrystal, 1) ||
		p81Has(p, me2BlackenedCrystal, 1) {
		t.Fatal("crystal not made")
	}

	// Dispenser reset opens the altar door; pass through.
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 9748})
	if m.stage(p) != me2StagePuzzle {
		t.Fatal("dispenser did not advance")
	}
	if session.varbitStat[me2VarbitAltarDoor] != 1 {
		t.Fatalf("altar door varbit = %d", session.varbitStat[me2VarbitAltarDoor])
	}
	p.SetLocation(game.Location{X: 1860, Y: 4639, Z: 0})
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p,
		ObjectID: me2AltarLightDoorLoc, Location: game.Location{X: me2AltarDoorX, Y: 4639, Z: 0}})
	if p.Location().X != me2AltarDoorX+me2AltarDoorOffset {
		t.Fatalf("door pass landed at %v", p.Location())
	}
	if session.varbitStat[me2VarbitThorgel] != 1 {
		t.Fatal("Thorgel appearance varbit not sent")
	}

	// Thorgel: meet, list, multi-trip hand-in.
	if !m.talkToThorgel(&plugins.NpcInteractionEvent{Player: p, NpcID: me2ThorgelNPC}) ||
		h.lastVariant() != "the-temple-of-light-meeting-thorgel" {
		t.Fatalf("Thorgel variant = %q", h.lastVariant())
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "GOaSlo"})
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "w-k6Vo"})
	if m.stage(p) != me2StageList || !p81Has(p, me2ItemListItem, 1) {
		t.Fatal("list not issued")
	}
	required := m.requiredIDs(p)
	if len(required) != 50 || required[47] != me2ThorgelTickets[0] {
		t.Fatalf("required list = %v", required)
	}
	// Partial trip: hand in everything but the last item,
	// in inventory-sized batches.
	outstanding := m.outstandingIDs(p)
	for len(outstanding) > 15 {
		batch := outstanding
		if len(batch) > 15 {
			batch = batch[:15]
		}
		for _, id := range batch {
			if !p81Has(p, id, 1) {
				p.Inventory().Adds(id, 1)
			}
		}
		partial := &plugins.NpcDialogueConditionEvent{}
		partial.Player, partial.StepID, partial.HasStepID = p, "4mvfGW", true
		if got := m.answerCondition(partial); got == nil || !*got {
			t.Fatalf("partial hand-in condition false stage=%d any=%v all=%v outstanding=%d free=%d batch=%v", m.stage(p), m.hasAnyOutstanding(p), m.hasAllOutstanding(p), len(outstanding), p81FreeSlots(p), batch)
		}
		m.handleCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "4mvfGW"})
		outstanding = m.outstandingIDs(p)
	}
	// Final trip: talisman + stage 9.
	for _, id := range outstanding {
		if !p81Has(p, id, 1) {
			p.Inventory().Adds(id, 1)
		}
	}
	final := &plugins.NpcDialogueConditionEvent{}
	final.Player, final.StepID, final.HasStepID = p, "D9BEmz", true
	if got := m.answerCondition(final); got == nil || !*got {
		t.Fatal("final hand-in condition false")
	}
	m.handleCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "D9BEmz"})
	if m.stage(p) != me2StageTalisman || !p81Has(p, me2DeathTalismanItem, 1) {
		t.Fatal("talisman not granted")
	}
	if len(m.outstandingIDs(p)) != 0 {
		t.Fatal("list not finished")
	}

	// Charge on the altar, reseal, complete.
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: me2NewlyMadeCrystal, ObjectID: me2TempleDeathAltarLoc})
	if h.lastVariant() != "the-temple-of-light-charging-the-newly-made-crystal-on-the-death-altar" {
		t.Fatalf("charge variant = %q", h.lastVariant())
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "vExKj3"})
	if m.stage(p) != me2StagePowered || !p81Has(p, me2PoweredCrystal, 1) {
		t.Fatal("crystal not powered")
	}
	m.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: me2PoweredCrystal, ObjectID: me2BlackenedCrystalLoc})
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "IvFJds"})
	if m.stage(p) != me2StageResealed || p81Has(p, me2PoweredCrystal, 1) {
		t.Fatal("temple not resealed")
	}
	if !m.talkToArianwyn(&plugins.NpcInteractionEvent{Player: p, NpcID: 3432}) ||
		h.lastVariant() != "informing-arianwyn" {
		t.Fatalf("inform variant = %q", h.lastVariant())
	}
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "uE8R1r"})
	if m.stage(p) != me2StageComplete || !m.quest.IsComplete(p) {
		t.Fatalf("not complete, stage=%d", m.stage(p))
	}
	if !p81Has(p, me2CrystalTrinketItem, 1) {
		t.Fatal("crystal trinket not rewarded")
	}
	if xp := p.Skills().Experience(game.SkillAgility); xp < 60000 {
		t.Fatalf("Agility XP = %d", xp)
	}
	if points := attrInt(p.GetAttribute(questPointsAttribute)); points != 2 {
		t.Fatalf("quest points = %d", points)
	}
	journal := strings.Join(m.buildJournal(p, m.quest, m.stage(p), nil), "\n")
	if !strings.Contains(journal, "QUEST COMPLETE!") {
		t.Fatalf("journal = %q", journal)
	}
	// Post-quest Arianwyn fails closed to her own chat
	// (no Song of the Elves answerer registered).
	if !m.talkToArianwyn(&plugins.NpcInteractionEvent{Player: p, NpcID: 3432}) ||
		h.lastVariant() != "after-mourning-s-end-part-ii" {
		t.Fatalf("post-quest variant = %q", h.lastVariant())
	}
}

func TestMourningsEndPartIIGates(t *testing.T) {
	h := newP163cHarness(t)
	p, _ := newTestPlayer("me2gates")
	m := h.me2

	// Essyllt/Thorgel unclaimed before their stages.
	if m.talkToEssyllt(&plugins.NpcInteractionEvent{Player: p, NpcID: 3415}) {
		t.Fatal("Essyllt claimed at stage 0")
	}
	if m.talkToThorgel(&plugins.NpcInteractionEvent{Player: p, NpcID: me2ThorgelNPC}) {
		t.Fatal("Thorgel claimed before the puzzle")
	}
	// Dispenser before the crystal: message, no advance.
	m.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 9749})
	if m.stage(p) != 0 {
		t.Fatal("dispenser advanced early")
	}
	// Altar door blocks before the puzzle.
	p.SetLocation(game.Location{X: 1860, Y: 4639, Z: 0})
	m.passAltarDoor(p, game.Location{X: me2AltarDoorX, Y: 4639, Z: 0})
	if p.Location().X != 1860 {
		t.Fatal("altar door passed early")
	}
	// Complete action refuses before resealing.
	m.quest.SetStage(p, me2StagePowered)
	m.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "uE8R1r"})
	if m.quest.IsComplete(p) {
		t.Fatal("completed before resealing")
	}
	// Unknown condition ids are not answered.
	cond := &plugins.NpcDialogueConditionEvent{}
	cond.Player, cond.StepID, cond.HasStepID = p, "zzzzzz", true
	if m.answerCondition(cond) != nil {
		t.Fatal("unknown condition answered")
	}
	// Journal before starting.
	journal := strings.Join(m.buildJournal(p, m.quest, 0, nil), "\n")
	if journal == "" {
		t.Fatal("empty start journal")
	}
}
