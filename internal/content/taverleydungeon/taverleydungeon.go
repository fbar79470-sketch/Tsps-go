// Package taverleydungeon is the Go port of TaverleyDungeon
// (plugins/areas/TaverleyDungeon.plugin.js, 219 lines; Phase 110,
// PHASE110_PLAN.md).
//
// Three pieces: the shared key doors (jail doors need the jail
// key, free exit from inside; the dusty gate needs the dusty key
// both ways), Velrak the explorer's dusty-key hand-out, and the
// suits of armour guarding the Cauldron of Thunder prison door —
// each Open while a suit stands wakes the nearest suit instead of
// opening; the door opens once no suit is left standing.
//
// The dungeon's agility obstacles (pipe, railing, strange floor,
// dragon rocks) were ported with Agility; spawns, drops and the
// entrance ladder are generic. Deviations: Go has no private
// areas, so upstream's instanced-copy suit skip is moot;
// MovementQueue.addFirstStep has no Go form, so the suit's
// step-out queues a checkpoint; SpawnNpc's positional shape
// carries no wander radius, so it is set on the NPC directly.
package taverleydungeon

import (
	"fmt"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// Object ids (ObjectIdentifiers.ts).
	jailDoorID     = 2631 // DOOR_99
	dustyGateID    = 2623 // GATE_57
	prisonDoor4ID  = 2144 // PRISON_DOOR_4
	prisonDoor3ID  = 2143 // PRISON_DOOR_3
	suitObjectID   = 818  // SUIT_OF_ARMOUR_2
	suitNpcID      = 5043 // NpcIdentifiers SUIT_OF_ARMOUR
	velrakNpcID    = 4925 // VELRAK_THE_EXPLORER
	dustyKeyItemID = 1590 // DUSTY_KEY
	jailKeyItemID  = 1591 // JAIL_KEY

	velrakPage       = "Velrak the explorer"
	dustyKeyReceipt  = "sM-0Hv"
	suitAwakensMsg   = "Suddenly the suit of armour comes to life!"
	suitAwakeMinTick = 300
	suitIdleTicks    = 10
	suitWanderRadius = 3
	suitStepOutTicks = 3
)

// keyDoor is one shared key door: its loc, the key it wants, the
// inside tile, and whether leaving from inside is free.
type keyDoor struct {
	objectID int
	keyID    int
	tile     game.Location
	inside   game.Location
	freeExit bool
}

var keyDoors = []keyDoor{
	{jailDoorID, jailKeyItemID, game.Location{X: 2931, Y: 9690, Z: 0}, game.Location{X: 2931, Y: 9689, Z: 0}, true},
	{jailDoorID, jailKeyItemID, game.Location{X: 2931, Y: 9694, Z: 0}, game.Location{X: 2931, Y: 9695, Z: 0}, true},
	{dustyGateID, dustyKeyItemID, game.Location{X: 2924, Y: 9803, Z: 0}, game.Location{X: 2923, Y: 9803, Z: 0}, false},
}

var prisonDoorTiles = []struct {
	objectID int
	tile     game.Location
}{
	{prisonDoor4ID, game.Location{X: 2889, Y: 9830, Z: 0}},
	{prisonDoor3ID, game.Location{X: 2889, Y: 9831, Z: 0}},
}

// suitStand is one suit's stand and the tile in front of it the
// suit steps out to before going for the player.
type suitStand struct {
	tile    game.Location
	stepOut game.Location
}

var suitStands = []suitStand{
	{game.Location{X: 2887, Y: 9829, Z: 0}, game.Location{X: 2887, Y: 9830, Z: 0}},
	{game.Location{X: 2887, Y: 9832, Z: 0}, game.Location{X: 2887, Y: 9831, Z: 0}},
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// spawn/remove/submit default to the Api surfaces; tests
	// inject fakes.
	spawn  func(id int, loc game.Location, owner *game.Player) *game.NPC
	remove func(npc *game.NPC) bool
	submit func(task *game.Task)
	// objectManager defaults to the Api surface; tests inject.
	objectManager func() plugins.ObjectManagerAPI
	// awake maps a stand tile key to its awake suit NPC; the
	// suit loc is gone until the NPC dies or stands down.
	awake map[string]*game.NPC
}

var instance = &shared{awake: map[string]*game.NPC{}}

func tileKey(loc game.Location) string {
	return fmt.Sprintf("%d,%d,%d", loc.X, loc.Y, loc.Z)
}

func (s *shared) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// storedKey asks the steel key ring (KeyAvailability).
func (s *shared) storedKey(p *game.Player, itemID int) bool {
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	s.emitEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

// hasKey is KeyAvailability.hasKey: carried, or stored in a
// carried steel key ring.
func (s *shared) hasKey(p *game.Player, itemID int) bool {
	if p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0 {
		return true
	}
	return s.storedKey(p, itemID)
}

func doorAt(objectID int, loc game.Location) *keyDoor {
	for i := range keyDoors {
		if keyDoors[i].objectID == objectID && keyDoors[i].tile == loc {
			return &keyDoors[i]
		}
	}
	return nil
}

// checkDoorKey is the door:toggle key gate: without the key the
// click is claimed with the locked message; with it (or leaving
// a free-exit door from inside) the generic swing runs.
func (s *shared) checkDoorKey(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	door := doorAt(request.ObjectID, request.Location)
	if door == nil {
		return
	}
	if door.freeExit && request.Player.Location() == door.inside {
		return
	}
	if s.hasKey(request.Player, door.keyID) {
		return
	}
	request.Player.SendMessage("The door is locked.")
	request.Handled = true
}

// useKey is key-on-door: request an Open through the doors
// system and claim the use when it opened.
func (s *shared) useKey(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	door := doorAt(event.ObjectID, event.Location)
	if door == nil || event.ItemID != door.keyID {
		return
	}
	obj := event.Object
	if obj == nil {
		obj = game.NewGameObject(event.ObjectID, event.Location, 0, 0, nil)
	}
	request := &doors.DoorOpenEvent{Player: event.Player, Object: obj}
	s.emitEvent("door:open", request)
	if request.Handled {
		event.Handled = true
	}
}

func isVelrak(npcID int, pages []plugins.NpcDialoguePage) bool {
	if npcID != velrakNpcID {
		return false
	}
	for _, page := range pages {
		if page.Page == velrakPage {
			return true
		}
	}
	return false
}

// answerVelrak answers the dusty-key prose conditions.
func (s *shared) answerVelrak(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !isVelrak(event.NpcID, event.Pages) {
		return nil
	}
	held := s.hasKey(event.Player, dustyKeyItemID)
	var answer bool
	switch event.Text {
	case "Without having a dusty key in the inventory:":
		answer = !held
	case "With a dusty key in the inventory:":
		answer = held
	default:
		return nil
	}
	return &answer
}

// giveDustyKey is the receipt step: hand over one dusty key,
// once, with the item box; already holding/storing one or a full
// inventory ends the dialogue.
func (s *shared) giveDustyKey(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Kind != "message" || event.StepID != dustyKeyReceipt {
		return
	}
	pages := make([]plugins.NpcDialoguePage, 0, len(event.Pages))
	for _, page := range event.Pages {
		pages = append(pages, plugins.NpcDialoguePage{Page: page.Page})
	}
	if !isVelrak(event.NPCID, pages) {
		return
	}
	event.Handled = true
	inventory := event.Player.Inventory()
	if inventory == nil {
		event.End = true
		return
	}
	before := inventory.GetAmount(dustyKeyItemID)
	if before > 0 || s.storedKey(event.Player, dustyKeyItemID) {
		event.End = true
		return
	}
	if inventory.GetFreeSlots() < 1 {
		inventory.Full()
		event.End = true
		return
	}
	inventory.Adds(dustyKeyItemID, 1)
	if inventory.GetAmount(dustyKeyItemID) != before+1 {
		event.End = true
		return
	}
	event.Box = &game.NpcDialogueBox{Items: []int{dustyKeyItemID}}
}

func isPrisonDoor(objectID int, loc game.Location) bool {
	for _, door := range prisonDoorTiles {
		if door.objectID == objectID && door.tile == loc {
			return true
		}
	}
	return false
}

func (s *shared) objects() plugins.ObjectManagerAPI {
	if s.objectManager != nil {
		return s.objectManager()
	}
	if s.api == nil {
		return nil
	}
	return s.api.GetObjectManager()
}

// standingSuit returns the suit loc still standing on a stand,
// or nil when that suit is awake (or the loc is absent).
func (s *shared) standingSuit(tile game.Location) plugins.GameObject {
	if _, awake := s.awake[tileKey(tile)]; awake {
		return nil
	}
	objects := s.objects()
	if objects == nil {
		return nil
	}
	return objects.Get(suitObjectID, tile)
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

func suitHasStoodDown(npc *game.NPC, ticks int) bool {
	if ticks < suitAwakeMinTick || npc.Dying {
		return false
	}
	combat := npc.GetCombat()
	return combat.Target() == nil && combat.TicksSinceAttacked() >= suitIdleTicks
}

// watchSuit puts the suit loc back once its NPC is gone (killed
// or removed), or after it stands down.
func (s *shared) watchSuit(key string, object plugins.GameObject, npc *game.NPC) {
	ticks := 0
	task := game.NewTask(1, func(int64) bool {
		ticks++
		if npc.IsRegistered() && !suitHasStoodDown(npc, ticks) {
			return false
		}
		if npc.IsRegistered() && s.remove != nil {
			s.remove(npc)
		}
		delete(s.awake, key)
		if objects := s.objects(); objects != nil {
			objects.Register(game.NewGameObject(object.ID(), object.Location(), object.Type(), object.Face(), nil), true)
		}
		return true
	})
	task.Name = "taverley-suit:" + key
	s.submitTask(task)
}

// stepOutAndAttack walks the suit out of its alcove, then sends
// it at the player (after at most suitStepOutTicks either way).
func (s *shared) stepOutAndAttack(npc *game.NPC, stand suitStand, player *game.Player) {
	if queue := npc.MovementQueue(); queue != nil {
		queue.AddCheckpoint(stand.stepOut)
	}
	ticks := 0
	task := game.NewTask(1, func(int64) bool {
		if npc.Location() != stand.stepOut {
			ticks++
			if ticks < suitStepOutTicks {
				return false
			}
		}
		if npc.IsRegistered() && player.IsRegistered() {
			npc.GetCombat().Attack(&player.Mobile)
		}
		return true
	})
	task.Key = npc
	s.submitTask(task)
}

// wakeSuit is the prison-door door:toggle claim: while a suit
// stands, Open wakes the nearest one instead of opening.
func (s *shared) wakeSuit(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if !isPrisonDoor(request.ObjectID, request.Location) {
		return
	}
	player := request.Player
	var nearest *suitStand
	var nearestObject plugins.GameObject
	nearestDistance := 0
	for i := range suitStands {
		object := s.standingSuit(suitStands[i].tile)
		if object == nil {
			continue
		}
		distance := player.Location().Distance(object.Location())
		if nearest == nil || distance < nearestDistance {
			nearest = &suitStands[i]
			nearestObject = object
			nearestDistance = distance
		}
	}
	if nearest == nil || s.spawn == nil {
		return
	}
	npc := s.spawn(suitNpcID, nearest.tile, nil)
	if npc == nil {
		return
	}
	request.Handled = true
	npc.SetSkipDefaultRespawn(true)
	if coord := npc.MovementCoordinator(); coord != nil {
		coord.SetRadius(suitWanderRadius)
	}
	if len(s.awake) == 0 {
		player.SendMessage(suitAwakensMsg)
	}
	key := tileKey(nearest.tile)
	s.awake[key] = npc
	if objects := s.objects(); objects != nil {
		objects.Deregister(nearestObject, true)
	}
	s.stepOutAndAttack(npc, *nearest, player)
	s.watchSuit(key, nearestObject, npc)
}

// Plugin is the registered TaverleyDungeon plugin value.
var Plugin = plugins.Plugin{
	Name:        "TaverleyDungeon",
	Description: "Taverley Dungeon's key doors, Velrak's dusty key and the suits of armour that come alive at the Cauldron of Thunder prison door.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		instance.spawn = api.SpawnNpc
		instance.remove = api.RemoveNpc
		api.OnCustomEvent("door:toggle", instance.checkDoorKey)
		api.OnCustomEvent("door:toggle", instance.wakeSuit)
		api.OnItemOnObject(instance.useKey, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
		api.OnNpcDialogueCondition(instance.answerVelrak)
		api.OnCustomEvent(plugins.NpcDialogueActionEventName, instance.giveDustyKey)
	},
}

func init() { plugins.Register(Plugin) }
