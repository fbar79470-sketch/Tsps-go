package session

import (
	"bytes"
	"fmt"

	"osrs-go-server/internal/gateway/bridge"
	"osrs-go-server/internal/protocol"
)

// Self-only PLAYER_INFO and map-rebuild encoders (Phase 156 G3 slice B):
// the rev-242 wire forms the Kotlin gateway gets from rsprot
// (gateway/session/EntityWorld.kt wiring PlayerInfoProtocol with the
// desktop extended-info writer, gateway/session/EntityMirror.kt
// applying the self avatar, gateway/session/Appearance.kt seeding the
// handshake appearance, gateway/down/MapRebuild.kt and the
// RebuildLoginV2 queued in GatewaySession.enterGame), transcribed as
// wire facts. The bit layouts rsprot keeps in its info-protocol
// internals were recovered from the encoder classes in the local
// rsprot jars the same way internal/gateway/prot recovered the opcode
// tables (field order, bit widths and transforms only, no code
// copied), and cross-checked against the TSPS PLAYER_SYNC decoder in
// gateway/down/PlayerSync.kt, whose four-pass structure, skip counts
// and walk/run direction tables are the same protocol family.
//
// Scope is deliberately self-only, the login-to-game-screen slice:
// the local player is the one high-resolution avatar and every other
// index stays low-resolution and stationary at the zero low-res
// position the GPI init block gives it. Other players, NPCs, world
// entities and every extended-info block besides appearance are
// later slices (G4); see the gaps listed on SelfSync.

// MainWorldArea is OSRS's world-area id for the main world, the value
// MapRebuild.MAIN_WORLD_AREA sends in REBUILD_LOGIN/REBUILD_NORMAL_V2
// (TSPS has no area id to give, and -1 would pack as 65535, an area
// the client cannot find).
const MainWorldArea = 0

// SelfAvatar is the local player as the sync encoders need it: its
// player index (1..2047, as the login response and the GPI init block
// use it), its tile (Tile.Level is the plane), its display name, and
// the short handshake appearance from the bridge (nil when the server
// sent none). Appearance.Kits are identkit-slot order (head, jaw,
// torso, arms, hands, legs, feet) and Appearance.Colors colour-slot
// order (hair, torso, legs, feet, skin), as Appearance.kt maps them;
// Appearance.Equipment is worn-slot order for the first WornSlots
// entries (the ring/ammo tail TSPS appends has no worn slot in the
// OSRS block and is dropped).
type SelfAvatar struct {
	Index int
	Tile
	Name       string
	Appearance *bridge.Appearance
}

func (a SelfAvatar) validate() error {
	if a.Index < 1 || a.Index >= MaxPlayers {
		return fmt.Errorf("session: self index %d out of range 1..%d", a.Index, MaxPlayers-1)
	}
	if a.X < 0 || a.X > 0x3fff || a.Z < 0 || a.Z > 0x3fff {
		return fmt.Errorf("session: self tile %d,%d out of range 0..16383", a.X, a.Z)
	}
	if a.Level < 0 || a.Level > 3 {
		return fmt.Errorf("session: self plane %d out of range 0..3", a.Level)
	}
	return nil
}

// EncodeRebuildNormalV2 builds REBUILD_NORMAL_V2 (opcode 7,
// var-short): a six-byte payload of three transformed shorts —
// zoneZ big-endian with the low byte +128, then worldArea and zoneX
// little-endian with the low byte +128 (rsprot's RebuildNormalV2
// encoder; MapRebuild.Normal passes MainWorldArea). Unlike the TSPS
// REBUILD_NORMAL it carries no keep byte and no XTEA key count/keys:
// the V2 form drops them.
func EncodeRebuildNormalV2(zoneX, zoneZ, worldArea int) (Message, error) {
	payload, err := staticRebuildHeader(zoneX, zoneZ, worldArea)
	if err != nil {
		return Message{}, err
	}
	return Message{Name: "REBUILD_NORMAL_V2", Payload: payload}, nil
}

// EncodeRebuildLogin builds the login rebuild: the same
// REBUILD_NORMAL_V2 packet (there is no REBUILD_LOGIN row in the
// rev-242 server prot table; rsprot's RebuildLoginV2 is a
// StaticRebuildMessageV2 encoded by the REBUILD_NORMAL_V2 encoder)
// with the 4608-byte GPI (global player info) init block PREPENDED
// and the six-byte rebuild header last, 4614 payload bytes in all:
// the client reads the GPI init block first, then the static
// rebuild header. (Header-first was the live disconnect: the
// client took the header+zeros as the GPI block, the trailing
// zeros as a scene at zone 0,0, and closed ~0.8 s after login;
// byte-compared against the Kotlin gateway, whose payload is this
// payload rotated by six bytes.) The init block bit-packs the local
// player's 30-bit coord (plane 2 bits, x 14, z 14) followed by an
// 18-bit low-resolution position (plane 2, region x 8, region z 8,
// region = tile>>13) for every other index 1..2047 in order,
// skipping the local index, which the client knows from the login
// response. Self-only: every other position is zero, as rsprot's
// low-resolution repository holds for unallocated indices; a player
// already visible at login therefore starts low-resolution at region
// 0,0 and is corrected by later PLAYER_INFO once G4 tracks them.
func EncodeRebuildLogin(zoneX, zoneZ, worldArea int, self SelfAvatar) (Message, error) {
	if err := self.validate(); err != nil {
		return Message{}, err
	}
	header, err := staticRebuildHeader(zoneX, zoneZ, worldArea)
	if err != nil {
		return Message{}, err
	}
	bits := protocol.NewBitWriter()
	bits.WriteBits(uint32(self.Level<<28|self.X<<14|self.Z), 30)
	for index := 1; index < MaxPlayers; index++ {
		if index == self.Index {
			continue
		}
		bits.WriteBits(0, 18)
	}
	payload := append(bits.Bytes(), header...)
	return Message{Name: "REBUILD_NORMAL_V2", Payload: payload}, nil
}

// staticRebuildHeader is the shared six-byte REBUILD_NORMAL_V2 /
// REBUILD_LOGIN header described on EncodeRebuildNormalV2.
func staticRebuildHeader(zoneX, zoneZ, worldArea int) ([]byte, error) {
	for _, field := range []struct {
		name  string
		value int
	}{{"zoneX", zoneX}, {"zoneZ", zoneZ}, {"worldArea", worldArea}} {
		if field.value < 0 || field.value > 0xffff {
			return nil, fmt.Errorf("session: rebuild %s %d out of range 0..65535", field.name, field.value)
		}
	}
	return []byte{
		byte(zoneZ >> 8), byte(zoneZ + 128),
		byte(worldArea + 128), byte(worldArea >> 8),
		byte(zoneX + 128), byte(zoneX >> 8),
	}, nil
}

// EncodeRebuildRegionV2 builds REBUILD_REGION_V2 (opcode 74,
// var-short) from a region Scene as the mirror decodes it:
// zoneZ little-endian, zoneX big-endian with the low byte +128, the
// reload flag negated, a big-endian count of the distinct mapsquares
// the palette references, then the 4-level 13x13 palette bit-packed
// in level/x/z order — one bit per zone, plus the zone's 26-bit
// template reference when present (the reference TSPS packs and
// rsprot's ReferenceZone packs identically: rotation bits 1-2, zoneZ
// bits 3-13, zoneX bits 14-23, level bits 24-25). No XTEA keys
// follow the palette in the V2 form, even though the count is still
// written; the rev-242 cache ships zero keys.
func EncodeRebuildRegionV2(scene Scene) (Message, error) {
	if scene.Kind != SceneRegion || !scene.HasZones {
		return Message{}, fmt.Errorf("session: rebuild region needs a region scene with zones, got kind %s hasZones %v", scene.Kind, scene.HasZones)
	}
	if scene.ZoneX < 0 || scene.ZoneX > 0xffff || scene.ZoneZ < 0 || scene.ZoneZ > 0xffff {
		return Message{}, fmt.Errorf("session: rebuild region centre %d,%d out of range 0..65535", scene.ZoneX, scene.ZoneZ)
	}
	reload := 0
	if scene.Reload {
		reload = 1
	}
	payload := []byte{
		byte(scene.ZoneZ), byte(scene.ZoneZ >> 8),
		byte(scene.ZoneX >> 8), byte(scene.ZoneX + 128),
		byte(-reload),
		0, 0, // distinct-mapsquare count, patched below
	}
	bits := protocol.NewBitWriter()
	mapsquares := make(map[int]bool)
	for level := 0; level < 4; level++ {
		for x := 0; x < 13; x++ {
			for z := 0; z < 13; z++ {
				zone := scene.Zones[level][x][z]
				if zone < 0 {
					bits.WriteBits(0, 1)
					continue
				}
				if zone > 0x3ffffff {
					return Message{}, fmt.Errorf("session: rebuild region zone [%d][%d][%d] = %d exceeds 26 bits", level, x, z, zone)
				}
				bits.WriteBits(1, 1)
				bits.WriteBits(uint32(zone), 26)
				zoneX := int(zone>>14) & 0x3ff
				zoneZ := int(zone>>3) & 0x7ff
				mapsquares[(zoneX>>3)<<8|(zoneZ>>3)] = true
			}
		}
	}
	payload[5] = byte(len(mapsquares) >> 8)
	payload[6] = byte(len(mapsquares))
	payload = append(payload, bits.Bytes()...)
	return Message{Name: "REBUILD_REGION_V2", Payload: payload}, nil
}

// appearanceMask is the desktop extended-info mask bit for the
// appearance block. The mask is written low byte first, with bit 2
// (4) flagging a second byte and bit 12 (4096) a third; appearance
// alone fits the first byte.
const appearanceMask = 0x40

// AppearanceExtendedInfo builds the self appearance extended-info
// block: the mask byte, then the appearance proper prefixed with its
// negated length byte. The appearance fields, in order, are body
// type (0 male, 1 female, from the handshake gender as Appearance.kt
// maps it), skull and overhead icons (-1: the handshake form carries
// neither), the twelve worn slots (worn obj +2048, else the slot's
// identkit +256, else a zero byte), the twelve identkit slots again
// (kit +256 or zero), five colours, seven base animations (-1: the
// handshake form carries none, so the client uses its defaults), the
// display name as a NUL-terminated Cp1252 string, combat level and
// skill level (0: not in the handshake form), the hidden flag, a
// zero obj-customisation short, three empty name-extra strings, and
// the pronoun byte (-1).
//
// Two deliberate differences from the Kotlin gateway's first frame,
// both because this slice has no PLAYER_SYNC appearance block to
// overwrite them the same tick as EntityMirror does: worn equipment
// comes from the handshake Equipment list (Appearance.apply ignores
// it), and no cache wearpos2/wearpos3 hiding is applied to it (a
// full helm will not hide the hair kit until G4 wires the cache
// lookup EntityMirror.applyAppearance does). Combat/skill levels,
// animations, skull/prayer icons and pronouns likewise stay at
// their defaults until the sync appearance block is translated.
func AppearanceExtendedInfo(self SelfAvatar) ([]byte, error) {
	if err := self.validate(); err != nil {
		return nil, err
	}
	var data []byte
	bodyType := 0
	if self.Appearance != nil && self.Appearance.Gender != 0 {
		bodyType = 1
	}
	data = append(data, byte(bodyType), 0xff, 0xff)
	kit := func(identKitSlot int) int {
		if self.Appearance == nil || identKitSlot < 0 || identKitSlot >= len(self.Appearance.Kits) {
			return -1
		}
		return self.Appearance.Kits[identKitSlot]
	}
	slot := func(value, offset int) {
		if value < 0 {
			data = append(data, 0)
		} else {
			data = append(data, byte((value+offset)>>8), byte(value+offset))
		}
	}
	for worn := 0; worn < WornSlots; worn++ {
		obj := -1
		if self.Appearance != nil && worn < len(self.Appearance.Equipment) {
			obj = self.Appearance.Equipment[worn]
		}
		if obj >= 0 {
			slot(obj, 2048)
		} else {
			slot(kit(kitSlotByWornSlot[worn]), 256)
		}
	}
	for worn := 0; worn < WornSlots; worn++ {
		slot(kit(kitSlotByWornSlot[worn]), 256)
	}
	for colour := 0; colour < 5; colour++ {
		value := 0
		if self.Appearance != nil && colour < len(self.Appearance.Colors) {
			value = self.Appearance.Colors[colour]
		}
		data = append(data, byte(value))
	}
	for anim := 0; anim < 7; anim++ {
		data = append(data, 0xff, 0xff)
	}
	data = append(data, encodeCp1252(self.Name)...)
	data = append(data, 0)       // name terminator
	data = append(data, 0)       // combat level
	data = append(data, 0, 0)    // skill level
	data = append(data, 0)       // hidden
	data = append(data, 0, 0)    // obj-type customisations: none
	data = append(data, 0, 0, 0) // before/after name, after combat level
	data = append(data, 0xff)    // pronoun: unset
	if len(data) > 0xff {
		return nil, fmt.Errorf("session: appearance block %d bytes exceeds the 255-byte length prefix", len(data))
	}
	block := []byte{appearanceMask, byte(-len(data))}
	return append(block, data...), nil
}

// encodeCp1252 converts text to Cp1252 bytes for the wire (rsprot's
// pjstr), unmappable runes becoming '?'. The name is the only string
// this slice writes; login/block.go has the same conversion for the
// login channel, unexported there.
func encodeCp1252(text string) []byte {
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		raw = append(raw, encodeCp1252Rune(r))
	}
	return raw
}

var cp1252High = [32]rune{
	0x20ac, 0, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021,
	0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017d, 0,
	0, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014,
	0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0, 0x017e, 0x0178,
}

func encodeCp1252Rune(r rune) byte {
	switch {
	case r > 0 && r < 0x80, r >= 0xa0 && r <= 0xff:
		return byte(r)
	default:
		for i, mapped := range cp1252High {
			if mapped != 0 && mapped == r {
				return byte(0x80 + i)
			}
		}
		return '?'
	}
}

// SelfSync is the self-only PLAYER_INFO encoder state for one
// session: the tile the client was last told, the appearance block
// it was last sent, and the per-index stationary flags the four-pass
// bit stream alternates on. Build it with NewSelfSync at the tile
// REBUILD_LOGIN placed the player on, then call EncodePlayerInfo
// once per tick with the current SelfAvatar.
//
// Known gaps, by design of this slice: no other high-resolution
// players (their low-resolution positions never move from zero), no
// extended-info blocks besides appearance (chat, animation, hits,
// face, exact move, spotanims, tint, move speeds all wait for G4),
// and movement is derived from tile deltas alone — a walk/run step
// the server forced, an exact-move glide and a same-tile placement
// (reset-path) cannot be told apart from the tile, so a two-tile
// step always encodes as a run and a glide as its end-tile delta.
type SelfSync struct {
	index          int
	last           Tile
	lastAppearance []byte
	flags          [MaxPlayers]byte
}

// NewSelfSync starts the encoder at self's tile, the position the
// GPI init block in EncodeRebuildLogin gave the client, so the first
// PLAYER_INFO carries no movement, only the appearance block.
func NewSelfSync(self SelfAvatar) (*SelfSync, error) {
	if err := self.validate(); err != nil {
		return nil, err
	}
	return &SelfSync{index: self.Index, last: self.Tile}, nil
}

// walkDirections and runDirections are the movement direction codes
// in wire order, as (dx, dz) pairs: PlayerSync.kt's WALK_DX/DZ and
// RUN_DX/DZ tables, which rsprot's cell-opcode tables agree with.
var walkDirections = [8][2]int{
	{-1, -1}, {0, -1}, {1, -1}, {-1, 0},
	{1, 0}, {-1, 1}, {0, 1}, {1, 1},
}

var runDirections = [16][2]int{
	{-2, -2}, {-1, -2}, {0, -2}, {1, -2}, {2, -2},
	{-2, -1}, {2, -1},
	{-2, 0}, {2, 0},
	{-2, 1}, {2, 1},
	{-2, 2}, {-1, 2}, {0, 2}, {1, 2}, {2, 2},
}

// EncodePlayerInfo builds one PLAYER_INFO message (opcode 108,
// var-short) for the tick's self state. The payload is the four-pass
// bit stream — high-resolution indices whose stationary flag is
// clear, then set, then low-resolution indices whose flag is set,
// then clear, each pass byte-aligned — followed by the extended-info
// blocks of the entries that flagged one (here at most the self
// appearance, when it changed or was never sent). A stationary entry
// is covered by a skip run: a zero bit, a two-bit kind and 0/5/8/11
// bits of additional skipped entries. A moving or updated self entry
// is a one bit, an extended-info bit, then a two-bit movement kind:
// 0 none, 1 walk plus a 3-bit direction, 2 run plus a 4-bit
// direction, 3 teleport plus a large/small bit and either 2+14+14
// bits (plane delta, dx, dz) or 2+5+5 bits of signed deltas, the
// small form when both deltas fit in 15 tiles.
func (s *SelfSync) EncodePlayerInfo(self SelfAvatar) (Message, error) {
	if err := self.validate(); err != nil {
		return Message{}, err
	}
	if self.Index != s.index {
		return Message{}, fmt.Errorf("session: self index changed %d -> %d; rebuild the sync encoder", s.index, self.Index)
	}
	appearance, err := AppearanceExtendedInfo(self)
	if err != nil {
		return Message{}, err
	}
	extended := !bytes.Equal(appearance, s.lastAppearance)
	moved := self.Tile != s.last
	stationary := !moved && !extended

	bits := protocol.NewBitWriter()
	skipped := make([]bool, MaxPlayers)
	passes := []struct {
		active   bool
		flagBit0 byte
	}{{true, 0}, {true, 1}, {false, 1}, {false, 0}}
	for _, pass := range passes {
		run := 0
		flushRun := func() {
			if run == 0 {
				return
			}
			bits.WriteBits(0, 1)
			writeSkipCount(bits, run-1)
			run = 0
		}
		for index := 1; index < MaxPlayers; index++ {
			active := index == s.index
			if active != pass.active || s.flags[index]&1 != pass.flagBit0 {
				continue
			}
			if !active || stationary {
				run++
				skipped[index] = true
				continue
			}
			flushRun()
			bits.WriteBits(1, 1)
			if extended {
				bits.WriteBits(1, 1)
			} else {
				bits.WriteBits(0, 1)
			}
			writeMovement(bits, s.last, self.Tile)
		}
		flushRun()
		bits.AlignToByte()
	}
	for index := 1; index < MaxPlayers; index++ {
		if skipped[index] {
			s.flags[index] = (s.flags[index] | 2) >> 1
		} else {
			s.flags[index] >>= 1
		}
	}
	payload := bits.Bytes()
	if extended {
		payload = append(payload, appearance...)
		s.lastAppearance = appearance
	}
	s.last = self.Tile
	return Message{Name: "PLAYER_INFO", Payload: payload}, nil
}

// writeSkipCount writes the skip kind and count after a stationary
// run's zero bit: kind 0/1/2/3 with 0/5/8/11 count bits.
func writeSkipCount(bits *protocol.BitWriter, count int) {
	switch {
	case count == 0:
		bits.WriteBits(0, 2)
	case count < 32:
		bits.WriteBits(1, 2)
		bits.WriteBits(uint32(count), 5)
	case count < 256:
		bits.WriteBits(2, 2)
		bits.WriteBits(uint32(count), 8)
	default:
		bits.WriteBits(3, 2)
		bits.WriteBits(uint32(count), 11)
	}
}

// writeMovement writes the two-bit movement kind and its payload for
// a step from one tile to another, following rsprot's high-resolution
// movement preparation: no move, a walk/run step within two tiles on
// the same plane, a small teleport within 15 tiles, else a large
// teleport. Deltas are taken modulo the 14-bit coordinate space, as
// the client applies them.
func writeMovement(bits *protocol.BitWriter, from, to Tile) {
	dx, dz, dLevel := to.X-from.X, to.Z-from.Z, to.Level-from.Level
	switch {
	case dx == 0 && dz == 0 && dLevel == 0:
		bits.WriteBits(0, 2)
	case dLevel == 0 && abs(dx) <= 2 && abs(dz) <= 2:
		if abs(dx) == 2 || abs(dz) == 2 {
			bits.WriteBits(2, 2)
			bits.WriteBits(uint32(directionCode(runDirections[:], dx, dz)), 4)
		} else {
			bits.WriteBits(1, 2)
			bits.WriteBits(uint32(directionCode(walkDirections[:], dx, dz)), 3)
		}
	case abs(dx) < 16 && abs(dz) < 16:
		bits.WriteBits(3, 2)
		bits.WriteBits(0, 1)
		bits.WriteBits(uint32(dLevel&3), 2)
		bits.WriteBits(uint32(dx&31), 5)
		bits.WriteBits(uint32(dz&31), 5)
	default:
		bits.WriteBits(3, 2)
		bits.WriteBits(1, 1)
		bits.WriteBits(uint32(dLevel&3), 2)
		bits.WriteBits(uint32(dx&0x3fff), 14)
		bits.WriteBits(uint32(dz&0x3fff), 14)
	}
}

func directionCode(table [][2]int, dx, dz int) int {
	for code, dir := range table {
		if dir[0] == dx && dir[1] == dz {
			return code
		}
	}
	return 0 // unreachable: callers bound dx/dz to the table's range
}
