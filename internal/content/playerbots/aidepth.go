package playerbots

// Slice 3 (Phase 127): AI depth — persona/notes roster
// persistence, follow, trade/gift rules, private messages,
// check-ins, logoutWhenEmpty. Transcribed from upstream
// ai/{Persona,Roster,Tools,Trade,Mind,Presence,Prompt}.

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Persona (Persona.PlayerBots.js, transcribed) ---

var (
	temperaments = []string{
		"laid-back and friendly", "competitive and a bit cocky",
		"goofy, likes a joke", "quiet, answers briefly",
		"a returning player who compares everything to how the game used to be",
		"patient with new players", "grumpy but harmless",
		"chatty, asks people what they're up to",
	}
	chatStyles = []string{
		"types in all lowercase", "says lol and ngl a lot",
		"barely uses punctuation", "makes the odd typo",
		"keeps replies very short", "uses OSRS slang (gz, ty, np, wc, ez)",
	}
	focuses = []string{
		"mostly into skilling", "mostly into combat",
		"trying to make money", "mostly here to hang out and chat",
		"levelling everything evenly",
	}
)

// RollPersona rolls one bot's persona (rollPersona).
func RollPersona(r *rand.Rand) string {
	pick := func(list []string) string { return list[r.Intn(len(list))] }
	first, second := pick(chatStyles), pick(chatStyles)
	style := first
	if second != first {
		style = first + ", " + second
	}
	return fmt.Sprintf("%s; %s; %s.", pick(temperaments), style, pick(focuses))
}

// --- Roster (Roster.PlayerBots.js) ---

const (
	maxNotes      = 12
	maxNoteLength = 120
	rosterFile    = "data/saves/ai-bots.json"
)

type rosterLocation struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

type rosterEntry struct {
	Name      string          `json:"name"`
	Persona   string          `json:"persona"`
	Provider  string          `json:"provider,omitempty"`
	Model     string          `json:"model,omitempty"`
	Notes     []string        `json:"notes"`
	Location  *rosterLocation `json:"location"`
	Progress  *botProgress    `json:"progress,omitempty"`
	CreatedAt string          `json:"createdAt"`
}

func (s *state) rosterPath() string {
	if s.rosterFile != "" {
		return s.rosterFile
	}
	return rosterFile
}

func (s *state) loadRoster() {
	if s.rosterLoaded {
		return
	}
	s.rosterLoaded = true
	data, err := os.ReadFile(s.rosterPath())
	if err != nil {
		if !os.IsNotExist(err) {
			s.log("playerbots: could not read roster %s: %v", s.rosterPath(), err)
		}
		return
	}
	var raw struct {
		Bots []rosterEntry `json:"bots"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		s.log("playerbots: could not parse roster %s; starting new: %v", s.rosterPath(), err)
		return
	}
	for _, e := range raw.Bots {
		if e.Name != "" {
			s.roster = append(s.roster, e)
		}
	}
}

func (s *state) rosterGet(name string) *rosterEntry {
	s.loadRoster()
	for i := range s.roster {
		if strings.EqualFold(s.roster[i].Name, name) {
			return &s.roster[i]
		}
	}
	return nil
}

// rosterEnsure returns the bot's entry, creating + persisting
// one (persona rolled once) on first sight.
func (s *state) rosterEnsure(name string, index int) *rosterEntry {
	if e := s.rosterGet(name); e != nil {
		return e
	}
	r := rand.New(rand.NewSource(int64(127000 + index*104729)))
	s.roster = append(s.roster, rosterEntry{
		Name: name, Persona: RollPersona(r), Notes: []string{},
		CreatedAt: s.now().UTC().Format(time.RFC3339),
	})
	s.rosterDirty = true
	return &s.roster[len(s.roster)-1]
}

// rememberNote appends a note, dropping oldest past the cap.
func (s *state) rememberNote(name, note string) bool {
	e := s.rosterGet(name)
	text := cleanText(note, maxNoteLength)
	if e == nil || text == "" {
		return false
	}
	e.Notes = append(e.Notes, text)
	if len(e.Notes) > maxNotes {
		e.Notes = e.Notes[len(e.Notes)-maxNotes:]
	}
	s.rosterDirty = true
	return true
}

func (s *state) saveRoster() {
	if !s.rosterDirty {
		return
	}
	s.rosterDirty = false
	path := s.rosterPath()
	data, err := json.MarshalIndent(map[string]any{"bots": s.roster}, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.log("playerbots: roster mkdir: %v", err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		s.log("playerbots: roster write: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		s.log("playerbots: roster rename: %v", err)
	}
}

// --- Tool validation (Tools.PlayerBots.js validateCall) ---

var spaceRun = regexp.MustCompile(`\s+`)

func cleanText(v string, max int) string {
	v = strings.NewReplacer("<", "", ">", "").Replace(v)
	v = strings.TrimSpace(spaceRun.ReplaceAllString(v, " "))
	if len(v) > max {
		v = v[:max]
	}
	return v
}

var activityModes = map[string]string{
	"woodcutting": "woodcutting", "chop_trees": "woodcutting",
	"mining": "mining", "mine_rocks": "mining",
	"fishing": "fishing", "catch_fish": "fishing",
	"roam": "roam", "hang_around": "roam",
}

// validateCall cleans one model call; ok=false drops it.
func validateCall(call ToolCall) (ToolCall, bool) {
	in := call.Input
	str := func(k string) string { v, _ := in[k].(string); return v }
	switch call.Name {
	case "say":
		if t := cleanText(str("text"), 80); t != "" {
			return ToolCall{Name: "say", Input: map[string]any{"text": t}}, true
		}
	case "reply_private":
		if p, t := cleanText(str("player"), 12), cleanText(str("text"), 80); p != "" && t != "" {
			return ToolCall{Name: call.Name, Input: map[string]any{"player": p, "text": t}}, true
		}
	case "start_activity":
		act := str("activity")
		if _, ok := activityModes[act]; !ok {
			return call, false
		}
		place := str("place")
		if place == "" {
			place = "here"
		}
		if place != "here" {
			if _, ok := placeByID(place); !ok {
				return call, false
			}
		}
		return ToolCall{Name: call.Name, Input: map[string]any{"activity": act, "place": place}}, true
	case "follow_player", "trade_request":
		if p := cleanText(str("player"), 12); p != "" {
			return ToolCall{Name: call.Name, Input: map[string]any{"player": p}}, true
		}
	case "trade_offer":
		raw, _ := in["items"].([]any)
		var items []map[string]any
		for _, e := range raw {
			m, _ := e.(map[string]any)
			if m == nil {
				continue
			}
			name, _ := m["item"].(string)
			amount, ok := num(m["amount"])
			if cleanText(name, 60) == "" || !ok || amount < 1 {
				continue
			}
			items = append(items, map[string]any{"item": cleanText(name, 60), "amount": int(amount)})
			if len(items) >= 8 {
				break
			}
		}
		if len(items) > 0 {
			return ToolCall{Name: call.Name, Input: map[string]any{"items": items}}, true
		}
	case "hang_around", "trade_accept", "trade_decline":
		return ToolCall{Name: call.Name, Input: map[string]any{}}, true
	case "remember":
		if n := cleanText(str("note"), maxNoteLength); n != "" {
			return ToolCall{Name: call.Name, Input: map[string]any{"note": n}}, true
		}
	}
	return call, false
}

// --- Per-bot mind state ---

type chatLine struct {
	at      time.Time
	from    string
	text    string
	private bool
}

type tradeWatch struct {
	partner   string
	openedAt  time.Time
	agreed    string
	loss      int
	lastState game.TradeState
	changedAt time.Time
	snapshot  string
}

func (b *bot) hear(from, text string, private bool, now time.Time) {
	b.chat = append(b.chat, chatLine{at: now, from: from, text: text, private: private})
	if len(b.chat) > 16 {
		b.chat = b.chat[len(b.chat)-16:]
	}
}

func (b *bot) addEvent(text string, now time.Time) {
	b.events = append(b.events, chatLine{at: now, text: text})
	if len(b.events) > 10 {
		b.events = b.events[len(b.events)-10:]
	}
}

func (s *state) botByPlayer(p *game.Player) *bot {
	for _, b := range s.bots {
		if b.player == p {
			return b
		}
	}
	return nil
}

func (s *state) playerByName(name string) *game.Player {
	if s.players == nil {
		return nil
	}
	for _, p := range s.players() {
		if p != nil && strings.EqualFold(p.Username, name) {
			return p
		}
	}
	return nil
}

// --- Trade / gifts (Trade.PlayerBots.js) ---

var protectedTools = regexp.MustCompile(`(?i)(axe|pickaxe|fishing net|fishing rod|harpoon|lobster pot|tinderbox|hammer)$`)

type geValueSource interface{ GrandExchangeValue(id int) int }

// itemValue is GE value of one stack; coins count face value
// even without a definition source (caps must bind).
func itemValue(p *game.Player, item game.Item) int {
	id := item.ID()
	if src := p.ItemDefinitions(); src != nil {
		if un := src.UnNote(id); un > 0 {
			id = un
		}
		if ge, ok := src.(geValueSource); ok {
			if v := ge.GrandExchangeValue(id); v > 0 {
				return v * item.Amount()
			}
		}
	}
	if id == 995 {
		return item.Amount()
	}
	return 0
}

func containerValue(p *game.Player, items []game.Item) int {
	total := 0
	for _, it := range items {
		total += itemValue(p, it)
	}
	return total
}

func tradeSnapshot(p *game.Player) string {
	partner := p.Trading().Interact()
	if partner == nil {
		return ""
	}
	snap := func(items []game.Item) string {
		parts := make([]string, len(items))
		for i, it := range items {
			parts[i] = fmt.Sprintf("%dx%d", it.ID(), it.Amount())
		}
		sort.Strings(parts)
		return strings.Join(parts, ",")
	}
	return snap(p.Trading().OfferedItems()) + "|" + snap(partner.Trading().OfferedItems())
}

type givenEntry struct {
	since  time.Time
	amount int
}

func (s *state) givenSoFar(name string) int {
	e, ok := s.givenToday[strings.ToLower(name)]
	if !ok || s.now().Sub(e.since) >= 24*time.Hour {
		return 0
	}
	return e.amount
}

func (s *state) recordGiven(name string, loss int) {
	if loss <= 0 {
		return
	}
	if s.givenToday == nil {
		s.givenToday = map[string]givenEntry{}
	}
	key := strings.ToLower(name)
	e := s.givenToday[key]
	if s.now().Sub(e.since) >= 24*time.Hour {
		e = givenEntry{since: s.now()}
	}
	e.amount += loss
	s.givenToday[key] = e
}

// tradeAccept enforces gift caps before accepting; returns a
// problem note or "".
func (s *state) tradeAccept(b *bot, cfg Config) string {
	tr := b.player.Trading()
	partner := tr.Interact()
	if partner == nil || tr.State() < game.TradeStateTradeScreen {
		return "there is no open trade"
	}
	given := containerValue(b.player, tr.OfferedItems())
	received := containerValue(b.player, partner.Trading().OfferedItems())
	loss := given - received
	if loss < 0 {
		loss = 0
	}
	if loss > cfg.GiftPerTrade || s.givenSoFar(partner.Username)+loss > cfg.GiftPerPlayerPerDay {
		return fmt.Sprintf("you can't accept: you'd give away about %d more than you get, more than you'll give", loss)
	}
	if b.trade == nil {
		b.trade = &tradeWatch{partner: partner.Username, openedAt: s.now()}
	}
	b.trade.agreed = tradeSnapshot(b.player)
	b.trade.loss = loss
	tr.AcceptTrade()
	return ""
}

func (s *state) tradeOffer(b *bot, items []map[string]any) string {
	tr := b.player.Trading()
	if tr.Interact() == nil || tr.State() != game.TradeStateTradeScreen {
		return "there is no open trade"
	}
	inv := b.player.Inventory()
	var problems []string
	for _, want := range items {
		name, _ := want["item"].(string)
		amount, _ := want["amount"].(int)
		slot := -1
		var held game.Item
		for i, it := range inv.Items() {
			if it.ID() > 0 && strings.EqualFold(b.player.ItemName(it.ID()), name) {
				slot, held = i, it
				break
			}
		}
		if slot < 0 {
			problems = append(problems, "you have no "+name)
			continue
		}
		if protectedTools.MatchString(b.player.ItemName(held.ID())) {
			problems = append(problems, "you keep your "+name+", you need it")
			continue
		}
		if src := b.player.ItemDefinitions(); src != nil && !src.IsTradeable(held.ID()) {
			problems = append(problems, name+" can't be traded")
			continue
		}
		if avail := inv.GetAmount(held.ID()); amount > avail {
			amount = avail
		}
		tr.HandleItem(held.ID(), amount, slot, inv, tr.Container())
	}
	if b.trade != nil {
		b.trade.agreed = ""
	}
	return strings.Join(problems, "; ")
}

// watchTrade polls trade state each brain tick: opened,
// offer changed (settle), partner accepted, timeout,
// confirm-screen snapshot guard, closed.
func (s *state) watchTrade(b *bot, cfg Config) {
	if b.entry == nil { // scripted bot: no mind
		return
	}
	tr := b.player.Trading()
	now := s.now()
	if tr.State() >= game.TradeStateTradeScreen && tr.Interact() != nil {
		if b.trade == nil {
			b.trade = &tradeWatch{partner: tr.Interact().Username, openedAt: now,
				lastState: tr.State(), snapshot: tradeSnapshot(b.player)}
			b.addEvent(fmt.Sprintf("A trade with %s opened.", b.trade.partner), now)
			s.askModel(b, cfg, fmt.Sprintf("A trade with %s opened. Decide what to do.", b.trade.partner))
			return
		}
		if now.Sub(b.trade.openedAt) > 120*time.Second {
			b.addEvent(fmt.Sprintf("You closed the trade with %s: it took too long.", b.trade.partner), now)
			tr.CloseTrade()
			b.trade = nil
			return
		}
		if snap := tradeSnapshot(b.player); snap != b.trade.snapshot {
			b.trade.snapshot = snap
			b.trade.agreed = ""
			b.trade.changedAt = now
		} else if !b.trade.changedAt.IsZero() && now.Sub(b.trade.changedAt) >= 1500*time.Millisecond {
			b.trade.changedAt = time.Time{}
			b.addEvent(fmt.Sprintf("%s changed their offer.", b.trade.partner), now)
			s.askModel(b, cfg, fmt.Sprintf("%s changed their trade offer. Decide what to do.", b.trade.partner))
		}
		if tr.State() == game.TradeStateConfirmScreen && b.trade.agreed != "" {
			if tradeSnapshot(b.player) == b.trade.agreed {
				tr.AcceptTrade()
			} else {
				tr.CloseTrade()
			}
		}
		b.trade.lastState = tr.State()
		return
	}
	if b.trade != nil && tr.State() <= game.TradeStateRequestedTrade {
		b.addEvent(fmt.Sprintf("The trade with %s closed.", b.trade.partner), now)
		b.trade = nil
	}
}

// --- Presence: check-ins + logoutWhenEmpty ---

func (s *state) checkInDelay(cfg Config) time.Duration {
	lo, hi := cfg.CheckInMinMinutes, cfg.CheckInMaxMinutes
	if hi < lo {
		hi = lo
	}
	return time.Duration(float64(lo)+s.rand()*float64(hi-lo)) * time.Minute
}

func (s *state) anyRealPlayer() bool {
	if s.players == nil {
		return false
	}
	for _, p := range s.players() {
		if p != nil && !p.IsBot {
			return true
		}
	}
	return false
}

// presenceTick parks/unparks AI bots (Presence.PlayerBots.js).
func (s *state) presenceTick(cfg Config) {
	if cfg.LogoutWhenEmptyMinutes <= 0 || !cfg.Enabled {
		return
	}
	now := s.now()
	if s.anyRealPlayer() {
		s.emptySince = time.Time{}
		if s.parked {
			s.parked = false
			s.spawned = 0
			s.log("playerbots: unparked, AI bots returning")
		}
		return
	}
	if s.emptySince.IsZero() {
		s.emptySince = now
		return
	}
	if !s.parked && now.Sub(s.emptySince) >= time.Duration(cfg.LogoutWhenEmptyMinutes)*time.Minute {
		s.parked = true
		var keep []*bot
		for _, b := range s.bots {
			if b.entry == nil {
				keep = append(keep, b)
				continue
			}
			if e := s.rosterGet(b.player.Username); e != nil {
				loc := b.player.Location()
				e.Location = &rosterLocation{X: loc.X, Y: loc.Y, Z: loc.Z}
				s.rosterDirty = true
			}
			if s.despawn != nil {
				s.despawn(b.player)
			}
		}
		s.bots = keep
		s.saveRoster()
		s.log("playerbots: parked, AI bots logged out (world empty)")
	}
}

// SetDespawnSeam installs bot logout (cmd/server wiring).
func SetDespawnSeam(fn func(p *game.Player)) { shared.despawn = fn }

// registerDepthHooks wires PM/trade hearing (slice 3).
func (s *state) registerDepthHooks(api *plugins.Api) {
	api.OnCustomEvent("friends:private-message", func(payload any) {
		m, _ := payload.(map[string]any)
		if m == nil {
			return
		}
		sender, _ := m["sender"].(*game.Player)
		recipient, _ := m["recipient"].(*game.Player)
		text, _ := m["text"].(string)
		if sender == nil || recipient == nil || sender.IsBot || text == "" {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		b := s.botByPlayer(recipient)
		if b == nil || b.entry == nil {
			return
		}
		b.hear(sender.Username, text, true, s.now())
		s.askModel(b, s.config(), fmt.Sprintf("%s private messaged you: %q", sender.Username, text))
	})
	api.OnTradeRequest(func(event *plugins.TradeRequestEvent) {
		if event.Target == nil || event.Player == nil || event.Player.IsBot {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		b := s.botByPlayer(event.Target)
		if b == nil || b.entry == nil {
			return
		}
		b.addEvent(fmt.Sprintf("%s wants to trade with you.", event.Player.Username), s.now())
		s.askModel(b, s.config(), fmt.Sprintf("%s wants to trade with you.", event.Player.Username))
	})
	api.OnTradeCompleted(func(event *plugins.TradeCompletedEvent) {
		s.mu.Lock()
		defer s.mu.Unlock()
		b := s.botByPlayer(event.Player)
		if b == nil || b.entry == nil || event.Partner == nil {
			return
		}
		loss := containerValue(b.player, event.Given) - containerValue(b.player, event.Received)
		s.recordGiven(event.Partner.Username, loss)
		b.trade = nil
		b.addEvent(fmt.Sprintf("The trade with %s went through.", event.Partner.Username), s.now())
	})
}
