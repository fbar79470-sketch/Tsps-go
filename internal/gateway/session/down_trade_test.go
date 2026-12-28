package session

import (
	"bytes"
	"testing"

	"osrs-go-server/internal/protocol"
)

// TSPS trade payload builders, mirroring encodeTradeOpen/Party.

func downTradeTestStr(s string) []byte { return append([]byte(s), 0) }

func downTradeTestParty(offers ...[3]int) []byte {
	b := joinBytes(tspsU16(1), downTradeTestStr("partner"), []byte{0, 0, byte(len(offers))})
	for _, offer := range offers {
		b = joinBytes(b, tspsU16(offer[0]), tspsU16(offer[1]), tspsI32(offer[2]))
	}
	return b
}

func downTradeTestOpen(own, theirs [][3]int) []byte {
	return joinBytes(downTradeTestStr("session"), []byte{0}, downTradeTestStr(""),
		downTradeTestParty(own...), downTradeTestParty(theirs...))
}

type downTradeTestRig struct {
	trade   *DownTrade
	packets [][]byte
	mode    int
}

func newDownTradeTestRig() *downTradeTestRig {
	rig := &downTradeTestRig{}
	rig.trade = NewDownTrade(DownTradeOptions{
		SendTsps: func(packet []byte) { rig.packets = append(rig.packets, packet) },
		Carried: func(item int) int {
			if item == 100 {
				return 1000
			}
			return 0
		},
		OfferQuantityMode: func() int { return rig.mode },
	})
	return rig
}

func (rig *downTradeTestRig) open(t *testing.T, own [][3]int) {
	t.Helper()
	msgs, handled, err := rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeOpen, Payload: downTradeTestOpen(own, nil)})
	if err != nil || !handled {
		t.Fatalf("open: handled=%v err=%v", handled, err)
	}
	if len(msgs) != 2 {
		t.Fatalf("open: %d messages, want 2", len(msgs))
	}
	rig.packets = nil
}

// lastMove is the last TRADE_ACTION packet's fields, after replying
// to a count dialog when count is given.
func (rig *downTradeTestRig) lastMove(t *testing.T, count ...int) (action, slot, quantity, item int) {
	t.Helper()
	if len(count) > 0 && !rig.trade.Count(count[0]) {
		t.Fatalf("Count(%d) not consumed", count[0])
	}
	if len(rig.packets) == 0 {
		t.Fatal("no TRADE_ACTION sent")
	}
	packet := rig.packets[len(rig.packets)-1]
	if len(packet) != 11 || packet[0] != protocol.ClientTradeAction || packet[1] != 9 {
		t.Fatalf("TRADE_ACTION framing = % x", packet)
	}
	r := &downItemsReader{data: packet[2:]}
	action, slot, quantity, item = r.u8(), r.u16(), r.i32(), r.u16()
	return action, slot, quantity, item
}

func TestDownTradeOpenOffers(t *testing.T) {
	rig := newDownTradeTestRig()
	msgs, handled, err := rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeOpen,
		Payload: downTradeTestOpen(
			[][3]int{{0, 100, 3}, {5, 100, 300}},
			[][3]int{{1, 4151, 1}},
		),
	})
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	empty := []byte{128, 128, 0} // p1Alt1(0), p2Alt3(0)
	own := joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0, 90, 0, 28},
		[]byte{131, 229, 0},              // slot 0: 3 of item 100 (count+128, p2Alt3 101)
		repeat(empty, 4),                 // slots 1-4
		[]byte{127, 0, 0, 44, 1, 229, 0}, // slot 5: 300 (255 capped, p4Alt3 300)
		repeat(empty, 22),                // slots 6-27
	)
	theirs := joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0x80, 90, 0, 28}, // inventory 90|0x8000
		empty,
		[]byte{129, 0xb8, 0x10}, // slot 1: 1 of item 4151 (p2Alt3 4152)
		repeat(empty, 26),
	)
	checkMsgs(t, msgs,
		Message{Name: "UPDATE_INV_FULL", Payload: own},
		Message{Name: "UPDATE_INV_FULL", Payload: theirs},
	)
}

func TestDownTradeCloseAndRequest(t *testing.T) {
	rig := newDownTradeTestRig()
	rig.open(t, [][3]int{{0, 100, 3}})

	msgs, handled, err := rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeRequest, Payload: []byte{1, 2, 3}})
	if err != nil || !handled || len(msgs) != 0 {
		t.Fatalf("request: msgs=%v handled=%v err=%v", msgNames(msgs), handled, err)
	}

	// An unanswered Offer-X is forgotten on close, and the reason
	// shows as a game message.
	if _, ok := rig.trade.Button(downTradeInventorySide, 3, 100, 4); !ok {
		t.Fatal("Offer-X button not handled")
	}
	msgs, handled, err = rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeClose, Payload: downTradeTestStr("Declined.")})
	if err != nil || !handled {
		t.Fatalf("close: handled=%v err=%v", handled, err)
	}
	checkMsgs(t, msgs, Message{Name: "MESSAGE_GAME",
		Payload: joinBytes([]byte{0, 0}, downTradeTestStr("Declined."))})
	if rig.trade.Count(5) {
		t.Fatal("count after close consumed")
	}

	msgs, _, err = rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeClose, Payload: downTradeTestStr("")})
	if err != nil || len(msgs) != 0 {
		t.Fatalf("empty close: msgs=%v err=%v", msgNames(msgs), err)
	}

	if _, handled, _ := rig.trade.Handle(protocol.Packet{Opcode: 200}); handled {
		t.Fatal("unknown opcode handled")
	}
}

func TestDownTradeMalformedKeepsState(t *testing.T) {
	rig := newDownTradeTestRig()
	rig.open(t, [][3]int{{0, 100, 7}})
	_, handled, err := rig.trade.Handle(protocol.Packet{
		Opcode: protocol.ServerTradeUpdate, Payload: []byte{'x'}})
	if err == nil || !handled {
		t.Fatalf("truncated update: handled=%v err=%v", handled, err)
	}
	// Remove-All still sums the offer from before the bad packet.
	if _, ok := rig.trade.Button(downTradeOwnOffer, 0, 100, 4); !ok {
		t.Fatal("remove button not handled")
	}
	if action, _, quantity, _ := rig.lastMove(t); action != 1 || quantity != 7 {
		t.Fatalf("remove-all = action %d quantity %d, want 1/7", action, quantity)
	}
}

func TestDownTradeOfferOps(t *testing.T) {
	rig := newDownTradeTestRig()
	rig.open(t, nil)
	offer := func(op int) {
		t.Helper()
		if _, ok := rig.trade.Button(downTradeInventorySide, 3, 100, op); !ok {
			t.Fatalf("offer op %d not handled", op)
		}
	}
	rig.mode = 0
	offer(1)
	if a, s, q, i := rig.lastMove(t); a != 0 || s != 3 || q != 1 || i != 100 {
		t.Fatalf("op1 default one = %d/%d/%d/%d", a, s, q, i)
	}
	offer(2)
	if _, _, q, _ := rig.lastMove(t); q != 1 {
		t.Fatalf("Offer-1 quantity = %d", q)
	}
	offer(3)
	if _, _, q, _ := rig.lastMove(t); q != 5 {
		t.Fatalf("Offer-5 quantity = %d", q)
	}
	offer(5)
	if _, _, q, _ := rig.lastMove(t); q != 1000 {
		t.Fatalf("Offer-All quantity = %d", q)
	}

	rig.mode = 1
	offer(1)
	if _, _, q, _ := rig.lastMove(t); q != 5 {
		t.Fatalf("op1 default five quantity = %d", q)
	}
	rig.mode = 2
	offer(1)
	if _, _, q, _ := rig.lastMove(t); q != 1000 {
		t.Fatalf("op1 default all quantity = %d", q)
	}
	rig.mode = 3
	msgs, ok := rig.trade.Button(downTradeInventorySide, 3, 100, 1)
	if !ok {
		t.Fatal("op1 default X not handled")
	}
	checkMsgs(t, msgs, Message{Name: "RUNCLIENTSCRIPT", Payload: joinBytes(
		[]byte{'s', 0}, downTradeTestStr("Enter amount:"), tspsI32(108))})
	if _, _, q, _ := rig.lastMove(t, 4); q != 4 {
		t.Fatalf("op1 default X quantity = %d", q)
	}
}

func TestDownTradeOfferXAndRemoveOps(t *testing.T) {
	rig := newDownTradeTestRig()
	rig.open(t, [][3]int{{0, 100, 3}, {5, 100, 4}, {6, 101, 9}})

	msgs, ok := rig.trade.Button(downTradeInventorySide, 3, 100, 4)
	if !ok || len(msgs) != 1 || msgs[0].Name != "RUNCLIENTSCRIPT" {
		t.Fatalf("Offer-X: msgs=%v ok=%v", msgNames(msgs), ok)
	}
	if len(rig.packets) != 0 {
		t.Fatal("Offer-X offered before the amount was typed")
	}
	if _, _, q, _ := rig.lastMove(t, 7); q != 7 {
		t.Fatalf("Offer-X quantity = %d", q)
	}
	if rig.trade.Count(9) {
		t.Fatal("second count reply consumed")
	}

	remove := func(op, item int) {
		t.Helper()
		if _, ok := rig.trade.Button(downTradeOwnOffer, 0, item, op); !ok {
			t.Fatalf("remove op %d not handled", op)
		}
	}
	for op, want := range map[int]int{1: 1, 2: 5, 3: 10, 4: 7} {
		remove(op, 100)
		if a, _, q, _ := rig.lastMove(t); a != 1 || q != want {
			t.Fatalf("remove op %d = action %d quantity %d, want 1/%d", op, a, q, want)
		}
	}
	remove(4, 101)
	if _, _, q, _ := rig.lastMove(t); q != 9 {
		t.Fatalf("remove-all other item quantity = %d", q)
	}
	msgs, ok = rig.trade.Button(downTradeOwnOffer, 0, 100, 5)
	if !ok || len(msgs) != 1 {
		t.Fatalf("Remove-X: msgs=%v ok=%v", msgNames(msgs), ok)
	}
	if _, _, q, _ := rig.lastMove(t, 2); q != 2 {
		t.Fatalf("Remove-X quantity = %d", q)
	}
}

func TestDownTradeButtons(t *testing.T) {
	rig := newDownTradeTestRig()
	rig.open(t, nil)
	for combinedID, wantAction := range map[int]int{
		downTradeOfferAccept:    2,
		downTradeOfferDecline:   3,
		downTradeConfirmDecline: 3,
		downTradeConfirmClose:   3,
		downTradeConfirmAccept:  4,
	} {
		if _, ok := rig.trade.Button(combinedID, 0, 0, 1); !ok {
			t.Fatalf("button %#x not handled", combinedID)
		}
		want := []byte{protocol.ClientTradeAction, 9, byte(wantAction),
			0, 0, 0, 0, 0, 0, 0xff, 0xff}
		if got := rig.packets[len(rig.packets)-1]; !bytes.Equal(got, want) {
			t.Fatalf("button %#x packet = % x, want % x", combinedID, got, want)
		}
	}
	// An op the grid has no label for is claimed but offers nothing;
	// another component is not a trade button at all.
	before := len(rig.packets)
	if _, ok := rig.trade.Button(downTradeInventorySide, 0, 100, 9); !ok {
		t.Fatal("inventory side op 9 not handled")
	}
	if len(rig.packets) != before {
		t.Fatal("op 9 sent a move")
	}
	if _, ok := rig.trade.Button(335<<16|26, 0, 100, 1); ok {
		t.Fatal("non-trade component handled")
	}
}

func TestDownTradeNilHooksFailClosed(t *testing.T) {
	var packets [][]byte
	trade := NewDownTrade(DownTradeOptions{
		SendTsps: func(packet []byte) { packets = append(packets, packet) },
	})
	// No Carried hook: Offer-All carries nothing and sends no move.
	// No OfferQuantityMode hook: op 1 offers one.
	if _, ok := trade.Button(downTradeInventorySide, 3, 100, 5); !ok {
		t.Fatal("offer-all not handled")
	}
	if len(packets) != 0 {
		t.Fatalf("offer-all with nil Carried sent % x", packets)
	}
	if _, ok := trade.Button(downTradeInventorySide, 3, 100, 1); !ok {
		t.Fatal("op1 not handled")
	}
	if len(packets) != 1 || packets[0][2] != 0 || packets[0][8] != 1 {
		t.Fatalf("op1 with nil mode packet = % x", packets)
	}
	// No SendTsps at all: buttons still claim, nothing panics.
	bare := NewDownTrade(DownTradeOptions{})
	if _, ok := bare.Button(downTradeOfferAccept, 0, 0, 1); !ok {
		t.Fatal("accept with nil hooks not handled")
	}
}
