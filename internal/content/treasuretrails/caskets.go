package treasuretrails

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Caskets.TreasureTrails.js + beginner/Rewards + Rolls.
// Reward tables embedded verbatim (hashes in package doc).

//go:embed data/clue-caskets.json
var clueCasketsJSON []byte

//go:embed data/reward-caskets.json
var rewardCasketsJSON []byte

type rewardItem struct {
	ItemID   int    `json:"item_id"`
	Quantity [2]int `json:"quantity"`
	Noted    bool   `json:"noted"`
	Name     string `json:"name"`
	Section  string `json:"section"`
}

type rewardEntry struct {
	rewardItem
	Weight int          `json:"weight"`
	Items  []rewardItem `json:"items"`
	Unique bool         `json:"unique"`
}

type rewardMilestone struct {
	Completed int    `json:"completed"`
	ItemID    int    `json:"item_id"`
	Name      string `json:"name"`
	Emote     string `json:"emote"`
}

type rewardTable struct {
	CasketItemID int               `json:"casket_item_id"`
	Rolls        [2]int            `json:"rolls"`
	OutOf        int64             `json:"out_of"`
	Entries      []rewardEntry     `json:"entries"`
	Tertiary     []tertiaryEntry   `json:"tertiary"`
	Milestones   []rewardMilestone `json:"milestones"`
	MimicChance  string            `json:"mimic_chance"`
	Restrictions *struct {
		UniqueMinAccountAgeSeconds int64 `json:"unique_minimum_account_age_seconds"`
	} `json:"restrictions"`
}

type tertiaryEntry struct {
	rewardItem
	Probability string `json:"probability"`
}

var rewardTables = loadRewardTables()

func loadRewardTables() map[string]*rewardTable {
	tables := map[string]*rewardTable{}
	var clue struct {
		Tables map[string]*rewardTable `json:"tables"`
	}
	if err := json.Unmarshal(clueCasketsJSON, &clue); err == nil {
		for name, table := range clue.Tables {
			tables[name] = table
		}
	}
	var beginner map[string]json.RawMessage
	if err := json.Unmarshal(rewardCasketsJSON, &beginner); err == nil {
		if raw, ok := beginner["beginner"]; ok {
			var table rewardTable
			if err := json.Unmarshal(raw, &table); err == nil {
				tables["beginner"] = &table
			}
		}
	}
	return tables
}

type drop struct {
	itemID   int
	amount   int
	noted    bool
	creditID int
	stack    bool
}

func (s *state) between(min, max int) int {
	if max <= min {
		return min
	}
	return min + s.pickIndex(max-min+1)
}

var entranaExcluded = regexp.MustCompile(`(?i)weapon|armour|uniques`)
var entranaKept = regexp.MustCompile(`(?i)shared`)

func onEntrana(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 2800 && loc.X <= 2879 && loc.Y >= 3320 && loc.Y <= 3391
}

// uniqueMultiplier: drops:chance rules boost unique-section
// rows whose name matches (Rolls.uniqueMultiplier).
type chanceRule struct {
	pattern    *regexp.Regexp
	multiplier float64
}

var uniquesSection = regexp.MustCompile(`(?i)clue uniques$|^mega.?rare table`)

func (s *state) uniqueMultiplier(p *game.Player) func(rewardEntry) float64 {
	if p == nil {
		return func(rewardEntry) float64 { return 1 }
	}
	req := map[string]any{"player": p, "source": "treasure-trails-casket", "rules": []any{}}
	s.emitEvent("drops:chance", req)
	var rules []chanceRule
	if raw, ok := req["rules"].([]any); ok {
		for _, entry := range raw {
			patternText, _ := payloadString(entry, "pattern", "Pattern")
			multiplier := 1.0
			if f, ok := payloadField(entry, "multiplier", "Multiplier"); ok {
				if v, isFloat := f.Interface().(float64); isFloat {
					multiplier = v
				}
			}
			if m, isMap := entry.(map[string]any); isMap {
				if v, isFloat := m["multiplier"].(float64); isFloat {
					multiplier = v
				}
			}
			if patternText == "" {
				continue
			}
			if compiled, err := regexp.Compile(patternText); err == nil {
				rules = append(rules, chanceRule{compiled, multiplier})
			}
		}
	}
	if len(rules) == 0 {
		return func(rewardEntry) float64 { return 1 }
	}
	return func(entry rewardEntry) float64 {
		if !uniquesSection.MatchString(entry.Section) {
			return 1
		}
		boost := 1.0
		for _, rule := range rules {
			if rule.pattern.MatchString(entry.Name) {
				boost *= rule.multiplier
			}
		}
		return boost
	}
}

func (s *state) rollTable(table *rewardTable, count int, multiplier func(rewardEntry) float64) ([]drop, error) {
	if table == nil || table.OutOf < 1 || len(table.Entries) == 0 {
		return nil, fmt.Errorf("invalid casket reward table")
	}
	if count < 0 || count > table.Rolls[1] {
		return nil, fmt.Errorf("invalid casket roll count")
	}
	var total int64
	for _, entry := range table.Entries {
		if entry.Weight < 1 {
			return nil, fmt.Errorf("invalid casket reward entry")
		}
		total += int64(entry.Weight)
	}
	if total != table.OutOf {
		return nil, fmt.Errorf("incomplete casket reward probability pool")
	}
	weights := make([]float64, len(table.Entries))
	pool := float64(total)
	for i, entry := range table.Entries {
		factor := multiplier(entry)
		weight := float64(entry.Weight)
		if factor > 1 {
			weight *= factor
		}
		pool += weight - float64(entry.Weight)
		weights[i] = weight
	}
	var drops []drop
	for i := 0; i < count; i++ {
		hit := s.rand() * pool
		var chosen *rewardEntry
		for j := range table.Entries {
			hit -= weights[j]
			if hit < 0 {
				chosen = &table.Entries[j]
				break
			}
		}
		if chosen == nil {
			return nil, fmt.Errorf("invalid casket reward selection")
		}
		items := chosen.Items
		if len(items) == 0 {
			items = []rewardItem{chosen.rewardItem}
		}
		for _, item := range items {
			drops = append(drops, drop{itemID: item.ItemID,
				amount: s.between(item.Quantity[0], item.Quantity[1]), noted: item.Noted})
		}
	}
	return drops, nil
}

func probability(text string) (float64, bool) {
	parts := strings.Split(text, "/")
	if len(parts) != 2 {
		return 0, false
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den <= 0 {
		return 0, false
	}
	return num / den, true
}

func (s *state) rollCasketTier(p *game.Player, t *tier, entrana bool, rolls int) ([]drop, error) {
	table := rewardTables[t.name]
	if table == nil {
		return nil, fmt.Errorf("no %s reward table", t.name)
	}
	use := table
	if entrana {
		filtered := *table
		filtered.Entries = nil
		filtered.OutOf = 0
		for _, entry := range table.Entries {
			if !entranaExcluded.MatchString(entry.Section) || entranaKept.MatchString(entry.Section) {
				filtered.Entries = append(filtered.Entries, entry)
				filtered.OutOf += int64(entry.Weight)
			}
		}
		use = &filtered
	}
	drops, err := s.rollTable(use, rolls, s.uniqueMultiplier(p))
	if err != nil {
		return nil, err
	}
	for _, tertiary := range table.Tertiary {
		if chance, ok := probability(tertiary.Probability); ok && s.rand() < chance {
			drops = append(drops, drop{itemID: tertiary.ItemID,
				amount: s.between(tertiary.Quantity[0], tertiary.Quantity[1]), noted: tertiary.Noted})
		}
	}
	return drops, nil
}

func (s *state) uniqueEligible(p *game.Player, table *rewardTable) bool {
	if table.Restrictions == nil {
		return true
	}
	created := p.CreationDateMillis
	now := time.Now().UnixMilli()
	return created > 0 && created <= now &&
		now-created >= table.Restrictions.UniqueMinAccountAgeSeconds*1000
}

func (s *state) rollBeginner(p *game.Player, rolls int) []drop {
	table := rewardTables["beginner"]
	eligible := s.uniqueEligible(p, table)
	var entries []rewardEntry
	var total int64
	for _, entry := range table.Entries {
		if eligible || !entry.Unique {
			entries = append(entries, entry)
			total += int64(entry.Weight)
		}
	}
	var drops []drop
	for i := 0; i < rolls; i++ {
		hit := s.rand() * float64(total)
		for _, entry := range entries {
			hit -= float64(entry.Weight)
			if hit < 0 {
				drops = append(drops, drop{itemID: entry.ItemID,
					amount: s.between(entry.Quantity[0], entry.Quantity[1]), noted: entry.Noted})
				break
			}
		}
	}
	return drops
}

// owns: carried, worn, banked (not search tab) or pending.
func (s *state) owns(p *game.Player, itemID int) bool {
	containers := [][]game.Item{p.Inventory().Items(), p.Equipment().Items()}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil {
			containers = append(containers, bank.Items())
		}
	}
	for _, items := range containers {
		for _, item := range items {
			if item.ID() == itemID && item.Amount() > 0 {
				return true
			}
		}
	}
	for _, pending := range pendingRewards(p) {
		if pending.ID == itemID {
			return true
		}
	}
	return false
}

func (s *state) itemMilestones(p *game.Player, t *tier, completed int) []drop {
	table := rewardTables[t.name]
	if table == nil {
		return nil
	}
	var out []drop
	for _, milestone := range table.Milestones {
		if milestone.ItemID == 0 {
			continue
		}
		if milestone.Completed != completed && !(milestone.Completed < completed && !s.owns(p, milestone.ItemID)) {
			continue
		}
		req := map[string]any{"player": p, "itemId": milestone.ItemID}
		s.emitEvent("treasure-trails:case-eligible", req)
		if _, answered := req["eligible"]; answered {
			continue
		}
		out = append(out, drop{itemID: milestone.ItemID, amount: 1})
	}
	return out
}

var clueScrollNameRe = regexp.MustCompile(`^Clue scroll \((\w+)\)$`)

func (s *state) clueRewards(p *game.Player, drops []drop) []drop {
	var out []drop
	for _, d := range drops {
		match := clueScrollNameRe.FindStringSubmatch(s.itemName(d.itemID))
		if match == nil {
			out = append(out, d)
			continue
		}
		receive := map[string]any{"player": p, "tier": match[1]}
		s.emitEvent("treasure-trails:can-receive", receive)
		if allowed, answered := receive["allowed"].(bool); answered && !allowed {
			continue
		}
		clue := map[string]any{"player": p, "itemId": d.itemID, "box": false}
		s.emitEvent("treasure-trails:clue-item", clue)
		if id, ok := anyInt(clue["itemId"]); ok {
			d.itemID = id
		}
		out = append(out, d)
	}
	return out
}

type noteIDSource interface{ NoteID(id int) int }
type geValueSource interface{ ItemGrandExchangeValue(id int) int }

func (s *state) prepareDrops(p *game.Player, drops []drop) ([]drop, error) {
	if len(drops) == 0 {
		return nil, fmt.Errorf("missing rewards")
	}
	defs := p.ItemDefinitions()
	for i := range drops {
		d := &drops[i]
		if d.itemID <= 0 || d.amount < 1 {
			return nil, fmt.Errorf("invalid reward")
		}
		if s.defs != nil && s.defs.GetItem(d.itemID) == nil {
			return nil, fmt.Errorf("missing reward %d", d.itemID)
		}
		d.creditID = d.itemID
		if d.noted {
			noteID := -1
			if src, ok := defs.(noteIDSource); ok && defs != nil {
				noteID = src.NoteID(d.itemID)
			}
			if noteID <= 0 {
				return nil, fmt.Errorf("missing credited reward %d", d.itemID)
			}
			d.creditID = noteID
		}
		if defs != nil {
			d.stack = defs.IsStackable(d.creditID)
		}
	}
	return drops, nil
}

func (s *state) worth(p *game.Player, drops []drop) int {
	total := 0
	if src, ok := p.ItemDefinitions().(geValueSource); ok && p.ItemDefinitions() != nil {
		for _, d := range drops {
			total += d.amount * src.ItemGrandExchangeValue(d.itemID)
		}
	}
	return total
}

func formatCoins(n int) string {
	text := strconv.Itoa(n)
	var out []byte
	for i, c := range []byte(text) {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}

// give credits drops (or queues them for the reward screen)
// and returns display slots.
func (s *state) give(p *game.Player, drops []drop, deferDelivery bool) []protocol.ItemSlot {
	if deferDelivery {
		queuePending(p, drops)
	}
	credited := map[int]int{}
	var order []int
	for _, d := range drops {
		if !deferDelivery {
			if d.stack {
				forceAdd(p, game.NewItem(d.creditID, d.amount))
			} else {
				for i := 0; i < d.amount; i++ {
					forceAdd(p, game.NewItem(d.creditID, 1))
				}
			}
		}
		if _, seen := credited[d.creditID]; !seen {
			order = append(order, d.creditID)
		}
		credited[d.creditID] += d.amount
		s.emitEvent("collection-log:obtain", map[string]any{
			"player": p, "itemId": d.itemID, "amount": d.amount})
	}
	p.Inventory().RefreshItems()
	slots := make([]protocol.ItemSlot, len(order))
	for i, id := range order {
		slots[i] = protocol.ItemSlot{Slot: i, ItemID: id, Quantity: credited[id]}
	}
	return slots
}

func (s *state) splitPets(drops []drop) (pets, rest []drop) {
	req := map[string]any{}
	s.emitEvent("pets:definitions", req)
	petItems := map[int]bool{}
	if raw, ok := req["pets"].([]any); ok {
		for _, entry := range raw {
			if id, ok := payloadInt(entry, "itemId", "ItemID"); ok {
				petItems[id] = true
			}
		}
	}
	for _, d := range drops {
		if petItems[d.itemID] {
			pets = append(pets, d)
		} else {
			rest = append(rest, d)
		}
	}
	return pets, rest
}

func (s *state) awardPets(p *game.Player, pets []drop) {
	for _, pet := range pets {
		s.emitEvent("pets:award", map[string]any{"player": p, "itemId": pet.itemID,
			"source": "treasure-trails:casket", "awarded": false})
	}
}

func (s *state) milestoneDrops(p *game.Player, t *tier, count int) ([]drop, error) {
	table := rewardTables[t.name]
	var milestones []rewardMilestone
	if table != nil {
		milestones = table.Milestones
	}
	req := &milestoneRequest{Player: p, Tier: t.name, Completed: count, Milestones: milestones}
	s.emitEvent("treasure-trails:milestone-rewards", req)
	if !req.Handled || req.Error != nil {
		return nil, fmt.Errorf("milestone service unavailable")
	}
	drops := append(req.Drops, s.itemMilestones(p, t, count)...)
	if len(drops) == 0 {
		return nil, nil
	}
	return s.prepareDrops(p, s.clueRewards(p, drops))
}

type milestoneRequest struct {
	Player     *game.Player
	Tier       string
	Completed  int
	Milestones []rewardMilestone
	Drops      []drop
	Handled    bool
	Error      error
}

func (s *state) showRewardScreen(p *game.Player, rewardIface int, slots []protocol.ItemSlot) {
	snd := senderOf(p)
	if snd == nil || rewardIface < 0 {
		return
	}
	snd.SendInterface(rewardIface)
	capacity := len(slots)
	if capacity < 3 {
		capacity = 3
	}
	snd.SendInventory(141, capacity, slots)
	snd.SendClientScript(1065, game.ClientScriptInt((rewardIface<<16)|3))
}

func (s *state) openCasket(e *plugins.PluginItemActionEvent, t *tier) bool {
	p := e.Player
	items := p.Inventory().Items()
	if e.Slot < 0 || e.Slot >= len(items) {
		return false
	}
	item := items[e.Slot]
	if item.ID() != t.casketID || item.Amount() < 1 {
		return false
	}
	openingAttr := "treasure-trails:opening-casket"
	if t.name == "beginner" {
		openingAttr = "treasure-trails:opening-beginner"
	}
	if boolAttr(p, openingAttr) {
		return true
	}
	if t.name == "beginner" && onEntrana(p) {
		p.SendMessage("You cannot open this on Entrana, the monks are watching you too closely.")
		return true
	}
	p.SetAttribute(openingAttr, true)
	defer p.SetAttribute(openingAttr, false)

	table := rewardTables[t.name]
	if table == nil {
		p.SendMessage("You can't open this casket right now.")
		return true
	}
	completed := intAttr(p, completedAttr(t))
	count := completed + 1
	rolls := s.between(table.Rolls[0], table.Rolls[1])
	rollsReq := map[string]any{"player": p, "tier": t.name, "rolls": rolls,
		"minimum": table.Rolls[0], "maximum": table.Rolls[1]}
	s.emitEvent("treasure-trails:casket-rolls", rollsReq)
	if n, ok := anyInt(rollsReq["rolls"]); ok {
		if n < table.Rolls[0] {
			n = table.Rolls[0]
		}
		if n > table.Rolls[1] {
			n = table.Rolls[1]
		}
		rolls = n
	}

	// Mimic roll (elite/master): unanswered in Go today.
	var mimicItem *game.Item
	if chance, ok := probability(table.MimicChance); ok {
		req := map[string]any{"player": p, "tier": t.name, "rolls": rolls,
			"rolled": s.rand() < chance, "opened": count}
		s.emitEvent("treasure-trails:mimic-casket", req)
		if raw, present := req["item"]; present && raw != nil {
			if mimic, isItem := raw.(game.Item); isItem {
				mimicItem = &mimic
			}
		}
	}

	var drops, pets []drop
	var err error
	if mimicItem != nil {
		drops, err = s.milestoneDrops(p, t, count)
	} else {
		var rolled []drop
		if t.name == "beginner" {
			rolled = s.rollBeginner(p, rolls)
		} else {
			rolled, err = s.rollCasketTier(p, t, onEntrana(p), rolls)
		}
		if err == nil {
			req := &milestoneRequest{Player: p, Tier: t.name, Completed: count,
				Milestones: table.Milestones, Drops: rolled}
			s.emitEvent("treasure-trails:milestone-rewards", req)
			if !req.Handled || req.Error != nil {
				err = fmt.Errorf("milestone service unavailable")
			} else {
				all := req.Drops
				if t.name != "beginner" {
					all = append(all, s.itemMilestones(p, t, count)...)
					all = s.clueRewards(p, all)
				}
				drops, err = s.prepareDrops(p, all)
				if err == nil && t.name != "beginner" {
					pets, drops = s.splitPets(drops)
				}
			}
		}
	}
	if err != nil {
		p.SendMessage("You can't open this casket right now.")
		return true
	}
	// The clicked stack may have moved during preparation.
	items = p.Inventory().Items()
	if e.Slot >= len(items) || items[e.Slot].ID() != t.casketID || items[e.Slot].Amount() < 1 {
		return true
	}
	if mimicItem != nil {
		if items[e.Slot].Amount() == 1 {
			p.Inventory().SetItem(e.Slot, *mimicItem)
		} else {
			p.Inventory().DeleteAtSlot(e.Slot, 1, false)
			forceAdd(p, *mimicItem)
		}
		p.SetAttribute(completedAttr(t), count)
		s.give(p, drops, false)
		s.restoreCounts(p)
		p.SendMessage("The chest turned out to be the Mimic!")
		p.SendMessage(completedCountLine(count, t))
		return true
	}
	p.Inventory().DeleteAtSlot(e.Slot, 1, false)
	p.SetAttribute(completedAttr(t), count)
	p.SendMessage("Well done, you've completed the Treasure Trail!")
	p.SendMessage(completedCountLine(count, t))
	slots := s.give(p, drops, true)
	s.awardPets(p, pets)
	s.restoreCounts(p)
	rewardIface := -1
	if t.name == "beginner" {
		if cat := s.beginnerData(); cat != nil {
			rewardIface = cat.rewardIface
		}
	} else if cat := s.data(t); cat != nil {
		rewardIface = cat.rewardIface
	}
	s.showRewardScreen(p, rewardIface, slots)
	p.SendMessage(fmt.Sprintf("<col=ef1020>Your treasure is worth around %s coins!</col>", formatCoins(s.worth(p, drops))))
	s.emitEvent("treasure-trails:casket-opened", map[string]any{"player": p, "tier": t.name})
	return true
}

func completedCountLine(count int, t *tier) string {
	plural := "s"
	if count == 1 {
		plural = ""
	}
	return fmt.Sprintf("<col=ef1020>You have completed %d %s Treasure Trail%s.</col>", count, t.name, plural)
}

// ---- CasketRewardScreen ----

const pendingAttr = "treasure-trails:pending-casket-rewards"
const rewardInterfaceID = 73

type pendingReward struct {
	ID        int  `json:"id"`
	Amount    int  `json:"amount"`
	Stackable bool `json:"stackable"`
}

func pendingRewards(p *game.Player) []pendingReward {
	switch v := p.GetAttribute(pendingAttr).(type) {
	case []pendingReward:
		return v
	case []any:
		var out []pendingReward
		raw, _ := json.Marshal(v)
		_ = json.Unmarshal(raw, &out)
		return out
	}
	return nil
}

func queuePending(p *game.Player, drops []drop) {
	pending := pendingRewards(p)
	for _, d := range drops {
		pending = append(pending, pendingReward{ID: d.creditID, Amount: d.amount, Stackable: d.stack})
	}
	p.SetAttribute(pendingAttr, pending)
}

func (s *state) settlePending(p *game.Player) {
	pending := pendingRewards(p)
	if len(pending) == 0 {
		return
	}
	for len(pending) > 0 {
		first := pending[0]
		amount := 1
		if first.Stackable {
			amount = first.Amount
		}
		forceAdd(p, game.NewItem(first.ID, amount))
		if first.Amount > amount {
			pending[0].Amount = first.Amount - amount
		} else {
			pending = pending[1:]
		}
		p.SetAttribute(pendingAttr, pending)
	}
	p.Inventory().RefreshItems()
}

func (s *state) rewardScreenClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil {
		// Map/struct forms from other emitters.
		p := payloadPlayer(payload)
		id, has := payloadInt(payload, "interfaceId", "InterfaceID")
		if p == nil || !has || id != rewardInterfaceID {
			return
		}
		s.settlePending(p)
		return
	}
	if event.InterfaceID == rewardInterfaceID {
		s.settlePending(event.Player)
	}
}

// rollCasketEvent answers treasure-trails:roll-casket
// (RewardCaskets plugin).
func (s *state) rollCasketEvent(payload any) {
	if handled, _ := payloadBool(payload, "handled", "Handled"); handled {
		return
	}
	tierName, _ := payloadString(payload, "tier", "Tier")
	rolls, _ := payloadInt(payload, "rolls", "Rolls")
	p := payloadPlayer(payload)
	table := rewardTables[tierName]
	if table == nil {
		payloadSet(payload, fmt.Errorf("unsupported casket reward tier"), "error", "Error")
		return
	}
	drops, err := s.rollTable(table, rolls, s.uniqueMultiplier(p))
	if err != nil {
		payloadSet(payload, err, "error", "Error")
		return
	}
	var out []any
	for _, d := range drops {
		out = append(out, map[string]any{"itemId": d.itemID, "amount": d.amount, "noted": d.noted})
	}
	payloadSet(payload, out, "drops", "Drops")
	payloadSet(payload, true, "handled", "Handled")
}
