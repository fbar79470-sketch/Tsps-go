package main

// tutorialwiring.go installs the Tutorial Island world seams
// (Phase 102): the NPC list for hint arrows, the world spawn
// for complete(), and the members-world flag.

import (
	"tsps-go/internal/content/tutorialisland"
	"tsps-go/internal/game"
)

func installTutorialWiring(world *game.World, membersWorld bool) {
	tutorialisland.SetWorldSeams(world.NPCs().All, world.Spawn(), membersWorld)
}
