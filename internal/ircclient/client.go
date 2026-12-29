// Package ircclient is a headless text client for the osrs-go-server
// native WebSocket protocol, fronted by a minimal embedded IRC server.
// One game account is logged in; IRC users join #osrs, plain channel
// text becomes public chat, and !commands drive movement/interaction.
// Game chat and state changes are broadcast back to the channel.
package ircclient

import (
	"encoding/binary"
	"fmt"
	"strings"
	"sync"

	"github.com/gorilla/websocket"

	"osrs-go-server/internal/protocol"
)

// Event is one line of game output for the IRC channel. From is the
// speaker for public chat, empty for game/system messages.
type Event struct {
	From string
	Text string
}

// Skill is one decoded skills-packet row.
type Skill struct {
	ID, XP, Base, Current int
}

// State is the client's view of the logged-in player.
type State struct {
	LoggedIn   bool
	Display    string
	Index      int
	X, Y       int
	Level      int
	HasPos     bool
	RunEnergy  int
	Inventory  map[int][2]int // slot -> {itemID, quantity}
	InvKnown   bool
	Skills     map[int]Skill
	TotalLevel int
	Combat     int
}

// Client is one headless game connection.
type Client struct {
	ws     *websocket.Conn
	mu     sync.Mutex // guards ws writes and state
	subsMu sync.Mutex
	state  State
	subs   []chan Event
	done   chan struct{}
}

// Events returns a new subscription to game output lines; each
// interface (IRC, SSH) gets its own. Closed when the connection ends.
func (c *Client) Events() <-chan Event {
	ch := make(chan Event, 256)
	c.subsMu.Lock()
	c.subs = append(c.subs, ch)
	c.subsMu.Unlock()
	return ch
}

// Done closes when the game connection ends.
func (c *Client) Done() <-chan struct{} { return c.done }

// Snapshot returns a copy of the current state.
func (c *Client) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state
	s.Inventory = make(map[int][2]int, len(c.state.Inventory))
	for k, v := range c.state.Inventory {
		s.Inventory[k] = v
	}
	s.Skills = make(map[int]Skill, len(c.state.Skills))
	for k, v := range c.state.Skills {
		s.Skills[k] = v
	}
	return s
}

func latin1(s string) []byte { return append([]byte(s), 0) }

// clientPacket frames one client->server packet per the opcode's
// length-table entry (mirror of protocol.DecodeFrame).
func clientPacket(opcode byte, payload []byte) ([]byte, error) {
	n, ok := protocol.ClientPacketLength(opcode)
	if !ok {
		return nil, fmt.Errorf("ircclient: unknown client opcode %d", opcode)
	}
	frame := []byte{opcode}
	switch {
	case n == -1:
		if len(payload) > 255 {
			return nil, fmt.Errorf("ircclient: payload too long for opcode %d", opcode)
		}
		frame = append(frame, byte(len(payload)))
	case n == -2:
		frame = append(frame, byte(len(payload)>>8), byte(len(payload)))
	default:
		if len(payload) != n {
			return nil, fmt.Errorf("ircclient: opcode %d payload %d bytes, want %d", opcode, len(payload), n)
		}
	}
	return append(frame, payload...), nil
}

// decodeServerFrame splits one server->client WebSocket message into
// packets using the server length table.
func decodeServerFrame(frame []byte) ([]protocol.Packet, error) {
	var out []protocol.Packet
	for len(frame) > 0 {
		opcode := frame[0]
		n, ok := protocol.ServerPacketLength(opcode)
		if !ok {
			return out, fmt.Errorf("ircclient: unknown server opcode %d", opcode)
		}
		frame = frame[1:]
		var length int
		switch {
		case n == -1:
			if len(frame) < 1 {
				return out, fmt.Errorf("ircclient: truncated opcode %d", opcode)
			}
			length, frame = int(frame[0]), frame[1:]
		case n == -2:
			if len(frame) < 2 {
				return out, fmt.Errorf("ircclient: truncated opcode %d", opcode)
			}
			length, frame = int(binary.BigEndian.Uint16(frame)), frame[2:]
		default:
			length = n
		}
		if len(frame) < length {
			return out, fmt.Errorf("ircclient: truncated opcode %d payload", opcode)
		}
		payload := make([]byte, length)
		copy(payload, frame[:length])
		frame = frame[length:]
		out = append(out, protocol.Packet{Opcode: opcode, Payload: payload})
	}
	return out, nil
}

// Dial connects to the game server WebSocket (e.g.
// ws://192.168.161.129:43596) and logs in. Any username/password
// creates the account on first login, as with the browser client.
func Dial(url, username, password string) (*Client, error) {
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return nil, err
	}
	c := &Client{ws: ws, done: make(chan struct{})}
	c.state.Inventory = map[int][2]int{}
	c.state.Skills = map[int]Skill{}
	c.state.Index = -1

	login := append(latin1(username), latin1(password)...)
	var rev [4]byte
	binary.BigEndian.PutUint32(rev[:], 242)
	login = append(append(login, rev[:]...), 0)
	if err := c.send(protocol.ClientLogin, login); err != nil {
		ws.Close()
		return nil, err
	}
	handshake := append(latin1(username), 0, 0, 0)
	if err := c.send(protocol.ClientHandshake, handshake); err != nil {
		ws.Close()
		return nil, err
	}
	go c.readLoop()
	return c, nil
}

func (c *Client) send(opcode byte, payload []byte) error {
	frame, err := clientPacket(opcode, payload)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ws.WriteMessage(websocket.BinaryMessage, frame)
}

// Close logs out and closes the connection.
func (c *Client) Close() {
	_ = c.send(protocol.ClientLogout, nil)
	c.ws.Close()
}

// Say sends public chat.
func (c *Client) Say(text string) error {
	return c.send(protocol.ClientChat, append([]byte{0}, latin1(text)...))
}

// WalkTo sends a walk packet to a world tile.
func (c *Client) WalkTo(x, y int) error {
	payload := make([]byte, 5)
	binary.BigEndian.PutUint16(payload[0:2], uint16(x))
	binary.BigEndian.PutUint16(payload[2:4], uint16(y))
	payload[4] = 3
	return c.send(protocol.ClientWalk, payload)
}

// NpcOption clicks option 1-5 on the NPC with the given world index,
// using the native opcode/transforms DecodeNpcOption expects.
func (c *Client) NpcOption(index, option int) error {
	lo, hi := byte(index), byte(index>>8)
	var opcode byte
	var payload []byte
	switch option {
	case 1: // 76: mods, ShortAddLE
		opcode, payload = protocol.NativeOpNpc1Alt, []byte{0, hi, lo + 128}
	case 2: // 12: ShortAddLE, mods
		opcode, payload = protocol.NativeOpNpc2, []byte{hi, lo + 128, 0}
	case 3: // 34: ShortAdd, ByteNeg mods (0)
		opcode, payload = protocol.NativeOpNpc3, []byte{lo + 128, hi, 0}
	case 4: // 70: ByteNeg mods (0), ShortLE
		opcode, payload = protocol.NativeOpNpc4, []byte{0, lo, hi}
	case 5: // 57: ByteAdd mods (128 -> 0), ShortLE
		opcode, payload = protocol.NativeOpNpc1, []byte{128, lo, hi}
	default:
		return fmt.Errorf("ircclient: npc option %d out of range 1-5", option)
	}
	return c.send(opcode, payload)
}

// LocInteract clicks a world object by id and tile. action may be
// empty (server derives the option from the definition).
func (c *Client) LocInteract(id, x, y int, action string) error {
	payload := make([]byte, 0, 16)
	for _, v := range []int{id, x, y} {
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(v))
		payload = append(payload, b[:]...)
	}
	payload = append(payload, 0)
	payload = append(payload, latin1(action)...)
	payload = append(payload, 0)
	return c.send(protocol.ClientLocInteract, payload)
}

func (c *Client) emit(from, text string) {
	text = strings.TrimSpace(stripMarkup(text))
	if text == "" {
		return
	}
	c.subsMu.Lock()
	subs := append([]chan Event(nil), c.subs...)
	c.subsMu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- Event{From: from, Text: text}:
		default: // never block the read loop on a slow interface
		}
	}
}

func stripMarkup(s string) string {
	for {
		i := strings.Index(s, "<col=")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], ">")
		if j < 0 {
			break
		}
		s = s[:i] + s[i+j+1:]
	}
	return strings.ReplaceAll(s, "</col>", "")
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer func() {
		c.subsMu.Lock()
		for _, ch := range c.subs {
			close(ch)
		}
		c.subsMu.Unlock()
	}()
	for {
		_, frame, err := c.ws.ReadMessage()
		if err != nil {
			c.emit("", "game connection closed: "+err.Error())
			return
		}
		packets, err := decodeServerFrame(frame)
		for _, p := range packets {
			c.handle(p)
		}
		if err != nil {
			c.emit("", err.Error())
		}
	}
}

func readString(b []byte) (string, []byte) {
	for i, v := range b {
		if v == 0 {
			return string(b[:i]), b[i+1:]
		}
	}
	return string(b), nil
}

func (c *Client) handle(p protocol.Packet) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch p.Opcode {
	case protocol.ServerLoginResponse:
		if len(p.Payload) < 5 {
			return
		}
		rest := p.Payload[5:]
		msg, rest := readString(rest)
		display, _ := readString(rest)
		c.state.LoggedIn = p.Payload[0] == 1
		c.state.Display = display
		if c.state.LoggedIn {
			c.emitLocked("", "logged in as "+display)
		} else {
			c.emitLocked("", "login failed: "+msg)
		}
	case protocol.ServerHandshake:
		if len(p.Payload) >= 4 {
			c.state.Index = int(binary.BigEndian.Uint32(p.Payload))
		}
	case protocol.ServerChatMessage:
		text, rest := readString(p.Payload)
		if len(rest) < 1 {
			return
		}
		chatType := rest[0]
		from, _ := readString(rest[1:])
		if chatType == protocol.ChatTypeNPCSay && from != "" {
			c.emitLocked("", from+": "+text)
		} else if from != "" && chatType == 2 {
			c.emitLocked(from, text)
		} else {
			c.emitLocked("", text)
		}
	case protocol.ServerPlayerSync:
		c.handlePlayerSync(p.Payload)
	case protocol.ServerMovementPosition:
		if len(p.Payload) != 18 {
			return
		}
		idx := int(binary.BigEndian.Uint16(p.Payload))
		if c.state.Index >= 0 && idx != c.state.Index {
			return
		}
		c.state.X = int(int32(binary.BigEndian.Uint32(p.Payload[6:10]))) / 256
		c.state.Y = int(int32(binary.BigEndian.Uint32(p.Payload[10:14]))) / 256
		c.state.Level = int(p.Payload[16] & 3)
		c.state.HasPos = true
	case protocol.ServerDestination:
		if len(p.Payload) == 4 {
			x := int(binary.BigEndian.Uint16(p.Payload))
			y := int(binary.BigEndian.Uint16(p.Payload[2:]))
			if x != 0 || y != 0 {
				c.emitLocked("", fmt.Sprintf("walking to %d,%d", x, y))
			}
		}
	case protocol.ServerRunEnergy:
		if len(p.Payload) >= 1 {
			c.state.RunEnergy = int(p.Payload[0])
		}
	case protocol.ServerInventorySnapshot:
		c.state.InvKnown = true
		c.state.Inventory = map[int][2]int{}
		rest := p.Payload
		if len(rest) < 2 {
			return
		}
		rest = rest[2:]
		for len(rest) >= 5 {
			slot, item, qty, n := decodeItemSlot(rest)
			if n == 0 {
				break
			}
			if item >= 0 {
				c.state.Inventory[slot] = [2]int{item, qty}
			}
			rest = rest[n:]
		}
	case protocol.ServerInventorySlot:
		slot, item, qty, _ := decodeItemSlot(p.Payload)
		if item < 0 {
			delete(c.state.Inventory, slot)
		} else {
			c.state.Inventory[slot] = [2]int{item, qty}
		}
	case protocol.ServerSkillsSnapshot, protocol.ServerSkillsDelta:
		if len(p.Payload) < 1 {
			return
		}
		count := int(p.Payload[0])
		off := 1
		for i := 0; i < count && off+9 <= len(p.Payload); i++ {
			sk := Skill{
				ID:      int(p.Payload[off]),
				XP:      int(binary.BigEndian.Uint32(p.Payload[off+1:])),
				Base:    int(p.Payload[off+5]),
				Current: int(p.Payload[off+8]),
			}
			c.state.Skills[sk.ID] = sk
			off += 9
		}
		if off+3 <= len(p.Payload) {
			c.state.TotalLevel = int(binary.BigEndian.Uint16(p.Payload[off:]))
			c.state.Combat = int(p.Payload[off+2])
		}
	case protocol.ServerLogoutResponse:
		c.state.LoggedIn = false
		c.emitLocked("", "logged out")
	}
}

// emitLocked is emit for callers already holding c.mu; the channel
// send itself needs no lock.
func (c *Client) emitLocked(from, text string) { c.emit(from, text) }

func decodeItemSlot(b []byte) (slot, item, qty, n int) {
	if len(b) < 5 {
		return 0, -1, 0, 0
	}
	slot = int(binary.BigEndian.Uint16(b))
	item = int(binary.BigEndian.Uint16(b[2:])) - 1
	if b[4] == 255 {
		if len(b) < 9 {
			return slot, item, 0, 0
		}
		return slot, item, int(binary.BigEndian.Uint32(b[5:])), 9
	}
	return slot, item, int(b[4]), 5
}

// handlePlayerSync extracts the local player's position from the
// fine-position trailer (count + 18-byte entries after the sync
// block), falling back to the initial-sync teleport packing.
func (c *Client) handlePlayerSync(payload []byte) {
	if len(payload) < 12 {
		return
	}
	c.state.Index = int(binary.BigEndian.Uint16(payload[4:6]))
	syncLen := int(binary.BigEndian.Uint16(payload[10:12]))
	trailer := 12 + syncLen
	if trailer+2 <= len(payload) {
		count := int(binary.BigEndian.Uint16(payload[trailer:]))
		off := trailer + 2
		for i := 0; i < count && off+18 <= len(payload); i++ {
			entry := payload[off : off+18]
			if int(binary.BigEndian.Uint16(entry)) == c.state.Index {
				c.state.X = int(int32(binary.BigEndian.Uint32(entry[6:10]))) / 256
				c.state.Y = int(int32(binary.BigEndian.Uint32(entry[10:14]))) / 256
				c.state.Level = int(entry[16] & 3)
				c.state.HasPos = true
				return
			}
			off += 18
		}
	}
	// Initial sync: 1 movement bit, 1 update bit, 2 teleport bits,
	// 1 absolute bit, then 30-bit packed plane/x/y.
	if c.state.HasPos || len(payload) < 12+5 {
		return
	}
	bits := uint64(0)
	for i := 0; i < 5; i++ {
		bits = bits<<8 | uint64(payload[12+i])
	}
	if bits>>39&1 == 1 && bits>>36&3 == 3 && bits>>35&1 == 1 {
		packed := uint32(bits >> 5 & (1<<30 - 1))
		c.state.Level = int(packed >> 28 & 3)
		c.state.X = int(packed >> 14 & 0x3fff)
		c.state.Y = int(packed & 0x3fff)
		c.state.HasPos = true
	}
}
