// Package session holds the Go gateway's per-session game state. This
// file is the EntityMirror self-tracking slice (Phase 156 G3 slice C):
// it decodes the TSPS server packets that describe the local player,
// maintains the self state a PLAYER_INFO sync encoder needs, and tracks
// the first frame and the map scene. It is transcribed from the Kotlin
// gateway's session/EntityMirror.kt and session/GatewaySession.kt packet
// dispatch (with down/PlayerSync.kt, down/ActorBlocks.kt,
// down/MapRebuild.kt and down/Chat.kt as the wire-shape spec) against
// the Go server's own encoders in internal/protocol. No Kotlin source is
// copied; only the wire behaviour is reproduced.
//
// Scope is deliberately self-only. PLAYER_SYNC is still decoded for
// every index, because movement is delta-coded per index and the update
// blocks follow the whole bit stream, but only the local player's tile,
// update block and appearance are retained or exposed. Other players
// and all NPCs are G4 work; the per-index decoder state kept here is
// the foundation that work will build on, not a public mirror of them.
//
// Packet coverage (Apply reports Handled=false for everything else, so
// the session can route or drop-count it exactly as GatewaySession
// does):
//
//   - HANDSHAKE (2): index, name, short appearance, chat icons,
//     admin/members. The bridge normally decodes this first; feeding
//     the packet here as well, or seeding with SeedIdentity /
//     SeedHandshakeAppearance, gives the same state.
//   - PLAYER_SYNC (20): header (scene base, local index, loop cycle),
//     the four-pass bit stream (walk/run/teleport deltas, removals,
//     external adds with region/world-view), every player's update
//     block (only self retained), and the fine-position trailer.
//   - MOVEMENT_POSITION (23): the local player's fine position only;
//     another index is not handled.
//   - DESTINATION (87) and RUN_ENERGY (81): the self destination flag
//     (0,0 clears) and run state.
//   - CHAT_MESSAGE (120): public/autotyper chat spoken by self, queued
//     as pending chat for the next sync encode. Other chat is not
//     handled (social/game routing is the session's).
//   - REBUILD_NORMAL (141) / REBUILD_REGION (140): scene zone, reload
//     flag, region template palette and XTEA keys.
//
// First frame and scene follow GatewaySession: a rebuild arriving
// before the first PLAYER_SYNC is held as the login scene; the first
// PLAYER_SYNC enters the game at its tile, taking the login scene or,
// failing that, a normal scene centred on the tile's zone. Later
// rebuilds replace the scene unless Scene.CanKeep says the client's
// scene still covers the player (same kind, centre within three zones,
// same template map, no reload). After each PLAYER_SYNC the scene
// follows the player in a private area on the real map: a normal scene
// is recentred once the player is within SceneEdgeTiles of its edge,
// unless the player is on a boat deck. Event.FirstFrame and
// Snapshot.PendingFirstFrame mark the entering frame until
// AckFirstFrame; Snapshot.LoginScene preserves the scene the
// REBUILD_LOGIN must use even if the follow rule already recentred
// Snapshot.Scene on that same frame.
//
// Native-only field audit. The gateway handshakes with the native
// capability bit (protocol.HandshakeCapabilityNativeClient), so the Go
// server sends fields the browser wire format does not carry, or
// carries differently. Each field the Kotlin gateway expects, and its
// state on the Go side as checked for this slice:
//
//   - Equipment container 94 with quantities, sent on
//     WIDGET_RUN_SCRIPT at login and on change: present in Go
//     (internal/session bootstrap, native branch only). Not decoded
//     here; it belongs to the items translator. The appearance block's
//     ammo/ring/weapon-quantity trailer (below) is only the fallback
//     the Kotlin gateway builds worn equipment from when 94 is absent.
//   - CHAT_MESSAGE style trailer (colour, effect, pattern indices)
//     and autotyper types 90/91: decoded here for self; other speakers
//     are G4. The mod crown arrives as an <img=N> prefix on the sender
//     name and is exposed as PublicChat.ModIcon (N+1).
//   - Player update-block extras: tint, hit delay, headbar
//     duration/delay/end-fill, spot-anim slot/height/delay, exact-move
//     cycles and direction, face direction/entity, temporary movement
//     speed. All decoded for self. Note the Go encoder currently only
//     writes the movement-flag byte as 127 (reset path); the 1/2
//     temporary speeds the Kotlin decoder handles have no Go sender
//     yet, so TemporaryMoveSpeed may never fire against this server.
//   - Appearance extras beyond the OSRS block: hidden flag, the
//     recolour/retexture override short (always 0 in the Go encoder),
//     three name-extra strings (always empty), pronouns, and the
//     trailing ammo quantity, ammo id, ring id and weapon quantity
//     int32s. All retained on Appearance; the sync encoder must drop
//     or map them. The Kotlin decoder stops after the ring and ignores
//     the weapon quantity; it is decoded here because the Go encoder
//     writes it. The worn-slot row is written twice; the first copy
//     wins, as in Kotlin.
//   - MOVEMENT_POSITION and the PLAYER_SYNC fine trailer (sequence,
//     sub-tile coordinates, rotation, level, movement flags): no OSRS
//     form. Retained as FinePosition only; it never overrides the
//     tile position.
//   - RUN_ENERGY weight and stamina trailer: the Go server sends
//     weight in kg and stamina ticks. The Kotlin gateway's coverage
//     notes say TSPS never sends weight and it computes it from cache
//     obj weights instead, reading only percent/running/units. The raw
//     Go values are retained here; verify their semantics before the
//     session trusts them over a cache computation.
//   - Boat/world-entity fields: deck actors sit on level 0 in TSPS and
//     level 1 in OSRS, the world-view id in an external player add,
//     and a boat owner TSPS does not send (the Kotlin gateway sends
//     0). Only the deck level lift is modelled here, through the
//     OnDeck callback; boat tracking itself is a later slice.
//   - NPC-only extras (tint, model/type customisation, base-animation
//     sets, transparency, head icons, face tile/angle): not self
//     state, G4.
//   - Synthetic client state with no TSPS source, owned by the session
//     rather than this mirror: the name-set varbit, Trade with/Follow
//     player ops and the wilderness Attack op, run varp 173, and the
//     combat-level varbit.
//
// An EntityMirror is not safe for concurrent use; like the Kotlin
// session, everything for one player runs on one goroutine.
package session

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"osrs-go-server/internal/protocol"
)

// Scene geometry, from GatewaySession's constants: the client scene is
// 13x13 zones (104 tiles), centred on the rebuild zone, and TSPS moves
// it once the player is SceneEdgeTiles from its edge.
const (
	SceneRadiusZones = 6
	SceneTiles       = 104
	SceneEdgeTiles   = 16

	// DeckLevel is the level OSRS puts boat-deck actors on; TSPS keeps
	// them on level 0 for its browser renderer.
	DeckLevel = 1

	// TeleportMoveSpeed is the temporary move speed that places an
	// actor on its tile as a teleport (exact-move placement and
	// reset-path both use it in the Kotlin mirror).
	TeleportMoveSpeed = 127

	// MaxPlayers bounds PLAYER_SYNC indices; index 0 is never a player.
	MaxPlayers = 2048

	// WornSlots is the appearance block's worn-slot count.
	WornSlots = 12
)

// Tile is a world tile. Z is the north coordinate internal/protocol
// calls Y.
type Tile struct {
	X     int
	Z     int
	Level int
}

// MovementKind is how the local player moved in the last PLAYER_SYNC
// frame.
type MovementKind int

const (
	MovementNone MovementKind = iota
	MovementWalk
	MovementRun
	// MovementTeleport is a displacement step, small (signed 5-bit
	// deltas) or large (14-bit deltas), rather than a walk/run step.
	MovementTeleport
)

func (k MovementKind) String() string {
	switch k {
	case MovementWalk:
		return "walk"
	case MovementRun:
		return "run"
	case MovementTeleport:
		return "teleport"
	default:
		return "none"
	}
}

// SceneKind distinguishes the two TSPS rebuild forms.
type SceneKind int

const (
	SceneNone SceneKind = iota
	SceneNormal
	SceneRegion
)

func (k SceneKind) String() string {
	switch k {
	case SceneNormal:
		return "normal"
	case SceneRegion:
		return "region"
	default:
		return "none"
	}
}

// Scene is one map scene the client has (or is about to be given),
// centred on ZoneX/ZoneZ. For a region scene, Zones is the 4-level
// 13x13 template palette indexed [level][x][z] relative to the centre,
// with -1 for an absent zone and each present entry the raw 26-bit
// template reference as TSPS packs it. XTEAKeys are the rebuild's map
// keys (the rev-242 cache ships zero keys, so this is normally empty).
type Scene struct {
	Kind     SceneKind
	ZoneX    int
	ZoneZ    int
	Reload   bool // region form: force reload; normal form: the inverse keep byte, decoded
	Zones    [4][13][13]int32
	HasZones bool
	XTEAKeys [][4]int32
}

// BaseX/BaseZ is the scene's south-west tile.
func (s *Scene) BaseX() int { return (s.ZoneX - SceneRadiusZones) << 3 }
func (s *Scene) BaseZ() int { return (s.ZoneZ - SceneRadiusZones) << 3 }

// Local returns tile's coordinates inside the scene, in tiles from the
// south-west corner. Values outside 0..SceneTiles-1 are off-scene.
func (s *Scene) Local(tile Tile) (int, int) {
	return tile.X - s.BaseX(), tile.Z - s.BaseZ()
}

func (s *Scene) zoneAt(level, x, z int) (int32, bool) {
	sx := x - s.ZoneX + SceneRadiusZones
	sz := z - s.ZoneZ + SceneRadiusZones
	if level < 0 || level >= 4 || sx < 0 || sx >= 13 || sz < 0 || sz >= 13 {
		return 0, false
	}
	return s.Zones[level][sx][sz], true
}

// CanKeep reports whether the scene the client already has (current)
// can stay instead of this one, following MapRebuild.canKeep: same
// kind, centre at most three zones away, and for region scenes the
// same template map with no reload asked. TSPS rebuilds an instance's
// scene every zone or two; the official client reloads the whole scene
// each time, so a covering scene is kept.
func (s *Scene) CanKeep(current *Scene) bool {
	if current == nil || current.Kind != s.Kind {
		return false
	}
	if abs(s.ZoneX-current.ZoneX) > 3 || abs(s.ZoneZ-current.ZoneZ) > 3 {
		return false
	}
	if s.Kind != SceneRegion {
		return true
	}
	if s.Reload {
		return false
	}
	for level := 0; level < 4; level++ {
		for x := s.ZoneX - SceneRadiusZones; x <= s.ZoneX+SceneRadiusZones; x++ {
			for z := s.ZoneZ - SceneRadiusZones; z <= s.ZoneZ+SceneRadiusZones; z++ {
				other, ok := current.zoneAt(level, x, z)
				if !ok {
					continue
				}
				mine, _ := s.zoneAt(level, x, z)
				if mine != other {
					return false
				}
			}
		}
	}
	return true
}

func (s *Scene) clone() *Scene {
	if s == nil {
		return nil
	}
	out := *s
	if s.XTEAKeys != nil {
		out.XTEAKeys = append([][4]int32(nil), s.XTEAKeys...)
	}
	return &out
}

// AppearanceSource says which packet an Appearance came from. The
// handshake form is short (gender, colours, identkits, equipment); the
// player-sync block is the full form.
type AppearanceSource int

const (
	AppearanceNone AppearanceSource = iota
	AppearanceHandshake
	AppearanceBlock
)

// Appearance is the local player's look as TSPS last sent it. Objs and
// Kits are per worn slot (-1 empty) from the full block; IdentKits is
// the same kits in OSRS identkit-slot order, derived from either form.
// Equipment is the handshake form's raw equipment list (equip-index
// order, not worn slots). Colours is five entries from the full block
// (hair, torso, legs, feet, skin) and whatever the handshake sent
// otherwise. Animations is ready, turn, walk, walk back, walk left,
// walk right, run (-1 none); the handshake form leaves them -1.
// Skull/Prayer are overhead icon indices, -1 for none. NpcID is the
// NPC transformation, -1 for none. The trailing fields are the
// native-only extras from the package audit.
type Appearance struct {
	Source      AppearanceSource
	Gender      int
	Skull       int
	Prayer      int
	NpcID       int
	Objs        [WornSlots]int
	Kits        [WornSlots]int
	IdentKits   [7]int
	Equipment   []int
	Colours     []int
	Animations  [7]int
	Name        string
	CombatLevel int
	SkillLevel  int
	Hidden      bool
	Overrides   int
	NameExtras  [3]string
	Pronouns    int
	// AmmoQuantity, Ammo and Ring are the appearance trailer; -1 for
	// an absent ammo/ring. WeaponQuantity is the fourth trailer int32
	// the Go encoder writes and the Kotlin decoder ignores.
	AmmoQuantity   int
	Ammo           int
	Ring           int
	WeaponQuantity int
}

func newAppearance(source AppearanceSource) *Appearance {
	a := &Appearance{Source: source, Skull: -1, Prayer: -1, NpcID: -1, Ammo: -1, Ring: -1}
	for i := range a.Objs {
		a.Objs[i] = -1
		a.Kits[i] = -1
	}
	for i := range a.IdentKits {
		a.IdentKits[i] = -1
	}
	for i := range a.Animations {
		a.Animations[i] = -1
	}
	return a
}

func (a *Appearance) clone() *Appearance {
	if a == nil {
		return nil
	}
	out := *a
	out.Equipment = append([]int(nil), a.Equipment...)
	out.Colours = append([]int(nil), a.Colours...)
	return &out
}

// kitSlotByWornSlot maps a worn slot to its identkit slot, -1 for none
// (the kitSlots table in protocol.EncodePlayerAppearance, inverted by
// the Kotlin mirror's applyAppearance).
var kitSlotByWornSlot = [WornSlots]int{-1, -1, -1, -1, 2, -1, 3, 5, 0, 4, 6, 1}

// ExactMove is a forced movement (glide) from the update block, as
// sent: start and end tile deltas relative to the frame tile, the
// client-cycle offsets, and the facing direction. The mirror places
// the player on the end tile (Snapshot.Tile), so a sync encoder sends
// the move relative to that tile: start-end deltas, as the Kotlin
// mirror does.
type ExactMove struct {
	StartDX    int
	StartDZ    int
	EndDX      int
	EndDZ      int
	StartCycle int
	EndCycle   int
	Direction  int
}

// Hit is one hitsplat: type, damage and delay in client cycles. TSPS
// already chose this viewer's hitsplat type.
type Hit struct {
	Type   int
	Damage int
	Delay  int
}

// Headbar is one headbar update. Remove takes the bar away; otherwise
// Fill moves to EndFill over Duration cycles after Delay.
type Headbar struct {
	ID       int
	Remove   bool
	Duration int
	Delay    int
	Fill     int
	EndFill  int
}

// SpotAnim is one graphic on the player.
type SpotAnim struct {
	Slot   int
	ID     int
	Height int
	Delay  int
}

// Tint is an OSRS HSL tint over client cycles. Hue and Lightness are
// the byte-transformed unsigned values as the Kotlin decoder passes
// them on (a sent -1 arrives as 255).
type Tint struct {
	StartCycle int
	EndCycle   int
	Hue        int
	Saturation int
	Lightness  int
	Weight     int
}

// Animation is a sequence id (-1 clears) plus its delay.
type Animation struct {
	ID    int
	Delay int
}

// PublicChat is one queued public message for the chat block. Colour
// and Effect are meaningful only when HasStyle is set; Pattern holds
// the pattern colour indices for pattern colours.
type PublicChat struct {
	Text      string
	ModIcon   int
	Autotyper bool
	HasStyle  bool
	Colour    int
	Effect    int
	Pattern   []byte
}

func (c *PublicChat) clone() *PublicChat {
	if c == nil {
		return nil
	}
	out := *c
	out.Pattern = append([]byte(nil), c.Pattern...)
	return &out
}

// SelfUpdate is the local player's update block from the last
// PLAYER_SYNC frame, plus the movement facts of that frame. Pointer
// fields are nil when the block did not carry them. It is transient:
// the sync encoder consumes it once per tick (TakeUpdate), while
// face direction/entity and appearance also persist on the Snapshot.
type SelfUpdate struct {
	ForcedChat *string
	// ForcedChatSuppressed is set when a queued public chat already
	// covers this line, so the overhead copy would show it twice.
	ForcedChatSuppressed bool
	FaceDirection        *int
	// FaceEntity is an NPC index, or a player index + 0x10000; -1
	// clears.
	FaceEntity *int
	Animation  *Animation
	Hits       []Hit
	Headbars   []Headbar
	SpotAnims  []SpotAnim
	Tint       *Tint
	ExactMove  *ExactMove
	Appearance *Appearance
	// MovementType is the block's persistent move speed (1 walk,
	// 2 run) when it changed this frame.
	MovementType *int
	// TemporaryMoveSpeed is this frame's forced step speed (1 or 2);
	// ResetPath is the placement form (speed 127 on the wire).
	TemporaryMoveSpeed *int
	ResetPath          bool
}

func (u *SelfUpdate) clone() *SelfUpdate {
	if u == nil {
		return nil
	}
	out := *u
	out.ForcedChat = clonePtr(u.ForcedChat)
	out.FaceDirection = clonePtr(u.FaceDirection)
	out.FaceEntity = clonePtr(u.FaceEntity)
	out.Animation = clonePtr(u.Animation)
	out.Tint = clonePtr(u.Tint)
	out.ExactMove = clonePtr(u.ExactMove)
	out.MovementType = clonePtr(u.MovementType)
	out.TemporaryMoveSpeed = clonePtr(u.TemporaryMoveSpeed)
	out.Hits = append([]Hit(nil), u.Hits...)
	out.Headbars = append([]Headbar(nil), u.Headbars...)
	out.SpotAnims = append([]SpotAnim(nil), u.SpotAnims...)
	out.Appearance = u.Appearance.clone()
	return &out
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// FinePosition is the sub-tile smooth-movement position. It has no
// OSRS form and never overrides Tile.
type FinePosition struct {
	Seq      int32
	X        float64
	Z        float64
	Rotation int
	Level    int
	Active   bool
	Moving   bool
	Running  bool
	Blocked  bool
	Snap     bool
}

// Destination is the destination-flag tile; nil when cleared.
type Destination struct {
	X int
	Z int
}

// RunEnergy is the last RUN_ENERGY state. See the package audit on
// WeightKg/StaminaTicks before trusting them.
type RunEnergy struct {
	Percent       int
	Running       bool
	Units         int
	WeightKg      int
	StaminaTicks  int
	StaminaActive bool
}

// Event reports what one Apply call did, so the session can drive its
// state machine (enter game on FirstFrame, send a rebuild on
// SceneChanged, flush the tick) without diffing snapshots.
type Event struct {
	Opcode  byte
	Handled bool
	// FirstFrame: this PLAYER_SYNC entered the game.
	FirstFrame bool
	// LoginSceneSet: a rebuild arrived before the first frame and is
	// held as Snapshot.LoginScene.
	LoginSceneSet bool
	// SceneChanged: Snapshot.Scene is new and must be sent (a rebuild
	// that was not kept, or the follow rule recentred it).
	SceneChanged bool
	// SceneKept: a rebuild arrived but CanKeep kept the current scene;
	// nothing is sent for it.
	SceneKept bool
	// SceneFollowed: the change came from the follow rule after a
	// PLAYER_SYNC, not from a rebuild packet.
	SceneFollowed bool
	// Moved/Teleported/ResetPath/ExactMove describe the self movement
	// of a PLAYER_SYNC frame.
	Moved      bool
	Teleported bool
	ResetPath  bool
	ExactMove  bool
	// AppearanceChanged: the frame (or handshake) carried an
	// appearance; Snapshot.AppearanceDirty is set.
	AppearanceChanged bool
	// ChatQueued: a self public chat is waiting as PendingChat.
	ChatQueued bool
	// Other-player frame counts, for diagnostics only; no other
	// player's state is retained.
	PlayersAdded      int
	PlayersRemoved    int
	PlayersTeleported int
	// WorldViewAdds counts external adds carrying a world-view id
	// (boat decks); the ids themselves are G4 state.
	WorldViewAdds int
	UpdateBlocks  int
}

// Snapshot is a deep copy of the self state for the sync encoder and
// the session. Mutating it does not affect the mirror.
type Snapshot struct {
	Index     int
	Name      string
	Admin     bool
	Members   bool
	ChatIcons []int

	// Entered is set by the first PLAYER_SYNC. PendingFirstFrame
	// stays set until AckFirstFrame. Frames counts PLAYER_SYNC
	// packets applied; LoopCycle and SceneBaseX/Z are the last
	// frame's header.
	Entered           bool
	PendingFirstFrame bool
	Frames            int
	LoopCycle         int32
	SceneBaseX        int
	SceneBaseZ        int

	// Tile is the raw TSPS tile (the exact-move end tile when a forced
	// movement is in flight). Level is the level to show the client:
	// DeckLevel on a boat deck, Tile.Level otherwise. MainLevel is
	// the last non-deck level. HasTile is false before the first
	// frame.
	Tile      Tile
	HasTile   bool
	Level     int
	MainLevel int
	OnDeck    bool

	// Movement/StepDX/StepDZ describe the last frame's step (before
	// any exact-move placement). MovementType is the last known
	// persistent speed, 1 walk or 2 run, 0 before either is known; a
	// temporary speed lives on Update.
	Movement     MovementKind
	StepDX       int
	StepDZ       int
	MovementType int

	// FaceDirection/FaceEntity persist across frames until changed.
	FaceDirection *int
	FaceEntity    *int

	Appearance           *Appearance
	AppearanceDirty      bool
	AppearanceGeneration int

	// Scene is the client's current scene (nil before the first
	// frame). LoginScene is the pre-login rebuild, if any, preserved
	// for REBUILD_LOGIN.
	Scene      *Scene
	LoginScene *Scene

	// Update is the last frame's self update block, nil when the
	// frame carried none. PendingChat is queued self public chat.
	// Both are consumed with TakeUpdate/TakePendingChat.
	Update      *SelfUpdate
	PendingChat *PublicChat

	Fine        *FinePosition
	Destination *Destination
	RunEnergy   *RunEnergy
}

// Options configures an EntityMirror.
type Options struct {
	// OnDeck reports whether a tile is on a boat's deck, where OSRS
	// has actors on DeckLevel and TSPS on 0. It also suppresses the
	// scene-follow rule. Nil means never on deck; boat tracking is a
	// later slice, so the session supplies this once it exists.
	OnDeck func(x, z int) bool
}

// syncState is the per-index PLAYER_SYNC decoder memory, mirroring the
// browser decoder the Kotlin PlayerSync follows. Arrays copy by value,
// so a frame decodes into a clone and commits only on success: a
// malformed packet leaves the mirror untouched.
type syncState struct {
	flags      [MaxPlayers]uint8
	active     [MaxPlayers]bool
	x          [MaxPlayers]int
	z          [MaxPlayers]int
	level      [MaxPlayers]int
	regions    [MaxPlayers]int
	localIndex int
}

// EntityMirror tracks the local player for one gateway session.
type EntityMirror struct {
	onDeck func(x, z int) bool

	index     int
	name      string
	admin     bool
	members   bool
	chatIcons []int

	sync    syncState
	entered bool
	pending bool
	frames  int
	cycle   int32
	baseX   int
	baseZ   int

	tile      Tile
	hasTile   bool
	mainLevel int
	onDeckNow bool
	movement  MovementKind
	stepDX    int
	stepDZ    int
	moveType  int

	faceDirection *int
	faceEntity    *int

	appearance  *Appearance
	appearanceD bool
	appearanceG int

	scene      *Scene
	loginScene *Scene

	update      *SelfUpdate
	pendingChat *PublicChat
	fine        *FinePosition
	destination *Destination
	runEnergy   *RunEnergy
}

// NewEntityMirror builds a mirror for the player at index (0 when not
// yet known; the handshake or first PLAYER_SYNC then supplies it) with
// the given display name. A known index is validated against both.
func NewEntityMirror(index int, name string, opts *Options) *EntityMirror {
	m := &EntityMirror{index: index, name: name}
	if opts != nil {
		m.onDeck = opts.OnDeck
	}
	m.sync.localIndex = -1
	return m
}

// SetOnDeck installs the boat-deck test after construction, for a
// session that builds its boat tracking after the mirror.
func (m *EntityMirror) SetOnDeck(onDeck func(x, z int) bool) { m.onDeck = onDeck }

// SeedIdentity records the handshake identity the bridge already
// decoded, without replaying the packet. It fails if it contradicts a
// known index.
func (m *EntityMirror) SeedIdentity(index int, name string, admin, members bool, chatIcons []int) error {
	if err := m.checkIndex(index); err != nil {
		return err
	}
	m.index = index
	if name != "" {
		m.name = name
	}
	m.admin, m.members = admin, members
	m.chatIcons = append([]int(nil), chatIcons...)
	return nil
}

// SeedHandshakeAppearance records the handshake's short appearance:
// gender, colours, identkits in identkit-slot order, and the raw
// equipment list.
func (m *EntityMirror) SeedHandshakeAppearance(gender int, colours, kits, equipment []int) {
	a := newAppearance(AppearanceHandshake)
	a.Gender = gender
	a.Name = m.name
	a.Colours = append([]int(nil), colours...)
	a.Equipment = append([]int(nil), equipment...)
	for slot, kit := range kits {
		if slot < len(a.IdentKits) {
			a.IdentKits[slot] = kit
		}
	}
	m.setAppearance(a)
}

func (m *EntityMirror) checkIndex(index int) error {
	if index <= 0 || index >= MaxPlayers {
		return fmt.Errorf("session: player index %d out of range", index)
	}
	if m.index != 0 && m.index != index {
		return fmt.Errorf("session: packet for player index %d, mirror is %d", index, m.index)
	}
	return nil
}

func (m *EntityMirror) setAppearance(a *Appearance) {
	m.appearance = a
	m.appearanceD = true
	m.appearanceG++
	if a.Name != "" {
		m.name = a.Name
	}
}

// Snapshot returns a deep copy of the current self state.
func (m *EntityMirror) Snapshot() Snapshot {
	level := m.tile.Level
	if m.onDeckNow {
		level = DeckLevel
	}
	return Snapshot{
		Index: m.index, Name: m.name, Admin: m.admin, Members: m.members,
		ChatIcons: append([]int(nil), m.chatIcons...),
		Entered:   m.entered, PendingFirstFrame: m.pending, Frames: m.frames,
		LoopCycle: m.cycle, SceneBaseX: m.baseX, SceneBaseZ: m.baseZ,
		Tile: m.tile, HasTile: m.hasTile, Level: level, MainLevel: m.mainLevel,
		OnDeck: m.onDeckNow, Movement: m.movement, StepDX: m.stepDX, StepDZ: m.stepDZ,
		MovementType: m.moveType, FaceDirection: clonePtr(m.faceDirection),
		FaceEntity: clonePtr(m.faceEntity), Appearance: m.appearance.clone(),
		AppearanceDirty: m.appearanceD, AppearanceGeneration: m.appearanceG,
		Scene: m.scene.clone(), LoginScene: m.loginScene.clone(),
		Update: m.update.clone(), PendingChat: m.pendingChat.clone(),
		Fine: clonePtr(m.fine), Destination: clonePtr(m.destination),
		RunEnergy: clonePtr(m.runEnergy),
	}
}

// TakeUpdate returns and clears the last frame's self update block.
func (m *EntityMirror) TakeUpdate() *SelfUpdate {
	u := m.update
	m.update = nil
	return u.clone()
}

// TakePendingChat returns and clears queued self public chat.
func (m *EntityMirror) TakePendingChat() *PublicChat {
	c := m.pendingChat
	m.pendingChat = nil
	return c.clone()
}

// AckFirstFrame clears PendingFirstFrame once the session has sent
// the login frame.
func (m *EntityMirror) AckFirstFrame() { m.pending = false }

// AckAppearance clears AppearanceDirty if generation is still current,
// so an appearance that arrived while encoding stays dirty.
func (m *EntityMirror) AckAppearance(generation int) {
	if generation == m.appearanceG {
		m.appearanceD = false
	}
}

// Reset releases all tracked state except the index, name and deck
// test, as the Kotlin mirror's release does on close.
func (m *EntityMirror) Reset() {
	index, name, onDeck := m.index, m.name, m.onDeck
	*m = EntityMirror{index: index, name: name, onDeck: onDeck}
	m.sync.localIndex = -1
}

// Apply decodes one TSPS server packet. Packets that do not describe
// the local player report Handled=false and no error. A malformed
// packet of a handled family is an error and leaves the mirror
// unchanged, matching the Kotlin session's fail-closed stance: its
// mirrors cannot be trusted after a half-applied message.
func (m *EntityMirror) Apply(packet protocol.Packet) (Event, error) {
	return m.ApplyPayload(packet.Opcode, packet.Payload)
}

// ApplyPayload is Apply for a bare opcode and payload (no framing).
func (m *EntityMirror) ApplyPayload(opcode byte, payload []byte) (Event, error) {
	ev := Event{Opcode: opcode}
	var err error
	switch opcode {
	case protocol.ServerHandshake:
		err = m.applyHandshake(payload, &ev)
	case protocol.ServerPlayerSync:
		err = m.applyPlayerSync(payload, &ev)
	case protocol.ServerMovementPosition:
		err = m.applyFine(payload, &ev)
	case protocol.ServerDestination:
		err = m.applyDestination(payload, &ev)
	case protocol.ServerRunEnergy:
		err = m.applyRunEnergy(payload, &ev)
	case protocol.ServerChatMessage:
		err = m.applyChat(payload, &ev)
	case protocol.ServerRebuildNormal:
		var scene *Scene
		scene, err = decodeRebuildNormal(payload)
		if err == nil {
			m.applyRebuild(scene, &ev)
		}
	case protocol.ServerRebuildRegion:
		var scene *Scene
		scene, err = decodeRebuildRegion(payload)
		if err == nil {
			m.applyRebuild(scene, &ev)
		}
	default:
		return ev, nil
	}
	if err != nil {
		return Event{Opcode: opcode}, err
	}
	return ev, nil
}

func (m *EntityMirror) applyHandshake(payload []byte, ev *Event) error {
	r := &byteReader{data: payload}
	index, err := r.i32()
	if err != nil {
		return err
	}
	name, err := r.str()
	if err != nil {
		return err
	}
	present, err := r.u8()
	if err != nil {
		return err
	}
	var appearance *Appearance
	if present != 0 {
		gender, err := r.u8()
		if err != nil {
			return err
		}
		colours, err := r.countedBytes()
		if err != nil {
			return err
		}
		kits, err := r.countedShorts()
		if err != nil {
			return err
		}
		equipment, err := r.countedShorts()
		if err != nil {
			return err
		}
		appearance = newAppearance(AppearanceHandshake)
		appearance.Gender = gender
		appearance.Name = name
		appearance.Colours = colours
		appearance.Equipment = equipment
		for slot, kit := range kits {
			if slot < len(appearance.IdentKits) {
				appearance.IdentKits[slot] = kit
			}
		}
	}
	chatIcons, err := r.countedBytes()
	if err != nil {
		return err
	}
	if _, err := r.str(); err != nil { // reserved empty string
		return err
	}
	admin, err := r.u8()
	if err != nil {
		return err
	}
	members, err := r.u8()
	if err != nil {
		return err
	}
	if r.remaining() != 0 {
		return fmt.Errorf("session: handshake has %d trailing bytes", r.remaining())
	}
	if err := m.checkIndex(index); err != nil {
		return err
	}
	m.index = index
	m.name = name
	m.admin, m.members = admin != 0, members != 0
	m.chatIcons = chatIcons
	if appearance != nil {
		m.setAppearance(appearance)
		ev.AppearanceChanged = true
	}
	ev.Handled = true
	return nil
}

func (m *EntityMirror) applyDestination(payload []byte, ev *Event) error {
	if len(payload) != 4 {
		return fmt.Errorf("session: destination payload is %d bytes, want 4", len(payload))
	}
	x := int(binary.BigEndian.Uint16(payload[0:2]))
	z := int(binary.BigEndian.Uint16(payload[2:4]))
	if x == 0 && z == 0 {
		m.destination = nil
	} else {
		m.destination = &Destination{X: x, Z: z}
	}
	ev.Handled = true
	return nil
}

func (m *EntityMirror) applyRunEnergy(payload []byte, ev *Event) error {
	if len(payload) != 10 {
		return fmt.Errorf("session: run energy payload is %d bytes, want 10", len(payload))
	}
	m.runEnergy = &RunEnergy{
		Percent:       int(payload[0]),
		Running:       payload[1] != 0,
		Units:         int(binary.BigEndian.Uint16(payload[2:4])),
		WeightKg:      int(int16(binary.BigEndian.Uint16(payload[4:6]))),
		StaminaTicks:  int(binary.BigEndian.Uint16(payload[6:8])),
		StaminaActive: binary.BigEndian.Uint16(payload[8:10]) != 0,
	}
	ev.Handled = true
	return nil
}

func (m *EntityMirror) applyFine(payload []byte, ev *Event) error {
	fine, index, err := decodeFine(payload)
	if err != nil {
		return err
	}
	if m.index == 0 || index != m.index {
		return nil // another player's fine position: not handled
	}
	m.fine = fine
	ev.Handled = true
	return nil
}

// decodeFine reads one 18-byte fine-position payload, shared by
// MOVEMENT_POSITION and the PLAYER_SYNC trailer.
func decodeFine(payload []byte) (*FinePosition, int, error) {
	if len(payload) != 18 {
		return nil, 0, fmt.Errorf("session: fine position payload is %d bytes, want 18", len(payload))
	}
	flags := payload[17]
	return &FinePosition{
		Seq:      int32(binary.BigEndian.Uint32(payload[2:6])),
		X:        float64(int32(binary.BigEndian.Uint32(payload[6:10]))) / 256,
		Z:        float64(int32(binary.BigEndian.Uint32(payload[10:14]))) / 256,
		Rotation: int(binary.BigEndian.Uint16(payload[14:16])) & 2047,
		Level:    int(payload[16]) & 3,
		Active:   flags&1 != 0,
		Moving:   flags&2 != 0,
		Running:  flags&4 != 0,
		Blocked:  flags&8 != 0,
		Snap:     flags&16 != 0,
	}, int(binary.BigEndian.Uint16(payload[0:2])), nil
}

var modIconPattern = regexp.MustCompile(`<img=(\d+)>`)

func (m *EntityMirror) applyChat(payload []byte, ev *Event) error {
	r := &byteReader{data: payload}
	text, err := r.str()
	if err != nil {
		return err
	}
	chatType, err := r.u8()
	if err != nil {
		return err
	}
	from, err := r.str()
	if err != nil {
		return err
	}
	if _, err := r.str(); err != nil { // prefix
		return err
	}
	index := -1
	if r.remaining() >= 2 {
		v, err := r.u16()
		if err != nil {
			return err
		}
		if v != 0xFFFF {
			index = v
		}
	}
	autotyper := chatType == 90 || chatType == 91
	if !(chatType == 2 || autotyper) || m.index == 0 || index != m.index {
		return nil // not self public chat: the session routes it
	}
	chat := &PublicChat{Text: text, Autotyper: autotyper}
	if runes := []rune(chat.Text); len(runes) > 80 {
		chat.Text = string(runes[:80])
	}
	if match := modIconPattern.FindStringSubmatch(from); match != nil {
		if n, err := strconv.Atoi(match[1]); err == nil {
			chat.ModIcon = n + 1
		}
	}
	// The style trailer: colour and effect, then pattern indices for
	// pattern colours. Anything out of range is not a style.
	if r.remaining() >= 2 {
		colour, _ := r.u8()
		effect, _ := r.u8()
		if colour <= 20 && effect <= 5 {
			length := 0
			if colour >= 13 {
				length = colour - 13 + 1
			}
			if r.remaining() >= length {
				chat.HasStyle = true
				chat.Colour, chat.Effect = colour, effect
				if length > 0 {
					chat.Pattern, _ = r.bytes(length)
				}
			}
		}
	}
	m.pendingChat = chat
	ev.Handled = true
	ev.ChatQueued = true
	return nil
}

// applyRebuild folds one rebuild into the scene state, following
// GatewaySession.onRebuild.
func (m *EntityMirror) applyRebuild(scene *Scene, ev *Event) {
	ev.Handled = true
	if !m.entered {
		m.loginScene = scene
		ev.LoginSceneSet = true
		return
	}
	if scene.CanKeep(m.scene) {
		ev.SceneKept = true
		return
	}
	m.scene = scene
	ev.SceneChanged = true
}

// followScene recentres a normal scene the player is about to walk
// off, following GatewaySession.followScene. tile is the frame tile,
// before any exact-move placement.
func (m *EntityMirror) followScene(tile Tile, ev *Event) {
	if m.scene == nil || m.scene.Kind != SceneNormal {
		return
	}
	if m.onDeck != nil && m.onDeck(tile.X, tile.Z) {
		return
	}
	localX, localZ := m.scene.Local(tile)
	inside := func(v int) bool { return v >= SceneEdgeTiles && v < SceneTiles-SceneEdgeTiles }
	if inside(localX) && inside(localZ) {
		return
	}
	scene := &Scene{Kind: SceneNormal, ZoneX: tile.X >> 3, ZoneZ: tile.Z >> 3}
	if scene.CanKeep(m.scene) {
		return
	}
	m.scene = scene
	ev.SceneChanged = true
	ev.SceneFollowed = true
}

func decodeRebuildNormal(payload []byte) (*Scene, error) {
	r := &byteReader{data: payload}
	zoneX, err := r.u16()
	if err != nil {
		return nil, err
	}
	zoneZ, err := r.u16()
	if err != nil {
		return nil, err
	}
	keep, err := r.u8()
	if err != nil {
		return nil, err
	}
	keys, err := r.xteaKeys()
	if err != nil {
		return nil, err
	}
	if r.remaining() != 0 {
		return nil, fmt.Errorf("session: rebuild normal has %d trailing bytes", r.remaining())
	}
	// The normal form's byte is inverted: 1 keeps the scene, 0 forces
	// a reload (protocol.EncodeRebuildNormal).
	return &Scene{Kind: SceneNormal, ZoneX: zoneX, ZoneZ: zoneZ, Reload: keep == 0, XTEAKeys: keys}, nil
}

func decodeRebuildRegion(payload []byte) (*Scene, error) {
	r := &byteReader{data: payload}
	zoneZ, err := r.u16()
	if err != nil {
		return nil, err
	}
	reload, err := r.u8()
	if err != nil {
		return nil, err
	}
	zoneX, err := r.u16()
	if err != nil {
		return nil, err
	}
	keyCount, err := r.u16()
	if err != nil {
		return nil, err
	}
	scene := &Scene{Kind: SceneRegion, ZoneX: zoneX, ZoneZ: zoneZ, Reload: reload != 0, HasZones: true}
	bits := &bitReader{data: payload, offset: r.offset * 8}
	for level := 0; level < 4; level++ {
		for x := 0; x < 13; x++ {
			for z := 0; z < 13; z++ {
				present, err := bits.read(1)
				if err != nil {
					return nil, err
				}
				if present == 0 {
					scene.Zones[level][x][z] = -1
					continue
				}
				zone, err := bits.read(26)
				if err != nil {
					return nil, err
				}
				scene.Zones[level][x][z] = int32(zone)
			}
		}
	}
	r.offset = (bits.offset + 7) / 8
	keys, err := r.xteaKeysCount(keyCount)
	if err != nil {
		return nil, err
	}
	if r.remaining() != 0 {
		return nil, fmt.Errorf("session: rebuild region has %d trailing bytes", r.remaining())
	}
	scene.XTEAKeys = keys
	return scene, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

var errShort = errors.New("session: unexpected end of packet")

// Walk and run step tables, in wire order: walk directions run
// south-west to north-east row by row; run codes are the 16 two-step
// offsets. They invert protocol.EncodePlayerSync's direction tables.
var (
	walkDX = [8]int{-1, 0, 1, -1, 1, -1, 0, 1}
	walkDZ = [8]int{-1, -1, -1, 0, 0, 1, 1, 1}
	runDX  = [16]int{-2, -1, 0, 1, 2, -2, 2, -2, 2, -2, 2, -2, -1, 0, 1, 2}
	runDZ  = [16]int{-2, -2, -2, -2, -2, -1, -1, 0, 0, 1, 1, 2, 2, 2, 2, 2}
)

func (m *EntityMirror) applyPlayerSync(payload []byte, ev *Event) error {
	if len(payload) < 12 {
		return fmt.Errorf("session: player sync payload is %d bytes, want at least 12", len(payload))
	}
	baseX := int(binary.BigEndian.Uint16(payload[0:2]))
	baseZ := int(binary.BigEndian.Uint16(payload[2:4]))
	localIndex := int(binary.BigEndian.Uint16(payload[4:6]))
	cycle := int32(binary.BigEndian.Uint32(payload[6:10]))
	syncLen := int(binary.BigEndian.Uint16(payload[10:12]))
	if 12+syncLen > len(payload) {
		return fmt.Errorf("session: player sync length %d overruns %d-byte payload", syncLen, len(payload))
	}
	if err := m.checkIndex(localIndex); err != nil {
		return err
	}
	if m.sync.localIndex != -1 && m.sync.localIndex != localIndex {
		return fmt.Errorf("session: player sync local index changed %d to %d", m.sync.localIndex, localIndex)
	}

	// Decode into a clone; commit only once the whole frame, blocks
	// and trailer included, has parsed.
	st := m.sync
	first := !m.entered
	if st.localIndex == -1 {
		st.localIndex = localIndex
		st.active[localIndex] = true
	}
	prevTile := Tile{X: st.x[localIndex], Z: st.z[localIndex], Level: st.level[localIndex]}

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
	movement := MovementNone
	worldViewAdds := 0

	readExternal := func(index int) (bool, error) { return false, nil }
	var readExternalRec func(index int) (bool, error)
	readExternalRec = func(index int) (bool, error) {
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
				if _, err := readExternalRec(index); err != nil {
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
			ev.PlayersAdded++
			return true, nil
		case 1:
			delta, err := bits.read(2)
			if err != nil {
				return false, err
			}
			newLevel := (level0 + int(delta)) & 3
			st.regions[index] = (newLevel << 28) | (packed0 & 0x0FFFFFFF)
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
	readExternal = readExternalRec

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
			ev.PlayersRemoved++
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
			if index == localIndex {
				movement = MovementWalk
			}
		case 2:
			code, err := bits.read(4)
			if err != nil {
				return err
			}
			st.x[index] += runDX[code]
			st.z[index] += runDZ[code]
			if index == localIndex {
				movement = MovementRun
			}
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
			ev.PlayersTeleported++
			if index == localIndex {
				movement = MovementTeleport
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

	// Update blocks follow the bit stream, in update order. Every
	// block is decoded to advance the reader; only self is retained,
	// plus each exact move's end tile, which TSPS counts the next
	// frame's deltas from.
	blocksStart := bits.byteOffset()
	if blocksStart > syncLen {
		return errShort
	}
	br := &byteReader{data: payload[12+blocksStart : 12+syncLen]}
	var selfUpdate *SelfUpdate
	exactEnds := map[int][2]int{}
	for _, index := range updates {
		block, err := decodePlayerBlock(br)
		if err != nil {
			return err
		}
		if block.ExactMove != nil && st.active[index] {
			exactEnds[index] = [2]int{st.x[index] + block.ExactMove.EndDX, st.z[index] + block.ExactMove.EndDZ}
		}
		if index == localIndex {
			selfUpdate = block
		}
	}
	if br.remaining() != 0 {
		return fmt.Errorf("session: player sync has %d trailing block bytes", br.remaining())
	}
	ev.UpdateBlocks = len(updates)
	ev.WorldViewAdds = worldViewAdds

	// The fine-position trailer: absent on the initial sync, otherwise
	// a count and that many 18-byte positions.
	var fine *FinePosition
	if trailer := payload[12+syncLen:]; len(trailer) > 0 {
		if len(trailer) < 2 {
			return errShort
		}
		count := int(binary.BigEndian.Uint16(trailer[0:2]))
		if len(trailer) != 2+count*18 {
			return fmt.Errorf("session: fine trailer is %d bytes for %d positions", len(trailer), count)
		}
		for i := 0; i < count; i++ {
			f, index, err := decodeFine(trailer[2+i*18 : 2+(i+1)*18])
			if err != nil {
				return err
			}
			if index == localIndex {
				fine = f
			}
		}
	}

	frameTile := Tile{X: st.x[localIndex], Z: st.z[localIndex], Level: st.level[localIndex]}
	for index, end := range exactEnds {
		st.x[index], st.z[index] = end[0], end[1]
	}
	tile := Tile{X: st.x[localIndex], Z: st.z[localIndex], Level: st.level[localIndex]}

	// Commit.
	m.sync = st
	m.index = localIndex
	m.cycle, m.baseX, m.baseZ = cycle, baseX, baseZ
	m.frames++
	m.tile, m.hasTile = tile, true
	m.movement = movement
	m.stepDX, m.stepDZ = frameTile.X-prevTile.X, frameTile.Z-prevTile.Z
	if first {
		// The entering step is from the decoder's 0,0, not a real step.
		m.stepDX, m.stepDZ = 0, 0
		m.entered = true
		m.pending = true
		ev.FirstFrame = true
		if m.loginScene != nil {
			m.scene = m.loginScene
		} else {
			m.scene = &Scene{Kind: SceneNormal, ZoneX: frameTile.X >> 3, ZoneZ: frameTile.Z >> 3}
		}
	}
	m.onDeckNow = m.onDeck != nil && m.onDeck(tile.X, tile.Z)
	if !m.onDeckNow {
		m.mainLevel = tile.Level
	}
	switch movement {
	case MovementWalk:
		m.moveType = 1
	case MovementRun:
		m.moveType = 2
	}
	m.update = selfUpdate
	if selfUpdate != nil {
		if selfUpdate.MovementType != nil {
			m.moveType = *selfUpdate.MovementType
		}
		if selfUpdate.FaceDirection != nil {
			m.faceDirection = clonePtr(selfUpdate.FaceDirection)
		}
		if selfUpdate.FaceEntity != nil {
			m.faceEntity = clonePtr(selfUpdate.FaceEntity)
		}
		if selfUpdate.Appearance != nil {
			m.setAppearance(selfUpdate.Appearance)
			ev.AppearanceChanged = true
		}
		if selfUpdate.ForcedChat != nil && m.pendingChat != nil {
			selfUpdate.ForcedChatSuppressed = true
		}
		ev.ResetPath = selfUpdate.ResetPath
		ev.ExactMove = selfUpdate.ExactMove != nil
	}
	if fine != nil {
		m.fine = fine
	}
	ev.Handled = true
	ev.Moved = movement != MovementNone
	ev.Teleported = movement == MovementTeleport || ev.ResetPath
	m.followScene(frameTile, ev)
	return nil
}

func signed5(v int) int {
	if v > 15 {
		return v - 32
	}
	return v
}

func readSkip(bits *bitReader) (int, error) {
	kind, err := bits.read(2)
	if err != nil {
		return 0, err
	}
	switch kind {
	case 0:
		return 0, nil
	case 1:
		v, err := bits.read(5)
		return int(v), err
	case 2:
		v, err := bits.read(8)
		return int(v), err
	default:
		v, err := bits.read(11)
		return int(v), err
	}
}

// Player update-block mask bits, as protocol.EncodePlayerSync writes
// them. The 0x80 and 0x4000 bits are mask framing, not fields.
const (
	maskForcedChat    = 0x01
	maskFaceDir       = 0x02
	maskAppearance    = 0x04
	maskAnimation     = 0x08
	maskHit           = 0x20
	maskFaceEntity    = 0x40
	maskTint          = 0x200
	maskForceMovement = 0x400
	maskMovementType  = 0x1000
	maskMovementFlag  = 0x2000
	maskSpotAnim      = 0x10000

	maskKnown = maskForcedChat | maskFaceDir | maskAppearance | maskAnimation |
		maskHit | maskFaceEntity | maskTint | maskForceMovement |
		maskMovementType | maskMovementFlag | maskSpotAnim
)

// decodePlayerBlock reads one player update block in wire order,
// undoing the OSRS byte transforms.
func decodePlayerBlock(r *byteReader) (*SelfUpdate, error) {
	block := &SelfUpdate{}
	mask, err := r.mask()
	if err != nil {
		return nil, err
	}
	if unknown := mask &^ maskKnown &^ 0x4080; unknown != 0 {
		return nil, fmt.Errorf("session: player update block has unknown mask bits %#x", unknown)
	}
	if mask&maskForcedChat != 0 {
		text, err := r.str()
		if err != nil {
			return nil, err
		}
		block.ForcedChat = &text
	}
	if mask&maskFaceDir != 0 {
		v, err := r.u16le()
		if err != nil {
			return nil, err
		}
		v &= 2047
		block.FaceDirection = &v
	}
	if mask&maskFaceEntity != 0 {
		low, err := r.u16()
		if err != nil {
			return nil, err
		}
		high, err := r.u8()
		if err != nil {
			return nil, err
		}
		target := (high << 16) | low
		if target == 0xFFFFFF {
			target = -1
		}
		block.FaceEntity = &target
	}
	if mask&maskAnimation != 0 {
		id, err := r.u16leA()
		if err != nil {
			return nil, err
		}
		delay, err := r.u8()
		if err != nil {
			return nil, err
		}
		block.Animation = &Animation{ID: noneAsMinusOne(id), Delay: delay}
	}
	if mask&maskHit != 0 {
		if err := decodeHits(r, block); err != nil {
			return nil, err
		}
	}
	if mask&maskMovementType != 0 {
		v, err := r.u8c()
		if err != nil {
			return nil, err
		}
		block.MovementType = &v
	}
	if mask&maskAppearance != 0 {
		length, err := r.u8c()
		if err != nil {
			return nil, err
		}
		raw, err := r.bytes(length)
		if err != nil {
			return nil, err
		}
		appearance, err := decodeAppearance(raw)
		if err != nil {
			return nil, err
		}
		block.Appearance = appearance
	}
	if mask&maskForceMovement != 0 {
		move, err := decodeExactMove(r)
		if err != nil {
			return nil, err
		}
		block.ExactMove = move
	}
	if mask&maskMovementFlag != 0 {
		speed, err := r.u8s()
		if err != nil {
			return nil, err
		}
		if speed == TeleportMoveSpeed {
			block.ResetPath = true
		} else {
			block.TemporaryMoveSpeed = &speed
		}
	}
	if mask&maskSpotAnim != 0 {
		count, err := r.u8a()
		if err != nil {
			return nil, err
		}
		for i := 0; i < count; i++ {
			slot, err := r.u8()
			if err != nil {
				return nil, err
			}
			id, err := r.u16()
			if err != nil {
				return nil, err
			}
			packed, err := r.intME()
			if err != nil {
				return nil, err
			}
			block.SpotAnims = append(block.SpotAnims, SpotAnim{
				Slot: slot, ID: noneAsMinusOne(id),
				Height: int(uint32(packed) >> 16), Delay: int(uint32(packed) & 0xFFFF),
			})
		}
	}
	if mask&maskTint != 0 {
		start, err := r.u16le()
		if err != nil {
			return nil, err
		}
		end, err := r.u16le()
		if err != nil {
			return nil, err
		}
		hue, err := r.u8s()
		if err != nil {
			return nil, err
		}
		saturation, err := r.u8()
		if err != nil {
			return nil, err
		}
		lightness, err := r.u8a()
		if err != nil {
			return nil, err
		}
		weight, err := r.u8c()
		if err != nil {
			return nil, err
		}
		block.Tint = &Tint{StartCycle: start, EndCycle: end, Hue: hue,
			Saturation: saturation, Lightness: lightness, Weight: weight}
	}
	return block, nil
}

func decodeHits(r *byteReader, block *SelfUpdate) error {
	hitCount, err := r.u8c()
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
		block.Hits = append(block.Hits, Hit{Type: hitType, Damage: damage, Delay: delay})
	}
	barCount, err := r.u8c()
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
			block.Headbars = append(block.Headbars, Headbar{ID: id, Remove: true})
			continue
		}
		delay, err := r.smart()
		if err != nil {
			return err
		}
		fill, err := r.u8()
		if err != nil {
			return err
		}
		endFill := fill
		if duration > 0 {
			if endFill, err = r.u8s(); err != nil {
				return err
			}
		}
		block.Headbars = append(block.Headbars, Headbar{
			ID: id, Duration: duration, Delay: delay, Fill: fill, EndFill: endFill,
		})
	}
	return nil
}

func decodeExactMove(r *byteReader) (*ExactMove, error) {
	startX, err := r.u8s()
	if err != nil {
		return nil, err
	}
	startZ, err := r.u8()
	if err != nil {
		return nil, err
	}
	endX, err := r.u8()
	if err != nil {
		return nil, err
	}
	endZ, err := r.u8a()
	if err != nil {
		return nil, err
	}
	startCycle, err := r.u16a()
	if err != nil {
		return nil, err
	}
	endCycle, err := r.u16()
	if err != nil {
		return nil, err
	}
	direction, err := r.u16leA()
	if err != nil {
		return nil, err
	}
	return &ExactMove{
		StartDX: int(int8(startX)), StartDZ: int(int8(startZ)),
		EndDX: int(int8(endX)), EndDZ: int(int8(endZ)),
		StartCycle: startCycle, EndCycle: endCycle, Direction: direction & 2047,
	}, nil
}

// decodeAppearance reads the full appearance block. The trailing
// int32s are each optional, as older servers omit them.
func decodeAppearance(raw []byte) (*Appearance, error) {
	r := &byteReader{data: raw}
	a := newAppearance(AppearanceBlock)
	var err error
	if a.Gender, err = r.u8(); err != nil {
		return nil, err
	}
	skull, err := r.u8()
	if err != nil {
		return nil, err
	}
	if skull != 0xFF {
		a.Skull = skull
	}
	prayer, err := r.u8()
	if err != nil {
		return nil, err
	}
	if prayer != 0xFF {
		a.Prayer = prayer
	}
	if r.peek() == 0xFF && r.peekAt(1) == 0xFF {
		if _, err := r.u16(); err != nil {
			return nil, err
		}
		if a.NpcID, err = r.u16(); err != nil {
			return nil, err
		}
	} else {
		// The worn-slot row is written twice; the second copy repeats
		// the first and is read and discarded.
		for copy := 0; copy < 2; copy++ {
			for slot := 0; slot < WornSlots; slot++ {
				if r.peek() == 0 {
					if _, err := r.u8(); err != nil {
						return nil, err
					}
					continue
				}
				value, err := r.u16()
				if err != nil {
					return nil, err
				}
				if copy > 0 {
					continue
				}
				if value >= 2048 {
					a.Objs[slot] = value - 2048
				} else {
					a.Kits[slot] = value - 256
				}
			}
		}
		for slot, kitSlot := range kitSlotByWornSlot {
			if kitSlot >= 0 && a.Kits[slot] >= 0 {
				a.IdentKits[kitSlot] = a.Kits[slot]
			}
		}
	}
	a.Colours = make([]int, 5)
	for i := range a.Colours {
		if a.Colours[i], err = r.u8(); err != nil {
			return nil, err
		}
	}
	for i := range a.Animations {
		v, err := r.u16()
		if err != nil {
			return nil, err
		}
		a.Animations[i] = noneAsMinusOne(v)
	}
	if a.Name, err = r.str(); err != nil {
		return nil, err
	}
	if a.CombatLevel, err = r.u8(); err != nil {
		return nil, err
	}
	if a.SkillLevel, err = r.u16(); err != nil {
		return nil, err
	}
	hidden, err := r.u8()
	if err != nil {
		return nil, err
	}
	a.Hidden = hidden != 0
	if a.Overrides, err = r.u16(); err != nil {
		return nil, err
	}
	for i := range a.NameExtras {
		if a.NameExtras[i], err = r.str(); err != nil {
			return nil, err
		}
	}
	if a.Pronouns, err = r.u8(); err != nil {
		return nil, err
	}
	trailer := []*int{&a.AmmoQuantity, &a.Ammo, &a.Ring, &a.WeaponQuantity}
	for _, field := range trailer {
		if r.remaining() < 4 {
			break
		}
		v, err := r.i32()
		if err != nil {
			return nil, err
		}
		*field = v
	}
	return a, nil
}

func noneAsMinusOne(v int) int {
	if v == 0xFFFF {
		return -1
	}
	return v
}

// bitReader reads MSB-first bits, as the sync bit stream packs them.
type bitReader struct {
	data   []byte
	offset int // in bits
}

func (b *bitReader) read(count int) (uint32, error) {
	if b.offset+count > len(b.data)*8 {
		return 0, errShort
	}
	var value uint32
	for i := 0; i < count; i++ {
		bit := (b.data[b.offset>>3] >> (7 - (b.offset & 7))) & 1
		value = value<<1 | uint32(bit)
		b.offset++
	}
	return value, nil
}

func (b *bitReader) alignToByte() {
	b.offset = (b.offset + 7) &^ 7
}

func (b *bitReader) byteOffset() int { return (b.offset + 7) / 8 }

// byteReader is a bounds-checked cursor with the OSRS byte transforms
// the update blocks use: A is +128, C is negation, S is 128-value.
type byteReader struct {
	data   []byte
	offset int
}

func (r *byteReader) remaining() int { return len(r.data) - r.offset }

func (r *byteReader) peek() int { return r.peekAt(0) }

func (r *byteReader) peekAt(ahead int) int {
	if r.offset+ahead >= len(r.data) {
		return -1
	}
	return int(r.data[r.offset+ahead])
}

func (r *byteReader) u8() (int, error) {
	if r.offset >= len(r.data) {
		return 0, errShort
	}
	v := int(r.data[r.offset])
	r.offset++
	return v, nil
}

func (r *byteReader) u8a() (int, error) { v, err := r.u8(); return (v - 128) & 0xFF, err }
func (r *byteReader) u8c() (int, error) { v, err := r.u8(); return (-v) & 0xFF, err }
func (r *byteReader) u8s() (int, error) { v, err := r.u8(); return (128 - v) & 0xFF, err }

func (r *byteReader) u16() (int, error) {
	hi, err := r.u8()
	if err != nil {
		return 0, err
	}
	lo, err := r.u8()
	return hi<<8 | lo, err
}

func (r *byteReader) u16le() (int, error) {
	lo, err := r.u8()
	if err != nil {
		return 0, err
	}
	hi, err := r.u8()
	return lo | hi<<8, err
}

// u16leA: low byte +128 first. u16a: high byte, then low byte +128.
func (r *byteReader) u16leA() (int, error) {
	lo, err := r.u8()
	if err != nil {
		return 0, err
	}
	hi, err := r.u8()
	return ((lo - 128) & 0xFF) | hi<<8, err
}

func (r *byteReader) u16a() (int, error) {
	hi, err := r.u8()
	if err != nil {
		return 0, err
	}
	lo, err := r.u8()
	return hi<<8 | ((lo - 128) & 0xFF), err
}

func (r *byteReader) i32() (int, error) {
	hi, err := r.u16()
	if err != nil {
		return 0, err
	}
	lo, err := r.u16()
	return int(int32(hi<<16 | lo)), err
}

// intME: bytes 2, 1, 4, 3 of the big-endian value.
func (r *byteReader) intME() (int, error) {
	raw, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return int(raw[2])<<24 | int(raw[3])<<16 | int(raw[0])<<8 | int(raw[1]), nil
}

func (r *byteReader) smart() (int, error) {
	if r.peek() < 0 {
		return 0, errShort
	}
	if r.peek() < 128 {
		return r.u8()
	}
	v, err := r.u16()
	return v - 32768, err
}

func (r *byteReader) str() (string, error) {
	start := r.offset
	for r.offset < len(r.data) && r.data[r.offset] != 0 {
		r.offset++
	}
	if r.offset >= len(r.data) {
		return "", errors.New("session: unterminated packet string")
	}
	// Latin1 bytes map one-to-one to runes.
	runes := make([]rune, r.offset-start)
	for i, b := range r.data[start:r.offset] {
		runes[i] = rune(b)
	}
	r.offset++
	return string(runes), nil
}

func (r *byteReader) bytes(n int) ([]byte, error) {
	if n < 0 || r.offset+n > len(r.data) {
		return nil, errShort
	}
	out := append([]byte(nil), r.data[r.offset:r.offset+n]...)
	r.offset += n
	return out, nil
}

// mask reads an update mask: one byte, a second when bit 0x80 is set,
// a third when 0x4000 is.
func (r *byteReader) mask() (int, error) {
	mask, err := r.u8()
	if err != nil {
		return 0, err
	}
	if mask&0x80 != 0 {
		v, err := r.u8()
		if err != nil {
			return 0, err
		}
		mask |= v << 8
	}
	if mask&0x4000 != 0 {
		v, err := r.u8()
		if err != nil {
			return 0, err
		}
		mask |= v << 16
	}
	return mask, nil
}

func (r *byteReader) countedBytes() ([]int, error) {
	count, err := r.u8()
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, count)
	for i := 0; i < count; i++ {
		v, err := r.u8()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (r *byteReader) countedShorts() ([]int, error) {
	count, err := r.u8()
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, count)
	for i := 0; i < count; i++ {
		v, err := r.u16()
		if err != nil {
			return nil, err
		}
		out = append(out, int(int16(v)))
	}
	return out, nil
}

func (r *byteReader) xteaKeys() ([][4]int32, error) {
	count, err := r.u16()
	if err != nil {
		return nil, err
	}
	return r.xteaKeysCount(count)
}

func (r *byteReader) xteaKeysCount(count int) ([][4]int32, error) {
	if count == 0 {
		return nil, nil
	}
	keys := make([][4]int32, count)
	for i := range keys {
		for j := range keys[i] {
			v, err := r.i32()
			if err != nil {
				return nil, err
			}
			keys[i][j] = int32(v)
		}
	}
	return keys, nil
}
