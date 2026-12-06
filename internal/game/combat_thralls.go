package game

// Arceuus thralls: the port of
// game/content/combat/magic/ArceuusThralls.ts (110 lines) — the
// engine thrall system the Resurrect self-casts summon through
// (ArceuusSpells.ts:245-253). Content calls SummonThrall with a
// ThrallSpec; the per-thrall 1-tick task then drives the thrall
// for the caster's current Magic level in ticks: it follows the
// caster, chases the caster's NPC combat target into its attack
// distance, and hits it every 4 ticks for 0..maxHit credited to
// the caster.
//
// WORLD SEAM. A Player holds no World reference, so the world's
// TaskManager and NPC add/remove queues cross through the
// thrall wiring seam (the NpcRespawnScheduler precedent,
// npc_respawn.go): production installs it with
// World.InstallThrallWiring at boot, supplying the definition
// sources the spawn shape reads. Until that install lands,
// currentThrallWiring derives the task manager and queues from
// the NPC lifecycle wiring InstallNpcRespawnWiring already
// installs (the respawn scheduler's TaskManager and add queue,
// plus npcRemover), with no definition sources — the thrall
// then spawns on the DEFAULT definition shape. With neither
// wiring present SummonThrall reports failure and changes
// nothing: no Prayer is deducted and the previous thrall (if
// any) keeps standing, where TS deducts and replaces
// unconditionally because its spawn cannot fail.
//
// ATTRIBUTE FORM. TS stores the thrall NPC object itself under
// "arceuus:thrall" (ArceuusThralls.ts:17,37) and the task stops
// when the stored object is no longer its thrall (:51). The Go
// form stores the *NPC the same way. An NPC index cannot serve
// here: the index is assigned when the add queue drains, so a
// freshly summoned thrall has no index yet and every queued
// thrall would read as index 0.
//
// UNREGISTERED THRALL. TS returns without stopping while the
// thrall is unregistered (:57): the add queue has not drained
// yet, and the duration still counts down. The Go task keeps
// that shape for the pre-drain window, and additionally stops
// once a thrall that WAS registered leaves the world or dies
// (an external removal, or damage through a path Untargetable
// does not gate): the task then clears the attribute instead of
// ticking on until the duration runs out. Removal always goes
// through the registered guard, as TS guards its remove push
// with isRegistered (:52).

// thrallAttribute is THRALL_KEY (ArceuusThralls.ts:17): the
// player attribute holding the current thrall *NPC.
const thrallAttribute = "arceuus:thrall"

// thrallPursuitAttribute is THRALL_PURSUIT_KEY
// (ArceuusThralls.ts:18): the thrall attribute holding the
// pursuit destination Location it last routed to.
const thrallPursuitAttribute = "arceuus:thrall-pursuit"

// Thrall custom-event names (ArceuusThralls.ts:45,98,102),
// emitted through Player.EmitCustomEvent with the payload
// types below (the MagicChargeCastPayload precedent,
// combat_spells.go).
const (
	// ThrallDurationEventName carries *ThrallDurationPayload.
	ThrallDurationEventName = "magic:thrall-duration"
	// ThrallAttackEventName carries *ThrallAttackPayload.
	ThrallAttackEventName = "magic:thrall-attack"
	// ThrallMaxHitEventName carries *ThrallMaxHitPayload.
	ThrallMaxHitEventName = "magic:thrall-max-hit"
)

// ThrallSpec is one Resurrect summon's parameters
// (ArceuusThralls.summon's arguments, ArceuusThralls.ts:22):
// the thrall NPC id, the Prayer points it costs, its max hit,
// its attack distance in tiles, and its rising animation and
// impact graphic (the TS spawn pair, :40-41). A RiseAnim or
// ImpactGraphic of 0 or below plays nothing (the TS spawn
// argument omitted). AttackDistance below 1 reads as 1.
type ThrallSpec struct {
	NpcID          int
	PrayerCost     int
	MaxHit         int
	AttackDistance int
	RiseAnim       int
	ImpactGraphic  int
}

// ThrallDurationPayload is the "magic:thrall-duration" event
// (ArceuusThralls.ts:44-45): the summon's duration in ticks,
// starting at the caster's current Magic level. Content may
// change Ticks before the emit returns; the task counts down
// the changed value.
type ThrallDurationPayload struct {
	// Player is the caster.
	Player *Player
	// Ticks is the thrall's lifetime in ticks (mutable).
	Ticks int
}

// ThrallAttackPayload is the "magic:thrall-attack" event
// (ArceuusThralls.ts:97-99): one thrall attack about to land.
// Setting Cancelled suppresses the hit for this attack cycle;
// the thrall still plays its attack animation. The thrall's
// hit skips the hit-modify hooks, so this event is where
// content puts thrall immunity.
type ThrallAttackPayload struct {
	// Player is the thrall's owner.
	Player *Player
	// Thrall is the attacking thrall.
	Thrall *NPC
	// Target is the NPC being attacked.
	Target Combatant
	// Cancelled suppresses this attack's hit when set.
	Cancelled bool
}

// ThrallMaxHitPayload is the "magic:thrall-max-hit" event
// (ArceuusThralls.ts:101-102): one attack's max hit, starting
// at the spec's MaxHit. Content may change MaxHit before the
// emit returns; the hit rolls 0..MaxHit (floored at 0).
type ThrallMaxHitPayload struct {
	// Player is the thrall's owner.
	Player *Player
	// Thrall is the attacking thrall.
	Thrall *NPC
	// Target is the NPC being attacked.
	Target Combatant
	// MaxHit is this attack's max hit (mutable).
	MaxHit int
}

// thrallWiring is the world seam the thrall system runs on:
// the TaskManager per-thrall tasks schedule on, the NPC
// add/remove queues, and the definition sources the spawn
// shape reads (nil sources leave the DEFAULT shape, as in
// SpawnNPCsWithHitpointsAndDefinitions).
type thrallWiring struct {
	tasks  *TaskManager
	add    func(*NPC)
	remove func(*NPC)
	hp     NPCHitpoints
	defs   NPCDefinitionSource
}

// thrallWiringInstalled is the installed thrall wiring, or
// nil. It is set once at boot via InstallThrallWiring (or
// SetThrallWiring in tests), before the world starts ticking,
// and never changed afterwards; like the other
// coordinator-installed wiring in this package it is
// deliberately unsynchronized.
var thrallWiringInstalled *thrallWiring

// InstallThrallWiring installs the world-backed thrall wiring:
// per-thrall tasks run on the world's TaskManager and thralls
// join and leave through the world's NPC queues. hp and defs
// are the definition sources the spawn shape reads (the boot
// wiring's Store-backed sources, as installNpcSpawner
// supplies); nil sources leave thralls on the DEFAULT
// definition shape. The coordinator calls it once at boot,
// before the engine starts (the InstallNpcRespawnWiring
// precedent).
func (w *World) InstallThrallWiring(hp NPCHitpoints, defs NPCDefinitionSource) {
	thrallWiringInstalled = &thrallWiring{
		tasks: w.Tasks(),
		add:   w.QueueAddNPC,
		remove: func(n *NPC) {
			if n != nil && n.IsRegistered() {
				w.QueueRemoveNPC(n.Index)
			}
		},
		hp:   hp,
		defs: defs,
	}
}

// SetThrallWiring installs the thrall wiring directly, for
// tests. Production uses InstallThrallWiring. A nil tasks,
// add, or remove clears the install (currentThrallWiring then
// falls back to the NPC lifecycle wiring).
func SetThrallWiring(tasks *TaskManager, add, remove func(*NPC), hp NPCHitpoints, defs NPCDefinitionSource) {
	if tasks == nil || add == nil || remove == nil {
		thrallWiringInstalled = nil
		return
	}
	thrallWiringInstalled = &thrallWiring{tasks: tasks, add: add, remove: remove, hp: hp, defs: defs}
}

// currentThrallWiring returns the wiring SummonThrall runs
// on: the installed thrall wiring when present, else one
// derived from the NPC lifecycle wiring (see the file
// header), else nil.
func currentThrallWiring() *thrallWiring {
	if thrallWiringInstalled != nil {
		return thrallWiringInstalled
	}
	scheduler, ok := npcRespawnScheduler.(*taskManagerRespawnScheduler)
	if !ok || scheduler == nil || scheduler.tasks == nil || scheduler.add == nil || npcRemover == nil {
		return nil
	}
	return &thrallWiring{
		tasks: scheduler.tasks,
		add:   scheduler.add,
		remove: func(n *NPC) {
			if n != nil && n.IsRegistered() {
				npcRemover(n)
			}
		},
	}
}

// CurrentThrall returns the player's current thrall, or nil:
// the Go form of reading player.getAttribute(THRALL_KEY)
// (ArceuusThralls.ts:23). The thrall may still be queued to
// join the world; it is registered from the next cycle.
func CurrentThrall(player *Player) *NPC {
	if player == nil {
		return nil
	}
	thrall, _ := player.GetAttribute(thrallAttribute).(*NPC)
	return thrall
}

// SummonThrall summons player's thrall from spec
// (ArceuusThralls.summon, ArceuusThralls.ts:22-110): the
// previous thrall is removed, the Prayer cost is deducted,
// and the new thrall spawns at the player's tile as an
// untargetable pet that follows the player and never
// respawns, rising with its animation and impact graphic.
// The "magic:thrall-duration" event may change its lifetime
// (default: the player's current Magic level in ticks), and
// a 1-tick task drives it from there. It reports false when
// the spawn cannot happen (no world wiring, or a negative
// NPC id); nothing is deducted or removed then. Prayer
// sufficiency is the caller's gate (ArceuusSpells.ts:303-305
// checks it before the effect runs); the deduction itself
// floors at 0, as TS decreaseCurrentLevel does (:26-30).
func SummonThrall(player *Player, spec ThrallSpec) bool {
	if player == nil || spec.NpcID < 0 {
		return false
	}
	wiring := currentThrallWiring()
	if wiring == nil {
		return false
	}
	if spec.AttackDistance < 1 {
		spec.AttackDistance = 1
	}
	// The previous thrall leaves before the new one spawns
	// (ArceuusThralls.ts:23-24). Its task sees the attribute
	// change on its next tick and stops.
	if previous := CurrentThrall(player); previous != nil && previous.IsRegistered() {
		wiring.remove(previous)
	}
	if spec.PrayerCost > 0 {
		player.Skills().DecreaseCurrentLevel(SkillPrayer, spec.PrayerCost, 0)
	}
	thrall := newThrallNPC(player, spec, wiring)
	player.SetAttribute(thrallAttribute, thrall)
	wiring.add(thrall)
	if spec.RiseAnim > 0 {
		thrall.PerformAnimation(spec.RiseAnim, 0)
	}
	if spec.ImpactGraphic > 0 {
		thrall.PerformGraphic(spec.ImpactGraphic, graphicHeightLow, 0)
	}
	duration := &ThrallDurationPayload{Player: player, Ticks: player.Skills().CurrentLevel(SkillMagic)}
	emitPlayerEvent(player, ThrallDurationEventName, duration)
	wiring.tasks.Schedule(newThrallTask(player, thrall, spec, duration.Ticks, wiring))
	return true
}

// RemoveThrall removes the player's current thrall, if any:
// it queues the removal and clears the attribute. The
// thrall's task stops on its next tick (the attribute no
// longer names it). A thrall still queued to join the world
// cannot be un-queued; it joins, and its task removes it on
// the following tick.
func RemoveThrall(player *Player) {
	if player == nil {
		return
	}
	thrall := CurrentThrall(player)
	player.SetAttribute(thrallAttribute, nil)
	if thrall == nil || !thrall.IsRegistered() {
		return
	}
	if wiring := currentThrallWiring(); wiring != nil {
		wiring.remove(thrall)
	} else if npcRemover != nil {
		npcRemover(thrall)
	}
}

// newThrallNPC builds the thrall NPC at the player's tile
// (ArceuusThralls.ts:31-38): the spawn-file shape the plugin
// spawner builds (cmd/server spawnnpcwiring.go, mirroring
// SpawnNPCsWithHitpointsAndDefinitions — visible, hitpoints
// from the definition clamped to the default, definition
// set, the owner's private area handed over), plus the
// thrall marks: owner, pet, untargetable, following the
// player, and skipDefaultRespawn (the Go SetSkipDefaultRespawn,
// npc_respawn.go). The caller queues it with the wiring's add.
func newThrallNPC(player *Player, spec ThrallSpec, wiring *thrallWiring) *NPC {
	thrall := NewNPC(spec.NpcID, player.Location())
	thrall.Visible = true
	hitpoints := DefaultNPCHitpoints
	if wiring.hp != nil {
		if resolved := wiring.hp(spec.NpcID); resolved > 0 {
			hitpoints = resolved
		}
	}
	thrall.SetHitpoints(hitpoints)
	if wiring.defs != nil {
		if d := wiring.defs(spec.NpcID); d != nil {
			thrall.SetDefinition(d)
		}
	}
	thrall.SetOwner(player)
	thrall.SetPet(true)
	thrall.GetCombat().SetUntargetable(true)
	// The thrall faces its attack target at any range: the
	// interaction maintenance clears an untracked interaction
	// past 2 tiles (npc.go clearInteractionIfNeeded), and the
	// thrall tracks through this task, not through combat —
	// the "interaction:keep" opt-in is the tracking guard for
	// a scripted attacker (NPC.ts:341-346). TS's thrall sets
	// the interaction every tick (:67) but not the flag, so a
	// TS ghost thrall's facing resets between task ticks;
	// the flag keeps the facing the interaction sets.
	thrall.SetKeepInteraction(true)
	thrall.SetFollowing(player)
	thrall.SetSkipDefaultRespawn(true)
	if pa := player.PrivateArea(); pa != nil {
		pa.Add(thrall)
	}
	return thrall
}

// thrallTaskState is one thrall task's countdown state: the
// remaining lifetime ticks and the in-range attack counter
// (ArceuusThralls.ts:46-47), plus whether the thrall has
// been seen registered (see the file header).
type thrallTaskState struct {
	ticks          int
	attackTicks    int
	seenRegistered bool
}

// newThrallTask returns the per-thrall 1-tick task
// (ArceuusThralls.ts:48-109: a Task subclass with delay 1).
// Returning done stops it, the Go form of this.stop().
func newThrallTask(player *Player, thrall *NPC, spec ThrallSpec, ticks int, wiring *thrallWiring) *Task {
	state := &thrallTaskState{ticks: ticks}
	task := NewTask(1, func(cycle int64) bool {
		return thrallTick(player, thrall, spec, state, wiring)
	})
	task.Name = "arceuus-thrall"
	task.Key = thrall
	return task
}

// thrallTick is one execute() of the thrall task
// (ArceuusThralls.ts:50-108). It reports done when the task
// stops: replaced, owner gone, lifetime spent, or the thrall
// itself gone or dead.
func thrallTick(player *Player, thrall *NPC, spec ThrallSpec, state *thrallTaskState, wiring *thrallWiring) (done bool) {
	state.ticks--
	if CurrentThrall(player) != thrall || !player.IsRegistered() || state.ticks <= 0 {
		if thrall.IsRegistered() {
			wiring.remove(thrall)
		}
		if CurrentThrall(player) == thrall {
			player.SetAttribute(thrallAttribute, nil)
		}
		return true
	}
	if !thrall.IsRegistered() {
		if state.seenRegistered {
			// Removed from outside: stop rather than tick
			// on with nothing to drive.
			if CurrentThrall(player) == thrall {
				player.SetAttribute(thrallAttribute, nil)
			}
			return true
		}
		// The add queue has not drained yet
		// (ArceuusThralls.ts:57).
		return false
	}
	state.seenRegistered = true
	if fighter := combatantFor(&thrall.Mobile); fighter.Hitpoints() <= 0 || fighter.Dying() {
		// Dead: the death handling owns the removal, and
		// skipDefaultRespawn keeps it from respawning. A
		// thrall at 0 hitpoints without a death sequence
		// running is removed directly.
		if !fighter.Dying() {
			wiring.remove(thrall)
		}
		if CurrentThrall(player) == thrall {
			player.SetAttribute(thrallAttribute, nil)
		}
		return true
	}

	target := thrallTarget(player)
	if target == nil {
		if thrall.GetFollowing() != &player.Mobile {
			thrall.MovementQueue().Reset(true)
			thrall.SetAttribute(thrallPursuitAttribute, nil)
			thrall.SetFollowing(player)
		}
		return false
	}
	if thrall.GetInteractingMobile() != target {
		thrall.SetMobileInteraction(target)
	}
	thrallFighter := combatantFor(&thrall.Mobile)
	targetFighter := combatantFor(target)
	if OverlapsEntities(thrallFighter, targetFighter) {
		thrall.SetFollowing(nil)
		thrall.SetAttribute(thrallPursuitAttribute, nil)
		setThrallPursuitCheckpoint(thrall, naiveEntityDestination(&thrall.Mobile, target))
		return false
	}
	if footprintGap(thrall.Location(), thrall.Size(), target.Location(), targetFighter.Size()) > spec.AttackDistance {
		thrall.SetFollowing(nil)
		destination := RangedDestination(thrallFighter, targetFighter, spec.AttackDistance)
		previous, hasPrevious := thrall.GetAttribute(thrallPursuitAttribute).(Location)
		if !hasPrevious || !previous.Equals(destination) {
			thrall.MovementQueue().applyWalkRoute(destination.X, destination.Y)
			thrall.SetAttribute(thrallPursuitAttribute, destination)
		}
		return false
	}
	if thrall.GetFollowing() != nil || thrall.HasAttribute(thrallPursuitAttribute) {
		thrall.SetFollowing(nil)
		thrall.MovementQueue().Reset(true)
		thrall.SetAttribute(thrallPursuitAttribute, nil)
	}
	state.attackTicks++
	if state.attackTicks%4 == 0 {
		thrallAttack(player, thrall, target, spec)
	}
	return false
}

// thrallTarget is the thrall's attack target: the player's
// combat target while it is a registered, targetable NPC
// with hitpoints left (ArceuusThralls.ts:58-59). Anything
// else — no target, a player target, a dead or untargetable
// NPC — leaves the thrall following its owner.
func thrallTarget(player *Player) *Mobile {
	target := player.GetCombat().Target()
	if target == nil || !target.IsRegistered() {
		return nil
	}
	fighter := combatantFor(target)
	if fighter.NPC() == nil || fighter.Hitpoints() <= 0 || isUntargetable(target) {
		return nil
	}
	return target
}

// setThrallPursuitCheckpoint steps the thrall off its target
// (MovementQueue.setPursuitCheckpoint, MovementQueue.ts:321-329,
// called at ArceuusThralls.ts:73): reset, record the
// destination, and queue it as the single checkpoint — the
// naive (unpathed) step off the target's footprint, the same
// shape NPC combat pursuit uses (combat.go:643).
func setThrallPursuitCheckpoint(thrall *NPC, destination Location) {
	queue := thrall.MovementQueue()
	if queue == nil {
		return
	}
	queue.Reset(false)
	queue.LastDestX = destination.X
	queue.LastDestY = destination.Y
	queue.SetRoute(true, false)
	if !destination.Equals(thrall.Location()) {
		queue.AddCheckpoint(destination)
	}
	queue.SyncDestinationFlagToRoute()
}

// thrallAttack lands one thrall attack (ArceuusThralls.ts:93-106):
// the attack animation, the cancel event, the max-hit event,
// and a RED hit of 0..maxHit sourced to the owner with origin
// "thrall", credited to the owner for the kill through
// addDamage when it lands. The hit is queued straight to the
// target's hit queue, past the hit-modify hooks.
func thrallAttack(player *Player, thrall *NPC, target *Mobile, spec ThrallSpec) {
	if anim := thrall.GetAttackAnim(target); anim >= 0 {
		thrall.PerformAnimation(anim, 0)
	}
	targetFighter := combatantFor(target)
	attack := &ThrallAttackPayload{Player: player, Thrall: thrall, Target: targetFighter}
	emitPlayerEvent(player, ThrallAttackEventName, attack)
	if attack.Cancelled {
		return
	}
	maxHit := &ThrallMaxHitPayload{Player: player, Thrall: thrall, Target: targetFighter, MaxHit: spec.MaxHit}
	emitPlayerEvent(player, ThrallMaxHitEventName, maxHit)
	rolled := maxHit.MaxHit
	if rolled < 0 {
		rolled = 0
	}
	targetCombat := target.GetCombat()
	hit := NewHitDamage(randomInclusive(rolled), HitMaskRed).
		SetSource(&player.Mobile).
		SetOrigin(HitDamageOriginThrall).
		OnApplied(func(damageTaken int) { targetCombat.AddDamage(&player.Mobile, damageTaken) })
	targetCombat.HitQueue().AddPendingDamage([]*HitDamage{hit})
}
