package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/achievementdiaries"
	"osrs-go-server/internal/content/fairyrings"
	"osrs-go-server/internal/content/museum"
	_ "osrs-go-server/internal/content/sidejournaldefaults"
	"osrs-go-server/internal/content/xpreward"
)

// installAchievementDiariesTables loads the diary data file
// and installs it (plus the cache definitions Emotes and
// XpReward resolve names/enums through) before hub Load: the
// AchievementDiaries Register reads the tables to register
// the reward NPCs and legacy attribute keys. With nil defs
// (NoCache mode, tests) the tables stay uninstalled and the
// diary handlers degrade to no-ops, the fletching precedent.
func installAchievementDiariesTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	_ = worldDef
	achievementdiaries.SetCacheDefinitions(defs)
	xpreward.SetCacheDefinitions(defs)
	museum.SetCacheDefinitions(defs)
	fairyrings.SetCacheDefinitions(defs)
	if defs == nil {
		return nil
	}
	tables, err := achievementdiaries.Load(achievementdiaries.DefaultPath)
	if err != nil {
		return fmt.Errorf("loading achievement diary tables: %w", err)
	}
	achievementdiaries.SetTables(tables)
	return nil
}
