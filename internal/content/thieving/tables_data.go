// Hand-transcribed Thieving tables: stalls, SoulChest loot,
// Dorgesh loot, empty-stall counterparts and regional theft keys.
//
// Values transcribed from the upstream unit files with line
// citations (Phase 33 precedent). Item keys are ItemIdentifiers
// keys; the cache obj name is the lowercase form, resolved at
// load in tables.go — never hardcoded ids.
package thieving

// stallRows is every stall, in Stalls.Thieving.js order:
// mainland (STALLS, :27-118), Ape Atoll (:120-132), Port Roberts
// (:145-175, loc-keyed), Mor Ul Rek (:182-196, loc-keyed).
// XP is stored as tenths.
var stallRows = []stallRow{
	// Bakery stall (Stalls.Thieving.js:29-41).
	{Name: "Bakery stall", Aliases: []string{"Baker's stall", "Baker's Stall"}, Theft: "cake", Level: 5, XPTenths: 160, RespawnTicks: 4, Minutes: 15, Owners: []string{"Baker", "Randivor"}, SafeUnderOwner: true, PetBase: 124066, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "CAKE", Amount: 1, Weight: 13},
			{Key: "BREAD", Amount: 1, Weight: 5, Line: "You steal some bread."},
			{Key: "CHOCOLATE_SLICE", Amount: 1, Weight: 2},
		}},
	// Silk stall (:42).
	{Name: "Silk stall", Theft: "silk", Level: 20, XPTenths: 240, RespawnTicks: 8, Owners: []string{"Silk merchant", "Silk Merchant", "Anwen"}, AttemptMessage: "You attempt to steal some silk from the silk stall.", PetBase: 68926, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "SILK", Amount: 1, Weight: 1, Line: "You steal a piece of silk."},
		}},
	// Tea stall (:44). The Wiki's cup of tea is cup_of_tea
	// (1978); CUP_OF_TEA (712) is display_tea, which doesn't
	// note — the row uses CUP_OF_TEA_2.
	{Name: "Tea stall", Theft: "tea", Level: 5, XPTenths: 160, RespawnTicks: 4, Owners: []string{"Tea Seller"}, AttemptMessage: "You attempt to steal a cup of tea...", PetBase: 68926, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "CUP_OF_TEA_2", Obj: "cup_of_tea", Amount: 1, Weight: 1, Line: "You steal a cup of tea."},
		}},
	// Fur stall (:45).
	{Name: "Fur stall", Theft: "fur", Level: 35, XPTenths: 450, RespawnTicks: 12, Owners: []string{"Fur trader", "Fur Merchant"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "GREY_WOLF_FUR", Amount: 1, Weight: 1},
		}},
	// Gem stall (:46-59).
	{Name: "Gem stall", Aliases: []string{"Gem Stall"}, Theft: "gem", Level: 75, XPTenths: 4080, RespawnTicks: 100, Owners: []string{"Gem merchant", "Gem Merchant", "Hervi", "Glenda"}, AttemptMessage: "You attempt to steal a gem from the gem stall.", PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "UNCUT_SAPPHIRE", Amount: 1, Weight: 105, Line: "You steal an uncut sapphire."},
			{Key: "UNCUT_EMERALD", Amount: 1, Weight: 17},
			{Key: "UNCUT_RUBY", Amount: 1, Weight: 5},
			{Key: "UNCUT_DIAMOND", Amount: 1, Weight: 1},
		}},
	// Seed Stall (:60-79).
	{Name: "Seed Stall", Theft: "seed", Level: 27, XPTenths: 100, RespawnTicks: 4, Owners: []string{"Olivia"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "HAMMERSTONE_SEED", Obj: "hammerstone_hop_seed", Amount: 1, Weight: 120},
			{Key: "POTATO_SEED", Amount: 1, Weight: 119},
			{Key: "MARIGOLD_SEED", Amount: 1, Weight: 119},
			{Key: "BARLEY_SEED", Amount: 1, Weight: 118},
			{Key: "ONION_SEED", Amount: 1, Weight: 89},
			{Key: "ASGARNIAN_SEED", Obj: "asgarnian_hop_seed", Amount: 1, Weight: 83},
			{Key: "CABBAGE_SEED", Amount: 1, Weight: 71},
			{Key: "YANILLIAN_SEED", Obj: "yanillian_hop_seed", Amount: 1, Weight: 47},
			{Key: "ROSEMARY_SEED", Amount: 1, Weight: 36},
			{Key: "NASTURTIUM_SEED", Amount: 1, Weight: 35},
			{Key: "TOMATO_SEED", Amount: 1, Weight: 35},
			{Key: "JUTE_SEED", Amount: 1, Weight: 35},
			{Key: "SWEETCORN_SEED", Amount: 1, Weight: 30},
			{Key: "KRANDORIAN_SEED", Obj: "krandorian_hop_seed", Amount: 1, Weight: 24},
			{Key: "STRAWBERRY_SEED", Amount: 1, Weight: 18},
			{Key: "WILDBLOOD_SEED", Obj: "wildblood_hop_seed", Amount: 1, Weight: 12},
			{Key: "WATERMELON_SEED", Amount: 1, Weight: 9},
		}},
	// Silver stall (:81-82).
	{Name: "Silver stall", Theft: "silver", Level: 50, XPTenths: 2050, RespawnTicks: 32, Owners: []string{"Silver merchant", "Osian", "Gulldamar"}, AttemptMessage: "You attempt to steal some silver from the silver stall.", PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "SILVER_ORE", Amount: 1, Weight: 16, Line: "You steal a piece of silver."},
			{Key: "SILVER_BAR", Amount: 1, Weight: 3},
			{Key: "TIARA", Amount: 1, Weight: 1},
		}},
	// Spice stall (:83).
	{Name: "Spice stall", Theft: "spice", Level: 65, XPTenths: 920, RespawnTicks: 10, Minutes: 6, Owners: []string{"Spice seller", "Spice Merchant", "Caerwyn"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "SPICE", Obj: "spicespot", Amount: 1, Weight: 1},
		}},
	// Market stall (wine) (:84-85).
	{Name: "Market stall", Theft: "wine", Level: 22, XPTenths: 270, RespawnTicks: 8, Owners: []string{"Fortunato"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "BOTTLE_OF_WINE", Obj: "rag_bottle_wine", Amount: 1, Weight: 11},
			{Key: "GRAPES", Amount: 1, Weight: 17},
			{Key: "JUG", Obj: "jug_empty", Amount: 1, Weight: 39},
			{Key: "JUG_OF_WATER", Obj: "jug_water", Amount: 1, Weight: 20},
			{Key: "JUG_OF_WINE", Obj: "jug_wine", Amount: 1, Weight: 13},
		}},
	// Fruit Stall, Hosidius (:88-90).
	{Name: "Fruit Stall", Theft: "hosidius", Level: 25, XPTenths: 285, RespawnTicks: 4, Owners: []string{}, PetBase: 124066, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "COOKING_APPLE", Amount: 1, Weight: 40},
			{Key: "BANANA", Amount: 1, Weight: 20},
			{Key: "STRAWBERRY", Amount: 1, Weight: 7},
			{Key: "JANGERBERRIES", Amount: 1, Weight: 5},
			{Key: "LEMON", Amount: 1, Weight: 5},
			{Key: "REDBERRIES", Amount: 1, Weight: 5},
			{Key: "PINEAPPLE", Amount: 1, Weight: 5},
			{Key: "LIME", Amount: 1, Weight: 5},
			{Key: "STRANGE_FRUIT", Obj: "macro_triffidfruit", Amount: 1, Weight: 5},
			{Key: "GOLOVANOVA_FRUIT_TOP", Obj: "golovanova_top", Amount: 1, Weight: 2},
			{Key: "PAPAYA_FRUIT", Obj: "papaya", Amount: 1, Weight: 1},
		}},
	// Fish stall (:93-94). The Warrens' stall has a thief
	// instead of a guard watching it.
	{Name: "Fish stall", Theft: "fish", Level: 42, XPTenths: 420, RespawnTicks: 12, Minutes: 15, Owners: []string{"Fish monger", "Fishmonger"}, Guards: []string{"thief"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "RAW_SALMON", Amount: 1, Weight: 14},
			{Key: "RAW_TUNA", Amount: 1, Weight: 5},
			{Key: "RAW_LOBSTER", Amount: 1, Weight: 1},
		}},
	// Veg stall (:95-96).
	{Name: "Veg stall", Theft: "veg", Level: 2, XPTenths: 100, RespawnTicks: 2, Owners: []string{"Greengrocer"}, PetBase: 206777, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "POTATO", Amount: 1, Weight: 3},
			{Key: "CABBAGE", Amount: 1, Weight: 2},
			{Key: "ONION", Amount: 1, Weight: 2},
			{Key: "TOMATO", Amount: 1, Weight: 2},
			{Key: "GARLIC", Amount: 1, Weight: 1},
		}},
	// Crossbow stall, Keldagrim (:100-101).
	{Name: "Crossbow stall", Theft: "xbows", Level: 49, XPTenths: 520, RespawnTicks: 8, Owners: []string{"Hirko"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "BRONZE_BOLTS", Obj: "bolt", Amount: 3, Weight: 46},
			{Key: "BRONZE_LIMBS", Obj: "xbows_crossbow_limbs_bronze", Amount: 3, Weight: 18},
			{Key: "WOODEN_STOCK", Obj: "xbows_crossbow_stock_wood", Amount: 3, Weight: 12},
			{Key: "MITHRIL_BOLTS", Obj: "xbows_crossbow_bolts_mithril", Amount: 3, Weight: 3},
			{Key: "MITHRIL_LIMBS", Obj: "xbows_crossbow_limbs_mithril", Amount: 3, Weight: 1},
		}},
	// Crafting stall, Keldagrim (:102).
	{Name: "Crafting stall", Theft: "keldacraft", Level: 5, XPTenths: 200, RespawnTicks: 8, Owners: []string{"Nolar"}, PetBase: 47718, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "AMULET_MOULD", Amount: 1, Weight: 12},
			{Key: "BRACELET_MOULD", Obj: "jewl_bracelet_mould", Amount: 1, Weight: 12},
			{Key: "NECKLACE_MOULD", Amount: 1, Weight: 11},
			{Key: "RING_MOULD", Amount: 1, Weight: 11},
			{Key: "CHISEL", Amount: 1, Weight: 6},
			{Key: "GOLD_BAR", Amount: 1, Weight: 2},
		}},
	// Ape Atoll (:120-132): human-only, never mark, success
	// chart miss (no stun).
	{Name: "Food Stall", Theft: "", Level: 5, XPTenths: 160, RespawnTicks: 6, Owners: []string{}, Success: [2]int{200, 480}, HumanOnly: true, MarksMerchant: false, Depletes: true, StealDelayMs: 1000, PetBase: 47718,
		Rewards: []stallRewardRow{
			{Key: "BANANA", Amount: 1, Weight: 1},
		}},
	{Name: "Crafting Stall", Theft: "", Level: 5, XPTenths: 200, RespawnTicks: 8, Owners: []string{}, Success: [2]int{128, 512}, HumanOnly: true, MarksMerchant: false, Depletes: true, StealDelayMs: 1000, PetBase: 47718,
		Rewards: []stallRewardRow{
			{Key: "AMULET_MOULD", Amount: 1, Weight: 12},
			{Key: "BRACELET_MOULD", Obj: "jewl_bracelet_mould", Amount: 1, Weight: 12},
			{Key: "NECKLACE_MOULD", Amount: 1, Weight: 11},
			{Key: "RING_MOULD", Amount: 1, Weight: 11},
			{Key: "CHISEL", Amount: 1, Weight: 6},
			{Key: "GOLD_BAR", Amount: 1, Weight: 2},
		}},
	{Name: "General Stall", Theft: "", Level: 5, XPTenths: 250, RespawnTicks: 8, Owners: []string{}, Success: [2]int{128, 512}, HumanOnly: true, MarksMerchant: false, Depletes: true, StealDelayMs: 1000, PetBase: 47718,
		Rewards: []stallRewardRow{
			{Key: "HAMMER", Amount: 1, Weight: 1},
			{Key: "POT", Obj: "pot_empty", Amount: 1, Weight: 1},
			{Key: "TINDERBOX", Amount: 1, Weight: 1},
		}},
	{Name: "Magic Stall", Theft: "", Level: 65, XPTenths: 900, RespawnTicks: 12, Owners: []string{}, Success: [2]int{20, 180}, HumanOnly: true, MarksMerchant: false, Depletes: true, StealDelayMs: 1000, PetBase: 36490,
		Rewards: []stallRewardRow{
			{Key: "AIR_RUNE", Obj: "airrune", Amount: 1, Weight: 6},
			{Key: "EARTH_RUNE", Obj: "earthrune", Amount: 1, Weight: 6},
			{Key: "FIRE_RUNE", Obj: "firerune", Amount: 1, Weight: 6},
			{Key: "LAW_RUNE", Obj: "lawrune", Amount: 1, Weight: 1},
			{Key: "NATURE_RUNE", Obj: "naturerune", Amount: 1, Weight: 1},
		}},
	{Name: "Scimitar Stall", Theft: "", Level: 65, XPTenths: 2100, RespawnTicks: 32, Owners: []string{}, Success: [2]int{20, 180}, HumanOnly: true, MarksMerchant: false, Depletes: true, StealDelayMs: 1000, PetBase: 36490,
		Rewards: []stallRewardRow{
			{Key: "IRON_SCIMITAR", Amount: 1, Weight: 23},
			{Key: "STEEL_SCIMITAR", Amount: 1, Weight: 13},
			{Key: "MITHRIL_SCIMITAR", Amount: 1, Weight: 3},
			{Key: "ADAMANT_SCIMITAR", Amount: 1, Weight: 1},
		}},
	// Port Roberts (:145-175): loc-keyed, never deplete, never
	// mark, 3000 ms delay.
	{LocName: "port_roberts_market_stall_veg", Theft: "", Level: 2, XPTenths: 50, PetBase: 206777, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "POTATO", Amount: 1, Weight: 3},
			{Key: "CABBAGE", Amount: 1, Weight: 2},
			{Key: "ONION", Amount: 1, Weight: 2},
			{Key: "TOMATO", Amount: 1, Weight: 2},
			{Key: "GARLIC", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_silk", Theft: "", Level: 20, XPTenths: 240, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "SILK", Amount: 1, Weight: 1, Line: "You steal a piece of silk."},
		}},
	{LocName: "port_roberts_market_stall_fur", Theft: "", Level: 35, XPTenths: 385, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "BEAR_FUR", Obj: "fur", Amount: 1, Weight: 7},
			{Key: "GREY_WOLF_FUR", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_fish", Theft: "", Level: 42, XPTenths: 495, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "RAW_SALMON", Amount: 1, Weight: 170},
			{Key: "RAW_TUNA", Amount: 1, Weight: 62},
			{Key: "RAW_LOBSTER", Amount: 1, Weight: 12},
			{Key: "RAW_SWORDTIP_SQUID", Amount: 1, Weight: 7},
			{Key: "RAW_GIANT_KRILL", Amount: 1, Weight: 4},
			{Key: "RAW_HADDOCK", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_silver", Theft: "", Level: 50, XPTenths: 800, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "SILVER_ORE", Amount: 1, Weight: 6},
			{Key: "SILVER_BAR", Amount: 1, Weight: 3},
			{Key: "TIARA", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_spice", Theft: "", Level: 65, XPTenths: 1100, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "SPICE", Obj: "spicespot", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_gems", Theft: "", Level: 75, XPTenths: 1295, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "UNCUT_SAPPHIRE", Amount: 1, Weight: 210},
			{Key: "SAPPHIRE", Amount: 1, Weight: 105},
			{Key: "UNCUT_EMERALD", Amount: 1, Weight: 34},
			{Key: "EMERALD", Amount: 1, Weight: 17},
			{Key: "UNCUT_RUBY", Amount: 1, Weight: 10},
			{Key: "RUBY", Amount: 1, Weight: 5},
			{Key: "UNCUT_DIAMOND", Amount: 1, Weight: 2},
			{Key: "DIAMOND", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_ore", Theft: "", Level: 82, XPTenths: 1910, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "IRON_ORE", Amount: 1, Weight: 25},
			{Key: "COAL", Amount: 1, Weight: 15},
			{Key: "SILVER_ORE", Amount: 1, Weight: 10},
			{Key: "GOLD_ORE", Amount: 1, Weight: 10},
			{Key: "MITHRIL_ORE", Amount: 1, Weight: 10},
			{Key: "ADAMANTITE_ORE", Amount: 1, Weight: 4},
			{Key: "RUNITE_ORE", Amount: 1, Weight: 1},
		}},
	{LocName: "port_roberts_market_stall_cball", Theft: "", Level: 87, XPTenths: 2230, PetBase: 36490, MarksMerchant: false, Depletes: false, StealDelayMs: 3000,
		Rewards: []stallRewardRow{
			{Key: "BRONZE_CANNONBALL", Amount: 1, Weight: 79},
			{Key: "IRON_CANNONBALL", Amount: 1, Weight: 64},
			{Key: "STEEL_CANNONBALL", Obj: "mcannonball", Amount: 1, Weight: 56},
			{Key: "MITHRIL_CANNONBALL", Amount: 1, Weight: 24},
			{Key: "ADAMANT_CANNONBALL", Amount: 1, Weight: 24},
			{Key: "RUNE_CANNONBALL", Amount: 1, Weight: 8},
			{Key: "DRAGON_CANNONBALL", Amount: 1, Weight: 1},
		}},
	// Mor Ul Rek (:182-196): loc-keyed; the gem counter first
	// rolls 1/50,000 for an onyx, then its gem table.
	{LocName: "tzhaar_shopcounter_gem", Theft: "tzhaar_gemore", Level: 75, XPTenths: 4080, RespawnTicks: 175, Minutes: 30, Owners: []string{"TzHaar-Hur-Rin"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		RareChance: 50000,
		Rare: []stallRewardRow{
			{Key: "UNCUT_ONYX", Amount: 1, Weight: 2, Line: "You steal an uncut onyx! Wow!"},
			{Key: "ONYX", Amount: 1, Weight: 1, Line: "You steal an onyx! Wow!"},
		},
		Rewards: []stallRewardRow{
			{Key: "UNCUT_SAPPHIRE", Amount: 1, Weight: 1000},
			{Key: "SAPPHIRE", Amount: 1, Weight: 500},
			{Key: "UNCUT_EMERALD", Amount: 1, Weight: 600},
			{Key: "EMERALD", Amount: 1, Weight: 300},
			{Key: "UNCUT_RUBY", Amount: 1, Weight: 300},
			{Key: "RUBY", Amount: 1, Weight: 150},
			{Key: "UNCUT_DIAMOND", Amount: 1, Weight: 98},
			{Key: "DIAMOND", Amount: 1, Weight: 49},
			{Key: "UNCUT_DRAGONSTONE", Amount: 1, Weight: 2},
			{Key: "DRAGONSTONE", Amount: 1, Weight: 1},
		}},
	{LocName: "tzhaar_shopcounter_ore", Theft: "tzhaar_gemore", Level: 82, XPTenths: 3500, RespawnTicks: 50, Minutes: 30, Owners: []string{"TzHaar-Hur-Rin"}, PetBase: 36490, MarksMerchant: true, Depletes: true, StealDelayMs: 1000,
		Rewards: []stallRewardRow{
			{Key: "IRON_ORE", Amount: 1, Weight: 25},
			{Key: "COAL", Amount: 1, Weight: 15},
			{Key: "SILVER_ORE", Amount: 1, Weight: 10},
			{Key: "GOLD_ORE", Amount: 1, Weight: 10},
			{Key: "MITHRIL_ORE", Amount: 1, Weight: 10},
			{Key: "ADAMANTITE_ORE", Amount: 1, Weight: 8},
			{Key: "RUNITE_ORE", Amount: 1, Weight: 2},
		}},
}

// emptyStallPairs maps stall object gameval names to their empty
// counterparts (emptyStallId, Stalls.Thieving.js:228-246). The
// cache's empty counterpart preserves each market's stall model
// and footprint.
type emptyStallPair struct {
	from []string
	to   string
}

var emptyStallPairs = []emptyStallPair{
	// The from/to names are cache loc gamevals (ObjectIdentifiers
	// keys resolved through the rev-242 cache, probe-verified
	// in Phase 56 §4.2): FISH_STALL is viking_fish_market,
	// MARKET_STALL_12 is dwarf_market_empty_stall, and so on.
	{from: []string{"viking_fish_market", "viking_fur_market", "misc_fish_market", "misc_veg_market", "etc_fish_market", "etc_veg_market", "fish_stall_warrens"}, to: "viking_market"},
	{from: []string{"xbows_dwarf_market", "dwarf_market_crafting"}, to: "dwarf_market_empty_stall"},
	{from: []string{"mm_stall_crafting", "mm_stall_food", "mm_stall_general", "mm_stall_magic", "mm_stall_scimitar"}, to: "mm_desk"},
	{from: []string{"tzhaar_shopcounter_ore", "tzhaar_shopcounter_gem"}, to: "tzhaar_shopcounter_empty"},
	{from: []string{"rag_market_stall"}, to: "rag_market_stall_empty"},
	{from: []string{"hos_stall_bread"}, to: "hos_stall_empty"},
	{from: []string{"dwarf_market_gems", "dwarf_market_bakery", "dwarf_market_silver"}, to: "dwarf_market_empty_stall"},
	{from: []string{"hos_fruit_stall_02"}, to: "hos_fruit_stall"},
	{from: []string{"prif_marketstall_silk", "prif_marketstall_silver", "prif_marketstall_gem", "prif_marketstall_spice"}, to: "prif_marketstall_empty"},
	{from: []string{"fortis_market_stall_silk", "fortis_market_stall_fur", "fortis_market_stall_gems", "fortis_market_stall_spice", "fortis_market_stall_bakers"}, to: "fortis_market_stall"},
}

// regionalTheftKeys maps a stall loc name to its regional theft
// varbit key (REGIONAL_THEFT_KEYS, Stalls.Thieving.js:302-308).
// Unlisted locs use the stall's own theft key.
type regionalTheftKey struct {
	loc string
	key string
}

var regionalTheftKeys = []regionalTheftKey{
	{loc: "dwarf_market_bakery", key: "keldabread"},
	{loc: "dwarf_market_gems", key: "keldagem"},
	{loc: "dwarf_market_silver", key: "keldasilver"},
	{loc: "viking_fur_market", key: "vikingfur"},
	{loc: "vikingexile_fur_market", key: "vikingfur"},
	{loc: "prif_marketstall_silk", key: "silk_prif"},
	{loc: "prif_marketstall_silver", key: "silver_prif"},
	{loc: "prif_marketstall_gem", key: "gem_prif"},
	{loc: "prif_marketstall_spice", key: "spice_prif"},
	{loc: "viking_fish_market", key: "vikingfish"},
	{loc: "misc_fish_market", key: "miscfish"},
	{loc: "etc_fish_market", key: "etcfish"},
	{loc: "fish_stall_warrens", key: "warrensfish"},
	{loc: "misc_veg_market", key: "miscveg"},
	{loc: "etc_veg_market", key: "etcveg"},
}

// soulLootRows is the Isle of Souls chest loot table, out of 200
// (SoulChest.Thieving.js LOOT: [ItemIdentifiers key, min, max,
// weight]).
var soulLootRows = []soulLootRow{
	{Key: "COINS", Min: 90, Max: 190, Weight: 20},
	{Key: "FEATHER", Min: 30, Max: 80, Weight: 20},
	{Key: "CHOCOLATE_BAR", Min: 1, Max: 1, Weight: 6},
	{Key: "BIRD_SNARE", Obj: "hunting_ojibway_bird_snare", Min: 1, Max: 2, Weight: 6},
	{Key: "BOX_TRAP", Obj: "hunting_box_trap", Min: 1, Max: 2, Weight: 6},
	{Key: "GRIMY_GUAM_LEAF", Obj: "unidentified_guam", Min: 1, Max: 2, Weight: 20},
	{Key: "GRIMY_LANTADYME", Obj: "unidentified_lantadyme", Min: 1, Max: 1, Weight: 12},
	{Key: "GRIMY_RANARR_WEED", Obj: "unidentified_ranarr", Min: 1, Max: 1, Weight: 10},
	{Key: "UNCUT_SAPPHIRE", Min: 1, Max: 2, Weight: 8},
	{Key: "UNCUT_EMERALD", Min: 1, Max: 2, Weight: 8},
	{Key: "UNCUT_RUBY", Min: 1, Max: 2, Weight: 6},
	{Key: "UNCUT_DIAMOND", Min: 1, Max: 2, Weight: 4},
	{Key: "MITHRIL_PICKAXE", Min: 1, Max: 1, Weight: 6},
	{Key: "MITHRIL_AXE", Min: 1, Max: 1, Weight: 6},
	{Key: "ADAMANT_SCIMITAR", Min: 1, Max: 1, Weight: 4},
	{Key: "MIND_RUNE", Obj: "mindrune", Min: 1, Max: 10, Weight: 15},
	{Key: "NATURE_RUNE", Obj: "naturerune", Min: 1, Max: 2, Weight: 20},
	{Key: "DEATH_RUNE", Obj: "deathrune", Min: 1, Max: 2, Weight: 20},
	{Key: "CLUE_SCROLL_MEDIUM_", Obj: "trail_clue_medium_sextant001", Min: 1, Max: 1, Weight: 2},
	{Key: "DARK_KEY", Obj: "sw_dungeon_chest_key", Min: 1, Max: 1, Weight: 1},
}

// dorgeshLootRows is the Dorgesh-Kaan rich chest loot table,
// each row 1/15 (DorgeshKaanRichChest.Thieving.js LOOT).
var dorgeshLootRows = []dorgeshLootRow{
	{Key: "UNCUT_SAPPHIRE", Amount: 1},
	{Key: "UNCUT_EMERALD", Amount: 1},
	{Key: "UNCUT_RUBY", Amount: 1},
	{Key: "UNCUT_DIAMOND", Amount: 1},
	{Key: "UNCUT_OPAL", Amount: 1},
	{Key: "UNCUT_JADE", Amount: 1},
	{Key: "UNCUT_RED_TOPAZ", Amount: 1},
	{Key: "BULLSEYE_LANTERN", Obj: "bullseye_lantern_unlit", Amount: 1},
	{Key: "MINING_HELMET_2", Obj: "cave_goblin_mining_helmet_unlit", Amount: 1},
	{Key: "FROG_LEATHER_CHAPS", Obj: "dorgesh_frog_armour_bottoms", Amount: 1},
	{Key: "FROG_LEATHER_BODY", Obj: "dorgesh_frog_armour_top", Amount: 1},
	{Key: "IRON_BAR", Amount: 1},
	{Key: "CAVE_GOBLIN_WIRE", Obj: "dorgesh_wire", Amount: 1},
	{Key: "LIGHT_ORB", Obj: "dorgesh_light_bulb", Amount: 1},
	{Key: "EMPTY_LIGHT_ORB", Obj: "dorgesh_lightbulb_nofilament", Amount: 1},
}
