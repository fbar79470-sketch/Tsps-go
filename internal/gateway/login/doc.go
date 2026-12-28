// Package login implements the OSRS login channel of the gateway: the
// TCP handshake a RuneLite/desktop client performs before the game
// channel starts, as the Kotlin gateway gets it from rsprot
// (runelite-gateway: gateway/net/GatewayNetwork.kt wiring
// NopProofOfWorkProvider, gateway/session/GatewayContext.kt's
// onLogin/onReconnect callbacks, and the headless test client's
// login() as the client-side inverse).
//
// Wire format (rev 242, desktop client only):
//
//   - The client opens with opcode 14 (INIT_GAME_CONNECTION, no
//     payload). The server replies opcode 0 (SUCCESSFUL) and a random
//     int64 session id, which the client must echo inside the
//     RSA-encrypted login block; a mismatch is answered 22
//     (INVALID_LOGIN_PACKET) and the connection closes. Opcode 15 is
//     JS5, not login: on the gateway's shared port the caller
//     demultiplexes the first byte and hands JS5 connections to
//     internal/gateway/js5 instead (see ServeConnWithPrefix).
//   - The client then sends opcode 16 (GAMELOGIN) or 18
//     (GAMERECONNECT), a uint16 payload length, and the login block:
//     a plaintext header (revision, sub-version, server version as
//     int32s; client type, platform type, external authenticator type
//     as bytes), a uint16 RSA ciphertext length, the RSA ciphertext,
//     and the remainder XTEA-encrypted under the seed from the RSA
//     block. A revision other than 242 is answered 6
//     (CLIENT_OUT_OF_DATE); an unsupported client type (anything but
//     desktop, id 1) closes the connection with no reply, matching
//     rsprot's UnsupportedClientException path through the Kotlin
//     gateway's channel exception handler.
//   - The RSA plaintext is: byte 1, the four int32 ISAAC/XTEA seed
//     words, the int64 session id, then authentication. For
//     GAMELOGIN that is an OTP block (type byte plus 4 bytes) and a
//     credential block (type byte: 0 or 5 password, 2 token; a
//     NUL-terminated Cp1252 string; a flag byte, 1 followed by an
//     optional Jagex session id string). For GAMERECONNECT it is the
//     four int32 words of the previous session's XTEA reconnect key.
//   - The XTEA plaintext is: username (NUL-terminated Cp1252), a
//     flags byte (bit 0 low detail, bit 1 resizable), width and
//     height uint16s, a 24-byte UUID, site settings string, affiliate
//     int32, deep-link count byte plus that many int32s, host
//     platform stats, a deprecated client type byte, a reflection
//     checker int32, and 23 archive CRC int32s in the desktop
//     decoder's permuted order with per-word byte transforms (see
//     crcOrder). CRC values are parsed but never validated, as in
//     the Kotlin gateway.
//   - Proof of work: rsprot asks its ProofOfWorkProvider after the
//     header and before decoding the block. The Kotlin gateway
//     installs NopProofOfWorkProvider, which never challenges; that
//     is this package's default (NopProofOfWork). A provider that
//     does challenge gets opcode 69 (PROOF_OF_WORK, var-short) sent
//     and must verify the client's opcode 19 (POW_REPLY, var-short,
//     int64 result); a failed verification is answered 65
//     (LOGIN_FAIL_1). Reconnects never get a challenge.
//   - The decoded Block is handed to the Handler (the bridge seam:
//     the WS bridge to the TSPS server lives behind it, mirroring
//     GatewaySession). The handler answers through the Responder:
//     Fail writes a login response code (see response.go; 3 is
//     invalid username or password, 50 connect-fail, and so on) and
//     closes, Succeed writes opcode 2 (OK) with its fixed 37 size
//     byte and 34-byte payload and returns the game-channel Session
//     with the ISAAC pair set up from the seed (decoder seeded as
//     sent, encoder seeded +50 per word). The handler may answer
//     asynchronously after ServeConn returns; until it does, it owns
//     the connection.
//
// Beta-world logins (the opcode 32 remaining-beta-archive exchange
// and the initial-beta CRC order) are not implemented: the Kotlin
// gateway does not enable rsprot's beta world, so a beta archive
// packet here just closes the connection, as it does there. The
// opcode 21 (UNKNOWN) and 27 (SSL_WEB_CONNECTION) packets have no
// rsprot decoder and likewise close the connection.
package login
