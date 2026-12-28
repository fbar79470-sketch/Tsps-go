// This file (Worker B, Phase 142 batch 4) ports seven
// areas/world entries, behaviour transcribed from
// tsps-main server/plugins (no verbatim imports; the
// Museum Camp build table and the train's stations/ride
// ticks are transcribed from areas/data/museum-camp.json
// and world/data/dorgesh-kaan-train.json):
//
//   - world/FireOfEternalLight (members): build a Fire of
//     Eternal Light in the Mole Hole, Lumbridge Swamp
//     Caves and Mos Le'Harmless Cave Old fire pits after
//     Making Friends with My Arm.
//   - areas/BabaYagasHouse (members): the walking House's
//     Go-inside, its camera shake inside, and the door
//     back out beside wherever the house has walked.
//   - areas/MuseumCamp (members): Fossil Island Museum
//     Camp's five Construction improvements (bank chest,
//     well, cooking pot, spinning wheel, loom) and
//     petting the camp dog. The cleaning bench is
//     FossilStorage's, already ported.
//   - areas/CharredIsland (members): the dark hole down
//     to the Charred Dungeon (a rope tied once) and the
//     dungeon's Old chest of Zamorakian paint.
//   - world/CustomAnimations (no members flag upstream):
//     the cache editor's animation/graphic assets loaded
//     from data/definitions/custom-definitions.json +
//     data/assets, served at /api/custom-animations[-data]
//     and sent to players at login. The file-format half
//     is world/CustomAnimationFiles.cjs transcribed.
//   - world/Bellshroom (members): breadcrumbs fed to the
//     Tar Swamp Bellshroom swallow the player into
//     Charles Charlington's clearing; searching Charles
//     gives the Archaeologist's diary. The clearing's
//     Exit bellshroom is a loc teleport, already ported
//     with that table.
//   - world/DorgeshKaanTrain (members): after Another
//     Slice of H.A.M., stepping into either station's
//     train rides to the other city, cutscene included.
//
// Seam census (Go, HEAD b90e8d0): none of the seven had
// Go handling (Baba Yaga appears only as a Settings
// camera-shake row; Charred Dungeon only as slayer
// geography; Museum Camp only in FossilStorage/Peter
// descriptions). The generic systems they ride already
// exist and are reused, not duplicated: doors'
// "door:toggle" claim, ladders' climb claim and
// ladders:climbUp/climbDown events, "quest:is-complete",
// "diary:task", "collection-log:obtain", the
// multi-chatbox prompt (api.SendMultiChatboxPrompt),
// interfaces.SendCameraShake (the CameraShake port,
// "babaYaga" row included), zones (OnZoneEnter/Exit),
// content endpoints (RegisterContentEndpoint), the
// content-data packet (protocol.EncodeContentData via
// the session's SendContentData), and game.BankContains.
// Ids upstream resolves through CacheDefinitions
// gamevals were cache-read against the rev-242 cache
// and are transcribed as literals below (pit locs
// 33336-33338 / varbits 6532-6534, fossil multilocs
// 31427/31429-31432 / varbits 5800/5802-5805, dark hole
// 60073 / rope 60076 / varbit 19537, old chest 60009,
// bellshroom 30670, slice_train_driveby 258, fov_clamp
// 4606, seqs human_poh_build 3676 / human_pickupfloor
// 827, and the museum materials/nails), so those
// entries need no cache wiring. Item/NPC ids are from
// the upstream generated identifier classes
// (cache-derived). Hammers/Saws (items/Hammers.js,
// Saws.js) are transcribed as the id lists below; no Go
// shared helper exists yet.
//
// Wiring the coordinator must add (pluginwiring):
//   - SetBatch4BRegion(world.RegionManager()) and
//     SetBatch4BNpcs(...) for Baba Yaga's exit-tile
//     blocked check and house lookup. Unwired, the exit
//     picks the first captured offset unblocked and the
//     house is read at its spawn tile.
//   - SetDefinitionsBatch4B(defs) so CustomAnimations
//     can validate a graphic's cache animation id, and
//     SetBatch4BAssetsRoot(root) if the server root is
//     not the working directory (assets live at
//     <root>/data/assets, the document at
//     <root>/data/definitions/custom-definitions.json).
//   - SetBatch4BFrameMapData(...) once the cache can
//     serve frame-map bytes (upstream
//     CacheDefinitions.getFrameMapData; no Go reader
//     exists yet). Unwired, an animation whose frames
//     use a cache frame map fails to load, as upstream
//     fails one whose frame map the cache lacks.
//
// Deviations and named gaps:
//   - CustomAnimations registry: upstream registers the
//     rows into CacheDefinitions (registerCustomAnimations)
//     so getSeq/getSeqId/getSpotanim/
//     getCustomSpotanimId resolve them server-side. Go's
//     cache has no custom seq/spotanim overlay, so the
//     registry lives in this file (Batch4BCustomSeqID /
//     Batch4BCustomSpotanimID) and cache lookups do not
//     see custom animations until that seam lands. The
//     client still receives the rows at login, as
//     upstream. A graphic's cache-animation existence
//     check is skipped when no definitions are wired.
//   - MuseumCamp spinning-wheel route: upstream sets
//     routeEvent.approachRange = 1 for the built wheel;
//     Go's ObjectRouteEvent has no ApproachRange field
//     (the MessageScrolls gap), so a player already
//     within a tile with a clear line spins where they
//     stand, and a player further away walks the
//     ordinary route instead of stopping a tile out.
//   - DorgeshKaanTrain scene: upstream rides
//     quests/QuestScenes (createQuestScenes). That
//     factory lives in the quests package, whose init
//     registers every quest plugin; importing it here
//     would couple this package to the quest catalogue,
//     so the slice the train uses (private-area scene,
//     fade, controls, side tabs, end-on-leave/logout) is
//     transcribed below with QuestScenes' constants.
//     The scene rules allowSummonPet/barsFollowers are
//     recorded but unenforced, as in the Go QuestScenes
//     port itself.
//   - Bellshroom/CharredIsland/BabaYaga moves are
//     SetLocation/MovePlayerTo with no animation, as
//     upstream moveTo; the swallow's fade mount is
//     closed by target UID (upstream closes the mount
//     object), which is the same overlay slot.
package upstreamdelta

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Transcribed ids (upstream identifier classes and
// rev-242 cache gamevals, cache-read).
const (
	batch4bHammerID         = 2347  // HAMMER
	batch4bImcandoHammerID  = 25644 // IMCANDO_HAMMER
	batch4bImcandoOffhandID = 29775 // IMCANDO_HAMMER_OFF_HAND_
	batch4bSawID            = 8794  // SAW
	batch4bCrystalSawID     = 9625  // CRYSTAL_SAW
	batch4bAmysSawID        = 24880 // AMYS_SAW
	batch4bAmysSawOffhandID = 29774 // AMYS_SAW_OFF_HAND_
	batch4bTinderboxID      = 590   // TINDERBOX / obj tinderbox
	batch4bRopeID           = 954   // ROPE / obj rope
	batch4bMahoganyPlankID  = 8782  // MAHOGANY_PLANK
	batch4bSteelBarID       = 2353  // STEEL_BAR / obj steel_bar
	batch4bTeSaltID         = 22593 // TE_SALT
	batch4bEfhSaltID        = 22595 // EFH_SALT
	batch4bUrtSaltID        = 22597 // URT_SALT
	batch4bHouseNPCID       = 3836  // HOUSE
	batch4bHouseDoorID      = 16774 // DOOR_363
	batch4bDogNPCID         = 7771  // DOG_2 (Museum Camp)
	batch4bCharlesNPCID     = 7788  // Charles Charlington (cache name scan)
	batch4bBellshroomID     = 30670 // loc fossil_flora_swamp_bellshroom
	batch4bDiaryID          = 21629 // obj fossil_swamp_diary
	batch4bCharredKeyID     = 32432 // obj sailing_gerardus_unquiet_trinket
	batch4bPaintID          = 32104 // obj sailing_paint_zamorakian
	batch4bBuildSeq         = 3676  // seq human_poh_build
	batch4bPickupSeq        = 827   // seq human_pickupfloor
	batch4bTrainOverlayID   = 258   // interface slice_train_driveby
	batch4bFovClampVarbit   = 4606  // varbit fov_clamp
	batch4bOverlayUID       = (161 << 16) | 1
	batch4bFadeInterfaceID  = 174 // fade overlay group
	batch4bFadeScriptID     = 948 // fade_overlay clientscript
)

// batch4bHammerIDs / batch4bSawIDs are Hammers.hammerIds
// / Saws.sawIds: carried or wielded (weapon or shield
// slot for the off-hand copies).
var (
	batch4bHammerIDs = []int{batch4bHammerID, batch4bImcandoHammerID, batch4bImcandoOffhandID}
	batch4bSawIDs    = []int{batch4bSawID, batch4bCrystalSawID, batch4bAmysSawID, batch4bAmysSawOffhandID}
)

func batch4bHoldsTool(p *game.Player, ids []int) bool {
	if p == nil {
		return false
	}
	if inv := p.Inventory(); inv != nil {
		for _, id := range ids {
			if inv.GetAmount(id) > 0 {
				return true
			}
		}
	}
	if eq := p.Equipment(); eq != nil {
		for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
			wielded := eq.ItemAt(slot).ID()
			for _, id := range ids {
				if wielded == id {
					return true
				}
			}
		}
	}
	return false
}

// batch4bSender is the session surface this file sends
// through (PacketSender upstream); a session without it
// drops the sends.
type batch4bSender interface {
	SendVarbit(id, value int)
	SendCameraReset()
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendTabInterface(tabID, interfaceID int)
	SendGameframeTabSetup(group int)
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
	SendPacket(packet []byte)
	SendContentData(source string, datasets []protocol.ContentDataset)
}

func batch4bSenderOf(p *game.Player) batch4bSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch4bSender)
	return s
}

// Batch4BRegion is the region-collision surface Baba
// Yaga's exit-tile check reads (upstream
// core.RegionManager.blocked(tile, null)). The world's
// *game.RegionManager satisfies it directly.
type Batch4BRegion interface {
	BlockedInArea(pos game.Location, area *game.PrivateArea) bool
}

// batch4bState is batch 4 worker B's shared state.
type batch4bState struct {
	api  *plugins.Api
	emit func(name string, payload any)

	scheduleDelay func(delay int, fn func()) func() // test seam; nil = task manager
	rand          func() float64                    // test seam; nil = math/rand
	region        Batch4BRegion                     // wiring seam; nil = nothing blocked
	npcs          func() []*game.NPC                // wiring seam; nil = house at spawn
	defs          *cache.CacheDefinitions           // wiring seam; nil = no cache checks
	frameMapData  func(id int) ([]byte, bool)       // wiring seam; nil = cache has no frame maps
	assetsRoot    string                            // wiring seam; "" = working directory

	building   map[*game.Player]*struct{}
	swallowing map[*game.Player]bool
	waiting    map[*game.Player]*batch4bWaiting
	riding     map[*game.Player]*batch4bRide
	scenes     map[*game.Player]*batch4bScene

	customRows       []map[string]any
	customPackets    [][]map[string]any
	customAnimations []batch4bAsset
	customGraphics   []batch4bAsset
}

func newBatch4bState() *batch4bState {
	return &batch4bState{
		building:   map[*game.Player]*struct{}{},
		swallowing: map[*game.Player]bool{},
		waiting:    map[*game.Player]*batch4bWaiting{},
		riding:     map[*game.Player]*batch4bRide{},
		scenes:     map[*game.Player]*batch4bScene{},
	}
}

var batch4b = newBatch4bState()

func (s *batch4bState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch4bState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetBatch4BRegion installs the region-collision surface
// Baba Yaga's exit check reads. The coordinator wiring
// must call it before hub load.
func SetBatch4BRegion(region Batch4BRegion) { batch4b.region = region }

// SetBatch4BNpcs installs the world NPC list Baba Yaga's
// house lookup scans (upstream core.World.getNpcs). The
// coordinator wiring must call it before hub load.
func SetBatch4BNpcs(fn func() []*game.NPC) { batch4b.npcs = fn }

// SetDefinitionsBatch4B installs the cache definitions
// CustomAnimations validates graphic animation ids
// against. The coordinator wiring must call it before
// hub load.
func SetDefinitionsBatch4B(defs *cache.CacheDefinitions) { batch4b.defs = defs }

// SetBatch4BAssetsRoot installs the server root the
// cache editor's document and assets live under
// (<root>/data/...). Empty means the working directory.
func SetBatch4BAssetsRoot(root string) { batch4b.assetsRoot = root }

// SetBatch4BFrameMapData installs the cache frame-map
// reader CustomAnimations checks animation frames
// against (upstream CacheDefinitions.getFrameMapData).
func SetBatch4BFrameMapData(fn func(id int) ([]byte, bool)) { batch4b.frameMapData = fn }

// batch4bSchedule runs fn after delay ticks (upstream
// CountdownTask) and returns a cancel func; without a
// task manager the action never runs.
func (s *batch4bState) batch4bSchedule(delay int, fn func()) func() {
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

func (s *batch4bState) batch4bRand() float64 {
	if s.rand != nil {
		return s.rand()
	}
	return rand.Float64()
}

func batch4bHitpoints(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

func batch4bStartChain(p *game.Player, chain *game.DialogueChainBuilder) {
	if p == nil || chain == nil {
		return
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(chain)
	}
}

// batch4bBox is a one-line message box (StatementDialogue
// + EndDialogue, as upstream's box helpers build).
func batch4bBox(p *game.Player, text string) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	chain.Add(game.NewEndDialogue(1))
	batch4bStartChain(p, chain)
}

func (s *batch4bState) batch4bQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", request)
	return request.Complete
}

func init() {
	plugins.Register(FireOfEternalLightPlugin)
	plugins.Register(BabaYagasHousePlugin)
	plugins.Register(MuseumCampPlugin)
	plugins.Register(CharredIslandPlugin)
	plugins.Register(CustomAnimationsPlugin)
	plugins.Register(BellshroomPlugin)
	plugins.Register(DorgeshKaanTrainPlugin)
}

// ---------------------------------------------------------------------------
// FireOfEternalLight (world/FireOfEternalLight.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch4bFireQuestKey     = "making_friends_with_my_arm"
	batch4bFireQuestMessage = "You can't see what would burn very well here. Perhaps you should complete Making Friends with My Arm first."
	batch4bFireMaterialsMsg = "You need 2 Steel Bars, 2 Mahogany Planks, 300 Te Salt, 100 Efh Salt, and 50 Urt Salt to build this."
	batch4bFireConstrLevel  = 35 // boostable: current level
	batch4bFireFMLevel      = 66 // not boostable: max level
	batch4bFireConstrXP     = 350
	batch4bFireFMXP         = 300
	batch4bFireBuildSound   = 938  // synth poh_build_wood
	batch4bFireLitSound     = 2596 // synth fire_lit
	batch4bFireLitDelay     = 30
)

// batch4bFirePit is one Eternal Light pit: its multiloc,
// the varbit that shows the fire, and the saved
// attribute that keeps it built.
type batch4bFirePit struct {
	loc       int
	varbit    int
	attribute string
}

var batch4bFirePits = []batch4bFirePit{
	{loc: 33336, varbit: 6532, attribute: "fire-of-eternal-light:mole-hole"},             // my2arm_fire_pit_mole / my2arm_fire_mole
	{loc: 33337, varbit: 6533, attribute: "fire-of-eternal-light:lumbridge-swamp-caves"}, // my2arm_fire_pit_lumb / my2arm_fire_lumb
	{loc: 33338, varbit: 6534, attribute: "fire-of-eternal-light:mos-le-harmless-cave"},  // my2arm_fire_pit_horrors / my2arm_fire_horrors
}

var batch4bFireMaterials = [][2]int{
	{batch4bMahoganyPlankID, 2},
	{batch4bSteelBarID, 2},
	{batch4bTeSaltID, 300},
	{batch4bEfhSaltID, 100},
	{batch4bUrtSaltID, 50},
}

func batch4bFirePitFor(objectID int) *batch4bFirePit {
	for i := range batch4bFirePits {
		if batch4bFirePits[i].loc == objectID {
			return &batch4bFirePits[i]
		}
	}
	return nil
}

// batch4bBuildFire is Build on an Old fire pit. Only the
// three Eternal Light pits answer; the Weiss, Mort Myre
// and God Wars Dungeon pits fall through, as upstream
// does not build them. A missing level or tool refuses
// silently (no recorded line).
func (s *batch4bState) batch4bBuildFire(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	pit := batch4bFirePitFor(event.ObjectID)
	if pit == nil {
		return false
	}
	player := event.Player
	if player.GetAttribute(pit.attribute) == true {
		return true
	}
	if !s.batch4bQuestComplete(player, batch4bFireQuestKey) {
		player.SendMessage(batch4bFireQuestMessage)
		return true
	}
	skills := player.Skills()
	if skills == nil ||
		skills.CurrentLevel(game.SkillConstruction) < batch4bFireConstrLevel ||
		skills.MaxLevel(game.SkillFiremaking) < batch4bFireFMLevel ||
		!batch4bHoldsTool(player, batch4bHammerIDs) ||
		!batch4bHoldsTool(player, batch4bSawIDs) ||
		player.Inventory() == nil || !player.Inventory().Contains(batch4bTinderboxID) {
		return true
	}
	inventory := player.Inventory()
	for _, material := range batch4bFireMaterials {
		if inventory.GetAmount(material[0]) < material[1] {
			player.SendMessage(batch4bFireMaterialsMsg)
			return true
		}
	}
	for _, material := range batch4bFireMaterials {
		inventory.Delete(material[0], material[1])
	}
	player.SetAttribute(pit.attribute, true)
	game.SendVarbit(player, pit.varbit, 1)
	player.PerformAnimation(batch4bBuildSeq, 0)
	game.SendSoundEffect(player, batch4bFireBuildSound, 1, 0, 1)
	game.SendSoundEffect(player, batch4bFireLitSound, 1, batch4bFireLitDelay, 1)
	skills.AddExperiences(game.SkillFiremaking, batch4bFireFMXP)
	skills.AddExperiences(game.SkillConstruction, batch4bFireConstrXP)
	return true
}

// batch4bRestoreFires re-sends built fires at login
// (varbits are not saved).
func (s *batch4bState) batch4bRestoreFires(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for _, pit := range batch4bFirePits {
		if event.Player.GetAttribute(pit.attribute) == true {
			game.SendVarbit(event.Player, pit.varbit, 1)
		}
	}
}

// FireOfEternalLightPlugin is world/FireOfEternalLight
// (members upstream).
var FireOfEternalLightPlugin = plugins.Plugin{
	Name:        "FireOfEternalLight",
	Description: "Lets players build a Fire of Eternal Light in the Old fire pits of the Mole Hole, Lumbridge Swamp Caves and Mos Le'Harmless Cave.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		for _, pit := range batch4bFirePits {
			api.PersistAttribute(pit.attribute, false)
		}
		api.OnObjectInteractionNamed("Old fire pit", map[string]plugins.ObjectInteractionHandler{
			"Build": batch4b.batch4bBuildFire,
		})
		api.OnPlayerLogin(batch4b.batch4bRestoreFires)
	},
}

// ---------------------------------------------------------------------------
// BabaYagasHouse (areas/BabaYagasHouse.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch4bBabaEnterSound = 1692
	batch4bBabaExitSound  = 85
	batch4bBabaShaking    = "baba-yagas-house:shaking"
)

var (
	batch4bBabaInside    = game.Location{X: 2451, Y: 4645, Z: 0}
	batch4bBabaHouseHome = game.Location{X: 2082, Y: 3929, Z: 0}
	// The captured exit tiles off the house's south-west
	// corner; one is picked at random, a blocked one
	// skipped.
	batch4bBabaExitOffsets = [][2]int{{1, -1}, {-1, 1}, {-1, -1}}
	// The house's interior; leaving it by any way ends
	// the shake.
	batch4bBabaInterior = struct{ minX, maxX, minY, maxY, z int }{2445, 2457, 4640, 4652, 0}
)

func batch4bBabaInsideHouse(at game.Location) bool {
	in := batch4bBabaInterior
	return at.Z == in.z && at.X >= in.minX && at.X <= in.maxX && at.Y >= in.minY && at.Y <= in.maxY
}

// batch4bAfter runs step ticks from now with the player
// held in place; logging out, dying or being moved
// elsewhere first cancels it. A player already held
// still is left be.
func (s *batch4bState) batch4bAfter(player *game.Player, ticks int, step func()) {
	movement := player.MovementQueue()
	if movement == nil || movement.IsMovementBlocked() {
		return
	}
	start := player.Location()
	movement.SetBlockMovement(true)
	movement.Reset(true)
	left := ticks
	var tick func()
	tick = func() {
		s.batch4bSchedule(1, func() {
			if !player.IsRegistered() || batch4bHitpoints(player) <= 0 ||
				!player.Location().Equals(start) {
				movement.SetBlockMovement(false)
				return
			}
			left--
			if left > 0 {
				tick()
				return
			}
			movement.SetBlockMovement(false)
			step()
		})
	}
	tick()
}

func (s *batch4bState) batch4bStartShake(player *game.Player) {
	if !player.IsRegistered() || !batch4bBabaInsideHouse(player.Location()) {
		return
	}
	// Slot 1, sine amplitude 10, frequency 25, gated by
	// the Settings "Baba Yaga's house" row.
	interfaces.SendCameraShake(player, "babaYaga", 1, 0, 10, 25)
	game.SendSoundEffect(player, batch4bBabaEnterSound, 1, 0, 1)
	player.SetAttribute(batch4bBabaShaking, true)
}

// batch4bStopShake ends the shake once, however the
// player left.
func (s *batch4bState) batch4bStopShake(player *game.Player) {
	if player == nil || player.GetAttribute(batch4bBabaShaking) != true {
		return
	}
	player.SetAttribute(batch4bBabaShaking, nil)
	if sender := batch4bSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
}

// batch4bGoInside is the House's Go-inside: inside a
// tick later, the shake and its sound a tick after that.
func (s *batch4bState) batch4bGoInside(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != batch4bHouseNPCID {
		return false
	}
	player := event.Player
	s.batch4bAfter(player, 1, func() {
		game.MovePlayerTo(player, batch4bBabaInside)
		s.batch4bSchedule(1, func() { s.batch4bStartShake(player) })
	})
	return true
}

// batch4bHouseCorner is where the house stands now: the
// nearest House NPC to its spawn, or the spawn itself.
func (s *batch4bState) batch4bHouseCorner() game.Location {
	if s.npcs == nil {
		return batch4bBabaHouseHome
	}
	best := batch4bBabaHouseHome
	bestDistance := -1
	for _, npc := range s.npcs() {
		if npc == nil || npc.ID != batch4bHouseNPCID || !npc.IsRegistered() {
			continue
		}
		at := npc.Location()
		if at.Z != batch4bBabaHouseHome.Z {
			continue
		}
		dx := at.X - batch4bBabaHouseHome.X
		if dx < 0 {
			dx = -dx
		}
		dy := at.Y - batch4bBabaHouseHome.Y
		if dy < 0 {
			dy = -dy
		}
		distance := dx
		if dy > distance {
			distance = dy
		}
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = at, distance
		}
	}
	return best
}

// batch4bBabaExitTile picks a captured exit tile beside
// the house's south-west corner, a random open one
// first.
func (s *batch4bState) batch4bBabaExitTile() game.Location {
	corner := s.batch4bHouseCorner()
	start := int(s.batch4bRand() * float64(len(batch4bBabaExitOffsets)))
	if start >= len(batch4bBabaExitOffsets) {
		start = len(batch4bBabaExitOffsets) - 1
	}
	if start < 0 {
		start = 0
	}
	var first game.Location
	for i := range batch4bBabaExitOffsets {
		offset := batch4bBabaExitOffsets[(start+i)%len(batch4bBabaExitOffsets)]
		tile := game.Location{X: corner.X + offset[0], Y: corner.Y + offset[1], Z: corner.Z}
		if i == 0 {
			first = tile
		}
		if s.region == nil || !s.region.BlockedInArea(tile, nil) {
			return tile
		}
	}
	return first
}

// batch4bOpenHouseDoor claims the interior door from
// the door system: out beside the house a tick after
// arrival, shake ended.
func (s *batch4bState) batch4bOpenHouseDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.ObjectID != batch4bHouseDoorID {
		return
	}
	event.Handled = true
	player := event.Player
	if event.Object != nil {
		door := event.Object.Location()
		player.SetPositionToFace(&door)
	}
	s.batch4bAfter(player, 1, func() {
		game.MovePlayerTo(player, s.batch4bBabaExitTile())
		game.SendSoundEffect(player, batch4bBabaExitSound, 1, 0, 1)
		s.batch4bStopShake(player)
	})
}

func (s *batch4bState) batch4bBabaInteriorArea() *game.Area {
	in := batch4bBabaInterior
	area := game.NewArea("Baba Yaga's House", []game.Boundary{
		game.NewBoundary(in.minX, in.maxX, in.minY, in.maxY, in.z),
	})
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if !logout && actor != nil && actor.IsPlayer() {
			s.batch4bStopShake(actor.AsPlayer())
		}
	}
	return area
}

// BabaYagasHousePlugin is areas/BabaYagasHouse (members
// upstream).
var BabaYagasHousePlugin = plugins.Plugin{
	Name:        "BabaYagasHouse",
	Description: "Baba Yaga's walking house on Lunar Isle: Go-inside, its camera shake, and the door back out beside wherever the house has walked.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		api.OnNpcInteraction("House", map[string]plugins.NpcInteractionHandler{
			"Go-inside": batch4b.batch4bGoInside,
		})
		api.OnCustomEvent("door:toggle", batch4b.batch4bOpenHouseDoor)
		api.RegisterArea(batch4b.batch4bBabaInteriorArea())
	},
}

// ---------------------------------------------------------------------------
// MuseumCamp (areas/MuseumCamp.plugin.js +
// areas/data/museum-camp.json, transcribed)
// ---------------------------------------------------------------------------

const batch4bMuseumBuiltAttr = "museum-camp:built"

// batch4bMuseumMaterial is one material line: item,
// amount, and the cache name the missing-items line
// uses.
type batch4bMuseumMaterial struct {
	id     int
	amount int
	name   string
}

// batch4bMuseumBuild is one camp improvement: its
// multiloc, the varbit showing its built form, level,
// XP, tools kept, materials used (in the recorded
// missing-line order), nails of any kind, and the
// success line.
type batch4bMuseumBuild struct {
	key       string
	loc       int
	name      string
	option    string
	varbit    int
	level     int
	xp        int
	tools     [][2]any // {itemID, refusal line}
	materials []batch4bMuseumMaterial
	nails     int
	built     string
}

var batch4bMuseumBuilds = []batch4bMuseumBuild{
	{
		key: "bank-chest", loc: 31427, name: "Chest pieces", option: "Build",
		varbit: 5800, level: 21, xp: 250, nails: 5, built: "You build the bank chest.",
		materials: []batch4bMuseumMaterial{{8778, 2, "Oak plank"}, {2351, 1, "Iron bar"}},
	},
	{
		key: "well", loc: 31429, name: "Ring of Stones", option: "Build on",
		varbit: 5802, level: 22, xp: 500, nails: 5, built: "You build the well.",
		materials: []batch4bMuseumMaterial{{8778, 2, "Oak plank"}, {1925, 1, "Bucket"}, {954, 1, "Rope"}},
	},
	{
		key: "cooking-pot", loc: 31430, name: "Fire pit", option: "Build on",
		varbit: 5803, level: 24, xp: 800, built: "You build the cooking pot.",
		tools:     [][2]any{{batch4bTinderboxID, "You need a tinderbox to build the cooking pot."}},
		materials: []batch4bMuseumMaterial{{2351, 1, "Iron bar"}, {1511, 2, "Logs"}, {1761, 3, "Soft clay"}},
	},
	{
		key: "spinning-wheel", loc: 31431, name: "Broken Spinning Wheel", option: "Build on",
		varbit: 5804, level: 28, xp: 1000, nails: 5, built: "You build the spinning wheel.",
		materials: []batch4bMuseumMaterial{{8778, 4, "Oak plank"}},
	},
	{
		key: "loom", loc: 31432, name: "Half-built Loom", option: "Build on",
		varbit: 5805, level: 29, xp: 1000, nails: 5, built: "You build the loom.",
		materials: []batch4bMuseumMaterial{{8778, 2, "Oak plank"}, {954, 1, "Rope"}},
	},
}

// Any nails do; the first kind held in full is used,
// lowest metal first (bronze, iron, steel, black,
// mithril, adamantite, rune).
var batch4bMuseumNails = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}

func batch4bMuseumBuildNamed(name string) *batch4bMuseumBuild {
	for i := range batch4bMuseumBuilds {
		if batch4bMuseumBuilds[i].name == name {
			return &batch4bMuseumBuilds[i]
		}
	}
	return nil
}

// batch4bMuseumBuiltKeys reads the built list; after a
// save round-trip it may come back as []any.
func batch4bMuseumBuiltKeys(p *game.Player) []string {
	switch value := p.GetAttribute(batch4bMuseumBuiltAttr).(type) {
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

func batch4bMuseumIsBuilt(p *game.Player, build *batch4bMuseumBuild) bool {
	for _, key := range batch4bMuseumBuiltKeys(p) {
		if key == build.key {
			return true
		}
	}
	return false
}

func batch4bMuseumSendBuilt(p *game.Player, build *batch4bMuseumBuild) {
	value := 0
	if batch4bMuseumIsBuilt(p, build) {
		value = 1
	}
	game.SendVarbit(p, build.varbit, value)
}

// batch4bMuseumRefuse sends the refusal as a game
// message and the same line in a message box, as
// recorded.
func batch4bMuseumRefuse(p *game.Player, text string) bool {
	p.SendMessage(text)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	batch4bStartChain(p, chain)
	return false
}

func batch4bMuseumNailsHeld(p *game.Player, build *batch4bMuseumBuild) int {
	if p.Inventory() == nil {
		return -1
	}
	for _, id := range batch4bMuseumNails {
		if p.Inventory().GetAmount(id) >= build.nails {
			return id
		}
	}
	return -1
}

// batch4bMuseumMissing is what the build still lacks,
// in the recorded "N x Item" order; nails last.
func batch4bMuseumMissing(p *game.Player, build *batch4bMuseumBuild) []string {
	var lacking []string
	for _, material := range build.materials {
		if p.Inventory() == nil || p.Inventory().GetAmount(material.id) < material.amount {
			lacking = append(lacking, strconv.Itoa(material.amount)+" x "+material.name)
		}
	}
	if build.nails > 0 && batch4bMuseumNailsHeld(p, build) < 0 {
		lacking = append(lacking, strconv.Itoa(build.nails)+" x Nails")
	}
	return lacking
}

// batch4bMuseumCanBuild checks level, tools, hammer and
// materials; the first refusal's line unless quiet.
func (s *batch4bState) batch4bMuseumCanBuild(p *game.Player, build *batch4bMuseumBuild, quiet bool) bool {
	no := func(text string) bool {
		if quiet {
			return false
		}
		return batch4bMuseumRefuse(p, text)
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillConstruction) < build.level {
		return no(fmt.Sprintf("You need at least level %d Construction to build that.", build.level))
	}
	for _, tool := range build.tools {
		if p.Inventory() == nil || p.Inventory().GetAmount(tool[0].(int)) <= 0 {
			return no(tool[1].(string))
		}
	}
	if !batch4bHoldsTool(p, batch4bHammerIDs) {
		return no("You need a hammer to build that.")
	}
	if lacking := batch4bMuseumMissing(p, build); len(lacking) > 0 {
		return no("You need " + strings.Join(lacking, ", ") + " to build that.")
	}
	return true
}

func (s *batch4bState) batch4bMuseumFinish(p *game.Player, build *batch4bMuseumBuild) {
	inventory := p.Inventory()
	nails := -1
	if build.nails > 0 {
		nails = batch4bMuseumNailsHeld(p, build)
	}
	for _, material := range build.materials {
		inventory.DeleteNumber(material.id, material.amount)
	}
	if nails >= 0 {
		inventory.DeleteNumber(nails, build.nails)
	}
	inventory.RefreshItems()
	p.SetAttribute(batch4bMuseumBuiltAttr, append(batch4bMuseumBuiltKeys(p), build.key))
	batch4bMuseumSendBuilt(p, build)
	p.SendMessage(build.built)
	if p.Skills() != nil {
		p.Skills().AddExperiences(game.SkillConstruction, build.xp)
	}
}

// batch4bMuseumBuildImprovement is Build / Build on:
// the animation now, the improvement the tick after
// (recorded). Materials or tools gone by then build
// nothing.
func (s *batch4bState) batch4bMuseumBuildImprovement(build *batch4bMuseumBuild) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		if event == nil || event.Player == nil || event.Object == nil ||
			event.Object.ID() != build.loc {
			return false
		}
		player := event.Player
		if s.building[player] != nil || batch4bMuseumIsBuilt(player, build) {
			return true
		}
		if !s.batch4bMuseumCanBuild(player, build, false) {
			return true
		}
		player.PerformAnimation(batch4bBuildSeq, 0)
		token := &struct{}{}
		s.building[player] = token
		s.batch4bSchedule(1, func() {
			if s.building[player] == token {
				delete(s.building, player)
			}
			if !player.IsRegistered() || batch4bMuseumIsBuilt(player, build) ||
				!s.batch4bMuseumCanBuild(player, build, true) {
				return
			}
			s.batch4bMuseumFinish(player, build)
		})
		return true
	}
}

// batch4bMuseumWheelRoute is upstream's approachRange=1
// for the built spinning wheel (see the file header's
// gap note): already within a tile with a clear line,
// the player spins where they stand.
func (s *batch4bState) batch4bMuseumWheelRoute(event *plugins.ObjectRouteEvent) {
	build := batch4bMuseumBuildNamed("Broken Spinning Wheel")
	if event == nil || event.Player == nil || event.Object == nil ||
		event.ObjectID != build.loc || !batch4bMuseumIsBuilt(event.Player, build) ||
		event.Definition == nil || event.Definition.Name() != "Spinning Wheel" {
		return
	}
	where := event.Object.Location()
	at := event.Player.Location()
	if at.Z != where.Z {
		return
	}
	width, length := 1, 1
	if v := event.Definition.SizeX(); v > 0 {
		width = v
	}
	if v := event.Definition.SizeY(); v > 0 {
		length = v
	}
	dx := where.X - at.X
	if v := at.X - (where.X + width - 1); v > dx {
		dx = v
	}
	if dx < 0 {
		dx = 0
	}
	dy := where.Y - at.Y
	if v := at.Y - (where.Y + length - 1); v > dy {
		dy = v
	}
	if dy < 0 {
		dy = 0
	}
	if dx > 1 || dy > 1 || !game.CanProjectileAttackBounds(at, 1, 1, where, width, length) {
		return
	}
	destination := at
	event.Destination = &destination
}

// batch4bPetDog is the camp dog's Pet; other dogs share
// the name, so anything that is not this NPC declines.
func (s *batch4bState) batch4bPetDog(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != batch4bDogNPCID {
		return false
	}
	player := event.Player
	player.PerformAnimation(batch4bPickupSeq, 0)
	player.SendMessage("You pet the dog...")
	s.batch4bSchedule(2, func() {
		if player.IsRegistered() {
			player.SendMessage("He stretches out even further on the warm ground.")
		}
	})
	return true
}

func (s *batch4bState) batch4bMuseumLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for i := range batch4bMuseumBuilds {
		if batch4bMuseumIsBuilt(event.Player, &batch4bMuseumBuilds[i]) {
			batch4bMuseumSendBuilt(event.Player, &batch4bMuseumBuilds[i])
		}
	}
}

// MuseumCampPlugin is areas/MuseumCamp (members
// upstream).
var MuseumCampPlugin = plugins.Plugin{
	Name:        "MuseumCamp",
	Description: "Fossil Island Museum Camp's improvements: building the bank chest, well, cooking pot, spinning wheel and loom with Construction, and petting the camp's dog.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		api.PersistAttribute(batch4bMuseumBuiltAttr, []any{})
		for i := range batch4bMuseumBuilds {
			build := &batch4bMuseumBuilds[i]
			api.OnObjectInteractionNamed(build.name, map[string]plugins.ObjectInteractionHandler{
				build.option: batch4b.batch4bMuseumBuildImprovement(build),
			})
		}
		api.OnNpcInteraction("Dog", map[string]plugins.NpcInteractionHandler{
			"Pet": batch4b.batch4bPetDog,
		})
		api.OnObjectRoute(batch4b.batch4bMuseumWheelRoute)
		api.OnPlayerLogin(batch4b.batch4bMuseumLogin)
	},
}

// ---------------------------------------------------------------------------
// CharredIsland (areas/CharredIsland.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch4bCharredHoleID       = 60073 // sailing_islands_dragon_island_dungeon_entrance_multiloc
	batch4bCharredRopeLocID    = 60076 // sailing_islands_dragon_island_dungeon_exit
	batch4bCharredChestID      = 60009 // gerardus_charred_chest_closed
	batch4bCharredRopedVarbit  = 19537 // dragon_island_dungeon_entrance_roped
	batch4bCharredRopedAttr    = "charred-island:dark-hole-roped"
	batch4bCharredUnlockedAttr = "charred-island:old-chest-unlocked"
	batch4bCharredTieSound     = 1774
	batch4bCharredNeedsRope    = "There is a sheer drop below the hole. You'll need a rope to get down there."
	batch4bCharredQuestion     = "Attach a rope to the top of the hole?"
	batch4bCharredTied         = "You tie the rope to the top of the hole and throw it down."
	batch4bCharredKeyBreaks    = "The charred key breaks off in the lock, but the chest opens! Inside is a large cache of paint. You take some."
	batch4bCharredTakePaint    = "You take some paint from the chest."
	batch4bCharredLocked       = "The chest is locked."
	batch4bCharredNoSpace      = "You don't have enough inventory space."
)

var (
	batch4bCharredDungeonLanding = game.Location{X: 2683, Y: 8877, Z: 0}
	batch4bCharredIslandLanding  = game.Location{X: 2637, Y: 2414, Z: 0}
)

func batch4bCharredRoped(p *game.Player) bool {
	return p.GetAttribute(batch4bCharredRopedAttr) == true
}

func batch4bCharredUnlocked(p *game.Player) bool {
	return p.GetAttribute(batch4bCharredUnlockedAttr) == true
}

func (s *batch4bState) batch4bCharredTie(player *game.Player) {
	if batch4bCharredRoped(player) || player.Inventory() == nil ||
		!player.Inventory().Contains(batch4bRopeID) {
		return
	}
	player.Inventory().Delete(batch4bRopeID, 1)
	player.SetAttribute(batch4bCharredRopedAttr, true)
	game.SendVarbit(player, batch4bCharredRopedVarbit, 1)
	player.PerformAnimation(batch4bPickupSeq, 0)
	game.SendSoundEffect(player, batch4bCharredTieSound, 1, 0, 1)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewItemStatementDialogue(0, batch4bRopeID, batch4bCharredTied))
	chain.Add(game.NewEndDialogue(1))
	batch4bStartChain(player, chain)
}

func (s *batch4bState) batch4bCharredAskToTie(player *game.Player) {
	if s.api == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(player, batch4bCharredQuestion,
		"Yes.", plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
			s.batch4bCharredTie(p)
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// batch4bCharredClimbDown is Climb-down on the dark
// hole: with the rope tied, down to the dungeon; before
// it, the rope question or the sheer drop.
func (s *batch4bState) batch4bCharredClimbDown(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bCharredHoleID {
		return false
	}
	player := event.Player
	switch {
	case batch4bCharredRoped(player):
		destination := batch4bCharredDungeonLanding
		s.emitEvent("ladders:climbDown", &ladders.ClimbEvent{
			Player: player, Object: event.Object, ObjectID: event.ObjectID,
			Destination: &destination,
		})
	case player.Inventory() != nil && player.Inventory().Contains(batch4bRopeID):
		s.batch4bCharredAskToTie(player)
	default:
		batch4bBox(player, batch4bCharredNeedsRope)
	}
	return true
}

// batch4bCharredClaimRope answers ladders' "does anyone
// own this?" for the dungeon's rope: back up beside the
// hole.
func (s *batch4bState) batch4bCharredClaimRope(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.ObjectID != batch4bCharredRopeLocID {
		return
	}
	event.Handled = true
	destination := batch4bCharredIslandLanding
	s.emitEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: event.Player, Object: event.Object, ObjectID: event.ObjectID,
		Destination: &destination,
	})
}

func (s *batch4bState) batch4bCharredUseRope(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bCharredHoleID ||
		batch4bCharredRoped(event.Player) {
		return false
	}
	s.batch4bCharredAskToTie(event.Player)
	return true
}

// batch4bCharredTakePaint puts one Zamorakian paint in
// the inventory, counted for the collection log; false
// with no room.
func (s *batch4bState) batch4bCharredTakePaint(player *game.Player) bool {
	if player.Inventory() == nil || player.Inventory().GetFreeSlots() < 1 {
		player.SendMessage(batch4bCharredNoSpace)
		return false
	}
	player.Inventory().Adds(batch4bPaintID, 1)
	s.emitEvent("collection-log:obtain", map[string]any{
		"player": player, "itemId": batch4bPaintID, "amount": 1,
	})
	return true
}

func (s *batch4bState) batch4bCharredOpenChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bCharredChestID {
		return false
	}
	player := event.Player
	if !batch4bCharredUnlocked(player) {
		player.SendMessage(batch4bCharredLocked)
	} else if s.batch4bCharredTakePaint(player) {
		player.SendMessage(batch4bCharredTakePaint)
	}
	return true
}

// batch4bCharredUseKey is the charred key on the Old
// chest: it breaks in the lock, the chest opens for
// good, and paint.
func (s *batch4bState) batch4bCharredUseKey(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bCharredChestID {
		return false
	}
	player := event.Player
	if batch4bCharredUnlocked(player) {
		return s.batch4bCharredOpenChest(&plugins.ObjectInteractionEvent{
			Player: player, Object: event.Object, ObjectID: event.ObjectID,
		})
	}
	if player.Inventory() == nil || player.Inventory().GetFreeSlots() < 1 {
		player.SendMessage(batch4bCharredNoSpace)
		return true
	}
	player.Inventory().Delete(batch4bCharredKeyID, 1)
	player.SetAttribute(batch4bCharredUnlockedAttr, true)
	s.batch4bCharredTakePaint(player)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewDoubleItemStatementDialogue(0, batch4bCharredKeyID, batch4bPaintID, batch4bCharredKeyBreaks))
	chain.Add(game.NewEndDialogue(1))
	batch4bStartChain(player, chain)
	return true
}

// CharredChestUnlockedEvent is the
// "charred-island:old-chest-unlocked" payload
// ({ player, unlocked } upstream; Gerardus asks).
type CharredChestUnlockedEvent struct {
	Player   *game.Player
	Unlocked bool
}

func (s *batch4bState) batch4bCharredAnswerUnlocked(payload any) {
	switch request := payload.(type) {
	case *CharredChestUnlockedEvent:
		if request != nil && request.Player != nil {
			request.Unlocked = batch4bCharredUnlocked(request.Player)
		}
	case map[string]any:
		if player, ok := request["player"].(*game.Player); ok && player != nil {
			request["unlocked"] = batch4bCharredUnlocked(player)
		}
	}
}

func (s *batch4bState) batch4bCharredLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil && batch4bCharredRoped(event.Player) {
		game.SendVarbit(event.Player, batch4bCharredRopedVarbit, 1)
	}
}

// CharredIslandPlugin is areas/CharredIsland (members
// upstream).
var CharredIslandPlugin = plugins.Plugin{
	Name:        "CharredIsland",
	Description: "Charred Island's dark hole down to the Charred Dungeon (a rope tied once), and the dungeon's Old chest of Zamorakian paint, unlocked with the charred key.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		api.PersistAttribute(batch4bCharredRopedAttr, false)
		api.PersistAttribute(batch4bCharredUnlockedAttr, false)
		noted := false
		api.OnObjectInteractionNamed("Old chest", map[string]plugins.ObjectInteractionHandler{
			"Open": batch4b.batch4bCharredOpenChest,
		})
		api.OnItemOnObjectNamed("Charred key", "Old chest", batch4b.batch4bCharredUseKey,
			&plugins.ItemUseFilter{Noted: &noted})
		api.OnCustomEvent("charred-island:old-chest-unlocked", batch4b.batch4bCharredAnswerUnlocked)
		api.OnObjectInteractionNamed("Dark hole", map[string]plugins.ObjectInteractionHandler{
			"Climb-down": batch4b.batch4bCharredClimbDown,
		})
		api.OnCustomEvent("ladders:climb", batch4b.batch4bCharredClaimRope)
		api.OnItemOnObjectNamed("Rope", "Dark hole", batch4b.batch4bCharredUseRope,
			&plugins.ItemUseFilter{Noted: &noted})
		api.OnPlayerLogin(batch4b.batch4bCharredLogin)
	},
}

// ---------------------------------------------------------------------------
// CustomAnimations (world/CustomAnimations.plugin.js +
// world/CustomAnimationFiles.cjs, transcribed)
// ---------------------------------------------------------------------------

const (
	batch4bCustomDataset       = "customAnimations"
	batch4bCustomPacketLimit   = 0xffff
	batch4bCustomMaxParts      = 64
	batch4bFirstFrameGroup     = 30000
	batch4bLastFrameGroup      = 32767
	batch4bFirstCustomFrameMap = 30000
	batch4bLastCustomFrameMap  = 0xffff
)

var batch4bCustomNamePattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// batch4bAsset is one cache-editor asset row
// ({ kind, id, name, file, model?, animation? }).
type batch4bAsset struct {
	kind      string
	id        int
	name      string
	file      string
	model     *int
	animation any // raw JSON value; validated in loadGraphic
}

func batch4bCustomFail(format string, args ...any) error {
	return fmt.Errorf("[custom-animations] "+format, args...)
}

// batch4bCustomAssets reads the overlay document's
// asset rows (Assets.assetsOf over Document.read): a
// missing document is the empty one; a present one must
// be { version, rows } with assets an array or absent.
func (s *batch4bState) batch4bCustomAssets() ([]map[string]any, error) {
	root := s.assetsRoot
	if root == "" {
		root = "."
	}
	path := filepath.Join(root, "data", "definitions", "custom-definitions.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	if document == nil {
		return nil, fmt.Errorf("custom-definitions.json is not { version, rows }")
	}
	if _, ok := document["rows"].([]any); !ok {
		return nil, fmt.Errorf("custom-definitions.json is not { version, rows }")
	}
	rows, _ := document["assets"].([]any)
	assets := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		entry, _ := row.(map[string]any)
		assets = append(assets, entry)
	}
	return assets, nil
}

func batch4bAssetInt(value any) (int, bool) {
	number, ok := value.(float64)
	if !ok || number != math.Trunc(number) {
		return 0, false
	}
	return int(number), true
}

// batch4bValidAsset is validEntry: integer id, lower_case
// name, neither listed twice within the kind.
func batch4bValidAsset(entry map[string]any, kind string, ids map[int]bool, names map[string]bool) (batch4bAsset, error) {
	asset := batch4bAsset{kind: kind}
	id, ok := batch4bAssetInt(entry["id"])
	if entry == nil || !ok {
		return asset, batch4bCustomFail("every %s needs an integer \"id\"", kind)
	}
	asset.id = id
	name, _ := entry["name"].(string)
	if !batch4bCustomNamePattern.MatchString(name) {
		return asset, batch4bCustomFail("%s %d needs a lower_case \"name\"", kind, id)
	}
	asset.name = name
	asset.file, _ = entry["file"].(string)
	if ids[id] {
		return asset, batch4bCustomFail("%s id %d is listed twice", kind, id)
	}
	if names[name] {
		return asset, batch4bCustomFail("%s name %s is listed twice", kind, name)
	}
	ids[id], names[name] = true, true
	if model, present := entry["model"]; present && model != nil {
		if value, ok := batch4bAssetInt(model); ok {
			asset.model = &value
		} else {
			// A non-integer model names no model asset;
			// loadGraphic refuses it there.
			invalid := -1
			asset.model = &invalid
		}
	}
	asset.animation = entry["animation"]
	return asset, nil
}

// batch4bAssetFolder is folderOf: the asset's stored
// folder, refusing a row whose file is not one of the
// store's own folders.
func (s *batch4bState) batch4bAssetFolder(entry batch4bAsset, what string) (string, error) {
	pattern := regexp.MustCompile(`^` + entry.kind + `/[0-9a-f]{8,64}$`)
	if !pattern.MatchString(entry.file) {
		return "", batch4bCustomFail("%s has no stored folder", what)
	}
	root := s.assetsRoot
	if root == "" {
		root = "."
	}
	return filepath.Join(root, "data", "assets", filepath.FromSlash(entry.file)), nil
}

// batch4bReadFolder is readFolder: every file under dir
// as relative/path -> bytes.
func batch4bReadFolder(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = data
		return nil
	})
	return files, err
}

// batch4bOp is one definition opcode with its raw
// payload.
type batch4bOp struct {
	op      int
	payload []byte
}

func batch4bAfterString(bytes []byte, o int) int {
	for o < len(bytes) && bytes[o] != 0 {
		o++
	}
	return o + 1
}

// batch4bReadSeq reads a sequence definition's opcodes
// (rev 226+).
func batch4bReadSeq(data []byte, what string) ([]batch4bOp, error) {
	var ops []batch4bOp
	o := 0
	u16 := func(p int) int { return int(data[p])<<8 | int(data[p+1]) }
	for o < len(data) {
		op := int(data[o])
		o++
		if op == 0 {
			return ops, nil
		}
		start := o
		switch {
		case op == 1:
			if o+2 > len(data) {
				return nil, batch4bCustomFail("%s: seq.dat is truncated", what)
			}
			o += 2 + u16(o)*6
		case op == 2 || op == 6 || op == 7:
			o += 2
		case op == 3 || op == 17:
			if o >= len(data) {
				return nil, batch4bCustomFail("%s: seq.dat is truncated", what)
			}
			o += 1 + int(data[o])
		case op == 4 || op == 19:
		case op == 5 || op == 8 || op == 9 || op == 10 || op == 11 || op == 16:
			o++
		case op == 12:
			if o >= len(data) {
				return nil, batch4bCustomFail("%s: seq.dat is truncated", what)
			}
			o += 1 + int(data[o])*4
		case op == 13:
			return nil, batch4bCustomFail("%s is a skeletal animation; only frame animations are supported", what)
		case op == 14:
			if o+2 > len(data) {
				return nil, batch4bCustomFail("%s: seq.dat is truncated", what)
			}
			o += 2 + u16(o)*8
		case op == 15:
			o += 4
		case op == 18:
			o = batch4bAfterString(data, o)
		default:
			return nil, batch4bCustomFail("%s: unknown sequence opcode %d", what, op)
		}
		if o > len(data) {
			return nil, batch4bCustomFail("%s: seq.dat is truncated", what)
		}
		ops = append(ops, batch4bOp{op, data[start:o]})
	}
	return nil, batch4bCustomFail("%s: seq.dat has no terminator", what)
}

// batch4bReadSpotanim reads a graphic definition's
// opcodes (rev 241).
func batch4bReadSpotanim(data []byte, what string) ([]batch4bOp, error) {
	var ops []batch4bOp
	o := 0
	for o < len(data) {
		op := int(data[o])
		o++
		if op == 0 {
			return ops, nil
		}
		start := o
		switch {
		case op == 1 || op == 2 || op == 4 || op == 5 || op == 6 || op == 42:
			o += 2
		case op == 3:
			o += 4
		case op == 7 || op == 8:
			o++
		case op == 9:
			o = batch4bAfterString(data, o)
		case op == 10:
		case op == 40 || op == 41:
			if o >= len(data) {
				return nil, batch4bCustomFail("%s: spotanim.dat is truncated", what)
			}
			o += 1 + int(data[o])*4
		default:
			return nil, batch4bCustomFail("%s: unknown graphic opcode %d", what, op)
		}
		if o > len(data) {
			return nil, batch4bCustomFail("%s: spotanim.dat is truncated", what)
		}
		ops = append(ops, batch4bOp{op, data[start:o]})
	}
	return nil, batch4bCustomFail("%s: spotanim.dat has no terminator", what)
}

func batch4bEncodeOps(ops []batch4bOp) []byte {
	var out bytes.Buffer
	for _, entry := range ops {
		out.WriteByte(byte(entry.op))
		out.Write(entry.payload)
	}
	out.WriteByte(0)
	return out.Bytes()
}

// batch4bSetOp sets an opcode's payload where the first
// of replaces was (dropping the others), or adds it.
func batch4bSetOp(ops []batch4bOp, op int, payload []byte, replaces ...int) []batch4bOp {
	if len(replaces) == 0 {
		replaces = []int{op}
	}
	var out []batch4bOp
	placed := false
	for _, entry := range ops {
		replaced := false
		for _, candidate := range replaces {
			if entry.op == candidate {
				replaced = true
			}
		}
		if !replaced {
			out = append(out, entry)
		} else if !placed {
			out = append(out, batch4bOp{op, payload})
			placed = true
		}
	}
	if !placed {
		out = append(out, batch4bOp{op, payload})
	}
	return out
}

func batch4bU16(value int) []byte { return []byte{byte(value >> 8), byte(value)} }
func batch4bU32(value int) []byte {
	return []byte{byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)}
}

// batch4bFrameList is frameList: lengths and frame ids
// from the seq frame opcode's payload.
func batch4bFrameList(payload []byte) (lengths, ids []int) {
	n := int(payload[0])<<8 | int(payload[1])
	u16 := func(k int) int { return int(payload[2+2*k])<<8 | int(payload[3+2*k]) }
	for k := 0; k < n; k++ {
		lengths = append(lengths, u16(k))
	}
	for k := 0; k < n; k++ {
		ids = append(ids, u16(n+k)+u16(2*n+k)*65536)
	}
	return lengths, ids
}

func batch4bFramePayload(lengths, ids []int) []byte {
	out := make([]byte, 2+len(ids)*6)
	put := func(at, value int) {
		out[at] = byte(value >> 8)
		out[at+1] = byte(value)
	}
	put(0, len(ids))
	for k, value := range lengths {
		put(2+2*k, value)
	}
	for k, value := range ids {
		put(2+2*(len(ids)+k), value&0xffff)
		put(2+2*(2*len(ids)+k), value/65536)
	}
	return out
}

// batch4bCheckFrame is checkFrame: a frame decodes as
// the client decodes it, all within the file.
func batch4bCheckFrame(data []byte, slots int, what string) error {
	if len(data) < 3 {
		return batch4bCustomFail("%s is truncated", what)
	}
	count := int(data[2])
	if count > slots {
		return batch4bCustomFail("%s has %d slots; its frame map has %d", what, count, slots)
	}
	o := 3 + count
	if o > len(data) {
		return batch4bCustomFail("%s is truncated", what)
	}
	for i := 0; i < count; i++ {
		flag := data[3+i]
		if flag > 7 {
			return batch4bCustomFail("%s: slot %d has an unknown flag %d", what, i, flag)
		}
		for bit := 0; bit < 3; bit++ {
			if flag&(1<<bit) == 0 {
				continue
			}
			if o >= len(data) {
				return batch4bCustomFail("%s is truncated", what)
			}
			if data[o] < 128 {
				o++
			} else {
				o += 2
			}
		}
	}
	if o > len(data) {
		return batch4bCustomFail("%s is truncated", what)
	}
	if count != 0 && o != len(data) {
		return batch4bCustomFail("%s has %d byte(s) after its last value", what, len(data)-o)
	}
	return nil
}

// batch4bCheckFrameMapData is checkFrameMapData;
// returns the slot count.
func batch4bCheckFrameMapData(data []byte, what string) (int, error) {
	if len(data) < 1 || data[0] == 0 {
		return 0, batch4bCustomFail("%s has no slots", what)
	}
	count := int(data[0])
	o := 1 + count
	if o+count > len(data) {
		return 0, batch4bCustomFail("%s is truncated", what)
	}
	labels := 0
	for i := 0; i < count; i++ {
		labels += int(data[o+i])
	}
	o += count + labels
	if o > len(data) {
		return 0, batch4bCustomFail("%s is truncated", what)
	}
	if o == len(data) {
		return count, nil
	}
	if o+2 != len(data) {
		return 0, batch4bCustomFail("%s has %d byte(s) after its labels", what, len(data)-o)
	}
	if data[o] != 0 || data[o+1] != 0 {
		return 0, batch4bCustomFail("%s is a skeletal frame map; only frame animations are supported", what)
	}
	return count, nil
}

// batch4bCheckFrameMap is checkFrameMap: a cache frame
// map is the cache's (a framemap-<id>.dat beside the
// frames must match it); any other id is a custom frame
// map whose file is checked and collected to ship.
func (s *batch4bState) batch4bCheckFrameMap(files map[string][]byte, id int, what string, custom map[int][]byte) (int, error) {
	var cached []byte
	if s.frameMapData != nil {
		if data, ok := s.frameMapData(id); ok {
			cached = data
		}
	}
	own := files[fmt.Sprintf("framemap-%d.dat", id)]
	if len(cached) >= 1 {
		if own != nil && !bytes.Equal(cached, own) {
			return 0, batch4bCustomFail("%s: framemap-%d.dat differs from the cache's; give an edited frame map its own id, from %d", what, id, batch4bFirstCustomFrameMap)
		}
		return int(cached[0]), nil
	}
	if id < batch4bFirstCustomFrameMap || id > batch4bLastCustomFrameMap {
		return 0, batch4bCustomFail("%s uses frame map %d, which the cache doesn't have (custom frame maps are %d..%d)", what, id, batch4bFirstCustomFrameMap, batch4bLastCustomFrameMap)
	}
	if own == nil {
		return 0, batch4bCustomFail("%s uses custom frame map %d but has no framemap-%d.dat", what, id, id)
	}
	slots, err := batch4bCheckFrameMapData(own, fmt.Sprintf("%s framemap-%d.dat", what, id))
	if err != nil {
		return 0, err
	}
	custom[id] = own
	return slots, nil
}

// batch4bCheckedAnimation is animationFiles' result.
type batch4bCheckedAnimation struct {
	ops             []batch4bOp
	frameOp         int // index into ops
	lengths         []int
	ids             []int
	frames          map[int][]byte
	frameOrder      []int
	customFrameMaps map[int][]byte
}

func (s *batch4bState) batch4bAnimationFiles(files map[string][]byte, what string) (*batch4bCheckedAnimation, error) {
	seq := files["seq.dat"]
	if seq == nil {
		return nil, batch4bCustomFail("%s has no seq.dat", what)
	}
	ops, err := batch4bReadSeq(seq, what)
	if err != nil {
		return nil, err
	}
	frameOp := -1
	for i, entry := range ops {
		if entry.op == 1 {
			frameOp = i
			break
		}
	}
	if frameOp < 0 {
		return nil, batch4bCustomFail("%s has no frames", what)
	}
	lengths, ids := batch4bFrameList(ops[frameOp].payload)
	checked := &batch4bCheckedAnimation{
		ops: ops, frameOp: frameOp, lengths: lengths, ids: ids,
		frames: map[int][]byte{}, customFrameMaps: map[int][]byte{},
	}
	slotsOf := map[int]int{}
	for _, id := range ids {
		if _, seen := checked.frames[id]; seen {
			continue
		}
		name := fmt.Sprintf("frames/%d-%d.dat", id/65536, id&0xffff)
		data := files[name]
		if data == nil {
			return nil, batch4bCustomFail("%s is missing %s", what, name)
		}
		if len(data) < 2 {
			return nil, batch4bCustomFail("%s %s is truncated", what, name)
		}
		framemap := int(data[0])<<8 | int(data[1])
		slots, seen := slotsOf[framemap]
		if !seen {
			slots, err = s.batch4bCheckFrameMap(files, framemap, what, checked.customFrameMaps)
			if err != nil {
				return nil, err
			}
			slotsOf[framemap] = slots
		}
		if err := batch4bCheckFrame(data, slots, what+" "+name); err != nil {
			return nil, err
		}
		checked.frames[id] = data
		checked.frameOrder = append(checked.frameOrder, id)
	}
	return checked, nil
}

// batch4bAnimationRow is animationRow: frames renumbered
// into the animation's own frame group, seq.dat pointed
// at them, custom frame maps alongside.
func batch4bAnimationRow(checked *batch4bCheckedAnimation, id int, name string, group int) map[string]any {
	fileOf := map[int]int{}
	frames := map[string]any{}
	for file, frameID := range checked.frameOrder {
		fileOf[frameID] = file
		frames[strconv.Itoa(file)] = base64.StdEncoding.EncodeToString(checked.frames[frameID])
	}
	renumbered := make([]int, len(checked.ids))
	for i, frameID := range checked.ids {
		renumbered[i] = group*65536 + fileOf[frameID]
	}
	ops := make([]batch4bOp, len(checked.ops))
	copy(ops, checked.ops)
	ops[checked.frameOp].payload = batch4bFramePayload(checked.lengths, renumbered)
	row := map[string]any{
		"kind": "seq", "id": id, "name": name,
		"data":   base64.StdEncoding.EncodeToString(batch4bEncodeOps(ops)),
		"group":  group,
		"frames": frames,
	}
	if len(checked.customFrameMaps) > 0 {
		framemaps := map[string]any{}
		for framemap, data := range checked.customFrameMaps {
			framemaps[strconv.Itoa(framemap)] = base64.StdEncoding.EncodeToString(data)
		}
		row["framemaps"] = framemaps
	}
	return row
}

// batch4bFitsPacket is fitsPacket: one row in one
// content packet.
func batch4bFitsPacket(row map[string]any) (fits bool) {
	defer func() {
		if recover() != nil {
			fits = false
		}
	}()
	packet := protocol.EncodeContentData("server", []protocol.ContentDataset{
		{Key: batch4bCustomDataset, Rows: []any{row}},
	})
	return len(packet) <= batch4bCustomPacketLimit
}

// batch4bMostThatFit is mostThatFit.
func batch4bMostThatFit(fits func(int) bool, limit int) int {
	low, high := 0, 1
	for high <= limit && fits(high) {
		low = high
		high *= 2
	}
	if high-1 < limit {
		limit = high - 1
	}
	high = limit
	for low < high {
		mid := (low + high + 1) / 2
		if fits(mid) {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return low
}

// batch4bAnimationRows is animationRows: the whole row
// when it fits one packet, else split into parts.
func batch4bAnimationRows(checked *batch4bCheckedAnimation, id int, name string, group int) ([]map[string]any, error) {
	whole := batch4bAnimationRow(checked, id, name, group)
	if batch4bFitsPacket(whole) {
		return []map[string]any{whole}, nil
	}
	wholeFrames := whole["frames"].(map[string]any)
	files := make([]string, 0, len(wholeFrames))
	for file := range wholeFrames {
		files = append(files, file)
	}
	sort.Slice(files, func(i, j int) bool {
		a, _ := strconv.Atoi(files[i])
		b, _ := strconv.Atoi(files[j])
		return a < b
	})
	first := map[string]any{}
	for key, value := range whole {
		first[key] = value
	}
	first["frames"] = map[string]any{}
	first["parts"] = batch4bCustomMaxParts
	var rows []map[string]any
	next := 0
	for len(rows) == 0 || next < len(files) {
		if len(rows) == batch4bCustomMaxParts {
			return nil, batch4bCustomFail("animation %d needs more than %d content packets", id, batch4bCustomMaxParts)
		}
		var shell map[string]any
		if len(rows) == 0 {
			shell = first
		} else {
			shell = map[string]any{"kind": "frames", "id": id, "group": group, "part": len(rows), "frames": map[string]any{}}
		}
		withFrames := func(count int) map[string]any {
			row := map[string]any{}
			for key, value := range shell {
				row[key] = value
			}
			frames := map[string]any{}
			for _, file := range files[next : next+count] {
				frames[file] = wholeFrames[file]
			}
			row["frames"] = frames
			return row
		}
		count := batch4bMostThatFit(func(count int) bool {
			return batch4bFitsPacket(withFrames(count))
		}, len(files)-next)
		if count == 0 && (len(rows) > 0 || !batch4bFitsPacket(withFrames(0))) {
			if len(rows) > 0 {
				return nil, batch4bCustomFail("animation %d: frame file %s is too big for one content packet", id, files[next])
			}
			return nil, batch4bCustomFail("animation %d: its definition is too big for one content packet", id)
		}
		rows = append(rows, withFrames(count))
		next += count
	}
	rows[0]["parts"] = len(rows)
	return rows, nil
}

// batch4bLoadAnimation is loadAnimation.
func (s *batch4bState) batch4bLoadAnimation(entry batch4bAsset, index int) ([]map[string]any, error) {
	what := fmt.Sprintf("animation %d (%s)", entry.id, entry.name)
	folder, err := s.batch4bAssetFolder(entry, what)
	if err != nil {
		return nil, err
	}
	files, err := batch4bReadFolder(folder)
	if err != nil {
		return nil, err
	}
	checked, err := s.batch4bAnimationFiles(files, what)
	if err != nil {
		return nil, err
	}
	group := batch4bFirstFrameGroup + index
	if group > batch4bLastFrameGroup {
		return nil, batch4bCustomFail("too many custom animations (frame groups end at %d)", batch4bLastFrameGroup)
	}
	return batch4bAnimationRows(checked, entry.id, entry.name, group)
}

// batch4bLoadGraphic is loadGraphic: spotanim.dat
// pointed at its model asset and its animation.
func (s *batch4bState) batch4bLoadGraphic(entry batch4bAsset, animations []batch4bAsset, models map[int]bool) (map[string]any, error) {
	what := fmt.Sprintf("graphic %d (%s)", entry.id, entry.name)
	folder, err := s.batch4bAssetFolder(entry, what)
	if err != nil {
		return nil, err
	}
	files, err := batch4bReadFolder(folder)
	if err != nil {
		return nil, err
	}
	spotanim := files["spotanim.dat"]
	if spotanim == nil {
		return nil, batch4bCustomFail("%s has no spotanim.dat", what)
	}
	ops, err := batch4bReadSpotanim(spotanim, what)
	if err != nil {
		return nil, err
	}
	if entry.model != nil {
		if !models[*entry.model] {
			return nil, batch4bCustomFail("%s: its model %d is not a model asset", what, *entry.model)
		}
		ops = batch4bSetOp(ops, 3, batch4bU32(*entry.model), 1, 3)
	}
	if entry.animation != nil {
		seqID, isInt := batch4bAssetInt(entry.animation)
		custom := false
		for _, animation := range animations {
			if animation.id == seqID {
				custom = true
			}
		}
		known := custom
		if !known && s.defs != nil {
			defined, _ := s.defs.HasDefinition("seq", seqID)
			known = defined
		}
		if !isInt || seqID < 0 || seqID > 0xfffe || (!known && s.defs != nil) {
			return nil, batch4bCustomFail("%s: unknown animation %v", what, entry.animation)
		}
		ops = batch4bSetOp(ops, 2, batch4bU16(seqID))
	}
	return map[string]any{
		"kind": "spotanim", "id": entry.id, "name": entry.name,
		"data": base64.StdEncoding.EncodeToString(batch4bEncodeOps(ops)),
	}, nil
}

// batch4bCheckSharedFrameMaps is checkSharedFrameMaps.
func batch4bCheckSharedFrameMaps(rows []map[string]any) error {
	type seen struct {
		id   int
		data string
	}
	byID := map[string]seen{}
	for _, row := range rows {
		framemaps, _ := row["framemaps"].(map[string]any)
		for id, data := range framemaps {
			text, _ := data.(string)
			if first, ok := byID[id]; ok && first.data != text {
				return batch4bCustomFail("animations %d and %d use different frame maps under id %s", first.id, row["id"], id)
			}
			if _, ok := byID[id]; !ok {
				rowID, _ := row["id"].(int)
				byID[id] = seen{rowID, text}
			}
		}
	}
	return nil
}

// batch4bLoadCustomAnimations is loadCustomAnimations:
// every animation/graphic asset checked and turned into
// the rows players get. Upstream also registers them
// into CacheDefinitions; see the header gap note.
func (s *batch4bState) batch4bLoadCustomAnimations() error {
	entries, err := s.batch4bCustomAssets()
	if err != nil {
		return err
	}
	var animations, graphics []batch4bAsset
	models := map[int]bool{}
	for _, entry := range entries {
		switch entry["kind"] {
		case "animation", "graphic":
		case "model":
			if id, ok := batch4bAssetInt(entry["id"]); ok {
				models[id] = true
			}
		}
	}
	collect := func(kind string) ([]batch4bAsset, error) {
		ids, names := map[int]bool{}, map[string]bool{}
		var assets []batch4bAsset
		for _, entry := range entries {
			if entry["kind"] != kind {
				continue
			}
			asset, err := batch4bValidAsset(entry, kind, ids, names)
			if err != nil {
				return nil, err
			}
			assets = append(assets, asset)
		}
		sort.Slice(assets, func(i, j int) bool { return assets[i].id < assets[j].id })
		return assets, nil
	}
	if animations, err = collect("animation"); err != nil {
		return err
	}
	if graphics, err = collect("graphic"); err != nil {
		return err
	}
	var rows []map[string]any
	for index, entry := range animations {
		animationRows, err := s.batch4bLoadAnimation(entry, index)
		if err != nil {
			return err
		}
		rows = append(rows, animationRows...)
	}
	for _, entry := range graphics {
		row, err := s.batch4bLoadGraphic(entry, animations, models)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	if err := batch4bCheckSharedFrameMaps(rows); err != nil {
		return err
	}
	for _, row := range rows {
		if !batch4bFitsPacket(row) {
			what := "graphic"
			if row["kind"] == "seq" {
				what = "animation"
			}
			return batch4bCustomFail("%s %d is too big for one content packet", what, row["id"])
		}
	}
	s.customRows = rows
	s.customAnimations = animations
	s.customGraphics = graphics
	s.customPackets = batch4bCustomPackets(rows)
	return nil
}

// batch4bCustomPackets is packetsOf: the rows as content
// packets, the first starting with a reset row.
func batch4bCustomPackets(rows []map[string]any) [][]map[string]any {
	fits := func(packetRows []map[string]any) (ok bool) {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		anyRows := make([]any, len(packetRows))
		for i, row := range packetRows {
			anyRows[i] = row
		}
		packet := protocol.EncodeContentData("server", []protocol.ContentDataset{
			{Key: batch4bCustomDataset, Rows: anyRows},
		})
		return len(packet) <= batch4bCustomPacketLimit
	}
	var packets [][]map[string]any
	current := []map[string]any{{"kind": "reset"}}
	for _, row := range rows {
		if len(current) > 0 && !fits(append(append([]map[string]any{}, current...), row)) {
			packets = append(packets, current)
			current = nil
		}
		current = append(current, row)
	}
	return append(packets, current)
}

func (s *batch4bState) batch4bSendCustomAnimations(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	sender := batch4bSenderOf(event.Player)
	if sender == nil {
		return
	}
	packets := s.customPackets
	if packets == nil {
		packets = batch4bCustomPackets(s.customRows)
	}
	for _, rows := range packets {
		anyRows := make([]any, len(rows))
		for i, row := range rows {
			anyRows[i] = row
		}
		sender.SendContentData("server", []protocol.ContentDataset{
			{Key: batch4bCustomDataset, Rows: anyRows},
		})
	}
}

// batch4bCustomAnimationsResource is
// customAnimationsResource.
func (s *batch4bState) batch4bCustomAnimationsResource() []map[string]any {
	models := map[int]any{}
	for _, entry := range s.customGraphics {
		if entry.model != nil {
			models[entry.id] = *entry.model
		} else {
			models[entry.id] = nil
		}
	}
	var out []map[string]any
	for _, row := range s.customRows {
		if row["kind"] == "frames" {
			continue
		}
		kind := "graphic"
		if row["kind"] == "seq" {
			kind = "animation"
		}
		entry := map[string]any{"kind": kind, "id": row["id"], "name": row["name"]}
		if group, ok := row["group"]; ok {
			entry["frameGroup"] = group
		}
		if kind == "graphic" {
			entry["model"] = models[row["id"].(int)]
		}
		out = append(out, entry)
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out
}

// Batch4BCustomSeqID resolves a custom animation's name
// (upstream CacheDefinitions.getSeqId over the custom
// registry; see the header gap note).
func Batch4BCustomSeqID(name string) (int, bool) {
	for _, entry := range batch4b.customAnimations {
		if entry.name == name {
			return entry.id, true
		}
	}
	return 0, false
}

// Batch4BCustomSpotanimID resolves a custom graphic's
// name (upstream getCustomSpotanimId).
func Batch4BCustomSpotanimID(name string) (int, bool) {
	for _, entry := range batch4b.customGraphics {
		if entry.name == name {
			return entry.id, true
		}
	}
	return 0, false
}

// CustomAnimationsPlugin is world/CustomAnimations (no
// members flag upstream). A load failure panics out of
// Register, as upstream's register throws and the plugin
// fails to load.
var CustomAnimationsPlugin = plugins.Plugin{
	Name:        "CustomAnimations",
	Description: "Loads the cache editor's animation and graphic assets as custom animations and graphics, and sends them to players at login.",
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		if err := batch4b.batch4bLoadCustomAnimations(); err != nil {
			panic(err)
		}
		api.RegisterContentEndpoint("custom-animations", func(url.Values, []string) any {
			return batch4b.batch4bCustomAnimationsResource()
		})
		// The rows every player gets at login, for pages
		// that never log in (the cache editor's previews).
		api.RegisterContentEndpoint("custom-animations-data", func(url.Values, []string) any {
			rows := make([]map[string]any, 0, len(batch4b.customRows)+1)
			rows = append(rows, map[string]any{"kind": "reset"})
			rows = append(rows, batch4b.customRows...)
			return map[string]any{"rows": rows}
		})
		api.OnPlayerLogin(batch4b.batch4bSendCustomAnimations)
	},
}

// ---------------------------------------------------------------------------
// Bellshroom (world/Bellshroom.plugin.js)
// ---------------------------------------------------------------------------

const (
	batch4bBellHungry       = "Maybe it's hungry..."
	batch4bBellSay          = "What just happened?"
	batch4bBellDiaryTaken   = "You take the Archaeologist's diary."
	batch4bBellAlreadyOwned = "Doesn't look like he knows I'm here."
	batch4bBellNoSpace      = "You don't have enough inventory space."
	batch4bBellSwallowSeq   = 7744 // fossil_bellshroom_swallow
	batch4bBellSwallowSound = 2454
	batch4bBellLandingSound = 2489
	batch4bBellFadeOut      = 15 // script 948 cycles
	batch4bBellFadeIn       = 50
)

// Task ticks after the handler (capture tick - 1).
const (
	batch4bBellEatTick     = 1
	batch4bBellSwallowTick = 3
	batch4bBellFadeOutTick = 4
	batch4bBellMoveTick    = 5
	batch4bBellFadeInTick  = 6
	batch4bBellCloseTick   = 8
)

var batch4bBellClearing = game.Location{X: 3656, Y: 3750, Z: 0}

// batch4bFade mounts the fade overlay with script 948
// (QuestScenes.fade / Bellshroom's fade).
func batch4bFade(player *game.Player, out bool, cycles int) {
	sender := batch4bSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(cycles),
	}
	if !out {
		args[1] = protocol.ScriptArgInt(0)
		args[3] = protocol.ScriptArgInt(255)
	}
	sender.MountSubInterfaceWithOptions(batch4bOverlayUID, batch4bFadeInterfaceID, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{{ScriptID: batch4bFadeScriptID, Args: args}},
		})
}

func (s *batch4bState) batch4bBellInvestigate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bBellshroomID {
		return false
	}
	if s.swallowing[event.Player] {
		return true
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, batch4bBellHungry))
	batch4bStartChain(event.Player, chain)
	return true
}

// batch4bBellAnimateLoc plays the swallow animation on
// the loc for the player and everyone around them.
func batch4bBellAnimateLoc(player *game.Player, object plugins.GameObject) {
	if object == nil {
		return
	}
	at := object.Location()
	viewers := append([]*game.Player{player}, player.LocalPlayers()...)
	for _, viewer := range viewers {
		if sender := batch4bSenderOf(viewer); sender != nil {
			sender.SendObjectAnimation(object.ID(), at.X, at.Y, at.Z,
				object.Type(), object.Face(), batch4bBellSwallowSeq)
		}
	}
}

func (s *batch4bState) batch4bBellSwallow(player *game.Player, object plugins.GameObject, breadcrumbs int) {
	movement := player.MovementQueue()
	start := player.Location()
	privateArea := player.PrivateArea()
	s.swallowing[player] = true
	movement.SetBlockMovement(true)
	movement.Reset(true)
	tick := 0
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		// Stopped before the move: the faded screen, if
		// any, is cleared too.
		if tick >= batch4bBellFadeOutTick && tick < batch4bBellCloseTick && player.IsRegistered() {
			if sender := batch4bSenderOf(player); sender != nil {
				sender.CloseSubInterface(batch4bOverlayUID)
			}
		}
		delete(s.swallowing, player)
		movement.SetBlockMovement(false)
	}
	var step func()
	step = func() {
		s.batch4bSchedule(1, func() {
			if stopped {
				return
			}
			tick++
			// Until the move, moved off their tile or into
			// or out of an instance ends it there; after
			// the move the fade back in still plays.
			moved := tick <= batch4bBellMoveTick &&
				(!player.Location().Equals(start) || player.PrivateArea() != privateArea)
			if !player.IsRegistered() || batch4bHitpoints(player) <= 0 || moved {
				stop()
				return
			}
			switch tick {
			case batch4bBellEatTick:
				if player.Inventory() == nil || !player.Inventory().Contains(breadcrumbs) {
					stop()
					return
				}
				player.Inventory().Delete(breadcrumbs, 1)
			case batch4bBellSwallowTick:
				game.SendSoundEffect(player, batch4bBellSwallowSound, 6, 13, 1)
				batch4bBellAnimateLoc(player, object)
			case batch4bBellFadeOutTick:
				batch4bFade(player, true, batch4bBellFadeOut)
			case batch4bBellMoveTick:
				player.SetLocation(batch4bBellClearing)
				face := game.Location{X: batch4bBellClearing.X, Y: batch4bBellClearing.Y - 1, Z: batch4bBellClearing.Z}
				player.SetPositionToFace(&face)
				game.SendSoundEffect(player, batch4bBellLandingSound, 1, 0, 1)
			case batch4bBellFadeInTick:
				player.ForceChat(batch4bBellSay)
				batch4bFade(player, false, batch4bBellFadeIn)
			case batch4bBellCloseTick:
				if sender := batch4bSenderOf(player); sender != nil {
					sender.CloseSubInterface(batch4bOverlayUID)
				}
				stop()
				return
			}
			step()
		})
	}
	step()
}

func (s *batch4bState) batch4bBellFeed(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != batch4bBellshroomID {
		return false
	}
	player := event.Player
	if s.swallowing[player] {
		return true
	}
	// Something else holds the player still: leave it be.
	if movement := player.MovementQueue(); movement == nil || movement.IsMovementBlocked() {
		return true
	}
	s.batch4bBellSwallow(player, event.Object, event.ItemID)
	return true
}

// batch4bOwnsItem is Bank.owns: inventory, worn
// equipment or bank tabs (placeholders own nothing;
// BankContains already reads them as 0).
func batch4bOwnsItem(player *game.Player, itemID int) bool {
	if player.Inventory() != nil && player.Inventory().GetAmount(itemID) > 0 {
		return true
	}
	if player.Equipment() != nil && player.Equipment().GetAmount(itemID) > 0 {
		return true
	}
	return game.BankContains(player, game.NewItem(itemID, 1))
}

func (s *batch4bState) batch4bSearchCharles(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != batch4bCharlesNPCID {
		return false
	}
	player := event.Player
	if batch4bOwnsItem(player, batch4bDiaryID) {
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewStatementDialogue(0, batch4bBellAlreadyOwned))
		batch4bStartChain(player, chain)
		return true
	}
	if player.Inventory() == nil || player.Inventory().GetFreeSlots() < 1 {
		player.SendMessage(batch4bBellNoSpace)
		return true
	}
	player.Inventory().Adds(batch4bDiaryID, 1)
	player.SendMessage(batch4bBellDiaryTaken)
	return true
}

// BellshroomPlugin is world/Bellshroom (members
// upstream).
var BellshroomPlugin = plugins.Plugin{
	Name:        "Bellshroom",
	Description: "Fossil Island's Tar Swamp Bellshroom: Investigate, and breadcrumbs used on it swallow the player into Charles Charlington's clearing, where searching Charles gives the Archaeologist's diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		api.OnObjectInteractionNamed("Bellshroom", map[string]plugins.ObjectInteractionHandler{
			"Investigate": batch4b.batch4bBellInvestigate,
		})
		api.OnItemOnObjectNamed("Breadcrumbs", "Bellshroom", batch4b.batch4bBellFeed, nil)
		api.OnNpcInteraction("Charles Charlington", map[string]plugins.NpcInteractionHandler{
			"Search": batch4b.batch4bSearchCharles,
		})
	},
}

// ---------------------------------------------------------------------------
// DorgeshKaanTrain (world/DorgeshKaanTrain.plugin.js +
// world/data/dorgesh-kaan-train.json, transcribed)
// ---------------------------------------------------------------------------

const (
	batch4bTrainQuestKey    = "another_slice_of_ham"
	batch4bTrainDepartTicks = 36
	batch4bTrainSound       = 3584
)

// Ride ticks from the departure (recorded).
const (
	batch4bTrainSceneTick   = 3
	batch4bTrainFadeInTick  = 4
	batch4bTrainOverlayTick = 6
	batch4bTrainFadeOutTick = 10
	batch4bTrainArriveTick  = 13
	batch4bTrainRestoreTick = 14
)

var (
	batch4bTrainSceneAt    = game.Location{X: 2542, Y: 5506, Z: 0}
	batch4bTrainSceneBound = game.NewBoundary(2536, 2552, 5500, 5520, 0)
)

// batch4bStation is one station's train compartment.
type batch4bStation struct {
	key  string
	name string
	zone *plugins.Zone
	to   string
}

var batch4bTrainStations = map[string]*batch4bStation{
	"dorgesh": {
		key: "dorgesh", name: "Dorgesh-Kaan", to: "keldagrim",
		zone: &plugins.Zone{MinX: 2479, MaxX: 2480, MinY: 5534, MaxY: 5553, Levels: []int{0}},
	},
	"keldagrim": {
		key: "keldagrim", name: "Keldagrim", to: "dorgesh",
		zone: &plugins.Zone{MinX: 2443, MaxX: 2444, MinY: 5518, MaxY: 5537, Levels: []int{0}},
	},
}

type batch4bWaiting struct {
	station string
	token   *struct{}
}

type batch4bRide struct {
	to   game.Location
	from string
}

// batch4bArrivalTile is where a rider from at steps
// off: the same place in the other train, turned half
// round between the two.
func batch4bArrivalTile(at game.Location) game.Location {
	return game.Location{X: 4923 - at.X, Y: 11071 - at.Y, Z: at.Z}
}

func batch4bTrainInside(zone *plugins.Zone, at game.Location) bool {
	if at.X < zone.MinX || at.X > zone.MaxX || at.Y < zone.MinY || at.Y > zone.MaxY {
		return false
	}
	if zone.Levels == nil {
		return true
	}
	for _, level := range zone.Levels {
		if at.Z == level {
			return true
		}
	}
	return false
}

func (s *batch4bState) batch4bTrainBoard(player *game.Player, zone *plugins.Zone) {
	var key string
	for name, station := range batch4bTrainStations {
		if station.zone == zone {
			key = name
		}
	}
	if key == "" || s.riding[player] != nil ||
		!s.batch4bQuestComplete(player, batch4bTrainQuestKey) {
		return
	}
	station := batch4bTrainStations[key]
	token := &struct{}{}
	s.waiting[player] = &batch4bWaiting{station: key, token: token}
	player.SendMessage("The train will leave for " + batch4bTrainStations[station.to].name + " shortly.")
	s.batch4bSchedule(batch4bTrainDepartTicks, func() {
		if entry := s.waiting[player]; entry == nil || entry.token != token {
			return
		}
		delete(s.waiting, player)
		if !player.IsRegistered() || batch4bHitpoints(player) <= 0 {
			return
		}
		s.batch4bTrainDepart(player, key)
	})
}

func (s *batch4bState) batch4bTrainAlight(player *game.Player, zone *plugins.Zone) {
	if entry := s.waiting[player]; entry != nil &&
		batch4bTrainStations[entry.station].zone == zone {
		delete(s.waiting, player)
	}
}

// --- the QuestScenes slice the train rides ---

const (
	batch4bSceneFadeCycles  = 50
	batch4bCutsceneVarbit   = 542
	batch4bGravestoneVarbit = 12139
	batch4bMinimapVarbit    = 6719
	batch4bMinimapOff       = 2
	batch4bSceneToplevel    = 161
	batch4bSceneCombatSlot  = 76
	batch4bSceneCombatGroup = 593
	batch4bSceneMagicSlot   = 82
)

// The side tabs a cutscene closes: slot, group.
var batch4bSceneTabs = [][2]int{{77, 320}, {78, 629}, {79, 149}, {80, 387}, {81, 541}, {87, 116}, {88, 216}}

// batch4bScene is one playing train scene: a private
// area at the drive-by room. The rules upstream passes
// (allowSummonPet false, barsFollowers true) are
// recorded by QuestScenes but unenforced there too.
type batch4bScene struct {
	area *game.PrivateArea
}

func (s *batch4bState) batch4bSceneFade(player *game.Player, out bool) {
	batch4bFade(player, out, batch4bSceneFadeCycles)
	if !out {
		// Fading in closes that mount 3 ticks later.
		sender := batch4bSenderOf(player)
		s.batch4bSchedule(3, func() {
			if sender != nil {
				sender.CloseSubInterface(batch4bOverlayUID)
			}
		})
	}
}

// batch4bSceneControls is QuestScenes.controls.
func (s *batch4bState) batch4bSceneControls(player *game.Player, active, cutscene bool) {
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active && cutscene)
	}
	sender := batch4bSenderOf(player)
	if sender == nil {
		return
	}
	minimap := 0
	if active {
		minimap = batch4bMinimapOff
	}
	sender.SendVarbit(batch4bMinimapVarbit, minimap)
	if cutscene || !active {
		cinematic := 0
		if active && cutscene {
			cinematic = 1
		}
		sender.SendVarbit(batch4bCutsceneVarbit, cinematic)
		sender.SendVarbit(batch4bGravestoneVarbit, cinematic)
		sender.SendPacket(protocol.EncodeHideNpcOps(cinematic == 1))
		sender.SendPacket(protocol.EncodeHideObjOps(cinematic == 1))
	}
}

func (s *batch4bState) batch4bSceneHideTabs(player *game.Player) {
	sender := batch4bSenderOf(player)
	if sender == nil {
		return
	}
	sender.CloseSubInterface((batch4bSceneToplevel << 16) | batch4bSceneCombatSlot)
	sender.CloseSubInterface((batch4bSceneToplevel << 16) | batch4bSceneMagicSlot)
	for _, tab := range batch4bSceneTabs {
		sender.CloseSubInterface((batch4bSceneToplevel << 16) | tab[0])
	}
}

func (s *batch4bState) batch4bSceneRestoreTabs(player *game.Player) {
	sender := batch4bSenderOf(player)
	if sender == nil {
		return
	}
	spellbook := player.Spellbook().InterfaceID()
	sender.SendTabInterface(0, batch4bSceneCombatGroup)
	sender.SendGameframeTabSetup(batch4bSceneCombatGroup)
	sender.SendTabInterface(6, spellbook)
	sender.SendGameframeTabSetup(spellbook)
	for _, tab := range batch4bSceneTabs {
		sender.SendTabInterface(tab[0], tab[1])
		sender.SendGameframeTabSetup(tab[1])
	}
	if player.Inventory() != nil {
		player.Inventory().RefreshItems()
	}
	if player.Equipment() != nil {
		player.Equipment().RefreshItems()
	}
}

// batch4bSceneOpen is QuestScenes.open for a private
// area (no instance): any scene already playing ends,
// the player enters the scene area.
func (s *batch4bState) batch4bSceneOpen(player *game.Player) {
	s.batch4bSceneEnd(player, false)
	area := game.NewPrivateArea([]game.Boundary{batch4bTrainSceneBound})
	scene := &batch4bScene{area: area}
	// Scene rules: no teleporting, no NPC aggression.
	area.Area.CanTeleportHook = func(*game.Player, int, any) *bool {
		allowed := false
		return &allowed
	}
	area.Area.NpcAggressionHook = func(*game.Player, *game.NPC) *bool {
		allowed := false
		return &allowed
	}
	prevPostLeave := area.Area.PostLeaveHook
	area.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == player && scene.area != nil {
			scene.area = nil
			s.batch4bSceneEnd(player, logout)
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	s.scenes[player] = scene
	area.Area.Enter(player)
}

// batch4bSceneEnd is QuestScenes.end: the area goes,
// controls and camera come back, and a logout end runs
// the train's sceneEnded (the save is on the other
// train).
func (s *batch4bState) batch4bSceneEnd(player *game.Player, logout bool) {
	scene := s.scenes[player]
	if scene == nil {
		return
	}
	delete(s.scenes, player)
	area := scene.area
	scene.area = nil
	if area != nil && player.Area() == area.Area {
		area.Area.Leave(player, logout)
	}
	s.batch4bSceneControls(player, false, false)
	if sender := batch4bSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
	if logout {
		s.batch4bTrainSceneEnded(player)
	}
}

// batch4bTrainSceneEnded is the onEnd for a logout: the
// save is on the other train.
func (s *batch4bState) batch4bTrainSceneEnded(player *game.Player) {
	token := s.riding[player]
	if token == nil {
		return
	}
	delete(s.riding, player)
	game.SendVarbit(player, batch4bFovClampVarbit, 0)
	player.SetLocation(token.to)
}

// batch4bTrainDepart is the ride, on the recorded
// ticks.
func (s *batch4bState) batch4bTrainDepart(player *game.Player, key string) {
	station := batch4bTrainStations[key]
	destination := batch4bTrainStations[station.to]
	token := &batch4bRide{to: batch4bArrivalTile(player.Location()), from: key}
	s.riding[player] = token
	player.SendMessage("The train takes you to " + destination.name + ".")
	s.batch4bSceneFade(player, true)
	s.batch4bSceneControls(player, true, false)
	step := func(tick int, run func()) {
		s.batch4bSchedule(tick, func() {
			if s.riding[player] != token {
				return
			}
			if !player.IsRegistered() {
				return
			}
			if batch4bHitpoints(player) <= 0 {
				s.batch4bTrainFinish(player, false)
				return
			}
			run()
		})
	}
	step(batch4bTrainSceneTick, func() {
		s.batch4bSceneOpen(player)
		game.MovePlayerTo(player, batch4bTrainSceneAt)
		s.batch4bSceneControls(player, true, true)
		game.SendVarbit(player, batch4bFovClampVarbit, 1)
		s.batch4bSceneHideTabs(player)
	})
	step(batch4bTrainFadeInTick, func() {
		s.batch4bSceneFade(player, false)
		if sender := batch4bSenderOf(player); sender != nil {
			sender.SendCameraMoveTo(2546, 5512, 350, protocol.CameraMotionRates(232, 232, false))
			sender.SendCameraLookAt(2546, 5515, 100, protocol.CameraMotionRates(44, 232, false))
		}
		game.SendSoundEffect(player, batch4bTrainSound, 1, 0, 1)
	})
	step(batch4bTrainOverlayTick, func() {
		if sender := batch4bSenderOf(player); sender != nil {
			sender.SendSubInterface(batch4bOverlayUID, batch4bTrainOverlayID, 1)
		}
	})
	step(batch4bTrainFadeOutTick, func() { s.batch4bSceneFade(player, true) })
	step(batch4bTrainArriveTick, func() { s.batch4bTrainArrive(player) })
	step(batch4bTrainRestoreTick, func() { s.batch4bTrainFinish(player, true) })
}

// batch4bTrainArrive teleports onto the other train,
// still held; the rest comes a tick later.
func (s *batch4bState) batch4bTrainArrive(player *game.Player) {
	token := s.riding[player]
	if token == nil {
		return
	}
	if s.scenes[player] != nil {
		s.batch4bSceneEnd(player, false)
	}
	game.MovePlayerTo(player, token.to)
	s.batch4bSceneControls(player, true, true)
}

// batch4bTrainFinish ends the ride: controls, tabs and
// camera back, the fade in, and, still aboard, the
// other train's line with its 36 ticks from here.
func (s *batch4bState) batch4bTrainFinish(player *game.Player, arrived bool) {
	token := s.riding[player]
	if token == nil {
		return
	}
	delete(s.riding, player)
	if s.scenes[player] != nil {
		s.batch4bSceneEnd(player, false)
	}
	s.batch4bSceneControls(player, false, false)
	if sender := batch4bSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
	game.SendVarbit(player, batch4bFovClampVarbit, 0)
	s.batch4bSceneRestoreTabs(player)
	s.batch4bSceneFade(player, false)
	if !arrived {
		return
	}
	destination := batch4bTrainStations[token.from].to
	zone := batch4bTrainStations[destination].zone
	if batch4bTrainInside(zone, player.Location()) {
		s.batch4bTrainBoard(player, zone)
	}
	if token.from == "dorgesh" {
		s.emitEvent("diary:task", map[string]any{
			"player": player, "diary": "lumbridge",
			"task": "take-the-train-from-dorgesh-kaan-to-keldagrim",
		})
	}
}

func (s *batch4bState) batch4bTrainLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	delete(s.waiting, player)
	token := s.riding[player]
	if token == nil {
		return
	}
	if s.scenes[player] != nil {
		s.batch4bSceneEnd(player, true)
	} else {
		delete(s.riding, player)
		player.SetLocation(token.to)
	}
}

// DorgeshKaanTrainPlugin is world/DorgeshKaanTrain
// (members upstream).
var DorgeshKaanTrainPlugin = plugins.Plugin{
	Name:        "DorgeshKaanTrain",
	Description: "The Dorgesh-Kaan - Keldagrim train: after Another Slice of H.A.M., stepping into either station's train takes the player to the other city.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4b.attach(api)
		for _, station := range batch4bTrainStations {
			zone := station.zone
			api.OnZoneEnter(zone, func(event *plugins.ZoneEvent) {
				if event != nil && event.Player != nil {
					batch4b.batch4bTrainBoard(event.Player, zone)
				}
			})
			api.OnZoneExit(zone, func(event *plugins.ZoneEvent) {
				if event != nil && event.Player != nil {
					batch4b.batch4bTrainAlight(event.Player, zone)
				}
			})
		}
		api.OnPlayerLogout(batch4b.batch4bTrainLogout)
	},
}
