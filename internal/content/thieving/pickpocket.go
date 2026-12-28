package thieving

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pickpocket (Pickpocket.Thieving.js, 591 lines): the target
// lookup, the click gates, the attempt + caught tasks, the
// loot roll / give, the gloves + necklace wear and Check, and
// the repeat.
//
// Deviations (plan §1.5/§6):
// - The repeat's `player.getInteractingMobile() === npc` check
//   has no Go equivalent (no player interaction state in Go):
//   the repeat fires when a thieving:done consumer sets
//   Again, guarded by latestAttempt ownership and by the
//   keyed repeat task (any walk/click cancels the chain, as
//   in TS).
// - Go's StunTicks skips the stun graphic, so the caught
//   stun shows no graphic.
// - Fractional XP truncates (14.5 → 14), the Herblore gap 38
//   class.
// - `storage:gather` / `seed-box:gather` / `rune-pouch:gather`
//   / `loot-tracker:add-npc` have no Go answerers, so gems,
//   seeds and runes always land in the inventory.

const (
	// defaultCatchLine is the NPC's line when the target has
	// no catch line (DEFAULT_CATCH_LINE).
	defaultCatchLine = "What do you think you're doing?"
	// clueLine is the line a stolen clue scroll is announced
	// with (CLUE_LINE).
	clueLine = "You steal a clue scroll."
	// unconsciousPickpocketAnimation is the animation of a
	// pickpocket on an unconscious target
	// (UNCONSCIOUS_PICKPOCKET_ANIMATION).
	unconsciousPickpocketAnimation = 827
)

// pickpocketAttempt is one admitted attempt: the task TS keeps
// in latestAttempt (Pickpocket.Thieving.js:79), with the
// rolled outcome and the tick count the delayed-success
// workman needs.
type pickpocketAttempt struct {
	task      *game.Task
	npc       *game.NPC
	target    *targetRow
	name      string
	event     *plugins.NpcInteractionEvent
	succeeded *bool
	ticks     int
}

// messageName names the NPC in the attempt / fail / success
// lines (messageName, Pickpocket.Thieving.js:131-136):
// messageNames by id or name, else proper names, else
// "the <messageName|name>".
func messageName(target *targetRow, npcName string, npcID int) string {
	if target == nil {
		return "the " + strings.ToLower(npcName)
	}
	if named, ok := target.MessageNames[itoa(npcID)]; ok && named != "" {
		return named
	}
	if named, ok := target.MessageNames[npcName]; ok && named != "" {
		return named
	}
	if target.ProperNames {
		return npcName
	}
	name := target.MessageName
	if name == "" {
		name = strings.ToLower(npcName)
	}
	return "the " + name
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// say sends a pickpocket line on the target's channel
// (say, Pickpocket.Thieving.js:138-141): the "game" channel
// (the Digsite workman) is a plain message, anything else is
// spam.
func say(target *targetRow, player *game.Player, text string) {
	if target != nil && target.Channel == "game" {
		message(player, text)
		return
	}
	spam(player, text)
}

// requirementMessage answers the quest / fire-cape gate
// (requirementMessage, Pickpocket.Thieving.js:186-193).
func requirementMessage(s *shared, player *game.Player, target *targetRow) string {
	if target == nil {
		return ""
	}
	if target.QuestKey != "" && !questComplete(s, player, target.QuestKey) {
		return "You need to complete " + target.QuestName + " before you can do that."
	}
	if target.Requirement == "fireCape" && !hasFireCape(player) {
		return "You need a fire cape to do that."
	}
	return ""
}

// onlyPouchLoot answers whether a target can only ever give
// coins as its pouch (onlyPouchLoot,
// Pickpocket.Thieving.js:196-199).
func onlyPouchLoot(s *shared, target *targetRow) bool {
	if s == nil || s.tables == nil || target == nil || target.CoinPouchID == 0 {
		return false
	}
	for _, row := range s.tables.LootByTarget[target.Key] {
		if row.ID != s.tables.CoinsID {
			return false
		}
	}
	return true
}

// tableRate is the rate of one table entry (tableRate,
// Pickpocket.Thieving.js:201-209): the farming rate scales
// with the Farming max level capped at 85, the
// rateAfterQuest applies after the loot quest, else the plain
// rate.
func tableRate(s *shared, player *game.Player, target *targetRow, entry *lootRow) float64 {
	if entry == nil {
		return 0
	}
	if entry.FarmingRateBase != 0 || entry.FarmingRatePerLevel != 0 {
		farming := 0
		if player != nil && player.Skills() != nil {
			farming = player.Skills().MaxLevel(game.SkillFarming)
		}
		if farming > 85 {
			farming = 85
		}
		return entry.FarmingRateBase + entry.FarmingRatePerLevel*float64(farming)
	}
	if entry.RateAfterQuest != "" && target != nil && target.LootQuestKey != "" && questComplete(s, player, target.LootQuestKey) {
		return rateOf(entry.RateAfterQuest)
	}
	return rateOf(entry.Rate)
}

// ownsClue answers whether the player holds a clue of a tier,
// in any form, carried or banked (ownsClue,
// Pickpocket.Thieving.js:211-217): one clue of each tier at a
// time.
func ownsClue(player *game.Player, tier string) bool {
	if player == nil || tier == "" {
		return false
	}
	names := map[string]bool{
		"clue scroll (" + tier + ")": true,
		"clue bottle (" + tier + ")": true,
		"clue nest (" + tier + ")":   true,
		"scroll box (" + tier + ")":  true,
	}
	holds := func(items []game.Item) bool {
		for _, item := range items {
			if item.Amount() > 0 && item.ID() > 0 && names[strings.ToLower(player.ItemName(item.ID()))] {
				return true
			}
		}
		return false
	}
	if holds(player.Inventory().Items()) {
		return true
	}
	for tab := 0; tab < player.BankCount(); tab++ {
		if holds(player.Bank(tab).Items()) {
			return true
		}
	}
	return false
}

// rolledLoot is one rolled loot item, with the fields its line
// needs (rolled, Pickpocket.Thieving.js:150-155).
type rolledLoot struct {
	id        int
	amount    int
	clue      string
	steal     any
	stealName string
	name      string
}

// rollLoot is the loot of one successful pickpocket (rollLoot,
// Pickpocket.Thieving.js:219-232): always first, then first
// in order (a clue while holding one of that tier gives
// nothing — the roll stops there), then one weighted table
// pick.
func rollLoot(s *shared, player *game.Player, target *targetRow) []rolledLoot {
	if s == nil || s.tables == nil || target == nil {
		return nil
	}
	rows := s.tables.LootByTarget[target.Key]
	var loot []rolledLoot
	rollEntry := func(entry *lootRow) rolledLoot {
		return rolledLoot{
			id: entry.ID, amount: rollAmount(entry.Amount),
			clue: entry.Clue, steal: entry.Steal,
			stealName: entry.StealName, name: entry.Name,
		}
	}
	for _, entry := range rows {
		if entry.Section == "always" {
			loot = append(loot, rollEntry(entry))
		}
	}
	for _, entry := range rows {
		if entry.Section != "first" {
			continue
		}
		if rand.Float64() >= rateOf(entry.Rate) {
			continue
		}
		if entry.Clue != "" {
			if ownsClue(player, entry.Clue) {
				return loot
			}
			scroll, box := s.tables.ClueItems(entry.Clue)
			id := scroll
			if questComplete(s, player, "x_marks_the_spot") {
				id = box
			}
			return append(loot, rolledLoot{id: id, amount: 1, clue: entry.Clue})
		}
		return append(loot, rollEntry(entry))
	}
	pick := rand.Float64()
	for _, entry := range rows {
		if entry.Section != "table" {
			continue
		}
		pick -= tableRate(s, player, target, entry)
		if pick < 0 {
			return append(loot, rollEntry(entry))
		}
	}
	return loot
}

// rogueDoubleChance is the rogue double-loot chance
// (rogueDoubleChance, Pickpocket.Thieving.js:234-237): 15%
// per piece, 5/5 always doubles.
func rogueDoubleChance(player *game.Player) float64 {
	pieces := 0
	for i, slot := range rogueSlots {
		if wornName(player, slot) == roguePieces[i] {
			pieces++
		}
	}
	if pieces == len(roguePieces) {
		return 1
	}
	return float64(pieces) * rogueChancePerPiece
}

// lootLine is the line a piece of loot is announced with, or
// "" (lootLine, Pickpocket.Thieving.js:144-148).
func lootLine(target *targetRow, given rolledLoot) string {
	if given.clue != "" {
		return clueLine
	}
	if given.steal != nil {
		switch steal := given.steal.(type) {
		case string:
			return steal
		case []string:
			if given.amount == 1 {
				return steal[0]
			}
			return steal[1]
		}
	}
	if target == nil || target.LootLines != "count" || given.name == "" {
		return ""
	}
	name := given.stealName
	if name == "" {
		name = strings.ToLower(given.name[:1]) + given.name[1:]
	}
	plural := "s"
	if given.amount == 1 {
		plural = ""
	}
	return "You steal " + itoa(given.amount) + " " + name + plural + "."
}

// giveLoot hands the loot over (giveLoot,
// Pickpocket.Thieving.js:246-282): coins as the target's coin
// pouch (a doubled pouch pays one pouch plus its coins
// directly, rolled like an opened pouch), the rogue outfit
// may double it, and content's multiplier multiplies it
// again. Clues are never more. What the inventory has no
// room for falls to the floor (forceAdd). The storage /
// seed-box / rune-pouch gathers have no Go answerers, so
// everything lands in the inventory. Returns the loot as
// given (amounts doubled), for its lines.
func giveLoot(s *shared, player *game.Player, target *targetRow, loot []rolledLoot, multiplier int) []rolledLoot {
	if player == nil || target == nil {
		return nil
	}
	times := 1
	if rand.Float64() < rogueDoubleChance(player) {
		times = 2
	}
	if multiplier > 1 {
		times *= multiplier
	}
	var given []rolledLoot
	for _, item := range loot {
		if item.id == s.tables.CoinsID && target.CoinPouchID != 0 {
			// The full-inventory check ran at the click; worn
			// gear taken off before this resolves can fill
			// the last slot, so the pouch force-adds.
			forceAdd(player, target.CoinPouchID, 1)
			coins := 0
			for extra := 1; extra < times; extra++ {
				coins += pouchCoins(s, target.CoinPouchID)
			}
			if coins > 0 {
				forceAdd(player, s.tables.CoinsID, coins)
			}
			given = append(given, rolledLoot{id: target.CoinPouchID, amount: 1})
			continue
		}
		total := item.amount
		if item.clue == "" {
			total = item.amount * times
		}
		forceAdd(player, item.id, total)
		given = append(given, rolledLoot{id: item.id, amount: total, clue: item.clue, steal: item.steal, stealName: item.stealName, name: item.name})
	}
	return given
}

// pouchCoins rolls the coins in one pouch of a kind
// (pouchCoins, Pickpocket.Thieving.js:552-555).
func pouchCoins(s *shared, pouchID int) int {
	if s == nil || s.tables == nil {
		return 0
	}
	coins, ok := s.tables.PouchCoins[pouchID]
	if !ok {
		return 0
	}
	return rollAmount(coins)
}

// succeed resolves a successful pickpocket (succeed,
// Pickpocket.Thieving.js:362-381): the animation, the loot
// (content may change it via thieving:loot or multiply it),
// the success line, the loot lines, the sound, the XP, and
// the thieving:success emit. The loot-tracker emit has no Go
// consumers.
func (s *shared) succeed(player *game.Player, npc *game.NPC, target *targetRow, name string, npcID int) {
	anim := thievingAnimation
	if target != nil && target.PickpocketAnimation != 0 {
		anim = target.PickpocketAnimation
	}
	animate(player, anim, 0)
	lootReq := &ThievingLootRequest{Player: player, NPC: npc, Target: targetName(target), Loot: rollLoot(s, player, target), Multiplier: 1}
	if s.emit != nil {
		s.emit("thieving:loot", lootReq)
	}
	say(target, player, successLine(target, name))
	given := giveLoot(s, player, target, lootReq.Loot, lootReq.Multiplier)
	for _, item := range given {
		if line := lootLine(target, item); line != "" {
			say(target, player, line)
		}
	}
	sound(player, pickpocketSound)
	if s.emit != nil {
		s.emit("loot-tracker:add-npc", &LootTrackerAddRequest{Player: player, NpcID: npcID, Items: givenItems(given)})
	}
	grantXp(player, target.XPTenths, 1)
	if s.emit != nil {
		s.emit("thieving:success", &ThievingSuccessEvent{Player: player, Skill: game.SkillThieving, PetBase: target.PetBase, Method: "pickpocket", Target: targetName(target)})
	}
}

func targetName(target *targetRow) string {
	if target == nil {
		return ""
	}
	return target.Name
}

func successLine(target *targetRow, name string) string {
	if target != nil && target.SuccessLine != "" {
		return target.SuccessLine
	}
	return "You pick " + name + "'s pocket."
}

func givenItems(given []rolledLoot) [][2]int {
	var items [][2]int
	for _, item := range given {
		items = append(items, [2]int{item.id, item.amount})
	}
	return items
}

// fail resolves a caught pickpocket (fail,
// Pickpocket.Thieving.js:374-384): Shadow Veil first — a
// veiled player is not noticed at all (no fail line, no
// gloves wear, no caught task) — then the fail line, the
// NPC's catch line, the gloves wear, and the caught task.
// The dodgy necklace rolls later, in the caught task, as
// TS orders it (the veil is rolled before the necklace,
// Pickpocket.Thieving.js:44).
func (s *shared) fail(player *game.Player, npc *game.NPC, target *targetRow, name string) {
	if shadowVeilProtects(s, player) {
		message(player, "Your shadow veil prevents you from being noticed.")
		return
	}
	say(target, player, "You fail to pick "+name+"'s pocket.")
	if npc != nil {
		line := defaultCatchLine
		if target != nil {
			if l, ok := target.CatchLines[itoa(npc.ID)]; ok && l != "" {
				line = l
			} else if target.CatchLine != "" {
				line = target.CatchLine
			}
		}
		npc.ForceChat(line)
	}
	wearOutGloves(player)
	s.caughtAt[player] = s.cycle()
	s.schedule(newCaughtTask(s, player, npc, target))
}

// newCaughtTask builds the caught task (caughtTask,
// Pickpocket.Thieving.js:395-435): unkeyed, delay 1 — a new
// click must not cancel a resolving attempt. First execute
// (a tick after the failure): the NPC turns and strikes, the
// player blocks, the stun sound, and the 9-tick stun starts.
// Second execute: "You've been stunned!" and the stun damage
// (unless painless).
func newCaughtTask(s *shared, player *game.Player, npc *game.NPC, target *targetRow) *game.Task {
	ct := &caughtTask{shared: s, player: player, npc: npc, target: target}
	task := game.NewTask(1, func(cycle int64) bool {
		if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
			delete(s.caughtAt, player)
			return true
		}
		if ct.stunned {
			spam(player, "You've been stunned!")
			if target == nil || !target.Painless {
				hit := game.NewHitDamage(rollAmount(target.StunDamage), game.HitMaskRed)
				s.stunHits[hit] = struct{}{}
				player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{hit})
			}
			return true
		}
		if npc != nil && npc.IsRegistered() {
			loc := player.Location()
			npc.SetPositionToFace(&loc)
			npc.PerformAnimation(npc.GetAttackAnim(&player.Mobile), 0)
		}
		if dodgyNecklaceProtects(player) {
			return true
		}
		animate(player, player.GetBlockAnim(), 0)
		sound(player, stunnedSound)
		game.StunTicks(&player.Mobile, pickpocketStunTicks, true, false)
		ct.stunned = true
		return false
	})
	ct.task = task
	return task
}

type caughtTask struct {
	shared  *shared
	player  *game.Player
	npc     *game.NPC
	target  *targetRow
	task    *game.Task
	stunned bool
}

// hitpoints reads the player's current Hitpoints, or 0
// without a skill manager (the herblore hitpoints helper).
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// glovesFailuresLeft is the gloves' remaining failures
// (glovesFailuresLeft, Pickpocket.Thieving.js:301-303).
func glovesFailuresLeft(player *game.Player) int {
	return glovesOfSilenceFailures - attrInt(player, glovesOfSilenceAttribute)
}

var glovesCondition = [][2]any{
	{glovesOfSilenceFailures, "Your gloves are new."},
	{34, "Your gloves are in good condition."},
	{20, "Your gloves are starting to look quite shabby."},
	{10, "Your gloves are starting to need repair."},
	{2, "Your gloves are in need of repair!"},
	{1, "Your gloves are about to fall apart!"},
}

// checkGloves is the gloves' Check action (checkGloves,
// Pickpocket.Thieving.js:305-308).
func (s *shared) checkGloves(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	left := glovesFailuresLeft(event.Player)
	line := glovesCondition[len(glovesCondition)-1][1].(string)
	for _, row := range glovesCondition {
		if left >= row[0].(int) {
			line = row[1].(string)
			break
		}
	}
	message(event.Player, line)
	return true
}

// dodgyChargesLeft is the necklace's remaining charges
// (dodgyNecklaceCharges, Pickpocket.Thieving.js:311-314).
func dodgyChargesLeft(player *game.Player) int {
	if player == nil {
		return dodgyNecklaceCharges
	}
	if v, ok := player.GetAttribute(dodgyNecklaceAttribute).(int); ok {
		return v
	}
	return dodgyNecklaceCharges
}

// checkDodgyNecklace is the necklace's Check action
// (checkDodgyNecklace, Pickpocket.Thieving.js:316-319).
func (s *shared) checkDodgyNecklace(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	charges := dodgyChargesLeft(event.Player)
	plural := "s"
	if charges == 1 {
		plural = ""
	}
	message(event.Player, "Your dodgy necklace has "+itoa(charges)+" charge"+plural+" left.")
	return true
}

// wearOutGloves wears the gloves on a failure (wearOutGloves,
// Pickpocket.Thieving.js:321-336): one failure nearer 62
// breaks the pair; at 61 failures a chatbox warning.
func wearOutGloves(player *game.Player) {
	if player == nil || wornName(player, game.HandsSlot) != "gloves of silence" {
		return
	}
	failures := attrInt(player, glovesOfSilenceAttribute) + 1
	if failures < glovesOfSilenceFailures {
		setAttrInt(player, glovesOfSilenceAttribute, failures)
		if failures == glovesOfSilenceFailures-1 {
			message(player, "Your gloves of silence are going to fall apart!")
		}
		return
	}
	setAttrInt(player, glovesOfSilenceAttribute, 0)
	player.Equipment().Set(game.HandsSlot, game.NewItem(-1, 0))
	player.Equipment().RefreshItems()
	message(player, "Your gloves of silence have worn out.")
}

// shadowVeilProtects rolls Shadow Veil's avoid (fail,
// Pickpocket.Thieving.js:375: hasShadowVeil &&
// Math.random() < SHADOW_VEIL_CHANCE): 15% while the veil
// runs (arceuus:shadow-veil-until past the current cycle,
// ArceuusSpells.hasShadowVeil). Rolled before the dodgy
// necklace, which only rolls in the caught task.
func shadowVeilProtects(s *shared, player *game.Player) bool {
	if player == nil || attrCycle(player, game.ArceuusShadowVeilUntilAttribute) <= s.cycle() {
		return false
	}
	return rand.Float64() < shadowVeilChance
}

// attrCycle reads a cycle-valued player attribute as an
// int64: 0 when absent or of another shape (the Lunar
// attrCycle shape; attrInt reads only int, and the Arceuus
// stamps are int64 cycles).
func attrCycle(player *game.Player, key string) int64 {
	if player == nil {
		return 0
	}
	switch v := player.GetAttribute(key).(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// dodgyNecklaceProtects spends a necklace charge to avoid a
// stun (dodgyNecklaceProtects, Pickpocket.Thieving.js:338-351):
// 25%, one charge per stun it prevents; the last one crumbles
// it.
func dodgyNecklaceProtects(player *game.Player) bool {
	if player == nil || wornName(player, game.AmuletSlot) != "dodgy necklace" || rand.Float64() >= dodgyNecklaceChance {
		return false
	}
	charges := dodgyChargesLeft(player) - 1
	if charges <= 0 {
		setAttrInt(player, dodgyNecklaceAttribute, dodgyNecklaceCharges)
		player.Equipment().Set(game.AmuletSlot, game.NewItem(-1, 0))
		player.Equipment().RefreshItems()
		message(player, "Your dodgy necklace protects you. It then crumbles to dust.")
	} else {
		setAttrInt(player, dodgyNecklaceAttribute, charges)
		plural := "s"
		if charges == 1 {
			plural = ""
		}
		message(player, "Your dodgy necklace protects you. It has "+itoa(charges)+" charge"+plural+" left.")
	}
	return true
}

// pickpocket is the Pickpocket / Steal-from NPC handler
// (pickpocket, Pickpocket.Thieving.js:496-549). It returns
// false when no target resolves (the click falls through);
// once a target resolves the click is claimed, even when a
// gate refuses.
func (s *shared) pickpocket(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	return s.pickpocketAttempt(event.Player, event.NPC, event.NpcID, event.DefinitionName, event, false)
}

// pickpocketAttempt runs one pickpocket attempt (the
// pickpocket body after the target lookup). repeat skips the
// click-delay gate.
func (s *shared) pickpocketAttempt(player *game.Player, npc *game.NPC, npcID int, npcName string, event *plugins.NpcInteractionEvent, repeat bool) bool {
	if s == nil || s.tables == nil {
		return false
	}
	req := &PickpocketTargetRequest{
		Player: player, NPC: npc, NpcID: npcID,
		DefinitionName: npcName, PouchLimit: maxCoinPouches,
	}
	if event != nil {
		req.ClickType = event.ClickType
		req.Location = event.Location
		req.Action = event.Action
	}
	if s.emit != nil {
		s.emit("thieving:pickpocket-target", req)
	}
	target := req.Target
	if target == nil {
		target = s.tables.targetFor(npcName, npcID)
	}
	if target == nil {
		return false
	}
	if !repeat && !player.ClickDelayElapsed(pickpocketCooldownMs) {
		return true
	}
	name := messageName(target, npcName, npcID)
	if thievingLevel(player) < target.Level {
		mesbox(player, "You need level "+itoa(target.Level)+" thieving to pick "+name+"'s pocket.")
		return true
	}
	if missing := requirementMessage(s, player, target); missing != "" {
		message(player, missing)
		return true
	}
	// The stun's last tick still holds the player in place
	// but no longer stops a pickpocket.
	stunTicks := 0
	if player.GetTimers() != nil {
		stunTicks = player.GetTimers().GetTicks(game.TimerKeyStun)
	}
	if caught, ok := s.caughtAt[player]; ok && s.cycle()-caught < caughtHoldTicks || stunTicks > pickpocketStunTicks-pickpocketStunLockTicks {
		return true
	}
	if game.InCombat(&player.Mobile) {
		message(player, "You must wait a few seconds after being in combat to do this.")
		return true
	}
	if game.InCombat(&npc.Mobile) {
		message(player, "That npc is currently in combat and cannot be pickpocketed.")
		return true
	}
	pouches := 0
	if target.CoinPouchID != 0 {
		pouches = player.Inventory().GetAmount(target.CoinPouchID)
	}
	if !req.Unconscious && pouches >= max(1, req.PouchLimit) {
		message(player, "You need to empty your coin pouches before you can continue pickpocketing.")
		return true
	}
	if player.Inventory().IsFull() && !(pouches > 0 && onlyPouchLoot(s, target)) && !(req.Unconscious && player.Inventory().GetAmount(s.tables.CoinsID) > 0) {
		player.Inventory().Full()
		return true
	}

	if req.OnAttempt != nil {
		req.OnAttempt()
	}
	player.MovementQueue().Reset(true)
	loc := npc.Location()
	player.SetPositionToFace(&loc)
	say(target, player, attemptLine(target, name))
	player.ResetClickDelay()
	if npc.GetTimers() != nil {
		npc.GetTimers().Registers(game.TimerKeyAttackImmunity, 10)
	}
	// alwaysSucceeds lands every attempt as an unconscious
	// target does, coin pouches kept; chanceBonus raises the
	// success chance and painless stuns without the damage.
	rolled := *target
	if req.ChanceBonus > 0 || req.Painless {
		rolled.ChanceBonus = max(0, req.ChanceBonus)
		rolled.Painless = req.Painless
	}
	if req.Unconscious {
		rolled.Low, rolled.High = 256, 256
		rolled.CoinPouchID = 0
	} else if req.AlwaysSucceeds {
		rolled.Low, rolled.High = 256, 256
	}
	attempt := &pickpocketAttempt{npc: npc, target: &rolled, name: name, event: event}
	task := game.NewTask(1, func(cycle int64) bool {
		return s.resolveAttempt(attempt)
	})
	attempt.task = task
	s.latestAttempt[player] = attempt
	s.schedule(task)
	return true
}

func attemptLine(target *targetRow, name string) string {
	if target != nil && target.AttemptLine != "" {
		return target.AttemptLine
	}
	return "You attempt to pick " + name + "'s pocket."
}

// resolveAttempt executes one attempt tick (pickpocketTask,
// Pickpocket.Thieving.js:437-482): the success rolls once on
// the first execute; a success waits successTicks ticks (the
// workman: 3); a failure resolves at once. After the outcome
// the thieving:done emit runs, and a consumer-set Again
// repeats the attempt a tick later — guarded by
// latestAttempt ownership (the newest attempt owns the
// repeat) and by the keyed repeat task (any walk/click ends
// the chain).
func (s *shared) resolveAttempt(attempt *pickpocketAttempt) bool {
	player := attempt.event.Player
	npc := attempt.npc
	target := attempt.target
	if player == nil || !player.IsRegistered() || npc == nil || !npc.IsRegistered() || hitpoints(player) <= 0 {
		if s.latestAttempt[player] == attempt {
			delete(s.latestAttempt, player)
		}
		return true
	}
	if attempt.succeeded == nil {
		succeeded := rand.Float64() < successChance(s, player, target, target.ChanceBonus)
		attempt.succeeded = &succeeded
	}
	if *attempt.succeeded {
		attempt.ticks++
		if attempt.ticks < max(1, target.SuccessTicks) {
			return false
		}
	}
	if *attempt.succeeded {
		s.succeed(player, npc, target, attempt.name, attempt.event.NpcID)
	} else {
		s.fail(player, npc, target, attempt.name)
	}
	done := &ThievingDoneEvent{Player: player, Kind: "pickpocket", NPC: npc, Succeeded: *attempt.succeeded}
	if s.emit != nil {
		s.emit("thieving:done", done)
	}
	if s.latestAttempt[player] != attempt {
		return true
	}
	delete(s.latestAttempt, player)
	if done.Again {
		// The repeat is the player's action, keyed by their
		// index, so any click ends the chain; the walk-to
		// re-tries on arrival (pickpocketAgain,
		// Pickpocket.Thieving.js:484-490). The TS
		// getInteractingMobile() === npc check has no Go
		// equivalent (no player interaction state): the
		// keyed task + latestAttempt ownership is the
		// approximation (see the file header).
		event := attempt.event
		task := game.NewTask(1, func(cycle int64) bool {
			if player == nil || !player.IsRegistered() || npc == nil || !npc.IsRegistered() {
				return true
			}
			player.MovementQueue().WalkToEntity(game.NPCTarget(npc), func() {
				s.pickpocketAttempt(player, npc, event.NpcID, event.DefinitionName, event, true)
			})
			return true
		})
		task.Key = player.Index
		s.schedule(task)
		return true
	}
	loc := npc.Location()
	player.SetPositionToFace(&loc)
	return true
}

// pickpocketAgain re-tries a repeating pickpocket on arrival
// (pickpocketAgain, Pickpocket.Thieving.js:484-490).
func (s *shared) pickpocketAgain(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil {
		return
	}
	player := event.Player
	npc := event.NPC
	player.MovementQueue().WalkToEntity(game.NPCTarget(npc), func() {
		s.pickpocketAttempt(player, npc, event.NpcID, event.DefinitionName, event, true)
	})
}
