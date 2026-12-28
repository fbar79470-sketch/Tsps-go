package playerbots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

func testState(t *testing.T) *state {
	t.Helper()
	s := &state{
		limiter:    &callLimiter{now: time.Now},
		rand:       func() float64 { return 0.5 },
		now:        time.Now,
		getenv:     func(string) string { return "" },
		cfg:        DefaultConfig(),
		rosterFile: filepath.Join(t.TempDir(), "ai-bots.json"),
	}
	s.cfg.Enabled = true
	s.cfgRead = true
	return s
}

func TestRosterPersonaNotesPersist(t *testing.T) {
	s := testState(t)
	e := s.rosterEnsure("Dave42", 0)
	if e.Persona == "" {
		t.Fatal("persona not rolled")
	}
	persona := e.Persona
	for i := 0; i < 15; i++ {
		if !s.rememberNote("Dave42", "note") {
			t.Fatal("remember failed")
		}
	}
	if len(e.Notes) != maxNotes {
		t.Fatalf("notes = %d, want cap %d", len(e.Notes), maxNotes)
	}
	e.Location = &rosterLocation{X: 3222, Y: 3218}
	s.rosterDirty = true
	s.saveRoster()
	if _, err := os.Stat(s.rosterFile); err != nil {
		t.Fatal(err)
	}
	s2 := testState(t)
	s2.rosterFile = s.rosterFile
	e2 := s2.rosterEnsure("Dave42", 0)
	if e2.Persona != persona || len(e2.Notes) != maxNotes || e2.Location == nil || e2.Location.X != 3222 {
		t.Fatalf("reloaded entry = %+v", e2)
	}
}

func TestValidateCallCleansAndDrops(t *testing.T) {
	c, ok := validateCall(ToolCall{Name: "say", Input: map[string]any{"text": "  <hi>   there "}})
	if !ok || c.Input["text"] != "hi there" {
		t.Fatalf("say = %+v %v", c, ok)
	}
	if _, ok := validateCall(ToolCall{Name: "nuke", Input: map[string]any{}}); ok {
		t.Fatal("unknown tool accepted")
	}
	if _, ok := validateCall(ToolCall{Name: "start_activity", Input: map[string]any{"activity": "bossing", "place": "here"}}); ok {
		t.Fatal("unknown activity accepted")
	}
	c, ok = validateCall(ToolCall{Name: "trade_offer", Input: map[string]any{"items": []any{
		map[string]any{"item": "Coins", "amount": float64(500)},
		map[string]any{"item": "", "amount": float64(1)},
	}}})
	if !ok || len(c.Input["items"].([]map[string]any)) != 1 {
		t.Fatalf("trade_offer = %+v %v", c, ok)
	}
}

type fakeDefs struct{}

func (fakeDefs) IsStackable(id int) bool      { return id == 995 || id == game.BloodMoneyItemID }
func (fakeDefs) IsNoted(id int) bool          { return false }
func (fakeDefs) WeightGrams(id int) int       { return 0 }
func (fakeDefs) EquipmentSlot(id int) int     { return -1 }
func (fakeDefs) IsDoubleHanded(id int) bool   { return false }
func (fakeDefs) Requirements(id int) []int    { return nil }
func (fakeDefs) CombatRequirement(id int) int { return 0 }
func (fakeDefs) IsTradeable(id int) bool      { return true }
func (fakeDefs) IsSellable(id int) bool       { return true }
func (fakeDefs) IsDropable(id int) bool       { return true }
func (fakeDefs) UnNote(id int) int            { return id }
func (fakeDefs) PlaceholderID(id int) int     { return -1 }
func (fakeDefs) ItemName(id int) string {
	if id == 995 {
		return "Coins"
	}
	return ""
}
func (fakeDefs) GrandExchangeValue(id int) int {
	if id == 995 {
		return 1
	}
	return 0
}

func TestGiftCapsEnforced(t *testing.T) {
	open := func(s *state, coins int) *bot {
		botP := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
		botP.IsBot = true
		human := game.NewPlayer("Human", game.Location{X: 3223, Y: 3218})
		botP.SetItemDefinitions(fakeDefs{})
		human.SetItemDefinitions(fakeDefs{})
		b := &bot{player: botP, entry: s.rosterEnsure("Dave42", 0)}
		s.bots = []*bot{b}
		s.players = func() []*game.Player { return []*game.Player{botP, human} }
		botP.Inventory().Adds(995, 50000)
		human.Trading().RequestTrade(botP)
		botP.Trading().RequestTrade(human)
		if botP.Trading().State() < game.TradeStateTradeScreen {
			t.Fatalf("trade not open, state %v", botP.Trading().State())
		}
		botP.Trading().HandleItem(995, coins, 0, botP.Inventory(), botP.Trading().Container())
		return b
	}
	// Over perTrade 10k: refused.
	s := testState(t)
	if problem := s.tradeAccept(open(s, 20000), s.cfg); problem == "" {
		t.Fatal("over-cap gift accepted")
	}
	// Over daily cap (20k already given + 6k): refused; cleared: accepted.
	s = testState(t)
	s.recordGiven("Human", 20000)
	b := open(s, 6000)
	if problem := s.tradeAccept(b, s.cfg); problem == "" {
		t.Fatal("over-daily-cap gift accepted")
	}
	s.givenToday = nil
	if problem := s.tradeAccept(b, s.cfg); problem != "" {
		t.Fatalf("within-cap accept refused: %s", problem)
	}
}

func TestReplyPrivateOnlyAfterPM(t *testing.T) {
	s := testState(t)
	botP := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	botP.IsBot = true
	human := game.NewPlayer("Human", game.Location{X: 3223, Y: 3218})
	b := &bot{player: botP, entry: s.rosterEnsure("Dave42", 0)}
	s.bots = []*bot{b}
	s.players = func() []*game.Player { return []*game.Player{botP, human} }
	s.applyCall(b, ToolCall{Name: "reply_private", Input: map[string]any{"player": "Human", "text": "hi"}})
	if len(b.events) == 0 || !strings.Contains(b.events[len(b.events)-1].text, "hasn't messaged") {
		t.Fatalf("events = %+v", b.events)
	}
}

func TestFollowAndHangAround(t *testing.T) {
	s := testState(t)
	botP := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	botP.IsBot = true
	human := game.NewPlayer("Human", game.Location{X: 3230, Y: 3218})
	b := &bot{player: botP, entry: s.rosterEnsure("Dave42", 0)}
	s.bots = []*bot{b}
	s.players = func() []*game.Player { return []*game.Player{botP, human} }
	s.applyCall(b, ToolCall{Name: "follow_player", Input: map[string]any{"player": "Human"}})
	if b.follow != "Human" {
		t.Fatalf("follow = %q", b.follow)
	}
	s.stepBot(b, s.cfg) // walks toward target, no panic
	s.applyCall(b, ToolCall{Name: "hang_around", Input: map[string]any{}})
	if b.follow != "" {
		t.Fatal("hang_around did not clear follow")
	}
	s.applyCall(b, ToolCall{Name: "remember", Input: map[string]any{"note": "met Human at Lumbridge"}})
	if e := s.rosterGet("Dave42"); len(e.Notes) != 1 {
		t.Fatalf("notes = %+v", e.Notes)
	}
}

func TestLogoutWhenEmptyParksAndUnparks(t *testing.T) {
	s := testState(t)
	s.cfg.LogoutWhenEmptyMinutes = 1
	now := time.Now()
	s.now = func() time.Time { return now }
	botP := game.NewPlayer("Dave42", game.Location{X: 3222, Y: 3218})
	botP.IsBot = true
	b := &bot{player: botP, entry: s.rosterEnsure("Dave42", 0)}
	s.bots = []*bot{b}
	s.spawned = 1
	var despawned []string
	s.despawn = func(p *game.Player) { despawned = append(despawned, p.Username) }
	s.players = func() []*game.Player { return []*game.Player{botP} }
	s.presenceTick(s.cfg) // empty clock starts
	now = now.Add(2 * time.Minute)
	s.presenceTick(s.cfg) // park
	if !s.parked || len(despawned) != 1 || len(s.bots) != 0 {
		t.Fatalf("parked=%v despawned=%v bots=%d", s.parked, despawned, len(s.bots))
	}
	if e := s.rosterGet("Dave42"); e.Location == nil {
		t.Fatal("logout location not saved")
	}
	human := game.NewPlayer("Human", game.Location{X: 3222, Y: 3218})
	s.players = func() []*game.Player { return []*game.Player{human} }
	s.presenceTick(s.cfg)
	if s.parked || s.spawned != 0 {
		t.Fatalf("unpark failed parked=%v spawned=%d", s.parked, s.spawned)
	}
}

func TestConfigDepthFields(t *testing.T) {
	cfg := ReadConfig(map[string]any{
		"checkInMinutes":         []any{float64(5), float64(9)},
		"logoutWhenEmptyMinutes": float64(30),
		"gifts":                  map[string]any{"perTrade": float64(20000)},
		"disclose":               true,
	})
	if cfg.CheckInMinMinutes != 5 || cfg.CheckInMaxMinutes != 9 ||
		cfg.LogoutWhenEmptyMinutes != 30 || cfg.GiftPerTrade != 20000 ||
		cfg.GiftPerPlayerPerDay != 25000 || !cfg.Disclose {
		t.Fatalf("cfg = %+v", cfg)
	}
}
