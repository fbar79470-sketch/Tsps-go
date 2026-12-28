package cerberus

// lair.go is Lair.Cerberus.js: the three arenas off the
// Key Master's hall, each an Area with its own Cerberus
// (the world spawns). An Iron Winch opens each arena to
// a player on a hellhound or Cerberus Slayer task and
// Peek counts who is inside; the Portcullis inside leads
// back to the winch and the hall's cave back to Taverley
// Dungeon. Cerberus sits, unattackable, while her arena
// is empty, stands when a player is in it, and when the
// last one leaves she sits again at full health with her
// summons gone. The arena is single combat.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// arena is one arena (Lair.Arena) with its Area.
type arena struct {
	state    *state
	def      arenaDef
	area     *game.Area
	cerberus *game.NPC
	fight    *fight
	fireWall []*game.GameObject
}

func newArena(s *state, def arenaDef) *arena {
	a := &arena{state: s, def: def}
	area := game.NewArea("Cerberus ("+def.name+")", []game.Boundary{def.bounds})
	area.PostEnterHook = a.postEnter
	area.PostLeaveHook = a.postLeave
	area.ProcessHook = a.process
	area.CanAttackHook = a.canAttack
	a.area = area
	return a
}

// contains reports whether a tile is in the arena.
func (a *arena) contains(at game.Location) bool {
	return a.def.bounds.Inside(at)
}

// players is the registered players inside.
func (a *arena) players() []*game.Player {
	var out []*game.Player
	for _, player := range a.area.GetPlayers() {
		if player.IsRegistered() {
			out = append(out, player)
		}
	}
	return out
}

// wake stands Cerberus for the arena's players; her
// fight starts with the first.
func (a *arena) wake() {
	npc := a.cerberus
	if npc == nil || a.fight != nil || npc.Dying || npc.CurrentHitpoints() <= 0 {
		return
	}
	a.state.tablesOrNil(func(t *Tables) {
		npc.SetNpcTransformationID(t.Attacking)
		npc.PerformAnimation(t.SeqStand, 0)
	})
	a.state.placeFireWall(a)
	a.fight = a.state.beginFight(a, npc)
}

// reset: nobody left — her summons go, she sits back
// down and heals fully.
func (a *arena) reset() {
	f := a.fight
	a.fight = nil
	if f != nil {
		f.stop()
	}
	a.state.clearFireWall(a)
	npc := a.cerberus
	if npc == nil || npc.Dying || npc.CurrentHitpoints() <= 0 {
		return
	}
	npc.GetCombat().Reset()
	a.state.tablesOrNil(func(t *Tables) {
		npc.SetNpcTransformationID(t.Sitting)
		npc.PerformAnimation(t.SeqSit, 0)
	})
	npc.SetHitpoints(npc.Definition().Hitpoints())
}

func (a *arena) postEnter(actor game.AreaActor) {
	if npc := actor.AsNPC(); npc != nil && a.state.isCerberus(npc) {
		a.cerberus = npc
		// Upstream also flags "combat:no-regen"; Go has
		// no NPC hitpoints regeneration to suppress.
	}
}

func (a *arena) postLeave(actor game.AreaActor, logout bool) {
	if npc := actor.AsNPC(); npc != nil && npc == a.cerberus {
		if a.fight != nil {
			a.fight.stop()
			a.fight = nil
		}
		a.cerberus = nil
		a.state.clearFireWall(a)
		return
	}
	player := actor.AsPlayer()
	if player == nil {
		return
	}
	if a.fight != nil {
		a.fight.forget(player)
	}
	// The leaver may still be in the member list when
	// the hook runs through AreaManager; upstream checks
	// every remaining player is the leaver.
	for _, other := range a.players() {
		if other != player {
			return
		}
	}
	a.reset()
}

// process runs her fight once per tick, off her own
// area processing.
func (a *arena) process(actor game.AreaActor) {
	if actor.AsNPC() != a.cerberus || a.cerberus == nil {
		return
	}
	players := a.players()
	if len(players) > 0 && a.fight == nil {
		a.wake()
	}
	if a.fight != nil {
		a.fight.tick(players)
	}
}

// canAttack: souls are unattackable; Cerberus only for a
// player on task, and only once she stands.
func (a *arena) canAttack(attacker, target game.AreaActor, method any) *bool {
	no := false
	if npc := target.AsNPC(); npc != nil && a.state.isSoul(npc) {
		return &no
	}
	player := attacker.AsPlayer()
	if player == nil || target.AsNPC() != a.cerberus {
		return nil
	}
	if a.fight == nil {
		return &no
	}
	if !a.state.onTask(player, a.cerberus) {
		player.SendMessage(noTaskMessage)
		return &no
	}
	return nil
}

func (s *state) tablesOrNil(fn func(*Tables)) {
	if s.tables != nil {
		fn(s.tables)
	}
}

func (s *state) arenaAt(at game.Location) *arena {
	for _, a := range s.arenas {
		if a.contains(at) {
			return a
		}
	}
	return nil
}

func (s *state) arenaOfWinch(at game.Location) *arena {
	for _, a := range s.arenas {
		if a.def.winch.X == at.X && a.def.winch.Y == at.Y {
			return a
		}
	}
	return nil
}

// --- The hall

// turnWinch: into the arena, for a player on task. A
// league character carrying the echo orb is asked first
// ("echo-boss:entry"); the task rule stays.
func (s *state) turnWinch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	a := s.arenaOfWinch(event.Location)
	if a == nil {
		return false
	}
	player := event.Player
	if !s.mayEnter(player, a) {
		return true
	}
	// The menu's No comes later, so it asks for the task again.
	entry := &EchoEntryEvent{
		Player: player,
		Boss:   "cerberus",
		Enter: func() {
			if s.mayEnter(player, a) {
				game.MovePlayerTo(player, a.def.entry)
			}
		},
	}
	s.emitEvent("echo-boss:entry", entry)
	if !entry.Handled {
		entry.Enter()
	}
	return true
}

// mayEnter reports whether the arena lets this player in
// now: Cerberus there and the player on task, else the
// refusal.
func (s *state) mayEnter(player *game.Player, a *arena) bool {
	if a.cerberus != nil && s.onTask(player, a.cerberus) {
		return true
	}
	player.SendMessage(noTaskMessage)
	return false
}

func (s *state) peekWinch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	a := s.arenaOfWinch(event.Location)
	if a == nil {
		return false
	}
	switch count := len(a.players()); {
	case count == 0:
		event.Player.SendMessage(peekEmptyMsg)
	case count == 1:
		event.Player.SendMessage(peekOneMsg)
	default:
		event.Player.SendMessage(fmt.Sprintf("%d adventurers are inside the cave.", count))
	}
	return true
}

// leaveArena: the portcullis inside an arena leads back
// out beside its winch.
func (s *state) leaveArena(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s.tables == nil {
		return false
	}
	if event.ObjectID != s.tables.Portcullis {
		return false
	}
	a := s.arenaAt(event.Location)
	if a == nil {
		return false
	}
	game.MovePlayerTo(event.Player, a.def.outside)
	return true
}

// leaveLair: the hall's cave goes back to Taverley
// Dungeon's hellhounds.
func (s *state) leaveLair(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s.tables == nil {
		return false
	}
	for _, cave := range s.tables.Caves {
		if event.ObjectID == cave {
			game.MovePlayerTo(event.Player, caveExit)
			return true
		}
	}
	return false
}

// keyMasterCondition: the Key Master's transcript asks
// whether the player has a hellhound or Cerberus task.
func (s *state) keyMasterCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	var want bool
	switch event.StepID {
	case keyMasterOnTask:
		want = true
	case keyMasterNoTask:
		want = false
	default:
		return nil
	}
	onTask := false
	for _, a := range s.arenas {
		if a.cerberus != nil {
			onTask = s.onTask(event.Player, a.cerberus)
			break
		}
	}
	answer := onTask == want
	return &answer
}

// cerberusHit: a hit on Cerberus from a player off task
// does nothing (the arena refuses the attack too).
func (s *state) cerberusHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil || !s.isCerberus(npc) {
		return
	}
	player := event.Attacker.AsPlayer()
	if player == nil || s.onTask(player, npc) {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
	if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil {
		hit.UpdateTotalDamage()
	}
}
