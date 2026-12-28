package sailing

// Crewmates carrying courier crates (crew/Courier.Crew.js):
// with the player's boat docked, the crew carry what the
// player can't.
//   pickup: taking a task's crate at the ledger table
//   brings the crew ("Your crew come to help you carry the
//   heavy cargo."): each takes 1 crate, 2 with
//   Deckhandiness 3 or 4, of what's left to collect, appears
//   beside the player in their carrying form with a puff of
//   smoke, and follows them. Boarding, they pack them into
//   the hold and the crates count as taken.
//   delivery: disembarking with a crate in hand at its
//   destination, a tick later the crew carry the task's
//   other crates out of the hold; the ledger takes theirs
//   before the player's.
//
// Slice D (port tasks) owns the task slots, the crew-cargo
// record and the crate set (porttasks/Common.PortTasks.js);
// the events are upstream's port-tasks:cargo-taken /
// crew-delivered / cancelled.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Courier.Crew.js:15-27.
const (
	crewCourierCome       = "Your crew come to help you carry the heavy cargo."
	crewCourierPacked     = "Your crew pack the cargo they were holding into the cargo hold."
	crewCourierSmoke      = 2902
	crewCourierSmokeH     = 30
	crewCourierPortRange  = 32
	crewCourierAppearStep = 2
)

var crewCourierOffsets = [][2]int{{-2, -1}, {0, 1}, {-1, -1}, {1, 1}, {-1, 1}}
var crewCourierSteps = [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {-1, 1}, {1, -1}, {1, 1}}

// The port-task surface is slice D's
// (porttasks/Common.PortTasks.js): portSlots/portSetSlots,
// portCrewCargo/portSetCrewCargo, portHeldCrate and
// portTaskByID, with the portTasks* event payloads in
// porttasks.go.

// courierJob is a player's carrying crew
// (Courier.Crew.js:29: { index, kind, dockId, npcs, task }).
type courierJob struct {
	index  int
	kind   string // "pickup" or "delivery"
	dockID string
	taskID int
	npcs   []*game.NPC
}

// crewCourierCapacityOf is how many crates a crewmate
// carries (Courier.Crew.js:31-33).
func (s *shared) crewCourierCapacityOf(crew *CrewRow) int {
	if s.crewBaseStat(crew, crewStatDeckhandiness) >= 3 {
		return 2
	}
	return 1
}

// crewBoatDockedAt is the player's active boat, if it's
// docked at a dock (Courier.Crew.js:35-38).
func (s *shared) crewBoatDockedAt(p *game.Player, dockID string) *game.OwnedBoat {
	core := s.sailingCore()
	if core == nil {
		return nil
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		return nil
	}
	if owned.Location.Kind == game.BoatLocationDocked && owned.Location.Dock == dockID {
		return owned
	}
	return nil
}

// crewOfBoat is the crew who'd sail a boat: its assigned
// slots, up to what it holds (Courier.Crew.js:40-43).
func (s *shared) crewOfBoat(p *game.Player, owned *game.OwnedBoat) []*CrewRow {
	saved := s.crewStateOf(p)
	capacity := s.crewCapacityOf(owned)
	var crews []*CrewRow
	for slot := 0; slot < capacity && slot < crewMaxSlots; slot++ {
		if crew := s.crewByID(saved.slots[slot]); crew != nil {
			crews = append(crews, crew)
		}
	}
	return crews
}

type courierPart struct {
	crew   *CrewRow
	amount int
}

// crewShareOut shares up to count crates out in slot
// order, each crewmate as many as they can carry
// (Courier.Crew.js:45-55).
func (s *shared) crewShareOut(crews []*CrewRow, count int) []courierPart {
	var parts []courierPart
	left := count
	for _, crew := range crews {
		if left <= 0 {
			break
		}
		amount := s.crewCourierCapacityOf(crew)
		if amount > left {
			amount = left
		}
		parts = append(parts, courierPart{crew: crew, amount: amount})
		left -= amount
	}
	return parts
}

func (s *shared) crewCapacityOfAll(crews []*CrewRow) int {
	total := 0
	for _, crew := range crews {
		total += s.crewCourierCapacityOf(crew)
	}
	return total
}

// crewSmoke puffs smoke where a carrying crewmate appears
// (Courier.Crew.js:61-64).
func (s *shared) crewSmoke(p *game.Player, location game.Location) {
	type graphicSender interface {
		SendGraphic(graphicID, height, delay, x, y, level int)
	}
	if sender, ok := p.Session.(graphicSender); ok {
		sender.SendGraphic(crewCourierSmoke, crewCourierSmokeH, 0, location.X, location.Y, location.Z)
	}
}

// crewReachableTiles is the tiles the player could walk to
// within a couple of steps (Courier.Crew.js:66-87), by the
// blocked seam: a crewmate appears on the dock, never in
// the water or behind a wall.
func (s *shared) crewReachableTiles(p *game.Player) map[[2]int]bool {
	here := p.Location()
	key := func(x, y int) [2]int { return [2]int{x, y} }
	seen := map[[2]int]bool{key(here.X, here.Y): true}
	frontier := [][2]int{{here.X, here.Y}}
	for step := 0; step < crewCourierAppearStep; step++ {
		var next [][2]int
		for _, tile := range frontier {
			for _, delta := range crewCourierSteps {
				to := key(tile[0]+delta[0], tile[1]+delta[1])
				if seen[to] {
					continue
				}
				if s.blockedFunc != nil && s.blockedFunc(game.Location{X: to[0], Y: to[1], Z: here.Z}, nil) {
					continue
				}
				seen[to] = true
				next = append(next, to)
			}
		}
		frontier = next
	}
	delete(seen, key(here.X, here.Y))
	return seen
}

// crewAppearAt is where the n-th carrier appears: the
// recorded spots first, else any tile in reach, else with
// the player (Courier.Crew.js:89-98).
func (s *shared) crewAppearAt(p *game.Player, reachable map[[2]int]bool, taken map[[2]int]bool, i int) [2]int {
	here := p.Location()
	free := func(x, y int) bool {
		return reachable[[2]int{x, y}] && !taken[[2]int{x, y}]
	}
	var offsets [][2]int
	offsets = append(offsets, crewCourierOffsets[i:]...)
	offsets = append(offsets, crewCourierOffsets[:i]...)
	for _, offset := range offsets {
		x, y := here.X+offset[0], here.Y+offset[1]
		if free(x, y) {
			taken[[2]int{x, y}] = true
			return [2]int{x, y}
		}
	}
	for tile := range reachable {
		if free(tile[0], tile[1]) {
			taken[tile] = true
			return tile
		}
	}
	return [2]int{here.X, here.Y}
}

// crewSpawnCarriers brings each carrying crewmate beside
// the player; the first follows them, the rest the one
// before (Courier.Crew.js:100-122).
func (s *shared) crewSpawnCarriers(p *game.Player, parts []courierPart) []*game.NPC {
	here := p.Location()
	reachable := s.crewReachableTiles(p)
	taken := map[[2]int]bool{}
	var npcs []*game.NPC
	for i, part := range parts {
		forms := s.crewCargoNPCs(part.crew)
		if len(forms) == 0 {
			continue
		}
		formIndex := part.amount
		if formIndex > len(forms) {
			formIndex = len(forms)
		}
		form := forms[formIndex-1]
		spot := s.crewAppearAt(p, reachable, taken, i)
		at := game.Location{X: spot[0], Y: spot[1], Z: here.Z}
		npc := s.api.SpawnNpc(form, at, p)
		if npc == nil {
			continue
		}
		s.crewSmoke(p, at)
		npc.SetMovementSteps(2)
		if len(npcs) > 0 {
			npc.SetFollowing(npcs[len(npcs)-1])
		} else {
			npc.SetFollowing(p)
		}
		npcs = append(npcs, npc)
	}
	// The dock crewmate is among them.
	sendVarbit(p, varbitCrewOnDock, 0)
	return npcs
}

// crewDespawnCarriers removes the carriers
// (Courier.Crew.js:124-133).
func (s *shared) crewDespawnCarriers(p *game.Player, job *courierJob, smokeAt, send bool) {
	for _, npc := range job.npcs {
		if smokeAt {
			s.crewSmoke(p, npc.Location())
		}
		if s.removeNPC != nil {
			s.removeNPC(npc)
		}
	}
	job.npcs = nil
	delete(s.crewState.carrying, p)
	if send {
		s.crewSendVarbits(p)
	}
}

// crewDropCarriers puts the crates down: the task was
// cancelled, or the player left (Courier.Crew.js:135-141).
func (s *shared) crewDropCarriers(p *game.Player, send bool) {
	job := s.crewState.carrying[p]
	if job == nil {
		return
	}
	s.portSetCrewCargo(p, job.index, nil)
	s.crewDespawnCarriers(p, job, false, send)
}

// crewWatchCarriers sends the crates back where they came
// from when the crew wander off with the player gone
// (Courier.Crew.js:143-157).
func (s *shared) crewWatchCarriers(p *game.Player, job *courierJob) {
	task := game.NewTask(1, func(cycle int64) bool {
		if s.crewState.carrying[p] != job {
			return true
		}
		if core := s.sailingCore(); core != nil && core.InstanceAboard(p) != nil {
			return false
		}
		dock := s.dockNear(p, crewCourierPortRange)
		if p.IsRegistered() && dock != nil && dock.ID == job.dockID {
			return false
		}
		s.portSetCrewCargo(p, job.index, nil)
		s.crewDespawnCarriers(p, job, false, true)
		return true
	})
	s.crewSchedule(task)
}

// crewStartCarrying starts the crew carrying
// (Courier.Crew.js:159-170).
func (s *shared) crewStartCarrying(p *game.Player, kind string, index int, dockID string, parts []courierPart, entry crewCargoEntry) int {
	amount := 0
	for _, part := range parts {
		amount += part.amount
	}
	entry.Amount = amount
	s.portSetCrewCargo(p, index, &entry)
	p.SendMessage(crewCourierCome)
	taskID := 0
	if slots := s.portSlots(p); index >= 0 && index < len(slots) && slots[index] != nil {
		taskID = slots[index].ID
	}
	job := &courierJob{index: index, kind: kind, dockID: dockID, taskID: taskID, npcs: s.crewSpawnCarriers(p, parts)}
	s.crewState.carrying[p] = job
	s.crewWatchCarriers(p, job)
	return amount
}

// crewCargoTaken is the ledger's Take-cargo: the crew take
// what's left to collect (Courier.Crew.js:172-180).
func (s *shared) crewCargoTaken(payload any) {
	event, ok := payload.(*portTasksCargoTakenEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if s.crewState.carrying[p] != nil || event.Left <= 0 || event.Dock == nil || event.Task == nil {
		return
	}
	owned := s.crewBoatDockedAt(p, event.Dock.ID)
	var crews []*CrewRow
	if owned != nil {
		crews = s.crewOfBoat(p, owned)
	}
	if len(crews) == 0 {
		return
	}
	count := event.Left
	if capacity := s.crewCapacityOfAll(crews); count > capacity {
		count = capacity
	}
	parts := s.crewShareOut(crews, count)
	event.Helped = s.crewStartCarrying(p, "pickup", event.Index, event.Dock.ID, parts, crewCargoEntry{Crate: event.Task.Crate})
}

// crewCourierBoarded packs the crew's crates into the hold
// on boarding (Courier.Crew.js:182-197).
func (s *shared) crewCourierBoarded(p *game.Player, owned *game.OwnedBoat) {
	job := s.crewState.carrying[p]
	if job == nil || job.kind != "pickup" || owned == nil {
		return
	}
	var entry *crewCargoEntry
	if records := s.portCrewCargo(p); job.index >= 0 && job.index < len(records) {
		entry = records[job.index]
	}
	slots := s.portSlots(p)
	if job.index < 0 || job.index >= len(slots) || slots[job.index] == nil || slots[job.index].ID != job.taskID {
		s.crewDropCarriers(p, true)
		return
	}
	stored := 0
	if entry != nil {
		stored = s.storeCargo(owned, entry.Crate, entry.Amount)
	}
	if stored > 0 {
		slots[job.index].Taken += stored
		s.portSetSlots(p, slots)
		p.SendMessage(crewCourierPacked)
	}
	s.portSetCrewCargo(p, job.index, nil)
	s.crewDespawnCarriers(p, job, true, true)
}

// crewCourierDisembarked carries the rest of a delivery
// out of the hold (Courier.Crew.js:199-220).
func (s *shared) crewCourierDisembarked(p *game.Player) {
	crate, held := s.portHeldCrate(p)
	if !held || s.crewState.carrying[p] != nil {
		return
	}
	dock := s.dockNear(p, 48)
	if dock == nil {
		return
	}
	owned := s.crewBoatDockedAt(p, dock.ID)
	if owned == nil {
		return
	}
	slots := s.portSlots(p)
	index := -1
	for i, slot := range slots {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		if task != nil && task.Crate == crate && task.Destination == dock.ID {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	crews := s.crewOfBoat(p, owned)
	// The player's own crate is one of those still to deliver.
	toDeliver := slots[index].Taken - slots[index].Delivered - 1
	count := s.crewCapacityOfAll(crews)
	if inHold := countIn(owned, crate); count > inHold {
		count = inHold
	}
	if count > toDeliver {
		count = toDeliver
	}
	if count <= 0 {
		return
	}
	boatSlot, holdInventory := owned.Slot, inventoryIDOf(owned)
	s.crewStartCarrying(p, "delivery", index, dock.ID, s.crewShareOut(crews, count), crewCargoEntry{
		Crate: crate, BoatSlot: &boatSlot, HoldInventory: &holdInventory,
	})
}

// crewCrewDelivered takes the crew's crates out of the
// hold they came from, and the crew go
// (Courier.Crew.js:222-228).
func (s *shared) crewCrewDelivered(payload any) {
	event, ok := payload.(*portTasksCrewDeliveredEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.BoatSlot != nil {
		if state := event.Player.GetSailing(); state != nil {
			for i := range state.Boats {
				if state.Boats[i].Slot == *event.BoatSlot {
					event.Taken = s.takeCargo(&state.Boats[i], 0, event.Crate, event.Amount)
				}
			}
		}
	}
	if job := s.crewState.carrying[event.Player]; job != nil {
		s.crewDespawnCarriers(event.Player, job, false, true)
	}
}

// registerCrewCourier wires Courier.Crew.js.
func (s *shared) registerCrewCourier() {
	s.api.OnCustomEvent("port-tasks:cargo-taken", s.crewCargoTaken)
	s.api.OnCustomEvent("port-tasks:crew-delivered", s.crewCrewDelivered)
	s.api.OnCustomEvent("port-tasks:cancelled", func(payload any) {
		event, ok := payload.(*portTasksCancelledEvent)
		if !ok || event == nil || event.Player == nil {
			return
		}
		if job := s.crewState.carrying[event.Player]; job != nil && job.index == event.Index {
			s.crewDropCarriers(event.Player, true)
		}
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		s.crewDropCarriers(event.Player, false)
	})
	s.api.OnCustomEvent("sailing:boarded", func(payload any) {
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
		p := event.Player
		s.crewCountdown(1, func() { s.crewCourierBoarded(p, owned) })
	})
	s.api.OnCustomEvent("sailing:left", func(payload any) {
		event, ok := payload.(game.SailingLeftPayload)
		if !ok || event.Player == nil || event.Reason != game.LeaveDisembark {
			return
		}
		p := event.Player
		s.crewCountdown(1, func() { s.crewCourierDisembarked(p) })
	})
}
