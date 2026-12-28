package achievementdiaries

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// lampRequest is Lamps' pending entry: the exact item instance
// and slot rubbed.
type lampRequest struct {
	item game.Item
	slot int
	lamp Lamp
}

// rubLamp is Lamps.rub: a known lamp claims the click even
// when the slot no longer holds it.
func (s *state) rubLamp(event *plugins.PluginItemActionEvent) bool {
	t := s.tablesOrNil()
	if t == nil {
		return false
	}
	lamp, ok := t.Lamps[event.ItemID]
	if !ok {
		return false
	}
	player := event.Player
	item := player.Inventory().Get(event.Slot)
	if item.ID() != event.ItemID {
		return true
	}
	request := &lampRequest{item: item, slot: event.Slot, lamp: lamp}
	s.mu.Lock()
	s.pendingLamps[player] = request
	s.mu.Unlock()
	s.emit("xpreward:open", &xpreward.OpenRequest{
		Player:   player,
		MinLevel: lamp.MinLevel,
		OnConfirm: func(skill int, statName string) *string {
			return s.grantLamp(player, request, skill, statName)
		},
	})
	return true
}

// grantLamp is Lamps.grant: the message-box text, or nil when
// the lamp is kept.
func (s *state) grantLamp(p *game.Player, request *lampRequest, skill int, statName string) *string {
	s.mu.Lock()
	pending := s.pendingLamps[p]
	if pending == request {
		delete(s.pendingLamps, p)
	}
	s.mu.Unlock()
	if pending != request {
		return nil
	}
	inventory := p.Inventory()
	if held := inventory.Get(request.slot); held.ID() != request.item.ID() || held.Amount() != request.item.Amount() {
		return nil
	}
	skills := p.Skills()
	if skills.MaxLevel(skill) < request.lamp.MinLevel {
		return nil
	}
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, request.lamp.XP, true)
	if skills.Experience(skill) == before {
		p.SendMessage("You cannot gain experience in that skill right now.")
		return nil
	}
	inventory.DeleteAtSlot(request.slot, 1, true)
	text := "<col=0000ff>Your wish has been granted!</col><br>You have been awarded " +
		groupThousands(request.lamp.XP) + " " + statName + " experience!"
	return &text
}

// groupThousands is toLocaleString("en-GB") for the lamp XP
// amounts.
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
