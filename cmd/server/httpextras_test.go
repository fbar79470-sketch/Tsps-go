package main

import (
	"strings"
	"testing"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestHTTPExtrasEndpoints(t *testing.T) {
	hub := plugins.NewHub(nil, plugins.HubOptions{})
	worldDef := &config.World{Zones: []config.Zone{
		{MinX: 1, MaxX: 2, MinY: 3, MaxY: 4, Z: 0, Tags: []string{"multi-combat"}, Bounded: true},
		{Tags: []string{"multi-combat"}},
		{MinX: 5, MaxX: 6, MinY: 7, MaxY: 8, Tags: []string{"pvp"}, Bounded: true},
	}}
	installHTTPExtras(hub, worldDef, nil, nil)
	for path, want := range map[string]string{
		"/api/custom-items":   "[]",
		"/api/custom-models":  "[]",
		"/api/item-alchemy":   "{}",
		"/api/league-content": `{"datasets":[],"league":null}`,
		"/api/multi-combat":   `"maxX":16383`,
	} {
		resp := hub.ResolveContentAPI("GET", path, "")
		if resp == nil || resp.Status != 200 || !strings.Contains(resp.Body, want) {
			t.Errorf("%s = %+v, want 200 containing %s", path, resp, want)
		}
	}
	if resp := hub.ResolveContentAPI("GET", "/api/custom-models/123", ""); resp.Status != 404 {
		t.Errorf("custom-models/123 = %d, want 404", resp.Status)
	}
	if resp := hub.ResolveContentAPI("POST", "/api/league-content", ""); resp.Status != 405 {
		t.Errorf("POST league-content = %d, want 405", resp.Status)
	}
}

func TestRegionsResolver(t *testing.T) {
	manager := game.NewMapRegionReplacementManager()
	if _, err := manager.ReplaceMapRegionTerrain(12850, []byte{1, 2, 3}, "test"); err != nil {
		t.Fatal(err)
	}
	resolve := regionsResolver(manager)
	ct, body, ok := resolve("/regions")
	if !ok || ct != "application/json" || string(body) != `{"regions":[12850]}` {
		t.Errorf("/regions = %q %s %v", ct, body, ok)
	}
	ct, body, ok = resolve("/regions/12850.terrain")
	if !ok || ct != "application/octet-stream" || len(body) != 3 {
		t.Errorf("terrain = %q %v %v", ct, body, ok)
	}
	if _, _, ok := resolve("/regions/9999.terrain"); ok {
		t.Error("missing terrain ok, want 404")
	}
	if _, _, ok := resolve("/regions/12850.pack"); ok {
		t.Error("terrain-only pack ok, want 404")
	}
	if _, _, ok := resolve("/regions/abc.pack"); ok {
		t.Error("bad pack ok, want 404")
	}
}
