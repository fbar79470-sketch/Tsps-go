package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Combat room — the combat dummies
// (CombatRoom.Construction.js, 72 lines).
//
// Combat dummies (rsprox captures): Attach swaps the dummy
// for its NPC ("You attach the sand bag."), which takes hits
// and never falls; Detach swaps back. The NPC has the cache's
// 1,000 hitpoints, topped up every tick, and never retaliates
// (CombatRoom.Construction.js:1-10).
//
// GAP: hideFurniture/showFurniture and house.enter/leave have
// no Go form yet, so the dummy NPC stands on its furniture
// instead of replacing it, and the furniture is never hidden.
// The no-retaliate flag ("combat:no-retaliate") has no Go
// form either; the dummy is topped up every player-process
// tick (tendDummies) so it never falls, which is the
// observable half of the behaviour.

// dummyKind maps a dummy buildable key to its NPC id slot.
func dummyNPCID(ids *c2IDs, key string) int {
	if ids == nil {
		return -1
	}
	switch key {
	case "COMBAT_DUMMY":
		return ids.dummyNPC
	case "UNDEAD_COMBAT_DUMMY":
		return ids.undeadDummyNPC
	}
	return -1
}

// attachedDummy is a dummy NPC standing in for its furniture.
type attachedDummy struct {
	house *House
	key   string
}

var (
	combatRoomMu sync.Mutex
	attached     = map[*game.NPC]*attachedDummy{}
)

// attachDummy is CombatRoom.attach
// (CombatRoom.Construction.js:18-40).
func attachDummy(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	npcID := dummyNPCID(c2ids(), key)
	if npcID < 0 {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot set up the combat dummy in building mode.")
		return true
	}
	npc := spawnC2NPC(npcID, ev.Location, p)
	if npc == nil {
		return true
	}
	combatRoomMu.Lock()
	attached[npc] = &attachedDummy{house: h, key: key}
	combatRoomMu.Unlock()
	if ids := c2ids(); ids != nil {
		p.PerformAnimation(ids.dummyPickupSeq, 0)
	}
	p.SendMessage("You attach the sand bag.")
	return true
}

// detachDummy is CombatRoom.detach
// (CombatRoom.Construction.js:42-53).
func detachDummy(ev *plugins.NpcInteractionEvent) bool {
	combatRoomMu.Lock()
	d, ok := attached[ev.NPC]
	combatRoomMu.Unlock()
	if !ok {
		return false
	}
	combatRoomMu.Lock()
	delete(attached, ev.NPC)
	combatRoomMu.Unlock()
	removeC2NPC(ev.NPC)
	_ = d
	if ids := c2ids(); ids != nil {
		ev.Player.PerformAnimation(ids.dummyPickupSeq, 0)
	}
	ev.Player.SendMessage("You detach the sand bag.")
	return true
}

// tendDummies is CombatRoom.tendDummies
// (CombatRoom.Construction.js:56-60): dummies never fall —
// their hitpoints are topped up to the definition's. It runs
// on the player-process tick for the player's own house.
func tendDummies(p *game.Player) {
	h := houseFor(p)
	if h == nil {
		return
	}
	combatRoomMu.Lock()
	defer combatRoomMu.Unlock()
	for npc, d := range attached {
		if d.house != h {
			continue
		}
		max := npc.Definition().Hitpoints()
		if npc.Hitpoints < max {
			npc.SetHitpoints(max)
		}
	}
}

// registerCombatRoom wires the combat dummies
// (CombatRoom.Construction.js attachCombatRoom:62-69).
func (s *shared) registerCombatRoom(api *plugins.Api) {
	api.OnObjectInteractionNamed("Combat dummy", map[string]plugins.ObjectInteractionHandler{"Attach": attachDummy})
	api.OnObjectInteractionNamed("Undead combat dummy", map[string]plugins.ObjectInteractionHandler{"Attach": attachDummy})
	api.OnNpcInteraction("Combat dummy", map[string]plugins.NpcInteractionHandler{"Detach": detachDummy})
	api.OnNpcInteraction("Undead combat dummy", map[string]plugins.NpcInteractionHandler{"Detach": detachDummy})
	// The cache names them in colour tags; match the plain
	// names too (CombatRoom.Construction.js:67).
	api.OnNpcInteraction("<col=00ffff>Combat dummy</col>", map[string]plugins.NpcInteractionHandler{"Detach": detachDummy})
	api.OnNpcInteraction("<col=00ffff>Undead Combat dummy</col>", map[string]plugins.NpcInteractionHandler{"Detach": detachDummy})
	api.OnPlayerProcess(func(ev *plugins.PlayerProcessEvent) { tendDummies(ev.Player) })
}
