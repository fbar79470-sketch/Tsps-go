package quests

// Phase 135 tests: the ten batch-4 quests registered
// directly with prerequisite stubs.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p135qEnv struct {
	rt   *runtime
	hub  *plugins.Hub
	keys []string
}

func newP135qEnv(t *testing.T) *p135qEnv {
	t.Helper()
	env := &p135qEnv{rt: newRuntime()}
	tasks := game.NewTaskManager()
	env.rt.tasks = tasks
	plugin := plugins.Plugin{
		Name: "Phase135Quests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"the_grand_tree", "dwarf_cannon", "fishing_contest",
				"lost_city", "nature_spirit", "priest_in_peril",
				"the_fremennik_trials", "children_of_the_sun_stub",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			registerEyesOfGlouphrie(env.rt, api)
			registerChildrenOfTheSun(env.rt, api)
			registerShadowsOfCustodia(env.rt, api)
			registerBetweenARock(env.rt, api)
			registerFairytaleI(env.rt, api)
			registerEnlightenedJourney(env.rt, api)
			registerHauntedMine(env.rt, api)
			registerOlafsQuest(env.rt, api)
			registerMountainDaughter(env.rt, api)
			registerEaglesPeak(env.rt, api)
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

func TestPhase135QuestsRegistered(t *testing.T) {
	env := newP135qEnv(t)
	for key, points := range map[string]int{
		"the_eyes_of_glouphrie": 2, "shadows_of_custodia": 2,
		"between_a_rock": 2, "fairytale_i_growing_pains": 2,
		"enlightened_journey": 1, "children_of_the_sun": 1,
		"haunted_mine": 2, "olafs_quest": 1,
		"mountain_daughter": 2, "eagles_peak": 2,
	} {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
	}
}

func TestPhase135JournalsRender(t *testing.T) {
	env := newP135qEnv(t)
	p, _ := newTestPlayer("p135journal")
	for _, key := range []string{
		"the_eyes_of_glouphrie", "shadows_of_custodia", "between_a_rock",
		"fairytale_i_growing_pains", "enlightened_journey",
		"children_of_the_sun", "haunted_mine", "olafs_quest",
		"mountain_daughter", "eagles_peak",
	} {
		quest := env.rt.questByKey(key)
		if quest.Def().BuildJournal == nil {
			t.Fatalf("%s has no journal", key)
		}
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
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
