package guilds

import (
	"fmt"
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// CraftingGuild (areas/CraftingGuild.plugin.js): the door
// (40 Crafting + brown/golden apron or cape, Master Crafter
// welcome/refusal) and the bank chest/deposit box (hard
// Falador diary or 99 Crafting). Leaving is never stopped.
const (
	craftingRequiredLevel = 40
	craftingBankLevel     = 99
	craftingOutsideFromY  = 3289 // guild south of the door; its tile is outside

	craftingDoorID       = 14910 // craftingguilddoor
	craftingBankChestID  = 14886 // diary_guild_bankchest
	craftingDepositBoxID = 29103 // diary_guild_deposit_box
	craftingDoorOpenID   = 1539  // inactivepoordoor
	craftingDoorOpenFace = 0
	craftingCloseTicks   = 2
	masterCrafterID      = 5810

	craftingNoApronVariant = "when-trying-to-enter-the-guild-without-wearing-a-brown-apron-or-crafting-cape"
	craftingWelcomeVariant = "when-trying-to-enter-the-guild-whilst-wearing-a-brown-apron-or-crafting-cape"
	craftingBankRefusal    = "Only those who have completed the hard Falador Diary or have 99 Crafting may use this."
)

var craftingAprons = regexp.MustCompile(`(?i)^(?:brown|golden) apron$`)

func (s *state) craftingDressed(player *game.Player) bool {
	return craftingAprons.MatchString(wornName(player, game.BodySlot)) ||
		s.capePerk(player, "CRAFTING")
}

// craftingDoorwayOpen: mid-swap (inviswall on the doorway),
// another click waits for the door.
func (s *state) craftingDoorwayOpen(doorTile game.Location) bool {
	if s.api == nil {
		return false
	}
	objects := s.api.GetObjectManager()
	if objects == nil {
		return false
	}
	for _, obj := range objects.ObjectsAt(doorTile) {
		if obj.ID() == inviswallID {
			return true
		}
	}
	return false
}

// craftingCrossDoor swaps the door for the whole world
// (every player sees it): inviswall on the doorway, the open
// door on the tile inside, the player glides across, and two
// ticks later the guild door stands back. The restore is
// keyed to the door, not the player, so a logout mid-cross
// cannot leave it open.
func (s *state) craftingCrossDoor(player *game.Player, door plugins.GameObject, entering bool) {
	if player.ForceMovement() != nil {
		return
	}
	doorTile := door.Location()
	if s.craftingDoorwayOpen(doorTile) {
		return
	}
	inside := game.Location{X: doorTile.X, Y: doorTile.Y - 1, Z: doorTile.Z}
	from, to := inside, doorTile
	if entering {
		from, to = doorTile, inside
	}
	if player.Location() != from {
		game.MovePlayerTo(player, from)
	}
	dx, dy := to.X-from.X, to.Y-from.Y
	direction := 3
	switch {
	case dy > 0:
		direction = 0
	case dx > 0:
		direction = 1
	case dy < 0:
		direction = 2
	}
	var blocker, open plugins.GameObject
	if s.api != nil {
		if objects := s.api.GetObjectManager(); objects != nil {
			area := privateAreaOf(door)
			blocker = game.NewGameObject(inviswallID, doorTile, 0, door.Face(), area)
			open = game.NewGameObject(craftingDoorOpenID, inside, 0, craftingDoorOpenFace, area)
			objects.Deregister(door, true)
			objects.Register(blocker, true)
			objects.Register(open, true)
		}
	}
	s.forceMove(player, 2, &game.ForceMovement{
		Start: from, Delta: game.Location{X: dx, Y: dy},
		Speed: 0, ReverseSpeed: 30, Direction: direction, Animation: guildWalkAnim,
	})
	s.later("CraftingGuildDoorClose", craftingCloseTicks, func() {
		if s.api == nil || blocker == nil {
			return
		}
		objects := s.api.GetObjectManager()
		if objects == nil {
			return
		}
		objects.Deregister(open, true)
		objects.Deregister(blocker, true)
		objects.Register(door, true)
	})
}

func (s *state) craftingOpenDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	entering := player.Location().Y >= craftingOutsideFromY
	if !entering {
		s.craftingCrossDoor(player, event.Object, false)
		return true
	}
	current, base := skillLevels(player, game.SkillCrafting)
	if max(current, base) < craftingRequiredLevel {
		player.SendMessage(fmt.Sprintf("You need a Crafting level of %d to enter the Crafting Guild.", craftingRequiredLevel))
		return true
	}
	if !s.craftingDressed(player) {
		s.startDialogue(player, masterCrafterID, craftingNoApronVariant)
		return true
	}
	s.startDialogue(player, masterCrafterID, craftingWelcomeVariant)
	s.craftingCrossDoor(player, event.Object, true)
	return true
}

func (s *state) craftingCanBank(player *game.Player) bool {
	_, base := skillLevels(player, game.SkillCrafting)
	if base >= craftingBankLevel {
		return true
	}
	return s.diaryComplete(player, "falador", "hard")
}

// craftingUseBank refuses the bank chest/deposit box to
// players without the diary or 99 Crafting; allowed players
// fall through to the bank handling.
func (s *state) craftingUseBank(event *plugins.ObjectInteractionEvent) bool {
	if s.craftingCanBank(event.Player) {
		return false
	}
	event.Player.SendMessage(craftingBankRefusal)
	return true
}

// CraftingGuildPlugin is the registered CraftingGuild plugin.
var CraftingGuildPlugin = plugins.Plugin{
	Name:        "CraftingGuild",
	Description: "Guards the Crafting Guild door (40 Crafting and a brown apron or cape) and limits its bank chest to the hard Falador diary or 99 Crafting.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnObjectFirstClick([]int{craftingDoorID}, shared.craftingOpenDoor)
		api.OnObjectFirstClick([]int{craftingBankChestID}, shared.craftingUseBank)
		api.OnObjectSecondClick([]int{craftingBankChestID}, shared.craftingUseBank)
		api.OnObjectFirstClick([]int{craftingDepositBoxID}, shared.craftingUseBank)
	},
}

func init() { plugins.Register(CraftingGuildPlugin) }
