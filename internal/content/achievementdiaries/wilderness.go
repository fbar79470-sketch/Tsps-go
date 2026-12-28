package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Wilderness task wiring (WildernessDiary.AchievementDiaries.js
// + WildernessResourceDiary.AchievementDiaries.js +
// WildernessTriosDiary.AchievementDiaries.js). Fail-closed as
// in TS: the GWD-entry listener reads loc-teleports:arrived
// (only Go producer is the H.A.M. trapdoor), the golden helmet
// has no Go smithing producer, and the rune-scimitar sequence
// reads runite-golem:mined, which nothing produces. Already
// credited elsewhere in Go: chaos altar prayer (Prayer altars),
// chaos temple + Mage of Zamorak (Runecrafting), KBD lair
// (King Black Dragon), Wilderness lap (Agility). The other
// twenty tasks have no listener in these modules and no Go
// producer (fountain/lever/mammoth/earth warrior/demonic
// ruins/spiders' eggs/iron/team cape/mithril/green dragon/
// ankou/orbs/muddy chest/black salamander/lava dragon/chaos
// elemental/lava eel/Ghorrock/rogues' chest).
//
// Go seams: task-completion resets read diary:task-completed
// (Go's newly-completed emit) where TS reads diary:task's
// `completed` answer — same newly-completed semantics without
// depending on listener order. Trio credit reads
// npc-drops:roll's Killer (Go rolls once per kill) where TS
// credits every rewarded player. Wilderness level reads the
// levelled strips only (no level-source registry access);
// the GWD box and the surface strip are inside them.
const (
	wildernessDiary = "wilderness"

	wildernessResourceAttribute = "wilderness-diary:resource-area"
	wildernessTriosAttribute    = "wilderness-diary:trios"

	gwdCreviceObjectID = 26767
	emblemTraderNPCID  = 308
	yewLogsItemID      = 1515
	goldHelmetID       = 4567
	adamantScimitarID  = 1331
	runeScimitarID     = 1333
	runiteBarID        = 2363
	rawDarkCrabID      = 11934
	darkCrabID         = 11936
	magicLogsID        = 1513
)

var (
	wildernessGWDBox   = area{3010, 3065, 10110, 10170, 0}
	resourceAreaBox    = area{3174, 3197, 3925, 3944, 0}
	godSpellIDs        = map[int]bool{1190: true, 1191: true, 1192: true}
	wildernessKillTask = map[string]string{
		"Bloodveld":         "kill-a-bloodveld-in-the-wilderness-godwars-dunge",
		"Spiritual warrior": "kill-a-spiritual-warrior-in-the-wilderness-godwa",
		"Spiritual mage":    "slay-a-spiritual-mage-inside-the-wilderness-godw",
	}
	hardTrioByName = map[string]string{
		"Crazy archaeologist": "crazy",
		"Chaos Fanatic":       "fanatic",
		"Scorpia":             "scorpia",
	}
	// Elite trio boss ids (wilderness-bosses.json lairs:
	// greater + lesser versions count for the greater).
	eliteTrioByID = map[int]string{
		6609: "Callisto", 11992: "Callisto",
		6611: "Vet'ion", 6612: "Vet'ion", 12002: "Vet'ion", 12106: "Vet'ion",
		11993: "Vet'ion", 11994: "Vet'ion", 11995: "Vet'ion", 11996: "Vet'ion",
		6610: "Venenatis", 11998: "Venenatis",
	}
)

const (
	hardTrioTask  = "kill-the-crazy-arc-chaos-fanatic-scorpia"
	eliteTrioTask = "kill-callisto-venenatis-vet-ion"
	crabTask      = "fish-and-cook-a-dark-crab-in-the-resource-area"
	logsTask      = "cut-and-burn-some-magic-logs-in-the-resource-are"
	runeTask      = "smith-a-rune-scimitar-from-scratch-in-the-resour"
)

// wildernessLevelAt is Wilderness.levelAt over the levelled
// strips (the zero Wilderness value: no level sources).
func wildernessLevelAt(at game.Location) int {
	return (&game.Wilderness{}).LevelAt(at.X, at.Y)
}

func inWildernessGWD(at game.Location) bool {
	return inside(at, wildernessGWDBox) && wildernessLevelAt(at) > 0
}

func (s *state) wildernessNpcDeath(event *plugins.NpcDeathEvent) {
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil || npc.PrivateArea() != nil {
		return
	}
	if task, ok := wildernessKillTask[npcDefinitionName(npc)]; ok &&
		inWildernessGWD(npc.Location()) {
		s.completeDiaryTask(killer, wildernessDiary, task)
	}
}

func (s *state) wildernessEnteredGWD(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && objectID == gwdCreviceObjectID &&
		player.PrivateArea() == nil && inWildernessGWD(player.Location()) {
		s.completeDiaryTask(player, wildernessDiary, "enter-the-wilderness-godwars-dungeon")
	}
}

func (s *state) wildernessObstacle(payload any) {
	player := payloadPlayer(payload)
	shortcut, _ := payloadString(payload, "Shortcut")
	if player != nil && shortcut == "Rocks (Wilderness, Trollheim)" &&
		player.PrivateArea() == nil {
		s.completeDiaryTask(player, wildernessDiary, "take-the-agility-shortcut-from-trollheim-into-th")
	}
}

func (s *state) wildernessHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsPlayer()
	if attacker == nil || target == nil || attacker == target ||
		attacker.PrivateArea() != nil {
		return
	}
	spellID, accurate := hitSpellID(event)
	if !godSpellIDs[spellID] || !accurate {
		return
	}
	if wildernessLevelAt(attacker.Location()) > 0 &&
		wildernessLevelAt(target.Location()) > 0 {
		s.completeDiaryTask(attacker, wildernessDiary, "cast-one-of-the-3-god-spells-against-another-pla")
	}
}

func (s *state) wildernessEntLogs(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	where, _ := payloadString(payload, "Where")
	if player != nil && itemID == yewLogsItemID && where == "Wilderness" &&
		player.PrivateArea() == nil {
		s.completeDiaryTask(player, wildernessDiary, "chop-some-yew-logs-from-a-fallen-ent")
	}
}

func (s *state) wildernessDialogueLine(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if npcID == 0 {
		npcID, _ = payloadInt(payload, "NPCID")
	}
	text, _ := payloadString(payload, "Text")
	if player != nil && npcID == emblemTraderNPCID &&
		strings.HasPrefix(text, "Don't suppose you've come across any strange emblems") {
		s.completeDiaryTask(player, wildernessDiary, "talk-to-the-emblem-trader-in-edgeville-about-emb")
	}
}

// --- Resource Area ------------------------------------------------

type resourceState struct {
	crab   bool
	cut    bool
	golems []string
	bars   int
}

func readResourceState(player *game.Player) resourceState {
	state := resourceState{}
	m, ok := player.GetAttribute(wildernessResourceAttribute).(map[string]any)
	if !ok {
		return state
	}
	state.crab, _ = m["crab"].(bool)
	state.cut, _ = m["cut"].(bool)
	state.bars = attributeMapInt(m, "bars")
	for _, golem := range stringList(m["golems"]) {
		state.golems = append(state.golems, golem)
	}
	return state
}

func writeResourceState(player *game.Player, state resourceState) {
	golems := state.golems
	if golems == nil {
		golems = []string{}
	}
	player.SetAttribute(wildernessResourceAttribute, map[string]any{
		"crab": state.crab, "cut": state.cut,
		"golems": golems, "bars": state.bars,
	})
}

func attributeMapInt(m map[string]any, key string) int {
	switch value := m[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

func inResourceArea(player *game.Player) bool {
	return player != nil && player.PrivateArea() == nil &&
		inside(player.Location(), resourceAreaBox)
}

func (s *state) wildernessSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !inResourceArea(player) {
		return
	}
	switch itemID {
	case runeScimitarID:
		state := readResourceState(player)
		if state.bars < 2 {
			return
		}
		state.golems, state.bars = nil, 0
		writeResourceState(player, state)
		s.completeDiaryTask(player, wildernessDiary, runeTask)
	case adamantScimitarID:
		s.completeDiaryTask(player, wildernessDiary, "smith-an-adamant-scimitar-in-the-resource-area")
	case goldHelmetID:
		s.completeDiaryTask(player, wildernessDiary, "smith-a-golden-helmet-in-the-resource-area")
	}
}

func (s *state) wildernessGolemMined(payload any) {
	player := payloadPlayer(payload)
	killedIt, _ := payloadBool(payload, "KilledIt")
	golem, _ := payloadString(payload, "Golem")
	if !killedIt || !inResourceArea(player) {
		return
	}
	state := readResourceState(player)
	for _, seen := range state.golems {
		if seen == golem {
			return
		}
	}
	state.golems = append(state.golems, golem)
	writeResourceState(player, state)
	s.notifyTaskProgress(player, wildernessDiary, runeTask)
}

func (s *state) wildernessSmelted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != runiteBarID || !inResourceArea(player) {
		return
	}
	state := readResourceState(player)
	if len(state.golems) < 2 || state.bars >= 2 {
		return
	}
	state.bars++
	writeResourceState(player, state)
	s.notifyTaskProgress(player, wildernessDiary, runeTask)
}

func (s *state) wildernessFished(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID != rawDarkCrabID || !inResourceArea(player) {
		return
	}
	state := readResourceState(player)
	if state.crab {
		return
	}
	state.crab = true
	writeResourceState(player, state)
	s.notifyTaskProgress(player, wildernessDiary, crabTask)
}

func (s *state) wildernessCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || itemID != darkCrabID {
		return
	}
	state := readResourceState(player)
	if !state.crab || !inResourceArea(player) {
		return
	}
	state.crab = false
	writeResourceState(player, state)
	s.completeDiaryTask(player, wildernessDiary, crabTask)
}

func (s *state) wildernessChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	logAmount, _ := payloadInt(payload, "LogAmount")
	if logID != magicLogsID || logAmount <= 0 || !inResourceArea(player) {
		return
	}
	state := readResourceState(player)
	if state.cut {
		return
	}
	state.cut = true
	writeResourceState(player, state)
	s.notifyTaskProgress(player, wildernessDiary, logsTask)
}

func (s *state) wildernessBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || itemID != magicLogsID {
		return
	}
	state := readResourceState(player)
	if !state.cut || !inResourceArea(player) {
		return
	}
	state.cut = false
	writeResourceState(player, state)
	s.completeDiaryTask(player, wildernessDiary, logsTask)
}

// wildernessTaskCompleted resets the cut step, the rune
// sequence and both trios when another Wilderness task newly
// completes (TS diary:task with completed).
func (s *state) wildernessTaskCompleted(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	if player == nil || diary != wildernessDiary {
		return
	}
	state := readResourceState(player)
	if state.cut || len(state.golems) > 0 || state.bars > 0 {
		state.cut, state.golems, state.bars = false, nil, 0
		writeResourceState(player, state)
	}
	trios := readTrios(player)
	if len(trios.hard) > 0 || len(trios.elite) > 0 {
		writeTrios(player, triosState{})
	}
}

// wildernessTaskProgressed resets the cut/rune steps when a
// different Wilderness task progresses.
func (s *state) wildernessTaskProgressed(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	task, _ := payloadString(payload, "Task")
	if player == nil || diary != wildernessDiary {
		return
	}
	state := readResourceState(player)
	clearCut := task != logsTask && state.cut
	clearRune := task != runeTask && (len(state.golems) > 0 || state.bars > 0)
	if !clearCut && !clearRune {
		return
	}
	if clearCut {
		state.cut = false
	}
	if clearRune {
		state.golems, state.bars = nil, 0
	}
	writeResourceState(player, state)
}

// --- Boss trios ---------------------------------------------------

type triosState struct {
	hard  map[string]bool
	elite map[string]bool
}

func readTrios(player *game.Player) triosState {
	state := triosState{hard: map[string]bool{}, elite: map[string]bool{}}
	m, ok := player.GetAttribute(wildernessTriosAttribute).(map[string]any)
	if !ok {
		return state
	}
	for _, key := range stringList(m["hard"]) {
		state.hard[key] = true
	}
	for _, key := range stringList(m["elite"]) {
		state.elite[key] = true
	}
	return state
}

func writeTrios(player *game.Player, state triosState) {
	keys := func(set map[string]bool) []string {
		out := []string{}
		for key := range set {
			out = append(out, key)
		}
		return out
	}
	player.SetAttribute(wildernessTriosAttribute, map[string]any{
		"hard": keys(state.hard), "elite": keys(state.elite),
	})
}

func (s *state) wildernessBossRewarded(payload any) {
	// Go's npc-drops:roll carries Killer; TS's player.
	player := payloadPlayer(payload)
	if player == nil {
		if value, ok := payloadField(payload, "Killer"); ok {
			player, _ = value.(*game.Player)
		}
	}
	if player == nil || player.PrivateArea() != nil {
		return
	}
	npcID, _ := payloadInt(payload, "NpcId")
	if npcID == 0 {
		npcID, _ = payloadInt(payload, "NPCID")
	}
	npc := npcField(payload, "NPC")
	if npcID == 0 && npc != nil {
		npcID = npc.ContentID()
	}
	trio, key := "", ""
	if boss, ok := eliteTrioByID[npcID]; ok {
		trio, key = "elite", boss
	} else if boss, ok := hardTrioByName[npcDefinitionName(npc)]; ok {
		trio, key = "hard", boss
	}
	if trio == "" {
		return
	}
	task := hardTrioTask
	if trio == "elite" {
		task = eliteTrioTask
	}
	if s.hasTask(player, wildernessDiary, task) {
		return
	}
	state := readTrios(player)
	set, other := state.hard, state.elite
	if trio == "elite" {
		set, other = state.elite, state.hard
	}
	if set[key] {
		return
	}
	set[key] = true
	// This task's update is another task's: the other trio
	// starts again.
	for k := range other {
		delete(other, k)
	}
	if len(set) >= 3 {
		for k := range set {
			delete(set, k)
		}
		writeTrios(player, state)
		s.completeDiaryTask(player, wildernessDiary, task)
		return
	}
	writeTrios(player, state)
	s.notifyTaskProgress(player, wildernessDiary, task)
}

// registerWilderness wires the Wilderness + Resource + Trios
// listeners.
func (s *state) registerWilderness(api *plugins.Api) {
	api.PersistAttribute(wildernessResourceAttribute, nil)
	api.PersistAttribute(wildernessTriosAttribute, nil)
	api.OnNpcDeath(s.wildernessNpcDeath)
	api.OnCustomEvent("agility:obstacle", s.wildernessObstacle)
	api.OnCustomEvent("loc-teleports:arrived", s.wildernessEnteredGWD)
	api.OnCombatHitResolved(s.wildernessHitResolved)
	api.OnCustomEvent("woodcutting:ent-logs", s.wildernessEntLogs)
	api.OnCustomEvent("npc-dialogue:line", s.wildernessDialogueLine)
	api.OnCustomEvent("smithing:success", s.wildernessSmithed)
	api.OnCustomEvent("runite-golem:mined", s.wildernessGolemMined)
	api.OnCustomEvent("smelting:success", s.wildernessSmelted)
	api.OnCustomEvent("fishing:success", s.wildernessFished)
	api.OnCustomEvent("cooking:success", s.wildernessCooked)
	api.OnCustomEvent("woodcutting:success", s.wildernessChopped)
	api.OnCustomEvent("firemaking:success", s.wildernessBurned)
	api.OnCustomEvent("diary:task-completed", s.wildernessTaskCompleted)
	api.OnCustomEvent("diary:task-progressed", s.wildernessTaskProgressed)
	api.OnCustomEvent("npc-drops:roll", s.wildernessBossRewarded)
}
