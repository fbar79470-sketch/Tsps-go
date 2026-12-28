package playerbots

// Slice 4 (Phase 128): combat training. Reduced Go form of
// brain/actions/TrainCombat.PlayerBots.js (547) +
// bot-combat-gear.json tiers + bot-activities.json
// combat_training (food TROUT x16, styles melee/ranged/
// magic, duration 300-720s, maxFailedTargets 6, exclude
// Duck/Duckling, stages beginner..expert). Gear/item enum
// keys resolve through the item-resolver seam (cache
// gamevals, hunter precedent), fail-closed: unresolved keys
// are skipped, never guessed ids. Named gaps in
// PHASE128_PLAN.md.

import (
	"reflect"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// SetItemResolver installs enum-key -> item id resolution
// (cmd/server wiring over cache gamevals).
func SetItemResolver(fn func(key string) int) { shared.itemID = fn }

// resolveKey maps an upstream enum key to an item id, 0 when
// unresolved (fail-closed).
func (s *state) resolveKey(key string) int {
	if key == "" || s.itemID == nil {
		return 0
	}
	if strings.HasPrefix(key, "@") {
		pool := pvpPools[key[1:]]
		if len(pool) == 0 {
			return 0
		}
		key = pool[int(s.rand()*float64(len(pool)))%len(pool)]
	}
	if id := s.itemID(strings.ToLower(key)); id > 0 {
		return id
	}
	return 0
}

// pickChoice rolls one non-empty choice ("" = wear nothing).
func (s *state) pickChoice(choices []string) string {
	if len(choices) == 0 {
		return ""
	}
	return choices[int(s.rand()*float64(len(choices)))%len(choices)]
}

var slotByName = map[string]int{
	"HEAD_SLOT": game.HeadSlot, "head": game.HeadSlot,
	"CAPE_SLOT": game.CapeSlot, "cape": game.CapeSlot,
	"AMULET_SLOT": game.AmuletSlot, "amulet": game.AmuletSlot,
	"WEAPON_SLOT": game.WeaponSlot, "weapon": game.WeaponSlot,
	"BODY_SLOT": game.BodySlot, "body": game.BodySlot,
	"SHIELD_SLOT": game.ShieldSlot, "shield": game.ShieldSlot,
	"LEG_SLOT": game.LegSlot, "legs": game.LegSlot,
	"HANDS_SLOT": game.HandsSlot, "hands": game.HandsSlot,
	"FEET_SLOT": game.FeetSlot, "feet": game.FeetSlot,
	"RING_SLOT": game.RingSlot, "ring": game.RingSlot,
	"AMMO_SLOT": game.AmmunitionSlot, "ammo": game.AmmunitionSlot,
}

// equipChoice wears a rolled choice in slot; amount>1 for ammo.
func (s *state) equipChoice(b *bot, slotName string, choices []string, amount int) {
	slot, ok := slotByName[slotName]
	if !ok {
		return
	}
	// Try the roll first, then the rest: an unresolved key
	// must not leave the slot empty when a sibling resolves.
	rolled := s.pickChoice(choices)
	for _, key := range append([]string{rolled}, choices...) {
		if key == "" {
			if key == rolled {
				return // rolled "wear nothing"
			}
			continue
		}
		if id := s.resolveKey(key); id > 0 {
			if amount < 1 {
				amount = 1
			}
			b.player.Equipment().Set(slot, game.NewItem(id, amount))
			return
		}
	}
}

// giveKey adds an item by enum key; false when unresolved.
func (s *state) giveKey(b *bot, key string, amount int) bool {
	id := s.resolveKey(key)
	if id == 0 {
		return false
	}
	if amount < 1 {
		amount = 1
	}
	b.player.Inventory().Adds(id, amount)
	return true
}

// hpRatio is current/max hitpoints.
func hpRatio(p *game.Player) float64 {
	max := p.Skills().MaxLevel(game.SkillHitpoints)
	if max <= 0 {
		return 1
	}
	return float64(p.Skills().CurrentLevel(game.SkillHitpoints)) / float64(max)
}

// foodKeys are the eat candidates bots carry (archetype
// fill/inventory + training trout), best first.
var foodKeys = []string{"COOKED_KARAMBWAN", "SHARK", "SWORDFISH", "TROUT", "SALMON", "LOBSTER"}

// eatOnce eats one carried food item through the item-action
// emit (consumables plugin owns heal amounts); false when
// none carried or the emit went unhandled.
func (s *state) eatOnce(b *bot) bool {
	if s.api == nil {
		return false
	}
	inv := b.player.Inventory()
	for _, key := range foodKeys {
		id := s.resolveKey(key)
		if id == 0 || !inv.Contains(id) {
			continue
		}
		slot := inv.GetSlotForItemID(id)
		return s.api.EmitItemAction(&plugins.PluginItemActionEvent{
			Player: b.player, InterfaceID: 3214, ItemID: id,
			Slot: slot, ClickType: 1, Option: "Eat",
		})
	}
	return false
}

func (s *state) hasFood(b *bot) bool {
	for _, key := range foodKeys {
		if id := s.resolveKey(key); id > 0 && b.player.Inventory().Contains(id) {
			return true
		}
	}
	return false
}

// trainStage is one combat_training stage.
type trainStage struct {
	ID       string
	MinLevel int
	NpcMin   int
	NpcMax   int
}

var trainStages = []trainStage{
	{"beginner", 1, 1, 5},
	{"novice", 10, 2, 13},
	{"intermediate", 20, 9, 27},
	{"advanced", 40, 20, 45},
	{"expert", 60, 45, 100},
}

// stageFor is the highest stage the level qualifies for.
func stageFor(level int) trainStage {
	stage := trainStages[0]
	for _, st := range trainStages {
		if level >= st.MinLevel {
			stage = st
		}
	}
	return stage
}

// gearTierFor is the highest tier at or below level.
func gearTierFor(tiers []gearTier, level int) *gearTier {
	var best *gearTier
	for i := range tiers {
		if level >= tiers[i].MinLevel {
			best = &tiers[i]
		}
	}
	return best
}

type trainState struct {
	site     *Site
	style    string // melee | ranged | magic
	level    int
	target   *game.NPC
	claimKey string
	until    int64 // activity duration expiry tick
	eatAt    int64
	failed   int
	skips    map[string]int64
	targetAt int64
	targetHP int
	restock  bool
	real     bool // Phase 178 goal bot: real levels, no rolls
}

// assignTrain sets up a combat_training bot: style, levels,
// gear tier, trout x16 (TrainCombat + bot-combat-gear).
func (s *state) assignTrain(b *bot, site *Site) {
	styles := []string{"melee", "ranged", "magic"}
	style := styles[int(s.rand()*3)%3]
	// Novice/intermediate bands (site counts summed, slice 2).
	level := 5 + int(s.rand()*15)
	if s.rand() < 0.5 {
		level = 20 + int(s.rand()*20)
	}
	b.train = &trainState{site: site, style: style, level: level,
		skips: map[string]int64{},
		until: s.tick + int64((300+int(s.rand()*420))*2)} // 300-720s, 2 ticks/s
	b.work = nil
	s.gearTrainBot(b)
}

// assignTrainReal is assignTrain for goal bots (Phase 178):
// style follows the bot's strongest combat skill, gear tier
// follows its real level, no fake level rolls.
func (s *state) assignTrainReal(b *bot, site *Site) {
	sm := b.player.Skills()
	style, level := "melee", sm.MaxLevel(game.SkillAttack)
	if sm.MaxLevel(game.SkillStrength) > level {
		level = sm.MaxLevel(game.SkillStrength)
	}
	if v := sm.MaxLevel(game.SkillRanged); v > level {
		style, level = "ranged", v
	}
	if v := sm.MaxLevel(game.SkillMagic); v > level {
		style, level = "magic", v
	}
	b.train = &trainState{site: site, style: style, level: level, real: true,
		skips: map[string]int64{},
		until: s.tick + int64((300+int(s.rand()*420))*2)}
	b.work = nil
	s.gearTrainBot(b)
}

// gearTrainBot (re)applies levels, gear, food, ammo/spell.
func (s *state) gearTrainBot(b *bot) {
	t := b.train
	sm := b.player.Skills()
	if t.real {
		sm.SetCurrentLevel(game.SkillHitpoints, sm.MaxLevel(game.SkillHitpoints), true)
	} else {
		hp := t.level + 10
		if hp > 99 {
			hp = 99
		}
		sm.SetLevel(game.SkillHitpoints, hp)
		sm.SetCurrentLevel(game.SkillHitpoints, hp, true)
		sm.SetLevel(game.SkillAgility, 99)
	}
	var tiers []gearTier
	switch t.style {
	case "ranged":
		tiers = rangedGearTiers
		if !t.real {
			sm.SetLevel(game.SkillRanged, t.level)
			sm.SetLevel(game.SkillDefence, t.level/2+1)
		}
	case "magic":
		tiers = magicGearTiers
		if !t.real {
			sm.SetLevel(game.SkillMagic, t.level)
			sm.SetLevel(game.SkillDefence, t.level/2+1)
		}
	default:
		tiers = meleeGearTiers
		if !t.real {
			sm.SetLevel(game.SkillAttack, t.level)
			sm.SetLevel(game.SkillStrength, t.level)
			sm.SetLevel(game.SkillDefence, t.level)
		}
	}
	tier := gearTierFor(tiers, t.level)
	if tier != nil {
		s.equipChoice(b, "weapon", tier.Weapons, 1)
		for slot, choices := range tier.Armour {
			s.equipChoice(b, slot, choices, 1)
		}
		if len(tier.Ammo) > 0 {
			s.equipChoice(b, "ammo", tier.Ammo, 1000) // RANGED_AMMO_AMOUNT
		}
		if len(tier.Spells) > 0 {
			// Spell-rune bypass hook covers runes (plugin.js);
			// autocast the tier spell when the registry has it.
			if spell := game.GetCombatSpellByName(s.pickChoice(tier.Spells)); spell != nil {
				game.SetAutocast(b.player, spell)
			}
		}
	}
	// Food: TROUT x16, topped up on restock.
	if id := s.resolveKey("TROUT"); id > 0 {
		if have := b.player.Inventory().GetAmount(id); have < 16 {
			b.player.Inventory().Adds(id, 16-have)
		}
	}
	t.restock = false
}

// stepTrain runs the training loop; true when handled.
func (s *state) stepTrain(b *bot) bool {
	t := b.train
	if t == nil {
		return false
	}
	if s.tick >= t.until {
		if b.goal {
			s.releaseTrainClaim(b)
			b.train = nil
			b.nextPlan = s.tick
			return true
		}
		// Duration over: rotate into a skilling mode when the
		// site has one, else re-roll training (activity switch).
		s.releaseTrainClaim(b)
		modes := []string{}
		for m := range t.site.Bots {
			if m != "combat_training" {
				modes = append(modes, m)
			}
		}
		if len(modes) > 0 && s.rand() < 0.5 {
			b.train = nil
			s.assignWork(b, t.site, modes[int(s.rand()*float64(len(modes)))%len(modes)])
		} else {
			s.assignTrain(b, t.site)
		}
		return true
	}
	ratio := hpRatio(b.player)
	// Eat at 45% (BOT_EAT_OPTIONS.botEatLowHpRatio).
	if ratio < 0.45 && s.tick >= t.eatAt {
		if s.eatOnce(b) {
			t.eatAt = s.tick + 3
			ratio = hpRatio(b.player)
		} else {
			t.eatAt = s.tick + 20
		}
	}
	// Retreat/restock: very low, or hurt with no food.
	if ratio < 0.25 || (ratio < 0.45 && !s.hasFood(b)) {
		t.restock = true
	}
	if t.restock {
		s.releaseTrainClaim(b)
		t.target = nil
		b.player.GetCombat().Reset()
		home := game.Location{X: t.site.X, Y: t.site.Y, Z: 0}
		if chebyshev(b.player.Location(), home) > 3 {
			if !b.player.MovementQueue().IsMoving() {
				s.walkLeg(b, home)
			}
			return true
		}
		s.gearTrainBot(b) // heal + food + fresh gear at site
		return true
	}
	// Current target still good?
	if t.target != nil {
		if t.target.CurrentHitpoints() <= 0 || chebyshev(b.player.Location(), t.target.Location()) > 32 {
			s.releaseTrainClaim(b)
			t.target = nil
		} else if s.tick-t.targetAt > 180 && t.target.CurrentHitpoints() >= t.targetHP &&
			chebyshev(b.player.Location(), t.target.Location()) > 2 {
			// TARGET_STALL_MS-ish: unreachable, count a failure.
			t.failed++
			t.skips[t.claimKey] = s.tick + 240
			s.releaseTrainClaim(b)
			t.target = nil
			if t.failed >= 6 { // maxFailedTargets: restock/reset
				t.failed = 0
				t.restock = true
				return true
			}
		}
	}
	if t.target == nil {
		if !s.seekTrainTarget(b) {
			// Nothing in band nearby: search leg around site.
			dest := game.Location{X: t.site.X + int(s.rand()*33) - 16,
				Y: t.site.Y + int(s.rand()*33) - 16, Z: 0}
			s.walkLeg(b, dest)
			b.idleTill = s.tick + 16
			return true
		}
	}
	if b.player.GetCombat().Target() != &t.target.Mobile {
		b.player.GetCombat().Attack(&t.target.Mobile)
	}
	return true
}

// seekTrainTarget claims an attackable NPC in the stage band
// (excludeNames Duck/Duckling, one claim per NPC).
func (s *state) seekTrainTarget(b *bot) bool {
	t := b.train
	if s.npcsNear == nil {
		return false
	}
	stage := stageFor(t.level)
	loc := b.player.Location()
	type cand struct {
		npc  *game.NPC
		dist int
	}
	var cands []cand
	for _, spot := range s.npcsNear(loc, 32) {
		if spot.NPC == nil || spot.CombatLevel < stage.NpcMin || spot.CombatLevel > stage.NpcMax {
			continue
		}
		if strings.EqualFold(spot.Name, "Duck") || strings.EqualFold(spot.Name, "Duckling") {
			continue
		}
		attackable := false
		for _, a := range spot.Actions {
			if strings.EqualFold(a, "Attack") {
				attackable = true
			}
		}
		if !attackable || spot.NPC.CurrentHitpoints() <= 0 {
			continue
		}
		key := claimKeyOf(spot.NPC.ContentID(), spot.NPC.Location())
		if t.skips[key] > s.tick || s.claimedByOther(key, b) {
			continue
		}
		cands = append(cands, cand{spot.NPC, chebyshev(loc, spot.NPC.Location())})
	}
	if len(cands) == 0 {
		return false
	}
	// Spread over the nearest few (TARGET_SPREAD).
	best := cands[0]
	for _, c := range cands {
		if c.dist < best.dist {
			best = c
		}
	}
	var pool []cand
	for _, c := range cands {
		if c.dist <= best.dist+4 {
			pool = append(pool, c)
		}
	}
	pick := pool[int(s.rand()*float64(len(pool)))%len(pool)]
	t.target = pick.npc
	t.targetAt = s.tick
	t.targetHP = pick.npc.CurrentHitpoints()
	t.claimKey = claimKeyOf(pick.npc.ContentID(), pick.npc.Location())
	if s.claims == nil {
		s.claims = map[string]*bot{}
	}
	s.claims[t.claimKey] = b
	return true
}

func (s *state) releaseTrainClaim(b *bot) {
	if b.train != nil && b.train.claimKey != "" && s.claims[b.train.claimKey] == b {
		delete(s.claims, b.train.claimKey)
	}
	if b.train != nil {
		b.train.claimKey = ""
	}
}

// registerCombatHooks: scripted-bot duel auto-accept and
// spell-rune bypass (PlayerBots.plugin.js register).
func (s *state) registerCombatHooks(api *plugins.Api) {
	accept := func(payload any) {
		// DuelRequestEvent{Player, Challenger, Accept} from
		// duelarena; reflect to avoid an import cycle risk.
		v := reflect.ValueOf(payload)
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return
		}
		elem := v.Elem()
		playerField := elem.FieldByName("Player")
		acceptField := elem.FieldByName("Accept")
		if !playerField.IsValid() || !acceptField.IsValid() || !acceptField.CanSet() {
			return
		}
		player, _ := playerField.Interface().(*game.Player)
		if player != nil && player.IsBot && player.GetAttribute(AIBotAttribute) != true {
			acceptField.SetBool(true)
		}
	}
	for _, name := range []string{"duelarena:request", "duelarena:rules-changed",
		"duelarena:accept", "duelarena:accept-clicked"} {
		api.OnCustomEvent(name, accept)
	}
	api.OnSpellRuneBypass(func(event *plugins.SpellRuneBypassEvent) {
		if event != nil && event.Player != nil && event.Player.IsBot {
			bypass := true
			event.Bypass = &bypass
		}
	})
}
