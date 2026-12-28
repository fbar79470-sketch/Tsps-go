package login

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"sync"
	"testing"
	"time"

	"osrs-go-server/internal/gateway/gwcrypto"
)

// The test client below builds login blocks the way the Kotlin
// gateway's headless test client does (HeadlessClient.loginBlock):
// header, RSA block (marker, seed, session id, OTP, credential),
// XTEA block (username, display, UUID, host stats, CRCs). It is the
// client-side inverse of the decoder under test.

var (
	testKeyOnce sync.Once
	testKey     *rsa.PrivateKey
	testKeyPair *gwcrypto.RSAKeyPair
)

func keys(t *testing.T) (*rsa.PrivateKey, *gwcrypto.RSAKeyPair) {
	t.Helper()
	testKeyOnce.Do(func() {
		key, err := rsa.GenerateKey(rand.Reader, gwcrypto.RSAKeyBits)
		if err != nil {
			panic(err)
		}
		testKey = key
		testKeyPair = &gwcrypto.RSAKeyPair{Exponent: key.D, Modulus: key.N}
	})
	return testKey, testKeyPair
}

type blockOptions struct {
	revision     int32
	clientType   byte
	seed         [4]int32
	sessionID    int64
	username     string
	password     string
	token        string // non-empty selects token authentication
	authType     byte   // overrides the credential type byte when set via authTypeSet
	authTypeSet  bool
	otpType      byte
	otpTypeSet   bool
	otpValue     int32
	jxSessionID  string
	reconnect    bool
	reconnectKey [4]int32
	marker       byte
	crcs         [23]int32
	deepLinks    []int32
}

func (o *blockOptions) defaults() {
	if o.revision == 0 {
		o.revision = Revision
	}
	if o.clientType == 0 {
		o.clientType = ClientDesktop
	}
	if o.seed == [4]int32{} {
		o.seed = [4]int32{111, -222, 333333, -4444444}
	}
	if o.username == "" {
		o.username = "Tyler"
	}
	if o.password == "" {
		o.password = "hunter2"
	}
	if o.marker == 0 {
		o.marker = 1
	}
	if !o.otpTypeSet {
		o.otpType = byte(OTPNone)
	}
}

// build returns the GAMELOGIN/GAMERECONNECT payload (after the
// opcode and var-short length).
func (o blockOptions) build(t *testing.T) []byte {
	t.Helper()
	o.defaults()
	key, _ := keys(t)

	var rsaPlain []byte
	rsaPlain = append(rsaPlain, o.marker)
	for _, word := range o.seed {
		rsaPlain = binary.BigEndian.AppendUint32(rsaPlain, uint32(word))
	}
	rsaPlain = binary.BigEndian.AppendUint64(rsaPlain, uint64(o.sessionID))
	if o.reconnect {
		for _, word := range o.reconnectKey {
			rsaPlain = binary.BigEndian.AppendUint32(rsaPlain, uint32(word))
		}
	} else {
		rsaPlain = append(rsaPlain, o.otpType)
		switch OTPKind(o.otpType) {
		case OTPTrustedComputer:
			rsaPlain = binary.BigEndian.AppendUint32(rsaPlain, uint32(o.otpValue))
		case OTPTrustedAuthenticator, OTPUntrusted:
			rsaPlain = append(rsaPlain, byte(o.otpValue>>16), byte(o.otpValue>>8), byte(o.otpValue), 0)
		default: // OTPNone
			rsaPlain = binary.BigEndian.AppendUint32(rsaPlain, 0)
		}
		authType := byte(0)
		credential := o.password
		if o.token != "" {
			authType = 2
			credential = o.token
		}
		if o.authTypeSet {
			authType = o.authType
		}
		rsaPlain = append(rsaPlain, authType)
		rsaPlain = append(rsaPlain, credential...)
		rsaPlain = append(rsaPlain, 0)
		if o.jxSessionID != "" {
			rsaPlain = append(rsaPlain, 1)
			rsaPlain = append(rsaPlain, o.jxSessionID...)
			rsaPlain = append(rsaPlain, 0)
		} else {
			rsaPlain = append(rsaPlain, 0)
		}
	}
	ciphertext := new(big.Int).Exp(new(big.Int).SetBytes(rsaPlain), big.NewInt(65537), key.N).Bytes()
	if ciphertext[0]&0x80 != 0 {
		ciphertext = append([]byte{0}, ciphertext...)
	}

	var xteaPlain []byte
	xteaPlain = append(xteaPlain, o.username...)
	xteaPlain = append(xteaPlain, 0)
	xteaPlain = append(xteaPlain, 0x2) // resizable, not low detail
	xteaPlain = binary.BigEndian.AppendUint16(xteaPlain, 765)
	xteaPlain = binary.BigEndian.AppendUint16(xteaPlain, 503)
	for i := range 24 {
		xteaPlain = append(xteaPlain, byte(i))
	}
	xteaPlain = append(xteaPlain, "site"...)
	xteaPlain = append(xteaPlain, 0)
	xteaPlain = binary.BigEndian.AppendUint32(xteaPlain, 42) // affiliate
	xteaPlain = append(xteaPlain, byte(len(o.deepLinks)))
	for _, link := range o.deepLinks {
		xteaPlain = binary.BigEndian.AppendUint32(xteaPlain, uint32(link))
	}
	xteaPlain = append(xteaPlain, hostPlatformStats()...)
	xteaPlain = append(xteaPlain, ClientDesktop) // deprecated client type
	xteaPlain = binary.BigEndian.AppendUint32(xteaPlain, 0x12345678)
	for _, entry := range crcOrder {
		xteaPlain = append(xteaPlain, crcBytes(o.crcs[entry.index], entry.alt)...)
	}
	xteaCipher := make([]byte, len(xteaPlain))
	gwcrypto.XTEAKey(o.seed).Encrypt(xteaCipher, xteaPlain)

	var payload []byte
	payload = binary.BigEndian.AppendUint32(payload, uint32(o.revision))
	payload = binary.BigEndian.AppendUint32(payload, 1) // sub version
	payload = binary.BigEndian.AppendUint32(payload, 1) // server version
	payload = append(payload, o.clientType, 0, 0)       // client, platform, external authenticator
	payload = binary.BigEndian.AppendUint16(payload, uint16(len(ciphertext)))
	payload = append(payload, ciphertext...)
	payload = append(payload, xteaCipher...)
	return payload
}

// hostPlatformStats is the headless client's stats block.
func hostPlatformStats() []byte {
	var b []byte
	b = append(b, 9, 1, 1)                     // version, os, 64-bit
	b = binary.BigEndian.AppendUint16(b, 10)   // os version
	b = append(b, 1, 17, 0, 0, 1)              // java vendor/version, not applet
	b = binary.BigEndian.AppendUint16(b, 1024) // max memory
	b = append(b, 4)                           // processors
	b = append(b, 0, 0x20, 0)                  // system memory 8192 (i24)
	b = binary.BigEndian.AppendUint16(b, 0)    // system speed
	for range 4 {
		b = append(b, 0, 0) // gpu strings, jstr2 empty
	}
	b = append(b, 0)                        // gpu driver month
	b = binary.BigEndian.AppendUint16(b, 0) // gpu driver year
	b = append(b, 0, 0, 0, 0)               // cpu manufacturer/brand, jstr2 empty
	b = append(b, 4, 4)                     // cpu counts
	for range 3 {
		b = binary.BigEndian.AppendUint32(b, 0) // cpu features
	}
	b = binary.BigEndian.AppendUint32(b, 0) // cpu signature
	b = append(b, 0, 0, 0, 0)               // client/device name, jstr2 empty
	return b
}

// crcBytes encodes one CRC word with the inverse of reader.i32Alt.
func crcBytes(value int32, alt int) []byte {
	var shifts [4]uint
	switch alt {
	case 1:
		shifts = [4]uint{0, 8, 16, 24}
	case 2:
		shifts = [4]uint{8, 0, 24, 16}
	case 3:
		shifts = [4]uint{16, 24, 0, 8}
	default:
		shifts = [4]uint{24, 16, 8, 0}
	}
	out := make([]byte, 4)
	for i, shift := range shifts {
		out[i] = byte(value >> shift)
	}
	return out
}

// startServer serves srv on loopback and returns its address.
func startServer(t *testing.T, srv *Server) string {
	t.Helper()
	_, pair := keys(t)
	if srv.RSAKey == nil {
		srv.RSAKey = pair
	}
	if srv.SessionID == nil {
		srv.SessionID = func(string) int64 { return 0x1122334455667788 }
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go srv.Serve(listener)
	return listener.Addr().String()
}

// dialInit connects, sends INIT_GAME_CONNECTION, and returns the
// connection and the session id from the SUCCESSFUL reply.
func dialInit(t *testing.T, addr string) (net.Conn, int64) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{opInitGameConnection}); err != nil {
		t.Fatal(err)
	}
	var reply [9]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		t.Fatalf("init reply: %v", err)
	}
	if reply[0] != CodeSuccessful {
		t.Fatalf("init reply code = %d, want %d", reply[0], CodeSuccessful)
	}
	return conn, int64(binary.BigEndian.Uint64(reply[1:]))
}

// sendLogin writes one GAMELOGIN/GAMERECONNECT frame.
func sendLogin(t *testing.T, conn net.Conn, reconnect bool, payload []byte) {
	t.Helper()
	opcode := byte(opGameLogin)
	if reconnect {
		opcode = opGameReconnect
	}
	frame := []byte{opcode, byte(len(payload) >> 8), byte(len(payload))}
	frame = append(frame, payload...)
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
}

func readByte(t *testing.T, conn net.Conn) byte {
	t.Helper()
	var buf [1]byte
	if _, err := io.ReadFull(conn, buf[:]); err != nil {
		t.Fatalf("read response code: %v", err)
	}
	return buf[0]
}

// expectClosed asserts the server closes without another byte.
func expectClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	var buf [1]byte
	_, err := conn.Read(buf[:])
	if err == nil {
		t.Fatalf("server sent byte %d, want silent close", buf[0])
	}
}

func TestLoginSuccess(t *testing.T) {
	type result struct {
		block   *Block
		session *Session
	}
	results := make(chan result, 1)
	srv := &Server{Handler: Handlers{Login: func(resp *Responder, block *Block) {
		session, err := resp.Succeed(Ok{StaffModLevel: 2, Index: 7, Member: true, UserID: 7})
		if err != nil {
			t.Errorf("Succeed: %v", err)
		}
		results <- result{block, session}
	}}}
	addr := startServer(t, srv)
	conn, sessionID := dialInit(t, addr)
	if sessionID != 0x1122334455667788 {
		t.Fatalf("session id = %#x", sessionID)
	}
	opts := blockOptions{sessionID: sessionID, deepLinks: []int32{5, -6}}
	opts.defaults()
	for i := range opts.crcs {
		opts.crcs[i] = int32(0x1000 + i)
	}
	sendLogin(t, conn, false, opts.build(t))

	var frame [36]byte
	if _, err := io.ReadFull(conn, frame[:]); err != nil {
		t.Fatalf("OK frame: %v", err)
	}
	if frame[0] != CodeOK || frame[1] != 37 {
		t.Fatalf("OK frame starts %d, %d; want 2, 37", frame[0], frame[1])
	}
	payload := frame[2:]
	if !bytes.Equal(payload[:5], make([]byte, 5)) {
		t.Errorf("authenticator bytes = %v, want zeros", payload[:5])
	}
	if payload[5] != 2 || payload[6] != 0 {
		t.Errorf("staff/player mod = %d/%d, want 2/0", payload[5], payload[6])
	}
	if index := binary.BigEndian.Uint16(payload[7:]); index != 7 {
		t.Errorf("index = %d, want 7", index)
	}
	if payload[9] != 1 {
		t.Errorf("member = %d, want 1", payload[9])
	}
	if userID := binary.BigEndian.Uint64(payload[18:]); userID != 7 {
		t.Errorf("user id = %d, want 7", userID)
	}

	res := <-results
	got, session := res.block, res.session
	if got == nil {
		t.Fatal("handler not called")
	}
	if got.Username != "Tyler" || got.Auth.Kind != AuthPassword || got.Auth.Password != "hunter2" {
		t.Errorf("credentials = %q/%d/%q", got.Username, got.Auth.Kind, got.Auth.Password)
	}
	if got.Auth.OTP.Kind != OTPNone || got.Auth.JXSessionID != "" {
		t.Errorf("otp/jx = %d/%q", got.Auth.OTP.Kind, got.Auth.JXSessionID)
	}
	if got.Seed != opts.seed || got.SessionID != sessionID {
		t.Errorf("seed/session = %v/%#x", got.Seed, got.SessionID)
	}
	if !got.Resizable || got.LowDetail || got.Width != 765 || got.Height != 503 {
		t.Errorf("display = resizable %v low %v %dx%d", got.Resizable, got.LowDetail, got.Width, got.Height)
	}
	if got.UUID[23] != 23 || got.SiteSettings != "site" || got.Affiliate != 42 {
		t.Errorf("uuid/site/affiliate = %v/%q/%d", got.UUID, got.SiteSettings, got.Affiliate)
	}
	if len(got.DeepLinks) != 2 || got.DeepLinks[0] != 5 || got.DeepLinks[1] != -6 {
		t.Errorf("deep links = %v", got.DeepLinks)
	}
	stats := got.HostPlatformStats
	if stats.Version != 9 || !stats.OS64Bit || stats.JavaVersionMajor != 17 || stats.SystemMemory != 8192 || stats.CPUCount1 != 4 {
		t.Errorf("host stats = %+v", stats)
	}
	if got.DeprecatedClientType != ClientDesktop || got.ReflectionCheckerConst != 0x12345678 {
		t.Errorf("deprecated/reflection = %d/%#x", got.DeprecatedClientType, got.ReflectionCheckerConst)
	}
	if got.CRCs != opts.crcs {
		t.Errorf("CRCs = %v, want %v", got.CRCs, opts.crcs)
	}
	if got.Header.Version != Revision || got.Header.ClientType != ClientDesktop {
		t.Errorf("header = %+v", got.Header)
	}

	// ISAAC: the client's encoder is seeded as sent, its decoder
	// +50; the session's pair is the mirror image.
	if session == nil {
		t.Fatal("no session")
	}
	// A fresh pair mirrors the session's initial state: the client
	// sends with the seed cipher (the pair's decoder) and reads
	// with the +50 cipher (the pair's encoder).
	plus50, seedCipher := gwcrypto.NewIsaacPair(opts.seed)
	for _, opcode := range []byte{0, 55, 200} {
		wire := opcode + byte(seedCipher.NextInt())
		if decoded := session.DecodeOpcode(wire); decoded != opcode {
			t.Errorf("DecodeOpcode(%d) = %d, want %d", wire, decoded, opcode)
		}
		wire = session.EncodeOpcode(opcode)
		if decoded := wire - byte(plus50.NextInt()); decoded != opcode {
			t.Errorf("client decode of EncodeOpcode(%d) = %d", opcode, decoded)
		}
	}
}

func TestLoginTokenAndOTP(t *testing.T) {
	blocks := make(chan *Block, 1)
	srv := &Server{Handler: Handlers{Login: func(resp *Responder, block *Block) {
		blocks <- block
		resp.Fail(Failure{Code: CodeInvalidCredentials})
	}}}
	addr := startServer(t, srv)
	conn, sessionID := dialInit(t, addr)
	opts := blockOptions{
		sessionID:   sessionID,
		token:       "remember-me",
		otpType:     byte(OTPTrustedAuthenticator),
		otpTypeSet:  true,
		otpValue:    123456,
		jxSessionID: "jx-session",
	}
	sendLogin(t, conn, false, opts.build(t))
	if code := readByte(t, conn); code != CodeInvalidCredentials {
		t.Fatalf("response = %d, want %d", code, CodeInvalidCredentials)
	}
	expectClosed(t, conn)
	got := <-blocks
	if got.Auth.Kind != AuthToken || got.Auth.Token != "remember-me" {
		t.Errorf("auth = %+v", got.Auth)
	}
	if got.Auth.OTP.Kind != OTPTrustedAuthenticator || got.Auth.OTP.Value != 123456 {
		t.Errorf("otp = %+v", got.Auth.OTP)
	}
	if got.Auth.JXSessionID != "jx-session" {
		t.Errorf("jx session = %q", got.Auth.JXSessionID)
	}
}

func TestLoginRejections(t *testing.T) {
	never := Handlers{Login: func(resp *Responder, block *Block) {
		t.Error("handler called for a rejected login")
		resp.Fail(Failure{Code: CodeUnknownReply})
	}}
	addr := startServer(t, &Server{Handler: never})

	t.Run("revision mismatch answers 6", func(t *testing.T) {
		conn, sessionID := dialInit(t, addr)
		sendLogin(t, conn, false, blockOptions{sessionID: sessionID, revision: 241}.build(t))
		if code := readByte(t, conn); code != CodeClientOutOfDate {
			t.Fatalf("response = %d, want %d", code, CodeClientOutOfDate)
		}
		expectClosed(t, conn)
	})

	t.Run("unsupported client closes silently", func(t *testing.T) {
		conn, sessionID := dialInit(t, addr)
		sendLogin(t, conn, false, blockOptions{sessionID: sessionID, clientType: ClientAndroid}.build(t))
		expectClosed(t, conn)
	})

	t.Run("session id mismatch answers 22", func(t *testing.T) {
		conn, _ := dialInit(t, addr)
		sendLogin(t, conn, false, blockOptions{sessionID: 999}.build(t))
		if code := readByte(t, conn); code != CodeInvalidLoginPacket {
			t.Fatalf("response = %d, want %d", code, CodeInvalidLoginPacket)
		}
		expectClosed(t, conn)
	})

	t.Run("bad RSA marker closes silently", func(t *testing.T) {
		conn, sessionID := dialInit(t, addr)
		sendLogin(t, conn, false, blockOptions{sessionID: sessionID, marker: 2}.build(t))
		expectClosed(t, conn)
	})

	t.Run("unknown auth type closes silently", func(t *testing.T) {
		conn, sessionID := dialInit(t, addr)
		opts := blockOptions{sessionID: sessionID, authType: 1, authTypeSet: true}
		sendLogin(t, conn, false, opts.build(t))
		expectClosed(t, conn)
	})
}

func TestReconnect(t *testing.T) {
	blocks := make(chan *Block, 1)
	srv := &Server{Handler: Handlers{Reconnect: func(resp *Responder, block *Block) {
		blocks <- block
		if _, err := resp.SucceedReconnect([]byte{9, 8, 7}); err != nil {
			t.Errorf("SucceedReconnect: %v", err)
		}
	}}}
	addr := startServer(t, srv)
	conn, sessionID := dialInit(t, addr)
	key := [4]int32{10, 20, 30, 40}
	opts := blockOptions{sessionID: sessionID, reconnect: true, reconnectKey: key}
	sendLogin(t, conn, true, opts.build(t))
	var frame [6]byte
	if _, err := io.ReadFull(conn, frame[:]); err != nil {
		t.Fatalf("reconnect OK frame: %v", err)
	}
	if want := []byte{CodeReconnectOK, 0, 3, 9, 8, 7}; !bytes.Equal(frame[:], want) {
		t.Fatalf("frame = %v, want %v", frame, want)
	}
	got := <-blocks
	if got == nil || got.ReconnectKey == nil || *got.ReconnectKey != gwcrypto.XTEAKey(key) {
		t.Fatalf("reconnect key = %v", got)
	}
	if got.Username != "Tyler" {
		t.Errorf("username = %q", got.Username)
	}
}

func TestReconnectDefaultRefusalAndBadBlock(t *testing.T) {
	addr := startServer(t, &Server{}) // no handler: defaults refuse

	conn, sessionID := dialInit(t, addr)
	opts := blockOptions{sessionID: sessionID, reconnect: true, reconnectKey: [4]int32{1, 2, 3, 4}}
	sendLogin(t, conn, true, opts.build(t))
	if code := readByte(t, conn); code != CodeConnectFail {
		t.Fatalf("default reconnect response = %d, want %d", code, CodeConnectFail)
	}
	expectClosed(t, conn)

	conn, sessionID = dialInit(t, addr)
	opts = blockOptions{sessionID: sessionID, reconnect: true, marker: 2}
	sendLogin(t, conn, true, opts.build(t))
	if code := readByte(t, conn); code != CodeLoginFail2 {
		t.Fatalf("bad reconnect block response = %d, want %d", code, CodeLoginFail2)
	}
	expectClosed(t, conn)

	// Default login refusal is login-server-offline.
	conn, sessionID = dialInit(t, addr)
	sendLogin(t, conn, false, blockOptions{sessionID: sessionID}.build(t))
	if code := readByte(t, conn); code != CodeLoginServerOffline {
		t.Fatalf("default login response = %d, want %d", code, CodeLoginServerOffline)
	}
}

type fixedProofOfWork struct{ challenge *ProofOfWorkChallenge }

func (f fixedProofOfWork) Provide(string, Header) *ProofOfWorkChallenge { return f.challenge }

func TestProofOfWorkChallenge(t *testing.T) {
	provider := fixedProofOfWork{challenge: &ProofOfWorkChallenge{
		ID:      1,
		Payload: []byte{0xaa, 0xbb},
		Verify:  func(result int64) bool { return result == 4242 },
	}}
	srv := &Server{
		ProofOfWork: provider,
		Handler: Handlers{Login: func(resp *Responder, block *Block) {
			resp.Fail(Failure{Code: CodeInvalidCredentials})
		}},
	}
	addr := startServer(t, srv)

	// Wrong answer: LOGIN_FAIL_1.
	conn, sessionID := dialInit(t, addr)
	sendLogin(t, conn, false, blockOptions{sessionID: sessionID}.build(t))
	var challenge [6]byte
	if _, err := io.ReadFull(conn, challenge[:]); err != nil {
		t.Fatalf("challenge frame: %v", err)
	}
	if want := []byte{CodeProofOfWork, 0, 3, 1, 0xaa, 0xbb}; !bytes.Equal(challenge[:], want) {
		t.Fatalf("challenge = %v, want %v", challenge, want)
	}
	reply := []byte{opProofOfWorkReply, 0, 8}
	reply = binary.BigEndian.AppendUint64(reply, 1111)
	conn.Write(reply)
	if code := readByte(t, conn); code != CodeLoginFail1 {
		t.Fatalf("wrong PoW response = %d, want %d", code, CodeLoginFail1)
	}
	expectClosed(t, conn)

	// Right answer: login proceeds to the handler.
	conn, sessionID = dialInit(t, addr)
	sendLogin(t, conn, false, blockOptions{sessionID: sessionID}.build(t))
	if _, err := io.ReadFull(conn, challenge[:]); err != nil {
		t.Fatalf("challenge frame: %v", err)
	}
	reply = []byte{opProofOfWorkReply, 0, 8}
	reply = binary.BigEndian.AppendUint64(reply, 4242)
	conn.Write(reply)
	if code := readByte(t, conn); code != CodeInvalidCredentials {
		t.Fatalf("right PoW response = %d, want handler's %d", code, CodeInvalidCredentials)
	}
}

func TestInitRefusalAndUnknownOpcodes(t *testing.T) {
	srv := &Server{AcceptInit: func(string) bool { return false }}
	addr := startServer(t, srv)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	conn.Write([]byte{opInitGameConnection})
	if code := readByte(t, conn); code != CodeTooManyAttempts {
		t.Fatalf("init refusal = %d, want %d", code, CodeTooManyAttempts)
	}
	expectClosed(t, conn)

	// JS5 and unknown first bytes close silently.
	addr = startServer(t, &Server{})
	for _, opcode := range []byte{opInitJS5Connection, 21, 27, opGameLogin} {
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		conn.Write([]byte{opcode})
		expectClosed(t, conn)
		conn.Close()
	}

	// A proof-of-work reply nobody asked for closes silently.
	conn, _ = dialInit(t, addr)
	conn.Write([]byte{opProofOfWorkReply, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0})
	expectClosed(t, conn)
}

func TestServeConnWithPrefix(t *testing.T) {
	_, pair := keys(t)
	srv := &Server{
		RSAKey:    pair,
		SessionID: func(string) int64 { return 77 },
		Handler: Handlers{Login: func(resp *Responder, block *Block) {
			resp.Fail(Failure{Code: CodeBanned})
		}},
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		// Demultiplex like the gateway wiring will: peek one byte.
		var first [1]byte
		if _, err := io.ReadFull(conn, first[:]); err != nil {
			conn.Close()
			return
		}
		srv.ServeConnWithPrefix(conn, first[:])
	}()
	conn, err := net.DialTimeout("tcp", listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	conn.Write([]byte{opInitGameConnection})
	var reply [9]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		t.Fatal(err)
	}
	sendLogin(t, conn, false, blockOptions{sessionID: 77}.build(t))
	if code := readByte(t, conn); code != CodeBanned {
		t.Fatalf("response = %d, want %d", code, CodeBanned)
	}
}

func TestAuthenticatorCodeOk(t *testing.T) {
	code := int32(0x01020304)
	sessions := make(chan *Session, 1)
	srv := &Server{Handler: Handlers{Login: func(resp *Responder, block *Block) {
		session, err := resp.Succeed(Ok{AuthenticatorCode: &code, Index: 1})
		sessions <- session
		if err != nil {
			t.Errorf("Succeed: %v", err)
		}
		// A second answer must fail.
		if err := resp.Fail(Failure{Code: CodeBanned}); err == nil {
			t.Error("second answer accepted")
		}
	}}}
	addr := startServer(t, srv)
	conn, sessionID := dialInit(t, addr)
	opts := blockOptions{sessionID: sessionID}
	opts.defaults()
	sendLogin(t, conn, false, opts.build(t))
	var frame [36]byte
	if _, err := io.ReadFull(conn, frame[:]); err != nil {
		t.Fatal(err)
	}
	if frame[2] != 1 {
		t.Fatalf("authenticator flag = %d, want 1", frame[2])
	}
	// Unmask with the client's decoder cipher (+50 seed): four
	// words consumed, then the game opcode stream continues.
	plus50, _ := gwcrypto.NewIsaacPair(opts.seed)
	var unmasked int32
	for i := range 4 {
		unmasked = unmasked<<8 | int32(frame[3+i]^byte(plus50.NextInt()))
	}
	if unmasked != code {
		t.Fatalf("authenticator code = %#x, want %#x", unmasked, code)
	}
	session := <-sessions
	if session == nil {
		t.Fatal("no session")
	}
	wire := session.EncodeOpcode(108)
	if decoded := wire - byte(plus50.NextInt()); decoded != 108 {
		t.Fatalf("opcode after authenticator = %d, want 108", decoded)
	}
}

func TestMapTSPSCode(t *testing.T) {
	cases := []struct {
		code int32
		text string
		want Failure
	}{
		{3, "", Failure{Code: CodeInvalidCredentials}},
		{4, "", Failure{Code: CodeBanned}},
		{5, "", Failure{Code: CodeDuplicate}},
		{6, "", Failure{Code: CodeClientOutOfDate}},
		{2, "", Failure{Code: CodeServerFull}},
		{27, "", Failure{Code: CodeIPBlocked}},
		{8, "", Failure{Code: CodeLoginServerOffline}},
		{99, "nope", Disallowed("nope")},
		{99, "", Failure{Code: CodeUnknownReply}},
	}
	for _, tc := range cases {
		if got := MapTSPSCode(tc.code, tc.text); got != tc.want {
			t.Errorf("MapTSPSCode(%d, %q) = %+v, want %+v", tc.code, tc.text, got, tc.want)
		}
	}
}

func TestEncodeFailure(t *testing.T) {
	frame, err := encodeFailure(Disallowed("go away"))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{CodeDisallowedByScript, 0, 10}
	want = append(want, "go away"...)
	want = append(want, 0, 0, 0)
	if !bytes.Equal(frame, want) {
		t.Errorf("disallowed frame = %v, want %v", frame, want)
	}
	for _, code := range []byte{CodeOK, CodeSuccessful, CodeReconnectOK, CodeProofOfWork, 1, 200} {
		if _, err := encodeFailure(Failure{Code: code}); err == nil {
			t.Errorf("encodeFailure(%d) accepted", code)
		}
	}
}

func TestAuthenticateAdapter(t *testing.T) {
	handler := Authenticate(context.Background(), func(ctx context.Context, block *Block) (Ok, *Failure) {
		if block.Auth.Password != "hunter2" {
			failure := Failure{Code: CodeInvalidCredentials}
			return Ok{}, &failure
		}
		return Ok{Index: 3}, nil
	})
	addr := startServer(t, &Server{Handler: handler})
	conn, sessionID := dialInit(t, addr)
	sendLogin(t, conn, false, blockOptions{sessionID: sessionID}.build(t))
	if code := readByte(t, conn); code != CodeOK {
		t.Fatalf("response = %d, want %d", code, CodeOK)
	}
}
