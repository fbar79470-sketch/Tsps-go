package gwcrypto

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestXTEAVectors(t *testing.T) {
	// Published XTEA vector: zero key and block. rsprot's
	// xteaDecrypt of this ciphertext returns the zero block and
	// leaves a trailing partial block untouched.
	zero := XTEAKey{}
	ciphertext, _ := hex.DecodeString("dee9d4d8f7131ed9")
	plain := make([]byte, 8)
	zero.Decrypt(plain, ciphertext)
	if !bytes.Equal(plain, make([]byte, 8)) {
		t.Errorf("decrypt zero vector = %x, want zero block", plain)
	}
	encrypted := make([]byte, 8)
	zero.Encrypt(encrypted, plain)
	if !bytes.Equal(encrypted, ciphertext) {
		t.Errorf("encrypt zero block = %x, want %x", encrypted, ciphertext)
	}

	// rsprot xteaDecrypt of 0011223344556677 under key 1,2,3,4.
	key := XTEAKey{1, 2, 3, 4}
	block, _ := hex.DecodeString("0011223344556677")
	want, _ := hex.DecodeString("cdcef3d7dd31ae52")
	got := make([]byte, 8)
	key.Decrypt(got, block)
	if !bytes.Equal(got, want) {
		t.Errorf("decrypt keyed block = %x, want %x", got, want)
	}
	key.Encrypt(got, want)
	if !bytes.Equal(got, block) {
		t.Errorf("encrypt is not the inverse: %x, want %x", got, block)
	}
}

func TestXTEARoundTripAndTail(t *testing.T) {
	key := XTEAKey{-1, 0x12345678, -987654321, 42}
	for length := range 40 {
		plain := make([]byte, length)
		for i := range plain {
			plain[i] = byte(i*37 + length)
		}
		ciphertext := make([]byte, length)
		key.Encrypt(ciphertext, plain)
		tail := length / 8 * 8
		if !bytes.Equal(ciphertext[tail:], plain[tail:]) {
			t.Errorf("length %d: tail changed: %x -> %x", length, plain[tail:], ciphertext[tail:])
		}
		// In-place decrypt must also work.
		key.Decrypt(ciphertext, ciphertext)
		if !bytes.Equal(ciphertext, plain) {
			t.Errorf("length %d: round trip = %x, want %x", length, ciphertext, plain)
		}
	}
}
