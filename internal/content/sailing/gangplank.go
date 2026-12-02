// Gangplank.Sailing.js: boarding and disembarking a boat at a
// dock's gangplank or a mooring point, and docking at a port's
// buoy.
//
// Ported here: the Board / Disembark ops on the Gangplank and
// Mooring point locs, the Dock op on the Buoy, the refusals
// (no boat here, docked at another port, lost at sea beside
// the shipwright icon, too far from the dock to disembark, the
// port's Sailing level), the sailing:can-board gate emit, the
// fade-then-move-a-tick-later commit shape (as a TaskManager
// task; the fade overlay itself needs the sub-interface client
// scripts and is NOT STARTED), and the boarding/docking
// sounds.
//
// NOT STARTED (upstream shape kept out deliberately):
//   - the boat selection interface when boarding with more
//     than one boat (BoatSelection.Sailing.js): the port here
//     always boards the boat moored at the dock, the engine's
//     boatToBoard choice, which is the single-boat path.
//   - Board-friend (guest boarding through the name prompt)
//     and the guest disembark path: the name-input client
//     script and the guest capacity dbrow read are not ported.
//   - the hold warning (porttasks/HoldWarning.PortTasks.js):
//     disembark commits without it, like the no-cargo case.
//
// The spam lines go through the ordinary game message: the Go
// session has no spam chat channel yet (SendTypedGameMessage
// has no sailing call site), so the line text is faithful but
// the channel is the default one.
package sailing

import (
	"strconv"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

const (
	soundBoardBoat = 10754
	soundDock      = 1794
	// shipwright_icon_dummy: the object box's icon beside the
	// lost-at-sea refusal (Gangplank.Sailing.js).
	shipwrightIcon = 32916
	// "Ours: a port's gangplank is used from a deck anywhere in
	// view, so a boat too far off hears why."
	tooFar = "The boat isn't close enough for you to be able to disembark here."
)

// boardingGate is the sailing:can-board event payload: a
// listener refuses by setting Allow false, with an optional
// Reason shown to the player.
type boardingGate struct {
	Player *game.Player
	Dock   string
	Allow  bool
	Reason string
}

const canBoardEvent = "sailing:can-board"

// sailing returns the installed Sailing runtime through the
// hub's Core (Core.Sailing), nil-safely: handlers run before
// InstallSailing only in tests.
func sailingOf(api *plugins.Api) *game.Sailing {
	core := api.Core()
	if core == nil {
		return nil
	}
	return core.Sailing()
}

// content returns the installed content, nil-safe.
func contentOf() *Content { return current }

// boardingAllowed emits the can-board gate and reports the
// (re-checked at the delayed commit) verdict, showing a
// listener's reason (Gangplank.Sailing.js boardingAllowed).
func boardingAllowed(api *plugins.Api, player *game.Player, port *Port) bool {
	gate := &boardingGate{Player: player, Dock: port.ID, Allow: true}
	api.EmitCustomEvent(canBoardEvent, gate)
	if gate.Allow {
		return true
	}
	if gate.Reason != "" {
		player.SendMessage(gate.Reason)
	}
	return false
}

// messageBox shows a statement dialogue, as a message box on
// the click's tick (Gangplank.Sailing.js messageBox); the
// lost-at-sea refusal gets the shipwright icon's item box.
func messageBox(player *game.Player, text string, itemID int) {
	dm := player.GetDialogueManager()
	if itemID > 0 {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text)))
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// boardingRefused: a boat lost at sea is refused beside the
// shipwright icon, the rest in a plain message box.
func boardingRefused(player *game.Player, refusal string) {
	item := 0
	if refusal == game.LostAtSea {
		item = shipwrightIcon
	}
	messageBox(player, refusal, item)
}

// levelRefusal is why the player can't dock or disembark
// (verb) at a port: its Sailing level, or "" (Gangplank
// levelRefusal). A mooring point reads the max level — its
// level can't be boosted.
func levelRefusal(player *game.Player, port *Port, verb string) string {
	level := port.Level
	if level < 1 {
		level = 1
	}
	var sailing int
	if port.MooringPoint {
		sailing = player.Skills().MaxLevel(game.SkillSailing)
	} else {
		sailing = player.Skills().CurrentLevel(game.SkillSailing)
	}
	if sailing < level {
		return "You need a Sailing level of " + strconv.Itoa(level) + " to " + verb + " here."
	}
	return ""
}

// later runs action once, ticks ticks from now, as a task on
// the hub's TaskManager (Gangplank later): the fade-out, then
// the commit, then the fade-back, each a tick apart. The task
// is keyed to the player so logout cancels it. A nil manager
// (tests, or a wiring order bug) drops the action.
func later(api *plugins.Api, player *game.Player, ticks int, name string, action func()) {
	tm := api.GetTaskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool {
		action()
		return true
	})
	task.Key = player
	task.Name = name
	tm.Schedule(task)
}

// boardBoat is the Board op on a Gangplank or Mooring point:
// resolve the dock, gate, then board (Gangplank boardBoat).
// With more than one boat the upstream asks which through the
// boat selection interface (NOT STARTED); here it always
// boards the boat moored at this dock.
func boardBoat(api *plugins.Api, e *plugins.ObjectInteractionEvent) bool {
	player := e.Player
	content := contentOf()
	sailing := sailingOf(api)
	if content == nil || sailing == nil {
		return false
	}
	port := content.dockAtGangplank(e.Location)
	if port == nil {
		return false
	}
	if !boardingAllowed(api, player, port) {
		return true
	}
	boardSlot(api, player, port)
	return true
}

// boardSlot boards the boat moored at the port: refusal on the
// click's tick, otherwise fade out, aboard a tick later, fade
// back in the tick after (Gangplank boardSlot).
func boardSlot(api *plugins.Api, player *game.Player, port *Port) {
	sailing := sailingOf(api)
	if sailing == nil {
		return
	}
	if refusal := sailing.BoardRefusal(player, port.ID, nil); refusal != "" {
		boardingRefused(player, refusal)
		return
	}
	later(api, player, 1, "sailing-board", func() {
		if !boardingAllowed(api, player, port) {
			return
		}
		if refused := sailing.Board(player, port.ID, nil); refused != "" {
			boardingRefused(player, refused)
			return
		}
		game.SendSound(player, game.NewSound(soundBoardBoat, 1, 0, 0))
		player.SendMessage("You board your boat.")
	})
}

// dockAtBuoyOp is the Dock op on a port's buoy: dock there
// and stay aboard; the port becomes the boat's and the return
// point (Gangplank dockAtBuoyOp).
func dockAtBuoyOp(api *plugins.Api, e *plugins.ObjectInteractionEvent) bool {
	player := e.Player
	content := contentOf()
	sailing := sailingOf(api)
	if content == nil || sailing == nil {
		return false
	}
	port := content.dockAtBuoy(e.Location)
	if port == nil || sailing.InstanceAboard(player) == nil {
		return false
	}
	if refusal := levelRefusal(player, port, "dock"); refusal != "" {
		messageBox(player, refusal, 0)
		return true
	}
	if refused := sailing.Dock(player, port.ID); refused != "" {
		player.SendMessage(refused)
		return true
	}
	player.SendMessage("You dock the boat at " + portDisplayName(port) +
		". You will return here if you have to abandon your boat for any reason.")
	game.SendSound(player, game.NewSound(soundDock, 1, 0, 0))
	return true
}

// portDisplayName is how a port reads in a sentence: its
// theName, else its name, else its id (the engine's dock
// refusal fallback).
func portDisplayName(port *Port) string {
	if port.TheName != "" {
		return port.TheName
	}
	if port.Name != "" {
		return port.Name
	}
	return port.ID
}

// disembarkBoat is the Disembark op on a port's gangplank,
// from the boat: disembark there, which docks the boat if it
// wasn't (Gangplank disembarkBoat). The guest path (a player
// on somebody else's boat) is NOT STARTED with Board-friend.
func disembarkBoat(api *plugins.Api, e *plugins.ObjectInteractionEvent) bool {
	player := e.Player
	content := contentOf()
	sailing := sailingOf(api)
	if content == nil || sailing == nil {
		return false
	}
	port := content.dockAtGangplank(e.Location)
	if port == nil || sailing.InstanceAboard(player) == nil {
		return false
	}
	if !sailing.BoatNearDock(player, port.ID) {
		messageBox(player, tooFar, 0)
		return true
	}
	boat := sailing.ActiveBoat(player)
	if boat == nil {
		return true
	}
	docked := sailing.LastPortOf(*boat) == port.ID
	if !docked {
		if refusal := levelRefusal(player, port, "disembark"); refusal != "" {
			messageBox(player, refusal, 0)
			return true
		}
	}
	leaveBoat(api, player, port, docked)
	return true
}

// leaveBoat commits the disembark a tick after the fade
// (Gangplank leaveBoat): docking says so.
func leaveBoat(api *plugins.Api, player *game.Player, port *Port, docked bool) {
	sailing := sailingOf(api)
	if sailing == nil {
		return
	}
	later(api, player, 1, "sailing-disembark", func() {
		if refused := sailing.Disembark(player, port.ID); refused != "" {
			player.SendMessage(refused)
			return
		}
		if docked {
			player.SendMessage("You disembark at " + portDisplayName(port) + ".")
		} else {
			player.SendMessage("You dock the boat at " + portDisplayName(port) + " and disembark.")
		}
		game.SendSound(player, game.NewSound(soundBoardBoat, 1, 0, 0))
	})
}

// registerGangplank binds the port ops (Gangplank register):
// the Gangplank and Mooring point locs' Board and Disembark,
// and the Buoy's Dock. Board-friend is NOT STARTED (the name
// prompt), so only the two ops bind.
func registerGangplank(api *plugins.Api) {
	api.OnObjectInteractionNamed("Gangplank", map[string]plugins.ObjectInteractionHandler{
		"Board":     func(e *plugins.ObjectInteractionEvent) bool { return boardBoat(api, e) },
		"Disembark": func(e *plugins.ObjectInteractionEvent) bool { return disembarkBoat(api, e) },
	})
	api.OnObjectInteractionNamed("Mooring point", map[string]plugins.ObjectInteractionHandler{
		"Board":     func(e *plugins.ObjectInteractionEvent) bool { return boardBoat(api, e) },
		"Disembark": func(e *plugins.ObjectInteractionEvent) bool { return disembarkBoat(api, e) },
	})
	api.OnObjectInteractionNamed("Buoy", map[string]plugins.ObjectInteractionHandler{
		"Dock": func(e *plugins.ObjectInteractionEvent) bool { return dockAtBuoyOp(api, e) },
	})
}
