package construction

//go:generate go run gen_tables.go

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables carries everything the Construction port resolves from
// the rev-242 cache at load (Data.Construction.js:1-60,
// Ids.Construction.js) plus the transcribed hand data
// (tables_data.go). A cache name the port needs but the cache
// lacks fails the load (the Ids.Construction.js rule — a cache
// update can't leave a stale id behind).
//
// Cache-derived fields resolve from the rev-242 cache DB tables
// at load: furniture names, levels, menu icons, materials and
// the hidden flag from DB table `furniture` (110), room levels
// and costs from `poh_room` (111), and each room's furniture
// rows in house-viewer slot order from its `hotspot` rows'
// `builddata` (`poh_hotspot`, 112). The hand data keeps only
// what the cache doesn't: each piece's experience, built locs,
// build animation, tools and upgrade source; each room's
// template chunk and hotspot keys; the hotspot locs.
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same as every other skill.

// Tables is the loaded Construction table set.
type Tables struct {
	defs *cache.CacheDefinitions

	itemsByName map[string]int
	npcsByName  map[string]int

	// Buildables is the resolved furniture list, in
	// furniture.json order.
	Buildables []*Buildable
	// Rooms is the resolved room list, in rooms.json order.
	Rooms []*Room
	// Hotspots is the resolved hotspot list, in hotspots.json
	// order.
	Hotspots []*Hotspot
	// Styles is the resolved house-style list, in
	// house-styles.json order.
	Styles []HouseStyle
	// Locations is the resolved house-location list, in
	// house-locations.json order.
	Locations []HouseLocation
	// Servants is the resolved servant list
	// (Servants.Construction.js:20-25), in hire order.
	Servants []ServantDef
	// ChiefServantNPCID is the chief servant's NPC id
	// (Servants.Construction.js, Npcs.CHIEF_SERVANT).
	ChiefServantNPCID int

	// RoomByKey maps a room key to its row
	// (Data.Construction.js ROOM_BY_KEY).
	RoomByKey map[string]*Room
	// HotspotByObjectID maps a hotspot loc id to its hotspot
	// (Data.Construction.js HOTSPOT_BY_OBJECT_ID).
	HotspotByObjectID map[int]*Hotspot
	// HotspotByKey maps a hotspot key to its hotspot
	// (Data.Construction.js HOTSPOT_BY_KEY).
	HotspotByKey map[string]*Hotspot
	// BuildableByKey maps a buildable key to its row
	// (Data.Construction.js BUILDABLE_BY_KEY).
	BuildableByKey map[string]*Buildable
	// HotspotsByRoom maps a room key to the room's own
	// hotspots by loc id (Data.Construction.js HOTSPOTS_BY_ROOM:
	// some hotspot locs are shared between rooms, so a room's
	// own hotspots decide what a loc is there).
	HotspotsByRoom map[string]map[int]*Hotspot
	// ViewerFurniture maps a room id to its furniture rows in
	// house-viewer slot order (Data.Construction.js
	// CONSTRUCTION_VIEWER_FURNITURE): per hotspot row, the
	// builddata menu row ids.
	ViewerFurniture map[int][][]int
	// RoomRowByID maps a room id to its poh_room DB row id
	// (Data.Construction.js ROOM_ROW_BY_ID).
	RoomRowByID map[int]int
	// RoomDoorHotspotIDs is the set of room-door hotspot loc
	// ids: poh_hotspot_door* locs plus every style's door
	// hotspots (Data.Construction.js ROOM_DOOR_HOTSPOT_IDS,
	// House.Construction.js:69).
	RoomDoorHotspotIDs map[int]bool

	// HousePortalIDs is every location's portal loc plus the
	// diary portal (House.Construction.js:65).
	HousePortalIDs []int
	// ExitPortalID is the exit-portal loc
	// (House.Construction.js:66, poh_exit_portal).
	ExitPortalID int
	// DiaryPortalID is the Yanille diary portal loc
	// (House.Construction.js:59, poh_portal_op).
	DiaryPortalID int
	// YanillePortalID is the Yanille location's portal loc
	// (House.Construction.js:61).
	YanillePortalID int
	// GardenCenterpieceHotspotID is the garden centrepiece
	// space loc (House.Construction.js:68, poh_crude_garden_1).
	GardenCenterpieceHotspotID int

	// BuildAnimationID is the build sequence
	// (House.Construction.js:56, human_poh_build).
	BuildAnimationID int
	// RemoveAnimationID is the furniture-removal sequence
	// (House.Construction.js:77, human_throw_away).
	RemoveAnimationID int
	// HourglassAnimationID is the advert-board hourglass
	// sequence (House.Construction.js:89, sandtimer_30secs).
	HourglassAnimationID int

	// Hammers, Saws and NailIDs are the tool item ids in TS
	// order (House.Construction.js:45-53).
	Hammers []int
	Saws    []int
	NailIDs []int
	// HammerID, SawID, TinderboxID and CoinsID are the single
	// tool/currency item ids.
	HammerID    int
	SawID       int
	TinderboxID int
	CoinsID     int

	// HouseLockedVarbit is the house-locked varbit
	// (House.Construction.js:67, poh_house_locked).
	HouseLockedVarbit int
	// BoardLastLocVarbit is the advert-board last-location
	// varbit (House.Construction.js:83, poh_board_last_loc).
	BoardLastLocVarbit int
	// BoardAdvertisingVarbit is the advert-board advertising
	// varbit (House.Construction.js:84, poh_board_advertising).
	BoardAdvertisingVarbit int
	// OptionsVarbits are the house-options varbits
	// (House.Construction.js, OPTIONS_VARBITS).
	OptionsVarbits OptionsVarbits
	// MinimapStateVarbit and BusyVarbit drive the house
	// loading screen (House.Construction.js).
	MinimapStateVarbit int
	BusyVarbit         int
	// ServantTypeVarbit, ServantPayVarbit and
	// ServantLastTaskVarbit are the servant varbits
	// (Servants.Construction.js:13-15).
	ServantTypeVarbit     int
	ServantPayVarbit      int
	ServantLastTaskVarbit int

	// FurnitureBuildInterface is the furniture-creation
	// interface (House.Construction.js:72, poh_furniture_creation).
	FurnitureBuildInterface int
	// FurnitureBuildListUID is the furniture list component
	// ((iface << 16) | 2 — House.Construction.js:73).
	FurnitureBuildListUID int
	// BoardInterface is the advert-board interface
	// (House.Construction.js:78, poh_board).
	BoardInterface int
	// BoardRowComponent is the board row button component
	// (House.Construction.js:85, poh_board:button).
	BoardRowComponent int
	// BoardHourglassComponent is the board hourglass component
	// (House.Construction.js:86, poh_board:hourglass).
	BoardHourglassComponent int
	// BoardAddRemoveComponent is the board add/remove component
	// (House.Construction.js:87, poh_board:addremove).
	BoardAddRemoveComponent int
	// BoardRefreshComponent is the board refresh component
	// (House.Construction.js:88, poh_board:refresh_button).
	BoardRefreshComponent int
	// OptionsInterface is the house-options interface
	// (House.Construction.js, poh_options).
	OptionsInterface int
	// SettingsSideInterface is the settings side interface
	// (House.Construction.js, settings_side).
	SettingsSideInterface int
	// SettingsTargetUID is the settings target component
	// (House.Construction.js, toplevel_osrs_stretch:side11).
	SettingsTargetUID int
	// LoadingInterface is the house loading interface
	// (House.Construction.js, poh_loading).
	LoadingInterface int
	// OverlayAtmosphereUID is the loading overlay component
	// (House.Construction.js,
	// toplevel_osrs_stretch:overlay_atmosphere).
	OverlayAtmosphereUID int
}

// OptionsVarbits are the house-options varbits
// (House.Construction.js, OPTIONS_VARBITS).
type OptionsVarbits struct {
	Location            int
	Style               int
	BuildingMode        int
	TeleportOutside     int
	DefaultBuildingMode int
	Doors               int
}

// LoadFromCache resolves the Construction tables from the
// rev-242 cache definitions, overlaying the transcribed hand
// data (Data.Construction.js). A nil defs loads the hand data
// only (NoCache mode: handlers degrade to a no-op). Any cache
// name the port needs but the cache lacks fails the load.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	t := &Tables{
		defs:               defs,
		RoomByKey:          map[string]*Room{},
		HotspotByObjectID:  map[int]*Hotspot{},
		HotspotByKey:       map[string]*Hotspot{},
		BuildableByKey:     map[string]*Buildable{},
		HotspotsByRoom:     map[string]map[int]*Hotspot{},
		ViewerFurniture:    map[int][][]int{},
		RoomRowByID:        map[int]int{},
		RoomDoorHotspotIDs: map[int]bool{},
	}
	if err := t.buildHandData(); err != nil {
		return nil, err
	}
	if defs == nil {
		return t, nil
	}
	if err := t.buildItemIndexes(); err != nil {
		return nil, err
	}
	if err := t.resolveCacheTables(); err != nil {
		return nil, err
	}
	return t, nil
}

// buildHandData fills the tables from the transcribed JSONs
// (tables_data.go), before any cache overlay.
func (t *Tables) buildHandData() error {
	for _, row := range roomsRows {
		t.Rooms = append(t.Rooms, &Room{
			Key: row.Key, ID: row.ID, Name: row.Name,
			Level: 1, Cost: 0,
			SourceChunkX: row.SourceChunkX, SourceChunkY: row.SourceChunkY,
			Outdoors: row.Outdoors, Basement: row.Basement,
			Hotspots: append([]string(nil), row.Hotspots...),
		})
	}
	for _, row := range t.Rooms {
		t.RoomByKey[row.Key] = row
	}
	for _, row := range hotspotsRows {
		hotspot := &Hotspot{
			Key:        row.Key,
			ObjectIDs:  append([]int(nil), row.ObjectIDs...),
			Buildables: append([]string(nil), row.Buildables...),
		}
		t.Hotspots = append(t.Hotspots, hotspot)
		t.HotspotByKey[hotspot.Key] = hotspot
		for _, id := range hotspot.ObjectIDs {
			t.HotspotByObjectID[id] = hotspot
		}
	}
	// HOTSPOTS_BY_ROOM: a room's own hotspots by loc id, in
	// reverse so the room's first-listed hotspot wins a shared
	// loc (Data.Construction.js).
	for _, room := range t.Rooms {
		byID := map[int]*Hotspot{}
		for i := len(room.Hotspots) - 1; i >= 0; i-- {
			hotspot := t.HotspotByKey[room.Hotspots[i]]
			if hotspot == nil {
				continue
			}
			for _, id := range hotspot.ObjectIDs {
				byID[id] = hotspot
			}
		}
		t.HotspotsByRoom[room.Key] = byID
	}
	for _, row := range houseStylesRows {
		style := HouseStyle{
			Name: row.Name, Level: row.Level, Cost: row.Cost,
			Wall: row.Wall, Window: row.Window,
			DoorHotspots: append([]int(nil), row.DoorHotspots...),
			Doors:        append([]int(nil), row.Doors...),
			Holiday:      row.Holiday, Blueprint: row.Blueprint,
		}
		if row.LoadingJingle != nil {
			style.LoadingJingle = *row.LoadingJingle
		}
		t.Styles = append(t.Styles, style)
	}
	for _, row := range houseLocationsRows {
		t.Locations = append(t.Locations, HouseLocation{
			ID: row.ID, Name: row.Name, Level: row.Level,
			Cost: row.Cost, Portal: row.Portal, Board: row.Board,
			X: row.X, Y: row.Y,
		})
	}
	for _, def := range servantDefs {
		t.Servants = append(t.Servants, def)
	}
	// Buildables start as the hand rows; the cache overlay in
	// resolveCacheTables fills the cache-derived fields.
	for _, row := range furnitureRows {
		b := &Buildable{
			Key: row.Key, Experience: row.Experience,
			BuildAnimationID: row.BuildAnimationID,
			ObjectIDs:        append([]int(nil), row.ObjectIDs...),
			SavesAs:          row.SavesAs, Tool: row.Tool,
			MenuRowID: 0, MenuItemID: -1, Level: 1,
		}
		if row.BuildSound != nil && !*row.BuildSound {
			b.NoBuildSound = true
		}
		if row.Level != nil {
			b.Level = *row.Level
			b.HandLevel = row.Level
		}
		if row.MenuItemID != nil {
			b.MenuItemID = *row.MenuItemID
		}
		if row.MenuRowID != nil {
			// The menu row id is the furniture DB row id the
			// build menu (script 1404/1406) and the viewer
			// resolve through table 110; without it every
			// hotspotChoices filter (MenuRowID != 0) drops
			// the piece. (Slice B fix: the field stayed 0.)
			b.MenuRowID = *row.MenuRowID
		}
		if row.SecondSkillExperience != nil {
			b.SecondSkillExperience = *row.SecondSkillExperience
		}
		if row.FarmingExperience != nil {
			b.FarmingExperience = *row.FarmingExperience
		}
		for _, m := range row.Materials {
			material := Material{Amount: m.Amount, Source: m.Source}
			if m.ItemID != nil {
				material.ItemID = *m.ItemID
			}
			b.Materials = append(b.Materials, material)
		}
		t.Buildables = append(t.Buildables, b)
		t.BuildableByKey[b.Key] = b
	}
	return nil
}

// buildItemIndexes builds the display-name item and NPC
// indexes (the runecrafting LoadFromCache precedent).
func (t *Tables) buildItemIndexes() error {
	t.itemsByName = map[string]int{}
	t.npcsByName = map[string]int{}
	counts := t.defs.GetCounts()
	for id := 0; id < counts.Items; id++ {
		obj := t.defs.GetItem(id)
		if obj == nil || obj.Name == "" {
			continue
		}
		key := strings.ToLower(obj.Name)
		if _, ok := t.itemsByName[key]; !ok {
			if obj.NoteTemplate != -1 || obj.PlaceholderTemplate != -1 {
				continue
			}
			t.itemsByName[key] = id
		}
	}
	for id := 0; id < counts.NPCs; id++ {
		npc := t.defs.GetNpc(id)
		if npc == nil || npc.Name == "" {
			continue
		}
		key := strings.ToLower(npc.Name)
		if _, ok := t.npcsByName[key]; !ok {
			t.npcsByName[key] = id
		}
	}
	return nil
}

// resolver collects unresolved cache names so Load fails closed
// with every missing name listed (the fletching tables.go
// precedent).
type resolver struct {
	defs    *cache.CacheDefinitions
	missing []string
}

func (r *resolver) loc(name string, dst *int) {
	id, ok, err := r.defs.GetLocId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "loc:"+name)
		return
	}
	*dst = id
}

func (r *resolver) npc(name string, dst *int) {
	id, ok, err := r.defs.GetNpcId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "npc:"+name)
		return
	}
	*dst = id
}

// npcDisplay resolves an NPC by gameval name, falling back to
// the display name (the chief servant has no gameval name in
// the rev-242 cache — "chief_servant" answers not-found — so
// it resolves by its "Chief servant" display name).
func (r *resolver) npcDisplay(gameval, display string, dst *int, npcsByName map[string]int) {
	if id, ok, err := r.defs.GetNpcId(gameval); err == nil && ok && id > 0 {
		*dst = id
		return
	}
	if id, ok := npcsByName[strings.ToLower(display)]; ok && id > 0 {
		*dst = id
		return
	}
	r.missing = append(r.missing, "npc:"+gameval)
}

func (r *resolver) seq(name string, dst *int) {
	id, ok, err := r.defs.GetSeqId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "seq:"+name)
		return
	}
	*dst = id
}

func (r *resolver) varbit(name string, dst *int) {
	id, ok, err := r.defs.GetVarbitId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "varbit:"+name)
		return
	}
	*dst = id
}

func (r *resolver) iface(name string, dst *int) {
	id, ok, err := r.defs.GetInterfaceId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "interface:"+name)
		return
	}
	*dst = id
}

func (r *resolver) component(name string, dst *int) {
	id, ok, err := r.defs.GetComponentId(name)
	if err != nil || !ok || id <= 0 {
		r.missing = append(r.missing, "component:"+name)
		return
	}
	*dst = id
}

// obj resolves an item by gameval name, falling back to the
// display name (the gameval is the TS ItemIdentifiers name
// lowercased; off-hand variants share a display name with the
// main hand, so the gameval wins when it exists). An empty
// gameval resolves by display name only.
func (r *resolver) obj(gameval, display string, dst *int, itemsByName map[string]int) {
	if gameval != "" {
		if id, ok, err := r.defs.GetObjId(gameval); err == nil && ok && id > 0 {
			*dst = id
			return
		}
	}
	if display != "" {
		if id, ok := itemsByName[strings.ToLower(display)]; ok && id > 0 {
			*dst = id
			return
		}
	}
	if gameval != "" {
		r.missing = append(r.missing, "obj:"+gameval)
	} else {
		r.missing = append(r.missing, "obj:display:"+display)
	}
}

// dbTable resolves a DB table id by gameval name.
func (r *resolver) dbTable(name string) (int, bool) {
	id, ok, err := r.defs.GetDbTableId(name)
	if err != nil || !ok {
		r.missing = append(r.missing, "dbtable:"+name)
		return 0, false
	}
	return id, true
}

// dbColumn resolves a DB table column id by gameval name.
func (r *resolver) dbColumn(tableID int, name string) (int, bool) {
	id, ok, err := r.defs.GetDbColumn(tableID, name)
	if err != nil || !ok {
		r.missing = append(r.missing, "dbcolumn:"+name)
		return 0, false
	}
	return id, true
}

// resolveCacheTables applies the cache overlay: DB tables
// 110/111/112, the Ids lookups, and the item/varbit/interface
// resolutions.
func (t *Tables) resolveCacheTables() error {
	defs := t.defs
	r := &resolver{defs: defs}

	// DB tables (Data.Construction.js:1-60).
	furnitureTable, okF := r.dbTable("furniture")
	roomTable, okR := r.dbTable("poh_room")
	hotspotTable, okH := r.dbTable("poh_hotspot")
	if okF && furnitureTable != furnitureTableID {
		return fmt.Errorf("construction: furniture table id %d, want %d", furnitureTable, furnitureTableID)
	}
	if okR && roomTable != pohRoomTableID {
		return fmt.Errorf("construction: poh_room table id %d, want %d", roomTable, pohRoomTableID)
	}
	if okH && hotspotTable != pohHotspotTableID {
		return fmt.Errorf("construction: poh_hotspot table id %d, want %d", hotspotTable, pohHotspotTableID)
	}
	if len(r.missing) > 0 {
		return fmt.Errorf("construction: cache is missing %v", r.missing)
	}

	// DB columns.
	fMenuObj, _ := r.dbColumn(furnitureTable, "model_obj")
	fName, _ := r.dbColumn(furnitureTable, "name")
	fMaterials, _ := r.dbColumn(furnitureTable, "material_cost")
	fLevel, _ := r.dbColumn(furnitureTable, "level_requirement")
	fHidden, _ := r.dbColumn(furnitureTable, "hidden_in_build_menu")
	roomCost, _ := r.dbColumn(roomTable, "cost")
	roomIDCol, _ := r.dbColumn(roomTable, "room_type")
	roomLevel, _ := r.dbColumn(roomTable, "level_requirement")
	roomHotspots, _ := r.dbColumn(roomTable, "hotspot")
	buildData, _ := r.dbColumn(hotspotTable, "builddata")
	if len(r.missing) > 0 {
		return fmt.Errorf("construction: cache is missing %v", r.missing)
	}

	// Furniture overlay (Data.Construction.js:46-60).
	for i, row := range furnitureRows {
		b := t.Buildables[i]
		if row.MenuRowID == nil {
			// No cache row: the hand data stands, with the
			// derived name (key lowercased, underscores to
			// spaces).
			b.Name = strings.ToLower(strings.ReplaceAll(row.Key, "_", " "))
			continue
		}
		dbRow, err := defs.GetDbRow(*row.MenuRowID)
		if err != nil {
			return err
		}
		if dbRow == nil {
			b.Name = strings.ToLower(strings.ReplaceAll(row.Key, "_", " "))
			continue
		}
		if name := dbRow.Column(fName); len(name) > 0 {
			if str, ok := name[0].(string); ok && str != "" {
				b.Name = str
			} else {
				b.Name = row.Key
			}
		} else {
			b.Name = row.Key
		}
		level, secondary, invalid := cacheLevels(dbRow, fLevel)
		b.Level = level
		b.SecondaryLevels = secondary
		b.InvalidLevels = invalid
		if menuObj := dbRow.Column(fMenuObj); len(menuObj) > 0 {
			b.MenuItemID = numInt(menuObj[0])
		} else {
			b.MenuItemID = -1
		}
		b.Hidden = dbRow.Int(fHidden, 0) == 1
		// Materials: the hand data's non-item sources survive
		// (upgrade sources and NAILS); the cache supplies the
		// item materials (Data.Construction.js:54-56).
		own := make([]Material, 0, len(b.Materials))
		for _, m := range b.Materials {
			if m.ItemID == 0 && m.Source != "NAILS" {
				own = append(own, m)
			}
		}
		b.Materials = append(own, cacheMaterials(dbRow, fMaterials)...)
	}

	// Room overlay (Data.Construction.js:62-78): level and cost
	// from poh_room; the viewer furniture in slot order.
	roomRows, err := defs.GetDbTableRows(roomTable)
	if err != nil {
		return err
	}
	byID := map[int]*cache.DbRowType{}
	for _, row := range roomRows {
		byID[row.Int(roomIDCol, -1)] = row
	}
	for _, room := range t.Rooms {
		row := byID[room.ID]
		if row == nil {
			continue
		}
		t.RoomRowByID[room.ID] = row.ID()
		if level := row.Column(roomLevel); len(level) > 1 {
			room.Level = numInt(level[1])
		}
		if cost := row.Column(roomCost); len(cost) > 0 {
			room.Cost = numInt(cost[0])
		}
	}
	for id, row := range byID {
		if id <= 0 {
			continue
		}
		viewer := [][]int{}
		for _, hotspotRowID := range row.Column(roomHotspots) {
			hotspotDbRow, err := defs.GetDbRow(numInt(hotspotRowID))
			if err != nil {
				return err
			}
			if hotspotDbRow == nil {
				viewer = append(viewer, []int{})
				continue
			}
			choices := []int{}
			for _, v := range hotspotDbRow.Column(buildData) {
				choices = append(choices, numInt(v))
			}
			viewer = append(viewer, choices)
		}
		t.ViewerFurniture[id] = viewer
	}

	// Room-door hotspot ids: every poh_hotspot_door* loc plus
	// every style's door hotspots
	// (Data.Construction.js, House.Construction.js:69).
	locNames, err := defs.GetLocNames()
	if err != nil {
		return err
	}
	for id, name := range locNames {
		if strings.HasPrefix(name, "poh_hotspot_door") {
			t.RoomDoorHotspotIDs[id] = true
		}
	}
	for _, style := range t.Styles {
		for _, id := range style.DoorHotspots {
			t.RoomDoorHotspotIDs[id] = true
		}
	}

	// Ids (Ids.Construction.js + House.Construction.js).
	r.loc("poh_exit_portal", &t.ExitPortalID)
	r.loc("poh_portal_op", &t.DiaryPortalID)
	r.loc("poh_crude_garden_1", &t.GardenCenterpieceHotspotID)
	r.seq("human_poh_build", &t.BuildAnimationID)
	r.seq("human_throw_away", &t.RemoveAnimationID)
	r.seq("sandtimer_30secs", &t.HourglassAnimationID)
	r.varbit("poh_house_locked", &t.HouseLockedVarbit)
	r.varbit("poh_board_last_loc", &t.BoardLastLocVarbit)
	r.varbit("poh_board_advertising", &t.BoardAdvertisingVarbit)
	r.varbit("poh_house_location", &t.OptionsVarbits.Location)
	r.varbit("poh_house_style", &t.OptionsVarbits.Style)
	r.varbit("poh_building_mode", &t.OptionsVarbits.BuildingMode)
	r.varbit("poh_tele_toggle", &t.OptionsVarbits.TeleportOutside)
	r.varbit("poh_teleport_building_mode", &t.OptionsVarbits.DefaultBuildingMode)
	r.varbit("poh_doors_option", &t.OptionsVarbits.Doors)
	r.varbit("minimap_state", &t.MinimapStateVarbit)
	r.varbit("busy", &t.BusyVarbit)
	r.varbit("poh_servant_type", &t.ServantTypeVarbit)
	r.varbit("poh_servant_pay", &t.ServantPayVarbit)
	r.varbit("poh_servant_lasttasktype", &t.ServantLastTaskVarbit)
	r.iface("poh_furniture_creation", &t.FurnitureBuildInterface)
	r.iface("poh_board", &t.BoardInterface)
	r.iface("poh_options", &t.OptionsInterface)
	r.iface("settings_side", &t.SettingsSideInterface)
	r.iface("poh_loading", &t.LoadingInterface)
	r.component("poh_board:button", &t.BoardRowComponent)
	r.component("poh_board:hourglass", &t.BoardHourglassComponent)
	r.component("poh_board:addremove", &t.BoardAddRemoveComponent)
	r.component("poh_board:refresh_button", &t.BoardRefreshComponent)
	r.component("toplevel_osrs_stretch:side11", &t.SettingsTargetUID)
	r.component("toplevel_osrs_stretch:overlay_atmosphere", &t.OverlayAtmosphereUID)
	t.FurnitureBuildListUID = (t.FurnitureBuildInterface << 16) | 2
	// The low 16 bits of the board add/remove and refresh
	// components are the button ids
	// (House.Construction.js:87-88).
	t.BoardAddRemoveComponent &= 0xffff
	t.BoardRefreshComponent &= 0xffff

	// Tools and currency (House.Construction.js:45-53).
	r.obj("hammer", "Hammer", &t.HammerID, t.itemsByName)
	r.obj("saw", "Saw", &t.SawID, t.itemsByName)
	r.obj("tinderbox", "Tinderbox", &t.TinderboxID, t.itemsByName)
	r.obj("coins", "Coins", &t.CoinsID, t.itemsByName)
	for _, pair := range hammerGamevals {
		var id int
		r.obj(pair[0], pair[1], &id, t.itemsByName)
		t.Hammers = append(t.Hammers, id)
	}
	for _, pair := range sawGamevals {
		var id int
		r.obj(pair[0], pair[1], &id, t.itemsByName)
		t.Saws = append(t.Saws, id)
	}
	for _, name := range nailGamevals {
		var id int
		display := strings.Title(strings.ReplaceAll(name, "_", " "))
		r.obj(name, display, &id, t.itemsByName)
		t.NailIDs = append(t.NailIDs, id)
	}
	if len(r.missing) > 0 {
		return fmt.Errorf("construction: cache is missing %v", r.missing)
	}

	// Servant NPC ids and food (Servants.Construction.js:20-25):
	// the NPC gameval name is the servant key; the chief
	// servant resolves by gameval name too.
	for i := range t.Servants {
		def := &t.Servants[i]
		r.npc(def.Key, &def.NPCID)
		if len(r.missing) > 0 {
			return fmt.Errorf("construction: cache is missing %v", r.missing)
		}
		r.obj(strings.ToLower(strings.ReplaceAll(def.FoodName, " ", "_")), def.FoodName, &def.FoodID, t.itemsByName)
		if len(r.missing) > 0 {
			return fmt.Errorf("construction: cache is missing %v", r.missing)
		}
	}
	r.npcDisplay("chief_servant", "Chief servant", &t.ChiefServantNPCID, t.npcsByName)
	if len(r.missing) > 0 {
		return fmt.Errorf("construction: cache is missing %v", r.missing)
	}

	// Style blueprint item ids (Estate.Construction.js: the
	// blueprint maps through ItemIdentifiers). The Wilderness
	// theme's "ANNIHILATION_BLUEPRINTS" has no gameval name in
	// the rev-242 cache, so it resolves by its "Annihilation
	// blueprints" display name.
	for i := range t.Styles {
		if t.Styles[i].Blueprint == "" {
			continue
		}
		name := strings.ToLower(t.Styles[i].Blueprint)
		display := strings.Title(strings.ReplaceAll(name, "_", " "))
		r.obj(name, display, &t.Styles[i].BlueprintItemID, t.itemsByName)
		if len(r.missing) > 0 {
			return fmt.Errorf("construction: cache is missing %v", r.missing)
		}
	}

	// House portal ids (House.Construction.js:65).
	for _, loc := range t.Locations {
		t.HousePortalIDs = append(t.HousePortalIDs, loc.Portal)
	}
	t.HousePortalIDs = append(t.HousePortalIDs, t.DiaryPortalID)
	for _, loc := range t.Locations {
		if loc.ID == YanilleHouseLocationID {
			t.YanillePortalID = loc.Portal
		}
	}
	return nil
}

// cacheMaterials is a furniture row's materials as (item,
// amount) pairs, the generic nails object as any nails
// (Data.Construction.js:19-27).
func cacheMaterials(row *cache.DbRowType, materialsColumn int) []Material {
	pairs := row.Column(materialsColumn)
	materials := []Material{}
	for i := 0; i+1 < len(pairs); i += 2 {
		itemID := numInt(pairs[i])
		amount := numInt(pairs[i+1])
		if itemID == anyNailsObj {
			materials = append(materials, Material{Amount: amount, Source: "NAILS"})
		} else {
			materials = append(materials, Material{ItemID: itemID, Amount: amount})
		}
	}
	return materials
}

// cacheLevels validates cache client-stat/level pairs without
// coercion; unsupported rows refuse at build time
// (Data.Construction.js:28-44). Exactly one Construction pair
// (client id 22) must be present, else level 1 and
// invalidLevels.
func cacheLevels(row *cache.DbRowType, levelColumn int) (level int, secondary []LevelPair, invalid bool) {
	values := row.Column(levelColumn)
	if len(values) == 0 || len(values)%2 != 0 {
		return 1, nil, true
	}
	pairs := make([]LevelPair, 0, len(values)/2)
	for i := 0; i < len(values); i += 2 {
		statID, ok1 := toInt(values[i])
		lvl, ok2 := toInt(values[i+1])
		if !ok1 || !ok2 || lvl < 1 {
			return 1, nil, true
		}
		pairs = append(pairs, LevelPair{StatID: statID, Level: lvl})
	}
	constructionID := game.SkillClientID(game.SkillConstruction)
	found := 0
	for _, pair := range pairs {
		if pair.StatID == constructionID {
			level = pair.Level
			found++
		} else {
			secondary = append(secondary, pair)
		}
	}
	if found != 1 {
		return 1, nil, true
	}
	return level, secondary, false
}

// toInt converts a cache DB column value to int, reporting
// whether it was an integer (cacheLevels refuses non-integers
// without coercion).
func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

// hotspotIn returns the hotspot for objectId in a room of type
// roomKey, or nil (Data.Construction.js hotspotIn).
func (t *Tables) hotspotIn(roomKey string, objectID int) *Hotspot {
	if t == nil {
		return nil
	}
	return t.HotspotsByRoom[roomKey][objectID]
}

// HotspotIn returns the hotspot for objectId in a room of type
// roomKey, or nil (Data.Construction.js hotspotIn).
func (t *Tables) HotspotIn(roomKey string, objectID int) *Hotspot {
	return t.hotspotIn(roomKey, objectID)
}

// HouseLocation returns the location for a save, defaulting to
// the first location (Estate.Construction.js houseLocation).
func (t *Tables) HouseLocation(save map[string]any) *HouseLocation {
	if t == nil || len(t.Locations) == 0 {
		return nil
	}
	if save != nil {
		if id := numInt(save["location"]); id != 0 {
			for i := range t.Locations {
				if t.Locations[i].ID == id {
					return &t.Locations[i]
				}
			}
		}
	}
	return &t.Locations[0]
}

// HouseExit returns the house-exit tile for a save: the
// location's (x, y, 0) (Estate.Construction.js houseExit).
func (t *Tables) HouseExit(save map[string]any) (x, y int) {
	loc := t.HouseLocation(save)
	if loc == nil {
		return 0, 0
	}
	return loc.X, loc.Y
}

// HouseStyleIndex returns the style index for a save,
// defaulting to 0 (Estate.Construction.js houseStyleIndex).
func (t *Tables) HouseStyleIndex(save map[string]any) int {
	if t == nil || len(t.Styles) == 0 {
		return 0
	}
	if save != nil {
		if style, ok := save["style"]; ok {
			if idx := numInt(style); idx >= 0 && idx < len(t.Styles) {
				return idx
			}
		}
	}
	return 0
}
