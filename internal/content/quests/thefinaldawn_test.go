package quests

// Phase 169 worker B tests: The Final Dawn and Shadow of
// the Storm registered directly with prerequisite stubs
// (registration is wired by the coordinator). The shared
// environment lives here; shadowofthestorm_test.go uses it.

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p169bEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	dawn    *theFinalDawn
	shadow  *shadowOfTheStorm
	starts  []*game.StartNamedRequest
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	cycle   int64
}

// p169bSession adds SendObject/SendObjectRemoval to the fake
// session so both sender surfaces resolve.
type p169bSession struct {
	*fakeSession
	objectsSent [][6]int
	removals    [][6]int
}

func (s *p169bSession) SendObject(id, x, y, z, typ, face int) {
	s.objectsSent = append(s.objectsSent, [6]int{id, x, y, z, typ, face})
}

func (s *p169bSession) SendObjectRemoval(id, x, y, z, typ, face int) {
	s.removals = append(s.removals, [6]int{id, x, y, z, typ, face})
}

type p169bObjectManager struct{ env *p169bEnv }

func (m p169bObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.env.objects = append(m.env.objects, obj)
}
func (m p169bObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (m p169bObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p169bObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject {
	return nil
}
func (m p169bObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return nil
}
func (m p169bObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p169bObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p169bObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p169bObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p169bObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p169bObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p169bObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p169bObjectManager) RemovePluginObjects() int             { return 0 }
func (m p169bObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func newP169bEnv(t *testing.T) *p169bEnv {
	t.Helper()
	env := &p169bEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	records := map[string]*definition.TranscriptRecord{
		sotsPage: {
			Name: sotsPage, HasVariants: true,
			Variants: map[string][]definition.DialogueStep{
				sotsFirstRitualVar: {
					{Type: "condition", ID: "q1RJ9d", Steps: []definition.DialogueStep{
						{Type: "unavailable"},
					}},
					{Type: "condition", ID: "U6mX5q", Steps: []definition.DialogueStep{
						{Type: "line", HasNPC: true, NPCText: "Wrong!"},
					}},
				},
				sotsSecondRitualVar: {
					{Type: "condition", ID: "P8GKUN", Steps: []definition.DialogueStep{
						{Type: "line", HasNPC: true, NPCText: "He comes!"},
					}},
					{Type: "condition", ID: "bAuvv8", Steps: []definition.DialogueStep{
						{Type: "line", HasNPC: true, NPCText: "Backwards!"},
					}},
				},
			},
		},
	}
	env.rt.transcripts = func(page string) *definition.TranscriptRecord {
		return records[page]
	}
	plugin := plugins.Plugin{
		Name: "Phase169WorkerBQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"the_heart_of_darkness", "perilous_moons",
				"twilights_promise", "children_of_the_sun",
				"a_kingdom_divided", "the_golem", "demon_slayer",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.dawn = registerTheFinalDawn(env.rt, api)
			env.shadow = registerShadowOfTheStorm(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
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
		npc.SetOwner(owner)
		env.spawned = append(env.spawned, npc)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		env.removed = append(env.removed, npc)
		return true
	})
	env.hub.SetItemOnGroundManager(game.NewGroundItemManager(game.GroundItemManagerConfig{}))
	env.hub.SetObjectManager(p169bObjectManager{env: env})
	env.hub.Load()
	return env
}

func (env *p169bEnv) processTicks(cycles int) {
	for i := 0; i < cycles; i++ {
		env.cycle++
		env.tasks.Process(env.cycle)
	}
}

func (env *p169bEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func p169bPlayer(name string) (*game.Player, *p169bSession) {
	p, fake := newTestPlayer(name)
	session := &p169bSession{fakeSession: fake}
	p.Session = session
	return p, session
}

func TestFinalDawnRegistration(t *testing.T) {
	env := newP169bEnv(t)
	def := env.dawn.quest.Def()
	if def.Key != "the_final_dawn" || def.VarpID != 4737 ||
		def.VarbitID != 16663 || def.QuestPoints != 3 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 1 || *def.CompletionValue != 68 {
		t.Fatalf("started/completion = %d/%d",
			*def.StartedValue, *def.CompletionValue)
	}
	if len(def.XPRewards) != 3 {
		t.Fatalf("xp rewards = %v", def.XPRewards)
	}
	p, _ := p169bPlayer("dawnreg")
	journal := def.BuildJournal(p, env.dawn.quest, 0, nil)
	if len(journal) == 0 {
		t.Fatal("empty journal at stage 0")
	}
}

func TestFinalDawnStageAndComplete(t *testing.T) {
	env := newP169bEnv(t)
	p, session := p169bPlayer("dawnstage")
	if env.dawn.stage(p) != 0 {
		t.Fatalf("stage = %d", env.dawn.stage(p))
	}
	env.dawn.quest.SetStage(p, 1)
	if !env.dawn.quest.IsStarted(p) {
		t.Fatal("not started at stage 1")
	}
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	env.dawn.quest.Complete(p, CompleteOptions{})
	if !env.dawn.quest.IsComplete(p) {
		t.Fatal("not complete")
	}
	if got := p.Skills().Experience(game.SkillThieving); got <= thievingBefore {
		t.Fatalf("thieving xp %d -> %d", thievingBefore, got)
	}
	if session.varbitStat[tfdStageVarbit] != tfdStageComplete {
		t.Fatalf("stage varbit = %d", session.varbitStat[tfdStageVarbit])
	}
}
