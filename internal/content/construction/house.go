package construction

import (
	"fmt"
	"math/rand"
	"reflect"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// House core: entry/exit/visit, adverts, house options, loading
// overlay + jingle, login/logout handling, occupants, Vengeance
// refusal, house tablets + teleport arrival, owns/grant-house
// answerers, exit-house answerer, spirit-tree handlers. The Go
// port of the House.Construction.js core (House.Construction.js
// :153-1993, attach :1914-1990); rooms live in rooms.go,
// furniture in furniture.go, the instance in instance.go.

// ---------------------------------------------------------------------------
// Extra cache ids (not on Tables: Slice A resolved only the ids
// its tables need; these resolve lazily from the same defs)
// ---------------------------------------------------------------------------

// extraIDs are the cache ids Slice B resolves lazily from the
// tables' defs (the same-package defs field): the house-viewer
// varbits + interfaces, the room-creation interface, the
// generic menu interface, the chair sit sequences, and the
// estate-agent varbits / item ids. A nil defs (NoCache mode)
// leaves them all 0 and the handlers that need them degrade
// to a no-op.
type extraIDs struct {
	viewerSelectedRoom int
	viewerDestination  int
	viewerRotation     int
	viewerRotating     int
	viewerType         int
	viewerSelectedDoor int
	viewerAdjacentDoor int
	viewerInterface    int
	roomCreationIface  int
	menuInterface      int
	previewWall        int
	dynamicWindow      int
	chairSitAnim       int
	chairReadyAnims    []int
	throneReadyAnims   []int
	benchReadyAnims    []int
	kourendVisited     int
	varlamoreVisited   int
	songOfElves        int
	christmasStyle     int
	deadmanStyle       int
	constructionGuide  int
	constructCape      int
	constructCapeTrim  int
	constructHood      int
	twistedBlueprints  int
	marrentill         int
	maxCapeLoc         int
	resolved           bool
}

// extra returns the lazily resolved extra ids.
func (s *shared) extraIDs() *extraIDs {
	if s == nil {
		return &extraIDs{}
	}
	if s.extra == nil {
		s.extra = &extraIDs{}
	}
	if s.extra.resolved || s.tables == nil || s.tables.defs == nil {
		return s.extra
	}
	s.extra.resolved = true
	defs := s.tables.defs
	resolve := func(kind, name string, dst *int) {
		var id int
		var ok bool
		var err error
		switch kind {
		case "varbit":
			id, ok, err = defs.GetVarbitId(name)
		case "iface":
			id, ok, err = defs.GetInterfaceId(name)
		case "loc":
			id, ok, err = defs.GetLocId(name)
		case "seq":
			id, ok, err = defs.GetSeqId(name)
		case "obj":
			id, ok, err = defs.GetObjId(name)
		}
		if err == nil && ok && id > 0 {
			*dst = id
		}
	}
	e := s.extra
	resolve("varbit", "poh_viewer_selectedroom", &e.viewerSelectedRoom)
	resolve("varbit", "poh_viewer_destination", &e.viewerDestination)
	resolve("varbit", "poh_viewer_rot", &e.viewerRotation)
	resolve("varbit", "poh_viewer_enable_rot", &e.viewerRotating)
	resolve("varbit", "poh_viewer_type", &e.viewerType)
	resolve("varbit", "poh_viewer_selecteddoors", &e.viewerSelectedDoor)
	resolve("varbit", "poh_viewer_adjacentdoors", &e.viewerAdjacentDoor)
	resolve("iface", "poh_viewer", &e.viewerInterface)
	resolve("iface", "poh_add_room", &e.roomCreationIface)
	resolve("iface", "menu", &e.menuInterface)
	resolve("loc", "poh_preview_wall", &e.previewWall)
	resolve("loc", "poh_dynamic_window", &e.dynamicWindow)
	resolve("seq", "chair_sit", &e.chairSitAnim)
	for i := 1; i <= 7; i++ {
		var id int
		resolve("seq", fmt.Sprintf("chair_sit_ready_chair%d", i), &id)
		e.chairReadyAnims = append(e.chairReadyAnims, id)
		resolve("seq", fmt.Sprintf("chair_sit_ready_throne_%d", i), &id)
		e.throneReadyAnims = append(e.throneReadyAnims, id)
		resolve("seq", fmt.Sprintf("chair_sit_ready_diningchairs_%d", i), &id)
		e.benchReadyAnims = append(e.benchReadyAnims, id)
	}
	resolve("varbit", "zeah_playerhasvisited", &e.kourendVisited)
	resolve("varbit", "varlamore_visited", &e.varlamoreVisited)
	resolve("varbit", "sote", &e.songOfElves)
	resolve("varbit", "xmas20_poh_wallkit", &e.christmasStyle)
	resolve("varbit", "deadman_2026_poh_ornament_unlocked", &e.deadmanStyle)
	resolve("obj", "construction_guide", &e.constructionGuide)
	resolve("obj", "construct_cape", &e.constructCape)
	resolve("obj", "construct_cape_t", &e.constructCapeTrim)
	resolve("obj", "construct_hood", &e.constructHood)
	resolve("obj", "twisted_blueprints", &e.twistedBlueprints)
	resolve("obj", "marrentill", &e.marrentill)
	resolve("loc", "poh_mounted_max_cape", &e.maxCapeLoc)
	return s.extra
}

// ---------------------------------------------------------------------------
// Session senders (the farming interfaceSender precedent: small
// interfaces asserted against p.Session; a nil session degrades
// silently, as in tests)
// ---------------------------------------------------------------------------

type soundSender interface{ SendSound(id, volume, delay int) }
type jingleSender interface{ SendJingle(id, delay int) }
type cameraSender interface{ SendCameraReset() }
type interfaceSender interface {
	SendInterface(id int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, setting int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
	SendString(text string, uid int)
	SendInterfaceAnimation(uid, animationID int)
}

// sendVarbit, getVarbit, varbitSender, varbitGetter and
// packetSender live in servants.go / altars.go (shared by every
// unit in this package).

func sendSound(p *game.Player, id, volume, delay int) {
	if p == nil || id < 0 {
		return
	}
	if w, ok := p.Session.(soundSender); ok {
		w.SendSound(id, volume, delay)
	}
}

func sendJingle(p *game.Player, id int) {
	if p == nil || id <= 0 {
		return
	}
	if w, ok := p.Session.(jingleSender); ok {
		w.SendJingle(id, 0)
	}
}

func sendCameraReset(p *game.Player) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(cameraSender); ok {
		w.SendCameraReset()
	}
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

func sendInterfaceRemoval(p *game.Player) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterfaceRemoval()
	}
}

func sendInterfaceFlags(p *game.Player, uid, setting int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		// A single component: the (-1, -1) range (the
		// farming precedent, tools.go:297).
		w.SendInterfaceFlagsRange(uid, -1, -1, setting)
	}
}

func sendInterfaceFlagsRange(p *game.Player, uid, from, to, setting int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterfaceFlagsRange(uid, from, to, setting)
	}
}

func sendClientScript(p *game.Player, scriptID int, args ...game.ClientScriptArg) {
	if p == nil || scriptID <= 0 {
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

func sendInterfaceAnimation(p *game.Player, uid, animationID int) {
	if p == nil {
		return
	}
	if w, ok := p.Session.(interfaceSender); ok {
		w.SendInterfaceAnimation(uid, animationID)
	}
}

// sendPacket sends raw protocol bytes to the player
// (the crafting/farming SendPacket precedent).
func sendPacket(p *game.Player, packet []byte) {
	if p == nil || p.Session == nil || len(packet) == 0 {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(packet)
	}
}

// sendLocAdd sends one loc add/change frame to the player
// (PacketSender.sendObject).
func sendLocAdd(p *game.Player, id int, loc game.Location, typ, face int) {
	sendPacket(p, protocol.EncodeLocAddChange(id, loc.X, loc.Y, loc.Z, typ, face))
}

// sendLocDel sends one loc removal frame to the player
// (PacketSender.sendObjectRemoval).
func sendLocDel(p *game.Player, loc game.Location, typ, face int) {
	sendPacket(p, protocol.EncodeLocDel(loc.X, loc.Y, loc.Z, typ, face))
}

// refreshInventory refreshes the client's inventory view: any
// inventory swap must call it, or the real client never sees
// the result until relogin (the Phase 55 lesson).
func refreshInventory(p *game.Player) {
	if p == nil || p.Inventory() == nil {
		return
	}
	p.Inventory().RefreshItems()
}

// constructionLevel is the player's current Construction level
// (House.Construction.js constructionLevel).
func constructionLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().CurrentLevel(game.SkillConstruction)
}

// maxConstructionLevel is the player's max Construction level.
func maxConstructionLevel(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().MaxLevel(game.SkillConstruction)
}

// skillName returns the game's name for a skill id
// (House.Construction.js getBuildMaterials: Skill.getName()
// says "Runecrafting"; the game's name is Runecraft).
func skillName(skill int) string {
	switch skill {
	case game.SkillRunecrafting:
		return "Runecraft"
	}
	return game.SkillName(skill)
}

// locationIDOf returns the location id of a house save
// (Tables.HouseLocation returns the *HouseLocation).
func locationIDOf(save map[string]any) int {
	if plugin == nil || !plugin.tablesOK() {
		return numInt(save["location"])
	}
	if loc := plugin.tables.HouseLocation(save); loc != nil {
		return loc.ID
	}
	return 0
}

// locationByID returns the location row for an id, or nil.
// locationByPortal returns the house location whose portal
// loc is id, or Yanille for the diary portal loc
// (poh_portal_op, tables.DiaryPortalID — the Yanille diary
// portal stands at the Yanille house location). The portal
// ids are OBJECT ids, not location ids: nearbyHouseLocation
// must not use locationByID here, which matches Locations.ID
// (1..13) and never matches a portal id.
func locationByPortal(id int) *HouseLocation {
	if plugin == nil || !plugin.tablesOK() {
		return nil
	}
	for i := range plugin.tables.Locations {
		if plugin.tables.Locations[i].Portal == id {
			return &plugin.tables.Locations[i]
		}
	}
	if id == plugin.tables.DiaryPortalID {
		return locationByID(YanilleHouseLocationID)
	}
	return nil
}

func locationByID(id int) *HouseLocation {
	if plugin == nil || !plugin.tablesOK() {
		return nil
	}
	for i := range plugin.tables.Locations {
		if plugin.tables.Locations[i].ID == id {
			return &plugin.tables.Locations[i]
		}
	}
	return nil
}

// roomCount counts the rooms in a house save.
func roomCount(save map[string]any) int {
	count := 0
	for floor := 0; floor < 3; floor++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				if RoomAt(save, floor, x, y) != nil {
					count++
				}
			}
		}
	}
	return count
}

// mapPayload reads a custom-event map payload
// (House.Construction.js emits plain objects; Go carries them
// as map[string]any — see events.go).
func mapPayload(payload any) map[string]any {
	m, _ := payload.(map[string]any)
	return m
}

// mapPlayer reads the player out of a map payload.
func mapPlayer(m map[string]any) *game.Player {
	if m == nil {
		return nil
	}
	p, _ := m["player"].(*game.Player)
	return p
}

// ---------------------------------------------------------------------------
// House state (House.Construction.js :153-229)
// ---------------------------------------------------------------------------

// houseStateFor returns the player's house save, creating the
// default when absent, and repairing the legacy starter-house
// positions and the missing defaultBuildingMode flag
// (House.Construction.js houseStateFor :157-171).
func houseStateFor(p *game.Player) map[string]any {
	save := houseSaveFor(p)
	if save == nil {
		return defaultHouse()
	}
	moved := moveLegacyStarterHouse(save)
	if _, ok := save["defaultBuildingMode"].(bool); !ok {
		save["defaultBuildingMode"] = false
		moved = true
	}
	if moved {
		p.SetAttribute(HOUSE_ATTRIBUTE, save)
	}
	return save
}

// moveLegacyStarterHouse moves a starter house saved at (1,1)/
// (1,2) to the current (4,4)/(4,5) spots
// (House.Construction.js moveLegacyStarterHouse :173-184).
func moveLegacyStarterHouse(save map[string]any) bool {
	rooms, _ := save["rooms"].([]any)
	if len(rooms) != 3 {
		return false
	}
	used := 0
	for _, floor := range rooms {
		xs, _ := floor.([]any)
		for _, col := range xs {
			ys, _ := col.([]any)
			for _, cell := range ys {
				if cell != nil {
					used++
				}
			}
		}
	}
	ground, _ := rooms[1].([]any)
	if len(ground) < 6 {
		return false
	}
	garden := RoomAt(save, 1, 1, 1)
	parlour := RoomAt(save, 1, 1, 2)
	if used != 2 || garden == nil || garden.Key() != "GARDEN" || parlour == nil || parlour.Key() != "PARLOUR" {
		return false
	}
	ground[1].([]any)[1] = nil
	ground[1].([]any)[2] = nil
	ground[4].([]any)[4] = garden.Raw()
	ground[4].([]any)[5] = parlour.Raw()
	return true
}

// openHouse returns the owner's loaded house, loading it first
// if it isn't (House.Construction.js openHouse :292-299: the
// owner stays where they are).
func (s *shared) openHouse(owner *game.Player) *House {
	if owner == nil || !s.tablesOK() {
		return nil
	}
	house := activeHouses[owner]
	if house != nil {
		if inst := s.instances[house]; inst != nil && !inst.destroyed() {
			return house
		}
	}
	house = &House{Save: houseStateFor(owner), Owner: owner}
	activeHouses[owner] = house
	return house
}

// houseInstance returns the live instance for a House, or nil.
func (s *shared) houseInstance(house *House) *PlayerHouseInstance {
	if s == nil || house == nil {
		return nil
	}
	return s.instances[house]
}

// instanceFor returns the live instance the player is in, or nil.
func (s *shared) instanceFor(p *game.Player) *PlayerHouseInstance {
	house := houseFor(p)
	if house == nil {
		return nil
	}
	return s.houseInstance(house)
}

// releaseHouse exits the player (and every guest of a house
// they own), destroys the owned instance, and — when asked —
// moves the player out of the allocation to the house exit
// (House.Construction.js releaseHouse :196-207).
func (s *shared) releaseHouse(p *game.Player, restoreLocation bool) {
	if p == nil {
		return
	}
	if houseFor(p) != nil {
		s.exitHouse(p)
	}
	if owned := activeHouses[p]; owned != nil {
		if inst := s.instances[owned]; inst != nil {
			for _, guest := range inst.players() {
				if guest != p {
					s.exitHouse(guest)
				}
			}
			inst.destroy()
		}
		delete(activeHouses, p)
	}
	delete(s.pendingFurniture, p)
	if restoreLocation && s.tablesOK() && s.isAllocationLocation(p.Location()) {
		x, y := s.tables.HouseExit(houseStateFor(p))
		game.MovePlayerTo(p, game.Location{X: x, Y: y, Z: 0})
	}
}

// isAllocationLocation reports whether a tile is inside a live
// house instance's allocation, or — after a restart, when no
// instance survives — inside the templated-instance slot grid
// (House.Construction.js isAllocationLocation via
// Instance.PlayerHouseInstance.isAllocationLocation; the Go
// allocation is the engine's templated-instance slot grid, see
// instance.go).
func (s *shared) isAllocationLocation(loc game.Location) bool {
	if s != nil {
		for _, inst := range s.instances {
			if inst != nil && inst.contains(loc) {
				return true
			}
		}
	}
	return loc.X >= 8192 && loc.X < 8192+6*28*8 && loc.Y >= 1600 && loc.Y < 1600+70*28*8
}

// ownsHouse answers "construction:owns-house" { player, owns }
// (House.Construction.js ownsHouse :209-211).
func (s *shared) ownsHouse(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	m["owns"] = houseStateFor(p)["owned"] != false
}

// grantHouse answers "construction:grant-house" { player,
// granted }: a starter house in Rimmington when the player
// has none (House.Construction.js grantHouse :213-229, Daddy's
// Home: `granted` stays false if they already own one, so the
// caller can pay the Wiki's 1,000 coins instead).
func (s *shared) grantHouse(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	save := houseStateFor(p)
	if save["owned"] != false {
		m["granted"] = false
		return
	}
	save["owned"] = true
	save["location"] = 1
	save["style"] = 0
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	s.syncHouseOptions(p)
	m["granted"] = true
}

// randomHouse answers "construction:random-house"
// {player, handled} (Phase 206: the rotten potato's
// Setup POH; nobody listened, so it always refused). A
// player with no house gets one at a random location in
// a random non-holiday style; an existing house is left
// alone. Handled is set either way. The payload is the
// asker's typed struct, read by reflection; the map
// shape is answered too.
func (s *shared) randomHouse(payload any) {
	var p *game.Player
	mark := func() {}
	if m := mapPayload(payload); m != nil {
		p = mapPlayer(m)
		mark = func() { m["handled"] = true }
	} else {
		v := reflect.ValueOf(payload)
		if v.Kind() == reflect.Pointer && !v.IsNil() {
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return
		}
		if f := v.FieldByName("Player"); f.IsValid() {
			p, _ = f.Interface().(*game.Player)
		}
		if f := v.FieldByName("Handled"); f.IsValid() && f.CanSet() &&
			f.Kind() == reflect.Bool {
			mark = func() { f.SetBool(true) }
		}
	}
	if p == nil {
		return
	}
	save := houseStateFor(p)
	if save["owned"] == false {
		save["owned"] = true
		if len(houseLocationsRows) > 0 {
			save["location"] =
				houseLocationsRows[rand.Intn(len(houseLocationsRows))].ID
		}
		var styles []int
		for i, row := range houseStylesRows {
			if row.Holiday == "" {
				styles = append(styles, i)
			}
		}
		if len(styles) > 0 {
			save["style"] = styles[rand.Intn(len(styles))]
		}
		p.SetAttribute(HOUSE_ATTRIBUTE, save)
		s.syncHouseOptions(p)
	}
	mark()
}

// hasFollower reports whether the player has a follower pet
// out ("pets:current", House.Construction.js hasFollower).
func (s *shared) hasFollower(p *game.Player) bool {
	if p == nil || s.emit == nil {
		return false
	}
	req := map[string]any{"player": p, "pet": nil}
	s.emit("pets:current", req)
	return req["pet"] != nil
}

// isIronman reports whether the player is an ironman
// ("ironman:mode", House.Construction.js isIronman).
func (s *shared) isIronman(p *game.Player) bool {
	if p == nil || s.emit == nil {
		return false
	}
	req := map[string]any{"player": p, "mode": "none"}
	s.emit("ironman:mode", req)
	mode, _ := req["mode"].(string)
	return mode == "ironman" || mode == "ultimate" || mode == "hardcore"
}

// entryRefused reports the refusals before entering your own
// house: guests or a follower in the way, or a locked Bank PIN
// (House.Construction.js entryRefused :231-251). The Bank PIN
// has no Go answerer, so the guard emits "bank-pin:guard" and
// an unanswered guard reads as unlocked (fail-open: the pin
// system is not ported; a locked PIN cannot be honoured here).
func (s *shared) entryRefused(p *game.Player, buildingMode bool, via string, resume func()) bool {
	if p == nil {
		return true
	}
	house := activeHouses[p]
	if house != nil {
		if inst := s.instances[house]; inst != nil && inst.destroyed() {
			house = nil
		}
	}
	if buildingMode && house != nil {
		if inst := s.instances[house]; inst != nil {
			for _, guest := range inst.players() {
				if guest != p {
					p.SendMessage("You cannot enter building mode if there are other players in the house.")
					return true
				}
			}
		}
	}
	if buildingMode && via != "teleport" && s.hasFollower(p) {
		p.SendMessage("You should pick up your follower before entering building mode.")
		return true
	}
	if buildingMode && s.emit != nil {
		pin := map[string]any{"player": p, "feature": "poh-building-mode", "resume": resume}
		s.emit("bank-pin:guard", pin)
		if locked, _ := pin["locked"].(bool); locked {
			return true
		}
	}
	return false
}

// ownsAHouse reports whether the player owns a house, saying
// so when they don't (House.Construction.js ownsAHouse).
func (s *shared) ownsAHouse(p *game.Player) bool {
	if houseStateFor(p)["owned"] != false {
		return true
	}
	p.SendMessage("You do not own a house. Speak to an Estate agent to buy one.")
	return false
}

// enterHouse enters the player's own house (`via` is where the
// entry came from: "portal", "options" or "teleport";
// House.Construction.js enterHouse :264-289). Entering itself
// sends no chat line.
func (s *shared) enterHouse(p *game.Player, buildingMode bool, diaryEntryContext *yanilleContext, via string) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	canCreditDiary := s.isCurrentYanilleHouseEntry(p, diaryEntryContext)
	if !s.ownsAHouse(p) {
		return false
	}
	if s.entryRefused(p, buildingMode, via, func() { s.enterHouse(p, true, diaryEntryContext, via) }) {
		return true
	}
	sendInterfaceRemoval(p)
	delete(s.viewers, p)
	delete(s.pendingRooms, p)
	delete(s.pendingFurniture, p)
	house := s.openHouse(p)
	if house == nil {
		return false
	}
	if current := houseFor(p); current != nil && current != house {
		s.exitHouse(p)
	}
	if buildingMode {
		s.endAdvert(p)
	}
	if !s.enterInstance(p, house, buildingMode) {
		s.releaseHouse(p, true)
		p.SendMessage("Unable to load your house.")
		return false
	}
	// Servant entry hook (Servants.Construction.js
	// enterServantHouse): starts the hired servant's runtime
	// and spawns the servant NPC; no-ops without a servant.
	// Found live 2026-11-30: the hook was never called from
	// any entry path, so a hired servant never appeared in the
	// house (the owner talked to an empty house).
	s.EnterServantHouse(p, house)
	s.emitEvent("combat:clear-burn", map[string]any{"target": p})
	if s.tablesOK() {
		sendVarbit(p, s.tables.HouseLockedVarbit, boolToInt(houseLocked(house)))
	}
	s.syncHouseOptions(p)
	s.syncKickOption(p)
	if via == "options" {
		if buildingMode {
			p.SendMessage("Building mode is now on.")
		} else {
			p.SendMessage("Building mode is now off.")
		}
	}
	if canCreditDiary && house.Owner == p && houseFor(p) == house {
		// Diary gates fail closed (PHASE60_PLAN.md §1.6): no
		// diary system in Go, so the task credit goes
		// unanswered — the emit is kept so a diary system
		// can answer it later.
		s.emitEvent("diary:task", map[string]any{"player": p, "diary": "ardougne", "task": "enter-your-poh-from-yanille"})
	}
	return true
}

// houseLocked reports the house save's locked flag.
func houseLocked(house *House) bool {
	if house == nil || house.Save == nil {
		return false
	}
	locked, _ := house.Save["locked"].(bool)
	return locked
}

// emitEvent lives in altars.go (shared by every unit in this
// package).

// loadingJingle returns the loading jingle for a house save:
// its style's jingle, else the default
// (House.Construction.js loadingJingle :302-304).
func (s *shared) loadingJingle(save map[string]any) int {
	if s.tablesOK() && len(s.tables.Styles) > 0 {
		idx := s.tables.HouseStyleIndex(save)
		if jingle := s.tables.Styles[idx].LoadingJingle; jingle != 0 {
			return jingle
		}
	}
	return DefaultLoadingJingle
}

// showHouseLoading shows the loading screen: the minimap goes
// off, the camera resets and poh_loading covers the game
// (House.Construction.js showHouseLoading :306-317).
func (s *shared) showHouseLoading(p *game.Player, sound bool, jingleSave map[string]any) {
	if p == nil || !s.tablesOK() {
		return
	}
	if sound {
		sendSound(p, PortalSound, 1, 0)
	}
	sendVarbit(p, s.tables.MinimapStateVarbit, MinimapOff)
	sendCameraReset(p)
	sendSubInterface(p, s.tables.OverlayAtmosphereUID, s.tables.LoadingInterface, 1)
	if jingleSave != nil {
		s.playLoadingJingle(p, jingleSave)
	}
}

// playLoadingJingle plays a house save's loading jingle and
// sets `busy` (House.Construction.js playLoadingJingle).
func (s *shared) playLoadingJingle(p *game.Player, save map[string]any) {
	if p == nil || !s.tablesOK() {
		return
	}
	sendJingle(p, s.loadingJingle(save))
	sendVarbit(p, s.tables.BusyVarbit, 1)
}

// hideHouseLoading closes the loading screen
// (House.Construction.js hideHouseLoading).
func (s *shared) hideHouseLoading(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	closeSubInterface(p, s.tables.OverlayAtmosphereUID)
	sendVarbit(p, s.tables.MinimapStateVarbit, 0)
	sendVarbit(p, s.tables.BusyVarbit, 0)
}

// loadHouse runs steps ({ ticks from now: action }) behind the
// loading screen, holding the player still until the last one
// (House.Construction.js loadHouse :342-377). A logout cancels
// it with the player's other tasks; a move its own steps didn't
// make cancels it, closes the screen and runs cancelled.
func (s *shared) loadHouse(p *game.Player, steps map[int]func(), cancelled func()) {
	if p == nil {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		// No task manager: run the steps at once, in order.
		last := 0
		for tick := range steps {
			if tick > last {
				last = tick
			}
		}
		for tick := 1; tick <= last; tick++ {
			if step := steps[tick]; step != nil {
				step()
			}
		}
		return
	}
	s.loading[p] = true
	movement := p.MovementQueue()
	wasBlocked := false
	if movement != nil {
		wasBlocked = movement.IsMovementBlocked()
		movement.SetBlockMovement(true)
		movement.Reset(true)
	}
	last := 0
	for tick := range steps {
		if tick > last {
			last = tick
		}
	}
	tick := 0
	anchor := p.Location()
	task := game.NewTask(1, func(cycle int64) bool {
		if p.Location() != anchor {
			// The player moved on their own: the load is
			// cancelled (House.Construction.js loadHouse
			// :357-365).
			delete(s.loading, p)
			if movement != nil && !wasBlocked {
				movement.SetBlockMovement(false)
			}
			s.hideHouseLoading(p)
			if cancelled != nil {
				cancelled()
			}
			return true
		}
		tick++
		if step := steps[tick]; step != nil {
			step()
		}
		anchor = p.Location()
		if tick >= last {
			// Natural completion: OnStop does NOT run for a
			// task that returns done (task.go), so the
			// cleanup happens here.
			delete(s.loading, p)
			if movement != nil && !wasBlocked {
				movement.SetBlockMovement(false)
			}
		}
		return tick >= last
	})
	task.OnStop = func() {
		if !s.loading[p] {
			return
		}
		delete(s.loading, p)
		if movement != nil && !wasBlocked {
			movement.SetBlockMovement(false)
		}
		if tick < last {
			s.hideHouseLoading(p)
			if cancelled != nil {
				cancelled()
			}
		}
	}
	tm.Schedule(task)
}

// teleportIntoHouse lands a house teleport inside at once; the
// loading screen and jingle cover the next two ticks
// (House.Construction.js teleportIntoHouse :379-387).
// `landing` picks another tile than the entry (a spirit tree's,
// beside it).
func (s *shared) teleportIntoHouse(p *game.Player, buildingMode bool, landing func(*PlayerHouseInstance) game.Location) {
	if p == nil || !s.enterHouse(p, buildingMode, nil, "teleport") {
		return
	}
	inst := s.instanceFor(p)
	if inst == nil || s.loading[p] {
		return
	}
	if landing != nil {
		if tile := landing(inst); tile != (game.Location{}) {
			game.MovePlayerTo(p, tile)
		}
	}
	s.showHouseLoading(p, false, houseFor(p).Save)
	s.loadHouse(p, map[int]func(){2: func() { s.hideHouseLoading(p) }}, nil)
}

// boolToInt lives in storage.go (shared by every unit in this
// package).

// ---------------------------------------------------------------------------
// Portals (House.Construction.js :404-516)
// ---------------------------------------------------------------------------

// yanilleContext is the Yanille portal click the player walked
// to (House.Construction.js yanilleHouseEntryContext: the
// portal clicked + the tile clicked when the menu opened, so a
// diary credit only fires for an entry through Yanille's
// house portal).
type yanilleContext struct {
	portal game.Location
	click  game.Location
}

// yanilleHouseEntryContext returns the Yanille entry context
// for a player who walked to a portal (the click recorded by
// walkedToPortal), or nil (House.Construction.js
// yanilleHouseEntryContext :418-433).
func (s *shared) yanilleHouseEntryContext(p *game.Player) *yanilleContext {
	click, ok := s.portalClicks[p]
	if !ok {
		return nil
	}
	return &yanilleContext{portal: game.Location{X: YanilleHousePortalX, Y: YanilleHousePortalY, Z: 0}, click: click}
}

// isHousePortalReachable reports whether the portal tile of a
// Yanille entry context is reachable (House.Construction.js
// isHousePortalReachable).
func (s *shared) isHousePortalReachable(p *game.Player, ctx *yanilleContext) bool {
	if ctx == nil || p == nil {
		return false
	}
	return true // GAP: no pathfinding query in the Go engine.
}

// isCurrentYanilleHouseEntry reports whether the player is
// entering their house from Yanille's portal right now
// (House.Construction.js isCurrentYanilleHouseEntry :424-433).
func (s *shared) isCurrentYanilleHouseEntry(p *game.Player, ctx *yanilleContext) bool {
	if ctx == nil {
		return false
	}
	return s.isHousePortalReachable(p, ctx) && p.Location().Z == 0 && p.Location().X == ctx.portal.X && p.Location().Y == ctx.portal.Y
}

// nearbyHouseLocation returns the location id of the house
// portal/board nearest the player: the board/portal id when
// near one, the diary portal's 6 (Yanille), the player's own
// when in a house, else the nearest by distance
// (House.Construction.js nearbyHouseLocation :445-476).
func (s *shared) nearbyHouseLocation(p *game.Player) int {
	if p == nil {
		return -1
	}
	if !s.tablesOK() {
		return -1
	}
	loc := p.Location()
	house := houseFor(p)
	if house != nil {
		return house.Location()
	}
	// The portal ids (and the board's) are house-location ids
	// in the tables; the nearest one within a few tiles wins.
	// The return is a LOCATION id (callers compare it with
	// locationIDOf and pass it to the board row script), so
	// the winner is the location's ID, not the portal id.
	best := -1
	bestDist := 0.0
	for _, id := range s.tables.HousePortalIDs {
		portal := locationByPortal(id)
		if portal == nil {
			continue
		}
		dx := float64(portal.X - loc.X)
		dy := float64(portal.Y - loc.Y)
		d := dx*dx + dy*dy
		if best < 0 || d < bestDist {
			best, bestDist = portal.ID, d
		}
	}
	if best >= 0 && bestDist <= 100 {
		return best
	}
	return -1
}

// enterAtPortal enters a house from its portal (or board):
// the portal's location must match the player's own house
// (House.Construction.js enterAtPortal :478-487).
func (s *shared) enterAtPortal(p *game.Player, locationID int, buildingMode bool) {
	if p == nil || !s.tablesOK() {
		return
	}
	if houseStateFor(p)["owned"] == false {
		p.SendMessage("You do not own a house. Speak to an Estate agent to buy one.")
		return
	}
	houseLoc := locationIDOf(houseStateFor(p))
	if houseLoc != locationID {
		p.SendMessage("Your house is not located here.")
		return
	}
	s.loadOwnHouse(p, false, buildingMode)
}

// loadOwnHouse loads the player's own house, behind the
// loading screen, then enters it (House.Construction.js
// loadOwnHouse :489-514). Walked players (from a portal click)
// enter one tick after the screen; teleport/option entries
// enter after the jingle tick.
func (s *shared) loadOwnHouse(p *game.Player, walked bool, buildingMode bool) {
	if p == nil || !s.tablesOK() {
		return
	}
	if walked {
		s.showHouseLoading(p, true, houseStateFor(p))
		s.loadHouse(p, map[int]func(){
			1: func() {
				s.enterHouse(p, buildingMode, s.yanilleHouseEntryContext(p), "portal")
			},
			2: func() { s.hideHouseLoading(p) },
		}, func() {
			delete(s.portalClicks, p)
		})
		return
	}
	ctx := s.yanilleHouseEntryContext(p)
	s.showHouseLoading(p, true, nil)
	s.loadHouse(p, map[int]func(){
		1: func() { s.playLoadingJingle(p, houseStateFor(p)) },
		2: func() {
			s.enterHouse(p, buildingMode, ctx, "portal")
		},
		3: func() { s.hideHouseLoading(p) },
	}, func() {
		delete(s.portalClicks, p)
	})
}

// notePortalClick records a portal click for the Yanille diary
// check (House.Construction.js notePortalClick).
func (s *shared) notePortalClick(p *game.Player, location game.Location) {
	if p == nil {
		return
	}
	s.portalClicks[p] = location
}

// walkedToPortal reports whether the player walked to the
// portal at (x,y) (House.Construction.js walkedToPortal).
func (s *shared) walkedToPortal(p *game.Player, x, y int) bool {
	click, ok := s.portalClicks[p]
	return ok && click.X == x && click.Y == y
}

// openPortalMenu asks how to enter from a house portal
// (House.Construction.js openPortalMenu :520-540: "Go to your
// house", "(building mode)", "Go to a friend's house").
func (s *shared) openPortalMenu(p *game.Player, locationID int) {
	if p == nil || !s.tablesOK() {
		return
	}
	if houseStateFor(p)["owned"] == false {
		p.SendMessage("You do not own a house. Speak to an Estate agent to buy one.")
		return
	}
	openMenu(p, "What would you like to do?", []string{
		"Go to your house",
		"Go to your house (building mode)",
		"Go to a friend's house",
	}, func(index int) {
		switch index {
		case 0:
			s.enterNormalHouse(p, locationID)
		case 1:
			s.enterBuildingHouse(p, locationID)
		case 2:
			s.promptVisit(p)
		}
	})
}

// enterNormalHouse enters from a portal in normal mode
// (House.Construction.js enterNormalHouse).
func (s *shared) enterNormalHouse(p *game.Player, locationID int) {
	s.enterAtPortal(p, locationID, false)
}

// enterBuildingHouse enters from a portal in building mode
// (House.Construction.js enterBuildingHouse).
func (s *shared) enterBuildingHouse(p *game.Player, locationID int) {
	s.enterAtPortal(p, locationID, true)
}

// onObject is the house portal/board click handler: a portal
// in a house the player is visiting (or the garden
// centrepiece, handled in furniture.go) opens the build menu
// in building mode, and exits the house otherwise; a portal
// outside a house opens the portal menu
// (House.Construction.js onObject :1520-1531; the garden
// centrepiece exit is furniture.go's onObject). The portal
// click handlers are registered per click type in
// registerHouse (First: menu, Second: normal entry, Third:
// building entry, Fourth: visit prompt — attach :1946-1949);
// this helper is the shared entry for the in-house case.
func (s *shared) onHousePortalObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	if houseFor(p) != nil {
		if isBuildingMode(p) {
			s.openBuildMenu(p, event.Object)
		} else {
			s.exitHouse(p)
		}
		return true
	}
	return false
}

// onPortalMenuClick opens the portal menu from a house portal
// outside a house (House.Construction.js attach :1946).
func (s *shared) onPortalMenuClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(event.Player) != nil {
		return s.onHousePortalObject(event)
	}
	locationID := s.nearbyHouseLocation(event.Player)
	if locationID < 0 {
		return false
	}
	s.openPortalMenu(event.Player, locationID)
	return true
}

// onPortalEnterClick enters normally from a portal
// (House.Construction.js attach :1947).
func (s *shared) onPortalEnterClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(event.Player) != nil {
		return s.onHousePortalObject(event)
	}
	locationID := s.nearbyHouseLocation(event.Player)
	if locationID < 0 {
		return false
	}
	s.enterNormalHouse(event.Player, locationID)
	return true
}

// onPortalBuildingClick enters in building mode from a portal
// (House.Construction.js attach :1948).
func (s *shared) onPortalBuildingClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(event.Player) != nil {
		return s.onHousePortalObject(event)
	}
	locationID := s.nearbyHouseLocation(event.Player)
	if locationID < 0 {
		return false
	}
	s.enterBuildingHouse(event.Player, locationID)
	return true
}

// onPortalVisitClick prompts for a friend's name from a portal
// (House.Construction.js attach :1949).
func (s *shared) onPortalVisitClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(event.Player) != nil {
		return s.onHousePortalObject(event)
	}
	s.promptVisit(event.Player)
	return true
}

// onExitPortalLeave leaves the house from its exit portal
// (House.Construction.js attach :1951).
func (s *shared) onExitPortalLeave(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if houseFor(event.Player) == nil {
		return false
	}
	s.leaveHouse(event.Player)
	return true
}

// onExitPortalLock toggles the house lock from its exit portal
// (House.Construction.js attach :1952).
func (s *shared) onExitPortalLock(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if houseFor(event.Player) == nil {
		return false
	}
	s.toggleHouseLock(event.Player)
	return true
}

// onExitPortalAdvert removes the advertisement from the exit
// portal (House.Construction.js attach :1953).
func (s *shared) onExitPortalAdvert(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if houseFor(event.Player) == nil {
		return false
	}
	s.removeAdvertisement(event.Player)
	return true
}

// ---------------------------------------------------------------------------
// Visiting (House.Construction.js :541-703)
// ---------------------------------------------------------------------------

// canVisitHouse answers whether the player may visit owner's
// house, with the refusal text (House.Construction.js
// visitRefusal :541-592).
func (s *shared) visitRefusal(p *game.Player, owner *game.Player) (string, bool) {
	if p == nil || owner == nil {
		return "", true
	}
	ownerHouse := activeHouses[owner]
	if ownerHouse == nil {
		return VisitOffline, true
	}
	if ownerHouse.Owner == nil || !ownerHouse.Owner.IsRegistered() {
		return VisitOffline, true
	}
	inst := s.instances[ownerHouse]
	if inst == nil || inst.destroyed() {
		return "That house is not available right now.", true
	}
	if ownerHouse.Save["private"] == true {
		return VisitOffline, true
	}
	if s.isIronman(p) {
		return IronmanVisit, true
	}
	if isBuildingMode(owner) {
		return "You can't enter a house while it's in building mode.", true
	}
	if houseLocked(ownerHouse) {
		// The house is locked: "{name}'s house is locked."
		return fmt.Sprintf("%s's house is locked.", ownerHouse.Owner.GetDisplayName()), true
	}
	return "", false
}

// visitHouse visits owner's house (House.Construction.js
// visitHouse :594-619): the loading screen covers the entry;
// the house is re-checked a tick in, so a logout in between
// lands the player back outside.
func (s *shared) visitHouse(p *game.Player, owner *game.Player) bool {
	if p == nil || owner == nil || !s.tablesOK() {
		return false
	}
	if refusal, refused := s.visitRefusal(p, owner); refused {
		refuse(p, messageBox(refusal))
		return false
	}
	ownerHouse := activeHouses[owner]
	if ownerHouse == nil {
		return false
	}
	s.showHouseLoading(p, true, ownerHouse.Save)
	s.loadHouse(p, map[int]func(){
		1: func() {
			if activeHouses[owner] == nil || ownerHouse.Owner == nil || !ownerHouse.Owner.IsRegistered() {
				s.hideHouseLoading(p)
				return
			}
			s.arriveAsGuest(p, ownerHouse)
		},
		2: func() { s.hideHouseLoading(p) },
	}, nil)
	return true
}

// arriveAsGuest puts the player into a house as a guest
// (House.Construction.js arriveAsGuest :621-630).
func (s *shared) arriveAsGuest(p *game.Player, house *House) {
	if p == nil || house == nil {
		return
	}
	if current := houseFor(p); current != nil && current != house {
		s.exitHouse(p)
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	if !inst.enter(p, false) {
		return
	}
	// Servant entry hook (see enterHouse): greets the guest
	// when the owner's servant is set to greet.
	s.EnterServantHouse(p, house)
	s.emitEvent("combat:clear-burn", map[string]any{"target": p})
	p.SendMessage(fmt.Sprintf("You enter %s's house.", house.Owner.GetDisplayName()))
	entry := game.Location{}
	if guestInst := s.houseInstance(house); guestInst != nil {
		entry = guestInst.getEntryLocation()
	}
	s.emitEvent("poh:entered", HouseEnteredEvent{Player: p, Location: entry})
}

// promptVisit asks for a friend's name and visits their house
// (House.Construction.js promptVisit :632-650, the name-input
// script 109 / resume_p_namedialog).
func (s *shared) promptVisit(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	sendClientScript(p, NameInputScript)
	// GAP: Go has no resume handler for the name-input script
	// (resume_p_namedialog); the prompt degrades to a message
	// telling the player to use the advertisement board or a
	// house portal instead. A later slice can wire the name
	// resume when the engine carries it.
	p.SendMessage("Enter a friend's name using the advertisement board, or visit from a house portal.")
}

// visitLastHouse revisits the last house the player visited
// this session (House.Construction.js visitLastHouse).
func (s *shared) visitLastHouse(p *game.Player) {
	if p == nil {
		return
	}
	if owner := s.lastVisited[p]; owner != nil {
		if s.visitHouse(p, owner) {
			return
		}
		return
	}
	p.SendMessage("You haven't visited anyone this session.")
}

// ---------------------------------------------------------------------------
// Adverts (House.Construction.js :704-852)
// ---------------------------------------------------------------------------

// advert is one player's advertisement
// (House.Construction.js :708-712).
type advert struct {
	owner     *game.Player
	expiresAt int64
}

// isAdvertised reports whether the player is advertising
// (House.Construction.js isAdvertised).
func (s *shared) isAdvertised(p *game.Player) bool {
	if p == nil {
		return false
	}
	ad, ok := s.adverts[p]
	return ok && ad != nil && ad.expiresAt > nowMillis()
}

// endAdvert ends the player's advertisement, clearing the
// board varbit (House.Construction.js endAdvert).
func (s *shared) endAdvert(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.adverts, p)
	if s.tablesOK() {
		sendVarbit(p, s.tables.BoardAdvertisingVarbit, 0)
	}
}

// offerAdvert offers to advertise the player's house when
// they are eligible (House.Construction.js offerAdvert
// :717-742): level 50, not already advertising, and the
// 30-minute cooldown since the last advert.
func (s *shared) offerAdvert(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	if constructionLevel(p) < AdvertLevel {
		p.SendMessage("You need a Construction level of 50 to advertise your house.")
		return
	}
	if s.isAdvertised(p) {
		p.SendMessage("You are already advertising your house.")
		return
	}
	if last, ok := s.lastAdvertised[p.GetLongUsername()]; ok && nowMillis()-last < int64(AdvertMinutes)*MinuteMs {
		p.SendMessage("You can only advertise your house once every 30 minutes.")
		return
	}
	askYesNo(p, "Would you like to advertise your house?", func(player *game.Player) {
		s.placeAdvert(player)
	})
}

// placeAdvert starts the 30-minute advertisement
// (House.Construction.js placeAdvert :744-758): the board
// varbit on, the house saved, and a countdown that ends it
// after ADVERT_TICKS (3000 ticks at 100 ticks/minute).
func (s *shared) placeAdvert(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	expires := nowMillis() + int64(AdvertMinutes)*MinuteMs
	s.adverts[p] = &advert{owner: p, expiresAt: expires}
	s.lastAdvertised[p.GetLongUsername()] = nowMillis()
	sendVarbit(p, s.tables.BoardAdvertisingVarbit, 1)
	p.SendMessage("Your house is now being advertised for 30 minutes.")
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(AdvertTicks, func(cycle int64) bool {
		s.endAdvert(p)
		return true
	})
	tm.Schedule(task)
}

// removeAdvertisement ends the player's advertisement from
// the board (House.Construction.js removeAdvertisement).
func (s *shared) removeAdvertisement(p *game.Player) {
	if p == nil {
		return
	}
	if !s.isAdvertised(p) {
		p.SendMessage("You are not advertising your house.")
		return
	}
	s.endAdvert(p)
	p.SendMessage("Your house is no longer being advertised.")
}

// advertisementRow renders one board row
// (House.Construction.js advertisementRow :783-790:
// name|location|level|altar|nexus|jewellery|pool|spellbook|
// armour|time|).
func (s *shared) advertisementRow(p *game.Player) string {
	if p == nil {
		return ""
	}
	house := houseStateFor(p)
	location := locationIDOf(house)
	// GAP: altar/nexus/jewellery/pool/spellbook/armour flags
	// are Slice C1/C2 content (Portals, Nexus, JewelleryBox,
	// Pool, SpellbookSwap, ArmourStand); Slice B rows always
	// carry 0 there.
	return fmt.Sprintf("%s|%d|%d|0|0|0|0|0|0|%d|",
		p.GetDisplayName(), location, constructionLevel(p), nowMillis())
}

// listedOwners returns the players whose houses the viewer
// may see: everyone except ironmen, who see only their own
// (House.Construction.js listedOwners :792-802).
func (s *shared) listedOwners(viewer *game.Player) []*game.Player {
	if viewer == nil {
		return nil
	}
	var owners []*game.Player
	for owner := range s.adverts {
		if owner == nil || !s.isAdvertised(owner) {
			continue
		}
		if s.isIronman(viewer) && owner != viewer {
			continue
		}
		owners = append(owners, owner)
		if len(owners) >= HouseBoardLastRow-1 {
			break
		}
	}
	return owners
}

// sendAdvertRows sends the board rows for the viewer's page
// (House.Construction.js sendAdvertRows :583-594): rows 1-200
// (HouseBoardLastRow) via the row script 3110 (row, text,
// location), the hourglass animation, and the flags range
// over the row components.
func (s *shared) sendAdvertRows(p *game.Player, owners []*game.Player, location int) {
	if p == nil || !s.tablesOK() {
		return
	}
	for row := 1; row <= HouseBoardLastRow; row++ {
		text := ""
		if row-1 < len(owners) {
			text = s.advertisementRow(owners[row-1])
		}
		sendClientScript(p, HouseBoardRowScript, game.ClientScriptInt(row), game.ClientScriptString(text), game.ClientScriptInt(location))
	}
	sendInterfaceAnimation(p, (s.tables.BoardInterface<<16)|s.tables.BoardHourglassComponent, s.tables.HourglassAnimationID)
	sendInterfaceFlagsRange(p, (s.tables.BoardInterface<<16)|s.tables.BoardRowComponent, 1, HouseBoardLastRow, 1<<1)
}

// viewAdvertisements opens the board for the player
// (House.Construction.js viewAdvertisements :596-606): the
// board's location is remembered per player (boardLocations)
// so a refresh keeps the same board.
func (s *shared) viewAdvertisements(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	location, ok := s.boardLocations[p]
	if !ok {
		location = s.nearbyHouseLocation(p)
		s.boardLocations[p] = location
	}
	sendInterfaceRemoval(p)
	sendInterface(p, s.tables.BoardInterface)
	s.sendAdvertRows(p, s.listedOwners(p), location)
}

// enterAdvertisedHouse enters a house from the board
// (House.Construction.js enterAdvertisedHouse :834-842).
func (s *shared) enterAdvertisedHouse(p *game.Player, owner *game.Player) {
	if p == nil || owner == nil {
		return
	}
	if s.visitHouse(p, owner) {
		s.lastVisited[p] = owner
	}
}

// showAdvertisements is the ::showadverts alias for the board
// (House.Construction.js showAdvertisements).
func (s *shared) showAdvertisements(p *game.Player) {
	s.viewAdvertisements(p)
}

// handleAdvertisementInterface handles clicks on the board
// interface (House.Construction.js handleAdvertisementInterface
// :844-852): a row click visits that house, the "Remove
// advertisement" button ends the player's own.
func (s *shared) handleAdvertisementInterface(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if event.GroupID != s.tables.BoardInterface {
		return false
	}
	if event.ChildID == s.tables.BoardAddRemoveComponent {
		s.removeAdvertisement(event.Player)
		event.Handled = true
		return true
	}
	if event.ChildID == s.tables.BoardRefreshComponent {
		location, ok := s.boardLocations[event.Player]
		if !ok {
			location = s.nearbyHouseLocation(event.Player)
		}
		s.sendAdvertRows(event.Player, s.listedOwners(event.Player), location)
		event.Handled = true
		return true
	}
	if event.ChildID >= s.tables.BoardRowComponent && event.ChildID < s.tables.BoardRowComponent+HouseBoardLastRow {
		row := event.ChildID - s.tables.BoardRowComponent
		owners := s.listedOwners(event.Player)
		if row >= 0 && row < len(owners) {
			s.enterAdvertisedHouse(event.Player, owners[row])
		}
		event.Handled = true
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Exit, lock, kick, options (House.Construction.js :853-1000)
// ---------------------------------------------------------------------------

// exitHouseTo answers "construction:exit-house" { player, to }:
// exits the house to the given tile (House.Construction.js
// exitHouseTo :853-864).
func (s *shared) exitHouseTo(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	to, _ := m["to"].(game.Location)
	if houseFor(p) == nil {
		return
	}
	s.exitHouse(p, to)
	m["handled"] = true
}

// exitHouse exits the player's house: stands from a chair,
// clears the viewers and pending menus, removes the interface,
// exits the instance, and clears the combat burn
// (House.Construction.js exitHouse :866-887). With no `to` the
// player goes to their house exit.
func (s *shared) exitHouse(p *game.Player, to ...game.Location) {
	if p == nil {
		return
	}
	house := houseFor(p)
	if house == nil {
		return
	}
	s.standFromChair(p)
	delete(s.viewers, p)
	delete(s.pendingRooms, p)
	delete(s.pendingFurniture, p)
	sendInterfaceRemoval(p)
	inst := s.houseInstance(house)
	dest := game.Location{}
	if len(to) > 0 && to[0] != (game.Location{}) {
		dest = to[0]
	} else if s.tablesOK() {
		x, y := s.tables.HouseExit(house.Save)
		dest = game.Location{X: x, Y: y, Z: 0}
	}
	// Without tables (NoCache mode) there is no exit tile to
	// resolve; skip the move rather than dropping the player
	// at (0, 0). The state clears below still run.
	if dest != (game.Location{}) {
		if inst != nil {
			inst.exit(p, dest)
		} else {
			game.MovePlayerTo(p, dest)
		}
	}
	s.emitEvent("combat:clear-burn", map[string]any{"target": p})
	s.syncHouseOptions(p)
	s.syncKickOption(p)
}

// leaveHouse is the ::leavehouse command
// (House.Construction.js leaveHouse :889-893).
func (s *shared) leaveHouse(p *game.Player) {
	if p == nil || houseFor(p) == nil {
		return
	}
	s.exitHouse(p)
}

// toggleHouseLock flips the house's locked flag
// (House.Construction.js toggleHouseLock :895-902).
func (s *shared) toggleHouseLock(p *game.Player) {
	if p == nil {
		return
	}
	// Only the owner can lock the portal
	// (House.Construction.js toggleHouseLock).
	if house := houseFor(p); house == nil || house.Owner != p {
		p.SendMessage("Only the owner can lock this portal.")
		return
	}
	save := houseStateFor(p)
	locked, _ := save["locked"].(bool)
	save["locked"] = !locked
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	if s.tablesOK() {
		sendVarbit(p, s.tables.HouseLockedVarbit, boolToInt(!locked))
	}
	s.syncHouseOptions(p)
}

// syncKickOption syncs the "Kick" player option (option 7):
// on for the owner while guests are in the house
// (House.Construction.js syncKickOption :904-917).
// GAP: the Go engine has no SendPlayerOption frame (no
// encoder in internal/protocol and no session sender), so the
// option cannot be shown on the client. The state is tracked
// here and the kick route (kickGuest, on
// "player:option-route") stays wired, so kicking works the
// moment a frame exists; guests are expelled from the house
// options interface instead ("Expel guests").
func (s *shared) syncKickOption(p *game.Player) {
	if p == nil {
		return
	}
	visible := false
	if house := activeHouses[p]; house != nil {
		if inst := s.instances[house]; inst != nil {
			for _, guest := range inst.players() {
				if guest != p {
					visible = true
					break
				}
			}
		}
	}
	s.kickVisible[p] = visible
}

// kickGuest handles a "Kick" player-option route on a guest
// (House.Construction.js kickGuest :919-928).
func (s *shared) kickGuest(payload any) {
	event, ok := payload.(plugins.PlayerOptionRouteEvent)
	if !ok {
		return
	}
	if event.Option != HouseKickOption {
		return
	}
	owner := event.Player
	guest := event.Target
	if owner == nil || guest == nil || houseFor(guest) == nil {
		return
	}
	if house := houseFor(guest); house != nil && house.Owner == owner {
		s.exitHouse(guest)
	}
}

// expelGuests expels every guest from the owner's house
// (House.Construction.js expelGuests :930-940).
func (s *shared) expelGuests(p *game.Player) {
	if p == nil {
		return
	}
	house := activeHouses[p]
	if house == nil {
		return
	}
	inst := s.instances[house]
	if inst == nil {
		return
	}
	for _, guest := range inst.players() {
		if guest != p {
			s.exitHouse(guest)
		}
	}
}

// syncHouseOptions syncs the house options varbits and, while
// the options are open, the "Number of rooms: N" string
// (House.Construction.js syncHouseOptions :942-968).
func (s *shared) syncHouseOptions(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	save := houseStateFor(p)
	house := activeHouses[p]
	if house == nil {
		house = &House{Save: save, Owner: p}
	}
	if inst := s.instances[house]; inst != nil {
		sendVarbit(p, s.tables.OptionsVarbits.BuildingMode, boolToInt(inst.buildingMode))
	}
	sendVarbit(p, s.tables.HouseLockedVarbit, boolToInt(houseLocked(house)))
	sendVarbit(p, s.tables.OptionsVarbits.DefaultBuildingMode, boolToInt(house.DefaultBuildingMode()))
	if s.houseOptionsOpen[p] {
		sendString(p, fmt.Sprintf("Number of rooms: %d", roomCount(save)), (s.tables.OptionsInterface<<16)|23)
	}
}

// openHouseSettings opens the house options interface
// (House.Construction.js openHouseSettings :970-985).
func (s *shared) openHouseSettings(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	s.houseOptionsOpen[p] = true
	sendSubInterface(p, s.tables.SettingsTargetUID, s.tables.SettingsSideInterface, 1)
	for _, child := range []int{1, 5, 6, 8, 9, 11, 12, 14, 15, 16, 17, 18, 19, 20, 21, 22} {
		sendInterfaceFlags(p, (s.tables.SettingsSideInterface<<16)|child, 1<<1)
	}
	s.syncHouseOptions(p)
}

// closeHouseOptions closes the options interface
// (House.Construction.js closeHouseOptions).
func (s *shared) closeHouseOptions(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	s.houseOptionsOpen[p] = false
	closeSubInterface(p, s.tables.SettingsTargetUID)
}

// closeHouseSettings handles the settings side closing
// (House.Construction.js closeHouseSettings). The Go engine
// has no "interface:close" event; the close arrives as
// "interface:closed" (game.InterfaceClosedEvent, which
// carries the InterfaceID).
func (s *shared) closeHouseSettings(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if ptr, ok := payload.(*game.InterfaceClosedEvent); ok && ptr != nil {
			event = *ptr
		} else {
			return
		}
	}
	if event.Player == nil || !s.tablesOK() {
		return
	}
	if event.InterfaceID == s.tables.SettingsSideInterface {
		s.closeHouseOptions(event.Player)
	}
}

// handleHouseOptions handles clicks on the house options
// interfaces (House.Construction.js handleHouseOptions
// :987-1049).
func (s *shared) handleHouseOptions(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	p := event.Player
	switch event.GroupID {
	case s.tables.OptionsInterface:
		switch event.ChildID {
		case 31:
			s.openHouseSettings(p)
		case 24:
			s.closeHouseOptions(p)
		}
		event.Handled = true
		return true
	case s.tables.SettingsSideInterface:
		switch event.ChildID {
		case 8, 9:
			s.teleportOutside(p)
		case 11, 12:
			save := houseStateFor(p)
			save["defaultBuildingMode"] = event.ChildID == 11
			p.SetAttribute(HOUSE_ATTRIBUTE, save)
			s.syncHouseOptions(p)
		case 14, 15, 16, 17, 18, 19:
			s.setDoorMode(p, event.ChildID-14)
		case 21:
			s.leaveHouse(p)
		case 22:
			// GAP: servants are Slice D; the button
			// degrades to a message.
			p.SendMessage("You don't have a servant.")
		case 5, 6:
			s.toggleBuildingMode(p)
		case 20:
			s.expelGuests(p)
		case 1:
			s.openHouseViewer(p)
		default:
			return false
		}
		if event.ChildID != 1 {
			sendSound(p, OptionSound, 1, 0)
		}
		event.Handled = true
		return true
	}
	return false
}

// setDoorMode sets the house door mode (0 closed, 1 open,
// 2 no doors) and refreshes the doors
// (House.Construction.js handleHouseOptions :1018-1023).
func (s *shared) setDoorMode(p *game.Player, mode int) {
	if p == nil {
		return
	}
	save := houseStateFor(p)
	save["doorMode"] = mode
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	if inst := s.instanceFor(p); inst != nil {
		inst.refreshDoors(p)
	}
	s.syncHouseOptions(p)
}

// teleportOutside moves the player to their house exit
// (House.Construction.js teleportOutside).
func (s *shared) teleportOutside(p *game.Player) {
	if p == nil {
		return
	}
	x, y := s.tables.HouseExit(houseStateFor(p))
	s.exitHouse(p, game.Location{X: x, Y: y, Z: 0})
}

// toggleBuildingMode flips building mode for the owner in
// their house (House.Construction.js toggleBuildingMode
// :1051-1068): refused while seated.
func (s *shared) toggleBuildingMode(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	if s.seated[p] != nil {
		p.SendMessage("You can't do that while sitting down.")
		return
	}
	house := houseFor(p)
	if house == nil || house.Owner != p {
		return
	}
	inst := s.houseInstance(house)
	if inst == nil {
		return
	}
	inst.setBuildingMode(!inst.buildingMode)
	s.enterHouse(p, inst.buildingMode, nil, "options")
}

// ---------------------------------------------------------------------------
// Login / logout / process (House.Construction.js :1670-1905)
// ---------------------------------------------------------------------------

// loginHouse handles a login: clears the options/kick state,
// and returns a player found in a (now-closed) house instance
// to their house exit (House.Construction.js loginHouse
// :1670-1695).
func (s *shared) loginHouse(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s.houseOptionsOpen[p] = false
	s.kickVisible[p] = false
	if s.tablesOK() && s.isAllocationLocation(p.Location()) {
		x, y := s.tables.HouseExit(houseStateFor(p))
		game.MovePlayerTo(p, game.Location{X: x, Y: y, Z: 0})
		p.SendMessage("Returned from your house after the instance closed.")
	}
	s.syncHouseOptions(p)
}

// logoutHouse handles a logout: stands from a chair, ends
// the advert, and releases the house, restoring the player
// out of the allocation (House.Construction.js logoutHouse
// :1697-1707).
func (s *shared) logoutHouse(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s.standFromChair(p)
	s.endAdvert(p)
	s.releaseHouse(p, true)
}

// processOccupant runs once a tick for a player in a house:
// chairs, and — in later slices — workbenches, servants,
// altars, combat rooms and dungeon content
// (House.Construction.js processOccupant :1709-1728).
func (s *shared) processOccupant(p *game.Player) {
	if p == nil || houseFor(p) == nil {
		return
	}
	s.processChair(p)
	s.syncKickOption(p)
}

// leftHouse handles a player leaving a house area: stands
// from a chair (House.Construction.js leftHouse :1730-1741;
// Workbench/GamesRoom/CombatRings/Tea are Slice C1/C2 gaps).
func (s *shared) leftHouse(p *game.Player) {
	if p == nil {
		return
	}
	s.standFromChair(p)
}

// recordRegionVisit marks Kourend/Varlamore visited when the
// player enters those regions (House.Construction.js
// recordRegionVisit :1890-1903). It lands on OnZoneEnter with
// two zones (see registerHouse): Kourend x[1024,2047]
// y[3200,4095], Varlamore x[1024,2047] y[2816,3199]. The
// private-area guard is inherent: house allocations live at
// x>=8192, outside both zones.
func (s *shared) recordRegionVisit(zone *plugins.Zone, varbit int) func(*plugins.ZoneEvent) {
	return func(event *plugins.ZoneEvent) {
		if event == nil || event.Player == nil || varbit <= 0 {
			return
		}
		p := event.Player
		if getVarbit(p, varbit) != 0 {
			return
		}
		sendVarbit(p, varbit, 1)
	}
}

// vengeanceSpellID and vengeanceOtherSpellID are the Lunar
// Vengeance spell ids (internal/game/combat_spells_data.go
// :410-411).
const (
	vengeanceOtherSpellID = 9135
	vengeanceSpellID      = 9136
)

// refuseHouseVengeance refuses Vengeance and Vengeance Other
// inside a house (House.Construction.js refuseHouseVengeance
// :1904-1913, OnSpellDisabled).
func (s *shared) refuseHouseVengeance(event *plugins.SpellDisabledEvent) {
	if event == nil || event.Player == nil || event.Disabled == nil {
		return
	}
	if houseFor(event.Player) == nil {
		return
	}
	if event.SpellID != vengeanceSpellID && event.SpellID != vengeanceOtherSpellID {
		return
	}
	event.Player.SendMessage("You can't use this spell inside a player-owned house.")
	*event.Disabled = true
}

// safeHouseDeath handles a death inside a house: the player
// keeps their items and leaves through the portal instead of
// dying at home (House.Construction.js safeHouseDeath :1825,
// preventDeath + resetAttributes + exitHouse). It lands on the
// existing seams — OnShouldDropItemsOnDeath (verified: it
// fires before drops are decided, internal/game/
// combat_death.go:361-364) with ShouldDrop=false, and
// OnPlayerDeath with Handled=true (skips the default home
// move, combat_death.go:400-425). No new hub family was
// needed; the only deviation from true preventDeath (no death
// sequence at all) is that the death event still fires and
// the combat state is reset here.
func (s *shared) safeHouseDeathShouldDrop(event *plugins.ShouldDropItemsOnDeathEvent) {
	if event == nil || event.Player == nil || event.ShouldDrop == nil {
		return
	}
	if houseFor(event.Player) != nil {
		*event.ShouldDrop = false
	}
}

// safeHouseDeathExit handles the house death: resets the
// combat state and exits through the portal
// (House.Construction.js safeHouseDeath, the OnPlayerDeath
// half).
func (s *shared) safeHouseDeathExit(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if houseFor(event.Player) == nil {
		return
	}
	if combat := event.Player.GetCombat(); combat != nil {
		combat.Reset()
		combat.SetVengeance(false)
	}
	// resetDeathAttributes: the TS resetAttributes on a
	// prevented death. The Go death path already resets the
	// combat state above; the house exit below is the
	// observable remainder.
	s.exitHouse(event.Player)
	event.Handled = true
}

// ---------------------------------------------------------------------------
// Teleport arrival + house tablet (House.Construction.js
// :1050-1160)
// ---------------------------------------------------------------------------

// houseTeleportArrival answers "spell:teleport-arrival"
// (name "teleport to house"): the "outside" option teleports
// to the house exit, anything else enters the house
// (House.Construction.js houseTeleportArrival :1067-1088).
func (s *shared) houseTeleportArrival(payload any) {
	event, ok := payload.(game.SpellTeleportArrivalPayload)
	if !ok {
		return
	}
	p := event.Player
	if p == nil || event.Name != "teleport to house" {
		return
	}
	if event.Option == "outside" {
		x, y := s.tables.HouseExit(houseStateFor(p))
		game.MovePlayerTo(p, game.Location{X: x, Y: y, Z: 0})
		return
	}
	s.enterHouse(p, houseDefaultBuildingMode(p), nil, "teleport")
}

// teleportLanded answers "teleport:landed": a teleport
// that started inside a house leaves it. The player
// lands on the teleport's tile, and the house state is
// cleared to that tile — without this, the active house
// stays set and logoutHouse drags the player back to
// the house exit (releaseHouse calls exitHouse with no
// destination whenever the active house is still set),
// so a nexus / jewellery-box / spell teleport out of
// the house never stuck (found live in the Phase 60
// nexus leg, 2026-11-30: the teleport landed in
// Varrock, the save came back at the house exit). A
// teleport that started outside (FromInstance false —
// including the house tablet's arrival) is untouched,
// and a "teleport to house" cast from inside still
// re-enters through its arrival handler, which runs
// after the landed event.
func (s *shared) teleportLanded(payload any) {
	landed, ok := payload.(*game.TeleportLandedPayload)
	if !ok || landed == nil || landed.Player == nil || !landed.FromInstance {
		return
	}
	p := landed.Player
	if houseFor(p) == nil {
		return
	}
	s.exitHouse(p, landed.To)
}

// houseDefaultBuildingMode reports the player's default
// building mode flag.
func houseDefaultBuildingMode(p *game.Player) bool {
	save := houseStateFor(p)
	mode, _ := save["defaultBuildingMode"].(bool)
	return mode
}

// houseTablet answers "construction:house-tablet" { player,
// destination, onArrival }: a teleport tablet to the player's
// house (House.Construction.js houseTablet :1090-1131). With
// no house the tablet is kept and the arrival is refused; the
// destination is the house exit, and on arrival the player
// enters the house — unless they asked to stay outside, or
// the tablet breaks mid-teleport (then the outside option
// still teleports them out).
func (s *shared) houseTablet(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	if houseStateFor(p)["owned"] == false {
		m["refused"] = true
		return
	}
	if dest, ok := m["destination"].(game.Location); ok {
		x, y := s.tables.HouseExit(houseStateFor(p))
		_ = dest
		m["destination"] = game.Location{X: x, Y: y, Z: 0}
	}
	m["onArrival"] = func(outside bool, broken bool) {
		if outside || broken {
			x, y := s.tables.HouseExit(houseStateFor(p))
			game.MovePlayerTo(p, game.Location{X: x, Y: y, Z: 0})
			return
		}
		s.enterHouse(p, houseDefaultBuildingMode(p), nil, "teleport")
	}
}

// spiritTreeHouse answers "construction:spirit-tree-house"
// { player, owns, location, built }: whether the player's
// house has a spirit tree (House.Construction.js
// spiritTreeHouse :1133-1156; the tree is the garden
// centrepiece "SPIRIT_TREE").
func (s *shared) spiritTreeHouse(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	save := houseStateFor(p)
	owned := save["owned"] != false
	m["owns"] = owned
	m["location"] = locationIDOf(save)
	garden := RoomAt(save, 1, 4, 4)
	m["built"] = owned && garden != nil && garden.Key() == "GARDEN" &&
		garden.Furniture("CENTERPIECE") == "SPIRIT_TREE"
}

// spiritTreeTravel answers "construction:spirit-tree-travel"
// { player, ... }: travels to the player's house through
// their spirit tree, landing beside it
// (House.Construction.js spiritTreeTravel :1158-1181). It
// fails closed when there is no tree: no spirit-tree network
// exists in Go yet (gap 40), so nothing emits this event
// today; the handler itself is complete.
func (s *shared) spiritTreeTravel(payload any) {
	m := mapPayload(payload)
	p := mapPlayer(m)
	if m == nil || p == nil {
		return
	}
	save := houseStateFor(p)
	garden := RoomAt(save, 1, 4, 4)
	if garden == nil || garden.Key() != "GARDEN" || garden.Furniture("CENTERPIECE") != "SPIRIT_TREE" {
		m["handled"] = false
		return
	}
	house := s.openHouse(p)
	if house == nil {
		m["handled"] = false
		return
	}
	s.teleportIntoHouse(p, false, func(inst *PlayerHouseInstance) game.Location {
		if inst == nil {
			return game.Location{}
		}
		return inst.spiritTreeLanding()
	})
	m["handled"] = true
}

// ---------------------------------------------------------------------------
// Item / interface dispatch + registration
// (House.Construction.js :1600-1670, attach :1914-1990)
// ---------------------------------------------------------------------------

// houseCommand is the ::house command (House.Construction.js
// houseCommand).
func (s *shared) houseCommand(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.openHouseSettings(event.Player)
	return true
}

// handleHouseItem handles house items used on objects:
// a tinderbox (or marren till) on a burner lights it
// (House.Construction.js handleHouseItem). GAP: burners are
// Slice C1 (Fireplaces); the handler degrades to a message.
func (s *shared) handleHouseItem(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if houseFor(event.Player) == nil {
		return false
	}
	if event.ItemID == s.tables.TinderboxID {
		event.Player.SendMessage("There is nothing to light here.")
		event.Handled = true
		return true
	}
	return false
}

// handleHouseInterface dispatches interface clicks to the
// house interfaces (House.Construction.js
// handleHouseInterface :1650-1668): the board, the options,
// the furniture-creation list, the room viewer, the room
// list, and the generic menu.
func (s *shared) handleHouseInterface(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if s.handleAdvertisementInterface(event) {
		return
	}
	if s.handleHouseOptions(event) {
		return
	}
	if s.handleFurnitureInterface(event) {
		return
	}
	if s.handleHouseViewer(event) {
		return
	}
	if s.selectRoomFromInterface(event) {
		return
	}
	chooseOption(event)
}

// registerHouse registers the house-core hooks
// (House.Construction.js attach :1914-1990, the house half).
// The coordinator wires register() to call this at merge;
// it is not called from anywhere in this slice.
func (s *shared) registerHouse(api *plugins.Api) {
	// Ownership + exits.
	api.OnCustomEvent("construction:owns-house", s.ownsHouse)
	api.OnCustomEvent("construction:grant-house", s.grantHouse)
	api.OnCustomEvent("construction:random-house", s.randomHouse)
	api.OnCustomEvent("construction:exit-house", s.exitHouseTo)
	api.OnCustomEvent("construction:house-tablet", s.houseTablet)
	api.OnCustomEvent("construction:spirit-tree-house", s.spiritTreeHouse)
	api.OnCustomEvent("construction:spirit-tree-travel", s.spiritTreeTravel)
	api.OnCustomEvent("spell:teleport-arrival", s.houseTeleportArrival)
	api.OnCustomEvent(game.TeleportLandedEventName, s.teleportLanded)

	// Death + spell refusals.
	api.OnShouldDropItemsOnDeath(s.safeHouseDeathShouldDrop)
	api.OnPlayerDeath(s.safeHouseDeathExit)
	api.OnSpellDisabled(s.refuseHouseVengeance)

	// Login / logout / disconnect / process.
	api.OnPlayerLogin(s.loginHouse)
	api.OnPlayerLogout(s.logoutHouse)
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			s.logoutHouse(&plugins.PlayerLogoutEvent{Player: event.Player})
		}
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event != nil && event.Player != nil && houseFor(event.Player) != nil {
			s.processOccupant(event.Player)
		}
	})

	// Region visits (Kourend / Varlamore): OnZoneEnter, no
	// new hub family (see recordRegionVisit).
	kourend := &plugins.Zone{MinX: 1024, MinY: 3200, MaxX: 2047, MaxY: 4095}
	varlamore := &plugins.Zone{MinX: 1024, MinY: 2816, MaxX: 2047, MaxY: 3199}
	api.OnZoneEnter(kourend, s.recordRegionVisit(kourend, s.extraIDs().kourendVisited))
	api.OnZoneEnter(varlamore, s.recordRegionVisit(varlamore, s.extraIDs().varlamoreVisited))

	// Portal + board clicks, and the door toggle
	// (House.Construction.js attach :1946-1953). Without tables
	// (NoCache mode) there are no portal ids to bind; the
	// table-independent hooks below still register.
	if s.tables != nil {
		api.OnObjectFirstClick(s.tables.HousePortalIDs, s.onPortalMenuClick)
		api.OnObjectSecondClick(s.tables.HousePortalIDs, s.onPortalEnterClick)
		api.OnObjectThirdClick(s.tables.HousePortalIDs, s.onPortalBuildingClick)
		api.OnObjectFourthClick(s.tables.HousePortalIDs, s.onPortalVisitClick)
		api.OnObjectInteractionNamed("House Advertisement", map[string]plugins.ObjectInteractionHandler{
			"View": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				s.showAdvertisements(event.Player)
				return true
			},
			"Add-House": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				s.offerAdvert(event.Player)
				return true
			},
			"Visit-Last": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				s.visitLastHouse(event.Player)
				return true
			},
		})
		api.OnObjectFirstClick([]int{s.tables.ExitPortalID}, s.onExitPortalLeave)
		api.OnObjectSecondClick([]int{s.tables.ExitPortalID}, s.onExitPortalLock)
		api.OnObjectThirdClick([]int{s.tables.ExitPortalID}, s.onExitPortalAdvert)
		api.OnObjectFirstClick(s.tables.HousePortalIDs, func(event *plugins.ObjectInteractionEvent) bool {
			// A portal click outside a house records the click
			// for the Yanille diary check.
			if event != nil && event.Player != nil && houseFor(event.Player) == nil {
				s.notePortalClick(event.Player, event.Location)
			}
			return false
		})
	} // end tables != nil (portal bindings)
	api.OnCustomEvent("door:toggle", func(payload any) {
		event, ok := payload.(doors.DoorToggleEvent)
		if !ok {
			return
		}
		if event.Player == nil || houseFor(event.Player) == nil {
			return
		}
		s.openHouseDoor(&event)
	})

	// Interface + menu handling.
	api.OnInterfaceActionClick(s.handleHouseInterface)
	api.OnCustomEvent("interface:closed", menuClosed)
	api.OnCustomEvent("interface:closed", s.closeHouseSettings)
	api.OnPlayerLogout(closeMenu)

	// Player-option kick route.
	api.OnCustomEvent("player:option-route", s.kickGuest)

	// Commands.
	api.RegisterCommand("house", s.houseCommand, 0, "Open the house options.")
}
