package smallbatch

// Phase 192: small playable batch 8 (24 entries,
// 478 -> 502/685) + gap fixes. This file: Altars (the
// spellbook-switching half; the prayer half already lives
// in internal/content/prayer), EventScheduler,
// SeasonalRares, DormantNpcs, Patchy, TindelMarchant,
// EliteVoidKnight, ItemStyles. Items in batch192_items.go,
// charge weapons in batch192_world.go. Behaviour
// reimplemented from upstream; ids, prices and table data
// transcribed, nothing copied verbatim.
//
// Gap fixes: Altars asks arceuus:is-spellbook-unlocked
// (Tyss answers, previously no asker); CircletOfWater
// answers desert-heat:protect and OrnamentKits answers
// player-death:cosmetic (items file).
//
// Named gaps: DormantNpcs ticks from player-process hooks
// (no server-tick seam), so rest/rise timing scales with
// watched players; ItemStyles reads the cache transmog
// table through cacheDefs and refuses cache-less; Patchy
// uses a chatbox prompt where the native sewing interface
// has no Go seam. None live/phone-verified (server down).

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat192 = rand.Float64

func questComplete192(from string, p *game.Player, key string) bool {
	req := map[string]any{"player": p, "key": key, "complete": false}
	instance.emit(from, "quest:is-complete", req)
	complete, _ := req["complete"].(bool)
	return complete
}

// --- Altars ---------------------------------------------------------------

const (
	prayAnimation192     = 645
	jaldraochtAltar192   = 6552
	darkmeyerStatue192   = 39234 // STATUE_114
	bloodSacrificeSound  = 518
	occultSwitchSound192 = 1097
)

var darkmeyerStatueTile192 = game.Location{X: 3604, Y: 3354, Z: 0}

var AltarsPlugin = plugins.Plugin{
	Name:        "Altars",
	Description: "Altar actions: pray to restore Prayer points, switch spellbooks at Ancient, Lunar and Dark altars, the Chaos, Nature, Guthix and Occult altars, and the Darkmeyer statue's blood sacrifice.",
	Register: func(api *plugins.Api) {
		instance.remember("Altars", api)
		api.OnObjectInteractionNamed("Ancient Altar",
			map[string]plugins.ObjectInteractionHandler{"Venerate": ancientAltar192})
		api.OnObjectInteractionNamed("Lunar Altar",
			map[string]plugins.ObjectInteractionHandler{"Venerate": lunarAltar192})
		api.OnObjectInteractionNamed("Dark Altar",
			map[string]plugins.ObjectInteractionHandler{"Venerate": darkAltar192})
		// The Jaldraocht pyramid altar shares the "Altar"
		// name; prayer falls through on its id, so claim it
		// here and fall through on every other altar.
		api.OnObjectInteractionNamed("Altar",
			map[string]plugins.ObjectInteractionHandler{
				"Pray-at": jaldraocht192, "Pray": jaldraocht192})
		api.OnObjectInteractionNamed("Statue",
			map[string]plugins.ObjectInteractionHandler{"Pray-at": darkmeyerStatue192Handler})
		api.OnObjectInteractionNamed("Altar of the Occult",
			map[string]plugins.ObjectInteractionHandler{
				"Venerate": occultVenerate192,
				"Standard": occultBook192(game.SpellbookNormal),
				"Ancient":  occultBook192(game.SpellbookAncient),
				"Lunar":    occultBook192(game.SpellbookLunar),
				"Arceuus":  occultBook192(game.SpellbookArceuus),
			})
		api.OnPlayerLogout(settleSacrifice192)
	},
}

// spellbookRefusal192 is SpellbookLocks: Ancient needs
// Desert Treasure I, Lunar needs Lunar Diplomacy (plus the
// 40 Defence gate inside ChangeSpellbook), Arceuus needs
// the Tyss unlock (arceuus:is-spellbook-unlocked, gap fix:
// first Go asker). Standard is always open.
func spellbookRefusal192(p *game.Player, book game.Spellbook) string {
	if p == nil || p.Spellbook() == book {
		return ""
	}
	switch book {
	case game.SpellbookAncient:
		if !questComplete192("Altars", p, "desert-treasure") &&
			!questComplete192("Altars", p, "desert-treasure-i") {
			return "You need to complete Desert Treasure to use Ancient Magicks."
		}
	case game.SpellbookLunar:
		if !questComplete192("Altars", p, "lunar-diplomacy") {
			return "You need to complete Lunar Diplomacy to use the Lunar spellbook."
		}
	case game.SpellbookArceuus:
		req := map[string]any{"player": p, "unlocked": false}
		instance.emit("Altars", arceuusUnlockQuery, req)
		if unlocked, _ := req["unlocked"].(bool); !unlocked {
			return "You need to unlock the Arceuus spellbook first."
		}
	}
	return ""
}

func switchBook192(p *game.Player, book game.Spellbook) bool {
	if refusal := spellbookRefusal192(p, book); refusal != "" {
		p.SendMessage(refusal)
		return true
	}
	p.PerformAnimation(prayAnimation192, 0)
	game.SendSound(p, game.SoundPrayerRecharge)
	game.ChangeSpellbook(p, book, false, nil)
	return true
}

func toggleBook192(p *game.Player, book game.Spellbook) bool {
	if p.Spellbook() == book {
		book = game.SpellbookNormal
	}
	return switchBook192(p, book)
}

func ancientAltar192(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return toggleBook192(event.Player, game.SpellbookAncient)
}

func lunarAltar192(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return toggleBook192(event.Player, game.SpellbookLunar)
}

func darkAltar192(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	// The runecrafting dark altar (by id through the cache)
	// belongs to Runecrafting; only the spellbook altar
	// toggles here. Without a cache the name match stands.
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetLocId("dark_altar"); err == nil && ok &&
			event.ObjectID == id {
			instance.emit("Altars", "runecrafting:dark-altar-venerate",
				map[string]any{"player": event.Player})
			return true
		}
	}
	return toggleBook192(event.Player, game.SpellbookArceuus)
}

// jaldraocht192: the pyramid altar drains Prayer to 0 and
// toggles Ancients, with its own lines and the Desert diary
// task on switching to Ancients.
func jaldraocht192(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID != jaldraochtAltar192 {
		return false
	}
	p := event.Player
	if p.Spellbook() != game.SpellbookAncient {
		if refusal := spellbookRefusal192(p, game.SpellbookAncient); refusal != "" {
			p.SendMessage(refusal)
			return true
		}
	}
	if skills := p.Skills(); skills != nil {
		skills.SetCurrentLevels(game.SkillPrayer, 0)
		skills.UpdateSkill(game.SkillPrayer)
	}
	if p.Spellbook() == game.SpellbookAncient {
		msg := "You feel a strange drain upon your memory..."
		game.ChangeSpellbook(p, game.SpellbookNormal, false, &msg)
	} else {
		msg := "You feel a strange wisdom fill your mind..."
		if game.ChangeSpellbook(p, game.SpellbookAncient, false, &msg) {
			instance.emit("Altars", "diary:task", map[string]any{
				"player": p, "diary": "desert",
				"task": "activate-ancient-magicks-at-the-altar-in-the-jal",
			})
		}
	}
	return true
}

func occultBook192(book game.Spellbook) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		if event == nil || event.Player == nil {
			return false
		}
		return occultSwitch192(event.Player, book, false)
	}
}

func occultSwitch192(p *game.Player, book game.Spellbook, fromMenu bool) bool {
	if refusal := spellbookRefusal192(p, book); refusal != "" {
		p.SendMessage(refusal)
		return true
	}
	text := "Your mind fills with knowledge."
	if fromMenu {
		text = "Your mind fills with new knowledge."
	}
	var msg *string
	if !fromMenu {
		msg = &text
	} else {
		empty := ""
		msg = &empty
	}
	if !game.ChangeSpellbook(p, book, false, msg) {
		return true
	}
	p.PerformAnimation(prayAnimation192, 0)
	if sender, ok := p.Session.(interface{ SendTabInterface(int, int) }); ok {
		sender.SendTabInterface(6, p.Spellbook().InterfaceID())
	}
	sendSound191(p, occultSwitchSound192)
	if fromMenu {
		dialogueBox188(p, game.NewStatementDialogue(0, text))
	}
	return true
}

func occultVenerate192(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	api := instance.api("Altars")
	if api == nil {
		return true
	}
	books := []struct {
		name string
		book game.Spellbook
	}{
		{"Standard", game.SpellbookNormal},
		{"Ancient", game.SpellbookAncient},
		{"Lunar", game.SpellbookLunar},
		{"Arceuus", game.SpellbookArceuus},
	}
	pairs := []any{}
	for _, entry := range books {
		if entry.book == p.Spellbook() {
			continue
		}
		book := entry.book
		pairs = append(pairs, entry.name, func(who *game.Player) {
			chooser := who
			if chooser == nil {
				chooser = p
			}
			if chooser.Spellbook() != book {
				occultSwitch192(chooser, book, true)
			}
		})
	}
	api.SendMultiChatboxPrompt(p, "Select an option", pairs...)
	return true
}

// Darkmeyer statue blood sacrifice: full Prayer for 1-3
// Hitpoints next tick, which can kill.
var sacrifices192 = struct {
	sync.Mutex
	pending map[*game.Player][]int
}{pending: map[*game.Player][]int{}}

func darkmeyerStatue192Handler(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != darkmeyerStatue192 ||
		!event.Location.Equals(darkmeyerStatueTile192) {
		return false
	}
	p := event.Player
	if mobileHitpoints191(&p.Mobile) <= 0 || p.IsDying() {
		return true
	}
	skills := p.Skills()
	if skills == nil {
		return true
	}
	before := skills.CurrentLevel(game.SkillPrayer)
	max := skills.MaxLevel(game.SkillPrayer)
	if before >= max {
		p.SendMessage("You already have full Prayer points.")
		return true
	}
	p.PerformAnimation(prayAnimation192, 0)
	game.SendSound(p, game.SoundPrayerRecharge)
	skills.SetCurrentLevels(game.SkillPrayer, max)
	skills.UpdateSkill(game.SkillPrayer)
	game.ResetPrayerDrain(p)
	p.SendTypedMessage(105,
		"The statue takes a blood sacrifice from you as you recharge your Prayer points.", "")
	instance.emit("Altars", "altars:prayed", map[string]any{
		"player": p, "location": event.Location, "restored": max - before,
	})
	damage := 1 + int(randFloat192()*3)
	sacrifices192.Lock()
	sacrifices192.pending[p] = append(sacrifices192.pending[p], damage)
	sacrifices192.Unlock()
	if api := instance.api("Altars"); api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
			sacrifices192.Lock()
			list := sacrifices192.pending[p]
			if len(list) > 0 {
				list = list[1:]
			}
			if len(list) == 0 {
				delete(sacrifices192.pending, p)
			} else {
				sacrifices192.pending[p] = list
			}
			sacrifices192.Unlock()
			if p.IsRegistered() && mobileHitpoints191(&p.Mobile) > 0 && !p.IsDying() {
				addPendingDamage191(p, damage)
				sendSound191(p, bloodSacrificeSound)
			}
			return true
		}))
	}
	return true
}

func settleSacrifice192(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	sacrifices192.Lock()
	list := sacrifices192.pending[p]
	delete(sacrifices192.pending, p)
	sacrifices192.Unlock()
	if len(list) == 0 || mobileHitpoints191(&p.Mobile) <= 0 || p.IsDying() {
		return
	}
	total := 0
	for _, d := range list {
		total += d
	}
	if skills := p.Skills(); skills != nil {
		left := skills.CurrentLevel(game.SkillHitpoints) - total
		if left < 1 {
			left = 1
		}
		skills.SetCurrentLevel(game.SkillHitpoints, left, true)
	}
}

// --- EventScheduler ---------------------------------------------------------

type eventWindow192 struct{ start, end time.Time }
type eventDef192 struct {
	enabled bool
	windows []eventWindow192
}

// Configured windows transcribed from upstream events.json.
var eventDefs192 = map[string]eventDef192{
	"christmas-2025": {true, []eventWindow192{
		{time.Date(2025, 12, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 7, 0, 0, 0, 0, time.UTC)},
	}},
	"easter-2026": {true, []eventWindow192{
		{time.Date(2026, 3, 25, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 23, 0, 0, 0, 0, time.UTC)},
	}},
	"anniversary-2026": {true, []eventWindow192{
		{time.Date(2026, 2, 18, 11, 45, 7, 0, time.UTC), time.Date(2026, 3, 4, 11, 45, 6, 0, time.UTC)},
	}},
	"halloween-2025": {true, []eventWindow192{
		{time.Date(2025, 10, 15, 10, 15, 0, 0, time.UTC), time.Date(2025, 11, 5, 11, 15, 0, 0, time.UTC)},
		{time.Date(2026, 10, 15, 10, 15, 0, 0, time.UTC), time.Date(2026, 11, 5, 11, 15, 0, 0, time.UTC)},
	}},
}

var events192 = struct {
	sync.Mutex
	running   bool
	active    map[string]bool
	overrides map[string]bool
	granting  map[*game.Player]bool
}{active: map[string]bool{}, overrides: map[string]bool{},
	granting: map[*game.Player]bool{}}

var completionKey192 = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

var EventSchedulerPlugin = plugins.Plugin{
	Name:        "EventScheduler",
	Description: "Opens and closes seasonal event windows from the events calendar, handles event reward claims, and adds the owner-only ::forceevent command.",
	Register: func(api *plugins.Api) {
		instance.remember("EventScheduler", api)
		api.PersistAttribute("events:completions", []any{})
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			events192.Lock()
			events192.running = true
			events192.Unlock()
			evaluateEvents192()
			if api.GetTaskManager() != nil {
				api.GetTaskManager().Schedule(game.NewTask(100, func(int64) bool {
					evaluateEvents192()
					return false
				}))
			}
		})
		api.OnServerShutdown(func(*plugins.ServerLifecycleEvent) {
			stopEvents192(true)
		})
		api.OnCustomEvent("events:status", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			key, _ := req["key"].(string)
			req["active"] = eventActive192(key)
		})
		api.OnCustomEvent("events:completed", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			key := completionKeyOf192(req)
			req["completed"] = p != nil && key != "" &&
				containsString192(completions192(p), key)
		})
		api.OnCustomEvent("events:record-completion", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			key := completionKeyOf192(req)
			req["recorded"] = p != nil && key != ""
			if p == nil || key == "" ||
				containsString192(completions192(p), key) {
				return
			}
			p.SetAttribute("events:completions",
				append(completions192(p), key))
		})
		api.OnCustomEvent("events:grant-reward", grantReward192)
		api.RegisterCommand("forceevent", forceEvent192,
			game.RightsOwner,
			"Override a configured holiday window for testing; reset restores the calendar")
	},
}

func containsString192(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func completions192(p *game.Player) []string {
	out := []string{}
	switch value := p.GetAttribute("events:completions").(type) {
	case []string:
		return append(out, value...)
	case []any:
		for _, entry := range value {
			if s, ok := entry.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func completionKeyOf192(req map[string]any) string {
	key, _ := req["completion"].(string)
	if key == "" {
		key, _ = req["eventKey"].(string)
	}
	if !completionKey192.MatchString(key) {
		return ""
	}
	return key
}

func eventActive192(key string) bool {
	events192.Lock()
	defer events192.Unlock()
	return events192.running && events192.active[key]
}

func evaluateEvents192() {
	now := time.Now().UTC()
	type change struct {
		key    string
		active bool
	}
	changes := []change{}
	events192.Lock()
	if !events192.running {
		events192.Unlock()
		return
	}
	for key, def := range eventDefs192 {
		next, overridden := events192.overrides[key]
		if !overridden {
			next = false
			if def.enabled {
				for _, window := range def.windows {
					if !now.Before(window.start) && now.Before(window.end) {
						next = true
					}
				}
			}
		}
		if next != events192.active[key] {
			events192.active[key] = next
			changes = append(changes, change{key, next})
		}
	}
	events192.Unlock()
	sort.Slice(changes, func(i, j int) bool { return changes[i].key < changes[j].key })
	for _, c := range changes {
		instance.emit("EventScheduler", "events:active",
			map[string]any{"key": c.key, "active": c.active})
	}
}

func stopEvents192(shutdown bool) {
	events192.Lock()
	ending := []string{}
	for key, active := range events192.active {
		if active {
			ending = append(ending, key)
		}
	}
	events192.running = false
	events192.active = map[string]bool{}
	events192.overrides = map[string]bool{}
	events192.Unlock()
	sort.Strings(ending)
	for _, key := range ending {
		payload := map[string]any{"key": key, "active": false}
		if shutdown {
			payload["shutdown"] = true
		}
		instance.emit("EventScheduler", "events:active", payload)
	}
}

func rewardItems192(value any) ([]game.Item, bool) {
	if value == nil {
		return nil, true
	}
	list, ok := value.([]any)
	if !ok {
		if items, ok := value.([]game.Item); ok {
			return items, true
		}
		return nil, false
	}
	items := []game.Item{}
	for _, entry := range list {
		row, ok := entry.(map[string]any)
		if !ok {
			return nil, false
		}
		id := attrNumber(row["itemId"])
		amount := 1
		if _, present := row["amount"]; present {
			amount = attrNumber(row["amount"])
		}
		if id <= 0 || amount <= 0 {
			return nil, false
		}
		items = append(items, game.NewItem(id, amount))
	}
	return items, true
}

func grantReward192(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	req["granted"] = false
	p, _ := req["player"].(*game.Player)
	if p != nil {
		events192.Lock()
		if events192.granting[p] {
			events192.Unlock()
			req["reason"] = "busy"
			return
		}
		events192.granting[p] = true
		events192.Unlock()
		defer func() {
			events192.Lock()
			delete(events192.granting, p)
			events192.Unlock()
		}()
	}
	eventKey, _ := req["eventKey"].(string)
	key := completionKeyOf192(req)
	items, itemsOK := rewardItems192(req["rewards"])
	take, takeOK := rewardItems192(req["take"])
	unlock, _ := req["unlock"].([]any)
	if p == nil || eventKey == "" || key == "" || !itemsOK || !takeOK {
		req["reason"] = "invalid"
		return
	}
	if !eventActive192(eventKey) {
		req["reason"] = "inactive"
		return
	}
	if containsString192(completions192(p), key) {
		req["reason"] = "already-complete"
		return
	}
	for _, item := range take {
		if p.Inventory().GetAmount(item.ID()) < item.Amount() {
			req["reason"] = "missing-items"
			return
		}
	}
	// Fit check on free slots: taken items free theirs first.
	free := p.Inventory().GetFreeSlots()
	for _, item := range take {
		if p.Inventory().GetAmount(item.ID()) == item.Amount() {
			free++
		}
	}
	needed := 0
	for _, item := range items {
		if p.Inventory().GetAddableAmount(item) < item.Amount() &&
			!p.Inventory().Contains(item.ID()) {
			needed++
		}
	}
	if needed > free {
		req["reason"] = "no-space"
		return
	}
	if len(unlock) > 0 {
		unlocking := map[string]any{
			"player": p, "items": unlock, "accepted": false}
		instance.emit("EventScheduler", "holiday-rewards:unlock", unlocking)
		if accepted, _ := unlocking["accepted"].(bool); !accepted {
			req["reason"] = "unlock-refused"
			return
		}
	}
	for _, item := range take {
		p.Inventory().DeleteNumber(item.ID(), item.Amount())
	}
	for _, item := range items {
		p.Inventory().Adds(item.ID(), item.Amount())
	}
	p.Inventory().RefreshItems()
	p.SetAttribute("events:completions", append(completions192(p), key))
	req["granted"] = true
	req["reason"] = nil
}

func forceEvent192(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	events192.Lock()
	running := events192.running
	events192.Unlock()
	if !running {
		p.SendMessage("The event scheduler is not running.")
		return true
	}
	parts := event.Parts
	if len(parts) == 2 && parts[1] == "reset" {
		events192.Lock()
		events192.overrides = map[string]bool{}
		events192.Unlock()
		evaluateEvents192()
		p.SendMessage("Event test overrides cleared; configured windows restored.")
		return true
	}
	mode := "on"
	if len(parts) == 3 {
		mode = parts[2]
	}
	if len(parts) < 2 || len(parts) > 3 ||
		(mode != "on" && mode != "off" && mode != "auto") {
		p.SendMessage("Usage: ::forceevent <key> [on|off|auto], or ::forceevent reset")
		return true
	}
	key := parts[1]
	if _, ok := eventDefs192[key]; !ok {
		p.SendMessage(fmt.Sprintf("Unknown event key: %s.", key))
		return true
	}
	events192.Lock()
	if mode == "auto" {
		delete(events192.overrides, key)
	} else {
		events192.overrides[key] = mode == "on"
	}
	events192.Unlock()
	evaluateEvents192()
	p.SendMessage(fmt.Sprintf("Event %s test override: %s.", key, mode))
	return true
}

// --- SeasonalRares ----------------------------------------------------------

type rareRow192 struct {
	key, event, name string
	id, perAccount   int
	stock            int // 0 = uncapped
}

// Rows transcribed from upstream seasonal-rares.json.
var rareRows192 = []rareRow192{
	{"christmas-red-partyhat", "christmas-2025", "Red partyhat", 1038, 1, 0},
	{"christmas-yellow-partyhat", "christmas-2025", "Yellow partyhat", 1040, 1, 0},
	{"christmas-blue-partyhat", "christmas-2025", "Blue partyhat", 1042, 1, 0},
	{"christmas-green-partyhat", "christmas-2025", "Green partyhat", 1044, 1, 0},
	{"christmas-purple-partyhat", "christmas-2025", "Purple partyhat", 1046, 1, 0},
	{"christmas-white-partyhat", "christmas-2025", "White partyhat", 1048, 1, 0},
	{"christmas-cracker", "christmas-2025", "Christmas cracker", 962, 1, 0},
	{"christmas-santa-hat", "christmas-2025", "Santa hat", 1050, 1, 0},
	{"halloween-green-mask", "halloween-2025", "Green halloween mask", 1053, 1, 0},
	{"halloween-blue-mask", "halloween-2025", "Blue halloween mask", 1055, 1, 0},
	{"halloween-red-mask", "halloween-2025", "Red halloween mask", 1057, 1, 0},
	{"halloween-pumpkin", "halloween-2025", "Pumpkin", 1959, 1, 0},
	{"easter-egg", "easter-2026", "Easter egg", 1961, 1, 0},
	{"birthday-half-full-wine-jug", "anniversary-2026", "Half full wine jug", 1989, 1, 0},
}

var rares192 = struct {
	sync.Mutex
	storeFile string
	store     map[string]any
	readable  bool
	loaded    bool
}{storeFile: filepath.Join("data", "saves", "seasonal-rares.json"),
	store: map[string]any{}, readable: true}

var SeasonalRaresPlugin = plugins.Plugin{
	Name:        "SeasonalRares",
	Description: "Hands out discontinued seasonal rares during the world's own event windows, with ::rares to list what a player can claim.",
	Register: func(api *plugins.Api) {
		instance.remember("SeasonalRares", api)
		api.PersistAttribute("seasonal-rares:claims", map[string]any{})
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			loadRares192()
		})
		api.RegisterCommand("rares", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			showRares192(event.Player, 0)
			return true
		}, game.RightsNone, "Claim a seasonal rare while its event window is open")
		api.OnCustomEvent("events:active", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			key, _ := req["key"].(string)
			active, _ := req["active"].(bool)
			if !active {
				return
			}
			if api := instance.api("SeasonalRares"); api != nil {
				for _, p := range api.WorldPlayers() {
					if p != nil && len(claimableRares192(p)) > 0 {
						p.SendMessage("Seasonal rares are being given out. Type ::rares to claim yours.")
					}
				}
			}
			_ = key
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil &&
				len(claimableRares192(event.Player)) > 0 {
				event.Player.SendMessage("Seasonal rares are being given out. Type ::rares to claim yours.")
			}
		})
	},
}

func loadRares192() {
	rares192.Lock()
	defer rares192.Unlock()
	rares192.loaded = true
	data, err := os.ReadFile(rares192.storeFile)
	if err != nil {
		if os.IsNotExist(err) {
			rares192.store = map[string]any{}
			rares192.readable = true
		} else {
			rares192.readable = false
		}
		return
	}
	store := map[string]any{}
	if json.Unmarshal(data, &store) != nil {
		rares192.readable = false
		return
	}
	rares192.store = store
	rares192.readable = true
}

func rareClaims192(p *game.Player) map[string]any {
	if claims, ok := p.GetAttribute("seasonal-rares:claims").(map[string]any); ok {
		return claims
	}
	return map[string]any{}
}

func claimedBy192(p *game.Player, row rareRow192) int {
	own := attrNumber(rareClaims192(p)[row.key])
	world := 0
	rares192.Lock()
	if entry, ok := rares192.store[row.key].(map[string]any); ok {
		if by, ok := entry["by"].(map[string]any); ok {
			world = attrNumber(by[strings.ToLower(p.Username)])
		}
	}
	rares192.Unlock()
	if world > own {
		return world
	}
	return own
}

func worldClaimed192(row rareRow192) int {
	rares192.Lock()
	defer rares192.Unlock()
	if entry, ok := rares192.store[row.key].(map[string]any); ok {
		return attrNumber(entry["claimed"])
	}
	return 0
}

func rareRemaining192(p *game.Player, row rareRow192) int {
	req := map[string]any{"key": row.event, "active": false}
	instance.emit("SeasonalRares", "events:status", req)
	if active, _ := req["active"].(bool); !active {
		return 0
	}
	left := row.perAccount - claimedBy192(p, row)
	if row.stock > 0 {
		if stockLeft := row.stock - worldClaimed192(row); stockLeft < left {
			left = stockLeft
		}
	}
	if left < 0 {
		return 0
	}
	return left
}

func claimableRares192(p *game.Player) []rareRow192 {
	rares192.Lock()
	readable := rares192.readable
	rares192.Unlock()
	if !readable || p == nil {
		return nil
	}
	out := []rareRow192{}
	for _, row := range rareRows192 {
		if rareRemaining192(p, row) > 0 {
			out = append(out, row)
		}
	}
	return out
}

func rareRefusal192(p *game.Player) string {
	if p.PrivateArea() != nil || p.Busy() {
		return "You can't claim a seasonal rare right now."
	}
	if combat := p.GetCombat(); combat != nil && game.InCombat(&p.Mobile) {
		return "You can't claim a seasonal rare right now."
	}
	return ""
}

func claimRare192(p *game.Player, key string) bool {
	if blocked := rareRefusal192(p); blocked != "" {
		p.SendMessage(blocked)
		return false
	}
	var row *rareRow192
	for i := range rareRows192 {
		if rareRows192[i].key == key {
			row = &rareRows192[i]
		}
	}
	rares192.Lock()
	readable := rares192.readable
	rares192.Unlock()
	if !readable || row == nil || rareRemaining192(p, *row) <= 0 {
		p.SendMessage("That rare is not available to you right now.")
		return false
	}
	if p.Inventory().GetFreeSlots() <= 0 {
		p.SendMessage("You don't have enough inventory space to take that.")
		return false
	}
	count := claimedBy192(p, *row) + 1
	name := strings.ToLower(p.Username)
	rares192.Lock()
	next := map[string]any{}
	for k, v := range rares192.store {
		next[k] = v
	}
	by := map[string]any{}
	claimed := 0
	if entry, ok := rares192.store[row.key].(map[string]any); ok {
		claimed = attrNumber(entry["claimed"])
		if old, ok := entry["by"].(map[string]any); ok {
			for k, v := range old {
				by[k] = v
			}
		}
	}
	by[name] = count
	next[row.key] = map[string]any{"claimed": claimed + 1, "by": by}
	data, err := json.Marshal(next)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(rares192.storeFile), 0o755)
	}
	if err == nil {
		err = os.WriteFile(rares192.storeFile+".tmp", data, 0o644)
	}
	if err == nil {
		err = os.Rename(rares192.storeFile+".tmp", rares192.storeFile)
	}
	if err != nil {
		rares192.Unlock()
		p.SendMessage("That rare can't be claimed right now. Please try again later.")
		return false
	}
	rares192.store = next
	rares192.Unlock()
	p.Inventory().Adds(row.id, 1)
	p.Inventory().RefreshItems()
	claims := map[string]any{}
	for k, v := range rareClaims192(p) {
		claims[k] = v
	}
	claims[row.key] = count
	p.SetAttribute("seasonal-rares:claims", claims)
	article := "a"
	if len(row.name) > 0 && strings.ContainsRune("aeiouAEIOU", rune(row.name[0])) {
		article = "an"
	}
	p.SendMessage(fmt.Sprintf("You claim %s %s.", article, row.name))
	return true
}

func showRares192(p *game.Player, page int) {
	if blocked := rareRefusal192(p); blocked != "" {
		p.SendMessage(blocked)
		return
	}
	available := claimableRares192(p)
	if len(available) == 0 {
		p.SendMessage("No seasonal rares are being given out to you right now.")
		return
	}
	api := instance.api("SeasonalRares")
	if api == nil {
		return
	}
	perPage := 4
	if len(available) > 4 {
		perPage = 3
	}
	pages := (len(available) + perPage - 1) / perPage
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	pairs := []any{}
	for _, row := range available[page*perPage : min(len(available), (page+1)*perPage)] {
		key := row.key
		pairs = append(pairs,
			fmt.Sprintf("%s (%d left for you)", row.name, rareRemaining192(p, row)),
			func(who *game.Player) {
				if who != nil {
					claimRare192(who, key)
				}
			})
	}
	if pages > 1 {
		next := (page + 1) % pages
		pairs = append(pairs, "More...", func(who *game.Player) {
			if who != nil {
				showRares192(who, next)
			}
		})
	}
	pairs = append(pairs, "Cancel", func(*game.Player) {})
	api.SendMultiChatboxPrompt(p, "Claim a seasonal rare", pairs...)
}

// --- DormantNpcs ------------------------------------------------------------

type dormantFamily192 struct {
	name, trigger          string
	revealAnim, revealTick int
	hideAnim, hideTick     int
	pairs                  map[int]int // dormant -> awake
	pickAnim, pickSound    int
	revealSound            int
	inCombatMessage        string
}

// Families transcribed from upstream dormant-npcs.json.
var dormantFamilies192 = []dormantFamily192{
	{"Rock Crab", "approach", 1316, 3, 1314, 1, map[int]int{101: 100, 103: 102}, 0, 0, 0, ""},
	{"Giant Rock Crab", "approach", 1316, 3, 1314, 1, map[int]int{2262: 2261, 5941: 5940}, 0, 0, 0, ""},
	{"Sand Crab", "approach", 1316, 3, 1314, 1, map[int]int{5936: 5935, 7207: 7206}, 0, 0, 0, ""},
	{"Ammonite Crab", "approach", 1316, 3, 1314, 1, map[int]int{7800: 7799}, 0, 0, 0, ""},
	{"Swamp Crab", "approach", 1316, 3, 1314, 1, map[int]int{8299: 8297}, 0, 0, 0, ""},
	{"King Sand Crab", "approach", 1316, 3, 1314, 1, map[int]int{7267: 7266}, 0, 0, 0, ""},
	{"Wyrm", "attacked", 8268, 3, 8269, 2, map[int]int{8610: 8611}, 0, 0, 0, ""},
	{"Wyrmling", "attacked", 8268, 3, 8269, 2, map[int]int{13031: 13032, 16297: 16296}, 0, 0, 0, ""},
	{"Zygomite", "picked", 12340, 2, 0, 1, map[int]int{536: 537, 1023: 1024},
		3335, 2581, 1963, "You should probably concentrate on the monster you're fighting!"},
}

func dormantFamilyOf192(id int) (*dormantFamily192, int) {
	for i := range dormantFamilies192 {
		if awake, ok := dormantFamilies192[i].pairs[id]; ok {
			return &dormantFamilies192[i], awake
		}
	}
	return nil, 0
}

type awakeState192 struct {
	family *dormantFamily192
	idle   int
	hiding int
	rising int
	target *game.Player
}

var dormant192 = struct {
	sync.Mutex
	awake   map[*game.NPC]*awakeState192
	picking map[*game.NPC]*pickState192
}{awake: map[*game.NPC]*awakeState192{},
	picking: map[*game.NPC]*pickState192{}}

type pickState192 struct {
	player *game.Player
	at     game.Location
	wait   int
	ticks  int
}

var DormantNpcsPlugin = plugins.Plugin{
	Name:        "DormantNpcs",
	Description: "Makes disguised crabs, wyrms and Zanaris' zygomites lie dormant as scenery, rising and sinking when a player steps near, attacks or picks them.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DormantNpcs", api)
		api.PersistAttribute("disguised-crabs:rock-crab-kills", 0)
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			wakeNear192(event.Player)
			dormantTick192()
		})
		api.OnCanAttack(dormantCanAttack192)
		api.OnNpcInteraction("Fungi",
			map[string]plugins.NpcInteractionHandler{"Pick": pickFungi192})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.NPC == nil {
				return
			}
			dormant192.Lock()
			delete(dormant192.awake, event.NPC)
			delete(dormant192.picking, event.NPC)
			dormant192.Unlock()
			dormantKilled192(event)
		})
		api.OnCustomEvent("bestiary:encounters", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			ids, _ := req["npcIds"].(map[int]bool)
			if ids == nil {
				return
			}
			for _, family := range dormantFamilies192 {
				for _, awake := range family.pairs {
					ids[awake] = true
				}
			}
		})
	},
}

func wakeNear192(p *game.Player) {
	if !p.IsRegistered() || mobileHitpoints191(&p.Mobile) <= 0 {
		return
	}
	at := p.Location()
	for _, npc := range p.LocalNPCs() {
		if npc == nil {
			continue
		}
		family, awakeID := dormantFamilyOf192(npc.ID)
		if family == nil || family.trigger != "approach" ||
			npc.CurrentHitpoints() <= 0 {
			continue
		}
		loc := npc.Location()
		if loc.Z != at.Z || loc.Distance(at) > 1 {
			continue
		}
		_ = awakeID
		wakeDormant192(npc, p)
	}
}

func wakeDormant192(npc *game.NPC, p *game.Player) {
	family, awakeID := dormantFamilyOf192(npc.ID)
	if family == nil {
		return
	}
	dormant192.Lock()
	if _, already := dormant192.awake[npc]; already {
		dormant192.Unlock()
		return
	}
	dormant192.awake[npc] = &awakeState192{
		family: family, rising: family.revealTick, target: p}
	dormant192.Unlock()
	npc.SetNpcTransformationID(awakeID)
	if def := npc.Definition(); def != nil {
		// Awake hitpoints come from the awake definition
		// where the registry resolves it; otherwise keep.
		_ = def
	}
	npc.PerformAnimation(family.revealAnim, 0)
	if family.revealSound > 0 && p != nil {
		sendSound191(p, family.revealSound)
	}
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
}

func sleepDormant192(npc *game.NPC) {
	npc.SetNpcTransformationID(-1)
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	dormant192.Lock()
	delete(dormant192.awake, npc)
	dormant192.Unlock()
	instance.emit("DormantNpcs", "dormant-npcs:slept",
		map[string]any{"npc": npc})
}

func dormantTick192() {
	dormant192.Lock()
	awake := make(map[*game.NPC]*awakeState192, len(dormant192.awake))
	for npc, state := range dormant192.awake {
		awake[npc] = state
	}
	picking := make(map[*game.NPC]*pickState192, len(dormant192.picking))
	for npc, state := range dormant192.picking {
		picking[npc] = state
	}
	dormant192.Unlock()
	for npc, state := range awake {
		restTick192(npc, state)
	}
	for npc, state := range picking {
		pickTick192(npc, state)
	}
}

func restTick192(npc *game.NPC, state *awakeState192) {
	if !npc.IsRegistered() {
		dormant192.Lock()
		delete(dormant192.awake, npc)
		dormant192.Unlock()
		return
	}
	if state.rising > 0 {
		state.rising--
		if state.rising == 0 {
			if queue := npc.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if state.target != nil && state.target.IsRegistered() &&
				mobileHitpoints191(&state.target.Mobile) > 0 {
				if combat := npc.GetCombat(); combat != nil {
					combat.Attack(&state.target.Mobile)
				}
			}
			state.target = nil
		}
		return
	}
	if state.hiding > 0 {
		state.hiding--
		if state.hiding == 0 {
			sleepDormant192(npc)
		}
		return
	}
	if game.InCombat(&npc.Mobile) {
		state.idle = 0
		return
	}
	state.idle++
	if state.idle < 20 { // restTicks
		return
	}
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	if state.family.hideAnim > 0 {
		npc.PerformAnimation(state.family.hideAnim, 0)
	}
	state.hiding = state.family.hideTick
	if state.hiding <= 0 {
		sleepDormant192(npc)
	}
}

func pickFungi192(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	family, _ := dormantFamilyOf192(event.NPC.ID)
	if family == nil || family.trigger != "picked" {
		return false
	}
	p := event.Player
	if combat := p.GetCombat(); combat != nil && game.InCombat(&p.Mobile) {
		p.SendMessage(family.inCombatMessage)
		return true
	}
	dormant192.Lock()
	_, already := dormant192.picking[event.NPC]
	if !already && event.NPC.CurrentHitpoints() > 0 {
		dormant192.picking[event.NPC] = &pickState192{
			player: p, at: p.Location(), wait: 1, ticks: 1}
	}
	dormant192.Unlock()
	return true
}

func pickTick192(npc *game.NPC, state *pickState192) {
	family, _ := dormantFamilyOf192(npc.ID)
	if family == nil {
		dormant192.Lock()
		delete(dormant192.picking, npc)
		dormant192.Unlock()
		return
	}
	if state.wait > 0 {
		state.wait--
		if state.wait > 0 {
			return
		}
		if !state.player.IsRegistered() ||
			!state.player.Location().Equals(state.at) {
			dormant192.Lock()
			delete(dormant192.picking, npc)
			dormant192.Unlock()
			return
		}
		state.player.PerformAnimation(family.pickAnim, 0)
		sendSound191(state.player, family.pickSound)
		return
	}
	state.ticks--
	if state.ticks > 0 {
		return
	}
	dormant192.Lock()
	delete(dormant192.picking, npc)
	_, awake := dormant192.awake[npc]
	dormant192.Unlock()
	if !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 || awake ||
		!state.player.IsRegistered() {
		return
	}
	wakeDormant192(npc, state.player)
}

func dormantCanAttack192(event *plugins.CanAttackEvent) {
	if event == nil {
		return
	}
	if attacker := event.Attacker; attacker != nil {
		if npc := attacker.AsNPC(); npc != nil {
			dormant192.Lock()
			state := dormant192.awake[npc]
			dormant192.Unlock()
			if state != nil && state.rising > 0 {
				event.Allow = plugins.BoolPtr(false)
				return
			}
		}
	}
	target := event.Target
	if target == nil {
		return
	}
	npc := target.AsNPC()
	attacker := event.Attacker
	if npc == nil || attacker == nil || attacker.AsPlayer() == nil {
		return
	}
	dormant192.Lock()
	state := dormant192.awake[npc]
	dormant192.Unlock()
	if state != nil {
		if state.rising > 0 && state.family.trigger == "picked" {
			event.Allow = plugins.BoolPtr(false)
		}
		return
	}
	if npc.CurrentHitpoints() <= 0 {
		return
	}
	if family, _ := dormantFamilyOf192(npc.ID); family != nil &&
		family.trigger == "attacked" {
		wakeDormant192(npc, attacker.AsPlayer())
	}
}

func dormantKilled192(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	if killer == nil {
		return
	}
	// Diary rows transcribed: Kourend easy sandcrab,
	// Fremennik easy five rock crabs (awake ids).
	switch event.NpcID {
	case 5935, 7206:
		instance.emit("DormantNpcs", "diary:task", map[string]any{
			"player": killer, "diary": "kourend",
			"task": "kill-a-sandcrab"})
	case 100, 102:
		kills := attrInt188(killer, "disguised-crabs:rock-crab-kills") + 1
		killer.SetAttribute("disguised-crabs:rock-crab-kills", kills)
		if kills >= 5 {
			instance.emit("DormantNpcs", "diary:task", map[string]any{
				"player": killer, "diary": "fremennik",
				"task": "kill-5-rock-crabs"})
		}
	}
}

// --- Patchy -----------------------------------------------------------------

type patchyRecipe192 struct {
	combined    int
	ingredients []int
}

var patchy192 = struct {
	sync.Mutex
	recipes map[int]patchyRecipe192
	picked  map[*game.Player]int
}{picked: map[*game.Player]int{}}

func patchyRecipes192() map[int]patchyRecipe192 {
	patchy192.Lock()
	defer patchy192.Unlock()
	if patchy192.recipes != nil {
		return patchy192.recipes
	}
	recipes := map[int]patchyRecipe192{}
	if cacheDefs != nil {
		if table, ok, err := cacheDefs.GetDbTableId("patchy_data"); err == nil && ok {
			idCol, _, _ := cacheDefs.GetDbColumn(table, "id")
			combinedCol, _, _ := cacheDefs.GetDbColumn(table, "combined")
			ingredientsCol, _, _ := cacheDefs.GetDbColumn(table, "ingredients")
			if rows, err := cacheDefs.GetDbTableRows(table); err == nil {
				for _, row := range rows {
					ingredients := []int{}
					for _, value := range row.Column(ingredientsCol) {
						ingredients = append(ingredients, attrNumber(value))
					}
					recipes[row.Int(idCol, -1)] = patchyRecipe192{
						combined: row.Int(combinedCol, -1), ingredients: ingredients}
				}
			}
		}
	}
	patchy192.recipes = recipes
	return recipes
}

type ifaceSender192 interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterface(interfaceID int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInterfaceRemoval()
}

func cacheID192(get func(string) (int, bool, error), name string) (int, bool) {
	if cacheDefs == nil {
		return 0, false
	}
	id, ok, err := get(name)
	return id, err == nil && ok
}

func openPatchy192(p *game.Player) bool {
	sender, ok := p.Session.(ifaceSender192)
	if !ok || cacheDefs == nil {
		return false
	}
	interfaceID, ok := cacheID192(cacheDefs.GetInterfaceId, "patchy")
	if !ok {
		return false
	}
	patchy192.Lock()
	delete(patchy192.picked, p)
	patchy192.Unlock()
	if varp, ok := cacheID192(cacheDefs.GetVarpId, "if1"); ok {
		p.SendVarp(varp, -1)
	}
	sender.SendClientScript(2524, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(interfaceID)
	if list, ok := cacheID192(cacheDefs.GetComponentId, "patchy:list"); ok {
		sender.SendInterfaceFlagsRange(list, -1, -1, 1<<23)
	}
	if busy, ok := cacheID192(cacheDefs.GetVarbitId, "busy"); ok {
		if s, ok := p.Session.(varbitSender); ok {
			s.SendVarbit(busy, 1)
		}
	}
	return true
}

func patchyOpen192(p *game.Player) bool {
	id, ok := cacheID192(cacheDefs.GetInterfaceId, "patchy")
	return ok && p.GetInterfaceId() == id
}

func sewPatchy192(p *game.Player, recipe patchyRecipe192) {
	for _, id := range recipe.ingredients {
		p.Inventory().DeleteNumber(id, 1)
	}
	p.Inventory().DeleteNumber(995, 500)
	p.Inventory().Adds(recipe.combined, 1)
	p.Inventory().RefreshItems()
	sendSound191(p, 2592)
	sendSound191(p, 2114)
	if sender, ok := p.Session.(ifaceSender192); ok {
		sender.SendInterfaceRemoval()
	}
	name := itemName189(p, recipe.combined)
	text := fmt.Sprintf("%s:<br><br>Patchy takes 500 coins and sews your items together.", name)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, recipe.combined, text)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() { openPatchy192(p) }))).
			Add(game.NewEndDialogue(2)))
	}
}

func confirmPatchy192(p *game.Player) {
	if !patchyOpen192(p) {
		return
	}
	patchy192.Lock()
	row, picked := patchy192.picked[p]
	patchy192.Unlock()
	recipe, ok := patchyRecipes192()[row]
	if !picked || !ok {
		return
	}
	for _, id := range recipe.ingredients {
		if !p.Inventory().Contains(id) {
			names := []string{}
			for _, ingredient := range recipe.ingredients {
				names = append(names, fmt.Sprintf("<col=ef1020>%s</col>",
					itemName189(p, ingredient)))
			}
			p.SendMessage("Patchy needs the following items: " +
				strings.Join(names, " & "))
			return
		}
	}
	if p.Inventory().GetAmount(995) < 500 {
		p.SendMessage("Patchy needs <col=ef1020>500 coins</col> to sew those together.")
		return
	}
	sewPatchy192(p, recipe)
}

var PatchyPlugin = plugins.Plugin{
	Name:        "Patchy",
	Description: "Patchy's sewing interface on Mos Le'Harmless: Sew and Talk-to open it, and Confirm sews the picked costume piece for 500 coins.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Patchy", api)
		api.OnNpcInteraction("Patchy",
			map[string]plugins.NpcInteractionHandler{
				"Sew": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					return openPatchy192(event.Player)
				}})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok || req["action"] != "open_interface" ||
				req["target"] != "Patchy" {
				return
			}
			if handled, _ := req["handled"].(bool); handled {
				return
			}
			req["handled"] = true
			req["end"] = true
			if p, _ := req["player"].(*game.Player); p != nil {
				if api.GetTaskManager() != nil {
					api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
						if p.IsRegistered() {
							openPatchy192(p)
						}
						return true
					}))
				}
			}
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			p := event.Player
			if list, ok := cacheID192(cacheDefs.GetComponentId, "patchy:list"); ok &&
				event.ButtonID == list && patchyOpen192(p) {
				row := event.Slot
				if _, known := patchyRecipes192()[row]; known {
					patchy192.Lock()
					patchy192.picked[p] = row
					patchy192.Unlock()
				} else {
					patchy192.Lock()
					delete(patchy192.picked, p)
					patchy192.Unlock()
					row = -1
				}
				if varp, ok := cacheID192(cacheDefs.GetVarpId, "if1"); ok {
					p.SendVarp(varp, row)
				}
				return
			}
			if confirm, ok := cacheID192(cacheDefs.GetComponentId, "patchy:confirm"); ok &&
				event.ButtonID == confirm {
				confirmPatchy192(p)
			}
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			if id, ok := cacheID192(cacheDefs.GetInterfaceId, "patchy"); ok &&
				attrNumber(req["interfaceId"]) == id {
				patchy192.Lock()
				delete(patchy192.picked, p)
				patchy192.Unlock()
				if busy, ok := cacheID192(cacheDefs.GetVarbitId, "busy"); ok {
					if s, ok := p.Session.(varbitSender); ok {
						s.SendVarbit(busy, 0)
					}
				}
			}
		})
	},
}

// --- TindelMarchant -----------------------------------------------------------

var tindelOutcomes192 = map[string][][2]int{
	"sword": {{20, 1279}, {37, 1293}, {17, 1277}, {7, 1291}, {6, 1281},
		{4, 1295}, {1, 1285}, {1, 1299}, {3, 1283}, {2, 1297}},
	"scimitar": {{24, 1321}, {57, 1323}, {10, 1325}, {5, 1327}, {2, 1329}},
}

func tindelOutcome192(kind string, roll int) (itemID, coins int, nothing bool) {
	boundary := 0
	for _, row := range tindelOutcomes192[kind] {
		boundary += row[0]
		if roll < boundary {
			return row[1], 0, false
		}
	}
	if roll < 99 {
		return 0, 1500 + int(randFloat192()*500), false
	}
	return 0, 0, true
}

func identifyTindel192(p *game.Player, itemID int) (ok, diary bool) {
	kind := ""
	switch itemID {
	case 686:
		kind = "sword"
	case 6721:
		kind = "scimitar"
	default:
		return false, false
	}
	if p.Inventory().GetAmount(itemID) < 1 ||
		p.Inventory().GetAmount(995) < 100 {
		return false, false
	}
	roll := int(randFloat192() * 100)
	result, coins, _ := tindelOutcome192(kind, roll)
	p.Inventory().DeleteNumber(itemID, 1)
	p.Inventory().DeleteNumber(995, 100)
	if result > 0 {
		p.Inventory().Adds(result, 1)
		p.SendMessage(fmt.Sprintf("Tindel Marchant identifies it as a %s.",
			strings.ToLower(itemName189(p, result))))
	} else if coins > 0 {
		p.Inventory().Adds(995, coins)
		p.SendMessage(fmt.Sprintf("It is a rare antique, worth %d coins.", coins))
	} else {
		p.SendMessage("It crumbles to dust in his hands.")
	}
	p.Inventory().RefreshItems()
	return true, kind == "sword" && result > 0
}

func tindelDiary192(p *game.Player, diary bool) {
	if diary && p.PrivateArea() == nil {
		instance.emit("TindelMarchant", "diary:task", map[string]any{
			"player": p, "npcId": 1358, "diary": "ardougne",
			"task": "have-tindel-marchant-identify-a-rusted-sword-for"})
	}
}

var TindelMarchantPlugin = plugins.Plugin{
	Name:        "TindelMarchant",
	Description: "Tindel Marchant in Port Khazard identifies rusted swords and scimitars for a fee, giving a random sword or scimitar and Ardougne Diary credit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TindelMarchant", api)
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil || event.NpcID != 1358 {
				return
			}
			if event.ItemID != 686 && event.ItemID != 6721 {
				return
			}
			event.Handled = true
			ok, diary := identifyTindel192(event.Player, event.ItemID)
			if ok {
				tindelDiary192(event.Player, diary)
			}
		}, nil)
		api.OnNpcInteraction("Tindel Marchant",
			map[string]plugins.NpcInteractionHandler{
				"Give-Sword": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					ok, diary := identifyTindel192(event.Player, 686)
					if ok {
						tindelDiary192(event.Player, diary)
					}
					return ok
				}})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil || event.NpcID != 1358 {
				return nil
			}
			inv := event.Player.Inventory()
			answer := func(value bool) *bool { return &value }
			switch event.StepID {
			case "KHTz9R":
				return answer(inv.GetAmount(686) == 0 && inv.GetAmount(6721) == 0)
			case "TtonTv":
				return answer(inv.GetAmount(995) < 100)
			case "GjeAqP":
				return answer(inv.GetAmount(686) > 0 && inv.GetAmount(6721) > 0)
			case "uNIJeT":
				return answer(inv.GetAmount(686) > 0)
			case "VfWqwb":
				return answer(inv.GetAmount(6721) > 0)
			}
			return nil
		})
	},
}

// --- EliteVoidKnight ----------------------------------------------------------

var eliteVoidUpgrades192 = map[int]int{8839: 13072, 8840: 13073}

func eliteVoidUpgrade192(p *game.Player, slot, itemID int) bool {
	elite, ok := eliteVoidUpgrades192[itemID]
	if !ok || slot < 0 || p.Inventory().ItemAt(slot).ID() != itemID {
		return false
	}
	if !diaryComplete189("EliteVoidKnight", p, "western", "hard") {
		p.SendMessage("You need to complete the Hard Western Provinces diary first.")
		return true
	}
	points := attrInt188(p, "pest-control:points")
	if points < 200 {
		p.SendMessage("You need 200 points to claim that reward.")
		return true
	}
	p.SetAttribute("pest-control:points", points-200)
	p.Inventory().SetItem(slot, game.NewItem(elite, 1))
	p.Inventory().RefreshItems()
	instance.emit("EliteVoidKnight", "collection-log:obtain",
		map[string]any{"player": p, "itemId": elite, "amount": 1})
	p.SendMessage(fmt.Sprintf(
		"The Elite Void Knight upgrades your armour. You have %d points left.",
		points-200))
	return true
}

var EliteVoidKnightPlugin = plugins.Plugin{
	Name:        "EliteVoidKnight",
	Description: "Lets the Elite Void Knight upgrade a Void knight top or robe to the elite version for 200 Commendation points, after the Hard Western diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("EliteVoidKnight", api)
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil || event.NpcID != 5513 {
				return nil
			}
			done := diaryComplete189("EliteVoidKnight", event.Player, "western", "hard")
			answer := func(value bool) *bool { return &value }
			switch event.Text {
			case "Before finishing the Hard Western Provinces Diary:":
				return answer(!done)
			case "After finishing the Hard Western Provinces Diary:":
				return answer(done)
			case "After finishing the Hard Western Provinces Diary and exchanging void orb for guthixian paint:":
				return answer(false)
			}
			return nil
		})
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil || event.NpcID != 5513 {
				return
			}
			event.Handled = true
			if _, ok := eliteVoidUpgrades192[event.ItemID]; !ok {
				if event.ItemID == 13072 || event.ItemID == 13073 {
					p := event.Player
					p.SendMessage("I'm afraid that cannot be upgraded.")
				} else {
					event.Player.SendMessage("No thank you.")
				}
				return
			}
			eliteVoidUpgrade192(event.Player, event.Slot, event.ItemID)
		}, nil)
	},
}

// --- ItemStyles ---------------------------------------------------------------

type styleRow192 struct{ index, objID, rowID int }

var styles192 = struct {
	sync.Mutex
	groups   map[int][]styleRow192
	byItem   map[int][]int
	sessions map[*game.Player]*styleSession192
	loaded   bool
}{sessions: map[*game.Player]*styleSession192{}}

type styleSession192 struct {
	slot, id, amount, group int
	worn                    bool
	key                     string
}

func styleCatalogue192() (map[int][]styleRow192, map[int][]int) {
	styles192.Lock()
	defer styles192.Unlock()
	if styles192.loaded {
		return styles192.groups, styles192.byItem
	}
	styles192.loaded = true
	styles192.groups = map[int][]styleRow192{}
	styles192.byItem = map[int][]int{}
	if cacheDefs == nil {
		return styles192.groups, styles192.byItem
	}
	table, ok, err := cacheDefs.GetDbTableId("item_transmog")
	if err != nil || !ok {
		return styles192.groups, styles192.byItem
	}
	groupCol, _, _ := cacheDefs.GetDbColumn(table, "group")
	indexCol, _, _ := cacheDefs.GetDbColumn(table, "group_id")
	objCol, _, _ := cacheDefs.GetDbColumn(table, "namedobj")
	rows, err := cacheDefs.GetDbTableRows(table)
	if err != nil {
		return styles192.groups, styles192.byItem
	}
	for _, row := range rows {
		group := row.Int(groupCol)
		styles192.groups[group] = append(styles192.groups[group],
			styleRow192{row.Int(indexCol), row.Int(objCol), row.ID()})
	}
	groups := []int{}
	for group := range styles192.groups {
		groups = append(groups, group)
	}
	sort.Ints(groups)
	for _, group := range groups {
		for _, row := range styles192.groups[group] {
			styles192.byItem[row.objID] = append(styles192.byItem[row.objID], group)
		}
	}
	return styles192.groups, styles192.byItem
}

func showStyles192(p *game.Player, objID, group int) bool {
	sender, ok := p.Session.(ifaceSender192)
	if !ok || cacheDefs == nil {
		return false
	}
	groups, _ := styleCatalogue192()
	if varp, ok := cacheID192(cacheDefs.GetVarpId, "item_transmog_active_obj"); ok {
		p.SendVarp(varp, objID)
	}
	if id, ok := cacheID192(cacheDefs.GetInterfaceId, "item_transmog"); ok {
		sender.SendInterface(id)
	} else {
		return false
	}
	if entries, ok := cacheID192(cacheDefs.GetComponentId, "item_transmog:entries_clickzones"); ok {
		sender.SendInterfaceFlagsRange(entries, 0, len(groups[group]), (1<<1)|(1<<10))
	}
	sender.SendClientScript(6857, game.ClientScriptInt(group))
	return true
}

var styleOptions192 = map[string]bool{
	"Change": true, "Change-style": true, "Colour": true,
	"Carve": true, "Paint": true,
}

var ItemStylesPlugin = plugins.Plugin{
	Name:        "ItemStyles",
	Description: "Opens the native style chooser for holiday cosmetics whose Change, Colour, Carve or Paint option alters their look, and applies the chosen style.",
	Register: func(api *plugins.Api) {
		instance.remember("ItemStyles", api)
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event == nil || event.Player == nil ||
				!styleOptions192[event.Option] {
				return
			}
			_, byItem := styleCatalogue192()
			groups := byItem[event.ItemID]
			if len(groups) == 0 {
				return
			}
			p := event.Player
			if p.Inventory().ItemAt(event.Slot).ID() != event.ItemID {
				return
			}
			if p.Busy() {
				return
			}
			event.Handled = true
			group := groups[0]
			if showStyles192(p, event.ItemID, group) {
				styles192.Lock()
				styles192.sessions[p] = &styleSession192{
					slot: event.Slot, id: event.ItemID,
					amount: p.Inventory().ItemAt(event.Slot).Amount(),
					group:  group}
				styles192.Unlock()
			}
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			entries, ok := cacheID192(cacheDefs.GetComponentId,
				"item_transmog:entries_clickzones")
			if !ok || event.ButtonID != entries {
				return
			}
			p := event.Player
			styles192.Lock()
			session := styles192.sessions[p]
			styles192.Unlock()
			if session == nil {
				return
			}
			groups, _ := styleCatalogue192()
			var row *styleRow192
			for i := range groups[session.group] {
				if groups[session.group][i].index == event.Slot {
					row = &groups[session.group][i]
				}
			}
			if row == nil || row.objID == session.id {
				return
			}
			if session.key != "" {
				session.id = row.objID
				if varp, ok := cacheID192(cacheDefs.GetVarpId, "item_transmog_active_obj"); ok {
					p.SendVarp(varp, row.objID)
				}
				instance.emit("ItemStyles", "item-styles:chosen",
					map[string]any{"player": p, "key": session.key, "objId": row.objID})
				return
			}
			if p.Inventory().ItemAt(session.slot).ID() != session.id {
				styles192.Lock()
				delete(styles192.sessions, p)
				styles192.Unlock()
				return
			}
			oldName := itemName189(p, session.id)
			p.Inventory().SetItem(session.slot, game.NewItem(row.objID, session.amount))
			p.Inventory().RefreshItems()
			session.id = row.objID
			if varp, ok := cacheID192(cacheDefs.GetVarpId, "item_transmog_active_obj"); ok {
				p.SendVarp(varp, row.objID)
			}
			p.SendMessage(fmt.Sprintf("You change the style of your %s.", oldName))
		})
		api.OnCustomEvent("item-styles:choose", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			objID := attrNumber(req["objId"])
			key, _ := req["key"].(string)
			if p == nil || key == "" || p.Busy() {
				return
			}
			_, byItem := styleCatalogue192()
			groups := byItem[objID]
			if len(groups) == 0 {
				return
			}
			if showStyles192(p, objID, groups[0]) {
				styles192.Lock()
				styles192.sessions[p] = &styleSession192{
					id: objID, group: groups[0], key: key}
				styles192.Unlock()
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				styles192.Lock()
				delete(styles192.sessions, event.Player)
				styles192.Unlock()
			}
		})
	},
}
