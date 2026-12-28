package session

// The varp mirror: the session's copy of every varp, transcribed from
// the Kotlin gateway's session/VarpMirror.kt (wire behaviour only).
// TSPS sends varbits on their own, which OSRS cannot carry, so a
// varbit change is written into its varp here and the whole varp goes
// to the client as VARP_SMALL (value fits a signed byte) or
// VARP_LARGE.
//
// The cache facts this needs (how many varps the client has room for,
// and each varbit's varp/lsb/msb) come through VarTypes; the Go
// gateway has no cache config reader yet, so the coordinator must
// supply one (StaticVarTypes is the in-memory form for tests and for
// a cache loader to fill). With no VarTypes the mirror degrades:
// varps pass through unchecked apart from the u16 id range (so TSPS's
// own internal varp ids past the cache count would leak to the
// client instead of being dropped) and varbits are dropped, since
// there is no definition to fold them into a varp with. That is a
// wiring gap, not intended behaviour.

// VarbitDef is one cache varbit definition: the varp it lives in and
// the inclusive bit range it occupies there.
type VarbitDef struct {
	Varp int
	LSB  int
	MSB  int
}

// Mask is the varbit's value mask, -1 for a full-width (32-bit)
// varbit.
func (d VarbitDef) Mask() int32 {
	if d.MSB-d.LSB >= 31 {
		return -1
	}
	return int32(1<<(d.MSB-d.LSB+1)) - 1
}

// VarTypes is the cache var configuration the mirror needs.
type VarTypes interface {
	// VarpCount is how many varps the client has room for; TSPS uses
	// ids past it for its own state, and those are dropped.
	VarpCount() int
	// Varbit returns the definition for a varbit id, false if the
	// cache has none (or its varp is unset).
	Varbit(id int) (VarbitDef, bool)
}

// StaticVarTypes is a VarTypes backed by plain data.
type StaticVarTypes struct {
	Count   int
	Varbits map[int]VarbitDef
}

func (s StaticVarTypes) VarpCount() int { return s.Count }

func (s StaticVarTypes) Varbit(id int) (VarbitDef, bool) {
	def, ok := s.Varbits[id]
	if !ok || def.Varp < 0 {
		return VarbitDef{}, false
	}
	return def, true
}

// VarpMirror holds the session's varp values. Not safe for
// concurrent use; one session goroutine owns it, as in Kotlin.
type VarpMirror struct {
	types VarTypes
	varps map[int]int32
}

// NewVarpMirror builds a mirror over types (nil degrades as
// described above).
func NewVarpMirror(types VarTypes) *VarpMirror {
	return &VarpMirror{types: types, varps: make(map[int]int32)}
}

// Get is the mirrored value of a varp, 0 if never set.
func (m *VarpMirror) Get(varp int) int32 { return m.varps[varp] }

// GetVarbit is the mirrored value of a varbit, 0 if it has no
// definition. The upstream translator reads e.g. the trade-quantity
// varbit through here.
func (m *VarpMirror) GetVarbit(varbit int) int32 {
	if m.types == nil {
		return 0
	}
	def, ok := m.types.Varbit(varbit)
	if !ok {
		return 0
	}
	return int32(uint32(m.varps[def.Varp])>>uint(def.LSB)) & def.Mask()
}

// SetVarp records value and returns the VARP_SMALL/VARP_LARGE
// message for it. ok is false for an id the client has no room for
// (past the cache varp count); the caller drop-counts it.
func (m *VarpMirror) SetVarp(varp int, value int32) (Message, bool) {
	if m.types != nil {
		if varp < 0 || varp >= m.types.VarpCount() {
			return Message{}, false
		}
	} else if varp < 0 || varp > 0xffff {
		return Message{}, false
	}
	m.varps[varp] = value
	return encodeVarp(varp, value), true
}

// SetVarbit folds value into its varp in the mirror and returns the
// whole-varp message. ok is false when the varbit has no definition
// (or no VarTypes is wired). A value that does not fit the varbit's
// bits is written as 0, as TSPS itself writes it.
func (m *VarpMirror) SetVarbit(varbit int, value int32) (Message, bool) {
	if m.types == nil {
		return Message{}, false
	}
	def, ok := m.types.Varbit(varbit)
	if !ok {
		return Message{}, false
	}
	mask := def.Mask()
	bits := value
	if mask != -1 && (value < 0 || value > mask) {
		bits = 0
	}
	current := m.varps[def.Varp]
	updated := (current &^ (mask << uint(def.LSB))) | ((bits & mask) << uint(def.LSB))
	return m.SetVarp(def.Varp, updated)
}

// encodeVarp is VARP_SMALL for a signed-byte value, VARP_LARGE
// otherwise. Wire forms (rsprot VarpSmall/VarpLarge encoders,
// rev 242): VARP_SMALL is p1(value) then p2Alt3(id); VARP_LARGE is
// p4Alt2(value) then p2(id). See down_interfaces.go for the p*
// transform definitions.
func encodeVarp(id int, value int32) Message {
	w := &downWriter{}
	if value >= -128 && value <= 127 {
		w.p1(int(value))
		w.p2Alt3(id)
		return Message{Name: "VARP_SMALL", Payload: w.buf}
	}
	w.p4Alt2(value)
	w.p2(id)
	return Message{Name: "VARP_LARGE", Payload: w.buf}
}

// encodeVarpLong is VARP_LONG: p2Alt3(id), then the value's high and
// low halves as p4Alt3 each. It bypasses the mirror and the varp
// count check, as the Kotlin translator sends it directly.
func encodeVarpLong(id int, value int64) Message {
	w := &downWriter{}
	w.p2Alt3(id)
	w.p4Alt3(int32(value >> 32))
	w.p4Alt3(int32(value))
	return Message{Name: "VARP_LONG", Payload: w.buf}
}
