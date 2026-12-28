package quests

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Vale Totems miniquest's three cutscenes
// (valetotems/Scenes.ValeTotems.js, 295 lines, plus
// its data/scenes.json timelines below), as live
// plays them: each fades out on the continue that
// starts it, rebuilds the player into an instance two
// ticks later (a copy of the map around the totem,
// unturned, all four planes), plays its actors,
// camera and effects there, fades out again, rebuilds
// the real map and fades back in before the
// conversation goes on.
//
// Live, the scene sets fov_clamp 3, cutscene_status
// 1, minimap_state 2, the area-sound, draw distance
// and roof overrides, hides NPC, loc and ground-item
// ops and closes the side tabs; all of it goes back
// as it leaves. Not sent here (upstream's own gap):
// hidelocops and minimap_toggle, which the server
// has no encoder for yet; minimap_state still blanks
// the minimap. The Go scene factory (scenes.go)
// carries the fade/controls/tabs/instance mechanics;
// this file drives its timeline events.
//
// A logout mid-scene ends it: the player is put back
// on the scene's exit tile and the quest keeps
// whichever stage the scene had reached (its actions
// are the checkpoints).

const (
	vtSceneSourceChunkX = 1312 / 8
	vtSceneSourceChunkY = 3320 / 8
	vtSceneSizeChunks   = 13
	vtSceneSongID       = 822
)

// Set while the scene plays and cleared after it:
// varbits, then varps (option overrides), resolved by
// cache name through the gameval seam.
var (
	vtSceneVarbits = []struct {
		name  string
		value int
	}{
		{"fov_clamp", 3},
		{"draw_distance_max_override", 1},
		{"option_hide_rooftops_override", 1},
	}
	vtSceneVarps = []struct {
		name  string
		value int
	}{
		{"option_areasounds_override", 30},
		{"areasounds_override", 1},
	}
)

type vtSceneEnter struct {
	player SourceTile
	face   *SourceTile
}

type vtSceneActor struct {
	key    string
	id     int
	at     SourceTile
	face   *SourceTile
	wander int
}

type vtSceneLine struct {
	speaker    string
	npc        int
	name       string
	text       string
	expression int
}

type vtSceneEvent struct {
	tick        int
	fade        string
	closeFade   bool
	hold        bool
	enter       *vtSceneEnter
	exit        *vtSceneEnter
	actor       *vtSceneActor
	cameraTo    *CameraTile
	cameraLook  *CameraTile
	glideTo     *SourceTile
	glideHeight int
	glideCycles int
	walkWho     string
	walkPath    []SourceTile
	faceWho     string
	faceAt      *SourceTile
	animWho     string
	animID      int
	mapAnimID   int
	mapAnimAt   *SourceTile
	sounds      []int
	action      string
	line        *vtSceneLine
	done        bool
}

type vtPlaying struct {
	player   *game.Player
	name     string
	segments [][]vtSceneEvent
	segment  int
	actors   map[string]*game.NPC
	exitTile *vtSceneEnter
	actions  map[string]func(*game.Player)
	done     func(*game.Player)
	restored bool
	leaving  bool
}

type vtScenes struct {
	quest   *valeTotems
	factory *QuestScenes

	mu      sync.Mutex
	playing map[*game.Player]*vtPlaying
}

func newVtScenes(q *valeTotems, api *plugins.Api) *vtScenes {
	s := &vtScenes{quest: q, playing: map[*game.Player]*vtPlaying{}}
	s.factory = NewQuestScenes(api, SceneOptions{OnEnd: s.sceneEnded})
	return s
}

func (s *vtScenes) active(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.playing[p]
	return ok
}

func (s *vtScenes) current(p *game.Player) *vtPlaying {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.playing[p]
}

// Plays a scene: actions[name] runs on its checkpoint
// ticks and done once the player is back on the real
// map with the screen faded in.
func (s *vtScenes) play(p *game.Player, name string,
	actions map[string]func(*game.Player), done func(*game.Player)) bool {
	segments, ok := vtSceneDefs[name]
	if !ok {
		panic("ValeTotems: no scene " + name)
	}
	s.mu.Lock()
	if _, playing := s.playing[p]; playing {
		s.mu.Unlock()
		return false
	}
	scene := &vtPlaying{
		player: p, name: name, segments: segments,
		actors: map[string]*game.NPC{}, actions: actions, done: done,
	}
	s.playing[p] = scene
	s.mu.Unlock()
	// Live locks the player from the first fade; the
	// cutscene vars follow on the rebuild tick.
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	s.runSegment(scene)
	return true
}

func (s *vtScenes) runSegment(scene *vtPlaying) {
	for _, event := range scene.segments[scene.segment] {
		event := event
		if event.tick == 0 {
			s.run(scene, event)
		} else {
			s.later(scene, event.tick, func() { s.run(scene, event) })
		}
	}
}

func (s *vtScenes) later(scene *vtPlaying, ticks int, callback func()) {
	s.factory.Later(scene.player, ticks, func() {
		if s.current(scene.player) != scene {
			return
		}
		if !scene.player.IsRegistered() {
			s.finish(scene, true)
			return
		}
		callback()
	})
}

func (s *vtScenes) tile(scene *vtPlaying, tile SourceTile) game.Location {
	if opened := s.factory.Get(scene.player); opened != nil {
		return s.factory.TileFor(opened, tile)
	}
	return game.Location{X: tile.X, Y: tile.Y, Z: tile.Z}
}

func (s *vtScenes) who(scene *vtPlaying, key string) sceneMobile {
	if key == "player" {
		return scene.player
	}
	if npc := scene.actors[key]; npc != nil {
		return npc
	}
	return nil
}

func (s *vtScenes) run(scene *vtPlaying, event vtSceneEvent) {
	p := scene.player
	if event.fade != "" {
		s.factory.Fade(p, event.fade == "out")
	}
	if event.closeFade {
		s.factory.CloseFade(p)
	}
	if event.hold {
		s.factory.Hold(p)
	}
	if event.enter != nil {
		s.enter(scene, event.enter)
	}
	if event.exit != nil {
		s.exit(scene, event.exit)
	}
	if event.actor != nil {
		s.addActor(scene, event.actor)
	}
	if event.cameraTo != nil && event.cameraLook != nil {
		s.factory.Camera(p, *event.cameraTo, *event.cameraLook, DefaultCameraRates)
	}
	if event.glideTo != nil {
		s.glide(scene, event)
	}
	if event.walkWho != "" {
		s.walk(scene, event.walkWho, event.walkPath)
	}
	if event.faceWho != "" && event.faceAt != nil {
		if mobile := s.who(scene, event.faceWho); mobile != nil {
			s.factory.Face(mobile, *event.faceAt)
		}
	}
	if event.animWho != "" {
		switch mobile := s.who(scene, event.animWho).(type) {
		case *game.Player:
			mobile.PerformAnimation(event.animID, 0)
		case *game.NPC:
			mobile.PerformAnimation(event.animID, 0)
		}
	}
	if event.mapAnimAt != nil {
		if sender := p81SenderOf(p); sender != nil {
			at := s.tile(scene, *event.mapAnimAt)
			sender.SendGraphic(event.mapAnimID, 0, 0, at.X, at.Y, at.Z)
		}
	}
	if sender := p81SenderOf(p); sender != nil {
		for _, sound := range event.sounds {
			sender.SendSound(sound, 1, 0)
		}
	}
	if event.action != "" {
		if action := scene.actions[event.action]; action != nil {
			action(p)
		}
	}
	if event.line != nil {
		s.line(scene, event.line)
	}
	if event.done {
		s.finish(scene, false)
		if scene.done != nil {
			scene.done(p)
		}
	}
}

func (s *vtScenes) enter(scene *vtPlaying, enter *vtSceneEnter) {
	p := scene.player
	s.sendSceneVars(p, true)
	s.factory.Controls(p, true, true)
	at := enter.player
	exit := s.sceneExit(scene)
	opened := s.factory.Open(p, "vale-totems-"+scene.name, nil, SceneRules{},
		OpenOptions{
			Instance: &SceneInstance{
				SourceChunkX: vtSceneSourceChunkX,
				SourceChunkY: vtSceneSourceChunkY,
				Size:         vtSceneSizeChunks,
			},
			At:   &at,
			Exit: &exit,
		})
	_ = opened
	if enter.face != nil {
		s.factory.Face(p, *enter.face)
	}
	s.factory.HideTabs(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(vtSceneSongID, protocol.SongFadeDefaults))
	}
	s.quest.rt.emitEvent("audio:play-song",
		map[string]any{"player": p, "trackId": vtSceneSongID})
}

// The real tile a logout inside the copy returns to:
// the scene's exit event tile.
func (s *vtScenes) sceneExit(scene *vtPlaying) game.Location {
	for _, segment := range scene.segments {
		for _, event := range segment {
			if event.exit != nil {
				return game.Location{X: event.exit.player.X, Y: event.exit.player.Y, Z: 0}
			}
		}
	}
	return scene.player.Location()
}

// Back on the real map; the scene stays "playing"
// until its last event (the fade in).
func (s *vtScenes) exit(scene *vtPlaying, exit *vtSceneEnter) {
	scene.exitTile = exit
	s.leaveInstance(scene, false)
}

func (s *vtScenes) leaveInstance(scene *vtPlaying, logout bool) {
	p := scene.player
	for key := range scene.actors {
		s.removeActor(scene, key)
	}
	hadInstance := s.factory.Get(p) != nil
	if hadInstance {
		scene.leaving = true
		s.factory.End(p, logout)
		scene.leaving = false
	}
	exit := scene.exitTile
	if exit == nil {
		for _, segment := range scene.segments {
			for _, event := range segment {
				if event.exit != nil {
					exit = event.exit
				}
			}
		}
	}
	if exit != nil && (hadInstance || logout) {
		at := game.Location{X: exit.player.X, Y: exit.player.Y, Z: 0}
		if logout {
			p.SetLocation(at)
		} else {
			p81Move(p, at)
		}
		if exit.face != nil && !logout {
			face := game.Location{X: exit.face.X, Y: exit.face.Y, Z: 0}
			p.SetPositionToFace(&face)
		}
	}
	s.restore(scene, logout)
}

func (s *vtScenes) restore(scene *vtPlaying, logout bool) {
	if scene.restored {
		return
	}
	scene.restored = true
	p := scene.player
	s.sendSceneVars(p, false)
	// Live clears cutscene_status, minimap_state and
	// the hidden ops on the exit tick too; the player
	// stays locked until the scene's last fade-in.
	s.factory.Controls(p, false, false)
	if logout {
		return
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
	}
	s.factory.RestoreTabs(p)
	if sender := sceneSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}

func (s *vtScenes) finish(scene *vtPlaying, logout bool) {
	p := scene.player
	if s.current(p) != scene || scene.leaving {
		return
	}
	if s.factory.Get(p) != nil || logout {
		s.leaveInstance(scene, logout)
	}
	s.mu.Lock()
	delete(s.playing, p)
	s.mu.Unlock()
	s.factory.Cancel(p)
	s.factory.Controls(p, false, false)
	if !logout {
		if sender := sceneSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
	}
}

// The factory ended the scene under us (the owner
// left the copy, a logout): finish the bookkeeping
// the same way, without re-entering the factory.
func (s *vtScenes) sceneEnded(p *game.Player, opened *Scene, logout bool) {
	scene := s.current(p)
	if scene == nil || scene.leaving {
		return
	}
	// Actors and the copy are already gone; the exit
	// tile and restore still apply.
	scene.actors = map[string]*game.NPC{}
	s.leaveInstance(scene, logout)
	s.mu.Lock()
	delete(s.playing, p)
	s.mu.Unlock()
	s.factory.Cancel(p)
}

// Ends a running scene now (a logout before its area
// does it).
func (s *vtScenes) end(p *game.Player, logout bool) {
	if scene := s.current(p); scene != nil {
		s.finish(scene, logout)
	}
}

func (s *vtScenes) addActor(scene *vtPlaying, actor *vtSceneActor) {
	s.removeActor(scene, actor.key)
	opened := s.factory.Get(scene.player)
	if opened == nil {
		return
	}
	npc := s.factory.Actor(opened, actor.id, actor.at, actor.face)
	if npc == nil {
		return
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(actor.wander)
	}
	scene.actors[actor.key] = npc
}

func (s *vtScenes) removeActor(scene *vtPlaying, key string) {
	npc := scene.actors[key]
	delete(scene.actors, key)
	if npc != nil && npc.IsRegistered() {
		s.factory.RemoveActor(s.factory.Get(scene.player), npc)
	}
}

// Walks a mobile along the path's corners, a tile a
// tick. The player's own lock lifts for it.
func (s *vtScenes) walk(scene *vtPlaying, who string, path []SourceTile) {
	mobile := s.who(scene, who)
	if mobile == nil || len(path) == 0 {
		return
	}
	queue := mobile.MovementQueue()
	if queue == nil {
		return
	}
	isPlayer := who == "player"
	if isPlayer {
		queue.SetBlockMovement(false)
	}
	queue.Reset(true)
	for _, corner := range path {
		s.factory.Walk(mobile, corner)
	}
	// The movement coordinator walks an NPC off its
	// home straight back: home is the path's end.
	if !isPlayer {
		if npc, ok := mobile.(*game.NPC); ok {
			npc.SetSpawnPosition(s.tile(scene, path[len(path)-1]))
		}
		return
	}
	steps := queue.Size()
	s.later(scene, max(1, steps+1), func() {
		if queue := scene.player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(true)
		}
	})
}

func (s *vtScenes) glide(scene *vtPlaying, event vtSceneEvent) {
	p := scene.player
	sender, ok := p.Session.(interface {
		SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	})
	if !ok || p.Session == nil {
		return
	}
	to := s.tile(scene, *event.glideTo)
	sender.SendCameraMoveTo(to.X, to.Y, event.glideHeight, protocol.CameraMotion{
		Kind:          protocol.CameraMotionTimed,
		Cycles:        event.glideCycles,
		Easing:        protocol.CameraEasingEaseInOutSine,
		IgnoreTerrain: true,
	})
}

// A line the player continues; the scene's next
// segment starts on that continue.
func (s *vtScenes) line(scene *vtPlaying, line *vtSceneLine) {
	p := scene.player
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	expression := game.DialogueExpression(line.expression)
	if line.speaker == "player" {
		chain.Add(game.NewPlayerDialogue(0, line.text).WithExpression(expression))
	} else {
		chain.Add(game.NewNpcDialogue(0, line.npc, line.text).
			WithSpeakerName(line.name).WithExpression(expression))
	}
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.next(scene)
	})))
	manager.StartDialogues(chain)
}

func (s *vtScenes) next(scene *vtPlaying) {
	if s.current(scene.player) != scene {
		return
	}
	scene.segment++
	if scene.segment < len(scene.segments) {
		s.runSegment(scene)
	}
}

func (s *vtScenes) sendSceneVars(p *game.Player, on bool) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for _, entry := range vtSceneVarbits {
		if id, ok := s.quest.rt.gamevalID("varbit", entry.name); ok {
			value := 0
			if on {
				value = entry.value
			}
			sender.SendVarbit(id, value)
		}
	}
	for _, entry := range vtSceneVarps {
		if id, ok := s.quest.rt.gamevalID("varp", entry.name); ok {
			value := 0
			if on {
				value = entry.value
			}
			sender.SendVarp(id, value)
		}
	}
}

// The three Vale Totems cutscene timelines, transcribed
// from upstream valetotems/data/scenes.json (RSProx
// capture 20261109T224258-5ab63b4, rev 242): the ent
// worshipping the old totem, Ranulph breaking it and
// the ent accepting the rebuilt one, in real-map tiles.
var vtSceneDefs = map[string][][]vtSceneEvent{
	"worship": {
		{
			{tick: 0, fade: "out", hold: true},
			{tick: 2, enter: &vtSceneEnter{player: SourceTile{X: 1366, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 2, actor: &vtSceneActor{key: "ranulph", id: 14582, at: SourceTile{X: 1367, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 2, actor: &vtSceneActor{key: "buffalo", id: 14584, at: SourceTile{X: 1371, Y: 3378}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "jaguar", id: 14585, at: SourceTile{X: 1372, Y: 3376}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "eagle", id: 14586, at: SourceTile{X: 1367, Y: 3378}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "ent", id: 14583, at: SourceTile{X: 1375, Y: 3377}}},
			{tick: 3, cameraTo: &CameraTile{X: 1369, Y: 3366, Height: 570}, cameraLook: &CameraTile{X: 1370, Y: 3375, Height: 569}},
			{tick: 3, walkWho: "ent", walkPath: []SourceTile{SourceTile{X: 1375, Y: 3375}, SourceTile{X: 1372, Y: 3372}, SourceTile{X: 1370, Y: 3372}}},
			{tick: 4, fade: "in"},
			{tick: 10, faceWho: "ent", faceAt: &SourceTile{X: 1370, Y: 3375}},
			{tick: 11, animWho: "ent", animID: 12511, action: "ent-worshipped"},
			{tick: 13, glideTo: &SourceTile{X: 1366, Y: 3361}, glideHeight: 570, glideCycles: 120},
			{tick: 14, walkWho: "ent", walkPath: []SourceTile{SourceTile{X: 1368, Y: 3370}, SourceTile{X: 1368, Y: 3366}, SourceTile{X: 1366, Y: 3364}}},
			{tick: 20, fade: "out", hold: true},
			{tick: 22, exit: &vtSceneEnter{player: SourceTile{X: 1366, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 24, fade: "in"},
			{tick: 26, closeFade: true, done: true},
		},
	},
	"break": {
		{
			{tick: 0, fade: "out", hold: true},
			{tick: 2, enter: &vtSceneEnter{player: SourceTile{X: 1371, Y: 3370}}},
			{tick: 2, actor: &vtSceneActor{key: "ranulph", id: 14582, at: SourceTile{X: 1370, Y: 3369}, face: &SourceTile{X: 1370, Y: 3370}}},
			{tick: 2, actor: &vtSceneActor{key: "buffalo", id: 14584, at: SourceTile{X: 1371, Y: 3378}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "jaguar", id: 14585, at: SourceTile{X: 1372, Y: 3376}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "eagle", id: 14586, at: SourceTile{X: 1367, Y: 3378}, wander: 2}},
			{tick: 3, cameraTo: &CameraTile{X: 1369, Y: 3366, Height: 540}, cameraLook: &CameraTile{X: 1370, Y: 3375, Height: 539}},
			{tick: 3, walkWho: "player", walkPath: []SourceTile{SourceTile{X: 1371, Y: 3373}}},
			{tick: 3, walkWho: "ranulph", walkPath: []SourceTile{SourceTile{X: 1370, Y: 3373}}},
			{tick: 4, fade: "in"},
			{tick: 6, faceWho: "player", faceAt: &SourceTile{X: 1370, Y: 3375}},
			{tick: 7, faceWho: "ranulph", faceAt: &SourceTile{X: 1370, Y: 3375}},
			{tick: 8, line: &vtSceneLine{speaker: "player", text: "It's a beautiful totem.", expression: 567}},
		},
		{
			{tick: 0, line: &vtSceneLine{speaker: "npc", text: "Indeed! Look at this bit!", expression: 567, npc: 14582, name: "Ranulph"}},
		},
		{
			{tick: 0, hold: true, animWho: "ranulph", animID: 881},
			{tick: 1, mapAnimID: 2369, mapAnimAt: &SourceTile{X: 1370, Y: 3375}, sounds: []int{1739, 7018}, action: "totem-broken"},
			{tick: 6, fade: "out", hold: true},
			{tick: 8, exit: &vtSceneEnter{player: SourceTile{X: 1366, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 10, fade: "in"},
			{tick: 12, closeFade: true, done: true},
		},
	},
	"offering": {
		{
			{tick: 0, fade: "out", hold: true},
			{tick: 2, enter: &vtSceneEnter{player: SourceTile{X: 1366, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 2, actor: &vtSceneActor{key: "ranulph", id: 14582, at: SourceTile{X: 1367, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 2, actor: &vtSceneActor{key: "isadora", id: 14581, at: SourceTile{X: 1368, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 2, actor: &vtSceneActor{key: "buffalo", id: 14584, at: SourceTile{X: 1371, Y: 3378}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "jaguar", id: 14585, at: SourceTile{X: 1372, Y: 3376}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "eagle", id: 14586, at: SourceTile{X: 1367, Y: 3378}, wander: 2}},
			{tick: 2, actor: &vtSceneActor{key: "ent", id: 14583, at: SourceTile{X: 1375, Y: 3377}}},
			{tick: 3, cameraTo: &CameraTile{X: 1369, Y: 3366, Height: 570}, cameraLook: &CameraTile{X: 1370, Y: 3375, Height: 569}},
			{tick: 3, walkWho: "ent", walkPath: []SourceTile{SourceTile{X: 1375, Y: 3375}, SourceTile{X: 1372, Y: 3372}, SourceTile{X: 1370, Y: 3372}}},
			{tick: 4, fade: "in"},
			{tick: 10, faceWho: "ent", faceAt: &SourceTile{X: 1370, Y: 3375}},
			{tick: 11, animWho: "ent", animID: 12511},
			{tick: 13, glideTo: &SourceTile{X: 1366, Y: 3361}, glideHeight: 570, glideCycles: 120},
			{tick: 14, mapAnimID: 3359, mapAnimAt: &SourceTile{X: 1370, Y: 3374}, action: "offerings-left"},
			{tick: 14, walkWho: "ent", walkPath: []SourceTile{SourceTile{X: 1368, Y: 3370}, SourceTile{X: 1368, Y: 3366}, SourceTile{X: 1366, Y: 3364}}},
			{tick: 20, fade: "out", hold: true},
			{tick: 22, exit: &vtSceneEnter{player: SourceTile{X: 1366, Y: 3368}, face: &SourceTile{X: 1370, Y: 3375}}},
			{tick: 24, fade: "in"},
			{tick: 26, closeFade: true, done: true},
		},
	},
}
