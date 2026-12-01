package main

import (
	"log"

	"tsps-go/internal/content/sailing"
	"tsps-go/internal/game"
)

// Sailing content wiring (phase 61): the cmd/server adapter
// between the Sailing runtime (InstallSailing, sailingwiring.go)
// and the sailing content package (internal/content/sailing).
// It is the sailing side of the installWoodcuttingTables
// precedent (woodcuttingwiring.go): the plugin Register is
// attach-only and runs before the world exists, so the data
// load and the engine registration happen here, once, after
// the runtime is created and before ticking starts.
//
// A load failure fails the boot: a missing or malformed data
// file leaves the skill without its ports and boat types, and
// every gangplank click would fall through silently. A nil
// Sailing runtime (no hub) skips the install entirely.
func installSailingContent(sailingRuntime *game.Sailing, logger *log.Logger) {
	if sailingRuntime == nil {
		return
	}
	content, err := sailing.Load("data/definitions")
	if err != nil {
		log.Fatalf("loading sailing content: %v", err)
	}
	content.Install(sailingRuntime)
	sailing.SetContent(content)
	if logger != nil {
		logger.Printf("sailing content: %d boat types, %d ports",
			len(content.Boats), len(content.Ports))
	}
}
