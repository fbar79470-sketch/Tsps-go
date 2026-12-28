package main

// tutorialwiring.go installs the Tutorial Island world seams
// (Phase 102): the NPC list for hint arrows, the world spawn
// for complete(), and the members-world flag.

import (
	"osrs-go-server/internal/content/tutorialisland"
	"osrs-go-server/internal/game"
)

func installTutorialWiring(world *game.World, membersWorld bool) {
	tutorialisland.SetWorldSeams(world.NPCs().All, world.Spawn(), membersWorld)
}
