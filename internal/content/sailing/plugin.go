// The plugin value: name and description from Sailing.plugin.js,
// registering the ported sub-units in its order (the ones NOT
// STARTED — the boat selection, the helm, the shipyard, cargo,
// port tasks, sea combat, charting and the rest — come into
// this Register as they port).
package sailing

import (
	"tsps-go/internal/plugins"
)

// Plugin is the registered Sailing plugin value.
var Plugin = plugins.Plugin{
	Name:        "Sailing",
	Description: "Sailing boats, travel, shipyards, crews, port tasks, sea charting and combat.",
	Register: func(api *plugins.Api) {
		registerGangplank(api)
		registerCommands(api)
	},
}

func init() {
	plugins.Register(Plugin)
}
