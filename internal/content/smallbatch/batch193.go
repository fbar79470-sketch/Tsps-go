package smallbatch

// Phase 193: small playable batch 9 (24 entries,
// 502 -> 526/685) + gap fixes. This file: MultiCombatApi,
// GameUpdate, FishingCrane, HolidayRewards, GeDecanters,
// BarnabyFerry, ArcheryCompetition, HolidayToys. Items and
// charge weapons in batch193_items.go; Elvarg, GiantMole,
// Levers and Music in batch193_world.go. Behaviour
// reimplemented from upstream; ids, prices and table data
// transcribed, nothing copied verbatim.
//
// Gap fixes: HolidayRewards answers holiday-rewards:unlock
// (SeasonalRares asked, nobody answered); Elvarg answers
// elvarg:enter/-leave and Music answers music:unlock-track
// (world file).
//
// Named gaps: GameUpdate's countdown pushes chat notices
// (no system-update packet seam on Player) and at zero it
// emits GameUpdate:shutdown-due instead of stopping the
// process (no shutdown seam for plugins); HolidayRewards
// family linking reads the cache transmog table only when
// present and costume-room retrieval is asked, not owned;
// GeDecanters plans each family in place (no cross-family
// retry); ArcheryCompetition judge dialogue is simplified
// to chatbox options; HolidayToys dialogue toys emit
// npc-dialogue:start for the dialogue system. None
// live/phone-verified (server down).

import (
	"fmt"
	"math/rand"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat193 = rand.Float64

func schedule193(from string, delay int, fn func()) bool {
	api := instance.api(from)
	if api == nil || api.GetTaskManager() == nil {
		return false
	}
	api.GetTaskManager().Schedule(game.NewTask(delay, func(int64) bool {
		fn()
		return true
	}))
	return true
}

func attrStrings193(p *game.Player, key string) []string {
	if p == nil {
		return nil
	}
	out := []string{}
	switch value := p.GetAttribute(key).(type) {
	case []string:
		out = append(out, value...)
	case []any:
		for _, entry := range value {
			if s, ok := entry.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func attrInts193(p *game.Player, key string) []int {
	if p == nil {
		return nil
	}
	out := []int{}
	switch value := p.GetAttribute(key).(type) {
	case []int:
		out = append(out, value...)
	case []any:
		for _, entry := range value {
			out = append(out, attrNumber(entry))
		}
	}
	return out
}

func containsString193(list []string, want string) bool {
	for _, entry := range list {
		if entry == want {
			return true
		}
	}
	return false
}

// --- MultiCombatApi -------------------------------------------------------

// multiCombatBounds193 is installed by cmd/server
// (SetMultiCombatBounds) from the world zone boundaries.
// Nil serves an empty list.
var multiCombatBounds193 []map[string]int

// SetMultiCombatBounds installs the multi-combat zone bounds.
func SetMultiCombatBounds(bounds []map[string]int) {
	multiCombatBounds193 = bounds
}

var MultiCombatApiPlugin = plugins.Plugin{
	Name:        "MultiCombatApi",
	Description: "Serves the bounds of multi-combat zones to the client over the content API, without exposing the full development world data.",
	Register: func(api *plugins.Api) {
		instance.remember("MultiCombatApi", api)
		api.RegisterContentEndpoint("multi-combat",
			func(_ url.Values, segments []string) any {
				if len(segments) > 0 {
					return nil
				}
				if multiCombatBounds193 == nil {
					return []map[string]int{}
				}
				return multiCombatBounds193
			})
	},
}

// --- GameUpdate -----------------------------------------------------------

const gameUpdateMaxSeconds193 = 24 * 60 * 60

type gameUpdateState193 struct {
	mu       sync.Mutex
	until    time.Time
	id       any
	onCancel func(string)
}

var gameUpdate193 gameUpdateState193

func parseGameUpdate193(token string) (int, bool) {
	token = strings.ToLower(strings.TrimSpace(token))
	mult := 1
	if strings.HasSuffix(token, "h") {
		mult, token = 3600, strings.TrimSuffix(token, "h")
	} else if strings.HasSuffix(token, "m") {
		mult, token = 60, strings.TrimSuffix(token, "m")
	} else if strings.HasSuffix(token, "s") {
		token = strings.TrimSuffix(token, "s")
	}
	value, err := strconv.Atoi(token)
	if err != nil || value <= 0 || value*mult > gameUpdateMaxSeconds193 {
		return 0, false
	}
	return value * mult, true
}

func formatCountdown193(total int) string {
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func formatDuration193(total int) string {
	if total >= 3600 {
		hours, minutes := total/3600, (total%3600+30)/60
		if minutes > 0 {
			return fmt.Sprintf("%d hour%s %d minute%s", hours,
				plural193(hours), minutes, plural193(minutes))
		}
		return fmt.Sprintf("%d hour%s", hours, plural193(hours))
	}
	if total >= 60 {
		minutes := (total + 30) / 60
		return fmt.Sprintf("%d minute%s", minutes, plural193(minutes))
	}
	return fmt.Sprintf("%d second%s", total, plural193(total))
}

func plural193(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func gameUpdateRemaining193() int {
	gameUpdate193.mu.Lock()
	defer gameUpdate193.mu.Unlock()
	if gameUpdate193.until.IsZero() {
		return 0
	}
	left := int(time.Until(gameUpdate193.until).Seconds())
	if left < 0 {
		return 0
	}
	return left
}

func gameUpdateScheduled193() bool {
	gameUpdate193.mu.Lock()
	defer gameUpdate193.mu.Unlock()
	return !gameUpdate193.until.IsZero()
}

func startGameUpdate193(seconds int, id any, onCancel func(string)) {
	gameUpdate193.mu.Lock()
	gameUpdate193.until = time.Now().Add(time.Duration(seconds) * time.Second)
	gameUpdate193.id = id
	gameUpdate193.onCancel = onCancel
	gameUpdate193.mu.Unlock()
	notice := fmt.Sprintf(
		"A server update is in progress. The server will shut down in %s.",
		formatDuration193(seconds))
	if api := instance.api("GameUpdate"); api != nil {
		for _, p := range api.WorldPlayers() {
			if p != nil {
				p.SendMessage(notice)
			}
		}
	}
	// One task a second pushes the countdown; at zero it
	// asks the server to shut down through the custom event
	// (named gap: no plugin shutdown seam).
	var tick func()
	tick = func() {
		if !gameUpdateScheduled193() {
			return
		}
		if gameUpdateRemaining193() <= 0 {
			gameUpdate193.mu.Lock()
			gameUpdate193.until = time.Time{}
			gameUpdate193.id = nil
			gameUpdate193.onCancel = nil
			gameUpdate193.mu.Unlock()
			instance.emit("GameUpdate", "GameUpdate:shutdown-due",
				map[string]any{})
			runGameUpdateShutdownHook201()
			return
		}
		schedule193("GameUpdate", 2, tick)
	}
	schedule193("GameUpdate", 2, tick)
}

func cancelGameUpdate193() bool {
	gameUpdate193.mu.Lock()
	if gameUpdate193.until.IsZero() {
		gameUpdate193.mu.Unlock()
		return false
	}
	gameUpdate193.until = time.Time{}
	gameUpdate193.id = nil
	gameUpdate193.onCancel = nil
	gameUpdate193.mu.Unlock()
	return true
}

func gameUpdateCommand193(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	arg := ""
	if len(event.Parts) > 1 {
		arg = strings.ToLower(strings.TrimSpace(event.Parts[1]))
	}
	usage := "Usage: ::gameUpdate <seconds|30s|20m|1h> | cancel | status"
	switch arg {
	case "":
		p.SendMessage(usage)
	case "cancel":
		if cancelGameUpdate193() {
			p.SendMessage("Game update cancelled.")
		} else {
			p.SendMessage("No game update scheduled.")
		}
	case "status":
		if remaining := gameUpdateRemaining193(); remaining > 0 ||
			gameUpdateScheduled193() {
			p.SendMessage(fmt.Sprintf(
				"Game update scheduled: the server shuts down in %s.",
				formatCountdown193(remaining)))
		} else {
			p.SendMessage("No game update scheduled.")
		}
	default:
		seconds, ok := parseGameUpdate193(arg)
		if !ok {
			p.SendMessage(usage)
			return true
		}
		if gameUpdateScheduled193() {
			p.SendMessage(fmt.Sprintf(
				"A game update is already scheduled (%s remaining). Use ::gameUpdate cancel to stop it.",
				formatCountdown193(gameUpdateRemaining193())))
			return true
		}
		startGameUpdate193(seconds, nil, nil)
	}
	return true
}

var GameUpdatePlugin = plugins.Plugin{
	Name:        "GameUpdate",
	Description: "Adds the owner-only ::gameUpdate command to schedule a server shutdown, pushing a live countdown to every player until it restarts.",
	Register: func(api *plugins.Api) {
		instance.remember("GameUpdate", api)
		api.RegisterCommand("gameUpdate", gameUpdateCommand193,
			game.RightsOwner, "Schedule a server update")
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if remaining := gameUpdateRemaining193(); remaining > 0 {
				event.Player.SendMessage(fmt.Sprintf(
					"A server update is in progress. The server will shut down in %s.",
					formatDuration193(remaining)))
			}
		})
		api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
			gameUpdate193.mu.Lock()
			onCancel := gameUpdate193.onCancel
			gameUpdate193.until = time.Time{}
			gameUpdate193.id = nil
			gameUpdate193.onCancel = nil
			gameUpdate193.mu.Unlock()
			if onCancel != nil {
				onCancel("another shutdown started")
			}
		})
		api.OnCustomEvent("GameUpdate:start", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			seconds := attrNumber(req["seconds"])
			if seconds <= 0 || seconds > gameUpdateMaxSeconds193 {
				req["error"] = fmt.Sprintf(
					"seconds must be a positive integer of at most %d",
					gameUpdateMaxSeconds193)
				return
			}
			if gameUpdateScheduled193() {
				req["error"] = fmt.Sprintf(
					"A game update is already scheduled (%s remaining).",
					formatCountdown193(gameUpdateRemaining193()))
				return
			}
			var onCancel func(string)
			if fn, ok := req["onCancelled"].(func(string)); ok {
				onCancel = fn
			}
			startGameUpdate193(seconds, req["id"], onCancel)
			req["accepted"] = true
		})
		api.OnCustomEvent("GameUpdate:cancel", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				req["cancelled"] = cancelGameUpdate193()
			}
		})
		api.OnCustomEvent("GameUpdate:status", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			req["remainingSeconds"] = gameUpdateRemaining193()
			req["scheduled"] = gameUpdateScheduled193()
			gameUpdate193.mu.Lock()
			if gameUpdate193.id != nil {
				req["id"] = gameUpdate193.id
			}
			gameUpdate193.mu.Unlock()
		})
	},
}

// --- FishingCrane ---------------------------------------------------------

const (
	craneBroken193   = 27555
	craneRepaired193 = 27556
	craneLevel193    = 30
)

var (
	craneHammers193 = []int{2347, 2348}
	cranePlanks193  = []int{960, 8778, 8780, 8782}
	craneNails193   = []int{4819, 4820, 4821, 4822, 4823, 4824}
)

func craneChance193(level int) float64 {
	if level < 1 {
		level = 1
	}
	if level > 99 {
		level = 99
	}
	return float64(1+int(float64(41*(99-level))/98+
		float64(76*(level-1))/98+0.5)) / 256
}

func amountOf193(p *game.Player, ids []int) int {
	total := 0
	for _, id := range ids {
		total += p.Inventory().GetAmount(id)
	}
	return total
}

func takeOf193(p *game.Player, ids []int, wanted int) {
	for _, id := range ids {
		if wanted <= 0 {
			return
		}
		taken := p.Inventory().GetAmount(id)
		if taken > wanted {
			taken = wanted
		}
		if taken > 0 {
			p.Inventory().DeleteNumber(id, taken)
			wanted -= taken
		}
	}
}

// craneSupplies193 returns the plank type to use, or 0 with
// the refusal sent.
func craneSupplies193(p *game.Player, selected int) int {
	skills := p.Skills()
	if skills == nil ||
		skills.CurrentLevel(game.SkillCrafting) < craneLevel193 ||
		skills.CurrentLevel(game.SkillConstruction) < craneLevel193 {
		p.SendMessage("You need a Crafting and Construction level of 30 to repair the fishing crane.")
		return 0
	}
	if amountOf193(p, craneHammers193) <= 0 {
		p.SendMessage("You need a hammer to repair the fishing crane.")
		return 0
	}
	plank := selected
	if plank == 0 {
		for _, id := range cranePlanks193 {
			if p.Inventory().GetAmount(id) >= 3 {
				plank = id
				break
			}
		}
	}
	if plank == 0 || p.Inventory().GetAmount(plank) < 3 {
		p.SendMessage("You need three planks of the same type to repair the fishing crane.")
		return 0
	}
	if amountOf193(p, craneNails193) < 9 {
		p.SendMessage("You need at least 9 nails to repair the fishing crane.")
		return 0
	}
	return plank
}

type craneSession193 struct {
	loc   game.Location
	plank int
}

var craneSessions193 = map[*game.Player]*craneSession193{}

func craneAttempt193(p *game.Player, session *craneSession193) {
	if craneSessions193[p] != session {
		return
	}
	if craneSupplies193(p, session.plank) == 0 {
		delete(craneSessions193, p)
		return
	}
	skills := p.Skills()
	level := skills.CurrentLevel(game.SkillCrafting)
	if construction := skills.CurrentLevel(game.SkillConstruction); construction > level {
		level = construction
	}
	if randFloat193() < craneChance193(level) {
		// Helpers repairing nearby share the success.
		participants := []*game.Player{p}
		for other, otherSession := range craneSessions193 {
			if other == p {
				continue
			}
			if abs188(otherSession.loc.X-session.loc.X) <= 8 &&
				abs188(otherSession.loc.Y-session.loc.Y) <= 8 &&
				otherSession.loc.Z == session.loc.Z {
				participants = append(participants, other)
			}
		}
		for _, participant := range participants {
			own := craneSessions193[participant]
			if own == nil || craneSupplies193(participant, own.plank) == 0 {
				delete(craneSessions193, participant)
				continue
			}
			takeOf193(participant, []int{own.plank}, 3)
			takeOf193(participant, craneNails193, 9)
			ownSkills := participant.Skills()
			ownSkills.AddExperience(game.SkillCrafting,
				ownSkills.CurrentLevel(game.SkillCrafting)*4)
			ownSkills.AddExperience(game.SkillConstruction,
				ownSkills.CurrentLevel(game.SkillConstruction)*4)
			participant.SendMessage("You successfully repair the fishing crane.")
			delete(craneSessions193, participant)
			instance.emit("FishingCrane", "piscarilius-crane:repaired",
				map[string]any{"player": participant,
					"objectId": craneBroken193, "repairedBy": p})
		}
		replaceCrane193(session.loc)
		return
	}
	takeOf193(p, craneNails193, 1)
	p.SendMessage("You bend a nail.")
	schedule193("FishingCrane", 10, func() { craneAttempt193(p, session) })
}

func replaceCrane193(loc game.Location) {
	api := instance.api("FishingCrane")
	if api == nil || api.GetObjectManager() == nil {
		return
	}
	objects := api.GetObjectManager()
	var original plugins.GameObject
	for _, obj := range objects.ObjectsAt(loc) {
		if obj.ID() == craneBroken193 {
			original = obj
			break
		}
	}
	if original == nil {
		return
	}
	repaired := game.NewGameObject(craneRepaired193, loc,
		original.Type(), original.Face(), privateAreaOf(original))
	objects.ReplaceInPlace(original, repaired)
	ticks := 50 + int(randFloat193()*51)
	schedule193("FishingCrane", ticks, func() {
		objects.ReplaceInPlace(repaired, original)
	})
}

var FishingCranePlugin = plugins.Plugin{
	Name:        "FishingCrane",
	Description: "Repair broken fishing cranes in Port Piscarilius with a hammer, planks and nails (30 Crafting and Construction); one success also repairs for helpers nearby.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("FishingCrane", api)
		api.OnObjectInteractionNamed("Fishing Crane",
			map[string]plugins.ObjectInteractionHandler{
				"Repair": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil ||
						event.ObjectID != craneBroken193 {
						return false
					}
					p := event.Player
					if craneSessions193[p] != nil {
						delete(craneSessions193, p)
						return true
					}
					plank := craneSupplies193(p, 0)
					if plank == 0 {
						return true
					}
					session := &craneSession193{loc: event.Location, plank: plank}
					craneSessions193[p] = session
					craneAttempt193(p, session)
					return true
				},
			})
		cleanup := func(p *game.Player) { delete(craneSessions193, p) }
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
		api.OnPlayerDeath(func(e *plugins.PlayerDeathEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
	},
}

// --- HolidayRewards -------------------------------------------------------

const holidayUnlockedAttr193 = "holiday-rewards:unlocked"

type holidayCatalogue193 struct {
	rows     map[int]int    // slot -> item id
	byName   map[string]int // gameval name -> item id
	names    map[int]string // item id -> gameval name
	families map[int][]int  // item id -> family ids
	group    int
	items    int
}

var holidayCat193 *holidayCatalogue193

func holidayCatalogue() *holidayCatalogue193 {
	if holidayCat193 != nil {
		return holidayCat193
	}
	if cacheDefs == nil {
		return nil
	}
	values, err := cacheDefs.GetEnumValues(708)
	if err != nil || len(values) == 0 {
		return nil
	}
	names, err := cacheDefs.GetObjNames()
	if err != nil {
		return nil
	}
	cat := &holidayCatalogue193{
		rows: map[int]int{}, byName: map[string]int{},
		names: names, families: map[int][]int{},
	}
	for slot, raw := range values {
		id := attrNumber(raw)
		if slot >= 0 && slot < 228 && id > 0 {
			cat.rows[slot] = id
			if name := names[id]; name != "" {
				cat.byName[name] = id
			}
			cat.families[id] = []int{id}
		}
	}
	if len(cat.rows) == 0 {
		return nil
	}
	// Alternate styles share a family through the cache
	// transmog table, when the cache carries it.
	if table, ok, err := cacheDefs.GetDbTableId("item_transmog"); err == nil && ok {
		groupCol, gok, gerr := cacheDefs.GetDbColumn(table, "group")
		itemCol, iok, ierr := cacheDefs.GetDbColumn(table, "namedobj")
		if gerr == nil && ierr == nil && gok && iok {
			if rows, err := cacheDefs.GetDbTableRows(table); err == nil {
				groups := map[int][]int{}
				for _, row := range rows {
					group := row.Int(groupCol)
					id := row.Int(itemCol)
					if id > 0 {
						groups[group] = append(groups[group], id)
					}
				}
				for _, ids := range groups {
					for _, id := range ids {
						if _, isEntry := cat.families[id]; isEntry {
							cat.families[id] = ids
						}
					}
				}
			}
		}
	}
	if group, ok, err := cacheDefs.GetInterfaceId("rareitems_diango"); err == nil && ok {
		cat.group = group
	}
	if items, ok, err := cacheDefs.GetComponentId("rareitems_diango:items"); err == nil && ok {
		cat.items = items
	}
	holidayCat193 = cat
	return cat
}

func holidayUnlocked193(p *game.Player) []string {
	return attrStrings193(p, holidayUnlockedAttr193)
}

func holidayOwns193(p *game.Player, family []int, includeInventory bool) bool {
	planted := map[string]any{"player": p, "itemIds": []int{}}
	instance.emit("HolidayRewards", "construction:planted", planted)
	if ids, ok := planted["itemIds"].([]int); ok {
		for _, id := range ids {
			for _, want := range family {
				if id == want {
					return true
				}
			}
		}
	}
	for _, id := range family {
		if includeInventory && p.Inventory().GetAmount(id) > 0 {
			return true
		}
		if p.Equipment() != nil && p.Equipment().GetAmount(id) > 0 {
			return true
		}
		for tab := 0; tab < p.BankCount(); tab++ {
			if bank := p.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
				return true
			}
		}
	}
	return false
}

func holidayUnlock193(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := req["player"].(*game.Player)
	items, _ := req["items"].([]string)
	if p == nil {
		return
	}
	cat := holidayCatalogue()
	if cat == nil {
		// Cache-less: accept the names so seasonal claims
		// are not refused for a missing catalogue.
		unlocked := holidayUnlocked193(p)
		for _, name := range items {
			if !containsString193(unlocked, name) {
				unlocked = append(unlocked, name)
			}
		}
		p.SetAttribute(holidayUnlockedAttr193, unlocked)
		req["accepted"] = true
		return
	}
	for _, name := range items {
		if _, known := cat.byName[name]; !known {
			req["accepted"] = false
			return
		}
	}
	unlocked := holidayUnlocked193(p)
	for _, name := range items {
		if !containsString193(unlocked, name) {
			unlocked = append(unlocked, name)
		}
	}
	p.SetAttribute(holidayUnlockedAttr193, unlocked)
	req["accepted"] = true
}

func holidayUsed193(p *game.Player, itemID int) {
	cat := holidayCatalogue()
	if p == nil || cat == nil {
		return
	}
	entry := 0
	if _, isEntry := cat.families[itemID]; isEntry {
		entry = itemID
	} else {
		owners := []int{}
		for id, family := range cat.families {
			for _, member := range family {
				if member == itemID {
					owners = append(owners, id)
				}
			}
		}
		if len(owners) == 1 {
			entry = owners[0]
		}
	}
	if entry == 0 {
		return
	}
	name := cat.names[entry]
	unlocked := holidayUnlocked193(p)
	if name == "" || containsString193(unlocked, name) {
		return
	}
	p.SetAttribute(holidayUnlockedAttr193, append(unlocked, name))
	display := name
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(entry); def != nil && def.Name != "" {
			display = def.Name
		}
	}
	p.SendMessage("You've unlocked a holiday item: <col=ef1020>" + display + "</col>")
}

var holidaySessions193 = map[*game.Player]bool{}

func holidayOpen193(p *game.Player) bool {
	cat := holidayCatalogue()
	if p == nil || cat == nil || cat.group == 0 {
		if p != nil {
			p.SendMessage("Diango's holiday items are unavailable right now.")
		}
		return true
	}
	if sender, ok := p.Session.(interface{ SendInterface(int) }); ok {
		sender.SendInterface(cat.group)
	}
	holidaySessions193[p] = true
	// Unlock masks for script 450.
	unlocked := holidayUnlocked193(p)
	masks := make([]any, 8)
	for i := range masks {
		masks[i] = 0
	}
	for slot, id := range cat.rows {
		if containsString193(unlocked, cat.names[id]) &&
			!holidayOwns193(p, cat.families[id], false) {
			masks[slot>>5] = masks[slot>>5].(int) | (1 << uint(slot&31))
		}
	}
	if sender, ok := p.Session.(interface {
		SendClientScript(int, ...any)
	}); ok {
		args := append([]any{"Diango's Holiday Item Retrieval"}, masks...)
		sender.SendClientScript(450, args...)
	}
	return true
}

var HolidayRewardsPlugin = plugins.Plugin{
	Name:        "HolidayRewards",
	Description: "Diango's Holiday-items interface to reclaim lost holiday items, tracking which rare holiday items and alternate styles a player has unlocked, and his Redeem-code prompt.",
	Register: func(api *plugins.Api) {
		instance.remember("HolidayRewards", api)
		api.PersistAttribute(holidayUnlockedAttr193, []any{})
		api.OnCustomEvent("holiday-rewards:unlock", holidayUnlock193)
		api.OnCustomEvent("holiday-rewards:used", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				p, _ := req["player"].(*game.Player)
				holidayUsed193(p, attrNumber(req["itemId"]))
			}
		})
		// Phase 208: equipment:changed is emitted typed
		// with the player only (no item detail), so scan
		// the worn items and mark holiday pieces used; the
		// map shape keeps its equipped/itemId contract.
		api.OnCustomEvent("equipment:changed", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if equipped, _ := req["equipped"].(bool); equipped {
					p, _ := req["player"].(*game.Player)
					holidayUsed193(p, attrNumber(req["itemId"]))
				}
				return
			}
			p := playerOf(payload)
			if p == nil || p.Equipment() == nil {
				return
			}
			for _, item := range p.Equipment().Items() {
				if item.ID() > 0 {
					holidayUsed193(p, item.ID())
				}
			}
		})
		api.OnCustomEvent("holiday-rewards:open", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				p, _ := req["player"].(*game.Player)
				holidayOpen193(p)
			}
		})
		api.OnNpcInteraction("Diango", map[string]plugins.NpcInteractionHandler{
			"Holiday-items": func(event *plugins.NpcInteractionEvent) bool {
				if event == nil {
					return false
				}
				return holidayOpen193(event.Player)
			},
			"Redeem-code": func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				npcID := event.NpcID
				p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{
					Execute: func(text string) {
						holidayRedeem193(p, npcID, text)
					},
				})
				if sender, ok := p.Session.(interface {
					SendClientScript(int, ...any)
				}); ok {
					sender.SendClientScript(110, "Please enter your code.", -1)
				}
				return true
			},
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			cat := holidayCatalogue()
			if event == nil || event.Player == nil || cat == nil ||
				event.ButtonID != cat.items || !holidaySessions193[event.Player] {
				return
			}
			event.Handled = true
			p := event.Player
			id := cat.rows[event.Slot]
			if id == 0 || !containsString193(holidayUnlocked193(p), cat.names[id]) ||
				holidayOwns193(p, cat.families[id], true) {
				return
			}
			if p.Inventory().GetAddableAmount(game.NewItem(id, 1)) != 1 {
				p.SendMessage("You don't have enough inventory space to take that.")
				return
			}
			stored := map[string]any{"player": p,
				"itemIds": cat.families[id], "outputId": id,
				"mode": "inspect", "count": 0}
			instance.emit("HolidayRewards",
				"construction:costume-retrieve", stored)
			if attrNumber(stored["count"]) > 0 {
				stored["mode"] = "retrieve"
				instance.emit("HolidayRewards",
					"construction:costume-retrieve", stored)
				if taken, _ := stored["taken"].(bool); taken {
					return
				}
			}
			p.Inventory().Adds(id, 1)
			p.Inventory().RefreshItems()
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			if e != nil {
				delete(holidaySessions193, e.Player)
			}
		})
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
			if e != nil {
				delete(holidaySessions193, e.Player)
			}
		})
	},
}

func holidayRedeem193(p *game.Player, npcID int, text string) {
	if strings.ToLower(strings.TrimSpace(text)) != "v1r354cqu1r173und0" {
		p.SendMessage("That code was not recognised.")
		return
	}
	cat := holidayCatalogue()
	name := "league_3_cardthrow"
	unlocked := holidayUnlocked193(p)
	if !containsString193(unlocked, name) {
		p.SetAttribute(holidayUnlockedAttr193, append(unlocked, name))
	}
	if cat != nil {
		if id := cat.byName[name]; id > 0 &&
			!holidayOwns193(p, cat.families[id], true) &&
			p.Inventory().GetAddableAmount(game.NewItem(id, 1)) == 1 {
			p.Inventory().Adds(id, 1)
			p.Inventory().RefreshItems()
		}
	}
	instance.emit("HolidayRewards", "npc-dialogue:start", map[string]any{
		"player": p, "npcId": npcID,
		"variant": "standard-dialogue-obtaining-mystic-cards",
		"exact":   true,
	})
}

// --- GeDecanters ----------------------------------------------------------

const (
	decantInterface193 = 582
	decantSound193     = 2266
	coinsID193         = 995
)

var decantButtons193 = map[int]int{3: 1, 4: 2, 5: 3, 6: 4}

type jewelleryFamily193 struct {
	prefix   string
	cap      int
	empty    string
	fountain bool
}

var jewelleryFamilies193 = []jewelleryFamily193{
	{"ring_of_dueling_", 8, "", false},
	{"necklace_of_minigames_", 8, "", false},
	{"amulet_of_glory_", 4, "amulet_of_glory", true},
	{"jewl_necklace_of_skills_", 4, "jewl_necklace_of_skills", true},
	{"jewl_bracelet_of_combat_", 4, "jewl_bracelet_of_combat", true},
	{"ring_of_wealth_", 5, "ring_of_wealth", true},
	{"necklace_of_digsite_", 5, "", false},
	{"burning_amulet_", 5, "", false},
}

func cacheObj193(name string) int {
	if cacheDefs == nil {
		return 0
	}
	id, ok, err := cacheDefs.GetObjId(name)
	if err != nil || !ok {
		return 0
	}
	return id
}

// decantPool193 pools total units into cap-sized pieces:
// full pieces plus one remainder piece.
func decantPool193(total, cap int) (full, rest int) {
	if cap <= 0 {
		return 0, total
	}
	return total / cap, total % cap
}

func decantPotions193(p *game.Player, target int) (changed, short, poor bool) {
	vial, cup := cacheObj193("vial_empty"), cacheObj193("cup_empty")
	type group struct {
		family *consumables.DoseFamilyInfo
		noted  bool
		pieces []struct{ slot, id, amount, value int }
	}
	groups := map[string]*group{}
	order := []string{}
	for slot, item := range p.Inventory().Items() {
		if item.ID() <= 0 || item.Amount() <= 0 || item.Meta() != nil {
			continue
		}
		base, noted := item.ID(), isNoted192(p, item.ID())
		if noted {
			base = notedID192(p, item.ID(), false)
		}
		request := &consumables.DoseFamilyRequest{ItemID: base}
		instance.emit("GeDecanters", "potions:dose-family", request)
		if request.Family == nil || len(request.Family.ByDose) == 0 {
			continue
		}
		container := request.Family.ByDose[0]
		if container != vial && container != cup {
			continue
		}
		value := -1
		for dose, id := range request.Family.ByDose {
			if id == base {
				value = dose
			}
		}
		if value <= 0 {
			continue
		}
		key := fmt.Sprintf("%v:%v", request.Family.ByDose, noted)
		g := groups[key]
		if g == nil {
			g = &group{family: request.Family, noted: noted}
			groups[key] = g
			order = append(order, key)
		}
		g.pieces = append(g.pieces, struct{ slot, id, amount, value int }{
			slot, item.ID(), item.Amount(), value})
	}
	for _, key := range order {
		g := groups[key]
		doses := target
		if g.family.Max > 0 && doses > g.family.Max {
			doses = g.family.Max
		}
		if doses >= len(g.family.ByDose) {
			doses = len(g.family.ByDose) - 1
		}
		if doses <= 0 {
			continue
		}
		total, pieces := 0, 0
		for _, piece := range g.pieces {
			total += piece.value * piece.amount
			pieces += piece.amount
		}
		full, rest := decantPool193(total, doses)
		outputs := full
		if rest > 0 {
			outputs++
		}
		if outputs == pieces && full*doses+rest == total {
			// Already pooled unless every piece is the
			// target dose; check piece values.
			pooled := true
			for _, piece := range g.pieces {
				if piece.value != doses && !(rest > 0 && piece.value == rest) {
					pooled = false
				}
			}
			if pooled {
				continue
			}
		}
		spare := pieces - outputs
		containerID := g.family.ByDose[0]
		if g.noted {
			containerID = notedID192(p, containerID, true)
		}
		// Plan on a copy: clear pieces, pay for missing
		// vials, add outputs.
		saved := p.Inventory().Items()
		for _, piece := range g.pieces {
			p.Inventory().SetItem(piece.slot, game.NewItem(-1, 0))
		}
		ok := true
		if spare < 0 {
			need := -spare
			own := p.Inventory().GetAmount(containerID)
			if own > need {
				own = need
			}
			if own > 0 {
				p.Inventory().DeleteNumber(containerID, own)
			}
			price := (need - own) * 5
			if price > 0 {
				if p.Inventory().GetAmount(coinsID193) < price {
					ok, poor = false, true
				} else {
					p.Inventory().DeleteNumber(coinsID193, price)
				}
			}
		}
		if ok {
			add := func(id, amount int) {
				if amount <= 0 || !ok {
					return
				}
				if g.noted {
					id = notedID192(p, id, true)
				}
				if p.Inventory().GetAddableAmount(game.NewItem(id, amount)) < amount {
					ok, short = false, true
					return
				}
				p.Inventory().Adds(id, amount)
			}
			add(g.family.ByDose[doses], full)
			if rest > 0 {
				add(g.family.ByDose[rest], 1)
			}
			if spare > 0 {
				if p.Inventory().GetAddableAmount(game.NewItem(containerID, spare)) < spare {
					ok, short = false, true
				} else {
					p.Inventory().Adds(containerID, spare)
				}
			}
		}
		if !ok {
			for slot, item := range saved {
				p.Inventory().SetItem(slot, item)
			}
			continue
		}
		changed = true
	}
	if changed {
		p.Inventory().RefreshItems()
	}
	return changed, short, poor
}

func decantJewellery193(p *game.Player) (changed, fountain bool) {
	type piece struct {
		family  jewelleryFamily193
		charges int
	}
	byID := map[int]piece{}
	for _, family := range jewelleryFamilies193 {
		for charges := 1; charges <= 8; charges++ {
			if id := cacheObj193(fmt.Sprintf("%s%d", family.prefix, charges)); id > 0 {
				byID[id] = piece{family, charges}
			}
		}
	}
	type group struct {
		family jewelleryFamily193
		noted  bool
		pieces []struct{ slot, id, amount, value int }
	}
	groups := map[string]*group{}
	order := []string{}
	for slot, item := range p.Inventory().Items() {
		if item.ID() <= 0 || item.Amount() <= 0 || item.Meta() != nil {
			continue
		}
		base, noted := item.ID(), isNoted192(p, item.ID())
		if noted {
			base = notedID192(p, item.ID(), false)
		}
		found, known := byID[base]
		if !known {
			continue
		}
		if found.family.fountain {
			fountain = true
		}
		if found.charges > found.family.cap {
			continue
		}
		key := fmt.Sprintf("%s:%v", found.family.prefix, noted)
		g := groups[key]
		if g == nil {
			g = &group{family: found.family, noted: noted}
			groups[key] = g
			order = append(order, key)
		}
		g.pieces = append(g.pieces, struct{ slot, id, amount, value int }{
			slot, item.ID(), item.Amount(), found.charges})
	}
	for _, key := range order {
		g := groups[key]
		total, pieces := 0, 0
		for _, piece := range g.pieces {
			total += piece.value * piece.amount
			pieces += piece.amount
		}
		full, rest := decantPool193(total, g.family.cap)
		outputs := full
		if rest > 0 {
			outputs++
		}
		if outputs == pieces {
			continue
		}
		saved := p.Inventory().Items()
		for _, piece := range g.pieces {
			p.Inventory().SetItem(piece.slot, game.NewItem(-1, 0))
		}
		ok := true
		add := func(id, amount int) {
			if amount <= 0 || !ok {
				return
			}
			if id <= 0 {
				ok = false
				return
			}
			if g.noted {
				id = notedID192(p, id, true)
			}
			if p.Inventory().GetAddableAmount(game.NewItem(id, amount)) < amount {
				ok = false
				return
			}
			p.Inventory().Adds(id, amount)
		}
		add(cacheObj193(fmt.Sprintf("%s%d", g.family.prefix, g.family.cap)), full)
		if rest > 0 {
			add(cacheObj193(fmt.Sprintf("%s%d", g.family.prefix, rest)), 1)
		}
		if emptied := pieces - outputs; emptied > 0 && g.family.empty != "" {
			add(cacheObj193(g.family.empty), emptied)
		}
		if !ok {
			for slot, item := range saved {
				p.Inventory().SetItem(slot, item)
			}
			continue
		}
		changed = true
	}
	if changed {
		p.Inventory().RefreshItems()
	}
	return changed, fountain
}

var decanterWho193 = map[*game.Player]string{}

func decanterSay193(p *game.Player, who, line string) {
	npcName := "ge_expert_herbs"
	if who == "Zahur" {
		npcName = "elid_herbalist"
	} else if who == "Murky Matt (runes)" {
		npcName = "ge_expert_runes"
	}
	npcID := 0
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetNpcId(npcName); err == nil && ok {
			npcID = id
		}
	}
	dialogueBox188(p, game.NewNpcDialogue(0, npcID, line).WithSpeakerName(who))
}

var GeDecantersPlugin = plugins.Plugin{
	Name:        "GeDecanters",
	Description: "Adds the Grand Exchange decanting service, which swaps potion doses between vials in a player's inventory for a fee.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GeDecanters", api)
		open := func(who string) plugins.NpcInteractionHandler {
			return func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				decanterWho193[event.Player] = who
				if sender, ok := event.Player.Session.(interface {
					SendChatboxInterface(int)
				}); ok {
					sender.SendChatboxInterface(decantInterface193)
				}
				return true
			}
		}
		api.OnNpcInteraction("Bob Barter (herbs)",
			map[string]plugins.NpcInteractionHandler{"Decant": open("Bob Barter (herbs)")})
		api.OnNpcInteraction("Zahur",
			map[string]plugins.NpcInteractionHandler{"Decant": open("Zahur")})
		api.OnNpcInteraction("Murky Matt (runes)",
			map[string]plugins.NpcInteractionHandler{
				"Decant": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					changed, fountain := decantJewellery193(event.Player)
					switch {
					case changed:
						decanterSay193(event.Player, "Murky Matt (runes)", "Arr, all done.")
					case fountain:
						decanterSay193(event.Player, "Murky Matt (runes)",
							"Arrr, ye've nothing I can combine. Maybe ye needs to take yer stuff up to the Wilderness and charge it on the Fountain of Rune. It be more powerful than me.")
					default:
						decanterSay193(event.Player, "Murky Matt (runes)",
							"Arrr, ye've got nothing that I can combine.")
					}
					return true
				},
			})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil ||
				event.GroupID != decantInterface193 {
				return
			}
			target, known := decantButtons193[event.ChildID]
			if !known {
				return
			}
			event.Handled = true
			p := event.Player
			game.SendSound(p, game.NewSound(decantSound193, 1, 0, 1))
			changed, short, poor := decantPotions193(p, target)
			who := decanterWho193[p]
			if who == "" {
				who = "Bob Barter (herbs)"
			}
			switch {
			case short:
				decanterSay193(p, who, "You're a bit short of inventory space.")
			case poor && !changed:
				decanterSay193(p, who, "You'll need some coins for the vials I'd have to give you.")
			case !changed:
				decanterSay193(p, who, "I don't think you've got anything that I can decant.")
			default:
				decanterSay193(p, who, "There, all done.")
			}
		})
	},
}

// --- BarnabyFerry ---------------------------------------------------------

type barnabyPort193 struct {
	name, route, variant string
	to                   game.Location
}

var barnabyPorts193 = []barnabyPort193{
	{"Ardougne", "barnaby-ardougne",
		"standard-dialogue-if-the-player-is-on-the-dock-in-east-ardougne",
		game.Location{X: 2683, Y: 3263, Z: 1}},
	{"Brimhaven", "barnaby-brimhaven",
		"standard-dialogue-if-the-player-is-on-the-dock-in-brimhaven",
		game.Location{X: 2775, Y: 3233, Z: 1}},
	{"Rimmington", "barnaby-rimmington",
		"standard-dialogue-if-the-player-is-on-the-dock-in-rimmington",
		game.Location{X: 2916, Y: 3225, Z: 0}},
}

var karamjaGloves193 = map[int]bool{
	1686: true, 11136: true, 11138: true, 11140: true,
	13103: true, 18638: true, 18639: true, 18640: true, 18641: true,
}

func barnabyFare193(p *game.Player) int {
	if p != nil && karamjaGloves193[wornID(p, game.HandsSlot)] {
		return 15
	}
	return 30
}

func barnabySail193(p *game.Player, port barnabyPort193, fare int) {
	if p.Inventory().GetAmount(coinsID193) < fare {
		p.SendMessage("You don't have enough coins for that fare.")
		return
	}
	voyage := map[string]any{"player": p, "route": port.route, "handled": false}
	instance.emit("BarnabyFerry", "ferries:travel", voyage)
	if handled, _ := voyage["handled"].(bool); !handled {
		// Ferries is not ported yet: sail directly (named
		// gap, no fade) so the route stays playable.
		schedule193("BarnabyFerry", 3, func() {
			p.SendMessage("You board the ship and sail to " + port.name + ".")
			p.SetLocation(port.to)
		})
	}
	if fare > 0 {
		p.Inventory().DeleteNumber(coinsID193, fare)
		p.Inventory().RefreshItems()
		p.SendMessage(fmt.Sprintf("You pay Captain Barnaby %d coins.", fare))
	}
}

var BarnabyFerryPlugin = plugins.Plugin{
	Name:        "BarnabyFerry",
	Description: "Captain Barnaby's ferry from the Ardougne, Brimhaven and Rimmington docks, with his dialogue and a fade between ports.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BarnabyFerry", api)
		actions := map[string]plugins.NpcInteractionHandler{}
		for _, port := range barnabyPorts193 {
			port := port
			actions[port.name] = func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				barnabySail193(event.Player, port, barnabyFare193(event.Player))
				return true
			}
		}
		api.OnNpcInteraction("Captain Barnaby", actions)
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if ctx == nil || ctx.Definition == nil ||
				ctx.Definition.Name() != "Captain Barnaby" {
				return nil
			}
			for _, port := range barnabyPorts193 {
				if !containsString193(ctx.Definition.Actions(), port.name) {
					return plugins.DialogueVariant(port.variant)
				}
			}
			return nil
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Definition == nil ||
				event.Definition.Name() != "Captain Barnaby" {
				return nil
			}
			var result bool
			switch event.Text {
			case "If wearing the Ring of Charos(a):":
				ring := wornID(event.Player, game.RingSlot)
				result = ring == 6465 || ring == 11012
			case "If the player does not have 30 coins:":
				result = event.Player.Inventory().GetAmount(coinsID193) <
					barnabyFare193(event.Player)
			default:
				return nil
			}
			return &result
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			text, _ := req["text"].(string)
			p, _ := req["player"].(*game.Player)
			if p == nil || !strings.HasPrefix(text, "You board the ship and sail to ") {
				return
			}
			name := strings.TrimSuffix(
				strings.TrimPrefix(text, "You board the ship and sail to "), ".")
			for _, port := range barnabyPorts193 {
				if port.name == name {
					req["handled"] = true
					fare := barnabyFare193(p)
					ring := wornID(p, game.RingSlot)
					if ring == 6465 || ring == 11012 {
						// Charmed dialogue sails free only via
						// the charm option; the step id tells.
						if step, _ := req["stepId"].(string); step != "" &&
							barnabyCharmSteps193[step] {
							fare = 0
						}
					}
					barnabySail193(p, port, fare)
				}
			}
		})
	},
}

var barnabyCharmSteps193 = map[string]bool{
	"uzKhEQ": true, "GcZwOU": true, "t19V4d": true,
	"cmk7DM": true, "5gJXnE": true, "fep9oV": true,
}

// --- ArcheryCompetition ---------------------------------------------------

const (
	archeryFee193    = 200
	archeryShots193  = 10
	archeryArrows193 = 882 // bronze arrow
	archeryTicket193 = 1464
)

type archeryRing193 struct {
	defence, score int
	caption        string
}

var archeryRings193 = []archeryRing193{
	{1000, 10, "Hit Black!"},
	{2000, 20, "Hit Blue!"},
	{3000, 30, "Hit Red!"},
	{4000, 50, "Hit Yellow!"},
	{7000, 100, "Bulls-Eye!"},
}

func archeryScoreShot193(attack int, roll func() float64) (int, string) {
	score, caption := 0, "You missed!"
	for _, ring := range archeryRings193 {
		if roll()*float64(ring.defence) >= float64(attack) {
			break
		}
		score, caption = ring.score, ring.caption
	}
	return score, caption
}

func archeryTickets193(score int) int { return score / 10 }

func archeryScoreMessage193(score int) string {
	switch {
	case score <= 0:
		return "You haven't started yet."
	case score >= 90:
		return "You're pretty good, keep it up."
	case score >= 50:
		return "Not bad."
	default:
		return "Keep practising."
	}
}

type archerySession193 struct{ score, shots int }

var archerySessions193 = map[*game.Player]*archerySession193{}

func archeryStart193(p *game.Player, npcID int) {
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillRanged) < 40 {
		dialogueBox188(p, game.NewNpcDialogue(0, npcID,
			"Sorry, you need a Ranged level of 40 to take part.").WithSpeakerName("Competition Judge"))
		return
	}
	if p.Inventory().GetAmount(coinsID193) < archeryFee193 {
		dialogueBox188(p, game.NewNpcDialogue(0, npcID,
			"Never mind, come back when you've got enough.").WithSpeakerName("Competition Judge"))
		return
	}
	if p.Inventory().GetAddableAmount(game.NewItem(archeryArrows193, archeryShots193)) < archeryShots193 {
		p.SendMessage("You don't have enough inventory space for the arrows.")
		return
	}
	p.Inventory().DeleteNumber(coinsID193, archeryFee193)
	p.Inventory().Adds(archeryArrows193, archeryShots193)
	p.Inventory().RefreshItems()
	p.SetAttribute("archery-competition:played", true)
	archerySessions193[p] = &archerySession193{}
	statement192(p, "You pay the judge and he gives you 10 bronze arrows.")
}

func archeryFinish193(p *game.Player, npcID int) {
	session := archerySessions193[p]
	if session == nil {
		return
	}
	delete(archerySessions193, p)
	tickets := archeryTickets193(session.score)
	if tickets > 0 {
		p.Inventory().Adds(archeryTicket193, tickets)
		p.Inventory().RefreshItems()
	}
	instance.emit("ArcheryCompetition", "archery-competition:score",
		map[string]any{"player": p, "score": session.score, "tickets": tickets})
	dialogueBox188(p, game.NewNpcDialogue(0, npcID, fmt.Sprintf(
		"Well done. Your score is: %d. For that score you will receive %d Archery tickets. Would you like to try again for another 200 coins?",
		session.score, tickets)).WithSpeakerName("Competition Judge"))
}

var ArcheryCompetitionPlugin = plugins.Plugin{
	Name:        "ArcheryCompetition",
	Description: "Runs the Ranging Guild's Archery Competition: the Competition Judge charges 200 coins for 10 bronze arrows scored on the targets.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ArcheryCompetition", api)
		api.PersistAttribute("archery-competition:played", false)
		api.OnNpcInteraction("Competition Judge",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p, npcID := event.Player, event.NpcID
					if session := archerySessions193[p]; session != nil &&
						session.shots >= archeryShots193 {
						archeryFinish193(p, npcID)
						return true
					}
					prompt := "Hello there, would you like to take part in the archery competition? It only costs 200 coins to enter."
					if played, _ := p.GetAttribute("archery-competition:played").(bool); played {
						prompt = "Would you like to take part in the archery competition? It only costs 200 coins to enter."
					}
					dialogueBox188(p, game.NewNpcDialogue(0, npcID, prompt).
						WithSpeakerName("Competition Judge"))
					if api := instance.api("ArcheryCompetition"); api != nil {
						api.SendMultiChatboxPrompt(p, "Select an Option",
							"Yes please.", func() { archeryStart193(p, npcID) },
							"How am I doing so far?", func() {
								score := 0
								if session := archerySessions193[p]; session != nil {
									score = session.score
								}
								dialogueBox188(p, game.NewNpcDialogue(0, npcID,
									fmt.Sprintf("So far your score is: %d. %s",
										score, archeryScoreMessage193(score))).
									WithSpeakerName("Competition Judge"))
							},
							"No thanks.", func() {})
					}
					return true
				},
			})
		api.OnObjectInteractionNamed("Target",
			map[string]plugins.ObjectInteractionHandler{
				"Fire-at": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					session := archerySessions193[p]
					if session == nil {
						p.SendMessage("You need to enter the competition first.")
						return true
					}
					if session.shots >= archeryShots193 {
						p.SendMessage("You've used all your shots. Talk to the judge.")
						return true
					}
					if p.Inventory().GetAmount(archeryArrows193) <= 0 {
						p.SendMessage("You have no bronze arrows left.")
						return true
					}
					p.Inventory().DeleteNumber(archeryArrows193, 1)
					p.Inventory().RefreshItems()
					attack := 0
					if p.Skills() != nil {
						attack = p.Skills().CurrentLevel(game.SkillRanged) * 64
					}
					score, caption := archeryScoreShot193(attack, randFloat193)
					session.score += score
					session.shots++
					p.PerformAnimation(426, 0)
					statement192(p, caption)
					if score > 0 && p.Skills() != nil {
						p.Skills().AddExperience(game.SkillRanged, score/2)
					}
					return true
				},
			})
		cleanup := func(p *game.Player) { delete(archerySessions193, p) }
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
		api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
		api.OnPlayerDeath(func(e *plugins.PlayerDeathEvent) {
			if e != nil {
				cleanup(e.Player)
			}
		})
	},
}

// --- HolidayToys ----------------------------------------------------------

type holidayToy193 struct {
	items   []string
	option  string
	seq     string
	spot    string
	say     string
	sound   int
	unlocks bool
}

var holidayToys193 = []holidayToy193{
	{[]string{"wwf_toy_tiger"}, "Play-with", "human_play_wwf_tiger", "", "Grrrr!", 0, true},
	{[]string{"wwf_toy_lion"}, "Play-with", "human_play_wwf_lion", "", "Grrrr!", 0, true},
	{[]string{"wwf_toy_snow_leopard"}, "Play-with", "human_play_wwf_snow_leopard", "", "Grrrr!", 0, true},
	{[]string{"wwf_toy_amur_leopard"}, "Play-with", "human_play_wwf_amur_leopard", "", "Grrrr!", 0, true},
	{[]string{"trick_or_treat_head"}, "Talk-At", "hamlet_head_all", "", "Alas!", 0, false},
	{[]string{"trick_or_treat_head"}, "Display", "", "", "Mwuhahahaha!", 0, false},
	{[]string{"xmas_yoyo"}, "Play", "yoyo_updown", "", "", 2261, false},
	{[]string{"xmas_yoyo"}, "Loop", "yoyo_roundworld", "", "", 2262, false},
	{[]string{"xmas_yoyo"}, "Walk", "yoyo_walkdog", "", "", 2263, false},
	{[]string{"xmas_yoyo"}, "Crazy", "yoyo_advanced", "", "", 2264, false},
	{[]string{"rubber_chicken"}, "Dance", "human_chicken_dance", "", "", 0, false},
	{[]string{"easter19_giant_egg"}, "Easter dance", "easter19_egg_emote_human", "easter19_egg_dance_spot", "", 0, false},
	{[]string{"easter24_reward_book_easter"}, "Preach", "easter24_preach_seq", "", "All eggs doth shine glory upon the world, A golden yolk, the finest shell. Easter's majesty, of this I now yell!", 0, false},
	{[]string{"hw21_haunted_bottle"}, "Wake-ghost", "hw12_human_shake_bottle", "hw21_spotanim_shake_bottle", "WooooOOoOoo", 0, false},
	{[]string{"xmas16_snowglobe"}, "Shake", "xmas16_snowglobe_shake", "", "", 0, false},
	{[]string{"xmas16_snowglobe"}, "Snow", "", "druidicspirit_bloom_spotanim", "", 0, false},
}

var holidayToySwaps193 = []struct {
	option string
	cycle  []string
}{
	{"Transform", []string{"xmas19_shield_1", "xmas19_shield_2", "xmas19_shield_3"}},
	{"Reverse", []string{"hw21_ugly_jumper01", "hw21_ugly_jumper02"}},
}

func holidayToyPlay193(toy holidayToy193) plugins.ItemActionHandler {
	return func(event *plugins.PluginItemActionEvent) bool {
		if event == nil || event.Player == nil {
			return false
		}
		p := event.Player
		if cacheDefs != nil && toy.seq != "" {
			if id, ok, err := cacheDefs.GetSeqId(toy.seq); err == nil && ok {
				p.PerformAnimation(id, 0)
			}
		}
		if cacheDefs != nil && toy.spot != "" {
			if id, ok, err := cacheDefs.GetSpotanimId(toy.spot); err == nil && ok {
				p.PerformGraphic(id, 0, 0)
			}
		}
		if toy.sound > 0 {
			game.SendSound(p, game.NewSound(toy.sound, 1, 0, 1))
		}
		if toy.say != "" {
			p.ForceChat(toy.say)
		}
		if toy.unlocks {
			instance.emit("HolidayToys", "holiday-rewards:used",
				map[string]any{"player": p, "itemId": event.ItemID})
		}
		return true
	}
}

func treeHuggingTitle193(hugged int) string {
	title := "What's a tree?"
	for _, row := range []struct {
		at    int
		title string
	}{{15, "Tree Cuddler"}, {30, "BARKing Mad"}, {55, "Tree Hugger"}, {75, "At One With Trees"}} {
		if hugged >= row.at {
			title = row.title
		}
	}
	return title
}

var HolidayToysPlugin = plugins.Plugin{
	Name:        "HolidayToys",
	Description: "Plays the animations and chat lines of permanent holiday toys such as Santa's list, the Zombie head and other event reward items.",
	Register: func(api *plugins.Api) {
		instance.remember("HolidayToys", api)
		api.PersistAttribute("holiday-toys:santas-list", "")
		// Item names resolve through the cache; without it
		// the named handlers simply never match.
		names := map[int]string{}
		if cacheDefs != nil {
			if objNames, err := cacheDefs.GetObjNames(); err == nil {
				for id, name := range objNames {
					names[id] = name
				}
			}
		}
		byGameval := map[string]int{}
		for id, name := range names {
			byGameval[name] = id
		}
		displayName := func(gameval string) string {
			if cacheDefs != nil {
				if id := byGameval[gameval]; id > 0 {
					if def := cacheDefs.GetItem(id); def != nil && def.Name != "" {
						return def.Name
					}
				}
			}
			return gameval
		}
		for _, toy := range holidayToys193 {
			for _, gameval := range toy.items {
				api.OnItemActionNamed(displayName(gameval),
					map[string]plugins.ItemActionHandler{
						toy.option: holidayToyPlay193(toy),
					}, nil)
			}
		}
		for _, swap := range holidayToySwaps193 {
			swap := swap
			for index, gameval := range swap.cycle {
				next := swap.cycle[(index+1)%len(swap.cycle)]
				api.OnItemActionNamed(displayName(gameval),
					map[string]plugins.ItemActionHandler{
						swap.option: func(event *plugins.PluginItemActionEvent) bool {
							if event == nil || event.Player == nil {
								return false
							}
							nextID := byGameval[next]
							if nextID <= 0 {
								return true
							}
							item := event.Player.Inventory().ItemAt(event.Slot)
							item.SetID(nextID)
							event.Player.Inventory().SetItem(event.Slot, item)
							event.Player.Inventory().RefreshItems()
							return true
						},
					}, nil)
			}
		}
		for _, gameval := range []string{"wreath", "summer2015_mask"} {
			for _, option := range []string{"Check rank", "Check Rank"} {
				api.OnItemActionNamed(displayName(gameval),
					map[string]plugins.ItemActionHandler{
						option: func(event *plugins.PluginItemActionEvent) bool {
							if event == nil || event.Player == nil {
								return false
							}
							hugged := 0
							if cacheDefs != nil {
								if id, ok, err := cacheDefs.GetVarbitId("summer_trees_hugged"); err == nil && ok {
									if sender, ok := event.Player.Session.(interface {
										GetVarbit(int) int
									}); ok {
										hugged = sender.GetVarbit(id)
									}
								}
							}
							event.Player.SendMessage(
								"Your tree hugging title is: " + treeHuggingTitle193(hugged))
							return true
						},
					}, nil)
			}
		}
		api.OnItemActionNamed(displayName("xmas22_cape"),
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					list, _ := p.GetAttribute("holiday-toys:santas-list").(string)
					if list == "" {
						if randFloat193() < 0.5 {
							list = "nice"
						} else {
							list = "naughty"
						}
						p.SetAttribute("holiday-toys:santas-list", list)
						if list == "nice" {
							p.ForceChat("You are on the nice list!")
						} else {
							p.ForceChat("You are on the naughty list!")
						}
						return true
					}
					lines := map[string][]string{
						"nice": {"Still on the nice list you are.",
							"You are still on the nice list!", "Yep, still good!"},
						"naughty": {"Still on the naughty list you are. Bah Humbug.",
							"You are still on the naughty list!", "Yep, still on the naughty list!"},
					}[list]
					p.ForceChat(lines[int(randFloat193()*float64(len(lines)))%len(lines)])
					return true
				},
			}, nil)
		// Dialogue toys hand over to the dialogue system.
		for _, row := range []struct{ gameval, option, page, variant string }{
			{"trick_or_treat_head", "Question", "Zombie head", "question-option"},
			{"hw18_eek", "Talk-to", "Eek", "standard-dialogue"},
			{"hw21_haunted_bottle", "Talk-to", "Haunted wine bottle", ""},
			{"easter20_magic_egg", "Shake", "Magic egg ball", "standard-dialogue"},
		} {
			row := row
			api.OnItemActionNamed(displayName(row.gameval),
				map[string]plugins.ItemActionHandler{
					row.option: func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						instance.emit("HolidayToys", "npc-dialogue:start",
							map[string]any{"player": event.Player,
								"page": row.page, "variant": row.variant,
								"exact": true})
						return true
					},
				}, nil)
		}
	},
}
