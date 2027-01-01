package quests

// Song of the Elves + The Blood Moon Rises tests: both
// registered directly with prerequisite stubs
// (production registration is wired in quests.go). The shared
// environment lives here; thebloodmoonrises_test.go
// uses it.

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p170cEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	elves   *songOfTheElves
	blood   *bloodMoonRises
	spawned []*game.NPC
}

func newP170cEnv(t *testing.T) *p170cEnv {
	t.Helper()
	env := &p170cEnv{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "Phase170WorkerCQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"mournings_end_part_ii", "making_history", "druidic_ritual",
				"sins_of_the_father", "a_night_at_the_theatre",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.elves = registerSongOfTheElves(env.rt, api)
			env.blood = registerTheBloodMoonRises(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					req.Handled = true
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		env.spawned = append(env.spawned, npc)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	env.hub.Load()
	return env
}

func (env *p170cEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func p170cElvesReady(env *p170cEnv, p *game.Player) {
	for _, key := range []string{"mournings_end_part_ii", "making_history", "druidic_ritual"} {
		env.completeStub(p, key)
	}
	for _, req := range soeRequiredSkills {
		p.Skills().SetMaxLevel(req.skill, 70)
	}
}

func TestSongOfTheElvesRegistration(t *testing.T) {
	env := newP170cEnv(t)
	def := env.elves.quest.Def()
	if def.Key != "song_of_the_elves" || def.VarpID != 2305 ||
		def.VarbitID != 9016 || def.QuestPoints != 4 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 10 || *def.CompletionValue != 200 {
		t.Fatalf("started/completion = %d/%d", *def.StartedValue, *def.CompletionValue)
	}
	p, _ := newTestPlayer("elvesreg")
	if journal := def.BuildJournal(p, env.elves.quest, 0, nil); len(journal) == 0 {
		t.Fatal("empty journal at stage 0")
	}
	if got := env.elves.nativeProgress(10, p); got != 2 {
		t.Fatalf("nativeProgress(10) = %d, want 2", got)
	}
}

func TestSongOfTheElvesStartGateAndChapter(t *testing.T) {
	env := newP170cEnv(t)
	p, _ := newTestPlayer("elvesstart")
	env.elves.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: soeStartHook})
	if env.elves.stage(p) != 0 {
		t.Fatalf("started without requirements, stage %d", env.elves.stage(p))
	}
	p170cElvesReady(env, p)
	env.elves.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: soeStartHook})
	if env.elves.stage(p) != soeStageStarted || env.elves.chapter(p) != 0 {
		t.Fatalf("stage/chapter = %d/%d", env.elves.stage(p), env.elves.chapter(p))
	}
	env.elves.setChapter(p, 4)
	if env.elves.stage(p) != 50 {
		t.Fatalf("chapter 4 stage = %d, want 50", env.elves.stage(p))
	}
	env.elves.setChapter(p, 19)
	if env.elves.stage(p) != 190 || env.elves.chapter(p) != 19 {
		t.Fatalf("late chapter stage/chapter = %d/%d", env.elves.stage(p), env.elves.chapter(p))
	}
	// Chapters never go backwards.
	env.elves.setChapter(p, 3)
	if env.elves.chapter(p) != 19 {
		t.Fatalf("chapter went backwards to %d", env.elves.chapter(p))
	}
}

func TestSongOfTheElvesDisguiseAndResistance(t *testing.T) {
	env := newP170cEnv(t)
	p, _ := newTestPlayer("elvesdisguise")
	p170cElvesReady(env, p)
	env.elves.quest.SetStage(p, 20)
	// Tabard hand-over needs silk + purple dye, then pays out once.
	env.elves.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "tNiXqt"})
	if p81Flag(p, soeTabardPaidAttr) {
		t.Fatal("tabard paid without silk/dye")
	}
	p81Give(p, soeSilkItem, 1)
	p81Give(p, soePurpleDyeItem, 1)
	env.elves.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "tNiXqt"})
	env.elves.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Y45282"})
	if !p81Has(p, soeTabardItem, 1) {
		t.Fatal("no tabard after hand-over")
	}
	// Resistance: citizen support is keyed and capped.
	env.elves.setChapter(p, 4)
	env.elves.addResistanceSupport(p, 6, "npc:east:priest")
	env.elves.addResistanceSupport(p, 6, "npc:east:priest")
	if got := env.elves.resistanceSupport(p); got != 6 {
		t.Fatalf("support = %d, want 6 (deduped)", got)
	}
	env.elves.addResistanceSupport(p, 100, "fire:test")
	if got := env.elves.resistanceSupport(p); got != 80 {
		t.Fatalf("support = %d, want capped 80", got)
	}
	if !soeWearingDisguise(p) {
		// Not wearing it yet; equip and re-check.
		p.Equipment().SetItem(game.HeadSlot, game.NewItem(soeKnightHelmItem, 1))
		p.Equipment().SetItem(game.BodySlot, game.NewItem(soeKnightBodyItem, 1))
		p.Equipment().SetItem(game.LegSlot, game.NewItem(soeSteelLegsItem, 1))
		if !soeWearingDisguise(p) {
			t.Fatal("disguise not detected when worn")
		}
	}
}

func TestSongOfTheElvesCompleteRewards(t *testing.T) {
	env := newP170cEnv(t)
	p, session := newTestPlayer("elvescomplete")
	env.elves.setChapter(p, 20)
	p.SetAttribute(soeFragmentAttr, true)
	p.SetAttribute(soeWarEndDoneAttr, true)
	before := p.Skills().Experience(game.SkillAgility)
	env.elves.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "W-ainS"})
	if !env.elves.quest.IsComplete(p) {
		t.Fatal("not complete after war-end action")
	}
	if got := p.Skills().Experience(game.SkillAgility); got <= before {
		t.Fatalf("agility xp %d -> %d", before, got)
	}
	if session.varbitStat[soeStageVarbit] == 0 {
		t.Fatal("stage varbit never sent")
	}
}
