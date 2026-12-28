package sailing

import "osrs-go-server/internal/game"

// RegisterContent registers the boat types and docks with
// the sailing engine and installs the built spec resolver
// (SailingContent.Sailing.js:100-114 content() +
// Panel.Sailing.js:371 setSpecResolver(builtSpec)).
// cmd/server calls it after InstallSailing; with no tables
// installed (NoCache mode) it registers nothing and boats
// stay unspawnable, the no-definitions degradation.
func RegisterContent(core *game.Sailing) {
	if core == nil || plugin == nil || plugin.tables == nil {
		return
	}
	tables := plugin.tables
	for i := range tables.Boats {
		core.RegisterBoatType(boatSpec(&tables.Boats[i]))
	}
	for i := range tables.Ports {
		core.RegisterDock(sailingDock(&tables.Ports[i]))
	}
	core.SetSpecResolver(func(boat game.OwnedBoat, base game.BoatSpec) game.BoatSpec {
		return tables.builtSpec(boat, base)
	})
}

// builtSpec builds a boat as built: its parts, and on each
// hotspot its facility or the hotspot's placeholder
// (Panel.Sailing.js:346-348 builtSpec).
func (t *Tables) builtSpec(boat game.OwnedBoat, base game.BoatSpec) game.BoatSpec {
	spec := t.specFor(boat, base)
	spec.Locs = append(spec.Locs, t.hotspotLocs(&boat, false)...)
	return spec
}
