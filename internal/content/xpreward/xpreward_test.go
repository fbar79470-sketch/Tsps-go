package xpreward

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	open     bool
	varbits  map[int]int
	varps    map[int]int
	strings  map[int]string
	removals int
	flags    [][4]int
	messages []string
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbits: map[int]int{}, varps: map[int]int{}, strings: map[int]string{}}
}
func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(id, value int)            { s.varps[id] = value }
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) SendVarbit(id, value int)          { s.varbits[id] = value }
func (s *fakeSender) SendString(text string, uid int)   { s.strings[uid] = text }
func (s *fakeSender) SendInterface(id int)              {}
func (s *fakeSender) SendInterfaceRemoval()             { s.removals++ }
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendGameMessage(text string) { s.messages = append(s.messages, text) }
func (s *fakeSender) SendTypedGameMessage(chatType int, text, from string) {
	s.messages = append(s.messages, text)
}

// fakeEnums: slot 0 -> stat 0 (Attack), slot 15 -> Herblore
// client id 15; stat bits identity; names sparse.
type fakeEnums struct{}

func (fakeEnums) GetEnumValues(id int) (cache.ParamsMap, error) {
	switch id {
	case slotToStatEnum:
		return cache.ParamsMap{1: int32(0), 16: int32(15)}, nil
	case statBitEnum:
		out := cache.ParamsMap{}
		for stat := 0; stat < 24; stat++ {
			out[stat] = int32(stat)
		}
		return out, nil
	case statNameEnum:
		return cache.ParamsMap{0: "Attack"}, nil
	}
	return cache.ParamsMap{}, nil
}

func testPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", game.Location{X: 3222, Y: 3218, Z: 0})
	sess := newFakeSender()
	p.Session = sess
	return p, sess
}

func TestOpenAndConfirm(t *testing.T) {
	setEnumSource(fakeEnums{})
	defer setEnumSource(nil)
	p, sess := testPlayer()
	p.Skills().SetMaxLevels(game.SkillAttack, 30, false)
	confirmed := -1
	request := &OpenRequest{
		Player: p, MinLevel: 30,
		OnConfirm: func(skill int, statName string) *string {
			confirmed = skill
			text := "granted " + statName
			return &text
		},
	}
	shared.open(request)
	if !request.Opened {
		t.Fatal("not opened")
	}
	if sess.varps[minLevelVarp] != 30 || sess.varps[availableVarp] == 0 {
		t.Fatalf("varps = %v", sess.varps)
	}
	if sess.varbits[busyVarbit] != 1 {
		t.Fatal("busy not set")
	}
	if sess.strings[(240<<16)|26] != defaultTitle {
		t.Fatalf("title = %q", sess.strings[(240<<16)|26])
	}
	event := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: 240 << 16, GroupID: 240, HasGroupID: true,
		ChildID: 0, HasChildID: true, Action: 0,
	}
	shared.confirm(event)
	if !event.Handled || confirmed != game.SkillAttack {
		t.Fatalf("handled=%v confirmed=%d", event.Handled, confirmed)
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("message box dialogue not started")
	}
	p.GetDialogueManager().Advance() // action entry clears busy
	if sess.varbits[busyVarbit] != 0 {
		t.Fatal("busy not cleared after message box")
	}
}

func TestConfirmLockedAndClosed(t *testing.T) {
	setEnumSource(fakeEnums{})
	defer setEnumSource(nil)
	p, sess := testPlayer()
	p.Skills().SetMaxLevels(game.SkillHerblore, 30, false)
	request := &OpenRequest{
		Player: p, MinLevel: 1,
		OnConfirm: func(skill int, statName string) *string { return nil },
	}
	shared.open(request)
	// Herblore slot 15 without Druidic Ritual: locked message,
	// pending kept.
	shared.confirm(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: 240 << 16, GroupID: 240, HasGroupID: true,
		ChildID: 0, HasChildID: true, Action: 15,
	})
	if len(sess.messages) != 1 || sess.messages[0] != "You need to complete the Druidic Ritual quest to choose that option." {
		t.Fatalf("messages = %v", sess.messages)
	}
	if shared.pending[p] == nil {
		t.Fatal("pending dropped on locked confirm")
	}
	// Close without confirming clears pending + busy.
	shared.closed(game.InterfaceClosedEvent{Player: p, InterfaceID: 240})
	if shared.pending[p] != nil || sess.varbits[busyVarbit] != 0 {
		t.Fatal("close did not clear pending/busy")
	}
	// Invalid open does nothing.
	shared.open(&OpenRequest{Player: p})
	shared.open("junk")
}
