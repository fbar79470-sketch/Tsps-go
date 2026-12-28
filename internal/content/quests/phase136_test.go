package quests

// Phase 136 tests: the ten batch-5 quests registered
// directly with prerequisite stubs.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p136qEnv struct {
	rt  *runtime
	hub *plugins.Hub
}

func newP136qEnv(t *testing.T) *p136qEnv {
	t.Helper()
	env := &p136qEnv{rt: newRuntime()}
	tasks := game.NewTaskManager()
	env.rt.tasks = tasks
	plugin := plugins.Plugin{
		Name: "Phase136Quests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"children_of_the_sun", "eagles_peak",
				"eadgars_ruse", "fairytale_i_growing_pains",
				"priest_in_peril", "rune_mysteries",
				"the_restless_ghost",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			registerANightAtTheTheatre(env.rt, api)
			registerAtFirstLight(env.rt, api)
			registerRibbitingTale(env.rt, api)
			registerMeatAndGreet(env.rt, api)
			registerTaiBwoWannaiTrio(env.rt, api)
			registerMyArmsBigAdventure(env.rt, api)
			registerFairytaleII(env.rt, api)
			registerRumDeal(env.rt, api)
			registerGhostsAhoy(env.rt, api)
			registerWhatLiesBelow(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					req.Handled = true
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(tasks)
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

var p136Quests = map[string]int{
	"a_night_at_the_theatre": 2, "at_first_light": 1,
	"the_ribbiting_tale_of_a_lily_pad_labour_dispute": 1,
	"meat_and_greet": 1, "tai_bwo_wannai_trio": 2,
	"my_arms_big_adventure": 1, "fairytale_ii_cure_a_queen": 2,
	"rum_deal": 2, "ghosts_ahoy": 2, "what_lies_below": 1,
}

func TestPhase136QuestsRegistered(t *testing.T) {
	env := newP136qEnv(t)
	for key, points := range p136Quests {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
	}
}

func TestPhase136JournalsRender(t *testing.T) {
	env := newP136qEnv(t)
	p, _ := newTestPlayer("p136journal")
	for key := range p136Quests {
		quest := env.rt.questByKey(key)
		if quest.Def().BuildJournal == nil {
			t.Fatalf("%s has no journal", key)
		}
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
			t.Fatalf("%s stage 0 journal empty", key)
		}
		// A Night at the Theatre's upstream journal has no
		// QUEST COMPLETE banner; kept faithful.
		if key == "a_night_at_the_theatre" {
			continue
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
