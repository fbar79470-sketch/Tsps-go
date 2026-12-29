// Package session is the Go gateway's per-player game session: the
// GatewaySession state machine transcribed from the Kotlin gateway
// (gateway/session/GatewaySession.kt), its NPC_INFO-driven tick, and
// the game-channel writer that frames OSRS server packets with an
// ISAAC-masked opcode and the prot tables' size rules, in rsprot's
// high/low priority category order.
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

// lowPriorityProt is rsprot's GameServerProtCategory assignment:
// the outgoing messages whose category is LOW_PRIORITY_PROT. rsprot's
// Session keeps one queue per category and writeAndFlush drains the
// high-priority queue completely before the low-priority one, so
// within a tick the client always sees rebuilds, varps, inventories
// and the player/NPC/worldentity info packets before interface
// opens, client scripts, player ops, stats, songs and
// SERVER_TICK_END, whatever order the gateway queued them in.
//
// The Go channel originally framed in queue order. At login that put
// the pre-login interface/script/player-op burst (IF_OPENSUB,
// RUNCLIENTSCRIPT, SET_PLAYER_OP, IF_SETHIDE) ahead of the varp
// burst and the first sync packets, and the gameframe/stats/scripts
// ahead of the second sync — an order the Kotlin gateway's stream
// never has (byte-diffed captures: Kotlin tick 0 is rebuild, objs,
// varps, sync, varp burst, sync, then the interface burst and
// SERVER_TICK_END). The real client dropped the connection ~1.15 s
// after login, as the scene finished loading and it processed the
// burst ("Unexpected server response"), through every earlier login
// fix. Matching rsprot's category order is the remaining structural
// divergence between the two streams.
var lowPriorityProt = map[string]bool{
	"ACCOUNT_FLAGS": true, "AMBIENTSOUND_START": true, "AMBIENTSOUND_STOP": true,
	"ANIM_SPECIFIC": true, "CAM_LOOKAT_CYCLES": true, "CAM_LOOKAT_V3": true,
	"CAM_MODE": true, "CAM_MOVETO_ARC_V3": true, "CAM_MOVETO_CYCLES_V3": true,
	"CAM_MOVETO_V3": true, "CAM_RESET": true, "CAM_ROTATEBY": true,
	"CAM_ROTATETO": true, "CAM_ROTATETO_COORDINATE_V3": true, "CAM_SHAKE": true,
	"CAM_SKYBOX": true, "CAM_SMOOTHRESET": true, "CAM_UNLOCK": true,
	"CLANSETTINGS_FULL": true, "GROUP_FULL": true, "GROUP_VAR": true,
	"GROUP_VAR_INT": true, "GROUP_VAR_LONG": true, "HINT_ARROW": true,
	"HISCORE_REPLY": true, "IF_CLEARINV": true, "IF_CLOSESUB": true,
	"IF_MOVESUB": true, "IF_OPENSUB": true, "IF_OPENTOP": true,
	"IF_RESYNC_V2": true, "IF_SETANGLE": true, "IF_SETANIM": true,
	"IF_SETCOLOUR": true, "IF_SETEVENTS_V2": true, "IF_SETHIDE": true,
	"IF_SETMODEL_V2": true, "IF_SETNPCHEAD": true, "IF_SETNPCHEAD_ACTIVE": true,
	"IF_SETOBJECT": true, "IF_SETPLAYERHEAD": true,
	"IF_SETPLAYERMODEL_BASECOLOUR": true, "IF_SETPLAYERMODEL_BODYTYPE": true,
	"IF_SETPLAYERMODEL_OBJ": true, "IF_SETPLAYERMODEL_SELF": true,
	"IF_SETPOSITION": true, "IF_SETROTATESPEED": true, "IF_SETSCROLLPOS": true,
	"IF_SETTEXT": true, "LOC_ANIM_SPECIFIC": true, "MAP_ANIM_SPECIFIC": true,
	"MESSAGE_FRIENDCHANNEL": true, "MIDI_JINGLE": true, "MIDI_SONG_STOP": true,
	"MIDI_SONG_V2": true, "MIDI_SONG_WITHSECONDARY": true, "MIDI_SWAP": true,
	"MINIMAP_TOGGLE": true, "NPC_ANIM_SPECIFIC": true, "NPC_HEADICON_SPECIFIC": true,
	"NPC_SPOTANIM_SPECIFIC": true, "OCULUS_SYNC": true,
	"PLAYER_SPOTANIM_SPECIFIC": true, "PROJANIM_SPECIFIC_V4": true,
	"RESET_ANIMS": true, "RUNCLIENTSCRIPT": true, "SERVER_TICK_END": true,
	"SET_HEATMAP_ENABLED": true, "SET_PLAYER_OP": true, "SYNTH_SOUND": true,
	"TRIGGER_ONDIALOGABORT": true, "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2": true,
	"UPDATE_FRIENDCHAT_CHANNEL_SINGLEUSER": true, "UPDATE_FRIENDLIST": true,
	"UPDATE_IGNORELIST": true, "UPDATE_REBOOT_TIMER_V2": true,
	"UPDATE_RUNENERGY": true, "UPDATE_RUNWEIGHT": true, "UPDATE_STAT_V2": true,
	"UPDATE_STOCKMARKET_SLOT_V1": true, "UPDATE_STOCKMARKET_SLOT_V2": true,
	"UPDATE_TRADINGPOST_V1": true, "UPDATE_TRADINGPOST_V2": true,
	"UPDATE_UID192": true,
}

// queuedMessage is one validated message waiting for Flush. The
// payload is copied at Queue time: framing (and ISAAC masking) now
// happens at Flush, in category order, so the caller may reuse its
// slice as soon as Queue returns.
type queuedMessage struct {
	row     prot.Prot
	payload []byte
}

// framedLen is the wire length Queue will produce for the message.
func (m queuedMessage) framedLen() int {
	n := 1 + len(m.payload)
	if m.row.Opcode >= 128 {
		n++
	}
	switch m.row.Size {
	case prot.VarByte:
		n++
	case prot.VarShort:
		n += 2
	}
	return n
}

// Channel is the game-channel writer: rsprot Session's pair of
// category queues over the client connection. Queue validates a
// message and appends it to its category queue; Flush frames the
// high-priority queue, then the low-priority queue, masking opcodes
// in wire order, and writes the result. Both are safe for
// concurrent use, though the session layer serialises its own sends
// so packet order matches tick order within each category.
type Channel struct {
	conn    net.Conn
	encoder OpcodeEncoder

	// WriteTimeout, when positive, bounds each Flush with a write
	// deadline. The zero value leaves the connection's deadline
	// alone.
	WriteTimeout time.Duration

	mu     sync.Mutex
	high   []queuedMessage
	low    []queuedMessage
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

// Queue validates msg and appends it to its category queue (see
// lowPriorityProt). Nothing reaches the connection, and no ISAAC
// word is consumed, until Flush frames the queues in category
// order.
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
	queued := queuedMessage{row: row, payload: append([]byte(nil), msg.Payload...)}
	if lowPriorityProt[msg.Name] {
		c.low = append(c.low, queued)
	} else {
		c.high = append(c.high, queued)
	}
	return nil
}

// Buffered reports the framed bytes waiting for Flush.
func (c *Channel) Buffered() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, queue := range [][]queuedMessage{c.high, c.low} {
		for _, msg := range queue {
			n += msg.framedLen()
		}
	}
	return n
}

// frame appends one queued message to buf: the ISAAC-masked opcode,
// then a one-byte (var-byte) or two-byte big-endian (var-short)
// payload length when the prot row calls for one, then the payload.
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
func (c *Channel) frame(buf *bytes.Buffer, msg queuedMessage) {
	writeOpcode := func(opcode byte) {
		if c.encoder != nil {
			opcode = c.encoder.EncodeOpcode(opcode)
		}
		buf.WriteByte(opcode)
	}
	if msg.row.Opcode >= 128 {
		writeOpcode(byte(128 + (msg.row.Opcode >> 8)))
	}
	writeOpcode(byte(msg.row.Opcode))
	switch msg.row.Size {
	case prot.VarByte:
		buf.WriteByte(byte(len(msg.payload)))
	case prot.VarShort:
		buf.WriteByte(byte(len(msg.payload) >> 8))
		buf.WriteByte(byte(len(msg.payload)))
	}
	buf.Write(msg.payload)
}

// Flush frames the high-priority queue, then the low-priority
// queue (rsprot's writeAndFlush category order), masking opcodes in
// wire order, and writes every framed byte to the connection,
// looping over partial writes. On error the unwritten remainder is
// dropped: a partially written packet stream cannot be
// resynchronised, so the session ends instead of retrying.
func (c *Channel) Flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	if len(c.high) == 0 && len(c.low) == 0 {
		return nil
	}
	high, low := c.high, c.low
	c.high, c.low = nil, nil
	if c.conn == nil {
		return errors.New("session: channel has no connection")
	}
	var buf bytes.Buffer
	for _, msg := range high {
		c.frame(&buf, msg)
	}
	for _, msg := range low {
		c.frame(&buf, msg)
	}
	if c.WriteTimeout > 0 {
		_ = c.conn.SetWriteDeadline(time.Now().Add(c.WriteTimeout))
		defer c.conn.SetWriteDeadline(time.Time{})
	}
	data := buf.Bytes()
	for len(data) > 0 {
		n, err := c.conn.Write(data)
		if n > 0 {
			data = data[n:]
		}
		if err != nil {
			return fmt.Errorf("session: write game channel: %w", err)
		}
		if n == 0 {
			return errors.New("session: write game channel: zero-byte write")
		}
	}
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
	c.high, c.low = nil, nil
	c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
