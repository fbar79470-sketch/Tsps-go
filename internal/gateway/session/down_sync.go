package session

import (
	"encoding/binary"
	"fmt"

	"osrs-go-server/internal/protocol"
)

// Full player/NPC sync translation (Phase 157 G4 slice C): every
// player TSPS shows this session in OSRS PLAYER_INFO (not just self,
// as sync.go's SelfSync does) and every NPC in NPC_INFO_SMALL_V6 /
// NPC_INFO_LARGE_V6, preceded by SET_NPC_UPDATE_ORIGIN each tick, in
// the Kotlin gateway's tick order (GatewaySession.endTick: player
// info, npc origin, npc info).
//
// Spec, transcribed as wire facts (no source copied):
//   - TSPS side: down/PlayerSync.kt, down/NpcSync.kt and
//     down/ActorBlocks.kt in the Kotlin gateway, cross-checked
//     against this repo's own server encoders in internal/protocol
//     (EncodePlayerSync / EncodeNpcSync and their update blocks).
//     The player bit stream decoder reuses mirror.go's per-index
//     syncState and block decoder, but retains every index instead
//     of self only; NPC state is tracked in down_sync_mirror.go.
//   - OSRS side: the rev-242 wire forms the Kotlin gateway gets from
//     rsprot (session/EntityWorld.kt wiring the desktop extended
//     info writers, session/EntityMirror.kt applying blocks as
//     avatar extended info). Mask bits, block write order and field
//     transforms were recovered from the encoder classes in the
//     local rsprot jars the same way sync.go recovered the self-only
//     layouts, and the NPC low-resolution add form from its desktop
//     resolution-change encoder (index, dx, direction, extended
//     flag, variable-width type, spawn-cycle flag, jump bit, dz).
//
// The encoder is a client-state diff, like rsprot's info protocols:
// it remembers what the client was last told (high/low resolution,
// tile, low-resolution region, appearance sent) and each EncodeTick
// emits the four PLAYER_INFO passes and the NPC high-resolution list
// plus adds that move the client to the tracked TSPS state. TSPS
// decides visibility; no range culling is added (the Kotlin gateway
// likewise disables rsprot's, COVERAGE.md PLAYER_SYNC/NPC_INFO rows),
// except NPCs on another plane than the observer are held back, as
// rsprot's zone search never offers them to this observer, and the
// NPC list is capped at the 255 the count byte holds.
//
// Known gaps, named honestly:
//   - Boats/world entities: a player added with a world-view id is
//     shown in the main world at its deck tile (level lifted via
//     OnDeck); deck NPCs need the DeckBase hook for their absolute
//     tile and are otherwise placed root-relative. WORLDENTITY_INFO
//     is a later slice.
//   - Appearance worn-slot hiding by cache wearpos2/wearpos3 (a full
//     helm hiding hair) needs the obj cache; not applied, as in
//     sync.go.
//   - NPC body/model customisation needs the NPC type's model list
//     and recolour sources from the cache; those blocks are decoded
//     and dropped (counted in Stats), while the name/combat-level
//     halves of a type customisation are sent.
//   - Public chat needs the cache Huffman table; QueueChat only
//     encodes when Options.Huffman is supplied, otherwise the chat
//     block is dropped (counted) and the forced-chat say copy, if
//     any, is still sent.
//   - Freeze, player transparency, NPC visible-ops and head
//     customisation have no TSPS source and are never sent.

// DownSyncOptions supplies the session facts the translator cannot
// derive from the sync packets. All fields are optional.
type DownSyncOptions struct {
	// OnDeck reports whether a tile is on a boat's deck, where OSRS
	// puts actors on DeckLevel and TSPS on level 0 (EntityMirror's
	// onDeck in the Kotlin gateway).
	OnDeck func(x, z int) bool
	// Huffman encodes public-chat text with the cache Huffman table
	// (gwcrypto.Huffman.Encode satisfies this). Nil drops chat
	// blocks; see the package gaps above.
	Huffman func(text string) ([]byte, error)
	// DeckBase returns the south-west tile of a boat deck by its
	// world-entity index, for NPCs added on a deck (NpcSync's
	// deckBase in the Kotlin gateway).
	DeckBase func(worldView int) (x, z int, ok bool)
}

// DownSyncStats counts what the translator did and dropped, for the
// session's diagnostics. It only grows.
type DownSyncStats struct {
	PlayerFrames int
	NpcFrames    int
	PlayersAdded int // low-to-high transitions sent
	NpcsAdded    int
	// DroppedBodyCustomisations / DroppedModelCustomisations count
	// NPC customisation blocks with no cache to resolve them.
	DroppedBodyCustomisations  int
	DroppedModelCustomisations int
	// ChatDroppedNoHuffman counts queued public chat that could not
	// be encoded for want of Options.Huffman.
	ChatDroppedNoHuffman int
	// DeckNpcsUnplaced counts deck NPC adds decoded without a
	// DeckBase hook, so placed root-relative.
	DeckNpcsUnplaced int
	// NpcsDeferred counts tick-adds held back because the NPC was
	// beyond the large form's 127-tile delta or past the 255 cap;
	// they are retried next tick.
	NpcsDeferred int
	// WorldViewPlayers counts player adds carrying a world-view id
	// (boat decks), shown in the main world for now.
	WorldViewPlayers int
}

// clientPlayer is what the OSRS client was last told about one
// player index: high resolution at tile, or low resolution in
// region (the packed level/region form mirror.go's decoder uses).
type clientPlayer struct {
	high           bool
	tile           Tile
	region         int
	appearanceSent bool
}

// DownSync is the full-sync translator for one session. Feed it the
// TSPS PLAYER_SYNC (20) and NPC_INFO (21) packets with ApplyPacket
// as they arrive, then call EncodeTick once per tick for the OSRS
// messages in wire order. It is not safe for concurrent use; like
// the Kotlin session, everything for one player runs on one
// goroutine.
type DownSync struct {
	opts  DownSyncOptions
	stats DownSyncStats

	selfIndex int
	entered   bool
	// sceneBase is the client scene's south-west tile, for
	// SET_NPC_UPDATE_ORIGIN. It follows the PLAYER_SYNC header base
	// until SetSceneBase overrides it (a gateway-sent rebuild the
	// TSPS header does not know about).
	sceneBaseX, sceneBaseZ int
	sceneBaseSet           bool

	// TSPS player state, decoded for every index.
	sync        syncState
	pending     map[int]*SelfUpdate
	appearances map[int]*Appearance
	appearanceD map[int]bool
	chat        map[int]PublicChat

	// Client player state and the stationary-flag alternation.
	client [MaxPlayers]clientPlayer
	flags  [MaxPlayers]byte

	// NPC state lives in down_sync_mirror.go.
	npcs       map[int]*npcState
	npcOrder   []int
	npcPending map[int]*npcUpdate
	clientNpcs []int
	clientNpc  map[int]clientNpc
}

// NewDownSync builds a translator. Seed the handshake identity with
// SeedHandshake before the first PLAYER_SYNC so the first
// PLAYER_INFO carries the self appearance.
func NewDownSync(opts DownSyncOptions) *DownSync {
	d := &DownSync{
		opts:        opts,
		pending:     make(map[int]*SelfUpdate),
		appearances: make(map[int]*Appearance),
		appearanceD: make(map[int]bool),
		chat:        make(map[int]PublicChat),
		npcs:        make(map[int]*npcState),
		npcPending:  make(map[int]*npcUpdate),
		clientNpc:   make(map[int]clientNpc),
	}
	d.sync.localIndex = -1
	return d
}

// SeedHandshake records the local player's index, name and short
// handshake appearance (gender, colours, identkits in identkit-slot
// order, equipment in worn-slot order), as EntityMirror's seeding
// does. The appearance is sent on the first PLAYER_INFO and
// replaced by the first full appearance block TSPS sends.
func (d *DownSync) SeedHandshake(index int, name string, gender int, colours, kits, equipment []int) {
	d.selfIndex = index
	a := newAppearance(AppearanceHandshake)
	a.Gender = gender
	a.Name = name
	a.Colours = append([]int(nil), colours...)
	for slot, kit := range kits {
		if slot < len(a.IdentKits) {
			a.IdentKits[slot] = kit
		}
	}
	a.Equipment = append([]int(nil), equipment...)
	d.appearances[index] = a
	d.appearanceD[index] = true
}

// SetSceneBase overrides the scene south-west tile used for
// SET_NPC_UPDATE_ORIGIN, for a rebuild the gateway sent itself
// (the follow rule) that the PLAYER_SYNC header base does not
// reflect. It sticks until called again.
func (d *DownSync) SetSceneBase(x, z int) {
	d.sceneBaseX, d.sceneBaseZ = x, z
	d.sceneBaseSet = true
}

// QueueChat queues one public-chat line for the speaker's next
// PLAYER_INFO chat block (EntityMirror.queueChat in the Kotlin
// gateway). The forced-chat say copy of the same line is
// suppressed, as there. Encoding needs Options.Huffman.
func (d *DownSync) QueueChat(index int, chat PublicChat) {
	if c := chat.clone(); c != nil {
		d.chat[index] = *c
	}
}

// Entered reports whether the first PLAYER_SYNC has been applied,
// so EncodeTick has a self tile to encode from.
func (d *DownSync) Entered() bool { return d.entered }

// SelfTile is the local player's current tile as the client is
// shown it (exact-move end tile, deck level lifted), once entered.
func (d *DownSync) SelfTile() (Tile, bool) {
	if !d.entered {
		return Tile{}, false
	}
	return d.shownTile(d.selfIndex), true
}

// Stats returns the translator's counters.
func (d *DownSync) Stats() DownSyncStats { return d.stats }

// ApplyPacket consumes one TSPS server packet. It handles
// PLAYER_SYNC and NPC_INFO and reports handled=false for everything
// else, so the session can route the packet to the mirror or other
// translators as well. A malformed sync packet is an error and
// leaves the tracked state unchanged.
func (d *DownSync) ApplyPacket(packet protocol.Packet) (bool, error) {
	switch packet.Opcode {
	case protocol.ServerPlayerSync:
		return true, d.applyPlayerSync(packet.Payload)
	case protocol.ServerNpcInfo:
		return true, d.applyNpcInfo(packet.Payload)
	default:
		return false, nil
	}
}

// shownTile is a tracked player's tile as the client sees it: the
// exact-move end tile the decoder already placed them on, with the
// deck level lift.
func (d *DownSync) shownTile(index int) Tile {
	tile := Tile{X: d.sync.x[index], Z: d.sync.z[index], Level: d.sync.level[index]}
	if d.opts.OnDeck != nil && d.opts.OnDeck(tile.X, tile.Z) {
		tile.Level = DeckLevel
	}
	return tile
}

// applyPlayerSync decodes one PLAYER_SYNC frame for every index,
// retaining tiles, regions, update blocks and appearances. It is
// mirror.go's applyPlayerSync with the self-only retention lifted;
// the bit-stream walk is PlayerSync.kt's four passes.
func (d *DownSync) applyPlayerSync(payload []byte) error {
	if len(payload) < 12 {
		return fmt.Errorf("session: player sync payload is %d bytes, want at least 12", len(payload))
	}
	baseX := int(binary.BigEndian.Uint16(payload[0:2]))
	baseZ := int(binary.BigEndian.Uint16(payload[2:4]))
	localIndex := int(binary.BigEndian.Uint16(payload[4:6]))
	syncLen := int(binary.BigEndian.Uint16(payload[10:12]))
	if 12+syncLen > len(payload) {
		return fmt.Errorf("session: player sync length %d overruns %d-byte payload", syncLen, len(payload))
	}
	if localIndex < 1 || localIndex >= MaxPlayers {
		return fmt.Errorf("session: player sync local index %d out of range", localIndex)
	}
	if d.sync.localIndex != -1 && d.sync.localIndex != localIndex {
		return fmt.Errorf("session: player sync local index changed %d to %d", d.sync.localIndex, localIndex)
	}

	st := d.sync
	if st.localIndex == -1 {
		st.localIndex = localIndex
		st.active[localIndex] = true
	}
	var players, empty []int
	for i := 1; i < MaxPlayers; i++ {
		if st.active[i] {
			players = append(players, i)
		} else {
			empty = append(empty, i)
		}
	}
	bits := &bitReader{data: payload[12 : 12+syncLen]}
	var updates []int
	worldViewAdds := 0

	var readExternal func(index int) (bool, error)
	readExternal = func(index int) (bool, error) {
		packed0 := st.regions[index]
		level0 := (packed0 >> 28) & 3
		regionX0 := (packed0 >> 14) & 0xFF
		regionZ0 := packed0 & 0xFF
		kind, err := bits.read(2)
		if err != nil {
			return false, err
		}
		switch kind {
		case 0:
			regionChanged, err := bits.read(1)
			if err != nil {
				return false, err
			}
			if regionChanged == 1 {
				if _, err := readExternal(index); err != nil {
					return false, err
				}
			}
			packed := st.regions[index]
			localX, err := bits.read(13)
			if err != nil {
				return false, err
			}
			localZ, err := bits.read(13)
			if err != nil {
				return false, err
			}
			hasWorldView, err := bits.read(1)
			if err != nil {
				return false, err
			}
			if hasWorldView == 1 {
				if _, err := bits.read(16); err != nil {
					return false, err
				}
				worldViewAdds++
			}
			hasUpdate, err := bits.read(1)
			if err != nil {
				return false, err
			}
			if hasUpdate == 1 {
				updates = append(updates, index)
			}
			st.x[index] = (((packed >> 14) & 0xFF) << 13) | int(localX)
			st.z[index] = ((packed & 0xFF) << 13) | int(localZ)
			st.level[index] = (packed >> 28) & 3
			st.active[index] = true
			return true, nil
		case 1:
			delta, err := bits.read(2)
			if err != nil {
				return false, err
			}
			st.regions[index] = (((level0 + int(delta)) & 3) << 28) | (packed0 & 0x0FFFFFFF)
		case 2:
			packed, err := bits.read(5)
			if err != nil {
				return false, err
			}
			direction := int(packed) & 7
			newLevel := (level0 + ((int(packed) >> 3) & 3)) & 3
			regionX := (regionX0 + walkDX[direction]) & 0xFF
			regionZ := (regionZ0 + walkDZ[direction]) & 0xFF
			st.regions[index] = (newLevel << 28) | (regionX << 14) | regionZ
		default:
			packed, err := bits.read(18)
			if err != nil {
				return false, err
			}
			newLevel := (level0 + ((int(packed) >> 16) & 3)) & 3
			regionX := (regionX0 + ((int(packed) >> 8) & 0xFF)) & 0xFF
			regionZ := (regionZ0 + (int(packed) & 0xFF)) & 0xFF
			st.regions[index] = (newLevel << 28) | (regionX << 14) | regionZ
		}
		return false, nil
	}

	readActive := func(index int) error {
		needsUpdate, err := bits.read(1)
		if err != nil {
			return err
		}
		if needsUpdate == 1 {
			updates = append(updates, index)
		}
		kind, err := bits.read(2)
		if err != nil {
			return err
		}
		switch kind {
		case 0:
			if needsUpdate == 1 || index == localIndex {
				return nil
			}
			st.regions[index] = (st.level[index] << 28) |
				(((st.x[index] >> 13) & 0xFF) << 14) | ((st.z[index] >> 13) & 0xFF)
			st.active[index] = false
			readd, err := bits.read(1)
			if err != nil {
				return err
			}
			if readd == 1 {
				_, err := readExternal(index)
				return err
			}
		case 1:
			direction, err := bits.read(3)
			if err != nil {
				return err
			}
			st.x[index] += walkDX[direction]
			st.z[index] += walkDZ[direction]
		case 2:
			code, err := bits.read(4)
			if err != nil {
				return err
			}
			st.x[index] += runDX[code]
			st.z[index] += runDZ[code]
		default:
			large, err := bits.read(1)
			if err != nil {
				return err
			}
			if large == 0 {
				packed, err := bits.read(12)
				if err != nil {
					return err
				}
				st.x[index] += signed5((int(packed) >> 5) & 0x1F)
				st.z[index] += signed5(int(packed) & 0x1F)
				st.level[index] = (st.level[index] + ((int(packed) >> 10) & 3)) & 3
			} else {
				packed, err := bits.read(30)
				if err != nil {
					return err
				}
				st.x[index] = (st.x[index] + ((int(packed) >> 14) & 0x3FFF)) & 0x3FFF
				st.z[index] = (st.z[index] + (int(packed) & 0x3FFF)) & 0x3FFF
				st.level[index] = (st.level[index] + ((int(packed) >> 28) & 3)) & 3
			}
		}
		return nil
	}

	pass := func(indices []int, wantBit0 uint8, external bool) error {
		skip := 0
		for _, i := range indices {
			if st.flags[i]&1 != wantBit0 {
				continue
			}
			if skip > 0 {
				skip--
				st.flags[i] |= 2
				continue
			}
			bit, err := bits.read(1)
			if err != nil {
				return err
			}
			if bit == 0 {
				skip, err = readSkip(bits)
				if err != nil {
					return err
				}
				st.flags[i] |= 2
			} else if external {
				added, err := readExternal(i)
				if err != nil {
					return err
				}
				if added {
					st.flags[i] |= 2
				}
			} else if err := readActive(i); err != nil {
				return err
			}
		}
		if skip != 0 {
			return fmt.Errorf("session: player sync skip count left at %d", skip)
		}
		return nil
	}
	for _, p := range []struct {
		indices  []int
		wantBit0 uint8
		external bool
	}{
		{players, 0, false}, {players, 1, false}, {empty, 1, true}, {empty, 0, true},
	} {
		if err := pass(p.indices, p.wantBit0, p.external); err != nil {
			return err
		}
		bits.alignToByte()
	}
	for i := 1; i < MaxPlayers; i++ {
		st.flags[i] >>= 1
	}

	blocksStart := bits.byteOffset()
	if blocksStart > syncLen {
		return errShort
	}
	br := &byteReader{data: payload[12+blocksStart : 12+syncLen]}
	blocks := make(map[int]*SelfUpdate, len(updates))
	for _, index := range updates {
		block, err := decodePlayerBlock(br)
		if err != nil {
			return err
		}
		if block.ExactMove != nil && st.active[index] {
			// TSPS counts the next frame's deltas from the glide's
			// end tile, and OSRS places the player there as the
			// move starts (EntityMirror.applyPlayers).
			st.x[index] += block.ExactMove.EndDX
			st.z[index] += block.ExactMove.EndDZ
		}
		blocks[index] = block
	}
	if br.remaining() != 0 {
		return fmt.Errorf("session: player sync has %d trailing block bytes", br.remaining())
	}
	// The fine-position trailer has no OSRS form; it is not read.

	// Commit.
	first := !d.entered
	d.sync = st
	d.selfIndex = localIndex
	d.entered = true
	d.stats.PlayerFrames++
	d.stats.WorldViewPlayers += worldViewAdds
	if !d.sceneBaseSet {
		d.sceneBaseX, d.sceneBaseZ = baseX, baseZ
	}
	if first {
		// REBUILD_LOGIN's GPI block already placed the local player
		// high-resolution on this tile and every other index
		// low-resolution at region zero.
		d.client[localIndex] = clientPlayer{high: true, tile: d.shownTile(localIndex)}
	}
	for index, block := range blocks {
		if block.Appearance != nil {
			d.appearances[index] = block.Appearance
			d.appearanceD[index] = true
		}
		d.pending[index] = mergeActorUpdate(d.pending[index], block)
	}
	return nil
}

// mergeActorUpdate folds a later frame's block into an unsent one
// (two sync packets before one EncodeTick): list fields append,
// scalar fields take the later value.
func mergeActorUpdate(dst, src *SelfUpdate) *SelfUpdate {
	if dst == nil {
		return src
	}
	if src.ForcedChat != nil {
		dst.ForcedChat = src.ForcedChat
	}
	if src.FaceDirection != nil {
		dst.FaceDirection = src.FaceDirection
	}
	if src.FaceEntity != nil {
		dst.FaceEntity = src.FaceEntity
	}
	if src.Animation != nil {
		dst.Animation = src.Animation
	}
	dst.Hits = append(dst.Hits, src.Hits...)
	dst.Headbars = append(dst.Headbars, src.Headbars...)
	dst.SpotAnims = append(dst.SpotAnims, src.SpotAnims...)
	if src.Tint != nil {
		dst.Tint = src.Tint
	}
	if src.ExactMove != nil {
		dst.ExactMove = src.ExactMove
	}
	if src.Appearance != nil {
		dst.Appearance = src.Appearance
	}
	if src.MovementType != nil {
		dst.MovementType = src.MovementType
	}
	if src.TemporaryMoveSpeed != nil {
		dst.TemporaryMoveSpeed = src.TemporaryMoveSpeed
	}
	dst.ResetPath = dst.ResetPath || src.ResetPath
	return dst
}

// EncodeTick builds this tick's OSRS sync messages in the Kotlin
// gateway's endTick wire order: SET_ACTIVE_WORLD_V2 (root),
// WORLDENTITY_INFO_V7, SET_ACTIVE_WORLD_V2 (root again),
// PLAYER_INFO, SET_NPC_UPDATE_ORIGIN, NPC_INFO_SMALL_V6 or
// NPC_INFO_LARGE_V6. (Zone updates slot between the second
// SET_ACTIVE_WORLD and PLAYER_INFO; the glue inserts them there.)
// Before the first PLAYER_SYNC it returns nothing. Pending update
// blocks and queued chat are consumed.
//
// The active-world/worldentity trio was missing entirely: the
// Kotlin gateway queues root.activeWorld, root.worldEntityInfo and
// root.activeWorld again every tick, and the rev-242 client drops
// the connection a few ticks after login without them (live:
// login ok, entered game, client EOF 1.6-2.4 s later showing
// "Unexpected server response", after the REBUILD/varp/interface
// fixes each moved the disconnect later). Payloads are rsprot's:
// SetActiveWorldV2 root is p2(0) + p1(activeLevel); the empty
// WORLDENTITY_INFO_V7 (no world entities shown) is a single zero
// byte, verified by running rsprot's InfoProtocols with an
// allocated observer and no avatars. Boat world entities are
// still not mirrored (see the gap note above), so the info stays
// empty even on a deck.
func (d *DownSync) EncodeTick() ([]Message, error) {
	if !d.entered {
		return nil, nil
	}
	playerInfo, err := d.encodePlayerInfo()
	if err != nil {
		return nil, err
	}
	self := d.shownTile(d.selfIndex)
	activeWorld := Message{
		Name:    "SET_ACTIVE_WORLD_V2",
		Payload: []byte{0, 0, byte(self.Level)},
	}
	worldEntityInfo := Message{
		Name:    "WORLDENTITY_INFO_V7",
		Payload: []byte{0},
	}
	origin := Message{
		Name:    "SET_NPC_UPDATE_ORIGIN",
		Payload: []byte{byte(self.X - d.sceneBaseX), byte(self.Z - d.sceneBaseZ)},
	}
	npcInfo, err := d.encodeNpcInfo(self)
	if err != nil {
		return nil, err
	}
	return []Message{activeWorld, worldEntityInfo, activeWorld, playerInfo, origin, npcInfo}, nil
}

// regionOf packs a tile's low-resolution position as the GPI init
// block and the external passes carry it.
func regionOf(tile Tile) int {
	return (tile.Level << 28) | (((tile.X >> 13) & 0xFF) << 14) | ((tile.Z >> 13) & 0xFF)
}

// writeLowResChange writes a low-resolution region move (external
// kinds 1-3) from one packed region to another, in the smallest
// form that reaches: level only, a neighbouring region, or the
// 18-bit delta form.
func writeLowResChange(bits *protocol.BitWriter, from, to int) {
	dLevel := (((to >> 28) & 3) - ((from >> 28) & 3)) & 3
	dx := ((to >> 14) & 0xFF) - ((from >> 14) & 0xFF)
	dz := (to & 0xFF) - (from & 0xFF)
	if dx > 127 {
		dx -= 256
	} else if dx < -128 {
		dx += 256
	}
	if dz > 127 {
		dz -= 256
	} else if dz < -128 {
		dz += 256
	}
	switch {
	case dx == 0 && dz == 0:
		bits.WriteBits(1, 2)
		bits.WriteBits(uint32(dLevel), 2)
	case dx >= -1 && dx <= 1 && dz >= -1 && dz <= 1:
		bits.WriteBits(2, 2)
		bits.WriteBits(uint32(dLevel<<3|directionCode(walkDirections[:], dx, dz)), 5)
	default:
		bits.WriteBits(3, 2)
		bits.WriteBits(uint32(dLevel<<16|(dx&0xFF)<<8|(dz&0xFF)), 18)
	}
}

// encodePlayerInfo diffs tracked TSPS state against client state
// and writes the four passes plus extended-info blocks in pass
// encounter order, as the client reads them.
func (d *DownSync) encodePlayerInfo() (Message, error) {
	// Extended blocks are built up front so the passes know which
	// entries flag one; a block is sent for a high-resolution (or
	// entering) player with a pending update, queued chat, or an
	// appearance the client has not seen.
	ext := make(map[int][]byte)
	for index := 1; index < MaxPlayers; index++ {
		if !d.sync.active[index] {
			continue
		}
		block := d.pending[index]
		chat, hasChat := d.chat[index]
		needAppearance := d.appearances[index] != nil &&
			(d.appearanceD[index] || !d.client[index].appearanceSent)
		if block == nil && !hasChat && !needAppearance {
			continue
		}
		var chatPtr *PublicChat
		if hasChat {
			chatPtr = &chat
		}
		var appearance *Appearance
		if needAppearance {
			appearance = d.appearances[index]
		}
		if encoded := d.playerExtendedInfo(block, chatPtr, appearance); encoded != nil {
			ext[index] = encoded
		}
	}

	next := d.client
	flags := d.flags
	bits := protocol.NewBitWriter()
	skipped := make([]bool, MaxPlayers)
	var extOrder []int
	added := 0

	passes := []struct {
		high     bool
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
			before := d.client[index]
			if before.high != pass.high || flags[index]&1 != pass.flagBit0 {
				continue
			}
			desired := d.sync.active[index]
			_, hasExt := ext[index]
			stationary := false
			switch {
			case before.high && desired:
				stationary = d.shownTile(index) == before.tile && !hasExt
			case !before.high && !desired:
				stationary = d.sync.regions[index] == before.region
			}
			if stationary {
				run++
				skipped[index] = true
				continue
			}
			flushRun()
			bits.WriteBits(1, 1)
			switch {
			case before.high && desired:
				if hasExt {
					bits.WriteBits(1, 1)
					extOrder = append(extOrder, index)
				} else {
					bits.WriteBits(0, 1)
				}
				tile := d.shownTile(index)
				writeMovement(bits, before.tile, tile)
				next[index].tile = tile
				if hasExt {
					next[index].appearanceSent = next[index].appearanceSent || d.appearances[index] != nil && d.appearanceD[index]
				}
			case before.high && !desired:
				// Removal: no extended info, movement kind 0, then
				// an optional low-resolution move from the region
				// the client derives from the last tile.
				bits.WriteBits(0, 1)
				bits.WriteBits(0, 2)
				region := d.sync.regions[index]
				if from := regionOf(before.tile); region != from {
					bits.WriteBits(1, 1)
					writeLowResChange(bits, from, region)
				} else {
					bits.WriteBits(0, 1)
				}
				next[index] = clientPlayer{region: region}
			case !before.high && desired:
				// Add: kind 0, an optional region move, the tile
				// inside its 8192-tile region, extended flag. No
				// world-view bit, unlike the TSPS form.
				bits.WriteBits(0, 2)
				tile := d.shownTile(index)
				if region := regionOf(tile); region != before.region {
					bits.WriteBits(1, 1)
					writeLowResChange(bits, before.region, region)
				} else {
					bits.WriteBits(0, 1)
				}
				bits.WriteBits(uint32(tile.X&0x1FFF), 13)
				bits.WriteBits(uint32(tile.Z&0x1FFF), 13)
				if hasExt {
					bits.WriteBits(1, 1)
					extOrder = append(extOrder, index)
				} else {
					bits.WriteBits(0, 1)
				}
				next[index] = clientPlayer{
					high:           true,
					tile:           tile,
					appearanceSent: d.appearances[index] != nil && (before.appearanceSent || hasExt),
				}
				added++
			default: // low to low: region move only
				writeLowResChange(bits, before.region, d.sync.regions[index])
				next[index].region = d.sync.regions[index]
			}
		}
		flushRun()
		bits.AlignToByte()
	}
	for index := 1; index < MaxPlayers; index++ {
		if skipped[index] {
			flags[index] = (flags[index] | 2) >> 1
		} else {
			flags[index] >>= 1
		}
	}
	payload := bits.Bytes()
	for _, index := range extOrder {
		payload = append(payload, ext[index]...)
		if d.appearances[index] != nil {
			next[index].appearanceSent = true
		}
		delete(d.appearanceD, index)
	}
	d.client = next
	d.flags = flags
	d.stats.PlayersAdded += added
	d.pending = make(map[int]*SelfUpdate)
	d.chat = make(map[int]PublicChat)
	return Message{Name: "PLAYER_INFO", Payload: payload}, nil
}

// Player extended-info mask bits (desktop writer) and write order:
// exact move, tinting, move speed, sequence, hitmarks, spotanims,
// headbars, appearance, chat, say, face, temporary move speed.
// Freeze, player reset and transparency sit between tinting/move
// speed and appearance/chat in the full order but have no TSPS
// source.
const (
	playerExtFace        = 1
	playerExtReset       = 2
	playerExtSpotAnim    = 8
	playerExtSequence    = 16
	playerExtAppearance  = 64
	playerExtSay         = 128
	playerExtTempMove    = 256
	playerExtMoveSpeed   = 512
	playerExtChat        = 2048
	playerExtExactMove   = 8192
	playerExtTinting     = 32768
	playerExtHeadbars    = 524288
	playerExtHitmarks    = 1048576
	playerExtShort       = 4    // second mask byte follows
	playerExtMedium      = 4096 // third mask byte follows
	npcExtSpotAnim       = 1
	npcExtSequence       = 2
	npcExtFreeze         = 8
	npcExtSay            = 16
	npcExtFace           = 32
	npcExtTransformation = 128
	npcExtTinting        = 256
	npcExtNameChange     = 512
	npcExtExactMove      = 2048
	npcExtTransparency   = 4096
	npcExtBodyCustom     = 8192
	npcExtLevelChange    = 16384
	npcExtVisibleOps     = 32768
	npcExtHeadIcons      = 262144
	npcExtHeadCustom     = 1048576
	npcExtHitmarks       = 4194304
	npcExtBaseAnims      = 8388608
	npcExtHeadbars       = 16777216
	npcExtShort          = 4
	npcExtMedium         = 1024
	npcExtInt            = 2097152
)

// extBlock is one extended-info field: its mask bit and encoded
// bytes. Blocks are written in the desktop writer's order, which
// the callers' append order follows.
type extBlock struct {
	mask int
	data []byte
}

// frameExtBlocks writes the mask (low byte first, extension bits
// flagging further bytes) followed by the blocks. player selects
// the player mask framing; otherwise the NPC framing is used.
func frameExtBlocks(player bool, blocks []extBlock) []byte {
	if len(blocks) == 0 {
		return nil
	}
	mask := 0
	for _, b := range blocks {
		mask |= b.mask
	}
	var out []byte
	if player {
		if mask&^0xFF != 0 {
			mask |= playerExtShort
		}
		if mask&^0xFFFF != 0 {
			mask |= playerExtMedium
		}
		out = append(out, byte(mask))
		if mask&playerExtShort != 0 {
			out = append(out, byte(mask>>8))
		}
		if mask&playerExtMedium != 0 {
			out = append(out, byte(mask>>16))
		}
	} else {
		if mask&^0xFF != 0 {
			mask |= npcExtShort
		}
		if mask&^0xFFFF != 0 {
			mask |= npcExtMedium
		}
		if mask&^0xFFFFFF != 0 {
			mask |= npcExtInt
		}
		out = append(out, byte(mask))
		if mask&npcExtShort != 0 {
			out = append(out, byte(mask>>8))
		}
		if mask&npcExtMedium != 0 {
			out = append(out, byte(mask>>16))
		}
		if mask&npcExtInt != 0 {
			out = append(out, byte(mask>>24))
		}
	}
	for _, b := range blocks {
		out = append(out, b.data...)
	}
	return out
}

// extWriter builds extended-info field bytes with the OSRS byte
// transforms: A is +128, C is negation, S is 128-value; LEA/LE are
// little-endian forms, BEA is big-endian with the low byte +128.
type extWriter []byte

func (w *extWriter) p1(v int)    { *w = append(*w, byte(v)) }
func (w *extWriter) p1a(v int)   { *w = append(*w, byte(v+128)) }
func (w *extWriter) p1c(v int)   { *w = append(*w, byte(-v)) }
func (w *extWriter) p1s(v int)   { *w = append(*w, byte(128-v)) }
func (w *extWriter) p2(v int)    { *w = append(*w, byte(v>>8), byte(v)) }
func (w *extWriter) p2le(v int)  { *w = append(*w, byte(v), byte(v>>8)) }
func (w *extWriter) p2a(v int)   { *w = append(*w, byte(v>>8), byte(v+128)) }
func (w *extWriter) p2lea(v int) { *w = append(*w, byte(v+128), byte(v>>8)) }
func (w *extWriter) p4(v int) {
	*w = append(*w, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

// p4alt2 writes bytes 2,1,4,3 of the big-endian value (the intME
// order); p4alt3 writes 3,4,1,2.
func (w *extWriter) p4alt2(v int) {
	*w = append(*w, byte(v>>8), byte(v), byte(v>>24), byte(v>>16))
}
func (w *extWriter) p4alt3(v int) {
	*w = append(*w, byte(v>>16), byte(v>>24), byte(v), byte(v>>8))
}
func (w *extWriter) str(s string) {
	*w = append(*w, encodeCp1252(s)...)
	*w = append(*w, 0)
}

// smart writes the 1-or-2-byte smart form (value < 128 in one
// byte, else value+32768 in two).
func (w *extWriter) smart(v int) {
	if v >= 0 && v < 128 {
		w.p1(v)
	} else {
		w.p2(v + 32768)
	}
}

// smartNull1or2 is the nullable smart: -1 is zero, other values
// are stored one higher.
func (w *extWriter) smartNull1or2(v int) {
	if v >= -1 && v < 127 {
		w.p1(v + 1)
	} else {
		w.p2(v + 1 + 32768)
	}
}

// smartNull2or4 is the 2-or-4-byte nullable form: -1 is 32767,
// values below that a plain short, larger an int with the top
// byte +128.
func (w *extWriter) smartNull2or4(v int) {
	switch {
	case v == -1:
		w.p2(32767)
	case v >= 0 && v < 32767:
		w.p2(v)
	default:
		w.p4(v)
		(*w)[len(*w)-4] += 128
	}
}

// faceBlock encodes the shared face extended info. kind is entity
// (0), loc (1), angle (2) or reset (3); the flag byte is walkMode
// plus kind<<3 plus 64 when instant, written p1s for players and
// p1a for NPCs. Only the fields the kind needs are read.
func faceBlock(player bool, kind, walkMode int, instant bool, entityType, index, angle, x, z int) []byte {
	var w extWriter
	flag := walkMode | kind<<3
	if instant {
		flag |= 64
	}
	if player {
		w.p1s(flag)
	} else {
		w.p1a(flag)
	}
	switch kind {
	case 0: // entity: type (1 NPC, 2 player), index, fallback angle
		w.smart(entityType)
		w.smartNull2or4(index)
		w.smart(0)
	case 1: // loc: x, z, size packed z<<4|x (1x1 here)
		w.smart(x)
		w.smart(z)
		w.smart(0x11)
	case 2: // angle
		w.smart(angle)
	}
	return w
}

// faceEntityBlock maps a TSPS interaction index (NPC index, or
// player index + 0x10000, -1 clears) to the face block, as
// setFacePathingEntity does.
func faceEntityBlock(player bool, target int) []byte {
	if target < 0 {
		return faceBlock(player, 3, 0, false, 0, 0, 0, 0, 0)
	}
	if target >= 0x10000 {
		return faceBlock(player, 0, 0, false, 2, target-0x10000, 0, 0, 0)
	}
	return faceBlock(player, 0, 0, false, 1, target, 0, 0, 0)
}

// hitmarkBlock encodes hits with the viewer's already-chosen type
// and the default limit of 4, count byte transformed per actor
// kind (player p1c, NPC p1s).
func hitmarkBlock(player bool, hits []Hit) []byte {
	var w extWriter
	if player {
		w.p1c(len(hits))
	} else {
		w.p1s(len(hits))
	}
	for _, hit := range hits {
		w.smart(hit.Type)
		w.smart(hit.Damage)
		w.smart(hit.Delay)
		w.smart(4)
	}
	return w
}

// headbarBlock encodes headbars: type, end cycle (32767 removes),
// then start cycle and fills. Count and fill transforms differ
// per actor kind.
func headbarBlock(player bool, bars []Headbar) []byte {
	var w extWriter
	if player {
		w.p1c(len(bars))
	} else {
		w.p1(len(bars))
	}
	for _, bar := range bars {
		w.smart(bar.ID)
		if bar.Remove {
			w.smart(32767)
			continue
		}
		w.smart(bar.Delay + bar.Duration)
		w.smart(bar.Delay)
		if player {
			w.p1s(bar.Fill)
			if bar.Duration > 0 {
				w.p1c(bar.EndFill)
			}
		} else {
			w.p1a(bar.Fill)
			if bar.Duration > 0 {
				w.p1s(bar.EndFill)
			}
		}
	}
	return w
}

// spotAnimBlock encodes spotanims with loop clear (TSPS has no
// loop flag); count, slot and packed delay/height transforms
// differ per actor kind.
func spotAnimBlock(player bool, spots []SpotAnim) []byte {
	var w extWriter
	if player {
		w.p1(len(spots))
	} else {
		w.p1s(len(spots))
	}
	for _, spot := range spots {
		if player {
			w.p1a(spot.Slot)
		} else {
			w.p1s(spot.Slot)
		}
		w.p2lea(spot.ID)
		packed := (spot.Height << 16) | (spot.Delay & 0xFFFF)
		if player {
			w.p4alt3(packed)
			w.p1(0)
		} else {
			w.p4alt2(packed)
			w.p1c(0)
		}
	}
	return w
}

// playerExtendedInfo builds one player's extended-info bytes from
// the pending TSPS block, queued chat and a due appearance, in
// desktop write order (EntityMirror.applyPlayer's field mapping).
// It returns nil when nothing is due.
func (d *DownSync) playerExtendedInfo(block *SelfUpdate, chat *PublicChat, appearance *Appearance) []byte {
	var blocks []extBlock
	add := func(mask int, data []byte) { blocks = append(blocks, extBlock{mask, data}) }
	if block == nil {
		block = &SelfUpdate{}
	}
	if move := block.ExactMove; move != nil {
		// Relative to the end tile the player was placed on.
		var w extWriter
		w.p1(move.StartDX - move.EndDX)
		w.p1s(move.StartDZ - move.EndDZ)
		w.p1s(0)
		w.p1s(0)
		w.p2le(move.StartCycle)
		w.p2a(move.EndCycle)
		w.p2lea(move.Direction)
		add(playerExtExactMove, w)
	}
	if tint := block.Tint; tint != nil {
		var w extWriter
		w.p2le(tint.StartCycle)
		w.p2lea(tint.EndCycle)
		w.p1a(tint.Hue)
		w.p1a(tint.Saturation)
		w.p1s(tint.Lightness)
		w.p1c(tint.Weight)
		add(playerExtTinting, w)
	}
	if block.MovementType != nil {
		var w extWriter
		w.p1s(*block.MovementType)
		add(playerExtMoveSpeed, w)
	}
	if anim := block.Animation; anim != nil {
		var w extWriter
		w.p2(anim.ID)
		w.p1s(anim.Delay)
		add(playerExtSequence, w)
	}
	if len(block.Hits) > 0 {
		add(playerExtHitmarks, hitmarkBlock(true, block.Hits))
	}
	if len(block.SpotAnims) > 0 {
		add(playerExtSpotAnim, spotAnimBlock(true, block.SpotAnims))
	}
	if len(block.Headbars) > 0 {
		add(playerExtHeadbars, headbarBlock(true, block.Headbars))
	}
	if appearance != nil {
		add(playerExtAppearance, appearanceBlockBytes(appearance))
	}
	chatSent := false
	if chat != nil {
		if encoded, ok := d.chatBlock(*chat); ok {
			add(playerExtChat, encoded)
			chatSent = true
		} else {
			d.stats.ChatDroppedNoHuffman++
		}
	}
	if block.ForcedChat != nil && !chatSent {
		var w extWriter
		w.str(*block.ForcedChat)
		add(playerExtSay, w)
	}
	// Face entity wins over face direction, as applyPlayer applies
	// them in that order onto one face block.
	switch {
	case block.FaceEntity != nil:
		add(playerExtFace, faceEntityBlock(true, *block.FaceEntity))
	case block.FaceDirection != nil:
		add(playerExtFace, faceBlock(true, 2, 0, false, 0, 0, *block.FaceDirection, 0, 0))
	}
	// Temporary move speed: the block's own, else the reset-path
	// placement, else the exact-move placement (127).
	tempSpeed := -1
	switch {
	case block.TemporaryMoveSpeed != nil:
		tempSpeed = *block.TemporaryMoveSpeed
	case block.ResetPath, block.ExactMove != nil:
		tempSpeed = TeleportMoveSpeed
	}
	if tempSpeed >= 0 {
		var w extWriter
		w.p1s(tempSpeed)
		add(playerExtTempMove, w)
	}
	return frameExtBlocks(true, blocks)
}

// chatBlock encodes public chat: colour/effect short, mod icon,
// autotyper flag, Huffman text reversed with each byte +128, and
// the pattern colour bytes for pattern colours (14..20).
func (d *DownSync) chatBlock(chat PublicChat) ([]byte, bool) {
	if d.opts.Huffman == nil {
		return nil, false
	}
	text := chat.Text
	if len(text) > 80 {
		text = text[:80]
	}
	compressed, err := d.opts.Huffman(text)
	if err != nil {
		return nil, false
	}
	colour, effect := 0, 0
	if chat.HasStyle {
		colour, effect = chat.Colour, chat.Effect
	}
	var w extWriter
	w.p2(colour<<8 | effect)
	w.p1c(chat.ModIcon)
	if chat.Autotyper {
		w.p1(1)
	} else {
		w.p1(0)
	}
	w.p1c(len(compressed))
	for i := len(compressed) - 1; i >= 0; i-- {
		w.p1a(int(compressed[i]))
	}
	if colour >= 14 && colour <= 20 {
		for i := 0; i < colour-12 && i < len(chat.Pattern); i++ {
			w.p1(int(chat.Pattern[i]))
		}
	}
	return w, true
}

// appearanceBlockBytes builds the appearance extended-info field:
// the negated length byte, then body type, skull and overhead
// icons, the worn slots (obj +2048, else kit +256, else zero) or
// the NPC transformation, the identkit row again, colours, base
// animations, name, combat and skill levels, hidden flag, the
// obj-customisation short, three name-extra strings and the
// pronoun byte. It covers both the handshake form (equipment and
// identkits, defaults elsewhere, as sync.go's self appearance) and
// the full sync block form. Cache wearpos hiding is not applied.
func appearanceBlockBytes(a *Appearance) []byte {
	var data extWriter
	data.p1(a.Gender)
	data.p1(a.Skull)
	data.p1(a.Prayer)
	slot := func(value, offset int) {
		if value < 0 {
			data.p1(0)
		} else {
			data.p2(value + offset)
		}
	}
	if a.NpcID >= 0 && a.Source == AppearanceBlock {
		data.p2(0xFFFF)
		data.p2(a.NpcID)
	} else {
		for worn := 0; worn < WornSlots; worn++ {
			obj, kit := -1, -1
			if a.Source == AppearanceBlock {
				obj, kit = a.Objs[worn], a.Kits[worn]
			} else {
				if worn < len(a.Equipment) {
					obj = a.Equipment[worn]
				}
				if kitSlot := kitSlotByWornSlot[worn]; kitSlot >= 0 {
					kit = a.IdentKits[kitSlot]
				}
			}
			if obj >= 0 {
				slot(obj, 2048)
			} else {
				slot(kit, 256)
			}
		}
		for worn := 0; worn < WornSlots; worn++ {
			kit := -1
			if a.Source == AppearanceBlock {
				kit = a.Kits[worn]
			} else if kitSlot := kitSlotByWornSlot[worn]; kitSlot >= 0 {
				kit = a.IdentKits[kitSlot]
			}
			slot(kit, 256)
		}
	}
	for colour := 0; colour < 5; colour++ {
		value := 0
		if colour < len(a.Colours) {
			value = a.Colours[colour]
		}
		data.p1(value)
	}
	for _, anim := range a.Animations {
		data.p2(anim)
	}
	data.str(a.Name)
	data.p1(a.CombatLevel)
	data.p2(a.SkillLevel)
	if a.Hidden {
		data.p1(1)
	} else {
		data.p1(0)
	}
	data.p2(a.Overrides)
	for _, extra := range a.NameExtras {
		data.str(extra)
	}
	// Kotlin/rsprot leaves the pronoun byte at -1; TSPS's pronoun
	// value (0 at login) is not forwarded.
	data.p1(0xFF)
	out := extWriter{byte(-len(data))}
	return append(out, data...)
}
