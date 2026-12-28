package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Book reader tests (phase 78, seam S4): open/turn/close
// for 392, the indexed 680 contents flow, and the
// spreads conversion. Fixtures: newHarness /
// newTestPlayer / fakeSession from runtime_test.go.

// lastStringAt is stringAt for re-sent components: the
// latest send wins.
func lastStringAt(sess *fakeSession, uid int) (string, bool) {
	for i := len(sess.strings) - 1; i >= 0; i-- {
		if sess.strings[i].uid == uid {
			return sess.strings[i].text, true
		}
	}
	return "", false
}

func TestBookPagesFromSpreads(t *testing.T) {
	pages := bookPagesFromSpreads([]BookSpread{
		{
			{{Text: "left one"}, {Picture: &BookPicture{Item: 550, Zoom: 400}}},
			{{Text: "right one"}},
		},
	})
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if pages[0].Lines[44] != "left one" || pages[0].Lines[60] != "right one" {
		t.Errorf("lines = %v, want 44/60 mapped", pages[0].Lines)
	}
	if picture := pages[0].Pictures[13]; picture.Item != 550 || picture.Zoom != 400 {
		t.Errorf("picture = %+v, want 550/400 at model 13", picture)
	}
}

func TestBookOpenTurnClose(t *testing.T) {
	h := newHarness(t)
	player, sess := newTestPlayer("reader")
	pages := bookPagesFromSpreads([]BookSpread{
		{{{Text: "page one"}}, {{Text: "page two"}}},
		{{{Text: "page three"}}, {{Text: "page four"}}},
	})
	closed := 0
	h.rt.openBook(player, "The Shield of Arrav", pages, func() { closed++ })

	if sess.varbitStat[busyVarbit] != 1 {
		t.Error("busy varbit not set on open")
	}
	if title, ok := lastStringAt(sess, (bookGroup<<16)|6); !ok || title != "The Shield of Arrav" {
		t.Errorf("title = %q/%v", title, ok)
	}
	if line, _ := lastStringAt(sess, (bookGroup<<16)|44); line != "page one" {
		t.Errorf("first line = %q", line)
	}
	if sess.varpState[bookPageVarp] != 0 {
		t.Errorf("pagepos = %d, want 0", sess.varpState[bookPageVarp])
	}
	if len(sess.interfaces) != 1 || sess.interfaces[0] != bookGroup {
		t.Errorf("interfaces = %v, want [392]", sess.interfaces)
	}
	// Previous hidden on the first spread, next shown.
	display := map[int]bool{}
	for _, state := range sess.displayStates {
		display[state.uid] = state.hide
	}
	if !display[bookPrevious] || display[bookNext] {
		t.Errorf("first-spread buttons previous-hidden=%v next-hidden=%v, want true/false",
			display[bookPrevious], display[bookNext])
	}

	// Turn forward through the hub button emit.
	click := func(button int) bool {
		return h.hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: button,
		})
	}
	if !click(bookNext) {
		t.Fatal("next click unhandled")
	}
	if line, _ := lastStringAt(sess, (bookGroup<<16)|44); line != "page three" {
		t.Errorf("after next, first line = %q, want page three", line)
	}
	if sess.varpState[bookPageVarp] != 2 {
		t.Errorf("pagepos = %d, want 2", sess.varpState[bookPageVarp])
	}
	// Next at the last spread is handled but stays.
	if !click(bookNext) {
		t.Fatal("next-at-end click unhandled")
	}
	if line, _ := lastStringAt(sess, (bookGroup<<16)|44); line != "page three" {
		t.Errorf("next-at-end moved to %q", line)
	}
	if !click(bookPrevious) {
		t.Fatal("previous click unhandled")
	}
	if line, _ := lastStringAt(sess, (bookGroup<<16)|44); line != "page one" {
		t.Errorf("after previous, first line = %q", line)
	}

	// Close: removal first, busy cleared, onClose once.
	removalsBefore := sess.removals
	if !click(bookClose) {
		t.Fatal("close click unhandled")
	}
	if sess.removals != removalsBefore+1 {
		t.Error("close did not send interface removal")
	}
	if sess.varbitStat[busyVarbit] != 0 {
		t.Error("busy varbit not cleared on close")
	}
	if closed != 1 {
		t.Fatalf("onClose ran %d times, want 1", closed)
	}
	// A second close (interface:closed after the button)
	// does not re-run onClose.
	h.hub.EmitCustomEvent(game.InterfaceClosedEventName,
		game.InterfaceClosedEvent{Player: player, InterfaceID: bookGroup})
	if closed != 1 {
		t.Fatalf("onClose ran %d times after interface:closed, want 1", closed)
	}
	// Buttons with no book open fall through.
	if click(bookNext) {
		t.Error("next with no book handled, want fall-through")
	}
}

func TestBookInterfaceClosedCloses(t *testing.T) {
	h := newHarness(t)
	player, sess := newTestPlayer("reader")
	closed := 0
	h.rt.openBook(player, "Book", bookPagesFromSpreads([]BookSpread{{{{Text: "x"}}, {}}}),
		func() { closed++ })
	h.hub.EmitCustomEvent(game.InterfaceClosedEventName,
		game.InterfaceClosedEvent{Player: player, InterfaceID: bookGroup})
	if closed != 1 || sess.varbitStat[busyVarbit] != 0 {
		t.Fatalf("closed=%d busy=%d, want 1/0", closed, sess.varbitStat[busyVarbit])
	}
	// Empty pages open nothing.
	h.rt.openBook(player, "Empty", nil, func() { closed++ })
	if h.rt.bookOf(player) != nil {
		t.Error("empty book opened")
	}
}

func TestIndexedBookContentsFlow(t *testing.T) {
	h := newHarness(t)
	player, sess := newTestPlayer("reader")
	spreads := []BookSpread{
		{{{Index: "Chapter one"}}, {{Text: "contents right"}}},
		{{{Text: "chapter text"}}, {}},
	}
	closed := 0
	h.rt.openIndexedBook(player, "Diary", spreads, func(index string) int {
		if index == "Chapter one" {
			return 1
		}
		return 0
	}, func() { closed++ })
	if len(sess.interfaces) != 1 || sess.interfaces[0] != indexedBookGroup {
		t.Fatalf("interfaces = %v, want [680]", sess.interfaces)
	}
	if entry, _ := lastStringAt(sess, indexedUID(indexedLeftIndex)); entry != "Chapter one" {
		t.Errorf("contents entry = %q", entry)
	}
	click := func(button int) bool {
		return h.hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: button,
		})
	}
	// Contents entry jumps to its spread.
	if !click(indexedUID(indexedLeftIndex)) {
		t.Fatal("contents click unhandled")
	}
	if line, _ := lastStringAt(sess, indexedUID(indexedLeftText)); line != "chapter text" {
		t.Errorf("after jump, line = %q, want chapter text", line)
	}
	// Index jump returns to the contents.
	if !click(indexedUID(indexedIndexJump)) {
		t.Fatal("index-jump click unhandled")
	}
	if entry, _ := lastStringAt(sess, indexedUID(indexedLeftIndex)); entry != "Chapter one" {
		t.Errorf("after index jump, entry = %q", entry)
	}
	// Interface removal closes it (no busy varbit leg).
	h.hub.EmitCustomEvent(game.InterfaceClosedEventName,
		game.InterfaceClosedEvent{Player: player, InterfaceID: indexedBookGroup})
	if closed != 1 {
		t.Fatalf("onClose ran %d times, want 1", closed)
	}
}
