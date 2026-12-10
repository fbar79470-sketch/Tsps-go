package main

import (
	"fmt"

	"tsps-go/internal/cache"
	"tsps-go/internal/config"
	"tsps-go/internal/content/quests"
	"tsps-go/internal/definition"
	"tsps-go/internal/game"
)

// Quest wiring (Phase 68): the cache quest table (DB
// table 0) installed before hub Load, the world seams at
// world build, and the NPC definition name resolver
// after the definition load (startTranscript's
// definition name, through the player's session vars —
// the spawnnpc resolver shape).

// installQuestTables loads the quest metadata from the
// cache and installs it on the registered Quests plugin.
// A load failure fails the boot (a cache whose quest
// table does not decode is a config error). With nil
// defs (NoCache mode) the metadata stays uninstalled and
// the runtime reads an empty table: queries still
// answer, header totals read zero. The members-world
// flag rides along (Phase 72: Cook's Assistant's
// post-quest world conditions).
func installQuestTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		quests.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	metadata, err := quests.LoadMetadata(defs)
	if err != nil {
		return fmt.Errorf("loading quest metadata: %w", err)
	}
	quests.SetMetadata(metadata)
	return nil
}

// installQuestWorldSeams installs the world NPC list and
// the task-manager fallback.
func installQuestWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	quests.SetWorldSeams(world.NPCs().All, world.Tasks())
}

// installQuestNameResolver installs the NPC definition
// name resolver over the loaded Store. A nil Store
// installs nothing: startTranscript then plays only for
// a live NPC (the dialogue guard needs a name or an NPC).
func installQuestNameResolver(store *definition.Store) {
	if store == nil {
		return
	}
	quests.SetNpcNameResolver(func(id int, player *game.Player) string {
		var reader cache.VarReader
		if vars := sessionVarsReader(player); vars != nil {
			reader = objectVarReader{vars: vars}
		}
		def, ok := store.NPCForPlayer(id, reader)
		if !ok || def == nil {
			return ""
		}
		return def.Name()
	})
}
