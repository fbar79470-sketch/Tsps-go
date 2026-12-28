package quests

import (
	"math/rand/v2"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Recruitment Drive (RecruitmentDrive.Quest.js, 314
// lines + recruitmentdrive/*.js, 1,952 lines, members).
// The words come from the "Recruitment Drive" transcript
// page; this plugin picks Sir Amik Varze's (4771, shared
// with Black Knights' Fortress) and Sir Tiffy Cashien's
// (4687) conversations, answers their prose conditions
// and runs the training grounds: a run of five of the
// seven rooms (recruitmentdrive_rooms.go) and each
// room's puzzle. Behaviour is aligned with the user's
// whole-quest rsprox capture (revision 242.1).
//
// Stages (varbit 657 rd_main, varp 496): 0 not started;
// 1 recommended by Sir Amik; 2 taken to the training
// grounds at least once (rd_spoke_to_tiffy 692 = 1); 3
// every test passed (set as the fifth room's line
// closes): Sir Tiffy's finishing conversation plays at
// once, and again on a talk if it was left; 4 complete
// (rd_main 2). A run itself lives only in the session:
// logging out, dying or leaving the grounds ends it.
//
// Rewards: 1 Quest point, 1,000.5 Prayer, Herblore and
// Agility XP, 3,000 coins and an initiate sallet. The
// Go XP surface is whole points, so the half point is
// dropped (1,000) — a named gap.
//
// Go-side gaps: ObstacleRunner has no exported surface,
// so bridge/door/stone-door walks queue one walk to the
// far tile instead of a runner run; there is no
// onWalkRoute hook, so Sir Tinley's patience count is
// interrupted by object/NPC/item clicks and talks but
// not by a bare walk click; Sir Leye's hint arrow has
// no entity-hint sender surface and is skipped. The
// exit-door swap rides the per-player map-object
// hide/show plus owner runtime objects instead of
// sendObject packets.

const (
	rdPage       = "Recruitment Drive"
	rdVarbit     = 657
	rdStartHook  = "quest:recruitment-drive:start"
	rdAmikNPCID  = 4771
	rdTiffyNPCID = 4687

	rdStageStarted  = 1
	rdStageTesting  = 2
	rdStageReturn   = 3
	rdStageComplete = 4

	rdVariantAmikStart   = "starting-out-talking-to-sir-amik-varze"
	rdVariantAmikAgain   = "starting-out-talking-to-sir-amik-varze-talking-to-sir-amik-varze-again"
	rdVariantTiffyStart  = "starting-out-talking-to-sir-tiffy-cashien-after-starting-the-quest"
	rdVariantTiffyFail   = "the-tests-upon-failing-a-test"
	rdVariantTiffyRetry  = "the-tests-talking-to-sir-tiffy-cashien-after-attempting-the-tests-once"
	rdVariantTiffyFinish = "finishing-up"
	rdAmikRequirementsID = "zDFMYL"
	rdTiffyNotReadyID    = "vAdG3I"
	rdTiffyReadyID       = "JI9IMB"
	rdQuestCompleteID    = "oqnyB5"
	rdRespawnMessageID   = "rMlr3k"

	rdRoomsPerRun       = 5
	rdKuamRoom          = 3
	rdFadeUID           = (161 << 16) | 1
	rdFadeInterface     = 174
	rdFadeScript        = 948
	rdMinimapVarbit     = 6719
	rdMinimapOff        = 2
	rdSpokeToTiffyVar   = 692
	rdInviswallID       = 38848
	rdDoorInactiveID    = 7375
	rdDoorOpenSound     = 62
	rdSilenceTrack      = 147
	rdInitiateSalletID  = 5574
	rdRewardXP          = 1000
	rdRewardCoins       = 3000
	rdBlackKnightsKey   = "black_knights_fortress"
	rdDruidicRitualKey  = "druidic_ritual"
	rdKuamDefeatVariant = "the-tests-sir-kuam-ferentse-defeating-sir-leye"
	rdTableTouchVariant = "the-tests-lady-table-touching-a-statue"
	rdTableFailID       = "Hsk37b"
)

var rdFaladorReturn = game.Location{X: 2996, Y: 3375, Z: 0}

var rdPassedVarbits = []int{659, 660, 661, 662, 663, 664, 665}
var rdRunVarbits = []int{659, 660, 661, 662, 663, 664, 665, 690, 691}
var rdSideVarbits = []int{
	658, 659, 660, 661, 662, 663, 664, 665, 666, 667, 670, 671, 672, 673,
	674, 675, 676, 677, 678, 679, 680, 681, 682, 683, 684, 685, 686, 687,
	688, 689, 690, 691,
}

var rdPassConditionIDs = []string{"DBOLHO", "crzBa_", "d7FuHu"}

// rdRoom is one of the seven rooms, by the cache's room
// numbers (rd_roomN_complete 659-665): landing tile, the
// exit door and its open state, the entrance portal and
// the jingle the door plays.
type rdRoom struct {
	number         int
	key            string
	npc            int
	landing        game.Location
	doorID         int
	doorX, doorY   int
	doorFace       int
	openX, openY   int
	openFace       int
	portal         int
	jingle         int
	completeVarbit int
}

var rdRooms = []rdRoom{
	{1, "spishyus", 4679, game.Location{X: 2490, Y: 4972}, 7274, 2472, 4972, 0, 2471, 4972, 1, 7272, 160, 659},
	{2, "table", 4680, game.Location{X: 2460, Y: 4979}, 7302, 2447, 4979, 0, 2446, 4979, 1, 7288, 155, 660},
	{3, "kuam", 4681, game.Location{X: 2455, Y: 4964}, 7317, 2463, 4963, 2, 2464, 4963, 3, 7315, 162, 661},
	{4, "tinley", 4683, game.Location{X: 2471, Y: 4956}, 7320, 2480, 4956, 2, 2481, 4956, 3, 7318, 161, 662},
	{5, "ren", 4684, game.Location{X: 2439, Y: 4956}, 7323, 2446, 4956, 2, 2447, 4956, 3, 7321, 159, 663},
	{6, "cheevers", 4685, game.Location{X: 2467, Y: 4940}, 7326, 2478, 4940, 2, 2479, 4940, 3, 7324, 131, 664},
	{7, "hynn", 4686, game.Location{X: 2451, Y: 4935}, 7354, 2452, 4943, 1, 2452, 4944, 2, 7352, 156, 665},
}

func rdRoomByNumber(number int) *rdRoom {
	for index := range rdRooms {
		if rdRooms[index].number == number {
			return &rdRooms[index]
		}
	}
	return nil
}

func rdRoomByDoor(objectID int) *rdRoom {
	for index := range rdRooms {
		if rdRooms[index].doorID == objectID {
			return &rdRooms[index]
		}
	}
	return nil
}

func rdRoomByPortal(objectID int) *rdRoom {
	for index := range rdRooms {
		if rdRooms[index].portal == objectID {
			return &rdRooms[index]
		}
	}
	return nil
}

// rdPickRooms is five rooms in a random order, Sir
// Kuam's among them. random returns [0, 1).
func rdPickRooms(random func() float64) []int {
	others := []int{}
	for _, room := range rdRooms {
		if room.number != rdKuamRoom {
			others = append(others, room.number)
		}
	}
	shuffle := func(list []int) {
		for i := len(list) - 1; i > 0; i-- {
			j := int(random() * float64(i+1))
			list[i], list[j] = list[j], list[i]
		}
	}
	shuffle(others)
	order := append([]int{rdKuamRoom}, others[:rdRoomsPerRun-1]...)
	shuffle(order)
	return order
}

func rdInGrounds(location game.Location) bool {
	return location.Z == 0 && location.X >= 2430 && location.X <= 2500 &&
		location.Y >= 4925 && location.Y <= 4990
}

// rdUnit is one room's unit: enter/clear plus the door
// hooks (lockedDoor/canOpen/openingDoor).
type rdUnit struct {
	enter       func(p *game.Player)
	clear       func(p *game.Player)
	lockedDoor  func(p *game.Player) bool
	canOpen     func(p *game.Player) bool
	openingDoor func(p *game.Player)
}

type rdRun struct {
	order []int
	index int
	done  map[int]bool
	phase string
}

type recruitmentDrive struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	random    func() float64
	units     map[int]*rdUnit
	runs      map[*game.Player]*rdRun
	moving    map[*game.Player]bool
	sequences map[*game.Player]int
	leaving   map[*game.Player]bool
	asked     map[*game.Player]map[string]bool

	// Room state (recruitmentdrive_rooms.go).
	spishyus          map[*game.Player]*rdSpishyusState
	table             map[*game.Player]*rdTableState
	kuam              map[*game.Player]*rdKuamState
	tinley            map[*game.Player]*rdTinleyState
	ren               map[*game.Player]*rdRenState
	cheevers          map[*game.Player]*rdCheeversState
	hynn              map[*game.Player]int
	hynnAmountActions map[*game.Player]*game.EnteredAmountAction
}

// ---- transcript helpers ----

func (q *recruitmentDrive) variantSteps(name string) []definition.DialogueStep {
	record := q.rt.transcriptRecord(rdPage)
	if record == nil {
		return nil
	}
	return record.Variants[name]
}

// rdFindCondition finds a condition step's body by id.
func rdFindCondition(steps []definition.DialogueStep, id string) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type == "condition" && step.ID == id {
			return step.Steps
		}
		if nested := rdFindCondition(step.Steps, id); nested != nil {
			return nested
		}
		for _, option := range step.Options {
			if nested := rdFindCondition(option.Steps, id); nested != nil {
				return nested
			}
		}
	}
	return nil
}

// rdLine is one extracted transcript line.
type rdLine struct {
	speaker  string
	text     string
	player   string
	isPlayer bool
}

// rdLines extracts the line/player steps of a step list.
func rdLines(steps []definition.DialogueStep) []rdLine {
	var out []rdLine
	for _, step := range steps {
		if step.HasPlayer {
			out = append(out, rdLine{player: step.PlayerText, isPlayer: true})
		} else if step.Type == "line" {
			out = append(out, rdLine{speaker: step.Speaker, text: step.Text})
		}
	}
	return out
}

func (q *recruitmentDrive) named(p *game.Player, text string) string {
	return replaceFoldAll(text, "[player name]", p.GetDisplayName())
}

// ---- dialogue say/held ----

// rdEntry is one say() entry.
type rdEntry struct {
	npc       int
	text      string
	player    bool
	statement bool
	onShow    func()
}

// say plays entries as a dialogue chain with continues,
// then runs then once the last is continued.
func (q *recruitmentDrive) say(p *game.Player, entries []rdEntry, then func()) {
	manager := p.GetDialogueManager()
	if manager == nil {
		if then != nil {
			then()
		}
		return
	}
	builder := game.NewDialogueChainBuilder()
	index := 0
	for _, entry := range entries {
		if entry.onShow != nil {
			onShow := entry.onShow
			var action game.Dialogue
			action = game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				onShow()
				if manager.GetCurrent() == action {
					manager.Advance()
				}
			})).WithSelfAdvancing(true)
			builder.Add(action)
			index++
		}
		switch {
		case entry.statement:
			builder.Add(game.NewStatementDialogue(index, q.named(p, entry.text)))
		case entry.player:
			builder.Add(game.NewPlayerDialogue(index, q.named(p, entry.text)))
		default:
			builder.Add(game.NewNpcDialogue(index, entry.npc, q.named(p, entry.text)))
		}
		index++
	}
	var closing game.Dialogue
	closing = game.NewActionDialogue(index, game.DialogueActionFunc(func() {
		manager.Reset()
		if sender := questSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if then != nil {
			then()
		}
	})).WithSelfAdvancing(true)
	builder.Add(closing)
	manager.StartDialogues(builder)
}

// heldLine shows one NPC line with its continue held
// back, left showing until replaced.
func (q *recruitmentDrive) heldLine(p *game.Player, npcID int, text string) {
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	var action game.Dialogue
	action = game.NewActionDialogue(0, game.DialogueActionFunc(func() {
		game.NewNpcDialogue(0, npcID, q.named(p, text)).SendHeld(p)
	})).WithSelfAdvancing(true)
	manager.StartDialogues(game.NewDialogueChainBuilder().Add(action))
}

func (q *recruitmentDrive) closeChat(p *game.Player) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

func (q *recruitmentDrive) fade(p *game.Player, out bool) {
	sender := sceneSenderOf(p)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(rdFadeUID, rdFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: rdFadeScript, Args: args},
			},
		})
}

func (q *recruitmentDrive) closeFade(p *game.Player) {
	if sender := sceneSenderOf(p); sender != nil {
		sender.CloseSubInterface(rdFadeUID)
	}
}

// ---- sequencing ----

func (q *recruitmentDrive) sequence(p *game.Player) {
	if q.sequences == nil {
		q.sequences = map[*game.Player]int{}
	}
	q.sequences[p]++
}

func (q *recruitmentDrive) later(p *game.Player, ticks int, fn func()) {
	token := q.sequences[p]
	scheduleLater(q.rt, ticks, func() {
		if !p.IsRegistered() || q.sequences[p] != token {
			return
		}
		fn()
	})
}

// whenChatClear runs fn once the chatbox is clear,
// unless a newer course sequence started meanwhile.
func (q *recruitmentDrive) whenChatClear(p *game.Player, fn func()) {
	token := q.sequences[p]
	var check func()
	check = func() {
		if !p.IsRegistered() || q.sequences[p] != token {
			return
		}
		promptOpen := false
		if registry := q.api.MultiChatboxPrompt(); registry != nil {
			_, _, promptOpen = registry.GetPending(p)
		}
		if (p.GetDialogueManager() != nil && p.GetDialogueManager().IsActive()) ||
			promptOpen {
			scheduleLater(q.rt, 1, check)
			return
		}
		fn()
	}
	scheduleLater(q.rt, 1, check)
}

func (q *recruitmentDrive) teleport(p *game.Player, tile game.Location) {
	if q.moving == nil {
		q.moving = map[*game.Player]bool{}
	}
	q.moving[p] = true
	p81Move(p, tile)
	delete(q.moving, p)
}

// ---- run state ----

func (q *recruitmentDrive) run(p *game.Player) *rdRun { return q.runs[p] }

func (q *recruitmentDrive) currentRoom(p *game.Player) *rdRoom {
	state := q.run(p)
	if state == nil || state.index >= len(state.order) {
		return nil
	}
	return rdRoomByNumber(state.order[state.index])
}

func (q *recruitmentDrive) inRoom(p *game.Player, number int) bool {
	state := q.run(p)
	return state != nil && state.phase == "room" &&
		state.index < len(state.order) && state.order[state.index] == number
}

func (q *recruitmentDrive) isPassed(p *game.Player, number int) bool {
	state := q.run(p)
	return state != nil && state.done[number]
}

func (q *recruitmentDrive) passedCount(p *game.Player) int {
	if state := q.run(p); state != nil {
		return len(state.done)
	}
	return 0
}

func (q *recruitmentDrive) clearItems(p *game.Player) {
	if p.Inventory() != nil {
		p.Inventory().ResetItems()
		p.Inventory().RefreshItems()
	}
	if p.Equipment() != nil && len(p.Equipment().GetValidItems()) > 0 {
		p.Equipment().ResetItems()
		p.Equipment().RefreshItems()
		p.Flags = p.Flags.Set(game.FlagAppearance)
	}
}

func (q *recruitmentDrive) varbit(p *game.Player, id int) int {
	if sender := questSenderOf(p); sender != nil {
		return sender.GetVarbit(id)
	}
	return 0
}

func (q *recruitmentDrive) setVarbit(p *game.Player, id, value int) {
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (q *recruitmentDrive) clearVarbits(p *game.Player, ids []int) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	for _, id := range ids {
		if sender.GetVarbit(id) != 0 {
			sender.SendVarbit(id, 0)
		}
	}
}

func (q *recruitmentDrive) clearUnits(p *game.Player) {
	for _, unit := range q.units {
		if unit.clear != nil {
			unit.clear(p)
		}
	}
}

// abandon leaves the grounds' state behind without
// moving the player (logout, death, teleported away).
func (q *recruitmentDrive) abandon(p *game.Player) {
	if q.runs[p] == nil {
		return
	}
	delete(q.runs, p)
	q.sequence(p)
	q.clearUnits(p)
	q.clearVarbits(p, rdSideVarbits)
	q.closeFade(p)
	q.setVarbit(p, rdMinimapVarbit, 0)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
}

func (q *recruitmentDrive) enterRoom(p *game.Player) {
	room, state := q.currentRoom(p), q.run(p)
	if room == nil || state == nil {
		return
	}
	state.phase = "room"
	if unit := q.units[room.number]; unit != nil && unit.enter != nil {
		unit.enter(p)
	}
}

// travel is Sir Tiffy's trip in, from the continue of
// "Jolly good show!".
func (q *recruitmentDrive) travel(p *game.Player) {
	q.travelOrder(p, rdPickRooms(q.random))
}

func (q *recruitmentDrive) travelOrder(p *game.Player, order []int) {
	lines := q.travelLines()
	if q.runs == nil {
		q.runs = map[*game.Player]*rdRun{}
	}
	q.runs[p] = &rdRun{order: append([]int(nil), order...), done: map[int]bool{}, phase: "travel"}
	q.sequence(p)
	q.clearUnits(p)
	q.clearVarbits(p, rdSideVarbits)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	q.closeChat(p)
	q.fade(p, true)
	held := func(index int) func() {
		return func() {
			if index < len(lines) {
				q.heldLine(p, rdTiffyNPCID, lines[index])
			}
		}
	}
	q.later(p, 2, func() {
		q.setVarbit(p, rdMinimapVarbit, rdMinimapOff)
		held(0)()
	})
	q.later(p, 5, held(1))
	q.later(p, 8, held(2))
	q.later(p, 11, func() {
		q.closeChat(p)
		at := p.Location()
		nearTiffy := abs(at.X-2997) <= 3 && abs(at.Y-3373) <= 3 && at.Z == 0
		if !nearTiffy || !q.inventoryReady(p) {
			q.abandon(p)
			return
		}
		if room := q.currentRoom(p); room != nil {
			q.teleport(p, room.landing)
		}
	})
	q.later(p, 13, func() {
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		q.fade(p, false)
		q.whenChatClear(p, func() { q.closeFade(p) })
		q.enterRoom(p)
	})
}

// travelLines is "Here we go! ...", "Oops, ...",
// "And... Here we are! ..." from the JI9IMB branch.
func (q *recruitmentDrive) travelLines() []string {
	steps := rdFindCondition(q.variantSteps(rdVariantTiffyStart), rdTiffyReadyID)
	lines := rdLines(steps)
	var out []string
	for index, line := range lines {
		if index == 0 {
			continue
		}
		out = append(out, line.text)
	}
	return out
}

// passRoom marks a room's puzzle solved; returns how
// many rooms of the run are passed, this one included.
func (q *recruitmentDrive) passRoom(p *game.Player, number int) int {
	state := q.run(p)
	if state == nil || state.done[number] {
		return q.passedCount(p)
	}
	state.done[number] = true
	if room := rdRoomByNumber(number); room != nil {
		q.setVarbit(p, room.completeVarbit, 1)
	}
	return len(state.done)
}

// passLines is the observer's lines for a solved room,
// by how many rooms of the run are passed.
func (q *recruitmentDrive) passLines(count int) []string {
	id := rdPassConditionIDs[0]
	if count >= rdRoomsPerRun {
		id = rdPassConditionIDs[2]
	} else if count == rdRoomsPerRun-1 {
		id = rdPassConditionIDs[1]
	}
	var out []string
	for _, line := range rdLines(rdFindCondition(q.variantSteps(rdKuamDefeatVariant), id)) {
		out = append(out, line.text)
	}
	return out
}

func (q *recruitmentDrive) sayPassed(p *game.Player, npcID, count int) {
	var entries []rdEntry
	for _, text := range q.passLines(count) {
		entries = append(entries, rdEntry{npc: npcID, text: text})
	}
	q.say(p, entries, func() {
		if count >= rdRoomsPerRun {
			q.finish(p)
		}
	})
}

// failLine is "No... I am very sorry. ..." (every
// observer's failure line, Lady Table's Hsk37b).
func (q *recruitmentDrive) failLine() string {
	lines := rdLines(rdFindCondition(q.variantSteps(rdTableTouchVariant), rdTableFailID))
	if len(lines) == 0 {
		return ""
	}
	return lines[0].text
}

// fail ends the room: entries show first, then the fade
// and the trip back. heldTicks holds the line with no
// continue for that many ticks (Sir Ren's riddle).
func (q *recruitmentDrive) fail(p *game.Player, entries []rdEntry, heldTicks int) {
	state := q.run(p)
	if state == nil || state.phase == "failing" {
		return
	}
	state.phase = "failing"
	q.sequence(p)
	out := func() {
		q.fade(p, true)
		q.later(p, 3, func() { q.returnToTiffy(p, true) })
	}
	switch {
	case len(entries) == 0:
		out()
	case heldTicks > 0:
		q.heldLine(p, entries[0].npc, entries[0].text)
		q.later(p, heldTicks, func() {
			q.closeChat(p)
			out()
		})
	default:
		q.say(p, entries, nil)
		q.whenChatClear(p, out)
	}
}

func (q *recruitmentDrive) returnToTiffy(p *game.Player, faded bool) {
	delete(q.runs, p)
	q.clearUnits(p)
	q.clearVarbits(p, rdSideVarbits)
	q.clearItems(p)
	q.teleport(p, rdFaladorReturn)
	q.later(p, 5, func() {
		if faded {
			q.fade(p, false)
		}
		q.rt.startTranscript(p, rdTiffyNPCID, rdPage, rdVariantTiffyFail, nil)
		q.whenChatClear(p, func() {
			q.closeFade(p)
			q.setVarbit(p, rdMinimapVarbit, 0)
		})
	})
}

func (q *recruitmentDrive) canLeave(p *game.Player) bool {
	state := q.run(p)
	return state != nil && (state.phase == "room" || state.phase == "arriving")
}

func (q *recruitmentDrive) quitPrompt(p *game.Player) {
	if !q.canLeave(p) {
		return
	}
	q.api.SendMultiChatboxPrompt(p, "Quit the Training Grounds?",
		"YES", plugins.PromptCallback(func(*game.Player, int, string) { q.quit(p) }),
		"NO", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

func (q *recruitmentDrive) quit(p *game.Player) {
	state := q.run(p)
	if state == nil || !q.canLeave(p) {
		return
	}
	state.phase = "failing"
	q.sequence(p)
	q.later(p, 1, func() { q.returnToTiffy(p, false) })
}

// finish is the fifth room's last line closed: the
// fade, the trip back and Sir Tiffy's welcome.
func (q *recruitmentDrive) finish(p *game.Player) {
	state := q.run(p)
	if state == nil {
		return
	}
	state.phase = "finishing"
	q.sequence(p)
	// Saved now: closing or leaving Sir Tiffy's welcome
	// must not cost the five passes.
	if q.quest.GetStage(p) < rdStageReturn {
		q.quest.SetStage(p, rdStageReturn)
	}
	q.fade(p, true)
	q.later(p, 3, func() {
		delete(q.runs, p)
		q.clearUnits(p)
		q.clearItems(p)
		q.teleport(p, rdFaladorReturn)
	})
	q.later(p, 7, func() {
		var keep []int
		for _, id := range rdSideVarbits {
			if !containsInt(rdPassedVarbits, id) {
				keep = append(keep, id)
			}
		}
		q.clearVarbits(p, keep)
		q.setVarbit(p, rdMinimapVarbit, 0)
		q.fade(p, false)
		q.playFinish(p)
		q.whenChatClear(p, func() { q.closeFade(p) })
	})
}

// exitDoor opens a solved room's exit door from the
// doorway and moves the player on.
func (q *recruitmentDrive) exitDoor(p *game.Player, room *rdRoom) {
	state := q.run(p)
	if state == nil || state.phase != "room" {
		return
	}
	state.phase = "door"
	q.sequence(p)
	q.hideMapObject(p, room.doorID, room.doorX, room.doorY)
	inviswall := game.NewGameObject(rdInviswallID,
		game.Location{X: room.doorX, Y: room.doorY, Z: 0}, 0, room.doorFace, nil).SetOwner(p)
	openDoor := game.NewGameObject(rdDoorInactiveID,
		game.Location{X: room.openX, Y: room.openY, Z: 0}, 0, room.openFace, nil).SetOwner(p)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(inviswall, true)
		manager.Register(openDoor, true)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(rdDoorOpenSound, 255, 0)
		sender.SendPacket(protocol.EncodePlaySong(rdSilenceTrack, protocol.SongFadeDefaults))
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendJingle(room.jingle, 0)
	}
	p81WalkTo(p, game.Location{X: room.openX, Y: room.openY, Z: 0}, nil)
	q.later(p, 1, func() {
		if unit := q.units[room.number]; unit != nil && unit.clear != nil {
			unit.clear(p)
		}
		q.clearItems(p)
		var clear []int
		for _, id := range rdSideVarbits {
			if !containsInt(rdRunVarbits, id) {
				clear = append(clear, id)
			}
		}
		q.clearVarbits(p, clear)
	})
	q.later(p, 2, func() {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(openDoor, true)
			manager.Deregister(inviswall, true)
		}
		q.showMapObject(p, room.doorID, room.doorX, room.doorY)
	})
	q.later(p, 3, func() {
		if state.index >= len(state.order)-1 {
			state.phase = "room"
			q.finish(p)
			return
		}
		state.index++
		if next := q.currentRoom(p); next != nil {
			q.teleport(p, next.landing)
		}
		state.phase = "arriving"
		q.later(p, 2, func() { q.enterRoom(p) })
	})
}

type rdObjectHider interface {
	HideMapObjectFor(id, x, y, z int) bool
	ShowMapObjectFor(id, x, y, z int)
}

type rdObjectsAccessor interface {
	Objects() rdObjectHider
}

func (q *recruitmentDrive) hideMapObject(p *game.Player, id, x, y int) {
	if p == nil || p.Session == nil {
		return
	}
	if acc, ok := p.Session.(rdObjectsAccessor); ok && acc.Objects() != nil {
		acc.Objects().HideMapObjectFor(id, x, y, 0)
	}
}

func (q *recruitmentDrive) showMapObject(p *game.Player, id, x, y int) {
	if p == nil || p.Session == nil {
		return
	}
	if acc, ok := p.Session.(rdObjectsAccessor); ok && acc.Objects() != nil {
		acc.Objects().ShowMapObjectFor(id, x, y, 0)
	}
}

func (q *recruitmentDrive) handleDoor(p *game.Player, objectID int) bool {
	room := rdRoomByDoor(objectID)
	if room == nil || q.run(p) == nil {
		return false
	}
	if !q.inRoom(p, room.number) {
		return true
	}
	if !q.isPassed(p, room.number) {
		if unit := q.units[room.number]; unit != nil && unit.lockedDoor != nil &&
			unit.lockedDoor(p) {
			return true
		}
		p.SendMessage("You have not completed this room's puzzle yet.")
		return true
	}
	if unit := q.units[room.number]; unit != nil && unit.canOpen != nil &&
		!unit.canOpen(p) {
		p.SendMessage("You have not completed this room's puzzle yet.")
		return true
	}
	if unit := q.units[room.number]; unit != nil && unit.openingDoor != nil {
		unit.openingDoor(p)
	}
	q.exitDoor(p, room)
	return true
}

func (q *recruitmentDrive) handlePortal(p *game.Player, objectID int) bool {
	if rdRoomByPortal(objectID) == nil || q.run(p) == nil {
		return false
	}
	q.quitPrompt(p)
	return true
}

// handleKeyOnDoor: using an item on an exit door is
// opening it (Miss Cheevers' key).
func (q *recruitmentDrive) handleKeyOnDoor(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil ||
		rdRoomByDoor(event.ObjectID) == nil || q.run(event.Player) == nil {
		return
	}
	event.Handled = q.handleDoor(event.Player, event.ObjectID)
}

// ---- the quest ----

func (q *recruitmentDrive) inventoryReady(p *game.Player) bool {
	return p.Inventory() != nil && p.Inventory().IsEmpty() &&
		p.Equipment() != nil && len(p.Equipment().GetValidItems()) == 0
}

func (q *recruitmentDrive) questComplete(p *game.Player, key string) bool {
	quest := q.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

func (q *recruitmentDrive) meetsRequirements(p *game.Player) bool {
	return q.questComplete(p, rdBlackKnightsKey) &&
		q.questComplete(p, rdDruidicRitualKey)
}

func (q *recruitmentDrive) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, q.quest.GetStage(ctx.Player)
	if ctx.NpcID == rdAmikNPCID {
		if stage >= rdStageComplete {
			return nil
		}
		variant := rdVariantAmikStart
		if stage >= rdStageStarted {
			variant = rdVariantAmikAgain
		}
		return p81Variant(rdPage, variant)
	}
	if ctx.NpcID == rdTiffyNPCID {
		if q.run(p) != nil {
			return nil
		}
		if q.asked == nil {
			q.asked = map[*game.Player]map[string]bool{}
		}
		q.asked[p] = map[string]bool{}
		switch stage {
		case rdStageStarted:
			return p81Variant(rdPage, rdVariantTiffyStart)
		case rdStageTesting:
			return p81Variant(rdPage, rdVariantTiffyRetry)
		case rdStageReturn:
			return p81Variant(rdPage, rdVariantTiffyFinish)
		}
	}
	return nil
}

func (q *recruitmentDrive) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	if event.NpcID == rdAmikNPCID && event.StepID == rdAmikRequirementsID {
		return p81Answer(!q.meetsRequirements(p))
	}
	if event.NpcID != rdTiffyNPCID {
		return nil
	}
	switch event.StepID {
	case rdTiffyNotReadyID:
		return p81Answer(!q.inventoryReady(p))
	case rdTiffyReadyID:
		return p81Answer(q.inventoryReady(p))
	}
	return nil
}

func (q *recruitmentDrive) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != rdAmikNPCID || event.Hook != rdStartHook {
		return
	}
	if q.quest.GetStage(event.Player) == 0 {
		q.quest.SetStage(event.Player, rdStageStarted)
	}
}

func (q *recruitmentDrive) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != rdTiffyNPCID || event.StepID != rdTiffyReadyID {
		return
	}
	stage := q.quest.GetStage(event.Player)
	if stage == rdStageStarted || stage == rdStageTesting {
		if q.leaving == nil {
			q.leaving = map[*game.Player]bool{}
		}
		q.leaving[event.Player] = true
	}
}

// handleLine: "Jolly good show! ..." is continued by
// the player; the three lines after it are live's timed
// trip (the course), so the transcript stops there.
func (q *recruitmentDrive) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != rdTiffyNPCID || !q.leaving[event.Player] {
		return
	}
	p := event.Player
	steps := rdFindCondition(q.variantSteps(rdVariantTiffyStart), rdTiffyReadyID)
	lines := rdLines(steps)
	if len(lines) == 0 {
		return
	}
	if event.Step.Text == lines[0].text {
		event.Before = func() {
			if q.quest.GetStage(p) < rdStageTesting {
				q.quest.SetStage(p, rdStageTesting)
			}
			q.setVarbit(p, rdSpokeToTiffyVar, 1)
		}
		event.After = func() {
			delete(q.leaving, p)
			q.travel(p)
		}
		return
	}
	for _, line := range lines[1:] {
		if event.Step.Text == line.text {
			event.Skip = true
			return
		}
	}
}

// handleChoice records Sir Tiffy's menu options already
// asked in this conversation.
func (q *recruitmentDrive) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != rdTiffyNPCID {
		return
	}
	if asked := q.asked[event.Player]; asked != nil {
		asked[event.Option] = true
	}
}

// handleMenu drops the options already asked from Sir
// Tiffy's menu when it comes back.
func (q *recruitmentDrive) handleMenu(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != rdTiffyNPCID || event.Via != "other" {
		return
	}
	asked := q.asked[event.Player]
	if len(asked) == 0 {
		return
	}
	kept := event.Options[:0]
	for _, option := range event.Options {
		if !asked[option.Text] {
			kept = append(kept, option)
		}
	}
	event.Options = kept
}

func (q *recruitmentDrive) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != rdTiffyNPCID || event.StepID != rdQuestCompleteID {
		return
	}
	event.Handled = true
	event.End = true
	p := event.Player
	if q.quest.GetStage(p) < rdStageTesting || q.quest.IsComplete(p) {
		return
	}
	// The respawn message shows before the completion's
	// own.
	if message := q.respawnMessage(); message != "" {
		p.SendMessage(message)
	}
	q.quest.Complete(p, CompleteOptions{})
}

func (q *recruitmentDrive) respawnMessage() string {
	for _, step := range q.variantSteps(rdVariantTiffyFinish) {
		if step.ID == rdRespawnMessageID {
			return step.Text
		}
	}
	return ""
}

// playFinish plays Sir Tiffy's finishing conversation
// once the grounds' last room is passed.
func (q *recruitmentDrive) playFinish(p *game.Player) {
	if q.quest.GetStage(p) < rdStageTesting {
		return
	}
	q.rt.startTranscript(p, rdTiffyNPCID, rdPage, rdVariantTiffyFinish, nil)
}

func (q *recruitmentDrive) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	if q.quest.GetStage(p) >= rdStageTesting {
		q.setVarbit(p, rdSpokeToTiffyVar, 1)
	}
	// A run never outlives the session; a recruit who
	// logs in on the grounds is put by Sir Tiffy, their
	// room's items gone.
	stage := q.quest.GetStage(p)
	if stage >= rdStageStarted && stage < rdStageComplete &&
		rdInGrounds(p.Location()) {
		q.clearItems(p)
		p81Move(p, rdFaladorReturn)
	}
	q.rt.refreshQuestList(p, false)
}

func (q *recruitmentDrive) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= rdStageComplete:
		return []string{
			"<str>Sir Amik Varze recommended me to the Temple Knights.</str>",
			"<str>I passed five of Sir Tiffy's tests in a row in the training</str>",
			"<str>grounds and joined the Temple Knights.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= rdStageReturn:
		return []string{
			"<str>I passed all five of Sir Tiffy's tests.</str>",
			"",
			"I should speak to <col=800000>Sir Tiffy Cashien</col> in",
			"<col=800000>Falador Park</col> to finish my recruitment.",
		}
	case stage >= rdStageTesting:
		return []string{
			"<str>Sir Amik Varze recommended me to the Temple Knights.</str>",
			"",
			"I must pass <col=800000>five tests in a row</col> in the Temple Knights'",
			"training grounds. <col=800000>Sir Tiffy Cashien</col> in <col=800000>Falador Park</col>",
			"will take me there when I have an <col=800000>empty inventory</col>",
			"and no equipment.",
		}
	case stage >= rdStageStarted:
		return []string{
			"<str>Sir Amik Varze recommended me to the Temple Knights.</str>",
			"",
			"I should speak to <col=800000>Sir Tiffy Cashien</col> in",
			"<col=800000>Falador Park</col> to be tested.",
			"",
			"I need an <col=800000>empty inventory</col> and no equipment.",
		}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>Sir Amik Varze</col>",
			"on the upper floor of the <col=800000>White Knights' Castle</col>.",
			"",
			"I need to have completed <col=800000>Black Knights' Fortress</col>",
			"and <col=800000>Druidic Ritual</col>.",
		}
	}
}

func (q *recruitmentDrive) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillPrayer, rdRewardXP)
		p.Skills().AddExperiences(game.SkillHerblore, rdRewardXP)
		p.Skills().AddExperiences(game.SkillAgility, rdRewardXP)
	}
	giveReward(p, coinsItemID, rdRewardCoins)
}

func registerRecruitmentDrive(rt *runtime, api *plugins.Api) *recruitmentDrive {
	q := &recruitmentDrive{
		rt: rt, api: api,
		random:    rand.Float64,
		units:     map[int]*rdUnit{},
		runs:      map[*game.Player]*rdRun{},
		moving:    map[*game.Player]bool{},
		sequences: map[*game.Player]int{},
		leaving:   map[*game.Player]bool{},
		asked:     map[*game.Player]map[string]bool{},
		spishyus:  map[*game.Player]*rdSpishyusState{},
		table:     map[*game.Player]*rdTableState{},
		kuam:      map[*game.Player]*rdKuamState{},
		tinley:    map[*game.Player]*rdTinleyState{},
		ren:       map[*game.Player]*rdRenState{},
		cheevers:  map[*game.Player]*rdCheeversState{},
		hynn:      map[*game.Player]int{},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "recruitment_drive",
		Name:            "Recruitment Drive",
		VarbitID:        rdVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(rdStageStarted),
		CompletionValue: intPtr(rdStageComplete),
		// rd_main stays 1 until Sir Tiffy's welcome sets
		// it to 2.
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= rdStageComplete {
				return 2
			}
			if stage >= rdStageStarted {
				return 1
			}
			return 0
		},
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: rdRewardXP, Label: "Prayer"},
			{SkillID: game.SkillHerblore, Amount: rdRewardXP, Label: "Herblore"},
			{SkillID: game.SkillAgility, Amount: rdRewardXP, Label: "Agility"},
		},
		RewardItemID:    intPtr(rdInitiateSalletID),
		RewardItemLabel: "An initiate sallet",
		OtherRewards:    []string{"Access to initiate armour from Sir Tiffy Cashien"},
		BuildJournal:    q.journal,
		OnReward:        q.grantReward,
	})
	q.registerCourse(api)
	q.registerRooms(api)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleCondition)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:menu", q.handleMenu)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.handleLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.abandon(event.Player)
		}
	})
	rt.recruitment = q
	return q
}

// registerCourse wires the grounds area, exit doors and
// entrance portals (Course.register).
func (q *recruitmentDrive) registerCourse(api *plugins.Api) {
	grounds := game.NewArea("RecruitmentDriveGrounds", []game.Boundary{
		game.NewBoundary(2430, 2500, 4925, 4990, 0),
	})
	grounds.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor == nil {
			return
		}
		p := actor.AsPlayer()
		if p == nil || q.moving[p] || q.runs[p] == nil {
			return
		}
		// A run left any other way ends there, its items
		// with it.
		q.clearItems(p)
		q.abandon(p)
	}
	api.RegisterArea(grounds)
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Open": func(event *plugins.ObjectInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return q.handleDoor(event.Player, event.ObjectID)
		},
	})
	api.OnObjectInteractionNamed("Portal", map[string]plugins.ObjectInteractionHandler{
		"Use": func(event *plugins.ObjectInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return q.handlePortal(event.Player, event.ObjectID)
		},
	})
	api.OnItemOnObject(q.handleKeyOnDoor, nil)
}
