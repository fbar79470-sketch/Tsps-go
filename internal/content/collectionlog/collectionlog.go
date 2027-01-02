package collectionlog

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Plugin is the CollectionLog entry (not members-gated
// upstream).
var Plugin = plugins.Plugin{
	Name:        "CollectionLog",
	Description: "Collection log: records items obtained from drops and other sources, with the log and overview interfaces, new-item popups and a ::clog command.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(itemsAttribute, map[string]int{})
		api.PersistAttribute(countsAttribute, map[string]int{})
		api.PersistAttribute(recentAttribute, [][2]int{})
		api.PersistAttribute(notifyAttribute, notifyDefault)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.restore(event.Player)
		})
		api.OnCustomEvent("settings:setting-clicked", shared.handleSettingClicked)
		api.OnCustomEvent("player:varp-transmit", shared.handleVarpTransmit)
		api.PersistAttribute(tabAttribute, 0)
		api.PersistAttribute(categoryAttr, 0)
		api.OnCustomEvent("collection-log:open", shared.onOpen)
		api.OnCustomEvent("collection-log:close", shared.onClose)
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if shared.click(event) {
				event.Handled = true
			}
		})
		api.OnCustomEvent("npc-drops:roll", shared.onLoot)
		api.OnCustomEvent("collection-log:obtain", shared.onObtain)
		api.OnCustomEvent("collection-log:slots", shared.slotsQuery)
		api.OnCustomEvent("collection-log:obtained", shared.obtainedQuery)
		api.OnCustomEvent("collection-log:is-item", shared.isLoggedItem)
		api.OnCustomEvent("collection-log:count", shared.onCount)
		api.OnCustomEvent("collection-log:kill-count", shared.onKillCount)
		api.OnCustomEvent("shop:purchase", shared.onPurchase)
		shared.registerScoreboard242(api)
		api.RegisterCommand("clog", shared.clogCommand, game.RightsAdministrator,
			"Collection log: ::clog <item> [amount] | count <category> <n> | reset")
	},
}

func init() { plugins.Register(Plugin) }

// --- payload helpers (map or struct, as other content emits) ---

// structValue dereferences a struct payload, or reports false.
func structValue(payload any) (reflect.Value, bool) {
	value := reflect.ValueOf(payload)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false
		}
		value = value.Elem()
	}
	return value, value.Kind() == reflect.Struct
}

func payloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		if p, _ := m["player"].(*game.Player); p != nil {
			return p
		}
		p, _ := m["killer"].(*game.Player)
		return p
	}
	if value, ok := structValue(payload); ok {
		for _, field := range []string{"Player", "Killer"} {
			if f := value.FieldByName(field); f.IsValid() {
				if p, _ := f.Interface().(*game.Player); p != nil {
					return p
				}
			}
		}
	}
	return nil
}

func payloadString(payload any, mapKey, field string) string {
	if m, ok := payload.(map[string]any); ok {
		v, _ := m[mapKey].(string)
		return v
	}
	if value, ok := structValue(payload); ok {
		if f := value.FieldByName(field); f.IsValid() && f.Kind() == reflect.String {
			return f.String()
		}
	}
	return ""
}

// payloadInt reads an int field, reporting presence: a map
// key present with 0 is a real 0 (an amount of 0 logs
// nothing), while an absent key takes the caller's default,
// as upstream's `?? 1`. A struct field is always present.
func payloadInt(payload any, mapKeys []string, fields []string) (int, bool) {
	if m, ok := payload.(map[string]any); ok {
		for _, key := range mapKeys {
			if v, present := m[key]; present && v != nil {
				return anyInt(v), true
			}
		}
		return 0, false
	}
	if value, ok := structValue(payload); ok {
		for _, field := range fields {
			if f := value.FieldByName(field); f.IsValid() {
				switch f.Kind() {
				case reflect.Int, reflect.Int32, reflect.Int64:
					return int(f.Int()), true
				case reflect.Float64:
					return int(f.Float()), true
				}
			}
		}
	}
	return 0, false
}

func payloadBool(payload any, mapKey, field string) bool {
	if m, ok := payload.(map[string]any); ok {
		v, _ := m[mapKey].(bool)
		return v
	}
	if value, ok := structValue(payload); ok {
		if f := value.FieldByName(field); f.IsValid() && f.Kind() == reflect.Bool {
			return f.Bool()
		}
	}
	return false
}

func setPayloadBool(payload any, mapKey, field string, value bool) {
	if m, ok := payload.(map[string]any); ok {
		m[mapKey] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		if f := v.Elem().FieldByName(field); f.IsValid() && f.CanSet() && f.Kind() == reflect.Bool {
			f.SetBool(value)
		}
	}
}

func setPayloadInt(payload any, mapKey, field string, value int) {
	if m, ok := payload.(map[string]any); ok {
		m[mapKey] = value
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct {
		if f := v.Elem().FieldByName(field); f.IsValid() && f.CanSet() && f.Kind() == reflect.Int {
			f.SetInt(int64(value))
		}
	}
}

func payloadItemID(payload any) int {
	id, _ := payloadInt(payload, []string{"itemId", "id"}, []string{"ItemID", "ItemId", "ID"})
	return id
}

func payloadAmount(payload any) int {
	if amount, present := payloadInt(payload, []string{"amount"}, []string{"Amount"}); present {
		return amount
	}
	return 1
}

// --- event handlers ---

// onObtain answers "collection-log:obtain". A category guard
// that the item is not in refuses the whole request, as
// upstream (added stays unset).
func (s *state) onObtain(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	itemID := payloadItemID(payload)
	if category := payloadString(payload, "category", "Category"); category != "" {
		found := false
		for _, c := range s.load().categoriesOf(itemID) {
			if c.name == category {
				found = true
				break
			}
		}
		if !found {
			return
		}
	}
	added := s.obtain(p, itemID, payloadAmount(payload),
		payloadBool(payload, "ensure", "Ensure"),
		payloadBool(payload, "silent", "Silent"))
	setPayloadBool(payload, "added", "Added", added)
}

// slotsQuery answers "collection-log:slots": the category's
// slots filled ("Hard Treasure Trails"), or every slot with
// no category, as the log's own total counts them. An unknown
// category leaves count unset.
func (s *state) slotsQuery(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	category := payloadString(payload, "category", "Category")
	if category == "" {
		if m, ok := payload.(map[string]any); ok {
			if _, present := m["category"]; present && m["category"] != nil {
				return // named, but not a string: no such category
			}
		}
		setPayloadInt(payload, "count", "Count", s.uniqueCount(p, nil))
		return
	}
	categories := s.load().categoriesNamed(category)
	if len(categories) == 0 {
		return
	}
	items := s.items(p)
	n := 0
	for _, itemID := range categories[0].items {
		if items[itemID] > 0 {
			n++
		}
	}
	setPayloadInt(payload, "count", "Count", n)
}

// obtainedQuery answers "collection-log:obtained", for a
// logged item only (the Lost Property shop's "obtained
// before"); anything else leaves count unset.
func (s *state) obtainedQuery(payload any) {
	p := payloadPlayer(payload)
	itemID := payloadItemID(payload)
	if p != nil && s.load().isLogged(itemID) {
		setPayloadInt(payload, "count", "Count", s.obtained(p, itemID))
	}
}

// isLoggedItem answers "collection-log:is-item".
func (s *state) isLoggedItem(payload any) {
	setPayloadBool(payload, "logged", "Logged",
		s.load().isLogged(payloadItemID(payload)))
}

// onCount answers "collection-log:count": tally every
// category of that name.
func (s *state) onCount(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	amount := payloadAmount(payload)
	for _, c := range s.load().categoriesNamed(
		payloadString(payload, "category", "Category")) {
		s.addCategoryCount(p, c, amount)
	}
}

// onKillCount answers "collection-log:kill-count" (Phase
// 209 gap fix: Group Ironman restrictions asked, nobody
// answered): the named category's tally. An unknown
// category leaves count at the asker's default.
func (s *state) onKillCount(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	categories := s.load().categoriesNamed(
		payloadString(payload, "category", "Category"))
	if len(categories) == 0 {
		return
	}
	setPayloadInt(payload, "count", "Count",
		s.categoryCounts(p, categories[0])[0])
}

// onPurchase answers "shop:purchase": buying original stock
// from a reward shop logs the item.
func (s *state) onPurchase(payload any) {
	if !rewardShops[payloadString(payload, "shopName", "ShopName")] ||
		!payloadBool(payload, "originalStock", "OriginalStock") {
		return
	}
	if p := payloadPlayer(payload); p != nil {
		s.obtain(p, payloadItemID(payload), payloadAmount(payload), false, false)
	}
}

// categoriesForNPC is the categories a kill of that NPC
// tallies: its alias's category, or its own name's.
func (s *state) categoriesForNPC(name string) []*category {
	if alias, ok := categoryByNPC[name]; ok {
		name = alias
	}
	return s.load().categoriesNamed(name)
}

// lootNPCName resolves the roll's NPC name: an explicit name,
// else the cache name of its id.
func (s *state) lootNPCName(payload any) string {
	if name := payloadString(payload, "npcName", "NPCName"); name != "" {
		return name
	}
	if id, present := payloadInt(payload,
		[]string{"npcId", "npcID"}, []string{"NpcID", "NPCID"}); present && id != 0 {
		return s.npcName(id)
	}
	if value, ok := structValue(payload); ok {
		if f := value.FieldByName("NPC"); f.IsValid() {
			if npc, _ := f.Interface().(*game.NPC); npc != nil {
				return s.npcName(npc.ContentID())
			}
		}
	}
	if m, ok := payload.(map[string]any); ok {
		if npc, _ := m["npc"].(*game.NPC); npc != nil {
			return s.npcName(npc.ContentID())
		}
	}
	return ""
}

// lootCountKill reads countKill: false (a boss's pet re-roll,
// or loot whose kill its plugin counts through
// "collection-log:count") logs items without tallying a
// second kill. Absent counts the kill.
func lootCountKill(payload any) bool {
	if m, ok := payload.(map[string]any); ok {
		if v, present := m["countKill"]; present {
			count, _ := v.(bool)
			return count
		}
		return true
	}
	if value, ok := structValue(payload); ok {
		if f := value.FieldByName("CountKill"); f.IsValid() &&
			f.Kind() == reflect.Pointer && !f.IsNil() {
			if count, ok := f.Interface().(*bool); ok {
				return *count
			}
		}
	}
	return true
}

type lootDrop struct{ itemID, amount int }

// lootDrops reads the roll's drops across payload shapes
// ([]npcdrops.Drop in Go, {itemId, amount} maps upstream).
func lootDrops(payload any) ([]lootDrop, bool) {
	var drops reflect.Value
	if m, ok := payload.(map[string]any); ok {
		raw, present := m["drops"]
		if !present || raw == nil {
			return nil, false
		}
		drops = reflect.ValueOf(raw)
	} else if value, ok := structValue(payload); ok {
		drops = value.FieldByName("Drops")
		if !drops.IsValid() {
			return nil, false
		}
	} else {
		return nil, false
	}
	if drops.Kind() != reflect.Slice && drops.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]lootDrop, 0, drops.Len())
	for i := 0; i < drops.Len(); i++ {
		drop := drops.Index(i).Interface()
		out = append(out, lootDrop{
			itemID: payloadItemID(drop),
			amount: payloadAmount(drop),
		})
	}
	return out, true
}

// onLoot answers "npc-drops:roll": a loot roll, read once
// every handler has finished with it (upstream queueMicrotask;
// Go handlers run in subscription order, so the read is
// deferred to a zero-delay task — the emitter's final drops
// are on the payload by then, and the tally still lands
// before the next tick's counts). With no task manager
// installed the read is immediate, as later documents.
func (s *state) onLoot(payload any) {
	if payloadPlayer(payload) == nil {
		return
	}
	if _, ok := lootDrops(payload); !ok {
		return
	}
	s.later(0, func() {
		p := payloadPlayer(payload)
		drops, ok := lootDrops(payload)
		if p == nil || !ok {
			return
		}
		if name := s.lootNPCName(payload); name != "" && lootCountKill(payload) {
			for _, c := range s.categoriesForNPC(name) {
				s.addCategoryCount(p, c, 1)
			}
		}
		for _, drop := range drops {
			s.obtain(p, drop.itemID, drop.amount, false, false)
		}
	})
}

// --- ::clog ---

const clogUsage = "Usage: ::clog <item name|id> [amount] | ::clog count <category> <n> | ::clog reset"

func (s *state) findItem(text string) (int, bool) {
	if id, err := strconv.Atoi(text); err == nil {
		return id, true
	}
	for _, t := range s.load().tabs {
		for _, c := range t.categories {
			for _, id := range c.items {
				if strings.EqualFold(s.itemName(id), text) {
					return id, true
				}
			}
		}
	}
	return 0, false
}

func (s *state) clogCommand(event *game.CommandEvent) bool {
	p := event.Player
	args := event.Parts[1:]
	if len(args) > 0 && strings.EqualFold(args[0], "reset") {
		s.reset(p)
		p.SendMessage("Your collection log has been cleared.")
		return true
	}
	if len(args) >= 3 && strings.EqualFold(args[0], "count") {
		if n, err := strconv.Atoi(args[len(args)-1]); err == nil {
			name := strings.Join(args[1:len(args)-1], " ")
			matches := s.load().categoriesNamed(name)
			if len(matches) == 0 {
				p.SendMessage(fmt.Sprintf(
					"No collection log category is called %q.", name))
			}
			for _, c := range matches {
				s.setCategoryCount(p, c, n)
			}
			if len(matches) > 0 {
				p.SendMessage(fmt.Sprintf("%s: %d.", matches[0].name, n))
			}
			return true
		}
	}
	amount := 1
	if len(args) > 1 {
		if n, err := strconv.Atoi(args[len(args)-1]); err == nil && n >= 0 {
			amount = n
			args = args[:len(args)-1]
		}
	}
	itemID, found := 0, false
	if len(args) > 0 {
		itemID, found = s.findItem(strings.Join(args, " "))
	}
	if !found || !s.load().isLogged(itemID) {
		if len(args) > 0 {
			p.SendMessage(fmt.Sprintf(
				"%q is not in the collection log.", strings.Join(args, " ")))
		} else {
			p.SendMessage(clogUsage)
		}
		return true
	}
	s.obtain(p, itemID, amount, false, false)
	p.SendMessage(fmt.Sprintf("%s: %d obtained.",
		s.itemName(itemID), s.obtained(p, itemID)))
	return true
}
