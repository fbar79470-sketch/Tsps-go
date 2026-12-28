package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Recruitment Drive's seven rooms
// (recruitmentdrive/<Observer>.RecruitmentDrive.js),
// aligned with the whole-quest capture. Each room is a
// unit on the course: enter plays its introduction,
// clear drops its session state.

func (q *recruitmentDrive) entriesOf(npcID int, variant string) []rdEntry {
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(variant)) {
		if line.isPlayer {
			entries = append(entries, rdEntry{text: line.player, player: true})
		} else {
			entries = append(entries, rdEntry{npc: npcID, text: line.text})
		}
	}
	return entries
}

func (q *recruitmentDrive) prompt(p *game.Player, title string, pairs ...any) {
	q.api.SendMultiChatboxPrompt(p, title, pairs...)
}

func rdPromptOption(fn func()) plugins.PromptCallback {
	return plugins.PromptCallback(func(*game.Player, int, string) { fn() })
}

// ---- Sir Spishyus (room 1): fox, chicken and grain ----

const (
	rdSpishyusRoom       = 1
	rdSpishyusNPC        = 4679
	rdSpishyusIntroVar   = 691
	rdSpishyusInitVar    = 670
	rdSpishyusSolved     = "Congratulations! You have solved this room's puzzle!"
	rdSpishyusCrossing   = "You carefully walk across the rickety bridge..."
	rdSpishyusMaxGrams   = 5000
	rdSpishyusCheckAfter = 9
	rdSpishyusLeftX      = 2484
	rdSpishyusRightX     = 2476
	rdSpishyusBridgeY    = 4972
)

type rdCargo struct {
	key      string
	item     int
	slot     int
	left     int
	right    int
	leftLoc  int
	rightLoc int
	take     int
	drop     int
}

var rdSpishyusCargo = []rdCargo{
	{"fox", 5608, game.WeaponSlot, 680, 681, 7275, 7276, 909, 910},
	{"chicken", 5609, game.ShieldSlot, 682, 683, 7279, 7280, 355, 357},
	{"grain", 5607, game.CapeSlot, 684, 685, 7282, 7283, 2739, 2739},
}

type rdSpishyusState struct {
	where    map[string]string
	crossing bool
}

func (q *recruitmentDrive) spishyusState(p *game.Player) *rdSpishyusState {
	if !q.inRoom(p, rdSpishyusRoom) {
		return nil
	}
	return q.spishyus[p]
}

func (q *recruitmentDrive) spishyusEnter(p *game.Player) {
	q.spishyus[p] = &rdSpishyusState{where: map[string]string{
		"fox": "left", "chicken": "left", "grain": "left",
	}}
	entries := q.entriesOf(rdSpishyusNPC,
		"the-tests-sir-spishyus-entering-the-room")
	if len(entries) > 0 {
		entries[len(entries)-1].onShow = func() {
			q.setVarbit(p, rdSpishyusIntroVar, 1)
		}
	}
	q.say(p, entries, nil)
}

func (q *recruitmentDrive) spishyusTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		q.spishyusState(event.Player) == nil {
		return false
	}
	entries := append(
		q.entriesOf(rdSpishyusNPC, "the-tests-sir-spishyus-talking-to-sir-spishyus-once"),
		q.entriesOf(rdSpishyusNPC, "the-tests-sir-spishyus-talking-to-sir-spishyus-a-second-time")...)
	q.say(event.Player, entries, nil)
	return true
}

func rdSpishyusSide(p *game.Player) string {
	switch x := p.Location().X; {
	case x >= rdSpishyusLeftX:
		return "left"
	case x <= rdSpishyusRightX:
		return "right"
	}
	return ""
}

func (q *recruitmentDrive) spishyusWear(p *game.Player, cargo rdCargo, worn bool) {
	if p.Equipment() == nil {
		return
	}
	if worn {
		p.Equipment().Set(cargo.slot, game.NewItem(cargo.item, 1))
	} else {
		p.Equipment().Set(cargo.slot, game.NewItem(-1, 0))
	}
	p.Equipment().RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

func (q *recruitmentDrive) spishyusPickUp(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.spishyusState(event.Player)
	var cargo *rdCargo
	pile := ""
	for index := range rdSpishyusCargo {
		if rdSpishyusCargo[index].leftLoc == event.ObjectID {
			cargo, pile = &rdSpishyusCargo[index], "left"
		}
		if rdSpishyusCargo[index].rightLoc == event.ObjectID {
			cargo, pile = &rdSpishyusCargo[index], "right"
		}
	}
	if state == nil || cargo == nil || state.crossing {
		return false
	}
	if state.where[cargo.key] != pile {
		return true
	}
	if q.varbit(p, rdSpishyusInitVar) == 0 {
		q.setVarbit(p, rdSpishyusInitVar, 1)
	}
	state.where[cargo.key] = "worn"
	if pile == "left" {
		q.setVarbit(p, cargo.left, 1)
	} else {
		q.setVarbit(p, cargo.right, 0)
	}
	q.spishyusWear(p, *cargo, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(cargo.take, 255, 0)
	}
	return true
}

func (q *recruitmentDrive) spishyusPutDown(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, state := event.Player, q.spishyusState(event.Player)
	var cargo *rdCargo
	for index := range rdSpishyusCargo {
		if rdSpishyusCargo[index].item == event.Item.ID() {
			cargo = &rdSpishyusCargo[index]
		}
	}
	if state == nil || cargo == nil || state.where[cargo.key] != "worn" {
		return
	}
	allow := false
	event.Allow = &allow
	where := rdSpishyusSide(p)
	if where == "" || state.crossing {
		return
	}
	q.spishyusWear(p, *cargo, false)
	state.where[cargo.key] = where
	if where == "left" {
		q.setVarbit(p, cargo.left, 0)
	} else {
		q.setVarbit(p, cargo.right, 1)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(cargo.drop, 255, 0)
	}
	for _, entry := range rdSpishyusCargo {
		if state.where[entry.key] != "right" {
			return
		}
	}
	q.passRoom(p, rdSpishyusRoom)
	p.SendMessage(rdSpishyusSolved)
}

func (q *recruitmentDrive) spishyusCarriedGrams(p *game.Player) int {
	grams := 0
	defs := p.ItemDefinitions()
	for _, container := range []*game.Inventory{p.Inventory()} {
		if container == nil {
			continue
		}
		for _, item := range container.GetValidItems() {
			weight := 0
			if defs != nil {
				weight = defs.WeightGrams(item.ID())
			}
			grams += weight * max(1, item.Amount())
		}
	}
	if p.Equipment() != nil {
		for _, item := range p.Equipment().GetValidItems() {
			weight := 0
			if defs != nil {
				weight = defs.WeightGrams(item.ID())
			}
			grams += weight * max(1, item.Amount())
		}
	}
	return grams
}

func (q *recruitmentDrive) spishyusCross(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.spishyusState(event.Player)
	if state == nil {
		return false
	}
	if state.crossing || q.isPassed(p, rdSpishyusRoom) {
		return true
	}
	if q.spishyusCarriedGrams(p) > rdSpishyusMaxGrams {
		var entries []rdEntry
		for _, line := range rdLines(q.variantSteps(
			"the-tests-sir-spishyus-attempting-to-cross-the-precarious-bridge-with-too-much-weight")) {
			text := line.text
			if line.isPlayer {
				text = line.player
			}
			entries = append(entries, rdEntry{text: text, player: true})
		}
		q.say(p, entries, nil)
		return true
	}
	from := rdSpishyusSide(p)
	if from == "" {
		return true
	}
	state.crossing = true
	p.SendMessage(rdSpishyusCrossing)
	destX := rdSpishyusRightX
	if from == "right" {
		destX = rdSpishyusLeftX
	}
	p81WalkTo(p, game.Location{X: destX, Y: rdSpishyusBridgeY, Z: 0},
		func() { state.crossing = false })
	q.later(p, rdSpishyusCheckAfter, func() {
		q.spishyusCheck(p, state, from)
	})
	return true
}

// spishyusCheck: something left unattended on the side
// the player crossed from is eaten.
func (q *recruitmentDrive) spishyusCheck(p *game.Player, state *rdSpishyusState, behind string) {
	if q.spishyusState(p) != state {
		return
	}
	state.crossing = false
	there := func(key string) bool { return state.where[key] == behind }
	set := func(cargo rdCargo, leftValue, rightValue int) {
		if behind == "left" {
			q.setVarbit(p, cargo.left, leftValue)
		} else {
			q.setVarbit(p, cargo.right, rightValue)
		}
	}
	fox, chicken, grain := rdSpishyusCargo[0], rdSpishyusCargo[1], rdSpishyusCargo[2]
	switch {
	case there("fox") && there("chicken"):
		set(fox, 2, 3)
		set(chicken, 3, 2)
	case there("chicken") && there("grain"):
		set(chicken, 2, 3)
		set(grain, 2, 3)
	default:
		return
	}
	q.later(p, 1, func() {
		if q.spishyusState(p) == state {
			q.fail(p, []rdEntry{{npc: rdSpishyusNPC, text: q.failLine()}}, 0)
		}
	})
}

// ---- Lady Table (room 2): the twelve statues ----

const (
	rdTableRoom        = 2
	rdTableNPC         = 4680
	rdTableLayoutVar   = 658
	rdTableLayoutCopy  = 667
	rdTableFirstStatue = 7290
	rdTableStatues     = 12
	rdTableAfterPass   = "Very well done, [player name]. We might make a Temple Knight of you yet."
)

type rdTableState struct {
	answer   int
	revealed bool
	talking  bool
}

// tableLayoutAnswer is the statue missing under layout:
// the base form (layout 0) not among the forms the
// layout shows, read through the definition seam's
// forPlayer resolution.
func (q *recruitmentDrive) tableLayoutAnswer(p *game.Player, layout int) int {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return 0
	}
	var base []int
	for i := 0; i < rdTableStatues; i++ {
		if definition := manager.Definition(rdTableFirstStatue+i, p); definition != nil {
			base = append(base, definition.ID())
		}
	}
	q.setVarbit(p, rdTableLayoutVar, layout)
	visible := map[int]bool{}
	for i := 0; i < rdTableStatues; i++ {
		if definition := manager.Definition(rdTableFirstStatue+i, p); definition != nil {
			visible[definition.ID()] = true
		}
	}
	for _, id := range base {
		if !visible[id] {
			return id
		}
	}
	return 0
}

func (q *recruitmentDrive) tableEnter(p *game.Player) {
	layout := 1 + int(q.random()*rdTableStatues)
	attempt := &rdTableState{}
	q.table[p] = attempt
	attempt.answer = q.tableLayoutAnswer(p, layout)
	q.setVarbit(p, rdTableLayoutVar, layout)
	q.setVarbit(p, rdTableLayoutCopy, layout)
	intro := rdLines(q.variantSteps("the-tests-lady-table-entering-the-room"))
	for index, line := range intro {
		show := func() {
			if q.table[p] == attempt && !attempt.talking {
				q.heldLine(p, rdTableNPC, line.text)
			}
		}
		if index == 0 {
			show()
		} else {
			q.later(p, index*5, show)
		}
	}
	q.later(p, 18, func() {
		if !attempt.talking {
			q.closeChat(p)
		}
	})
	q.later(p, 38, func() { q.tableDim(p, attempt) })
}

func (q *recruitmentDrive) tableDim(p *game.Player, attempt *rdTableState) {
	if q.table[p] != attempt || !q.inRoom(p, rdTableRoom) {
		return
	}
	if attempt.talking {
		q.whenChatClear(p, func() { q.tableDim(p, attempt) })
		return
	}
	lines := rdLines(q.variantSteps("the-tests-lady-table-after-waiting-10-seconds"))
	if len(lines) < 2 {
		return
	}
	q.heldLine(p, rdTableNPC, lines[0].text)
	q.fade(p, true)
	q.later(p, 5, func() {
		if q.table[p] != attempt {
			return
		}
		attempt.revealed = true
		q.setVarbit(p, rdTableLayoutVar, 0)
		q.heldLine(p, rdTableNPC, lines[1].text)
		q.later(p, 3, func() {
			q.fade(p, false)
			q.whenChatClear(p, func() { q.closeFade(p) })
		})
	})
}

func (q *recruitmentDrive) tableTouch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ObjectID < rdTableFirstStatue ||
		event.ObjectID >= rdTableFirstStatue+rdTableStatues {
		return false
	}
	p := event.Player
	if !q.inRoom(p, rdTableRoom) {
		return false
	}
	attempt := q.table[p]
	if attempt == nil || !attempt.revealed || q.isPassed(p, rdTableRoom) {
		return true
	}
	if event.Definition != nil && event.Definition.ID() == attempt.answer {
		q.sayPassed(p, rdTableNPC, q.passRoom(p, rdTableRoom))
		return true
	}
	q.fail(p, []rdEntry{{npc: rdTableNPC, text: q.failLine()}}, 0)
	return true
}

func (q *recruitmentDrive) tableTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, attempt := event.Player, q.table[event.Player]
	if !q.inRoom(p, rdTableRoom) || attempt == nil {
		return false
	}
	if q.isPassed(p, rdTableRoom) {
		q.say(p, []rdEntry{{npc: rdTableNPC, text: rdTableAfterPass}}, nil)
		return true
	}
	attempt.talking = true
	q.say(p, q.entriesOf(rdTableNPC,
		"the-tests-lady-table-talking-to-lady-table-after-the-statues-have-shuffled"),
		func() { attempt.talking = false })
	q.whenChatClear(p, func() { attempt.talking = false })
	return true
}

// ---- Ms. Hynn Terprett (room 7): one of five riddles ----

const (
	rdHynnRoom      = 7
	rdHynnNPC       = 4686
	rdHynnRiddleVar = 667
	rdHynnAfterPass = "You certainly have the wits to be a Temple Knight. Pass on through the portal to find your next challenge."
)

type rdRiddle struct {
	id     string
	varbit int
	amount *int
	answer string
}

// rdHynnRiddles in the transcript's order; varbit is
// rd_templock_2 (the capture shows 5, 1 and 3).
var rdHynnRiddles = []rdRiddle{
	{id: "I6CCMw", varbit: 5, amount: intPtr(0)},
	{id: "JkOLon", varbit: 1, amount: intPtr(10)},
	{id: "PesVic", varbit: 2, answer: "The number of false statements here is three."},
	{id: "HUY9QS", varbit: 3, answer: "The wolves."},
	{id: "MrB8X8", varbit: 4, answer: "Bucket A (32 degrees)"},
}

func (q *recruitmentDrive) hynnEnter(p *game.Player) {
	riddle := int(q.random() * float64(len(rdHynnRiddles)))
	q.hynn[p] = riddle
	q.setVarbit(p, rdHynnRiddleVar, rdHynnRiddles[riddle].varbit)
	q.hynnAsk(p)
}

func (q *recruitmentDrive) hynnClear(p *game.Player) {
	delete(q.hynn, p)
	if action := p.GetEnteredAmountAction(); action != nil &&
		q.hynnAmountActions != nil && q.hynnAmountActions[p] == action {
		p.SetEnteredAmountAction(nil)
	}
}

func (q *recruitmentDrive) hynnAsk(p *game.Player) {
	index, ok := q.hynn[p]
	if !ok {
		return
	}
	riddle := rdHynnRiddles[index]
	steps := q.variantSteps("the-tests-ms-hynn-terprett-entering-the-room")
	branch := rdFindCondition(steps, riddle.id)
	var entries []rdEntry
	if lines := rdLines(steps); len(lines) > 0 {
		entries = append(entries, rdEntry{npc: rdHynnNPC, text: lines[0].text})
	}
	for _, line := range rdLines(branch) {
		entries = append(entries, rdEntry{npc: rdHynnNPC, text: line.text})
	}
	q.say(p, entries, func() {
		if !q.inRoom(p, rdHynnRoom) || q.isPassed(p, rdHynnRoom) {
			return
		}
		if riddle.amount != nil {
			q.hynnAskAmount(p, riddle)
			return
		}
		for _, step := range branch {
			if step.Type == "choice" {
				q.hynnAskChoice(p, riddle, step)
				return
			}
		}
	})
}

func (q *recruitmentDrive) hynnAskAmount(p *game.Player, riddle rdRiddle) {
	action := &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			q.hynnAnswer(p, amount == *riddle.amount)
		},
	}
	if q.hynnAmountActions == nil {
		q.hynnAmountActions = map[*game.Player]*game.EnteredAmountAction{}
	}
	q.hynnAmountActions[p] = action
	p.SetEnteredAmountAction(action)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(108, game.ClientScriptString("Enter amount:"))
	}
}

func (q *recruitmentDrive) hynnAskChoice(p *game.Player, riddle rdRiddle, choice definition.DialogueStep) {
	var pairs []any
	for _, option := range choice.Options {
		text := option.Text
		pairs = append(pairs, text, rdPromptOption(func() {
			q.hynnAnswer(p, text == riddle.answer)
		}))
	}
	title := choice.Prompt
	if title == "" {
		title = "Select an option"
	}
	q.prompt(p, title, pairs...)
}

func (q *recruitmentDrive) hynnAnswer(p *game.Player, right bool) {
	if !q.inRoom(p, rdHynnRoom) || q.isPassed(p, rdHynnRoom) {
		return
	}
	if right {
		q.sayPassed(p, rdHynnNPC, q.passRoom(p, rdHynnRoom))
		return
	}
	q.fail(p, []rdEntry{{npc: rdHynnNPC, text: q.failLine()}}, 0)
}

func (q *recruitmentDrive) hynnTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !q.inRoom(p, rdHynnRoom) {
		return false
	}
	if _, ok := q.hynn[p]; !ok {
		return false
	}
	if q.isPassed(p, rdHynnRoom) {
		q.say(p, []rdEntry{{npc: rdHynnNPC, text: rdHynnAfterPass}}, nil)
	} else {
		q.hynnAsk(p)
	}
	return true
}

// ---- Sir Kuam Ferentse (room 3): Sir Leye ----

const (
	rdKuamNPC        = 4681
	rdLeyeNPC        = 4682
	rdKuamSmokepuff  = 86
	rdLeyeSays       = "No blade may defeat me!"
	rdKuamFailed     = "You have failed to complete this room's puzzle..."
	rdKuamWeaponY    = 4967
	rdSteelWarhammer = 1339
)

// rdKuamWeapons lie on the table's tiles 2458-2461,
// 4967 (shortsword, claws, battleaxe, warhammer).
var rdKuamWeapons = []int{1281, 3097, 1365, 1339}
var rdKuamWeaponX = []int{2458, 2459, 2460, 2461}
var rdLeyeTiles = []game.Location{
	{X: 2457, Y: 4964, Z: 0}, {X: 2458, Y: 4962, Z: 0}, {X: 2456, Y: 4962, Z: 0},
}

type rdKuamState struct {
	leye    *game.NPC
	weapons map[*game.ItemOnGround]int
}

func (q *recruitmentDrive) kuamIntroLines() []rdEntry {
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(
		"the-tests-sir-kuam-ferentse-entering-the-room")) {
		if line.speaker == "Sir Leye" {
			continue
		}
		entries = append(entries, rdEntry{npc: rdKuamNPC, text: line.text})
	}
	return entries
}

func (q *recruitmentDrive) kuamEnter(p *game.Player) {
	fight := &rdKuamState{weapons: map[*game.ItemOnGround]int{}}
	q.kuam[p] = fight
	for index := range rdKuamWeapons {
		q.kuamLayWeapon(p, fight, index)
	}
	q.say(p, q.kuamIntroLines(), func() { q.kuamSpawnLeye(p) })
}

func (q *recruitmentDrive) kuamLayWeapon(p *game.Player, fight *rdKuamState, index int) {
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
		game.Location{X: rdKuamWeaponX[index], Y: rdKuamWeaponY, Z: 0},
		rdKuamWeapons[index], 1, nil, false, -1, false, nil)
	manager.Register(ground)
	fight.weapons[ground] = index
}

func (q *recruitmentDrive) kuamSpawnLeye(p *game.Player) {
	fight := q.kuam[p]
	if fight == nil || fight.leye != nil || !q.inRoom(p, rdKuamRoom) ||
		q.isPassed(p, rdKuamRoom) {
		return
	}
	tile := rdLeyeTiles[int(q.random()*float64(len(rdLeyeTiles)))]
	npc := q.api.SpawnNpc(rdLeyeNPC, tile, p)
	if npc == nil {
		return
	}
	npc.SetOwner(p)
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(2)
	}
	fight.leye = npc
	npc.PerformGraphic(rdKuamSmokepuff, 0, 0)
	npc.ForceChat(rdLeyeSays)
}

func (q *recruitmentDrive) kuamClear(p *game.Player) {
	fight := q.kuam[p]
	if fight == nil {
		return
	}
	delete(q.kuam, p)
	if fight.leye != nil {
		q.api.RemoveNpc(fight.leye)
	}
	if manager := q.api.GetItemOnGroundManager(); manager != nil {
		for ground := range fight.weapons {
			manager.Deregister(ground)
		}
	}
}

func (q *recruitmentDrive) kuamRetakeWeapon(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	fight := q.kuam[event.Player]
	if fight == nil {
		return
	}
	index, ok := fight.weapons[event.GroundItem]
	if !ok {
		return
	}
	delete(fight.weapons, event.GroundItem)
	p := event.Player
	q.later(p, 1, func() {
		if q.kuam[p] == fight {
			q.kuamLayWeapon(p, fight, index)
		}
	})
}

func (q *recruitmentDrive) kuamOwnerOf(npc *game.NPC) *game.Player {
	if npc == nil || npc.ID != rdLeyeNPC {
		return nil
	}
	owner := npc.Owner()
	if owner == nil {
		return nil
	}
	if fight := q.kuam[owner]; fight == nil || fight.leye != npc {
		return nil
	}
	return owner
}

func (q *recruitmentDrive) kuamBladed(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.WeaponSlot).ID()
	return id > 0 && id != rdSteelWarhammer
}

func (q *recruitmentDrive) kuamBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil {
		return
	}
	p := q.kuamOwnerOf(event.NPC)
	if p == nil || !q.kuamBladed(p) {
		return
	}
	event.PreventDeath = true
	if definition := event.NPC.Definition(); definition != nil {
		event.NPC.SetHitpoints(definition.Hitpoints())
	}
	if combat := event.NPC.GetCombat(); combat != nil {
		combat.Reset()
	}
	if combat := p.GetCombat(); combat != nil {
		combat.Reset()
	}
	p.SendMessage(rdKuamFailed)
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(
		"the-tests-sir-kuam-ferentse-talking-to-sir-leye")) {
		entries = append(entries, rdEntry{npc: rdLeyeNPC, text: line.text})
	}
	q.fail(p, entries, 0)
}

func (q *recruitmentDrive) kuamDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	p := q.kuamOwnerOf(event.NPC)
	if p == nil {
		return
	}
	q.kuam[p].leye = nil
	if !q.inRoom(p, rdKuamRoom) {
		return
	}
	q.sayPassed(p, rdKuamNPC, q.passRoom(p, rdKuamRoom))
}

func (q *recruitmentDrive) kuamTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !q.inRoom(p, rdKuamRoom) || q.kuam[p] == nil {
		return false
	}
	if q.isPassed(p, rdKuamRoom) {
		var entries []rdEntry
		for _, text := range q.passLines(min(q.passedCount(p), 3)) {
			entries = append(entries, rdEntry{npc: rdKuamNPC, text: text})
		}
		q.say(p, entries, nil)
		return true
	}
	q.say(p, q.kuamIntroLines(), func() { q.kuamSpawnLeye(p) })
	return true
}

func (q *recruitmentDrive) kuamPlayerDied(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil ||
		!q.inRoom(event.Player, rdKuamRoom) {
		return
	}
	// Death hands back the kept items first; the room's
	// weapons stay in the grounds.
	q.clearItems(event.Player)
	q.abandon(event.Player)
}

// ---- Sir Tinley (room 4): patience ----

const (
	rdTinleyRoom     = 4
	rdTinleyNPC      = 4683
	rdTinleyCountVar = 667
	rdTinleyPassAt   = 15
)

type rdTinleyState struct {
	counting bool
	value    int
	stopped  bool
	failing  bool
}

func (q *recruitmentDrive) tinleyEnter(p *game.Player) {
	delete(q.tinley, p)
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(
		"the-tests-sir-tinley-entering-the-room")) {
		entries = append(entries, rdEntry{npc: rdTinleyNPC, text: line.text})
	}
	q.say(p, entries, nil)
}

func (q *recruitmentDrive) tinleyClear(p *game.Player) {
	if wait := q.tinley[p]; wait != nil {
		wait.stopped = true
	}
	delete(q.tinley, p)
}

func (q *recruitmentDrive) tinleyTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !q.inRoom(p, rdTinleyRoom) {
		return false
	}
	if q.isPassed(p, rdTinleyRoom) {
		var entries []rdEntry
		for _, text := range q.passLines(min(q.passedCount(p), 3)) {
			entries = append(entries, rdEntry{npc: rdTinleyNPC, text: text})
		}
		q.say(p, entries, nil)
		return true
	}
	if wait := q.tinley[p]; wait != nil && wait.counting {
		q.tinleyInterrupted(p)
		return true
	}
	wait := &rdTinleyState{value: 1}
	q.tinley[p] = wait
	q.setVarbit(p, rdTinleyCountVar, 1)
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(
		"the-tests-sir-tinley-talking-to-sir-tinley")) {
		entries = append(entries, rdEntry{npc: rdTinleyNPC, text: line.text})
	}
	q.say(p, entries, func() { q.tinleyStartCounting(p, wait) })
	q.whenChatClear(p, func() {
		if q.tinley[p] != wait || wait.counting || wait.stopped {
			return
		}
		delete(q.tinley, p)
		q.setVarbit(p, rdTinleyCountVar, 0)
	})
	return true
}

func (q *recruitmentDrive) tinleyStartCounting(p *game.Player, wait *rdTinleyState) {
	if q.tinley[p] != wait || wait.stopped || wait.counting ||
		!q.inRoom(p, rdTinleyRoom) {
		return
	}
	wait.counting = true
	var step func()
	step = func() {
		if q.tinley[p] != wait || wait.stopped || !q.inRoom(p, rdTinleyRoom) {
			return
		}
		if wait.value >= rdTinleyPassAt {
			wait.counting = false
			q.sayPassed(p, rdTinleyNPC, q.passRoom(p, rdTinleyRoom))
			return
		}
		wait.value++
		q.setVarbit(p, rdTinleyCountVar, wait.value)
		if wait.failing {
			wait.stopped = true
			q.fail(p, []rdEntry{{npc: rdTinleyNPC, text: q.failLine()}}, 0)
			return
		}
		q.later(p, 1, step)
	}
	step()
}

// tinleyInterrupted: anything clicked while he counts;
// the count's next tick shows the failure.
func (q *recruitmentDrive) tinleyInterrupted(p *game.Player) bool {
	wait := q.tinley[p]
	if wait == nil || !wait.counting || wait.failing {
		return false
	}
	wait.failing = true
	return true
}

func (q *recruitmentDrive) tinleyBeforeObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if q.tinleyInterrupted(event.Player) {
		event.Handled = true
	}
}

func (q *recruitmentDrive) tinleyBeforeNpc(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	// His own talk claims first when it is the counting
	// interruption; other NPC clicks interrupt too.
	if q.tinleyInterrupted(event.Player) {
		event.Handled = true
	}
}

func (q *recruitmentDrive) tinleyGroundPickup(event *plugins.GroundItemPickupEvent) {
	if event != nil && event.Player != nil {
		q.tinleyInterrupted(event.Player)
	}
}

func (q *recruitmentDrive) tinleyItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if q.tinleyInterrupted(event.Player) {
		event.Handled = true
	}
}

// ---- Sir Ren Itchood (room 5): the combination lock ----

const (
	rdRenRoom      = 5
	rdRenNPC       = 4684
	rdRenAnswerVar = 666
	rdRenCluesVar  = 667
	rdRenLock      = 285
	rdRenEnter     = 56
	rdRenLeverSnd  = 2400
)

var rdRenLetters = []int{43, 44, 45, 46}
var rdRenLeft = []int{47, 49, 51, 53}
var rdRenRight = []int{48, 50, 52, 54}
var rdRenWords = []string{"BITE", "TIME", "FISH", "MEAT", "LAST", "RAIN"}
var rdRenFirstClues = []string{"Lcr4_8", "LgNNqJ", "QKLW3b", "pY2LFM", "RHR_7Q", "Cw4TJj"}
var rdRenSecondClues = []string{"mSbRBW", "Is77SA", "5_H_K_", "biWU_y", "Lh8PMl", "OZ2kJM"}
var rdRenFinalClues = []string{"H3nHTW", "mK3Jo7", "_YALpO", "7UhaJw", "wrry80", "byUNkj"}
var rdRenVarbitByWord = []int{1, 2, 3, 4, 6, 5}
var rdRenClueSets = [][]string{rdRenFirstClues, rdRenSecondClues, rdRenFinalClues}

type rdRenState struct {
	word    int
	letters [4]int
}

func (q *recruitmentDrive) renEnter(p *game.Player) {
	word := int(q.random() * float64(len(rdRenWords)))
	q.ren[p] = &rdRenState{word: word}
	q.setVarbit(p, rdRenAnswerVar, rdRenVarbitByWord[word])
	lines := rdLines(q.variantSteps(
		"the-tests-sir-ren-itchood-entering-the-room"))
	var entries []rdEntry
	if len(lines) > 0 {
		entries = append(entries, rdEntry{npc: rdRenNPC, text: lines[0].text})
	}
	q.say(p, entries, func() { q.renClueMenu(p) })
}

func (q *recruitmentDrive) renClear(p *game.Player) {
	delete(q.ren, p)
	if p.GetInterfaceId() == rdRenLock {
		if sender := questSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}

func (q *recruitmentDrive) renClueText(p *game.Player, set int) string {
	state := q.ren[p]
	variant := "the-tests-sir-ren-itchood-entering-the-room"
	if set == 2 {
		variant = "the-tests-sir-ren-itchood-talking-to-sir-ren-itchood-after-getting-the-second-clue"
	}
	lines := rdLines(rdFindCondition(q.variantSteps(variant),
		rdRenClueSets[set][state.word]))
	if len(lines) == 0 {
		return ""
	}
	return lines[0].text
}

func (q *recruitmentDrive) renSayClue(p *game.Player, set int, before []rdEntry) {
	entries := append(append([]rdEntry(nil), before...),
		rdEntry{npc: rdRenNPC, text: q.renClueText(p, set)})
	q.say(p, entries, nil)
}

func (q *recruitmentDrive) renClueMenu(p *game.Player) {
	if q.ren[p] == nil {
		return
	}
	asked := q.varbit(p, rdRenCluesVar)
	if asked >= 2 {
		q.renSayClue(p, 2, []rdEntry{
			{text: "Can I have the final clue for the door?", player: true},
		})
		return
	}
	second := asked >= 1
	secondLabel := "Can I have a different clue?"
	if second {
		secondLabel = "Can I have the final clue?"
	}
	q.prompt(p, "Select an option",
		"Can I have the clue for the door?", rdPromptOption(func() {
			q.renSayClue(p, asked, nil)
		}),
		secondLabel, rdPromptOption(func() {
			q.setVarbit(p, rdRenCluesVar, asked+1)
			followUp := "Can I have a different one?"
			if second {
				followUp = "Can I have the final clue for the door?"
			}
			q.renSayClue(p, asked+1, []rdEntry{
				{text: "I don't get that riddle...", player: true},
				{text: followUp, player: true},
			})
		}))
}

func (q *recruitmentDrive) renDoorLine(id string) string {
	lines := rdLines(rdFindCondition(q.variantSteps(
		"the-tests-sir-ren-itchood-entering-the-combination-lock-door"), id))
	if len(lines) == 0 {
		return ""
	}
	return lines[0].text
}

func (q *recruitmentDrive) renTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !q.inRoom(p, rdRenRoom) || q.ren[p] == nil {
		return false
	}
	if q.isPassed(p, rdRenRoom) {
		q.say(p, []rdEntry{{npc: rdRenNPC, text: q.renDoorLine("qNmbLN")}}, nil)
		return true
	}
	q.renClueMenu(p)
	return true
}

// renLockedDoor: the door before the riddle is solved
// opens the lock.
func (q *recruitmentDrive) renLockedDoor(p *game.Player) bool {
	state := q.ren[p]
	if state == nil {
		return false
	}
	state.letters = [4]int{}
	sender := questSenderOf(p)
	if sender != nil {
		for _, child := range rdRenLetters {
			sender.SendString("A", (rdRenLock<<16)|child)
		}
		sender.SendInterfaceScriptWithArgs(2524,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
		sender.SendInterface(rdRenLock)
	}
	return true
}

func (q *recruitmentDrive) renTurn(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.ren[event.Player]
	if state == nil || !q.inRoom(p, rdRenRoom) {
		return false
	}
	child := event.ButtonID & 0xffff
	dial, step := -1, 1
	for index, id := range rdRenLeft {
		if id == child {
			dial, step = index, 25
		}
	}
	for index, id := range rdRenRight {
		if id == child {
			dial, step = index, 1
		}
	}
	if dial < 0 {
		return false
	}
	state.letters[dial] = (state.letters[dial] + step) % 26
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(rdRenLeverSnd, 255, 0)
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendString(string(rune('A'+state.letters[dial])),
			(rdRenLock<<16)|rdRenLetters[dial])
	}
	return true
}

func (q *recruitmentDrive) renEnterCode(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.ren[event.Player]
	if state == nil || !q.inRoom(p, rdRenRoom) {
		return false
	}
	entered := ""
	for _, letter := range state.letters {
		entered += string(rune('A' + letter))
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if entered == rdRenWords[state.word] {
		count := q.passRoom(p, rdRenRoom)
		q.say(p, []rdEntry{{npc: rdRenNPC, text: q.renDoorLine("qNmbLN")}},
			func() {
				if count >= rdRoomsPerRun {
					q.finish(p)
				}
			})
		return true
	}
	p.SendMessage("You have failed to solve the riddle.")
	q.fail(p, []rdEntry{{npc: rdRenNPC, text: q.renDoorLine("lA3dy2")}}, 3)
	return true
}

func (q *recruitmentDrive) renAnswerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != rdRenNPC {
		return nil
	}
	for _, set := range rdRenClueSets {
		for word, id := range set {
			if id == event.StepID {
				state := q.ren[event.Player]
				return p81Answer(state != nil && state.word == word)
			}
		}
	}
	return nil
}

// ---- Miss Cheevers (room 6): the duplicate key ----

const (
	rdCheeversRoom = 6
	rdCheeversNPC  = 4685

	rdCupricSulphate = 5577
	rdAceticAcid     = 5578
	rdGypsum         = 5579
	rdSodiumChloride = 5580
	rdNitrousOxide   = 5581
	rdWaterVial      = 5582
	rdTinPowder      = 5583
	rdCopperPowder   = 5584
	rdCheeversKey    = 5585
	rdSpade          = 5586
	rdSpadeNoHandle  = 5587
	rdAlchemicalNote = 5588
	rdTin            = 5592
	rdTinFull        = 5593
	rdKeyMould       = 5594
	rdMouldTin       = 5595
	rdMouldCopper    = 5596
	rdMouldUnheated  = 5597
	rdMouldComplete  = 5598
	rdChisel         = 5601
	rdWire           = 5602
	rdShears         = 5603
	rdMagnet         = 5604
	rdKnife          = 5605
	rdEmptyVial      = 229
	rdAshes          = 592

	rdCheeversHintVar  = 690
	rdStoneDoorVar     = 686
	rdStoneReactVar    = 687
	rdGypsumInTinVar   = 688
	rdWaterInTinVar    = 689
	rdSpareWaterVar    = 679
	rdCheeversShelfVar = 671

	rdBurnerLoc       = 7332
	rdStoneDoorLoc    = 7342
	rdChainedKeyLoc   = 7346
	rdChestClosedLoc  = 7350
	rdChestOpenLoc    = 7351
	rdChestFace       = 3
	rdChestOpenFor    = 300
	rdSpadeRespawn    = 7
	rdCheeversBookID  = 392
	rdCheeversNothing = "Nothing happens."
)

var rdCheeversChestTile = game.Location{X: 2477, Y: 4942, Z: 0}
var rdCheeversSpadeTile = game.Location{X: 2473, Y: 4941, Z: 0}

var rdCheeversChemicals = map[int]bool{
	rdCupricSulphate: true, rdAceticAcid: true, rdGypsum: true,
	rdSodiumChloride: true, rdNitrousOxide: true, rdWaterVial: true,
	rdTinPowder: true, rdCopperPowder: true,
}

type rdCheeversFind struct {
	item    int
	message string
}

var rdCheeversFinds = map[int]rdCheeversFind{
	7327: {rdMagnet, "Hidden amongst the books you find a magnet."},
	7328: {rdAlchemicalNote, "You find a book that looks like it might be helpful."},
	7329: {rdKnife, "Hidden amongst the books you find a knife."},
	7347: {rdTin, "Inside the crate you find a tin."},
	7348: {rdChisel, "Inside the crate you find a chisel."},
	7349: {rdWire, "Inside the crate you find some wire."},
}

type rdCheeversShelf struct {
	vials []struct{ item, varbit int }
}

var rdCheeversShelves = map[int][]struct{ item, varbit int }{
	7333: {{rdAceticAcid, 671}, {rdWaterVial, 672}},
	7334: {{rdCupricSulphate, 673}},
	7335: {{rdGypsum, 674}},
	7336: {{rdSodiumChloride, 675}},
	7337: {{rdNitrousOxide, 676}},
	7338: {{rdTinPowder, 677}},
	7339: {{rdCopperPowder, 678}},
}

type rdCheeversState struct {
	found       map[int]bool
	foundShears bool
	chestOpen   bool
	chestToken  int
	chestObject *game.GameObject
	talks       int
	spade       *game.ItemOnGround
}

func (q *recruitmentDrive) cheeversState(p *game.Player) *rdCheeversState {
	if !q.inRoom(p, rdCheeversRoom) {
		return nil
	}
	return q.cheevers[p]
}

func (q *recruitmentDrive) cheeversEnter(p *game.Player) {
	state := &rdCheeversState{found: map[int]bool{}}
	q.cheevers[p] = state
	q.cheeversLaySpade(p, state)
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(
		"the-tests-miss-cheevers-entering-the-room")) {
		entries = append(entries, rdEntry{npc: rdCheeversNPC, text: line.text})
	}
	q.say(p, entries, nil)
}

func (q *recruitmentDrive) cheeversLaySpade(p *game.Player, state *rdCheeversState) {
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	state.spade = game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username,
		rdCheeversSpadeTile, rdSpade, 1, nil, false, -1, false, nil)
	manager.Register(state.spade)
}

func (q *recruitmentDrive) cheeversClear(p *game.Player) {
	state := q.cheevers[p]
	if state == nil {
		return
	}
	delete(q.cheevers, p)
	if manager := q.api.GetItemOnGroundManager(); manager != nil &&
		state.spade != nil {
		manager.Deregister(state.spade)
	}
	q.cheeversCloseChest(p, state)
	if p.GetInterfaceId() == rdCheeversBookID {
		if sender := questSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
}

func (q *recruitmentDrive) cheeversSpadeTaken(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil || state.spade == nil ||
		event.GroundItem != state.spade {
		return
	}
	state.spade = nil
	q.later(p, rdSpadeRespawn, func() {
		if q.cheeversState(p) == state && state.spade == nil {
			q.cheeversLaySpade(p, state)
		}
	})
}

func (q *recruitmentDrive) cheeversTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	variant := "the-tests-miss-cheevers-talking-to-miss-cheevers-a-second-time"
	if state.talks == 0 && q.varbit(p, rdCheeversHintVar) == 0 {
		variant = "the-tests-miss-cheevers-talking-to-miss-cheevers-once"
		q.setVarbit(p, rdCheeversHintVar, 1)
	}
	state.talks++
	var entries []rdEntry
	for _, line := range rdLines(q.variantSteps(variant)) {
		entries = append(entries, rdEntry{npc: rdCheeversNPC, text: line.text})
	}
	q.say(p, entries, nil)
	return true
}

func (q *recruitmentDrive) cheeversSearch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	find, known := rdCheeversFinds[event.ObjectID]
	if !known && event.ObjectID != 7330 {
		return false
	}
	p.SendMessage("You search...")
	q.later(p, 2, func() {
		if q.cheeversState(p) != state {
			return
		}
		if known && !state.found[event.ObjectID] {
			state.found[event.ObjectID] = true
			p.SendMessage(find.message)
			p81GiveOrDrop(p, find.item)
			return
		}
		p.SendMessage("...and find nothing.")
	})
	return true
}

// cheeversChestObject: the open chest is a runtime loc
// (world-global, like upstream's registerObject); the
// closed map chest is hidden for the opener.
func (q *recruitmentDrive) cheeversChestObject() *game.GameObject {
	return game.NewGameObject(rdChestOpenLoc, rdCheeversChestTile, 10,
		rdChestFace, nil)
}

func (q *recruitmentDrive) cheeversOpenChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil || state.chestOpen {
		return state != nil
	}
	p.PerformAnimation(536, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(52, 255, 0)
	}
	q.later(p, 1, func() {
		if q.cheeversState(p) != state {
			return
		}
		state.chestOpen = true
		state.chestToken++
		token := state.chestToken
		state.chestObject = q.cheeversChestObject()
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Register(state.chestObject, true)
		}
		q.hideMapObject(p, rdChestClosedLoc,
			rdCheeversChestTile.X, rdCheeversChestTile.Y)
		q.later(p, rdChestOpenFor, func() {
			if q.cheeversState(p) == state && state.chestToken == token {
				q.cheeversCloseChest(p, state)
			}
		})
	})
	return true
}

func (q *recruitmentDrive) cheeversCloseChest(p *game.Player, state *rdCheeversState) {
	if !state.chestOpen {
		return
	}
	state.chestOpen = false
	if manager := q.api.GetObjectManager(); manager != nil &&
		state.chestObject != nil {
		manager.Deregister(state.chestObject, true)
	}
	state.chestObject = nil
	q.showMapObject(p, rdChestClosedLoc,
		rdCheeversChestTile.X, rdCheeversChestTile.Y)
}

func (q *recruitmentDrive) cheeversSearchChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil || !state.chestOpen {
		return state != nil
	}
	p.SendMessage("You search the chest...")
	q.later(p, 2, func() {
		if q.cheeversState(p) != state {
			return
		}
		if !state.foundShears {
			state.foundShears = true
			state.found[rdChestOpenLoc] = true
			p.SendMessage("Inside the chest you find some shears.")
			p81GiveOrDrop(p, rdShears)
			return
		}
		p.SendMessage("...and find nothing.")
	})
	return true
}

func (q *recruitmentDrive) cheeversCloseChestAction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	state := q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	q.cheeversCloseChest(event.Player, state)
	return true
}

func (q *recruitmentDrive) cheeversShelf(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	if event.ObjectID == 7340 {
		return q.cheeversSpareShelf(p, state)
	}
	vials, known := rdCheeversShelves[event.ObjectID]
	if !known {
		return false
	}
	var present []struct{ item, varbit int }
	for _, vial := range vials {
		if q.varbit(p, vial.varbit) == 0 {
			present = append(present, vial)
		}
	}
	if len(present) == 0 {
		q.say(p, []rdEntry{{text: "There is nothing of interest on these shelves.", statement: true}}, nil)
		return true
	}
	if len(present) == 1 {
		vial := present[0]
		q.say(p, []rdEntry{{
			text:      "There is a vial on the shelf labelled '" + p.ItemName(vial.item) + "'.",
			statement: true,
		}}, func() {
			q.prompt(p, "Take the vial?",
				"YES", rdPromptOption(func() { q.cheeversTakeVial(p, vial.item, vial.varbit) }),
				"NO", rdPromptOption(func() {}))
		})
		return true
	}
	q.say(p, []rdEntry{{
		text: "There are two vials on the shelf labelled '" +
			p.ItemName(present[0].item) + "' and '" +
			p.ItemName(present[1].item) + "'.",
		statement: true,
	}}, func() {
		q.prompt(p, "Take the vials?",
			"Take the "+p.ItemName(present[0].item)+".",
			rdPromptOption(func() { q.cheeversTakeVial(p, present[0].item, present[0].varbit) }),
			"Take the "+p.ItemName(present[1].item)+".",
			rdPromptOption(func() { q.cheeversTakeVial(p, present[1].item, present[1].varbit) }),
			"Take both vials.", rdPromptOption(func() {
				for _, vial := range present {
					q.cheeversTakeVial(p, vial.item, vial.varbit)
				}
			}),
			"Leave the vials.", rdPromptOption(func() {}))
	})
	return true
}

func (q *recruitmentDrive) cheeversTakeVial(p *game.Player, item, varbit int) {
	if q.varbit(p, varbit) != 0 {
		return
	}
	q.setVarbit(p, varbit, 1)
	p81GiveOrDrop(p, item)
}

func (q *recruitmentDrive) cheeversSpareShelf(p *game.Player, state *rdCheeversState) bool {
	count := q.varbit(p, rdSpareWaterVar)
	switch count {
	case 0:
		q.say(p, []rdEntry{{text: "There are three vials of water on the shelf.", statement: true}},
			func() {
				q.prompt(p, "Take a vial?",
					"YES", rdPromptOption(func() {
						q.setVarbit(p, rdSpareWaterVar, 1)
						p81GiveOrDrop(p, rdWaterVial)
					}),
					"NO", rdPromptOption(func() {}))
			})
	case 1, 2:
		remaining := "two vials"
		if count == 2 {
			remaining = "a vial"
		}
		q.say(p, []rdEntry{{text: "There " +
			map[int]string{1: "are ", 2: "is "}[count] + remaining +
			" of water on the shelf.", statement: true}},
			func() {
				q.prompt(p, "Take another vial?",
					"YES", rdPromptOption(func() {
						q.setVarbit(p, rdSpareWaterVar, count+1)
						p81GiveOrDrop(p, rdWaterVial)
					}),
					"NO", rdPromptOption(func() {}))
			})
	default:
		q.say(p, []rdEntry{{text: "There is nothing of interest on these shelves.", statement: true}}, nil)
	}
	return true
}

func (q *recruitmentDrive) cheeversReplace(p *game.Player, slot, item int) {
	if p.Inventory() == nil || slot < 0 {
		return
	}
	p.Inventory().SetItem(slot, game.NewItem(item, 1))
	p.Inventory().RefreshItems()
}

func (q *recruitmentDrive) cheeversDeleteSlot(p *game.Player, slot int) {
	q.cheeversReplace(p, slot, -1)
}

func (q *recruitmentDrive) cheeversItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return
	}
	switch event.ObjectID {
	case rdBurnerLoc:
		q.cheeversBurner(p, event)
	case rdStoneDoorLoc:
		q.cheeversStoneDoor(p, event)
	case rdChainedKeyLoc:
		if event.ItemID == rdTinFull {
			event.Handled = true
			q.cheeversReplace(p, event.ItemSlot, rdKeyMould)
			p.SendMessage("You take an impression of the key in the tin.")
		} else {
			event.Handled = true
			p.SendMessage(rdCheeversNothing)
		}
	}
}

func (q *recruitmentDrive) cheeversBurner(p *game.Player, event *plugins.ItemOnObjectEvent) {
	switch {
	case event.ItemID == rdSpade:
		event.Handled = true
		slot := event.ItemSlot
		p.SendMessage("You burn the spade handle...")
		q.later(p, 1, func() {
			if q.cheeversState(p) == nil || p.Inventory() == nil ||
				p.Inventory().Get(slot).ID() != rdSpade {
				return
			}
			q.cheeversReplace(p, slot, rdSpadeNoHandle)
			p81GiveOrDrop(p, rdAshes)
			p.SendMessage("...the handle burns away, leaving you with ashes and a spade head.")
			if sender := p81SenderOf(p); sender != nil {
				sender.SendSound(2595, 255, 0)
			}
			if graphic, ok := p.Session.(interface {
				SendGraphic(id, height, delay, x, y, level int)
			}); ok {
				at := p.Location()
				graphic.SendGraphic(157, 0, 0, at.X, at.Y, at.Z)
			}
		})
	case event.ItemID == rdMouldUnheated:
		event.Handled = true
		q.cheeversReplace(p, event.ItemSlot, rdMouldComplete)
		p.SendMessage("You heat the mould on the burner...")
		p.SendMessage("...and make a duplicate of the key.")
	case rdCheeversChemicals[event.ItemID]:
		event.Handled = true
		q.say(p, []rdEntry{{
			text:   "I don't think making it warmer will help.",
			player: true,
		}}, nil)
	default:
		event.Handled = true
		p.SendMessage(rdCheeversNothing)
	}
}

func (q *recruitmentDrive) cheeversStoneDoor(p *game.Player, event *plugins.ItemOnObjectEvent) {
	door := q.varbit(p, rdStoneDoorVar)
	switch {
	case door == 0 && event.ItemID == rdSpadeNoHandle:
		event.Handled = true
		q.cheeversDeleteSlot(p, event.ItemSlot)
		p.SendMessage("You slide the spade head under the door...")
		p.SendMessage("...it fits neatly into the groove.")
		q.setVarbit(p, rdStoneDoorVar, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(1742, 255, 0)
		}
	case door == 0 && event.ItemID == rdSpade:
		event.Handled = true
		q.say(p, []rdEntry{{
			text:   "I can't smash the door with this.",
			player: true,
		}}, nil)
	case door == 0 && rdCheeversChemicals[event.ItemID]:
		event.Handled = true
		q.say(p, []rdEntry{{
			text:   "I don't want to pour anything on the door.",
			player: true,
		}}, nil)
	case door == 1 && event.ItemID == rdCupricSulphate &&
		q.varbit(p, rdStoneReactVar) == 0:
		event.Handled = true
		q.cheeversReplace(p, event.ItemSlot, rdEmptyVial)
		p.SendMessage("You pour the cupric sulphate on the spade head.")
		q.setVarbit(p, rdStoneReactVar, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2613, 255, 0)
		}
	case door == 1 && event.ItemID == rdWaterVial &&
		q.varbit(p, rdStoneReactVar) == 1:
		event.Handled = true
		q.cheeversReplace(p, event.ItemSlot, rdEmptyVial)
		p.SendMessage("You pour the water on the spade head.")
		p.SendMessage("The cupric sulphate and water react...")
		p.SendMessage("...the spade head expands, lifting the door slightly.")
		q.setVarbit(p, rdStoneDoorVar, 2)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2613, 255, 0)
		}
	default:
		event.Handled = true
		p.SendMessage(rdCheeversNothing)
	}
}

func (q *recruitmentDrive) cheeversStudy(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		q.cheeversState(event.Player) == nil {
		return false
	}
	q.say(event.Player, []rdEntry{{
		text:      "It's a large stone door.<br>It looks like it's locked.",
		statement: true,
	}}, nil)
	return true
}

func (q *recruitmentDrive) cheeversPullSpade(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	p.SendMessage("You pull the spade head...")
	if q.varbit(p, rdStoneDoorVar) != 2 {
		p.SendMessage("...nothing happens.")
		return true
	}
	q.later(p, 1, func() {
		if q.cheeversState(p) != state {
			return
		}
		q.setVarbit(p, rdStoneDoorVar, 3)
		p.SendMessage("...the door swings open.")
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(86, 255, 0)
		}
	})
	return true
}

func (q *recruitmentDrive) cheeversWalkThrough(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if q.cheeversState(p) == nil || q.varbit(p, rdStoneDoorVar) != 3 {
		return false
	}
	destX := 2476
	if p.Location().X < 2477 {
		destX = 2478
	}
	p81WalkTo(p, game.Location{X: destX, Y: 4940, Z: 0}, nil)
	return true
}

func (q *recruitmentDrive) cheeversItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if q.cheeversState(p) == nil {
		return
	}
	used, on := event.UsedItemID, event.UsedWithItemID
	switch {
	case used == rdWaterVial && on == rdTin &&
		q.varbit(p, rdWaterInTinVar) == 0:
		event.Handled = true
		q.cheeversReplace(p, event.UsedItemSlot, rdEmptyVial)
		q.setVarbit(p, rdWaterInTinVar, 1)
		p.SendMessage("You empty the vial of water into the tin.")
		p.PerformAnimation(363, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2613, 255, 0)
		}
	case used == rdGypsum && on == rdTin &&
		q.varbit(p, rdWaterInTinVar) == 1:
		event.Handled = true
		q.cheeversReplace(p, event.UsedItemSlot, rdEmptyVial)
		q.setVarbit(p, rdGypsumInTinVar, 1)
		p.SendMessage("You empty the vial of gypsum into the tin.")
		p.SendMessage("The gypsum and water react...")
		p.SendMessage("...forming a solid paste.")
		q.setVarbit(p, rdWaterInTinVar, 0)
		q.setVarbit(p, rdGypsumInTinVar, 0)
		p.PerformAnimation(363, 0)
		q.cheeversReplace(p, event.UsedWithItemSlot, rdTinFull)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2613, 255, 0)
		}
	case used == rdCopperPowder && (on == rdKeyMould || on == rdMouldTin):
		event.Handled = true
		q.cheeversPourInto(p, event, on == rdMouldTin, rdMouldCopper)
	case used == rdTinPowder && (on == rdMouldCopper || on == rdKeyMould):
		event.Handled = true
		q.cheeversPourInto(p, event, on == rdMouldCopper, rdMouldTin)
	case (used == rdKnife || used == rdChisel || used == rdWire) &&
		on == rdMouldComplete:
		event.Handled = true
		q.cheeversReplace(p, event.UsedWithItemSlot, rdCheeversKey)
		p81GiveOrDrop(p, rdKeyMould)
		q.passRoom(p, rdCheeversRoom)
		p.SendMessage("You prise the key out of the mould.")
	case used == rdMagnet && on == rdWire:
		event.Handled = true
		p.SendMessage("The magnet sticks to the wire.")
	}
}

func (q *recruitmentDrive) cheeversPourInto(p *game.Player, event *plugins.PluginItemOnItemEvent, second bool, result int) {
	q.cheeversReplace(p, event.UsedItemSlot, rdEmptyVial)
	if second {
		q.cheeversReplace(p, event.UsedWithItemSlot, rdMouldUnheated)
		return
	}
	q.cheeversReplace(p, event.UsedWithItemSlot, result)
	p.SendMessage("You pour the powder into the mould.")
	p.PerformAnimation(363, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2610, 255, 0)
	}
}

func (q *recruitmentDrive) cheeversOpenNitrous(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, state := event.Player, q.cheeversState(event.Player)
	if state == nil {
		return false
	}
	slot := p.Inventory().GetSlotForItemID(rdNitrousOxide)
	q.cheeversReplace(p, slot, rdEmptyVial)
	p.SendMessage("You uncork the vial of nitrous oxide.")
	q.later(p, 1, func() {
		if q.cheeversState(p) != state {
			return
		}
		p.SendMessage("You smell the gas...")
		p.PerformAnimation(861, 0)
		p.ForceChat("hahahahahahaha!")
	})
	return true
}

func (q *recruitmentDrive) cheeversReadNotes(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		q.cheeversState(event.Player) == nil {
		return false
	}
	q.closeChat(event.Player)
	q.rt.openBook(event.Player, rdCheeversNotesTitle,
		rdCheeversNotesPages, nil)
	return true
}

// ---- registration ----

func (q *recruitmentDrive) registerRooms(api *plugins.Api) {
	q.units[rdSpishyusRoom] = &rdUnit{
		enter: q.spishyusEnter,
		clear: func(p *game.Player) { delete(q.spishyus, p) },
	}
	q.units[rdTableRoom] = &rdUnit{
		enter: q.tableEnter,
		clear: func(p *game.Player) { delete(q.table, p) },
	}
	q.units[rdKuamRoom] = &rdUnit{enter: q.kuamEnter, clear: q.kuamClear}
	q.units[4] = &rdUnit{enter: q.tinleyEnter, clear: q.tinleyClear}
	q.units[rdRenRoom] = &rdUnit{
		enter: q.renEnter,
		clear: q.renClear,
		lockedDoor: func(p *game.Player) bool {
			if q.isPassed(p, rdRenRoom) {
				return false
			}
			return q.renLockedDoor(p)
		},
	}
	q.units[rdCheeversRoom] = &rdUnit{
		enter: q.cheeversEnter,
		clear: q.cheeversClear,
		canOpen: func(p *game.Player) bool {
			return p81Has(p, rdCheeversKey, 1)
		},
		openingDoor: func(p *game.Player) {
			p.SendMessage("You use the duplicate key you made to unlock the door.")
		},
	}
	q.units[rdHynnRoom] = &rdUnit{enter: q.hynnEnter, clear: q.hynnClear}

	talk := func(handler plugins.NpcInteractionHandler) map[string]plugins.NpcInteractionHandler {
		return map[string]plugins.NpcInteractionHandler{"Talk-to": handler}
	}
	api.OnNpcInteraction("Sir Spishyus", talk(q.spishyusTalk))
	api.OnNpcInteraction("Lady Table", talk(q.tableTalk))
	api.OnNpcInteraction("Sir Kuam Ferentse", talk(q.kuamTalk))
	api.OnNpcInteraction("Sir Tinley", talk(q.tinleyTalk))
	api.OnNpcInteraction("Sir Ren Itchood", talk(q.renTalk))
	api.OnNpcInteraction("Miss Cheevers", talk(q.cheeversTalk))
	api.OnNpcInteraction("Ms. Hynn Terprett", talk(q.hynnTalk))

	api.OnObjectInteractionNamed("Fox", map[string]plugins.ObjectInteractionHandler{
		"Pick-up": q.spishyusPickUp,
	})
	api.OnObjectInteractionNamed("Chicken", map[string]plugins.ObjectInteractionHandler{
		"Pick-up": q.spishyusPickUp,
	})
	api.OnObjectInteractionNamed("Sack of grain", map[string]plugins.ObjectInteractionHandler{
		"Pick-up": q.spishyusPickUp,
	})
	api.OnObjectInteractionNamed("Precarious bridge", map[string]plugins.ObjectInteractionHandler{
		"Cross": q.spishyusCross,
	})
	api.OnCanUnequip(q.spishyusPutDown)

	api.OnObjectInteractionNamed("Statue", map[string]plugins.ObjectInteractionHandler{
		"Touch": q.tableTouch,
	})

	api.OnNpcBeforeDeath(q.kuamBeforeDeath)
	api.OnNpcDeath(q.kuamDeath)
	api.OnPlayerDeath(q.kuamPlayerDied)

	api.OnBeforeObjectInteraction(q.tinleyBeforeObject)
	api.OnBeforeNpcInteraction(q.tinleyBeforeNpc)
	api.OnItemAction(q.tinleyItemAction)

	renButtons := make([]int, 0, 9)
	for _, child := range append(append(append([]int(nil), rdRenLeft...),
		rdRenRight...), rdRenEnter) {
		renButtons = append(renButtons, (rdRenLock<<16)|child)
	}
	api.OnInterfaceActionButton(renButtons, func(event *plugins.InterfaceActionClickEvent) bool {
		if event != nil && event.ButtonID&0xffff == rdRenEnter {
			return q.renEnterCode(event)
		}
		return q.renTurn(event)
	})
	api.OnNpcDialogueCondition(q.renAnswerCondition)

	api.OnObjectInteractionNamed("Old Bookshelf", map[string]plugins.ObjectInteractionHandler{
		"Search": q.cheeversSearch,
	})
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Search": q.cheeversSearch,
	})
	api.OnObjectInteractionNamed("Closed chest", map[string]plugins.ObjectInteractionHandler{
		"Open": q.cheeversOpenChest,
	})
	api.OnObjectInteractionNamed("Open chest", map[string]plugins.ObjectInteractionHandler{
		"Search": q.cheeversSearchChest,
		"Close":  q.cheeversCloseChestAction,
	})
	api.OnObjectInteractionNamed("Shelves", map[string]plugins.ObjectInteractionHandler{
		"Search": q.cheeversShelf,
	})
	api.OnObjectInteractionNamed("Stone Door", map[string]plugins.ObjectInteractionHandler{
		"Study":      q.cheeversStudy,
		"Pull-spade": q.cheeversPullSpade,
	})
	api.OnObjectInteractionNamed("Open Door", map[string]plugins.ObjectInteractionHandler{
		"Walk-through": q.cheeversWalkThrough,
	})
	api.OnItemOnObject(q.cheeversItemOnObject, nil)
	api.OnItemOnItem(q.cheeversItemOnItem, nil)
	api.OnItemActionNamed("Nitrous oxide", map[string]plugins.ItemActionHandler{
		"Open": q.cheeversOpenNitrous,
	}, nil)
	api.OnItemActionNamed("Alchemical notes", map[string]plugins.ItemActionHandler{
		"Read": q.cheeversReadNotes,
	}, nil)

	api.OnGroundItemPickup(func(event *plugins.GroundItemPickupEvent) {
		q.tinleyGroundPickup(event)
		q.kuamRetakeWeapon(event)
		q.cheeversSpadeTaken(event)
	})
}
