package session

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"osrs-go-server/internal/gateway/prot"
	"osrs-go-server/internal/protocol"
)

// fakeConn is an in-memory net.Conn recording written bytes.
type fakeConn struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	closed    bool
	writeErr  error
	maxWrite  int // partial-write cap per Write call, 0 = unlimited
	closeOnce sync.Once
}

func (c *fakeConn) Read([]byte) (int, error) { return 0, errors.New("fakeConn: no reads") }
func (c *fakeConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	if c.writeErr != nil {
		return 0, c.writeErr
	}
	if c.maxWrite > 0 && len(p) > c.maxWrite {
		p = p[:c.maxWrite]
	}
	return c.buf.Write(p)
}
func (c *fakeConn) Close() error {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
	})
	return nil
}
func (c *fakeConn) LocalAddr() net.Addr              { return nil }
func (c *fakeConn) RemoteAddr() net.Addr             { return nil }
func (c *fakeConn) SetDeadline(time.Time) error      { return nil }
func (c *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *fakeConn) SetWriteDeadline(time.Time) error { return nil }
func (c *fakeConn) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}
func (c *fakeConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// seqEncoder masks opcodes by adding 1, 2, 3, ... so tests can see
// exactly how many ISAAC words a path consumed.
type seqEncoder struct {
	mu sync.Mutex
	n  byte
}

func (e *seqEncoder) EncodeOpcode(opcode byte) byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return opcode + e.n
}
func (e *seqEncoder) consumed() byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.n
}

// fakeBridge is a scriptable BridgeSource.
type fakeBridge struct {
	mu       sync.Mutex
	batches  [][]protocol.Packet
	readErr  error
	pings    []int64
	sent     [][]byte
	closed   bool
	blockCh  chan struct{} // when set, ReadPackets blocks until closed
	closeErr error
}

func (b *fakeBridge) ReadPackets(ctx context.Context) ([]protocol.Packet, error) {
	b.mu.Lock()
	if len(b.batches) > 0 {
		batch := b.batches[0]
		b.batches = b.batches[1:]
		b.mu.Unlock()
		return batch, nil
	}
	err := b.readErr
	block := b.blockCh
	b.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	<-ctx.Done()
	return nil, ctx.Err()
}
func (b *fakeBridge) Send(_ context.Context, packet []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent = append(b.sent, append([]byte(nil), packet...))
	return nil
}
func (b *fakeBridge) SendPing(_ context.Context, nowMillis int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pings = append(b.pings, nowMillis)
	return nil
}
func (b *fakeBridge) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.closed = true
		if b.blockCh != nil {
			close(b.blockCh)
		}
	}
	return b.closeErr
}
func (b *fakeBridge) pingCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pings)
}
func (b *fakeBridge) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

func newTestSession(t *testing.T, cfg Config) (*Session, *fakeConn) {
	t.Helper()
	conn := &fakeConn{}
	if cfg.Channel == nil {
		cfg.Channel = NewChannel(conn, nil)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, conn
}

// enterGame drives a session to IN_GAME with no initial messages.
func enterGame(t *testing.T, s *Session) {
	t.Helper()
	for _, step := range []func() error{s.MarkLoggingIn, s.MarkEntering, s.MarkAwaitingScene} {
		if err := step(); err != nil {
			t.Fatalf("transition: %v", err)
		}
	}
	if err := s.EnterGame(); err != nil {
		t.Fatalf("EnterGame: %v", err)
	}
}

func TestChannelFraming(t *testing.T) {
	conn := &fakeConn{maxWrite: 2} // force partial writes
	enc := &seqEncoder{}
	ch := NewChannel(conn, enc)

	// SERVER_TICK_END: opcode 55, fixed size 0, low priority.
	// MESSAGE_GAME: opcode 85, var-byte.
	// PLAYER_INFO: opcode 108, var-short.
	// WORLDENTITY_INFO_V7: opcode 146 (>= 128: two masked opcode
	// bytes, 128 then 146, as rsprot writes them), var-short.
	// NPC_INFO_SMALL_V6: opcode 149, var-short.
	// Queued tick-end first, it still frames last: rsprot's Session
	// drains its high-priority queue before the low-priority one,
	// and ISAAC masking follows wire order.
	for _, msg := range []Message{
		{Name: "SERVER_TICK_END"},
		{Name: "MESSAGE_GAME", Payload: []byte{1, 2, 3}},
		{Name: "PLAYER_INFO", Payload: []byte{0xaa, 0xbb}},
		{Name: "WORLDENTITY_INFO_V7", Payload: []byte{0}},
		{Name: "NPC_INFO_SMALL_V6", Payload: []byte{0, 0xff, 0xff}},
	} {
		if err := ch.Queue(msg); err != nil {
			t.Fatalf("Queue %s: %v", msg.Name, err)
		}
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("bytes before Flush: %v", got)
	}
	if err := ch.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	want := []byte{
		85 + 1, 3, 1, 2, 3, // masked opcode, var-byte length, payload
		108 + 2, 0, 2, 0xaa, 0xbb, // masked opcode, var-short length, payload
		128 + 3, 146 + 4, 0, 1, 0, // two masked opcode bytes, var-short length, payload
		128 + 5, 149 + 6, 0, 3, 0, 0xff, 0xff,
		55 + 7, // low-priority SERVER_TICK_END frames after the high queue
	}
	if got := conn.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("framed bytes = %v, want %v", got, want)
	}
	if ch.Buffered() != 0 {
		t.Fatalf("Buffered after Flush = %d", ch.Buffered())
	}
}

// TestChannelCategoryOrder pins rsprot's Session queue order at
// login: interface/script/player-op packets queued before the varp
// burst and sync packets still reach the client after them, with
// SERVER_TICK_END last — the Kotlin gateway's stream order. The
// Go channel's original queue-order framing put the interface burst
// first and the real client dropped ~1.15 s after login.
func TestChannelCategoryOrder(t *testing.T) {
	for name := range lowPriorityProt {
		if _, ok := prot.GameServerProt.ByName(name); !ok {
			t.Errorf("lowPriorityProt %q is not a GameServerProt row", name)
		}
	}
	conn := &fakeConn{}
	ch := NewChannel(conn, nil)
	for _, msg := range []Message{
		{Name: "SET_PLAYER_OP", Payload: []byte{0x80, 0xfc, 'x', 0}},
		{Name: "IF_OPENSUB", Payload: make([]byte, 7)},
		{Name: "RUNCLIENTSCRIPT", Payload: []byte{0, 0, 0, 1, 0x82}},
		{Name: "VARP_SMALL", Payload: []byte{0, 1, 2}},
		{Name: "PLAYER_INFO", Payload: []byte{0xaa}},
		{Name: "IF_OPENTOP", Payload: []byte{0, 161}},
		{Name: "UPDATE_STAT_V2", Payload: make([]byte, 7)},
		{Name: "SERVER_TICK_END"},
	} {
		if err := ch.Queue(msg); err != nil {
			t.Fatalf("Queue %s: %v", msg.Name, err)
		}
	}
	if err := ch.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	// Unmasked opcodes in wire order: VARP_SMALL 54, PLAYER_INFO
	// 108, then the low queue in queue order: SET_PLAYER_OP 75,
	// IF_OPENSUB 47, RUNCLIENTSCRIPT 3, IF_OPENTOP 123,
	// UPDATE_STAT_V2 82, SERVER_TICK_END 55.
	want := []byte{
		54, 0, 1, 2,
		108, 0, 1, 0xaa,
		75, 4, 0x80, 0xfc, 'x', 0,
		47, 0, 0, 0, 0, 0, 0, 0,
		3, 0, 5, 0, 0, 0, 1, 0x82,
		123, 0, 161,
		82, 0, 0, 0, 0, 0, 0, 0,
		55,
	}
	if got := conn.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("framed bytes = %v, want %v", got, want)
	}
}

func TestChannelValidationDoesNotConsumeEncoder(t *testing.T) {
	conn := &fakeConn{}
	enc := &seqEncoder{}
	ch := NewChannel(conn, enc)
	for _, msg := range []Message{
		{Name: "NO_SUCH_PACKET"},
		{Name: "OBJ_ADD", Payload: []byte{1}},               // zone sub-packet, NoOpcode
		{Name: "SERVER_TICK_END", Payload: []byte{1}},       // fixed size 0
		{Name: "MESSAGE_GAME", Payload: make([]byte, 256)},  // var-byte overflow
		{Name: "PLAYER_INFO", Payload: make([]byte, 65536)}, // var-short overflow
		{Name: "UPDATE_RUNENERGY", Payload: []byte{1}},      // fixed size 2
	} {
		if err := ch.Queue(msg); err == nil {
			t.Errorf("Queue %s (%d payload) succeeded, want error", msg.Name, len(msg.Payload))
		}
	}
	if enc.consumed() != 0 {
		t.Fatalf("encoder consumed %d words on rejected messages", enc.consumed())
	}
	if err := ch.Queue(Message{Name: "LOGOUT"}); err != nil {
		t.Fatalf("Queue LOGOUT: %v", err)
	}
	if err := ch.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if got, want := conn.bytes(), []byte{61 + 1}; !bytes.Equal(got, want) {
		t.Fatalf("bytes = %v, want %v", got, want)
	}
}

func TestStateMachineTransitions(t *testing.T) {
	s, _ := newTestSession(t, Config{})
	if s.State() != StateConnecting || s.State().String() != "CONNECTING" {
		t.Fatalf("initial state %v", s.State())
	}
	if err := s.MarkAwaitingScene(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("CONNECTING->AWAITING_SCENE err = %v", err)
	}
	if err := s.EnterGame(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("EnterGame from CONNECTING err = %v", err)
	}
	if err := s.BeginLogout(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("BeginLogout from CONNECTING err = %v", err)
	}
	if err := s.MarkLoggingIn(); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkLoggingIn(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("double MarkLoggingIn err = %v", err)
	}
	if err := s.MarkEntering(); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAwaitingScene(); err != nil {
		t.Fatal(err)
	}
	if err := s.EnterGame(); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateInGame {
		t.Fatalf("state %v, want IN_GAME", s.State())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := s.MarkLoggingIn(); !errors.Is(err, ErrClosed) {
		t.Fatalf("transition after close err = %v", err)
	}
	select {
	case <-s.Done():
	default:
		t.Fatal("Done not closed")
	}

	// Ticket path: CONNECTING -> ENTERING directly.
	s2, _ := newTestSession(t, Config{})
	if err := s2.MarkEntering(); err != nil {
		t.Fatalf("ticket-path MarkEntering: %v", err)
	}
}

func TestPreLoginBufferingAndEnterGameOrder(t *testing.T) {
	s, conn := newTestSession(t, Config{})
	// Buffered in CONNECTING, LOGGING_IN, ENTERING, AWAITING_SCENE.
	payload := []byte{9}
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: payload}); err != nil {
		t.Fatal(err)
	}
	payload[0] = 7 // buffered copy must not see this
	if err := s.MarkLoggingIn(); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{Name: "UPDATE_RUNENERGY", Payload: []byte{0, 100}}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkEntering(); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAwaitingScene(); err != nil {
		t.Fatal(err)
	}
	if s.PendingPreLogin() != 2 {
		t.Fatalf("PendingPreLogin = %d, want 2", s.PendingPreLogin())
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("pre-login bytes written early: %v", got)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("pre-login Flush wrote: %v", got)
	}
	// A bad message is rejected at Send, not buffered.
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: make([]byte, 300)}); err == nil {
		t.Fatal("oversize pre-login Send succeeded")
	}

	initial := Message{Name: "REBUILD_NORMAL_V2", Payload: []byte{1, 2}}
	if err := s.EnterGame(initial); err != nil {
		t.Fatal(err)
	}
	// Regression (live RuneLite disconnect ~250 ms after login):
	// EnterGame must queue, not flush. The Kotlin gateway flushes
	// REBUILD_LOGIN only at endTick, together with IF_OPENTOP,
	// PLAYER_INFO/NPC_INFO and SERVER_TICK_END; flushing the
	// rebuild + pre-login interface traffic alone made the real
	// client close the connection before the first tick.
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("EnterGame flushed early: %v", got)
	}
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []byte{
		7, 0, 2, 1, 2, // REBUILD_NORMAL_V2 opcode 7 var-short
		85, 1, 9, // buffered MESSAGE_GAME, original payload
		31, 0, 100, // buffered UPDATE_RUNENERGY opcode 31 fixed 2
		55, // SERVER_TICK_END, same flush as the rebuild
	}
	if got := conn.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("first-tick bytes = %v, want %v", got, want)
	}
	if s.PendingPreLogin() != 0 {
		t.Fatalf("PendingPreLogin after EnterGame = %d", s.PendingPreLogin())
	}
}

func TestTickSyncTickEndAndPing(t *testing.T) {
	bridge := &fakeBridge{}
	now := time.Unix(1_700_000_000, 0)
	syncEnc := SyncEncoderFunc(func(s *Session) ([]Message, error) {
		return []Message{{Name: "PLAYER_INFO", Payload: []byte{0x5a}}}, nil
	})
	s, conn := newTestSession(t, Config{
		Bridge: bridge, Sync: syncEnc,
		Now: func() time.Time { return now },
	})
	// Tick before IN_GAME is a no-op, no SERVER_TICK_END.
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(conn.bytes()) != 0 {
		t.Fatalf("pre-game tick wrote %v", conn.bytes())
	}
	enterGame(t, s)

	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []byte{108, 0, 1, 0x5a, 55} // PLAYER_INFO then SERVER_TICK_END
	if got := conn.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("tick bytes = %v, want %v", got, want)
	}
	if bridge.pingCount() != 1 {
		t.Fatalf("pings after first tick = %d, want 1 (Kotlin pings on first tick)", bridge.pingCount())
	}
	// Within the interval: no second ping.
	now = now.Add(time.Second)
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bridge.pingCount() != 1 {
		t.Fatalf("pings = %d, want 1", bridge.pingCount())
	}
	now = now.Add(DefaultPingInterval)
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bridge.pingCount() != 2 {
		t.Fatalf("pings = %d, want 2", bridge.pingCount())
	}
}

// Round 9: with DeferLoginFlush the first ticks' flushes merge
// into one write when the transition completes, in category
// order — the Kotlin/rsprot stream shape (rebuild/varps/sync,
// varp burst, sync, then the low burst with both
// SERVER_TICK_ENDs). Flushing tick 0 alone put SET_PLAYER_OP /
// IF_* / SERVER_TICK_END ahead of the varp burst and second
// sync, and the real client dropped ~1.2 s after login.
func TestLoginFlushDeferredMergesBurst(t *testing.T) {
	s, conn := newTestSession(t, Config{
		DeferLoginFlush: true,
		LoginFlushDelay: -1, // manual completion only
		PingInterval:    -1,
	})
	enterGame(t, s)
	// Tick 0: rebuild (high) + player op (low), then tick end.
	if err := s.Send(Message{Name: "REBUILD_NORMAL_V2", Payload: []byte{1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{Name: "SET_PLAYER_OP", Payload: []byte{0x80, 0xfc, 'x', 0}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("deferred tick 0 wrote %v", got)
	}
	// The burst after tick 0: varp (high) + interface (low).
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{9}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(Message{Name: "IF_OPENTOP", Payload: []byte{0, 0x21}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("deferred tick 1 wrote %v", got)
	}
	if err := s.CompleteLoginTransition(); err != nil {
		t.Fatal(err)
	}
	want := []byte{
		7, 0, 1, 1, // REBUILD_NORMAL_V2 (high, tick 0)
		85, 1, 9, // MESSAGE_GAME (high, burst)
		// Low queue in queue order: player op, tick end,
		// interface open, tick end.
	}
	// SET_PLAYER_OP / IF_OPENTOP opcodes come from the prot
	// table; append their framed forms via a reference channel.
	ref := &fakeConn{}
	refCh := NewChannel(ref, nil)
	for _, msg := range []Message{
		{Name: "SET_PLAYER_OP", Payload: []byte{0x80, 0xfc, 'x', 0}},
		{Name: "SERVER_TICK_END"},
		{Name: "IF_OPENTOP", Payload: []byte{0, 0x21}},
		{Name: "SERVER_TICK_END"},
	} {
		if err := refCh.Queue(msg); err != nil {
			t.Fatal(err)
		}
	}
	if err := refCh.Flush(); err != nil {
		t.Fatal(err)
	}
	want = append(want, ref.bytes()...)
	if got := conn.bytes(); !bytes.Equal(got, want) {
		t.Fatalf("merged first flush = %v, want %v", got, want)
	}
	// Completion is idempotent; later ticks flush immediately.
	if err := s.CompleteLoginTransition(); err != nil {
		t.Fatal(err)
	}
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); !bytes.Equal(got, append(want, 55)) {
		t.Fatalf("post-transition tick = %v, want merged + tick end", got)
	}
}

// Run completes the login transition after the first bridge
// batch processed while already in game (the buffered login
// burst replayed before Run entered the game; the burst after
// it arrives as that batch).
func TestRunCompletesLoginTransitionAfterFirstBatch(t *testing.T) {
	bridge := &fakeBridge{
		batches: [][]protocol.Packet{{{Opcode: protocol.ServerPlayerSync, Payload: []byte{1}}}},
		blockCh: make(chan struct{}),
	}
	handler := PacketHandlerFunc(func(s *Session, p protocol.Packet) error {
		return s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{9}})
	})
	s, conn := newTestSession(t, Config{
		Bridge: bridge, Handler: handler,
		TickInterval: -1, PingInterval: -1,
		DeferLoginFlush: true, LoginFlushDelay: -1,
	})
	enterGame(t, s)
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); len(got) != 0 {
		t.Fatalf("pre-Run deferred tick wrote %v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !bytes.Contains(conn.bytes(), []byte{85, 1, 9}) {
		if time.Now().After(deadline) {
			t.Fatalf("transition never completed, wrote %v", conn.bytes())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-runErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v, want context.Canceled", err)
	}
}

func TestTickSyncErrorCloses(t *testing.T) {
	boom := errors.New("boom")
	s, conn := newTestSession(t, Config{
		Sync: SyncEncoderFunc(func(*Session) ([]Message, error) { return nil, boom }),
	})
	enterGame(t, s)
	if err := s.Tick(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Tick err = %v", err)
	}
	if s.State() != StateClosed || !conn.isClosed() {
		t.Fatalf("state %v connClosed %v", s.State(), conn.isClosed())
	}
}

func TestHandlePacketGating(t *testing.T) {
	var seen []byte
	var states []State
	handler := PacketHandlerFunc(func(s *Session, p protocol.Packet) error {
		seen = append(seen, p.Opcode)
		states = append(states, s.State())
		return nil
	})
	s, _ := newTestSession(t, Config{Handler: handler})

	// CONNECTING drops everything.
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerPlayerSync}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkLoggingIn(); err != nil {
		t.Fatal(err)
	}
	// LOGGING_IN drops non-login-response; a refusal stays.
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerPlayerSync}); err != nil {
		t.Fatal(err)
	}
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerLoginResponse, Payload: []byte{0}}); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateLoggingIn {
		t.Fatalf("state after refused login %v", s.State())
	}
	// Ok login response -> ENTERING, handler sees it in ENTERING.
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerLoginResponse, Payload: []byte{1}}); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateEntering {
		t.Fatalf("state %v, want ENTERING", s.State())
	}
	// ENTERING holds non-handshake packets.
	held := protocol.Packet{Opcode: 99, Payload: []byte{1}}
	if err := s.HandlePacket(held); err != nil {
		t.Fatal(err)
	}
	if err := s.HandlePacket(protocol.Packet{Opcode: 100}); err != nil {
		t.Fatal(err)
	}
	// HANDSHAKE -> AWAITING_SCENE, then held packets replay in order.
	if err := s.HandlePacket(protocol.Packet{Opcode: protocol.ServerHandshake}); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateAwaitingScene {
		t.Fatalf("state %v, want AWAITING_SCENE", s.State())
	}
	wantSeen := []byte{protocol.ServerLoginResponse, protocol.ServerLoginResponse, protocol.ServerHandshake, 99, 100}
	if !bytes.Equal(seen, wantSeen) {
		t.Fatalf("handler saw opcodes %v, want %v", seen, wantSeen)
	}
	if states[2] != StateAwaitingScene || states[3] != StateAwaitingScene {
		t.Fatalf("handler states %v", states)
	}
}

func TestLogoutResponseFlow(t *testing.T) {
	var seen []byte
	handler := PacketHandlerFunc(func(_ *Session, p protocol.Packet) error {
		seen = append(seen, p.Opcode)
		return nil
	})
	s, conn := newTestSession(t, Config{Handler: handler, LogoutDrain: 20 * time.Millisecond})
	enterGame(t, s)

	// Refused logout reaches the handler; session stays in game.
	refused := protocol.Packet{Opcode: protocol.ServerLogoutResponse, Payload: append([]byte{0}, []byte("busy\x00")...)}
	if err := s.HandlePacket(refused); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateInGame || len(seen) != 1 {
		t.Fatalf("after refused logout state %v seen %v", s.State(), seen)
	}
	// Accepted logout: LOGOUT written, LOGGING_OUT, drain, CLOSED.
	ok := protocol.Packet{Opcode: protocol.ServerLogoutResponse, Payload: []byte{1, 0}}
	if err := s.HandlePacket(ok); err != nil {
		t.Fatal(err)
	}
	if s.State() != StateLoggingOut {
		t.Fatalf("state %v, want LOGGING_OUT", s.State())
	}
	if got := conn.bytes(); !bytes.Equal(got, []byte{61}) {
		t.Fatalf("logout bytes = %v, want [61]", got)
	}
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{1}}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Send during logout err = %v", err)
	}
	if err := s.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := conn.bytes(); !bytes.Equal(got, []byte{61}) {
		t.Fatalf("tick during logout wrote %v", got)
	}
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("logout drain did not close session")
	}
	if !conn.isClosed() {
		t.Fatal("conn not closed after drain")
	}
}

func TestBeginLogoutWriteFailureCloses(t *testing.T) {
	s, conn := newTestSession(t, Config{})
	enterGame(t, s)
	conn.mu.Lock()
	conn.writeErr = errors.New("broken pipe")
	conn.mu.Unlock()
	if err := s.BeginLogout(); err == nil {
		t.Fatal("BeginLogout succeeded on broken conn")
	}
	if s.State() != StateClosed {
		t.Fatalf("state %v, want CLOSED", s.State())
	}
}

func TestRunBridgePacketsAndTicks(t *testing.T) {
	bridge := &fakeBridge{
		batches: [][]protocol.Packet{{{Opcode: protocol.ServerPlayerSync, Payload: []byte{1}}}},
		blockCh: make(chan struct{}),
	}
	entered := make(chan struct{}, 1)
	handler := PacketHandlerFunc(func(s *Session, p protocol.Packet) error {
		if p.Opcode == protocol.ServerPlayerSync && s.State() == StateAwaitingScene {
			if err := s.EnterGame(Message{Name: "REBUILD_NORMAL_V2", Payload: []byte{1}}); err != nil {
				return err
			}
			entered <- struct{}{}
		}
		return nil
	})
	s, conn := newTestSession(t, Config{
		Bridge: bridge, Handler: handler,
		TickInterval: 5 * time.Millisecond, PingInterval: -1,
	})
	for _, step := range []func() error{s.MarkLoggingIn, s.MarkEntering, s.MarkAwaitingScene} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not enter game")
	}
	// Wait for at least one SERVER_TICK_END (55) after the rebuild.
	deadline := time.Now().Add(2 * time.Second)
	for !bytes.Contains(conn.bytes(), []byte{55}) {
		if time.Now().After(deadline) {
			t.Fatalf("no SERVER_TICK_END in %v", conn.bytes())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-runErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return on cancel")
	}
	if s.State() != StateClosed || !bridge.isClosed() || !conn.isClosed() {
		t.Fatalf("state %v bridgeClosed %v connClosed %v", s.State(), bridge.isClosed(), conn.isClosed())
	}
	if err := s.Run(context.Background()); err == nil {
		t.Fatal("second Run succeeded")
	}
}

// The first tick flushes at Run start when already in game, not
// one interval later: the login Ok precedes EnterGame on the
// wire, and the client must not sit a full tick with no rebuild.
func TestRunFirstTickImmediate(t *testing.T) {
	bridge := &fakeBridge{blockCh: make(chan struct{})}
	s, conn := newTestSession(t, Config{
		Bridge: bridge, TickInterval: 10 * time.Second, PingInterval: -1,
	})
	enterGame(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !bytes.Contains(conn.bytes(), []byte{55}) {
		if time.Now().After(deadline) {
			t.Fatalf("no immediate SERVER_TICK_END in %v", conn.bytes())
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-runErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v, want context.Canceled", err)
	}
}

func TestRunBridgeErrorCloses(t *testing.T) {
	boom := errors.New("ws gone")
	bridge := &fakeBridge{readErr: boom}
	s, _ := newTestSession(t, Config{Bridge: bridge, TickInterval: -1})
	enterGame(t, s)
	if err := s.Run(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Run err = %v, want bridge error", err)
	}
	if s.State() != StateClosed {
		t.Fatalf("state %v", s.State())
	}
}

func TestRunBridgeCloseDuringLogoutIsClean(t *testing.T) {
	// Bridge delivers an accepted LOGOUT_RESPONSE, then errors the
	// way TSPS closing its socket after logout looks.
	bridge := &fakeBridge{
		batches: [][]protocol.Packet{{{Opcode: protocol.ServerLogoutResponse, Payload: []byte{1, 0}}}},
		readErr: errors.New("ws closed by server"),
	}
	s, conn := newTestSession(t, Config{
		Bridge: bridge, TickInterval: -1, LogoutDrain: 20 * time.Millisecond,
	})
	enterGame(t, s)
	if err := s.Run(context.Background()); err != nil {
		t.Fatalf("Run err = %v, want nil for logout bridge close", err)
	}
	if s.State() != StateClosed {
		t.Fatalf("state %v", s.State())
	}
	if got := conn.bytes(); !bytes.Equal(got, []byte{61}) {
		t.Fatalf("bytes = %v, want LOGOUT only", got)
	}
}

func TestRunHandlerErrorCloses(t *testing.T) {
	boom := errors.New("translator boom")
	bridge := &fakeBridge{
		batches: [][]protocol.Packet{{{Opcode: 42}}},
		blockCh: make(chan struct{}),
	}
	s, _ := newTestSession(t, Config{
		Bridge: bridge, TickInterval: -1,
		Handler: PacketHandlerFunc(func(*Session, protocol.Packet) error { return boom }),
	})
	enterGame(t, s)
	if err := s.Run(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Run err = %v", err)
	}
	if s.State() != StateClosed {
		t.Fatalf("state %v", s.State())
	}
}

func TestCloseFlushesAndClosesBothSides(t *testing.T) {
	bridge := &fakeBridge{}
	s, conn := newTestSession(t, Config{Bridge: bridge})
	enterGame(t, s)
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{3}}); err != nil {
		t.Fatal(err)
	}
	if len(conn.bytes()) != 0 {
		t.Fatal("in-game Send wrote before flush/tick")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got, want := conn.bytes(), []byte{85, 1, 3}; !bytes.Equal(got, want) {
		t.Fatalf("close-flushed bytes = %v, want %v", got, want)
	}
	if !conn.isClosed() || !bridge.isClosed() {
		t.Fatal("both sides should be closed")
	}
	if err := s.Send(Message{Name: "MESSAGE_GAME", Payload: []byte{3}}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Send after close err = %v", err)
	}
}

func TestNewRequiresChannel(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("New without channel succeeded")
	}
}
