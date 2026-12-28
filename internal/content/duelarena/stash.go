package duelarena

import (
	"math"

	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
)

// The stash (Stash.DuelArena.js): the player's own
// character put aside for an unranked/ranked fight.

var combatSkills = []int{
	game.SkillAttack, game.SkillDefence, game.SkillStrength,
	game.SkillHitpoints, game.SkillRanged, game.SkillPrayer,
	game.SkillMagic,
}

const vengeanceReadyAtAttr = "lunar:vengeance-ready-at"

type affliction struct {
	poison    int
	venomed   bool
	lastVenom *int
}

type stashTimers struct {
	vengeanceTicks int
	fire           int
	dragonfire     *dragonfireStash
	poison         *game.PoisonClockSave
}

type dragonfireStash struct {
	tier, seconds int
	label         string
}

type stash struct {
	inventory  []stashItem
	equipment  []stashItem
	skills     [][3]int // current, max, experience
	spellbook  game.Spellbook
	special    int
	run        float64
	autocast   game.CombatSpell
	timers     stashTimers
	affliction *affliction
	attributes map[string]any
	exit       game.Location
}

type stashItem struct {
	item    game.Item
	present bool
}

func stashItemsOf(container game.Container) []stashItem {
	items := container.Items()
	out := make([]stashItem, len(items))
	for i, item := range items {
		if item.ID() > 0 {
			out[i] = stashItem{item: item.Clone(), present: true}
		}
	}
	return out
}

func afflictionOf(player *game.Player) *affliction {
	poison := player.PoisonDamage()
	if poison <= 0 {
		return nil
	}
	aff := &affliction{poison: poison, venomed: player.IsVenomed()}
	if aff.venomed {
		aff.lastVenom = player.LastVenomDamage()
	}
	return aff
}

func (s *state) timersOf(player *game.Player) stashTimers {
	combat := player.GetCombat()
	timers := stashTimers{
		fire:       combat.FireImmunityTimer().SecondsRemaining(),
		dragonfire: s.dragonfireOf(player),
	}
	if readyAt, ok := attrInt(player.GetAttribute(vengeanceReadyAtAttr)); ok {
		if remaining := int64(readyAt) - s.cycle(); remaining > 0 {
			timers.vengeanceTicks = int(remaining)
		}
	}
	if clock := combat.PoisonClock(); !clock.Finished() {
		snapshot := clock.Snapshot()
		timers.poison = &snapshot
	}
	return timers
}

func (s *state) dragonfireOf(player *game.Player) *dragonfireStash {
	raw, ok := player.GetAttribute(dragonfire.AttrState).(map[string]any)
	if !ok {
		return nil
	}
	endsAt, ok := attrInt(raw["endsAt"])
	if !ok {
		return nil
	}
	seconds := int(math.Ceil(float64(int64(endsAt)-s.nowMs()) / 1000))
	if seconds <= 0 {
		return nil
	}
	tier, _ := attrInt(raw["tier"])
	label, _ := raw["label"].(string)
	return &dragonfireStash{tier: tier, label: label, seconds: seconds}
}

func (s *state) stopTimers(player *game.Player) {
	game.TeleBlockRemove(player)
	dragonfire.ClearProtection(player)
	player.GetCombat().PoisonClock().Stop()
	player.SetAttribute(vengeanceReadyAtAttr, 0)
}

func (s *state) restoreTimers(player *game.Player, timers stashTimers) {
	s.stopTimers(player)
	if timers.vengeanceTicks > 0 {
		player.SetAttribute(vengeanceReadyAtAttr,
			int(s.cycle())+timers.vengeanceTicks)
	}
	if timers.dragonfire != nil {
		dragonfire.SetProtection(player, timers.dragonfire.tier,
			timers.dragonfire.seconds, timers.dragonfire.label)
	} else if timers.fire > 0 {
		player.GetCombat().FireImmunityTimer().Start(timers.fire)
	}
	if timers.poison != nil {
		player.GetCombat().PoisonClock().Restore(timers.poison, 0)
	}
}

func restoreAffliction(player *game.Player, aff *affliction) {
	poison, venomed := 0, false
	if aff != nil {
		poison, venomed = aff.poison, aff.venomed
	}
	player.SetPoisonDamage(poison)
	player.SetVenomed(venomed)
	if aff != nil && aff.venomed && aff.lastVenom != nil {
		player.SetLastVenomDamage(*aff.lastVenom)
	}
	game.ResumePoisonEffect(&player.Mobile)
}

func clearContainers(player *game.Player) {
	player.Inventory().ResetItems()
	player.Inventory().RefreshItems()
	player.Equipment().ResetItems()
	player.Equipment().RefreshItems()
}

// stashSave puts the character aside; false when one is
// already held.
func (s *state) stashSave(player *game.Player, exit game.Location,
	aff *affliction) bool {
	if s.stashes[player] != nil {
		return false
	}
	skills := make([][3]int, len(combatSkills))
	for i, skill := range combatSkills {
		skills[i] = [3]int{
			player.Skills().CurrentLevel(skill),
			player.Skills().MaxLevel(skill),
			player.Skills().Experience(skill),
		}
	}
	attributes := map[string]any{}
	for _, entry := range characterAttributes {
		attributes[entry.key] = player.GetAttribute(entry.key)
	}
	s.stashes[player] = &stash{
		inventory:  stashItemsOf(player.Inventory()),
		equipment:  stashItemsOf(player.Equipment()),
		skills:     skills,
		spellbook:  player.Spellbook(),
		special:    player.GetCombat().SpecialPercentage(),
		run:        player.GetRunEnergy(),
		autocast:   player.GetCombat().AutoCastSpell(),
		timers:     s.timersOf(player),
		affliction: aff,
		attributes: attributes,
		exit:       exit,
	}
	clearContainers(player)
	s.stopTimers(player)
	for _, entry := range characterAttributes {
		player.SetAttribute(entry.key, entry.value)
	}
	player.GetCombat().SetVengeance(false)
	return true
}

type fillableContainer interface {
	Capacity() int
	SetItem(slot int, item game.Item)
	RefreshItems()
}

func fillContainer(container fillableContainer, items []stashItem) {
	for slot := 0; slot < container.Capacity(); slot++ {
		if slot < len(items) && items[slot].present {
			container.SetItem(slot, items[slot].item.Clone())
		} else {
			container.SetItem(slot, game.NewItem(-1, 0))
		}
	}
	container.RefreshItems()
}

func (s *state) stashRestore(player *game.Player) bool {
	stash := s.stashes[player]
	if stash == nil {
		return false
	}
	delete(s.stashes, player)
	fillContainer(player.Inventory(), stash.inventory)
	fillContainer(player.Equipment(), stash.equipment)
	for i, skill := range combatSkills {
		level, max, experience := stash.skills[i][0], stash.skills[i][1], stash.skills[i][2]
		player.Skills().SetMaxLevels(skill, max, false)
		player.Skills().SetExperiences(skill, experience, false)
		player.Skills().SetCurrentLevel(skill, level, true)
	}
	player.SetSpellbook(stash.spellbook)
	if snd := senderOf(player); snd != nil {
		snd.SendTabInterface(magicTab, stash.spellbook.InterfaceID())
	}
	player.GetCombat().SetSpecialPercentage(stash.special)
	player.SendVarp(game.SpecialAttackOrbVarp, stash.special*10)
	player.SendVarp(game.SpecialAttackStateVarp, 0)
	player.SetRunEnergy(stash.run)
	for key, value := range stash.attributes {
		player.SetAttribute(key, value)
	}
	player.GetCombat().SetVengeance(false)
	s.restoreTimers(player, stash.timers)
	restoreAffliction(player, stash.affliction)
	player.GetCombat().SetAutoCastSpell(stash.autocast)
	game.AssignWeaponInterface(player)
	player.Flags = player.Flags.Set(game.FlagAppearance)
	return true
}

// stashSnapshot is the persistence:snapshot handler: a
// save taken mid-fight writes the player's own character
// at the arena exit. The persist layer has no producer
// for the event yet (named gap); the handler accepts
// {player, save} with save a map it rewrites.
func (s *state) stashSnapshot(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := event["player"].(*game.Player)
	save, _ := event["save"].(map[string]any)
	if player == nil || save == nil {
		return
	}
	stash := s.stashes[player]
	if stash == nil {
		return
	}
	items := func(entries []stashItem, size int) []game.Item {
		out := make([]game.Item, size)
		for slot := 0; slot < size; slot++ {
			if slot < len(entries) && entries[slot].present {
				out[slot] = entries[slot].item.Clone()
			} else {
				out[slot] = game.NewItem(-1, 0)
			}
		}
		return out
	}
	save["inventory"] = items(stash.inventory, 28)
	save["equipment"] = items(stash.equipment, 14)
	levels := make([]int, game.SkillCount)
	maxLevels := make([]int, game.SkillCount)
	experience := make([]int, game.SkillCount)
	if existing, ok := save["levels"].([]int); ok {
		copy(levels, existing)
	}
	if existing, ok := save["maxLevels"].([]int); ok {
		copy(maxLevels, existing)
	}
	if existing, ok := save["experience"].([]int); ok {
		copy(experience, existing)
	}
	for i, skill := range combatSkills {
		levels[skill] = stash.skills[i][0]
		maxLevels[skill] = stash.skills[i][1]
		experience[skill] = stash.skills[i][2]
	}
	save["levels"], save["maxLevels"], save["experience"] = levels, maxLevels, experience
	save["spellbook"] = stash.spellbook
	save["special"] = stash.special
	save["run"] = stash.run
	save["hasVengeance"] = false
	save["teleblockTimer"] = 0
	save["lastVengeanceTimer"] = stash.timers.vengeanceTicks
	save["fireImmunityTimer"] = stash.timers.fire
	save["poisonClock"] = stash.timers.poison
	save["poisonImmunityTimer"] = 0
	poison, venomed := 0, false
	var lastVenom *int
	if stash.affliction != nil {
		poison, venomed = stash.affliction.poison, stash.affliction.venomed
		if venomed {
			lastVenom = stash.affliction.lastVenom
		}
	}
	save["poisonDamage"] = poison
	save["venomed"] = venomed
	save["lastVenomDamage"] = lastVenom
	autocastID := -1
	if stash.autocast != nil {
		autocastID = stash.autocast.SpellID()
	}
	save["autocastSpellId"] = autocastID
	save["position"] = stash.exit
	attributes, _ := save["attributes"].(map[string]any)
	if attributes == nil {
		attributes = map[string]any{}
	}
	for key, value := range stash.attributes {
		if value == nil {
			delete(attributes, key)
		} else {
			attributes[key] = value
		}
	}
	if df := stash.timers.dragonfire; df != nil {
		attributes[dragonfire.AttrState] = map[string]any{
			"tier": df.tier, "label": df.label,
			"endsAt": s.nowMs() + int64(df.seconds)*1000,
			"warned": false,
		}
		attributes[dragonfire.AttrTier] = map[string]any{
			"tier": df.tier, "label": df.label,
		}
	} else {
		attributes[dragonfire.AttrState] = nil
		attributes[dragonfire.AttrTier] = nil
	}
	save["attributes"] = attributes
}
