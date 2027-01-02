package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 204 gap fix: Sorceress's Garden answers the Osman
// help status/helped events (minigame-teleport gate,
// Prince Ali menu, Contact sq'irk line).

type osmanStatus204 struct {
	Player *game.Player
	Asked  bool
}

func TestOsmanHelp204(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{SorceresssGardenPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p, _ := testPlayer()

	status := map[string]any{"player": p, "unlocked": false}
	hub.EmitCustomEvent("sorceress-s-garden:osman-help-status", status)
	if status["unlocked"] != false {
		t.Fatal("unlocked before Osman helped")
	}
	typed := &osmanStatus204{Player: p}
	hub.EmitCustomEvent("sorceress-s-garden:osman-help-status", typed)
	if typed.Asked {
		t.Fatal("asked before Osman helped")
	}

	// Prince Ali emits the struct shape; Contact the map.
	hub.EmitCustomEvent("sorceress-s-garden:osman-helped",
		&osmanStatus204{Player: p})
	status = map[string]any{"player": p, "unlocked": false}
	hub.EmitCustomEvent("sorceress-s-garden:osman-help-status", status)
	if status["unlocked"] != true || status["asked"] != true {
		t.Fatalf("status after helped: %v", status)
	}
	typed = &osmanStatus204{Player: p}
	hub.EmitCustomEvent("sorceress-s-garden:osman-help-status", typed)
	if !typed.Asked {
		t.Fatal("asked false after Osman helped")
	}

	other, _ := testPlayer()
	hub.EmitCustomEvent("sorceress-s-garden:osman-helped",
		map[string]any{"player": other})
	if !attrBool194(other, "sorceress-s-garden:osman-helped") {
		t.Fatal("map-shaped helped not recorded")
	}
}
