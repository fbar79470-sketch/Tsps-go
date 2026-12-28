// Package bridge is the gateway's client side of the TSPS WebSocket:
// it logs one official-client player into the Go server exactly the way
// the Kotlin gateway does (runelite-gateway: gateway/session/
// GatewaySession.kt start/onLoginResult/onHandshake, gateway/tsps/
// TspsSocket.kt and TspsCodec.kt, gateway/down/Login.kt), transcribed
// to Go against internal/protocol and internal/session semantics. No
// Kotlin source is copied; only the wire behaviour is reproduced.
//
// The exchange, in order:
//
//  1. Open a WebSocket to the Go server with an X-Real-IP header
//     carrying the official client's address. The server honours that
//     header only from a loopback peer (internal/session/channel.go
//     resolveRemoteAddr), so the gateway must run on the same host as
//     the server for per-player IP bans/mutes to apply — the same
//     constraint the Kotlin gateway has.
//  2. Send the TSPS LOGIN packet (client opcode 204, var-short):
//     username and password as latin1 NUL-terminated strings, the
//     cache revision as int32, and a flags byte (0 for a plain
//     password login, as the Kotlin gateway sends).
//  3. Read server packets until LOGIN_RESPONSE (opcode 3). WELCOME
//     (opcode 0) and anything else arriving first is ignored, as in
//     the Kotlin LOGGING_IN state. A refused login is mapped to the
//     OSRS login response code (see MapLoginCode) and the socket is
//     closed cleanly.
//  4. On success the login token and display name from the response
//     are saved on the Session (Result), and the native HANDSHAKE
//     packet (client opcode 202, var-byte) is sent: username, a zero
//     appearance flag (the server sends the appearance), client type
//     0 (desktop), and the native-client capability bit
//     (protocol.HandshakeCapabilityNativeClient).
//  5. Read until the server HANDSHAKE packet (opcode 2), which means
//     the player is in the world. Packets the server sends before it
//     (login-hook output: restored settings, keybinds, ...) are kept
//     in order on Session.BufferedPackets for the session layer to
//     replay after the handshake, mirroring the Kotlin beforeHandshake
//     buffer. A second LOGIN_RESPONSE refusing entry (ban re-check or
//     world full in internal/session enterWorld) is reported as a
//     refusal instead of being buffered — the Kotlin gateway buffers
//     it and then hangs until the socket closes; failing fast with the
//     mapped code is the one deliberate deviation.
//
// Character select is not handled: the Kotlin gateway never sets the
// character-select login flag, and the Go server only records the flag
// (the accounts login extension that owns CHARACTER_LIST /
// CHARACTER_SELECT does not exist in Go yet; select packets are
// shape-validated and dropped in internal/session). A CHARACTER_LIST
// packet arriving before the handshake is therefore buffered like any
// other pre-handshake packet, and LoginOptions.Flags must not set
// FlagCharacterSelect until that flow exists server-side, or Login
// would wait for a handshake that needs a selection first.
package bridge
