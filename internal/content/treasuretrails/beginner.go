package treasuretrails

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// beginner/Data + Runtime: difficulty-0 rows, one generic
// scroll item, Charlie tasks, the strange device.

var beginnerMapInterfaces = []string{"trail_map01", "trail_map02", "trail_map03", "trail_map06", "trail_map11"}

// CHARLIE_ITEMS resolved from ItemIdentifiers.
var charlieItems = []int{333, 351, 345, 335, 440, 1203, 1129, 1095}
var beginnerEmoteSlots = []int{19, 2, 7, 20, 18, 14}
var beginnerEmoteRadii = []int{2, 3, 3, 3, 16, 3}

type beginnerStep struct {
	row         int
	key         string
	kind        string // anagram/npc/charlie/hotcold/map/emote/hotcold-target/charlie-task
	text        string
	location    game.Location
	description string
	npcIDs      []int
	interfaceID int
	emote       int
	radius      int
	equipment   []int
	itemID      int // charlie task item
}

type beginnerCatalogue struct {
	steps         []*beginnerStep
	hotcold       []*beginnerStep
	tasks         []*beginnerStep
	byRow         map[int]*beginnerStep
	deviceID      int
	uriNPC        int
	textInterface int
	rewardIface   int
}

func (s *state) loadBeginnerLocked() *beginnerCatalogue {
	r := newDBReader(s.defs)
	cat := &beginnerCatalogue{byRow: map[int]*beginnerStep{}, deviceID: -1, uriNPC: -1,
		textInterface: -1, rewardIface: -1}
	// Build from DB rows directly.
	build := func(tableName string, kindOf func(key string) string) []*beginnerStep {
		var out []*beginnerStep
		for _, row := range r.rows(tableName) {
			if diff, ok := r.intVal(row, "difficulty"); !ok || diff != 0 {
				continue
			}
			key := r.rowName(row.ID())
			st := &beginnerStep{row: row.ID(), key: key, kind: kindOf(key),
				text: r.strVal(row, "clue_text"), interfaceID: -1}
			if targetID, ok := r.intVal(row, "target"); ok {
				if targetRow, err := s.defs.GetDbRow(targetID); err == nil && targetRow != nil {
					coord, _ := r.intVal(targetRow, "coord")
					st.location = coordinate(coord)
					st.description = r.strVal(targetRow, "description")
					var ids []int
					if id, ok := r.intVal(targetRow, "npc"); ok {
						ids = append(ids, id)
					}
					if id, ok := r.intVal(targetRow, "fallback_npc"); ok {
						ids = append(ids, id)
					}
					st.npcIDs = r.morphs(ids)
				}
			}
			out = append(out, st)
		}
		return out
	}
	cat.steps = append(cat.steps, build("cluehelper_clue_anagram", func(string) string { return "anagram" })...)
	cat.steps = append(cat.steps, build("cluehelper_clue_cryptic", func(key string) string {
		if strings.HasSuffix(key, "_charlie_the_tramp") {
			return "charlie"
		}
		if strings.HasSuffix(key, "_reldo") {
			return "hotcold"
		}
		return "npc"
	})...)
	for _, st := range build("cluehelper_clue_map", func(string) string { return "map" }) {
		if idx := trailingIndex(st.key); idx >= 0 && idx < len(beginnerMapInterfaces) {
			if id, ok, err := s.defs.GetInterfaceId(beginnerMapInterfaces[idx]); err == nil && ok {
				st.interfaceID = id
			}
		}
		cat.steps = append(cat.steps, st)
	}
	// Emote steps need outfit equipment (flat item list).
	for _, row := range r.rows("cluehelper_clue_emote") {
		if diff, ok := r.intVal(row, "difficulty"); !ok || diff != 0 {
			continue
		}
		key := r.rowName(row.ID())
		idx := trailingIndex(key)
		st := &beginnerStep{row: row.ID(), key: key, kind: "emote",
			text: r.strVal(row, "clue_text"), interfaceID: -1}
		if targetID, ok := r.intVal(row, "target"); ok {
			if targetRow, err := s.defs.GetDbRow(targetID); err == nil && targetRow != nil {
				coord, _ := r.intVal(targetRow, "coord")
				st.location = coordinate(coord)
				st.description = r.strVal(targetRow, "description")
			}
		}
		if idx >= 0 && idx < len(beginnerEmoteSlots) {
			st.emote = beginnerEmoteSlots[idx]
			st.radius = beginnerEmoteRadii[idx]
		}
		if outfitID, ok := r.intVal(row, "outfit"); ok {
			if outfitRow, err := s.defs.GetDbRow(outfitID); err == nil && outfitRow != nil {
				if columns, err := s.defs.GetDbColumns(outfitRow.TableID); err == nil {
					for _, name := range columns {
						if strings.HasPrefix(name, "wearpos_") && !strings.Contains(name, "param") {
							for _, id := range r.intVals(outfitRow, name) {
								if id >= 0 {
									st.equipment = append(st.equipment, id)
								}
							}
						}
					}
				}
			}
		}
		cat.steps = append(cat.steps, st)
	}
	cat.hotcold = build("cluehelper_clue_hotcold", func(string) string { return "hotcold-target" })
	cat.tasks = build("cluehelper_clue_skillchallenge", func(string) string { return "charlie-task" })
	for i, task := range cat.tasks {
		if i < len(charlieItems) {
			task.itemID = charlieItems[i]
		}
	}
	for _, st := range cat.steps {
		cat.byRow[st.row] = st
	}
	if id, ok, err := s.defs.GetObjId("beginner_device"); err == nil && ok {
		cat.deviceID = id
	}
	if id, ok, err := s.defs.GetNpcId("trail_beginner_uri"); err == nil && ok {
		cat.uriNPC = id
	}
	if id, ok, err := s.defs.GetInterfaceId("trail_cluetext"); err == nil && ok {
		cat.textInterface = id
	}
	if id, ok, err := s.defs.GetInterfaceId("trail_rewardscreen"); err == nil && ok {
		cat.rewardIface = id
	}
	return cat
}

func trailingIndex(key string) int {
	i := strings.LastIndex(key, "_")
	if i < 0 {
		return -1
	}
	n, err := strconv.Atoi(key[i+1:])
	if err != nil {
		return -1
	}
	return n
}

type beginnerTrail struct {
	item  game.Item
	slot  int
	state trailState
	step  *beginnerStep
}

func (s *state) beginnerLength(p *game.Player) int {
	roll := s.rand()
	length := 3
	if roll < 0.1 {
		length = 1
	} else if roll < 0.55 {
		length = 2
	}
	if p == nil {
		return length
	}
	req := map[string]any{"player": p, "tier": "beginner", "length": length, "minimum": 1, "maximum": 3}
	s.emitEvent("treasure-trails:trail-length", req)
	if n, ok := anyInt(req["length"]); ok {
		if n < 1 {
			n = 1
		}
		if n > 3 {
			n = 3
		}
		return n
	}
	return length
}

func (s *state) beginnerNewStep(cat *beginnerCatalogue, st trailState) trailState {
	step := cat.steps[s.pickIndex(len(cat.steps))]
	st.Revision++
	st.Row = step.row
	st.Task = nil
	st.Hotcold = nil
	st.Previous = nil
	if step.kind == "hotcold" && len(cat.hotcold) > 0 {
		row := cat.hotcold[s.pickIndex(len(cat.hotcold))].row
		st.Hotcold = &row
	}
	return st
}

func (s *state) beginnerStateOf(p *game.Player, item game.Item) (trailState, bool) {
	cat := s.beginnerData()
	if cat == nil || len(cat.steps) == 0 {
		return trailState{}, false
	}
	if current, ok := parseTrailState(item, metaKey(tierByName("beginner"))); ok &&
		current.Version == 1 && cat.byRow[current.Row] != nil &&
		current.Completed >= 0 && current.Length >= 1 && current.Length <= 3 &&
		current.Completed < current.Length && current.Token != "" {
		return current, true
	}
	st := s.beginnerNewStep(cat, trailState{Version: 1, Token: newToken(), Revision: 0,
		Completed: 0, Length: s.beginnerLength(p)})
	return st, false
}

// beginnerTrails lists carried beginner trails, initializing
// fresh scrolls when asked (writing meta back to the slot).
func (s *state) beginnerTrails(p *game.Player, initialize bool) []*beginnerTrail {
	cat := s.beginnerData()
	if cat == nil {
		return nil
	}
	var out []*beginnerTrail
	for slot, item := range p.Inventory().Items() {
		if item.ID() != tierByName("beginner").scrollID || item.Amount() < 1 {
			continue
		}
		var st trailState
		if initialize {
			var existed bool
			st, existed = s.beginnerStateOf(p, item)
			if !existed {
				item.SetMetaValue(metaKey(tierByName("beginner")), st.metaJSON())
				p.Inventory().SetItem(slot, item)
			}
		} else {
			var ok bool
			st, ok = parseTrailState(item, metaKey(tierByName("beginner")))
			if !ok {
				continue
			}
		}
		if step := cat.byRow[st.Row]; step != nil {
			out = append(out, &beginnerTrail{item: item, slot: slot, state: st, step: step})
		}
	}
	return out
}

func (s *state) beginnerStillHeld(p *game.Player, snapshot *beginnerTrail) *beginnerTrail {
	for _, tr := range s.beginnerTrails(p, false) {
		if tr.state.Token == snapshot.state.Token && tr.state.Revision == snapshot.state.Revision {
			return tr
		}
	}
	return nil
}

func (s *state) beginnerRead(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	items := p.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) || items[e.Slot].ID() != tierByName("beginner").scrollID {
		return false
	}
	cat := s.beginnerData()
	if cat == nil || len(cat.steps) == 0 {
		p.SendMessage("You can't read this clue right now.")
		return true
	}
	trails := s.beginnerTrails(p, true)
	var tr *beginnerTrail
	for _, candidate := range trails {
		if candidate.slot == e.Slot {
			tr = candidate
		}
	}
	if tr == nil {
		return true
	}
	snd := senderOf(p)
	if snd == nil {
		return true
	}
	if tr.step.kind == "map" && tr.step.interfaceID >= 0 {
		snd.SendInterface(tr.step.interfaceID)
		return true
	}
	text := tr.step.text
	if tr.step.kind == "charlie" && tr.state.Task != nil {
		for _, task := range cat.tasks {
			if task.row == *tr.state.Task {
				text = task.text
			}
		}
	}
	if cat.textInterface >= 0 {
		snd.SendInterface(cat.textInterface)
		if tr.step.kind == "anagram" {
			text = "This anagram reveals<br>who to speak to next:<br><br>" + text
		}
		snd.SendString(text, (cat.textInterface<<16)|2)
	}
	return true
}

func (s *state) beginnerCheckSteps(e *plugins.PluginItemActionEvent) bool {
	items := e.Player.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) || items[e.Slot].ID() != tierByName("beginner").scrollID {
		return false
	}
	for _, tr := range s.beginnerTrails(e.Player, true) {
		if tr.slot == e.Slot {
			e.Player.SendMessage(fmt.Sprintf("You have completed %d steps on this beginner clue scroll.", tr.state.Completed))
			return true
		}
	}
	return true
}

func (s *state) beginnerAdvance(p *game.Player, snapshot *beginnerTrail) bool {
	tr := s.beginnerStillHeld(p, snapshot)
	if tr == nil {
		return false
	}
	s.dismissUri(p)
	completed := tr.state.Completed + 1
	if completed >= tr.state.Length {
		p.Inventory().DeleteAtSlot(tr.slot, 1, false)
		p.Inventory().Adds(tierByName("beginner").casketID, 1)
		itemBox(p, tierByName("beginner").casketID, "You've obtained a casket!")
	} else {
		cat := s.beginnerData()
		st := tr.state
		st.Completed = completed
		st = s.beginnerNewStep(cat, st)
		item := p.Inventory().Items()[tr.slot]
		item.SetMetaValue(metaKey(tierByName("beginner")), st.metaJSON())
		p.Inventory().SetItem(tr.slot, item)
		p.Inventory().RefreshItems()
		itemBox(p, item.ID(), "You've found a new clue!")
	}
	return true
}

func (s *state) beginnerDialogue(p *game.Player, npcID int, lines []string, onEnd func()) {
	var spoken []spokenLine
	for _, line := range lines {
		spoken = append(spoken, spokenLine{npc: line, isNPC: true})
	}
	s.play(p, npcID, spoken, onEnd)
}

func (s *state) beginnerTalk(e *plugins.NpcInteractionEvent) {
	if e.Handled || !talkAction(e) {
		return
	}
	p := e.Player
	cat := s.beginnerData()
	if cat == nil {
		return
	}
	if e.NpcID == cat.uriNPC {
		s.mu.Lock()
		active := s.uris[p]
		s.mu.Unlock()
		if active == nil || active.npc != e.NPC {
			return
		}
		// Beginner Uri trails ride the shared uri map with a
		// synthetic trail; resolve by token.
		var tr *beginnerTrail
		for _, candidate := range s.beginnerTrails(p, false) {
			if active.trail != nil && candidate.state.Token == active.trail.state.Token {
				tr = candidate
			}
		}
		if tr == nil || !s.beginnerEmoteReady(p, tr.step) {
			s.dismissUri(p)
			return
		}
		e.Handled = true
		s.beginnerDialogue(p, e.NpcID, []string{"Well done, you've completed the challenge!"}, func() {
			s.mu.Lock()
			current := s.uris[p]
			s.mu.Unlock()
			if current != nil && current.npc == e.NPC {
				if latest := s.beginnerStillHeld(p, tr); latest != nil && s.beginnerEmoteReady(p, latest.step) {
					s.beginnerAdvance(p, latest)
				}
			}
		})
		return
	}
	var tr *beginnerTrail
	for _, candidate := range s.beginnerTrails(p, true) {
		for _, id := range candidate.step.npcIDs {
			if id == e.NpcID {
				tr = candidate
			}
		}
	}
	if tr == nil {
		return
	}
	switch tr.step.kind {
	case "anagram", "npc", "charlie", "hotcold":
	default:
		return
	}
	e.Handled = true
	nearNpc := func() bool { return distance(p.Location(), e.NPC.Location()) <= 3 }
	switch tr.step.kind {
	case "hotcold":
		if !heldID(p, cat.deviceID) {
			if p.Inventory().IsFull() {
				p.SendMessage("You need an inventory space for the strange device.")
				return
			}
			p.Inventory().Adds(cat.deviceID, 1)
		}
		s.beginnerDialogue(p, e.NpcID, []string{"This strange device will help you find your treasure. Feel it as you move around; when it shakes, dig nearby."}, nil)
	case "charlie":
		var task *beginnerStep
		if tr.state.Task != nil {
			for _, candidate := range cat.tasks {
				if candidate.row == *tr.state.Task {
					task = candidate
				}
			}
		}
		if task == nil {
			task = cat.tasks[s.pickIndex(len(cat.tasks))]
			st := tr.state
			st.Task = &task.row
			st.Revision++
			item := p.Inventory().Items()[tr.slot]
			item.SetMetaValue(metaKey(tierByName("beginner")), st.metaJSON())
			p.Inventory().SetItem(tr.slot, item)
			p.Inventory().RefreshItems()
			text := strings.Replace(task.text, "I need to give Charlie", "I really need", 1)
			text = strings.Replace(text, "I need to give", "I really need", 1)
			s.beginnerDialogue(p, e.NpcID, []string{text}, nil)
			return
		}
		waived := s.requirementWaived(p, "charlie", 0) && !heldID(p, task.itemID)
		if !waived && !heldID(p, task.itemID) {
			text := strings.Replace(task.text, "I need to give Charlie", "I still need", 1)
			text = strings.Replace(text, "I need to give", "I still need", 1)
			s.beginnerDialogue(p, e.NpcID, []string{text}, nil)
			return
		}
		s.beginnerDialogue(p, e.NpcID, []string{"Thank you so much!"}, func() {
			if s.beginnerStillHeld(p, tr) == nil || !nearNpc() || (!waived && !heldID(p, task.itemID)) {
				return
			}
			if !waived {
				p.Inventory().DeleteNumber(task.itemID, 1)
			}
			s.beginnerAdvance(p, tr)
		})
	default:
		s.beginnerDialogue(p, e.NpcID, []string{"Well done, you've found me!"}, func() {
			if nearNpc() {
				s.beginnerAdvance(p, tr)
			}
		})
	}
}

func (s *state) beginnerDig(e *plugins.CanUseItemEvent) {
	if !isSpadeDig(s, e) {
		return
	}
	p := e.Player
	cat := s.beginnerData()
	if cat == nil {
		return
	}
	var found *beginnerTrail
	for _, tr := range s.beginnerTrails(p, true) {
		if tr.step.kind == "map" && distance(p.Location(), tr.step.location) == 0 {
			found = tr
		}
		if tr.step.kind == "hotcold" && tr.state.Hotcold != nil {
			for _, target := range cat.hotcold {
				if target.row == *tr.state.Hotcold && distance(p.Location(), target.location) <= 4 {
					found = tr
				}
			}
		}
	}
	if found == nil {
		return
	}
	allow := false
	e.Allow = &allow
	playDig(s, p)
	s.beginnerAdvance(p, found)
}

func (s *state) beginnerEmoteReady(p *game.Player, step *beginnerStep) bool {
	if step.kind != "emote" || distance(p.Location(), step.location) > step.radius {
		return false
	}
	worn := map[int]bool{}
	for _, item := range p.Equipment().Items() {
		if item.Amount() > 0 {
			worn[item.ID()] = true
		}
	}
	for _, id := range step.equipment {
		if !worn[id] {
			return len(step.equipment) > 0 && s.requirementWaived(p, "emote", 0)
		}
	}
	return true
}

func (s *state) beginnerEmote(payload any) {
	p := payloadPlayer(payload)
	slot, ok := payloadInt(payload, "slot", "Slot")
	if p == nil || !ok {
		return
	}
	cat := s.beginnerData()
	if cat == nil || cat.uriNPC < 0 {
		return
	}
	for _, tr := range s.beginnerTrails(p, true) {
		if tr.step.emote != slot || !s.beginnerEmoteReady(p, tr.step) {
			continue
		}
		s.dismissUri(p)
		spots := freeTiles(p)
		npc := s.spawnNPC(cat.uriNPC, spots[0], p)
		if npc != nil {
			synthetic := &trail{tier: tierByName("beginner"), slot: tr.slot, state: tr.state}
			s.mu.Lock()
			s.uris[p] = &uriState{npc: npc, trail: synthetic, done: 1}
			s.mu.Unlock()
		}
		return
	}
}

func temperature(dist int) string {
	switch {
	case dist < 4:
		return "visibly shaking"
	case dist < 30:
		return "incredibly hot"
	case dist < 70:
		return "very hot"
	case dist < 100:
		return "hot"
	case dist < 150:
		return "warm"
	case dist < 200:
		return "cold"
	case dist < 500:
		return "very cold"
	default:
		return "ice cold"
	}
}

const shakingLine = "The device is visibly shaking and burns to the touch. This must be the spot."

func temperatureReading(current int, previous *int) string {
	now := temperature(current)
	if now == "visibly shaking" {
		return shakingLine
	}
	change := ""
	if previous != nil {
		switch {
		case current < *previous:
			change = ", and warmer than last time"
		case current > *previous:
			change = ", but colder than last time"
		default:
			change = ", and the same temperature as last time"
		}
	}
	return fmt.Sprintf("The device is %s%s.", now, change)
}

var feelSounds = map[string]int{
	"visibly shaking": 1197, "incredibly hot": 1197, "very hot": 1200, "hot": 1200,
	"warm": 1202, "cold": 1198, "very cold": 1199, "ice cold": 1199,
}

func playFeelSound(p *game.Player, current int) {
	if snd := senderOf(p); snd != nil {
		snd.SendSoundEffect(feelSounds[temperature(current)], 1, 0, 0)
	}
}

func (s *state) beginnerFeel(e *plugins.PluginItemActionEvent) bool {
	cat := s.beginnerData()
	if cat == nil || e.ItemID != cat.deviceID {
		return false
	}
	items := e.Player.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) || items[e.Slot].ID() != cat.deviceID {
		return false
	}
	var tr *beginnerTrail
	for _, candidate := range s.beginnerTrails(e.Player, true) {
		if candidate.step.kind == "hotcold" {
			tr = candidate
		}
	}
	if tr == nil {
		itemBox(e.Player, cat.deviceID, "The strange device is inactive.")
		return true
	}
	var target *beginnerStep
	if tr.state.Hotcold != nil {
		for _, candidate := range cat.hotcold {
			if candidate.row == *tr.state.Hotcold {
				target = candidate
			}
		}
	}
	if target == nil {
		itemBox(e.Player, cat.deviceID, "The strange device is inactive.")
		return true
	}
	current := distance(e.Player.Location(), target.location)
	e.Player.SendMessage(temperatureReading(current, tr.state.Previous))
	playFeelSound(e.Player, current)
	st := tr.state
	st.Previous = &current
	item := e.Player.Inventory().Items()[tr.slot]
	item.SetMetaValue(metaKey(tierByName("beginner")), st.metaJSON())
	e.Player.Inventory().SetItem(tr.slot, item)
	return true
}

func (s *state) beginnerCanEmote(payload any) {
	p := payloadPlayer(payload)
	sequence, ok := payloadInt(payload, "sequence", "Sequence")
	if p == nil || !ok || s.defs == nil {
		return
	}
	explore, _, _ := s.defs.GetSeqId("emote_explore")
	exploreLoop, _, _ := s.defs.GetSeqId("emote_explore_loop")
	if sequence != explore && sequence != exploreLoop {
		return
	}
	if intAttr(p, completedAttr(tierByName("beginner"))) >= 600 {
		return
	}
	payloadSet(payload, false, "allow", "Allow")
	p.SendMessage("You need to complete 600 beginner Treasure Trails to perform Explore.")
}
