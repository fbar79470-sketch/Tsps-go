package game

import "testing"

// Region gating tests (phase 74): ActiveRegionIndex, occupant
// buckets, collection exceptions, refresh triggers, NPCsNear.

func gatingWorld() *World {
	return NewWorld(Location{X: 3222, Y: 3218, Z: 0})
}

func addGatingPlayer(w *World, name string, loc Location) *Player {
	p := NewPlayer(name, loc)
	p.Session = newFakeSession()
	w.QueueAddPlayer(p)
	w.Process()
	return p
}

func addGatingNPC(w *World, id int, loc Location) *NPC {
	n := NewNPC(id, loc)
	n.Visible = true
	w.QueueAddNPC(n)
	w.Process()
	return n
}

func TestActiveRegionIndexUpdate(t *testing.T) {
	index := NewActiveRegionIndex(1)
	p := NewPlayer("alice", Location{X: 3222, Y: 3218, Z: 0})
	snap := index.Update([]*Player{p}, func(*Player) bool { return true }, 7, 1000, nil, false)
	// Region (50,50) plus radius 1 = 9 regions.
	if len(snap.Regions) != 9 || len(snap.RegionKeys) != 9 {
		t.Fatalf("regions = %d, want 9", len(snap.Regions))
	}
	if snap.ProcessCycle != 7 || snap.UpdatedAtMs != 1000 || snap.Radius != 1 {
		t.Fatalf("snapshot header = %+v", snap)
	}
	if !index.IsLocationActive(3222, 3218, 0) {
		t.Fatal("player tile must be active")
	}
	// Two regions east (x 3350 >> 6 = 52) is outside radius 1.
	if index.IsLocationActive(3350, 3218, 0) {
		t.Fatal("tile two regions away must be inactive")
	}
	// Other plane inactive without allPlanes.
	if index.IsLocationActive(3222, 3218, 1) {
		t.Fatal("other plane must be inactive")
	}
	if got := index.LastActiveAtForLocation(3222, 3218, 0); got != 1000 {
		t.Fatalf("lastActive = %d, want 1000", got)
	}
	// Excluded player marks nothing; history prunes after 15m.
	index.Update([]*Player{p}, func(*Player) bool { return false }, 8, 2000, nil, false)
	if index.IsLocationActive(3222, 3218, 0) {
		t.Fatal("excluded player must not keep regions active")
	}
	if got := index.LastActiveAtForLocation(3222, 3218, 0); got != 1000 {
		t.Fatalf("history = %d, want 1000 retained", got)
	}
	index.Update(nil, func(*Player) bool { return true }, 9, 1000+16*60*1000, nil, false)
	if got := index.LastActiveAtForLocation(3222, 3218, 0); got != 0 {
		t.Fatalf("history after prune = %d, want 0", got)
	}
}

func TestRegionGatingFrozenAndWake(t *testing.T) {
	w := gatingWorld()
	near := addGatingNPC(w, 3036, Location{X: 3225, Y: 3218, Z: 0})
	far := addGatingNPC(w, 3036, Location{X: 2966, Y: 3370, Z: 0})
	nearTurns, farTurns := 0, 0
	near.ProcessHook = func(*NPC, int64) { nearTurns++ }
	far.ProcessHook = func(*NPC, int64) { farTurns++ }

	// No players: nobody processes.
	w.Process()
	w.Process()
	if nearTurns != 0 || farTurns != 0 {
		t.Fatalf("no-player turns near=%d far=%d, want 0/0", nearTurns, farTurns)
	}

	addGatingPlayer(w, "alice", Location{X: 3222, Y: 3218, Z: 0})
	w.Process()
	w.Process()
	if nearTurns == 0 {
		t.Fatal("near NPC must process with a player present")
	}
	if farTurns != 0 {
		t.Fatalf("far NPC turns = %d, want 0 (frozen)", farTurns)
	}

	// Teleport the player next to the far NPC: region crossing
	// refresh wakes it.
	p := w.PlayerByName("alice")
	p.SetLocation(Location{X: 2966, Y: 3372, Z: 0})
	w.Process()
	if farTurns == 0 {
		t.Fatal("far NPC must wake when the player arrives")
	}
}

func TestRegionGatingCarryover(t *testing.T) {
	w := gatingWorld()
	n := addGatingNPC(w, 3036, Location{X: 3225, Y: 3218, Z: 0})
	turns := 0
	n.ProcessHook = func(*NPC, int64) { turns++ }
	p := addGatingPlayer(w, "alice", Location{X: 3222, Y: 3218, Z: 0})
	w.Process()
	if turns == 0 {
		t.Fatal("NPC must process while active")
	}
	// Damage it, then the player leaves: HP below max is a
	// carryover disjunct, so mechanics continue.
	n.SetHitpoints(1)
	p.SetLocation(Location{X: 2966, Y: 3372, Z: 0})
	before := turns
	w.Process()
	if turns == before {
		t.Fatal("damaged NPC must keep processing via carryover")
	}
	// Heal to full: carryover drains, NPC freezes.
	n.SetHitpoints(n.Definition().Hitpoints())
	w.Process() // still in previous active set this collect? carryover reads previous set
	before = turns
	w.Process()
	w.Process()
	if turns != before {
		t.Fatalf("healed NPC turns grew %d -> %d, want frozen", before, turns)
	}
}

func TestRegionGatingCombatActivePrune(t *testing.T) {
	w := gatingWorld()
	n := addGatingNPC(w, 3036, Location{X: 2966, Y: 3370, Z: 0})
	turns := 0
	n.ProcessHook = func(*NPC, int64) { turns++ }
	// Mark combat-active with pending movement work: processed
	// despite no active region.
	w.MarkNPCCombatActive(n, true)
	n.MovementQueue().AddCheckpoint(Location{X: 2970, Y: 3370, Z: 0})
	w.Process()
	if turns == 0 {
		t.Fatal("combat-active NPC with pending work must process")
	}
	// Drain the work: next collect prunes it from the set.
	n.MovementQueue().Reset(true)
	before := turns
	w.Process()
	w.Process()
	if turns != before {
		t.Fatalf("drained combat-active NPC turns grew %d -> %d", before, turns)
	}
	if len(w.combatActiveNPCs) != 0 {
		t.Fatal("combat-active set must prune drained NPCs")
	}
}

func TestRegionOccupantBucketMoves(t *testing.T) {
	w := gatingWorld()
	n := addGatingNPC(w, 3036, Location{X: 3225, Y: 3218, Z: 0})
	if got := w.NPCsNear(Location{X: 3225, Y: 3218, Z: 0}, 2, nil); len(got) != 1 {
		t.Fatalf("NPCsNear at spawn = %d, want 1", len(got))
	}
	// Cross a map-square boundary: bucket follows.
	n.SetLocation(Location{X: 3400, Y: 3218, Z: 0})
	if got := w.NPCsNear(Location{X: 3225, Y: 3218, Z: 0}, 2, nil); len(got) != 0 {
		t.Fatalf("NPCsNear at old tile = %d, want 0", len(got))
	}
	if got := w.NPCsNear(Location{X: 3400, Y: 3218, Z: 0}, 2, nil); len(got) != 1 {
		t.Fatalf("NPCsNear at new tile = %d, want 1", len(got))
	}
	// Radius and visibility filters.
	if got := w.NPCsNear(Location{X: 3410, Y: 3218, Z: 0}, 2, nil); len(got) != 0 {
		t.Fatalf("NPCsNear out of radius = %d, want 0", len(got))
	}
	n.Visible = false
	if got := w.NPCsNear(Location{X: 3400, Y: 3218, Z: 0}, 2, nil); len(got) != 0 {
		t.Fatalf("NPCsNear invisible = %d, want 0", len(got))
	}
	n.Visible = true
	// Removal unregisters the bucket entry.
	w.QueueRemoveNPC(n.Index)
	w.Process()
	if got := w.NPCsNear(Location{X: 3400, Y: 3218, Z: 0}, 2, nil); len(got) != 0 {
		t.Fatalf("NPCsNear after removal = %d, want 0", len(got))
	}
}

func TestRegionGatingBotDoesNotWake(t *testing.T) {
	w := gatingWorld()
	n := addGatingNPC(w, 3036, Location{X: 3225, Y: 3218, Z: 0})
	turns := 0
	n.ProcessHook = func(*NPC, int64) { turns++ }
	bot := NewPlayer("bot", Location{X: 3222, Y: 3218, Z: 0})
	bot.IsBot = true // no session: unwatched bot
	w.QueueAddPlayer(bot)
	w.Process()
	w.Process()
	if turns != 0 {
		t.Fatalf("unwatched bot woke NPC: turns = %d", turns)
	}
	if w.IsLocationActive(Location{X: 3222, Y: 3218, Z: 0}) {
		t.Fatal("unwatched bot must not activate regions")
	}
}

func TestRegionGatingLogoutRefresh(t *testing.T) {
	w := gatingWorld()
	n := addGatingNPC(w, 3036, Location{X: 3225, Y: 3218, Z: 0})
	turns := 0
	n.ProcessHook = func(*NPC, int64) { turns++ }
	p := addGatingPlayer(w, "alice", Location{X: 3222, Y: 3218, Z: 0})
	w.Process()
	if turns == 0 {
		t.Fatal("NPC must process while player online")
	}
	w.QueueRemovePlayer(p.Index)
	w.Process() // removal + refresh
	before := turns
	w.Process()
	w.Process()
	if turns != before {
		t.Fatalf("NPC kept processing after logout: %d -> %d", before, turns)
	}
}
