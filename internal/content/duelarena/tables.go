package duelarena

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables is the cache-resolved id set (Common.DuelArena.js
// cached lookups): component/varbit/interface/loc/obj ids
// by gameval name, enum 4390, and item names for the rune
// pouch check. Missing names resolve to -1 and their
// hooks/sends fail closed, as upstream with a null id.
type Tables struct {
	components map[string]int
	varbits    map[string]int
	interfaces map[string]int
	locs       map[string]int
	objs       map[string]int
	enum       map[int]int // enum 4390: value -> item id
	enumEnd    int
	defs       *cache.CacheDefinitions
}

func (t *Tables) component(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.components[name]; ok {
		return id
	}
	return -1
}

func (t *Tables) varbitID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.varbits[name]; ok {
		return id
	}
	return -1
}

func (t *Tables) interfaceID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.interfaces[name]; ok {
		return id
	}
	return -1
}

func (t *Tables) locID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.locs[name]; ok {
		return id
	}
	return -1
}

func (t *Tables) objID(name string) int {
	if t == nil {
		return -1
	}
	if id, ok := t.objs[name]; ok {
		return id
	}
	return -1
}

func (t *Tables) itemName(id int) string {
	if t == nil || t.defs == nil {
		return ""
	}
	if item := t.defs.GetItem(id); item != nil {
		return item.Name
	}
	return ""
}

var componentNames = func() []string {
	names := []string{
		"toplevel_osrs_stretch:overlay_atmosphere",
		"toplevel_osrs_stretch:overlay_hud",
		"chatbox:chatmodal",
		"loading_icon_modal:main", "loading_icon_modal:text",
		"pvp_arena_scoreboard:text",
		"pvp_arena_sidepanel:close", "pvp_arena_sidepanel:right",
		"pvp_arena_sidepanel:left", "pvp_arena_sidepanel:worldhop",
		"pvp_arena_sideoptions:com_3",
		"pvp_arena_unrankedduel:buildtypes",
		"pvp_arena_unrankedduel:build_warning",
		"pvp_arena_unrankedduel:build_confirm",
		"pvp_arena_unrankedduel:title",
		"pvp_arena_unrankedduel:opponentinventory",
		"pvp_arena_unrankedduel:opponent_copy",
		"pvp_arena_unrankedduel:opponent_confirm",
		"pvp_arena_unrankedduel:popup",
		"pvp_arena_stagingarea_supplies:top",
		"pvp_arena_stagingarea_supplies:buildtypes",
		"pvp_arena_stagingarea_shareloadout:title",
		"pvp_arena_stagingarea_shareloadout:inventory",
		"pvp_arena_stagingarea_shareloadout:copy",
		"pvp_arena_stagingarea_shareloadout:popup",
	}
	for _, slot := range wornSlots {
		names = append(names,
			fmt.Sprintf("pvp_arena_unrankedduel:opponentslot%d", slot.index),
			fmt.Sprintf("pvp_arena_stagingarea_shareloadout:slot%d", slot.index))
	}
	for b := 0; b < 3; b++ {
		names = append(names,
			fmt.Sprintf("pvp_arena_stagingarea_shareloadout:tab_equipment%d", b))
		for _, iface := range []string{
			"pvp_arena_stagingarea_supplies",
			"pvp_arena_unrankedduel",
		} {
			for _, part := range []string{
				"inventory", "items_list", "trash",
				"spellbook_menu", "seek", "items_scrollbar",
			} {
				names = append(names, fmt.Sprintf("%s:%d%s", iface, b, part))
			}
			for _, slot := range wornSlots {
				names = append(names,
					fmt.Sprintf("%s:%dslot%d", iface, b, slot.index))
			}
		}
	}
	return names
}()

var varbitNames = func() []string {
	names := []string{
		"pvp_area_client", "pvpa_battlearea_longbattle",
		"pvpa_battlearea_status",
		"pvpa_stagingarea_timeremaining",
		"pvpa_battlearea_timeremaining",
		"pvpa_transmit_build",
		"pvpa_unrankedduel_transmit_progress",
		"pvpa_transmit_caneditbuild",
		"pvpa_transmit_battletype",
		"pvpa_unrankedduel_transmit_iacceptbuild",
		"pvpa_legacyduel_transmit_iacceptoptions",
		"pvpa_unrankedduel_transmit_iacceptloadout",
		"pvpa_legacyduel_transmit_iacceptconfirm",
		"pvpa_unrankedduel_transmit_opponentspellbook",
		"pvpa_rank_points", "pvpa_points_currency",
		"pvpa_upfront_paid", "pvpa_invitation_fightworld",
		"pvpa_owed_join_refund", "pvpa_stagingarea_iamready",
		"pvpa_affinitystatus",
		"clan_guest_affinitystatus", "clan_guest_affinity_joined",
	}
	for _, build := range builds {
		names = append(names, "pvpa_loadout_"+build.letter+"_spellbook")
		for _, slot := range wornSlots {
			names = append(names,
				"pvpa_loadout_"+build.letter+"_worn_"+slot.name)
		}
		for i := 0; i < 28; i++ {
			names = append(names,
				fmt.Sprintf("pvpa_loadout_%s_inv_%02d", build.letter, i))
		}
	}
	return names
}()

var interfaceNames = []string{
	"pvp_arena_hud", "pvp_arena_unrankedduel",
	"pvp_arena_stagingarea_supplies",
	"pvp_arena_stagingarea_shareloadout",
	"popupoverlay", "pvp_arena_sidepanel",
	"pvp_arena_sideoptions", "pvp_arena_stagingarea_hud",
	"fade_overlay", "loading_icon_modal", "loading_icon",
	"pvp_arena_scoreboard",
}

var locNames = []string{
	"pvpa_battlearea_trapdoor", "pvpa_battlearea_spectatorportal",
	"pvpa_lobby_supplies_chest",
	"pvpa_stagingarea_entry", "pvpa_stagingarea_entry02",
	"pvpa_stagingarea_exit", "pvpa_stagingarea_exit02",
	"pvpa_stagingarea_supplies_chest",
	"pvpa_recruitment_board", "pvpa_recruitment_board02",
	"pvpa_scoreboard",
}

var objNames = func() []string {
	names := []string{"pvpa_rune_replacement"}
	for _, tier := range rankTiers {
		names = append(names, tier.icon)
	}
	return names
}()

// LoadFromCache resolves the id tables from the cache.
// Unresolvable names stay -1 (fail-closed); only a cache
// read error fails.
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	t := &Tables{
		components: map[string]int{},
		varbits:    map[string]int{},
		interfaces: map[string]int{},
		locs:       map[string]int{},
		objs:       map[string]int{},
		enum:       map[int]int{},
		defs:       defs,
	}
	if defs == nil {
		return t, nil
	}
	resolve := func(names []string, into map[string]int,
		lookup func(string) (int, bool, error)) error {
		for _, name := range names {
			id, ok, err := lookup(name)
			if err != nil {
				return err
			}
			if ok {
				into[name] = id
			}
		}
		return nil
	}
	if err := resolve(componentNames, t.components, defs.GetComponentId); err != nil {
		return nil, err
	}
	if err := resolve(varbitNames, t.varbits, defs.GetVarbitId); err != nil {
		return nil, err
	}
	if err := resolve(interfaceNames, t.interfaces, defs.GetInterfaceId); err != nil {
		return nil, err
	}
	if err := resolve(locNames, t.locs, defs.GetLocId); err != nil {
		return nil, err
	}
	if err := resolve(objNames, t.objs, defs.GetObjId); err != nil {
		return nil, err
	}
	values, err := defs.GetEnumValues(itemEnumID)
	if err != nil {
		return nil, err
	}
	for value, raw := range values {
		if id, ok := attrInt(raw); ok {
			t.enum[value] = id
			if value > t.enumEnd {
				t.enumEnd = value
			}
		}
	}
	return t, nil
}

// SetTables installs the cache tables on the registered
// plugins (cmd/server, before hub Load).
func SetTables(t *Tables) { shared.tables = t }

// SetMembersWorld installs the members-world flag ranked
// play reads (WorldDefinition.isMembersWorld).
func SetMembersWorld(members bool) { shared.membersWorld = members }

// SetDuelZone installs the duel zone boundaries
// (WORLD_ZONE_BOUNDARIES.duel).
func SetDuelZone(boundaries []game.Boundary) {
	shared.duelZone = boundaries
}

// SetRegionManager installs the collision manager the
// arena spawn pick reads (RegionManager.canMove); nil
// reads the arena as open ground.
func SetRegionManager(rm *game.RegionManager) { shared.regions = rm }
