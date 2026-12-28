package combatachievements

import (
	"log"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fight tracking: Fights.CombatAchievements.js. From the first
// hit either way between a player and an NPC with rules to the
// NPC's death it keeps, per player, every hit dealt, every hit
// taken from NPCs while engaged, and the killing blow with the
// player's prayers; per NPC, which player last lowered its
// Defence. On death the rules registered for the NPC's name
// decide which tasks each fighter finished.

const (
	// takenHistoryTicks: damage taken is kept this many ticks
	// back, the longest fight a rule reads.
	takenHistoryTicks = 6000
	// idleTicks: a fight left alone this long starts over.
	idleTicks = 100
)

var meleeAttackTypes = []string{"stab", "slash", "crush"}

// protectionPrayer is the protection prayer blocking each
// combat type.
var protectionPrayer = map[string]int{
	"MELEE":  game.PrayerProtectFromMelee,
	"RANGED": game.PrayerProtectFromMissiles,
	"MAGIC":  game.PrayerProtectFromMagic,
}

// prayerByName resolves the PrayerHandler names rules ask
// prayedAtKill about.
var prayerByName = map[string]int{
	"PROTECT_FROM_MELEE":    game.PrayerProtectFromMelee,
	"PROTECT_FROM_MISSILES": game.PrayerProtectFromMissiles,
	"PROTECT_FROM_MAGIC":    game.PrayerProtectFromMagic,
}

type dealtHit struct {
	tick       int64
	typ        string // "MELEE", "RANGED" or "MAGIC"
	attackType string // "stab", "slash", "crush" or ""
	special    bool
	weapon     int // item id, -1 unarmed
	damage     int
}

type takenHit struct {
	tick     int64
	npc      *game.NPC
	npcName  string
	typ      string
	damage   int
	onPrayer bool
}

type killingBlow struct {
	tick    int64
	typ     string
	special bool
	weapon  int
	prayers map[int]bool
}

type fightRecord struct {
	startTick   int64
	lastTick    int64
	dealt       []dealtHit
	killingBlow *killingBlow
}

// fightSet is one NPC's fighters, in first-hit order.
type fightSet struct {
	order    []*game.Player
	byPlayer map[*game.Player]*fightRecord
}

type defenceSeen struct {
	level int
	by    *game.Player
}

type fightTest func(fight *fightSummary, event *plugins.NpcDeathEvent) bool

type fightRule struct {
	task *task
	test fightTest
}

// pendingRule is a rule registered by task name, resolved
// against the cache on the first death (or at once, when the
// rules were already derived).
type pendingRule struct {
	name     string
	taskName string
	test     fightTest
}

// taskRule is one onKillRules entry: task cache name and its test.
type taskRule struct {
	taskName string
	test     fightTest
}

func (s *state) tick() int64 {
	if s.cycleFunc != nil {
		return s.cycleFunc()
	}
	if s.api != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// npcNameOf is the NPC's current definition name (transformed
// forms read as the form), "" without cache definitions.
func (s *state) npcNameOf(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if s.npcNameFunc != nil {
		return s.npcNameFunc(npc)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.defs != nil {
		if def := s.defs.GetNpc(npc.ContentID()); def != nil {
			return def.Name
		}
	}
	return ""
}

func (s *state) itemNameOf(id int) string {
	if s.itemNameFunc != nil {
		return s.itemNameFunc(id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil {
			return def.Name
		}
	}
	return ""
}

func combatTypeName(hit *game.PendingHit) string {
	if hit == nil {
		return ""
	}
	switch hit.CombatType() {
	case game.CombatTypeMelee:
		return "MELEE"
	case game.CombatTypeRanged:
		return "RANGED"
	case game.CombatTypeMagic:
		return "MAGIC"
	}
	return ""
}

func weaponID(p *game.Player) int {
	id := p.Equipment().ItemAt(game.WeaponSlot).ID()
	if id > 0 {
		return id
	}
	return -1
}

// onKillRules registers the tasks a monster's death can finish, by
// its NPC name and each task's cache name.
func (s *state) onKillRules(name string, rules ...taskRule) {
	s.fightMu.Lock()
	for _, rule := range rules {
		s.pendingRules = append(s.pendingRules, pendingRule{name: name, taskName: rule.taskName, test: rule.test})
	}
	derived := s.derived
	s.fightMu.Unlock()
	// Registered after the rules were first needed: resolve
	// these now.
	if derived {
		s.fightMu.Lock()
		s.resolvePendingLocked()
		s.fightMu.Unlock()
	}
}

func (s *state) addRuleLocked(name string, t *task, test fightTest) {
	if s.rules == nil {
		s.rules = map[string][]fightRule{}
	}
	key := strings.ToLower(name)
	s.rules[key] = append(s.rules[key], fightRule{task: t, test: test})
}

func (s *state) resolvePendingLocked() {
	pending := s.pendingRules
	s.pendingRules = nil
	d := s.load()
	for _, rule := range pending {
		if t := d.taskNamed(rule.taskName); t != nil {
			s.addRuleLocked(rule.name, t, rule.test)
		} else {
			log.Printf("[combat-achievements] no task is called %q", rule.taskName)
		}
	}
}

// ensureRules builds the registered rules and those the task
// descriptions make (derived.go), once the cache is loaded.
func (s *state) ensureRules() {
	s.fightMu.Lock()
	defer s.fightMu.Unlock()
	if s.derived {
		return
	}
	s.derived = true
	s.resolvePendingLocked()
	for _, rule := range s.derive() {
		s.addRuleLocked(rule.npcName, rule.task, rule.test)
	}
}

// watched reports whether a rule reads this NPC's fights.
func (s *state) watched(npc *game.NPC) bool {
	s.ensureRules()
	s.fightMu.Lock()
	defer s.fightMu.Unlock()
	_, ok := s.rules[strings.ToLower(s.npcNameOf(npc))]
	return ok
}

// engaged reports whether the player is in a fight a rule may
// read: one touched within idleTicks. Caller holds fightMu.
func (s *state) engagedLocked(p *game.Player, now int64) bool {
	last, ok := s.lastFought[p]
	return ok && now-last <= idleTicks
}

// recordFor returns the player's fight record against the NPC,
// starting it (or starting over after idleTicks alone).
// Caller holds fightMu.
func (s *state) recordForLocked(p *game.Player, npc *game.NPC) *fightRecord {
	if s.fights == nil {
		s.fights = map[*game.NPC]*fightSet{}
	}
	set := s.fights[npc]
	if set == nil {
		set = &fightSet{byPlayer: map[*game.Player]*fightRecord{}}
		s.fights[npc] = set
	}
	now := s.tick()
	if s.lastFought == nil {
		s.lastFought = map[*game.Player]int64{}
	}
	s.lastFought[p] = now
	record := set.byPlayer[p]
	if record == nil || now-record.lastTick > idleTicks {
		record = &fightRecord{startTick: now, lastTick: now}
		if set.byPlayer[p] == nil {
			set.order = append(set.order, p)
		}
		set.byPlayer[p] = record
	} else {
		record.lastTick = now
	}
	return record
}

// noteDefence credits a Defence drop since the NPC was last
// seen to the player in the hit that just resolved. Caller
// holds fightMu.
func (s *state) noteDefenceLocked(npc *game.NPC, p *game.Player) {
	level := npc.DefenceLevel()
	if s.defence == nil {
		s.defence = map[*game.NPC]*defenceSeen{}
	}
	seen := s.defence[npc]
	before := level
	var by *game.Player
	if seen != nil {
		before = seen.level
		by = seen.by
	} else if base := npc.MaxLevel(game.SkillDefence); base > 0 {
		before = base
	}
	if level < before {
		by = p
	}
	s.defence[npc] = &defenceSeen{level: level, by: by}
}

// raiseDefence catches the seen level up before a hit
// resolves, so restoration cannot hide a later drain. Caller
// holds fightMu.
func (s *state) raiseDefenceLocked(npc *game.NPC) {
	if s.defence == nil {
		s.defence = map[*game.NPC]*defenceSeen{}
	}
	level := npc.DefenceLevel()
	seen := s.defence[npc]
	if seen == nil {
		s.defence[npc] = &defenceSeen{level: level}
	} else if level > seen.level {
		seen.level = level
	}
}

// onDealt is onPlayerDealtDamage: a hit the player has queued
// on its target.
func (s *state) onDealt(event *plugins.PlayerDealtDamageEvent) {
	if event == nil || event.Player == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil || !s.watched(npc) {
		return
	}
	p := event.Player
	hit, _ := event.Hit.(*game.PendingHit)
	s.fightMu.Lock()
	defer s.fightMu.Unlock()
	s.raiseDefenceLocked(npc)
	record := s.recordForLocked(p, npc)
	attackType := ""
	if fightType := p.GetCombat().FightType(); fightType != nil &&
		fightType.BonusType >= 0 && fightType.BonusType < len(meleeAttackTypes) {
		attackType = meleeAttackTypes[fightType.BonusType]
	}
	damage := 0
	if hit != nil {
		damage = hit.TotalDamage()
	}
	record.dealt = append(record.dealt, dealtHit{
		tick:       s.tick(),
		typ:        combatTypeName(hit),
		attackType: attackType,
		special:    p.GetCombat().IsSpecialActivated(),
		weapon:     weaponID(p),
		damage:     damage,
	})
}

func prayersOf(p *game.Player) map[int]bool {
	active := map[int]bool{}
	for id := 0; id < game.PrayerCount; id++ {
		if game.PrayerActive(&p.Mobile, id) {
			active[id] = true
		}
	}
	return active
}

// lethal reports whether the queued damage reaches the NPC's
// hitpoints: a resolved hit's damage is queued, not yet taken.
func lethal(npc *game.NPC) bool {
	return npc.CurrentHitpoints() <= npc.GetCombat().HitQueue().QueuedDamage()
}

// onHitResolved is onCombatHitResolved: damage taken from
// NPCs, and the blow that kills an NPC.
func (s *state) onHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attackerNPC := event.Attacker.AsNPC()
	targetNPC := event.Target.AsNPC()
	attackerPlayer := event.Attacker.AsPlayer()
	targetPlayer := event.Target.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)

	if targetPlayer != nil && attackerNPC != nil && s.watched(attackerNPC) {
		s.fightMu.Lock()
		s.noteDefenceLocked(attackerNPC, targetPlayer)
		s.fightMu.Unlock()
	}
	if attackerPlayer != nil && targetNPC != nil && s.watched(targetNPC) {
		s.fightMu.Lock()
		s.noteDefenceLocked(targetNPC, attackerPlayer)
		s.fightMu.Unlock()
	}

	if targetPlayer != nil && attackerNPC != nil {
		damage := 0
		if hit != nil {
			damage = hit.TotalDamage()
		}
		if damage <= 0 {
			return
		}
		now := s.tick()
		watched := s.watched(attackerNPC)
		s.fightMu.Lock()
		defer s.fightMu.Unlock()
		if watched {
			s.recordForLocked(targetPlayer, attackerNPC)
		}
		// No fight a rule reads is open, so no future one
		// starts before now: nothing here is needed.
		if !s.engagedLocked(targetPlayer, now) {
			delete(s.taken, targetPlayer)
			return
		}
		if s.taken == nil {
			s.taken = map[*game.Player][]takenHit{}
		}
		log := s.taken[targetPlayer]
		stale := 0
		for stale < len(log) && now-log[stale].tick > takenHistoryTicks {
			stale++
		}
		log = append([]takenHit(nil), log[stale:]...)
		typ := combatTypeName(hit)
		onPrayer := false
		if prayer, ok := protectionPrayer[typ]; ok {
			onPrayer = game.PrayerActive(&targetPlayer.Mobile, prayer)
		}
		s.taken[targetPlayer] = append(log, takenHit{
			tick: now, npc: attackerNPC, npcName: s.npcNameOf(attackerNPC),
			typ: typ, damage: damage, onPrayer: onPrayer,
		})
		return
	}

	if attackerPlayer != nil && targetNPC != nil && s.watched(targetNPC) && lethal(targetNPC) {
		s.fightMu.Lock()
		defer s.fightMu.Unlock()
		record := s.recordForLocked(attackerPlayer, targetNPC)
		// Only the first lethal blow: a later hit landing on
		// the same tick hits a dead NPC.
		if record.killingBlow != nil {
			return
		}
		special := false
		if len(record.dealt) > 0 {
			special = record.dealt[len(record.dealt)-1].special
		}
		record.killingBlow = &killingBlow{
			tick:    s.tick(),
			typ:     combatTypeName(hit),
			special: special,
			weapon:  weaponID(attackerPlayer),
			prayers: prayersOf(attackerPlayer),
		}
	}
}

// fightSummary is what a rule reads about one player's fight
// with the NPC that just died.
type fightSummary struct {
	player      *game.Player
	npc         *game.NPC
	npcName     string
	killer      bool
	solo        bool
	ticks       int64
	dealt       []dealtHit
	hitsTaken   []takenHit
	killingBlow *killingBlow

	loweredBy   *game.Player
	finalDamage *game.HitDamage
	itemName    func(int) string
}

func (s *state) summary(p *game.Player, npc *game.NPC, record *fightRecord, event *plugins.NpcDeathEvent, loweredBy *game.Player) *fightSummary {
	s.fightMu.Lock()
	var hitsTaken []takenHit
	for _, entry := range s.taken[p] {
		if entry.tick >= record.startTick {
			hitsTaken = append(hitsTaken, entry)
		}
	}
	s.fightMu.Unlock()
	damagers := 0
	for _, damager := range event.Damagers {
		if damager != nil {
			damagers++
		}
	}
	return &fightSummary{
		player:      p,
		npc:         npc,
		npcName:     s.npcNameOf(npc),
		killer:      event.Killer == p,
		solo:        damagers <= 1,
		ticks:       s.tick() - record.startTick,
		dealt:       record.dealt,
		hitsTaken:   hitsTaken,
		killingBlow: record.killingBlow,
		loweredBy:   loweredBy,
		// The damage that took its last hitpoints: a hit, or
		// reflected damage such as Vengeance's.
		finalDamage: npc.GetCombat().HitQueue().LastAppliedHit(),
		itemName:    s.itemNameOf,
	}
}

// only reports whether every damaging hit was of these combat
// types ("MELEE", "RANGED", "MAGIC").
func (f *fightSummary) only(types ...string) bool {
	damaging := 0
	for _, hit := range f.dealt {
		if hit.damage <= 0 {
			continue
		}
		damaging++
		found := false
		for _, typ := range types {
			if hit.typ == typ {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return damaging > 0
}

// onlyMelee reports whether every hit was melee (with that
// attack type, when given: "stab", "slash", "crush").
func (f *fightSummary) onlyMelee(attackTypes ...string) bool {
	if len(f.dealt) == 0 {
		return false
	}
	for _, hit := range f.dealt {
		if hit.typ != "MELEE" {
			return false
		}
		if len(attackTypes) > 0 && hit.attackType != attackTypes[0] {
			return false
		}
	}
	return true
}

// onlySpecials reports whether every damaging hit was a
// special attack.
func (f *fightSummary) onlySpecials() bool {
	damaging := 0
	for _, hit := range f.dealt {
		if hit.damage <= 0 {
			continue
		}
		damaging++
		if !hit.special {
			return false
		}
	}
	return damaging > 0
}

// onlyWeapons reports whether every hit was dealt with one of
// these weapons (item ids; -1 is unarmed).
func (f *fightSummary) onlyWeapons(ids ...int) bool {
	if len(f.dealt) == 0 {
		return false
	}
	for _, hit := range f.dealt {
		found := false
		for _, id := range ids {
			if hit.weapon == id {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// onlyWeaponsNamed reports whether every hit was dealt with a
// weapon whose name starts so ("Verac's flail" for every
// degraded one).
func (f *fightSummary) onlyWeaponsNamed(prefix string) bool {
	if len(f.dealt) == 0 {
		return false
	}
	for _, hit := range f.dealt {
		if hit.weapon <= 0 || !strings.HasPrefix(f.itemName(hit.weapon), prefix) {
			return false
		}
	}
	return true
}

// damageTaken is the damage taken in the fight: from this NPC,
// or from NPCs of these names.
func (f *fightSummary) damageTaken(names ...string) int {
	total := 0
	for _, entry := range f.hitsTaken {
		if len(names) == 0 {
			if entry.npc == f.npc {
				total += entry.damage
			}
			continue
		}
		for _, name := range names {
			if strings.EqualFold(entry.npcName, name) {
				total += entry.damage
			}
		}
	}
	return total
}

// damageTakenOfType is the damage of this combat type taken
// in the fight, from this NPC or NPCs of these names.
func (f *fightSummary) damageTakenOfType(typ string, names ...string) int {
	total := 0
	for _, entry := range f.hitsTaken {
		if entry.typ != typ {
			continue
		}
		if len(names) == 0 {
			if entry.npc == f.npc {
				total += entry.damage
			}
			continue
		}
		for _, name := range names {
			if strings.EqualFold(entry.npcName, name) {
				total += entry.damage
			}
		}
	}
	return total
}

// damageTakenOffPrayer is the damage taken in the fight
// without the protection prayer for its combat type, from any
// NPC.
func (f *fightSummary) damageTakenOffPrayer() int {
	total := 0
	for _, entry := range f.hitsTaken {
		if !entry.onPrayer {
			total += entry.damage
		}
	}
	return total
}

// prayedAtKill reports whether the player's prayer (a
// PrayerHandler name, "PROTECT_FROM_MELEE") was on for the
// killing blow.
func (f *fightSummary) prayedAtKill(prayer string) bool {
	id, ok := prayerByName[prayer]
	return ok && f.killingBlow != nil && f.killingBlow.prayers[id]
}

// loweredDefenceLast reports whether this player was the last
// to lower the NPC's Defence (a drain still counts once
// restored).
func (f *fightSummary) loweredDefenceLast() bool {
	return f.loweredBy == f.player
}

// killedByVengeance reports whether the finishing blow was
// this player's Vengeance (cast by them, or on them by
// Vengeance Other).
func (f *fightSummary) killedByVengeance() bool {
	return f.finalDamage != nil &&
		f.finalDamage.Origin() == game.HitDamageOriginVengeance &&
		f.finalDamage.Source() == &f.player.Mobile
}

// within reports whether the fight lasted under this many
// seconds (0.6 s a tick).
func (f *fightSummary) within(seconds int) bool {
	return float64(f.ticks)*0.6 < float64(seconds)
}

// fightNpcDeath is Fights.onNpcDeath: every player who fought
// it, against its rules; then the fight is forgotten.
func (s *state) fightNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	s.ensureRules()
	s.fightMu.Lock()
	set := s.fights[npc]
	delete(s.fights, npc)
	// Read once and forgotten with the fight: an NPC reused
	// for its respawn starts clean.
	var loweredBy *game.Player
	if seen := s.defence[npc]; seen != nil {
		loweredBy = seen.by
	}
	delete(s.defence, npc)
	list := append([]fightRule(nil), s.rules[strings.ToLower(s.npcNameOf(npc))]...)
	s.fightMu.Unlock()
	if npc.Definition().Hitpoints() == 1 {
		return
	}
	if set == nil || len(list) == 0 {
		return
	}
	now := s.tick()
	for _, p := range set.order {
		record := set.byPlayer[p]
		// Left alone past idleTicks the fight was over
		// (recordFor would have started it over).
		if !p.IsRegistered() || now-record.lastTick > idleTicks {
			continue
		}
		fight := s.summary(p, npc, record, event, loweredBy)
		for _, rule := range list {
			if s.isComplete(p, rule.task.id) {
				continue
			}
			done := false
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						log.Printf("[combat-achievements] rule for %q threw: %v", rule.task.name, recovered)
					}
				}()
				done = rule.test(fight, event)
			}()
			if done {
				s.complete(p, rule.task, false)
			}
		}
	}
}
