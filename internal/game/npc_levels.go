package game

// NPC combat levels: the port of NPC.ts's temporary combat
// stats (NPC.ts:567-663) — per-instance drained levels with
// lazy restoration, encounter-owned drain immunity, minimum
// floors and max-level boosts. The definition is never
// mutated; drains belong to this NPC alone.
//
// Restoration is lazy inside CurrentLevel (NPC.ts:587-596):
// one level returns per statRestoreTicks cycles (default
// 100), the anchor advances by whole restore steps so the
// phase is preserved, and the entry clears at base. No
// timer or tick processor is involved; respawn clones are
// fresh NPCs and start clean.

// npcLevelSlot maps a combat skill to its definition stat
// slot (NPC.ts:568: ATTACK/STRENGTH/DEFENCE/RANGED/MAGIC ->
// 0..4). Unsupported skills answer -1 (TS throws; Go's
// convention answers 0 / no-ops — see npcCombatant).
func npcLevelSlot(skill int) int {
	switch skill {
	case SkillAttack:
		return 0
	case SkillStrength:
		return 1
	case SkillDefence:
		return 2
	case SkillRanged:
		return 3
	case SkillMagic:
		return 4
	}
	return -1
}

// MaxLevel is NPC.getMaxLevel: the definition stat plus any
// encounter boost (NPC.ts:567-571).
func (n *NPC) MaxLevel(skill int) int {
	slot := npcLevelSlot(skill)
	if slot < 0 {
		return 0
	}
	return npcStat(npcCombatDefinition(n), slot) + n.maxLevelBoost[slot]
}

// CurrentLevel is NPC.getCurrentLevel: the base level with
// any live drain applied, restoring lazily by whole
// statRestoreTicks steps since the drain anchor
// (NPC.ts:587-596).
func (n *NPC) CurrentLevel(skill int) int {
	slot := npcLevelSlot(skill)
	if slot < 0 {
		return 0
	}
	base := n.MaxLevel(skill)
	d := &n.drainedLevels[slot]
	if !d.active {
		return base
	}
	restored := int((combatCycle() - d.cycle) / int64(n.restoreTicks()))
	if restored < 0 {
		restored = 0
	}
	d.level += restored
	if d.level > base {
		d.level = base
	}
	d.cycle += int64(restored) * int64(n.restoreTicks())
	if d.level == base {
		d.active = false
	}
	return d.level
}

// restoreTicks is statRestoreTicks with the TS default
// (NPC.STAT_RESTORE_TICKS = 100) when unset.
func (n *NPC) restoreTicks() int {
	if n.statRestoreTicks > 0 {
		return n.statRestoreTicks
	}
	return 100
}

// PreviewCurrentLevel is NPC.previewCurrentLevel: the level
// SetCurrentLevels would leave, without changing the NPC —
// drain immunity holds the base, otherwise the level floors
// and clamps to [min(base, configured minimum), base], the
// minimum defaulting to 0 (NPC.ts:604-610).
func (n *NPC) PreviewCurrentLevel(skill, level int) int {
	slot := npcLevelSlot(skill)
	if slot < 0 {
		return 0
	}
	base := n.MaxLevel(skill)
	if n.statDrainImmune && level < base {
		return base
	}
	minimum := n.statMinimum[slot]
	if minimum > base {
		minimum = base
	}
	if level < minimum {
		return minimum
	}
	if level > base {
		return base
	}
	return level
}

// SetCurrentLevels is NPC.setCurrentLevels: drain (or
// restore) one combat skill to level. Immunity refuses a
// drain outright; the write runs through the preview clamp,
// preserves an existing entry's restoration anchor, and
// clears the entry at base (NPC.ts:612-621).
func (n *NPC) SetCurrentLevels(skill, level int) {
	slot := npcLevelSlot(skill)
	if slot < 0 {
		return
	}
	base := n.MaxLevel(skill)
	if n.statDrainImmune && level < base {
		return
	}
	n.CurrentLevel(skill) // settle lazy restoration first
	cycle := combatCycle()
	if n.drainedLevels[slot].active {
		cycle = n.drainedLevels[slot].cycle
	}
	level = n.PreviewCurrentLevel(skill, level)
	if level == base {
		n.drainedLevels[slot].active = false
		return
	}
	n.drainedLevels[slot] = npcDrainedLevel{level: level, cycle: cycle, active: true}
}

// SetMaxLevelBoost is NPC.setMaxLevelBoost: raise the base
// level for skill by amount (drains then clamp to, and
// restore up to, the raised level); amount 0 clears it
// (NPC.ts:578-585). Negative amounts are refused (TS
// throws; Go no-ops).
func (n *NPC) SetMaxLevelBoost(skill, amount int) {
	slot := npcLevelSlot(skill)
	if slot < 0 || amount < 0 {
		return
	}
	n.maxLevelBoost[slot] = amount
}

// SetStatMinimumLevel is NPC.setStatMinimumLevel: a floor
// for future writes and previews; a negative minimum
// clears it (NPC.ts:625-632, where null clears).
func (n *NPC) SetStatMinimumLevel(skill, minimum int) {
	slot := npcLevelSlot(skill)
	if slot < 0 {
		return
	}
	if minimum < 0 {
		n.statMinimum[slot] = 0
		return
	}
	n.statMinimum[slot] = minimum
}

// SetStatDrainImmune is NPC.setStatDrainImmune:
// encounter-owned immunity; setting it clears live drains
// (NPC.ts:635-638).
func (n *NPC) SetStatDrainImmune(immune bool) {
	n.statDrainImmune = immune
	if immune {
		n.drainedLevels = [5]npcDrainedLevel{}
	}
}

// StatDrainImmune reports the encounter drain immunity.
func (n *NPC) StatDrainImmune() bool { return n.statDrainImmune }

// SetStatRestoreTicks is NPC.setStatRestoreTicks: the
// cycles per restored level, at least 1 (NPC.ts:648-650).
func (n *NPC) SetStatRestoreTicks(ticks int) {
	if ticks < 1 {
		ticks = 1
	}
	n.statRestoreTicks = ticks
}

// DefenceLevel is NPC.getDefenceLevel (NPC.ts:640-642).
func (n *NPC) DefenceLevel() int { return n.CurrentLevel(SkillDefence) }

// SetDefenceLevel is NPC.setDefenceLevel (NPC.ts:644-646).
func (n *NPC) SetDefenceLevel(level int) { n.SetCurrentLevels(SkillDefence, level) }
