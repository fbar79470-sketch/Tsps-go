package quests

import (
	"bytes"
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// QuestScenes tests (phase 78, seam S2): private and
// instance scenes, actors/locs, fade/controls/tabs/
// camera, later/cancel, end order, recovery. Fixtures:
// newTestPlayer / fakeSession from runtime_test.go.

type sceneHarness struct {
	hub     *plugins.Hub
	scenes  *QuestScenes
	tasks   *game.TaskManager
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	ended   []sceneEnd
}

type sceneEnd struct {
	scene  *Scene
	logout bool
}

func newSceneHarness(t *testing.T, options SceneOptions) *sceneHarness {
	t.Helper()
	h := &sceneHarness{tasks: game.NewTaskManager()}
	if options.OnEnd == nil {
		options.OnEnd = func(player *game.Player, scene *Scene, logout bool) {
			h.ended = append(h.ended, sceneEnd{scene, logout})
		}
	}
	plugin := plugins.Plugin{
		Name: "SceneQuest",
		Register: func(api *plugins.Api) {
			h.scenes = NewQuestScenes(api, options)
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(h.tasks)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(sceneObjectManager{h: h})
	h.hub.Load()
	return h
}

type sceneObjectManager struct{ h *sceneHarness }

func (m sceneObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m sceneObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (m sceneObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m sceneObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m sceneObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m sceneObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m sceneObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m sceneObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m sceneObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m sceneObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m sceneObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m sceneObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m sceneObjectManager) RemovePluginObjects() int             { return 0 }
func (m sceneObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func (h *sceneHarness) process(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		h.tasks.Process(cycle)
	}
}

var impBounds = []SceneBounds{{MinX: 3096, MaxX: 3112, MinY: 3152, MaxY: 3176, Z: 2}}

func TestScenePrivateOpenActorLocEnd(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, sess := newTestPlayer("imp")
	player.SetLocation(game.Location{X: 3103, Y: 3163, Z: 2})

	scene := h.scenes.Open(player, "ritual", impBounds, SceneRules{}, OpenOptions{})
	if h.scenes.Get(player) != scene {
		t.Fatal("Get does not return the open scene")
	}
	if player.Area() == nil || scene.Area() == nil || player.Area() != scene.Area().Area {
		t.Fatal("owner not entered into the scene area")
	}
	// Default rules: teleport and aggression refused, no
	// attack opinion, single-combat, pets allowed.
	if allowed := scene.Area().CanTeleport(player, 0, nil); allowed == nil || *allowed {
		t.Errorf("CanTeleport = %v, want false answer", allowed)
	}
	if allowed := scene.Area().NpcAggression(player, nil); allowed == nil || *allowed {
		t.Errorf("NpcAggression = %v, want false answer", allowed)
	}
	if opinion := scene.Area().CanAttack(player, player, nil); opinion != nil {
		t.Errorf("CanAttack = %v, want nil (no opinion)", *opinion)
	}
	if scene.Area().IsMulti() || !scene.AllowSummonPet() {
		t.Error("multi/pet defaults wrong")
	}

	face := SourceTile{X: 3103, Y: 3162, Z: 2}
	actor := h.scenes.Actor(scene, 707, SourceTile{X: 3103, Y: 3163, Z: 2}, &face)
	if actor == nil || len(scene.Actors) != 1 {
		t.Fatal("actor not spawned into the scene")
	}
	if actor.Location() != (game.Location{X: 3103, Y: 3163, Z: 2}) {
		t.Errorf("actor at %v, want the source tile (private scene)", actor.Location())
	}
	if actor.Area() != scene.Area().Area {
		t.Error("actor not added to the scene area")
	}

	flags := 0x105
	loc := h.scenes.Loc(scene, SceneLoc{ID: 1234, Tile: SourceTile{X: 3104, Y: 3163, Z: 2}}, &flags)
	if loc.Type() != 10 {
		t.Errorf("loc type = %d, want TS default 10", loc.Type())
	}
	if got, ok := loc.OpFlags(); !ok || got != flags {
		t.Errorf("loc opFlags = %d/%v, want %d/true", got, ok, flags)
	}
	if len(h.objects) != 1 || h.objects[0] != plugins.GameObject(loc) {
		t.Error("loc not registered with the object manager")
	}

	// Scene-keyed later dies with the scene; player-keyed
	// survives the end (upstream key split).
	sceneLater, playerLater := false, false
	h.scenes.Later(scene, 1, func() { sceneLater = true })
	h.scenes.Later(player, 1, func() { playerLater = true })

	h.scenes.End(player, false)
	if h.scenes.Get(player) != nil {
		t.Fatal("scene still current after End")
	}
	if len(h.removed) != 1 || h.removed[0] != actor {
		t.Error("actor not removed at End")
	}
	// Private-scene loc removal is sent to the owner.
	wantDel := protocol.EncodeLocDel(3104, 3163, 2, 10, 0)
	found := false
	for _, packet := range sess.packets {
		if bytes.Equal(packet, wantDel) {
			found = true
		}
	}
	if !found {
		t.Error("loc removal packet not sent at End")
	}
	if sess.cameraResets != 1 {
		t.Errorf("camera resets = %d, want 1", sess.cameraResets)
	}
	if len(h.ended) != 1 || h.ended[0].scene != scene || h.ended[0].logout {
		t.Fatalf("ended = %+v, want one non-logout end", h.ended)
	}
	h.process(3)
	if sceneLater {
		t.Error("scene-keyed later ran after End")
	}
	if !playerLater {
		t.Error("player-keyed later did not survive End")
	}
	// End with no scene is a no-op.
	h.scenes.End(player, false)
	if len(h.ended) != 1 {
		t.Error("second End fired OnEnd again")
	}
}

func TestSceneInstanceTranslationAndWalkOut(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{RecoveryAttribute: "test:scene-exit"})
	player, _ := newTestPlayer("goblin")
	exit := game.Location{X: 2956, Y: 3510, Z: 0}
	at := SourceTile{X: 2956, Y: 3510, Z: 0}
	bounds := []SceneBounds{{MinX: 2944, MaxX: 2968, MinY: 3496, MaxY: 3520, Z: 0}}
	scene := h.scenes.Open(player, "fitting", bounds, SceneRules{
		CanAttack: func(attacker, target game.AreaActor, method any) *bool {
			no := false
			return &no
		},
	}, OpenOptions{
		Instance: &SceneInstance{SourceChunkX: 368, SourceChunkY: 437, Size: 13},
		At:       &at,
		Exit:     &exit,
	})
	if scene.Instance() == nil {
		t.Fatal("instance scene has no copy")
	}
	// Placed inside the copy; source tile reads back.
	if !scene.Instance().Contains(player.Location()) {
		t.Fatalf("player at %v, want inside the copy", player.Location())
	}
	if got := h.scenes.ToSource(player, player.Location()); got != exit {
		t.Errorf("ToSource = %v, want %v", got, exit)
	}
	// Recovery attribute holds the exit while it plays.
	if got, ok := parseSceneExit(player.GetAttribute("test:scene-exit")); !ok || got != exit {
		t.Errorf("recovery attribute = %v, want exit %v", player.GetAttribute("test:scene-exit"), exit)
	}
	// Actor/loc/camera tiles translate into the copy.
	actor := h.scenes.Actor(scene, 100, SourceTile{X: 2958, Y: 3512, Z: 0}, nil)
	if !scene.Instance().Contains(actor.Location()) {
		t.Errorf("actor at %v, want inside the copy", actor.Location())
	}
	if got := h.scenes.ToSource(actor, actor.Location()); got != (game.Location{X: 2958, Y: 3512, Z: 0}) {
		t.Errorf("actor source = %v, want 2958,3512,0", got)
	}

	// Walking out of the playable bounds ends the scene
	// after a tick, landing on the matching real tile.
	outside := h.scenes.TileFor(scene, SourceTile{X: 2970, Y: 3510, Z: 0})
	player.SetLocation(outside)
	scene.Area().Process(player)
	if h.scenes.Get(player) == nil {
		t.Fatal("scene ended before the leaving tick")
	}
	h.process(3)
	if h.scenes.Get(player) != nil {
		t.Fatal("scene still current after walking out")
	}
	if player.Location() != (game.Location{X: 2970, Y: 3510, Z: 0}) {
		t.Errorf("player at %v, want the real tile 2970,3510,0", player.Location())
	}
	if player.GetAttribute("test:scene-exit") != nil {
		t.Error("recovery attribute not cleared at End")
	}
	if len(h.ended) != 1 || h.ended[0].logout {
		t.Fatalf("ended = %+v, want one non-logout end", h.ended)
	}
}

func TestSceneInstanceLogoutAndRecovery(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{RecoveryAttribute: "test:scene-exit"})
	player, _ := newTestPlayer("goblin")
	exit := game.Location{X: 2956, Y: 3510, Z: 0}
	at := SourceTile{X: 2956, Y: 3510, Z: 0}
	open := func() *Scene {
		return h.scenes.Open(player, "fitting",
			[]SceneBounds{{MinX: 2944, MaxX: 2968, MinY: 3496, MaxY: 3520, Z: 0}},
			SceneRules{}, OpenOptions{
				Instance: &SceneInstance{SourceChunkX: 368, SourceChunkY: 437},
				At:       &at, Exit: &exit,
			})
	}
	scene := open()
	// Grave location rewrites to the exit inside a copy.
	request := &GraveLocationRequest{Player: player, Tile: player.Location()}
	h.hub.EmitCustomEvent(graveLocationEventName, request)
	if request.Tile != exit {
		t.Errorf("grave tile = %v, want exit %v", request.Tile, exit)
	}
	// Logout end saves at the exit.
	h.scenes.End(player, true)
	if player.Location() != exit {
		t.Errorf("logout location = %v, want exit %v", player.Location(), exit)
	}
	if len(h.ended) != 1 || !h.ended[0].logout {
		t.Fatalf("ended = %+v, want one logout end", h.ended)
	}
	_ = scene

	// A save left inside a copy recovers at login: the
	// attribute as a JSON round-trip leaves it.
	player.SetLocation(game.Location{X: 100, Y: 100, Z: 0})
	player.SetAttribute("test:scene-exit", []any{float64(2956), float64(3510), float64(0)})
	h.hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: player, Username: player.Username})
	if player.Location() != exit {
		t.Errorf("recovered location = %v, want exit %v", player.Location(), exit)
	}
	if player.GetAttribute("test:scene-exit") != nil {
		t.Error("recovery attribute not cleared by recover")
	}
}

func TestSceneInstanceWithoutExitPanics(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, _ := newTestPlayer("goblin")
	defer func() {
		if recover() == nil {
			t.Fatal("instance without exit did not panic")
		}
	}()
	h.scenes.Open(player, "fitting", impBounds, SceneRules{}, OpenOptions{
		Instance: &SceneInstance{SourceChunkX: 368, SourceChunkY: 437},
	})
}

func TestSceneFadeControlsTabsCamera(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, sess := newTestPlayer("goblin")

	h.scenes.FadeWith(player, true, 25, 255)
	if len(sess.mounts) != 1 {
		t.Fatalf("mounts = %d, want 1", len(sess.mounts))
	}
	mount := sess.mounts[0]
	if mount.target != sceneFadeUID || mount.group != sceneFadeInterface || mount.typ != 1 {
		t.Errorf("fade mount = %d/%d/%d, want fade uid/174/1", mount.target, mount.group, mount.typ)
	}
	if len(mount.options.PostScripts) != 1 || mount.options.PostScripts[0].ScriptID != sceneFadeScript {
		t.Fatalf("fade postScripts = %+v, want script 948", mount.options.PostScripts)
	}
	// Fade in closes that mount after 3 ticks.
	h.scenes.Fade(player, false)
	h.process(5)
	if len(sess.closedMounts) != 1 || sess.closedMounts[0] != sess.mounts[1].mount {
		t.Error("fade-in mount not closed after 3 ticks")
	}
	h.scenes.CloseFade(player)
	if len(sess.closedSubs) != 1 || sess.closedSubs[0] != sceneFadeUID {
		t.Error("CloseFade did not close the fade uid")
	}

	h.scenes.Controls(player, true, true)
	if !player.MovementQueue().IsMovementBlocked() {
		t.Error("controls(true) did not block movement")
	}
	if sess.varbitStat[minimapStateVarbit] != minimapOff ||
		sess.varbitStat[cutsceneStatusVarbit] != 1 ||
		sess.varbitStat[gravestoneHideVarbit] != 1 {
		t.Errorf("cutscene varbits = %v, want minimap 2, cutscene 1, hide 1", sess.varbitStat)
	}
	hideNpc := protocol.EncodeHideNpcOps(true)
	found := false
	for _, packet := range sess.packets {
		if bytes.Equal(packet, hideNpc) {
			found = true
		}
	}
	if !found {
		t.Error("hide-npc-ops packet not sent")
	}
	h.scenes.Controls(player, false, false)
	if player.MovementQueue().IsMovementBlocked() {
		t.Error("controls(false) did not unblock movement")
	}
	if sess.varbitStat[minimapStateVarbit] != 0 || sess.varbitStat[cutsceneStatusVarbit] != 0 {
		t.Errorf("released varbits = %v, want zeros", sess.varbitStat)
	}

	h.scenes.HideTabs(player)
	if len(sess.closedSubs) != 1+2+len(sceneTabs) {
		t.Fatalf("closed subs = %d, want fade + combat/magic + %d tabs", len(sess.closedSubs), len(sceneTabs))
	}
	h.scenes.RestoreTabs(player)
	// Combat, magic, then the seven tabs, each with setup.
	if len(sess.tabInterfaces) != 2+len(sceneTabs) || len(sess.tabSetups) != 2+len(sceneTabs) {
		t.Fatalf("tab restores = %d mounts / %d setups", len(sess.tabInterfaces), len(sess.tabSetups))
	}
	if sess.tabInterfaces[0].tab != 0 || sess.tabInterfaces[0].group != sceneCombatTabGroup {
		t.Errorf("first restore = %+v, want combat tab", sess.tabInterfaces[0])
	}
	if sess.tabInterfaces[1].tab != 6 {
		t.Errorf("second restore = %+v, want magic tab", sess.tabInterfaces[1])
	}

	h.scenes.Camera(player, CameraTile{X: 2956, Y: 3510, Height: 400},
		CameraTile{X: 2958, Y: 3512, Height: 300}, CameraRates{Rate: 232, Rate2: 232})
	if len(sess.cameraMoves) != 1 || sess.cameraMoves[0].x != 2956 || sess.cameraMoves[0].height != 400 {
		t.Errorf("camera moves = %+v", sess.cameraMoves)
	}
	if len(sess.cameraLooks) != 1 || sess.cameraLooks[0].x != 2958 || sess.cameraLooks[0].height != 300 {
		t.Errorf("camera looks = %+v", sess.cameraLooks)
	}
}

func TestSceneWalkFaceHoldChatOpen(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, _ := newTestPlayer("imp")
	player.SetLocation(game.Location{X: 3103, Y: 3163, Z: 2})
	scene := h.scenes.Open(player, "ritual", impBounds, SceneRules{}, OpenOptions{})
	actor := h.scenes.Actor(scene, 707, SourceTile{X: 3103, Y: 3163, Z: 2}, nil)

	h.scenes.Walk(actor, SourceTile{X: 3105, Y: 3165, Z: 2})
	dest, ok := actor.MovementQueue().GetDestination()
	if !ok || dest != (game.Location{X: 3105, Y: 3165, Z: 2}) {
		t.Errorf("walk destination = %v/%v, want 3105,3165,2", dest, ok)
	}
	if points := actor.MovementQueue().Points(); len(points) != 2 {
		t.Errorf("walk points = %v, want 2 Chebyshev steps", points)
	}

	h.scenes.Face(player, SourceTile{X: 3104, Y: 3163, Z: 0})
	h.scenes.Place(player, SourceTile{X: 3100, Y: 3160, Z: 2})
	if player.Location() != (game.Location{X: 3100, Y: 3160, Z: 2}) {
		t.Errorf("placed at %v", player.Location())
	}

	if h.scenes.ChatOpen(player) {
		t.Error("chat open with nothing up")
	}
	h.scenes.Hold(player)
	if !h.scenes.ChatOpen(player) {
		t.Error("hold did not open the chatbox")
	}
	h.scenes.End(player, false)
}

func TestSceneLaterCancelAndReopen(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, _ := newTestPlayer("imp")
	player.SetLocation(game.Location{X: 3103, Y: 3163, Z: 2})

	ran := false
	h.scenes.Later(player, 1, func() { ran = true })
	h.scenes.Cancel(player)
	h.process(3)
	if ran {
		t.Error("cancelled player-keyed later ran")
	}

	// Opening a second scene ends the first.
	first := h.scenes.Open(player, "one", impBounds, SceneRules{}, OpenOptions{})
	second := h.scenes.Open(player, "two", impBounds, SceneRules{}, OpenOptions{})
	if h.scenes.Get(player) != second {
		t.Fatal("second scene not current")
	}
	if len(h.ended) != 1 || h.ended[0].scene != first {
		t.Fatalf("ended = %+v, want the first scene ended by reopen", h.ended)
	}
	h.scenes.End(player, false)
}

func TestSceneWalkOutPrivateAreaEnds(t *testing.T) {
	h := newSceneHarness(t, SceneOptions{})
	player, _ := newTestPlayer("imp")
	player.SetLocation(game.Location{X: 3103, Y: 3163, Z: 2})
	scene := h.scenes.Open(player, "ritual", impBounds, SceneRules{}, OpenOptions{})
	// The area manager leaves the owner when they step off
	// the bounds; postLeave ends the scene.
	scene.Area().Leave(player, false)
	if h.scenes.Get(player) != nil {
		t.Fatal("scene still current after leaving the area")
	}
	if len(h.ended) != 1 || h.ended[0].scene != scene {
		t.Fatalf("ended = %+v, want the scene ended by postLeave", h.ended)
	}
}
