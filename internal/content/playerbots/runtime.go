package playerbots

// Slice 5 (Phase 129): runtime depth — commands
// (RegisterBotCommands 424), diagnostics (Diagnostics-
// Snapshot/StatusReporter/TickMetrics), death loot
// (DeathLoot 208), LOD/budget throttling, stress bots
// (StressTestBots 188), and the OpenAI-compatible provider
// for free tiers (Groq/Gemini/OpenRouter). Reduced Go
// forms; gaps named in PHASE129_PLAN.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// botStepBudget caps brain steps per tick (round-robin in
// tickBrain); far bots additionally step every 4th tick.
const botStepBudget = 64

// ---- OpenAI-compatible provider ----

type openAIProvider struct {
	name, model, base, key string
	client                 *http.Client
	timeout                time.Duration
}

func (p *openAIProvider) Name() string  { return p.name }
func (p *openAIProvider) Model() string { return p.model }

// Generate posts chat/completions with function tools; the
// same caps and tool validation as other providers apply
// upstream of this call (askModel/applyCall).
func (p *openAIProvider) Generate(ctx context.Context, system, prompt string) ([]ToolCall, string, error) {
	tools := make([]map[string]any, 0, len(botTools))
	for _, t := range botTools {
		tools = append(tools, map[string]any{"type": "function", "function": t})
	}
	body, _ := json.Marshal(map[string]any{
		"model": p.model, "max_tokens": 300,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt}},
		"tools": tools,
	})
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	url := p.base + "/chat/completions"
	if strings.HasSuffix(p.base, "/chat/completions") {
		url = p.base
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("content-type", "application/json")
	if p.key != "" {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s %d: %.200s", p.name, resp.StatusCode, data)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					Function struct {
						Name      string          `json:"name"`
						Arguments json.RawMessage `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, "", err
	}
	if len(parsed.Choices) == 0 {
		return nil, "", fmt.Errorf("%s: no choices", p.name)
	}
	msg := parsed.Choices[0].Message
	var calls []ToolCall
	for _, tc := range msg.ToolCalls {
		if tc.Function.Name == "" {
			continue
		}
		input := map[string]any{}
		// Arguments arrive as a JSON string on OpenAI/Groq/
		// OpenRouter, as an object on some Gemini paths.
		var argString string
		if err := json.Unmarshal(tc.Function.Arguments, &argString); err == nil {
			_ = json.Unmarshal([]byte(argString), &input)
		} else {
			_ = json.Unmarshal(tc.Function.Arguments, &input)
		}
		calls = append(calls, ToolCall{Name: tc.Function.Name, Input: input})
	}
	return calls, strings.TrimSpace(msg.Content), nil
}

// ---- diagnostics / tick metrics ----

func (s *state) recordTickDuration(d time.Duration) {
	s.tickDurations = append(s.tickDurations, d)
	if len(s.tickDurations) > 240 {
		s.tickDurations = s.tickDurations[len(s.tickDurations)-240:]
	}
}

// tickStats is avg/p95/max brain-tick duration (TickMetrics
// reduced form).
func (s *state) tickStats() (avg, p95, max time.Duration, n int) {
	n = len(s.tickDurations)
	if n == 0 {
		return 0, 0, 0, 0
	}
	sorted := append([]time.Duration(nil), s.tickDurations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	return total / time.Duration(n), sorted[(n*95)/100], sorted[n-1], n
}

func (s *state) botKind(b *bot) string {
	switch {
	case b.stress:
		return "stress"
	case b.botme:
		return "botme"
	case b.manual:
		return "manual"
	case b.pvp != nil:
		return "pvp"
	case b.train != nil:
		return "combat_training"
	case b.work != nil && b.work.activity != nil:
		return b.work.activity.Mode
	case b.entry != nil:
		return "ai"
	default:
		return "wander"
	}
}

func (s *state) findBot(name string) *bot {
	name = strings.ReplaceAll(name, "_", " ")
	for _, b := range s.bots {
		if strings.EqualFold(b.player.Username, name) ||
			strings.EqualFold(b.player.GetDisplayName(), name) {
			return b
		}
	}
	return nil
}

// diagnosticsLines is the per-bot snapshot (Diagnostics-
// Snapshot reduced form) for ::botinfo.
func (s *state) diagnosticsLines(b *bot) []string {
	loc := b.player.Location()
	lines := []string{fmt.Sprintf("%s @%d,%d,%d mode=%s place=%s hp=%d%% queue=%d idleIn=%d ticks",
		b.player.Username, loc.X, loc.Y, loc.Z, s.botKind(b), b.place.Name,
		int(hpRatio(b.player)*100), b.player.MovementQueue().Size(),
		max64(0, b.idleTill-s.tick))}
	if b.follow != "" {
		lines = append(lines, "following "+b.follow)
	}
	if b.pvp != nil {
		target := "none"
		if b.pvp.target != nil {
			target = b.pvp.target.Username
		}
		lines = append(lines, fmt.Sprintf("pvp profile=%s loadout=%s archetype=%s state=%s target=%s fights=%d",
			b.pvp.profile.ID, b.pvp.loadoutID, b.pvp.archetypeID, b.pvp.mode, target, b.pvp.fights))
	}
	if b.provider != nil {
		lines = append(lines, fmt.Sprintf("provider=%s/%s busy=%v pending=%d",
			b.provider.Name(), b.provider.Model(), b.busy, len(b.pending)))
	}
	if b.entry != nil && len(b.entry.Notes) > 0 {
		lines = append(lines, fmt.Sprintf("notes=%d", len(b.entry.Notes)))
	}
	return lines
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// ---- commands (RegisterBotCommands) ----

var botBehaviours = []string{"recruit", "woodcutting", "mining", "fishing", "combat_training", "pvp", "auto"}

func (s *state) registerRuntimeHooks(api *plugins.Api) {
	api.RegisterCommand("bot", s.botCommand, game.RightsDeveloper, "Manage player bots")
	api.RegisterCommand("botme", s.botmeCommand, game.RightsAdministrator, "Control yourself as a bot")
	api.RegisterCommand("bh", s.bhCommand, game.RightsAdministrator, "Set bot behaviour")
	api.RegisterCommand("botname", s.botnameCommand, game.RightsDeveloper, "Rename a bot's display name")
	api.RegisterCommand("botinfo", s.botinfoCommand, game.RightsDeveloper, "Inspect a bot's brain")
	api.RegisterCommand("bothotspots", s.bothotspotsCommand, game.RightsAdministrator, "Show bot hotspot counts")
	api.RegisterCommand("botstatus", s.botstatusCommand, game.RightsAdministrator, "Show bot runtime status")
	api.OnPlayerDeathItemDrop(s.onBotDeathItemDrop)
	api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.deathPlans, event.Victim)
	})
}

// spawnCommandBot creates one bot at loc with a behaviour.
func (s *state) spawnCommandBot(owner *game.Player, behaviour string) *bot {
	if s.spawn == nil {
		return nil
	}
	loc := owner.Location()
	name := BotName(s.config(), 3000+len(s.bots)+s.spawned+s.pvpSpawned)
	p := s.spawn(name, loc)
	if p == nil {
		return nil
	}
	p.IsBot = true
	b := &bot{player: p, place: Place{ID: "command", Name: "here", X: loc.X, Y: loc.Y}, idleTill: s.tick}
	s.bots = append(s.bots, b)
	s.assignBehaviour(b, owner, behaviour)
	return b
}

// assignBehaviour switches a bot's brain mode (::bot/::bh).
func (s *state) assignBehaviour(b *bot, owner *game.Player, behaviour string) string {
	b.manual = false
	b.follow = ""
	loc := b.player.Location()
	site := &Site{ID: "command", Enabled: true, X: loc.X, Y: loc.Y,
		SwitchMinutes: [2]int{15, 25},
		Bots:          map[string]int{"woodcutting": 1, "mining": 1, "fishing": 1}}
	switch behaviour {
	case "recruit", "follow", "follow_owner":
		b.work, b.train, b.pvp = nil, nil, nil
		if owner != nil {
			b.follow = owner.Username
			b.player.SetAttribute("playerbots:recruit-owner", owner.Username)
		}
		return "recruit"
	case "woodcutting", "mining", "fishing":
		b.train, b.pvp = nil, nil
		s.assignWork(b, site, behaviour)
		return behaviour
	case "combat_training":
		b.work, b.pvp = nil, nil
		s.assignTrain(b, site)
		return behaviour
	case "pvp":
		b.work, b.train = nil, nil
		hotspots := s.sitesConfig().Hotspots
		if len(hotspots) == 0 {
			return ""
		}
		h := &hotspots[0]
		for i := range hotspots {
			if chebyshev(loc, game.Location{X: hotspots[i].X, Y: hotspots[i].Y}) <
				chebyshev(loc, game.Location{X: h.X, Y: h.Y}) {
				h = &hotspots[i]
			}
		}
		b.place = Place{ID: h.ID, Name: h.ID, X: h.X, Y: h.Y}
		s.assignPvp(b, h)
		return "pvp"
	case "auto":
		modes := []string{"woodcutting", "mining", "fishing", "combat_training"}
		return s.assignBehaviour(b, owner, modes[int(s.rand()*float64(len(modes)))%len(modes)])
	}
	return ""
}

func (s *state) botCommand(event *game.CommandEvent) bool {
	behaviour := "recruit"
	if len(event.Parts) > 1 {
		behaviour = strings.ToLower(event.Parts[1])
	}
	if !contains(botBehaviours, behaviour) && behaviour != "follow" {
		event.Player.SendMessage("Usage: ::bot [" + strings.Join(botBehaviours, "|") + "] (default recruit)")
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTask()
	b := s.spawnCommandBot(event.Player, behaviour)
	if b == nil {
		event.Player.SendMessage("Unable to spawn a bot right now.")
		return true
	}
	if behaviour == "recruit" || behaviour == "follow" {
		event.Player.SendMessage(b.player.Username + " is following you.")
	} else {
		event.Player.SendMessage(fmt.Sprintf("%s spawned as %s (brain).", b.player.Username, s.botKind(b)))
	}
	return true
}

func (s *state) bhCommand(event *game.CommandEvent) bool {
	if len(event.Parts) < 3 {
		event.Player.SendMessage("Usage: ::bh <username> <" + strings.Join(botBehaviours, "|") + "|manual>")
		return true
	}
	behaviour := strings.ToLower(event.Parts[2])
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.findBot(event.Parts[1])
	if b == nil {
		event.Player.SendMessage("bh: player not found: " + event.Parts[1])
		return true
	}
	if behaviour == "manual" {
		b.manual = true
		b.follow = ""
		event.Player.SendMessage(fmt.Sprintf("bh: %s -> manual", b.player.Username))
		return true
	}
	if !contains(botBehaviours, behaviour) {
		event.Player.SendMessage("Unknown behaviour. Supported: " + strings.Join(botBehaviours, "|") + "|manual")
		return true
	}
	assigned := s.assignBehaviour(b, event.Player, behaviour)
	if assigned == "" {
		event.Player.SendMessage("bh: failed to switch " + b.player.Username + " to " + behaviour)
		return true
	}
	event.Player.SendMessage(fmt.Sprintf("bh: %s -> %s", b.player.Username, assigned))
	return true
}

func (s *state) botmeCommand(event *game.CommandEvent) bool {
	mode := "toggle"
	if len(event.Parts) > 1 {
		mode = strings.ToLower(event.Parts[1])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing := s.findBot(event.Player.Username)
	if existing != nil && !existing.botme {
		existing = nil
	}
	if mode == "status" {
		state := "disabled"
		if existing != nil {
			state = "enabled"
		}
		event.Player.SendMessage("botme: " + state)
		return true
	}
	enable := mode == "on" || mode == "start" || (mode == "toggle" && existing == nil)
	if enable {
		if existing != nil {
			event.Player.SendMessage("botme: already enabled.")
			return true
		}
		loc := event.Player.Location()
		s.bots = append(s.bots, &bot{player: event.Player, botme: true,
			place: Place{ID: "botme", Name: "here", X: loc.X, Y: loc.Y}, idleTill: s.tick})
		s.ensureTask()
		event.Player.SendMessage("botme enabled: your character is running PlayerBots behavior.")
		return true
	}
	if mode == "off" || mode == "stop" || mode == "toggle" {
		if existing == nil {
			event.Player.SendMessage("botme: already disabled.")
			return true
		}
		for i, b := range s.bots {
			if b == existing {
				s.bots = append(s.bots[:i], s.bots[i+1:]...)
				break
			}
		}
		event.Player.SendMessage("botme disabled: your character is no longer bot-driven.")
		return true
	}
	event.Player.SendMessage("Usage: ::botme [on|off|toggle|status]")
	return true
}

func (s *state) botnameCommand(event *game.CommandEvent) bool {
	if len(event.Parts) < 3 {
		event.Player.SendMessage("Usage: ::botname <current name> <new name>")
		return true
	}
	name := strings.ReplaceAll(event.Parts[2], "_", " ")
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.findBot(event.Parts[1])
	if b == nil || !b.player.IsBot {
		event.Player.SendMessage("botname: no bot " + event.Parts[1])
		return true
	}
	if len(name) < 1 || len(name) > 12 {
		event.Player.SendMessage("That name is not available. Usage: ::botname <current name> <new name>")
		return true
	}
	for _, other := range s.bots {
		if other != b && strings.EqualFold(other.player.GetDisplayName(), name) {
			event.Player.SendMessage("That name is not available.")
			return true
		}
	}
	b.player.DisplayName = name
	event.Player.SendMessage(fmt.Sprintf("%s is now shown as %s.", b.player.Username, name))
	return true
}

func (s *state) botinfoCommand(event *game.CommandEvent) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b *bot
	if len(event.Parts) > 1 {
		b = s.findBot(event.Parts[1])
	} else if len(s.bots) > 0 {
		b = s.bots[0]
	}
	if b == nil {
		name := ""
		if len(event.Parts) > 1 {
			name = event.Parts[1]
		}
		event.Player.SendMessage("botinfo: no bot " + name)
		return true
	}
	for _, line := range s.diagnosticsLines(b) {
		event.Player.SendMessage(line)
	}
	return true
}

func (s *state) bothotspotsCommand(event *game.CommandEvent) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	hotspots := map[string]int{}
	loadouts := map[string]int{}
	profiles := map[string]int{}
	for _, b := range s.bots {
		if b.pvp == nil {
			continue
		}
		hotspotID := "none"
		if b.pvp.hotspot != nil {
			hotspotID = b.pvp.hotspot.ID
		}
		hotspots[hotspotID]++
		loadouts[b.pvp.loadoutID]++
		profiles[b.pvp.profile.ID]++
	}
	format := func(m map[string]int) string {
		if len(m) == 0 {
			return "none"
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s:%d", k, m[k])
		}
		return strings.Join(parts, ", ")
	}
	event.Player.SendMessage("hotspots " + format(hotspots))
	event.Player.SendMessage("loadouts " + format(loadouts))
	event.Player.SendMessage("profiles " + format(profiles))
	return true
}

func (s *state) botstatusCommand(event *game.CommandEvent) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	kinds := map[string]int{}
	for _, b := range s.bots {
		kinds[s.botKind(b)]++
	}
	avg, p95, max, n := s.tickStats()
	event.Player.SendMessage(fmt.Sprintf("bots=%d kinds=%v providers=%d stress=%d/%d",
		len(s.bots), kinds, len(s.provider), s.stressSpawned, s.stressWant))
	event.Player.SendMessage(fmt.Sprintf("brain tick avg=%s p95=%s max=%s over %d ticks (budget %d steps/tick, far bots every 4th)",
		avg.Round(time.Microsecond), p95.Round(time.Microsecond), max.Round(time.Microsecond), n, botStepBudget))
	return true
}

// ---- death loot (DeathLoot.PlayerBots.js) ----

var profileBloodMoney = map[string]int{
	"novice": 75, "standard": 150, "veteran": 300, "elite": 500,
}

// onBotDeathItemDrop suppresses default Wilderness bot
// drops unless an eligible real killer earns them.
func (s *state) onBotDeathItemDrop(event *plugins.PlayerDeathItemDropEvent) {
	victim := event.Player
	if victim == nil || !victim.IsBot {
		return
	}
	wild := s.wilderness()
	if wild == nil || !wild.IsInLocation(victim.Location()) {
		return // other areas use normal server deaths
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deathPlans == nil {
		s.deathPlans = map[*game.Player]bool{}
	}
	eligible, planned := s.deathPlans[victim]
	if !planned {
		killer := event.Killer
		eligible = killer != nil && !killer.IsBot &&
			wild.IsInLocation(killer.Location()) &&
			victim.GetAttribute("playerbots:recruit-owner") != killer.Username
		s.deathPlans[victim] = eligible
		if eligible {
			s.payBloodMoney(killer, victim)
		}
	}
	if eligible && event.DropEligible {
		return // default floor drop stands for the killer
	}
	event.Handled = true
	event.SuppressDefaultDrop = true
}

// payBloodMoney pays the profile reward once per death,
// only under the env opt-in (upstream PvP-preset gate).
func (s *state) payBloodMoney(killer, victim *game.Player) {
	if s.getenv("BOT_DEATH_BLOOD_MONEY") != "1" {
		return
	}
	profile := "standard"
	if b := s.botByPlayer(victim); b != nil && b.pvp != nil && b.pvp.profile.ID != "" {
		profile = b.pvp.profile.ID
	}
	amount := profileBloodMoney[profile]
	if amount <= 0 {
		return
	}
	inv := killer.Inventory()
	if inv.Contains(game.BloodMoneyItemID) || inv.GetFreeSlots() > 0 {
		inv.Adds(game.BloodMoneyItemID, amount)
		killer.SendMessage(fmt.Sprintf("You've received %d blood money for that kill!", amount))
	}
}

// ---- stress bots (StressTestBots.plugin.js) ----

var (
	stressChatMessages = []string{
		"Anyone want to fight?", "Good luck!", "Nice gear.",
		"Selling loot!", "Buying supplies.", "What are you training?",
		"Anyone doing Castle Wars?", "That was close.",
		"Need food.", "Back in a minute.",
	}
	stressEmotes = []int{855, 856, 858, 857, 863, 862, 864, 861, 866, 865}
)

// stressBotCount parses STRESS_TEST_BOT_COUNT (cap 2000).
func stressBotCount(getenv func(string) string) int {
	if getenv == nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(getenv("STRESS_TEST_BOT_COUNT")))
	if err != nil || n <= 0 {
		return 0
	}
	if n > 2000 {
		n = 2000
	}
	return n
}

// spawnStressBatch spawns up to 10 stress bots per tick at
// the Grand Exchange bounds (upstream batch pacing).
func (s *state) spawnStressBatch() {
	if s.spawn == nil || s.stressSpawned >= s.stressWant {
		return
	}
	for i := 0; i < 10 && s.stressSpawned < s.stressWant; i++ {
		s.stressSpawned++
		loc := game.Location{
			X: 3152 + int(s.rand()*25), Y: 3476 + int(s.rand()*25), Z: 0}
		p := s.spawn(fmt.Sprintf("StressBot%d", s.stressSpawned), loc)
		if p == nil {
			continue
		}
		p.IsBot = true
		s.bots = append(s.bots, &bot{
			player: p, stress: true,
			place:     Place{ID: "grand_exchange", Name: "Grand Exchange", X: 3164, Y: 3486},
			idleTill:  s.tick + int64(s.rand()*10),
			nextChat:  s.tick + 14 + int64(s.rand()*27),
			nextEmote: s.tick + 20 + int64(s.rand()*41),
		})
	}
	if s.stressSpawned >= s.stressWant {
		s.log("playerbots: stress-test bots spawned: %d", s.stressSpawned)
	}
}

// stepStress wanders within GE bounds, chats and emotes on
// upstream delay ranges. Called from stepBot.
func (s *state) stepStress(b *bot) {
	if s.tick >= b.nextChat {
		b.player.ForceChat(stressChatMessages[int(s.rand()*float64(len(stressChatMessages)))%len(stressChatMessages)])
		b.nextChat = s.tick + 14 + int64(s.rand()*27)
	}
	if s.tick >= b.nextEmote {
		b.player.PerformAnimation(stressEmotes[int(s.rand()*float64(len(stressEmotes)))%len(stressEmotes)], 0)
		b.nextEmote = s.tick + 20 + int64(s.rand()*41)
	}
	if s.tick < b.idleTill {
		return
	}
	dest := game.Location{X: 3152 + int(s.rand()*25), Y: 3476 + int(s.rand()*25), Z: 0}
	b.player.MovementQueue().RequestWalk(dest, nil)
	b.idleTill = s.tick + 6 + int64(s.rand()*18)
}
