package gwcrypto

import "encoding/binary"

// XTEAKey is a 128-bit XTEA key as four words, the form the login
// block and the cache's map keys carry.
type XTEAKey [4]int32

const (
	xteaDelta  = 0x9e3779b9
	xteaRounds = 32
)

// Encrypt enciphers src into dst in 8-byte big-endian blocks. A
// trailing partial block (len(src) % 8 bytes) is copied unchanged,
// matching rsprot's xteaDecrypt, which leaves the tail of the buffer
// as plaintext; Encrypt is its exact inverse. dst must be at least
// len(src) bytes and may alias src exactly.
func (k XTEAKey) Encrypt(dst, src []byte) {
	k.crypt(dst, src, true)
}

// Decrypt deciphers src into dst; see Encrypt for the block and tail
// rules.
func (k XTEAKey) Decrypt(dst, src []byte) {
	k.crypt(dst, src, false)
}

func (k XTEAKey) crypt(dst, src []byte, encrypt bool) {
	if len(dst) < len(src) {
		panic("gwcrypto: XTEA output smaller than input")
	}
	blocks := len(src) / 8 * 8
	for i := 0; i < blocks; i += 8 {
		v0 := binary.BigEndian.Uint32(src[i:])
		v1 := binary.BigEndian.Uint32(src[i+4:])
		if encrypt {
			v0, v1 = k.encryptBlock(v0, v1)
		} else {
			v0, v1 = k.decryptBlock(v0, v1)
		}
		binary.BigEndian.PutUint32(dst[i:], v0)
		binary.BigEndian.PutUint32(dst[i+4:], v1)
	}
	copy(dst[blocks:], src[blocks:])
}

func (k XTEAKey) encryptBlock(v0, v1 uint32) (uint32, uint32) {
	var sum uint32
	for range xteaRounds {
		v0 += (((v1 << 4) ^ (v1 >> 5)) + v1) ^ (sum + uint32(k[sum&3]))
		sum += xteaDelta
		v1 += (((v0 << 4) ^ (v0 >> 5)) + v0) ^ (sum + uint32(k[(sum>>11)&3]))
	}
	return v0, v1
}

func (k XTEAKey) decryptBlock(v0, v1 uint32) (uint32, uint32) {
	sum := uint32(0xc6ef3720) // xteaDelta * xteaRounds, wrapped
	for range xteaRounds {
		v1 -= (((v0 << 4) ^ (v0 >> 5)) + v0) ^ (sum + uint32(k[(sum>>11)&3]))
		sum -= xteaDelta
		v0 -= (((v1 << 4) ^ (v1 >> 5)) + v1) ^ (sum + uint32(k[sum&3]))
	}
	return v0, v1
}
