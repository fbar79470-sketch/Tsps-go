// Package edgevilledungeon is the Go port of EdgevilleDungeon
// (plugins/areas/EdgevilleDungeon.plugin.js + edgevilledungeon/
// {BrassKeyDoor,Common,Diary} + data/edgeville-dungeon.json,
// 189 lines; Phase 119, PHASE119_PLAN.md). Data transcribed.
//
// The brass key door of the shed west of the Cooks' Guild:
// locked without a brass key (carried or on a steel key ring);
// with one (kept) it unlocks, swaps to an invisible wall plus
// the open leaf a tick later, steps the player through, and
// shuts two ticks after that. The Diary unit's obstacle-pipe
// and Vannaka tasks were folded into achievementdiaries in
// earlier phases; the Earth warrior Wilderness task rides here.
// Obor's and Bryophyta's lairs are GiantLairs (Phase 104).
package edgevilledungeon

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	doorID          = 1804
	brassKeyID      = 983
	invisibleWallID = 38848
	openDoorID      = 1539
	doorFace        = 3
	openDoorFace    = 0
	unlockSound     = 2402
	openSound       = 62
	shutTicks       = 2

	lockedMsg        = "The door is locked."
	unlockMsg        = "You unlock the door."
	keyringUnlock    = "You use your keyring to unlock the door."
	earthWarrior     = "Earth warrior"
	earthWarriorMin  = 3100
	earthWarriorMax  = 3140
	earthWarriorMinY = 9970
	earthWarriorMaxY = 10010
)

var (
	doorTile     = game.Location{X: 3115, Y: 3450, Z: 0}
	outsideTile  = game.Location{X: 3115, Y: 3449, Z: 0}
	insideTile   = game.Location{X: 3115, Y: 3450, Z: 0}
	openDoorTile = game.Location{X: 3115, Y: 3449, Z: 0}
)

// diaryTaskEvent is the diary:task payload (struct form the
// achievementdiaries answerer reads).
type diaryTaskEvent struct {
	Player    *game.Player
	Diary     string
	Task      string
	Completed bool
}

type sender interface {
	SendSound(soundID, volume, delay int)
}

func senderOf(player *game.Player) sender {
	if player == nil || player.Session == nil {
		return nil
	}
	s, _ := player.Session.(sender)
	return s
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// injectable for tests; nil defaults to the Api/agility
	// surfaces.
	objects func() plugins.ObjectManagerAPI
	submit  func(task *game.Task)
	run     func(player *game.Player, steps []agility.ObstacleStep)
	busy    func(player *game.Player) bool
}

var instance = &shared{}

func (s *shared) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *shared) objectManager() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects()
	}
	if s.api == nil {
		return nil
	}
	return s.api.GetObjectManager()
}

func (s *shared) submitTask(task *game.Task) {
	if s.submit != nil {
		s.submit(task)
		return
	}
	if s.api != nil {
		if manager := s.api.GetTaskManager(); manager != nil {
			manager.Schedule(task)
		}
	}
}

func (s *shared) isBusy(player *game.Player) bool {
	if s.busy != nil {
		return s.busy(player)
	}
	return agility.IsBusy(player)
}

// hasKey is KeyAvailability.hasKey: carried, or stored in a
// carried steel key ring.
func (s *shared) hasKey(player *game.Player) bool {
	if player.Inventory() != nil && player.Inventory().GetAmount(brassKeyID) > 0 {
		return true
	}
	request := map[string]any{"player": player, "itemId": brassKeyID, "available": false}
	s.emitEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

// swapOpen replaces the closed door with the invisible wall and
// the open leaf, plays the open sound, and schedules the shut.
func (s *shared) swapOpen(player *game.Player) {
	if objects := s.objectManager(); objects != nil {
		objects.Deregister(game.NewGameObject(doorID, doorTile, 0, doorFace, nil), true)
		wall := game.NewGameObject(invisibleWallID, doorTile, 0, doorFace, nil)
		opened := game.NewGameObject(openDoorID, openDoorTile, 0, openDoorFace, nil)
		objects.Register(wall, true)
		objects.Register(opened, true)
		s.submitTask(game.NewTask(shutTicks, func(int64) bool {
			if objects := s.objectManager(); objects != nil {
				objects.Deregister(opened, true)
				objects.Deregister(wall, true)
				objects.Register(game.NewGameObject(doorID, doorTile, 0, doorFace, nil), true)
			}
			return true
		}))
	}
	if snd := senderOf(player); snd != nil {
		snd.SendSound(openSound, 1, 0)
	}
}

// openDoor claims Open on the brass key door before generic
// Doors, exactly as upstream's areas-before-objects ordering.
func (s *shared) openDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Option != "open" {
		return
	}
	objectID := event.ObjectID
	if objectID == 0 && event.Object != nil {
		objectID = event.Object.ID()
	}
	if objectID != doorID || event.Location != doorTile {
		return
	}
	event.Handled = true
	player := event.Player
	if s.isBusy(player) {
		return
	}
	if !s.hasKey(player) {
		player.SendMessage(lockedMsg)
		return
	}
	to := insideTile
	if player.Location() == insideTile {
		to = outsideTile
	}
	if player.Inventory() == nil || player.Inventory().GetAmount(brassKeyID) == 0 {
		player.SendMessage(keyringUnlock)
	} else {
		player.SendMessage(unlockMsg)
	}
	if snd := senderOf(player); snd != nil {
		snd.SendSound(unlockSound, 1, 0)
	}
	steps := []agility.ObstacleStep{
		agility.WaitStep(1),
		agility.RunStep(func(p *game.Player) { s.swapOpen(p) }),
		agility.WalkStep(to),
	}
	if s.run != nil {
		s.run(player, steps)
		return
	}
	agility.RunObstacle(player, nil, steps, false)
}

// npcKilled is the Wilderness easy diary task: an Earth warrior
// in the dungeon's Wilderness part.
func (s *shared) npcKilled(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	definition := event.NPC.Definition()
	named, ok := definition.(interface{ Name() string })
	if !ok || named.Name() != earthWarrior {
		return
	}
	at := event.NPC.Location()
	if at.X < earthWarriorMin || at.X > earthWarriorMax ||
		at.Y < earthWarriorMinY || at.Y > earthWarriorMaxY {
		return
	}
	s.emitEvent("diary:task", &diaryTaskEvent{
		Player: event.Killer,
		Diary:  "wilderness",
		Task:   "kill-an-earth-warrior-in-the-wilderness-beneath",
	})
}

// Plugin is the registered EdgevilleDungeon plugin value.
var Plugin = plugins.Plugin{
	Name:        "EdgevilleDungeon",
	Description: "Edgeville Dungeon's brass key door and its achievement diary tasks.",
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnBeforeObjectInteraction(instance.openDoor)
		api.OnNpcDeath(instance.npcKilled)
	},
}

func init() { plugins.Register(Plugin) }
