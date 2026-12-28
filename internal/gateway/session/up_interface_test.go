package session

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// Client payload builders: the rsprot g* transforms inverted, so a
// test names the decoded fields and the wire bytes follow.

func upIfaceTestG2(v int) []byte     { return []byte{byte(v >> 8), byte(v)} }
func upIfaceTestG2Alt1(v int) []byte { return []byte{byte(v), byte(v >> 8)} }
func upIfaceTestG2Alt2(v int) []byte { return []byte{byte(v >> 8), byte(v + 128)} }
func upIfaceTestG2Alt3(v int) []byte { return []byte{byte(v + 128), byte(v >> 8)} }
func upIfaceTestG4(v int32) []byte {
	return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
}
func upIfaceTestG4Alt1(v int32) []byte {
	return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}
}
func upIfaceTestG4Alt2(v int32) []byte {
	return []byte{byte(v >> 8), byte(v), byte(v >> 24), byte(v >> 16)}
}
func upIfaceTestG4Alt3(v int32) []byte {
	return []byte{byte(v >> 16), byte(v >> 24), byte(v), byte(v >> 8)}
}

func upIfaceTestJoin(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// upIfaceTestButtonX is an IF_BUTTONX payload: combinedId, sub, obj, op.
func upIfaceTestButtonX(combinedID, sub, obj, op int) []byte {
	return upIfaceTestJoin(upIfaceTestG4(int32(combinedID)),
		upIfaceTestG2(sub), upIfaceTestG2(obj), []byte{byte(op)})
}

type upIfaceTestRig struct {
	up      *UpInterface
	packets [][]byte
	drops   []string
	varps   map[int]int32
	welcome bool
}

func newUpIfaceTestRig() *upIfaceTestRig {
	rig := &upIfaceTestRig{varps: map[int]int32{}}
	rig.up = NewUpInterface(UpIfaceOptions{
		SendTsps:     func(packet []byte) { rig.packets = append(rig.packets, packet) },
		WelcomeShown: func() bool { return rig.welcome },
		Varp:         func(id int) int32 { return rig.varps[id] },
		OnDrop:       func(name string) { rig.drops = append(rig.drops, name) },
	})
	return rig
}

func (r *upIfaceTestRig) handle(t *testing.T, name string, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := r.up.Handle(name, payload)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !handled {
		t.Fatalf("%s: not handled", name)
	}
	return msgs
}

// sent is the one packet queued since the last call, as hex.
func (r *upIfaceTestRig) sent(t *testing.T) string {
	t.Helper()
	if len(r.packets) != 1 {
		t.Fatalf("sent %d packets, want 1: %x", len(r.packets), r.packets)
	}
	packet := r.packets[0]
	r.packets = nil
	return hex.EncodeToString(packet)
}

func TestUpIfaceButtonAndButtonX(t *testing.T) {
	rig := newUpIfaceTestRig()
	// IF_BUTTON (if1): combinedId only, to native IF_BUTTON 13.
	rig.handle(t, "IF_BUTTON", upIfaceTestG4(378<<16|72))
	if got, want := rig.sent(t), "0d017a0048"; got != want {
		t.Errorf("IF_BUTTON = %s, want %s", got, want)
	}
	// IF_BUTTONX: component, slot, obj, op to native 91. A 0xFFFF
	// slot/obj round-trips through the short fields.
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(149<<16, 3, 995, 2))
	if got, want := rig.sent(t), "5b00950000000303e302"; got != want {
		t.Errorf("IF_BUTTONX = %s, want %s", got, want)
	}
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(216<<16|1, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "5b00d80001ffffffff01"; got != want {
		t.Errorf("IF_BUTTONX none = %s, want %s", got, want)
	}
}

func TestUpIfaceButtonNBuilders(t *testing.T) {
	// IF_BUTTON1-10 native opcodes in op order.
	want := []byte{23, 25, 31, 63, 69, 11, 14, 19, 20, 84}
	for op := 1; op <= 10; op++ {
		packet, ok := UpIfaceButtonNPacket(op, 149<<16, 3, 995)
		if !ok || len(packet) != 9 || packet[0] != want[op-1] {
			t.Errorf("op %d = %x, %v", op, packet, ok)
		}
		if !bytes.Equal(packet[1:], []byte{0, 149, 0, 0, 0, 3, 3, 0xe3}) {
			t.Errorf("op %d body = %x", op, packet[1:])
		}
	}
	if _, ok := UpIfaceButtonNPacket(0, 0, 0, 0); ok {
		t.Error("op 0 accepted")
	}
	if _, ok := UpIfaceButtonNPacket(11, 0, 0, 0); ok {
		t.Error("op 11 accepted")
	}
}

func TestUpIfaceSubOp(t *testing.T) {
	rig := newUpIfaceTestRig()
	payload := upIfaceTestJoin(upIfaceTestG4(12<<16|12),
		upIfaceTestG2(5), upIfaceTestG2(995), []byte{3, 1})
	rig.handle(t, "IF_SUBOP", payload)
	if got, want := rig.sent(t), "59000c000c000503e30301"; got != want {
		t.Errorf("IF_SUBOP = %s, want %s", got, want)
	}
}

// upIfaceTestDrag is an IF_BUTTOND payload in wire order.
func upIfaceTestDrag(selected, selectedSub, selectedObj, target, targetSub, targetObj int) []byte {
	return upIfaceTestJoin(
		upIfaceTestG2(targetObj),
		upIfaceTestG2Alt3(selectedSub),
		upIfaceTestG2Alt2(selectedObj),
		upIfaceTestG4(int32(target)),
		upIfaceTestG2Alt2(targetSub),
		upIfaceTestG4Alt2(int32(selected)),
	)
}

func TestUpIfaceDrag(t *testing.T) {
	rig := newUpIfaceTestRig()
	const items = 12<<16 | 12
	const tabs = 12<<16 | 10
	const noObj = 0xffff
	// Which item TSPS is told was dragged (u16 at packet offset 7),
	// for the drags RuneLite was recorded sending: Kotlin's
	// UpstreamDragTest.
	dragged := func(selected, selectedSub, selectedObj, target, targetSub, targetObj int) int {
		rig.handle(t, "IF_BUTTOND",
			upIfaceTestDrag(selected, selectedSub, selectedObj, target, targetSub, targetObj))
		packet, err := hex.DecodeString(rig.sent(t))
		if err != nil {
			t.Fatal(err)
		}
		if packet[0] != 1 || len(packet) != 17 {
			t.Fatalf("drag packet = %x", packet)
		}
		return int(packet[7])<<8 | int(packet[8])
	}
	// Slot 0 onto slot 1, after the client swapped them on screen.
	if got := dragged(items, 0, 26382, items, 1, 806); got != 806 {
		t.Errorf("swapped drag = %d, want 806", got)
	}
	// Slot 1 onto tab 1's button: nothing swapped.
	if got := dragged(items, 1, 26382, tabs, 11, noObj); got != 26382 {
		t.Errorf("tab drag = %d, want 26382", got)
	}
	// Into the empty space after a tab's items: nothing to swap.
	if got := dragged(items, 1, 26382, items, 1428, noObj); got != 26382 {
		t.Errorf("empty-space drag = %d, want 26382", got)
	}
	// Onto an empty slot: swapped on screen, item now at target.
	if got := dragged(items, 1, noObj, items, 5, 26382); got != 26382 {
		t.Errorf("empty-slot drag = %d, want 26382", got)
	}
	// Tab reorder keeps the tab component and slot numbers.
	rig.handle(t, "IF_BUTTOND", upIfaceTestDrag(tabs, 13, noObj, tabs, 11, noObj))
	if got, want := rig.sent(t), "01ffff0a000c00ffff008d000a000c0b00"; got != want {
		t.Errorf("tab reorder = %s, want %s", got, want)
	}
	// An inventory drag is INVENTORY_MOVE (242): from, to.
	rig.handle(t, "IF_BUTTOND", upIfaceTestDrag(149<<16, 3, 995, 149<<16, 7, 0xffff))
	if got, want := rig.sent(t), "f200030007"; got != want {
		t.Errorf("inventory drag = %s, want %s", got, want)
	}
}

// upIfaceTestTarget is an IF_BUTTONT payload in wire order.
func upIfaceTestTarget(selected, selectedSub, selectedObj, target, targetSub, targetObj int) []byte {
	return upIfaceTestJoin(
		upIfaceTestG4(int32(target)),
		upIfaceTestG2Alt2(selectedObj),
		upIfaceTestG4Alt2(int32(selected)),
		upIfaceTestG2Alt2(selectedSub),
		upIfaceTestG2Alt1(targetSub),
		upIfaceTestG2(targetObj),
	)
}

func TestUpIfaceTarget(t *testing.T) {
	rig := newUpIfaceTestRig()
	// Item on item in the inventory: INVENTORY_USE_ON (241)
	// var-byte, slot/item, type 4, no tile, target slot/item.
	rig.handle(t, "IF_BUTTONT", upIfaceTestTarget(149<<16, 3, 995, 149<<16, 7, 4151))
	if got, want := rig.sent(t), "f10d000303e3040000000000071037"; got != want {
		t.Errorf("item on item = %s, want %s", got, want)
	}
	// A spell component on an inventory slot: native IF_BUTTONT
	// (90), i32ime target, u16AddLE targetSub, i32le selected,
	// u16le selectedSub, u16 selectedObj, u16AddLE targetObj.
	rig.handle(t, "IF_BUTTONT", upIfaceTestTarget(218<<16|5, 0xffff, 0xffff, 149<<16, 3, 995))
	if got, want := rig.sent(t), "5a9500000000830500da00ffffffff0363"; got != want {
		t.Errorf("spell on item = %s, want %s", got, want)
	}
}

func TestUpIfaceScriptTrigger(t *testing.T) {
	rig := newUpIfaceTestRig()
	// A volume slider release (116:95): obj, crc, combinedId, sub,
	// then argument bytes. TSPS gets IF_TRIGGEROPLOCAL (30)
	// var-short: u16 body length, LE crc, sub, component, obj, args.
	args := []byte{0x69, 0, 0, 0, 5} // as the client sends them
	payload := upIfaceTestJoin(
		upIfaceTestG2Alt2(0xffff),
		upIfaceTestG4Alt1(0x11223344),
		upIfaceTestG4Alt1(116<<16|95),
		upIfaceTestG2Alt2(0xffff),
		args,
	)
	rig.handle(t, "IF_SCRIPT_TRIGGER", payload)
	want := "1e0013001144332211ffff5f007400ffff6900000005"
	if got := rig.sent(t); got != want {
		t.Errorf("script trigger = %s, want %s", got, want)
	}
}

func TestUpIfaceResume(t *testing.T) {
	rig := newUpIfaceTestRig()
	// Pause button: sub g2Alt2, combinedId g4Alt3 -> native 62,
	// u16AddLE sub, i32 combinedId.
	payload := upIfaceTestJoin(upIfaceTestG2Alt2(0xffff), upIfaceTestG4Alt3(229<<16|2))
	rig.handle(t, "RESUME_PAUSEBUTTON", payload)
	if got, want := rig.sent(t), "3eff7f00e50002"; got != want {
		t.Errorf("pause = %s, want %s", got, want)
	}
	// Count dialog: i32 count -> 192.
	rig.handle(t, "RESUME_P_COUNTDIALOG", upIfaceTestG4(50))
	if got, want := rig.sent(t), "c000000032"; got != want {
		t.Errorf("count = %s, want %s", got, want)
	}
	// Long dialog clamps to an int count.
	rig.handle(t, "RESUME_P_LONGDIALOG", []byte{0, 0, 0, 1, 0, 0, 0, 0})
	if got, want := rig.sent(t), "c07fffffff"; got != want {
		t.Errorf("long clamp = %s, want %s", got, want)
	}
	rig.handle(t, "RESUME_P_LONGDIALOG", []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfb})
	if got, want := rig.sent(t), "c000000000"; got != want {
		t.Errorf("long negative = %s, want %s", got, want)
	}
	// Object search answers use the item-selection route: the obj
	// id as a name-dialog string (Kotlin's test).
	rig.handle(t, "RESUME_P_OBJDIALOG", upIfaceTestG2(556))
	if got, want := rig.sent(t), "c10435353600"; got != want {
		t.Errorf("obj dialog = %s, want %s", got, want)
	}
	// Name and string dialogs: NUL-terminated, var-byte.
	rig.handle(t, "RESUME_P_NAMEDIALOG", []byte("Zezima\x00"))
	if got, want := rig.sent(t), "c1075a657a696d6100"; got != want {
		t.Errorf("name dialog = %s, want %s", got, want)
	}
	rig.handle(t, "RESUME_P_STRINGDIALOG", []byte("hello\x00"))
	if got, want := rig.sent(t), "c20668656c6c6f00"; got != want {
		t.Errorf("string dialog = %s, want %s", got, want)
	}
}

func TestUpIfaceCloseModal(t *testing.T) {
	rig := newUpIfaceTestRig()
	// Closing a modal is IF_CLOSE (55). Kotlin's
	// UpstreamCloseModalTest.
	rig.handle(t, "CLOSE_MODAL", nil)
	if got, want := rig.sent(t), "37"; got != want {
		t.Errorf("close modal = %s, want %s", got, want)
	}
	// Closing the welcome screen is Play: IF_BUTTONX 378:72, no
	// slot or obj, op 1.
	rig.welcome = true
	rig.handle(t, "CLOSE_MODAL", nil)
	if got, want := rig.sent(t), "5b017a0048ffffffff01"; got != want {
		t.Errorf("close welcome = %s, want %s", got, want)
	}
}

func TestUpIfaceMiscButtons(t *testing.T) {
	rig := newUpIfaceTestRig()
	// Run orb toggles varp 173 through VARP_TRANSMIT (191) from
	// the mirror: off -> 1, on -> 0.
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(160<<16|28, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "bf00ad00000001"; got != want {
		t.Errorf("run orb on = %s, want %s", got, want)
	}
	rig.varps[173] = 1
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(160<<16|28, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "bf00ad00000000"; got != want {
		t.Errorf("run orb off = %s, want %s", got, want)
	}
	// Logout tab and world-switcher logout become LOGOUT (203).
	for _, combinedID := range []int{182<<16 | 8, 69<<16 | 25} {
		rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(combinedID, 0xffff, 0xffff, 1))
		if got, want := rig.sent(t), "cb"; got != want {
			t.Errorf("logout %d = %s, want %s", combinedID, got, want)
		}
	}
	// A settings button with no special case is an ordinary
	// IF_BUTTONX for TSPS's button handlers.
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(116<<16|95, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "5b0074005fffffffff01"; got != want {
		t.Errorf("settings button = %s, want %s", got, want)
	}
}

func TestUpIfaceTradeButtons(t *testing.T) {
	rig := newUpIfaceTestRig()
	trade := NewDownTrade(DownTradeOptions{
		SendTsps: func(packet []byte) { rig.packets = append(rig.packets, packet) },
		Carried:  func(item int) int { return 1000 },
	})
	rig.up.opts.Trade = trade
	// Accept (335:10) and decline (335:13) become TRADE_ACTION
	// (180) var-byte: action, slot, quantity, item 0xFFFF.
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(335<<16|10, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "b40902000000000000ffff"; got != want {
		t.Errorf("trade accept = %s, want %s", got, want)
	}
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(334<<16|13, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "b40904000000000000ffff"; got != want {
		t.Errorf("trade confirm accept = %s, want %s", got, want)
	}
	rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(335<<16|13, 0xffff, 0xffff, 1))
	if got, want := rig.sent(t), "b40903000000000000ffff"; got != want {
		t.Errorf("trade decline = %s, want %s", got, want)
	}
	// Offer-X (336:0 op 4) opens the count dialog to the client
	// and sends nothing upstream yet; the typed amount is then
	// claimed by the count seam, not forwarded as a count dialog.
	msgs := rig.handle(t, "IF_BUTTONX", upIfaceTestButtonX(336<<16, 3, 995, 4))
	if len(msgs) != 1 || msgs[0].Name != "RUNCLIENTSCRIPT" {
		t.Fatalf("offer-X msgs = %+v", msgs)
	}
	if len(rig.packets) != 0 {
		t.Fatalf("offer-X sent %x upstream", rig.packets)
	}
	rig.handle(t, "RESUME_P_COUNTDIALOG", upIfaceTestG4(50))
	if got, want := rig.sent(t), "b4090000030000003203e3"; got != want {
		t.Errorf("offer-X amount = %s, want %s", got, want)
	}
	// A count dialog nobody asked for reaches TSPS.
	rig.handle(t, "RESUME_P_COUNTDIALOG", upIfaceTestG4(7))
	if got, want := rig.sent(t), "c000000007"; got != want {
		t.Errorf("plain count = %s, want %s", got, want)
	}
}

func TestUpIfaceEmoteLogoutBuilders(t *testing.T) {
	if got := hex.EncodeToString(UpIfaceEmotePacket(12, false)); got != "fe000c00" {
		t.Errorf("emote = %s", got)
	}
	if got := hex.EncodeToString(UpIfaceEmotePacket(12, true)); got != "fe000c01" {
		t.Errorf("emote loop = %s", got)
	}
	if got := hex.EncodeToString(UpIfaceLogoutPacket()); got != "cb" {
		t.Errorf("logout = %s", got)
	}
}

func TestUpIfaceMalformedAndUnhandled(t *testing.T) {
	rig := newUpIfaceTestRig()
	for name, payload := range map[string][]byte{
		"IF_BUTTON":            {1, 2, 3},
		"IF_BUTTONX":           upIfaceTestButtonX(1, 2, 3, 4)[:8],
		"IF_BUTTOND":           make([]byte, 15),
		"IF_BUTTONT":           make([]byte, 17),
		"IF_SCRIPT_TRIGGER":    make([]byte, 9),
		"RESUME_PAUSEBUTTON":   make([]byte, 5),
		"RESUME_P_COUNTDIALOG": make([]byte, 3),
		"RESUME_P_NAMEDIALOG":  []byte("no nul"),
		"CLOSE_MODAL":          {1},
	} {
		if _, handled, err := rig.up.Handle(name, payload); !handled || err == nil {
			t.Errorf("%s malformed: handled=%v err=%v", name, handled, err)
		}
	}
	if len(rig.packets) != 0 {
		t.Errorf("malformed packets sent %x", rig.packets)
	}
	if _, handled, err := rig.up.Handle("MOVE_GAMECLICK", nil); handled || err != nil {
		t.Errorf("unowned: handled=%v err=%v", handled, err)
	}
	// Nil seams fail closed: handled, nothing sent, no panic.
	up := NewUpInterface(UpIfaceOptions{})
	if _, handled, err := up.Handle("IF_BUTTONX", upIfaceTestButtonX(160<<16|28, 0xffff, 0xffff, 1)); !handled || err != nil {
		t.Errorf("nil seams run orb: handled=%v err=%v", handled, err)
	}
	if _, handled, err := up.Handle("CLOSE_MODAL", nil); !handled || err != nil {
		t.Errorf("nil seams close: handled=%v err=%v", handled, err)
	}
}
