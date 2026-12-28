package gwcrypto

import "fmt"

// Isaac is Bob Jenkins' ISAAC stream cipher as the OSRS protocol uses
// it to mask packet opcodes: each NextInt yields the next 32-bit word
// of the keystream, and the low byte is added to (or subtracted from)
// the opcode byte on the wire.
//
// Seeding follows rsprot's IsaacRandom: the seed words are copied
// into the 256-word result array (zero padded), the state is mixed
// from the result array and then from itself, and one generation
// round runs before the first word is handed out. Words are consumed
// from the end of the result array backwards, regenerating it when it
// runs out.
//
// An Isaac is not safe for concurrent use; each direction of a
// connection owns one.
type Isaac struct {
	count int
	rsl   [256]uint32
	mem   [256]uint32
	a     uint32
	b     uint32
	c     uint32
}

// NewIsaac seeds an Isaac from seed, which may hold at most 256 words
// (the login block carries four). A nil or empty seed is the all-zero
// seed. The seed slice is not retained.
func NewIsaac(seed []int32) (*Isaac, error) {
	if len(seed) > 256 {
		return nil, fmt.Errorf("gwcrypto: ISAAC seed is %d words, want at most 256", len(seed))
	}
	s := &Isaac{}
	for i, word := range seed {
		s.rsl[i] = uint32(word)
	}
	s.init()
	return s, nil
}

// NewIsaacPair builds the encoder/decoder pair for one login seed,
// the way rsprot's login handler does: the decoder (client to server)
// is seeded with the seed as sent, the encoder (server to client)
// with each seed word increased by 50.
func NewIsaacPair(seed [4]int32) (encoder, decoder *Isaac) {
	offset := seed
	for i := range offset {
		offset[i] += 50
	}
	// Both seeds are four words, so NewIsaac cannot fail.
	encoder, _ = NewIsaac(offset[:])
	decoder, _ = NewIsaac(seed[:])
	return encoder, decoder
}

// NextInt returns the next keystream word.
func (s *Isaac) NextInt() int32 {
	if s.count == 0 {
		s.generate()
		s.count = 256
	}
	s.count--
	return int32(s.rsl[s.count])
}

// init mixes the seeded result array into the state: eight
// accumulators start at the golden-ratio constant, are scrambled,
// absorb the result array eight words at a time into mem, then absorb
// mem itself the same way, before the first generation round.
func (s *Isaac) init() {
	var acc [8]uint32
	for i := range acc {
		acc[i] = 0x9e3779b9
	}
	for range 4 {
		mix(&acc)
	}
	for i := 0; i < 256; i += 8 {
		for j := range acc {
			acc[j] += s.rsl[i+j]
		}
		mix(&acc)
		copy(s.mem[i:i+8], acc[:])
	}
	for i := 0; i < 256; i += 8 {
		for j := range acc {
			acc[j] += s.mem[i+j]
		}
		mix(&acc)
		copy(s.mem[i:i+8], acc[:])
	}
	s.generate()
	s.count = 256
}

// mix is the ISAAC initialization scramble over eight accumulators.
func mix(acc *[8]uint32) {
	acc[0] ^= acc[1] << 11
	acc[3] += acc[0]
	acc[1] += acc[2]
	acc[1] ^= acc[2] >> 2
	acc[4] += acc[1]
	acc[2] += acc[3]
	acc[2] ^= acc[3] << 8
	acc[5] += acc[2]
	acc[3] += acc[4]
	acc[3] ^= acc[4] >> 16
	acc[6] += acc[3]
	acc[4] += acc[5]
	acc[4] ^= acc[5] << 10
	acc[7] += acc[4]
	acc[5] += acc[6]
	acc[5] ^= acc[6] >> 4
	acc[0] += acc[5]
	acc[6] += acc[7]
	acc[6] ^= acc[7] << 8
	acc[1] += acc[6]
	acc[7] += acc[0]
	acc[7] ^= acc[0] >> 9
	acc[2] += acc[7]
	acc[0] += acc[1]
}

// generate runs one ISAAC generation round, refilling the result
// array from the state.
func (s *Isaac) generate() {
	s.c++
	s.b += s.c
	a, b := s.a, s.b
	for i := range 256 {
		x := s.mem[i]
		switch i % 4 {
		case 0:
			a ^= a << 13
		case 1:
			a ^= a >> 6
		case 2:
			a ^= a << 2
		case 3:
			a ^= a >> 16
		}
		a += s.mem[(i+128)%256]
		y := s.mem[(x>>2)&0xff] + a + b
		s.mem[i] = y
		b = s.mem[(y>>10)&0xff] + x
		s.rsl[i] = b
	}
	s.a, s.b = a, b
}
