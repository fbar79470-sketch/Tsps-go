package smalls

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// LightSources + OilLights + Darkness (Phase 113).
// Item ids from ItemIdentifiers.ts.

const tinderboxID = 590

type lightRow struct {
	lit     int
	level   int
	message string
}

// lights: unlit id -> lit form (LightSources build()).
var lights = map[int]lightRow{
	596:  {lit: 594, level: 1, message: "You light your torch."}, // torch
	36:   {lit: 33, level: 1},                                    // candle
	4529: {lit: 4531, level: 4},                                  // white candle lantern
	4532: {lit: 4534, level: 4},                                  // black candle lantern
	7051: {lit: 7053, level: 33},                                 // bug lantern
	9064: {lit: 9065, level: 49},                                 // emerald lantern
}

// candleRecipes: candle id -> lantern id + Firemaking level.
var candleRecipes = map[int]lightRow{
	36: {lit: 4529, level: 1}, // candle -> white lantern
	38: {lit: 4532, level: 1}, // black candle -> black lantern
	33: {lit: 4531, level: 4}, // lit candle -> lit white
	32: {lit: 4534, level: 4}, // lit black -> lit black
}

const emptyCandleLanternID = 4527

func (s *shared) applyLight(p *game.Player, slot int, row lightRow) {
	if skillLevel(p, game.SkillFiremaking) < row.level {
		p.SendMessage("You need " + itoa(row.level) + " Firemaking to light this.")
		return
	}
	if setSlotID(p, slot, row.lit) && row.message != "" {
		p.SendMessage(row.message)
	}
}

// lightWithTinderbox handles tinderbox-on-light and the
// candle-into-empty-lantern assembly (LightSources).
func (s *shared) lightWithTinderbox(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	p := e.Player
	// Candle into empty candle lantern, either direction.
	if e.UsedItemID == emptyCandleLanternID || e.UsedWithItemID == emptyCandleLanternID {
		lanternFirst := e.UsedItemID == emptyCandleLanternID
		candleID, candleSlot, lanternSlot := e.UsedWithItemID, e.UsedWithItemSlot, e.UsedItemSlot
		if !lanternFirst {
			candleID, candleSlot, lanternSlot = e.UsedItemID, e.UsedItemSlot, e.UsedWithItemSlot
		}
		if recipe, ok := candleRecipes[candleID]; ok && candleSlot != lanternSlot {
			e.Handled = true
			inv := p.Inventory()
			if inv == nil || candleSlot < 0 || candleSlot >= len(inv.Items()) ||
				inv.Items()[candleSlot].ID() != candleID {
				return
			}
			candle := inv.Items()[candleSlot]
			if candle.IsPresetItem() || candle.IsUntradeable() || candle.IsUnbankable() {
				p.SendMessage("You cannot use that candle to make a lantern.")
				return
			}
			if skillLevel(p, game.SkillFiremaking) < recipe.level {
				p.SendMessage("You need " + itoa(recipe.level) + " Firemaking to do this.")
				return
			}
			inv.DeleteAtSlot(candleSlot, 1, false)
			setSlotID(p, lanternSlot, recipe.lit)
			return
		}
	}
	if e.UsedItemID != tinderboxID && e.UsedWithItemID != tinderboxID {
		return
	}
	id, slot := e.UsedWithItemID, e.UsedWithItemSlot
	if e.UsedWithItemID == tinderboxID {
		id, slot = e.UsedItemID, e.UsedItemSlot
	}
	if row, ok := lights[id]; ok {
		e.Handled = true
		if p.Inventory() != nil && p.Inventory().GetAmount(tinderboxID) > 0 {
			s.applyLight(p, slot, row)
		}
		return
	}
	// OilLights families share the tinderbox route.
	s.oilLight(e, id, slot)
}

// lightTorchOnObject: unlit torch on a fire/range (not oven).
func (s *shared) lightTorchOnObject(e *plugins.ItemOnObjectEvent) {
	if e == nil || e.Player == nil || e.Handled || e.ItemID != 596 {
		return
	}
	name := ""
	if s.api != nil {
		if def := s.api.ObjectDefinition(e.ObjectID, e.Player); def != nil {
			name = strings.ToLower(def.Name())
		}
	}
	if name == "" || strings.Contains(name, "oven") {
		return
	}
	if !strings.Contains(name, "fire") && !strings.Contains(name, "range") &&
		!strings.Contains(name, "stove") {
		return
	}
	e.Handled = true
	s.applyLight(e.Player, e.ItemSlot, lights[596])
}

func extinguishTo(p *game.Player, slot, id int) bool {
	return setSlotID(p, slot, id)
}

// ---- OilLights ----

type oilFamily struct{ empty, filled, lit, level int }

var oilFamilies = []oilFamily{
	{empty: 4525, filled: 4522, lit: 4524, level: 12}, // oil lamp
	{empty: 4535, filled: 4537, lit: 4539, level: 26}, // oil lantern
	{empty: 4546, filled: 4548, lit: 4550, level: 49}, // bullseye
	{empty: 4700, filled: 4701, lit: 4702, level: 49}, // sapphire
}

func oilByFilled(id int) *oilFamily {
	for i := range oilFamilies {
		if oilFamilies[i].filled == id {
			return &oilFamilies[i]
		}
	}
	return nil
}
func oilByEmpty(id int) *oilFamily {
	for i := range oilFamilies {
		if oilFamilies[i].empty == id {
			return &oilFamilies[i]
		}
	}
	return nil
}
func oilByLit(id int) *oilFamily {
	for i := range oilFamilies {
		if oilFamilies[i].lit == id {
			return &oilFamilies[i]
		}
	}
	return nil
}

func (s *shared) oilLight(e *plugins.PluginItemOnItemEvent, id, slot int) {
	p := e.Player
	if fam := oilByFilled(id); fam != nil {
		e.Handled = true
		if skillLevel(p, game.SkillFiremaking) < fam.level {
			p.SendMessage("You need " + itoa(fam.level) + " Firemaking to light this.")
			return
		}
		if setSlotID(p, slot, fam.lit) {
			p.PerformAnimation(733, 0)
			s.emitEvent("oil-lights:lit", map[string]any{"player": p, "itemId": fam.lit})
		}
		return
	}
	if oilByEmpty(id) != nil {
		e.Handled = true
		p.SendMessage("You need to fill the lantern with lamp oil first.")
	}
}

const (
	oilAttribute      = "oil-lights:distilled-oil"
	rimmingtonStill   = "2937,3210,0"
	rimmingtonOilVarb = 281
	repellentState    = rimmingtonStill + ":repellent"
	swampTarID        = 1939
	impRepellentID    = 11262
	butterflyJarID    = 10012
	implingJarID      = 11260
	sapphireID        = 1607
	lanternLensID     = 4542
	bullseyeUnfID     = 4544
	sapphireLanternID = 4700
	sapphireFilledID  = 4701
	bullseyeEmptyID   = 4546
	bullseyeFilledID  = 4548
)

func (s *shared) syncOil(p *game.Player) {
	v := 0
	if p != nil && p.GetAttribute(oilAttribute) == rimmingtonStill {
		v = 1
	}
	sendVarbit(p, rimmingtonOilVarb, v)
}

// oilFuel: swamp tar / empty lantern / imp repellent /
// butterfly jar on a lamp oil still (OilLights fuel()).
func (s *shared) oilFuel(e *plugins.ItemOnObjectEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	p := e.Player
	name := ""
	if s.api != nil {
		if def := s.api.ObjectDefinition(e.ObjectID, p); def != nil {
			name = def.Name()
		}
	}
	if name != "Lamp oil still" && name != "Lamp still" {
		return
	}
	fam := oilByEmpty(e.ItemID)
	isRepellent := e.ItemID == impRepellentID
	isJar := e.ItemID == butterflyJarID
	if e.ItemID != swampTarID && fam == nil && !isRepellent && !isJar {
		return
	}
	loc := e.Location
	still := itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
	if (isRepellent || isJar) && still != rimmingtonStill {
		return
	}
	e.Handled = true
	inv := p.Inventory()
	if inv == nil {
		return
	}
	if isRepellent || isJar {
		if e.ItemSlot < 0 || e.ItemSlot >= len(inv.Items()) || inv.Items()[e.ItemSlot].ID() != e.ItemID {
			return
		}
		item := inv.Items()[e.ItemSlot]
		if item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable() {
			p.SendMessage("Preset items cannot be used for this.")
			return
		}
		if isRepellent {
			if v := p.GetAttribute(oilAttribute); v != nil && v != 0 && v != "" {
				p.SendMessage("The still already contains something.")
				return
			}
			inv.DeleteAtSlot(e.ItemSlot, 1, true)
			p.SetAttribute(oilAttribute, repellentState)
			return
		}
		if p.GetAttribute(oilAttribute) != repellentState {
			p.SendMessage("Use imp repellent on the still first.")
			return
		}
		setSlotID(p, e.ItemSlot, implingJarID)
		p.SetAttribute(oilAttribute, 0)
		return
	}
	if e.ItemID == swampTarID {
		if p.GetAttribute(oilAttribute) == repellentState {
			p.SendMessage("The still already contains something.")
			return
		}
		if p.GetAttribute(oilAttribute) == still {
			p.SendMessage("The still already contains lamp oil.")
			return
		}
		if inv.GetAmount(swampTarID) < 1 {
			return
		}
		inv.DeleteNumber(swampTarID, 1)
		p.SetAttribute(oilAttribute, still)
		s.syncOil(p)
		p.SendMessage("You distil the swamp tar into lamp oil.")
		return
	}
	if p.GetAttribute(oilAttribute) != still {
		p.SendMessage("Use swamp tar on the still to make lamp oil first.")
		return
	}
	slot := findSlot(p, e.ItemID)
	if slot < 0 {
		return
	}
	setSlotID(p, slot, fam.filled)
	p.SetAttribute(oilAttribute, 0)
	s.syncOil(p)
	p.SendMessage("You fill the lantern with lamp oil.")
}

// oilLens: sapphire / lantern lens into bullseye lanterns.
func (s *shared) oilLens(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	p := e.Player
	sapphire := e.UsedItemID == sapphireID || e.UsedWithItemID == sapphireID
	glass := e.UsedItemID == lanternLensID || e.UsedWithItemID == lanternLensID
	if !sapphire && !glass {
		return
	}
	insert := lanternLensID
	if sapphire {
		insert = sapphireID
	}
	id, slot := e.UsedWithItemID, e.UsedWithItemSlot
	if e.UsedWithItemID == insert {
		id, slot = e.UsedItemID, e.UsedItemSlot
	}
	type recipe struct{ from, to, back int }
	var choices []recipe
	if sapphire {
		choices = []recipe{{bullseyeUnfID, sapphireLanternID, 0},
			{bullseyeEmptyID, sapphireLanternID, lanternLensID},
			{bullseyeFilledID, sapphireFilledID, lanternLensID}}
	} else {
		choices = []recipe{{bullseyeUnfID, bullseyeEmptyID, 0},
			{sapphireLanternID, bullseyeEmptyID, sapphireID},
			{sapphireFilledID, bullseyeFilledID, sapphireID}}
	}
	var found *recipe
	for i := range choices {
		if choices[i].from == id {
			found = &choices[i]
		}
	}
	if found == nil {
		return
	}
	e.Handled = true
	level := 49
	if sapphire {
		level = 20
	}
	actual := skillLevel(p, game.SkillCrafting)
	if id != bullseyeUnfID && p.Skills() != nil {
		actual = p.Skills().MaxLevel(game.SkillCrafting)
	}
	if actual < level {
		p.SendMessage("You need " + itoa(level) + " Crafting to fit this lens.")
		return
	}
	if p.Inventory() == nil || p.Inventory().GetAmount(insert) < 1 {
		return
	}
	p.Inventory().DeleteNumber(insert, 1)
	setSlotID(p, slot, found.to)
	if found.back != 0 {
		p.Inventory().Adds(found.back, 1)
	}
}

// ---- Darkness ----

var carriedLightIDs = map[int]bool{
	594: true, 33: true, 32: true, 4531: true, 4534: true,
	4524: true, 4539: true, 4550: true, 4702: true, 9065: true,
}

// equipped-only light ids (Darkness.plugin.js, Phase 116:
// full set, slayertower precedent).
var equippedLightIDs = map[int]bool{
	5013: true, 13137: true, 13138: true, 13139: true, 13140: true,
	20720: true, 20721: true,
	26824: true, 26825: true, 26826: true, 26827: true,
	26828: true, 26829: true, 26830: true, 26831: true,
	26832: true, 26833: true, 26834: true, 26835: true,
	26836: true, 26837: true, 26838: true, 26839: true,
	26840: true, 26841: true, 26842: true, 26843: true,
	26844: true, 26845: true, 26846: true, 26847: true,
	26848: true, 26849: true,
}

func (s *shared) hasLightSource(p *game.Player, excludeSlot int) bool {
	if p == nil {
		return false
	}
	if inv := p.Inventory(); inv != nil {
		for slot, item := range inv.Items() {
			if slot != excludeSlot && carriedLightIDs[item.ID()] {
				return true
			}
		}
	}
	req := map[string]any{"player": p, "skill": "FIREMAKING", "inventory": true, "result": false}
	s.emitEvent("skillcape:has-perk", req)
	if req["result"] == true {
		return true
	}
	if eq := p.Equipment(); eq != nil {
		for _, item := range eq.Items() {
			if carriedLightIDs[item.ID()] || equippedLightIDs[item.ID()] {
				return true
			}
		}
	}
	return false
}

func inDarkness(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= 3136 && loc.X <= 3264 && loc.Y >= 9536 && loc.Y <= 9600
}

const darknessTicksAttr = "darkness:no-light-ticks"

func (s *shared) darknessProcess(p *game.Player) {
	if p == nil {
		return
	}
	if !inDarkness(p.Location()) || s.hasLightSource(p, -1) {
		if p.GetAttribute(darknessTicksAttr) != nil {
			p.SetAttribute(darknessTicksAttr, nil)
		}
		return
	}
	ticks := 1
	if v, ok := p.GetAttribute(darknessTicksAttr).(int); ok {
		ticks = v + 1
	}
	p.SetAttribute(darknessTicksAttr, ticks)
	switch ticks {
	case 15:
		p.SendMessage("You hear tiny insects skittering over the ground...")
	case 30:
		p.SendMessage("Tiny biting insects swarm all over you!")
	}
	if ticks >= 30 {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(1, game.HitMaskRed)})
		}
	}
}

var LightSourcesPlugin = plugins.Plugin{
	Name:        "LightSources",
	Description: "Lets a tinderbox light unlit torches, candles and lanterns at the right Firemaking level, and lets lit torches and mining helmets be put out again.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnItemOnItem(instance.lightWithTinderbox, unnoted())
		api.OnItemOnObject(instance.lightTorchOnObject, unnoted())
		api.OnItemActionNamed("Mining helmet", map[string]plugins.ItemActionHandler{
			"Extinguish": func(e *plugins.PluginItemActionEvent) bool {
				if e.ItemID != 5013 {
					return false
				}
				return extinguishTo(e.Player, e.Slot, 5014)
			},
		}, nil)
		api.OnItemActionNamed("Lit torch", map[string]plugins.ItemActionHandler{
			"Extinguish": func(e *plugins.PluginItemActionEvent) bool {
				if e.ItemID != 594 {
					return false
				}
				if inDarkness(e.Player.Location()) && !instance.hasLightSource(e.Player, e.Slot) {
					return true
				}
				return extinguishTo(e.Player, e.Slot, 596)
			},
		}, nil)
	},
}

var OilLightsPlugin = plugins.Plugin{
	Name:        "OilLights",
	Description: "Handles oil lamps and lanterns: assembling them, distilling lamp oil at the Rimmington still, lighting with a tinderbox and extinguishing them.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.PersistAttribute(oilAttribute)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { instance.syncOil(e.Player) })
		api.OnItemOnItem(instance.oilLens, unnoted())
		api.OnItemOnObject(instance.oilFuel, unnoted())
		extinguish := func(e *plugins.PluginItemActionEvent) bool {
			fam := oilByLit(e.ItemID)
			if fam == nil {
				return false
			}
			return extinguishTo(e.Player, e.Slot, fam.filled)
		}
		for _, name := range []string{"Oil lamp", "Oil lantern", "Bullseye lantern", "Sapphire lantern"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{"Extinguish": extinguish}, nil)
		}
	},
}

var DarknessPlugin = plugins.Plugin{
	Name:        "Darkness",
	Description: "Makes Lumbridge Swamp Caves dark: without a lit light source you are warned, then bitten by insects every tick, and cannot attack.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) { instance.darknessProcess(e.Player) })
		api.OnCanAttack(func(e *plugins.CanAttackEvent) {
			if e == nil || e.Attacker == nil {
				return
			}
			p := e.Attacker.AsPlayer()
			if p == nil || !inDarkness(p.Location()) || instance.hasLightSource(p, -1) {
				return
			}
			deny := false
			e.Allow = &deny
		})
	},
}
