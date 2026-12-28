// The dispenser's behaviour (AgilityDispenser.plugin.js
// laps, dispenser and payment's-end sections): lap
// accounting, Tag/Pay/Redeem, the course-leave forfeit
// watch, and login/logout.
package agilitydispenser

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- laps ----

// onLap is the "agility:lap" listener (TS lapDone,
// AgilityDispenser.plugin.js:82-89): a Wilderness lap
// makes a ticket available and, with the fee paid, a
// reward too, adding one to the streak.
func (d *dispenser) onLap(payload any) {
	event, ok := payload.(*agility.LapEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Course != courseKey {
		return
	}
	player := event.Player
	d.set(player, stateTicket, 1)
	if d.get(player, stateDeposit) == 0 {
		return
	}
	d.set(player, stateReward, 1)
	d.set(player, stateStreak, d.get(player, stateStreak)+1)
	player.SendMessage(message("streak", map[string]any{"streak": d.get(player, stateStreak)}))
}

// onObstacleStart is the "agility:obstacle-start"
// listener (TS lapStarted,
// AgilityDispenser.plugin.js:91-104): starting the next
// lap at the pipe without having tagged resets the
// reward streak; the payment stays, and the unclaimed
// ticket and reward stay available to Tag until another
// lap replaces them (#2711).
func (d *dispenser) onObstacleStart(payload any) {
	event, ok := payload.(*agility.ObstacleStartEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if d == nil || d.tables == nil || event.ObjectID != d.tables.LapStartID {
		return
	}
	player := event.Player
	if d.get(player, stateTicket) == 0 && d.get(player, stateReward) == 0 {
		return
	}
	d.set(player, stateStreak, 0)
}

// ---- the dispenser ----

// imbuedRingsOfWealth are the ring of wealth (i) ids,
// uncharged and (i1)-(i5) (TS IMBUED_RINGS_OF_WEALTH,
// AgilityDispenser.plugin.js:109).
var imbuedRingsOfWealth = []int{12785, 20786, 20787, 20788, 20789, 20790}

// clueChance is the medium-clue denominator for a Tag: a
// worn ring of wealth (i) makes it 1/20 instead of 1/40
// (TS clueChance, AgilityDispenser.plugin.js:112-115).
func clueChance(player *game.Player) int {
	if player != nil && player.Equipment() != nil {
		ring := player.Equipment().ItemAt(game.RingSlot)
		if ring.IsValid() {
			for _, id := range imbuedRingsOfWealth {
				if ring.ID() == id {
					return ClueChance / 2
				}
			}
		}
	}
	return ClueChance
}

// rollClue rolls the medium clue (TS rollClue,
// AgilityDispenser.plugin.js:121-148): 1 in clueChance,
// through the shared clue services — an explicit refusal
// emits missed-clue, an unanswered query falls back to
// the carried-scroll check, and the award resolves
// through "treasure-trails:clue-item". Returns the item
// id to hand over, or 0 for none.
func (d *dispenser) rollClue(player *game.Player) int {
	if int(d.roll()*float64(clueChance(player))) != 0 {
		return 0
	}
	allowed := &TreasureTrailsCanReceiveRequest{Player: player, Tier: "medium"}
	d.emitEvent(TreasureTrailsCanReceiveEventName, allowed)
	if allowed.Allowed != nil && !*allowed.Allowed {
		d.emitEvent(TreasureTrailsMissedClueEventName, &TreasureTrailsMissedClueEvent{Player: player, Tier: "medium"})
		return 0
	}
	if allowed.Allowed == nil && player.Inventory().GetAmount(ClueID) > 0 {
		return 0
	}
	award := &TreasureTrailsClueItemRequest{Player: player, ItemID: ClueID, Box: false}
	d.emitEvent(TreasureTrailsClueItemEventName, award)
	return award.ItemID
}

// tag is the Tag option (TS tag,
// AgilityDispenser.plugin.js:150-187): run energy
// restored, the ticket handed over, and a paid reward
// stored into the open looting bag with the clue and
// extra resolved around the remaining slots.
func (d *dispenser) tag(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || d == nil || d.tables == nil {
		return false
	}
	player := event.Player
	player.SetRunEnergy(100)
	player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), 0)
	if d.get(player, stateTicket) == 0 {
		player.SendMessage(message("needLap", nil))
		return true
	}
	rewarded := d.get(player, stateReward) == 1
	var loot []LootItem
	if rewarded {
		loot = d.rollReward(d.get(player, stateStreak))
	}
	if loot != nil {
		check := &LootingBagStoreRequest{Player: player, Items: loot, Check: true, Result: "no-bag"}
		d.emitEvent(LootingBagStoreEventName, check)
		if check.Result == "no-bag" {
			messageBox(player, message("noBag", nil))
			return true
		}
		if check.Result == "full" {
			messageBox(player, message("bagFull", nil))
			return true
		}
	}
	d.set(player, stateTicket, 0)
	player.SendMessage(message("ticket", nil))
	give(player, d.tables.TicketID, 1)
	if loot == nil {
		player.Inventory().RefreshItems()
		return true
	}
	d.set(player, stateReward, 0)
	d.emitEvent(LootingBagStoreEventName, &LootingBagStoreRequest{Player: player, Items: loot, Result: "no-bag"})
	values := map[string]any{
		"a": loot[0].Amount, "first": itemName(player, loot[0].ID),
		"b": loot[1].Amount, "second": itemName(player, loot[1].ID),
	}
	inventory := player.Inventory()
	// A clue comes before the extra: with one slot left
	// it is the clue's (Wiki).
	clue := d.rollClue(player)
	clueStacks := clue > 0 && inventory.GetAmount(clue) > 0 && stackable(player, clue)
	slotsForExtra := inventory.GetFreeSlots()
	if clue > 0 && !clueStacks {
		slotsForExtra--
	}
	if clue > 0 {
		give(player, clue, 1)
	}
	if slotsForExtra > 0 {
		extra := d.tables.Extra[d.weightedIndex(len(d.tables.Extra), func(i int) int { return d.tables.Extra[i].Weight })]
		inventory.Add(game.NewItem(extra.ID, 1), false)
		values["extra"] = itemName(player, extra.ID)
		player.SendMessage(message("awardedExtra", values))
	} else {
		player.SendMessage(message("awarded", values))
	}
	inventory.RefreshItems()
	return true
}

// ownsLootingBag reports whether the player carries or
// banks a looting bag, open or closed (TS ownsLootingBag,
// AgilityDispenser.plugin.js:189-194: the fee gives a bag
// only to a player who has none). The bank search tab is
// excluded, as in TS.
func ownsLootingBag(player *game.Player) bool {
	if player == nil {
		return false
	}
	for _, id := range LootingBagIDs {
		if player.Inventory().GetAmount(id) > 0 {
			return true
		}
	}
	for tab := 0; tab < player.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		bank := player.Bank(tab)
		if bank == nil {
			continue
		}
		for _, id := range LootingBagIDs {
			if bank.GetAmount(id) > 0 {
				return true
			}
		}
	}
	return false
}

// payFee takes the fee (TS payFee,
// AgilityDispenser.plugin.js:196-209): the deposit is
// set, the watch starts, and a player without a looting
// bag receives one.
func (d *dispenser) payFee(player *game.Player) {
	inventory := player.Inventory()
	if inventory.GetAmount(CoinsID) < Fee {
		messageBox(player, message("poor", nil))
		return
	}
	inventory.Deleted(CoinsID, Fee, false)
	d.set(player, stateDeposit, 1)
	d.watchPaid(player)
	player.SendMessage(message("paid", nil))
	if !ownsLootingBag(player) {
		inventory.Add(game.NewItem(LootingBagIDs[0], 1), false)
		player.SendMessage(message("bagGiven", nil))
	}
	inventory.RefreshItems()
}

// sendPrompt shows the Pay prompt through the test
// override or the live Api (TS api.sendMultiChatboxPrompt,
// AgilityDispenser.plugin.js:217-220).
func (d *dispenser) sendPrompt(player *game.Player, title string, pairs ...any) bool {
	if d.prompt != nil {
		return d.prompt(player, title, pairs...)
	}
	if d.api != nil {
		return d.api.SendMultiChatboxPrompt(player, title, pairs...)
	}
	return false
}

// pay is the Pay option (TS pay,
// AgilityDispenser.plugin.js:211-221): the already-paid
// and no-slot boxes, the "don't ask again" shortcut, and
// the three-way prompt.
func (d *dispenser) pay(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || d == nil || d.tables == nil {
		return false
	}
	player := event.Player
	if d.get(player, stateDeposit) != 0 {
		messageBox(player, message("alreadyPaid", nil))
		return true
	}
	if !ownsLootingBag(player) && player.Inventory().GetFreeSlots() <= 0 {
		messageBox(player, message("noSlot", nil))
		return true
	}
	if d.get(player, statePaymentWarning) != 0 {
		d.payFee(player)
		return true
	}
	d.sendPrompt(player, message("payPrompt", nil),
		message("yes", nil), plugins.PromptCallback(func(*game.Player, int, string) { d.payFee(player) }),
		message("yesNoAsk", nil), plugins.PromptCallback(func(*game.Player, int, string) {
			d.set(player, statePaymentWarning, 1)
			d.payFee(player)
		}),
		message("no", nil), plugins.PromptCallback(func(*game.Player, int, string) {}),
	)
	return true
}

// redeem is the Redeem option (TS redeem,
// AgilityDispenser.plugin.js:224-237): every ticket
// trades for Agility XP at the count's rate, with the
// recorded lines and sound.
func (d *dispenser) redeem(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || d == nil || d.tables == nil {
		return false
	}
	player := event.Player
	inventory := player.Inventory()
	count := inventory.GetAmount(d.tables.TicketID)
	if count <= 0 {
		messageBox(player, message("noTickets", nil))
		return true
	}
	xp := d.tables.RedeemXP(count)
	inventory.Deleted(d.tables.TicketID, count, false)
	inventory.RefreshItems()
	player.Skills().AddExperiences(game.SkillAgility, xp)
	game.SendSoundEffect(player, RedeemSound, 1, 0, 1)
	if count == 1 {
		player.SendMessage(message("redeemOne", map[string]any{"xp": formatXP(xp)}))
	} else {
		player.SendMessage(message("redeemMany", map[string]any{"count": count, "xp": formatXP(xp)}))
	}
	return true
}

// ---- the payment's end ----

// onCourse reports whether a location is inside the
// course pit (TS onCourse,
// AgilityDispenser.plugin.js:241-249): the surface
// rectangle, or the course dungeon 6400 tiles north
// where rope and log failures land.
func onCourse(location game.Location) bool {
	const undergroundOffset = 6400
	x, y := location.X, location.Y
	return location.Z == 0 && x >= CourseMinX && x <= CourseMaxX &&
		((y >= CourseMinY && y <= CourseMaxY) || (y >= CourseMinY+undergroundOffset && y <= CourseMaxY+undergroundOffset))
}

// forfeit ends a payment on leaving (TS forfeit,
// AgilityDispenser.plugin.js:252-257): the streak, the
// payment and an unclaimed reward go; the ticket stays.
func (d *dispenser) forfeit(player *game.Player) {
	delete(d.paid, player)
	d.set(player, stateStreak, 0)
	d.set(player, stateDeposit, 0)
	d.set(player, stateReward, 0)
}

// checkPaid runs one watch pass (TS checkPaid,
// AgilityDispenser.plugin.js:259-264): unregistered
// players drop out of the watch; a paid player off the
// course forfeits.
func (d *dispenser) checkPaid() {
	for player := range d.paid {
		if player == nil || !player.IsRegistered() {
			delete(d.paid, player)
		} else if !onCourse(player.Location()) {
			d.forfeit(player)
		}
	}
}

// watcherTick is one execution of the paid-player watch
// (TS the watcher Task's execute,
// AgilityDispenser.plugin.js:272-276): check, and stop
// when nobody is paid. Returns done for the task.
func (d *dispenser) watcherTick() bool {
	d.checkPaid()
	if len(d.paid) == 0 {
		d.watching = false
		return true
	}
	return false
}

// watchPaid starts watching a paid player for leaving
// the course (TS watchPaid,
// AgilityDispenser.plugin.js:269-284); the 1-tick check
// runs only while someone has paid. A nil TaskManager
// schedules nothing and retries on the next call (the
// ralosrise ensureTask shape).
func (d *dispenser) watchPaid(player *game.Player) {
	if player == nil {
		return
	}
	d.paid[player] = true
	if d.watching {
		return
	}
	tm := d.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		return d.watcherTick()
	})
	task.Name = "AgilityDispenserWatch"
	task.Key = "agility-dispenser:watch"
	tm.Schedule(task)
	d.watching = true
}

// isWatching reports whether the paid-player watch is
// running (TS isWatching, exported for tests).
func (d *dispenser) isWatching() bool { return d != nil && d.watching }

// login resends the recorded varbits and resumes the
// watch (TS login, AgilityDispenser.plugin.js:289-295):
// only nonzero states send, in ATTRIBUTES order.
func (d *dispenser) login(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	for _, entry := range attributeKeys {
		if value := d.get(player, entry.state); value != 0 {
			sendVarbit(player, d.varbitID(entry.state), value)
		}
	}
	if d.get(player, stateDeposit) != 0 {
		d.watchPaid(player)
	}
}

// logout leaves the watch and takes the logout streak
// loss (TS logout, AgilityDispenser.plugin.js:297-300):
// the streak attribute drops by LogoutStreakLoss,
// floored at 0, with no varbit send (TS writes the
// attribute directly).
func (d *dispenser) logout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	delete(d.paid, player)
	streak := d.get(player, stateStreak) - LogoutStreakLoss
	if streak < 0 {
		streak = 0
	}
	player.SetAttribute(StreakAttribute, streak)
}
