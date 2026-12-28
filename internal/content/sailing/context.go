package sailing

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Shared content helpers: the SailingContent.Sailing.js
// module (constants, dock/name lookups, client senders,
// deck-loc animation, fade) plus the small player helpers
// every slice uses.

// Varbits the sailing content sends (SailingContent
// VARBIT).
const (
	varbitSailingIntro             = 18314 // The Pandemonium is done (50)
	varbitSidePanelOnlyOnBoat      = 18131 // All Settings' "Sailing side panel" (454)
	varbitLastPersonalBoatBoarded  = 18554 // boat slot, from 1
	varbitPlayerIsOnPlayerBoat     = 19104 // gangplank: Board / Disembark
	varbitFacilityLockedIn         = 19105 // helm: Navigate / Stop-navigating (3)
	varbitPreloadedAnims           = 19118
	varbitBoatSpawned              = 19121 // boat slot, from 1
	varbitBoardedBoatWorld         = 19122
	varbitPreviousBoatDataSlot     = 19130 // boat slot, from 1
	varbitBoardedBoat              = 19136
	varbitBoardedBoatType          = 19137 // raft 0, skiff 1, sloop 2
	varbitPreviousBoatTypeID       = 19143
	varbitSidepanelVisible         = 19151
	varbitSidepanelFacilitySail    = 19154
	varbitSidepanelFacilityHelm    = 19155
	varbitSidepanelVisibleFromTab  = 19153
	varbitSidepanelFacilityHotspot = 19156 // hotspot n: + n (0-10)
	varbitSidepanelFacilityKeel    = 19167
	varbitSidepanelFacilityHull    = 19168
	varbitSidepanelFacilityTrim    = 19172
	varbitShipyardMode             = 19173
	varbitSidepanelSailToggled     = 19174
	varbitSidepanelBoatMoveMode    = 19175
	varbitSidepanelHelmStatus      = 19176
	varbitSidepanelBoatHPMax       = 19177
	varbitSidepanelBoatHP          = 19181
	varbitSidepanelPlayerAtHelm    = 19205
	varbitSidepanelRepairKits      = 19210 // repair kit uses in the cargo hold: 5 per kit
	varbitSidepanelPlayerRole      = 19233
	varbitSidepanelPlayersOnBoard  = 19235
	varbitSidepanelStormResist     = 19248
	varbitSidepanelRapidResist     = 19249
	varbitSidepanelBaseSpeed       = 19250
	varbitSidepanelSpeedCap        = 19251
	varbitSidepanelFetidResist     = 19252
	varbitSidepanelCrystalResist   = 19253
	varbitSidepanelSpeedBoostDur   = 19256
	varbitSidepanelAcceleration    = 19257
	varbitMinimapState             = 6719
)

const varpSidepanelBoatType = 5117

// The sidepanel's boat defence stats, by stats field in
// boats.json.
var varpSidepanelDefence = map[string]int{
	"defence":               5147,
	"armour":                5148,
	"stabDefence":           5159,
	"slashDefence":          5160,
	"crushDefence":          5161,
	"magicDefence":          5162,
	"heavyRangedDefence":    5163,
	"standardRangedDefence": 5164,
	"lightRangedDefence":    5165,
}

// Move modes and helm status.
const (
	moveStopped = 0
	moveHalf    = 1
	moveFull    = 2
	moveReverse = 3
	moveMoored  = 4
)

const (
	helmFree       = 1
	helmNavigating = 2
)

const roleCaptain = 10

const sidepanelGroup = 937
const sidepanelFacilitiesChild = 25

// The facilities list (937:25) has a row of four buttons
// per facility: the sails, the helm, hull repairs, then
// hotspot n at row 3 + n (cache script 9027); the fourth
// button picks a crewmate.
const facilityRowButtons = 4
const facilityRowHotspot0 = 3

// facilityRowSlot returns the 937:25 slot of a hotspot
// row's button (0-3).
func facilityRowSlot(hotspot, button int) int {
	return (facilityRowHotspot0+hotspot)*facilityRowButtons + button
}

const combatTabUID = (161 << 16) | 76
const overlayAtmosphereUID = (161 << 16) | 1
const fadeOverlayGroup = 174
const scriptFade = 948
const fadeCycles = 15
const scriptSidepanelInit = 8776
const scriptHelmUpdate = 8778
const scriptSidebuttonSwitch = 915

// ---------------------------------------------------------------------------
// Session senders (the construction precedent: small
// interfaces asserted on p.Session)
// ---------------------------------------------------------------------------

type varbitSender interface{ SendVarbit(id, value int) }
type varbitGetter interface{ GetVarbit(id int) int }
type varpSender interface{ SendVarp(id, value int) }
type soundSender interface{ SendSound(id, volume, delay int) }
type typedMessageSender interface {
	SendTypedGameMessage(chatType int, message, from string)
}
type packetSender interface{ SendPacket(packet []byte) }
type interfaceSender interface {
	SendInterface(id int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, setting int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
	SendString(text string, uid int)
	SendInterfaceAnimation(uid, animationID int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendInterfaceDisplayState(uid int, hide bool)
}

func sendVarbit(p *game.Player, id, value int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

func getVarbit(p *game.Player, id int) int {
	if p == nil {
		return 0
	}
	if w, ok := p.Session.(varbitGetter); ok {
		return w.GetVarbit(id)
	}
	return 0
}

func sendVarp(p *game.Player, id, value int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(varpSender); ok {
		w.SendVarp(id, value)
	}
}

// playSound plays a sound effect (sendSoundEffect(soundId,
// 1, delay, 10)).
func playSound(p *game.Player, soundID, delay int) {
	if p == nil || soundID < 0 {
		return
	}
	if w, ok := p.Session.(soundSender); ok {
		w.SendSound(soundID, 10, delay)
	}
}

// chatTypeSpam is ChatType.SPAM (105).
const chatTypeSpam = 105

// spam sends a line on the spam chat channel (105), as live
// sends sailing's repeated lines.
func spam(p *game.Player, text string) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(typedMessageSender); ok {
		w.SendTypedGameMessage(chatTypeSpam, text, "")
		return
	}
	p.SendMessage(text)
}

func sendInterface(p *game.Player, id int) {
	if p == nil || id <= 0 {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterface(id)
	}
}

func sendSubInterface(p *game.Player, targetUID, groupID, typ int) {
	if p == nil || groupID <= 0 {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendSubInterface(targetUID, groupID, typ)
	}
}

func closeSubInterface(p *game.Player, targetUID int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.CloseSubInterface(targetUID)
	}
}

func sendInterfaceFlags(p *game.Player, uid, from, to, setting int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterfaceFlagsRange(uid, from, to, setting)
	}
}

func sendClientScript(p *game.Player, scriptID int, args ...game.ClientScriptArg) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendClientScript(scriptID, args...)
	}
}

func sendString(p *game.Player, text string, uid int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendString(text, uid)
	}
}

func sendItemOnInterface(p *game.Player, uid, itemID, amount int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendItemOnInterfaces(uid, itemID, amount)
	}
}

func sendInterfaceRemoval(p *game.Player) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterfaceRemoval()
	}
}

// fade fades the screen out (or back in) with interface
// 174 and fade_overlay (script 948). minimap=false leaves
// the minimap shown (a crewmate banking cargo fades without
// hiding it, rsprox).
func (s *shared) fade(p *game.Player, out bool, cycles int, minimap bool) {
	var args []game.ClientScriptArg
	if out {
		args = []game.ClientScriptArg{game.ClientScriptInt(0), game.ClientScriptInt(255), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(cycles)}
	} else {
		args = []game.ClientScriptArg{game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(255), game.ClientScriptInt(cycles)}
	}
	sendSubInterface(p, overlayAtmosphereUID, fadeOverlayGroup, 1)
	sendClientScript(p, scriptFade, args...)
	if minimap {
		value := 0
		if out {
			value = 2
		}
		sendVarbit(p, varbitMinimapState, value)
	}
}

// later runs action once, ticks ticks from now, as a task
// of the player's.
func (s *shared) later(p *game.Player, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		action()
		return true
	})
	tm.Schedule(task)
}

// ---------------------------------------------------------------------------
// Player helpers
// ---------------------------------------------------------------------------

// sailingLevel is the player's current Sailing level.
func sailingLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().CurrentLevel(game.SkillSailing)
}

// sailingMaxLevel is the player's base Sailing level.
func sailingMaxLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().MaxLevel(game.SkillSailing)
}

// constructionLevel is the player's current Construction
// level.
func constructionLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().CurrentLevel(game.SkillConstruction)
}

// grantXP grants whole XP (the xpGain precedent: floor with
// the Phase 53 epsilon so a mathematically whole amount
// never truncates down).
func grantXP(p *game.Player, skill int, amount float64) {
	if p == nil || p.Skills() == nil || amount <= 0 {
		return
	}
	p.Skills().AddExperience(skill, int(math.Floor(amount+1e-6)))
}

// grantSailingXP grants Sailing XP.
func grantSailingXP(p *game.Player, amount float64) {
	grantXP(p, game.SkillSailing, amount)
}

// ---------------------------------------------------------------------------
// Boats, docks, names (SailingContent)
// ---------------------------------------------------------------------------

// boatType returns the transcribed boats.json row.
func (s *shared) boatType(boatType string) (*BoatTypeRow, bool) {
	if !s.ready() {
		return nil, false
	}
	row, ok := s.tables.BoatByType[boatType]
	return row, ok
}

// suppliedBoatProfile returns authored sailing content for
// a registered physical ship, without a personal boat
// record (StaticShips).
func (s *shared) suppliedBoatProfile(boat *game.Boat) *StaticShipSailingRow {
	if boat == nil || s.staticState == nil {
		return nil
	}
	ship := s.staticState.byEntity[boat.EntityIndex]
	if ship == nil || ship.boat != boat {
		return nil
	}
	return ship.definition.Sailing
}

// boatAnims returns a boat's animations by name from
// boats.json anims (helm, sail, trim), if known.
func (s *shared) boatAnims(boat *game.Boat) (BoatAnimsRow, bool) {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return BoatAnimsRow{}, false
	}
	spec, ok := manager.GetSpec(boat)
	if ok {
		if row, found := s.boatType(spec.Type); found {
			return row.Anims, true
		}
	}
	if profile := s.suppliedBoatProfile(boat); profile != nil {
		return profile.Anims, true
	}
	return BoatAnimsRow{}, false
}

// dockNear returns the dock or mooring point nearest the
// player within range tiles of its gangplank or landing, or
// nil (the cache's dock zones are server side, so near is a
// distance here).
func (s *shared) dockNear(p *game.Player, rangeTiles int) *PortRow {
	if !s.ready() || p == nil {
		return nil
	}
	here := p.Location()
	distance := func(tile *Loc3Row) int {
		if tile == nil || tile.Z != here.Z {
			return 1 << 30
		}
		return max(abs(tile.X-here.X), abs(tile.Y-here.Y))
	}
	var best *PortRow
	bestDistance := rangeTiles + 1
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		d := min(distance(dock.Gangplank), distance(dock.Landing))
		if d < bestDistance {
			best = dock
			bestDistance = d
		}
	}
	return best
}

// tileBeside returns a random unblocked tile within one of
// origin (withOrigin lets it be origin itself), or origin
// when every one is blocked.
func (s *shared) tileBeside(origin game.Location, privateArea *game.PrivateArea, withOrigin bool) game.Location {
	var tiles []game.Location
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 && !withOrigin {
				continue
			}
			tile := game.Location{X: origin.X + dx, Y: origin.Y + dy, Z: origin.Z}
			if s.blockedFunc == nil || !s.blockedFunc(tile, privateArea) {
				tiles = append(tiles, tile)
			}
		}
	}
	if len(tiles) > 0 {
		return tiles[int(mathRandFloat64()*float64(len(tiles)))]
	}
	return origin
}

// dockByID returns the port row for a dock id.
func (s *shared) dockByID(id string) *PortRow {
	if !s.ready() {
		return nil
	}
	return s.tables.PortByID[id]
}

// boatName returns a boat's name from its three word
// numbers (1-based, 0 = none): the words from cache db
// rows 8545-8547 (sailing-boat-names.json), joined with
// spaces, or "Boat" with none.
func (s *shared) boatName(boat *game.OwnedBoat) string {
	if !s.ready() || boat == nil {
		return "Boat"
	}
	var parts []string
	for list, word := range boat.Name {
		if list >= len(s.tables.BoatNames.Words) {
			continue
		}
		words := s.tables.BoatNames.Words[list]
		if word >= 1 && word <= len(words) && words[word-1] != "" {
			parts = append(parts, words[word-1])
		}
	}
	if len(parts) > 0 {
		name := parts[0]
		for _, part := range parts[1:] {
			name += " " + part
		}
		return name
	}
	if s.tables.BoatNames.Unnamed != "" {
		return s.tables.BoatNames.Unnamed
	}
	return "Boat"
}

// randomBoatName returns a random name, as a new boat gets:
// a word from each list that has any.
func (s *shared) randomBoatName() game.BoatName {
	var name game.BoatName
	if !s.ready() {
		return name
	}
	for list, words := range s.tables.BoatNames.Words {
		if list >= 3 {
			break
		}
		if len(words) > 0 {
			name[list] = 1 + int(mathRandFloat64()*float64(len(words)))
		}
	}
	return name
}

// dockAtGangplank returns the dock whose gangplank is at
// (or right by) a clicked loc.
func (s *shared) dockAtGangplank(location game.Location) *PortRow {
	if !s.ready() {
		return nil
	}
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		if dock.Gangplank == nil {
			continue
		}
		if max(abs(dock.Gangplank.X-location.X), abs(dock.Gangplank.Y-location.Y)) <= 1 {
			return dock
		}
	}
	return nil
}

// dockAtBuoy returns the dock whose docking buoy is at a
// location.
func (s *shared) dockAtBuoy(location game.Location) *PortRow {
	if !s.ready() {
		return nil
	}
	for i := range s.tables.Ports {
		dock := &s.tables.Ports[i]
		if dock.Buoy != nil && dock.Buoy.X == location.X && dock.Buoy.Y == location.Y {
			return dock
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Deck-loc animation (SailingContent)
// ---------------------------------------------------------------------------

func isHelmLoc(row BoatLocRow) bool      { return row.Helm }
func isSailLoc(row BoatLocRow) bool      { return row.Sail }
func isSailClothLoc(row BoatLocRow) bool { return row.SailCloth }

// deckLocRows returns the boats.json loc rows of a boat's
// type (for helm/sail/cloth marking).
func (s *shared) deckLocRows(boat *game.Boat) []BoatLocRow {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return nil
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return nil
	}
	if row, found := s.boatType(spec.Type); found {
		return row.Locs
	}
	return nil
}

// animateDeckLocs plays a loc animation on the boat's deck
// for the player and everyone who sees them.
func (s *shared) animateDeckLocs(p *game.Player, boat *game.Boat, isLoc func(BoatLocRow) bool, animID int) {
	for _, loc := range s.deckLocRows(boat) {
		if isLoc(loc) {
			s.animateDeckLoc(p, boat, loc, animID)
		}
	}
}

// animateDeckLoc plays a loc animation on one deck loc, for
// the player and everyone who sees them.
func (s *shared) animateDeckLoc(p *game.Player, boat *game.Boat, loc BoatLocRow, animID int) {
	if p == nil || boat == nil {
		return
	}
	packet := protocol.EncodeLocAnim(loc.ID, boat.DeckBaseX()+loc.X, boat.DeckBaseY()+loc.Y, loc.Level, loc.Shape, loc.Rotation, animID)
	for _, viewer := range mutualViewers(p) {
		if w, ok := viewer.Session.(packetSender); ok {
			w.SendPacket(packet)
		}
	}
}

// mutualViewers returns the player plus local players who
// see them.
func mutualViewers(p *game.Player) []*game.Player {
	viewers := []*game.Player{p}
	for _, other := range p.LocalPlayers() {
		for _, seen := range other.LocalPlayers() {
			if seen == p {
				viewers = append(viewers, other)
				break
			}
		}
	}
	return viewers
}

// The sail cloth's op flags: only "Set" (op2) while the
// sails aren't set, only "Un-set" (op5) while they are, and
// "Trim" (op1) as well while a gust can be caught.
const (
	sailClothOpSet   = 0b10000
	sailClothOpUnset = 0b10
	sailClothOpTrim  = 0b1
)

// setSailClothOps re-sends the sail cloth with the options
// that fit the sails, as live does on every sail change
// (rsprox): sent straight to the viewers, before the
// change's animations, since a loc that arrives after its
// animation starts over without it. Set means moving under
// sail or reversing; stopped and moored are unset. trim
// adds Trim to set sails (a gust of wind).
func (s *shared) setSailClothOps(p *game.Player, boat *game.Boat, set, trim bool) {
	manager := s.boatManager()
	if manager == nil || boat == nil {
		return
	}
	spec, ok := manager.GetSpec(boat)
	if !ok {
		return
	}
	clothIDs := map[[3]int]bool{}
	for _, loc := range s.deckLocRows(boat) {
		if isSailClothLoc(loc) {
			clothIDs[[3]int{loc.X, loc.Y, loc.Level}] = true
		}
	}
	for _, loc := range spec.Locs {
		if !clothIDs[[3]int{loc.X, loc.Y, loc.Level}] {
			continue
		}
		opFlags := sailClothOpUnset
		if set {
			opFlags = sailClothOpSet
			if trim {
				opFlags |= sailClothOpTrim
			}
		}
		changed := loc
		changed.OpFlags = intPtr(opFlags)
		manager.UpdateDeckLoc(boat, changed)
		packet := protocol.EncodeLocAddChangeWithOpFlags(changed.ID, boat.DeckBaseX()+changed.X, boat.DeckBaseY()+changed.Y, changed.Level, changed.Shape, changed.Rotation, opFlags)
		for _, viewer := range mutualViewers(p) {
			if w, ok := viewer.Session.(packetSender); ok {
				w.SendPacket(packet)
			}
		}
	}
}

// animateSails sets the sails from one state to another
// (down, half or full), as live does (rsprox): the change's
// animation on the mast and, with its _offset twin, the
// sail cloth on the same tick (the state's own loop when it
// doesn't change), then the new state's loop on both a tick
// later. settle=false plays just the first part (boarding
// shows the sails at rest once).
func (s *shared) animateSails(p *game.Player, boat *game.Boat, from, to string, settle bool) {
	anims, ok := s.boatAnims(boat)
	if !ok {
		return
	}
	play := func(name string) {
		if anim, found := sailAnim(anims.Sail.Mast, name); found {
			s.animateDeckLocs(p, boat, isSailLoc, anim)
		}
		if anim, found := sailAnim(anims.Sail.Cloth, name); found {
			s.animateDeckLocs(p, boat, isSailClothLoc, anim)
		}
	}
	if from == to {
		play(to)
	} else {
		play(from + "_to_" + to)
	}
	if !settle {
		return
	}
	s.later(p, 1, func() {
		if manager := s.boatManager(); manager != nil {
			if _, ok := manager.GetSpec(boat); ok {
				play(to)
			}
		}
	})
}

func sailAnim(set SailStateAnimsRow, name string) (int, bool) {
	switch name {
	case "down":
		return set.Down, true
	case "half":
		return set.Half, true
	case "full":
		return set.Full, true
	case "down_to_half":
		return set.DownToHalf, true
	case "down_to_full":
		return set.DownToFull, true
	case "half_to_full":
		return set.HalfToFull, true
	case "half_to_down":
		return set.HalfToDown, true
	case "full_to_half":
		return set.FullToHalf, true
	case "full_to_down":
		return set.FullToDown, true
	}
	return 0, false
}

// removeDeckNpc takes an NPC a plugin added to a boat's
// deck (deck.enter) off the deck, then out of the world.
// removeNpc leaves the NPC's area alone, so the deck would
// otherwise keep it among its NPCs.
func (s *shared) removeDeckNpc(boat *game.Boat, npc *game.NPC) {
	if npc == nil {
		return
	}
	if manager := s.boatManager(); manager != nil && boat != nil {
		if deck := manager.GetDeck(boat); deck != nil {
			for _, actor := range deck.Entities() {
				if actor == game.AreaActor(npc) {
					deck.Remove(npc)
					break
				}
			}
		}
	}
	if s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
