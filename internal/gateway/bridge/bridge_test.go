package bridge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"osrs-go-server/internal/protocol"
)

// capture records what the fake Go server saw, for assertions after
// the client side returns.
type capture struct {
	mu       sync.Mutex
	realIP   string
	username string
	password string
	revision int32
	flags    byte
	hasFlags bool

	handshakeName       string
	handshakeClientType byte
	handshakeCaps       byte

	frames    [][]byte
	closeCode int
	done      chan struct{}
}

func (c *capture) snapshot() *capture {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &capture{
		realIP:              c.realIP,
		username:            c.username,
		password:            c.password,
		revision:            c.revision,
		flags:               c.flags,
		hasFlags:            c.hasFlags,
		handshakeName:       c.handshakeName,
		handshakeClientType: c.handshakeClientType,
		handshakeCaps:       c.handshakeCaps,
		frames:              append([][]byte(nil), c.frames...),
		closeCode:           c.closeCode,
	}
}

// startFake runs handler as the Go server end of one WebSocket. The
// handler speaks the real protocol shapes via internal/protocol
// encoders/decoders, so the bridge is tested against the same bytes
// internal/session sends and accepts.
func startFake(t *testing.T, handler func(conn *websocket.Conn, cap *capture)) (*Client, *capture) {
	t.Helper()
	cap := &capture{done: make(chan struct{})}
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.mu.Lock()
		cap.realIP = r.Header.Get("X-Real-IP")
		cap.mu.Unlock()
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer close(cap.done)
		defer conn.Close()
		handler(conn, cap)
	}))
	t.Cleanup(srv.Close)
	return New(Config{URL: "ws" + strings.TrimPrefix(srv.URL, "http") + "/"}), cap
}

// readLogin reads and records the client's LOGIN packet.
func readLogin(t *testing.T, conn *websocket.Conn, cap *capture) {
	t.Helper()
	_, frame, err := conn.ReadMessage()
	if err != nil {
		t.Errorf("fake server read LOGIN: %v", err)
		return
	}
	packets, err := protocol.DecodeFrame(frame)
	if err != nil || len(packets) != 1 || packets[0].Opcode != protocol.ClientLogin {
		t.Errorf("fake server LOGIN frame = %v, %v", packets, err)
		return
	}
	username, password, revision, flags, hasFlags, err := protocol.DecodeLogin(packets[0].Payload)
	if err != nil {
		t.Errorf("fake server DecodeLogin: %v", err)
		return
	}
	cap.mu.Lock()
	cap.username, cap.password, cap.revision, cap.flags, cap.hasFlags = username, password, revision, flags, hasFlags
	cap.mu.Unlock()
}

// readHandshake reads and records the client's native HANDSHAKE.
func readHandshake(t *testing.T, conn *websocket.Conn, cap *capture) {
	t.Helper()
	_, frame, err := conn.ReadMessage()
	if err != nil {
		t.Errorf("fake server read HANDSHAKE: %v", err)
		return
	}
	packets, err := protocol.DecodeFrame(frame)
	if err != nil || len(packets) != 1 || packets[0].Opcode != protocol.ClientHandshake {
		t.Errorf("fake server HANDSHAKE frame = %v, %v", packets, err)
		return
	}
	name, clientType, caps, err := protocol.DecodeHandshake(packets[0].Payload)
	if err != nil {
		t.Errorf("fake server DecodeHandshake: %v", err)
		return
	}
	cap.mu.Lock()
	cap.handshakeName, cap.handshakeClientType, cap.handshakeCaps = name, clientType, caps
	cap.mu.Unlock()
}

func send(t *testing.T, conn *websocket.Conn, frames ...[]byte) {
	t.Helper()
	for _, frame := range frames {
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			t.Errorf("fake server send: %v", err)
			return
		}
	}
}

// readUntilClose records client frames until the socket closes.
func readUntilClose(conn *websocket.Conn, cap *capture) {
	for {
		_, frame, err := conn.ReadMessage()
		if err != nil {
			if closeErr, ok := err.(*websocket.CloseError); ok {
				cap.mu.Lock()
				cap.closeCode = closeErr.Code
				cap.mu.Unlock()
			}
			return
		}
		cap.mu.Lock()
		cap.frames = append(cap.frames, frame)
		cap.mu.Unlock()
	}
}

func TestLoginSuccess(t *testing.T) {
	appearance := &protocol.PlayerAppearance{
		Gender: 1,
		Colors: []int{1, 2, 3, 4, 5},
		Kits:   []int{10, -1, 12},
		Equip:  []int{-1, 4151},
	}
	// A pre-handshake packet (varp small: id 173 = 1) and a live
	// packet sharing the handshake's frame (tick).
	varp, err := protocol.EncodePacket(protocol.ServerVarpSmall, []byte{0, 173, 1})
	if err != nil {
		t.Fatal(err)
	}
	client, cap := startFake(t, func(conn *websocket.Conn, cap *capture) {
		send(t, conn, protocol.EncodeWelcome(600, 12345))
		readLogin(t, conn, cap)
		send(t, conn, protocol.EncodeLoginResponse(true, -1, "", "Tyler", "saved-token"))
		readHandshake(t, conn, cap)
		frame := append(append([]byte{}, varp...),
			protocol.EncodeHandshake(7, "Tyler", true, appearance, []int{1, 2}, true)...)
		frame = append(frame, protocol.EncodeTick(99, 54321)...)
		send(t, conn, frame)
		readUntilClose(conn, cap)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, session, err := client.LoginWithOptions(ctx, "tyler", "secret", "203.0.113.9",
		LoginOptions{Flags: FlagRemember})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if session == nil {
		t.Fatal("Login returned nil session on success")
	}
	defer session.Close()
	if result.RSCode != CodeOK || !result.OK || result.TSPSCode != -1 {
		t.Errorf("result = %+v, want OK code 2", result)
	}
	if result.DisplayName != "Tyler" || result.LoginToken != "saved-token" {
		t.Errorf("result name/token = %q/%q, want Tyler/saved-token", result.DisplayName, result.LoginToken)
	}
	if session.LoginToken() != "saved-token" || session.Result() != result {
		t.Errorf("session saved result = %+v, want %+v", session.Result(), result)
	}

	hs := session.Handshake()
	if hs.Index != 7 || hs.Name != "Tyler" || !hs.Admin || !hs.Members {
		t.Errorf("handshake = %+v, want index 7 Tyler admin members", hs)
	}
	if hs.Appearance == nil || hs.Appearance.Gender != 1 ||
		len(hs.Appearance.Colors) != 5 || hs.Appearance.Kits[1] != -1 ||
		hs.Appearance.Equipment[1] != 4151 {
		t.Errorf("handshake appearance = %+v", hs.Appearance)
	}
	if len(hs.ChatIcons) != 2 || hs.ChatIcons[0] != 1 || hs.ChatIcons[1] != 2 {
		t.Errorf("handshake chat icons = %v, want [1 2]", hs.ChatIcons)
	}

	buffered := session.BufferedPackets()
	if len(buffered) != 1 || buffered[0].Opcode != protocol.ServerVarpSmall {
		t.Errorf("buffered = %+v, want the pre-handshake varp", buffered)
	}
	// The tick sharing the handshake frame is live traffic.
	packets, err := session.ReadPackets(ctx)
	if err != nil || len(packets) != 1 || packets[0].Opcode != protocol.ServerTick {
		t.Errorf("first ReadPackets = %+v, %v; want the queued tick", packets, err)
	}

	if err := session.SendPing(ctx, 0x0102030405); err != nil {
		t.Errorf("SendPing: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if !session.IsClosed() {
		t.Error("IsClosed = false after Close")
	}
	if err := session.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	<-cap.done

	seen := cap.snapshot()
	if seen.realIP != "203.0.113.9" {
		t.Errorf("X-Real-IP = %q, want 203.0.113.9", seen.realIP)
	}
	if seen.username != "tyler" || seen.password != "secret" || seen.revision != DefaultRevision ||
		!seen.hasFlags || seen.flags != FlagRemember {
		t.Errorf("LOGIN = %q/%q rev %d flags %d (present %v)", seen.username, seen.password, seen.revision, seen.flags, seen.hasFlags)
	}
	if seen.handshakeName != "tyler" || seen.handshakeClientType != 0 ||
		seen.handshakeCaps != protocol.HandshakeCapabilityNativeClient {
		t.Errorf("HANDSHAKE = %q type %d caps %d, want tyler/0/native bit",
			seen.handshakeName, seen.handshakeClientType, seen.handshakeCaps)
	}
	if len(seen.frames) != 1 || len(seen.frames[0]) != 5 || seen.frames[0][0] != protocol.ClientPing {
		t.Errorf("post-login frames = %v, want one PING", seen.frames)
	}
	if seen.closeCode != websocket.CloseNormalClosure {
		t.Errorf("server saw close code %d, want 1000", seen.closeCode)
	}
}

func TestLoginRefused(t *testing.T) {
	client, cap := startFake(t, func(conn *websocket.Conn, cap *capture) {
		send(t, conn, protocol.EncodeWelcome(600, 1))
		readLogin(t, conn, cap)
		send(t, conn, protocol.EncodeLoginResponse(false, 3, "Invalid username or password.", "", ""))
		readUntilClose(conn, cap)
	})
	code, session, err := client.Login(context.Background(), "tyler", "wrong", "203.0.113.9")
	if err != nil {
		t.Fatalf("Login refusal returned error: %v", err)
	}
	if code != CodeInvalidCredentials || session != nil {
		t.Errorf("Login = code %d session %v, want 3 and nil", code, session)
	}
	<-cap.done
	if seen := cap.snapshot(); seen.flags != 0 || seen.closeCode != websocket.CloseNormalClosure {
		t.Errorf("flags %d close %d, want plain login flags 0 and clean close", seen.flags, seen.closeCode)
	}
}

func TestLoginEntryRefusedAfterAccept(t *testing.T) {
	// World full is only known at enterWorld: LOGIN_RESPONSE ok, then
	// a second LOGIN_RESPONSE refusing with TSPS code 2.
	client, _ := startFake(t, func(conn *websocket.Conn, cap *capture) {
		readLogin(t, conn, cap)
		send(t, conn, protocol.EncodeLoginResponse(true, -1, "", "Tyler", ""))
		readHandshake(t, conn, cap)
		send(t, conn, protocol.EncodeLoginResponse(false, 2, "This world is full.", "", ""))
		readUntilClose(conn, cap)
	})
	result, session, err := client.LoginWithOptions(context.Background(), "tyler", "secret", "203.0.113.9", LoginOptions{})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if session != nil || result.OK || result.RSCode != CodeServerFull || result.TSPSCode != 2 {
		t.Errorf("result = %+v session %v, want ServerFull refusal", result, session)
	}
}

func TestMapLoginCode(t *testing.T) {
	cases := []struct {
		tsps    int32
		message string
		want    int
	}{
		{3, "Invalid username or password.", CodeInvalidCredentials},
		{4, "Your account has been disabled.", CodeBanned},
		{5, "Your account is already logged in.", CodeDuplicate},
		{6, "Please close the client and reload to update.", CodeClientOutOfDate},
		{2, "This world is full.", CodeServerFull},
		{27, "Your IP address has been banned.", CodeIPBlocked},
		{8, "The login server is busy.", CodeLoginServerOffline},
		{42, "Some script says no.", CodeDisallowedByScript},
		{42, "", CodeUnknownReply},
	}
	for _, tc := range cases {
		if got := MapLoginCode(tc.tsps, tc.message); got != tc.want {
			t.Errorf("MapLoginCode(%d, %q) = %d, want %d", tc.tsps, tc.message, got, tc.want)
		}
	}
}

func TestLoginDialFailure(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	srv.Close() // nothing listening now
	client := New(Config{URL: url})
	code, session, err := client.Login(context.Background(), "tyler", "secret", "203.0.113.9")
	if err == nil || session != nil || code != CodeLoginServerOffline {
		t.Errorf("Login = code %d session %v err %v, want 8, nil, error", code, session, err)
	}
}

func TestLoginContextTimeout(t *testing.T) {
	client, cap := startFake(t, func(conn *websocket.Conn, cap *capture) {
		readLogin(t, conn, cap)
		readUntilClose(conn, cap) // never answer
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	code, session, err := client.Login(ctx, "tyler", "secret", "203.0.113.9")
	if err == nil || session != nil || code != CodeLoginServerOffline {
		t.Errorf("Login = code %d session %v err %v, want 8, nil, error", code, session, err)
	}
	<-cap.done // the socket was closed, unblocking the server
}

func TestLoginMalformedFrame(t *testing.T) {
	client, _ := startFake(t, func(conn *websocket.Conn, cap *capture) {
		readLogin(t, conn, cap)
		send(t, conn, []byte{0xFE, 1, 2, 3}) // unknown server opcode
		readUntilClose(conn, cap)
	})
	code, session, err := client.Login(context.Background(), "tyler", "secret", "203.0.113.9")
	if err == nil || session != nil || code != CodeUnknownReply {
		t.Errorf("Login = code %d session %v err %v, want 25, nil, error", code, session, err)
	}
}

func TestLoginInvalidRealIP(t *testing.T) {
	client := New(Config{URL: "ws://127.0.0.1:1/"}) // must not be dialled
	code, session, err := client.Login(context.Background(), "tyler", "secret", "not-an-ip")
	if !errors.Is(err, ErrInvalidRealIP) || session != nil || code != CodeIPBlocked {
		t.Errorf("Login = code %d session %v err %v, want 26, nil, ErrInvalidRealIP", code, session, err)
	}
}

func TestSplitServerFrame(t *testing.T) {
	frame := append(protocol.EncodeWelcome(600, 1), protocol.EncodeTick(2, 3)...)
	packets, err := splitServerFrame(frame)
	if err != nil || len(packets) != 2 || packets[0].Opcode != protocol.ServerWelcome || packets[1].Opcode != protocol.ServerTick {
		t.Errorf("splitServerFrame = %+v, %v", packets, err)
	}
	for _, bad := range [][]byte{
		{0xFE},                                  // unknown opcode
		{protocol.ServerLoginResponse},          // truncated var-byte length
		{protocol.ServerLoginResponse, 5, 1, 2}, // overrun
		{protocol.ServerCharacterList, 0},       // truncated var-short length
		{protocol.ServerWelcome, 1, 2},          // truncated fixed packet
	} {
		if _, err := splitServerFrame(bad); !errors.Is(err, errMalformedFrame) {
			t.Errorf("splitServerFrame(%v) err = %v, want malformed", bad, err)
		}
	}
	if packets, err := splitServerFrame(nil); err != nil || len(packets) != 0 {
		t.Errorf("splitServerFrame(nil) = %+v, %v", packets, err)
	}
}

func TestEncodeLoginAndHandshake(t *testing.T) {
	// Byte-exact against the shapes protocol.DecodeLogin /
	// DecodeHandshake accept.
	packets, err := protocol.DecodeFrame(encodeLogin("Tyler", "secret", 242, FlagToken))
	if err != nil || len(packets) != 1 {
		t.Fatalf("DecodeFrame(login) = %+v, %v", packets, err)
	}
	username, password, revision, flags, hasFlags, err := protocol.DecodeLogin(packets[0].Payload)
	if err != nil || username != "Tyler" || password != "secret" || revision != 242 || flags != FlagToken || !hasFlags {
		t.Errorf("DecodeLogin = %q %q %d %d %v, %v", username, password, revision, flags, hasFlags, err)
	}

	packets, err = protocol.DecodeFrame(encodeHandshake("Tyler"))
	if err != nil || len(packets) != 1 {
		t.Fatalf("DecodeFrame(handshake) = %+v, %v", packets, err)
	}
	name, clientType, caps, err := protocol.DecodeHandshake(packets[0].Payload)
	if err != nil || name != "Tyler" || clientType != 0 || caps != protocol.HandshakeCapabilityNativeClient {
		t.Errorf("DecodeHandshake = %q %d %d, %v", name, clientType, caps, err)
	}
}
