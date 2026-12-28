package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/arceuus"
)

// installArceuusResolvers installs the cache-backed
// resolvers the Arceuus content reads: the spell-name
// resolver behind the A Kingdom Divided lock (TS
// CacheDefinitions.getSpellName(-1, spellId),
// ArceuusQuestLock.plugin.js:44), the varbit-name resolver
// behind Death Charge's spellbook varbits (TS
// CacheDefinitions.getVarbitId, ArceuusSpells.ts:372), and
// the Zealot's robes piece ids behind the reanimation
// head-save roll (TS CacheDefinitions.getObjId per piece
// gameval, Reanimation.plugin.js:42). It runs before hub
// Load (see newPluginHub), with the defs loadDefinitions
// produced. With nil defs (NoCache mode) the resolvers stay
// uninstalled: every spell name reads unresolved (the lock
// does not apply, TS's missing-name return), no Death
// Charge varbit is sent, and no Zealot's piece counts (no
// head is saved) — the same no-definitions degradation as
// the rest of the server. A piece name the cache does not
// resolve is skipped the same way.
func installArceuusResolvers(defs *cache.CacheDefinitions) {
	if defs == nil {
		return
	}
	arceuus.SetSpellNameResolver(func(spellID int) (string, bool) {
		return defs.GetSpellName(-1, spellID)
	})
	arceuus.SetVarbitResolver(func(name string) (int, bool) {
		id, ok, err := defs.GetVarbitId(name)
		if err != nil {
			return 0, false
		}
		return id, ok
	})
	var zealotIDs []int
	for _, name := range arceuus.ZealotPieceGamevals {
		if id, ok, err := defs.GetObjId(name); err == nil && ok {
			zealotIDs = append(zealotIDs, id)
		}
	}
	arceuus.SetZealotPieces(zealotIDs)
}
