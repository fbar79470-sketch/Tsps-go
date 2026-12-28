package session

import (
	"fmt"

	"osrs-go-server/internal/protocol"
)

// Up translator for movement and world clicks (Phase 159 G5 slice
// A), transcribed from the Kotlin gateway's up/Upstream.kt and
// up/WorldOps.kt plus TspsClientPacket's move/playerOp/npcOp/
// examineNpc/setHeading (wire behaviour only). The OSRS payload
// layouts are the rev-242 rsprot decoder layouts (field order and
// JagexByteBufExtensions transforms: g1Alt1 = b-128, g1Alt2 = -b,
// g1Alt3 = 128-b; g2Alt1 little-endian, g2Alt2 hi then lo+128,
// g2Alt3 lo+128 then hi; g3 big-endian medium, g3Alt2 hi,lo,mid;
// combined ids are the g4 variants, Alt1 little-endian, Alt2 and
// Alt3 the middle-endian orders down_interfaces.go documents for
// p4). Fixed-size layouts sum to their prot.GameClientProt size.
//
// Behaviour carried over from Kotlin:
//
//   - MOVE_GAMECLICK and MOVE_MINIMAPCLICK both become TSPS
//     MOVE_GAMECLICK (16) with the key combination passed through
//     (1 ctrl, 2 ctrl+shift), so the server's per-click run
//     inversion sees the same keys. The minimap packet's extra
//     fields (size, camera angle, fine tile) are read and its
//     checkpoint bytes validated as rsprot validates them, then
//     dropped.
//   - Every op's control-key byte is preserved through the TSPS
//     packet's own byte transform (UpstreamRunInvertTest's
//     contract), and subops are dropped: TSPS has no subop field.
//   - Player ops 2 and 4 swap (PlayerOps): the client's Trade
//     with (4) is TSPS option 2, Duel Arena Challenge the reverse.
//   - A targeted op (the T forms) is item use when the selected
//     component is the inventory (149:0) and a spell otherwise;
//     TSPS has a separate packet for each.
//   - OPWORLDENTITY1-5 name a boat by world id; Options.
//     WorldEntityIndex maps it to TSPS's index. OPWORLDENTITY6
//     (examine: the client sends a type id, TSPS reads an index)
//     and OPWORLDENTITYT/U (no TSPS packet) are dropped+counted.
//
// Deviations and extensions:
//
//   - The U forms (OPNPCU, OPLOCU_V1/V2, OPOBJU, OPPLAYERU) have
//     no rsprot decoder and no Kotlin handler, so the Kotlin
//     gateway never forwards them; the rev-242 client sends item
//     use and spells both as T. Here U is decoded with the T
//     layout (their prot sizes match T exactly) and split the
//     same way, so a client that does send U still lands on the
//     right TSPS packet instead of being dropped.
//   - CLICKWORLDMAP and TELEPORT ride along from WorldOps.kt
//     (developer teleports in TSPS); they are world clicks, not
//     interface or chat packets, so they belong to this slice.
//   - DropCounter.up becomes UpClicks.Dropped, keyed by prot name.

// upClickInventory is the inventory component's combined id
// (149:0): a targeted op selected from it is item use.
const upClickInventory = 149 << 16

// TSPS native opcodes with no (or a misleading) protocol constant.
// protocol.NativeOpLocTAlt is 94, which is OPOBJ_T on the TSPS
// side; the name is kept out of the emit path to avoid confusion.
const upClickOpObjT = 94

// UpClickOptions supplies the session facts the translator cannot
// derive from the packets. Both fields may be nil.
type UpClickOptions struct {
	// SendTsps queues one framed TSPS client packet towards the
	// server (the down_trade.go seam; the coordinator adapts it
	// onto bridge.Session.Send). Nil drops every packet, counted
	// in Dropped, so clicks do nothing until it is wired.
	SendTsps func(packet []byte)
	// WorldEntityIndex maps a boat's world id, as the client
	// names it in OPWORLDENTITY1-5, to TSPS's index for it.
	// ok=false drops the packet. Nil is the identity mapping,
	// Kotlin's default.
	WorldEntityIndex func(worldID int) (index int, ok bool)
}

// UpClicks is the movement/world-click translator. Not safe for
// concurrent use; one session goroutine owns it, as in Kotlin.
type UpClicks struct {
	opts    UpClickOptions
	dropped map[string]int
}

// NewUpClicks builds a translator over opts.
func NewUpClicks(opts UpClickOptions) *UpClicks {
	return &UpClicks{opts: opts, dropped: make(map[string]int)}
}

// Dropped returns a copy of the per-name counts of packets this
// translator owned but did not forward: unmapped forms
// (OPWORLDENTITY6/T/U), unknown boat ids, malformed payloads, and
// everything while SendTsps is nil.
func (c *UpClicks) Dropped() map[string]int {
	out := make(map[string]int, len(c.dropped))
	for name, n := range c.dropped {
		out[name] = n
	}
	return out
}

func (c *UpClicks) drop(name string) { c.dropped[name]++ }

// Handle translates one framed client packet by prot name.
// handled is false for names this slice does not own (chat,
// interface and design packets belong to the sibling slices), so
// the coordinator can chain translators. A malformed owned packet
// returns handled=true and an error, and is counted in Dropped.
func (c *UpClicks) Handle(name string, payload []byte) (bool, error) {
	switch name {
	case "MOVE_GAMECLICK":
		return true, c.upClickMove(name, payload, false)
	case "MOVE_MINIMAPCLICK":
		return true, c.upClickMove(name, payload, true)
	case "SET_HEADING":
		r := &upClickCursor{data: payload}
		heading := r.g1()
		if err := r.done(); err != nil {
			return true, c.upClickMalformed(name, err)
		}
		return true, c.upClickSend(name, protocol.NativeSetHeading, []byte{byte(heading)})
	case "CLICKWORLDMAP":
		r := &upClickCursor{data: payload}
		packed := r.g4()
		if err := r.done(); err != nil {
			return true, c.upClickMalformed(name, err)
		}
		// CoordGrid packing: level<<28 | x<<14 | z.
		level, x, z := packed>>28&0xf, packed>>14&0x3fff, packed&0x3fff
		w := &upClickWriter{}
		w.i32ime(level<<28 | x<<14 | z)
		return true, c.upClickSend(name, protocol.NativeWorldMapClick, w.buf)
	case "TELEPORT":
		r := &upClickCursor{data: payload}
		x, z, level := r.g2(), r.g2Alt3(), r.g1Alt3()
		r.skip(4) // oculus sync value, no TSPS field
		if err := r.done(); err != nil {
			return true, c.upClickMalformed(name, err)
		}
		w := &upClickWriter{}
		w.u16(x)
		w.u16(z)
		w.u8(level)
		return true, c.upClickSend(name, protocol.ClientTeleport, w.buf)
	case "OPWORLDENTITY6", "OPWORLDENTITYT", "OPWORLDENTITYU":
		c.drop(name)
		return true, nil
	}
	spec, ok := upClickSpecs[name]
	if !ok {
		return false, nil
	}
	f, err := upClickDecode(spec.layout, payload)
	if err != nil {
		return true, c.upClickMalformed(name, err)
	}
	opcode, body, forward := spec.emit(c, spec.op, f)
	if !forward {
		c.drop(name)
		return true, nil
	}
	return true, c.upClickSend(name, opcode, body)
}

func (c *UpClicks) upClickMalformed(name string, err error) error {
	c.drop(name)
	return fmt.Errorf("session: malformed %s packet: %w", name, err)
}

// upClickSend frames and queues one TSPS packet. A framing error
// is a translator bug (wrong body size for the opcode); it is
// counted and returned rather than sent, because TSPS closes the
// session on a packet it cannot frame.
func (c *UpClicks) upClickSend(name string, opcode byte, body []byte) error {
	packet, err := frameTsps(opcode, body)
	if err != nil {
		c.drop(name)
		return err
	}
	if c.opts.SendTsps == nil {
		c.drop(name)
		return nil
	}
	c.opts.SendTsps(packet)
	return nil
}

// upClickMove handles MOVE_GAMECLICK / MOVE_MINIMAPCLICK. Both are
// var-byte framed; the game click's fields are 5 bytes and the
// minimap click's 18, and trailing bytes beyond the fields are
// ignored as rsprot ignores them. The minimap checkpoint bytes
// are validated exactly as the rsprot decoder validates them.
func (c *UpClicks) upClickMove(name string, payload []byte, minimap bool) error {
	r := &upClickCursor{data: payload}
	keys := r.g1Alt2()
	x := r.g2()
	z := r.g2Alt2()
	if minimap {
		r.skip(2) // minimap width, height
		r.skip(2) // camera angle Y
		for _, want := range []int{57, 0, 0, 89} {
			if got := r.g1(); got != want {
				return c.upClickMalformed(name, fmt.Errorf("minimap checkpoint %d, want %d", got, want))
			}
		}
		r.skip(4) // fine x, fine z
		if got := r.g1(); got != 63 {
			return c.upClickMalformed(name, fmt.Errorf("minimap checkpoint %d, want 63", got))
		}
	}
	if r.err != nil {
		return c.upClickMalformed(name, r.err)
	}
	// TSPS MOVE_GAMECLICK: shortAddLE(z), byteNeg(keys),
	// shortAddLE(x), shortAdd(0) for no target loc.
	w := &upClickWriter{}
	w.u16AddLE(z)
	w.u8Neg(keys)
	w.u16AddLE(x)
	w.u16Add(0)
	return c.upClickSend(name, protocol.NativeMoveGameclick, w.buf)
}

// upClickFields is one decoded op packet. Only the fields its
// layout names are set.
type upClickFields struct {
	ctrl        bool
	index       int // npc/player/world-entity index
	id          int // loc/obj type id (3-byte for the V3/V2 loc forms)
	x, z        int
	selCombined int // selected component, combined id
	selSub      int // selected slot
	selObj      int // selected obj
}

// upClickRead is one rsprot field transform.
type upClickRead int

const (
	upClickG1 upClickRead = iota
	upClickG1Alt1
	upClickG1Alt2
	upClickG1Alt3
	upClickG2
	upClickG2Alt1
	upClickG2Alt2
	upClickG2Alt3
	upClickG3
	upClickG3Alt2
	upClickGCombined
	upClickGCombinedAlt1
	upClickGCombinedAlt2
	upClickGCombinedAlt3
)

// upClickField names a destination field in upClickFields; the
// subop field is read and discarded.
type upClickField int

const (
	upClickFieldCtrl upClickField = iota
	upClickFieldIndex
	upClickFieldID
	upClickFieldX
	upClickFieldZ
	upClickFieldSubop
	upClickFieldSelCombined
	upClickFieldSelSub
	upClickFieldSelObj
)

type upClickLayoutField struct {
	field upClickField
	read  upClickRead
}

// upClickSpec is one prot name's layout plus its emit rule. op is
// the 1-based op number for the numbered forms, 0 otherwise. emit
// returns forward=false for a packet that is dropped+counted
// (an unknown boat id).
type upClickSpec struct {
	op     int
	layout []upClickLayoutField
	emit   func(c *UpClicks, op int, f upClickFields) (opcode byte, body []byte, forward bool)
}

func upClickDecode(layout []upClickLayoutField, payload []byte) (upClickFields, error) {
	var f upClickFields
	r := &upClickCursor{data: payload}
	for _, lf := range layout {
		v := r.read(lf.read)
		switch lf.field {
		case upClickFieldCtrl:
			f.ctrl = v == 1
		case upClickFieldIndex:
			f.index = v
		case upClickFieldID:
			f.id = v
		case upClickFieldX:
			f.x = v
		case upClickFieldZ:
			f.z = v
		case upClickFieldSelCombined:
			f.selCombined = v
		case upClickFieldSelSub:
			f.selSub = v
		case upClickFieldSelObj:
			f.selObj = v
		case upClickFieldSubop:
		}
	}
	if err := r.done(); err != nil {
		return f, err
	}
	return f, nil
}

// Layout shorthands, one per field name.
func upClickCtrl(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldCtrl, read}
}
func upClickIndex(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldIndex, read}
}
func upClickID(read upClickRead) upClickLayoutField { return upClickLayoutField{upClickFieldID, read} }
func upClickX(read upClickRead) upClickLayoutField  { return upClickLayoutField{upClickFieldX, read} }
func upClickZ(read upClickRead) upClickLayoutField  { return upClickLayoutField{upClickFieldZ, read} }
func upClickSubop(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldSubop, read}
}
func upClickSelCombined(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldSelCombined, read}
}
func upClickSelSub(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldSelSub, read}
}
func upClickSelObj(read upClickRead) upClickLayoutField {
	return upClickLayoutField{upClickFieldSelObj, read}
}

// upClickSpecs is every numbered/targeted op form this slice
// owns, keyed by prot.GameClientProt name. Field order and
// transforms are the rev-242 rsprot decoders'; the U forms reuse
// the T layout (see the package comment above).
var upClickSpecs = map[string]upClickSpec{
	// NPC ops 1-5 and examine (6).
	"OPNPC1_V2": {1, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickIndex(upClickG2), upClickSubop(upClickG1Alt2)}, upClickEmitNpcOp},
	"OPNPC2_V2": {2, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickIndex(upClickG2Alt1), upClickSubop(upClickG1Alt1)}, upClickEmitNpcOp},
	"OPNPC3_V2": {3, []upClickLayoutField{upClickCtrl(upClickG1Alt1), upClickIndex(upClickG2), upClickSubop(upClickG1Alt1)}, upClickEmitNpcOp},
	"OPNPC4_V2": {4, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickSubop(upClickG1Alt3), upClickIndex(upClickG2)}, upClickEmitNpcOp},
	"OPNPC5_V2": {5, []upClickLayoutField{upClickSubop(upClickG1Alt3), upClickCtrl(upClickG1), upClickIndex(upClickG2Alt2)}, upClickEmitNpcOp},
	"OPNPC6":    {0, []upClickLayoutField{upClickID(upClickG2)}, upClickEmitExamineNpc},
	"OPNPCT":    {0, upClickNpcTargetLayout, upClickEmitNpcTarget},
	"OPNPCU":    {0, upClickNpcTargetLayout, upClickEmitNpcTarget},

	// Loc ops 1-5 (V2 two-byte id, V3 three-byte id), examine
	// (6, V1/V2), and targeted (T/U, V1/V2).
	"OPLOC1_V2": {1, []upClickLayoutField{upClickZ(upClickG2Alt3), upClickCtrl(upClickG1Alt3), upClickSubop(upClickG1Alt2), upClickID(upClickG2Alt2), upClickX(upClickG2Alt2)}, upClickEmitLocOp},
	"OPLOC2_V2": {2, []upClickLayoutField{upClickID(upClickG2), upClickZ(upClickG2), upClickX(upClickG2Alt2), upClickSubop(upClickG1), upClickCtrl(upClickG1Alt1)}, upClickEmitLocOp},
	"OPLOC3_V2": {3, []upClickLayoutField{upClickID(upClickG2), upClickCtrl(upClickG1), upClickZ(upClickG2Alt1), upClickX(upClickG2), upClickSubop(upClickG1Alt3)}, upClickEmitLocOp},
	"OPLOC4_V2": {4, []upClickLayoutField{upClickCtrl(upClickG1Alt1), upClickX(upClickG2Alt1), upClickZ(upClickG2Alt1), upClickSubop(upClickG1Alt3), upClickID(upClickG2)}, upClickEmitLocOp},
	"OPLOC5_V2": {5, []upClickLayoutField{upClickID(upClickG2Alt1), upClickCtrl(upClickG1Alt3), upClickZ(upClickG2), upClickSubop(upClickG1), upClickX(upClickG2)}, upClickEmitLocOp},
	"OPLOC1_V3": {1, []upClickLayoutField{upClickSubop(upClickG1Alt3), upClickZ(upClickG2), upClickX(upClickG2Alt3), upClickID(upClickG3), upClickCtrl(upClickG1)}, upClickEmitLocOp},
	"OPLOC2_V3": {2, []upClickLayoutField{upClickID(upClickG3Alt2), upClickX(upClickG2), upClickSubop(upClickG1Alt2), upClickZ(upClickG2Alt3), upClickCtrl(upClickG1Alt2)}, upClickEmitLocOp},
	"OPLOC3_V3": {3, []upClickLayoutField{upClickID(upClickG3Alt2), upClickZ(upClickG2Alt1), upClickX(upClickG2Alt3), upClickCtrl(upClickG1Alt1), upClickSubop(upClickG1Alt1)}, upClickEmitLocOp},
	"OPLOC4_V3": {4, []upClickLayoutField{upClickZ(upClickG2), upClickCtrl(upClickG1), upClickX(upClickG2), upClickSubop(upClickG1Alt3), upClickID(upClickG3Alt2)}, upClickEmitLocOp},
	"OPLOC5_V3": {5, []upClickLayoutField{upClickSubop(upClickG1Alt1), upClickCtrl(upClickG1Alt1), upClickID(upClickG3), upClickX(upClickG2Alt1), upClickZ(upClickG2Alt2)}, upClickEmitLocOp},
	"OPLOC6_V1": {0, []upClickLayoutField{upClickID(upClickG2Alt1)}, upClickEmitExamineLoc},
	"OPLOC6_V2": {0, []upClickLayoutField{upClickID(upClickG3Alt2)}, upClickEmitExamineLoc},
	"OPLOCT_V1": {0, upClickLocTargetLayoutV1, upClickEmitLocTarget},
	"OPLOCU_V1": {0, upClickLocTargetLayoutV1, upClickEmitLocTarget},
	"OPLOCT_V2": {0, upClickLocTargetLayoutV2, upClickEmitLocTarget},
	"OPLOCU_V2": {0, upClickLocTargetLayoutV2, upClickEmitLocTarget},

	// Ground-item ops 1-5, examine (6), and targeted (T/U).
	"OPOBJ1_V2": {1, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickX(upClickG2), upClickSubop(upClickG1Alt1), upClickID(upClickG2Alt1), upClickZ(upClickG2)}, upClickEmitObjOp},
	"OPOBJ2_V2": {2, []upClickLayoutField{upClickZ(upClickG2Alt2), upClickID(upClickG2Alt2), upClickCtrl(upClickG1), upClickSubop(upClickG1), upClickX(upClickG2Alt2)}, upClickEmitObjOp},
	"OPOBJ3_V2": {3, []upClickLayoutField{upClickZ(upClickG2Alt2), upClickSubop(upClickG1Alt2), upClickID(upClickG2Alt1), upClickCtrl(upClickG1Alt1), upClickX(upClickG2Alt3)}, upClickEmitObjOp},
	"OPOBJ4_V2": {4, []upClickLayoutField{upClickID(upClickG2Alt2), upClickSubop(upClickG1), upClickCtrl(upClickG1Alt1), upClickX(upClickG2Alt2), upClickZ(upClickG2Alt2)}, upClickEmitObjOp},
	"OPOBJ5_V2": {5, []upClickLayoutField{upClickID(upClickG2), upClickX(upClickG2), upClickSubop(upClickG1), upClickZ(upClickG2Alt3), upClickCtrl(upClickG1)}, upClickEmitObjOp},
	"OPOBJ6":    {0, []upClickLayoutField{upClickID(upClickG2), upClickZ(upClickG2Alt3), upClickX(upClickG2Alt3)}, upClickEmitExamineObj},
	"OPOBJT":    {0, upClickObjTargetLayout, upClickEmitObjTarget},
	"OPOBJU":    {0, upClickObjTargetLayout, upClickEmitObjTarget},

	// Player ops 1-8 and targeted (T/U). There is no OPPLAYER9/10
	// or examine form in the rev-242 table.
	"OPPLAYER1": {1, []upClickLayoutField{upClickCtrl(upClickG1Alt1), upClickIndex(upClickG2)}, upClickEmitPlayerOp},
	"OPPLAYER2": {2, []upClickLayoutField{upClickCtrl(upClickG1Alt2), upClickIndex(upClickG2)}, upClickEmitPlayerOp},
	"OPPLAYER3": {3, []upClickLayoutField{upClickIndex(upClickG2Alt2), upClickCtrl(upClickG1)}, upClickEmitPlayerOp},
	"OPPLAYER4": {4, []upClickLayoutField{upClickCtrl(upClickG1Alt1), upClickIndex(upClickG2)}, upClickEmitPlayerOp},
	"OPPLAYER5": {5, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickIndex(upClickG2Alt2)}, upClickEmitPlayerOp},
	"OPPLAYER6": {6, []upClickLayoutField{upClickIndex(upClickG2Alt1), upClickCtrl(upClickG1Alt2)}, upClickEmitPlayerOp},
	"OPPLAYER7": {7, []upClickLayoutField{upClickCtrl(upClickG1Alt3), upClickIndex(upClickG2)}, upClickEmitPlayerOp},
	"OPPLAYER8": {8, []upClickLayoutField{upClickIndex(upClickG2Alt2), upClickCtrl(upClickG1Alt3)}, upClickEmitPlayerOp},
	"OPPLAYERT": {0, upClickPlayerTargetLayout, upClickEmitPlayerTarget},
	"OPPLAYERU": {0, upClickPlayerTargetLayout, upClickEmitPlayerTarget},

	// World-entity (boat) ops 1-5; 6/T/U are dropped in Handle.
	"OPWORLDENTITY1": {1, []upClickLayoutField{upClickIndex(upClickG2), upClickCtrl(upClickG1)}, upClickEmitWorldEntityOp},
	"OPWORLDENTITY2": {2, []upClickLayoutField{upClickIndex(upClickG2Alt1), upClickCtrl(upClickG1Alt1)}, upClickEmitWorldEntityOp},
	"OPWORLDENTITY3": {3, []upClickLayoutField{upClickCtrl(upClickG1Alt1), upClickIndex(upClickG2Alt1)}, upClickEmitWorldEntityOp},
	"OPWORLDENTITY4": {4, []upClickLayoutField{upClickCtrl(upClickG1Alt2), upClickIndex(upClickG2Alt1)}, upClickEmitWorldEntityOp},
	"OPWORLDENTITY5": {5, []upClickLayoutField{upClickCtrl(upClickG1), upClickIndex(upClickG2Alt3)}, upClickEmitWorldEntityOp},
}

var upClickNpcTargetLayout = []upClickLayoutField{
	upClickCtrl(upClickG1Alt2), upClickSelObj(upClickG2Alt3),
	upClickSelCombined(upClickGCombinedAlt3), upClickSelSub(upClickG2),
	upClickIndex(upClickG2Alt1),
}

var upClickLocTargetLayoutV1 = []upClickLayoutField{
	upClickX(upClickG2), upClickSelObj(upClickG2Alt2), upClickZ(upClickG2Alt3),
	upClickSelSub(upClickG2Alt3), upClickCtrl(upClickG1Alt1),
	upClickSelCombined(upClickGCombined), upClickID(upClickG2),
}

var upClickLocTargetLayoutV2 = []upClickLayoutField{
	upClickX(upClickG2Alt1), upClickSelCombined(upClickGCombinedAlt2),
	upClickZ(upClickG2Alt1), upClickCtrl(upClickG1),
	upClickSelObj(upClickG2Alt3), upClickID(upClickG3Alt2),
	upClickSelSub(upClickG2Alt2),
}

var upClickObjTargetLayout = []upClickLayoutField{
	upClickSelObj(upClickG2), upClickSelCombined(upClickGCombinedAlt1),
	upClickZ(upClickG2Alt2), upClickSelSub(upClickG2Alt1),
	upClickID(upClickG2Alt2), upClickCtrl(upClickG1Alt2), upClickX(upClickG2Alt2),
}

var upClickPlayerTargetLayout = []upClickLayoutField{
	upClickCtrl(upClickG1Alt2), upClickSelCombined(upClickGCombinedAlt3),
	upClickSelObj(upClickG2Alt2), upClickSelSub(upClickG2Alt2),
	upClickIndex(upClickG2Alt2),
}

// TSPS emit rules, transcribed from WorldOps.kt and
// TspsClientPacket. Each op has its own field order and byte
// transforms; the ctrl byte preserves the client's per-click run
// inversion. A 3-byte loc id truncates to the TSPS packet's
// 16-bit id field, as Kotlin's u16 writers truncate it.

func upClickCtrlInt(ctrl bool) int {
	if ctrl {
		return 1
	}
	return 0
}

// TSPS NPC op opcodes by op 1-5. protocol's names are shifted:
// op 1 is NativeOpNpc1Alt (76) and op 5 is NativeOpNpc1 (57).
var upClickNpcOpOpcodes = []byte{
	protocol.NativeOpNpc1Alt, protocol.NativeOpNpc2, protocol.NativeOpNpc3,
	protocol.NativeOpNpc4, protocol.NativeOpNpc1,
}

func upClickEmitNpcOp(_ *UpClicks, op int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	switch op {
	case 1:
		w.u8(ctrl)
		w.u16AddLE(f.index)
	case 2:
		w.u16AddLE(f.index)
		w.u8(ctrl)
	case 3:
		w.u16Add(f.index)
		w.u8Neg(ctrl)
	case 4:
		w.u8Neg(ctrl)
		w.u16le(f.index)
	case 5:
		w.u8Add(ctrl)
		w.u16le(f.index)
	}
	return upClickNpcOpOpcodes[op-1], w.buf, true
}

func upClickEmitExamineNpc(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	w := &upClickWriter{}
	w.u16Add(f.id)
	return protocol.NativeExamineNpc, w.buf, true
}

var upClickLocOpOpcodes = []byte{
	protocol.NativeOpLoc1, protocol.NativeOpLoc2, protocol.NativeOpLoc3,
	protocol.NativeOpLoc4, protocol.NativeOpLoc5,
}

func upClickEmitLocOp(_ *UpClicks, op int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	switch op {
	case 1:
		w.u16Add(f.x)
		w.u16le(f.z)
		w.u8Neg(ctrl)
		w.u16AddLE(f.id)
	case 2:
		w.u16AddLE(f.x)
		w.u16AddLE(f.z)
		w.u8Sub(ctrl)
		w.u16(f.id)
	case 3:
		w.u16le(f.z)
		w.u16le(f.id)
		w.u16AddLE(f.x)
		w.u8Sub(ctrl)
	case 4:
		w.u16Add(f.x)
		w.u16le(f.id)
		w.u16Add(f.z)
		w.u8Neg(ctrl)
	case 5:
		w.u16(f.x)
		w.u8Add(ctrl)
		w.u16Add(f.z)
		w.u16Add(f.id)
	}
	return upClickLocOpOpcodes[op-1], w.buf, true
}

func upClickEmitExamineLoc(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	w := &upClickWriter{}
	w.u16AddLE(f.id)
	return protocol.NativeExamineLoc, w.buf, true
}

var upClickObjOpOpcodes = []byte{
	protocol.NativeOpObj1, protocol.NativeOpObj2, protocol.NativeOpObj3,
	protocol.NativeOpObj4, protocol.NativeOpObj5,
}

func upClickEmitObjOp(_ *UpClicks, op int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	switch op {
	case 1:
		w.u8Sub(ctrl)
		w.u16le(f.z)
		w.u16Add(f.id)
		w.u16Add(f.x)
	case 2:
		w.u16Add(f.x)
		w.u16le(f.z)
		w.u16(f.id)
		w.u8(ctrl)
	case 3:
		w.u16le(f.id)
		w.u16Add(f.x)
		w.u16AddLE(f.z)
		w.u8Sub(ctrl)
	case 4:
		w.u16AddLE(f.id)
		w.u16AddLE(f.z)
		w.u8Neg(ctrl)
		w.u16Add(f.x)
	case 5:
		w.u16Add(f.id)
		w.u16le(f.x)
		w.u16le(f.z)
		w.u8Sub(ctrl)
	}
	return upClickObjOpOpcodes[op-1], w.buf, true
}

func upClickEmitExamineObj(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	w := &upClickWriter{}
	w.u16(f.id)
	w.u16le(f.z)
	w.u16le(f.x)
	return protocol.NativeExamineObj, w.buf, true
}

var upClickPlayerOpOpcodes = []byte{
	protocol.NativeOpPlayer1, protocol.NativeOpPlayer2, protocol.NativeOpPlayer3,
	protocol.NativeOpPlayer4, protocol.NativeOpPlayer5, protocol.NativeOpPlayer6,
	protocol.NativeOpPlayer7, protocol.NativeOpPlayer8,
}

// upClickPlayerOpToTsps swaps ops 2 and 4 (PlayerOps): the
// client's Trade with is op 4, TSPS trades on option 2 and puts
// the Duel Arena's Challenge on 4.
func upClickPlayerOpToTsps(clientOp int) int {
	switch clientOp {
	case 2:
		return 4
	case 4:
		return 2
	default:
		return clientOp
	}
}

func upClickEmitPlayerOp(_ *UpClicks, op int, f upClickFields) (byte, []byte, bool) {
	op = upClickPlayerOpToTsps(op)
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	switch op {
	case 1, 3:
		w.u8Sub(ctrl)
		w.u16(f.index)
	case 2:
		w.u8(ctrl)
		w.u16(f.index)
	case 4, 6:
		w.u16(f.index)
		w.u8Neg(ctrl)
	case 5:
		w.u16AddLE(f.index)
		w.u8Sub(ctrl)
	case 7:
		w.u16Add(f.index)
		w.u8Sub(ctrl)
	case 8:
		w.u8(ctrl)
		w.u16Add(f.index)
	}
	return upClickPlayerOpOpcodes[op-1], w.buf, true
}

var upClickWorldEntityOpOpcodes = []byte{
	protocol.NativeOpWorldEntity1, protocol.NativeOpWorldEntity2,
	protocol.NativeOpWorldEntity3, protocol.NativeOpWorldEntity4,
	protocol.NativeOpWorldEntity5,
}

func upClickEmitWorldEntityOp(c *UpClicks, op int, f upClickFields) (byte, []byte, bool) {
	index := f.index
	if c.opts.WorldEntityIndex != nil {
		mapped, ok := c.opts.WorldEntityIndex(f.index)
		if !ok {
			return 0, nil, false
		}
		index = mapped
	}
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	switch op {
	case 1:
		w.u16le(index)
		w.u8Sub(ctrl)
	case 2:
		w.u16Add(index)
		w.u8Add(ctrl)
	case 3:
		w.u16(index)
		w.u8Neg(ctrl)
	case 4:
		w.u8Sub(ctrl)
		w.u16(index)
	case 5:
		w.u8Add(ctrl)
		w.u16le(index)
	}
	return upClickWorldEntityOpOpcodes[op-1], w.buf, true
}

// Targeted ops: item use from the inventory, spell otherwise.

func upClickEmitNpcTarget(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	if f.selCombined == upClickInventory {
		// OP_NPC_U: item on npc.
		w.u16AddLE(f.selSub)
		w.u8(ctrl)
		w.i32me(f.selCombined)
		w.u16le(f.selObj)
		w.u16AddLE(f.index)
		return protocol.NativeOpNpcU, w.buf, true
	}
	// OP_NPC_T: spell on npc.
	w.u16(f.index)
	w.i32le(f.selCombined)
	w.u16(f.selSub)
	w.u16Add(f.selObj)
	w.u8Add(ctrl)
	return protocol.NativeOpNpcT, w.buf, true
}

func upClickEmitLocTarget(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	if f.selCombined == upClickInventory {
		// OP_LOC_U: item on loc.
		w.u16AddLE(f.selSub)
		w.u16Add(f.id)
		w.i32le(f.selCombined)
		w.u8Sub(ctrl)
		w.u16le(f.x)
		w.u16(f.z)
		w.u16AddLE(f.selObj)
		return protocol.NativeOpLocU, w.buf, true
	}
	// OP_LOC_T: spell on loc.
	w.u16AddLE(f.z)
	w.u16Add(f.id)
	w.u16Add(f.selSub)
	w.i32le(f.selCombined)
	w.u16(f.x)
	w.u16le(f.selObj)
	w.u8Neg(ctrl)
	return protocol.NativeOpLocT, w.buf, true
}

func upClickEmitObjTarget(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	if f.selCombined == upClickInventory {
		// OP_OBJ_U: item on ground item.
		w.u16AddLE(f.id)
		w.u16Add(f.z)
		w.i32me(f.selCombined)
		w.u16Add(f.x)
		w.u16AddLE(f.selSub)
		w.u8Sub(ctrl)
		w.u16le(f.selObj)
		return protocol.NativeOpObjU, w.buf, true
	}
	// OP_OBJ_T: spell on ground item.
	w.i32le(f.selCombined)
	w.u16Add(f.selSub)
	w.u16Add(f.id)
	w.u16AddLE(f.x)
	w.u16(f.z)
	w.u8(ctrl)
	w.u16AddLE(f.selObj)
	return upClickOpObjT, w.buf, true
}

func upClickEmitPlayerTarget(_ *UpClicks, _ int, f upClickFields) (byte, []byte, bool) {
	ctrl := upClickCtrlInt(f.ctrl)
	w := &upClickWriter{}
	if f.selCombined == upClickInventory {
		// OP_PLAYER_U: item on player.
		w.u16AddLE(f.index)
		w.u16AddLE(f.selObj)
		w.u16Add(f.selSub)
		w.i32(f.selCombined)
		w.u8Add(ctrl)
		return protocol.NativeOpPlayerU, w.buf, true
	}
	// OP_PLAYER_T: spell on player.
	w.u8Neg(ctrl)
	w.u16le(f.selObj)
	w.u16le(f.selSub)
	w.i32ime(f.selCombined)
	w.u16le(f.index)
	return protocol.NativeOpPlayerT, w.buf, true
}

// upClickCursor reads OSRS payload fields with the rsprot byte
// transforms. Reads past the end record an error and return zero;
// done reports a short or over-long payload.
type upClickCursor struct {
	data []byte
	off  int
	err  error
}

func (r *upClickCursor) byte() int {
	if r.off >= len(r.data) {
		if r.err == nil {
			r.err = fmt.Errorf("payload %d bytes too short", len(r.data))
		}
		return 0
	}
	b := int(r.data[r.off])
	r.off++
	return b
}

func (r *upClickCursor) skip(n int) {
	for i := 0; i < n; i++ {
		r.byte()
	}
}

// done is nil only when every byte was consumed without overrun:
// fixed-size prot payloads must match their layout exactly.
func (r *upClickCursor) done() error {
	if r.err != nil {
		return r.err
	}
	if r.off != len(r.data) {
		return fmt.Errorf("payload %d bytes, layout reads %d", len(r.data), r.off)
	}
	return nil
}

func (r *upClickCursor) g1() int     { return r.byte() }
func (r *upClickCursor) g1Alt1() int { return (r.byte() - 128) & 0xff }
func (r *upClickCursor) g1Alt2() int { return (-r.byte()) & 0xff }
func (r *upClickCursor) g1Alt3() int { return (128 - r.byte()) & 0xff }

func (r *upClickCursor) g2() int { return r.byte()<<8 | r.byte() }
func (r *upClickCursor) g2Alt1() int {
	lo, hi := r.byte(), r.byte()
	return hi<<8 | lo
}
func (r *upClickCursor) g2Alt2() int {
	hi, lo := r.byte(), r.byte()
	return hi<<8 | (lo-128)&0xff
}
func (r *upClickCursor) g2Alt3() int {
	lo, hi := r.byte(), r.byte()
	return hi<<8 | (lo-128)&0xff
}

func (r *upClickCursor) g3() int { return r.byte()<<16 | r.byte()<<8 | r.byte() }
func (r *upClickCursor) g3Alt2() int {
	hi, lo, mid := r.byte(), r.byte(), r.byte()
	return hi<<16 | mid<<8 | lo
}

func (r *upClickCursor) g4() int {
	return int(int32(r.byte()<<24 | r.byte()<<16 | r.byte()<<8 | r.byte()))
}
func (r *upClickCursor) gCombined() int { return r.g4() }
func (r *upClickCursor) gCombinedAlt1() int {
	b0, b1, b2, b3 := r.byte(), r.byte(), r.byte(), r.byte()
	return int(int32(b3<<24 | b2<<16 | b1<<8 | b0))
}
func (r *upClickCursor) gCombinedAlt2() int {
	// Wire order b2 b1 b4 b3 (b1 low), the inverse of p4Alt2.
	w0, w1, w2, w3 := r.byte(), r.byte(), r.byte(), r.byte()
	return int(int32(w2<<24 | w3<<16 | w0<<8 | w1))
}
func (r *upClickCursor) gCombinedAlt3() int {
	// Wire order b3 b4 b1 b2 (b1 low), the inverse of p4Alt3.
	w0, w1, w2, w3 := r.byte(), r.byte(), r.byte(), r.byte()
	return int(int32(w1<<24 | w0<<16 | w3<<8 | w2))
}

func (r *upClickCursor) read(kind upClickRead) int {
	switch kind {
	case upClickG1:
		return r.g1()
	case upClickG1Alt1:
		return r.g1Alt1()
	case upClickG1Alt2:
		return r.g1Alt2()
	case upClickG1Alt3:
		return r.g1Alt3()
	case upClickG2:
		return r.g2()
	case upClickG2Alt1:
		return r.g2Alt1()
	case upClickG2Alt2:
		return r.g2Alt2()
	case upClickG2Alt3:
		return r.g2Alt3()
	case upClickG3:
		return r.g3()
	case upClickG3Alt2:
		return r.g3Alt2()
	case upClickGCombined:
		return r.gCombined()
	case upClickGCombinedAlt1:
		return r.gCombinedAlt1()
	case upClickGCombinedAlt2:
		return r.gCombinedAlt2()
	case upClickGCombinedAlt3:
		return r.gCombinedAlt3()
	}
	return 0
}

// upClickWriter builds a TSPS payload with the browser client's
// byte transforms (TspsWriter's): u8Add = v+128, u8Sub = 128-v,
// u8Neg = -v; u16Add = low+128 then high, u16AddLE = high then
// low+128, u16le little-endian; i32le little-endian, i32me and
// i32ime the middle-endian orders.
type upClickWriter struct{ buf []byte }

func (w *upClickWriter) u8(v int)    { w.buf = append(w.buf, byte(v)) }
func (w *upClickWriter) u8Add(v int) { w.u8(v + 128) }
func (w *upClickWriter) u8Sub(v int) { w.u8(128 - v) }
func (w *upClickWriter) u8Neg(v int) { w.u8(-v) }

func (w *upClickWriter) u16(v int) {
	w.u8(v >> 8)
	w.u8(v)
}
func (w *upClickWriter) u16le(v int) {
	w.u8(v)
	w.u8(v >> 8)
}
func (w *upClickWriter) u16Add(v int) {
	w.u8(v + 128)
	w.u8(v >> 8)
}
func (w *upClickWriter) u16AddLE(v int) {
	w.u8(v >> 8)
	w.u8(v + 128)
}

func (w *upClickWriter) i32(v int) {
	w.u16(v >> 16)
	w.u16(v)
}
func (w *upClickWriter) i32le(v int) {
	w.u16le(v)
	w.u16le(v >> 16)
}
func (w *upClickWriter) i32me(v int) {
	w.u8(v >> 8)
	w.u8(v)
	w.u8(v >> 24)
	w.u8(v >> 16)
}
func (w *upClickWriter) i32ime(v int) {
	w.u8(v >> 16)
	w.u8(v >> 24)
	w.u8(v)
	w.u8(v >> 8)
}
