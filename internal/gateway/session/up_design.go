package session

import (
	"fmt"

	"osrs-go-server/internal/protocol"
)

// UPDATE_PLAYER_MODEL_V2, the character designer's confirm (26
// bytes), transcribed from the Kotlin gateway's up/PlayerDesign.kt.
// rsprot has no decoder for it, and a packet without one
// disconnects the client, so the gateway takes the raw payload.
//
// The official client's designer (679) doesn't send it: it sends
// each click as an IF_BUTTON and TSPS designs on the server. The
// translator stays so a client that does send it isn't dropped;
// its 26-byte layout isn't documented, so a design is only passed
// on when one of the layouts that fit gives valid cache ids, and
// drop-counted otherwise.

// upDesign is one decoded character design.
type upDesign struct {
	male    bool
	kits    [7]int // identkit ids, -1 for none
	colours [5]int
}

const upDesignMaxColour = 64

// playerModel handles UPDATE_PLAYER_MODEL_V2: guess-and-validate a
// design, then send TSPS's APPEARANCE_SET (37): u8 gender (0 male,
// 1 female), 7 signed-short kits, 5 u8 colours.
func (u *UpInterface) playerModel(payload []byte) error {
	if len(payload) != 26 {
		return fmt.Errorf("session: UPDATE_PLAYER_MODEL_V2 payload %d bytes, want 26", len(payload))
	}
	design, ok := upDesignDecode(payload, u.opts.IdentKitCount)
	if !ok {
		u.drop("UPDATE_PLAYER_MODEL_V2")
		return nil
	}
	gender := 1
	if design.male {
		gender = 0
	}
	w := upIfaceWriter{}.u8(gender)
	for _, kit := range design.kits {
		w = w.u16(kit)
	}
	for _, colour := range design.colours {
		w = w.u8(colour)
	}
	return u.send(w, protocol.NativeAppearanceSet)
}

// upDesignDecode tries the layouts that fit 26 bytes, in Kotlin's
// order, and returns the first whose kits and colours are valid
// cache ids: every kit -1 or in [0, identKitCount), every colour
// in [0, 64).
func upDesignDecode(b []byte, identKitCount int) (upDesign, bool) {
	layouts := [...]func([]byte) upDesign{upDesignShortFields, upDesignByteColours}
	for _, layout := range layouts {
		design := layout(b)
		if design.valid(identKitCount) {
			return design, true
		}
	}
	return upDesign{}, false
}

func (d upDesign) valid(identKitCount int) bool {
	for _, kit := range d.kits {
		if kit != -1 && (kit < 0 || kit >= identKitCount) {
			return false
		}
	}
	for _, colour := range d.colours {
		if colour < 0 || colour >= upDesignMaxColour {
			return false
		}
	}
	return true
}

func upDesignU16(b []byte, at int) int {
	return int(b[at])<<8 | int(b[at+1])
}

func upDesignKit(v int) int {
	if v == 0xffff {
		return -1
	}
	return v
}

// upDesignShortFields is body, 7 u16 kits, 5 u16 colours, one
// more byte.
func upDesignShortFields(b []byte) upDesign {
	d := upDesign{male: b[0] == 0}
	for i := range d.kits {
		d.kits[i] = upDesignKit(upDesignU16(b, 1+i*2))
	}
	for i := range d.colours {
		d.colours[i] = upDesignU16(b, 15+i*2)
	}
	return d
}

// upDesignByteColours is body, 7 u16 kits, 5 u8 colours, then six
// more bytes.
func upDesignByteColours(b []byte) upDesign {
	d := upDesign{male: b[0] == 0}
	for i := range d.kits {
		d.kits[i] = upDesignKit(upDesignU16(b, 1+i*2))
	}
	for i := range d.colours {
		d.colours[i] = int(b[15+i])
	}
	return d
}
