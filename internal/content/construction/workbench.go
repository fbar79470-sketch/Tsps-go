package construction

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Workbench.Construction.js (254 lines): the
// workbench — clockwork, planks and flatpacks, from
// workbench.json (workbenchDoc in tables_data.go).
//
// rsprox captures: Work-at opens poh_furniture_creation_menu;
// a category opens the furniture list (the build menu's
// interface, with flatpack mode on in script 1406) and a pick
// makes that furniture's flatpack. A flatpack takes 8 ticks
// to make (Wiki: Flatpack).
//
// Two degradations, both from Slice B not existing yet:
//   - Materials come from the inventory only. TS asks House
//     .getBuildMaterials, which also reads the house storage
//     (Slice D's storage:amount/take answerers); until Slice D
//     lands, storage does not contribute.
//   - The bench stool seating (workAtStool) needs the
//     instance's drawn furniture objects, so the player stays
//     standing while a flatpack is made; the flatpack, XP and
//     timing are unaffected.

const (
	workbenchCategoryRows   = 48
	workbenchCategoryScript = 348
	workbenchEntryScript    = 1404
	workbenchListScript     = 1406
	workbenchFlatpackTicks  = 8
)

// workbenchSession is a player's open workbench: the bench's
// furniture level limit, its house, and the category's
// choices (Workbench.Construction.js benches:44).
type workbenchSession struct {
	limit   int
	house   *House
	key     string
	choices []*Buildable
}

// workbenchSessions are the open workbenches, keyed by player.
var workbenchSessions sync.Map // *game.Player -> *workbenchSession

// workbenchPending are the flatpacks still on their way to a
// player, oldest first (Workbench.Construction.js pending:45).
var workbenchPending sync.Map // *game.Player -> []int

// interfaceFlagsSender sends interface flag ranges.
type interfaceFlagsSender interface {
	SendInterfaceFlagsRange(uid, from, to, setting int)
}

// materialsMissing checks a buildable's materials against the
// inventory (the Slice B House.getBuildMaterials shape, but
// inventory-only — see the file header). A "NAILS" source
// takes any nail, highest tier first
// (House.Construction.js:51-53). It returns "" when the
// player has everything.
func (s *shared) materialsMissing(p *game.Player, b *Buildable) string {
	inv := p.Inventory()
	for _, m := range b.Materials {
		if m.Source == "NAILS" {
			need := m.Amount
			for _, nail := range s.tables.NailIDs {
				take := inv.GetAmount(nail)
				if take > need {
					take = need
				}
				need -= take
				if need <= 0 {
					break
				}
			}
			if need > 0 {
				return "You don't have enough nails to build that."
			}
			continue
		}
		if m.ItemID > 0 && inv.GetAmount(m.ItemID) < m.Amount {
			return fmt.Sprintf("You don't have enough %s to build that.", s.itemName(m.ItemID))
		}
	}
	return ""
}

// consumeMaterials takes a buildable's materials from the
// inventory (nails highest tier first).
func (s *shared) consumeMaterials(p *game.Player, b *Buildable) {
	inv := p.Inventory()
	for _, m := range b.Materials {
		if m.Source == "NAILS" {
			need := m.Amount
			for _, nail := range s.tables.NailIDs {
				take := inv.GetAmount(nail)
				if take > need {
					take = need
				}
				if take > 0 {
					inv.Delete(nail, take)
					need -= take
				}
				if need <= 0 {
					break
				}
			}
			continue
		}
		if m.ItemID > 0 {
			inv.Delete(m.ItemID, m.Amount)
		}
	}
	inv.RefreshItems()
}

// hasHammer lives in furniture.go (shared by every unit in
// this package): carried or wielded, nil-safe, tables-guarded.

// workAtBench opens the workbench category menu
// (Workbench.Construction.js:42-54).
func (s *shared) workAtBench(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	limit, ok := workbenchDoc.Benches[b.Key]
	if !ok {
		return false
	}
	p := ev.Player
	house := houseFor(p)
	iface := s.ifaceID("poh_furniture_creation_menu")
	p.SendInterface(iface)
	if w, ok := p.Session.(clientScriptSender); ok {
		w.SendClientScript(workbenchCategoryScript,
			game.ClientScriptInt((iface<<16)|2), game.ClientScriptInt((iface<<16)|3))
	}
	if w, ok := p.Session.(interfaceFlagsSender); ok {
		w.SendInterfaceFlagsRange((iface<<16)|2, 0, workbenchCategoryRows, 1<<1)
	}
	workbenchSessions.Store(p, &workbenchSession{limit: limit, house: house, key: b.Key})
	return true
}

// openWorkbenchCategory opens one flatpack category
// (Workbench.Construction.js:56-74).
func (s *shared) openWorkbenchCategory(p *game.Player, bench *workbenchSession, index int) {
	if index < 0 || index >= len(workbenchDoc.Categories) {
		return
	}
	category := workbenchDoc.Categories[index]
	bench.choices = nil
	for _, pair := range category.Flatpacks {
		if b := s.tables.BuildableByKey[pair.Buildable]; b != nil {
			bench.choices = append(bench.choices, b)
		}
	}
	iface := s.ifaceID("poh_furniture_creation")
	p.SendInterface(iface)
	if w, ok := p.Session.(clientScriptSender); ok {
		for slot, b := range bench.choices {
			w.SendClientScript(workbenchEntryScript,
				game.ClientScriptInt(slot+1), game.ClientScriptInt(b.MenuRowID),
				game.ClientScriptInt(b.Level), game.ClientScriptString(b.Name),
				game.ClientScriptInt(0))
		}
		w.SendClientScript(workbenchListScript,
			game.ClientScriptInt(len(bench.choices)), game.ClientScriptInt(1))
	}
	if w, ok := p.Session.(interfaceFlagsSender); ok {
		w.SendInterfaceFlagsRange((iface<<16)|2, 1, len(bench.choices), 1)
	}
}

// makeFlatpack makes a flatpack (Workbench.Construction.js
// :76-103, simplified per the file header: materials and XP
// on the pick, no per-tick nailing, the flatpack 8 ticks
// later).
func (s *shared) makeFlatpack(p *game.Player, bench *workbenchSession, b *Buildable) {
	if houseFor(p) != bench.house {
		return
	}
	if b.Level > bench.limit {
		p.SendMessage(fmt.Sprintf("This workbench can only make furniture up to level %d.", bench.limit))
		return
	}
	if missing := s.materialsMissing(p, b); missing != "" {
		say(p, missing)
		return
	}
	s.consumeMaterials(p, b)
	p.PerformAnimation(s.seqID("human_poh_build"), 0)
	p.Skills().AddExperiences(game.SkillConstruction, s.withBonusXP(p, b.Experience))
	flatpack, ok := flatpackOf(b.Key)
	if !ok {
		return
	}
	pending, _ := workbenchPending.LoadOrStore(p, []int{})
	list := append(pending.([]int), flatpack)
	workbenchPending.Store(p, list)
	s.schedule(workbenchFlatpackTicks, func() {
		s.deliverFlatpacks(p, 1)
	})
}

// flatpackOf returns the flatpack item id for a buildable key.
func flatpackOf(buildableKey string) (int, bool) {
	for _, category := range workbenchDoc.Categories {
		for _, pair := range category.Flatpacks {
			if pair.Buildable == buildableKey {
				return pair.ItemID, true
			}
		}
	}
	return 0, false
}

// flatpackBuildable returns the buildable key for a flatpack
// item id.
func flatpackBuildable(itemID int) (string, bool) {
	for _, category := range workbenchDoc.Categories {
		for _, pair := range category.Flatpacks {
			if pair.ItemID == itemID {
				return pair.Buildable, true
			}
		}
	}
	return "", false
}

// deliverFlatpacks hands over pending flatpacks
// (Workbench.Construction.js:105-109).
func (s *shared) deliverFlatpacks(p *game.Player, count int) {
	raw, ok := workbenchPending.Load(p)
	if !ok {
		return
	}
	queue := raw.([]int)
	if count > len(queue) {
		count = len(queue)
	}
	inv := p.Inventory()
	for _, itemID := range queue[:count] {
		inv.Adds(itemID, 1)
	}
	inv.RefreshItems()
	queue = queue[count:]
	if len(queue) == 0 {
		workbenchPending.Delete(p)
	} else {
		workbenchPending.Store(p, queue)
	}
}

// workbenchInterfaceClick handles the category and furniture
// interfaces (Workbench.Construction.js:189-207).
func (s *shared) workbenchInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	if ev == nil || ev.Player == nil || !ev.HasGroupID {
		return
	}
	raw, ok := workbenchSessions.Load(ev.Player)
	if !ok {
		return
	}
	bench := raw.(*workbenchSession)
	p := ev.Player
	categoryIface := s.ifaceID("poh_furniture_creation_menu")
	furnitureIface := s.ifaceID("poh_furniture_creation")
	if ev.GroupID == categoryIface && ev.HasChildID && ev.ChildID == 2 {
		ev.Handled = true
		slot := ev.Slot
		if slot == 0 {
			slot = ev.Action
		}
		s.openWorkbenchCategory(p, bench, slot/3)
		return
	}
	if ev.GroupID == furnitureIface && ev.HasChildID && ev.ChildID == 2 && bench.choices != nil {
		index := ev.Action - 1
		if index < 0 || index >= len(bench.choices) {
			return
		}
		ev.Handled = true
		b := bench.choices[index]
		workbenchSessions.Delete(p)
		p.CloseInterruptibleInterfaces()
		s.makeFlatpack(p, bench, b)
	}
}

// installFlatpack installs a flatpack on a hotspot
// (Workbench.Construction.js:210-240). The hotspot is found
// through the save (a room whose hotspot list holds the
// clicked hotspot and has nothing built there); an upgrade
// tier may go straight onto its previous tier.
func (s *shared) installFlatpack(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	key, ok := flatpackBuildable(ev.ItemID)
	if !ok {
		return false
	}
	house := houseFor(ev.Player)
	if house == nil {
		return false
	}
	p := ev.Player
	ev.Handled = true
	if !isBuildingMode(p) {
		p.SendMessage("You must be in building mode to try installing furniture.")
		return true
	}
	b := s.tables.BuildableByKey[key]
	if b == nil {
		return true
	}
	hotspot, room, pos := s.hotspotRoomFor(p, house, ev.ObjectID)
	if hotspot == nil || room == nil {
		p.SendMessage("You can't place that there.")
		return true
	}
	choices := hotspot.Buildables
	found := false
	for _, c := range choices {
		if c == key {
			found = true
			break
		}
	}
	if !found {
		p.SendMessage("You can't place that there.")
		return true
	}
	existing := room.Furniture(hotspot.Key)
	previous := ""
	for _, m := range b.Materials {
		if _, ok := s.tables.BuildableByKey[m.Source]; ok {
			previous = m.Source
			break
		}
	}
	if existing != "" && existing != previous {
		p.SendMessage("This furniture cannot be upgraded. Remove the previous furniture if you wish to install a flatpack here.")
		return true
	}
	if skillLevel(p, game.SkillConstruction) < b.Level {
		p.SendMessage(fmt.Sprintf("You need Construction level %d to build that.", b.Level))
		return true
	}
	if !s.hasHammer(p) {
		p.SendMessage("You need a hammer in order to install flatpack furniture.")
		return true
	}
	p.Inventory().Delete(ev.ItemID, 1)
	p.Inventory().RefreshItems()
	p.PerformAnimation(s.seqID("human_poh_build"), 0)
	room.SetFurniture(hotspot.Key, key)
	_ = pos
	return true
}

// hotspotRoomFor finds the room cell for an install target:
// an empty hotspot loc (a room whose hotspot list holds the
// clicked hotspot and has nothing built there), or a built
// piece's loc (its own room, for the upgrade path).
func (s *shared) hotspotRoomFor(p *game.Player, house *House, objectID int) (*Hotspot, *RoomSave, RoomPosition) {
	if hotspot := s.tables.HotspotByObjectID[objectID]; hotspot != nil {
		for floor := 0; floor < 3; floor++ {
			for x := 0; x < 8; x++ {
				for y := 0; y < 8; y++ {
					room := house.RoomAt(floor, x, y)
					if room == nil {
						continue
					}
					roomDef := s.tables.RoomByKey[room.Key()]
					if roomDef == nil {
						continue
					}
					for _, key := range roomDef.Hotspots {
						if key == hotspot.Key && room.Furniture(key) == "" {
							return hotspot, room, RoomPosition{Floor: floor, X: x, Y: y}
						}
					}
				}
			}
		}
		return hotspot, nil, RoomPosition{}
	}
	_, pos, room, b, hotspotKey := s.findFurniture(p, objectID)
	if b == nil || room == nil {
		return nil, nil, RoomPosition{}
	}
	return s.tables.HotspotByKey[hotspotKey], room, pos
}

// closeWorkbench forgets an open bench on interface close
// (Workbench.Construction.js:242-244).
func (s *shared) closeWorkbench(payload any) {
	if m, ok := payload.(map[string]any); ok {
		if p, ok := m["player"].(*game.Player); ok {
			workbenchSessions.Delete(p)
		}
	}
}

// deliverOnLogout hands over pending flatpacks at logout
// (Workbench.Construction.js:111-114).
func (s *shared) deliverOnLogout(ev *plugins.PlayerLogoutEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	s.deliverFlatpacks(ev.Player, 1<<30)
}

// registerWorkbench wires the workbench
// (Workbench.Construction.js attachWorkbench:246-251).
func (s *shared) registerWorkbench(api *plugins.Api) {
	api.OnObjectInteractionNamed("Workbench", map[string]plugins.ObjectInteractionHandler{
		"Work-at": func(ev *plugins.ObjectInteractionEvent) bool { return s.workAtBench(ev) },
	})
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.workbenchInterfaceClick(ev)
	})
	api.OnCustomEvent("interface:close", func(payload any) {
		s.closeWorkbench(payload)
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if s.installFlatpack(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
		s.deliverOnLogout(ev)
	})
}
