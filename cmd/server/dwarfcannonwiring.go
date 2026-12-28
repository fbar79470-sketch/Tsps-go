package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dwarfcannon"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// installDwarfCannonWorldSeams installs the dwarf
// multicannon's world seams (the farmingwiring.go
// precedent): tasks, cycle, online players/NPCs, region
// clipping and the boat-aboard check. The NPC definition
// info installs separately, after the definition load.
func installDwarfCannonWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	dwarfcannon.SetWorldSeams(world.Tasks(), world.ProcessCycle,
		world.Players().All, world.NPCs().All, world.RegionManager(),
		func(p *game.Player) bool {
			manager := world.BoatManager()
			return manager != nil && p != nil &&
				manager.GetBoatAboard(&p.Mobile) != nil
		}, nil)
}

// installDwarfCannonNpcInfo installs the NPC name/actions
// lookup cannon targeting reads (immune names, the
// Attack option), resolved per player as the quest name
// resolver does. A nil Store installs nothing.
func installDwarfCannonNpcInfo(world *game.World, store *definition.Store) {
	if world == nil || store == nil {
		return
	}
	dwarfcannon.SetWorldSeams(world.Tasks(), world.ProcessCycle,
		world.Players().All, world.NPCs().All, world.RegionManager(),
		func(p *game.Player) bool {
			manager := world.BoatManager()
			return manager != nil && p != nil &&
				manager.GetBoatAboard(&p.Mobile) != nil
		},
		func(id int, player *game.Player) (string, []string) {
			var reader cache.VarReader
			if vars := sessionVarsReader(player); vars != nil {
				reader = objectVarReader{vars: vars}
			}
			def, ok := store.NPCForPlayer(id, reader)
			if !ok || def == nil {
				return "", nil
			}
			return def.Name(), def.Actions()
		})
}
