package pickable

// Windmill milling (plugins/objects/Windmill.plugin.js,
// 231 lines; Tyler addition to Phase 98): Hopper > Fill puts
// grain in, Hopper controls > Operate grinds it into the
// flour bin, Flour bin > Empty fills an empty pot. The bin
// amount (0-30) and hopper contents are per-player and shared
// between windmills. The bin's empty/full appearance is the
// object transform on varbit 5325; the amount itself lives on
// the cache's count varbits (mill_flour 4920, mill_cornflour
// 4923) the client and Quest Helper read.
//
// Gap: upstream re-sends the nearest loaded flour bin after
// operating the controls (bin downstairs, controls upstairs);
// Go's ObjectManagerAPI has no map-object enumeration, so the
// operate leg sends the varbits only and the bin model
// refreshes on region reload / the Empty click (which does
// re-send its bin). Named in PHASE98_PLAN.md.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	maxFlour             = 30
	flourStateVarbit     = 5325
	flourCountVarbit     = 4920
	cornflourCountVarbit = 4923

	hopperAttribute    = "windmill:hopper"
	flourAttribute     = "windmill:flour"
	flourKindAttribute = "windmill:flour-kind"

	grainItem          = 1947
	sweetcornItem      = 5986
	potItem            = 1931
	potOfFlourItem     = 1933
	potOfCornflourItem = 7468
)

type varbitSender interface{ SendVarbit(id, value int) }
type packetSender interface{ SendPacket([]byte) }

func sendVarbit(player *game.Player, id, value int) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

func flourAmount(player *game.Player) int {
	n, ok := attributeNumber(player.GetAttribute(flourAttribute))
	if !ok {
		return 0
	}
	if n < 0 {
		return 0
	}
	if n > maxFlour {
		return maxFlour
	}
	return n
}

// attributeNumber coerces a saved attribute with the
// Number(...) | 0 rule (int, or float truncated).
func attributeNumber(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func setFlourAmount(player *game.Player, amount int) int {
	value := amount
	if value < 0 {
		value = 0
	}
	if value > maxFlour {
		value = maxFlour
	}
	player.SetAttribute(flourAttribute, value)
	// Mirror the count varbit before the state flag: the bin
	// model and Quest Helper key off these, and the kind is
	// still set here in both callers.
	countVarbit := flourCountVarbit
	if player.GetAttribute(flourKindAttribute) == "sweetcorn" {
		countVarbit = cornflourCountVarbit
	}
	sendVarbit(player, countVarbit, value)
	state := 0
	if value > 0 {
		state = 1
	}
	sendVarbit(player, flourStateVarbit, state)
	return value
}

// syncFlourOnLogin puts the saved bin count back on its
// varbits at login, as live sends it.
func syncFlourOnLogin(e *plugins.PlayerLoginEvent) {
	if e == nil || e.Player == nil {
		return
	}
	setFlourAmount(e.Player, flourAmount(e.Player))
}

// hopperContents: "grain", "sweetcorn", or "" (empty). The
// saved true reads as grain (upstream shape).
func hopperContents(player *game.Player) string {
	switch player.GetAttribute(hopperAttribute) {
	case true:
		return "grain"
	case "sweetcorn":
		return "sweetcorn"
	}
	return ""
}

func setHopper(player *game.Player, contents string) {
	switch contents {
	case "grain":
		player.SetAttribute(hopperAttribute, true)
	case "sweetcorn":
		player.SetAttribute(hopperAttribute, "sweetcorn")
	default:
		player.SetAttribute(hopperAttribute, false)
	}
}

// refreshBinObject re-sends a bin with the model its
// transform varbit now resolves to (forPlayer definition).
func (s *shared) refreshBinObject(player *game.Player, bin plugins.GameObject) {
	if player == nil || bin == nil || player.Session == nil {
		return
	}
	displayID := bin.ID()
	if objects := s.objectManager(); objects != nil {
		if def := objects.Definition(bin.ID(), player); def != nil && def.ID() > 0 {
			displayID = def.ID()
		}
	}
	loc := bin.Location()
	if sender, ok := player.Session.(packetSender); ok {
		sender.SendPacket(protocol.EncodeLocAddChange(displayID, loc.X, loc.Y, loc.Z, bin.Type(), bin.Face()))
	}
}

func fillHopper(player *game.Player) {
	if hopperContents(player) != "" {
		player.SendMessage("There is already grain in the hopper.")
		return
	}
	if !player.Inventory().ContainsNumber(grainItem) {
		player.SendMessage("You haven't got anything to fill the hopper with.")
		return
	}
	player.Inventory().DeleteNumber(grainItem, 1)
	setHopper(player, "grain")
	player.SendMessage("You put the grain in the hopper. You should now pull the lever nearby to operate the hopper.")
}

func (s *shared) fillHopperClick(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	fillHopper(e.Player)
	return true
}

// useGrainOnHopper: quest items also use the name "Grain";
// only ordinary wheat is milled. Named registration matches
// item/object names; the id check keeps quest grain out.
func (s *shared) useGrainOnHopper(e *plugins.ItemOnObjectEvent) bool {
	if e == nil || e.Player == nil || e.ItemID != grainItem {
		return false
	}
	fillHopper(e.Player)
	return true
}

func (s *shared) fillSweetcornHopper(e *plugins.ItemOnObjectEvent) {
	if e == nil || e.Player == nil || e.ItemID != sweetcornItem {
		return
	}
	// Visible object must be the Hopper.
	if objects := s.objectManager(); objects != nil {
		if def := objects.Definition(e.ObjectID, e.Player); def == nil || def.Name() != "Hopper" {
			return
		}
	} else if e.Object == nil {
		return
	}
	e.Handled = true
	if hopperContents(e.Player) != "" {
		e.Player.SendMessage("There is already grain in the hopper.")
		return
	}
	e.Player.Inventory().DeleteNumber(sweetcornItem, 1)
	setHopper(e.Player, "sweetcorn")
	e.Player.SendMessage("You put the sweetcorn in the hopper. You should now operate the controls nearby.")
}

func (s *shared) operateHopperControls(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	player := e.Player
	contents := hopperContents(player)
	if contents == "" {
		player.SendMessage("You operate the empty hopper. Nothing interesting happens.")
		return true
	}
	if flourAmount(player) >= maxFlour {
		player.SendMessage("The flour bin downstairs is full, I should empty it first.")
		return true
	}
	kind, _ := player.GetAttribute(flourKindAttribute).(string)
	if flourAmount(player) > 0 && kind != "" && kind != contents {
		player.SendMessage("The flour bin contains a different type of flour; empty it first.")
		return true
	}
	setHopper(player, "")
	player.SetAttribute(flourKindAttribute, contents)
	amount := setFlourAmount(player, flourAmount(player)+1)
	player.SendMessage("You operate the hopper. The grain slides down the chute.")
	if amount >= maxFlour {
		player.SendMessage("The flour bin downstairs is now full.")
	}
	// Nearest-bin re-send: no map enumeration in Go (gap).
	return true
}

func (s *shared) emptyFlourBin(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	player := e.Player
	if flourAmount(player) <= 0 {
		player.SendMessage("The flour bin is already empty. You need to place wheat in the hopper upstairs first.")
		return true
	}
	if !player.Inventory().ContainsNumber(potItem) {
		player.SendMessage("You need an empty pot to hold the flour in.")
		return true
	}
	player.Inventory().DeleteNumber(potItem, 1)
	isCornflour := player.GetAttribute(flourKindAttribute) == "sweetcorn"
	if isCornflour {
		player.Inventory().Adds(potOfCornflourItem, 1)
	} else {
		player.Inventory().Adds(potOfFlourItem, 1)
	}
	amount := setFlourAmount(player, flourAmount(player)-1)
	if amount <= 0 {
		player.SetAttribute(flourKindAttribute, nil)
	}
	if amount <= 0 {
		player.SendMessage("You fill a pot with the last of the flour in the bin.")
	} else {
		player.SendMessage("You fill a pot with flour from the bin.")
	}
	if !isCornflour {
		s.emitEvent("windmill:flour-collected", map[string]any{"player": player})
	}
	s.refreshBinObject(player, e.Object)
	return true
}

// WindmillPlugin is the registered Windmill plugin value.
var WindmillPlugin = plugins.Plugin{
	Name:        "Windmill",
	Description: "Windmill milling: fill the hopper with grain, operate the controls and empty the flour bin into a pot, as in Cook's Assistant.",
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.PersistAttribute(hopperAttribute)
		api.PersistAttribute(flourAttribute)
		api.PersistAttribute(flourKindAttribute)
		api.OnPlayerLogin(syncFlourOnLogin)
		api.OnObjectInteractionNamed("Hopper", map[string]plugins.ObjectInteractionHandler{
			"Fill": instance.fillHopperClick,
		})
		api.OnObjectInteractionNamed("Hopper controls", map[string]plugins.ObjectInteractionHandler{
			"Operate": instance.operateHopperControls,
		})
		api.OnObjectInteractionNamed("Flour bin", map[string]plugins.ObjectInteractionHandler{
			"Empty": instance.emptyFlourBin,
		})
		noted := false
		api.OnItemOnObjectNamed("Grain", "Hopper", instance.useGrainOnHopper, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemOnObject(instance.fillSweetcornHopper, &plugins.ItemUseFilter{Noted: &noted})
	},
}

func init() { plugins.Register(WindmillPlugin) }
