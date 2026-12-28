package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/museum"
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/content/upstreamdelta"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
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
	// The cache gameval name resolver (phase 78 batch 2:
	// Goblin Diplomacy's fitting actors/locs/seqs and
	// scene varbits/varps resolve by gameval name).
	quests.SetGamevalResolver(func(kind, name string) (int, bool) {
		var id int
		var ok bool
		var err error
		switch kind {
		case "npc":
			id, ok, err = defs.GetNpcId(name)
		case "loc":
			id, ok, err = defs.GetLocId(name)
		case "seq":
			id, ok, err = defs.GetSeqId(name)
		case "varbit":
			id, ok, err = defs.GetVarbitId(name)
		case "varp":
			id, ok, err = defs.GetVarpId(name)
		case "interface":
			id, ok, err = defs.GetInterfaceId(name)
		case "component":
			id, ok, err = defs.GetComponentId(name)
		}
		return id, ok && err == nil
	})
	return nil
}

// installQuestTranscriptRecord installs the transcript
// page reader (phase 78 batch 2: Goblin Diplomacy reads
// its page's variants and branches directly,
// loadTranscripts(api)[page] upstream).
func installQuestTranscriptRecord(playback *game.DialoguePlayback) {
	if playback == nil {
		return
	}
	quests.SetTranscriptRecord(playback.Record)
	museum.SetTranscriptRecord(playback.Record)
	upstreamdelta.SetTranscriptRecordBatch5C(playback.Record)
}

// installQuestWorldSeams installs the world NPC list and
// the task-manager fallback.
func installQuestWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	quests.SetWorldSeams(world.NPCs().All, world.Tasks())
	if regions := world.RegionManager(); regions != nil {
		quests.SetClippingSource(regions.GetClipping)
	}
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
