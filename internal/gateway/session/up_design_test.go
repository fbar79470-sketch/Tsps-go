package session

import "testing"

// upDesignTestPayload builds a 26-byte UPDATE_PLAYER_MODEL_V2
// payload: gender byte, 7 u16 kits, then the colour tail as given.
func upDesignTestPayload(male bool, kits [7]int, tail []byte) []byte {
	b := make([]byte, 26)
	if !male {
		b[0] = 1
	}
	for i, kit := range kits {
		b[1+i*2] = byte(kit >> 8)
		b[2+i*2] = byte(kit)
	}
	copy(b[15:], tail)
	return b
}

func TestUpDesignShortFields(t *testing.T) {
	rig := newUpIfaceTestRig()
	rig.up.opts.IdentKitCount = 100
	// Colours as 5 u16s at offset 15, one trailing byte.
	tail := []byte{0, 1, 0, 2, 0, 3, 0, 4, 0, 5, 0}
	rig.handle(t, "UPDATE_PLAYER_MODEL_V2",
		upDesignTestPayload(true, [7]int{10, 0xffff, 20, 30, 0xffff, 40, 50}, tail))
	// APPEARANCE_SET (37): gender 0, kits as shorts (-1 = 0xFFFF),
	// colours as bytes.
	want := "2500000affff0014001effff002800320102030405"
	if got := rig.sent(t); got != want {
		t.Errorf("design = %s, want %s", got, want)
	}
	if len(rig.drops) != 0 {
		t.Errorf("drops = %v", rig.drops)
	}
}

func TestUpDesignByteColoursFallback(t *testing.T) {
	rig := newUpIfaceTestRig()
	rig.up.opts.IdentKitCount = 100
	// Colour bytes 1..5: read as u16s they are 0x0102, 0x0304,
	// 0x0500... past the colour limit, so the byte layout wins.
	tail := []byte{1, 2, 3, 4, 5, 0, 0, 0, 0, 0, 0}
	rig.handle(t, "UPDATE_PLAYER_MODEL_V2",
		upDesignTestPayload(false, [7]int{0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff}, tail))
	want := "2501ffffffffffffffffffffffffffff0102030405"
	if got := rig.sent(t); got != want {
		t.Errorf("design = %s, want %s", got, want)
	}
}

func TestUpDesignInvalidDropped(t *testing.T) {
	rig := newUpIfaceTestRig()
	rig.up.opts.IdentKitCount = 100
	// A kit past the cache count fits neither layout.
	tail := []byte{0, 1, 0, 2, 0, 3, 0, 4, 0, 5, 0}
	rig.handle(t, "UPDATE_PLAYER_MODEL_V2",
		upDesignTestPayload(true, [7]int{100, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff}, tail))
	// Colours past the limit in both layouts.
	badColours := []byte{200, 200, 200, 200, 200, 200, 0, 0, 0, 0, 0}
	rig.handle(t, "UPDATE_PLAYER_MODEL_V2",
		upDesignTestPayload(true, [7]int{0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff}, badColours))
	if len(rig.packets) != 0 {
		t.Errorf("invalid designs sent %x", rig.packets)
	}
	if len(rig.drops) != 2 || rig.drops[0] != "UPDATE_PLAYER_MODEL_V2" {
		t.Errorf("drops = %v", rig.drops)
	}
	// Wrong length is malformed, not a drop.
	if _, handled, err := rig.up.Handle("UPDATE_PLAYER_MODEL_V2", make([]byte, 25)); !handled || err == nil {
		t.Errorf("short payload: handled=%v err=%v", handled, err)
	}
	// Zero identkit count accepts only a kitless design.
	rig.up.opts.IdentKitCount = 0
	rig.handle(t, "UPDATE_PLAYER_MODEL_V2",
		upDesignTestPayload(true, [7]int{0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff}, tail))
	if got := rig.sent(t); got[:2] != "25" {
		t.Errorf("kitless design = %s", got)
	}
}
