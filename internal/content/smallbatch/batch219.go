package smallbatch

import (
	"fmt"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 219 gap fixes: named gaps whose owner core landed
// without its answerer, completion or viewer.
//
//   - Maze/Pillory random events were message-only: the
//     active flag could only expire. Maze now sets a shrine
//     target and deadline on start; reaching it completes
//     through the shared reward core with a time-scaled
//     coin bonus. Pillory sets three locks with a shown key
//     shape; answering each shape completes it. The maze
//     instance / pillory scene remain named gaps.
//   - book:open (GoblinBook/ReadingBooks) had no viewer;
//     ReadingBooks now answers with a dialogue-box page.
//     The book interface itself remains a named gap.
//   - Song of the Elves answers
//     song-of-the-elves:claims-light-pillar (quests pkg).

const (
	mazeTargetXAttr219  = "random-events:maze-x"
	mazeTargetYAttr219  = "random-events:maze-y"
	mazeDeadlineAttr219 = "random-events:maze-deadline"
	mazeSeconds219      = 180

	pilloryShapeAttr219 = "random-events:pillory-shape"
	pilloryLocksAttr219 = "random-events:pillory-locks"
	pilloryLocks219     = 3
)

var pilloryShapes219 = []string{
	"triangle", "square", "circle", "diamond",
}

// startRandomScene219 arms the Maze/Pillory cores on event
// start; other kinds keep their NPC cores.
func startRandomScene219(p *game.Player, kind string) {
	if p == nil {
		return
	}
	now := time.Now().Unix()
	switch kind {
	case "maze":
		offsets := [][2]int{{12, 0}, {-12, 0}, {0, 12}, {0, -12}}
		off := offsets[now%int64(len(offsets))]
		loc := p.Location()
		p.SetAttribute(mazeTargetXAttr219, loc.X+off[0])
		p.SetAttribute(mazeTargetYAttr219, loc.Y+off[1])
		p.SetAttribute(mazeDeadlineAttr219, int(now)+mazeSeconds219)
		p.SendMessage(fmt.Sprintf(
			"Reach the maze shrine at (%d, %d) within %d seconds.",
			loc.X+off[0], loc.Y+off[1], mazeSeconds219))
	case "pillory":
		p.SetAttribute(pilloryLocksAttr219, pilloryLocks219)
		shape := pilloryShapes219[now%int64(len(pilloryShapes219))]
		p.SetAttribute(pilloryShapeAttr219, shape)
		p.SendMessage("You are locked in the pillory! The first " +
			"key is " + shape + "-shaped: ::pillory " + shape)
	}
}

// mazeProcess219 is one Maze tick: arrival completes with a
// coin bonus scaled by the time left; running out of time
// clears the event unpaid. True when the event ended.
func mazeProcess219(p *game.Player, now int64) bool {
	if p == nil || !attrBool194(p, "random-events:active") ||
		p.GetAttribute("random-events:active-kind") != "maze" {
		return false
	}
	deadline := int64(attrInt194(p, mazeDeadlineAttr219))
	if deadline == 0 {
		return false
	}
	if now > deadline {
		p.SetAttribute("random-events:active", false)
		p.SetAttribute(mazeDeadlineAttr219, 0)
		p.SendMessage("The maze shrine fades away.")
		return true
	}
	loc := p.Location()
	dx := loc.X - attrInt194(p, mazeTargetXAttr219)
	dy := loc.Y - attrInt194(p, mazeTargetYAttr219)
	if dx*dx+dy*dy > 2 {
		return false
	}
	bonus := int(deadline-now) * 10
	p.SetAttribute(mazeDeadlineAttr219, 0)
	if !completeRandom216(p, "maze") {
		return false
	}
	if bonus > 0 {
		give194(p, 995, bonus)
	}
	p.SendMessage(fmt.Sprintf(
		"You reach the maze shrine! Bonus: %d coins.", bonus))
	return true
}

// answerPillory219 answers one pillory lock. True when the
// third lock opened and the event completed.
func answerPillory219(p *game.Player, shape string) bool {
	if p == nil || !attrBool194(p, "random-events:active") ||
		p.GetAttribute("random-events:active-kind") != "pillory" {
		return false
	}
	want, _ := p.GetAttribute(pilloryShapeAttr219).(string)
	if want == "" || !strings.EqualFold(strings.TrimSpace(shape), want) {
		p.SendMessage("That key does not fit the lock.")
		return false
	}
	locks := attrInt194(p, pilloryLocksAttr219) - 1
	if locks <= 0 {
		p.SetAttribute(pilloryLocksAttr219, 0)
		p.SetAttribute(pilloryShapeAttr219, "")
		if completeRandom216(p, "pillory") {
			p.SendMessage("The pillory springs open!")
			return true
		}
		return false
	}
	p.SetAttribute(pilloryLocksAttr219, locks)
	next := pilloryShapes219[(time.Now().Unix()+int64(locks))%
		int64(len(pilloryShapes219))]
	p.SetAttribute(pilloryShapeAttr219, next)
	p.SendMessage(fmt.Sprintf(
		"One lock opens. %d to go; the next key is %s-shaped.",
		locks, next))
	return false
}

func registerRandom219(api *plugins.Api) {
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event != nil && event.Player != nil {
			mazeProcess219(event.Player, time.Now().Unix())
		}
	})
	api.RegisterCommand("pillory", func(event *game.CommandEvent) bool {
		p := event.Player
		if !attrBool194(p, "random-events:active") ||
			p.GetAttribute("random-events:active-kind") != "pillory" {
			p.SendMessage("You are not in a pillory.")
			return true
		}
		shape := strings.TrimSpace(commandTail194(event))
		if shape == "" {
			want, _ := p.GetAttribute(pilloryShapeAttr219).(string)
			p.SendMessage("The key is " + want +
				"-shaped: ::pillory " + want)
			return true
		}
		answerPillory219(p, shape)
		return true
	}, game.RightsNone, "Answer a pillory lock")
	api.OnObjectInteractionNamed("Pillory",
		map[string]plugins.ObjectInteractionHandler{
			"Unlock": func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				want, _ := p.GetAttribute(pilloryShapeAttr219).(string)
				if want == "" {
					p.SendMessage("The pillory stands empty.")
				} else {
					p.SendMessage("The key is " + want +
						"-shaped: ::pillory " + want)
				}
				return true
			},
		})
}

// answerBook219 is the book:open viewer: a dialogue-box
// page with the title and summary. False (chat fallback)
// with no dialogue manager.
func answerBook219(payload any) bool {
	req, _ := payload.(map[string]any)
	if req == nil {
		return false
	}
	p, _ := req["player"].(*game.Player)
	if p == nil {
		return false
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	title, _ := req["title"].(string)
	summary, _ := req["summary"].(string)
	text := title
	if summary != "" {
		text = title + ": " + summary
	}
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, text)).
		Add(game.NewEndDialogue(1)))
	req["handled"] = true
	return true
}

func registerBook219(api *plugins.Api) {
	api.OnCustomEvent("book:open", func(payload any) {
		answerBook219(payload)
	})
}
