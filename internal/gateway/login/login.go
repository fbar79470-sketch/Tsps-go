package login

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"osrs-go-server/internal/gateway/gwcrypto"
)

// Login channel opcodes from the client (prot.LoginClientProt).
const (
	opInitGameConnection = 14
	opInitJS5Connection  = 15
	opGameLogin          = 16
	opGameReconnect      = 18
	opProofOfWorkReply   = 19
	opRemainingBetaCRCs  = 32
)

// Handler is the seam between the login channel and whatever
// authenticates the player: in the gateway, the WebSocket bridge to
// the TSPS server (the Kotlin GatewaySession behind
// GatewayContext's onLogin/onReconnect). The decoded Block is
// handed over with a Responder; the handler answers by calling
// Responder.Fail, Responder.Succeed, or
// Responder.SucceedReconnect, possibly asynchronously after the
// call returns — the Kotlin gateway only writes the OK response
// once TSPS has placed the player in the world. Until the handler
// answers or closes the connection, it owns it: ServeConn does not
// close a connection it handed to a Handler.
//
// Handler methods are called on the connection's goroutine and must
// be safe for concurrent use across connections.
type Handler interface {
	OnLogin(resp *Responder, block *Block)
	OnReconnect(resp *Responder, block *Block)
}

// Handlers adapts plain functions to Handler. A nil Login refuses
// with CodeLoginServerOffline; a nil Reconnect refuses with
// CodeConnectFail, mirroring GatewayContext.onReconnect (TSPS has
// no session resumption, so the client falls back to a fresh
// login).
type Handlers struct {
	Login     func(resp *Responder, block *Block)
	Reconnect func(resp *Responder, block *Block)
}

// OnLogin calls h.Login, or refuses when it is nil.
func (h Handlers) OnLogin(resp *Responder, block *Block) {
	if h.Login == nil {
		resp.Fail(Failure{Code: CodeLoginServerOffline})
		return
	}
	h.Login(resp, block)
}

// OnReconnect calls h.Reconnect, or refuses when it is nil.
func (h Handlers) OnReconnect(resp *Responder, block *Block) {
	if h.Reconnect == nil {
		resp.Fail(Failure{Code: CodeConnectFail})
		return
	}
	h.Reconnect(resp, block)
}

// ProofOfWorkChallenge is one proof-of-work challenge to send the
// client: the challenge type id and its encoded payload go out as
// opcode 69 var-short, and Verify judges the int64 result from the
// client's opcode 19 reply.
type ProofOfWorkChallenge struct {
	ID      byte
	Payload []byte
	Verify  func(result int64) bool
}

// ProofOfWorkProvider decides, per login, whether the client must
// solve a challenge before its block is decoded, as rsprot's
// ProofOfWorkProvider does. Returning nil means no challenge.
type ProofOfWorkProvider interface {
	Provide(remoteAddr string, header Header) *ProofOfWorkChallenge
}

// NopProofOfWork never challenges: rsprot's NopProofOfWorkProvider,
// which the Kotlin gateway installs because it listens on loopback
// behind RSProx and proof of work would only slow logins. It is
// the Server default.
type NopProofOfWork struct{}

// Provide returns nil: no challenge, ever.
func (NopProofOfWork) Provide(string, Header) *ProofOfWorkChallenge { return nil }

// Server is a login channel server. RSAKey and Handler are
// required; the zero value of everything else is usable.
type Server struct {
	// RSAKey decrypts login blocks. The client encrypts to the
	// matching modulus, published through jav_config.
	RSAKey *gwcrypto.RSAKeyPair
	// Handler receives decoded logins and reconnects. A nil Handler
	// refuses every login with CodeLoginServerOffline and every
	// reconnect with CodeConnectFail.
	Handler Handler
	// Revision is the client revision accepted in the login header.
	// Zero means Revision (242).
	Revision int32
	// ProofOfWork, when set, may challenge GAMELOGIN clients after
	// the header. Nil means NopProofOfWork.
	ProofOfWork ProofOfWorkProvider
	// AcceptInit, when set, vets each INIT_GAME_CONNECTION by
	// remote address (rsprot's InetAddressValidator). Returning
	// false answers CodeTooManyAttempts and closes. Nil accepts
	// everyone; rsprot's per-IP connection counting is not
	// reproduced here.
	AcceptInit func(remoteAddr string) bool
	// SessionID, when set, generates the session id sent at init.
	// Nil means a crypto/rand int64, as rsprot's
	// DefaultSessionIdGenerator does.
	SessionID func(remoteAddr string) int64
	// IdleTimeout bounds how long a connection may go without
	// sending the next login message. Zero means rsprot's login
	// idle timeout, 40 seconds; negative disables it.
	IdleTimeout time.Duration
	// Logf, when set, receives one line per connection failure
	// other than a clean client disconnect. It must be safe for
	// concurrent use.
	Logf func(format string, args ...any)
}

func (s *Server) revision() int32 {
	if s.Revision == 0 {
		return Revision
	}
	return s.Revision
}

func (s *Server) handler() Handler {
	if s.Handler == nil {
		return Handlers{}
	}
	return s.Handler
}

func (s *Server) idleTimeout() time.Duration {
	if s.IdleTimeout == 0 {
		return 40 * time.Second
	}
	return s.IdleTimeout
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// Serve accepts login connections on l until Accept fails, serving
// each in its own goroutine. It returns the Accept error; closing l
// is the way to stop it. Connections handed to the Handler are not
// waited for.
func (s *Server) Serve(l net.Listener) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go s.ServeConn(conn)
	}
}

// ServeConn serves one login connection from the first byte. The
// stream must start with opcode 14 (INIT_GAME_CONNECTION); a caller
// demultiplexing JS5 from game logins on one port should peek the
// first byte itself and use ServeConnWithPrefix for logins (and
// hand opcode 15 to the JS5 server). A connection that fails the
// handshake or is refused is closed before ServeConn returns; a
// connection handed to the Handler is the handler's to answer and
// close (see Handler).
func (s *Server) ServeConn(conn net.Conn) {
	s.serveConn(conn, nil)
}

// ServeConnWithPrefix is ServeConn for a connection whose first
// bytes the caller already read while demultiplexing (typically the
// single opcode byte). The prefix is replayed into the login
// stream; the Session handed back on success wraps the original
// conn, the prefix having been consumed by then.
func (s *Server) ServeConnWithPrefix(conn net.Conn, prefix []byte) {
	s.serveConn(conn, prefix)
}

func (s *Server) serveConn(conn net.Conn, prefix []byte) {
	c := &connection{server: s, conn: conn, reader: io.MultiReader(bytes.NewReader(prefix), conn)}
	if err := c.serve(); err != nil && !isCleanClose(err) {
		s.logf("login: %s: %v", conn.RemoteAddr(), err)
	}
}

// isCleanClose reports whether err is just the client going away.
func isCleanClose(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed)
}

// connection is one login channel connection in progress.
type connection struct {
	server *Server
	conn   net.Conn
	reader io.Reader
}

func (c *connection) remoteAddr() string {
	if addr := c.conn.RemoteAddr(); addr != nil {
		return addr.String()
	}
	return ""
}

// serve runs the handshake state machine. It returns nil when the
// connection was handed to the Handler or closed after a refusal
// response; an error is a protocol or transport failure, and the
// connection is closed either way unless the Handler took it.
func (c *connection) serve() error {
	opcode, err := c.readByte()
	if err != nil {
		c.conn.Close()
		return err
	}
	if opcode != opInitGameConnection {
		// JS5 (15) belongs to the JS5 server; everything else
		// (including 21 UNKNOWN and 27 SSL_WEB_CONNECTION, which
		// have no rsprot decoder) is an unknown login packet.
		// rsprot closes without a reply.
		c.conn.Close()
		return nil
	}
	if c.server.AcceptInit != nil && !c.server.AcceptInit(c.remoteAddr()) {
		return c.refuse(Failure{Code: CodeTooManyAttempts})
	}
	sessionID := c.newSessionID()
	var init [9]byte
	init[0] = CodeSuccessful
	binary.BigEndian.PutUint64(init[1:], uint64(sessionID))
	if _, err := c.conn.Write(init[:]); err != nil {
		c.conn.Close()
		return err
	}

	opcode, err = c.readByte()
	if err != nil {
		c.conn.Close()
		return err
	}
	switch opcode {
	case opGameLogin, opGameReconnect:
		return c.serveLogin(sessionID, opcode == opGameReconnect)
	default:
		// A second init, a JS5 init, a proof-of-work reply nobody
		// asked for, beta archives on a non-beta world, or an
		// unknown opcode: rsprot's login state machine closes.
		c.conn.Close()
		return nil
	}
}

func (c *connection) newSessionID() int64 {
	if c.server.SessionID != nil {
		return c.server.SessionID(c.remoteAddr())
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// crypto/rand does not fail on supported platforms; a
		// time-based id still lets the handshake proceed and the
		// client must echo it either way.
		return time.Now().UnixNano()
	}
	return int64(binary.BigEndian.Uint64(raw[:]))
}

// serveLogin reads one GAMELOGIN/GAMERECONNECT frame, validates the
// header, runs proof of work (logins only), decodes the block, and
// hands it to the Handler.
func (c *connection) serveLogin(sessionID int64, reconnect bool) error {
	payload, err := c.readVarShort()
	if err != nil {
		c.conn.Close()
		return err
	}
	header, rest, err := parseHeader(payload, c.server.revision())
	if err != nil {
		if errors.Is(err, ErrInvalidVersion) {
			return c.refuse(Failure{Code: CodeClientOutOfDate})
		}
		// Unsupported client type or a truncated header: silent
		// close, as rsprot's exception handler does.
		c.conn.Close()
		return err
	}
	if !reconnect {
		if err := c.proofOfWork(header); err != nil {
			return err
		}
	}
	block, err := decodeBlock(header, rest, c.server.RSAKey, reconnect)
	if err != nil {
		if reconnect {
			// rsprot answers a reconnect block it cannot decode
			// with LOGIN_FAIL_2; a login block it cannot decode
			// just closes.
			return c.refuse(Failure{Code: CodeLoginFail2})
		}
		c.conn.Close()
		return err
	}
	if block.SessionID != sessionID {
		return c.refuse(Failure{Code: CodeInvalidLoginPacket})
	}
	// The login phase is over; the handler owns the connection and
	// any deadline we set must not fire under the game channel.
	c.conn.SetReadDeadline(time.Time{})
	resp := &Responder{conn: c.conn, block: block, reconnect: reconnect, writeTimeout: c.server.idleTimeout()}
	// A panicking handler must not take the listener down with it:
	// rsprot routes handler exceptions to its channel exception
	// handler, which closes the connection.
	defer func() {
		if recovered := recover(); recovered != nil {
			c.server.logf("login: %s: handler panic: %v", c.remoteAddr(), recovered)
			c.conn.Close()
		}
	}()
	if reconnect {
		c.server.handler().OnReconnect(resp, block)
	} else {
		c.server.handler().OnLogin(resp, block)
	}
	return nil
}

// proofOfWork sends a challenge when the provider asks for one and
// verifies the reply. A nil return means login may proceed; the
// connection is closed on any failure.
func (c *connection) proofOfWork(header Header) error {
	provider := c.server.ProofOfWork
	if provider == nil {
		provider = NopProofOfWork{}
	}
	challenge := provider.Provide(c.remoteAddr(), header)
	if challenge == nil {
		return nil
	}
	payload := append([]byte{challenge.ID}, challenge.Payload...)
	if len(payload) > 0xffff {
		c.conn.Close()
		return fmt.Errorf("login: proof-of-work challenge is %d bytes, want at most %d", len(payload), 0xffff)
	}
	frame := []byte{CodeProofOfWork, byte(len(payload) >> 8), byte(len(payload))}
	frame = append(frame, payload...)
	if _, err := c.conn.Write(frame); err != nil {
		c.conn.Close()
		return err
	}
	opcode, err := c.readByte()
	if err != nil {
		c.conn.Close()
		return err
	}
	if opcode != opProofOfWorkReply {
		c.conn.Close()
		return fmt.Errorf("login: opcode %d while awaiting proof-of-work reply", opcode)
	}
	reply, err := c.readVarShort()
	if err != nil {
		c.conn.Close()
		return err
	}
	if len(reply) < 8 {
		c.conn.Close()
		return fmt.Errorf("login: proof-of-work reply is %d bytes, want at least 8", len(reply))
	}
	result := int64(binary.BigEndian.Uint64(reply))
	if challenge.Verify == nil || !challenge.Verify(result) {
		return c.refuse(Failure{Code: CodeLoginFail1})
	}
	return nil
}

// refuse writes a failure response and closes the connection.
func (c *connection) refuse(f Failure) error {
	frame, err := encodeFailure(f)
	if err != nil {
		c.conn.Close()
		return err
	}
	_, writeErr := c.conn.Write(frame)
	c.conn.Close()
	return writeErr
}

func (c *connection) readByte() (byte, error) {
	var buf [1]byte
	if err := c.readFull(buf[:]); err != nil {
		return 0, err
	}
	return buf[0], nil
}

// readVarShort reads a uint16 length and that many payload bytes.
func (c *connection) readVarShort() ([]byte, error) {
	var length [2]byte
	if err := c.readFull(length[:]); err != nil {
		return nil, err
	}
	payload := make([]byte, binary.BigEndian.Uint16(length[:]))
	if err := c.readFull(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// readFull reads exactly len(buf) bytes, applying the idle timeout
// as a per-message read deadline.
func (c *connection) readFull(buf []byte) error {
	if timeout := c.server.idleTimeout(); timeout > 0 {
		if err := c.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
			return err
		}
	}
	_, err := io.ReadFull(c.reader, buf)
	return err
}

// Responder answers one decoded login or reconnect. Exactly one of
// Fail, Succeed, or SucceedReconnect takes effect; later calls
// return an error. It is safe for concurrent use, so a bridge may
// answer from its own goroutine while a timeout races it.
type Responder struct {
	conn         net.Conn
	block        *Block
	reconnect    bool
	writeTimeout time.Duration

	mu   sync.Mutex
	done bool
}

// Conn is the client connection. The handler owns it until it
// answers; after Succeed it belongs to the returned Session.
func (r *Responder) Conn() net.Conn { return r.conn }

// Block is the decoded login block being answered.
func (r *Responder) Block() *Block { return r.block }

// Reconnect reports whether this is a GAMERECONNECT.
func (r *Responder) Reconnect() bool { return r.reconnect }

// RemoteAddr is the client's address, for the bridge's X-Real-IP
// and logging.
func (r *Responder) RemoteAddr() string {
	if addr := r.conn.RemoteAddr(); addr != nil {
		return addr.String()
	}
	return ""
}

// Fail refuses the login with f and closes the connection.
func (r *Responder) Fail(f Failure) error {
	frame, err := encodeFailure(f)
	if err != nil {
		return err
	}
	if err := r.claim(); err != nil {
		return err
	}
	writeErr := r.write(frame)
	r.conn.Close()
	return writeErr
}

// Succeed accepts a login: it writes the OK response and returns
// the game-channel Session with the ISAAC pair derived from the
// block's seed. It is an error to call it for a reconnect.
func (r *Responder) Succeed(ok Ok) (*Session, error) {
	if r.reconnect {
		return nil, errors.New("login: Succeed called for a reconnect; use SucceedReconnect")
	}
	if err := r.claim(); err != nil {
		return nil, err
	}
	encoder, decoder := gwcrypto.NewIsaacPair(r.block.Seed)
	if err := r.write(encodeOk(ok, encoder)); err != nil {
		r.conn.Close()
		return nil, err
	}
	return &Session{Conn: r.conn, Block: r.block, Encoder: encoder, Decoder: decoder}, nil
}

// SucceedReconnect accepts a reconnect: it writes opcode 15 with
// content and returns the game-channel Session with a fresh ISAAC
// pair from the reconnect block's seed. It is an error to call it
// for a login.
func (r *Responder) SucceedReconnect(content []byte) (*Session, error) {
	if !r.reconnect {
		return nil, errors.New("login: SucceedReconnect called for a login; use Succeed")
	}
	frame, err := encodeReconnectOk(content)
	if err != nil {
		return nil, err
	}
	if err := r.claim(); err != nil {
		return nil, err
	}
	encoder, decoder := gwcrypto.NewIsaacPair(r.block.Seed)
	if err := r.write(frame); err != nil {
		r.conn.Close()
		return nil, err
	}
	return &Session{Conn: r.conn, Block: r.block, Encoder: encoder, Decoder: decoder}, nil
}

// write sends one response frame under the write timeout, clearing
// the deadline afterwards so the game channel inherits none.
func (r *Responder) write(frame []byte) error {
	if r.writeTimeout > 0 {
		r.conn.SetWriteDeadline(time.Now().Add(r.writeTimeout))
		defer r.conn.SetWriteDeadline(time.Time{})
	}
	_, err := r.conn.Write(frame)
	return err
}

func (r *Responder) claim() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return errors.New("login: login already answered")
	}
	r.done = true
	return nil
}

// Session is a logged-in game channel: the connection plus the
// ISAAC opcode ciphers. Encoder masks server-to-client opcodes
// (seed +50 per word), Decoder unmasks client-to-server opcodes
// (seed as sent). Neither cipher is safe for concurrent use; the
// session layer owns one direction each, as rsprot's Session does.
type Session struct {
	Conn    net.Conn
	Block   *Block
	Encoder *gwcrypto.Isaac
	Decoder *gwcrypto.Isaac
}

// EncodeOpcode masks a server-to-client opcode for the wire:
// opcode plus the low byte of the next encoder word.
func (s *Session) EncodeOpcode(opcode byte) byte {
	return opcode + byte(s.Encoder.NextInt())
}

// DecodeOpcode unmasks a client-to-server opcode from the wire:
// the wire byte minus the low byte of the next decoder word.
func (s *Session) DecodeOpcode(wire byte) byte {
	return wire - byte(s.Decoder.NextInt())
}

// Authenticate adapts a synchronous credential check to a Handler,
// for callers that do not need the bridge's asynchronous answer:
// check receives the block and returns either an Ok or a Failure.
// Reconnects are refused with CodeConnectFail. The context is the
// caller's; the login channel does not cancel check when the client
// disconnects, so a check that blocks should watch resp.Conn
// itself through the Handler form instead.
func Authenticate(ctx context.Context, check func(ctx context.Context, block *Block) (Ok, *Failure)) Handler {
	return Handlers{
		Login: func(resp *Responder, block *Block) {
			ok, failure := check(ctx, block)
			if failure != nil {
				resp.Fail(*failure)
				return
			}
			resp.Succeed(ok)
		},
	}
}
