package hunter

import (
	"math"
	"strings"

	"osrs-go-server/internal/content/fishing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Aerial.Hunter.js — aerial fishing (cormorant hire, feeding,
// Molch pearls, golden tench, spirit flakes, Rada's blessing,
// fish cutting, clue bottles), plus the cormorant equipment
// gate. Citations are line numbers in Aerial.Hunter.js.

// aerialFishGraphic / aerialCatchGraphic are the sendGraphic
// ids in fish (:65, :67): 1631 on the cast, 1633 at the spot.
const (
	aerialCastGraphic  = 1631
	aerialCatchGraphic = 1633
	aerialProjectile   = 1632
)

// aerialGoldenTenchOdds is the 1-in-20000 golden tench roll
// (fish, :72).
const aerialGoldenTenchOdds = 20000

// aerialTenchPearls is the tench exchange: 100 Molch pearls
// (tench, :118).
const aerialTenchPearls = 100

// aerialFeedPearls is the feed cost: 20 pearls (talk, :11).
const aerialFeedPearls = 20

// aerialPetBase is the heron pet base for aerial fishing
// (fish, :82; rollClues uses it as the clue denominator
// base).
const aerialPetBase = 636833

// aerialClueTiers are the clue-bottle tiers and their
// denominator modifiers (rollClues, :87).
var aerialClueTiers = []struct {
	tier     string
	modifier float64
}{
	{"BEGINNER", 0.2}, {"EASY", 1.7}, {"MEDIUM", 2}, {"HARD", 3.3}, {"ELITE", 10},
}

// aerialFishThresholds are the sample thresholds per fish tier
// (fish, :69): the reversed table is walked with these
// cut-offs.
var aerialFishThresholds = []int{82, 67, 52, 0}

// ensureAerialState allocates the Aerial slice state.
func (s *shared) ensureAerialState() {
	if s.aerialState == nil {
		s.aerialState = &aerialState{}
	}
	if s.aerialState.borrowed == nil {
		s.aerialState.borrowed = map[*game.Player]bool{}
	}
}

// aerialBorrowed reports whether the player holds a cormorant.
func (s *shared) aerialBorrowed(p *game.Player) bool {
	return s.aerialState != nil && s.aerialState.borrowed[p]
}

// aerialGlove sets (or clears, id <= 0) the cormorant glove
// in the weapon slot (glove, :15-19).
func (s *shared) aerialGlove(p *game.Player, id int) {
	if p == nil {
		return
	}
	amount := 0
	if id > 0 {
		amount = 1
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(id, amount))
	p.Equipment().SendWornInventory()
	// Appearance refresh: the farming equipment precedent
	// flags APPEARANCE through the player's update flag; the
	// Go Player exposes no direct flag here, so the worn
	// inventory send is the observable update.
}

// aerialTalk is Aerial.Hunter.js talk (:7-14).
func (s *shared) aerialTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	npc := event.NPC
	if !s.nearbyNPC(p, npc) {
		return true
	}
	s.choose(p, []choiceEntry{
		{"Borrow or return a cormorant", func() {
			if s.nearbyNPC(p, npc) {
				s.aerialBorrow(p)
			}
		}},
		{"Feed whole fish (20 pearls)", func() {
			if !s.nearbyNPC(p, npc) {
				return
			}
			pearlID := s.resolveItemIDD("MOLCH_PEARL")
			if !attrBool(p.GetAttribute(aerialFeedAttribute)) &&
				!s.exchange(p, []itemAmount{{ID: pearlID, Amount: aerialFeedPearls}}, nil, true) {
				return
			}
			p.SetAttribute(aerialFeedAttribute, true)
			p.SendMessage("Your cormorant can now eat whole fish when you run out of bait.")
		}},
	}, func() bool { return s.nearbyNPC(p, npc) })
	return true
}

// aerialBorrow is Aerial.Hunter.js borrow (:21-33).
func (s *shared) aerialBorrow(p *game.Player) bool {
	if p == nil {
		return false
	}
	if s.aerialBorrowed(p) {
		s.cleanupAerial(p)
		p.SendMessage("You return the cormorant to Alry.")
		return true
	}
	if !requireLevel(p, 35, game.SkillHunter) || !requireLevel(p, 43, game.SkillFishing) {
		return true
	}
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot, game.HandsSlot} {
		if p.Equipment().ItemAt(slot).ID() > 0 {
			p.SendMessage("Remove your weapon, shield and gloves before taking a cormorant.")
			return true
		}
	}
	s.ensureAerialState()
	s.aerialState.borrowed[p] = true
	s.players[p] = true
	s.aerialGlove(p, s.resolveItemIDD("CORMORANTS_GLOVE_2"))
	p.SendMessage("Alry lends you a cormorant. Bring king worms to feed it.")
	return true
}

// aerialFish is Aerial.Hunter.js fish (:35-84), the first step
// of the runtime catchNpc dispatch.
func (s *shared) aerialFish(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if event.NpcID != s.tables.AerialFishingSpot {
		return false
	}
	p := event.Player
	npc := event.NPC
	if !s.aerialBorrowed(p) {
		p.SendMessage("Ask Alry for a cormorant first.")
		return true
	}
	// The level gate is borrowing the bird; expired boosts
	// still allow bluegill catches (fish, :40).
	if npc == nil || !s.nearbyNPC(p, npc, 9) {
		return true
	}
	bait := s.aerialBait(p)
	if bait <= 0 {
		p.SendMessage("Your cormorant needs king worms or fish offcuts.")
		return true
	}
	spotLoc := npc.Location()
	duration := int(math.Ceil(distance(p.Location(), spotLoc) / 2))
	if duration < 1 {
		duration = 1
	}
	started := s.begin(p, duration, animFalcon, func() {
		s.aerialCatch(p, npc, spotLoc, bait)
	}, nil)
	if started {
		hunterSendGraphic(p, aerialCastGraphic, p.Location())
		hunterSendProjectile(p, p.Location(), spotLoc, duration*30, aerialProjectile)
	}
	return true
}

// aerialBait finds the bait to feed (fish, :44-46): fish
// offcuts, fine fish offcuts, king worm, then — when the
// whole-fish feed is bought — any aerial fish.
func (s *shared) aerialBait(p *game.Player) int {
	ids := []int{
		s.resolveItemIDD("FISH_OFFCUTS"),
		s.resolveItemIDD("FINE_FISH_OFFCUTS"),
		s.resolveItemIDD("KING_WORM"),
	}
	if attrBool(p.GetAttribute(aerialFeedAttribute)) && s.tablesOK() {
		for _, f := range s.tables.AerialFish {
			ids = append(ids, f.Item)
		}
	}
	for _, id := range ids {
		if id > 0 && p.Inventory().Contains(id) {
			return id
		}
	}
	return -1
}

// aerialCatch is the finish step of fish (:57-83).
func (s *shared) aerialCatch(p *game.Player, npc *game.NPC, spotLoc game.Location, bait int) {
	if !s.aerialBorrowed(p) || !p.Inventory().Contains(bait) || !s.nearbyNPC(p, npc, 9) {
		return
	}
	if len(s.tables.AerialFish) == 0 {
		return
	}
	hunterSendGraphic(p, aerialCatchGraphic, spotLoc)
	combined := (level(p, game.SkillFishing)*2 + level(p, game.SkillHunter)) / 3
	sample := roll(0, maxInt(0, combined-1))
	def := s.tables.AerialFish[0]
	for i := len(s.tables.AerialFish) - 1; i >= 0; i-- {
		f := s.tables.AerialFish[i]
		threshold := 0
		if i < len(aerialFishThresholds) {
			threshold = aerialFishThresholds[i]
		}
		if sample >= threshold && level(p, game.SkillHunter) >= f.Hunter && level(p, game.SkillFishing) >= f.Fishing {
			def = f
			break
		}
	}
	count := attrInt(p.GetAttribute(aerialCatchesAttribute)) + 1
	kingWorm := s.resolveItemIDD("KING_WORM")
	consume := bait == kingWorm || count >= 4 || (count == 3 && roll(0, 1) == 1)
	if consume && !s.exchange(p, []itemAmount{{ID: bait, Amount: 1}}, nil, true) {
		return
	}
	if consume {
		p.SetAttribute(aerialCatchesAttribute, 0)
	} else {
		p.SetAttribute(aerialCatchesAttribute, count)
	}
	fishID := def.Item
	if roll(1, aerialGoldenTenchOdds) == 1 {
		fishID = s.resolveItemIDD("GOLDEN_TENCH")
	}
	blessing := -1
	for i, key := range []string{"RADAS_BLESSING_1", "RADAS_BLESSING_2", "RADAS_BLESSING_3", "RADAS_BLESSING_4"} {
		id := s.resolveItemIDD(key)
		for _, item := range p.Equipment().Items() {
			if id > 0 && item.ID() == id {
				blessing = i
			}
		}
	}
	flakesID := s.resolveItemIDD("SPIRIT_FLAKES")
	flakes := p.Inventory().Contains(flakesID) &&
		s.exchange(p, []itemAmount{{ID: flakesID, Amount: 1}}, []itemAmount{{ID: fishID, Amount: 2}}, false)
	if flakes {
		s.exchange(p, []itemAmount{{ID: flakesID, Amount: 1}}, nil, true)
	}
	flakeBonus := 0.0
	if flakes {
		flakeBonus = 0.5
	}
	doubled := mathRandFloat64() < flakeBonus+float64(blessing+1)*0.02
	amount := 1
	if doubled {
		amount = 2
	}
	tenchID := s.resolveItemIDD("GOLDEN_TENCH")
	if !s.exchange(p, nil, []itemAmount{{ID: fishID, Amount: amount}}, true) && fishID == tenchID {
		s.drop(p, []itemAmount{{ID: fishID, Amount: amount}}, p.Location(), nil)
	}
	denominator := math.Max(1, 100-float64(combined-40)*25/59)
	if mathRandFloat64() < 1.5/denominator {
		pearlID := s.resolveItemIDD("MOLCH_PEARL")
		if !s.exchange(p, nil, []itemAmount{{ID: pearlID, Amount: 1}}, true) {
			s.drop(p, []itemAmount{{ID: pearlID, Amount: 1}}, p.Location(), nil)
		}
	}
	s.aerialRollClues(p)
	s.xp(p, def.HunterXP, "aerial-fishing", s.tables.AerialFishingSpot, nil)
	p.Skills().AddExperience(game.SkillFishing, int(def.FishingXP))
	// fishing:success — the fishing package's payload shape
	// (fishing.FishingSuccessEvent): skill Fishing, the heron
	// pet base, the caught fish.
	s.emitEvent("fishing:success", &fishing.FishingSuccessEvent{
		Player: p, Skill: game.SkillFishing, ItemID: fishID, PetBase: aerialPetBase,
	})
}

// aerialRollClues is Aerial.Hunter.js rollClues (:86-109):
// each tier rolls its clue bottle on a catch.
func (s *shared) aerialRollClues(p *game.Player) {
	for _, ct := range aerialClueTiers {
		boost := map[string]any{"player": p, "vessel": "bottle", "tier": strings.ToLower(ct.tier), "multiplier": 1}
		s.emitEvent("treasure-trails:vessel-chance", boost)
		if allowed, ok := boost["allowed"].(bool); ok && !allowed {
			continue
		}
		achievement := map[string]any{"player": p, "tier": strings.ToLower(ct.tier), "currentThresholdMet": false}
		if ct.tier != "BEGINNER" {
			s.emitEvent("combat-achievements:tier", achievement)
		}
		base := aerialPetBase
		if met, ok := achievement["currentThresholdMet"].(bool); ok && met {
			base = aerialPetBase * 95 / 100
		}
		mult := 1.0
		if m, ok := boost["multiplier"].(float64); ok && m > 1 {
			mult = m
		} else if m, ok := boost["multiplier"].(int); ok && m > 1 {
			mult = float64(m)
		}
		denominator := maxInt(1, int(float64(base)/float64(100+level(p, game.SkillFishing))*ct.modifier/mult))
		if roll(1, denominator) != 1 {
			continue
		}
		if s.ownsClue(p, ct.tier) {
			s.emitEvent("treasure-trails:missed-clue", map[string]any{"player": p, "tier": strings.ToLower(ct.tier)})
			continue
		}
		key := "CLUE_BOTTLE_" + ct.tier + "_"
		if s.questComplete(p, "x_marks_the_spot") {
			key = "SCROLL_BOX_" + ct.tier + "_"
		}
		if id := s.resolveItemIDD(key); id > 0 {
			if !s.exchange(p, nil, []itemAmount{{ID: id, Amount: 1}}, true) {
				s.drop(p, []itemAmount{{ID: id, Amount: 1}}, p.Location(), nil)
			}
		}
	}
}

// aerialCut is Aerial.Hunter.js cut (:111-118), the item-on-
// item step of the runtime itemUse dispatch: a knife cuts an
// aerial fish into fish offcuts.
func (s *shared) aerialCut(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	knifeID := 0
	if len(s.tables.KnifeIDs) > 0 {
		knifeID = s.tables.KnifeIDs[0]
	}
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	var fish *AerialFishRow
	for _, f := range s.tables.AerialFish {
		if pair[0] == f.Item || pair[1] == f.Item {
			fish = f
			break
		}
	}
	if fish == nil || (pair[0] != knifeID && pair[1] != knifeID) {
		return false
	}
	if s.exchange(event.Player, []itemAmount{{ID: fish.Item, Amount: 1}}, []itemAmount{{ID: s.resolveItemIDD("FISH_OFFCUTS"), Amount: 1}}, true) {
		event.Player.Skills().AddExperience(game.SkillCooking, int(fish.CookingXP))
	}
	return true
}

// aerialTench is Aerial.Hunter.js tench (:120-125), the
// item-on-NPC step of the runtime npcUse dispatch.
func (s *shared) aerialTench(event *plugins.PluginItemOnNpcEvent) bool {
	if event == nil || event.Player == nil || event.Target == nil {
		return false
	}
	if event.ItemID != s.resolveItemIDD("GOLDEN_TENCH") ||
		event.Target.ID != s.resolveNPCIDD("ALRY_THE_ANGLER") {
		return false
	}
	p := event.Player
	if s.nearbyNPC(p, event.Target) &&
		s.exchange(p, []itemAmount{{ID: event.ItemID, Amount: 1}}, []itemAmount{{ID: s.resolveItemIDD("MOLCH_PEARL"), Amount: aerialTenchPearls}}, true) {
		p.SendMessage("Alry exchanges your golden tench for 100 Molch pearls.")
	}
	return true
}

// aerialEquipment is Aerial.Hunter.js equipment (:127-131):
// the onCanEquip gate — block weapon/shield/hands equip while
// holding a cormorant. Registered by registerAerial via
// api.OnCanEquip.
func (s *shared) aerialEquipment(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil || event.Allow != nil {
		return
	}
	if s.aerialBorrowed(event.Player) {
		switch event.Slot {
		case game.WeaponSlot, game.ShieldSlot, game.HandsSlot:
			deny := false
			event.Allow = &deny
			event.Player.SendMessage("Return your cormorant to Alry first.")
		}
	}
}

// aerialUnequip is the same gate for onCanUnequip
// (Aerial.Hunter.js equipment; Hunter.plugin.js wires
// Runtime.equipment to both gates).
func (s *shared) aerialUnequip(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil || event.Allow != nil {
		return
	}
	if s.aerialBorrowed(event.Player) {
		switch event.Slot {
		case game.WeaponSlot, game.ShieldSlot, game.HandsSlot:
			deny := false
			event.Allow = &deny
			event.Player.SendMessage("Return your cormorant to Alry first.")
		}
	}
}

// processAerial is Aerial.Hunter.js process (:133-138): a
// borrowed cormorant is returned when its player leaves the
// Molch island area.
func (s *shared) processAerial() {
	if s.aerialState == nil {
		return
	}
	for p := range s.aerialState.borrowed {
		loc := p.Location()
		if loc.Z != 0 || loc.X < 1350 || loc.X > 1400 || loc.Y < 3600 || loc.Y > 3650 {
			s.cleanupAerial(p)
		}
	}
}

// cleanupAerial is Aerial.Hunter.js cleanup (:140-144): drop
// the borrow and take the glove back.
func (s *shared) cleanupAerial(p *game.Player) {
	if p == nil || s.aerialState == nil {
		return
	}
	if !s.aerialState.borrowed[p] {
		return
	}
	delete(s.aerialState.borrowed, p)
	slot := p.Equipment().ItemAt(game.WeaponSlot).ID()
	if slot == s.resolveItemIDD("CORMORANTS_GLOVE") || slot == s.resolveItemIDD("CORMORANTS_GLOVE_2") {
		s.aerialGlove(p, 0)
	}
}

// registerAerial wires the Aerial hooks
// (Hunter.plugin.js:57-58, 49-50): Alry's Borrow/Talk-to and
// both cormorant equipment gates. fish/cut/tench ride the
// runtime dispatch (catchNpc / itemUse / npcUse).
func (s *shared) registerAerial(api *plugins.Api) {
	s.ensureAerialState()
	api.OnNpcInteraction("Alry the Angler", map[string]plugins.NpcInteractionHandler{
		"Get bird": s.aerialBorrowHandler,
		"Talk-to":  s.aerialTalk,
	})
	api.OnCanEquip(s.aerialEquipment)
	api.OnCanUnequip(s.aerialUnequip)
}

// aerialBorrowHandler adapts borrow to the NpcInteraction
// handler shape.
func (s *shared) aerialBorrowHandler(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.aerialBorrow(event.Player)
}
