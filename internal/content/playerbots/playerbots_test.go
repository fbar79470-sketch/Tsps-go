package playerbots

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestReadConfigDefaultsAndMerge(t *testing.T) {
	cfg := ReadConfig(nil)
	if cfg.Enabled || cfg.Count != 3 || cfg.WatchTiles != 64 ||
		cfg.CallsPerBotPerMin != 4 || cfg.CallsPerMinute != 30 ||
		len(cfg.Places) != 3 || cfg.Places[0] != "lumbridge" {
		t.Fatalf("defaults = %+v", cfg)
	}
	cfg = ReadConfig(map[string]any{
		"enabled": true, "count": float64(2),
		"places": []any{"varrock"},
		"chat":   map[string]any{"radius": float64(10)},
		"limits": map[string]any{"callsPerMinute": float64(5)},
	})
	if !cfg.Enabled || cfg.Count != 2 || cfg.Places[0] != "varrock" ||
		cfg.ChatRadius != 10 || cfg.CallsPerMinute != 5 || cfg.CallsPerBotPerMin != 4 {
		t.Fatalf("merged = %+v", cfg)
	}
}

func TestBotNameDeterministic(t *testing.T) {
	cfg := DefaultConfig()
	if BotName(cfg, 0) != BotName(cfg, 0) || BotName(cfg, 0) == BotName(cfg, 1) {
		t.Fatal("realistic names not deterministic/distinct")
	}
	cfg.Names = "numbered"
	if BotName(cfg, 2) != "AiBot3" {
		t.Fatalf("numbered = %q", BotName(cfg, 2))
	}
}

func TestProvidersFailClosedWithoutEnv(t *testing.T) {
	provs := CreateProviders(DefaultConfig().Providers,
		func(string) string { return "" }, nil, time.Second)
	if len(provs) != 0 {
		t.Fatalf("providers without env = %d, want 0", len(provs))
	}
	env := map[string]string{"OLLAMA_URL": "http://localhost:11434/"}
	provs = CreateProviders(DefaultConfig().Providers,
		func(k string) string { return env[k] }, nil, time.Second)
	if len(provs) != 1 || provs[0].Name() != "ollama" {
		t.Fatalf("ollama-only providers = %+v", provs)
	}
}

func TestOllamaGenerateToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": map[string]any{
				"content": "",
				"tool_calls": []map[string]any{{"function": map[string]any{
					"name": "say", "arguments": map[string]any{"text": "hey"}}}},
			},
		})
	}))
	defer srv.Close()
	provs := CreateProviders([]ProviderEntry{{Provider: "ollama", Model: "llama3.1"}},
		func(k string) string {
			if k == "OLLAMA_URL" {
				return srv.URL
			}
			return ""
		}, srv.Client(), 5*time.Second)
	calls, _, err := provs[0].Generate(context.Background(), "sys", "hi")
	if err != nil || len(calls) != 1 || calls[0].Name != "say" || calls[0].Input["text"] != "hey" {
		t.Fatalf("calls=%+v err=%v", calls, err)
	}
}

func TestCallLimiterCaps(t *testing.T) {
	now := time.Now()
	l := &callLimiter{now: func() time.Time { return now }}
	for i := 0; i < 4; i++ {
		if !l.Allow("a", 4, 30) {
			t.Fatalf("call %d refused", i)
		}
	}
	if l.Allow("a", 4, 30) {
		t.Fatal("per-bot cap not enforced")
	}
	if !l.Allow("b", 4, 30) {
		t.Fatal("other bot refused under total cap")
	}
	now = now.Add(61 * time.Second)
	if !l.Allow("a", 4, 30) {
		t.Fatal("cap did not roll after a minute")
	}
}

func TestSpawnWanderAndSay(t *testing.T) {
	s := &state{
		limiter:    &callLimiter{now: time.Now},
		rand:       func() float64 { return 0.5 },
		now:        time.Now,
		getenv:     func(string) string { return "" },
		cfg:        DefaultConfig(),
		rosterFile: filepath.Join(t.TempDir(), "ai-bots.json"),
	}
	s.cfg.Enabled = true
	s.cfg.Count = 2
	s.cfgRead = true
	var spawned []*game.Player
	s.spawn = func(username string, loc game.Location) *game.Player {
		p := game.NewPlayer(username, loc)
		spawned = append(spawned, p)
		return p
	}
	s.players = func() []*game.Player { return spawned }
	for i := 0; i < 10; i++ {
		s.tickBrain()
	}
	if len(s.bots) != 2 {
		t.Fatalf("bots = %d, want 2 staggered spawns", len(s.bots))
	}
	b := s.bots[0]
	if !b.player.IsBot || b.place.ID != "lumbridge" {
		t.Fatalf("bot = %+v place %s", b.player.IsBot, b.place.ID)
	}
	if v := b.player.GetAttribute(AIBotAttribute); v != true {
		t.Fatalf("ai attribute = %v", v)
	}
	if b.provider != nil {
		t.Fatal("provider set without env (must fail closed)")
	}
	// Pending say applies on tick as overhead chat.
	b.pending = []ToolCall{{Name: "say", Input: map[string]any{"text": strings.Repeat("x", 100)}}}
	s.tickBrain()
	if b.lastSay == 0 {
		t.Fatal("say not applied")
	}
	// Unknown tools are ignored, not panics.
	s.applyCall(b, ToolCall{Name: "trade_accept"})
}

func TestChatHearingNamedBotNoProvider(t *testing.T) {
	s := &state{
		limiter: &callLimiter{now: time.Now},
		rand:    func() float64 { return 0 },
		now:     time.Now,
		cfg:     DefaultConfig(),
	}
	s.cfg.Enabled = true
	s.cfgRead = true
	botPlayer := game.NewPlayer("Lazy Toast", game.Location{X: 3222, Y: 3218})
	botPlayer.IsBot = true
	s.bots = []*bot{{player: botPlayer, place: places[0]}}
	speaker := game.NewPlayer("tyler", game.Location{X: 3223, Y: 3218})
	// No provider: hearing must not panic or mark busy.
	s.onChat(&plugins.SocialPacketEvent{
		Player: speaker,
		Packet: game.SocialPacket{Kind: game.SocialPacketPublicChat, Text: "hey lazy what lvl?"},
	})
	if s.bots[0].busy {
		t.Fatal("busy with no provider")
	}
	if !s.realPlayerNear(botPlayer.Location(), 64) && s.players != nil {
		t.Fatal("watch gate broken")
	}
}
