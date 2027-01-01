package plugins

import "strings"

// Catalog snapshot for the WorldAdmin page (Phase 76): the Go form of
// WorldConfigCatalog.build's plugin/option listing. TS discovers
// plugin files and require()s them for metadata; Go plugins are
// compile-time values the hub already holds, so the catalog is a
// snapshot of the registered list with switch resolution applied.
// Safe to call after Load from any goroutine, like Loaded.

// CatalogPlugin is one registered plugin as the admin page shows it.
type CatalogPlugin struct {
	Name           string
	ID             string
	Description    string
	Members        bool
	DependsOn      []string
	DefaultEnabled bool
	// Enabled is the switch resolution under the hub's boot-time
	// switches (ResolveEnabled). The admin page recomputes the
	// would-be state for a proposed config separately.
	Enabled bool
	Loaded  bool
	// Config is the plugin's declared options (valid declarations
	// only, as the loader keeps them).
	Config map[string]ConfigDeclaration
}

// Catalog returns every registered plugin (loaded or not) in
// registration order. Plugins with no name and no ID are skipped,
// matching collectCandidates.
func (h *Hub) Catalog() []CatalogPlugin {
	loaded := make(map[string]int, len(h.loadedNames))
	for _, name := range h.loadedNames {
		loaded[name]++
	}
	out := make([]CatalogPlugin, 0, len(h.plugins))
	for _, p := range h.plugins {
		name, id := effectiveNameAndID(p)
		if name == "" {
			continue
		}
		deps := make([]string, 0, len(p.DependsOn))
		for _, dep := range p.DependsOn {
			if dep = strings.TrimSpace(dep); dep != "" && dep != name {
				deps = append(deps, dep)
			}
		}
		var config map[string]ConfigDeclaration
		for key, decl := range p.Config {
			if len(ValidateDeclaration(key, decl)) == 0 {
				if config == nil {
					config = map[string]ConfigDeclaration{}
				}
				config[key] = decl
			}
		}
		isLoaded := loaded[name] > 0
		if isLoaded {
			loaded[name]--
		}
		out = append(out, CatalogPlugin{
			Name:           name,
			ID:             id,
			Description:    p.Description,
			Members:        p.Members,
			DependsOn:      deps,
			DefaultEnabled: p.Enabled == nil || *p.Enabled,
			Enabled:        ResolveEnabled(h.switches, h.defaultEnabled, name, id, p.Enabled),
			Loaded:         isLoaded,
			Config:         config,
		})
	}
	return out
}

// MembersWorld reports the hub's boot-time members-world flag.
func (h *Hub) MembersWorld() bool { return h.membersWorld }

// MembersWorld reports whether this plugin is running on a
// members world (Phase 188: Wyson's mole trade and the
// members note-exchange merchants read it; upstream reads
// world.membersWorld).
func (a *Api) MembersWorld() bool {
	if a == nil || a.hub == nil {
		return false
	}
	return a.hub.MembersWorld()
}

// CheckConfigValue is checkConfigValue exported for the WorldAdmin
// plan validation: "" when value satisfies decl, else the TS error
// message.
func CheckConfigValue(decl ConfigDeclaration, value any) string {
	check := checkConfigValue(decl, value)
	if check.ok {
		return ""
	}
	return check.err
}
