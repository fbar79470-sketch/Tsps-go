package farming

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/herblore"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Guild is the Go port of Guild.Farming.js (512 lines): the
// Farming Guild — contracts, seed packs, the herb sack and
// seed box storage, the guild door guard and the seed vault
// object. The herb sack / seed box item meta ("farming:
// stored") is a JSON object of item id -> count; a Go item
// is a value, so every store mutates the slot's item and
// writes it back (the woodcutting crystal-axe pattern).

// ---------------------------------------------------------------------------
// Contracts (Guild assign / guildNpc / completeContract /
// harvestContract)
// ---------------------------------------------------------------------------

// guildContractLevels are the minimum Farming levels for
// easy/medium/hard contracts (Guild assign).
var guildContractLevels = []int{45, 65, 85}

// guildAssign assigns a contract of a difficulty (Guild
// assign): the previous crop is never repeated.
func (s *shared) guildAssign(p *game.Player, difficulty int) {
	if p == nil || !s.tablesOK() || difficulty < 0 || difficulty > 2 {
		return
	}
	farm := s.farmFor(p)
	level := p.Skills().CurrentLevel(game.SkillFarming)
	if level < guildContractLevels[difficulty] {
		p.SendMessage(fmt.Sprintf("You need level %d Farming.", guildContractLevels[difficulty]))
		return
	}
	previous := ""
	if contract, ok := farm["contract"].(map[string]any); ok {
		previous = stString(contract, "crop")
	} else if last, ok := farm["lastContract"].(string); ok {
		previous = last
	}
	type option struct {
		crop string
		tier int
	}
	var options []option
	for _, row := range s.tables.Contracts[difficulty] {
		if level < row.Level {
			continue
		}
		for _, crop := range row.Crops {
			if crop == previous {
				continue
			}
			// contractRow.Count is the reward tier (its
			// comment: "minimum level, reward tier").
			options = append(options, option{crop: crop, tier: row.Count})
		}
	}
	if len(options) == 0 {
		return
	}
	selected := options[int(mathRandFloat64()*float64(len(options)))]
	farm["contract"] = map[string]any{"crop": selected.crop, "tier": selected.tier, "difficulty": difficulty, "complete": false}
	crop := s.tables.Crops[selected.crop]
	name := selected.crop
	if crop != nil {
		name = crop.Name
	}
	p.SendMessage(fmt.Sprintf("Jane asks you to grow %s in the Farming Guild.", strings.ToLower(name)))
}

// guildNpc handles Guildmaster Jane (Guild guildNpc).
func (s *shared) guildNpc(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil || !s.tablesOK() {
		return
	}
	if event.DefinitionName != "Guildmaster Jane" {
		return
	}
	event.Handled = true
	p := event.Player
	farm := s.farmFor(p)
	if contract, ok := farm["contract"].(map[string]any); ok {
		if stBool(contract, "complete") {
			if !s.giveSeedPack(p, stInt(contract, "tier"), false) {
				return
			}
			completed := stInt(farm, "contractsCompleted") + 1
			farm["contractsCompleted"] = completed
			farm["lastContract"] = stString(contract, "crop")
			delete(farm, "contract")
			p.SendMessage(fmt.Sprintf("Contract complete! You have completed %d contracts.", completed))
		} else {
			crop := s.tables.Crops[stString(contract, "crop")]
			name := stString(contract, "crop")
			if crop != nil {
				name = crop.Name
			}
			p.SendMessage(fmt.Sprintf("Your contract is to grow %s in this guild.", strings.ToLower(name)))
			if stInt(contract, "difficulty") > 0 {
				contract := contract
				s.choose(p, []choiceEntry{
					{"Do you have anything easier?", func() {
						if current, ok := s.farmFor(p)["contract"].(map[string]any); ok && stString(current, "crop") == stString(contract, "crop") && p.Location().IsWithinDistance(event.NPC.Location(), 5) {
							s.guildAssign(p, stInt(contract, "difficulty")-1)
						}
					}},
					{"Keep this contract", func() {}},
				}, "")
			}
		}
		return
	}
	entries := []choiceEntry{}
	for difficulty, name := range []string{"Easy", "Medium", "Hard"} {
		difficulty, name := difficulty, name
		entries = append(entries, choiceEntry{
			text: fmt.Sprintf("%s contract (level %d)", name, guildContractLevels[difficulty]),
			action: func() {
				if _, has := s.farmFor(p)["contract"]; !has && p.Location().IsWithinDistance(event.NPC.Location(), 5) {
					s.guildAssign(p, difficulty)
				}
			},
		})
	}
	s.choose(p, entries, "")
}

// guildContractRect is the Farming Guild rect a contract
// crop must grow in (Guild completeContract).
func guildContractRect(patch *Patch) bool {
	if patch == nil {
		return false
	}
	return patch.X >= 1216 && patch.X <= 1279 && patch.Y >= 3712 && patch.Y <= 3775 && patch.Z == 0
}

// completeContract completes a guild contract on a health
// check (Guild completeContract). The payload is the
// "farming:check-health" map Patches healthCheck emits:
// {player, crop (key), patch}.
func (s *shared) completeContract(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	p, _ := event["player"].(*game.Player)
	cropKey, _ := event["crop"].(string)
	patch, _ := event["patch"].(*Patch)
	if p == nil || cropKey == "" || patch == nil {
		return
	}
	farm := s.farmFor(p)
	contract, ok := farm["contract"].(map[string]any)
	if !ok || stBool(contract, "complete") || stString(contract, "crop") != cropKey {
		return
	}
	if !guildContractRect(patch) {
		return
	}
	contract["complete"] = true
	p.SendMessage("You have completed your Farming contract. Speak to Guildmaster Jane for your reward.")
}

// harvestContract completes a guild contract on a harvest
// (Guild harvestContract): crops that need a health check
// (CheckXP > 0, the trees) do not complete on harvest. The
// payload is the "farming:harvest" map: {player, crop, patch}.
func (s *shared) harvestContract(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	cropKey, _ := event["crop"].(string)
	crop := s.tables.Crops[cropKey]
	if crop != nil && crop.CheckXP > 0 {
		return
	}
	s.completeContract(payload)
}

// ---------------------------------------------------------------------------
// Seed packs (Guild roll / contents / giveSeedPack)
// ---------------------------------------------------------------------------

// packReward is one seed-pack / herb-box reward (Guild
// contents): an item id and a count, stored in the item's
// "farming:rewards" meta as JSON.
type packReward struct {
	ID    int `json:"id"`
	Count int `json:"count"`
}

// rollSeedPack rolls one row of a seed-pack table (Guild
// roll): weighted by the row's weight, count uniform in
// [min, max].
func (s *shared) rollSeedPack(table []SeedPack) packReward {
	total := 0
	for _, row := range table {
		total += row.Weight
	}
	if total <= 0 || len(table) == 0 {
		return packReward{}
	}
	pick := int(mathRandFloat64() * float64(total))
	for _, row := range table {
		pick -= row.Weight
		if pick < 0 {
			count := row.Min
			if row.Max > row.Min {
				count += int(mathRandFloat64() * float64(row.Max-row.Min+1))
			}
			return packReward{ID: row.ItemID, Count: count}
		}
	}
	last := table[len(table)-1]
	return packReward{ID: last.ItemID, Count: last.Min}
}

// seedPackContents rolls a seed pack's contents (Guild
// contents): tier+5 rewards, the first `high` from HIGH,
// the next `medium` from MEDIUM (with the 1/90 white lily
// seed on Tithe), the rest from LOW.
func (s *shared) seedPackContents(tier int, tithe bool) []packReward {
	medium := 0
	switch tier {
	case 1:
		medium = 1 + int(mathRandFloat64()*3)
	case 2:
		medium = 2 + int(mathRandFloat64()*2)
	default:
		medium = tier - 1 + int(mathRandFloat64()*3)
	}
	high := 0
	switch tier {
	case 1:
		high = 0
	case 2:
		if mathRandFloat64() < 1.0/11 {
			high = 1
		}
	case 3:
		high = int(mathRandFloat64() * 2)
	default:
		high = 1 + int(mathRandFloat64()*float64(tier-2))
	}
	out := make([]packReward, 0, tier+5)
	for i := 0; i < tier+5; i++ {
		switch {
		case i < high:
			out = append(out, s.rollSeedPack(s.tables.SeedPackHigh))
		case i < high+medium:
			if tithe && mathRandFloat64() < 1.0/90 {
				out = append(out, packReward{ID: s.tables.ItemID("White lily seed"), Count: 1})
			} else {
				out = append(out, s.rollSeedPack(s.tables.SeedPackMedium))
			}
		default:
			out = append(out, s.rollSeedPack(s.tables.SeedPackLow))
		}
	}
	return out
}

// giveSeedPack gives a seed pack with rolled contents
// (Guild giveSeedPack): a full inventory refuses.
func (s *shared) giveSeedPack(p *game.Player, tier int, tithe bool) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You don't have enough inventory space to do that.")
		return false
	}
	pack := game.NewItem(s.tables.ItemID("Seed pack"), 1)
	raw, _ := json.Marshal(s.seedPackContents(tier, tithe))
	pack.SetMetaValue("farming:rewards", raw)
	p.Inventory().AddItem(pack)
	return true
}

// guildItemOnNpc handles giving a spirit seed/seedling/
// sapling to Guildmaster Jane (Guild guildItemOnNpc): one
// tier-5 seed pack.
func (s *shared) guildItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Target == nil || !s.tablesOK() {
		return
	}
	if event.DefinitionName != "Guildmaster Jane" {
		return
	}
	if !spiritSeedRe.MatchString(s.itemName(event.ItemID)) {
		return
	}
	event.Handled = true
	p := event.Player
	if !p.Inventory().Contains(event.ItemID) {
		return
	}
	if p.Inventory().IsFull() {
		if def := s.tables.defs.GetItem(event.ItemID); def != nil && def.Stackability > 0 && p.Inventory().GetAmount(event.ItemID) > 1 {
			p.SendMessage("You don't have enough inventory space to do that.")
			return
		}
	}
	p.Inventory().DeleteNumber(event.ItemID, 1)
	s.giveSeedPack(p, 5, false)
}

// spiritSeedRe matches the spirit seed family Jane accepts
// (Guild guildItemOnNpc).
var spiritSeedRe = regexp.MustCompile(`^Spirit (seed|seedling(?: \(w\))?|sapling)$`)

// guildRewardItem handles seed pack / herb box item actions
// (Guild rewardItem): take, take-all, take-one, bank-all,
// check.
func (s *shared) guildRewardItem(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	item := p.Inventory().ForSlot(event.Slot)
	if item.ID() != event.ItemID {
		return
	}
	name := s.itemName(event.ItemID)
	if name != "Seed pack" && name != "Herb box" && name != "Open herb box" {
		return
	}
	action := strings.ToLower(event.Option)
	if action == "" {
		if def := s.tables.defs.GetItem(event.ItemID); def != nil && event.ClickType >= 1 && event.ClickType-1 < len(def.InventoryActions) {
			action = strings.ToLower(def.InventoryActions[event.ClickType-1])
		}
	}
	switch action {
	case "take", "take-all", "take-one", "bank-all", "check":
	default:
		return
	}
	event.Handled = true
	rewards := s.packRewards(item)
	if len(rewards) == 0 {
		if name == "Seed pack" {
			rewards = s.seedPackContents(3, false)
		} else {
			rewards = make([]packReward, 0, 7)
			for i := 0; i < 7; i++ {
				rewards = append(rewards, s.rollSeedPack(s.tables.SeedPackHerbs))
			}
		}
		s.setPackRewards(&item, rewards)
		p.Inventory().SetItem(event.Slot, item)
	}
	if action == "check" {
		p.SendMessage(fmt.Sprintf("There are %d rewards remaining.", len(rewards)))
		return
	}
	initialCount := len(rewards)
	for len(rewards) > 0 {
		reward := rewards[0]
		if action == "bank-all" {
			bank := p.Bank(game.BankGetTabForItem(p, reward.ID))
			received := game.NewItem(reward.ID, reward.Count)
			if bank.GetAddableAmount(received) < reward.Count {
				p.SendMessage("Your bank is full.")
				break
			}
			bank.AddItem(received)
		} else if !s.give(p, reward.ID, reward.Count) {
			break
		}
		received := fmt.Sprintf("%d x %s", reward.Count, strings.ToLower(s.itemName(reward.ID)))
		if action == "bank-all" {
			p.SendMessage(fmt.Sprintf("You put %s into your bank.", received))
		} else {
			p.SendMessage(fmt.Sprintf("You receive %s.", received))
		}
		rewards = rewards[1:]
		if action != "take-all" && action != "bank-all" {
			break
		}
	}
	if len(rewards) == 0 {
		p.Inventory().DeleteAtSlot(event.Slot, 1, true)
	} else {
		if name == "Herb box" && len(rewards) < initialCount {
			item.SetID(s.tables.ItemID("Open herb box"))
		}
		s.setPackRewards(&item, rewards)
		p.Inventory().SetItem(event.Slot, item)
	}
	p.Inventory().RefreshItems()
}

// packRewards reads the "farming:rewards" meta of an item.
func (s *shared) packRewards(item game.Item) []packReward {
	raw, ok := item.GetMetaValue("farming:rewards")
	if !ok || len(raw) == 0 {
		return nil
	}
	var rewards []packReward
	if err := json.Unmarshal(raw, &rewards); err != nil {
		return nil
	}
	return rewards
}

// setPackRewards writes the "farming:rewards" meta of an
// item (the item must be written back into its container
// afterwards).
func (s *shared) setPackRewards(item *game.Item, rewards []packReward) {
	if item == nil {
		return
	}
	raw, _ := json.Marshal(rewards)
	item.SetMetaValue("farming:rewards", raw)
}

// ---------------------------------------------------------------------------
// Herb sack / seed box storage (Guild containerKind / storeRoom /
// storeCrop / openHerbSack / pickup / seedBoxPickup / storagePair /
// storageAction / bankStorageOp / deathContainers)
// ---------------------------------------------------------------------------

// herbSackNames are the herb sack item names (Guild
// HERB_SACKS).
var herbSackNames = []string{"herb sack", "open herb sack", "silklined herb sack", "open silklined herb sack"}

// herbSackCapacity is 30, silklined 100 (Guild
// HERB_SACK_CAPACITY / SILKLINED_CAPACITY).
const (
	herbSackCapacity  = 30
	silklinedCapacity = 100
	seedBoxMaxKinds   = 6
	bankStorageOpCode = 9
	herbloreSackLevel = 58
)

// containerKind returns "seed", "herb" or "" for an item
// (Guild containerKind).
func (s *shared) containerKind(item game.Item) string {
	name := strings.ToLower(s.itemName(item.ID()))
	switch name {
	case "seed box", "open seed box":
		return "seed"
	}
	for _, sack := range herbSackNames {
		if name == sack {
			return "herb"
		}
	}
	return ""
}

// isSeedItem reports whether an id is a crop seed (Guild
// isSeed).
func (s *shared) isSeedItem(id int) bool {
	for _, crop := range s.tables.Crops {
		if crop != nil && crop.Seed == id {
			return true
		}
	}
	return false
}

// isSilklined reports whether a sack is silklined (Guild
// isSilklined).
func (s *shared) isSilklined(item game.Item) bool {
	return strings.Contains(strings.ToLower(s.itemName(item.ID())), "silklined")
}

// isSackHerb reports whether an id is an unnoted grimy
// normal herb: the only items a herb sack takes (Guild
// isSackHerb).
func (s *shared) isSackHerb(id int) bool {
	for _, crop := range s.tables.Crops {
		if crop != nil && crop.Type == "HERB" && crop.Produce == id {
			return strings.HasPrefix(s.itemName(id), "Grimy ")
		}
	}
	return false
}

// storedMap reads the "farming:stored" meta of a container
// item (id -> count).
func storedMap(item game.Item) map[string]int {
	raw, ok := item.GetMetaValue("farming:stored")
	if !ok || len(raw) == 0 {
		return map[string]int{}
	}
	var stored map[string]int
	if err := json.Unmarshal(raw, &stored); err != nil {
		return map[string]int{}
	}
	if stored == nil {
		return map[string]int{}
	}
	return stored
}

// setStoredMap writes the "farming:stored" meta of a
// container item (the item must be written back afterwards).
func setStoredMap(item *game.Item, stored map[string]int) {
	if item == nil {
		return
	}
	raw, _ := json.Marshal(stored)
	item.SetMetaValue("farming:stored", raw)
}

// storeRoom reports how many of `id` a container would take
// now (Guild storeRoom): 0 if it refuses the item, the
// player, or is full of it.
func (s *shared) storeRoom(p *game.Player, container game.Item, id int) int {
	kind := s.containerKind(container)
	if kind == "" {
		return 0
	}
	if kind == "herb" && p.Skills().CurrentLevel(game.SkillHerblore) < herbloreSackLevel {
		return 0
	}
	if kind == "herb" && !s.isSackHerb(id) {
		return 0
	}
	if kind == "seed" {
		crop := s.tables.CropBySeed(id)
		if crop == nil {
			return 0
		}
		if def := s.tables.defs.GetItem(id); def == nil || def.Stackability == 0 {
			return 0
		}
	}
	stored := storedMap(container)
	if kind == "seed" {
		if _, has := stored[strconv.Itoa(id)]; !has && len(stored) >= seedBoxMaxKinds {
			return 0
		}
		return 2147483647 - stored[strconv.Itoa(id)]
	}
	capacity := herbSackCapacity
	if s.isSilklined(container) {
		capacity = silklinedCapacity
	}
	return maxInt(0, capacity-stored[strconv.Itoa(id)])
}

// storeIntoContainer stores up to `maximum` of `id` in a
// container item (Guild storeCrop): the container value is
// mutated; the caller writes it back into its slot.
func (s *shared) storeIntoContainer(p *game.Player, container *game.Item, id, maximum int) int {
	if container == nil {
		return 0
	}
	amount := minInt(maximum, s.storeRoom(p, *container, id))
	if amount <= 0 {
		return 0
	}
	stored := storedMap(*container)
	stored[strconv.Itoa(id)] = stored[strconv.Itoa(id)] + amount
	setStoredMap(container, stored)
	if s.containerKind(*container) == "seed" {
		s.arrangeSeedBox(container)
	}
	return amount
}

// storeCropIn stores up to `maximum` of `id` in the container
// at an inventory slot, writing it back (the slot-aware form
// of storeCrop).
func (s *shared) storeCropIn(p *game.Player, slot, id, maximum int) int {
	if p == nil || slot < 0 {
		return 0
	}
	container := p.Inventory().ForSlot(slot)
	stored := s.storeIntoContainer(p, &container, id, maximum)
	if stored > 0 {
		p.Inventory().SetItem(slot, container)
		p.Inventory().RefreshItems()
	}
	return stored
}

// storeCrop stores a harvest into the open herb sack
// (Guild storeCrop, the Patches harvest form): the produce
// is not in the inventory yet, so nothing is deleted from
// it. It returns true when the sack took the whole amount.
func (s *shared) storeCrop(p *game.Player, crop *Crop, produce, amount int) bool {
	if p == nil || crop == nil || crop.Type != "HERB" {
		return false
	}
	sack, slot, ok := s.openHerbSackItem(p)
	if !ok {
		return false
	}
	stored := s.storeIntoContainer(p, &sack, produce, amount)
	if stored <= 0 {
		return false
	}
	p.Inventory().SetItem(slot, sack)
	p.Inventory().RefreshItems()
	return stored >= amount
}

// openHerbSackItem returns the first open herb sack the
// player carries and its slot, plain or silklined (Guild
// openHerbSack).
func (s *shared) openHerbSackItem(p *game.Player) (game.Item, int, bool) {
	if p == nil {
		return game.Item{}, -1, false
	}
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		item := p.Inventory().ForSlot(slot)
		name := strings.ToLower(s.itemName(item.ID()))
		if name == "open herb sack" || name == "open silklined herb sack" {
			return item, slot, true
		}
	}
	return game.Item{}, -1, false
}

// openHerbSack reports whether the player carries an open
// herb sack (Guild openHerbSack, used by Patches harvest).
func (s *shared) openHerbSack(p *game.Player) bool {
	_, _, ok := s.openHerbSackItem(p)
	return ok
}

// openSeedBoxItem returns the open seed box the player
// carries and its slot (Guild openSeedBox).
func (s *shared) openSeedBoxItem(p *game.Player) (game.Item, int, bool) {
	if p == nil {
		return game.Item{}, -1, false
	}
	openID := s.tables.ItemID("Open seed box")
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		item := p.Inventory().ForSlot(slot)
		if item.ID() == openID {
			return item, slot, true
		}
	}
	return game.Item{}, -1, false
}

// splitForOpenSack splits [id, amount] pairs into what the
// open sack would take and the rest, without storing
// anything (Guild splitForOpenSack).
func (s *shared) splitForOpenSack(p *game.Player, items [][2]int) (game.Item, int, [][2]int, [][2]int) {
	sack, slot, ok := s.openHerbSackItem(p)
	var stored, rest [][2]int
	if !ok {
		return sack, slot, stored, items
	}
	taken := map[int]int{}
	for _, pair := range items {
		id, amount := pair[0], pair[1]
		room := maxInt(0, s.storeRoom(p, sack, id)-taken[id])
		take := minInt(room, amount)
		if take > 0 {
			stored = append(stored, [2]int{id, take})
			taken[id] += take
		}
		if amount > take {
			rest = append(rest, [2]int{id, amount - take})
		}
	}
	return sack, slot, stored, rest
}

// ---------------------------------------------------------------------------
// Ground pickups (Guild pickup / seedBoxPickup)
// ---------------------------------------------------------------------------

// herbSackPickup stores a picked-up grimy herb in the open
// herb sack (Guild pickup): the ordinary pickup never runs.
func (s *shared) herbSackPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	amount := event.GroundItem.Amount
	if event.GroundItemID <= 0 || !s.isSackHerb(event.GroundItemID) {
		return
	}
	if p.MovementQueue() != nil && p.MovementQueue().IsMoving() {
		return
	}
	sack, slot, ok := s.openHerbSackItem(p)
	if !ok {
		return
	}
	stored := s.storeIntoContainer(p, &sack, event.GroundItemID, amount)
	if stored <= 0 {
		return
	}
	p.Inventory().SetItem(slot, sack)
	p.Inventory().RefreshItems()
	if stored < amount {
		p.SendMessage(fmt.Sprintf("You fill your herb sack with %d %s.", stored, strings.ToLower(s.itemName(event.GroundItemID))))
	} else {
		p.SendMessage(fmt.Sprintf("You fill your herb sack with %s.", strings.ToLower(s.itemName(event.GroundItemID))))
	}
	sound(p, 2582)
	if stored >= amount {
		event.Handled = true
		if s.deregisterGroundItem != nil {
			s.deregisterGroundItem(event.GroundItem)
		}
	}
}

// seedBoxPickup stores a picked-up seed in the open seed
// box (Guild seedBoxPickup): the remainder, if any, follows
// the ordinary pickup.
func (s *shared) seedBoxPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.GroundItemID <= 0 || !s.isSeedItem(event.GroundItemID) {
		return
	}
	box, slot, ok := s.openSeedBoxItem(p)
	if !ok {
		return
	}
	amount := event.GroundItem.Amount
	stored := s.storeIntoContainer(p, &box, event.GroundItemID, amount)
	if stored <= 0 {
		return
	}
	p.Inventory().SetItem(slot, box)
	p.Inventory().RefreshItems()
	p.SendMessage(fmt.Sprintf("You put %d %s into your seed box.", stored, strings.ToLower(s.itemName(event.GroundItemID))))
	if stored >= amount {
		event.Handled = true
		if s.deregisterGroundItem != nil {
			s.deregisterGroundItem(event.GroundItem)
		}
	}
}

// ---------------------------------------------------------------------------
// Item-on-item / item actions (Guild storagePair /
// storageAction / fillHerbSack / checkHerbSack / openSeedBox)
// ---------------------------------------------------------------------------

// storagePair handles container item-on-item (Guild
// storagePair): pristine spider silk upgrades a sack; any
// other item tries to store into the container.
func (s *shared) storagePair(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	itemA := p.Inventory().ForSlot(event.UsedItemSlot)
	itemB := p.Inventory().ForSlot(event.UsedWithItemSlot)
	var container *game.Item
	var slot int
	var other game.Item
	if s.containerKind(itemA) != "" {
		container, slot, other = &itemA, event.UsedItemSlot, itemB
	} else if s.containerKind(itemB) != "" {
		container, slot, other = &itemB, event.UsedWithItemSlot, itemA
	} else {
		return false
	}
	if s.upgradeSack(p, *container, other) {
		return true
	}
	if stored := s.storeIntoContainer(p, container, other.ID(), other.Amount()); stored > 0 {
		p.Inventory().SetItem(slot, *container)
		p.Inventory().DeleteAtSlot(otherSlot(event, slot), stored, true)
		p.Inventory().RefreshItems()
		return true
	}
	return false
}

// otherSlot returns the slot that is not `slot` in an
// item-on-item event.
func otherSlot(event *plugins.PluginItemOnItemEvent, slot int) int {
	if event.UsedItemSlot == slot {
		return event.UsedWithItemSlot
	}
	return event.UsedItemSlot
}

// upgradeSack upgrades a herb sack with pristine spider
// silk (Guild upgradeSack).
func (s *shared) upgradeSack(p *game.Player, container, other game.Item) bool {
	if p == nil {
		return false
	}
	if s.containerKind(container) != "herb" || s.isSilklined(container) {
		return false
	}
	if s.itemName(other.ID()) != "Pristine spider silk" {
		return false
	}
	if !p.Inventory().Contains(other.ID()) {
		return false
	}
	p.Inventory().DeleteNumber(other.ID(), 1)
	if s.itemName(container.ID()) == "herb sack" {
		p.Inventory().DeleteNumber(container.ID(), 1)
		p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Silklined herb sack"), 1))
	} else {
		p.Inventory().DeleteNumber(container.ID(), 1)
		p.Inventory().AddItem(game.NewItem(s.tables.ItemID("Open silklined herb sack"), 1))
	}
	p.SendMessage("You upgrade your herb sack to a silklined herb sack.")
	return true
}

// fillHerbSack fills the CLICKED herb sack with grimy herbs
// from the inventory (Guild fillHerbSack): TS stores into the
// container that was clicked, open or closed — it does not
// search for an open sack. The old Go form required an open
// sack and silently did nothing on a closed one (found live
// in Phase 57: Fill on the closed sack stored nothing).
func (s *shared) fillHerbSack(p *game.Player, container *game.Item, slot int) bool {
	if p == nil || container == nil {
		return false
	}
	inv := p.Inventory()
	herbs := []game.Item{}
	for _, item := range inv.GetValidItems() {
		if s.isSackHerb(item.ID()) {
			herbs = append(herbs, item)
		}
	}
	if len(herbs) == 0 {
		p.SendMessage("You have no grimy herbs in your inventory that can be stored in the sack.")
		return false
	}
	spam(p, "You search your inventory for herbs appropriate to put in the sack...")
	storedAny := false
	for _, herb := range herbs {
		if stored := s.storeIntoContainer(p, container, herb.ID(), inv.GetAmount(herb.ID())); stored > 0 {
			inv.DeleteNumber(herb.ID(), stored)
			storedAny = true
		}
	}
	if storedAny {
		p.Inventory().SetItem(slot, *container)
		p.Inventory().RefreshItems()
		spam(p, "You add the herbs to your sack.")
		return true
	}
	p.SendMessage("You don't have enough space for the herbs.")
	return false
}

// fillSeedBox fills the CLICKED seed box with seeds from the
// inventory (Guild storageAction, the seed "fill" branch):
// every inventory item is offered to the box in slot order;
// stored seeds are deleted and spammed, one line each. The
// Go storageAction had no seed-fill branch at all (found live
// in Phase 57: Fill on the seed box stored nothing).
func (s *shared) fillSeedBox(p *game.Player, container *game.Item, slot int) {
	if p == nil || container == nil {
		return
	}
	inv := p.Inventory()
	refused, any := false, false
	for _, item := range inv.GetValidItems() {
		id := item.ID()
		amount := inv.GetAmount(id)
		if amount <= 0 {
			continue
		}
		stored := s.storeIntoContainer(p, container, id, amount)
		if stored <= 0 {
			if s.tables.CropBySeed(id) != nil {
				refused = true
			}
			continue
		}
		inv.DeleteNumber(id, stored)
		any = true
		spam(p, fmt.Sprintf("Stored %d x %s in your seed box.", stored, s.itemName(id)))
	}
	if !any {
		if refused {
			p.SendMessage("You don't have space in your seed box for that.")
		} else {
			p.SendMessage("You have no seeds that will fit in the seed box.")
		}
	}
	p.Inventory().SetItem(slot, *container)
	p.Inventory().RefreshItems()
}

// checkHerbSack reports the CLICKED sack's contents (Guild
// checkHerbSack): TS reads the container that was clicked,
// open or closed — it does not search for an open sack. (The
// old Go form required an open sack and sent "You don't have
// an open herb sack." for a closed one.)
func (s *shared) checkHerbSack(p *game.Player, container game.Item) {
	if p == nil {
		return
	}
	name := "herb sack"
	if s.isSilklined(container) {
		name = "silklined herb sack"
	}
	p.SendMessage(fmt.Sprintf("You look in your %s and see:", name))
	entries := s.withdrawalEntries(p, container)
	kept := entries[:0]
	for _, entry := range entries {
		if entry[1] > 0 {
			kept = append(kept, entry)
		}
	}
	entries = kept
	if len(entries) == 0 {
		p.SendMessage(fmt.Sprintf("The %s is empty.", name))
		return
	}
	for _, entry := range entries {
		p.SendMessage(fmt.Sprintf("%d x %s", entry[1], s.itemName(entry[0])))
	}
}

// storageAction handles seed box / herb sack item actions
// (Guild storageAction): Open, Close, Fill, Empty, Check.
func (s *shared) storageAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	item := p.Inventory().ForSlot(event.Slot)
	kind := s.containerKind(item)
	if kind == "" {
		return
	}
	action := strings.ToLower(event.Option)
	if action == "" {
		if def := s.tables.defs.GetItem(event.ItemID); def != nil && event.ClickType >= 1 && event.ClickType-1 < len(def.InventoryActions) {
			action = strings.ToLower(def.InventoryActions[event.ClickType-1])
		}
	}
	name := s.itemName(event.ItemID)
	switch action {
	case "open":
		if name == "Seed box" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Open seed box"))
			p.Inventory().SetItem(event.Slot, item)
			s.openSeedBox(p)
		} else if name == "Herb sack" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Open herb sack"))
			p.Inventory().SetItem(event.Slot, item)
		} else if name == "Silklined herb sack" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Open silklined herb sack"))
			p.Inventory().SetItem(event.Slot, item)
		}
	case "close":
		if name == "Open seed box" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Seed box"))
			p.Inventory().SetItem(event.Slot, item)
		} else if name == "Open herb sack" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Herb sack"))
			p.Inventory().SetItem(event.Slot, item)
		} else if name == "Open silklined herb sack" {
			event.Handled = true
			item.SetID(s.tables.ItemID("Silklined herb sack"))
			p.Inventory().SetItem(event.Slot, item)
		}
	case "fill":
		event.Handled = true
		if kind == "herb" {
			s.fillHerbSack(p, &item, event.Slot)
		} else if kind == "seed" {
			s.fillSeedBox(p, &item, event.Slot)
		}
	case "empty":
		event.Handled = true
		entries := s.entriesOf(item)
		stored := storedMap(item)
		for _, entry := range entries {
			if s.give(p, entry[0], entry[1]) {
				delete(stored, strconv.Itoa(entry[0]))
			}
		}
		setStoredMap(&item, stored)
		if kind == "seed" {
			s.arrangeSeedBox(&item)
		}
		p.Inventory().SetItem(event.Slot, item)
		p.Inventory().RefreshItems()
	case "check":
		event.Handled = true
		if kind == "herb" {
			s.checkHerbSack(p, item)
		} else {
			s.openSeedBox(p)
		}
	}
}

// openSeedBox opens the seed box interface (Guild
// openSeedBox; the interface itself lives in seedbox.go).
func (s *shared) openSeedBox(p *game.Player) {
	if p == nil {
		return
	}
	s.openSeedBoxInterface(p)
}

// guildSeedBoxGather answers "seed-box:gather" (Guild
// seedBoxGather): the seed box takes the seeds first; the
// remainder is the item.
func (s *shared) guildSeedBoxGather(payload any) {
	req, ok := payload.(*woodcutting.StorageGatherRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	_, slot, found := s.openSeedBoxItem(req.Player)
	if !found {
		return
	}
	stored := s.storeCropIn(req.Player, slot, req.ItemID, req.Amount)
	if stored > 0 {
		req.Stored += stored
		req.Amount -= stored
	}
}

// guildHerbSackGather answers "herb-sack:gather" (Guild
// herbSackGather).
func (s *shared) guildHerbSackGather(payload any) {
	req, ok := payload.(*woodcutting.StorageGatherRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	_, slot, found := s.openHerbSackItem(req.Player)
	if !found {
		return
	}
	stored := s.storeCropIn(req.Player, slot, req.ItemID, req.Amount)
	if stored > 0 {
		req.Stored += stored
		req.Amount -= stored
	}
}

// entriesOf returns a container's stored [id, count] pairs
// in seed-box order (seed) or id order (herb) (Guild
// withdrawalEntries for the box; the sack is sorted by the
// caller's herblore lookup).
func (s *shared) entriesOf(item game.Item) [][2]int {
	stored := storedMap(item)
	out := make([][2]int, 0, len(stored))
	for idStr, count := range stored {
		id, _ := strconv.Atoi(idStr)
		out = append(out, [2]int{id, count})
	}
	if s.containerKind(item) == "seed" {
		order := make(map[int]int, len(out))
		for i, entry := range s.seedBoxEntries(item) {
			order[entry.seed] = i
		}
		sort.SliceStable(out, func(i, j int) bool {
			return order[out[i][0]] < order[out[j][0]]
		})
		return out
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// withdrawalEntries returns the stored herbs sorted by the
// Herblore clean level (Guild withdrawalEntries): the
// herblore:clean lookup answers the level.
func (s *shared) withdrawalEntries(p *game.Player, item game.Item) [][2]int {
	entries := s.entriesOf(item)
	type scored struct {
		entry [2]int
		level int
	}
	scoredEntries := make([]scored, 0, len(entries))
	for _, entry := range entries {
		req := &herblore.HerbloreCleanEvent{Player: p, GrimyID: entry[0]}
		s.ask("herblore:clean", req)
		scoredEntries = append(scoredEntries, scored{entry: entry, level: req.Level})
	}
	sort.SliceStable(scoredEntries, func(i, j int) bool {
		return scoredEntries[i].level < scoredEntries[j].level
	})
	out := make([][2]int, 0, len(entries))
	for _, scoredEntry := range scoredEntries {
		out = append(out, scoredEntry.entry)
	}
	return out
}

// ---------------------------------------------------------------------------
// Bank / death (Guild bankStorageOp / deathContainers /
// emptyStored)
// ---------------------------------------------------------------------------

// bankStorageOp empties a container into the bank on the
// bank's op 9 (Guild bankStorageOp).
func (s *shared) bankStorageOp(event *game.BankInventoryOpEvent) {
	if event == nil || event.Player == nil || event.Op != bankStorageOpCode {
		return
	}
	p := event.Player
	if !game.BankIsOpen(p) {
		return
	}
	container := p.Inventory().ForSlot(event.Slot)
	if container.ID() != event.Item.ID() || s.containerKind(container) == "" {
		return
	}
	entries := s.entriesOf(container)
	if len(entries) == 0 {
		return
	}
	event.Handled = true
	stored := storedMap(container)
	emptied := false
	for _, entry := range entries {
		id, count := entry[0], entry[1]
		bank := p.Bank(game.BankGetTabForItem(p, id))
		received := game.NewItem(id, count)
		addable := bank.GetAddableAmount(received)
		if addable <= 0 {
			continue
		}
		if addable < count {
			received = game.NewItem(id, addable)
			stored[strconv.Itoa(id)] = count - addable
		} else {
			delete(stored, strconv.Itoa(id))
		}
		bank.AddItem(received)
		emptied = true
	}
	setStoredMap(&container, stored)
	if s.containerKind(container) == "seed" {
		s.arrangeSeedBox(&container)
	}
	p.Inventory().SetItem(event.Slot, container)
	bank := p.Bank(game.BankCurrentTab(p))
	bank.RefreshItems()
	p.Inventory().RefreshItems()
	if emptied {
		p.SendMessage("You empty your container into the bank.")
	}
}

// guildDeathContainers answers "storage:death-containers"
// (Guild deathContainers): the herb sack and the seed box.
// The container types live in internal/game so other
// content (Runecrafting's pouches) answers the same query.
func (s *shared) guildDeathContainers(payload any) {
	req, ok := payload.(*game.DeathContainersRequest)
	if !ok || req == nil {
		return
	}
	req.Containers = append(req.Containers,
		game.DeathContainer{
			Holds: func(item game.Item) bool { return s.containerKind(item) == "herb" },
			Empty: func(p *game.Player, item game.Item) []game.Item {
				return s.emptyStored(item)
			},
			Varbit: "emptyondeath_herbsack",
		},
		game.DeathContainer{
			Holds: func(item game.Item) bool { return s.containerKind(item) == "seed" },
			Empty: func(p *game.Player, item game.Item) []game.Item {
				return s.emptyStored(item)
			},
			Varbit:      "emptyondeath_seedbox",
			ToBankInPvp: true,
		},
	)
}

// emptyStored returns a container's stored contents as
// items and clears it (Guild emptyStored).
func (s *shared) emptyStored(item game.Item) []game.Item {
	entries := s.entriesOf(item)
	out := make([]game.Item, 0, len(entries))
	for _, entry := range entries {
		out = append(out, game.NewItem(entry[0], entry[1]))
	}
	return out
}

// ---------------------------------------------------------------------------
// Door / object / vault (Guild guardGuildDoor / guildObject /
// openSeedVault)
// ---------------------------------------------------------------------------

// guildDoorIDs are the Farming Guild doors (ObjectIdentifiers
// DOOR_578/579, cache-probed 34463/34464).
var guildDoorIDs = map[int]bool{34463: true, 34464: true}

// guardGuildDoor guards the Farming Guild doors (Guild
// guardGuildDoor): level 45 to enter; leaving is free.
func (s *shared) guardGuildDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !guildDoorIDs[event.ObjectID] {
		return
	}
	p := event.Player
	if p.Location().Y >= 3723 {
		return
	}
	if p.Skills().CurrentLevel(game.SkillFarming) >= 45 {
		return
	}
	event.Handled = true
	p.SendMessage("You need a Farming level of 45 to enter the Farming Guild.")
}

// guildObject handles the seed vault object in the Farming
// Guild (Guild guildObject).
func (s *shared) guildObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if strings.ToLower(event.Definition.Name()) != "seed vault" {
		return
	}
	event.Handled = true
	s.openVault(event.Player, false)
}

// openSeedVault opens the seed vault anywhere (Guild
// openSeedVault): the "farming:open-seed-vault" event.
func (s *shared) openSeedVault(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p == nil {
		return
	}
	s.openVault(p, true)
}

// registerGuild is a no-op: the guild's hooks are all in
// the shared register (Guild register).
func (s *shared) registerGuild() {}

// guildButton handles clicks on the guild contracts
// interface (241, hosidius_strip_farming): the Farming
// Guild has no interface buttons of its own — the strip is
// the Tithe overlay, handled in tithe.go.
func (s *shared) guildButton(event *plugins.ButtonClickEvent) {}

// guildWidgetAction handles widget actions on the guild
// contracts interface: no Farming Guild widget actions.
func (s *shared) guildWidgetAction(event *plugins.InterfaceActionClickEvent) {}

// ---------------------------------------------------------------------------
// Herbiboar accessor (Hunter, decision (a))
// ---------------------------------------------------------------------------

// SplitForOpenHerbSack splits [id, amount] pairs into what the
// open herb sack would take and the rest, without storing
// anything (Hunter's Herbiboar harvestInto; Guild
// splitForOpenSack). Exported for the hunter package only.
func SplitForOpenHerbSack(p *game.Player, items [][2]int) (stored, rest [][2]int) {
	_, _, stored, rest = plugin.splitForOpenSack(p, items)
	return stored, rest
}

// StoreInOpenHerbSack stores up to amount of id in the open
// herb sack (the store step of Herbiboar harvestInto; Guild
// storeCropIn) and returns how much was stored.
func StoreInOpenHerbSack(p *game.Player, id, amount int) int {
	_, slot, ok := plugin.openHerbSackItem(p)
	if !ok {
		return 0
	}
	return plugin.storeCropIn(p, slot, id, amount)
}
