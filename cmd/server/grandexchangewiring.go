package main

import (
	"tsps-go/internal/cache"
	"tsps-go/internal/config"
	"tsps-go/internal/content/grandexchange"
	"tsps-go/internal/game"
)

// installGrandExchangeTables installs the cache definitions
// and members-world flag the GrandExchange units read
// (Phase 90): validItem / isMembers / item-set enums, and
// the 8-vs-3 offer slots. Nil defs in NoCache mode fail
// those reads closed.
func installGrandExchangeTables(worldDef *config.World, defs *cache.CacheDefinitions) {
	grandexchange.SetDefinitions(defs)
	if worldDef != nil {
		grandexchange.SetMembersWorld(worldDef.MembersWorld)
	}
}

// installGrandExchangeSaveWiring installs the persistence
// save request offers persist through (PLAYER_PERSISTENCE
// .save(player, "grand-exchange")), mirroring the
// interfaces save requester: the coordinator is only in
// scope at the installInterfacesWiring call site, not in
// newPluginHub.
func installGrandExchangeSaveWiring(coordinator *saveCoordinator) {
	if coordinator == nil {
		return
	}
	grandexchange.SetSaveRequester(func(p *game.Player, reason string) {
		coordinator.schedule(p)
	})
}
