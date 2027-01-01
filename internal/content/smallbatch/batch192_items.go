package smallbatch

// Phase 192 items: OpenableItems, OrnamentKits,
// SteelKeyRing, MasterScrollBook, TransformationRings,
// RingOfShadows, AncientRingCrafting, CircletOfWater,
// ElementalTomes, FerociousGloves, BoltPouch. See
// batch192.go header for gap fixes and named gaps.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// protectFields192 reads Player and sets Protected on the
// desert package's typed ProtectRequest without importing it
// (smallbatch is registered alongside desert; a direct import
// would cycle through content wiring in tests).
func protectFields192(payload any) (*game.Player, func()) {
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, func() {}
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, func() {}
	}
	var player *game.Player
	if field := value.FieldByName("Player"); field.IsValid() {
		player, _ = field.Interface().(*game.Player)
	}
	return player, func() {
		if field := value.FieldByName("Protected"); field.IsValid() && field.CanSet() {
			field.SetBool(true)
		}
	}
}

func restricted192(item game.Item) bool {
	for _, key := range []string{game.ItemPresetMeta,
		game.ItemUntradeableMeta, game.ItemUnbankableMeta} {
		if raw, ok := item.GetMetaValue(key); ok && string(raw) == "true" {
			return true
		}
	}
	return false
}

func itemBox192(p *game.Player, itemID int, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)).
			Add(game.NewEndDialogue(1)))
	}
}

func statement192(p *game.Player, text string) {
	dialogueBox188(p, game.NewStatementDialogue(0, text))
}

// --- OpenableItems ------------------------------------------------------------

type openableContent192 struct{ id, amount int }
type openablePack192 struct {
	name     string
	contents []openableContent192
}
type openableEntry192 struct {
	id, min, max, weight int
	noted                bool
}
type openableTable192 struct {
	rolls   int // -1 = all
	entries []openableEntry192
}
type openableLootRow192 struct {
	name, message, entrana string
	items                  []int
	box, spam              bool
	sound                  int
	wording                map[int]string
	tables                 []openableTable192
}

func notedID192(p *game.Player, id int, noted bool) int {
	if !noted {
		return id
	}
	if defs := p.ItemDefinitions(); defs != nil {
		// Note id resolution: un-note is the inverse; the
		// cache definition carries the note id.
		_ = defs
	}
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(id); def != nil && def.NotedID > 0 {
			return def.NotedID
		}
	}
	return id
}

func stackable192(p *game.Player, id int) bool {
	if defs := p.ItemDefinitions(); defs != nil {
		return defs.IsStackable(id)
	}
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(id); def != nil {
			return def.Stackability != 2
		}
	}
	return false
}

func isNoted192(p *game.Player, id int) bool {
	if defs := p.ItemDefinitions(); defs != nil {
		return defs.IsNoted(id)
	}
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(id); def != nil {
			return def.Note > 0
		}
	}
	return false
}

func openPack192(pack openablePack192, event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	inv := p.Inventory()
	if isNoted192(p, event.ItemID) ||
		inv.ItemAt(event.Slot).ID() != event.ItemID {
		return false
	}
	rewards := []game.Item{}
	for _, content := range pack.contents {
		id := notedID192(p, content.id, !stackable192(p, content.id))
		rewards = append(rewards, game.NewItem(id, content.amount))
	}
	held := inv.ItemAt(event.Slot)
	left := held.Amount() - 1
	if left > 0 {
		inv.SetItem(event.Slot, game.NewItem(held.ID(), left))
	} else {
		inv.SetItem(event.Slot, game.NewItem(-1, 0))
	}
	free := inv.GetFreeSlots()
	fits := true
	for _, reward := range rewards {
		if inv.GetAddableAmount(reward) < reward.Amount() {
			fits = false
		}
		if !inv.Contains(reward.ID()) {
			free--
		}
	}
	if !fits || free < 0 {
		inv.SetItem(event.Slot, held)
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	for _, reward := range rewards {
		inv.Adds(reward.ID(), reward.Amount())
	}
	inv.RefreshItems()
	sendSound191(p, 3616)
	return true
}

func lootSlotsNeeded192(p *game.Player, container openableLootRow192) int {
	total := 0
	for _, table := range container.tables {
		widest := 0
		sum := 0
		for _, entry := range table.entries {
			slots := 1
			if !entry.noted && !stackable192(p, entry.id) {
				slots = entry.max
			}
			sum += slots
			if slots > widest {
				widest = slots
			}
		}
		if table.rolls < 0 {
			total += sum
		} else if widest > 1 {
			total += table.rolls * widest
		} else if table.rolls < len(table.entries) {
			total += table.rolls
		} else {
			total += len(table.entries)
		}
	}
	return total
}

func rollEntry192(table openableTable192) openableEntry192 {
	total := 0
	for _, entry := range table.entries {
		total += entry.weight
	}
	roll := randFloat192() * float64(total)
	for _, entry := range table.entries {
		roll -= float64(entry.weight)
		if roll < 0 {
			return entry
		}
	}
	return table.entries[len(table.entries)-1]
}

func openLoot192(container openableLootRow192, event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	inv := p.Inventory()
	if len(container.items) > 0 {
		known := false
		for _, id := range container.items {
			if id == event.ItemID {
				known = true
			}
		}
		if !known {
			return false
		}
	}
	if isNoted192(p, event.ItemID) ||
		inv.ItemAt(event.Slot).ID() != event.ItemID {
		return false
	}
	if container.entrana != "" && onEntrana192(p.Location()) {
		p.SendMessage(container.entrana)
		return true
	}
	needed := lootSlotsNeeded192(p, container)
	freed := 0
	if inv.ItemAt(event.Slot).Amount() == 1 {
		freed = 1
	}
	if inv.GetFreeSlots()+freed < needed {
		itemBox192(p, event.ItemID, fmt.Sprintf(
			"You don't have enough inventory space to open that. You need at least %d spaces.", needed))
		return true
	}
	held := inv.ItemAt(event.Slot)
	if held.Amount() > 1 {
		inv.SetItem(event.Slot, game.NewItem(held.ID(), held.Amount()-1))
	} else {
		inv.SetItem(event.Slot, game.NewItem(-1, 0))
	}
	rolled := []openableEntry192{}
	for _, table := range container.tables {
		if table.rolls < 0 {
			rolled = append(rolled, table.entries...)
		} else {
			for i := 0; i < table.rolls; i++ {
				rolled = append(rolled, rollEntry192(table))
			}
		}
	}
	instance.emit("OpenableItems", "openable-items:rolled", map[string]any{
		"player": p, "name": container.name, "rolled": rolled})
	rewards := []game.Item{}
	for _, entry := range rolled {
		amount := entry.min
		if entry.max > entry.min {
			amount += int(randFloat192() * float64(entry.max-entry.min+1))
		}
		reward := game.NewItem(notedID192(p, entry.id, entry.noted), amount)
		rewards = append(rewards, reward)
		inv.Adds(reward.ID(), reward.Amount())
	}
	inv.RefreshItems()
	if container.sound > 0 {
		sendSound191(p, container.sound)
	}
	if container.message != "" && len(rewards) > 0 {
		first := rewards[0]
		text := container.wording[first.ID()]
		if text == "" {
			text = strings.ToLower(itemName189(p, first.ID()))
		}
		message := strings.Replace(container.message, "{item}", text, 1)
		switch {
		case container.box:
			itemBox192(p, first.ID(), message)
		case container.spam:
			p.SendTypedMessage(105, message, "")
		default:
			p.SendMessage(message)
		}
	}
	for _, reward := range rewards {
		id := reward.ID()
		if defs := p.ItemDefinitions(); defs != nil {
			id = defs.UnNote(id)
		}
		instance.emit("OpenableItems", "collection-log:obtain",
			map[string]any{"player": p, "itemId": id, "amount": reward.Amount()})
	}
	if container.name == "Spoils of War" && randFloat192()*400 < 1 {
		instance.emit("OpenableItems", "pets:award", map[string]any{
			"player": p, "itemId": 25348, "source": "soul-wars:spoils-of-war",
			"awarded": false})
	}
	return true
}

// onEntrana192 is the main island bounds (areas/entrana).
func onEntrana192(loc game.Location) bool {
	return loc.X >= 2800 && loc.X <= 2900 && loc.Y >= 3300 && loc.Y <= 3400
}

var OpenableItemsPlugin = plugins.Plugin{
	Name:        "OpenableItems",
	Description: "Gives the Open option on item packs, caskets, oysters, gem bags, sacks and similar items that hand over fixed or random contents.",
	Register: func(api *plugins.Api) {
		instance.remember("OpenableItems", api)
		for _, pack := range openablePacks192 {
			pack := pack
			api.OnItemActionNamed(pack.name,
				map[string]plugins.ItemActionHandler{
					"Open": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						return openPack192(pack, event)
					}}, nil)
		}
		for _, container := range openableLoot192 {
			container := container
			api.OnItemActionNamed(container.name,
				map[string]plugins.ItemActionHandler{
					"Open": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						return openLoot192(container, event)
					}}, nil)
		}
	},
}

// --- OrnamentKits -------------------------------------------------------------

type ornamentMaterial192 struct {
	id, amount int
	name       string
}
type ornamentRow192 struct {
	kit, base, result, worn int
	name                    string
	refund, cleaningCloth   bool
	consumeKit, revertable  bool
	allowGracefulVariants   bool
	materials               []ornamentMaterial192
}

var gracefulBases192 = map[int]bool{
	11850: true, 11852: true, 11854: true,
	11856: true, 11858: true, 11860: true,
}

func ornamentByKitBase192(kit, base int) *ornamentRow192 {
	for i := range ornamentRows192 {
		row := &ornamentRows192[i]
		if row.kit == kit && row.base == base {
			return row
		}
	}
	return nil
}

func ornamentByResult192(id int) *ornamentRow192 {
	for i := range ornamentRows192 {
		row := &ornamentRows192[i]
		if row.result == id || (row.worn > 0 && row.worn == id) {
			return row
		}
	}
	return nil
}

func gracefulBase192(id int) int {
	for _, row := range ornamentRows192 {
		if gracefulBases192[row.base] &&
			(row.result == id || (row.worn > 0 && row.worn == id)) {
			return row.base
		}
	}
	return id
}

func applyOrnament192(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	inv := p.Inventory()
	type match struct {
		row       *ornamentRow192
		kitSlot   int
		baseSlot  int
		kit, base game.Item
	}
	var found *match
	for _, candidate := range []match{
		{kitSlot: event.UsedItemSlot, baseSlot: event.UsedWithItemSlot,
			kit: event.UsedItem, base: event.UsedWithItem},
		{kitSlot: event.UsedWithItemSlot, baseSlot: event.UsedItemSlot,
			kit: event.UsedWithItem, base: event.UsedItem},
	} {
		base := gracefulBase192(candidate.base.ID())
		row := ornamentByKitBase192(candidate.kit.ID(), base)
		if row == nil {
			continue
		}
		if base != candidate.base.ID() && !row.allowGracefulVariants {
			continue
		}
		candidate.row = row
		c := candidate
		found = &c
		break
	}
	if found == nil {
		return
	}
	row := found.row
	if inv.ItemAt(found.kitSlot).ID() != row.kit ||
		inv.ItemAt(found.baseSlot).ID() != found.base.ID() ||
		found.kit.Amount() != 1 || found.base.Amount() != 1 {
		return
	}
	if ornamentByResult192(found.base.ID()) != nil &&
		gracefulBase192(found.base.ID()) == row.base &&
		found.base.ID() != row.base {
		return // already ornamented
	}
	event.Handled = true
	if restricted192(found.kit) ||
		(row.refund && restricted192(found.base)) {
		p.SendMessage("You cannot use restricted items to upgrade equipment.")
		return
	}
	for _, material := range row.materials {
		if inv.GetAmount(material.id) < material.amount {
			p.SendMessage(fmt.Sprintf("You need %s %s to use the %s.",
				comma189(material.amount), material.name,
				strings.ToLower(row.name)))
			return
		}
	}
	if row.consumeKit {
		inv.DeleteAtSlot(found.kitSlot, 1, false)
	}
	for _, material := range row.materials {
		inv.DeleteNumber(material.id, material.amount)
	}
	base := inv.ItemAt(found.baseSlot)
	base.SetID(row.result)
	inv.SetItem(found.baseSlot, base)
	inv.RefreshItems()
	if p.Equipment() != nil {
		p.Equipment().RefreshItems()
	}
	p.SendMessage(fmt.Sprintf("You apply the %s.", strings.ToLower(row.name)))
	instance.emit("OrnamentKits", "ornament-kits:applied", map[string]any{
		"player": p, "kit": row.name, "result": row.result})
}

func cleanDye192(event *plugins.PluginItemOnItemEvent) {
	const cleaningCloth = 3188
	p := event.Player
	inv := p.Inventory()
	clothSlot, itemSlot := event.UsedItemSlot, event.UsedWithItemSlot
	item := event.UsedWithItem
	if event.UsedItemID != cleaningCloth {
		clothSlot, itemSlot = event.UsedWithItemSlot, event.UsedItemSlot
		item = event.UsedItem
	}
	if inv.ItemAt(clothSlot).ID() != cleaningCloth {
		return
	}
	row := ornamentByResult192(item.ID())
	if row == nil || !row.cleaningCloth ||
		inv.ItemAt(itemSlot).ID() != item.ID() || item.Amount() != 1 {
		return
	}
	cleaned := inv.ItemAt(itemSlot)
	cleaned.SetID(row.base)
	inv.SetItem(itemSlot, cleaned)
	inv.RefreshItems()
	p.SendMessage("You wipe the colour off your weapon.")
	event.Handled = true
}

func revertOrnament192(event *plugins.PluginItemActionEvent) {
	if event.Option != "Revert" && event.Option != "Dismantle" &&
		event.Option != "Detach" {
		return
	}
	row := ornamentByResult192(event.ItemID)
	if row == nil || row.cleaningCloth || !row.revertable {
		return
	}
	p := event.Player
	inv := p.Inventory()
	if inv.ItemAt(event.Slot).ID() != event.ItemID {
		return
	}
	event.Handled = true
	if row.refund {
		if restricted192(inv.ItemAt(event.Slot)) {
			p.SendMessage("Preset items cannot be used for this.")
			return
		}
		if inv.GetAddableAmount(game.NewItem(row.kit, 1)) < 1 {
			p.SendMessage("You don't have enough inventory space to do that.")
			return
		}
	}
	item := inv.ItemAt(event.Slot)
	item.SetID(row.base)
	inv.SetItem(event.Slot, item)
	if row.refund {
		inv.Adds(row.kit, 1)
	}
	inv.RefreshItems()
	if p.Equipment() != nil {
		p.Equipment().RefreshItems()
	}
	p.SendMessage(fmt.Sprintf("You revert the %s.", strings.ToLower(row.name)))
}

var OrnamentKitsPlugin = plugins.Plugin{
	Name:        "OrnamentKits",
	Description: "Lets ornament kits and colour recolours be applied to their base items and reverted, with refunds where the Wiki says the kit is returned.",
	Register: func(api *plugins.Api) {
		instance.remember("OrnamentKits", api)
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil || event.Handled {
				return
			}
			applyOrnament192(event)
			if !event.Handled {
				cleanDye192(event)
			}
		}, nil)
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event == nil || event.Player == nil || event.Handled {
				return
			}
			revertOrnament192(event)
		})
		// Gap fix: player-death:cosmetic answerer.
		api.OnCustomEvent(game.DeathCosmeticEventName, func(payload any) {
			query, ok := payload.(*game.DeathCosmeticQuery)
			if !ok || query == nil {
				return
			}
			row := ornamentByResult192(query.Item.ID())
			if row == nil || row.kit <= 0 {
				return
			}
			if row.kit == 28017 { // Bounty Hunter ornament kit
				query.Cosmetic = true
				return
			}
			if query.Player != nil {
				if defs := query.Player.ItemDefinitions(); defs != nil &&
					defs.IsTradeable(row.kit) {
					query.Cosmetic = true
				}
			}
		})
	},
}

// --- SteelKeyRing -------------------------------------------------------------

const steelKeyRingID192 = 4446

type steelKey192 struct {
	id          int
	description string
	name        string
	model       int
}

var steelKeys192 = []steelKey192{
	{6792, "Key to the Spirits of the Elid cave.", "Key", 10216},
	{2887, "Elemental workshop key.", "", 0},
	{605, "Allows access to Rashiliyia's tomb.", "", 0},
	{983, "Allows access to Edgeville dungeon.", "", 0},
	{4077, "Crystal mine key.", "Crystal mine key", 0},
	{1590, "Opens door in Taverley dungeon.", "", 0},
	{6754, "Key to find hidden treasure!", "Key", 0},
	{1542, "Allows access to Melzar's maze.", "", 0},
	{1839, "Allows access to the Desert Mining Camp.", "", 0},
	{6104, "Allows access to the Mourner Tunnels.", "", 0},
	{85, "Allows access to the shed in McGrubor's Wood.", "", 0},
	{759, "Allows access to the Phoenix Gang's weapon store.", "", 0},
	{1843, "Allows access to the mine in the Desert Mining Camp.", "", 0},
}

func steelKeyOf192(id int) *steelKey192 {
	for i := range steelKeys192 {
		if steelKeys192[i].id == id {
			return &steelKeys192[i]
		}
	}
	return nil
}

func keyRingContents192(p *game.Player) []int {
	out := []int{}
	seen := map[int]bool{}
	switch saved := p.GetAttribute("steel-key-ring:keys").(type) {
	case []any:
		for _, value := range saved {
			id := attrNumber(value)
			if steelKeyOf192(id) != nil && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	case []int:
		for _, id := range saved {
			if steelKeyOf192(id) != nil && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

func setKeyRingContents192(p *game.Player, keys []int) {
	saved := make([]any, len(keys))
	for i, id := range keys {
		saved[i] = id
	}
	p.SetAttribute("steel-key-ring:keys", saved)
}

func keyRingBanked192(p *game.Player) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil &&
			bank.GetAmount(steelKeyRingID192) > 0 {
			return true
		}
	}
	return false
}

var keyRing192 = struct {
	sync.Mutex
	selections map[*game.Player]int
}{selections: map[*game.Player]int{}}

func refreshKeyRing192(p *game.Player) {
	sender, ok := p.Session.(interface {
		SendString(string, int)
		SendInterfaceDisplayState(int, bool)
		SendInterfaceRawModel(int, int)
		SendClientScript(int, ...game.ClientScriptArg)
		SendInterfaceFlagsRange(int, int, int, int)
	})
	if !ok || cacheDefs == nil {
		return
	}
	keys := keyRingContents192(p)
	keyRing192.Lock()
	index := keyRing192.selections[p]
	if index >= len(keys) {
		index = len(keys) - 1
	}
	if index < 0 {
		index = 0
	}
	keyRing192.selections[p] = index
	keyRing192.Unlock()
	id := -1
	if len(keys) > 0 {
		id = keys[index]
	}
	component := func(name string) int {
		cid, _ := cacheID192(cacheDefs.GetComponentId, "favour_keyring:"+name)
		return cid
	}
	name, description := "Steel key ring", "There are no keys on your key ring."
	if id >= 0 {
		key := steelKeyOf192(id)
		name = key.name
		if name == "" {
			name = itemName189(p, id)
		}
		description = key.description
	}
	sender.SendString(name, component("name"))
	sender.SendString(description, component("desc"))
	sender.SendInterfaceDisplayState(component("main"), id < 0)
	sender.SendInterfaceDisplayState(component("main_highlight"), id < 0)
	if id >= 0 && cacheDefs.GetItem(id) != nil {
		sender.SendInterfaceRawModel(component("main"), cacheDefs.GetItem(id).Model)
		model := steelKeyOf192(id).model
		if model == 0 {
			model = 5623
		}
		sender.SendInterfaceRawModel(component("main_highlight"), model)
	}
	for offset := 1; offset <= 5; offset++ {
		at := index + offset - 1
		hidden := at >= len(keys)
		sender.SendInterfaceDisplayState(
			component(fmt.Sprintf("plus%d", offset)), hidden)
		if !hidden && cacheDefs.GetItem(keys[at]) != nil {
			sender.SendInterfaceRawModel(
				component(fmt.Sprintf("plus%d", offset)),
				cacheDefs.GetItem(keys[at]).Model)
		}
	}
	previous, next := -1, -1
	if index > 0 {
		previous = keys[index-1]
	}
	if index+1 < len(keys) {
		next = keys[index+1]
	}
	sender.SendClientScript(861, game.ClientScriptInt(id),
		game.ClientScriptInt(previous), game.ClientScriptInt(next),
		game.ClientScriptInt(len(keys)))
	sender.SendInterfaceFlagsRange(component("buttons"), 0, 2, 1)
}

var SteelKeyRingPlugin = plugins.Plugin{
	Name:        "SteelKeyRing",
	Description: "Stores reusable keys and opens the native Check-keys interface.",
	Register: func(api *plugins.Api) {
		instance.remember("SteelKeyRing", api)
		api.PersistAttribute("steel-key-ring:keys", []any{})
		api.PersistAttribute("steel-key-ring:received", false)
		api.OnItemActionNamed("Steel key ring",
			map[string]plugins.ItemActionHandler{
				"Check-keys": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil ||
						event.ItemID != steelKeyRingID192 {
						return false
					}
					p := event.Player
					if p.Inventory().GetAmount(steelKeyRingID192) <= 0 {
						return true
					}
					keyRing192.Lock()
					keyRing192.selections[p] = 0
					keyRing192.Unlock()
					if sender, ok := p.Session.(ifaceSender192); ok &&
						cacheDefs != nil {
						if buttons, ok := cacheID192(cacheDefs.GetComponentId,
							"favour_keyring:buttons"); ok {
							sender.SendInterface(buttons >> 16)
						}
					}
					refreshKeyRing192(p)
					return true
				}}, nil)
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			ringSlot, keySlot := event.UsedItemSlot, event.UsedWithItemSlot
			keyID := event.UsedWithItemID
			if event.UsedItemID != steelKeyRingID192 {
				ringSlot, keySlot = event.UsedWithItemSlot, event.UsedItemSlot
				keyID = event.UsedItemID
			}
			if p.Inventory().ItemAt(ringSlot).ID() != steelKeyRingID192 ||
				ringSlot == keySlot {
				return
			}
			event.Handled = true
			if steelKeyOf192(keyID) == nil {
				p.SendMessage("That key cannot be added to your key ring.")
				return
			}
			if restricted192(p.Inventory().ItemAt(keySlot)) {
				p.SendMessage("You cannot add that item to your key ring.")
				return
			}
			keys := keyRingContents192(p)
			for _, id := range keys {
				if id == keyID {
					p.SendMessage("That key is already on your key ring.")
					return
				}
			}
			p.Inventory().DeleteAtSlot(keySlot, 1, true)
			setKeyRingContents192(p, append(keys, keyID))
			p.SendMessage(fmt.Sprintf("You add the %s to your key ring.",
				strings.ToLower(itemName189(p, keyID))))
		}, nil)
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			buttons, ok := cacheID192(cacheDefs.GetComponentId, "favour_keyring:buttons")
			if !ok || event.ButtonID != buttons {
				return
			}
			p := event.Player
			keyRing192.Lock()
			index, open := keyRing192.selections[p]
			keyRing192.Unlock()
			if !open || p.Inventory().GetAmount(steelKeyRingID192) <= 0 {
				return
			}
			keys := keyRingContents192(p)
			switch event.Action {
			case 0:
				if index < len(keys) {
					id := keys[index]
					if p.Inventory().GetFreeSlots() < 1 {
						p.SendMessage("You don't have enough inventory space.")
						return
					}
					p.Inventory().Adds(id, 1)
					p.Inventory().RefreshItems()
					setKeyRingContents192(p,
						append(keys[:index], keys[index+1:]...))
					p.SendMessage(fmt.Sprintf(
						"You remove the %s from your key ring.",
						strings.ToLower(itemName189(p, id))))
				}
			case 1:
				if index > 0 {
					keyRing192.Lock()
					keyRing192.selections[p] = index - 1
					keyRing192.Unlock()
				}
			case 2:
				if index+1 < len(keys) {
					keyRing192.Lock()
					keyRing192.selections[p] = index + 1
					keyRing192.Unlock()
				}
			}
			refreshKeyRing192(p)
		})
		api.OnCustomEvent("steel-key-ring:contains", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			id := attrNumber(req["itemId"])
			if p == nil || steelKeyOf192(id) == nil {
				return
			}
			for _, held := range keyRingContents192(p) {
				if held == id {
					if p.Inventory().GetAmount(steelKeyRingID192) > 0 {
						req["available"] = true
						req["owned"] = true
					} else if keyRingBanked192(p) {
						req["owned"] = true
					}
				}
			}
		})
		api.OnCustomEvent("steel-key-ring:received", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if p, _ := req["player"].(*game.Player); p != nil {
					p.SetAttribute("steel-key-ring:received", true)
				}
			}
		})
		api.OnCustomEvent("item:discarded", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil || attrNumber(req["itemId"]) != steelKeyRingID192 {
				return
			}
			if !keyRingBanked192(p) {
				setKeyRingContents192(p, nil)
			}
		})
		api.OnCustomEvent("destroy-item:prompt", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p != nil && attrNumber(req["itemId"]) == steelKeyRingID192 &&
				len(keyRingContents192(p)) > 0 {
				req["warning"] = "The keys on your key ring will be lost."
			}
		})
		api.OnShouldKeepItemOnDeath(func(event *plugins.ShouldKeepItemOnDeathEvent) {
			if event != nil && event.Item.ID() == steelKeyRingID192 {
				event.Keep = plugins.BoolPtr(true)
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if p.Inventory().GetAmount(steelKeyRingID192) <= 0 &&
				!keyRingBanked192(p) {
				setKeyRingContents192(p, nil)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				keyRing192.Lock()
				delete(keyRing192.selections, event.Player)
				keyRing192.Unlock()
			}
		})
	},
}

// --- MasterScrollBook ---------------------------------------------------------

var scrollKeys192 = []string{
	"nardah", "digsite", "feldip", "lunarisle", "mortton", "pestcontrol",
	"piscatoris", "taibwo", "elf", "mosles", "lumberyard", "zulandra",
	"cerberus", "revenants", "watson", "guthixian_temple", "spidercave",
	"colossal_wyrm", "chasmoffire", "ardeaglais",
}

type scrollEntry192 struct {
	key       string
	index     int
	itemID    int
	component int
}

func scrollTable192() []scrollEntry192 {
	entries := []scrollEntry192{}
	for i, key := range scrollKeys192 {
		entry := scrollEntry192{key: key, index: i + 1}
		if cacheDefs != nil {
			entry.itemID, _ = cacheID192(cacheDefs.GetObjId, "teleportscroll_"+key)
			entry.component, _ = cacheID192(cacheDefs.GetComponentId,
				"bookofscrolls:teleportscroll_"+key)
		}
		entries = append(entries, entry)
	}
	return entries
}

func scrollCounts192(p *game.Player) map[string]any {
	if counts, ok := p.GetAttribute("master-scroll-book:scrolls").(map[string]any); ok {
		return counts
	}
	return map[string]any{}
}

func scrollCount192(p *game.Player, key string) int {
	count := attrNumber(scrollCounts192(p)[key])
	if count < 0 {
		return 0
	}
	if count > 1000 {
		return 1000
	}
	return count
}

func sendScrollVarbit192(p *game.Player, name string, value int) {
	if id, ok := cacheID192(cacheDefs.GetVarbitId, name); ok {
		if sender, ok := p.Session.(varbitSender); ok {
			sender.SendVarbit(id, value)
		}
	}
}

func setScrollCount192(p *game.Player, key string, count int) {
	counts := map[string]any{}
	for k, v := range scrollCounts192(p) {
		counts[k] = v
	}
	if count > 0 {
		counts[key] = count
	} else {
		delete(counts, key)
	}
	if len(counts) == 0 {
		p.SetAttribute("master-scroll-book:scrolls", nil)
	} else {
		p.SetAttribute("master-scroll-book:scrolls", counts)
	}
	if key == "watson" {
		sendScrollVarbit192(p, "bookofscrolls_watson_highbits", count/256)
		sendScrollVarbit192(p, "bookofscrolls_watson_lowbits", count%256)
	} else {
		sendScrollVarbit192(p, "bookofscrolls_"+key, count)
	}
}

func scrollDefault192(p *game.Player) int {
	index := attrInt188(p, "master-scroll-book:default")
	if index < 1 || index > len(scrollKeys192) {
		return 0
	}
	return index
}

func setScrollDefault192(p *game.Player, index int) {
	p.SetAttribute("master-scroll-book:default", index)
	sendScrollVarbit192(p, "bookofscrolls_selected_teleport_highbits", index/15)
	sendScrollVarbit192(p, "bookofscrolls_selected_teleport_lowbits", index%15)
}

func isScrollBook192(p *game.Player, id int) bool {
	name := itemName189(p, id)
	return name == "Master scroll book" || name == "Master scroll book (empty)"
}

func hasScrollBook192(p *game.Player) bool {
	for _, item := range p.Inventory().GetValidItems() {
		if isScrollBook192(p, item.ID()) {
			return true
		}
	}
	return false
}

func openScrollBook192(p *game.Player) bool {
	sender, ok := p.Session.(ifaceSender192)
	if !ok || cacheDefs == nil {
		return false
	}
	sendScrollVarbit192(p, "busy", 1)
	sender.SendClientScript(2524, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	if id, ok := cacheID192(cacheDefs.GetInterfaceId, "bookofscrolls"); ok {
		sender.SendInterface(id)
		return true
	}
	return false
}

func readStoredScroll192(p *game.Player, entry scrollEntry192, subOp int) {
	if scrollCount192(p, entry.key) <= 0 {
		return
	}
	bookID := 0
	for _, item := range p.Inventory().GetValidItems() {
		if isScrollBook192(p, item.ID()) {
			bookID = item.ID()
		}
	}
	key := entry.key
	instance.emit("MasterScrollBook", "teleport-scroll:read", map[string]any{
		"player": p, "itemId": entry.itemID, "subOpId": subOp,
		"source": map[string]any{
			"item": bookID,
			"spend": func() bool {
				count := scrollCount192(p, key)
				if count <= 0 {
					return false
				}
				setScrollCount192(p, key, count-1)
				return true
			},
		},
		"handled": false,
	})
}

var MasterScrollBookPlugin = plugins.Plugin{
	Name:        "MasterScrollBook",
	Description: "Adds the Master scroll book: stores 20 kinds of teleport scroll (up to 1000 each), reads them from interface 597 or as the default Teleport.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MasterScrollBook", api)
		api.PersistAttribute("master-scroll-book:scrolls", nil)
		api.PersistAttribute("master-scroll-book:default", 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			for _, entry := range scrollTable192() {
				if count := scrollCount192(p, entry.key); count > 0 {
					setScrollCount192(p, entry.key, count)
				}
			}
			if index := scrollDefault192(p); index > 0 {
				setScrollDefault192(p, index)
			}
		})
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			scrollSlot, bookSlot := event.UsedItemSlot, event.UsedWithItemSlot
			scrollID := event.UsedItemID
			if isScrollBook192(p, event.UsedItemID) {
				scrollSlot, bookSlot = event.UsedWithItemSlot, event.UsedItemSlot
				scrollID = event.UsedWithItemID
			}
			if !isScrollBook192(p, p.Inventory().ItemAt(bookSlot).ID()) {
				return
			}
			var entry *scrollEntry192
			for _, candidate := range scrollTable192() {
				if candidate.itemID == scrollID && scrollID > 0 {
					c := candidate
					entry = &c
				}
			}
			if entry == nil {
				return
			}
			event.Handled = true
			stored := scrollCount192(p, entry.key)
			held := p.Inventory().ItemAt(scrollSlot)
			moved := held.Amount()
			if moved > 1000-stored {
				moved = 1000 - stored
			}
			if moved <= 0 {
				return
			}
			p.Inventory().DeleteAtSlot(scrollSlot, moved, false)
			if itemName189(p, p.Inventory().ItemAt(bookSlot).ID()) ==
				"Master scroll book (empty)" && cacheDefs != nil {
				if charged, ok := cacheID192(cacheDefs.GetObjId, "bookofscrolls_charged"); ok {
					p.Inventory().SetItem(bookSlot, game.NewItem(charged, 1))
				}
			}
			p.Inventory().RefreshItems()
			setScrollCount192(p, entry.key, stored+moved)
			p.SendMessage(fmt.Sprintf(
				"Your Master Scroll Book is now storing %d %s scrolls",
				stored+moved, itemName189(p, entry.itemID)))
		}, nil)
		teleport := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			index := scrollDefault192(p)
			if index == 0 {
				openScrollBook192(p)
				return true
			}
			entry := scrollTable192()[index-1]
			if scrollCount192(p, entry.key) <= 0 {
				openScrollBook192(p)
				return true
			}
			readStoredScroll192(p, entry, 0)
			return true
		}
		open := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			openScrollBook192(event.Player)
			return true
		}
		removeDefault := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			api.SendMultiChatboxPrompt(p, "Remove your default teleport?",
				"Yes", func(who *game.Player) {
					if who != nil {
						setScrollDefault192(who, 0)
						who.SendMessage("You remove your default Master Scroll book teleport.")
					}
				},
				"No", func(*game.Player) {})
			return true
		}
		api.OnItemActionNamed("Master scroll book",
			map[string]plugins.ItemActionHandler{
				"Teleport": teleport, "Open": open,
				"Remove default": removeDefault}, nil)
		api.OnItemActionNamed("Master scroll book (empty)",
			map[string]plugins.ItemActionHandler{"Open": open}, nil)
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			p := event.Player
			interfaceID, ok := cacheID192(cacheDefs.GetInterfaceId, "bookofscrolls")
			if !ok || p.GetInterfaceId() != interfaceID || !hasScrollBook192(p) {
				return
			}
			var entry *scrollEntry192
			for _, candidate := range scrollTable192() {
				if candidate.component == event.ButtonID && candidate.component > 0 {
					c := candidate
					entry = &c
				}
			}
			if entry == nil {
				return
			}
			op := event.OpID
			if !event.HasOpID {
				op = event.Action
			}
			switch op {
			case 1:
				if sender, ok := p.Session.(ifaceSender192); ok {
					sender.SendInterfaceRemoval()
				}
				readStoredScroll192(p, *entry, event.SubOpID)
			case 2:
				name := itemName189(p, entry.itemID)
				index := entry.index
				api.SendMultiChatboxPrompt(p,
					fmt.Sprintf("Set %s as your default teleport?", name),
					"Yes", func(who *game.Player) {
						if who == nil {
							return
						}
						setScrollDefault192(who, index)
						who.SendMessage(fmt.Sprintf(
							"Your default Master Scroll Book teleport has been set to %s.", name))
						if hasScrollBook192(who) {
							openScrollBook192(who)
						}
					},
					"No", func(*game.Player) {})
			case 3:
				count := scrollCount192(p, entry.key)
				if count <= 0 {
					return
				}
				if p.Inventory().GetAddableAmount(
					game.NewItem(entry.itemID, count)) < count {
					p.SendMessage("You don't have enough inventory space.")
					return
				}
				setScrollCount192(p, entry.key, 0)
				p.Inventory().Adds(entry.itemID, count)
				p.Inventory().RefreshItems()
			case 4:
				instance.emit("MasterScrollBook", "teleport-scroll:configure",
					map[string]any{"player": p, "itemId": entry.itemID,
						"handled": false})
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
			if id, ok := cacheID192(cacheDefs.GetInterfaceId, "bookofscrolls"); ok &&
				attrNumber(req["interfaceId"]) == id {
				sendScrollVarbit192(p, "busy", 0)
			}
		})
		api.OnCustomEvent("storage:death-containers", func(payload any) {
			req, ok := payload.(*game.DeathContainersRequest)
			if !ok || req == nil {
				return
			}
			req.Containers = append(req.Containers, game.DeathContainer{
				Holds: func(item game.Item) bool {
					// Name check needs a player; ids resolve
					// through the cache instead.
					if cacheDefs == nil {
						return false
					}
					charged, _ := cacheID192(cacheDefs.GetObjId, "bookofscrolls_charged")
					empty, _ := cacheID192(cacheDefs.GetObjId, "bookofscrolls_empty")
					return item.ID() == charged || item.ID() == empty
				},
				Empty: func(p *game.Player, item game.Item) []game.Item {
					contents := []game.Item{}
					for _, entry := range scrollTable192() {
						if count := scrollCount192(p, entry.key); count > 0 {
							contents = append(contents,
								game.NewItem(entry.itemID, count))
							setScrollCount192(p, entry.key, 0)
						}
					}
					return contents
				},
			})
		})
	},
}

// --- TransformationRings ------------------------------------------------------

type transformRing192 struct {
	npcs             []string
	choices          [][2]string
	worn             bool
	crate            bool
	unequipOnUnmorph bool
	message          string
}

var transformRings192 = map[string]transformRing192{
	"Ring of coins":  {npcs: []string{"coins_transmog"}, worn: true},
	"Ring of nature": {npcs: []string{"bush_transmog"}, worn: true},
	"Ring of stone": {npcs: []string{"tzhaar_morph_rock"}, worn: true,
		unequipOnUnmorph: true},
	"Easter ring": {npcs: []string{"easter_egg_rolling_green",
		"easter_egg_rolling_blue", "easter_egg_rolling_orange",
		"easter_egg_rolling_pink", "easter_egg_rolling_yellow"}},
	"Crate ring": {npcs: []string{"easter22_reward_crate_npc"}, crate: true,
		message: "You hide inside the crate. Sneaky!"},
	"Snowman ring": {choices: [][2]string{
		{"Traditional", "xm21_snowman_ring_traditional"},
		{"Tempy", "xm21_snowman_ring_tempy"},
		{"Thermy", "xm21_snowman_ring_thermy"}}},
	"Ring of 3rd Age": {choices: [][2]string{
		{"Wand", "3rd_age_wand_transmog"}, {"Bow", "3rd_age_bow_transmog"},
		{"Longsword", "3rd_age_sword_transmog"}, {"Cloak", "3rd_age_cape_transmog"},
		{"Range top", "3rd_age_range_top_transmog"},
		{"Range legs", "3rd_age_range_legs_transmog"},
		{"Range coif", "3rd_age_coif_transmog"},
		{"Vambraces", "3rd_age_vambraces_transmog"},
		{"Robe top", "3rd_age_mage_top_transmog"},
		{"Robe", "3rd_age_mage_legs_transmog"},
		{"Mage hat", "3rd_age_mage_hat_transmog"},
		{"Amulet", "3rd_age_amulet_transmog"},
		{"Platebody", "3rd_age_melee_top_transmog"},
		{"Plateskirt", "3rd_age_melee_skirt_transmog"},
		{"Platelegs", "3rd_age_melee_legs_transmog"},
		{"Full helmet", "3rd_age_melee_helm_transmog"},
		{"Kiteshield", "3rd_age_kiteshield_transmog"},
		{"Druidic robe top", "3rd_age_druid_top_transmog"},
		{"Druidic robe bottoms", "3rd_age_druid_bottoms_transmog"},
		{"Druidic staff", "3rd_age_druid_staff_transmog"},
		{"Druidic cloak", "3rd_age_druid_cloak_transmog"},
		{"Axe", "3rd_age_axe_transmog"}, {"Pickaxe", "3rd_age_pickaxe_transmog"},
		{"Ring", "3rd_age_ring_transmog"}}},
}

type transformState192 struct {
	ring   transformRing192
	npcID  int
	origin game.Location
	slot   int
	worn   bool
	itemID int
}

var transform192 = struct {
	sync.Mutex
	active   map[*game.Player]*transformState192
	observed map[*game.Player]int
}{active: map[*game.Player]*transformState192{},
	observed: map[*game.Player]int{}}

func unmorph192(p *game.Player) {
	transform192.Lock()
	state := transform192.active[p]
	delete(transform192.active, p)
	transform192.Unlock()
	if state == nil {
		return
	}
	if p.NpcTransformationID() != state.npcID {
		return
	}
	p.SetNpcTransformationID(-1)
	if state.ring.unequipOnUnmorph && state.worn &&
		wornID(p, game.RingSlot) == state.itemID {
		listeners.Unequip(p, game.RingSlot)
	}
}

func morph192(p *game.Player, ring transformRing192, npcName string,
	slot int, worn bool, itemID int) {
	if cacheDefs == nil {
		return
	}
	npcID, ok := cacheID192(cacheDefs.GetNpcId, npcName)
	if !ok || npcID < 0 {
		return
	}
	unmorph192(p)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	transform192.Lock()
	transform192.active[p] = &transformState192{
		ring: ring, npcID: npcID, origin: p.Location(),
		slot: slot, worn: worn, itemID: itemID}
	transform192.Unlock()
	p.SetNpcTransformationID(npcID)
	ui := 136
	if ring.crate {
		ui = 747
	}
	if sender, ok := p.Session.(interface{ SendChatboxInterface(int, bool) }); ok {
		sender.SendChatboxInterface(ui, false)
	}
	if ring.message != "" {
		p.SendMessage(ring.message)
	}
}

func beginTransform192(p *game.Player, ring transformRing192,
	slot int, worn bool, itemID int) {
	if p.Busy() || mobileHitpoints191(&p.Mobile) <= 0 {
		return
	}
	transform192.Lock()
	current := transform192.active[p]
	transform192.Unlock()
	if p.NpcTransformationID() >= 0 &&
		(current == nil || p.NpcTransformationID() != current.npcID) {
		return
	}
	if len(ring.choices) > 0 {
		api := instance.api("TransformationRings")
		if api == nil {
			return
		}
		pairs := []any{}
		for _, choice := range ring.choices {
			npcName := choice[1]
			pairs = append(pairs, choice[0], func(who *game.Player) {
				if who != nil {
					morph192(who, ring, npcName, slot, worn, itemID)
				}
			})
		}
		api.SendMultiChatboxPrompt(p, "Choose a form", pairs...)
		return
	}
	index := (p.Location().X >> 6) % len(ring.npcs)
	if index < 0 {
		index = 0
	}
	morph192(p, ring, ring.npcs[index], slot, worn, itemID)
}

var TransformationRingsPlugin = plugins.Plugin{
	Name:        "TransformationRings",
	Description: "Lets the Easter, Crate, Snowman and Ring of 3rd Age style rings morph the wearer into NPC forms, with an Unmorph option and choice menus.",
	Register: func(api *plugins.Api) {
		instance.remember("TransformationRings", api)
		for _, name := range []string{"Easter ring", "Crate ring",
			"Snowman ring", "Ring of 3rd Age"} {
			name := name
			api.OnItemActionNamed(name,
				map[string]plugins.ItemActionHandler{
					"Wear": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						beginTransform192(event.Player,
							transformRings192[name], event.Slot, false,
							event.ItemID)
						return true
					}}, nil)
		}
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if event.ButtonID == 136<<16 {
				unmorph192(p)
				return
			}
			if event.GroupID == 747 && event.HasGroupID {
				transform192.Lock()
				state := transform192.active[p]
				transform192.Unlock()
				if state == nil || !state.ring.crate {
					return
				}
				if event.ChildID == 0 {
					unmorph192(p)
					return
				}
				emotes := map[int]string{
					1: "easter22_crate_question",
					2: "easter22_crate_exclaim",
					3: "easter22_crate_shake"}
				if name, ok := emotes[event.ChildID]; ok && cacheDefs != nil {
					if seq, ok := cacheID192(cacheDefs.GetSeqId, name); ok {
						p.PerformAnimation(seq, 0)
					}
				}
			}
		})
		api.OnCustomEvent("equipment:changed", func(payload any) {
			p := playerOf(payload)
			if p == nil {
				return
			}
			transform192.Lock()
			previous, observed := transform192.observed[p]
			worn := wornID(p, game.RingSlot)
			transform192.observed[p] = worn
			state := transform192.active[p]
			transform192.Unlock()
			if !observed {
				return
			}
			if state != nil && state.worn && worn != state.itemID {
				unmorph192(p)
			}
			if worn != previous && worn > 0 {
				if ring, ok := transformRings192[itemName189(p, worn)]; ok &&
					ring.worn {
					beginTransform192(p, ring, game.RingSlot, true, worn)
				}
			}
		})
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := playerOf(payload); p != nil {
				transform192.Lock()
				transform192.observed[p] = wornID(p, game.RingSlot)
				transform192.Unlock()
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
			transform192.Lock()
			state := transform192.active[p]
			transform192.Unlock()
			ui := 136
			if state != nil && state.ring.crate {
				ui = 747
			}
			if state != nil && attrNumber(req["interfaceId"]) == ui {
				unmorph192(p)
			}
		})
		api.OnCustomEvent("player:can-emote", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			transform192.Lock()
			_, active := transform192.active[p]
			transform192.Unlock()
			if active {
				req["allow"] = false
			}
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			transform192.Lock()
			state := transform192.active[p]
			transform192.Unlock()
			if state != nil && (!p.Location().Equals(state.origin) ||
				p.NpcTransformationID() != state.npcID) {
				unmorph192(p)
			}
		})
		api.OnPlayerBeforeDeath(func(event *plugins.PlayerBeforeDeathEvent) {
			if event != nil && event.Player != nil {
				unmorph192(event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				unmorph192(event.Player)
				transform192.Lock()
				delete(transform192.observed, event.Player)
				transform192.Unlock()
			}
		})
	},
}

// --- RingOfShadows --------------------------------------------------------------

const (
	ringOfShadowsMeta192 = "ring-of-shadows:charges"
	ringOfShadowsID192   = 28327
	ringOfShadowsUn192   = 28329
)

var shadowDestinations192 = []struct {
	label, worn string
	tile        game.Location
	tablet      int
}{
	{"The Ancient Vault", "Ancient Vault", game.Location{X: 3296, Y: 6436}, 0},
	{"Ghorrock Dungeon", "Ghorrock Dungeon", game.Location{X: 2912, Y: 10336}, 28333},
	{"The Scar", "The Scar", game.Location{X: 2019, Y: 6434}, 28332},
	{"Lassar Undercity", "Lassar Undercity", game.Location{X: 2588, Y: 6435}, 28331},
	{"The Stranglewood", "The Stranglewood", game.Location{X: 1175, Y: 3424}, 28330},
}

var shadowRunes192 = []int{566, 565, 560, 563} // soul, blood, death, law

func shadowCharges192(item game.Item) int {
	charges, _ := metaInt188(item, ringOfShadowsMeta192)
	if charges < 0 {
		return 0
	}
	if charges > 1000 {
		return 1000
	}
	return charges
}

func setShadowCharges192(p *game.Player, slot int, worn bool, count int) {
	item := p.Inventory().ItemAt(slot)
	if worn {
		item = p.Equipment().ItemAt(slot)
	}
	if count > 0 {
		item.SetID(ringOfShadowsID192)
		setMetaInt188(&item, ringOfShadowsMeta192, count)
	} else {
		item.SetID(ringOfShadowsUn192)
		item.SetMetaValue(ringOfShadowsMeta192, nil)
	}
	if worn {
		p.Equipment().SetItem(slot, item)
	} else {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
}

func shadowUnlocked192(p *game.Player, index int) bool {
	if shadowDestinations192[index].tablet == 0 {
		return true
	}
	return attrInt188(p, "ring-of-shadows:unlocked")&(1<<index) != 0
}

func shadowTeleport192(p *game.Player, slot int, worn bool, index int) {
	item := p.Inventory().ItemAt(slot)
	if worn {
		item = p.Equipment().ItemAt(slot)
	}
	if item.ID() != ringOfShadowsID192 && item.ID() != ringOfShadowsUn192 {
		return
	}
	if shadowCharges192(item) <= 0 {
		p.SendMessage("Your ring of shadows has no charges left.")
		return
	}
	destination := shadowDestinations192[index]
	if !shadowUnlocked192(p, index) {
		itemBox192(p, ringOfShadowsID192, "You have not unlocked that teleport yet.")
		p.SendMessage("You have not unlocked that teleport yet.")
		return
	}
	if destination.label == "Lassar Undercity" && worn &&
		p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You will need one free space in your inventory as entering Lassar will unequip your ring.")
		return
	}
	if !game.CheckTeleportReqs(p, destination.tile, 20, "") {
		return
	}
	game.ConfirmTeleport(p, destination.tile, func(*game.Item) {
		current := p.Inventory().ItemAt(slot)
		if worn {
			current = p.Equipment().ItemAt(slot)
		}
		left := shadowCharges192(current) - 1
		if left < 0 {
			return
		}
		setShadowCharges192(p, slot, worn, left)
		if left == 0 {
			p.SendMessage("Your ring of shadows has run out of charges.")
		}
		game.Teleport(p, destination.tile, game.TeleportTypeNormal, nil, nil)
	}, 20, game.TeleportConfirmOptions{Item: item.ID()})
}

var RingOfShadowsPlugin = plugins.Plugin{
	Name:        "RingOfShadows",
	Description: "Charges the ring of shadows with runes and teleports to the Desert Treasure II vaults, unlocking each with its boss tablet, one charge per teleport.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfShadows", api)
		api.PersistAttribute("ring-of-shadows:unlocked", 0)
		for _, ring := range []string{"Ring of shadows", "Ring of shadows (uncharged)"} {
			for _, runeName := range []string{"Soul rune", "Blood rune", "Death rune", "Law rune"} {
				api.OnItemOnItemNamed(runeName, ring,
					func(event *plugins.PluginItemOnItemEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						p := event.Player
						slot := event.UsedWithItemSlot
						if event.UsedItemID == ringOfShadowsID192 ||
							event.UsedItemID == ringOfShadowsUn192 {
							slot = event.UsedItemSlot
						}
						item := p.Inventory().ItemAt(slot)
						if shadowCharges192(item) >= 1000 {
							p.SendMessage("Your ring of shadows cannot hold any more charges.")
							return true
						}
						enteredAmount188(p,
							"How many charges do you wish to add? (0 - 1,000)",
							func(amount int) {
								current := p.Inventory().ItemAt(slot)
								if current.ID() != ringOfShadowsID192 &&
									current.ID() != ringOfShadowsUn192 {
									return
								}
								have := shadowCharges192(current)
								chargeable := 1000 - have
								for _, runeID := range shadowRunes192 {
									if held := p.Inventory().GetAmount(runeID); held < chargeable {
										chargeable = held
									}
								}
								added := amount
								if added > chargeable {
									added = chargeable
								}
								if added <= 0 {
									p.SendMessage("You need soul, death, blood and law runes to charge the ring of shadows.")
									return
								}
								for _, runeID := range shadowRunes192 {
									p.Inventory().DeleteNumber(runeID, added)
								}
								setShadowCharges192(p, slot, false, have+added)
								message := fmt.Sprintf(
									"You add %s charge%s to the ring of shadows.",
									comma189(added), map[bool]string{true: "", false: "s"}[added == 1])
								p.SendMessage(message)
								itemBox192(p, ringOfShadowsID192, message)
							})
						return true
					}, nil)
			}
			for _, tablet := range []string{"Frozen tablet", "Scarred tablet",
				"Sirenic tablet", "Strangled tablet"} {
				api.OnItemOnItemNamed(tablet, ring,
					func(event *plugins.PluginItemOnItemEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						p := event.Player
						tabletID, tabletSlot := event.UsedItemID, event.UsedItemSlot
						index := -1
						for i, destination := range shadowDestinations192 {
							if destination.tablet == tabletID {
								index = i
							}
							if destination.tablet == event.UsedWithItemID {
								index = i
								tabletID, tabletSlot = event.UsedWithItemID, event.UsedWithItemSlot
							}
						}
						if index < 0 {
							return false
						}
						if shadowUnlocked192(p, index) {
							p.SendMessage("Your ring of shadows has already been attuned to that tablet.")
							return true
						}
						p.Inventory().DeleteAtSlot(tabletSlot, 1, true)
						p.SetAttribute("ring-of-shadows:unlocked",
							attrInt188(p, "ring-of-shadows:unlocked")|(1<<index))
						p.SendMessage(fmt.Sprintf(
							"You attune your ring of shadows to the tablet. You can now teleport to %s.",
							shadowDestinations192[index].label))
						return true
					}, nil)
			}
		}
		charge := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			statement192(event.Player,
				"To charge the ring of shadows, you will need soul runes, death runes, blood runes and law runes. Runes inside a pouch will not work.")
			return true
		}
		api.OnItemActionNamed("Ring of shadows (uncharged)",
			map[string]plugins.ItemActionHandler{"Charge": charge}, nil)
		actions := map[string]plugins.ItemActionHandler{
			"Charge": charge,
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				count := shadowCharges192(p.Inventory().ItemAt(event.Slot))
				if count > 0 {
					p.SendMessage(fmt.Sprintf(
						"Your ring of shadows has %s charges remaining.",
						comma189(count)))
				} else {
					p.SendMessage("Your ring of shadows has no charges.")
				}
				return true
			},
			"Teleport": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				if event.SubOpID > 0 && event.SubOpID <= len(shadowDestinations192) {
					shadowTeleport192(p, event.Slot, false, event.SubOpID-1)
					return true
				}
				if shadowCharges192(p.Inventory().ItemAt(event.Slot)) <= 0 {
					p.SendMessage("Your ring of shadows has no charges left.")
					return true
				}
				pairs := []any{}
				slot := event.Slot
				for i, destination := range shadowDestinations192 {
					index := i
					pairs = append(pairs, destination.label,
						func(who *game.Player) {
							if who != nil {
								shadowTeleport192(who, slot, false, index)
							}
						})
				}
				api.SendMultiChatboxPrompt(p,
					"Where would you like to teleport to?", pairs...)
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				count := shadowCharges192(p.Inventory().ItemAt(event.Slot))
				if count <= 0 {
					return true
				}
				can := p.Inventory().GetFreeSlots() >= 1
				if !can {
					can = true
					for _, runeID := range shadowRunes192 {
						if !p.Inventory().Contains(runeID) {
							can = false
						}
					}
				}
				if !can {
					p.SendMessage("You don't have enough inventory space to uncharge the ring.")
					return true
				}
				setShadowCharges192(p, event.Slot, false, 0)
				for _, runeID := range shadowRunes192 {
					p.Inventory().Adds(runeID, count)
				}
				p.Inventory().RefreshItems()
				p.SendMessage(fmt.Sprintf(
					"You uncharge your ring of shadows and get back %s charge%s worth of runes.",
					comma189(count), map[bool]string{true: "", false: "s"}[count == 1]))
				return true
			},
		}
		for i, destination := range shadowDestinations192 {
			index := i
			actions[destination.worn] = func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				shadowTeleport192(event.Player, game.RingSlot, true, index)
				return true
			}
		}
		api.OnItemActionNamed("Ring of shadows", actions, nil)
		api.OnCustomEvent("adminpanel:teleport-destinations", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			list, _ := req["list"].([]any)
			for _, destination := range shadowDestinations192 {
				list = append(list, map[string]any{
					"path": []string{"Jewellery", "Ring of shadows"},
					"key":  destination.label, "name": destination.label,
					"tile": [3]int{destination.tile.X, destination.tile.Y, destination.tile.Z},
				})
			}
			req["list"] = list
		})
	},
}

// --- AncientRingCrafting ------------------------------------------------------

type ancientRing192 struct {
	name, finalName               string
	ring, icon, vestige, upgraded int
	result                        int
}

var ancientRings192 = []ancientRing192{
	{"Berserker", "Ultor", 6737, 28295, 28285, 28287, 28307},
	{"Archer", "Venator", 6733, 28298, 28283, 28289, 28310},
	{"Warrior", "Bellator", 6735, 28301, 28279, 28293, 28316},
	{"Seers", "Magus", 6731, 28304, 28281, 28291, 28313},
}

func confirmCraft192(p *game.Player, question string, onYes func()) {
	api := instance.api("AncientRingCrafting")
	if api == nil {
		return
	}
	api.SendMultiChatboxPrompt(p, question,
		"Yes.", func(who *game.Player) {
			if who != nil {
				onYes()
			}
		},
		"No.", func(*game.Player) {})
}

func addXP192(p *game.Player, skill, amount int) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperience(skill, amount)
	}
}

var AncientRingCraftingPlugin = plugins.Plugin{
	Name:        "AncientRingCrafting",
	Description: "Desert Treasure II ancient rings: break Fremennik rings with a chisel, combine icons with vestiges and craft the finished rings at a furnace.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AncientRingCrafting", api)
		api.PersistAttribute("ancient-rings:combine-learned", false)
		ringNames := []string{"Berserker ring", "Archers ring",
			"Warrior ring", "Seers ring"}
		for i, recipe := range ancientRings192 {
			recipe := recipe
			api.OnItemOnItemNamed("Chisel", ringNames[i],
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					if !questComplete192("AncientRingCrafting", p,
						"desert_treasure_ii") {
						return false
					}
					if p.Skills() == nil ||
						p.Skills().CurrentLevel(game.SkillCrafting) < 80 {
						p.SendMessage(fmt.Sprintf(
							"You need level 80 Crafting to break down the %s ring.",
							recipe.name))
						return true
					}
					confirmCraft192(p, fmt.Sprintf(
						"Break down the %s ring?", recipe.name), func() {
						if !p.Inventory().Contains(recipe.ring) {
							return
						}
						p.Inventory().DeleteNumber(recipe.ring, 1)
						p.Inventory().Adds(recipe.icon, 1)
						p.Inventory().RefreshItems()
						p.PerformAnimation(8833, 0)
						addXP192(p, game.SkillCrafting, 400)
						sendSound191(p, 2586)
						p.SendMessage(fmt.Sprintf(
							"You successfully break down the %s ring into a %s icon.",
							recipe.name, recipe.name))
					})
					return true
				}, nil)
			iconNames := []string{"Berserker icon", "Archer icon",
				"Warrior icon", "Seers icon"}
			vestigeNames := []string{"Ultor vestige", "Venator vestige",
				"Bellator vestige", "Magus vestige"}
			api.OnItemOnItemNamed(iconNames[i], vestigeNames[i],
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					if p.GetAttribute("ancient-rings:combine-learned") != true {
						text := "You're not quite sure how to combine those. Perhaps a Fremennik could help."
						p.SendMessage(text)
						statement192(p, text)
						return true
					}
					if p.Inventory().GetAmount(565) < 500 {
						text := "You'll also need 500 blood runes to be able to combine those."
						p.SendMessage(text)
						statement192(p, text)
						return true
					}
					if p.Skills() == nil ||
						p.Skills().CurrentLevel(game.SkillMagic) < 90 ||
						p.Skills().CurrentLevel(game.SkillCrafting) < 80 {
						p.SendMessage("You need level 90 Magic and level 80 Crafting to combine those.")
						return true
					}
					what := fmt.Sprintf("%s icon, %s vestige and 500 blood runes",
						recipe.name, recipe.finalName)
					confirmCraft192(p, fmt.Sprintf("Combine the %s?", what),
						func() {
							if !p.Inventory().Contains(recipe.icon) ||
								!p.Inventory().Contains(recipe.vestige) ||
								p.Inventory().GetAmount(565) < 500 {
								return
							}
							p.Inventory().DeleteNumber(recipe.icon, 1)
							p.Inventory().DeleteNumber(recipe.vestige, 1)
							p.Inventory().DeleteNumber(565, 500)
							p.Inventory().Adds(recipe.upgraded, 1)
							p.Inventory().RefreshItems()
							p.PerformAnimation(10096, 0)
							addXP192(p, game.SkillMagic, 400)
							sendSound191(p, 140)
							p.SendMessage(fmt.Sprintf(
								"You successfully combine the %s to create a %s icon.",
								what, recipe.finalName))
						})
					return true
				}, nil)
		}
		hints := map[string]string{}
		for _, recipe := range ancientRings192 {
			hints[itemNameKey192(recipe.icon)] =
				"It's an icon from an old ring. With the help of a Fremennik, you might be able to combine it with something else."
			hints[itemNameKey192(recipe.vestige)] =
				"It's an ancient vestige filled with power. You might be able to combine it with something else."
			hints[itemNameKey192(recipe.upgraded)] =
				"It's an ancient icon filled with power. You might be able to use it to craft a powerful ring."
		}
		inspectNames := []string{"Berserker icon", "Archer icon",
			"Warrior icon", "Seers icon", "Ultor vestige", "Venator vestige",
			"Bellator vestige", "Magus vestige", "Ultor icon", "Venator icon",
			"Bellator icon", "Magus icon"}
		for _, name := range inspectNames {
			name := name
			api.OnItemActionNamed(name,
				map[string]plugins.ItemActionHandler{
					"Inspect": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						text := hints[name]
						event.Player.SendMessage(text)
						statement192(event.Player, text)
						return true
					}}, nil)
		}
		craft := func(event *plugins.ObjectInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			var recipe *ancientRing192
			for i := range ancientRings192 {
				if p.Inventory().Contains(ancientRings192[i].upgraded) {
					recipe = &ancientRings192[i]
				}
			}
			if recipe == nil {
				return false
			}
			name := recipe.finalName + " ring"
			if p.Inventory().GetAmount(28276) < 3 {
				text := fmt.Sprintf(
					"You'll need 3 chromium ingots to craft a %s.", name)
				p.SendMessage(text)
				statement192(p, text)
				return true
			}
			if !p.Inventory().Contains(1592) {
				text := fmt.Sprintf(
					"You'll need a ring mould to craft a %s.", name)
				p.SendMessage(text)
				statement192(p, text)
				return true
			}
			if p.Skills() == nil ||
				p.Skills().CurrentLevel(game.SkillMagic) < 90 ||
				p.Skills().CurrentLevel(game.SkillCrafting) < 80 {
				p.SendMessage(fmt.Sprintf(
					"You need level 90 Magic and level 80 Crafting to craft a %s.", name))
				return true
			}
			r := *recipe
			confirmCraft192(p, fmt.Sprintf("Craft a %s?", name), func() {
				if !p.Inventory().Contains(r.upgraded) ||
					p.Inventory().GetAmount(28276) < 3 ||
					!p.Inventory().Contains(1592) {
					return
				}
				p.Inventory().DeleteNumber(r.upgraded, 1)
				p.Inventory().DeleteNumber(28276, 3)
				p.Inventory().Adds(r.result, 1)
				p.Inventory().RefreshItems()
				addXP192(p, game.SkillCrafting, 2500)
				sendSound191(p, 2725)
				p.SendMessage(fmt.Sprintf(
					"You successfully craft a %s.", name))
			})
			return true
		}
		for _, furnace := range []string{"Furnace", "Small furnace",
			"Clay forge", "Volcanic Furnace", "Lava forge",
			"Ancient Furnace", "Forge"} {
			api.OnObjectInteractionNamed(furnace,
				map[string]plugins.ObjectInteractionHandler{
					"Smelt": craft, "Use": craft})
		}
		api.OnNpcDialogueVariant(func(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if event == nil || event.Player == nil {
				return nil
			}
			// Peer the Seer npc id resolves through the cache.
			if cacheDefs != nil {
				if id, ok := cacheID192(cacheDefs.GetNpcId, "peer_the_seer"); ok &&
					event.NpcID != id {
					return nil
				}
			}
			for _, recipe := range ancientRings192 {
				if event.Player.Inventory().Contains(recipe.icon) {
					return plugins.DialogueVariant("standard-dialogue-with-a-ring-icon")
				}
			}
			return nil
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			if req["kind"] == "message" &&
				req["stepId"] == "ancient-rings-learn" {
				p.SetAttribute("ancient-rings:combine-learned", true)
				req["text"] = "Peer the Seer shows you how to combine ring icons with ancient vestiges."
				return
			}
			if req["stepId"] == "U25hrc" {
				req["handled"] = true
				p.SetAttribute("ancient-rings:combine-learned", true)
			}
		})
	},
}

func itemNameKey192(id int) string {
	for _, recipe := range ancientRings192 {
		switch id {
		case recipe.icon:
			return recipe.name + " icon"
		case recipe.vestige:
			return recipe.finalName + " vestige"
		case recipe.upgraded:
			return recipe.finalName + " icon"
		}
	}
	return ""
}

// --- CircletOfWater -----------------------------------------------------------

const (
	circletCharged192   = 26969
	circletUncharged192 = 26967
	circletMeta192      = "circlet-of-water:charges"
	circletMax192       = 500000
)

func circletCharges192(item game.Item) int {
	charges, _ := metaInt188(item, circletMeta192)
	if charges < 0 {
		return 0
	}
	if charges > circletMax192 {
		return circletMax192
	}
	return charges
}

func setCircletCharges192(p *game.Player, slot int, worn bool, count int) {
	item := p.Inventory().ItemAt(slot)
	if worn {
		item = p.Equipment().ItemAt(slot)
	}
	if count > 0 {
		item.SetID(circletCharged192)
		setMetaInt188(&item, circletMeta192, count)
	} else {
		item.SetID(circletUncharged192)
		item.SetMetaValue(circletMeta192, nil)
	}
	if worn {
		p.Equipment().SetItem(slot, item)
	} else {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
	if worn {
		sendScrollVarbit192(p, "circlet_of_water_charges", count)
		if sender, ok := p.Session.(varbitSender); ok {
			sender.SendVarbit(14191, count)
		}
	}
}

func chargeCirclet192(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if item.ID() != circletCharged192 && item.ID() != circletUncharged192 {
		return
	}
	have := circletCharges192(item)
	room := circletMax192 - have
	if room <= 0 {
		p.SendMessage("Your circlet of water cannot hold any more charges.")
		return
	}
	enteredAmount188(p, "How many charges do you wish to add?",
		func(amount int) {
			current := p.Inventory().ItemAt(slot)
			if current.ID() != circletCharged192 &&
				current.ID() != circletUncharged192 {
				return
			}
			have := circletCharges192(current)
			added := amount
			if added > circletMax192-have {
				added = circletMax192 - have
			}
			if byRunes := p.Inventory().GetAmount(555) / 5; added > byRunes {
				added = byRunes
			}
			if added <= 0 {
				p.SendMessage("You need 5 water runes per charge to charge the circlet of water.")
				return
			}
			p.Inventory().DeleteNumber(555, added*5)
			setCircletCharges192(p, slot, false, have+added)
			message := fmt.Sprintf("You add %s charge%s to the circlet of water.",
				comma189(added), map[bool]string{true: "", false: "s"}[added == 1])
			p.SendMessage(message)
			itemBox192(p, circletCharged192, message)
		})
}

var CircletOfWaterPlugin = plugins.Plugin{
	Name:        "CircletOfWater",
	Description: "Charges the circlet of water with water runes; worn, it spends a charge to protect against desert heat (answers desert-heat:protect).",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CircletOfWater", api)
		// Gap fix: desert-heat:protect had an asker and no
		// answerer. Payload is *desert.ProtectRequest; importing
		// desert here would cycle through content registration,
		// so answer by reflection-free structural assertion via
		// the fields' interface below.
		api.OnCustomEvent("desert-heat:protect", func(payload any) {
			type protectRequest interface {
				ProtectPlayer() *game.Player
			}
			var p *game.Player
			setProtected := func() {}
			switch req := payload.(type) {
			case map[string]any:
				p, _ = req["player"].(*game.Player)
				setProtected = func() { req["protected"] = true }
			default:
				// Typed payload: read Player/Protected fields
				// through a tiny reflection shim.
				p, setProtected = protectFields192(payload)
			}
			if p == nil || p.Equipment() == nil {
				return
			}
			item := p.Equipment().ItemAt(game.HeadSlot)
			if item.ID() != circletCharged192 {
				return
			}
			charges := circletCharges192(item)
			if charges <= 0 {
				return
			}
			setCircletCharges192(p, game.HeadSlot, true, charges-1)
			setProtected()
			p.SendTypedMessage(105,
				"Your circlet protects you from the desert heat.", "")
			if charges-1 == 0 {
				p.SendMessage("Your circlet of water has run out of charges.")
			}
		})
		api.OnItemOnItemNamed("Water rune", "Circlet of water",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				slot := event.UsedWithItemSlot
				if event.UsedItemID == circletCharged192 ||
					event.UsedItemID == circletUncharged192 {
					slot = event.UsedItemSlot
				}
				chargeCirclet192(event.Player, slot)
				return true
			}, nil)
		api.OnItemOnItemNamed("Water rune", "Circlet of water (uncharged)",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				slot := event.UsedWithItemSlot
				if event.UsedItemID == circletCharged192 ||
					event.UsedItemID == circletUncharged192 {
					slot = event.UsedItemSlot
				}
				chargeCirclet192(event.Player, slot)
				return true
			}, nil)
		actions := map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				count := circletCharges192(p.Inventory().ItemAt(event.Slot))
				if count > 0 {
					p.SendMessage(fmt.Sprintf(
						"Your circlet of water has %s charges remaining.",
						comma189(count)))
				} else {
					p.SendMessage("Your circlet of water has no charges.")
				}
				return true
			},
			"Charge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				chargeCirclet192(event.Player, event.Slot)
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				count := circletCharges192(p.Inventory().ItemAt(event.Slot))
				if count <= 0 {
					return true
				}
				runes := count * 5
				if p.Inventory().GetAddableAmount(game.NewItem(555, runes)) < runes {
					p.SendMessage("You don't have enough inventory space to uncharge the circlet.")
					return true
				}
				slot := event.Slot
				api.SendMultiChatboxPrompt(p,
					"Uncharge your circlet of water?",
					"Yes.", func(who *game.Player) {
						if who == nil {
							return
						}
						current := circletCharges192(who.Inventory().ItemAt(slot))
						if current <= 0 {
							return
						}
						setCircletCharges192(who, slot, false, 0)
						who.Inventory().Adds(555, current*5)
						who.Inventory().RefreshItems()
						who.SendMessage(fmt.Sprintf(
							"You uncharge your circlet of water and get back %s water runes.",
							comma189(current*5)))
					},
					"No.", func(*game.Player) {})
				return true
			},
		}
		api.OnItemActionNamed("Circlet of water", actions, nil)
		api.OnItemActionNamed("Circlet of water (uncharged)",
			map[string]plugins.ItemActionHandler{
				"Check": actions["Check"], "Charge": actions["Charge"]}, nil)
		refreshWorn := func(p *game.Player) {
			if p == nil || p.Equipment() == nil {
				return
			}
			item := p.Equipment().ItemAt(game.HeadSlot)
			count := 0
			if item.ID() == circletCharged192 {
				count = circletCharges192(item)
			}
			if sender, ok := p.Session.(varbitSender); ok {
				sender.SendVarbit(14191, count)
			}
		}
		api.OnCustomEvent("equipment:changed", func(payload any) {
			refreshWorn(playerOf(payload))
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				refreshWorn(event.Player)
			}
		})
	},
}

// --- ElementalTomes -----------------------------------------------------------

type elementalTome192 struct {
	element           string
	charged, empty    int
	page, specialPage int
	rune              int
	curses            bool
}

var elementalTomes192 = []elementalTome192{
	{"fire", 20714, 20716, 20718, 28931, 554, false},
	{"water", 25574, 25576, 25578, 0, 555, true},
	{"earth", 30064, 30066, 30068, 0, 557, false},
}

const elementalTomeMeta192 = "elemental-tomes"

type tomeState192 struct {
	Charges int `json:"charges"`
	PageID  int `json:"pageId"`
}

func tomeStateOf192(item game.Item) tomeState192 {
	raw, ok := item.GetMetaValue(elementalTomeMeta192)
	if !ok {
		return tomeState192{}
	}
	var state tomeState192
	_ = json.Unmarshal(raw, &state)
	if state.Charges < 0 {
		state.Charges = 0
	}
	if state.Charges > 20000 {
		state.Charges = 20000
	}
	return state
}

func setTomeState192(p *game.Player, slot int, worn bool, tome elementalTome192, state tomeState192) {
	item := p.Inventory().ItemAt(slot)
	if worn {
		item = p.Equipment().ItemAt(slot)
	}
	if state.Charges > 0 {
		item.SetID(tome.charged)
		raw, _ := json.Marshal(state)
		item.SetMetaValue(elementalTomeMeta192, raw)
	} else {
		item.SetID(tome.empty)
		item.SetMetaValue(elementalTomeMeta192, nil)
	}
	if worn {
		p.Equipment().SetItem(slot, item)
	} else {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
}

func tomeFor192(id int) (elementalTome192, bool) {
	for _, tome := range elementalTomes192 {
		if id == tome.charged || id == tome.empty {
			return tome, true
		}
	}
	return elementalTome192{}, false
}

func tomeName192(tome elementalTome192) string {
	return "Tome of " + tome.element
}

func spellElement192(spell game.CombatSpell) string {
	if spell == nil {
		return ""
	}
	id := spell.SpellID()
	for _, named := range game.CombatSpells() {
		if named.Spell != nil && named.Spell.SpellID() == id {
			name := strings.ToLower(named.Name)
			for _, element := range []string{"fire", "water", "earth"} {
				if strings.HasPrefix(name, element+" ") {
					return element
				}
			}
			switch name {
			case "confuse", "weaken", "curse", "vulnerability",
				"enfeeble", "stun", "bind", "snare", "entangle":
				return "curse"
			}
			return ""
		}
	}
	return ""
}

func wornTome192(p *game.Player) (elementalTome192, tomeState192, bool) {
	if p == nil || p.Equipment() == nil {
		return elementalTome192{}, tomeState192{}, false
	}
	item := p.Equipment().ItemAt(game.ShieldSlot)
	tome, ok := tomeFor192(item.ID())
	if !ok || item.ID() != tome.charged {
		return elementalTome192{}, tomeState192{}, false
	}
	state := tomeStateOf192(item)
	return tome, state, state.Charges > 0
}

func spendTomeCharge192(p *game.Player) {
	tome, state, ok := wornTome192(p)
	if !ok {
		return
	}
	state.Charges--
	setTomeState192(p, game.ShieldSlot, true, tome, state)
	if state.Charges == 0 {
		p.SendMessage(fmt.Sprintf("Your %s has run out of charges.",
			strings.ToLower(tomeName192(tome))))
	}
}

func addTomePages192(p *game.Player, slot int, tome elementalTome192, pageID int) {
	enteredAmount188(p, "How many pages do you wish to add?",
		func(amount int) {
			item := p.Inventory().ItemAt(slot)
			if _, ok := tomeFor192(item.ID()); !ok {
				return
			}
			state := tomeStateOf192(item)
			if state.Charges > 0 && state.PageID != 0 && state.PageID != pageID {
				p.SendMessage("You cannot mix different types of pages in the tome.")
				return
			}
			pages := amount
			if held := p.Inventory().GetAmount(pageID); pages > held {
				pages = held
			}
			if room := (20000 - state.Charges) / 20; pages > room {
				pages = room
			}
			if pages <= 0 {
				p.SendMessage(fmt.Sprintf(
					"Your %s cannot hold any more charges.",
					strings.ToLower(tomeName192(tome))))
				return
			}
			p.Inventory().DeleteNumber(pageID, pages)
			state.Charges += pages * 20
			state.PageID = pageID
			setTomeState192(p, slot, false, tome, state)
			p.SendMessage(fmt.Sprintf(
				"You add %s page%s to the %s. It now has %s charges.",
				comma189(pages), map[bool]string{true: "", false: "s"}[pages == 1],
				strings.ToLower(tomeName192(tome)), comma189(state.Charges)))
		})
}

var ElementalTomesPlugin = plugins.Plugin{
	Name:        "ElementalTomes",
	Description: "Tomes of fire, water and earth: page charges supply the elemental rune and boost matching spells (answers combat:magic-hit-bounds).",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ElementalTomes", api)
		for _, tome := range elementalTomes192 {
			tome := tome
			actions := map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					state := tomeStateOf192(p.Inventory().ItemAt(event.Slot))
					if state.Charges > 0 {
						p.SendMessage(fmt.Sprintf(
							"Your %s has %s charges remaining.",
							strings.ToLower(tomeName192(tome)),
							comma189(state.Charges)))
					} else {
						p.SendMessage(fmt.Sprintf(
							"Your %s has no charges. Add pages to charge it.",
							strings.ToLower(tomeName192(tome))))
					}
					return true
				},
				"Pages": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					slot := event.Slot
					pairs := []any{
						"Add pages", func(who *game.Player) {
							if who != nil {
								addTomePages192(who, slot, tome, tome.page)
							}
						},
					}
					if tome.specialPage > 0 {
						pairs = append(pairs, "Add searing pages",
							func(who *game.Player) {
								if who != nil {
									addTomePages192(who, slot, tome, tome.specialPage)
								}
							})
					}
					pairs = append(pairs, "Remove pages",
						func(who *game.Player) {
							if who == nil {
								return
							}
							state := tomeStateOf192(who.Inventory().ItemAt(slot))
							if state.Charges <= 0 || state.PageID == 0 {
								who.SendMessage("The tome has no pages to remove.")
								return
							}
							pages := state.Charges / 20
							if pages <= 0 {
								who.SendMessage("The tome does not have a whole page of charges left.")
								return
							}
							if who.Inventory().GetAddableAmount(
								game.NewItem(state.PageID, pages)) < pages {
								who.SendMessage("You don't have enough inventory space.")
								return
							}
							state.Charges -= pages * 20
							pageID := state.PageID
							if state.Charges == 0 {
								state.PageID = 0
							}
							setTomeState192(who, slot, false, tome, state)
							who.Inventory().Adds(pageID, pages)
							who.Inventory().RefreshItems()
							who.SendMessage(fmt.Sprintf(
								"You remove %s page%s from the %s.",
								comma189(pages),
								map[bool]string{true: "", false: "s"}[pages == 1],
								strings.ToLower(tomeName192(tome))))
						})
					api.SendMultiChatboxPrompt(p,
						tomeName192(tome)+" pages", pairs...)
					return true
				},
			}
			api.OnItemActionNamed(tomeName192(tome), actions, nil)
			api.OnItemActionNamed(tomeName192(tome)+" (empty)",
				map[string]plugins.ItemActionHandler{
					"Check": actions["Check"], "Pages": actions["Pages"]}, nil)
			pageNames := map[int]string{
				20718: "Burnt page", 28931: "Searing page",
				25578: "Soaked page", 30068: "Soiled page"}
			for _, pageID := range []int{tome.page, tome.specialPage} {
				if pageID == 0 {
					continue
				}
				pageID := pageID
				for _, tomeName := range []string{tomeName192(tome),
					tomeName192(tome) + " (empty)"} {
					api.OnItemOnItemNamed(pageNames[pageID], tomeName,
						func(event *plugins.PluginItemOnItemEvent) bool {
							if event == nil || event.Player == nil {
								return false
							}
							slot := event.UsedWithItemSlot
							if _, ok := tomeFor192(event.UsedItemID); ok {
								slot = event.UsedItemSlot
							}
							addTomePages192(event.Player, slot, tome, pageID)
							return true
						}, nil)
				}
			}
		}
		api.OnSpellRuneBypass(func(event *plugins.SpellRuneBypassEvent) {
			if event == nil || event.Player == nil || event.Bypass == nil {
				return
			}
			tome, _, ok := wornTome192(event.Player)
			if ok && event.RuneID == tome.rune {
				*event.Bypass = true
			}
		})
		api.OnCustomEvent("magic:cast-committed", func(payload any) {
			req, ok := payload.(*game.MagicCastCommittedPayload)
			if !ok || req == nil || req.Player == nil {
				return
			}
			spell, _ := req.Spell.(game.CombatSpell)
			element := spellElement192(spell)
			tome, _, worn := wornTome192(req.Player)
			if !worn {
				return
			}
			if element == tome.element || (tome.curses && element == "curse") {
				spendTomeCharge192(req.Player)
			}
		})
		// Gap fix: combat:magic-hit-bounds had no emitter; the
		// engine now emits it from GetMagicHitBounds and tomes
		// answer matching elemental spells.
		api.OnCustomEvent("combat:magic-hit-bounds", func(payload any) {
			req, ok := payload.(*game.MagicHitBoundsPayload)
			if !ok || req == nil || req.Attacker == nil {
				return
			}
			p := req.Attacker.AsPlayer()
			if p == nil {
				return
			}
			tome, state, worn := wornTome192(p)
			if !worn || spellElement192(req.Spell) != tome.element {
				return
			}
			percent := 10
			if req.Target != nil && req.Target.AsPlayer() != nil {
				if tome.element == "fire" {
					percent = 50
				} else if tome.element == "water" {
					percent = 20
				}
			}
			req.MaxHit = req.MaxHit * (100 + percent) / 100
			if tome.specialPage > 0 && state.PageID == tome.specialPage {
				if min := req.MaxHit / 10; min > req.MinHit {
					req.MinHit = min
				}
			}
		})
		api.OnCustomEvent("elemental-tomes:bank-charge-targets", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			list, _ := req["list"].([]any)
			for _, tome := range elementalTomes192 {
				list = append(list, map[string]any{
					"itemId": tome.charged, "pageId": tome.page,
					"element": tome.element})
			}
			req["list"] = list
		})
		api.OnCustomEvent(game.BankItemOpEventName, func(payload any) {
			req, ok := payload.(*game.BankItemOpEvent)
			if !ok || req == nil || req.Player == nil || req.Op != 9 {
				return
			}
			tome, found := tomeFor192(req.Item.ID())
			if !found {
				return
			}
			req.Handled = true
			p := req.Player
			// Refill from banked pages where the bank holds them.
			state := tomeStateOf192(req.Item)
			pageID := state.PageID
			if pageID == 0 {
				pageID = tome.page
			}
			banked := 0
			for tab := 0; tab < p.BankCount(); tab++ {
				if bank := p.Bank(tab); bank != nil {
					banked += bank.GetAmount(pageID)
				}
			}
			pages := (20000 - state.Charges) / 20
			if pages > banked {
				pages = banked
			}
			if pages <= 0 {
				p.SendMessage(fmt.Sprintf(
					"Your %s cannot be charged from the bank.",
					strings.ToLower(tomeName192(tome))))
				return
			}
			remaining := pages
			for tab := 0; tab < p.BankCount() && remaining > 0; tab++ {
				bank := p.Bank(tab)
				if bank == nil {
					continue
				}
				take := bank.GetAmount(pageID)
				if take > remaining {
					take = remaining
				}
				if take > 0 {
					bank.DeleteNumber(pageID, take)
					remaining -= take
				}
			}
			state.Charges += pages * 20
			state.PageID = pageID
			item := req.Item
			item.SetID(tome.charged)
			raw, _ := json.Marshal(state)
			item.SetMetaValue(elementalTomeMeta192, raw)
			if bank := p.Bank(req.Tab); bank != nil {
				bank.SetItem(req.Slot, item)
			}
			p.SendMessage(fmt.Sprintf(
				"You charge your %s to %s charges.",
				strings.ToLower(tomeName192(tome)), comma189(state.Charges)))
		})
		api.OnCustomEvent("item:fill-charges", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			for slot, item := range p.Inventory().Items() {
				if tome, found := tomeFor192(item.ID()); found {
					state := tomeStateOf192(item)
					req["handled"] = true
					req["charges"] = state.Charges
					req["maxCharges"] = 20000
					_ = tome
					_ = slot
					return
				}
			}
		})
	},
}

// --- FerociousGloves ----------------------------------------------------------

func hasHammer192(p *game.Player) bool {
	for _, id := range []int{2347, 25644} {
		if p.Inventory().Contains(id) {
			return true
		}
		if wornID(p, game.WeaponSlot) == id || wornID(p, game.ShieldSlot) == id {
			return true
		}
	}
	// Off-hand hammer variants resolve by name.
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
		if strings.Contains(strings.ToLower(itemName189(p, wornID(p, slot))), "hammer") {
			return true
		}
	}
	return false
}

func ferociousConvert192(p *game.Player, fromID, toID int, done string) {
	if !questComplete192("FerociousGloves", p, "dragon-slayer-ii") &&
		!questComplete192("FerociousGloves", p, "dragon_slayer_ii") {
		text := "The machinery is dormant."
		p.SendMessage(text)
		statement192(p, text)
		return
	}
	if !hasHammer192(p) {
		text := "You need a hammer to use the machinery."
		p.SendMessage(text)
		statement192(p, text)
		return
	}
	slot := p.Inventory().GetSlotForItemID(fromID)
	if slot < 0 {
		return
	}
	if restricted192(p.Inventory().ItemAt(slot)) {
		p.SendMessage("You cannot use that here.")
		return
	}
	api := instance.api("FerociousGloves")
	if api == nil {
		return
	}
	api.SendMultiChatboxPrompt(p, "Use the machinery?",
		"Yes.", func(who *game.Player) {
			if who == nil || !who.Inventory().Contains(fromID) {
				return
			}
			slot := who.Inventory().GetSlotForItemID(fromID)
			who.PerformAnimation(898, 0) // smithing
			convert := func() {
				if !who.Inventory().Contains(fromID) {
					return
				}
				slot := who.Inventory().GetSlotForItemID(fromID)
				item := who.Inventory().ItemAt(slot)
				item.SetID(toID)
				who.Inventory().SetItem(slot, item)
				who.Inventory().RefreshItems()
				sendSound191(who, 140)
				who.SendMessage(done)
				itemBox192(who, toID, done)
			}
			if tm := api.GetTaskManager(); tm != nil {
				ticks := 0
				tm.Schedule(game.NewTask(1, func(int64) bool {
					ticks++
					if ticks == 4 {
						who.PerformAnimation(4410, 0) // casting
					}
					if ticks >= 7 {
						convert()
						return true
					}
					return false
				}))
			} else {
				_ = slot
				convert()
			}
		},
		"No.", func(*game.Player) {})
}

var FerociousGlovesPlugin = plugins.Plugin{
	Name:        "FerociousGloves",
	Description: "Lithkren Vault machinery converts hydra leather to ferocious gloves and back after Dragon Slayer II, hammer in hand.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("FerociousGloves", api)
		leatherID, glovesID := 0, 0
		resolve := func() (int, int) {
			if cacheDefs != nil {
				if leatherID == 0 {
					leatherID, _ = cacheID192(cacheDefs.GetObjId, "hydra_leather")
				}
				if glovesID == 0 {
					glovesID, _ = cacheID192(cacheDefs.GetObjId, "ferocious_gloves")
				}
			}
			return leatherID, glovesID
		}
		inspect := "It's hydra leather. It could be made into a pair of gloves with the right machinery."
		api.OnItemActionNamed("Hydra leather",
			map[string]plugins.ItemActionHandler{
				"Inspect": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Player.SendMessage(inspect)
					statement192(event.Player, inspect)
					return true
				}}, nil)
		for _, machine := range []string{"Machinery", "Lithkren Vault Machinery"} {
			api.OnObjectInteractionNamed(machine,
				map[string]plugins.ObjectInteractionHandler{
					"Investigate": func(event *plugins.ObjectInteractionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						p := event.Player
						leather, gloves := resolve()
						switch {
						case leather > 0 && p.Inventory().Contains(leather):
							ferociousConvert192(p, leather, gloves,
								"You make a pair of ferocious gloves.")
						case gloves > 0 && p.Inventory().Contains(gloves):
							ferociousConvert192(p, gloves, leather,
								"You revert the ferocious gloves to hydra leather.")
						default:
							text := "The machinery could turn hydra leather into gloves, or revert them."
							p.SendMessage(text)
							statement192(p, text)
						}
						return true
					}})
			api.OnItemOnObjectNamed("Hydra leather", machine,
				func(event *plugins.ItemOnObjectEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					leather, gloves := resolve()
					ferociousConvert192(event.Player, leather, gloves,
						"You make a pair of ferocious gloves.")
					return true
				}, nil)
			api.OnItemOnObjectNamed("Ferocious gloves", machine,
				func(event *plugins.ItemOnObjectEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					leather, gloves := resolve()
					ferociousConvert192(event.Player, gloves, leather,
						"You revert the ferocious gloves to hydra leather.")
					return true
				}, nil)
		}
	},
}

// --- BoltPouch ----------------------------------------------------------------

const boltPouchID192 = 9433

type boltSlot192 struct {
	ID     int `json:"id"`
	Amount int `json:"amount"`
}

func boltSlots192(p *game.Player) [4]*boltSlot192 {
	var slots [4]*boltSlot192
	raw := p.GetAttribute("bolt-pouch:bolts")
	encoded, _ := json.Marshal(raw)
	var list []*boltSlot192
	if json.Unmarshal(encoded, &list) == nil {
		for i := 0; i < 4 && i < len(list); i++ {
			if list[i] != nil && list[i].ID > 0 && list[i].Amount > 0 {
				slots[i] = list[i]
			}
		}
	}
	return slots
}

func setBoltSlots192(p *game.Player, slots [4]*boltSlot192) {
	list := make([]any, 4)
	empty := true
	for i, slot := range slots {
		if slot != nil && slot.Amount > 0 {
			list[i] = map[string]any{"id": slot.ID, "amount": slot.Amount}
			empty = false
		}
		if sender, ok := p.Session.(varbitSender); ok && cacheDefs != nil {
			id, amount := 0, 0
			if slot != nil {
				id, amount = slot.ID, slot.Amount
			}
			if vb, ok := cacheID192(cacheDefs.GetVarbitId,
				fmt.Sprintf("xbows_pouch_slot%d", i+1)); ok {
				sender.SendVarbit(vb, id)
			}
			if vb, ok := cacheID192(cacheDefs.GetVarbitId,
				fmt.Sprintf("xbows_pouch_num%d", i+1)); ok {
				sender.SendVarbit(vb, amount)
			}
		}
	}
	if empty {
		p.SetAttribute("bolt-pouch:bolts", nil)
	} else {
		p.SetAttribute("bolt-pouch:bolts", list)
	}
}

func boltCap192(id int) int {
	if id == 9419 { // mith grapple
		return 1
	}
	return 10000
}

func isBolt192(p *game.Player, id int) bool {
	if cacheDefs != nil {
		if values, err := cacheDefs.GetEnumValues(336); err == nil && len(values) > 0 {
			for _, value := range values {
				if attrNumber(value) == id {
					return true
				}
			}
			return false
		}
	}
	name := strings.ToLower(itemName189(p, id))
	return strings.Contains(name, "bolt") || id == 9419
}

func hasBoltPouch192(p *game.Player) bool {
	return p.Inventory().Contains(boltPouchID192)
}

func openBoltPouch192(p *game.Player) {
	setBoltSlots192(p, boltSlots192(p))
	if sender, ok := p.Session.(interface {
		SendSubInterface(int, int, int)
	}); ok && cacheDefs != nil {
		if id, ok := cacheID192(cacheDefs.GetInterfaceId, "xbows_pouch"); ok {
			// Side modal target used by other side interfaces.
			sender.SendSubInterface(548<<16|83, id, 0)
			return
		}
	}
	slots := boltSlots192(p)
	parts := []string{}
	for i, slot := range slots {
		if slot == nil {
			parts = append(parts, fmt.Sprintf("Slot %d: empty", i+1))
		} else {
			parts = append(parts, fmt.Sprintf("Slot %d: %s x %s",
				i+1, itemName189(p, slot.ID), comma189(slot.Amount)))
		}
	}
	p.SendMessage("Bolt pouch: " + strings.Join(parts, "; "))
}

func storeBolts192(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if item.ID() <= 0 || !isBolt192(p, item.ID()) || !hasBoltPouch192(p) {
		return
	}
	slots := boltSlots192(p)
	target := -1
	for i, entry := range slots {
		if entry != nil && entry.ID == item.ID() &&
			entry.Amount < boltCap192(item.ID()) {
			target = i
			break
		}
	}
	if target < 0 {
		for i, entry := range slots {
			if entry == nil {
				target = i
				break
			}
		}
	}
	if target < 0 {
		p.SendMessage("Your bolt pouch is full.")
		return
	}
	held := 0
	if slots[target] != nil {
		held = slots[target].Amount
	}
	moved := item.Amount()
	if room := boltCap192(item.ID()) - held; moved > room {
		moved = room
	}
	if moved <= 0 {
		p.SendMessage("Your bolt pouch cannot hold any more of those.")
		return
	}
	p.Inventory().DeleteAtSlot(slot, moved, true)
	slots[target] = &boltSlot192{ID: item.ID(), Amount: held + moved}
	setBoltSlots192(p, slots)
	p.SendMessage(fmt.Sprintf("You store %s x %s in your bolt pouch.",
		itemName189(p, item.ID()), comma189(moved)))
}

var BoltPouchPlugin = plugins.Plugin{
	Name:        "BoltPouch",
	Description: "Bolt pouch with four slots of 10,000 bolts: store, open, remove, swap with worn ammo, Hirko sale and death emptying.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BoltPouch", api)
		api.PersistAttribute("bolt-pouch:bolts", nil)
		api.OnItemActionNamed("Bolt pouch",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					openBoltPouch192(event.Player)
					return true
				},
				"Destroy": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					slot := event.Slot
					api.SendMultiChatboxPrompt(p,
						"Destroy your bolt pouch? Its contents will be lost.",
						"Yes.", func(who *game.Player) {
							if who == nil {
								return
							}
							setBoltSlots192(who, [4]*boltSlot192{})
							who.Inventory().DeleteAtSlot(slot, 1, true)
							who.SendMessage("You destroy the bolt pouch.")
						},
						"No.", func(*game.Player) {})
					return true
				},
			}, nil)
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if event.UsedWithItemID == boltPouchID192 {
				storeBolts192(p, event.UsedItemSlot)
				event.Handled = true
			} else if event.UsedItemID == boltPouchID192 {
				storeBolts192(p, event.UsedWithItemSlot)
				event.Handled = true
			}
		}, nil)
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			p := event.Player
			interfaceID, ok := cacheID192(cacheDefs.GetInterfaceId, "xbows_pouch")
			if !ok || !hasBoltPouch192(p) {
				return
			}
			if event.HasGroupID && event.GroupID != interfaceID {
				return
			}
			slots := boltSlots192(p)
			// Child ids are slot-ordered in the pouch interface;
			// accept slot index from Slot when present.
			index := event.Slot
			if index < 0 || index > 3 {
				index = event.ChildID
			}
			op := event.OpID
			if !event.HasOpID {
				op = event.Action
			}
			switch {
			case index >= 0 && index < 4 && (op == 1 || op == 0):
				entry := slots[index]
				if entry == nil {
					return
				}
				if p.Inventory().GetAddableAmount(
					game.NewItem(entry.ID, entry.Amount)) < entry.Amount {
					p.SendMessage("You don't have enough inventory space.")
					return
				}
				slots[index] = nil
				setBoltSlots192(p, slots)
				p.Inventory().Adds(entry.ID, entry.Amount)
				p.Inventory().RefreshItems()
			case index == 4:
				// Extra-ammo slot: swap with worn ammo.
				if strings.Contains(strings.ToLower(
					itemName189(p, wornID(p, game.WeaponSlot))), "quiver") {
					p.SendMessage("You cannot do that while wearing a quiver.")
					return
				}
				worn := p.Equipment().ItemAt(game.AmmunitionSlot)
				if worn.ID() <= 0 {
					return
				}
				// Find a free/matching slot for worn ammo, then
				// wield the first stored stack.
				for i, entry := range slots {
					if entry == nil {
						slots[i] = &boltSlot192{worn.ID(), worn.Amount()}
						p.Equipment().SetItem(game.AmmunitionSlot, game.Item{})
						setBoltSlots192(p, slots)
						refresh188(p)
						return
					}
				}
				p.SendMessage("Your bolt pouch is full.")
			}
		})
		api.OnGroundItemPickup(func(event *plugins.GroundItemPickupEvent) {
			if event == nil || event.Player == nil || event.GroundItem == nil {
				return
			}
			p := event.Player
			if !hasBoltPouch192(p) || !isBolt192(p, event.GroundItemID) {
				return
			}
			toggle := false
			if cacheDefs != nil {
				if vb, ok := cacheID192(cacheDefs.GetVarbitId, "take_ammo_toggle"); ok {
					_ = vb
					// Varbit read seam is client-side; attribute
					// mirror used by settings content.
					toggle = attrInt188(p, "take-ammo-toggle") == 1
				}
			}
			if !toggle {
				return
			}
			slots := boltSlots192(p)
			for i, entry := range slots {
				if entry != nil && entry.ID == event.GroundItemID &&
					entry.Amount < boltCap192(entry.ID) {
					moved := event.GroundItem.Amount
					if room := boltCap192(entry.ID) - entry.Amount; moved > room {
						moved = room
					}
					if moved <= 0 {
						return
					}
					entry.Amount += moved
					slots[i] = entry
					setBoltSlots192(p, slots)
					event.GroundItem.Amount -= moved
					if event.GroundItem.Amount <= 0 {
						event.Handled = true
					}
					p.SendMessage(fmt.Sprintf(
						"You store %s x %s in your bolt pouch.",
						itemName189(p, entry.ID), comma189(moved)))
					return
				}
			}
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil {
				return nil
			}
			// Hirko sells the pouch for 1,500 coins.
			if strings.Contains(strings.ToLower(event.Text), "bolt pouch") {
				answer := !hasBoltPouch192(event.Player)
				return &answer
			}
			return nil
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			if req["kind"] == "bolt-pouch-buy" || req["stepId"] == "bolt-pouch-buy" {
				req["handled"] = true
				if hasBoltPouch192(p) {
					p.SendMessage("You already have a bolt pouch.")
					return
				}
				if p.Inventory().GetAmount(995) < 1500 {
					p.SendMessage("You need 1,500 coins to buy a bolt pouch.")
					return
				}
				if p.Inventory().GetFreeSlots() < 1 {
					p.SendMessage("You don't have enough inventory space.")
					return
				}
				p.Inventory().DeleteNumber(995, 1500)
				p.Inventory().Adds(boltPouchID192, 1)
				p.Inventory().RefreshItems()
				p.SendMessage("You buy a bolt pouch for 1,500 coins.")
			}
		})
		api.OnCustomEvent("storage:death-containers", func(payload any) {
			req, ok := payload.(*game.DeathContainersRequest)
			if !ok || req == nil {
				return
			}
			req.Containers = append(req.Containers, game.DeathContainer{
				Holds: func(item game.Item) bool {
					return item.ID() == boltPouchID192
				},
				Empty: func(p *game.Player, item game.Item) []game.Item {
					contents := []game.Item{}
					for _, entry := range boltSlots192(p) {
						if entry != nil {
							contents = append(contents,
								game.NewItem(entry.ID, entry.Amount))
						}
					}
					setBoltSlots192(p, [4]*boltSlot192{})
					return contents
				},
				Varbit: "emptyondeath_boltpouch",
			})
		})
		api.OnShouldKeepItemOnDeath(func(event *plugins.ShouldKeepItemOnDeathEvent) {
			if event != nil && event.Item.ID() == boltPouchID192 && event.Keep != nil {
				*event.Keep = false
			}
		})
	},
}
