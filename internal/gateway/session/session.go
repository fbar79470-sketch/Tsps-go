package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"osrs-go-server/internal/protocol"
)

// State is the GatewaySession lifecycle state, transcribed from the
// Kotlin enum of the same names.
type State int

const (
	// StateConnecting: created, bridge login not yet started.
	StateConnecting State = iota
	// StateLoggingIn: LOGIN sent to TSPS, awaiting LOGIN_RESPONSE.
	StateLoggingIn
	// StateEntering: login accepted, HANDSHAKE sent, awaiting the
	// server HANDSHAKE. Other TSPS packets arriving now are held
	// and replayed after the handshake, as in the Kotlin gateway:
	// TSPS runs its login hooks before answering, so their packets
	// arrive first.
	StateEntering
	// StateAwaitingScene: handshake received, player placed by
	// TSPS, but the client has not been sent REBUILD_LOGIN yet.
	// Outgoing game messages are buffered (see Send).
	StateAwaitingScene
	// StateInGame: REBUILD_LOGIN and the buffered pre-login
	// messages have been sent; ticks run.
	StateInGame
	// StateLoggingOut: TSPS accepted a logout, LOGOUT has been
	// sent to the client, and the transport is draining briefly
	// before close so the client processes it instead of
	// reconnecting.
	StateLoggingOut
	// StateClosed: terminal. Bridge and channel are closed.
	StateClosed
)

// String returns the Kotlin enum name of the state.
func (s State) String() string {
	switch s {
	case StateConnecting:
		return "CONNECTING"
	case StateLoggingIn:
		return "LOGGING_IN"
	case StateEntering:
		return "ENTERING"
	case StateAwaitingScene:
		return "AWAITING_SCENE"
	case StateInGame:
		return "IN_GAME"
	case StateLoggingOut:
		return "LOGGING_OUT"
	case StateClosed:
		return "CLOSED"
	default:
		return fmt.Sprintf("State(%d)", int(s))
	}
}

// Timing defaults from the Kotlin gateway.
const (
	// DefaultTickInterval is one client cycle.
	DefaultTickInterval = 600 * time.Millisecond
	// DefaultPingInterval is the TSPS keepalive cadence: TSPS
	// closes a socket that has pinged once and then gone quiet
	// for 30 s, so the gateway pings every 5 s once in game.
	DefaultPingInterval = 5 * time.Second
	// DefaultLogoutDrain is how long the client transport stays
	// open after LOGOUT is flushed.
	DefaultLogoutDrain = 250 * time.Millisecond
	// DefaultLoginFlushDelay is the login-transition deferral
	// bound (see Config.DeferLoginFlush): long enough for the
	// buffered login burst (tens of ms in captures) to merge
	// into the first flush, short of the next 600 ms server
	// tick.
	DefaultLoginFlushDelay = 300 * time.Millisecond
)

// ErrClosed is returned by sends and transitions on a closed (or
// logging-out) session.
var ErrClosed = errors.New("session: closed")

// ErrInvalidTransition wraps a state change the machine does not
// allow from the current state.
var ErrInvalidTransition = errors.New("session: invalid state transition")

// BridgeSource is the TSPS side of the session: the packet stream
// from the Go server and the way back. bridge.Session satisfies it
// exactly. ReadPackets is called from one goroutine at a time;
// Send, SendPing and Close may race it.
type BridgeSource interface {
	ReadPackets(ctx context.Context) ([]protocol.Packet, error)
	Send(ctx context.Context, packet []byte) error
	SendPing(ctx context.Context, nowMillis int64) error
	Close() error
}

// PacketHandler consumes TSPS server packets the state machine
// lets through (see HandlePacket for the gating) and turns them
// into OSRS messages via Session.Send. This is where the down
// translators and the slice-B entity mirror plug in: on the first
// PLAYER_SYNC in StateAwaitingScene the handler calls
// Session.EnterGame with the REBUILD_LOGIN message; on a refused
// LOGOUT_RESPONSE it sends the game message explaining why.
//
// HandlePacket is never called concurrently, and never while a
// tick is encoding. The handler may call Send, Flush, EnterGame,
// BeginLogout and Close; it must not call HandlePacket, Tick or
// Run.
type PacketHandler interface {
	HandlePacket(s *Session, packet protocol.Packet) error
}

// PacketHandlerFunc adapts a function to PacketHandler.
type PacketHandlerFunc func(s *Session, packet protocol.Packet) error

// HandlePacket calls f.
func (f PacketHandlerFunc) HandlePacket(s *Session, packet protocol.Packet) error {
	return f(s, packet)
}

// SyncEncoder produces the per-tick sync messages (PLAYER_INFO,
// NPC_INFO, rebuilds, zone updates — slice B) in wire order. It is
// called once per tick while in game, after that tick's TSPS
// packets have been handled; the session queues the returned
// messages, then SERVER_TICK_END, then flushes. Returning no
// messages still emits SERVER_TICK_END. An error ends the session,
// as a failed info packet does in the Kotlin gateway: the client's
// entity state would be behind for good.
//
// EncodeTick is never called concurrently with HandlePacket. It
// must return messages rather than calling Session.Send (the tick
// holds the send lock so sync packets and SERVER_TICK_END stay
// together); State is safe to call.
type SyncEncoder interface {
	EncodeTick(s *Session) ([]Message, error)
}

// SyncEncoderFunc adapts a function to SyncEncoder.
type SyncEncoderFunc func(s *Session) ([]Message, error)

// EncodeTick calls f.
func (f SyncEncoderFunc) EncodeTick(s *Session) ([]Message, error) { return f(s) }

// Config configures a Session. Channel is required; Bridge,
// Handler and Sync may be nil (no TSPS stream, packets dropped,
// ticks emit only SERVER_TICK_END), which is how the coordinator
// can stage the slices.
type Config struct {
	Channel *Channel
	Bridge  BridgeSource
	Handler PacketHandler
	Sync    SyncEncoder

	// Client, when set with Decoder and Up, is the OSRS client
	// connection read by the G5 up reader during Run; Up
	// translates each client packet, returned messages queue to
	// the client. Nil = client packets unread (pre-G5 staging).
	Client  io.Reader
	Decoder UpOpcodeDecoder
	Up      func(name string, payload []byte) ([]Message, error)

	// TickInterval is the tick period; zero means
	// DefaultTickInterval, negative disables the Run ticker
	// (drive Tick manually).
	TickInterval time.Duration
	// NpcDrivenTick ends each tick when a TSPS NPC_INFO packet
	// arrives, as the Kotlin gateway's endTick does, instead of
	// on the Run ticker. This keeps PLAYER_INFO/NPC_INFO and
	// SERVER_TICK_END at the same point in the packet stream as
	// Kotlin: mid-burst at login, before the interface/varp
	// traffic of the next server tick, rather than after a whole
	// bridge batch (or up to a timer interval later). Production
	// wiring sets it; the timer form remains for tests/staging.
	NpcDrivenTick bool
	// DeferLoginFlush holds every flush from EnterGame until the
	// login transition completes (CompleteLoginTransition, the
	// first bridge batch processed while already in game, or
	// LoginFlushDelay after EnterGame), as rsprot's Session.flush
	// does until onLoginTransitionComplete: a flush requested
	// before then only records the request. In the Kotlin
	// gateway the Ok write and transition callback run on the
	// Netty executor while the gateway executor races ahead
	// through the buffered login burst, so the first write the
	// client sees merges the first two endTicks and the
	// interface burst queued after them: rebuild, objs, varps,
	// sync, varp burst, sync, then the low-priority burst with
	// both SERVER_TICK_ENDs (byte-diffed captures, rounds 6-8).
	// Flushing the first tick on its own instead put the
	// low-priority burst and a SERVER_TICK_END ahead of the varp
	// burst and second sync, and the real client dropped ~1.2 s
	// after login through every earlier fix. Production wiring
	// sets it; tests/staging flush immediately.
	DeferLoginFlush bool
	// LoginFlushDelay bounds the deferral: the transition
	// completes this long after EnterGame even if no further
	// bridge batch arrives, so a quiet server cannot leave the
	// client without its rebuild. Zero means
	// DefaultLoginFlushDelay, negative disables the fallback
	// (manual CompleteLoginTransition only).
	LoginFlushDelay time.Duration
	// PingInterval is the TSPS keepalive cadence checked each
	// tick; zero means DefaultPingInterval, negative disables
	// pings.
	PingInterval time.Duration
	// LogoutDrain is the post-LOGOUT drain; zero or negative
	// means DefaultLogoutDrain.
	LogoutDrain time.Duration

	// Logf, when set, receives lifecycle notes. Nil discards.
	Logf func(format string, args ...any)
	// Now supplies the clock for ping timing; nil means time.Now.
	Now func() time.Time
}

// Session is one official client and the TSPS session behind it.
//
// Concurrency mirrors the Kotlin single-thread executor: packet
// handling and tick encoding are serialised (dispatchMu), sends are
// serialised so a tick's packets stay together (sendMu), and the
// state itself is mutex-guarded so State, Send, EnterGame,
// BeginLogout and Close are safe from any goroutine. Run drives
// the bridge reader and the tick ticker; the manual methods let
// the coordinator fast-forward states the bridge already passed
// (bridge.Login consumes LOGIN_RESPONSE and HANDSHAKE before
// returning, so a wired session is marked through to
// StateAwaitingScene and the bridge's buffered packets replayed
// through HandlePacket).
type Session struct {
	cfg Config
	ch  *Channel

	mu                  sync.Mutex
	state               State
	beforeLogin         []Message
	beforeHandshake     []protocol.Packet
	lastPing            time.Time
	loginFlushPending   bool
	loginFlushRequested bool
	loginFlushTimer     *time.Timer
	running             bool
	ticked              bool
	logoutTimer         *time.Timer

	dispatchMu sync.Mutex
	sendMu     sync.Mutex
	done       chan struct{}
}

// New creates a session in StateConnecting. It fails without a
// channel: there would be nowhere to send REBUILD_LOGIN.
func New(cfg Config) (*Session, error) {
	if cfg.Channel == nil {
		return nil, errors.New("session: Config.Channel is required")
	}
	if cfg.TickInterval == 0 {
		cfg.TickInterval = DefaultTickInterval
	}
	if cfg.PingInterval == 0 {
		cfg.PingInterval = DefaultPingInterval
	}
	if cfg.LogoutDrain <= 0 {
		cfg.LogoutDrain = DefaultLogoutDrain
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.LoginFlushDelay == 0 {
		cfg.LoginFlushDelay = DefaultLoginFlushDelay
	}
	return &Session{cfg: cfg, ch: cfg.Channel, state: StateConnecting, done: make(chan struct{}),
		loginFlushPending: cfg.DeferLoginFlush}, nil
}

// State returns the current lifecycle state.
func (s *Session) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Done is closed when the session reaches StateClosed.
func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) logf(format string, args ...any) {
	if s.cfg.Logf != nil {
		s.cfg.Logf(format, args...)
	}
}

// transition moves to `to` if the current state is one of `from`.
func (s *Session) transition(to State, from ...State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range from {
		if s.state == f {
			s.state = to
			return nil
		}
	}
	if s.state == StateClosed {
		return ErrClosed
	}
	return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, s.state, to)
}

// MarkLoggingIn records that LOGIN has been sent to TSPS
// (CONNECTING -> LOGGING_IN).
func (s *Session) MarkLoggingIn() error {
	return s.transition(StateLoggingIn, StateConnecting)
}

// MarkEntering records that TSPS accepted the login and HANDSHAKE
// has been sent (LOGGING_IN -> ENTERING, or CONNECTING -> ENTERING
// for the remembered-login ticket path, which skips the password
// login in the Kotlin gateway).
func (s *Session) MarkEntering() error {
	return s.transition(StateEntering, StateLoggingIn, StateConnecting)
}

// MarkAwaitingScene records that the server HANDSHAKE has been
// received (ENTERING -> AWAITING_SCENE).
func (s *Session) MarkAwaitingScene() error {
	return s.transition(StateAwaitingScene, StateEntering)
}

// PendingPreLogin reports how many outgoing messages are buffered
// waiting for EnterGame.
func (s *Session) PendingPreLogin() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.beforeLogin)
}

// Send queues one OSRS message for the client. Before the client
// is in game (CONNECTING through AWAITING_SCENE) the message is
// buffered and sent by EnterGame, in arrival order, after the
// initial rebuild — the Kotlin beforeLogin list. In game it is
// queued on the channel and reaches the client at the next tick
// flush (or an explicit Flush), in rsprot's category order. The
// payload is copied either way, so the caller may reuse its slice.
// A message the prot table cannot
// frame is rejected here, not at EnterGame.
func (s *Session) Send(msg Message) error {
	if _, err := validate(msg); err != nil {
		return err
	}
	s.mu.Lock()
	switch s.state {
	case StateClosed, StateLoggingOut:
		state := s.state
		s.mu.Unlock()
		return fmt.Errorf("%w: send %s in %s", ErrClosed, msg.Name, state)
	case StateInGame:
		s.mu.Unlock()
		s.sendMu.Lock()
		defer s.sendMu.Unlock()
		// Re-check under sendMu: EnterGame/BeginLogout/Close may
		// have moved the state while we waited.
		if st := s.State(); st != StateInGame {
			return fmt.Errorf("%w: send %s in %s", ErrClosed, msg.Name, st)
		}
		return s.ch.Queue(msg)
	default:
		msg.Payload = append([]byte(nil), msg.Payload...)
		s.beforeLogin = append(s.beforeLogin, msg)
		s.mu.Unlock()
		return nil
	}
}

// Flush writes queued in-game messages to the client now, ahead of
// the tick flush (the Kotlin npc-specific-effects path flushes
// mid-tick the same way). Before EnterGame it is a no-op: buffered
// pre-login messages stay buffered.
func (s *Session) Flush() error {
	if st := s.State(); st != StateInGame && st != StateLoggingOut {
		return nil
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	return s.flushLocked()
}

// flushLocked is Channel.Flush under the login-transition
// deferral: while the transition is pending it only records the
// request, as rsprot's Session.flush does before
// onLoginTransitionComplete. Caller holds sendMu.
func (s *Session) flushLocked() error {
	s.mu.Lock()
	if s.loginFlushPending {
		s.loginFlushRequested = true
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return s.ch.Flush()
}

// CompleteLoginTransition ends the login-flush deferral
// (Config.DeferLoginFlush) and writes everything queued so far
// in category order if a flush was requested meanwhile —
// rsprot's onLoginTransitionComplete. Run calls it after the
// first bridge batch processed while already in game, and a
// timer bounds the wait after EnterGame; calling it when no
// deferral is pending is a no-op. A write error closes the
// session and is returned.
func (s *Session) CompleteLoginTransition() error {
	s.sendMu.Lock()
	s.mu.Lock()
	if !s.loginFlushPending {
		s.mu.Unlock()
		s.sendMu.Unlock()
		return nil
	}
	s.loginFlushPending = false
	requested := s.loginFlushRequested
	s.loginFlushRequested = false
	if s.loginFlushTimer != nil {
		s.loginFlushTimer.Stop()
		s.loginFlushTimer = nil
	}
	s.mu.Unlock()
	var err error
	if requested {
		err = s.ch.Flush()
	}
	s.sendMu.Unlock()
	if err != nil {
		s.Close()
		return err
	}
	return nil
}

// EnterGame takes the client in game (AWAITING_SCENE -> IN_GAME):
// the initial messages (REBUILD_LOGIN and anything that must
// precede the buffered traffic, as the Kotlin enterGame queues
// REBUILD_LOGIN, player ops and the name-set varbit) are framed
// first, then every buffered pre-login message in arrival order.
// They are queued, NOT flushed: the Kotlin gateway queues them the
// same way and flushes only at endTick, so REBUILD_LOGIN reaches
// the client in the same write as that tick's IF_OPENTOP (sent by
// TSPS after the first PLAYER_SYNC), PLAYER_INFO, NPC_INFO and
// SERVER_TICK_END. Flushing here instead sent REBUILD_LOGIN plus
// the pre-login interface traffic (IF_OPENSUB/IF_SETHIDE for a root
// that was not open yet) on its own, and the real client closed
// the connection ~250 ms later, before the first tick flush.
func (s *Session) EnterGame(initial ...Message) error {
	for _, msg := range initial {
		if _, err := validate(msg); err != nil {
			return err
		}
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	if s.state != StateAwaitingScene {
		state := s.state
		s.mu.Unlock()
		if state == StateClosed {
			return ErrClosed
		}
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, state, StateInGame)
	}
	buffered := s.beforeLogin
	s.beforeLogin = nil
	s.state = StateInGame
	s.mu.Unlock()

	msgs := make([]Message, 0, len(initial)+len(buffered))
	msgs = append(msgs, initial...)
	msgs = append(msgs, buffered...)
	for _, msg := range msgs {
		if err := s.ch.Queue(msg); err != nil {
			s.Close()
			return err
		}
	}
	// No Flush: the first Tick flushes these together with the
	// sync packets and SERVER_TICK_END (see above). With
	// DeferLoginFlush even that flush waits for the transition
	// to complete, merging the whole login burst into the
	// first write; the timer bounds the wait.
	s.mu.Lock()
	if s.loginFlushPending && s.cfg.LoginFlushDelay > 0 && s.loginFlushTimer == nil {
		s.loginFlushTimer = time.AfterFunc(s.cfg.LoginFlushDelay, func() {
			_ = s.CompleteLoginTransition()
		})
	}
	s.mu.Unlock()
	s.logf("entered game (%d initial, %d buffered pre-login messages)", len(initial), len(buffered))
	return nil
}

// BeginLogout starts a clean logout (IN_GAME -> LOGGING_OUT):
// LOGOUT is framed and flushed, then the transport drains for
// LogoutDrain before Close, so the client processes the logout
// instead of reconnecting. TSPS closes its side as soon as it
// accepts the logout; Run treats that bridge close as expected
// while logging out.
func (s *Session) BeginLogout() error {
	s.sendMu.Lock()
	s.mu.Lock()
	if s.state != StateInGame {
		state := s.state
		s.mu.Unlock()
		s.sendMu.Unlock()
		if state == StateClosed {
			return ErrClosed
		}
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, state, StateLoggingOut)
	}
	s.state = StateLoggingOut
	// Logout must reach the client even if the login transition
	// never completed; the queued burst flushes with it.
	s.loginFlushPending = false
	s.loginFlushRequested = false
	if s.loginFlushTimer != nil {
		s.loginFlushTimer.Stop()
		s.loginFlushTimer = nil
	}
	s.mu.Unlock()
	err := s.ch.Queue(Message{Name: "LOGOUT"})
	if err == nil {
		err = s.ch.Flush()
	}
	s.sendMu.Unlock()
	if err != nil {
		s.Close()
		return err
	}
	s.mu.Lock()
	if s.state == StateLoggingOut {
		s.logoutTimer = time.AfterFunc(s.cfg.LogoutDrain, func() { s.Close() })
	}
	s.mu.Unlock()
	return nil
}

// Close ends the session from any state: buffered channel bytes
// are flushed best-effort, then the client channel and the bridge
// are closed. It is idempotent; later calls return nil. Run
// returns nil when Close ends it.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.state == StateClosed {
		s.mu.Unlock()
		return nil
	}
	s.state = StateClosed
	s.loginFlushPending = false
	if s.loginFlushTimer != nil {
		s.loginFlushTimer.Stop()
		s.loginFlushTimer = nil
	}
	s.beforeLogin = nil
	s.beforeHandshake = nil
	if s.logoutTimer != nil {
		s.logoutTimer.Stop()
		s.logoutTimer = nil
	}
	close(s.done)
	s.mu.Unlock()

	_ = s.ch.Flush()
	err := s.ch.Close()
	if s.cfg.Bridge != nil {
		err = errors.Join(err, s.cfg.Bridge.Close())
	}
	return err
}

// HandlePacket applies the state machine's gating to one TSPS
// server packet and passes what survives to the PacketHandler,
// transcribing the Kotlin onTspsPacket:
//
//   - CONNECTING, LOGGING_OUT, CLOSED: dropped.
//   - LOGGING_IN: only LOGIN_RESPONSE; an ok response moves to
//     ENTERING before the handler sees it, a refusal stays (the
//     login channel answers and closes).
//   - ENTERING: non-HANDSHAKE packets are held; HANDSHAKE moves to
//     AWAITING_SCENE, the handler sees it, then the held packets
//     replay in arrival order.
//   - AWAITING_SCENE, IN_GAME: everything reaches the handler,
//     except an accepted LOGOUT_RESPONSE, which the session acts
//     on itself (BeginLogout in game, Close before it); a refused
//     one reaches the handler so it can tell the player why.
//
// With no handler, packets are dropped after the state machine has
// had its say. A handler error is returned; Run closes the session
// on it, as a half-applied message leaves the mirrors untrusted.
func (s *Session) HandlePacket(packet protocol.Packet) error {
	s.dispatchMu.Lock()
	defer s.dispatchMu.Unlock()
	return s.handlePacket(packet)
}

func (s *Session) handlePacket(packet protocol.Packet) error {
	switch s.State() {
	case StateConnecting, StateLoggingOut, StateClosed:
		return nil
	case StateLoggingIn:
		if packet.Opcode != protocol.ServerLoginResponse {
			return nil
		}
		if len(packet.Payload) > 0 && packet.Payload[0] != 0 {
			_ = s.transition(StateEntering, StateLoggingIn)
		}
		return s.dispatch(packet)
	case StateEntering:
		if packet.Opcode != protocol.ServerHandshake {
			packet.Payload = append([]byte(nil), packet.Payload...)
			s.mu.Lock()
			s.beforeHandshake = append(s.beforeHandshake, packet)
			s.mu.Unlock()
			return nil
		}
		_ = s.transition(StateAwaitingScene, StateEntering)
		if err := s.dispatch(packet); err != nil {
			return err
		}
		s.mu.Lock()
		held := s.beforeHandshake
		s.beforeHandshake = nil
		s.mu.Unlock()
		for _, p := range held {
			if err := s.handlePacket(p); err != nil {
				return err
			}
		}
		return nil
	default: // AWAITING_SCENE, IN_GAME
		if packet.Opcode == protocol.ServerLogoutResponse &&
			len(packet.Payload) > 0 && packet.Payload[0] != 0 {
			if s.State() == StateInGame {
				return s.BeginLogout()
			}
			return s.Close()
		}
		if err := s.dispatch(packet); err != nil {
			return err
		}
		// Kotlin endTick: NPC_INFO is the last sync packet of a
		// TSPS tick, so it flushes everything queued so far plus
		// PLAYER_INFO/NPC_INFO/SERVER_TICK_END, mid-batch if the
		// bridge frame carries the next tick's traffic too.
		if s.cfg.NpcDrivenTick && packet.Opcode == protocol.ServerNpcInfo &&
			s.State() == StateInGame {
			return s.tickLocked(context.Background())
		}
		return nil
	}
}

func (s *Session) dispatch(packet protocol.Packet) error {
	if s.cfg.Handler == nil {
		return nil
	}
	return s.cfg.Handler.HandlePacket(s, packet)
}

// Tick runs one in-game tick: the SyncEncoder's messages, then
// SERVER_TICK_END, then a flush, then the TSPS keepalive ping when
// due. Outside IN_GAME it is a no-op — no SERVER_TICK_END is sent
// before REBUILD_LOGIN or after LOGOUT. Run calls it every
// TickInterval; tests and a sync-frame-driven coordinator may call
// it directly. An encoder, write or ping error closes the session
// and is returned.
func (s *Session) Tick(ctx context.Context) error {
	s.dispatchMu.Lock()
	defer s.dispatchMu.Unlock()
	return s.tickLocked(ctx)
}

// tickLocked is Tick with dispatchMu already held (the
// NPC_INFO-driven endTick inside HandlePacket).
func (s *Session) tickLocked(ctx context.Context) error {
	if s.State() != StateInGame {
		return nil
	}
	s.mu.Lock()
	s.ticked = true
	s.mu.Unlock()
	var msgs []Message
	if s.cfg.Sync != nil {
		var err error
		msgs, err = s.cfg.Sync.EncodeTick(s)
		if err != nil {
			s.Close()
			return fmt.Errorf("session: sync encode: %w", err)
		}
	}
	s.sendMu.Lock()
	for _, msg := range msgs {
		if err := s.ch.Queue(msg); err != nil {
			s.sendMu.Unlock()
			s.Close()
			return err
		}
	}
	if err := s.ch.Queue(Message{Name: "SERVER_TICK_END"}); err != nil {
		s.sendMu.Unlock()
		s.Close()
		return err
	}
	err := s.flushLocked()
	s.sendMu.Unlock()
	if err != nil {
		s.Close()
		return err
	}
	return s.keepAlive(ctx)
}

// keepAlive pings TSPS when the interval has elapsed. lastPing
// starts at the zero time, so the first tick pings, as in the
// Kotlin gateway.
func (s *Session) keepAlive(ctx context.Context) error {
	if s.cfg.Bridge == nil || s.cfg.PingInterval < 0 {
		return nil
	}
	now := s.cfg.Now()
	s.mu.Lock()
	due := now.Sub(s.lastPing) >= s.cfg.PingInterval
	if due {
		s.lastPing = now
	}
	s.mu.Unlock()
	if !due {
		return nil
	}
	if err := s.cfg.Bridge.SendPing(ctx, now.UnixMilli()); err != nil {
		s.Close()
		return fmt.Errorf("session: bridge ping: %w", err)
	}
	return nil
}

// Run drives the session until it closes, the bridge fails, a
// handler/tick error ends it, or ctx is cancelled. It owns the
// bridge reader goroutine and the tick ticker; packet handling and
// ticks are serialised with each other and with manual
// HandlePacket/Tick calls.
//
// Return values: nil when Close (including the logout drain) ends
// the session or the bridge closes during LOGGING_OUT, which TSPS
// does as soon as it accepts a logout; the bridge/handler/tick
// error otherwise, with the session closed; ctx.Err() on
// cancellation, also closing the session. Run may be called once.
//
// Note on the clock: the Kotlin gateway ends each tick when TSPS's
// NPC_INFO arrives. This slice ticks on its own 600 ms timer, with
// bridge packets applied as they arrive between ticks; the sync
// encoder decides what each tick carries. A coordinator that wants
// the sync-frame-driven clock can disable the ticker
// (TickInterval < 0) and call Tick from its handler.
func (s *Session) Run(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("session: Run called twice")
	}
	if s.state == StateClosed {
		s.mu.Unlock()
		return ErrClosed
	}
	s.running = true
	s.mu.Unlock()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type bridgeResult struct {
		packets []protocol.Packet
		err     error
	}
	var bridgeCh chan bridgeResult
	if s.cfg.Bridge != nil {
		bridgeCh = make(chan bridgeResult, 1)
		go func() {
			for {
				packets, err := s.cfg.Bridge.ReadPackets(ctx)
				select {
				case bridgeCh <- bridgeResult{packets, err}:
				case <-ctx.Done():
					return
				}
				if err != nil {
					return
				}
			}
		}()
	}

	type upResult struct {
		name    string
		payload []byte
		err     error
	}
	var upCh chan upResult
	if s.cfg.Client != nil && s.cfg.Decoder != nil && s.cfg.Up != nil {
		upCh = make(chan upResult, 1)
		var pendingName string
		var pendingPayload []byte
		reader := NewUpReader(s.cfg.Client, s.cfg.Decoder, func(name string, payload []byte) error {
			pendingName, pendingPayload = name, payload
			return nil
		})
		go func() {
			for {
				pendingName, pendingPayload = "", nil
				err := reader.ReadOne()
				select {
				case upCh <- upResult{pendingName, pendingPayload, err}:
				case <-ctx.Done():
					return
				}
				if err != nil {
					return
				}
			}
		}()
	}

	var tickCh <-chan time.Time
	if s.cfg.TickInterval > 0 && !s.cfg.NpcDrivenTick {
		ticker := time.NewTicker(s.cfg.TickInterval)
		defer ticker.Stop()
		tickCh = ticker.C
	}

	// First tick flushes immediately, not one interval later: the
	// login Ok has already been written by the time the session
	// enters game, and the Kotlin gateway flushes REBUILD_LOGIN +
	// the pre-login burst in the same write as the Ok (its endTick
	// is NPC_INFO-driven). Waiting for the first ticker tick left
	// the client sitting in the login transition for a full
	// 600 ms with no rebuild (measured Ok -> first game packet
	// 0.601 s in capture), one of the remaining live-login
	// disconnect suspects. A session already in game at Run start
	// (the wired login path replays buffered packets first) ticks
	// now; one that enters during Run ticks right after the bridge
	// batch that entered it (below). Ticker-disabled sessions keep
	// manual Tick control.
	firstTick := func() error {
		if s.cfg.NpcDrivenTick || s.cfg.TickInterval <= 0 || s.State() != StateInGame {
			return nil
		}
		s.mu.Lock()
		done := s.ticked
		s.mu.Unlock()
		if done {
			return nil
		}
		return s.Tick(ctx)
	}
	if err := firstTick(); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			// Distinguish our own cancel-on-exit from the
			// caller's: Done closing means Close ran.
			select {
			case <-s.done:
				return nil
			default:
			}
			s.Close()
			return ctx.Err()
		case <-s.done:
			return nil
		case result := <-bridgeCh:
			if result.err != nil {
				if s.State() == StateClosed {
					// Close raced the reader (it closes the
					// bridge); that is a clean end.
					return nil
				}
				if s.State() == StateLoggingOut {
					// TSPS closes its socket right after
					// accepting logout; the drain timer
					// finishes the close.
					bridgeCh = nil
					continue
				}
				s.Close()
				return fmt.Errorf("session: bridge read: %w", result.err)
			}
			enteredBeforeBatch := s.State() == StateInGame
			for _, packet := range result.packets {
				if err := s.HandlePacket(packet); err != nil {
					s.Close()
					return err
				}
			}
			if err := firstTick(); err != nil {
				return err
			}
			// Login transition: the first batch processed while
			// already in game is the login burst the Kotlin
			// gateway merges into its first write (see
			// Config.DeferLoginFlush); release the deferred
			// flush now that it is queued. A batch that entered
			// the game itself does not count — the burst after
			// EnterGame is still to come, and the EnterGame
			// timer bounds the wait if it never does.
			if enteredBeforeBatch {
				if err := s.CompleteLoginTransition(); err != nil {
					return err
				}
			}
		case result := <-upCh:
			if result.err != nil {
				if s.State() == StateClosed || s.State() == StateLoggingOut {
					upCh = nil
					continue
				}
				s.Close()
				return fmt.Errorf("session: client read: %w", result.err)
			}
			msgs, err := s.cfg.Up(result.name, result.payload)
			if err != nil {
				s.logf("up %s: %v", result.name, err)
				continue
			}
			for _, msg := range msgs {
				if err := s.Send(msg); err != nil {
					s.Close()
					return err
				}
			}
			if err := s.Flush(); err != nil {
				s.Close()
				return err
			}
		case <-tickCh:
			if err := s.Tick(ctx); err != nil {
				return err
			}
		}
	}
}
