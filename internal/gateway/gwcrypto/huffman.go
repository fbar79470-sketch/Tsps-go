package gwcrypto

import (
	"fmt"
	"unicode/utf8"
)

// Huffman is the chat-text codec built from the cache's Huffman
// table: 256 bytes, one code length per byte value (0 for symbols
// that never occur), from index 10's "huffman" group. Codes are
// assigned in symbol order by the same construction rsprot's
// HuffmanCodec.create uses, so encoding matches the client byte for
// byte. A Huffman is immutable and safe for concurrent use.
type Huffman struct {
	bits      [256]uint8
	codewords [256]uint32
	// tree is the decode lookup tree in rsprot's layout: from a
	// node, a 0 bit steps to node+1 and a 1 bit jumps to tree[node];
	// a negative entry is a leaf holding ^symbol.
	tree    []int32
	maxBits int
}

// NewHuffman builds a codec from the raw 256-byte table. It rejects
// tables that are not 256 bytes, code lengths over 32, and length
// sets no prefix code can satisfy (Kraft sum over 1), all of which
// rsprot either throws on or silently mis-decodes.
func NewHuffman(table []byte) (*Huffman, error) {
	if len(table) != 256 {
		return nil, fmt.Errorf("gwcrypto: Huffman table is %d bytes, want 256", len(table))
	}
	h := &Huffman{tree: make([]int32, 8)}
	var kraft uint64
	for symbol, length := range table {
		if length > 32 {
			return nil, fmt.Errorf("gwcrypto: Huffman code length for byte %d is %d, want at most 32", symbol, length)
		}
		h.bits[symbol] = length
		if length > 0 {
			kraft += 1 << (32 - length)
			if int(length) > h.maxBits {
				h.maxBits = int(length)
			}
		}
	}
	if kraft > 1<<32 {
		return nil, fmt.Errorf("gwcrypto: Huffman code lengths over-subscribe the code space")
	}

	// Assign codewords in symbol order. next[length-1] tracks the
	// next free code of each length, left-aligned in 32 bits; taking
	// a code advances it and every shorter length that aliased it.
	var next [32]uint32
	treeSize := 0 // one past the highest tree node in use
	for symbol := range 256 {
		length := int(h.bits[symbol])
		if length == 0 {
			continue
		}
		code := next[length-1]
		h.codewords[symbol] = code
		for j := length; j > 0; j-- {
			if code != next[j-1] {
				break
			}
			mask := uint32(1) << (32 - j)
			if next[j-1]&mask == 0 {
				next[j-1] |= mask
			} else if j == 1 {
				next[0] = 0
			} else {
				next[j-1] = next[j-2]
			}
		}
		for j := length + 1; j <= 32; j++ {
			if next[j-1] == code {
				next[j-1] = next[length-1]
			}
		}

		node := 0
		for k := 1; k <= length; k++ {
			h.growTree(node)
			if code&(uint32(1)<<(32-k)) == 0 {
				node++
			} else {
				if h.tree[node] == 0 {
					h.tree[node] = int32(treeSize)
				}
				node = int(h.tree[node])
			}
		}
		h.growTree(node)
		h.tree[node] = ^int32(symbol)
		if node >= treeSize {
			treeSize = node + 1
		}
	}
	for symbol := range 256 {
		if h.bits[symbol] > 0 {
			h.codewords[symbol] >>= 32 - h.bits[symbol]
		}
	}
	if err := h.checkPrefixFree(); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *Huffman) growTree(node int) {
	for node >= len(h.tree) {
		h.tree = append(h.tree, make([]int32, len(h.tree))...)
	}
}

// checkPrefixFree verifies no assigned code is a prefix of another,
// which a length set within the Kraft bound should always satisfy.
func (h *Huffman) checkPrefixFree() error {
	for a := range 256 {
		if h.bits[a] == 0 {
			continue
		}
		for b := range 256 {
			if a == b || h.bits[b] == 0 || h.bits[b] < h.bits[a] {
				continue
			}
			if h.codewords[b]>>(h.bits[b]-h.bits[a]) == h.codewords[a] {
				return fmt.Errorf("gwcrypto: Huffman codes for bytes %d and %d collide", a, b)
			}
		}
	}
	return nil
}

// AppendEncode appends text to dst in the wire form rsprot writes: a
// smart (1-or-2-byte) length prefix counting Cp1252 bytes, then the
// Huffman bits packed most-significant-bit first, the final byte
// zero padded. Text is converted to Cp1252 the way rsprot's charset
// does: unmappable runes (including NUL) become '?'. Encoded text
// must be shorter than 32768 bytes, and every byte must have a code
// in the table.
func (h *Huffman) AppendEncode(dst []byte, text string) ([]byte, error) {
	return h.AppendEncodeBytes(dst, encodeCp1252(text))
}

// Encode returns text in wire form; see AppendEncode.
func (h *Huffman) Encode(text string) ([]byte, error) {
	return h.AppendEncode(nil, text)
}

// AppendEncodeBytes is AppendEncode for text already in Cp1252 bytes.
func (h *Huffman) AppendEncodeBytes(dst, raw []byte) ([]byte, error) {
	if len(raw) >= 32768 {
		return dst, fmt.Errorf("gwcrypto: Huffman text is %d bytes, want under 32768", len(raw))
	}
	for _, symbol := range raw {
		if h.bits[symbol] == 0 {
			return dst, fmt.Errorf("gwcrypto: no Huffman code for byte %d", symbol)
		}
	}
	if len(raw) < 128 {
		dst = append(dst, byte(len(raw)))
	} else {
		dst = append(dst, byte(len(raw)>>8)|0x80, byte(len(raw)))
	}
	var accumulator uint64
	var pending int // bits held in accumulator, right-aligned
	for _, symbol := range raw {
		length := int(h.bits[symbol])
		accumulator = accumulator<<length | uint64(h.codewords[symbol])
		pending += length
		for pending >= 8 {
			pending -= 8
			dst = append(dst, byte(accumulator>>pending))
		}
		accumulator &= (uint64(1) << pending) - 1
	}
	if pending > 0 {
		dst = append(dst, byte(accumulator<<(8-pending)))
	}
	return dst, nil
}

// Decode reads one Huffman-coded string from data, which must hold
// exactly the encoded form and nothing after it, as rsprot's decode
// requires. Bytes with no Cp1252 mapping decode to U+FFFD, matching
// rsprot's charset.
func (h *Huffman) Decode(data []byte) (string, error) {
	text, consumed, err := h.DecodePrefix(data)
	if err != nil {
		return "", err
	}
	if consumed != len(data) {
		return "", fmt.Errorf("gwcrypto: %d trailing bytes after Huffman text", len(data)-consumed)
	}
	return text, nil
}

// DecodePrefix reads one Huffman-coded string from the front of data
// and reports how many bytes it occupied, for text embedded in a
// larger packet.
func (h *Huffman) DecodePrefix(data []byte) (string, int, error) {
	raw, consumed, err := h.DecodeBytesPrefix(data)
	if err != nil {
		return "", 0, err
	}
	return decodeCp1252(raw), consumed, nil
}

// DecodeBytesPrefix is DecodePrefix returning the raw Cp1252 bytes.
func (h *Huffman) DecodeBytesPrefix(data []byte) ([]byte, int, error) {
	if len(data) == 0 {
		return nil, 0, fmt.Errorf("gwcrypto: truncated Huffman length")
	}
	length, offset := int(data[0]), 1
	if length >= 128 {
		if len(data) < 2 {
			return nil, 0, fmt.Errorf("gwcrypto: truncated Huffman length")
		}
		length = int(data[0]&0x7f)<<8 | int(data[1])
		offset = 2
	}
	raw := make([]byte, 0, length)
	bitPos := offset * 8
	for len(raw) < length {
		node := 0
		for step := 0; ; step++ {
			if step > h.maxBits {
				return nil, 0, fmt.Errorf("gwcrypto: Huffman bit sequence matches no symbol")
			}
			if bitPos/8 >= len(data) {
				return nil, 0, fmt.Errorf("gwcrypto: truncated Huffman text")
			}
			bit := data[bitPos/8] >> (7 - bitPos%8) & 1
			bitPos++
			if bit == 1 {
				if node >= len(h.tree) {
					return nil, 0, fmt.Errorf("gwcrypto: Huffman bit sequence matches no symbol")
				}
				node = int(h.tree[node])
			} else {
				node++
			}
			if node < 0 || node >= len(h.tree) {
				return nil, 0, fmt.Errorf("gwcrypto: Huffman bit sequence matches no symbol")
			}
			if entry := h.tree[node]; entry < 0 {
				raw = append(raw, byte(^entry))
				break
			}
		}
	}
	return raw, (bitPos + 7) / 8, nil
}

// cp1252High maps bytes 0x80-0x9F to Unicode; zero entries are
// undefined in Cp1252 and decode to U+FFFD.
var cp1252High = [32]rune{
	0x20ac, 0, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021,
	0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017d, 0,
	0, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014,
	0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0, 0x017e, 0x0178,
}

func decodeCp1252(raw []byte) string {
	runes := make([]rune, len(raw))
	for i, b := range raw {
		switch {
		case b == 0:
			runes[i] = utf8.RuneError
		case b >= 0x80 && b < 0xa0:
			if r := cp1252High[b-0x80]; r != 0 {
				runes[i] = r
			} else {
				runes[i] = utf8.RuneError
			}
		default:
			runes[i] = rune(b)
		}
	}
	return string(runes)
}

func encodeCp1252(text string) []byte {
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		raw = append(raw, encodeCp1252Rune(r))
	}
	return raw
}

func encodeCp1252Rune(r rune) byte {
	switch {
	case r > 0 && r < 0x80, r >= 0xa0 && r <= 0xff:
		return byte(r)
	default:
		for i, mapped := range cp1252High {
			if mapped != 0 && mapped == r {
				return byte(0x80 + i)
			}
		}
		return '?'
	}
}
