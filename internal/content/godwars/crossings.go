package godwars

// crossings.go is Crossings.GodWars.js: the four gods'
// entrances off the dungeon's main hall.

import (
	"sort"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// bangDoor is the Bandos gong door: 70 Strength and a hammer
// to bang it open from the east.
func (s *state) bangDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	if agility.IsBusy(player) {
		return true
	}
	east, west := bandosDoorEast, bandosDoorWest
	if player.Location().X < east.X {
		agility.RunObstacle(player, event.Object, []agility.ObstacleStep{
			agility.WalkStep(east),
		}, false)
		return true
	}
	if skillLevel(player, game.SkillStrength) < bandosDoorStrength {
		player.SendMessage("You need a Strength level of 70 to bang on this door.")
		return true
	}
	if player.Inventory() == nil || !player.Inventory().Contains(hammerItem) {
		player.SendMessage("You need a hammer to bang on this door.")
		return true
	}
	agility.RunObstacle(player, event.Object, []agility.ObstacleStep{
		agility.WalkStep(east),
		agility.FaceDirStep("west"),
		agility.AnimStep(7214, 5),
		agility.WaitStep(2),
		agility.SoundStep(71, 0),
		agility.WalkStep(west),
	}, false)
	return true
}

// weaponName is Crossings.weaponName.
func weaponName(p *game.Player) string {
	if p == nil || p.Equipment() == nil {
		return ""
	}
	item := p.Equipment().ItemAt(game.WeaponSlot)
	if !item.IsValid() || item.ID() <= 0 {
		return ""
	}
	return p.ItemName(item.ID())
}

// grapple is the Armadyl pillar: 70 Ranged, a crossbow and a
// mithril grapple, swung across.
func (s *state) grapple(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	if agility.IsBusy(player) {
		return true
	}
	ammo := player.Equipment().ItemAt(game.AmmunitionSlot)
	hasGrapple := ammo.IsValid() && ammo.ID() == armadylGrapple
	if !hasGrapple || !strings.Contains(strings.ToLower(weaponName(player)), "crossbow") {
		player.SendMessage("You need a mithril grapple and a crossbow equipped to do that.")
		return true
	}
	if skillLevel(player, game.SkillRanged) < armadylPillarRanged {
		player.SendMessage("You need a Ranged level of 70 to do that.")
		return true
	}
	north, middle, south := armadylPillarNorth, armadylPillarMiddle, armadylPillarSouth
	start, end := north, south
	face := "south"
	if player.Location().Y <= middle.Y {
		start, end = south, north
		face = "north"
	}
	agility.RunObstacle(player, event.Object, []agility.ObstacleStep{
		agility.WalkStep(start),
		agility.FaceDirStep(face),
		agility.SpamStep("You fire your grapple at the pillar..."),
		agility.WaitStep(1),
		agility.AnimStep(6067, 6),
		agility.GfxStep(1036, 6, 82),
		agility.SoundStep(2928, 0),
		agility.SoundStep(3503, 6),
		agility.ObjAnimStep(6072),
		agility.WaitStep(3),
		agility.MoveStep(middle, [2]int{15, 29}, 1),
		agility.MoveStep(end, [2]int{0, 21}, 1),
		agility.SoundStep(2455, 0),
		agility.SpamStep("...and swing safely to the other side."),
	}, false)
	return true
}

// ropeFor is Crossings.ropeFor: a Saradomin rock's varbit and
// the tile below it.
func ropeFor(objectID int) *saradominRope {
	for i := range saradominRopes {
		if saradominRopes[i].id == objectID {
			return &saradominRopes[i]
		}
	}
	return nil
}

func ropeTied(p *game.Player, rope *saradominRope) bool {
	return p.GetAttribute(ropeAttribute(rope.varbit)) == true
}

// tieRope is Crossings.tieRope.
func (s *state) tieRope(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	rope := ropeFor(event.ObjectID)
	if rope == nil {
		return false
	}
	if ropeTied(player, rope) {
		return s.climbRope(event)
	}
	if skillLevel(player, game.SkillAgility) < ropeAgility {
		player.SendMessage("You need an Agility level of 70 to do that.")
		return true
	}
	if player.Inventory() == nil || !player.Inventory().Contains(ropeItem) {
		player.SendMessage("You need a rope to climb down here.")
		return true
	}
	player.Inventory().Delete(ropeItem, 1)
	player.PerformAnimation(climbAnim, 0)
	game.SendSound(&player.Mobile, game.NewSound(2548, 1, 0, 0))
	player.SetAttribute(ropeAttribute(rope.varbit), true)
	sendVarbit(player, rope.varbit, 1)
	return true
}

// climbRope is Crossings.climbRope.
func (s *state) climbRope(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	rope := ropeFor(event.ObjectID)
	if rope == nil {
		return false
	}
	if !ropeTied(player, rope) {
		return s.tieRope(event)
	}
	if agility.IsBusy(player) {
		return true
	}
	agility.RunObstacle(player, event.Object, []agility.ObstacleStep{
		agility.AnimStep(climbAnim, 0),
		agility.MsgStep("You climb down the rope."),
		agility.WaitStep(1),
		agility.TeleStep(rope.down),
	}, true)
	return true
}

// swim is the Zamorak bridge: 70 Hitpoints to swim under it,
// Prayer drained on the way in.
func (s *state) swim(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	if agility.IsBusy(player) {
		return true
	}
	if skillLevel(player, game.SkillHitpoints) < zamorakBridgeHitpoints {
		player.SendMessage("You need a Hitpoints level of 70 to swim under this bridge.")
		return true
	}
	south, southWater := zamorakBridgeSouth, zamorakBridgeSouthW
	north, northWater := zamorakBridgeNorth, zamorakBridgeNorthW
	steps := []agility.ObstacleStep{}
	if player.Location().Y <= south.Y {
		steps = append(steps,
			agility.FaceDirStep("north"),
			agility.WaitStep(2),
			agility.TeleStep(southWater),
			agility.AnimStep(6993, 0),
			agility.SoundStep(3862, 0),
			agility.WaitStep(5),
			agility.TeleStep(north),
			agility.MsgStep("Dripping, you climb out of the water."),
			agility.MsgStep("The extreme evil of this area leaves your Prayer drained."),
			agility.RunStep(func(p *game.Player) {
				if skills := p.Skills(); skills != nil {
					skills.SetCurrentLevels(game.SkillPrayer, 0)
					skills.UpdateSkill(game.SkillPrayer)
				}
			}),
		)
	} else {
		steps = append(steps,
			agility.FaceDirStep("south"),
			agility.WaitStep(2),
			agility.TeleStep(northWater),
			agility.AnimStep(6993, 0),
			agility.SoundStep(3862, 0),
			agility.WaitStep(5),
			agility.TeleStep(south),
			agility.MsgStep("Dripping, you climb out of the water."),
		)
	}
	agility.RunObstacle(player, event.Object, steps, false)
	return true
}

func (s *state) attachCrossings(api *plugins.Api) {
	api.OnObjectFirstClick([]int{bandosDoorID}, s.bangDoor)
	api.OnObjectFirstClick([]int{armadylPillarID}, s.grapple)
	ropeIDs := make([]int, 0, len(saradominRopes))
	for _, rope := range saradominRopes {
		ropeIDs = append(ropeIDs, rope.id)
		api.PersistAttribute(ropeAttribute(rope.varbit))
	}
	sort.Ints(ropeIDs)
	api.OnObjectFirstClick(ropeIDs, s.tieRope)
	api.OnObjectSecondClick(ropeIDs, s.climbRope)
	api.OnObjectFirstClick([]int{zamorakBridgeID}, s.swim)
}
