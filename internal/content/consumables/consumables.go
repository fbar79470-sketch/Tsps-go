// Package consumables is the Go port of the Food and
// Potions entry plugins and the shared modules they stand
// on (TSPS commit bfd81e3):
//
//   - plugins/items/Food.plugin.js (424 lines) +
//     plugins/items/data/food.json (248 foods, transcribed
//     by gen_food.go into fooddata.go).
//   - plugins/items/Potions.plugin.js (2,440 lines) +
//     plugins/items/data/potion-drink-lines.json (44 lines,
//     transcribed by gen_potion_ids.go into drinklines.go;
//     dose-chain item ids generated into potionids.go).
//   - plugins/items/ConsumableEffects.js (90 lines): the
//     shared boost/lower/restore/cure/run-energy primitives
//     (effects.go).
//   - plugins/items/BlightedItems.js (37 lines): the
//     blighted name predicate and allowed-places rule the
//     food/potion refusals call (effects.go).
//
// DragonfireProtection and the Dragons combat method live
// in their own packages (internal/content/dragonfire,
// internal/content/dragons), as TS keeps them in separate
// modules; the Potions plugin initialises the dragonfire
// library at Register, as TS does.
//
// File split:
//
//   - consumables.go (this file): the shared state, the two
//     plugin values, the cache tables (LoadFromCache /
//     SetTables), and the presentation helpers.
//   - effects.go: ConsumableEffects primitives + blighted
//     predicates.
//   - events.go: the custom-event payloads.
//   - foodtypes.go / fooddata.go / gen_food.go: the food
//     table and its generator.
//   - food.go: eating.
//   - potions.go: the potion registry types, the drink
//     flow, pour/divide/combine, empty vessel, the
//     health-orb cure, and the share/register seams.
//   - potionreg.go: every registration, transcribed.
//   - potioneffects.go: the named specials and every timed
//     processor (stamina, divine, overload, menaphite,
//     prayer regeneration, prayer enhance, boost decay with
//     Preserve, offline pause/resume).
//   - potionids.go / drinklines.go / gen_potion_ids.go:
//     the generated id/name tables and drink lines.
//
// State lives in one *state behind the two registered
// plugin values — NO package-level mutable maps beyond the
// generated tables (the Phase 21 race fix). The clock and
// the random source are injectable for tests; TS reads
// Date.now() and Math.random directly.
package consumables

//go:generate go run gen_food.go
//go:generate go run gen_potion_ids.go

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// spamChatType is ChatType.SPAM (105): the filterable
// channel drink lines, dose lines and pour lines ride
// (the prayer cluster's spamChatType precedent).
const spamChatType = 105

// Tables is everything the consumables resolve from the
// rev-242 cache at load: the food name index, the potion
// registry, the dose families, and the ids the drink flow
// reads by gameval name. cmd/server installs it before hub
// Load (installConsumablesTables); without it (NoCache
// mode, unit tests that do not install) every handler
// degrades to a no-op, as TS without CacheDefinitions
// would find no food and no potion.
type Tables struct {
	// Food index (Food.plugin.js FOODS_BY_NAME /
	// FOODS_BY_ID / idsByName).
	foodsByName map[string]foodRef
	foodsByID   map[int]foodRef
	idsByName   map[string][]int
	// nameByID is the cache name of every scanned id
	// (food names, leaves, potion ids): TS itemName.
	nameByID map[int]string
	// actionsByID is the inventory actions of every
	// scanned id (definition.inventoryActions).
	actionsByID map[int][]string
	// notedByID marks bank notes among the scanned ids.
	notedByID map[int]bool

	// Potion registry (Potions.plugin.js POTION_BY_ITEM_ID
	// / REGISTERED_POTIONS).
	potionByID map[int]*potionEntry
	potions    []*potionDef

	// doseFamilies maps an item id to its dose family
	// (cache dose enum 5583, or the registered-chain
	// fallback).
	doseFamilies map[int]*doseFamily
	// emptyableVials are the filled vials that empty to a
	// vial without a dose enum (vial_water,
	// vial_coconut_milk, vial_blood); vialEmptyID is
	// vial_empty.
	emptyableVials map[int]bool
	vialEmptyID    int
	// prayerRegenVarbit is prayer_regeneration_potion_timer
	// (-1 when the cache lacks it: no timer sends).
	prayerRegenVarbit int
	// orbComponents are the health-orb cure buttons
	// (orbs:healthbutton, orbs_osm:healthbutton).
	orbComponents []int
	// pvpWorld is the world definition's global "pvp" tag
	// (BlightedItems allowsBlightedItems).
	pvpWorld bool
}

// foodRef is one FOODS_BY_NAME/FOODS_BY_ID value: the food
// and which bite the name/id is (0 for the first).
type foodRef struct {
	food *foodRow
	bite int
}

// doseFamily is one potion family's vessels by dose:
// byDose[0] is the empty vessel. Key identifies the family
// (the dose enum id, or the registered chain) so two
// families never pour into each other.
type doseFamily struct {
	key    string
	byDose [5]int
	doses  int
	max    int
}

// state is the plugins' shared runtime state: the TS
// module-level state of Food.plugin.js and
// Potions.plugin.js as struct fields.
type state struct {
	foodAPI    *plugins.Api
	potionsAPI *plugins.Api
	tables     *Tables

	now  func() int64 // wall-clock ms (Date.now)
	rand func() float64

	// pendingSecondHeals: each player's pending hunter-meat
	// second heal token; a newer meat replaces it
	// (Food.plugin.js pendingSecondHeals WeakMap).
	pendingSecondHeals map[*game.Player]*secondHealToken
	// pendingShocks: divine shocks queued this tick and
	// not landed yet (Potions.plugin.js PENDING_SHOCKS).
	pendingShocks map[*game.Player]shockState
	// kegSwayKeys: the per-player keg-sway reset task key
	// (Potions.plugin.js KEG_SWAY_KEYS).
	kegSwayKeys map[*game.Player]*kegSwayKey

	// tokenSeq numbers second-heal tokens.
	tokenSeq int64
}

// secondHealToken identifies one pending second heal.
// It carries a sequence number: pointers to distinct
// zero-size structs may compare equal in Go, which would
// defeat the replacement check (TS uses a fresh object).
type secondHealToken struct{ seq int64 }

type shockState struct {
	cycle  int64
	damage int
}

// kegSwayKey is a player's keg-sway task key; it carries
// the player so two players' keys never alias.
type kegSwayKey struct{ player *game.Player }

func newState() *state {
	return &state{
		now:                func() int64 { return time.Now().UnixMilli() },
		rand:               rand.Float64,
		pendingSecondHeals: map[*game.Player]*secondHealToken{},
		pendingShocks:      map[*game.Player]shockState{},
		kegSwayKeys:        map[*game.Player]*kegSwayKey{},
	}
}

var shared = newState()

// FoodPlugin is the registered Food plugin value.
var FoodPlugin = shared.foodPlugin()

// PotionsPlugin is the registered Potions plugin value.
var PotionsPlugin = shared.potionsPlugin()

func init() {
	plugins.Register(FoodPlugin)
	plugins.Register(PotionsPlugin)
}

// IsFoodItem reports whether an item id is food
// (Food.plugin.js isFoodItem), for Castle Wars entry.
func IsFoodItem(player *game.Player, itemID int) bool {
	return shared.IsFoodItem(player, itemID)
}

// SetTables installs the cache tables on the registered
// plugins. cmd/server calls it before hub Load.
func SetTables(tables *Tables) {
	shared.tables = tables
}

// LoadFromCache builds the consumables tables from the
// loaded cache definitions: the food name index (a scan
// of every item, notes and placeholders excluded, as
// Food.plugin.js idsFor), the potion registry, the dose
// families (cache enum 5583), and the gameval ids the
// drink flow reads. pvpWorld is the world definition's
// global "pvp" tag (WorldDefinition.hasGlobalWorldTag).
// A nil cache fails: a cache whose names do not resolve
// is a config error, not a degradation.
func LoadFromCache(defs *cache.CacheDefinitions, pvpWorld bool) (*Tables, error) {
	if defs == nil {
		return nil, fmt.Errorf("consumables: nil cache definitions")
	}
	tables := &Tables{
		foodsByName:       map[string]foodRef{},
		foodsByID:         map[int]foodRef{},
		idsByName:         map[string][]int{},
		nameByID:          map[int]string{},
		actionsByID:       map[int][]string{},
		notedByID:         map[int]bool{},
		potionByID:        map[int]*potionEntry{},
		doseFamilies:      map[int]*doseFamily{},
		emptyableVials:    map[int]bool{},
		prayerRegenVarbit: -1,
		pvpWorld:          pvpWorld,
	}

	// The food name index (Food.plugin.js:40-50): itemId
	// foods key by id; the rest by each bite name (or the
	// food name).
	wanted := map[string]bool{}
	for i := range foodRows {
		food := &foodRows[i]
		if food.ItemID != 0 {
			tables.foodsByID[food.ItemID] = foodRef{food: food, bite: 0}
			continue
		}
		names := food.Bites
		if len(names) == 0 {
			names = []string{food.Name}
		}
		for bite, name := range names {
			tables.foodsByName[name] = foodRef{food: food, bite: bite}
		}
	}
	for name := range tables.foodsByName {
		wanted[name] = true
	}
	for i := range foodRows {
		if foodRows[i].Leaves != "" {
			wanted[foodRows[i].Leaves] = true
		}
	}

	// idsFor's scan (Food.plugin.js:81-96): every item id
	// whose cache name is wanted, lowest first; notes and
	// placeholders have no name (itemName).
	count := defs.GetCounts().Items
	for id := 0; id < count; id++ {
		def := defs.GetItem(id)
		if def == nil || def.NoteTemplate >= 0 || def.PlaceholderTemplate >= 0 {
			continue
		}
		if !wanted[def.Name] {
			continue
		}
		tables.idsByName[def.Name] = append(tables.idsByName[def.Name], id)
		tables.recordItem(defs, id, def)
	}
	// The itemId foods' own definitions (their names gate
	// the exact-id match, and their actions gate the eat).
	for id := range tables.foodsByID {
		if def := defs.GetItem(id); def != nil {
			tables.recordItem(defs, id, def)
		}
	}

	// The potion registry (potionreg.go).
	shared.registerAllPotions(tables)
	for id := range tables.potionByID {
		if def := defs.GetItem(id); def != nil {
			tables.recordItem(defs, id, def)
		}
	}
	// The empty vessels and the prayer-bonus items the
	// drink flow reads by id.
	for _, key := range []string{"VIAL", "BEER_GLASS", "BEER_GLASS_4", "COCKTAIL_GLASS", "EMPTY_CUP", "EMPTY_CUP_3", "PORCELAIN_CUP_2", "PORCELAIN_CUP_3", "HOLY_WRENCH", "RING_OF_THE_GODS_I_", "RING_OF_THE_GODS_I__2", "RING_OF_THE_GODS_I__3", "RING_OF_THE_GODS_I__4", "RING_OF_THE_GODS_I__5", "RING_OF_THE_GODS_I__6"} {
		if id, ok := potionItemIDs[key]; ok {
			if def := defs.GetItem(id); def != nil {
				tables.recordItem(defs, id, def)
			}
		}
	}

	if err := tables.loadDoseFamilies(defs); err != nil {
		return nil, err
	}

	// The emptyable filled vials (Potions.plugin.js
	// EMPTYABLE_VIALS + vial_empty).
	for _, name := range []string{"vial_water", "vial_coconut_milk", "vial_blood"} {
		if id, ok, err := defs.GetObjId(name); err != nil {
			return nil, fmt.Errorf("consumables: resolving obj %q: %w", name, err)
		} else if ok {
			tables.emptyableVials[id] = true
		}
	}
	if id, ok, err := defs.GetObjId("vial_empty"); err != nil {
		return nil, fmt.Errorf("consumables: resolving obj %q: %w", "vial_empty", err)
	} else if ok {
		tables.vialEmptyID = id
	}

	// The prayer-regeneration timer varbit and the
	// health-orb cure buttons, by gameval name; ones this
	// cache lacks are left out (TS componentIds /
	// getVarbitId guards).
	if id, ok, err := defs.GetVarbitId("prayer_regeneration_potion_timer"); err != nil {
		return nil, fmt.Errorf("consumables: resolving varbit %q: %w", "prayer_regeneration_potion_timer", err)
	} else if ok {
		tables.prayerRegenVarbit = id
	}
	for _, name := range []string{"orbs:healthbutton", "orbs_osm:healthbutton"} {
		if id, ok, err := defs.GetComponentId(name); err != nil {
			return nil, fmt.Errorf("consumables: resolving component %q: %w", name, err)
		} else if ok {
			tables.orbComponents = append(tables.orbComponents, id)
		}
	}
	return tables, nil
}

// recordItem stores one definition's name, actions and
// noted state for the runtime reads.
func (t *Tables) recordItem(defs *cache.CacheDefinitions, id int, def *cache.ObjType) {
	t.nameByID[id] = def.Name
	actions := make([]string, 5)
	copy(actions, def.InventoryActions)
	t.actionsByID[id] = actions
	t.notedByID[id] = def.NoteTemplate >= 0
}

// loadDoseFamilies builds the dose families: the cache's
// dose enum 5583 (every potion, mix and unfinished potion
// to its dose enum; 0 = the empty vial, 1-4 doses), with
// the registered-chain fallback for drinks the enum lacks
// (Guthix rest, the CoX gourds) — Potions.plugin.js
// doseFamily.
func (t *Tables) loadDoseFamilies(defs *cache.CacheDefinitions) error {
	enumValues, err := defs.GetEnumValues(potionDoseEnum)
	if err != nil {
		return fmt.Errorf("consumables: reading dose enum %d: %w", potionDoseEnum, err)
	}
	byEnum := map[int][5]int{}
	for itemID, raw := range enumValues {
		enumID, ok := cache.ParamInt(enumValues, itemID)
		_ = raw
		if !ok {
			continue
		}
		byDose, seen := byEnum[enumID]
		if !seen {
			values, err := defs.GetEnumValues(enumID)
			if err != nil {
				return fmt.Errorf("consumables: reading dose family enum %d: %w", enumID, err)
			}
			for dose := 0; dose <= 4; dose++ {
				if id, ok := cache.ParamInt(values, dose); ok {
					byDose[dose] = id
				} else {
					byDose[dose] = -1
				}
			}
			byEnum[enumID] = byDose
		}
		doses := -1
		max := 0
		for dose := 0; dose <= 4; dose++ {
			if byDose[dose] == itemID {
				doses = dose
			}
			if dose >= 1 && byDose[dose] > 0 {
				max++
			}
		}
		t.doseFamilies[itemID] = &doseFamily{
			key:    fmt.Sprintf("enum:%d", enumID),
			byDose: byDose,
			doses:  doses,
			max:    max,
		}
	}
	// The registered-chain fallback: a 4-dose chain with a
	// real empty vessel (doseFamily's second branch).
	for _, entry := range t.potionByID {
		if _, ok := t.doseFamilies[entry.itemID]; ok {
			continue
		}
		if entry.potion.emptyItemID <= 0 || len(entry.chain) != 4 {
			continue
		}
		var byDose [5]int
		byDose[0] = entry.potion.emptyItemID
		for i, id := range entry.chain {
			byDose[4-i] = id
		}
		t.doseFamilies[entry.itemID] = &doseFamily{
			// TS keys the fallback family by the chain
			// itself: two chains of one potion never pour
			// into each other.
			key:    fmt.Sprintf("chain:%d", entry.chain[0]),
			byDose: byDose,
			doses:  entry.doses,
			max:    4,
		}
	}
	return nil
}

// potionDoseEnum is POTION_DOSE_ENUM (cache enum 5583).
const potionDoseEnum = 5583

// ---- plugin values ----

// foodPlugin builds the Food plugin value: name and
// description verbatim (Food.plugin.js module.exports),
// attach-only register.
func (s *state) foodPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Food",
		Description: "Eating: heals, boosts, drains and cures from data/food.json, with eat delays, multi-bite foods, combo foods and the food-eaten counter.",
		Register:    s.registerFood,
	}
}

// potionsPlugin builds the Potions plugin value: name and
// description verbatim (Potions.plugin.js module.exports),
// attach-only register.
func (s *state) potionsPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Potions",
		Description: "Handles drinking potions: dose items, stat boosts and drains, antidotes, restores, stamina, anti-fire and other effects, and their timers.",
		Register:    s.registerPotions,
	}
}

// registerFood wires the Food plugin (Food.plugin.js
// register): the food-eaten attribute, the login counter
// send, and the eat item action.
func (s *state) registerFood(api *plugins.Api) {
	if api == nil {
		return
	}
	s.foodAPI = api
	api.PersistAttribute(foodEatenAttribute)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			s.sendFoodEaten(event.Player)
		}
	})
	api.OnItemAction(s.eat)
}

// registerPotions wires the Potions plugin
// (Potions.plugin.js register), in TS attach order.
func (s *state) registerPotions(api *plugins.Api) {
	if api == nil {
		return
	}
	s.potionsAPI = api
	api.RegisterRunEnergyDrainModifier(s.staminaDrainModifier)
	api.RegisterRunEnergyStatusModifier(s.staminaStatus)
	api.OnCustomEvent("potions:apply-stamina", s.applyStaminaEvent)
	api.OnCustomEvent("potions:dose-family", s.answerDoseFamily)
	api.OnCustomEvent("potions:register-copy", s.registerCopyEvent)
	api.OnCustomEvent("potions:register", s.registerContentPotionEvent)
	api.OnCustomEvent("potions:share", s.sharePotionEvent)
	api.OnCustomEvent("prayer:activated", s.notePreserveActivated)
	api.OnCustomEvent(game.RestoreTimerSentEventName, s.sendBoostDrainTimer)
	dragonfire.Init(api)
	for _, key := range persistedAttributes {
		api.PersistAttribute(key)
	}
	api.PersistAttribute(attrPrayerRegenState, nil)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.pauseTimedEffects(event.Player)
			s.cancelKegSway(event.Player)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			s.resumeTimedEffects(event.Player)
			s.resumePrayerRegenerationTimer(event.Player)
		}
	})
	// "player:died" reaches every death; OnPlayerDeath
	// stops at the first handler.
	api.OnCustomEvent(game.PlayerDiedEventName, s.clearPrayerRegenerationEvent)
	api.OnCustomEvent(game.PlayerDiedEventName, s.clearDivineOnDeathEvent)
	api.OnItemOnItem(s.pourPotion, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnItemAction(s.drinkFromLaterOp)
	api.OnItemAction(s.emptyVessel)
	api.OnItemFirstAction(func(event *plugins.PluginItemActionEvent) bool {
		if event == nil {
			return false
		}
		return s.handlePotionDrink(event.Player, event.ItemID, event.Slot)
	})
	if s.tables != nil && len(s.tables.orbComponents) > 0 {
		api.OnInterfaceActionButton(s.tables.orbComponents, func(event *plugins.InterfaceActionClickEvent) bool {
			if event != nil {
				s.cureFromHealthOrb(event.Player)
			}
			return true
		})
	}
	api.OnCustomEvent("skills:current-level-changed", s.noteDivineDrain)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event == nil || event.Player == nil || event.Player.IsPlayerBot() {
			return
		}
		player := event.Player
		s.processStamina(player)
		s.processDivine(player)
		s.processOverload(player)
		s.processMenaphite(player)
		s.processPrayerRegeneration(player)
		s.processPrayerEnhance(player)
		s.processBoostDecay(player)
		dragonfire.Process(player)
	})
	if s.tables != nil {
		if logger := api.Core().Logger(); logger != nil {
			logger.Printf("[plugins] Potions: registered potionEntries=%d potionGroups=%d", len(s.tables.potionByID), len(s.tables.potions))
		}
	}
}

// ---- shared helpers ----

// emit fires a custom event through the Potions api (the
// Food api reaches the same hub; TS emits through each
// plugin's own api to the same PluginManager).
func (s *state) emit(name string, payload any) {
	if s.potionsAPI != nil {
		s.potionsAPI.EmitCustomEvent(name, payload)
		return
	}
	if s.foodAPI != nil {
		s.foodAPI.EmitCustomEvent(name, payload)
	}
}

// cycle reads the world process cycle (World.getProcessCycle).
func (s *state) cycle() int64 {
	if s.potionsAPI != nil && s.potionsAPI.Core() != nil {
		return s.potionsAPI.Core().Cycle()
	}
	if s.foodAPI != nil && s.foodAPI.Core() != nil {
		return s.foodAPI.Core().Cycle()
	}
	return 0
}

// taskManager resolves the world's TaskManager lazily (the
// cooking.go precedent: the hub installs it after Load).
func (s *state) taskManager() *game.TaskManager {
	if s.potionsAPI != nil {
		if tm := s.potionsAPI.GetTaskManager(); tm != nil {
			return tm
		}
	}
	if s.foodAPI != nil {
		return s.foodAPI.GetTaskManager()
	}
	return nil
}

// itemName is TS itemName: an item's cache name, or "" for
// a note, a placeholder or no item. The tables carry the
// scanned names; the player's definition source answers
// for anything else.
func (s *state) itemName(player *game.Player, itemID int) string {
	if s.tables != nil {
		if name, ok := s.tables.nameByID[itemID]; ok {
			return name
		}
	}
	if player != nil {
		if defs := player.ItemDefinitions(); defs != nil && defs.IsNoted(itemID) {
			return ""
		}
		return player.ItemName(itemID)
	}
	return ""
}

// inventoryAction is definition.inventoryActions[clickType-1]
// ("" when the click names no action).
func (s *state) inventoryAction(player *game.Player, itemID, clickType int) string {
	var actions []string
	if s.tables != nil {
		actions = s.tables.actionsByID[itemID]
	}
	if len(actions) == 0 && player != nil {
		if source, ok := player.ItemDefinitions().(game.ItemActionSource); ok && source != nil {
			actions = source.InventoryActions(itemID)
		}
	}
	index := clickType - 1
	if index < 0 || index >= len(actions) {
		return ""
	}
	return actions[index]
}

// isNoted reports whether the item is a bank note
// (ItemDefinition.isNoted).
func (s *state) isNoted(player *game.Player, itemID int) bool {
	if s.tables != nil {
		if noted, ok := s.tables.notedByID[itemID]; ok {
			return noted
		}
	}
	if player != nil {
		if defs := player.ItemDefinitions(); defs != nil {
			return defs.IsNoted(itemID)
		}
	}
	return false
}

// wilderness reads the area manager's Wilderness (the
// teleblock.go precedent; nil fails closed).
func (s *state) wilderness() *game.Wilderness {
	api := s.potionsAPI
	if api == nil {
		api = s.foodAPI
	}
	if api == nil {
		return nil
	}
	manager, ok := api.GetAreaManager().(*game.AreaManager)
	if !ok || manager == nil {
		return nil
	}
	return manager.Wilderness()
}

// spam sends a spam-filtered line (sendTypedMessage SPAM).
func spam(player *game.Player, text string) {
	if player != nil {
		player.SendTypedMessage(spamChatType, text, "")
	}
}

// sendInterfaceRemoval closes the player's interfaces
// (PacketSender.sendInterfaceRemoval).
func sendInterfaceRemoval(player *game.Player) {
	if player == nil {
		return
	}
	if sender, ok := player.Session.(interface{ SendInterfaceRemoval() }); ok {
		sender.SendInterfaceRemoval()
	}
}

// sendClientScript runs a client script with integer args.
func sendClientScript(player *game.Player, scriptID int, args ...int) {
	if player == nil {
		return
	}
	sender, ok := player.Session.(interface {
		SendClientScript(scriptID int, args ...game.ClientScriptArg)
	})
	if !ok {
		return
	}
	converted := make([]game.ClientScriptArg, len(args))
	for i, arg := range args {
		converted[i] = game.ClientScriptInt(arg)
	}
	sender.SendClientScript(scriptID, converted...)
}

// getVarbit reads a varbit through the session (0 when the
// session offers no reader).
func getVarbit(player *game.Player, id int) int {
	if player == nil {
		return 0
	}
	if reader, ok := player.Session.(interface{ GetVarbit(id int) int }); ok {
		return reader.GetVarbit(id)
	}
	return 0
}

// sendSound sends one sound effect (PacketSender.sendSound
// with loop 1, delay 0: the pour sound's form).
func sendSound(player *game.Player, soundID int) {
	if player == nil {
		return
	}
	if sender, ok := player.Session.(interface {
		SendSoundEffect(soundID, loopType, delay, volume int)
	}); ok {
		sender.SendSoundEffect(soundID, 1, 0, 1)
	}
}

// sendCameraShake sends a camera shake
// (PacketSender.sendCameraShake).
func sendCameraShake(player *game.Player, slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	if player == nil {
		return
	}
	if sender, ok := player.Session.(interface {
		SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	}); ok {
		sender.SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency)
	}
}

// sendCameraReset resets the camera (PacketSender.
// sendCameraReset).
func sendCameraReset(player *game.Player) {
	if player == nil {
		return
	}
	if sender, ok := player.Session.(interface{ SendCameraReset() }); ok {
		sender.SendCameraReset()
	}
}

// replaceItem writes item into the slot keeping meta, the
// Go form of setItem(slot, new Item(id, 1, meta)) /
// setItem(slot, new Item(-1, 0, meta)) for an emptied slot.
func replaceItem(player *game.Player, slot, itemID int, meta map[string]json.RawMessage) {
	amount := 1
	if itemID < 0 {
		amount = 0
	}
	player.Inventory().SetItem(slot, game.NewItemWithMeta(itemID, amount, meta))
}

// attrInt reads a JSON-shaped number tolerantly: persisted
// ints round-trip as float64.
func attrInt(value any) (int64, bool) {
	switch n := value.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return int64(n), true
	case float32:
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	}
	return 0, false
}

// attrFloat reads a JSON-shaped number as a float.
func attrFloat(value any) (float64, bool) {
	switch n := value.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case float32:
		return float64(n), true
	}
	return 0, false
}

// attrMap reads a JSON-shaped object attribute.
func attrMap(player *game.Player, key string) map[string]any {
	if player == nil {
		return nil
	}
	if value, ok := player.GetAttribute(key).(map[string]any); ok {
		return value
	}
	return nil
}

// sortedKeys returns a map's keys sorted (deterministic
// iteration where TS object order is unobservable).
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// lowerFirst lowercases a cache name for messages
// (itemName(...).toLowerCase()).
func lowerFirst(name string) string {
	return strings.ToLower(name)
}

// clampInt clamps value to [min, max] (TS clamp).
func clampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
