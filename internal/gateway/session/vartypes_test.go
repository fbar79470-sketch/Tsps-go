package session

import (
	"bytes"
	"testing"
)

// The live login disconnect: the TSPS login burst carries varps
// 7990-7999 (TSPS-internal state) against a rev-242 cache with
// 6246 varps. With no VarTypes wired the mirror sent them and the
// real client indexed past its varp array and closed the
// connection ~1.7 s after login, once the scene loaded and the
// buffered packets processed. Kotlin's VarpMirror drops ids at or
// past the cache varp count; with LoadVarTypes wired, so does Go.
func TestVarpMirrorDropsInternalVarpsPastCacheCount(t *testing.T) {
	d := NewDownInterfaces(DownHooks{Vars: StaticVarTypes{
		Count:   6246,
		Varbits: map[int]VarbitDef{8119: {Varp: 1737, LSB: 31, MSB: 31}},
	}})
	for _, id := range []int{6246, 7990, 7996, 7999} {
		if msgs := d.SetVarp(id, 0); len(msgs) != 0 {
			t.Errorf("SetVarp(%d) = %v, want dropped past varp count 6246", id, msgs)
		}
	}
	if msgs := d.SetVarp(6245, 0); len(msgs) != 1 || msgs[0].Name != "VARP_SMALL" {
		t.Errorf("SetVarp(6245) = %v, want one VARP_SMALL at the boundary", msgs)
	}
	// The name-set varbit the login initial traffic sends folds
	// into varp 1737 bit 31 instead of being dropped.
	msgs := d.SetVarbit(8119, 1)
	if len(msgs) != 1 || msgs[0].Name != "VARP_LARGE" {
		t.Fatalf("SetVarbit(8119, 1) = %v, want one VARP_LARGE", msgs)
	}
	// VARP_LARGE: p4Alt2(value) then p2(id); value is 1<<31 as int32.
	want := []byte{0x00, 0x00, 0x80, 0x00, 0x06, 0xc9}
	if !bytes.Equal(msgs[0].Payload, want) {
		t.Errorf("SetVarbit(8119, 1) payload = %x, want %x (varp 1737 = 1<<31)", msgs[0].Payload, want)
	}
}

func TestParseVarbitDef(t *testing.T) {
	// Varbit 8119 in the rev-242 cache: varp 1737, bits 31-31.
	def, ok := parseVarbitDef([]byte{1, 0x06, 0xc9, 31, 31, 0})
	if !ok || def != (VarbitDef{Varp: 1737, LSB: 31, MSB: 31}) {
		t.Errorf("parseVarbitDef(8119) = %+v, %v", def, ok)
	}
	if _, ok := parseVarbitDef([]byte{0}); ok {
		t.Error("parseVarbitDef(empty file) ok, want no varp")
	}
	if _, ok := parseVarbitDef([]byte{1, 0x06}); ok {
		t.Error("parseVarbitDef(truncated) ok, want rejected")
	}
	if _, ok := parseVarbitDef(nil); ok {
		t.Error("parseVarbitDef(nil) ok, want no varp")
	}
}
