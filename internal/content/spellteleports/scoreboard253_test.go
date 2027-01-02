package spellteleports

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeItemDefs253 struct{ names map[int]string }

func (f fakeItemDefs253) IsStackable(int) bool      { return false }
func (f fakeItemDefs253) IsNoted(int) bool          { return false }
func (f fakeItemDefs253) WeightGrams(int) int       { return 0 }
func (f fakeItemDefs253) EquipmentSlot(int) int     { return -1 }
func (f fakeItemDefs253) IsDoubleHanded(int) bool   { return false }
func (f fakeItemDefs253) Requirements(int) []int    { return nil }
func (f fakeItemDefs253) CombatRequirement(int) int { return 0 }
func (f fakeItemDefs253) IsTradeable(int) bool      { return false }
func (f fakeItemDefs253) IsSellable(int) bool       { return false }
func (f fakeItemDefs253) IsDropable(int) bool       { return false }
func (f fakeItemDefs253) UnNote(id int) int         { return id }
func (f fakeItemDefs253) PlaceholderID(int) int     { return -1 }
func (f fakeItemDefs253) ItemName(id int) string    { return f.names[id] }

// Phase 253: broken/refused tablets and shown/confirmed/
// declined Wilderness warnings count lifetime; tablets
// held and warnings still on read live.
func TestSpellTeleportScoreboard253(t *testing.T) {
	hub := loadHub(t)
	hub.SetItemResolver(func(id int) (string, bool) {
		if id == 8007 {
			return "Varrock teleport", false
		}
		return "", false
	})
	hub.SetItemActionsResolver(func(id int) []string {
		if id == 8007 {
			return []string{"Break", "", "", "", "Drop"}
		}
		return nil
	})
	tm := game.NewTaskManager()
	game.SetTeleportTaskSubmit(tm.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })

	p := newTestPlayer("alice")
	p.EmitCustomEvent = hub.EmitCustomEvent
	p.SetItemDefinitions(fakeItemDefs253{names: map[int]string{
		8007: "Varrock teleport",
	}})
	p.Skills().SetLevel(game.SkillMagic, 45)
	p.Inventory().Adds(8007, 2)
	board := shared.spellTeleportScoreboard253(p)
	if board["tabletsBroken"] != 0 || board["tabletsHeld"] != 2 ||
		board["tabletKindsHeld"] != 1 || board["warningsOn"] != 0 {
		t.Fatalf("fresh board = %v", board)
	}
	breakIt := func() bool {
		return hub.EmitItemAction(&plugins.PluginItemActionEvent{
			Player: p, ItemID: 8007, Slot: 0, ClickType: 1,
		})
	}
	if !breakIt() {
		t.Fatal("tablet break unhandled")
	}
	for cycle := int64(1); cycle <= 6; cycle++ {
		tm.Process(cycle)
	}
	board = shared.spellTeleportScoreboard253(p)
	if board["tabletsBroken"] != 1 ||
		board["lastTablet"] != "Varrock teleport" ||
		board["tabletsHeld"] != 1 {
		t.Fatalf("after break board = %v", board)
	}
	// Below the Magic level the break is refused and the
	// tablet kept; the refusal counts, the break does not.
	p.Skills().SetLevel(game.SkillMagic, 1)
	if !breakIt() {
		t.Fatal("refused break unhandled")
	}
	board = shared.spellTeleportScoreboard253(p)
	if board["tabletRefusals"] != 1 || board["tabletsBroken"] != 1 ||
		board["tabletsHeld"] != 1 {
		t.Fatalf("after refusal board = %v", board)
	}
	// Warning on: shown, then declined; still on after.
	if sess, ok := p.Session.(*fakeSession); ok {
		sess.varbits[6286] = 1 // annakarl
	}
	proceeded := 0
	req := &game.SpellTeleportConfirmRequest{
		Player:      p,
		Name:        "annakarl teleport",
		Destination: game.Location{X: 3288, Y: 3886, Z: 0},
		Proceed:     func() *game.Task { proceeded++; return nil },
	}
	hub.EmitCustomEvent(game.SpellTeleportConfirmEventName, req)
	if !req.Handled {
		t.Fatal("warning confirm unclaimed")
	}
	if !hub.MultiChatboxPrompt().HandleInterfaceActionClick(
		p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("no pick not consumed")
	}
	board = shared.spellTeleportScoreboard253(p)
	if proceeded != 0 || board["warningsShown"] != 1 ||
		board["warningsDeclined"] != 1 ||
		board["warningsConfirmed"] != 0 ||
		board["warningsOn"] != 1 {
		t.Fatalf("after warning board = %v proceeded=%d", board, proceeded)
	}
	if line := shared.spellTeleportScoreboardLine253(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := shared.spellTeleportScoreboard253(nil); nilBoard["tabletsBroken"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}
