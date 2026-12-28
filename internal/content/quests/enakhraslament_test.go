// Phase 161 worker-B tests: Enakhra's Lament, Garden of
// Tranquillity and Cold War, registered directly on a
// fresh runtime (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p161bHarness struct {
	rt      *runtime
	hub     *plugins.Hub
	enakh   *enakhrasLament
	garden  *gardenOfTranquillity
	cold    *coldWar
	spawned []*game.NPC
	starts  []*game.StartNamedRequest
}

func newP161bHarness(t *testing.T) *p161bHarness {
	t.Helper()
	h := &p161bHarness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "P161bQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{"creature_of_fenkenstrain", "the_giant_dwarf",
				"between_a_rock", "enlightened_journey"} {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			h.enakh = registerEnakhrasLament(h.rt, api)
			h.garden = registerGardenOfTranquillity(h.rt, api)
			h.cold = registerColdWar(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P161bPlayback",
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
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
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

func p161bSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}
func p161bVariant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func TestPhase161BEnakhraStatueAndTemple(t *testing.T) {
	h := newP161bHarness(t)
	p, _ := newTestPlayer("enakhtest")
	e := h.enakh

	// Start refuses without skills, accepts with them.
	e.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: enakhLazimNPC, Option: "Of course!"})
	if e.stage(p) != 0 {
		t.Fatalf("stage after refused start = %d", e.stage(p))
	}
	p161bSetLevel(p, game.SkillCrafting, 50)
	p161bSetLevel(p, game.SkillFiremaking, 45)
	p161bSetLevel(p, game.SkillPrayer, 43)
	p161bSetLevel(p, game.SkillMagic, 39)
	e.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: enakhLazimNPC, Option: "Of course!"})
	if e.stage(p) != enakhStageStarted {
		t.Fatalf("stage after start = %d", e.stage(p))
	}
	if got := p161bVariant(e.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: enakhLazimNPC})); !strings.Contains(got, "lazim") {
		t.Fatalf("Lazim variant = %q", got)
	}

	// 32kg base: hand in 10+10+10+2, chisel, place.
	p.Inventory().Adds(enakhSand10Item, 3)
	p.Inventory().Adds(enakhSand2Item, 1)
	e.handInSandstone(p, true)
	if e.stage(p) != enakhStageBaseBlock || !p81Has(p, enakhSand32Item, 1) {
		t.Fatalf("base block stage=%d held=%v", e.stage(p), p81Has(p, enakhSand32Item, 1))
	}
	p.Inventory().Adds(enakhChiselItem, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: enakhChiselItem, UsedWithItemID: enakhSand32Item})
	if e.stage(p) != enakhStageBaseMade || !p81Has(p, enakhBaseItem, 1) {
		t.Fatal("base not made")
	}
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10954, ItemID: enakhBaseItem})
	if e.stage(p) != enakhStageBasePlace {
		t.Fatal("base not placed")
	}

	// 20kg body, place, chisel statue, pick + carve head.
	p.Inventory().Adds(enakhSand10Item, 2)
	e.handInSandstone(p, false)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: enakhChiselItem, UsedWithItemID: enakhSand20Item})
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10955, ItemID: enakhBodyItem})
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10955, ItemID: enakhChiselItem})
	if e.stage(p) != enakhStageChiselled {
		t.Fatalf("stage after chisel = %d", e.stage(p))
	}
	e.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: enakhLazimNPC, Option: "The head of a camel"})
	p.Inventory().Adds(enakhGraniteItem, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: enakhChiselItem, UsedWithItemID: enakhGraniteItem})
	if e.stage(p) != enakhStageHeadMade || !p81Has(p, enakhHeadCamelItem, 1) {
		t.Fatal("camel head not made")
	}
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10955, ItemID: enakhHeadCamelItem})
	e.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: enakhLazimNPC, StepID: "ARRUvf"})
	if e.stage(p) != enakhStageInTemple || len(h.spawned) == 0 {
		t.Fatalf("temple entry stage=%d spawned=%d", e.stage(p), len(h.spawned))
	}
	e.quest.SetStage(p, enakhStageBriefed)

	// Limbs + doors.
	for _, limb := range []struct{ item, bit int }{
		{enakhLeftArmItem, enakhBitLeftArm}, {enakhRightArmItem, enakhBitRightArm},
		{enakhLeftLegItem, enakhBitLeftLeg}, {enakhRightLegItem, enakhBitRightLeg}} {
		if !e.takeLimb(p, limb.item, limb.bit) {
			t.Fatalf("take limb %d failed", limb.item)
		}
	}
	if e.stage(p) != enakhStageLimbs {
		t.Fatal("limbs stage not reached")
	}
	for obj := range enakhLimbDoorMap {
		e.handleDoorToggle(&doors.DoorToggleEvent{Player: p, ObjectID: obj})
	}
	if e.stage(p) != enakhStageDoors {
		t.Fatalf("doors stage = %d", e.stage(p))
	}
	// Sigils + inner doors.
	for obj, sigil := range enakhSigilPedestals {
		e.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: obj, Option: "take-sigil"})
		if !p81Has(p, sigil, 1) {
			t.Fatalf("sigil %d not taken", sigil)
		}
	}
	for obj := range enakhInnerDoorMap {
		e.handleDoorToggle(&doors.DoorToggleEvent{Player: p, ObjectID: obj})
	}
	if e.stage(p) != enakhStageInner {
		t.Fatalf("inner stage = %d", e.stage(p))
	}

	// Pedestal mould + cavity, element puzzles, boneguard.
	p.Inventory().Adds(enakhSoftClayItem, 1)
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10988, ItemID: enakhSoftClayItem})
	if !p81Has(p, enakhMouldItem, 1) {
		t.Fatal("mould not made")
	}
	p.Inventory().Adds(enakhGraniteItem, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: enakhChiselItem, UsedWithItemID: enakhGraniteItem})
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 10988, ItemID: enakhHeadCavityItem})
	if e.stage(p) != enakhStagePedestal || !p81Has(p, enakhMaskItem, 1) {
		t.Fatal("pedestal/mask failed")
	}
	// Braziers (shadow), Pentyn food (blood), magic hits (smoke/ice).
	for tile, brazier := range enakhBrazierTiles {
		p.Inventory().Adds(brazier.fuel, 1)
		e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 11017, ItemID: brazier.fuel,
			Location: game.Location{X: tile[0], Y: tile[1], Z: 1}})
	}
	p.Inventory().Adds(2309, 1) // bread
	e.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{Player: p, NpcID: enakhPentynNPC, ItemID: 2309})
	p.GetCombat()
	for _, npcID := range []int{enakhGrateNPC, enakhCrustNPC} {
		npc := game.NewNPC(npcID, game.Location{X: 3100, Y: 9300, Z: 1})
		npc.GetCombat()
		e.handleMagicHit(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &npc.Mobile,
			CombatType: plugins.CombatTypeMagic, Accurate: true})
	}
	if e.stage(p) != enakhStageElements {
		t.Fatalf("elements stage = %d bits=%b", e.stage(p), e.bits(p))
	}
	e.setBit(p, enakhBitBoneMet)
	bone := game.NewNPC(enakhBoneguardNPC, game.Location{X: 3104, Y: 9307, Z: 2})
	bone.GetCombat()
	e.handleMagicHit(&plugins.CombatHitDamageEvent{Attacker: &p.Mobile, Target: &bone.Mobile,
		CombatType: plugins.CombatTypeMagic, Accurate: true})
	if e.stage(p) != enakhStageBoneguard {
		t.Fatal("boneguard not freed")
	}

	// Wall + completion.
	e.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: enakhBoneguard2NPC, Option: "Okay, I'll start building."})
	for i := 0; i < 3; i++ {
		p.Inventory().Adds(enakhSand5Item, 1)
		e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 11026, ItemID: enakhSand5Item})
	}
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 11026, ItemID: enakhChiselItem})
	if e.stage(p) != enakhStageWallBuilt {
		t.Fatalf("wall stage = %d", e.stage(p))
	}
	e.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: enakhAkthanakosNPC, StepID: "qFz3o_"})
	if !e.quest.IsComplete(p) || !p81Has(p, enakhCamuletItem, 1) {
		t.Fatal("quest not complete / no camulet")
	}
	if lines := e.buildJournal(p, e.quest, enakhStageComplete, nil); len(lines) == 0 {
		t.Fatal("empty journal")
	}
	// Condition answers.
	ans := e.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: enakhLazimNPC}, StepID: "r7_kHr"})
	if ans == nil || !*ans {
		t.Fatal("base-kg condition wrong")
	}
}
