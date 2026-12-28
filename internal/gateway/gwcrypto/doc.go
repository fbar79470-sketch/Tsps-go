// Package gwcrypto holds the cryptographic primitives the RuneLite
// gateway needs to speak the OSRS wire protocol: the ISAAC stream
// cipher that masks packet opcodes, the RSA login-block key, XTEA,
// and the Huffman codec used for chat text.
//
// The semantics mirror what the Kotlin gateway gets from rsprot
// (runelite-gateway, gateway.crypto.RsaKeys plus the rsprot crypto and
// compression artifacts): ISAAC seeding from a short seed copied into
// the result array, an encoder seed offset by +50 per word, RSA keys
// persisted as hex exponent/modulus lines in keys/rsa.txt, XTEA over
// big-endian words with trailing bytes left alone, and Huffman codes
// built from the 256 code-length bytes of the cache's binary archive
// (index 10, group "huffman"). The algorithms themselves are the
// public ones (Bob Jenkins' ISAAC, XTEA, canonical Huffman coding);
// no cache data or key material is bundled with this package — callers
// supply the Huffman table bytes and the RSA key file path.
package gwcrypto
