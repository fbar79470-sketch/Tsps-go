package session

import (
	"bytes"
	"testing"

	"osrs-go-server/internal/gateway/bridge"
	"osrs-go-server/internal/gateway/prot"
)

func testSelf() SelfAvatar {
	return SelfAvatar{
		Index: 7,
		Tile:  Tile{X: 3222, Z: 3218, Level: 0},
		Name:  "Tyler",
		Appearance: &bridge.Appearance{
			Gender:    0,
			Colors:    []int{1, 2, 3, 4, 5},
			Kits:      []int{0, 10, 18, 26, 33, 36, 42},
			Equipment: []int{-1, -1, -1, 4151, -1, -1, -1, -1, -1, -1, -1, -1, 2572, 882},
		},
	}
}

func TestSyncOpcodesMatchProt(t *testing.T) {
	for name, opcode := range map[string]int{
		"PLAYER_INFO":       108,
		"REBUILD_NORMAL_V2": 7,
		"REBUILD_REGION_V2": 74,
	} {
		row, ok := prot.GameServerProt.ByName(name)
		if !ok || row.Opcode != opcode || row.Size != prot.VarShort {
			t.Errorf("%s = %+v, %v; want opcode %d var-short", name, row, ok, opcode)
		}
	}
	if _, ok := prot.GameServerProt.ByName("REBUILD_LOGIN"); ok {
		t.Error("REBUILD_LOGIN unexpectedly has a prot row; EncodeRebuildLogin names REBUILD_NORMAL_V2")
	}
}

func TestEncodeRebuildNormalV2(t *testing.T) {
	msg, err := EncodeRebuildNormalV2(403, 402, MainWorldArea)
	if err != nil {
		t.Fatal(err)
	}
	// zoneZ 402 = 0x0192: 01, 0x92+128; area 0: 128, 00;
	// zoneX 403 = 0x0193: 0x93+128, 01.
	want := []byte{0x01, 0x12, 0x80, 0x00, 0x13, 0x01}
	if msg.Name != "REBUILD_NORMAL_V2" || !bytes.Equal(msg.Payload, want) {
		t.Fatalf("got %s %x, want REBUILD_NORMAL_V2 %x", msg.Name, msg.Payload, want)
	}
	if _, err := EncodeRebuildNormalV2(-1, 0, 0); err == nil {
		t.Error("negative zoneX accepted")
	}
	if _, err := EncodeRebuildNormalV2(0, 0, 65536); err == nil {
		t.Error("oversized worldArea accepted")
	}
}

func TestEncodeRebuildLogin(t *testing.T) {
	self := testSelf()
	self.Tile = Tile{X: 3222, Z: 3218, Level: 2}
	msg, err := EncodeRebuildLogin(403, 402, MainWorldArea, self)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Name != "REBUILD_NORMAL_V2" {
		t.Fatalf("name %q, want REBUILD_NORMAL_V2", msg.Name)
	}
	if len(msg.Payload) != 4614 {
		t.Fatalf("payload %d bytes, want 4614 (4608 GPI init + 6 header)", len(msg.Payload))
	}
	header, err := EncodeRebuildNormalV2(403, 402, MainWorldArea)
	if err != nil {
		t.Fatal(err)
	}
	// Regression (live RuneLite disconnect ~0.8 s after login,
	// twice): the GPI init block comes FIRST and the six-byte
	// rebuild header last, as rsprot's RebuildLoginV2 encoder
	// writes it (byte-compared against the Kotlin gateway).
	// Header-first made the client read a scene at zone 0,0 and
	// close the connection.
	if !bytes.Equal(msg.Payload[4608:], header.Payload) {
		t.Fatalf("trailing header %x, want %x", msg.Payload[4608:], header.Payload)
	}
	// Decode the GPI init block: 30-bit local coord, then an 18-bit
	// zero low-res position per other index.
	bits := &testBits{data: msg.Payload[:4608]}
	coord := bits.read(30)
	if level, x, z := int(coord>>28), int(coord>>14)&0x3fff, int(coord)&0x3fff; level != 2 || x != 3222 || z != 3218 {
		t.Fatalf("local coord level %d tile %d,%d, want 2, 3222,3218", level, x, z)
	}
	for index := 1; index < MaxPlayers; index++ {
		if index == self.Index {
			continue
		}
		if pos := bits.read(18); pos != 0 {
			t.Fatalf("index %d low-res position %d, want 0", index, pos)
		}
	}
	if bits.offset != 30+2046*18 {
		t.Fatalf("init block %d bits, want %d", bits.offset, 30+2046*18)
	}
	if _, err := EncodeRebuildLogin(403, 402, MainWorldArea, SelfAvatar{Index: 0}); err == nil {
		t.Error("index 0 accepted")
	}
}

func TestEncodeRebuildRegionV2(t *testing.T) {
	var scene Scene
	scene.Kind = SceneRegion
	scene.ZoneX, scene.ZoneZ = 403, 402
	scene.Reload = true
	scene.HasZones = true
	for level := range scene.Zones {
		for x := range scene.Zones[level] {
			for z := range scene.Zones[level][x] {
				scene.Zones[level][x][z] = -1
			}
		}
	}
	// One present zone: level 1, rotation 2, template zone 400,401.
	zone := int32(1<<24 | 400<<14 | 401<<3 | 2<<1)
	scene.Zones[0][6][6] = zone
	scene.Zones[1][6][6] = zone // same mapsquare: counted once
	msg, err := EncodeRebuildRegionV2(scene)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Name != "REBUILD_REGION_V2" {
		t.Fatalf("name %q, want REBUILD_REGION_V2", msg.Name)
	}
	// zoneZ 402 LE, zoneX 403 BE low+128, reload negated, count 1.
	wantHeader := []byte{0x92, 0x01, 0x01, 0x13, 0xff, 0x00, 0x01}
	if !bytes.Equal(msg.Payload[:7], wantHeader) {
		t.Fatalf("header %x, want %x", msg.Payload[:7], wantHeader)
	}
	bits := &testBits{data: msg.Payload[7:]}
	present := 0
	for level := 0; level < 4; level++ {
		for x := 0; x < 13; x++ {
			for z := 0; z < 13; z++ {
				if bits.read(1) == 0 {
					continue
				}
				present++
				if got := int32(bits.read(26)); got != zone {
					t.Fatalf("zone [%d][%d][%d] = %d, want %d", level, x, z, got, zone)
				}
			}
		}
	}
	if present != 2 {
		t.Fatalf("%d present zones, want 2", present)
	}
	// 676 palette bits + 2*26 reference bits, byte-aligned.
	if want := 7 + (676+52+7)/8; len(msg.Payload) != want {
		t.Fatalf("payload %d bytes, want %d", len(msg.Payload), want)
	}
	scene.Zones[0][0][0] = 1 << 26
	if _, err := EncodeRebuildRegionV2(scene); err == nil {
		t.Error("27-bit zone accepted")
	}
	if _, err := EncodeRebuildRegionV2(Scene{Kind: SceneNormal}); err == nil {
		t.Error("normal scene accepted as region")
	}
}

func TestAppearanceExtendedInfo(t *testing.T) {
	block, err := AppearanceExtendedInfo(testSelf())
	if err != nil {
		t.Fatal(err)
	}
	// Worn slots: kit fallback except slot 3 (obj 4151+2048). Kits by
	// worn slot: 4->torso 18, 6->arms 26, 7->legs 36, 8->head 0,
	// 9->hands 33, 10->feet 42, 11->jaw 10; each +256. Slots 0,1,2,5
	// have neither obj nor kit: zero bytes.
	equipment := []byte{
		0, 0, 0,
		0x18, 0x37, // 4151+2048 = 6199
		0x01, 0x12, // 18+256
		0,
		0x01, 0x1a, // 26+256
		0x01, 0x24, // 36+256
		0x01, 0x00, // 0+256
		0x01, 0x21, // 33+256
		0x01, 0x2a, // 42+256
		0x01, 0x0a, // 10+256
	}
	identKits := []byte{
		0, 0, 0, 0,
		0x01, 0x12, 0, 0x01, 0x1a, 0x01, 0x24,
		0x01, 0x00, 0x01, 0x21, 0x01, 0x2a, 0x01, 0x0a,
	}
	var data []byte
	data = append(data, 0, 0xff, 0xff) // male, no skull, no overhead
	data = append(data, equipment...)
	data = append(data, identKits...)
	data = append(data, 1, 2, 3, 4, 5) // colours
	for i := 0; i < 7; i++ {
		data = append(data, 0xff, 0xff)
	}
	data = append(data, []byte("Tyler")...)
	data = append(data, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff)
	want := append([]byte{0x40, byte(-len(data))}, data...)
	if !bytes.Equal(block, want) {
		t.Fatalf("block %x\nwant  %x", block, want)
	}

	// No handshake appearance: female default is male body type 0,
	// every slot empty, colours zero, name still written.
	bare, err := AppearanceExtendedInfo(SelfAvatar{Index: 1, Name: "A"})
	if err != nil {
		t.Fatal(err)
	}
	if bare[2] != 0 || bare[3] != 0xff {
		t.Fatalf("bare block starts %x, want body type 0 skull -1", bare[:4])
	}
	// Female gender maps to body type 1.
	female := testSelf()
	female.Appearance.Gender = 1
	block, err = AppearanceExtendedInfo(female)
	if err != nil {
		t.Fatal(err)
	}
	if block[2] != 1 {
		t.Fatalf("female body type %d, want 1", block[2])
	}
}

// testBits is a minimal MSB-first bit reader for decoding the
// encoders' output the way the client (and PlayerSync.kt) does.
type testBits struct {
	data   []byte
	offset int
}

func (b *testBits) read(count int) uint32 {
	var value uint32
	for i := 0; i < count; i++ {
		bit := b.data[b.offset/8] >> (7 - b.offset%8) & 1
		value = value<<1 | uint32(bit)
		b.offset++
	}
	return value
}

func (b *testBits) align() { b.offset = (b.offset + 7) / 8 * 8 }

// gpiDecoder mirrors gateway/down/PlayerSync.kt's four-pass decode
// for a self-only stream: it tracks the self tile and which indices
// carry an extended-info block, and fails the test on any skip
// overrun, so an encoder pass/flag mistake desynchronises loudly.
type gpiDecoder struct {
	t      *testing.T
	flags  [MaxPlayers]byte
	active [MaxPlayers]bool
	tile   Tile
	index  int
}

func newGPIDecoder(t *testing.T, self SelfAvatar) *gpiDecoder {
	d := &gpiDecoder{t: t, tile: self.Tile, index: self.Index}
	d.active[self.Index] = true
	return d
}

// decode consumes one PLAYER_INFO payload and returns the extended
// info bytes after the bit stream.
func (d *gpiDecoder) decode(payload []byte) []byte {
	d.t.Helper()
	bits := &testBits{data: payload}
	var updates []int
	pass := func(active bool, flagBit0 byte) {
		skip := 0
		for index := 1; index < MaxPlayers; index++ {
			if d.active[index] != active || d.flags[index]&1 != flagBit0 {
				continue
			}
			if skip > 0 {
				skip--
				d.flags[index] |= 2
				continue
			}
			if bits.read(1) == 0 {
				skip = readTestSkip(bits)
				d.flags[index] |= 2
				continue
			}
			if !active {
				d.t.Fatalf("low-resolution index %d unexpectedly updated", index)
			}
			if bits.read(1) == 1 {
				updates = append(updates, index)
			}
			d.readMovement(bits)
		}
		if skip != 0 {
			d.t.Fatalf("skip count left at %d", skip)
		}
		bits.align()
	}
	pass(true, 0)
	pass(true, 1)
	pass(false, 1)
	pass(false, 0)
	for index := 1; index < MaxPlayers; index++ {
		d.flags[index] >>= 1
	}
	if len(updates) > 1 || (len(updates) == 1 && updates[0] != d.index) {
		d.t.Fatalf("extended info for %v, want at most self %d", updates, d.index)
	}
	return payload[bits.offset/8:]
}

func readTestSkip(bits *testBits) int {
	switch bits.read(2) {
	case 0:
		return 0
	case 1:
		return int(bits.read(5))
	case 2:
		return int(bits.read(8))
	default:
		return int(bits.read(11))
	}
}

func (d *gpiDecoder) readMovement(bits *testBits) {
	switch bits.read(2) {
	case 0:
	case 1:
		dir := walkDirections[bits.read(3)]
		d.tile.X += dir[0]
		d.tile.Z += dir[1]
	case 2:
		dir := runDirections[bits.read(4)]
		d.tile.X += dir[0]
		d.tile.Z += dir[1]
	case 3:
		if bits.read(1) == 0 {
			d.tile.Level = (d.tile.Level + int(bits.read(2))) & 3
			d.tile.X += signed5(int(bits.read(5)))
			d.tile.Z += signed5(int(bits.read(5)))
		} else {
			d.tile.Level = (d.tile.Level + int(bits.read(2))) & 3
			d.tile.X = (d.tile.X + int(bits.read(14))) & 0x3fff
			d.tile.Z = (d.tile.Z + int(bits.read(14))) & 0x3fff
		}
	}
}

func TestSelfSyncPlayerInfo(t *testing.T) {
	self := testSelf()
	sync, err := NewSelfSync(self)
	if err != nil {
		t.Fatal(err)
	}
	decoder := newGPIDecoder(t, self)
	appearance, err := AppearanceExtendedInfo(self)
	if err != nil {
		t.Fatal(err)
	}

	tick := func(wantTile Tile, wantExtended bool) {
		t.Helper()
		msg, err := sync.EncodePlayerInfo(self)
		if err != nil {
			t.Fatal(err)
		}
		if msg.Name != "PLAYER_INFO" {
			t.Fatalf("name %q, want PLAYER_INFO", msg.Name)
		}
		extended := decoder.decode(msg.Payload)
		if decoder.tile != wantTile {
			t.Fatalf("decoded tile %+v, want %+v (payload %x)", decoder.tile, wantTile, msg.Payload)
		}
		if wantExtended && !bytes.Equal(extended, appearance) {
			t.Fatalf("extended info %x, want appearance %x", extended, appearance)
		}
		if !wantExtended && len(extended) != 0 {
			t.Fatalf("extended info %x, want none", extended)
		}
	}

	// First tick: appearance only, no movement.
	tick(self.Tile, true)
	// Stationary ticks: skip runs in the alternating passes.
	tick(self.Tile, false)
	tick(self.Tile, false)
	// Walk north-east, run west, small teleport with a plane change,
	// large teleport back.
	self.Tile.X++
	self.Tile.Z++
	tick(self.Tile, false)
	self.Tile.X -= 2
	tick(self.Tile, false)
	self.Tile = Tile{X: self.Tile.X + 10, Z: self.Tile.Z - 5, Level: 1}
	tick(self.Tile, false)
	self.Tile = Tile{X: 3222, Z: 3218, Level: 0}
	tick(self.Tile, false)
	// Appearance change re-sends the block; standing still after a
	// teleport keeps the decoder in step.
	self.Appearance.Colors = []int{9, 2, 3, 4, 5}
	appearance, err = AppearanceExtendedInfo(self)
	if err != nil {
		t.Fatal(err)
	}
	tick(self.Tile, true)
	tick(self.Tile, false)

	other := self
	other.Index++
	if _, err := sync.EncodePlayerInfo(other); err == nil {
		t.Error("index change accepted")
	}
}

func TestSelfSyncValidation(t *testing.T) {
	for _, self := range []SelfAvatar{
		{Index: 0},
		{Index: MaxPlayers},
		{Index: 1, Tile: Tile{X: -1}},
		{Index: 1, Tile: Tile{Z: 16384}},
		{Index: 1, Tile: Tile{Level: 4}},
	} {
		if _, err := NewSelfSync(self); err == nil {
			t.Errorf("NewSelfSync(%+v) accepted", self)
		}
	}
}
