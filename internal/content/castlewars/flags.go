package castlewars

// Worker B: Castle Wars flags (Flags.CastleWars.js + the flag
// state helpers of Game.CastleWars.js): take the enemy
// standard, score it at your own stand, return your own, pick
// up a dropped one, drop on death/leave/unequip, stepping-
// stone and catapult-corner returns, take-from after a
// three-minute hold, and the enemy-flag hint arrow.
//
// Named gaps: tunnel/rockslide drop tiles (slice 2 tunnels;
// a flag dropped in a tunnel lands on the carrier's tile
// instead of the cleared patch's floor corner, and a blocked
// rockslide does not return it), bracelet damage bonus
// against the carrier (slice 2).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// cwFlagHoldTicks is the three minutes a teammate must hold
// the standard before take-from works (Flags FLAG_HOLD_MS).
const cwFlagHoldTicks = 3 * 60 * 5 / 3 // 300

// cwHintHeight is the OSRS hint height byte for a dropped
// flag (Game FLAG_HINT_HEIGHT).
const cwHintHeight = 45

// cwRegisterFlags wires the flag object/player-option hooks.
// Worker A's register.go calls it through the
// state.registerFlags field (assigned in game.go's init).
func (s *state) cwRegisterFlags(api *plugins.Api) {
	s.api = api
	api.OnObjectInteraction(s.cwUseFlagObject)
	api.OnPlayerOption(s.cwTakeFrom)
}

// cwCarrierTeamOf returns the team whose flag p is recorded
// as carrying, banner still equipped or not.
func (s *state) cwCarrierTeamOf(p *game.Player) team {
	if p == nil {
		return teamNone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range []team{teamSaradomin, teamZamorak} {
		if s.flagCarrier[t] == p {
			return t
		}
	}
	return teamNone
}

// cwCarriedFlagTeam is the flag p carries: the equipped
// banner is authoritative for live carries, the tracked
// carrier covers deaths whose item processing stripped the
// banner first (Game dropCarriedFlag).
func (s *state) cwCarriedFlagTeam(p *game.Player) team {
	if p == nil {
		return teamNone
	}
	switch p.Equipment().ItemAt(game.WeaponSlot).ID() {
	case itemSaradominBanner:
		return teamSaradomin
	case itemZamorakBanner:
		return teamZamorak
	}
	return s.cwCarrierTeamOf(p)
}

func (s *state) cwFlagStateOf(t team) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flagState[t]
}

// cwObjectManager resolves the object registry lazily; nil
// means stands/drops cannot spawn (flag state still moves).
func (s *state) cwObjectManager() plugins.ObjectManagerAPI {
	if s.api == nil {
		return nil
	}
	return s.api.GetObjectManager()
}

// cwUpdateFlagStand swaps the stand object at t's stand tile
// (safe standard / empty stand).
func (s *state) cwUpdateFlagStand(t team, objectID int) {
	if om := s.cwObjectManager(); om != nil {
		om.Register(game.NewGameObject(objectID, teams[t].standLocation,
			teams[t].standType, teams[t].standFace, nil), true)
	}
}

func (s *state) cwRemoveDroppedFlagObject(t team) {
	s.mu.Lock()
	loc := s.flagDropLoc[t]
	s.mu.Unlock()
	if om := s.cwObjectManager(); om != nil && loc != (game.Location{}) {
		om.Deregister(game.NewGameObject(teams[t].droppedFlagObjectID, loc, 10, 0, nil), true)
	}
}

// cwRestoreFlagToBase returns t's flag to its stand.
func (s *state) cwRestoreFlagToBase(t team) {
	if t == teamNone {
		return
	}
	s.cwRemoveDroppedFlagObject(t)
	s.mu.Lock()
	s.flagState[t] = flagSafe
	s.flagCarrier[t] = nil
	s.flagDropLoc[t] = game.Location{}
	s.mu.Unlock()
	s.cwUpdateFlagStand(t, teams[t].safeStandID)
	s.updateOverlays()
	s.cwUpdateFlagHints()
}

// cwResetFlags restores both flags and clears every hint
// (match start/end).
func (s *state) cwResetFlags() {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		s.cwRestoreFlagToBase(t)
	}
	s.mu.Lock()
	players := make([]*game.Player, 0, len(s.inGame))
	for p := range s.inGame {
		players = append(players, p)
	}
	s.mu.Unlock()
	for _, p := range players {
		cwClearHint(p)
	}
}

// cwClearWeaponBanner removes a banner from the weapon slot
// (Game clearWeaponSlot, banner-only so a desynced state
// never deletes a real weapon).
func cwClearWeaponBanner(p *game.Player) {
	eq := p.Equipment()
	id := eq.ItemAt(game.WeaponSlot).ID()
	if id != itemSaradominBanner && id != itemZamorakBanner {
		return
	}
	eq.Set(game.WeaponSlot, game.NewItem(-1, 0))
	eq.RefreshItems()
	eq.SendWornInventory()
}

// cwCarryFlag puts t's banner in p's hands (Game carryFlag).
func (s *state) cwCarryFlag(p *game.Player, t team) {
	p.GetCombat().Reset()
	p.GetCombat().SetCastSpell(nil)
	s.mu.Lock()
	s.flagState[t] = flagCarried
	s.flagCarrier[t] = p
	s.flagDropLoc[t] = game.Location{}
	s.mu.Unlock()
	p.SetAttribute(cwFlagHeldAttr, s.cycle())
	eq := p.Equipment()
	eq.Set(game.WeaponSlot, game.NewItem(teams[t].bannerID, 1))
	eq.RefreshItems()
	eq.SendWornInventory()
	s.updateOverlays()
	s.cwUpdateFlagHints()
}

// cwFreeHands unequips weapon and shield so p can take a
// standard (Flags freeHands). A worn stack that joins the
// same inventory stack needs no free slot.
func (s *state) cwFreeHands(p *game.Player) bool {
	if s.cwCarriedFlagTeam(p) != teamNone {
		p.SendMessage("You are already carrying a standard.")
		return false
	}
	eq, inv := p.Equipment(), p.Inventory()
	var slots []int
	needed := 0
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
		item := eq.ItemAt(slot)
		if item.ID() <= 0 {
			continue
		}
		slots = append(slots, slot)
		if !cwJoinsInventoryStack(p, item) {
			needed++
		}
	}
	if inv.GetFreeSlots() < needed {
		spaces := "two free inventory spaces"
		if needed == 1 {
			spaces = "one free inventory space"
		}
		p.SendMessage("You need " + spaces + " to take the standard.")
		return false
	}
	for _, slot := range slots {
		item := eq.ItemAt(slot).Clone()
		eq.SwitchItems(inv, &item, false, false)
		if eq.ItemAt(slot).ID() > 0 {
			// The normal unequip refused (can-unequip hooks /
			// stack cap upstream); fail closed.
			return false
		}
	}
	eq.RefreshItems()
	eq.SendWornInventory()
	inv.RefreshItems()
	return true
}

func cwJoinsInventoryStack(p *game.Player, item game.Item) bool {
	defs := p.ItemDefinitions()
	if defs == nil || !defs.IsStackable(item.ID()) {
		return false
	}
	return p.Inventory().GetAmount(item.ID()) > 0
}

// cwCaptureFlag takes t's standard from its stand.
func (s *state) cwCaptureFlag(p *game.Player, t team) {
	if s.cwFlagStateOf(t) != flagSafe || !s.cwFreeHands(p) {
		return
	}
	s.cwUpdateFlagStand(t, teams[t].emptyStandID)
	s.cwCarryFlag(p, t)
}

// cwReturnCarriedFlag scores or returns the carried standard
// at p's own stand (Flags returnCarriedFlag). Scoring does
// not require p's own flag to be home.
func (s *state) cwReturnCarriedFlag(p *game.Player) {
	part := s.participantOf(p)
	if part == nil {
		return
	}
	carried := s.cwCarriedFlagTeam(p)
	if carried == teamNone {
		p.SendMessage(teams[part.team].name + " wants the other team's standard!")
		return
	}
	cwClearWeaponBanner(p)
	s.cwRestoreFlagToBase(carried)
	if carried == part.team {
		p.SendMessage("Returned the " + cwLower(teams[carried].name) + " flag!")
		return
	}
	s.mu.Lock()
	s.scores[part.team]++
	s.mu.Unlock()
	p.SendMessage("The team of " + teams[part.team].name + " scores 1 point!")
	s.updateOverlays()
}

// cwPickupDroppedFlag picks up t's dropped standard; an own
// flag dropped inside its own castle (or on its catapult
// corner) returns straight home instead.
func (s *state) cwPickupDroppedFlag(p *game.Player, t team) {
	if s.cwFlagStateOf(t) != flagDropped {
		return
	}
	part := s.participantOf(p)
	if part == nil {
		return
	}
	s.mu.Lock()
	dropLoc := s.flagDropLoc[t]
	s.mu.Unlock()
	if t == part.team && (cwInsideCastle(p.Location(), t) || cwCatapultReturnTeam(dropLoc) == t) {
		s.cwRestoreFlagToBase(t)
		p.SendMessage("Returned the " + cwLower(teams[t].name) + " flag!")
		return
	}
	if !s.cwFreeHands(p) {
		return
	}
	s.cwRemoveDroppedFlagObject(t)
	s.cwCarryFlag(p, t)
}

// cwReturnOwnFlagInCastle returns an own standard as soon as
// its carrier enters the castle (per-tick processor upstream).
func (s *state) cwReturnOwnFlagInCastle(p *game.Player) {
	part := s.participantOf(p)
	if part == nil {
		return
	}
	if carried := s.cwCarriedFlagTeam(p); carried == part.team &&
		cwInsideCastle(p.Location(), carried) {
		s.cwReturnCarriedFlag(p)
	}
}

// cwUseFlagObject routes stand/dropped-standard clicks
// (Flags useFlagObject).
func (s *state) cwUseFlagObject(e *plugins.ObjectInteractionEvent) {
	standTeam, isStand := standTeams[e.ObjectID]
	droppedTeam, isDropped := droppedFlagTeams[e.ObjectID]
	if !isStand && !isDropped {
		return
	}
	e.Handled = true
	if !s.isPlaying(e.Player) {
		return
	}
	switch {
	case isDropped:
		s.cwPickupDroppedFlag(e.Player, droppedTeam)
	case s.teamOf(e.Player) == standTeam:
		s.cwReturnCarriedFlag(e.Player)
	default:
		s.cwCaptureFlag(e.Player, standTeam)
	}
}

// cwDropFlagForWeapon drops a carried standard when a weapon
// or shield is equipped/unequipped over it; reports whether
// it dropped (Flags dropFlagForWeapon).
func (s *state) cwDropFlagForWeapon(p *game.Player, slot int) bool {
	if slot != game.WeaponSlot && slot != game.ShieldSlot {
		return false
	}
	if s.participantOf(p) == nil || s.cwCarriedFlagTeam(p) == teamNone {
		return false
	}
	s.dropCarriedFlag(p)
	return true
}

// dropCarriedFlag drops p's carried standard where p stands,
// returning it home from the stepping stones or (own flag)
// a catapult corner (Game dropCarriedFlag).
func (s *state) dropCarriedFlag(p *game.Player) {
	if p == nil {
		return
	}
	t := s.cwCarriedFlagTeam(p)
	if t == teamNone {
		return
	}
	if s.cwFlagStateOf(t) != flagCarried {
		s.mu.Lock()
		s.flagCarrier[t] = nil
		s.mu.Unlock()
		return
	}
	cwClearWeaponBanner(p)
	loc := p.Location()
	if tile, ok := s.tunnelFlagDropTile(loc); ok {
		loc = tile
	}
	if cwIsSteppingStone(loc) || (t == s.teamOf(p) && cwCatapultReturnTeam(loc) == t) {
		s.cwRestoreFlagToBase(t)
		return
	}
	s.cwPlaceDroppedFlag(t, p, loc)
}

// cwPlaceDroppedFlag puts t's dropped standard object on loc.
// One standard per team; if the other flag already lies on
// the tile, the dropper's own flag returns home instead of
// stacking under it (Game placeDroppedFlag).
func (s *state) cwPlaceDroppedFlag(t team, p *game.Player, loc game.Location) {
	s.cwRemoveDroppedFlagObject(t)
	other := t.opposing()
	s.mu.Lock()
	otherDropped := s.flagState[other] == flagDropped && s.flagDropLoc[other] == loc
	s.mu.Unlock()
	if otherDropped {
		own := s.teamOf(p)
		if own != teamNone {
			s.cwRestoreFlagToBase(own)
			if t == own {
				return
			}
		}
	}
	s.mu.Lock()
	s.flagState[t] = flagDropped
	s.flagCarrier[t] = nil
	s.flagDropLoc[t] = loc
	s.mu.Unlock()
	if om := s.cwObjectManager(); om != nil {
		om.Register(game.NewGameObject(teams[t].droppedFlagObjectID, loc, 10, 0, nil), true)
	}
	s.updateOverlays()
	s.cwUpdateFlagHints()
}

// cwTakeFrom is the Take-from player option: a teammate who
// has held the enemy standard for three minutes can hand it
// over at arm's length (Flags takeFrom). The upstream
// movement/clipping check (RegionManager.canMovestart) has
// no Go equivalent yet; adjacency + same plane is the seam.
func (s *state) cwTakeFrom(e *plugins.PlayerOptionEvent) {
	if e.Option != takeFromOptionSlot || !s.isPlaying(e.Player) {
		return
	}
	e.Handled = true
	p, target := e.Player, e.Target
	a, b := s.participantOf(p), s.participantOf(target)
	if a == nil || b == nil || a.team != b.team {
		return
	}
	flagTeam := s.cwCarriedFlagTeam(target)
	if flagTeam == teamNone || flagTeam == a.team {
		return
	}
	heldSince, _ := target.GetAttribute(cwFlagHeldAttr).(int64)
	if s.cycle()-heldSince < cwFlagHoldTicks {
		p.SendMessage("Your teammate must hold the standard for three minutes before you can take it.")
		return
	}
	from, to := p.Location(), target.Location()
	if from.Z != to.Z || abs(from.X-to.X)+abs(from.Y-to.Y) > 1 {
		return
	}
	if !s.cwFreeHands(p) {
		return
	}
	cwClearWeaponBanner(target)
	s.cwCarryFlag(p, flagTeam)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func cwLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// cwIsSteppingStone reports whether loc is on either
// stepping-stone crossing (Game isSteppingStone).
func cwIsSteppingStone(loc game.Location) bool {
	return (loc.X >= 2418 && loc.X <= 2420 && loc.Y >= 3122 && loc.Y <= 3125) ||
		(loc.X >= 2377 && loc.X <= 2378 && loc.Y >= 3084 && loc.Y <= 3088)
}

// cwCatapultReturnTeam returns the team whose catapult corner
// loc is, or teamNone (Game catapultReturnTeam).
func cwCatapultReturnTeam(loc game.Location) team {
	if loc.Z != 0 {
		return teamNone
	}
	switch loc {
	case game.Location{X: 2383, Y: 3116}, game.Location{X: 2384, Y: 3116},
		game.Location{X: 2385, Y: 3116}, game.Location{X: 2387, Y: 3118},
		game.Location{X: 2387, Y: 3119}:
		return teamZamorak
	case game.Location{X: 2412, Y: 3088}, game.Location{X: 2412, Y: 3089},
		game.Location{X: 2414, Y: 3091}, game.Location{X: 2415, Y: 3091},
		game.Location{X: 2416, Y: 3091}:
		return teamSaradomin
	}
	return teamNone
}

// cwInsideCastle reports whether loc is inside t's castle
// interior, bounded by the doors (Game isInsideCastle).
func cwInsideCastle(loc game.Location, t team) bool {
	if loc.Z < 0 || loc.Z > 3 {
		return false
	}
	if t == teamSaradomin {
		return loc.X >= 2415 && loc.X <= 2432 && loc.Y >= 3072 && loc.Y <= 3087
	}
	return loc.X >= 2368 && loc.X <= 2384 && loc.Y >= 3120 && loc.Y <= 3136
}

// cwUpdateFlagHints sends each participant the hint arrow
// for the enemy standard: overhead on its carrier, on its
// tile when dropped, cleared when safe (Game updateFlagHint).
// The last key sent is kept on the player so a stationary
// flag does not spam packets; unlike upstream there is no
// periodic resend if another system clears the arrow.
func (s *state) cwUpdateFlagHints() {
	s.mu.Lock()
	if s.phase != phasePlaying {
		s.mu.Unlock()
		return
	}
	type entry struct {
		p    *game.Player
		part *participant
	}
	entries := make([]entry, 0, len(s.inGame))
	for p, part := range s.inGame {
		entries = append(entries, entry{p, part})
	}
	flagState, flagCarrier, flagDropLoc := s.flagState, s.flagCarrier, s.flagDropLoc
	s.mu.Unlock()
	for _, e := range entries {
		enemy := e.part.team.opposing()
		var key string
		var packet []byte
		switch {
		case flagState[enemy] == flagCarried && flagCarrier[enemy] != nil:
			carrier := flagCarrier[enemy]
			key = "p:" + itoa(carrier.GetIndex())
			packet = protocol.EncodeHintArrow(3, carrier.GetIndex(), 0, 0, 0)
		case flagState[enemy] == flagDropped:
			loc := flagDropLoc[enemy]
			key = "t:" + itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
			packet = protocol.EncodeHintArrow(2, loc.X, loc.Y, cwHintHeight, (2<<2)|(loc.Z&0x03))
		default:
			cwClearHint(e.p)
			continue
		}
		if prev, _ := e.p.GetAttribute(cwHintAttr).(string); prev == key {
			continue
		}
		e.p.SetAttribute(cwHintAttr, key)
		cwSendPacket(e.p, packet)
	}
}
