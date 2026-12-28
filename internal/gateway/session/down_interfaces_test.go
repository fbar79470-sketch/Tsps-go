package session

import (
	"bytes"
	"encoding/binary"
	"testing"

	"osrs-go-server/internal/protocol"
)

// Payload builders for TSPS packets (big-endian throughout).
func be16(v int) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, uint16(v))
	return b
}

func be32(v int32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(v))
	return b
}

func be64(v int64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, uint64(v))
	return b
}

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func testHooks() DownHooks {
	return DownHooks{Vars: StaticVarTypes{
		Count: 5996,
		Varbits: map[int]VarbitDef{
			99:    {Varp: 10, LSB: 4, MSB: 7},
			13027: {Varp: 500, LSB: 0, MSB: 6},
		},
	}}
}

func handle(t *testing.T, d *DownInterfaces, opcode byte, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: payload})
	if err != nil {
		t.Fatalf("opcode %d: %v", opcode, err)
	}
	if !handled {
		t.Fatalf("opcode %d: not handled", opcode)
	}
	for _, msg := range msgs {
		if _, err := validate(msg); err != nil {
			t.Fatalf("opcode %d: %s fails prot validation: %v", opcode, msg.Name, err)
		}
	}
	return msgs
}

func wantMsgs(t *testing.T, got []Message, want []Message) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d messages %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i].Name != want[i].Name || !bytes.Equal(got[i].Payload, want[i].Payload) {
			t.Errorf("msg %d: got %s % x, want %s % x", i, got[i].Name, got[i].Payload, want[i].Name, want[i].Payload)
		}
	}
}

func TestDownVarps(t *testing.T) {
	d := NewDownInterfaces(testHooks())

	// VARP_SMALL: p1(value), p2Alt3(id).
	wantMsgs(t, handle(t, d, protocol.ServerVarpSmall, cat(be16(173), []byte{1})),
		[]Message{{Name: "VARP_SMALL", Payload: []byte{0x01, 0x2d, 0x00}}})
	// Small/large boundary is the signed byte range, via the mirror.
	wantMsgs(t, d.SetVarp(173, -128),
		[]Message{{Name: "VARP_SMALL", Payload: []byte{0x80, 0x2d, 0x00}}})
	wantMsgs(t, d.SetVarp(173, 128),
		[]Message{{Name: "VARP_LARGE", Payload: []byte{0x00, 0x80, 0x00, 0x00, 0x00, 0xad}}})
	// VARP_LARGE: p4Alt2(value), p2(id).
	wantMsgs(t, handle(t, d, protocol.ServerVarpLarge, cat(be16(100), be32(1000))),
		[]Message{{Name: "VARP_LARGE", Payload: []byte{0x03, 0xe8, 0x00, 0x00, 0x00, 0x64}}})
	// Past the cache varp count: dropped and counted.
	var drops []byte
	d.hooks.OnDrop = func(op byte) { drops = append(drops, op) }
	wantMsgs(t, handle(t, d, protocol.ServerVarpLarge, cat(be16(5996), be32(1))), nil)
	if len(drops) != 1 || drops[0] != protocol.ServerVarpLarge {
		t.Errorf("drops = %v, want [VARP_LARGE]", drops)
	}
	// VARP_LONG bypasses the mirror: p2Alt3(id), p4Alt3(hi), p4Alt3(lo).
	wantMsgs(t, handle(t, d, protocol.ServerVarpLong, cat(be16(5), be64(0x0102030405060708))),
		[]Message{{Name: "VARP_LONG", Payload: []byte{0x85, 0x00, 0x02, 0x01, 0x04, 0x03, 0x06, 0x05, 0x08, 0x07}}})
}

func TestDownVarbitFoldsIntoVarp(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	handle(t, d, protocol.ServerVarpLarge, cat(be16(10), be32(256)))
	// Varbit 99 is varp 10 bits 4-7: 256 | 5<<4 = 336.
	wantMsgs(t, handle(t, d, protocol.ServerVarbit, cat(be16(99), be32(5))),
		[]Message{{Name: "VARP_LARGE", Payload: []byte{0x01, 0x50, 0x00, 0x00, 0x00, 0x0a}}})
	if got := d.Varps().GetVarbit(99); got != 5 {
		t.Errorf("GetVarbit(99) = %d, want 5", got)
	}
	// A value that does not fit the bits is written as 0.
	wantMsgs(t, handle(t, d, protocol.ServerVarbit, cat(be16(99), be32(99))),
		[]Message{{Name: "VARP_LARGE", Payload: []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x0a}}})
	// Unknown varbit: dropped.
	wantMsgs(t, handle(t, d, protocol.ServerVarbit, cat(be16(1234), be32(1))), nil)
}

func TestDownWidgetOpenClose(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	// Modal open goes to the main modal area 161:16.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetOpen, cat(be16(300), []byte{1})),
		[]Message{{Name: "IF_OPENSUB", Payload: []byte{0x00, 0x10, 0x00, 0xa1, 0x01, 0xac, 0x00}}})
	// Close finds it again.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetClose, be16(300)),
		[]Message{{Name: "IF_CLOSESUB", Payload: []byte{0x00, 0xa1, 0x00, 0x10}}})
	// Non-modal and custom-group opens are dropped; unknown close is silent.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetOpen, cat(be16(300), []byte{0})), nil)
	wantMsgs(t, handle(t, d, protocol.ServerWidgetOpen, cat(be16(30000), []byte{1})), nil)
	wantMsgs(t, handle(t, d, protocol.ServerWidgetClose, be16(300)), nil)
}

func TestDownWelcomeRootFlow(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	// Welcome screen as root: IF_OPENTOP 165, welcome modal in 165:40.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetSetRoot, be16(378)), []Message{
		{Name: "IF_OPENTOP", Payload: []byte{0x00, 0x25}},
		{Name: "IF_OPENSUB", Payload: []byte{0x00, 0x28, 0x00, 0xa5, 0x01, 0xfa, 0x00}},
	})
	if !d.WelcomeShown() || d.Root() != 165 {
		t.Fatalf("welcome=%v root=%d, want true/165", d.WelcomeShown(), d.Root())
	}
	// Play: close the welcome modal, layout script for 161, open top.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetSetRoot, be16(161)), []Message{
		{Name: "IF_CLOSESUB", Payload: []byte{0x00, 0xa5, 0x00, 0x28}},
		{Name: "RUNCLIENTSCRIPT", Payload: []byte{'i', 0, 0, 0, 0, 1, 0, 0, 0x0f, 0x9e}},
		{Name: "IF_OPENTOP", Payload: []byte{0x00, 0x21}},
	})
	if d.WelcomeShown() || d.Root() != 161 {
		t.Fatalf("welcome=%v root=%d, want false/161", d.WelcomeShown(), d.Root())
	}
}

func TestDownRootChangeMovesGameframe(t *testing.T) {
	hooks := testHooks()
	hooks.Enums = func(enumID, key int) (int, bool) {
		if enumID == 1129 && key == 161<<16|10 {
			return 548<<16 | 20, true
		}
		return 0, false
	}
	d := NewDownInterfaces(hooks)
	// Mount group 100 on 161:10 (bare open-sub bundle).
	handle(t, d, protocol.ServerWidgetOpenSub,
		cat(be32(161<<16|10), be16(100), []byte{1}))
	// Fixed root: layout script 0, IF_OPENTOP 548, IF_MOVESUB.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetSetRoot, be16(548)), []Message{
		{Name: "RUNCLIENTSCRIPT", Payload: []byte{'i', 0, 0, 0, 0, 0, 0, 0, 0x0f, 0x9e}},
		{Name: "IF_OPENTOP", Payload: []byte{0x02, 0xa4}},
		{Name: "IF_MOVESUB", Payload: []byte{0x14, 0x00, 0x24, 0x02, 0xa1, 0x00, 0x0a, 0x00}},
	})
	// A component update addressed on 161 is remapped to 548:20.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetSetHidden, cat(be32(161<<16|10), []byte{1})),
		[]Message{{Name: "IF_SETHIDE", Payload: []byte{0x81, 0x24, 0x02, 0x14, 0x00}}})
	// Close-sub addressed on 161 closes the remapped component.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetCloseSub, be32(161<<16|10)),
		[]Message{{Name: "IF_CLOSESUB", Payload: []byte{0x02, 0x24, 0x00, 0x14}}})
}

func TestDownOpenSubBundleOrder(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	payload := cat(
		be32(161<<16|10), be16(100), []byte{1},
		[]byte{1}, be16(173), be32(1), // varps
		[]byte{0},                  // varbits
		[]byte{1}, be32(100<<16|5), // hidden
		[]byte{1}, be32(42), []byte{1, 1}, be32(7), // pre-scripts
		[]byte{1}, be32(43), []byte{0}, // post-scripts
	)
	msgs := handle(t, d, protocol.ServerWidgetOpenSub, payload)
	var names []string
	for _, m := range msgs {
		names = append(names, m.Name)
	}
	want := []string{"VARP_SMALL", "RUNCLIENTSCRIPT", "IF_OPENSUB", "IF_SETHIDE", "RUNCLIENTSCRIPT"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
	// IF_SETHIDE for 100:5.
	wantMsgs(t, msgs[3:4], []Message{{Name: "IF_SETHIDE", Payload: []byte{0x81, 0x64, 0x00, 0x05, 0x00}}})

	// Custom group: vars and pre-scripts still apply, mount does not.
	payload = cat(
		be32(161<<16|10), be16(30001), []byte{1},
		[]byte{1}, be16(173), be32(0),
		[]byte{0}, []byte{0},
		[]byte{1}, be32(42), []byte{0},
		[]byte{1}, be32(43), []byte{0},
	)
	msgs = handle(t, d, protocol.ServerWidgetOpenSub, payload)
	if len(msgs) != 2 || msgs[0].Name != "VARP_SMALL" || msgs[1].Name != "RUNCLIENTSCRIPT" {
		t.Fatalf("custom bundle = %v, want varp + pre-script only", msgs)
	}
}

func TestDownComponentEncodings(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	uid := be32(200<<16 | 3)
	cases := []struct {
		opcode  byte
		payload []byte
		want    Message
	}{
		{protocol.ServerWidgetSetText, cat(uid, []byte("Hi\x00")),
			Message{Name: "IF_SETTEXT", Payload: []byte{0xc8, 0x00, 0x03, 0x00, 'H', 'i', 0}}},
		{protocol.ServerWidgetSetHidden, cat(uid, []byte{0}),
			Message{Name: "IF_SETHIDE", Payload: []byte{0x80, 0xc8, 0x00, 0x03, 0x00}}},
		{protocol.ServerWidgetSetItem, cat(uid, be16(4151), be32(5)),
			Message{Name: "IF_SETOBJECT", Payload: []byte{0x10, 0xb7, 0, 0, 0, 5, 0x03, 0x00, 0xc8, 0x00}}},
		{protocol.ServerWidgetSetItem, cat(uid, be16(0xffff), be32(0)),
			Message{Name: "IF_SETOBJECT", Payload: []byte{0xff, 0x7f, 0, 0, 0, 0, 0x03, 0x00, 0xc8, 0x00}}},
		{protocol.ServerWidgetSetNpcHead, cat(uid, be16(42)),
			Message{Name: "IF_SETNPCHEAD", Payload: []byte{0x00, 0xaa, 0x00, 0xc8, 0x00, 0x03}}},
		{protocol.ServerWidgetSetPlayerHead, uid,
			Message{Name: "IF_SETPLAYERHEAD", Payload: []byte{0x00, 0x03, 0x00, 0xc8}}},
		{protocol.ServerWidgetSetAnimation, cat(uid, be16(0xffff)),
			Message{Name: "IF_SETANIM", Payload: []byte{0x7f, 0xff, 0x00, 0x03, 0x00, 0xc8}}},
		{protocol.ServerWidgetSetAngle, cat(uid, be16(1), be16(2), be16(3)),
			Message{Name: "IF_SETANGLE", Payload: []byte{0x00, 0x83, 0x00, 0x03, 0x00, 0xc8, 0x00, 0x02, 0x01, 0x00}}},
		{protocol.ServerWidgetSetRotateSpeed, cat(uid, be32(0x0003fffe)),
			Message{Name: "IF_SETROTATESPEED", Payload: []byte{0x00, 0x03, 0x03, 0x00, 0xc8, 0x00, 0xff, 0x7e}}},
		{protocol.ServerWidgetSetModel, cat(uid, be32(0x01020304)),
			Message{Name: "IF_SETMODEL_V2", Payload: []byte{0x00, 0xc8, 0x00, 0x03, 0x02, 0x01, 0x04, 0x03}}},
		{protocol.ServerWidgetSetPosition, cat(uid, be16(0xffff), be16(2)),
			Message{Name: "IF_SETPOSITION", Payload: []byte{0x02, 0x00, 0xff, 0x7f, 0x03, 0x00, 0xc8, 0x00}}},
		{protocol.ServerWidgetSetColour, cat(uid, be16(31<<10)),
			Message{Name: "IF_SETCOLOUR", Payload: []byte{0x7c, 0x00, 0x00, 0x03, 0x00, 0xc8}}},
	}
	for _, c := range cases {
		wantMsgs(t, handle(t, d, c.opcode, c.payload), []Message{c.want})
	}

	// A component the client does not have: dropped and counted.
	hooks := testHooks()
	var missing []int
	hooks.Exists = func(uid int) bool { return false }
	hooks.OnMissingComponent = func(uid int) { missing = append(missing, uid) }
	d2 := NewDownInterfaces(hooks)
	wantMsgs(t, handle(t, d2, protocol.ServerWidgetSetText, cat(uid, []byte("Hi\x00"))), nil)
	if len(missing) != 1 || missing[0] != 200<<16|3 {
		t.Errorf("missing = %v, want [200:3]", missing)
	}
}

func TestDownFlags(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	// Old format on the inventory: ops move to events2, target
	// events are added, start/end are -1.
	wantMsgs(t, handle(t, d, protocol.ServerWidgetSetFlags, cat(be32(149<<16), be32(6))),
		[]Message{{Name: "IF_SETEVENTS_V2", Payload: []byte{
			0x21, 0x00, 0x00, 0xf8, 0x00, 0x95, 0x00, 0x00,
			0x03, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0xff}}})
	// Range form.
	msgs := handle(t, d, protocol.ServerWidgetSetFlagsRange,
		cat(be32(200<<16|3), be16(2), be16(5), be32(0)))
	wantMsgs(t, msgs, []Message{{Name: "IF_SETEVENTS_V2", Payload: []byte{
		0, 0, 0, 0, 0x00, 0xc8, 0x00, 0x03,
		0, 0, 0, 0, 0x05, 0x00, 0x02, 0x00}}})
	// V2 form: 0xffff start is -1, ops pass through.
	msgs = handle(t, d, protocol.ServerWidgetSetFlagsRangeV2,
		cat(be32(200<<16|3), be16(0xffff), be16(5), be32(0), be32(7)))
	wantMsgs(t, msgs, []Message{{Name: "IF_SETEVENTS_V2", Payload: []byte{
		0, 0, 0, 0, 0x00, 0xc8, 0x00, 0x03,
		0x07, 0x00, 0x00, 0x00, 0x05, 0x00, 0xff, 0xff}}})
}

func TestDownRunClientScriptArgs(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	payload := cat(be16(100), []byte{3, 0}, []byte("a\x00"),
		[]byte{1}, be32(-1), []byte{2}, be64(0x0102030405060708))
	want := cat([]byte{'s', 'i', 0xcf, 0},
		be64(0x0102030405060708), be32(-1), []byte("a\x00"), be32(100))
	wantMsgs(t, handle(t, d, protocol.ServerRunClientScript, payload),
		[]Message{{Name: "RUNCLIENTSCRIPT", Payload: want}})
}

func TestDownRunScriptBundle(t *testing.T) {
	hooks := testHooks()
	var trailer []byte
	hooks.Inventories = func(rest []byte) ([]Message, error) {
		trailer = append([]byte(nil), rest...)
		return []Message{{Name: "VARP_SYNC"}}, nil
	}
	d := NewDownInterfaces(hooks)
	payload := cat(be32(55), []byte{0},
		be16(1), be32(173), be32(1), // varps (i32 ids)
		be16(0),      // varbits
		[]byte{9, 9}) // inventory trailer
	msgs := handle(t, d, protocol.ServerWidgetRunScript, payload)
	wantMsgs(t, msgs, []Message{
		{Name: "VARP_SMALL", Payload: []byte{0x01, 0x2d, 0x00}},
		{Name: "VARP_SYNC"},
		{Name: "RUNCLIENTSCRIPT", Payload: []byte{0, 0, 0, 0, 55}},
	})
	if !bytes.Equal(trailer, []byte{9, 9}) {
		t.Errorf("trailer = % x, want 09 09", trailer)
	}
	// Script -1: vars only.
	msgs = handle(t, d, protocol.ServerWidgetRunScript,
		cat(be32(-1), []byte{0}, be16(0), be16(0)))
	wantMsgs(t, msgs, nil)
}

func TestDownStatsAndSummary(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	payload := cat([]byte{1, 0}, be32(1000), []byte{1, 1, 128, 99}, be16(100), []byte{50})
	msgs := handle(t, d, protocol.ServerSkillsSnapshot, payload)
	wantMsgs(t, msgs[:2], []Message{
		{Name: "UPDATE_STAT_V2", Payload: []byte{0x03, 0xe8, 0x00, 0x00, 99, 0x00, 0x1d}},
		{Name: "VARP_SMALL", Payload: []byte{0x32, 0x74, 0x01}},
	})
	if len(msgs) != 3 || msgs[2].Name != "RUNCLIENTSCRIPT" {
		t.Fatalf("msgs = %v, want stat + varbit + summary script", msgs)
	}
	wantScript := cat([]byte{'i', 'i', 'i', 0},
		be32(50), be32(712<<16|3), be32(712<<16|2), be32(3954))
	if !bytes.Equal(msgs[2].Payload, wantScript) {
		t.Errorf("summary script = % x, want % x", msgs[2].Payload, wantScript)
	}
	// Same combat level again: no summary script.
	msgs = handle(t, d, protocol.ServerSkillsDelta, payload)
	if len(msgs) != 2 {
		t.Fatalf("second stats = %v, want stat + varbit only", msgs)
	}
}

func TestDownStockMarketClaim(t *testing.T) {
	hooks := testHooks()
	hooks.StockMarket = func(varp int, value int32) ([]Message, bool) {
		if varp >= 7900 && varp < 7956 {
			return []Message{{Name: "VARP_SYNC"}}, true
		}
		return nil, false
	}
	d := NewDownInterfaces(hooks)
	wantMsgs(t, handle(t, d, protocol.ServerVarpLarge, cat(be16(7900), be32(4151))),
		[]Message{{Name: "VARP_SYNC"}})
}

func TestDownTriggerAndUnhandledAndMalformed(t *testing.T) {
	d := NewDownInterfaces(testHooks())
	wantMsgs(t, handle(t, d, protocol.ServerTriggerOndialogabort, nil),
		[]Message{{Name: "TRIGGER_ONDIALOGABORT"}})
	for _, opcode := range []byte{protocol.ServerVarpBatch, protocol.ServerHandshake, protocol.ServerPlayerSync} {
		_, handled, err := d.Handle(protocol.Packet{Opcode: opcode})
		if handled || err != nil {
			t.Errorf("opcode %d: handled=%v err=%v, want false/nil", opcode, handled, err)
		}
	}
	if _, handled, err := d.Handle(protocol.Packet{
		Opcode: protocol.ServerWidgetSetText, Payload: []byte{0, 1}}); !handled || err == nil {
		t.Errorf("truncated text: handled=%v err=%v, want true/error", handled, err)
	}
}
