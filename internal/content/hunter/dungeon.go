package hunter

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dungeon.Hunter.js — the Chambers of Xeric bats (7) +
// Neypotzli moss-lizard rope trap. Citations are line
// numbers in Dungeon.Hunter.js.

// dungeonTrap is one player's lizard trap
// (Dungeon.Hunter.js rock, :59-76).
type dungeonTrap struct {
	base   *game.GameObject
	object *game.GameObject
	due    int64
}

// dungeonBat is one row of the bat table
// (Dungeon.Hunter.js bats, :7-17): NPC key, level, XP, raw
// bat item key.
type dungeonBat struct {
	npcKey  string
	level   int
	xp      float64
	itemKey string
}

// dungeonBats is the bat table (Dungeon.Hunter.js:7-17).
var dungeonBats = []dungeonBat{
	{npcKey: "GUANIC_BAT", level: 1, xp: 5, itemKey: "RAW_GUANIC_BAT_0_"},
	{npcKey: "PRAEL_BAT", level: 15, xp: 9, itemKey: "RAW_PRAEL_BAT_1_"},
	{npcKey: "GIRAL_BAT", level: 30, xp: 13, itemKey: "RAW_GIRAL_BAT_2_"},
	{npcKey: "PHLUXIA_BAT", level: 45, xp: 17, itemKey: "RAW_PHLUXIA_BAT_3_"},
	{npcKey: "KRYKET_BAT", level: 60, xp: 21, itemKey: "RAW_KRYKET_BAT_4_"},
	{npcKey: "MURNG_BAT", level: 75, xp: 25, itemKey: "RAW_MURNG_BAT_5_"},
	{npcKey: "PSYKK_BAT", level: 90, xp: 29, itemKey: "RAW_PSYKK_BAT_6_"},
}

// ensureDungeonState allocates the dungeon state map.
func (s *shared) ensureDungeonState() {
	if s.dungeonState == nil {
		s.dungeonState = &dungeonState{}
	}
	if s.dungeonState.traps == nil {
		s.dungeonState.traps = map[*game.Player]*dungeonTrap{}
	}
}

// registerDungeon wires the Dungeon hooks
// (Hunter.plugin.js:68-69): the "Rock" Trap and "Bush"
// Rustle actions. The rope-on-rock use rides the
// object-use dispatch (dungeonUse); the bat catch rides the
// catch dispatch (dungeonCatchBat, runtime.go).
func (s *shared) registerDungeon(api *plugins.Api) {
	s.ensureDungeonState()
	api.OnObjectInteractionNamed("Rock", map[string]plugins.ObjectInteractionHandler{
		"Trap": s.dungeonRock,
	})
	api.OnObjectInteractionNamed("Bush", map[string]plugins.ObjectInteractionHandler{
		"Rustle": s.dungeonRustle,
	})
}

// dungeonCatchBat is Dungeon.catchBat
// (Dungeon.Hunter.js:19-41), the dungeon step of the catch
// dispatch.
func (s *shared) dungeonCatchBat(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	var def *dungeonBat
	for i := range dungeonBats {
		if s.hunterNPCID(dungeonBats[i].npcKey) == event.NpcID {
			def = &dungeonBats[i]
			break
		}
	}
	if def == nil {
		return false
	}
	weapon := p.Equipment().GetWeapon().ID()
	if weapon != s.hunterItemID("BUTTERFLY_NET") && weapon != s.hunterItemID("MAGIC_BUTTERFLY_NET") {
		p.SendMessage("You need an equipped butterfly net to catch bats.")
		return true
	}
	if !s.available(npc) || !s.nearbyNPC(p, npc, 2) || !requireLevel(p, def.level, game.SkillHunter) {
		return true
	}
	token := npc
	s.reserve(npc)
	cancel := func() {
		if s.reserved[npc] {
			delete(s.reserved, npc)
		}
		_ = token
	}
	started := s.begin(p, 2, animNet, func() {
		cancel()
		if !s.available(npc) || !s.nearbyNPC(p, npc, 2) || !requireLevel(p, def.level, game.SkillHunter) ||
			p.Equipment().GetWeapon().ID() != weapon {
			return
		}
		if !s.exchange(p, nil, []itemAmount{{ID: s.hunterItemID(def.itemKey), Amount: 1}}, true) {
			p.Inventory().Full()
			return
		}
		s.xp(p, def.xp, "raid-bat", event.NpcID, nil)
		s.hide(npc, 10, 0)
	}, cancel)
	if !started {
		cancel()
	}
	return true
}

// dungeonOccupied reports whether a rock already has a
// lizard trap (Dungeon.Hunter.js occupied, :43-46).
func (s *shared) dungeonOccupied(object *game.GameObject) bool {
	if s.dungeonState == nil {
		return false
	}
	for _, t := range s.dungeonState.traps {
		if t.base.PrivateArea() == object.PrivateArea() && t.base.Location() == object.Location() {
			return true
		}
	}
	return false
}

// dungeonRock is Dungeon.rock (Dungeon.Hunter.js:48-76).
func (s *shared) dungeonRock(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if object.ID() != s.hunterLocID("ROCK_167") {
		return false
	}
	if !s.nearbyObject(p, object, 2) || !requireLevel(p, 20, game.SkillHunter) {
		return true
	}
	s.ensureDungeonState()
	if _, ok := s.dungeonState.traps[p]; ok || s.dungeonOccupied(object) {
		p.SendMessage("You already have a lizard trap set.")
		return true
	}
	s.begin(p, 2, animSmall, func() {
		if _, ok := s.dungeonState.traps[p]; ok {
			return
		}
		if s.dungeonOccupied(object) || !requireLevel(p, 20, game.SkillHunter) ||
			!s.exchange(p, []itemAmount{{ID: s.hunterItemID("ROPE"), Amount: 1}}, nil, true) {
			return
		}
		trap := game.NewGameObject(s.hunterLocID("LIZARD_TRAP"), object.Location(), object.Type(), object.Face(), p.PrivateArea())
		if s.deregisterObject != nil {
			s.deregisterObject(object, true)
		}
		if s.addObject != nil {
			s.addObject(trap, true)
		}
		s.dungeonState.traps[p] = &dungeonTrap{base: object, object: trap, due: s.tick + 100}
		s.players[p] = true
	}, nil)
	return true
}

// dungeonRustle is Dungeon.rustle (Dungeon.Hunter.js:78-94).
func (s *shared) dungeonRustle(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if object.ID() != s.hunterLocID("BUSH_63") {
		return false
	}
	s.ensureDungeonState()
	trap := s.dungeonState.traps[p]
	if trap == nil || !s.nearbyObject(p, object, 2) || distance(trap.object.Location(), object.Location()) > 10 {
		return true
	}
	s.begin(p, 3, animSmall, func() {
		if s.dungeonState.traps[p] != trap || !requireLevel(p, 20, game.SkillHunter) {
			return
		}
		quest := s.questStage(p, "perilous_moons")
		tail := s.hunterItemID("RAW_MOSS_LIZARD")
		if quest > 0 && !s.questComplete(p, "perilous_moons") {
			tail = s.hunterItemID("MOSS_LIZARD_TAIL")
		}
		rewards := []itemAmount{
			{ID: s.hunterItemID("ROPE"), Amount: 1},
			{ID: tail, Amount: 1},
		}
		if !s.exchange(p, nil, rewards, true) {
			p.Inventory().Full()
			return
		}
		xp := float64(level(p, game.SkillHunter)) * 0.9
		if xp > 90 {
			xp = 90
		}
		s.xp(p, xp, "moss-lizard", s.hunterNPCID("MOSS_LIZARD"), nil)
		s.dungeonRemove(p, false)
	}, nil)
	return true
}

// dungeonRemove removes a player's lizard trap
// (Dungeon.Hunter.js remove, :96-104).
func (s *shared) dungeonRemove(p *game.Player, refund bool) {
	if s.dungeonState == nil {
		return
	}
	t := s.dungeonState.traps[p]
	if t == nil {
		return
	}
	delete(s.dungeonState.traps, p)
	s.removeObject(t.object)
	if t.base != nil && s.addObject != nil {
		s.addObject(t.base, true)
	}
	if refund && !s.exchange(p, nil, []itemAmount{{ID: s.hunterItemID("ROPE"), Amount: 1}}, true) {
		s.drop(p, []itemAmount{{ID: s.hunterItemID("ROPE"), Amount: 1}}, p.Location(), p.PrivateArea())
	}
}

// cleanupDungeon is Dungeon.cleanup (Dungeon.Hunter.js:106).
func (s *shared) cleanupDungeon(p *game.Player) {
	s.dungeonRemove(p, true)
}

// processDungeon is Dungeon.process (Dungeon.Hunter.js:108-112).
func (s *shared) processDungeon() {
	if s.dungeonState == nil {
		return
	}
	for p, t := range s.dungeonState.traps {
		if s.tick >= t.due || !s.nearbyObject(p, t.object, 32) || !active(p) {
			s.dungeonRemove(p, true)
		}
	}
}

// dungeonUse is Dungeon.use (Dungeon.Hunter.js:114-118), the
// rope-on-rock step of the object-use dispatch.
func (s *shared) dungeonUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if event.ItemID != s.hunterItemID("ROPE") || event.ObjectID != s.hunterLocID("ROCK_167") {
		return false
	}
	s.dungeonRock(&plugins.ObjectInteractionEvent{Player: event.Player, Object: event.Object, ObjectID: event.ObjectID})
	return true
}
