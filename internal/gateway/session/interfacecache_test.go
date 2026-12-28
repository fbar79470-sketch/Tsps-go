package session

import "testing"

// The login disconnect after the varp fix: the TSPS login burst
// carries an IF_SETTEXT to flat widget uid 5857 (interface 0,
// component 5857 — a 317-style id the rev-242 client has no
// component for). With DownHooks.Exists nil it reached the real
// client unchecked, which threw once the scene loaded and the
// buffered packets processed (~1.75 s after login). Kotlin's
// InterfaceComponents drops updates aimed at components the
// client does not have; with LoadInterfaceComponents wired, so
// does Go.
func TestMissingComponentUpdateDropped(t *testing.T) {
	components := &InterfaceComponents{components: map[int]bool{
		593<<16 | 23: true, // a real login-burst IF_SETHIDE target
	}}
	d := NewDownInterfaces(DownHooks{Exists: components.Exists})
	if d.exists(5857) {
		t.Error("exists(5857) = true, want flat widget id missing")
	}
	if !d.exists(593<<16 | 23) {
		t.Error("exists(593:23) = false, want present component")
	}
	var nilComponents *InterfaceComponents
	if nilComponents.Exists(593<<16 | 23) {
		t.Error("nil InterfaceComponents.Exists = true, want false")
	}
}

func TestDecodeEnumIntValues(t *testing.T) {
	// Redirect-enum shape: key type, value type, default int,
	// then int entries (opcode 6). 161:76 -> 165:40 style keys.
	data := []byte{
		1, 105, // key type 'i'
		2, 105, // value type 'i'
		4, 0, 0, 0, 0, // default
		6, 0, 2, // two int entries
		0, 161, 0, 76, 0, 165, 0, 40,
		0, 161, 0, 77, 0, 165, 0, 41,
		0,
	}
	values := decodeEnumIntValues(data)
	if values[161<<16|76] != 165<<16|40 || values[161<<16|77] != 165<<16|41 {
		t.Errorf("decodeEnumIntValues = %v, want redirect entries", values)
	}
	// String entries (opcode 5) are skipped, int entries after
	// them still decode.
	data = []byte{
		5, 0, 1, 0, 0, 0, 7, 'x', 0,
		6, 0, 1, 0, 0, 0, 9, 0, 0, 0, 10,
		0,
	}
	if values := decodeEnumIntValues(data); values[9] != 10 || len(values) != 1 {
		t.Errorf("decodeEnumIntValues with strings = %v, want {9:10}", values)
	}
	if values := decodeEnumIntValues(nil); len(values) != 0 {
		t.Errorf("decodeEnumIntValues(nil) = %v, want empty", values)
	}
	if values := decodeEnumIntValues([]byte{99}); len(values) != 0 {
		t.Errorf("decodeEnumIntValues(bad opcode) = %v, want empty", values)
	}
	var nilEnums *EnumTypes
	if _, ok := nilEnums.Lookup(1129, 161<<16|76); ok {
		t.Error("nil EnumTypes.Lookup ok, want miss")
	}
}
