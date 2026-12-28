package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/ralosrise"
)

// installRalosRiseTables resolves the Ralos' Rise content
// tables against the loaded cache definitions and installs
// them on the registered RalosRise plugin. It runs before
// hub Load (see newPluginHub): Register captures the shared
// instance and reads the tables for the breakable-name
// hooks, so a call after Load is too late. A table load
// failure fails the boot, matching loadDefinitions: a
// cache whose gameval names do not resolve is a config
// error, not a degradation. With nil defs (NoCache mode)
// the tables stay uninstalled and every RalosRise handler
// degrades to a no-op, the same no-definitions degradation
// as the rest of the server (the prayerwiring.go shape).
func installRalosRiseTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := ralosrise.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading ralosrise tables: %w", err)
	}
	ralosrise.SetTables(tables)
	return nil
}
