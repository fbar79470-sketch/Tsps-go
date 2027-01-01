// Package playerbots is the Go port of plugins/bots/
// PlayerBots.plugin.js + ai/Config.PlayerBots.js, slice 1
// (Phase 125, PHASE125_PLAN.md census of all 111 files /
// 24,509 lines): the bot runtime and AI skeleton. Sessionless
// IsBot players (PestControl precedent) spawn staggered at
// configured places, wander on a brain tick task, hear public
// chat, and — only when a provider is configured through the
// environment (ANTHROPIC_API_KEY / OLLAMA_URL, never world
// config, never code) — ask a language model what to say.
// No provider means fail-closed: bots wander and never call.
//
// Defaults transcribed from ai/Config.PlayerBots.js: enabled
// false, count 3, places lumbridge/draynor_village/varrock,
// chat radius 15, reply chances 0.35/0.6, cooldown 6s, caps
// 4 calls/bot/min + 30/min, watchTiles 64 (no self-initiated
// calls without a real player that near). Places transcribed
// from data/ai-places.json; names a subset of
// data/ai-bot-names.json.
//
// Slice 2 added scripted activities/sites; slice 3
// (aidepth.go) persona/notes roster, follow, trade/gifts,
// PMs, check-ins, logoutWhenEmpty; slice 4 (combat.go,
// pvp.go, combatdata.go) combat training, gear/loadouts,
// PvP policies/controller, wilderness hotspots/regional
// pool (opt-in). Slice 5 (runtime.go): commands,
// diagnostics, death loot, LOD/budget, stress bots, plus
// the OpenAI-compatible provider (free tiers via env).
// Phase 178 (goals.go): opt-in goal bots with persistent
// per-skill XP, routine library, LLM/scripted planner.
// Named gaps: full bot player-save persistence (inventory/
// bank/quests), chatbox broadcast (overhead ForceChat only).
package playerbots

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AIBotAttribute marks AI bots so other bot features leave
// them alone (ai/Config.PlayerBots.js AI_BOT_ATTRIBUTE).
const AIBotAttribute = "ai-bots:ai"

// Config is the effective "PlayerBots:ai" settings.
type Config struct {
	Enabled                bool
	Count                  int
	Places                 []string
	Names                  string // "realistic" or "numbered"
	Disclose               bool
	ChatRadius             int
	ReplyChance            float64
	QuestionChance         float64
	CooldownSeconds        int
	CallsPerBotPerMin      int
	CallsPerMinute         int
	TimeoutSeconds         int
	WatchTiles             int
	CheckInMinMinutes      int
	CheckInMaxMinutes      int
	LogoutWhenEmptyMinutes int
	GiftPerTrade           int
	GiftPerPlayerPerDay    int
	Providers              []ProviderEntry
	// Phase 178 goals/planner (off by default).
	GoalsEnabled    bool
	GoalPlanMinutes int // planner interval, floor 5
	GoalMaxBots     int // cap on goal-driven bots
	GoalMaxLevel    int // routine target cap
}

// ProviderEntry is one configured model backend.
type ProviderEntry struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	// BaseURL is the OpenAI-compatible endpoint root
	// (openai provider only; env BOT_LLM_BASE_URL wins
	// when the entry leaves it empty). Never a key.
	BaseURL string `json:"baseUrl"`
}

// DefaultConfig mirrors ai/Config.PlayerBots.js DEFAULTS.
func DefaultConfig() Config {
	return Config{
		Enabled:             false,
		Count:               3,
		Places:              []string{"lumbridge", "draynor_village", "varrock"},
		Names:               "realistic",
		ChatRadius:          15,
		ReplyChance:         0.35,
		QuestionChance:      0.6,
		CooldownSeconds:     6,
		CallsPerBotPerMin:   4,
		CallsPerMinute:      30,
		TimeoutSeconds:      45,
		WatchTiles:          64,
		CheckInMinMinutes:   8,
		CheckInMaxMinutes:   15,
		GiftPerTrade:        10000,
		GiftPerPlayerPerDay: 25000,
		GoalPlanMinutes:     20,
		GoalMaxBots:         3,
		GoalMaxLevel:        99,
		Providers: []ProviderEntry{
			{Provider: "anthropic", Model: "claude-haiku-4-5"},
			{Provider: "ollama", Model: "llama3.1"},
			{Provider: "openai"},
		},
	}
}

// ReadConfig merges a raw pluginConfig value over defaults,
// one section deep (readAiBotConfig).
func ReadConfig(raw any) Config {
	cfg := DefaultConfig()
	m, ok := raw.(map[string]any)
	if !ok {
		return cfg
	}
	if v, ok := m["enabled"].(bool); ok {
		cfg.Enabled = v
	}
	if v, ok := num(m["count"]); ok && v >= 0 {
		cfg.Count = int(v)
	}
	if v, ok := m["places"].([]any); ok && len(v) > 0 {
		cfg.Places = cfg.Places[:0]
		for _, p := range v {
			if s, ok := p.(string); ok {
				cfg.Places = append(cfg.Places, s)
			}
		}
		if len(cfg.Places) == 0 {
			cfg.Places = DefaultConfig().Places
		}
	}
	if v, ok := m["names"].(string); ok {
		cfg.Names = v
	}
	if v, ok := m["disclose"].(bool); ok {
		cfg.Disclose = v
	}
	if v, ok := num(m["watchTiles"]); ok && v >= 0 {
		cfg.WatchTiles = int(v)
	}
	if v, ok := m["checkInMinutes"].([]any); ok && len(v) == 2 {
		if lo, ok := num(v[0]); ok {
			cfg.CheckInMinMinutes = int(lo)
		}
		if hi, ok := num(v[1]); ok {
			cfg.CheckInMaxMinutes = int(hi)
		}
	}
	if v, ok := num(m["logoutWhenEmptyMinutes"]); ok && v >= 0 {
		cfg.LogoutWhenEmptyMinutes = int(v)
	}
	if gifts, ok := m["gifts"].(map[string]any); ok {
		if v, ok := num(gifts["perTrade"]); ok && v >= 0 {
			cfg.GiftPerTrade = int(v)
		}
		if v, ok := num(gifts["perPlayerPerDay"]); ok && v >= 0 {
			cfg.GiftPerPlayerPerDay = int(v)
		}
	}
	if chat, ok := m["chat"].(map[string]any); ok {
		if v, ok := num(chat["radius"]); ok {
			cfg.ChatRadius = int(v)
		}
		if v, ok := num(chat["replyChance"]); ok {
			cfg.ReplyChance = v
		}
		if v, ok := num(chat["questionReplyChance"]); ok {
			cfg.QuestionChance = v
		}
		if v, ok := num(chat["cooldownSeconds"]); ok {
			cfg.CooldownSeconds = int(v)
		}
	}
	if limits, ok := m["limits"].(map[string]any); ok {
		if v, ok := num(limits["callsPerBotPerMinute"]); ok {
			cfg.CallsPerBotPerMin = int(v)
		}
		if v, ok := num(limits["callsPerMinute"]); ok {
			cfg.CallsPerMinute = int(v)
		}
		if v, ok := num(limits["timeoutSeconds"]); ok {
			cfg.TimeoutSeconds = int(v)
		}
	}
	if goals, ok := m["goals"].(map[string]any); ok {
		if v, ok := goals["enabled"].(bool); ok {
			cfg.GoalsEnabled = v
		}
		if v, ok := num(goals["planMinutes"]); ok && v >= 5 {
			cfg.GoalPlanMinutes = int(v)
		}
		if v, ok := num(goals["maxBots"]); ok && v >= 0 {
			cfg.GoalMaxBots = int(v)
		}
		if v, ok := num(goals["maxLevel"]); ok && v >= 2 && v <= 99 {
			cfg.GoalMaxLevel = int(v)
		}
	}
	if provs, ok := m["providers"].([]any); ok {
		cfg.Providers = nil
		for _, p := range provs {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			e := ProviderEntry{}
			e.Provider, _ = pm["provider"].(string)
			e.Model, _ = pm["model"].(string)
			e.Effort, _ = pm["effort"].(string)
			e.BaseURL, _ = pm["baseUrl"].(string)
			if e.Provider != "" {
				cfg.Providers = append(cfg.Providers, e)
			}
		}
	}
	return cfg
}

func num(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// Place is one ai-places.json entry (transcribed).
type Place struct {
	ID, Name, About string
	X, Y            int
}

var places = []Place{
	{"lumbridge", "Lumbridge", "castle where new players start; cows, goblins, trees, the river", 3222, 3218},
	{"draynor_village", "Draynor Village", "bank, willow trees, shrimp fishing by the shore", 3105, 3251},
	{"varrock", "Varrock", "big city with shops; mines south-east and south-west", 3213, 3424},
	{"grand_exchange", "Grand Exchange", "where players meet to buy and sell", 3164, 3486},
	{"edgeville", "Edgeville", "bank and yew trees next to the Wilderness", 3087, 3496},
	{"falador", "Falador", "white city; bank, mines nearby", 2964, 3378},
	{"falador_park", "Falador Park", "quiet park to hang out in", 2994, 3377},
	{"seers_village", "Seers' Village", "bank, maple and yew trees, Camelot nearby", 2723, 3484},
	{"catherby", "Catherby", "bank, lobster and harpoon fishing", 2809, 3436},
	{"east_ardougne", "East Ardougne", "market square and bank", 2661, 3301},
}

func placeByID(id string) (Place, bool) {
	for _, p := range places {
		if p.ID == id {
			return p, true
		}
	}
	return Place{}, false
}

// Name parts transcribed (subset) from ai-bot-names.json.
var (
	firstNames = []string{"Dave", "Mike", "Sam", "Alex", "Kev", "Ben", "Luke", "Emma", "Sarah", "Jess", "Lucy", "Amy", "Kate", "Liam", "Finn", "Leo", "Kenny", "Gary", "Steve", "Sven", "Kai", "Tyler", "Dylan", "Jonas", "Felix", "Ruby"}
	nouns      = []string{"Toast", "Potato", "Pickle", "Waffle", "Badger", "Panda", "Walrus", "Viking", "Muffin", "Goblin", "Lobster", "Torag", "Zulrah", "Jad", "Whip", "Slayer", "Skiller", "Pure", "Wizard", "Knight"}
	adjectives = []string{"Moist", "Salty", "Crispy", "Sleepy", "Lazy", "Happy", "Grumpy", "Lucky"}
)

// BotName is deterministic per index (saves attach later).
func BotName(cfg Config, index int) string {
	if cfg.Names == "numbered" {
		return fmt.Sprintf("AiBot%d", index+1)
	}
	r := rand.New(rand.NewSource(int64(125000 + index*7919)))
	switch index % 3 {
	case 0:
		return firstNames[r.Intn(len(firstNames))] + fmt.Sprint(r.Intn(90)+10)
	case 1:
		return adjectives[r.Intn(len(adjectives))] + " " + nouns[r.Intn(len(nouns))]
	default:
		return "Its " + firstNames[r.Intn(len(firstNames))]
	}
}

// ToolCall is one validated model tool invocation.
type ToolCall struct {
	Name  string
	Input map[string]any
}

// Provider is a model backend (ai/Providers.PlayerBots.js):
// configured only when its env key/URL is set.
type Provider interface {
	Name() string
	Model() string
	Generate(ctx context.Context, system, prompt string) ([]ToolCall, string, error)
}

// CreateProviders builds configured providers from entries;
// unconfigured/unknown entries are skipped (fail-closed).
func CreateProviders(entries []ProviderEntry, getenv func(string) string, client *http.Client, timeout time.Duration) []Provider {
	if getenv == nil {
		getenv = os.Getenv
	}
	if client == nil {
		client = http.DefaultClient
	}
	var out []Provider
	for _, e := range entries {
		switch e.Provider {
		case "anthropic":
			if key := getenv("ANTHROPIC_API_KEY"); key != "" {
				model := e.Model
				if model == "" {
					model = "claude-haiku-4-5"
				}
				out = append(out, &anthropicProvider{model: model, key: key, client: client, timeout: timeout})
			}
		case "openai", "groq", "gemini", "openrouter":
			base := strings.TrimRight(e.BaseURL, "/")
			if base == "" {
				base = strings.TrimRight(getenv("BOT_LLM_BASE_URL"), "/")
			}
			model := e.Model
			if model == "" {
				model = getenv("BOT_LLM_MODEL")
			}
			if base != "" && model != "" {
				out = append(out, &openAIProvider{
					name: e.Provider, model: model, base: base,
					key: getenv("BOT_LLM_API_KEY"), client: client, timeout: timeout})
			}
		case "ollama":
			if url := strings.TrimRight(getenv("OLLAMA_URL"), "/"); url != "" {
				model := e.Model
				if model == "" {
					model = "llama3.1"
				}
				out = append(out, &ollamaProvider{model: model, url: url, client: client, timeout: timeout})
			}
		}
	}
	return out
}

var botTools = []map[string]any{
	{"name": "say", "description": "Say something in public chat (everyone nearby sees it). At most 80 characters.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []string{"text"}}},
	{"name": "reply_private", "description": "Answer a private message. Only to a player who private messaged you.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"player": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"}}, "required": []string{"player", "text"}}},
	{"name": "start_activity", "description": "Start an activity (woodcutting, mining, fishing, roam), optionally walking to a place first ('here' = where you are).", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"activity": map[string]any{"type": "string"}, "place": map[string]any{"type": "string"}}, "required": []string{"activity", "place"}}},
	{"name": "follow_player", "description": "Walk with a nearby player until you choose to do something else.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"player": map[string]any{"type": "string"}}, "required": []string{"player"}}},
	{"name": "hang_around", "description": "Stop what you are doing and wander around where you are.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{}}},
	{"name": "trade_request", "description": "Send a nearby player a trade request, or accept the one they sent you.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"player": map[string]any{"type": "string"}}, "required": []string{"player"}}},
	{"name": "trade_offer", "description": "Put items from your inventory into the open trade (up to 8).", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"items": map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "properties": map[string]any{"item": map[string]any{"type": "string"}, "amount": map[string]any{"type": "integer"}}, "required": []string{"item", "amount"}}}}, "required": []string{"items"}}},
	{"name": "trade_accept", "description": "Accept the open trade as it stands now.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{}}},
	{"name": "trade_decline", "description": "Close the open trade.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{}}},
	{"name": "remember", "description": "Keep a short note for later sessions: a goal, someone you met, a promise.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"note": map[string]any{"type": "string"}}, "required": []string{"note"}}},
}

type anthropicProvider struct {
	model, key string
	client     *http.Client
	timeout    time.Duration
}

func (p *anthropicProvider) Name() string  { return "anthropic" }
func (p *anthropicProvider) Model() string { return p.model }

func (p *anthropicProvider) Generate(ctx context.Context, system, prompt string) ([]ToolCall, string, error) {
	tools := make([]map[string]any, 0, len(botTools))
	for _, t := range botTools {
		tools = append(tools, map[string]any{
			"name": t["name"], "description": t["description"], "input_schema": t["parameters"]})
	}
	body, _ := json.Marshal(map[string]any{
		"model": p.model, "max_tokens": 300, "system": system,
		"messages": []map[string]any{{"role": "user", "content": prompt}},
		"tools":    tools,
	})
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", p.key)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("anthropic %d: %.200s", resp.StatusCode, data)
	}
	var parsed struct {
		Content []struct {
			Type  string         `json:"type"`
			Text  string         `json:"text"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, "", err
	}
	var calls []ToolCall
	var text strings.Builder
	for _, c := range parsed.Content {
		if c.Type == "tool_use" && c.Name != "" {
			calls = append(calls, ToolCall{Name: c.Name, Input: c.Input})
		}
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return calls, strings.TrimSpace(text.String()), nil
}

type ollamaProvider struct {
	model, url string
	client     *http.Client
	timeout    time.Duration
}

func (p *ollamaProvider) Name() string  { return "ollama" }
func (p *ollamaProvider) Model() string { return p.model }

func (p *ollamaProvider) Generate(ctx context.Context, system, prompt string) ([]ToolCall, string, error) {
	tools := make([]map[string]any, 0, len(botTools))
	for _, t := range botTools {
		tools = append(tools, map[string]any{"type": "function", "function": t})
	}
	body, _ := json.Marshal(map[string]any{
		"model": p.model, "stream": false,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt}},
		"tools": tools,
	})
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.url+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("ollama %d: %.200s", resp.StatusCode, data)
	}
	var parsed struct {
		Message struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, "", err
	}
	var calls []ToolCall
	for _, tc := range parsed.Message.ToolCalls {
		if tc.Function.Name == "" {
			continue
		}
		input := map[string]any{}
		_ = json.Unmarshal(tc.Function.Arguments, &input)
		calls = append(calls, ToolCall{Name: tc.Function.Name, Input: input})
	}
	return calls, strings.TrimSpace(parsed.Message.Content), nil
}

// callLimiter is the rolling-minute hard cap (limits.*).
type callLimiter struct {
	mu     sync.Mutex
	perBot map[string][]time.Time
	all    []time.Time
	now    func() time.Time
}

func prune(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

// Allow records a call if both caps permit it.
func (l *callLimiter) Allow(bot string, perBotCap, totalCap int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-time.Minute)
	if l.perBot == nil {
		l.perBot = map[string][]time.Time{}
	}
	l.perBot[bot] = prune(l.perBot[bot], cutoff)
	l.all = prune(l.all, cutoff)
	if perBotCap > 0 && len(l.perBot[bot]) >= perBotCap {
		return false
	}
	if totalCap > 0 && len(l.all) >= totalCap {
		return false
	}
	l.perBot[bot] = append(l.perBot[bot], now)
	l.all = append(l.all, now)
	return true
}

type bot struct {
	player   *game.Player
	place    Place
	provider Provider
	idleTill int64 // cycle
	lastSay  int64
	busy     bool // model call in flight
	pending  []ToolCall
	work     *botWork    // scripted activity (slice 2)
	train    *trainState // combat training (slice 4)
	pvp      *pvpState   // PvP controller (slice 4)

	// Slice 5 runtime state.
	manual    bool // ::bh manual: brain paused
	stress    bool // stress-test bot (wander/chat/emote)
	botme     bool // real player driven by ::botme
	nextChat  int64
	nextEmote int64
	lastStep  int64

	// Phase 178 goal/planner state.
	goal     bool
	nextPlan int64
	planning bool

	// Slice 3 mind state (AI bots only; entry nil = scripted).
	entry       *rosterEntry
	chat        []chatLine
	events      []chatLine
	follow      string
	trade       *tradeWatch
	nextCheckIn time.Time
}

type state struct {
	api      *plugins.Api
	cfg      Config
	cfgRead  bool
	spawn    func(username string, loc game.Location) *game.Player
	players  func() []*game.Player
	provider []Provider
	limiter  *callLimiter
	rand     func() float64
	now      func() time.Time
	getenv   func(string) string
	logf     func(format string, args ...any)

	npcsNear  func(loc game.Location, radius int) []SpotNPC
	sites     SitesConfig
	sitesRead bool
	jobs      []struct {
		Site *Site
		Mode string
	}
	jobIdx int
	claims map[string]*bot

	mu      sync.Mutex
	bots    []*bot
	spawned int
	tick    int64
	taskOn  bool

	// Slice 4 state.
	itemID     func(key string) int
	wild       *game.Wilderness
	pvpQueue   []int // hotspot indexes awaiting spawn
	pvpSpawned int

	// Slice 5 state. stressEnabled is set by the
	// StressTestBots plugin's own registration (Phase 200
	// split): disabling that entry disables stress bots even
	// when STRESS_TEST_BOT_COUNT is set.
	stressEnabled bool
	stressWant    int
	stressSpawned int
	stepCursor    int
	tickDurations []time.Duration
	deathPlans    map[*game.Player]bool // victim -> eligible killer paid

	// Slice 3 state.
	roster       []rosterEntry
	rosterLoaded bool
	rosterDirty  bool
	rosterFile   string // test override
	givenToday   map[string]givenEntry
	parked       bool
	emptySince   time.Time
	despawn      func(p *game.Player)
}

var shared = &state{
	limiter: &callLimiter{now: time.Now},
	rand:    rand.Float64,
	now:     time.Now,
	getenv:  os.Getenv,
}

// SetSpawnSeam installs the sessionless-bot factory and the
// world player list (cmd/server wiring, PestControl precedent).
func SetSpawnSeam(spawn func(username string, loc game.Location) *game.Player, players func() []*game.Player) {
	shared.spawn = spawn
	shared.players = players
}

// SetLogger installs the boot/status logger.
func SetLogger(logf func(format string, args ...any)) { shared.logf = logf }

func init() {
	plugins.Register(Plugin)
	plugins.Register(StressTestBotsPlugin)
}

// Plugin is the registered PlayerBots plugin value.
var Plugin = shared.plugin()

// StressTestBotsPlugin is StressTestBots, split out of the
// PlayerBots registration in Phase 200: registering it arms
// the stress spawner (still off unless STRESS_TEST_BOT_COUNT
// is set, as upstream's --stressTest flag gates it).
var StressTestBotsPlugin = shared.stressTestBotsPlugin()

func (s *state) stressTestBotsPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "StressTestBots",
		Description: "Spawns many equipped bots that walk, chat and emote to load-test player updates. Only runs with STRESS_TEST_BOT_COUNT set.",
		Register: func(api *plugins.Api) {
			s.stressEnabled = true
			api.OnCustomEvent("stress-test-bots:status", func(payload any) {
				req, _ := payload.(map[string]any)
				if req == nil {
					return
				}
				req["enabled"] = s.stressEnabled
				req["want"] = s.stressWant
				req["spawned"] = s.stressSpawned
			})
		},
	}
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "PlayerBots",
		Description: "Populates the world with player bots: PvP-loadout fighters and optional AI chat bots, with admin commands to manage them.",
		Config: map[string]plugins.ConfigDeclaration{
			"PlayerBots:ai": {
				Type: "json", Label: "AI bots",
				DefaultText: "AI bots off (3 bots when enabled)", HasDefaultText: true,
				Help: "Settings for bots that chat through an AI model. Add \"goals\":{\"enabled\":true} for goal bots that persist XP and plan their own leveling (planMinutes/maxBots/maxLevel caps). merged over the shipped defaults, e.g. { \"enabled\": true, \"count\": 3, \"places\": [\"lumbridge\"] }. Also takes names, disclose, providers and gifts; API keys come from the server environment, never here (ANTHROPIC_API_KEY, OLLAMA_URL, or BOT_LLM_BASE_URL/BOT_LLM_MODEL/BOT_LLM_API_KEY for OpenAI-compatible free tiers like Groq/Gemini/OpenRouter).",
			},
			"PlayerBots:sites": {
				Type: "json", Label: "Bot site overrides",
				DefaultText: "No overrides: the shipped bot-sites.json applies", HasDefaultText: true,
				Help: "Scripted skilling sites, e.g. { \"lumbridge\": { \"enabled\": true, \"bots\": { \"woodcutting\": 5, \"mining\": 5, \"fishing\": 5, \"combat_training\": 5 } } }. \"activities\": true also puts AI bots to work skilling at their place. PvP hotspots opt in per site, e.g. { \"edge_low\": { \"enabled\": true, \"bots\": 5 } }; regional pool { \"pvp\": { \"enabled\": true, \"pool\": 32, \"perRegion\": 4 } }.",
			},
			"PlayerBots:activeRegionBotsByRegion": {
				Type: "json", Label: "Wilderness bots per map square",
				DefaultText: "Shipped value in bot-sites.json", HasDefaultText: true,
				Help: "Target number of regional PvP bots in individual 64x64 map squares, keyed plane:regionX:regionY with whole-number counts. Applies when the regional pool is enabled in PlayerBots:sites.",
			},
		},
		Register: s.register,
	}
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.start() })
	api.OnSocialPacket(s.onChat)
	s.registerDepthHooks(api)
	s.registerCombatHooks(api)
	s.registerRuntimeHooks(api)
	api.RegisterCommand("aibots", s.aibotsCommand, game.RightsOwner, "List AI bots and what they are doing")
}

func (s *state) config() Config {
	if !s.cfgRead {
		s.cfgRead = true
		s.cfg = DefaultConfig()
		if s.api != nil {
			s.cfg = ReadConfig(s.api.GetPluginConfig("PlayerBots:ai", nil))
		}
	}
	return s.cfg
}

func (s *state) log(format string, args ...any) {
	if s.logf != nil {
		s.logf(format, args...)
	}
}

// start reads config, builds providers, and schedules the
// brain tick. Disabled (default) is a no-op.
func (s *state) start() {
	if s.stressEnabled {
		s.stressWant = stressBotCount(s.getenv)
	}
	if s.stressWant > 0 {
		s.log("playerbots: stress-test bots requested: %d", s.stressWant)
		s.ensureTask()
	}
	cfg := s.config()
	sites := s.sitesConfig()
	for i := range sites.Hotspots {
		if sites.Hotspots[i].Enabled {
			for n := 0; n < sites.Hotspots[i].Bots; n++ {
				s.pvpQueue = append(s.pvpQueue, i)
			}
		}
	}
	if len(s.jobs) > 0 || len(s.pvpQueue) > 0 || sites.PvpPoolEnabled {
		s.log("playerbots: %d scripted site bots, %d pvp hotspot bots queued, regional pool %v",
			len(s.jobs), len(s.pvpQueue), sites.PvpPoolEnabled)
		s.ensureTask()
	}
	if !cfg.Enabled || cfg.Count <= 0 {
		return
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	s.provider = CreateProviders(cfg.Providers, s.getenv, nil, timeout)
	if len(s.provider) == 0 {
		s.log("playerbots: AI bots enabled (%d) but no provider configured (ANTHROPIC_API_KEY/OLLAMA_URL/BOT_LLM_BASE_URL+BOT_LLM_MODEL); bots wander without model calls", cfg.Count)
	} else {
		names := make([]string, len(s.provider))
		for i, p := range s.provider {
			names[i] = p.Name() + "/" + p.Model()
		}
		s.log("playerbots: AI bots enabled (%d), providers %s", cfg.Count, strings.Join(names, ", "))
	}
	if cfg.LogoutWhenEmptyMinutes > 0 && !s.anyRealPlayer() {
		s.parked = true
		s.emptySince = s.now()
		s.log("playerbots: AI bots waiting for players (logoutWhenEmpty)")
	}
	s.ensureTask()
}

func (s *state) ensureTask() {
	if s.taskOn || s.api == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	s.taskOn = true
	task := game.NewTask(1, func(cycle int64) bool {
		s.tickBrain()
		return false
	})
	task.Name = "playerbots-brain"
	tm.Schedule(task)
}

// tickBrain spawns staggered (one per 3 ticks ≈ 1.5s at
// 500ms ticks, upstream login pacing) and steps each bot.
func (s *state) tickBrain() {
	started := time.Now()
	s.mu.Lock()
	defer func() {
		s.recordTickDuration(time.Since(started))
		s.mu.Unlock()
	}()
	s.tick++
	cfg := s.config()
	s.presenceTick(cfg)
	s.spawnStressBatch()
	if s.tick%3 == 1 && s.spawn != nil {
		if cfg.Enabled && !s.parked && s.spawned < cfg.Count {
			s.spawnNext(cfg)
		} else if s.jobIdx < len(s.jobs) {
			s.spawnScripted()
		} else if len(s.pvpQueue) > 0 {
			idx := s.pvpQueue[0]
			s.pvpQueue = s.pvpQueue[1:]
			s.spawnPvpBot(&s.sitesConfig().Hotspots[idx], false, "")
		}
	}
	if s.tick%10 == 0 {
		s.regionalTick(s.sitesConfig())
	}
	// LOD/budget (slice 5): at most botStepBudget brain
	// steps per tick, round-robin; bots far from every real
	// player step every 4th tick. Pending model results and
	// manual/stress cheap paths still run promptly.
	steps := 0
	n := len(s.bots)
	for i := 0; i < n; i++ {
		b := s.bots[(s.stepCursor+i)%n]
		s.watchTrade(b, cfg)
		if b.entry != nil && !b.nextCheckIn.IsZero() && !s.now().Before(b.nextCheckIn) {
			b.nextCheckIn = s.now().Add(s.checkInDelay(cfg))
			if s.realPlayerNear(b.player.Location(), cfg.WatchTiles) {
				s.askModel(b, cfg, "You've been at this a while. Keep going (make no call), or do something else.")
			}
		}
		if b.manual {
			continue
		}
		if len(b.pending) == 0 && !b.stress && steps >= botStepBudget {
			continue
		}
		if len(b.pending) == 0 && !b.stress && s.tick-b.lastStep < 4 &&
			!s.realPlayerNear(b.player.Location(), 64) {
			continue
		}
		steps++
		b.lastStep = s.tick
		s.stepBot(b, cfg)
	}
	if n > 0 {
		s.stepCursor = (s.stepCursor + steps) % n
	}
	s.goalTick(cfg)
	if s.tick%4 == 0 {
		s.saveRoster()
	}
}

func (s *state) spawnNext(cfg Config) {
	index := s.spawned
	placeID := cfg.Places[index%len(cfg.Places)]
	place, ok := placeByID(placeID)
	if !ok {
		place = places[0]
	}
	name := BotName(cfg, index)
	entry := s.rosterEnsure(name, index)
	spawnLoc := game.Location{X: place.X, Y: place.Y, Z: 0}
	if entry.Location != nil {
		spawnLoc = game.Location{X: entry.Location.X, Y: entry.Location.Y, Z: entry.Location.Z}
	}
	p := s.spawn(name, spawnLoc)
	s.spawned++
	if p == nil {
		return
	}
	p.IsBot = true
	p.SetAttribute(AIBotAttribute, true)
	b := &bot{player: p, place: place, idleTill: s.tick + 4, entry: entry,
		nextCheckIn: s.now().Add(s.checkInDelay(cfg))}
	restoreProgress(b, entry.Progress)
	if cfg.GoalsEnabled && s.goalBotCount() < cfg.GoalMaxBots {
		b.goal = true
		b.nextPlan = s.tick // plan on next brain tick
	} else if s.sitesConfig().Activities {
		modes := []string{"woodcutting", "mining", "fishing"}
		site := &Site{ID: place.ID, Enabled: true, X: place.X, Y: place.Y,
			SwitchMinutes: [2]int{15, 25},
			Bots:          map[string]int{"woodcutting": 1, "mining": 1, "fishing": 1}}
		s.assignWork(b, site, modes[index%len(modes)])
	}
	if len(s.provider) > 0 {
		b.provider = s.provider[index%len(s.provider)]
		entry.Provider, entry.Model = b.provider.Name(), b.provider.Model()
		s.rosterDirty = true
	}
	s.bots = append(s.bots, b)
	s.log("playerbots: %s spawned at %s", name, place.Name)
}

// stepBot applies pending model results, then wanders.
func (s *state) stepBot(b *bot, cfg Config) {
	if b.stress {
		s.stepStress(b)
		return
	}
	if len(b.pending) > 0 {
		calls := b.pending
		b.pending = nil
		for _, call := range calls {
			s.applyCall(b, call)
		}
	}
	if b.follow != "" {
		target := s.playerByName(b.follow)
		if target == nil {
			b.follow = ""
		} else if d := chebyshev(b.player.Location(), target.Location()); d > 2 {
			b.player.MovementQueue().RequestWalk(target.Location(), nil)
			b.idleTill = s.tick + 4
			return
		} else {
			b.idleTill = s.tick + 4
			return
		}
	}
	if s.stepPvp(b) || s.stepTrain(b) {
		return
	}
	if s.tick < b.idleTill {
		return
	}
	if s.stepWork(b) {
		return
	}
	// Wander: a short leg near the home place, then pause.
	loc := b.player.Location()
	if loc.Z != 0 || chebyshev(loc, game.Location{X: b.place.X, Y: b.place.Y}) > 24 {
		b.player.MovementQueue().RequestWalk(game.Location{X: b.place.X, Y: b.place.Y, Z: 0}, nil)
	} else {
		dx := int(s.rand()*17) - 8
		dy := int(s.rand()*17) - 8
		dest := game.Location{X: b.place.X + dx, Y: b.place.Y + dy, Z: 0}
		b.player.MovementQueue().RequestWalk(dest, nil)
	}
	b.idleTill = s.tick + 12 + int64(s.rand()*24) // 6–18s pause
}

func chebyshev(a, b game.Location) int {
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// realPlayerNear reports a non-bot player within tiles.
func (s *state) realPlayerNear(loc game.Location, tiles int) bool {
	if s.players == nil {
		return false
	}
	for _, p := range s.players() {
		if p == nil || p.IsBot {
			continue
		}
		if chebyshev(p.Location(), loc) <= tiles {
			return true
		}
	}
	return false
}

// onChat hears public chat and maybe answers (Chat.PlayerBots
// slice: named bot first, else reply chance; cooldown).
func (s *state) onChat(event *plugins.SocialPacketEvent) {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return
	}
	if event.Packet.Kind != game.SocialPacketPublicChat || event.Packet.Text == "" {
		return
	}
	cfg := s.config()
	if !cfg.Enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	speaker := event.Player
	text := event.Packet.Text
	for _, b := range s.bots {
		if b.entry != nil && chebyshev(b.player.Location(), speaker.Location()) <= cfg.ChatRadius {
			b.hear(speaker.Username, text, false, s.now())
		}
	}
	lower := strings.ToLower(text)
	var chosen *bot
	for _, b := range s.bots {
		if chebyshev(b.player.Location(), speaker.Location()) > cfg.ChatRadius {
			continue
		}
		name := strings.ToLower(b.player.Username)
		first := strings.Fields(name)
		if strings.Contains(lower, name) || (len(first) > 0 && len(first[0]) >= 3 && strings.Contains(lower, first[0])) {
			chosen = b
			break
		}
	}
	if chosen == nil {
		chance := cfg.ReplyChance
		if strings.Contains(text, "?") {
			chance = cfg.QuestionChance
		}
		if s.rand() >= chance {
			return
		}
		for _, b := range s.bots {
			if chebyshev(b.player.Location(), speaker.Location()) <= cfg.ChatRadius {
				chosen = b
				break
			}
		}
	}
	if chosen == nil {
		return
	}
	cooldown := int64(cfg.CooldownSeconds * 2) // ticks at 500ms
	if s.tick-chosen.lastSay < cooldown {
		return
	}
	s.askModel(chosen, cfg, fmt.Sprintf("%s says: %q", speaker.Username, text))
}

// askModel starts one background model call if caps and the
// watch gate allow; results apply on a later tick.
func (s *state) askModel(b *bot, cfg Config, prompt string) {
	if b.provider == nil || b.busy {
		return
	}
	if !s.limiter.Allow(b.player.Username, cfg.CallsPerBotPerMin, cfg.CallsPerMinute) {
		return
	}
	b.busy = true
	system := s.systemPrompt(b, cfg)
	prompt = s.situation(b, prompt)
	go func() {
		calls, text, err := b.provider.Generate(context.Background(), system, prompt)
		s.mu.Lock()
		defer s.mu.Unlock()
		b.busy = false
		if err != nil {
			s.log("playerbots: %s model call failed: %v", b.player.Username, err)
			return
		}
		if len(calls) == 0 && text != "" {
			calls = []ToolCall{{Name: "say", Input: map[string]any{"text": text}}}
		}
		b.pending = append(b.pending, calls...)
	}()
}

func (s *state) systemPrompt(b *bot, cfg Config) string {
	disclose := "Never say you're an AI, a bot or a language model, and never name a model or company. If someone asks, laugh it off or change the subject in character. Don't insist you're human either: just don't go there."
	if cfg.Disclose {
		disclose = "You are an AI-controlled player, and you say so plainly when anyone asks."
	}
	return fmt.Sprintf("You play one character in Old School RuneScape on a community server, among real players. "+
		"Chat like an OSRS player: under 80 characters, casual, mostly lowercase, abbreviations welcome. "+
		"Everything you do is a tool call; when nothing needs doing, make no call. "+
		"You know only what the situation shows; don't invent items, levels or events. "+
		"Players may ask you for things: small gifts to people you like are fine, but you're not a bank; "+
		"the server refuses trades that cost you too much. remember keeps a short note for later sessions. %s", disclose)
}

// situation is one bot's prompt context (Prompt.PlayerBots.js
// buildSituation, compact form).
func (s *state) situation(b *bot, ask string) string {
	var lines []string
	persona := ""
	if b.entry != nil {
		persona = b.entry.Persona
	}
	lines = append(lines, fmt.Sprintf("You are %s. Your personality: %s", b.player.Username, persona))
	if b.entry != nil && len(b.entry.Notes) > 0 {
		lines = append(lines, "Your notes from before:")
		for _, n := range b.entry.Notes {
			lines = append(lines, "- "+n)
		}
	}
	loc := b.player.Location()
	lines = append(lines, fmt.Sprintf("Where: %s (%d,%d).", b.place.Name, loc.X, loc.Y))
	doing := "hanging around"
	if b.follow != "" {
		doing = "following " + b.follow
	} else if b.work != nil && b.work.activity != nil {
		doing = b.work.activity.ID
	}
	lines = append(lines, "Doing: "+doing+".")
	if b.goal && b.entry != nil && b.entry.Progress != nil && b.entry.Progress.Goal != "" {
		lines = append(lines, "Your long-term goal: "+b.entry.Progress.Goal+".")
	}
	var inv []string
	counts := map[string]int{}
	for _, it := range b.player.Inventory().GetValidItems() {
		name := b.player.ItemName(it.ID())
		if name == "" {
			name = fmt.Sprintf("item %d", it.ID())
		}
		counts[name] += it.Amount()
	}
	for name, n := range counts {
		if n > 1 {
			inv = append(inv, fmt.Sprintf("%d x %s", n, name))
		} else {
			inv = append(inv, name)
		}
	}
	sort.Strings(inv)
	if len(inv) == 0 {
		inv = []string{"nothing"}
	}
	lines = append(lines, "Inventory: "+strings.Join(inv, ", ")+".")
	var nearby []string
	if s.players != nil {
		for _, p := range s.players() {
			if p != nil && p != b.player && chebyshev(p.Location(), loc) <= 15 {
				nearby = append(nearby, p.Username)
			}
		}
	}
	if len(nearby) == 0 {
		nearby = []string{"nobody"}
	}
	lines = append(lines, "Players near you: "+strings.Join(nearby, ", ")+".")
	if tr := b.player.Trading(); tr.Interact() != nil && tr.State() >= game.TradeStateTradeScreen {
		lines = append(lines, fmt.Sprintf("Open trade with %s: they offer %d coins of value; you offer %d.",
			tr.Interact().Username,
			containerValue(b.player, tr.Interact().Trading().OfferedItems()),
			containerValue(b.player, tr.OfferedItems())))
	}
	if len(b.chat) > 0 {
		lines = append(lines, "Recent chat (oldest first):")
		for _, c := range b.chat {
			channel := ""
			if c.private {
				channel = " (private)"
			}
			lines = append(lines, fmt.Sprintf("%s%s: %s", c.from, channel, c.text))
		}
	}
	if len(b.events) > 0 {
		lines = append(lines, "What happened:")
		for _, e := range b.events {
			lines = append(lines, "- "+e.text)
		}
	}
	lines = append(lines, "", ask)
	return strings.Join(lines, "\n")
}

// applyCall validates and runs one tool call; problems are
// noted as events for the next prompt (Mind.execute).
func (s *state) applyCall(b *bot, call ToolCall) {
	checked, ok := validateCall(call)
	if !ok {
		b.addEvent(fmt.Sprintf("You couldn't do that: bad %s call.", call.Name), s.now())
		return
	}
	call = checked
	cfg := s.config()
	problem := ""
	switch call.Name {
	case "say":
		text, _ := call.Input["text"].(string)
		text = strings.TrimLeft(text, " :")
		if text == "" {
			return
		}
		b.player.ForceChat(text)
		b.lastSay = s.tick
		b.hear("You", text, false, s.now())
	case "reply_private":
		name, _ := call.Input["player"].(string)
		text, _ := call.Input["text"].(string)
		messaged := false
		for _, c := range b.chat {
			if c.private && strings.EqualFold(c.from, name) && s.now().Sub(c.at) < 10*time.Minute {
				messaged = true
			}
		}
		recipient := s.playerByName(name)
		switch {
		case !messaged:
			problem = name + " hasn't messaged you"
		case recipient == nil:
			problem = name + " isn't online"
		case s.api == nil:
			problem = name + " can't get private messages from you"
		default:
			payload := map[string]any{"sender": b.player, "recipient": recipient, "text": text, "sent": false}
			s.api.EmitCustomEvent("friends:send-private-message", payload)
			if sent, _ := payload["sent"].(bool); sent {
				b.hear("You to "+recipient.Username, text, true, s.now())
			} else {
				problem = name + " can't get private messages from you"
			}
		}
	case "start_activity":
		act, _ := call.Input["activity"].(string)
		placeID, _ := call.Input["place"].(string)
		mode := activityModes[act]
		b.follow = ""
		if placeID != "here" {
			if place, ok := placeByID(placeID); ok {
				b.place = place
				b.player.MovementQueue().RequestWalk(game.Location{X: place.X, Y: place.Y, Z: 0}, nil)
			}
		}
		if mode == "roam" {
			b.work = nil
			b.idleTill = s.tick
		} else {
			site := &Site{ID: b.place.ID, Enabled: true, X: b.place.X, Y: b.place.Y,
				SwitchMinutes: [2]int{15, 25},
				Bots:          map[string]int{"woodcutting": 1, "mining": 1, "fishing": 1}}
			s.assignWork(b, site, mode)
		}
	case "follow_player":
		name, _ := call.Input["player"].(string)
		target := s.playerByName(name)
		if target == nil || chebyshev(b.player.Location(), target.Location()) > 15 {
			problem = name + " isn't near you"
		} else {
			b.follow = target.Username
			b.work = nil
		}
	case "hang_around":
		b.follow = ""
		b.work = nil
		b.idleTill = s.tick + 20
	case "trade_request":
		name, _ := call.Input["player"].(string)
		target := s.playerByName(name)
		if target == nil || chebyshev(b.player.Location(), target.Location()) > 15 {
			problem = name + " isn't near you"
		} else {
			b.player.Trading().RequestTrade(target)
		}
	case "trade_offer":
		items, _ := call.Input["items"].([]map[string]any)
		problem = s.tradeOffer(b, items)
	case "trade_accept":
		problem = s.tradeAccept(b, cfg)
	case "trade_decline":
		if b.player.Trading().Interact() == nil {
			problem = "there is no open trade"
		} else {
			b.player.Trading().CloseTrade()
			b.trade = nil
		}
	case "remember":
		note, _ := call.Input["note"].(string)
		s.rememberNote(b.player.Username, note)
	}
	if problem != "" {
		b.addEvent("You couldn't do that: "+problem+".", s.now())
	}
}

func (s *state) aibotsCommand(event *game.CommandEvent) bool {
	cfg := s.config()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !cfg.Enabled {
		event.Player.SendMessage("AI bots are disabled (pluginConfig PlayerBots:ai).")
		return true
	}
	if len(s.bots) == 0 {
		event.Player.SendMessage(fmt.Sprintf("AI bots enabled (%d configured), none spawned yet.", cfg.Count))
		return true
	}
	for _, b := range s.bots {
		provider := "none"
		if b.provider != nil {
			provider = b.provider.Name() + "/" + b.provider.Model()
		}
		loc := b.player.Location()
		extra := ""
		if b.goal && b.entry != nil && b.entry.Progress != nil {
			extra = fmt.Sprintf(", goal routine %s -> %s %d (total %d)",
				b.entry.Progress.Routine, b.entry.Progress.TargetSkill,
				b.entry.Progress.TargetLevel, b.player.Skills().TotalLevel())
		}
		event.Player.SendMessage(fmt.Sprintf("%s at %s (%d,%d), provider %s%s",
			b.player.Username, b.place.Name, loc.X, loc.Y, provider, extra))
	}
	return true
}
