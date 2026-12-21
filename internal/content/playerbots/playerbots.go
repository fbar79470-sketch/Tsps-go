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
// Named gaps (later slices, PHASE125_PLAN.md): activities/
// skilling/combat/PvP, persistence/notes/persona, trade/
// follow/private messages, scripted site population, and
// chatbox broadcast (bot speech is overhead ForceChat only).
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
	"strings"
	"sync"
	"time"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// AIBotAttribute marks AI bots so other bot features leave
// them alone (ai/Config.PlayerBots.js AI_BOT_ATTRIBUTE).
const AIBotAttribute = "ai-bots:ai"

// Config is the effective "PlayerBots:ai" settings.
type Config struct {
	Enabled           bool
	Count             int
	Places            []string
	Names             string // "realistic" or "numbered"
	Disclose          bool
	ChatRadius        int
	ReplyChance       float64
	QuestionChance    float64
	CooldownSeconds   int
	CallsPerBotPerMin int
	CallsPerMinute    int
	TimeoutSeconds    int
	WatchTiles        int
	Providers         []ProviderEntry
}

// ProviderEntry is one configured model backend.
type ProviderEntry struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

// DefaultConfig mirrors ai/Config.PlayerBots.js DEFAULTS.
func DefaultConfig() Config {
	return Config{
		Enabled:           false,
		Count:             3,
		Places:            []string{"lumbridge", "draynor_village", "varrock"},
		Names:             "realistic",
		ChatRadius:        15,
		ReplyChance:       0.35,
		QuestionChance:    0.6,
		CooldownSeconds:   6,
		CallsPerBotPerMin: 4,
		CallsPerMinute:    30,
		TimeoutSeconds:    45,
		WatchTiles:        64,
		Providers: []ProviderEntry{
			{Provider: "anthropic", Model: "claude-haiku-4-5"},
			{Provider: "ollama", Model: "llama3.1"},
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
	{"name": "say", "description": "Say something in public chat.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}, "required": []string{"text"}}},
	{"name": "hang_around", "description": "Stay nearby and do nothing for a while.", "parameters": map[string]any{
		"type": "object", "properties": map[string]any{}}},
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
	work     *botWork // scripted activity (slice 2)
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

func init() { plugins.Register(Plugin) }

// Plugin is the registered PlayerBots plugin value.
var Plugin = shared.plugin()

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "PlayerBots",
		Description: "Populates the world with player bots: PvP-loadout fighters and optional AI chat bots, with admin commands to manage them.",
		Config: map[string]plugins.ConfigDeclaration{
			"PlayerBots:ai": {
				Type: "json", Label: "AI bots",
				DefaultText: "AI bots off (3 bots when enabled)", HasDefaultText: true,
				Help: "Settings for bots that chat through an AI model, merged over the shipped defaults, e.g. { \"enabled\": true, \"count\": 3, \"places\": [\"lumbridge\"] }. Also takes names, disclose, providers and gifts; API keys come from the server environment, never here.",
			},
			"PlayerBots:sites": {
				Type: "json", Label: "Bot site overrides",
				DefaultText: "No overrides: the shipped bot-sites.json applies", HasDefaultText: true,
				Help: "Scripted skilling sites, e.g. { \"lumbridge\": { \"enabled\": true, \"bots\": { \"woodcutting\": 5, \"mining\": 5, \"fishing\": 5 } } }. \"activities\": true also puts AI bots to work skilling at their place.",
			},
		},
		Register: s.register,
	}
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.start() })
	api.OnSocialPacket(s.onChat)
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
	cfg := s.config()
	sites := s.sitesConfig()
	if len(s.jobs) > 0 {
		s.log("playerbots: %d scripted site bots queued", len(s.jobs))
		s.ensureTask()
	}
	_ = sites
	if !cfg.Enabled || cfg.Count <= 0 {
		return
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	s.provider = CreateProviders(cfg.Providers, s.getenv, nil, timeout)
	if len(s.provider) == 0 {
		s.log("playerbots: AI bots enabled (%d) but no provider configured (ANTHROPIC_API_KEY/OLLAMA_URL); bots wander without model calls", cfg.Count)
	} else {
		names := make([]string, len(s.provider))
		for i, p := range s.provider {
			names[i] = p.Name() + "/" + p.Model()
		}
		s.log("playerbots: AI bots enabled (%d), providers %s", cfg.Count, strings.Join(names, ", "))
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tick++
	cfg := s.config()
	if s.tick%3 == 1 && s.spawn != nil {
		if cfg.Enabled && s.spawned < cfg.Count {
			s.spawnNext(cfg)
		} else {
			s.spawnScripted()
		}
	}
	for _, b := range s.bots {
		s.stepBot(b, cfg)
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
	p := s.spawn(name, game.Location{X: place.X, Y: place.Y, Z: 0})
	s.spawned++
	if p == nil {
		return
	}
	p.IsBot = true
	p.SetAttribute(AIBotAttribute, true)
	b := &bot{player: p, place: place, idleTill: s.tick + 4}
	if s.sitesConfig().Activities {
		modes := []string{"woodcutting", "mining", "fishing"}
		site := &Site{ID: place.ID, Enabled: true, X: place.X, Y: place.Y,
			SwitchMinutes: [2]int{15, 25},
			Bots:          map[string]int{"woodcutting": 1, "mining": 1, "fishing": 1}}
		s.assignWork(b, site, modes[index%len(modes)])
	}
	if len(s.provider) > 0 {
		b.provider = s.provider[index%len(s.provider)]
	}
	s.bots = append(s.bots, b)
	s.log("playerbots: %s spawned at %s", name, place.Name)
}

// stepBot applies pending model results, then wanders.
func (s *state) stepBot(b *bot, cfg Config) {
	if len(b.pending) > 0 {
		calls := b.pending
		b.pending = nil
		for _, call := range calls {
			s.applyCall(b, call)
		}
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
	disclose := "Never say you are an AI or name a model; if asked, laugh it off or change the subject without insisting you are human."
	if cfg.Disclose {
		disclose = "If asked, say plainly that you are an AI-controlled bot."
	}
	return fmt.Sprintf("You are %s, a player in Old School RuneScape hanging around %s (%s). "+
		"Reply like a real player: short, casual, lowercase is fine. Use the say tool to talk, "+
		"or hang_around to stay quiet. %s", b.player.Username, b.place.Name, b.place.About, disclose)
}

// applyCall validates and runs one tool call.
func (s *state) applyCall(b *bot, call ToolCall) {
	switch call.Name {
	case "say":
		text, _ := call.Input["text"].(string)
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		if len(text) > 80 {
			text = text[:80]
		}
		b.player.ForceChat(text)
		b.lastSay = s.tick
	case "hang_around":
		b.idleTill = s.tick + 20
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
		event.Player.SendMessage(fmt.Sprintf("%s at %s (%d,%d), provider %s",
			b.player.Username, b.place.Name, loc.X, loc.Y, provider))
	}
	return true
}
