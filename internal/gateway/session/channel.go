// Package session is the Go gateway's per-player game session: the
// GatewaySession state machine transcribed from the Kotlin gateway
// (gateway/session/GatewaySession.kt), its 600 ms tick loop, and the
// game-channel writer that frames OSRS server packets with an
// ISAAC-masked opcode and the prot tables' size rules.
//
// This slice (Phase 156 G3 slice A) is the transport/state core only.
// The PLAYER_INFO / rebuild encoders and the TSPS packet translators
// plug in through the PacketHandler and SyncEncoder interfaces; the
// wiring that hands a logged-in bridge session and login channel to
// a Session lives with the coordinator, not here.
package session

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"osrs-go-server/internal/gateway/prot"
)

// Message is one OSRS server-to-client game packet, named by its
// prot.GameServerProt row (for example "PLAYER_INFO" or
// "SERVER_TICK_END") with its payload bytes, excluding the opcode
// and any length prefix. The channel resolves the name to the wire
// opcode and framing; a name with no top-level opcode (the zone
// sub-packets, prot.NoOpcode) cannot be queued here.
type Message struct {
	Name    string
	Payload []byte
}

// OpcodeEncoder masks a server-to-client opcode for the wire.
// login.Session satisfies it (its EncodeOpcode adds the low byte of
// the next encoder ISAAC word). A nil encoder queues opcodes
// unmasked, which is only useful in tests.
type OpcodeEncoder interface {
	EncodeOpcode(opcode byte) byte
}

// Channel is the game-channel writer: a buffered, mutex-guarded
// queue of framed server packets over the client connection, the
// analogue of rsprot's Session queue/flush pair in the Kotlin
// gateway. Queue frames a message into the buffer; Flush writes
// the buffer to the connection. Both are safe for concurrent use,
// though the session layer serialises its own sends so packet
// order matches tick order.
type Channel struct {
	conn    net.Conn
	encoder OpcodeEncoder

	// WriteTimeout, when positive, bounds each Flush with a write
	// deadline. The zero value leaves the connection's deadline
	// alone.
	WriteTimeout time.Duration

	mu     sync.Mutex
	buf    bytes.Buffer
	closed bool
}

// NewChannel wraps conn as a game channel. encoder masks opcodes;
// pass the login.Session returned by Responder.Succeed. A nil conn
// is an error at Flush/Close time, not here, so tests can build a
// channel around a fake.
func NewChannel(conn net.Conn, encoder OpcodeEncoder) *Channel {
	return &Channel{conn: conn, encoder: encoder}
}

// validate resolves msg against the GameServerProt table and checks
// its payload length against the row's size rule, without touching
// the encoder: a rejected message must not consume an ISAAC word,
// or every later opcode would desynchronise from the client.
func validate(msg Message) (prot.Prot, error) {
	row, ok := prot.GameServerProt.ByName(msg.Name)
	if !ok {
		return prot.Prot{}, fmt.Errorf("session: unknown server packet %q", msg.Name)
	}
	if row.Opcode == prot.NoOpcode {
		return prot.Prot{}, fmt.Errorf("session: %s is a zone sub-packet with no top-level opcode", msg.Name)
	}
	switch row.Size {
	case prot.VarByte:
		if len(msg.Payload) > 0xff {
			return prot.Prot{}, fmt.Errorf("session: %s payload %d bytes exceeds var-byte limit 255", msg.Name, len(msg.Payload))
		}
	case prot.VarShort:
		if len(msg.Payload) > 0xffff {
			return prot.Prot{}, fmt.Errorf("session: %s payload %d bytes exceeds var-short limit 65535", msg.Name, len(msg.Payload))
		}
	default:
		if len(msg.Payload) != row.Size {
			return prot.Prot{}, fmt.Errorf("session: %s payload %d bytes, want fixed size %d", msg.Name, len(msg.Payload), row.Size)
		}
	}
	return row, nil
}

// Queue frames msg into the write buffer: the ISAAC-masked opcode,
// then a one-byte (var-byte) or two-byte big-endian (var-short)
// payload length when the prot row calls for one, then the payload.
// Nothing reaches the connection until Flush.
//
// Opcodes >= 128 take two masked bytes, as rsprot writes them:
// 128+(opcode>>8), then opcode&0xff, each consuming an ISAAC word.
// Writing NPC_INFO_SMALL_V6 (149) / WORLDENTITY_INFO_V7 (146) as a
// single byte desynchronised the real client at the first tick's
// sync packets: it read the length/payload bytes as further
// opcodes and dropped the connection ~1-2 s after login
// ("Unexpected server response"), through every earlier login fix.
// Verified byte-for-byte against the Kotlin gateway's stream
// (WORLDENTITY_INFO_V7 on the wire: masked 128, masked 146,
// var-short length, payload).
func (c *Channel) Queue(msg Message) error {
	row, err := validate(msg)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	writeOpcode := func(opcode byte) {
		if c.encoder != nil {
			opcode = c.encoder.EncodeOpcode(opcode)
		}
		c.buf.WriteByte(opcode)
	}
	if row.Opcode >= 128 {
		writeOpcode(byte(128 + (row.Opcode >> 8)))
	}
	writeOpcode(byte(row.Opcode))
	switch row.Size {
	case prot.VarByte:
		c.buf.WriteByte(byte(len(msg.Payload)))
	case prot.VarShort:
		c.buf.WriteByte(byte(len(msg.Payload) >> 8))
		c.buf.WriteByte(byte(len(msg.Payload)))
	}
	c.buf.Write(msg.Payload)
	return nil
}

// Buffered reports the framed bytes waiting for Flush.
func (c *Channel) Buffered() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Len()
}

// Flush writes every queued byte to the connection, looping over
// partial writes. On error the unwritten remainder is dropped: a
// partially written packet stream cannot be resynchronised, so the
// session ends instead of retrying.
func (c *Channel) Flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	if c.buf.Len() == 0 {
		return nil
	}
	if c.conn == nil {
		c.buf.Reset()
		return errors.New("session: channel has no connection")
	}
	if c.WriteTimeout > 0 {
		_ = c.conn.SetWriteDeadline(time.Now().Add(c.WriteTimeout))
		defer c.conn.SetWriteDeadline(time.Time{})
	}
	data := c.buf.Bytes()
	for len(data) > 0 {
		n, err := c.conn.Write(data)
		if n > 0 {
			data = data[n:]
		}
		if err != nil {
			c.buf.Reset()
			return fmt.Errorf("session: write game channel: %w", err)
		}
		if n == 0 {
			c.buf.Reset()
			return errors.New("session: write game channel: zero-byte write")
		}
	}
	c.buf.Reset()
	return nil
}

// Close closes the underlying connection. It is idempotent and
// does not flush; Session.Close flushes first, as the Kotlin
// close() does.
func (c *Channel) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
