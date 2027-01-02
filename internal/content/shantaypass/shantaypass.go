// Package shantaypass is the Go port of ShantayPass
// (plugins/areas/ShantayPass.plugin.js + areas/shantaypass/
// Common, Gate, Jail, Shantay; Phase 107, PHASE107_PLAN.md):
// the gate into the Kharidian Desert, Shantay and his pass,
// and his jail (plus the Port Sarim cell). No members flag
// upstream, so the plugin loads on free-to-play worlds too;
// buying a pass there is refused by the transcript
// conditions. Behaviour transcribed from upstream, which
// follows rsprox captures.
package shantaypass

import (
	"math/rand"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	metAttribute      = "shantay-pass:met"
	jailedAttribute   = "shantay-pass:jailed"
	escapedAttribute  = "shantay-pass:escaped"
	prisonerAttribute = "shantay-pass:port-sarim-prisoner"
	warningsAttribute = "shantay-pass:warnings"
	pendingAttribute  = "shantay-pass:pending-crossing"

	shantayNPCID = 4642
	gateGuardID  = 4648
	fine         = 5 // coins, for a pass and for the jail fine
	coinsID      = 995
	passID       = 1854 // Shantay pass
	lockpickID   = 1523
)

// DiaryCompleteRequest is the "diary:is-complete" query.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// DiaryTaskEvent is the "diary:task" payload.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

type sender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceRemoval()
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
	SendSound(soundID, volume, delay int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type state struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager // test override
	rand  func() float64

	mu           sync.Mutex
	membersWorld bool
	picking      map[*game.Player]*pickAttempt
	pickSeq      int
}

var shared = &state{
	rand:    rand.Float64,
	picking: map[*game.Player]*pickAttempt{},
}

// SetMembersWorld installs the members-world flag (upstream
// WorldDefinition.isMembersWorld()). cmd/server calls it
// before hub Load; the default is a free-to-play world.
func SetMembersWorld(members bool) {
	shared.mu.Lock()
	shared.membersWorld = members
	shared.mu.Unlock()
}

func (s *state) isMembersWorld() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.membersWorld
}

func (s *state) taskManager() *game.TaskManager {
	if s.tasks != nil {
		return s.tasks
	}
	if s.api != nil {
		return s.api.GetTaskManager()
	}
	return nil
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// later runs action after ticks ticks, unless the player has
// unregistered by then (Common later).
func (s *state) later(p *game.Player, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(int64) bool {
		if p.IsRegistered() {
			action()
		}
		return true
	}))
}

// step is a forced walking step onto (x, y), as live moves a
// player through a gate or a cell door (Common step).
func step(p *game.Player, x, y int) {
	at := p.Location()
	dx, dy := sign(x-at.X), sign(y-at.Y)
	if dx == 0 && dy == 0 {
		return
	}
	p.SetLocation(game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
	p.SetWalkingDirection(game.DirectionFromDeltas(dx, dy))
	if q := p.MovementQueue(); q != nil {
		q.HandleRegionChange()
	}
}

func sign(n int) int {
	if n > 0 {
		return 1
	}
	if n < 0 {
		return -1
	}
	return 0
}

func coins(p *game.Player) int {
	return p.Inventory().GetAmount(coinsID)
}

func bankedCoins(p *game.Player) int {
	total := 0
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if b := p.Bank(tab); b != nil {
			total += b.GetAmount(coinsID)
		}
	}
	return total
}

func (s *state) questComplete(p *game.Player, key string) bool {
	req := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", req)
	return req.Complete
}

func (s *state) questStarted(p *game.Player, key string) bool {
	req := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-started", req)
	return req.Started
}

func (s *state) diaryComplete(p *game.Player, tier string) bool {
	req := &DiaryCompleteRequest{Player: p, Diary: "desert", Tier: tier}
	s.emitEvent("diary:is-complete", req)
	return req.Complete
}

func (s *state) isUltimateIronman(p *game.Player) bool {
	req := map[string]any{"player": p, "mode": "none"}
	s.emitEvent("ironman:mode", req)
	return req["mode"] == "ultimate"
}

func boolAttr(p *game.Player, key string) bool {
	v, _ := p.GetAttribute(key).(bool)
	return v
}

// npcLine is a one-off chat line from an NPC, ending the
// conversation (Common npcLine).
func npcLine(p *game.Player, npcID int, text string) {
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, npcID, text)).
			Add(game.NewEndDialogue(1)))
	}
}

// shantaySays plays one variant of Shantay's transcript
// outside Talk-to (Common shantaySays).
func (s *state) shantaySays(p *game.Player, variant string, npc *game.NPC) {
	req := &game.StartNamedRequest{
		Player:     p,
		NPC:        npc,
		NPCID:      shantayNPCID,
		HasNPCID:   true,
		Variant:    variant,
		HasVariant: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
}

// ---- Gate ----

const (
	gateX     = 3302
	gateWidth = 4
	gateY     = 3116

	warningInterface    = 565
	warningProceed      = 17
	warningStayOut      = 18
	warningDontAsk      = 20
	warningDontAskLayer = (warningInterface << 16) | 21
	warningVarbit       = 3860 // cws_warning_10
	warningOfferToggle  = 6
	warningOff          = 7
	scriptMainModalOpen = 2524
	desertRobesTask     = "enter-the-desert-with-a-set-of-desert-robes-equi"
	desertShirtID       = 1833
	desertRobeID        = 1835
	desertBootsID       = 1837
	toggledOffMessage   = "You have toggled this warning screen off. You will not see this warning screen unless you speak to the Doomsayer in Lumbridge to turn it on again."
	passTakenMessage    = "The guard takes your Shantay Pass as you go through the gate."
	noPassLine          = "You need a Shantay pass to get through this gate. See Shantay, he will sell you one for a very reasonable price."
)

var billboard = []string{
	"You look at the huge stone gate.<br>Near the gate is a large billboard poster, it reads:",
	"<col=800000>The Desert is a VERY Dangerous place. Do not enter if you are<br><col=800000>afraid of dying. Beware of high temperatures, sand storms, robbers,<br><col=800000>and slavers. No responsibility is taken by Shantay if anything bad<br><col=800000>should happen to you in any circumstances whatsoever.",
	"Despite this warning lots of people seem to pass through the gate.",
}

// crossing is the two steps through the gate from the tile
// north or south of it the player stands on; desert when
// they head south into the desert.
type crossing struct {
	desert bool
	path   [2][2]int
}

func crossingFor(at game.Location) *crossing {
	if at.Z != 0 || at.X < gateX || at.X >= gateX+gateWidth {
		return nil
	}
	switch at.Y {
	case gateY + 1:
		return &crossing{desert: true, path: [2][2]int{{at.X, gateY}, {at.X, gateY - 1}}}
	case gateY - 1:
		return &crossing{desert: false, path: [2][2]int{{at.X, gateY}, {at.X, gateY + 1}}}
	}
	return nil
}

func (s *state) mayEnterDesert(p *game.Player) bool {
	return s.diaryComplete(p, "elite") || p.Inventory().GetAmount(passID) > 0
}

func wearsDesertRobes(p *game.Player) bool {
	eq := p.Equipment()
	return eq.ItemAt(game.BodySlot).ID() == desertShirtID &&
		eq.ItemAt(game.LegSlot).ID() == desertRobeID &&
		eq.ItemAt(game.FeetSlot).ID() == desertBootsID
}

func warningsShown(p *game.Player) int {
	switch v := p.GetAttribute(warningsAttribute).(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// walkThrough is the two steps, a tick apart, then facing
// on; the pass goes as the first step is taken.
func (s *state) walkThrough(p *game.Player, c *crossing) {
	q := p.MovementQueue()
	if q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	passTaken := c.desert && !s.diaryComplete(p, "elite")
	recordCrossing250(p, c, passTaken)
	if passTaken {
		p.Inventory().DeleteNumber(passID, 1)
		p.Inventory().RefreshItems()
		p.SendMessage(passTakenMessage)
	}
	step(p, c.path[0][0], c.path[0][1])
	s.later(p, 1, func() {
		step(p, c.path[1][0], c.path[1][1])
		if c.desert && wearsDesertRobes(p) {
			s.emitEvent("diary:task", &DiaryTaskEvent{Player: p, Diary: "desert", Task: desertRobesTask})
		}
		s.later(p, 1, func() {
			if q != nil {
				q.SetBlockMovement(false)
			}
			at := p.Location()
			dy := 1
			if c.desert {
				dy = -1
			}
			face := game.Location{X: at.X, Y: at.Y + dy, Z: at.Z}
			p.SetPositionToFace(&face)
		})
	})
}

func (s *state) showWarning(p *game.Player, c *crossing) {
	shown := warningsShown(p)
	p.SetAttribute(pendingAttribute, c)
	snd := senderOf(p)
	if snd == nil {
		return
	}
	if shown >= warningOfferToggle {
		snd.SendInterfaceDisplayState(warningDontAskLayer, false)
	} else {
		p.SetAttribute(warningsAttribute, shown+1)
		snd.SendVarbit(warningVarbit, shown+1)
	}
	snd.SendClientScript(scriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	snd.SendInterface(warningInterface)
}

// cross runs a tick after arriving: the guard, the warning
// or straight through.
func (s *state) cross(p *game.Player, c *crossing) {
	if c.desert && !s.mayEnterDesert(p) {
		npcLine(p, gateGuardID, noPassLine)
		return
	}
	if c.desert && warningsShown(p) < warningOff {
		s.showWarning(p, c)
		return
	}
	s.walkThrough(p, c)
}

func (s *state) goThrough(e *plugins.ObjectInteractionEvent) bool {
	p := e.Player
	c := crossingFor(p.Location())
	if c == nil {
		return false
	}
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	s.later(p, 1, func() { s.cross(p, c) })
	return true
}

// passGuard is the gate guard's "Pass": through the gate
// from where the player stands north of it.
func (s *state) passGuard(e *plugins.NpcInteractionEvent) bool {
	p := e.Player
	at := p.Location()
	if at.Z != 0 || at.Y <= gateY {
		return false
	}
	x := min(gateX+gateWidth-1, max(gateX, at.X))
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	s.walkThen(p, x, gateY+1, func() {
		s.cross(p, crossingFor(game.Location{X: x, Y: gateY + 1, Z: 0}))
	})
	return true
}

// walkThen steps a tile a tick towards (x, y), then runs
// action a tick after arriving.
func (s *state) walkThen(p *game.Player, x, y int, action func()) {
	s.later(p, 1, func() {
		at := p.Location()
		if at.X == x && at.Y == y {
			action()
			return
		}
		step(p, x, y)
		s.walkThen(p, x, y, action)
	})
}

func (s *state) warningClick(e *plugins.InterfaceActionClickEvent) {
	group := e.ButtonID >> 16
	if e.HasGroupID {
		group = e.GroupID
	}
	if group != warningInterface {
		return
	}
	child := e.ButtonID & 0xffff
	if e.HasChildID {
		child = e.ChildID
	}
	p := e.Player
	if child == warningDontAsk {
		e.Handled = true
		p.SetAttribute(warningsAttribute, warningOff)
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(warningVarbit, warningOff)
		}
		p.SendMessage(toggledOffMessage)
		return
	}
	if child != warningProceed && child != warningStayOut {
		return
	}
	e.Handled = true
	pending, _ := p.GetAttribute(pendingAttribute).(*crossing)
	p.SetAttribute(pendingAttribute, nil)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	if child != warningProceed || pending == nil {
		return
	}
	// The player may have walked off while the warning was up.
	now := crossingFor(p.Location())
	if now == nil || now.desert != pending.desert || !s.mayEnterDesert(p) {
		return
	}
	s.walkThrough(p, now)
}

func (s *state) lookAt(e *plugins.ObjectInteractionEvent) bool {
	if dm := e.Player.GetDialogueManager(); dm != nil {
		chain := game.NewDialogueChainBuilder()
		for i, text := range billboard {
			chain.Add(game.NewStatementDialogue(i, text))
		}
		chain.Add(game.NewEndDialogue(len(billboard)))
		dm.StartDialogues(chain)
	}
	return true
}

func (s *state) restoreWarningVarbit(e *plugins.PlayerLoginEvent) {
	if shown := warningsShown(e.Player); shown > 0 {
		if snd := senderOf(e.Player); snd != nil {
			snd.SendVarbit(warningVarbit, shown)
		}
	}
}

// ---- Shantay ----

const (
	shantayName    = "Shantay"
	touristTrapKey = "the_tourist_trap"
	introduction   = "Hello effendi, I am Shantay."
	himOrHer       = "[him/her]"

	purchaseMessage = "You purchase a Shantay Pass."
	handOverMessage = "You hand over five gold pieces to Shantay."
	unlockMessage   = "Shantay unlocks the door to the cell."
	jailAction      = "The player is put in the Shantay Pass jail."
)

// conditions answers the transcript's prose conditions from
// the player's state.
func (s *state) conditions(p *game.Player) map[string]bool {
	held := coins(p)
	banked := bankedCoins(p)
	ultimate := s.isUltimateIronman(p)
	freeToPlay := !s.isMembersWorld()
	space := p.Inventory().GetFreeSlots() > 0
	met := boolAttr(p, metAttribute)
	escaped := boolAttr(p, escapedAttribute)
	return map[string]bool{
		"The first time talking to Shantay:":                                                          !met,
		"Subsequent times talking to Shantay:":                                                        met,
		"If the player has not completed The Tourist Trap:":                                           !s.questComplete(p, touristTrapKey),
		"If the player has not started The Tourist Trap:":                                             !s.questStarted(p, touristTrapKey),
		"If the player is not in trouble with Shantay:":                                               !escaped,
		`If the player has escaped from the "Maximum security prison" or from the Shantay Pass jail:`: escaped,
		"If the player has 5 coins:":                                                                  held >= fine,
		"If the player does not have 5 coins in their inventory:":                                     held < fine,
		"If the player does not have 5 coins in their bank, or they are an Ultimate Ironman:":         banked < fine || ultimate,
		"In Leagues without access to the Asgarnia region:":                                           false,
		"If the player has 5 coins in their bank:":                                                    banked >= fine && !ultimate,
		"If the player is on a Free-to-play world:":                                                   freeToPlay,
		"If the player does not have 5 coins:":                                                        held < fine,
		"If the player does not have inventory space:":                                                !space,
		"If the player is not on a Free-to-play world, has 5 coins and has inventory space:":          !freeToPlay && held >= fine && space,
	}
}

func (s *state) answerCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e.Definition == nil || e.Definition.Name() != shantayName {
		return nil
	}
	if answer, ok := s.conditions(e.Player)[e.Text]; ok {
		return plugins.BoolPtr(answer)
	}
	return nil
}

// dialogueLine: Shantay has introduced himself once his
// first line has been read; "Guards arrest [him/her]!" names
// the player as live does.
func (s *state) dialogueLine(payload any) {
	ev, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || ev == nil || ev.DefinitionName != shantayName {
		return
	}
	if ev.Step.NPCText == introduction {
		ev.Player.SetAttribute(metAttribute, true)
	}
	if strings.Contains(ev.Text, himOrHer) {
		pronoun := "her"
		if ap := ev.Player.Appearance(); ap != nil && ap.IsMale() {
			pronoun = "him"
		}
		ev.Text = strings.Replace(ev.Text, himOrHer, pronoun, 1)
	}
}

func takeFine(p *game.Player) {
	p.Inventory().DeleteNumber(coinsID, fine)
	p.Inventory().RefreshItems()
}

func (s *state) dialogueAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.DefinitionName != shantayName {
		return
	}
	p := ev.Player
	if ev.Kind == "message" {
		switch ev.Text {
		case purchaseMessage:
			if p.Inventory().GetAddableAmount(game.NewItem(passID, 1)) < 1 {
				p.SendMessage("You cannot hold any more Shantay passes.")
				ev.End = true
				return
			}
			takeFine(p)
			bump250(p, passesBought250)
			p.Inventory().Adds(passID, 1)
			ev.Box = &game.NpcDialogueBox{Items: []int{passID}}
		case handOverMessage:
			takeFine(p)
			bump250(p, finesPaid250)
		case unlockMessage:
			s.release(p)
		}
		return
	}
	switch {
	case ev.Text == jailAction:
		s.lockUp(p)
		ev.Handled = true
	case ev.Action == "open_interface" && ev.Target == "Bank":
		// As captured, the bank opens the tick after
		// Shantay's line, once the chat has closed.
		s.later(p, 1, func() { game.BankOpen(p) })
		ev.Handled = true
		ev.End = true
	case ev.Action == "teleport" && ev.Target == "Port Sarim jail":
		s.sendToPortSarim(p)
		ev.Handled = true
	}
}

func (s *state) buyPass(e *plugins.NpcInteractionEvent) bool {
	s.shantaySays(e.Player, "buy-pass-dialogue", e.NPC)
	return true
}

// ---- Jail ----

type cell struct {
	tile                   [2]int
	minX, maxX, minY, maxY int
}

var (
	shantayCell   = cell{tile: [2]int{3296, 3124}, minX: 3295, maxX: 3297, minY: 3122, maxY: 3126}
	portSarimCell = cell{tile: [2]int{3014, 3180}, minX: 3013, maxX: 3014, minY: 3180, maxY: 3181}
)

const (
	prisonDoorID        = 2692
	prisonDoorX         = 3297
	prisonDoorY         = 3124
	prisonDoorRotation  = 2
	openPrisonDoorID    = 1548
	openPrisonDoorX     = 3298
	openPrisonDoorRot   = 3
	invisibleWallID     = 38848
	doorSound           = 71
	doorOpenTicks       = 2
	arrestDelay         = 3
	portSarimDoorID     = 9565
	portSarimDoorX      = 3014
	portSarimDoorY      = 3182
	portSarimDoorRot    = 3
	openPortSarimDoorID = 9566
	openPortSarimDoorY  = 3181
	openPortSarimRot    = 0
	pickLockAnimation   = 2094 // human_openingchest_mid
	pickLockSound       = 2402
	unlockSound         = 52
	pickLockRetryTicks  = 11
	pickLockRamp        = 4
	pickLockXP          = 4
	// pickLockFailXP is 0.5 upstream; the integer XP store
	// truncates it to 0, so no XP is granted on a fail.

	fadeOverlayUID = (161 << 16) | 1
	fadeOverlay    = 174
	fadeScript     = 948
	fadeCycles     = 50

	arrestedVariant = "arrested"
	lockedVariant   = "interacting-with-the-prison-door-while-locked-in-the-shantay-pass-jail"
	escapedVariant  = "interacting-with-the-prison-door-after-escaping-out-of-the-maximum-security-prison-or-the-shantay-pass-jail"
)

func inside(c cell, at game.Location) bool {
	return at.Z == 0 && at.X >= c.minX && at.X <= c.maxX && at.Y >= c.minY && at.Y <= c.maxY
}

// lockUp puts the player in the cell three ticks after the
// arrest message, and Shantay names the fine.
func (s *state) lockUp(p *game.Player) {
	bump250(p, jailings250)
	p.SetAttribute(jailedAttribute, true)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	s.later(p, arrestDelay, func() {
		if !boolAttr(p, jailedAttribute) {
			return
		}
		game.MovePlayerTo(p, game.Location{X: shantayCell.tile[0], Y: shantayCell.tile[1], Z: 0})
		s.shantaySays(p, arrestedVariant, nil)
	})
}

func (s *state) release(p *game.Player) {
	p.SetAttribute(jailedAttribute, false)
}

func fade(p *game.Player, out bool) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	// Mount-then-script in place of the upstream postScripts
	// mount (charter precedent; same packet order).
	snd.SendSubInterface(fadeOverlayUID, fadeOverlay, 1)
	args := []game.ClientScriptArg{
		game.ClientScriptInt(0), game.ClientScriptInt(255),
		game.ClientScriptInt(0), game.ClientScriptInt(0),
		game.ClientScriptInt(fadeCycles),
	}
	if !out {
		args[1], args[3] = game.ClientScriptInt(0), game.ClientScriptInt(255)
	}
	snd.SendClientScript(fadeScript, args...)
}

func (s *state) sendToPortSarim(p *game.Player) {
	bump250(p, transfers250)
	p.SetAttribute(jailedAttribute, false)
	p.SetAttribute(prisonerAttribute, true)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	fade(p, true)
	s.later(p, 2, func() {
		game.MovePlayerTo(p, game.Location{X: portSarimCell.tile[0], Y: portSarimCell.tile[1], Z: 0})
		s.later(p, 1, func() {
			fade(p, false)
			s.later(p, 2, func() {
				if snd := senderOf(p); snd != nil {
					snd.CloseSubInterface(fadeOverlayUID)
				}
			})
		})
	})
}

type doorLeaf struct {
	id, x, y, rotation int
}

// swingOpen swaps a closed door for its open leaf (and an
// invisible wall) for this player, then back.
func (s *state) swingOpen(p *game.Player, closed, open doorLeaf) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendObjectRemoval(closed.x, closed.y, 0, 0, closed.rotation)
	snd.SendObject(invisibleWallID, closed.x, closed.y, 0, 0, closed.rotation)
	snd.SendObject(open.id, open.x, open.y, 0, 0, open.rotation)
	s.later(p, doorOpenTicks, func() {
		snd.SendObjectRemoval(open.x, open.y, 0, 0, open.rotation)
		snd.SendObject(closed.id, closed.x, closed.y, 0, 0, closed.rotation)
	})
}

func (s *state) openPrisonDoor(e *plugins.ObjectInteractionEvent) bool {
	p := e.Player
	at := p.Location()
	fromInside := at.X <= prisonDoorX
	if fromInside && boolAttr(p, jailedAttribute) {
		lockedAt := func() { s.shantaySays(p, lockedVariant, nil) }
		if at.X != prisonDoorX {
			step(p, prisonDoorX, prisonDoorY)
			s.later(p, 1, lockedAt)
		} else {
			lockedAt()
		}
		return true
	}
	if boolAttr(p, escapedAttribute) {
		s.shantaySays(p, escapedVariant, nil)
		return true
	}
	closed := doorLeaf{id: prisonDoorID, x: prisonDoorX, y: prisonDoorY, rotation: prisonDoorRotation}
	open := doorLeaf{id: openPrisonDoorID, x: openPrisonDoorX, y: prisonDoorY, rotation: openPrisonDoorRot}
	through := func() {
		if fromInside {
			step(p, openPrisonDoorX, prisonDoorY)
		} else {
			step(p, prisonDoorX, prisonDoorY)
		}
		s.swingOpen(p, closed, open)
		if snd := senderOf(p); snd != nil {
			snd.SendSound(doorSound, 1, 0)
		}
	}
	if fromInside && at.X != prisonDoorX {
		step(p, prisonDoorX, prisonDoorY)
		s.later(p, 1, through)
	} else {
		through()
	}
	return true
}

func isPortSarimDoor(e *plugins.ObjectInteractionEvent) bool {
	return e.Location.X == portSarimDoorX && e.Location.Y == portSarimDoorY
}

func (s *state) openPortSarimDoor(e *plugins.ObjectInteractionEvent) bool {
	if !isPortSarimDoor(e) {
		return false
	}
	e.Player.SendMessage("The door seems to be fairly well locked.")
	return true
}

// pickChance is Mod Ash's published endpoints (Wiki): first
// try 0% at Thieving 1 to 39% at 99, rising with each
// failure to 82% / 127% (23% / 117% and 106% / 206% with a
// lockpick), reaching the top after four failures.
func pickChance(p *game.Player, failures int) float64 {
	level := p.Skills().CurrentLevel(game.SkillThieving)
	lockpick := p.Inventory().GetAmount(lockpickID) > 0
	atLevel := func(low, high float64) float64 {
		t := min(1, max(0, float64(level-1)/98))
		return low + (high-low)*t
	}
	var first, best float64
	if lockpick {
		first, best = atLevel(0.23, 1.17), atLevel(1.06, 2.06)
	} else {
		first, best = atLevel(0, 0.39), atLevel(0.82, 1.27)
	}
	return first + (best-first)*min(1, float64(failures)/pickLockRamp)
}

func (s *state) thievingXP(p *game.Player, amount int) {
	if s.isMembersWorld() {
		p.Skills().AddExperiences(game.SkillThieving, amount)
	}
}

func (s *state) pickedOpen(p *game.Player) {
	bump250(p, locksPicked250)
	p.SendMessage("You pick the lock on the prison door.")
	p.PerformAnimation(game.ResetAnimationID, 0)
	if snd := senderOf(p); snd != nil {
		snd.SendSound(pickLockSound, 1, 0)
	}
	s.thievingXP(p, pickLockXP)
	s.later(p, 1, func() {
		step(p, portSarimDoorX, portSarimDoorY)
		s.swingOpen(p,
			doorLeaf{id: portSarimDoorID, x: portSarimDoorX, y: portSarimDoorY, rotation: portSarimDoorRot},
			doorLeaf{id: openPortSarimDoorID, x: portSarimDoorX, y: openPortSarimDoorY, rotation: openPortSarimRot})
		if snd := senderOf(p); snd != nil {
			snd.SendSound(unlockSound, 1, 0)
			snd.SendSound(doorSound, 1, 0)
		}
	})
}

// pickAttempt identifies one player's current attempts at
// the lock; a new Pick-lock click supersedes the old chain.
type pickAttempt struct{ seq int }

// attemptPick is one attempt, then another every 11 ticks
// until the lock gives or the player moves off.
func (s *state) attemptPick(p *game.Player, failures int, from game.Location, attempt *pickAttempt) {
	s.mu.Lock()
	current := s.picking[p] == attempt
	s.mu.Unlock()
	if !current {
		return
	}
	at := p.Location()
	if at.X != from.X || at.Y != from.Y {
		return
	}
	bump250(p, pickAttempts250)
	p.SendMessage("You attempt to pick the lock on the door.")
	if s.rand() < pickChance(p, failures) {
		s.pickedOpen(p)
		return
	}
	// Fail XP 0.5 truncates to 0 in the integer store.
	s.later(p, 1, func() {
		p.PerformAnimation(pickLockAnimation, 0)
		if snd := senderOf(p); snd != nil {
			snd.SendSound(pickLockSound, 1, 0)
		}
		s.later(p, pickLockRetryTicks-1, func() {
			s.attemptPick(p, failures+1, from, attempt)
		})
	})
}

func (s *state) pickPortSarimLock(e *plugins.ObjectInteractionEvent) bool {
	if !isPortSarimDoor(e) {
		return false
	}
	p := e.Player
	if !inside(portSarimCell, p.Location()) {
		p.SendMessage("You simply cannot find a way to pick the lock from this side.")
		return true
	}
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	s.mu.Lock()
	s.pickSeq++
	attempt := &pickAttempt{seq: s.pickSeq}
	s.picking[p] = attempt
	s.mu.Unlock()
	start := func() { s.attemptPick(p, 0, p.Location(), attempt) }
	if p.Location().X != portSarimDoorX || p.Location().Y != openPortSarimDoorY {
		step(p, portSarimDoorX, openPortSarimDoorY)
	}
	s.later(p, 1, start)
	return true
}

// cellArea: leaving the cell without paying is an escape
// (logging out is not).
func cellArea(name string, c cell, attribute string) *game.Area {
	area := game.NewArea(name, []game.Boundary{
		game.NewBoundary(c.minX, c.maxX, c.minY, c.maxY, 0),
	})
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if logout || !actor.IsPlayer() {
			return
		}
		p := actor.AsPlayer()
		if p == nil || !boolAttr(p, attribute) {
			return
		}
		if inside(c, p.Location()) {
			return
		}
		p.SetAttribute(attribute, false)
		p.SetAttribute(escapedAttribute, true)
		bump250(p, escapes250)
	}
	return area
}

// Plugin is the registered ShantayPass plugin value.
var Plugin = plugins.Plugin{
	Name:        "ShantayPass",
	Description: "Shantay Pass: the gate into the desert, Shantay and his pass, and his jail.",
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.emit = api.EmitCustomEvent
		api.PersistAttribute(metAttribute, false)
		api.PersistAttribute(jailedAttribute, false)
		api.PersistAttribute(escapedAttribute, false)
		api.PersistAttribute(prisonerAttribute, false)
		api.PersistAttribute(warningsAttribute, 0)
		shared.registerShantayScoreboard250(api)
		api.OnObjectInteractionNamed("Shantay pass", map[string]plugins.ObjectInteractionHandler{
			"Go-through": shared.goThrough,
			"Look-at":    shared.lookAt,
		})
		api.OnNpcInteraction("Shantay Guard", map[string]plugins.NpcInteractionHandler{
			"Pass": shared.passGuard,
		})
		api.OnNpcInteraction(shantayName, map[string]plugins.NpcInteractionHandler{
			"Buy-pass": shared.buyPass,
		})
		api.OnInterfaceActionClick(shared.warningClick)
		api.OnPlayerLogin(shared.restoreWarningVarbit)
		api.OnNpcDialogueCondition(shared.answerCondition)
		api.OnCustomEvent("npc-dialogue:line", shared.dialogueLine)
		api.OnCustomEvent("npc-dialogue:action", shared.dialogueAction)
		api.OnObjectClick([]int{prisonDoorID}, 1, shared.openPrisonDoor)
		api.OnObjectClick([]int{portSarimDoorID}, 1, shared.openPortSarimDoor)
		api.OnObjectClick([]int{portSarimDoorID}, 5, shared.pickPortSarimLock)
		api.RegisterArea(cellArea("ShantayPassJail", shantayCell, jailedAttribute))
		api.RegisterArea(cellArea("PortSarimJail", portSarimCell, prisonerAttribute))
	},
}

func init() { plugins.Register(Plugin) }
