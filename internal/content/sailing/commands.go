// Commands.Sailing.js: the developer commands for testing
// sailing until boats can be bought (and the Pandemonium quest
// hands out the first raft).
//
// Ported here: ::raft, ::skiff and ::sloop (moor a new boat at
// The Pandemonium, with a random name), ::pandemonium
// (teleport to The Pandemonium's gangplank landing), ::boatinfo
// (show your boats and where you're aboard), ::sailmode and
// ::heading (set the aboard boat's sails mode and helm
// heading).
//
// NOT STARTED: ::sailingtools, ::boatmats and ::maxboat (they
// need the cargo tools, boat parts and facilities modules).
package sailing

import (
	"strconv"
	"strings"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// BOAT_DOCK is where the give commands moor a boat
// (Commands.Sailing.js BOAT_DOCK).
const boatDock = "the_pandemonium"

// registerCommands registers the sailing commands, all
// DEVELOPER (Commands.Sailing.js register). The handlers
// capture the Api they registered with: the game's command
// registry dispatches with only the event, so the Sailing
// runtime and TaskManager reach them through the captured
// Core (Core.Sailing).
func registerCommands(api *plugins.Api) {
	api.RegisterCommand("raft", giveBoatCommand(api, "raft"), game.RightsDeveloper, "Moor a new raft at The Pandemonium")
	api.RegisterCommand("skiff", giveBoatCommand(api, "skiff"), game.RightsDeveloper, "Moor a new skiff at The Pandemonium")
	api.RegisterCommand("sloop", giveBoatCommand(api, "sloop"), game.RightsDeveloper, "Moor a new sloop at The Pandemonium")
	api.RegisterCommand("pandemonium", toPandemonium(api), game.RightsDeveloper, "Teleport to The Pandemonium")
	api.RegisterCommand("boatinfo", boatInfo(api), game.RightsDeveloper, "Show your boats and sailing state")
	api.RegisterCommand("sailmode", sailMode(api), game.RightsDeveloper, "Set boat movement mode")
	api.RegisterCommand("heading", headingCmd(api), game.RightsDeveloper, "Set boat heading")
}

// giveBoatOfType moors a new boat of type for the player at
// The Pandemonium, with a random name (Commands.Sailing.js
// giveBoatOfType).
func giveBoatOfType(api *plugins.Api, player *game.Player, boatType string) {
	sailing := sailingOf(api)
	content := contentOf()
	if sailing == nil || content == nil {
		return
	}
	boat, ok := sailing.GiveBoat(player, boatType, boatDock, content.RandomBoatName())
	if !ok {
		player.SendMessage("You can't own another boat.")
		return
	}
	name := "The " + content.BoatName(boat.Name)
	port := content.Dock(boatDock)
	where := boatDock
	if port != nil {
		where = portDisplayName(port)
	}
	player.SendMessage(name + ", a " + boatType + ", is moored for you at " + where +
		" (slot " + strconv.Itoa(boat.Slot) + ").")
}

// giveBoatCommand builds the handler for one give command.
func giveBoatCommand(api *plugins.Api, boatType string) game.CommandHandler {
	return func(e *game.CommandEvent) bool {
		giveBoatOfType(api, e.Player, boatType)
		return true
	}
}

// toPandemonium teleports to The Pandemonium's gangplank
// landing (Commands.Sailing.js toPandemonium): like any
// teleport, it sinks a boat you're on (game.MovePlayerTo fires
// the engine's before-teleport hook).
func toPandemonium(api *plugins.Api) game.CommandHandler {
	return func(e *game.CommandEvent) bool {
		content := contentOf()
		if content == nil {
			return true
		}
		port := content.Dock(boatDock)
		if port == nil || port.Landing == nil {
			e.Player.SendMessage("The Pandemonium isn't loaded.")
			return true
		}
		game.MovePlayerTo(e.Player, game.Location{X: port.Landing.X, Y: port.Landing.Y, Z: port.Landing.Z})
		return true
	}
}

// describe renders one owned boat (Commands.Sailing.js
// describe).
func describe(content *Content, boat game.OwnedBoat) string {
	var where string
	switch boat.Location.Kind {
	case game.BoatLocationDocked:
		name := boat.Location.Dock
		if port := content.Dock(boat.Location.Dock); port != nil {
			name = portDisplayName(port)
		}
		where = "docked at " + name
	case game.BoatLocationAtSea:
		where = "at sea (" + strconv.Itoa(boat.Location.FineX/128) + ", " + strconv.Itoa(boat.Location.FineY/128) + ")"
	default:
		where = "sunk"
	}
	return "Slot " + strconv.Itoa(boat.Slot) + ": " + boat.Type + " \"" + content.BoatName(boat.Name) + "\", " + where
}

// boatInfo shows the player's boats, and the boat they're
// aboard (Commands.Sailing.js boatInfo).
func boatInfo(api *plugins.Api) game.CommandHandler {
	return func(e *game.CommandEvent) bool {
		content := contentOf()
		sailing := sailingOf(api)
		if content == nil || sailing == nil {
			return true
		}
		player := e.Player
		state := player.GetSailing()
		if len(state.Boats) == 0 {
			player.SendMessage("You don't own a boat. Use ::raft.")
			return true
		}
		for _, boat := range state.Boats {
			line := describe(content, boat)
			if state.ActiveBoatSlot != nil && boat.Slot == *state.ActiveBoatSlot {
				line += " (active)"
			}
			player.SendMessage(line)
		}
		if instance := sailing.InstanceAboard(player); instance != nil {
			player.SendMessage("Aboard boat " + strconv.Itoa(instance.EntityIndex) +
				": angle " + strconv.Itoa(instance.Angle) +
				", heading " + strconv.Itoa(instance.Heading) +
				", mode " + strconv.Itoa(int(instance.MoveMode)) + ".")
		}
		return true
	}
}

// sailMode sets the aboard boat's sails mode
// (Commands.Sailing.js sailMode): ::sailmode full|half|reverse|stop.
func sailMode(api *plugins.Api) game.CommandHandler {
	return func(e *game.CommandEvent) bool {
		sailing := sailingOf(api)
		if sailing == nil {
			return true
		}
		boat := sailing.InstanceAboard(e.Player)
		var mode game.BoatMoveMode
		switch strings.ToLower(strings.Join(e.Parts[1:], "")) {
		case "full":
			mode = game.BoatMoveModeFull
		case "half":
			mode = game.BoatMoveModeHalf
		case "reverse":
			mode = game.BoatMoveModeReverse
		case "stop":
			mode = game.BoatMoveModeStopped
		default:
			boat = nil
		}
		if boat == nil {
			e.Player.SendMessage("Usage (aboard): ::sailmode full|half|reverse|stop")
			return true
		}
		boat.MoveMode = mode
		return true
	}
}

// headingCmd sets the aboard boat's helm heading from a packed
// heading, 0-15 (Commands.Sailing.js heading).
func headingCmd(api *plugins.Api) game.CommandHandler {
	return func(e *game.CommandEvent) bool {
		sailing := sailingOf(api)
		if sailing == nil {
			return true
		}
		boat := sailing.InstanceAboard(e.Player)
		packed, err := strconv.Atoi(strings.TrimSpace(strings.Join(e.Parts[1:], "")))
		if err != nil || boat == nil || packed < 0 || packed > 15 {
			e.Player.SendMessage("Usage (aboard): ::heading 0-15")
			return true
		}
		boat.Heading = game.PackedHeadingToAngle(packed)
		return true
	}
}
