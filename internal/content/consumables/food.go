package consumables

// Eating: the port of Food.plugin.js (424 lines). What
// each food does is fooddata.go (food.json transcribed);
// the eat flow, timers, heal forms, kebab outcomes,
// hunter-meat delayed heals and the food-eaten counter
// (varp 4518) follow the plugin. Line citations are to
// Food.plugin.js at commit bfd81e3.

import (
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	eatOption          = "Eat"
	eatAnimation       = 829 // human_eat
	attackDelay        = 3   // ticks eating adds to the attack timer
	comboAttackDelay   = 2   // combo foods add 2 (Wiki: Food)
	eatDelayTicks      = 3
	comboDelayTicks    = 3
	healMessage        = "It heals some health."
	varpFoodEaten      = 4518 // tracking_food_eaten: every bite counts
	foodEatenAttribute = "food:eaten"
)

// foodBite resolves the food an item is and which bite,
// or false (Food.plugin.js:65-75). An itemId food applies
// only when the cache name matches; bites that share one
// name resolve by the name's ids, lowest first.
func (s *state) foodBite(player *game.Player, itemID int) (foodRef, bool) {
	if s.tables == nil {
		return foodRef{}, false
	}
	name := s.itemName(player, itemID)
	var entry foodRef
	var ok bool
	if exact, hasExact := s.tables.foodsByID[itemID]; hasExact && exact.food.Name == name {
		entry, ok = exact, true
	} else {
		entry, ok = s.tables.foodsByName[name]
	}
	if !ok {
		return foodRef{}, false
	}
	if entry.food.BiteCount == 0 {
		return entry, true
	}
	// Bites that share one name: its ids, lowest first,
	// are the bites in order.
	ids := s.tables.idsByName[entry.food.Name]
	for bite, id := range ids {
		if id == itemID {
			return foodRef{food: entry.food, bite: bite}, true
		}
	}
	return foodRef{}, false
}

// IsFoodItem reports whether an item id is food
// (Food.plugin.js isFoodItem; exported for bot nodes,
// which are unported).
func (s *state) IsFoodItem(player *game.Player, itemID int) bool {
	if itemID <= 0 {
		return false
	}
	_, ok := s.foodBite(player, itemID)
	return ok
}

// IsComboFoodItem reports whether an item id is a combo
// food (Food.plugin.js isComboFoodItem).
func (s *state) IsComboFoodItem(player *game.Player, itemID int) bool {
	entry, ok := s.foodBite(player, itemID)
	return ok && entry.food.Combo
}

// FoodItemIDs returns every item id that is food
// (Food.plugin.js foodItemIds).
func (s *state) FoodItemIDs(player *game.Player) []int {
	if s.tables == nil {
		return nil
	}
	seen := map[int]bool{}
	var out []int
	for name := range s.tables.foodsByName {
		for _, id := range s.tables.idsByName[name] {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	for id := range s.tables.foodsByID {
		if s.IsFoodItem(player, id) && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// leftover is what the bite leaves in its slot: the next
// bite, the dish, or nothing (Food.plugin.js:103-111).
// -1 is nothing.
func (s *state) leftover(food *foodRow, bite int) int {
	count := len(food.Bites)
	if count == 0 {
		count = food.BiteCount
	}
	if count == 0 {
		count = 1
	}
	if bite+1 < count {
		if len(food.Bites) > 0 {
			return s.firstID(food.Bites[bite+1])
		}
		ids := s.tables.idsByName[food.Name]
		if bite+1 < len(ids) {
			return ids[bite+1]
		}
		return -1
	}
	if food.Leaves != "" {
		return s.firstID(food.Leaves)
	}
	return -1
}

func (s *state) firstID(name string) int {
	if s.tables == nil {
		return -1
	}
	if ids := s.tables.idsByName[name]; len(ids) > 0 {
		return ids[0]
	}
	return -1
}

// eatDelayOf is the bite's eat delay (Food.plugin.js:
// 113-116).
func eatDelayOf(food *foodRow, bite int) int {
	if food.EatPerBite {
		if bite < len(food.EatDelays) {
			return food.EatDelays[bite]
		}
		return eatDelayTicks
	}
	if len(food.EatDelays) > 0 {
		return food.EatDelays[0]
	}
	return eatDelayTicks
}

// anglerfishHeal is getAnglerfishHeal: the heal by the
// eater's Hitpoints level, at most 22 — the level they
// levelled up to, not the health left in it.
func anglerfishHeal(hitpointsLevel int) int {
	c := 2
	if hitpointsLevel >= 25 {
		c = 4
	}
	if hitpointsLevel >= 50 {
		c = 6
	}
	if hitpointsLevel >= 75 {
		c = 8
	}
	if hitpointsLevel >= 93 {
		c = 13
	}
	heal := int(math.Floor(float64(hitpointsLevel)/10 + float64(c)))
	if heal > 22 {
		heal = 22
	}
	return heal
}

// canOverheal reports whether a food that overheals may
// do so: not while its eater is in combat in a PvP area
// (Food.plugin.js:139-147). A missing Wilderness fails
// closed to "not a PvP area" only when the wilderness
// itself is absent — TS reads core.Wilderness.isPvpArea,
// which the Go area manager always installs in
// production; without it the PvP check cannot run and
// the heal may overheal, as outside a PvP area.
func (s *state) canOverheal(player *game.Player) bool {
	wilderness := s.wilderness()
	if wilderness == nil || !wilderness.IsPvpArea(player.Location()) {
		return true
	}
	combat := player.GetCombat()
	return combat.Target() == nil && combat.Attacker() == nil
}

// overhealAllowance is how far a food's overheal may lift
// Hitpoints above the base level (Food.plugin.js:149-156).
func overhealAllowance(overheal *overhealSpec, maxHp int) int {
	if overheal == nil {
		return 0
	}
	allowance := int(math.Floor(float64(maxHp*overheal.Percent) / 100))
	if allowance > overheal.Max {
		allowance = overheal.Max
	}
	return allowance
}

// healAmount is the heal of a bite, from the data
// (Food.plugin.js:158-172). levels feeds lowestOf with
// base levels by skill name.
func (s *state) healAmount(heal *healSpec, maxHp int, levels func(name string) int) int {
	if heal == nil {
		return 0
	}
	switch heal.Kind {
	case healNumber:
		return heal.Flat
	case healRange:
		return heal.Min + int(math.Floor(s.rand()*float64(heal.Max-heal.Min+1)))
	case healLowestOf:
		lowest := math.Inf(1)
		for _, entry := range heal.LowestOf {
			value := float64(levels(entry.Skill)) / float64(entry.Divisor)
			if value < lowest {
				lowest = value
			}
		}
		if heal.RoundNearest {
			return int(math.Round(lowest))
		}
		return int(math.Floor(lowest))
	default: // healFlatPercent
		return heal.Flat + int(math.Floor(float64(maxHp*heal.Percent)/100))
	}
}

// baseLevels is a player's base level by skill name, for
// lowestOf heals (Food.plugin.js:174-177).
func baseLevels(player *game.Player) func(name string) int {
	return func(name string) int {
		skill, ok := skillIndexByName[name]
		if !ok {
			return 0
		}
		return player.Skills().MaxLevel(skill)
	}
}

// healBy raises Hitpoints by amount up to base + overheal
// (never below the current level), returning what it
// healed (Food.plugin.js:179-187).
func healBy(player *game.Player, amount, overheal int) int {
	if amount <= 0 {
		return 0
	}
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	cap := skills.MaxLevel(game.SkillHitpoints) + overheal
	if current > cap {
		cap = current
	}
	next := current + amount
	if next > cap {
		next = cap
	}
	skills.SetCurrentLevels(game.SkillHitpoints, next)
	return next - current
}

// applyStats applies a food effect's stat half
// (Food.plugin.js:189-206): boosts, drains (by max,
// floored at 1), restores, run energy, the stamina emit,
// and the poison cures.
func (s *state) applyStats(player *game.Player, effect foodEffect) {
	for _, amount := range effect.Boost {
		if skill, ok := skillIndexByName[amount.Skill]; ok {
			boostSkill(player, skill, amount.Flat, amount.Percent)
		}
	}
	for _, amount := range effect.Drain {
		if skill, ok := skillIndexByName[amount.Skill]; ok {
			lowerSkillByMax(player, skill, amount.Flat, 0, 1)
		}
	}
	for _, amount := range effect.Restore {
		if skill, ok := skillIndexByName[amount.Skill]; ok {
			restoreSkillToBase(player, skill, amount.Flat, amount.Percent)
		}
	}
	energy := effect.RunEnergy.Flat
	if effect.RunEnergy.Roll {
		energy = effect.RunEnergy.Min + int(math.Floor(s.rand()*float64(effect.RunEnergy.Max-effect.RunEnergy.Min+1)))
	}
	if effect.RunEnergy.IsSet && energy != 0 {
		restoreRunEnergy(player, float64(energy))
	}
	if effect.Stamina {
		s.emit("potions:apply-stamina", &ApplyStaminaRequest{Player: player, Energy: 20})
	}
	if effect.CureVenom {
		curePoisonAndVenom(player)
	} else if effect.CurePoison {
		curePoison(player, math.Inf(1))
	}
}

// startPoisonDose starts a poison-immunity dose of
// seconds, keeping a stronger dose already running
// (Food.plugin.js:208-218: the Araxyte venom sac's 702
// seconds — the venom immunity ends on the next pulse of
// the shared poison clock, which the sac does not
// restart; the clock's dose counter carries that).
func startPoisonDose(player *game.Player, seconds int) {
	clock := player.GetCombat().PoisonClock()
	if clock.SecondsRemaining() < float64(seconds) {
		clock.Start(float64(seconds))
	}
}

// drainRandomSkill drains a random skill but Hitpoints
// by amount (by max, floored at 1), never when the skill
// is 2 or lower; it returns the drained skill's name
// (Food.plugin.js:220-226, Wiki: Kebab).
func (s *state) drainRandomSkill(player *game.Player, amount int) (string, bool) {
	skills := make([]int, 0, game.SkillCount-1)
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill != game.SkillHitpoints {
			skills = append(skills, skill)
		}
	}
	target := skills[int(math.Floor(s.rand()*float64(len(skills))))]
	if player.Skills().CurrentLevel(target) <= 2 {
		return "", false
	}
	lowerSkillByMax(player, target, amount, 0, 1)
	return skillName(target), true
}

// skillName is a skill's display name for the kebab drain
// line (Skill.getName).
func skillName(skill int) string {
	names := []string{
		"Attack", "Defence", "Strength", "Hitpoints", "Ranged", "Prayer",
		"Magic", "Cooking", "Woodcutting", "Fletching", "Fishing",
		"Firemaking", "Crafting", "Smithing", "Mining", "Herblore",
		"Agility", "Thieving", "Slayer", "Farming", "Runecrafting",
		"Construction", "Hunter", "Sailing",
	}
	if skill < 0 || skill >= len(names) {
		return ""
	}
	return names[skill]
}

// rollOutcome picks one outcome by weight
// (Food.plugin.js:228-232).
func (s *state) rollOutcome(outcomes []foodOutcome) *foodOutcome {
	total := 0
	for i := range outcomes {
		total += outcomes[i].Weight
	}
	roll := s.rand() * float64(total)
	for i := range outcomes {
		roll -= float64(outcomes[i].Weight)
		if roll < 0 {
			return &outcomes[i]
		}
	}
	return &outcomes[len(outcomes)-1]
}

// scheduleSecondHeal schedules a hunter meat's second
// heal, ticks on; eating another one first replaces it
// (Food.plugin.js:234-249). The delayed heal is not
// another bite: it emits food:delayed-heal, not
// food:eaten.
func (s *state) scheduleSecondHeal(player *game.Player, then *thenSpec, itemID int) {
	s.tokenSeq++
	token := &secondHealToken{seq: s.tokenSeq}
	s.pendingSecondHeals[player] = token
	tasks := s.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(then.Ticks, func(cycle int64) bool {
		if s.pendingSecondHeals[player] != token || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			return true
		}
		delete(s.pendingSecondHeals, player)
		hitpointsBefore := player.Skills().CurrentLevel(game.SkillHitpoints)
		healed := healBy(player, then.Heal, 0)
		s.applyStats(player, then.foodEffect)
		s.emit("food:delayed-heal", &FoodDelayedHealEvent{
			Player:          player,
			ItemID:          itemID,
			HitpointsBefore: hitpointsBefore,
			Heal:            healed,
			Restores:        then.Heal,
		})
		return true
	})
	task.Key = player
	tasks.Schedule(task)
}

// countBite counts the bite and sends the counter
// (Food.plugin.js:251-255).
func countBite(player *game.Player) {
	eaten, _ := attrInt(player.GetAttribute(foodEatenAttribute))
	eaten++
	player.SetAttribute(foodEatenAttribute, eaten)
	player.SendVarp(varpFoodEaten, int(eaten))
}

// sendFoodEaten sends the counter on login when it is
// nonzero (Food.plugin.js:257-260).
func (s *state) sendFoodEaten(player *game.Player) {
	if player == nil {
		return
	}
	if eaten, ok := attrInt(player.GetAttribute(foodEatenAttribute)); ok && eaten > 0 {
		player.SendVarp(varpFoodEaten, int(eaten))
	}
}

// mayEat waits on the eat or combo timer and refuses
// where food can't be eaten (Food.plugin.js:262-292).
// True when the bite may go ahead.
func (s *state) mayEat(player *game.Player, itemID int, food *foodRow) bool {
	if s.foodAPI != nil {
		if answer := s.foodAPI.EmitCanEat(player, itemID); answer != nil && !*answer {
			player.SendMessage("You cannot eat here.")
			return false
		}
	}
	if area := player.Area(); area != nil {
		for _, refusal := range food.RefusedIn {
			if refusal.Area == area.GetName() {
				player.SendMessage(refusal.Message)
				return false
			}
		}
	}
	if food.Area != "" {
		// The area's owner may give its own refusal.
		request := &FoodAreaRequest{Player: player, Area: food.Area, Message: "You cannot eat these supplies here."}
		s.emit("food:area", request)
		if !request.Inside {
			player.SendMessage(request.Message)
			return false
		}
	}
	timers := player.GetTimers()
	if timers.Has(game.TimerKeyStun) {
		player.SendMessage("You're currently stunned!")
		return false
	}
	key := game.TimerKeyFood
	if food.Combo {
		key = game.TimerKeyKarambwan
	}
	if timers.Has(key) {
		return false
	}
	if s.isBlightedItem(player, itemID) && !s.allowsBlightedItems(player) {
		player.SendMessage("The " + lowerFirst(s.itemName(player, itemID)) + " can be eaten only in the Wilderness.")
		return false
	}
	return true
}

// startFoodTimers starts the eat timers and delays the
// attack (Food.plugin.js:294-302). Combo foods also start
// the potion timer, so one can follow a potion in the
// same tick but not precede one.
func startFoodTimers(player *game.Player, food *foodRow, bite int) {
	timers := player.GetTimers()
	timers.ExtendOrRegister(game.TimerKeyFood, eatDelayOf(food, bite))
	delay := attackDelay
	if food.Combo {
		delay = comboAttackDelay
	}
	player.GetCombat().DelayAttack(delay)
	if food.Combo {
		timers.Registers(game.TimerKeyKarambwan, comboDelayTicks)
		timers.Registers(game.TimerKeyPotion, comboDelayTicks)
	}
}

// applyFood heals and applies the food's effects,
// returning the messages to show after the eat message
// (Food.plugin.js:304-341). The event's Restores is set
// from the outcome or the heal form.
func (s *state) applyFood(player *game.Player, food *foodRow, event *FoodEatenEvent) []string {
	skills := player.Skills()
	maxHp := skills.MaxLevel(game.SkillHitpoints)
	if len(food.Outcomes) > 0 {
		outcome := s.rollOutcome(food.Outcomes)
		event.Restores = s.healAmount(outcome.Heal, maxHp, baseLevels(player))
		healBy(player, event.Restores, 0)
		s.applyStats(player, outcome.foodEffect)
		drainedName := ""
		drained := false
		if outcome.DrainRandom != 0 {
			drainedName, drained = s.drainRandomSkill(player, outcome.DrainRandom)
		}
		var after []string
		if outcome.Message != "" {
			after = append(after, outcome.Message)
		}
		if outcome.DrainMessage != "" && (drained || len(outcome.Drain) > 0) {
			after = append(after, strings.Replace(outcome.DrainMessage, "{skill}", drainedName, 1))
		}
		return after
	}
	var healed int
	if food.Special == "anglerfish" {
		amount := anglerfishHeal(maxHp)
		event.Restores = amount
		overheal := 0
		if s.canOverheal(player) {
			overheal = amount
		}
		healed = healBy(player, amount, overheal)
	} else {
		allowance := 0
		if s.canOverheal(player) {
			allowance = overhealAllowance(food.Overheal, maxHp)
		}
		healed = healBy(player, s.healAmount(food.Heal, maxHp, baseLevels(player)), allowance)
	}
	s.applyStats(player, food.foodEffect)
	if food.PoisonImmunity != 0 {
		player.GetCombat().PoisonClock().ProtectBriefly(float64(food.PoisonImmunity), food.CureVenom)
	}
	if food.PoisonDose != 0 {
		startPoisonDose(player, food.PoisonDose)
	}
	if food.VenomDamage != 0 {
		player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(food.VenomDamage, game.HitMaskGreen)})
	}
	if food.Then != nil {
		s.scheduleSecondHeal(player, food.Then, event.ItemID)
	}
	var after []string
	line := healMessage
	if food.HealMessage.Set {
		line = food.HealMessage.Value
	}
	if healed > 0 && line != "" {
		after = append(after, line)
	} else if healed <= 0 && food.FullHealthMessage != "" {
		// A food whose heal line carries its taste says the
		// taste alone when it heals nothing.
		after = append(after, food.FullHealthMessage)
	}
	if food.AfterMessage != "" {
		after = append(after, food.AfterMessage)
	}
	return after
}

// isLastBite reports whether bite is the food's last.
func isLastBite(food *foodRow, bite int) bool {
	count := len(food.Bites)
	if count == 0 {
		count = food.BiteCount
	}
	if count == 0 {
		count = 1
	}
	return bite+1 >= count
}

// eatMessage is the bite's eat line (Food.plugin.js:
// 343-346).
func (s *state) eatMessage(player *game.Player, food *foodRow, bite, itemID int) string {
	if len(food.Messages) > 0 {
		if bite < len(food.Messages) {
			return food.Messages[bite]
		}
		return ""
	}
	if food.Message != "" {
		return food.Message
	}
	return "You eat the " + lowerFirst(s.itemName(player, itemID)) + "."
}

// eat is the item-action handler (Food.plugin.js:
// 348-418): the option must be the food's option ("Eat"
// unless the data says otherwise); a refuse line answers
// before the slot check; the timers start before the
// item is consumed.
func (s *state) eat(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	found, ok := s.foodBite(player, event.ItemID)
	if !ok {
		return
	}
	option := found.food.Option
	if option == "" {
		option = eatOption
	}
	if s.inventoryAction(player, event.ItemID, event.ClickType) != option {
		return
	}
	event.Handled = true
	food, bite := found.food, found.bite
	if food.Refuse != "" {
		player.SendMessage(food.Refuse)
		return
	}
	inventory := player.Inventory()
	if event.Slot < 0 || event.Slot >= inventory.Capacity() {
		return
	}
	slotItem := inventory.Get(event.Slot)
	if slotItem.ID() != event.ItemID {
		return
	}
	if !s.mayEat(player, event.ItemID, food) {
		return
	}

	startFoodTimers(player, food, bite)
	sendInterfaceRemoval(player)
	player.Skills().StopSkillable()
	// A drink sends the liquid sound, as potions do.
	if food.Option == "Drink" {
		game.SendSound(player, game.SoundDrink)
	} else {
		game.SendSound(player, game.SoundFoodEat)
	}
	player.PerformAnimation(eatAnimation, 0)

	message := s.eatMessage(player, food, bite, event.ItemID)
	meta := slotItem.Meta()
	inventory.DeleteAtSlot(event.Slot, 1, false)
	// What is left keeps the eaten item's meta: a preset
	// pie leaves a preset half. A leavesInFreeSlot drink's
	// vessel goes to the first free slot once the drink is
	// gone, earlier than its own slot when one is free.
	if next := s.leftover(food, bite); next >= 0 {
		slot := event.Slot
		if food.LeavesInFreeSlot && isLastBite(food, bite) {
			for i := 0; i < event.Slot; i++ {
				if item := inventory.Get(i); item.ID() < 0 || item.Amount() <= 0 {
					slot = i
					break
				}
			}
		}
		inventory.SetItem(slot, game.NewItemWithMeta(next, 1, meta))
	}
	inventory.RefreshItems()

	hitpointsBefore := player.Skills().CurrentLevel(game.SkillHitpoints)
	foodEvent := &FoodEatenEvent{Player: player, ItemID: event.ItemID, HitpointsBefore: hitpointsBefore, Meta: meta}
	after := s.applyFood(player, food, foodEvent)
	// The eat line and the lines after it are spam
	// messages, so the game filter hides them; a food
	// marked messageType "game" (Araxyte venom sac, Bottle
	// of wine) keeps them as game messages. A food with
	// `say` is also spoken overhead on the same tick.
	send := func(line string) { spam(player, line) }
	if food.MessageType == "game" {
		send = player.SendMessage
	}
	send(message)
	if food.Say != "" {
		player.ForceChat(food.Say)
	}
	for _, line := range after {
		send(line)
	}
	// The Halloween candies leave the eaten counter alone.
	if food.CountsEaten == nil || *food.CountsEaten {
		countBite(player)
	}
	foodEvent.Heal = player.Skills().CurrentLevel(game.SkillHitpoints) - hitpointsBefore
	if food.Special != "anglerfish" && len(food.Outcomes) == 0 {
		// Restores: what the food restores (the heal form's
		// maximum for a range, rolled at 0 for lowestOf —
		// Food.plugin.js:413-414's `food.heal?.max ??
		// food.heal` with a zero random).
		foodEvent.Restores = s.restoresOf(player, food)
	}
	s.emit("food:eaten", foodEvent)
}

// restoresOf computes the food:eaten Restores value for a
// non-outcome, non-anglerfish food: healAmount over the
// heal's max (a range's max as a number) with a zero
// random source.
func (s *state) restoresOf(player *game.Player, food *foodRow) int {
	maxHp := player.Skills().MaxLevel(game.SkillHitpoints)
	heal := food.Heal
	if heal != nil && heal.Kind == healRange {
		return heal.Max
	}
	zero := *s
	zero.rand = func() float64 { return 0 }
	return zero.healAmount(heal, maxHp, baseLevels(player))
}
