package barrows

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	metaKey          = "barrows"
	maxDurability    = 1000
	ticksPerDegrade  = 90
	amuletDamnedFull = 12851
	amuletDamned     = 12853
	coinsID          = 995
)

// baseItems is Barrows.BASE_ITEMS; stage ids are
// 4856+index*6+stage (100/75/50/25/broken, +5 noted broken).
var baseItems = []int{
	4708, 4710, 4712, 4714, 4716, 4718, 4720, 4722,
	4724, 4726, 4728, 4730, 4732, 4734, 4736, 4738,
	4745, 4747, 4749, 4751, 4753, 4755, 4757, 4759,
}

var repairCosts = [4]int{60, 100, 90, 80} // helm, weapon, body, legs

var barrowsWeapons = map[int]bool{
	4710: true, 4718: true, 4726: true, 4734: true, 4747: true, 4755: true,
}

// sets: full-set base ids (Barrows.SETS) and brother NPC id.
var sets = map[string]struct {
	items [4]int
	npcID int
	text  int
}{
	"ahrims":  {[4]int{4708, 4712, 4714, 4710}, 1672, 1},
	"dharoks": {[4]int{4716, 4720, 4722, 4718}, 1673, 2},
	"guthans": {[4]int{4724, 4728, 4730, 4726}, 1674, 3},
	"karils":  {[4]int{4732, 4736, 4738, 4734}, 1675, 4},
	"torags":  {[4]int{4745, 4749, 4751, 4747}, 1676, 5},
	"veracs":  {[4]int{4753, 4757, 4759, 4755}, 1677, 6},
}

func baseItemID(id int) (int, bool) {
	for _, base := range baseItems {
		if base == id {
			return id, true
		}
	}
	if id < 4856 || id >= 5000 {
		return 0, false
	}
	if (id-4856)%6 == 5 {
		return 0, false // noted broken
	}
	index := (id - 4856) / 6
	if index >= len(baseItems) {
		return 0, false
	}
	return baseItems[index], true
}

func stageOf(id int) (int, bool) {
	if _, ok := baseItemID(id); !ok {
		return 0, false
	}
	if id >= 4856 && id < 5000 {
		return (id - 4856) % 6, true
	}
	return 0, true
}

func stageItemID(id, stage int) (int, bool) {
	base, ok := baseItemID(id)
	if !ok {
		return 0, false
	}
	for index, candidate := range baseItems {
		if candidate == base {
			return 4856 + index*6 + stage, true
		}
	}
	return 0, false
}

func isBarrowsItem(id int) bool { _, ok := baseItemID(id); return ok }
func isBroken(id int) bool      { stage, ok := stageOf(id); return ok && stage == 4 }
func isPristine(id int) bool {
	for _, base := range baseItems {
		if base == id {
			return true
		}
	}
	return false
}

func stageFor(remaining int) int {
	switch {
	case remaining > 750:
		return 0
	case remaining > 500:
		return 1
	case remaining > 250:
		return 2
	case remaining > 0:
		return 3
	default:
		return 4
	}
}

func durability(item game.Item) (int, bool) {
	if _, ok := baseItemID(item.ID()); !ok {
		return 0, false
	}
	if raw, ok := item.GetMetaValue(metaKey); ok {
		var meta struct {
			Remaining *int `json:"remaining"`
		}
		if json.Unmarshal(raw, &meta) == nil && meta.Remaining != nil {
			return min(maxDurability, max(0, *meta.Remaining)), true
		}
	}
	stage, ok := stageOf(item.ID())
	if !ok {
		return 0, false
	}
	return [5]int{maxDurability, 750, 500, 250, 0}[stage], true
}

func setDurability(item *game.Item, remaining int) bool {
	if _, ok := baseItemID(item.ID()); !ok {
		return false
	}
	value := min(maxDurability, max(0, remaining))
	stageID, ok := stageItemID(item.ID(), stageFor(value))
	if !ok {
		return false
	}
	item.SetID(stageID)
	item.SetMetaValue(metaKey, []byte(fmt.Sprintf(`{"remaining":%d}`, value)))
	return true
}

var stageSuffix = regexp.MustCompile(` \d+$`)

func baseName(p *game.Player, item game.Item) string {
	name := ""
	if p != nil {
		name = p.ItemName(item.ID())
	}
	if name == "" {
		if base, ok := baseItemID(item.ID()); ok && p != nil {
			name = p.ItemName(base)
		}
	}
	if name == "" {
		return "Barrows equipment"
	}
	return stageSuffix.ReplaceAllString(name, "")
}

// partIndex: 0 helm, 1 weapon, 2 body, 3 legs (base order).
func partIndex(id int) int {
	base, ok := baseItemID(id)
	if !ok {
		return 1
	}
	for index, candidate := range baseItems {
		if candidate == base {
			return index % 4
		}
	}
	return 1
}

func (s *state) checkDurability(e *plugins.PluginItemActionEvent) {
	if e.Option != "Check" || !isBarrowsItem(e.ItemID) || isBroken(e.ItemID) {
		return
	}
	p := e.Player
	var item game.Item
	if e.InterfaceID == game.EquipmentInventoryInterfaceID {
		if p.Equipment() == nil {
			return
		}
		item = p.Equipment().ItemAt(e.Slot)
	} else {
		if p.Inventory() == nil {
			return
		}
		item = p.Inventory().ItemAt(e.Slot)
	}
	if item.ID() != e.ItemID {
		item = game.NewItem(e.ItemID, 1)
	}
	part := [4]string{"helm", "weapon", "body", "legs"}[partIndex(e.ItemID)]
	name := strings.Split(baseName(p, item), "'s")[0] + "'s " + part
	if isPristine(e.ItemID) {
		p.SendMessage(name + ": This item is pristine.")
	} else {
		remaining, _ := durability(item)
		percent := ((remaining-1)%250 + 1) * 100
		percent = (percent + 249) / 250 // ceil
		p.SendMessage(fmt.Sprintf("%s: %d%% remaining until the next degradation.", name, percent))
	}
	e.Handled = true
}

func degradedLine(p *game.Player, item game.Item) string {
	name := baseName(p, item)
	brother := strings.Split(name, "'s")[0]
	part := "weapon"
	switch partIndex(item.ID()) {
	case 0:
		lower := strings.ToLower(name)
		switch {
		case strings.Contains(lower, "hood"):
			part = "hood"
		case strings.Contains(lower, "coif"):
			part = "coif"
		default:
			part = "helmet"
		}
	case 2:
		part = "body"
	case 3:
		if strings.Contains(strings.ToLower(name), "skirt") {
			part = "skirt"
		} else {
			part = "legs"
		}
	}
	verb := "has"
	if part == "legs" {
		verb = "have"
	}
	return fmt.Sprintf("<col=ef1020>%s's %s %s degraded slightly.</col>", brother, part, verb)
}

type itemRef struct {
	equipment bool
	slot      int
	item      game.Item
}

func (r itemRef) write(p *game.Player) {
	if r.equipment {
		p.Equipment().SetItem(r.slot, r.item)
	} else {
		p.Inventory().SetItem(r.slot, r.item)
	}
}

func barrowsItemRefs(p *game.Player) []itemRef {
	var out []itemRef
	if eq := p.Equipment(); eq != nil {
		for slot, item := range eq.Items() {
			if isBarrowsItem(item.ID()) {
				out = append(out, itemRef{true, slot, item})
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		for slot, item := range inv.Items() {
			if isBarrowsItem(item.ID()) {
				out = append(out, itemRef{false, slot, item})
			}
		}
	}
	return out
}

func repairCost(item game.Item) int {
	base, ok := baseItemID(item.ID())
	if !ok {
		return 0
	}
	remaining, _ := durability(item)
	for index, candidate := range baseItems {
		if candidate == base {
			return (maxDurability - remaining) * repairCosts[index%4]
		}
	}
	return 0
}

func refresh(p *game.Player, weaponChanged bool) {
	if inv := p.Inventory(); inv != nil {
		inv.RefreshItems()
	}
	if eq := p.Equipment(); eq != nil {
		eq.RefreshItems()
	}
	p.Flags = p.Flags.Set(game.FlagAppearance)
	if weaponChanged {
		game.AssignWeaponInterface(p)
	}
}

func (s *state) degradeEquipment(p *game.Player) bool {
	changed, weaponChanged := false, false
	eq := p.Equipment()
	if eq == nil {
		return false
	}
	for slot, item := range eq.Items() {
		if !isBarrowsItem(item.ID()) {
			continue
		}
		if base, ok := baseItemID(item.ID()); ok && barrowsWeapons[base] {
			weaponChanged = true
		}
		remaining, _ := durability(item)
		before := item.ID()
		next := max(0, remaining-1)
		if setDurability(&item, next) {
			eq.SetItem(slot, item)
			changed = true
		}
		if item.ID() != before {
			if stageFor(next) == 4 {
				p.SendMessage(fmt.Sprintf("Your %s has fully degraded and can no longer be used.", baseName(p, item)))
			} else {
				p.SendMessage(degradedLine(p, item))
			}
		}
	}
	amulet := eq.ItemAt(game.AmuletSlot)
	if amulet.ID() == amuletDamnedFull || amulet.ID() == amuletDamned {
		remaining := maxDurability
		if raw, ok := amulet.GetMetaValue(metaKey); ok {
			var meta struct {
				Remaining *int `json:"remaining"`
			}
			if json.Unmarshal(raw, &meta) == nil && meta.Remaining != nil {
				remaining = min(maxDurability, max(0, *meta.Remaining))
			}
		}
		remaining--
		if remaining <= 0 {
			eq.SetItem(game.AmuletSlot, game.NewItem(-1, 0))
			p.SendMessage("Your amulet of the damned crumbles to dust.")
		} else {
			amulet.SetID(amuletDamned)
			amulet.SetMetaValue(metaKey, []byte(fmt.Sprintf(`{"remaining":%d}`, remaining)))
			eq.SetItem(game.AmuletSlot, amulet)
		}
		changed = true
	}
	if changed {
		refresh(p, weaponChanged)
	}
	return changed
}

// processDegradation is the upstream per-login task, on the
// player-process hook: degrade immediately on combat start,
// then every 90 combat ticks.
func (s *state) processDegradation(p *game.Player) {
	st := s.session(p)
	if !game.InCombat(&p.Mobile) {
		st.inCombat, st.degTicks = false, 0
		return
	}
	if !st.inCombat {
		st.inCombat, st.degTicks = true, ticksPerDegrade
		s.degradeEquipment(p)
		return
	}
	st.degTicks--
	if st.degTicks <= 0 {
		st.degTicks = ticksPerDegrade
		s.degradeEquipment(p)
	}
}

func formatCoins(n int) string {
	text := strconv.Itoa(n)
	var out []byte
	for i, c := range []byte(text) {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}

func (s *state) repairAll(p *game.Player, multiplier float64) {
	refs := barrowsItemRefs(p)
	total := 0
	for _, ref := range refs {
		total += repairCost(ref.item)
	}
	cost := int(float64(total) * multiplier)
	if cost <= 0 {
		p.SendMessage("You have no damaged Barrows equipment to repair.")
		return
	}
	if p.Inventory() == nil || p.Inventory().GetAmount(coinsID) < cost {
		p.SendMessage(fmt.Sprintf("You need %s coins to repair your Barrows equipment.", formatCoins(cost)))
		return
	}
	p.Inventory().DeleteNumber(coinsID, cost)
	weaponChanged := false
	for _, ref := range refs {
		base, _ := baseItemID(ref.item.ID())
		if barrowsWeapons[base] {
			weaponChanged = true
		}
		ref.item.SetID(base)
		ref.item.SetMetaValue(metaKey, nil)
		ref.write(p)
	}
	refresh(p, weaponChanged)
	p.SendMessage(fmt.Sprintf("Your Barrows equipment has been repaired for %s coins.", formatCoins(cost)))
}

func (s *state) repairPrompt(p *game.Player, multiplier float64) {
	total := 0
	for _, ref := range barrowsItemRefs(p) {
		total += repairCost(ref.item)
	}
	cost := int(float64(total) * multiplier)
	if cost <= 0 {
		p.SendMessage("You have no damaged Barrows equipment to repair.")
		return
	}
	if s.api != nil {
		s.api.SendMultiChatboxPrompt(p,
			fmt.Sprintf("Repair all Barrows equipment for %s coins?", formatCoins(cost)),
			"Repair", func() { s.repairAll(p, multiplier) },
			"Cancel", func() {})
	}
}

func (s *state) repairEquipment(e *plugins.NpcInteractionEvent) bool {
	total := 0
	for _, ref := range barrowsItemRefs(e.Player) {
		total += repairCost(ref.item)
	}
	if total <= 0 {
		// Talk-to falls through to the NPC's own dialogue.
		if e.ClickType <= 1 {
			return false
		}
		e.Player.SendMessage("You have no damaged Barrows equipment to repair.")
		return true
	}
	s.repairPrompt(e.Player, 1)
	return true
}

func hasFullSet(p *game.Player, set string) bool {
	def, ok := sets[set]
	if !ok || p == nil || p.Equipment() == nil {
		return false
	}
	for _, base := range def.items {
		found := false
		for _, item := range p.Equipment().Items() {
			if itemBase, ok := baseItemID(item.ID()); ok && itemBase == base && !isBroken(item.ID()) {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func hasDamnedAmulet(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.AmuletSlot).ID()
	return id == amuletDamnedFull || id == amuletDamned
}

func hasDamnedSet(p *game.Player, set string) bool {
	return hasFullSet(p, set) && hasDamnedAmulet(p)
}

// fullSetEntity is CombatFactory.full<Set>: the brother NPC
// itself, or a player wearing the set.
func fullSetEntity(m *game.Mobile, set string) bool {
	if m == nil {
		return false
	}
	if npc := m.AsNPC(); npc != nil {
		return npc.ContentID() == sets[set].npcID
	}
	if p := m.AsPlayer(); p != nil {
		return hasFullSet(p, set)
	}
	return false
}

func (s *state) chance(percent int) bool { return s.randInt(0, 99) < percent }

func toragDefence(defender *game.Mobile, effective int) int {
	if defender == nil {
		return effective
	}
	p := defender.AsPlayer()
	if p == nil || !hasDamnedSet(p, "torags") {
		return effective
	}
	missing := max(0, p.Skills().MaxLevel(game.SkillHitpoints)-p.Skills().CurrentLevel(game.SkillHitpoints))
	return effective * (100 + missing) / 100
}

var registerGlobalOnce sync.Once

func (s *state) defilerRoll(e *plugins.CombatHitRollEvent) {
	s.mu.Lock()
	delete(s.defiler, e.Attacker)
	s.mu.Unlock()
	if e.CombatType != plugins.CombatTypeMelee || !fullSetEntity(e.Attacker, "veracs") || !s.chance(25) {
		return
	}
	e.ForceAccurate = true
	e.BypassProtectionPrayer = true
	s.mu.Lock()
	s.defiler[e.Attacker] = true
	s.mu.Unlock()
}

func (s *state) hitDamage(e *plugins.CombatHitDamageEvent) {
	damage, _ := e.Damage.(*game.HitDamage)
	hit, _ := e.Hit.(*game.PendingHit)
	if damage == nil || hit == nil {
		return
	}
	s.mu.Lock()
	defiler := s.defiler[e.Attacker]
	if defiler {
		delete(s.defiler, e.Attacker)
	}
	s.mu.Unlock()
	if defiler && e.Target != nil && e.Target.AsNPC() != nil {
		damage.IncrementDamage(1)
	}
	attacker := e.Attacker.AsPlayer()
	if attacker == nil || !e.Accurate || !hit.HandleAfterHitEffects() {
		return
	}
	if e.CombatType == plugins.CombatTypeMagic && hasDamnedSet(attacker, "ahrims") && s.chance(25) {
		remaining := 0
		if target := e.Target.AsPlayer(); target != nil {
			remaining = target.Skills().CurrentLevel(game.SkillHitpoints)
		} else if npc := e.Target.AsNPC(); npc != nil {
			remaining = npc.CurrentHitpoints()
		}
		damage.SetDamage(min(remaining, damage.Damage()*13/10))
		hit.UpdateTotalDamage()
	}
	if e.CombatType == plugins.CombatTypeRanged && hasDamnedSet(attacker, "karils") && s.chance(25) {
		secondDamage := hit.TotalDamage() / 2
		noAfter, noRoll := false, false
		second := game.NewPendingHitConfig(e.Attacker, e.Target, hit.CombatMethod(),
			game.PendingHitConfig{
				Delay: hit.Delay() + 1, HandleAfterHitEffects: &noAfter,
				RollAccuracy: &noRoll, Damage: &secondDamage,
			})
		game.AddPendingHit(second)
	}
}

func (s *state) hitResolvedEffects(e *plugins.CombatHitResolvedEvent) {
	hit, _ := e.Hit.(*game.PendingHit)
	if hit == nil || !hit.HandleAfterHitEffects() || !hit.IsAccurate() {
		return
	}
	damage := hit.TotalDamage()
	if target := e.Target.AsPlayer(); target != nil && damage > 0 &&
		hasDamnedSet(target, "dharoks") && s.chance(25) {
		reflect := game.NewHitDamage(damage*15/100, game.HitMaskRed).SetSource(e.Target)
		e.Attacker.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{reflect})
	}
	percent := 25
	if e.Attacker.AsNPC() != nil && fullSetEntity(e.Attacker, "ahrims") {
		percent = 20
	}
	if !s.chance(percent) {
		return
	}
	attackerPlayer := e.Attacker.AsPlayer()
	targetPlayer := e.Target.AsPlayer()
	switch {
	case fullSetEntity(e.Attacker, "guthans") && damage > 0:
		e.Target.PerformGraphic(398, 0, 0)
		if attackerPlayer != nil {
			maximum := attackerPlayer.Skills().MaxLevel(game.SkillHitpoints)
			if hasDamnedSet(attackerPlayer, "guthans") {
				maximum += 10
			}
			current := attackerPlayer.Skills().CurrentLevel(game.SkillHitpoints)
			attackerPlayer.Skills().SetCurrentLevels(game.SkillHitpoints, min(maximum, current+damage))
		} else if npc := e.Attacker.AsNPC(); npc != nil {
			npc.SetHitpoints(min(npc.Definition().Hitpoints(), npc.CurrentHitpoints()+damage))
		}
	case targetPlayer != nil && hit.CombatType() == game.CombatTypeMagic && fullSetEntity(e.Attacker, "ahrims"):
		skills := targetPlayer.Skills()
		skills.SetCurrentLevels(game.SkillStrength, max(0, skills.CurrentLevel(game.SkillStrength)-5))
	case targetPlayer != nil && hit.CombatType() == game.CombatTypeRanged && fullSetEntity(e.Attacker, "karils"):
		skills := targetPlayer.Skills()
		skills.SetCurrentLevels(game.SkillAgility, skills.CurrentLevel(game.SkillAgility)*4/5)
	case targetPlayer != nil && hit.CombatType() == game.CombatTypeMelee && fullSetEntity(e.Attacker, "torags"):
		targetPlayer.SetRunEnergy(float64(int(targetPlayer.GetRunEnergy() * 0.8)))
	}
}

func (s *state) registerEquipment(api *plugins.Api) {
	if s.api == nil {
		s.api = api
	}
	registerGlobalOnce.Do(func() {
		game.RegisterBonusProvider(func(p *game.Player, bonuses *[14]float64, _ func(int) []float64) {
			if hasDamnedSet(p, "veracs") {
				bonuses[13] += 7
			}
		})
		game.RegisterDefenseModifier(toragDefence)
		game.RegisterMeleeHitModifier(func(attacker *game.Mobile, maxHit int) int {
			npc := attacker.AsNPC()
			if npc == nil || npc.ContentID() != sets["veracs"].npcID {
				return maxHit
			}
			target := attacker.GetCombat().Target()
			if target != nil && game.PrayerActive(target, game.PrayerProtectFromMelee) {
				return maxHit * 2 / 3
			}
			return maxHit
		})
	})
	api.OnCombatHitRoll(s.defilerRoll)
	api.OnCombatHitDamage(s.hitDamage)
	api.OnCombatHitResolved(s.hitResolvedEffects)
	api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
		if e.Player != nil {
			s.processDegradation(e.Player)
		}
	})
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
		if e.Player != nil {
			if st, ok := s.sessions[e.Player]; ok {
				st.inCombat, st.degTicks = false, 0
			}
		}
	})
	api.OnCanEquip(func(e *plugins.CanEquipEvent) {
		if isBroken(e.Item.ID()) {
			no := false
			e.Allow = &no
			e.Player.SendMessage("This Barrows item is broken and must be repaired before you can wear it.")
		}
	})
	api.OnItemDropPolicy(func(e *plugins.ItemDropEvent) {
		p := e.Player
		if isBarrowsItem(e.Item.ID()) {
			// Drop mutation is not read back: claim the drop
			// and re-drop the broken piece.
			broken := e.Item.Clone()
			setDurability(&broken, 0)
			if inv := p.Inventory(); inv != nil {
				inv.DeleteAtSlot(e.Slot, e.Item.Amount(), true)
			}
			if game.Hooks.DropGroundItem != nil {
				game.Hooks.DropGroundItem(broken, p.Location(), p)
			}
			e.Handled = true
			return
		}
		if e.Item.ID() == amuletDamned {
			if inv := p.Inventory(); inv != nil {
				inv.DeleteAtSlot(e.Slot, e.Item.Amount(), true)
			}
			e.Handled = true
		}
	})
	api.OnPlayerDeathItemDrop(func(e *plugins.PlayerDeathItemDropEvent) {
		pvp := e.Killer != nil && e.Killer != e.Player
		if isBarrowsItem(e.Item.ID()) && !e.Kept && pvp {
			broken := e.Item.Clone()
			setDurability(&broken, 0)
			e.ExtraDrops = append(e.ExtraDrops, broken)
			e.Handled = true
		}
		if e.Item.ID() == amuletDamned {
			e.Handled = true
		}
	})
	api.OnItemAction(s.checkDurability)
	api.OnNpcInteraction("Bob", map[string]plugins.NpcInteractionHandler{"Repair": s.repairEquipment})
	api.OnNpcInteraction("Aneirin", map[string]plugins.NpcInteractionHandler{"Repair": s.repairEquipment})
	api.OnNpcInteraction("Dunstan", map[string]plugins.NpcInteractionHandler{"Talk-to": s.repairEquipment})
	api.OnNpcInteraction("Tindel Marchant", map[string]plugins.NpcInteractionHandler{"Talk-to": s.repairEquipment})
	api.OnCustomEvent("barrows:repair", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		itemID, _ := attrInt(m["itemId"])
		if p == nil || !isBarrowsItem(itemID) {
			return
		}
		multiplier := 1.0
		switch v := m["costMultiplier"].(type) {
		case float64:
			multiplier = v
		case int:
			multiplier = float64(v)
		}
		s.repairPrompt(p, multiplier)
	})
	api.OnCustomEvent("equipment:effects", func(payload any) {
		req, ok := payload.(*game.EquipmentEffectsRequest)
		if !ok || req == nil || req.Player == nil {
			return
		}
		offset := 0
		if hasDamnedAmulet(req.Player) {
			offset = 2000
		}
		for _, set := range []string{"ahrims", "dharoks", "guthans", "karils", "torags", "veracs"} {
			if hasFullSet(req.Player, set) {
				req.SetTexts = append(req.SetTexts, sets[set].text+offset)
			}
		}
	})
}
