package smallbatch

// Phase 191: small playable batch 7 (24 entries,
// 454 -> 478/685) + gap fixes. This file: PluginPerfCommand,
// NpcRivalries, ForgottenFourRewards, Asyff, LostProperty,
// ScenerySearch, EscapeCrystal, HomeTeleports. Items and
// weapons in batch191_items.go, wilderness NPCs in
// batch191_world.go. Behaviour reimplemented from upstream;
// ids, prices and recipe data transcribed, nothing copied
// verbatim.
//
// Named gaps: NpcRivalries hunts wherever a player watches
// (no map-square gating; the spawn-square table has no Go
// data file); EscapeCrystal's settings/claimed/escape
// answers come from Theatre of Blood and the activities
// (unanswered = defaults, outside-raid rules); FangOfTheHound
// (items file) is inert until LeagueMode answers
// league:profile and its swing animation has no Go weapon
// profile registry. None live/phone-verified (server down).

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"reflect"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func (s *state) api(name string) *plugins.Api { return s.apis[name] }

// --- PluginPerfCommand ----------------------------------------------

var PluginPerfCommandPlugin = plugins.Plugin{
	Name:        "PluginPerfCommand",
	Description: "A command that reports and logs how much time each plugin takes per tick.",
	Register: func(api *plugins.Api) {
		instance.remember("PluginPerfCommand", api)
		api.RegisterCommand("pluginperf", pluginPerfCommand191,
			game.RightsAdministrator, "Inspect plugin performance")
		api.RegisterCommand("serverperf", serverPerfCommand191,
			game.RightsAdministrator, "Show server performance")
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				stopPerfStream191(api, event.Username)
			}
		})
		api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
			if event != nil {
				stopPerfStream191(api, event.Username)
			}
		})
	},
}

const (
	perfDefaultLimit    = 5
	perfMaxLimit        = 15
	perfDefaultInterval = 10000
	perfMinInterval     = 1000
	perfMaxInterval     = 60000
)

// perfStreams191 holds the live ::pluginperf on timers by
// username (upstream's pluginPerfStreams).
var perfStreams191 = struct {
	sync.Mutex
	timers map[string]*time.Timer
}{timers: map[string]*time.Timer{}}

func perfLog191(file string, lines []string, appendOnly bool) {
	if len(lines) == 0 {
		return
	}
	path := filepath.Join("logs", file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	payload := strings.Join(lines, "\n") + "\n"
	if appendOnly {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		_, _ = f.WriteString(payload)
		_ = f.Close()
		return
	}
	_ = os.WriteFile(path, []byte(payload), 0o644)
}

func perfLines191(rows []plugins.PluginPerfRow) []string {
	if len(rows) == 0 {
		return []string{"[pluginperf] No samples yet."}
	}
	lines := []string{fmt.Sprintf(
		"[pluginperf] Top %d plugins (cumulative total/avg call/max call ms)",
		len(rows))}
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf(
			"%s: %.1f/%.3f/%.3f calls=%d top=%s(tot=%.1fms c=%d avg=%.3fms p95=%.3fms) slowest=%s:%s",
			row.PluginName, row.TotalMs, row.AvgMs, row.MaxMs, row.Calls,
			row.TopEventName, row.TopEventTotalMs, row.TopEventCalls,
			row.TopEventAvgMs, row.TopEventP95Ms,
			row.MaxEventName, row.MaxHandlerName))
	}
	return lines
}

func streamPerf191(api *plugins.Api, p *game.Player, limit int) {
	lines := perfLines191(api.PluginPerfSnapshot(limit))
	stamp := time.Now().UTC().Format(time.RFC3339)
	logged := make([]string, len(lines))
	for i, line := range lines {
		p.SendMessage(line)
		logged[i] = stamp + " " + line
	}
	perfLog191("plugin-performance.log", logged, true)
	perfLog191("plugin-performance.latest.log", logged, false)
}

func stopPerfStream191(api *plugins.Api, username string) {
	perfStreams191.Lock()
	if timer, ok := perfStreams191.timers[username]; ok {
		timer.Stop()
		delete(perfStreams191.timers, username)
	}
	empty := len(perfStreams191.timers) == 0
	perfStreams191.Unlock()
	if empty && api != nil {
		api.SetPluginPerfEnabled(false)
	}
}

// perfArgs191 parses ::pluginperf arguments (upstream form:
// once/on/off/reset, legacy numeric = on).
func perfArgs191(parts []string) (sub string, limit, interval int) {
	arg := func(i int) (int, bool) {
		if i >= len(parts) {
			return 0, false
		}
		n, err := strconv.Atoi(parts[i])
		return n, err == nil
	}
	legacyLimit, legacy := arg(1)
	sub = "once"
	limitArg, hasLimit := arg(2)
	intervalArg, hasInterval := arg(3)
	if legacy {
		sub = "on"
		limitArg, hasLimit = legacyLimit, true
		intervalArg, hasInterval = arg(2)
	} else if len(parts) > 1 && parts[1] != "" {
		sub = strings.ToLower(parts[1])
	}
	limit = perfDefaultLimit
	if hasLimit && limitArg > 0 {
		limit = min(limitArg, perfMaxLimit)
	}
	interval = perfDefaultInterval
	if hasInterval && intervalArg >= perfMinInterval {
		interval = min(intervalArg, perfMaxInterval)
	}
	return sub, limit, interval
}

func pluginPerfCommand191(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	api := instance.api("PluginPerfCommand")
	if api == nil {
		return false
	}
	p := event.Player
	sub, limit, interval := perfArgs191(event.Parts)
	username := p.Username
	switch sub {
	case "reset":
		api.ResetPluginPerf()
		p.SendMessage("[pluginperf] Stats reset.")
	case "off":
		stopPerfStream191(api, username)
		p.SendMessage(fmt.Sprintf(
			"[pluginperf] Live stream disabled. profiling=%v",
			api.PluginPerfEnabled()))
	case "on":
		api.SetPluginPerfEnabled(true)
		stopPerfStream191(api, username)
		api.SetPluginPerfEnabled(true)
		var tick func()
		tick = func() {
			perfStreams191.Lock()
			_, live := perfStreams191.timers[username]
			perfStreams191.Unlock()
			if !live {
				return
			}
			streamPerf191(api, p, limit)
			perfStreams191.Lock()
			if _, live := perfStreams191.timers[username]; live {
				perfStreams191.timers[username] =
					time.AfterFunc(time.Duration(interval)*time.Millisecond, tick)
			}
			perfStreams191.Unlock()
		}
		perfStreams191.Lock()
		perfStreams191.timers[username] =
			time.AfterFunc(time.Duration(interval)*time.Millisecond, tick)
		perfStreams191.Unlock()
		p.SendMessage(fmt.Sprintf(
			"[pluginperf] Live stream enabled every %dms (limit=%d).",
			interval, limit))
	case "once":
		wasEnabled := api.PluginPerfEnabled()
		api.SetPluginPerfEnabled(true)
		streamPerf191(api, p, limit)
		perfStreams191.Lock()
		empty := len(perfStreams191.timers) == 0
		perfStreams191.Unlock()
		if !wasEnabled && empty {
			api.SetPluginPerfEnabled(false)
		}
	default:
		p.SendMessage("Usage: ::pluginperf [once|on|off|reset] [limit] [intervalMs]")
	}
	return true
}

func serverPerfLines191(summary game.ServerPerfSummary, ok bool) []string {
	if !ok || summary.Ticks <= 0 {
		return []string{"[serverperf] No tick samples yet."}
	}
	lines := []string{
		fmt.Sprintf("[serverperf] ticks=%d avgTick=%.1fms maxTick=%.1fms avgDrift=%.1fms maxDrift=%.1fms",
			summary.Ticks, summary.AvgTickMs, summary.MaxTickMs,
			summary.AvgDriftMs, summary.MaxDriftMs),
		fmt.Sprintf("[serverperf] lastTick=%d players=%d npcs=%d tasks=%d",
			summary.LastTickNumber, summary.LastPlayers,
			summary.LastNpcs, summary.LastTasks),
	}
	for _, phase := range summary.TopPhases {
		lines = append(lines, fmt.Sprintf(
			"[serverperf] %s: total=%.1fms avg=%.1fms max=%.1fms",
			phase.Name, phase.TotalMs, phase.AvgMs, phase.MaxMs))
	}
	return lines
}

func serverPerfCommand191(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	ticks := 60
	if len(event.Parts) > 1 {
		if n, err := strconv.Atoi(event.Parts[1]); err == nil && n > 0 {
			ticks = min(n, 300)
		}
	}
	summary, ok := game.PerfSummary(ticks)
	lines := serverPerfLines191(summary, ok)
	stamp := time.Now().UTC().Format(time.RFC3339)
	logged := make([]string, len(lines))
	for i, line := range lines {
		event.Player.SendMessage(line)
		logged[i] = stamp + " " + line
	}
	perfLog191("server-performance.snapshot.log", logged, true)
	return true
}

// --- NpcRivalries -----------------------------------------------------

// rivalry191 is one rivalry: every side hostile to every
// other side (upstream npc-rivalries.json, transcribed ids).
type rivalry191 struct {
	name  string
	sides [][]int
}

var rivalries191 = struct {
	sync.Mutex
	list []rivalry191
}{list: []rivalry191{
	{name: "Shayzien army and lizardmen", sides: [][]int{
		{6868, 6869, 6870, 6871, 8566, 8567, 8568, 11089},
		{6914, 6915, 6916, 6917, 6918, 6919, 8563, 8564, 10947},
	}},
	{name: "Goblin Village red and green goblins", sides: [][]int{
		{655, 656, 657, 658, 659, 660, 661},
		{662, 663, 664, 665, 666, 667, 668},
	}},
}}

// rivalryEnemies191 returns the enemy ids for an NPC id.
func rivalryEnemies191(id int) map[int]bool {
	rivalries191.Lock()
	defer rivalries191.Unlock()
	enemies := map[int]bool{}
	for _, rivalry := range rivalries191.list {
		own := -1
		for i, side := range rivalry.sides {
			for _, npcID := range side {
				if npcID == id {
					own = i
				}
			}
		}
		if own < 0 {
			continue
		}
		for i, side := range rivalry.sides {
			if i == own {
				continue
			}
			for _, npcID := range side {
				enemies[npcID] = true
			}
		}
	}
	return enemies
}

var NpcRivalriesPlugin = plugins.Plugin{
	Name:        "NpcRivalries",
	Description: "NPCs that fight each other: Shayzien soldiers and lizardmen, Goblin Village's red and green goblins, and any rivalry another plugin adds.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("NpcRivalries", api)
		api.OnCustomEvent("npc-rivalries:add", addRivalryPayload191)
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event != nil {
				rivalryHunt191(event.Player)
			}
		})
	},
}

func addRivalry191(name string, sides [][]int) {
	if len(sides) < 2 {
		return
	}
	rivalries191.Lock()
	defer rivalries191.Unlock()
	for i, rivalry := range rivalries191.list {
		if rivalry.name == name {
			rivalries191.list[i].sides = sides
			return
		}
	}
	rivalries191.list = append(rivalries191.list,
		rivalry191{name: name, sides: sides})
}

// rivalryHunt191: idle rival NPCs a player can see hunt the
// nearest enemy NPC in range (upstream's tick task, run on
// player process; map-square gating is a named gap).
func rivalryHunt191(p *game.Player) {
	if p == nil {
		return
	}
	locals := p.LocalNPCs()
	for _, npc := range locals {
		if npc == nil || npc.CurrentHitpoints() <= 0 {
			continue
		}
		enemies := rivalryEnemies191(npc.ID)
		if len(enemies) == 0 {
			continue
		}
		if npc.GetCombat().Target() != nil || game.InCombat(&npc.Mobile) {
			continue
		}
		method := game.GetMethod(&npc.Mobile)
		if method == nil {
			continue
		}
		reach := method.AttackDistance(&npc.Mobile)
		if def := npc.Definition(); def != nil && def.HuntRange() > reach {
			reach = def.HuntRange()
		}
		var best *game.NPC
		bestDistance := reach + 1
		for _, other := range locals {
			if other == nil || other == npc || !enemies[other.ID] ||
				other.CurrentHitpoints() <= 0 {
				continue
			}
			distance := npc.Location().Distance(other.Location())
			if distance < 0 || distance > reach || distance >= bestDistance {
				continue
			}
			if game.CanAttack(&npc.Mobile, &other.Mobile, method, false, false) !=
				game.CanAttackOK {
				continue
			}
			best, bestDistance = other, distance
		}
		if best != nil {
			npc.GetCombat().Attack(&best.Mobile)
		}
	}
}

// --- ForgottenFourRewards ---------------------------------------------

const forgottenFourAttr = "forgotten-four:loot-state"

var ForgottenFourRewardsPlugin = plugins.Plugin{
	Name:        "ForgottenFourRewards",
	Description: "The Forgotten Four's reward state: per-table loot state kept on the player, with the kill count beside it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ForgottenFourRewards", api)
		api.PersistAttribute(forgottenFourAttr, map[string]any{})
		api.OnCustomEvent("npc-drops:reward-state", forgottenSnapshot191)
		api.OnCustomEvent("npc-drops:reward-state-commit", forgottenCommit191)
	},
}

// forgottenState191 reads the saved per-table state map.
func forgottenState191(p *game.Player) map[string]any {
	if p == nil {
		return map[string]any{}
	}
	if saved, ok := p.GetAttribute(forgottenFourAttr).(map[string]any); ok &&
		saved != nil {
		return saved
	}
	return map[string]any{}
}

// forgottenQuery191 is the reward-state payload shape both
// sides agree on (map form; npcdrops' typed form is read in
// forgottenPayload191).
func forgottenSnapshot191(payload any) {
	query, ok := payload.(map[string]any)
	if !ok || query["domain"] != "forgotten_four" {
		return
	}
	p, _ := query["player"].(*game.Player)
	tableID, _ := query["tableId"].(string)
	if p == nil || tableID == "" {
		return
	}
	state := forgottenState191(p)[tableID]
	if state == nil {
		state = map[string]any{}
	}
	query["state"] = state
	count := map[string]any{
		"player": p, "monster": query["wikiPage"], "total": 0,
	}
	instance.emit("ForgottenFourRewards",
		"combat-achievements:count", count)
	query["killCount"] = count["total"]
	query["handled"] = true
}

func forgottenCommit191(payload any) {
	query, ok := payload.(map[string]any)
	if !ok || query["domain"] != "forgotten_four" {
		return
	}
	p, _ := query["player"].(*game.Player)
	tableID, _ := query["tableId"].(string)
	state, isMap := query["state"].(map[string]any)
	if p == nil || tableID == "" || !isMap {
		return
	}
	saved := forgottenState191(p)
	copied := make(map[string]any, len(saved)+1)
	for key, value := range saved {
		copied[key] = value
	}
	copied[tableID] = state
	p.SetAttribute(forgottenFourAttr, copied)
	query["committed"] = true
}

// addRivalryPayload191 reads npc-rivalries:add in map form
// or GodWars' typed struct form (Name/Sides fields).
func addRivalryPayload191(payload any) {
	if query, ok := payload.(map[string]any); ok {
		name, _ := query["name"].(string)
		if sides, ok := query["sides"].([][]int); ok {
			addRivalry191(name, sides)
		}
		return
	}
	value := reflect191(payload)
	if value == nil {
		return
	}
	nameField := value.FieldByName("Name")
	sidesField := value.FieldByName("Sides")
	if !nameField.IsValid() || !sidesField.IsValid() {
		return
	}
	name, _ := nameField.Interface().(string)
	sides, _ := sidesField.Interface().([][]int)
	addRivalry191(name, sides)
}

// --- Asyff ------------------------------------------------------------

type furRecipe191 struct {
	set, label, furLabel string
	output, fee          int
	furIDs               []int
	furAmount            int
}

// furRecipes191 is asyff-custom-fur.json transcribed.
var furRecipes191 = []furRecipe191{
	{"Polar kebbit", "Polar camo top", "Polar kebbit fur", 10065, 20, []int{10117}, 2},
	{"Polar kebbit", "Polar camo legs", "Polar kebbit fur", 10067, 20, []int{10117}, 2},
	{"Common kebbit", "Wood camo top", "Common kebbit fur", 10053, 20, []int{10121}, 2},
	{"Common kebbit", "Wood camo legs", "Common kebbit fur", 10055, 20, []int{10121}, 2},
	{"Feldip weasel", "Jungle camo top", "Feldip weasel fur", 10057, 20, []int{10119}, 2},
	{"Feldip weasel", "Jungle camo legs", "Feldip weasel fur", 10059, 20, []int{10119}, 2},
	{"Desert devil", "Desert camo top", "Desert devil fur", 10061, 20, []int{10123}, 2},
	{"Desert devil", "Desert camo legs", "Desert devil fur", 10063, 20, []int{10123}, 2},
	{"Larupia", "Larupia hat", "Larupia fur", 10045, 500, []int{10095}, 1},
	{"Larupia", "Larupia top", "Larupia fur or tatty larupia fur", 10043, 100, []int{10095, 10093}, 1},
	{"Larupia", "Larupia legs", "Larupia fur or tatty larupia fur", 10041, 100, []int{10095, 10093}, 1},
	{"Graahk", "Graahk headdress", "Graahk fur", 10051, 750, []int{10099}, 1},
	{"Graahk", "Graahk top", "Graahk fur or tatty graahk fur", 10049, 150, []int{10099, 10097}, 1},
	{"Graahk", "Graahk legs", "Graahk fur or tatty graahk fur", 10047, 150, []int{10099, 10097}, 1},
	{"Kyatt", "Kyatt hat", "Kyatt fur", 10039, 1000, []int{10103}, 1},
	{"Kyatt", "Kyatt top", "Kyatt fur or tatty kyatt fur", 10037, 200, []int{10103, 10101}, 1},
	{"Kyatt", "Kyatt legs", "Kyatt fur or tatty kyatt fur", 10035, 200, []int{10103, 10101}, 1},
	{"Dark kebbit", "Gloves of silence", "Dark kebbit fur", 10075, 600, []int{10115}, 2},
	{"Spotted kebbit", "Spotted cape", "Spotted kebbit fur", 10069, 400, []int{10125}, 2},
	{"Dashing kebbit", "Spottier cape", "Dashing kebbit fur", 10071, 800, []int{10127}, 2},
}

const (
	asyffNPCID  = 2887
	pellemNPCID = 13130
	spottierID  = 10071
	coinsID191  = 995
)

var AsyffPlugin = plugins.Plugin{
	Name:        "Asyff",
	Description: "Adds Asyff and Pellem's Custom Fur Clothing: the Wiki's kebbit, camo, Larupia, Graahk and Kyatt sets, gloves and capes for their fur and coin fees.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Asyff", api)
		api.OnNpcInteraction("Asyff",
			map[string]plugins.NpcInteractionHandler{
				"Fur Clothing": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Handled = true
					openFurSetMenu191(event.Player, 0, "Asyff")
					return true
				},
			})
		api.OnNpcInteraction("Pellem",
			map[string]plugins.NpcInteractionHandler{
				"Fur-clothing": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Handled = true
					openFurFor191(event.Player, "Pellem")
					return true
				},
			})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Handled ||
				event.Action != "open_interface" ||
				event.Target != "Custom Fur Clothing" ||
				(event.NPCID != asyffNPCID && event.NPCID != pellemNPCID) {
				return
			}
			event.Handled = true
			crafter := "Asyff"
			if event.NPCID == pellemNPCID {
				crafter = "Pellem"
			}
			openFurFor191(event.Player, crafter)
		})
	},
}

func openFurFor191(p *game.Player, crafter string) {
	if p == nil {
		return
	}
	if crafter == "Pellem" &&
		p.Skills().MaxLevel(game.SkillHunter) < 46 {
		p.SendMessage("You need 46 Hunter to access Hunter Guild amenities.")
		return
	}
	openFurSetMenu191(p, 0, crafter)
}

func furSets191() []string {
	var sets []string
	seen := map[string]bool{}
	for _, recipe := range furRecipes191 {
		if !seen[recipe.set] {
			seen[recipe.set] = true
			sets = append(sets, recipe.set)
		}
	}
	return sets
}

func openFurSetMenu191(p *game.Player, from int, crafter string) {
	sets := furSets191()
	if from < 0 || from >= len(sets) {
		return
	}
	remaining := sets[from:]
	paged := len(remaining)+1 > 5
	shown := remaining
	if paged {
		shown = remaining[:3]
	}
	labels := append([]string{}, shown...)
	if paged {
		labels = append(labels, "More...")
	}
	labels = append(labels, "Cancel")
	menu := game.NewOptionDialogue(0, recoilOptionAction{
		fn: func(chosen game.DialogueOption) {
			removeInterface191(p)
			index := int(chosen) - 1
			if index < 0 {
				return
			}
			if index < len(shown) {
				openFurPieceMenu191(p, shown[index], crafter)
			} else if paged && index == len(shown) {
				openFurSetMenu191(p, from+3, crafter)
			}
		}}, labels...)
	menu.SetTitle("Custom Fur Clothing")
	startDialogue191(p, menu)
}

func openFurPieceMenu191(p *game.Player, set, crafter string) {
	var pieces []furRecipe191
	for _, recipe := range furRecipes191 {
		if recipe.set == set {
			pieces = append(pieces, recipe)
		}
	}
	if len(pieces) == 0 {
		return
	}
	labels := make([]string, 0, len(pieces)+1)
	for _, piece := range pieces {
		labels = append(labels,
			fmt.Sprintf("%s (%d coins)", piece.label, piece.fee))
	}
	labels = append(labels, "Cancel")
	menu := game.NewOptionDialogue(0, recoilOptionAction{
		fn: func(chosen game.DialogueOption) {
			removeInterface191(p)
			if index := int(chosen) - 1; index >= 0 && index < len(pieces) {
				tradeFur191(p, pieces[index], crafter)
			}
		}}, labels...)
	menu.SetTitle(fmt.Sprintf("%s: %d %s each",
		set, pieces[0].furAmount, pieces[0].furLabel))
	startDialogue191(p, menu)
}

func tradeFur191(p *game.Player, recipe furRecipe191, crafter string) bool {
	if p == nil {
		return false
	}
	inventory := p.Inventory()
	furID := -1
	for _, id := range recipe.furIDs {
		if inventory.GetAmount(id) >= recipe.furAmount {
			furID = id
			break
		}
	}
	if furID < 0 {
		p.SendMessage(fmt.Sprintf("You need %d %s.",
			recipe.furAmount, recipe.furLabel))
		return false
	}
	if inventory.GetAmount(coinsID191) < recipe.fee {
		p.SendMessage(fmt.Sprintf("You need %d coins.", recipe.fee))
		return false
	}
	inventory.DeleteNumber(furID, recipe.furAmount)
	inventory.DeleteNumber(coinsID191, recipe.fee)
	inventory.Adds(recipe.output, 1)
	inventory.RefreshItems()
	p.SendMessage(fmt.Sprintf("%s makes you a %s.",
		crafter, strings.ToLower(recipe.label)))
	if recipe.output == spottierID {
		instance.emit("Asyff", "asyff:spottier-cape-traded",
			map[string]any{"player": p, "capeId": spottierID})
	}
	return true
}

// --- LostProperty -----------------------------------------------------

const (
	lostPropertyShopName = "Lost Property shop"
	lostPropertyShopID   = 1218 // shops.json
)

type lostRow191 struct {
	item, carrying int
	owned, tiers   []int
	quest          string
	questStarted   string
	diary          string
	mageCape       bool
	logged         bool
	multiples      bool
	levelSkill     int
	level          int
}

// lostRows191 is lost-property.json transcribed with ids
// resolved through ItemIdentifiers.
var lostRows191 = []lostRow191{
	{item: 4252, owned: []int{4251, 4252}, quest: "Ghosts Ahoy"},
	{item: 2413, mageCape: true, multiples: true},
	{item: 2414, mageCape: true, multiples: true},
	{item: 2412, mageCape: true, multiples: true},
	{item: 3844, quest: "Horror from the Deep", multiples: true},
	{item: 12612, quest: "Horror from the Deep", multiples: true},
	{item: 12610, quest: "Horror from the Deep", multiples: true},
	{item: 12608, quest: "Horror from the Deep", multiples: true},
	{item: 3840, quest: "Horror from the Deep", multiples: true},
	{item: 3842, quest: "Horror from the Deep", multiples: true},
	{item: 25818, quest: "A Kingdom Divided", multiples: true},
	{item: 13660, multiples: true},
	{item: 1686, diary: "karamja", tiers: []int{11136, 11138, 11140, 13103}, multiples: true},
	{item: 770, diary: "ardougne", tiers: []int{13121, 13122, 13123, 13124}, multiples: true},
	{item: 762, diary: "falador", tiers: []int{13117, 13118, 13119, 13120}, multiples: true},
	{item: 10510, diary: "fremennik", tiers: []int{13129, 13130, 13131, 13132}, multiples: true},
	{item: 6450, diary: "kandarin", tiers: []int{13137, 13138, 13139, 13140}, multiples: true},
	{item: 5573, diary: "desert", tiers: []int{13133, 13134, 13135, 13136}, multiples: true},
	{item: 5095, diary: "lumbridge", tiers: []int{13125, 13126, 13127, 13128}, multiples: true},
	{item: 5093, diary: "morytania", tiers: []int{13112, 13113, 13114, 13115}, multiples: true},
	{item: 5087, diary: "varrock", tiers: []int{13104, 13105, 13106, 13107}, multiples: true},
	{item: 3981, diary: "wilderness", tiers: []int{13108, 13109, 13110, 13111}, multiples: true},
	{item: 3983, diary: "western", tiers: []int{13141, 13142, 13143, 13144}, multiples: true},
	{item: 22803, diary: "kourend", tiers: []int{22941, 22943, 22945, 22947}, multiples: true},
	{item: 6109, quest: "Curse of the Empty Lord"},
	{item: 6107, quest: "Curse of the Empty Lord"},
	{item: 6108, quest: "Curse of the Empty Lord"},
	{item: 6110, quest: "Curse of the Empty Lord"},
	{item: 6106, quest: "Curse of the Empty Lord"},
	{item: 6111, quest: "Curse of the Empty Lord"},
	{item: 9084, quest: "Lunar Diplomacy"},
	{item: 9096, quest: "Lunar Diplomacy"},
	{item: 9097, quest: "Lunar Diplomacy"},
	{item: 9098, quest: "Lunar Diplomacy"},
	{item: 9099, quest: "Lunar Diplomacy"},
	{item: 9100, quest: "Lunar Diplomacy"},
	{item: 9101, quest: "Lunar Diplomacy"},
	{item: 9102, quest: "Lunar Diplomacy"},
	{item: 9104, quest: "Lunar Diplomacy", multiples: true},
	{item: 10887, quest: "The Great Brain Robbery"},
	{item: 88, questStarted: "Temple of Ikov"},
	{item: 1052, quest: "Legends' Quest"},
	{item: 10581, quest: "Contact!"},
	{item: 4502, quest: "Mountain Daughter", multiples: true},
	{item: 11014, quest: "What Lies Below", multiples: true},
	{item: 27021, logged: true},
	{item: 11200, quest: "Grim Tales", multiples: true},
	{item: 10828, quest: "The Fremennik Isles", multiples: true},
	{item: 22398, quest: "A Taste of Hope", multiples: true},
	{item: 10498, quest: "Animal Magnetism", multiples: true},
	{item: 10499, quest: "Animal Magnetism", levelSkill: game.SkillRanged, level: 50, multiples: true},
	{item: 22109, quest: "Dragon Slayer II", carrying: 21907, multiples: true},
	{item: 21793, quest: "Mage Arena II", multiples: true},
	{item: 21795, quest: "Mage Arena II", multiples: true},
	{item: 21791, quest: "Mage Arena II", multiples: true},
	{item: 22400, quest: "A Taste of Hope", multiples: true},
	{item: 27279, logged: true},
	{item: 30955, quest: "The Final Dawn"},
}

func lostRowFor191(itemID int) *lostRow191 {
	for i := range lostRows191 {
		if lostRows191[i].item == itemID {
			return &lostRows191[i]
		}
	}
	return nil
}

var LostPropertyPlugin = plugins.Plugin{
	Name:        "LostProperty",
	Description: "Adds the Lost Property shop of Perdu and Chris, which sells back quest and diary rewards only to players who have unlocked them.",
	Register: func(api *plugins.Api) {
		instance.remember("LostProperty", api)
		api.OnCustomEvent("shop:stock-visible", func(payload any) {
			event, ok := payload.(*game.ShopStockVisibleEvent)
			if !ok || event == nil || event.ShopName != lostPropertyShopName {
				return
			}
			if !lostAvailable191(event.Player, event.ItemID) {
				event.Visible = false
			}
		})
		api.OnCustomEvent("shop:delivery", func(payload any) {
			event, ok := payload.(*game.ShopDeliveryEvent)
			if !ok || event == nil || event.ShopID != lostPropertyShopID {
				return
			}
			if row := lostRowFor191(event.ItemID); row != nil && row.diary != "" {
				if tier := lostClaimedTier191(event.Player, row); tier > 0 {
					event.DeliverID = tier
				}
			}
		})
		api.OnCustomEvent("shop:buy-limit", func(payload any) {
			event, ok := payload.(*game.ShopBuyLimitEvent)
			if !ok || event == nil || event.ShopID != lostPropertyShopID {
				return
			}
			if row := lostRowFor191(event.ItemID); row == nil || !row.multiples {
				if event.Limit > 1 {
					event.Limit = 1
				}
			}
		})
		api.OnCustomEvent("shop:can-sell", func(payload any) {
			event, ok := payload.(*game.ShopCanSellEvent)
			if ok && event != nil && event.ShopName == lostPropertyShopName {
				event.Sellable = false
			}
		})
	},
}

func lostOwns191(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if p.Inventory().Contains(id) || p.Equipment().Contains(id) {
			return true
		}
		for tab := 0; tab < p.BankCount(); tab++ {
			if tab == game.BankSearchTabIndex {
				continue
			}
			if bank := p.Bank(tab); bank != nil && bank.Contains(id) {
				return true
			}
		}
	}
	return false
}

func lostQuest191(p *game.Player, name string, started bool) bool {
	field, event := "complete", "quest:is-complete"
	if started {
		field, event = "started", "quest:is-started"
	}
	request := map[string]any{"player": p, "name": name, field: nil}
	instance.emit("LostProperty", event, request)
	answer, _ := request[field].(bool)
	return answer
}

func lostClaimedTier191(p *game.Player, row *lostRow191) int {
	for i, tier := range []string{"elite", "hard", "medium", "easy"} {
		request := map[string]any{
			"player": p, "diary": row.diary, "tier": tier, "claimed": nil,
		}
		instance.emit("LostProperty", "diary:is-reward-claimed", request)
		if claimed, _ := request["claimed"].(bool); claimed {
			return row.tiers[3-i]
		}
	}
	return 0
}

func lostUnlocked191(p *game.Player, row *lostRow191) bool {
	if row.quest != "" && !lostQuest191(p, row.quest, false) {
		return false
	}
	if row.questStarted != "" && !lostQuest191(p, row.questStarted, true) {
		return false
	}
	if row.diary != "" && lostClaimedTier191(p, row) == 0 {
		return false
	}
	if row.mageCape {
		request := &game.MageArenaCapeReceivedPayload{Player: p}
		instance.emit("LostProperty", "mage-arena:cape-received", request)
		if request.Received == nil || !*request.Received {
			return false
		}
	}
	if row.logged {
		owned := row.owned
		if len(owned) == 0 {
			owned = []int{row.item}
		}
		request := map[string]any{
			"player": p, "itemId": owned[0], "count": 0,
		}
		instance.emit("LostProperty", "collection-log:obtained", request)
		if count, _ := request["count"].(int); count <= 0 {
			return false
		}
	}
	if row.level > 0 && p.Skills().MaxLevel(row.levelSkill) < row.level {
		return false
	}
	if row.carrying > 0 && !p.Inventory().Contains(row.carrying) {
		return false
	}
	return true
}

func lostAvailable191(p *game.Player, itemID int) bool {
	row := lostRowFor191(itemID)
	if row == nil || p == nil {
		return false
	}
	if !lostUnlocked191(p, row) {
		return false
	}
	if row.multiples {
		return true
	}
	owned := row.owned
	if len(owned) == 0 {
		owned = []int{row.item}
	}
	return !lostOwns191(p, owned)
}

// --- shared helpers ---------------------------------------------------

// reflect191 dereferences a struct pointer payload.
func reflect191(payload any) *reflect.Value {
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() ||
		value.Elem().Kind() != reflect.Struct {
		return nil
	}
	elem := value.Elem()
	return &elem
}

func removeInterface191(p *game.Player) {
	if p != nil && p.Session != nil {
		if remover, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
			remover.SendInterfaceRemoval()
		}
	}
}

func startDialogue191(p *game.Player, entries ...game.Dialogue) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		chain := game.NewDialogueChainBuilder()
		for _, entry := range entries {
			chain.Add(entry)
		}
		manager.StartDialogues(chain)
	}
}

func mesbox191(p *game.Player, text string) {
	startDialogue191(p, game.NewStatementDialogue(0, text))
}

func cacheLoc191(name string) int {
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetLocId(name); err == nil && ok {
			return id
		}
	}
	return -1
}

func cacheObj191(name string, fallback int) int {
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetObjId(name); err == nil && ok {
			return id
		}
	}
	return fallback
}

// randFloat191 is the batch's random source; tests pin it.
var randFloat191 = func() float64 {
	return randFloat190()
}

// --- ScenerySearch ----------------------------------------------------

var crateByName191 = map[string]string{
	"Crate":  "You search the crate but find nothing.",
	"Crates": "You search the crate but find nothing.",
	"Boxes":  "There is nothing interesting in these boxes.",
}

// crateByLoc191 is crate-search.json's byLoc transcribed:
// loc gameval -> (text, mesbox).
var crateByLoc191 = map[string]struct {
	text   string
	mesbox bool
}{
	"fai_falador_boxes":              {"You search the crates but find nothing.", false},
	"fai_falador_small_crates":       {"You search the crates but find nothing.", false},
	"fai_varrock_large_crate":        {"You search the crate, but find nothing of note.", false},
	"fai_varrock_small_crates":       {"You search the crate, but find nothing of note.", false},
	"fai_varrock_large_crates":       {"You search the crates but find nothing of value.", false},
	"elid_crate":                     {"You search the crate but find nothing of note.", false},
	"elid_crates":                    {"You search the crates but find nothing of note.", false},
	"elid_crates_2":                  {"You search the crates but find nothing of note.", false},
	"elid_small_crates":              {"You search the crates but find nothing of note.", false},
	"elid_boxes":                     {"You search the boxes but find nothing of note.", false},
	"grim_basement_crate_many":       {"You search the boxes but find nothing.", false},
	"pog_crate":                      {"You search the crate, but find nothing of note.", false},
	"shayzien_crate_01_dark_op":      {"This crate is locked.", false},
	"godwars_crate":                  {"There is nothing in the crate.", true},
	"castle_drakan_tinderbox_crate":  {"You search the crate, but find nothing of interest.", true},
	"castle_drakan_searchable_crate": {"You search the crate, but find nothing of interest.", true},
	"dt2_digsite_pickaxe_crate":      {"You search the crate, but find nothing of interest.", true},
	"fai_wiztower_crate2":            {"Nothing of interest in there - just some old books.", true},
	"fai_wiztower_crate3":            {"Nothing of interest in there - just some moth-eaten, dusty robes.", true},
	"fai_wiztower_boxes":             {"Nothing of interest in there - just some moth-eaten, dusty robes.", true},
}

var booksNothing191 = []string{
	"None of them look very interesting.",
	"You find nothing to interest you.",
	"You don't find anything you'd ever want to read.",
}

type produceCrate191 struct {
	loc, item, one, many string
}

var produceCrates191 = []produceCrate191{
	{"potato_crate", "potato", "potato", "potatoes"},
	{"cabbage_crate", "cabbage", "cabbage", "cabbages"},
}

var ScenerySearchPlugin = plugins.Plugin{
	Name:        "ScenerySearch",
	Description: "Searching haystacks and hay bales, which can hide a needle or prick you, plain crates, boxes, sacks, bookcases and book shelves, which hold nothing, Wydin's potato and cabbage crates in Port Sarim, which give one at a time, and the Icyene Graveyard's mud mound, dug with a spade.",
	DependsOn:   []string{"Quests"},
	Register: func(api *plugins.Api) {
		instance.remember("ScenerySearch", api)
		for _, name := range []string{"Haystack", "Hay bale", "Hay bales"} {
			api.OnObjectInteractionNamed(name,
				map[string]plugins.ObjectInteractionHandler{"Search": searchHay191})
		}
		api.OnObjectInteractionNamed("Crate",
			map[string]plugins.ObjectInteractionHandler{"Search": searchCrate191})
		api.OnObjectInteractionNamed("Crates",
			map[string]plugins.ObjectInteractionHandler{"Search": searchEmpty191})
		api.OnObjectInteractionNamed("Box",
			map[string]plugins.ObjectInteractionHandler{"Search": searchNothing191})
		api.OnObjectInteractionNamed("Boxes",
			map[string]plugins.ObjectInteractionHandler{"Search": searchEmpty191})
		api.OnObjectInteractionNamed("Mud mound",
			map[string]plugins.ObjectInteractionHandler{"Search": searchMud191})
		// Fallbacks upstream; Go named handlers run in
		// registration order and smallbatch loads late, so a
		// quest's own bookcase still answers first.
		for _, name := range []string{"Bookcase", "Old Bookshelf"} {
			api.OnObjectInteractionNamed(name,
				map[string]plugins.ObjectInteractionHandler{"Search": searchBooks191})
		}
		api.OnObjectInteractionNamed("Shelf",
			map[string]plugins.ObjectInteractionHandler{"Search": searchShelf191})
		api.OnObjectInteractionNamed("Sacks",
			map[string]plugins.ObjectInteractionHandler{"Search": searchSacks191})
	},
}

func objectName191(event *plugins.ObjectInteractionEvent) string {
	if event == nil || event.Definition == nil {
		return ""
	}
	return event.Definition.Name()
}

func searchNothing191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage(fmt.Sprintf(
		"You search the %s, but find nothing of interest.",
		strings.ToLower(objectName191(event))))
	return true
}

func searchEmpty191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	for loc, entry := range crateByLoc191 {
		if cacheLoc191(loc) == event.ObjectID && event.ObjectID > 0 {
			if entry.mesbox {
				mesbox191(event.Player, entry.text)
			} else {
				event.Player.SendMessage(entry.text)
			}
			return true
		}
	}
	if text, ok := crateByName191[objectName191(event)]; ok {
		event.Player.SendMessage(text)
		return true
	}
	return searchNothing191(event)
}

func searchCrate191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	for _, crate := range produceCrates191 {
		if cacheLoc191(crate.loc) == event.ObjectID && event.ObjectID > 0 {
			p, tile := event.Player, event.Location
			p.SendMessage(fmt.Sprintf(
				"There are a lot of %s in the crate.", crate.many))
			queue := p.MovementQueue()
			queue.Reset(true)
			queue.SetBlockMovement(true)
			hold := queue.BlockMovementGeneration()
			schedule189("ScenerySearch", 4, func(int) bool {
				if queue.BlockMovementGeneration() == hold {
					queue.SetBlockMovement(false)
				}
				if p.IsRegistered() && besideTile191(p, tile) {
					if api := instance.api("ScenerySearch"); api != nil {
						api.SendMultiChatboxPrompt(p,
							fmt.Sprintf("Do you want to take a %s?", crate.one),
							"Yes.", func() { takeProduce191(p, crate, tile) },
							"No.", func() {})
					}
				}
				return true
			})
			return true
		}
	}
	return searchEmpty191(event)
}

func besideTile191(p *game.Player, tile game.Location) bool {
	at := p.Location()
	return !p.IsDying() && at.Z == tile.Z &&
		abs191(at.X-tile.X) <= 1 && abs191(at.Y-tile.Y) <= 1
}

func abs191(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func takeProduce191(p *game.Player, crate produceCrate191, tile game.Location) {
	if !besideTile191(p, tile) {
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage(fmt.Sprintf(
			"You do not have enough free space to take a %s.", crate.one))
		return
	}
	p.Inventory().Adds(cacheObj191(crate.item, -1), 1)
	p.Inventory().RefreshItems()
	p.SendMessage(fmt.Sprintf("You take a %s.", crate.one))
	p.PerformAnimation(cacheSeq190("human_pickuptable", -1), 0)
	sendSound191(p, 2582)
}

func searchHay191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	roll := randFloat191()
	switch {
	case roll < 0.1:
		if p.Inventory().GetFreeSlots() < 1 {
			p.SendMessage("You don't have enough inventory space.")
			return true
		}
		p.Inventory().Adds(1733, 1) // NEEDLE
		p.Inventory().RefreshItems()
		p.SendMessage("Wow! A needle! Now what are the chances of finding that?")
	case roll < 0.12:
		addPendingDamage191(p, 1)
		p.SendMessage("You prick your finger on a needle.")
	default:
		return searchNothing191(event)
	}
	return true
}

func searchMud191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !p.Inventory().Contains(952) { // SPADE
		mesbox191(p, "You need a spade to do that.")
		return true
	}
	if p.Inventory().GetFreeSlots() < 2 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p.PerformAnimation(cacheSeq190("human_dig", -1), 0)
	sendSound191(p, 1470)
	p.Inventory().Adds(24686, 1) // JOURNAL_PAGE
	p.Inventory().Adds(24688, 1) // ANCIENT_ARMOUR
	p.Inventory().RefreshItems()
	startDialogue191(p, game.NewDoubleItemStatementDialogue(
		0, 24686, 24688,
		"You find an old journal page and some ancient armour<br>in the mud. You take them both."))
	return true
}

func searchBooks191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	line := booksNothing191[int(randFloat191()*float64(len(booksNothing191)))%len(booksNothing191)]
	schedule189("ScenerySearch", 1, func(int) bool {
		if p.IsRegistered() {
			p.SendTypedMessage(105, "You search the books...", "")
			p.SendMessage(line)
		}
		return true
	})
	return true
}

func searchShelf191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil {
		return false
	}
	for _, loc := range []string{
		"fai_varrock_shelf_books", "fai_varrock_shelves_books",
	} {
		if cacheLoc191(loc) == event.ObjectID && event.ObjectID > 0 {
			return searchBooks191(event)
		}
	}
	return false
}

func searchSacks191(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		cacheLoc191("sacks") != event.ObjectID || event.ObjectID <= 0 {
		return false
	}
	event.Player.SendMessage("There's nothing interesting in these sacks.")
	return true
}

// --- EscapeCrystal ----------------------------------------------------

const (
	escapeCrystalFallbackID = 22517 // tob_teleport
	escapeSavedMessage      = "Your escape crystal saves you and is destroyed in the process."
)

func escapeCrystalID191() int {
	return cacheObj191("tob_teleport", escapeCrystalFallbackID)
}

type escapeSettings191 struct {
	afk, ring, teammates bool
	delay                int
}

var escapeLoginCycles191 sync.Map // *game.Player -> int64
var escapeEscapedCycles191 sync.Map

var EscapeCrystalPlugin = plugins.Plugin{
	Name:        "EscapeCrystal",
	Description: "The escape crystal: its Teleport option, and Auto-afk or the ring of life firing on a hit, outside the raids that claim it.",
	Register: func(api *plugins.Api) {
		instance.remember("EscapeCrystal", api)
		registerEscapeCrystal201(api)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				escapeLoginCycles191.Store(event.Player, cycle190("EscapeCrystal"))
			}
		})
		api.OnItemActionNamed("Escape crystal",
			map[string]plugins.ItemActionHandler{
				"Teleport": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					if escapeClaimed191(p) {
						return false
					}
					if escapeWears191(p) {
						p.SendMessage("You need to take the crystal off to teleport with it.")
						return true
					}
					escapeActivate191(p, "teleport", 0)
					return true
				},
			}, nil)
		api.OnCustomEvent("combat:damage-apply", func(payload any) {
			event, ok := payload.(*game.CombatDamageAppliedEvent)
			if !ok || event == nil || event.Target == nil || event.Hit == nil {
				return
			}
			p := event.Target.AsPlayer()
			if p == nil {
				return
			}
			if cycle, ok := escapeEscapedCycles191.Load(p); ok &&
				cycle.(int64) == cycle190("EscapeCrystal") {
				return
			}
			if !escapeCarries191(p) || escapeClaimed191(p) {
				return
			}
			damage := event.Hit.Damage()
			if damage < 0 {
				damage = 0
			}
			if damage >= p.Skills().CurrentLevel(game.SkillHitpoints) {
				return
			}
			settings := escapeSettingsOf191(p)
			cause := ""
			if escapeAfkFires191(p, settings) {
				cause = "afk"
			} else if escapeRingFires191(p, damage, settings) {
				cause = "ring"
			}
			if cause != "" && escapeActivate191(p, cause, damage) {
				event.Hit.SetDamage(0)
			}
		})
	},
}

func escapeWears191(p *game.Player) bool {
	return wornID(p, game.RingSlot) == escapeCrystalID191()
}

func escapeCarries191(p *game.Player) bool {
	return p.Inventory().Contains(escapeCrystalID191()) || escapeWears191(p)
}

func escapeUseUp191(p *game.Player) bool {
	id := escapeCrystalID191()
	if p.Inventory().Contains(id) {
		p.Inventory().Delete(id, 1)
		p.Inventory().RefreshItems()
		return true
	}
	if !escapeWears191(p) {
		return false
	}
	worn := p.Equipment().Get(game.RingSlot)
	if worn.Amount() > 1 {
		worn.SetAmount(worn.Amount() - 1)
	} else {
		p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
	}
	p.Equipment().RefreshItems()
	return true
}

func escapeSettingsOf191(p *game.Player) escapeSettings191 {
	request := map[string]any{
		"player": p, "afk": false, "delay": 30,
		"ring": false, "teammates": false,
	}
	instance.emit("EscapeCrystal", "escape-crystal:settings", request)
	settings := escapeSettings191{delay: 30}
	settings.afk, _ = request["afk"].(bool)
	settings.ring, _ = request["ring"].(bool)
	settings.teammates, _ = request["teammates"].(bool)
	if delay, ok := request["delay"].(int); ok {
		settings.delay = delay
	}
	return settings
}

func escapeAfkFires191(p *game.Player, settings escapeSettings191) bool {
	if !settings.afk || !escapeCarries191(p) {
		return false
	}
	if p.MovementQueue().IsMoving() {
		return false
	}
	now := cycle190("EscapeCrystal")
	login := int64(-11)
	if cycle, ok := escapeLoginCycles191.Load(p); ok {
		login = cycle.(int64)
	}
	if now-login <= 10 {
		return true
	}
	return float64(now-p.LastInputCycle)*0.6 >= float64(settings.delay)
}

func escapeRingFires191(p *game.Player, damage int, settings escapeSettings191) bool {
	if !settings.ring || !escapeWears191(p) {
		return false
	}
	max := p.Skills().MaxLevel(game.SkillHitpoints)
	after := p.Skills().CurrentLevel(game.SkillHitpoints) - damage
	return after > 0 && float64(after) <= float64(max)*0.1
}

func escapeClaimed191(p *game.Player) bool {
	request := map[string]any{"player": p, "claimed": false}
	instance.emit("EscapeCrystal", "escape-crystal:claimed", request)
	claimed, _ := request["claimed"].(bool)
	return claimed
}

func escapeWorksHere191(p *game.Player) bool {
	if level := wildernessLevel191(p); level > 0 && level <= 30 {
		return true
	}
	request := map[string]any{"player": p, "allowed": false}
	instance.emit("EscapeCrystal", "escape-crystal:anywhere", request)
	allowed, _ := request["allowed"].(bool)
	return allowed
}

func escapeSaved191(p *game.Player, cause string) {
	p.SendMessage(escapeSavedMessage)
	escapeEscapedCycles191.Store(p, cycle190("EscapeCrystal"))
	instance.emit("EscapeCrystal", "escape-crystal:escaped",
		map[string]any{"player": p, "cause": cause})
}

func escapeActivate191(p *game.Player, cause string, damage int) bool {
	if !escapeCarries191(p) {
		return false
	}
	request := map[string]any{
		"player": p, "cause": cause, "damage": damage,
		"handled": false, "escaped": false,
	}
	instance.emit("EscapeCrystal", "escape-crystal:escape", request)
	if handled, _ := request["handled"].(bool); handled {
		if escaped, _ := request["escaped"].(bool); !escaped {
			return false
		}
		escapeUseUp191(p)
		escapeSaved191(p, cause)
		return true
	}
	if !escapeWorksHere191(p) {
		if cause == "teleport" {
			p.SendMessage("You can't use the crystal here.")
		}
		return false
	}
	return escapeToRespawn191(p, cause)
}

func escapeToRespawn191(p *game.Player, cause string) bool {
	request := map[string]any{"player": p, "location": nil}
	instance.emit("EscapeCrystal", "respawn-point:location", request)
	destination := game.DefaultRespawnLocation
	if location, ok := request["location"].(game.Location); ok {
		destination = location
	} else if location, ok := request["location"].(*game.Location); ok && location != nil {
		destination = *location
	}
	if !game.CheckTeleportReqs(p, destination, 30, "") {
		return false
	}
	if cause != "teleport" {
		return escapeTo191(p, destination, cause)
	}
	escaped := false
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		escaped = escapeTo191(p, destination, cause)
	}, 30, game.TeleportConfirmOptions{Item: escapeCrystalID191()})
	return escaped
}

func escapeTo191(p *game.Player, destination game.Location, cause string) bool {
	if !escapeUseUp191(p) {
		return false
	}
	p.MovementQueue().Reset(true)
	respawn := map[string]any{
		"player": p, "killer": nil, "escape": true, "handled": false,
	}
	instance.emit("EscapeCrystal", "player:respawn", respawn)
	if handled, _ := respawn["handled"].(bool); !handled {
		p.SetLocation(destination)
	}
	escapeSaved191(p, cause)
	return true
}

// --- HomeTeleports ----------------------------------------------------

const (
	homeLastAttr     = "home-teleport:last-minute"
	homeUnlockedAttr = "home-teleport:animations-unlocked"
	homeTogglesAttr  = "home-teleport:animation-toggles"
)

type homeTeleport191 struct {
	book           string
	x, y           int
	width, height  int
	members        bool
	hasMembersFlag bool
}

var homes191 = map[string]homeTeleport191{
	"lumbridge home teleport": {book: "Standard spellbook", x: 3222, y: 3218},
	"edgeville home teleport": {book: "Ancient spellbook", x: 3087, y: 3501, width: 4, height: 4, members: true, hasMembersFlag: true},
	"lunar home teleport":     {book: "Lunar spellbook", x: 2094, y: 3913, members: true, hasMembersFlag: true},
	"arceuus home teleport":   {book: "Arceuus spellbook", x: 1698, y: 3880, width: 5, height: 5, members: true, hasMembersFlag: true},
}

type homeScroll191 struct {
	item, name, incantation string
	bit, varbit, animation  int
}

var homeScrolls191 = []homeScroll191{
	{"Twisted teleport scroll", "Leagues I - Twisted", "a Xerician incantation", 4, 10112, 8535},
	{"Trailblazer teleport scroll", "Leagues II - Trailblazer", "an incantation", 5, 11761, 8890},
	{"Shattered teleport scroll", "Leagues III - Shattered Relics", "an incantation", 6, 13343, 9247},
}

var HomeTeleportsPlugin = plugins.Plugin{
	Name:        "HomeTeleports",
	Description: "The free home teleport of the standard, Ancient, Lunar and Arceuus spellbooks, with the long cast and one shared 30-minute cooldown.",
	Config: map[string]plugins.ConfigDeclaration{
		"HomeTeleports:cooldownMinutes": {
			Type: "number", Label: "Home teleport cooldown (minutes)",
			Default: 30, HasDefault: true,
			Help: "Minutes between home teleports, shared by every spellbook. 30 as in OSRS; 0 removes the cooldown. The spellbook greys the spell for the same time.",
		},
	},
	Register: func(api *plugins.Api) {
		instance.remember("HomeTeleports", api)
		api.PersistAttribute(homeLastAttr, 0)
		api.PersistAttribute(homeUnlockedAttr, 0)
		api.PersistAttribute(homeTogglesAttr, 1)
		api.OnInterfaceActionClick(homeInterface191)
		for _, scroll := range homeScrolls191 {
			scroll := scroll
			api.OnItemActionNamed(scroll.item,
				map[string]plugins.ItemActionHandler{
					"Read": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						readHomeScroll191(event.Player, scroll, event.ItemID)
						return true
					},
				}, nil)
		}
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				sendHomeState191(event.Player)
			}
		})
		api.OnCustomEvent("adminpanel:teleport-destinations",
			func(payload any) {
				request, ok := payload.(map[string]any)
				if !ok {
					return
				}
				list, _ := request["list"].([]any)
				for key, home := range homes191 {
					name := key
					if home.width > 0 || home.height > 0 {
						name = key + " (landing area origin)"
					}
					list = append(list, map[string]any{
						"path": []string{"Spellbooks", home.book},
						"key":  key, "name": name,
						"tile": []int{home.x, home.y, 0},
					})
				}
				request["list"] = list
			})
	},
}

func homeCooldown191() int {
	api := instance.api("HomeTeleports")
	if api == nil {
		return 30
	}
	switch value := api.GetPluginConfig(
		"HomeTeleports:cooldownMinutes", 30).(type) {
	case int:
		if value >= 0 {
			return value
		}
	case float64:
		if value >= 0 && value == math.Trunc(value) {
			return int(value)
		}
	}
	return 30
}

func homeMinutesLeft191(last, cooldown, now int64) int64 {
	if last <= 0 {
		return 0
	}
	left := int64(cooldown) - (now - last)
	if left < 0 {
		return 0
	}
	return left
}

func homeClientMinute191(minute int64, cooldown int) int64 {
	return minute - int64(30-cooldown)
}

func homeSpellName191(event *plugins.InterfaceActionClickEvent) string {
	if cacheDefs == nil || event == nil {
		return ""
	}
	itemID := -1
	if event.HasItemID {
		itemID = event.ItemID
	}
	if name, ok := cacheDefs.GetSpellName(event.ButtonID, itemID); ok {
		return strings.ToLower(name)
	}
	if event.HasGroupID && event.HasChildID {
		packed := (event.GroupID << 16) | (event.ChildID & 0xffff)
		if name, ok := cacheDefs.GetSpellName(packed, itemID); ok {
			return strings.ToLower(name)
		}
	}
	return ""
}

func homeInterface191(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Animation picker toggle (group 525, child 8).
	if event.HasGroupID && event.GroupID == 525 &&
		event.HasChildID && event.ChildID == 8 {
		op := 1
		if event.HasOpID {
			op = event.OpID
		}
		if op != 1 || !event.HasSlot || event.Slot < 0 || event.Slot > 10 {
			return
		}
		event.Handled = true
		toggles := attrInt188(p, homeTogglesAttr)
		if p.GetAttribute(homeTogglesAttr) == nil {
			toggles = 1
		}
		next := toggles ^ (1 << event.Slot)
		if next <= 0 || (event.Slot > 0 &&
			attrInt188(p, homeUnlockedAttr)&(1<<event.Slot) == 0) {
			return
		}
		p.SetAttribute(homeTogglesAttr, next)
		sendConfig191(p, 4560, next)
		return
	}
	home, ok := homes191[homeSpellName191(event)]
	if !ok {
		return
	}
	event.Handled = true
	op := 1
	if event.HasOpID {
		op = event.OpID
	} else if event.Action != 0 {
		op = event.Action
	}
	if op == 10 {
		sendConfig191(p, 4559, 4093)
		toggles := attrInt188(p, homeTogglesAttr)
		if p.GetAttribute(homeTogglesAttr) == nil {
			toggles = 1
		}
		sendConfig191(p, 4560, toggles)
		if sender, ok := p.Session.(interface{ SendInterface(int) }); ok {
			sender.SendInterface(525)
		}
		if sender, ok := p.Session.(interface {
			SendInterfaceFlagsRange(int, int, int, int)
		}); ok {
			sender.SendInterfaceFlagsRange((525<<16)|8, 0, 10, 1<<1)
		}
		if sender, ok := p.Session.(interface {
			SendClientScript(int, ...game.ClientScriptArg)
		}); ok {
			sender.SendClientScript(7707)
		}
		return
	}
	if op != 1 {
		return
	}
	now := time.Now().Unix() / 60
	if left := homeMinutesLeft191(
		int64(attrNumber(p.GetAttribute(homeLastAttr))),
		int64(homeCooldown191()), now); left > 0 {
		p.SendMessage(fmt.Sprintf(
			"You need to wait another %d minutes to cast this spell.", left))
		return
	}
	if home.hasMembersFlag && home.members {
		if api := instance.api("HomeTeleports"); api != nil &&
			!api.MembersWorld() {
			p.SendMessage("You need to be on a members' world to use this spell.")
			return
		}
	}
	destination := game.Location{X: home.x, Y: home.y}
	if home.width > 0 {
		destination.X += int(randFloat191() * float64(home.width))
	}
	if home.height > 0 {
		destination.Y += int(randFloat191() * float64(home.height))
	}
	if !game.CheckTeleportReqs(p, destination, game.DefaultWildernessLevelLimit, "") {
		return
	}
	if game.InCombat(&p.Mobile) {
		p.SendMessage("You can't use this spell during combat.")
		return
	}
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		if game.InCombat(&p.Mobile) {
			p.SendMessage("You can't use this spell during combat.")
			return
		}
		startHomeCast191(p, destination, func() {
			instance.emit("HomeTeleports", "magic:home-teleport-landed",
				map[string]any{"player": p, "to": destination})
			minute := time.Now().Unix() / 60
			p.SetAttribute(homeLastAttr, int(minute))
			sendConfig191(p, 892,
				int(homeClientMinute191(minute, homeCooldown191())))
		})
	}, game.DefaultWildernessLevelLimit, game.TeleportConfirmOptions{})
}

// startHomeCast191 is the long home cast: chalk circle at
// tick 1, sitting at 7, book at 13, reciting at 17, lock
// at 21, land at 24 (upstream HomeTeleportSequence).
func startHomeCast191(p *game.Player, destination game.Location, landed func()) {
	if p.MovementQueue() != nil && p.MovementQueue().Size() > 0 {
		sendVarbit191(p, 12393, 0)
		return
	}
	start := p.Location()
	sendVarbit191(p, 12393, 0)
	steps := []struct {
		tick, anim, graphic, height, sound int
	}{
		{1, 4847, 800, 0, 193},
		{7, 4850, -1, 0, 196},
		{13, 4853, 802, 0, 194},
		{17, 4855, 803, -10, 195},
		{21, 4857, 804, 0, 0},
	}
	for _, step := range steps {
		step := step
		schedule189("HomeTeleports", step.tick, func(int) bool {
			if !p.IsRegistered() || !p.Location().Equals(start) {
				return true
			}
			if step.graphic >= 0 {
				p.PerformGraphic(step.graphic, step.height, 0)
			}
			p.PerformAnimation(step.anim, 0)
			if step.sound > 0 {
				sendSound191(p, step.sound)
			}
			if step.tick == 21 {
				sendVarbit191(p, 12393, 1)
				if queue := p.MovementQueue(); queue != nil {
					queue.SetBlockMovement(true)
					queue.Reset(true)
				}
			}
			return true
		})
	}
	schedule189("HomeTeleports", 24, func(int) bool {
		sendVarbit191(p, 12393, 0)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
			queue.Reset(true)
		}
		from := p.Location()
		p.SetLocation(destination)
		instance.emit("HomeTeleports", "teleport:landed",
			map[string]any{"player": p, "from": from,
				"fromInstance": p.PrivateArea() != nil,
				"to":           destination})
		if landed != nil {
			landed()
		}
		return true
	})
}

func readHomeScroll191(p *game.Player, scroll homeScroll191, itemID int) {
	unlocked := attrInt188(p, homeUnlockedAttr)
	if unlocked&(1<<scroll.bit) != 0 {
		startDialogue191(p, game.NewItemStatementDialogue(0, itemID,
			fmt.Sprintf("This scroll contains %s which unlocks the %s home teleport animation. However you have already unlocked this animation.",
				scroll.incantation, scroll.name)))
		return
	}
	option := game.NewOptionDialogue(1, recoilOptionAction{
		fn: func(chosen game.DialogueOption) {
			removeInterface191(p)
			if chosen != 1 || !p.Inventory().Contains(itemID) {
				return
			}
			p.Inventory().DeleteNumber(itemID, 1)
			p.Inventory().RefreshItems()
			p.PerformAnimation(scroll.animation, 0)
			p.SetAttribute(homeUnlockedAttr,
				attrInt188(p, homeUnlockedAttr)|(1<<scroll.bit))
			sendVarbit191(p, scroll.varbit, 1)
		}}, "Yes.", "No.")
	option.SetTitle("Would you like to learn the incantation?")
	startDialogue191(p,
		game.NewItemStatementDialogue(0, itemID,
			fmt.Sprintf("This scroll contains %s which will unlock a new home teleport animation.",
				scroll.incantation)),
		option)
}

func sendHomeState191(p *game.Player) {
	if minute := attrNumber(p.GetAttribute(homeLastAttr)); minute > 0 {
		sendConfig191(p, 892,
			int(homeClientMinute191(int64(minute), homeCooldown191())))
	}
	toggles := attrInt188(p, homeTogglesAttr)
	if p.GetAttribute(homeTogglesAttr) == nil {
		toggles = 1
	}
	sendConfig191(p, 4560, toggles)
	unlocked := attrInt188(p, homeUnlockedAttr)
	for _, scroll := range homeScrolls191 {
		if unlocked&(1<<scroll.bit) != 0 {
			sendVarbit191(p, scroll.varbit, 1)
		}
	}
}

func sendSound191(p *game.Player, sound int) {
	game.SendSoundEffect(p, sound, 1, 0, 1)
}

func addPendingDamage191(p *game.Player, damage int) {
	if p == nil || p.GetCombat() == nil || p.GetCombat().HitQueue() == nil {
		return
	}
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

func wildernessLevel191(p *game.Player) int {
	if p == nil {
		return 0
	}
	var wilderness *game.Wilderness
	at := p.Location()
	return wilderness.LevelAt(at.X, at.Y)
}

func sendConfig191(p *game.Player, varp, value int) {
	if p != nil && p.Session != nil {
		if sender, ok := p.Session.(interface{ SendVarp(int, int) }); ok {
			sender.SendVarp(varp, value)
		}
	}
}

func sendVarbit191(p *game.Player, varbit, value int) {
	if p != nil && p.Session != nil {
		if sender, ok := p.Session.(interface{ SendVarbit(int, int) }); ok {
			sender.SendVarbit(varbit, value)
		}
	}
}
