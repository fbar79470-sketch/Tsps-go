// Package drakansmedallion ports upstream
// DrakansMedallion.plugin.js (178 lines): Drakan's
// medallion teleports to Ver Sinhaza, Darkmeyer, Slepe
// and Castle Drakan, from the inventory Teleport option
// (prompt, or a submenu entry straight to one) or the
// worn amulet's own destination options, capped at
// Wilderness level 20.
//
// Destination ownership matches upstream: this plugin
// owns Ver Sinhaza (no unlock) and Slepe (unlocked by
// using a Slepey tablet on the medallion); quests add
// theirs through the "drakan-medallion:destinations"
// custom event ({player, destinations}, destinations a
// []any of {label, tile} maps, tile a game.Location —
// the shape Sins of the Father's Go listener appends
// Darkmeyer in), and the read-only
// "drakan-medallion:catalogue" event ({destinations})
// collects every destination regardless of unlocks for
// the adminpanel catalogue. A quest label may carry a
// trailing full stop ("Castle Drakan."); it is stripped
// for matching and display, and the prompt re-adds it.
//
// Castle Drakan bridge: upstream The Blood Moon Rises
// answers both events (tile 3167,7707, gated on stage,
// refinery and the castle shrine). The Go quest file
// has no medallion listener yet — it only records the
// shrine prayer in the
// "quest.the_blood_moon_rises.castle-shrine-prayed"
// attribute — so until that listener lands this plugin
// appends Castle Drakan itself when the event answers
// did not: for a player whose shrine attribute is set,
// and always in the catalogue. The append dedupes by
// label, so a future quest listener takes over cleanly
// (its stricter gating then applies). The bridge reads
// the shrine attribute alone; upstream's stage/refinery
// conditions are not re-checked here.
//
// Engine seams: the named item-action dispatch cannot
// fill SubOption from the submenu packet nor resolve
// worn options from cache params 451-454 (documented
// gaps in internal/plugins/itemaction.go), so beside
// the upstream named registrations a plain item-action
// handler covers the worn click types (2-5 in cache
// worn-option order) and any SubOption a call site does
// supply. The inventory Teleport prompt is the path
// every client reaches today.
package drakansmedallion

import (
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// Item ids (ItemIdentifiers, transcribed).
	medallionItem    = 22400 // DRAKANS_MEDALLION
	medallionItem2   = 22401 // DRAKANS_MEDALLION_2
	slepeyTablet     = 25837 // SLEPEY_TABLET
	slepeAttr        = "drakans-medallion:slepe-unlocked"
	castleShrineAttr = "quest.the_blood_moon_rises.castle-shrine-prayed"

	destinationsEvent = "drakan-medallion:destinations"
	catalogueEvent    = "drakan-medallion:catalogue"

	wildernessLimit = 20
	// firstWornOptionClick is the click type of the
	// first worn destination option (cache worn params
	// 451-454 in destinationOrder).
	firstWornOptionClick = 2

	promptTitle       = "Where would you like to teleport?"
	lockedMessage     = "You haven't unlocked that teleport yet."
	spareTabletMsg    = "The tablet crumbles to dust as you touch it."
	tabletUsedMessage = "As the medallion and tablet are held together, a surge of power connects the two. " +
		"After a brief moment, the tablet crumbles, and the medallion feels somehow different."
	slepeVarbitName = "slepe_teleport_unlocked"
)

var inspectMessages = []string{
	"You inspect the tablet, and sense a magical power, running your fingers over the inscriptions, they tingle as you get a feel for Drakan's power.",
	"He must have stored one of his best spells in this tablet, perhaps he has some sort of device which could utilise it?",
}

// Tablet-use synth sounds: (id, delay) pairs.
var tabletUsedSounds = [][2]int{{581, 0}, {3146, 10}}

// destinationOrder is the cache's worn option order,
// which the prompt and catalogue keep too.
var destinationOrder = []string{"Ver Sinhaza", "Darkmeyer", "Slepe", "Castle Drakan"}

type destination struct {
	label      string
	tile       game.Location
	onTeleport func()
}

var (
	verSinhaza   = destination{label: "Ver Sinhaza", tile: game.Location{X: 3649, Y: 3230, Z: 0}}
	slepe        = destination{label: "Slepe", tile: game.Location{X: 3166, Y: 7711, Z: 0}}
	castleDrakan = destination{label: "Castle Drakan", tile: game.Location{X: 3167, Y: 7707, Z: 0}}
)

type state struct {
	api *plugins.Api
}

var instance = &state{}

// cacheDefs resolves the slepe_teleport_unlocked varbit
// by name; installed by SetCacheDefinitions (the
// achievementdiaries precedent). Nil leaves the varbit
// unsent; the attribute still gates the destination.
var cacheDefs *cache.CacheDefinitions

// SetCacheDefinitions installs the cache definitions.
func SetCacheDefinitions(defs *cache.CacheDefinitions) { cacheDefs = defs }

func (s *state) emit(name string, payload any) {
	if s != nil && s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// labelOf strips a quest label's trailing full stop.
func labelOf(label string) string { return strings.TrimSuffix(label, ".") }

func entryOf(d destination) map[string]any {
	entry := map[string]any{"label": d.label, "tile": d.tile}
	if d.onTeleport != nil {
		entry["onTeleport"] = d.onTeleport
	}
	return entry
}

// parseDestinations reads the event's destinations list
// back: []any of {label, tile[, onTeleport]} maps, tile
// a game.Location (the Go quest shape) or an {x,y,z}
// map / [3]int (the upstream shape). Entries dedupe by
// normalized label, first one wins.
func parseDestinations(raw any) []destination {
	list, _ := raw.([]any)
	seen := map[string]bool{}
	var out []destination
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		label, _ := entry["label"].(string)
		label = labelOf(label)
		if label == "" || seen[label] {
			continue
		}
		tile, ok := parseTile(entry["tile"])
		if !ok {
			continue
		}
		seen[label] = true
		d := destination{label: label, tile: tile}
		if fn, ok := entry["onTeleport"].(func()); ok {
			d.onTeleport = fn
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return orderIndex(out[i].label) < orderIndex(out[j].label)
	})
	return out
}

func parseTile(raw any) (game.Location, bool) {
	switch tile := raw.(type) {
	case game.Location:
		return tile, true
	case *game.Location:
		if tile != nil {
			return *tile, true
		}
	case [3]int:
		return game.Location{X: tile[0], Y: tile[1], Z: tile[2]}, true
	case map[string]any:
		x, xok := tile["x"].(int)
		y, yok := tile["y"].(int)
		z, _ := tile["z"].(int)
		if xok && yok {
			return game.Location{X: x, Y: y, Z: z}, true
		}
	}
	return game.Location{}, false
}

func orderIndex(label string) int {
	for i, name := range destinationOrder {
		if name == label {
			return i
		}
	}
	return len(destinationOrder)
}

func hasDestination(dests []destination, label string) bool {
	for _, d := range dests {
		if d.label == label {
			return true
		}
	}
	return false
}

func slepeUnlocked(p *game.Player) bool {
	return p != nil && p.GetAttribute(slepeAttr) == true
}

// destinationsFor is upstream destinationsFor: Ver
// Sinhaza always, Slepe once unlocked, then whatever
// quests append on the destinations event (Darkmeyer
// from Sins of the Father), plus the Castle Drakan
// bridge (see package comment), in worn-option order.
func (s *state) destinationsFor(p *game.Player) []destination {
	entries := []any{entryOf(verSinhaza)}
	if slepeUnlocked(p) {
		entries = append(entries, entryOf(slepe))
	}
	payload := map[string]any{"player": p, "destinations": entries}
	s.emit(destinationsEvent, payload)
	dests := parseDestinations(payload["destinations"])
	if !hasDestination(dests, castleDrakan.label) &&
		p != nil && p.GetAttribute(castleShrineAttr) == true {
		dests = append(dests, castleDrakan)
		sort.SliceStable(dests, func(i, j int) bool {
			return orderIndex(dests[i].label) < orderIndex(dests[j].label)
		})
	}
	return dests
}

// catalogueDestinations is the read-only catalogue:
// this plugin's destinations regardless of unlocks,
// quests' appends on the catalogue event, and the
// Castle Drakan bridge when no quest answered.
func (s *state) catalogueDestinations() []destination {
	payload := map[string]any{
		"destinations": []any{entryOf(verSinhaza), entryOf(slepe)},
	}
	s.emit(catalogueEvent, payload)
	dests := parseDestinations(payload["destinations"])
	if !hasDestination(dests, castleDrakan.label) {
		dests = append(dests, castleDrakan)
		sort.SliceStable(dests, func(i, j int) bool {
			return orderIndex(dests[i].label) < orderIndex(dests[j].label)
		})
	}
	return dests
}

// describeTeleports answers the adminpanel catalogue
// query ({list} of {path, key, name, tile:[x,y,z]}),
// upstream describeTeleports. No Go emitter sends the
// query yet; the listener is the seam other content
// already registers on.
func (s *state) describeTeleports(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	for _, d := range s.catalogueDestinations() {
		list = append(list, map[string]any{
			"path": []string{"Jewellery", "Drakan's medallion"},
			"key":  d.label,
			"name": d.label,
			"tile": [3]int{d.tile.X, d.tile.Y, d.tile.Z},
		})
	}
	request["list"] = list
}

// teleportTo is upstream teleportTo: the standard
// teleport checks and confirm flow, capped at
// Wilderness level 20; onTeleport runs on arrival.
func (s *state) teleportTo(p *game.Player, itemID int, dest destination) {
	if p == nil {
		return
	}
	if itemID != medallionItem && itemID != medallionItem2 {
		itemID = medallionItem
	}
	if !game.CheckTeleportReqs(p, dest.tile, wildernessLimit, "") {
		return
	}
	game.ConfirmTeleport(p, dest.tile, func(*game.Item) {
		recordTeleport250(p, dest)
		game.Teleport(p, dest.tile, game.TeleportTypeNormal, dest.onTeleport, nil)
	}, wildernessLimit, game.TeleportConfirmOptions{Item: itemID})
}

// chooseDestination is the inventory Teleport prompt.
func (s *state) chooseDestination(p *game.Player, itemID int) {
	if s.api == nil || p == nil {
		return
	}
	dests := s.destinationsFor(p)
	pairs := make([]any, 0, len(dests)*2)
	for _, dest := range dests {
		dest := dest
		pairs = append(pairs, dest.label+".", plugins.PromptCallback(
			func(player *game.Player, _ int, _ string) {
				s.teleportTo(player, itemID, dest)
			}))
	}
	s.api.SendMultiChatboxPrompt(p, promptTitle, pairs...)
}

// teleportFromInventory: Teleport asks where; a submenu
// entry goes straight there, and one the player has
// not unlocked says so.
func (s *state) teleportFromInventory(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	label := labelOf(event.SubOption)
	if label == "" || orderIndex(label) == len(destinationOrder) {
		s.chooseDestination(event.Player, event.ItemID)
		return true
	}
	for _, dest := range s.destinationsFor(event.Player) {
		if dest.label == label {
			s.teleportTo(event.Player, event.ItemID, dest)
			return true
		}
	}
	bump250(event.Player, lockedAttempts250)
	event.Player.SendMessage(lockedMessage)
	return true
}

// teleportWorn: a worn destination option; one the
// player has not unlocked does nothing (falls through).
// The option name wins when the call site supplies it;
// otherwise the click type maps through the cache worn
// order (params 451-454).
func (s *state) teleportWorn(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.InterfaceID != game.EquipmentInventoryInterfaceID {
		return false
	}
	option := labelOf(event.Option)
	if orderIndex(option) == len(destinationOrder) {
		index := event.ClickType - firstWornOptionClick
		if index < 0 || index >= len(destinationOrder) {
			return false
		}
		option = destinationOrder[index]
	}
	for _, dest := range s.destinationsFor(event.Player) {
		if dest.label == option {
			s.teleportTo(event.Player, event.ItemID, dest)
			return true
		}
	}
	bump250(event.Player, lockedAttempts250)
	return false
}

// handleAction is the plain fallback beside the named
// registrations (see package comment): worn clicks by
// click type, and inventory Teleport/submenu clicks
// the named dispatch could not resolve. It runs after
// the named hooks and skips handled events.
func (s *state) handleAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ItemID != medallionItem && event.ItemID != medallionItem2 {
		return
	}
	if event.InterfaceID == game.EquipmentInventoryInterfaceID {
		if s.teleportWorn(event) {
			event.Handled = true
		}
		return
	}
	if event.Option == "Teleport" ||
		orderIndex(labelOf(event.SubOption)) < len(destinationOrder) {
		if s.teleportFromInventory(event) {
			event.Handled = true
		}
	}
}

// useSlepeyTablet: using the tablet on the medallion
// unlocks Slepe and uses the tablet up. Already
// unlocked, nothing happens and the tablet is kept.
func (s *state) useSlepeyTablet(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if slepeUnlocked(p) {
		return true
	}
	slot := event.UsedWithItemSlot
	if event.UsedItemID == slepeyTablet {
		slot = event.UsedItemSlot
	}
	if inv := p.Inventory(); inv != nil {
		items := inv.Items()
		if slot >= 0 && slot < len(items) && items[slot].ID() == slepeyTablet {
			inv.DeleteAtSlot(slot, 1, true)
		} else {
			inv.DeleteNumber(slepeyTablet, 1)
		}
	}
	p.SetAttribute(slepeAttr, true)
	bump250(p, slepeUnlocks250)
	s.syncSlepeVarbit(p)
	for _, sound := range tabletUsedSounds {
		game.SendSoundEffect(p, sound[0], 1, sound[1], 0)
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewDoubleItemStatementDialogue(0, medallionItem, slepeyTablet, tabletUsedMessage)))
	}
	return true
}

// syncSlepeVarbit sends the cache's copy of the
// unlock, on the use and again at login, only when it
// differs from what the client already holds.
func (s *state) syncSlepeVarbit(p *game.Player) {
	if p == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(slepeVarbitName)
	if err != nil || !ok {
		return
	}
	value := 0
	if slepeUnlocked(p) {
		value = 1
	}
	sender, ok := p.Session.(interface{ SendVarbit(int, int) })
	if !ok {
		return
	}
	if reader, ok := p.Session.(interface{ GetVarbit(int) int }); ok &&
		reader.GetVarbit(id) == value {
		return
	}
	sender.SendVarbit(id, value)
}

// inspectTablet: two objectbox pages, whether or not
// Slepe is unlocked.
func (s *state) inspectTablet(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	bump250(event.Player, tabletsInspected250)
	if dm := event.Player.GetDialogueManager(); dm != nil {
		chain := game.NewDialogueChainBuilder()
		for i, message := range inspectMessages {
			chain.Add(game.NewItemStatementDialogue(i, slepeyTablet, message))
		}
		dm.StartDialogues(chain)
	}
	return true
}

// crumbleSpareTablet: picking up a second tablet while
// holding one, it crumbles to dust.
func (s *state) crumbleSpareTablet(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil ||
		event.GroundItemID != slepeyTablet {
		return
	}
	p := event.Player
	if p.Inventory() == nil || !p.Inventory().Contains(slepeyTablet) {
		return
	}
	event.Handled = true
	bump250(p, sparesCrumbled250)
	if s.api != nil {
		if manager := s.api.GetItemOnGroundManager(); manager != nil &&
			event.GroundItem != nil {
			manager.Deregister(event.GroundItem)
		}
	}
	p.SendMessage(spareTabletMsg)
}

func bootstrapPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.Player:
		return event
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	}
	return nil
}

// Plugin is the registered DrakansMedallion plugin
// value (upstream name and description).
var Plugin = plugins.Plugin{
	Name:        "DrakansMedallion",
	Description: "Drakan's medallion: teleports to Ver Sinhaza, Darkmeyer, Slepe and Castle Drakan from the inventory or worn option, capped at Wilderness level 20.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		api.PersistAttribute(slepeAttr, false)
		instance.registerDrakanScoreboard250(api)
		api.OnItemActionNamed("Drakan's medallion", map[string]plugins.ItemActionHandler{
			"Teleport":      instance.teleportFromInventory,
			"Ver Sinhaza":   instance.teleportWorn,
			"Darkmeyer":     instance.teleportWorn,
			"Slepe":         instance.teleportWorn,
			"Castle Drakan": instance.teleportWorn,
		}, nil)
		api.OnItemAction(instance.handleAction)
		noted := false
		api.OnItemOnItemNamed("Slepey tablet", "Drakan's medallion",
			instance.useSlepeyTablet, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemActionNamed("Slepey tablet", map[string]plugins.ItemActionHandler{
			"Inspect": instance.inspectTablet,
		}, nil)
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := bootstrapPlayer(payload); p != nil {
				instance.syncSlepeVarbit(p)
			}
		})
		api.OnGroundItemPickup(instance.crumbleSpareTablet)
		api.OnCustomEvent("adminpanel:teleport-destinations", instance.describeTeleports)
	},
}

func init() { plugins.Register(Plugin) }
