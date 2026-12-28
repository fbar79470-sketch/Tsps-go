package bridge

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"osrs-go-server/internal/protocol"
)

// DefaultURL is where the Kotlin gateway dials TSPS
// (GatewayConfig.tspsUrl: ws://127.0.0.1:<websocketPort>/, with the Go
// server's default WEBSOCKET_PORT). Loopback matters: the server only
// honours X-Real-IP from a loopback peer.
const DefaultURL = "ws://127.0.0.1:43594/"

// DefaultRevision is the cache revision LOGIN reports, matching the
// rev-242 cache both gateways serve. The server refuses a mismatch
// with its outdated code (internal/session Authenticate step 1).
const DefaultRevision = 242

// Login flags, the LOGIN packet's trailing byte (persist.LoginFlag*
// values, from the TS login-token flags). A plain gateway login sends
// 0, as the Kotlin gateway does.
const (
	// FlagRemember asks the server to issue a remembered-login token,
	// returned in Result.LoginToken and saved on the Session.
	FlagRemember = 1
	// FlagToken means the password field carries a remembered-login
	// token instead of a password; the rotated token comes back in
	// Result.LoginToken.
	FlagToken = 2
	// FlagCharacterSelect asks for the character-select flow. Do not
	// set it yet: neither gateway nor Go server implements that flow
	// (see the package documentation).
	FlagCharacterSelect = 4
)

// OSRS login response codes this package returns, named as in the
// rev-242 LoginServerProt table (internal/gateway/prot). They are the
// single byte the login channel writes for a refused login; CodeOK is
// the success response the login channel builds its OK packet around.
const (
	CodeOK                 = 2  // OK
	CodeInvalidCredentials = 3  // INVALID_USERNAME_OR_PASSWORD
	CodeBanned             = 4  // BANNED
	CodeDuplicate          = 5  // DUPLICATE (already logged in)
	CodeClientOutOfDate    = 6  // CLIENT_OUT_OF_DATE
	CodeServerFull         = 7  // SERVER_FULL
	CodeLoginServerOffline = 8  // LOGINSERVER_OFFLINE
	CodeUnknownReply       = 25 // UNKNOWN_REPLY_FROM_LOGINSERVER
	CodeIPBlocked          = 26 // IP_BLOCKED
	CodeDisallowedByScript = 29 // DISALLOWED_BY_SCRIPT (carries a message)
)

// ErrInvalidRealIP is returned (with CodeIPBlocked) when the real IP
// handed to Login is not a parseable IP address. The Kotlin gateway
// likewise refuses with IPBlocked when it cannot determine the
// client's address, rather than logging the player in as the gateway.
var ErrInvalidRealIP = errors.New("bridge: real IP is not a valid IP address")

// Config configures a Client. The zero value dials DefaultURL at
// DefaultRevision.
type Config struct {
	// URL is the Go server's WebSocket URL. Empty means DefaultURL.
	URL string
	// Revision is the cache revision reported in LOGIN. Zero means
	// DefaultRevision.
	Revision int32
	// Dialer dials the WebSocket. Nil means a dialer with a 10-second
	// handshake timeout, matching the server's write deadline scale;
	// the caller's context still bounds the dial.
	Dialer *websocket.Dialer
}

// Client logs players into one Go server. It is safe for concurrent
// use; each Login opens its own WebSocket.
type Client struct {
	url      string
	revision int32
	dialer   *websocket.Dialer
}

// New returns a Client for cfg.
func New(cfg Config) *Client {
	c := &Client{url: cfg.URL, revision: cfg.Revision, dialer: cfg.Dialer}
	if c.url == "" {
		c.url = DefaultURL
	}
	if c.revision == 0 {
		c.revision = DefaultRevision
	}
	if c.dialer == nil {
		c.dialer = &websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	}
	return c
}

// LoginOptions carries the optional LOGIN inputs. The zero value is a
// plain password login.
type LoginOptions struct {
	// Flags is the LOGIN flags byte (FlagRemember, FlagToken, ...).
	Flags byte
}

// Result is the outcome of one login attempt, on success and refusal
// alike. On success it is also saved on the Session.
type Result struct {
	// OK reports whether TSPS accepted the login and the player
	// entered the world (server HANDSHAKE received).
	OK bool
	// RSCode is the OSRS login response code for the login channel:
	// CodeOK on success, otherwise the mapped refusal code. It is set
	// even when Login also returns an error (transport failure maps
	// to CodeLoginServerOffline, a malformed server frame to
	// CodeUnknownReply), so the login channel can always answer the
	// client with one byte.
	RSCode int
	// TSPSCode is the raw code from the TSPS LOGIN_RESPONSE (-1 on
	// success, as the server sends; 0 when no response was read).
	TSPSCode int32
	// Message is the server's refusal message, when it sent one. For
	// RSCode CodeDisallowedByScript the login channel carries it in
	// the response packet.
	Message string
	// DisplayName is the name the server answered with (the primary
	// character's saved capitals), empty on refusal.
	DisplayName string
	// LoginToken is the remembered-login token the server issued or
	// rotated, saved here for the caller to persist. It is empty for
	// a plain password login without FlagRemember, which is what the
	// Kotlin gateway sends.
	LoginToken string
}

// Handshake is the decoded server HANDSHAKE packet: the player the
// server created, sent once it is in the world.
type Handshake struct {
	Index      int32
	Name       string
	Appearance *Appearance // nil when the server sent none
	ChatIcons  []int
	Admin      bool
	Members    bool
}

// Appearance is the short appearance form inside Handshake.
type Appearance struct {
	Gender    int
	Colors    []int
	Kits      []int // signed shorts, -1 = empty slot
	Equipment []int // signed shorts, -1 = empty slot
}

// Login logs username in with password as the player at realIP and,
// on success, enters the world: it returns CodeOK and a live Session
// whose server HANDSHAKE has already been read. This is the entry
// point the login channel calls once it has decrypted the RSA login
// block.
//
// A TSPS refusal returns the mapped RS code, a nil Session, and a nil
// error: refusal is a normal outcome, not a failure of the bridge.
// Transport failures, context cancellation, and malformed server
// frames return a non-nil error alongside the RS code to answer with
// (CodeLoginServerOffline, or CodeUnknownReply for a frame that does
// not split/decode). The context bounds the dial and the whole login
// exchange; cancelling it after Login returns does not affect the
// Session.
func (c *Client) Login(ctx context.Context, username, password, realIP string) (int, *Session, error) {
	result, session, err := c.LoginWithOptions(ctx, username, password, realIP, LoginOptions{})
	return result.RSCode, session, err
}

// LoginWithOptions is Login with LOGIN flags, and returns the full
// Result so the caller can persist Result.LoginToken and surface
// Result.Message. The error contract matches Login.
func (c *Client) LoginWithOptions(ctx context.Context, username, password, realIP string, opts LoginOptions) (Result, *Session, error) {
	if net.ParseIP(realIP) == nil {
		return Result{RSCode: CodeIPBlocked}, nil, fmt.Errorf("%w: %q", ErrInvalidRealIP, realIP)
	}
	if strings.ContainsRune(username, 0) || strings.ContainsRune(password, 0) {
		// A NUL would terminate the latin1 string early and silently
		// change the credential the server checks.
		return Result{RSCode: CodeInvalidCredentials}, nil, errors.New("bridge: username or password contains a NUL byte")
	}

	header := http.Header{}
	header.Set("X-Real-IP", realIP)
	conn, _, err := c.dialer.DialContext(ctx, c.url, header)
	if err != nil {
		return Result{RSCode: CodeLoginServerOffline}, nil, fmt.Errorf("bridge: dial %s: %w", c.url, err)
	}
	// Bound every read/write below by ctx: closing the socket is the
	// only way to interrupt a blocked gorilla read. The watcher stops
	// when Login returns, so a later cancel cannot kill the Session.
	stop := watchContext(ctx, conn)
	defer stop()

	session := &Session{conn: conn}
	fail := func(result Result, err error) (Result, *Session, error) {
		session.Close()
		return result, nil, err
	}

	if err := session.send(ctx, encodeLogin(username, password, c.revision, opts.Flags)); err != nil {
		return fail(Result{RSCode: CodeLoginServerOffline}, fmt.Errorf("bridge: send LOGIN: %w", err))
	}

	// LOGGING_IN: only LOGIN_RESPONSE matters; WELCOME and anything
	// else is dropped, as in the Kotlin gateway.
	var result Result
	for {
		packets, err := session.readPackets(ctx)
		if err != nil {
			return fail(transportResult(err), fmt.Errorf("bridge: awaiting LOGIN_RESPONSE: %w", err))
		}
		answered := false
		for _, packet := range packets {
			if packet.Opcode != protocol.ServerLoginResponse {
				continue
			}
			decoded, err := decodeLoginResponse(packet.Payload)
			if err != nil {
				return fail(Result{RSCode: CodeUnknownReply}, fmt.Errorf("bridge: decode LOGIN_RESPONSE: %w", err))
			}
			result = decoded
			answered = true
		}
		if answered {
			break
		}
	}
	if !result.OK {
		// Refusal: close cleanly and report it as an outcome.
		session.Close()
		return result, nil, nil
	}

	// ENTERING: send the native HANDSHAKE, then read until the server
	// HANDSHAKE, buffering everything before it for replay.
	if err := session.send(ctx, encodeHandshake(username)); err != nil {
		return fail(Result{RSCode: CodeLoginServerOffline, TSPSCode: result.TSPSCode, DisplayName: result.DisplayName, LoginToken: result.LoginToken},
			fmt.Errorf("bridge: send HANDSHAKE: %w", err))
	}
	for {
		packets, err := session.readPackets(ctx)
		if err != nil {
			return fail(transportResult(err), fmt.Errorf("bridge: awaiting HANDSHAKE: %w", err))
		}
		for i, packet := range packets {
			switch packet.Opcode {
			case protocol.ServerHandshake:
				handshake, err := decodeHandshake(packet.Payload)
				if err != nil {
					return fail(Result{RSCode: CodeUnknownReply}, fmt.Errorf("bridge: decode HANDSHAKE: %w", err))
				}
				session.result = result
				session.handshake = handshake
				// Packets after the handshake in the same frame are
				// live traffic, not pre-handshake output: queue them
				// for the first ReadPackets.
				if rest := packets[i+1:]; len(rest) > 0 {
					session.pending = append(session.pending, rest...)
				}
				return result, session, nil
			case protocol.ServerLoginResponse:
				// Entry refused after acceptance (ban re-check, world
				// full): report the mapped code instead of buffering
				// it and hanging, as the Kotlin gateway would.
				refused, err := decodeLoginResponse(packet.Payload)
				if err != nil {
					return fail(Result{RSCode: CodeUnknownReply}, fmt.Errorf("bridge: decode LOGIN_RESPONSE: %w", err))
				}
				if !refused.OK {
					session.Close()
					return refused, nil, nil
				}
			default:
				session.buffered = append(session.buffered, packet)
			}
		}
	}
}

// MapLoginCode maps a refused TSPS login (its raw code and message)
// to the OSRS login response code, following the Kotlin gateway's
// TspsLoginResult mapping: TSPS codes follow OSRS except world-full
// (TSPS 2, which means success in OSRS, becomes ServerFull 7) and the
// IP ban (TSPS 27, service-unavailable in OSRS, becomes IPBlocked 26).
// An unknown code with a message becomes DisallowedByScript, which
// carries the message to the client; without one, UnknownReply.
func MapLoginCode(tspsCode int32, message string) int {
	switch tspsCode {
	case 3:
		return CodeInvalidCredentials
	case 4:
		return CodeBanned
	case 5:
		return CodeDuplicate
	case 6:
		return CodeClientOutOfDate
	case 2:
		return CodeServerFull
	case 27:
		return CodeIPBlocked
	case 8:
		return CodeLoginServerOffline
	default:
		if message != "" {
			return CodeDisallowedByScript
		}
		return CodeUnknownReply
	}
}

// transportResult picks the RS code for a failed read: a frame that
// does not split is a protocol mismatch (UnknownReply, as the Kotlin
// session's exception path answers), anything else means the login
// server could not be reached or went away (LoginServerOffline, as
// its connect/close paths answer).
func transportResult(err error) Result {
	if errors.Is(err, errMalformedFrame) {
		return Result{RSCode: CodeUnknownReply}
	}
	return Result{RSCode: CodeLoginServerOffline}
}

var errMalformedFrame = errors.New("bridge: malformed server frame")

// Session is one player's live TSPS WebSocket after a successful
// Login: the player is in the world and the server HANDSHAKE has been
// read. The session layer (G3+) drives it: replay BufferedPackets,
// then loop ReadPackets for server traffic and Send for client
// packets the up-translators build. Send is safe for concurrent use;
// ReadPackets must be called from one goroutine at a time.
type Session struct {
	conn *websocket.Conn

	result    Result
	handshake Handshake
	buffered  []protocol.Packet
	pending   []protocol.Packet

	writeMu sync.Mutex
	mu      sync.Mutex
	closed  bool
}

// Result returns the saved login result, including the login token.
func (s *Session) Result() Result { return s.result }

// LoginToken returns the saved remembered-login token, if the server
// issued or rotated one.
func (s *Session) LoginToken() string { return s.result.LoginToken }

// Handshake returns the decoded server HANDSHAKE.
func (s *Session) Handshake() Handshake { return s.handshake }

// BufferedPackets returns, in arrival order, the server packets that
// arrived before the server HANDSHAKE (login-hook output the session
// layer replays after entering the game). It returns a copy; calling
// it again returns the same packets.
func (s *Session) BufferedPackets() []protocol.Packet {
	out := make([]protocol.Packet, len(s.buffered))
	copy(out, s.buffered)
	return out
}

// ReadPackets returns the packets of the next server WebSocket
// message. Packets that shared the HANDSHAKE's frame are returned
// first, before any new read. Cancelling ctx closes the Session (a
// blocked read can only be interrupted by closing the socket), so
// pass the session's lifetime context. A server close or a frame that
// does not split is returned as an error and closes the Session: the
// packet stream is out of step for good, as in the Kotlin receiver.
func (s *Session) ReadPackets(ctx context.Context) ([]protocol.Packet, error) {
	if len(s.pending) > 0 {
		out := s.pending
		s.pending = nil
		return out, nil
	}
	stop := watchContext(ctx, s.conn)
	defer stop()
	packets, err := s.readPackets(ctx)
	if err != nil {
		s.Close()
		return nil, err
	}
	return packets, nil
}

// Send writes one framed TSPS client packet (opcode + length prefix +
// payload, as the up-translators build) as a single binary message.
func (s *Session) Send(ctx context.Context, packet []byte) error {
	return s.send(ctx, packet)
}

// SendPing sends the TSPS PING packet (client opcode 201). The server
// closes a connection that has pinged once and then gone quiet for
// 30 s, so the session layer pings on a few-second cadence (the
// Kotlin gateway uses 5 s) once it has started.
func (s *Session) SendPing(ctx context.Context, nowMillis int64) error {
	packet := make([]byte, 5)
	packet[0] = protocol.ClientPing
	binary.BigEndian.PutUint32(packet[1:], uint32(nowMillis))
	return s.send(ctx, packet)
}

// Close terminates the WebSocket with a clean close frame (code 1000,
// reason "gateway", as the Kotlin TspsSocket sends). It is idempotent
// and safe to call concurrently with Send; a blocked ReadPackets
// returns an error.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, "gateway"),
		time.Now().Add(5*time.Second),
	)
	return s.conn.Close()
}

// IsClosed reports whether Close has run.
func (s *Session) IsClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *Session) send(ctx context.Context, packet []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.IsClosed() {
		return errors.New("bridge: send on closed session")
	}
	deadline := time.Now().Add(10 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := s.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	return s.conn.WriteMessage(websocket.BinaryMessage, packet)
}

// readPackets reads one WebSocket message and splits it into server
// packets. The caller owns ctx watching (see watchContext).
func (s *Session) readPackets(ctx context.Context) ([]protocol.Packet, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.conn.SetReadDeadline(deadline)
	} else {
		_ = s.conn.SetReadDeadline(time.Time{})
	}
	_, frame, err := s.conn.ReadMessage()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return splitServerFrame(frame)
}

// watchContext closes conn when ctx is cancelled, interrupting any
// blocked read. The returned stop function ends the watch; it must be
// called before the connection is handed to a longer-lived owner.
func watchContext(ctx context.Context, conn *websocket.Conn) func() {
	if ctx.Done() == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}
