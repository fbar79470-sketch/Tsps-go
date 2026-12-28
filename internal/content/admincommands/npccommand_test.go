package admincommands

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 67: ::npc (npcSpawnCommand + spawnNpcs +
// validateNpcSpawn, AdminCommands.plugin.js:302-371),
// ported as live-proof tooling for the immunities import
// (the real spawn set has no reachable freeze-resistant
// NPC). The fake spawner records spawns the way the
// production spawner builds them (game.NewNPC at the
// location); the fake resolver answers the validation
// facts for two ids.

type spawnRecord struct {
	id  int
	loc game.Location
}

func testRegistryNpc(t *testing.T, rightsOf func(*game.Player) int, spawns *[]spawnRecord) *game.CommandRegistry {
	t.Helper()
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{
		Logger: log.New(io.Discard, "", 0),
	})
	hub.Load()
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		*spawns = append(*spawns, spawnRecord{id: id, loc: loc})
		npc := game.NewNPC(id, loc)
		npc.Hitpoints = 10
		return npc
	})
	hub.SetNpcSpawnInfoResolver(func(id int, player *game.Player) (string, bool, bool) {
		switch id {
		case 410:
			return "Kurask", true, true
		case 9452:
			return "Parasite", false, true // no visible model
		}
		return "", false, false
	})
	reg := hub.Commands()
	if reg == nil {
		t.Fatal("hub has no command registry after Load")
	}
	reg.SetMessenger(func(p *game.Player, msg string) { p.SendMessage(msg) })
	reg.SetRightsSource(rightsOf)
	return reg
}

func TestNpcCommandSpawns(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, ownerRights, &spawns)
	p, session := testPlayer()
	if !reg.Execute(p, "npc 410") {
		t.Fatal("Execute(npc 410) returned false")
	}
	if len(spawns) != 1 || spawns[0].id != 410 || spawns[0].loc != (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatalf("spawns = %+v, want one Kurask at the player tile", spawns)
	}
	want := "Spawned 1 x Kurask (410) at 3200,3200,0."
	if len(session.gameMessages) != 1 || session.gameMessages[0] != want {
		t.Fatalf("messages = %v, want [%q]", session.gameMessages, want)
	}
}

func TestNpcCommandAmountOffsetsAndCap(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, ownerRights, &spawns)
	p, session := testPlayer()
	if !reg.Execute(p, "npc 410 25") {
		t.Fatal("Execute(npc 410 25) returned false")
	}
	if len(spawns) != 20 {
		t.Fatalf("spawns = %d, want the 20 cap", len(spawns))
	}
	// TS offset pattern: i=1 -> (+0,-1), i=2 -> (+1,-1),
	// i=3 -> (-1,+0) around the origin.
	if spawns[1].loc != (game.Location{X: 3200, Y: 3199, Z: 0}) ||
		spawns[2].loc != (game.Location{X: 3201, Y: 3199, Z: 0}) ||
		spawns[3].loc != (game.Location{X: 3199, Y: 3200, Z: 0}) {
		t.Fatalf("offset spawns = %+v", spawns[1:4])
	}
	want := "Spawned 20 of 25 x Kurask (410) at 3200,3200,0 (limit: 20 per command)."
	if len(session.gameMessages) != 1 || session.gameMessages[0] != want {
		t.Fatalf("messages = %v, want [%q]", session.gameMessages, want)
	}
}

func TestNpcCommandUsage(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, ownerRights, &spawns)
	for _, input := range []string{"npc", "npc abc", "npc -1", "npc 410 0", "npc 410 xyz"} {
		p, session := testPlayer()
		if !reg.Execute(p, input) {
			t.Fatalf("Execute(%q) returned false", input)
		}
		if len(session.gameMessages) != 1 || session.gameMessages[0] != "Usage: ::npc id [amount]" {
			t.Fatalf("%q messages = %v, want the usage line", input, session.gameMessages)
		}
	}
	if len(spawns) != 0 {
		t.Fatalf("usage paths spawned %+v", spawns)
	}
}

func TestNpcCommandNotLoaded(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, ownerRights, &spawns)
	for _, input := range []string{"npc 9999", "npc 65536"} {
		p, session := testPlayer()
		if !reg.Execute(p, input) {
			t.Fatalf("Execute(%q) returned false", input)
		}
		if len(session.gameMessages) != 1 {
			t.Fatalf("%q messages = %v, want one refusal", input, session.gameMessages)
		}
	}
	if len(spawns) != 0 {
		t.Fatalf("refusal paths spawned %+v", spawns)
	}
	p, session := testPlayer()
	reg.Execute(p, "npc 9999")
	want := "NPC 9999 is not loaded in this world. For custom NPCs, save your changes, restart the world and reconnect, then try again."
	if session.gameMessages[0] != want {
		t.Fatalf("refusal = %q, want %q", session.gameMessages[0], want)
	}
}

func TestNpcCommandNoVisibleModel(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, ownerRights, &spawns)
	p, session := testPlayer()
	if !reg.Execute(p, "npc 9452") {
		t.Fatal("Execute(npc 9452) returned false")
	}
	if len(session.gameMessages) != 2 {
		t.Fatalf("messages = %v, want success + model warning", session.gameMessages)
	}
	want := "NPC 9452 is registered, but its current form has no visible model. Check the NPC's models and transforms."
	if session.gameMessages[1] != want {
		t.Fatalf("warning = %q, want %q", session.gameMessages[1], want)
	}
}

func TestNpcCommandRightsGate(t *testing.T) {
	var spawns []spawnRecord
	reg := testRegistryNpc(t, adminRights, &spawns)
	p, session := testPlayer()
	reg.Execute(p, "npc 410")
	if len(spawns) != 0 {
		t.Fatalf("administrator spawned %+v; ::npc is OWNER in TS", spawns)
	}
	for _, msg := range session.gameMessages {
		if msg == "Spawned 1 x Kurask (410) at 3200,3200,0." {
			t.Fatal("administrator received the success message")
		}
	}
}
