package sidejournaldefaults

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	open     bool
	varbits  map[int]int
	mounts   [][3]int
	flags    [][4]int
	scripts  []int
	removals int
	strings  map[int]string
	hidden   map[int]bool
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbits: map[int]int{}, strings: map[int]string{}, hidden: map[int]bool{}}
}
func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(int, int)                 {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) SendVarbit(id, value int)          { s.varbits[id] = value }
func (s *fakeSender) GetVarbit(id int) int              { return s.varbits[id] }
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
}
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}
func (s *fakeSender) SendInterfaceRemoval()           { s.removals++ }
func (s *fakeSender) SendString(text string, uid int) { s.strings[uid] = text }
func (s *fakeSender) SendInterfaceDisplayState(uid int, hide bool) {
	s.hidden[uid] = hide
}
func (s *fakeSender) SendInterfacePosition(uid, x, y int) {}

func testPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", game.Location{X: 3222, Y: 3218, Z: 0})
	sess := newFakeSender()
	p.Session = sess
	return p, sess
}

func TestMountTabsAndFlags(t *testing.T) {
	p, sess := testPlayer()
	shared.mountContent(p, achievementDiaryID, 2)
	if len(sess.mounts) != 1 || sess.mounts[0] != [3]int{tabContainerUID, 259, 1} {
		t.Fatalf("mounts = %v", sess.mounts)
	}
	if sess.varbits[selectedTabVarbit] != 2 {
		t.Fatal("selected tab varbit not sent")
	}
	if len(sess.flags) != 1 || sess.flags[0] != [4]int{diaryTaskboxUID, 0, 11, flagsOp1To2} {
		t.Fatalf("diary flags = %v", sess.flags)
	}
	sess.mounts, sess.flags = nil, nil
	shared.mountContent(p, characterSummaryID, 0)
	if len(sess.flags) != 4 {
		t.Fatalf("summary flags = %v", sess.flags)
	}
	if len(sess.scripts) == 0 || sess.scripts[len(sess.scripts)-1] != scriptSetTime {
		t.Fatalf("play time script not sent: %v", sess.scripts)
	}
	// Tab button + menu op + summary rows.
	if !shared.journalTabClicked(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: journalTabButtons[1]}) {
		t.Fatal("quest tab button not handled")
	}
	if sess.varbits[selectedTabVarbit] != 1 {
		t.Fatal("quest tab not selected")
	}
	if !shared.journalMenuClicked(&plugins.InterfaceActionClickEvent{Player: p, OpID: 4, HasOpID: true}) {
		t.Fatal("diary menu op not handled")
	}
	if shared.journalMenuClicked(&plugins.InterfaceActionClickEvent{Player: p, OpID: 9, HasOpID: true}) {
		t.Fatal("unknown menu op handled")
	}
	if !shared.nativeSummaryClicked(&plugins.InterfaceActionClickEvent{Player: p, Slot: rowAchievements}) {
		t.Fatal("achievements row not handled")
	}
	if shared.nativeSummaryClicked(&plugins.InterfaceActionClickEvent{Player: p, Slot: 99}) {
		t.Fatal("unknown row handled")
	}
}

func TestMountRequestedValidation(t *testing.T) {
	p, sess := testPlayer()
	bad := map[string]any{"player": p, "groupId": 70000, "tabIndex": 0}
	shared.mountRequested(bad)
	if bad["mounted"] == true || len(sess.mounts) != 0 {
		t.Fatal("invalid group mounted")
	}
	good := map[string]any{"player": p, "groupId": 399, "tabIndex": 1}
	shared.mountRequested(good)
	if good["mounted"] != true || len(sess.mounts) != 1 {
		t.Fatalf("valid mount refused: %v %v", good, sess.mounts)
	}
}

func TestPlayTime(t *testing.T) {
	p, sess := testPlayer()
	now := int64(1_000_000)
	originalNow := shared.now
	shared.now = func() int64 { return now }
	defer func() { shared.now = originalNow }()
	shared.startPlayTime(p)
	now += 90_000 // 90 seconds
	query := map[string]any{"player": p}
	shared.queryPlayTime(query)
	if query["milliseconds"] != int64(90_000) {
		t.Fatalf("milliseconds = %v", query["milliseconds"])
	}
	shared.stopPlayTime(p)
	if attributeMillis(p, playTimeAttribute) != 90_000 {
		t.Fatalf("saved play time = %d", attributeMillis(p, playTimeAttribute))
	}
	// Toggle: prompt first, choice 2 sets remind-disable.
	shared.togglePlayTime(p)
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("play time prompt not shown")
	}
	p.GetDialogueManager().HandleOption(2)
	if !attributeBool(p, playDisplayAttribute) || !attributeBool(p, playRemindAttribute) {
		t.Fatal("choice 2 did not display + remind-disable")
	}
	if sess.varbits[displayPlaytimeVar] != 1 || sess.varbits[remindDisableVarbit] != 1 {
		t.Fatalf("varbits = %v", sess.varbits)
	}
	// Toggle off never asks.
	shared.togglePlayTime(p)
	if attributeBool(p, playDisplayAttribute) {
		t.Fatal("toggle off failed")
	}
}

func TestRestoreSelectedJournal(t *testing.T) {
	p, sess := testPlayer()
	sess.varbits[selectedTabVarbit] = 2
	shared.restoreSelectedJournal(p)
	if len(sess.mounts) != 1 || sess.mounts[0][1] != achievementDiaryID {
		t.Fatalf("mounts = %v", sess.mounts)
	}
	bot, botSess := testPlayer()
	bot.IsBot = true
	shared.restoreSelectedJournal(bot)
	if len(botSess.mounts) != 0 {
		t.Fatal("bot journal restored")
	}
}
