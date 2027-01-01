package smallbatch

// Phase 200: engine/persistence/tool batch (15 entries,
// 670 -> 685/685) + gap fixes. This file: Elemental Spells,
// Autosave, JsonPlayerPersistence, SqlitePlayerPersistence,
// IndexedDbPlayerPersistence, NpcSpawns, ItemDefinitionLoader,
// DefinitionArchives. Tools in batch200_tools.go
// (CacheEditorCatalog, CacheEditorAuthoring, EditModeApi,
// ProceduralRegionStream). ArceuusQuestLock + Reanimation
// split out in internal/content/arceuus; StressTestBots in
// internal/content/playerbots. Behaviour reimplemented from
// upstream; ids/data transcribed, nothing copied verbatim.
//
// Gap fixes: SqlitePlayerPersistence answers
// save-history:list/-restore (SaveHistory asked since Phase
// 198); Elemental Spells emits elemental-spells:element/
// -weakness (content modified a query nobody ran for the
// weakness calc) and rides the new combat:magic-max-hit /
// combat:magic-attack-roll engine emits (Zorya's tome
// listened, nobody emitted); ItemDefinitionLoader and
// DefinitionArchives add their missing login dataset sends.
//
// Named gaps: backend choice and autosave scheduling stay
// engine-owned (server flag / saveCoordinator), so disabling
// a persistence entry does not switch or stop saving;
// IndexedDB has no sync bridge in the Go host; custom-model
// pipeline and sampled-animation packets absent. None
// live/phone-verified.

import (
	"fmt"
	"os"
	"sort"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/upstreamdelta"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- Elemental Spells -------------------------------------------------
//
// Family scaling, matching amulet, fragments and weakness
// (combat/elementalspells/{Common,Base,Weakness,Fragments}).
// The second-spell machinery (Shadowflame/Twinflame) already
// lives with those weapons (batch191/upstreamdelta).

type elementalSpell200 struct {
	element int // 1 wind, 2 water, 3 earth, 4 fire
	family  string
	level   int
	maxHit  int
}

// elementalSpells200 by spell id: strike/bolt/blast/wave/
// surge rows transcribed from the standard spell table.
var elementalSpells200 = map[int]elementalSpell200{
	1152:  {1, "STRIKE", 1, 2},
	1154:  {2, "STRIKE", 5, 4},
	1156:  {3, "STRIKE", 9, 6},
	1158:  {4, "STRIKE", 13, 8},
	1160:  {1, "BOLT", 17, 9},
	1163:  {2, "BOLT", 23, 10},
	1166:  {3, "BOLT", 29, 11},
	1169:  {4, "BOLT", 35, 12},
	1172:  {1, "BLAST", 41, 13},
	1175:  {2, "BLAST", 47, 14},
	1177:  {3, "BLAST", 53, 15},
	1181:  {4, "BLAST", 59, 16},
	1183:  {1, "WAVE", 62, 17},
	1185:  {2, "WAVE", 65, 18},
	1188:  {3, "WAVE", 70, 19},
	1189:  {4, "WAVE", 75, 20},
	21876: {1, "SURGE", 81, 21},
	21877: {2, "SURGE", 85, 22},
	21878: {3, "SURGE", 90, 23},
	21879: {4, "SURGE", 95, 24},
}

// elementalAmulets200: AMULET_OF_AIR/WATER/EARTH/FIRE and
// ELEMENTAL_AMULET ids (ItemIdentifiers).
var elementalAmulets200 = map[int]int{
	1: 34407, 2: 34413, 3: 34419, 4: 34425,
}

const (
	elementalAmuletID200 = 34428
	fragmentsAttr200     = "elemental-spells:fragments"
	fragmentBonus200     = 2
	amuletBonus200       = 2
	elementalPlugin200   = "Elemental Spells"
)

var elementalFragments200 = []struct {
	name    string
	element int
}{
	{"Fragment of whispering wind", 1},
	{"Fragment of deep water", 2},
	{"Fragment of living earth", 3},
	{"Fragment of burning fire", 4},
}

// familyMaximum200 is Common.familyMaximum: the best max hit
// in the family the caster's Magic level has learned.
func familyMaximum200(family string, level int) int {
	best := 0
	lowestLevel, lowestMax := 1<<30, 0
	for _, row := range elementalSpells200 {
		if row.family != family {
			continue
		}
		if row.level <= level && row.maxHit > best {
			best = row.maxHit
		}
		if row.level < lowestLevel {
			lowestLevel, lowestMax = row.level, row.maxHit
		}
	}
	if best == 0 {
		return lowestMax
	}
	return best
}

// elementOf200 is Common.element: the spell's element,
// through the elemental-spells:element query content may
// rewrite.
func elementOf200(attacker *game.Mobile, spell game.CombatSpell) int {
	element := 0
	if spell != nil {
		if row, ok := elementalSpells200[spell.SpellID()]; ok {
			element = row.element
		}
	}
	request := &upstreamdelta.Batch4AElementalElementRequest{
		Attacker: attacker, Spell: spell, Element: element,
	}
	instance.emit(elementalPlugin200, "elemental-spells:element", request)
	if request.Element >= 1 && request.Element <= 4 {
		return request.Element
	}
	return 0
}

// weaknessPercent200 is Common.weakness: the target NPC's
// elemental weakness percent against the spell's element,
// through the elemental-spells:weakness query.
func weaknessPercent200(attacker, target *game.Mobile, spell game.CombatSpell) int {
	if target == nil || target.AsNPC() == nil {
		return 0
	}
	element := elementOf200(attacker, spell)
	if element == 0 {
		return 0
	}
	var weakness *upstreamdelta.Batch4AWeakness
	if def, ok := target.AsNPC().Definition().(interface {
		ElementalWeakness() (definition.ElementalWeakness, bool)
	}); ok {
		if value, has := def.ElementalWeakness(); has {
			weakness = &upstreamdelta.Batch4AWeakness{
				Type: value.Type, Percent: value.Percent,
			}
		}
	}
	request := &upstreamdelta.Batch4AElementalWeaknessRequest{
		Attacker: attacker, Target: target, Spell: spell,
		Element: element, Weakness: weakness,
	}
	instance.emit(elementalPlugin200, "elemental-spells:weakness", request)
	percent := request.Added
	if request.Weakness != nil && request.Weakness.Type == element {
		percent += request.Weakness.Percent
	}
	if percent < 0 {
		return 0
	}
	return percent
}

func fragmentBonusOf200(p *game.Player, element int) int {
	if p == nil || element < 1 || element > 4 {
		return 0
	}
	if attrInt194(p, fragmentsAttr200)&(1<<(element-1)) != 0 {
		return fragmentBonus200
	}
	return 0
}

func breakFragment200(p *game.Player, itemID, element int) bool {
	if p == nil {
		return false
	}
	if fragmentBonusOf200(p, element) > 0 {
		p.SendMessage("You have already absorbed that element.")
		return true
	}
	if p.Inventory() != nil {
		p.Inventory().DeleteNumber(itemID, 1)
	}
	p.SetAttribute(fragmentsAttr200,
		attrInt194(p, fragmentsAttr200)|(1<<(element-1)))
	names := []string{"wind", "water", "earth", "fire"}
	p.SendMessage(fmt.Sprintf(
		"The fragment crumbles. Your %s spells are permanently stronger.",
		names[element-1]))
	return true
}

var ElementalSpellsPlugin = plugins.Plugin{
	Name:        elementalPlugin200,
	Description: "Elemental combat spells: strike to wave casting, elemental weaknesses and the fragment effects.",
	Register: func(api *plugins.Api) {
		instance.remember(elementalPlugin200, api)
		api.PersistAttribute(fragmentsAttr200, 0)
		// Base: family scaling delta + amulet + fragments.
		api.OnCustomEvent("combat:magic-base-max-hit", func(payload any) {
			req, ok := payload.(*game.MagicBaseMaxHitPayload)
			if !ok || req == nil || req.Attacker == nil || req.Spell == nil {
				return
			}
			p := req.Attacker.AsPlayer()
			if p == nil {
				return
			}
			row, isElemental := elementalSpells200[req.Spell.SpellID()]
			element := elementOf200(req.Attacker, req.Spell)
			if !isElemental && element == 0 {
				return
			}
			if isElemental && p.Skills() != nil {
				level := p.Skills().MaxLevel(game.SkillMagic)
				req.MaxHit += familyMaximum200(row.family, level) - req.OriginalMaxHit
			}
			if worn := wornID(p, game.AmuletSlot); worn == elementalAmuletID200 ||
				(element != 0 && worn == elementalAmulets200[element]) {
				req.MaxHit += amuletBonus200
			}
			req.MaxHit += fragmentBonusOf200(p, element)
		})
		// Weakness: percent of base max hit / base attack roll.
		api.OnCustomEvent("combat:magic-max-hit", func(payload any) {
			req, ok := payload.(*game.MagicMaxHitPayload)
			if !ok || req == nil || req.Attacker == nil ||
				req.Attacker.AsPlayer() == nil {
				return
			}
			if percent := weaknessPercent200(req.Attacker, req.Target, req.Spell); percent > 0 {
				req.MaxHit += req.BaseMaxHit * percent / 100
			}
		})
		api.OnCustomEvent("combat:magic-attack-roll", func(payload any) {
			req, ok := payload.(*game.MagicAttackRollPayload)
			if !ok || req == nil || req.Attacker == nil ||
				req.Attacker.AsPlayer() == nil {
				return
			}
			if percent := weaknessPercent200(req.Attacker, req.Target, req.Spell); percent > 0 {
				req.AttackRoll += req.BaseAttackRoll * percent / 100
			}
		})
		for _, fragment := range elementalFragments200 {
			fragment := fragment
			api.OnItemActionNamed(fragment.name,
				map[string]plugins.ItemActionHandler{
					"Break": func(event *plugins.PluginItemActionEvent) bool {
						return breakFragment200(event.Player, event.ItemID, fragment.element)
					},
				}, nil)
		}
	},
}

// --- persistence entries ----------------------------------------------
//
// The stores and the autosave scheduler are engine code
// (internal/persist, cmd/server saveCoordinator). These
// entries register over them and answer status queries from
// the seam cmd/server installs; backend choice stays the
// server flag, not plugin load order (named gap).

// PersistenceStatus200 is the wired backend report.
type PersistenceStatus200 struct {
	Backend          string // json, sqlite, memory, central
	AutosaveInterval int    // ticks
	AutosaveMin      int
	BrowserHost      bool
}

var (
	persistenceMu200      sync.RWMutex
	persistenceStatus200  PersistenceStatus200
	saveHistoryList200    func(name string, limit int) ([]string, bool)
	saveHistoryRestore200 func(name string, id int64, ageMs int64) (string, bool)
)

// SetPersistenceStatus installs the backend report
// (cmd/server wiring).
func SetPersistenceStatus(status PersistenceStatus200) {
	persistenceMu200.Lock()
	defer persistenceMu200.Unlock()
	persistenceStatus200 = status
}

// SetSaveHistoryProvider installs the SQLite snapshot
// list/restore seam (cmd/server wiring; nil unless the
// SQLite backend is live).
func SetSaveHistoryProvider(
	list func(name string, limit int) ([]string, bool),
	restore func(name string, id int64, ageMs int64) (string, bool),
) {
	persistenceMu200.Lock()
	defer persistenceMu200.Unlock()
	saveHistoryList200 = list
	saveHistoryRestore200 = restore
}

func persistenceStatus() PersistenceStatus200 {
	persistenceMu200.RLock()
	defer persistenceMu200.RUnlock()
	return persistenceStatus200
}

func answerPersistenceStatus200(backend string) func(any) {
	return func(payload any) {
		req, _ := payload.(map[string]any)
		if req == nil {
			return
		}
		status := persistenceStatus()
		req["backend"] = status.Backend
		req["active"] = status.Backend == backend
		req["browserHost"] = status.BrowserHost
	}
}

var AutosavePlugin = plugins.Plugin{
	Name:        "Autosave",
	Description: "Saves every online player every few minutes, spreading the saves over ticks so a mass login does not stall the server.",
	Register: func(api *plugins.Api) {
		instance.remember("Autosave", api)
		api.OnCustomEvent("autosave:status", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			status := persistenceStatus()
			req["intervalTicks"] = status.AutosaveInterval
			req["minIntervalTicks"] = status.AutosaveMin
			req["maxSavesPerTick"] = 10
			req["reason"] = "autosave"
		})
	},
}

var JsonPlayerPersistencePlugin = plugins.Plugin{
	Name:        "JsonPlayerPersistence",
	Description: "Saves each character as a JSON file under data/saves/characters. Skipped when the server runs inside a browser host.",
	Register: func(api *plugins.Api) {
		instance.remember("JsonPlayerPersistence", api)
		api.OnCustomEvent("persistence:status",
			answerPersistenceStatus200("json"))
	},
}

var SqlitePlayerPersistencePlugin = plugins.Plugin{
	Name:        "SqlitePlayerPersistence",
	Description: "Saves players to a SQLite database (data/saves/players.sqlite) and can import older JSON character saves.",
	Register: func(api *plugins.Api) {
		instance.remember("SqlitePlayerPersistence", api)
		api.OnCustomEvent("persistence:status",
			answerPersistenceStatus200("sqlite"))
		// Gap fix: SaveHistory's seam, answered only when the
		// SQLite backend provider is wired.
		api.OnCustomEvent("save-history:list", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			persistenceMu200.RLock()
			list := saveHistoryList200
			persistenceMu200.RUnlock()
			if list == nil {
				return
			}
			name, _ := req["name"].(string)
			limit, _ := req["limit"].(int)
			if rows, ok := list(name, limit); ok {
				req["snapshots"] = rows
			}
		})
		api.OnCustomEvent("save-history:restore", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			persistenceMu200.RLock()
			restore := saveHistoryRestore200
			persistenceMu200.RUnlock()
			if restore == nil {
				return
			}
			name, _ := req["name"].(string)
			id, _ := req["id"].(int64)
			ageMs, _ := req["ageMs"].(int64)
			if description, ok := restore(name, id, ageMs); ok {
				req["restored"] = true
				req["description"] = description
			}
		})
	},
}

var IndexedDbPlayerPersistencePlugin = plugins.Plugin{
	Name:        "IndexedDbPlayerPersistence",
	Description: "Stores player saves and hashed passwords in the browser's IndexedDB when the server runs inside a browser host. Does nothing elsewhere.",
	DependsOn:   []string{"JsonPlayerPersistence"},
	Register: func(api *plugins.Api) {
		instance.remember("IndexedDbPlayerPersistence", api)
		// Upstream register() returns early outside a browser
		// host; the status answer reports that honestly. The
		// PBKDF2 core lives in internal/persist; no IndexedDB
		// sync bridge exists in the Go host (named gap).
		api.OnCustomEvent("persistence:status", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			status := persistenceStatus()
			req["backend"] = status.Backend
			req["active"] = status.BrowserHost
			req["browserHost"] = status.BrowserHost
			req["handoffDirectory"] = "data/saves/indexeddb/characters"
		})
	},
}

// --- NpcSpawns --------------------------------------------------------

var NpcSpawnsPlugin = plugins.Plugin{
	Name:        "NpcSpawns",
	Description: "Registers the NPC spawn list and the map editor's custom spawn patch as definition sources.",
	Register: func(api *plugins.Api) {
		instance.remember("NpcSpawns", api)
		// definition.Load registers both sources at boot
		// (engine order: spawns load before plugins can be
		// consulted); this entry answers the status query.
		// Disabling it does not unload spawns (named gap).
		api.OnCustomEvent("npc-spawns:status", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			req["sources"] = []map[string]any{
				{"type": "npc_spawns", "name": "NpcSpawns",
					"file": "data/definitions/npc-spawns.json", "priority": 100},
				{"type": "npc_spawns", "name": "editor-custom",
					"file": "data/definitions/npc-spawns-custom.json", "priority": 200},
			}
			if _, err := os.Stat("data/definitions/npc-spawns-custom.json"); err == nil {
				req["customPatch"] = true
			} else {
				req["customPatch"] = false
			}
		})
	},
}

// --- login dataset sends (ItemDefinitionLoader/DefinitionArchives/
// CacheEditorCatalog) ---------------------------------------------------

type contentSender200 interface {
	SendContentData(source string, datasets []protocol.ContentDataset)
}

func senderOf200(p *game.Player) contentSender200 {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(contentSender200)
	return sender
}

// customItemRows200 renders custom items the way the
// custom-items endpoint does.
func customItemRows200(defs *cache.CacheDefinitions) []any {
	rows := []any{}
	if defs == nil {
		return rows
	}
	items := defs.GetCustomItems()
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	for _, item := range items {
		row := map[string]any{"id": item.ID}
		if item.BaseItemID != nil {
			row["baseItemId"] = *item.BaseItemID
		}
		if item.ObjType != nil {
			row["objType"] = item.ObjType
		}
		if item.ItemDef != nil {
			row["itemDef"] = item.ItemDef
		}
		if item.Models != nil {
			row["models"] = item.Models
		}
		if item.SpecialAttack != nil {
			special := map[string]any{}
			if item.SpecialAttack.From != nil {
				special["from"] = *item.SpecialAttack.From
			}
			if item.SpecialAttack.Energy != nil {
				special["energy"] = *item.SpecialAttack.Energy
			}
			row["specialAttack"] = special
		}
		rows = append(rows, row)
	}
	return rows
}

// sendCustomItems200 is sendCustomItems: an empty
// customModels reset, then the customItems dataset (batched
// when it exceeds the transport limit). Sampled-animation
// packets and custom models have no Go pipeline (named gap).
func sendCustomItems200(p *game.Player) {
	sender := senderOf200(p)
	if sender == nil {
		return
	}
	sender.SendContentData("server", []protocol.ContentDataset{
		{Key: "customModels", Rows: []any{}},
	})
	rows := customItemRows200(cacheDefs)
	complete := protocol.ContentDataset{Key: "customItems", Rows: rows}
	if len(protocol.EncodeContentData("server",
		[]protocol.ContentDataset{complete})) <= 0xffff {
		sender.SendContentData("server", []protocol.ContentDataset{complete})
		return
	}
	sender.SendContentData("server", []protocol.ContentDataset{
		{Key: "customItemsBatch", Rows: []any{len(rows)}},
	})
	var sendBatch func(batch []any)
	sendBatch = func(batch []any) {
		dataset := protocol.ContentDataset{Key: "customItemsBatch", Rows: batch}
		if len(protocol.EncodeContentData("server",
			[]protocol.ContentDataset{dataset})) <= 0xffff || len(batch) <= 1 {
			sender.SendContentData("server", []protocol.ContentDataset{dataset})
			return
		}
		middle := len(batch) / 2
		sendBatch(batch[:middle])
		sendBatch(batch[middle:])
	}
	sendBatch(rows)
}

var ItemDefinitionLoaderPlugin = plugins.Plugin{
	Name:        "ItemDefinitionLoader",
	Description: "Loads custom item definitions and models from the custom-items and custom-models content files and sends the custom items to players at login.",
	Register: func(api *plugins.Api) {
		instance.remember("ItemDefinitionLoader", api)
		// Loading and the custom-items/-models/item-alchemy
		// endpoints are engine boot code (ApplyCustomOverlays,
		// httpextras); the login send was missing.
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				sendCustomItems200(event.Player)
			}
		})
		api.OnCustomEvent("item-definition-loader:status", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			req["customItems"] = len(customItemRows200(cacheDefs))
		})
	},
}

// --- DefinitionArchives -----------------------------------------------

func definitionArchiveRows200(defs *cache.CacheDefinitions) []any {
	rows := []any{}
	if defs == nil {
		return rows
	}
	for _, bundle := range defs.GetDefinitionArchiveBundles() {
		rows = append(rows, bundle)
	}
	return rows
}

func sendDefinitionArchives200(p *game.Player) {
	sender := senderOf200(p)
	if sender == nil {
		return
	}
	sender.SendContentData("server", []protocol.ContentDataset{
		{Key: "definitionArchives", Rows: definitionArchiveRows200(cacheDefs)},
	})
}

// installDefinitionArchives200 is install: transport-limit
// check, loc despawn guard, publish, broadcast to everyone.
func installDefinitionArchives200(api *plugins.Api, payload any) {
	req, _ := payload.(map[string]any)
	if req == nil {
		return
	}
	bundles, _ := req["bundles"].([]cache.ArchivedDefinitionBundle)
	if cacheDefs == nil {
		req["handled"] = false
		req["error"] = "No cache definitions loaded."
		return
	}
	rows := make([]any, 0, len(bundles))
	for _, bundle := range bundles {
		rows = append(rows, bundle)
	}
	if len(protocol.EncodeContentData("server", []protocol.ContentDataset{
		{Key: "definitionArchives", Rows: rows},
	})) > 0xffff {
		req["handled"] = false
		req["error"] = "Definition archives exceed the content transport limit"
		return
	}
	changes, err := cacheDefs.GetDefinitionArchiveChanges(bundles)
	if err != nil {
		req["handled"] = false
		req["error"] = err.Error()
		return
	}
	if len(changes.Loc) > 0 && api != nil {
		changed := map[int]bool{}
		for _, id := range changes.Loc {
			changed[id] = true
		}
		// The Go object manager has no all-objects listing;
		// the despawn guard runs when the installed manager
		// offers one (named gap otherwise).
		if manager, ok := api.GetObjectManager().(interface {
			Objects() []plugins.GameObject
		}); ok {
			for _, object := range manager.Objects() {
				if object != nil && changed[object.ID()] {
					req["handled"] = false
					req["error"] = "Despawn affected world objects before changing archived definitions."
					return
				}
			}
		}
	}
	if _, err := cacheDefs.RegisterDefinitionArchives(bundles); err != nil {
		req["handled"] = false
		req["error"] = err.Error()
		return
	}
	req["handled"] = true
	if api != nil {
		for _, player := range api.WorldPlayers() {
			sendDefinitionArchives200(player)
		}
	}
}

var DefinitionArchivesPlugin = plugins.Plugin{
	Name:        "DefinitionArchives",
	Description: "Installs bundled item, NPC and object definition changes at runtime and sends them to every client on login and when they change.",
	Register: func(api *plugins.Api) {
		instance.remember("DefinitionArchives", api)
		api.OnCustomEvent("definition-archives:install", func(payload any) {
			installDefinitionArchives200(api, payload)
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				sendDefinitionArchives200(event.Player)
			}
		})
	},
}
