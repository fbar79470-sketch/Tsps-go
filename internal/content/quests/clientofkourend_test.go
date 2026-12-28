// Client of Kourend tests, plus the shared phase-132
// worker-A harness: a fresh runtime registering X Marks
// the Spot and the four Kourend house quests directly
// (quests.go wiring is the parent's), a recording dialogue
// playback, spawner and object manager.
package quests

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type k132aHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	cok     *clientOfKourend
	qot     *queenOfThieves
	totr    *taleOfTheRighteous
	dod     *depthsOfDespair
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	// gettable answers ObjectManager.Get by "id@x,y,z".
	gettable  map[string]plugins.GameObject
	starts    []*game.StartNamedRequest
	lampOpens []*xpreward.OpenRequest
	ferries   []*FerriesTravelEvent
}

type k132aObjectManager struct{ h *k132aHarness }

func (m k132aObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m k132aObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (m k132aObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m k132aObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject {
	return nil
}
func (m k132aObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return nil
}
func (m k132aObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m k132aObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m k132aObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return m.h.gettable[k132aObjectKey(id, loc)]
}
func (m k132aObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m k132aObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m k132aObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m k132aObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m k132aObjectManager) RemovePluginObjects() int             { return 0 }
func (m k132aObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func k132aObjectKey(id int, loc game.Location) string {
	return string(rune(id)) + "@" + loc.String()
}

func newK132aHarness(t *testing.T) *k132aHarness {
	t.Helper()
	h := &k132aHarness{
		rt:       newRuntime(),
		gettable: map[string]plugins.GameObject{},
	}
	questsPlugin := plugins.Plugin{
		Name: "K132aQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			registerXMarksTheSpot(h.rt, api)
			h.cok = registerClientOfKourend(h.rt, api)
			h.qot = registerQueenOfThieves(h.rt, api)
			h.totr = registerTaleOfTheRighteous(h.rt, api)
			h.dod = registerDepthsOfDespair(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "K132aPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("xpreward:open", func(payload any) {
				if req, ok := payload.(*xpreward.OpenRequest); ok {
					h.lampOpens = append(h.lampOpens, req)
				}
			})
			api.OnCustomEvent("ferries:travel", func(payload any) {
				if req, ok := payload.(*FerriesTravelEvent); ok {
					h.ferries = append(h.ferries, req)
				}
			})
		},
	}
	h.hub = plugins.NewHub(
		[]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	h.hub.SetTaskManager(game.NewTaskManager())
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
	h.hub.SetObjectManager(k132aObjectManager{h: h})
	h.hub.Load()
	return h
}

func (h *k132aHarness) lastStart(t *testing.T) *game.StartNamedRequest {
	t.Helper()
	if len(h.starts) == 0 {
		t.Fatal("no transcript started")
	}
	return h.starts[len(h.starts)-1]
}

func k132aVariant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice,
	p *game.Player, npcID int) string {
	choice := selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func k132aFillPack(p *game.Player) {
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(1000, 1)
	}
}

func TestClientOfKourendVariantGateAndStages(t *testing.T) {
	h := newK132aHarness(t)
	p, _ := newTestPlayer("cokvariant")

	// X Marks incomplete: Veos declines (no refusal branch).
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "" {
		t.Fatalf("stage 0 unqualified = %q, want none", got)
	}
	// Port Sarim Veos never plays the quest page.
	if got := k132aVariant(h.cok.selectVariant, p, 8484); got != "" {
		t.Fatalf("port sarim veos = %q, want none", got)
	}
	// House owners decline while the quest is inactive.
	if got := k132aVariant(h.cok.selectVariant, p, cokHouses[0].npcID); got != "" {
		t.Fatalf("leenz inactive = %q, want none", got)
	}

	h.rt.questByKey(cokXMarksKey).SetStage(p, xMarksStageComplete)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "starting-off" {
		t.Fatalf("stage 0 qualified = %q", got)
	}
	h.cok.quest.SetStage(p, cokStageStarted)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "starting-off-talking-to-veos-again" {
		t.Fatalf("stage 1 = %q", got)
	}
	if got := k132aVariant(h.cok.selectVariant, p, cokHouses[2].npcID); got != cokHouses[2].variant {
		t.Fatalf("munty active = %q", got)
	}
	h.cok.quest.SetStage(p, cokStageGathered)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "returning-to-veos" {
		t.Fatalf("stage 2 = %q", got)
	}
	h.cok.quest.SetStage(p, cokStageOrb)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "returning-to-veos-talking-to-veos-again-after-receiving-the-orb" {
		t.Fatalf("stage 3 = %q", got)
	}
	h.cok.quest.SetStage(p, cokStageOrbUsed)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != "finishing-up" {
		t.Fatalf("stage 4 = %q", got)
	}
	h.cok.quest.SetStage(p, cokStageComplete)
	if got := k132aVariant(h.cok.selectVariant, p, cokPiscariliusVeosID); got != cokPostQuestVar {
		t.Fatalf("complete = %q", got)
	}
	if got := h.cok.wireValue(cokStageComplete, p); got != 9 {
		t.Fatalf("wire complete = %d, want 9", got)
	}
	if got := h.cok.wireValue(cokStageOrb, p); got != 4 {
		t.Fatalf("wire orb = %d, want 4", got)
	}
}

func TestClientOfKourendPlaythrough(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := newTestPlayer("cokplay")
	h.rt.questByKey(cokXMarksKey).SetStage(p, xMarksStageComplete)

	h.cok.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: cokPiscariliusVeosID, Hook: cokStartHook})
	if got := h.cok.quest.GetStage(p); got != cokStageStarted {
		t.Fatalf("stage after start hook = %d", got)
	}
	h.cok.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokStartScrollMsg, Kind: "message"})
	if !k132aHeld(p, cokEnchantedScrollID) {
		t.Fatal("enchanted scroll not given")
	}

	// Feather on scroll starts the quill transcript; the
	// receive step consumes the feather and gives the quill.
	p.Inventory().Adds(314, 1)
	use := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 314, UsedWithItemID: cokEnchantedScrollID}
	h.cok.handleItemOnItem(use)
	if !use.Handled {
		t.Fatal("feather-on-scroll not claimed")
	}
	if got := h.lastStart(t).Variant; got != "starting-off-using-a-feather-on-enchanted-scroll" {
		t.Fatalf("quill variant = %q", got)
	}
	receive := &game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokQuillReceive, Action: "receive"}
	h.cok.handleAction(receive)
	if !receive.Handled || k132aHeld(p, 314) || !k132aHeld(p, cokEnchantedQuillID) {
		t.Fatal("quill receive did not swap feather for quill")
	}

	// Quill conditions for a house owner.
	ask := func(npcID int, stepID string) *bool {
		return h.cok.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			StepID:             stepID,
		})
	}
	if got := ask(cokHouses[0].npcID, "Lm11Ba"); got == nil || !*got {
		t.Fatalf("quill present = %v", got)
	}
	if got := ask(cokHouses[0].npcID, "Cilrda"); got == nil || *got {
		t.Fatalf("quill missing = %v, want false", got)
	}
	if got := ask(cokHouses[0].npcID, cokHouses[0].lastConditionID); got == nil || *got {
		t.Fatalf("leenz last = %v, want false", got)
	}

	// Interview all five owners; the fifth gathers.
	for i := range cokHouses {
		stepID := cokHouses[i].doneMessageID
		if i == len(cokHouses)-1 {
			stepID = cokHouses[i].lastMessageID
		}
		h.cok.handleAction(&game.NpcDialogueActionEvent{
			Player: p, NPCID: cokHouses[i].npcID, StepID: stepID, Kind: "message"})
		if sess.varbitStat[cokHouses[i].varbitID] != 1 {
			t.Fatalf("house varbit %d not set", cokHouses[i].varbitID)
		}
	}
	if got := h.cok.quest.GetStage(p); got != cokStageGathered {
		t.Fatalf("stage after houses = %d, want 2", got)
	}
	if sess.varbitStat[cokRevealVarbit] != 1 {
		t.Fatal("reveal varbit not set")
	}

	// Items removed, orb handed over.
	h.cok.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokItemsRemovedMsg, Kind: "message"})
	if k132aHeld(p, cokEnchantedScrollID) || k132aHeld(p, cokEnchantedQuillID) {
		t.Fatal("scroll/quill not removed")
	}
	orb := &game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokOrbReceive, Action: "receive"}
	h.cok.handleAction(orb)
	if got := h.cok.quest.GetStage(p); got != cokStageOrb {
		t.Fatalf("stage after orb = %d, want 3", got)
	}
	if !k132aHeld(p, cokMysteriousOrbID) {
		t.Fatal("orb not given")
	}
	if sess.varbitStat[cokProgressVarbit] != cokWireOrb {
		t.Fatalf("progress varbit = %d, want 4", sess.varbitStat[cokProgressVarbit])
	}

	// Activate far from the altar, then at it; shatter.
	if !h.cok.activateOrb(&plugins.PluginItemActionEvent{
		Player: p, ItemID: cokMysteriousOrbID}) {
		t.Fatal("activate not claimed")
	}
	if got := h.lastStart(t).Variant; got != "activating-the-orb-trying-to-activate-the-orb-in-a-different-location" {
		t.Fatalf("far activate variant = %q", got)
	}
	p.SetLocation(cokDarkAltarTile)
	h.cok.activateOrb(&plugins.PluginItemActionEvent{Player: p, ItemID: cokMysteriousOrbID})
	if got := h.lastStart(t).Variant; got != "activating-the-orb-using-the-activate-option-on-the-mysterious-orb-by-the-dark-altar" {
		t.Fatalf("altar activate variant = %q", got)
	}
	h.cok.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokOrbShatterMsg, Kind: "message"})
	if got := h.cok.quest.GetStage(p); got != cokStageOrbUsed {
		t.Fatalf("stage after shatter = %d, want 4", got)
	}
	if k132aHeld(p, cokMysteriousOrbID) || !k132aHeld(p, cokBrokenGlassID) {
		t.Fatal("orb did not shatter into broken glass")
	}

	// Completion: memoirs + two lamps + 1 QP.
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokCompleteAction}
	h.cok.handleAction(complete)
	if !complete.Handled || !complete.End {
		t.Fatal("complete action not handled/ended")
	}
	if !h.cok.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if !k132aHeld(p, cokMemoirsID) {
		t.Fatal("memoirs not rewarded")
	}
	if got := p.Inventory().GetAmount(cokAntiqueLampID); got != 2 {
		t.Fatalf("lamps = %d, want 2", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if sess.varbitStat[cokProgressVarbit] != cokWireComplete {
		t.Fatalf("progress varbit = %d, want 9", sess.varbitStat[cokProgressVarbit])
	}
	lines := h.cok.journal(p, h.cok.quest, cokStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestClientOfKourendOrbRefusedFullPack(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := newTestPlayer("cokfull")
	h.cok.quest.SetStage(p, cokStageGathered)
	k132aFillPack(p)
	orb := &game.NpcDialogueActionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokOrbReceive, Action: "receive"}
	h.cok.handleAction(orb)
	if got := h.cok.quest.GetStage(p); got != cokStageGathered {
		t.Fatalf("stage = %d, want 2 kept", got)
	}
	if !orb.End {
		t.Fatal("full-pack orb handover did not end dialogue")
	}
	if !sess.hasMessage("You need a free inventory space.") {
		t.Fatalf("no-space message missing: %v", sess.messages)
	}
}

func TestClientOfKourendLampSailAndMemoirs(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := newTestPlayer("coklamp")
	p.Inventory().Adds(cokAntiqueLampID, 1)
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == cokAntiqueLampID {
			slot = i
		}
	}
	if slot < 0 {
		t.Fatal("lamp slot not found")
	}
	if !h.cok.rubLamp(&plugins.PluginItemActionEvent{
		Player: p, ItemID: cokAntiqueLampID, Slot: slot}) {
		t.Fatal("lamp rub not claimed")
	}
	if len(h.lampOpens) != 1 {
		t.Fatalf("lamp opens = %d", len(h.lampOpens))
	}
	before := p.Skills().Experience(game.SkillAttack)
	text := h.lampOpens[0].OnConfirm(game.SkillAttack, "Attack")
	if text == nil || *text != "You have been awarded 500 Attack XP!" {
		t.Fatalf("lamp confirm text = %v", text)
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got != cokLampXP {
		t.Fatalf("lamp xp = %d, want 500", got)
	}
	if k132aHeld(p, cokAntiqueLampID) {
		t.Fatal("lamp not consumed")
	}
	// X Marks' lamp is not ours.
	if h.cok.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: xMarksLampID}) {
		t.Fatal("claimed X Marks lamp")
	}

	// Sail action at Port Sarim Veos lands in Piscarilius.
	sail := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 10723, StepID: cokVeosSailAction}
	h.cok.handleAction(sail)
	if !sail.Handled || p.Location() != cokPiscariliusLanding {
		t.Fatalf("sail landing = %v handled=%v", p.Location(), sail.Handled)
	}
	if attrInt(p.GetAttribute(cokZeahVisitedAttr)) != 1 ||
		sess.varbitStat[cokZeahVisitedBit] != 1 {
		t.Fatal("zeah visited not marked")
	}

	// Choice + departure line emits ferries:travel and
	// falls back to the plain Piscarilius move.
	p.SetLocation(game.Location{X: 3054, Y: 3245, Z: 0})
	h.cok.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 8484, Hook: "x"})
	h.cok.rememberSailChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 8484,
		Option: "I'd like to travel to Port Piscarilius, please."})
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: 8484, Text: "As you wish."}
	h.cok.finishSailLine(line)
	if line.After == nil {
		t.Fatal("departure line has no After")
	}
	line.After()
	if len(h.ferries) != 1 || h.ferries[0].Route != "kourend-piscarilius" {
		t.Fatalf("ferries emits = %+v", h.ferries)
	}
	if p.Location() != cokPiscariliusLanding {
		t.Fatalf("fallback landing = %v", p.Location())
	}

	// Lost memoirs reclaim: full pack skips the receipt line.
	h.cok.quest.SetStage(p, cokStageComplete)
	k132aFillPack(p)
	h.cok.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: cokPiscariliusVeosID, StepID: cokMissingMemoirs})
	receipt := &game.NpcDialogueLineEvent{
		Player: p, NPCID: cokPiscariliusVeosID, Text: cokMemoirsLine}
	h.cok.handleMemoirsLine(receipt)
	if !receipt.Skip {
		t.Fatal("memoirs receipt line not skipped on full pack")
	}
	if !sess.hasMessage("You need a free inventory space.") {
		t.Fatal("memoirs no-space message missing")
	}
}
