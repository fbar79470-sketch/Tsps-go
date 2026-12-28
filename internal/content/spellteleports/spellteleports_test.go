package spellteleports

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeSession is a minimal DialogueSender for the prompt
// tests (the ladders fakeSession precedent), plus the
// VarbitReader the warning check reads and a message
// recorder.
type fakeSession struct {
	game.SessionPort
	chatboxID int
	varbits   map[int]int
	messages  []string
}

func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendDestination(x, y int)                       {}
func (s *fakeSession) SendVarp(id, value int)                         {}
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(string, int)                         {}
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)             {}
func (s *fakeSession) SendInterfaceScript(int)                        {}
func (s *fakeSession) SendInterfaceRemoval()                          { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }
func (s *fakeSession) SendGameMessage(message string)                 { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = map[int]int{}
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }

func newTestPlayer(name string) *game.Player {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.Session = &fakeSession{chatboxID: -1, varbits: map[int]int{}}
	p.GetCombat()
	return p
}

// loadHub loads the plugin on a hub with a real prompt
// registry (the ladders loadHub precedent) and restores
// the shared blocked checker when the test ends.
func loadHub(t *testing.T) *plugins.Hub {
	t.Helper()
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{})
	hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	hub.Load()
	if len(hub.Loaded()) != 1 {
		t.Fatalf("loaded = %v, want [SpellTeleports]", hub.Loaded())
	}
	t.Cleanup(func() { SetBlockedChecker(nil) })
	return hub
}

func withinRadius(t *testing.T, got, centre game.Location, radius int) {
	t.Helper()
	dx := got.X - centre.X
	if dx < 0 {
		dx = -dx
	}
	dy := got.Y - centre.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > radius || dy > radius || got.Z != centre.Z {
		t.Errorf("landing %v is outside radius %d of %v", got, radius, centre)
	}
}

func TestLandingTileBounds(t *testing.T) {
	centre := game.Location{X: 3213, Y: 3424, Z: 0}
	// Open ground: any tile of the 5x5.
	for i := 0; i < 25; i++ {
		withinRadius(t, shared.landing(centre), centre, LandingRadius)
	}
	// Everything blocked: the centre.
	SetBlockedChecker(func(game.Location) bool { return true })
	if got := shared.landing(centre); got != centre {
		t.Errorf("fully-blocked landing = %v, want the centre %v", got, centre)
	}
	// All but one tile blocked: that tile.
	only := game.Location{X: 3215, Y: 3422, Z: 0}
	SetBlockedChecker(func(loc game.Location) bool { return loc != only })
	if got := shared.landing(centre); got != only {
		t.Errorf("one-free-tile landing = %v, want %v", got, only)
	}
	SetBlockedChecker(nil)
	// The fixed landings keep their one tile.
	if got := shared.landing(game.Location{X: 2549, Y: 3112, Z: 2}); got != (game.Location{X: 2549, Y: 3112, Z: 2}) {
		t.Errorf("watchtower landing = %v, want the exact tile", got)
	}
	if got := shared.landing(game.Location{X: 2796, Y: 2798, Z: 0}); got != (game.Location{X: 2796, Y: 2798, Z: 0}) {
		t.Errorf("ape atoll landing = %v, want the exact tile", got)
	}
	// The RegionBlocked adapter: a nil manager reads
	// open ground; a real manager answers its clipping.
	if got := RegionBlocked(nil)(centre); got {
		t.Error("RegionBlocked(nil) blocked a tile")
	}
}

func TestLandingTileEvent(t *testing.T) {
	hub := loadHub(t)
	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent

	// A standard teleport: a tile of its 5x5.
	req := &game.SpellLandingTileRequest{Name: "varrock teleport", Tile: game.Location{X: 3213, Y: 3424, Z: 0}}
	hub.EmitCustomEvent(game.SpellLandingTileEventName, req)
	withinRadius(t, req.Tile, game.Location{X: 3213, Y: 3424, Z: 0}, LandingRadius)

	// The house, an Ancient teleport and an unknown
	// name are left as they were.
	house := &game.SpellLandingTileRequest{Name: "teleport to house", Tile: game.Location{X: 2953, Y: 3224, Z: 0}}
	hub.EmitCustomEvent(game.SpellLandingTileEventName, house)
	if house.Tile != (game.Location{X: 2953, Y: 3224, Z: 0}) {
		t.Errorf("house tile moved to %v", house.Tile)
	}
	ancient := &game.SpellLandingTileRequest{Name: "paddewwa teleport", Tile: game.Location{X: 3097, Y: 9880, Z: 0}}
	hub.EmitCustomEvent(game.SpellLandingTileEventName, ancient)
	if ancient.Tile != (game.Location{X: 3097, Y: 9880, Z: 0}) {
		t.Errorf("ancient tile moved to %v", ancient.Tile)
	}
	unknown := &game.SpellLandingTileRequest{Name: "no such spell", Tile: game.Location{X: 1, Y: 2, Z: 0}}
	hub.EmitCustomEvent(game.SpellLandingTileEventName, unknown)
	if unknown.Tile != (game.Location{X: 1, Y: 2, Z: 0}) {
		t.Errorf("unknown tile moved to %v", unknown.Tile)
	}
	// An alternate request is left alone (tablet
	// alternates are out of scope).
	alternate := &game.SpellLandingTileRequest{Name: "varrock teleport", Alternate: true, Tile: game.Location{X: 3213, Y: 3424, Z: 0}}
	hub.EmitCustomEvent(game.SpellLandingTileEventName, alternate)
	if alternate.Tile != (game.Location{X: 3213, Y: 3424, Z: 0}) {
		t.Errorf("alternate tile moved to %v", alternate.Tile)
	}
}

func TestConfirmSpellWarning(t *testing.T) {
	hub := loadHub(t)
	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent
	sess := p.Session.(*fakeSession)
	sess.varbits[6284] = 1 // dareeyak warning on

	proceeded := 0
	req := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "dareeyak teleport",
		Destination: game.Location{X: 2966, Y: 3696, Z: 0},
		Proceed:     func() *game.Task { proceeded++; return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req)
	if !req.Handled {
		t.Fatal("warning-on confirm was not claimed")
	}
	if proceeded != 0 {
		t.Fatal("proceed ran before the yes")
	}
	title, options, ok := hub.MultiChatboxPrompt().GetPending(p)
	if !ok {
		t.Fatal("no prompt pending")
	}
	if title != spellWarningTitle {
		t.Errorf("prompt title = %q, want %q", title, spellWarningTitle)
	}
	if len(options) != 2 || options[0] != spellWarningYes || options[1] != spellWarningNo {
		t.Errorf("prompt options = %v, want [%q %q]", options, spellWarningYes, spellWarningNo)
	}
	// Yes proceeds; the prompt is consumed.
	if !hub.MultiChatboxPrompt().HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("yes pick was not consumed")
	}
	if proceeded != 1 {
		t.Errorf("proceeded = %d, want 1", proceeded)
	}
}

func TestConfirmSpellWarningNo(t *testing.T) {
	hub := loadHub(t)
	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent
	sess := p.Session.(*fakeSession)
	sess.varbits[6286] = 1 // annakarl warning on

	proceeded := 0
	req := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "annakarl teleport",
		Destination: game.Location{X: 3288, Y: 3886, Z: 0},
		Proceed:     func() *game.Task { proceeded++; return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req)
	if !req.Handled {
		t.Fatal("warning-on confirm was not claimed")
	}
	if !hub.MultiChatboxPrompt().HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("no pick was not consumed")
	}
	if proceeded != 0 {
		t.Errorf("proceeded = %d after No, want 0", proceeded)
	}
}

func TestConfirmSpellNoWarning(t *testing.T) {
	hub := loadHub(t)
	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent

	// Warning varbit 0 (the fresh default): unclaimed.
	req := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "dareeyak teleport",
		Destination: game.Location{X: 2966, Y: 3696, Z: 0},
		Proceed:     func() *game.Task { return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req)
	if req.Handled {
		t.Error("warning-off confirm was claimed")
	}
	if _, _, ok := hub.MultiChatboxPrompt().GetPending(p); ok {
		t.Error("warning-off confirm showed a prompt")
	}

	// A spell with no warning row: unclaimed.
	req2 := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "varrock teleport",
		Destination: game.Location{X: 3213, Y: 3424, Z: 0},
		Proceed:     func() *game.Task { return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req2)
	if req2.Handled {
		t.Error("unwarned spell confirm was claimed")
	}

	// An already-handled request is left alone.
	req3 := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "ghorrock teleport",
		Destination: game.Location{X: 2977, Y: 3873, Z: 0},
		Handled:     true,
		Proceed:     func() *game.Task { return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req3)
	if _, _, ok := hub.MultiChatboxPrompt().GetPending(p); ok {
		t.Error("already-handled confirm showed a prompt")
	}
}

func TestWarningVarbitTable(t *testing.T) {
	// The four warning varbits, verified against the
	// rev-242 cache (see the package doc).
	want := map[string]int{
		"dareeyak teleport":     6284,
		"carrallanger teleport": 6285,
		"annakarl teleport":     6286,
		"ghorrock teleport":     6287,
	}
	if len(spellWarnings) != len(want) {
		t.Fatalf("spellWarnings = %d rows, want %d", len(spellWarnings), len(want))
	}
	for name, varbit := range want {
		w, ok := spellWarnings[name]
		if !ok || w.varbit != varbit || w.warns != 1 {
			t.Errorf("spellWarnings[%q] = %+v %v, want varbit %d warns 1", name, w, ok, varbit)
		}
	}
}

// TestBreakTeleportTablet covers breakTablet (Phase 60,
// Bug 7): "Break" on a standard teleport tablet casts
// its teleport with the TELE_TAB animation, consumes
// the tablet, and needs the Magic level; the house
// tablet lands on the spell destination when no
// Construction answerer is loaded; a non-tablet
// "Break" is not claimed.
func TestBreakTeleportTablet(t *testing.T) {
	hub := loadHub(t)
	hub.SetItemResolver(func(id int) (string, bool) {
		switch id {
		case 8007:
			return "Varrock teleport", false
		case 8013:
			return "Teleport to house", false
		case 8014:
			return "Bones to bananas", false
		}
		return "", false
	})
	hub.SetItemActionsResolver(func(id int) []string {
		switch id {
		case 8007:
			return []string{"Break", "Varrock", "Grand Exchange", "Toggle", "Drop"}
		case 8013, 8014:
			return []string{"Break", "", "", "", "Drop"}
		}
		return nil
	})
	tm := game.NewTaskManager()
	game.SetTeleportTaskSubmit(tm.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })

	breakIt := func(p *game.Player, itemID int) bool {
		return hub.EmitItemAction(&plugins.PluginItemActionEvent{
			Player: p, ItemID: itemID, Slot: 0, ClickType: 1,
		})
	}
	drive := func() {
		for cycle := int64(1); cycle <= 6; cycle++ {
			tm.Process(cycle)
		}
	}

	// Varrock tablet, Magic 45: handled, consumed,
	// lands on a tile of the Varrock 5x5.
	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent
	p.Skills().SetLevel(game.SkillMagic, 45)
	p.Inventory().Adds(8007, 1)
	if !breakIt(p, 8007) {
		t.Fatal("Break on the Varrock tablet was not handled")
	}
	if p.Inventory().Contains(8007) {
		t.Error("Varrock tablet was not consumed")
	}
	drive()
	withinRadius(t, p.Location(), game.Location{X: 3213, Y: 3424, Z: 0}, LandingRadius)

	// Varrock tablet, Magic 1: refused, kept, unmoved.
	low := newTestPlayer("bob")
	low.EmitCustomEvent = hub.EmitCustomEvent
	low.Skills().SetLevel(game.SkillMagic, 1)
	low.Inventory().Adds(8007, 1)
	start := low.Location()
	if !breakIt(low, 8007) {
		t.Fatal("Break on the Varrock tablet at Magic 1 was not handled")
	}
	if !low.Inventory().Contains(8007) {
		t.Error("Varrock tablet was consumed despite the level refusal")
	}
	if low.Location() != start {
		t.Errorf("low-Magic player moved to %v", low.Location())
	}
	if sess, ok := low.Session.(*fakeSession); ok {
		found := false
		for _, m := range sess.messages {
			if m == "You need a Magic level of 25 to cast this spell." {
				found = true
			}
		}
		if !found {
			t.Errorf("no Magic-level refusal; messages=%q", sess.messages)
		}
	}

	// House tablet with no Construction answerer:
	// handled, consumed, lands on the spell destination
	// outside the house.
	house := newTestPlayer("carol")
	house.EmitCustomEvent = hub.EmitCustomEvent
	house.Skills().SetLevel(game.SkillMagic, 45)
	house.Inventory().Adds(8013, 1)
	if !breakIt(house, 8013) {
		t.Fatal("Break on the house tablet was not handled")
	}
	if house.Inventory().Contains(8013) {
		t.Error("house tablet was not consumed")
	}
	drive()
	if house.Location() != (game.Location{X: 2953, Y: 3224, Z: 0}) {
		t.Errorf("house tablet landed at %v, want the spell destination (2953,3224,0)", house.Location())
	}

	// Bones to Bananas is not a teleport tablet:
	// unhandled, kept.
	other := newTestPlayer("dave")
	other.EmitCustomEvent = hub.EmitCustomEvent
	other.Skills().SetLevel(game.SkillMagic, 45)
	other.Inventory().Adds(8014, 1)
	if breakIt(other, 8014) {
		t.Error("Break on a non-teleport tablet was handled")
	}
	if !other.Inventory().Contains(8014) {
		t.Error("non-teleport tablet was consumed")
	}
}
