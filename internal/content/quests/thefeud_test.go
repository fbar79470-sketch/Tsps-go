package quests

// Phase 161 worker C tests: Watchtower, Pandemonium and
// The Feud registered directly (coordinator wires them
// into quests.go), with a Beneath Cursed Sands stub for
// The Feud's prose condition.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p161cEnv struct {
	rt       *runtime
	hub      *plugins.Hub
	tasks    *game.TaskManager
	feud     *theFeud
	pan      *pandemonium
	wt       *watchtower
	requests []*game.StartNamedRequest
	events   []string
}

func newP161cEnv(t *testing.T) *p161cEnv {
	t.Helper()
	env := &p161cEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	env.rt.npcName = func(id int, p *game.Player) string { return "" }
	plugin := plugins.Plugin{
		Name: "Phase161WorkerCQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = func(name string, payload any) {
				env.events = append(env.events, name)
				api.EmitCustomEvent(name, payload)
			}
			env.rt.registerWidgets(api)
			env.rt.registerQuest(api, QuestDef{
				Key: "beneath_cursed_sands", Name: "Beneath Cursed Sands",
				StartedValue: intPtr(1), CompletionValue: intPtr(10),
			})
			env.feud = registerTheFeud(env.rt, api)
			env.pan = registerPandemonium(env.rt, api)
			env.wt = registerWatchtower(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					req.Handled = true
					env.requests = append(env.requests, req)
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(env.tasks)
	env.hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	env.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	env.hub.SetItemOnGroundManager(game.NewGroundItemManager(game.GroundItemManagerConfig{}))
	env.hub.Load()
	return env
}

func (env *p161cEnv) lastRequest() *game.StartNamedRequest {
	if len(env.requests) == 0 {
		return nil
	}
	return env.requests[len(env.requests)-1]
}

func TestPhase161CRegistered(t *testing.T) {
	env := newP161cEnv(t)
	cases := []struct {
		key    string
		points int
	}{
		{"the_feud", 1}, {"pandemonium", 1}, {"watchtower", 4},
	}
	for _, tc := range cases {
		quest := env.rt.questByKey(tc.key)
		if quest == nil {
			t.Fatalf("quest %s not registered", tc.key)
		}
		if quest.Def().QuestPoints != tc.points {
			t.Fatalf("%s quest points = %d, want %d",
				tc.key, quest.Def().QuestPoints, tc.points)
		}
	}
	if def := env.feud.quest.Def(); !def.HasVarp || def.VarpID != 435 ||
		!def.HasVarbit || def.VarbitID != 334 ||
		def.startedValue() != 1 || def.completionValue() != 28 {
		t.Fatalf("the feud def = %+v", def)
	}
	if def := env.pan.quest.Def(); !def.HasVarp || def.VarpID != 4959 ||
		!def.HasVarbit || def.VarbitID != 18314 ||
		def.startedValue() != 2 || def.completionValue() != 50 {
		t.Fatalf("pandemonium def = %+v", def)
	}
	if def := env.wt.quest.Def(); !def.HasVarp || def.VarpID != 212 ||
		def.startedValue() != 1 || def.completionValue() != 13 {
		t.Fatalf("watchtower def = %+v", def)
	}
}

func TestPhase161CJournals(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("p161cjournal")
	for _, key := range []string{"the_feud", "pandemonium", "watchtower"} {
		quest := env.rt.questByKey(key)
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 &&
			key != "watchtower" {
			t.Fatalf("%s stage 0 journal empty", key)
		}
		done := quest.Def().completionValue()
		found := false
		for _, line := range quest.Def().BuildJournal(p, quest, done, nil) {
			if strings.Contains(line, "QUEST COMPLETE") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s complete journal lacks banner", key)
		}
	}
}

func TestTheFeudStartGateAndVariants(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("feudstart")
	f := env.feud

	if got := f.selectAliMorrisane(p); got != "getting-started" {
		t.Fatalf("stage 0 variant = %q", got)
	}
	// 30 Thieving gates the start hook.
	f.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: feudAliMorrisaneNPC, Hook: feudStartHook,
	})
	if f.stage(p) != 0 {
		t.Fatalf("stage after gated start = %d", f.stage(p))
	}
	p.Skills().SetCurrentLevel(game.SkillThieving, 30, true)
	p.Skills().SetMaxLevel(game.SkillThieving, 30)
	f.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: feudAliMorrisaneNPC, Hook: feudStartHook,
	})
	if f.stage(p) != feudStageStarted {
		t.Fatalf("stage after start = %d", f.stage(p))
	}
	// Drunken Ali's variant follows the beer count.
	if got := f.selectDrunkenAli(p); !strings.Contains(got, "initial") {
		t.Fatalf("drunken ali 0 beers = %q", got)
	}
	p.SetAttribute(feudBeersAttr, 2)
	if got := f.selectDrunkenAli(p); !strings.Contains(got, "second-beer") {
		t.Fatalf("drunken ali 2 beers = %q", got)
	}
	// Client var mapping: saved stage 8 shows feud_var 9.
	if feudVarByStage[feudStagePocketTwo] != 9 {
		t.Fatalf("feud var mapping wrong")
	}
}

func TestTheFeudChoiceAndReward(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("feudchoice")
	f := env.feud

	f.quest.SetStage(p, feudStageJoined)
	f.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: feudOperatorNPC,
		Option: "Yes, of course, those bandits should be taught a lesson.",
	})
	if f.stage(p) != feudStagePocketOne {
		t.Fatalf("stage after operator choice = %d", f.stage(p))
	}
	// Urchin payment takes 10 coins and sets the flag.
	f.quest.SetStage(p, feudStageDistracted)
	p81Give(p, feudCoinsItem, 10)
	f.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: feudUrchinNPC, Option: "Here you go, thanks.",
	})
	if !f.hasFlag(p, feudFlagUrchinPaid) || p81Has(p, feudCoinsItem, 1) {
		t.Fatalf("urchin payment not recorded")
	}
	// Reward: 499 coins here (runtime adds the 500th) and
	// the desert disguise when not already held.
	f.grantReward(p, f.quest, CompleteOptions{})
	if got := p.Inventory().GetAmount(feudCoinsItem); got != 499 {
		t.Fatalf("reward coins = %d, want 499", got)
	}
	if !p81Has(p, feudDisguiseItem, 1) {
		t.Fatalf("reward disguise missing")
	}
}
