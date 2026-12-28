package treasuretrails

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// trails/Skills + Falo + HotCold + Parts + Watson.

type fieldRule struct {
	ids     []int
	texts   []string
	min     int
	hasMin  bool
	boolean bool
	hasBool bool
}

type wornRule struct {
	slot int
	ids  []int
	name string
}

type areaRule struct {
	x, y [2]int
	z    int
}

type skillChallenge struct {
	event string
	match map[string]fieldRule
	worn  []wornRule
	area  *areaRule
}

// Client skill id -> Go skill index (Construction/Hunter swap).
func skillIndexByClientID(clientID int) int {
	switch clientID {
	case 21:
		return game.SkillHunter
	case 22:
		return game.SkillConstruction
	default:
		if clientID >= 0 && clientID < game.SkillCount {
			return clientID
		}
		return -1
	}
}

func (s *state) meetsTask(p *game.Player, task *skillTask) bool {
	for _, req := range task.reqs {
		index := skillIndexByClientID(req.stat)
		if index < 0 {
			continue
		}
		if p.Skills().CurrentLevel(index) < req.level {
			return false
		}
	}
	return true
}

func (s *state) chooseTask(p *game.Player, cat *catalogue) *skillTask {
	var able []*skillTask
	for _, task := range cat.supportedTasks {
		if s.meetsTask(p, task) {
			able = append(able, task)
		}
	}
	pool := able
	if len(pool) == 0 {
		pool = cat.supportedTasks
	}
	if len(pool) == 0 {
		return nil
	}
	return pool[s.pickIndex(len(pool))]
}

// skillScrollSlot: master's clue itself, or elite's Sherlock
// scroll slot (-1 when not carried).
func (s *state) skillScrollSlot(p *game.Player, tr *trail) int {
	if tr.step.family == "skillchallenge" {
		return tr.slot
	}
	return s.auxiliarySlot(p, tr, "skill")
}

func (s *state) sherlockTalk(e *plugins.NpcInteractionEvent) {
	if e.Handled || !talkAction(e) {
		return
	}
	p := e.Player
	var found *trail
	for _, tr := range s.startedTrails(p) {
		if tr.step.skillItem == 0 && tr.step.family != "skillchallenge" {
			continue
		}
		for _, id := range tr.step.npcIDs {
			if id == e.NpcID {
				found = tr
			}
		}
	}
	if found == nil {
		return
	}
	e.Handled = true
	tr := found
	steps := s.transcript(p, e.NPC, e.NpcID, "treasure-trails-skill-challenge")
	var said []spokenLine
	for _, step := range steps {
		if step.HasNPC {
			said = append(said, spokenLine{npc: step.NPCText, isNPC: true})
		}
	}
	if msg := messageText(steps, false); msg != "" {
		s.mu.Lock()
		s.doneMsg = msg
		s.mu.Unlock()
	}
	slot := s.skillScrollSlot(p, tr)
	if slot < 0 {
		line := spokenLine{npc: "Ah, just what I was looking for. I have a challenge for you. If you complete it, I'll give you something.", isNPC: true}
		if len(said) > 0 {
			line = said[0]
		}
		s.play(p, e.NpcID, []spokenLine{line}, func() { s.sherlockHandOut(p, e.NpcID, tr) })
		return
	}
	meta, _ := parseTrailState(p.Inventory().Items()[slot], metaKey(tr.tier))
	if !meta.TaskDone {
		standard := s.transcript(p, e.NPC, e.NpcID, "standard-dialogue")
		line := "If you find a scroll that requires my attention, bring it to me and I shall handle it."
		for _, step := range standard {
			if step.HasNPC && strings.Contains(strings.ToLower(step.NPCText), "scroll") {
				line = step.NPCText
				break
			}
		}
		s.play(p, e.NpcID, []spokenLine{{npc: line, isNPC: true}}, nil)
		return
	}
	line := spokenLine{npc: "Fantastic! Here, have this.", isNPC: true}
	if len(said) > 1 {
		line = said[1]
	}
	s.play(p, e.NpcID, []spokenLine{line}, func() { s.advance(p, tr, "", "", true, true) })
}

func (s *state) sherlockHandOut(p *game.Player, npcID int, snapshot *trail) {
	current := s.stillHeld(p, snapshot)
	if current == nil || s.skillScrollSlot(p, current) >= 0 {
		return
	}
	slot := freeSlot(p)
	if slot < 0 {
		p.SendMessage("You need a free inventory space to receive a challenge scroll.")
		return
	}
	task := s.chooseTask(p, current.cat)
	if task == nil {
		return
	}
	meta := current.state
	meta.Task = &task.row
	meta.TaskDone = false
	scroll := game.NewItem(current.step.skillItem, 1)
	scroll.SetMetaValue(metaKey(current.tier), meta.metaJSON())
	p.Inventory().SetItem(slot, scroll)
	p.Inventory().RefreshItems()
	name := s.npcName(npcID)
	if name == "" {
		name = "Sherlock"
	}
	itemBox(p, scroll.ID(), name+" has given you a challenge scroll!")
}

func (s *state) challengeMatches(challenge skillChallenge, p *game.Player, payload any) bool {
	for _, worn := range challenge.worn {
		items := p.Equipment().Items()
		if worn.slot < 0 || worn.slot >= len(items) {
			return false
		}
		item := items[worn.slot]
		if item.ID() <= 0 || item.Amount() <= 0 {
			return false
		}
		if len(worn.ids) > 0 {
			match := false
			for _, id := range worn.ids {
				if item.ID() == id {
					match = true
				}
			}
			if !match {
				return false
			}
		} else if !strings.Contains(strings.ToLower(s.itemName(item.ID())), strings.ToLower(worn.name)) {
			return false
		}
	}
	if challenge.area != nil {
		loc := p.Location()
		if x, ok := payloadInt(payload, "x", "X"); ok {
			loc.X = x
		}
		if y, ok := payloadInt(payload, "y", "Y"); ok {
			loc.Y = y
		}
		if z, ok := payloadInt(payload, "z", "Z"); ok {
			loc.Z = z
		}
		// Nested location field (struct or map).
		if f, ok := payloadField(payload, "location", "Location"); ok {
			if nested, isLoc := f.Interface().(game.Location); isLoc {
				loc = nested
			} else {
				if x, ok := payloadInt(f.Interface(), "x", "X"); ok {
					loc.X = x
				}
				if y, ok := payloadInt(f.Interface(), "y", "Y"); ok {
					loc.Y = y
				}
				if z, ok := payloadInt(f.Interface(), "z", "Z"); ok {
					loc.Z = z
				}
			}
		}
		area := challenge.area
		if loc.X < area.x[0] || loc.X > area.x[1] || loc.Y < area.y[0] || loc.Y > area.y[1] ||
			(area.z >= 0 && loc.Z != area.z) {
			return false
		}
	}
	for field, rule := range challenge.match {
		if len(rule.ids) > 0 {
			value, ok := payloadInt(payload, field)
			if !ok {
				return false
			}
			match := false
			for _, id := range rule.ids {
				if value == id {
					match = true
				}
			}
			if !match {
				return false
			}
		} else if rule.hasMin {
			value, ok := payloadInt(payload, field)
			if !ok || value < rule.min {
				return false
			}
		} else if rule.hasBool {
			value, ok := payloadBool(payload, field)
			if !ok || value != rule.boolean {
				return false
			}
		} else if len(rule.texts) > 0 {
			value, ok := payloadString(payload, field)
			if !ok {
				return false
			}
			match := false
			for _, text := range rule.texts {
				if value == text {
					match = true
				}
			}
			if !match {
				return false
			}
		}
	}
	return true
}

func (s *state) skillPerformed(event string, p *game.Player, payload any) {
	if p == nil {
		return
	}
	for _, tr := range s.trails(p) {
		slot := s.skillScrollSlot(p, tr)
		if slot < 0 {
			continue
		}
		meta, ok := parseTrailState(p.Inventory().Items()[slot], metaKey(tr.tier))
		if !ok || meta.TaskDone {
			continue
		}
		var task *skillTask
		if tr.step.family == "skillchallenge" {
			task = tr.cat.tasks[tr.step.row]
		} else if meta.Task != nil {
			task = tr.cat.tasks[*meta.Task]
		}
		if task == nil {
			continue
		}
		challenge, supported := skillChallenges[task.key]
		if !supported || challenge.event != event || !s.challengeMatches(challenge, p, payload) {
			continue
		}
		meta.TaskDone = true
		item := p.Inventory().Items()[slot]
		item.SetMetaValue(metaKey(tr.tier), meta.metaJSON())
		p.Inventory().SetItem(slot, item)
		p.Inventory().RefreshItems()
		s.mu.Lock()
		msg := s.doneMsg
		s.mu.Unlock()
		if msg == "" {
			msg = "You have completed your elite/master level challenge!"
		}
		p.SendMessage(msg)
	}
}

// ---- Falo ----

var faloSongRe = regexp.MustCompile(`(?i)\[(?:one of his )?random songs?\]`)

func (s *state) faloTrail(p *game.Player, npcID int) *trail {
	for _, tr := range s.startedTrails(p) {
		if !tr.step.falo {
			continue
		}
		for _, id := range tr.step.npcIDs {
			if id == npcID {
				return tr
			}
		}
	}
	return nil
}

func songOf(tr *trail) *song {
	if tr.state.Song == nil {
		return nil
	}
	for _, sg := range tr.cat.songs {
		if sg.row == *tr.state.Song {
			return sg
		}
	}
	return nil
}

func (s *state) sungLines(steps []definition.DialogueStep, sg *song) []spokenLine {
	lines := s.lines(steps, "")
	for i, line := range lines {
		if line.isNPC && faloSongRe.MatchString(line.npc) {
			lines[i].npc = faloSongRe.ReplaceAllString(line.npc, sg.text)
		}
	}
	return lines
}

func (s *state) faloTalk(e *plugins.NpcInteractionEvent) {
	if e.Handled || !talkAction(e) {
		return
	}
	p := e.Player
	tr := s.faloTrail(p, e.NpcID)
	if tr == nil {
		return
	}
	e.Handled = true
	req := map[string]any{"player": p, "key": "fremennik_trials"}
	s.emitEvent("quest:is-started", req)
	if started, answered := req["started"].(bool); answered && !started {
		s.play(p, e.NpcID, s.lines(s.transcript(p, e.NPC, e.NpcID,
			"standard-dialogue-if-the-player-has-not-started-fremennik-trials"), ""), nil)
		return
	}
	if sg := songOf(tr); sg != nil {
		s.play(p, e.NpcID, s.sungLines(s.transcript(p, e.NPC, e.NpcID,
			"treasure-trails-master-when-talked-to-again"), sg), nil)
		return
	}
	if len(tr.cat.songs) == 0 {
		return
	}
	sg := tr.cat.songs[s.pickIndex(len(tr.cat.songs))]
	st := tr.state
	st.Song = &sg.row
	item := p.Inventory().Items()[tr.slot]
	item.SetMetaValue(metaKey(tr.tier), st.metaJSON())
	p.Inventory().SetItem(tr.slot, item)
	p.Inventory().RefreshItems()
	s.play(p, e.NpcID, s.sungLines(s.transcript(p, e.NPC, e.NpcID, "treasure-trails-master"), sg), nil)
}

func (s *state) faloAnswer(sg *song, itemID int, p *game.Player) bool {
	if defs := p.ItemDefinitions(); defs != nil && defs.IsNoted(itemID) {
		return false
	}
	if !sg.hasGroup {
		for _, id := range sg.anyOf {
			if id == itemID {
				return true
			}
		}
		return false
	}
	if s.defs == nil {
		return false
	}
	def := s.defs.GetItem(itemID)
	if def == nil || def.Params == nil {
		return false
	}
	group, ok := anyInt(def.Params[trailItemGroupParm])
	return ok && group == sg.group
}

func (s *state) faloShowItem(e *plugins.PluginItemOnNpcEvent) {
	if e.Handled {
		return
	}
	p := e.Player
	tr := s.faloTrail(p, e.NpcID)
	if tr == nil {
		return
	}
	sg := songOf(tr)
	if sg == nil {
		return
	}
	e.Handled = true
	correct := s.faloAnswer(sg, e.ItemID, p) || s.requirementWaived(p, "falo", e.ItemID)
	variant := "treasure-trails-master-when-an-incorrect-item-is-used-on-him"
	if correct {
		variant = "treasure-trails-master-when-the-correct-item-is-used-on-him"
	}
	steps := s.transcript(p, e.Target, e.NpcID, variant)
	for _, step := range steps {
		if step.Type == "message" && strings.Contains(step.Text, "Falo") {
			p.SendMessage(step.Text)
		}
	}
	var npcLines []spokenLine
	for _, line := range s.speech(steps) {
		if line.isNPC {
			npcLines = append(npcLines, line)
		}
	}
	s.play(p, e.NpcID, npcLines, func() {
		if !correct {
			return
		}
		current := s.stillHeld(p, tr)
		if current == nil || current.state.Song == nil || *current.state.Song != sg.row {
			return
		}
		clueMsg := "You've been given a new clue!"
		for _, step := range steps {
			if step.Type == "message" && strings.Contains(strings.ToLower(step.Text), "clue") {
				clueMsg = step.Text
			}
		}
		s.advance(p, current, clueMsg, "You've obtained a casket!", true, true)
	})
}

// ---- Hot/cold (master) ----

func (s *state) masterDeviceID() int {
	if s.defs == nil {
		return -1
	}
	id, ok, err := s.defs.GetObjId("master_device")
	if err != nil || !ok {
		return -1
	}
	return id
}

func (s *state) hotColdSaid(steps []definition.DialogueStep) []spokenLine {
	var spoken []spokenLine
	for _, step := range steps {
		switch {
		case step.HasNPC:
			spoken = append(spoken, spokenLine{npc: step.NPCText, isNPC: true})
		case step.HasPlayer:
			spoken = append(spoken, spokenLine{player: step.PlayerText})
		case step.Type == "choice" && len(step.Options) > 0:
			spoken = append(spoken, s.hotColdSaid(step.Options[0].Steps)...)
		}
	}
	return spoken
}

func (s *state) hotColdAim(p *game.Player, snapshot *trail) {
	current := s.stillHeld(p, snapshot)
	if current == nil || current.state.Hotcold != nil || len(current.cat.hotcold) == 0 {
		return
	}
	target := current.cat.hotcold[s.pickIndex(len(current.cat.hotcold))]
	st := current.state
	st.Hotcold = &target.row
	st.Previous = nil
	item := p.Inventory().Items()[current.slot]
	item.SetMetaValue(metaKey(current.tier), st.metaJSON())
	p.Inventory().SetItem(current.slot, item)
	p.Inventory().RefreshItems()
}

func (s *state) hotColdTalk(e *plugins.NpcInteractionEvent) {
	if e.Handled || !talkAction(e) {
		return
	}
	p := e.Player
	var found *trail
	for _, tr := range s.startedTrails(p) {
		starter := false
		for _, key := range masterHotColdStarters {
			if tr.step.key == key {
				starter = true
			}
		}
		if !starter {
			continue
		}
		for _, id := range tr.step.npcIDs {
			if id == e.NpcID {
				found = tr
			}
		}
	}
	if found == nil {
		return
	}
	e.Handled = true
	tr := found
	req := map[string]any{"player": p, "key": "making_history"}
	s.emitEvent("quest:is-complete", req)
	if complete, answered := req["complete"].(bool); answered && !complete {
		s.play(p, e.NpcID, s.hotColdSaid(s.transcript(p, e.NPC, e.NpcID,
			"treasure-trails-master-when-player-has-not-completed-making-history")), nil)
		return
	}
	device := s.masterDeviceID()
	if heldID(p, device) {
		s.play(p, e.NpcID, s.hotColdSaid(s.transcript(p, e.NPC, e.NpcID,
			"treasure-trails-master-when-player-has-a-strange-device-in-their-inventory")),
			func() { s.hotColdAim(p, tr) })
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		s.play(p, e.NpcID, []spokenLine{{npc: "You should make some room for it before I can give you it.", isNPC: true}}, nil)
		return
	}
	s.play(p, e.NpcID, s.hotColdSaid(s.transcript(p, e.NPC, e.NpcID,
		"treasure-trails-master-when-player-does-not-have-a-strange-device-in-their-inventory")), func() {
		if s.stillHeld(p, tr) == nil || heldID(p, device) || p.Inventory().GetFreeSlots() < 1 {
			return
		}
		forceAdd(p, game.NewItem(device, 1))
		p.Inventory().RefreshItems()
		s.hotColdAim(p, tr)
		itemBox(p, device, "Jorral hands you the strange device.")
	})
}

func (s *state) masterTrails(p *game.Player) []*trail {
	var out []*trail
	for _, tr := range s.trails(p) {
		if tr.cat.oneItem {
			out = append(out, tr)
		}
	}
	return out
}

func (s *state) hotColdFeel(e *plugins.PluginItemActionEvent) bool {
	device := s.masterDeviceID()
	if e.ItemID != device || device < 0 {
		return false
	}
	p := e.Player
	trails := s.masterTrails(p)
	if len(trails) == 0 {
		p.SendMessage("This device won't function yet.")
		return true
	}
	var tr *trail
	for _, candidate := range trails {
		if candidate.state.Hotcold != nil {
			tr = candidate
		}
	}
	if tr == nil {
		itemBox(p, device, "The strange device is inactive.")
		return true
	}
	target := tr.cat.byRow[*tr.state.Hotcold]
	if target == nil {
		itemBox(p, device, "The strange device is inactive.")
		return true
	}
	current := distance(p.Location(), target.location)
	p.SendMessage(temperatureReading(current, tr.state.Previous))
	playFeelSound(p, current)
	st := tr.state
	st.Previous = &current
	item := p.Inventory().Items()[tr.slot]
	item.SetMetaValue(metaKey(tr.tier), st.metaJSON())
	p.Inventory().SetItem(tr.slot, item)
	p.Inventory().RefreshItems()
	damage := 3 + s.pickIndex(6)
	p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	p.SendMessage("The power of the strange device hurts you in the process.")
	return true
}

func (s *state) hotColdDig(e *plugins.CanUseItemEvent) {
	if !isSpadeDig(s, e) {
		return
	}
	p := e.Player
	var found *trail
	var target *step
	for _, tr := range s.masterTrails(p) {
		if tr.state.Hotcold == nil {
			continue
		}
		candidate := tr.cat.byRow[*tr.state.Hotcold]
		if candidate != nil && distance(p.Location(), candidate.location) <= 4 {
			found, target = tr, candidate
		}
	}
	if found == nil {
		return
	}
	allow := false
	e.Allow = &allow
	playDig(s, p)
	if target.encounter != nil && !found.state.Defeated {
		fight := *found
		fight.step = target
		if s.liveEncounter(p, &fight) == nil {
			s.summon(p, &fight)
		}
		return
	}
	p.SendMessage("The strange device cools as you find your treasure.")
	s.advance(p, found, "", "", true, true)
}

// ---- Parts (master three-part) ----

var tornPartNames = []string{"trail_master_part1", "trail_master_part2", "trail_master_part3"}

func (s *state) tornPartIDs() []int {
	var out []int
	for _, name := range tornPartNames {
		id := -1
		if s.defs != nil {
			if resolved, ok, err := s.defs.GetObjId(name); err == nil && ok {
				id = resolved
			}
		}
		out = append(out, id)
	}
	return out
}

type partFound struct {
	trail *trail
	index int
	step  *step
	open  bool
}

func (s *state) partOfStep(item game.Item, tr *trail) bool {
	meta, ok := parseTrailState(item, metaKey(tr.tier))
	return ok && meta.Token == tr.state.Token && meta.Revision == tr.state.Revision
}

func (s *state) partOwns(p *game.Player, tr *trail, index int) bool {
	id := s.tornPartIDs()[index]
	for _, items := range containersOf(p) {
		for _, item := range items {
			if item.ID() == id && s.partOfStep(item, tr) {
				return true
			}
		}
	}
	return false
}

func (s *state) partOpen(p *game.Player, tr *trail, index int) bool {
	found := index < len(tr.state.Found) && tr.state.Found[index]
	return !found || !s.partOwns(p, tr, index)
}

func (s *state) partAt(p *game.Player, matches func(*step) bool) *partFound {
	var owned *partFound
	for _, tr := range s.startedTrails(p) {
		if len(tr.state.Parts) == 0 {
			continue
		}
		for index, row := range tr.state.Parts {
			st := tr.cat.byRow[row]
			if st == nil || !matches(st) {
				continue
			}
			if s.partOpen(p, tr, index) {
				return &partFound{tr, index, st, true}
			}
			if owned == nil {
				owned = &partFound{tr, index, st, false}
			}
		}
	}
	return owned
}

func (s *state) openPart(p *game.Player, matches func(*step) bool) *partFound {
	found := s.partAt(p, matches)
	if found != nil && found.open {
		return found
	}
	return nil
}

func (s *state) partMeets(p *game.Player, st *step, npc *game.NPC) bool {
	cond, ok := masterPartConditions[st.key]
	if !ok {
		return true
	}
	if cond.requirementEvent != "" {
		req := map[string]any{"player": p, "npc": npc, "ready": false, "here": false}
		s.emitEvent(cond.requirementEvent, req)
		ready, _ := req["ready"].(bool)
		here, _ := req["here"].(bool)
		if !ready || !here {
			return false
		}
	}
	if cond.attack >= 0 || cond.other >= 0 {
		bonuses := game.ComputeBonuses(p, nil)
		value := 0
		if cond.attack >= 0 {
			value = bonuses.AttackBonus(cond.attack)
		} else {
			value = bonuses.OtherBonus(cond.other)
		}
		if cond.hasMin && value < cond.min {
			return false
		}
		if cond.hasMax && value > cond.max {
			return false
		}
	}
	if len(cond.notWorn) > 0 {
		for _, item := range p.Equipment().Items() {
			for _, id := range cond.notWorn {
				if item.ID() == id && item.Amount() > 0 {
					return false
				}
			}
		}
	}
	if len(cond.wornAny) > 0 {
		worn := false
		items := p.Equipment().Items()
		for _, slot := range cond.wornAny {
			if slot >= 0 && slot < len(items) && items[slot].ID() > 0 && items[slot].Amount() > 0 {
				worn = true
			}
		}
		if !worn {
			return false
		}
	}
	if cond.outfitCount > 0 {
		count := 0
		for _, req := range st.equipment {
			if s.wearing(p, req) {
				count++
			}
		}
		if count < cond.outfitCount {
			return false
		}
	}
	if cond.outfit {
		for _, req := range st.equipment {
			if !s.wearing(p, req) {
				return false
			}
		}
	}
	return true
}

func (s *state) partCarries(p *game.Player, st *step) bool {
	if s.defs == nil {
		return true
	}
	r := newDBReader(s.defs)
	have := map[int]bool{}
	for _, item := range p.Equipment().Items() {
		if item.Amount() > 0 {
			have[item.ID()] = true
		}
	}
	for _, item := range p.Inventory().Items() {
		if item.Amount() > 0 {
			have[item.ID()] = true
		}
	}
	for _, reqID := range st.requirements {
		row, err := s.defs.GetDbRow(reqID)
		if err != nil || row == nil || r.tableName(row) != "cluehelper_requirement_obj" {
			continue
		}
		needed := r.intVals(row, "item")
		met := false
		for _, id := range needed {
			if have[id] {
				met = true
			}
		}
		if !met {
			return false
		}
	}
	return true
}

func (s *state) partGive(p *game.Player, found *partFound) bool {
	current := s.stillHeld(p, found.trail)
	if current == nil || !s.partOpen(p, current, found.index) || p.Inventory().GetFreeSlots() < 1 {
		return false
	}
	st := current.state
	for len(st.Found) < 3 {
		st.Found = append(st.Found, false)
	}
	st.Found[found.index] = true
	item := p.Inventory().Items()[current.slot]
	item.SetMetaValue(metaKey(current.tier), st.metaJSON())
	p.Inventory().SetItem(current.slot, item)
	part := game.NewItem(s.tornPartIDs()[found.index], 1)
	part.SetMetaValue(metaKey(current.tier),
		trailState{Version: 1, Token: st.Token, Revision: st.Revision}.metaJSON())
	forceAdd(p, part)
	p.Inventory().RefreshItems()
	return true
}

func handOverLines(steps []definition.DialogueStep) ([]spokenLine, []spokenLine) {
	chosen := steps
	var conditions []definition.DialogueStep
	for _, step := range steps {
		if step.Type == "condition" {
			conditions = append(conditions, step)
		}
	}
	if len(conditions) > 0 {
		chosen = nil
		for _, condition := range conditions {
			lower := strings.ToLower(condition.Text)
			if !strings.Contains(lower, "full") && !strings.Contains(lower, "no free") &&
				!strings.Contains(lower, "no room") && !strings.Contains(lower, "no inventory") &&
				!strings.Contains(lower, "no space") {
				chosen = condition.Steps
				break
			}
		}
		if chosen == nil {
			chosen = steps
		}
	}
	var before, after []spokenLine
	handed := false
	for _, step := range chosen {
		if step.Type == "message" && strings.Contains(strings.ToLower(step.Text), "torn") {
			handed = true
		} else if step.HasNPC {
			if handed {
				after = append(after, spokenLine{npc: step.NPCText, isNPC: true})
			} else {
				before = append(before, spokenLine{npc: step.NPCText, isNPC: true})
			}
		}
	}
	if len(before) == 0 && len(after) == 0 {
		before = []spokenLine{{npc: "Here you go.", isNPC: true}}
	}
	return before, after
}

func (s *state) partHandOver(p *game.Player, npc *game.NPC, npcID int, found *partFound) {
	speaker := npcID
	if speaker < 0 && s.defs != nil {
		if id, ok, err := s.defs.GetNpcId("tog_juna_dummy"); err == nil && ok {
			speaker = id
		}
	}
	if p.Inventory().GetFreeSlots() < 1 {
		s.play(p, speaker, []spokenLine{{npc: "Hey, I have something for you but you don't have any space for it!", isNPC: true}}, nil)
		return
	}
	var steps []definition.DialogueStep
	if npc != nil {
		cond := masterPartConditions[found.step.key]
		if cond.pass != "" {
			steps = s.transcript(p, npc, npcID, cond.pass)
		} else {
			steps = s.firstTranscript(p, npc, npcID,
				[]string{"treasure-trails-master", "treasure-trails-master-with-inventory-space-available"})
		}
	}
	before, after := handOverLines(steps)
	partID := s.tornPartIDs()[found.index]
	s.playHandOver(p, speaker, before, func() { s.partGive(p, found) },
		partID, "You are handed a torn part of a clue scroll.", after)
}

func (s *state) partTalk(e *plugins.NpcInteractionEvent) {
	if e.Handled {
		return
	}
	option := strings.ToLower(e.Action)
	if option == "" && e.ClickType >= 1 && e.ClickType <= len(e.Actions) {
		option = strings.ToLower(e.Actions[e.ClickType-1])
	}
	if option != "talk-to" && option != "take-boat" {
		return
	}
	p := e.Player
	found := s.openPart(p, func(st *step) bool {
		if st.target != "npc" {
			return false
		}
		for _, id := range st.npcIDs {
			if id == e.NpcID {
				return true
			}
		}
		return false
	})
	if found == nil {
		return
	}
	if !s.partMeets(p, found.step, e.NPC) {
		cond := masterPartConditions[found.step.key]
		if cond.fail == "" {
			return
		}
		e.Handled = true
		s.play(p, e.NpcID, s.lines(s.transcript(p, e.NPC, e.NpcID, cond.fail), ""), nil)
		return
	}
	e.Handled = true
	s.partHandOver(p, e.NPC, e.NpcID, found)
}

func (s *state) partSearch(e *plugins.ObjectInteractionEvent) {
	if e.Handled {
		return
	}
	p := e.Player
	found := s.openPart(p, func(st *step) bool {
		if st.target != "loc" || distance(e.Location, st.location) > 1 {
			return false
		}
		for _, id := range st.locIDs {
			if id == e.ObjectID {
				return true
			}
			if s.defs != nil {
				if def := s.defs.GetObject(id); def != nil {
					for _, morph := range def.Transforms {
						if morph == e.ObjectID {
							return true
						}
					}
				}
			}
		}
		return false
	})
	if found == nil || !s.partMeets(p, found.step, nil) {
		return
	}
	e.Handled = true
	s.partHandOver(p, nil, -1, found)
}

func (s *state) partDig(e *plugins.CanUseItemEvent) {
	if !isSpadeDig(s, e) {
		return
	}
	p := e.Player
	found := s.partAt(p, func(st *step) bool {
		return st.target == "coord" && distance(p.Location(), st.location) == 0
	})
	if found == nil {
		return
	}
	allow := false
	e.Allow = &allow
	playDig(s, p)
	if !found.open {
		p.SendMessage("You distinctly remember already finding a torn clue scroll part here and there isn't another one to take.")
		return
	}
	if !s.partCarries(p, found.step) {
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.Inventory().Full()
		return
	}
	if s.partGive(p, found) {
		itemBox(p, s.tornPartIDs()[found.index], "You find a torn part of a clue scroll.")
	}
}

func (s *state) partCombine(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	items := p.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) {
		return false
	}
	meta, _ := parseTrailState(items[e.Slot], metaKey(tierByName("master")))
	var tr *trail
	for _, candidate := range s.trails(p) {
		if candidate.state.Token == meta.Token {
			tr = candidate
		}
	}
	if tr == nil {
		p.SendMessage("You cannot see how to combine the 3 pieces without also carrying your clue scroll.")
		return true
	}
	var slots []int
	for _, id := range s.tornPartIDs() {
		slot := -1
		for i, item := range p.Inventory().Items() {
			if item.ID() == id && s.partOfStep(item, tr) {
				slot = i
			}
		}
		slots = append(slots, slot)
	}
	for _, slot := range slots {
		if slot < 0 {
			mesbox(p, "I cannot combine the pieces without having all 3.")
			return true
		}
	}
	for _, slot := range slots {
		p.Inventory().DeleteAtSlot(slot, 1, false)
	}
	s.advance(p, tr, "You've obtained a new clue!", "You've obtained a casket!", true, true)
	return true
}

func (s *state) partInspect(e *plugins.PluginItemActionEvent) bool {
	items := e.Player.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) {
		return false
	}
	itemBox(e.Player, items[e.Slot].ID(), "There must be more parts to this. If I can combine them together...")
	return true
}

// ---- Watson ----

var watsonTiers = []string{"easy", "medium", "hard", "elite"}
var watsonArticles = map[string]string{"easy": "an", "medium": "a", "hard": "a", "elite": "an"}

func watsonAttr(tierName string) string { return "treasure-trails:watson-" + tierName }

func (s *state) isWatson(npcID int) bool {
	if s.defs == nil {
		return false
	}
	base, ok, err := s.defs.GetNpcId("trail_watson")
	if err != nil || !ok {
		return false
	}
	if npcID == base {
		return true
	}
	if def := s.defs.GetNpc(base); def != nil {
		for _, morph := range def.Transforms {
			if morph == npcID {
				return true
			}
		}
	}
	return false
}

func (s *state) watsonSync(p *game.Player) {
	snd := senderOf(p)
	if snd == nil || s.defs == nil {
		return
	}
	for _, tierName := range watsonTiers {
		if id, ok, err := s.defs.GetVarbitId("trail_watson_" + tierName); err == nil && ok {
			v := 0
			if boolAttr(p, watsonAttr(tierName)) {
				v = 1
			}
			snd.SendVarbit(id, v)
		}
	}
}

func (s *state) watsonStillNeeded(p *game.Player) string {
	var missing []string
	for _, tierName := range watsonTiers {
		if !boolAttr(p, watsonAttr(tierName)) {
			missing = append(missing, watsonArticles[tierName]+" "+tierName+" clue")
		}
	}
	list := ""
	if len(missing) > 1 {
		list = strings.Join(missing[:len(missing)-1], ", ") + " and " + missing[len(missing)-1]
	} else if len(missing) == 1 {
		list = missing[0]
	}
	return "I still need " + list + " from you before I give you a master clue scroll."
}

func (s *state) watsonSettle(p *game.Player, npcID int) bool {
	for _, tierName := range watsonTiers {
		if !boolAttr(p, watsonAttr(tierName)) {
			return false
		}
	}
	receive := map[string]any{"player": p, "tier": "master"}
	s.emitEvent("treasure-trails:can-receive", receive)
	if allowed, answered := receive["allowed"].(bool); answered && !allowed {
		return false
	}
	if p.Inventory().GetFreeSlots() < 1 {
		return false
	}
	clue := map[string]any{"player": p, "itemId": tierByName("master").scrollID, "box": false}
	s.emitEvent("treasure-trails:clue-item", clue)
	itemID, _ := anyInt(clue["itemId"])
	s.play(p, npcID, []spokenLine{{npc: "Nice work [player name], I've had one of each lower tier clue scroll from you.", isNPC: true}}, func() {
		for _, tierName := range watsonTiers {
			p.SetAttribute(watsonAttr(tierName), false)
		}
		s.watsonSync(p)
		forceAdd(p, game.NewItem(itemID, 1))
		p.Inventory().RefreshItems()
		what := "master scroll box"
		if itemID == tierByName("master").scrollID {
			what = "master clue scroll"
		}
		itemBox(p, itemID, "Watson hands you a "+what+".")
	})
	return true
}

func (s *state) watsonCheck(e *plugins.NpcInteractionEvent) {
	if e.Handled || !s.isWatson(e.NpcID) {
		return
	}
	action := e.Action
	if action == "" && e.ClickType >= 1 && e.ClickType <= len(e.Actions) {
		action = e.Actions[e.ClickType-1]
	}
	if action != "Check" {
		return
	}
	e.Handled = true
	if !s.watsonSettle(e.Player, e.NpcID) {
		s.play(e.Player, e.NpcID, []spokenLine{{npc: s.watsonStillNeeded(e.Player), isNPC: true}}, nil)
	}
}

func (s *state) watsonUseClue(e *plugins.PluginItemOnNpcEvent) {
	if e.Handled || !s.isWatson(e.NpcID) {
		return
	}
	p := e.Player
	match := clueScrollNameRe.FindStringSubmatch(s.itemName(e.ItemID))
	tierName := ""
	if match != nil {
		tierName = match[1]
	} else if form := s.classify(e.ItemID); form != nil && form.form == "Clue scroll" {
		tierName = form.tier
	}
	if tierName == "" || tierName == "beginner" {
		return
	}
	e.Handled = true
	if tierName == "master" {
		sherlock := false
		for _, tr := range s.trails(p) {
			if tr.slot == e.Slot && tr.step.family == "skillchallenge" && tr.step.target == "npc" {
				sherlock = true
			}
		}
		variant := "using-a-clue-scroll-on-watson-master-clue-with-any-other-active-step"
		if sherlock {
			variant = "using-a-clue-scroll-on-watson-master-clue-with-an-active-sherlock-step"
		}
		s.play(p, e.NpcID, s.lines(s.transcript(p, e.Target, e.NpcID, variant), ""), nil)
		return
	}
	if boolAttr(p, watsonAttr(tierName)) {
		p.SendMessage("You have already given Watson a clue scroll of that tier.")
		return
	}
	slot := e.Slot
	if s.api != nil {
		s.api.SendMultiChatboxPrompt(p, "Select an option",
			"Hand over "+tierName+" clue.", func() { s.watsonHandOver(p, e.NpcID, slot, tierName) },
			"Cancel.", func() {})
	}
}

func (s *state) watsonHandOver(p *game.Player, npcID, slot int, tierName string) {
	items := p.Inventory().Items()
	if slot < 0 || slot >= len(items) {
		return
	}
	form := s.classify(items[slot].ID())
	if form == nil || form.form != "Clue scroll" || form.tier != tierName || boolAttr(p, watsonAttr(tierName)) {
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, false)
	p.SetAttribute(watsonAttr(tierName), true)
	s.watsonSync(p)
	if s.watsonSettle(p, npcID) {
		return
	}
	mesbox(p, "You hand over the clue scroll to Watson.")
}
