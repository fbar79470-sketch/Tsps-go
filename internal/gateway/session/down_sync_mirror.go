package session

import (
	"encoding/binary"
	"fmt"

	"osrs-go-server/internal/protocol"
)

// NPC half of the full-sync translator (see down_sync.go): TSPS
// NPC_INFO (21) decoding per down/NpcSync.kt and down/ActorBlocks.kt
// (cross-checked against internal/protocol's EncodeNpcSync), and
// OSRS NPC_INFO_LARGE_V6 encoding as a client-state diff. The high-resolution entry forms are the same
// family TSPS copied (update bit, movement kind, walk/run/crawl
// steps, removal), with step directions renumbered from TSPS's
// south-west-first table to the game's north-west-first one, as
// NpcSync's GAME_DIRECTION does. Adds use the desktop
// low-resolution form with the large packet's 8-bit deltas
// (-128..127; an NPC beyond that is deferred to a later tick
// rather than placed wrong). The packet is always
// NPC_INFO_LARGE_V6, never SMALL: rsprot chooses by zone search
// radius, not add distance (large iff radius > 3), and the
// Kotlin gateway sets radius SCENE_RADIUS_ZONES+1 = 7, so even
// its empty ticks are LARGE (byte-diffed captures, rounds 6-8:
// Kotlin NPC_INFO_LARGE_V6 len 1, Go SMALL len 69 at login).
// The 0xFFFF terminator is likewise rsprot's: written only when
// extended-info blocks follow, to separate the bit section from
// the byte-aligned blocks; without ext the packet ends after
// the last add (empty tick: the single count byte 00).
//
// A TSPS remove-and-re-add (jump, level or world-view change)
// becomes a removal plus a fresh add in the same packet, which is
// also how rsprot encodes an NPC teleport; a pure type change at a
// reachable tile instead keeps the avatar and sends the
// transformation extended info, as EntityMirror's setId does.

// npcState is one tracked NPC as TSPS last showed it.
type npcState struct {
	index     int
	typeID    int
	tile      Tile
	direction int // game numbering, 0 north-west .. 7 south-east
	onDeck    bool
}

// clientNpc is what the client was last told about a shown NPC.
type clientNpc struct {
	typeID int
	tile   Tile
}

// npcUpdate is one NPC's unsent update block plus movement facts
// the tile diff alone cannot tell (a crawl step, a re-add jump).
type npcUpdate struct {
	block *npcBlock
	crawl bool
}

// npcBlock is a decoded TSPS NPC update block. Pointer fields are
// nil when the block did not carry them.
type npcBlock struct {
	forcedChat   *string
	faceEntity   *int
	faceTile     *[2]int
	faceAngle    *int
	faceInstant  bool
	animation    *Animation
	hits         []Hit
	headbars     []Headbar
	spotAnims    []SpotAnim
	tint         *Tint
	exactMove    *ExactMove
	headIcons    [][2]int // group/index per slot; nil absent, empty clears
	hasHeadIcons bool
	baseAnims    [][2]int // slot/sequence; nil absent, empty resets
	hasBaseAnims bool
	transparency *npcTransparency
	modelCustom  [][2]int // decoded and dropped: needs the type's models
	typeCustom   *npcTypeCustomisation
}

type npcTransparency struct {
	start, end int
	from, to   int // from -1: its current look
}

// npcTypeCustomisation is TSPS's whole-type customisation; nil
// fields keep the type's, all nil resets. Models and recolours
// need the cache and are dropped; name and combat level are sent.
type npcTypeCustomisation struct {
	models      []int
	recolours   [][2]int
	name        *string
	combatLevel *int
}

func (c *npcTypeCustomisation) isReset() bool {
	return c.models == nil && c.recolours == nil && c.name == nil && c.combatLevel == nil
}

// gameDirection renumbers a TSPS step/add direction (south-west
// first) to the game's (north-west first).
var gameDirection = [8]int{5, 6, 7, 3, 4, 0, 1, 2}

// applyNpcInfo decodes one TSPS NPC_INFO packet into tracked state
// and pending update blocks. A malformed packet leaves state
// unchanged.
func (d *DownSync) applyNpcInfo(payload []byte) error {
	if len(payload) < 11 {
		return fmt.Errorf("session: npc info payload is %d bytes, want at least 11", len(payload))
	}
	flags := payload[4]
	large := flags&1 != 0
	crossFloor := flags&2 != 0
	rootX := int(binary.BigEndian.Uint16(payload[5:7]))
	rootZ := int(binary.BigEndian.Uint16(payload[7:9]))
	syncLen := int(binary.BigEndian.Uint16(payload[9:11]))
	if 11+syncLen > len(payload) {
		return fmt.Errorf("session: npc info length %d overruns %d-byte payload", syncLen, len(payload))
	}
	bits := &bitReader{data: payload[11 : 11+syncLen]}

	// Decode into copies; commit on success.
	npcs := make(map[int]*npcState, len(d.npcs))
	for index, npc := range d.npcs {
		copy := *npc
		npcs[index] = &copy
	}
	pending := make(map[int]*npcUpdate, len(d.npcPending))
	for index, update := range d.npcPending {
		copy := *update
		pending[index] = &copy
	}
	deckUnplaced := 0

	count, err := bits.read(8)
	if err != nil {
		return err
	}
	if int(count) > len(d.npcOrder) {
		return fmt.Errorf("session: npc info count %d exceeds %d known npcs", count, len(d.npcOrder))
	}
	var updates []int
	var next []int
	step := func(npc *npcState, direction int) {
		npc.tile.X += walkDX[direction]
		npc.tile.Z += walkDZ[direction]
		npc.direction = gameDirection[direction]
	}
	for _, index := range d.npcOrder[:count] {
		bit, err := bits.read(1)
		if err != nil {
			return err
		}
		if bit == 0 {
			next = append(next, index)
			continue
		}
		npc := npcs[index]
		if npc == nil {
			return fmt.Errorf("session: npc info updates unknown npc %d", index)
		}
		kind, err := bits.read(2)
		if err != nil {
			return err
		}
		switch kind {
		case 0:
			next = append(next, index)
			updates = append(updates, index)
		case 1:
			direction, err := bits.read(3)
			if err != nil {
				return err
			}
			step(npc, int(direction))
			if ext, err := bits.read(1); err != nil {
				return err
			} else if ext == 1 {
				updates = append(updates, index)
			}
			next = append(next, index)
		case 2:
			run, err := bits.read(1)
			if err != nil {
				return err
			}
			first, err := bits.read(3)
			if err != nil {
				return err
			}
			step(npc, int(first))
			if run == 1 {
				second, err := bits.read(3)
				if err != nil {
					return err
				}
				step(npc, int(second))
			} else {
				pending[index] = npcPendingFor(pending, index)
				pending[index].crawl = true
			}
			if ext, err := bits.read(1); err != nil {
				return err
			} else if ext == 1 {
				updates = append(updates, index)
			}
			next = append(next, index)
		default:
			delete(npcs, index)
		}
	}
	// NPCs past the count byte (over the 255 cap) were not in the
	// frame; TSPS drops them from its list, and so do we.
	for _, index := range d.npcOrder[count:] {
		delete(npcs, index)
	}

	selfLevel := 0
	if d.entered {
		selfLevel = d.shownTile(d.selfIndex).Level
	}
	for {
		indexBits, err := bits.read(16)
		if err != nil {
			return err
		}
		index := int(indexBits)
		if index == 0xFFFF {
			break
		}
		ext, err := bits.read(1)
		if err != nil {
			return err
		}
		if ext == 1 {
			updates = append(updates, index)
		}
		baseX, baseZ := rootX, rootZ
		onDeck := false
		deck, err := bits.read(1)
		if err != nil {
			return err
		}
		if deck == 1 {
			worldView, err := bits.read(32)
			if err != nil {
				return err
			}
			onDeck = true
			if d.opts.DeckBase != nil {
				if x, z, ok := d.opts.DeckBase(int(worldView & 0xFFFF)); ok {
					baseX, baseZ = x, z
				} else {
					deckUnplaced++
				}
			} else {
				deckUnplaced++
			}
		}
		if _, err := bits.read(1); err != nil { // jump: re-add after removal
			return err
		}
		width := 5
		if large {
			width = 8
		}
		dzBits, err := bits.read(width)
		if err != nil {
			return err
		}
		dxBits, err := bits.read(width)
		if err != nil {
			return err
		}
		direction, err := bits.read(3)
		if err != nil {
			return err
		}
		typeID, err := bits.read(16)
		if err != nil {
			return err
		}
		level := selfLevel
		if crossFloor {
			levelBits, err := bits.read(2)
			if err != nil {
				return err
			}
			level = int(levelBits)
		}
		if onDeck {
			level = DeckLevel
		}
		npcs[index] = &npcState{
			index:     index,
			typeID:    int(typeID),
			tile:      Tile{X: baseX + signedBits(int(dxBits), width), Z: baseZ + signedBits(int(dzBits), width), Level: level},
			direction: gameDirection[direction],
			onDeck:    onDeck,
		}
		next = append(next, index)
	}
	bits.alignToByte()
	blocksStart := bits.byteOffset()
	if blocksStart > syncLen {
		return errShort
	}
	br := &byteReader{data: payload[11+blocksStart : 11+syncLen]}
	for _, index := range updates {
		block, err := decodeNpcBlock(br)
		if err != nil {
			return err
		}
		update := npcPendingFor(pending, index)
		update.block = mergeNpcBlock(update.block, block)
	}
	if br.remaining() != 0 {
		return fmt.Errorf("session: npc info has %d trailing block bytes", br.remaining())
	}

	d.npcs = npcs
	d.npcOrder = next
	d.npcPending = pending
	d.stats.NpcFrames++
	d.stats.DeckNpcsUnplaced += deckUnplaced
	return nil
}

func signedBits(value, width int) int {
	if value >= 1<<(width-1) {
		return value - (1 << width)
	}
	return value
}

func npcPendingFor(pending map[int]*npcUpdate, index int) *npcUpdate {
	update := pending[index]
	if update == nil {
		update = &npcUpdate{}
		pending[index] = update
	}
	return update
}

// mergeNpcBlock folds a later frame's block into an unsent one,
// as mergeActorUpdate does for players.
func mergeNpcBlock(dst, src *npcBlock) *npcBlock {
	if dst == nil {
		return src
	}
	if src.forcedChat != nil {
		dst.forcedChat = src.forcedChat
	}
	if src.faceEntity != nil {
		dst.faceEntity = src.faceEntity
	}
	if src.faceTile != nil {
		dst.faceTile = src.faceTile
	}
	if src.faceAngle != nil {
		dst.faceAngle, dst.faceInstant = src.faceAngle, src.faceInstant
	}
	if src.animation != nil {
		dst.animation = src.animation
	}
	dst.hits = append(dst.hits, src.hits...)
	dst.headbars = append(dst.headbars, src.headbars...)
	dst.spotAnims = append(dst.spotAnims, src.spotAnims...)
	if src.tint != nil {
		dst.tint = src.tint
	}
	if src.exactMove != nil {
		dst.exactMove = src.exactMove
	}
	if src.hasHeadIcons {
		dst.headIcons, dst.hasHeadIcons = src.headIcons, true
	}
	if src.hasBaseAnims {
		dst.baseAnims, dst.hasBaseAnims = src.baseAnims, true
	}
	if src.transparency != nil {
		dst.transparency = src.transparency
	}
	if src.modelCustom != nil {
		dst.modelCustom = src.modelCustom
	}
	if src.typeCustom != nil {
		dst.typeCustom = src.typeCustom
	}
	return dst
}

// NPC update-block mask bits, as ActorBlocks.kt names them. The
// 0x80 and 0x4000 bits are mask framing, not fields.
const (
	npcMaskFaceEntity   = 0x08
	npcMaskAnimation    = 0x10
	npcMaskHit          = 0x20
	npcMaskForcedChat   = 0x40
	npcMaskTint         = 0x100
	npcMaskHeadIcons    = 0x200
	npcMaskExactMove    = 0x400
	npcMaskFaceTile     = 0x800
	npcMaskModelCustom  = 0x1000
	npcMaskBaseAnims    = 0x2000
	npcMaskTransparency = 0x8000
	npcMaskSpotAnim     = 0x20000
	npcMaskTypeCustom   = 0x40000
	npcMaskFaceAngle    = 0x80000

	npcMaskKnown = npcMaskFaceEntity | npcMaskAnimation | npcMaskHit |
		npcMaskForcedChat | npcMaskTint | npcMaskHeadIcons | npcMaskExactMove |
		npcMaskFaceTile | npcMaskModelCustom | npcMaskBaseAnims |
		npcMaskTransparency | npcMaskSpotAnim | npcMaskTypeCustom | npcMaskFaceAngle
)

// decodeNpcBlock reads one NPC update block in wire order, undoing
// the byte transforms (ActorBlocks.npc).
func decodeNpcBlock(r *byteReader) (*npcBlock, error) {
	block := &npcBlock{}
	mask, err := r.mask()
	if err != nil {
		return nil, err
	}
	if unknown := mask &^ npcMaskKnown &^ 0x4080; unknown != 0 {
		return nil, fmt.Errorf("session: npc update block has unknown mask bits %#x", unknown)
	}
	if mask&npcMaskFaceEntity != 0 {
		low, err := r.u16leA()
		if err != nil {
			return nil, err
		}
		high, err := r.u8a()
		if err != nil {
			return nil, err
		}
		target := (high << 16) | low
		if target == 0xFFFFFF {
			target = -1
		}
		block.faceEntity = &target
	}
	if mask&npcMaskHit != 0 {
		if err := decodeNpcHits(r, block); err != nil {
			return nil, err
		}
	}
	if mask&npcMaskForcedChat != 0 {
		text, err := r.str()
		if err != nil {
			return nil, err
		}
		block.forcedChat = &text
	}
	if mask&npcMaskTint != 0 {
		tint := &Tint{}
		if tint.StartCycle, err = r.u16a(); err != nil {
			return nil, err
		}
		if tint.EndCycle, err = r.u16a(); err != nil {
			return nil, err
		}
		if tint.Hue, err = r.u8c(); err != nil {
			return nil, err
		}
		if tint.Saturation, err = r.u8s(); err != nil {
			return nil, err
		}
		if tint.Lightness, err = r.u8c(); err != nil {
			return nil, err
		}
		if tint.Weight, err = r.u8s(); err != nil {
			return nil, err
		}
		block.tint = tint
	}
	if mask&npcMaskSpotAnim != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		for i := 0; i < count; i++ {
			slot, err := r.u8a()
			if err != nil {
				return nil, err
			}
			id, err := r.u16le()
			if err != nil {
				return nil, err
			}
			packed, err := r.intME()
			if err != nil {
				return nil, err
			}
			block.spotAnims = append(block.spotAnims, SpotAnim{
				Slot: slot, ID: noneAsMinusOne(id),
				Height: int(uint32(packed) >> 16), Delay: int(uint32(packed) & 0xFFFF),
			})
		}
	}
	if mask&npcMaskAnimation != 0 {
		id, err := r.u16()
		if err != nil {
			return nil, err
		}
		delay, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.animation = &Animation{ID: noneAsMinusOne(id), Delay: delay}
	}
	if mask&npcMaskHeadIcons != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.hasHeadIcons = true
		for i := 0; i < count; i++ {
			group, err := r.u16()
			if err != nil {
				return nil, err
			}
			index, err := r.u8()
			if err != nil {
				return nil, err
			}
			block.headIcons = append(block.headIcons, [2]int{group, index})
		}
	}
	if mask&npcMaskExactMove != 0 {
		move, err := decodeExactMove(r)
		if err != nil {
			return nil, err
		}
		block.exactMove = move
	}
	if mask&npcMaskFaceTile != 0 {
		x, err := r.u16()
		if err != nil {
			return nil, err
		}
		z, err := r.u16()
		if err != nil {
			return nil, err
		}
		block.faceTile = &[2]int{x, z}
	}
	if mask&npcMaskModelCustom != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.modelCustom = make([][2]int, 0, count)
		for i := 0; i < count; i++ {
			slot, err := r.u8()
			if err != nil {
				return nil, err
			}
			model, err := r.u16le()
			if err != nil {
				return nil, err
			}
			block.modelCustom = append(block.modelCustom, [2]int{slot, model})
		}
	}
	if mask&npcMaskBaseAnims != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.hasBaseAnims = true
		for i := 0; i < count; i++ {
			slot, err := r.u8()
			if err != nil {
				return nil, err
			}
			id, err := r.u16()
			if err != nil {
				return nil, err
			}
			block.baseAnims = append(block.baseAnims, [2]int{slot, noneAsMinusOne(id)})
		}
	}
	if mask&npcMaskTransparency != 0 {
		transparency := &npcTransparency{}
		if transparency.start, err = r.u16(); err != nil {
			return nil, err
		}
		if transparency.end, err = r.u16(); err != nil {
			return nil, err
		}
		from, err := r.u16()
		if err != nil {
			return nil, err
		}
		transparency.from = noneAsMinusOne(from)
		if transparency.to, err = r.u8(); err != nil {
			return nil, err
		}
		block.transparency = transparency
	}
	if mask&npcMaskTypeCustom != 0 {
		custom, err := decodeNpcTypeCustomisation(r)
		if err != nil {
			return nil, err
		}
		block.typeCustom = custom
	}
	if mask&npcMaskFaceAngle != 0 {
		angle, err := r.u16()
		if err != nil {
			return nil, err
		}
		instant, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.faceAngle = &angle
		block.faceInstant = instant != 0
	}
	return block, nil
}

// decodeNpcHits is decodeHits with the NPC count/fill transforms.
func decodeNpcHits(r *byteReader, block *npcBlock) error {
	hitCount, err := r.u8s()
	if err != nil {
		return err
	}
	for i := 0; i < hitCount; i++ {
		hitType, err := r.smart()
		if err != nil {
			return err
		}
		damage, err := r.smart()
		if err != nil {
			return err
		}
		delay, err := r.smart()
		if err != nil {
			return err
		}
		block.hits = append(block.hits, Hit{Type: hitType, Damage: damage, Delay: delay})
	}
	barCount, err := r.u8a()
	if err != nil {
		return err
	}
	for i := 0; i < barCount; i++ {
		id, err := r.smart()
		if err != nil {
			return err
		}
		duration, err := r.smart()
		if err != nil {
			return err
		}
		if duration == 32767 {
			block.headbars = append(block.headbars, Headbar{ID: id, Remove: true})
			continue
		}
		delay, err := r.smart()
		if err != nil {
			return err
		}
		fill, err := r.u8c()
		if err != nil {
			return err
		}
		endFill := fill
		if duration > 0 {
			if endFill, err = r.u8s(); err != nil {
				return err
			}
		}
		block.headbars = append(block.headbars, Headbar{
			ID: id, Duration: duration, Delay: delay, Fill: fill, EndFill: endFill,
		})
	}
	return nil
}

func decodeNpcTypeCustomisation(r *byteReader) (*npcTypeCustomisation, error) {
	flags, err := r.u8()
	if err != nil {
		return nil, err
	}
	custom := &npcTypeCustomisation{}
	if flags&1 != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		custom.models = make([]int, 0, count)
		for i := 0; i < count; i++ {
			model, err := r.u16()
			if err != nil {
				return nil, err
			}
			custom.models = append(custom.models, model)
		}
	}
	if flags&2 != 0 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		custom.recolours = make([][2]int, 0, count)
		for i := 0; i < count; i++ {
			from, err := r.u16()
			if err != nil {
				return nil, err
			}
			to, err := r.u16()
			if err != nil {
				return nil, err
			}
			custom.recolours = append(custom.recolours, [2]int{from, to})
		}
	}
	if flags&4 != 0 {
		name, err := r.str()
		if err != nil {
			return nil, err
		}
		custom.name = &name
	}
	if flags&8 != 0 {
		level, err := r.u16()
		if err != nil {
			return nil, err
		}
		custom.combatLevel = &level
	}
	return custom, nil
}

// maxShownNpcs is the count byte's cap on the high-resolution list.
const maxShownNpcs = 255

// encodeNpcInfo diffs tracked NPCs against the client's list and
// writes the count, high-resolution entries, adds, the
// extended-info terminator (only when blocks follow) and the
// blocks in encounter order.
func (d *DownSync) encodeNpcInfo(self Tile) (Message, error) {
	// Desired shown set: tracked NPCs on the observer's plane.
	desired := make(map[int]bool)
	for index, npc := range d.npcs {
		if npc.tile.Level == self.Level {
			desired[index] = true
		}
	}

	type entry struct {
		index  int
		remove bool
		readd  bool // remove here, add again below
	}
	var entries []entry
	var adds []int
	nextClient := make(map[int]clientNpc)
	var nextOrder []int
	ext := make(map[int][]byte)
	var extOrder []int
	extFor := func(index int, transformTo int) []byte {
		if encoded, ok := ext[index]; ok {
			return encoded
		}
		var block *npcBlock
		if update := d.npcPending[index]; update != nil {
			block = update.block
		}
		encoded := d.npcExtendedInfo(block, transformTo)
		ext[index] = encoded
		return encoded
	}

	shown := 0
	for _, index := range d.clientNpcs {
		before := d.clientNpc[index]
		npc := d.npcs[index]
		if npc == nil || !desired[index] {
			entries = append(entries, entry{index: index, remove: true})
			continue
		}
		dx, dz := npc.tile.X-before.tile.X, npc.tile.Z-before.tile.Z
		steppable := dx >= -2 && dx <= 2 && dz >= -2 && dz <= 2 && npc.tile.Level == before.tile.Level
		if !steppable {
			// A jump (or plane change within the shown set): remove
			// and re-add, as a teleport is encoded.
			entries = append(entries, entry{index: index, remove: true, readd: true})
			adds = append(adds, index)
			continue
		}
		entries = append(entries, entry{index: index})
		nextClient[index] = clientNpc{typeID: npc.typeID, tile: npc.tile}
		nextOrder = append(nextOrder, index)
		shown++
	}
	// Adds: desired NPCs not kept above, in TSPS order, then any
	// re-adds already queued. Cap and delta range defer the rest.
	queued := make(map[int]bool)
	for _, index := range adds {
		queued[index] = true
	}
	for _, index := range d.npcOrder {
		if desired[index] && !queued[index] {
			if _, kept := nextClient[index]; !kept {
				adds = append(adds, index)
				queued[index] = true
			}
		}
	}
	var finalAdds []int
	for _, index := range adds {
		npc := d.npcs[index]
		dx, dz := npc.tile.X-self.X, npc.tile.Z-self.Z
		if shown+len(finalAdds) >= maxShownNpcs || dx < -128 || dx > 127 || dz < -128 || dz > 127 {
			d.stats.NpcsDeferred++
			// A deferred re-add was already removed above; its
			// pending block stays for the retry.
			continue
		}
		finalAdds = append(finalAdds, index)
		nextClient[index] = clientNpc{typeID: npc.typeID, tile: npc.tile}
		nextOrder = append(nextOrder, index)
	}

	bits := protocol.NewBitWriter()
	bits.WriteBits(uint32(len(d.clientNpcs)), 8)
	for _, e := range entries {
		if e.remove {
			bits.WriteBits(1, 1)
			bits.WriteBits(3, 2)
			continue
		}
		before := d.clientNpc[e.index]
		npc := d.npcs[e.index]
		transformTo := -1
		if npc.typeID != before.typeID {
			transformTo = npc.typeID
		}
		encoded := extFor(e.index, transformTo)
		dx, dz := npc.tile.X-before.tile.X, npc.tile.Z-before.tile.Z
		crawl := d.npcPending[e.index] != nil && d.npcPending[e.index].crawl
		switch {
		case dx == 0 && dz == 0:
			if encoded == nil {
				bits.WriteBits(0, 1)
			} else {
				bits.WriteBits(1, 1)
				bits.WriteBits(0, 2)
				extOrder = append(extOrder, e.index)
			}
		case maxAbs(dx, dz) == 1 && !crawl:
			bits.WriteBits(1, 1)
			bits.WriteBits(1, 2)
			bits.WriteBits(uint32(gameStepDirection(dx, dz)), 3)
			bits.WriteBits(boolBit(encoded != nil), 1)
			if encoded != nil {
				extOrder = append(extOrder, e.index)
			}
		default:
			// Run (two steps) or crawl (one step at half speed).
			bits.WriteBits(1, 1)
			bits.WriteBits(2, 2)
			if crawl && maxAbs(dx, dz) == 1 {
				bits.WriteBits(0, 1)
				bits.WriteBits(uint32(gameStepDirection(dx, dz)), 3)
			} else {
				bits.WriteBits(1, 1)
				sx, sz := clampStep(dx), clampStep(dz)
				bits.WriteBits(uint32(gameStepDirection(sx, sz)), 3)
				bits.WriteBits(uint32(gameStepDirection(dx-sx, dz-sz)), 3)
			}
			bits.WriteBits(boolBit(encoded != nil), 1)
			if encoded != nil {
				extOrder = append(extOrder, e.index)
			}
		}
	}
	const width = 8 // NPC_INFO_LARGE_V6 add deltas, always (above)
	name := "NPC_INFO_LARGE_V6"
	for _, index := range finalAdds {
		npc := d.npcs[index]
		encoded := extFor(index, -1)
		bits.WriteBits(uint32(index), 16)
		bits.WriteBits(uint32((npc.tile.X-self.X)&((1<<width)-1)), width)
		bits.WriteBits(uint32(npc.direction), 3)
		bits.WriteBits(boolBit(encoded != nil), 1)
		code, typeBits := npcTypeCode(npc.typeID)
		bits.WriteBits(uint32(code), 2)
		bits.WriteBits(uint32(npc.typeID), typeBits)
		bits.WriteBits(0, 1) // no spawn cycle
		bits.WriteBits(1, 1) // jump: fresh adds and teleports alike
		bits.WriteBits(uint32((npc.tile.Z-self.Z)&((1<<width)-1)), width)
		if encoded != nil {
			extOrder = append(extOrder, index)
		}
	}
	if len(extOrder) > 0 {
		bits.WriteBits(0xFFFF, 16)
	}
	bits.AlignToByte()
	payload := bits.Bytes()
	for _, index := range extOrder {
		payload = append(payload, ext[index]...)
	}

	d.clientNpcs = nextOrder
	d.clientNpc = nextClient
	d.stats.NpcsAdded += len(finalAdds)
	// Pending blocks are consumed for shown NPCs; a deferred or
	// off-plane NPC keeps its block for when it is shown, except
	// one-shot fields would be stale — TSPS resends stateful ones
	// (head icons, base animations) on change only, so keeping is
	// the safer side.
	for index := range d.npcPending {
		if _, shownNow := nextClient[index]; shownNow {
			delete(d.npcPending, index)
		}
	}
	return Message{Name: name, Payload: payload}, nil
}

func boolBit(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func maxAbs(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	if a > b {
		return a
	}
	return b
}

func clampStep(v int) int {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

// gameStepDirection is the game direction code for a one-tile step.
func gameStepDirection(dx, dz int) int {
	for tsps, dir := range walkDX {
		if dir == dx && walkDZ[tsps] == dz {
			return gameDirection[tsps]
		}
	}
	return 0
}

// npcTypeCode picks the variable-width type form: a two-bit code
// selecting 12, 14, 17 or 24 bits.
func npcTypeCode(typeID int) (code, bits int) {
	for code, bits := range []int{12, 14, 17, 24} {
		if typeID < 1<<bits {
			return code, bits
		}
	}
	return 3, 24
}

// npcExtendedInfo builds one NPC's extended-info bytes in desktop
// write order (EntityMirror.applyNpc's mapping): head icons,
// spotanims, hitmarks, sequence, transparency, headbars, say, name
// change, face, tinting, transformation, exact move, base
// animations, combat-level change. Body/model customisation is
// dropped for want of the cache (counted). transformTo >= 0 adds a
// transformation to that type.
func (d *DownSync) npcExtendedInfo(block *npcBlock, transformTo int) []byte {
	var blocks []extBlock
	add := func(mask int, data []byte) { blocks = append(blocks, extBlock{mask, data}) }
	if block == nil {
		block = &npcBlock{}
	}
	if block.hasHeadIcons {
		// Reset all eight slots, then set the listed ones, as
		// applyNpc does: the flag byte covers every slot.
		var w extWriter
		w.p1c(0xFF)
		for slot := 0; slot < 8; slot++ {
			group, index := -1, -1
			if slot < len(block.headIcons) {
				group, index = block.headIcons[slot][0], block.headIcons[slot][1]
			}
			w.smartNull2or4(group)
			w.smartNull1or2(index)
		}
		add(npcExtHeadIcons, w)
	}
	if len(block.spotAnims) > 0 {
		add(npcExtSpotAnim, spotAnimBlock(false, block.spotAnims))
	}
	if len(block.hits) > 0 {
		add(npcExtHitmarks, hitmarkBlock(false, block.hits))
	}
	if anim := block.animation; anim != nil {
		var w extWriter
		w.p2(anim.ID)
		w.p1(anim.Delay)
		add(npcExtSequence, w)
	}
	if transparency := block.transparency; transparency != nil {
		var w extWriter
		w.p2a(transparency.start)
		w.p2a(transparency.end)
		from := transparency.from
		if from < 0 {
			from = 0
		}
		w.p1a(from)
		w.p1a(transparency.to)
		if transparency.from >= 0 {
			w.p1c(1)
		} else {
			w.p1c(0)
		}
		add(npcExtTransparency, w)
	}
	if len(block.headbars) > 0 {
		add(npcExtHeadbars, headbarBlock(false, block.headbars))
	}
	if block.forcedChat != nil {
		var w extWriter
		w.str(*block.forcedChat)
		add(npcExtSay, w)
	}
	if custom := block.typeCustom; custom != nil {
		if custom.isReset() {
			var w extWriter
			w.str("")
			add(npcExtNameChange, w)
		} else if custom.name != nil {
			var w extWriter
			w.str(*custom.name)
			add(npcExtNameChange, w)
		}
		if custom.models != nil || custom.recolours != nil {
			d.stats.DroppedBodyCustomisations++
		}
	}
	if block.modelCustom != nil {
		d.stats.DroppedModelCustomisations++
	}
	// Face precedence follows applyNpc's application order: entity,
	// then tile, then angle; the last one wins the single block.
	switch {
	case block.faceAngle != nil:
		add(npcExtFace, faceBlock(false, 2, 0, block.faceInstant, 0, 0, *block.faceAngle, 0, 0))
	case block.faceTile != nil:
		add(npcExtFace, faceBlock(false, 1, 0, false, 0, 0, 0, block.faceTile[0], block.faceTile[1]))
	case block.faceEntity != nil:
		add(npcExtFace, faceEntityBlock(false, *block.faceEntity))
	}
	if tint := block.tint; tint != nil {
		var w extWriter
		w.p2a(tint.StartCycle)
		w.p2(tint.EndCycle)
		w.p1c(tint.Hue)
		w.p1s(tint.Saturation)
		w.p1c(tint.Lightness)
		w.p1s(tint.Weight)
		add(npcExtTinting, w)
	}
	if transformTo >= 0 {
		var w extWriter
		w.p2a(transformTo)
		add(npcExtTransformation, w)
	}
	if move := block.exactMove; move != nil {
		var w extWriter
		w.p1s(move.StartDX)
		w.p1(move.StartDZ)
		w.p1c(move.EndDX)
		w.p1s(move.EndDZ)
		w.p2le(move.StartCycle)
		w.p2(move.EndCycle)
		w.p2(move.Direction)
		add(npcExtExactMove, w)
	}
	if block.hasBaseAnims {
		// TSPS slots: 0 idle (ready), 1 walk, 2 turn left, 3 turn
		// right. The OSRS form is an overrides bitmask int followed
		// by each set animation in bit order; an empty set resets.
		bySlot := make(map[int]int)
		for _, pair := range block.baseAnims {
			bySlot[pair[0]] = pair[1]
		}
		type animField struct {
			bit   int
			slot  int
			write func(w *extWriter, id int)
		}
		fields := []animField{
			{1, 2, func(w *extWriter, id int) { w.p2lea(id) }},     // turn left
			{2, 3, func(w *extWriter, id int) { w.p2le(id) }},      // turn right
			{4, 1, func(w *extWriter, id int) { w.p2a(id) }},       // walk
			{16384, 0, func(w *extWriter, id int) { w.p2lea(id) }}, // ready
		}
		overrides := 0
		for _, field := range fields {
			if _, ok := bySlot[field.slot]; ok {
				overrides |= field.bit
			}
		}
		var w extWriter
		w.p4(overrides)
		for _, field := range fields {
			if id, ok := bySlot[field.slot]; ok {
				field.write(&w, id)
			}
		}
		add(npcExtBaseAnims, w)
	}
	if custom := block.typeCustom; custom != nil {
		if custom.isReset() {
			var w extWriter
			w.p4alt2(-1)
			add(npcExtLevelChange, w)
		} else if custom.combatLevel != nil {
			var w extWriter
			w.p4alt2(*custom.combatLevel)
			add(npcExtLevelChange, w)
		}
	}
	return frameExtBlocks(false, blocks)
}
