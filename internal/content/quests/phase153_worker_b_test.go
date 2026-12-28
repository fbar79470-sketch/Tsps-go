// Phase 153 worker-B tests: Tower of Life, The Slug
// Menace and A Soul's Bane, registered directly on a
// fresh runtime (quests.go wiring is the coordinator's)
// with prerequisite quest stubs and a recording dialogue
// playback.
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p153bHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	cycle   int64
	tol     *towerOfLife
	slm     *slugMenace
	sbn     *soulsBane
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	starts  []*game.StartNamedRequest
}

type p153bObjectManager struct{ h *p153bHarness }

func (m p153bObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m p153bObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	for i, existing := range m.h.objects {
		if existing == obj {
			m.h.objects = append(m.h.objects[:i], m.h.objects[i+1:]...)
			return
		}
	}
}
func (m p153bObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p153bObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p153bObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p153bObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p153bObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p153bObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range m.h.objects {
		if obj.ID() == id && obj.Location() == loc {
			return obj
		}
	}
	return nil
}
func (m p153bObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p153bObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p153bObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p153bObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p153bObjectManager) RemovePluginObjects() int             { return 0 }
func (m p153bObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func newP153bHarness(t *testing.T) *p153bHarness {
	t.Helper()
	h := &p153bHarness{rt: newRuntime(), tasks: game.NewTaskManager()}
	questsPlugin := plugins.Plugin{
		Name: "P153bQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"making_history", "wanted", "sea_slug",
				"devious_minds", "while_guthix_sleeps",
			} {
				h.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100),
				})
			}
			h.tol = registerTowerOfLife(h.rt, api)
			h.slm = registerSlugMenace(h.rt, api)
			h.sbn = registerSoulsBane(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P153bPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.hub = plugins.NewHub(
		[]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	h.hub.SetTaskManager(h.tasks)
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
	h.hub.SetObjectManager(p153bObjectManager{h: h})
	h.hub.Load()
	return h
}

// tick advances the task manager n cycles.
func (h *p153bHarness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

func (h *p153bHarness) lastStart(t *testing.T) *game.StartNamedRequest {
	t.Helper()
	if len(h.starts) == 0 {
		t.Fatal("no transcript started")
	}
	return h.starts[len(h.starts)-1]
}

func p153bVariant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice,
	p *game.Player, npcID int) string {
	choice := selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func p153bCompletePrereq(h *p153bHarness, p *game.Player, key string) {
	h.rt.questByKey(key).SetStage(p, 100)
}

func TestPhase153BTowerOfLifeStartOutfitAndMind(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("toltest")

	// Start hook refuses below 10 Construction, starts at 10.
	h.tol.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tolEffigyNPC, Hook: tolStartHook,
	})
	if got := h.tol.stage(p); got != 0 {
		t.Fatalf("stage after refused start = %d, want 0", got)
	}
	p.Skills().SetCurrentLevel(game.SkillConstruction, 10, true)
	p.Skills().SetMaxLevel(game.SkillConstruction, 10)
	h.tol.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: tolEffigyNPC, Hook: tolStartHook,
	})
	if got := h.tol.stage(p); got != tolStageStarted {
		t.Fatalf("stage after start = %d, want %d", got, tolStageStarted)
	}
	if got := p153bVariant(h.tol.selectVariant, p, tolBonafidoNPC); !strings.Contains(got, "bonafido") {
		t.Fatalf("Bonafido variant = %q", got)
	}
	if lines := h.tol.buildJournal(p, h.tol.quest, 0, nil); len(lines) == 0 {
		t.Fatal("empty journal at stage 0")
	}

	// Outfit: plant search misses, then finds; pickpocket
	// boots; beer to The Guns starts the shirt talk and
	// the receive action swaps beer for shirt.
	h.tol.quest.SetStage(p, tolStageOutfit)
	h.tol.random = func() float64 { return 0.99 }
	if !h.tol.searchPlant(&plugins.ObjectInteractionEvent{Player: p, ObjectID: tolPlantObj}) {
		t.Fatal("plant search not claimed")
	}
	h.tick(6)
	if p81Has(p, tolTrousersItem, 1) {
		t.Fatal("trousers found on a miss roll")
	}
	h.tol.random = func() float64 { return 0 }
	h.tol.searchPlant(&plugins.ObjectInteractionEvent{Player: p, ObjectID: tolPlantObj})
	h.tick(6)
	if !p81Has(p, tolTrousersItem, 1) || !h.tol.hasFlag(p, tolFlagTrousers) {
		t.Fatal("trousers not found on a hit roll")
	}
	if !h.tol.pickpocketNoFingers(&plugins.NpcInteractionEvent{Player: p, NpcID: tolNoFingersNPC}) {
		t.Fatal("pickpocket not claimed")
	}
	h.tick(2)
	if !p81Has(p, tolBootsItem, 1) {
		t.Fatal("boots not pickpocketed")
	}
	p.Inventory().Adds(tolBeerItems[0], 1)
	h.tol.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: tolGunsNPC, ItemID: tolBeerItems[0],
	})
	if got := h.lastStart(t).Variant; !strings.Contains(got, "shirt") {
		t.Fatalf("Guns variant = %q", got)
	}
	h.tol.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tolGunsNPC, StepID: "d8nl3j",
	})
	if !p81Has(p, tolShirtItem, 1) || p81Has(p, tolBeerItems[0], 1) {
		t.Fatal("shirt/beer swap failed")
	}

	// Mind: seven logic answers from 7 fix the bar at 14.
	h.tol.quest.SetStage(p, tolStageHelping)
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: 3588, StepID: tolMindStartStepID, Kind: "message"}
	h.tol.startMind(event)
	if got := h.tol.stage(p); got != tolStageMind {
		t.Fatalf("stage after mind start = %d, want %d", got, tolStageMind)
	}
	for i := 0; i < 7; i++ {
		question := tolMindQuestions[i]
		var logic string
		for answer, delta := range question.answers {
			if delta == 1 {
				logic = answer
			}
		}
		answer := h.tol.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p},
			StepID:             question.id,
		})
		if answer == nil || !*answer {
			t.Fatalf("question %d condition not true", i)
		}
		h.tol.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: logic})
	}
	if got := h.tol.mindAlign(p); got != tolMindLogic || !h.tol.mindFixed(p) {
		t.Fatalf("mind align = %d, want fixed at %d", got, tolMindLogic)
	}
}

func TestPhase153BTowerOfLifeMachineBuildPuzzleAndComplete(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("tolbuild")
	h.tol.quest.SetStage(p, tolStageEntered)

	// Build refuses without materials; with them it
	// consumes after the wait and opens the puzzle.
	h.tol.buildMachine(&game.NpcDialogueActionEvent{Player: p, StepID: "GYrrRh"}, "pressure")
	if h.tol.machineProgress(p, "pressure") != tolMachineUnfinished {
		t.Fatal("machine built without materials")
	}
	for _, material := range tolMachineMaterials["pressure"] {
		p.Inventory().Adds(material.item, material.count)
	}
	p.Inventory().Adds(tolHammerItems[0], 1)
	p.Inventory().Adds(tolSawItems[0], 1)
	h.tol.buildMachine(&game.NpcDialogueActionEvent{Player: p, StepID: "GYrrRh"}, "pressure")
	h.tick(tolBuildTicks + 1)
	if got := h.tol.machineProgress(p, "pressure"); got != tolMachineBuilt {
		t.Fatalf("pressure progress = %d, want built", got)
	}
	for _, material := range tolMachineMaterials["pressure"] {
		if p81Has(p, material.item, 1) {
			t.Fatalf("material %d not consumed", material.item)
		}
	}
	if h.tol.openPuzzle[p] != "pressure" {
		t.Fatal("pressure puzzle not open after build")
	}

	// One wheel press from solved finishes the machine.
	state := h.tol.pressureState(p, true)
	state.levels = [4]int{5, 5, 5, 4}
	state.plugged = [4]bool{true, true, true, true}
	state.levers = [2]int{0, 1}
	h.tol.savePressure(p, state)
	if !h.tol.handlePuzzleButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: tolUID(tolPressureGroup, 135), // ball 4 up
	}) {
		t.Fatal("puzzle button not claimed")
	}
	h.tick(tolPressureTicks + 1)
	if got := h.tol.machineProgress(p, "pressure"); got != tolMachineWorking {
		t.Fatalf("pressure progress = %d, want working", got)
	}

	// Completion at stage 17 grants the XP.
	h.tol.quest.SetStage(p, tolStageScared)
	before := p.Skills().Experience(game.SkillConstruction)
	h.tol.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 3588, StepID: "mwkqoc",
	})
	if !h.tol.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 1000 {
		t.Fatalf("construction XP = %d, want 1000", got)
	}
}

func TestPhase153BSlugMenaceRequirementsTracksAndReport(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("slmtest")

	if h.slm.canStart(p) {
		t.Fatal("can start without prereqs, levels or orb")
	}
	if got := p153bVariant(h.slm.selectVariant, p, 4687); got != "" {
		t.Fatalf("Tiffy variant without prereqs = %q, want none", got)
	}
	p153bCompletePrereq(h, p, "wanted")
	p153bCompletePrereq(h, p, "sea_slug")
	for _, skill := range []int{game.SkillCrafting, game.SkillRunecrafting, game.SkillSlayer, game.SkillThieving} {
		p.Skills().SetCurrentLevel(skill, 30, true)
		p.Skills().SetMaxLevel(skill, 30)
	}
	if got := p153bVariant(h.slm.selectVariant, p, 4687); !strings.Contains(got, "losing-the-commorb") {
		t.Fatalf("Tiffy lost-orb variant = %q", got)
	}
	p.Inventory().Adds(slmCommOrbItem, 1)
	if !h.slm.canStart(p) {
		t.Fatal("cannot start with prereqs, levels and orb")
	}
	// Start line swaps CommOrb for v2 and sets stage 1.
	h.slm.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 4687, Text: "Now, is there anything else I can do for you?",
	})
	// Before runs when the line shows; invoke via a fresh
	// event to capture it.
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4687, Text: "Now, is there anything else I can do for you?",
	}
	h.slm.handleLine(event)
	if event.Before != nil {
		event.Before()
	}
	if got := h.slm.stage(p); got != slmStageStarted {
		t.Fatalf("stage after start = %d, want %d", got, slmStageStarted)
	}
	if p81Has(p, slmCommOrbItem, 1) || !p81Has(p, slmCommOrbV2Item, 1) {
		t.Fatal("CommOrb not swapped for v2")
	}

	// Briefing line -> stage 2; three tracks; report -> 3.
	h.slm.quest.SetStage(p, slmStageBriefed)
	for _, track := range []int{slmTrackHolgart, slmTrackHobb, slmTrackMaledict} {
		h.slm.setTrack(p, track)
	}
	if !h.slm.allTracks(p) {
		t.Fatal("tracks not all set")
	}
	report := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4781, Text: "Anything else I can do for you?",
	}
	h.slm.handleLine(report)
	if report.After != nil {
		report.After()
	}
	if got := h.slm.stage(p); got != slmStageReported {
		t.Fatalf("stage after report = %d, want %d", got, slmStageReported)
	}
	if lines := h.slm.buildJournal(p, h.slm.quest, slmStageReported, nil); len(lines) == 0 {
		t.Fatal("empty journal at reported")
	}
}

func TestPhase153BSlugMenaceShapePuzzleRunesAndComplete(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("slmrunes")
	p153bCompletePrereq(h, p, "wanted")
	p153bCompletePrereq(h, p, "sea_slug")
	h.slm.quest.SetStage(p, slmStageGlue)
	h.slm.setFlag(p, slmFlagFixedPage)
	p.Inventory().Adds(slmCommOrbV2Item, 1)
	p.Skills().SetCurrentLevel(game.SkillRunecrafting, 99, true)
	p.Skills().SetMaxLevel(game.SkillRunecrafting, 99)

	// Shaping with a winning roll swaps essence for blank.
	h.slm.random = func() float64 { return 0 }
	p.Inventory().Adds(1755, 1) // chisel
	p.Inventory().Adds(slmPureEssenceItem, 1)
	h.slm.shapeRune(p, slmRunes[0])
	if !p81Has(p, slmRunes[0].blank, 1) || p81Has(p, slmPureEssenceItem, 1) {
		t.Fatal("shape success did not swap essence for blank")
	}
	// Empowering on the altar finishes the rune a tick on.
	h.slm.empowerRune(p, slmRunes[0])
	h.tick(2)
	if !p81Has(p, slmRunes[0].finished, 1) {
		t.Fatal("empower did not finish the rune")
	}
	// Placing it sets the used bit.
	h.slm.runeOnDoor(p, slmRunes[0])
	if h.slm.usedRunes(p)&slmRunes[0].bit == 0 || p81Has(p, slmRunes[0].finished, 1) {
		t.Fatal("rune not placed in the door")
	}
	// The fifth rune sets the queen-door flag.
	for _, rune := range slmRunes[1:] {
		p.Inventory().Adds(rune.finished, 1)
		h.slm.runeOnDoor(p, rune)
	}
	if !h.slm.hasFlag(p, slmFlagQueenDoor) {
		t.Fatal("queen door flag not set after five runes")
	}
	delete(h.slm.plays, p)

	// Page puzzle: solve from a near-solved state.
	q, _ := newTestPlayer("slmpuzzle")
	h.slm.quest.SetStage(q, slmStageGlue)
	for _, id := range slmFragmentItems {
		q.Inventory().Adds(id, 1)
	}
	q.Inventory().Adds(slmGlueItem, 1)
	h.slm.openPuzzle(q)
	state := h.slm.puzzleOpen[q]
	if state == nil {
		t.Fatal("puzzle not open")
	}
	state.pieces = [3]slmPiece{{20, 36, 1, 1}, {20, 35, 1, 1}, {20, 38, 1, 1}}
	// Move piece 1 down 5; both neighbours stay within 5.
	h.slm.puzzleButton(&plugins.InterfaceActionClickEvent{
		Player: q, ButtonID: (slmPuzzleControls << 16) | 7,
	})
	if !h.slm.hasFlag(q, slmFlagFixedPage) || !p81Has(q, slmPage3Item, 1) {
		t.Fatal("page not mended on solve")
	}
	if slmHasFragments(q) || p81Has(q, slmGlueItem, 1) {
		t.Fatal("fragments/glue not consumed on mend")
	}

	// Completion at stage 12 via Tiffy's action.
	h.slm.quest.SetStage(p, slmStagePrinceDead)
	before := p.Skills().Experience(game.SkillCrafting)
	h.slm.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4687, StepID: "YMQ0V4",
	})
	if !h.slm.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillCrafting) - before; got != 3500 {
		t.Fatalf("crafting XP = %d, want 3500", got)
	}
}

func TestPhase153BSoulsBaneStartRageAndRooms(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("sbntest")

	h.sbn.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: sbnLaunaNPC, Hook: sbnStartHook,
	})
	if got := h.sbn.stage(p); got != sbnStageStarted {
		t.Fatalf("stage after start = %d, want %d", got, sbnStageStarted)
	}
	// Descent needs the rope; with it, stage 2 + rage room.
	h.sbn.descendRift(p)
	if got := h.sbn.stage(p); got != sbnStageStarted {
		t.Fatal("descended without a rope")
	}
	p.Inventory().Adds(sbnRopeItem, 1)
	h.sbn.descendRift(p)
	if got := h.sbn.stage(p); got != sbnStageRage {
		t.Fatalf("stage after descent = %d, want %d", got, sbnStageRage)
	}
	if p81Has(p, sbnRopeItem, 1) {
		t.Fatal("rope not consumed")
	}
	if !h.sbn.hasKind(p, "anger") {
		t.Fatal("anger monsters not spawned")
	}

	// Weapon rack: take the sword; unicorn takes x10,
	// bear takes 0 with it.
	h.sbn.takeWeapon(p, sbnSwordItem)
	if !p81Has(p, sbnSwordItem, 1) {
		t.Fatal("sword not taken")
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(sbnSwordItem, 1))
	var unicorn, bear *game.NPC
	for npc, meta := range h.sbn.owned[p] {
		if meta.monsterID == sbnUnicornNPC && unicorn == nil {
			unicorn = npc
		}
		if meta.monsterID == sbnBearNPC && bear == nil {
			bear = npc
		}
	}
	// Bind combatant identity as the live combat path does.
	p.GetCombat()
	unicorn.GetCombat()
	bear.GetCombat()
	damage := game.NewHitDamage(3, game.HitMaskRed)
	h.sbn.handleHitDamage(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &unicorn.Mobile, Damage: damage, Accurate: true,
	})
	if got := damage.Damage(); got != 30 {
		t.Fatalf("unicorn damage = %d, want 30", got)
	}
	damage = game.NewHitDamage(3, game.HitMaskRed)
	h.sbn.handleHitDamage(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &bear.Mobile, Damage: damage, Accurate: true,
	})
	if got := damage.Damage(); got != 0 {
		t.Fatalf("bear damage with sword = %d, want 0", got)
	}

	// Eight anger kills finish the room.
	for i := 0; i < sbnRageKillsRequired; i++ {
		h.sbn.angerKilled(p)
	}
	if got := h.sbn.stage(p); got != sbnStageRageDone {
		t.Fatalf("stage after rage = %d, want %d", got, sbnStageRageDone)
	}

	// Fear: five reapers; confusion: real kill tallies;
	// hopeless: phases then tally.
	h.sbn.quest.SetStage(p, sbnStageFear)
	for i := 0; i < sbnFearKillsRequired; i++ {
		h.sbn.reaperKilled(p)
	}
	if got := h.sbn.stage(p); got != sbnStageFearDone {
		t.Fatalf("stage after fear = %d, want %d", got, sbnStageFearDone)
	}
	h.sbn.quest.SetStage(p, sbnStageConfusion)
	h.sbn.random = func() float64 { return 0 }
	h.sbn.confusionRound(p)
	var real *game.NPC
	for npc, meta := range h.sbn.owned[p] {
		if meta.kind == "confusion" && !meta.illusion {
			real = npc
		}
	}
	if real == nil {
		t.Fatal("no real confusion beast")
	}
	h.sbn.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: real, NpcID: real.ContentID()})
	if got := p81Attr(p, sbnConfTallyAttr); got != 1 {
		t.Fatalf("confusion tally = %d, want 1", got)
	}
	h.sbn.quest.SetStage(p, sbnStageHopeless)
	h.sbn.resetHopelessRoom(p)
	var creature *game.NPC
	for npc, meta := range h.sbn.owned[p] {
		if meta.kind == "hopeless" {
			creature = npc
			break
		}
	}
	for phase := 1; phase < 3; phase++ {
		event := &plugins.NpcBeforeDeathEvent{NPC: creature}
		h.sbn.handleNpcBeforeDeath(event)
		if !event.PreventDeath {
			t.Fatalf("hopeless phase %d death not prevented", phase)
		}
	}
	event := &plugins.NpcBeforeDeathEvent{NPC: creature}
	h.sbn.handleNpcBeforeDeath(event)
	if event.PreventDeath {
		t.Fatal("hopeless phase 3 death prevented")
	}
}

func TestPhase153BSoulsBaneTolnaRescueAndComplete(t *testing.T) {
	h := newP153bHarness(t)
	p, _ := newTestPlayer("sbntolna")
	h.sbn.quest.SetStage(p, sbnStageHopeDone)

	h.sbn.startFinalEncounter(p)
	if got := h.sbn.stage(p); got != sbnStageTolna {
		t.Fatalf("stage at Tolna = %d, want %d", got, sbnStageTolna)
	}
	if !h.sbn.hasKind(p, "head") || !h.sbn.hasKind(p, "brana") {
		t.Fatal("heads/Brana not spawned")
	}
	var heads []*game.NPC
	for npc, meta := range h.sbn.owned[p] {
		if meta.kind == "head" {
			heads = append(heads, npc)
		}
	}
	for _, head := range heads {
		h.sbn.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: head, NpcID: head.ContentID()})
	}
	if got := h.sbn.stage(p); got != sbnStageBodyDead {
		t.Fatalf("stage after heads = %d, want %d", got, sbnStageBodyDead)
	}
	if !h.sbn.hasKind(p, "tolna") {
		t.Fatal("human Tolna not spawned")
	}

	h.sbn.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: sbnTolnaNPC, StepID: "yRpBoz",
	})
	if got := h.sbn.stage(p); got != sbnStageSaved {
		t.Fatalf("stage after rescue = %d, want %d", got, sbnStageSaved)
	}
	if at := p.Location(); at != sbnSurfaceTile {
		t.Fatalf("location after rescue = %v, want surface", at)
	}

	before := p.Skills().Experience(game.SkillDefence)
	h.sbn.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: sbnTolnaNPC, StepID: "xHblVY",
	})
	if !h.sbn.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Inventory().GetAmount(sbnCoinsItem); got != 500 {
		t.Fatalf("coins = %d, want 500", got)
	}
	if got := p.Skills().Experience(game.SkillDefence) - before; got != 500 {
		t.Fatalf("defence XP = %d, want 500", got)
	}
	if lines := h.sbn.buildJournal(p, h.sbn.quest, sbnStageComplete, nil); len(lines) == 0 {
		t.Fatal("empty complete journal")
	}
}
