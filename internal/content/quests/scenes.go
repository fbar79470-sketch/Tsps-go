package quests

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Quest scenes (QuestScenes.js, 358 LOC; phase 78 seam
// S2): private quest cutscenes and solo fights as live
// OSRS plays them. The screen fades out (overlay 174 with
// clientscript 948), the scene's actors and locs appear
// for its owner only — in a private area at the source
// coordinates, or in an instance copy of the map — and
// the screen fades back in. cutscene_status and
// minimap_state follow it. A scene ends when its owner
// leaves the area, logs out, or the quest ends it: its
// actors and locs go, the camera and controls come back,
// and OnEnd(player, scene, logout) runs.
//
// One factory per quest, so each quest keeps its own
// scenes and end handling:
//
//	scenes := NewQuestScenes(api, SceneOptions{OnEnd: sceneEnded})
//	scene := scenes.Open(player, "judgement", []SceneBounds{{...}}, SceneRules{}, OpenOptions{})
//	scenes.Actor(scene, npcID, SourceTile{X: x, Y: y, Z: z}, nil)
//	scenes.Later(scene, 2, func() { scenes.Fade(player, false) })
//
// Instance scenes play in a copy of the map: pass
// OpenOptions{Instance: &SceneInstance{...}, At: ..., Exit: ...}.
// The copy takes Size x Size chunks of every plane,
// unturned, from the source chunk; the player is moved to
// At. Everything stays in source coordinates: SourceTile
// values given to Actor, Loc, Face, Camera, Place and
// Walk are translated into the copy, while a game.Location
// (a mobile's own position) is used as it is. Walking out
// of the bounds ends the scene on the matching real tile.
// A logout, a death or a server stop inside it all come
// back to Exit: a factory given a RecoveryAttribute saves
// the exit while the scene plays and restores it at login.
//
// Go-form notes: TS distinguishes a tile array from a
// Location by type; Go splits them into SourceTile and
// game.Location, with Face/FaceLocation and
// TileFor/TileForMobile as the two forms. The factory is
// tick-goroutine state, like the rest of the quest
// runtime; it takes no lock.

const (
	sceneFadeUID           = (161 << 16) | 1
	sceneFadeInterface     = 174
	sceneFadeScript        = 948
	sceneFadeCycles        = 50
	cutsceneStatusVarbit   = 542
	gravestoneHideVarbit   = 12139
	minimapStateVarbit     = 6719
	minimapOff             = 2
	sceneInstanceChunks    = 13
	scenePlanes            = 4
	sceneToplevel          = 161
	sceneCombatTabSlot     = 76
	sceneCombatTabGroup    = 593
	sceneMagicTabSlot      = 82
	graveLocationEventName = "gravestones:grave-location"
)

// sceneTabs are toplevel 161's side-tab slots and the
// groups they hold (a cutscene closes these).
var sceneTabs = [][2]int{{77, 320}, {78, 629}, {79, 149}, {80, 387}, {81, 541}, {87, 116}, {88, 216}}

// CameraRates is a camera move's rates (the TS
// {rate, rate2, heightRelative}).
type CameraRates struct {
	Rate           int
	Rate2          int
	HeightRelative bool
}

// DefaultCameraRates is CAMERA_RATES: the rates every
// captured quest cutscene in the upstream batch moves
// with.
var DefaultCameraRates = CameraRates{Rate: 232, Rate2: 100}

// SourceTile is a tile in source coordinates: translated
// into the scene's instance copy when it has one, used
// as-is otherwise (the TS [x, y, z] array form).
type SourceTile struct{ X, Y, Z int }

// SceneBounds is one playable box in source coordinates
// (the TS [minX, maxX, minY, maxY, z] array).
type SceneBounds struct{ MinX, MaxX, MinY, MaxY, Z int }

// SceneRules answer for a scene's area. The zero value is
// the TS default set: no teleporting, no NPC aggression,
// no attack opinion, single-combat, pets allowed,
// followers not barred, no scene music.
type SceneRules struct {
	// CanTeleport answers teleport permission; nil is
	// false. Unlike the area default, a scene always
	// answers (TS canTeleport ?? false).
	CanTeleport func() bool
	// Process runs once per tick for each area member,
	// before the instance bounds check.
	Process func(actor game.AreaActor)
	// NpcAggression answers whether an aggressive NPC
	// starts a fight; nil is false. A scene always
	// answers, as CanTeleport does.
	NpcAggression func(player *game.Player, npc *game.NPC) bool
	// CanAttack answers attack permission; nil (or a nil
	// return) is no opinion and falls through.
	CanAttack func(attacker, target game.AreaActor, method any) *bool
	// Multi makes the scene multi-combat.
	Multi bool
	// AllowSummonPet nil is true: no pet is dropped in
	// the scene when false. Stored and readable through
	// Scene.AllowSummonPet; no Go engine reader exists
	// yet, so the rule is not enforced (named limit).
	AllowSummonPet *bool
	// BarsFollowers keeps the owner's following pet out
	// of the scene. Stored like AllowSummonPet; not yet
	// enforced (named limit).
	BarsFollowers bool
	// MusicTrack is the scene's own track; nil keeps the
	// area's normal music.
	MusicTrack *int
	// BeforeEnd runs at the start of End, before
	// anything is torn down.
	BeforeEnd func(player *game.Player, scene *Scene)
}

// SceneOptions configure one quest's factory.
type SceneOptions struct {
	// OnEnd runs after a scene ends: actors and locs
	// gone, controls and camera restored. logout reports
	// a logout end (the player is being saved at Exit).
	OnEnd func(player *game.Player, scene *Scene, logout bool)
	// RecoveryAttribute, when set, persists the instance
	// exit while a scene plays and restores it at login;
	// it also answers gravestones:grave-location with
	// the exit. Kebab-case namespaced, per house rules.
	RecoveryAttribute string
}

// SceneInstance copies Size x Size chunks of every plane
// from the source chunk. Size 0 is the live 13.
type SceneInstance struct {
	SourceChunkX int
	SourceChunkY int
	Size         int
}

// OpenOptions are Open's instance placement: At is where
// the player starts (source tile), Exit the real tile a
// logout/death/stop inside the copy returns to. An
// instance without Exit panics, as TS throws.
type OpenOptions struct {
	Instance *SceneInstance
	At       *SourceTile
	Exit     *game.Location
}

// Scene is one playing scene. Actors and Locs are the
// factory's lists; quest code reads them (Goblin
// Diplomacy reads Actors and the area) and removes
// through RemoveActor.
type Scene struct {
	Name   string
	Owner  *game.Player
	Actors []*game.NPC
	Locs   []*game.GameObject
	Rules  SceneRules
	Exit   *game.Location

	factory *QuestScenes
	area    *game.PrivateArea
	// leftArea is the area the owner already left when
	// End runs from postLeave; it still tells End the
	// scene was a copy.
	leftArea *game.PrivateArea
	tia      *game.TemplatedInstanceArea
	bounds   []SceneBounds
	sourceX  int
	sourceY  int
	leaving  bool
}

// Area returns the scene's private area, or nil once the
// owner has left it / the scene has ended.
func (s *Scene) Area() *game.PrivateArea {
	if s == nil {
		return nil
	}
	return s.area
}

// Instance returns the scene's instance copy, or nil for
// a private-area scene.
func (s *Scene) Instance() *game.TemplatedInstanceArea {
	if s == nil {
		return nil
	}
	return s.tia
}

// AllowSummonPet answers the pet rule (default true).
func (s *Scene) AllowSummonPet() bool {
	if s == nil || s.Rules.AllowSummonPet == nil {
		return true
	}
	return *s.Rules.AllowSummonPet
}

// TemplateObjects returns the instance copy's template
// locs at a source tile (the curtain-animation read:
// area.getTemplateObjects(area.sourceTile(...)) upstream).
// Nil outside an instance.
func (s *Scene) TemplateObjects(tile SourceTile) []*game.GameObject {
	if s == nil || s.tia == nil {
		return nil
	}
	return s.tia.GetTemplateObjects(s.factory.TileFor(s, tile))
}

// QuestScenes is one quest's scene factory.
type QuestScenes struct {
	api               *plugins.Api
	onEnd             func(player *game.Player, scene *Scene, logout bool)
	recoveryAttribute string
	scenes            map[*game.Player]*Scene
	playerKeys        map[*game.Player]*scenePlayerKey
	actorOwner        map[*game.NPC]*game.Player
}

type scenePlayerKey struct{ player *game.Player }

// GraveLocationRequest is the gravestones:grave-location
// payload: the dying player and the tile their grave
// would stand on, rewritten to the scene exit when they
// die inside a copy. No Go gravestone producer emits it
// yet; the consumer is registered so the leg is live the
// moment one does (named limit).
type GraveLocationRequest struct {
	Player *game.Player
	Tile   game.Location
}

// NewQuestScenes builds one quest's factory. With a
// RecoveryAttribute it persists the attribute and
// registers the login recovery and grave-location hooks,
// so call it during the quest's registration.
func NewQuestScenes(api *plugins.Api, options SceneOptions) *QuestScenes {
	qs := &QuestScenes{
		api:               api,
		onEnd:             options.OnEnd,
		recoveryAttribute: options.RecoveryAttribute,
		scenes:            make(map[*game.Player]*Scene),
		playerKeys:        make(map[*game.Player]*scenePlayerKey),
		actorOwner:        make(map[*game.NPC]*game.Player),
	}
	if qs.recoveryAttribute != "" && api != nil {
		api.PersistAttribute(qs.recoveryAttribute, nil)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				qs.recover(event.Player)
			}
		})
		api.OnCustomEvent(graveLocationEventName, qs.graveAtExit)
	}
	return qs
}

// sceneSender is the session surface scenes send through
// (PacketSender).
type sceneSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool
	CloseSubInterface(targetUID int)
	SendVarbit(id, value int)
	SendPacket(packet []byte)
	SendTabInterface(tabID, interfaceID int)
	SendGameframeTabSetup(group int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func sceneSenderOf(p *game.Player) sceneSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(sceneSender)
	return sender
}

// sceneMobile is a player or an actor NPC for Face/Walk.
type sceneMobile interface {
	Location() game.Location
	SetPositionToFace(position *game.Location)
	MovementQueue() *game.MovementQueue
}

// Open starts a scene for player, ending any scene they
// already play. Bounds stay in source coordinates; for
// an instance they keep the playable box inside the copy.
func (qs *QuestScenes) Open(player *game.Player, name string, bounds []SceneBounds, rules SceneRules, options OpenOptions) *Scene {
	if options.Instance != nil && options.Exit == nil {
		panic(fmt.Sprintf("Quest scene %s is an instance without an exit tile.", name))
	}
	qs.End(player, false)
	scene := &Scene{
		Name: name, Owner: player, Rules: rules, Exit: options.Exit,
		factory: qs, bounds: bounds,
	}
	if options.Instance != nil {
		size := options.Instance.Size
		if size == 0 {
			size = sceneInstanceChunks
		}
		tia := game.NewTemplatedInstanceArea(size, size)
		scene.tia = tia
		scene.area = tia.PrivateArea
		scene.sourceX = options.Instance.SourceChunkX * 8
		scene.sourceY = options.Instance.SourceChunkY * 8
		for z := 0; z < scenePlanes; z++ {
			tia.CopySquare(size, options.Instance.SourceChunkX, options.Instance.SourceChunkY, z, 0, 0, z, 0)
		}
	} else {
		areas := make([]game.Boundary, 0, len(bounds))
		for _, b := range bounds {
			areas = append(areas, game.NewBoundary(b.MinX, b.MaxX, b.MinY, b.MaxY, b.Z))
		}
		scene.area = game.NewPrivateArea(areas)
	}
	qs.installAreaHooks(scene)
	qs.scenes[player] = scene
	scene.area.Enter(player)
	if options.Instance != nil && qs.recoveryAttribute != "" && scene.Exit != nil {
		player.SetAttribute(qs.recoveryAttribute, []int{scene.Exit.X, scene.Exit.Y, scene.Exit.Z})
	}
	if options.At != nil {
		qs.Place(player, *options.At)
	}
	return scene
}

// installAreaHooks wires the scene rules and the
// postLeave end onto the area, preserving the private
// area's own postLeave (destroy when empty) after the
// scene end, as TS super.postLeave runs last.
func (qs *QuestScenes) installAreaHooks(scene *Scene) {
	area := scene.area.Area
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == scene.Owner && scene.area != nil && scene.area.Area == area {
			// Cleared first so End doesn't leave it again;
			// leftArea still tells End it was a copy.
			scene.leftArea = scene.area
			scene.area = nil
			qs.End(scene.Owner, logout)
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		allowed := scene.Rules.CanTeleport != nil && scene.Rules.CanTeleport()
		return &allowed
	}
	area.NpcAggressionHook = func(player *game.Player, npc *game.NPC) *bool {
		allowed := scene.Rules.NpcAggression != nil && scene.Rules.NpcAggression(player, npc)
		return &allowed
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		if scene.Rules.CanAttack == nil {
			return nil
		}
		return scene.Rules.CanAttack(attacker, target, method)
	}
	area.IsMultiHook = func() bool { return scene.Rules.Multi }
	area.MusicTrackHook = func(player *game.Player) (int, bool) {
		if scene.Rules.MusicTrack == nil {
			return 0, false
		}
		return *scene.Rules.MusicTrack, true
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if scene.Rules.Process != nil {
			scene.Rules.Process(actor)
		}
		// Walking out of the playable box ends the scene,
		// as stepping off a private area's tiles did.
		if scene.tia == nil || actor == nil || actor.AsPlayer() != scene.Owner ||
			scene.area == nil || scene.leaving || scene.inBounds(scene.Owner.Location()) {
			return
		}
		scene.leaving = true
		qs.Later(scene, 1, func() {
			if qs.scenes[scene.Owner] == scene {
				qs.End(scene.Owner, false)
			}
		})
	}
}

// inBounds reports whether a real location's source tile
// stands inside the playable bounds.
func (s *Scene) inBounds(loc game.Location) bool {
	at := s.toSource(loc)
	for _, b := range s.bounds {
		if at.Z == b.Z && at.X >= b.MinX && at.X <= b.MaxX && at.Y >= b.MinY && at.Y <= b.MaxY {
			return true
		}
	}
	return false
}

// toSource translates a copy tile back to source
// coordinates (no containment check).
func (s *Scene) toSource(loc game.Location) game.Location {
	return game.Location{
		X: loc.X - s.tia.GetBaseX() + s.sourceX,
		Y: loc.Y - s.tia.GetBaseY() + s.sourceY,
		Z: loc.Z,
	}
}

// Get returns the player's current scene, or nil.
func (qs *QuestScenes) Get(player *game.Player) *Scene {
	if qs == nil || player == nil {
		return nil
	}
	return qs.scenes[player]
}

// sceneOf is the scene a mobile plays in: its own (the
// owner) or its owner's (an actor).
func (qs *QuestScenes) sceneOf(mobile sceneMobile) *Scene {
	switch m := mobile.(type) {
	case *game.Player:
		return qs.scenes[m]
	case *game.NPC:
		if owner := qs.actorOwner[m]; owner != nil {
			return qs.scenes[owner]
		}
	}
	return nil
}

// TileFor translates a source tile into the scene's
// instance copy, or uses it as-is outside one.
func (qs *QuestScenes) TileFor(scene *Scene, tile SourceTile) game.Location {
	if scene != nil && scene.tia != nil {
		return scene.tia.Tile(tile.X-scene.sourceX, tile.Y-scene.sourceY, tile.Z)
	}
	return game.Location{X: tile.X, Y: tile.Y, Z: tile.Z}
}

// TileForMobile is TileFor for the scene a mobile plays
// in; a tile with no plane of its own is the caller's to
// set (Face keeps the mobile's plane, as TS does).
func (qs *QuestScenes) TileForMobile(mobile sceneMobile, tile SourceTile) game.Location {
	return qs.TileFor(qs.sceneOf(mobile), tile)
}

// ToSource is the source tile a real location stands
// for, outside any instance itself.
func (qs *QuestScenes) ToSource(mobile sceneMobile, loc game.Location) game.Location {
	scene := qs.sceneOf(mobile)
	if scene != nil && scene.tia != nil && scene.tia.Contains(loc) {
		return scene.toSource(loc)
	}
	return loc
}

// Place moves the scene's owner to a source tile, inside
// its instance when it has one.
func (qs *QuestScenes) Place(player *game.Player, tile SourceTile) {
	game.MovePlayerTo(player, qs.TileForMobile(player, tile))
}

// Walk walks a mobile to a source tile, inside its
// scene's instance when it has one.
func (qs *QuestScenes) Walk(mobile sceneMobile, tile SourceTile) {
	if mobile == nil || mobile.MovementQueue() == nil {
		return
	}
	mobile.MovementQueue().AddSteps(qs.TileForMobile(mobile, tile))
}

// Face turns a mobile toward a source tile on its own
// plane.
func (qs *QuestScenes) Face(mobile sceneMobile, tile SourceTile) {
	if mobile == nil {
		return
	}
	target := qs.TileForMobile(mobile, SourceTile{X: tile.X, Y: tile.Y, Z: mobile.Location().Z})
	mobile.SetPositionToFace(&target)
}

// FaceLocation turns a mobile toward a real location
// (another mobile's position), used as it is.
func (qs *QuestScenes) FaceLocation(mobile sceneMobile, loc game.Location) {
	if mobile == nil {
		return
	}
	mobile.SetPositionToFace(&loc)
}

// Later runs callback after ticks; keyed tasks die with
// their scene (a *Scene key) or their player (a
// *game.Player key, cancelled by Cancel and by nothing
// else — a scene end does not cancel player-keyed tasks,
// as upstream). Any other key is the task key as-is.
// With no task manager installed the callback is dropped.
func (qs *QuestScenes) Later(key any, ticks int, callback func()) {
	if qs == nil || qs.api == nil || callback == nil {
		return
	}
	tasks := qs.api.GetTaskManager()
	if tasks == nil {
		return
	}
	switch k := key.(type) {
	case *game.Player:
		token := qs.playerKeys[k]
		if token == nil {
			token = &scenePlayerKey{player: k}
			qs.playerKeys[k] = token
		}
		key = token
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		callback()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// Cancel cancels the player's player-keyed Later tasks.
func (qs *QuestScenes) Cancel(player *game.Player) {
	if qs == nil || qs.api == nil {
		return
	}
	if token := qs.playerKeys[player]; token != nil {
		if tasks := qs.api.GetTaskManager(); tasks != nil {
			tasks.CancelTasks(token)
		}
	}
}

// Fade fades the screen out or in at the default 50
// cycles, fully black.
func (qs *QuestScenes) Fade(player *game.Player, out bool) {
	qs.FadeWith(player, out, sceneFadeCycles, 255)
}

// FadeWith is Fade with explicit cycles (how long script
// 948 takes, in client cycles) and alpha (the darkness
// faded to or from: 255 black, less for a scene that
// only dims). Fading in closes that mount 3 ticks later.
func (qs *QuestScenes) FadeWith(player *game.Player, out bool, cycles, alpha int) {
	sender := sceneSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(alpha),
		protocol.ScriptArgInt(cycles),
	}
	if out {
		args[1] = protocol.ScriptArgInt(alpha)
		args[3] = protocol.ScriptArgInt(0)
	}
	mount := sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: sceneFadeScript, Args: args}},
	})
	if !out && qs.api != nil {
		// Keyed by the player object itself, as upstream:
		// Cancel (player-keyed Later tasks) does not stop
		// the fade close.
		if tasks := qs.api.GetTaskManager(); tasks != nil {
			task := game.NewTask(3, func(cycle int64) bool {
				sender.CloseSubInterfaceMount(mount)
				return true
			})
			task.Key = player
			tasks.Schedule(task)
		}
	}
}

// CloseFade closes the fade overlay immediately.
func (qs *QuestScenes) CloseFade(player *game.Player) {
	if sender := sceneSenderOf(player); sender != nil {
		sender.CloseSubInterface(sceneFadeUID)
	}
}

// Controls takes or returns movement and the minimap;
// cutscene also sets cutscene_status and stops attacks
// on the player.
func (qs *QuestScenes) Controls(player *game.Player, active, cutscene bool) {
	if player == nil {
		return
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active && cutscene)
	}
	sender := sceneSenderOf(player)
	if sender == nil {
		return
	}
	minimap := 0
	if active {
		minimap = minimapOff
	}
	sender.SendVarbit(minimapStateVarbit, minimap)
	if cutscene || !active {
		cinematic := 0
		if active && cutscene {
			cinematic = 1
		}
		sender.SendVarbit(cutsceneStatusVarbit, cinematic)
		sender.SendVarbit(gravestoneHideVarbit, cinematic)
		// Live toggles hidenpcops, hidelocops and
		// hideobjops with cutscene_status in the same
		// tick; loc ops remain a separate change upstream.
		sender.SendPacket(protocol.EncodeHideNpcOps(cinematic == 1))
		sender.SendPacket(protocol.EncodeHideObjOps(cinematic == 1))
	}
}

// HideTabs closes the side tabs a captured cutscene
// closes as it starts: combat, stats, journal,
// inventory, worn, prayer, magic, settings, emotes.
func (qs *QuestScenes) HideTabs(player *game.Player) {
	sender := sceneSenderOf(player)
	if sender == nil {
		return
	}
	sender.CloseSubInterface((sceneToplevel << 16) | sceneCombatTabSlot)
	sender.CloseSubInterface((sceneToplevel << 16) | sceneMagicTabSlot)
	for _, tab := range sceneTabs {
		sender.CloseSubInterface((sceneToplevel << 16) | tab[0])
	}
}

// RestoreTabs puts every side tab back, as live reopens
// them all, each with its login setup: the client drops
// a closed tab's op events, so without it the inventory's
// item options did nothing until a relog.
func (qs *QuestScenes) RestoreTabs(player *game.Player) {
	sender := sceneSenderOf(player)
	if sender == nil || player == nil {
		return
	}
	spellbook := player.Spellbook().InterfaceID()
	sender.SendTabInterface(0, sceneCombatTabGroup)
	sender.SendGameframeTabSetup(sceneCombatTabGroup)
	sender.SendTabInterface(6, spellbook)
	sender.SendGameframeTabSetup(spellbook)
	for _, tab := range sceneTabs {
		sender.SendTabInterface(tab[0], tab[1])
		sender.SendGameframeTabSetup(tab[1])
	}
	player.Inventory().RefreshItems()
	player.Equipment().RefreshItems()
}

// Hold is an empty chatbox the player cannot continue:
// the capture's held moments.
func (qs *QuestScenes) Hold(player *game.Player) {
	if player == nil || player.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder().Add(game.NewActionDialogue(0, game.DialogueActionFunc(func() {
		game.SendStatementDialogue(player, "", false)
	})))
	player.GetDialogueManager().StartDialogues(chain)
}

// CameraTile is a camera position in source coordinates
// with its height.
type CameraTile struct{ X, Y, Height int }

// Camera moves the camera to a source tile looking at
// another; heights stay as given.
func (qs *QuestScenes) Camera(player *game.Player, move, look CameraTile, rates CameraRates) {
	sender := sceneSenderOf(player)
	if sender == nil {
		return
	}
	motion := protocol.CameraMotionRates(rates.Rate, rates.Rate2, rates.HeightRelative)
	moveAt := qs.TileForMobile(player, SourceTile{X: move.X, Y: move.Y})
	lookAt := qs.TileForMobile(player, SourceTile{X: look.X, Y: look.Y})
	sender.SendCameraMoveTo(moveAt.X, moveAt.Y, move.Height, motion)
	sender.SendCameraLookAt(lookAt.X, lookAt.Y, look.Height, motion)
}

// Actor spawns a scene actor at a source tile: owner
// only, no wander, no default respawn. face, when set,
// is the source tile it faces (on the actor's plane).
// Nil when the spawn fails.
func (qs *QuestScenes) Actor(scene *Scene, id int, tile SourceTile, face *SourceTile) *game.NPC {
	if scene == nil || qs.api == nil {
		return nil
	}
	at := qs.TileFor(scene, tile)
	npc := qs.api.SpawnNpc(id, at, scene.Owner)
	if npc == nil {
		return nil
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	npc.SetSkipDefaultRespawn(true)
	qs.actorOwner[npc] = scene.Owner
	if scene.area != nil {
		scene.area.Add(npc)
	}
	scene.Actors = append(scene.Actors, npc)
	if face != nil {
		target := qs.TileFor(scene, SourceTile{X: face.X, Y: face.Y, Z: tile.Z})
		npc.SetPositionToFace(&target)
	}
	return npc
}

// RemoveActor takes an actor out of the scene and the
// world.
func (qs *QuestScenes) RemoveActor(scene *Scene, npc *game.NPC) {
	if scene != nil {
		for i, actor := range scene.Actors {
			if actor == npc {
				scene.Actors = append(scene.Actors[:i], scene.Actors[i+1:]...)
				break
			}
		}
	}
	if npc != nil {
		delete(qs.actorOwner, npc)
		if npc.IsRegistered() && qs.api != nil {
			qs.api.RemoveNpc(npc)
		}
	}
}

// SceneLoc is one scene loc placement in source
// coordinates. Type 0 is the TS default shape 10; use
// LocShape for an exact shape (including 0).
type SceneLoc struct {
	ID   int
	Tile SourceTile
	Type int
	Face int
}

// Loc places a loc only the owner sees at a source tile;
// opFlags, when set, hides its ops.
func (qs *QuestScenes) Loc(scene *Scene, placement SceneLoc, opFlags *int) *game.GameObject {
	if placement.Type == 0 {
		placement.Type = 10
	}
	return qs.LocShape(scene, placement, opFlags)
}

// LocShape is Loc with the placement's Type taken
// exactly.
func (qs *QuestScenes) LocShape(scene *Scene, placement SceneLoc, opFlags *int) *game.GameObject {
	if scene == nil {
		return nil
	}
	object := game.NewGameObject(placement.ID, qs.TileFor(scene, placement.Tile), placement.Type, placement.Face, scene.area)
	if opFlags != nil {
		object.SetOpFlags(*opFlags)
	}
	scene.Locs = append(scene.Locs, object)
	if qs.api != nil {
		if manager := qs.api.GetObjectManager(); manager != nil {
			manager.Register(object, true)
		}
	}
	return object
}

// End ends the player's scene: BeforeEnd, actors and
// locs gone, the copy destroyed, controls and camera
// restored, OnEnd last. A logout inside a copy saves the
// player at Exit; otherwise they stand on the real tile
// their copy tile stands for (a caller's own move comes
// after this). No scene is a no-op.
func (qs *QuestScenes) End(player *game.Player, logout bool) {
	if qs == nil || player == nil {
		return
	}
	scene := qs.scenes[player]
	if scene == nil {
		return
	}
	if scene.Rules.BeforeEnd != nil {
		scene.Rules.BeforeEnd(player, scene)
	}
	copy := scene.tia
	var from *game.Location
	if copy != nil && copy.Contains(player.Location()) {
		source := scene.toSource(player.Location())
		from = &source
	}
	if copy != nil && logout && scene.Exit != nil {
		player.SetLocation(*scene.Exit)
	}
	if copy != nil && qs.recoveryAttribute != "" {
		player.SetAttribute(qs.recoveryAttribute, nil)
	}
	delete(qs.scenes, player)
	if qs.api != nil {
		if tasks := qs.api.GetTaskManager(); tasks != nil {
			tasks.CancelTasks(scene)
		}
	}
	for _, npc := range scene.Actors {
		delete(qs.actorOwner, npc)
		if npc != nil && npc.IsRegistered() && qs.api != nil {
			qs.api.RemoveNpc(npc)
		}
	}
	scene.Actors = nil
	// A copy's locs go with it; the real map's rebuild
	// clears them from the client.
	if !logout && copy == nil {
		if sender := sceneSenderOf(player); sender != nil {
			for _, object := range scene.Locs {
				loc := object.Location()
				sender.SendPacket(protocol.EncodeLocDel(loc.X, loc.Y, loc.Z, object.Type(), object.Face()))
			}
		}
	}
	scene.Locs = nil
	area := scene.area
	scene.area = nil
	if area != nil && player.Area() == area.Area {
		area.Leave(player, logout)
	}
	if copy != nil {
		copy.Destroy()
		if !logout && from != nil && copy.Contains(player.Location()) {
			game.MovePlayerTo(player, *from)
		}
	}
	qs.Controls(player, false, false)
	if sender := sceneSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
	if qs.onEnd != nil {
		qs.onEnd(player, scene, logout)
	}
}

// ChatOpen reports whether the player still has a
// chatbox up (a line or a menu).
func (qs *QuestScenes) ChatOpen(player *game.Player) bool {
	if player == nil {
		return false
	}
	if manager := player.GetDialogueManager(); manager != nil && manager.IsActive() {
		return true
	}
	if qs.api != nil {
		if prompt := qs.api.MultiChatboxPrompt(); prompt != nil {
			_, _, pending := prompt.GetPending(player)
			return pending
		}
	}
	return false
}

// recover restores a player saved inside a copy (the
// server stopped there) to the scene's exit at login.
func (qs *QuestScenes) recover(player *game.Player) {
	if player == nil || qs.scenes[player] != nil {
		return
	}
	exit, ok := parseSceneExit(player.GetAttribute(qs.recoveryAttribute))
	if !ok {
		return
	}
	player.SetAttribute(qs.recoveryAttribute, nil)
	game.MovePlayerTo(player, exit)
}

// graveAtExit rewrites a death-in-a-copy grave tile to
// the scene's exit.
func (qs *QuestScenes) graveAtExit(payload any) {
	request, ok := payload.(*GraveLocationRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	scene := qs.scenes[request.Player]
	if scene == nil || scene.tia == nil || scene.Exit == nil {
		return
	}
	request.Tile = *scene.Exit
}

// parseSceneExit reads a saved exit tile: []int as this
// factory stores it, or the []any of numbers a JSON save
// round-trips it into.
func parseSceneExit(value any) (game.Location, bool) {
	number := func(v any) (int, bool) {
		switch n := v.(type) {
		case int:
			return n, true
		case int64:
			return int(n), true
		case float64:
			return int(n), true
		}
		return 0, false
	}
	switch exit := value.(type) {
	case []int:
		if len(exit) >= 2 {
			z := 0
			if len(exit) >= 3 {
				z = exit[2]
			}
			return game.Location{X: exit[0], Y: exit[1], Z: z}, true
		}
	case []any:
		if len(exit) >= 2 {
			x, okX := number(exit[0])
			y, okY := number(exit[1])
			z, okZ := 0, true
			if len(exit) >= 3 {
				z, okZ = number(exit[2])
			}
			if okX && okY && okZ {
				return game.Location{X: x, Y: y, Z: z}, true
			}
		}
	}
	return game.Location{}, false
}
