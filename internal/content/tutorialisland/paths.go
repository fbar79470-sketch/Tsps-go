package tutorialisland

import (
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Paths unit: doors/gates (each completes the step whose arrow
// points at it), ladders, bank booth, poll booth. Tutorial doors
// never stay open: the player walks through while the open
// leaves show, then it closes again (data passages).

var doorSteps = map[int]int{
	stepGielinorDoor: stepSurvivalTalk,
	stepSurvivalGate: stepChefDoor,
	stepChefDoor:     stepChefTalk,
	stepChefExit:     stepQuestDoor,
	stepQuestDoor:    stepQuestTalk,
	stepMiningGate:   stepCombatTalk,
	stepBankDoor:     stepAccountTalk,
	stepAccountDoor:  stepPrayerTalk,
	stepPrayerDoor:   stepMagicTalk,
	stepEnterRatPen:  stepAttackRat,
}

// wallSide: a wall on side rotation of its tile leads this way.
var wallSide = [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

var notYet = map[string]string{
	"gielinor": "You need to talk to the Gielinor Guide before you are allowed to proceed through this door.",
	"survival": "You need to talk to the Survival Guide and complete her tasks before you are allowed to proceed through this gate.",
	"chef":     "You need to finish the Master Chef's tasks first.",
	"mining":   "You need to finish with Mining and Smithing first.",
	"account":  "You need to talk to the Account Guide before you are allowed to proceed through this door.",
	"prayer":   "You need to finish Brother Brace's tasks before you are allowed to proceed through this door.",
}

const notReadyForCombat = "You're not ready to continue yet. You need to know about combat before you go on."

const (
	objDoor223    = 9398
	objGate90     = 9470
	objGate91     = 9708
	objDoor226    = 9710
	objGate92     = 9717
	objGate93     = 9718
	objDoor229    = 9722
	objDoor230    = 9723
	objLadder87   = 9725
	objLadder88   = 9726
	objLadder89   = 9727
	objLadder90   = 9728
	objBankBooth7 = 10083
)

type exitRule struct {
	need int
	who  string
}

var exits = map[int]exitRule{
	objDoor223: {stepGielinorDoor, "gielinor"},
	objGate90:  {stepSurvivalGate, "survival"},
	objGate91:  {stepSurvivalGate, "survival"},
	objDoor226: {stepChefExit, "chef"},
	objGate92:  {stepMiningGate, "mining"},
	objGate93:  {stepMiningGate, "mining"},
	objDoor229: {stepAccountDoor, "account"},
	objDoor230: {stepPrayerDoor, "prayer"},
}

var doorIDs = func() map[int]bool {
	m := map[int]bool{}
	for i := range passages {
		for _, leaf := range passages[i].closed {
			m[leaf.id] = true
		}
	}
	return m
}()

// marks reports whether location is the marked door tile (±1).
func marks(stepValue int, loc game.Location) bool {
	step := stepByValue[stepValue]
	if step == nil || step.arrow == nil || !step.arrow.hasTile {
		return false
	}
	return abs(loc.X-step.arrow.tile[0]) <= 1 && abs(loc.Y-step.arrow.tile[1]) <= 1
}

func wallObject(l leaf) *game.GameObject {
	return game.NewGameObject(l.id, game.Location{X: l.tile[0], Y: l.tile[1], Z: 0}, 0, l.rotation, nil)
}

// swing shows a passage's open leaves for a moment, then closes.
func (s *state) swing(pass *passage) {
	s.mu.Lock()
	if s.opening[pass] {
		s.mu.Unlock()
		return
	}
	s.opening[pass] = true
	s.mu.Unlock()
	objects := s.objectManager()
	if objects == nil {
		s.mu.Lock()
		delete(s.opening, pass)
		s.mu.Unlock()
		return
	}
	for _, l := range pass.closed {
		objects.Deregister(wallObject(l), true)
	}
	for _, l := range pass.open {
		objects.Register(wallObject(l), true)
	}
	s.later(passageTicks, func() {
		for _, l := range pass.open {
			objects.Deregister(wallObject(l), true)
		}
		for _, l := range pass.closed {
			objects.Register(wallObject(l), true)
		}
		s.mu.Lock()
		delete(s.opening, pass)
		s.mu.Unlock()
	})
}

// walkThrough walks the player through the clicked leaf. Go
// deviation: upstream ObstacleRunner walk steps; here the leaves
// swing open and RequestWalk pathfinds through, with an arrival
// poll advancing the step (timeout advances anyway).
func (s *state) walkThrough(p *game.Player, pass *passage, clicked leaf) {
	at := p.Location()
	own := game.Location{X: clicked.tile[0], Y: clicked.tile[1], Z: 0}
	d := wallSide[clicked.rotation&3]
	across := own.Add(d[0], d[1])
	beyond := (at.X-own.X)*d[0]+(at.Y-own.Y)*d[1] > 0
	from, to := own, across
	if beyond {
		from, to = across, own
	}
	current := s.progress(p)
	if snd := senderOf(p); snd != nil {
		snd.SendSound(pass.sound, 1, 0)
	}
	s.swing(pass)
	if queue := p.MovementQueue(); queue != nil {
		if at != from {
			queue.RequestWalk(from, nil)
		}
		s.later(1, func() {
			if q := p.MovementQueue(); q != nil {
				q.RequestWalk(to, nil)
			}
		})
	}
	finish := func() {
		if next, ok := doorSteps[current]; ok && s.progress(p) == current && marks(current, own) {
			s.setProgress(p, next)
		}
	}
	var poll func(int)
	poll = func(left int) {
		if p.Location() == to || left <= 0 {
			finish()
			return
		}
		s.later(1, func() { poll(left - 1) })
	}
	s.later(1, func() { poll(12) })
}

func (s *state) onDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || !doorIDs[request.ObjectID] || !inTutorial(request.Location) {
		return
	}
	for i := range passages {
		for _, leaf := range passages[i].closed {
			if leaf.id == request.ObjectID && leaf.tile[0] == request.Location.X && leaf.tile[1] == request.Location.Y {
				request.Handled = true
				s.walkThrough(request.Player, &passages[i], leaf)
				return
			}
		}
	}
}

func (s *state) climb(p *game.Player, animation int, to game.Location, then func()) {
	p.PerformAnimation(animation, 0)
	s.later(1, func() {
		game.MovePlayerTo(p, to)
		if then != nil {
			then()
		}
	})
}

func (s *state) ladder(p *game.Player, event *plugins.ObjectInteractionEvent) {
	current := s.progress(p)
	switch event.ObjectID {
	case objLadder88:
		if current < stepQuestLadder {
			p.SendMessage("I don't think you're ready to go down there yet.")
		} else {
			s.climb(p, climbDownAnimation, game.Location{X: 3088, Y: 9520, Z: 0}, func() {
				s.advance(p, stepMiningTalk)
			})
		}
	case objLadder87:
		s.climb(p, climbUpAnimation, game.Location{X: 3088, Y: 3120, Z: 0}, nil)
	case objLadder89:
		if current < stepCombatLadder {
			s.instructorSays(p, notReadyForCombat)
		} else {
			s.climb(p, climbUpAnimation, game.Location{X: 3111, Y: 3127, Z: 0}, func() {
				s.advance(p, stepOpenBank)
			})
		}
	case objLadder90:
		s.climb(p, climbDownAnimation, game.Location{X: 3111, Y: 9527, Z: 0}, nil)
	default:
		return
	}
	event.Handled = true
}

func (s *state) openBank(p *game.Player, event *plugins.ObjectInteractionEvent) {
	if s.progress(p) < stepOpenBank {
		p.SendMessage(notReadyForCombat)
		event.Handled = true
		return
	}
	s.giveBankCoins(p)
	s.advance(p, stepPollBooth)
	// The bank booth plugin opens the bank.
}

func (s *state) pollBooth(p *game.Player, event *plugins.ObjectInteractionEvent) {
	if s.progress(p) < stepPollBooth {
		return
	}
	event.Handled = true
	s.showBoxes(p, []box{
		{item: -1, npc: -1, text: "Poll booths are found in towns across the world. The Old School RuneScape community is invited to vote on future game updates, to decide whether each update should or shouldn't be released."},
		{item: -1, npc: -1, text: "Voting is open to <col=7f0000>members</col> with a <col=7f0000>skill total of 300</col>. To preserve the old-school character of this game, an update must gain <col=7f0000>70%</col> support to be released."},
		{item: 5085, npc: -1, text: "A flag appears on the booth to let you know when you're invited to vote in a poll."},
	}, func() { s.advance(p, stepBankDoor) })
}

func (s *state) registerPaths(api *plugins.Api) {
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) || !inTutorial(event.Location) {
			return
		}
		if exit, ok := exits[event.ObjectID]; ok && s.progress(p) < exit.need {
			p.SendMessage(notYet[exit.who])
			event.Handled = true
			return
		}
		switch event.ObjectID {
		case objBankBooth7:
			s.openBank(p, event)
		case pollBoothObject:
			s.pollBooth(p, event)
		case objLadder87, objLadder88, objLadder89, objLadder90:
			s.ladder(p, event)
		}
	})
	api.OnCustomEvent("door:toggle", s.onDoorToggle)
}
