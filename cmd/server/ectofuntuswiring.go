package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/ectofuntus"
)

// installEctofuntusTables resolves the Ectofuntus content
// tables against the loaded cache definitions and
// installs them on the registered Ectofuntus plugin. It
// runs before hub Load (see newPluginHub): Register
// captures the shared instance, so a call after Load is
// too late for the tables. A table load failure fails the
// boot, matching loadDefinitions: a cache whose gameval
// names do not resolve is a config error, not a
// degradation. With nil defs (NoCache mode) the tables
// stay uninstalled and every Ectofuntus handler degrades
// to a fall-through, the same no-definitions degradation
// as the rest of the server (the prayer wiring shape).
func installEctofuntusTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := ectofuntus.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading ectofuntus tables: %w", err)
	}
	ectofuntus.SetTables(tables)
	return nil
}
