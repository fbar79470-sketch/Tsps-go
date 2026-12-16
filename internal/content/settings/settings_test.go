package settings

import (
	"testing"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
	"tsps-go/internal/protocol"
)

// recordingSession captures SendVarp calls (mirrors the dateminutes
// test double; fakes are test-only per package).
type recordingSession struct {
	open  bool
	varps [][2]int
}

func (s *recordingSession) SendPacket([]byte)                 {}
func (s *recordingSession) SendRunEnergy(int, bool, int, int) {}
func (s *recordingSession) SendDestination(int, int)          {}
func (s *recordingSession) SendVarp(id, value int) {
	s.varps = append(s.varps, [2]int{id, value})
}
func (s *recordingSession) FlushTick(int64) error { return nil }
func (s *recordingSession) Close(int, string)     { s.open = false }
func (s *recordingSession) IsOpen() bool          { return s.open }

func newTestPlayer() (*game.Player, *recordingSession) {
	p := game.NewPlayer("testplayer", game.Location{X: 3200, Y: 3200, Z: 0})
	sess := &recordingSession{open: true}
	p.Session = sess
	return p, sess
}

func click(p *game.Player, buttonID, slot int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: buttonID, Action: 1, Slot: slot, HasSlot: true,
	}
}

// Choosing a dropdown row sends varp = slot-1 and remembers it in
// settings:values, for both dropdowns.
func TestChooseAttackOptionAppliesAndPersists(t *testing.T) {
	p, sess := newTestPlayer()
	if !chooseAttackOption(click(p, protocol.AttackPriorityPlayerButtonsUID, 3),
		PlayerAttackOptionsVarp, playerAttackOptionCount) {
		t.Fatal("player slot 3 not handled")
	}
	if !chooseAttackOption(click(p, protocol.AttackPriorityNPCButtonsUID, 1),
		NPCAttackOptionsVarp, npcAttackOptionCount) {
		t.Fatal("npc slot 1 not handled")
	}
	want := [][2]int{{1107, 2}, {1306, 0}}
	if len(sess.varps) != len(want) || sess.varps[0] != want[0] || sess.varps[1] != want[1] {
		t.Errorf("varps = %v, want %v", sess.varps, want)
	}
	saved := savedSettings(p)
	if saved["varp:1107"] != 2 || saved["varp:1306"] != 0 {
		t.Errorf("settings:values = %v, want varp:1107=2 varp:1306=0", saved)
	}
}

// Out-of-range slots fall through unhandled and send nothing:
// player options are slots 1..5, npc 1..4.
func TestChooseAttackOptionRejectsOutOfRange(t *testing.T) {
	p, sess := newTestPlayer()
	for _, slot := range []int{0, 6, -1} {
		if chooseAttackOption(click(p, protocol.AttackPriorityPlayerButtonsUID, slot),
			PlayerAttackOptionsVarp, playerAttackOptionCount) {
			t.Errorf("player slot %d handled, want fall-through", slot)
		}
	}
	if chooseAttackOption(click(p, protocol.AttackPriorityNPCButtonsUID, 5),
		NPCAttackOptionsVarp, npcAttackOptionCount) {
		t.Error("npc slot 5 handled, want fall-through")
	}
	noSlot := &plugins.InterfaceActionClickEvent{Player: p, ButtonID: protocol.AttackPriorityPlayerButtonsUID}
	if chooseAttackOption(noSlot, PlayerAttackOptionsVarp, playerAttackOptionCount) {
		t.Error("slotless click handled, want fall-through")
	}
	if len(sess.varps) != 0 {
		t.Errorf("varps = %v, want none", sess.varps)
	}
}

// Login restore re-sends saved values (float64 from character JSON)
// and sends nothing when the player never chose (no non-zero
// default for rows 55/56).
func TestRestoreAttackOptions(t *testing.T) {
	p, sess := newTestPlayer()
	restoreAttackOptions(p)
	if len(sess.varps) != 0 {
		t.Fatalf("varps = %v, want none for fresh player", sess.varps)
	}
	p.SetAttribute(SettingsValuesAttribute, map[string]any{
		"varp:1107": float64(4),
		"varp:1306": float64(3),
		"varp:9999": float64(1), // other rows: full Settings port's job
	})
	restoreAttackOptions(p)
	want := [][2]int{{1107, 4}, {1306, 3}}
	if len(sess.varps) != len(want) || sess.varps[0] != want[0] || sess.varps[1] != want[1] {
		t.Errorf("varps = %v, want %v", sess.varps, want)
	}
}
