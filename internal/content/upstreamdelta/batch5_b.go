// This file (Worker B, Phase 143 batch 5) ports five
// areas/world entries, behaviour transcribed from
// tsps-main server/plugins (no verbatim imports; the
// respawn points/setters table is transcribed from
// world/data/respawn-points.json):
//
//   - areas/EnchantedValley (members): chopping its
//     trees never fells one; a level-scaled tree spirit
//     wakes beside the player, attacks, and leaves when
//     they walk more than three tiles away.
//   - world/DistantWorld (no members flag upstream):
//     public static NPC spawn previews for the optional
//     Distant World client plugin over the
//     "distant-world" plugin-message channel: paged
//     catalogs, local-NPC links, and key resolution.
//     It never widens NPC synchronization.
//   - world/RespawnPoints (no members flag upstream):
//     Lumbridge unless an NPC (Sir Tiffy Cashien,
//     Krystilia, Crefydd, Ferox, Asteros Arceuus,
//     Gloria) or the Knight Waves changed the point;
//     answers their transcript conditions, makes the
//     change on the confirming line/action/choice, and
//     places deaths and respawn-point items.
//   - world/TarSwampMushroom (members): Jump on the
//     rubber cap mushroom throws the player to the mud
//     pit; 9 bittercaps Fill it into the Mushy Bed for
//     a soft landing, otherwise 40-50 damage.
//   - areas/WaterbirthPressureDoors (members): the
//     three pressure-pad doors open from the west with
//     both pads held (two players, or a dropped pet
//     rock) and let players straight back out from the
//     east.
//
// Seam census (Go, HEAD f214604): none of the five had
// Go handling (no EnchantedValley/DistantWorld/
// RespawnPoints/TarSwampMushroom/WaterbirthPressureDoors
// or respawn-point/distant-world references in Go
// content; the respawn tile was always
// game.DefaultRespawnLocation, which the ring-of-dueling
// respawn option also reads directly — that consumer
// does not yet ask "respawn-point:location", a named
// gap below). The generic systems they ride already
// exist and are reused, not duplicated:
// "woodcutting:axe" (woodcutting.AxeRequest, the
// farming precedent), Api.SpawnNpc/RemoveNpc,
// OnObjectFirstClick, OnNpcDeath, player
// logout/disconnect, "network:plugin-message" (map
// payload, listeners) with protocol.EncodePluginMessage,
// definition.Store NPC spawns, cache
// GetNpc/ResolveNpc transforms, player LocalNPCs,
// OnNpcDialogueCondition/Variant, the
// npc-dialogue:line/action/choice custom events,
// "quest:is-complete", "colosseum:has-rank" (map
// payload, the jewellery precedent), "player:respawn"
// (game.PlayerRespawnEvent), the multi-chatbox prompt,
// OnItemDropPolicy, the ObjectManagerAPI
// (Get/Register/Deregister/ReplaceInPlace),
// game.ForceMovementTask, game.PlayAreaSound, and the
// hit queue's AddPendingDamage. Ids are from the
// upstream generated identifier classes (cache-derived:
// tree 16265, spirits 1861-1866, doors 8958-8960/8963,
// pet rock NPC 5983 / item 3695, mushroom item 6004,
// coins 995); the Tar Swamp varbits are gamevals
// resolved through SetDefinitionsBatch5B, as upstream
// resolves them through CacheDefinitions.getVarbitId.
//
// Wiring the coordinator must add (pluginwiring):
//   - SetDefinitionsBatch5B(defs): Tar Swamp varbit
//     gamevals (fossil_mushroom_bed,
//     fossil_activity_mushroombed) and DistantWorld's
//     NPC type/transform resolution. Unwired, the bed
//     state still works but its multiloc never flips,
//     and every catalog spawn is skipped (upstream's
//     getNpc-throws path), so catalogs come back empty.
//   - SetBatch5BRegion(world.RegionManager()): the
//     tree spirit's spawn-tile blocked check. Unwired,
//     every tile beside the player counts as free.
//   - SetBatch5BNpcSpawns(store.NPCSpawns()): the
//     DistantWorld catalog source (upstream
//     NpcSpawnDefinition.all). Unwired, catalog
//     requests answer supported:false (fail closed)
//     and resolve requests go unanswered.
//   - SetBatch5BPlayers(func() []*game.Player {
//     return world.Players().All() }): Waterbirth pad
//     holders. Unwired, only the opener counts as
//     standing on a pad, so the west doors need the
//     pet rock plus the opener.
//   - SetBatch5BNpcs(world.NPCs().All): DistantWorld's
//     world-identity check for local NPCs. Unwired,
//     that one check is skipped (LocalNPCs is already
//     world-maintained).
//   - SetBatch5BMembersWorld(worldDef.MembersWorld):
//     a members respawn point on a free world reads as
//     Lumbridge. Default is a free-to-play world (the
//     SetBatch2BMembersWorld precedent).
//     No other wiring: the ObjectManager, NPC
//     spawner/remover, task manager, multi-chatbox
//     prompt and boat manager are read through the Api /
//     Core seams the coordinator already installs.
//
// Deviations and named gaps:
//   - TarSwampMushroom holdLogout: upstream holds the
//     Logout button mid-jump (onCanLogout). Go has no
//     onCanLogout hub family yet (plugins/hooks.go:
//     the gate helper exists, no emit or call site),
//     so the button is not held; landOnLogout still
//     finishes the jump before the save, which is the
//     half that protects the saved tile.
//   - RespawnPoints choice prompt: Go's
//     NpcDialogueChoiceEvent carries no prompt, so
//     Gloria's "Yes." cannot be told apart by prompt
//     alone. Her two Yes prompts are gated by our own
//     condition answers (Fortis prompt only when the
//     point is not Fortis, Lumbridge prompt only when
//     it is), so a typed Yes sets Fortis only from a
//     non-Fortis point and the Lumbridge return still
//     happens on her "Thanks." line; reachable
//     behaviour matches upstream. A map payload that
//     carries "prompt" is matched on it exactly.
//   - RespawnPoints consumers: "respawn-point:location"
//     is answered for typed and map payloads, but the
//     already-ported ring-of-dueling respawn option
//     (jewellery) still reads
//     game.DefaultRespawnLocation directly, and ring
//     of life / escape crystal / ring of returning /
//     Knight Waves Camelot grant producers are not in
//     this file; they pick the point up by emitting
//     the events above when ported. Merlin's
//     change-back dialogue is not built upstream
//     either.
//   - EnchantedValley guardians' reduced combat XP
//     and fire-spell weakness are not built upstream
//     (shared combat paths), so not here either.
//   - DistantWorld: an NPC definition whose transforms
//     list is present-but-empty resolves as
//     untransformed (Go cannot tell empty from absent;
//     cache decode yields at least the default entry),
//     and resolved typeId is the NPC's ContentID
//     (upstream getContentId(player) has no per-player
//     term in Go). The catalog index is built when
//     SetBatch5BNpcSpawns is called, not keyed on the
//     definitions array's identity as upstream's
//     WeakMap does; re-calling the setter rebuilds it
//     and drops every player's coverage/snapshot.
//   - WaterbirthPressureDoors: with no ObjectManager
//     installed the doors claim the click and do
//     nothing (fail closed); with no NPC spawner the
//     pet rock drop is not claimed, so the rock drops
//     to the ground as an ordinary item instead of
//     vanishing. Removing a rock NPC in the same tick
//     it spawned inherits Api.RemoveNpc's add-queue
//     gap (plugins/removenpc.go).
package upstreamdelta

import (
	"encoding/json"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Transcribed ids (upstream identifier classes,
// cache-derived).
const (
	batch5bCoinsID       = 995   // COINS
	batch5bMushroomID    = 6004  // MUSHROOM (bittercap)
	batch5bPetRockItemID = 3695  // PET_ROCK
	batch5bPetRockNPCID  = 5983  // <col=ff9040>Pet rock</col>
	batch5bValleyTreeID  = 16265 // TREE_101
	batch5bSpamChatType  = 105   // ChatType.SPAM
)

// Batch5BRegion is the region-collision surface the
// tree spirit's spawn-tile check reads (upstream
// core.RegionManager.blocked(tile, area)). The world's
// *game.RegionManager satisfies it directly.
type Batch5BRegion interface {
	BlockedInArea(pos game.Location, area *game.PrivateArea) bool
}

// batch5bState is batch 5 worker B's shared state.
type batch5bState struct {
	api  *plugins.Api
	emit func(name string, payload any)

	scheduleDelay func(delay int, fn func()) func() // test seam; nil = task manager
	rand          func() float64                    // test seam; nil = math/rand
	nowMillis     func() int64                      // test seam; nil = wall clock
	spawnNpc      func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeNpc     func(npc *game.NPC) bool
	objects       plugins.ObjectManagerAPI // test seam; nil = api's
	prompt        func(player *game.Player, title string, pairs ...any) bool
	areaSound     func(opts game.PlayAreaSoundOptions) // test seam; nil = game.PlayAreaSound
	forceMove     func(player *game.Player, fm *game.ForceMovement)
	boatAboard    func(player *game.Player) bool // test seam; nil = Core sailing
	npcType       func(id int) *batch5bDistantType
	resolveType   func(id int, player *game.Player) *batch5bDistantType

	region       Batch5BRegion // wiring seam; nil = nothing blocked
	players      func() []*game.Player
	npcs         func() []*game.NPC
	defs         *cache.CacheDefinitions // wiring seam; nil = no cache reads
	membersWorld bool                    // wiring seam; false = free world

	tarBedVarbit    int // fossil_mushroom_bed, -1 unresolved
	tarFilledVarbit int // fossil_activity_mushroombed, -1 unresolved

	guardedTrees map[string]*batch5bSpirit
	waking       map[string]bool
	spiritTrees  map[*game.NPC]string

	distantIndex    map[batch5bRegionKey][]*batch5bDistantRow
	distantSpawnsIn bool
	distantRequests map[*game.Player]*batch5bDistantState

	jumping map[*game.Player]*batch5bJump

	rocks     map[string]*batch5bRock
	openDoors map[int]*batch5bDoorState
}

func newBatch5bState() *batch5bState {
	return &batch5bState{
		tarBedVarbit:    -1,
		tarFilledVarbit: -1,
		guardedTrees:    map[string]*batch5bSpirit{},
		waking:          map[string]bool{},
		spiritTrees:     map[*game.NPC]string{},
		distantRequests: map[*game.Player]*batch5bDistantState{},
		jumping:         map[*game.Player]*batch5bJump{},
		rocks:           map[string]*batch5bRock{},
		openDoors:       map[int]*batch5bDoorState{},
	}
}

var batch5b = newBatch5bState()

func (s *batch5bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch5bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch5B installs the cache definitions
// and resolves the Tar Swamp varbit gamevals. The
// coordinator wiring must call it before hub load.
func SetDefinitionsBatch5B(defs *cache.CacheDefinitions) {
	batch5b.defs = defs
	batch5b.tarBedVarbit = -1
	batch5b.tarFilledVarbit = -1
	if defs == nil {
		return
	}
	if id, ok, err := defs.GetVarbitId("fossil_mushroom_bed"); err == nil && ok {
		batch5b.tarBedVarbit = id
	}
	if id, ok, err := defs.GetVarbitId("fossil_activity_mushroombed"); err == nil && ok {
		batch5b.tarFilledVarbit = id
	}
}

// SetBatch5BRegion installs the region-collision
// surface the tree spirit's spawn-tile check reads.
// The coordinator wiring must call it before hub load.
func SetBatch5BRegion(region Batch5BRegion) { batch5b.region = region }

// SetBatch5BPlayers installs the world player list the
// Waterbirth pad check scans (upstream
// core.World.getPlayers). The coordinator wiring must
// call it before hub load.
func SetBatch5BPlayers(fn func() []*game.Player) { batch5b.players = fn }

// SetBatch5BNpcs installs the world NPC list
// DistantWorld's local-NPC identity check scans
// (upstream core.World.getNpcs). The coordinator
// wiring must call it before hub load.
func SetBatch5BNpcs(fn func() []*game.NPC) { batch5b.npcs = fn }

// SetBatch5BMembersWorld installs the members-world
// flag RespawnPoints reads (upstream
// WorldDefinition.isMembersWorld()). The coordinator
// must call it before hub load; the default is a
// free-to-play world.
func SetBatch5BMembersWorld(members bool) { batch5b.membersWorld = members }

// batch5bSchedule runs fn after delay ticks (upstream
// Task(delay)) and returns a cancel func; without a
// task manager the action never runs.
func (s *batch5bState) batch5bSchedule(delay int, fn func()) func() {
	if s.scheduleDelay != nil {
		return s.scheduleDelay(delay, fn)
	}
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			task := game.NewTask(delay, func(int64) bool {
				fn()
				return true
			})
			manager.Schedule(task)
			return task.Stop
		}
	}
	return func() {}
}

func (s *batch5bState) batch5bRand() float64 {
	if s.rand != nil {
		return s.rand()
	}
	return rand.Float64()
}

func (s *batch5bState) batch5bNow() int64 {
	if s.nowMillis != nil {
		return s.nowMillis()
	}
	return time.Now().UnixMilli()
}

func (s *batch5bState) batch5bSpawnNpc(id int, loc game.Location, owner *game.Player) *game.NPC {
	if s.spawnNpc != nil {
		return s.spawnNpc(id, loc, owner)
	}
	if s.api != nil {
		return s.api.SpawnNpc(id, loc, owner)
	}
	return nil
}

func (s *batch5bState) batch5bRemoveNpc(npc *game.NPC) bool {
	if s.removeNpc != nil {
		return s.removeNpc(npc)
	}
	if s.api != nil {
		return s.api.RemoveNpc(npc)
	}
	return false
}

func (s *batch5bState) batch5bObjects() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

func (s *batch5bState) batch5bPrompt(player *game.Player, title string, pairs ...any) bool {
	if s.prompt != nil {
		return s.prompt(player, title, pairs...)
	}
	if s.api != nil {
		return s.api.SendMultiChatboxPrompt(player, title, pairs...)
	}
	return false
}

func (s *batch5bState) batch5bPlayAreaSound(opts game.PlayAreaSoundOptions) {
	if s.areaSound != nil {
		s.areaSound(opts)
		return
	}
	game.PlayAreaSound(opts)
}

// batch5bForceMove runs the east-door glide: upstream
// ForceMovementTask(player, 1, movement) on the task
// manager. Without one the glide never lands (the door
// still opens and shuts).
func (s *batch5bState) batch5bForceMove(player *game.Player, fm *game.ForceMovement) {
	if s.forceMove != nil {
		s.forceMove(player, fm)
		return
	}
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			manager.Schedule(game.NewForceMovementTask(player, 1, fm).Task())
		}
	}
}

func (s *batch5bState) batch5bBoatAboard(player *game.Player) bool {
	if s.boatAboard != nil {
		return s.boatAboard(player)
	}
	if s.api == nil {
		return false
	}
	core := s.api.Core()
	if core == nil {
		return false
	}
	sailing := core.Sailing()
	if sailing == nil {
		return false
	}
	manager := sailing.BoatManager()
	return manager != nil && manager.GetBoatAboard(&player.Mobile) != nil
}

func batch5bHitpoints(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// batch5bAttrInt reads a numeric attribute (int in
// session, float64 after a JSON save round-trip).
func batch5bAttrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func (s *batch5bState) batch5bQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func init() {
	plugins.Register(EnchantedValleyPlugin)
	plugins.Register(DistantWorldPlugin)
	plugins.Register(RespawnPointsPlugin)
	plugins.Register(TarSwampMushroomPlugin)
	plugins.Register(WaterbirthPressureDoorsPlugin)
}

// ---------------------------------------------------------------------------
// EnchantedValley (areas/EnchantedValley.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch5bSpiritDespawnDistance = 3
	batch5bSpiritSpawnLine       = "Leave these woods and never return!"
	batch5bSpiritAlreadyOut      = "That tree spirit won't get any happier with you if you keep chopping trees!"
	batch5bSwingMessage          = "You swing your axe at the tree."
	batch5bNoAxeMessage          = "You need an axe to chop down this tree.<br>You do not have an axe which you have the woodcutting level to use."
)

// batch5bSpiritID is the spirit for a combat level
// (the Wiki's bands): cache NPCs 1861-1866.
func batch5bSpiritID(combatLevel int) int {
	switch {
	case combatLevel <= 10:
		return 1861 // TREE_SPIRIT_2
	case combatLevel <= 20:
		return 1862 // TREE_SPIRIT_3
	case combatLevel <= 40:
		return 1863 // TREE_SPIRIT_4
	case combatLevel <= 60:
		return 1864 // TREE_SPIRIT_5
	case combatLevel <= 90:
		return 1865 // TREE_SPIRIT_6
	default:
		return 1866 // TREE_SPIRIT_7
	}
}

type batch5bSpirit struct {
	npc    *game.NPC
	player *game.Player
}

func batch5bTileKey(loc game.Location) string {
	return strconv.Itoa(loc.X) + "," + strconv.Itoa(loc.Y) + "," + strconv.Itoa(loc.Z)
}

// batch5bSpiritAt is the tree's live spirit, dropping
// the entry if that NPC has gone.
func (s *batch5bState) batch5bSpiritAt(key string) *batch5bSpirit {
	entry := s.guardedTrees[key]
	if entry == nil {
		return nil
	}
	if entry.npc != nil && entry.npc.IsRegistered() {
		return entry
	}
	delete(s.guardedTrees, key)
	delete(s.spiritTrees, entry.npc)
	return nil
}

func (s *batch5bState) batch5bForgetSpirit(key string, entry *batch5bSpirit) {
	if s.guardedTrees[key] == entry {
		delete(s.guardedTrees, key)
	}
	if s.spiritTrees[entry.npc] == key {
		delete(s.spiritTrees, entry.npc)
	}
}

var batch5bAround = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

// batch5bSpiritSpawnTile is a free tile next to the
// player (as recorded), else next to the tree; never
// the player's own tile.
func (s *batch5bState) batch5bSpiritSpawnTile(tree game.Location, player *game.Player) (game.Location, bool) {
	origin := player.Location()
	area := player.PrivateArea()
	free := func(base game.Location) []game.Location {
		var tiles []game.Location
		for _, offset := range batch5bAround {
			tile := game.Location{X: base.X + offset[0], Y: base.Y + offset[1], Z: base.Z}
			if tile.Equals(origin) {
				continue
			}
			if s.region != nil && s.region.BlockedInArea(tile, area) {
				continue
			}
			tiles = append(tiles, tile)
		}
		return tiles
	}
	tiles := free(origin)
	if len(tiles) == 0 {
		tiles = free(tree)
	}
	if len(tiles) == 0 {
		return game.Location{}, false
	}
	index := int(s.batch5bRand() * float64(len(tiles)))
	if index >= len(tiles) {
		index = len(tiles) - 1
	}
	if index < 0 {
		index = 0
	}
	return tiles[index], true
}

// batch5bWatchSpirit watches the spirit every tick:
// gone with its player, or when they walk more than
// three tiles off.
func (s *batch5bState) batch5bWatchSpirit(key string, entry *batch5bSpirit) {
	s.batch5bSchedule(1, func() {
		if s.guardedTrees[key] != entry {
			return
		}
		npc, player := entry.npc, entry.player
		if !player.IsRegistered() || batch5bHitpoints(player) <= 0 ||
			npc == nil || !npc.IsRegistered() {
			s.batch5bForgetSpirit(key, entry)
			s.batch5bRemoveNpc(npc)
			return
		}
		if !npc.Location().IsWithinDistance(player.Location(), batch5bSpiritDespawnDistance) {
			s.batch5bForgetSpirit(key, entry)
			s.batch5bRemoveNpc(npc)
			return
		}
		s.batch5bWatchSpirit(key, entry)
	})
}

// batch5bWakeSpirit wakes the guardian for the tree
// the player tried to cut.
func (s *batch5bState) batch5bWakeSpirit(player *game.Player, key string, tree game.Location) bool {
	tile, ok := s.batch5bSpiritSpawnTile(tree, player)
	if !ok {
		return false
	}
	combatLevel := 0
	if player.Skills() != nil {
		combatLevel = player.Skills().CombatLevel()
	}
	npc := s.batch5bSpawnNpc(batch5bSpiritID(combatLevel), tile, player)
	if npc == nil {
		return false
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0) // wanderRadius: 0
	}
	entry := &batch5bSpirit{npc: npc, player: player}
	s.guardedTrees[key] = entry
	s.spiritTrees[npc] = key
	npc.ForceChat(batch5bSpiritSpawnLine)
	if combat := npc.GetCombat(); combat != nil {
		combat.Attack(&player.Mobile)
	}
	s.batch5bWatchSpirit(key, entry)
	return true
}

// batch5bChopValleyTree is Chop-down on an Enchanted
// Valley tree: the tree is never felled. The player
// swings at it, and on the next tick its first attempt
// wakes the guardian instead, unless the player has
// left that tile or the game.
func (s *batch5bState) batch5bChopValleyTree(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	request := &woodcutting.AxeRequest{Player: player}
	s.emitEvent("woodcutting:axe", request)
	if request.Axe == nil {
		player.SendMessage(batch5bNoAxeMessage)
		return true
	}
	tree := event.Location
	if event.Object != nil {
		tree = event.Object.Location()
	}
	key := batch5bTileKey(tree)
	if s.batch5bSpiritAt(key) != nil {
		player.SendMessage(batch5bSpiritAlreadyOut)
		return true
	}
	if s.waking[key] {
		return true
	}
	at := player.Location()
	player.SetPositionToFace(&tree)
	player.SendTypedMessage(batch5bSpamChatType, batch5bSwingMessage, "")
	player.PerformAnimation(request.Axe.AnimationID, 0)
	s.waking[key] = true
	s.batch5bSchedule(1, func() {
		delete(s.waking, key)
		if !player.IsRegistered() || batch5bHitpoints(player) <= 0 ||
			!player.Location().Equals(at) {
			return
		}
		if s.batch5bSpiritAt(key) != nil {
			return
		}
		s.batch5bWakeSpirit(player, key, tree)
	})
	return true
}

func (s *batch5bState) batch5bSpiritDied(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	key, ok := s.spiritTrees[event.NPC]
	if !ok {
		return
	}
	if entry := s.guardedTrees[key]; entry != nil {
		s.batch5bForgetSpirit(key, entry)
	}
}

func (s *batch5bState) batch5bSpiritPlayerGone(player *game.Player) {
	if player == nil {
		return
	}
	for key, entry := range s.guardedTrees {
		if entry.player != player {
			continue
		}
		s.batch5bForgetSpirit(key, entry)
		s.batch5bRemoveNpc(entry.npc)
	}
}

// EnchantedValleyPlugin is areas/EnchantedValley
// (members upstream).
var EnchantedValleyPlugin = plugins.Plugin{
	Name:        "EnchantedValley",
	Description: "Enchanted Valley's trees: chopping wakes a level-scaled tree spirit instead of cutting the tree.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5b.attach(api)
		api.OnObjectFirstClick([]int{batch5bValleyTreeID}, batch5b.batch5bChopValleyTree)
		api.OnNpcDeath(batch5b.batch5bSpiritDied)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				batch5b.batch5bSpiritPlayerGone(event.Player)
			}
		})
		api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
			if event != nil {
				batch5b.batch5bSpiritPlayerGone(event.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// DistantWorld (world/DistantWorld.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch5bDistantChannel            = "distant-world"
	batch5bDistantMaxRadius          = 1024
	batch5bDistantMaxSpawns          = 1024
	batch5bDistantPageSize           = 32
	batch5bDistantDefaultWander      = 5
	batch5bDistantMaxVisibleMaps     = 1024
	batch5bDistantMaxLocalLinks      = 255
	batch5bDistantCatalogInterval    = 2500 // ms
	batch5bDistantFullCatalog        = 5000 // ms
	batch5bDistantResolveInterval    = 750  // ms
	batch5bDistantDefaultRadius      = 256
	batch5bDistantMinRadius          = 32
	batch5bDistantMaxSpawnRadius     = 32
	batch5bDistantMaxSpawnDefinition = 100000
)

var batch5bDistantTagPattern = regexp.MustCompile(`<[^>]*>`)

type batch5bRegionKey struct {
	plane, x, y int
}

// batch5bDistantSpawn is one catalog spawn row as the
// client receives it, before typeId/name resolution.
type batch5bDistantSpawn struct {
	key      string
	x, y     int
	plane    int
	radius   int
	rotation int
}

type batch5bDistantRow struct {
	id     int
	mapID  int
	spawn  batch5bDistantSpawn
	cached map[string]any // resolved spawn incl. typeId/name
}

// batch5bDistantCandidate is one spawn inside a
// coverage square, with its distance from the square's
// centre for ordering.
type batch5bDistantCandidate struct {
	row      *batch5bDistantRow
	distance float64
}

type batch5bDistantCoverage struct {
	index      map[batch5bRegionKey][]*batch5bDistantRow
	key        string
	candidates []*batch5bDistantCandidate
	maps       map[int]bool
	preferred  map[int]bool // nil = never set
	types      map[int]*batch5bDistantType
}

type batch5bDistantType struct {
	id        int
	name      string
	models    []int
	hasModels bool // modelIds present (empty still counts)
	transform bool
}

type batch5bDistantCatalog struct {
	coverage  *batch5bDistantCoverage
	spawns    []map[string]any
	truncated bool
	revision  int64
	allowed   map[string]map[string]any
}

type batch5bDistantState struct {
	catalog  int64
	resolve  int64
	full     int64
	seenCat  bool
	seenRes  bool
	seenFull bool
	revision int64
	coverage *batch5bDistantCoverage
	snapshot *batch5bDistantCatalog
}

func batch5bDistantKey(id int, loc game.Location) string {
	return strconv.Itoa(id) + ":" + strconv.Itoa(loc.X) + ":" +
		strconv.Itoa(loc.Y) + ":" + strconv.Itoa(loc.Z)
}

// SetBatch5BNpcSpawns installs the static spawn
// definitions DistantWorld catalogs (upstream
// NpcSpawnDefinition.all) and builds its region index.
// The coordinator wiring must call it after the
// definition load; re-calling rebuilds the index and
// drops every player's coverage and snapshot.
func SetBatch5BNpcSpawns(spawns []definition.NpcSpawn) {
	batch5b.distantIndex = batch5bBuildDistantIndex(spawns)
	batch5b.distantSpawnsIn = true
	for _, state := range batch5b.distantRequests {
		state.coverage = nil
		state.snapshot = nil
	}
}

// batch5bFacingVector is a Direction id's tile delta
// (0 north-west .. 7 south-east, definition.NpcSpawn
// Facing).
var batch5bFacingVector = [8][2]int{
	{-1, 1}, {0, 1}, {1, 1}, {-1, 0}, {1, 0}, {-1, -1}, {0, -1}, {1, -1},
}

func batch5bBuildDistantIndex(spawns []definition.NpcSpawn) map[batch5bRegionKey][]*batch5bDistantRow {
	result := map[batch5bRegionKey][]*batch5bDistantRow{}
	if len(spawns) > batch5bDistantMaxSpawnDefinition {
		spawns = spawns[:batch5bDistantMaxSpawnDefinition]
	}
	for _, spawn := range spawns {
		id, x, y, plane := spawn.ID, spawn.X, spawn.Y, spawn.Z
		if id < 0 || id > math.MaxInt32 || x < 0 || x > 16383 ||
			y < 0 || y > 16383 || plane < 0 || plane > 3 {
			continue
		}
		region := batch5bRegionKey{plane, x >> 6, y >> 6}
		rotation := 0
		if spawn.Facing >= 0 && spawn.Facing < len(batch5bFacingVector) {
			facing := batch5bFacingVector[spawn.Facing]
			rotation = int(math.Round(math.Atan2(float64(-facing[0]), float64(-facing[1]))*1024/math.Pi)) & 2047
		}
		radius := spawn.WanderRadius
		if radius < 0 {
			radius = 0
		}
		if radius > batch5bDistantMaxSpawnRadius {
			radius = batch5bDistantMaxSpawnRadius
		}
		result[region] = append(result[region], &batch5bDistantRow{
			id:    id,
			mapID: ((x >> 6) << 8) | (y >> 6),
			spawn: batch5bDistantSpawn{
				key:      batch5bDistantKey(id, game.Location{X: x, Y: y, Z: plane}),
				x:        x,
				y:        y,
				plane:    plane,
				radius:   radius,
				rotation: rotation,
			},
		})
	}
	return result
}

// batch5bDistantPublicWorld: not in a private area and
// not aboard a boat. Upstream also asks the area's
// countsAsMainWorld; a Go geographic Area has no such
// answer (never false), and a private area already
// fails the first term.
func (s *batch5bState) batch5bDistantPublicWorld(player *game.Player) bool {
	return player.PrivateArea() == nil && !s.batch5bBoatAboard(player)
}

// batch5bDistantWorldNPC is upstream's
// World.getNpcs().get(npc.getIndex()) === npc identity
// check; unwired, it passes (see the file header).
func (s *batch5bState) batch5bDistantWorldNPC(npc *game.NPC) bool {
	if s.npcs == nil {
		return true
	}
	for _, world := range s.npcs() {
		if world == npc {
			return true
		}
	}
	return false
}

func (s *batch5bState) batch5bDistantLocalUsable(npc *game.NPC) bool {
	return npc != nil && npc.IsRegistered() && npc.Visible &&
		!npc.IsOwnerOnly() && npc.Owner() == nil && npc.PrivateArea() == nil &&
		s.batch5bDistantWorldNPC(npc)
}

// batch5bDistantLocalMatches is the live NPCs whose
// spawn key matches, for a resolve request.
func (s *batch5bState) batch5bDistantLocalMatches(player *game.Player, key string) []*game.NPC {
	var matches []*game.NPC
	for _, npc := range player.LocalNPCs() {
		if !s.batch5bDistantLocalUsable(npc) {
			continue
		}
		if batch5bDistantKey(npc.ID, npc.Spawn) == key {
			matches = append(matches, npc)
		}
	}
	return matches
}

// batch5bDistantRespond sends one distant-world plugin
// message to the player.
func (s *batch5bState) batch5bDistantRespond(player *game.Player, data map[string]any) {
	if player == nil || player.Session == nil {
		return
	}
	packet, err := protocol.EncodePluginMessage(batch5bDistantChannel, data)
	if err != nil {
		return
	}
	player.Session.SendPacket(packet)
}

// batch5bDistantCoverageFor builds (or reuses) the
// coverage square around the player's region: every
// spawn within radius of any tile in the square; the
// client clips to its exact tile.
func (s *batch5bState) batch5bDistantCoverageFor(state *batch5bDistantState, x, y, plane, radius int, maps []int) *batch5bDistantCoverage {
	key := strconv.Itoa(plane) + ":" + strconv.Itoa(x>>6) + ":" +
		strconv.Itoa(y>>6) + ":" + strconv.Itoa(radius)
	if state.coverage == nil || state.coverage.key != key {
		squareX, squareY := x&^63, y&^63
		endX, endY := squareX+63, squareY+63
		coverage := &batch5bDistantCoverage{
			index: s.distantIndex,
			key:   key,
			maps:  map[int]bool{},
			types: map[int]*batch5bDistantType{},
		}
		seen := map[string]bool{}
		for rx := (squareX - radius) >> 6; rx <= (endX+radius)>>6; rx++ {
			for ry := (squareY - radius) >> 6; ry <= (endY+radius)>>6; ry++ {
				for _, row := range s.distantIndex[batch5bRegionKey{plane, rx, ry}] {
					sx, sy := row.spawn.x, row.spawn.y
					if max(squareX-sx, sx-endX, squareY-sy, sy-endY) > radius ||
						seen[row.spawn.key] {
						continue
					}
					seen[row.spawn.key] = true
					coverage.maps[row.mapID] = true
					coverage.candidates = append(coverage.candidates, &batch5bDistantCandidate{
						row: row,
						distance: math.Max(
							math.Abs(float64(sx-squareX)-31.5),
							math.Abs(float64(sy-squareY)-31.5)),
					})
				}
			}
		}
		state.coverage = coverage
	}
	coverage := state.coverage
	preferred := map[int]bool{}
	for _, mapID := range maps {
		if coverage.maps[mapID] {
			preferred[mapID] = true
		}
	}
	changed := len(coverage.preferred) != len(preferred)
	if !changed {
		for mapID := range preferred {
			if !coverage.preferred[mapID] {
				changed = true
				break
			}
		}
	}
	if coverage.preferred == nil || changed {
		coverage.preferred = preferred
		sort.SliceStable(coverage.candidates, func(i, j int) bool {
			a, b := coverage.candidates[i], coverage.candidates[j]
			if preferred[a.row.mapID] != preferred[b.row.mapID] {
				return preferred[a.row.mapID]
			}
			return a.distance < b.distance
		})
	}
	return coverage
}

// batch5bZeroVars is a VarReader with no vars set, for
// a session that does not expose them.
type batch5bZeroVars struct{}

func (batch5bZeroVars) GetVarp(int) int   { return 0 }
func (batch5bZeroVars) GetVarbit(int) int { return 0 }

func batch5bDistantTypeOf(npc *cache.NpcType) *batch5bDistantType {
	if npc == nil {
		return nil
	}
	return &batch5bDistantType{
		id:        npc.ID(),
		name:      npc.Name,
		models:    npc.ModelIds,
		hasModels: npc.ModelIds != nil,
		transform: len(npc.Transforms) > 0,
	}
}

// batch5bDistantBaseType is CacheDefinitions.getNpc
// (nil when it throws / definitions are unwired).
func (s *batch5bState) batch5bDistantBaseType(id int) *batch5bDistantType {
	if s.npcType != nil {
		return s.npcType(id)
	}
	if s.defs == nil {
		return nil
	}
	return batch5bDistantTypeOf(s.defs.GetNpc(id))
}

// batch5bDistantVariantType is
// CacheDefinitions.resolveNpc for this player.
func (s *batch5bState) batch5bDistantVariantType(id int, player *game.Player, vars cache.VarReader) *batch5bDistantType {
	if s.resolveType != nil {
		return s.resolveType(id, player)
	}
	if s.defs == nil {
		return nil
	}
	return batch5bDistantTypeOf(s.defs.ResolveNpc(id, vars))
}

// batch5bDistantSelectSpawns resolves candidate types
// (transforms per player) and builds the spawn rows,
// capped at MAX_SPAWNS.
func (s *batch5bState) batch5bDistantSelectSpawns(coverage *batch5bDistantCoverage, player *game.Player) ([]map[string]any, bool) {
	spawns := []map[string]any{}
	variants := map[int]*batch5bDistantType{}
	var vars cache.VarReader = batch5bZeroVars{}
	if reader, ok := player.Session.(cache.VarReader); ok && reader != nil {
		vars = reader
	}
	for _, candidate := range coverage.candidates {
		if len(spawns) == batch5bDistantMaxSpawns {
			return spawns, true
		}
		row := candidate.row
		base, known := coverage.types[row.id]
		if !known {
			base = s.batch5bDistantBaseType(row.id)
			coverage.types[row.id] = base
		}
		typ := base
		if typ != nil && typ.transform {
			variant, resolved := variants[row.id]
			if !resolved {
				variant = s.batch5bDistantVariantType(row.id, player, vars)
				variants[row.id] = variant
			}
			typ = variant
		} else if row.cached != nil {
			spawns = append(spawns, row.cached)
			continue
		}
		if typ == nil || typ.id < 0 || typ.name == "" ||
			strings.EqualFold(typ.name, "null") ||
			(typ.hasModels && len(typ.models) == 0) {
			continue
		}
		name := batch5bDistantTagPattern.ReplaceAllString(typ.name, "")
		if runes := []rune(name); len(runes) > 80 {
			name = string(runes[:80])
		}
		if row.cached == nil || row.cached["typeId"] != typ.id || row.cached["name"] != name {
			row.cached = map[string]any{
				"key":      row.spawn.key,
				"x":        row.spawn.x,
				"y":        row.spawn.y,
				"plane":    row.spawn.plane,
				"radius":   row.spawn.radius,
				"rotation": row.spawn.rotation,
				"typeId":   typ.id,
				"name":     name,
			}
		}
		spawns = append(spawns, row.cached)
	}
	return spawns, false
}

// batch5bDistantLocalLinks maps catalog keys to the
// one local NPC index carrying them (a key carried by
// two locals links to neither), capped at 255.
func (s *batch5bState) batch5bDistantLocalLinks(player *game.Player, catalog *batch5bDistantCatalog) map[string]int {
	localByKey := map[string]int{}
	ambiguous := map[string]bool{}
	var order []string
	for _, npc := range player.LocalNPCs() {
		if !s.batch5bDistantLocalUsable(npc) {
			continue
		}
		key := batch5bDistantKey(npc.ID, npc.Spawn)
		if _, allowed := catalog.allowed[key]; !allowed {
			continue
		}
		if _, seen := localByKey[key]; seen || ambiguous[key] {
			delete(localByKey, key)
			ambiguous[key] = true
			continue
		}
		localByKey[key] = npc.Index
		order = append(order, key)
	}
	links := map[string]int{}
	for _, key := range order {
		index, ok := localByKey[key]
		if !ok {
			continue
		}
		if index > 0 && index < 65535 {
			links[key] = index
		}
		if len(links) == batch5bDistantMaxLocalLinks {
			break
		}
	}
	return links
}

// batch5bDistantRefreshCatalog rebuilds the snapshot
// when its contents changed, bumping the revision.
func (s *batch5bState) batch5bDistantRefreshCatalog(state *batch5bDistantState, player *game.Player, data map[string]any) *batch5bDistantCatalog {
	radius := batch5bDistantDefaultRadius
	if value, ok := batch5bDistantNumber(data["radius"]); ok {
		radius = int(math.Trunc(value))
	}
	if radius < batch5bDistantMinRadius {
		radius = batch5bDistantMinRadius
	}
	if radius > batch5bDistantMaxRadius {
		radius = batch5bDistantMaxRadius
	}
	origin := player.Location()
	coverage := s.batch5bDistantCoverageFor(state, origin.X, origin.Y, origin.Z, radius,
		batch5bDistantMaps(data))
	spawns, truncated := s.batch5bDistantSelectSpawns(coverage, player)
	catalog := state.snapshot
	changed := catalog == nil || catalog.coverage != coverage ||
		catalog.truncated != truncated || len(catalog.spawns) != len(spawns)
	if !changed {
		for _, spawn := range spawns {
			previous := catalog.allowed[spawn["key"].(string)]
			if previous == nil || previous["typeId"] != spawn["typeId"] ||
				previous["name"] != spawn["name"] {
				changed = true
				break
			}
		}
	}
	if !changed {
		return catalog
	}
	state.revision++
	allowed := make(map[string]map[string]any, len(spawns))
	for _, spawn := range spawns {
		allowed[spawn["key"].(string)] = spawn
	}
	return &batch5bDistantCatalog{
		coverage:  coverage,
		spawns:    spawns,
		truncated: truncated,
		revision:  state.revision,
		allowed:   allowed,
	}
}

func (s *batch5bState) batch5bDistantSendFullCatalog(player *game.Player, request int64, catalog *batch5bDistantCatalog, viewDistance int) {
	links := s.batch5bDistantLocalLinks(player, catalog)
	parts := (len(catalog.spawns) + batch5bDistantPageSize - 1) / batch5bDistantPageSize
	if parts < 1 {
		parts = 1
	}
	for part := 0; part < parts; part++ {
		start := part * batch5bDistantPageSize
		end := start + batch5bDistantPageSize
		if end > len(catalog.spawns) {
			end = len(catalog.spawns)
		}
		page := catalog.spawns[start:end]
		pageLinks := []map[string]any{}
		for _, spawn := range page {
			key := spawn["key"].(string)
			if index, ok := links[key]; ok {
				pageLinks = append(pageLinks, map[string]any{"key": key, "index": index})
			}
		}
		s.batch5bDistantRespond(player, map[string]any{
			"type":         "catalog",
			"request":      request,
			"revision":     catalog.revision,
			"part":         part,
			"parts":        parts,
			"spawns":       page,
			"links":        pageLinks,
			"viewDistance": viewDistance,
			"supported":    true,
			"truncated":    catalog.truncated,
		})
	}
}

func (s *batch5bState) batch5bDistantSendCatalog(player *game.Player, data map[string]any, state *batch5bDistantState, request, revision int64, hasRevision bool, now int64) {
	viewDistance := player.NpcViewDistance()
	// A client without the current revision may have
	// missed a page. Cap these retries too.
	if !state.seenFull || now-state.full >= batch5bDistantFullCatalog {
		state.snapshot = s.batch5bDistantRefreshCatalog(state, player, data)
		if !hasRevision || revision != state.snapshot.revision {
			state.full = now
			state.seenFull = true
			s.batch5bDistantSendFullCatalog(player, request, state.snapshot, viewDistance)
			return
		}
	}
	catalog := state.snapshot
	if catalog == nil || !hasRevision || revision != catalog.revision {
		return
	}
	links := []map[string]any{}
	for key, index := range s.batch5bDistantLocalLinks(player, catalog) {
		links = append(links, map[string]any{"key": key, "index": index})
	}
	s.batch5bDistantRespond(player, map[string]any{
		"type":         "links",
		"request":      request,
		"revision":     catalog.revision,
		"viewDistance": viewDistance,
		"links":        links,
	})
}

// batch5bDistantNumber reads a JSON number (or a Go
// int a test emitter sent); false for anything else
// or a non-finite value.
func batch5bDistantNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// batch5bDistantSafeInt is Number.isSafeInteger.
func batch5bDistantSafeInt(value any) (int64, bool) {
	number, ok := batch5bDistantNumber(value)
	if !ok || number != math.Trunc(number) || math.Abs(number) > 9007199254740991 {
		return 0, false
	}
	return int64(number), true
}

// batch5bDistantMaps reads the validated maps list.
func batch5bDistantMaps(data map[string]any) []int {
	switch maps := data["maps"].(type) {
	case []any:
		out := make([]int, 0, len(maps))
		for _, entry := range maps {
			if id, ok := batch5bDistantSafeInt(entry); ok {
				out = append(out, int(id))
			}
		}
		return out
	case []int:
		return maps
	}
	return nil
}

func batch5bDistantMapsValid(data map[string]any) bool {
	value, present := data["maps"]
	if !present {
		return true
	}
	switch maps := value.(type) {
	case []any:
		if len(maps) > batch5bDistantMaxVisibleMaps {
			return false
		}
		for _, entry := range maps {
			id, ok := batch5bDistantSafeInt(entry)
			if !ok || id < 0 || id > 65535 {
				return false
			}
		}
		return true
	case []int:
		if len(maps) > batch5bDistantMaxVisibleMaps {
			return false
		}
		for _, id := range maps {
			if id < 0 || id > 65535 {
				return false
			}
		}
		return true
	}
	return false
}

// batch5bDistantReceive is the network:plugin-message
// handler for the distant-world channel.
func (s *batch5bState) batch5bDistantReceive(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event["channel"] != batch5bDistantChannel || event["handled"] == true {
		return
	}
	player, _ := event["player"].(*game.Player)
	if player == nil {
		return
	}
	event["handled"] = true
	data, _ := event["data"].(map[string]any)
	if data == nil {
		return
	}
	request, ok := batch5bDistantSafeInt(data["request"])
	kind, _ := data["type"].(string)
	if !ok || request < 0 || (kind != "catalog" && kind != "resolve") {
		return
	}
	var revision int64
	hasRevision := false
	if raw, present := data["revision"]; present {
		value, valid := batch5bDistantSafeInt(raw)
		if !valid || value < 1 {
			return
		}
		revision, hasRevision = value, true
	}
	if !batch5bDistantMapsValid(data) {
		return
	}
	state := s.distantRequests[player]
	if state == nil {
		state = &batch5bDistantState{}
		s.distantRequests[player] = state
	}
	now := s.batch5bNow()
	if kind == "catalog" {
		if state.seenCat && now-state.catalog < batch5bDistantCatalogInterval {
			return
		}
		state.catalog, state.seenCat = now, true
	} else {
		if state.seenRes && now-state.resolve < batch5bDistantResolveInterval {
			return
		}
		state.resolve, state.seenRes = now, true
	}
	if !s.distantSpawnsIn || !s.batch5bDistantPublicWorld(player) {
		state.coverage = nil
		state.snapshot = nil
		if kind == "catalog" {
			s.batch5bDistantRespond(player, map[string]any{
				"type":         "catalog",
				"request":      request,
				"spawns":       []map[string]any{},
				"links":        []map[string]any{},
				"viewDistance": player.NpcViewDistance(),
				"supported":    false,
			})
		}
		return
	}
	if kind == "resolve" {
		key, _ := data["key"].(string)
		if state.snapshot == nil {
			return
		}
		if _, allowed := state.snapshot.allowed[key]; !allowed {
			return
		}
		candidates := s.batch5bDistantLocalMatches(player, key)
		index, typeID := -1, -1
		if len(candidates) == 1 {
			index = candidates[0].Index
			typeID = candidates[0].ContentID()
		}
		s.batch5bDistantRespond(player, map[string]any{
			"type":    "resolved",
			"request": request,
			"key":     key,
			"index":   index,
			"typeId":  typeID,
		})
		return
	}
	s.batch5bDistantSendCatalog(player, data, state, request, revision, hasRevision, now)
}

func (s *batch5bState) batch5bDistantForget(player *game.Player) {
	delete(s.distantRequests, player)
}

// DistantWorldPlugin is world/DistantWorld (no members
// flag upstream; category "@ Ghost Plugins @").
var DistantWorldPlugin = plugins.Plugin{
	Name:        "DistantWorld",
	Description: "Public static spawn previews for the optional Distant World client plugin. Never widens NPC synchronization or simulation.",
	Members:     false,
	Register: func(api *plugins.Api) {
		batch5b.attach(api)
		api.OnCustomEvent("network:plugin-message", batch5b.batch5bDistantReceive)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				batch5b.batch5bDistantForget(event.Player)
			}
		})
		api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
			if event != nil {
				batch5b.batch5bDistantForget(event.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// RespawnPoints (world/RespawnPoints.plugin.js +
// world/data/respawn-points.json, transcribed)
// ---------------------------------------------------------------------------

const (
	batch5bRespawnPointAttr    = "respawn-point:point"
	batch5bRespawnUnlockedAttr = "respawn-point:unlocked"
	batch5bRespawnUnlockFee    = 5000000
)

// batch5bRespawnPoint is one respawn point: its tile
// (nil for Lumbridge, the world's own spawn), whether
// it is members-only, and its requirement.
type batch5bRespawnPoint struct {
	tile    *game.Location
	members bool
	quest   string
	unlock  string
	rank    string
}

func batch5bTile(x, y, z int) *game.Location {
	return &game.Location{X: x, Y: y, Z: z}
}

var batch5bRespawnPoints = map[string]batch5bRespawnPoint{
	"lumbridge":  {},
	"falador":    {tile: batch5bTile(2970, 3342, 0), members: true, quest: "recruitment_drive"},
	"edgeville":  {tile: batch5bTile(3094, 3469, 0), unlock: "edgeville"},
	"prifddinas": {tile: batch5bTile(3263, 6066, 0), members: true, quest: "song_of_the_elves"},
	"ferox":      {tile: batch5bTile(3151, 3635, 0), unlock: "ferox"},
	"kourend":    {tile: batch5bTile(1640, 3673, 0), members: true, quest: "a_kingdom_divided"},
	"fortis":     {tile: batch5bTile(1681, 3133, 0), members: true, rank: "Challenger"},
	"camelot":    {tile: batch5bTile(2757, 3478, 0), members: true, unlock: "camelot"},
}

// The place names in the NPCs' "If the player's
// respawn point is (not) ...:" conditions.
var batch5bRespawnPlaces = map[string]string{
	"Lumbridge":           "lumbridge",
	"Falador":             "falador",
	"Edgeville":           "edgeville",
	"Prifddinas":          "prifddinas",
	"Ferox Enclave":       "ferox",
	"the Ferox Enclave":   "ferox",
	"Kourend Castle":      "kourend",
	"Civitas illa Fortis": "fortis",
	"Camelot":             "camelot",
}

// batch5bRespawnSetter is one NPC line/action/choice
// that sets a point; pay takes the unlock fee first,
// from limits a line to a player whose point is that.
type batch5bRespawnSetter struct {
	line   string
	action string
	choice string
	prompt string
	point  string
	pay    string
	from   string
}

var batch5bRespawnSetters = map[string][]batch5bRespawnSetter{
	"Sir Tiffy Cashien": {
		{line: "Yes, I want to respawn in Falador.", point: "falador"},
		{line: "Yes, I want to respawn in Lumbridge.", point: "lumbridge"},
	},
	"Crefydd": {
		{line: "Then it shall be so. From now on, you will respawn in Prifddinas.", point: "prifddinas"},
		{line: "Then it shall be so. From now on, you will respawn in Lumbridge.", point: "lumbridge"},
	},
	"Asteros Arceuus": {
		{line: "Very well. From now on, you will respawn at Kourend Castle.", point: "kourend"},
		{line: "Very well. From now on, you will respawn in Lumbridge.", point: "lumbridge"},
	},
	"Gloria": {
		{choice: "Yes.", prompt: "Respawn in Civitas illa Fortis?", point: "fortis"},
		{line: "Thanks.", point: "lumbridge", from: "fortis"},
	},
	"Krystilia": {
		{action: "Player pays 5 million coins and their respawn point is set to Edgeville.", point: "edgeville", pay: "edgeville"},
		{action: "Player's respawn point is set to Edgeville.", point: "edgeville"},
		{action: "Player's respawn point is set to Lumbridge.", point: "lumbridge"},
	},
	"Ferox": {
		{action: "5 million coins", point: "ferox", pay: "ferox"},
		{line: "Yes, switch my respawn to the Enclave.", point: "ferox"},
		{line: "Yes, switch my respawn to Lumbridge.", point: "lumbridge"},
	},
}

const (
	batch5bFeroxUnpaidVariant = "if-the-player-has-never-paid-ferox-to-switch-their-respawn-point"
	batch5bFeroxPaidVariant   = "if-the-player-has-paid-ferox-to-switch-their-respawn-point-before"
)

var (
	batch5bRespawnConditionPattern = regexp.MustCompile(`(?i)^If (?:the )?player'?s (?:current )?respawn(?: point| location)? is (not )?(?:in )?(.+?):$`)
	batch5bRespawnChangesPattern   = regexp.MustCompile(`(?i)^If the respawn point changes to (.+?):$`)
	batch5bRespawnUnlockedPattern  = regexp.MustCompile(`(?i)^If the player has unlocked the Edgeville spawn:$`)
	batch5bRespawnLockedPattern    = regexp.MustCompile(`(?i)^If the player has not unlocked the Edgeville spawn:$`)
	batch5bRespawnCoinsPattern     = regexp.MustCompile(`(?i)^If player has 5 million coins:$|^With at least five million coins in the inventory:$`)
	batch5bRespawnNoCoinsPattern   = regexp.MustCompile(`(?i)^If player does not have 5 million coins:$|^Without at least five million coins in the inventory:$`)
	batch5bRespawnLeaguePattern    = regexp.MustCompile(`(?i)^If the player is on a Shattered Relics League world:$`)
)

// batch5bRespawnUnlockedKeys reads the unlocked list;
// after a save round-trip it may come back as []any.
func batch5bRespawnUnlockedKeys(p *game.Player) []string {
	switch value := p.GetAttribute(batch5bRespawnUnlockedAttr).(type) {
	case []string:
		return value
	case []any:
		keys := make([]string, 0, len(value))
		for _, entry := range value {
			if key, ok := entry.(string); ok {
				keys = append(keys, key)
			}
		}
		return keys
	}
	return nil
}

func batch5bRespawnUnlocked(p *game.Player, key string) bool {
	for _, unlocked := range batch5bRespawnUnlockedKeys(p) {
		if unlocked == key {
			return true
		}
	}
	return false
}

// batch5bColosseumRank asks whether the player has
// reached a Fortis Colosseum Glory title (the
// Colosseum plugin answers; unanswered is false).
func (s *batch5bState) batch5bColosseumRank(p *game.Player, rank string) bool {
	request := map[string]any{"player": p, "rank": rank, "reached": false}
	s.emitEvent("colosseum:has-rank", request)
	reached, _ := request["reached"].(bool)
	return reached
}

// batch5bRespawnAllowed is whether the player may
// have key set (the Wiki's requirement for each
// point).
func (s *batch5bState) batch5bRespawnAllowed(p *game.Player, key string) bool {
	point, ok := batch5bRespawnPoints[key]
	if !ok {
		return false
	}
	if point.quest != "" && !s.batch5bQuestComplete(p, point.quest) {
		return false
	}
	if point.unlock != "" && !batch5bRespawnUnlocked(p, point.unlock) {
		return false
	}
	if point.rank != "" && !s.batch5bColosseumRank(p, point.rank) {
		return false
	}
	return true
}

// batch5bRespawnPointOf is the player's point:
// Lumbridge for none, an unknown one, or a members
// one on a free world.
func (s *batch5bState) batch5bRespawnPointOf(p *game.Player) string {
	key, _ := p.GetAttribute(batch5bRespawnPointAttr).(string)
	point, ok := batch5bRespawnPoints[key]
	if !ok || point.tile == nil {
		return "lumbridge"
	}
	if point.members && !s.membersWorld {
		return "lumbridge"
	}
	return key
}

func (s *batch5bState) batch5bRespawnLocationOf(p *game.Player) game.Location {
	if tile := batch5bRespawnPoints[s.batch5bRespawnPointOf(p)].tile; tile != nil {
		return *tile
	}
	return game.DefaultRespawnLocation
}

func (s *batch5bState) batch5bSetRespawnPoint(p *game.Player, key string) bool {
	if key != "lumbridge" && !s.batch5bRespawnAllowed(p, key) {
		return false
	}
	if key == "lumbridge" {
		p.SetAttribute(batch5bRespawnPointAttr, nil)
	} else {
		p.SetAttribute(batch5bRespawnPointAttr, key)
	}
	return true
}

// batch5bPayToUnlock is the one-off fee (Krystilia,
// Ferox): 5 million coins from the inventory, then
// the point's unlocked.
func (s *batch5bState) batch5bPayToUnlock(p *game.Player, key string) bool {
	if batch5bRespawnUnlocked(p, key) {
		return true
	}
	inventory := p.Inventory()
	if inventory == nil || inventory.GetAmount(batch5bCoinsID) < batch5bRespawnUnlockFee {
		return false
	}
	inventory.Delete(batch5bCoinsID, batch5bRespawnUnlockFee)
	inventory.RefreshItems()
	p.SetAttribute(batch5bRespawnUnlockedAttr,
		append(batch5bRespawnUnlockedKeys(p), key))
	return true
}

// RespawnPointGrantEvent is the "respawn-point:grant"
// payload ({ player, key, set } upstream; Knight
// Waves' Camelot). Granted reports the grant landed.
type RespawnPointGrantEvent struct {
	Player  *game.Player
	Key     string
	Set     bool
	Granted bool
}

// batch5bGrantRespawnPoint: a plugin grants a point
// the player earned, unlocking and optionally setting
// it.
func (s *batch5bState) batch5bGrantRespawnPoint(player *game.Player, key string, set bool) bool {
	if player == nil {
		return false
	}
	if _, ok := batch5bRespawnPoints[key]; !ok {
		return false
	}
	if !batch5bRespawnUnlocked(player, key) {
		player.SetAttribute(batch5bRespawnUnlockedAttr,
			append(batch5bRespawnUnlockedKeys(player), key))
	}
	if set {
		player.SetAttribute(batch5bRespawnPointAttr, key)
	}
	return true
}

func (s *batch5bState) batch5bRespawnGrant(payload any) {
	switch request := payload.(type) {
	case *RespawnPointGrantEvent:
		if request != nil {
			request.Granted = s.batch5bGrantRespawnPoint(request.Player, request.Key, request.Set)
		}
	case map[string]any:
		player, _ := request["player"].(*game.Player)
		key, _ := request["key"].(string)
		set, _ := request["set"].(bool)
		request["granted"] = s.batch5bGrantRespawnPoint(player, key, set)
	}
}

// batch5bRespawnAnswerCondition answers the setters'
// "If the player's respawn point is (not) ...:"
// transcript conditions; nil falls through.
func (s *batch5bState) batch5bRespawnAnswerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.Definition == nil {
		return nil
	}
	if _, ok := batch5bRespawnSetters[event.Definition.Name()]; !ok {
		return nil
	}
	player := event.Player
	value := strings.TrimSpace(event.Text)
	answer := func(v bool) *bool { return &v }
	if match := batch5bRespawnConditionPattern.FindStringSubmatch(value); match != nil {
		key, ok := batch5bRespawnPlaces[match[2]]
		if !ok {
			return nil
		}
		if match[1] != "" {
			return answer(s.batch5bRespawnPointOf(player) != key)
		}
		return answer(s.batch5bRespawnPointOf(player) == key)
	}
	// Asteros, after "Yes please.": which way the
	// change goes.
	if match := batch5bRespawnChangesPattern.FindStringSubmatch(value); match != nil {
		key, ok := batch5bRespawnPlaces[match[1]]
		if !ok {
			return nil
		}
		if key == "lumbridge" {
			return answer(s.batch5bRespawnPointOf(player) != "lumbridge")
		}
		return answer(s.batch5bRespawnPointOf(player) != key)
	}
	if batch5bRespawnUnlockedPattern.MatchString(value) {
		return answer(batch5bRespawnUnlocked(player, "edgeville"))
	}
	if batch5bRespawnLockedPattern.MatchString(value) {
		return answer(!batch5bRespawnUnlocked(player, "edgeville"))
	}
	coins := player.Inventory() != nil &&
		player.Inventory().GetAmount(batch5bCoinsID) >= batch5bRespawnUnlockFee
	if batch5bRespawnCoinsPattern.MatchString(value) {
		return answer(coins)
	}
	if batch5bRespawnNoCoinsPattern.MatchString(value) {
		return answer(!coins)
	}
	if batch5bRespawnLeaguePattern.MatchString(value) {
		return answer(false)
	}
	return nil
}

// batch5bRespawnDialogueVariant is Ferox's two
// conversations: before and after the player first
// paid him.
func (s *batch5bState) batch5bRespawnDialogueVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil || event.Definition == nil ||
		event.Definition.Name() != "Ferox" {
		return nil
	}
	if batch5bRespawnUnlocked(event.Player, "ferox") {
		return plugins.DialogueVariant(batch5bFeroxPaidVariant)
	}
	return plugins.DialogueVariant(batch5bFeroxUnpaidVariant)
}

// batch5bRespawnDialogueLine: a confirming line
// changes the point as it shows.
func (s *batch5bState) batch5bRespawnDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	setters, ok := batch5bRespawnSetters[event.DefinitionName]
	if !ok {
		return
	}
	text := event.Text
	if event.Step.HasNPC {
		text = event.Step.NPCText
	} else if event.Step.HasPlayer {
		text = event.Step.PlayerText
	}
	for _, setter := range setters {
		if setter.line == "" || setter.line != text {
			continue
		}
		if setter.from != "" && s.batch5bRespawnPointOf(event.Player) != setter.from {
			return
		}
		player, point := event.Player, setter.point
		event.Before = func() { s.batch5bSetRespawnPoint(player, point) }
		return
	}
}

// batch5bRespawnDialogueChoice: a menu option that
// sets the point as it is picked (Gloria's "Yes.").
// See the file header for the missing-prompt rule.
func (s *batch5bState) batch5bRespawnDialogueChoice(payload any) {
	var player *game.Player
	var name, option, prompt string
	hasPrompt := false
	switch event := payload.(type) {
	case *game.NpcDialogueChoiceEvent:
		if event == nil {
			return
		}
		player, name, option = event.Player, event.DefinitionName, event.Option
	case map[string]any:
		player, _ = event["player"].(*game.Player)
		name, _ = event["definitionName"].(string)
		option, _ = event["option"].(string)
		prompt, hasPrompt = event["prompt"].(string)
	default:
		return
	}
	if player == nil {
		return
	}
	for _, setter := range batch5bRespawnSetters[name] {
		if setter.choice == "" || setter.choice != option {
			continue
		}
		if hasPrompt {
			if setter.prompt != prompt {
				continue
			}
		} else if s.batch5bRespawnPointOf(player) == setter.point {
			// The promptless typed event: Gloria's
			// Lumbridge "Yes." is only reachable from
			// the Fortis point, and her "Thanks." line
			// makes that change.
			continue
		}
		s.batch5bSetRespawnPoint(player, setter.point)
		return
	}
}

// batch5bRespawnDialogueAction: an action step
// ("Player's respawn point is set to Edgeville.",
// Ferox's "5 million coins").
func (s *batch5bState) batch5bRespawnDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	setters, ok := batch5bRespawnSetters[event.DefinitionName]
	if !ok {
		return
	}
	text := event.Text
	if text == "" {
		text = event.Target
	}
	for _, setter := range setters {
		if setter.action == "" || setter.action != text {
			continue
		}
		event.Handled = true
		if setter.pay != "" && !s.batch5bPayToUnlock(event.Player, setter.pay) {
			event.End = true
			return
		}
		s.batch5bSetRespawnPoint(event.Player, setter.point)
		return
	}
}

// RespawnPointLocationEvent is the
// "respawn-point:location" payload ({ player,
// location } upstream): Location answers where the
// player respawns, set only when still nil.
type RespawnPointLocationEvent struct {
	Player   *game.Player
	Location *game.Location
}

func (s *batch5bState) batch5bRespawnLocation(payload any) {
	switch request := payload.(type) {
	case *RespawnPointLocationEvent:
		if request != nil && request.Player != nil && request.Location == nil {
			location := s.batch5bRespawnLocationOf(request.Player)
			request.Location = &location
		}
	case map[string]any:
		player, _ := request["player"].(*game.Player)
		if player != nil && request["location"] == nil {
			request["location"] = s.batch5bRespawnLocationOf(player)
		}
	}
}

// batch5bRespawnDeath: a death nothing else placed
// goes to the player's own point (bots keep their own
// respawn; Lumbridge falls through to the core
// teleport home).
func (s *batch5bState) batch5bRespawnDeath(payload any) {
	event, ok := payload.(*game.PlayerRespawnEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.Player.IsPlayerBot() {
		return
	}
	if s.batch5bRespawnPointOf(event.Player) == "lumbridge" {
		return
	}
	game.MovePlayerTo(event.Player, s.batch5bRespawnLocationOf(event.Player))
	event.Handled = true
}

// RespawnPointsPlugin is world/RespawnPoints (no
// members flag upstream; individual points gate).
var RespawnPointsPlugin = plugins.Plugin{
	Name:        "RespawnPoints",
	Description: "Respawn points: Lumbridge, or Falador, Edgeville, Prifddinas, Ferox Enclave, Kourend Castle, Civitas illa Fortis or Camelot as their NPCs or the Knight Waves set them, for deaths and the items that send players to their respawn point.",
	Members:     false,
	Register: func(api *plugins.Api) {
		batch5b.attach(api)
		api.PersistAttribute(batch5bRespawnPointAttr, nil)
		api.PersistAttribute(batch5bRespawnUnlockedAttr, nil)
		api.OnNpcDialogueCondition(batch5b.batch5bRespawnAnswerCondition)
		api.OnNpcDialogueVariant(batch5b.batch5bRespawnDialogueVariant)
		api.OnCustomEvent("npc-dialogue:line", batch5b.batch5bRespawnDialogueLine)
		api.OnCustomEvent("npc-dialogue:action", batch5b.batch5bRespawnDialogueAction)
		api.OnCustomEvent("npc-dialogue:choice", batch5b.batch5bRespawnDialogueChoice)
		api.OnCustomEvent("respawn-point:grant", batch5b.batch5bRespawnGrant)
		api.OnCustomEvent("respawn-point:location", batch5b.batch5bRespawnLocation)
		api.OnCustomEvent("player:respawn", batch5b.batch5bRespawnDeath)
	},
}

// ---------------------------------------------------------------------------
// TarSwampMushroom (world/TarSwampMushroom.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch5bTarBedAttr    = "tar-swamp-mushroom:bed"
	batch5bTarFilledAttr = "tar-swamp-mushroom:filled"

	batch5bTarMushroomsNeeded = 9
	batch5bTarNeedMushrooms   = "You'll need 9 Bittercap mushrooms to fill the pit."
	batch5bTarFilledLine      = "You fill the pit with Bittercap mushrooms."
	batch5bTarFillAnimation   = 2292
	batch5bTarFillSound       = 2432

	batch5bTarWarning  = "That might damage you A LOT if you proceed."
	batch5bTarTakeRisk = "I'll take the risk of the damage."
	batch5bTarDecline  = "I'd better not in that case."

	batch5bTarBounceGraphic    = 1411
	batch5bTarThrownAnimation  = 4365
	batch5bTarThrownSound      = 1694
	batch5bTarBedGraphic       = 1410
	batch5bTarLandingAnimation = 4367
	batch5bTarLandingSound     = 1695
	batch5bTarHurtSound        = 519
	batch5bTarHurtSoundDelay   = 20
	batch5bTarHurtLine         = "Ow!"
	// OSRS Wiki, Mushy Bed: "between 40 and 50 damage"
	// without the bed (rec 711: 48).
	batch5bTarMinDamage = 40
	batch5bTarMaxDamage = 50
)

var (
	// The mushroom's tile on level 1, walked onto the
	// tick after the lift (rec 711 ticks 223, 1188).
	batch5bTarOnMushroom = game.Location{X: 3664, Y: 3810, Z: 1}
	batch5bTarLanding    = game.Location{X: 3687, Y: 3756, Z: 1}
	batch5bTarStepOff    = game.Location{X: 3685, Y: 3756, Z: 1}
	batch5bTarGround     = game.Location{X: 3685, Y: 3756, Z: 0}
)

// Jump ticks from the commit tick (rec 711).
const (
	batch5bTarLiftTick       = 1
	batch5bTarOnMushroomTick = 2
	batch5bTarBounceTick     = 5
	batch5bTarThrowTick      = 9
	batch5bTarLandTick       = 11
	batch5bTarStepOffTick    = 20
	batch5bTarGroundTick     = 23
)

type batch5bJump struct {
	cushioned *bool
	dropped   bool
}

func batch5bTarBedMade(p *game.Player) bool {
	return batch5bAttrInt(p, batch5bTarBedAttr) == 1
}

// batch5bTarSendVarbit sends a resolved varbit;
// unresolved (-1, definitions unwired) sends nothing.
func batch5bTarSendVarbit(p *game.Player, id, value int) {
	if id >= 0 {
		game.SendVarbit(p, id, value)
	}
}

// batch5bTarSetBed keeps the pit's state for the next
// login, and the client's multiloc with it.
func (s *batch5bState) batch5bTarSetBed(p *game.Player, made bool) {
	value := 0
	if made {
		value = 1
	}
	p.SetAttribute(batch5bTarBedAttr, value)
	batch5bTarSendVarbit(p, s.tarBedVarbit, value)
}

// batch5bTarRollDamage is a hard landing's damage:
// 40 to 50 inclusive (Misc.getRandom is inclusive).
func (s *batch5bState) batch5bTarRollDamage() int {
	return batch5bTarMinDamage +
		int(s.batch5bRand()*float64(batch5bTarMaxDamage-batch5bTarMinDamage+1))
}

// batch5bTarLandOnLogout: a dropped connection
// mid-jump finishes the jump before the save, so the
// player is saved on the ground rather than in the air
// on level 1. A hard landing still costs the 40-50,
// but leaves at least 1 hitpoint, since the hit queue
// no longer runs.
func (s *batch5bState) batch5bTarLandOnLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	state := s.jumping[player]
	if state == nil {
		return
	}
	if state.cushioned == nil {
		cushioned := batch5bTarBedMade(player)
		state.cushioned = &cushioned
		if cushioned {
			s.batch5bTarSetBed(player, false)
		}
	}
	game.MovePlayerTo(player, batch5bTarGround)
	if !*state.cushioned && !state.dropped && player.Skills() != nil {
		skills := player.Skills()
		remaining := skills.CurrentLevel(game.SkillHitpoints) - s.batch5bTarRollDamage()
		if remaining < 1 {
			remaining = 1
		}
		skills.SetCurrentLevel(game.SkillHitpoints, remaining, true)
	}
	delete(s.jumping, player)
	if movement := player.MovementQueue(); movement != nil {
		movement.SetBlockMovement(false)
	}
}

func (s *batch5bState) batch5bTarRestoreVarbits(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if batch5bTarBedMade(event.Player) {
		batch5bTarSendVarbit(event.Player, s.tarBedVarbit, 1)
	}
	if event.Player.GetAttribute(batch5bTarFilledAttr) == true {
		batch5bTarSendVarbit(event.Player, s.tarFilledVarbit, 1)
	}
}

func (s *batch5bState) batch5bTarFillPit(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if s.jumping[player] != nil {
		return true
	}
	if batch5bTarBedMade(player) {
		return true
	}
	inventory := player.Inventory()
	if inventory == nil || inventory.GetAmount(batch5bMushroomID) < batch5bTarMushroomsNeeded {
		player.SendMessage(batch5bTarNeedMushrooms)
		return true
	}
	inventory.Delete(batch5bMushroomID, batch5bTarMushroomsNeeded)
	player.SetAttribute(batch5bTarFilledAttr, true)
	batch5bTarSendVarbit(player, s.tarFilledVarbit, 1)
	s.batch5bTarSetBed(player, true)
	player.PerformAnimation(batch5bTarFillAnimation, 0)
	game.SendSoundEffect(player, batch5bTarFillSound, 1, 0, 1)
	if dialogue := player.GetDialogueManager(); dialogue != nil {
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewItemStatementDialogue(0, batch5bMushroomID, batch5bTarFilledLine))
		dialogue.StartDialogues(chain)
	}
	return true
}

// batch5bTarJump is the captured jump, from the tick
// the player commits to it. Clicks are ignored until
// they are back on the ground (movement blocked); the
// Logout button hold is the named gap in the header.
func (s *batch5bState) batch5bTarJump(player *game.Player) {
	movement := player.MovementQueue()
	if movement != nil {
		movement.SetBlockMovement(true)
		movement.Reset(true)
	}
	state := &batch5bJump{}
	s.jumping[player] = state
	tick := 0
	var step func()
	step = func() {
		s.batch5bSchedule(1, func() {
			if s.jumping[player] != state {
				// Landed on logout (or otherwise
				// finished): the task's stop unblocks.
				if movement != nil {
					movement.SetBlockMovement(false)
				}
				return
			}
			tick++
			// A death mid-air (poison, venom) ends the
			// jump: the respawn isn't pulled back to
			// the pit.
			if !player.IsRegistered() || batch5bHitpoints(player) <= 0 {
				delete(s.jumping, player)
				if movement != nil {
					movement.SetBlockMovement(false)
				}
				return
			}
			switch tick {
			case batch5bTarLiftTick:
				here := player.Location()
				game.MovePlayerTo(player, game.Location{X: here.X, Y: here.Y, Z: here.Z + 1})
			case batch5bTarOnMushroomTick:
				game.MovePlayerTo(player, batch5bTarOnMushroom)
			case batch5bTarBounceTick:
				player.PerformGraphic(batch5bTarBounceGraphic, 0, 0)
				player.PerformAnimation(batch5bTarThrownAnimation, 0)
				game.SendSoundEffect(player, batch5bTarThrownSound, 1, 0, 1)
			case batch5bTarThrowTick:
				game.MovePlayerTo(player, batch5bTarLanding)
			case batch5bTarLandTick:
				cushioned := batch5bTarBedMade(player)
				state.cushioned = &cushioned
				if cushioned {
					s.batch5bTarSetBed(player, false)
					player.PerformGraphic(batch5bTarBedGraphic, 0, 0)
				}
				player.PerformAnimation(batch5bTarLandingAnimation, 0)
				game.SendSoundEffect(player, batch5bTarLandingSound, 1, 0, 1)
			case batch5bTarStepOffTick:
				game.MovePlayerTo(player, batch5bTarStepOff)
			case batch5bTarGroundTick:
				game.MovePlayerTo(player, batch5bTarGround)
				state.dropped = true
				if state.cushioned == nil || !*state.cushioned {
					player.ForceChat(batch5bTarHurtLine)
					if combat := player.GetCombat(); combat != nil {
						combat.HitQueue().AddPendingDamage([]*game.HitDamage{
							game.NewHitDamage(s.batch5bTarRollDamage(), game.HitMaskRed),
						})
					}
					game.SendSoundEffect(player, batch5bTarHurtSound, 1, batch5bTarHurtSoundDelay, 1)
				}
				delete(s.jumping, player)
				if movement != nil {
					movement.SetBlockMovement(false)
				}
				return
			}
			step()
		})
	}
	step()
}

func (s *batch5bState) batch5bTarJumpOn(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if s.jumping[player] != nil {
		return true
	}
	if batch5bTarBedMade(player) {
		s.batch5bTarJump(player)
		return true
	}
	s.batch5bPrompt(player, batch5bTarWarning,
		batch5bTarTakeRisk, plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch5bTarJump(p)
		}),
		batch5bTarDecline, plugins.PromptCallback(func(*game.Player, int, string) {}))
	return true
}

// TarSwampMushroomPlugin is world/TarSwampMushroom
// (members upstream).
var TarSwampMushroomPlugin = plugins.Plugin{
	Name:        "TarSwampMushroom",
	Description: "Fossil Island's Tar Swamp rubber cap mushroom: Jump on throws the player to the mud pit, softened by 9 bittercaps (Fill).",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5b.attach(api)
		api.PersistAttribute(batch5bTarBedAttr, 0)
		api.PersistAttribute(batch5bTarFilledAttr, false)
		api.OnPlayerLogin(batch5b.batch5bTarRestoreVarbits)
		api.OnPlayerLogout(batch5b.batch5bTarLandOnLogout)
		api.OnObjectInteractionNamed("Rubber cap mushroom", map[string]plugins.ObjectInteractionHandler{
			"Jump on": batch5b.batch5bTarJumpOn,
		})
		api.OnObjectInteractionNamed("Mud pit", map[string]plugins.ObjectInteractionHandler{
			"Fill": batch5b.batch5bTarFillPit,
		})
	},
}

// ---------------------------------------------------------------------------
// WaterbirthPressureDoors
// (areas/WaterbirthPressureDoors.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch5bInviswallID       = 38848 // cache gameval inviswall
	batch5bDoorX             = 2491
	batch5bPadX              = 2490
	batch5bDropAnimation     = 827
	batch5bDoorOpenSound     = 1066
	batch5bDoorOpenSoundRng  = 5
	batch5bTakeRockSound     = 2582
	batch5bPadOpenTicks      = 49 // west open turns back (captured)
	batch5bExitStepTicks     = 2  // east: step to middle row
	batch5bExitShutTicks     = 4  // east: door shut after opening
	batch5bDoorWalkAnimation = 819
	batch5bDoorShape         = 10
	batch5bDoorFace          = 1
	batch5bOpenDoorID        = 8963 // DOOR_217
)

// Closed door id -> the door's south row (its pads are
// this row and two north).
var batch5bPressureDoors = map[int]int{
	8960: 10130, // DOOR_216
	8959: 10146, // DOOR_215
	8958: 10162, // DOOR_214
}

type batch5bRock struct {
	npc   *game.NPC
	owner *game.Player
}

type batch5bDoorState struct {
	row        int
	inviswalls bool
	pending    bool
}

func batch5bPadRows() map[int]bool {
	rows := map[int]bool{}
	for _, y := range batch5bPressureDoors {
		rows[y] = true
		rows[y+2] = true
	}
	return rows
}

func batch5bOnPad(loc game.Location) bool {
	return loc.Z == 0 && loc.X == batch5bPadX && batch5bPadRows()[loc.Y]
}

func (s *batch5bState) batch5bRockAt(x, y, z int) *batch5bRock {
	key := batch5bTileKey(game.Location{X: x, Y: y, Z: z})
	rock := s.rocks[key]
	if rock != nil && rock.npc != nil && !rock.npc.IsRegistered() {
		delete(s.rocks, key)
		return nil
	}
	return rock
}

func (s *batch5bState) batch5bPadHeld(x, y, z int, opener *game.Player) bool {
	if s.batch5bRockAt(x, y, z) != nil {
		return true
	}
	candidates := []*game.Player{opener}
	if s.players != nil {
		candidates = s.players()
	}
	for _, player := range candidates {
		if player == nil || !player.IsRegistered() {
			continue
		}
		at := player.Location()
		if at.X == x && at.Y == y && at.Z == z {
			return true
		}
	}
	return false
}

func (s *batch5bState) batch5bPadsHeld(row int, opener *game.Player) bool {
	return s.batch5bPadHeld(batch5bPadX, row, 0, opener) &&
		s.batch5bPadHeld(batch5bPadX, row+2, 0, opener)
}

// batch5bDropPetRock: dropping the pet rock on a pad
// puts the Pet rock NPC there instead.
func (s *batch5bState) batch5bDropPetRock(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != batch5bPetRockItemID || !event.DropToGround {
		return
	}
	player := event.Player
	at := player.Location()
	if !batch5bOnPad(at) || s.batch5bRockAt(at.X, at.Y, at.Z) != nil {
		return
	}
	npc := s.batch5bSpawnNpc(batch5bPetRockNPCID, at, nil)
	if npc == nil {
		// No spawner installed: do not claim the drop,
		// so the rock lands as an ordinary item rather
		// than vanishing (see the file header).
		return
	}
	event.Handled = true
	event.DropToGround = false
	if inventory := player.Inventory(); inventory != nil {
		inventory.SetItem(event.Slot, game.NewItem(-1, 0))
		inventory.RefreshItems()
	}
	player.PerformAnimation(batch5bDropAnimation, 0)
	npc.SetSkipDefaultRespawn(true)
	npc.SetFace(game.DirSouth)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	s.rocks[batch5bTileKey(at)] = &batch5bRock{npc: npc, owner: player}
}

func (s *batch5bState) batch5bRemoveRock(key string, rock *batch5bRock) {
	delete(s.rocks, key)
	s.batch5bRemoveNpc(rock.npc)
}

// batch5bTakePetRock: only the player who dropped a
// rock can Take it back.
func (s *batch5bState) batch5bTakePetRock(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	for key, rock := range s.rocks {
		if rock.npc != event.NPC {
			continue
		}
		player := event.Player
		if rock.owner != player {
			return true
		}
		if player.Inventory() == nil || player.Inventory().GetFreeSlots() <= 0 {
			if player.Inventory() != nil {
				player.Inventory().Full()
			}
			return true
		}
		s.batch5bRemoveRock(key, rock)
		player.Inventory().Add(game.NewItem(batch5bPetRockItemID, 1), true)
		game.SendSoundEffect(player, batch5bTakeRockSound, 1, 0, 1)
		return true
	}
	return false
}

// batch5bReturnRocks: a dropped rock goes back to its
// owner's inventory on logout (the bank when full).
func (s *batch5bState) batch5bReturnRocks(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	for key, rock := range s.rocks {
		if rock.owner != player {
			continue
		}
		s.batch5bRemoveRock(key, rock)
		rockItem := game.NewItem(batch5bPetRockItemID, 1)
		if player.Inventory() != nil && player.Inventory().GetFreeSlots() > 0 {
			player.Inventory().Add(rockItem, true)
		} else if bank := player.Bank(game.BankGetTabForItem(player, batch5bPetRockItemID)); bank != nil {
			bank.Add(rockItem, false)
		}
	}
}

func (s *batch5bState) batch5bDoorAt(id, row int) plugins.GameObject {
	objects := s.batch5bObjects()
	if objects == nil {
		return nil
	}
	return objects.Get(id, game.Location{X: batch5bDoorX, Y: row, Z: 0})
}

// batch5bSwapDoor is one loc_add_change in place, as
// live sends it (no removal first).
func (s *batch5bState) batch5bSwapDoor(fromID, toID, row int) bool {
	objects := s.batch5bObjects()
	if objects == nil {
		return false
	}
	tile := game.Location{X: batch5bDoorX, Y: row, Z: 0}
	current := objects.Get(fromID, tile)
	if current == nil {
		current = game.NewGameObject(fromID, tile, batch5bDoorShape, batch5bDoorFace, nil)
	}
	objects.ReplaceInPlace(current,
		game.NewGameObject(toID, tile, batch5bDoorShape, batch5bDoorFace, nil))
	return true
}

func (s *batch5bState) batch5bSetInviswalls(row int, present bool) {
	objects := s.batch5bObjects()
	if objects == nil {
		return
	}
	for dy := 0; dy < 3; dy++ {
		tile := game.Location{X: batch5bDoorX, Y: row + dy, Z: 0}
		if present {
			objects.Register(game.NewGameObject(batch5bInviswallID, tile, 0, 0, nil), true)
		} else if wall := objects.Get(batch5bInviswallID, tile); wall != nil {
			objects.Deregister(wall, true)
		}
	}
}

func (s *batch5bState) batch5bOpenDoor(doorID, row, ticks int, inviswalls bool) {
	if !s.batch5bSwapDoor(doorID, batch5bOpenDoorID, row) {
		return
	}
	s.openDoors[doorID] = &batch5bDoorState{row: row, inviswalls: inviswalls}
	if inviswalls {
		s.batch5bSetInviswalls(row, true)
	}
	s.batch5bPlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: batch5bDoorOpenSound,
		X:       batch5bDoorX,
		Y:       row,
		Level:   0,
		Radius:  batch5bDoorOpenSoundRng,
	})
	s.batch5bSchedule(ticks, func() { s.batch5bShutDoor(doorID) })
}

func (s *batch5bState) batch5bShutDoor(doorID int) {
	state := s.openDoors[doorID]
	if state == nil {
		return
	}
	delete(s.openDoors, doorID)
	s.batch5bSwapDoor(batch5bOpenDoorID, doorID, state.row)
	if state.inviswalls {
		s.batch5bSetInviswalls(state.row, false)
	}
}

// batch5bStillBesideDoor: still at the door's east
// side; a teleport or walk-away during the exit
// cancels it.
func batch5bStillBesideDoor(player *game.Player, middle game.Location) bool {
	if !player.IsRegistered() {
		return false
	}
	at := player.Location()
	dy := at.Y - middle.Y
	if dy < 0 {
		dy = -dy
	}
	return at.Z == middle.Z && at.X == middle.X && dy <= 1
}

// batch5bLetOutDoor: from the east, line up on the
// middle row, then walk the two tiles west through
// the door.
func (s *batch5bState) batch5bLetOutDoor(player *game.Player, doorID, row int) {
	middle := game.Location{X: batch5bDoorX + 1, Y: row + 1, Z: 0}
	s.openDoors[doorID] = &batch5bDoorState{row: row, pending: true}
	s.batch5bSchedule(batch5bExitStepTicks, func() {
		if !batch5bStillBesideDoor(player, middle) {
			delete(s.openDoors, doorID)
			return
		}
		if !player.Location().Equals(middle) {
			game.MovePlayerTo(player, middle)
		}
		s.batch5bSchedule(1, func() {
			delete(s.openDoors, doorID)
			if !batch5bStillBesideDoor(player, middle) {
				return
			}
			s.batch5bOpenDoor(doorID, row, batch5bExitShutTicks, true)
			s.batch5bForceMove(player, &game.ForceMovement{
				Start:        middle,
				Delta:        game.Location{X: -2, Y: 0, Z: 0},
				Speed:        0,
				ReverseSpeed: 30,
				Direction:    3, // west, 0 north / 1 east / 2 south / 3 west
				Animation:    batch5bDoorWalkAnimation,
			})
		})
	})
}

func (s *batch5bState) batch5bOpenPressureDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	row, ok := batch5bPressureDoors[event.ObjectID]
	if !ok || event.Location.X != batch5bDoorX ||
		event.Location.Y != row || event.Location.Z != 0 {
		return false
	}
	if s.openDoors[event.ObjectID] != nil {
		return true
	}
	player := event.Player
	if player.Location().X > batch5bDoorX {
		s.batch5bLetOutDoor(player, event.ObjectID, row)
		return true
	}
	if !s.batch5bPadsHeld(row, player) || s.batch5bDoorAt(event.ObjectID, row) == nil {
		return true
	}
	s.batch5bOpenDoor(event.ObjectID, row, batch5bPadOpenTicks, false)
	return true
}

// WaterbirthPressureDoorsPlugin is
// areas/WaterbirthPressureDoors (members upstream).
var WaterbirthPressureDoorsPlugin = plugins.Plugin{
	Name:        "WaterbirthPressureDoors",
	Description: "Waterbirth Island Dungeon's pressure-pad doors: two held pads (a second player or a dropped pet rock) open them, and they let players back out.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5b.attach(api)
		api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
			"Open": batch5b.batch5bOpenPressureDoor,
		})
		api.OnItemDropPolicy(batch5b.batch5bDropPetRock)
		api.OnNpcInteraction("<col=ff9040>Pet rock</col>", map[string]plugins.NpcInteractionHandler{
			"Take": batch5b.batch5bTakePetRock,
		})
		api.OnPlayerLogout(batch5b.batch5bReturnRocks)
	},
}
