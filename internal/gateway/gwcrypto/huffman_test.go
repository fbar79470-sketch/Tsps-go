package gwcrypto

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

// syntheticTable assigns code lengths to six symbols: space, b, c, d
// get 3 bits and a, e get 2 (Kraft sum exactly 1). rsprot's
// HuffmanCodec.create on this table encodes the vectors below.
func syntheticTable() []byte {
	table := make([]byte, 256)
	table[' '] = 3
	table['a'] = 2
	table['b'] = 3
	table['c'] = 3
	table['d'] = 3
	table['e'] = 2
	return table
}

func TestHuffmanVectors(t *testing.T) {
	codec, err := NewHuffman(syntheticTable())
	if err != nil {
		t.Fatal(err)
	}
	vectors := map[string]string{
		"":           "00",
		"a":          "0140",
		"ab e":       "0448c0",
		"deed cab":   "08bf4448",
		"eeeeeeeeee": "0afffff0",
	}
	for text, wantHex := range vectors {
		want, _ := hex.DecodeString(wantHex)
		got, err := codec.Encode(text)
		if err != nil {
			t.Errorf("Encode(%q): %v", text, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("Encode(%q) = %x, want %x", text, got, want)
		}
		decoded, err := codec.Decode(want)
		if err != nil {
			t.Errorf("Decode(%x): %v", want, err)
		} else if decoded != text {
			t.Errorf("Decode(%x) = %q, want %q", want, decoded, text)
		}
	}
}

func TestHuffmanRoundTripLongText(t *testing.T) {
	codec, err := NewHuffman(syntheticTable())
	if err != nil {
		t.Fatal(err)
	}
	// Over 127 symbols exercises the two-byte smart length.
	for _, text := range []string{
		strings.Repeat("a", 127),
		strings.Repeat("a", 128),
		strings.Repeat("deed cab ", 500),
	} {
		encoded, err := codec.Encode(text)
		if err != nil {
			t.Fatalf("Encode(%d chars): %v", len(text), err)
		}
		decoded, err := codec.Decode(encoded)
		if err != nil {
			t.Fatalf("Decode(%d chars): %v", len(text), err)
		}
		if decoded != text {
			t.Errorf("round trip of %d chars differs", len(text))
		}
	}
	encoded, err := codec.Encode(strings.Repeat("a", 128))
	if err != nil {
		t.Fatal(err)
	}
	if encoded[0] != 0x80 || encoded[1] != 128 {
		t.Errorf("smart length prefix = %x, want 8080", encoded[:2])
	}
}

func TestHuffmanDecodePrefixAndErrors(t *testing.T) {
	codec, err := NewHuffman(syntheticTable())
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := codec.Encode("ab e")
	if err != nil {
		t.Fatal(err)
	}
	text, consumed, err := codec.DecodePrefix(append(encoded, 0xaa, 0xbb))
	if err != nil || text != "ab e" || consumed != len(encoded) {
		t.Errorf("DecodePrefix = %q, %d, %v; want ab e, %d, nil", text, consumed, err, len(encoded))
	}
	if _, err := codec.Decode(append(encoded, 0xaa)); err == nil {
		t.Error("Decode accepted trailing bytes")
	}
	for name, data := range map[string][]byte{
		"empty":            {},
		"truncated length": {0x80},
		"truncated text":   {0x04, 0x48},
		"length overruns":  {0x7f, 0xff},
	} {
		if _, err := codec.Decode(data); err == nil {
			t.Errorf("%s: Decode accepted %x", name, data)
		}
	}
	if _, err := codec.Encode("z"); err == nil {
		t.Error("Encode accepted a symbol with no code")
	}
	if _, err := codec.Encode(strings.Repeat("a", 32768)); err == nil {
		t.Error("Encode accepted 32768 symbols")
	}
}

func TestNewHuffmanRejectsBadTables(t *testing.T) {
	if _, err := NewHuffman(make([]byte, 255)); err == nil {
		t.Error("255-byte table accepted")
	}
	tooLong := syntheticTable()
	tooLong['z'] = 33
	if _, err := NewHuffman(tooLong); err == nil {
		t.Error("33-bit code length accepted")
	}
	overSubscribed := make([]byte, 256)
	overSubscribed['a'] = 1
	overSubscribed['b'] = 1
	overSubscribed['c'] = 1
	if _, err := NewHuffman(overSubscribed); err == nil {
		t.Error("over-subscribed lengths accepted")
	}
}

func TestHuffmanCp1252(t *testing.T) {
	// Codes for a, ?, and the Cp1252 bytes for é (0xe9) and € (0x80).
	table := make([]byte, 256)
	table['a'] = 2
	table['?'] = 2
	table[0x80] = 2
	table[0xe9] = 2
	codec, err := NewHuffman(table)
	if err != nil {
		t.Fatal(err)
	}
	// The snowman has no Cp1252 mapping and becomes '?', as does NUL.
	encoded, err := codec.Encode("aé€☃\x00")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := codec.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != "aé€??" {
		t.Errorf("Cp1252 round trip = %q, want %q", decoded, "aé€??")
	}

	// Undefined Cp1252 bytes decode to U+FFFD.
	table = make([]byte, 256)
	table[0x81] = 1
	table['a'] = 1
	codec, err = NewHuffman(table)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = codec.AppendEncodeBytes(nil, []byte{0x81, 'a'})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err = codec.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != "�a" {
		t.Errorf("undefined byte decoded as %q, want U+FFFD then a", decoded)
	}
	raw, consumed, err := codec.DecodeBytesPrefix(encoded)
	if err != nil || consumed != len(encoded) || !bytes.Equal(raw, []byte{0x81, 'a'}) {
		t.Errorf("DecodeBytesPrefix = %x, %d, %v", raw, consumed, err)
	}
}
