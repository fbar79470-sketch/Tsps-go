package farming

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tithe is the Go port of Tithe.Farming.js (242 lines): the
// Tithe Farm minigame in Hosidius — a private area over the
// field, per-player plots, the seed table, the fruit sacks,
// Farmer Gricoller and Bologa.

// Tithe object ids (cache-probed; TS ObjectIdentifiers):
// the empty patch, the three seedling bases (one per crop:
// Golovanova 27384, Bologano 27395, Logavano 27406), the
// seed table, the two sacks and the farm door.
const (
	tithePatchLoc     = 27383
	titheSeedTable    = 27430
	titheSackEmpty    = 27431
	titheSackFull     = 27432
	titheFarmDoor     = 27445
	titheBologaCost   = 75000
	titheMaxPoints    = 16000
	titheVarbitPoints = 4893
	titheVarbitScore  = 4900
	titheVarbitCrop   = 4901
	titheVarbitInFarm = 4909
)

// titheCrop is one Tithe crop (Tithe CROPS): name, level,
// harvest XP (whole XP) and the seedling object base.
type titheCrop struct {
	name     string
	level    int
	xp       int
	seedling int
}

// titheCrops is the Tithe crop table (Tithe CROPS).
var titheCrops = []titheCrop{
	{"Golovanova", 34, 6, 27384},
	{"Bologano", 54, 14, 27395},
	{"Logavano", 74, 23, 27406},
}

// tithePlot is one Tithe plot (Tithe plots): its base
// scenery row, its plant (nil when empty) and its current
// world object.
type tithePlot struct {
	base   Scenery
	plant  map[string]any
	object *game.GameObject
}

// titheState is one player's Tithe Farm game (Tithe GAMES):
// the private area and its plots.
type titheState struct {
	area  *game.PrivateArea
	plots map[string]*tithePlot
}

// titheScore returns the player's Tithe score state
// (Tithe scoreFor): {points, score}, in the farm map.
func (s *shared) titheScore(p *game.Player) map[string]any {
	farm := s.farmFor(p)
	if score, ok := farm["tithe"].(map[string]any); ok {
		return score
	}
	score := map[string]any{"points": 0, "score": 0}
	farm["tithe"] = score
	return score
}

// titheInField reports whether the player is in the Tithe
// field (Tithe inField).
func titheInField(p *game.Player) bool {
	if p == nil {
		return false
	}
	loc := p.Location()
	return loc.X > 1805 && loc.X <= 1840 && loc.Y >= 3485 && loc.Y <= 3518 && loc.Z == 0
}

// titheSync sends the Tithe points/score varbits (Tithe
// sync).
func (s *shared) titheSync(p *game.Player) {
	score := s.titheScore(p)
	sendVarbit(p, titheVarbitPoints, stInt(score, "points"))
	sendVarbit(p, titheVarbitScore, stInt(score, "score"))
}

// titheShowOverlay shows the Tithe strip overlay (Tithe
// showOverlay): the crop varbit (0 when no seeds/fruit)
// and the hosidius_strip_farming sub-interface.
func (s *shared) titheShowOverlay(p *game.Player) {
	crop := -1
	for i, c := range titheCrops {
		if p.Inventory().Contains(s.tables.ItemID(c.name+" seed")) || p.Inventory().Contains(s.tables.ItemID(c.name+" fruit")) {
			crop = i
			break
		}
	}
	sendVarbit(p, titheVarbitCrop, crop+1)
	if sender, ok := p.Session.(interfaceSender); ok {
		overlay := s.tables.ComponentID("toplevel_osrs_stretch:overlay_hud")
		strip := s.tables.InterfaceID("hosidius_strip_farming")
		if overlay >= 0 && strip >= 0 {
			sender.SendSubInterface(overlay, strip, 1)
		}
	}
}

// titheCloseOverlay closes the Tithe strip overlay (Tithe
// closeOverlay).
func (s *shared) titheCloseOverlay(p *game.Player) {
	if sender, ok := p.Session.(interfaceSender); ok {
		strip := s.tables.InterfaceID("hosidius_strip_farming")
		overlay := s.tables.ComponentID("toplevel_osrs_stretch:overlay_hud")
		if strip >= 0 && overlay >= 0 && sender.IsSubInterfaceOpen(strip) {
			sender.CloseSubInterface(overlay)
		}
	}
}

// titheEnter starts a Tithe game (Tithe enter): a new
// private area over the field, one plot per Tithe patch
// scenery row, the entered event, the in-farm varbit and
// the overlay.
func (s *shared) titheEnter(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	if current := p.Area(); current != nil {
		// Area.Enter leaves the previous area itself.
		_ = current
	}
	area := game.NewPrivateArea([]game.Boundary{game.NewBoundary(1805, 1840, 3485, 3518, 0)})
	area.Area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.titheProcess(actor.AsPlayer())
		}
	}
	prevLeave := area.Area.PostLeaveHook
	area.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if !logout && actor != nil && actor.IsPlayer() {
			if player := actor.AsPlayer(); player != nil {
				if state, ok := s.tithe[player]; ok && state != nil && state.area == area {
					s.titheLeave(player)
				}
			}
		}
		if prevLeave != nil {
			prevLeave(actor, logout)
		}
	}
	area.Enter(p)
	plots := map[string]*tithePlot{}
	for _, row := range s.tables.Scenery {
		if row.LocID == tithePatchLoc && row.Y >= 3485 {
			plots[fmt.Sprintf("%d:%d", row.X, row.Y)] = &tithePlot{base: row}
		}
	}
	if s.tithe == nil {
		s.tithe = map[*game.Player]*titheState{}
	}
	s.tithe[p] = &titheState{area: area, plots: plots}
	s.ask("tithe-farm:entered", map[string]any{"player": p})
	sendVarbit(p, titheVarbitInFarm, 1)
	s.titheSync(p)
	s.titheShowOverlay(p)
}

// titheRedraw re-renders one plot's object (Tithe redraw):
// the empty patch, or the seedling base + (stage 3 ? 9 :
// stage*3 + (dead ? 2 : watered ? 1 : 0)).
func (s *shared) titheRedraw(p *game.Player, plot *tithePlot) {
	if p == nil || plot == nil {
		return
	}
	state, ok := s.tithe[p]
	if !ok || state == nil || state.area == nil {
		return
	}
	id := tithePatchLoc
	if plant := plot.plant; plant != nil {
		crop := stInt(plant, "crop")
		stage := stInt(plant, "stage")
		if crop < 0 || crop >= len(titheCrops) {
			return
		}
		if stage == 3 {
			id = titheCrops[crop].seedling + 9
		} else if stBool(plant, "dead") {
			id = titheCrops[crop].seedling + stage*3 + 2
		} else if stBool(plant, "watered") {
			id = titheCrops[crop].seedling + stage*3 + 1
		} else {
			id = titheCrops[crop].seedling + stage*3
		}
	}
	if plot.object != nil && plot.object.ID() == id {
		return
	}
	manager := s.api.GetObjectManager()
	if plot.object != nil {
		if manager != nil {
			manager.Deregister(plot.object, false)
		}
		state.area.DetachObject(plot.object)
		plot.object = nil
	}
	base := plot.base
	// The plot object is owned by the player: a private-area
	// object is never indexed in the registry's tile map
	// (mapAdd skips area objects), so without an owner the
	// click lookup (Find) can never return it — the water /
	// harvest clicks on the rendered variant would miss
	// silently. TS puts instanced objects in the owner map
	// (MapObjects.ownerObjects); SetOwner does the same here,
	// and titheLogout deregisters them on exit so a re-entry
	// never finds a stale object first.
	obj := game.NewGameObject(id, game.Location{X: base.X, Y: base.Y, Z: base.Z}, base.Type, base.Face, state.area).SetOwner(p)
	plot.object = obj
	if manager != nil {
		manager.Register(obj, true)
	}
}

// titheLogin enters the Tithe game when the player logs in
// inside the field (Tithe titheLogin).
func (s *shared) titheLogin(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	if titheInField(p) {
		s.titheEnter(p)
	}
}

// titheLogout ends the Tithe game on logout (Tithe
// titheLogout): the overlay closes and the area is left
// (logout) or destroyed.
func (s *shared) titheLogout(p *game.Player) {
	if p == nil {
		return
	}
	state, ok := s.tithe[p]
	if !ok || state == nil {
		return
	}
	delete(s.tithe, p)
	s.titheCloseOverlay(p)
	// Deregister the plot objects: they are owned by the
	// player (see titheRedraw), so they live in the owner
	// map — leaving them there after the area is destroyed
	// would let a re-entry's clicks find a stale object
	// first. (DiscardPlayer covers the logout path; this
	// covers leaving the field while still in the world.)
	if manager := s.api.GetObjectManager(); manager != nil {
		for _, plot := range state.plots {
			if plot != nil && plot.object != nil {
				manager.Deregister(plot.object, false)
				plot.object = nil
			}
		}
	}
	if state.area != nil {
		if p.Area() == state.area.Area {
			state.area.Area.Leave(p, true)
		} else {
			state.area.Destroy()
		}
	}
}

// titheLeave leaves the Tithe game (Tithe leave): the game
// ends and every Tithe seed, fruit and fertiliser is
// removed, and the score resets.
func (s *shared) titheLeave(p *game.Player) {
	if p == nil {
		return
	}
	s.titheLogout(p)
	inv := p.Inventory()
	for _, crop := range titheCrops {
		for _, suffix := range []string{" seed", " fruit"} {
			id := s.tables.ItemID(crop.name + suffix)
			if id >= 0 {
				inv.DeleteNumber(id, inv.GetAmount(id))
			}
		}
	}
	fert := s.tables.ItemID("Gricoller's fertiliser")
	if fert >= 0 {
		inv.DeleteNumber(fert, inv.GetAmount(fert))
	}
	s.titheScore(p)["score"] = 0
	s.titheSync(p)
}

// titheProcess advances one player's Tithe game (Tithe
// titheProcess): leaving the field ends the game, otherwise
// every plant advances and redraws.
func (s *shared) titheProcess(p *game.Player) {
	if p == nil {
		return
	}
	state, ok := s.tithe[p]
	if !ok || state == nil {
		return
	}
	if !titheInField(p) || p.Area() != state.area.Area {
		s.titheLeave(p)
		return
	}
	now := s.now()
	for _, plot := range state.plots {
		if plot.plant != nil {
			advanceTithe(plot.plant, now)
			s.titheRedraw(p, plot)
		}
	}
}

// titheObject handles Tithe object clicks (Tithe
// titheObject): the farm door, the seed table, the fruit
// sacks, and the plots.
func (s *shared) titheObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	id := event.ObjectID
	if id == titheFarmDoor {
		event.Handled = true
		if titheInField(p) {
			s.choose(p, []choiceEntry{
				{"Leave and discard this batch", func() {
					if !p.Location().IsWithinDistance(event.Location, 3) {
						return
					}
					s.titheLeave(p)
					game.MovePlayerTo(p, game.Location{X: 1804, Y: 3501, Z: 0})
				}},
				{"Stay", func() {}},
			}, "")
		} else if p.Skills().MaxLevel(game.SkillFarming) < 34 || p.Skills().CurrentLevel(game.SkillFarming) < 34 {
			p.SendMessage("You need level 34 Farming to enter.")
		} else if !s.titheHasSeed(p) {
			p.SendMessage("Take some seeds from the table first.")
		} else {
			s.titheEnter(p)
			game.MovePlayerTo(p, game.Location{X: 1806, Y: 3501, Z: 0})
			if !p.Inventory().Contains(s.tables.ItemID("Gricoller's fertiliser")) {
				s.give(p, s.tables.ItemID("Gricoller's fertiliser"), 1)
			}
		}
		return
	}
	if id == titheSeedTable {
		event.Handled = true
		entries := make([]choiceEntry, 0, len(titheCrops))
		for i, crop := range titheCrops {
			crop := crop
			_ = i
			entries = append(entries, choiceEntry{
				text: fmt.Sprintf("%s seeds (level %d)", crop.name, crop.level),
				action: func() {
					if !p.Location().IsWithinDistance(event.Location, 4) {
						return
					}
					if p.Skills().CurrentLevel(game.SkillFarming) < crop.level {
						p.SendMessage(fmt.Sprintf("You need level %d Farming.", crop.level))
						return
					}
					if s.titheHasOtherSeed(p, crop.name) {
						p.SendMessage("You can only use one type of seed at a time.")
						return
					}
					amounts := []choiceEntry{}
					for _, amount := range []int{100, 1000, 10000} {
						amount := amount
						amounts = append(amounts, choiceEntry{
							text: fmt.Sprintf("Take %d", amount),
							action: func() {
								if !p.Location().IsWithinDistance(event.Location, 4) {
									return
								}
								if p.Skills().CurrentLevel(game.SkillFarming) < crop.level {
									p.SendMessage(fmt.Sprintf("You need level %d Farming.", crop.level))
									return
								}
								if s.titheHasOtherSeed(p, crop.name) {
									p.SendMessage("You can only use one type of seed at a time.")
									return
								}
								held := p.Inventory().GetAmount(s.tables.ItemID(crop.name + " seed"))
								count := minInt(amount, 10000-held)
								if count > 0 {
									s.give(p, s.tables.ItemID(crop.name+" seed"), count)
								}
							},
						})
					}
					s.choose(p, amounts, "")
				},
			})
		}
		s.choose(p, entries, "")
		return
	}
	state, ok := s.tithe[p]
	if !ok || state == nil {
		return
	}
	if id == titheSackEmpty || id == titheSackFull {
		event.Handled = true
		var crop *titheCrop
		for i := range titheCrops {
			if p.Inventory().Contains(s.tables.ItemID(titheCrops[i].name + " fruit")) {
				crop = &titheCrops[i]
				break
			}
		}
		if crop == nil {
			p.SendMessage("You have no fruit to deposit.")
			return
		}
		score := s.titheScore(p)
		fruit := s.tables.ItemID(crop.name + " fruit")
		count, newScore, xp, bonus, points := titheDeposit(stInt(score, "score"), p.Inventory().GetAmount(fruit), crop.xp)
		p.Inventory().DeleteNumber(fruit, count)
		score["score"] = newScore
		award := map[string]any{"player": p, "minigame": "tithe-farm", "points": points}
		s.ask("minigame:points", award)
		awarded := 0
		if v, ok := award["points"].(int); ok {
			awarded = v
		}
		pointsBefore := stInt(score, "points")
		pointsTotal := pointsBefore + awarded
		if pointsTotal > titheMaxPoints {
			pointsTotal = titheMaxPoints
		}
		score["points"] = pointsTotal
		// Phase 244: lifetime record — only the capped
		// amount actually credited counts; outfit
		// refunds count nothing.
		if credited := pointsTotal - pointsBefore; credited > 0 {
			score["pointsEarned"] = stInt(score, "pointsEarned") + credited
		}
		if count > 0 {
			score["fruitDeposited"] = stInt(score, "fruitDeposited") + count
		}
		s.award(p, xp*10, nil)
		p.Skills().AddExperience(game.SkillFarming, bonus)
		s.titheSync(p)
		p.SendMessage(fmt.Sprintf("You have %d fruit in the sack and %d reward points.", stInt(score, "score"), stInt(score, "points")))
		return
	}
	plot, ok := state.plots[fmt.Sprintf("%d:%d", event.Location.X, event.Location.Y)]
	if !ok || plot == nil {
		return
	}
	event.Handled = true
	s.titheProcess(p)
	plant := plot.plant
	if plant == nil {
		return
	}
	if stBool(plant, "dead") {
		if s.requireTool(p, "Spade") {
			plot.plant = nil
			p.PerformAnimation(animDig, 0)
		}
	} else if stInt(plant, "stage") == 3 {
		crop := titheCrops[stInt(plant, "crop")]
		if s.give(p, s.tables.ItemID(crop.name+" fruit"), 1) {
			s.award(p, crop.xp*10, nil)
			s.ask("farming:success", map[string]any{"player": p, "petBase": 7494389})
			p.PerformAnimation(animPickLow, 0)
			plot.plant = nil
		}
	} else if !stBool(plant, "watered") && s.water(p, -1, -1) {
		plant["watered"] = true
	}
	s.titheRedraw(p, plot)
}

// titheHasSeed reports whether the player holds any Tithe
// seed.
func (s *shared) titheHasSeed(p *game.Player) bool {
	for _, crop := range titheCrops {
		if p.Inventory().Contains(s.tables.ItemID(crop.name + " seed")) {
			return true
		}
	}
	return false
}

// titheHasOtherSeed reports whether the player holds a Tithe
// seed or fruit of another crop than `name`.
func (s *shared) titheHasOtherSeed(p *game.Player, name string) bool {
	for _, crop := range titheCrops {
		if crop.name == name {
			continue
		}
		if p.Inventory().Contains(s.tables.ItemID(crop.name+" seed")) || p.Inventory().Contains(s.tables.ItemID(crop.name+" fruit")) {
			return true
		}
	}
	return false
}

// titheItem handles item-on-plot uses (Tithe titheItem):
// planting seeds, digging up with a spade, fertilising,
// and watering.
func (s *shared) titheItem(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	state, ok := s.tithe[p]
	if !ok || state == nil {
		return
	}
	plot, ok := state.plots[fmt.Sprintf("%d:%d", event.Location.X, event.Location.Y)]
	if !ok || plot == nil {
		return
	}
	event.Handled = true
	id := event.ItemID
	if p.Inventory().ForSlot(event.ItemSlot).ID() != id {
		return
	}
	s.titheProcess(p)
	cropIndex := -1
	for i, crop := range titheCrops {
		if id == s.tables.ItemID(crop.name+" seed") {
			cropIndex = i
		}
	}
	if cropIndex >= 0 && plot.plant == nil {
		crop := titheCrops[cropIndex]
		if p.Skills().CurrentLevel(game.SkillFarming) < crop.level || !s.requireTool(p, "Seed dibber") {
			return
		}
		p.Inventory().DeleteNumber(id, 1)
		plot.plant = map[string]any{"crop": cropIndex, "stage": 0, "watered": false, "dead": false, "fertilized": false, "nextAt": s.now() + 60000}
		sendVarbit(p, titheVarbitCrop, cropIndex+1)
		p.PerformAnimation(animPlant, 0)
		if crop.name == "Logavano" {
			s.ask("diary:task", map[string]any{"player": p, "diary": "kourend", "task": "plant-some-logavano-seeds-at-the-tithe-farm"})
		}
	} else if plot.plant != nil && id == s.tables.ItemID("Spade") {
		plot.plant = nil
		p.PerformAnimation(animDig, 0)
	} else if plot.plant != nil && !stBool(plot.plant, "dead") && stInt(plot.plant, "stage") < 3 {
		if id == s.tables.ItemID("Gricoller's fertiliser") && !stBool(plot.plant, "fertilized") {
			plot.plant["fertilized"] = true
			remaining := stInt64(plot.plant, "nextAt") - s.now()
			if remaining < 0 {
				remaining = 0
			}
			plot.plant["nextAt"] = s.now() + remaining/2
			p.PerformAnimation(animCompost, 0)
		} else if isWateringCanName(s.itemName(id)) && !stBool(plot.plant, "watered") && s.water(p, id, event.ItemSlot) {
			plot.plant["watered"] = true
		}
	}
	s.titheRedraw(p, plot)
}

// titheItemOnNpc handles item-on-Gricoller: returning a
// Tithe outfit piece for 80% of its points (Tithe
// titheItemOnNpc).
func (s *shared) titheItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Target == nil || !s.tablesOK() {
		return
	}
	if event.DefinitionName != "Farmer Gricoller" {
		return
	}
	reward := s.rewardsOutfitRefund(event.ItemID)
	if reward == nil {
		return
	}
	event.Handled = true
	p := event.Player
	refund := reward.cost * 4 / 5
	item := p.Inventory().ForSlot(event.Slot)
	score := s.titheScore(p)
	pointsBefore := stInt(score, "points")
	if item.ID() != event.ItemID || len(item.Meta()) > 0 {
		return
	}
	s.choose(p, []choiceEntry{
		{fmt.Sprintf("Return %s for %d points", reward.name, refund), func() {
			if playerBusy(p) || stInt(s.titheScore(p), "points") != pointsBefore ||
				!p.Location().IsWithinDistance(event.Target.Location(), 5) ||
				p.Inventory().ForSlot(event.Slot).ID() != event.ItemID {
				return
			}
			if stInt(score, "points")+refund > titheMaxPoints {
				p.SendMessage("Spend some reward points first.")
				return
			}
			p.Inventory().DeleteAtSlot(event.Slot, 1, true)
			score["points"] = stInt(score, "points") + refund
			s.titheSync(p)
			s.ask("persistence:save", map[string]any{"player": p, "reason": "tithe-outfit-refund"})
		}},
		{"Keep the item", func() {}},
	}, "")
}

// titheNpc handles NPC clicks for Bologa and Farmer
// Gricoller (Tithe titheNpc).
func (s *shared) titheNpc(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	if event.DefinitionName == "Bologa" {
		event.Handled = true
		score := s.titheScore(p)
		if stBool(score, "bologa") {
			p.SendMessage("You may buy my blessings from Farmer Gricoller.")
			return
		}
		s.choose(p, []choiceEntry{
			{"Unlock grape blessings (75,000 coins)", func() {
				if stBool(score, "bologa") || !p.Location().IsWithinDistance(event.NPC.Location(), 5) {
					return
				}
				if p.Skills().CurrentLevel(game.SkillPrayer) < 50 {
					p.SendMessage("You need level 50 Prayer.")
					return
				}
				if problem := s.bologaOutfitProblem(p); problem != "" {
					p.SendMessage(problem)
					return
				}
				if p.Inventory().GetAmount(game.CoinsItemID) < titheBologaCost {
					p.SendMessage("You need 75,000 coins.")
					return
				}
				p.Inventory().DeleteNumber(game.CoinsItemID, titheBologaCost)
				score["bologa"] = true
				p.SendMessage("You can now purchase grape blessings from Gricoller.")
				s.ask("persistence:save", map[string]any{"player": p, "reason": "bologa-unlock"})
			}},
		}, "")
		return
	}
	if event.DefinitionName != "Farmer Gricoller" {
		return
	}
	event.Handled = true
	s.openRewards(p, event)
}

// titheButton handles Tithe shop button clicks (Rewards
// omnishop buttons on interface 819).
func (s *shared) titheButton(event *plugins.ButtonClickEvent) {
	s.rewardsButton(event)
}

// titheWidgetAction handles Tithe shop widget actions.
func (s *shared) titheWidgetAction(event *plugins.InterfaceActionClickEvent) {
	s.rewardsWidgetAction(event)
}

// titheCanShop is the can-shop gate for the Tithe shop
// (Rewards canShop).
func (s *shared) titheCanShop(event *plugins.CanShopEvent) {
	s.rewardsCanShop(event)
}

// registerTithe wires the Tithe area hooks (there are none
// beyond the shared register: the area is created per game).
func (s *shared) registerTithe() {}
