package guilds

import (
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// CooksGuild (areas/CooksGuild.plugin.js): the Varrock guild
// door (32 Cooking + chef's hat / cape / Varrock armour, head
// chef refusals) and the bank room door (hard Varrock diary
// or 99 Cooking). Leaving either is never stopped.
const (
	cooksRequiredLevel = 32
	cooksBankLevel     = 99
	cooksInsideFromY   = 3444 // guild north of the door; its tile is outside
	cooksDoorSound     = 62
	cooksOpenTicks     = 2
	cooksCloseTicks    = 2
	guildWalkAnim      = 819
	cooksOpenRotation  = 2

	chefDoorID     = 24958 // chefdoor
	chefDoorOpenID = 24959 // chefdoor_open
	cooksBankDoor  = 10045 // fai_varrock_cook_guild_door
	inviswallID    = 38848 // inviswall
	headChefID     = 2658

	cooksNoHatVariant    = "standard-dialogue-trying-to-open-the-door-without-a-chef-s-hat-a-skillcape-of-cooking-or-varrock-armour-3"
	cooksLowNoHatVariant = "standard-dialogue-trying-to-open-the-door-with-below-32-cooking-and-without-a-chef-s-hat"
	cooksLowHatVariant   = "standard-dialogue-trying-to-open-the-door-with-below-32-cooking-with-a-chef-s-hat"
	cooksBankRefusal     = "Only those who have completed the hard Varrock Diary or have 99 Cooking may enter."
)

var (
	cooksHats          = regexp.MustCompile(`(?i)^(?:golden )?chef's hat$|^cooking hood$|max hood$`)
	cooksVarrockArmour = regexp.MustCompile(`(?i)^varrock armour [34]$`)
)

// cooksDressed: a chef's hat, or something like that.
func (s *state) cooksDressed(player *game.Player) bool {
	return cooksHats.MatchString(wornName(player, game.HeadSlot)) ||
		cooksVarrockArmour.MatchString(wornName(player, game.BodySlot)) ||
		s.capePerk(player, "COOKING")
}

// cooksRefusal is the head chef variant turning the player
// away, or "" when they may enter.
func (s *state) cooksRefusal(player *game.Player) string {
	current, base := skillLevels(player, game.SkillCooking)
	level := max(current, base) >= cooksRequiredLevel
	dressed := s.cooksDressed(player)
	switch {
	case level && dressed:
		return ""
	case level:
		return cooksNoHatVariant
	case dressed:
		return cooksLowHatVariant
	default:
		return cooksLowNoHatVariant
	}
}

// cooksWalkThrough walks the player through the door, one
// tile in or out, as the captures play it: sound on the
// click, two ticks later the doorway holds an invisible wall
// and the open leaf stands just inside (both sent to this
// player only) while the player steps through, two ticks
// after that the door shuts again.
func (s *state) cooksWalkThrough(player *game.Player, door plugins.GameObject) {
	doorTile := door.Location()
	inside := game.Location{X: doorTile.X, Y: cooksInsideFromY, Z: doorTile.Z}
	goingIn := player.Location().Y < cooksInsideFromY
	from := inside
	if goingIn {
		from = doorTile
	}
	sender := senderOf(player)
	if sender != nil {
		sender.SendSound(cooksDoorSound, 1, 0)
	}
	if q := player.MovementQueue(); q != nil {
		q.SetBlockMovement(true)
		q.Reset(true)
	}
	s.later("CooksGuildDoor", cooksOpenTicks, func() {
		if player.Location() != from {
			game.MovePlayerTo(player, from)
		}
		if sender != nil {
			sender.SendObject(inviswallID, doorTile.X, doorTile.Y, doorTile.Z, door.Type(), door.Face())
			sender.SendObject(chefDoorOpenID, inside.X, inside.Y, inside.Z, door.Type(), cooksOpenRotation)
		}
		direction, dy := 2, -1
		if goingIn {
			direction, dy = 0, 1
		}
		s.forceMove(player, 1, &game.ForceMovement{
			Start: from, Delta: game.Location{Y: dy},
			Speed: 0, ReverseSpeed: 30, Direction: direction, Animation: guildWalkAnim,
		})
		s.later("CooksGuildDoorClose", cooksCloseTicks, func() {
			if q := player.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
			if sender != nil {
				sender.SendObjectRemoval(inside.X, inside.Y, inside.Z, door.Type(), cooksOpenRotation)
				sender.SendObject(door.ID(), doorTile.X, doorTile.Y, doorTile.Z, door.Type(), door.Face())
			}
		})
	})
}

func (s *state) cooksOpenDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	entering := player.Location().Y < cooksInsideFromY
	if entering {
		if variant := s.cooksRefusal(player); variant != "" {
			s.startDialogue(player, headChefID, variant)
			return true
		}
	}
	s.cooksWalkThrough(player, event.Object)
	return true
}

func (s *state) cooksCanUseBank(player *game.Player) bool {
	_, base := skillLevels(player, game.SkillCooking)
	if base >= cooksBankLevel {
		return true
	}
	return s.diaryComplete(player, "varrock", "hard")
}

// cooksWalkThroughBankDoor walks the player one tile east
// into the bank room, or west out of it; the door sound
// plays on the step and the door itself never changes.
func (s *state) cooksWalkThroughBankDoor(player *game.Player, door plugins.GameObject) {
	doorTile := door.Location()
	outside := game.Location{X: doorTile.X - 1, Y: doorTile.Y, Z: doorTile.Z}
	goingIn := player.Location().X < doorTile.X
	from := doorTile
	if goingIn {
		from = outside
	}
	if q := player.MovementQueue(); q != nil {
		q.SetBlockMovement(true)
		q.Reset(true)
	}
	s.later("CooksGuildBankDoor", cooksOpenTicks, func() {
		if player.Location() != from {
			game.MovePlayerTo(player, from)
		}
		if sender := senderOf(player); sender != nil {
			sender.SendSound(cooksDoorSound, 1, 0)
		}
		direction, dx := 3, -1
		if goingIn {
			direction, dx = 1, 1
		}
		s.forceMove(player, 1, &game.ForceMovement{
			Start: from, Delta: game.Location{X: dx},
			Speed: 0, ReverseSpeed: 30, Direction: direction, Animation: guildWalkAnim,
		})
		s.later("CooksGuildBankDoorClose", cooksCloseTicks, func() {
			if q := player.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
		})
	})
}

func (s *state) cooksOpenBankDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	entering := player.Location().X < event.Object.Location().X
	if entering && !s.cooksCanUseBank(player) {
		player.SendMessage(cooksBankRefusal)
		return true
	}
	s.cooksWalkThroughBankDoor(player, event.Object)
	return true
}

// CooksGuildPlugin is the registered CooksGuild plugin value.
var CooksGuildPlugin = plugins.Plugin{
	Name:        "CooksGuild",
	Description: "Guards the Cooks' Guild door in Varrock (32 Cooking and a chef's hat, Cooking cape or Varrock armour, with the head chef's refusals) and its bank room door (hard Varrock Diary or 99 Cooking).",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnObjectFirstClick([]int{chefDoorID}, shared.cooksOpenDoor)
		api.OnObjectFirstClick([]int{cooksBankDoor}, shared.cooksOpenBankDoor)
	},
}

func init() { plugins.Register(CooksGuildPlugin) }
