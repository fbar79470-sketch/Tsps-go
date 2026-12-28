package sailing

// Giving crewmates jobs aboard (crew/Assign.Crew.js): the
// captain's Command on a crewmate opens "Crewmate
// Assignation: <name> (H# P# D#)" with the helm, repairs,
// the boat's crew facilities ("Other facility." when there
// is more than one) and idle, "Current - " marking their
// job; the sidepanel's crew button on a facility row picks
// a crewmate for it instead. A job their stat is too low
// for is refused; otherwise the captain orders them, the
// slot's position varbit is set and the crewmate walks to
// the facility and starts work there.

import (
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Assign.Crew.js:21-45.
const (
	crewBoatTable      = 166
	crewSteeringTable  = 181
	crewFacilityTable  = 176
	crewRowButtons     = 4
	crewRowCrewButton  = 3
	crewRowSails       = 0
	crewRowHelm        = 1
	crewRowRepairs     = 2
	crewRowHotspot0    = 3
	crewWalkTimeout    = 20
	crewNoKits         = "Your crew can only make repairs if the boat has repair kits in its cargo hold."
	crewNoKitsTicks    = 2
	crewNoKitsResumed  = 1
	crewFacilityHook   = 7 // Salvage.Crew.js:14
	crewFacilityCannon = 8 // Cannon.Crew.js:13
)

// Hull repairs need Deckhandiness 1 (Assign.Crew.js:32).
var crewRepairsRequirement = crewRequirement{stat: crewStatDeckhandiness, level: 1, ok: true}

// A hotspot's side names (Assign.Crew.js:34).
var crewSideNames = map[int]string{1: "Starboard side", 3: "Port side"}

// crewRequirement is a crew_stat_requirement pair.
type crewRequirement struct {
	stat  int
	level int
	ok    bool
}

// crewJobSpec is one assignable job: its menu label,
// position, stat requirement, and (for facilities) its
// hotspot, crew_facility kind and side.
type crewJobSpec struct {
	label       string
	position    int
	requirement crewRequirement
	hotspot     int
	kind        int
	side        int
}

// crewDbColumn resolves a cache db column by name, or -1.
func (s *shared) crewDbColumn(table int, name string) int {
	if !s.ready() || s.tables.defs == nil {
		return -1
	}
	id, ok, err := s.tables.defs.GetDbColumn(table, name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// crewBoatField reads a boat type row field (table 166)
// (Assign.Crew.js:54-58 boatField).
func (s *shared) crewBoatField(owned *game.OwnedBoat, name string) int {
	if owned == nil || !s.ready() {
		return 0
	}
	column := s.crewDbColumn(crewBoatTable, name)
	if column < 0 {
		return 0
	}
	row := s.tables.typeRow(owned.Type)
	if row == nil {
		return 0
	}
	return row.Int(column, 0)
}

// crewCapacityOf is how many crewmates a boat holds (table
// 166 crew_capacity: raft 0, skiff 2, sloop 5)
// (Assign.Crew.js:60-63).
func (s *shared) crewCapacityOf(owned *game.OwnedBoat) int {
	return s.crewBoatField(owned, "crew_capacity")
}

// crewRequirementOf reads a row's crew_stat_requirement
// (Assign.Crew.js:65-69).
func (s *shared) crewRequirementOf(table, rowID int) crewRequirement {
	column := s.crewDbColumn(table, "crew_stat_requirement")
	if column < 0 || !s.ready() {
		return crewRequirement{}
	}
	values := colInts(s.tables.dbRow(rowID), column)
	if len(values) < 2 {
		return crewRequirement{}
	}
	return crewRequirement{stat: values[0], level: values[1], ok: true}
}

// crewHelmJob is the helm's job: its label, position and
// Helmsmanship need (Assign.Crew.js:71-80).
func (s *shared) crewHelmJob(owned *game.OwnedBoat) crewJobSpec {
	combined := s.crewBoatField(owned, "combined_navigation") == 1
	job := crewJobSpec{label: "Helm", position: crewPositionHelm, hotspot: -1}
	if combined {
		job.label = "Helm and sails"
		job.position = crewPositionHelmAndSails
	}
	if s.ready() {
		options := s.tables.partOptions(owned.Type, "helm")
		if tier := tierOf(owned, "helm"); tier >= 0 && tier < len(options) {
			job.requirement = s.crewRequirementOf(crewSteeringTable, options[tier])
		}
	}
	return job
}

// crewFacilities lists the facilities on a boat's hotspots
// a crewmate can work, in live's order: by crew_facility
// (wind catchers, cannons, then hooks), starboard before
// port (Assign.Crew.js:82-109).
func (s *shared) crewFacilities(owned *game.OwnedBoat) []crewJobSpec {
	if owned == nil || !s.ready() {
		return nil
	}
	crewColumn := s.crewDbColumn(crewFacilityTable, "crew_facility")
	sided := s.crewBoatField(owned, "same_facilities_port_and_starboard") == 1
	var jobs []crewJobSpec
	for _, spot := range s.tables.hotspotsOf(owned.Type) {
		row := s.tables.facilityAt(owned, spot.ID)
		if row == 0 {
			continue
		}
		requirement := s.crewRequirementOf(crewFacilityTable, row)
		if !requirement.ok {
			continue
		}
		name := s.tables.facilityRequirements(row).Name
		label := name
		if sided {
			if side, ok := crewSideNames[spot.Side]; ok {
				label = side + " " + lowerFirst(name)
			}
		}
		kind := 0
		if crewColumn >= 0 {
			if dbRow := s.tables.dbRow(row); dbRow != nil {
				kind = dbRow.Int(crewColumn, 0)
			}
		}
		jobs = append(jobs, crewJobSpec{
			label: label, position: crewPositionHotspot0 + spot.ID,
			requirement: requirement, hotspot: spot.ID, kind: kind, side: spot.Side,
		})
	}
	sideOrder := func(side int) int {
		switch side {
		case 1:
			return 0
		case 3:
			return 1
		}
		return -1
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].kind != jobs[j].kind {
			return jobs[i].kind > jobs[j].kind
		}
		if sideOrder(jobs[i].side) != sideOrder(jobs[j].side) {
			return sideOrder(jobs[i].side) < sideOrder(jobs[j].side)
		}
		return jobs[i].hotspot < jobs[j].hotspot
	})
	return jobs
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	first := text[0]
	if first >= 'A' && first <= 'Z' {
		return string(first+'a'-'A') + text[1:]
	}
	return text
}

// crewRepairsJob is the repairs job (Assign.Crew.js:111-113).
func crewRepairsJob() crewJobSpec {
	return crewJobSpec{label: "Repairs", position: crewPositionRepairs, requirement: crewRepairsRequirement, hotspot: -1}
}

// crewJobAt is the job at a position on a boat
// (Assign.Crew.js:115-123).
func (s *shared) crewJobAt(owned *game.OwnedBoat, position int) (crewJobSpec, bool) {
	if position == crewPositionHelm || position == crewPositionHelmAndSails || position == crewPositionSails {
		return s.crewHelmJob(owned), true
	}
	if position == crewPositionRepairs {
		return crewRepairsJob(), true
	}
	for _, job := range s.crewFacilities(owned) {
		if job.position == position {
			return job, true
		}
	}
	return crewJobSpec{}, false
}

// crewOptionLabel labels a job in the assignation menu
// (Assign.Crew.js:125-129).
func crewOptionLabel(job crewJobSpec, current bool) string {
	needs := ""
	if job.requirement.ok {
		needs = " (" + crewStatLetters[job.requirement.stat] + itoa(job.requirement.level) + ")"
	}
	prefix := ""
	if current {
		prefix = "Current - "
	}
	return prefix + job.label + needs + "."
}

// crewCommand is the captain's Command on a crewmate: the
// assignation menu (Assign.Crew.js:136-143).
func (s *shared) crewCommand(event *plugins.NpcInteractionEvent) bool {
	boat, member := s.crewMemberFor(event.NPC)
	if member == nil || boat.OwnerPlayerID != event.Player.GetIndex() {
		return false
	}
	owned := s.crewOwnedAboard(event.Player, boat)
	if owned == nil {
		return false
	}
	s.crewOpenMenu(event.Player, boat, owned, member)
	return true
}

// crewOpenMenu opens the assignation menu
// (Assign.Crew.js:166-180).
func (s *shared) crewOpenMenu(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember) {
	title := "Crewmate Assignation: " + member.crew.Name + " (" + s.crewStatLine(member.crew) + ")"
	current := member.position
	facilityJobs := s.crewFacilities(owned)
	choice := func(job crewJobSpec) crewChoice {
		return crewChoice{
			label:  crewOptionLabel(job, job.position == current),
			choose: func() { s.crewOrder(p, boat, owned, member, job) },
		}
	}
	choices := []crewChoice{choice(s.crewHelmJob(owned)), choice(crewRepairsJob())}
	if len(facilityJobs) == 1 {
		choices = append(choices, choice(facilityJobs[0]))
	} else if len(facilityJobs) > 1 {
		choices = append(choices, crewChoice{
			label: "Other facility.",
			choose: func() {
				var facilityChoices []crewChoice
				for _, job := range facilityJobs {
					facilityChoices = append(facilityChoices, choice(job))
				}
				s.crewPrompt(p, title, facilityChoices, 0)
			},
		})
	}
	idle := crewJobSpec{label: "Idle", position: crewPositionIdle, hotspot: -1}
	idleLabel := "Idle."
	if current == crewPositionIdle {
		idleLabel = "Current - Idle."
	}
	choices = append(choices, crewChoice{
		label:  idleLabel,
		choose: func() { s.crewOrder(p, boat, owned, member, idle) },
	})
	s.crewPrompt(p, title, choices, 0)
}

// crewOrderLine is what the captain says giving an order
// (Assign.Crew.js:182-187).
func crewOrderLine(member *crewMember, job crewJobSpec) string {
	if job.position == crewPositionIdle {
		return member.crew.Name + ", take a rest!"
	}
	if job.position == crewPositionRepairs {
		return member.crew.Name + ", make repairs!"
	}
	return member.crew.Name + ", take control of the " + lowerFirst(job.label) + "!"
}

// crewOrder gives a crewmate a job: checks their stat,
// frees the facility, orders them and sends them there
// (Assign.Crew.js:189-206).
func (s *shared) crewOrder(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, job crewJobSpec) {
	if core := s.sailingCore(); core == nil || core.InstanceAboard(p) != boat {
		return
	}
	aboard := false
	for _, candidate := range s.crewAboard(boat) {
		if candidate == member {
			aboard = true
		}
	}
	if !aboard {
		return
	}
	if job.requirement.ok && s.crewStatOf(owned, member.crew, job.requirement.stat) < job.requirement.level {
		p.SendMessage("Your crewmate requires " + itoa(job.requirement.level) + " " + crewStatNames[job.requirement.stat] + " to use that facility.")
		return
	}
	if job.kind == crewFacilityCannon && s.crewCannonRefuseIfManned(p, boat, job.hotspot) {
		return
	}
	if job.position != crewPositionIdle {
		for _, other := range s.crewAboard(boat) {
			if other != member && other.position == job.position {
				s.crewSetPosition(p, boat, other, crewPositionIdle)
			}
		}
	}
	p.ForceChat(crewOrderLine(member, job))
	s.crewSetPosition(p, boat, member, job.position)
}

// crewSetPosition sets a crewmate's position (saved and
// sent) and starts the job there (Assign.Crew.js:208-219).
func (s *shared) crewSetPosition(p *game.Player, boat *game.Boat, member *crewMember, position int) {
	// Ordered to the helm again, they keep it: the boat
	// sails on.
	keepHelm := crewIsHelmPosition(position) && boat.HelmCrew != nil && member.npc != nil && boat.HelmCrew == &member.npc.Mobile
	s.crewStopJob(p, boat, member, keepHelm)
	member.position = position
	s.crewUpdate(p, true, func(saved *crewSaved) {
		saved.positions[member.slot] = position
	})
	sendVarbit(p, varbitCrewSidepanelPos0+member.slot, position)
	s.crewStartJob(p, boat, member, false)
}

// crewStopJob stops a crewmate's job and walk
// (Assign.Crew.js:221-229).
func (s *shared) crewStopJob(p *game.Player, boat *game.Boat, member *crewMember, keepHelm bool) {
	job := member.job
	member.job = nil
	if member.walk != nil {
		member.walk.Stop()
		member.walk = nil
	}
	if job != nil && job.stop != nil {
		job.stop()
	}
	if !keepHelm {
		s.crewHelmRelease(p, boat, member, true)
	}
}

// crewHelmTakenEvent is the "sailing:helm-taken" payload
// {player, boat} (Assign.Crew.js:231-236 helmTaken): the
// captain takes the helm from their crewmate, who goes
// idle. Slice C's Helm emits it when the captain takes the
// helm.
type crewHelmTakenEvent struct {
	Player *game.Player
	Boat   *game.Boat
}

func (s *shared) crewHelmTaken(payload any) {
	event, ok := payload.(crewHelmTakenEvent)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	for _, member := range s.crewAboard(event.Boat) {
		if member.npc != nil && event.Boat.HelmCrew == &member.npc.Mobile {
			s.crewHelmRelease(event.Player, event.Boat, member, false)
			s.crewSetPosition(event.Player, event.Boat, member, crewPositionIdle)
			return
		}
	}
}

// crewFacilityTakenEvent is the "sailing:hook-taken" /
// "sailing:cannon-taken" payload {player, boat, hotspot}
// (Assign.Crew.js:238-242): the captain deploys the
// facility a crewmate works, and the crewmate leaves it.
// Slices G/C emit them.
type crewFacilityTakenEvent struct {
	Player  *game.Player
	Boat    *game.Boat
	Hotspot int
}

func (s *shared) crewFacilityTaken(payload any) {
	event, ok := payload.(crewFacilityTakenEvent)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	for _, member := range s.crewAboard(event.Boat) {
		if member.position == crewPositionHotspot0+event.Hotspot {
			s.crewSetPosition(event.Player, event.Boat, member, crewPositionIdle)
			return
		}
	}
}

// crewWorkTile is where a crewmate works a job
// (Assign.Crew.js:244-269): the helm's stand tile, or the
// deck tile of a hotspot's facility facing out over the
// side (a cannon from the tile inboard of it). Deck-relative
// coordinates; face is the tile to face, when set.
type crewWorkSpot struct {
	x, y    int
	face    *crewTile
	faceBow bool
}

type crewTile struct{ x, y int }

func (s *shared) crewWorkTile(owned *game.OwnedBoat, position int) (crewWorkSpot, bool) {
	row, ok := s.boatType(owned.Type)
	if !ok {
		return crewWorkSpot{}, false
	}
	if crewIsHelmPosition(position) {
		for _, loc := range row.Locs {
			if loc.Helm {
				return crewWorkSpot{x: loc.X + row.HelmStand.X, y: loc.Y + row.HelmStand.Y, faceBow: true}, true
			}
		}
		return crewWorkSpot{}, false
	}
	if position >= crewPositionHotspot0 {
		hotspots := s.tables.hotspotsOf(owned.Type)
		index := position - crewPositionHotspot0
		if index < 0 || index >= len(hotspots) {
			return crewWorkSpot{}, false
		}
		spot := hotspots[index]
		outboard := 0
		if spot.Side == 1 {
			outboard = -1
		} else if spot.Side == 3 {
			outboard = 1
		}
		if job, found := s.crewJobAt(owned, position); found && job.kind == crewFacilityCannon && outboard != 0 {
			return crewWorkSpot{
				x: spot.X - outboard, y: spot.Y,
				face: &crewTile{x: spot.X, y: spot.Y},
			}, true
		}
		work := crewWorkSpot{x: spot.X, y: spot.Y}
		if outboard != 0 {
			work.face = &crewTile{x: spot.X + outboard, y: spot.Y}
		}
		return work, true
	}
	return crewWorkSpot{}, false
}

// crewIsHelmPosition reports a helm position
// (Assign.Crew.js:314-316).
func crewIsHelmPosition(position int) bool {
	return position == crewPositionHelm || position == crewPositionHelmAndSails || position == crewPositionSails
}

// crewStartJob walks a crewmate to their job's tile, then
// starts it; a job with no tile starts where they are.
// resumed: back at a job they had before boarding
// (Assign.Crew.js:271-312).
func (s *shared) crewStartJob(p *game.Player, boat *game.Boat, member *crewMember, resumed bool) {
	owned := s.crewOwnedAboard(p, boat)
	if owned == nil || member.position == crewPositionIdle {
		return
	}
	spot, hasSpot := s.crewWorkTile(owned, member.position)
	begin := func() {
		member.walk = nil
		if hasSpot && spot.face != nil {
			face := game.Location{X: boat.DeckBaseX() + spot.face.x, Y: boat.DeckBaseY() + spot.face.y, Z: 0}
			member.npc.SetPositionToFace(&face)
		}
		member.job = s.crewBeginJob(p, boat, owned, member, resumed)
	}
	// The helm is taken as the order is given.
	if crewIsHelmPosition(member.position) {
		s.crewClaimHelm(p, boat, member)
	}
	if !hasSpot {
		begin()
		return
	}
	target := game.Location{X: boat.DeckBaseX() + spot.x, Y: boat.DeckBaseY() + spot.y, Z: 0}
	npc := member.npc
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	s.crewWalkTo(npc, target, true)
	ticks := 0
	walk := game.NewTask(1, func(cycle int64) bool {
		if !npc.IsRegistered() {
			return true
		}
		aboard := false
		for _, candidate := range s.crewAboard(boat) {
			if candidate == member {
				aboard = true
			}
		}
		if !aboard {
			return true
		}
		here := npc.Location()
		arrived := here.X == target.X && here.Y == target.Y
		ticks++
		if !arrived && ticks < crewWalkTimeout {
			if queue := npc.MovementQueue(); queue != nil && queue.Size() == 0 {
				s.crewWalkTo(npc, target, true)
			}
			return false
		}
		if !arrived {
			s.crewPlaceAt(npc, target)
		}
		npc.SetMovementSteps(1)
		begin()
		return true
	})
	member.walk = walk
	s.crewSchedule(walk)
}

// crewBeginJob is the work itself, once there
// (Assign.Crew.js:318-326): the helm, repairs, salvaging
// hooks and cannons; other facilities are manned only.
func (s *shared) crewBeginJob(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, resumed bool) *crewJob {
	if crewIsHelmPosition(member.position) {
		return s.crewHelmWork(p, boat, member, !resumed)
	}
	if member.position == crewPositionRepairs {
		return s.crewCheckRepairKits(p, boat, owned, member, resumed)
	}
	job, found := s.crewJobAt(owned, member.position)
	if found && job.kind == crewFacilityHook {
		return s.crewSalvageWork(p, boat, owned, member, job.hotspot)
	}
	if found && job.kind == crewFacilityCannon {
		return s.crewCannonWork(p, boat, owned, member, job.hotspot)
	}
	return nil
}

// crewCheckRepairKits sends a repairs crewmate back to
// idle when the hold has no repair kits
// (Assign.Crew.js:328-352).
func (s *shared) crewCheckRepairKits(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, resumed bool) *crewJob {
	if repairKitUses(owned) > 0 {
		return s.crewRepairWork(p, boat, owned, member, func() {
			if member.position != crewPositionRepairs {
				return
			}
			aboard := false
			for _, candidate := range s.crewAboard(boat) {
				if candidate == member {
					aboard = true
				}
			}
			if !aboard {
				return
			}
			p.SendMessage(crewNoKits)
			s.crewSetPosition(p, boat, member, crewPositionIdle)
			s.crewSay(member.npc, member.crew, "noRepairKits")
		})
	}
	ticks := crewNoKitsTicks
	if resumed {
		ticks = crewNoKitsResumed
	}
	task := s.crewCountdown(ticks, func() {
		if member.position != crewPositionRepairs {
			return
		}
		aboard := false
		for _, candidate := range s.crewAboard(boat) {
			if candidate == member {
				aboard = true
			}
		}
		if !aboard {
			return
		}
		p.SendMessage(crewNoKits)
		s.crewSetPosition(p, boat, member, crewPositionIdle)
		s.crewSay(member.npc, member.crew, "noRepairKits")
	})
	return &crewJob{stop: func() { task.Stop() }}
}

// crewOpenPicker opens the sidepanel's crew picker from a
// facility row's crew button (Assign.Crew.js:354-362).
func (s *shared) crewOpenPicker(event *plugins.InterfaceActionClickEvent) {
	if event.GroupID != crewSidepanelGroup || event.ChildID != crewFacilitiesChild {
		return
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	if slot < 0 || slot%crewRowButtons != crewRowCrewButton {
		return
	}
	event.Handled = true
	sendVarbit(event.Player, varbitCrewAssignation, 1)
	sendVarbit(event.Player, varbitCrewAssignationFac, slot/crewRowButtons)
}

// crewRowPosition is a facility row's position
// (Assign.Crew.js:364-368).
func (s *shared) crewRowPosition(owned *game.OwnedBoat, row int) int {
	if row == crewRowSails || row == crewRowHelm {
		return s.crewHelmJob(owned).position
	}
	if row == crewRowRepairs {
		return crewPositionRepairs
	}
	return crewPositionHotspot0 + (row - crewRowHotspot0)
}

// crewPickCrewmate handles the crew picker: a crewmate
// (by slot, from 1) for the facility row, or back
// (Assign.Crew.js:370-384).
func (s *shared) crewPickCrewmate(event *plugins.InterfaceActionClickEvent) {
	if event.GroupID != crewSidepanelGroup {
		return
	}
	if event.ChildID != crewAssignationChild && event.ChildID != crewAssignationBackChild {
		return
	}
	event.Handled = true
	p := event.Player
	row := getVarbit(p, varbitCrewAssignationFac)
	sendVarbit(p, varbitCrewAssignation, 0)
	if event.ChildID == crewAssignationBackChild {
		return
	}
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(p)
	if boat == nil {
		return
	}
	owned := s.crewOwnedAboard(p, boat)
	if owned == nil {
		return
	}
	slot := 0
	if event.HasSlot {
		slot = event.Slot
	}
	var member *crewMember
	for _, candidate := range s.crewAboard(boat) {
		if candidate.slot == slot-1 {
			member = candidate
		}
	}
	if member == nil {
		return
	}
	if job, found := s.crewJobAt(owned, s.crewRowPosition(owned, row)); found {
		s.crewOrder(p, boat, owned, member, job)
	}
}

// registerCrewAssign wires Assign.Crew.js. Upstream
// registers Command on the crewmates' names; the handler
// itself resolves the member from the NPC, so the generic
// NPC interaction surface carries it identically (and the
// name list needs the tables, installed after Register).
func (s *shared) registerCrewAssign() {
	s.api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Command": s.crewCommand,
	})
	s.api.OnInterfaceActionClick(s.crewOpenPicker)
	s.api.OnInterfaceActionClick(s.crewPickCrewmate)
	s.api.OnCustomEvent("sailing:helm-taken", s.crewHelmTaken)
	s.api.OnCustomEvent("sailing:hook-taken", s.crewFacilityTaken)
	s.api.OnCustomEvent("sailing:cannon-taken", s.crewFacilityTaken)
}
