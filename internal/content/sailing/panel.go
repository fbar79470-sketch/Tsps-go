// The sailing sidepanel (Panel.Sailing.js +
// Sidepanel.Sailing.js): the boarded varbits and the panel
// on the combat tab, applied whenever Sailing puts a player
// aboard and cleared whenever they leave; off a boat, the
// combat tab offers the sidepanel as the Sailing side panel
// setting says.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// panelState is slice A's panel state: the supplied
// (shipyard-shown) panel per player.
type panelState struct {
	supplied map[*game.Player]*suppliedPanel
}

// suppliedPanel is one shipyard-shown boat's panel lease
// (Panel.Sailing.js suppliedPanels).
type suppliedPanel struct {
	boat           *game.Boat
	profile        *StaticShipSailingRow
	stats          BoatStats
	controlVarbits []int
}

// boardSuppliedPanelRequest is the sailing:board-supplied-
// panel payload: the shipyard asks for the shown boat's
// panel; Accepted reports whether it was granted.
type boardSuppliedPanelRequest struct {
	Player   *game.Player
	Boat     *game.Boat
	Stopped  bool
	Accepted bool
}

// leaveSuppliedPanelRequest is the sailing:leave-supplied-
// panel payload.
type leaveSuppliedPanelRequest struct {
	Player *game.Player
	Boat   *game.Boat
	Reason string
}

const (
	// sidePanelSetting is All Settings' "Sailing side panel"
	// row (Panel.Sailing.js:43).
	sidePanelSetting = 454
	// sidePanelOnlyOnBoat is its "Only show on boat" option.
	sidePanelOnlyOnBoat = 1
	// offBoatSidepanelStage is the Pandemonium stage from
	// which the combat tab offers the sidepanel off a boat.
	offBoatSidepanelStage = 6
)

const backOnShore = "You find yourself back on shore."

const (
	combatOptionsGroup       = 593
	viewSailingOptionsChild  = 48
	viewCombatOptionsChild   = 1
	viewCombatOptionsMaxSlot = 12
)

const (
	ifEventOp1        = 1 << 1
	ifEventOp1ToOp4   = ifEventOp1 | (1 << 2) | (1 << 3) | (1 << 4)
	ifEventTgtNPC     = 1 << 12
	ifEventTgtPlayer  = 1 << 14
	facilitiesNPCTgt  = 26
	crewPlayerTgt     = 10
	crewPlayerTgtMax  = 1
	crewPickerChild   = 20
	crewPickerBack    = 29
	crewPickerBackMax = 11
	crewRadioChild    = 38
	crewRadioMax      = 3
)

const varbitSidepanelTabs = 19152

const (
	sidepanelTabFacilities = 0
	sidepanelTabStats      = 1
	sidepanelTabCrew       = 2
)

var sidepanelTabChildren = map[int]int{
	33: sidepanelTabFacilities,
	34: sidepanelTabStats,
	35: sidepanelTabCrew,
}

// hotspotVarbits are the sidepanel's facility hotspot
// varbits (Sidepanel.Sailing.js:16-20).
var hotspotVarbits = func() []int {
	out := make([]int, 0, 13)
	for hotspot := 0; hotspot < 11; hotspot++ {
		out = append(out, varbitSidepanelFacilityHotspot+hotspot)
	}
	return append(out, 20185, 20186)
}()

// descriptionVarbits is every varbit describeBoat sets, to
// clear when the panel goes (Sidepanel.Sailing.js:40-45).
var descriptionVarbits = func() []int {
	out := append([]int{}, hotspotVarbits...)
	out = append(out,
		varbitSidepanelFacilitySail, varbitSidepanelFacilityHelm,
		varbitSidepanelFacilityKeel, varbitSidepanelFacilityHull,
		varbitSidepanelFacilityTrim, 19169, 19170,
		varbitSidepanelStormResist, varbitSidepanelRapidResist,
		varbitSidepanelFetidResist, varbitSidepanelCrystalResist, 19255,
		varbitSidepanelBoatHPMax, varbitSidepanelBoatHP,
		varbitSidepanelBaseSpeed, varbitSidepanelSpeedCap,
		varbitSidepanelSpeedBoostDur, varbitSidepanelAcceleration,
	)
	return out
}()

// leftVarbits is everything reset when leaving a boat
// (Panel.Sailing.js:111-124).
var leftVarbits = func() []int {
	out := []int{
		varbitBoardedBoat, varbitBoardedBoatWorld, varbitBoardedBoatType,
		varbitPlayerIsOnPlayerBoat, varbitBoatSpawned, varbitFacilityLockedIn,
		varbitSidepanelVisible, varbitSidepanelVisibleFromTab,
		varbitSidepanelBoatMoveMode, varbitSidepanelSailToggled,
		varbitSidepanelPlayerAtHelm,
	}
	return append(out, descriptionVarbits...)
}()

// ownBoatVarbits describe the player's own boats, which a
// guest keeps as they were (Panel.Sailing.js:96-101).
var ownBoatVarbits = []int{
	varbitBoatSpawned, varbitLastPersonalBoatBoarded,
	varbitPreviousBoatDataSlot, varbitPreviousBoatTypeID,
}

// sidepanelStats is a boat's stats as the panel shows them:
// the parts' stats, with the per-style defence from the
// type row (Sidepanel.Sailing.js statsOf).
type sidepanelStats struct {
	BoatStats
	defence map[string]int
}

func (s *shared) statsOf(row *BoatTypeRow, owned *game.OwnedBoat) sidepanelStats {
	stats := sidepanelStats{defence: map[string]int{
		"defence":               row.Stats.Defence,
		"stabDefence":           row.Stats.StabDefence,
		"slashDefence":          row.Stats.SlashDefence,
		"crushDefence":          row.Stats.CrushDefence,
		"magicDefence":          row.Stats.MagicDefence,
		"heavyRangedDefence":    row.Stats.HeavyRangedDefence,
		"standardRangedDefence": row.Stats.StandardRangedDefence,
		"lightRangedDefence":    row.Stats.LightRangedDefence,
	}}
	if s.tables != nil {
		stats.BoatStats = s.tables.boatStats(owned)
	}
	stats.defence["armour"] = stats.Armour
	return stats
}

// describeBoat is the varbits describing a boat: facility
// hotspots, part tiers, stats and resistances
// (Sidepanel.Sailing.js:82-97).
func (s *shared) describeBoat(row *BoatTypeRow, owned *game.OwnedBoat) map[int]int {
	values := map[int]int{}
	var facilities []int
	if s.tables != nil {
		facilities = s.tables.facilitiesOf(owned)
	}
	for hotspot, varbit := range hotspotVarbits {
		value := 0
		if hotspot < len(facilities) {
			value = facilities[hotspot]
		}
		values[varbit] = value
	}
	tiers := partTiers(owned)
	values[varbitSidepanelFacilitySail] = tiers.Sail
	values[varbitSidepanelFacilityHelm] = tiers.Steering
	values[varbitSidepanelFacilityKeel] = tiers.Keel
	values[varbitSidepanelFacilityHull] = tiers.Hull
	values[varbitSidepanelFacilityTrim] = tiers.Trim
	values[19169] = tiers.Flag
	values[19170] = tiers.Brazier
	stats := s.statsOf(row, owned)
	s.describeStats(values, stats.BoatStats)
	hp := stats.Hitpoints - int(owned.Damage)
	if hp < 0 {
		hp = 0
	}
	values[varbitSidepanelBoatHP] = hp
	return values
}

// describeStats writes the resistance and stat varbits
// (Sidepanel.Sailing.js RESISTANCE_VARBITS + STAT_VARBITS).
func (s *shared) describeStats(values map[int]int, stats BoatStats) {
	values[varbitSidepanelStormResist] = stats.StormResistance
	values[varbitSidepanelRapidResist] = stats.RapidResistance
	values[varbitSidepanelFetidResist] = 0
	values[varbitSidepanelCrystalResist] = stats.CrystalFleckedResistance
	values[19255] = stats.IcySeasResistance
	values[varbitSidepanelBoatHPMax] = stats.Hitpoints
	values[varbitSidepanelBoatHP] = stats.Hitpoints
	values[varbitSidepanelBaseSpeed] = stats.BaseSpeed
	values[varbitSidepanelSpeedCap] = stats.SpeedCap
	values[varbitSidepanelSpeedBoostDur] = stats.SpeedBoostDuration
	values[varbitSidepanelAcceleration] = stats.Acceleration
}

// boatVarps is the varps describing a boat: its type and
// defence stats (Sidepanel.Sailing.js:100-105).
func (s *shared) boatVarps(row *BoatTypeRow, owned *game.OwnedBoat) map[int]int {
	varps := map[int]int{varpSidepanelBoatType: row.SidepanelBoatType}
	stats := s.statsOf(row, owned)
	for name, varp := range varpSidepanelDefence {
		varps[varp] = stats.defence[name]
	}
	return varps
}

// describeSuppliedBoat describes a supplied ship, which has
// a UI description, not an owned boat's saved parts or slot
// (Sidepanel.Sailing.js:108-118).
func (s *shared) describeSuppliedBoat(stats BoatStats, hitpoints, maxHitpoints int) map[int]int {
	values := map[int]int{}
	for _, id := range descriptionVarbits {
		values[id] = 0
	}
	s.describeStats(values, stats)
	values[varbitSidepanelBoatHPMax] = maxHitpoints
	hp := hitpoints
	if hp < 0 {
		hp = 0
	}
	if hp > maxHitpoints {
		hp = maxHitpoints
	}
	values[varbitSidepanelBoatHP] = hp
	return values
}

// suppliedBoatVarps is a supplied ship's type and defence
// varps (Sidepanel.Sailing.js:120-124).
func (s *shared) suppliedBoatVarps(profile *StaticShipSailingRow, stats BoatStats) map[int]int {
	varps := map[int]int{varpSidepanelBoatType: profile.SidepanelBoatType}
	defence := map[string]int{"armour": stats.Armour}
	for name, varp := range varpSidepanelDefence {
		varps[varp] = defence[name]
	}
	return varps
}

// clearBoatVarps clears the boat varps (Sidepanel.Sailing.
// js:126-130).
func (s *shared) clearBoatVarps(p *game.Player) {
	sendVarp(p, varpSidepanelBoatType, -1)
	for _, varp := range varpSidepanelDefence {
		sendVarp(p, varp, 0)
	}
}

// openSidepanel mounts the sidepanel on the combat tab.
// The varbits and varps are sent before the mount frame, so
// the panel's onLoad sees them — the same client-visible
// order as TS's bundled mount (Sidepanel.Sailing.js:
// 134-155), which sends them inside the open-sub frame
// after applyBoarded already sent them individually.
func (s *shared) openSidepanel(p *game.Player, row *BoatTypeRow, varbits, varps map[int]int) {
	for id, value := range varbits {
		sendVarbit(p, id, value)
	}
	for id, value := range varps {
		sendVarp(p, id, value)
	}
	sendClientScript(p, scriptSidepanelInit,
		game.ClientScriptString(p.GetDisplayName()),
		game.ClientScriptInt(1), game.ClientScriptString(""), game.ClientScriptInt(1))
	sendClientScript(p, scriptSidebuttonSwitch, game.ClientScriptInt(0))
	sendSubInterface(p, combatTabUID, sidepanelGroup, 1)
	sendInterfaceFlags(p, (sidepanelGroup<<16)|viewCombatOptionsChild, 0, viewCombatOptionsMaxSlot, ifEventOp1)
	if row != nil {
		sendInterfaceFlags(p, (sidepanelGroup<<16)|sidepanelFacilitiesChild, 0, row.SidepanelFacilitySlots, ifEventOp1ToOp4)
		sendInterfaceFlags(p, (sidepanelGroup<<16)|facilitiesNPCTgt, 0, row.SidepanelFacilitySlots, ifEventTgtNPC)
		sendInterfaceFlags(p, (sidepanelGroup<<16)|crewPickerChild, 0, row.SidepanelFacilitySlots, ifEventOp1)
	}
	sendInterfaceFlags(p, (sidepanelGroup<<16)|crewPickerBack, 0, crewPickerBackMax, ifEventOp1)
	if row != nil {
		sendInterfaceFlags(p, (sidepanelGroup<<16)|crewPlayerTgt, 0, crewPlayerTgtMax, ifEventTgtPlayer)
	}
	sendInterfaceFlags(p, (sidepanelGroup<<16)|crewRadioChild, 0, crewRadioMax, ifEventOp1)
}

// offBoatCombatTabSidepanel is sailing_sidepanel_visible_
// from_combat_tab off a boat (Panel.Sailing.js:58-60).
func (s *shared) offBoatCombatTabSidepanel(p *game.Player, onlyOnBoat ...int) int {
	only := getVarbit(p, varbitSidePanelOnlyOnBoat)
	if len(onlyOnBoat) > 0 {
		only = onlyOnBoat[0]
	}
	if only != sidePanelOnlyOnBoat && getVarbit(p, varbitSailingIntro) >= offBoatSidepanelStage {
		return 1
	}
	return 0
}

// refreshOffBoatCombatTab follows a setting change off a
// boat (Panel.Sailing.js:63-66).
func (s *shared) refreshOffBoatCombatTab(p *game.Player, onlyOnBoat ...int) {
	if getVarbit(p, varbitBoardedBoat) == 1 {
		return
	}
	sendVarbit(p, varbitSidepanelVisibleFromTab, s.offBoatCombatTabSidepanel(p, onlyOnBoat...))
}

// boardedVarbits are the values from live OSRS boarding
// traces (Panel.Sailing.js:78-94).
func (s *shared) boardedVarbits(row *BoatTypeRow, owned *game.OwnedBoat) map[int]int {
	slot := owned.Slot + 1
	values := s.describeBoat(row, owned)
	values[varbitBoardedBoat] = 1
	values[varbitBoardedBoatWorld] = 1
	values[varbitBoardedBoatType] = row.TypeID
	values[varbitPlayerIsOnPlayerBoat] = 1
	values[varbitBoatSpawned] = slot
	values[varbitLastPersonalBoatBoarded] = slot
	values[varbitPreviousBoatDataSlot] = slot
	values[varbitPreviousBoatTypeID] = row.TypeID
	values[varbitPreloadedAnims] = 1
	values[varbitSidepanelPlayerRole] = roleCaptain
	values[varbitSidepanelPlayersOnBoard] = 1
	values[varbitSidepanelHelmStatus] = helmFree
	values[varbitSidepanelRepairKits] = repairKitUses(owned)
	values[varbitSidepanelVisible] = 1
	values[varbitSidepanelVisibleFromTab] = 1
	values[varbitSidepanelBoatMoveMode] = moveMoored
	return values
}

// guestVarbits are a guest's boarded varbits: the boat's
// description, without the varbits about a boat of their
// own, and not its captain (Panel.Sailing.js:126-133).
func (s *shared) guestVarbits(row *BoatTypeRow, owned *game.OwnedBoat, aboard int) map[int]int {
	values := s.boardedVarbits(row, owned)
	for _, id := range ownBoatVarbits {
		delete(values, id)
	}
	values[varbitSidepanelPlayerRole] = 0
	values[varbitSidepanelPlayersOnBoard] = aboard
	return values
}

// applyBoarded applies the boarded varbits and mounts the
// panel (Panel.Sailing.js:135-144). guestAmong > 0 applies
// the guest form with that head count.
func (s *shared) applyBoarded(p *game.Player, owned *game.OwnedBoat, guestAmong int) {
	row, ok := s.boatType(owned.Type)
	if !ok {
		return
	}
	var values map[int]int
	if guestAmong > 0 {
		values = s.guestVarbits(row, owned, guestAmong)
	} else {
		values = s.boardedVarbits(row, owned)
	}
	s.openSidepanel(p, row, values, s.boatVarps(row, owned))
}

// playersAboard counts the players on a boat's deck
// (Panel.Sailing.js:147-149).
func (s *shared) playersAboard(boat *game.Boat) int {
	manager := s.boatManager()
	if manager == nil {
		return 1
	}
	deck := manager.GetDeck(boat)
	if deck == nil {
		return 1
	}
	return len(deck.GetPlayers())
}

// updateHeadCount follows guests coming and going for the
// captain (Panel.Sailing.js:152-157).
func (s *shared) updateHeadCount(boat *game.Boat) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	owner := core.OwnerOf(boat)
	if owner != nil && core.InstanceAboard(owner) == boat {
		sendVarbit(owner, varbitSidepanelPlayersOnBoard, s.playersAboard(boat))
	}
}

// onBoarded applies the panel a tick after boarding
// (Panel.Sailing.js:178-194).
func (s *shared) onBoarded(payload any) {
	event, ok := payload.(game.SailingBoardedPayload)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	p := event.Player
	if manager := s.boatManager(); manager != nil && manager.GetBoatAboard(&p.Mobile) == event.Boat {
		delete(s.panelState.supplied, p)
	}
	owned := event.Owned
	boat := event.Boat
	s.later(p, 1, func() {
		if manager := s.boatManager(); manager == nil || manager.GetBoatAboard(&p.Mobile) != boat {
			return
		}
		sendVarbit(p, varbitSidepanelTabs, sidepanelTabFacilities)
		s.applyBoarded(p, &owned, 0)
		s.animateSails(p, boat, "down", "down", false)
	})
}

// onGuestBoarded applies a guest's panel a tick after
// boarding (Panel.Sailing.js:160-173).
func (s *shared) onGuestBoarded(payload any) {
	event, ok := payload.(game.SailingGuestBoardedPayload)
	if !ok || event.Player == nil || event.Boat == nil {
		return
	}
	p := event.Player
	owned := event.Owned
	boat := event.Boat
	s.later(p, 1, func() {
		core := s.sailingCore()
		if core == nil || core.GuestBoat(p) != boat {
			return
		}
		sendVarbit(p, varbitSidepanelTabs, sidepanelTabFacilities)
		s.applyBoarded(p, &owned, s.playersAboard(boat))
		s.updateHeadCount(boat)
	})
}

// onGuestLeft clears a guest's panel (Panel.Sailing.js:
// 175-179).
func (s *shared) onGuestLeft(payload any) {
	event, ok := payload.(game.SailingGuestLeftPayload)
	if !ok || event.Player == nil {
		return
	}
	s.onLeft(event.Player, event.Boat, string(event.Reason))
	if event.Reason == game.GuestLeaveEvicted {
		event.Player.SendMessage(backOnShore)
	} else if event.Boat != nil {
		s.updateHeadCount(event.Boat)
	}
}

// onLeft clears the panel when leaving a boat
// (Panel.Sailing.js:284-298).
func (s *shared) onLeft(p *game.Player, boat *game.Boat, reason string) {
	if supplied := s.panelState.supplied[p]; supplied != nil {
		if supplied.boat != boat {
			return
		}
		delete(s.panelState.supplied, p)
	}
	if reason == "logout" {
		return
	}
	s.sendBoatVarbits(p)
	for _, id := range leftVarbits {
		sendVarbit(p, id, 0)
	}
	sendVarbit(p, varbitSidepanelVisibleFromTab, s.offBoatCombatTabSidepanel(p))
	s.clearBoatVarps(p)
	p.PerformAnimation(game.ResetAnimationID, 0)
	sendTabInterface(p, 0, 0)
}

// onLeftEvent is the sailing:left handler.
func (s *shared) onLeftEvent(payload any) {
	event, ok := payload.(game.SailingLeftPayload)
	if !ok || event.Player == nil {
		return
	}
	s.onLeft(event.Player, event.Boat, string(event.Reason))
}

// suppliedPanelAboard reports whether a supplied panel's
// boat is still the player's shown boat (Panel.Sailing.js:
// 196-204).
func (s *shared) suppliedPanelAboard(p *game.Player, boat *game.Boat, profile *StaticShipSailingRow) bool {
	if p == nil || boat == nil || profile == nil {
		return false
	}
	if !p.IsRegistered() || hitpointsOf(p) <= 0 || p.IsDying() {
		return false
	}
	if getVarbit(p, varbitShipyardMode) != 0 {
		return false
	}
	if !boat.Static || !boat.OwnerOnly || boat.OwnerPlayerID != p.GetIndex() {
		return false
	}
	manager := s.boatManager()
	if manager == nil || manager.GetBoat(boat.EntityIndex) != boat || manager.GetBoatAboard(&p.Mobile) != boat {
		return false
	}
	return s.suppliedBoatProfile(boat) == profile
}

func (s *shared) currentSuppliedPanel(p *game.Player, record *suppliedPanel) bool {
	return s.panelState.supplied[p] == record && s.suppliedPanelAboard(p, record.boat, record.profile)
}

// applySuppliedPanel mounts a supplied panel, reading the
// live control state (Panel.Sailing.js:210-221).
func (s *shared) applySuppliedPanel(p *game.Player, record *suppliedPanel) bool {
	if !s.currentSuppliedPanel(p, record) {
		return false
	}
	ship := s.staticShip(record.boat.EntityIndex)
	if ship == nil {
		return false
	}
	values := s.describeSuppliedBoat(record.stats, ship.hitpoints, ship.maxHitpoints)
	for _, id := range record.controlVarbits {
		values[id] = getVarbit(p, id)
	}
	row := &BoatTypeRow{SidepanelBoatType: record.profile.SidepanelBoatType, SidepanelFacilitySlots: record.profile.SidepanelFacilitySlots}
	s.openSidepanel(p, row, values, s.suppliedBoatVarps(record.profile, record.stats))
	return true
}

// boardSuppliedPanel grants the shipyard-shown boat's panel
// (Panel.Sailing.js:224-268).
func (s *shared) boardSuppliedPanel(payload any) {
	event, ok := payload.(*boardSuppliedPanelRequest)
	if !ok || event == nil {
		return
	}
	event.Accepted = false
	p, boat := event.Player, event.Boat
	profile := s.suppliedBoatProfile(boat)
	if p == nil || boat == nil || profile == nil || profile.SidepanelBoatType < 0 || profile.TypeID < 0 || profile.SidepanelFacilitySlots < 0 {
		return
	}
	if !s.suppliedPanelAboard(p, boat, profile) {
		return
	}
	if s.tables == nil {
		return
	}
	stats, ok := s.tables.boatStatsForRow(profile.SidepanelBoatType)
	if !ok {
		return
	}
	previous := s.panelState.supplied[p]
	if previous != nil && previous.boat == boat && s.currentSuppliedPanel(p, previous) {
		event.Accepted = true
		return
	}
	atHelm := boat.HelmPlayerID != nil && *boat.HelmPlayerID == p.GetIndex()
	values := map[int]int{
		varbitBoardedBoat:             1,
		varbitBoardedBoatWorld:        1,
		varbitBoardedBoatType:         profile.TypeID,
		varbitPlayerIsOnPlayerBoat:    1,
		varbitSidepanelPlayerRole:     roleCaptain,
		varbitSidepanelPlayersOnBoard: 1,
		varbitSidepanelVisible:        1,
		varbitSidepanelVisibleFromTab: 1,
		varbitFacilityLockedIn:        0,
		varbitSidepanelHelmStatus:     helmFree,
		varbitSidepanelPlayerAtHelm:   0,
		varbitSidepanelBoatMoveMode:   moveMoored,
		varbitSidepanelSailToggled:    0,
	}
	if atHelm {
		values[varbitFacilityLockedIn] = getVarbit(p, varbitFacilityLockedIn)
		values[varbitSidepanelHelmStatus] = helmNavigating
		values[varbitSidepanelPlayerAtHelm] = 1
		values[varbitSidepanelBoatMoveMode] = getVarbit(p, varbitSidepanelBoatMoveMode)
		values[varbitSidepanelSailToggled] = getVarbit(p, varbitSidepanelSailToggled)
	} else if event.Stopped {
		values[varbitSidepanelBoatMoveMode] = moveStopped
	}
	control := make([]int, 0, len(values))
	for id := range values {
		control = append(control, id)
	}
	record := &suppliedPanel{boat: boat, profile: profile, stats: stats, controlVarbits: control}
	s.panelState.supplied[p] = record
	if !s.currentSuppliedPanel(p, record) {
		delete(s.panelState.supplied, p)
		if previous != nil {
			s.panelState.supplied[p] = previous
		}
		return
	}
	for id, value := range values {
		sendVarbit(p, id, value)
	}
	s.later(p, 1, func() { s.applySuppliedPanel(p, record) })
	event.Accepted = true
}

// leaveSuppliedPanel ends a supplied panel lease
// (Panel.Sailing.js:270-279).
func (s *shared) leaveSuppliedPanel(payload any) {
	// Phase 207: Pandemonium emits the map shape
	// {player, boat, reason}; answer it beside the
	// typed request or the panel lease never ends.
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		boat, _ := m["boat"].(*game.Boat)
		reason, _ := m["reason"].(string)
		if p == nil {
			return
		}
		payload = &leaveSuppliedPanelRequest{
			Player: p, Boat: boat, Reason: reason,
		}
	}
	event, ok := payload.(*leaveSuppliedPanelRequest)
	if !ok || event == nil || event.Player == nil {
		return
	}
	record := s.panelState.supplied[event.Player]
	if record == nil || record.boat != event.Boat {
		return
	}
	delete(s.panelState.supplied, event.Player)
	if event.Reason != "logout" {
		for _, id := range record.controlVarbits {
			sendVarbit(event.Player, id, 0)
		}
	}
	s.onLeft(event.Player, event.Boat, event.Reason)
}

// openOffBoatSidepanel mounts the panel describing no boat
// (Panel.Sailing.js:304-308).
func (s *shared) openOffBoatSidepanel(p *game.Player) {
	if getVarbit(p, varbitBoardedBoat) == 1 || s.offBoatCombatTabSidepanel(p) != 1 {
		return
	}
	sendVarbit(p, varbitSidepanelVisible, 1)
	s.openSidepanel(p, nil, map[int]int{varbitSidepanelVisible: 1}, map[int]int{})
}

// showSidepanel mounts the panel for the boat aboard, a
// visited one, or none (Panel.Sailing.js:311-321).
func (s *shared) showSidepanel(p *game.Player) {
	if supplied := s.panelState.supplied[p]; supplied != nil && s.currentSuppliedPanel(p, supplied) {
		sendVarbit(p, varbitSidepanelVisible, 1)
		if s.applySuppliedPanel(p, supplied) {
			return
		}
	}
	core := s.sailingCore()
	if core != nil {
		if core.InstanceAboard(p) != nil {
			if owned := core.ActiveBoat(p); owned != nil {
				s.applyBoarded(p, owned, 0)
				return
			}
		}
		if visited := core.GuestBoat(p); visited != nil {
			if visitedOwned := core.OwnedOf(visited); visitedOwned != nil {
				s.applyBoarded(p, visitedOwned, s.playersAboard(visited))
				return
			}
		}
	}
	s.openOffBoatSidepanel(p)
}

// switchCombatTab swaps the combat tab between the combat
// options and the sailing sidepanel (Panel.Sailing.js:
// 330-340).
func (s *shared) switchCombatTab(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.GroupID == combatOptionsGroup && event.ChildID == viewSailingOptionsChild {
		event.Handled = true
		s.showSidepanel(event.Player)
	} else if event.GroupID == sidepanelGroup && event.ChildID == viewCombatOptionsChild {
		event.Handled = true
		sendVarbit(event.Player, varbitSidepanelVisible, 0)
		game.AssignWeaponInterface(event.Player)
	}
}

// clickTab shows a panel tab (Sidepanel.Sailing.js:68-72).
func (s *shared) clickTab(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || event.GroupID != sidepanelGroup {
		return
	}
	tab, ok := sidepanelTabChildren[event.ChildID]
	if !ok {
		return
	}
	event.Handled = true
	sendVarbit(event.Player, varbitSidepanelTabs, tab)
}

// describeBoatsOnLogin describes owned boats at login
// (Panel.Sailing.js:347-352).
func (s *shared) describeBoatsOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.sendBoatVarbits(event.Player)
	sendVarbit(event.Player, varbitSidepanelVisibleFromTab, s.offBoatCombatTabSidepanel(event.Player))
}

// hitpointsOf reads the player's current hitpoints.
func hitpointsOf(p *game.Player) int {
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// registerPanel wires the panel (Panel.Sailing.js:354-375).
func (s *shared) registerPanel() {
	s.panelState.supplied = map[*game.Player]*suppliedPanel{}
	s.api.OnCustomEvent("sailing:boarded", s.onBoarded)
	s.api.OnCustomEvent("sailing:board-supplied-panel", s.boardSuppliedPanel)
	s.api.OnCustomEvent("sailing:leave-supplied-panel", s.leaveSuppliedPanel)
	s.api.OnCustomEvent("sailing:left", s.onLeftEvent)
	s.api.OnCustomEvent("sailing:guest-boarded", s.onGuestBoarded)
	s.api.OnCustomEvent("sailing:guest-left", s.onGuestLeft)
	s.api.OnPlayerLogin(s.describeBoatsOnLogin)
	s.api.OnCustomEvent("settings:option-chosen", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		settingID, _ := m["settingId"].(int)
		option, _ := m["option"].(int)
		if p != nil && settingID == sidePanelSetting {
			s.refreshOffBoatCombatTab(p, option)
		}
	})
	s.api.OnCustomEvent("quest:stage-changed", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		key, _ := m["key"].(string)
		if p != nil && key == "pandemonium" {
			s.refreshOffBoatCombatTab(p)
		}
	})
	s.api.OnInterfaceActionClick(s.switchCombatTab)
	s.api.OnInterfaceActionClick(s.clickTab)
}

// tabInterfaceSender is the session's tab mount surface.
type tabInterfaceSender interface {
	SendTabInterface(tabID, interfaceID int)
}

func sendTabInterface(p *game.Player, tabID, interfaceID int) {
	if sender, ok := p.Session.(tabInterfaceSender); ok {
		sender.SendTabInterface(tabID, interfaceID)
	}
}
