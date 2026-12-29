package session

import (
	"bytes"
	"testing"

	"osrs-go-server/internal/gateway/prot"
	"osrs-go-server/internal/protocol"
)

// Test-side OSRS decoders: they read PLAYER_INFO / NPC_INFO the way
// the rev-242 client does, from the wire facts down_sync.go was
// built on, so the tests check the bytes rather than the encoder's
// own state.

type parsedExt struct {
	mask           int
	appearanceName string
	say            string
	sequenceID     int
	hitTypes       []int
	hitDamage      []int
	chatColour     int
	chatPattern    []byte
	faceKind       int
	faceIndex      int
	transformTo    int
	nameChange     string
}

func readSmart(t *testing.T, r *byteReader) int {
	t.Helper()
	v, err := r.smart()
	if err != nil {
		t.Fatalf("smart at %d/%d: %v", r.offset, len(r.data), err)
	}
	return v
}

func readSmartNull1or2(t *testing.T, r *byteReader) int {
	t.Helper()
	if r.peek() < 128 {
		v, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		return v - 1
	}
	v, err := r.u16()
	if err != nil {
		t.Fatal(err)
	}
	return v - 32768 - 1
}

func readSmartNull2or4(t *testing.T, r *byteReader) int {
	t.Helper()
	v, err := r.u16()
	if err != nil {
		t.Fatal(err)
	}
	if v == 32767 {
		return -1
	}
	if v < 32767 {
		return v
	}
	lo, err := r.u16()
	if err != nil {
		t.Fatal(err)
	}
	return ((v - 128) << 16) | lo
}

func mustBytes(t *testing.T, r *byteReader, n int) []byte {
	t.Helper()
	b, err := r.bytes(n)
	if err != nil {
		t.Fatalf("bytes(%d) at %d/%d: %v", n, r.offset, len(r.data), err)
	}
	return b
}

func mustStr(t *testing.T, r *byteReader) string {
	t.Helper()
	s, err := r.str()
	if err != nil {
		t.Fatalf("str: %v", err)
	}
	return s
}

// parsePlayerExt reads one player extended-info block in desktop
// write order.
func parsePlayerExt(t *testing.T, r *byteReader) parsedExt {
	t.Helper()
	out := parsedExt{sequenceID: -999, faceKind: -1, faceIndex: -999}
	mask, err := r.u8()
	if err != nil {
		t.Fatal(err)
	}
	if mask&playerExtShort != 0 {
		b, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mask |= b << 8
	}
	if mask&playerExtMedium != 0 {
		b, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mask |= b << 16
	}
	out.mask = mask &^ (playerExtShort | playerExtMedium)
	if mask&playerExtExactMove != 0 {
		mustBytes(t, r, 10)
	}
	if mask&playerExtTinting != 0 {
		mustBytes(t, r, 8)
	}
	if mask&playerExtMoveSpeed != 0 {
		mustBytes(t, r, 1)
	}
	if mask&playerExtSequence != 0 {
		id, err := r.u16()
		if err != nil {
			t.Fatal(err)
		}
		out.sequenceID = noneAsMinusOne(id)
		mustBytes(t, r, 1)
	}
	if mask&playerExtHitmarks != 0 {
		count, err := r.u8c()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < count; i++ {
			out.hitTypes = append(out.hitTypes, readSmart(t, r))
			out.hitDamage = append(out.hitDamage, readSmart(t, r))
			readSmart(t, r) // delay
			readSmart(t, r) // limit
		}
	}
	if mask&playerExtSpotAnim != 0 {
		count, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mustBytes(t, r, count*8)
	}
	if mask&playerExtHeadbars != 0 {
		count, err := r.u8c()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < count; i++ {
			readSmart(t, r)
			if end := readSmart(t, r); end != 32767 {
				readSmart(t, r)
				mustBytes(t, r, 1)
				if end > 0 {
					// end fill present when duration > 0; the
					// tests use duration > 0 bars only here.
					mustBytes(t, r, 1)
				}
			}
		}
	}
	if mask&playerExtAppearance != 0 {
		lengthByte, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		data := mustBytes(t, r, (-int(int8(lengthByte)))&0xFF)
		out.appearanceName = appearanceName(t, data)
	}
	if mask&playerExtChat != 0 {
		short, err := r.u16()
		if err != nil {
			t.Fatal(err)
		}
		out.chatColour = short >> 8
		mustBytes(t, r, 2) // mod icon, autotyper
		length, err := r.u8c()
		if err != nil {
			t.Fatal(err)
		}
		mustBytes(t, r, length)
		if out.chatColour >= 14 && out.chatColour <= 20 {
			out.chatPattern = mustBytes(t, r, out.chatColour-12)
		}
	}
	if mask&playerExtSay != 0 {
		out.say = mustStr(t, r)
	}
	if mask&playerExtFace != 0 {
		flagByte, err := r.u8s()
		if err != nil {
			t.Fatal(err)
		}
		out.faceKind = (flagByte >> 3) & 7
		switch out.faceKind {
		case 0:
			readSmart(t, r) // entity type
			out.faceIndex = readSmartNull2or4(t, r)
			readSmart(t, r) // fallback angle
		case 1:
			readSmart(t, r)
			readSmart(t, r)
			readSmart(t, r)
		case 2:
			out.faceIndex = readSmart(t, r)
		}
	}
	if mask&playerExtTempMove != 0 {
		mustBytes(t, r, 1)
	}
	return out
}

func appearanceName(t *testing.T, data []byte) string {
	t.Helper()
	r := &byteReader{data: data}
	mustBytes(t, r, 3) // gender, skull, prayer
	if r.peek() == 0xFF && r.peekAt(1) == 0xFF {
		mustBytes(t, r, 4)
	} else {
		for slot := 0; slot < 24; slot++ {
			if r.peek() == 0 {
				mustBytes(t, r, 1)
			} else {
				mustBytes(t, r, 2)
			}
		}
	}
	mustBytes(t, r, 5+14) // colours, animations
	return mustStr(t, r)
}

// playerSim is the client's PLAYER_INFO state across ticks.
type playerSim struct {
	high   map[int]Tile
	region map[int]int
	flags  [MaxPlayers]byte
}

func newPlayerSim(self int, tile Tile) *playerSim {
	return &playerSim{
		high:   map[int]Tile{self: tile},
		region: make(map[int]int),
	}
}

func (s *playerSim) decode(t *testing.T, payload []byte) map[int]parsedExt {
	t.Helper()
	bits := &bitReader{data: payload}
	read := func(n int) int {
		v, err := bits.read(n)
		if err != nil {
			t.Fatalf("player info bits(%d) at %d/%d payload %x: %v", n, bits.offset, len(payload)*8, payload, err)
		}
		return int(v)
	}
	readSkipCount := func() int {
		switch read(2) {
		case 0:
			return 0
		case 1:
			return read(5)
		case 2:
			return read(8)
		default:
			return read(11)
		}
	}
	readLowRes := func(from int) int {
		level := (from >> 28) & 3
		rx, rz := (from>>14)&0xFF, from&0xFF
		switch read(2) {
		case 1:
			level = (level + read(2)) & 3
		case 2:
			packed := read(5)
			level = (level + (packed >> 3)) & 3
			rx = (rx + walkDX[packed&7]) & 0xFF
			rz = (rz + walkDZ[packed&7]) & 0xFF
		case 3:
			packed := read(18)
			level = (level + (packed >> 16)) & 3
			rx = (rx + ((packed >> 8) & 0xFF)) & 0xFF
			rz = (rz + (packed & 0xFF)) & 0xFF
		default:
			t.Fatal("low-res change kind 0")
		}
		return level<<28 | rx<<14 | rz
	}
	var extOrder []int
	skipped := make([]bool, MaxPlayers)
	wasHigh := make(map[int]bool, len(s.high))
	for index := range s.high {
		wasHigh[index] = true
	}
	passes := []struct {
		high     bool
		flagBit0 byte
	}{{true, 0}, {true, 1}, {false, 1}, {false, 0}}
	for _, pass := range passes {
		skip := 0
		for index := 1; index < MaxPlayers; index++ {
			if wasHigh[index] != pass.high || s.flags[index]&1 != pass.flagBit0 {
				continue
			}
			if skip > 0 {
				skip--
				skipped[index] = true
				continue
			}
			if read(1) == 0 {
				skip = readSkipCount()
				skipped[index] = true
				continue
			}
			if pass.high {
				ext := read(1) == 1
				switch read(2) {
				case 0:
					if !ext {
						// Removal.
						region := regionOf(s.high[index])
						if read(1) == 1 {
							region = readLowRes(region)
						}
						delete(s.high, index)
						s.region[index] = region
					}
				case 1:
					dir := read(3)
					tile := s.high[index]
					tile.X += walkDX[dir]
					tile.Z += walkDZ[dir]
					s.high[index] = tile
				case 2:
					code := read(4)
					tile := s.high[index]
					tile.X += runDX[code]
					tile.Z += runDZ[code]
					s.high[index] = tile
				case 3:
					tile := s.high[index]
					if read(1) == 0 {
						packed := read(12)
						tile.Level = (tile.Level + (packed >> 10)) & 3
						tile.X += signed5((packed >> 5) & 0x1F)
						tile.Z += signed5(packed & 0x1F)
					} else {
						packed := read(30)
						tile.Level = (tile.Level + (packed >> 28)) & 3
						tile.X = (tile.X + ((packed >> 14) & 0x3FFF)) & 0x3FFF
						tile.Z = (tile.Z + (packed & 0x3FFF)) & 0x3FFF
					}
					s.high[index] = tile
				}
				if ext {
					extOrder = append(extOrder, index)
				}
			} else {
				// Peek the kind: 0 is an add, else a region move.
				// The bit reader has no peek; rewind by hand.
				saved := bits.offset
				if kind := read(2); kind == 0 {
					region := s.region[index]
					if read(1) == 1 {
						region = readLowRes(region)
					}
					localX, localZ := read(13), read(13)
					ext := read(1) == 1
					s.high[index] = Tile{
						X:     ((region>>14)&0xFF)<<13 | localX,
						Z:     (region&0xFF)<<13 | localZ,
						Level: (region >> 28) & 3,
					}
					delete(s.region, index)
					if ext {
						extOrder = append(extOrder, index)
					}
				} else {
					bits.offset = saved
					s.region[index] = readLowRes(s.region[index])
				}
			}
		}
		if skip != 0 {
			t.Fatalf("player info skip left at %d", skip)
		}
		bits.alignToByte()
	}
	for index := 1; index < MaxPlayers; index++ {
		if skipped[index] {
			s.flags[index] = (s.flags[index] | 2) >> 1
		} else {
			s.flags[index] >>= 1
		}
	}
	r := &byteReader{data: payload[bits.byteOffset():]}
	ext := make(map[int]parsedExt)
	for _, index := range extOrder {
		ext[index] = parsePlayerExt(t, r)
	}
	if r.remaining() != 0 {
		t.Fatalf("player info has %d trailing bytes", r.remaining())
	}
	return ext
}

// parseNpcExt reads one NPC extended-info block in desktop write
// order.
func parseNpcExt(t *testing.T, r *byteReader) parsedExt {
	t.Helper()
	out := parsedExt{sequenceID: -999, faceKind: -1, faceIndex: -999, transformTo: -1}
	mask, err := r.u8()
	if err != nil {
		t.Fatal(err)
	}
	if mask&npcExtShort != 0 {
		b, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mask |= b << 8
	}
	if mask&npcExtMedium != 0 {
		b, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mask |= b << 16
	}
	if mask&npcExtInt != 0 {
		b, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		mask |= b << 24
	}
	out.mask = mask &^ (npcExtShort | npcExtMedium | npcExtInt)
	if mask&npcExtHeadIcons != 0 {
		flag, err := r.u8c()
		if err != nil {
			t.Fatal(err)
		}
		for slot := 0; slot < 8; slot++ {
			if flag&(1<<slot) != 0 {
				readSmartNull2or4(t, r)
				readSmartNull1or2(t, r)
			}
		}
	}
	if mask&npcExtSpotAnim != 0 {
		count, err := r.u8s()
		if err != nil {
			t.Fatal(err)
		}
		mustBytes(t, r, count*8)
	}
	if mask&npcExtHitmarks != 0 {
		count, err := r.u8s()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < count; i++ {
			out.hitTypes = append(out.hitTypes, readSmart(t, r))
			out.hitDamage = append(out.hitDamage, readSmart(t, r))
			readSmart(t, r)
			readSmart(t, r)
		}
	}
	if mask&npcExtSequence != 0 {
		id, err := r.u16()
		if err != nil {
			t.Fatal(err)
		}
		out.sequenceID = noneAsMinusOne(id)
		mustBytes(t, r, 1)
	}
	if mask&npcExtTransparency != 0 {
		mustBytes(t, r, 7)
	}
	if mask&npcExtHeadbars != 0 {
		count, err := r.u8()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < count; i++ {
			readSmart(t, r)
			if end := readSmart(t, r); end != 32767 {
				readSmart(t, r)
				mustBytes(t, r, 2)
			}
		}
	}
	if mask&npcExtSay != 0 {
		out.say = mustStr(t, r)
	}
	if mask&npcExtNameChange != 0 {
		out.nameChange = mustStr(t, r)
	}
	if mask&npcExtFace != 0 {
		flagByte, err := r.u8a()
		if err != nil {
			t.Fatal(err)
		}
		out.faceKind = (flagByte >> 3) & 7
		switch out.faceKind {
		case 0:
			readSmart(t, r)
			out.faceIndex = readSmartNull2or4(t, r)
			readSmart(t, r)
		case 1:
			readSmart(t, r)
			readSmart(t, r)
			readSmart(t, r)
		case 2:
			out.faceIndex = readSmart(t, r)
		}
	}
	if mask&npcExtTinting != 0 {
		mustBytes(t, r, 8)
	}
	if mask&npcExtTransformation != 0 {
		v, err := r.u16a()
		if err != nil {
			t.Fatal(err)
		}
		out.transformTo = v
	}
	if mask&npcExtExactMove != 0 {
		mustBytes(t, r, 10)
	}
	if mask&npcExtBaseAnims != 0 {
		overrides := mustBytes(t, r, 4)
		count := 0
		for _, b := range overrides {
			for b != 0 {
				count += int(b & 1)
				b >>= 1
			}
		}
		mustBytes(t, r, count*2)
	}
	if mask&npcExtLevelChange != 0 {
		mustBytes(t, r, 4)
	}
	return out
}

type npcSimEntry struct {
	typeID    int
	tile      Tile
	direction int
}

type npcSim struct {
	order []int
	npcs  map[int]*npcSimEntry
}

func newNpcSim() *npcSim { return &npcSim{npcs: make(map[int]*npcSimEntry)} }

// decode reads one NPC_INFO packet given the observer tile the
// origin packet placed.
func (s *npcSim) decode(t *testing.T, msg Message, self Tile) map[int]parsedExt {
	t.Helper()
	// Always LARGE (rsprot zone-search-radius rule; the Kotlin
	// gateway's radius 7 > 3), even for empty/near adds.
	if msg.Name != "NPC_INFO_LARGE_V6" {
		t.Fatalf("npc packet name %s, want NPC_INFO_LARGE_V6", msg.Name)
	}
	width := 8
	bits := &bitReader{data: msg.Payload}
	read := func(n int) int {
		v, err := bits.read(n)
		if err != nil {
			t.Fatalf("npc info bits(%d): %v", n, err)
		}
		return int(v)
	}
	count := read(8)
	if count != len(s.order) {
		t.Fatalf("npc count %d, client list %d", count, len(s.order))
	}
	var extOrder []int
	var next []int
	step := func(npc *npcSimEntry, gameDir int) {
		for tsps, dir := range gameDirection {
			if dir == gameDir {
				npc.tile.X += walkDX[tsps]
				npc.tile.Z += walkDZ[tsps]
			}
		}
		npc.direction = gameDir
	}
	for _, index := range s.order {
		npc := s.npcs[index]
		if read(1) == 0 {
			next = append(next, index)
			continue
		}
		switch read(2) {
		case 0:
			extOrder = append(extOrder, index)
			next = append(next, index)
		case 1:
			step(npc, read(3))
			if read(1) == 1 {
				extOrder = append(extOrder, index)
			}
			next = append(next, index)
		case 2:
			if read(1) == 1 {
				step(npc, read(3))
				step(npc, read(3))
			} else {
				step(npc, read(3))
			}
			if read(1) == 1 {
				extOrder = append(extOrder, index)
			}
			next = append(next, index)
		case 3:
			delete(s.npcs, index)
		}
	}
	for {
		// rsprot writes the 0xFFFF terminator only when
		// extended-info blocks follow; without ext the packet
		// ends after the last add (padding bits only).
		if len(msg.Payload)*8-bits.offset < 16 {
			break
		}
		index := read(16)
		if index == 0xFFFF {
			break
		}
		dx := signedBits(read(width), width)
		direction := read(3)
		ext := read(1) == 1
		code := read(2)
		typeID := read([]int{12, 14, 17, 24}[code])
		if read(1) != 0 {
			t.Fatal("spawn cycle flag set")
		}
		read(1) // jump
		dz := signedBits(read(width), width)
		s.npcs[index] = &npcSimEntry{
			typeID:    typeID,
			tile:      Tile{X: self.X + dx, Z: self.Z + dz, Level: self.Level},
			direction: direction,
		}
		next = append(next, index)
		if ext {
			extOrder = append(extOrder, index)
		}
	}
	bits.alignToByte()
	s.order = next
	r := &byteReader{data: msg.Payload[bits.byteOffset():]}
	ext := make(map[int]parsedExt)
	for _, index := range extOrder {
		parsed := parseNpcExt(t, r)
		if parsed.transformTo >= 0 {
			s.npcs[index].typeID = parsed.transformTo
		}
		ext[index] = parsed
	}
	if r.remaining() != 0 {
		t.Fatalf("npc info has %d trailing bytes", r.remaining())
	}
	return ext
}

func applyDown(t *testing.T, d *DownSync, framed []byte) {
	t.Helper()
	handled, err := d.ApplyPacket(payloadOf(t, framed))
	if err != nil {
		t.Fatalf("ApplyPacket: %v", err)
	}
	if !handled {
		t.Fatal("packet not handled")
	}
}

func tickDown(t *testing.T, d *DownSync) []Message {
	t.Helper()
	msgs, err := d.EncodeTick()
	if err != nil {
		t.Fatalf("EncodeTick: %v", err)
	}
	// Kotlin endTick order: active-world/worldentity trio, then
	// PLAYER_INFO, NPC origin, NPC_INFO. Assert the trio, return
	// the sync triple the callers decode.
	if len(msgs) != 6 ||
		msgs[0].Name != "SET_ACTIVE_WORLD_V2" ||
		msgs[1].Name != "WORLDENTITY_INFO_V7" ||
		msgs[2].Name != "SET_ACTIVE_WORLD_V2" ||
		msgs[3].Name != "PLAYER_INFO" ||
		msgs[4].Name != "SET_NPC_UPDATE_ORIGIN" {
		t.Fatalf("tick messages = %+v", msgs)
	}
	if !bytes.Equal(msgs[0].Payload, msgs[2].Payload) ||
		len(msgs[0].Payload) != 3 || msgs[0].Payload[0] != 0 || msgs[0].Payload[1] != 0 {
		t.Fatalf("active world payloads = %v / %v", msgs[0].Payload, msgs[2].Payload)
	}
	if !bytes.Equal(msgs[1].Payload, []byte{0}) {
		t.Fatalf("worldentity info payload = %v, want [0]", msgs[1].Payload)
	}
	return msgs[3:]
}

func strPtr(s string) *string { return &s }
func intPtr(v int) *int       { return &v }

func TestDownSyncOpcodesMatchProt(t *testing.T) {
	for name, opcode := range map[string]int{
		"PLAYER_INFO":           108,
		"NPC_INFO_SMALL_V6":     149,
		"NPC_INFO_LARGE_V6":     133,
		"SET_NPC_UPDATE_ORIGIN": 113,
		"SET_ACTIVE_WORLD_V2":   81,
		"WORLDENTITY_INFO_V7":   146,
	} {
		row, ok := prot.GameServerProt.ByName(name)
		if !ok || row.Opcode != opcode {
			t.Errorf("%s = %+v, %v; want opcode %d", name, row, ok, opcode)
		}
	}
}

func TestDownSyncFullTick(t *testing.T) {
	d := NewDownSync(DownSyncOptions{})
	d.SeedHandshake(7, "Tyler", 0, []int{1, 2, 3, 4, 5},
		[]int{0, 10, 18, 26, 33, 36, 42},
		[]int{-1, -1, -1, 4151, -1, -1, -1, -1, -1, -1, -1, -1})
	if msgs, err := d.EncodeTick(); err != nil || msgs != nil {
		t.Fatalf("tick before first frame = %v, %v", msgs, err)
	}

	server := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	otherAppearance := protocol.EncodePlayerAppearance(protocol.PlayerAppearance{
		Gender: 1, Colors: []int{5, 4, 3, 2, 1},
		Kits: []int{1, 11, 19, 27, 34, 37, 43}, Equip: []int{-1, -1, -1, 4587},
	}, "Other", 50, 1000, nil)
	views := []protocol.PlayerView{
		{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7},
		{Tile: protocol.Tile{X: 3205, Y: 3203}, Index: 9, Appearance: otherAppearance, AppearanceDirty: true},
	}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 100, views, server))

	npcServer := protocol.CreateNpcSyncState()
	npcViews := []protocol.NpcView{{
		Tile: protocol.Tile{X: 3203, Y: 3198}, Index: 100, TypeID: 415,
		Rotation: 2, WalkDirection: -1, RunDirection: -1,
	}}
	applyDown(t, d, protocol.EncodeNpcSync(100, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))

	msgs := tickDown(t, d)
	if !bytes.Equal(msgs[1].Payload, []byte{48, 48}) {
		t.Fatalf("origin = %v, want [48 48]", msgs[1].Payload)
	}
	players := newPlayerSim(7, Tile{X: 3200, Z: 3200})
	ext := players.decode(t, msgs[0].Payload)
	if players.high[7] != (Tile{X: 3200, Z: 3200}) || players.high[9] != (Tile{X: 3205, Z: 3203}) {
		t.Fatalf("high = %v", players.high)
	}
	if ext[7].appearanceName != "Tyler" || ext[9].appearanceName != "Other" {
		t.Fatalf("appearance names = %q, %q", ext[7].appearanceName, ext[9].appearanceName)
	}
	npcs := newNpcSim()
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	if npc := npcs.npcs[100]; npc == nil || npc.typeID != 415 ||
		npc.tile != (Tile{X: 3203, Z: 3198}) || npc.direction != 7 {
		t.Fatalf("npc 100 = %+v", npc)
	}

	// Tick 2: self walks east, other walks north with a say and a
	// hit, the NPC walks west with an animation and a hit.
	views[0].X = 3201
	views[1].Y = 3204
	views[1].AppearanceDirty = false
	views[1].ForcedChat = strPtr("hi there")
	views[1].Hits = []protocol.HitsplatView{{Type: 1, Damage: 12, Delay: 0}}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 101, views, server))
	npcViews[0].X = 3202
	npcViews[0].WalkDirection = 3 // TSPS west
	npcViews[0].Animation = &protocol.AnimationView{ID: 422, Delay: 0}
	npcViews[0].Hits = []protocol.HitsplatView{{Type: 2, Damage: 5}}
	applyDown(t, d, protocol.EncodeNpcSync(101, protocol.Tile{X: 3201, Y: 3200}, npcViews, npcServer, nil, nil, false))

	msgs = tickDown(t, d)
	ext = players.decode(t, msgs[0].Payload)
	if players.high[7] != (Tile{X: 3201, Z: 3200}) || players.high[9] != (Tile{X: 3205, Z: 3204}) {
		t.Fatalf("high after walk = %v", players.high)
	}
	if ext[9].say != "hi there" || len(ext[9].hitDamage) != 1 || ext[9].hitDamage[0] != 12 {
		t.Fatalf("other ext = %+v", ext[9])
	}
	npcExt := npcs.decode(t, msgs[2], Tile{X: 3201, Z: 3200})
	if npc := npcs.npcs[100]; npc.tile != (Tile{X: 3202, Z: 3198}) || npc.direction != 3 {
		t.Fatalf("npc after walk = %+v", npc)
	}
	if npcExt[100].sequenceID != 422 || len(npcExt[100].hitDamage) != 1 || npcExt[100].hitDamage[0] != 5 {
		t.Fatalf("npc ext = %+v", npcExt[100])
	}

	// Tick 3: other player and NPC leave view.
	views = views[:1]
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 102, views, server))
	applyDown(t, d, protocol.EncodeNpcSync(102, protocol.Tile{X: 3201, Y: 3200}, nil, npcServer, nil, nil, false))
	msgs = tickDown(t, d)
	players.decode(t, msgs[0].Payload)
	if len(players.high) != 1 {
		t.Fatalf("high after removal = %v", players.high)
	}
	npcs.decode(t, msgs[2], Tile{X: 3201, Z: 3200})
	if len(npcs.npcs) != 0 || len(npcs.order) != 0 {
		t.Fatalf("npcs after removal = %v", npcs.npcs)
	}

	// Tick 4: stationary; skip runs only, state unchanged.
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 103, views, server))
	applyDown(t, d, protocol.EncodeNpcSync(103, protocol.Tile{X: 3201, Y: 3200}, nil, npcServer, nil, nil, false))
	msgs = tickDown(t, d)
	if ext := players.decode(t, msgs[0].Payload); len(ext) != 0 {
		t.Fatalf("stationary ext = %v", ext)
	}
	npcs.decode(t, msgs[2], Tile{X: 3201, Z: 3200})
}

func TestDownSyncTeleportTypeChangeAndChat(t *testing.T) {
	d := NewDownSync(DownSyncOptions{
		Huffman: func(text string) ([]byte, error) { return []byte{1, 2, 3}, nil },
	})
	d.SeedHandshake(7, "Tyler", 0, []int{1, 2, 3, 4, 5}, []int{0, 10, 18, 26, 33, 36, 42}, nil)
	server := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	views := []protocol.PlayerView{
		{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7},
		{Tile: protocol.Tile{X: 3205, Y: 3203}, Index: 9,
			Appearance: protocol.EncodePlayerAppearance(protocol.PlayerAppearance{
				Colors: []int{1, 2, 3, 4, 5}, Kits: []int{0, 10, 18, 26, 33, 36, 42},
			}, "Other", 50, 1000, nil), AppearanceDirty: true},
	}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 100, views, server))
	npcServer := protocol.CreateNpcSyncState()
	npcViews := []protocol.NpcView{{
		Tile: protocol.Tile{X: 3203, Y: 3198}, Index: 100, TypeID: 100,
		WalkDirection: -1, RunDirection: -1,
	}}
	applyDown(t, d, protocol.EncodeNpcSync(100, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))
	msgs := tickDown(t, d)
	players := newPlayerSim(7, Tile{X: 3200, Z: 3200})
	players.decode(t, msgs[0].Payload)
	npcs := newNpcSim()
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})

	// Other teleports away and chats (forced-chat copy suppressed);
	// the NPC changes type in place.
	views[1].X, views[1].Y = 3300, 3300
	views[1].ForcedChat = strPtr("hello")
	d.QueueChat(9, PublicChat{
		Text: "hello", ModIcon: 2, HasStyle: true, Colour: 14, Effect: 1,
		Pattern: []byte{9, 8},
	})
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 101, views, server))
	npcViews[0].TypeID = 200
	applyDown(t, d, protocol.EncodeNpcSync(101, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))
	msgs = tickDown(t, d)
	ext := players.decode(t, msgs[0].Payload)
	if players.high[9] != (Tile{X: 3300, Z: 3300}) {
		t.Fatalf("teleported other = %v", players.high[9])
	}
	if ext[9].chatColour != 14 || !bytes.Equal(ext[9].chatPattern, []byte{9, 8}) || ext[9].say != "" {
		t.Fatalf("chat ext = %+v", ext[9])
	}
	npcExt := npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	if npcExt[100].transformTo != 200 || npcs.npcs[100].typeID != 200 {
		t.Fatalf("transform ext = %+v npc = %+v", npcExt[100], npcs.npcs[100])
	}

	// Without a Huffman codec the chat block drops and the say
	// copy is sent instead.
	d2 := NewDownSync(DownSyncOptions{})
	d2.SeedHandshake(7, "Tyler", 0, nil, nil, nil)
	server2 := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d2, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	applyDown(t, d2, protocol.EncodePlayerSync(7, 3152, 3152, 100, views[:1], server2))
	d2.QueueChat(7, PublicChat{Text: "hello"})
	msgs = tickDown(t, d2)
	players2 := newPlayerSim(7, Tile{X: 3200, Z: 3200})
	ext2 := players2.decode(t, msgs[0].Payload)
	if ext2[7].mask&playerExtChat != 0 || d2.Stats().ChatDroppedNoHuffman != 1 {
		t.Fatalf("chat without huffman: ext = %+v stats = %+v", ext2[7], d2.Stats())
	}
}

func TestDownSyncLargeNpcAndCrossFloor(t *testing.T) {
	d := NewDownSync(DownSyncOptions{})
	d.SeedHandshake(7, "Tyler", 0, nil, nil, nil)
	server := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	views := []protocol.PlayerView{{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7}}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 100, views, server))

	npcServer := protocol.CreateNpcSyncState()
	npcViews := []protocol.NpcView{
		{Tile: protocol.Tile{X: 3240, Y: 3200}, Index: 100, TypeID: 5000, WalkDirection: -1, RunDirection: -1},
		{Tile: protocol.Tile{X: 3202, Y: 3202, Level: 1}, Index: 101, TypeID: 100, WalkDirection: -1, RunDirection: -1},
	}
	applyDown(t, d, protocol.EncodeNpcSync(100, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, true))
	msgs := tickDown(t, d)
	if msgs[2].Name != "NPC_INFO_LARGE_V6" {
		t.Fatalf("npc packet = %s, want large", msgs[2].Name)
	}
	npcs := newNpcSim()
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	if npc := npcs.npcs[100]; npc == nil || npc.typeID != 5000 || npc.tile.X != 3240 {
		t.Fatalf("large npc = %+v", npc)
	}
	if npcs.npcs[101] != nil {
		t.Fatalf("cross-floor npc shown: %+v", npcs.npcs[101])
	}

	// Self teleports to level 1; the cross-floor NPC appears and
	// the level-0 NPC leaves.
	views[0].Level = 1
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 101, views, server))
	applyDown(t, d, protocol.EncodeNpcSync(101, protocol.Tile{X: 3200, Y: 3200, Level: 1}, npcViews, npcServer, nil, nil, true))
	msgs = tickDown(t, d)
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200, Level: 1})
	if npcs.npcs[100] != nil || npcs.npcs[101] == nil {
		t.Fatalf("npcs after plane change = %v", npcs.npcs)
	}
}

func TestDownSyncMalformedKeepsState(t *testing.T) {
	d := NewDownSync(DownSyncOptions{})
	d.SeedHandshake(7, "Tyler", 0, nil, nil, nil)
	server := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	views := []protocol.PlayerView{{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7}}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 100, views, server))
	tickDown(t, d)

	if _, err := d.ApplyPacket(protocol.Packet{Opcode: protocol.ServerPlayerSync, Payload: []byte{1, 2, 3}}); err == nil {
		t.Fatal("short player sync accepted")
	}
	if _, err := d.ApplyPacket(protocol.Packet{Opcode: protocol.ServerNpcInfo, Payload: make([]byte, 11)}); err == nil {
		t.Fatal("empty npc info accepted")
	}
	if handled, err := d.ApplyPacket(protocol.Packet{Opcode: 99}); handled || err != nil {
		t.Fatalf("unrelated packet = %v, %v", handled, err)
	}
	msgs := tickDown(t, d)
	players := newPlayerSim(7, Tile{X: 3200, Z: 3200})
	// The first tick already consumed the appearance; this decode
	// starts from a fresh sim, so just check it parses and self
	// stays put. (Flags differ from the real client here, which
	// only affects skip-run grouping, not the tile outcome.)
	players.decode(t, msgs[0].Payload)
	if players.high[7] != (Tile{X: 3200, Z: 3200}) {
		t.Fatalf("self after malformed = %v", players.high[7])
	}
}

func TestDownSyncNpcStepsAndBlocks(t *testing.T) {
	d := NewDownSync(DownSyncOptions{})
	d.SeedHandshake(7, "Tyler", 0, nil, nil, nil)
	server := protocol.CreatePlayerSyncState(7, protocol.Tile{X: 3200, Y: 3200})
	applyDown(t, d, protocol.EncodeInitialPlayerSync(7, 3200, 3200, 0, 99))
	views := []protocol.PlayerView{{Tile: protocol.Tile{X: 3200, Y: 3200}, Index: 7}}
	applyDown(t, d, protocol.EncodePlayerSync(7, 3152, 3152, 100, views, server))

	npcServer := protocol.CreateNpcSyncState()
	headIcon := 3
	npcViews := []protocol.NpcView{{
		Tile: protocol.Tile{X: 3203, Y: 3198}, Index: 100, TypeID: 415,
		WalkDirection: -1, RunDirection: -1, HeadIcon: &headIcon,
		BaseAnimations: []protocol.BaseAnimationEntry{{Slot: 0, SeqID: 808}, {Slot: 1, SeqID: 819}},
		Transparency:   &protocol.TransparencyView{StartCycles: 0, EndCycles: 30, From: -1, To: 128},
		Tint:           &protocol.TintView{StartCycle: 0, EndCycle: 60, Hue: 10, Saturation: 20, Lightness: 30, Weight: 40},
		ActorUpdateView: protocol.ActorUpdateView{
			Graphics: []protocol.GraphicView{{ID: 1234, Height: 100, Delay: 5, Slot: 1}},
		},
		FaceTile: &protocol.FaceTile{X: 3210, Y: 3210},
	}}
	applyDown(t, d, protocol.EncodeNpcSync(100, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))
	msgs := tickDown(t, d)
	npcs := newNpcSim()
	ext := npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	wantMask := npcExtHeadIcons | npcExtSpotAnim | npcExtTransparency |
		npcExtFace | npcExtTinting | npcExtBaseAnims
	if ext[100].mask != wantMask {
		t.Fatalf("npc ext mask = %#x, want %#x", ext[100].mask, wantMask)
	}
	if ext[100].faceKind != 1 {
		t.Fatalf("face kind = %d, want loc", ext[100].faceKind)
	}

	// Crawl one tile east, then run two tiles north.
	npcViews[0].X = 3204
	npcViews[0].WalkDirection = 4 // TSPS east
	npcViews[0].Crawl = true
	npcViews[0].HeadIcon = nil
	npcViews[0].BaseAnimations = nil
	npcViews[0].Transparency = nil
	npcViews[0].Tint = nil
	npcViews[0].Graphics = nil
	npcViews[0].FaceTile = nil
	applyDown(t, d, protocol.EncodeNpcSync(101, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))
	msgs = tickDown(t, d)
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	if npc := npcs.npcs[100]; npc.tile != (Tile{X: 3204, Z: 3198}) || npc.direction != 4 {
		t.Fatalf("after crawl = %+v", npc)
	}
	npcViews[0].Y = 3200
	npcViews[0].WalkDirection = 6 // TSPS north
	npcViews[0].RunDirection = 6
	npcViews[0].Crawl = false
	applyDown(t, d, protocol.EncodeNpcSync(102, protocol.Tile{X: 3200, Y: 3200}, npcViews, npcServer, nil, nil, false))
	msgs = tickDown(t, d)
	npcs.decode(t, msgs[2], Tile{X: 3200, Z: 3200})
	if npc := npcs.npcs[100]; npc.tile != (Tile{X: 3204, Z: 3200}) || npc.direction != 1 {
		t.Fatalf("after run = %+v", npc)
	}
}

func TestDownSyncPlayerExtBlocks(t *testing.T) {
	d := NewDownSync(DownSyncOptions{})
	face := 100 // NPC index
	block := &SelfUpdate{
		ExactMove:     &ExactMove{StartDX: -2, StartDZ: 0, EndDX: 3, EndDZ: 0, StartCycle: 0, EndCycle: 30, Direction: 1024},
		Tint:          &Tint{StartCycle: 0, EndCycle: 60, Hue: 1, Saturation: 2, Lightness: 3, Weight: 4},
		MovementType:  intPtr(2),
		Animation:     &Animation{ID: 422, Delay: 0},
		Hits:          []Hit{{Type: 1, Damage: 9, Delay: 0}},
		SpotAnims:     []SpotAnim{{Slot: 0, ID: 1234, Height: 100, Delay: 5}},
		Headbars:      []Headbar{{ID: 0, Fill: 200, EndFill: 100, Duration: 30, Delay: 0}},
		FaceEntity:    &face,
		FaceDirection: intPtr(512),
	}
	encoded := d.playerExtendedInfo(block, nil, nil)
	r := &byteReader{data: encoded}
	ext := parsePlayerExt(t, r)
	if r.remaining() != 0 {
		t.Fatalf("%d trailing ext bytes", r.remaining())
	}
	wantMask := playerExtExactMove | playerExtTinting | playerExtMoveSpeed |
		playerExtSequence | playerExtHitmarks | playerExtSpotAnim |
		playerExtHeadbars | playerExtFace | playerExtTempMove
	if ext.mask != wantMask {
		t.Fatalf("mask = %#x, want %#x", ext.mask, wantMask)
	}
	if ext.faceKind != 0 || ext.faceIndex != 100 {
		t.Fatalf("face = kind %d index %d, want entity 100", ext.faceKind, ext.faceIndex)
	}
	if ext.sequenceID != 422 || len(ext.hitDamage) != 1 || ext.hitDamage[0] != 9 {
		t.Fatalf("ext = %+v", ext)
	}
}

func TestDownSyncNpcTypeCustomisation(t *testing.T) {
	// Hand-built TSPS NPC block: type customisation with models,
	// a name and a combat level (mask 0x40000), which the Go
	// server encoder does not write yet.
	name := "Echo boss"
	custom := &npcTypeCustomisation{
		models: []int{100, 200}, name: &name, combatLevel: intPtr(300),
	}
	d := NewDownSync(DownSyncOptions{})
	encoded := d.npcExtendedInfo(&npcBlock{typeCustom: custom}, -1)
	r := &byteReader{data: encoded}
	ext := parseNpcExt(t, r)
	if r.remaining() != 0 {
		t.Fatalf("%d trailing ext bytes", r.remaining())
	}
	if ext.mask != npcExtNameChange|npcExtLevelChange || ext.nameChange != "Echo boss" {
		t.Fatalf("ext = %+v", ext)
	}
	if d.Stats().DroppedBodyCustomisations != 1 {
		t.Fatalf("stats = %+v", d.Stats())
	}
	// Reset form sends an empty name and level -1.
	encoded = d.npcExtendedInfo(&npcBlock{typeCustom: &npcTypeCustomisation{}}, -1)
	r = &byteReader{data: encoded}
	ext = parseNpcExt(t, r)
	if ext.mask != npcExtNameChange|npcExtLevelChange || ext.nameChange != "" {
		t.Fatalf("reset ext = %+v", ext)
	}
}

func TestWriteLowResChange(t *testing.T) {
	for _, tc := range []struct{ from, to Tile }{
		{Tile{X: 3200, Z: 3200, Level: 0}, Tile{X: 3200, Z: 3200, Level: 2}},
		{Tile{X: 3200, Z: 3200, Level: 0}, Tile{X: 11400, Z: 3200, Level: 1}},
		{Tile{X: 3200, Z: 3200, Level: 0}, Tile{X: 3200, Z: 11400, Level: 3}},
		{Tile{X: 11400, Z: 11400, Level: 1}, Tile{X: 3200, Z: 3200, Level: 0}},
	} {
		bits := protocol.NewBitWriter()
		writeLowResChange(bits, regionOf(tc.from), regionOf(tc.to))
		reader := &bitReader{data: bits.Bytes()}
		// Decode with the same rules the client uses.
		from := regionOf(tc.from)
		level, rx, rz := (from>>28)&3, (from>>14)&0xFF, from&0xFF
		kind, err := reader.read(2)
		if err != nil {
			t.Fatal(err)
		}
		switch kind {
		case 1:
			delta, _ := reader.read(2)
			level = (level + int(delta)) & 3
		case 2:
			packed, _ := reader.read(5)
			level = (level + int(packed>>3)) & 3
			rx = (rx + walkDX[packed&7]) & 0xFF
			rz = (rz + walkDZ[packed&7]) & 0xFF
		case 3:
			packed, _ := reader.read(18)
			level = (level + int(packed>>16)) & 3
			rx = (rx + int((packed>>8)&0xFF)) & 0xFF
			rz = (rz + int(packed&0xFF)) & 0xFF
		default:
			t.Fatalf("kind %d", kind)
		}
		if got, want := level<<28|rx<<14|rz, regionOf(tc.to); got != want {
			t.Errorf("region %v -> %v: got %#x want %#x", tc.from, tc.to, got, want)
		}
	}
}
