package playerbots

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

func goalTestState(t *testing.T) *state {
	t.Helper()
	return &state{
		limiter:    &callLimiter{now: time.Now},
		rand:       func() float64 { return 0.1 },
		now:        time.Now,
		getenv:     func(string) string { return "" },
		cfg:        DefaultConfig(),
		cfgRead:    true,
		rosterFile: filepath.Join(t.TempDir(), "ai-bots.json"),
		claims:     map[string]*bot{},
	}
}

func TestGoalsConfigDefaultsAndParse(t *testing.T) {
	cfg := ReadConfig(nil)
	if cfg.GoalsEnabled || cfg.GoalPlanMinutes != 20 || cfg.GoalMaxBots != 3 || cfg.GoalMaxLevel != 99 {
		t.Fatalf("goal defaults = %+v", cfg)
	}
	cfg = ReadConfig(map[string]any{"goals": map[string]any{
		"enabled": true, "planMinutes": float64(1), // below floor: ignored
		"maxBots": float64(2), "maxLevel": float64(50),
	}})
	if !cfg.GoalsEnabled || cfg.GoalPlanMinutes != 20 || cfg.GoalMaxBots != 2 || cfg.GoalMaxLevel != 50 {
		t.Fatalf("goal merge = %+v", cfg)
	}
}

func TestRoutinesAndScriptedPick(t *testing.T) {
	var snap BotSnapshot
	for i := range snap.Levels {
		snap.Levels[i] = 1
	}
	snap.Levels[game.SkillWoodcutting] = 35
	snap.Levels[game.SkillMining] = 5
	routines := Routines(snap, 99)
	if len(routines) != 4 {
		t.Fatalf("routines = %d, want 4", len(routines))
	}
	pick := pickRoutineScripted(routines)
	if pick == nil || pick.Mode != "fishing" { // level 1, stable first lowest
		t.Fatalf("scripted pick = %+v", pick)
	}
	// Maxed skill drops out; target capped.
	snap.Levels[game.SkillFishing] = 99
	for _, r := range Routines(snap, 60) {
		if r.Mode == "fishing" || r.Target > 60 {
			t.Fatalf("routine past cap = %+v", r)
		}
	}
	if got := nextMilestone(35, 99); got != 40 {
		t.Fatalf("milestone 35 = %d", got)
	}
}

func TestParseRoutineChoice(t *testing.T) {
	routines := []Routine{{Mode: "mining"}, {Mode: "fishing"}}
	if r := parseRoutineChoice("Mining", routines); r == nil || r.Mode != "mining" {
		t.Fatalf("parse = %+v", r)
	}
	if r := parseRoutineChoice("do a quest", routines); r != nil {
		t.Fatalf("invalid choice accepted: %+v", r)
	}
}

func TestProgressPersistRestore(t *testing.T) {
	s := goalTestState(t)
	p := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	b := &bot{player: p, entry: s.rosterEnsure("Dave42", 0), goal: true}
	p.Skills().SetExperience(game.SkillWoodcutting, game.ExpArray[34]) // level 35
	p.Skills().SetMaxLevel(game.SkillWoodcutting, 35)
	s.snapshotProgress(b)
	s.saveRoster()

	s2 := goalTestState(t)
	s2.rosterFile = s.rosterFile
	entry := s2.rosterGet("Dave42")
	if entry == nil || entry.Progress == nil || entry.Progress.XP["Woodcutting"] != game.ExpArray[34] {
		t.Fatalf("persisted progress = %+v", entry)
	}
	p2 := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	restoreProgress(&bot{player: p2}, entry.Progress)
	if got := p2.Skills().MaxLevel(game.SkillWoodcutting); got != 35 {
		t.Fatalf("restored wc level = %d, want 35", got)
	}
}

func TestPlanBotScriptedAssignsRealLevel(t *testing.T) {
	s := goalTestState(t)
	cfg := DefaultConfig()
	cfg.GoalsEnabled = true
	p := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	// Woodcutting already 35; everything else 1. Scripted
	// planner picks a level-1 skill, at real level (no roll).
	p.Skills().SetExperience(game.SkillWoodcutting, game.ExpArray[34])
	p.Skills().SetMaxLevel(game.SkillWoodcutting, 35)
	b := &bot{player: p, entry: s.rosterEnsure("Dave42", 0), goal: true,
		place: Place{ID: "lumbridge", X: 3222, Y: 3218}}
	s.bots = []*bot{b}
	s.planBot(b, cfg)
	prog := b.entry.Progress
	if prog == nil || prog.Plans != 1 || prog.Routine == "" || prog.Goal == "" {
		t.Fatalf("progress after plan = %+v", prog)
	}
	if prog.Routine == "woodcutting" {
		t.Fatalf("planner picked highest skill: %+v", prog)
	}
	if got := p.Skills().MaxLevel(game.SkillWoodcutting); got != 35 {
		t.Fatalf("wc level changed by assignment: %d", got)
	}
	if got := p.Skills().MaxLevel(game.SkillAgility); got != 1 {
		t.Fatalf("agility faked to %d", got)
	}
	if b.work == nil && b.train == nil {
		t.Fatal("no routine assigned")
	}
	if b.nextPlan <= s.tick {
		t.Fatal("next plan not scheduled")
	}
}

type fakeProvider struct{ text string }

func (f fakeProvider) Name() string  { return "fake" }
func (f fakeProvider) Model() string { return "fake" }
func (f fakeProvider) Generate(context.Context, string, string) ([]ToolCall, string, error) {
	return nil, f.text, nil
}

func TestPlanBotLLMChoiceValidated(t *testing.T) {
	s := goalTestState(t)
	cfg := DefaultConfig()
	cfg.GoalsEnabled = true
	p := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	b := &bot{player: p, entry: s.rosterEnsure("Dave42", 0), goal: true,
		place:    Place{ID: "lumbridge", X: 3222, Y: 3218},
		provider: fakeProvider{text: "mining"}}
	s.bots = []*bot{b}
	s.planBot(b, cfg)
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.Lock()
		done := !b.planning && b.entry.Progress != nil && b.entry.Progress.Plans == 1
		s.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("LLM plan did not land")
		}
		time.Sleep(time.Millisecond)
	}
	if b.entry.Progress.Routine != "mining" {
		t.Fatalf("LLM routine = %q, want mining", b.entry.Progress.Routine)
	}
}
