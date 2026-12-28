package session

import (
	"fmt"
	"strconv"

	"osrs-go-server/internal/protocol"
)

// Up translator for the official client's interface packets
// (Phase 159 G5 slice C), transcribed from the Kotlin gateway's
// up/Upstream.kt interface/trade/misc branches plus
// up/PlayerDesign.kt (up_design.go): wire behaviour only. Each
// client packet becomes the TSPS packet the browser would send for
// the same action, framed and handed to Options.SendTsps; the only
// messages returned to the client are the ones an intercepted
// button produces (trade's count-dialog script).
//
// Incoming payload layouts are the rev-242 rsprot decoder layouts
// (If1Button, If3Button, IfSubOp, IfButtonD, IfButtonT,
// IfScriptTrigger, Resume*, CloseModal), recovered from the decoder
// classes in the local Gradle cache the same way down_interfaces.go
// recovered its encoders: field order plus the JagexByteBuf
// transforms, whose g* forms invert downWriter's p* forms:
//
//	g2      hi, lo          g2Alt1  lo, hi
//	g2Alt2  hi, lo+128      g2Alt3  lo+128, hi
//	g4      b4 b3 b2 b1     g4Alt1  b1 b2 b3 b4   (little-endian)
//	g4Alt2  b2 b1 b4 b3     g4Alt3  b3 b4 b1 b2
//
// (b1 is the low byte, b4 the high byte.) A combined id
// (interface<<16 | component) is read with the g4 variant the
// packet calls for. Sub/obj fields are shorts in rsprot, so 0xFFFF
// arrives as -1 and is written back as 0xFFFF; op fields are bytes.
//
// Misc mapping, as in Kotlin: the run orb (160:28) has no TSPS orb
// handler, so it toggles run varp 173 through VARP_TRANSMIT (191)
// from the mirror; the logout tab (182:8) and world-switcher logout
// (69:25) become LOGOUT (203), which the browser's CS2 sends
// directly; settings sliders (master/music/sound/area volumes)
// arrive as IF_SCRIPT_TRIGGER and pass through to TSPS's stored
// volume varps, and other settings buttons are ordinary
// IF_BUTTONX clicks TSPS's button handlers take. There is no
// client EMOTE or LOGOUT prot: emote and logout clicks are
// interface buttons, and UpIfaceEmotePacket/UpIfaceLogoutPacket
// build the TSPS packets for any coordinator path that needs them
// directly. Likewise IF_BUTTON1-10 are TSPS native opcodes, not
// client prots: an If3Button click goes out as IF_BUTTONX (91)
// with its op byte, as in Kotlin, and UpIfaceButtonNPacket builds
// the per-op native form.
//
// Trade buttons are claimed through Options.InterceptButton (or
// Options.Trade, whose Button/Count have exactly the seam shapes):
// accept/decline/offer/remove on 335/334/336 become TRADE_ACTION
// (180) inside DownTrade, and an Offer-X/Remove-X amount typed into
// the count dialog DownTrade opened is delivered back through
// RESUME_P_COUNTDIALOG instead of reaching TSPS. Unclaimed, a trade
// button is an ordinary IF_BUTTONX, as in Kotlin with no
// interceptor wired.

// UpIfaceOptions supplies the session facts the translator cannot
// derive from the packets. Every field may be nil, and nil fails
// closed as noted per field.
type UpIfaceOptions struct {
	// SendTsps queues one framed TSPS client packet (opcode byte,
	// length prefix where the protocol table calls for one, body)
	// towards the server. Nil drops every packet; packets still
	// report handled.
	SendTsps func(packet []byte)
	// InterceptButton claims an If3Button click before the
	// run-orb/logout/IF_BUTTONX mapping (trade). handled=false
	// leaves the click to the ordinary mapping; the returned
	// messages go to the client. Nil uses Trade, if set.
	InterceptButton func(combinedID, sub, obj, op int) (msgs []Message, handled bool)
	// InterceptCount claims a RESUME_P_COUNTDIALOG amount the
	// interceptor asked for itself (trade's Offer-X). True means
	// the amount does not reach TSPS. Nil uses Trade, if set.
	InterceptCount func(amount int) bool
	// Trade is the DownTrade translator whose Button and Count
	// claim the trade interface buttons and their count-dialog
	// amounts, used when the Intercept seams above are nil.
	Trade *DownTrade
	// WelcomeShown reports whether the welcome screen (378) is up
	// as a modal; closing it then means Play (378:72), the only
	// way TSPS leaves it. Nil is never shown.
	WelcomeShown func() bool
	// Varp reads the session varp mirror (the run orb toggles
	// varp 173 from its mirrored value). Nil reads every varp as
	// 0, so the orb always transmits run on.
	Varp func(id int) int32
	// IdentKitCount is the number of identkits in the cache, to
	// validate an UPDATE_PLAYER_MODEL_V2 design before passing it
	// on (up_design.go). Zero accepts only a design with no kits.
	IdentKitCount int
	// OnDrop counts a packet dropped without a TSPS equivalent
	// (an unrecognised player-model layout) by prot name.
	OnDrop func(name string)
}

// UpInterface is the interface/trade/misc up translator. Not safe
// for concurrent use; one session goroutine owns it, as in Kotlin.
type UpInterface struct {
	opts    UpIfaceOptions
	dropped map[string]int
}

// Dropped counts packets dropped without a TSPS equivalent, by
// prot name, as the sibling up translators report theirs.
func (u *UpInterface) Dropped() map[string]int { return u.dropped }

// NewUpInterface builds the translator over opts.
func NewUpInterface(opts UpIfaceOptions) *UpInterface {
	return &UpInterface{opts: opts}
}

const (
	upIfaceInventory        = 149 << 16
	upIfaceRunOrb           = 160<<16 | 28
	upIfaceRunVarp          = 173
	upIfaceLogoutTabButton  = 182<<16 | 8
	upIfaceWorldSwitcherOut = 69<<16 | 25
	upIfaceWelcomePlay      = 378<<16 | 72
	upIfaceNone             = 0xffff
)

// Handle translates one client packet by GameClientProt name and
// unmasked payload (opcode and length prefix removed). handled is
// false for names this translator does not own. A malformed owned
// packet returns an error and sends nothing: parsing completes
// before anything is queued.
func (u *UpInterface) Handle(name string, payload []byte) (msgs []Message, handled bool, err error) {
	r := &upIfaceReader{data: payload}
	switch name {
	case "IF_BUTTON":
		combinedID := r.g4()
		if err := r.done(4); err != nil {
			return nil, true, err
		}
		return nil, true, u.send(upIfaceWriter{}.i32(combinedID), protocol.NativeIfButton)
	case "IF_BUTTONX":
		combinedID := r.g4()
		sub := upIfaceS16(r.g2())
		obj := upIfaceS16(r.g2())
		op := upIfaceS8(r.g1())
		if err := r.done(9); err != nil {
			return nil, true, err
		}
		msgs, err := u.button(int(combinedID), sub, obj, op)
		return msgs, true, err
	case "IF_SUBOP":
		combinedID := r.g4()
		sub := upIfaceS16(r.g2())
		obj := upIfaceS16(r.g2())
		op := upIfaceS8(r.g1())
		subop := upIfaceS8(r.g1())
		if err := r.done(10); err != nil {
			return nil, true, err
		}
		w := upIfaceWriter{}.i32(combinedID).u16(sub).u16(obj).u8(op).u8(subop)
		return nil, true, u.send(w, protocol.NativeIfButtonSub)
	case "IF_BUTTOND":
		// Wire order: targetObj, selectedSub, selectedObj,
		// targetCombinedId, targetSub, selectedCombinedId.
		targetObj := upIfaceS16(r.g2())
		selectedSub := upIfaceS16(r.g2Alt3())
		selectedObj := upIfaceS16(r.g2Alt2())
		targetCombinedID := r.g4()
		targetSub := upIfaceS16(r.g2Alt2())
		selectedCombinedID := r.g4Alt2()
		if err := r.done(16); err != nil {
			return nil, true, err
		}
		return nil, true, u.drag(int(selectedCombinedID), selectedSub, selectedObj,
			int(targetCombinedID), targetSub, targetObj)
	case "IF_BUTTONT":
		// Wire order: targetCombinedId, selectedObj,
		// selectedCombinedId, selectedSub, targetSub, targetObj.
		targetCombinedID := r.g4()
		selectedObj := upIfaceS16(r.g2Alt2())
		selectedCombinedID := r.g4Alt2()
		selectedSub := upIfaceS16(r.g2Alt2())
		targetSub := upIfaceS16(r.g2Alt1())
		targetObj := upIfaceS16(r.g2())
		if err := r.done(16); err != nil {
			return nil, true, err
		}
		return nil, true, u.target(int(selectedCombinedID), selectedSub, selectedObj,
			int(targetCombinedID), targetSub, targetObj)
	case "IF_SCRIPT_TRIGGER":
		// Wire order: obj, crc, combinedId, sub, then the script
		// argument bytes verbatim.
		obj := upIfaceS16(r.g2Alt2())
		crc := r.g4Alt1()
		combinedID := r.g4Alt1()
		sub := upIfaceS16(r.g2Alt2())
		args := r.rest()
		if r.err != nil {
			return nil, true, r.err
		}
		return nil, true, u.scriptTrigger(int(combinedID), sub, obj, crc, args)
	case "RESUME_PAUSEBUTTON":
		sub := upIfaceS16(r.g2Alt2())
		combinedID := r.g4Alt3()
		if err := r.done(6); err != nil {
			return nil, true, err
		}
		w := upIfaceWriter{}.u16AddLE(sub).i32(combinedID)
		return nil, true, u.send(w, protocol.NativeResumePausebutton)
	case "RESUME_P_COUNTDIALOG":
		count := r.g4()
		if err := r.done(4); err != nil {
			return nil, true, err
		}
		if u.interceptCount(int(count)) {
			return nil, true, nil
		}
		w := upIfaceWriter{}.i32(count)
		return nil, true, u.send(w, protocol.ClientResumeCountdialog)
	case "RESUME_P_LONGDIALOG":
		count := r.g8()
		if err := r.done(8); err != nil {
			return nil, true, err
		}
		// TSPS's count dialog takes an int; a long count clamps.
		clamped := min(max(count, 0), 0x7fffffff)
		w := upIfaceWriter{}.i32(int32(clamped))
		return nil, true, u.send(w, protocol.ClientResumeCountdialog)
	case "RESUME_P_OBJDIALOG":
		// Object search answers use the item-selection input route:
		// the obj id as a name-dialog string.
		obj := r.g2()
		if err := r.done(2); err != nil {
			return nil, true, err
		}
		w := upIfaceWriter{}.str(strconv.Itoa(obj))
		return nil, true, u.send(w, protocol.ClientResumeNamedialog)
	case "RESUME_P_NAMEDIALOG":
		name := r.gjstr()
		if r.err != nil {
			return nil, true, r.err
		}
		w := upIfaceWriter{}.str(name)
		return nil, true, u.send(w, protocol.ClientResumeNamedialog)
	case "RESUME_P_STRINGDIALOG":
		text := r.gjstr()
		if r.err != nil {
			return nil, true, r.err
		}
		w := upIfaceWriter{}.str(text)
		return nil, true, u.send(w, protocol.ClientResumeStringdialog)
	case "CLOSE_MODAL":
		if err := r.done(0); err != nil {
			return nil, true, err
		}
		// The client closes modals itself (Escape, a close button)
		// and then tells the server. On the welcome screen TSPS
		// would leave the player on the login root without a
		// gameframe, so closing it means Play.
		if u.opts.WelcomeShown != nil && u.opts.WelcomeShown() {
			return nil, true, u.send(upIfaceButtonX(upIfaceWelcomePlay, upIfaceNone, upIfaceNone, 1),
				protocol.NativeIfButtonX)
		}
		return nil, true, u.send(upIfaceWriter{}, protocol.NativeIfClose)
	case "UPDATE_PLAYER_MODEL_V2":
		return nil, true, u.playerModel(payload)
	default:
		return nil, false, nil
	}
}

// button is an If3Button click: an interceptor (trade) first, then
// the run orb and logout buttons, else IF_BUTTONX.
func (u *UpInterface) button(combinedID, sub, obj, op int) ([]Message, error) {
	if msgs, handled := u.interceptButton(combinedID, sub, obj, op); handled {
		return msgs, nil
	}
	switch combinedID {
	case upIfaceRunOrb:
		// The browser sets the run varp itself and transmits it;
		// TSPS has no orb handler.
		var current int32
		if u.opts.Varp != nil {
			current = u.opts.Varp(upIfaceRunVarp)
		}
		w := upIfaceWriter{}.u16(upIfaceRunVarp).i32(1 - current)
		return nil, u.send(w, protocol.ClientVarpTransmit)
	case upIfaceLogoutTabButton, upIfaceWorldSwitcherOut:
		// The browser's CS2 LOGOUT op sends LOGOUT; the official
		// client sends the button.
		return nil, u.send(upIfaceWriter{}, protocol.ClientLogout)
	default:
		return nil, u.send(upIfaceButtonX(combinedID, sub, obj, op), protocol.NativeIfButtonX)
	}
}

func (u *UpInterface) interceptButton(combinedID, sub, obj, op int) ([]Message, bool) {
	if u.opts.InterceptButton != nil {
		return u.opts.InterceptButton(combinedID, sub, obj, op)
	}
	if u.opts.Trade != nil {
		return u.opts.Trade.Button(combinedID, sub, obj, op)
	}
	return nil, false
}

func (u *UpInterface) interceptCount(amount int) bool {
	if u.opts.InterceptCount != nil {
		return u.opts.InterceptCount(amount)
	}
	if u.opts.Trade != nil {
		return u.opts.Trade.Count(amount)
	}
	return false
}

// drag is IF_BUTTOND. An inventory drag is the browser's own
// INVENTORY_MOVE; any other drag is TSPS's native IF_BUTTOND (1),
// whose fields are the dropped-on obj, target component, dragged
// obj, source slot, source component and target slot, each with
// its own transform.
func (u *UpInterface) drag(selectedCombinedID, selectedSub, selectedObj, targetCombinedID, targetSub, targetObj int) error {
	if selectedCombinedID == upIfaceInventory && targetCombinedID == upIfaceInventory {
		w := upIfaceWriter{}.u16(selectedSub).u16(targetSub)
		return u.send(w, protocol.ClientInventoryMove)
	}
	// Onto another slot of the same component the client swaps the
	// slots on screen before it sends, so the objs come from the
	// swapped slots: the dragged item is the target's (RuneLite's
	// recorded bank drags). Where nothing is swapped (a bank tab,
	// or the empty space after a tab's items) the target has no
	// obj and they are as sent. TSPS checks the dragged item
	// against the slot it came from.
	swapped := selectedCombinedID == targetCombinedID && targetObj != -1 && targetObj != upIfaceNone
	dragged, droppedOn := selectedObj, targetObj
	if swapped {
		dragged, droppedOn = targetObj, selectedObj
	}
	w := upIfaceWriter{}.
		u16le(droppedOn).
		i32le(int32(targetCombinedID)).
		u16(dragged).
		u16AddLE(selectedSub).
		i32me(int32(selectedCombinedID)).
		u16le(targetSub)
	return u.send(w, protocol.NativeIfButtond)
}

// target is IF_BUTTONT: a selected component used on another.
// Inventory on inventory is the browser's INVENTORY_USE_ON; the
// rest is TSPS's native IF_BUTTONT (90).
func (u *UpInterface) target(selectedCombinedID, selectedSub, selectedObj, targetCombinedID, targetSub, targetObj int) error {
	if selectedCombinedID == upIfaceInventory && targetCombinedID == upIfaceInventory {
		// The browser's item-on-item form: slot, item, use type 4
		// (on inventory), no tile, no level, target slot and item.
		w := upIfaceWriter{}.
			u16(selectedSub).u16(selectedObj).
			u8(4).u16(0).u8(0).u8(0).
			u16(targetSub).u16(targetObj)
		return u.send(w, protocol.ClientInventoryUseOn)
	}
	w := upIfaceWriter{}.
		i32ime(int32(targetCombinedID)).
		u16AddLE(targetSub).
		i32le(int32(selectedCombinedID)).
		u16le(selectedSub).
		u16(selectedObj).
		u16AddLE(targetObj)
	return u.send(w, protocol.NativeIfButtont)
}

// scriptTrigger is IF_SCRIPT_TRIGGER as TSPS's IF_TRIGGEROPLOCAL
// (30): a u16 body length inside the var-short framing, then
// little-endian crc, sub, component and obj, then the argument
// bytes verbatim. The settings volume sliders ride this packet.
func (u *UpInterface) scriptTrigger(combinedID, sub, obj int, crc int32, args []byte) error {
	body := upIfaceWriter{}.
		i32le(crc).
		u16le(sub).
		i32le(int32(combinedID)).
		u16le(obj).
		bytes(args)
	w := upIfaceWriter{}.u16(len(body.buf)).bytes(body.buf)
	return u.send(w, protocol.NativeIfTriggeroplocal)
}

// send frames one TSPS packet per the protocol length table and
// queues it. A nil SendTsps drops it.
func (u *UpInterface) send(w upIfaceWriter, opcode byte) error {
	packet, err := upIfaceFrame(opcode, w.buf)
	if err != nil {
		return err
	}
	if u.opts.SendTsps != nil {
		u.opts.SendTsps(packet)
	}
	return nil
}

func (u *UpInterface) drop(name string) {
	if u.dropped == nil {
		u.dropped = map[string]int{}
	}
	u.dropped[name]++
	if u.opts.OnDrop != nil {
		u.opts.OnDrop(name)
	}
}

// upIfaceButtonX is the IF_BUTTONX body: component, slot (0xFFFF
// none), obj (-1 none) and op.
func upIfaceButtonX(combinedID, sub, obj, op int) upIfaceWriter {
	return upIfaceWriter{}.i32(int32(combinedID)).u16(sub).u16(obj).u8(op)
}

// upIfaceButtonNOpcodes is IF_BUTTON1..IF_BUTTON10 in op order.
var upIfaceButtonNOpcodes = [...]byte{
	protocol.NativeIfButton1, protocol.NativeIfButton2,
	protocol.NativeIfButton3, protocol.NativeIfButton4,
	protocol.NativeIfButton5, protocol.NativeIfButton6,
	protocol.NativeIfButton7, protocol.NativeIfButton8,
	protocol.NativeIfButton9, protocol.NativeIfButton10,
}

// UpIfaceButtonNPacket frames the TSPS native IF_BUTTON<op> packet
// (op 1-10): component, slot and obj, the op carried by the
// opcode. ok is false outside 1-10. The If3Button path sends
// IF_BUTTONX instead, as in Kotlin; this is for a coordinator that
// wants the per-op form.
func UpIfaceButtonNPacket(op, combinedID, sub, obj int) ([]byte, bool) {
	if op < 1 || op > len(upIfaceButtonNOpcodes) {
		return nil, false
	}
	w := upIfaceWriter{}.i32(int32(combinedID)).u16(sub).u16(obj)
	packet, err := upIfaceFrame(upIfaceButtonNOpcodes[op-1], w.buf)
	return packet, err == nil
}

// UpIfaceEmotePacket frames TSPS's EMOTE (254): emote index and
// the loop flag. The official client has no emote prot — emote
// clicks are interface buttons — so this is for a coordinator path
// that synthesises one.
func UpIfaceEmotePacket(index int, loop bool) []byte {
	loopByte := 0
	if loop {
		loopByte = 1
	}
	w := upIfaceWriter{}.u16(index).u8(loopByte)
	packet, _ := upIfaceFrame(protocol.ClientEmote, w.buf)
	return packet
}

// UpIfaceLogoutPacket frames TSPS's LOGOUT (203), the packet the
// logout buttons map to.
func UpIfaceLogoutPacket() []byte {
	packet, _ := upIfaceFrame(protocol.ClientLogout, nil)
	return packet
}

// upIfaceFrame frames one TSPS client packet: opcode byte, then
// the length prefix protocol.ClientPacketLength calls for (-1
// var-byte, -2 var-short big-endian, otherwise the fixed body
// length, which the body must match).
func upIfaceFrame(opcode byte, body []byte) ([]byte, error) {
	length, ok := protocol.ClientPacketLength(opcode)
	if !ok {
		return nil, fmt.Errorf("session: unknown TSPS client opcode %d", opcode)
	}
	switch length {
	case -1:
		if len(body) > 0xff {
			return nil, fmt.Errorf("session: TSPS client packet %d body %d exceeds byte length", opcode, len(body))
		}
		return append([]byte{opcode, byte(len(body))}, body...), nil
	case -2:
		if len(body) > 0xffff {
			return nil, fmt.Errorf("session: TSPS client packet %d body %d exceeds short length", opcode, len(body))
		}
		return append([]byte{opcode, byte(len(body) >> 8), byte(len(body))}, body...), nil
	default:
		if len(body) != length {
			return nil, fmt.Errorf("session: TSPS client packet %d body %d, want fixed %d", opcode, len(body), length)
		}
		return append([]byte{opcode}, body...), nil
	}
}

// upIfaceWriter builds one TSPS packet body with the transforms
// TSPS's reader names (ClientProtocol.ts), as Kotlin's TspsWriter.
type upIfaceWriter struct{ buf []byte }

func (w upIfaceWriter) u8(v int) upIfaceWriter { w.buf = append(w.buf, byte(v)); return w }

func (w upIfaceWriter) u16(v int) upIfaceWriter { return w.u8(v >> 8).u8(v) }

func (w upIfaceWriter) i32(v int32) upIfaceWriter {
	return w.u16(int(v >> 16)).u16(int(v))
}

// u16le is little-endian; u16AddLE is TSPS's shortAddLE: the high
// byte, then the low byte + 128.
func (w upIfaceWriter) u16le(v int) upIfaceWriter    { return w.u8(v).u8(v >> 8) }
func (w upIfaceWriter) u16AddLE(v int) upIfaceWriter { return w.u8(v >> 8).u8(v + 128) }

func (w upIfaceWriter) i32le(v int32) upIfaceWriter {
	return w.u16le(int(v)).u16le(int(v >> 16))
}

// i32me is TSPS's intME: bytes 2, 1, 4, 3 of the big-endian value.
// i32ime is intIME: bytes 3, 4, 1, 2.
func (w upIfaceWriter) i32me(v int32) upIfaceWriter {
	return w.u8(int(v >> 8)).u8(int(v)).u8(int(v >> 24)).u8(int(v >> 16))
}

func (w upIfaceWriter) i32ime(v int32) upIfaceWriter {
	return w.u8(int(v >> 16)).u8(int(v >> 24)).u8(int(v)).u8(int(v >> 8))
}

// str is a NUL-terminated Latin-1 string, bytes one to one.
func (w upIfaceWriter) str(s string) upIfaceWriter {
	for _, r := range s {
		if r > 0xff {
			w = w.u8('?')
		} else {
			w = w.u8(int(r))
		}
	}
	return w.u8(0)
}

func (w upIfaceWriter) bytes(b []byte) upIfaceWriter {
	w.buf = append(w.buf, b...)
	return w
}

// upIfaceReader reads one client payload with the rsprot g*
// transforms. Reads past the end set err and return zero; done
// checks the fixed payload length the prot table declares.
type upIfaceReader struct {
	data []byte
	off  int
	err  error
}

func (r *upIfaceReader) byte() int {
	if r.off >= len(r.data) {
		if r.err == nil {
			r.err = fmt.Errorf("session: client payload of %d bytes overrun", len(r.data))
		}
		return 0
	}
	b := int(r.data[r.off])
	r.off++
	return b
}

func (r *upIfaceReader) g1() int { return r.byte() }

func (r *upIfaceReader) g2() int     { return r.byte()<<8 | r.byte() }
func (r *upIfaceReader) g2Alt1() int { return r.byte() | r.byte()<<8 }
func (r *upIfaceReader) g2Alt2() int { hi, lo := r.byte(), r.byte(); return hi<<8 | (lo-128)&0xff }
func (r *upIfaceReader) g2Alt3() int { lo, hi := r.byte(), r.byte(); return (lo-128)&0xff | hi<<8 }

func (r *upIfaceReader) g4() int32 {
	return int32(r.byte())<<24 | int32(r.byte())<<16 | int32(r.byte())<<8 | int32(r.byte())
}

func (r *upIfaceReader) g4Alt1() int32 {
	return int32(r.byte()) | int32(r.byte())<<8 | int32(r.byte())<<16 | int32(r.byte())<<24
}

func (r *upIfaceReader) g4Alt2() int32 {
	b2, b1, b4, b3 := r.byte(), r.byte(), r.byte(), r.byte()
	return int32(b4)<<24 | int32(b3)<<16 | int32(b2)<<8 | int32(b1)
}

func (r *upIfaceReader) g4Alt3() int32 {
	b3, b4, b1, b2 := r.byte(), r.byte(), r.byte(), r.byte()
	return int32(b4)<<24 | int32(b3)<<16 | int32(b2)<<8 | int32(b1)
}

func (r *upIfaceReader) g8() int64 {
	var v int64
	for i := 0; i < 8; i++ {
		v = v<<8 | int64(r.byte())
	}
	return v
}

// gjstr is a NUL-terminated string, Cp1252 bytes one to one (the
// 0x80-0x9F range differs from TSPS's Latin-1; the raw byte is
// kept, as down_interfaces.go keeps it). Bytes after the NUL are
// ignored, as rsprot's decoder leaves them unread.
func (r *upIfaceReader) gjstr() string {
	start := r.off
	for r.off < len(r.data) && r.data[r.off] != 0 {
		r.off++
	}
	if r.off >= len(r.data) {
		if r.err == nil {
			r.err = fmt.Errorf("session: unterminated string in client payload of %d bytes", len(r.data))
		}
		return ""
	}
	s := string(r.data[start:r.off])
	r.off++
	return s
}

func (r *upIfaceReader) rest() []byte {
	if r.err != nil {
		return nil
	}
	rest := r.data[r.off:]
	r.off = len(r.data)
	return rest
}

// done reports a malformed fixed-size payload: an overrun, or a
// length other than the prot table's.
func (r *upIfaceReader) done(want int) error {
	if r.err != nil {
		return r.err
	}
	if len(r.data) != want {
		return fmt.Errorf("session: client payload %d bytes, want %d", len(r.data), want)
	}
	return nil
}

// upIfaceS16 sign-extends a short field (0xFFFF is -1, no slot/obj).
func upIfaceS16(v int) int { return int(int16(v)) }

// upIfaceS8 sign-extends a byte field (the op).
func upIfaceS8(v int) int { return int(int8(v)) }
