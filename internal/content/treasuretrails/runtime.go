package treasuretrails

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// trails/Runtime.TreasureTrails.js: easy-master trail state in
// item meta, step completion by talk/search/dig/emote/music/
// kill, Uri and encounter handling.

const (
	emoteRadius  = 3
	musicRadius  = 5
	uriStandard  = "standard-dialogue"
	uriRefusal   = "speaking-with-another-player-s-uri-or-with-incorrect-attire"
	lastReadAttr = "treasure-trails:last-read"
)

type trailState struct {
	Version   int    `json:"version"`
	Token     string `json:"token"`
	Revision  int    `json:"revision"`
	Completed int    `json:"completed"`
	Length    int    `json:"length"`
	Row       int    `json:"row"`
	Defeated  bool   `json:"defeated,omitempty"`
	Solved    bool   `json:"solved,omitempty"`
	Image     *int   `json:"image,omitempty"`
	Task      *int   `json:"task,omitempty"`
	TaskDone  bool   `json:"taskDone,omitempty"`
	Song      *int   `json:"song,omitempty"`
	Hotcold   *int   `json:"hotcold,omitempty"`
	Previous  *int   `json:"previous,omitempty"`
	Parts     []int  `json:"parts,omitempty"`
	Found     []bool `json:"found,omitempty"`
	Masks     []int  `json:"masks,omitempty"`
	Unlit     *int   `json:"unlit,omitempty"`
}

func (st trailState) metaJSON() json.RawMessage {
	raw, _ := json.Marshal(st)
	return raw
}

func parseTrailState(item game.Item, key string) (trailState, bool) {
	raw, ok := item.GetMetaValue(key)
	if !ok {
		return trailState{}, false
	}
	var st trailState
	if err := json.Unmarshal(raw, &st); err != nil {
		return trailState{}, false
	}
	return st, true
}

type trail struct {
	tier  *tier
	cat   *catalogue
	item  game.Item
	slot  int
	state trailState
	step  *step
}

type uriState struct {
	npc   *game.NPC
	trail *trail
	done  int
}

type encounterState struct {
	npcs  []*game.NPC
	token string
}

func (s *state) tierOfItem(id int) *tier {
	for _, t := range memberTiers {
		if cat := s.data(t); cat != nil {
			if _, ok := cat.byItem[id]; ok {
				return t
			}
		}
	}
	return nil
}

func (s *state) trailLength(p *game.Player, t *tier) int {
	length := t.minLen + s.pickIndex(t.maxLen-t.minLen+1)
	if p == nil {
		return length
	}
	req := map[string]any{"player": p, "tier": t.name, "length": length,
		"minimum": t.minLen, "maximum": t.maxLen}
	s.emitEvent("treasure-trails:trail-length", req)
	if n, ok := anyInt(req["length"]); ok {
		if n < t.minLen {
			n = t.minLen
		}
		if n > t.maxLen {
			n = t.maxLen
		}
		return n
	}
	return length
}

func (s *state) requirementWaived(p *game.Player, kind string, itemID int) bool {
	req := map[string]any{"player": p, "kind": kind, "waived": false}
	if itemID != 0 {
		req["itemId"] = itemID
	}
	s.emitEvent("treasure-trails:requirement-waived", req)
	waived, _ := req["waived"].(bool)
	return waived
}

func (s *state) stepState(p *game.Player, cat *catalogue, st *step, base trailState) trailState {
	if !isThreePart(cat, st) {
		return base
	}
	var pool []*step
	for _, part := range cat.parts {
		if s.partOffered(p, part) {
			pool = append(pool, part)
		}
	}
	base.Parts = nil
	for len(base.Parts) < 3 && len(pool) > 0 {
		i := s.pickIndex(len(pool))
		base.Parts = append(base.Parts, pool[i].row)
		pool = append(pool[:i], pool[i+1:]...)
	}
	base.Found = []bool{false, false, false}
	return base
}

func (s *state) partOffered(p *game.Player, st *step) bool {
	cond, ok := masterPartConditions[st.key]
	if !ok || cond.requirementEvent == "" {
		return true
	}
	if p == nil {
		return false
	}
	req := map[string]any{"player": p, "npc": nil, "ready": false, "here": false}
	s.emitEvent(cond.requirementEvent, req)
	ready, _ := req["ready"].(bool)
	return ready
}

func validState(cat *catalogue, item game.Item, st trailState) bool {
	step := cat.byRow[st.Row]
	return st.Version == 1 && step != nil && step.itemID == item.ID() && st.Token != "" &&
		st.Length >= cat.tier.minLen && st.Length <= cat.tier.maxLen &&
		st.Completed >= 0 && st.Completed < st.Length
}

func stepItem(cat *catalogue, st *step, state trailState) game.Item {
	state.Row = st.row
	item := game.NewItem(st.itemID, 1)
	item.SetMetaValue(metaKey(cat.tier), state.metaJSON())
	return item
}

func isExtra(cat *catalogue, id int) bool {
	st := cat.byItem[id]
	if st == nil {
		return false
	}
	if st.challenge != nil && st.challenge.itemID == id {
		return true
	}
	for _, pid := range st.puzzleItems {
		if pid == id {
			return true
		}
	}
	return st.lightItem == id && id != 0 || st.skillItem == id && id != 0
}

// stateOf starts a fresh scroll's trail on a random rollable
// step, or returns the carried trail (Runtime.stateOf).
func (s *state) stateOf(p *game.Player, slot int) *trail {
	items := p.Inventory().Items()
	if slot < 0 || slot >= len(items) {
		return nil
	}
	item := items[slot]
	t := s.tierOfItem(item.ID())
	if t == nil {
		return nil
	}
	cat := s.data(t)
	if isExtra(cat, item.ID()) {
		current, _ := parseTrailState(item, metaKey(t))
		for _, tr := range s.trails(p) {
			if tr.state.Token == current.Token && tr.state.Revision == current.Revision {
				return tr
			}
		}
		return nil
	}
	if current, ok := parseTrailState(item, metaKey(t)); ok && validState(cat, item, current) {
		return &trail{tier: t, cat: cat, item: item, slot: slot, state: current, step: cat.byRow[current.Row]}
	}
	if len(cat.rollable) == 0 {
		return nil
	}
	st := cat.rollable[s.pickIndex(len(cat.rollable))]
	state := trailState{Version: 1, Token: newToken(), Revision: 0, Completed: 0,
		Length: s.trailLength(p, t), Row: st.row}
	state = s.stepState(p, cat, st, state)
	replacement := stepItem(cat, st, state)
	p.Inventory().SetItem(slot, replacement)
	p.Inventory().RefreshItems()
	return &trail{tier: t, cat: cat, item: replacement, slot: slot, state: state, step: st}
}

func (s *state) trails(p *game.Player) []*trail {
	var out []*trail
	for slot, item := range p.Inventory().Items() {
		if item.Amount() <= 0 {
			continue
		}
		t := s.tierOfItem(item.ID())
		if t == nil {
			continue
		}
		cat := s.data(t)
		st, ok := parseTrailState(item, metaKey(t))
		if !ok || !validState(cat, item, st) {
			continue
		}
		if cat.byItem[item.ID()].itemID != item.ID() {
			continue
		}
		out = append(out, &trail{tier: t, cat: cat, item: item, slot: slot, state: st, step: cat.byRow[st.Row]})
	}
	return out
}

func (s *state) startedTrails(p *game.Player) []*trail {
	for slot, item := range p.Inventory().Items() {
		if item.Amount() > 0 && s.tierOfItem(item.ID()) != nil {
			s.stateOf(p, slot)
		}
	}
	return s.trails(p)
}

func (s *state) stillHeld(p *game.Player, snapshot *trail) *trail {
	if snapshot == nil {
		return nil
	}
	for _, tr := range s.trails(p) {
		if tr.state.Token == snapshot.state.Token && tr.state.Revision == snapshot.state.Revision {
			return tr
		}
	}
	return nil
}

func clueText(s *state, st *step) string {
	switch st.family {
	case "music":
		where := strings.TrimSuffix(st.description, ".")
		if where != "" {
			where = strings.ToLower(where[:1]) + where[1:]
		}
		npc := ""
		if len(st.npcIDs) > 0 {
			npc = s.npcName(st.npcIDs[0])
		}
		return fmt.Sprintf("The clue reveals who to speak to:<br><br>I'd like to hear some music.<br>Come and see me %s, and play:<br>%s<br>Thanks,<br>%s", where, st.track, npc)
	case "anagram":
		return "This anagram reveals<br>who to speak to next:<br><br>" + st.text
	case "cipher":
		return "The cipher reveals who to speak to:<br><br>" + st.text
	case "fairyring":
		return "The cryptic reveals where to dig:<br><br>" + st.text
	}
	return st.text
}

func (s *state) auxiliarySlot(p *game.Player, tr *trail, kind string) int {
	var ids []int
	switch kind {
	case "challenge":
		if tr.step.challenge != nil {
			ids = []int{tr.step.challenge.itemID}
		}
	case "puzzle":
		ids = tr.step.puzzleItems
	case "light":
		ids = []int{tr.step.lightItem}
	case "skill":
		ids = []int{tr.step.skillItem}
	}
	for slot, item := range p.Inventory().Items() {
		match := false
		for _, id := range ids {
			if id != 0 && item.ID() == id {
				match = true
			}
		}
		if !match {
			continue
		}
		meta, ok := parseTrailState(item, metaKey(tr.tier))
		if ok && meta.Token == tr.state.Token && meta.Revision == tr.state.Revision {
			return slot
		}
	}
	return -1
}

func (s *state) boxSlot(p *game.Player, tr *trail) int {
	a, b := s.auxiliarySlot(p, tr, "puzzle"), s.auxiliarySlot(p, tr, "light")
	if a > b {
		return a
	}
	return b
}

func (s *state) readClue(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	items := p.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) {
		return false
	}
	item := items[e.Slot]
	t := s.tierOfItem(item.ID())
	if t == nil {
		return false
	}
	cat := s.data(t)
	st := cat.byItem[item.ID()]
	snd := senderOf(p)
	if (st.challenge != nil && st.challenge.itemID == item.ID()) || (st.skillItem != 0 && st.skillItem == item.ID()) {
		meta, _ := parseTrailState(item, metaKey(t))
		own := st
		for _, tr := range s.trails(p) {
			if tr.state.Token == meta.Token {
				own = tr.step
			}
		}
		text := ""
		if item.ID() == own.skillItem {
			if meta.Task != nil {
				if task := cat.tasks[*meta.Task]; task != nil {
					text = task.text
				}
			}
		} else if own.challenge != nil {
			text = own.challenge.question
		}
		if snd != nil && cat.textInterface >= 0 {
			snd.SendInterface(cat.textInterface)
			snd.SendString(text, (cat.textInterface<<16)|2)
		}
		return true
	}
	tr := s.stateOf(p, e.Slot)
	if tr == nil {
		p.SendMessage("You can't read this clue right now.")
		return true
	}
	p.SetAttribute(lastReadAttr, map[string]any{"tier": tr.tier.name, "token": tr.state.Token})
	if snd == nil {
		return true
	}
	if tr.step.family == "map" && tr.step.interfaceID >= 0 {
		snd.SendInterface(tr.step.interfaceID)
		return true
	}
	if cat.textInterface >= 0 {
		snd.SendInterface(cat.textInterface)
		text := clueText(s, tr.step)
		if len(tr.state.Parts) > 0 {
			text = s.partsText(tr)
		}
		snd.SendString(text, (cat.textInterface<<16)|2)
	}
	return true
}

func (s *state) partsText(tr *trail) string {
	var parts []string
	for i, row := range tr.state.Parts {
		text := ""
		if part := tr.cat.byRow[row]; part != nil {
			text = part.text
		}
		if i < len(tr.state.Found) && tr.state.Found[i] {
			text = "<str>" + text + "</str>"
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "<br><br>")
}

func (s *state) checkSteps(e *plugins.PluginItemActionEvent) bool {
	tr := s.stateOf(e.Player, e.Slot)
	if tr == nil {
		return false
	}
	e.Player.SendMessage(fmt.Sprintf("You have completed %d steps on this %s Treasure Trail.", tr.state.Completed, tr.tier.name))
	return true
}

func (s *state) dismissUri(p *game.Player) {
	s.mu.Lock()
	active := s.uris[p]
	delete(s.uris, p)
	s.mu.Unlock()
	if active != nil {
		s.removeNPC(active.npc)
	}
}

func (s *state) nextItem(p *game.Player, tr *trail) (bool, game.Item) {
	completed := tr.state.Completed + 1
	if completed >= tr.state.Length {
		return true, game.NewItem(tr.tier.casketID, 1)
	}
	carried := tr.state
	carried.Defeated, carried.Solved, carried.TaskDone = false, false, false
	carried.Image, carried.Task, carried.Song, carried.Hotcold, carried.Previous = nil, nil, nil, nil, nil
	carried.Parts, carried.Found, carried.Masks, carried.Unlit = nil, nil, nil, nil
	carried.Completed = completed
	carried.Revision = tr.state.Revision + 1
	st := tr.cat.rollable[s.pickIndex(len(tr.cat.rollable))]
	carried = s.stepState(p, tr.cat, st, carried)
	return false, stepItem(tr.cat, st, carried)
}

// advance replaces the clue with the next step or the casket
// (Runtime.advance). said overrides {clue, casket} messages.
func (s *state) advance(p *game.Player, snapshot *trail, saidClue, saidCasket string, show, removeUri bool) bool {
	tr := s.stillHeld(p, snapshot)
	if tr == nil {
		return false
	}
	inv := p.Inventory()
	isFinal := tr.state.Completed+1 >= tr.state.Length
	var finalItem game.Item
	mergeCasket := false
	if isFinal {
		_, finalItem = s.nextItem(p, tr)
		for _, item := range inv.Items() {
			if item.ID() == finalItem.ID() && item.Amount() > 0 {
				mergeCasket = true
			}
		}
	}
	if mergeCasket {
		clue := inv.Items()[tr.slot]
		credited := false
		inv.SetItem(tr.slot, game.NewItem(-1, 0))
		if inv.GetAddableAmount(finalItem) >= finalItem.Amount() {
			inv.Add(finalItem, false)
			credited = true
		}
		if !credited {
			inv.SetItem(tr.slot, clue)
			inv.Full()
			return false
		}
	}
	if removeUri {
		s.dismissUri(p)
	}
	s.dismissEncounter(p)
	for _, kind := range []string{"challenge", "puzzle", "light", "skill"} {
		if slot := s.auxiliarySlot(p, tr, kind); slot >= 0 {
			inv.SetItem(slot, game.NewItem(-1, 0))
		}
	}
	casket, received := isFinal, finalItem
	if !isFinal {
		casket, received = s.nextItem(p, tr)
	}
	words := saidClue
	if casket {
		words = saidCasket
		if words == "" {
			words = "You've obtained a casket!"
		}
	} else if words == "" {
		words = "You've found a new clue!"
	}
	if !mergeCasket {
		inv.SetItem(tr.slot, received)
	}
	inv.RefreshItems()
	if show {
		itemBox(p, received.ID(), words)
	}
	return true
}

func (s *state) isUri(npcID int) bool {
	for _, t := range memberTiers {
		if cat := s.data(t); cat != nil && cat.uriNPC == npcID && npcID >= 0 {
			return true
		}
	}
	return false
}

func talkAction(e *plugins.NpcInteractionEvent) bool {
	if e.Action != "" {
		return strings.EqualFold(e.Action, "Talk-to")
	}
	if e.ClickType >= 1 && e.ClickType <= len(e.Actions) {
		return strings.EqualFold(e.Actions[e.ClickType-1], "Talk-to")
	}
	return false
}

func (s *state) talk(e *plugins.NpcInteractionEvent) {
	if e.Handled || !talkAction(e) {
		return
	}
	p := e.Player
	if s.isUri(e.NpcID) {
		s.mu.Lock()
		active := s.uris[p]
		s.mu.Unlock()
		if active == nil || active.npc != e.NPC {
			return
		}
		tr := s.stillHeld(p, active.trail)
		if tr == nil {
			s.dismissUri(p)
			return
		}
		e.Handled = true
		s.meetUri(p, e.NPC, e.NpcID, tr)
		return
	}
	var found *trail
	for _, tr := range s.startedTrails(p) {
		if tr.step.family != "anagram" && tr.step.family != "cryptic" && tr.step.family != "cipher" && tr.step.family != "music" {
			continue
		}
		if tr.step.target != "npc" || tr.step.skillItem != 0 || tr.step.falo {
			continue
		}
		hotColdStarter := false
		for _, starter := range masterHotColdStarters {
			if tr.step.key == starter {
				hotColdStarter = true
			}
		}
		if hotColdStarter {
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
	if tr.step.family == "music" {
		s.hearSong(p, e.NpcID, tr)
		return
	}
	if len(tr.step.puzzleItems) > 0 || tr.step.lightItem != 0 {
		if s.boxSlot(p, tr) >= 0 {
			s.puzzleAgain(p, e.NPC, e.NpcID, tr)
		} else {
			s.handOutPuzzle(p, e.NPC, e.NpcID, tr)
		}
		return
	}
	if tr.step.challenge != nil && tr.step.challenge.itemID != 0 {
		if s.auxiliarySlot(p, tr, "challenge") >= 0 {
			s.askAnswer(p, e.NPC, e.NpcID, tr)
		} else {
			s.handOutChallenge(p, e.NPC, e.NpcID, tr)
		}
		return
	}
	steps := s.transcript(p, e.NPC, e.NpcID, "treasure-trails-"+tr.tier.name)
	said := s.lines(steps, s.npcName(e.NpcID))
	if len(said) == 0 {
		said = []spokenLine{{npc: "Well done, you've found me!", isNPC: true}}
	}
	clueMsg := messageText(steps, false)
	if clueMsg == "" {
		clueMsg = s.npcName(e.NpcID) + " has given you another clue scroll!"
	}
	casketMsg := messageText(steps, true)
	if casketMsg == "" {
		casketMsg = "You've obtained a casket!"
	}
	s.play(p, e.NpcID, said, func() { s.advance(p, tr, clueMsg, casketMsg, true, true) })
}

func (s *state) meetUri(p *game.Player, npc *game.NPC, npcID int, tr *trail) {
	s.mu.Lock()
	active := s.uris[p]
	s.mu.Unlock()
	ready := active != nil && s.emoteReady(p, tr.step) && active.done >= len(tr.step.emotes)
	if !ready {
		refusal := s.lines(s.transcript(p, npc, npcID, uriRefusal), s.npcName(npcID))
		if len(refusal) == 0 {
			refusal = []spokenLine{{npc: "I do not believe we have any business, Comrade.", isNPC: true}}
		}
		s.play(p, npcID, refusal, nil)
		return
	}
	steps := s.transcript(p, npc, npcID, uriStandard)
	said := s.lines(steps, s.npcName(npcID))
	var what *spokenLine
	for _, step := range steps {
		if step.HasPlayer {
			line := spokenLine{player: step.PlayerText}
			what = &line
			break
		}
	}
	casket := tr.state.Completed+1 >= tr.state.Length
	words := ""
	if !casket && tr.tier.uriMessage != "" {
		words = tr.tier.uriMessage
	} else {
		words = messageText(steps, casket)
	}
	if words == "" {
		if casket {
			words = "You've obtained a casket!"
		} else {
			words = "You have been given a new clue!"
		}
	}
	if !s.advance(p, tr, "", "", false, false) {
		return
	}
	received := p.Inventory().Items()[tr.slot].ID()
	if casket {
		received = tr.tier.casketID
	} else if tr.tier.uriDisplay != "" && s.defs != nil {
		if id, ok, err := s.defs.GetObjId(tr.tier.uriDisplay); err == nil && ok {
			received = id
		}
	}
	if what != nil {
		said = append(said, *what)
	}
	s.play(p, npcID, said, func() {
		s.mu.Lock()
		current := s.uris[p]
		s.mu.Unlock()
		if current != nil && current.npc == npc {
			s.dismissUri(p)
		}
		itemBox(p, received, words)
	})
}

func (s *state) handOutChallenge(p *game.Player, npc *game.NPC, npcID int, tr *trail) {
	steps := s.transcript(p, npc, npcID, "treasure-trails-"+tr.tier.name)
	s.play(p, npcID, s.lines(steps, s.npcName(npcID)), func() {
		current := s.stillHeld(p, tr)
		if current == nil || s.auxiliarySlot(p, current, "challenge") >= 0 {
			return
		}
		slot := freeSlot(p)
		if slot < 0 {
			p.SendMessage("You need a free inventory space to receive a challenge scroll.")
			return
		}
		scroll := game.NewItem(current.step.challenge.itemID, 1)
		scroll.SetMetaValue(metaKey(current.tier), current.state.metaJSON())
		p.Inventory().SetItem(slot, scroll)
		p.Inventory().RefreshItems()
		msg := messageText(steps, false)
		if msg == "" {
			msg = s.npcName(npcID) + " has given you a challenge scroll!"
		}
		itemBox(p, scroll.ID(), msg)
	})
}

func (s *state) handOutPuzzle(p *game.Player, npc *game.NPC, npcID int, tr *trail) {
	steps := s.transcript(p, npc, npcID, "treasure-trails-"+tr.tier.name)
	s.play(p, npcID, s.speech(steps), func() {
		current := s.stillHeld(p, tr)
		if current == nil || s.boxSlot(p, current) >= 0 {
			return
		}
		slot := freeSlot(p)
		light := current.step.lightItem != 0 && (len(current.step.puzzleItems) == 0 || s.rand() < 0.5)
		kind := "puzzle box"
		if light {
			kind = "light box"
		}
		if slot < 0 {
			p.SendMessage("You need a free inventory space to receive a " + kind + ".")
			return
		}
		meta := current.state
		meta.Solved = false
		var box game.Item
		if light {
			box = game.NewItem(current.step.lightItem, 1)
		} else {
			var image *int
			itemID := current.step.puzzleItems[0]
			if len(current.tier.puzzleImages) > 0 {
				img := current.tier.puzzleImages[s.pickIndex(len(current.tier.puzzleImages))]
				image = &img
				if current.tier.puzzleBoxes != nil && s.defs != nil {
					if id, ok, err := s.defs.GetObjId(current.tier.puzzleBoxes[img]); err == nil && ok {
						itemID = id
					}
				}
			}
			meta.Image = image
			box = game.NewItem(itemID, 1)
		}
		box.SetMetaValue(metaKey(current.tier), meta.metaJSON())
		p.Inventory().SetItem(slot, box)
		p.Inventory().RefreshItems()
		if current.step.lightItem != 0 {
			what := "puzzlebox!"
			if light {
				what = "light puzzle box."
			}
			itemBox(p, box.ID(), s.npcName(npcID)+" hands you a "+what)
		} else {
			msg := messageText(steps, false)
			if msg == "" {
				msg = s.npcName(npcID) + " has given you a " + kind + "!"
			}
			p.SendMessage(msg)
		}
	})
}

func (s *state) puzzleAgain(p *game.Player, npc *game.NPC, npcID int, tr *trail) {
	slot := s.boxSlot(p, tr)
	solved := false
	if slot >= 0 {
		meta, _ := parseTrailState(p.Inventory().Items()[slot], metaKey(tr.tier))
		solved = meta.Solved
	}
	steps := s.puzzleTranscript(p, npc, npcID, tr.tier.name, solved)
	said := s.lines(steps, "")
	if !solved {
		if len(said) == 0 {
			said = []spokenLine{{npc: "Sorry but you haven't solved the puzzle yet.", isNPC: true}}
		}
		s.play(p, npcID, said, nil)
		return
	}
	s.play(p, npcID, said, func() {
		latest := s.stillHeld(p, tr)
		if latest == nil {
			return
		}
		slot := s.boxSlot(p, latest)
		if slot < 0 {
			return
		}
		meta, _ := parseTrailState(p.Inventory().Items()[slot], metaKey(latest.tier))
		if !meta.Solved {
			return
		}
		casket := latest.state.Completed+1 >= latest.state.Length
		words := messageText(steps, casket)
		clueMsg, casketMsg := words, words
		if clueMsg == "" {
			clueMsg = s.npcName(npcID) + " has given you another clue scroll!"
		}
		if casketMsg == "" {
			casketMsg = "You've obtained a casket!"
		}
		_ = casket
		s.advance(p, latest, clueMsg, casketMsg, true, true)
	})
}

func (s *state) askAnswer(p *game.Player, npc *game.NPC, npcID int, tr *trail) {
	steps := s.againTranscript(p, npc, npcID, tr.tier.name)
	prompt := s.lines(steps, s.npcName(npcID))
	ask := "Please enter the answer to the question."
	for _, line := range prompt {
		if line.isNPC {
			ask = line.npc
			break
		}
	}
	if len(prompt) == 0 {
		prompt = []spokenLine{{npc: ask, isNPC: true}}
	}
	s.play(p, npcID, prompt, func() {
		p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
			s.answered(p, npc, npcID, tr, steps, amount)
		}})
		if snd := senderOf(p); snd != nil {
			snd.SendEnterAmountPrompt("Enter amount:")
		}
	})
}

func (s *state) answered(p *game.Player, npc *game.NPC, npcID int, tr *trail, steps []definition.DialogueStep, amount int) {
	current := s.stillHeld(p, tr)
	if current == nil || s.auxiliarySlot(p, current, "challenge") < 0 {
		return
	}
	if amount != current.step.challenge.answer {
		wrong := s.lines(wrongBranch(steps), s.npcName(npcID))
		if len(wrong) == 0 {
			wrong = []spokenLine{{npc: "Wrong! Try again.", isNPC: true}}
		}
		s.play(p, npcID, wrong, nil)
		return
	}
	correct := correctBranch(steps)
	said := s.lines(correct, s.npcName(npcID))
	if len(said) == 0 {
		said = []spokenLine{{npc: "Correct.", isNPC: true}}
	}
	s.play(p, npcID, said, func() {
		latest := s.stillHeld(p, current)
		if latest == nil || s.auxiliarySlot(p, latest, "challenge") < 0 {
			return
		}
		casket := latest.state.Completed+1 >= latest.state.Length
		words := messageText(correct, casket)
		clueMsg, casketMsg := words, words
		if clueMsg == "" {
			clueMsg = s.npcName(npcID) + " has given you another clue scroll!"
		}
		if casketMsg == "" {
			casketMsg = "You've obtained a casket!"
		}
		s.advance(p, latest, clueMsg, casketMsg, true, true)
	})
}

func (s *state) search(e *plugins.ObjectInteractionEvent) {
	if e.Handled {
		return
	}
	p := e.Player
	var found *trail
	for _, tr := range s.startedTrails(p) {
		if tr.step.target != "loc" && tr.step.target != "key" {
			continue
		}
		for _, id := range tr.step.locIDs {
			if id == e.ObjectID && distance(e.Location, tr.step.location) == 0 {
				found = tr
			}
		}
	}
	if found == nil {
		return
	}
	e.Handled = true
	if found.step.target == "key" && !heldID(p, found.step.keyItem) {
		p.SendMessage("It is locked. " + found.step.description)
		return
	}
	if found.step.target == "key" {
		p.Inventory().DeleteNumber(found.step.keyItem, 1)
	}
	s.advance(p, found, "", "", true, true)
}

func (s *state) keyDrop(payload any) {
	p := payloadPlayer(payload)
	npcID, ok := payloadInt(payload, "NpcID", "npcId")
	if p == nil || !ok {
		return
	}
	drops, setDrops, ok := payloadDrops(payload)
	if !ok {
		return
	}
	for _, tr := range s.trails(p) {
		if tr.step.target != "key" || heldID(p, tr.step.keyItem) {
			continue
		}
		for _, id := range tr.step.npcIDs {
			if id == npcID {
				setDrops(append(drops, dropEntry{ItemID: tr.step.keyItem, Amount: 1}))
				return
			}
		}
	}
}

func (s *state) killDrop(e *plugins.NpcDeathEvent) {
	if e.Killer == nil {
		return
	}
	for _, tr := range s.trails(e.Killer) {
		if tr.step.target != "kill" {
			continue
		}
		for _, id := range tr.step.npcIDs {
			if id != e.NpcID {
				continue
			}
			_, next := s.nextItem(e.Killer, tr)
			e.Killer.Inventory().DeleteAtSlot(tr.slot, 1, true)
			if game.Hooks.DropGroundItem != nil {
				game.Hooks.DropGroundItem(next, e.Location, e.Killer)
			}
			e.Killer.SendMessage("<col=ff0000>You spot a new clue falling to the floor.</col>")
			return
		}
	}
}

func (s *state) dig(e *plugins.CanUseItemEvent) {
	if !isSpadeDig(s, e) {
		return
	}
	p := e.Player
	var found *trail
	for _, tr := range s.startedTrails(p) {
		family := tr.step.family
		if family != "map" && family != "cryptic" && family != "coordinate" && family != "fairyring" {
			continue
		}
		if tr.step.target == "coord" && distance(p.Location(), tr.step.location) == 0 {
			found = tr
		}
	}
	if found == nil {
		return
	}
	allow := false
	e.Allow = &allow
	playDig(s, p)
	if found.step.encounter != nil && !found.state.Defeated {
		if s.liveEncounter(p, found) == nil {
			s.summon(p, found)
		}
		return
	}
	s.advance(p, found, found.tier.digMessage, "", true, true)
}

func npcAlive(npc *game.NPC) bool {
	return npc != nil && npc.CurrentHitpoints() > 0
}

func (s *state) liveEncounter(p *game.Player, tr *trail) *encounterState {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := s.encounters[p]
	if active == nil || active.token != tr.state.Token {
		return nil
	}
	for _, npc := range active.npcs {
		if npcAlive(npc) {
			return active
		}
	}
	return nil
}

func (s *state) summon(p *game.Player, tr *trail) *game.NPC {
	s.dismissEncounter(p)
	spots := freeTiles(p)
	if len(spots) == 0 || tr.step.encounter == nil {
		return nil
	}
	var npcs []*game.NPC
	for i, id := range tr.step.encounter.npcIDs {
		npc := s.spawnNPC(id, spots[i%len(spots)], p)
		if npc != nil {
			npcs = append(npcs, npc)
		}
	}
	if len(npcs) == 0 {
		return nil
	}
	s.mu.Lock()
	s.encounters[p] = &encounterState{npcs: npcs, token: tr.state.Token}
	for _, npc := range npcs {
		s.encOwners[npc] = p
	}
	s.mu.Unlock()
	for _, npc := range npcs {
		npc.GetCombat().Attack(&p.Mobile)
	}
	return npcs[0]
}

func (s *state) dismissEncounter(p *game.Player) {
	s.mu.Lock()
	active := s.encounters[p]
	delete(s.encounters, p)
	if active != nil {
		for _, npc := range active.npcs {
			delete(s.encOwners, npc)
		}
	}
	s.mu.Unlock()
	if active != nil {
		for _, npc := range active.npcs {
			if npcAlive(npc) {
				s.removeNPC(npc)
			}
		}
	}
}

func (s *state) encounterDied(e *plugins.NpcDeathEvent) {
	s.mu.Lock()
	p := s.encOwners[e.NPC]
	active := s.encounters[p]
	s.mu.Unlock()
	if p == nil || active == nil {
		return
	}
	ours := false
	for _, npc := range active.npcs {
		if npc == e.NPC {
			ours = true
		} else if npcAlive(npc) {
			return
		}
	}
	if !ours {
		return
	}
	s.mu.Lock()
	delete(s.encounters, p)
	for _, npc := range active.npcs {
		delete(s.encOwners, npc)
	}
	s.mu.Unlock()
	for _, tr := range s.trails(p) {
		if tr.state.Token != active.token {
			continue
		}
		st := tr.state
		st.Defeated = true
		st.Revision++
		item := p.Inventory().Items()[tr.slot]
		item.SetMetaValue(metaKey(tr.tier), st.metaJSON())
		p.Inventory().SetItem(tr.slot, item)
		p.Inventory().RefreshItems()
		updated := *tr
		updated.state = st
		if tr.step.family == "emote" && s.emoteReady(p, tr.step) {
			s.spawnUri(p, &updated)
		}
		return
	}
}

func (s *state) wearing(p *game.Player, req outfitReq) bool {
	if req.emptySlot >= 0 {
		for slot, item := range p.Equipment().Items() {
			wornSlot := slot
			if defs := p.ItemDefinitions(); defs != nil {
				if resolved := defs.EquipmentSlot(item.ID()); resolved >= 0 {
					wornSlot = resolved
				}
			}
			if item.ID() > 0 && item.Amount() > 0 && wornSlot == req.emptySlot {
				return false
			}
		}
		return true
	}
	for _, item := range p.Equipment().Items() {
		if item.Amount() <= 0 {
			continue
		}
		if !req.hasGroup {
			for _, id := range req.anyOf {
				if item.ID() == id {
					return true
				}
			}
		} else if s.defs != nil {
			if def := s.defs.GetItem(item.ID()); def != nil && def.Params != nil {
				if group, ok := anyInt(def.Params[trailItemGroupParm]); ok && group == req.group {
					return true
				}
			}
		}
	}
	return false
}

func (s *state) emoteReady(p *game.Player, st *step) bool {
	if st.family != "emote" || distance(p.Location(), st.location) > emoteRadius {
		return false
	}
	for _, req := range st.equipment {
		if !s.wearing(p, req) {
			return len(st.equipment) > 0 && s.requirementWaived(p, "emote", 0)
		}
	}
	return true
}

func (s *state) emote(payload any) {
	p := payloadPlayer(payload)
	slot, ok := payloadInt(payload, "slot", "Slot")
	if p == nil || !ok {
		return
	}
	s.mu.Lock()
	active := s.uris[p]
	s.mu.Unlock()
	if active != nil {
		if pending := s.stillHeld(p, active.trail); pending != nil &&
			active.done < len(pending.step.emotes) && pending.step.emotes[active.done] == slot &&
			s.emoteReady(p, pending.step) {
			s.mu.Lock()
			active.done++
			s.mu.Unlock()
			return
		}
	}
	for _, tr := range s.startedTrails(p) {
		if tr.step.family != "emote" || len(tr.step.emotes) == 0 || tr.step.emotes[0] != slot || !s.emoteReady(p, tr.step) {
			continue
		}
		if tr.step.encounter != nil && !tr.state.Defeated && tr.state.Completed > 0 {
			if s.liveEncounter(p, tr) == nil {
				s.dismissUri(p)
				s.summon(p, tr)
			}
			return
		}
		s.spawnUri(p, tr)
		return
	}
}

func (s *state) spawnUri(p *game.Player, tr *trail) {
	s.dismissUri(p)
	spots := freeTiles(p)
	if len(spots) == 0 || tr.cat.uriNPC < 0 {
		return
	}
	npc := s.spawnNPC(tr.cat.uriNPC, spots[0], p)
	if npc != nil {
		s.mu.Lock()
		s.uris[p] = &uriState{npc: npc, trail: tr, done: 1}
		s.mu.Unlock()
	}
}

func (s *state) songPlayed(payload any) {
	p := payloadPlayer(payload)
	trackID, ok := payloadInt(payload, "trackId", "TrackID", "trackID")
	if p == nil || !ok {
		return
	}
	s.mu.Lock()
	s.playing[p] = trackID
	s.mu.Unlock()
}

func (s *state) hearSong(p *game.Player, npcID int, tr *trail) {
	s.mu.Lock()
	playing := s.playing[p]
	s.mu.Unlock()
	if playing != tr.step.midi {
		s.play(p, npcID, []spokenLine{{npc: "Select the song I asked you to play, and speak to me again.", isNPC: true}}, nil)
		return
	}
	s.play(p, npcID, []spokenLine{{npc: "Thank you, I love that song!", isNPC: true}}, func() {
		s.mu.Lock()
		still := s.playing[p]
		s.mu.Unlock()
		if still == tr.step.midi && distance(p.Location(), tr.step.location) <= musicRadius {
			s.advance(p, tr, "", "", true, true)
		}
	})
}

func (s *state) restoreCounts(p *game.Player) {
	snd := senderOf(p)
	if snd == nil || s.defs == nil {
		return
	}
	for _, t := range tiers {
		if id, ok, err := s.defs.GetVarbitId("collection_clues_" + t.name + "_completed"); err == nil && ok {
			snd.SendVarbit(id, intAttr(p, completedAttr(t)))
		}
	}
	if id, ok, err := s.defs.GetVarbitId("emote_uri_transform"); err == nil && ok {
		if intAttr(p, completedAttr(tierByName("hard"))) >= 300 {
			snd.SendVarbit(id, 1)
		}
	}
	if id, ok, err := s.defs.GetVarbitId("emote_explore"); err == nil && ok {
		v := 0
		if intAttr(p, completedAttr(tierByName("beginner"))) >= 600 {
			v = 1
		}
		snd.SendVarbit(id, v)
	}
}

func sharedCompleted(p *game.Player) int {
	total := 0
	for _, t := range tiers {
		total += intAttr(p, completedAttr(t))
	}
	return total
}

func (s *state) categoryCount(payload any) {
	p := payloadPlayer(payload)
	category, _ := payloadString(payload, "category", "Category")
	if p == nil {
		return
	}
	if category == "Shared Treasure Trail Rewards" {
		payloadSet(payload, sharedCompleted(p), "count", "Count")
		return
	}
	for _, t := range tiers {
		if category == t.label+" Treasure Trails" || category == t.label+" Treasure Trails (Rare)" {
			payloadSet(payload, intAttr(p, completedAttr(t)), "count", "Count")
			return
		}
	}
}

func (s *state) currentStep(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	last, _ := p.GetAttribute(lastReadAttr).(map[string]any)
	if last == nil {
		return
	}
	tierName, _ := last["tier"].(string)
	token, _ := last["token"].(string)
	for _, tr := range s.trails(p) {
		if tr.tier.name == tierName && tr.state.Token == token && tr.step.hasLocation {
			payloadSet(payload, map[string]any{"x": tr.step.location.X, "y": tr.step.location.Y, "z": tr.step.location.Z}, "location", "Location")
			payloadSet(payload, tr.step.target, "target", "Target")
			payloadSet(payload, tr.step.family, "family", "Family")
			return
		}
	}
}

func (s *state) leave(p *game.Player) {
	s.dismissUri(p)
	s.dismissEncounter(p)
	s.mu.Lock()
	delete(s.boards, p)
	delete(s.shown, p)
	delete(s.vesselPend, p)
	s.mu.Unlock()
}
