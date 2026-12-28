// Phase 165 worker-A tests: While Guthix Sleeps, The Great
// Brain Robbery, Fallen from Grace, Underground Pass,
// registered directly on a fresh runtime (quests.go wiring
// is the coordinator's).
package quests

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p165Harness struct {
	rt     *runtime
	hub    *plugins.Hub
	wgs    *whileGuthixSleeps
	gbr    *greatBrainRobbery
	ffg    *fallenFromGrace
	up     *undergroundPass
	starts []*game.StartNamedRequest
}

var p165Stubs = []string{
	"defender_of_varrock", "the_path_of_glouphrie", "fight_arena",
	"dream_mentor", "hand_in_the_sand", "wanted", "temple_of_the_eye",
	"tears_of_guthix", "nature_spirit", "a_tail_of_two_cats",
	"creature_of_fenkenstrain", "cabin_fever", "biohazard", "pandemonium",
}

func newP165Harness(t *testing.T, withStubs bool) *p165Harness {
	t.Helper()
	h := &p165Harness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "P165Quests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			if withStubs {
				for _, key := range p165Stubs {
					h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
						StartedValue: intPtr(1), CompletionValue: intPtr(100)})
				}
				// Recipe for Disaster rescue answer (production
				// has no RFD yet, so GBR start fails closed there).
				api.OnCustomEvent("recipe-for-disaster:rescue-status", func(payload any) {
					if request, ok := payload.(map[string]any); ok {
						request["complete"] = true
					}
				})
			}
			h.wgs = registerWhileGuthixSleeps(h.rt, api)
			h.gbr = registerGreatBrainRobbery(h.rt, api)
			h.ffg = registerFallenFromGrace(h.rt, api)
			h.up = registerUndergroundPass(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P165Playback",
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
	h.hub.Load()
	return h
}

func p165Level(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p165CompleteStubs(h *p165Harness, p *game.Player) {
	for _, key := range p165Stubs {
		if q := h.rt.questByKey(key); q != nil {
			q.SetStage(p, 100)
		}
	}
}

func TestPhase165Registration(t *testing.T) {
	h := newP165Harness(t, false)
	p, _ := newTestPlayer("p165reg")
	for _, tc := range []struct {
		key string
		q   *Quest
		qp  int
	}{
		{"while_guthix_sleeps", h.wgs.quest, 5},
		{"great_brain_robbery", h.gbr.quest, 2},
		{"fallen_from_grace", h.ffg.quest, 2},
		{"underground_pass", h.up.quest, 5},
	} {
		if tc.q == nil || h.rt.questByKey(tc.key) != tc.q {
			t.Fatalf("%s not registered", tc.key)
		}
		if tc.q.def.QuestPoints != tc.qp {
			t.Fatalf("%s QP=%d want %d", tc.key, tc.q.def.QuestPoints, tc.qp)
		}
		if tc.q.GetStage(p) != 0 {
			t.Fatalf("%s initial stage=%d", tc.key, tc.q.GetStage(p))
		}
	}
}

func TestWhileGuthixSleepsStartGateAndStages(t *testing.T) {
	// No prereqs registered: start fails closed.
	h := newP165Harness(t, false)
	p, _ := newTestPlayer("wgsgate")
	h.wgs.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: "quest:while-guthix-sleeps:start"})
	if h.wgs.stage(p) != 0 {
		t.Fatalf("WGS started without prereqs, stage=%d", h.wgs.stage(p))
	}

	h = newP165Harness(t, true)
	p, _ = newTestPlayer("wgsok")
	p165CompleteStubs(h, p)
	for skill, level := range map[int]int{
		game.SkillThieving: 72, game.SkillMagic: 67, game.SkillAgility: 66,
		game.SkillFarming: 65, game.SkillHerblore: 65, game.SkillHunter: 62,
		game.SkillAttack: 65, game.SkillStrength: 65,
	} {
		p165Level(p, skill, level)
	}
	p.SetAttribute(questPointsAttribute, 180)
	h.wgs.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: "quest:while-guthix-sleeps:start"})
	if h.wgs.stage(p) != 10 {
		t.Fatalf("WGS stage=%d want 10", h.wgs.stage(p))
	}
	// Assassin deaths advance to 30.
	for _, id := range []int{wgsAssassin1, wgsAssassin2} {
		h.wgs.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: id})
	}
	if h.wgs.stage(p) != 30 {
		t.Fatalf("WGS stage=%d want 30", h.wgs.stage(p))
	}
	// Movario wire sequence: out of order refuses, in order opens.
	h.wgs.quest.SetStage(p, 100)
	h.wgs.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 53915})
	if wgsVal(p, wgsAttrWires) != 0 {
		t.Fatal("wire advanced out of order")
	}
	for id := 53914; id <= 53920; id++ {
		h.wgs.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: id})
	}
	if wgsVal(p, wgsAttrWires) != 7 {
		t.Fatalf("wires=%d want 7", wgsVal(p, wgsAttrWires))
	}
	// Completion rewards.
	before := p.Skills().Experience(game.SkillThieving)
	h.wgs.quest.SetStage(p, 880)
	h.wgs.quest.Complete(p, CompleteOptions{})
	if !h.wgs.quest.IsComplete(p) {
		t.Fatal("WGS not complete")
	}
	if got := p.Skills().Experience(game.SkillThieving) - before; got < 80000 {
		t.Fatalf("Thieving XP gained %v want >=80000", got)
	}
}

func TestGreatBrainRobberyGateAndRewards(t *testing.T) {
	h := newP165Harness(t, false)
	p, _ := newTestPlayer("gbrgate")
	h.gbr.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 550, Hook: gbrStartHook})
	if h.gbr.stage(p) != 0 {
		t.Fatalf("GBR started without prereqs/RFD, stage=%d", h.gbr.stage(p))
	}

	h = newP165Harness(t, true)
	p, _ = newTestPlayer("gbrok")
	p165CompleteStubs(h, p)
	p165Level(p, game.SkillCrafting, 16)
	p165Level(p, game.SkillConstruction, 30)
	p165Level(p, game.SkillPrayer, 50)
	h.gbr.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: 550, Hook: gbrStartHook})
	if h.gbr.stage(p) != 1 {
		t.Fatalf("GBR stage=%d want 1", h.gbr.stage(p))
	}
	before := p.Skills().Experience(game.SkillPrayer)
	h.gbr.quest.Complete(p, CompleteOptions{})
	if !h.gbr.quest.IsComplete(p) {
		t.Fatal("GBR not complete")
	}
	if got := p.Skills().Experience(game.SkillPrayer) - before; got < 6000 {
		t.Fatalf("Prayer XP gained %v want >=6000", got)
	}
	if !p81Has(p, 10889, 1) {
		t.Fatal("blessed lamp 10889 not granted")
	}
}

func TestUndergroundPassGateBitsAndRewards(t *testing.T) {
	h := newP165Harness(t, false)
	p, _ := newTestPlayer("upgate")
	h.up.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: upStartHook})
	if h.up.stage(p) != 0 {
		t.Fatalf("UP started without Biohazard, stage=%d", h.up.stage(p))
	}

	h = newP165Harness(t, true)
	p, _ = newTestPlayer("upok")
	p165CompleteStubs(h, p)
	p165Level(p, game.SkillRanged, 25)
	h.up.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: upStartHook})
	if h.up.stage(p) != 1 {
		t.Fatalf("UP stage=%d want 1", h.up.stage(p))
	}
	before := p.Skills().Experience(game.SkillAgility)
	h.up.quest.Complete(p, CompleteOptions{})
	if !h.up.quest.IsComplete(p) {
		t.Fatal("UP not complete")
	}
	if got := p.Skills().Experience(game.SkillAgility) - before; got < 3000 {
		t.Fatalf("Agility XP gained %v want >=3000", got)
	}
}

func TestFallenFromGraceGateAndRewards(t *testing.T) {
	h := newP165Harness(t, false)
	p, session := newTestPlayer("ffggate")
	h.ffg.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: ffgCormacNPC, Hook: ffgStartHook})
	if h.ffg.stage(p) != 0 {
		t.Fatalf("FFG started without prereqs, stage=%d", h.ffg.stage(p))
	}
	_ = session

	h = newP165Harness(t, true)
	p, _ = newTestPlayer("ffgok")
	p165CompleteStubs(h, p)
	p165Level(p, game.SkillSailing, 62)
	p165Level(p, game.SkillCrafting, 60)
	p165Level(p, game.SkillRunecrafting, 47)
	p165Level(p, game.SkillMining, 53)
	h.ffg.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: ffgCormacNPC, Hook: ffgStartHook})
	if h.ffg.stage(p) != 2 {
		t.Fatalf("FFG stage=%d want 2", h.ffg.stage(p))
	}
	before := p.Skills().Experience(game.SkillSailing)
	h.ffg.quest.Complete(p, CompleteOptions{})
	if !h.ffg.quest.IsComplete(p) {
		t.Fatal("FFG not complete")
	}
	if got := p.Skills().Experience(game.SkillSailing) - before; got < 12500 {
		t.Fatalf("Sailing XP gained %v want >=12500", got)
	}
}
