package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

// ::quest (QuestCommand.plugin.js): an admin command to
// look at or set a player's quest progress, for testing
// quest-gated content without playing the quest.
//
//   ::quest <name>             show the quest's stage
//   ::quest <name> complete    complete it as the quest itself does
//   ::quest <name> reset       back to not started
//   ::quest <name> <stage>     set the stage
//
// <name> is a quest's name or key, any case; part of a
// name works when only one quest matches. Quest points
// follow a quest set below or above its completion stage.

const questCommandUsage = "Usage: ::quest <name> [complete|reset|<stage>]"

// stageArgPattern is the command's numeric-stage test.
var stageArgPattern = regexp.MustCompile(`^\d+$`)

// normaliseCommandName is the command's normalise:
// lowercase, non-alphanumeric runs to spaces, trimmed
// (no "the" stripping; findQuests handles it).
func normaliseCommandName(text string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(text) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// findQuests resolves a command name: an exact name or
// key first, then a unique partial match.
func (rt *runtime) findQuests(text string) []*Quest {
	wanted := normaliseCommandName(text)
	var exact []*Quest
	for _, quest := range rt.quests {
		name := normaliseCommandName(quest.def.Name)
		if name == wanted || normaliseCommandName(quest.def.Key) == wanted ||
			strings.TrimPrefix(name, "the ") == wanted {
			exact = append(exact, quest)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	var partial []*Quest
	for _, quest := range rt.quests {
		if strings.Contains(normaliseCommandName(quest.def.Name), wanted) {
			partial = append(partial, quest)
		}
	}
	return partial
}

// addQuestPoints moves the saved quest points by delta,
// clamped at zero, and sends varp 101.
func addQuestPoints(p *game.Player, delta int) {
	points := attrInt(p.GetAttribute(questPointsAttribute)) + delta
	if points < 0 {
		points = 0
	}
	p.SetAttribute(questPointsAttribute, points)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarp(questPointsVarp, points)
	}
}

// setStageKeepingPoints sets a stage directly, keeping
// the quest points in step when it crosses completion.
func setStageKeepingPoints(p *game.Player, quest *Quest, stage int) {
	wasComplete := quest.IsComplete(p)
	quest.SetStage(p, stage)
	isComplete := quest.IsComplete(p)
	if wasComplete != isComplete {
		delta := quest.def.QuestPoints
		if !isComplete {
			delta = -delta
		}
		addQuestPoints(p, delta)
	}
}

// describeQuest is the command's one-line stage report.
func describeQuest(p *game.Player, quest *Quest) string {
	state := "not started"
	if quest.IsComplete(p) {
		state = "complete"
	} else if quest.IsStarted(p) {
		state = "started"
	}
	return quest.def.Name + ": stage " + strconv.Itoa(quest.GetStage(p)) +
		" (" + state + "; completes at " + strconv.Itoa(quest.def.completionValue()) + ")."
}

// questCommand is the ::quest handler.
func (rt *runtime) questCommand(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	args := event.Parts[1:]
	last := ""
	if len(args) > 0 {
		last = strings.ToLower(args[len(args)-1])
	}
	action := ""
	if last == "complete" || last == "reset" || stageArgPattern.MatchString(last) {
		action = last
	}
	nameParts := args
	if action != "" {
		nameParts = args[:len(args)-1]
	}
	name := strings.Join(nameParts, " ")
	if name == "" {
		player.SendMessage(questCommandUsage)
		return true
	}
	matches := rt.findQuests(name)
	if len(matches) != 1 {
		if len(matches) == 0 {
			player.SendMessage("No quest matches \"" + name + "\".")
		} else {
			names := make([]string, 0, 5)
			for i, quest := range matches {
				if i == 5 {
					break
				}
				names = append(names, quest.def.Name)
			}
			message := "\"" + name + "\" matches " + strconv.Itoa(len(matches)) +
				" quests: " + strings.Join(names, ", ")
			if len(matches) > 5 {
				message += ", ..."
			}
			player.SendMessage(message + ".")
		}
		return true
	}
	quest := matches[0]
	switch {
	case action == "complete":
		if !quest.Complete(player, CompleteOptions{}) {
			player.SendMessage(quest.def.Name + " is already complete.")
		}
	case action == "reset":
		setStageKeepingPoints(player, quest, 0)
	case action != "":
		stage, _ := strconv.Atoi(action)
		setStageKeepingPoints(player, quest, stage)
	}
	player.SendMessage(describeQuest(player, quest))
	return true
}
