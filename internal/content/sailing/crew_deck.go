package sailing

// The crew aboard (crew/Deck.Crew.js): boarding brings the
// crew in the first slots, as many as the boat holds, onto
// the boarding tile as their ship NPCs, which show Command
// to the captain. The sidepanel lists them; each goes back
// to the job they had, and the idle ones wander the deck.
// Leaving takes them off; disembarking at a dock leaves the
// first slot's crewmate waiting on the docks while the
// player is ashore. Crew management aboard changes the crew
// there too: a crewmate cleared from the crew stops work
// and leaves the side panel at once, and leaves the deck
// when the interface closes.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Deck.Crew.js:17-27.
const (
	crewWanderChance = 1.0 / 8
	crewWanderRange  = 3
	crewChatter      = 1.0 / 220
	crewTooMany      = "One or more members of your crew cannot board this boat due to its limited size."
)

// crewValidPosition is a job saved for a slot that this
// boat can offer, else idle (Deck.Crew.js:39-45).
func (s *shared) crewValidPosition(owned *game.OwnedBoat, member *crewMember) int {
	if member.position == crewPositionIdle {
		return crewPositionIdle
	}
	job, found := s.crewJobAt(owned, member.position)
	if !found {
		return crewPositionIdle
	}
	if job.requirement.ok && s.crewStatOf(owned, member.crew, job.requirement.stat) < job.requirement.level {
		return crewPositionIdle
	}
	return member.position
}

// crewSlotsAboard is the slots whose crewmates sail: the
// first filled ones, as many as the boat holds
// (Deck.Crew.js:75-82).
func (s *shared) crewSlotsAboard(saved crewSaved, capacity int) []int {
	var slots []int
	for slot := 0; slot < crewMaxSlots && len(slots) < capacity; slot++ {
		crew := s.crewByID(saved.slots[slot])
		if crew != nil && s.crewShipNPC(crew) >= 0 {
			slots = append(slots, slot)
		}
	}
	return slots
}

// crewSpawnMember spawns a crewmate's ship NPC on the
// boarding tile (Deck.Crew.js:84-98).
func (s *shared) crewSpawnMember(p *game.Player, boat *game.Boat, spec game.BoatSpec, saved crewSaved, slot int) *crewMember {
	crew := s.crewByID(saved.slots[slot])
	if crew == nil {
		return nil
	}
	location := game.Location{X: boat.DeckBaseX() + spec.BoardingTile.X, Y: boat.DeckBaseY() + spec.BoardingTile.Y, Z: 0}
	npc := s.api.SpawnNpc(s.crewShipNPC(crew), location, p)
	if npc == nil {
		return nil
	}
	// Crew walk through the players and each other on a
	// crowded deck, as followers do. Go's NPC movement has
	// no walk-through-entities flag; deck stepping does not
	// block on other mobiles, so the flag has no Go
	// counterpart to set.
	if manager := s.boatManager(); manager != nil {
		if deck := manager.GetDeck(boat); deck != nil {
			deck.Enter(npc)
		}
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	return &crewMember{slot: slot, crew: crew, npc: npc, position: saved.positions[slot]}
}

// crewBringAboard puts the crew aboard: spawned on the
// boarding tile, listed on the sidepanel, back at work
// (Deck.Crew.js:47-73).
func (s *shared) crewBringAboard(p *game.Player, boat *game.Boat, owned *game.OwnedBoat) {
	manager := s.boatManager()
	if manager == nil {
		return
	}
	spec, ok := manager.GetSpec(boat)
	if !ok || manager.GetDeck(boat) == nil || len(s.crewAboard(boat)) > 0 {
		return
	}
	capacity := s.crewCapacityOf(owned)
	saved := s.crewStateOf(p)
	filled := 0
	for _, id := range saved.slots {
		if id != 0 {
			filled++
		}
	}
	if filled > capacity {
		spam(p, crewTooMany)
	}
	var members []*crewMember
	for _, slot := range s.crewSlotsAboard(saved, capacity) {
		if member := s.crewSpawnMember(p, boat, spec, saved, slot); member != nil {
			members = append(members, member)
		}
	}
	s.crewSetAboard(boat, members)
	for _, member := range members {
		member.position = s.crewValidPosition(owned, member)
	}
	s.crewUpdate(p, true, func(state *crewSaved) {
		state.onDock = false
		for _, member := range members {
			state.positions[member.slot] = member.position
		}
	})
	s.crewSendSidepanel(p, members)
	for _, member := range members {
		s.crewStartJob(p, boat, member, true)
	}
	if len(members) > 0 {
		s.crewWander(p, boat)
	}
}

// crewRemoveLeaving takes the leaving crewmates off the
// deck (Deck.Crew.js:29-32).
func (s *shared) crewRemoveLeaving(boat *game.Boat) {
	for _, entry := range s.crewState.leaving[boat] {
		s.removeDeckNpc(boat, entry.npc)
	}
	delete(s.crewState.leaving, boat)
}

// crewChanged handles the crew changing (crew management)
// while the player sails their boat (Deck.Crew.js:100-140).
func (s *shared) crewChanged(payload any) {
	event, ok := payload.(crewChangedEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		return
	}
	owned := core.OwnedOf(boat)
	if owned == nil {
		return
	}
	saved := s.crewStateOf(p)
	sailing := map[int]bool{}
	for _, slot := range s.crewSlotsAboard(saved, s.crewCapacityOf(owned)) {
		sailing[saved.slots[slot]] = true
	}
	var staying []*crewMember
	for _, member := range s.crewAboard(boat) {
		slot := -1
		for i, id := range saved.slots {
			if id == member.crew.ID {
				slot = i
			}
		}
		if !sailing[member.crew.ID] {
			s.crewStopJob(p, boat, member, false)
			s.crewState.leaving[boat] = append(s.crewState.leaving[boat], crewLeaving{crew: member.crew, npc: member.npc})
			continue
		}
		if slot != member.slot || saved.positions[slot] != member.position {
			s.crewStopJob(p, boat, member, false)
			member.slot = slot
			member.position = saved.positions[slot]
			s.crewStartJob(p, boat, member, true)
		}
		staying = append(staying, member)
	}
	crewSortMembers(staying)
	s.crewSetAboard(boat, staying)
	s.crewSendSidepanel(p, staying)
	if p.GetInterfaceId() != crewRegistrarGroup {
		s.crewSettle(p, boat)
	}
}

// crewSettle lets the deck catch up with the crew: those
// taken off leave, and crewmates newly in the sailing
// slots come aboard on the boarding tile
// (Deck.Crew.js:142-183).
func (s *shared) crewSettle(p *game.Player, boat *game.Boat) {
	core := s.sailingCore()
	manager := s.boatManager()
	if core == nil || manager == nil {
		s.crewRemoveLeaving(boat)
		return
	}
	var owned *game.OwnedBoat
	if core.InstanceAboard(p) == boat {
		owned = core.OwnedOf(boat)
	}
	spec, ok := manager.GetSpec(boat)
	if owned == nil || !ok || manager.GetDeck(boat) == nil {
		s.crewRemoveLeaving(boat)
		return
	}
	saved := s.crewStateOf(p)
	members := append([]*crewMember(nil), s.crewAboard(boat)...)
	var joined []*crewMember
	left := s.crewState.leaving[boat]
	for _, slot := range s.crewSlotsAboard(saved, s.crewCapacityOf(owned)) {
		present := false
		for _, member := range members {
			if member.slot == slot {
				present = true
			}
		}
		if present {
			continue
		}
		// Cleared and assigned again before the interface
		// closed: still on deck, they stay.
		var member *crewMember
		for i, entry := range left {
			if entry.crew.ID == saved.slots[slot] {
				member = &crewMember{slot: slot, crew: entry.crew, npc: entry.npc, position: saved.positions[slot]}
				left = append(left[:i], left[i+1:]...)
				break
			}
		}
		if member == nil {
			member = s.crewSpawnMember(p, boat, spec, saved, slot)
		}
		if member == nil {
			continue
		}
		member.position = s.crewValidPosition(owned, member)
		members = append(members, member)
		joined = append(joined, member)
	}
	s.crewState.leaving[boat] = left
	s.crewRemoveLeaving(boat)
	if len(joined) == 0 {
		return
	}
	crewSortMembers(members)
	s.crewSetAboard(boat, members)
	s.crewUpdate(p, true, func(state *crewSaved) {
		for _, member := range joined {
			state.positions[member.slot] = member.position
		}
	})
	s.crewSendSidepanel(p, members)
	for _, member := range joined {
		s.crewStartJob(p, boat, member, true)
	}
	s.crewWander(p, boat)
}

// crewManagementClosedSettle settles the deck when crew
// management closes (Deck.Crew.js:185-189).
func (s *shared) crewManagementClosedSettle(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.InterfaceID != crewRegistrarGroup {
		return
	}
	if core := s.sailingCore(); core != nil {
		if boat := core.InstanceAboard(event.Player); boat != nil {
			s.crewSettle(event.Player, boat)
		}
	}
}

// crewSendSidepanel sends the sidepanel's crew list: who
// is aboard in each slot, and where they work
// (Deck.Crew.js:191-199).
func (s *shared) crewSendSidepanel(p *game.Player, members []*crewMember) {
	for slot := 0; slot < crewMaxSlots; slot++ {
		var member *crewMember
		for _, candidate := range members {
			if candidate.slot == slot {
				member = candidate
			}
		}
		crewID, position := 0, 0
		if member != nil {
			crewID = member.crew.ID
			position = member.position
		}
		sendVarbit(p, varbitCrewSidepanelSlot0+slot, crewID)
		sendVarbit(p, varbitCrewSidepanelPos0+slot, position)
	}
}

// crewWander walks idle crewmates about the deck with
// occasional chatter, for as long as the boat sails
// (Deck.Crew.js:201-230).
func (s *shared) crewWander(p *game.Player, boat *game.Boat) {
	if existing := s.crewState.wanderers[boat]; existing != nil && existing.IsRunning() {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		members := s.crewAboard(boat)
		manager := s.boatManager()
		core := s.sailingCore()
		if manager == nil || core == nil {
			return true
		}
		if _, ok := manager.GetSpec(boat); !ok || len(members) == 0 {
			return true
		}
		var owned *game.OwnedBoat
		if core.InstanceAboard(p) == boat {
			owned = core.ActiveBoat(p)
		}
		if owned == nil {
			return true
		}
		row, found := s.boatType(owned.Type)
		if !found {
			return true
		}
		for _, member := range members {
			if member.position != crewPositionIdle || member.walk != nil {
				continue
			}
			if mathRandFloat64() < crewChatter {
				s.crewSay(member.npc, member.crew, "idle")
			}
			queue := member.npc.MovementQueue()
			if queue != nil && queue.Size() > 0 {
				continue
			}
			if mathRandFloat64() >= crewWanderChance {
				continue
			}
			here := member.npc.Location()
			var near []game.Location
			for _, tile := range row.WalkableDeck {
				target := game.Location{X: boat.DeckBaseX() + tile.X, Y: boat.DeckBaseY() + tile.Y, Z: 0}
				dx, dy := target.X-here.X, target.Y-here.Y
				if dx < 0 {
					dx = -dx
				}
				if dy < 0 {
					dy = -dy
				}
				if dx <= crewWanderRange && dy <= crewWanderRange {
					near = append(near, target)
				}
			}
			if len(near) > 0 {
				s.crewWalkTo(member.npc, near[int(mathRandFloat64()*float64(len(near)))%len(near)], false)
			}
		}
		return false
	})
	s.crewState.wanderers[boat] = task
	s.crewSchedule(task)
}

// crewOnBoarded brings the crew aboard a tick after
// boarding, once the deck is in place
// (Deck.Crew.js:232-240).
func (s *shared) crewOnBoarded(payload any) {
	event, ok := payload.(game.SailingBoardedPayload)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	core := s.sailingCore()
	if core == nil || core.InstanceAboard(event.Player) != event.Boat {
		return
	}
	owned := core.ActiveBoat(event.Player)
	if owned == nil {
		return
	}
	p, boat := event.Player, event.Boat
	s.crewCountdown(1, func() {
		if core.InstanceAboard(p) != boat {
			return
		}
		s.crewBringAboard(p, boat, owned)
	})
}

// crewOnLeft takes the crew off with the boat;
// disembarking at a dock leaves the first slot's crewmate
// there (Deck.Crew.js:242-266).
func (s *shared) crewOnLeft(payload any) {
	event, ok := payload.(game.SailingLeftPayload)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	p, boat := event.Player, event.Boat
	s.crewRemoveLeaving(boat)
	delete(s.crewState.wanderers, boat)
	members := s.crewAboard(boat)
	if len(members) == 0 && event.Reason != game.LeaveDisembark {
		s.crewEndTrip(boat)
		return
	}
	// The boat has gone: nothing is left to stop or lower.
	boat.HelmCrew = nil
	for _, member := range members {
		s.crewStopJob(p, boat, member, false)
		s.removeDeckNpc(boat, member.npc)
	}
	s.crewEndTrip(boat)
	saved := s.crewStateOf(p)
	saved.onDock = event.Reason == game.LeaveDisembark && saved.slots[0] != 0
	s.crewSave(p, saved)
	if event.Reason == game.LeaveLogout {
		return
	}
	s.crewSendSidepanel(p, nil)
	s.crewSendVarbits(p)
}

// crewSendOnLogin sends the crew varbits on login
// (Deck.Crew.js:268-270).
func (s *shared) crewSendOnLogin(event *plugins.PlayerLoginEvent) {
	s.crewSendVarbits(event.Player)
}

// crewSwitchView handles the crew tab's radio buttons: the
// players aboard (button 0) or the crew (button 2)
// (Deck.Crew.js:272-278).
func (s *shared) crewSwitchView(event *plugins.InterfaceActionClickEvent) {
	if event.GroupID != crewSidepanelGroup || event.ChildID != crewRadioChildID {
		return
	}
	if !event.HasSlot || (event.Slot != 0 && event.Slot != 2) {
		return
	}
	event.Handled = true
	sendVarbit(event.Player, varbitCrewPlayerView, crewBoolInt(event.Slot == 2))
}

// registerCrewDeck wires Deck.Crew.js.
func (s *shared) registerCrewDeck() {
	s.api.OnPlayerLogin(s.crewSendOnLogin)
	s.api.OnCustomEvent("sailing:boarded", s.crewOnBoarded)
	s.api.OnCustomEvent("sailing:left", s.crewOnLeft)
	s.api.OnInterfaceActionClick(s.crewSwitchView)
	s.api.OnCustomEvent("sailing:crew-changed", s.crewChanged)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.crewManagementClosedSettle)
}
