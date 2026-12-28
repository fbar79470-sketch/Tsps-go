package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Shared helpers for the phase-81 quests (Tree Gnome
// Village, The Grand Tree, Monkey Madness I): the sender
// surface, inventory/attribute shorthands, task scheduling
// and the walk/teleport forms their TS originals use.

type p81Sender interface {
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendGraphic(id, height, delay, x, y, level int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendChatboxInterface(id int, unclamp bool)
	SendSound(soundID, volume, delay int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendTabInterface(tabID, interfaceID int)
	SendPacket(packet []byte)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendTypedGameMessage(chatType int, message, from string)
}

func p81SenderOf(p *game.Player) p81Sender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(p81Sender)
	return sender
}

func p81Has(p *game.Player, itemID, amount int) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().GetAmount(itemID) >= amount
}

func p81Give(p *game.Player, itemID, amount int) {
	if p != nil && p.Inventory() != nil {
		p.Inventory().Adds(itemID, amount)
	}
}

// p81Grant adds one if the player does not already carry it
// (the TS grant/addSeal shape).
func p81Grant(p *game.Player, itemID int) {
	if !p81Has(p, itemID, 1) {
		p81Give(p, itemID, 1)
	}
}

func p81Delete(p *game.Player, itemID, amount int) {
	if p != nil && p.Inventory() != nil {
		p.Inventory().DeleteNumber(itemID, amount)
	}
}

func p81FreeSlots(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetFreeSlots()
}

func p81Attr(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	return attrInt(p.GetAttribute(key))
}

func p81Flag(p *game.Player, key string) bool {
	return p != nil && p.GetAttribute(key) == true
}

func p81SetFlag(p *game.Player, key string, value bool) {
	if p != nil {
		p.SetAttribute(key, value)
	}
}

// p81Later schedules fn after ticks on the runtime task
// manager, keyed by key (a player token cancels with the
// quest's cleanup where it installs one).
func (rt *runtime) p81Later(key any, ticks int, fn func()) {
	tasks := rt.taskManager()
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

// p81Every schedules a repeating 1-tick task; fn returns
// false to stop (the TS Task.execute/stop shape).
func (rt *runtime) p81Every(key any, fn func() bool) {
	tasks := rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		return !fn()
	})
	task.Key = key
	tasks.Schedule(task)
}

func (rt *runtime) p81Cancel(key any) {
	if tasks := rt.taskManager(); tasks != nil {
		tasks.CancelTasks(key)
	}
}

// p81Move is player.moveTo (a teleport-style placement).
func p81Move(p *game.Player, to game.Location) {
	if p != nil {
		game.MovePlayerTo(p, to)
	}
}

// p81WalkTo queues a walk to a tile, running onArrive when
// the queue empties there (movementQueue.walkToTile with a
// callback). With no queue the callback runs at once.
func p81WalkTo(p *game.Player, to game.Location, onArrive func()) {
	if p == nil {
		return
	}
	queue := p.MovementQueue()
	if queue == nil {
		if onArrive != nil {
			onArrive()
		}
		return
	}
	queue.WalkToTile(to, onArrive, nil, false, 0)
}

// p81SpawnOwner spawns an owner-only NPC with no wander
// (api.spawnNpc {owner, ownerOnly: true, wanderRadius: 0}).
func p81SpawnOwner(api *plugins.Api, id int, loc game.Location, owner *game.Player) *game.NPC {
	if api == nil {
		return nil
	}
	npc := api.SpawnNpc(id, loc, owner)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
	}
	return npc
}

// p81OptionOf reads a clicked option from an object event:
// the event's own option, else the definition's interaction
// at the click index, lower-cased (the TS optionOf shape).
func p81OptionOf(event *plugins.ObjectInteractionEvent) string {
	if event == nil {
		return ""
	}
	if event.HasOption && event.Option != "" {
		return strings.ToLower(event.Option)
	}
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			return strings.ToLower(interactions[event.ClickType-1])
		}
	}
	return ""
}

// p81NpcOptionOf is p81OptionOf for NPC interactions.
func p81NpcOptionOf(event *plugins.NpcInteractionEvent) string {
	if event == nil {
		return ""
	}
	if event.Action != "" {
		return event.Action
	}
	if event.ClickType >= 1 && event.ClickType <= len(event.Actions) {
		return event.Actions[event.ClickType-1]
	}
	return ""
}

// p81RandInt is Math.floor(Math.random() * n).
func p81RandInt(n int) int {
	if n <= 0 {
		return 0
	}
	return rand.IntN(n)
}

// p81Answer is a condition answer.
func p81Answer(value bool) *bool { return &value }

// p81Variant is a bare variant answer on the quest page.
func p81Variant(page, variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, variant)
}

// p81Drop drops an item at a tile for the player through
// the ground-item hook (forceAdd overflow / remains).
func p81Drop(p *game.Player, itemID, amount int, at game.Location) {
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount), at, p)
	}
}

// p81GiveOrDrop is giveItem: inventory if room (and not
// already carried), else the floor under the player.
func p81GiveOrDrop(p *game.Player, itemID int) {
	if p81Has(p, itemID, 1) {
		return
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p81Drop(p, itemID, 1, p.Location())
		return
	}
	p81Give(p, itemID, 1)
}
