package quests

import (
	"math/rand"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Misthalin Mystery (MisthalinMystery.Quest.js, 1,700
// lines). Words come from npc-dialogues.json; this file
// supplies the Abigale/Hewey/Sid/Tayten/Lacey/Mandy/
// Killer variant selectors and prose-condition answers,
// the owner-only manor private area (island actors, the
// seven murder/showdown scenes with camera work,
// transcript pauses and resumes), the rowboat crossings,
// the barrel/bucket/manor-key entry, the coloured-key
// doors claimed through door:toggle with their captured
// open visuals, the three notes (group-70 reader), the
// painting slash, the four candle varbits, the fuse and
// wall explosion, the damaged-wall climb, the piano
// (group 554, DEAD) and gem-panel (group 555,
// Sapphire-Diamond-Zenyte-Emerald-Onyx-Ruby) puzzle
// interfaces, the mirror-push knife-reflection fight,
// the Abigale knife fight, the godsword table prop and
// its pickup protection, Mandy's post-quest spawn, and
// the login/logout lifecycle. Registered before Shield
// of Arrav, which stays last among the Varrock-sharing
// quests (upstream order for this quest is its own
// register call; nothing here shares Varrock NPCs).
//
// Named gaps: ObstacleRunner has no exported Go surface
// (the Black Knights' precedent), so door crossings,
// the knife/tinderbox take and the wall climb walk or
// glide one queued step instead of a runner run; the
// busy check reads the runner's "agility.obstacle"
// attribute. The ground-item registerLocation seam
// does not reach content, so the godsword prop and the
// killer's knife ride game.Hooks.DropGroundItem with
// local tracking (the Demon Slayer sewer-key
// precedent): the prop cannot be deregistered when
// Mandy takes it, so it stays visible but un-takeable
// (pickup, ground-items:take and telegrab all refuse
// it), and a relog re-places it. The session has no
// sendInterfaceRawModel, so gem models go out as the
// widget-set-model packet. Item-on-object events carry
// no definition, so the resolved multi-loc child is
// read through the object manager's Definition seam
// (upstream's ObjectDefinition.forPlayer).

const (
	misthalinVarp        = 1535
	misthalinStageVarbit = 3468

	misthalinStageStarted          = 5
	misthalinStageBriefed          = 10
	misthalinStageSidDead          = 20
	misthalinStageBucketFilled     = 25
	misthalinStageInsideManor      = 30
	misthalinStageTaytenDead       = 35
	misthalinStageNote1Read        = 40
	misthalinStagePaintingSlashed  = 45
	misthalinStageRubyRoomOpen     = 50
	misthalinStageCandlesLit       = 55
	misthalinStageFuseLit          = 60
	misthalinStageWallBlown        = 65
	misthalinStageLaceyDead        = 70
	misthalinStageNote2Read        = 75
	misthalinStagePianoSolved      = 80
	misthalinStageEmeraldRoomOpen  = 85
	misthalinStageMandyDead        = 90
	misthalinStageNote3Read        = 95
	misthalinStagePanelRevealed    = 100
	misthalinStageGemPanelSolved   = 105
	misthalinStageSapphireRoomOpen = 110
	misthalinStageBossBeaten       = 115
	misthalinStageHeweyDead        = 120
	misthalinStageAbigaleKilled    = 125
	misthalinStageMandyWaiting     = 130
	misthalinStageComplete         = 135
	// The two transient scene stages upstream parks the
	// player on mid-scene (login resets them).
	misthalinStageSidScene   = 15
	misthalinStageFightScene = 111

	misthalinCandlesAttr = "misthalin-mystery:candles"
	misthalinPage        = "Misthalin Mystery"
	misthalinStartHook   = "quest:misthalin-mystery:start"
	misthalinJingle      = 153

	abigaleNPCID     = 7623 // Abigale
	heweyNPCID       = 7624 // Hewey
	sidNPCID         = 7625 // Sid
	sid2NPCID        = 7626 // Sid (dead)
	taytenNPCID      = 7627 // Tayten
	laceyNPCID       = 7628 // Lacey
	mandyNPCID       = 7629 // Mandy
	mandy2NPCID      = 7630 // Mandy (the survivor outside the manor)
	mandy3NPCID      = 7631 // Mandy (godsword)
	killerNPCID      = 7632 // Killer
	abigale2NPCID    = 7633 // Abigale (unmasked)
	abigale3NPCID    = 7635 // Abigale (fight)
	killer2NPCID     = 7636 // Killer (Sid scene / Hewey)
	hewey2NPCID      = 7637 // Hewey (unmasked)
	shadyFigureNPCID = 7638 // Shady figure
	knifeReactionID  = 7639 // cache invisible mistmyst knife target
	mirrorNPCID      = 7436 // cache mistmyst_mirror, 7640 inert / 7641 Push
	mirrorInertID    = 7640
	mirrorPushID     = 7641

	manorKeyItemID         = 21052 // Manor key
	rubyKeyItemID          = 21053 // Ruby key
	emeraldKeyItemID       = 21054 // Emerald key
	sapphireKeyItemID      = 21055 // Sapphire key
	note1ItemID            = 21056 // Notes (library)
	note2ItemID            = 21057 // Notes (outside)
	note3ItemID            = 21058 // Notes (kitchen)
	killerKnifeItemID      = 21059 // Killer's knife
	godswordPropItemID     = 21060 // Bandos godsword (table prop)
	misthalinBucketID      = 1925  // Bucket
	misthalinBucketWaterID = 1929  // Bucket of water
	misthalinKnifeID       = 946   // Knife
	misthalinTinderboxID   = 590   // Tinderbox
	uncutRubyItemID        = 1619  // Uncut ruby
	uncutEmeraldItemID     = 1621  // Uncut emerald
	uncutSapphireItemID    = 1623  // Uncut sapphire

	rainwaterBarrelID    = 30124 // A barrel of rainwater
	emptiedBarrelID      = 30123 // Barrel (emptied)
	fuseBarrelID         = 30127 // Barrel (fuse)
	largeDoor94ID        = 30110 // Large door (manor front)
	largeDoor95ID        = 30111 // Large door (manor front)
	rowboat9ID           = 30108 // Rowboat (Lumbridge shore)
	rowboat10ID          = 30109 // Rowboat (island)
	door554ID            = 30112 // Door (Tayten)
	door555ID            = 30113 // Door (jade, locked)
	door556ID            = 30114 // Door (opal, locked)
	door557ID            = 30115 // Door (dragonstone, locked)
	door558ID            = 30116 // Door (ruby)
	door559ID            = 30117 // Door (emerald)
	door560ID            = 30118 // Door (diamond)
	door561ID            = 30119 // Door (sapphire)
	noteLoc3ID           = 30120 // Note (library)
	noteLoc4ID           = 30121 // Note (outside)
	noteLoc5ID           = 30122 // Note (kitchen)
	painting22ID         = 30125 // Painting (unslashed)
	painting23ID         = 30126 // Painting (slashed)
	unlitCandleID        = 30129 // Unlit candle
	litCandleID          = 30130 // Candle (lit)
	damagedWall4ID       = 30131 // Damaged wall
	damagedWall5ID       = 30132 // Damaged wall
	damagedWall6ID       = 30133 // Damaged wall
	piano9ID             = 30134 // Piano
	piano10ID            = 30135 // Piano
	fireplace24ID        = 30136 // Fireplace (unlit)
	fireplace25ID        = 30137 // Fireplace (revealed)
	staircase164ID       = 30139 // Staircase
	closedWardrobeID     = 30141 // Wardrobe (closed, mirror room)
	openWardrobeID       = 30142 // Wardrobe (open, mirror room)
	mirrorSceneryID      = 30143 // Mirror scenery
	emptyMirrorSceneryID = 30144
	table258ID           = 30145 // Table (knife)
	shelves92ID          = 30146 // Shelves (tinderbox)
	bucketColID          = 30147 // <col=ff9040>Bucket</col>
	deadTree26ID         = 30150 // Dead tree
	painting24ID         = 30151 // Painting (wrong)
	painting25ID         = 30152 // Painting (wrong)
	portrait11ID         = 30153 // Portrait (wrong)
	painting26ID         = 30154 // Painting (wrong)
	painting27ID         = 30155 // Painting (wrong)
	wardrobeLocID        = 388   // Wardrobe
	wardrobe2LocID       = 389   // Wardrobe
	wardrobe4LocID       = 5622  // Wardrobe (closed)
	wardrobe5LocID       = 5623  // Wardrobe (open)
	invisibleDoorWallID  = 38848

	pianoGroup = 554
	gemGroup   = 555
	notesGroup = 70

	knifeProjectileID          = 214
	wardrobeShadowID           = 483
	emptyGemModelID            = 32348
	doorOpenSoundID            = 56
	misthalinAtmosphericVarbit = 16110 // option_camera_effect_atmospherics_disabled
)

var (
	abigaleIDs = map[int]bool{abigaleNPCID: true, abigale2NPCID: true, abigale3NPCID: true}
	heweyIDs   = map[int]bool{heweyNPCID: true, hewey2NPCID: true}
	killerIDs  = map[int]bool{killerNPCID: true, killer2NPCID: true, shadyFigureNPCID: true}
	mandyIDs   = map[int]bool{mandyNPCID: true, mandy2NPCID: true, mandy3NPCID: true}
	sidIDs     = map[int]bool{sidNPCID: true, sid2NPCID: true}

	colouredKeyIDs = map[int]bool{
		rubyKeyItemID: true, emeraldKeyItemID: true, sapphireKeyItemID: true,
	}
	waterBarrelIDs   = map[int]bool{rainwaterBarrelID: true, emptiedBarrelID: true}
	frontDoorIDs     = map[int]bool{largeDoor94ID: true, largeDoor95ID: true}
	boatIDs          = map[int]bool{rowboat9ID: true, rowboat10ID: true}
	lockedDoorIDs    = map[int]bool{door555ID: true, door556ID: true, door557ID: true}
	paintingIDs      = map[int]bool{painting22ID: true, painting23ID: true}
	wrongPaintingIDs = map[int]bool{
		painting24ID: true, painting25ID: true, painting26ID: true,
		painting27ID: true, portrait11ID: true,
	}
	candleIDs      = map[int]bool{unlitCandleID: true, litCandleID: true}
	fireplaceIDs   = map[int]bool{fireplace24ID: true, fireplace25ID: true}
	pianoIDs       = map[int]bool{piano9ID: true, piano10ID: true}
	damagedWallIDs = map[int]bool{damagedWall4ID: true, damagedWall5ID: true, damagedWall6ID: true}
	doorKeyByLoc   = map[int]int{
		door558ID: rubyKeyItemID,
		door559ID: emeraldKeyItemID,
		door561ID: sapphireKeyItemID,
	}
	// The four candles share varp 1535 bits 8-11
	// (varbits 4039-4042); the placement id is the only
	// thing that tells them apart.
	candleVarbitByPlacement = map[int]int{
		29652: 4039, 29653: 4040, 29654: 4041, 29655: 4042,
	}

	noteLines = map[int][]string{
		note1ItemID: {
			"Isn't murder just a work of art?",
			"Beautiful, yet haunting, like the blade of a knife.",
			"As we wander through the valley of death.",
		},
		note2ItemID: {
			"It's like music to my ears!",
			"The glorious sounds, spelling out your fate!",
		},
		note3ItemID: {
			"Hear at first these words.",
			"Each murder you witness helplessly from start to end.",
			"As you fail to solve the final letters of this quiz.",
			"Razor sharp like a gemstone is the blade of my knife.",
			"The last sound you hear will be your scream's echo.",
			"Heed that I will have the final word in this thriller.",
		},
	}
	noteReadStages = map[int][2]int{
		note1ItemID: {misthalinStageTaytenDead, misthalinStageNote1Read},
		note2ItemID: {misthalinStageLaceyDead, misthalinStageNote2Read},
		note3ItemID: {misthalinStageMandyDead, misthalinStageNote3Read},
	}

	pianoOrder = []string{"D", "E", "A", "D"}
	gemOrder   = []string{"Sapphire", "Diamond", "Zenyte", "Emerald", "Onyx", "Ruby"}
	gemButtons = map[int]string{
		19: "Sapphire", 3: "Diamond", 11: "Zenyte",
		23: "Emerald", 7: "Onyx", 15: "Ruby",
	}
	gemModels = map[string]int{
		"Sapphire": 32345, "Diamond": 32333, "Zenyte": 32349,
		"Emerald": 32334, "Onyx": 32342, "Ruby": 2586,
	}

	godswordPropTile = game.Location{X: 1626, Y: 4843, Z: 0}
	// Island actors: key, spawn id, tile. The key is the
	// actor-map slot upstream keys by NPC identifier.
	islandActors = []struct{ key, id, x, y int }{
		{sidNPCID, 7430, 1615, 4832},
		{taytenNPCID, 7431, 1639, 4838},
		{laceyNPCID, 7432, 1629, 4850},
		{mandyNPCID, 7433, 1626, 4840},
		{shadyFigureNPCID, 7435, 1644, 4819},
		{mirrorNPCID, mirrorNPCID, 1622, 4828},
	}
	wardrobes = [][3]int{
		{1622, 4834, 1}, {1627, 4831, 2}, {1624, 4825, 3}, {1619, 4828, 0},
	}
	// Captured open-door visuals: closed id/tile/face,
	// open leaf id/tile/face.
	doorVisuals = []struct {
		closedID, x, y, face, openID, openX, openY, openFace int
	}{
		{30110, 1636, 4824, 1, 11446, 1636, 4825, 0},
		{30111, 1637, 4824, 1, 11447, 1637, 4825, 2},
		{30116, 1640, 4828, 2, 34650, 1641, 4828, 3},
		{30117, 1633, 4837, 0, 34651, 1632, 4837, 1},
	}
	misthalinReadPattern = regexp.MustCompile(`(?i)read`)
)

// mmSender is the session surface the quest sends
// through (PacketSender).
type mmSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendString(text string, uid int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSound(soundID, volume, delay int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraUnlock(unlock bool)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendGraphic(id, height, delay, x, y, level int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
	SendPacket(packet []byte)
}

func mmSenderOf(p *game.Player) mmSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(mmSender)
	return sender
}

// manorArea is one owner's Manor private area over the
// island, with its scene/fight state.
type manorArea struct {
	owner           *game.Player
	area            *game.PrivateArea
	actors          map[int]*game.NPC
	scene           string
	fighting        bool
	reflections     int
	pushing         *game.ForceMovement
	exploding       bool
	knifeDropped    bool
	godswordProp    bool
	warning         [3]int
	mirrorDirection [2]int
	cameraKey       *struct{}
	resetKey        *struct{}
	openDoors       map[int]func()
}

// misthalinMystery is the quest content state; the maps
// are the TS WeakMaps/WeakSets.
type misthalinMystery struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	islands       map[*game.Player]*manorArea
	mandyByPlayer map[*game.Player]*game.NPC
	litCandles    map[*game.Player]map[int]bool
	pianoProgress map[*game.Player][]string
	gemProgress   map[*game.Player][]string
	puzzleOpen    map[*game.Player]int
	doorKey       map[*game.Player]doorKeyUse
	rowing        map[*game.Player]bool
}

type doorKeyUse struct {
	item, stage int
}

func mmHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func mmFreeSlots(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetFreeSlots()
}

func (m *misthalinMystery) later(key any, ticks int, fn func()) {
	tasks := m.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

func (m *misthalinMystery) cancelTasks(key any) {
	if tasks := m.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(key)
	}
}

// controls takes or returns movement, targeting and
// the cutscene/minimap varbits; releasing also unlocks
// and resets the camera unless reset is false.
func mmControls(player *game.Player, active, reset bool) {
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
	if sender := mmSenderOf(player); sender != nil {
		cutscene, minimap := 0, 0
		if active {
			cutscene, minimap = 1, 2
		}
		sender.SendVarbit(12393, cutscene)
		sender.SendVarbit(6719, minimap)
		if !active && reset {
			sender.SendCameraUnlock(false)
			sender.SendCameraReset()
		}
	}
}

func mmCamera(player *game.Player, move bool, x, y, height, rate, rate2 int) {
	sender := mmSenderOf(player)
	if sender == nil {
		return
	}
	motion := protocol.CameraMotionRates(rate, rate2, false)
	if move {
		sender.SendCameraMoveTo(x, y, height, motion)
	} else {
		sender.SendCameraLookAt(x, y, height, motion)
	}
}

// mmCameraShake is CameraShake.send(sender,
// "atmospheric", ...): the atmospheric master varbit
// gates it inline; a stopping shake always sends.
func mmCameraShake(player *game.Player, slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	sender := mmSenderOf(player)
	if sender == nil {
		return
	}
	stopping := randomAmplitude == 0 && sineAmplitude == 0
	if stopping || sender.GetVarbit(misthalinAtmosphericVarbit) != 1 {
		sender.SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency)
	}
}

func mmSound(player *game.Player, soundID int) {
	if sender := mmSenderOf(player); sender != nil {
		sender.SendSound(soundID, 1, 0)
	}
}

func mmBlankChatbox(player *game.Player) {
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewActionDialogue(0, game.DialogueActionFunc(func() {
				game.SendStatementDialogue(player, "", false)
			}))))
	}
}

// mmFade is the cutscene fade: interface 174 driven by
// clientscript 948.
func mmFade(player *game.Player, out bool) {
	sender := mmSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

// ---- the manor private area ----

func (m *misthalinMystery) island(player *game.Player) *manorArea {
	return m.islands[player]
}

// newManor builds the Manor area, wiring its
// canTeleport/canAttack/process/postLeave hooks. The
// PrivateArea's own postLeave (member removal +
// destroy-when-empty) runs last, as upstream's super.
func (m *misthalinMystery) newManor(player *game.Player) *manorArea {
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(1600, 1663, 4792, 4863, 0),
	})
	manor := &manorArea{
		owner: player, area: area,
		actors: make(map[int]*game.NPC),
	}
	no := false
	area.CanTeleportHook = func(p *game.Player, limit int, destination any) *bool {
		if manor.scene == "" && !manor.fighting {
			return nil
		}
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor == nil || actor.AsPlayer() != manor.owner || manor.scene != "" {
			return
		}
		m.processManor(manor)
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == manor.owner {
			m.finishMirrorPush(manor)
			m.cancelTasks(manor)
			if manor.cameraKey != nil {
				m.cancelTasks(manor.cameraKey)
			}
			if manor.resetKey != nil {
				m.cancelTasks(manor.resetKey)
			}
			delete(m.islands, manor.owner)
			if mandy := m.mandyByPlayer[manor.owner]; mandy != nil {
				m.api.RemoveNpc(mandy)
			}
			delete(m.mandyByPlayer, manor.owner)
			if !m.rowing[manor.owner] {
				mmControls(manor.owner, false, true)
				if sender := mmSenderOf(manor.owner); sender != nil {
					sender.SendInterfaceRemoval()
				}
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return manor
}

// processManor is Manor.process: the scene triggers
// and the fuse explosion, by stage and tile.
func (m *misthalinMystery) processManor(manor *manorArea) {
	player := manor.owner
	at := player.Location()
	stage := m.quest.GetStage(player)
	if (stage == misthalinStageBriefed || stage == misthalinStageSidScene) &&
		at.X <= 1618 && at.Y >= 4827 {
		m.quest.SetStage(player, misthalinStageSidScene)
		m.murderScene(player, "sid")
	}
	if stage == misthalinStageSapphireRoomOpen &&
		at.X <= 1627 && at.X >= 1620 && at.Y >= 4826 && at.Y <= 4833 {
		m.murderScene(player, "intro")
	}
	if stage == misthalinStageWallBlown && at.Y >= 4847 && at.X <= 1636 {
		m.murderScene(player, "lacey")
	}
	if stage == misthalinStageFuseLit && at.X <= 1640 && !manor.exploding {
		m.explodeWall(manor)
	}
}

func (m *misthalinMystery) explodeWall(manor *manorArea) {
	manor.exploding = true
	player := manor.owner
	m.later(manor, 1, func() { mmFade(player, true) })
	m.later(manor, 2, func() {
		mmControls(player, true, true)
		mmCameraShake(player, 4, 4, 0, 1)
	})
	m.later(manor, 4, func() {
		m.quest.SetStage(player, misthalinStageWallBlown)
		mmSound(player, 1487)
		mmFade(player, false)
	})
	m.later(manor, 5, func() {
		mmControls(player, false, true)
		mmCameraShake(player, 4, 0, 0, 0)
		if sender := mmSenderOf(player); sender != nil {
			sender.CloseSubInterface(sceneFadeUID)
		}
	})
}

// spawnActor replaces the actor in a slot with a fresh
// owner-only spawn inside the manor.
func (m *misthalinMystery) spawnActor(manor *manorArea, key, id, x, y int) *game.NPC {
	if old := manor.actors[key]; old != nil {
		m.api.RemoveNpc(old)
	}
	npc := m.api.SpawnNpc(id, game.Location{X: x, Y: y, Z: 0}, manor.owner)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		manor.area.Enter(npc)
		manor.actors[key] = npc
	}
	return npc
}

// enterIsland puts the player in their manor area
// (creating it with its actors on first entry).
func (m *misthalinMystery) enterIsland(player *game.Player) *manorArea {
	if manor := m.island(player); manor != nil {
		return manor
	}
	manor := m.newManor(player)
	m.islands[player] = manor
	manor.area.Enter(player)
	for _, actor := range islandActors {
		m.spawnActor(manor, actor.key, actor.id, actor.x, actor.y)
	}
	if stage := m.quest.GetStage(player); stage >= misthalinStageHeweyDead &&
		stage < misthalinStageMandyWaiting {
		m.spawnActor(manor, abigale3NPCID, abigale3NPCID, 1623, 4831)
		m.spawnActor(manor, hewey2NPCID, hewey2NPCID, 1624, 4831)
		m.dropKillerKnife(player)
	}
	m.godswordProp(manor, true)
	m.ensureMandy(player)
	return manor
}

// godswordProp places or withdraws the table prop. The
// registerLocation handle does not reach content (see
// the file header), so placing rides DropGroundItem
// once and withdrawing only clears the local flag.
func (m *misthalinMystery) godswordProp(manor *manorArea, visible bool) {
	if !visible {
		manor.godswordProp = false
		return
	}
	if manor.godswordProp {
		return
	}
	manor.godswordProp = true
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(godswordPropItemID, 1),
			godswordPropTile, manor.owner)
	}
}

// protectGodswordProp covers Take, telegrab casts and
// every generic ground-item transfer of the prop.
func (m *misthalinMystery) isGodswordProp(player *game.Player, itemID int, at game.Location) bool {
	manor := m.island(player)
	return manor != nil && manor.godswordProp &&
		itemID == godswordPropItemID && at == godswordPropTile
}

func (m *misthalinMystery) protectGodswordPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if m.isGodswordProp(event.Player, event.GroundItem.ItemID, event.GroundItem.Position) {
		event.Handled = true
	}
}

func (m *misthalinMystery) protectGodswordTake(payload any) {
	event, ok := payload.(*listeners.GroundItemsTakeEvent)
	if !ok || event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if m.isGodswordProp(event.Player, event.GroundItem.ItemID, event.GroundItem.Position) {
		event.Allow = false
	}
}

func (m *misthalinMystery) protectGodswordTelegrab(payload any) {
	event, ok := payload.(*listeners.TelekineticGrabCheckEvent)
	if !ok || event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if m.isGodswordProp(event.Player, event.GroundItem.ItemID, event.GroundItem.Position) {
		event.Allow = false
	}
}

// ---- murder scenes ----

type murderSceneDef struct {
	variant string
	npcID   int
	tile    [2]int
	camera  [3]int
	look    [3]int
	delay   int
}

var murderScenes = map[string]murderSceneDef{
	"sid":    {"arriving-to-the-manor-sid-s-demise", sidNPCID, [2]int{1615, 4828}, [3]int{1614, 4826, 300}, [3]int{1616, 4831, 275}, 1},
	"tayten": {"arriving-to-the-manor-tayten-s-demise", taytenNPCID, [2]int{1635, 4838}, [3]int{1634, 4841, 1250}, [3]int{1637, 4838, 250}, 12},
	"lacey":  {"the-second-riddle-run-in-with-lacey", laceyNPCID, [2]int{1631, 4849}, [3]int{1625, 4847, 375}, [3]int{1632, 4850, 375}, 0},
	"mandy":  {"the-third-riddle-mandy-in-the-kitchen", mandyNPCID, [2]int{1630, 4840}, [3]int{1634, 4848, 1400}, [3]int{1627, 4840, 250}, 4},
	"intro":  {"showdown-confronting-the-killer", killerNPCID, [2]int{1625, 4827}, [3]int{1619, 4824, 1250}, [3]int{1623, 4830, 300}, 6},
	"reveal": {"showdown-defeating-the-killer", killerNPCID, [2]int{1622, 4830}, [3]int{1619, 4824, 1250}, [3]int{1623, 4830, 300}, 6},
	"rescue": {"showdown-leaving-the-manor", mandyNPCID, [2]int{1625, 4827}, [3]int{1620, 4826, 1300}, [3]int{1626, 4833, 150}, 7},
}

// playScene starts (or resumes after the anchor step)
// the scene's transcript, unavailable steps filtered.
func (m *misthalinMystery) playScene(player *game.Player, manor *manorArea, anchor string) {
	scene := murderScenes[manor.scene]
	m.rt.startTranscriptSelect(player, scene.npcID, misthalinPage, scene.variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			visible := make([]definition.DialogueStep, 0, len(steps))
			for _, step := range steps {
				if step.Type != "unavailable" {
					visible = append(visible, step)
				}
			}
			if anchor == "" {
				return visible
			}
			for i, step := range visible {
				if step.ID == anchor || step.Text == anchor || step.PlayerText == anchor {
					return visible[i+1:]
				}
			}
			return visible[len(visible):]
		})
}

// pauseScene freezes the chatbox and resumes the scene
// transcript after ticks, past the anchor step.
func (m *misthalinMystery) pauseScene(player *game.Player, manor *manorArea, anchor string, ticks int) {
	name := manor.scene
	mmBlankChatbox(player)
	m.later(manor.cameraKey, ticks, func() {
		if manor.scene == name {
			m.playScene(player, manor, anchor)
		}
	})
}

// protectScene claims world input / interface close
// while a scene plays or the player is rowing: world
// input otherwise clears the dialogue before blocked
// movement rejects it.
func (m *misthalinMystery) protectSceneWorldInput(payload any) {
	event, ok := payload.(*plugins.WorldInputEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if manor := m.island(event.Player); (manor != nil && manor.scene != "") ||
		m.rowing[event.Player] {
		event.Handled = true
	}
}

func (m *misthalinMystery) protectSceneInterfaceClose(payload any) {
	event, ok := payload.(*plugins.InterfaceCloseEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if manor := m.island(event.Player); (manor != nil && manor.scene != "") ||
		m.rowing[event.Player] {
		event.Handled = true
	}
}

func mmMoveNPC(npc *game.NPC, x, y int) {
	if npc == nil {
		return
	}
	npc.SetLocation(game.Location{X: x, Y: y, Z: 0})
	npc.NeedsPlacement = true
}

func mmFaceNPC(npc *game.NPC, x, y int) {
	if npc == nil {
		return
	}
	face := game.Location{X: x, Y: y, Z: 0}
	npc.SetPositionToFace(&face)
}

func (m *misthalinMystery) placeLoc(id, x, y, typ, face int, manor *manorArea) {
	if manager := m.api.GetObjectManager(); manager != nil {
		var area *game.PrivateArea
		if manor != nil {
			area = manor.area
		}
		manager.Register(game.NewGameObject(id,
			game.Location{X: x, Y: y, Z: 0}, typ, face, area), true)
	}
}

func (m *misthalinMystery) wardrobeLoc(manor *manorArea, where [3]int, open bool) {
	id := closedWardrobeID
	if open {
		id = openWardrobeID
	}
	m.placeLoc(id, where[0], where[1], 10, where[2], manor)
}

func (m *misthalinMystery) mirrorScenery(manor *manorArea, at game.Location, visible bool) {
	id := emptyMirrorSceneryID
	if visible {
		id = mirrorSceneryID
	}
	m.placeLoc(id, at.X, at.Y, 10, 0, manor)
}

// murderScene starts one of the seven scenes.
func (m *misthalinMystery) murderScene(player *game.Player, name string) {
	manor := m.enterIsland(player)
	if manor.scene != "" {
		return
	}
	if manor.resetKey != nil {
		m.cancelTasks(manor.resetKey)
	}
	manor.scene = name
	manor.cameraKey = &struct{}{}
	mmControls(player, true, true)
	scene := murderScenes[name]
	for axis := 0; axis < 5; axis++ {
		mmCameraShake(player, axis, 0, 0, 0)
	}
	game.MovePlayerTo(player, game.Location{X: scene.tile[0], Y: scene.tile[1], Z: 0})
	mmCamera(player, true, scene.camera[0], scene.camera[1], scene.camera[2], 232, 232)
	mmCamera(player, false, scene.look[0], scene.look[1], scene.look[2], 232, 232)
	switch name {
	case "sid":
		m.spawnActor(manor, killerNPCID, killer2NPCID, 1619, 4835)
	case "tayten":
		mmFaceNPC(manor.actors[taytenNPCID], 1640, 4838)
		m.later(manor.cameraKey, 4, func() {
			killer := m.spawnActor(manor, killerNPCID, killer2NPCID, 1637, 4836)
			mmFaceNPC(killer, 1637, 4837)
			m.placeLoc(wardrobe5LocID, 1637, 4835, 10, 3, manor)
		})
		m.later(manor.cameraKey, 7, func() {
			if killer := manor.actors[killerNPCID]; killer != nil {
				if queue := killer.MovementQueue(); queue != nil {
					queue.AddSteps(game.Location{X: 1638, Y: 4838, Z: 0})
				}
			}
		})
		m.later(manor.cameraKey, 8, func() {
			m.placeLoc(wardrobe4LocID, 1637, 4835, 10, 3, manor)
		})
		m.later(manor.cameraKey, 10, func() {
			killer := manor.actors[killerNPCID]
			mmFaceNPC(killer, 1639, 4838)
			if killer != nil {
				killer.PerformAnimation(7328, 0)
			}
		})
	case "lacey":
		m.spawnActor(manor, killerNPCID, killerNPCID, 1630, 4850)
	case "mandy":
		m.spawnActor(manor, killerNPCID, killerNPCID, 1625, 4840)
	case "intro":
		m.spawnActor(manor, killerNPCID, killerNPCID, 1623, 4831)
	case "reveal":
		if mirror := manor.actors[mirrorNPCID]; mirror != nil {
			m.mirrorScenery(manor, mirror.Location(), false)
			mmMoveNPC(mirror, 1622, 4828)
			mirror.SetNpcTransformationID(mirrorInertID)
			m.mirrorScenery(manor, mirror.Location(), true)
		}
		reaction := manor.actors[knifeReactionID]
		m.later(manor, 2, func() {
			if reaction != nil {
				m.api.RemoveNpc(reaction)
			}
			delete(manor.actors, knifeReactionID)
		})
		m.spawnActor(manor, killerNPCID, killerNPCID, 1623, 4831)
	}
	if scene.delay > 0 {
		mmBlankChatbox(player)
		m.later(manor.cameraKey, scene.delay, func() {
			m.playScene(player, manor, "")
		})
	} else {
		m.playScene(player, manor, "")
	}
}

// endMurder closes the running scene, optionally
// advancing the stage, and schedules the victim's
// removal + camera reset.
func (m *misthalinMystery) endMurder(player *game.Player, stage int) {
	manor := m.island(player)
	if manor == nil {
		return
	}
	victimKey := map[string]int{"sid": sidNPCID, "tayten": taytenNPCID}[manor.scene]
	resetDelay := map[string]int{
		"sid": 3, "tayten": 2, "lacey": 2, "mandy": 2,
		"intro": 11, "reveal": 2, "rescue": 2,
	}[manor.scene]
	switch manor.scene {
	case "sid", "tayten", "lacey", "mandy":
		if killer := manor.actors[killerNPCID]; killer != nil {
			m.api.RemoveNpc(killer)
		}
		delete(manor.actors, killerNPCID)
	}
	if manor.cameraKey != nil {
		m.cancelTasks(manor.cameraKey)
	}
	manor.scene = ""
	if stage >= 0 && m.quest.GetStage(player) < stage {
		m.quest.SetStage(player, stage)
	}
	mmControls(player, false, false)
	if resetDelay > 0 {
		manor.resetKey = &struct{}{}
		m.later(manor.resetKey, resetDelay, func() {
			if victimKey != 0 {
				if victim := manor.actors[victimKey]; victim != nil {
					m.api.RemoveNpc(victim)
				}
				delete(manor.actors, victimKey)
			}
			if sender := mmSenderOf(player); sender != nil {
				sender.SendCameraUnlock(false)
				sender.SendCameraReset()
			}
		})
	}
	if stage == misthalinStageMandyWaiting {
		m.godswordProp(manor, true)
		if actor := manor.actors[mandyNPCID]; actor != nil {
			m.api.RemoveNpc(actor)
		}
		delete(manor.actors, mandyNPCID)
		m.ensureMandy(player)
	}
}

// ---- the mirror fight ----

func (m *misthalinMystery) startMirrorFight(player *game.Player) {
	manor := m.island(player)
	if manor == nil {
		return
	}
	m.endMurder(player, misthalinStageFightScene)
	manor.fighting = true
	manor.reflections = 0
	if killer := manor.actors[killerNPCID]; killer != nil {
		m.api.RemoveNpc(killer)
		delete(manor.actors, killerNPCID)
	}
	mirror := manor.actors[mirrorNPCID]
	if mirror != nil {
		mirror.SetNpcTransformationID(mirrorPushID)
	}
	manor.mirrorDirection = [2]int{0, -1}
	m.spawnActor(manor, knifeReactionID, knifeReactionID, 1623, 4829)
	m.mirrorScenery(manor, game.Location{X: 1622, Y: 4823, Z: 0}, false)
	if mirror != nil {
		m.mirrorScenery(manor, mirror.Location(), true)
	}
	// The first warning follows the intro's 11-tick
	// camera reset by 10 ticks.
	m.later(manor, 21, func() { m.shadow(manor) })
}

func (m *misthalinMystery) shadow(manor *manorArea) {
	if !manor.fighting || manor.area.Destroyed() {
		return
	}
	manor.warning = wardrobes[rand.Intn(len(wardrobes))]
	if sender := mmSenderOf(manor.owner); sender != nil {
		sender.SendGraphic(wardrobeShadowID, 1, 0, manor.warning[0], manor.warning[1], 0)
	}
	m.later(manor, 14, func() { m.throwKnife(manor) })
}

func (m *misthalinMystery) throwKnife(manor *manorArea) {
	if !manor.fighting {
		return
	}
	player := manor.owner
	where := manor.warning
	mirror := manor.actors[mirrorNPCID]
	if mirror == nil {
		return
	}
	at := mirror.Location()
	m.wardrobeLoc(manor, where, true)
	source := game.Location{X: where[0], Y: where[1], Z: 0}
	opposite := game.Location{X: where[0], Y: where[1], Z: 0}
	if where[0] == 1627 {
		opposite.X = 1619
	} else if where[0] == 1619 {
		opposite.X = 1627
	}
	if where[1] == 4834 {
		opposite.Y = 4825
	} else if where[1] == 4825 {
		opposite.Y = 4834
	}
	aligned := where[0] == at.X || where[1] == at.Y
	dx, dy := sign(where[0]-at.X), sign(where[1]-at.Y)
	reflects := aligned && manor.mirrorDirection[0] == dx && manor.mirrorDirection[1] == dy
	target := opposite
	if aligned {
		target = at
	}
	distance := max(abs(source.X-target.X), abs(source.Y-target.Y))
	if sender := mmSenderOf(player); sender != nil {
		speed := 41 + distance*5
		lockon := -1
		if aligned {
			speed += 5
			lockon = mirror.GetIndex()
		}
		// Rsprox V2 heights are world units; the legacy
		// sender multiplies its height arguments by four.
		sender.SendProjectile(source, target, 0, speed, knifeProjectileID,
			163.0/4, 146.0/4, lockon, 41, 15, 11, -1)
		if aligned {
			secondTarget := game.Location{X: 1619, Y: 4832, Z: 0}
			secondSpeed := 82 + 90
			if reflects {
				secondTarget = source
				secondSpeed = 82 + distance*10 + 10
			}
			sender.SendProjectile(at, secondTarget, 0, secondSpeed, knifeProjectileID,
				163.0/4, 146.0/4, -1, 82, 15, 11, -1)
		}
	}
	mmSound(player, 2707)
	reaction := manor.actors[knifeReactionID]
	if reflects {
		m.later(manor, 1, func() { mmMoveNPC(reaction, source.X, source.Y) })
	}
	m.later(manor, 4, func() {
		m.wardrobeLoc(manor, where, false)
		if reflects {
			manor.reflections++
			if reaction != nil {
				if manor.reflections == 2 {
					reaction.ForceChat("Aaaargh!")
				} else {
					reaction.ForceChat("Ow!")
				}
			}
			mmSound(player, 510)
			// The invisible cache target has 40 HP; three
			// 10-damage returns leave it alive.
			m.later(manor, 1, func() {
				if reaction != nil {
					if combat := reaction.GetCombat(); combat != nil && combat.HitQueue() != nil {
						combat.HitQueue().AddPendingDamage([]*game.HitDamage{
							game.NewHitDamage(10, game.HitMaskRed).SetSplatTypes(17, 17),
						})
					}
				}
			})
		}
		if manor.reflections >= 3 {
			manor.fighting = false
			m.quest.SetStage(player, misthalinStageBossBeaten)
			m.murderScene(player, "reveal")
		} else {
			m.later(manor, 1, func() { m.shadow(manor) })
		}
	})
}

// pushMirror is the mirror's Push option during the
// fight. Returning true consumes the click.
func (m *misthalinMystery) pushMirror(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	manor := m.island(event.Player)
	if manor == nil || !manor.fighting || event.NPC != manor.actors[mirrorNPCID] {
		return false
	}
	if manor.pushing != nil {
		return true
	}
	player, mirror := event.Player, event.NPC
	at, p := mirror.Location(), player.Location()
	dx, dy := sign(at.X-p.X), sign(at.Y-p.Y)
	if abs(at.X-p.X) > abs(at.Y-p.Y) {
		dy = 0
	} else {
		dx = 0
	}
	if dx == 0 && dy == 0 {
		return true
	}
	to := game.Location{X: at.X + dx, Y: at.Y + dy, Z: 0}
	// Keep the mirror within the captured push limits
	// inside the wardrobe room.
	if to.X < 1622 || to.X > 1624 || to.Y < 4828 || to.Y > 4831 {
		player.SendMessage("The mirror can't go any further in that direction.")
		return true
	}
	// Rsprox capture: placement and exactmove share a tick.
	direction := 3
	switch {
	case dy > 0:
		direction = 0
	case dx > 0:
		direction = 1
	case dy < 0:
		direction = 2
	}
	movement := &game.ForceMovement{
		Start: p, Delta: game.Location{X: at.X - p.X, Y: at.Y - p.Y, Z: 0},
		Speed: 0, ReverseSpeed: 29, Direction: direction, Animation: 3065,
	}
	manor.pushing = movement
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	player.SetForceMovement(movement)
	player.PerformAnimation(3065, 0)
	m.mirrorScenery(manor, at, false)
	mmMoveNPC(mirror, to.X, to.Y)
	m.mirrorScenery(manor, to, true)
	manor.mirrorDirection = [2]int{dx, dy}
	mirror.SetFace(game.DirectionFromDeltas(dx, dy))
	mmFaceNPC(mirror, to.X+dx, to.Y+dy)
	mmSound(player, 1395)
	game.MovePlayerTo(player, at)
	m.later(manor, 1, func() { m.finishMirrorPush(manor) })
	return true
}

func (m *misthalinMystery) finishMirrorPush(manor *manorArea) {
	if manor.pushing == nil {
		return
	}
	if manor.owner.ForceMovement() == manor.pushing {
		manor.owner.SetForceMovement(nil)
		manor.owner.PerformAnimation(-1, 0)
	}
	manor.pushing = nil
}

func (m *misthalinMystery) dropKillerKnife(player *game.Player) {
	manor := m.island(player)
	if manor == nil || manor.knifeDropped || mmHeld(player, killerKnifeItemID) {
		return
	}
	if player.Equipment() != nil &&
		player.Equipment().Get(game.WeaponSlot).ID() == killerKnifeItemID {
		return
	}
	manor.knifeDropped = true
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(killerKnifeItemID, 1),
			game.Location{X: 1624, Y: 4830, Z: 0}, player)
	}
}

// finishedShowdown consumes Talk-to once Hewey is
// dead: returning null from selectVariant would
// otherwise fall through to the page default and offer
// the quest start to a dead Hewey.
func (m *misthalinMystery) finishedShowdown(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return m.quest.GetStage(event.Player) >= misthalinStageHeweyDead
}

func (m *misthalinMystery) fightAbigale(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if m.quest.GetStage(player) != misthalinStageHeweyDead {
		return false
	}
	weapon := -1
	if player.Equipment() != nil {
		weapon = player.Equipment().Get(game.WeaponSlot).ID()
	}
	variant := "showdown-fighting-abigale-attempt-to-fight-abigale-while-wielding-other-weapons"
	if weapon == killerKnifeItemID {
		variant = "showdown-fighting-abigale-fight-abigale-while-wielding-the-killer-s-knife"
	} else if weapon < 0 {
		variant = "showdown-fighting-abigale-attempt-to-fight-abigale-without-wielding-a-weapon"
	}
	m.rt.startTranscript(player, killerNPCID, misthalinPage, variant, nil)
	return true
}

// ---- scene dialogue choreography ----

// handleDialogueLine is sceneLine: stage beats and
// speaker/camera work on the transcript lines.
func (m *misthalinMystery) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, text := event.Player, event.Text
	if (abigaleIDs[event.NPCID] || heweyIDs[event.NPCID]) &&
		text == "Okay, I'll see what I can do." {
		event.Before = func() {
			if m.quest.GetStage(player) == misthalinStageStarted {
				m.quest.SetStage(player, misthalinStageBriefed)
			}
		}
	}
	if strings.Contains(text, "You need [3 more spaces/2 more spaces/another space]") {
		missing := 3 - mmFreeSlots(player)
		replacement := "another space"
		if missing != 1 {
			replacement = strconv.Itoa(missing) + " more spaces"
		}
		event.Text = strings.Replace(text,
			"[3 more spaces/2 more spaces/another space]", replacement, 1)
	}
	manor := m.island(player)
	if manor == nil {
		return
	}
	if manor.scene == "rescue" {
		if event.Step.Speaker == "Mandy" {
			speaker := mandy3NPCID
			event.SpeakerID = &speaker
		}
		if event.Step.Speaker == "Abigale" {
			speaker := abigale2NPCID
			event.SpeakerID = &speaker
		}
		if text == "You'll never escape me!" {
			event.Before = func() {
				abigale := manor.actors[abigale3NPCID]
				if abigale != nil {
					abigale.SetNpcTransformationID(abigale2NPCID)
					at := player.Location()
					mmFaceNPC(abigale, at.X, at.Y)
					abigale.PerformAnimation(7330, 0)
				}
			}
		}
		if text == "Now it is time for you to join him!" {
			event.Before = func() {
				if mandy := manor.actors[mandyNPCID]; mandy != nil {
					m.api.RemoveNpc(mandy)
				}
				delete(manor.actors, mandyNPCID)
			}
		}
	}
	if manor.scene == "sid" {
		if event.Step.Speaker == "Killer" {
			speaker := killer2NPCID
			event.SpeakerID = &speaker
		}
		if event.Step.Speaker == "Sid" &&
			text != "Woo, party on bro!" &&
			text != "Woah, that wind totally just felt like someone breathing on my neck!" {
			speaker := sid2NPCID
			event.SpeakerID = &speaker
		}
		if text == "Woo, party on bro!" {
			event.Before = func() {
				mmCamera(player, true, 1614, 4826, 300, 10, 15)
				mmCamera(player, false, 1616, 4831, 275, 20, 20)
			}
		}
	}
	if manor.scene == "tayten" && text == "Nooooo!" {
		event.Before = func() {
			if tayten := manor.actors[taytenNPCID]; tayten != nil {
				tayten.PerformAnimation(836, 0)
			}
		}
	}
	if manor.scene == "reveal" && text == "What!? How!? There was another killer!?" {
		event.After = func() {
			m.pauseScene(player, manor, event.Step.ID, 5)
			m.later(manor.cameraKey, 1, func() {
				mmCamera(player, false, 1624, 4831, 275, 5, 5)
			})
		}
	}
	endings := map[string]struct {
		text  string
		stage int
	}{
		"sid":    {"I wonder what it was that I saw fall into that barrel?", misthalinStageSidDead},
		"tayten": {"What's this? A note? I guess I should read it.", misthalinStageTaytenDead},
		"lacey":  {"That monster! I have to stop them! Let's see what that new note says.", misthalinStageLaceyDead},
		"mandy":  {"Another note. This guy really likes playing games, but this is a game he won't win!", misthalinStageMandyDead},
	}
	if ending, ok := endings[manor.scene]; ok && text == ending.text {
		event.After = func() { m.endMurder(player, ending.stage) }
	}
	if manor.scene == "intro" &&
		strings.HasPrefix(text, "So, this is the end of the line for you.") {
		event.After = func() { m.startMirrorFight(player) }
	}
	if manor.scene == "reveal" &&
		text == "This could be my chance to take advantage of the situation..." {
		event.After = func() { m.endMurder(player, misthalinStageHeweyDead) }
	}
	if text == "Well thank Saradomin that's over! I should get out of here." {
		event.After = func() { m.endMurder(player, misthalinStageAbigaleKilled) }
	}
}

// sceneAction runs the captured actor choreography on
// the transcript action steps. True claims the step.
func (m *misthalinMystery) sceneAction(event *game.NpcDialogueActionEvent) bool {
	manor := m.island(event.Player)
	if manor == nil {
		return false
	}
	player, stepID := event.Player, event.StepID
	killer := manor.actors[killerNPCID]
	victimKey := mandyNPCID
	switch manor.scene {
	case "sid":
		victimKey = sidNPCID
	case "tayten":
		victimKey = taytenNPCID
	case "lacey":
		victimKey = laceyNPCID
	}
	victim := manor.actors[victimKey]
	anchor := stepID
	if anchor == "" {
		anchor = event.Text
	}
	walk := func(npc *game.NPC, x, y int) {
		if npc != nil {
			if queue := npc.MovementQueue(); queue != nil {
				queue.AddSteps(game.Location{X: x, Y: y, Z: 0})
			}
		}
	}
	animate := func(npc *game.NPC, anim int) {
		if npc != nil {
			npc.PerformAnimation(anim, 0)
		}
	}

	switch stepID {
	case "ZjjuVp":
		walk(killer, 1618, 4835)
		walk(killer, 1615, 4833)
		m.pauseScene(player, manor, anchor, 7)
		m.later(manor.cameraKey, 6, func() { mmFaceNPC(killer, 1615, 4832) })
		return true
	case "ScleeY":
		animate(killer, 7328)
		m.later(manor.cameraKey, 1, func() {
			if victim != nil {
				victim.SetNpcTransformationID(sid2NPCID)
			}
		})
	case "hRO-iS":
		walk(victim, 1615, 4830)
		mmCamera(player, true, 1618, 4836, 500, 10, 10)
		mmCamera(player, false, 1615, 4832, 500, 10, 10)
		m.pauseScene(player, manor, anchor, 4)
		return true
	case "yX2amu":
		animate(victim, 836)
	case "sbWPCY":
		walk(killer, 1615, 4837)
		m.pauseScene(player, manor, anchor, 7)
		m.later(manor.cameraKey, 7, func() {
			if killer != nil {
				m.api.RemoveNpc(killer)
			}
			delete(manor.actors, killerNPCID)
			m.quest.SetStage(player, misthalinStageSidDead)
		})
		return true
	case "qIQhiW":
		m.pauseScene(player, manor, anchor, 16)
		m.later(manor.cameraKey, 3, func() { walk(killer, 1636, 4838) })
		m.later(manor.cameraKey, 6, func() { animate(killer, 827) })
		m.later(manor.cameraKey, 9, func() {
			walk(killer, 1637, 4837)
			walk(killer, 1637, 4836)
		})
		m.later(manor.cameraKey, 12, func() {
			animate(killer, 545)
			mmFaceNPC(killer, 1637, 4835)
		})
		m.later(manor.cameraKey, 13, func() {
			animate(killer, 828)
			m.placeLoc(wardrobe5LocID, 1637, 4835, 10, 3, manor)
		})
		m.later(manor.cameraKey, 14, func() {
			if killer != nil {
				m.api.RemoveNpc(killer)
			}
			delete(manor.actors, killerNPCID)
		})
		m.later(manor.cameraKey, 16, func() {
			m.quest.SetStage(player, misthalinStageTaytenDead)
		})
		m.later(manor, 17, func() {
			m.placeLoc(wardrobe4LocID, 1637, 4835, 10, 3, manor)
		})
		return true
	case "juop9h":
		mmCamera(player, true, 1622, 4837, 1400, 10, 10)
		mmCamera(player, false, 1627, 4840, 250, 10, 10)
		m.pauseScene(player, manor, anchor, 8)
		return true
	case "Eh_VF5":
		m.pauseScene(player, manor, anchor, 16)
		m.later(manor.cameraKey, 14, func() {
			mmCamera(player, true, 1634, 4848, 1400, 10, 10)
			mmCamera(player, false, 1627, 4840, 250, 10, 10)
		})
		return true
	case "HVer_D", "8gRjEC", "-ARK2C":
		if victim != nil {
			at := victim.Location()
			mmFaceNPC(killer, at.X, at.Y)
		}
		animate(killer, 7328)
		animate(victim, 836)
	case "EaQMnJ":
		if killer != nil {
			killer.SetNpcTransformationID(abigale2NPCID)
			manor.actors[abigale3NPCID] = killer
		}
	case "ib3C6A":
		m.spawnActor(manor, killer2NPCID, killer2NPCID, 1625, 4831)
		m.pauseScene(player, manor, anchor, 5)
		m.later(manor.cameraKey, 3, func() {
			mmCamera(player, true, 1622, 4828, 300, 5, 5)
			mmCamera(player, false, 1627, 4831, 275, 5, 5)
		})
		return true
	case "Zo5pdP":
		if second := manor.actors[killer2NPCID]; second != nil {
			second.SetNpcTransformationID(hewey2NPCID)
		}
	case "8gRhnK":
		animate(killer, 7328)
		animate(manor.actors[killer2NPCID], 836)
	case "YSPZnz":
		m.dropKillerKnife(player)
		if killer != nil {
			killer.SetNpcTransformationID(abigale3NPCID)
		}
		event.Handled = true
		return true
	case "DWcgf8":
		player.PerformAnimation(7328, 0)
		animate(manor.actors[abigale3NPCID], 836)
		event.Handled = true
		return true
	case "zuIzHC":
		m.spawnActor(manor, mandyNPCID, mandyNPCID, 1627, 4841)
		m.pauseScene(player, manor, anchor, 2)
		return true
	case "InRnIQ":
		mmMoveNPC(manor.actors[mandyNPCID], 1627, 4843)
		m.pauseScene(player, manor, anchor, 2)
		return true
	case "93tvkK":
		mandy := manor.actors[mandyNPCID]
		m.pauseScene(player, manor, anchor, 5)
		m.later(manor.cameraKey, 1, func() {
			mmFaceNPC(mandy, godswordPropTile.X, godswordPropTile.Y)
		})
		m.later(manor.cameraKey, 2, func() { animate(mandy, 832) })
		m.later(manor.cameraKey, 4, func() {
			m.godswordProp(manor, false)
			animate(mandy, 828)
			if mandy != nil {
				mandy.SetNpcTransformationID(mandy3NPCID)
			}
			m.placeLoc(wardrobe2LocID, 1627, 4844, 10, 1, manor)
			mmSound(player, doorOpenSoundID)
		})
		return true
	case "grfbWR":
		mandy := m.spawnActor(manor, mandyNPCID, mandy3NPCID, 1622, 4833)
		mmFaceNPC(mandy, 1622, 4832)
		m.wardrobeLoc(manor, wardrobes[0], true)
		m.placeLoc(wardrobeLocID, 1627, 4844, 10, 1, manor)
		mmSound(player, doorOpenSoundID)
		m.pauseScene(player, manor, anchor, 2)
		return true
	case "g0BaZV":
		mandy := manor.actors[mandyNPCID]
		m.wardrobeLoc(manor, wardrobes[0], false)
		m.pauseScene(player, manor, anchor, 6)
		m.later(manor.cameraKey, 2, func() { walk(mandy, 1623, 4832) })
		m.later(manor.cameraKey, 4, func() {
			mmFaceNPC(mandy, 1623, 4831)
			animate(mandy, 7642)
			if mandy != nil {
				mandy.PerformGraphic(1212, 0, 0)
			}
			mmSound(player, 3869)
		})
		return true
	case "zBqqmI":
		animate(manor.actors[abigale3NPCID], 836)
		mmSound(player, 512)
		m.pauseScene(player, manor, anchor, 2)
		return true
	case "JzkmeZ":
		if mmHeld(player, killerKnifeItemID) {
			player.Inventory().DeleteNumber(killerKnifeItemID, 1)
		}
		if player.Equipment() != nil &&
			player.Equipment().Get(game.WeaponSlot).ID() == killerKnifeItemID {
			player.Equipment().DeleteNumber(killerKnifeItemID, 1)
		}
		m.endMurder(player, misthalinStageMandyWaiting)
		event.Box = &game.NpcDialogueBox{Statement: true}
		return true
	}
	return false
}

// ---- journal, reward, dialogue selection ----

func (m *misthalinMystery) journal(player *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Abigale</col>",
			"by the shore in <col=800000>Lumbridge Swamp</col>.",
			"",
			"There are no requirements for this quest.",
		}
	}
	if stage >= misthalinStageComplete {
		return []string{
			"<str>Abigale and her friends were attacked in a manor on an island off</str>",
			"<str>the coast of Lumbridge Swamp.</str>",
			"<str>I took the boat to the island and solved the killer's riddles.</str>",
			"<str>I unmasked Abigale and Hewey and helped Mandy defeat them.</str>",
			"",
			"I was rewarded with an <col=800000>uncut ruby</col>, an <col=800000>uncut emerald</col>",
			"and an <col=800000>uncut sapphire</col>, plus <col=800000>600 Crafting XP</col>.",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	lines := []string{
		"<str>Abigale and her friends were attacked in a manor on an island</str>",
		"<str>off the coast of Lumbridge Swamp.</str>",
		"",
	}
	if stage < misthalinStageSidDead {
		return append(lines,
			"I agreed to take the <col=800000>boat</col> from the south-eastern shore to the island.")
	}
	lines = append(lines, "<str>I saw the killer murder Sid at the water barrel.</str>")
	if stage < misthalinStageInsideManor {
		return append(lines, "I need to find a way into the <col=800000>manor</col>.")
	}
	lines = append(lines,
		"<str>I entered the manor and found the first clues left by the killer.</str>")
	if stage < misthalinStageWallBlown {
		return append(lines,
			"I must solve the <col=800000>riddles</col> hidden around the manor.")
	}
	lines = append(lines, "<str>I followed the killer's clues through the manor.</str>")
	if stage < misthalinStageHeweyDead {
		return append(lines,
			"I must confront the <col=800000>killer</col> in the sapphire room.")
	}
	lines = append(lines,
		"<str>The killer was Abigale, helped by Hewey. Hewey is dead.</str>")
	if stage < misthalinStageMandyWaiting {
		return append(lines,
			"I should take Hewey's <col=800000>knife</col> and defeat Abigale.")
	}
	lines = append(lines, "<str>With Mandy's help I defeated Abigale and Hewey.</str>")
	return append(lines, "I should meet <col=800000>Mandy</col> outside the manor.")
}

func misthalinGrantReward(player *game.Player, q *Quest, opts CompleteOptions) {
	player.Skills().AddExperiences(game.SkillCrafting, 600)
	player.Inventory().Adds(uncutRubyItemID, 1)
	player.Inventory().Adds(uncutEmeraldItemID, 1)
	player.Inventory().Adds(uncutSapphireItemID, 1)
}

func misthalinVariant(variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(misthalinPage, variant)
}

// selectVariant picks which transcript each speaker
// plays, by quest stage. Nil falls through to the page
// default, as upstream's null does.
func (m *misthalinMystery) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, npcID := ctx.Player, ctx.NpcID
	stage := m.quest.GetStage(player)
	switch {
	case abigaleIDs[npcID] || heweyIDs[npcID]:
		// The reveal plays from the murder scene. Talk-to
		// after it must not start that transcript.
		if stage >= misthalinStageHeweyDead {
			return nil
		}
		if stage >= misthalinStageBriefed {
			return misthalinVariant("starting-out-talking-to-abigale-or-hewey-talking-to-abigale-or-hewey-again")
		}
		return misthalinVariant("starting-out-talking-to-abigale-or-hewey")
	case sidIDs[npcID]:
		if stage >= misthalinStageBriefed && stage < misthalinStageBucketFilled {
			return misthalinVariant("arriving-to-the-manor-sid-s-demise")
		}
	case npcID == taytenNPCID:
		if stage >= misthalinStageInsideManor && stage <= misthalinStageTaytenDead {
			return misthalinVariant("arriving-to-the-manor-tayten-s-demise")
		}
	case npcID == laceyNPCID:
		if stage >= misthalinStageFuseLit && stage <= misthalinStageLaceyDead {
			return misthalinVariant("the-second-riddle-run-in-with-lacey")
		}
	case mandyIDs[npcID]:
		switch {
		case stage >= misthalinStageComplete:
			return misthalinVariant("finishing-up-talking-to-mandy-again")
		case stage >= misthalinStageMandyWaiting:
			return misthalinVariant("finishing-up")
		case stage >= misthalinStageEmeraldRoomOpen && stage < misthalinStageMandyDead:
			return misthalinVariant("the-third-riddle-mandy-in-the-kitchen")
		}
	case killerIDs[npcID]:
		switch {
		case stage >= misthalinStageBriefed && stage < misthalinStageBucketFilled:
			return misthalinVariant("arriving-to-the-manor-sid-s-demise")
		case stage >= misthalinStageFuseLit && stage <= misthalinStageLaceyDead:
			return misthalinVariant("the-second-riddle-run-in-with-lacey")
		case stage >= misthalinStageSapphireRoomOpen && stage < misthalinStageBossBeaten:
			return misthalinVariant("showdown-confronting-the-killer")
		case stage >= misthalinStageBossBeaten && stage < misthalinStageHeweyDead:
			return misthalinVariant("showdown-when-the-killer-takes-damage")
		case stage >= misthalinStageHeweyDead && stage < misthalinStageAbigaleKilled:
			return misthalinVariant("showdown-defeating-the-killer")
		}
	}
	return nil
}

func (m *misthalinMystery) hasAnyColouredKey(player *game.Player) bool {
	for key := range colouredKeyIDs {
		if mmHeld(player, key) {
			return true
		}
	}
	return false
}

func mmHasAnyNote(player *game.Player) bool {
	return mmHeld(player, note1ItemID) || mmHeld(player, note2ItemID) ||
		mmHeld(player, note3ItemID)
}

// answerCondition answers the page's prose conditions;
// the step id disambiguates repeated wording.
func (m *misthalinMystery) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	// Conditions on other pages that happen to share
	// wording ("already has the key") are not ours.
	if len(event.Pages) > 0 {
		ours := false
		for _, entry := range event.Pages {
			if entry.Page == misthalinPage {
				ours = true
			}
		}
		if !ours {
			return nil
		}
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	full := player.Inventory() != nil && player.Inventory().IsFull()
	switch {
	case strings.Contains(value, "insufficient inventory space"):
		return answer(mmFreeSlots(player) < 3)
	case strings.Contains(value, "at least three inventory spaces"):
		return answer(mmFreeSlots(player) >= 3)
	case strings.Contains(value, "no inventory space"):
		return answer(full)
	case strings.Contains(value, "does not have inventory space"):
		return answer(full)
	case strings.Contains(value, "space but already has a bucket"):
		return answer(!full && mmHeld(player, misthalinBucketID))
	case strings.Contains(value, "does not have the manor key"):
		return answer(!mmHeld(player, manorKeyItemID))
	case strings.Contains(value, "has the manor key"):
		return answer(mmHeld(player, manorKeyItemID))
	case strings.Contains(value, "has inventory space"):
		return answer(!full)
	case strings.Contains(value, "already has the key"):
		switch event.StepID {
		case "jv36xs":
			return answer(mmHeld(player, manorKeyItemID))
		case "rqIawh":
			return answer(mmHeld(player, sapphireKeyItemID))
		}
		return answer(mmHeld(player, manorKeyItemID) || mmHeld(player, sapphireKeyItemID))
	case strings.Contains(value, "already has the note"):
		switch event.StepID {
		case "cUhUGo":
			return answer(mmHeld(player, note1ItemID))
		case "cTwCFK":
			return answer(mmHeld(player, note2ItemID))
		case "2iN6Be":
			return answer(mmHeld(player, note3ItemID))
		}
		return answer(mmHasAnyNote(player))
	case strings.Contains(value, "already has a knife"):
		return answer(mmHeld(player, misthalinKnifeID))
	case strings.Contains(value, "already has the ruby key"):
		return answer(mmHeld(player, rubyKeyItemID))
	case strings.Contains(value, "does not have the necessary key"):
		return answer(!m.hasAnyColouredKey(player))
	case strings.Contains(value, "has the necessary key"):
		return answer(m.hasAnyColouredKey(player))
	case strings.Contains(value, "already has a tinderbox"):
		return answer(mmHeld(player, misthalinTinderboxID))
	case strings.Contains(value, "before getting the note"):
		return answer(m.quest.GetStage(player) < misthalinStageLaceyDead)
	case strings.Contains(value, "before reading the note"):
		return answer(m.quest.GetStage(player) < misthalinStageNote2Read)
	case strings.Contains(value, "already found the key"):
		return answer(mmHeld(player, emeraldKeyItemID))
	case strings.Contains(value, "code was incorrect"):
		return answer(m.quest.GetStage(player) < misthalinStageGemPanelSolved)
	case strings.Contains(value, "code was correct"):
		return answer(m.quest.GetStage(player) >= misthalinStageGemPanelSolved)
	}
	return nil
}

func (m *misthalinMystery) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != misthalinStartHook {
		return
	}
	if !abigaleIDs[event.NPCID] && !heweyIDs[event.NPCID] {
		return
	}
	if m.quest.GetStage(event.Player) == 0 {
		m.quest.SetStage(event.Player, misthalinStageStarted)
	}
}

func mmGrantItem(player *game.Player, itemID int) {
	if mmHeld(player, itemID) || mmFreeSlots(player) < 1 {
		return
	}
	player.Inventory().Adds(itemID, 1)
}

// handleDialogueAction runs the transcript message/
// action ids that carry an item or a stage side effect.
// Stage transitions that gate further interactions are
// set in the object handlers so a closed dialogue can
// never strand the player; the grants happen here.
func (m *misthalinMystery) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, stepID := event.Player, event.StepID
	if m.sceneAction(event) {
		return
	}
	itemBoxes := map[string]int{
		"p7I0Im": manorKeyItemID, "-D_iey": note1ItemID,
		"Qund0e": note2ItemID, "w3FghJ": note3ItemID,
		"AyZSfz": rubyKeyItemID, "Wh5PPN": emeraldKeyItemID,
		"AvBeLS": sapphireKeyItemID,
	}
	if itemID, ok := itemBoxes[stepID]; ok {
		event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
	}
	switch stepID {
	case "AP3JKx", "6p6UXM", "yX2amu":
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	switch stepID {
	case "7jM3EA":
		if m.quest.GetStage(player) >= misthalinStageMandyWaiting &&
			!m.quest.IsComplete(player) && mmFreeSlots(player) >= 3 {
			m.quest.Complete(player, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	case "p7I0Im":
		mmGrantItem(player, manorKeyItemID)
	case "-D_iey":
		mmGrantItem(player, note1ItemID)
	case "Qund0e":
		mmGrantItem(player, note2ItemID)
	case "w3FghJ":
		mmGrantItem(player, note3ItemID)
	case "ySyaiG":
		mmGrantItem(player, misthalinKnifeID)
	case "kJcYsv":
		mmGrantItem(player, misthalinTinderboxID)
	case "AyZSfz":
		mmGrantItem(player, rubyKeyItemID)
	case "Wh5PPN":
		mmGrantItem(player, emeraldKeyItemID)
	case "AvBeLS":
		mmGrantItem(player, sapphireKeyItemID)
	case "i5vdZV":
		key, ok := m.doorKey[player]
		delete(m.doorKey, player)
		if !ok || !mmHeld(player, key.item) {
			return
		}
		keyName := map[int]string{
			rubyKeyItemID: "ruby", emeraldKeyItemID: "emerald",
			sapphireKeyItemID: "sapphire",
		}[key.item]
		if keyName != "" {
			event.Text = "You use the " + keyName + " key to unlock the door."
			event.Handled = true
			player.SendMessage(event.Text)
		}
		player.Inventory().DeleteNumber(key.item, 1)
		m.quest.SetStage(player, key.stage)
	case "6KwKGJ":
		if m.quest.GetStage(player) < misthalinStageFuseLit {
			m.quest.SetStage(player, misthalinStageFuseLit)
		}
	case "6p6UXM":
		if m.quest.GetStage(player) < misthalinStagePanelRevealed {
			m.quest.SetStage(player, misthalinStagePanelRevealed)
		}
	}
}

// ---- object interactions ----

// resolvedObjectID is the player-resolved multi-loc
// child id (upstream's resolvedObjectId): the
// definition id when the event carries one, else the
// object manager's forPlayer definition, else the
// placement id.
func (m *misthalinMystery) resolvedObjectID(player *game.Player, object plugins.GameObject, definition plugins.ObjectDefinition, objectID int) int {
	if definition != nil {
		return definition.ID()
	}
	if object != nil {
		if manager := m.api.GetObjectManager(); manager != nil {
			if resolved := manager.Definition(object.ID(), player); resolved != nil {
				return resolved.ID()
			}
		}
	}
	return objectID
}

// openDoorVisuals plays the captured open-leaf visuals
// for a manor door, restored two ticks later. Nil when
// the door has no captured visual or is already open.
func (m *misthalinMystery) openDoorVisuals(manor *manorArea, object plugins.GameObject, id int) func() {
	at := object.Location()
	var rows []int
	for i, row := range doorVisuals {
		if row.closedID == id && row.x == at.X && row.y == at.Y &&
			row.face == object.Face() && at.Z == 0 {
			if frontDoorIDs[id] {
				rows = []int{0, 1}
			} else {
				rows = []int{i}
			}
			break
		}
	}
	if rows == nil {
		return nil
	}
	key := doorVisuals[rows[0]].closedID
	if manor.openDoors == nil {
		manor.openDoors = make(map[int]func())
	}
	if manor.openDoors[key] != nil {
		return nil
	}
	type openedDoor struct{ closed, wall, open *game.GameObject }
	var opened []openedDoor
	for _, i := range rows {
		row := doorVisuals[i]
		opened = append(opened, openedDoor{
			closed: game.NewGameObject(row.closedID,
				game.Location{X: row.x, Y: row.y, Z: 0}, 0, row.face, manor.area),
			wall: game.NewGameObject(invisibleDoorWallID,
				game.Location{X: row.x, Y: row.y, Z: 0}, 0, row.face, manor.area),
			open: game.NewGameObject(row.openID,
				game.Location{X: row.openX, Y: row.openY, Z: 0}, 0, row.openFace, manor.area),
		})
	}
	var restore func()
	restore = func() {
		if manor.openDoors[key] == nil {
			return
		}
		delete(manor.openDoors, key)
		if manor.area.Destroyed() {
			return
		}
		if manager := m.api.GetObjectManager(); manager != nil {
			for _, door := range opened {
				manager.Deregister(door.open, true)
				manager.Register(door.closed, true)
			}
		}
	}
	manor.openDoors[key] = restore
	if manager := m.api.GetObjectManager(); manager != nil {
		for _, door := range opened {
			manager.Register(door.wall, true)
			manager.Register(door.open, true)
		}
	}
	mmSound(manor.owner, doorOpenSoundID)
	m.later(manor, 2, restore)
	return restore
}

// crossDoor crosses the edge blocked by the door's
// face, between its tile and its neighbour. The
// ObstacleRunner run degrades to a queued step (see
// the file header); the open visuals still play a
// tick in, as upstream's runner step does.
func (m *misthalinMystery) crossDoor(player *game.Player, object plugins.GameObject, resolvedID int) {
	if object == nil || attrInt(player.GetAttribute(obstacleBusyAttribute)) != 0 {
		return
	}
	approach, destination, ok := doors.CrossingFor(
		object.Type(), object.Face(), object.Location(), player.Location())
	if !ok || player.Location() != approach {
		return
	}
	manor := m.island(player)
	m.later(player, 1, func() {
		if manor != nil && !manor.area.Destroyed() && m.island(player) == manor {
			m.openDoorVisuals(manor, object, resolvedID)
		}
	})
	if queue := player.MovementQueue(); queue != nil {
		queue.AddSteps(destination)
	}
}

func (m *misthalinMystery) boardRowboat(player *game.Player, objectID int) {
	if m.rowing[player] {
		return
	}
	if objectID == rowboat9ID && m.quest.GetStage(player) < misthalinStageBriefed {
		m.rt.startTranscript(player, abigaleNPCID, misthalinPage,
			"starting-out-trying-to-use-the-rowboat-before-starting-the-quest", nil)
		return
	}
	toIsland := objectID == rowboat9ID
	m.cancelTasks(player)
	m.rowing[player] = true
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if sender := mmSenderOf(player); sender != nil {
		sender.SendVarbit(12393, 1)
	}
	mmFade(player, true)
	// Capture: fade, message/teleport at +2, fade-in
	// at +3, close at +5; approach walking is separate.
	m.later(player, 2, func() {
		variant := "starting-out-board-rowboat-to-lumbridge-swamp"
		if toIsland {
			variant = "starting-out-board-rowboat-to-the-island"
		}
		m.rt.startTranscript(player, abigaleNPCID, misthalinPage, variant, nil)
		if toIsland {
			game.MovePlayerTo(player, game.Location{X: 1637, Y: 4802, Z: 0})
			m.enterIsland(player)
		} else {
			if manor := m.island(player); manor != nil {
				manor.area.Leave(player, false)
			}
			game.MovePlayerTo(player, game.Location{X: 3240, Y: 3142, Z: 0})
		}
	})
	m.later(player, 3, func() {
		delete(m.rowing, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if sender := mmSenderOf(player); sender != nil {
			sender.SendVarbit(12393, 0)
		}
		mmFade(player, false)
	})
	m.later(player, 5, func() {
		if sender := mmSenderOf(player); sender != nil {
			sender.CloseSubInterface(sceneFadeUID)
		}
	})
}

func (m *misthalinMystery) searchBarrel(player *game.Player) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageSidDead {
		m.murderScene(player, "sid")
		return
	}
	if stage == misthalinStageSidDead {
		m.rt.startTranscript(player, sidNPCID, misthalinPage,
			"arriving-to-the-manor-searching-the-barrel-of-rainwater-search-the-barrel-without-emptying-it", nil)
		return
	}
	m.rt.startTranscript(player, sidNPCID, misthalinPage,
		"arriving-to-the-manor-searching-the-barrel-of-rainwater-searching-the-drained-barrel", nil)
}

func (m *misthalinMystery) fillBucket(player *game.Player) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageSidDead {
		m.murderScene(player, "sid")
		return
	}
	if stage != misthalinStageSidDead {
		player.SendMessage("You have already filled the bucket.")
		return
	}
	player.Inventory().DeleteNumber(misthalinBucketID, 1)
	player.Inventory().Adds(misthalinBucketWaterID, 1)
	m.rt.startTranscript(player, sidNPCID, misthalinPage,
		"arriving-to-the-manor-searching-the-barrel-of-rainwater-use-bucket-with-the-barrel", nil)
	m.quest.SetStage(player, misthalinStageBucketFilled)
}

func (m *misthalinMystery) enterManor(player *game.Player, object plugins.GameObject, resolvedID int) {
	if m.quest.GetStage(player) < misthalinStageInsideManor {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"arriving-to-the-manor-entering-the-manor", nil)
		if !mmHeld(player, manorKeyItemID) {
			return
		}
		player.Inventory().DeleteNumber(manorKeyItemID, 1)
		m.quest.SetStage(player, misthalinStageInsideManor)
	}
	m.crossDoor(player, object, resolvedID)
}

func (m *misthalinMystery) colouredDoor(player *game.Player, object plugins.GameObject, resolvedID, requiredKeyID, unlockedAt int) {
	if m.quest.GetStage(player) < unlockedAt {
		if !mmHeld(player, requiredKeyID) {
			player.SendMessage("The door is securely locked.")
			return
		}
		m.doorKey[player] = doorKeyUse{item: requiredKeyID, stage: unlockedAt}
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-opening-colourful-handle-doors", nil)
	}
	m.crossDoor(player, object, resolvedID)
}

func (m *misthalinMystery) taytenDoor(player *game.Player, object plugins.GameObject, resolvedID int) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageInsideManor {
		player.SendMessage("The door is securely locked.")
		return
	}
	if stage == misthalinStageInsideManor {
		m.murderScene(player, "tayten")
		return
	}
	m.crossDoor(player, object, resolvedID)
}

func (m *misthalinMystery) diamondDoor(player *game.Player, object plugins.GameObject, resolvedID int) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageEmeraldRoomOpen {
		player.SendMessage("The door is securely locked.")
		return
	}
	if stage < misthalinStageMandyDead {
		m.murderScene(player, "mandy")
		return
	}
	m.crossDoor(player, object, resolvedID)
}

func (m *misthalinMystery) sapphireDoor(player *game.Player, object plugins.GameObject, resolvedID int) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageSapphireRoomOpen {
		if !mmHeld(player, sapphireKeyItemID) {
			player.SendMessage("The door is securely locked.")
			return
		}
		m.doorKey[player] = doorKeyUse{item: sapphireKeyItemID, stage: misthalinStageSapphireRoomOpen}
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-opening-colourful-handle-doors", nil)
		m.crossDoor(player, object, resolvedID)
		return
	}
	switch stage {
	case misthalinStageSapphireRoomOpen:
		m.murderScene(player, "intro")
	case misthalinStageFightScene:
		// Mid-fight: the door does nothing.
	case misthalinStageBossBeaten:
		m.murderScene(player, "reveal")
	case misthalinStageAbigaleKilled:
		m.murderScene(player, "rescue")
	default:
		m.crossDoor(player, object, resolvedID)
	}
}

// takeTool takes the knife from the table (animated)
// or the tinderbox from the shelves (transcript only:
// upstream's table check gates the animation).
func (m *misthalinMystery) takeTool(player *game.Player, resolvedID int, variant string) {
	if resolvedID != table258ID || mmHeld(player, misthalinKnifeID) || mmFreeSlots(player) < 1 {
		m.rt.startTranscript(player, killerNPCID, misthalinPage, variant, nil)
		return
	}
	if attrInt(player.GetAttribute(obstacleBusyAttribute)) != 0 {
		return
	}
	player.PerformAnimation(832, 0)
	mmSound(player, 2581)
	m.later(player, 1, func() {
		m.rt.startTranscript(player, killerNPCID, misthalinPage, variant, nil)
	})
}

func (m *misthalinMystery) takeBucket(player *game.Player) {
	if mmHeld(player, misthalinBucketID) || mmFreeSlots(player) < 1 {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"arriving-to-the-manor-taking-the-bucket", nil)
		return
	}
	player.Inventory().Adds(misthalinBucketID, 1)
	if m.quest.GetStage(player) == misthalinStageBriefed {
		m.quest.SetStage(player, misthalinStageSidScene)
	}
	player.SendMessage("You take the bucket.")
}

func (m *misthalinMystery) takeClue(player *game.Player, requiredStage, npcID int, variant string) {
	if m.quest.GetStage(player) < requiredStage {
		player.SendMessage("There's nothing here.")
		return
	}
	m.rt.startTranscript(player, npcID, misthalinPage, variant, nil)
}

func (m *misthalinMystery) searchPainting(player *game.Player, resolvedID int) {
	if paintingIDs[resolvedID] && m.quest.GetStage(player) >= misthalinStagePaintingSlashed {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-searching-the-slashed-painting", nil)
		return
	}
	m.rt.startTranscript(player, killerNPCID, misthalinPage,
		"the-first-riddle-slashing-the-wrong-painting", nil)
}

func (m *misthalinMystery) slashPainting(player *game.Player, resolvedID int) {
	if resolvedID == painting22ID &&
		m.quest.GetStage(player) == misthalinStageNote1Read {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-slashing-the-painting", nil)
		m.quest.SetStage(player, misthalinStagePaintingSlashed)
		return
	}
	m.rt.startTranscript(player, killerNPCID, misthalinPage,
		"the-first-riddle-slashing-the-wrong-painting", nil)
}

func (m *misthalinMystery) lightCandle(player *game.Player, placementID int, at game.Location) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageRubyRoomOpen {
		player.SendMessage("You have no reason to light this candle.")
		return
	}
	if stage > misthalinStageRubyRoomOpen {
		player.SendMessage("You have already lit this candle.")
		return
	}
	lit := m.litCandles[player]
	if lit == nil {
		lit = make(map[int]bool)
	}
	varbit, hasVarbit := candleVarbitByPlacement[placementID]
	tile := at.X*100000 + at.Y
	if hasVarbit {
		tile = varbit
	}
	if lit[tile] {
		player.SendMessage("You have already lit this candle.")
		return
	}
	lit[tile] = true
	m.litCandles[player] = lit
	mask := 0
	for bit := range lit {
		if bit >= 4039 && bit <= 4042 {
			mask |= 1 << (bit - 4039)
		}
	}
	player.SetAttribute(misthalinCandlesAttr, mask)
	if hasVarbit {
		if sender := mmSenderOf(player); sender != nil {
			sender.SendVarbit(varbit, 1)
		}
	}
	if len(lit) >= 4 {
		if stage == misthalinStageRubyRoomOpen {
			m.quest.SetStage(player, misthalinStageCandlesLit)
		}
		m.resendLitCandles(player)
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-lighting-the-last-candle", nil)
		return
	}
	m.rt.startTranscript(player, killerNPCID, misthalinPage,
		"the-first-riddle-lighting-a-candle", nil)
}

// resendLitCandles restores the independently
// persisted candle bits.
func (m *misthalinMystery) resendLitCandles(player *game.Player) {
	sender := mmSenderOf(player)
	if sender == nil {
		return
	}
	for id := range m.litCandles[player] {
		if id >= 4039 && id <= 4042 {
			sender.SendVarbit(id, 1)
		}
	}
}

func (m *misthalinMystery) lightFuse(player *game.Player) {
	stage := m.quest.GetStage(player)
	if stage < misthalinStageCandlesLit {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-attempting-to-light-the-fuse-while-the-candles-are-unlit", nil)
		return
	}
	if stage >= misthalinStageFuseLit {
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-first-riddle-attempting-to-light-the-fuse-after-it-has-been-lit", nil)
		return
	}
	m.rt.startTranscript(player, killerNPCID, misthalinPage,
		"the-first-riddle-attempting-to-light-the-fuse-once-the-candles-are-lit", nil)
	m.quest.SetStage(player, misthalinStageFuseLit)
	m.resendLitCandles(player)
}

func (m *misthalinMystery) climbWall(player *game.Player) {
	if m.quest.GetStage(player) < misthalinStageWallBlown {
		player.SendMessage("The wall hasn't been damaged enough to climb.")
		return
	}
	position := player.Location()
	x := 1647
	if position.X <= 1647 {
		x = 1648
	}
	mmSound(player, 2453)
	direction := 1
	if x < position.X {
		direction = 3
	}
	force := game.NewForceMovementTask(player, 4, &game.ForceMovement{
		Start: position, Delta: game.Location{X: x - position.X, Y: 4829 - position.Y, Z: 0},
		Speed: 30, ReverseSpeed: 100, Direction: direction, Animation: 840,
	})
	if tasks := m.rt.taskManager(); tasks != nil {
		tasks.Schedule(force.Task())
	}
}

func (m *misthalinMystery) observeTree(player *game.Player) {
	if m.quest.GetStage(player) == misthalinStageWallBlown {
		m.murderScene(player, "lacey")
		return
	}
	m.rt.startTranscript(player, laceyNPCID, misthalinPage,
		"the-second-riddle-observing-tree-after-lacey-is-killed", nil)
}

func (m *misthalinMystery) playPiano(player *game.Player) {
	stage := m.quest.GetStage(player)
	if stage >= misthalinStagePianoSolved {
		m.rt.startTranscript(player, mandyNPCID, misthalinPage,
			"the-second-riddle-playing-the-piano-searching-the-piano-after-unlocking-it", nil)
		return
	}
	if stage < misthalinStageNote2Read {
		m.rt.startTranscript(player, mandyNPCID, misthalinPage,
			"the-second-riddle-playing-the-piano", nil)
		return
	}
	m.openPianoPrompt(player)
}

func (m *misthalinMystery) searchFireplace(player *game.Player) {
	stage := m.quest.GetStage(player)
	if stage == misthalinStagePanelRevealed {
		player.SendMessage("You find a panel of switches inside the hidden compartment. Each switch is crafted from a different gemstone.")
		m.openGemPrompt(player)
		return
	}
	if stage >= misthalinStageGemPanelSolved {
		m.rt.startTranscript(player, mandyNPCID, misthalinPage,
			"the-third-riddle-searching-the-fireplace-after-solving-the-riddle", nil)
		return
	}
	player.SendMessage("You find nothing of interest.")
}

func (m *misthalinMystery) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	objectID := m.resolvedObjectID(player, event.Object, event.Definition, event.ObjectID)
	switch {
	case boatIDs[objectID]:
		event.Handled = true
		m.boardRowboat(player, objectID)
	case waterBarrelIDs[objectID]:
		event.Handled = true
		m.searchBarrel(player)
	case frontDoorIDs[objectID]:
		event.Handled = true
		m.enterManor(player, event.Object, objectID)
	case objectID == door554ID:
		event.Handled = true
		m.taytenDoor(player, event.Object, objectID)
	case lockedDoorIDs[objectID]:
		event.Handled = true
		player.SendMessage("The door is securely locked.")
	case objectID == door560ID:
		event.Handled = true
		m.diamondDoor(player, event.Object, objectID)
	case objectID == door561ID:
		event.Handled = true
		m.sapphireDoor(player, event.Object, objectID)
	case objectID == door558ID:
		event.Handled = true
		m.colouredDoor(player, event.Object, objectID, rubyKeyItemID, misthalinStageRubyRoomOpen)
	case objectID == door559ID:
		event.Handled = true
		m.colouredDoor(player, event.Object, objectID, emeraldKeyItemID, misthalinStageEmeraldRoomOpen)
	case objectID == noteLoc3ID:
		event.Handled = true
		m.takeClue(player, misthalinStageTaytenDead, taytenNPCID,
			"arriving-to-the-manor-taking-the-note")
	case objectID == noteLoc4ID:
		event.Handled = true
		m.takeClue(player, misthalinStageLaceyDead, laceyNPCID,
			"the-second-riddle-taking-the-note")
	case objectID == noteLoc5ID:
		event.Handled = true
		m.takeClue(player, misthalinStageMandyDead, mandyNPCID,
			"the-third-riddle-taking-the-note")
	case objectID == table258ID:
		event.Handled = true
		m.takeTool(player, objectID, "arriving-to-the-manor-taking-the-knife-from-the-table")
	case objectID == shelves92ID:
		event.Handled = true
		m.takeTool(player, objectID, "the-first-riddle-taking-a-tinderbox-from-the-shelves")
	case objectID == bucketColID:
		event.Handled = true
		m.takeBucket(player)
	case objectID == staircase164ID:
		event.Handled = true
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"arriving-to-the-manor-climbing-the-staircase", nil)
	case paintingIDs[objectID] || wrongPaintingIDs[objectID]:
		event.Handled = true
		m.searchPainting(player, objectID)
	case pianoIDs[objectID]:
		event.Handled = true
		m.playPiano(player)
	case fireplaceIDs[objectID]:
		event.Handled = true
		m.searchFireplace(player)
	case damagedWallIDs[objectID]:
		event.Handled = true
		m.climbWall(player)
	case objectID == deadTree26ID:
		event.Handled = true
		m.observeTree(player)
	}
}

func (m *misthalinMystery) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	objectID := m.resolvedObjectID(player, event.Object, nil, event.ObjectID)
	switch event.ItemID {
	case misthalinBucketID:
		if !waterBarrelIDs[objectID] {
			return
		}
		event.Handled = true
		m.fillBucket(player)
	case misthalinKnifeID:
		if paintingIDs[objectID] || wrongPaintingIDs[objectID] {
			event.Handled = true
			m.slashPainting(player, objectID)
			return
		}
		if fireplaceIDs[objectID] {
			event.Handled = true
			if m.quest.GetStage(player) != misthalinStageNote3Read {
				player.SendMessage("You have no reason to do that.")
				return
			}
			m.rt.startTranscript(player, mandyNPCID, misthalinPage,
				"the-third-riddle-using-a-knife-on-the-fireplace", nil)
			m.quest.SetStage(player, misthalinStagePanelRevealed)
		}
	case misthalinTinderboxID:
		if candleIDs[objectID] {
			event.Handled = true
			placementID := event.ObjectID
			if event.Object != nil {
				placementID = event.Object.ID()
			}
			m.lightCandle(player, placementID, event.Location)
			return
		}
		if objectID == fuseBarrelID {
			event.Handled = true
			m.lightFuse(player)
		}
	default:
		if !colouredKeyIDs[event.ItemID] {
			return
		}
		requiredKey, ok := doorKeyByLoc[objectID]
		if !ok {
			return
		}
		event.Handled = true
		if event.ItemID != requiredKey {
			m.rt.startTranscript(player, killerNPCID, misthalinPage,
				"the-first-riddle-opening-colourful-handle-doors-using-the-wrong-key-on-a-coloured-handle-door", nil)
			return
		}
		if objectID == door561ID {
			m.sapphireDoor(player, event.Object, objectID)
			return
		}
		unlockedAt := misthalinStageEmeraldRoomOpen
		if requiredKey == rubyKeyItemID {
			unlockedAt = misthalinStageRubyRoomOpen
		}
		m.colouredDoor(player, event.Object, objectID, requiredKey, unlockedAt)
	}
}

// claimQuestDoor: the doors plugin registers before
// quest plugins, so it would swap the manor's quest
// doors before this plugin's object hook runs. It
// emits door:toggle first; claim the door here and run
// the quest's own door logic.
func (m *misthalinMystery) claimQuestDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	player := request.Player
	objectID := m.resolvedObjectID(player, request.Object, request.Definition, request.ObjectID)
	switch {
	case frontDoorIDs[objectID]:
		request.Handled = true
		m.enterManor(player, request.Object, objectID)
	case objectID == door554ID:
		request.Handled = true
		m.taytenDoor(player, request.Object, objectID)
	case lockedDoorIDs[objectID]:
		request.Handled = true
		player.SendMessage("The door is securely locked.")
	case objectID == door560ID:
		request.Handled = true
		m.diamondDoor(player, request.Object, objectID)
	case objectID == door561ID:
		request.Handled = true
		m.sapphireDoor(player, request.Object, objectID)
	case objectID == door558ID:
		request.Handled = true
		m.colouredDoor(player, request.Object, objectID, rubyKeyItemID, misthalinStageRubyRoomOpen)
	case objectID == door559ID:
		request.Handled = true
		m.colouredDoor(player, request.Object, objectID, emeraldKeyItemID, misthalinStageEmeraldRoomOpen)
	}
}

// handleItemAction reads a note on the group-70
// interface, advancing the read stage.
func (m *misthalinMystery) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	lines, ok := noteLines[event.ItemID]
	if !ok {
		return
	}
	if event.Option != "" && !misthalinReadPattern.MatchString(event.Option) {
		return
	}
	event.Handled = true
	player := event.Player
	if sender := mmSenderOf(player); sender != nil {
		sender.SendInterface(notesGroup)
		sender.SendInterfaceFlagsRange((notesGroup<<16)|104, -1, -1, 2)
		for child := 2; child <= 102; child++ {
			text := ""
			if child-3 >= 0 && child-3 < len(lines) {
				text = lines[child-3]
			}
			sender.SendString(text, (notesGroup<<16)|child)
		}
	}
	readStages := noteReadStages[event.ItemID]
	if m.quest.GetStage(player) == readStages[0] {
		m.quest.SetStage(player, readStages[1])
	}
}

// ---- puzzles ----

func (m *misthalinMystery) resetPuzzle(player *game.Player, group int) {
	first, count := 4051, 6
	if group == pianoGroup {
		first, count = 4044, 4
	}
	if sender := mmSenderOf(player); sender != nil {
		for i := 0; i < count; i++ {
			sender.SendVarbit(first+i, 0)
		}
		if group == pianoGroup {
			sender.SendVarbit(4049, 0)
		} else {
			sender.SendVarbit(4050, 0)
			for i := 0; i < 6; i++ {
				sender.SendPacket(protocol.EncodeWidgetSetModel(
					(gemGroup<<16)|(35+i), emptyGemModelID))
			}
		}
	}
	delete(m.pianoProgress, player)
	delete(m.gemProgress, player)
}

func (m *misthalinMystery) openPianoPrompt(player *game.Player) {
	m.resetPuzzle(player, pianoGroup)
	m.puzzleOpen[player] = pianoGroup
	if sender := mmSenderOf(player); sender != nil {
		sender.SendInterface(pianoGroup)
		sender.SendInterfaceFlagsRange((pianoGroup<<16)|34, -1, -1, 2)
		for child := 20; child <= 33; child++ {
			sender.SendInterfaceFlagsRange((pianoGroup<<16)|child, -1, -1, 2)
		}
	}
}

func (m *misthalinMystery) openGemPrompt(player *game.Player) {
	m.resetPuzzle(player, gemGroup)
	m.puzzleOpen[player] = gemGroup
	if sender := mmSenderOf(player); sender != nil {
		sender.SendInterface(gemGroup)
		for child := range gemButtons {
			sender.SendInterfaceFlagsRange((gemGroup<<16)|child, -1, -1, 2)
		}
	}
}

// puzzleButton is the piano/gem/notes interface button
// handler; true claims the click.
func (m *misthalinMystery) puzzleButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	group, child := event.ButtonID>>16, event.ButtonID&65535
	if group == notesGroup {
		if sender := mmSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		return true
	}
	if m.puzzleOpen[player] != group {
		return false
	}
	if group == pianoGroup && child == 34 {
		delete(m.puzzleOpen, player)
		m.resetPuzzle(player, group)
		if sender := mmSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		return true
	}
	if group == pianoGroup && child >= 20 && child <= 33 &&
		m.quest.GetStage(player) == misthalinStageNote2Read {
		m.playPianoNote(player, "CDEFGAB"[(child-20)%7], child-20)
	}
	if group == gemGroup && m.quest.GetStage(player) == misthalinStagePanelRevealed {
		if gem, ok := gemButtons[child]; ok {
			m.flipGem(player, gem)
		}
	}
	return true
}

func (m *misthalinMystery) playPianoNote(player *game.Player, note byte, key int) {
	article := "a"
	if note == 'A' || note == 'E' || note == 'F' {
		article = "an"
	}
	player.SendMessage("You play " + article + " " + string(note) + ".")
	sounds := []int{3696, 3698, 3700, 3701, 3703, 3705, 3707, 3708, 3710, 3712, 3713, 3715, 3717, 3719}
	if sender := mmSenderOf(player); sender != nil && key >= 0 && key < len(sounds) {
		sender.SendSound(sounds[key], 1, 0)
	}
	entered := append(m.pianoProgress[player], string(note))
	m.pianoProgress[player] = entered
	seen := make(map[int]bool)
	for _, n := range entered {
		for i, want := range pianoOrder {
			if want == n && !seen[i] {
				seen[i] = true
				break
			}
		}
	}
	sender := mmSenderOf(player)
	if sender != nil {
		for i := range seen {
			sender.SendVarbit(4044+i, 1)
		}
	}
	if len(entered) < 4 {
		if sender != nil {
			sender.SendVarbit(4049, len(entered))
		}
		return
	}
	correct := strings.Join(entered, "") == strings.Join(pianoOrder, "")
	m.resetPuzzle(player, pianoGroup)
	delete(m.puzzleOpen, player)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	if correct {
		m.quest.SetStage(player, misthalinStagePianoSolved)
		player.SendMessage("There is a clicking sound as the compartment on the piano unlocks.")
	} else {
		player.SendMessage("There is a clicking sound as the lock on the piano's compartment resets.")
		m.rt.startTranscriptSelect(player, mandyNPCID, misthalinPage,
			"the-second-riddle-playing-the-piano", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return []definition.DialogueStep{{
					PlayerText: "I don't think that's right.. Perhaps the clue the killer left behind could help?",
					HasPlayer:  true,
				}}
			})
	}
}

func (m *misthalinMystery) flipGem(player *game.Player, gem string) {
	player.SendMessage("You flip the " + strings.ToLower(gem) + " switch.")
	mmSound(player, 2266)
	entered := append(m.gemProgress[player], gem)
	m.gemProgress[player] = entered
	if sender := mmSenderOf(player); sender != nil {
		sender.SendPacket(protocol.EncodeWidgetSetModel(
			(gemGroup<<16)|(34+len(entered)), gemModels[gem]))
		for i, want := range gemOrder {
			if want == gem {
				sender.SendVarbit(4051+i, 1)
			}
		}
	}
	if len(entered) < 6 {
		if sender := mmSenderOf(player); sender != nil {
			sender.SendVarbit(4050, len(entered))
		}
		return
	}
	correct := strings.Join(entered, ",") == strings.Join(gemOrder, ",")
	m.resetPuzzle(player, gemGroup)
	delete(m.puzzleOpen, player)
	if sender := mmSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if correct {
		m.quest.SetStage(player, misthalinStageGemPanelSolved)
		player.SendMessage("There is a clicking sound as the compartment in the fireplace unlocks.")
	} else {
		player.SendMessage("There is a clicking sound as the lock on the panel resets.")
		m.rt.startTranscript(player, killerNPCID, misthalinPage,
			"the-third-riddle-entering-a-code", nil)
	}
}

// ---- Mandy and session lifecycle ----

// ensureMandy spawns the owner-only survivor outside
// the manor once the showdown is over.
func (m *misthalinMystery) ensureMandy(player *game.Player) {
	if m.quest.GetStage(player) < misthalinStageMandyWaiting ||
		m.mandyByPlayer[player] != nil {
		return
	}
	npc := m.api.SpawnNpc(mandy2NPCID, game.Location{X: 1637, Y: 4823, Z: 0}, player)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		m.mandyByPlayer[player] = npc
		if manor := m.island(player); manor != nil {
			manor.area.Enter(npc)
		}
	}
}

func (m *misthalinMystery) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	m.cancelTasks(player)
	if m.rowing[player] {
		delete(m.rowing, player)
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if sender := mmSenderOf(player); sender != nil {
			sender.SendVarbit(12393, 0)
			sender.CloseSubInterface(sceneFadeUID)
		}
	}
	if manor := m.island(player); manor != nil {
		manor.area.Leave(player, true)
	}
	if mandy := m.mandyByPlayer[player]; mandy != nil {
		m.api.RemoveNpc(mandy)
	}
	delete(m.mandyByPlayer, player)
	delete(m.litCandles, player)
	delete(m.pianoProgress, player)
	delete(m.gemProgress, player)
}

func (m *misthalinMystery) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	// The client (and this player's loc/NPC resolvers)
	// pick the manor's multi-loc scenery and the static
	// quest NPCs from varp 1535; without this they all
	// fall back to their stage-0 variants after a relog.
	if sender := mmSenderOf(player); sender != nil {
		sender.SendVarbit(misthalinStageVarbit, m.quest.GetStage(player))
	}
	mask := attrInt(player.GetAttribute(misthalinCandlesAttr))
	if mask == 0 && m.quest.GetStage(player) >= misthalinStageCandlesLit {
		mask = 15
	}
	lit := make(map[int]bool)
	for _, id := range candleVarbitByPlacement {
		if mask&(1<<(id-4039)) != 0 {
			lit[id] = true
		}
	}
	m.litCandles[player] = lit
	m.resendLitCandles(player)
	m.rt.refreshQuestList(player, false)
	at := player.Location()
	if at.X >= 1600 && at.X <= 1663 && at.Y >= 4792 && at.Y <= 4863 {
		if m.quest.GetStage(player) == misthalinStageFightScene {
			m.quest.SetStage(player, misthalinStageSapphireRoomOpen)
		}
		if m.quest.GetStage(player) == misthalinStageSidScene {
			m.quest.SetStage(player, misthalinStageBriefed)
		}
		m.enterIsland(player)
	}
	m.ensureMandy(player)
}

// registerMisthalinMystery wires the quest in the
// upstream register order.
func registerMisthalinMystery(rt *runtime, api *plugins.Api) *misthalinMystery {
	m := &misthalinMystery{
		rt: rt, api: api,
		islands:       make(map[*game.Player]*manorArea),
		mandyByPlayer: make(map[*game.Player]*game.NPC),
		litCandles:    make(map[*game.Player]map[int]bool),
		pianoProgress: make(map[*game.Player][]string),
		gemProgress:   make(map[*game.Player][]string),
		puzzleOpen:    make(map[*game.Player]int),
		doorKey:       make(map[*game.Player]doorKeyUse),
		rowing:        make(map[*game.Player]bool),
	}
	rt.misthalin = m
	jingle := misthalinJingle
	scrollItem := killerKnifeItemID
	m.quest = rt.registerQuest(api, QuestDef{
		Key:                "misthalin_mystery",
		Name:               "Misthalin Mystery",
		VarpID:             misthalinVarp,
		HasVarp:            true,
		VarbitID:           misthalinStageVarbit,
		HasVarbit:          true,
		StartedValue:       intPtr(misthalinStageStarted),
		CompletionValue:    intPtr(misthalinStageComplete),
		QuestPoints:        1,
		XPRewards:          []XPReward{{SkillID: game.SkillCrafting, Amount: 600, Label: "Crafting"}},
		ScrollItemID:       &scrollItem,
		CompletionJingleID: &jingle,
		RewardItemLabel:    "An Uncut Ruby",
		OtherRewards:       []string{"An Uncut Emerald", "An Uncut Sapphire"},
		BuildJournal:       m.journal,
		OnReward:           misthalinGrantReward,
	})

	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", m.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", m.handleDialogueLine)
	api.OnCustomEvent("player:world-input", m.protectSceneWorldInput)
	api.OnCustomEvent("interface:close", m.protectSceneInterfaceClose)
	api.OnNpcInteraction("<col=00ffff>Mirror</col>", map[string]plugins.NpcInteractionHandler{
		"Push": m.pushMirror,
	})
	api.OnGroundItemPickup(m.protectGodswordPickup)
	api.OnCustomEvent("ground-items:take", m.protectGodswordTake)
	api.OnCustomEvent("magic:can-telekinetic-grab", m.protectGodswordTelegrab)
	api.OnNpcInteraction("Abigale", map[string]plugins.NpcInteractionHandler{
		"Fight":   m.fightAbigale,
		"Talk-to": m.finishedShowdown,
	})
	api.OnNpcInteraction("Hewey", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.finishedShowdown,
	})
	api.OnCustomEvent("door:toggle", m.claimQuestDoor)
	api.OnObjectInteraction(m.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(m.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(m.handleItemAction)
	api.OnPlayerLogout(m.handleLogout)
	api.OnPlayerLogin(m.handleLogin)
	api.PersistAttribute(misthalinCandlesAttr, 0)
	buttons := make([]int, 0, 15+len(gemButtons)+1)
	for i := 0; i < 15; i++ {
		buttons = append(buttons, (pianoGroup<<16)|(20+i))
	}
	for child := range gemButtons {
		buttons = append(buttons, (gemGroup<<16)|child)
	}
	buttons = append(buttons, (notesGroup<<16)|104)
	api.OnInterfaceActionButton(buttons, m.puzzleButton)
	return m
}
