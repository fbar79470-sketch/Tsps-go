package sailing

// Current ducks (CurrentDuck.Charting.js): the current
// duck's Track-current near a duck's hint marker releases
// it to follow that current; the player follows it, and
// Collect, once it stops, charts the current (125 XP, and
// again on every later run: the tasks' give_repeat_xp).

import (
	"reflect"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	itemCurrentDuck = 31805
	npcDuckMoving   = 15152 // sailing_charting_current_duck_moving
	npcDuckStopped  = 15153 // sailing_charting_current_duck_stopped
	seqDuckPlace    = 13305 // human_sailing_charting_duck_place01
	seqDuckPickup   = 13304 // human_sailing_charting_duck_pickup01
	soundQuack      = 413
	quackRange      = 10
	varpDuckReset   = 5038  // sailing_charting_current_duck_reset
	varbitHintArrow = 14192 // current_hint_arrow
	hintArrowDuck   = 5
	// varbitDuckArrowDisabled is sailing_current_duck_
	// hintarrow_disabled: All Settings "Current duck hint
	// arrow" off.
	varbitDuckArrowDisabled = 18133

	duckReleaseRange = 8
	duckCollectRange = 12
	duckLevel        = 22
	duckQueuedSteps  = 8
	duckToolSlot     = 2

	duckStoppedLifetimeMs = 120000 // two minutes after stopping
	duckStoppedQuackTicks = 10
	duckSecondQuackDelay  = 12 // client cycles
)

const (
	duckReleasedText  = "<col=3366ff>You release your current duck and he begins tracking the currents...</col>"
	duckStoppedText   = "<col=3366ff>Your current duck comes to a stop.</col>"
	duckNothingText   = "You don't spot any currents worth tracking."
	duckCollectedText = "The duck recognises your boat and climbs aboard. He shares the secrets of the currents he travelled on with you."
	duckNotAboardText = "You need to be on your boat to release the duck."
	duckInspectText   = "This duck can be used to chart the currents of the sea. Place him in an area where you wish to chart currents, then collect the duck from wherever he ends up."
	duckDismissedText = "You dismiss the duck and he flies away."
)

// duckRun is a duck out at sea (CurrentDuck ducks).
type duckRun struct {
	player  *game.Player
	spot    *chartSpot
	npc     *game.NPC
	steps   [][2]int
	legs    map[int]bool
	stopped bool
	swim    *game.Task
	quack   *game.Task
}

func (s *shared) registerChartDuck() {
	s.api.OnItemActionNamed("Current duck", map[string]plugins.ItemActionHandler{
		"Track-current": func(event *plugins.PluginItemActionEvent) bool {
			return s.duckTrackCurrent(event.Player)
		},
		"Inspect": func(event *plugins.PluginItemActionEvent) bool {
			chartInspect(event.Player, itemCurrentDuck, duckInspectText)
			return true
		},
		"Dismiss": func(event *plugins.PluginItemActionEvent) bool {
			s.duckDismiss(event.Player, event.Slot)
			return true
		},
	}, nil)
	s.api.OnNpcRoute(s.duckWidenCollectRange)
	s.api.OnNpcInteraction("Current duck", map[string]plugins.NpcInteractionHandler{
		"Collect": s.duckCollect,
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		s.duckLogout(event.Player)
	})
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		s.duckLogin(event.Player)
	})
	s.api.OnCustomEvent("sailing:can-take-tool", s.duckCanTakeTool)
}

// duckCanTrack: Current Affairs unlocks the duck; its own
// Catherby current is charted during the quest. The
// quest gate fails closed in Go (no quest system), so
// every duck spot but Catherby Bay stays shut for now.
func (s *shared) duckCanTrack(p *game.Player, spot *chartSpot) bool {
	if spot.key == "current_duck_catherby_bay" {
		return true
	}
	return s.questComplete(p, "current_affairs") && sailingLevel(p) >= duckLevel
}

// duckSpotNear is the duck spot whose marker is within
// release range of the boat (CurrentDuck spotNear).
func (s *shared) duckSpotNear(p *game.Player) *chartSpot {
	here := s.boatRootLocation(p)
	var best *chartSpot
	bestDistance := 1 << 30
	for _, spot := range s.spotsOfType("current_duck") {
		x, y, ok := spotLocation(spot)
		if !ok || spot.row == nil || len(spot.row.Route) == 0 {
			continue
		}
		distance := chebyshev(x, y, here.X, here.Y)
		if distance <= duckReleaseRange && distance < bestDistance {
			best = spot
			bestDistance = distance
		}
	}
	return best
}

// duckRouteSteps is every tile of the route after its
// first, a tile a step (diagonals included) (CurrentDuck
// routeSteps).
func duckRouteSteps(route [][2]int) [][2]int {
	if len(route) == 0 {
		return nil
	}
	var steps [][2]int
	x, y := route[0][0], route[0][1]
	for _, next := range route[1:] {
		for x != next[0] || y != next[1] {
			x += signOf(next[0] - x)
			y += signOf(next[1] - y)
			steps = append(steps, [2]int{x, y})
		}
	}
	return steps
}

func signOf(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// duckLegStarts is the steps that start a new leg of the
// route (a leg is diagonal steps, then straight ones): a
// diagonal after a straight step, or a turn between two
// steps of the same kind. Index into steps (CurrentDuck
// legStarts).
func duckLegStarts(route [][2]int, steps [][2]int) map[int]bool {
	starts := map[int]bool{}
	direction := func(i int) (int, int) {
		fromX, fromY := route[0][0], route[0][1]
		if i > 0 {
			fromX, fromY = steps[i-1][0], steps[i-1][1]
		}
		return steps[i][0] - fromX, steps[i][1] - fromY
	}
	for i := 1; i < len(steps); i++ {
		ax, ay := direction(i - 1)
		bx, by := direction(i)
		if ax == bx && ay == by {
			continue
		}
		diagonalBefore := ax != 0 && ay != 0
		diagonal := bx != 0 && by != 0
		if diagonal || !diagonalBefore {
			starts[i] = true
		}
	}
	return starts
}

// duckQuack is the duck's quack: its overhead text and
// the area sound, times over (each later one delayed).
func (s *shared) duckQuack(duck *duckRun, text string, times int) {
	duck.npc.ForceChat(text)
	at := duck.npc.Location()
	for i := 0; i < times; i++ {
		sendChartAreaSound(duck.player, soundQuack, at, 1, i*duckSecondQuackDelay, quackRange)
	}
}

func (s *shared) duckTrackCurrent(p *game.Player) bool {
	manager := s.boatManager()
	core := s.sailingCore()
	if manager == nil || core == nil || manager.GetBoatAboard(&p.Mobile) == nil || core.InstanceAboard(p) == nil {
		p.SendMessage(duckNotAboardText)
		return true
	}
	spot := s.duckSpotNear(p)
	if spot == nil || !s.duckCanTrack(p, spot) {
		p.SendMessage(duckNothingText)
		return true
	}
	st := s.ensureChart()
	if st.ducks[p] != nil || s.duckResetAt(p) > s.nowMillis() {
		return true
	}
	s.afterHelm(p, func() {
		p.PerformAnimation(seqDuckPlace, 0)
		s.chartLater(1, func() { s.duckRelease(p, spot) })
	})
	return true
}

func (s *shared) nowMillis() int64 {
	return s.nowFunc().UnixMilli()
}

func (s *shared) duckRelease(p *game.Player, spot *chartSpot) {
	st := s.ensureChart()
	if !p.IsRegistered() || st.ducks[p] != nil {
		return
	}
	if !p.Inventory().Contains(itemCurrentDuck) {
		return
	}
	start := spot.row.Route[0]
	npc := s.api.SpawnNpc(npcDuckMoving, game.Location{X: start[0], Y: start[1], Z: 0}, p)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	// The duck swims over the sea, which is blocked to
	// anything on foot (movement:ignore-clipping; Go's
	// dynamic occupancy is degenerated, so the
	// walk-through-entities flag has no separate form).
	if queue := npc.MovementQueue(); queue != nil {
		queue.SetIgnoreClipping(true)
	}
	p.Inventory().Delete(itemCurrentDuck, 1)
	p.SendMessage(duckReleasedText)
	if getVarbit(p, varbitDuckArrowDisabled) != 1 {
		sendVarbit(p, varbitHintArrow, hintArrowDuck)
		sendHintArrow(p, 1, npc.GetIndex(), 0, 0, 0)
	}
	steps := duckRouteSteps(spot.row.Route)
	duck := &duckRun{
		player: p, spot: spot, npc: npc, steps: steps,
		legs: duckLegStarts(spot.row.Route, steps),
	}
	// Remember the remaining journey as well as its
	// stopped lifetime across a relog/restart.
	p.SetAttribute(attrDuckResetAt, s.nowMillis()+int64(len(duck.steps)+1)*600+duckStoppedLifetimeMs)
	s.addDuckTool(p)
	s.duckSendReset(p)
	st.ducks[p] = duck
	s.emitEvent("charting:duck-released", map[string]any{"player": p, "spot": spot.key})
	s.chartLater(1, func() {
		if st.ducks[p] != duck {
			return
		}
		s.duckQuack(duck, "Quack!", 1)
		s.duckSwim(duck)
	})
}

// duckSwim: a tile a tick along the route, then the stop.
// The steps go to the duck's queue a few at a time (it
// holds fewer than a long route).
func (s *shared) duckSwim(duck *duckRun) {
	queue := duck.npc.MovementQueue()
	next := 0
	feed := func() {
		for next < len(duck.steps) && queue.Size() < duckQueuedSteps {
			step := duck.steps[next]
			next++
			queue.AddCheckpoint(game.Location{X: step[0], Y: step[1], Z: 0})
		}
	}
	feed()
	endX, endY := duck.spot.row.Route[0][0], duck.spot.row.Route[0][1]
	if len(duck.steps) > 0 {
		end := duck.steps[len(duck.steps)-1]
		endX, endY = end[0], end[1]
	}
	leg := 0
	st := s.ensureChart()
	task := game.NewTask(1, func(cycle int64) bool {
		if st.ducks[duck.player] != duck || !duck.npc.IsRegistered() {
			return true
		}
		feed()
		at := duck.npc.Location()
		// On the tile a new leg sets off from: the quack
		// as it moves on.
		if leg < len(duck.steps) {
			reached := duck.steps[leg]
			if reached[0] == at.X && reached[1] == at.Y {
				leg++
				if duck.legs[leg] {
					s.duckQuack(duck, "Quack!", 1)
				}
			}
		}
		if at.X != endX || at.Y != endY {
			return false
		}
		s.duckStop(duck)
		return true
	})
	duck.swim = task
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

func (s *shared) duckStop(duck *duckRun) {
	duck.stopped = true
	duck.npc.SetNpcTransformationID(npcDuckStopped)
	duck.player.SendMessage(duckStoppedText)
	s.duckQuack(duck, "Quack! Quack! Quack!", 2)
	duck.player.SetAttribute(attrDuckResetAt, s.nowMillis()+duckStoppedLifetimeMs)
	s.duckSendReset(duck.player)
	st := s.ensureChart()
	ticks := 0
	task := game.NewTask(1, func(cycle int64) bool {
		if st.ducks[duck.player] != duck {
			return true
		}
		if s.nowMillis() >= s.duckResetAt(duck.player) {
			s.duckFinish(duck.player, duck)
			return true
		}
		ticks++
		if ticks%duckStoppedQuackTicks == 0 {
			s.duckQuack(duck, "Quack! Quack! Quack!", 2)
		}
		return false
	})
	duck.quack = task
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

// duckWidenCollectRange: the stopped duck is collected
// from the deck, across the water.
func (s *shared) duckWidenCollectRange(event *plugins.NpcRouteEvent) {
	if event.NpcID != npcDuckStopped && (event.NPC == nil || event.NPC.ContentID() != npcDuckStopped) {
		return
	}
	duck := s.ensureChart().ducks[event.Player]
	if duck == nil || duck.npc != event.NPC || !duck.stopped {
		return
	}
	event.Range = duckCollectRange
}

func (s *shared) duckCollect(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	duck := s.ensureChart().ducks[p]
	if duck == nil || event.NPC != duck.npc {
		return false
	}
	if !duck.stopped {
		return true
	}
	s.afterHelm(p, func() {
		p.PerformAnimation(seqDuckPickup, 0)
		s.chartLater(1, func() { s.duckClimbAboard(p, duck) })
	})
	return true
}

// duckCollectedEvent is the charting:duck-collected
// payload: a quest charting its current (Current
// Affairs) answers with its own lines instead.
type duckCollectedEvent struct {
	Player  *game.Player
	Spot    string
	Handled bool
}

func (s *shared) duckClimbAboard(p *game.Player, duck *duckRun) {
	if s.ensureChart().ducks[p] != duck {
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage(chartNoRoomText)
		return
	}
	s.duckFinish(p, duck)
	s.completeChart(p, duck.spot, []string{})
	p.Inventory().Add(game.NewItem(itemCurrentDuck, 1), true)
	s.removeDuckTool(p)
	event := &duckCollectedEvent{Player: p, Spot: duck.spot.key}
	s.emitEvent("charting:duck-collected", event)
	if !event.Handled {
		chain := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemCurrentDuck, duckCollectedText))
		p.GetDialogueManager().StartDialogues(chain)
	}
}

// duckFinish takes the duck out of the sea, and its
// variables back to 0.
func (s *shared) duckFinish(p *game.Player, duck *duckRun) {
	st := s.ensureChart()
	delete(st.ducks, p)
	if duck.swim != nil {
		duck.swim.Stop()
	}
	if duck.quack != nil {
		duck.quack.Stop()
	}
	if s.removeNPC != nil {
		s.removeNPC(duck.npc)
	}
	p.SetAttribute(attrDuckResetAt, 0)
	sendVarp(p, varpDuckReset, 0)
	sendVarbit(p, varbitHintArrow, 0)
	sendHintArrow(p, 0, 0, 0, 0, 0)
}

// duckDismiss: the duck flies back to the boat: out of
// the inventory and into the tools compartment.
func (s *shared) duckDismiss(p *game.Player, slot int) {
	if p.Inventory().ItemAt(slot).ID() != itemCurrentDuck {
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	s.addDuckTool(p)
	p.SendMessage(duckDismissedText)
}

func (s *shared) addDuckTool(p *game.Player) {
	tools := p.GetSailing().Tools
	for _, slot := range tools {
		if slot == duckToolSlot {
			return
		}
	}
	p.GetSailing().Tools = append(tools, duckToolSlot)
}

func (s *shared) removeDuckTool(p *game.Player) {
	tools := p.GetSailing().Tools
	for i, slot := range tools {
		if slot == duckToolSlot {
			p.GetSailing().Tools = append(tools[:i], tools[i+1:]...)
			return
		}
	}
}

func (s *shared) duckResetAt(p *game.Player) int64 {
	switch value := p.GetAttribute(attrDuckResetAt).(type) {
	case int64:
		if value > 0 {
			return value
		}
	case int:
		if value > 0 {
			return int64(value)
		}
	case float64:
		if value > 0 {
			return int64(value)
		}
	}
	return 0
}

func (s *shared) duckSendReset(p *game.Player) {
	// Live publishes epoch minutes, never a server
	// process cycle.
	reset := s.duckResetAt(p)
	value := 0
	if reset > 0 {
		value = int((reset + 59999) / 60000)
	}
	sendVarp(p, varpDuckReset, value)
}

// canTakeToolEvent is the sailing:can-take-tool query
// payload the cargo slice emits: the duck's slot is
// refused while a duck is out at sea.
type canTakeToolEvent struct {
	Player  *game.Player
	Slot    int
	Allowed bool
}

// duckCanTakeTool answers sailing:can-take-tool for the
// duck's tool slot. The payload is read tolerantly (the
// cargo slice owns the emit): the charting struct, a map,
// or any struct with exported Player/Slot/Allowed fields.
func (s *shared) duckCanTakeTool(payload any) {
	player, slot, setAllowed, ok := canTakeToolFrom(payload)
	if !ok || slot != duckToolSlot {
		return
	}
	remaining := s.duckResetAt(player) - s.nowMillis()
	if remaining > 0 {
		setAllowed(false)
		player.SendMessage("You have a current duck out at sea. Either find it or wait " + strconv.Itoa(int((remaining+999)/1000)) + " seconds to collect another.")
		return
	}
	if duck := s.ensureChart().ducks[player]; duck != nil {
		s.duckFinish(player, duck)
	} else {
		player.SetAttribute(attrDuckResetAt, 0)
		s.duckSendReset(player)
	}
}

func canTakeToolFrom(payload any) (*game.Player, int, func(bool), bool) {
	switch event := payload.(type) {
	case *canTakeToolEvent:
		if event == nil {
			return nil, 0, nil, false
		}
		return event.Player, event.Slot, func(allowed bool) { event.Allowed = allowed }, event.Player != nil
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		slot := attrIntOf(event["slot"])
		return player, slot, func(allowed bool) { event["allowed"] = allowed }, player != nil
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		elem := value.Elem()
		if elem.Kind() == reflect.Struct {
			playerField := elem.FieldByName("Player")
			slotField := elem.FieldByName("Slot")
			allowedField := elem.FieldByName("Allowed")
			if playerField.IsValid() && slotField.IsValid() && allowedField.IsValid() && allowedField.CanSet() {
				player, _ := playerField.Interface().(*game.Player)
				return player, int(slotField.Int()), func(allowed bool) { allowedField.SetBool(allowed) }, player != nil
			}
		}
	}
	return nil, 0, nil, false
}

func (s *shared) duckLogin(p *game.Player) {
	if s.duckResetAt(p) <= s.nowMillis() {
		p.SetAttribute(attrDuckResetAt, 0)
	}
	s.duckSendReset(p)
}

// duckLogout: session NPCs disappear on logout; the
// tools compartment and deadline survive in the save.
func (s *shared) duckLogout(p *game.Player) {
	st := s.ensureChart()
	duck := st.ducks[p]
	if duck == nil {
		return
	}
	delete(st.ducks, p)
	if duck.swim != nil {
		duck.swim.Stop()
	}
	if duck.quack != nil {
		duck.quack.Stop()
	}
	if s.removeNPC != nil {
		s.removeNPC(duck.npc)
	}
}
