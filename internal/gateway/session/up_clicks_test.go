package session

import (
	"bytes"
	"fmt"
	"testing"

	"osrs-go-server/internal/gateway/prot"
	"osrs-go-server/internal/protocol"
)

// upClickTestRig is a fake TSPS sender collecting framed packets.
type upClickTestRig struct {
	clicks  *UpClicks
	packets [][]byte
}

func newUpClickTestRig() *upClickTestRig {
	rig := &upClickTestRig{}
	rig.clicks = NewUpClicks(UpClickOptions{
		SendTsps: func(packet []byte) { rig.packets = append(rig.packets, packet) },
	})
	return rig
}

func (rig *upClickTestRig) handle(t *testing.T, name string, payload []byte) []byte {
	t.Helper()
	rig.packets = nil
	handled, err := rig.clicks.Handle(name, payload)
	if err != nil {
		t.Fatalf("Handle(%s, % x): %v", name, payload, err)
	}
	if !handled {
		t.Fatalf("Handle(%s) not handled", name)
	}
	if len(rig.packets) != 1 {
		t.Fatalf("Handle(%s) sent %d packets, want 1", name, len(rig.packets))
	}
	return rig.packets[0]
}

// Hand-computed wire vectors: OSRS payload in, framed TSPS packet
// out. Field values are noted per case; transforms worked by hand
// from the rsprot decoder layouts and the TSPS writer transforms,
// so these anchor the table-driven paths below.
func TestUpClickHandVectors(t *testing.T) {
	rig := newUpClickTestRig()
	cases := []struct {
		name    string
		payload []byte
		want    []byte
	}{
		// MOVE_GAMECLICK x=3090 z=3500 keys=1 (ctrl):
		// g1Alt2(1)=ff, g2(3090)=0c12, g2Alt2(3500)=0d2c.
		// TSPS 16: u16AddLE(3500)=0d2c, u8Neg(1)=ff,
		// u16AddLE(3090)=0c92, u16Add(0)=8000.
		{"MOVE_GAMECLICK",
			[]byte{0xff, 0x0c, 0x12, 0x0d, 0x2c},
			[]byte{16, 0x0d, 0x2c, 0xff, 0x0c, 0x92, 0x80, 0x00}},
		// SET_HEADING heading=3.
		{"SET_HEADING", []byte{3}, []byte{214, 3}},
		// OPNPC1_V2 index=73 ctrl subop=0:
		// g1Alt3(1)=7f, g2(73)=0049, g1Alt2(0)=00.
		// TSPS 76: u8(1), u16AddLE(73)=00c9.
		{"OPNPC1_V2",
			[]byte{0x7f, 0x00, 0x49, 0x00},
			[]byte{76, 0x01, 0x00, 0xc9}},
		// OPNPC6 id=415: g2=019f. TSPS 9: u16Add(415)=1f01.
		{"OPNPC6", []byte{0x01, 0x9f}, []byte{9, 0x1f, 0x01}},
		// OPLOC1_V3 id=12345 x=3090 z=3500 ctrl subop=0:
		// g1Alt3(0)=80, g2(3500)=0dac, g2Alt3(3090)=920c,
		// g3(12345)=003039, g1(1)=01.
		// TSPS 96: u16Add(3090)=920c, u16le(3500)=ac0d,
		// u8Neg(1)=ff, u16AddLE(12345)=30b9.
		{"OPLOC1_V3",
			[]byte{0x80, 0x0d, 0xac, 0x92, 0x0c, 0x00, 0x30, 0x39, 0x01},
			[]byte{96, 0x92, 0x0c, 0xac, 0x0d, 0xff, 0x30, 0xb9}},
		// OPLOC6_V2 id=12345: g3Alt2 wire hi,lo,mid = 00,39,30.
		// TSPS 85: u16AddLE(12345)=30b9.
		{"OPLOC6_V2",
			[]byte{0x00, 0x39, 0x30},
			[]byte{85, 0x30, 0xb9}},
		// OPPLAYER4 (client Trade with) index=100, no ctrl:
		// g1Alt1(0)=80, g2(100)=0064. Swapped to TSPS op 2,
		// opcode 45: u8(0), u16(100).
		{"OPPLAYER4",
			[]byte{0x80, 0x00, 0x64},
			[]byte{45, 0x00, 0x00, 0x64}},
		// OPPLAYER2 index=100 ctrl: g1Alt2(1)=ff, g2=0064.
		// Swapped to TSPS op 4, opcode 73: u16(100), u8Neg(1).
		{"OPPLAYER2",
			[]byte{0xff, 0x00, 0x64},
			[]byte{73, 0x00, 0x64, 0xff}},
		// OPWORLDENTITY1 index=73 ctrl: g2=0049, g1=01.
		// TSPS 220: u16le(73)=4900, u8Sub(1)=7f.
		{"OPWORLDENTITY1",
			[]byte{0x00, 0x49, 0x01},
			[]byte{220, 0x49, 0x00, 0x7f}},
		// OPNPCT item on npc: index=73, no ctrl, selected
		// inventory (149<<16), slot 2, obj 995.
		// Payload: g1Alt2(0)=00, g2Alt3(995)=6303,
		// gCombinedAlt3(149<<16)=95000000, g2(2)=0002,
		// g2Alt1(73)=4900.
		// TSPS 36: u16AddLE(2)=0082, u8(0),
		// i32me(149<<16)=00000095, u16le(995)=e303,
		// u16AddLE(73)=00c9.
		{"OPNPCT",
			[]byte{0x00, 0x63, 0x03, 0x95, 0x00, 0x00, 0x00, 0x00, 0x02, 0x49, 0x00},
			[]byte{36, 0x00, 0x82, 0x00, 0x00, 0x00, 0x00, 0x95, 0xe3, 0x03, 0x00, 0xc9}},
		// CLICKWORLDMAP level=1 x=3090 z=3500:
		// packed = 1<<28|3090<<14|3500 = 0x13048dac, g4 BE.
		// TSPS 105: i32ime(packed) = 04 13 ac 8d.
		{"CLICKWORLDMAP",
			[]byte{0x13, 0x04, 0x8d, 0xac},
			[]byte{105, 0x04, 0x13, 0xac, 0x8d}},
		// TELEPORT x=3090 z=3500 level=1:
		// g2=0c12, g2Alt3(3500)=2c0d, g1Alt3(1)=7f, oculus 4x00.
		// TSPS 212: u16(3090) u16(3500) u8(1).
		{"TELEPORT",
			[]byte{0x0c, 0x12, 0x2c, 0x0d, 0x7f, 0, 0, 0, 0},
			[]byte{212, 0x0c, 0x12, 0x0d, 0xac, 0x01}},
	}
	for _, tc := range cases {
		if got := rig.handle(t, tc.name, tc.payload); !bytes.Equal(got, tc.want) {
			t.Errorf("%s: got % x, want % x", tc.name, got, tc.want)
		}
	}
	if len(rig.clicks.Dropped()) != 0 {
		t.Errorf("Dropped = %v, want empty", rig.clicks.Dropped())
	}
}

// upClickTestEncode builds an OSRS payload from a layout and field
// values, using the inverse (p*) transforms. downWriter carries
// the verified p1/p2/p4 forms; the 3-byte forms are written out.
func upClickTestEncode(layout []upClickLayoutField, f upClickFields) []byte {
	w := &downWriter{}
	for _, lf := range layout {
		var v int
		switch lf.field {
		case upClickFieldCtrl:
			v = upClickCtrlInt(f.ctrl)
		case upClickFieldIndex:
			v = f.index
		case upClickFieldID:
			v = f.id
		case upClickFieldX:
			v = f.x
		case upClickFieldZ:
			v = f.z
		case upClickFieldSelCombined:
			v = f.selCombined
		case upClickFieldSelSub:
			v = f.selSub
		case upClickFieldSelObj:
			v = f.selObj
		case upClickFieldSubop:
			v = 0
		}
		switch lf.read {
		case upClickG1:
			w.p1(v)
		case upClickG1Alt1:
			w.p1Alt1(v)
		case upClickG1Alt2:
			w.p1Alt2(v)
		case upClickG1Alt3:
			w.p1Alt3(v)
		case upClickG2:
			w.p2(v)
		case upClickG2Alt1:
			w.p2Alt1(v)
		case upClickG2Alt2:
			w.p2Alt2(v)
		case upClickG2Alt3:
			w.p2Alt3(v)
		case upClickG3:
			w.p1(v >> 16)
			w.p1(v >> 8)
			w.p1(v)
		case upClickG3Alt2: // wire hi, lo, mid
			w.p1(v >> 16)
			w.p1(v)
			w.p1(v >> 8)
		case upClickGCombined:
			w.p4(int32(v))
		case upClickGCombinedAlt1:
			w.p4Alt1(int32(v))
		case upClickGCombinedAlt2:
			w.p4Alt2(int32(v))
		case upClickGCombinedAlt3:
			w.p4Alt3(int32(v))
		}
	}
	return w.buf
}

// Every layout must sum to its prot size, every spec name must be
// a real GameClientProt row, and a sample payload must emit the
// expected TSPS opcode at the protocol table's fixed length.
func TestUpClickSpecsCoverProtRows(t *testing.T) {
	rig := newUpClickTestRig()
	wantOpcode := map[string]byte{
		"OPNPC1_V2": 76, "OPNPC2_V2": 12, "OPNPC3_V2": 34, "OPNPC4_V2": 70, "OPNPC5_V2": 57,
		"OPNPC6": 9, "OPNPCT": 75, "OPNPCU": 75, // spell form: selected is not inventory below
		"OPLOC1_V2": 96, "OPLOC2_V2": 28, "OPLOC3_V2": 42, "OPLOC4_V2": 38, "OPLOC5_V2": 51,
		"OPLOC1_V3": 96, "OPLOC2_V3": 28, "OPLOC3_V3": 42, "OPLOC4_V3": 38, "OPLOC5_V3": 51,
		"OPLOC6_V1": 85, "OPLOC6_V2": 85,
		"OPLOCT_V1": 2, "OPLOCU_V1": 2, "OPLOCT_V2": 2, "OPLOCU_V2": 2,
		"OPOBJ1_V2": 102, "OPOBJ2_V2": 43, "OPOBJ3_V2": 103, "OPOBJ4_V2": 56, "OPOBJ5_V2": 82,
		"OPOBJ6": 104, "OPOBJT": 94, "OPOBJU": 94,
		"OPPLAYER1": 44, "OPPLAYER2": 73, "OPPLAYER3": 46, "OPPLAYER4": 45,
		"OPPLAYER5": 6, "OPPLAYER6": 48, "OPPLAYER7": 10, "OPPLAYER8": 21,
		"OPPLAYERT": 32, "OPPLAYERU": 32,
		"OPWORLDENTITY1": 220, "OPWORLDENTITY2": 221, "OPWORLDENTITY3": 222,
		"OPWORLDENTITY4": 223, "OPWORLDENTITY5": 224,
	}
	if len(wantOpcode) != len(upClickSpecs) {
		t.Fatalf("wantOpcode has %d entries, specs %d", len(wantOpcode), len(upClickSpecs))
	}
	sample := upClickFields{
		index: 73, id: 12345, x: 3090, z: 3500,
		selCombined: 218<<16 | 1, selSub: 2, selObj: 995,
	}
	for name, spec := range upClickSpecs {
		row, ok := prot.GameClientProt.ByName(name)
		if !ok {
			t.Errorf("%s: no GameClientProt row", name)
			continue
		}
		payload := upClickTestEncode(spec.layout, sample)
		if len(payload) != row.Size {
			t.Errorf("%s: layout encodes %d bytes, prot size %d", name, len(payload), row.Size)
		}
		packet := rig.handle(t, name, payload)
		if packet[0] != wantOpcode[name] {
			t.Errorf("%s: TSPS opcode %d, want %d", name, packet[0], wantOpcode[name])
		}
		length, ok := protocol.ClientPacketLength(packet[0])
		if !ok || length < 0 || len(packet) != 1+length {
			t.Errorf("%s: packet % x does not match protocol length %d", name, packet, length)
		}
	}
}

// The Kotlin UpstreamRunInvertTest contract: flipping ctrl
// changes exactly one byte of the TSPS packet, at a known offset
// through a known transform. Offsets count the opcode byte.
func TestUpClickCtrlPreserved(t *testing.T) {
	rig := newUpClickTestRig()
	type invert struct {
		offset    int
		transform func(int) int
	}
	byteT := func(n int) int { return n }
	addT := func(n int) int { return n + 128 }
	subT := func(n int) int { return 128 - n }
	negT := func(n int) int { return -n }

	check := func(name string, inv invert, sample upClickFields) {
		t.Helper()
		spec := upClickSpecs[name]
		plain := rig.handle(t, name, upClickTestEncode(spec.layout, sample))
		sample.ctrl = true
		ctrl := rig.handle(t, name, upClickTestEncode(spec.layout, sample))
		if plain[inv.offset] != byte(inv.transform(0)) || ctrl[inv.offset] != byte(inv.transform(1)) {
			t.Errorf("%s: ctrl byte plain %d ctrl %d, want %d/%d",
				name, plain[inv.offset], ctrl[inv.offset], byte(inv.transform(0)), byte(inv.transform(1)))
		}
		want := append([]byte(nil), plain...)
		want[inv.offset] = byte(inv.transform(1))
		if !bytes.Equal(ctrl, want) {
			t.Errorf("%s: ctrl packet % x, want % x (only the ctrl byte changes)", name, ctrl, want)
		}
	}

	sample := upClickFields{index: 73, id: 12345, x: 3090, z: 3500, selSub: 2, selObj: 995}
	npc := []invert{{1, byteT}, {3, byteT}, {3, negT}, {1, negT}, {1, addT}}
	loc := []invert{{5, negT}, {5, subT}, {7, subT}, {7, negT}, {3, addT}}
	obj := []invert{{1, subT}, {7, byteT}, {7, subT}, {5, negT}, {7, subT}}
	player := []invert{{1, subT}, {1, byteT}, {1, subT}, {3, negT}, {3, subT}, {3, negT}, {3, subT}, {1, byteT}}
	entity := []invert{{3, subT}, {3, addT}, {3, negT}, {1, subT}, {1, addT}}
	for i, inv := range npc {
		check(fmt.Sprintf("OPNPC%d_V2", i+1), inv, sample)
	}
	for i, inv := range loc {
		check(fmt.Sprintf("OPLOC%d_V2", i+1), inv, sample)
		check(fmt.Sprintf("OPLOC%d_V3", i+1), inv, sample)
	}
	for i, inv := range obj {
		check(fmt.Sprintf("OPOBJ%d_V2", i+1), inv, sample)
	}
	// Player ops remap 2<->4; target the client slot per TSPS op.
	for i, clientOp := range []int{1, 4, 3, 2, 5, 6, 7, 8} {
		check(fmt.Sprintf("OPPLAYER%d", clientOp), player[i], sample)
	}
	for i, inv := range entity {
		check(fmt.Sprintf("OPWORLDENTITY%d", i+1), inv, sample)
	}
	// Targeted: inventory selection is item use, anything else a
	// spell, each with its own ctrl offset/transform.
	for _, sel := range []int{149 << 16, 218<<16 | 1} {
		s := sample
		s.selCombined = sel
		inventory := sel == 149<<16
		locInv := invert{15, negT}
		objInv := invert{13, byteT}
		npcInv := invert{11, addT}
		playerInv := invert{1, negT}
		if inventory {
			locInv = invert{9, subT}
			objInv = invert{13, subT}
			npcInv = invert{3, byteT}
			playerInv = invert{11, addT}
		}
		check("OPLOCT_V1", locInv, s)
		check("OPLOCT_V2", locInv, s)
		check("OPLOCU_V1", locInv, s)
		check("OPLOCU_V2", locInv, s)
		check("OPOBJT", objInv, s)
		check("OPOBJU", objInv, s)
		check("OPNPCT", npcInv, s)
		check("OPNPCU", npcInv, s)
		check("OPPLAYERT", playerInv, s)
		check("OPPLAYERU", playerInv, s)
	}
}

// Item use vs spell is decided by the selected component, for
// both the T and U forms.
func TestUpClickTargetSplit(t *testing.T) {
	rig := newUpClickTestRig()
	for _, tc := range []struct {
		name             string
		inventory, spell byte
	}{
		{"OPNPCT", 36, 75}, {"OPNPCU", 36, 75},
		{"OPLOCT_V1", 86, 2}, {"OPLOCU_V2", 86, 2},
		{"OPOBJT", 79, 94}, {"OPOBJU", 79, 94},
		{"OPPLAYERT", 65, 32}, {"OPPLAYERU", 65, 32},
	} {
		spec := upClickSpecs[tc.name]
		for _, sel := range []struct {
			combined int
			want     byte
		}{{149 << 16, tc.inventory}, {218<<16 | 1, tc.spell}} {
			payload := upClickTestEncode(spec.layout, upClickFields{
				index: 73, id: 12345, x: 3090, z: 3500,
				selCombined: sel.combined, selSub: 2, selObj: 995,
			})
			if packet := rig.handle(t, tc.name, payload); packet[0] != sel.want {
				t.Errorf("%s sel %d: opcode %d, want %d", tc.name, sel.combined, packet[0], sel.want)
			}
		}
	}
}

func TestUpClickMinimap(t *testing.T) {
	rig := newUpClickTestRig()
	// x=3090 z=3500 keys=2 (ctrl+shift), minimap 200x200,
	// camera angle 0x1234, checkpoints 57,0,0,89, fine
	// 3090/3500, checkpoint 63.
	payload := []byte{
		0xfe,       // g1Alt2(2)
		0x0c, 0x12, // g2 x
		0x0d, 0x2c, // g2Alt2 z
		200, 200, // minimap size
		0x12, 0x34, // camera angle
		57, 0, 0, 89,
		0x0c, 0x12, 0x0d, 0xac, // fine x, z
		63,
	}
	got := rig.handle(t, "MOVE_MINIMAPCLICK", payload)
	want := []byte{16, 0x0d, 0x2c, 0xfe, 0x0c, 0x92, 0x80, 0x00}
	if !bytes.Equal(got, want) {
		t.Errorf("minimap: got % x, want % x", got, want)
	}
	// A bad checkpoint is malformed, counted, and not forwarded.
	bad := append([]byte(nil), payload...)
	bad[9] = 58
	handled, err := rig.clicks.Handle("MOVE_MINIMAPCLICK", bad)
	if !handled || err == nil {
		t.Errorf("bad checkpoint: handled %v err %v, want handled with error", handled, err)
	}
	if rig.clicks.Dropped()["MOVE_MINIMAPCLICK"] != 1 {
		t.Errorf("Dropped = %v, want MOVE_MINIMAPCLICK counted once", rig.clicks.Dropped())
	}
	// Trailing bytes past the fields are ignored, as rsprot does.
	rig.handle(t, "MOVE_GAMECLICK", []byte{0xff, 0x0c, 0x12, 0x0d, 0x2c, 0xaa, 0xbb})
}

func TestUpClickDroppedAndUnhandled(t *testing.T) {
	rig := newUpClickTestRig()
	// Unmapped world-entity forms: handled, dropped, counted.
	for _, name := range []string{"OPWORLDENTITY6", "OPWORLDENTITYT", "OPWORLDENTITYU"} {
		row, _ := prot.GameClientProt.ByName(name)
		handled, err := rig.clicks.Handle(name, make([]byte, row.Size))
		if !handled || err != nil {
			t.Errorf("%s: handled %v err %v, want handled drop", name, handled, err)
		}
		if rig.clicks.Dropped()[name] != 1 {
			t.Errorf("%s: Dropped = %v, want counted once", name, rig.clicks.Dropped())
		}
	}
	if len(rig.packets) != 0 {
		t.Errorf("sent %v, want nothing", rig.packets)
	}
	// Sibling slices' packets are not ours.
	for _, name := range []string{"MESSAGE_PUBLIC", "IF_BUTTONX", "UPDATE_PLAYER_MODEL_V2", "NO_TIMEOUT"} {
		if handled, err := rig.clicks.Handle(name, nil); handled || err != nil {
			t.Errorf("%s: handled %v err %v, want unhandled", name, handled, err)
		}
	}
	// Malformed owned packet: handled, error, counted.
	if handled, err := rig.clicks.Handle("OPNPC1_V2", []byte{1, 2}); !handled || err == nil {
		t.Errorf("short OPNPC1_V2: handled %v err %v, want handled with error", handled, err)
	}
	if rig.clicks.Dropped()["OPNPC1_V2"] != 1 {
		t.Errorf("Dropped = %v, want OPNPC1_V2 counted once", rig.clicks.Dropped())
	}
}

func TestUpClickWorldEntityIndexAndNilSender(t *testing.T) {
	var packets [][]byte
	clicks := NewUpClicks(UpClickOptions{
		SendTsps: func(p []byte) { packets = append(packets, p) },
		WorldEntityIndex: func(worldID int) (int, bool) {
			if worldID == 73 {
				return 5, true
			}
			return 0, false
		},
	})
	// Known boat: world id 73 maps to TSPS index 5.
	handled, err := clicks.Handle("OPWORLDENTITY1", []byte{0x00, 0x49, 0x00})
	if !handled || err != nil || len(packets) != 1 {
		t.Fatalf("known boat: handled %v err %v packets %v", handled, err, packets)
	}
	if want := []byte{220, 0x05, 0x00, 0x80}; !bytes.Equal(packets[0], want) {
		t.Errorf("known boat packet % x, want % x", packets[0], want)
	}
	// Unknown boat: dropped+counted, nothing sent.
	packets = nil
	handled, err = clicks.Handle("OPWORLDENTITY1", []byte{0x00, 0x4a, 0x00})
	if !handled || err != nil || len(packets) != 0 {
		t.Errorf("unknown boat: handled %v err %v packets %v", handled, err, packets)
	}
	if clicks.Dropped()["OPWORLDENTITY1"] != 1 {
		t.Errorf("Dropped = %v, want OPWORLDENTITY1 counted once", clicks.Dropped())
	}

	// Nil SendTsps: handled, counted, no panic.
	clicks = NewUpClicks(UpClickOptions{})
	handled, err = clicks.Handle("SET_HEADING", []byte{3})
	if !handled || err != nil || clicks.Dropped()["SET_HEADING"] != 1 {
		t.Errorf("nil sender: handled %v err %v dropped %v", handled, err, clicks.Dropped())
	}
}
