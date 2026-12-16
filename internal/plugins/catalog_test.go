package plugins

import "testing"

// Phase 76 (WorldAdmin): hub catalog snapshot + exported value check.
func TestHubCatalog(t *testing.T) {
	hub := NewHub([]Plugin{
		{Name: "On", Register: func(api *Api) {}},
		{Name: "Off", Enabled: boolPtr(false), Register: func(api *Api) {}},
		{Name: "SwitchedOff", Register: func(api *Api) {}},
		{Name: "WithConfig", Register: func(api *Api) {}, Config: map[string]ConfigDeclaration{
			"with:rate": {Type: "number", Label: "Rate", Help: "h", Default: 1, HasDefault: true},
			"bad key":   {Type: "number", Label: "Bad", Help: "h", Default: 1, HasDefault: true},
		}},
	}, HubOptions{Switches: map[string]bool{"SwitchedOff": false}, MembersWorld: true})
	hub.Load()
	catalog := hub.Catalog()
	if len(catalog) != 4 {
		t.Fatalf("catalog = %v", catalog)
	}
	byName := map[string]CatalogPlugin{}
	for _, entry := range catalog {
		byName[entry.Name] = entry
	}
	if !byName["On"].Loaded || !byName["On"].Enabled || !byName["On"].DefaultEnabled {
		t.Errorf("On = %+v", byName["On"])
	}
	if byName["Off"].Loaded || byName["Off"].Enabled || byName["Off"].DefaultEnabled {
		t.Errorf("Off = %+v", byName["Off"])
	}
	if byName["SwitchedOff"].Enabled || byName["SwitchedOff"].Loaded {
		t.Errorf("SwitchedOff = %+v", byName["SwitchedOff"])
	}
	if len(byName["WithConfig"].Config) != 1 {
		t.Errorf("WithConfig config = %v (invalid declaration must drop)", byName["WithConfig"].Config)
	}
	if !hub.MembersWorld() {
		t.Errorf("MembersWorld false")
	}
	decl := ConfigDeclaration{Type: "number", Label: "x", Help: "h", Default: 1, HasDefault: true}
	if msg := CheckConfigValue(decl, "nope"); msg == "" {
		t.Errorf("CheckConfigValue accepted text for number")
	}
	if msg := CheckConfigValue(decl, float64(2)); msg != "" {
		t.Errorf("CheckConfigValue rejected 2: %s", msg)
	}
}
