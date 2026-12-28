package achievementdiaries

import (
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hans (plugins/npcs/Hans.plugin.js): the Age option plays the
// age branch of his transcript, filling the [amount] line from
// account:play-time and the creation date, and completes the
// Lumbridge task in the before hook.
const (
	hansNPCID     = 3105
	hansAgeLine   = "You've spent [amount] days, [amount] hours, [amount] minutes in the world since you arrived [amount] days ago."
	hansAgeTask   = "learn-your-age-from-hans-in-lumbridge"
	hansAgeChoice = "Can you tell me how long I've been here?"
	dayMillis     = 86400000
)

func (s *state) hansAge(event *plugins.NpcInteractionEvent) bool {
	request := &game.StartNamedRequest{
		Player: event.Player, NPC: event.NPC, NPCID: event.NpcID, HasNPCID: true,
		DefinitionName: "Hans", DefinitionID: event.NpcID,
		Variant: "standard-dialogue", VariantPage: "Hans",
		HasVariant: true, VariantIsObject: true, Exact: true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.Type != "choice" {
					continue
				}
				for _, option := range step.Options {
					if option.Text == hansAgeChoice && len(option.Steps) > 1 {
						return option.Steps[1:]
					}
				}
			}
			return nil
		},
	}
	s.emit("npc-dialogue:start", request)
	return request.Handled
}

func (s *state) hansFillAge(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != hansNPCID || event.Text != hansAgeLine {
		return
	}
	onHansPage := false
	for _, page := range event.Pages {
		if page.Page == "Hans" {
			onHansPage = true
		}
	}
	if !onHansPage {
		return
	}
	player := event.Player
	query := map[string]any{"player": player, "milliseconds": int64(0)}
	s.emit("account:play-time", query)
	milliseconds, _ := query["milliseconds"].(int64)
	minutes := milliseconds / 60000
	if minutes < 0 {
		minutes = 0
	}
	ageDays := (time.Now().UnixMilli() - player.CreationDateMillis) / dayMillis
	if ageDays < 0 {
		ageDays = 0
	}
	amounts := []int64{minutes / 1440, (minutes / 60) % 24, minutes % 60, ageDays}
	index := 0
	event.Text = strings.ReplaceAll(hansAgeLine, "[amount]", "\x00")
	for _, amount := range amounts {
		event.Text = strings.Replace(event.Text, "\x00", strconv.FormatInt(amount, 10), 1)
		index++
	}
	_ = index
	event.Before = func() {
		at := player.Location()
		if player.PrivateArea() == nil && (at.X>>6) == 50 && (at.Y>>6) == 50 {
			s.completeDiaryTask(player, lumbridgeDiary, hansAgeTask)
		}
	}
}

var hansPlugin = plugins.Plugin{
	Name:        "Hans",
	Description: "Lets Hans in Lumbridge tell players how long they have played, completing the Lumbridge diary task for it.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnNpcInteraction("Hans", map[string]plugins.NpcInteractionHandler{"Age": shared.hansAge})
		api.OnCustomEvent("npc-dialogue:line", shared.hansFillAge)
	},
}
