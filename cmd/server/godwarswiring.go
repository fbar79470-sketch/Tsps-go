package main

// godwarswiring.go installs the God Wars seams (Phase 91):
// chamber spawn rows from the loaded definition store and the
// world NPC/player lists.

import (
	"tsps-go/internal/content/godwars"
	"tsps-go/internal/definition"
	"tsps-go/internal/game"
)

func installGodWarsWiring(world *game.World, store *definition.Store) {
	rows := make([]godwars.ChamberSpawn, 0)
	if store != nil {
		for _, spawn := range store.NPCSpawns() {
			rows = append(rows, godwars.ChamberSpawn{ID: spawn.ID, X: spawn.X, Y: spawn.Y, Z: spawn.Z})
		}
	}
	godwars.SetChamberSpawns(rows)
	godwars.SetWorldSeams(world.NPCs().All, world.Players().All)
}
