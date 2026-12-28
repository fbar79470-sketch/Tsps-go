// The celestial ring (CelestialRing.ShootingStars.js),
// from Dusuri's shop. Worn, charged or not (and the
// celestial signet), it gives an invisible +4 Mining boost
// to success rolls ("mining:level-boost"). Charged with
// stardust, one charge each, up to 10,000 ("Charge", or
// stardust used on it); "Uncharge" returns every charge
// as stardust; "Check" tells the charges. While charged,
// ores up to adamantite have a 1/10 chance of an extra
// ore, and each one mined spends a charge whether or not
// it procs; crashed stars spend none ("mining:extra-ore").
//
// The celestial signet is the same item plus the elven
// signet: sung at a singing bowl from a celestial ring, an
// elven signet, 1,000 stardust and 100 crystal shards at
// 70 Smithing and Crafting (boostable), 5,000 XP in each,
// 3 ticks. The helpers who sing for players under 70 are
// not modelled (as in TS).
//
// Go items are values, so where TS mutates the ring object
// in place this unit reads the item from its slot, changes
// the copy and writes it back (the crystal pickaxe
// precedent). The charge prompt captures the ring's
// container and slot and re-reads it when the amount
// lands: a ring equipped out of its slot while the prompt
// is open is no longer there to charge, exactly as TS's
// held() identity check refuses the left-behind ring.
package shootingstars

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// chargesMetaKey is CHARGES_META_KEY: the item meta key
// the charges ride in, as a bare number (TS
// setMetaValue(key, number)).
const chargesMetaKey = "celestial-ring:charges"

// singingAttribute is SINGING_ATTRIBUTE: set while a
// signet is being sung. Not persisted (TS does not
// persist it).
const singingAttribute = "celestial-signet:singing"

// charges reads an item's celestial charges
// (CelestialRing.charges): the saved value clamped to
// [0, maxCharges], else 0.
func charges(item game.Item) int {
	raw, ok := item.GetMetaValue(chargesMetaKey)
	if !ok {
		return 0
	}
	var saved float64
	if err := json.Unmarshal(raw, &saved); err != nil || math.IsNaN(saved) || math.IsInf(saved, 0) {
		return 0
	}
	value := int(math.Floor(saved))
	if value < 0 {
		return 0
	}
	if value > RingMaxCharges {
		return RingMaxCharges
	}
	return value
}

// setChargesMeta writes the charges meta (TS
// setMetaValue(key, value); undefined clears).
func setChargesMeta(item *game.Item, value int) {
	if value <= 0 {
		item.SetMetaValue(chargesMetaKey, nil)
		return
	}
	item.SetMetaValue(chargesMetaKey, json.RawMessage(strconv.Itoa(value)))
}

// isRingID reports whether id is a celestial ring or
// signet in either form.
func (s *stars) isRingID(id int) bool {
	if !s.tablesOK() {
		return false
	}
	switch id {
	case s.tables.RingUnchargedID, s.tables.RingChargedID, s.tables.SignetUnchargedID, s.tables.SignetChargedID:
		return true
	}
	return false
}

// isChargedRingID reports whether id is a charged form.
func (s *stars) isChargedRingID(id int) bool {
	return s.tablesOK() && (id == s.tables.RingChargedID || id == s.tables.SignetChargedID)
}

// chargedOf is the charged form of an uncharged ring id.
func (s *stars) chargedOf(id int) (int, bool) {
	switch id {
	case s.tables.RingUnchargedID:
		return s.tables.RingChargedID, true
	case s.tables.SignetUnchargedID:
		return s.tables.SignetChargedID, true
	}
	return 0, false
}

// unchargedOf is the uncharged form of a charged ring id.
func (s *stars) unchargedOf(id int) (int, bool) {
	switch id {
	case s.tables.RingChargedID:
		return s.tables.RingUnchargedID, true
	case s.tables.SignetChargedID:
		return s.tables.SignetUnchargedID, true
	}
	return 0, false
}

// noun is "ring" or "signet", for the messages
// (CelestialRing.noun).
func (s *stars) noun(itemID int) string {
	if s.tablesOK() && (itemID == s.tables.SignetChargedID || itemID == s.tables.SignetUnchargedID) {
		return "signet"
	}
	return "ring"
}

// wornRing is the ring-slot item, or an invalid item
// (CelestialRing.wornRing).
func wornRing(player *game.Player) game.Item {
	if player == nil || player.Equipment() == nil {
		return game.NewItem(-1, 0)
	}
	ring := player.Equipment().ItemAt(game.RingSlot)
	if ring.ID() <= 0 || !ring.IsValid() {
		return game.NewItem(-1, 0)
	}
	return ring
}

// refreshContainers refreshes the inventory and equipment
// (CelestialRing.refresh).
func refreshContainers(player *game.Player) {
	if player == nil {
		return
	}
	if inventory := player.Inventory(); inventory != nil {
		inventory.RefreshItems()
	}
	if equipment := player.Equipment(); equipment != nil {
		equipment.RefreshItems()
	}
}

// addBoost answers "mining:level-boost"
// (CelestialRing.addBoost): a worn ring or signet, charged
// or not, adds +4.
func (s *stars) addBoost(payload any) {
	request, ok := payload.(*mining.LevelBoostRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if ring := wornRing(request.Player); s.isRingID(ring.ID()) {
		request.Boost += RingBoost
	}
}

// extraOre answers "mining:extra-ore"
// (CelestialRing.extraOre): a charged worn ring gives
// ores up to adamantite a 1/10 extra ore, spending a
// charge per ore mined either way.
func (s *stars) extraOre(payload any) {
	request, ok := payload.(*mining.ExtraOreRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	player := request.Player
	ring := wornRing(player)
	if !s.isChargedRingID(ring.ID()) || request.RockLevel > ExtraOreMaxLevel {
		return
	}
	if s.roll()*ExtraOreChance < 1 {
		request.Bonuses = append(request.Bonuses, mining.ExtraOreBonus{})
	}
	left := charges(ring) - 1
	equipment := player.Equipment()
	if left > 0 {
		setChargesMeta(&ring, left)
		equipment.SetItem(game.RingSlot, ring)
		return
	}
	kind := s.noun(ring.ID())
	if uncharged, ok := s.unchargedOf(ring.ID()); ok {
		ring.SetID(uncharged)
	}
	setChargesMeta(&ring, 0)
	equipment.SetItem(game.RingSlot, ring)
	refreshContainers(player)
	player.SendMessage(fmt.Sprintf("Your celestial %s has run out of charges.", kind))
}

// ringRef locates one ring: its container (equipment or
// inventory), slot and the item id it held when captured.
type ringRef struct {
	worn   bool
	slot   int
	itemID int
}

// locateRing re-reads the ring at ref, reporting whether
// that very ring is still there (TS held(): the prompt
// outlives a slot change, so only a ring still carried in
// its slot charges).
func locateRing(player *game.Player, ref ringRef) (game.Item, bool) {
	if player == nil {
		return game.NewItem(-1, 0), false
	}
	var item game.Item
	if ref.worn {
		if player.Equipment() == nil {
			return item, false
		}
		item = player.Equipment().ItemAt(ref.slot)
	} else {
		if player.Inventory() == nil {
			return item, false
		}
		item = player.Inventory().ItemAt(ref.slot)
	}
	return item, item.ID() == ref.itemID && item.IsValid()
}

// writeRing writes item back to ref's slot.
func writeRing(player *game.Player, ref ringRef, item game.Item) {
	if player == nil {
		return
	}
	if ref.worn {
		if equipment := player.Equipment(); equipment != nil {
			equipment.SetItem(ref.slot, item)
		}
		return
	}
	if inventory := player.Inventory(); inventory != nil {
		inventory.SetItem(ref.slot, item)
	}
}

// refFromAction is the ring an item-action event clicked
// (the mining actionItem shape).
func refFromAction(event *plugins.PluginItemActionEvent) ringRef {
	return ringRef{
		worn:   event.InterfaceID == game.EquipmentInventoryInterfaceID,
		slot:   event.Slot,
		itemID: event.ItemID,
	}
}

// addCharges moves up to amount stardust from the
// inventory into the ring (CelestialRing.addCharges).
func (s *stars) addCharges(player *game.Player, ref ringRef, amount int) {
	ring, ok := locateRing(player, ref)
	if !ok {
		return
	}
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	room := RingMaxCharges - charges(ring)
	added := amount
	if carried := inventory.GetAmount(s.tables.StardustID); added > carried {
		added = carried
	}
	if added > room {
		added = room
	}
	if room <= 0 {
		player.SendMessage(fmt.Sprintf("Your celestial %s cannot hold any more charges.", s.noun(ring.ID())))
		return
	}
	if added <= 0 {
		player.SendMessage(fmt.Sprintf("You need stardust to charge the celestial %s.", s.noun(ring.ID())))
		return
	}
	inventory.DeleteNumber(s.tables.StardustID, added)
	if charged, ok := s.chargedOf(ring.ID()); ok {
		ring.SetID(charged)
	}
	setChargesMeta(&ring, charges(ring)+added)
	writeRing(player, ref, ring)
	refreshContainers(player)
	player.SendMessage(fmt.Sprintf("You add %s stardust to the %s. It has %s charges.",
		formatThousands(added), s.noun(ring.ID()), formatThousands(charges(ring))))
}

// charge is the Charge item action (CelestialRing.charge):
// the amount prompt, then addCharges.
func (s *stars) charge(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	player := event.Player
	ref := refFromAction(event)
	player.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { s.addCharges(player, ref, amount) },
	})
	sendAmountPrompt(player, "How much stardust would you like to add?")
	return true
}

// chargeWithStardust is stardust used on a ring
// (CelestialRing.chargeWithStardust).
func (s *stars) chargeWithStardust(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	var ref ringRef
	switch {
	case s.isRingID(event.UsedWithItemID):
		ref = ringRef{slot: event.UsedWithItemSlot, itemID: event.UsedWithItemID}
	case s.isRingID(event.UsedItemID):
		ref = ringRef{slot: event.UsedItemSlot, itemID: event.UsedItemID}
	default:
		return false
	}
	player := event.Player
	player.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { s.addCharges(player, ref, amount) },
	})
	sendAmountPrompt(player, "How much stardust would you like to add?")
	return true
}

// check is the Check item action (CelestialRing.check).
func (s *stars) check(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	item, ok := locateRing(event.Player, refFromAction(event))
	if !ok {
		return false
	}
	event.Player.SendMessage(fmt.Sprintf("Your celestial %s has %s charges.", s.noun(item.ID()), formatThousands(charges(item))))
	return true
}

// uncharge is the Uncharge item action
// (CelestialRing.uncharge): every charge back as
// stardust.
func (s *stars) uncharge(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	player := event.Player
	ref := refFromAction(event)
	item, ok := locateRing(player, ref)
	if !ok {
		return false
	}
	left := charges(item)
	inventory := player.Inventory()
	if inventory == nil {
		return true
	}
	if left > 0 && inventory.GetAmount(s.tables.StardustID) <= 0 && inventory.GetFreeSlots() <= 0 {
		inventory.Full()
		return true
	}
	kind := s.noun(item.ID())
	if uncharged, ok := s.unchargedOf(item.ID()); ok {
		item.SetID(uncharged)
	}
	setChargesMeta(&item, 0)
	writeRing(player, ref, item)
	if left > 0 {
		inventory.Adds(s.tables.StardustID, left)
	}
	refreshContainers(player)
	player.SendMessage(fmt.Sprintf("You remove %s stardust from the %s.", formatThousands(left), kind))
	return true
}

// sendAmountPrompt sends the enter-amount prompt frame
// (TS sendEnterAmountPrompt: client script 108).
func sendAmountPrompt(player *game.Player, prompt string) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(clientScriptSender); ok {
		sender.SendClientScript(108, game.ClientScriptString(prompt))
	}
}

// formatThousands renders an int with en-US grouping
// (toLocaleString("en-US"); the mining formatThousands
// shape).
func formatThousands(n int) string {
	text := strconv.Itoa(n)
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign = "-"
		text = text[1:]
	}
	var groups []string
	for len(text) > 3 {
		groups = append([]string{text[len(text)-3:]}, groups...)
		text = text[:len(text)-3]
	}
	groups = append([]string{text}, groups...)
	return sign + strings.Join(groups, ",")
}

// elvenSignetSlot finds the elven signet itself (23943;
// 23944 is its noted form and 23945 its placeholder, and
// neither sings) (CelestialRing.elvenSignet).
func (s *stars) elvenSignetSlot(player *game.Player) (int, bool) {
	if player == nil || player.Inventory() == nil {
		return -1, false
	}
	for slot, item := range player.Inventory().Items() {
		if item.ID() == s.tables.ElvenSignetID && item.IsValid() {
			return slot, true
		}
	}
	return -1, false
}

// ringToSingSlot finds the celestial ring to sing
// (CelestialRing.ringToSing).
func (s *stars) ringToSingSlot(player *game.Player) (int, game.Item, bool) {
	if player == nil || player.Inventory() == nil {
		return -1, game.NewItem(-1, 0), false
	}
	for slot, item := range player.Inventory().Items() {
		if (item.ID() == s.tables.RingChargedID || item.ID() == s.tables.RingUnchargedID) && item.IsValid() {
			return slot, item, true
		}
	}
	return -1, game.NewItem(-1, 0), false
}

// signetProblem is the reason the player cannot sing a
// celestial signet, or "" (CelestialRing.signetProblem).
// The inputs are checked again when the singing ends.
func (s *stars) signetProblem(player *game.Player) string {
	if player == nil || player.Inventory() == nil || player.Skills() == nil {
		return "You need a celestial ring and an elven signet to sing a celestial signet."
	}
	if _, _, ok := s.ringToSingSlot(player); !ok {
		return "You need a celestial ring and an elven signet to sing a celestial signet."
	}
	if _, ok := s.elvenSignetSlot(player); !ok {
		return "You need a celestial ring and an elven signet to sing a celestial signet."
	}
	inventory := player.Inventory()
	if inventory.GetAmount(s.tables.StardustID) < SignetStardust || inventory.GetAmount(s.tables.CrystalShardID) < SignetShards {
		return fmt.Sprintf("You need %s stardust and %d crystal shards to sing a celestial signet.", formatThousands(SignetStardust), SignetShards)
	}
	if player.Skills().CurrentLevel(game.SkillSmithing) < SignetLevel || player.Skills().CurrentLevel(game.SkillCrafting) < SignetLevel {
		return fmt.Sprintf("You need at least level %d Smithing and Crafting to sing a celestial signet.", SignetLevel)
	}
	return ""
}

// singSignet sings the celestial signet
// (CelestialRing.singSignet): the ring itself becomes the
// signet, so the stardust already in it is not lost.
func (s *stars) singSignet(player *game.Player) {
	if problem := s.signetProblem(player); problem != "" {
		player.SendMessage(problem)
		return
	}
	inventory := player.Inventory()
	slot, ring, ok := s.ringToSingSlot(player)
	if !ok {
		return
	}
	saved := charges(ring)
	inventory.DeleteNumber(s.tables.StardustID, SignetStardust)
	inventory.DeleteNumber(s.tables.CrystalShardID, SignetShards)
	inventory.DeleteNumber(s.tables.ElvenSignetID, 1)
	if saved > 0 {
		ring.SetID(s.tables.SignetChargedID)
	} else {
		ring.SetID(s.tables.SignetUnchargedID)
	}
	inventory.SetItem(slot, ring)
	inventory.RefreshItems()
	player.Skills().AddExperiences(game.SkillSmithing, SignetXP)
	player.Skills().AddExperiences(game.SkillCrafting, SignetXP)
	player.SendMessage("You sing the crystal into a celestial signet.")
}

// useOnSingingBowl is a ring/signet used on a singing
// bowl (CelestialRing.useOnSingingBowl): the animation
// and sound, then the signet after SignetTicks.
func (s *stars) useOnSingingBowl(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	player := event.Player
	if attributeBool(player, singingAttribute) {
		return true
	}
	if problem := s.signetProblem(player); problem != "" {
		player.SendMessage(problem)
		return true
	}
	if sequence, ok := s.tables.SeqID(singingSeqGameval); ok {
		player.PerformAnimation(sequence, 0)
	}
	sendSound(player, SingingSound)
	player.SetAttribute(singingAttribute, true)
	s.pendingSings[player] = SignetTicks
	s.ensureTask()
	return true
}

// singingTick counts the singing delays down (the
// SingSignetTask on the global task).
func (s *stars) singingTick() {
	for player, left := range s.pendingSings {
		left--
		if left > 0 {
			s.pendingSings[player] = left
			continue
		}
		delete(s.pendingSings, player)
		player.SetAttribute(singingAttribute, false)
		s.singSignet(player)
	}
}
