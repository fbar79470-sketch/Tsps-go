package guilds

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ChampionsGuild (areas/ChampionsGuild.plugin.js): the
// Varrock door (DOOR_45, a doors pass-through gate) admits
// only 32+ Quest Points; the Guildmaster refuses or greets
// through his entry transcript. Leaving is never stopped.
const (
	championsRequiredQuestPoints = 32
	championsInsideToY           = 3362 // guild south of the door; its tile is outside
	championsDoorID              = 1805 // DOOR_45
	guildmasterID                = 814
	championsEntryVariant        = "standard-dialogue-entering-the-champions-guild"
	questPointsAttribute         = "quest.points"
)

func championsWorthy(player *game.Player) bool {
	if player == nil {
		return false
	}
	return attributeInt(player.GetAttribute(questPointsAttribute)) >= championsRequiredQuestPoints
}

// attributeInt reads a numeric attribute in any stored form.
func attributeInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

// championsGuardDoor answers "door:toggle" for the guild
// door, before Doors' pass-through gate carries the player
// across. Entering or leaving both count for the diary task
// when the crossing happens.
func (s *state) championsGuardDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.ObjectID != championsDoorID || request.Player == nil {
		return
	}
	player := request.Player
	entering := player.Location().Y > championsInsideToY
	if !entering || championsWorthy(player) {
		s.diaryTask(player, "varrock", "enter-the-champions-guild")
		if entering {
			s.startDialogue(player, guildmasterID, championsEntryVariant)
		}
		return
	}
	request.Handled = true
	s.startDialogue(player, guildmasterID, championsEntryVariant)
}

// championsAnswerCondition answers the Guildmaster
// transcript's quest-points prose conditions.
func (s *state) championsAnswerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != guildmasterID {
		return nil
	}
	text := lower(event.Text)
	worthy := championsWorthy(event.Player)
	switch {
	case strings.Contains(text, "does not have at least 32 quest points"):
		answer := !worthy
		return &answer
	case strings.Contains(text, "has at least 32 quest points"):
		return &worthy
	default:
		return nil
	}
}

// ChampionsGuildPlugin is the registered ChampionsGuild plugin.
var ChampionsGuildPlugin = plugins.Plugin{
	Name:        "ChampionsGuild",
	Description: "Lets players into the Champions' Guild in Varrock only with 32 Quest Points, with the Guildmaster's refusal and greeting.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("door:toggle", shared.championsGuardDoor)
		api.OnNpcDialogueCondition(shared.championsAnswerCondition)
	},
}

func init() { plugins.Register(ChampionsGuildPlugin) }
