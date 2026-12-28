package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"osrs-go-server/internal/gateway/prot"
	"osrs-go-server/internal/protocol"
)

// Upstream (client-to-server) packet reader for the Go gateway,
// Phase 159 G5 slice A. The Kotlin gateway lets rsprot frame and
// decode the official client's game packets; here the framing is
// the prot.GameClientProt table (opcode + fixed/var-byte/var-short
// payload size) and the per-packet field layouts live with the
// translators (up_clicks.go here, up_chat.go and up_interface.go in
// the sibling slices). Only the opcode byte is ISAAC-masked; the
// length prefix and payload are plain, mirroring Channel.Queue on
// the write side.
//
// A packet whose unmasked opcode has no GameClientProt row cannot
// be framed at all (its length is unknowable), so the stream is
// desynchronised: the opcode is counted in Dropped and ReadOne
// returns an error wrapping ErrUpUnknownOpcode. That is the
// fail-closed analogue of rsprot refusing an undecodable packet;
// the session ends rather than guessing a length. Packets that
// frame fine but have no translator are the handler's business:
// translators count and drop them (see UpClicks.Dropped), never
// forwarding an opcode TSPS does not know, because TSPS closes a
// session on an unknown client opcode.

// ErrUpUnknownOpcode wraps the error ReadOne returns for an
// unmasked opcode with no prot.GameClientProt row.
var ErrUpUnknownOpcode = errors.New("session: unknown client opcode")

// UpOpcodeDecoder unmasks one client-to-server opcode byte.
// login.Session satisfies it (its DecodeOpcode subtracts the low
// byte of the next decoder ISAAC word). A nil decoder reads
// opcodes unmasked, which is only useful in tests.
type UpOpcodeDecoder interface {
	DecodeOpcode(wire byte) byte
}

// UpHandler consumes one framed client packet: its
// prot.GameClientProt name (for example "MOVE_GAMECLICK") and its
// payload, excluding the opcode and any length prefix. The payload
// slice is freshly allocated per packet and owned by the handler.
// Returning an error ends the read loop: the packet was malformed
// or the session behind it failed.
type UpHandler func(name string, payload []byte) error

// UpReader frames client game packets off a stream and dispatches
// them to a handler. ReadOne/Run are called from one goroutine;
// Dropped and Read are safe to call from another.
type UpReader struct {
	r       io.Reader
	decoder UpOpcodeDecoder
	handler UpHandler

	mu      sync.Mutex
	dropped map[int]int // unknown unmasked opcodes, by opcode
	read    int         // packets dispatched to the handler
}

// NewUpReader builds a reader over r. A nil handler drops every
// framed packet (counted nowhere; staging only, as with a nil
// PacketHandler in Config).
func NewUpReader(r io.Reader, decoder UpOpcodeDecoder, handler UpHandler) *UpReader {
	return &UpReader{r: r, decoder: decoder, handler: handler, dropped: make(map[int]int)}
}

// Dropped returns a copy of the unknown-opcode counts, keyed by
// unmasked opcode. Each such opcode also ended the stream with an
// ErrUpUnknownOpcode error, so in practice there is at most one.
func (u *UpReader) Dropped() map[int]int {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make(map[int]int, len(u.dropped))
	for opcode, n := range u.dropped {
		out[opcode] = n
	}
	return out
}

// Read returns how many packets have been dispatched to the
// handler (including ones the handler then dropped or rejected).
func (u *UpReader) Read() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.read
}

// ReadOne reads, unmasks, frames and dispatches a single packet.
// It returns io.EOF when the stream ends cleanly between packets,
// io.ErrUnexpectedEOF (wrapped) when it ends mid-packet, an
// ErrUpUnknownOpcode error for an opcode with no prot row, and
// whatever the handler returns for a dispatched packet.
func (u *UpReader) ReadOne() error {
	var head [1]byte
	if _, err := io.ReadFull(u.r, head[:]); err != nil {
		// ReadFull returns io.EOF only when no bytes were read:
		// a clean end between packets.
		return err
	}
	opcode := head[0]
	if u.decoder != nil {
		opcode = u.decoder.DecodeOpcode(opcode)
	}
	row, ok := prot.GameClientProt.ByOpcode(int(opcode))
	if !ok {
		u.mu.Lock()
		u.dropped[int(opcode)]++
		u.mu.Unlock()
		return fmt.Errorf("%w %d", ErrUpUnknownOpcode, opcode)
	}
	length := row.Size
	switch row.Size {
	case prot.VarByte:
		var b [1]byte
		if _, err := io.ReadFull(u.r, b[:]); err != nil {
			return upReaderTruncated(row.Name, err)
		}
		length = int(b[0])
	case prot.VarShort:
		var b [2]byte
		if _, err := io.ReadFull(u.r, b[:]); err != nil {
			return upReaderTruncated(row.Name, err)
		}
		length = int(b[0])<<8 | int(b[1])
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(u.r, payload); err != nil {
		return upReaderTruncated(row.Name, err)
	}
	u.mu.Lock()
	u.read++
	u.mu.Unlock()
	if u.handler == nil {
		return nil
	}
	return u.handler(row.Name, payload)
}

func upReaderTruncated(name string, err error) error {
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("session: truncated %s packet: %w", name, err)
}

// Run dispatches packets until the stream ends or a packet fails.
// A clean end of stream (io.EOF between packets) returns nil.
// Cancelling ctx stops the loop between packets and returns
// ctx.Err(); it cannot interrupt a ReadOne already blocked on the
// stream, so the coordinator closes the connection to unblock it,
// as with the bridge reader.
func (u *UpReader) Run(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := u.ReadOne()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// frameTsps frames one TSPS client packet for the bridge: the
// opcode byte, a one-byte (-1) or two-byte big-endian (-2) length
// prefix when the protocol tables call for one, then the payload.
// Lengths come from protocol.ClientPacketLength, which covers
// both the native OSRS-style opcodes and the high-level 180+
// client opcodes the Kotlin TspsWriter.fixed/varByte/varShort
// calls chose between by hand. An unknown opcode, a fixed-length
// payload of the wrong size, or a variable payload over its
// prefix limit is an error: TSPS closes the session on a packet
// it cannot frame, so a translator bug must fail here instead.
//
// Shared by the G5 up translators (slices A-C); the down_trade.go
// SendTsps seam is the func(packet []byte) these packets are
// handed to, which the coordinator adapts onto
// bridge.Session.Send.
func frameTsps(opcode byte, payload []byte) ([]byte, error) {
	length, ok := protocol.ClientPacketLength(opcode)
	if !ok {
		return nil, fmt.Errorf("session: unknown TSPS client opcode %d", opcode)
	}
	switch length {
	case -1:
		if len(payload) > 0xff {
			return nil, fmt.Errorf("session: TSPS client packet %d payload %d bytes exceeds var-byte limit 255", opcode, len(payload))
		}
		out := make([]byte, 0, 2+len(payload))
		out = append(out, opcode, byte(len(payload)))
		return append(out, payload...), nil
	case -2:
		if len(payload) > 0xffff {
			return nil, fmt.Errorf("session: TSPS client packet %d payload %d bytes exceeds var-short limit 65535", opcode, len(payload))
		}
		out := make([]byte, 0, 3+len(payload))
		out = append(out, opcode, byte(len(payload)>>8), byte(len(payload)))
		return append(out, payload...), nil
	default:
		if len(payload) != length {
			return nil, fmt.Errorf("session: TSPS client packet %d payload %d bytes, want fixed size %d", opcode, len(payload), length)
		}
		out := make([]byte, 0, 1+len(payload))
		out = append(out, opcode)
		return append(out, payload...), nil
	}
}
