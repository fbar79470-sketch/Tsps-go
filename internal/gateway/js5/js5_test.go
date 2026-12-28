package js5

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"osrs-go-server/internal/cache"
)

// fakeProvider serves fixed containers keyed by archive<<16|group.
type fakeProvider map[int][]byte

func (f fakeProvider) Provide(archive, group int) ([]byte, bool) {
	container, ok := f[archive<<16|group]
	return container, ok
}

// container builds an uncompressed container of payload, optionally
// followed by a 2-byte version trailer as the disk store keeps it.
func container(payload []byte, trailer bool) []byte {
	out := []byte{0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	out = append(out, payload...)
	if trailer {
		out = append(out, 0x12, 0x34)
	}
	return out
}

// startServer serves provider on a loopback listener and returns its
// address.
func startServer(t *testing.T, provider Provider) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go NewServer(provider).Serve(listener)
	return listener.Addr().String()
}

// dialHandshake connects and sends the JS5 handshake for revision,
// returning the connection and the server's status byte.
func dialHandshake(t *testing.T, addr string, revision int32) (net.Conn, byte) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	handshake := make([]byte, handshakeSize)
	handshake[0] = opInitConnection
	binary.BigEndian.PutUint32(handshake[1:5], uint32(revision))
	// Seed ints stay zero, as in js5-probe.py.
	if _, err := conn.Write(handshake); err != nil {
		t.Fatal(err)
	}
	var status [1]byte
	if _, err := io.ReadFull(conn, status[:]); err != nil {
		t.Fatal(err)
	}
	return conn, status[0]
}

// request sends one 4-byte JS5 message.
func request(t *testing.T, conn net.Conn, opcode byte, archive, group int) {
	t.Helper()
	msg := []byte{opcode, byte(archive), byte(group >> 8), byte(group)}
	if _, err := conn.Write(msg); err != nil {
		t.Fatal(err)
	}
}

// readResponse reads one group response the way the Kotlin gateway's
// HeadlessClient.readJs5Response does, stripping block separators,
// and returns the container bytes.
func readResponse(t *testing.T, conn net.Conn, archive, group int) []byte {
	t.Helper()
	header := make([]byte, 3)
	if _, err := io.ReadFull(conn, header); err != nil {
		t.Fatal(err)
	}
	if int(header[0]) != archive || int(binary.BigEndian.Uint16(header[1:3])) != group {
		t.Fatalf("response for %d:%d, want %d:%d", header[0], binary.BigEndian.Uint16(header[1:3]), archive, group)
	}
	containerHeader := make([]byte, 5)
	if _, err := io.ReadFull(conn, containerHeader); err != nil {
		t.Fatal(err)
	}
	compression := containerHeader[0]
	length := int(binary.BigEndian.Uint32(containerHeader[1:5]))
	total := 5 + length
	if compression != 0 {
		total += 4
	}
	out := append([]byte(nil), containerHeader...)
	blockOffset := 8 // archive, group and the container header already read
	for len(out) < total {
		if blockOffset == blockSize {
			var marker [1]byte
			if _, err := io.ReadFull(conn, marker[:]); err != nil {
				t.Fatal(err)
			}
			if marker[0] != blockSeparator {
				t.Fatalf("byte at block boundary = %#x, want 0xFF separator", marker[0])
			}
			blockOffset = 1
		}
		var b [1]byte
		if _, err := io.ReadFull(conn, b[:]); err != nil {
			t.Fatal(err)
		}
		out = append(out, b[0])
		blockOffset++
	}
	return out
}

func TestHandshakeAcceptAndReject(t *testing.T) {
	addr := startServer(t, fakeProvider{})

	_, status := dialHandshake(t, addr, Revision)
	if status != statusAccepted {
		t.Errorf("rev %d status = %d, want %d", Revision, status, statusAccepted)
	}

	conn, status := dialHandshake(t, addr, Revision+1)
	if status != statusOutOfDate {
		t.Errorf("rev %d status = %d, want %d", Revision+1, status, statusOutOfDate)
	}
	// A rejected handshake closes the connection.
	var b [1]byte
	if _, err := conn.Read(b[:]); !errors.Is(err, io.EOF) {
		t.Errorf("read after reject err = %v, want EOF", err)
	}
}

func TestHandshakeWrongOpcodeCloses(t *testing.T) {
	addr := startServer(t, fakeProvider{})
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	// Opcode 14 is a game login, not JS5: no reply, just a close.
	handshake := make([]byte, handshakeSize)
	handshake[0] = 14
	binary.BigEndian.PutUint32(handshake[1:5], Revision)
	if _, err := conn.Write(handshake); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := conn.Read(b[:]); !errors.Is(err, io.EOF) {
		t.Errorf("read err = %v, want EOF", err)
	}
}

func TestGroupFramingRoundTrip(t *testing.T) {
	// Payload sizes around the block boundaries: the first separator
	// precedes container byte 509, later ones fall every 511 bytes.
	for _, size := range []int{0, 1, 100, 503, 504, 505, 1014, 1015, 1016, 4096} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			payload := make([]byte, size)
			for i := range payload {
				payload[i] = byte(i * 31)
			}
			want := container(payload, false)
			provider := fakeProvider{2<<16 | 10: want}
			addr := startServer(t, provider)
			conn, status := dialHandshake(t, addr, Revision)
			if status != statusAccepted {
				t.Fatalf("status = %d", status)
			}
			request(t, conn, opUrgentRequest, 2, 10)
			if got := readResponse(t, conn, 2, 10); !bytes.Equal(got, want) {
				t.Errorf("container mismatch: got %d bytes, want %d", len(got), len(want))
			}
		})
	}
}

func TestFrameResponseSeparatorPositions(t *testing.T) {
	// A 2000-byte container: separators before container bytes 509
	// and 1020 and 1531, i.e. at wire offsets 512, 1024 and 1536.
	frame := FrameResponse(255, 255, make([]byte, 2000))
	if len(frame) != 3+2000+3 {
		t.Fatalf("frame length = %d, want %d", len(frame), 3+2000+3)
	}
	for _, at := range []int{512, 1024, 1536} {
		if frame[at] != blockSeparator {
			t.Errorf("frame[%d] = %#x, want 0xFF separator", at, frame[at])
		}
	}
	// Exactly filling the first block needs no separator.
	if frame := FrameResponse(1, 2, make([]byte, 509)); len(frame) != 512 {
		t.Errorf("509-byte container frame = %d bytes, want 512", len(frame))
	}
}

func TestPipelinedRequestsFIFOAndUnknownGroup(t *testing.T) {
	first := container([]byte("first"), false)
	second := container([]byte("second"), false)
	provider := fakeProvider{2<<16 | 1: first, 2<<16 | 2: second}
	addr := startServer(t, provider)
	conn, _ := dialHandshake(t, addr, Revision)

	// Pipeline: normal request, an unknown group (dropped, no
	// response), state notifications, then an urgent request. The
	// two responses must arrive in request order.
	request(t, conn, opNormalRequest, 2, 1)
	request(t, conn, opUrgentRequest, 2, 99)
	request(t, conn, opLoggedIn, 0, 0)
	request(t, conn, opConnectionState, 0, 0)
	request(t, conn, opUrgentRequest, 2, 2)
	request(t, conn, opLoggedOut, 0, 0)

	if got := readResponse(t, conn, 2, 1); !bytes.Equal(got, first) {
		t.Errorf("first response = %q, want %q", got, first)
	}
	if got := readResponse(t, conn, 2, 2); !bytes.Equal(got, second) {
		t.Errorf("second response = %q, want %q", got, second)
	}
}

func TestEncryptionKeyXORsResponses(t *testing.T) {
	want := container([]byte("secret"), false)
	provider := fakeProvider{2<<16 | 1: want}
	addr := startServer(t, provider)
	conn, _ := dialHandshake(t, addr, Revision)

	request(t, conn, opEncryptionKey, 0x5A, 0)
	request(t, conn, opUrgentRequest, 2, 1)

	plain := FrameResponse(2, 1, want)
	raw := make([]byte, len(plain))
	if _, err := io.ReadFull(conn, raw); err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		if raw[i] != plain[i]^0x5A {
			t.Fatalf("byte %d = %#x, want %#x", i, raw[i], plain[i]^0x5A)
		}
	}
}

func TestTerminateCloses(t *testing.T) {
	addr := startServer(t, fakeProvider{})
	conn, _ := dialHandshake(t, addr, Revision)
	request(t, conn, opTerminate, 0, 0)
	var b [1]byte
	if _, err := conn.Read(b[:]); !errors.Is(err, io.EOF) {
		t.Errorf("read after terminate err = %v, want EOF", err)
	}
}

// fakeStore is an in-memory cache.RawStore. A missing key errors like
// an out-of-range Store.Read; a nil value reads back empty like an
// in-range but absent index entry.
type fakeStore map[[2]int][]byte

func (f fakeStore) Read(indexID, archiveID int) ([]byte, error) {
	raw, ok := f[[2]int{indexID, archiveID}]
	if !ok {
		return nil, fmt.Errorf("Invalid ptr: indexId: %d, archiveId: %d", indexID, archiveID)
	}
	return raw, nil
}

// indexContainer builds an archive's index container holding an empty
// reference table (protocol 6) at the given revision.
func indexContainer(revision int32) []byte {
	payload := []byte{6, 0, 0, 0, 0, 0, 0, 0} // protocol, revision, flags, count u16
	binary.BigEndian.PutUint32(payload[1:5], uint32(revision))
	return container(payload, false)
}

func TestCacheProviderStripsVersionTrailer(t *testing.T) {
	stored := container([]byte("group data"), true)
	provider := NewCacheProvider(fakeStore{
		{2, 10}:  stored,
		{2, 11}:  nil,                   // in range but absent
		{2, 12}:  []byte{2, 0, 0, 1, 0}, // declared length past the bytes
		{2, 13}:  []byte{0, 0, 0},       // too short to be a container
		{255, 2}: indexContainer(7),     // archive 2's index
	})

	got, ok := provider.Provide(2, 10)
	if !ok || !bytes.Equal(got, stored[:len(stored)-2]) {
		t.Errorf("Provide(2, 10) = %q, %v; want trailer stripped", got, ok)
	}
	for _, group := range []int{11, 12, 13, 14} {
		if _, ok := provider.Provide(2, group); ok {
			t.Errorf("Provide(2, %d) ok, want absent", group)
		}
	}
	if _, ok := provider.Provide(9, 0); ok {
		t.Error("Provide(9, 0) ok, want absent for unknown archive")
	}
	// 255:archive serves the stored index container itself.
	got, ok = provider.Provide(255, 2)
	if !ok || !bytes.Equal(got, indexContainer(7)) {
		t.Errorf("Provide(255, 2) = %q, %v", got, ok)
	}
}

func TestMasterIndex(t *testing.T) {
	index0 := indexContainer(123)
	index2 := indexContainer(7)
	provider := NewCacheProvider(fakeStore{
		{255, 0}: index0,
		{255, 1}: nil, // archive 1 has a slot but no index: zeroed
		{255, 2}: index2,
		// 255:3 onwards error: the meta index has 3 slots.
	})

	master, ok := provider.Provide(255, 255)
	if !ok {
		t.Fatal("master index absent")
	}
	payload, err := cache.DecodeContainer(master, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) != 3*8 {
		t.Fatalf("payload = %d bytes, want 3 archives * 8", len(payload))
	}
	entries := [][2]uint32{}
	for i := 0; i < 3; i++ {
		entries = append(entries, [2]uint32{
			binary.BigEndian.Uint32(payload[i*8:]),
			binary.BigEndian.Uint32(payload[i*8+4:]),
		})
	}
	want := [][2]uint32{
		{cache.CRC32(index0), 123},
		{0, 0},
		{cache.CRC32(index2), 7},
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry %d = %v, want %v", i, entries[i], want[i])
		}
	}
}

func TestMasterIndexNoMetaIndex(t *testing.T) {
	provider := NewCacheProvider(fakeStore{})
	if _, ok := provider.MasterIndex(); ok {
		t.Error("master index ok with an empty store, want absent")
	}
}
