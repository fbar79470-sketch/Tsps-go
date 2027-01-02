package farming

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/lunar"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Services is the Go port of Services.Farming.js (792 lines):
// crop rewards (pet + Hespori seed), the compost bins, the
// item-on-item recipes, seedling growth, the tool leprechaun,
// the gardeners, the item actions, and the farming custom
// event answers (use-water, water-containers, humidified,
// equipment effects, ground-item pickup).

// ---------------------------------------------------------------------------
// Item meta helpers
// ---------------------------------------------------------------------------

// metaInt reads an integer item meta value ("farming:water",
// "farming:charges", "farming:tier", "farming:sapling-at").
func metaInt(item game.Item, key string) (int, bool) {
	raw, ok := item.GetMetaValue(key)
	if !ok || len(raw) == 0 {
		return 0, false
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case string:
		if parsed, err := strconv.Atoi(n); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

// metaInt64 reads an integer item meta value as int64.
func metaInt64(item game.Item, key string) (int64, bool) {
	v, ok := metaInt(item, key)
	return int64(v), ok
}

// setMetaInt writes an integer item meta value (the item must
// be written back into its container afterwards).
func setMetaInt(item *game.Item, key string, value int) {
	if item == nil {
		return
	}
	raw, _ := json.Marshal(value)
	item.SetMetaValue(key, raw)
}

// clearMeta removes an item meta key.
func clearMeta(item *game.Item, key string) {
	if item == nil {
		return
	}
	item.SetMetaValue(key, nil)
}

// noteSeedling records that a seedling is due at `at`
// (Patches noteSeedling): the next seedling due, and the
// player marked dirty so the tick reschedules.
func (s *shared) noteSeedling(p *game.Player, at int64) {
	if p == nil || !s.tracked[p] || at == math.MaxInt64 {
		return
	}
	if due, ok := s.seedlingDue[p]; !ok || at < due {
		s.seedlingDue[p] = at
	}
	s.dirty[p] = true
}

// ---------------------------------------------------------------------------
// Crop rewards (Services cropRewards)
// ---------------------------------------------------------------------------

// cropRewards rolls the Hespori seed and emits
// "farming:success" for the pet roll (Services cropRewards):
// Hespori seeds are 1/244 for barley/hammerstone, else
// 1/floor(base/500); the pet chance is (base - 25*level),
// divided by 15 at 200M XP.
func (s *shared) cropRewards(p *game.Player, crop *Crop) {
	if p == nil || crop == nil || !s.tablesOK() {
		return
	}
	base := petRate(crop)
	if base <= 0 {
		return
	}
	level := p.Skills().CurrentLevel(game.SkillFarming)
	if level > 99 {
		level = 99
	}
	farm := s.farmFor(p)
	if crop.Type != "HESPORI" && !stBool(farm, "disableHesporiSeeds") {
		denominator := int(math.Floor(float64(base) / 500))
		if crop.Key == "BARLEY" || crop.Key == "HAMMERSTONE" {
			denominator = 244
		}
		if denominator > 0 && mathRandFloat64() < 1/float64(denominator) {
			seedID := s.tables.ItemID("Hespori seed")
			if seedID >= 0 && p.Inventory().GetAddableAmount(game.NewItem(seedID, 1)) >= 1 && s.give(p, seedID, 1) {
				p.SendMessage("You find a Hespori seed!")
			}
		}
	}
	chance := float64(base - 25*level)
	if p.Skills().Experience(game.SkillFarming) >= 200000000 {
		chance /= 15
	}
	s.ask("farming:success", map[string]any{"player": p, "skill": game.SkillFarming, "petChance": chance})
}

// ---------------------------------------------------------------------------
// Compost bins (Services binFor/binValue/binAction + helpers)
// ---------------------------------------------------------------------------

// binInput is one compost-bin work input: the item being
// added (id/superItem/tomato) or the bin itself for take-bin
// (Services binAction / Patches startBinWork).
type binInput struct {
	id        int
	superItem bool
	tomato    bool
	bin       map[string]any
}

// compostNames indexes the bin tiers (Services COMPOST_NAMES):
// the item names, capitalized, for ItemID lookups. TS's
// COMPOST_NAMES is lowercase (["", "compost", "supercompost",
// "ultracompost"]) and is what the treat/inspect lines say, so
// compostWords carries the message form.
var compostNames = []string{"", "Compost", "Supercompost", "Ultracompost", "Rotten tomato"}

var compostWords = []string{"", "compost", "supercompost", "ultracompost", "rotten tomato"}

// rottenTomatoTier is the bin tier for rotten tomatoes
// (Services ROTTEN_TOMATO_TIER).
const rottenTomatoTier = 4

// binCapacity is the bin capacity: 30 for the big compost
// bin, 15 for the rest.
func binCapacity(patch *Patch) int {
	if patch != nil && patch.Type == "BIG_COMPOST" {
		return 30
	}
	return 15
}

// sameMap reports whether two state maps are the same map
// (TS `bin === input.bin` / `state === state`): Go maps
// are not comparable, so identity is the map header
// pointer.
func sameMap(a, b map[string]any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// binFor returns a patch state's bin, creating it (Services
// binFor): count, super, tomatoes, tier, closedAt, open.
func binFor(state map[string]any) map[string]any {
	if state == nil {
		return nil
	}
	if bin, ok := state["bin"].(map[string]any); ok {
		return bin
	}
	bin := map[string]any{"count": 0, "super": 0, "tomatoes": 0, "tier": 1, "closedAt": int64(0), "open": false}
	state["bin"] = bin
	return bin
}

// binValue is the render value of a compost bin (Services
// binValue): filling while open, growing while rotting,
// harvestable when done. The second result is false when the
// bin is empty (no render value).
func (s *shared) binValue(patch *Patch, state map[string]any) (int, bool) {
	bin := binFor(state)
	if bin == nil || stInt(bin, "count") == 0 {
		return 0, false
	}
	prefix := ""
	if patch != nil && patch.Type == "BIG_COMPOST" {
		prefix = "BIG_"
	}
	tier := stInt(bin, "tier")
	if tier < 1 || tier > 4 {
		tier = 1
	}
	key := prefix + []string{"", "COMPOST", "SUPERCOMPOST", "ULTRACOMPOST", "ROTTEN_TOMATO"}[tier]
	count := stInt(bin, "count")
	values := func(stateName string) []int {
		if s == nil || s.tables == nil || patch == nil {
			return nil
		}
		return s.tables.StateValues(patch.Type, key, stateName)
	}
	if stBool(bin, "open") {
		harvestable := values("HARVESTABLE")
		if count-1 < len(harvestable) {
			return harvestable[count-1], true
		}
		return 0, false
	}
	if stInt64(bin, "closedAt") != 0 {
		rotting := 60
		if tier == 2 {
			rotting = 90
		}
		growing := values("GROWING")
		idx := 0
		if s.now()-stInt64(bin, "closedAt") >= int64(rotting)*minuteMillis {
			idx = 2
		}
		if idx < len(growing) {
			return growing[idx], true
		}
		return 0, false
	}
	filling := values("FILLING")
	if count-1 < len(filling) {
		return filling[count-1], true
	}
	return 0, false
}

// binAction handles a compost-bin click or item use (Services
// binAction): dump/close/open, volcanic ash, compost potion,
// bottomless/bucket take, or adding an item.
func (s *shared) binAction(p *game.Player, patch *Patch, action string, used ...int) {
	var usedID, usedSlot = -1, -1
	if len(used) > 0 {
		usedID = used[0]
	}
	if len(used) > 1 {
		usedSlot = used[1]
	}
	state := s.stateFor(p, patch)
	bin := binFor(state)
	capacity := binCapacity(patch)
	inv := p.Inventory()
	if usedID >= 0 && s.isNoted(usedID) {
		p.SendMessage("You cannot use noted items on a compost bin.")
		return
	}
	switch action {
	case "dump":
		if stInt(bin, "count") > 0 {
			s.confirmDump(p, patch, bin)
		}
		return
	case "close":
		if stInt(bin, "count") != capacity {
			p.SendMessage(fmt.Sprintf("The bin needs %d items before you can close it.", capacity))
			return
		}
		s.pushLid(p, binCloseSound, "You close the compost bin.")
		s.after(p, 1, func() {
			if stInt64(bin, "closedAt") == 0 {
				bin["closedAt"] = s.now()
			}
			bin["open"] = false
			p.SendMessage("The contents have begun to rot.")
			s.syncPatchFull(p, patch)
		})
		return
	case "open":
		rotting := 60
		if stInt(bin, "tier") == 2 {
			rotting = 90
		}
		if stInt64(bin, "closedAt") == 0 || s.now()-stInt64(bin, "closedAt") < int64(rotting)*minuteMillis {
			p.SendMessage("The contents have not finished rotting.")
			return
		}
		s.pushLid(p, binOpenSound, "You open the compost bin.")
		s.after(p, 1, func() {
			bin["open"] = true
			s.syncPatchFull(p, patch)
		})
		return
	}
	if usedID == s.tables.ItemID("Volcanic ash") {
		amount := 25
		if capacity == 30 {
			amount = 50
		}
		if stInt(bin, "tier") != 2 || !stBool(bin, "open") || inv.GetAmount(usedID) < amount {
			p.SendMessage(fmt.Sprintf("Use %d volcanic ash on an open bin of supercompost.", amount))
			return
		}
		inv.DeleteNumber(usedID, amount)
		bin["tier"] = 3
		return
	}
	if usedID >= 0 && compostPotionRe.MatchString(s.itemName(usedID)) {
		if !stBool(bin, "open") || stInt(bin, "tier") != 1 {
			p.SendMessage("Use this on an open bin of compost.")
			return
		}
		s.dose(p, usedID)
		bin["tier"] = 2
		return
	}
	bottomless := usedID >= 0 && s.itemName(usedID) == "Bottomless compost bucket"
	if usedID == s.tables.ItemID("Bucket") || action == "empty" || action == "take" || bottomless {
		if !stBool(bin, "open") || stInt(bin, "count") == 0 {
			p.SendMessage("Open a finished compost bin first.")
			return
		}
		if bottomless {
			bucket := inv.ForSlot(usedSlot)
			if bucket.ID() != usedID || stInt(bin, "tier") == 4 || !s.chargeBottomless(p, stInt(bin, "tier"), &bucket, 1) {
				return
			}
			inv.SetItem(usedSlot, bucket)
			inv.RefreshItems()
			s.takenFromBin(p, patch, bin)
			return
		}
		if !s.canTakeBinProduct(p, bin) {
			return
		}
		s.startBinWork(p, patch, &binInput{bin: bin}, "take-bin")
		return
	}
	if usedID >= 0 {
		if stInt64(bin, "closedAt") != 0 || stBool(bin, "open") || stInt(bin, "count") >= capacity {
			p.SendMessage("You cannot add anything else to this bin.")
			return
		}
		name := s.itemName(usedID)
		herb := s.tables.CropByProduce(usedID)
		superItem := superCompostItems[name] || (herb != nil && herb.Type == "HERB" && superHerbs[herb.Key])
		if !superItem && !compostItems[name] && herb == nil {
			p.SendMessage("That cannot be composted.")
			return
		}
		input := &binInput{id: usedID, superItem: superItem, tomato: name == "Tomato", bin: bin}
		count := stInt(bin, "count")
		superCount := stInt(bin, "super")
		if count > 0 && (superItem && superCount < count || !superItem && superCount > 0) {
			s.confirmBinMix(p, patch, input, usedSlot)
		} else {
			s.startBinWork(p, patch, input, "fill-bin")
		}
		return
	}
	rotting := ""
	if stInt64(bin, "closedAt") != 0 && !stBool(bin, "open") {
		rotting = ", rotting"
	}
	p.SendMessage(fmt.Sprintf("The compost bin contains %d/%d items%s.", stInt(bin, "count"), capacity, rotting))
}

// compostPotionRe matches "Compost potion(1)" … "(4)".
var compostPotionRe = regexp.MustCompile(`^Compost potion\([1-4]\)$`)

// Bin sounds (Services: rev 241 gamevals with the sounds
// captured on the bin, recording 1858).
const (
	binCloseSound = 2428
	binOpenSound  = 2429
	binTakeSound  = 2436
)

// superCompostItems are the items that make supercompost
// (Services SUPER).
var superCompostItems = map[string]bool{
	"Pineapple": true, "Tenti pineapple": true, "Watermelon": true, "Coconut": true,
	"Half coconut": true, "Coconut shell": true, "Papaya fruit": true, "Calquat fruit": true,
	"Poison ivy berries": true, "White berries": true, "Jangerberries": true, "Mushroom": true,
	"Dragonfruit": true, "Snape grass": true, "Celastrus bark": true, "White lily": true,
	"White tree fruit": true, "Oak roots": true, "Willow roots": true, "Maple roots": true,
	"Yew roots": true, "Magic roots": true,
}

// compostItems are the items that make ordinary compost
// (Services COMPOST).
var compostItems = map[string]bool{
	"Weeds": true, "Grain": true, "Kebab": true, "Varlamorian kebab": true, "Flax": true,
	"Cotton boll": true, "Redberries": true, "Cadava berries": true, "Dwellberries": true,
	"Potato": true, "Onion": true, "Cabbage": true, "Tomato": true, "Sweetcorn": true,
	"Strawberry": true, "Lemon": true, "Lime": true, "Cooking apple": true, "Banana": true,
	"Orange": true, "Curry leaf": true, "Peach": true, "Watermelon slice": true,
	"Barley malt": true, "Hammerstone hops": true, "Asgarnian hops": true, "Jute fibre": true,
	"Kelda hops": true, "Yanillian hops": true, "Krandorian hops": true, "Wildblood hops": true,
	"Marigolds": true, "Rosemary": true, "Nasturtiums": true, "Woad leaf": true,
	"Limpwurt root": true, "Willow branch": true, "Rotten apple": true, "Apple mush": true,
	"Seaweed": true, "Edible seaweed": true, "Giant seaweed": true, "Potato cactus": true,
	"Leaves": true, "Oak leaves": true, "Willow leaves": true, "Maple leaves": true,
	"Yew leaves": true, "Magic leaves": true,
}

// superHerbs are the herbs that make supercompost (Services
// SUPER_HERBS).
var superHerbs = map[string]bool{
	"TOADFLAX": true, "AVANTOE": true, "KWUARM": true, "SNAPDRAGON": true, "HUASCA": true,
	"CADANTINE": true, "LANTADYME": true, "DWARF_WEED": true, "TORSTOL": true,
}

// confirmBinMix asks before mixing super and ordinary
// ingredients (Services confirmBinMix): the Wiki specifies a
// mixing warning; no indexed capture establishes its exact
// wording.
func (s *shared) confirmBinMix(p *game.Player, patch *Patch, input *binInput, slot int) {
	inv := p.Inventory()
	item := inv.ForSlot(slot)
	if item.ID() != input.id || item.Amount() <= 0 {
		return
	}
	position := p.Location()
	area := p.Area()
	bin := input.bin
	s.choose(p, []choiceEntry{
		{"Yes, mix the ingredients.", func() {
			if p.Location() != position || p.Area() != area || s.stateFor(p, patch) == nil || !sameMap(binFor(s.stateFor(p, patch)), bin) {
				return
			}
			if current := inv.ForSlot(slot); current.ID() != input.id {
				return
			}
			s.startBinWork(p, patch, input, "fill-bin")
		}},
		{"No, keep the ingredients.", func() {}},
	}, "Mixing these ingredients will produce normal compost. Continue?")
}

// confirmDump asks before discarding a bin's contents
// (Services confirmDump): the Wiki permits discarding; no
// indexed capture establishes the Dump prompt or timing.
func (s *shared) confirmDump(p *game.Player, patch *Patch, bin map[string]any) {
	position := p.Location()
	area := p.Area()
	s.choose(p, []choiceEntry{
		{"Yes, discard the contents.", func() {
			if p.Location() != position || p.Area() != area {
				return
			}
			if state := s.stateFor(p, patch); state != nil && sameMap(binFor(state), bin) {
				delete(state, "bin")
				s.syncPatchFull(p, patch)
				p.SendMessage("You empty the compost bin.")
			}
		}},
		{"No, keep them.", func() {}},
	}, "Discard all contents of this compost bin?")
}

// pushLid plays the bin lid animation + sound with a spam
// line (Services pushLid).
func (s *shared) pushLid(p *game.Player, soundID int, line string) {
	p.PerformAnimation(animBinLid, 0)
	sound(p, soundID)
	spam(p, line)
}

// takenFromBin takes one product out of a bin (Services
// takenFromBin): the tier XP and the count decrement.
func (s *shared) takenFromBin(p *game.Player, patch *Patch, bin map[string]any) {
	tier := stInt(bin, "tier")
	if tier < 1 || tier > 4 {
		tier = 1
	}
	s.award(p, []int{0, 45, 85, 100, 45}[tier], nil)
	count := stInt(bin, "count") - 1
	if count <= 0 {
		if state := s.stateFor(p, patch); state != nil {
			delete(state, "bin")
		}
	} else {
		bin["count"] = count
	}
	s.syncPatchFull(p, patch)
}

// binBottomless finds a bottomless compost bucket in the
// inventory that can take this bin's tier (Services
// binBottomless): one item, 0–9998 charges, and an empty
// bucket or one already holding this tier.
func (s *shared) binBottomless(p *game.Player, bin map[string]any) (game.Item, int, bool) {
	tier := stInt(bin, "tier")
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		item := p.Inventory().ForSlot(slot)
		if item.Amount() != 1 {
			continue
		}
		name := s.itemName(item.ID())
		if name != "Bottomless compost bucket" {
			continue
		}
		charges, ok := metaInt(item, "farming:charges")
		if !ok || charges < 0 || charges > 9998 {
			continue
		}
		if charges > 0 {
			if bucketTier, ok := metaInt(item, "farming:tier"); !ok || bucketTier != tier {
				continue
			}
		}
		return item, slot, true
	}
	return game.Item{}, -1, false
}

// canTakeBinProduct reports whether the player can take a bin
// product (Services canTakeBinProduct): rotten tomatoes need
// only space; compost needs a bucket or a bottomless bucket.
func (s *shared) canTakeBinProduct(p *game.Player, bin map[string]any) bool {
	if stInt(bin, "tier") == rottenTomatoTier {
		if p.Inventory().GetAddableAmount(game.NewItem(s.tables.ItemID("Rotten tomato"), 1)) > 0 {
			return true
		}
		p.SendMessage("You don't have space to hold a rotten tomato, squishy though it may be.")
		return false
	}
	if p.Inventory().Contains(s.tables.ItemID("Bucket")) {
		return true
	}
	if _, _, ok := s.binBottomless(p, bin); ok {
		return true
	}
	p.SendMessage("You need an empty bucket or a suitable bottomless compost bucket with room.")
	return false
}

// takeBinStep steps a take-bin job (Services takeBinStep):
// buckets are filled one at a time, the scoop and its sound,
// the bucket a tick later, every four ticks.
func (s *shared) takeBinStep(p *game.Player, work *farmWork) bool {
	if work == nil || work.input == nil || work.input.bin == nil {
		return false
	}
	bin := work.input.bin
	patch := work.patch
	if s.stateFor(p, patch) == nil || !sameMap(binFor(s.stateFor(p, patch)), bin) || !stBool(bin, "open") || stInt(bin, "count") == 0 || !s.canTakeBinProduct(p, bin) {
		return false
	}
	if !work.depositing {
		p.PerformAnimation(animFillBin, 0)
		sound(p, binTakeSound)
		work.depositing = true
		work.nextTick = s.tick + 1
		return true
	}
	inv := p.Inventory()
	tier := stInt(bin, "tier")
	if tier == rottenTomatoTier || inv.Contains(s.tables.ItemID("Bucket")) {
		if tier != rottenTomatoTier {
			inv.DeleteNumber(s.tables.ItemID("Bucket"), 1)
		}
		inv.AddItem(game.NewItem(s.tables.ItemID(compostNames[tier]), 1))
		s.ask("farming:bin-taken", map[string]any{"player": p, "itemId": s.tables.ItemID(compostNames[tier])})
	} else {
		bucket, slot, ok := s.binBottomless(p, bin)
		if !ok || !s.chargeBottomless(p, tier, &bucket, 1) {
			return false
		}
		inv.SetItem(slot, bucket)
		inv.RefreshItems()
	}
	s.takenFromBin(p, patch, bin)
	work.depositing = false
	if stInt(bin, "count") > 0 && (tier == rottenTomatoTier || inv.Contains(s.tables.ItemID("Bucket"))) {
		work.nextTick = s.tick + 3
		return true
	}
	if _, _, ok := s.binBottomless(p, bin); ok && stInt(bin, "count") > 0 {
		work.nextTick = s.tick + 3
		return true
	}
	return false
}

// dose drinks one dose of a compost potion, leaving the next
// dose or a vial (Services dose).
func (s *shared) dose(p *game.Player, id int) {
	name := s.itemName(id)
	matches := compostPotionRe.FindStringSubmatch(name)
	if matches == nil {
		return
	}
	count, _ := strconv.Atoi(matches[1])
	p.Inventory().DeleteNumber(id, 1)
	next := "Vial"
	if count > 1 {
		next = fmt.Sprintf("Compost potion(%d)", count-1)
	}
	p.Inventory().AddItem(game.NewItem(s.tables.ItemID(next), 1))
}

// chargeBottomless adds compost charges to a bottomless bucket
// (Services chargeBottomless): 2 charges per item, at most
// 10000; a bucket holding another tier must be emptied first.
func (s *shared) chargeBottomless(p *game.Player, tier int, bucket *game.Item, amount int) bool {
	if bucket == nil {
		return false
	}
	charges, _ := metaInt(*bucket, "farming:charges")
	if charges > 0 {
		if bucketTier, ok := metaInt(*bucket, "farming:tier"); !ok || bucketTier != tier {
			p.SendMessage("Empty the bucket before changing compost type.")
			return false
		}
	}
	if charges+amount*2 > 10000 {
		p.SendMessage("The bucket is full.")
		return false
	}
	setMetaInt(bucket, "farming:charges", charges+amount*2)
	setMetaInt(bucket, "farming:tier", tier)
	charged := s.tables.ItemID("Bottomless compost bucket(4)")
	if charged < 0 {
		charged = bucket.ID()
	}
	bucket.SetID(charged)
	return true
}

// fillBottomless fills a bottomless bucket from compost items
// (Services fillBottomless): the complete conversion is
// planned before committing either charges or returned
// buckets. In Go the plan is computed first (charges room,
// input amount, output space) and only then committed — the
// same all-or-nothing outcome without a container clone.
func (s *shared) fillBottomless(p *game.Player, bucketSlot, inputSlot int, tier int, noted bool) {
	inv := p.Inventory()
	bucket := inv.ForSlot(bucketSlot)
	input := inv.ForSlot(inputSlot)
	if bucket.ID() < 0 || input.ID() < 0 || bucketSlot == inputSlot {
		return
	}
	if s.isNoted(bucket.ID()) {
		return
	}
	charges, _ := metaInt(bucket, "farming:charges")
	amount := 1
	if noted {
		amount = minInt(input.Amount(), (10000-charges)/2)
	}
	if amount <= 0 {
		p.SendMessage("The bucket is full.")
		return
	}
	emptyID := s.tables.ItemID("Bucket")
	outputID := emptyID
	if noted {
		if obj := s.tables.defs.GetItem(emptyID); obj != nil && obj.Note >= 0 {
			outputID = obj.Note
		}
	}
	output := game.NewItem(outputID, amount)
	if inv.GetAddableAmount(output) < amount {
		p.SendMessage("You don't have enough inventory space to do that.")
		return
	}
	planned := bucket
	if !s.chargeBottomless(p, tier, &planned, amount) {
		return
	}
	inv.DeleteAtSlot(inputSlot, amount, false)
	inv.SetItem(bucketSlot, planned)
	inv.AddItem(output)
	inv.RefreshItems()
}

// useBottomless pours compost from a bottomless bucket onto a
// patch (Services useBottomless).
func (s *shared) useBottomless(p *game.Player, patch *Patch, id, slot int) {
	bucket := p.Inventory().ForSlot(slot)
	if bucket.ID() != id {
		return
	}
	charges, _ := metaInt(bucket, "farming:charges")
	if charges == 0 {
		p.SendMessage("The bucket is empty.")
		return
	}
	tier, _ := metaInt(bucket, "farming:tier")
	s.pourCompost(p, patch, tier, func() bool {
		current := p.Inventory().ForSlot(slot)
		if current.ID() != id {
			return false
		}
		left, _ := metaInt(current, "farming:charges")
		if left == 0 {
			return false
		}
		setMetaInt(&current, "farming:charges", left-1)
		if left == 1 {
			current.SetID(s.tables.ItemID("Bottomless compost bucket"))
		}
		p.Inventory().SetItem(slot, current)
		p.Inventory().RefreshItems()
		return true
	})
}

// ---------------------------------------------------------------------------
// Item-on-item recipes (Services farmingItemPair)
// ---------------------------------------------------------------------------

// produceContainers are the sack/basket fill rows (Services
// CONTAINERS): produce, plural, capacity.
var produceContainers = [][3]any{
	{"Potato", "Potatoes", 10}, {"Onion", "Onions", 10}, {"Cabbage", "Cabbages", 10},
	{"Cooking apple", "Apples", 5}, {"Banana", "Bananas", 5}, {"Orange", "Oranges", 5},
	{"Strawberry", "Strawberries", 5}, {"Tomato", "Tomatoes", 5},
}

// itemIDsByName returns every item id with this cache display
// name, in id order (the two "Hay sack" ids for the scarecrow
// both share the name).
func (s *shared) itemIDsByName(name string) []int {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return nil
	}
	var ids []int
	for id := 0; id < s.tables.defs.GetCounts().Items; id++ {
		if obj := s.tables.defs.GetItem(id); obj != nil && obj.Name == name {
			ids = append(ids, id)
		}
	}
	return ids
}

// farmingItemPair handles item-on-item uses (Services
// farmingItemPair): scarecrow making, filled plant pot +
// seed, seedling + watering can, bottomless filling,
// volcanic ash + supercompost, compost potion + compost,
// and produce containers.
func (s *shared) farmingItemPair(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	inv := p.Inventory()
	if !inv.Contains(a) || !inv.Contains(b) {
		return
	}
	nameA, nameB := s.itemName(a), s.itemName(b)
	haySacks := s.itemIDsByName("Hay sack")
	haySack, haySack2 := -1, -1
	if len(haySacks) > 0 {
		haySack = haySacks[0]
	}
	if len(haySacks) > 1 {
		haySack2 = haySacks[1]
	}
	if (a == haySack && nameB == "Bronze spear" || b == haySack && nameA == "Bronze spear") ||
		(a == haySack2 && nameB == "Watermelon" || b == haySack2 && nameA == "Watermelon") {
		event.Handled = true
		if !s.hasLevel(p, scarecrowLevel, "scarecrow") {
			return
		}
		inv.DeleteNumber(a, 1)
		inv.DeleteNumber(b, 1)
		finished := nameA == "Watermelon" || nameB == "Watermelon"
		if finished {
			inv.AddItem(game.NewItem(s.tables.ItemID("Scarecrow"), 1))
			s.award(p, 250, nil)
		} else {
			inv.AddItem(game.NewItem(haySack2, 1))
		}
		return
	}
	var seedCrop *Crop
	var seedID int
	for _, id := range []int{a, b} {
		if c := s.tables.CropBySeed(id); c != nil && c.Sapling >= 0 {
			seedCrop = c
			seedID = id
		}
	}
	filledPot := s.tables.ItemID("Filled plant pot")
	if seedCrop != nil && (a == filledPot || b == filledPot) {
		event.Handled = true
		if !s.requireTool(p, "Gardening trowel") {
			return
		}
		if !s.hasLevel(p, seedCrop.Level, "seedling") {
			return
		}
		inv.DeleteNumber(seedID, 1)
		inv.DeleteNumber(filledPot, 1)
		inv.AddItem(game.NewItem(seedCrop.Seedling, 1))
		return
	}
	var seedlingCrop *Crop
	for _, id := range []int{a, b} {
		if c := s.tables.CropBySeedling(id); c != nil {
			seedlingCrop = c
		}
	}
	if seedlingCrop != nil {
		canID := b
		canSlot := event.UsedWithItemSlot
		seedlingSlot := event.UsedItemSlot
		if a == seedlingCrop.Seedling {
			canID = b
		} else {
			canID = a
			canSlot = event.UsedItemSlot
			seedlingSlot = event.UsedWithItemSlot
		}
		canName := s.itemName(canID)
		if !wateringCanRe.MatchString(canName) {
			return
		}
		event.Handled = true
		if !s.water(p, canID, canSlot) {
			return
		}
		slot := inv.ForSlot(seedlingSlot)
		saplingAt := nextGrowth(s.now(), growthTickMinutes, farmOffset(s.farmFor(p)))
		slot.SetID(seedlingCrop.WateredSeedling)
		setMetaInt(&slot, "farming:sapling-at", int(saplingAt))
		inv.SetItem(seedlingSlot, slot)
		s.noteSeedling(p, saplingAt)
		inv.RefreshItems()
		return
	}
	bucketFirst := nameA == "Bottomless compost bucket"
	if bucketFirst || nameB == "Bottomless compost bucket" {
		inputID := b
		bucketSlot, inputSlot := event.UsedItemSlot, event.UsedWithItemSlot
		if !bucketFirst {
			inputID = a
			bucketSlot, inputSlot = event.UsedWithItemSlot, event.UsedItemSlot
		}
		def := s.tables.defs.GetItem(inputID)
		noted := def != nil && def.NoteTemplate >= 0
		baseID := inputID
		if noted && def != nil && def.Note >= 0 {
			baseID = def.Note
		}
		tier := 0
		for i, name := range compostNames[1:4] {
			if s.tables.ItemID(name) == baseID {
				tier = i + 1
			}
		}
		if tier > 0 {
			event.Handled = true
			s.fillBottomless(p, bucketSlot, inputSlot, tier, noted)
			return
		}
	}
	compostTier := 0
	for i, name := range compostNames[1:4] {
		if s.tables.ItemID(name) == a || s.tables.ItemID(name) == b {
			compostTier = i + 1
		}
	}
	if compostTier == 2 && (a == s.tables.ItemID("Volcanic ash") || b == s.tables.ItemID("Volcanic ash")) {
		event.Handled = true
		if inv.GetAmount(s.tables.ItemID("Volcanic ash")) < 2 {
			p.SendMessage("You need two volcanic ash.")
			return
		}
		inv.DeleteNumber(s.tables.ItemID("Volcanic ash"), 2)
		inv.DeleteNumber(s.tables.ItemID("Supercompost"), 1)
		inv.AddItem(game.NewItem(s.tables.ItemID("Ultracompost"), 1))
		return
	}
	var potion int = -1
	for _, id := range []int{a, b} {
		if compostPotionRe.MatchString(s.itemName(id)) {
			potion = id
		}
	}
	if compostTier == 1 && potion >= 0 {
		event.Handled = true
		s.dose(p, potion)
		inv.DeleteNumber(s.tables.ItemID("Compost"), 1)
		inv.AddItem(game.NewItem(s.tables.ItemID("Supercompost"), 1))
		return
	}
	for _, row := range produceContainers {
		produce, plural, capacity := row[0].(string), row[1].(string), row[2].(int)
		if a != s.tables.ItemID(produce) && b != s.tables.ItemID(produce) {
			continue
		}
		container := b
		if a == s.tables.ItemID(produce) {
			container = b
		} else {
			container = a
		}
		containerName := s.itemName(container)
		current := -1
		if containerName == "Empty sack" && capacity == 10 || containerName == "Basket" && capacity == 5 {
			current = 0
		} else if strings.HasPrefix(containerName, plural+"(") {
			if m := containerCountRe.FindStringSubmatch(containerName); m != nil {
				current, _ = strconv.Atoi(m[1])
			}
		}
		if current < 0 || current >= capacity {
			continue
		}
		event.Handled = true
		amount := minInt(capacity-current, inv.GetAmount(s.tables.ItemID(produce)))
		inv.DeleteNumber(s.tables.ItemID(produce), amount)
		inv.DeleteNumber(container, 1)
		inv.AddItem(game.NewItem(s.tables.ItemID(fmt.Sprintf("%s(%d)", plural, current+amount)), 1))
		return
	}
}

// containerCountRe matches the count in "Potatoes(7)".
var containerCountRe = regexp.MustCompile(`\((\d+)\)$`)

// wateringCanRe matches watering cans (Services seedling
// watering: Watering can, Watering can(1-8), Magic watering
// can, Gricoller's can).
var wateringCanRe = regexp.MustCompile(`^Watering can(?:\([1-8]\))?$|^Magic watering can$|^Gricoller's can$`)

// ---------------------------------------------------------------------------
// Seedling growth (Services growSeedlings)
// ---------------------------------------------------------------------------

// growSeedlings turns due watered seedlings into saplings in
// the inventory and banks, and returns when the next one is
// due, or MaxInt64 (Services growSeedlings).
func (s *shared) growSeedlings(p *game.Player, now int64) int64 {
	next := int64(math.MaxInt64)
	if p == nil || !s.tablesOK() {
		return next
	}
	containers := []interface {
		Items() []game.Item
		SetItem(slot int, item game.Item)
		RefreshItems()
	}{p.Inventory()}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			containers = append(containers, bank)
		}
	}
	for _, container := range containers {
		changed := false
		items := container.Items()
		for slot, item := range items {
			if item.Amount() <= 0 {
				continue
			}
			crop := s.tables.CropByWateredSeedling(item.ID())
			if crop == nil {
				continue
			}
			at, hasAt := metaInt64(item, "farming:sapling-at")
			if !hasAt {
				due := nextGrowth(now, growthTickMinutes, farmOffset(s.farmFor(p)))
				setMetaInt(&item, "farming:sapling-at", int(due))
				container.SetItem(slot, item)
				if due < next {
					next = due
				}
			} else if now >= at {
				item.SetID(crop.Sapling)
				clearMeta(&item, "farming:sapling-at")
				container.SetItem(slot, item)
				changed = true
			} else if at < next {
				next = at
			}
		}
		if changed {
			container.RefreshItems()
		}
	}
	return next
}

// shiftSaplingMetaIn moves every "farming:sapling-at" item
// meta in the inventory and banks `ms` forward (Patches
// advanceTime).
func (s *shared) shiftSaplingMetaIn(p *game.Player, ms int64) {
	if p == nil {
		return
	}
	containers := []interface {
		Items() []game.Item
		SetItem(slot int, item game.Item)
	}{p.Inventory()}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			containers = append(containers, bank)
		}
	}
	for _, container := range containers {
		items := container.Items()
		for slot, item := range items {
			if at, ok := metaInt64(item, "farming:sapling-at"); ok {
				setMetaInt(&item, "farming:sapling-at", int(at-ms))
				container.SetItem(slot, item)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Water answers (Services waterContainers / humidified,
// Patches useWater)
// ---------------------------------------------------------------------------

// onWaterContainers answers "magic:water-containers"
// (Humidify): seedlings become watered seedlings, part-filled
// watering cans become Watering can(8).
func (s *shared) onWaterContainers(payload any) {
	req, ok := payload.(*lunar.WaterContainersRequest)
	if !ok || req == nil || req.Player == nil || req.Containers == nil || !s.tablesOK() {
		return
	}
	for _, crop := range s.tables.Crops {
		if crop != nil && crop.Seedling >= 0 {
			req.Containers[crop.Seedling] = crop.WateredSeedling
		}
	}
	for charges := 1; charges < 8; charges++ {
		req.Containers[s.tables.ItemID(fmt.Sprintf("Watering can(%d)", charges))] = s.tables.ItemID("Watering can(8)")
	}
}

// onHumidified handles "magic:humidified": assign the same
// persistent farming-clock deadline used for hand-watered
// seedlings.
func (s *shared) onHumidified(payload any) {
	event, ok := payload.(*lunar.HumidifiedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.noteSeedling(event.Player, s.growSeedlings(event.Player, s.now()))
}

// useWaterRequest is the "farming:use-water" payload
// (Patches useWater): find a watering can and pour it; when
// Check is set, only report whether one exists.
type useWaterRequest struct {
	Player *game.Player
	Check  bool
	Used   bool
}

// onUseWater answers "farming:use-water" (Patches useWater):
// the first watering can in the inventory (a Gricoller's can
// only when it holds water) is poured, or, when Check is set,
// only marked used. Construction's garden plants ask in the
// map shape ({player, check, used}); both shapes are
// answered (Phase 206: the map asker read used=false
// forever, so POH garden planting always refused).
func (s *shared) onUseWater(payload any) {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		check, _ := m["check"].(bool)
		used, _ := m["used"].(bool)
		if p == nil || used {
			return
		}
		req := &useWaterRequest{Player: p, Check: check}
		s.onUseWater(req)
		m["used"] = req.Used
		return
	}
	req, ok := payload.(*useWaterRequest)
	if !ok || req == nil || req.Player == nil || req.Used || !s.tablesOK() {
		return
	}
	inv := req.Player.Inventory()
	for slot := 0; slot < inv.Capacity(); slot++ {
		item := inv.ForSlot(slot)
		if !isWateringCanName(s.itemName(item.ID())) {
			continue
		}
		if s.itemName(item.ID()) == "Gricoller's can" {
			if charges, _ := metaInt(item, gricollerWaterMeta); charges <= 0 {
				continue
			}
		}
		if req.Check {
			req.Used = true
		} else {
			req.Used = s.pour(req.Player, slot, item)
		}
		return
	}
}

// ---------------------------------------------------------------------------
// Equipment effects + settings login (Patches addFarmerSetText,
// Services settingsLogin)
// ---------------------------------------------------------------------------

// farmerSetText is the set-text enum id for the full Farmer's
// outfit (Patches FARMER_SET_TEXT, enum-3047 text 19).
const farmerSetText = 19

// onEquipmentEffects answers "equipment:effects" (Patches
// addFarmerSetText): the full Farmer's outfit adds its set
// text. The event has no Go producer (EquipmentStats is not
// ported), so this never fires today.
func (s *shared) onEquipmentEffects(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if s.outfitMultiplier(req.Player) >= 1.025 {
		req.SetTexts = append(req.SetTexts, farmerSetText)
	}
}

// settingsLogin restores the pot-smashing switch on login and
// migrates the gardener's old per-player "don't ask again"
// onto the protection confirmation setting once (Services
// settingsLogin). The Settings plugin is not ported, so the
// confirmation lives in the farm state instead (see
// gardenerNoAsk).
func (s *shared) settingsLogin(p *game.Player) {
	if p == nil {
		return
	}
	farm := s.farmFor(p)
	if barbarian, ok := farm["barbarian"].(map[string]any); ok && stBool(barbarian, "autoSmash") {
		sendVarbit(p, 9614, 1)
	}
}

// ---------------------------------------------------------------------------
// Tool leprechaun + gardeners (Services farmingItemOnNpc,
// farmingNpc, gardenerProtection, askGardener)
// ---------------------------------------------------------------------------

// toolCapacity is how many of a tool the leprechaun stores
// (Services TOOL_CAPACITY): 100 for tools, 1000 for plant
// cure and compost, 1 for Gricoller's can and the bottomless
// bucket, 1 for watering cans, 0 for anything else.
func (s *shared) toolCapacity(name string) int {
	switch name {
	case "Rake", "Seed dibber", "Spade", "Secateurs", "Magic secateurs", "Gardening trowel":
		return 100
	case "Plant cure", "Bucket", "Compost", "Supercompost", "Ultracompost":
		return 1000
	case "Gricoller's can", "Bottomless compost bucket":
		return 1
	}
	if isWateringCanName(name) {
		return 1
	}
	return 0
}

// storeTool stores one inventory slot's tools with the
// leprechaun (Services storeTool): at most `maximum`, and a
// different kind of secateurs cannot be stored while another
// kind is held.
func (s *shared) storeTool(p *game.Player, slot int, maximum int) bool {
	inv := p.Inventory()
	item := inv.ForSlot(slot)
	if item.ID() < 0 {
		return false
	}
	id := item.ID()
	if s.isNoted(id) {
		if obj := s.tables.defs.GetItem(id); obj != nil && obj.Note >= 0 {
			id = obj.Note
		}
	}
	name := s.itemName(id)
	watering := isWateringCanName(name)
	capacity := s.toolCapacity(name)
	if capacity == 0 {
		return false
	}
	farm := s.farmFor(p)
	tools := farmTools(farm)
	if strings.Contains(strings.ToLower(name), "secateurs") {
		for key, count := range tools {
			if numInt(count) > 0 && key != strconv.Itoa(id) && strings.Contains(strings.ToLower(s.itemName(mustAtoi(key))), "secateurs") {
				p.SendMessage("Withdraw your stored secateurs before storing a different kind.")
				return true
			}
		}
	}
	used := 0
	for key, count := range tools {
		other := s.itemName(mustAtoi(key))
		switch {
		case watering && isWateringCanName(other):
			used += numInt(count)
		case strings.Contains(strings.ToLower(name), "secateurs") && strings.Contains(strings.ToLower(other), "secateurs"):
			used += numInt(count)
		case other == name:
			used += numInt(count)
		}
	}
	amount := minInt(minInt(inv.GetAmount(item.ID()), capacity-used), maximum)
	if amount <= 0 {
		p.SendMessage("I cannot store any more of those.")
		return true
	}
	if capacity == 1 {
		setToolMeta(farm, id, item)
		inv.DeleteAtSlot(slot, 1, true)
	} else {
		inv.DeleteNumber(item.ID(), amount)
	}
	tools[strconv.Itoa(id)] = numInt(tools[strconv.Itoa(id)]) + amount
	return true
}

// mustAtoi parses an int, returning -1 on failure.
func mustAtoi(text string) int {
	v, err := strconv.Atoi(text)
	if err != nil {
		return -1
	}
	return v
}

// setToolMeta stores a capacity-1 tool's item meta in the
// farm state (Services storeTool: farm.toolMeta[id] =
// cloneMeta). Only the farming meta keys are kept, decoded
// to plain values so the farm state stays JSON-safe.
func setToolMeta(farm map[string]any, id int, item game.Item) {
	meta, ok := farm["toolMeta"].(map[string]any)
	if !ok {
		meta = map[string]any{}
		farm["toolMeta"] = meta
	}
	stored := map[string]any{}
	for _, key := range []string{"farming:water", "farming:charges", "farming:tier"} {
		if raw, ok := item.GetMetaValue(key); ok {
			var value any
			if err := json.Unmarshal(raw, &value); err == nil {
				stored[key] = value
			}
		}
	}
	meta[strconv.Itoa(id)] = stored
}

// farmingItemOnNpc handles item-on-leprechaun (Services
// farmingItemOnNpc): tools are stored, harvested produce is
// noted. The Bank PIN guard is a no-op (no Bank PIN in Go).
func (s *shared) farmingItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	name := strings.ToLower(event.DefinitionName)
	if !strings.Contains(name, "leprechaun") {
		return
	}
	event.Handled = true
	id := event.ItemID
	if !p.Inventory().Contains(id) {
		return
	}
	def := s.tables.defs.GetItem(id)
	unnoted := id
	if def != nil && def.NoteTemplate >= 0 && def.Note >= 0 {
		unnoted = def.Note
	}
	itemName := s.itemName(unnoted)
	if s.toolCapacity(itemName) > 0 {
		if !p.Location().IsWithinDistance(event.Target.Location(), 5) {
			return
		}
	}
	if s.storeTool(p, event.Slot, math.MaxInt) {
		return
	}
	harvested := itemName == "Weeds" || itemName == "Willow branch"
	if !harvested {
		for _, crop := range s.tables.Crops {
			if crop == nil {
				continue
			}
			if crop.Sapling == id {
				harvested = true
			}
			if !woodTreeTypes[crop.Type] && crop.Produce == id {
				harvested = true
			}
			if crop.Type == "HERB" && strings.EqualFold(strings.TrimPrefix(s.itemName(crop.Produce), "Grimy "), itemName) {
				harvested = true
			}
		}
	}
	loc := event.Target.Location()
	if itemName == "Cabbage" && loc.X > 3040 && loc.X < 3070 && loc.Y > 3280 && loc.Y < 3320 {
		p.SendMessage("I won't note cabbages here!")
		return
	}
	if !harvested || def == nil || def.NoteTemplate >= 0 || def.Note < 0 {
		p.SendMessage("I can note harvested produce and store farming tools.")
		return
	}
	amount := p.Inventory().GetAmount(id)
	noted := game.NewItem(def.Note, amount)
	if p.Inventory().GetAddableAmount(noted) < amount {
		// Reserve the complete output after freeing the
		// produce slots: delete first, then add.
		p.Inventory().DeleteNumber(id, amount)
		p.Inventory().AddItem(noted)
		s.notedBox(p, id, amount)
		return
	}
	p.Inventory().DeleteNumber(id, amount)
	p.Inventory().AddItem(noted)
	s.notedBox(p, id, amount)
}

// notedBox shows the leprechaun's noting dialogue (Services
// notedBox): a mesbox line plus an object box with the
// unnoted item.
func (s *shared) notedBox(p *game.Player, itemID, amount int) {
	text := "The leprechaun exchanges your items for banknotes."
	if amount == 1 {
		text = "The leprechaun exchanges your item for a banknote."
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, itemID, text),
	))
}

// isGardenerPayment reports whether an NPC action is a
// gardener "Pay" option (Services isGardenerPayment).
func isGardenerPayment(action string) bool {
	return gardenerPayRe.MatchString(action)
}

var gardenerPayRe = regexp.MustCompile(`(?i)^pay(?:$| \()`)

// gardenerRange is how close a gardener stands to its patch
// (Services GARDENER_RANGE).
const gardenerRange = 10

// farmingNpc handles NPC clicks for Otto, Arno, the tool
// leprechaun and the gardeners (Services farmingNpc). A "Pay"
// option alone does not make an NPC a gardener: Bonzo, the
// Blast Furnace foreman and others advertise Pay, so a
// gardener only exists where a patch is nearby.
func (s *shared) farmingNpc(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	npc := event.NPC
	name := event.DefinitionName
	action := ""
	if event.Actions != nil && event.ClickType > 0 && event.ClickType-1 < len(event.Actions) {
		action = strings.ToLower(event.Actions[event.ClickType-1])
	}
	if name == "Otto Godblessed" && action == "talk-to" {
		event.Handled = true
		s.choose(p, []choiceEntry{
			{"Learn barbarian Farming", func() {
				if !p.Location().IsWithinDistance(npc.Location(), 5) {
					return
				}
				farm := s.farmFor(p)
				training := barbarianTraining(farm)
				switch {
				case stInt(training, "planting") == 0:
					training["planting"] = 1
					p.SendMessage("Plant a seed bare-handed, without carrying a seed dibber, then return to Otto.")
				case stInt(training, "planting") == 1:
					p.SendMessage("First successfully plant a seed bare-handed. Grapes do not count.")
				default:
					training["planting"] = 3
					sendVarbit(p, 9609, 3)
					if p.Skills().MaxLevel(game.SkillFarming) < 15 {
						p.SendMessage("You need level 15 Farming to learn pot-smashing.")
						return
					}
					switch stInt(training, "smashing") {
					case 0:
						training["smashing"] = 1
						training["autoSmash"] = true
						p.SendMessage("Plant a sapling and smash its empty pot, then return. Spirit trees do not count for training.")
					case 1:
						p.SendMessage("Plant a sapling and smash its empty pot before returning.")
					default:
						training["smashing"] = 3
						p.SendMessage("You have completed your barbarian Farming training.")
					}
					sendVarbit(p, 9610, stInt(training, "smashing"))
					if stBool(training, "autoSmash") {
						sendVarbit(p, 9614, 1)
					} else {
						sendVarbit(p, 9614, 0)
					}
				}
			}},
			{"Toggle automatic pot-smashing", func() {
				if !p.Location().IsWithinDistance(npc.Location(), 5) {
					return
				}
				training := barbarianTraining(s.farmFor(p))
				if stInt(training, "smashing") == 0 {
					p.SendMessage("Learn pot-smashing first.")
					return
				}
				on := !stBool(training, "autoSmash")
				training["autoSmash"] = on
				sendVarbit(p, 9614, boolToInt(on))
				p.SendMessage(fmt.Sprintf("Automatic pot-smashing is %s.", map[bool]string{true: "enabled", false: "disabled"}[on]))
			}},
		}, "")
		return
	}
	if name == "Arno" && action == "talk-to" {
		event.Handled = true
		farm := s.farmFor(p)
		s.choose(p, []choiceEntry{
			{map[bool]string{true: "Enable", false: "Disable"}[stBool(farm, "disableHesporiSeeds")] + " Hespori seed drops", func() {
				disabled := !stBool(farm, "disableHesporiSeeds")
				farm["disableHesporiSeeds"] = disabled
				p.SendMessage(fmt.Sprintf("Hespori seed drops %s.", map[bool]string{true: "disabled", false: "enabled"}[disabled]))
			}},
		}, "")
		return
	}
	if strings.Contains(strings.ToLower(name), "leprechaun") {
		event.Handled = true
		if !p.Location().IsWithinDistance(npc.Location(), 5) {
			return
		}
		if action == "deposit-all" {
			for slot := 0; slot < p.Inventory().Capacity(); slot++ {
				s.storeTool(p, slot, math.MaxInt)
			}
			return
		}
		s.openTools(p, npc)
		return
	}
	if !isGardenerPayment(action) && action != "pay-fare" && action != "talk-to" {
		return
	}
	pos := npc.Location()
	var patches []*Patch
	for _, patch := range s.tables.Patches {
		if patch.Z == pos.Z && absInt(patch.X-pos.X) <= gardenerRange && absInt(patch.Y-pos.Y) <= gardenerRange {
			patches = append(patches, patch)
		}
	}
	if len(patches) == 0 {
		return
	}
	farm := s.farmFor(p)
	var relevant []*Patch
	for _, patch := range patches {
		state := stateFor(farm, patch)
		cropKey := stString(state, "crop")
		crop := s.tables.Crops[cropKey]
		if crop != nil && (len(crop.Payment) > 0 || woodTreeTypes[crop.Type] || crop.Type == "FRUIT_TREE") {
			relevant = append(relevant, patch)
		}
	}
	hasPay := false
	for _, a := range event.Actions {
		if isGardenerPayment(a) {
			hasPay = true
		}
	}
	if !hasPay {
		return
	}
	event.Handled = true
	if len(relevant) == 0 {
		treePatch := false
		for _, patch := range patches {
			switch patch.Type {
			case "TREE", "FRUIT_TREE", "HARDWOOD_TREE", "SPIRIT_TREE", "CALQUAT":
				treePatch = true
			}
		}
		if treePatch {
			s.gardenerSays(p, npc, "You don't have a sapling planted in that patch. Plant one and I might agree to look after it for you.")
		} else {
			p.SendMessage("Plant a crop before asking me to look after it.")
		}
		return
	}
	entries := make([]choiceEntry, 0, len(relevant))
	for _, patch := range relevant {
		patch := patch
		state := s.stateFor(p, patch)
		crop := s.tables.Crops[stString(state, "crop")]
		verb := "Protect"
		if stString(state, "status") == "grown" && crop != nil && (woodTreeTypes[crop.Type] || crop.Type == "FRUIT_TREE") {
			verb = "Clear"
		}
		entries = append(entries, choiceEntry{
			text:   fmt.Sprintf("%s %s (%d, %d)", verb, crop.Name, patch.X, patch.Y),
			action: func() { s.askGardener(p, npc, patch) },
		})
	}
	if len(entries) == 1 {
		entries[0].action()
		return
	}
	s.choose(p, entries, "")
}

// barbarianTraining returns the player's barbarian training
// state, creating it (Services farmingNpc: Otto).
func barbarianTraining(farm map[string]any) map[string]any {
	if training, ok := farm["barbarian"].(map[string]any); ok {
		return training
	}
	training := map[string]any{"planting": 0, "smashing": 0, "autoSmash": false}
	farm["barbarian"] = training
	return training
}

// gardenerSays has an NPC say one line (Services
// gardenerSays).
func (s *shared) gardenerSays(p *game.Player, npc *game.NPC, text string) {
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewNpcDialogue(0, npc.ID, text),
	))
}

// paymentText names a gardener payment ("25 coconuts", "3
// baskets of strawberries") (Services paymentText).
func (s *shared) paymentText(payment [][2]int) string {
	parts := make([]string, 0, len(payment))
	for _, pair := range payment {
		id, count := pair[0], pair[1]
		name := strings.ToLower(s.itemName(id))
		if m := containerCountRe.FindStringSubmatch(name); m != nil {
			filled := name[:strings.Index(name, "(")]
			_ = m
			kind := "basket"
			if strings.HasSuffix(filled, "sack") {
				kind = "sack"
			}
			if count != 1 {
				kind += "s"
			}
			parts = append(parts, fmt.Sprintf("%d %s of %s", count, kind, filled))
			continue
		}
		if count == 1 || strings.HasSuffix(name, "s") {
			parts = append(parts, fmt.Sprintf("%d %s", count, name))
		} else {
			parts = append(parts, fmt.Sprintf("%d %ss", count, name))
		}
	}
	return strings.Join(parts, " and ")
}

// askGardener runs the gardener payment dialogue for one
// patch (Services askGardener): a grown tree is chopped for
// coins, otherwise protection is offered (with the "don't
// ask again" option, which lives in the farm state here —
// the Settings plugin is not ported).
func (s *shared) askGardener(p *game.Player, npc *game.NPC, patch *Patch) {
	if !nearPatch(p, patch) {
		return
	}
	state := s.stateFor(p, patch)
	crop := s.tables.Crops[stString(state, "crop")]
	if crop == nil {
		return
	}
	if stString(state, "status") == "grown" && (woodTreeTypes[crop.Type] || crop.Type == "FRUIT_TREE") {
		price := 200
		if crop.Type == "REDWOOD" {
			price = 2000
		}
		s.choose(p, []choiceEntry{
			{"Yes.", func() {
				if !nearPatch(p, patch) || !sameMap(s.stateFor(p, patch), state) {
					return
				}
				if !stBool(state, "checked") {
					p.SendMessage("Check the tree's health first.")
					return
				}
				if p.Inventory().GetAmount(game.CoinsItemID) < price {
					s.gardenerSays(p, npc, fmt.Sprintf("I'll want %d Coins to chop down your tree.", price))
					return
				}
				p.Inventory().DeleteNumber(game.CoinsItemID, price)
				s.clearPatch(p, patch)
			}},
			{"No.", func() {}},
		}, fmt.Sprintf("Pay %d Coins to have your tree chopped down?", price))
		return
	}
	if stString(state, "status") == "grown" {
		s.gardenerSays(p, npc, "That patch is already fully grown! I don't know what you want me to do with it!")
		return
	}
	if stBool(state, "protected") || stString(state, "status") == "dead" || len(crop.Payment) == 0 {
		s.gardenerSays(p, npc, "That crop does not need my protection.")
		return
	}
	if !s.canPay(p, crop.Payment) {
		s.gardenerSays(p, npc, fmt.Sprintf("I want %s for that.", s.paymentText(crop.Payment)))
		return
	}
	farm := s.farmFor(p)
	accept := func() {
		if !nearPatch(p, patch) || !sameMap(s.stateFor(p, patch), state) ||
			stString(state, "status") == "grown" || stString(state, "status") == "dead" ||
			stBool(state, "protected") || !s.canPay(p, crop.Payment) {
			return
		}
		s.pay(p, crop.Payment)
		state["protected"] = true
		if stString(state, "status") == "diseased" {
			state["status"] = "growing"
			state["nextAt"] = nextGrowth(s.now(), int64(stageMinutes(crop, stInt(state, "stage"))), farmOffset(farm))
		}
		s.ask("farming:protected", map[string]any{"player": p, "npc": npc, "patch": patch, "crop": crop.Key})
		spam(p, fmt.Sprintf("You pay the gardener %s to protect the patch.", s.paymentText(crop.Payment)))
		gender := "madam"
		if p.Appearance() != nil && p.Appearance().IsMale() {
			gender = "sir"
		}
		s.gardenerSays(p, npc, fmt.Sprintf("That'll do nicely, %s. Leave it with me - I'll make sure that patch grows for you.", gender))
	}
	if stBool(farm, "gardenerNoAsk") {
		accept()
		return
	}
	s.choose(p, []choiceEntry{
		{"Yes.", accept},
		{"No.", func() {}},
		{"Yes and don't ask again.", func() {
			farm["gardenerNoAsk"] = true
			accept()
		}},
	}, fmt.Sprintf("Pay %s?", s.paymentText(crop.Payment)))
}

// canPay reports whether the player holds a payment
// (unnoted or noted) (Services canPay).
func (s *shared) canPay(p *game.Player, payment [][2]int) bool {
	for _, pair := range payment {
		id, amount := pair[0], pair[1]
		note := -1
		if obj := s.tables.defs.GetItem(id); obj != nil {
			note = obj.Note
		}
		held := p.Inventory().GetAmount(id)
		if note >= 0 {
			held += p.Inventory().GetAmount(note)
		}
		if held < amount {
			return false
		}
	}
	return true
}

// pay takes a gardener payment, unnoted first (Services pay).
func (s *shared) pay(p *game.Player, payment [][2]int) {
	for _, pair := range payment {
		id, amount := pair[0], pair[1]
		unnoted := minInt(amount, p.Inventory().GetAmount(id))
		if unnoted > 0 {
			p.Inventory().DeleteNumber(id, unnoted)
		}
		if amount > unnoted {
			if obj := s.tables.defs.GetItem(id); obj != nil && obj.Note >= 0 {
				p.Inventory().DeleteNumber(obj.Note, amount-unnoted)
			}
		}
	}
}

// gardenerProtection handles the "npc-dialogue:action"
// gardener-protect action (Services gardenerProtection):
// replays the gardener's Pay click for the dialogue's NPC.
func (s *shared) gardenerProtection(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Action != "farming:gardener-protect" || event.NPC == nil {
		return
	}
	var actions []string
	if def := s.tables.defs.GetNpc(event.NPCID); def != nil {
		actions = def.Actions
	}
	pay := -1
	for i, a := range actions {
		if isGardenerPayment(a) {
			pay = i
			break
		}
	}
	if pay < 0 {
		return
	}
	req := &plugins.NpcInteractionEvent{
		Player:         event.Player,
		NPC:            event.NPC,
		NpcID:          event.NPCID,
		ClickType:      pay + 1,
		Actions:        actions,
		DefinitionName: event.DefinitionName,
	}
	s.farmingNpc(req)
	event.Handled = req.Handled
}

// onNpcDialogueAction handles "npc-dialogue:action"
// (Patches attach): Hespori re-entry first, then the
// gardener protection.
func (s *shared) onNpcDialogueAction(payload any) {
	s.hesporiReentryAction(payload)
	s.gardenerProtection(payload)
}

// ---------------------------------------------------------------------------
// Item actions (Services farmingItemAction)
// ---------------------------------------------------------------------------

// onItemAction dispatches item clicks (Patches attach):
// Services farmingItemAction first, then Guild rewardItem
// and Guild storageAction.
func (s *shared) onItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	s.farmingItemAction(event)
	if !event.Handled {
		s.guildRewardItem(event)
	}
	if !event.Handled {
		s.storageAction(event)
	}
}

// farmingItemAction handles item clicks (Services
// farmingItemAction): amulet of bounty check/break, ash
// covered tome read, amulet of nature rub, Gricoller's can
// check, bottomless check/empty, and the produce
// containers' Fill / Remove-one / Empty.
func (s *shared) farmingItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	id := event.ItemID
	inv := p.Inventory()
	eq := p.Equipment()
	var container interface {
		ForSlot(slot int) game.Item
	}
	worn := false
	if eq != nil && eq.ForSlot(event.Slot).ID() == id {
		container = eq
		worn = true
	} else {
		container = inv
	}
	item := container.ForSlot(event.Slot)
	if item.ID() != id {
		return
	}
	name := s.itemName(id)
	action := strings.ToLower(event.Option)
	if action == "" {
		def := s.tables.defs.GetItem(id)
		if def == nil {
			return
		}
		if worn {
			if event.ClickType >= 2 {
				if v, ok := def.Params[451+event.ClickType-2]; ok {
					action = strings.ToLower(fmt.Sprintf("%v", v))
				}
			}
		} else if event.ClickType >= 1 && event.ClickType-1 < len(def.InventoryActions) {
			action = strings.ToLower(def.InventoryActions[event.ClickType-1])
		}
	}
	switch {
	case name == "Amulet of bounty" && (action == "check" || action == "break"):
		event.Handled = true
		if action == "check" {
			charges := 10
			if v, ok := s.farmFor(p)["bountyCharges"]; ok {
				charges = numInt(v)
			}
			p.SendMessage(fmt.Sprintf("Your amulet of bounty has %d charges.", charges))
		} else {
			inv.DeleteAtSlot(event.Slot, 1, true)
			s.farmFor(p)["bountyCharges"] = 10
		}
		return
	case name == "Ash covered tome" && action == "read":
		event.Handled = true
		s.farmFor(p)["ultraFertile"] = true
		sendVarbit(p, 5960, 1)
		inv.DeleteAtSlot(event.Slot, 1, true)
		p.SendMessage("You learn to use two volcanic ash with Fertile Soil to apply ultracompost.")
		return
	case name == "Amulet of Nature" && action == "rub":
		event.Handled = true
		bound := stString(s.farmFor(p), "boundPatch")
		var patch *Patch
		for _, candidate := range s.tables.Patches {
			if candidate.Key() == bound {
				patch = candidate
			}
		}
		if patch == nil {
			p.SendMessage("Use the amulet on a farming patch to bind it.")
		} else {
			s.advanceFarmPlayer(p)
			state := s.stateFor(p, patch)
			if stString(state, "crop") != "" {
				crop := s.tables.Crops[stString(state, "crop")]
				cropName := stString(state, "crop")
				if crop != nil {
					cropName = crop.Name
				}
				p.SendMessage(fmt.Sprintf("Your bound patch: %s, %s.", cropName, stString(state, "status")))
			} else {
				p.SendMessage("Your bound patch: empty.")
			}
		}
		return
	case name == "Gricoller's can" && action == "check":
		event.Handled = true
		charges, _ := metaInt(item, gricollerWaterMeta)
		p.SendMessage(fmt.Sprintf("The can contains %d doses of water.", charges))
		return
	case name == "Bottomless compost bucket" && action == "check":
		event.Handled = true
		charges, _ := metaInt(item, "farming:charges")
		p.SendMessage(fmt.Sprintf("The bucket contains %d compost charges.", charges))
		return
	case name == "Bottomless compost bucket" && action == "empty":
		event.Handled = true
		s.choose(p, []choiceEntry{
			{"Discard all compost", func() {
				current := inv.ForSlot(event.Slot)
				if current.ID() != id {
					return
				}
				setMetaInt(&current, "farming:charges", 0)
				setMetaInt(&current, "farming:tier", 0)
				current.SetID(s.tables.ItemID("Bottomless compost bucket"))
				inv.SetItem(event.Slot, current)
				inv.RefreshItems()
			}},
			{"Keep the compost", func() {}},
		}, "")
		return
	}
	if action == "fill" && s.fillProduceContainer(p, event, item, name) {
		return
	}
	if action == "remove-one" && s.removeOneProduce(p, event, item, name) {
		return
	}
	for _, row := range produceContainers {
		produce, plural, capacity := row[0].(string), row[1].(string), row[2].(int)
		if !strings.HasPrefix(name, plural+"(") || action != "empty" {
			continue
		}
		event.Handled = true
		count := 0
		if m := containerCountRe.FindStringSubmatch(name); m != nil {
			count, _ = strconv.Atoi(m[1])
		}
		if !s.give(p, s.tables.ItemID(produce), count) {
			return
		}
		inv.DeleteNumber(id, 1)
		empty := "Basket"
		if capacity == 10 {
			empty = "Empty sack"
		}
		inv.AddItem(game.NewItem(s.tables.ItemID(empty), 1))
		return
	}
}

// produceContainer describes a sack/basket's fill state, or
// nil when the item is not a produce container (Services
// produceContainer).
type produceContainer struct {
	capacity int
	current  int
	rows     [][3]any
}

// containerFor returns the produce container state for an
// item name.
func (s *shared) containerFor(name string) *produceContainer {
	if name == "Empty sack" {
		var rows [][3]any
		for _, row := range produceContainers {
			if row[2].(int) == 10 {
				rows = append(rows, row)
			}
		}
		return &produceContainer{capacity: 10, current: 0, rows: rows}
	}
	if name == "Basket" {
		var rows [][3]any
		for _, row := range produceContainers {
			if row[2].(int) == 5 {
				rows = append(rows, row)
			}
		}
		return &produceContainer{capacity: 5, current: 0, rows: rows}
	}
	for _, row := range produceContainers {
		plural := row[1].(string)
		if strings.HasPrefix(name, plural+"(") {
			current := 0
			if m := containerCountRe.FindStringSubmatch(name); m != nil {
				current, _ = strconv.Atoi(m[1])
			}
			if current > 0 {
				return &produceContainer{capacity: row[2].(int), current: current, rows: [][3]any{row}}
			}
		}
	}
	return nil
}

// setContainerCount renames a container item to its new fill
// count, or to the empty sack/basket at 0 (Services
// setContainerCount).
func (s *shared) setContainerCount(p *game.Player, item *game.Item, plural string, capacity, count int) {
	empty := "Basket"
	if capacity == 10 {
		empty = "Empty sack"
	}
	name := empty
	if count > 0 {
		name = fmt.Sprintf("%s(%d)", plural, count)
	}
	item.SetID(s.tables.ItemID(name))
	p.Inventory().RefreshItems()
}

// fillProduceContainer fills a sack or basket (Services
// fillProduceContainer): an empty sack takes up to 10 of one
// vegetable, cabbages first, then onions, then potatoes; an
// empty basket takes up to five of one fruit; a filled one
// tops up with its own produce. Noted produce doesn't count.
func (s *shared) fillProduceContainer(p *game.Player, event *plugins.PluginItemActionEvent, item game.Item, name string) bool {
	container := s.containerFor(name)
	if container == nil {
		return false
	}
	event.Handled = true
	if container.current >= container.capacity {
		return true
	}
	inv := p.Inventory()
	rows := container.rows
	if container.capacity == 10 && container.current == 0 {
		reversed := make([][3]any, len(rows))
		for i, row := range rows {
			reversed[len(rows)-1-i] = row
		}
		rows = reversed
	}
	var row [3]any
	found := false
	for _, candidate := range rows {
		if inv.GetAmount(s.tables.ItemID(candidate[0].(string))) > 0 {
			row = candidate
			found = true
			break
		}
	}
	if !found {
		if container.current == 0 {
			if container.capacity == 10 {
				p.SendMessage("You don't have any potatoes, onions or cabbages.")
			} else {
				p.SendMessage("You don't have any apples, bananas, oranges, strawberries or tomatoes.")
			}
		}
		return true
	}
	produce, plural, capacity := row[0].(string), row[1].(string), row[2].(int)
	amount := minInt(capacity-container.current, inv.GetAmount(s.tables.ItemID(produce)))
	inv.DeleteNumber(s.tables.ItemID(produce), amount)
	slotItem := inv.ForSlot(event.Slot)
	s.setContainerCount(p, &slotItem, plural, capacity, container.current+amount)
	inv.SetItem(event.Slot, slotItem)
	return true
}

// removeOneProduce takes one piece of produce out of a
// container (Services removeOneProduce).
func (s *shared) removeOneProduce(p *game.Player, event *plugins.PluginItemActionEvent, item game.Item, name string) bool {
	container := s.containerFor(name)
	if container == nil || container.current == 0 {
		return false
	}
	event.Handled = true
	row := container.rows[0]
	produce, plural, capacity := row[0].(string), row[1].(string), row[2].(int)
	if !s.give(p, s.tables.ItemID(produce), 1) {
		return true
	}
	slotItem := p.Inventory().ForSlot(event.Slot)
	s.setContainerCount(p, &slotItem, plural, capacity, container.current-1)
	p.Inventory().SetItem(event.Slot, slotItem)
	noun := strings.ToLower(produce)
	article := "a"
	if strings.ContainsRune("aeiou", rune(noun[0])) {
		article = "an"
	}
	kind := "basket"
	if capacity == 10 {
		kind = "sack"
	}
	spam(p, fmt.Sprintf("You take %s %s out of the %s %s.", article, noun, noun, kind))
	return true
}

// ---------------------------------------------------------------------------
// Ground-item pickup, health + harvest contract events
// ---------------------------------------------------------------------------

// onGroundItemPickup handles ground-item pickups (Patches
// attach): the seed box pickup first, then the herb sack
// pickup (Guild seedBoxPickup + pickup).
func (s *shared) onGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	s.seedBoxPickup(event)
	if !event.Handled {
		s.herbSackPickup(event)
	}
}

// onCheckHealth answers "farming:check-health" (Guild
// completeContract): a health check completes a guild
// contract.
func (s *shared) onCheckHealth(payload any) {
	s.completeContract(payload)
}

// onHarvestEvent answers "farming:harvest" (Guild
// harvestContract): a harvest completes a guild contract
// (unless the crop needs a health check).
func (s *shared) onHarvestEvent(payload any) {
	s.harvestContract(payload)
}

// onOpenSeedVault answers "farming:open-seed-vault" (Guild
// openSeedVault).
func (s *shared) onOpenSeedVault(payload any) {
	s.openSeedVault(payload)
}

// ---------------------------------------------------------------------------
// Hespori death events (Patches attach)
// ---------------------------------------------------------------------------

// onNpcDropsGenerated handles "npc-drops:generated"
// (Hespori hesporiLoot): the Hespori flower drop.
func (s *shared) onNpcDropsGenerated(payload any) {
	s.hesporiLoot(payload)
}

// onNpcDeath handles NPC deaths (Hespori questHesporiDeath).
func (s *shared) onNpcDeath(event *plugins.NpcDeathEvent) {
	s.questHesporiDeath(event)
}

// onCombatHitRoll handles combat hit rolls (Hespori
// hesporiHitRoll).
func (s *shared) onCombatHitRoll(event *plugins.CombatHitRollEvent) {
	s.hesporiHitRoll(event)
}

// onCombatHitDamage handles combat hit damage (Hespori
// hesporiDamage: the flower takes full damage).
func (s *shared) onCombatHitDamage(event *plugins.CombatHitDamageEvent) {
	s.hesporiDamage(event)
}

// onCombatHitResolved handles resolved combat hits (Hespori
// hesporiHit).
func (s *shared) onCombatHitResolved(event *plugins.CombatHitResolvedEvent) {
	s.hesporiHit(event)
}

// onPlayerDeathItemDrop handles death item drops (Hespori
// hesporiDeathDrop).
func (s *shared) onPlayerDeathItemDrop(event *plugins.PlayerDeathItemDropEvent) {
	s.hesporiDeathDrop(event)
}

// onPlayerDeath handles player deaths (Hespori
// hesporiPlayerDeath).
func (s *shared) onPlayerDeath(event *plugins.PlayerDeathEvent) {
	s.hesporiPlayerDeath(event)
}

// onCanShop answers the can-shop gate for the Tithe shop
// (Rewards canShop).
func (s *shared) onCanShop(event *plugins.CanShopEvent) {
	s.titheCanShop(event)
}

// onHesporiChallenge answers "hespori:quest-challenge".
func (s *shared) onHesporiChallenge(payload any) {
	s.challengeHespori(payload)
}

// onHesporiProcess answers "hespori:quest-process".
func (s *shared) onHesporiProcess(payload any) {
	s.hesporiProcess(payload)
}

// onHesporiCanAttack answers "hespori:quest-can-attack".
func (s *shared) onHesporiCanAttack(payload any) {
	s.hesporiCanAttack(payload)
}

// onHesporiLeave answers "hespori:quest-leave".
func (s *shared) onHesporiLeave(payload any) {
	s.hesporiLogoutPayload(payload)
}

// onDeathContainers answers "storage:death-containers"
// (Guild deathContainers).
func (s *shared) onDeathContainers(payload any) {
	s.guildDeathContainers(payload)
}

// onBankStorageOp answers "bank:inventory-op" (Guild
// bankStorageOp): seed box / herb sack ops in the bank.
func (s *shared) onBankStorageOp(payload any) {
	event, ok := payload.(*game.BankInventoryOpEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.bankStorageOp(event)
}

// onOmnishopCurrency answers "omnishop:currency" (Rewards
// currency).
func (s *shared) onOmnishopCurrency(payload any) {
	s.rewardsCurrency(payload)
}

// onOmnishopDescribe answers "omnishop:describe" (Rewards
// describe).
func (s *shared) onOmnishopDescribe(payload any) {
	s.rewardsDescribe(payload)
}

// onOmnishopCanBuy answers "omnishop:can-buy" (Rewards
// canBuy).
func (s *shared) onOmnishopCanBuy(payload any) {
	s.rewardsCanBuy(payload)
}

// onOmnishopPurchase answers "omnishop:purchase" (Rewards
// purchase).
func (s *shared) onOmnishopPurchase(payload any) {
	s.rewardsPurchase(payload)
}

// onSeedBoxGather answers "seed-box:gather" (Guild
// seedBoxGather).
func (s *shared) onSeedBoxGather(payload any) {
	s.guildSeedBoxGather(payload)
}

// onHerbSackGather answers "herb-sack:gather" (Guild
// herbSackGather).
func (s *shared) onHerbSackGather(payload any) {
	s.guildHerbSackGather(payload)
}

// onDoorToggle answers "door:toggle" (Guild guardGuildDoor).
func (s *shared) onDoorToggle(payload any) {
	s.guardGuildDoor(payload)
}
