// Package questrewardlamps is the Go port of
// items/QuestRewardLamps.plugin.js: the antique lamps the
// 3 November 2026 update added to free-to-play quests.
// Rub: choose a skill on the shared xpreward interface
// (internal/content/xpreward) and gain the lamp's
// experience. The quests hand them out with the
// "quest-lamps:give" custom event carrying a *GiveRequest.
//
//	34755 Shield of Arrav, 34750 Ernest the Chicken,
//	34754 Romeo & Juliet: 500 XP, any skill
//	34748 Black Knights' Fortress, 34749 Demon Slayer:
//	1,000 XP in a combat skill or Prayer
//
// No recording rubs one; the grant line is the Ides of Milk
// lamp's recorded "Your wish has been granted!" form
// (rsprox 238/239), without the diary lamps' <br>.
//
// The diary lamps (achievementdiaries) register the same
// "Antique lamp" Rub: an id neither package knows falls
// through both, and each claims only its own ids, so the
// two coexist in either registration order.
package questrewardlamps

import (
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lamp ids (LAMP_IDS). The keys are the GiveRequest.Lamp
// names the quests emit.
const (
	LampBlackKnightsFortress = 34748
	LampDemonSlayer          = 34749
	LampErnestTheChicken     = 34750
	LampRomeoAndJuliet       = 34754
	LampShieldOfArrav        = 34755
)

// GiveEventName is the "quest-lamps:give" custom event.
const GiveEventName = "quest-lamps:give"

// GiveRequest is the quest-lamps:give payload: { player,
// lamp (a LAMP_IDS key), count }. What fits goes in the
// pack, the rest to the floor; Given reports the hand-out
// happened (an unknown lamp key or a nil player leaves it
// false).
type GiveRequest struct {
	Player *game.Player
	Lamp   string
	Count  int
	Given  bool
}

var lampIDs = map[string]int{
	"BLACK_KNIGHTS_FORTRESS": LampBlackKnightsFortress,
	"DEMON_SLAYER":           LampDemonSlayer,
	"ERNEST_THE_CHICKEN":     LampErnestTheChicken,
	"ROMEO_AND_JULIET":       LampRomeoAndJuliet,
	"SHIELD_OF_ARRAV":        LampShieldOfArrav,
}

// lamp is one lamp's data: its XP and, when restricted,
// the skills it may advance (nil offers every skill).
type lamp struct {
	xp     int
	skills []int
}

// combatSkills is the combat-or-Prayer list the 1,000 XP
// lamps offer, in TS order.
var combatSkills = []int{
	game.SkillAttack, game.SkillStrength, game.SkillDefence,
	game.SkillRanged, game.SkillMagic, game.SkillHitpoints,
	game.SkillPrayer,
}

var lamps = map[int]lamp{
	LampShieldOfArrav:        {xp: 500},
	LampErnestTheChicken:     {xp: 500},
	LampRomeoAndJuliet:       {xp: 500},
	LampBlackKnightsFortress: {xp: 1000, skills: combatSkills},
	LampDemonSlayer:          {xp: 1000, skills: combatSkills},
}

// lampRequest is the pending entry: the exact item and
// slot rubbed (the TS pending WeakMap value).
type lampRequest struct {
	item game.Item
	slot int
	lamp lamp
}

type state struct {
	mu      sync.Mutex
	api     *plugins.Api
	pending map[*game.Player]*lampRequest
}

var shared = &state{pending: map[*game.Player]*lampRequest{}}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// rub is the Rub handler: a known lamp claims the click
// even when the slot no longer holds it; an unknown id
// falls through (to the diary lamps, or nothing).
func (s *state) rub(event *plugins.PluginItemActionEvent) bool {
	def, ok := lamps[event.ItemID]
	if !ok {
		return false
	}
	player := event.Player
	item := player.Inventory().Get(event.Slot)
	if item.ID() != event.ItemID {
		return true
	}
	request := &lampRequest{item: item, slot: event.Slot, lamp: def}
	s.mu.Lock()
	s.pending[player] = request
	s.mu.Unlock()
	s.emit("xpreward:open", &xpreward.OpenRequest{
		Player: player,
		Skills: def.skills,
		OnConfirm: func(skill int, statName string) *string {
			return s.grant(player, request, skill, statName)
		},
	})
	return true
}

// grant is the xpreward confirm: the message-box text, or
// nil when the lamp is kept (a stale request, a skill the
// lamp does not offer, the slot no longer holding the
// rubbed item, or XP that cannot land right now).
func (s *state) grant(player *game.Player, request *lampRequest, skill int, statName string) *string {
	s.mu.Lock()
	pending := s.pending[player]
	if pending == request {
		delete(s.pending, player)
	}
	s.mu.Unlock()
	if pending != request {
		return nil
	}
	if request.lamp.skills != nil {
		offered := false
		for _, candidate := range request.lamp.skills {
			if candidate == skill {
				offered = true
			}
		}
		if !offered {
			return nil
		}
	}
	inventory := player.Inventory()
	if held := inventory.Get(request.slot); held.ID() != request.item.ID() || held.Amount() != request.item.Amount() {
		return nil
	}
	skills := player.Skills()
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, request.lamp.xp, true)
	if skills.Experience(skill) == before {
		player.SendMessage("You cannot gain experience in that skill right now.")
		return nil
	}
	inventory.DeleteAtSlot(request.slot, 1, true)
	text := "<col=0000ff>Your wish has been granted!</col> You have been awarded " +
		groupThousands(request.lamp.xp) + " " + statName + " experience!"
	return &text
}

// give is the quest-lamps:give handler: what fits goes in
// the pack, the rest to the floor under the player
// (forceAdd, via game.Hooks.DropGroundItem; a nil hook
// drops the overflow silently, the documented container
// gap). Count is at least 1.
func (s *state) give(payload any) {
	request, _ := payload.(*GiveRequest)
	if request == nil || request.Player == nil {
		return
	}
	id, ok := lampIDs[request.Lamp]
	if !ok {
		return
	}
	count := request.Count
	if count < 1 {
		count = 1
	}
	player := request.Player
	fit := player.Inventory().GetAddableAmount(game.NewItem(id, count))
	if fit > 0 {
		player.Inventory().Add(game.NewItem(id, fit), true)
	}
	if fit < count && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(id, count-fit), player.Location(), player)
	}
	request.Given = true
}

// groupThousands is toLocaleString("en-GB") for the lamp
// XP amounts.
func groupThousands(n int) string {
	digits := strconv.Itoa(n)
	if n < 0 {
		return "-" + groupThousands(-n)
	}
	var b strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(digit)
	}
	return b.String()
}

// Plugin is the QuestRewardLamps plugin entry.
var Plugin = plugins.Plugin{
	Name:        "QuestRewardLamps",
	Description: "The antique lamps from Shield of Arrav, Ernest the Chicken, Romeo & Juliet, Black Knights' Fortress and Demon Slayer: rub for their experience.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
			"Rub": shared.rub,
		}, nil)
		api.OnCustomEvent(GiveEventName, shared.give)
	},
}

func init() { plugins.Register(Plugin) }
