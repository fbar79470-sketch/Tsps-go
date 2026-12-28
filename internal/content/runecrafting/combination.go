package runecrafting

// Combination runes (Combination.Runecrafting.js, 211 lines):
// an elemental rune used on the altar of another element
// binds combination runes — pure essence (daeyalt first)
// and the same number of the elemental runes, plus the
// used rune's talisman (spent) or an active Magic Imbue.
// Each rune binds on a 50% chance; a worn Binding
// necklace (16 uses, one per altar use) binds them all.
// Members-only. Preset items are never counted or spent.

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// combinationRecipe is one row of the combination table
// (Combination.Runecrafting.js:35-58): the rune used, the
// rune made, the level, the XP per bound rune, and the
// used rune's talisman.
type combinationRecipe struct {
	Used     int
	Made     int
	Level    int
	XP       float64
	Talisman int
	Name     string
}

// combinationTable is the combination table, keyed by altar
// object id then used-rune item id
// (Combination.Runecrafting.js:50-58).
func (s *shared) combinationTable() map[int]map[int]*combinationRecipe {
	t := s.tablesOrNil()
	if t == nil {
		return nil
	}
	rune := func(name string) int { return t.runeByName(name) }
	// Talismans is keyed by talisman item id, so the
	// talisman of a used rune is found by scanning for the
	// row naming that rune (TalismanRow.RuneID) — a direct
	// Talismans[runeID] lookup misses and leaves every
	// recipe's Talisman at 0, which breaks both the
	// talisman-on-altar lookup in recipeFor and the
	// talisman check in combine.
	talisman := func(runeID int) int {
		for _, row := range t.Talismans {
			if row.RuneID == runeID {
				return row.TalismanID
			}
		}
		return 0
	}
	air := rune("Air rune")
	water := rune("Water rune")
	earth := rune("Earth rune")
	fire := rune("Fire rune")
	mist := rune("Mist rune")
	dust := rune("Dust rune")
	mud := rune("Mud rune")
	smoke := rune("Smoke rune")
	steam := rune("Steam rune")
	lava := rune("Lava rune")
	row := func(used, made int, level int, xp float64, name string) *combinationRecipe {
		return &combinationRecipe{Used: used, Made: made, Level: level, XP: xp, Talisman: talisman(used), Name: name}
	}
	// ALTAR_33 is the Air altar, ALTAR_35 Water, ALTAR_36
	// Earth, ALTAR_37 Fire (the altar rows' rune ids).
	return map[int]map[int]*combinationRecipe{
		altarAir: {
			water: row(water, mist, 6, 8, "mist"),
			earth: row(earth, dust, 10, 8.3, "dust"),
			fire:  row(fire, smoke, 15, 8.5, "smoke"),
		},
		altarWater: {
			air:   row(air, mist, 6, 8.5, "mist"),
			earth: row(earth, mud, 13, 9.3, "mud"),
			fire:  row(fire, steam, 19, 9.3, "steam"),
		},
		altarEarth: {
			water: row(water, mud, 13, 9.5, "mud"),
			air:   row(air, dust, 10, 9, "dust"),
			fire:  row(fire, lava, 23, 10, "lava"),
		},
		altarFire: {
			water: row(water, steam, 19, 10, "steam"),
			air:   row(air, smoke, 15, 9.5, "smoke"),
			earth: row(earth, lava, 23, 10.5, "lava"),
		},
	}
}

// recipeFor is recipeFor
// (Combination.Runecrafting.js:121-126): the recipe for
// the item used on the altar — the elemental rune, or its
// talisman.
func (s *shared) recipeFor(altarID, itemID int) *combinationRecipe {
	table := s.combinationTable()
	if table == nil {
		return nil
	}
	altar, ok := table[altarID]
	if !ok {
		return nil
	}
	if recipe, ok := altar[itemID]; ok {
		return recipe
	}
	for _, recipe := range altar {
		if recipe.Talisman == itemID {
			return recipe
		}
	}
	return nil
}

// imbued is imbued (Combination.Runecrafting.js:61-64):
// Magic Imbue is active until the cycle Lunar wrote.
func (s *shared) imbued(p *game.Player) bool {
	until, ok := attrNumber(p, magicImbueUntilAttr)
	return ok && until > float64(s.cycle())
}

// wornBindingNecklace is wornNecklace
// (Combination.Runecrafting.js:67-71).
func (s *shared) wornBindingNecklace(p *game.Player) bool {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return false
	}
	return p.Equipment().ItemAt(game.AmuletSlot).ID() == t.BindingNecklace
}

// takeableSlots is takeable
// (Combination.Runecrafting.js:79-87): the inventory slots
// holding id that are real items, not a preset's copies,
// with how many to take from each.
func takeableSlots(inv *game.Inventory, id int) [][2]int {
	slots := [][2]int{}
	for slot, item := range inv.Items() {
		if item.ID() == id && !item.IsPresetItem() {
			slots = append(slots, [2]int{slot, item.Amount()})
		}
	}
	return slots
}

// takeFromSlots is takeFrom
// (Combination.Runecrafting.js:89-96): takes amount from
// the slots, in order.
func takeFromSlots(inv *game.Inventory, slots [][2]int, amount int, refresh bool) {
	for _, slot := range slots {
		if amount <= 0 {
			return
		}
		take := slot[1]
		if amount < take {
			take = amount
		}
		inv.DeleteAtSlot(slot[0], take, refresh)
		amount -= take
	}
}

// spentIDs is spent (Combination.Runecrafting.js:99-107):
// the ids amount taken from slots spends, in order.
func spentIDs(inv *game.Inventory, slots [][2]int, amount int) []int {
	ids := []int{}
	for _, slot := range slots {
		if amount <= 0 {
			break
		}
		id := inv.Items()[slot[0]].ID()
		found := false
		for _, have := range ids {
			if have == id {
				found = true
			}
		}
		if !found {
			ids = append(ids, id)
		}
		amount -= slot[1]
	}
	return ids
}

// useBindingNecklace is useNecklace
// (Combination.Runecrafting.js:109-119): one charge an
// altar use; on the last the necklace disintegrates (the
// dodgy-necklace precedent: Set + RefreshItems; the
// appearance flag has no Go producer).
func (s *shared) useBindingNecklace(p *game.Player) {
	left := bindingNecklaceUses
	if n, ok := attrNumber(p, bindingNecklaceAttr); ok {
		left = int(n)
	}
	left--
	if left > 0 {
		p.SetAttribute(bindingNecklaceAttr, left)
		return
	}
	p.SetAttribute(bindingNecklaceAttr, nil)
	p.Equipment().Set(game.AmuletSlot, game.NewItem(-1, 0))
	p.Equipment().RefreshItems()
	p.SendMessage("Your Binding necklace disintegrates.")
}

// combine is combine (Combination.Runecrafting.js:128-204):
// an elemental rune (or its talisman) used on another
// element's altar.
func (s *shared) combine(ev *plugins.ItemOnObjectEvent) {
	t := s.tablesOrNil()
	if t == nil || ev == nil || ev.Player == nil || ev.Handled {
		return
	}
	recipe := s.recipeFor(ev.ObjectID, ev.ItemID)
	if recipe == nil {
		return
	}
	ev.Handled = true
	p := ev.Player
	// Combination runes are members-only.
	if !s.members {
		p.SendMessage(membersOnlyMessage)
		return
	}
	inv := p.Inventory()
	if p.Skills().CurrentLevel(game.SkillRunecrafting) < recipe.Level {
		p.SendMessage("You need a Runecrafting level of at least " + strconv.Itoa(recipe.Level) + " to craft this.")
		return
	}
	// Daeyalt binds first, at 1.5 times the XP; pure essence
	// takes a second use. What binds in place of pure
	// essence goes with it, after it.
	daeyaltSlots := takeableSlots(inv, t.DaeyaltEssence)
	var essenceIDs []int
	var essenceSlots [][2]int
	if len(daeyaltSlots) > 0 {
		essenceIDs = []int{t.DaeyaltEssence}
		essenceSlots = daeyaltSlots
	} else {
		essenceIDs = []int{t.PureEssence}
		for _, id := range s.standIns(p, false) {
			if id != t.PureEssence && id != t.DaeyaltEssence {
				essenceIDs = append(essenceIDs, id)
			}
		}
		for _, id := range essenceIDs {
			essenceSlots = append(essenceSlots, takeableSlots(inv, id)...)
		}
	}
	essence := 0
	for _, slot := range essenceSlots {
		essence += slot[1]
	}
	if essence <= 0 {
		p.SendMessage("You do not have any pure essence to bind.")
		return
	}
	useImbue := s.imbued(p)
	talismanSlots := takeableSlots(inv, recipe.Talisman)
	if !useImbue && len(talismanSlots) == 0 {
		p.SendMessage("You need the talisman of the rune you are using, or Magic Imbue, to combine runes.")
		return
	}
	runeSlots := takeableSlots(inv, recipe.Used)
	runeTotal := 0
	for _, slot := range runeSlots {
		runeTotal += slot[1]
	}
	amount := essence
	if runeTotal < amount {
		amount = runeTotal
	}
	if amount <= 0 {
		return
	}
	necklace := s.wornBindingNecklace(p)
	bound := 0
	for i := 0; i < amount; i++ {
		if necklace || s.rand.Float64() < combinationSuccessChance {
			bound++
		}
	}
	if bound > 0 {
		// Check the actual rolled output after the same
		// slot-specific debits as the real transaction.
		preview := game.NewInventory(p)
		preview.SetItems(inv.Items())
		takeFromSlots(preview, essenceSlots, amount, false)
		takeFromSlots(preview, runeSlots, amount, false)
		if !useImbue {
			takeFromSlots(preview, talismanSlots, 1, false)
		}
		if preview.GetAddableAmount(game.NewItem(recipe.Made, bound)) < bound {
			inv.Full()
			return
		}
	}
	spent := spentIDs(inv, essenceSlots, amount)
	takeFromSlots(inv, essenceSlots, amount, true)
	takeFromSlots(inv, runeSlots, amount, true)
	if !useImbue {
		takeFromSlots(inv, talismanSlots, 1, true)
	}
	if bound > 0 {
		inv.AddItem(game.NewItem(recipe.Made, bound))
	}
	p.PerformGraphic(craftRunesGraphic, craftRunesGraphicHeight, 0)
	p.PerformAnimation(craftRunesAnimation, 0)
	sendSound(p, game.SoundCraftRunes)
	switch {
	case bound == amount:
		p.SendMessage("You succeed in binding the temple's power into " + recipe.Name + " runes.")
	case bound > 0:
		p.SendMessage("You partially succeed to bind the temple's power into " + recipe.Name + " runes.")
	default:
		p.SendMessage("You fail to bind the temple's power into " + recipe.Name + " runes.")
	}
	if bound > 0 {
		scale := 1.0
		if len(daeyaltSlots) > 0 {
			scale = daeyaltXPScale
		}
		grantRunecraftXP(p, float64(bound)*recipe.XP*scale)
	}
	if necklace {
		s.useBindingNecklace(p)
	}
	if bound > 0 {
		s.emitEvent("runecrafting:success", &runecraftingSuccessEvent{
			Player: p, Skill: game.SkillRunecrafting, Rolls: amount, AmountPerEssence: 0,
			RuneID: recipe.Made, RuneAmount: bound, ObjectID: ev.ObjectID, AltarID: ev.ObjectID,
			EssenceIDs: spent, Combination: true,
		})
	}
	return
}

// registerCombination wires the combination hooks
// (Combination.Runecrafting.js:206-213).
func (s *shared) registerCombination() {
	if s.api == nil {
		return
	}
	api := s.api
	api.PersistAttribute(bindingNecklaceAttr)
	noted := false
	api.OnItemOnObject(s.combine, &plugins.ItemUseFilter{Noted: &noted})
}
