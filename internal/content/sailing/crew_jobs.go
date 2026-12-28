package sailing

// The crew jobs' work: the helm (crew/Helm.Crew.js),
// repairs (crew/Repair.Crew.js), cannons
// (crew/Cannon.Crew.js) and salvaging hooks
// (crew/Salvage.Crew.js).
//
// Cross-slice seams, until their slices land:
//   - Helm (slice C) owns the player's helm: taking it
//     (steer-by-clicks, camera), trim, and the sail-mode
//     setter. The crew helm here sets the engine state
//     directly (boat.HelmCrew, MoveMode, the sidepanel
//     varbits and sail animations through context.go's
//     helpers) and consumes slice C's sailing:helm-taken
//     and sailing:crew-trim events; slice C's setSailMode
//     should replace crewSetSailMode when it lands.
//   - Sea combat (slice G) owns cannon firing: manByCrew,
//     the gunner targets and holdFire's target clear. The
//     crew cannon here mans the cannon and runs its order
//     buttons and order state (crewCannonOrderOf /
//     crewCannonMannedBy are slice G's read surface);
//     firing itself is slice G's.
//   - Salvaging (slice G) owns the wrecks: the raised-wreck
//     lookup, despawn and distance come through the
//     crewWreck* seams below (nil until wired, when a hook
//     crewmate stands by). Hook tiers, animations and the
//     success chance are read from the transcribed salvage
//     tables and the cache, as Salvaging.Sailing.js does.

import (
	"math"
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Helm (Helm.Crew.js) ---

// Helm.Crew.js:13-19.
const (
	crewSailDelayTicks = 3
	crewHelmLoopTicks  = 10 // Helm.Sailing.js:47
	crewWatching       = "You gain some experience by watching your crew work."
	crewHelmChatter    = 1.0 / 300
)

// Share of a trim's XP by Helmsmanship 1-4
// (Helm.Crew.js:15).
var crewTrimXPShare = []float64{0, 0.4, 0.5, 0.6, 0.7}

// crewIsTrimmed reports whether the boat is mid-trim
// (Trim.Helm.js isTrimmed, slice C). Nil until wired: the
// helm loop then always plays.
var crewIsTrimmed func(boat *game.Boat) bool

// crewClaimHelm gives the helm to the crewmate from the
// order on (Helm.Crew.js:27-30 claimHelm;
// Helm.Sailing.js:338-342 crewTakesHelm: the captain lets
// go of it, the heading settles to the boat's angle).
func (s *shared) crewClaimHelm(p *game.Player, boat *game.Boat, member *crewMember) {
	if boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex() {
		boat.HelmPlayerID = nil
	}
	boat.HelmCrew = &member.npc.Mobile
	boat.Heading = boat.Angle
}

// crewFaceBow faces the helmsman toward the bow, three
// tiles ahead (Helm.Sailing.js:189-192).
func crewFaceBow(npc *game.NPC) {
	at := npc.Location()
	face := game.Location{X: at.X, Y: at.Y - 3, Z: at.Z}
	npc.SetPositionToFace(&face)
}

// crewPlayHelmLoop plays the helm's loop on the crewmate
// and the helm loc (Helm.Sailing.js playHelm "loop": the
// actor's loop animation and the helm loc's).
func (s *shared) crewPlayHelmLoop(p *game.Player, boat *game.Boat, npc *game.NPC) {
	anims, ok := s.boatAnims(boat)
	if !ok {
		return
	}
	npc.PerformAnimation(anims.Helm.Player.Loop, 0)
	s.animateDeckLocs(p, boat, isHelmLoc, anims.Helm.Loop)
}

// crewSailStateName is a move mode's sail state
// (Helm.Crew.js:21-25).
func crewSailStateName(moveMode int) string {
	switch moveMode {
	case moveFull:
		return "full"
	case moveHalf:
		return "half"
	}
	return "down"
}

// crewSetSailMode sets full sail from the crew helm: the
// engine move mode, the sidepanel varbit, the sail cloth
// ops and the sail animation (the slice-C Helm.setSailMode
// surface; see the file header).
func (s *shared) crewSetSailMode(p *game.Player, boat *game.Boat) {
	from := crewSailStateName(getVarbit(p, varbitSidepanelBoatMoveMode))
	boat.MoveMode = game.BoatMoveModeFull
	sendVarbit(p, varbitSidepanelBoatMoveMode, moveFull)
	s.setSailClothOps(p, boat, true, false)
	s.animateSails(p, boat, from, "full", true)
}

// crewStopNavigating stops the boat when nobody steers any
// more (Helm.Sailing.js:305-317, the crew-release half).
func (s *shared) crewStopNavigating(p *game.Player, boat *game.Boat) {
	moveMode := getVarbit(p, varbitSidepanelBoatMoveMode)
	boat.MoveMode = game.BoatMoveModeStopped
	boat.Heading = boat.Angle
	if anims, ok := s.boatAnims(boat); ok {
		s.animateDeckLocs(p, boat, isHelmLoc, anims.Helm.Inactive)
	}
	s.setSailClothOps(p, boat, false, false)
	s.animateSails(p, boat, crewSailStateName(moveMode), "down", true)
	sendVarbit(p, varbitSidepanelBoatMoveMode, moveStopped)
	sendVarbit(p, varbitSidepanelHelmStatus, helmFree)
	sendVarbit(p, varbitSidepanelSailToggled, 0)
}

// crewHelmWork works the helm: the loop, the sails
// (setSail on the order, not when back at the helm after
// boarding), chatter (Helm.Crew.js:32-59).
func (s *shared) crewHelmWork(p *game.Player, boat *game.Boat, member *crewMember, setSail bool) *crewJob {
	npc := member.npc
	crewFaceBow(npc)
	s.crewPlayHelmLoop(p, boat, npc)
	sails := crewSailStateName(getVarbit(p, varbitSidepanelBoatMoveMode))
	s.animateSails(p, boat, sails, sails, false)
	ticks := 0
	task := game.NewTask(1, func(cycle int64) bool {
		if boat.HelmCrew != &npc.Mobile || !npc.IsRegistered() {
			return true
		}
		ticks++
		moveMode := getVarbit(p, varbitSidepanelBoatMoveMode)
		if setSail && ticks == crewSailDelayTicks && (moveMode == moveStopped || moveMode == moveMoored) {
			s.crewSetSailMode(p, boat)
		}
		if ticks%crewHelmLoopTicks == 0 && (crewIsTrimmed == nil || !crewIsTrimmed(boat)) {
			s.crewPlayHelmLoop(p, boat, npc)
		}
		if mathRandFloat64() < crewHelmChatter {
			s.crewSay(npc, member.crew, "helm")
		}
		return false
	})
	s.crewSchedule(task)
	return &crewJob{stop: func() { task.Stop() }}
}

// crewHelmRelease takes the crewmate off the helm
// (Helm.Crew.js:61-69): given another job (stop) the boat
// stops as when a player lets go; the captain taking over
// leaves the sails as they are.
func (s *shared) crewHelmRelease(p *game.Player, boat *game.Boat, member *crewMember, stop bool) {
	if member.npc == nil || boat.HelmCrew != &member.npc.Mobile {
		return
	}
	boat.HelmCrew = nil
	member.npc.PerformAnimation(game.ResetAnimationID, 0)
	if stop && boat.HelmPlayerID == nil {
		s.crewStopNavigating(p, boat)
	}
}

// crewTrimEvent is the "sailing:crew-trim" payload
// {player, npc, xp} (Helm.Crew.js:71-83): a crewmate's
// trim pays the captain a share of the XP by Helmsmanship.
// Slice C's Trim emits it.
type crewTrimEvent struct {
	Player *game.Player
	NPC    *game.NPC
	XP     float64
}

func (s *shared) crewTrimmed(payload any) {
	event, ok := payload.(crewTrimEvent)
	if !ok || event.Player == nil || event.NPC == nil {
		return
	}
	_, member := s.crewMemberFor(event.NPC)
	if member == nil {
		return
	}
	var owned *game.OwnedBoat
	if core := s.sailingCore(); core != nil {
		owned = core.ActiveBoat(event.Player)
	}
	stat := s.crewStatOf(owned, member.crew, crewStatHelmsmanship)
	share := 0.0
	if stat >= 0 && stat < len(crewTrimXPShare) {
		share = crewTrimXPShare[stat]
	}
	if event.XP > 0 && share > 0 {
		grantSailingXP(event.Player, event.XP*share)
		spam(event.Player, crewWatching)
	}
	s.crewSay(event.NPC, member.crew, "trim")
}

// registerCrewHelm wires Helm.Crew.js.
func (s *shared) registerCrewHelm() {
	s.api.OnCustomEvent("sailing:crew-trim", s.crewTrimmed)
}

// --- Repairs (Repair.Crew.js) ---

// Repair.Crew.js:11-14.
const (
	crewRepairTicks  = 5
	crewRepairAnim   = 13252
	crewRepairedLine = "Aye, that's better."
)

// crewBestKit is the hold's best repair kit
// (Repair.Crew.js:16-21).
func crewBestKit(owned *game.OwnedBoat) (kit int, heals int, ok bool) {
	for candidate, candidateHeals := range repairKits {
		if countIn(owned, candidate) > 0 && candidateHeals > heals {
			kit, heals, ok = candidate, candidateHeals, true
		}
	}
	return kit, heals, ok
}

// crewHealBoat repairs the boat by up to amount HP
// (BoatHp.SeaCombat.js heal + sendHitpoints: the damage
// falls, the sidepanel and stored-HP varbits follow).
// Slice G owns the HP-bar NPC; healing shows no hitsplat.
func (s *shared) crewHealBoat(p *game.Player, owned *game.OwnedBoat, amount float64) {
	if owned == nil {
		return
	}
	owned.Damage = math.Max(0, owned.Damage-math.Max(0, amount))
	maxHP := 0
	if s.ready() {
		maxHP = s.tables.boatStats(owned).Hitpoints
	}
	owned.Hitpoints = math.Max(0, float64(maxHP)-owned.Damage)
	sendVarbit(p, varbitSidepanelBoatHP, int(owned.Hitpoints))
	sendVarbit(p, varbitCrewStoredHP0+owned.Slot, int(owned.Hitpoints))
}

// crewRepairWork repairs the boat until the job stops;
// outOfKits runs when the hold runs dry
// (Repair.Crew.js:23-47).
func (s *shared) crewRepairWork(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, outOfKits func()) *crewJob {
	task := game.NewTask(crewRepairTicks, func(cycle int64) bool {
		aboard := false
		for _, candidate := range s.crewAboard(boat) {
			if candidate == member {
				aboard = true
			}
		}
		if !aboard {
			return true
		}
		if core := s.sailingCore(); core == nil || core.InstanceAboard(p) != boat {
			return true
		}
		if owned.Damage <= 0 {
			return false
		}
		kit, heals, ok := crewBestKit(owned)
		if !ok {
			outOfKits()
			return true
		}
		s.takeCargo(owned, 0, kit, 1)
		member.npc.PerformAnimation(crewRepairAnim, 0)
		stat := s.crewStatOf(owned, member.crew, crewStatDeckhandiness)
		bonus := stat - 1
		if bonus < 0 {
			bonus = 0
		}
		s.crewHealBoat(p, owned, float64(heals+bonus))
		sendVarbit(p, varbitSidepanelRepairKits, repairKitUses(owned))
		s.crewEmitCargoChanged(p, owned)
		if s.crewSay(member.npc, member.crew, "repaired") == "" {
			member.npc.ForceChat(crewRepairedLine)
		}
		return false
	})
	s.crewSchedule(task)
	return &crewJob{stop: func() { task.Stop() }}
}

// --- Cannons (Cannon.Crew.js) ---

// Cannon orders (Cannon.SeaCombat.js:61).
const (
	crewCannonCaptainsTarget = 0
	crewCannonAwait          = 1
	crewCannonFireAtWill     = 2
)

// Cannon.Crew.js:15-23.
const (
	crewCannonBusy          = "A player is already working at that facility."
	crewCannonHoldFire      = "Hold fire!"
	crewCannonOrderButton   = 0
	crewCannonHoldButton    = 1
	crewCannonFireAtWillFor = 1000 // Cannon.SeaCombat.js:63 FIRE_AT_WILL_TICKS
)

var crewCannonOrderLines = map[int]string{
	crewCannonCaptainsTarget: "Attack my targets!",
	crewCannonAwait:          "Await further orders!",
	crewCannonFireAtWill:     "Fire at will!",
}

type cannonKey struct {
	boat    *game.Boat
	hotspot int
}

type cannonOrder struct {
	order int
	until int64
}

// crewCannonPlayerAt reports whether the player mans the
// cannon on a hotspot (Cannon.SeaCombat.js playerAt, slice
// G). Nil until wired: no refusal.
var crewCannonPlayerAt func(boat *game.Boat, hotspot int) bool

// crewCannonClearTarget clears a cannon gunner's target
// (Cannon.SeaCombat.js holdFire, slice G). Nil until wired.
var crewCannonClearTarget func(boat *game.Boat, hotspot int)

// crewCannonOn reports a cannon built on a hotspot
// (Cannon.SeaCombat.js cannonOn): the facility there is a
// cannon (crew_facility 8).
func (s *shared) crewCannonOn(boat *game.Boat, hotspot int) bool {
	core := s.sailingCore()
	if core == nil {
		return false
	}
	owned := core.OwnedOf(boat)
	if owned == nil {
		return false
	}
	job, found := s.crewJobAt(owned, crewPositionHotspot0+hotspot)
	return found && job.kind == crewFacilityCannon
}

// crewCannonWork mans the cannon on a hotspot until the
// job stops (Cannon.Crew.js:25-28 manByCrew). The manning
// is recorded for slice G's firing; a player who took the
// cannon while the crewmate walked there keeps it
// (Cannon.SeaCombat.js:419-420).
func (s *shared) crewCannonWork(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, hotspot int) *crewJob {
	if !s.crewCannonOn(boat, hotspot) {
		return nil
	}
	if crewCannonPlayerAt != nil && crewCannonPlayerAt(boat, hotspot) {
		return nil
	}
	key := cannonKey{boat: boat, hotspot: hotspot}
	s.crewState.cannonManned[key] = member
	return &crewJob{stop: func() {
		if s.crewState.cannonManned[key] == member {
			delete(s.crewState.cannonManned, key)
		}
	}}
}

// crewCannonMannedBy returns the crewmate manning a
// cannon, for slice G's firing.
func (s *shared) crewCannonMannedBy(boat *game.Boat, hotspot int) *crewMember {
	return s.crewState.cannonManned[cannonKey{boat: boat, hotspot: hotspot}]
}

// crewCannonRefuseIfManned refuses a cannon order when the
// player mans it (Cannon.Crew.js:30-35).
func (s *shared) crewCannonRefuseIfManned(p *game.Player, boat *game.Boat, hotspot int) bool {
	if crewCannonPlayerAt == nil || !crewCannonPlayerAt(boat, hotspot) {
		return false
	}
	p.SendMessage(crewCannonBusy)
	return true
}

// crewCannonOrderOf is a cannon's current order
// (Cannon.SeaCombat.js orderOf: fire-at-will lapses back
// to the captain's target).
func (s *shared) crewCannonOrderOf(boat *game.Boat, hotspot int) int {
	order, ok := s.crewState.cannonOrders[cannonKey{boat: boat, hotspot: hotspot}]
	if !ok {
		return crewCannonCaptainsTarget
	}
	if order.order == crewCannonFireAtWill && s.cycle() >= order.until {
		return crewCannonCaptainsTarget
	}
	return order.order
}

// crewCannonFollowingVarbit is
// sailing_sidepanel_weapon_n_following_target for a
// hotspot (Common.SeaCombat.js:42 perHotspot(20189, 20203,
// 1, 2): 20189 + hotspot to hotspot 10, then 20203 +
// (hotspot-11)*2).
func crewCannonFollowingVarbit(hotspot int) int {
	if hotspot <= 10 {
		return 20189 + hotspot
	}
	return 20203 + (hotspot-11)*2
}

// crewCannonSetOrder sets a cannon's order and sends its
// sidepanel varbit (Cannon.SeaCombat.js:458-461).
func (s *shared) crewCannonSetOrder(p *game.Player, boat *game.Boat, hotspot, order int) {
	s.crewState.cannonOrders[cannonKey{boat: boat, hotspot: hotspot}] = cannonOrder{
		order: order, until: s.cycle() + crewCannonFireAtWillFor,
	}
	sendVarbit(p, crewCannonFollowingVarbit(hotspot), order)
}

// crewCannonOrderButton handles the cannon row's order
// buttons (Cannon.Crew.js:37-55): button 0 cycles the
// order, button 1 holds fire.
func (s *shared) crewCannonOrderButton(event *plugins.InterfaceActionClickEvent) {
	if event.GroupID != crewSidepanelGroup || event.ChildID != crewFacilitiesChild {
		return
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	row := slot / crewRowButtons
	button := slot % crewRowButtons
	if slot < 0 || row < crewRowHotspot0 || (button != crewCannonOrderButton && button != crewCannonHoldButton) {
		return
	}
	hotspot := row - crewRowHotspot0
	p := event.Player
	core := s.sailingCore()
	if core == nil {
		return
	}
	boat := core.InstanceAboard(p)
	if boat == nil || !s.crewCannonOn(boat, hotspot) {
		return
	}
	event.Handled = true
	if button == crewCannonHoldButton {
		p.ForceChat(crewCannonHoldFire)
		if crewCannonClearTarget != nil {
			crewCannonClearTarget(boat, hotspot)
		}
		return
	}
	next := map[int]int{
		crewCannonCaptainsTarget: crewCannonAwait,
		crewCannonAwait:          crewCannonFireAtWill,
		crewCannonFireAtWill:     crewCannonCaptainsTarget,
	}[s.crewCannonOrderOf(boat, hotspot)]
	s.crewCannonSetOrder(p, boat, hotspot, next)
	p.ForceChat(crewCannonOrderLines[next])
}

// registerCrewCannon wires Cannon.Crew.js.
func (s *shared) registerCrewCannon() {
	s.api.OnInterfaceActionClick(s.crewCannonOrderButton)
}

// --- Salvaging hooks (Salvage.Crew.js) ---

// Salvage.Crew.js:14-21.
const (
	crewSalvageRollTicks = 5
	crewSalvageHoldFull  = "Your crewmate on the salvaging hook cannot salvage as the cargo hold is full."
	crewHookChatter      = 1.0 / 72
	crewHookRange        = 8 // Salvaging.Sailing.js:46 HOOK_RANGE
)

// Share of a salvage's XP by Deckhandiness 1-4
// (Salvage.Crew.js:17).
var crewSalvageXPShare = []float64{0, 0.1, 0.2, 0.3, 0.4}

// crewWreck is a raised wreck as the crew salvage job sees
// it (Shipwrecks.Salvaging.js wreck records).
type crewWreck struct {
	Type       string
	X, Y, Z    int
	Rotation   int
	Generation int
}

// Wreck seams (Shipwrecks.Salvaging.js, slice G): the
// nearest raised wreck, its despawn start, and its
// footprint distance. Nil until wired: no wreck is ever in
// range and the hook crewmate stands by.
var (
	crewRaisedWreckNear   func(x, y, level, rangeTiles int) *crewWreck
	crewWreckStartDespawn func(wreck *crewWreck)
	crewWreckDistanceTo   func(wreck *crewWreck, x, y int) int
)

// crewHookOn is the hook loc on a hotspot of a boat at sea
// (Salvage.Crew.js:27-30): the spec loc on the hotspot's
// tile with shape 10 (Go deck locs carry no hotspot field;
// the tile identifies it).
func (s *shared) crewHookOn(boat *game.Boat, owned *game.OwnedBoat, hotspot int) (game.BoatDeckLoc, bool) {
	manager := s.boatManager()
	if manager == nil || owned == nil || !s.ready() {
		return game.BoatDeckLoc{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return game.BoatDeckLoc{}, false
	}
	hotspots := s.tables.hotspotsOf(owned.Type)
	if hotspot < 0 || hotspot >= len(hotspots) {
		return game.BoatDeckLoc{}, false
	}
	spot := hotspots[hotspot]
	for _, loc := range spec.Locs {
		if loc.X == spot.X && loc.Y == spot.Y && loc.Shape == 10 {
			return loc, true
		}
	}
	return game.BoatDeckLoc{}, false
}

var crewHookNamePattern = regexp.MustCompile(`^(\w+) salvaging hook$`)

// crewHookTierOf is a hook's tier from its name, or -1
// (Salvaging.Sailing.js:94-97).
func (s *shared) crewHookTierOf(locID int) int {
	if !s.ready() || s.tables.defs == nil {
		return -1
	}
	obj := s.tables.defs.GetObject(locID)
	if obj == nil {
		return -1
	}
	match := crewHookNamePattern.FindStringSubmatch(obj.Name)
	if match == nil {
		return -1
	}
	for tier, name := range s.tables.Salvage.HookTiers {
		if name == match[1] {
			return tier
		}
	}
	return -1
}

// crewHookAnims are a hook loc's animations
// (Salvaging.Sailing.js:106-117): the loc's cast/idle/reset
// and the human's, from the loc's own sequence.
type crewHookAnimSet struct {
	locDrop, locIdle, locReset int
	idle, crewDrop             int
}

// crewHookCrewDrop is HOOK_ANIMS' crew cast per hook idle
// sequence (Salvaging.Sailing.js:29-34).
var crewHookCrewDrop = map[int]int{13565: 1179, 13572: 1180, 13579: 1181}

const crewHookDefaultIdle = 13572

func (s *shared) crewHookAnims(locID int) crewHookAnimSet {
	idle := 0
	if s.ready() && s.tables.defs != nil {
		if obj := s.tables.defs.GetObject(locID); obj != nil {
			idle = obj.SeqId
		}
	}
	base := idle
	if _, ok := crewHookCrewDrop[base]; !ok {
		base = crewHookDefaultIdle
	}
	return crewHookAnimSet{
		locDrop: base + 1, locIdle: base + 2, locReset: base + 3,
		idle: base + 5, crewDrop: crewHookCrewDrop[base],
	}
}

// crewSuccessChance is the standard OSRS skilling chance
// (Salvaging.Sailing.js:100-103).
func crewSuccessChance(low, high, level int) float64 {
	clamped := level
	if clamped < 1 {
		clamped = 1
	}
	if clamped > 99 {
		clamped = 99
	}
	return float64(1+int(math.Floor(float64(low*(99-clamped))/98+float64(high*(clamped-1))/98+0.5))) / 256
}

// crewHookTile is where a hook on a deck is in the world
// (Salvaging.Sailing.js:191-194): the hook's deck tile
// turned to the boat's world tile at the boat's level.
func (s *shared) crewHookTile(boat *game.Boat, hook game.BoatDeckLoc) (x, y, level int) {
	x, y = boat.DeckTileToWorld(boat.DeckBaseX()+hook.X, boat.DeckBaseY()+hook.Y)
	return x, y, boat.Level
}

// crewHoldFull reports whether the cargo hold has no room
// for one more of an item (Salvage.Crew.js:32-36).
func (s *shared) crewHoldFull(owned *game.OwnedBoat, itemID int) bool {
	if s.isStackable(itemID) && countIn(owned, itemID) > 0 {
		return false
	}
	for slot := 0; slot < s.capacityOf(owned); slot++ {
		if slot >= len(owned.Cargo) || owned.Cargo[slot] == nil {
			return false
		}
	}
	return true
}

// crewSalvageWork works the hook on a hotspot until the
// job stops (Salvage.Crew.js:38-124).
func (s *shared) crewSalvageWork(p *game.Player, boat *game.Boat, owned *game.OwnedBoat, member *crewMember, hotspot int) *crewJob {
	npc := member.npc
	hook, ok := s.crewHookOn(boat, owned, hotspot)
	if !ok {
		return nil
	}
	tier := s.crewHookTierOf(hook.ID)
	if tier < 0 {
		return nil
	}
	anims := s.crewHookAnims(hook.ID)
	hookRow := BoatLocRow{ID: hook.ID, X: hook.X, Y: hook.Y, Level: hook.Level, Shape: hook.Shape, Rotation: hook.Rotation}
	type session struct {
		wreck      *crewWreck
		wreckType  WreckRow
		generation int
		ticks      int
	}
	var current *session
	full := false
	var refused *crewWreck
	refusedGeneration := -1
	reset := func() {
		current = nil
		npc.PerformAnimation(game.ResetAnimationID, 0)
		s.animateDeckLoc(p, boat, hookRow, anims.locReset)
	}
	job := &crewJob{}
	task := game.NewTask(1, func(cycle int64) bool {
		if !npc.IsRegistered() || member.job != job {
			return true
		}
		atX, atY, atLevel := s.crewHookTile(boat, hook)
		if current == nil {
			if crewRaisedWreckNear == nil {
				return false
			}
			wreck := crewRaisedWreckNear(atX, atY, atLevel, crewHookRange)
			if wreck == nil {
				return false
			}
			wreckType, known := s.tables.Salvage.Wrecks[wreck.Type]
			if !known {
				return false
			}
			if sailingLevel(p) < wreckType.Level {
				if refused != wreck || refusedGeneration != wreck.Generation {
					refused = wreck
					refusedGeneration = wreck.Generation
					s.crewSay(npc, member.crew, "tooComplicated")
					s.animateDeckLoc(p, boat, hookRow, anims.locReset)
				}
				return false
			}
			if s.crewHoldFull(owned, wreckType.Salvage) {
				if !full {
					full = true
					spam(p, crewSalvageHoldFull)
					s.crewSay(npc, member.crew, "holdFull")
				}
				return false
			}
			full = false
			current = &session{wreck: wreck, wreckType: wreckType, generation: wreck.Generation}
			npc.PerformAnimation(anims.crewDrop, 0)
			s.animateDeckLoc(p, boat, hookRow, anims.locDrop)
			if crewWreckStartDespawn != nil {
				crewWreckStartDespawn(wreck)
			}
			return false
		}
		wreck := current.wreck
		distance := 0
		if crewWreckDistanceTo != nil {
			distance = crewWreckDistanceTo(wreck, atX, atY)
		}
		if wreck.Generation != current.generation || wreck.Z != atLevel || distance > crewHookRange {
			reset()
			return false
		}
		current.ticks++
		if current.ticks%crewSalvageRollTicks != 0 {
			return false
		}
		npc.PerformAnimation(anims.idle, 0)
		s.animateDeckLoc(p, boat, hookRow, anims.locIdle)
		if tier >= len(current.wreckType.Success) {
			return false
		}
		success := current.wreckType.Success[tier]
		if mathRandFloat64() >= crewSuccessChance(success[0], success[1], sailingLevel(p)) {
			if mathRandFloat64() < crewHookChatter {
				s.crewSay(npc, member.crew, "hook")
			}
			return false
		}
		if s.storeCargo(owned, current.wreckType.Salvage, 1) == 0 {
			full = true
			spam(p, crewSalvageHoldFull)
			s.crewSay(npc, member.crew, "holdFull")
			reset()
			return false
		}
		s.crewEmitCargoChanged(p, owned)
		s.crewSay(npc, member.crew, "salvaged")
		stat := s.crewStatOf(owned, member.crew, crewStatDeckhandiness)
		share := 0.0
		if stat >= 0 && stat < len(crewSalvageXPShare) {
			share = crewSalvageXPShare[stat]
		}
		if share > 0 {
			grantSailingXP(p, current.wreckType.XP*share)
			spam(p, crewWatching)
		}
		return false
	})
	job.stop = func() {
		task.Stop()
		if current != nil {
			reset()
		}
	}
	s.crewSchedule(task)
	return job
}

// registerCrewSalvage wires Salvage.Crew.js (no hooks of
// its own; the work is Assign's to start).
func (s *shared) registerCrewSalvage() {}
