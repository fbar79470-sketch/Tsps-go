package sailing

// Boarding and disembarking a boat at a dock's gangplank
// (varbit 19104 switches its op between Board and
// Disembark), and docking at a port's buoy. Port of
// Gangplank.Sailing.js. Fade out, move a tick later, fade
// back in the tick after; every refusal is a message box
// on the click's tick, before any fade. Board-friend (and
// the boat list's "Board friend's boat") puts a player on
// somebody else's boat as a guest.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	soundBoardBoat = 10754 // Gangplank.Sailing.js:25
	soundDock      = 1794  // Gangplank.Sailing.js:26
	// scriptNameInput is the chatbox's name prompt; the
	// client answers with resume_p_namedialog
	// (Gangplank.Sailing.js:28).
	scriptNameInput = 109
	// boatTable is the cache's boat table
	// (Gangplank.Sailing.js:31).
	boatTable = 166
	// gangplankDeckReach: a port's gangplank is used from a
	// deck anywhere in view, so a boat too far off hears
	// why (Gangplank.Sailing.js:33).
	gangplankDeckReach = 64
	// shipwrightIcon is shipwright_icon_dummy, the object
	// box's icon beside the lost-at-sea refusal
	// (Gangplank.Sailing.js:35).
	shipwrightIcon = 32916

	tooFarToDisembark = "The boat isn't close enough for you to be able to disembark here." // Gangplank.Sailing.js:36

	friendPrompt  = "Enter name:"                                          // Gangplank.Sailing.js:39
	friendOffline = "That player is offline, or has privacy mode enabled." // Gangplank.Sailing.js:40
)

// friendRefusals are the guest-boarding refusals as
// captured (Gangplank.Sailing.js:41-46): the offline line
// is a plain game message, the rest message boxes.
var friendRefusals = map[game.GuestRefusal]string{
	game.GuestRefusalAboard:    "You're already on a boat.",
	game.GuestRefusalNotAboard: "The player is not on their own boat, so you cannot join them.",
	game.GuestRefusalNotHere:   "That player does not have a boat for you to board right now.",
	game.GuestRefusalFull:      "There's no space for you on that boat.",
}

// canBoardRequest is the sailing:can-board payload
// (Gangplank.Sailing.js:64): boarding content (a quest
// gate on a dock) answers Allow=false with a Reason line
// to send. Allow starts true; no answerer means allowed.
type canBoardRequest struct {
	Player *game.Player
	Dock   *PortRow
	Allow  bool
	Reason string
}

// boardingAllowed asks sailing:can-board, again at the
// delayed commit: a condition may change while a boat is
// selected (Gangplank.Sailing.js:63-70).
func (s *shared) boardingAllowed(p *game.Player, dock *PortRow) bool {
	request := &canBoardRequest{Player: p, Dock: dock, Allow: true}
	s.emitEvent("sailing:can-board", request)
	if request.Allow {
		return true
	}
	if request.Reason != "" {
		p.SendMessage(request.Reason)
	}
	return false
}

// boardBoat handles Board at a gangplank or mooring
// point: with more than one boat, Board asks which (the
// boat selection interface, as in OSRS)
// (Gangplank.Sailing.js:73-84). False falls through: the
// loc isn't a port's gangplank.
func (s *shared) boardBoat(event *plugins.ObjectInteractionEvent) bool {
	dock := s.dockAtGangplank(event.Location)
	if dock == nil {
		return false
	}
	p := event.Player
	if !s.boardingAllowed(p, dock) {
		return true
	}
	state := p.GetSailing()
	if state != nil && len(state.Boats) > 1 {
		s.openBoatSelection(p, selectionBoard, dock,
			func(slot int) { s.boardSlot(p, dock, &slot) },
			func() { s.askWhoseBoat(p, dock) })
	} else {
		s.boardSlot(p, dock, nil)
	}
	return true
}

// boardSlot boards the boat in slot, or with none given
// the one moored here (Gangplank.Sailing.js:87-103).
func (s *shared) boardSlot(p *game.Player, dock *PortRow, slot *int) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if refusal := core.BoardRefusal(p, dock.ID, slot); refusal != "" {
		s.boardingRefused(p, refusal)
		return
	}
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		if !s.boardingAllowed(p, dock) {
			s.fade(p, false, fadeCycles, true)
			return
		}
		if refused := core.Board(p, dock.ID, slot); refused != "" {
			s.fade(p, false, fadeCycles, true)
			s.boardingRefused(p, refused)
			return
		}
		playSound(p, soundBoardBoat, 0)
		spam(p, "You board your boat.")
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
}

// fallbackPlayerCapacity is table 166's player_capacity
// per boat type (Gangplank.Sailing.js:105), for when the
// cache column can't be read (NoCache mode).
var fallbackPlayerCapacity = map[string]int{"raft": 2, "skiff": 5, "sloop": 10}

// playerCapacity is how many players a boat holds, its
// owner included: table 166's player_capacity of the
// type's row (Gangplank.Sailing.js:106-110).
func (s *shared) playerCapacity(owned *game.OwnedBoat) int {
	if owned == nil {
		return 1
	}
	if s.ready() && s.tables.defs != nil {
		if row, ok := s.boatType(owned.Type); ok {
			if column, found, err := s.tables.defs.GetDbColumn(boatTable, "player_capacity"); err == nil && found {
				if dbRow, err := s.tables.defs.GetDbRow(row.SidepanelBoatType); err == nil && dbRow != nil {
					if capacity := dbRow.Int(column, 0); capacity > 0 {
						return capacity
					}
				}
			}
		}
	}
	if capacity, ok := fallbackPlayerCapacity[owned.Type]; ok {
		return capacity
	}
	return 1
}

// messageBox shows a message box, with its line in the
// chat as live sends it (a mesbox message); with an item
// id, the object box (Gangplank.Sailing.js:113-116).
func messageBox(p *game.Player, text string, itemID *int) {
	if p == nil {
		return
	}
	var box game.Dialogue
	if itemID != nil {
		box = game.NewItemStatementDialogue(0, *itemID, text)
	} else {
		box = game.NewStatementDialogue(0, text)
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(box))
}

// boardingRefused shows a boarding refusal: a boat lost
// at sea beside the shipwright icon, the rest in a plain
// message box (Gangplank.Sailing.js:119-121).
func (s *shared) boardingRefused(p *game.Player, refusal string) {
	if refusal == game.LostAtSea {
		icon := shipwrightIcon
		messageBox(p, refusal, &icon)
		return
	}
	messageBox(p, refusal, nil)
}

// portGangplankIDs returns the ports' gangplanks and
// mooring points: the multilocs that turn into a Sailing
// gangplank with Board-friend (varbit 19104), not every
// loc that shares the name (Gangplank.Sailing.js:127-139).
func (s *shared) portGangplankIDs() []int {
	if !s.ready() || s.tables.defs == nil {
		return nil
	}
	defs := s.tables.defs
	total := defs.GetCounts().Objects
	boardable := map[int]bool{}
	for id := 0; id < total; id++ {
		def := defs.GetObject(id)
		if def == nil {
			continue
		}
		for _, action := range def.Actions {
			if action == "Board-friend" {
				boardable[id] = true
				break
			}
		}
	}
	var ports []int
	for id := 0; id < total; id++ {
		def := defs.GetObject(id)
		if def == nil {
			continue
		}
		for _, variant := range def.Transforms {
			if boardable[variant] {
				ports = append(ports, id)
				break
			}
		}
	}
	return ports
}

// boardFriendsBoat handles Board-friend: boards somebody
// else's boat, moored at this dock with them aboard
// (Gangplank.Sailing.js:142-147).
func (s *shared) boardFriendsBoat(event *plugins.ObjectInteractionEvent) bool {
	dock := s.dockAtGangplank(event.Location)
	if dock == nil {
		return false
	}
	if !s.boardingAllowed(event.Player, dock) {
		return true
	}
	s.askWhoseBoat(event.Player, dock)
	return true
}

// askWhoseBoat asks whose boat to board
// (Gangplank.Sailing.js:149-153).
func (s *shared) askWhoseBoat(p *game.Player, dock *PortRow) {
	sendInterfaceRemoval(p)
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(name string) {
		s.boardBoatOf(p, dock, strings.TrimSpace(name))
	}})
	sendClientScript(p, scriptNameInput, game.ClientScriptString(friendPrompt))
}

// playerByName finds a registered player by name,
// normalizing both sides as World.getPlayerByName does
// (World.ts:135-138): the needle is
// formatNameForProtocol(formatDisplayName(name)) —
// trimmed, underscores as spaces, then lowercase with
// spaces as underscores — and each candidate is
// formatNameForProtocol(username). The first match wins.
func (s *shared) playerByName(name string) *game.Player {
	needle := strings.ReplaceAll(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), "_", " ")), " ", "_")
	for _, p := range s.players() {
		if p != nil && strings.ReplaceAll(strings.ToLower(p.Username), " ", "_") == needle {
			return p
		}
	}
	return nil
}

// boardBoatOf boards the named player's boat: the named
// player has to be someone this player could see online
// (their private chat on, or friends with this player),
// and aboard their own boat at this dock with room to
// spare (Gangplank.Sailing.js:159-184).
func (s *shared) boardBoatOf(p *game.Player, dock *PortRow, name string) {
	if name == "" || !nearDock(p, dock) {
		return
	}
	owner := s.playerByName(name)
	if owner == nil || owner == p || !owner.Relations().IsVisibleTo(p) {
		p.SendMessage(friendOffline)
		return
	}
	if !s.boardingAllowed(p, dock) {
		return
	}
	if refusal := s.guestRefusal(p, owner, dock, false); refusal != "" {
		messageBox(p, friendRefusals[refusal], nil)
		return
	}
	// As boarding your own boat: fade out, aboard a tick
	// later, fade back in the tick after.
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		var refused game.GuestRefusal
		if !owner.IsRegistered() || !s.boardingAllowed(p, dock) {
			refused = game.GuestRefusalNotAboard
		} else {
			refused = s.guestRefusal(p, owner, dock, true)
		}
		if refused != "" {
			s.fade(p, false, fadeCycles, true)
			messageBox(p, friendRefusals[refused], nil)
			return
		}
		playSound(p, soundBoardBoat, 0)
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
}

// guestRefusal is why the player can't board owner's boat
// here, or "" when they can; with board, it puts them
// aboard (Gangplank.Sailing.js:187-192).
func (s *shared) guestRefusal(p, owner *game.Player, dock *PortRow, board bool) game.GuestRefusal {
	core := s.sailingCore()
	if core == nil {
		return game.GuestRefusalNotAboard
	}
	instance := core.InstanceAboard(owner)
	var owned *game.OwnedBoat
	if instance != nil {
		owned = core.OwnedOf(instance)
	}
	if owned == nil {
		return game.GuestRefusalNotAboard
	}
	if board {
		return core.BoardAsGuest(p, owner, dock.ID, s.playerCapacity(owned))
	}
	return core.GuestRefusal(p, owner, dock.ID, s.playerCapacity(owned))
}

// nearDock reports whether the player is still by the
// dock when the name arrives: the prompt stays up while
// the player walks off (Gangplank.Sailing.js:195-199).
func nearDock(p *game.Player, dock *PortRow) bool {
	here := p.Location()
	distance := func(tile *Loc3Row) int {
		if tile == nil {
			return 1 << 30
		}
		return max(abs(tile.X-here.X), abs(tile.Y-here.Y))
	}
	return distance(dock.Gangplank) <= 2 || distance(dock.Landing) <= 2
}

// disembarkAsGuest steps a guest off somebody else's boat
// at the port it's moored at. A mooring point still needs
// the guest's own Sailing level (Gangplank.Sailing.js:
// 205-222).
func (s *shared) disembarkAsGuest(p *game.Player, dock *PortRow) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if dock.MooringPoint {
		if tooLow := levelRefusal(p, dock, "disembark"); tooLow != "" {
			messageBox(p, tooLow, nil)
			return
		}
	}
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		if core.GuestBoat(p) != nil {
			if refused := core.DisembarkGuest(p, dock.ID); refused != "" {
				p.SendMessage(refused)
			} else {
				spam(p, fmt.Sprintf("You disembark at %s.", dock.TheName))
				playSound(p, soundBoardBoat, 0)
			}
		}
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
}

// levelRefusal is why the player can't dock or disembark
// (verb) at a port: its Sailing level (table 194), or ""
// when they can. A mooring point's level can't be
// boosted (Gangplank.Sailing.js:228-234).
func levelRefusal(p *game.Player, dock *PortRow, verb string) string {
	level := dock.Level
	if level < 1 {
		level = 1
	}
	sailing := sailingLevel(p)
	if dock.MooringPoint {
		sailing = sailingMaxLevel(p)
	}
	if sailing < level {
		return fmt.Sprintf("You need a Sailing level of %d to %s here.", level, verb)
	}
	return ""
}

// dockAtBuoyOp handles a port's buoy: dock there and stay
// aboard; the port becomes the boat's and the return
// point (Gangplank.Sailing.js:237-252).
func (s *shared) dockAtBuoyOp(event *plugins.ObjectInteractionEvent) bool {
	core := s.sailingCore()
	dock := s.dockAtBuoy(event.Location)
	if dock == nil || core == nil || core.InstanceAboard(event.Player) == nil {
		return false
	}
	p := event.Player
	if tooLow := levelRefusal(p, dock, "dock"); tooLow != "" {
		messageBox(p, tooLow, nil)
		return true
	}
	if refusal := core.Dock(p, dock.ID); refusal != "" {
		p.SendMessage(refusal)
		return true
	}
	s.sendBoatVarbits(p)
	p.SendMessage(fmt.Sprintf("You dock the boat at %s. You will return here if you have to abandon your boat for any reason.", dock.TheName))
	playSound(p, soundDock, 0)
	return true
}

// disembarkBoat handles Disembark at a port's gangplank,
// from the boat: disembark there, which docks the boat if
// it wasn't (Gangplank.Sailing.js:259-282).
func (s *shared) disembarkBoat(event *plugins.ObjectInteractionEvent) bool {
	core := s.sailingCore()
	dock := s.dockAtGangplank(event.Location)
	p := event.Player
	if dock != nil && core != nil && core.GuestBoat(p) != nil {
		s.disembarkAsGuest(p, dock)
		return true
	}
	if dock == nil || core == nil || core.InstanceAboard(p) == nil {
		return false
	}
	if !core.BoatNearDock(p, dock.ID) {
		messageBox(p, tooFarToDisembark, nil)
		return true
	}
	active := core.ActiveBoat(p)
	docked := active != nil && core.LastPortOf(*active) == dock.ID
	if !docked {
		if refusal := levelRefusal(p, dock, "disembark"); refusal != "" {
			messageBox(p, refusal, nil)
			return true
		}
	}
	// Checked again at the answer: the boat may have
	// sailed off while the question was open.
	leave := func() {
		if core.InstanceAboard(p) == nil {
			return
		}
		if !core.BoatNearDock(p, dock.ID) {
			messageBox(p, tooFarToDisembark, nil)
		} else {
			s.leaveBoat(p, dock, docked)
		}
	}
	// The port-tasks slice's warning asks first when the
	// hold still carries a port task's cargo for this dock
	// (Gangplank.Sailing.js:279 over
	// HoldWarning.PortTasks.js warn).
	if s.portHoldWarn(p, active, dock.ID, leave) {
		return true
	}
	leave()
	return true
}

// leaveBoat fades out, disembarks a tick later, and fades
// back in the tick after (Gangplank.Sailing.js:284-297).
func (s *shared) leaveBoat(p *game.Player, dock *PortRow, docked bool) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	s.fade(p, true, fadeCycles, true)
	s.later(p, 1, func() {
		if refused := core.Disembark(p, dock.ID); refused != "" {
			p.SendMessage(refused)
		} else {
			if docked {
				spam(p, fmt.Sprintf("You disembark at %s.", dock.TheName))
			} else {
				spam(p, fmt.Sprintf("You dock the boat at %s and disembark.", dock.TheName))
			}
			playSound(p, soundBoardBoat, 0)
		}
		s.later(p, 1, func() { s.fade(p, false, fadeCycles, true) })
	})
}

// registerGangplank wires the gangplank, mooring point
// and buoy interactions (Gangplank.Sailing.js:300-312).
func (s *shared) registerGangplank() {
	s.api.OnObjectInteractionNamed("Gangplank", map[string]plugins.ObjectInteractionHandler{
		"Board":        s.boardBoat,
		"Board-friend": s.boardFriendsBoat,
		"Disembark":    s.disembarkBoat,
	})
	s.api.OnObjectInteractionNamed("Mooring point", map[string]plugins.ObjectInteractionHandler{
		"Board":        s.boardBoat,
		"Board-friend": s.boardFriendsBoat,
		"Disembark":    s.disembarkBoat,
	})
	s.api.OnObjectInteractionNamed("Buoy", map[string]plugins.ObjectInteractionHandler{
		"Dock": s.dockAtBuoyOp,
	})
	s.api.SetUsableFromDeck("Gangplank", "Mooring point", "Buoy")
	s.api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
		s.api.SetDeckReach(s.portGangplankIDs(), gangplankDeckReach)
	})
}
