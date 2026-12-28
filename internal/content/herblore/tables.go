// Transcribed Herblore tables: the herbs, recipes and grinding rows
// of plugins/skills/data/herblore.json (234 lines, 49,732 B), values
// only, with herblore.json line citations per row (Phase 33
// precedent — never copied as an asset). Every gameval name resolves
// through the rev-242 cache at Load (LoadFromCache); Load fails
// closed listing any name that does not resolve. Temp cache probe
// (phase 55, deleted after use): 359/359 obj names, 3/3 seq names,
// and the grinder locs (ahoy_grinder 16650, ahoy_grinder_loader
// 16654) all resolve.
//
// XP is in tenths (TS xp in whole XP, x10); the grant truncates to
// whole XP with the firemaking +1e-6 epsilon (see common.go).
package herblore

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/cache"
)

// HerbRow is one herblore.json herbs row (:2-18).
type HerbRow struct {
	// Grimy is the obj gameval of the grimy herb
	// ("unidentified_guam").
	Grimy string
	// Clean is the obj gameval of the clean herb ("guam_leaf").
	Clean string
	// Level is the Herblore level needed to clean it.
	Level int
	// XPTenths is the cleaning XP in tenths (TS xp, x10).
	XPTenths int
	// GrimyID is the resolved grimy item id, 0 until Load.
	GrimyID int
	// CleanID is the resolved clean item id, 0 until Load.
	CleanID int
}

// Ingredient is one recipe ingredient or return: the obj gameval
// and the count.
type Ingredient struct {
	// Obj is the obj gameval.
	Obj string
	// Count is how many the recipe takes / returns.
	Count int
	// ID is the resolved item id, 0 until Load.
	ID int
}

// RecipeRow is one herblore.json recipes row (:19-222).
type RecipeRow struct {
	// Product is the obj gameval of the product.
	Product string
	// Level is the Herblore level needed.
	Level int
	// XPTenths is the mixing XP in tenths (TS xp, x10).
	XPTenths int
	// Ticks is the batch interval (1 unfinished, 2 most,
	// 3 forgotten brew + extended anti-venom+; 0 for the
	// manual imp-repellent rows, made at once).
	Ticks int
	// Ingredients are the recipe's inputs, in data order.
	Ingredients []Ingredient
	// Returns are extra items the recipe gives back
	// (empty vials on the combat potion), or nil.
	Returns []Ingredient
	// Message is the spam message, with {count} (last
	// ingredient count) and {doses} (product dose count)
	// placeholders.
	Message string
	// NonBoostable means the level check uses the base level,
	// not the boosted level (TS nonBoostable).
	NonBoostable bool
	// Manual means the recipe is made at once, never through
	// the CreationMenu (TS manual).
	Manual bool
	// Upgrade means the recipe upgrades a finished potion
	// (TS upgrade); the level message differs.
	Upgrade bool
	// Menu is "upgrade" for the upgrade menu, "" otherwise
	// (TS menu).
	Menu string
	// Quest is the quest requirement ("dragon_slayer_ii",
	// "zogre_flesh_eaters", "zogre_flesh_eaters:started",
	// "song_of_the_elves"), "" when none (TS quest).
	Quest string
	// QuestKey is the quest key for the stage gate
	// ("in_aid_of_the_myreque" on the Guthix balance rows),
	// "" when none (TS questKey).
	QuestKey string
	// QuestStage is the required quest stage, 0 when none
	// (TS questStage).
	QuestStage int
	// HasQuestStage reports whether QuestStage applies.
	HasQuestStage bool
	// Unlock is the herblore:unlocked requirement
	// ("barbarian_herblore", "barbarian_herblore:started"),
	// "" when none (TS unlock).
	Unlock string
	// RepeatMessage is the refusal when the last ingredient
	// is used again on the product (Sanfew step 1),
	// "" when none (TS repeatMessage).
	RepeatMessage string
	// ProductID is the resolved product id, 0 until Load.
	ProductID int
}

// GrindRow is one herblore.json grinding row (:223-233).
type GrindRow struct {
	// Item is the obj gameval ground.
	Item string
	// Product is the obj gameval produced.
	Product string
	// Amount is the [low, high] roll per item ground
	// (default [1, 1]).
	Amount [2]int
	// DiaryBonus is "diary:tier" ("wilderness:hard" on lava
	// scales), "" when none (TS diaryBonus).
	DiaryBonus string
	// QuantityPrompt is the enter-amount prompt (crystal
	// shards), "" when the grind loops instead.
	QuantityPrompt string
	// PartialMessage is the spam message when fewer than
	// held were ground, "" when none.
	PartialMessage string
	// Message is the spam message, with a {count} placeholder.
	Message string
	// AlternateTool is the obj gameval of the alternate tool
	// ("knife" for chocolate), "" when only the pestle works.
	AlternateTool string
	// ItemID is the resolved item id, 0 until Load.
	ItemID int
	// ProductID is the resolved product id, 0 until Load.
	ProductID int
	// AlternateToolID is the resolved tool id, 0 when none
	// or until Load.
	AlternateToolID int
}

// herbRows is the transcribed herbs table (herblore.json:2-18), in file order.
var herbRows = []HerbRow{
	// :3 — unidentified_guam -> guam_leaf, level 3, xp 2.5.
	{Grimy: "unidentified_guam", Clean: "guam_leaf", Level: 3, XPTenths: 25},
	// :4 — unidentified_marentill -> marentill, level 5, xp 3.8.
	{Grimy: "unidentified_marentill", Clean: "marentill", Level: 5, XPTenths: 38},
	// :5 — unidentified_tarromin -> tarromin, level 11, xp 5.
	{Grimy: "unidentified_tarromin", Clean: "tarromin", Level: 11, XPTenths: 50},
	// :6 — unidentified_harralander -> harralander, level 20, xp 6.3.
	{Grimy: "unidentified_harralander", Clean: "harralander", Level: 20, XPTenths: 63},
	// :7 — unidentified_ranarr -> ranarr_weed, level 25, xp 7.5.
	{Grimy: "unidentified_ranarr", Clean: "ranarr_weed", Level: 25, XPTenths: 75},
	// :8 — unidentified_toadflax -> toadflax, level 30, xp 8.
	{Grimy: "unidentified_toadflax", Clean: "toadflax", Level: 30, XPTenths: 80},
	// :9 — unidentified_irit -> irit_leaf, level 40, xp 8.8.
	{Grimy: "unidentified_irit", Clean: "irit_leaf", Level: 40, XPTenths: 88},
	// :10 — unidentified_avantoe -> avantoe, level 48, xp 10.
	{Grimy: "unidentified_avantoe", Clean: "avantoe", Level: 48, XPTenths: 100},
	// :11 — unidentified_kwuarm -> kwuarm, level 54, xp 11.3.
	{Grimy: "unidentified_kwuarm", Clean: "kwuarm", Level: 54, XPTenths: 113},
	// :12 — unidentified_huasca -> huasca, level 58, xp 11.8.
	{Grimy: "unidentified_huasca", Clean: "huasca", Level: 58, XPTenths: 118},
	// :13 — unidentified_snapdragon -> snapdragon, level 59, xp 11.8.
	{Grimy: "unidentified_snapdragon", Clean: "snapdragon", Level: 59, XPTenths: 118},
	// :14 — unidentified_cadantine -> cadantine, level 65, xp 12.5.
	{Grimy: "unidentified_cadantine", Clean: "cadantine", Level: 65, XPTenths: 125},
	// :15 — unidentified_lantadyme -> lantadyme, level 67, xp 13.1.
	{Grimy: "unidentified_lantadyme", Clean: "lantadyme", Level: 67, XPTenths: 131},
	// :16 — unidentified_dwarf_weed -> dwarf_weed, level 70, xp 13.8.
	{Grimy: "unidentified_dwarf_weed", Clean: "dwarf_weed", Level: 70, XPTenths: 138},
	// :17 — unidentified_torstol -> torstol, level 75, xp 15.
	{Grimy: "unidentified_torstol", Clean: "torstol", Level: 75, XPTenths: 150},
}

// recipeRows is the transcribed recipes table (herblore.json:19-222), in file order.
var recipeRows = []RecipeRow{
	// :20 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "marigold", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :21 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "nasturtium", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :22 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "rosemary", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :23 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :24 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_black", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :25 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_blue", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :26 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_mixed", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :27 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_orange", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :28 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_purple", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :29 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_red", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :30 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_white", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :31 — ii_imp_repellent, level 3, xp 5, ticks 0.
	{Product: "ii_imp_repellent", Level: 3, XPTenths: 50, Ticks: 0, Ingredients: []Ingredient{{Obj: "ii_anchovy_oil", Count: 1}, {Obj: "flowers_waterfall_quest_yellow", Count: 1}}, Message: "You mix the flowers into the anchovy oil.", NonBoostable: true, Manual: true},
	// :32 — 3dose1attack, level 3, xp 25, ticks 2.
	{Product: "3dose1attack", Level: 3, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "guamvial", Count: 1}, {Obj: "eye_of_newt", Count: 1}}, Message: "You mix the eye of newt into your potion."},
	// :33 — guamvial, level 3, xp 0, ticks 1.
	{Product: "guamvial", Level: 3, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "guam_leaf", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Guam Leaf into the vial of water."},
	// :34 — 3doseantipoison, level 5, xp 37.5, ticks 2.
	{Product: "3doseantipoison", Level: 5, XPTenths: 375, Ticks: 2, Ingredients: []Ingredient{{Obj: "marrentillvial", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn into your potion."},
	// :35 — marrentillvial, level 5, xp 0, ticks 1.
	{Product: "marrentillvial", Level: 5, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "marentill", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Marrentill into the vial of water."},
	// :36 — 3dose1strength, level 12, xp 50, ticks 2.
	{Product: "3dose1strength", Level: 12, XPTenths: 500, Ticks: 2, Ingredients: []Ingredient{{Obj: "tarrominvial", Count: 1}, {Obj: "limpwurt_root", Count: 1}}, Message: "You mix the limpwurt root into your potion."},
	// :37 — tarrominvial, level 12, xp 0, ticks 1.
	{Product: "tarrominvial", Level: 12, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "tarromin", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Tarromin into the vial of water."},
	// :38 — 3dosestatrestore, level 22, xp 62.5, ticks 2.
	{Product: "3dosestatrestore", Level: 22, XPTenths: 625, Ticks: 2, Ingredients: []Ingredient{{Obj: "harralandervial", Count: 1}, {Obj: "red_spiders_eggs", Count: 1}}, Message: "You mix the eggs into your potion."},
	// :39 — harralandervial, level 22, xp 0, ticks 1.
	{Product: "harralandervial", Level: 22, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "harralander", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Harralander into the vial of water."},
	// :40 — burgh_unfinished_guthix_balance_4, level 22, xp 25, ticks 2.
	{Product: "burgh_unfinished_guthix_balance_4", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dosestatrestore", Count: 1}, {Obj: "garlic", Count: 1}}, Message: "You mix the garlic into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :41 — burgh_unfinished_guthix_balance_3, level 22, xp 25, ticks 2.
	{Product: "burgh_unfinished_guthix_balance_3", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dosestatrestore", Count: 1}, {Obj: "garlic", Count: 1}}, Message: "You mix the garlic into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :42 — burgh_unfinished_guthix_balance_2, level 22, xp 25, ticks 2.
	{Product: "burgh_unfinished_guthix_balance_2", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dosestatrestore", Count: 1}, {Obj: "garlic", Count: 1}}, Message: "You mix the garlic into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :43 — burgh_unfinished_guthix_balance_1, level 22, xp 25, ticks 2.
	{Product: "burgh_unfinished_guthix_balance_1", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dosestatrestore", Count: 1}, {Obj: "garlic", Count: 1}}, Message: "You mix the garlic into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :44 — burgh_guthix_balance_4, level 22, xp 25, ticks 2.
	{Product: "burgh_guthix_balance_4", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "burgh_unfinished_guthix_balance_4", Count: 1}, {Obj: "silver_dust", Count: 1}}, Message: "You mix the silver dust into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :45 — burgh_guthix_balance_3, level 22, xp 25, ticks 2.
	{Product: "burgh_guthix_balance_3", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "burgh_unfinished_guthix_balance_3", Count: 1}, {Obj: "silver_dust", Count: 1}}, Message: "You mix the silver dust into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :46 — burgh_guthix_balance_2, level 22, xp 25, ticks 2.
	{Product: "burgh_guthix_balance_2", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "burgh_unfinished_guthix_balance_2", Count: 1}, {Obj: "silver_dust", Count: 1}}, Message: "You mix the silver dust into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :47 — burgh_guthix_balance_1, level 22, xp 25, ticks 2.
	{Product: "burgh_guthix_balance_1", Level: 22, XPTenths: 250, Ticks: 2, Ingredients: []Ingredient{{Obj: "burgh_unfinished_guthix_balance_1", Count: 1}, {Obj: "silver_dust", Count: 1}}, Message: "You mix the silver dust into your potion.", QuestKey: "in_aid_of_the_myreque", QuestStage: 280, HasQuestStage: true},
	// :48 — supercompost_potion_3, level 22, xp 60, ticks 2.
	{Product: "supercompost_potion_3", Level: 22, XPTenths: 600, Ticks: 2, Ingredients: []Ingredient{{Obj: "harralandervial", Count: 1}, {Obj: "fossil_volcanic_ash", Count: 1}}, Message: "You mix the volcanic ash into your potion."},
	// :49 — 3dose1energy, level 26, xp 67.5, ticks 2.
	{Product: "3dose1energy", Level: 26, XPTenths: 675, Ticks: 2, Ingredients: []Ingredient{{Obj: "harralandervial", Count: 1}, {Obj: "chocolate_dust", Count: 1}}, Message: "You mix the chocolate dust into your potion."},
	// :50 — 3dose1defense, level 30, xp 75, ticks 2.
	{Product: "3dose1defense", Level: 30, XPTenths: 750, Ticks: 2, Ingredients: []Ingredient{{Obj: "ranarrvial", Count: 1}, {Obj: "white_berries", Count: 1}}, Message: "You mix the white berries into your potion."},
	// :51 — ranarrvial, level 30, xp 0, ticks 1.
	{Product: "ranarrvial", Level: 30, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "ranarr_weed", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Ranarr Weed into the vial of water."},
	// :52 — 3dose1agility, level 34, xp 80, ticks 2.
	{Product: "3dose1agility", Level: 34, XPTenths: 800, Ticks: 2, Ingredients: []Ingredient{{Obj: "toadflaxvial", Count: 1}, {Obj: "toads_legs", Count: 1}}, Message: "You mix the toad legs into your potion."},
	// :53 — toadflaxvial, level 34, xp 0, ticks 1.
	{Product: "toadflaxvial", Level: 34, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_water", Count: 1}, {Obj: "toadflax", Count: 1}}, Message: "You put the Toadflax into the vial of water."},
	// :54 — 3dosecombat, level 36, xp 84, ticks 2.
	{Product: "3dosecombat", Level: 36, XPTenths: 840, Ticks: 2, Ingredients: []Ingredient{{Obj: "harralandervial", Count: 1}, {Obj: "ground_desert_goat_horn", Count: 1}}, Message: "You mix the ground desert goat horn into your potion."},
	// :55 — 3doseprayerrestore, level 38, xp 87.5, ticks 2.
	{Product: "3doseprayerrestore", Level: 38, XPTenths: 875, Ticks: 2, Ingredients: []Ingredient{{Obj: "ranarrvial", Count: 1}, {Obj: "snape_grass", Count: 1}}, Message: "You mix the snape grass into your potion."},
	// :56 — 3dose2attack, level 45, xp 100, ticks 2.
	{Product: "3dose2attack", Level: 45, XPTenths: 1000, Ticks: 2, Ingredients: []Ingredient{{Obj: "iritvial", Count: 1}, {Obj: "eye_of_newt", Count: 1}}, Message: "You mix the eye of newt into your potion."},
	// :57 — iritvial, level 45, xp 0, ticks 1.
	{Product: "iritvial", Level: 45, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "irit_leaf", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Irit Leaf into the vial of water."},
	// :58 — 3dose2antipoison, level 48, xp 106.3, ticks 2.
	{Product: "3dose2antipoison", Level: 48, XPTenths: 1063, Ticks: 2, Ingredients: []Ingredient{{Obj: "iritvial", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn into your potion."},
	// :59 — 3dosefisherspotion, level 50, xp 112.5, ticks 2.
	{Product: "3dosefisherspotion", Level: 50, XPTenths: 1125, Ticks: 2, Ingredients: []Ingredient{{Obj: "avantoevial", Count: 1}, {Obj: "snape_grass", Count: 1}}, Message: "You mix the snape grass into your potion."},
	// :60 — avantoevial, level 50, xp 0, ticks 1.
	{Product: "avantoevial", Level: 50, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "avantoe", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Avantoe into the vial of water."},
	// :61 — 3dose2energy, level 52, xp 117.5, ticks 2.
	{Product: "3dose2energy", Level: 52, XPTenths: 1175, Ticks: 2, Ingredients: []Ingredient{{Obj: "avantoevial", Count: 1}, {Obj: "mortmyremushroom", Count: 1}}, Message: "You mix the Mort Myre fungi into your potion."},
	// :62 — 3dosehunting, level 53, xp 120, ticks 2.
	{Product: "3dosehunting", Level: 53, XPTenths: 1200, Ticks: 2, Ingredients: []Ingredient{{Obj: "avantoevial", Count: 1}, {Obj: "huntingbeast_sabreteeth_dust", Count: 1}}, Message: "You mix the kebbit teeth dust into your potion."},
	// :63 — 3dosegoading, level 54, xp 132, ticks 2.
	{Product: "3dosegoading", Level: 54, XPTenths: 1320, Ticks: 2, Ingredients: []Ingredient{{Obj: "harralandervial", Count: 1}, {Obj: "aldarium", Count: 1}}, Message: "You mix the aldarium into your potion."},
	// :64 — 3dose2strength, level 55, xp 125, ticks 2.
	{Product: "3dose2strength", Level: 55, XPTenths: 1250, Ticks: 2, Ingredients: []Ingredient{{Obj: "kwuarmvial", Count: 1}, {Obj: "limpwurt_root", Count: 1}}, Message: "You mix the limpwurt root into your potion."},
	// :65 — kwuarmvial, level 55, xp 0, ticks 1.
	{Product: "kwuarmvial", Level: 55, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "kwuarm", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Kwuarm into the vial of water."},
	// :66 — 3dosehaemostaticdressing, level 56, xp 100, ticks 2.
	{Product: "3dosehaemostaticdressing", Level: 56, XPTenths: 1000, Ticks: 2, Ingredients: []Ingredient{{Obj: "haemostatic_poultice", Count: 1}, {Obj: "cotton_yarn", Count: 1}}, Message: "You mix the cotton yarn into your potion."},
	// :67 — elkhornvial, level 56, xp 0, ticks 1.
	{Product: "elkhornvial", Level: 56, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_water", Count: 1}, {Obj: "coral_elkhorn", Count: 1}}, Message: "You put the Elkhorn coral into the vial of water."},
	// :68 — haemostatic_poultice, level 56, xp 27, ticks 2.
	{Product: "haemostatic_poultice", Level: 56, XPTenths: 270, Ticks: 2, Ingredients: []Ingredient{{Obj: "elkhornvial", Count: 1}, {Obj: "squid_paste", Count: 1}}, Message: "You mix the squid paste into the potion."},
	// :69 — 3dose1prayer_regeneration, level 58, xp 132, ticks 2.
	{Product: "3dose1prayer_regeneration", Level: 58, XPTenths: 1320, Ticks: 2, Ingredients: []Ingredient{{Obj: "huascavial", Count: 1}, {Obj: "aldarium", Count: 1}}, Message: "You mix the Aldarium into your potion."},
	// :70 — huascavial, level 58, xp 0, ticks 1.
	{Product: "huascavial", Level: 58, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "huasca", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Huasca into the vial of water."},
	// :71 — weapon_poison, level 60, xp 137.5, ticks 2.
	{Product: "weapon_poison", Level: 60, XPTenths: 1375, Ticks: 2, Ingredients: []Ingredient{{Obj: "kwuarmvial", Count: 1}, {Obj: "dragon_scale_dust", Count: 1}}, Message: "You mix the dragon scale into your potion."},
	// :72 — 3dose2fisherspotion, level 62, xp 140.5, ticks 2.
	{Product: "3dose2fisherspotion", Level: 62, XPTenths: 1405, Ticks: 2, Ingredients: []Ingredient{{Obj: "pillarvial", Count: 1}, {Obj: "haddock_eye", Count: 1}}, Message: "You mix the haddock eye into the potion."},
	// :73 — pillarvial, level 62, xp 0, ticks 1.
	{Product: "pillarvial", Level: 62, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_water", Count: 1}, {Obj: "coral_pillar", Count: 1}}, Message: "You put the Pillar coral into the vial of water."},
	// :74 — 3dose2restore, level 63, xp 142.5, ticks 2.
	{Product: "3dose2restore", Level: 63, XPTenths: 1425, Ticks: 2, Ingredients: []Ingredient{{Obj: "snapdragonvial", Count: 1}, {Obj: "red_spiders_eggs", Count: 1}}, Message: "You mix the eggs into your potion."},
	// :75 — snapdragonvial, level 63, xp 0, ticks 1.
	{Product: "snapdragonvial", Level: 63, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "snapdragon", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Snapdragon into the vial of water."},
	// :76 — sanfew_salve_1_dose, level 65, xp 36, ticks 2.
	{Product: "sanfew_salve_1_dose", Level: 65, XPTenths: 360, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_2_1_dose", Count: 1}, {Obj: "nail_beast_nail", Count: 1}}, Message: "You mix the nail beast nail into your potion and make a {doses}-dose Sanfew Serum.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters"},
	// :77 — sanfew_salve_2_dose, level 65, xp 48, ticks 2.
	{Product: "sanfew_salve_2_dose", Level: 65, XPTenths: 480, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_2_2_dose", Count: 1}, {Obj: "nail_beast_nail", Count: 1}}, Message: "You mix the nail beast nail into your potion and make a {doses}-dose Sanfew Serum.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters"},
	// :78 — sanfew_salve_3_dose, level 65, xp 60, ticks 2.
	{Product: "sanfew_salve_3_dose", Level: 65, XPTenths: 600, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_2_3_dose", Count: 1}, {Obj: "nail_beast_nail", Count: 1}}, Message: "You mix the nail beast nail into your potion and make a {doses}-dose Sanfew Serum.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters"},
	// :79 — sanfew_salve_4_dose, level 65, xp 72, ticks 2.
	{Product: "sanfew_salve_4_dose", Level: 65, XPTenths: 720, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_2_4_dose", Count: 1}, {Obj: "nail_beast_nail", Count: 1}}, Message: "You mix the nail beast nail into your potion and make a {doses}-dose Sanfew Serum.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters"},
	// :80 — sanfew_salve_step_1_1_dose, level 65, xp 28.5, ticks 2.
	{Product: "sanfew_salve_step_1_1_dose", Level: 65, XPTenths: 285, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2restore", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn dust into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started", RepeatMessage: "I've already used this item in the mixture. I don't need to use it again."},
	// :81 — sanfew_salve_step_1_2_dose, level 65, xp 38, ticks 2.
	{Product: "sanfew_salve_step_1_2_dose", Level: 65, XPTenths: 380, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2restore", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn dust into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started", RepeatMessage: "I've already used this item in the mixture. I don't need to use it again."},
	// :82 — sanfew_salve_step_1_3_dose, level 65, xp 47.5, ticks 2.
	{Product: "sanfew_salve_step_1_3_dose", Level: 65, XPTenths: 475, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2restore", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn dust into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started", RepeatMessage: "I've already used this item in the mixture. I don't need to use it again."},
	// :83 — sanfew_salve_step_1_4_dose, level 65, xp 57, ticks 2.
	{Product: "sanfew_salve_step_1_4_dose", Level: 65, XPTenths: 570, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2restore", Count: 1}, {Obj: "unicorn_horn_dust", Count: 1}}, Message: "You mix the unicorn horn dust into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started", RepeatMessage: "I've already used this item in the mixture. I don't need to use it again."},
	// :84 — sanfew_salve_step_2_1_dose, level 65, xp 31.5, ticks 2.
	{Product: "sanfew_salve_step_2_1_dose", Level: 65, XPTenths: 315, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_1_1_dose", Count: 1}, {Obj: "snake_weed", Count: 1}}, Message: "You mix the snake weed into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started"},
	// :85 — sanfew_salve_step_2_2_dose, level 65, xp 42, ticks 2.
	{Product: "sanfew_salve_step_2_2_dose", Level: 65, XPTenths: 420, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_1_2_dose", Count: 1}, {Obj: "snake_weed", Count: 1}}, Message: "You mix the snake weed into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started"},
	// :86 — sanfew_salve_step_2_3_dose, level 65, xp 52.5, ticks 2.
	{Product: "sanfew_salve_step_2_3_dose", Level: 65, XPTenths: 525, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_1_3_dose", Count: 1}, {Obj: "snake_weed", Count: 1}}, Message: "You mix the snake weed into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started"},
	// :87 — sanfew_salve_step_2_4_dose, level 65, xp 63, ticks 2.
	{Product: "sanfew_salve_step_2_4_dose", Level: 65, XPTenths: 630, Ticks: 2, Ingredients: []Ingredient{{Obj: "sanfew_salve_step_1_4_dose", Count: 1}, {Obj: "snake_weed", Count: 1}}, Message: "You mix the snake weed into your potion.", Manual: true, Upgrade: true, Quest: "zogre_flesh_eaters:started"},
	// :88 — 1dose3energy, level 66, xp 21, ticks 2.
	{Product: "1dose3energy", Level: 66, XPTenths: 210, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2energy", Count: 1}, {Obj: "yellow_fin", Count: 1}}, Message: "You mix the yellow fin into your potion.", Upgrade: true},
	// :89 — 2dose3energy, level 66, xp 42, ticks 2.
	{Product: "2dose3energy", Level: 66, XPTenths: 420, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2energy", Count: 1}, {Obj: "yellow_fin", Count: 2}}, Message: "You mix the yellow fin into your potion.", Upgrade: true},
	// :90 — 3dose2defense, level 66, xp 150, ticks 2.
	{Product: "3dose2defense", Level: 66, XPTenths: 1500, Ticks: 2, Ingredients: []Ingredient{{Obj: "cadantinevial", Count: 1}, {Obj: "white_berries", Count: 1}}, Message: "You mix the white berries into your potion."},
	// :91 — 3dose3energy, level 66, xp 63, ticks 2.
	{Product: "3dose3energy", Level: 66, XPTenths: 630, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2energy", Count: 1}, {Obj: "yellow_fin", Count: 3}}, Message: "You mix the yellow fin into your potion.", Upgrade: true},
	// :92 — 4dose3energy, level 66, xp 84, ticks 2.
	{Product: "4dose3energy", Level: 66, XPTenths: 840, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2energy", Count: 1}, {Obj: "yellow_fin", Count: 4}}, Message: "You mix the yellow fin into your potion.", Upgrade: true},
	// :93 — cadantinevial, level 66, xp 0, ticks 1.
	{Product: "cadantinevial", Level: 66, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_water", Count: 1}, {Obj: "cadantine", Count: 1}}, Message: "You put the Cadantine into the vial of water."},
	// :94 — 3dose2hunting, level 67, xp 154, ticks 2.
	{Product: "3dose2hunting", Level: 67, XPTenths: 1540, Ticks: 2, Ingredients: []Ingredient{{Obj: "pillarvial", Count: 1}, {Obj: "crab_paste", Count: 1}}, Message: "You mix the crab paste into the potion."},
	// :95 — antidote+4, level 68, xp 155, ticks 2.
	{Product: "antidote+4", Level: 68, XPTenths: 1550, Ticks: 2, Ingredients: []Ingredient{{Obj: "unfinished_antidote+", Count: 1}, {Obj: "yew_roots", Count: 1}}, Message: "You mix the yew roots into your potion."},
	// :96 — unfinished_antidote+, level 68, xp 0, ticks 2.
	{Product: "unfinished_antidote+", Level: 68, XPTenths: 0, Ticks: 2, Ingredients: []Ingredient{{Obj: "vial_coconut_milk", Count: 1}, {Obj: "toadflax", Count: 1}}, Message: "You put the Toadflax into the coconut milk."},
	// :97 — 3dose1antidragon, level 69, xp 157.5, ticks 2.
	{Product: "3dose1antidragon", Level: 69, XPTenths: 1575, Ticks: 2, Ingredients: []Ingredient{{Obj: "lantadymevial", Count: 1}, {Obj: "dragon_scale_dust", Count: 1}}, Message: "You mix the dragon scale into your potion."},
	// :98 — lantadymevial, level 69, xp 0, ticks 1.
	{Product: "lantadymevial", Level: 69, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "lantadyme", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Lantadyme into the vial of water."},
	// :99 — 1dosedivineattack, level 70, xp 0.5, ticks 2.
	{Product: "1dosedivineattack", Level: 70, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2attack", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :100 — 1dosedivinedefence, level 70, xp 0.5, ticks 2.
	{Product: "1dosedivinedefence", Level: 70, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2defense", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :101 — 1dosedivinestrength, level 70, xp 0.5, ticks 2.
	{Product: "1dosedivinestrength", Level: 70, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2strength", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :102 — 2dosedivineattack, level 70, xp 1, ticks 2.
	{Product: "2dosedivineattack", Level: 70, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2attack", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :103 — 2dosedivinedefence, level 70, xp 1, ticks 2.
	{Product: "2dosedivinedefence", Level: 70, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2defense", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :104 — 2dosedivinestrength, level 70, xp 1, ticks 2.
	{Product: "2dosedivinestrength", Level: 70, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2strength", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :105 — 3dosedivineattack, level 70, xp 1.5, ticks 2.
	{Product: "3dosedivineattack", Level: 70, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2attack", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :106 — 3dosedivinedefence, level 70, xp 1.5, ticks 2.
	{Product: "3dosedivinedefence", Level: 70, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2defense", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :107 — 3dosedivinestrength, level 70, xp 1.5, ticks 2.
	{Product: "3dosedivinestrength", Level: 70, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2strength", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :108 — 4dosedivineattack, level 70, xp 2, ticks 2.
	{Product: "4dosedivineattack", Level: 70, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2attack", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :109 — 4dosedivinedefence, level 70, xp 2, ticks 2.
	{Product: "4dosedivinedefence", Level: 70, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2defense", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :110 — 4dosedivinestrength, level 70, xp 2, ticks 2.
	{Product: "4dosedivinestrength", Level: 70, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2strength", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :111 — 3doserangerspotion, level 72, xp 162.5, ticks 2.
	{Product: "3doserangerspotion", Level: 72, XPTenths: 1625, Ticks: 2, Ingredients: []Ingredient{{Obj: "dwarfweedvial", Count: 1}, {Obj: "wine_of_zamorak", Count: 1}}, Message: "You mix the wine into your potion."},
	// :112 — dwarfweedvial, level 72, xp 0, ticks 1.
	{Product: "dwarfweedvial", Level: 72, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "dwarf_weed", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Dwarf Weed into the vial of water."},
	// :113 — unfinished_weapon_poison+, level 73, xp 0, ticks 2.
	{Product: "unfinished_weapon_poison+", Level: 73, XPTenths: 0, Ticks: 2, Ingredients: []Ingredient{{Obj: "vial_coconut_milk", Count: 1}, {Obj: "cactus_spine", Count: 1}}, Message: "You put the cactus spine into the coconut milk."},
	// :114 — weapon_poison+, level 73, xp 190, ticks 2.
	{Product: "weapon_poison+", Level: 73, XPTenths: 1900, Ticks: 2, Ingredients: []Ingredient{{Obj: "unfinished_weapon_poison+", Count: 1}, {Obj: "red_spiders_eggs", Count: 1}}, Message: "You mix the eggs into your potion."},
	// :115 — 1dosedivinerange, level 74, xp 0.5, ticks 2.
	{Product: "1dosedivinerange", Level: 74, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1doserangerspotion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :116 — 2dosedivinerange, level 74, xp 1, ticks 2.
	{Product: "2dosedivinerange", Level: 74, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2doserangerspotion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :117 — 3dosedivinerange, level 74, xp 1.5, ticks 2.
	{Product: "3dosedivinerange", Level: 74, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3doserangerspotion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :118 — 4dosedivinerange, level 74, xp 2, ticks 2.
	{Product: "4dosedivinerange", Level: 74, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4doserangerspotion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :119 — 3dose1magic, level 76, xp 172.5, ticks 2.
	{Product: "3dose1magic", Level: 76, XPTenths: 1725, Ticks: 2, Ingredients: []Ingredient{{Obj: "lantadymevial", Count: 1}, {Obj: "cactus_potato", Count: 1}}, Message: "You mix the potato cactus into your potion."},
	// :120 — 1dosestamina, level 77, xp 25.5, ticks 2.
	{Product: "1dosestamina", Level: 77, XPTenths: 255, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2energy", Count: 1}, {Obj: "amylase", Count: 1}}, Message: "You mix {count} crystals of amylase into your potion.", Upgrade: true, Menu: "upgrade"},
	// :121 — 2dosestamina, level 77, xp 51, ticks 2.
	{Product: "2dosestamina", Level: 77, XPTenths: 510, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2energy", Count: 1}, {Obj: "amylase", Count: 2}}, Message: "You mix {count} crystals of amylase into your potion.", Upgrade: true, Menu: "upgrade"},
	// :122 — 3dosestamina, level 77, xp 76.5, ticks 2.
	{Product: "3dosestamina", Level: 77, XPTenths: 765, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2energy", Count: 1}, {Obj: "amylase", Count: 3}}, Message: "You mix {count} crystals of amylase into your potion.", Upgrade: true, Menu: "upgrade"},
	// :123 — 4dosestamina, level 77, xp 102, ticks 2.
	{Product: "4dosestamina", Level: 77, XPTenths: 1020, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2energy", Count: 1}, {Obj: "amylase", Count: 4}}, Message: "You mix {count} crystals of amylase into your potion.", Upgrade: true, Menu: "upgrade"},
	// :124 — 1dosedivinemagic, level 78, xp 0.5, ticks 2.
	{Product: "1dosedivinemagic", Level: 78, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose1magic", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :125 — 2dosedivinemagic, level 78, xp 1, ticks 2.
	{Product: "2dosedivinemagic", Level: 78, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose1magic", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :126 — 3dosedivinemagic, level 78, xp 1.5, ticks 2.
	{Product: "3dosedivinemagic", Level: 78, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose1magic", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :127 — 3dosepotionofzamorak, level 78, xp 175, ticks 2.
	{Product: "3dosepotionofzamorak", Level: 78, XPTenths: 1750, Ticks: 2, Ingredients: []Ingredient{{Obj: "torstolvial", Count: 1}, {Obj: "jangerberries", Count: 1}}, Message: "You mix the jangerberries into your potion."},
	// :128 — 4dosedivinemagic, level 78, xp 2, ticks 2.
	{Product: "4dosedivinemagic", Level: 78, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose1magic", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :129 — torstolvial, level 78, xp 0, ticks 1.
	{Product: "torstolvial", Level: 78, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "torstol", Count: 1}, {Obj: "vial_water", Count: 1}}, Message: "You put the Torstol into the vial of water."},
	// :130 — antidote++4, level 79, xp 177.5, ticks 2.
	{Product: "antidote++4", Level: 79, XPTenths: 1775, Ticks: 2, Ingredients: []Ingredient{{Obj: "unfinished_antidote++", Count: 1}, {Obj: "magic_roots", Count: 1}}, Message: "You mix the magic roots into your potion."},
	// :131 — unfinished_antidote++, level 79, xp 0, ticks 1.
	{Product: "unfinished_antidote++", Level: 79, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_coconut_milk", Count: 1}, {Obj: "irit_leaf", Count: 1}}, Message: "You put the Irit Leaf into the coconut milk."},
	// :132 — 3dosebastion, level 80, xp 155, ticks 2.
	{Product: "3dosebastion", Level: 80, XPTenths: 1550, Ticks: 2, Ingredients: []Ingredient{{Obj: "cadantine_bloodvial", Count: 1}, {Obj: "wine_of_zamorak", Count: 1}}, Message: "You mix the wine into your blood potion."},
	// :133 — 3dosebattlemage, level 80, xp 155, ticks 2.
	{Product: "3dosebattlemage", Level: 80, XPTenths: 1550, Ticks: 2, Ingredients: []Ingredient{{Obj: "cadantine_bloodvial", Count: 1}, {Obj: "cactus_potato", Count: 1}}, Message: "You mix the potato cactus into your blood potion."},
	// :134 — cadantine_bloodvial, level 80, xp 0, ticks 1.
	{Product: "cadantine_bloodvial", Level: 80, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "cadantine", Count: 1}, {Obj: "vial_blood", Count: 1}}, Message: "You put the Cadantine into the vial of blood."},
	// :135 — 3dosepotionofsaradomin, level 81, xp 180, ticks 2.
	{Product: "3dosepotionofsaradomin", Level: 81, XPTenths: 1800, Ticks: 2, Ingredients: []Ingredient{{Obj: "toadflaxvial", Count: 1}, {Obj: "crushed_bird_nest", Count: 1}}, Message: "You mix the crushed bird nest into your potion."},
	// :136 — 3dosesurge, level 81, xp 185, ticks 2.
	{Product: "3dosesurge", Level: 81, XPTenths: 1850, Ticks: 2, Ingredients: []Ingredient{{Obj: "torstolvial", Count: 1}, {Obj: "demonic_tallow", Count: 1}}, Message: "You mix the tallow with a bit of your blood into the potion."},
	// :137 — unfinished_weapon_poison++, level 82, xp 0, ticks 2.
	{Product: "unfinished_weapon_poison++", Level: 82, XPTenths: 0, Ticks: 2, Ingredients: []Ingredient{{Obj: "vial_coconut_milk", Count: 1}, {Obj: "nightshade", Count: 1}}, Message: "You put the nightshade into the coconut milk."},
	// :138 — unfinished_weapon_poison++, level 82, xp 0, ticks 2.
	{Product: "unfinished_weapon_poison++", Level: 82, XPTenths: 0, Ticks: 2, Ingredients: []Ingredient{{Obj: "vial_coconut_milk", Count: 1}, {Obj: "stackable_nightshade", Count: 1}}, Message: "You put the nightshade into the coconut milk."},
	// :139 — weapon_poison++, level 82, xp 190, ticks 2.
	{Product: "weapon_poison++", Level: 82, XPTenths: 1900, Ticks: 2, Ingredients: []Ingredient{{Obj: "unfinished_weapon_poison++", Count: 1}, {Obj: "poisonivy_berries", Count: 1}}, Message: "You mix the poison ivy berries into your potion."},
	// :140 — 1dose2antidragon, level 84, xp 27.5, ticks 2.
	{Product: "1dose2antidragon", Level: 84, XPTenths: 275, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose1antidragon", Count: 1}, {Obj: "lava_shard", Count: 1}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true},
	// :141 — 2dose2antidragon, level 84, xp 55, ticks 2.
	{Product: "2dose2antidragon", Level: 84, XPTenths: 550, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose1antidragon", Count: 1}, {Obj: "lava_shard", Count: 2}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true},
	// :142 — 3dose2antidragon, level 84, xp 82.5, ticks 2.
	{Product: "3dose2antidragon", Level: 84, XPTenths: 825, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose1antidragon", Count: 1}, {Obj: "lava_shard", Count: 3}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true},
	// :143 — 4dose2antidragon, level 84, xp 110, ticks 2.
	{Product: "4dose2antidragon", Level: 84, XPTenths: 1100, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose1antidragon", Count: 1}, {Obj: "lava_shard", Count: 4}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true},
	// :144 — 1dose2stamina, level 85, xp 27.5, ticks 2.
	{Product: "1dose2stamina", Level: 85, XPTenths: 275, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dosestamina", Count: 1}, {Obj: "marlin_scales", Count: 1}}, Message: "You mix the marlin scales into your potion.", Upgrade: true},
	// :145 — 2dose2stamina, level 85, xp 55, ticks 2.
	{Product: "2dose2stamina", Level: 85, XPTenths: 550, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dosestamina", Count: 1}, {Obj: "marlin_scales", Count: 2}}, Message: "You mix the marlin scales into your potion.", Upgrade: true},
	// :146 — 3dose2stamina, level 85, xp 82.5, ticks 2.
	{Product: "3dose2stamina", Level: 85, XPTenths: 825, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dosestamina", Count: 1}, {Obj: "marlin_scales", Count: 3}}, Message: "You mix the marlin scales into your potion.", Upgrade: true},
	// :147 — 3doseancientbrew, level 85, xp 190, ticks 2.
	{Product: "3doseancientbrew", Level: 85, XPTenths: 1900, Ticks: 2, Ingredients: []Ingredient{{Obj: "dwarfweedvial", Count: 1}, {Obj: "nihil_dust", Count: 1}}, Message: "You mix the nihil dust into your potion."},
	// :148 — 4dose2stamina, level 85, xp 110, ticks 2.
	{Product: "4dose2stamina", Level: 85, XPTenths: 1100, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dosestamina", Count: 1}, {Obj: "marlin_scales", Count: 4}}, Message: "You mix the marlin scales into your potion.", Upgrade: true},
	// :149 — 1dosedivinebastion, level 86, xp 0.5, ticks 2.
	{Product: "1dosedivinebastion", Level: 86, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dosebastion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :150 — 1dosedivinebattlemage, level 86, xp 0.5, ticks 2.
	{Product: "1dosedivinebattlemage", Level: 86, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dosebattlemage", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :151 — 2dosedivinebastion, level 86, xp 1, ticks 2.
	{Product: "2dosedivinebastion", Level: 86, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dosebastion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :152 — 2dosedivinebattlemage, level 86, xp 1, ticks 2.
	{Product: "2dosedivinebattlemage", Level: 86, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dosebattlemage", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :153 — 3dosedivinebastion, level 86, xp 1.5, ticks 2.
	{Product: "3dosedivinebastion", Level: 86, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dosebastion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :154 — 3dosedivinebattlemage, level 86, xp 1.5, ticks 2.
	{Product: "3dosedivinebattlemage", Level: 86, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dosebattlemage", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :155 — 4dosedivinebastion, level 86, xp 2, ticks 2.
	{Product: "4dosedivinebastion", Level: 86, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dosebastion", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :156 — 4dosedivinebattlemage, level 86, xp 2, ticks 2.
	{Product: "4dosedivinebattlemage", Level: 86, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dosebattlemage", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :157 — antivenom1, level 87, xp 30, ticks 2.
	{Product: "antivenom1", Level: 87, XPTenths: 300, Ticks: 2, Ingredients: []Ingredient{{Obj: "antidote++1", Count: 1}, {Obj: "snakeboss_scale", Count: 5}}, Message: "You mix Zulrah's scales into your potion.", Upgrade: true},
	// :158 — antivenom2, level 87, xp 60, ticks 2.
	{Product: "antivenom2", Level: 87, XPTenths: 600, Ticks: 2, Ingredients: []Ingredient{{Obj: "antidote++2", Count: 1}, {Obj: "snakeboss_scale", Count: 10}}, Message: "You mix Zulrah's scales into your potion.", Upgrade: true},
	// :159 — antivenom3, level 87, xp 90, ticks 2.
	{Product: "antivenom3", Level: 87, XPTenths: 900, Ticks: 2, Ingredients: []Ingredient{{Obj: "antidote++3", Count: 1}, {Obj: "snakeboss_scale", Count: 15}}, Message: "You mix Zulrah's scales into your potion.", Upgrade: true},
	// :160 — antivenom4, level 87, xp 120, ticks 2.
	{Product: "antivenom4", Level: 87, XPTenths: 1200, Ticks: 2, Ingredients: []Ingredient{{Obj: "antidote++4", Count: 1}, {Obj: "snakeboss_scale", Count: 20}}, Message: "You mix Zulrah's scales into your potion.", Upgrade: true},
	// :161 — 3dosestatrenewal, level 88, xp 200, ticks 2.
	{Product: "3dosestatrenewal", Level: 88, XPTenths: 2000, Ticks: 2, Ingredients: []Ingredient{{Obj: "dwarfweedvial", Count: 1}, {Obj: "lily_of_the_sands", Count: 1}}, Message: "You mix the lily into your potion."},
	// :162 — 3dosearmadylbrew, level 89, xp 205, ticks 2.
	{Product: "3dosearmadylbrew", Level: 89, XPTenths: 2050, Ticks: 2, Ingredients: []Ingredient{{Obj: "umbralvial", Count: 1}, {Obj: "rainbow_crab_paste", Count: 1}}, Message: "You mix the rainbow crab paste into the potion."},
	// :163 — umbralvial, level 89, xp 0, ticks 1.
	{Product: "umbralvial", Level: 89, XPTenths: 0, Ticks: 1, Ingredients: []Ingredient{{Obj: "vial_water", Count: 1}, {Obj: "coral_umbral", Count: 1}}, Message: "You put the Umbral coral into the vial of water."},
	// :164 — 4dose2combat, level 90, xp 150, ticks 2.
	{Product: "4dose2combat", Level: 90, XPTenths: 1500, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2attack", Count: 1}, {Obj: "4dose2defense", Count: 1}, {Obj: "4dose2strength", Count: 1}, {Obj: "torstol", Count: 1}}, Returns: []Ingredient{{Obj: "vial_empty", Count: 2}}, Message: "You carefully mix the potions and torstol together.", Upgrade: true},
	// :165 — 4dose2combat, level 90, xp 150, ticks 2.
	{Product: "4dose2combat", Level: 90, XPTenths: 1500, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2attack", Count: 1}, {Obj: "4dose2defense", Count: 1}, {Obj: "4dose2strength", Count: 1}, {Obj: "torstolvial", Count: 1}}, Returns: []Ingredient{{Obj: "vial_empty", Count: 3}}, Message: "You carefully mix the potions and torstol together.", Upgrade: true},
	// :166 — 1doseforgottenbrew, level 91, xp 36, ticks 3.
	{Product: "1doseforgottenbrew", Level: 91, XPTenths: 360, Ticks: 3, Ingredients: []Ingredient{{Obj: "1doseancientbrew", Count: 1}, {Obj: "ancient_essence", Count: 20}}, Message: "You mix the ancient essence into your potion.", Upgrade: true},
	// :167 — 2doseforgottenbrew, level 91, xp 72, ticks 3.
	{Product: "2doseforgottenbrew", Level: 91, XPTenths: 720, Ticks: 3, Ingredients: []Ingredient{{Obj: "2doseancientbrew", Count: 1}, {Obj: "ancient_essence", Count: 40}}, Message: "You mix the ancient essence into your potion.", Upgrade: true},
	// :168 — 3doseforgottenbrew, level 91, xp 108, ticks 3.
	{Product: "3doseforgottenbrew", Level: 91, XPTenths: 1080, Ticks: 3, Ingredients: []Ingredient{{Obj: "3doseancientbrew", Count: 1}, {Obj: "ancient_essence", Count: 60}}, Message: "You mix the ancient essence into your potion.", Upgrade: true},
	// :169 — 4doseforgottenbrew, level 91, xp 145, ticks 3.
	{Product: "4doseforgottenbrew", Level: 91, XPTenths: 1450, Ticks: 3, Ingredients: []Ingredient{{Obj: "4doseancientbrew", Count: 1}, {Obj: "ancient_essence", Count: 80}}, Message: "You mix the ancient essence into your potion.", Upgrade: true},
	// :170 — 4dose3antidragon, level 92, xp 130, ticks 2.
	{Product: "4dose3antidragon", Level: 92, XPTenths: 1300, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose1antidragon", Count: 1}, {Obj: "crushed_dragon_bones", Count: 1}}, Message: "You mix the crushed superior dragon bones into your antifire potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :171 — antivenom+4, level 94, xp 125, ticks 2.
	{Product: "antivenom+4", Level: 94, XPTenths: 1250, Ticks: 2, Ingredients: []Ingredient{{Obj: "antivenom4", Count: 1}, {Obj: "torstol", Count: 1}}, Message: "You mix the torstol into your potion.", Upgrade: true},
	// :172 — antivenom+4, level 94, xp 125, ticks 2.
	{Product: "antivenom+4", Level: 94, XPTenths: 1250, Ticks: 2, Ingredients: []Ingredient{{Obj: "antivenom4", Count: 1}, {Obj: "torstolvial", Count: 1}}, Message: "You mix the torstol into your potion.", Upgrade: true},
	// :173 — extended_antivenom+1, level 94, xp 20, ticks 3.
	{Product: "extended_antivenom+1", Level: 94, XPTenths: 200, Ticks: 3, Ingredients: []Ingredient{{Obj: "antivenom+1", Count: 1}, {Obj: "araxyte_venom_sack", Count: 1}}, Message: "You mix the potent venom into your potion.", Upgrade: true},
	// :174 — extended_antivenom+2, level 94, xp 40, ticks 3.
	{Product: "extended_antivenom+2", Level: 94, XPTenths: 400, Ticks: 3, Ingredients: []Ingredient{{Obj: "antivenom+2", Count: 1}, {Obj: "araxyte_venom_sack", Count: 2}}, Message: "You mix the potent venom into your potion.", Upgrade: true},
	// :175 — extended_antivenom+3, level 94, xp 60, ticks 3.
	{Product: "extended_antivenom+3", Level: 94, XPTenths: 600, Ticks: 3, Ingredients: []Ingredient{{Obj: "antivenom+3", Count: 1}, {Obj: "araxyte_venom_sack", Count: 3}}, Message: "You mix the potent venom into your potion.", Upgrade: true},
	// :176 — extended_antivenom+4, level 94, xp 80, ticks 3.
	{Product: "extended_antivenom+4", Level: 94, XPTenths: 800, Ticks: 3, Ingredients: []Ingredient{{Obj: "antivenom+4", Count: 1}, {Obj: "araxyte_venom_sack", Count: 4}}, Message: "You mix the potent venom into your potion.", Upgrade: true},
	// :177 — 1dosedivinecombat, level 97, xp 0.5, ticks 2.
	{Product: "1dosedivinecombat", Level: 97, XPTenths: 5, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose2combat", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 1}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :178 — 2dosedivinecombat, level 97, xp 1, ticks 2.
	{Product: "2dosedivinecombat", Level: 97, XPTenths: 10, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose2combat", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 2}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :179 — 3dosedivinecombat, level 97, xp 1.5, ticks 2.
	{Product: "3dosedivinecombat", Level: 97, XPTenths: 15, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose2combat", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 3}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :180 — 4dosedivinecombat, level 97, xp 2, ticks 2.
	{Product: "4dosedivinecombat", Level: 97, XPTenths: 20, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2combat", Count: 1}, {Obj: "prif_crystal_shard_crushed", Count: 4}}, Message: "You mix {count} pieces of crushed crystal into your potion.", Upgrade: true, Menu: "upgrade", Quest: "song_of_the_elves"},
	// :181 — 1dose4antidragon, level 98, xp 40, ticks 2.
	{Product: "1dose4antidragon", Level: 98, XPTenths: 400, Ticks: 2, Ingredients: []Ingredient{{Obj: "1dose3antidragon", Count: 1}, {Obj: "lava_shard", Count: 1}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :182 — 2dose4antidragon, level 98, xp 80, ticks 2.
	{Product: "2dose4antidragon", Level: 98, XPTenths: 800, Ticks: 2, Ingredients: []Ingredient{{Obj: "2dose3antidragon", Count: 1}, {Obj: "lava_shard", Count: 2}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :183 — 3dose4antidragon, level 98, xp 120, ticks 2.
	{Product: "3dose4antidragon", Level: 98, XPTenths: 1200, Ticks: 2, Ingredients: []Ingredient{{Obj: "3dose3antidragon", Count: 1}, {Obj: "lava_shard", Count: 3}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :184 — 4dose4antidragon, level 98, xp 160, ticks 2.
	{Product: "4dose4antidragon", Level: 98, XPTenths: 1600, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose3antidragon", Count: 1}, {Obj: "lava_shard", Count: 4}}, Message: "You mix {count} lava scale shards into your potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :185 — 4dose4antidragon, level 98, xp 180, ticks 2.
	{Product: "4dose4antidragon", Level: 98, XPTenths: 1800, Ticks: 2, Ingredients: []Ingredient{{Obj: "4dose2antidragon", Count: 1}, {Obj: "crushed_dragon_bones", Count: 1}}, Message: "You mix the crushed superior dragon bones into your antifire potion.", Upgrade: true, Quest: "dragon_slayer_ii"},
	// :186 — brutal_2dose1attack, level 4, xp 8, ticks 1.
	{Product: "brutal_2dose1attack", Level: 4, XPTenths: 80, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1attack", Count: 1}, {Obj: "brut_roe", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore:started"},
	// :187 — brutal_2dose1attack, level 4, xp 8, ticks 1.
	{Product: "brutal_2dose1attack", Level: 4, XPTenths: 80, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1attack", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore:started"},
	// :188 — brutal_2doseantipoison, level 6, xp 12, ticks 1.
	{Product: "brutal_2doseantipoison", Level: 6, XPTenths: 120, Ticks: 1, Ingredients: []Ingredient{{Obj: "2doseantipoison", Count: 1}, {Obj: "brut_roe", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :189 — brutal_2doseantipoison, level 6, xp 12, ticks 1.
	{Product: "brutal_2doseantipoison", Level: 6, XPTenths: 120, Ticks: 1, Ingredients: []Ingredient{{Obj: "2doseantipoison", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :190 — brutal_relicyms_balm2, level 9, xp 14, ticks 1.
	{Product: "brutal_relicyms_balm2", Level: 9, XPTenths: 140, Ticks: 1, Ingredients: []Ingredient{{Obj: "relicyms_balm2", Count: 1}, {Obj: "brut_roe", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :191 — brutal_relicyms_balm2, level 9, xp 14, ticks 1.
	{Product: "brutal_relicyms_balm2", Level: 9, XPTenths: 140, Ticks: 1, Ingredients: []Ingredient{{Obj: "relicyms_balm2", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :192 — brutal_2dose1strength, level 14, xp 17, ticks 1.
	{Product: "brutal_2dose1strength", Level: 14, XPTenths: 170, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1strength", Count: 1}, {Obj: "brut_roe", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :193 — brutal_2dose1strength, level 14, xp 17, ticks 1.
	{Product: "brutal_2dose1strength", Level: 14, XPTenths: 170, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1strength", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :194 — brutal_2dosestatrestore, level 24, xp 21, ticks 1.
	{Product: "brutal_2dosestatrestore", Level: 24, XPTenths: 210, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosestatrestore", Count: 1}, {Obj: "brut_roe", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :195 — brutal_2dosestatrestore, level 24, xp 21, ticks 1.
	{Product: "brutal_2dosestatrestore", Level: 24, XPTenths: 210, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosestatrestore", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :196 — brutal_2dose1energy, level 29, xp 23, ticks 1.
	{Product: "brutal_2dose1energy", Level: 29, XPTenths: 230, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1energy", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :197 — brutal_2dose1defense, level 33, xp 25, ticks 1.
	{Product: "brutal_2dose1defense", Level: 33, XPTenths: 250, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1defense", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :198 — brutal_2dose1agility, level 37, xp 27, ticks 1.
	{Product: "brutal_2dose1agility", Level: 37, XPTenths: 270, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1agility", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :199 — brutal_2dosecombat, level 40, xp 28, ticks 1.
	{Product: "brutal_2dosecombat", Level: 40, XPTenths: 280, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosecombat", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :200 — brutal_2doseprayerrestore, level 42, xp 29, ticks 1.
	{Product: "brutal_2doseprayerrestore", Level: 42, XPTenths: 290, Ticks: 1, Ingredients: []Ingredient{{Obj: "2doseprayerrestore", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :201 — brutal_2dose2attack, level 47, xp 33, ticks 1.
	{Product: "brutal_2dose2attack", Level: 47, XPTenths: 330, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2attack", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :202 — brutal_2dose2antipoison, level 51, xp 35, ticks 1.
	{Product: "brutal_2dose2antipoison", Level: 51, XPTenths: 350, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2antipoison", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :203 — brutal_2dosefisherspotion, level 53, xp 38, ticks 1.
	{Product: "brutal_2dosefisherspotion", Level: 53, XPTenths: 380, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosefisherspotion", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :204 — brutal_2dose2energy, level 56, xp 39, ticks 1.
	{Product: "brutal_2dose2energy", Level: 56, XPTenths: 390, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2energy", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :205 — brutal_2dose1hunting, level 58, xp 40, ticks 1.
	{Product: "brutal_2dose1hunting", Level: 58, XPTenths: 400, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosehunting", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :206 — brutal_2dose2strength, level 59, xp 42, ticks 1.
	{Product: "brutal_2dose2strength", Level: 59, XPTenths: 420, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2strength", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :207 — brutal_2dosemagicess, level 61, xp 43, ticks 1.
	{Product: "brutal_2dosemagicess", Level: 61, XPTenths: 430, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosemagicess", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :208 — brutal_2dose2restore, level 67, xp 48, ticks 1.
	{Product: "brutal_2dose2restore", Level: 67, XPTenths: 480, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2restore", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :209 — brutal_2dose2defense, level 71, xp 50, ticks 1.
	{Product: "brutal_2dose2defense", Level: 71, XPTenths: 500, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2defense", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :210 — brutal_antidote+2, level 74, xp 52, ticks 1.
	{Product: "brutal_antidote+2", Level: 74, XPTenths: 520, Ticks: 1, Ingredients: []Ingredient{{Obj: "antidote+2", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :211 — brutal_2dose1antidragon, level 75, xp 53, ticks 1.
	{Product: "brutal_2dose1antidragon", Level: 75, XPTenths: 530, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1antidragon", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :212 — brutal_2doserangerspotion, level 80, xp 54, ticks 1.
	{Product: "brutal_2doserangerspotion", Level: 80, XPTenths: 540, Ticks: 1, Ingredients: []Ingredient{{Obj: "2doserangerspotion", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :213 — brutal_2dose1magic, level 83, xp 57, ticks 1.
	{Product: "brutal_2dose1magic", Level: 83, XPTenths: 570, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose1magic", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :214 — brutal_2dosepotionofzamorak, level 85, xp 58, ticks 1.
	{Product: "brutal_2dosepotionofzamorak", Level: 85, XPTenths: 580, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosepotionofzamorak", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :215 — brutal_2dosestamina, level 86, xp 60, ticks 1.
	{Product: "brutal_2dosestamina", Level: 86, XPTenths: 600, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dosestamina", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :216 — brutal_2dose2antidragon, level 91, xp 61, ticks 1.
	{Product: "brutal_2dose2antidragon", Level: 91, XPTenths: 610, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose2antidragon", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :217 — brutal_2doseancientbrew, level 92, xp 63, ticks 1.
	{Product: "brutal_2doseancientbrew", Level: 92, XPTenths: 630, Ticks: 1, Ingredients: []Ingredient{{Obj: "2doseancientbrew", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :218 — brutal_2dose3antidragon, level 98, xp 70, ticks 1.
	{Product: "brutal_2dose3antidragon", Level: 98, XPTenths: 700, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose3antidragon", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
	// :219 — brutal_2dose4antidragon, level 99, xp 78, ticks 1.
	{Product: "brutal_2dose4antidragon", Level: 99, XPTenths: 780, Ticks: 1, Ingredients: []Ingredient{{Obj: "2dose4antidragon", Count: 1}, {Obj: "brut_caviar", Count: 1}}, Message: "You combine your potion with the fish eggs.", Manual: true, Unlock: "barbarian_herblore"},
}

// grindRows is the transcribed grinding table (herblore.json:223-233), in file order.
var grindRows = []GrindRow{
	// :222 — anchovies -> ii_anchovy_paste, amount [1, 1].
	{Item: "anchovies", Product: "ii_anchovy_paste", Amount: [2]int{1, 1}, Message: "You grind the anchovies into a paste."},
	// :223 — unicorn_horn -> unicorn_horn_dust, amount [1, 1].
	{Item: "unicorn_horn", Product: "unicorn_horn_dust", Amount: [2]int{1, 1}, Message: "You grind the unicorn horn to dust."},
	// :224 — chocolate_bar -> chocolate_dust, amount [1, 1].
	{Item: "chocolate_bar", Product: "chocolate_dust", Amount: [2]int{1, 1}, Message: "You grind the chocolate to dust.", AlternateTool: "knife"},
	// :225 — bird_nest_empty -> crushed_bird_nest, amount [1, 1].
	{Item: "bird_nest_empty", Product: "crushed_bird_nest", Amount: [2]int{1, 1}, Message: "You grind the bird's nest down."},
	// :226 — blue_dragon_scale -> dragon_scale_dust, amount [1, 1].
	{Item: "blue_dragon_scale", Product: "dragon_scale_dust", Amount: [2]int{1, 1}, Message: "You grind down the blue dragon scale."},
	// :227 — desert_goat_horn -> ground_desert_goat_horn, amount [1, 1].
	{Item: "desert_goat_horn", Product: "ground_desert_goat_horn", Amount: [2]int{1, 1}, Message: "You grind the goat's horn into dust."},
	// :228 — huntingbeast_sabreteeth -> huntingbeast_sabreteeth_dust, amount [1, 1].
	{Item: "huntingbeast_sabreteeth", Product: "huntingbeast_sabreteeth_dust", Amount: [2]int{1, 1}, Message: "You grind the kebbit teeth to dust."},
	// :229 — lava_scale -> lava_shard, amount [3, 6].
	{Item: "lava_scale", Product: "lava_shard", Amount: [2]int{3, 6}, Message: "You grind the lava dragon scale into {count} shards.", DiaryBonus: "wilderness:hard"},
	// :230 — dragon_bones_superior -> crushed_dragon_bones, amount [1, 1].
	{Item: "dragon_bones_superior", Product: "crushed_dragon_bones", Amount: [2]int{1, 1}, Message: "You grind down the superior dragon bones."},
	// :231 — nihil_shard -> nihil_dust, amount [1, 1].
	{Item: "nihil_shard", Product: "nihil_dust", Amount: [2]int{1, 1}, Message: "You grind the nihil shard into dust."},
	// :232 — prif_crystal_shard -> prif_crystal_shard_crushed, amount [10, 10].
	{Item: "prif_crystal_shard", Product: "prif_crystal_shard_crushed", Amount: [2]int{10, 10}, Message: "You crush your crystal shards down to a powdery form.", QuantityPrompt: "How many shards would you like to crush? (0 - {count})", PartialMessage: "You crush some of your crystal shards down to a powdery form."},
}

// Tables is the loaded Herblore data: the transcribed rows plus
// the resolved indexes Common.Herblore.js builds (index(), :40-68).
type Tables struct {
	// Herbs are the herb rows, in file order.
	Herbs []*HerbRow
	// HerbsByGrimy maps a grimy item id to its row.
	HerbsByGrimy map[int]*HerbRow
	// Recipes are the recipe rows, in file order.
	Recipes []*RecipeRow
	// RecipesByIngredient maps an ingredient item id to every
	// recipe taking it, in data order (lowest level first).
	RecipesByIngredient map[int][]*RecipeRow
	// UnfinishedByHerb maps a clean herb id to the unfinished
	// potion it makes per base id (vial of water / vial of
	// blood). Only 2-ingredient recipes with a water/blood base
	// are indexed (Common.Herblore.js index, :40-68); coconut-milk
	// unfinished potions are not.
	UnfinishedByHerb map[int]map[int]*RecipeRow
	// Grinds are the grinding rows, in file order.
	Grinds []*GrindRow
	// GrindsByItem maps a grindable item id to its row.
	GrindsByItem map[int]*GrindRow
	// MixSeqID is the "human_herbing_vial" seq id.
	MixSeqID int
	// GrindSeqID is the "human_herbing_grind" seq id.
	GrindSeqID int
	// SilverSeqID is the "ahoy_bone_dump" seq id.
	SilverSeqID int
	// PestleID is the "pestle_and_mortar" item id.
	PestleID int
	// HammerID is the "hammer" item id.
	HammerID int
	// CoconutID is the "coconut" item id.
	CoconutID int
	// CoconutHalfID is the "coconut_half" item id.
	CoconutHalfID int
	// CoconutShellID is the "coconut_shell" item id.
	CoconutShellID int
	// SilverBarID is the "silver_bar" item id.
	SilverBarID int
	// SilverDustID is the "silver_dust" item id (the
	// Ectofuntus grinder product).
	SilverDustID int
	// VialWaterID is the "vial_water" item id.
	VialWaterID int
	// VialBloodID is the "vial_blood" item id.
	VialBloodID int
	// VialCoconutMilkID is the "vial_coconut_milk" item id.
	VialCoconutMilkID int
	// VialEmptyID is the "vial_empty" item id.
	VialEmptyID int
	// GrinderLocIDs is the set of Ectofuntus grinder object
	// ids (ahoy_grinder + ahoy_grinder_loader).
	GrinderLocIDs map[int]bool
}

// IDResolver resolves gameval names to ids (the firemaking /
// cooking resolver shape).
type IDResolver interface {
	ObjID(name string) (int, bool, error)
	LocID(name string) (int, bool, error)
	SeqID(name string) (int, bool, error)
}

// cacheResolver adapts *cache.CacheDefinitions to IDResolver.
type cacheResolver struct{ defs *cache.CacheDefinitions }

func (r cacheResolver) ObjID(name string) (int, bool, error) { return r.defs.GetObjId(name) }
func (r cacheResolver) LocID(name string) (int, bool, error) { return r.defs.GetLocId(name) }
func (r cacheResolver) SeqID(name string) (int, bool, error) { return r.defs.GetSeqId(name) }

// LoadFromCache loads the tables over the loaded cache
// definitions (the firemaking/slayer LoadFromCache shape).
func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, errors.New("herblore: nil cache definitions")
	}
	return Load(cacheResolver{defs: defs})
}

// HerbFor returns the herb row for a grimy item id, or nil
// (Common.Herblore.js herbFor, :70-73).
func (t *Tables) HerbFor(grimyID int) *HerbRow {
	if t == nil {
		return nil
	}
	return t.HerbsByGrimy[grimyID]
}

// GrindFor returns the grind row for an item id, or nil
// (Common.Herblore.js grindFor, :76-79).
func (t *Tables) GrindFor(itemID int) *GrindRow {
	if t == nil {
		return nil
	}
	return t.GrindsByItem[itemID]
}

// RecipesWith returns every recipe that takes both items, in data
// order (lowest level first) (Common.Herblore.js recipesWith,
// :82-88). A same-item pair needs a row taking count >= 2.
func (t *Tables) RecipesWith(firstID, secondID int) []*RecipeRow {
	if t == nil {
		return nil
	}
	var out []*RecipeRow
	for _, row := range t.RecipesByIngredient[firstID] {
		hasSecond := false
		firstCount := 0
		for _, ing := range row.Ingredients {
			if ing.ID == secondID {
				hasSecond = true
			}
			if ing.ID == firstID {
				firstCount = ing.Count
			}
		}
		if !hasSecond {
			continue
		}
		if firstID == secondID && firstCount < 2 {
			continue
		}
		out = append(out, row)
	}
	return out
}

// RepeatMessage returns the refusal when a recipe's last ingredient
// is used again on its product, or "" (Common.Herblore.js
// repeatMessage, :90-100).
func (t *Tables) RepeatMessage(firstID, secondID int) string {
	if t == nil {
		return ""
	}
	for _, pair := range [][2]int{{firstID, secondID}, {secondID, firstID}} {
		ingredientID, productID := pair[0], pair[1]
		for _, row := range t.RecipesByIngredient[ingredientID] {
			if row.ProductID != productID || row.RepeatMessage == "" {
				continue
			}
			if len(row.Ingredients) == 0 {
				continue
			}
			if row.Ingredients[len(row.Ingredients)-1].ID == ingredientID {
				return row.RepeatMessage
			}
		}
	}
	return ""
}

// Load resolves every transcribed gameval through r and returns
// the tables, failing closed with every missing name listed (the
// firemaking/slayer resolver shape).
func Load(r IDResolver) (*Tables, error) {
	if r == nil {
		return nil, errors.New("herblore: nil id resolver")
	}
	var missing []string
	resolveObj := func(name string) int {
		id, ok, err := r.ObjID(name)
		if err != nil {
			missing = append(missing, "obj "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "obj "+name+": unknown gameval")
			return 0
		}
		return id
	}
	resolveLoc := func(name string) int {
		id, ok, err := r.LocID(name)
		if err != nil {
			missing = append(missing, "loc "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "loc "+name+": unknown gameval")
			return 0
		}
		return id
	}
	resolveSeq := func(name string) int {
		id, ok, err := r.SeqID(name)
		if err != nil {
			missing = append(missing, "seq "+name+": "+err.Error())
			return 0
		}
		if !ok {
			missing = append(missing, "seq "+name+": unknown gameval")
			return 0
		}
		return id
	}
	t := &Tables{
		HerbsByGrimy:        make(map[int]*HerbRow, len(herbRows)),
		RecipesByIngredient: make(map[int][]*RecipeRow),
		UnfinishedByHerb:    make(map[int]map[int]*RecipeRow),
		GrindsByItem:        make(map[int]*GrindRow, len(grindRows)),
		GrinderLocIDs:       make(map[int]bool, 2),
	}
	for i := range herbRows {
		row := herbRows[i]
		row.GrimyID = resolveObj(row.Grimy)
		row.CleanID = resolveObj(row.Clean)
		t.Herbs = append(t.Herbs, &row)
		if row.GrimyID != 0 {
			t.HerbsByGrimy[row.GrimyID] = &row
		}
	}
	for i := range recipeRows {
		row := recipeRows[i]
		row.ProductID = resolveObj(row.Product)
		for j := range row.Ingredients {
			row.Ingredients[j].ID = resolveObj(row.Ingredients[j].Obj)
		}
		for j := range row.Returns {
			row.Returns[j].ID = resolveObj(row.Returns[j].Obj)
		}
		t.Recipes = append(t.Recipes, &row)
		for _, ing := range row.Ingredients {
			if ing.ID != 0 {
				t.RecipesByIngredient[ing.ID] = append(t.RecipesByIngredient[ing.ID], &row)
			}
		}
	}
	for i := range grindRows {
		row := grindRows[i]
		row.ItemID = resolveObj(row.Item)
		row.ProductID = resolveObj(row.Product)
		if row.AlternateTool != "" {
			row.AlternateToolID = resolveObj(row.AlternateTool)
		}
		t.Grinds = append(t.Grinds, &row)
		if row.ItemID != 0 {
			t.GrindsByItem[row.ItemID] = &row
		}
	}
	t.MixSeqID = resolveSeq("human_herbing_vial")
	t.GrindSeqID = resolveSeq("human_herbing_grind")
	t.SilverSeqID = resolveSeq("ahoy_bone_dump")
	t.PestleID = resolveObj("pestle_and_mortar")
	t.HammerID = resolveObj("hammer")
	t.CoconutID = resolveObj("coconut")
	t.CoconutHalfID = resolveObj("coconut_half")
	t.CoconutShellID = resolveObj("coconut_shell")
	t.SilverBarID = resolveObj("silver_bar")
	t.SilverDustID = resolveObj("silver_dust")
	t.VialWaterID = resolveObj("vial_water")
	t.VialBloodID = resolveObj("vial_blood")
	t.VialCoconutMilkID = resolveObj("vial_coconut_milk")
	t.VialEmptyID = resolveObj("vial_empty")
	// The grinder locs resolve by the cache's own names
	// (ahoy_grinder / ahoy_grinder_loader — TS's generated
	// ObjectIdentifiers BONE_GRINDER / LOADER, 16650 / 16654).
	if id := resolveLoc("ahoy_grinder"); id != 0 {
		t.GrinderLocIDs[id] = true
	}
	if id := resolveLoc("ahoy_grinder_loader"); id != 0 {
		t.GrinderLocIDs[id] = true
	}
	// Unfinished-by-herb index (Common.Herblore.js index, :40-68):
	// 2-ingredient recipes with a water/blood base; the last
	// row wins per (herb, base), as TS's Map.set does.
	bases := map[int]bool{t.VialWaterID: true, t.VialBloodID: true}
	for _, row := range t.Recipes {
		if len(row.Ingredients) != 2 {
			continue
		}
		var base, herb *Ingredient
		for j := range row.Ingredients {
			ing := &row.Ingredients[j]
			if bases[ing.ID] {
				base = ing
			} else {
				herb = ing
			}
		}
		if base == nil || herb == nil {
			continue
		}
		if t.UnfinishedByHerb[herb.ID] == nil {
			t.UnfinishedByHerb[herb.ID] = make(map[int]*RecipeRow)
		}
		t.UnfinishedByHerb[herb.ID][base.ID] = row
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("herblore: missing gamevals: %v", missing)
	}
	return t, nil
}
