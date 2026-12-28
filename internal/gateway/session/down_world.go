package session

import (
	"encoding/binary"
	"fmt"
	"sort"

	"osrs-go-server/internal/protocol"
)

// Down translator for the world around the player — locs, spot
// anims, projectiles, sounds, music, camera, hint arrows and the
// misc client packets — transcribed from the Kotlin gateway's
// down/World.kt. Ground items are DownGroundItems (down_items.go),
// not here.
//
// TSPS sends loc changes and area sounds with absolute tiles; OSRS
// puts them in a zone, so they are gathered per zone of the build
// area and sent enclosed when the session flushes at the end of
// the tick (FlushZones). A tile on a boat's deck goes to that
// boat's world instead, relative to the deck, and waits for
// FlushDeck. Everything else is an immediate Message from Handle.
//
// The OSRS payload layouts are the rev-242 rsprot encoder layouts,
// recovered from the encoder classes in the local Gradle cache the
// same way down_items.go's were: field order plus the
// JagexByteBufExtensions transforms (p1Alt1 = v+128, p1Alt2 = -v,
// p1Alt3 = 128-v; p2Alt1 little-endian, p2Alt2 hi then lo+128,
// p2Alt3 lo+128 then hi; p3 big-endian medium, p3Alt1
// little-endian; p4Alt3 byte order 2,3,0,1). Fixed-size payloads
// sum to their prot Size. The zone sub-opcode byte inside
// UPDATE_ZONE_PARTIAL_ENCLOSED is not the ZoneProtID: rsprot's
// desktop encoder writes its IndexedZoneProtEncoder ordinal, which
// for the payloads used here is SOUND_AREA 0, LOC_ANIM 3, LOC_DEL
// 9, LOC_ADD_CHANGE_V2 15.
//
// Deviations from Kotlin, all order-only: changed-zone resets on a
// replayed rebuild go out sorted by zone where Kotlin iterates a
// HashSet. DropCounter becomes DownWorldStats.

// downWorldOpcodeURLOpen is TSPS's URL_OPEN server opcode. The Go
// protocol package has no constant for it yet (its server table
// predates the packet); the Kotlin gateway numbers it 221.
const downWorldOpcodeURLOpen = 221

// DownWorldDeck is the boat deck a tile sits on: the session world
// id its updates belong to and the deck's south-west tile, which
// zone coordinates are relative to (Kotlin WorldEntities.Deck).
type DownWorldDeck struct {
	WorldID int
	BaseX   int
	BaseZ   int
}

// DownWorldOptions supplies the session facts the translator
// cannot derive from the packets. Both hooks are optional and
// fail closed, matching Kotlin's defaults: a nil DeckAt means no
// tile is on a deck, and a nil BoatWorld (or ok=false) means the
// client does not have that boat, so packets naming it are
// dropped or reset exactly as Kotlin drops them.
type DownWorldOptions struct {
	// DeckAt reports the boat deck covering a tile, if any.
	DeckAt func(x, z int) (DownWorldDeck, bool)
	// BoatWorld maps a TSPS boat index (3000+) to the session's
	// world id for it.
	BoatWorld func(index int) (int, bool)
}

// DownWorldStats counts what the translator dropped, for the
// session's diagnostics (Kotlin's DropCounter). It only grows.
type DownWorldStats struct {
	// Dropped counts handled packets with no OSRS form or no
	// world to send them to, by TSPS opcode: LOC_MERGE, non-tile
	// SPOT_ANIM, interaction modes and camera targets naming an
	// unknown boat, and unknown CAMERA_CONTROL sub-types.
	Dropped map[byte]int
}

type downWorldZoneKey struct{ x, z, level int }

type downWorldZonePayload struct {
	subOpcode byte
	locChange bool // LOC_ADD_CHANGE / LOC_DEL, for changed-zone tracking
	body      []byte
}

// Zone sub-opcode bytes on the wire (see the file header).
const (
	downWorldZoneSoundArea = 0
	downWorldZoneLocAnim   = 3
	downWorldZoneLocDel    = 9
	downWorldZoneLocAdd    = 15
)

const (
	downWorldSceneRadiusZones = 6
	downWorldSceneSize        = 104
	downWorldAllOps           = 0x1f
)

// DownWorld is the World translator. Not safe for concurrent use;
// the session serialises packet handling.
type DownWorld struct {
	opts DownWorldOptions

	sceneX int
	sceneZ int

	// This tick's zone payloads, by zone, in first-seen order.
	pending      map[downWorldZoneKey][]downWorldZonePayload
	pendingOrder []downWorldZoneKey
	// Boat decks' zone payloads, by session world id, kept until
	// the client has that boat's world.
	pendingDecks map[int]*downWorldZoneQueue
	// Absolute zones (south-west tile, level) of the root scene
	// the client got loc changes in.
	changedZones map[downWorldZoneKey]bool

	stats DownWorldStats
}

type downWorldZoneQueue struct {
	zones map[downWorldZoneKey][]downWorldZonePayload
	order []downWorldZoneKey
}

func (q *downWorldZoneQueue) add(zone downWorldZoneKey, payload downWorldZonePayload) {
	if _, ok := q.zones[zone]; !ok {
		q.order = append(q.order, zone)
	}
	q.zones[zone] = append(q.zones[zone], payload)
}

// NewDownWorld builds a World translator. The scene origin starts
// at 0,0 as in Kotlin until the first Rebuild.
func NewDownWorld(opts DownWorldOptions) *DownWorld {
	return &DownWorld{
		opts:         opts,
		pending:      make(map[downWorldZoneKey][]downWorldZonePayload),
		pendingDecks: make(map[int]*downWorldZoneQueue),
		changedZones: make(map[downWorldZoneKey]bool),
		stats:        DownWorldStats{Dropped: make(map[byte]int)},
	}
}

// Stats returns a copy of the drop counters.
func (d *DownWorld) Stats() DownWorldStats {
	dropped := make(map[byte]int, len(d.stats.Dropped))
	for opcode, n := range d.stats.Dropped {
		dropped[opcode] = n
	}
	return DownWorldStats{Dropped: dropped}
}

func (d *DownWorld) drop(opcode byte) { d.stats.Dropped[opcode]++ }

// FlushZones sends this tick's zone updates, one
// UPDATE_ZONE_PARTIAL_ENCLOSED per zone, and remembers which
// zones got loc changes for a later replayed rebuild.
func (d *DownWorld) FlushZones() []Message {
	for _, zone := range d.pendingOrder {
		for _, payload := range d.pending[zone] {
			if payload.locChange {
				d.changedZones[downWorldZoneKey{d.sceneX + zone.x, d.sceneZ + zone.z, zone.level}] = true
				break
			}
		}
	}
	msgs := downWorldFlushZones(d.pending, d.pendingOrder)
	d.pending = make(map[downWorldZoneKey][]downWorldZonePayload)
	d.pendingOrder = nil
	return msgs
}

// FlushDeck sends a boat's queued deck updates; the boat's world
// must be the active one. Unknown or empty decks send nothing.
func (d *DownWorld) FlushDeck(worldID int) []Message {
	queue, ok := d.pendingDecks[worldID]
	if !ok {
		return nil
	}
	delete(d.pendingDecks, worldID)
	return downWorldFlushZones(queue.zones, queue.order)
}

// DropDeck discards a boat's queued deck updates: the client no
// longer has this boat.
func (d *DownWorld) DropDeck(worldID int) { delete(d.pendingDecks, worldID) }

func downWorldFlushZones(zones map[downWorldZoneKey][]downWorldZonePayload, order []downWorldZoneKey) []Message {
	var msgs []Message
	for _, zone := range order {
		payload := make([]byte, 0, 16)
		payload = append(payload, byte(-zone.z)) // p1Alt2 zoneZ
		payload = append(payload, byte(-zone.x)) // p1Alt2 zoneX
		payload = append(payload, byte(128-zone.level))
		for _, sub := range zones[zone] {
			payload = append(payload, sub.subOpcode)
			payload = append(payload, sub.body...)
		}
		msgs = append(msgs, Message{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: payload})
	}
	return msgs
}

// Rebuild moves the scene to the zone. Queued zone updates for
// the old scene are discarded. With replayed (an instance's
// REBUILD_REGION), TSPS sends every loc change the new scene
// still has again, as the browser client forgets them all; the
// official client keeps the ones still inside the scene, so each
// changed zone still covered gets an UPDATE_ZONE_FULL_FOLLOWS
// reverting it to the scene's own locs (and clearing its objs:
// the ground items are sent again after this). A plain rebuild
// resets nothing.
func (d *DownWorld) Rebuild(zoneX, zoneZ int, replayed bool) []Message {
	d.pending = make(map[downWorldZoneKey][]downWorldZonePayload)
	d.pendingOrder = nil
	d.sceneX = (zoneX - downWorldSceneRadiusZones) << 3
	d.sceneZ = (zoneZ - downWorldSceneRadiusZones) << 3
	for zone := range d.changedZones {
		if !d.inScene(zone.x, zone.z) {
			delete(d.changedZones, zone)
		}
	}
	if !replayed {
		return nil
	}
	zones := make([]downWorldZoneKey, 0, len(d.changedZones))
	for zone := range d.changedZones {
		zones = append(zones, zone)
	}
	sort.Slice(zones, func(i, j int) bool {
		if zones[i].x != zones[j].x {
			return zones[i].x < zones[j].x
		}
		if zones[i].z != zones[j].z {
			return zones[i].z < zones[j].z
		}
		return zones[i].level < zones[j].level
	})
	var msgs []Message
	for _, zone := range zones {
		payload := []byte{
			byte(128 - (zone.x - d.sceneX)), // p1Alt3 zoneX
			byte(-zone.level),               // p1Alt2 level
			byte(zone.z - d.sceneZ + 128),   // p1Alt1 zoneZ
		}
		msgs = append(msgs, Message{Name: "UPDATE_ZONE_FULL_FOLLOWS", Payload: payload})
	}
	d.changedZones = make(map[downWorldZoneKey]bool)
	return msgs
}

func (d *DownWorld) inScene(x, z int) bool {
	dx, dz := x-d.sceneX, z-d.sceneZ
	return dx >= 0 && dx < downWorldSceneSize && dz >= 0 && dz < downWorldSceneSize
}

func (d *DownWorld) deckAt(x, z int) (DownWorldDeck, bool) {
	if d.opts.DeckAt == nil {
		return DownWorldDeck{}, false
	}
	return d.opts.DeckAt(x, z)
}

func (d *DownWorld) boatWorld(index int) (int, bool) {
	if d.opts.BoatWorld == nil {
		return 0, false
	}
	return d.opts.BoatWorld(index)
}

// world resolves a world id TSPS names: negative ones (the root
// world, the current one) are the client's own; a boat is
// renumbered to the session's world for it, or not ok when the
// client hasn't it.
func (d *DownWorld) world(id int) (int, bool) {
	if id < 0 {
		return id, true
	}
	return d.boatWorld(id)
}

// queueZone files one zone payload under the tile's zone: a boat
// deck's queue when the tile is on one, else this tick's zones
// when the tile is in the scene, else nowhere.
func (d *DownWorld) queueZone(x, z, level int, payload downWorldZonePayload) {
	if deck, ok := d.deckAt(x, z); ok {
		queue := d.pendingDecks[deck.WorldID]
		if queue == nil {
			queue = &downWorldZoneQueue{zones: make(map[downWorldZoneKey][]downWorldZonePayload)}
			d.pendingDecks[deck.WorldID] = queue
		}
		queue.add(downWorldZoneKey{(x - deck.BaseX) &^ 7, (z - deck.BaseZ) &^ 7, level}, payload)
		return
	}
	if !d.inScene(x, z) {
		return
	}
	zone := downWorldZoneKey{(x - d.sceneX) &^ 7, (z - d.sceneZ) &^ 7, level}
	if _, ok := d.pending[zone]; !ok {
		d.pendingOrder = append(d.pendingOrder, zone)
	}
	d.pending[zone] = append(d.pending[zone], payload)
}

// downWorldReader is a bounds-checked big-endian cursor over a
// TSPS payload, the analogue of Kotlin's TspsReader. Reads past
// the end latch an error instead of panicking; callers check err
// once, before any state changes or messages are built.
type downWorldReader struct {
	data []byte
	off  int
	err  error
}

func (r *downWorldReader) remaining() int { return len(r.data) - r.off }

func (r *downWorldReader) take(n int) []byte {
	if r.err != nil {
		return make([]byte, n)
	}
	if r.remaining() < n {
		r.err = fmt.Errorf("session: truncated world payload at %d, want %d more bytes", r.off, n-r.remaining())
		return make([]byte, n)
	}
	b := r.data[r.off : r.off+n]
	r.off += n
	return b
}

func (r *downWorldReader) u8() int  { return int(r.take(1)[0]) }
func (r *downWorldReader) u16() int { return int(binary.BigEndian.Uint16(r.take(2))) }
func (r *downWorldReader) s16() int { return int(int16(binary.BigEndian.Uint16(r.take(2)))) }
func (r *downWorldReader) i32() int { return int(int32(binary.BigEndian.Uint32(r.take(4)))) }

// str reads a NUL-terminated latin1 string (TspsReader.string).
func (r *downWorldReader) str() string {
	if r.err != nil {
		return ""
	}
	start := r.off
	for r.off < len(r.data) && r.data[r.off] != 0 {
		r.off++
	}
	if r.off >= len(r.data) {
		r.err = fmt.Errorf("session: unterminated string in world payload at %d", start)
		return ""
	}
	s := string(r.data[start:r.off])
	r.off++
	return s
}

// Handle translates one TSPS server packet. handled is false for
// opcodes this translator does not own. Zone payloads queue for
// FlushZones/FlushDeck and return no message yet. A malformed
// owned packet returns an error and leaves the queues untouched.
func (d *DownWorld) Handle(packet protocol.Packet) (msgs []Message, handled bool, err error) {
	r := &downWorldReader{data: packet.Payload}
	switch packet.Opcode {
	case protocol.ServerLocAddChange:
		id, x, z := r.u16(), r.u16(), r.u16()
		level, shapeRotation := r.u8(), r.u8()
		ops := downWorldAllOps
		if r.remaining() > 0 {
			ops = r.u8()
		}
		if r.err != nil {
			return nil, true, r.err
		}
		body := appendDownP2(nil, id)
		body = append(body, byte(128-downWorldCoordInZone(x, z)))
		body = append(body, byte(-downWorldLocProperties(shapeRotation)))
		body = append(body, 0) // p1Alt2 custom op count: none
		body = append(body, byte(128-ops))
		d.queueZone(x, z, level, downWorldZonePayload{subOpcode: downWorldZoneLocAdd, locChange: true, body: body})
		return nil, true, nil
	case protocol.ServerLocDel:
		x, z := r.u16(), r.u16()
		level, shapeRotation := r.u8(), r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		body := []byte{
			byte(128 - downWorldCoordInZone(x, z)),
			byte(-downWorldLocProperties(shapeRotation)),
		}
		d.queueZone(x, z, level, downWorldZonePayload{subOpcode: downWorldZoneLocDel, locChange: true, body: body})
		return nil, true, nil
	case protocol.ServerLocAnim:
		r.u16() // loc id: the client animates whatever is on the tile
		x, z := r.u16(), r.u16()
		level, shapeRotation := r.u8(), r.u8()
		anim := r.u16()
		if r.err != nil {
			return nil, true, r.err
		}
		if _, onDeck := d.deckAt(x, z); onDeck {
			// A boat's sails and helm: in that boat's world, as its locs are.
			body := []byte{
				byte(downWorldCoordInZone(x, z) + 128),
				byte(128 - downWorldLocProperties(shapeRotation)),
			}
			body = appendDownP2(body, anim)
			d.queueZone(x, z, level, downWorldZonePayload{subOpcode: downWorldZoneLocAnim, body: body})
			return nil, true, nil
		}
		if !d.inScene(x, z) {
			return nil, true, nil
		}
		payload := appendDownP2Alt2(nil, anim)
		payload = append(payload, byte(downWorldLocProperties(shapeRotation)+128))
		payload = appendDownWorldP3(payload, downWorldCoordInBuildArea(x-d.sceneX, z-d.sceneZ))
		return []Message{{Name: "LOC_ANIM_SPECIFIC", Payload: payload}}, true, nil
	case protocol.ServerLocMerge:
		// Revision 242's client reads LOC_MERGE and discards it:
		// merging a player into a loc no longer exists there, so
		// the merge is counted and dropped.
		d.drop(packet.Opcode)
		return nil, true, nil
	case protocol.ServerSpotAnim:
		id := r.u16()
		target := r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		if target != downWorldTileTarget {
			d.drop(packet.Opcode)
			return nil, true, nil
		}
		x, z := r.u16(), r.u16()
		r.u8() // level: MAP_ANIM_SPECIFIC has no level field
		height, delay := r.u8(), r.u16()
		if r.err != nil {
			return nil, true, r.err
		}
		if !d.inScene(x, z) {
			return nil, true, nil
		}
		payload := appendDownP2(nil, id)
		payload = append(payload, byte(128-height))
		payload = appendDownP2(payload, delay)
		payload = appendDownWorldP3Alt1(payload, downWorldCoordInBuildArea(x-d.sceneX, z-d.sceneZ))
		return []Message{{Name: "MAP_ANIM_SPECIFIC", Payload: payload}}, true, nil
	case protocol.ServerSound:
		id := r.u16()
		positioned := r.u8() != 0
		x, z, level := 0, 0, 0
		if positioned {
			x, z, level = r.u16(), r.u16(), r.u8()
		}
		loops, delay, radius, attenuation := r.u8(), r.u16(), r.u8(), r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		if !positioned {
			payload := appendDownP2(nil, id)
			payload = append(payload, byte(loops))
			payload = appendDownP2(payload, delay)
			return []Message{{Name: "SYNTH_SOUND", Payload: payload}}, true, nil
		}
		// Revisions 241 and 242 only take SOUND_AREA enclosed.
		body := []byte{
			byte(radius + 128),
			byte(downWorldCoordInZone(x, z)),
			byte(loops + 128),
			byte(128 - attenuation),
			byte(128 - min(delay, 255)),
		}
		body = appendDownP2Alt1(body, id)
		d.queueZone(x, z, level, downWorldZonePayload{subOpcode: downWorldZoneSoundArea, body: body})
		return nil, true, nil
	case protocol.ServerPlayJingle:
		// Any trailer (TSPS's delay) is unread, as in Kotlin;
		// MIDI_JINGLE's length defaults to 0.
		id := r.u16()
		if r.err != nil {
			return nil, true, r.err
		}
		payload := appendDownWorldP3Alt1(appendDownP2(nil, id), 0)
		return []Message{{Name: "MIDI_JINGLE", Payload: payload}}, true, nil
	case protocol.ServerPlaySong:
		id, fadeOutDelay, fadeOutSpeed := r.u16(), r.u16(), r.u16()
		fadeInDelay, fadeInSpeed := r.u16(), r.u16()
		if r.err != nil {
			return nil, true, r.err
		}
		payload := appendDownP2Alt2(nil, fadeInSpeed)
		payload = appendDownP2Alt3(payload, fadeOutDelay)
		payload = appendDownP2Alt2(payload, id)
		payload = appendDownP2Alt2(payload, fadeOutSpeed)
		payload = appendDownP2Alt1(payload, fadeInDelay)
		return []Message{{Name: "MIDI_SONG_V2", Payload: payload}}, true, nil
	case protocol.ServerHintArrow:
		typ, a, b, c, dd := r.u8(), r.u16(), r.u16(), r.u8(), r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		return []Message{{Name: "HINT_ARROW", Payload: d.hintArrow(typ, a, b, c, dd)}}, true, nil
	case protocol.ServerSetInteractionMode:
		worldID, tiles, entities := r.s16(), r.u8(), r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		world, ok := d.world(worldID)
		if !ok {
			d.drop(packet.Opcode)
			return nil, true, nil
		}
		payload := appendDownP2(nil, world)
		payload = append(payload, byte(tiles), byte(entities))
		return []Message{{Name: "SET_INTERACTION_MODE", Payload: payload}}, true, nil
	case protocol.ServerResetInteractionMode:
		worldID := r.s16()
		if r.err != nil {
			return nil, true, r.err
		}
		world, ok := d.world(worldID)
		if !ok {
			d.drop(packet.Opcode)
			return nil, true, nil
		}
		return []Message{{Name: "RESET_INTERACTION_MODE", Payload: appendDownP2(nil, world)}}, true, nil
	case protocol.ServerHideNpcOps:
		hidden := r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		return []Message{{Name: "HIDENPCOPS", Payload: []byte{downWorldBool(hidden != 0)}}}, true, nil
	case protocol.ServerHideObjOps:
		hidden := r.u8()
		if r.err != nil {
			return nil, true, r.err
		}
		return []Message{{Name: "HIDEOBJOPS", Payload: []byte{downWorldBool(hidden != 0)}}}, true, nil
	case protocol.ServerSystemUpdate:
		centis := r.i32()
		if r.err != nil {
			return nil, true, r.err
		}
		// IgnoreUpdateMessage: an empty message string, then the
		// reboot timer in game cycles.
		payload := appendDownP2([]byte{0}, centis/downWorldCentisPerTick)
		return []Message{{Name: "UPDATE_REBOOT_TIMER_V2", Payload: payload}}, true, nil
	case downWorldOpcodeURLOpen:
		url := r.str()
		if r.err != nil {
			return nil, true, r.err
		}
		return []Message{{Name: "URL_OPEN", Payload: append([]byte(url), 0)}}, true, nil
	case protocol.ServerCameraControl:
		msg, err := d.camera(r)
		if err != nil {
			return nil, true, err
		}
		if msg == nil {
			return nil, true, nil
		}
		return []Message{*msg}, true, nil
	case protocol.ServerProjectiles:
		count := r.u16()
		var out []Message
		for i := 0; i < count; i++ {
			out = append(out, downWorldProjectile(r))
		}
		if r.err != nil {
			return nil, true, r.err
		}
		return out, true, nil
	default:
		return nil, false, nil
	}
}

const (
	downWorldTileTarget    = 2
	downWorldCentisPerTick = 60

	downWorldHintNPC         = 1
	downWorldHintTile        = 2
	downWorldHintPlayer      = 3
	downWorldHintWorldEntity = 4
)

// hintArrow builds the fixed 6-byte HINT_ARROW payload. The type
// byte is rsprot's: 0 reset, 1 NPC, 10 player, 11 world entity,
// and for a tile the position id itself.
func (d *DownWorld) hintArrow(typ, a, b, c, dd int) []byte {
	switch typ {
	case downWorldHintNPC:
		return append(appendDownP2([]byte{1}, a), 0, 0, 0)
	case downWorldHintTile:
		payload := appendDownP2([]byte{byte((dd >> 2) & 7)}, a)
		payload = appendDownP2(payload, b)
		return append(payload, byte(c))
	case downWorldHintPlayer:
		return append(appendDownP2([]byte{10}, a), 0, 0, 0)
	case downWorldHintWorldEntity:
		if world, ok := d.boatWorld(a); ok {
			payload := appendDownP2([]byte{11}, world)
			return appendDownWorldP3(payload, c)
		}
	}
	return make([]byte, 6) // ResetHintArrow
}

// downWorldProjectile decodes one encodeProjectiles entry:
// absolute tiles, heights already ×4, cycles, and the actors it
// is locked to. PROJANIM_SPECIFIC_V4 carries both ends as coord
// grids, so no scene check applies.
func downWorldProjectile(r *downWorldReader) Message {
	id := r.u16()
	startX, startZ, startLevel, startHeight := r.u16(), r.u16(), r.u8(), r.u16()
	endX, endZ, endLevel, endHeight := r.u16(), r.u16(), r.u8(), r.u16()
	slope, progress := r.u8(), r.u16()
	startCycle, endCycle := r.u16(), r.u16()
	source := downWorldActor(r.u8(), r.u16())
	target := downWorldActor(r.u8(), r.u16())

	payload := appendDownP2Alt2(nil, endCycle)
	payload = appendDownWorldP3Alt1(payload, source)
	payload = appendDownP2Alt1(payload, id)
	payload = appendDownP2(payload, endHeight)
	payload = appendDownWorldP3Alt1(payload, target)
	payload = appendDownP2(payload, startCycle)
	payload = appendDownP2Alt1(payload, startHeight)
	payload = appendDownP4(payload, downWorldCoordGrid(endLevel, endX, endZ))
	payload = appendDownP2(payload, progress)
	payload = append(payload, byte(128-slope))
	payload = appendDownP4(payload, downWorldCoordGrid(startLevel, startX, startZ))
	return Message{Name: "PROJANIM_SPECIFIC_V4", Payload: payload}
}

// downWorldActor is rsprot's actor lock: a player is
// -(index + 1), an NPC index + 1, nothing 0.
func downWorldActor(kind, index int) int {
	switch kind {
	case 1: // player
		return -(index + 1)
	case 2: // NPC
		return index + 1
	default:
		return 0
	}
}

// Camera sub-types (ClientProtocol.ts encodeCamera*).
const (
	downWorldCamReset            = 0
	downWorldCamMoveTo           = 1
	downWorldCamLookAt           = 2
	downWorldCamShake            = 3
	downWorldCamCaptured         = 3 // added to move/look-at
	downWorldCamUnlock           = 6
	downWorldCamTimed            = 7 // added to move/look-at
	downWorldCamRotateBy         = 10
	downWorldCamArc              = 11
	downWorldCamTarget           = 12
	downWorldCamRotateCoordinate = 13
	downWorldCamSkybox           = 14
)

// downWorldEasings maps TSPS's CAMERA_EASINGS order (linear, ease
// in-out sine, ease out cubic, ease out sine, ease in sine) to
// OSRS easing ids.
var downWorldEasings = [5]int{0, 3, 8, 2, 1}

func (r *downWorldReader) easing() int {
	index := r.u8()
	if r.err == nil && index >= len(downWorldEasings) {
		r.err = fmt.Errorf("session: camera easing %d out of range", index)
		return 0
	}
	if index >= len(downWorldEasings) {
		return 0
	}
	return downWorldEasings[index]
}

// camera translates one CAMERA_CONTROL packet: a sub-type byte,
// then that camera command. A nil message with no error is a
// counted drop (unknown sub-type, unknown boat target).
func (d *DownWorld) camera(r *downWorldReader) (*Message, error) {
	sub := r.u8()
	var msg Message
	switch sub {
	case downWorldCamReset:
		msg = Message{Name: "CAM_RESET"}
	case downWorldCamMoveTo, downWorldCamLookAt:
		x, z, height := r.u16(), r.u16(), r.s16()
		animated := r.u8() != 0
		// OSRS's camera rates: 100+ snaps; TSPS's plain
		// "animated" uses a gentle default.
		rate, rate2 := 100, 100
		if animated {
			rate, rate2 = 2, 10
		}
		msg = downWorldCamMoveLook(sub == downWorldCamMoveTo, x, z, height, rate, rate2, false)
	case downWorldCamMoveTo + downWorldCamCaptured, downWorldCamLookAt + downWorldCamCaptured:
		x, z, height := r.u16(), r.u16(), r.s16()
		rate, rate2 := r.u8(), r.u8()
		relative := r.u8()&1 != 0
		msg = downWorldCamMoveLook(sub == downWorldCamMoveTo+downWorldCamCaptured, x, z, height, rate, rate2, relative)
	case downWorldCamMoveTo + downWorldCamTimed, downWorldCamLookAt + downWorldCamTimed:
		x, z, height := r.u16(), r.u16(), r.s16()
		cycles, easing, flags := r.u16(), r.easing(), r.u8()
		relative := flags&1 != 0
		// TSPS's trackTarget flag (4) has no OSRS form.
		if sub == downWorldCamMoveTo+downWorldCamTimed {
			payload := []byte{downWorldBool(flags&2 != 0), byte(-easing), byte(128 - downWorldBoolInt(relative))}
			payload = appendDownP2Alt3(payload, x)
			payload = appendDownP2(payload, height)
			payload = appendDownP2Alt3(payload, cycles)
			payload = appendDownP2(payload, z)
			msg = Message{Name: "CAM_MOVETO_CYCLES_V3", Payload: payload}
		} else {
			payload := []byte{downWorldBool(relative)}
			payload = appendDownP2(payload, height)
			payload = appendDownP2Alt1(payload, cycles)
			payload = appendDownP2Alt2(payload, x)
			payload = appendDownP2(payload, z)
			payload = append(payload, byte(easing+128))
			msg = Message{Name: "CAM_LOOKAT_CYCLES", Payload: payload}
		}
	case downWorldCamShake:
		axis := r.u8()
		random, amplitude, rate := min(r.u16(), 255), min(r.u16(), 255), min(r.u16(), 255)
		msg = Message{Name: "CAM_SHAKE", Payload: []byte{byte(axis), byte(random), byte(amplitude), byte(rate)}}
	case downWorldCamUnlock:
		unlock := r.u8() != 0
		msg = Message{Name: "CAM_UNLOCK", Payload: []byte{byte(downWorldBoolInt(unlock) + 128)}}
	case downWorldCamSkybox:
		model := r.i32()
		msg = Message{Name: "CAM_SKYBOX", Payload: appendDownP4Alt3(nil, model)}
	case downWorldCamRotateBy:
		pitch, yaw, cycles, easing := r.s16(), r.s16(), r.u16(), r.easing()
		payload := appendDownP2(nil, yaw)
		payload = appendDownP2(payload, pitch)
		payload = appendDownP2(payload, cycles)
		payload = append(payload, byte(easing))
		msg = Message{Name: "CAM_ROTATEBY", Payload: payload}
	case downWorldCamRotateCoordinate:
		x, z, height := r.u16(), r.u16(), r.s16()
		cycles, easing := r.u16(), r.easing()
		r.u8() // reserved flags; absolute height, fixed angular endpoints
		payload := appendDownP2Alt3(nil, x)
		payload = append(payload, byte(128-easing))
		payload = appendDownP2Alt1(payload, z)
		payload = append(payload, byte(0)) // p1Alt2 heightRelative=false
		payload = appendDownP2Alt1(payload, height)
		payload = appendDownP2Alt3(payload, cycles)
		payload = append(payload, 0) // trackTarget=false
		msg = Message{Name: "CAM_ROTATETO_COORDINATE_V3", Payload: payload}
	case downWorldCamArc:
		centreX, centreZ := r.u16(), r.u16()
		x, z, height := r.u16(), r.u16(), r.s16()
		cycles, easing, flags := r.u16(), r.easing(), r.u8()
		payload := appendDownP2Alt2(nil, centreZ)
		payload = appendDownP2Alt3(payload, cycles)
		payload = appendDownP2Alt1(payload, height)
		payload = appendDownP2Alt2(payload, x)
		payload = append(payload, 128) // p1Alt1 heightRelative=false
		payload = append(payload, downWorldBool(flags&2 != 0))
		payload = appendDownP2Alt1(payload, z)
		payload = appendDownP2(payload, centreX)
		payload = append(payload, byte(-easing))
		msg = Message{Name: "CAM_MOVETO_ARC_V3", Payload: payload}
	case downWorldCamTarget:
		return d.cameraTarget(r)
	default:
		if r.err != nil {
			return nil, r.err
		}
		d.drop(protocol.ServerCameraControl)
		return nil, nil
	}
	if r.err != nil {
		return nil, r.err
	}
	return &msg, nil
}

// downWorldCamMoveLook builds CAM_MOVETO_V3 / CAM_LOOKAT_V3,
// whose field orders differ.
func downWorldCamMoveLook(move bool, x, z, height, rate, rate2 int, relative bool) Message {
	if move {
		payload := appendDownP2Alt1(nil, height)
		payload = appendDownP2Alt1(payload, z)
		payload = append(payload, byte(-rate2))
		payload = append(payload, byte(downWorldBoolInt(relative)+128))
		payload = appendDownP2Alt3(payload, x)
		payload = append(payload, byte(128-rate))
		return Message{Name: "CAM_MOVETO_V3", Payload: payload}
	}
	payload := appendDownP2(nil, z)
	payload = append(payload, byte(rate+128))
	payload = appendDownP2Alt2(payload, height)
	payload = append(payload, downWorldBool(relative))
	payload = appendDownP2Alt3(payload, x)
	payload = append(payload, byte(128-rate2))
	return Message{Name: "CAM_LOOKAT_V3", Payload: payload}
}

// cameraTarget translates CAM_TARGET. The type byte is rsprot's:
// 0 player, 1 NPC, 2 world entity, 3 coord grid, written after
// the p4 value.
func (d *DownWorld) cameraTarget(r *downWorldReader) (*Message, error) {
	kind := r.u8()
	var value, typ int
	switch kind {
	case 0: // tile
		value, typ = downWorldTile(r), 3
	case 1: // player
		value, typ = r.u16(), 0
	case 2: // NPC
		value, typ = r.u16(), 1
	case 3: // world entity
		index := r.u16()
		if r.err != nil {
			return nil, r.err
		}
		world, ok := d.boatWorld(index)
		if !ok {
			d.drop(protocol.ServerCameraControl)
			return nil, nil
		}
		value, typ = world, 2
	default:
		// A tile glide has no OSRS form; the target tile is the
		// nearest thing.
		value, typ = downWorldTile(r), 3
	}
	if r.err != nil {
		return nil, r.err
	}
	payload := append(appendDownP4(nil, value), byte(typ+128))
	return &Message{Name: "CAM_TARGET_V4", Payload: payload}, nil
}

func downWorldTile(r *downWorldReader) int {
	x, z := r.u16(), r.u16()
	return downWorldCoordGrid(r.u8()&3, x, z)
}

// Packed coordinate forms, as rsprot's value classes pack them.
func downWorldCoordInZone(x, z int) int { return (x&7)<<4 | (z & 7) }

func downWorldLocProperties(shapeRotation int) int {
	shape, rotation := shapeRotation>>2, shapeRotation&3
	return (shape&31)<<2 | (rotation & 3)
}

// downWorldCoordInBuildArea is CoordInBuildArea's packed medium:
// zoneX<<16 | zoneZ<<8 | xInZone<<4 | zInZone.
func downWorldCoordInBuildArea(x, z int) int {
	return (x&^7)<<16 | (z&^7)<<8 | (x&7)<<4 | (z & 7)
}

// downWorldCoordGrid packs level/x/z as rsprot's CoordGrid:
// level<<28 | x<<14 | z.
func downWorldCoordGrid(level, x, z int) int { return level<<28 | x<<14 | z }

func downWorldBool(v bool) byte {
	if v {
		return 1
	}
	return 0
}

func downWorldBoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// appendDownWorldP3 is a big-endian medium; appendDownWorldP3Alt1
// is little-endian.
func appendDownWorldP3(b []byte, v int) []byte {
	return append(b, byte(v>>16), byte(v>>8), byte(v))
}

func appendDownWorldP3Alt1(b []byte, v int) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16))
}
