package protocol

import "encoding/binary"

// EncodeHintArrow encodes a hint arrow (encodeHintArrow,
// ClientProtocol.ts:2228-2236): type 0 clear, 1 npc index,
// 2 tile, 3 player index.
func EncodeHintArrow(typ, a, b, c, d int) []byte {
	payload := make([]byte, 7)
	payload[0] = byte(typ & 0xff)
	binary.BigEndian.PutUint16(payload[1:3], uint16(a&0xffff))
	binary.BigEndian.PutUint16(payload[3:5], uint16(b&0xffff))
	payload[5] = byte(c & 0xff)
	payload[6] = byte(d & 0xff)
	return mustEncode(ServerHintArrow, payload)
}
