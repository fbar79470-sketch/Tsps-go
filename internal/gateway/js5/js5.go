// Package js5 serves cache groups to the official client over the JS5
// update protocol, as the Kotlin gateway does through rsprot
// (runelite-gateway: gateway/net/CacheJs5Provider.kt on rsprot's
// Js5GroupProvider/Js5Service).
//
// Wire format, grounded in the gateway's headless test client
// (gateway/headless/HeadlessClient.kt, whose js5() and
// readJs5Response() are the client-side inverse of this server) and in
// tsps-android/js5-probe.py:
//
//   - Handshake: the client sends opcode 15, the client revision as a
//     big-endian int32, and a 4-int seed (21 bytes total; rsprot's
//     InitJs5RemoteConnectionDecoder reads all of it, so the classic
//     5-byte form hangs). The server replies one byte: 0 to accept a
//     matching revision, 6 (client out of date) and closes otherwise.
//     The seed is read and ignored.
//   - Requests are 4-byte messages: opcode, archive u8, group u16
//     big-endian. Opcode 1 is an urgent request (HeadlessClient's
//     JS5_URGENT_REQUEST), opcode 0 a normal/prefetch request. The
//     remaining classic opcodes share the 4-byte shape: 2 and 3 report
//     the client logging in and out, 4 sets a one-byte XOR encryption
//     key for subsequent responses (payload byte 0; rsprot supports
//     this, normally only in abnormal circumstances), 6 is a
//     connection-state notification, and 7 terminates the connection.
//     Opcodes 2, 3 and 6 need no reply and are ignored here.
//   - A group response is archive u8, group u16, then the group's
//     container bytes (compression u8, length int32, an extra
//     uncompressed-length int32 when compressed, then the payload),
//     with a 0xFF separator inserted whenever 512 bytes have been
//     written in the current block, counting the 3-byte header and,
//     in later blocks, the separator itself. So the first separator
//     precedes container byte 509 and later ones fall every 511
//     container bytes. This is exactly what readJs5Response strips.
//     Unlike some classic JS5 servers, the compression byte is not
//     ORed with 0x80 for urgent requests: rsprot's prepareJs5Buffer
//     (called from CacheJs5Provider.prepare) is never told the
//     request's priority, and the headless client reads an urgent
//     master-index response back byte-for-byte, which a 0x80 flag on
//     its uncompressed container would break.
//   - A request for a group the provider does not have gets no
//     response; the connection stays open for later requests. The
//     protocol has no error reply, and rsprot's provider contract
//     (return null for a missing group, as CacheJs5Provider does)
//     implies the request is dropped rather than answered or fatal.
//
// Requests on one connection are served strictly FIFO: each response
// is written in full before the next request is read, so urgent
// requests do not overtake earlier prefetch requests already queued
// on the socket (rsprot instead interleaves 512-byte blocks across
// clients and prioritises urgent queues; that fairness machinery is
// out of scope here).
package js5

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"time"
)

// Revision is the client revision this server accepts by default: the
// rev-242 cache the Go server and the Kotlin gateway run on.
const Revision = 242

// Handshake and request opcodes.
const (
	opInitConnection  = 15 // first byte of a JS5 connection
	opNormalRequest   = 0  // prefetch group request
	opUrgentRequest   = 1  // urgent group request
	opLoggedIn        = 2  // client logged in (no reply)
	opLoggedOut       = 3  // client logged out (no reply)
	opEncryptionKey   = 4  // set XOR key for subsequent responses
	opConnectionState = 6  // connection-state notification (no reply)
	opTerminate       = 7  // client is closing the connection
	statusAccepted    = 0  // handshake reply: revision accepted
	statusOutOfDate   = 6  // handshake reply: revision mismatch
	handshakeSize     = 21 // opcode + revision int32 + 4 seed ints
	requestSize       = 4  // opcode + archive u8 + group u16
	blockSize         = 512
	blockSeparator    = 0xFF
	masterArchive     = 255
)

// Provider supplies the container bytes JS5 sends for one group: the
// stored container with any version trailer already removed (see
// CacheProvider). It mirrors rsprot's Js5GroupProvider, whose provide
// returns null for a group that does not exist; here the boolean is
// false instead. Provide must be safe for concurrent use: connections
// are served in parallel goroutines.
type Provider interface {
	Provide(archive, group int) ([]byte, bool)
}

// ProviderFunc adapts a plain function to Provider.
type ProviderFunc func(archive, group int) ([]byte, bool)

// Provide calls f.
func (f ProviderFunc) Provide(archive, group int) ([]byte, bool) { return f(archive, group) }

// Server is a JS5 server over a Provider. The zero value is usable
// once Provider is set.
type Server struct {
	// Provider supplies group containers. A nil Provider answers
	// every request as missing (no response).
	Provider Provider
	// Revision is the client revision accepted in the handshake.
	// Zero means Revision (242).
	Revision int32
	// IdleTimeout, when positive, bounds how long a connection may
	// go without sending the handshake or a request before it is
	// closed. Zero means no timeout. (rsprot disconnects JS5
	// clients idle for 30 seconds.)
	IdleTimeout time.Duration
	// Logf, when set, receives one line per connection failure other
	// than a clean client disconnect. It must be safe for concurrent
	// use.
	Logf func(format string, args ...any)
}

// NewServer returns a Server serving provider at the default
// revision.
func NewServer(provider Provider) *Server {
	return &Server{Provider: provider, Revision: Revision}
}

func (s *Server) revision() int32 {
	if s.Revision == 0 {
		return Revision
	}
	return s.Revision
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

// Serve accepts JS5 connections on l until Accept fails, serving each
// in its own goroutine. It returns the Accept error; closing l is the
// way to stop it. Connections still being served are not waited for.
func (s *Server) Serve(l net.Listener) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go s.ServeConn(conn)
	}
}

// ServeConn serves one JS5 connection from the handshake onwards and
// closes conn when done. The stream must start with the JS5 handshake
// (opcode 15); a caller demultiplexing JS5 from game logins on one
// port must hand over the connection unread, or replay any peeked
// bytes itself.
func (s *Server) ServeConn(conn net.Conn) {
	defer conn.Close()
	if err := s.serve(conn); err != nil && !isCleanClose(err) {
		s.logf("js5: %s: %v", conn.RemoteAddr(), err)
	}
}

// isCleanClose reports whether err is just the client going away.
func isCleanClose(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed)
}

func (s *Server) serve(conn net.Conn) error {
	var handshake [handshakeSize]byte
	if err := s.readFull(conn, handshake[:]); err != nil {
		return err
	}
	if handshake[0] != opInitConnection {
		// Not a JS5 connection (on the gateway's shared port this
		// would be a game login); there is nothing to reply.
		return nil
	}
	revision := int32(binary.BigEndian.Uint32(handshake[1:5]))
	// handshake[5:21] is the 4-int seed, which gates nothing.
	if revision != s.revision() {
		_, err := conn.Write([]byte{statusOutOfDate})
		return err
	}
	if _, err := conn.Write([]byte{statusAccepted}); err != nil {
		return err
	}

	var key byte // XOR encryption key, set by opcode 4; 0 = plain.
	var request [requestSize]byte
	for {
		if err := s.readFull(conn, request[:]); err != nil {
			return err
		}
		opcode := request[0]
		switch opcode {
		case opNormalRequest, opUrgentRequest:
			archive := int(request[1])
			group := int(binary.BigEndian.Uint16(request[2:4]))
			if s.Provider == nil {
				continue
			}
			container, ok := s.Provider.Provide(archive, group)
			if !ok {
				// No error reply exists in the protocol; drop
				// the request and keep serving the connection.
				continue
			}
			frame := FrameResponse(archive, group, container)
			if key != 0 {
				for i := range frame {
					frame[i] ^= key
				}
			}
			if _, err := conn.Write(frame); err != nil {
				return err
			}
		case opLoggedIn, opLoggedOut, opConnectionState:
			// State notifications; nothing to reply.
		case opEncryptionKey:
			key = request[1]
		case opTerminate:
			return nil
		default:
			// Unknown opcode: the stream can no longer be trusted
			// to be aligned on 4-byte messages.
			return nil
		}
	}
}

// readFull reads exactly len(buf) bytes, applying IdleTimeout as a
// per-message read deadline when set.
func (s *Server) readFull(conn net.Conn, buf []byte) error {
	if s.IdleTimeout > 0 {
		if err := conn.SetReadDeadline(time.Now().Add(s.IdleTimeout)); err != nil {
			return err
		}
	}
	_, err := io.ReadFull(conn, buf)
	return err
}

// FrameResponse builds the wire bytes answering a request for
// archive:group with the given container: archive u8, group u16, then
// the container with a 0xFF separator inserted whenever 512 bytes
// have been written in the current block (see the package comment).
// The container is sent as given; stripping a stored version trailer
// is the provider's job.
func FrameResponse(archive, group int, container []byte) []byte {
	// Header plus container plus at most one separator per 511
	// container bytes after the first block.
	frame := make([]byte, 0, 3+len(container)+len(container)/511+1)
	frame = append(frame, byte(archive), byte(group>>8), byte(group))
	block := 3 // bytes written in the current 512-byte block
	for _, b := range container {
		if block == blockSize {
			frame = append(frame, blockSeparator)
			block = 1 // the separator counts in the new block
		}
		frame = append(frame, b)
		block++
	}
	return frame
}
