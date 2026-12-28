package slayer

// Superiors (Superiors.Slayer.js): superior Slayer monsters
// (data/slayer-superiors.json).
//
// With Bigger and Badder unlocked and not toggled off
// (slayer_toggleoff_superiormobs), an on-task kill
// (slayer:task-kill) spawns the monster's superior where it
// died, 1 time in 200, attacking the player. A superior gives
// ten times its hitpoints in Slayer XP, on task or not (on
// task through the task's kill, so Mortimer's XP modifier
// counts it), and rolls the superior unique tables
// (Mortimer's superior unique modifier raises their chance).
// A slain superior brings another only when content gives it
// a chance (slayer:superior-again).
//
// The superior/normal ids resolve lazily from the cache (the
// first attackable NPC with the name), as TS resolve() does.
// The spawnedFrom/onTaskKills bookkeeping lives on the shared
// struct (slayer.go) as plain maps keyed by NPC pointer —
// the Go form of TS's WeakMaps. Entries are deleted when the
// superior dies (npcKilled), so only live superiors are
// tracked.

import (
	"math"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// uniqueTableSize is the superior unique roll size (16).
	uniqueTableSize = 16
	// uniquesSource is the source the unique rolls name on
	// drops:chance (UNIQUES_SOURCE).
	uniquesSource = "superior-slayer-monster"
)

// superiorIDs resolves the normal->superior and normal name->
// id maps lazily from the cache (Superiors.Slayer.js:
// resolve). Callers must hold no lock; the result is
// memoized on the shared struct.
type superiorResolve struct {
	byNormal    map[string]int // lowercase normal name -> superior NPC id
	normalIDs   map[string]int // lowercase normal name -> first attackable NPC id
	superiorIDs map[string]int
	done        bool
}

// resolveSuperiors builds (once) the superior id maps.
func (s *shared) resolveSuperiors() *superiorResolve {
	if s.superiorCache != nil && s.superiorCache.done {
		return s.superiorCache
	}
	res := &superiorResolve{
		byNormal:    make(map[string]int),
		normalIDs:   make(map[string]int),
		superiorIDs: make(map[string]int),
		done:        true,
	}
	if s.tables == nil || s.tables.defs == nil {
		s.superiorCache = res
		return res
	}
	superiorNames := make(map[string]bool)
	for _, name := range superiorPairs {
		superiorNames[strings.ToLower(name)] = true
	}
	normalNames := make(map[string]bool)
	for name := range superiorPairs {
		normalNames[strings.ToLower(name)] = true
	}
	total := s.tables.defs.GetCounts().NPCs
	for id := 0; id < total; id++ {
		npc := s.tables.defs.GetNpc(id)
		if npc == nil || npc.Name == "" || !hasAction(npc.Actions, "Attack") {
			continue
		}
		lower := strings.ToLower(npc.Name)
		if superiorNames[lower] {
			if _, ok := res.superiorIDs[lower]; !ok {
				res.superiorIDs[lower] = id
			}
		}
		if normalNames[lower] {
			if _, ok := res.normalIDs[lower]; !ok {
				res.normalIDs[lower] = id
			}
		}
	}
	for normal, superior := range superiorPairs {
		if id, ok := res.superiorIDs[strings.ToLower(superior)]; ok {
			res.byNormal[strings.ToLower(normal)] = id
		}
	}
	s.superiorCache = res
	return res
}

// isSuperior reports whether an NPC is a superior Slayer
// monster (by name).
func (s *shared) isSuperior(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	name := strings.ToLower(s.npcName(npc))
	for _, superior := range superiorPairs {
		if strings.ToLower(superior) == name {
			return true
		}
	}
	return false
}

// superiorForTask returns the superior NPC id of one of the
// task's monsters, or 0 (Superiors.Slayer.js:
// superiorForTask). Boss tasks have none.
func (s *shared) superiorForTask(task taskContext) int {
	res := s.resolveSuperiors()
	for normal, superiorID := range res.byNormal {
		normalID, ok := res.normalIDs[normal]
		if !ok {
			continue
		}
		name := s.tables.NPCName(normalID)
		if task.TaskID == bossTaskID {
			continue
		}
		if s.tables.NPCCountsFor(task.TaskID, normalID, name) {
			return superiorID
		}
	}
	return 0
}

// normalIDOf returns the normal monster a superior is the
// superior of (its first attackable NPC id), or 0.
func (s *shared) normalIDOf(superior *game.NPC) int {
	res := s.resolveSuperiors()
	name := strings.ToLower(s.npcName(superior))
	for normal, superiorName := range superiorPairs {
		if strings.ToLower(superiorName) == name {
			if id, ok := res.normalIDs[strings.ToLower(normal)]; ok {
				return id
			}
		}
	}
	return 0
}

// spawnSuperior spawns a superior where an NPC died,
// attacking the player (Superiors.Slayer.js: spawnWhereDied).
// fromID is the monster whose drop table it rolls.
func (s *shared) spawnSuperior(p *game.Player, npc *game.NPC, id, fromID int) *game.NPC {
	if s.api == nil || id <= 0 {
		return nil
	}
	at := npc.Location()
	superior := s.api.SpawnNpc(id, at, p)
	if superior == nil {
		return nil
	}
	if fromID > 0 {
		s.spawnedFrom[superior] = fromID
	}
	s.message(p, superiorMessage)
	if combat := superior.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
	s.ask("slayer:superior-spawned", &SlayerSuperiorSpawnedEvent{Player: p, NPC: npc, Superior: superior})
	return superior
}

// spawnForTask spawns a task's superior beside the player
// (::superior — Superiors.Slayer.js: spawnForTask).
func (s *shared) spawnForTask(p *game.Player, task taskContext) *game.NPC {
	id := s.superiorForTask(task)
	if id == 0 || s.api == nil {
		return nil
	}
	at := p.Location()
	superior := s.api.SpawnNpc(id, game.Location{X: at.X + 1, Y: at.Y, Z: at.Z}, p)
	if superior == nil {
		return nil
	}
	s.message(p, superiorMessage)
	if combat := superior.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
	s.ask("slayer:superior-spawned", &SlayerSuperiorSpawnedEvent{Player: p, NPC: nil, Superior: superior})
	return superior
}

// spawnRule asks slayer:superior-spawn for whether and how
// often a task kill brings its superior (Superiors.Slayer.js:
// spawnRule): Bigger and Badder's bit and the data's 1 in
// 200, which plugins change (a league's tier passive unlocks
// it and makes them 1 in 50); the toggle-off always holds.
func (s *shared) spawnRule(p *game.Player, npc *game.NPC) SlayerSuperiorSpawnEvent {
	// Elite Combat Achievement rewards claimed raise the
	// chance to 1 in 150 (Superiors.Slayer.js: ELITE_CHANCE).
	chance := superiorChance
	if s.combatAchievementClaimed(p, "Elite") && chance > 150 {
		chance = 150
	}
	rule := SlayerSuperiorSpawnEvent{Player: p, NPC: npc, Unlocked: s.unlockBit(p, superiorUnlockBit), Chance: chance}
	s.ask("slayer:superior-spawn", &rule)
	if s.varbit(p, "slayer_toggleoff_superiormobs") == 1 {
		rule.Unlocked = false
	}
	return rule
}

// taskKillEvent answers slayer:task-kill (Superiors.Slayer.js:
// taskKillEvent): a superior's own XP replaces the task's (x
// 10); a normal monster may bring its superior.
func (s *shared) superiorTaskKill(payload any) {
	kill, ok := payload.(*SlayerTaskKillEvent)
	if !ok || kill == nil || kill.NPC == nil {
		return
	}
	if s.isSuperior(kill.NPC) {
		kill.XP *= superiorXPPerHitpoint
		s.onTaskKills[kill.NPC] = true
		return
	}
	s.superiorTaskKillSpawn(kill.Player, kill.NPC)
}

// superiorTaskKillSpawn rolls the superior spawn for a normal
// on-task kill.
func (s *shared) superiorTaskKillSpawn(p *game.Player, npc *game.NPC) {
	rule := s.spawnRule(p, npc)
	if !rule.Unlocked {
		return
	}
	res := s.resolveSuperiors()
	id, ok := res.byNormal[strings.ToLower(s.npcName(npc))]
	if !ok || id == 0 {
		return
	}
	if int(s.float()*float64(rule.Chance)) != 0 {
		return
	}
	s.spawnSuperior(p, npc, id, npc.ContentID())
}

// superiorAgain: a slain superior may bring another of itself
// where it died — never unless content gives it a chance
// (slayer:superior-again, a league relic's 50%).
func (s *shared) superiorAgain(p *game.Player, npc *game.NPC) *game.NPC {
	rule := SlayerSuperiorAgainEvent{Player: p, NPC: npc, Chance: 0}
	s.ask("slayer:superior-again", &rule)
	if rule.Chance <= 0 || s.float() >= float64(rule.Chance) {
		return nil
	}
	fromID, ok := s.spawnedFrom[npc]
	if !ok {
		fromID = s.normalIDOf(npc)
	}
	return s.spawnSuperior(p, npc, npc.ContentID(), fromID)
}

// superiorKilled is the OnNpcDeath handler for superiors
// (Superiors.Slayer.js: npcKilled): a superior's Slayer XP
// off task (on task, the task's kill gave it). Runs after
// Tasks.npcKilled (registration order: Tasks before
// Superiors), so onTaskKills is already set for on-task
// kills.
func (s *shared) superiorKilled(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	if !s.isSuperior(npc) {
		return
	}
	player := event.Killer
	s.ask("slayer:superior-killed", &SlayerSuperiorSpawnedEvent{Player: player, NPC: npc})
	s.superiorAgain(player, npc)
	delete(s.spawnedFrom, npc)
	if s.onTaskKills[npc] {
		delete(s.onTaskKills, npc)
		return
	}
	// Off task: ten times its hitpoints, plain (no Mortimer
	// modifier, no diary boost).
	s.addXP(player, game.SkillSlayer, s.npcHitpoints(npc)*superiorXPPerHitpoint)
}

// uniqueChance is 1 in this many per unique table (Wiki):
// lower for superiors that need more Slayer
// (Superiors.Slayer.js: uniqueChance). Floored at 1, as TS
// does (Math.max(1, ...)): without the floor a high-level
// superior computed a negative chance.
func (s *shared) uniqueChance(npc *game.NPC) float64 {
	level := s.npcSlayerLevel(npc)
	if level < 1 {
		level = 1
	}
	return math.Max(1, 200-float64(level+55)*float64(level+55)/125)
}

// rollUniques rolls the superior unique tables, each once;
// boost multiplies their chance (Mortimer's superior unique
// modifier), as do the chance rules matching a table's items
// (drops:chance, a league's boosted drops). Returns the item
// ids won.
func (s *shared) rollUniques(npc *game.NPC, boost float64, rules []npcdrops.ChanceRule) []int {
	var won []int
	for _, table := range superiorUniques {
		chance := boost * s.tableBoost(table, rules) / s.uniqueChance(npc)
		if s.float() >= chance {
			continue
		}
		roll := int(s.float() * float64(uniqueTableSize))
		for _, entry := range table {
			roll -= entry.Weight
			if roll >= 0 {
				continue
			}
			if entry.Name != "NOTHING" {
				if id, ok := s.objID(entry.Name); ok {
					won = append(won, id)
				}
			}
			break
		}
	}
	return won
}

// objID resolves a superior unique item name through the
// cache (TS: core.ItemIdentifiers[name]). The JSON names are
// gameval names (IMBUED_HEART); the cache resolves the
// lowercased form.
func (s *shared) objID(gamevalName string) (int, bool) {
	if s.tables == nil || s.tables.defs == nil {
		return 0, false
	}
	id, ok, err := s.tables.defs.GetObjId(strings.ToLower(gamevalName))
	if err != nil || !ok {
		return 0, false
	}
	return id, true
}

// tableBoost is how many times likelier a unique table is:
// the product of the rules matching any of its items
// (Superiors.Slayer.js: tableBoost). A rule matches when its
// pattern matches any non-NOTHING item's display name.
func (s *shared) tableBoost(table uniqueTable, rules []npcdrops.ChanceRule) float64 {
	boost := 1.0
	for _, rule := range rules {
		for _, entry := range table {
			if entry.Name == "NOTHING" {
				continue
			}
			if npcdrops.MatchNamePattern(rule.Pattern, s.objName(entry.Name)) {
				boost *= rule.Multiplier
				break
			}
		}
	}
	return boost
}

// objName returns an obj's display name by gameval name, or
// the name itself when it does not resolve.
func (s *shared) objName(gamevalName string) string {
	if id, ok := s.objID(gamevalName); ok {
		if name := s.objNameByID(id); name != "" {
			return name
		}
	}
	return gamevalName
}

// objNameByID returns an obj's display name by id, or "".
// The cache's obj-names map is loaded lazily once.
func (s *shared) objNameByID(id int) string {
	if s.tables == nil || s.tables.defs == nil {
		return ""
	}
	if s.objNames == nil {
		names, err := s.tables.defs.GetObjNames()
		if err != nil {
			return ""
		}
		s.objNames = names
	}
	return s.objNames[id]
}

// addUniques answers npc-drops:add: a superior's uniques join
// its drops (Superiors.Slayer.js: addUniques). Content may
// add rolls on the normal monster's table and raise the
// unique chance (slayer:superior-rewards); it may also add
// drops of its own. The monster it spawned from (a Turoth's
// own id, which has the drop table), else the first of its
// name.
func (s *shared) addUniques(payload any) {
	req, ok := payload.(*npcdrops.AddEvent)
	if !ok || req == nil || req.NPC == nil || !s.isSuperior(req.NPC) {
		return
	}
	normalID, ok := s.spawnedFrom[req.NPC]
	if !ok {
		normalID = s.normalIDOf(req.NPC)
	}
	rewards := &SlayerSuperiorRewardsEvent{Player: req.Killer, NPC: req.NPC, NormalID: normalID, UniqueBoost: 1, ExtraRolls: 0}
	s.ask("slayer:superior-rewards", rewards)
	boost := s.killBoost(req.Killer, req.NPC, modifierSuperiorUniques)
	if rewards.UniqueBoost > 0 {
		boost *= float64(rewards.UniqueBoost)
	}
	rules := npcdrops.AskChanceRules(s.emit, req.Killer, uniquesSource)
	for _, id := range s.rollUniques(req.NPC, boost, rules) {
		req.Drops = append(req.Drops, npcdrops.Drop{ItemID: id, Amount: 1})
	}
	if normalID > 0 && rewards.ExtraRolls > 0 {
		extra := &npcdrops.ExtraRollsEvent{
			Killer: req.Killer, NPC: req.NPC, NpcID: normalID,
			NPCName: s.npcName(req.NPC), Rolls: rewards.ExtraRolls,
			Location: req.NPC.Location(), Drops: req.Drops,
		}
		s.ask("npc-drops:extra-rolls", extra)
		// The npcdrops listener appends into its own event
		// copy; read the rolls back, as TS's shared array
		// does implicitly.
		req.Drops = extra.Drops
	}
}

// answerIsSuperior answers slayer:is-superior.
func (s *shared) answerIsSuperior(payload any) {
	req, ok := payload.(*SlayerIsSuperiorEvent)
	if !ok || req == nil || req.NPC == nil {
		return
	}
	if s.isSuperior(req.NPC) {
		req.Superior = true
	}
}

// registerSuperiors wires Superiors.
func (s *shared) registerSuperiors() {
	s.api.OnCustomEvent("slayer:task-kill", s.superiorTaskKill)
	s.api.OnCustomEvent("slayer:is-superior", s.answerIsSuperior)
	s.api.OnCustomEvent("npc-drops:add", s.addUniques)
	s.api.OnNpcDeath(s.superiorKilled)
}
