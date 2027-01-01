package smallbatch

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- BananaTree ---------------------------------------------------

const (
	bananaTreeFullID  = 2073
	bananaTreeEmptyID = 2078
	bananaRegrowTicks = 500
	bananaID          = 1963 // BANANA
)

type treeState struct {
	original   plugins.GameObject
	generation int
}

var BananaTreePlugin = plugins.Plugin{
	Name:        "BananaTree",
	Description: "Wild banana trees on Musa Point and Ape Atoll: Pick takes a banana and empties the tree stage by stage, regrowing after five minutes.",
	Register: func(api *plugins.Api) {
		instance.remember("BananaTree", api)
		api.OnObjectInteractionNamed("Banana tree", map[string]plugins.ObjectInteractionHandler{
			"Pick":   pickBanana,
			"Search": searchBananaTree,
		})
	},
}

func treeKey(loc game.Location) string {
	return strconv.Itoa(loc.X) + "," + strconv.Itoa(loc.Y) + "," + strconv.Itoa(loc.Z)
}

func privateAreaOf(obj plugins.GameObject) *game.PrivateArea {
	if concrete, ok := obj.(*game.GameObject); ok && concrete != nil {
		return concrete.PrivateArea()
	}
	return nil
}

func replaceTree(api *plugins.Api, current plugins.GameObject, newID int) plugins.GameObject {
	replacement := game.NewGameObject(newID, current.Location(), current.Type(), current.Face(), privateAreaOf(current))
	if api != nil {
		if objects := api.GetObjectManager(); objects != nil {
			objects.Deregister(current, true)
			objects.Register(replacement, true)
		}
	}
	return replacement
}

// pickBanana is upstream pickBanana: one banana, tree steps
// down a stage (2073..2077 -> next, 2078 empty), regrow to
// the spawned stage 500 ticks after the most recent pick.
func pickBanana(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	id := event.Object.ID()
	if id < bananaTreeFullID || id >= bananaTreeEmptyID {
		return false
	}
	p := event.Player
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() <= 0 {
		p.SendMessage("You don't have enough room in your inventory.")
		return true
	}
	api := instance.apis["BananaTree"]
	key := treeKey(event.Object.Location())
	if instance.trees == nil {
		instance.trees = map[string]*treeState{}
	}
	tree := instance.trees[key]
	if tree == nil {
		tree = &treeState{original: event.Object}
		instance.trees[key] = tree
	}
	tree.generation++
	generation := tree.generation
	stage := replaceTree(api, event.Object, id+1)
	if api != nil {
		if tm := api.GetTaskManager(); tm != nil {
			tm.Schedule(game.NewTask(bananaRegrowTicks, func(int64) bool {
				current := instance.trees[key]
				if current == nil || current.generation != generation {
					return true // a later pick restarted the timer
				}
				delete(instance.trees, key)
				if objects := api.GetObjectManager(); objects != nil {
					objects.Deregister(stage, true)
					objects.Register(current.original, true)
				}
				return true
			}))
		}
	}
	game.SendSound(p, game.SoundPick)
	p.Inventory().Adds(bananaID, 1)
	p.SendTypedMessage(105, "You pick a banana.", "") // ChatType.SPAM
	instance.emit("BananaTree", "banana-tree:picked", map[string]any{
		"player": p, "object": event.Object,
	})
	return true
}

// searchBananaTree is upstream searchEmptyTree.
func searchBananaTree(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if event.Object.ID() != bananaTreeEmptyID {
		return false
	}
	event.Player.SendTypedMessage(105, "There are no bananas left on the tree.", "")
	return true
}

// --- RottenTomatoCrate --------------------------------------------

// peltersVegStallShopID is "Pelters' Veg Stall" in
// data/definitions/shops.json (upstream resolves it by name
// from the same shop definitions).
const peltersVegStallShopID = 1267

var RottenTomatoCratePlugin = plugins.Plugin{
	Name:        "RottenTomatoCrate",
	Description: "Opens Pelters' Veg Stall, the rotten tomato shop, from the crates by the pillories in Varrock, Seers' Village, Yanille and Hosidius.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RottenTomatoCrate", api)
		api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
			"Buy": buyFromCrate,
		})
	},
}

// buyFromCrate is upstream buyFromCrate: all five crates
// share the stall's stock. The shop manager is resolved
// lazily (installed after hub Load; shopkeepers precedent).
func buyFromCrate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	api := instance.apis["RottenTomatoCrate"]
	if api == nil || api.Core() == nil {
		return false
	}
	manager := api.Core().ShopManager()
	if manager == nil || !manager.HasShop(peltersVegStallShopID) {
		return false
	}
	return manager.Open(event.Player, peltersVegStallShopID, true)
}
