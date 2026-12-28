package magearena

import (
	"math"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// levers.go is Levers.MageArena.js: the arena lever pair and
// the sparkling pools. The bank pair (5959/5960) is handled
// with the other Wilderness levers elsewhere.
//
// - 9706 (broken-down house) teleports into the arena corridor
//   (3105,3951); 9707 back out to (3105,3956). Pull, cast, land
//   three ticks later. Teleblock still stops them.
// - Pools 2878 (statue chamber) and 2879 (bank) show a message
//   box first; only continue goes on. Jump onto the pool
//   centre, splash, land beside the counterpart pool. Pools
//   are not a teleport, so teleblock does not bar them.

const (
	arenaLeverToInside  = 9706
	arenaLeverToOutside = 9707
	bankPool            = 2878
	chamberPool         = 2879
)

type arenaLever struct {
	to     game.Location
	landed string
}

var arenaLevers = map[int]arenaLever{
	arenaLeverToInside:  {to: game.Location{X: 3105, Y: 3951, Z: 0}, landed: "... and get teleported into the arena!"},
	arenaLeverToOutside: {to: game.Location{X: 3105, Y: 3956, Z: 0}, landed: "... and get teleported out of the arena!"},
}

var poolDestinations = map[int]game.Location{
	bankPool:    {X: 2509, Y: 4689, Z: 0},
	chamberPool: {X: 2542, Y: 4718, Z: 0},
}

const (
	pullMessage = "You pull the lever..."
	poolMessage = "You step into the pool of sparkling water. You feel energy rush through your veins."
)

func leverSteps(lever arenaLever, objectTile game.Location) []agility.ObstacleStep {
	return []agility.ObstacleStep{
		agility.FaceStep(objectTile),
		agility.WaitStep(1),
		agility.AnimStep(2710, 0),
		agility.ObjAnimStep(2711),
		agility.MsgStep(pullMessage),
		agility.WaitStep(1),
		agility.AnimStep(714, 0),
		agility.GfxStep(111, 0, 92),
		agility.SoundStep(200, 0),
		agility.WaitStep(3),
		agility.TeleStep(lever.to),
		agility.MsgStep(lever.landed),
	}
}

func (s *shared) pullLever(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	lever, ok := arenaLevers[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	if agility.IsBusy(p) {
		return true
	}
	if event.ObjectID == arenaLeverToInside && !s.canUseArena(p) {
		s.refuseArena(p)
		return true
	}
	if !game.CheckTeleportReqs(p, lever.to, math.MaxInt, "") {
		return true
	}
	agility.RunObstacle(p, event.Object, leverSteps(lever, event.Location), false)
	return true
}

// poolSteps: the pool's 3x3 footprint starts on its own tile;
// the jump lands on the centre.
func poolSteps(objectID int, poolTile game.Location) []agility.ObstacleStep {
	to := poolDestinations[objectID]
	centre := game.Location{X: poolTile.X + 1, Y: poolTile.Y + 1, Z: poolTile.Z}
	return []agility.ObstacleStep{
		agility.WaitStep(1),
		agility.MoveAnimStep(centre, 741, 5, [2]int{20, 35}, 0),
		agility.WaitStep(2),
		agility.GfxStep(68, 20, 0),
		agility.AnimStep(804, 0),
		agility.SoundStep(1658, 0),
		agility.WaitStep(2),
		agility.TeleStep(to),
	}
}

func (s *shared) stepIntoPool(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if _, ok := poolDestinations[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	if agility.IsBusy(p) {
		return true
	}
	if event.ObjectID == bankPool && !s.canUseRewardChamber(p) {
		p.SendMessage("You need to defeat Kolodion before entering the chamber.")
		return true
	}
	objectID, object, poolTile := event.ObjectID, event.Object, event.Location
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, poolMessage)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			sendInterfaceRemoval(p)
			agility.RunObstacle(p, object, poolSteps(objectID, poolTile), false)
		})))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
	return true
}

func (s *shared) registerLevers(api *plugins.Api) {
	api.OnObjectInteractionNamed("Lever", map[string]plugins.ObjectInteractionHandler{
		"Pull": s.pullLever,
	})
	api.OnObjectInteractionNamed("Sparkling pool", map[string]plugins.ObjectInteractionHandler{
		"Step-into": s.stepIntoPool,
	})
}
