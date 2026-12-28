package duelarena

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hospital healers (Hospital.DuelArena.js) and the
// scoreboard (Scoreboard.DuelArena.js).

var nurseNames = map[string]bool{
	"Jaraah": true, "A'abla": true, "Sabreen": true,
	"Surgeon General Tafani": true,
}

func healAmount(player *game.Player) int {
	max := player.Skills().MaxLevel(game.SkillHitpoints)
	return int(float64(max)*0.2) + 2
}

func healPlayer(player *game.Player) int {
	current := hitpoints(player)
	missing := player.Skills().MaxLevel(game.SkillHitpoints) - current
	amount := healAmount(player)
	if amount > missing {
		amount = missing
	}
	if amount > 0 {
		player.Skills().SetCurrentLevel(game.SkillHitpoints, current+amount, true)
	}
	return amount
}

func healMessage(name string, amount int) string {
	plural := "s"
	if amount == 1 {
		plural = ""
	}
	return fmt.Sprintf("%s heals you for %d Hitpoint%s.", name, amount, plural)
}

func (s *state) healOption(event *plugins.NpcInteractionEvent) bool {
	if !nurseNames[event.DefinitionName] {
		return false
	}
	if amount := healPlayer(event.Player); amount > 0 {
		event.Player.SendMessage(healMessage(event.DefinitionName, amount))
	}
	return true
}

var healTextPattern = regexp.MustCompile(`(?i)heals you for \d+ Hitpoints?`)

func (s *state) healAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || !nurseNames[event.DefinitionName] {
		return
	}
	healing := event.Action == "heal" ||
		(event.Kind == "message" && healTextPattern.MatchString(event.Text))
	if !healing {
		return
	}
	amount := healPlayer(event.Player)
	event.Handled = true
	event.Player.SendMessage(healMessage(event.DefinitionName, amount))
}

func (s *state) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.Definition == nil || !nurseNames[event.Definition.Name()] {
		return nil
	}
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "pvp arena world"):
		return plugins.BoolPtr(s.onPvpArenaWorld())
	case strings.Contains(text, "pvp world"),
		strings.Contains(text, "deadman world"):
		return plugins.BoolPtr(false)
	}
	full := hitpoints(event.Player) >=
		event.Player.Skills().MaxLevel(game.SkillHitpoints)
	switch {
	case strings.Contains(text, "does not have full hitpoints"):
		return plugins.BoolPtr(!full)
	case strings.Contains(text, "has full hitpoints"):
		return plugins.BoolPtr(full)
	}
	return nil
}

// --- scoreboard ---

func (s *state) duelWon(payload any) {
	event, ok := payload.(*DuelWonEvent)
	if !ok || event.Winner == nil || event.Loser == nil ||
		event.Winner == event.Loser {
		return
	}
	attrAdd(event.Winner, legacyWinsAttr, 1)
	attrAdd(event.Loser, legacyLossesAttr, 1)
}

func scoreboardText(player *game.Player) string {
	return fmt.Sprintf("Legacy Duels<br><br>Wins: %s<br>Losses: %s",
		groupThousands(attrNumber(player, legacyWinsAttr)),
		groupThousands(attrNumber(player, legacyLossesAttr)))
}

func (s *state) scoreboardView(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != s.tables.locID("pvpa_scoreboard") {
		return false
	}
	snd := senderOf(event.Player)
	if snd == nil {
		return true
	}
	snd.SendInterface(s.interfaceID("pvp_arena_scoreboard"))
	snd.SendString(scoreboardText(event.Player),
		s.component("pvp_arena_scoreboard:text"))
	return true
}
