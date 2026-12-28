package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/prayerunlocks"
)

// installPrayerUnlocksTables resolves the PrayerUnlocks
// content tables against the loaded cache definitions
// and installs them on the registered PrayerUnlocks
// plugin. It runs before hub Load (see newPluginHub):
// Register captures the shared instance, so a call after
// Load is too late for the tables. A table load failure
// fails the boot, matching loadDefinitions: a cache
// whose gameval names do not resolve is a config error,
// not a degradation. With nil defs (NoCache mode) the
// tables stay uninstalled and the plugin reads its
// no-cache default tables (the cited TS constants), so
// the prayer lock gate stays faithful without a cache —
// unlike the other content wirings, whose handlers
// degrade to no-ops, because a degraded lock gate would
// silently unlock the gated prayers.
func installPrayerUnlocksTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := prayerunlocks.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading prayerunlocks tables: %w", err)
	}
	prayerunlocks.SetTables(tables)
	return nil
}
