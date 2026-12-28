package farming

import (
	"encoding/json"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Geomancy is the Go port of Geomancy.Farming.js (241 lines):
// the farming view (interface 179) that shows every patch's
// state as a panel, opened by casting the Geomancy spell.

// geomancyPanelScript is the farming_view_setpanel client
// script (Geomancy PANEL_SCRIPT): (patch index, crop obj,
// packed progress, flags, noun).
const geomancyPanelScript = 1119

// geomancyPanelEnum is the panel enum (Geomancy PANEL_ENUM).
const geomancyPanelEnum = 1235

// geomancySpecialObjects maps crop keys to the cache object
// shown on their panel (Geomancy SPECIAL_OBJECTS).
var geomancySpecialObjects = map[string]string{
	"BELLADONNA":  "nightshade",
	"SPIRIT_TREE": "vodka",
	"HESPORI":     "hespori",
	"REDWOOD":     "redwood_logs",
	"ATTAS":       "anima_attas",
	"IASOR":       "anima_iasor",
	"KRONOS":      "anima_kronos",
}

// geomancyState is one player's farming_view state
// (Geomancy OPEN): the last rendered panel rows, for the
// change-only re-render.
type geomancyState struct {
	seen map[int]string
}

// cropObject is the cache object id shown for a crop on its
// panel (Geomancy cropObject): the special object, else the
// produce's clean item id for grimy herbs, else the produce.
func (s *shared) cropObject(crop *Crop) int {
	if crop == nil {
		return -1
	}
	if name, ok := geomancySpecialObjects[crop.Key]; ok {
		return s.tables.ObjID(name)
	}
	produceName := s.itemName(crop.Produce)
	if strings.HasPrefix(produceName, "Grimy ") {
		return s.tables.ItemID(strings.TrimPrefix(produceName, "Grimy "))
	}
	return crop.Produce
}

// geomancyBinPanel is a compost bin's panel row (Geomancy
// binPanel).
func (s *shared) geomancyBinPanel(patch *Patch, state map[string]any, now int64) panelRow {
	emptyBucketNoted := -1
	if obj := s.tables.defs.GetItem(s.tables.ItemID("Bucket")); obj != nil {
		emptyBucketNoted = obj.Note
	}
	bin := binFor(state)
	if bin == nil || stInt(bin, "count") == 0 {
		return panelRow{
			item:     emptyBucketNoted,
			picture:  s.tables.ObjID("eadgar_fade_to_black_inv"),
			progress: 0,
			flags:    0,
			noun:     "bin",
		}
	}
	minutes := 60
	if stInt(bin, "tier") == 2 {
		minutes = 90
	}
	stage := 0
	if stBool(bin, "open") {
		stage = 3
	} else if stInt64(bin, "closedAt") != 0 {
		stage = 2
		if now-stInt64(bin, "closedAt") >= int64(minutes)*minuteMillis {
			stage = 3
		}
	}
	tier := stInt(bin, "tier")
	if tier < 1 || tier > 4 {
		tier = 1
	}
	item := s.tables.ItemID(compostNames[tier])
	// Noted compost keys describe unrotted inputs in the
	// cache's enum1238.
	if !stBool(bin, "open") && stInt64(bin, "closedAt") == 0 {
		if obj := s.tables.defs.GetItem(item); obj != nil && obj.Note >= 0 {
			item = obj.Note
		}
	}
	return panelRow{
		item:     item,
		picture:  s.tables.ItemID(compostNames[tier]),
		progress: ((stInt(bin, "count")*64 + stage) << 14) | 3,
		flags:    0,
		noun:     "bin",
	}
}

// panelRow is one Geomancy panel row.
type panelRow struct {
	item     int
	picture  int
	progress int
	flags    int
	noun     string
}

// geomancySnapshot is one patch's panel row (Geomancy
// snapshot).
func (s *shared) geomancySnapshot(farm map[string]any, patch *Patch, now int64) panelRow {
	state := stateFor(farm, patch)
	if strings.Contains(patch.Type, "COMPOST") {
		return s.geomancyBinPanel(patch, state, now)
	}
	flags := 0
	switch stString(state, "status") {
	case "dead":
		flags = 2
	case "diseased":
		flags = 1
	}
	if stBool(state, "protected") {
		flags |= 4
	}
	// Troll/Weiss use the gardener icon even when empty;
	// Harmony uses undead.
	if patch.Type == "HERB" && (patch.X == 2826 || patch.X == 2848) {
		flags |= 4
	}
	if patch.Type == "HERB" && patch.X == 3789 && patch.Y == 2837 {
		flags |= 512
	}
	if stBool(farm, "hosidiusProtected") && patch.X >= 1720 && patch.X <= 1760 && patch.Y >= 3540 && patch.Y <= 3565 {
		flags |= 256
	}
	if stInt(state, "compost") > 0 {
		flags |= 1 << (stInt(state, "compost") + 4)
	}
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil {
		item := s.tables.ItemID("Bucket")
		if stBool(state, "scarecrow") {
			item = s.tables.ItemID("Scarecrow")
		} else if stInt(state, "weeds") > 0 {
			item = s.tables.ItemID("Weeds")
		}
		picture := item
		if item == s.tables.ItemID("Bucket") {
			picture = s.tables.ObjID("blankobject")
		}
		return panelRow{item: item, picture: picture, progress: 0, flags: flags, noun: "patch"}
	}
	if crop.Type == "ALLOTMENT" && flags&(4|256) == 0 && diseaseFree(s.tables, farm, patch, state, now) {
		flags |= 8
	}
	if waterableTypes[crop.Type] && stString(state, "status") == "growing" {
		flags |= 16
	}
	var yieldCount int
	switch stString(state, "status") {
	case "dead", "diseased":
		yieldCount = 0
	case "grown":
		yieldCount = maxInt(0, stInt(state, "lives"))
	default:
		if crop.Lives > 0 {
			yieldCount = startingLives(crop, stInt(state, "compost"))
		}
	}
	stage := minInt(crop.Stages, maxInt(0, stInt(state, "stage")))
	progress := 0
	if stBool(state, "watered") {
		progress |= 1 << 28
	}
	progress |= (stage + minInt(255, yieldCount)*64) << 14
	progress |= crop.Stages
	picture := s.cropObject(crop)
	if crop.Key == "SPIRIT_TREE" {
		picture = s.tables.ObjID("spirit_tree_dummy")
	}
	noun := "patch"
	if strings.Contains(crop.Type, "TREE") || crop.Type == "CELASTRUS" || crop.Type == "REDWOOD" || crop.Type == "CALQUAT" {
		noun = "tree"
	}
	return panelRow{item: s.cropObject(crop), picture: picture, progress: progress, flags: flags, noun: noun}
}

// geomancyRender renders every panel for a player (Geomancy
// render): only panels whose row changed are re-sent.
func (s *shared) geomancyRender(p *game.Player, seen map[int]string) {
	if p == nil || !s.tablesOK() {
		return
	}
	farm := s.farmFor(p)
	now := s.now()
	s.advanceFarmPlayer(p)
	for _, panel := range s.tables.Panels {
		if panel.Patch == nil {
			continue
		}
		row := s.geomancySnapshot(farm, panel.Patch, now)
		keyBytes, _ := json.Marshal(row)
		key := string(keyBytes)
		if seen[panel.Index] == key {
			continue
		}
		if sender, ok := p.Session.(interfaceSender); ok {
			sender.SendClientScript(geomancyPanelScript,
				game.ClientScriptInt(panel.Index),
				game.ClientScriptInt(row.item),
				game.ClientScriptInt(row.progress),
				game.ClientScriptInt(row.flags),
				game.ClientScriptString(row.noun))
		}
		if p.Session != nil {
			p.Session.SendPacket(protocol.EncodeWidgetSetModel(panel.Picture, row.picture))
		}
		seen[panel.Index] = key
	}
}

// openGeomancy opens the farming view for a player
// (Geomancy open).
func (s *shared) openGeomancy(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	seen := map[int]string{}
	if sender, ok := p.Session.(interfaceSender); ok {
		sender.SendInterface(ifaceFarmingView)
		tabs := s.tables.ComponentID("farming_view:tabs")
		if tabs >= 0 {
			sender.SendInterfaceFlagsRange(tabs, 0, 5, 1<<1)
		}
	}
	tab := stInt(s.farmFor(p), "geomancyTab")
	if tab < 0 {
		tab = 0
	}
	if tab > 5 {
		tab = 5
	}
	sendVarbit(p, s.tables.VarbitID("farming_view_tab"), tab)
	s.geomancyRender(p, seen)
	if s.geomancy == nil {
		s.geomancy = map[*game.Player]*geomancyState{}
	}
	s.geomancy[p] = &geomancyState{seen: seen}
}

// geomancyTab handles the farming view tab clicks (Geomancy
// tab).
func (s *shared) geomancyTab(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	tabs := s.tables.ComponentID("farming_view:tabs")
	if event.ButtonID != tabs {
		return
	}
	event.Handled = true
	p := event.Player
	slot := event.Slot
	if event.Action != 1 || slot < 0 || slot > 5 {
		return
	}
	if _, ok := s.geomancy[p]; !ok {
		return
	}
	if p.GetInterfaceId() != ifaceFarmingView || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	s.farmFor(p)["geomancyTab"] = slot
	sendVarbit(p, s.tables.VarbitID("farming_view_tab"), slot)
}

// geomancyTick re-renders the farming view for every player
// with it open (Geomancy tick): players who closed it, died
// or logged out are dropped.
func (s *shared) geomancyTick() {
	if s == nil {
		return
	}
	for p, state := range s.geomancy {
		if p == nil || state == nil || p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || p.GetInterfaceId() != ifaceFarmingView {
			delete(s.geomancy, p)
			continue
		}
		s.geomancyRender(p, state.seen)
	}
}

// geomancyLogout drops a player's farming view state
// (Geomancy logout).
func (s *shared) geomancyLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.geomancy, p)
}
