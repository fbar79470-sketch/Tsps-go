package treasuretrails

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Capacity.ClueCapacity.js + beginner/Capacity + Vessels
// (Arthur's vessel-drop toggle).

var warningVarbits = map[string]int{
	"beginner": 10693, "easy": 10694, "medium": 10695,
	"hard": 10723, "elite": 10724, "master": 10725,
}

func caseAttr(tierName, kind string) string {
	return "treasure-trails:" + tierName + "-" + kind + "-case"
}

const mimicCaseAttr = "treasure-trails:mimic-case"
const vesselDisabledAttr = "treasure-trails:vessel-drops-disabled"

// Form classification by item name (upstream FORM regex over
// the definition name). Without cache names, the transcribed
// generic ids classify directly; step clue items classify by
// catalogue membership.
var formRe = regexp.MustCompile(`^(Clue scroll|Scroll box|Clue bottle|Clue nest|Clue geode) \((beginner|easy|medium|hard|elite|master)\)$`)

type clueForm struct {
	form string
	tier string
}

func (s *state) classify(id int) *clueForm {
	for _, t := range tiers {
		switch id {
		case t.scrollID:
			return &clueForm{"Clue scroll", t.name}
		case t.boxID:
			return &clueForm{"Scroll box", t.name}
		}
	}
	if name := s.itemName(id); name != "" {
		if match := formRe.FindStringSubmatch(name); match != nil {
			return &clueForm{match[1], match[2]}
		}
		return nil
	}
	// No cache: catalogue step items are clue scrolls.
	if t := s.tierOfItem(id); t != nil {
		if cat := s.data(t); cat != nil && cat.byItem[id].itemID == id {
			return &clueForm{"Clue scroll", t.name}
		}
	}
	return nil
}

func containersOf(p *game.Player) [][]game.Item {
	out := [][]game.Item{p.Inventory().Items()}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil {
			out = append(out, bank.Items())
		}
	}
	return out
}

type scrollBoxRequest struct {
	unlocked bool
	capacity *int
}

func (s *state) boxes(p *game.Player) scrollBoxRequest {
	query := map[string]any{"player": p, "key": "x_marks_the_spot"}
	s.emitEvent("quest:is-complete", query)
	complete, _ := query["complete"].(bool)
	req := map[string]any{"player": p, "unlocked": complete}
	s.emitEvent("treasure-trails:scroll-boxes", req)
	out := scrollBoxRequest{}
	out.unlocked, _ = req["unlocked"].(bool)
	if n, ok := anyInt(req["capacity"]); ok {
		out.capacity = &n
	}
	return out
}

func (s *state) capacity(p *game.Player, tierName string) (int, bool) {
	if tierByName(tierName) == nil {
		return 0, false
	}
	box := s.boxes(p)
	if !box.unlocked {
		return 1, true
	}
	if box.capacity != nil && *box.capacity >= 1 {
		return *box.capacity, true
	}
	n := 2
	for _, key := range []string{caseAttr(tierName, "minor"), caseAttr(tierName, "major"), mimicCaseAttr} {
		if boolAttr(p, key) {
			n++
		}
	}
	return n, true
}

func (s *state) countClues(p *game.Player, tierName string) int {
	total := 0
	for _, items := range containersOf(p) {
		for _, item := range items {
			if form := s.classify(item.ID()); form != nil && form.tier == tierName && item.Amount() > 0 {
				total += item.Amount()
			}
		}
	}
	return total
}

func (s *state) queryCapacity(payload any) {
	p := payloadPlayer(payload)
	tierName, _ := payloadString(payload, "tier", "Tier")
	tierName = strings.ToLower(tierName)
	if p == nil {
		return
	}
	if capacity, ok := s.capacity(p, tierName); ok {
		payloadSet(payload, capacity, "capacity", "Capacity")
	}
}

func (s *state) canReceive(payload any) {
	p := payloadPlayer(payload)
	tierName, _ := payloadString(payload, "tier", "Tier")
	tierName = strings.ToLower(tierName)
	if p == nil || tierByName(tierName) == nil {
		return
	}
	capacity, _ := s.capacity(p, tierName)
	allowed := (tierName == "beginner" || s.members) && s.countClues(p, tierName) < capacity
	payloadSet(payload, allowed, "allowed", "Allowed")
}

func (s *state) clueItem(payload any) {
	p := payloadPlayer(payload)
	itemID, ok := payloadInt(payload, "itemId", "ItemID")
	if p == nil || !ok {
		return
	}
	form := s.classify(itemID)
	if form == nil {
		return
	}
	box := s.boxes(p).unlocked
	payloadSet(payload, box, "box", "Box")
	if box {
		payloadSet(payload, tierByName(form.tier).boxID, "itemId", "ItemID")
	}
}

func (s *state) ownsActiveClue(p *game.Player, tierName string) bool {
	for _, items := range containersOf(p) {
		for _, item := range items {
			if form := s.classify(item.ID()); form != nil && form.tier == tierName &&
				form.form == "Clue scroll" && item.Amount() > 0 {
				return true
			}
		}
	}
	storage := map[string]any{"player": p}
	s.emitEvent("gravestones:state", storage)
	if grave, ok := storage["grave"].(map[string]any); ok {
		if items, ok := grave["items"].([]any); ok {
			for _, entry := range items {
				id, _ := payloadInt(entry, "id", "itemId", "ItemID")
				amount, _ := payloadInt(entry, "amount", "Amount")
				if form := s.classify(id); form != nil && form.tier == tierName && form.form == "Clue scroll" && amount > 0 {
					return true
				}
			}
		}
	}
	if office, ok := storage["office"].([]any); ok {
		for _, entry := range office {
			id, _ := payloadInt(entry, "id", "itemId", "ItemID")
			amount, _ := payloadInt(entry, "amount", "Amount")
			if form := s.classify(id); form != nil && form.tier == tierName && form.form == "Clue scroll" && amount > 0 {
				return true
			}
		}
	}
	retrieval := map[string]any{"player": p, "items": []any{}}
	s.emitEvent("item-retrieval:items", retrieval)
	if items, ok := retrieval["items"].([]any); ok {
		for _, entry := range items {
			id, _ := payloadInt(entry, "itemId", "ItemID", "id")
			amount, _ := payloadInt(entry, "amount", "Amount")
			if form := s.classify(id); form != nil && form.tier == tierName && form.form == "Clue scroll" && amount > 0 {
				return true
			}
		}
	}
	return false
}

func (s *state) prepareTake(payload any) {
	allow, answered := payloadBool(payload, "allow", "Allow")
	if !answered || !allow {
		return
	}
	p := payloadPlayer(payload)
	itemID, ok := payloadInt(payload, "itemId", "ItemID")
	if p == nil || !ok {
		return
	}
	form := s.classify(itemID)
	if form == nil {
		return
	}
	if form.tier != "beginner" && !s.members {
		payloadSet(payload, false, "allow", "Allow")
		return
	}
	if form.form == "Clue scroll" && s.ownsActiveClue(p, form.tier) {
		payloadSet(payload, false, "allow", "Allow")
		p.SendMessage("You already have a clue scroll of this tier.")
		return
	}
	capacity, _ := s.capacity(p, form.tier)
	room := capacity - s.countClues(p, form.tier)
	if room < 1 {
		payloadSet(payload, false, "allow", "Allow")
		if form.form == "Scroll box" {
			p.SendMessage("You can't take any more of that tier of scroll box.")
		} else {
			p.SendMessage("You already have a clue scroll of this tier.")
		}
		return
	}
	amount, _ := payloadInt(payload, "amount", "Amount")
	if amount > room {
		amount = room
	}
	if form.form == "Clue scroll" && amount > 1 {
		amount = 1
	}
	payloadSet(payload, amount, "amount", "Amount")
	if form.form == "Scroll box" {
		if groundAmount, ok := payloadInt(payload, "groundAmount", "GroundAmount"); ok {
			discard, _ := payloadInt(payload, "discard", "Discard")
			if excess := groundAmount - room; excess > discard {
				payloadSet(payload, excess, "discard", "Discard")
			}
		}
	}
}

func (s *state) taken(payload any) {
	itemID, ok := payloadInt(payload, "itemId", "ItemID")
	discarded, _ := payloadInt(payload, "discarded", "Discarded")
	p := payloadPlayer(payload)
	if !ok || p == nil || discarded <= 0 {
		return
	}
	if form := s.classify(itemID); form == nil || form.form != "Scroll box" {
		return
	}
	if discarded == 1 {
		p.SendMessage("One of your scroll boxes was destroyed as you have too many of that tier.")
	} else {
		p.SendMessage("Some of your scroll boxes were destroyed as you have too many of that tier.")
	}
}

func (s *state) warnMissedClue(p *game.Player, tierName string, box bool) {
	snd := senderOf(p)
	if snd == nil || snd.GetVarbit(warningVarbits[tierName]) != 1 {
		return
	}
	article := "a"
	if tierName == "easy" || tierName == "elite" {
		article = "an"
	}
	what := "clue scroll"
	if box {
		what = "scroll box"
	}
	p.SendMessage(fmt.Sprintf("You have a sneaking suspicion that you would have received %s %s %s.", article, tierName, what))
}

func (s *state) missedClue(payload any) {
	p := payloadPlayer(payload)
	tierName, _ := payloadString(payload, "tier", "Tier")
	tierName = strings.ToLower(tierName)
	if p == nil || tierByName(tierName) == nil {
		return
	}
	if tierName != "beginner" && !s.members {
		return
	}
	s.warnMissedClue(p, tierName, s.boxes(p).unlocked)
}

// filterDrops answers npc-drops:roll. The Go payload's player
// is the Killer; upstream's is player.
func (s *state) filterDrops(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	drops, setDrops, ok := payloadDrops(payload)
	if !ok {
		return
	}
	unlocked := s.boxes(p).unlocked
	remaining := map[string]int{}
	for _, t := range tiers {
		capacity, _ := s.capacity(p, t.name)
		room := capacity - s.countClues(p, t.name)
		if room < 0 {
			room = 0
		}
		remaining[t.name] = room
	}
	warned := map[string]bool{}
	var out []dropEntry
	for _, d := range drops {
		form := s.classify(d.ItemID)
		if form == nil {
			out = append(out, d)
			continue
		}
		if form.tier != "beginner" && !s.members {
			continue
		}
		room := remaining[form.tier]
		if room < 1 {
			if !warned[form.tier] {
				s.warnMissedClue(p, form.tier, unlocked)
			}
			warned[form.tier] = true
			continue
		}
		if d.Amount > room {
			d.Amount = room
		}
		remaining[form.tier] = room - d.Amount
		if form.form == "Clue scroll" || form.form == "Scroll box" {
			if unlocked {
				d.ItemID = tierByName(form.tier).boxID
			} else {
				d.ItemID = tierByName(form.tier).scrollID
			}
		}
		out = append(out, d)
	}
	setDrops(out)
}

func clickedItem(p *game.Player, slot int) (game.Item, bool) {
	items := p.Inventory().Items()
	if slot < 0 || slot >= len(items) || items[slot].Amount() <= 0 {
		return game.Item{}, false
	}
	return items[slot], true
}

func (s *state) openBox(e *plugins.PluginItemActionEvent) bool {
	item, ok := clickedItem(e.Player, e.Slot)
	if !ok {
		return false
	}
	form := s.classify(item.ID())
	if form == nil || form.form != "Scroll box" {
		return false
	}
	if form.tier != "beginner" && !s.members {
		return true
	}
	if s.ownsActiveClue(e.Player, form.tier) {
		e.Player.SendMessage("The clue box refuses to open - you already have a clue.")
		return true
	}
	if item.Amount() > 1 && e.Player.Inventory().IsFull() {
		e.Player.SendMessage("You need an inventory space to open the scroll box.")
		return true
	}
	clue := tierByName(form.tier).scrollID
	e.Player.Inventory().DeleteAtSlot(e.Slot, 1, false)
	e.Player.Inventory().Adds(clue, 1)
	itemBox(e.Player, clue, "You open the clue box and find a clue scroll inside!")
	return true
}

// openVessel handles treasure-trails:open-vessel and the direct
// Clue bottle Open action.
func (s *state) openVessel(p *game.Player, slot, itemID int) bool {
	item, ok := clickedItem(p, slot)
	if !ok || item.ID() != itemID {
		return false
	}
	form := s.classify(item.ID())
	if form == nil || (form.form != "Clue nest" && form.form != "Clue geode" && form.form != "Clue bottle") {
		return false
	}
	if form.tier != "beginner" && !s.members {
		return true
	}
	box := s.boxes(p).unlocked
	if !box && s.ownsActiveClue(p, form.tier) {
		if form.form == "Clue nest" {
			p.SendMessage("The nest refuses to give up its prize - you already have a clue.")
		} else {
			p.SendMessage("You already have a clue of that tier.")
		}
		return true
	}
	reward := tierByName(form.tier).scrollID
	if box {
		reward = tierByName(form.tier).boxID
	}
	rewards := []int{reward}
	if form.form == "Clue nest" && s.members {
		rewards = append(rewards, birdNestID)
	}
	slotsNeeded := 0
	for _, id := range rewards {
		stackable := false
		if defs := p.ItemDefinitions(); defs != nil {
			stackable = defs.IsStackable(id)
		}
		matching := false
		if stackable {
			for _, entry := range p.Inventory().Items() {
				if entry.ID() == id && entry.Meta() == nil {
					matching = true
				}
			}
		}
		if !matching {
			slotsNeeded++
		} else if p.Inventory().GetAddableAmount(game.NewItem(id, 1)) < 1 {
			p.Inventory().Full()
			return true
		}
	}
	free := p.Inventory().GetFreeSlots()
	if item.Amount() == 1 {
		free++
	}
	if free < slotsNeeded {
		p.Inventory().Full()
		return true
	}
	if current, ok := clickedItem(p, slot); !ok || current.ID() != item.ID() {
		return true
	}
	p.Inventory().DeleteAtSlot(slot, 1, false)
	for _, id := range rewards {
		p.Inventory().Adds(id, 1)
	}
	return true
}

func (s *state) openVesselEvent(payload any) {
	p := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "itemId", "ItemID")
	slot, _ := payloadInt(payload, "slot", "Slot")
	if p == nil {
		return
	}
	if form := s.classify(itemID); form != nil &&
		(form.form == "Clue nest" || form.form == "Clue geode" || form.form == "Clue bottle") {
		payloadSet(payload, true, "handled", "Handled")
	}
	if s.openVessel(p, slot, itemID) {
		payloadSet(payload, true, "handled", "Handled")
	}
}

func (s *state) openBottle(e *plugins.PluginItemActionEvent) bool {
	return s.openVessel(e.Player, e.Slot, e.ItemID)
}

type caseEntry struct {
	tierName  string // "" for mimic
	attribute string
	varbit    string
}

func caseEntries() map[int]caseEntry {
	out := map[int]caseEntry{}
	for _, t := range tiers {
		out[t.caseMinorID] = caseEntry{t.name, caseAttr(t.name, "minor"), "scroll_case_" + t.name + "_minor"}
		out[t.caseMajorID] = caseEntry{t.name, caseAttr(t.name, "major"), "scroll_case_" + t.name + "_major"}
	}
	out[mimicCaseID] = caseEntry{"", mimicCaseAttr, "scroll_case_mimic"}
	return out
}

func (s *state) caseEligible(p *game.Player, itemID int) (bool, bool) {
	entry, ok := caseEntries()[itemID]
	if !ok {
		return false, false
	}
	if boolAttr(p, entry.attribute) {
		return false, true
	}
	for _, items := range containersOf(p) {
		for _, item := range items {
			if item.ID() == itemID && item.Amount() > 0 {
				return false, true
			}
		}
	}
	return true, true
}

func (s *state) caseEligibleEvent(payload any) {
	p := payloadPlayer(payload)
	itemID, ok := payloadInt(payload, "itemId", "ItemID")
	if p == nil || !ok {
		return
	}
	if eligible, known := s.caseEligible(p, itemID); known {
		payloadSet(payload, eligible, "eligible", "Eligible")
	}
}

// milestoneRewards answers treasure-trails:milestone-rewards
// for every tier (beginner cases included; upstream splits
// beginner into its own unit with the same outcome).
func (s *state) milestoneRewards(payload any) {
	req, ok := payload.(*milestoneRequest)
	if !ok || req == nil || req.Handled || req.Player == nil {
		return
	}
	for _, milestone := range req.Milestones {
		if milestone.ItemID == 0 || req.Completed < milestone.Completed {
			continue
		}
		if eligible, known := s.caseEligible(req.Player, milestone.ItemID); known && eligible {
			req.Drops = append(req.Drops, drop{itemID: milestone.ItemID, amount: 1})
		}
	}
	req.Handled = true
}

func (s *state) syncCases(p *game.Player) {
	snd := senderOf(p)
	if snd == nil || s.defs == nil {
		return
	}
	for _, entry := range caseEntries() {
		if id, ok, err := s.defs.GetVarbitId(entry.varbit); err == nil && ok {
			v := 0
			if boolAttr(p, entry.attribute) {
				v = 1
			}
			snd.SendVarbit(id, v)
		}
	}
}

func (s *state) openCase(e *plugins.PluginItemActionEvent) bool {
	item, ok := clickedItem(e.Player, e.Slot)
	if !ok {
		return false
	}
	entry, known := caseEntries()[item.ID()]
	if !known {
		return false
	}
	if entry.tierName != "" && entry.tierName != "beginner" && !s.members {
		return true
	}
	if boolAttr(e.Player, entry.attribute) {
		if entry.tierName == "beginner" {
			e.Player.SendMessage("You have already increased your beginner clue capacity with this scroll case.")
		} else {
			e.Player.SendMessage("You have already increased your clue capacity with this scroll case.")
		}
		return true
	}
	e.Player.Inventory().DeleteAtSlot(e.Slot, 1, false)
	e.Player.SetAttribute(entry.attribute, true)
	s.syncCases(e.Player)
	s.emitEvent("persistence:save", map[string]any{"player": e.Player, "reason": "scroll-case"})
	if entry.tierName == "" {
		e.Player.SendMessage("You have increased the capacity for all of your clue scrolls by one!")
	} else {
		capacity, _ := s.capacity(e.Player, entry.tierName)
		e.Player.SendMessage(fmt.Sprintf("You can now hold %d %s clues.", capacity, entry.tierName))
	}
	return true
}

// ---- Vessels: Arthur's toggle ----

const arthurNPCID = 16811 // ARTHUR_2

func (s *state) vesselCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e.NpcID != arthurNPCID || !e.HasStepID {
		return nil
	}
	disabled := boolAttr(e.Player, vesselDisabledAttr)
	switch e.StepID {
	case "4LpQvD":
		return plugins.BoolPtr(!disabled)
	case "6VYtZ4":
		return plugins.BoolPtr(disabled)
	}
	return nil
}

func (s *state) vesselConditionChosen(payload any) {
	p := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "npcId", "NpcID")
	stepID, _ := payloadString(payload, "stepId", "StepID")
	if p == nil || npcID != arthurNPCID {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stepID == "4LpQvD" || stepID == "6VYtZ4" {
		s.vesselPend[p] = stepID
	} else {
		delete(s.vesselPend, p)
	}
}

func (s *state) vesselConfirmChoice(payload any) {
	p := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "npcId", "NpcID")
	option, _ := payloadString(payload, "option", "Option")
	if p == nil || npcID != arthurNPCID {
		return
	}
	s.mu.Lock()
	condition := s.vesselPend[p]
	delete(s.vesselPend, p)
	s.mu.Unlock()
	disabled := boolAttr(p, vesselDisabledAttr)
	if condition == "4LpQvD" && option == "Yes please, I want to stop receiving vesseled containers." && !disabled {
		p.SetAttribute(vesselDisabledAttr, true)
	} else if condition == "6VYtZ4" && option == "Yes please, I want to start receiving vesseled containers" && disabled {
		p.SetAttribute(vesselDisabledAttr, false)
	}
}

func (s *state) vesselClearOnStart(payload any) {
	p := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "npcId", "NpcID")
	if p != nil && npcID == arthurNPCID {
		s.mu.Lock()
		delete(s.vesselPend, p)
		s.mu.Unlock()
	}
}

func (s *state) vesselChance(payload any) {
	p := payloadPlayer(payload)
	if p != nil && boolAttr(p, vesselDisabledAttr) {
		payloadSet(payload, false, "allowed", "Allowed")
	}
}
