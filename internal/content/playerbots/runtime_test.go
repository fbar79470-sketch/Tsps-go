package playerbots

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestOpenAIProviderFailClosedAndGenerate(t *testing.T) {
	// No env: default list yields no openai provider.
	provs := CreateProviders(DefaultConfig().Providers,
		func(string) string { return "" }, nil, time.Second)
	if len(provs) != 0 {
		t.Fatalf("providers without env = %d, want 0", len(provs))
	}
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{
				"content": "",
				"tool_calls": []map[string]any{
					{"function": map[string]any{"name": "say", "arguments": `{"text":"hey"}`}},
					{"function": map[string]any{"name": "hang_around", "arguments": map[string]any{}}},
				},
			}}},
		})
	}))
	defer srv.Close()
	env := map[string]string{
		"BOT_LLM_BASE_URL": srv.URL + "/v1/",
		"BOT_LLM_MODEL":    "llama-3.3-70b-versatile",
		"BOT_LLM_API_KEY":  "test-key",
	}
	provs = CreateProviders(DefaultConfig().Providers,
		func(k string) string { return env[k] }, nil, 5*time.Second)
	if len(provs) != 1 || provs[0].Name() != "openai" ||
		provs[0].Model() != "llama-3.3-70b-versatile" {
		t.Fatalf("openai providers = %+v", provs)
	}
	calls, _, err := provs[0].Generate(t.Context(), "sys", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer test-key" {
		t.Fatalf("path=%s auth=%s", gotPath, gotAuth)
	}
	if len(calls) != 2 || calls[0].Name != "say" || calls[0].Input["text"] != "hey" {
		t.Fatalf("calls = %+v", calls)
	}
	// Entry model/baseUrl override env; key still env-only.
	provs = CreateProviders([]ProviderEntry{
		{Provider: "groq", Model: "m1", BaseURL: srv.URL}},
		func(k string) string { return env[k] }, nil, time.Second)
	if len(provs) != 1 || provs[0].Name() != "groq" || provs[0].Model() != "m1" {
		t.Fatalf("groq entry = %+v", provs)
	}
}

type fakeZones map[string][]game.Boundary

func (f fakeZones) ZoneBoundaries(tag string) []game.Boundary { return f[tag] }

func TestBotCommandsAndDiagnostics(t *testing.T) {
	s := testState(t)
	s.claims = map[string]*bot{}
	owner := game.NewPlayer("Owner", game.Location{X: 3222, Y: 3218})
	s.spawn = func(name string, loc game.Location) *game.Player {
		return game.NewPlayer(name, loc)
	}
	s.players = func() []*game.Player { return []*game.Player{owner} }
	ev := &game.CommandEvent{Player: owner, Parts: []string{"bot", "woodcutting"}}
	if !s.botCommand(ev) || len(s.bots) != 1 || s.botKind(s.bots[0]) != "woodcutting" {
		t.Fatalf("bot command bots=%d kind=%v", len(s.bots), s.bots)
	}
	name := s.bots[0].player.Username
	ev = &game.CommandEvent{Player: owner, Parts: []string{"bh", name, "manual"}}
	s.bhCommand(ev)
	if !s.bots[0].manual {
		t.Fatal("bh manual not set")
	}
	ev = &game.CommandEvent{Player: owner, Parts: []string{"bh", name, "fishing"}}
	s.bhCommand(ev)
	if s.bots[0].manual || s.botKind(s.bots[0]) != "fishing" {
		t.Fatalf("bh fishing kind=%s manual=%v", s.botKind(s.bots[0]), s.bots[0].manual)
	}
	ev = &game.CommandEvent{Player: owner, Parts: []string{"botname", name, "New_Name"}}
	s.botnameCommand(ev)
	if s.bots[0].player.GetDisplayName() != "New Name" {
		t.Fatalf("display = %q", s.bots[0].player.GetDisplayName())
	}
	if lines := s.diagnosticsLines(s.bots[0]); len(lines) == 0 ||
		!strings.Contains(lines[0], "mode=fishing") {
		t.Fatalf("diagnostics = %v", lines)
	}
	// botme on/status/off.
	ev = &game.CommandEvent{Player: owner, Parts: []string{"botme", "on"}}
	s.botmeCommand(ev)
	if len(s.bots) != 2 || !s.bots[1].botme {
		t.Fatalf("botme on bots=%d", len(s.bots))
	}
	ev = &game.CommandEvent{Player: owner, Parts: []string{"botme", "off"}}
	s.botmeCommand(ev)
	if len(s.bots) != 1 {
		t.Fatalf("botme off bots=%d", len(s.bots))
	}
}

func TestDeathLootSuppressionAndBloodMoney(t *testing.T) {
	s := testState(t)
	s.claims = map[string]*bot{}
	s.wild = game.NewWilderness(fakeZones{"pvp": {game.NewBoundary(3000, 3300, 3500, 3700, 0)}}, nil)
	victim := game.NewPlayer("Botty", game.Location{X: 3100, Y: 3600})
	victim.IsBot = true
	killer := game.NewPlayer("Pker", game.Location{X: 3101, Y: 3600})
	killer.SetItemDefinitions(fakeDefs{})
	b := &bot{player: victim, pvp: &pvpState{profile: pvpProfiles["veteran"]}}
	s.bots = []*bot{b}
	if !s.wilderness().IsInLocation(victim.Location()) {
		t.Skip("test tile not in wilderness strips")
	}
	// Eligible killer, drop-eligible item: default stands,
	// blood money paid once under env opt-in.
	s.getenv = func(k string) string {
		if k == "BOT_DEATH_BLOOD_MONEY" {
			return "1"
		}
		return ""
	}
	ev := &plugins.PlayerDeathItemDropEvent{Player: victim, Killer: killer, DropEligible: true}
	s.onBotDeathItemDrop(ev)
	if ev.Handled || ev.SuppressDefaultDrop {
		t.Fatal("eligible drop suppressed")
	}
	if got := killer.Inventory().GetAmount(game.BloodMoneyItemID); got != 300 {
		t.Fatalf("blood money = %d, want 300", got)
	}
	// Second item same death: no double pay; ineligible
	// (protected) item suppressed.
	ev2 := &plugins.PlayerDeathItemDropEvent{Player: victim, Killer: killer, DropEligible: false}
	s.onBotDeathItemDrop(ev2)
	if !ev2.Handled || !ev2.SuppressDefaultDrop {
		t.Fatal("ineligible item not suppressed")
	}
	if got := killer.Inventory().GetAmount(game.BloodMoneyItemID); got != 300 {
		t.Fatalf("blood money double-paid: %d", got)
	}
	// Bot killer: everything suppressed.
	delete(s.deathPlans, victim)
	botKiller := game.NewPlayer("OtherBot", game.Location{X: 3102, Y: 3600})
	botKiller.IsBot = true
	ev3 := &plugins.PlayerDeathItemDropEvent{Player: victim, Killer: botKiller, DropEligible: true}
	s.onBotDeathItemDrop(ev3)
	if !ev3.SuppressDefaultDrop {
		t.Fatal("bot-killer drop not suppressed")
	}
}

func TestStressBotsAndTickStats(t *testing.T) {
	if stressBotCount(func(string) string { return "5000" }) != 2000 {
		t.Fatal("stress cap")
	}
	if stressBotCount(func(string) string { return "junk" }) != 0 {
		t.Fatal("stress parse")
	}
	s := testState(t)
	s.claims = map[string]*bot{}
	s.stressWant = 25
	s.spawn = func(name string, loc game.Location) *game.Player {
		return game.NewPlayer(name, loc)
	}
	s.spawnStressBatch()
	if len(s.bots) != 10 {
		t.Fatalf("stress batch = %d, want 10", len(s.bots))
	}
	s.spawnStressBatch()
	s.spawnStressBatch()
	if len(s.bots) != 25 || !s.bots[0].stress {
		t.Fatalf("stress total = %d", len(s.bots))
	}
	s.tick = 100
	s.stepStress(s.bots[0]) // chat/emote timers fire, no panic
	for i := 0; i < 10; i++ {
		s.recordTickDuration(time.Duration(i) * time.Millisecond)
	}
	avg, p95, max, n := s.tickStats()
	if n != 10 || avg <= 0 || p95 < avg || max != 9*time.Millisecond {
		t.Fatalf("tick stats avg=%s p95=%s max=%s n=%d", avg, p95, max, n)
	}
}

func TestLodBudgetStepsFarBotsLess(t *testing.T) {
	s := testState(t)
	s.claims = map[string]*bot{}
	owner := game.NewPlayer("Owner", game.Location{X: 3222, Y: 3218})
	s.players = func() []*game.Player { return []*game.Player{owner} }
	far := &bot{player: game.NewPlayer("Far", game.Location{X: 2000, Y: 2000}),
		place: Place{ID: "x", Name: "x", X: 2000, Y: 2000}}
	s.bots = []*bot{far}
	for i := 0; i < 8; i++ {
		s.tickBrain()
	}
	// Far bot stepped at most every 4th tick.
	if far.lastStep == 0 || far.lastStep > 8 {
		t.Fatalf("far lastStep = %d", far.lastStep)
	}
	steps := 0
	s2 := testState(t)
	s2.players = s.players
	for i := 0; i < 200; i++ {
		b := &bot{player: game.NewPlayer("B", game.Location{X: 3222, Y: 3218}),
			place: Place{ID: "lumbridge", Name: "Lumbridge", X: 3222, Y: 3218}}
		s2.bots = append(s2.bots, b)
	}
	s2.tickBrain()
	for _, b := range s2.bots {
		if b.lastStep == s2.tick {
			steps++
		}
	}
	if steps > botStepBudget {
		t.Fatalf("steps %d > budget %d", steps, botStepBudget)
	}
}

func TestAdminStatusAndActions(t *testing.T) {
	s := shared
	s.mu.Lock()
	savedBots, savedSpawn, savedPlayers := s.bots, s.spawn, s.players
	savedCfg, savedCfgRead, savedSpawned := s.cfg, s.cfgRead, s.spawned
	s.bots, s.spawned = nil, 0
	s.cfg, s.cfgRead = DefaultConfig(), true
	s.claims = map[string]*bot{}
	s.spawn = func(name string, loc game.Location) *game.Player {
		return game.NewPlayer(name, loc)
	}
	s.players = func() []*game.Player { return nil }
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.bots, s.spawn, s.players = savedBots, savedSpawn, savedPlayers
		s.cfg, s.cfgRead, s.spawned = savedCfg, savedCfgRead, savedSpawned
		s.mu.Unlock()
	}()
	status, err := AdminAction(map[string]any{"action": "spawn", "behaviour": "mining"})
	if err != nil {
		t.Fatal(err)
	}
	bots, _ := status["bots"].([]map[string]any)
	if len(bots) != 1 || bots[0]["kind"] != "mining" {
		t.Fatalf("status bots = %v", status["bots"])
	}
	name, _ := bots[0]["name"].(string)
	status, err = AdminAction(map[string]any{"action": "ai", "enabled": true, "count": float64(2)})
	if err != nil || status["aiEnabled"] != true || status["aiCount"] != 2 {
		t.Fatalf("ai action = %v %v", status, err)
	}
	status, err = AdminAction(map[string]any{"action": "despawn", "name": name})
	if err != nil {
		t.Fatal(err)
	}
	if bots, _ := status["bots"].([]map[string]any); len(bots) != 0 {
		t.Fatalf("after despawn bots = %v", bots)
	}
	if _, err := AdminAction(map[string]any{"action": "bogus"}); err == nil {
		t.Fatal("bogus action accepted")
	}
}
