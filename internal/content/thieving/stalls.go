package thieving

import (
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Stalls (Stalls.Thieving.js, 509 lines): the 14 mainland +
// 5 Ape Atoll + 9 Port Roberts + 2 Mor Ul Rek stalls, the
// guard lookout, the merchant marking, depletion/respawn,
// and the login/logout theft timers.
//
// Deviations (plan §1.5/§6):
// - `storage:gather` has no Go answerer, so gems always land
//   in the inventory.
// - `greegree:form` has no Go answerer, so the Ape Atoll
//   monkey-form refusal never fires (fail-open).
// - The lookout radius (5) is the TS shortcut, flagged there
//   for verification against a live capture.
// - Depletion is tracked by tile, not by object instance (the
//   empty stall occupies the tile; the object identity is the
//   tile's).
// - The theft attribute reads defensively: a save round-trip
//   returns map[string]any, not the map[string][]string it
//   was written as (the Phase 54 JSON-safe attribute lesson).

const (
	// theftAttribute is the theft record (THEFT_ATTRIBUTE).
	theftAttribute = "thieving:stall-thefts"
	// thievingSound is the steal sound (THIEVING_SOUND).
	thievingSound = 2581
	// lookoutRadius is the guard lookout radius
	// (LOOKOUT_RADIUS).
	lookoutRadius = 5
	// stealDelayMs is the mainland click-delay gate
	// (STEAL_DELAY_MS).
	stealDelayMs = 1000
	// missedTheftMessage is the Ape Atoll chart-miss line
	// (MISSED_THEFT_MESSAGE).
	missedTheftMessage = "You attempt to steal from the stall but you miss your chance..."
	// monkeyFormMessage is the Ape Atoll monkey-form refusal
	// (MONKEY_FORM_MESSAGE).
	monkeyFormMessage = "You wouldn't like to blow your cover by getting caught stealing."
	// clothesStallMessage is the clothes stall's line
	// (CLOTHES_STALL_MESSAGE).
	clothesStallMessage = "You don't really see anything you'd want to steal from this stall."
)

// stallGuards are the guard names (GUARDS,
// Stalls.Thieving.js:11).
var stallGuards = map[string]bool{
	"guard": true, "market guard": true, "black guard": true,
	"knight of ardougne": true, "paladin": true, "hero": true,
	"guard dog": true,
}

// silentGuards are the lookouts that attack without the
// guards' line (SILENT_GUARDS: Hosidius's guard dogs).
var silentGuards = map[string]bool{"guard dog": true}

var pluralName = regexp.MustCompile(`[^s]s$`)
var vowelStart = regexp.MustCompile(`^[aeiou]`)

// npcHitpoints is an NPC's current hitpoints (movement_queue.go:2332):
// the Hitpoints field when set, else the definition hitpoints
// (an NPC spawned at 0 HP reads back its definition value,
// the Phase 54 NPC.Hitpoints fix).
func npcHitpoints(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	if npc.Hitpoints != 0 {
		return npc.Hitpoints
	}
	return npc.Definition().Hitpoints()
}

// npcName is an NPC's display name, lowercase (the
// Store-backed definition's Name, via assertion — the game
// NPCDefinition interface carries no Name; a default
// definition reads "").
func npcName(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		return strings.ToLower(named.Name())
	}
	return ""
}

// npcDisplayName is an NPC's display name in its own case
// (for the owner match, which compares exact-case names).
func npcDisplayName(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

// npcAttackable answers whether an NPC can be attacked (the
// definition's IsAttackable, via assertion; a default
// definition reads false).
func npcAttackable(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	if attackable, ok := npc.Definition().(interface{ IsAttackable() bool }); ok {
		return attackable.IsAttackable()
	}
	return false
}

// stealLine is the generated steal line (stealLine,
// Stalls.Thieving.js:238-242): "some" for a plural name, "an"
// for a vowel, else "a".
func stealLine(itemName string) string {
	name := strings.ToLower(itemName)
	article := "a"
	switch {
	case pluralName.MatchString(name):
		article = "some"
	case vowelStart.MatchString(name):
		article = "an"
	}
	return "You steal " + article + " " + name + "."
}

// randomReward rolls one weighted reward (randomReward,
// Stalls.Thieving.js:215-226).
func randomReward(rewards []stallRewardRow) stallRewardRow {
	total := 0
	for _, row := range rewards {
		total += row.Weight
	}
	if total <= 0 || len(rewards) == 0 {
		return stallRewardRow{}
	}
	roll := rand.IntN(total)
	for _, row := range rewards {
		roll -= row.Weight
		if roll < 0 {
			return row
		}
	}
	return rewards[len(rewards)-1]
}

// rollStall rolls a stall's reward (rollStall,
// Stalls.Thieving.js:395-398): the gem counter's onyx comes
// before its gem table (1/50,000).
func rollStall(stall *stallRow) stallRewardRow {
	if stall == nil {
		return stallRewardRow{}
	}
	if stall.RareChance > 0 && len(stall.Rare) > 0 && rand.IntN(stall.RareChance) == 0 {
		return randomReward(stall.Rare)
	}
	return randomReward(stall.Rewards)
}

// hiddenFromGuards answers whether another character shares
// the player's tile and blocks line of sight
// (hiddenFromGuards, Stalls.Thieving.js:268-271): standing
// under the baker is the bakery stalls' documented safe spot.
func hiddenFromGuards(nearby []*game.NPC, player *game.Player) bool {
	for _, npc := range nearby {
		if npc != nil && npcHitpoints(npc) > 0 && npc.Location() == player.Location() {
			return true
		}
	}
	return false
}

// stallWatchRequest is the "thieving:stall-watch" query
// (caughtStealing, Stalls.Thieving.js:276-279): content may
// keep the thief from being caught by setting Unseen.
type stallWatchRequest struct {
	Player *game.Player
	Object plugins.GameObject
	Unseen bool
}

// caughtStealing runs the guard lookout (caughtStealing,
// Stalls.Thieving.js:276-296): a stall always succeeds
// unless a guard or its owner can see the thief. The lookout
// shouts (except a silent guard dog) and the nearest guard
// attacks.
func (s *shared) caughtStealing(player *game.Player, stall *stallRow, object plugins.GameObject) bool {
	if player == nil || stall == nil || s == nil {
		return false
	}
	watch := &stallWatchRequest{Player: player, Object: object}
	if s.emit != nil {
		s.emit("thieving:stall-watch", watch)
	}
	if watch.Unseen {
		return false
	}
	nearby := s.npcsNear(player.Location(), lookoutRadius, player.PrivateArea())
	guarding := func(npc *game.NPC) bool {
		if stallGuards[npcName(npc)] {
			return true
		}
		for _, name := range stall.Guards {
			if strings.ToLower(name) == npcName(npc) {
				return true
			}
		}
		return false
	}
	var guards []*game.NPC
	if !hiddenFromGuards(nearby, player) {
		for _, npc := range nearby {
			if npc != nil && guarding(npc) && npcAttackable(npc) && npcHitpoints(npc) > 0 && npc.GetCombat().Target() == nil {
				guards = append(guards, npc)
			}
		}
	}
	seesPlayer := func(npc *game.NPC) bool {
		if npc == nil {
			return false
		}
		return game.WithinApproachDistance(newNPCCombatant(npc), player.Location(), lookoutRadius)
	}
	var lookout *game.NPC
	for _, npc := range guards {
		if npc.Location() != player.Location() && seesPlayer(npc) {
			lookout = npc
			break
		}
	}
	if lookout == nil {
		for _, npc := range nearby {
			if npc == nil || npcHitpoints(npc) <= 0 {
				continue
			}
			owner := false
			for _, name := range stall.Owners {
				if name == npcDisplayName(npc) {
					owner = true
					break
				}
			}
			if !owner {
				continue
			}
			if stall.SafeUnderOwner && npc.Location() == player.Location() {
				continue
			}
			if seesPlayer(npc) {
				lookout = npc
				break
			}
		}
	}
	if lookout == nil {
		return false
	}
	if !silentGuards[npcName(lookout)] {
		lookout.ForceChat("Hey! Get your hands off there!")
	}
	var guard *game.NPC
	for _, g := range guards {
		if g == lookout {
			guard = lookout
			break
		}
	}
	if guard == nil && len(guards) > 0 {
		guard = guards[0]
	}
	if guard != nil {
		guard.GetCombat().Attack(&player.Mobile)
	}
	return true
}

// syncTheft syncs one market-thief varbit (syncTheft,
// Stalls.Thieving.js:298-301): a varbit the cache does not
// have is skipped (the TS null guard).
func (s *shared) syncTheft(player *game.Player, key string, value int) {
	if s == nil || s.tables == nil || player == nil || key == "" {
		return
	}
	id, ok := s.tables.MarketThiefVarbits[key]
	if !ok || id <= 0 {
		return
	}
	s.setVarbit(player, id, value)
}

// theftRecord reads the theft attribute as theft-key ->
// varbit keys, normalizing both the written shape
// (map[string][]string) and the save round-trip shape
// (map[string]any of []any).
func theftRecord(player *game.Player) map[string][]string {
	if player == nil {
		return map[string][]string{}
	}
	out := map[string][]string{}
	switch v := player.GetAttribute(theftAttribute).(type) {
	case map[string][]string:
		for key, bits := range v {
			out[key] = append([]string{}, bits...)
		}
	case map[string]any:
		for key, bits := range v {
			switch list := bits.(type) {
			case []string:
				out[key] = append([]string{}, list...)
			case []any:
				for _, bit := range list {
					if str, ok := bit.(string); ok {
						out[key] = append(out[key], str)
					}
				}
			}
		}
	}
	return out
}

// setTheftRecord writes the theft attribute (nil when empty,
// as TS writes null).
func setTheftRecord(player *game.Player, record map[string][]string) {
	if player == nil {
		return
	}
	if len(record) == 0 {
		player.SetAttribute(theftAttribute, nil)
		return
	}
	player.SetAttribute(theftAttribute, record)
}

// theftVarbitKey is the varbit key a theft syncs
// (theftVarbitKey, Stalls.Thieving.js:308-310): the regional
// key for the stall's loc (already resolved to the object id
// at Load), else the stall's own theft key.
func (s *shared) theftVarbitKey(objectID int, stall *stallRow) string {
	if s == nil || s.tables == nil || stall == nil {
		return ""
	}
	if key, ok := s.tables.RegionalTheftKey[objectID]; ok {
		return key
	}
	return stall.Theft
}

// rememberTheft records a theft (rememberTheft,
// Stalls.Thieving.js:318-337): the theft key's varbit list
// grows, the varbits sync to 1, and a timer —
// (minutes ?? 10) * 100 ticks — clears the key and syncs
// the varbits back to 0. The Wiki's consecutive-minutes rule
// restarts on logout (the timers stop there; login re-arms
// them).
func (s *shared) rememberTheft(player *game.Player, stall *stallRow, varbitKey string) {
	if player == nil || stall == nil || stall.Theft == "" {
		return
	}
	record := theftRecord(player)
	varbits := record[stall.Theft]
	if varbitKey != "" {
		found := false
		for _, bit := range varbits {
			if bit == varbitKey {
				found = true
				break
			}
		}
		if !found {
			varbits = append(varbits, varbitKey)
		}
	}
	record[stall.Theft] = varbits
	setTheftRecord(player, record)
	if s.theftTimers[player] == nil {
		s.theftTimers[player] = map[string]*game.Task{}
	}
	if old, ok := s.theftTimers[player][stall.Theft]; ok && old != nil {
		old.Stop()
	}
	for _, bit := range varbits {
		s.syncTheft(player, bit, 1)
	}
	key := stall.Theft
	bits := append([]string{}, varbits...)
	minutes := stall.minutes()
	task := game.NewTask(minutes*100, func(cycle int64) bool {
		record := theftRecord(player)
		delete(record, key)
		setTheftRecord(player, record)
		delete(s.theftTimers[player], key)
		for _, bit := range bits {
			s.syncTheft(player, bit, 0)
		}
		return true
	})
	task.Key = player
	s.theftTimers[player][key] = task
	s.schedule(task)
}

// stopTheftTimers stops a player's theft timers
// (stopTheftTimers, Stalls.Thieving.js:312-315).
func (s *shared) stopTheftTimers(player *game.Player) {
	if player == nil || s == nil {
		return
	}
	for _, task := range s.theftTimers[player] {
		if task != nil {
			task.Stop()
		}
	}
	delete(s.theftTimers, player)
}

// stallLogin re-arms the theft timers still in the attribute
// (login, Stalls.Thieving.js:339-343).
func (s *shared) stallLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return
	}
	record := theftRecord(event.Player)
	for _, stall := range s.tables.Stalls {
		if stall.Theft != "" {
			if _, ok := record[stall.Theft]; ok {
				s.rememberTheft(event.Player, stall, "")
			}
		}
	}
}

// stallLogout stops the theft timers and clears the
// per-player state (logout, Stalls.Thieving.js:345-347, plus
// the shared logout).
func (s *shared) stallLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil || s == nil {
		return
	}
	s.stopTheftTimers(event.Player)
	s.logout(event.Player)
}

// merchantInteraction is the marked merchant's Talk-to / Trade
// (merchantInteraction, Stalls.Thieving.js:349-361): the
// accusation, "Guards guards!" two ticks later, and a nearby
// guard attacks.
func (s *shared) merchantInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil || s == nil || s.tables == nil {
		return false
	}
	name := event.DefinitionName
	var stall *stallRow
	for _, row := range s.tables.Stalls {
		if !row.MarksMerchant {
			continue
		}
		for _, owner := range row.Owners {
			if owner == name {
				stall = row
				break
			}
		}
		if stall != nil {
			break
		}
	}
	if stall == nil {
		return false
	}
	record := theftRecord(event.Player)
	if _, marked := record[stall.Theft]; !marked {
		return false
	}
	if name == "Fortunato" {
		event.NPC.ForceChat("You're the thief who stole from me!")
	} else {
		event.NPC.ForceChat("You're the one who stole something from me!")
	}
	npc := event.NPC
	s.later(2, func() {
		if npc.IsRegistered() {
			npc.ForceChat("Guards guards!")
		}
	})
	player := event.Player
	for _, other := range s.npcsNear(player.Location(), lookoutRadius, player.PrivateArea()) {
		if other == nil || !stallGuards[npcName(other)] || !npcAttackable(other) || npcHitpoints(other) <= 0 || other.GetCombat().Target() != nil {
			continue
		}
		other.GetCombat().Attack(&player.Mobile)
		break
	}
	return true
}

// inMonkeyForm answers whether the player is in monkey form
// (inMonkeyForm, Stalls.Thieving.js:410-414): the
// "greegree:form" query. No Go answerer exists, so it reads
// false (fail-open).
func (s *shared) inMonkeyForm(player *game.Player) bool {
	if player == nil {
		return false
	}
	req := &GreegreeFormRequest{Player: player}
	if s.emit != nil {
		s.emit("greegree:form", req)
	}
	return req.Form != ""
}

// stealFromClothesStall is the clothes stall's refusal
// (stealFromClothesStall, Stalls.Thieving.js:416-418).
func (s *shared) stealFromClothesStall(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	message(event.Player, clothesStallMessage)
	return true
}

// finishTheft resolves a theft a tick after the click
// (finishTheft, Stalls.Thieving.js:420-455): the full-inventory
// recheck, the Ape Atoll chart miss (no stun), the reward
// roll, the XP, the line, the merchant marking, the
// thieving:success emit, depletion (unless a consumer keeps
// the stall stocked), and the thieving:done emit — a repeat
// only while the player stands where they stole from.
func (s *shared) finishTheft(event *plugins.ObjectInteractionEvent, stall *stallRow, from game.Location) {
	player := event.Player
	object := event.Object
	if object == nil || player == nil || stall == nil || s == nil || s.tables == nil {
		return
	}
	// TS also returns when the object's private area is
	// destroyed (finishTheft, :421); Go has no destroyed-area
	// query — a destroyed area resolves to nil for the
	// player — and the finish runs one tick after the click,
	// so the check is dropped.
	if player.Inventory().IsFull() {
		player.Inventory().Full()
		return
	}
	if stall.Success != [2]int{0, 0} && rand.Float64() >= knockoutChance(stall.Success[0], stall.Success[1], thievingLevel(player)) {
		message(player, missedTheftMessage)
		return
	}
	reward := rollStall(stall)
	if reward.ID > 0 {
		// storage:gather has no Go answerer; the whole reward
		// lands in the inventory.
		player.Inventory().Add(game.NewItem(reward.ID, reward.Amount), true)
	}
	grantXp(player, stall.XPTenths, 1)
	line := reward.Line
	if line == "" {
		line = stealLine(player.ItemName(reward.ID))
	}
	spam(player, line)
	if stall.MarksMerchant {
		s.rememberTheft(player, stall, s.theftVarbitKey(event.ObjectID, stall))
	}
	if s.emit != nil {
		s.emit("thieving:success", &ThievingSuccessEvent{Player: player, Skill: game.SkillThieving, PetBase: stall.PetBase, Method: "stall", Target: event.Definition.Name(), Stall: stall.Name, ItemID: reward.ID, Location: event.Location})
	}
	ticks := stall.RespawnTicks
	if event.ObjectID == s.tables.BakeryStall2ID {
		ticks = 16
	}
	depletion := &DepleteStallRequest{Player: player, Object: object}
	if s.emit != nil {
		s.emit("thieving:deplete-stall", depletion)
	}
	if !depletion.Handled && stall.Depletes {
		s.depleteStall(event, ticks)
	}
	done := &ThievingDoneEvent{Player: player, Kind: "stall", NPC: nil, Succeeded: true}
	if s.emit != nil {
		s.emit("thieving:done", done)
	}
	if done.Again && player.Location() == from {
		task := game.NewTask(1, func(cycle int64) bool {
			if player.Location() == from && !player.MovementQueue().IsMovementBlocked() {
				s.stealFromStallRepeat(event, stall, from)
			}
			return true
		})
		task.Key = player.Index
		s.schedule(task)
	}
}

// stealFromStallRepeat re-runs a repeating theft on the same
// tile (the thieving:done repeat in finishTheft).
func (s *shared) stealFromStallRepeat(event *plugins.ObjectInteractionEvent, stall *stallRow, from game.Location) {
	if event == nil || event.Player == nil {
		return
	}
	repeat := *event
	s.stealFromStallInternal(&repeat, stall, from, true)
}

// stealFromStall is the Steal-from object handler
// (handleStealFromStall, Stalls.Thieving.js:457-499).
func (s *shared) stealFromStall(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	stall := s.tables.stallFor(event.ObjectID, event.Definition.Name())
	if stall == nil {
		return false
	}
	// Other objects share the wine stall's name, including its
	// clickable empty version.
	if event.Definition.Name() == "Market stall" && event.ObjectID != s.tables.MarketStall14ID {
		return false
	}
	return s.stealFromStallInternal(event, stall, event.Player.Location(), false)
}

// stealFromStallInternal runs the steal attempt; repeat
// skips the click-delay gate.
func (s *shared) stealFromStallInternal(event *plugins.ObjectInteractionEvent, stall *stallRow, from game.Location, repeat bool) bool {
	player := event.Player
	if _, depleted := s.depleted[event.Object.Location()]; depleted {
		return true
	}
	if stall.HumanOnly && s.inMonkeyForm(player) {
		message(player, monkeyFormMessage)
		return true
	}
	if thievingLevel(player) < stall.Level {
		message(player, "You need a Thieving level of at least "+strconv.Itoa(stall.Level)+" to do this.")
		return true
	}
	delay := stall.StealDelayMs
	if delay <= 0 {
		delay = stealDelayMs
	}
	if !repeat && !player.ClickDelayElapsed(delay) {
		return true
	}
	if player.Inventory().IsFull() {
		player.Inventory().Full()
		return true
	}
	loc := event.Object.Location()
	player.SetPositionToFace(&loc)
	if stall.AttemptMessage != "" {
		spam(player, stall.AttemptMessage)
	}
	if s.caughtStealing(player, stall, event.Object) {
		return true
	}
	player.ResetClickDelay()
	animate(player, s.tables.PickupSeqID, 0)
	game.SendSound(player, game.NewSound(thievingSound, 10, 0, 0))
	finish := *event
	task := game.NewTask(1, func(cycle int64) bool {
		s.finishTheft(&finish, stall, from)
		return true
	})
	task.Key = player
	s.schedule(task)
	return true
}

// depletedStall is one depleted stall: the original object
// and its empty replacement, by tile (both are the plugins
// GameObject interface the object manager speaks; the
// replacement is a *game.GameObject built by NewGameObject).
type depletedStall struct {
	original plugins.GameObject
	empty    plugins.GameObject
}

// depleteStall swaps in the empty stall (depleteStall,
// Stalls.Thieving.js:248-262): the empty counterpart
// preserves each market's stall model and footprint. The
// respawn swaps the original back after ticks.
func (s *shared) depleteStall(event *plugins.ObjectInteractionEvent, ticks int) {
	if s == nil || s.api == nil || event == nil || event.Object == nil {
		return
	}
	loc := event.Location
	if _, ok := s.depleted[loc]; ok {
		return
	}
	emptyID, ok := s.tables.EmptyStallByID[event.ObjectID]
	if !ok {
		emptyID = s.tables.EmptyStallDefaultID
	}
	empty := game.NewGameObject(emptyID, loc, event.Object.Type(), event.Object.Face(), event.Player.PrivateArea())
	manager := s.api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.ReplaceInPlace(event.Object, empty)
	s.depleted[loc] = &depletedStall{original: event.Object, empty: empty}
	s.later(ticks, func() {
		state, ok := s.depleted[loc]
		if !ok {
			return
		}
		delete(s.depleted, loc)
		if manager == nil {
			return
		}
		manager.ReplaceInPlace(state.empty, state.original)
	})
}
