package main

// Website wiring (Phase 176): installs the public website seams.
// Highscores/account reads go straight to the save store (the same
// files the game writes on autosave/logout); password change is
// refused while online by the website handler via IsOnline, so the
// carried save cannot overwrite the new hash on logout.

import (
	"log"
	"path/filepath"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/website"
	"osrs-go-server/internal/persist"
)

func installWebsiteSeams(worldDef *config.World, adapter *worldAdapter, saves persist.SaveStore, gamePort int, mw *multiworldConfig, logger *log.Logger) {
	var worlds []website.PlayWorld
	if mw != nil && mw.worlds != nil {
		for _, w := range mw.worlds.Worlds {
			worlds = append(worlds, website.PlayWorld{
				Name: w.Name, Host: w.Host, GamePort: w.GamePort,
				Members: w.Members, Activity: w.Activity,
			})
		}
	}
	website.SetSeams(website.Seams{
		WorldName:     worldDef.Name,
		GamePort:      gamePort,
		Worlds:        worlds,
		NewsDir:       filepath.Join("data", "news"),
		PlayersOnline: adapter.onlineCount,
		ListSaves: func() ([]*persist.PlayerSave, error) {
			lister, ok := saves.(interface {
				List(persist.Profile) ([]*persist.PlayerSave, error)
			})
			if !ok {
				return nil, nil
			}
			return lister.List(persist.ProfileMain)
		},
		LoadSave: func(username string) (*persist.PlayerSave, error) {
			return saves.Load(username, persist.ProfileMain)
		},
		SaveSave: func(save *persist.PlayerSave, reason string) error {
			return saves.Save(save, reason)
		},
		IsOnline: func(username string) bool {
			return adapter.isOnline(pendingKey(username))
		},
		Logger: logger,
	})
}
