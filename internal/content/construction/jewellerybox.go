package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — JewelleryBox.Construction.js (174 lines): the
// jewellery box — teleport jewellery storage, from
// jewellery-box.json (jewelleryDoc in tables_data.go).
//
// rsprox captures: Teleport Menu opens the poh_jewellery_box
// modal, its init script lays out the destinations, and a
// destination click is a resume_pausebutton on the universe
// layer with the slot as sub.
//
// The destination tiles come from the jewellery they belong
// to (Teleports.Jewellery.js); the box's own order is the
// client script's (jewellery-box.json destinations).

const jewelleryBoxLastAttribute = "construction:jewellery-box-last"

// jewelleryDestination is one box destination: the jewellery
// kind, its label, its tile, and its locks. "Dondakan's Rock"
// matches the wealth "Dondakan" entry by prefix
// (JewelleryBox.Construction.js:33-38).
type jewelleryDestination struct {
	jewellery      string
	label          string
	tile           game.Location
	tileFarming    game.Location // Farming Guild: the inside tile at 45+ Farming
	hasTileFarming bool
	quest          string
	kourend        bool
	colosseumRank  string
	lockedMessage  string
}

var jewelleryDestinations = []jewelleryDestination{
	{jewellery: "dueling", label: "Emir's Arena", tile: game.Location{X: 3315, Y: 3235, Z: 0}},
	{jewellery: "dueling", label: "Castle Wars", tile: game.Location{X: 2440, Y: 3090, Z: 0}},
	{jewellery: "dueling", label: "Ferox Enclave", tile: game.Location{X: 3151, Y: 3636, Z: 0}},
	{jewellery: "dueling", label: "Fortis Colosseum", tile: game.Location{X: 1793, Y: 3107, Z: 0}, colosseumRank: "Hero", lockedMessage: "This destination is unlocked by reaching <col=ff0000>Hero</col> status in the Fortis<br>Colosseum."},
	{jewellery: "games", label: "Burthorpe", tile: game.Location{X: 2898, Y: 3552, Z: 0}},
	{jewellery: "games", label: "Barbarian Outpost", tile: game.Location{X: 2519, Y: 3572, Z: 0}},
	{jewellery: "games", label: "Corporeal Beast", tile: game.Location{X: 2967, Y: 4381, Z: 2}},
	{jewellery: "games", label: "Tears of Guthix", tile: game.Location{X: 3245, Y: 9500, Z: 2}, quest: "tears_of_guthix"},
	{jewellery: "games", label: "Wintertodt Camp", tile: game.Location{X: 1627, Y: 3941, Z: 0}, kourend: true},
	{jewellery: "combat", label: "Warriors' Guild", tile: game.Location{X: 2882, Y: 3547, Z: 0}},
	{jewellery: "combat", label: "Champions' Guild", tile: game.Location{X: 3192, Y: 3367, Z: 0}},
	{jewellery: "combat", label: "Monastery", tile: game.Location{X: 3052, Y: 3487, Z: 0}},
	{jewellery: "combat", label: "Ranging Guild", tile: game.Location{X: 2655, Y: 3443, Z: 0}},
	{jewellery: "skills", label: "Fishing Guild", tile: game.Location{X: 2613, Y: 3389, Z: 0}},
	{jewellery: "skills", label: "Mining Guild", tile: game.Location{X: 3048, Y: 9763, Z: 0}},
	{jewellery: "skills", label: "Crafting Guild", tile: game.Location{X: 2935, Y: 3295, Z: 0}},
	{jewellery: "skills", label: "Cooking Guild", tile: game.Location{X: 3143, Y: 3439, Z: 0}},
	{jewellery: "skills", label: "Woodcutting Guild", tile: game.Location{X: 1661, Y: 3505, Z: 0}, kourend: true},
	{jewellery: "skills", label: "Farming Guild", tile: game.Location{X: 1248, Y: 3719, Z: 0}, tileFarming: game.Location{X: 1248, Y: 3725, Z: 0}, hasTileFarming: true, kourend: true},
	{jewellery: "wealth", label: "Miscellania", tile: game.Location{X: 2534, Y: 3862, Z: 0}, quest: "throne_of_miscellania"},
	{jewellery: "wealth", label: "Grand Exchange", tile: game.Location{X: 3163, Y: 3478, Z: 0}},
	{jewellery: "wealth", label: "Falador Park", tile: game.Location{X: 2995, Y: 3375, Z: 0}},
	{jewellery: "wealth", label: "Dondakan's Rock", tile: game.Location{X: 2824, Y: 10168, Z: 0}, quest: "between_a_rock"},
	{jewellery: "glory", label: "Edgeville", tile: game.Location{X: 3087, Y: 3496, Z: 0}},
	{jewellery: "glory", label: "Karamja", tile: game.Location{X: 2918, Y: 3176, Z: 0}},
	{jewellery: "glory", label: "Draynor Village", tile: game.Location{X: 3105, Y: 3251, Z: 0}},
	{jewellery: "glory", label: "Al Kharid", tile: game.Location{X: 3293, Y: 3163, Z: 0}},
}

// jewelleryBoxMenus are the open teleport menus, keyed by
// player (JewelleryBox.Construction.js openMenus).
var jewelleryBoxMenus sync.Map // *game.Player -> JewelleryBox

// visitedKourend reports whether the player has visited
// Great Kourend (Teleports.Jewellery.js visitedKourend:
// varbit zeah_playerhasvisited > 0).
func (s *shared) visitedKourend(p *game.Player) bool {
	return getVarbit(p, s.varbitID("zeah_playerhasvisited")) > 0
}

// colosseumRankReached asks whether the player has reached a
// Fortis Colosseum Glory title
// (JewelleryBox.Construction.js:59-63). Emit-only map
// payload: with no producer the answer stays false.
func (s *shared) colosseumRankReached(p *game.Player, rank string) bool {
	request := map[string]any{"player": p, "rank": rank, "reached": false}
	s.emitEvent("colosseum:has-rank", request)
	reached, _ := request["reached"].(bool)
	return reached
}

// questComplete asks whether a quest is complete
// (JewelleryBox.Construction.js:65-69). Emit-only map
// payload: with no producer the answer stays false.
func (s *shared) questComplete(p *game.Player, key string) bool {
	query := map[string]any{"player": p, "key": key, "complete": false}
	s.emitEvent("quest:is-complete", query)
	complete, _ := query["complete"].(bool)
	return complete
}

// destinationTile returns a box destination's tile: the
// Farming Guild's inside tile at 45+ Farming max
// (Teleports.Jewellery.js:171-176), the Corporeal Beast's
// default tile (the corporeal:teleport-destination producer
// is unported, so the default stands).
func (s *shared) destinationTile(p *game.Player, slot int) game.Location {
	dest := jewelleryDestinations[slot]
	if dest.hasTileFarming && maxSkillLevel(p, game.SkillFarming) >= 45 {
		return dest.tileFarming
	}
	return dest.tile
}

// destinationOpen reports whether the player can use a
// destination (JewelleryBox.Construction.js:72-76).
func (s *shared) destinationOpen(p *game.Player, dest jewelleryDestination) bool {
	if dest.colosseumRank != "" && !s.colosseumRankReached(p, dest.colosseumRank) {
		return false
	}
	if dest.kourend && !s.visitedKourend(p) {
		return false
	}
	return dest.quest == "" || s.questComplete(p, dest.quest)
}

// destinationMask builds the init script's struck-out mask
// (JewelleryBox.Construction.js:78-85): bit 1 Kourend,
// 0 Tears of Guthix, 2 Miscellania, 3 Dondakan's Rock,
// 4 Fortis Colosseum.
func (s *shared) destinationMask(p *game.Player) int {
	mask := 0
	if s.visitedKourend(p) {
		mask |= 0b00010
	}
	bits := map[string]int{
		"Tears of Guthix": 0b00001, "Miscellania": 0b00100,
		"Dondakan's Rock": 0b01000, "Fortis Colosseum": 0b10000,
	}
	for label, bit := range bits {
		for _, dest := range jewelleryDestinations {
			if dest.label == label && s.destinationOpen(p, dest) {
				mask |= bit
			}
		}
	}
	return mask
}

// boxAt returns the clicked jewellery box's tier data, when
// the player is in a house (JewelleryBox.Construction.js:47-50).
func (s *shared) boxAt(ev *plugins.ObjectInteractionEvent) (JewelleryBox, bool) {
	if ev == nil || ev.Player == nil || ev.Definition == nil || houseFor(ev.Player) == nil {
		return JewelleryBox{}, false
	}
	box, ok := jewelleryDoc.Boxes[ev.Definition.Name()]
	return box, ok
}

// teleportJewelleryBox teleports through a box destination
// (JewelleryBox.Construction.js:87-97).
func (s *shared) teleportJewelleryBox(p *game.Player, slot int) {
	if slot < 0 || slot >= len(jewelleryDestinations) {
		return
	}
	dest := jewelleryDestinations[slot]
	if dest.colosseumRank != "" && !s.colosseumRankReached(p, dest.colosseumRank) {
		say(p, dest.lockedMessage)
		return
	}
	if (dest.quest != "" && !s.questComplete(p, dest.quest)) || (dest.kourend && !s.visitedKourend(p)) {
		say(p, lockedDestinationMessage)
		return
	}
	target := s.destinationTile(p, slot)
	game.Teleport(p, target, game.TeleportTypeNormal, func() {
		s.rememberJewelleryDestination(p, slot)
	}, nil)
}

// rememberJewelleryDestination stores the last destination
// (JewelleryBox.Construction.js:99-102).
func (s *shared) rememberJewelleryDestination(p *game.Player, slot int) {
	p.SetAttribute(jewelleryBoxLastAttribute, slot+1)
	sendVarbit(p, s.varbitID("poh_jewellerybox_multi"), slot+1)
}

// openTeleportMenu opens a box's teleport menu
// (JewelleryBox.Construction.js:104-113).
func (s *shared) openTeleportMenu(ev *plugins.ObjectInteractionEvent) bool {
	box, ok := s.boxAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	iface := s.ifaceID("poh_jewellery_box")
	if w, ok := p.Session.(interfaceFlagsSender); ok {
		w.SendInterfaceFlagsRange((iface<<16)|0, 0, box.Slots-1, 1)
	}
	p.SendInterface(iface)
	if w, ok := p.Session.(clientScriptSender); ok {
		name := ""
		if ev.Definition != nil {
			name = ev.Definition.Name()
		}
		w.SendClientScript(1685, game.ClientScriptInt(box.Tier),
			game.ClientScriptString(name), game.ClientScriptInt(s.destinationMask(p)))
	}
	jewelleryBoxMenus.Store(p, box)
	return true
}

// teleportToLast teleports to the box's last destination
// (JewelleryBox.Construction.js:115-121).
func (s *shared) teleportToLast(ev *plugins.ObjectInteractionEvent) bool {
	box, ok := s.boxAt(ev)
	if !ok {
		return false
	}
	slot := getVarbit(ev.Player, s.varbitID("poh_jewellerybox_multi")) - 1
	if slot < 0 || slot >= box.Slots {
		return false
	}
	s.teleportJewelleryBox(ev.Player, slot)
	return true
}

// chooseJewelleryDestination handles a menu click
// (JewelleryBox.Construction.js:123-132).
func (s *shared) chooseJewelleryDestination(ev *plugins.InterfaceActionClickEvent) {
	iface := s.ifaceID("poh_jewellery_box")
	if ev == nil || ev.Player == nil || !ev.HasGroupID || ev.GroupID != iface || !ev.HasChildID || ev.ChildID != 0 {
		return
	}
	ev.Handled = true
	p := ev.Player
	raw, ok := jewelleryBoxMenus.LoadAndDelete(p)
	p.CloseInterruptibleInterfaces()
	if !ok {
		return
	}
	box := raw.(JewelleryBox)
	slot := ev.Action
	if ev.HasSlot {
		slot = ev.Slot
	}
	if slot < 0 || slot >= box.Slots {
		return
	}
	if houseFor(p) == nil {
		return
	}
	s.teleportJewelleryBox(p, slot)
}

// closeJewelleryMenu forgets an open box menu on interface
// close (JewelleryBox.Construction.js:134-136).
func (s *shared) closeJewelleryMenu(payload any) {
	if m, ok := payload.(map[string]any); ok {
		if p, ok := m["player"].(*game.Player); ok {
			jewelleryBoxMenus.Delete(p)
		}
	}
}

// restoreLastDestination restores the last-destination
// varbit on login (JewelleryBox.Construction.js:142-145).
func (s *shared) restoreLastDestination(ev *plugins.PlayerLoginEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	if last := numInt(ev.Player.GetAttribute(jewelleryBoxLastAttribute)); last > 0 {
		sendVarbit(ev.Player, s.varbitID("poh_jewellerybox_multi"), last)
	}
}

// jewelleryDestinationsEvent answers the ornate box's
// destinations list (JewelleryBox.Construction.js:157-163).
func (s *shared) jewelleryDestinationsEvent(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	list, _ := m["list"].([]any)
	if p == nil || list == nil {
		return
	}
	for slot, dest := range jewelleryDestinations {
		list = append(list, map[string]any{
			"label": dest.label, "location": s.destinationTile(p, slot),
			"wildernessLevel": s.jewelleryWildernessLevel(dest.jewellery),
		})
	}
	m["list"] = list
}

// jewelleryWildernessLevel is the Wilderness level a box
// destination's own jewellery teleports from
// (JewelleryBox.Construction.js:147-151): dragonstone pieces
// 30, the default 20.
func (s *shared) jewelleryWildernessLevel(jewellery string) int {
	if jewellery == "glory" || jewellery == "skills" || jewellery == "wealth" {
		return 30
	}
	return 20
}

// registerJewelleryBox wires the jewellery boxes
// (JewelleryBox.Construction.js attachJewelleryBoxes:164-172).
func (s *shared) registerJewelleryBox(api *plugins.Api) {
	api.PersistAttribute(jewelleryBoxLastAttribute, 0)
	api.OnCustomEvent("construction:jewellery-box-destinations", func(payload any) {
		s.jewelleryDestinationsEvent(payload)
	})
	for name := range jewelleryDoc.Boxes {
		options := map[string]plugins.ObjectInteractionHandler{
			"Teleport Menu": func(ev *plugins.ObjectInteractionEvent) bool { return s.openTeleportMenu(ev) },
		}
		for _, dest := range jewelleryDestinations {
			options[dest.label] = func(ev *plugins.ObjectInteractionEvent) bool {
				return s.teleportToLast(ev)
			}
		}
		api.OnObjectInteractionNamed(name, options)
	}
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.chooseJewelleryDestination(ev)
	})
	api.OnCustomEvent("interface:close", func(payload any) {
		s.closeJewelleryMenu(payload)
	})
	api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
		s.restoreLastDestination(ev)
	})
}
