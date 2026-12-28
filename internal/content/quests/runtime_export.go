package quests

import "osrs-go-server/internal/plugins"

// runtime_export.go is the exported quest-registration facade
// for content outside this package (Phase 111): upstream
// MageArenaI/MageArenaII register their miniquests through
// QuestRuntime.registerQuest from the minigames plugin, so the
// Mage Arena package registers on the shared runtime the same
// way. The runtime itself stays unexported (the agility
// runner_export precedent).

// RegisterQuest registers one quest on the shared runtime
// (QuestRuntime.registerQuest): persisted stage attribute and
// the handle. Call during plugin Register, as the in-package
// quests do.
func RegisterQuest(api *plugins.Api, def QuestDef) *Quest {
	return shared.registerQuest(api, def)
}
