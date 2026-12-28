package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/skillcapes"
)

// installSkillCapesTables installs the cache definitions the
// SkillCapes units resolve gamevals, worn submenu labels and
// item names through (Phase 89). Nil in NoCache mode: ids are
// hardcoded cache-verified constants, so only the label/name
// lookups degrade fail-closed.
func installSkillCapesTables(defs *cache.CacheDefinitions) {
	skillcapes.SetDefinitions(defs)
}
