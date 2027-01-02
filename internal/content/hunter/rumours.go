package hunter

import (
	"reflect"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rumours.Hunter.js — the Hunter's Guild rumours (6 hunters,
// eligibility, consecutive settings, loot sacks, quetzal
// whistles, guild armour). Citations are line numbers in
// Rumours.Hunter.js.
//
// Emits: "hunter:rumour-reward" / "hunter:rumour-completed" /
// "hunter:sack-rolls" are internal answerers — if no answerer
// exists in Go they are emit-only; "gravestones:state" /
// "item-retrieval:items" are emitted with the TS payload and
// both answer empty; "collection-log:obtain" is emit-only
// (the farming/agility precedent).

// rumourMaster is one Rumours.Hunter.js master row (masters,
// :15-17): the NPC id, the minimum Hunter level, the tier,
// the XP multiplier.
type rumourMaster struct {
	npc   int
	level int
	tier  string
	xp    float64
}

// rumourMasters are the six guild hunters, in TS order.
func (s *shared) rumourMasters() []rumourMaster {
	return []rumourMaster{
		{npc: s.resolveNPCIDD("HUNTMASTER_GILMAN_NOVICE_"), level: 46, tier: "basic", xp: 50},
		{npc: s.resolveNPCIDD("GUILD_HUNTER_CERVUS_ADEPT_"), level: 57, tier: "adept", xp: 50},
		{npc: s.resolveNPCIDD("GUILD_HUNTER_ORNUS_ADEPT_"), level: 57, tier: "adept", xp: 50},
		{npc: s.resolveNPCIDD("GUILD_HUNTER_ACO_EXPERT_"), level: 72, tier: "expert", xp: 55},
		{npc: s.resolveNPCIDD("GUILD_HUNTER_TECO_EXPERT_"), level: 72, tier: "expert", xp: 55},
		{npc: s.resolveNPCIDD("GUILD_HUNTER_WOLF_MASTER_"), level: 91, tier: "master", xp: 60},
	}
}

// rumourHunterNames are HUNTER_NAMES (:22): the six hunters'
// first names, in masters() order. They sign the status
// message.
var rumourHunterNames = []string{"Gilman", "Cervus", "Ornus", "Aco", "Teco", "Wolf"}

// rumourOffers are OFFERS (:26-33): how a hunter offers a
// rumour, from rsprox captures 1108/1115.
var rumourOffers = []string{
	"There's been rumours of a rare {creature} coming in. Once you find it, bring back {part}.",
	"I've heard rumours of a strange {creature} that you could check out for me. Once you find it, bring back {part}.",
	"Could you check out the validity of this report for me? Someone thinks they've seen an odd {creature}. Once you find it, bring back {part}.",
	"We've got rumours circling about an odd {creature}. You can follow up on that if you'd like? Once you find it, bring back {part}.",
	"We've got reports of a slightly different {creature} in the local population. Once you find it, bring back {part}.",
	"Looks like we need some information on a unique specimen amongst the local {creature} population. Once you find it, bring back {part}.",
}

// rumourTooLow is TOO_LOW (:34).
const rumourTooLow = "I don't think you'd be able to hunt the creatures on my list. Rumour has it you're not the most experienced hunter."

// rumourNeedsVerity is NEEDS_VERITY (:35).
const rumourNeedsVerity = "Looks like you could do with talking to Verity first, given you're new to this whole business."

// rumourPartFound / rumourPartDropped / rumourPityFull are the
// rare-part lines (:171-174).
const (
	rumourPartFound   = "<col=229628>You find a rare piece of the creature! You should take it back to the Hunter Guild."
	rumourPartDropped = "<col=229628>You find a rare piece of the creature! Though without space in your inventory, it drops to the ground."
	rumourPityFull    = "Free an inventory slot to receive the rare creature part on your next catch."
)

// rumourPartSound is PART_SOUND (:175).
const rumourPartSound = 2655

// rumourSackOpenSound is SACK_OPEN_SOUND (:7).
const rumourSackOpenSound = 59

// rumourQuetzinSackChance is QUETZIN_SACK_CHANCE (:9): the
// expert and master sacks both roll the pet at 1 in 1,000.
const rumourQuetzinSackChance = 1000

// rumourSackRolls are the sack rolls per tier (sackRewards,
// :198): basic 5, adept 7, expert 9, master 11.
var rumourSackRolls = map[string]int{"basic": 5, "adept": 7, "expert": 9, "master": 11}

// rumourSackItems are the loot-sack item ids by tier
// (Rumours.Hunter.js sacks, :10 / open, :234).
func (s *shared) rumourSackItems() map[string]int {
	return map[string]int{
		"basic":  s.resolveItemIDD("HUNTERS_LOOT_SACK_BASIC_"),
		"adept":  s.resolveItemIDD("HUNTERS_LOOT_SACK_ADEPT_"),
		"expert": s.resolveItemIDD("HUNTERS_LOOT_SACK_EXPERT_"),
		"master": s.resolveItemIDD("HUNTERS_LOOT_SACK_MASTER_"),
	}
}

// rumourWhistleItems are the quetzal whistle item ids
// (Rumours.Hunter.js whistles, :11).
func (s *shared) rumourWhistleItems() []int {
	return []int{
		s.resolveItemIDD("BASIC_QUETZAL_WHISTLE"),
		s.resolveItemIDD("ENHANCED_QUETZAL_WHISTLE"),
		s.resolveItemIDD("PERFECTED_QUETZAL_WHISTLE"),
		s.resolveItemIDD("PERFECTED_QUETZAL_WHISTLE_I_"),
	}
}

// rumourTierOf returns the tier of a loot-sack item id.
func (s *shared) rumourTierOf(id int) string {
	for tier, item := range s.rumourSackItems() {
		if item == id {
			return tier
		}
	}
	return ""
}

// rumourStateOf is Rumours.Hunter.js state (:11-13): the
// player's rumour state, as a player-attribute map. `active`
// is the assigned master's index, -1 when none (TS null);
// `repeat` is left absent until Verity sets it (TS
// undefined), so the previous-task exclusion applies by
// default.
func (s *shared) rumourStateOf(p *game.Player) map[string]any {
	state := attrMap(p, rumourAttribute)
	if state["assignments"] == nil {
		state["assignments"] = map[string]any{}
	}
	if state["active"] == nil {
		state["active"] = -1
	}
	if state["completed"] == nil {
		state["completed"] = 0
	}
	if state["outfit"] == nil {
		state["outfit"] = 0
	}
	if state["previous"] == nil {
		state["previous"] = -1
	}
	if state["enhanced"] == nil {
		state["enhanced"] = false
	}
	if state["perfected"] == nil {
		state["perfected"] = false
	}
	if state["tornEnhanced"] == nil {
		state["tornEnhanced"] = false
	}
	if state["tornPerfected"] == nil {
		state["tornPerfected"] = false
	}
	return state
}

// rumourAssignments is the assignments sub-map of the state.
func rumourAssignments(state map[string]any) map[string]any {
	assign, _ := state["assignments"].(map[string]any)
	return assign
}

// rumourAssignment returns the assignment for a master index.
func rumourAssignment(state map[string]any, index int) map[string]any {
	assign, _ := rumourAssignments(state)[strconv.Itoa(index)].(map[string]any)
	return assign
}

// rumourActiveIndex is the active master's index, -1 when
// none.
func rumourActiveIndex(state map[string]any) int {
	return attrInt(state["active"])
}

// rumourTaskKey returns the generated creature enum key for a
// resolved task row (the quest gates in eligible need it).
func rumourTaskKey(row *RumourTaskRow) string {
	if row == nil {
		return ""
	}
	for _, r := range rumourTaskRows {
		if r.Name == row.Name {
			return r.NPC
		}
	}
	return ""
}

// rumourEligible is Rumours.Hunter.js eligible (:19-25).
func (s *shared) rumourEligible(p *game.Player, row *RumourTaskRow) bool {
	if p == nil || row == nil {
		return false
	}
	if p.Skills().MaxLevel(game.SkillHunter) < row.Level {
		return false
	}
	key := rumourTaskKey(row)
	switch key {
	case "CHINCHOMPA", "CARNIVOROUS_CHINCHOMPA", "EMBERTAILED_JERBOA":
		if !s.questComplete(p, "eagles_peak") {
			return false
		}
	case "SWAMP_LIZARD":
		if !s.questComplete(p, "priest_in_peril") {
			return false
		}
	case "HERBIBOAR":
		if !s.questComplete(p, "bone_voyage") || p.Skills().MaxLevel(game.SkillHerblore) < 31 {
			return false
		}
	}
	return row.NPC >= 0 || key == "RAZOR_BACKED_KEBBIT"
}

// rumourPartPhrase is Rumours.Hunter.js partPhrase (:43-55):
// how the hunters word the part.
func rumourPartPhrase(itemName string) string {
	name := strings.ToLower(itemName)
	switch {
	case strings.Contains(name, "fur") || strings.Contains(name, "fluff") || strings.Contains(name, "tuft"):
		return "some of its fur"
	case strings.Contains(name, "claw"):
		return "one of its claws"
	case strings.Contains(name, "hoof"):
		return "one of its hooves"
	case strings.Contains(name, "wing"):
		return "one of its wings"
	case strings.Contains(name, "horn"):
		return "its horn"
	case strings.Contains(name, "feather"):
		return "some of its feathers"
	case strings.Contains(name, "tail"):
		return "its tail"
	case strings.Contains(name, "ear"):
		return "one of its ears"
	case strings.Contains(name, "tooth") || strings.Contains(name, "teeth"):
		return "one of its teeth"
	default:
		return "its " + name
	}
}

// rumourSay is Rumours.Hunter.js say (:57-60): one NPC
// dialogue page, then the end.
func rumourSay(p *game.Player, npcID int, text string) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewNpcDialogue(0, npcID, text)).
		Add(game.NewEndDialogue(1)))
}

// rumourTarget is Rumours.Hunter.js target (:62-65).
func (s *shared) rumourTarget(row *RumourTaskRow) (creature, part string) {
	if row == nil {
		return "", ""
	}
	name := ""
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(row.Part); def != nil {
			name = def.Name
		}
	}
	return strings.ToLower(row.Name), rumourPartPhrase(name)
}

// rumourAssign is Rumours.Hunter.js assign (:67-97): "Rumour"
// on a guild hunter — hand in a found part (the next click
// offers another), else offer or remind.
func (s *shared) rumourAssign(p *game.Player, index int, npcID int) {
	if p == nil || !s.tablesOK() {
		return
	}
	masters := s.rumourMasters()
	if index < 0 || index >= len(masters) {
		return
	}
	master := masters[index]
	if npcID <= 0 {
		npcID = master.npc
	}
	state := s.rumourStateOf(p)
	if !attrBool(state["unlocked"]) {
		rumourSay(p, npcID, rumourNeedsVerity)
		return
	}
	if p.Skills().MaxLevel(game.SkillHunter) < master.level ||
		(index == 5 && !s.questComplete(p, "at_first_light")) {
		rumourSay(p, npcID, rumourTooLow)
		return
	}
	if current := rumourAssignment(state, index); current != nil {
		taskIdx := attrInt(current["task"])
		row := (*RumourTaskRow)(nil)
		if taskIdx >= 0 && taskIdx < len(s.tables.RumourTasks) {
			row = s.tables.RumourTasks[taskIdx]
		}
		part := 0
		if row != nil {
			part = row.Part
		}
		state["active"] = index
		if !(attrBool(current["found"]) && p.Inventory().Contains(part)) {
			creature, phrase := s.rumourTarget(row)
			rumourSay(p, npcID, "You're hunting for me at the moment. This rumour was about a "+creature+". You'll need to bring back "+phrase+".")
			return
		}
		sack := s.rumourSackItems()[master.tier]
		if !s.exchange(p, []itemAmount{{ID: part, Amount: 1}}, []itemAmount{{ID: sack, Amount: 1}}, true) {
			p.SendMessage("You need a free inventory slot.")
			return
		}
		// Content may change the rumour's XP
		// ("hunter:rumour-reward" { player, tier, xp }, a
		// league relic's double).
		reward := map[string]any{
			"player": p, "tier": master.tier,
			"xp": float64(p.Skills().MaxLevel(game.SkillHunter)+5) * master.xp,
		}
		s.emitEvent("hunter:rumour-reward", reward)
		p.Skills().AddExperience(game.SkillHunter, int(attrFloat(reward["xp"])))
		completed := attrInt(state["completed"]) + 1
		state["completed"] = completed
		state["previous"] = attrInt(current["task"])
		delete(rumourAssignments(state), strconv.Itoa(index))
		p.SendMessage("You have completed <col=ff3045>" + strconv.Itoa(completed) + "</col> rumours for the Hunter Guild.")
		// "hunter:rumour-completed" { player, completed }:
		// one more (a league's "Complete 10 Hunter Rumours").
		s.emitEvent("hunter:rumour-completed", map[string]any{"player": p, "completed": completed})
		rumourSay(p, npcID, "Thanks for that. I'll mark off that report for you. Would you like another rumour?")
		return
	}
	blocked := map[int]bool{}
	for _, raw := range rumourAssignments(state) {
		if a, ok := raw.(map[string]any); ok {
			blocked[attrInt(a["task"])] = true
		}
	}
	// s.repeat !== false: the previous task is only excluded
	// while Verity's "Avoid consecutive rumours" is set.
	repeatFalse := false
	if v, ok := state["repeat"]; ok && !attrBool(v) {
		repeatFalse = true
	}
	previous := attrInt(state["previous"])
	pool := []int{}
	for i, row := range s.tables.RumourTasks {
		if !s.rumourEligible(p, row) || blocked[i] {
			continue
		}
		for _, m := range row.Masters {
			if m != index {
				continue
			}
			if repeatFalse && i == previous {
				continue
			}
			pool = append(pool, i)
		}
	}
	if len(pool) == 0 {
		p.SendMessage("No eligible rumours remain. Switch hunters or clear your assignments with Gilman.")
		return
	}
	id := pool[roll(0, len(pool)-1)]
	row := s.tables.RumourTasks[id]
	rumourAssignments(state)[strconv.Itoa(index)] = map[string]any{
		"task": id, "count": 0, "found": false,
	}
	state["active"] = index
	creature, part := s.rumourTarget(row)
	offer := rumourOffers[roll(0, len(rumourOffers)-1)]
	offer = strings.ReplaceAll(offer, "{creature}", creature)
	offer = strings.ReplaceAll(offer, "{part}", part)
	rumourSay(p, npcID, offer)
}

// rumourInteract is Rumours.Hunter.js interact (:99-108):
// Talk-to on a guild hunter. Gilman gets the menu; the
// others go straight to assign.
func (s *shared) rumourInteract(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	npc := event.NPC
	masters := s.rumourMasters()
	index := -1
	for i, m := range masters {
		if m.npc == npc.ID {
			index = i
			break
		}
	}
	if index < 0 || !s.nearbyNPC(p, npc) {
		return index >= 0
	}
	if index == 0 {
		s.choose(p, []choiceEntry{
			{Text: "Request or complete a rumour", Run: func() { s.rumourAssign(p, index, npc.ID) }},
			{Text: "Clear all my rumours", Run: func() {
				s.choose(p, []choiceEntry{
					{Text: "Yes, clear all assignments", Run: func() {
						state := s.rumourStateOf(p)
						state["assignments"] = map[string]any{}
						state["active"] = -1
					}},
					{Text: "Keep my assignments", Run: func() {}},
				}, func() bool { return s.nearbyNPC(p, npc) })
			}},
		}, func() bool { return s.nearbyNPC(p, npc) })
	} else {
		s.rumourAssign(p, index, npc.ID)
	}
	return true
}

// rumourRumour is Rumours.Hunter.js rumour (:110-115): the
// "Rumour" op — straight to the offer or hand-in, with no
// menu even on Gilman.
func (s *shared) rumourRumour(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	npc := event.NPC
	masters := s.rumourMasters()
	index := -1
	for i, m := range masters {
		if m.npc == npc.ID {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}
	if s.nearbyNPC(p, npc) {
		s.rumourAssign(p, index, npc.ID)
	}
	return true
}

// rumourVerityTutorial is VERITY_TUTORIAL (:133-141): Guild
// Scribe Verity's introduction. "Yes please." / "No thanks."
// menu wording is a guess: only "Yes please." was captured.
var rumourVerityTutorial = [][2]string{
	{"player", "Yes please."},
	{"npc", "So it's nice and simple. Just chat to any of the hunters in here to help them out. They're all following reports that I've split up amongst them."},
	{"player", "Reports?"},
	{"npc", "Indeed. There are all sorts of interesting creatures to hunt out there. Sometimes we get reports of a particularly unique example. When that happens, one of the hunters will set out to find it."},
	{"npc", "If you do decide to take a job from any of the hunters, they'll tell you what type of creature they're looking into. Hunt that creature until you encounter the unique specimen."},
	{"npc", "Once you've caught it, bring some proof back to the hunter that sent you out in the first place. I'm sure they'll reward you for your time."},
	{"player", "I see. Thanks for the information."},
}

// rumourVerityGreeting is VERITY_GREETING (:132).
const rumourVerityGreeting = "Oh, hello there newcomer. I'm Guild Scribe Verity. Do you need me to explain the work we do here?"

// rumourExplain is Rumours.Hunter.js explain (:148-150): the
// tutorial chain, then unlocked.
func (s *shared) rumourExplain(p *game.Player, npcID int) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	for i, line := range rumourVerityTutorial {
		if line[0] == "npc" {
			chain.Add(game.NewNpcDialogue(i, npcID, line[1]))
		} else {
			chain.Add(game.NewPlayerDialogue(i, line[1]))
		}
	}
	chain.Add(game.NewActionDialogue(len(rumourVerityTutorial), game.DialogueActionFunc(func() {
		s.rumourStateOf(p)["unlocked"] = true
	})))
	dm.StartDialogues(chain)
}

// rumourIntroduce is Rumours.Hunter.js introduce (:152-163):
// the greeting, then the Yes/No option.
func (s *shared) rumourIntroduce(p *game.Player, npcID int) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewNpcDialogue(0, npcID, rumourVerityGreeting)).
		Add(game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
			hunterInterfaceRemoval(p)
			if int(option) == 1 {
				s.rumourExplain(p, npcID)
			} else {
				s.rumourStateOf(p)["unlocked"] = true
			}
		}), "Yes please.", "No thanks.")))
}

// rumourVerity is Rumours.Hunter.js verity (:165-173):
// Talk-to or Rumour-settings on Guild Scribe Verity — the
// introduction until she has given it, then the
// consecutive-rumours menu.
func (s *shared) rumourVerity(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p := event.Player
	npc := event.NPC
	if npc.ID != s.resolveNPCIDD("GUILD_SCRIBE_VERITY") {
		return false
	}
	if !s.nearbyNPC(p, npc) {
		return true
	}
	state := s.rumourStateOf(p)
	if !attrBool(state["unlocked"]) {
		s.rumourIntroduce(p, npc.ID)
		return true
	}
	s.choose(p, []choiceEntry{
		{Text: "Allow consecutive rumours", Run: func() {
			state["repeat"] = true
			p.SendMessage("Consecutive rumours enabled.")
		}},
		{Text: "Avoid consecutive rumours", Run: func() {
			state["repeat"] = false
			p.SendMessage("Consecutive rumours disabled.")
		}},
		{Text: "Check my rumour", Run: func() { s.rumourCheckPlayer(p) }},
		{Text: "Explain Hunters' Rumours again", Run: func() { s.rumourExplain(p, npc.ID) }},
	}, func() bool { return s.nearbyNPC(p, npc) })
	return true
}

// rumourCheck is Rumours.Hunter.js check (:175-181): the
// Rumour option on a quetzal whistle, and Verity's menu.
func (s *shared) rumourCheck(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	itemID := event.ItemID
	if !s.rumourIsWhistle(itemID) {
		return false
	}
	s.rumourCheckPlayer(event.Player)
	return true
}

// rumourIsWhistle reports whether the item is a quetzal
// whistle.
func (s *shared) rumourIsWhistle(id int) bool {
	for _, w := range s.rumourWhistleItems() {
		if w == id {
			return true
		}
	}
	return false
}

// rumourCheckPlayer is Rumours.Hunter.js check (:175-181).
func (s *shared) rumourCheckPlayer(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	state := s.rumourStateOf(p)
	active := rumourActiveIndex(state)
	if a := rumourAssignment(state, active); a != nil {
		row := s.tables.RumourTasks[attrInt(a["task"])]
		creature, part := s.rumourTarget(row)
		article := "a"
		if len(creature) > 0 && strings.ContainsRune("aeiou", rune(creature[0])) {
			article = "an"
		}
		p.SendMessage("Your current rumour target is " + article + " " + creature + ". You'll need to bring back " + part + ". " + rumourHunterNames[active] + " was the source of the rumour.")
		return
	}
	p.SendMessage("You have no active Hunter rumour.")
}

// rumourPartRates are the part rates per method category
// (success, :193): [base, pity without outfit, pity with
// outfit].
var rumourPartRates = map[string][3]int{
	"bird": [3]int{20, 40, 38}, "box": [3]int{50, 100, 94},
	"butterfly": [3]int{40, 80, 76}, "deadfall": [3]int{15, 30, 28},
	"falconry": [3]int{10, 20, 18}, "net": [3]int{25, 50, 46},
	"pit": [3]int{15, 30, 28}, "tracking": [3]int{15, 30, 28},
	"herbiboar": [3]int{7, 14, 12},
}

// rumourSuccess is Rumours.Hunter.js success (:176-204): a
// hunter:success completion may drop the rumour's rare part.
func (s *shared) rumourSuccess(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p == nil || !s.tablesOK() {
		return
	}
	method, _ := event["method"].(string)
	if method == "herbiboar-tracking" {
		return
	}
	state := s.rumourStateOf(p)
	active := rumourActiveIndex(state)
	a := rumourAssignment(state, active)
	if a == nil {
		return
	}
	taskIndex := attrInt(a["task"])
	if taskIndex < 0 || taskIndex >= len(s.tables.RumourTasks) {
		return
	}
	row := s.tables.RumourTasks[taskIndex]
	npcID := attrInt(event["npcId"])
	if npcID == 0 {
		npcID = attrInt(event["npcID"])
	}
	if creature, _ := event["creature"].(string); creature != "" {
		if rumourTaskKey(row) != creature {
			return
		}
	} else if row.NPC != npcID || npcID == 0 {
		return
	}
	a["count"] = attrInt(a["count"]) + 1
	// A player holding any rumour part cannot find another.
	for _, t := range s.tables.RumourTasks {
		if t.Part > 0 && p.Inventory().Contains(t.Part) {
			return
		}
	}
	category := method
	if method == "herbiboar" {
		category = "herbiboar"
	} else {
		switch method {
		case "orange", "red", "black", "swamp", "tecu":
			category = "net"
		}
	}
	rate, ok := rumourPartRates[category]
	if !ok {
		return
	}
	outfit := s.outfit(p)
	pityAt := rate[1]
	if outfit {
		pityAt = rate[2]
	}
	pity := attrInt(a["count"]) >= pityAt
	mult := 1.0
	if outfit {
		mult = 1.05
	}
	if !pity && mathRandFloat64() >= mult/float64(rate[0]) {
		return
	}
	part := row.Part
	room := s.exchange(p, nil, []itemAmount{{ID: part, Amount: 1}}, true)
	// A pity part needs a free slot: with a full inventory it
	// is lost and comes again on the next catch.
	if !room && pity {
		p.SendMessage(rumourPityFull)
		return
	}
	// Without room the part lands under the player, theirs
	// alone, for 200 ticks (TS despawnDelay). The Go drop
	// helper has no despawn parameter, so the part uses the
	// default despawn — a deviation, reported.
	if !room {
		s.drop(p, []itemAmount{{ID: part, Amount: 1}}, p.Location(), nil)
	}
	a["found"] = true
	if room {
		p.SendMessage(rumourPartFound)
	} else {
		p.SendMessage(rumourPartDropped)
	}
	hunterSound(p, rumourPartSound, 0)
}

// rumourOwns is Rumours.Hunter.js owns (:206-216): whether
// the player owns the item anywhere — inventory, equipment,
// bank, gravestone, or item retrieval.
func (s *shared) rumourOwns(p *game.Player, id int) bool {
	if p == nil || id <= 0 {
		return false
	}
	if p.Inventory().GetAmount(id) > 0 || p.Equipment().GetAmount(id) > 0 {
		return true
	}
	if game.BankGetTabForItem(p, id) >= 0 {
		return true
	}
	// A reclaimable kit is still owned; receiving another
	// must not duplicate it on retrieval.
	grave := map[string]any{"player": p, "grave": nil, "office": []any{}}
	s.emitEvent("gravestones:state", grave)
	if items, ok := graveItems(grave); ok {
		for _, item := range items {
			if itemID, amount := rumourGraveItem(item); itemID == id && amount > 0 {
				return true
			}
		}
	}
	retrieval := map[string]any{"player": p, "items": []any{}}
	s.emitEvent("item-retrieval:items", retrieval)
	if items, ok := retrieval["items"].([]any); ok {
		for _, raw := range items {
			if item, ok := raw.(map[string]any); ok {
				if attrInt(item["itemId"]) == id && attrInt(item["amount"]) > 0 {
					return true
				}
			}
		}
	}
	return false
}

// graveItems collects the grave + office items from a
// gravestones:state answer.
func graveItems(grave map[string]any) ([]any, bool) {
	var out []any
	if g, ok := grave["grave"].(map[string]any); ok {
		if items, ok := g["items"].([]any); ok {
			out = append(out, items...)
		}
	}
	if office, ok := grave["office"].([]any); ok {
		out = append(out, office...)
	}
	return out, len(out) > 0
}

// rumourGraveItem reads one grave item's id/amount.
func rumourGraveItem(raw any) (int, int) {
	item, ok := raw.(map[string]any)
	if !ok {
		return 0, 0
	}
	return attrInt(item["id"]), attrInt(item["amount"])
}

// rumourCascade is Rumours.Hunter.js cascade (:218-222).
type rumourCascadeRow struct {
	id, low, high, required int
}

func (s *shared) rumourCascade(p *game.Player, skill int, rows []rumourCascadeRow) int {
	l := level(p, skill)
	for _, row := range rows {
		if l >= row.required && mathRandFloat64() < probability(row.low, row.high, l) {
			return row.id
		}
	}
	return rows[len(rows)-1].id
}

// rumourSackRewards is Rumours.Hunter.js sackRewards
// (:224-232): the loot-sack roll — the tier's sack-loot rows
// plus the woodcutting/herblore cascade slots, then the rare
// rolls.
func (s *shared) rumourSackRewards(p *game.Player, tier string) []itemAmount {
	if !s.tablesOK() {
		return nil
	}
	rows := s.tables.SackLoot[tier]
	// Content may change the sack's loot rolls
	// ("hunter:sack-rolls" { player, tier, rolls }, a league
	// relic's double); not its rare rolls.
	request := map[string]any{
		"player": p, "tier": tier, "rolls": rumourSackRolls[tier],
	}
	s.emitEvent("hunter:sack-rolls", request)
	rolls := attrInt(request["rolls"])
	rewards := []itemAmount{}
	for i := 0; i < rolls; i++ {
		count := len(rows)
		if tier == "basic" {
			count++
		} else {
			count += 2
		}
		which := roll(0, count-1)
		var id, amount int
		if which < len(rows) {
			r := rows[which]
			id = r.ItemID
			if r.Noted && s.tables.defs != nil {
				if def := s.tables.defs.GetItem(id); def != nil && def.Note > 0 {
					id = def.Note
				}
			}
			amount = roll(r.Min, r.Max)
		} else {
			amount = 4
			if which == len(rows) {
				id = s.rumourCascade(p, game.SkillWoodcutting, []rumourCascadeRow{
					{s.resolveItemIDD("MAGIC_LOGS"), -60, 60, 50},
					{s.resolveItemIDD("YEW_LOGS"), -50, 90, 36},
					{s.resolveItemIDD("MAHOGANY_LOGS"), -40, 130, 24},
					{s.resolveItemIDD("MAPLE_LOGS"), 0, 160, 1},
					{s.resolveItemIDD("TEAK_LOGS"), 999, 999, 1},
				})
			} else {
				id = s.rumourCascade(p, game.SkillHerblore, []rumourCascadeRow{
					{s.resolveItemIDD("GRIMY_LANTADYME"), -30, 60, 34},
					{s.resolveItemIDD("GRIMY_CADANTINE"), -10, 70, 13},
					{s.resolveItemIDD("GRIMY_KWUARM"), 10, 85, 1},
					{s.resolveItemIDD("GRIMY_AVANTOE"), 20, 100, 1},
					{s.resolveItemIDD("GRIMY_IRIT_LEAF"), 30, 115, 1},
					{s.resolveItemIDD("GRIMY_RANARR_WEED"), 10, 170, 1},
					{s.resolveItemIDD("GRIMY_TARROMIN"), 70, -20, 1},
					{s.resolveItemIDD("GRIMY_HARRALANDER"), 999, 999, 1},
				})
			}
			if s.tables.defs != nil {
				if def := s.tables.defs.GetItem(id); def != nil && def.Note > 0 {
					id = def.Note
				}
			}
		}
		rewards = append(rewards, itemAmount{ID: id, Amount: amount})
	}
	state := s.rumourStateOf(p)
	if tier != "basic" {
		if !attrBool(state["enhanced"]) && roll(1, 50) == 1 {
			rewards = append(rewards, itemAmount{ID: s.resolveItemIDD("ENHANCED_QUETZAL_WHISTLE_BLUEPRINT"), Amount: 1})
		}
		if attrBool(state["enhanced"]) && (tier == "expert" || tier == "master") && !attrBool(state["perfected"]) && roll(1, 50) == 1 {
			rewards = append(rewards, itemAmount{ID: s.resolveItemIDD("PERFECTED_QUETZAL_WHISTLE_BLUEPRINT"), Amount: 1})
		}
		if !s.rumourOwns(p, s.resolveItemIDD("HUNTSMANS_KIT")) && roll(1, 50) == 1 {
			rewards = append(rewards, itemAmount{ID: s.resolveItemIDD("HUNTSMANS_KIT"), Amount: 1})
		}
		if roll(1, 50) == 1 {
			pieces := []int{
				s.resolveItemIDD("GUILD_HUNTER_HEADWEAR"),
				s.resolveItemIDD("GUILD_HUNTER_TOP"),
				s.resolveItemIDD("GUILD_HUNTER_LEGS"),
				s.resolveItemIDD("GUILD_HUNTER_BOOTS"),
			}
			rewards = append(rewards, itemAmount{ID: pieces[attrInt(state["outfit"])%4], Amount: 1})
		}
	}
	// Wiki (Hunters' Rumours): the torn enhanced blueprint at
	// 100 rumours comes "from any hunters' loot sack", the
	// torn perfected one at 250 "from any expert or master
	// hunters' loot sack".
	if attrInt(state["completed"]) >= 100 && !attrBool(state["enhanced"]) && !attrBool(state["tornEnhanced"]) {
		rewards = append(rewards, itemAmount{ID: s.resolveItemIDD("TORN_ENHANCED_QUETZAL_WHISTLE_BLUEPRINT"), Amount: 1})
	}
	if (tier == "expert" || tier == "master") && attrInt(state["completed"]) >= 250 && !attrBool(state["perfected"]) && !attrBool(state["tornPerfected"]) {
		rewards = append(rewards, itemAmount{ID: s.resolveItemIDD("TORN_PERFECTED_QUETZAL_WHISTLE_BLUEPRINT"), Amount: 1})
	}
	return rewards
}

// rumourOpen is Rumours.Hunter.js open (:234-257): open a
// loot sack.
func (s *shared) rumourOpen(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	itemID := event.ItemID
	tier := s.rumourTierOf(itemID)
	if tier == "" {
		return false
	}
	if !p.Inventory().Contains(itemID) {
		return true
	}
	s.ensureRumourState()
	pending := s.rumourState.pendingSacks[p]
	if pending == nil {
		pending = map[int][]itemAmount{}
		s.rumourState.pendingSacks[p] = pending
	}
	if _, ok := pending[itemID]; !ok {
		pending[itemID] = s.rumourSackRewards(p, tier)
	}
	// An unsuccessful opening retains its rolls. Recheck kit
	// ownership at delivery too: another sack may have
	// supplied one since this reward was rolled. Keep every
	// other roll.
	kitID := s.resolveItemIDD("HUNTSMANS_KIT")
	rewards := []itemAmount{}
	for _, r := range pending[itemID] {
		if r.ID == kitID && s.rumourOwns(p, kitID) {
			continue
		}
		rewards = append(rewards, r)
	}
	if !s.exchange(p, []itemAmount{{ID: itemID, Amount: 1}}, rewards, true) {
		p.SendMessage("You need a free inventory slot.")
		return true
	}
	hunterSound(p, rumourSackOpenSound, 0)
	for _, r := range rewards {
		s.emitEvent("collection-log:obtain", map[string]any{"player": p, "itemId": r.ID, "amount": r.Amount})
	}
	state := s.rumourStateOf(p)
	for _, r := range rewards {
		switch r.ID {
		case s.resolveItemIDD("ENHANCED_QUETZAL_WHISTLE_BLUEPRINT"):
			state["enhanced"] = true
		case s.resolveItemIDD("PERFECTED_QUETZAL_WHISTLE_BLUEPRINT"):
			state["perfected"] = true
		case s.resolveItemIDD("TORN_ENHANCED_QUETZAL_WHISTLE_BLUEPRINT"):
			state["tornEnhanced"] = true
		case s.resolveItemIDD("TORN_PERFECTED_QUETZAL_WHISTLE_BLUEPRINT"):
			state["tornPerfected"] = true
		case s.resolveItemIDD("GUILD_HUNTER_HEADWEAR"), s.resolveItemIDD("GUILD_HUNTER_TOP"),
			s.resolveItemIDD("GUILD_HUNTER_LEGS"), s.resolveItemIDD("GUILD_HUNTER_BOOTS"):
			state["outfit"] = attrInt(state["outfit"]) + 1
		}
	}
	delete(pending, itemID)
	if len(pending) == 0 {
		delete(s.rumourState.pendingSacks, p)
	}
	if tier == "expert" || tier == "master" {
		s.emitEvent("hunter:success", map[string]any{
			"player": p, "skill": game.SkillHunter,
			"npcId": s.resolveNPCIDD("QUETZIN"), "method": "rumour-sack",
			"petChance": rumourQuetzinSackChance,
		})
	}
	return true
}

// rumourCompletedCount is Rumours.Hunter.js completedCount
// (:259-260): the hunter:rumours-completed answerer. The
// map shape and Cooking's typed request ({Player,
// Completed}, a cooking-package type Hunter cannot name)
// are both answered (Phase 206: the typed asker read 0
// forever).
func (s *shared) rumourCompletedCount(payload any) {
	if event, ok := payload.(map[string]any); ok {
		p, _ := event["player"].(*game.Player)
		if p == nil {
			return
		}
		event["completed"] = attrInt(s.rumourStateOf(p)["completed"])
		return
	}
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	var p *game.Player
	if f := v.FieldByName("Player"); f.IsValid() {
		p, _ = f.Interface().(*game.Player)
	}
	if p == nil {
		return
	}
	if f := v.FieldByName("Completed"); f.IsValid() && f.CanSet() &&
		f.Kind() == reflect.Int {
		f.SetInt(int64(attrInt(s.rumourStateOf(p)["completed"])))
	}
}

// ensureRumourState allocates the Rumours slice state.
func (s *shared) ensureRumourState() {
	if s.rumourState == nil {
		s.rumourState = &rumourState{}
	}
	if s.rumourState.pendingSacks == nil {
		s.rumourState.pendingSacks = map[*game.Player]map[int][]itemAmount{}
	}
}

// registerRumours wires the Rumours hooks
// (Hunter.plugin.js:108-121): Talk-to/Rumour on the six guild
// hunters, Talk-to/Rumour-settings on Guild Scribe Verity,
// Open on the four loot sacks, Rumour on the four quetzal
// whistles, and the hunter:success / hunter:rumours-completed
// listeners.
func (s *shared) registerRumours(api *plugins.Api) {
	s.ensureRumourState()
	for _, m := range s.rumourMasters() {
		if m.npc <= 0 {
			continue
		}
		name := ""
		if s.tablesOK() && s.tables.defs != nil {
			if def := s.tables.defs.GetNpc(m.npc); def != nil {
				name = def.Name
			}
		}
		if name == "" {
			continue
		}
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": s.rumourInteract,
			"Rumour":  s.rumourRumour,
		})
	}
	api.OnNpcInteraction("Guild Scribe Verity", map[string]plugins.NpcInteractionHandler{
		"Talk-to":         s.rumourVerity,
		"Rumour-settings": s.rumourVerity,
	})
	for _, id := range s.rumourSackItems() {
		if id <= 0 {
			continue
		}
		api.OnItemActionNamed(s.itemNameOrID(id), map[string]plugins.ItemActionHandler{"Open": s.rumourOpen}, nil)
	}
	for _, id := range s.rumourWhistleItems() {
		if id <= 0 {
			continue
		}
		api.OnItemActionNamed(s.itemNameOrID(id), map[string]plugins.ItemActionHandler{"Rumour": s.rumourCheck}, nil)
	}
	api.OnCustomEvent("hunter:success", s.rumourSuccess)
	api.OnCustomEvent("hunter:rumours-completed", s.rumourCompletedCount)
}

// itemNameOrID returns the item's display name from the cache,
// or the numeric id as a string when it cannot be resolved.
func (s *shared) itemNameOrID(id int) string {
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(id); def != nil && def.Name != "" {
			return def.Name
		}
	}
	return strconv.Itoa(id)
}

// attrFloat reads a float64 from an attribute map value.
func attrFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}
