package grandexchange

import (
	"strings"
	"testing"
)

// Phase 247: Grand Exchange scoreboard.

func TestExchangeScoreboard247(t *testing.T) {
	s := newState()
	s.membersWorld = true
	p := newGETestPlayer()
	board := s.exchangeScoreboard247(p)
	if board["trades"] != int64(0) || board["historyLimit"] != historyLimit ||
		board["slotsTotal"] != 8 || board["slotsFree"] != 8 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Unfinished/aborted offers count nothing.
	if s.recordHistory(p, &offer{ItemID: testWhip, Quantity: 1}) {
		t.Fatal("recordHistory unfinished = true")
	}
	if s.recordHistory(p, &offer{ItemID: testWhip, Quantity: 1,
		Finished: true, Aborted: true}) {
		t.Fatal("recordHistory aborted = true")
	}
	if board = s.exchangeScoreboard247(p); board["trades"] != int64(0) {
		t.Fatalf("refused counted: %v", board)
	}
	// One taxed sell + one buy count lifetime; a repeat
	// record of the same offer counts nothing more.
	sell := &offer{Sell: true, ItemID: testWhip, Quantity: 2,
		Price: 10_000, Finished: true, CompletedAt: 123,
		Traded: int64Ptr(20_000)}
	if !s.recordHistory(p, sell) || s.recordHistory(p, sell) {
		t.Fatal("recordHistory sell/repeat mismatch")
	}
	buy := &offer{ItemID: testPriced, Quantity: 3, Finished: true,
		Total: 300, CompletedAt: 456}
	if !s.recordHistory(p, buy) {
		t.Fatal("recordHistory buy = false")
	}
	s.completedOffers(p)[0] = &offer{ItemID: testWhip, Quantity: 1}
	s.completedOffers(p)[1] = sell
	s.completedOffers(p)[2] = &offer{ItemID: testWhip, Quantity: 1,
		Finished: true, Aborted: true}
	board = s.exchangeScoreboard247(p)
	if board["trades"] != int64(2) || board["buys"] != int64(1) ||
		board["sells"] != int64(1) || board["buyQuantity"] != int64(3) ||
		board["sellQuantity"] != int64(2) ||
		board["buyTotal"] != int64(300) ||
		board["sellTotal"] != int64(20_000) ||
		board["taxPaid"] != int64(400) ||
		board["historyEntries"] != 2 ||
		board["activeOffers"] != 1 || board["finishedOffers"] != 1 ||
		board["abortedOffers"] != 1 || board["slotsFree"] != 5 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.exchangeScoreboardLine247(p)
	if !strings.Contains(line, "2 trade(s) lifetime") ||
		!strings.Contains(line, "20,000 coin(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.exchangeScoreboard247(nil); board["trades"] != int64(0) {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
