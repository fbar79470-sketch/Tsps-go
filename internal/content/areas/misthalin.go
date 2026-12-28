package areas

import (
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Misthalin.plugin.js: Edgeville dungeon ladder/trapdoor,
// Varrock manhole (881 closed / 882 open) to the sewers,
// Wizards' Tower basement ladders (2147/2148), and the
// Lumbridge Swamp Caves dark hole (5947) rope. Climbs ride
// ladders:climbUp / ladders:climbDown with explicit
// destinations.
var (
	mistEdgevilleLadder   = game.Location{X: 3097, Y: 9867, Z: 0}
	mistEdgevilleSurface  = game.Location{X: 3096, Y: 3468, Z: 0}
	mistEdgevilleTrapdoor = game.Location{X: 3097, Y: 3468, Z: 0}
	mistEdgevilleLanding  = game.Location{X: 3096, Y: 9867, Z: 0}
	mistManhole           = game.Location{X: 3237, Y: 3458, Z: 0}
	mistSewerLadder       = game.Location{X: 3237, Y: 9858, Z: 0}
	mistTowerLadder       = game.Location{X: 3104, Y: 3162, Z: 0}
	mistTowerBasement     = game.Location{X: 3103, Y: 9576, Z: 0}
	mistTowerLanding      = game.Location{X: 3104, Y: 9576, Z: 0}
	mistTowerSurface      = game.Location{X: 3105, Y: 3162, Z: 0}
	mistDarkHole          = game.Location{X: 3169, Y: 3172, Z: 0}
)

const (
	mistManholeClosed = 881
	mistManholeOpen   = 882
	mistLadderDown    = 2147 // LADDER_10
	mistLadderUp      = 2148 // LADDER_11
	mistDarkHoleID    = 5947
	mistRopeID        = 954
	mistRopedAttr     = "lumbridge-swamp-caves:roped"
	mistRopedVarbit   = 279
	mistRopeSound     = 1774
	mistClimbAnim     = 827
)

// mistSwampLandings: tile below the side of the hole used.
var mistSwampLandings = map[game.Location]game.Location{
	{X: 3169, Y: 3171, Z: 0}: {X: 3169, Y: 9571, Z: 0},
	{X: 3168, Y: 3172, Z: 0}: {X: 3168, Y: 9572, Z: 0},
	{X: 3170, Y: 3172, Z: 0}: {X: 3170, Y: 9572, Z: 0},
	{X: 3169, Y: 3173, Z: 0}: {X: 3167, Y: 9573, Z: 0},
	{X: 3170, Y: 3173, Z: 0}: {X: 3170, Y: 9572, Z: 0},
}

func mistSwampLanding(at game.Location) game.Location {
	if landing, ok := mistSwampLandings[at]; ok {
		return landing
	}
	return mistSwampLandings[game.Location{X: 3168, Y: 3172, Z: 0}]
}

func (s *state) mistClimb(p *game.Player, up bool, destination game.Location) {
	name := "ladders:climbDown"
	if up {
		name = "ladders:climbUp"
	}
	dest := destination
	s.emitEvent(name, &ladders.ClimbEvent{Player: p, Destination: &dest})
}

// mistManholeOpenID resolves the open variant: the transform
// list's last entry, else the paired same-named loc with
// Climb-down (881 -> 882). -1 when none.
func (s *state) mistManholeOpenID(objectID int) int {
	if s.defs != nil {
		definition := s.defs.GetObject(objectID)
		if definition == nil {
			return -1
		}
		if len(definition.Transforms) > 0 {
			openID := definition.Transforms[len(definition.Transforms)-1]
			if openID >= 0 && openID != objectID {
				return openID
			}
		}
		if paired := s.defs.GetObject(objectID + 1); paired != nil &&
			paired.Name == definition.Name {
			for _, action := range paired.Actions {
				if action == "Climb-down" {
					return objectID + 1
				}
			}
		}
		return -1
	}
	if objectID == mistManholeClosed {
		return mistManholeOpen
	}
	return -1
}

func (s *state) mistReplaceObject(event *plugins.ObjectInteractionEvent, newID int) {
	objects := s.objectManager()
	if objects == nil || event.Object == nil {
		return
	}
	replacement := game.NewGameObject(newID, event.Object.Location(),
		event.Object.Type(), event.Object.Face(), nil)
	objects.Deregister(event.Object, true)
	objects.Register(replacement, true)
}

func (s *state) mistTieRope(p *game.Player) {
	if attrBool(p, mistRopedAttr) || !p.Inventory().Contains(mistRopeID) {
		return
	}
	p.Inventory().Delete(mistRopeID, 1)
	p.SetAttribute(mistRopedAttr, true)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(mistRopedVarbit, 1)
		snd.SendSound(mistRopeSound, 1, 0)
	}
	p.PerformAnimation(mistClimbAnim, 0)
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, mistRopeID,
				"You tie the rope to the top of the hole and throw it down.")).
			Add(game.NewEndDialogue(1)))
	}
}

// MisthalinPlugin is the registered plugin value.
var MisthalinPlugin = plugins.Plugin{
	Name:        "Misthalin",
	Description: "Misthalin area interactions: the Edgeville dungeon ladder and trapdoor, Varrock's manhole to the sewers and the Wizards' Tower basement.",
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Ladder", map[string]plugins.ObjectInteractionHandler{
			"Climb-up": func(event *plugins.ObjectInteractionEvent) bool {
				switch event.Location {
				case mistEdgevilleLadder:
					shared.mistClimb(event.Player, true, mistEdgevilleSurface)
					return true
				case mistSewerLadder:
					shared.mistClimb(event.Player, true, mistManhole)
					return true
				}
				if event.ObjectID == mistLadderUp && event.Location == mistTowerBasement {
					shared.mistClimb(event.Player, true, mistTowerSurface)
					return true
				}
				return false
			},
			"Climb-down": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID == mistLadderDown && event.Location == mistTowerLadder {
					shared.mistClimb(event.Player, false, mistTowerLanding)
					return true
				}
				return false
			},
		})
		api.OnObjectInteractionNamed("Trapdoor", map[string]plugins.ObjectInteractionHandler{
			"Open": func(event *plugins.ObjectInteractionEvent) bool {
				if event.Location != mistEdgevilleTrapdoor {
					return false
				}
				shared.mistClimb(event.Player, false, mistEdgevilleLanding)
				return true
			},
		})
		api.OnObjectInteractionNamed("Manhole", map[string]plugins.ObjectInteractionHandler{
			"Open": func(event *plugins.ObjectInteractionEvent) bool {
				openID := shared.mistManholeOpenID(event.ObjectID)
				if openID < 0 || openID == event.ObjectID {
					return false
				}
				shared.mistReplaceObject(event, openID)
				event.Player.PerformAnimation(mistClimbAnim, 0)
				return true
			},
			"Close": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != mistManholeOpen || event.Location != mistManhole {
					return false
				}
				shared.mistReplaceObject(event, mistManholeClosed)
				return true
			},
			"Climb-down": func(event *plugins.ObjectInteractionEvent) bool {
				if event.Location != mistManhole {
					return false
				}
				shared.mistClimb(event.Player, false, mistSewerLadder)
				return true
			},
		})
		api.PersistAttribute(mistRopedAttr, false)
		api.OnObjectInteractionNamed("Dark hole", map[string]plugins.ObjectInteractionHandler{
			"Climb-down": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != mistDarkHoleID || event.Location != mistDarkHole {
					return false
				}
				if !attrBool(event.Player, mistRopedAttr) {
					event.Player.SendMessage(
						"There is a sheer drop below the hole. You'll need a rope to get down there.")
					return true
				}
				shared.mistClimb(event.Player, false,
					mistSwampLanding(event.Player.Location()))
				return true
			},
		})
		api.OnItemOnObjectNamed("Rope", "Dark hole",
			func(event *plugins.ItemOnObjectEvent) bool {
				if event.ObjectID != mistDarkHoleID || event.ItemID != mistRopeID ||
					event.Location != mistDarkHole {
					return false
				}
				if attrBool(event.Player, mistRopedAttr) {
					return true
				}
				p := event.Player
				if shared.prompt != nil {
					shared.prompt(p, "Attach a rope to the top of the hole?",
						"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
							shared.mistTieRope(p)
						}),
						"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
				}
				return true
			}, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event.Player != nil && attrBool(event.Player, mistRopedAttr) {
				if snd := senderOf(event.Player); snd != nil {
					snd.SendVarbit(mistRopedVarbit, 1)
				}
			}
		})
	},
}
