package quests

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type akdHarness struct {
	rt  *runtime
	hub *plugins.Hub
	q   *aKingdomDivided
}

var akdStubQuests = []string{
	"the_depths_of_despair", "the_queen_of_thieves", "the_ascent_of_arceuus",
	"the_forsaken_tower", "tale_of_the_righteous", "client_of_kourend",
}

func newAKDHarness(t *testing.T, withStubs bool) *akdHarness {
	t.Helper()
	h := &akdHarness{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "AKDTest",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			if withStubs {
				for _, key := range akdStubQuests {
					h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
						StartedValue: intPtr(1), CompletionValue: intPtr(100)})
				}
			}
			h.q = registerAKingdomDivided(h.rt, api)
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.GetCombat()
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(ds2ObjectManager{})
	h.hub.Load()
	return h
}

func akdLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func akdMeetRequirements(h *akdHarness, p *game.Player) {
	akdLevel(p, game.SkillAgility, 54)
	akdLevel(p, game.SkillThieving, 52)
	akdLevel(p, game.SkillWoodcutting, 52)
	akdLevel(p, game.SkillHerblore, 50)
	akdLevel(p, game.SkillMining, 42)
	akdLevel(p, game.SkillCrafting, 38)
	akdLevel(p, game.SkillMagic, 35)
	for _, key := range akdStubQuests {
		if stub := h.rt.questByKey(key); stub != nil {
			stub.SetStage(p, 100)
		}
	}
}

func TestAKingdomDividedRegistration(t *testing.T) {
	h := newAKDHarness(t, false)
	p, _ := newTestPlayer("akdreg")
	if h.q.quest == nil || h.rt.questByKey("a_kingdom_divided") != h.q.quest {
		t.Fatal("quest not registered")
	}
	if h.q.quest.def.QuestPoints != 2 {
		t.Fatalf("QP=%d want 2", h.q.quest.def.QuestPoints)
	}
	if got := h.q.quest.VarbitValue(150, p); got != 150 {
		t.Fatalf("complete varbit=%d want 150", got)
	}
	if h.q.stageOf(p) != 0 {
		t.Fatalf("initial stage=%d", h.q.stageOf(p))
	}
}

func TestAKingdomDividedStartGate(t *testing.T) {
	// No prereqs registered: start fails closed.
	h := newAKDHarness(t, false)
	p, _ := newTestPlayer("akdgate")
	akdMeetRequirements(h, p)
	h.q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: akdMartinNPC, Option: "Yes."})
	if h.q.stageOf(p) != 0 {
		t.Fatalf("started without prereqs, stage=%d", h.q.stageOf(p))
	}
	if answer, ok := h.q.conditionAnswer(p, "XbjdFE"); !ok || answer {
		t.Fatalf("requirements condition=%v,%v want false,true", answer, ok)
	}

	h = newAKDHarness(t, true)
	p, _ = newTestPlayer("akdstart")
	akdMeetRequirements(h, p)
	if !h.q.meetsRequirements(p) {
		t.Fatalf("requirements unmet: %s", h.q.missingRequirement(p))
	}
	h.q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: akdMartinNPC, Option: "Yes."})
	if h.q.stageOf(p) != akdStageStarted {
		t.Fatalf("stage=%d want %d", h.q.stageOf(p), akdStageStarted)
	}
	// Fullore takes you to the house.
	h.q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: akdFulloreNPC, Option: "Let's get going."})
	if h.q.stageOf(p) != akdStageHouse {
		t.Fatalf("stage=%d want house %d", h.q.stageOf(p), akdStageHouse)
	}
	if p.Location() != (game.Location{X: 1677, Y: 3686, Z: 0}) {
		t.Fatalf("location=%v want Hughes house", p.Location())
	}
}

func TestAKingdomDividedHughesClues(t *testing.T) {
	h := newAKDHarness(t, true)
	p, _ := newTestPlayer("akdclues")
	akdMeetRequirements(h, p)
	h.q.quest.SetStage(p, akdStageHouse)
	// Drawers (slot 7) give the receipt.
	var drawers int
	for id, clue := range akdHughesObjects {
		if clue.slot == 7 {
			drawers = id
			break
		}
	}
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: drawers,
		Location: game.Location{X: 1677, Y: 3686, Z: 0},
	}
	h.q.handleObject(event)
	if !event.Handled || !p81Has(p, akdReceiptItem, 1) {
		t.Fatalf("receipt not given, handled=%v", event.Handled)
	}
	// Second search is a no-op message, still handled.
	h.q.handleObject(event)
	if p.Inventory().GetAmount(akdReceiptItem) != 1 {
		t.Fatal("receipt duplicated")
	}
}

func TestAKingdomDividedStatuesAndNotes(t *testing.T) {
	h := newAKDHarness(t, true)
	p, _ := newTestPlayer("akdstatues")
	h.q.quest.SetStage(p, akdStageFaunPanel)
	p.SetAttribute(akdFaunOrderAttr, 1)
	// Wrong first press resets.
	h.q.pressStatue(p, akdStatueIDs[2])
	if akdCount(p, akdStatuesAttr) != 0 {
		t.Fatal("wrong press did not reset")
	}
	for _, id := range akdStatueIDs {
		h.q.pressStatue(p, id)
	}
	if akdCount(p, akdStatuesAttr) != 5 {
		t.Fatalf("statues=%d want 5", akdCount(p, akdStatuesAttr))
	}
	h.q.searchFaunPanel(p)
	if h.q.stageOf(p) != akdStageFaunNote || !p81Has(p, akdNoteItems[3], 1) {
		t.Fatalf("stage=%d note=%v", h.q.stageOf(p), p81Has(p, akdNoteItems[3], 1))
	}
	// Note reading advances.
	h.q.quest.SetStage(p, akdStageNote)
	p81Give(p, akdNoteItems[0], 1)
	h.q.readNotes(p, akdNoteItems[0])
	if h.q.stageOf(p) != akdStageNoteRead {
		t.Fatalf("stage=%d want note-read", h.q.stageOf(p))
	}
}

func TestAKingdomDividedHousesAndReward(t *testing.T) {
	h := newAKDHarness(t, true)
	p, _ := newTestPlayer("akdhouses")
	h.q.quest.SetStage(p, akdStageHouses)
	for _, house := range akdHouses {
		h.q.markRecruited(p, house)
		if !h.q.recruited(p, house) {
			t.Fatalf("%s not recruited", house)
		}
	}
	if !h.q.allRecruited(p) {
		t.Fatal("allRecruited false")
	}
	for _, house := range akdHouses {
		h.q.setHelped(p, house, akdHelpedDone)
	}
	if !h.q.allHelped(p) {
		t.Fatal("allHelped false")
	}
	// Completion action grants book + QP.
	h.q.quest.SetStage(p, akdStageCoronation)
	before := ds2Count(p, "quest.points")
	event := &game.NpcDialogueActionEvent{Player: p, StepID: "ba1Q60"}
	h.q.handleAction(event)
	if !event.Handled || !h.q.quest.IsComplete(p) {
		t.Fatal("quest did not complete")
	}
	if !p81Has(p, akdBookItem, 1) {
		t.Fatal("Book of the Dead not granted")
	}
	if got := ds2Count(p, "quest.points") - before; got != 2 {
		t.Fatalf("QP gained=%d want 2", got)
	}
	// Post-quest Fullore hands out two lamps, once.
	h.q.handleFullorePostQuest(p, akdFulloreNPC)
	if got := p.Inventory().GetAmount(akdLampItem); got != 2 {
		t.Fatalf("lamps=%d want 2", got)
	}
	h.q.handleFullorePostQuest(p, akdFulloreNPC)
	if got := p.Inventory().GetAmount(akdLampItem); got != 2 {
		t.Fatalf("lamps duplicated: %d", got)
	}
}

func TestAKingdomDividedBossProtection(t *testing.T) {
	h := newAKDHarness(t, true)
	p, _ := newTestPlayer("akdboss")
	judge := game.NewNPC(akdJudgeNPC, p.Location())
	judge.GetCombat()
	damage := game.NewHitDamage(20, game.HitMaskRed)
	h.q.handleBossProtection(&plugins.CombatHitDamageEvent{
		Target: &judge.Mobile, CombatType: plugins.CombatTypeMagic, Damage: damage,
	})
	if damage.Damage() != 0 {
		t.Fatalf("magic damage=%d want 0", damage.Damage())
	}
	melee := game.NewHitDamage(20, game.HitMaskRed)
	h.q.handleBossProtection(&plugins.CombatHitDamageEvent{
		Target: &judge.Mobile, CombatType: plugins.CombatTypeMelee, Damage: melee,
	})
	if melee.Damage() != 20 {
		t.Fatalf("melee damage=%d want 20", melee.Damage())
	}
}

func TestAKingdomDividedRespawn(t *testing.T) {
	h := newAKDHarness(t, true)
	p, _ := newTestPlayer("akdrespawn")
	p.SetAttribute(akdRespawnAttr, akdRespawnKourend)
	event := &plugins.PlayerDeathEvent{Player: p, HasItemsLost: true, ItemsLost: true}
	h.q.onPlayerDeath(event)
	if !event.Handled || p.Location() != (game.Location{X: 1634, Y: 3679, Z: 0}) {
		t.Fatalf("respawn handled=%v loc=%v", event.Handled, p.Location())
	}
	// Safe death does not claim.
	event = &plugins.PlayerDeathEvent{Player: p, HasItemsLost: true, ItemsLost: false}
	h.q.onPlayerDeath(event)
	if event.Handled {
		t.Fatal("safe death claimed")
	}
}
