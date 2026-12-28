package quests

import (
	"regexp"
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Garden of Death (GardenOfDeath.Quest.js, 743
// lines, members): recorded stages, the native language
// puzzle and the reading interfaces. Source upstream:
// RSProx capture1692 (rev226), with ids checked against
// the current cache. The words come from "The Garden of
// Death" transcript page (Kasonde, NPC 12256, is the
// transcript speaker); the journal/note/tablet reading
// data is transcribed in gardenofdeath_data.go.
//
// Stages (varbit 14609 of varp 3713): 2 started (journal
// found), 4 journal read, then four dungeons at
// entered/found/read/solved 6/8/10/16, 20/26/28/30,
// 34/36/38/40, 44/46/48/50, 52 last tablet read after
// translating, 54 warning note found, 56 complete.
// Reward: 1 QP and 10,000 Farming XP. Start requires
// 20 Farming (searching the tent at the Kebos Lowlands
// campsite).
//
// The translation puzzle: each stone tablet's words are
// learned by entering meanings on the word-translations
// interface (804); carvings and clue scenery reveal
// which foreign words exist. Solving a dungeon's
// required words advances the stage; fully translating
// every tablet sets varbit 14675.
//
// Gaps (as upstream): unrecorded answer combinations
// wrap tablet text at 75 visible characters instead of
// their native layouts; unrecorded dialogue branches
// stay with the transcript page.

const (
	godPage             = "The Garden of Death"
	godKasondeNPCID     = 12256 // NpcIdentifiers.KASONDE
	godVarp             = 3713
	godVarbit           = 14609
	godFullyVarbit      = 14675
	godFarmingReq       = 20
	godStageStarted     = 2
	godStageComplete    = 56
	godTentID           = 46324 // ObjectIdentifiers.TENT_19
	godCampingEquipID   = 46325 // ObjectIdentifiers.CAMPING_EQUIPMENT_6
	godSecateursID      = 5329  // ItemIdentifiers.SECATEURS
	godMagicSecateursID = 7409  // ItemIdentifiers.MAGIC_SECATEURS
	godJournalItemID    = 27511 // ItemIdentifiers.KASONDES_JOURNAL
	godTranslationsID   = 27513 // ItemIdentifiers.WORD_TRANSLATIONS
	godDirtyNoteID      = 27515 // ItemIdentifiers.DIRTY_NOTE
	godDirtyNote2ID     = 27516 // ItemIdentifiers.DIRTY_NOTE_2
	godDirtyNote3ID     = 27517 // ItemIdentifiers.DIRTY_NOTE_3
	godWarningNoteID    = 27518 // ItemIdentifiers.WARNING_NOTE
	godCompassID        = 27532 // ItemIdentifiers.COMPASS

	godTranslationsGroup = 804
	godTabletGroup       = 748
	godNoteGroup         = 625

	godWordsAttr        = "garden-of-death:translations"
	godSeenWordsAttr    = "garden-of-death:seen-words"
	godVersionAttr      = "garden-of-death:stage-version"
	godLegacyWordsAttr  = "quest.the_garden_of_death.words"
	godFullyAttr        = "garden-of-death:fully-translated"
	godStartHook        = "quest:the-garden-of-death:start"
	godVinesTransformID = 46437
)

// ItemIdentifiers.STONE_TABLET_6..9 and
// ObjectIdentifiers.STONE_TABLE_35..38.
var godTabletItemIDs = []int{27519, 27520, 27521, 27522}
var godTableObjectIDs = []int{46376, 46377, 46378, 46379}
var godTableCoords = [][2]int{{1306, 9885}, {1373, 10014}, {1311, 10018}, {1440, 9816}}

// Searchable scenery object ids (ObjectIdentifiers
// RUBBLE_71, STONE_CHEST_26, VASE_5, HUGE_MUSHROOM_6/8,
// STONE_TABLE_21/29/34).
const (
	godRubbleSearchID     = 46338
	godStoneChestSearchID = 46340
	godVaseSearchID       = 46343
	godMushroomSearchID   = 46345
	godMushroomSearch2ID  = 46347
	godTableSearchWideID  = 46362
	godTableSearchBigID   = 46370
	godTableSearchSmallID = 46375
)

// The cache tgod_vines multi-loc: the transform plus
// ObjectIdentifiers.VINES_23/24/25.
var godVineObjectIDs = map[int]bool{
	godVinesTransformID: true, 46380: true, 46381: true, 46382: true,
}

var (
	godReadStages    = []int{10, 28, 38, 48}
	godFoundStages   = []int{8, 26, 36, 46}
	godEnteredStages = []int{6, 20, 34, 44}
	godSolvedStages  = []int{16, 30, 40, 50}
)

type godDungeon struct {
	bounds   [4]int // minX, maxX, minY, maxY (plane 0)
	hole     [2]int
	ids      []int
	inside   [2]int
	outside  [2]int
	rope     int
	required int
}

// Hole/rope ids are ObjectIdentifiers HOLE_64..67 and
// ROPE_46..49; dungeons 2-4 also answer to their hole
// transform ids.
var godDungeons = []godDungeon{
	{bounds: [4]int{1289, 1325, 9859, 9901}, hole: [2]int{1308, 3467},
		ids: []int{46326}, inside: [2]int{1309, 9869}, outside: [2]int{1309, 3469},
		rope: 46327, required: 4},
	{bounds: [4]int{1354, 1401, 9989, 10039}, hole: [2]int{1364, 3637},
		ids: []int{46434, 46329}, inside: [2]int{1375, 10032}, outside: [2]int{1364, 3636},
		rope: 46330, required: 16},
	{bounds: [4]int{1289, 1325, 9989, 10039}, hole: [2]int{1314, 3617},
		ids: []int{46435, 46332}, inside: [2]int{1296, 10033}, outside: [2]int{1315, 3617},
		rope: 46333, required: 30},
	{bounds: [4]int{1414, 1461, 9809, 9841}, hole: [2]int{1450, 3511},
		ids: []int{46436, 46335}, inside: [2]int{1456, 9824}, outside: [2]int{1449, 3511},
		rope: 46336, required: 40},
}

var godTabletText = []string{
	"Amok miki. Tal toka kemo. Lini toka makt. Tal tlane osto ates ikam.",
	"Siua olkat moki. Olkat moki tal. Kualt olkat tal toka. Moki yoka tlane lini kamat. Silam osto achi ates xali.",
	"Lini kamat kemo. Olkat kemo. Tal toka kemo. Miki xita. Miki achi moki. Miki chua tal. Miki tlane lini. Uitt takam osto tlane tasol.",
	"Miki achi ami. Tlane chua rani miki. Lini antil. Antil tepat. Ami tal. Tal toka ami. Zema-Tal tepat.",
}

// Each accepted meaning is independent: Miki can mean
// both Time and Death.
var godWords = [][2]string{
	{"Osto", "Below/Under/Beneath"}, {"Tlane", "Garden/Plant/Tree/Forest/Wood"},
	{"Tasol", "Structure/Building"}, {"Kamat", "Method/Process"}, {"Moki", "Need/Require"},
	{"Amok", "Little/Small/Few"}, {"Miki", "Time/Death/Die/Kill"}, {"Tal", "Life/Soul"},
	{"Toka", "Vessel/Container/Holder"}, {"Kemo", "Yes/Success/Right/Correct"},
	{"Lini", "Move/Transfer/Send/Deliver"},
	{"Makt", "North"}, {"Ates", "Lake/Pond/Water"}, {"Ikam", "Island"},
	{"Siua", "Big/Many/Lots/Plenty"}, {"Olkat", "Body"}, {"Kualt", "Feed/Food/Eat"},
	{"Yoka", "Knowledge/Mind"}, {"Silam", "West"}, {"Achi", "Poison"},
	{"Xali", "Earth/Land/Ground"},
	{"Xita", "Arrive/Here"}, {"Chua", "Create/Build/Make"}, {"Uitt", "South"},
	{"Takam", "East"}, {"Ami", "No/Failure/Wrong/Incorrect"}, {"Rani", "Dark/Moon"},
	{"Antil", "Home"}, {"Tepat", "Fire/Destroy/Break"}, {"Ehke", "Air/Wind"},
	{"Ayak", "Animal/Creature"}, {"Ralo", "Light/Sun"},
}

var godInitialWords = []string{
	"below", "under", "garden", "structure", "building",
	"method", "process", "need", "require",
}

var godRequiredWords = [][]string{
	{"Ikam", "Ates", "Miki", "Toka", "Makt"},
	{"Silam", "Achi", "Olkat", "Kualt", "Xali"},
	{"Chua", "Kemo", "Ami", "Lini", "Xita", "Takam", "Uitt"},
	{"Amok", "Siua", "Ralo", "Rani", "Tal", "Miki", "Yoka", "Antil", "Ehke", "Tepat"},
}

var godContextWords = [][]string{
	{"Little", "time", "Soul", "vessel", "success", "Send", "vessel", "north", "Life", "garden", "below", "water", "island"},
	{"Many", "body", "needed", "Body", "need", "life", "Feed", "body", "soul", "vessel", "Need", "knowledge", "garden", "transfer", "method", "West", "below", "poison", "water", "land"},
	{"Transfer", "method", "success", "Body", "success", "Soul", "vessel", "success", "Time", "arrived", "Death", "poison", "needed", "Death", "create", "life", "Death", "garden", "deliver", "South", "east", "below", "forest", "building"},
	{"Death", "poison", "fail", "Plant", "create", "dark", "death", "Send", "home", "Home", "destroyed", "No", "life", "Soul", "vessel", "fail", "Zema-Tal", "destroyed"},
}

var godContextBase = map[string]string{
	"needed": "need", "arrived": "arrive", "destroyed": "destroy", "fail": "failure",
}

// Carving reading interfaces, in carving order.
var godCarvingGroups = []int{105, 803, 800, 793, 797, 795, 801, 802, 792, 794, 799, 796, 791, 798}

// ItemIdentifiers.WOOD_CARVING{,_2.._14} (27532 is the
// compass, between carvings 9 and 10).
var godCarvingItemIDs = []int{
	27523, 27524, 27525, 27526, 27527, 27528, 27529,
	27530, 27531, 27533, 27534, 27535, 27536, 27537,
}

var godCarvingWords = [][]string{
	{"Ikam"}, {"Ates"}, {"Silam"}, {"Achi"}, {"Ayak", "Ehke", "Tepat"},
	{"Chua"}, {"Kemo"}, {"Ami"}, {"Lini"}, {"Amok"}, {"Siua"},
	{"Ralo", "Rani"}, {"Ehke", "Tepat"}, {"Tal", "Miki", "Yoka"},
}

// Cache tgod_* display-only clue items.
const (
	godClueHourglassID  = 27538
	godClueHomeTabletID = 27539
	godClueBodyRuneID   = 27541
	godClueCompostID    = 27542
)

var godSceneryTypeByID = map[int]string{
	godRubbleSearchID:     "rubble",
	godStoneChestSearchID: "chest",
	godVaseSearchID:       "vase",
	godMushroomSearchID:   "mushroom",
	godMushroomSearch2ID:  "mushroom",
	godTableSearchWideID:  "table",
	godTableSearchBigID:   "table",
	godTableSearchSmallID: "table",
}

type godClueReward struct {
	text     string
	item     int // 0 when the clue is display-only
	model    int // display item for a contents statement
	contents *godClueReward
}

// Clue rewards by dungeon (1-based), scenery type and
// sibling index within the dungeon, in placement order.
// Wood carving ids are ItemIdentifiers.WOOD_CARVING*.
var godOtherRewards = map[int]map[string][]godClueReward{
	1: {
		"table": {
			{text: "You search the table and find a carving. You take it.", item: 27523},
			{text: "You search the table and find a carving. You take it.", item: 27524},
		},
		"vase": {
			{text: "You find a note next to the vase. You take it.", item: godDirtyNoteID},
		},
		"chest": {
			{text: "The chest contains some hourglasses. A label on the chest reads 'Miki Toka'.", model: godClueHourglassID},
		},
	},
	2: {
		"table": {
			{text: "You search the table and find a carving. You take it.", item: 27525},
		},
		"vase": {
			{text: "You find a carving next to the vase. You take it.", item: 27526},
			{text: "The vase seems to contain some very old compost. A label on the vase reads 'Tlane Kualt'.", model: godClueCompostID},
		},
		"chest": {
			{text: "The chest contains some body runes. A label on the chest reads 'Olkat'.", model: godClueBodyRuneID},
		},
		"rubble": {
			{text: "You search the rubble and find a carving. You take it.", item: 27527},
		},
	},
	3: {
		"table": {
			{text: "You search the table and find a carving. You take it.", item: 27528},
			{text: "You search the table and find a carving. You take it.", item: 27529},
		},
		"vase": {
			{text: "You find a carving next to the vase. You take it.", item: 27530},
		},
		"chest": {
			{text: "You search the chest and find a compass. You take it.", item: godCompassID},
		},
		"mushroom": {
			{text: "You find a carving next to the mushroom. You take it.", item: 27531},
		},
	},
	4: {
		"table": {
			{text: "You search the table and find a carving. You take it.", item: 27533},
			{text: "You search the table and find a carving. You take it.", item: 27536},
		},
		"vase": {
			{text: "You find a carving next to the vase. You take it.", item: 27537},
		},
		"chest": {
			{text: "You search the chest and find a carving. You take it.", item: 27535,
				contents: &godClueReward{
					text:  "The chest contains what look to be home teleport tablets. A label on the chest reads 'Antil'.",
					model: godClueHomeTabletID,
				}},
		},
		"rubble": {
			{text: "You search the rubble and find a carving. You take it.", item: 27534},
			{text: "You search the rubble and find a note. You take it.", item: godDirtyNote3ID},
		},
	},
}

type gardenOfDeath struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// Transient per-player state (never persisted):
	// which reading interface is open, the owner-only
	// searchable scenery, and a travel/cut token.
	opened       map[*game.Player]string
	ownedScenery map[*game.Player][]*game.GameObject
	pending      map[*game.Player]*godPending
}

type godPending struct{ id int }

func (g *gardenOfDeath) advance(p *game.Player, stage int) {
	if g.quest.GetStage(p) < stage {
		g.quest.SetStage(p, stage)
	}
}

func godHasSecateurs(p *game.Player) bool {
	if p81Has(p, godSecateursID, 1) || p81Has(p, godMagicSecateursID, 1) {
		return true
	}
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == godMagicSecateursID
}

// translations is the player's known meanings: the
// initial words plus the persisted discoveries.
func (g *gardenOfDeath) translations(p *game.Player) map[string]bool {
	known := map[string]bool{}
	for _, word := range godInitialWords {
		known[word] = true
	}
	if stored, ok := p.GetAttribute(godWordsAttr).(string); ok {
		for _, word := range strings.Split(stored, "|") {
			if word != "" {
				known[word] = true
			}
		}
	}
	return known
}

func godMeaningFor(word [2]string, known map[string]bool) []string {
	var out []string
	for _, meaning := range strings.Split(word[1], "/") {
		if known[strings.ToLower(meaning)] {
			out = append(out, meaning)
		}
	}
	return out
}

func godWordNamed(name string) ([2]string, bool) {
	for _, word := range godWords {
		if word[0] == name {
			return word, true
		}
	}
	return [2]string{}, false
}

// statement shows a statement (or item statement) box
// and runs after once the player continues past it.
// Capture1692 sends message_game(type=mesbox) as well
// as the native dialogue text.
func godStatement(p *game.Player, text string, itemID int, after func()) {
	p.SendMessage(strings.ReplaceAll(text, "<br>", " "))
	var steps []p85Step
	if itemID != 0 {
		steps = append(steps, p85ItemStatement(itemID, text))
	} else {
		steps = append(steps, p85Statement(text))
	}
	if after != nil {
		steps = append(steps, p85Act(func(*game.Player) { after() }))
	}
	p85Play(p, steps)
}

func (g *gardenOfDeath) give(p *game.Player, itemID int, text string, after func()) bool {
	if p81Has(p, itemID, 1) {
		godStatement(p, "You search, but find nothing of interest.", 0, nil)
		return false
	}
	if p81FreeSlots(p) < 1 {
		godStatement(p, "You don't have enough room to take it.", 0, nil)
		return false
	}
	p81Give(p, itemID, 1)
	game.SendSoundEffect(p, 2582, 1, 0, 1)
	godStatement(p, text, itemID, after)
	return true
}

func godDungeonIndexAt(x, y int) int {
	for i, dungeon := range godDungeons {
		if x >= dungeon.bounds[0] && x <= dungeon.bounds[1] &&
			y >= dungeon.bounds[2] && y <= dungeon.bounds[3] {
			return i
		}
	}
	return -1
}

func (g *gardenOfDeath) clearScenery(p *game.Player) {
	g.mu.Lock()
	objects := g.ownedScenery[p]
	delete(g.ownedScenery, p)
	g.mu.Unlock()
	if manager := g.api.GetObjectManager(); manager != nil {
		for _, object := range objects {
			manager.Deregister(object, true)
		}
	}
}

func (g *gardenOfDeath) syncScenery(p *game.Player) {
	g.clearScenery(p)
	manager := g.api.GetObjectManager()
	if manager == nil {
		return
	}
	stage := g.quest.GetStage(p)
	var objects []*game.GameObject
	for _, spot := range godSearchableScenery {
		dungeon := godDungeonIndexAt(spot.x, spot.y)
		if dungeon < 0 || stage < godReadStages[dungeon] {
			continue
		}
		object := game.NewGameObject(spot.id,
			game.Location{X: spot.x, Y: spot.y, Z: 0}, spot.shape, spot.face, nil)
		object.SetOwner(p)
		manager.Register(object, true)
		objects = append(objects, object)
	}
	g.mu.Lock()
	g.ownedScenery[p] = objects
	g.mu.Unlock()
}

// travel plays the climb/squeeze animation, then places
// the player a tick later (upstream's CountdownTask).
func (g *gardenOfDeath) travel(p *game.Player, to [2]int, animation int, after func()) {
	g.mu.Lock()
	if g.pending[p] != nil {
		g.mu.Unlock()
		return
	}
	token := &godPending{}
	g.pending[p] = token
	g.mu.Unlock()
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.PerformAnimation(animation, 0)
	g.rt.p81Later(token, 1, func() {
		g.mu.Lock()
		current := g.pending[p] == token
		if current {
			delete(g.pending, p)
		}
		g.mu.Unlock()
		if !current {
			return
		}
		p81Move(p, game.Location{X: to[0], Y: to[1], Z: 0})
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if after != nil {
			after()
		}
	})
}

func (g *gardenOfDeath) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, location := event.Player, event.Location
	stage := g.quest.GetStage(p)
	option := p81OptionOf(event)
	if event.ObjectID == godTentID && location.X == 1313 && location.Y == 3469 {
		event.Handled = true
		if !g.quest.IsStarted(p) {
			if p.Skills().MaxLevel(game.SkillFarming) < godFarmingReq {
				p.SendMessage("You need a Farming level of 20 to start this quest.")
				return
			}
			if p81FreeSlots(p) < 1 {
				godStatement(p, "You don't have enough inventory space.", 0, nil)
				return
			}
			g.rt.startTranscript(p, godKasondeNPCID, godPage,
				"starting-the-quest-searching-the-tent", nil)
		} else if !p81Has(p, godJournalItemID, 1) {
			g.give(p, godJournalItemID, "You search the tent and find a journal. You take it.", nil)
		}
		return
	}
	if event.ObjectID == godCampingEquipID &&
		location.X >= 1300 && location.X <= 1320 &&
		location.Y >= 3460 && location.Y <= 3480 {
		event.Handled = true
		g.rt.startTranscript(p, godKasondeNPCID, godPage,
			"starting-the-quest-searching-the-camping-equipment", nil)
		return
	}
	for dungeon, def := range godDungeons {
		matched := false
		for _, id := range def.ids {
			if event.ObjectID == id {
				matched = true
			}
		}
		if !matched || location.X != def.hole[0] || location.Y != def.hole[1] {
			continue
		}
		event.Handled = true
		if stage < def.required {
			p.SendMessage("You have no reason to go down there.")
			return
		}
		if dungeon > 0 && stage < godEnteredStages[dungeon] {
			g.advance(p, godEnteredStages[dungeon]-2)
		}
		entered := godEnteredStages[dungeon]
		g.travel(p, def.inside, 827, func() { g.advance(p, entered) })
		return
	}
	if godVineObjectIDs[event.ObjectID] && location.X == 1375 && location.Y == 10024 {
		event.Handled = true
		if stage < 20 {
			return
		}
		if option == "inspect" || option == "search" {
			if !p81Has(p, godDirtyNote2ID, 1) {
				if g.give(p, godDirtyNote2ID, "You spot a note on the floor near the vines. You take it.", nil) {
					g.advance(p, 22)
				}
			} else {
				godStatement(p, "You search, but find nothing of interest.", 0, nil)
			}
			return
		}
		if stage < 24 {
			g.cutVines(p)
			return
		}
		p.SendMessage("You squeeze through the vines.")
		to := [2]int{1375, 10025}
		if p.Location().Y > 10024 {
			to = [2]int{1375, 10023}
		}
		g.travel(p, to, 839, nil)
		return
	}
	for table, objectID := range godTableObjectIDs {
		if event.ObjectID != objectID ||
			location.X != godTableCoords[table][0] ||
			location.Y != godTableCoords[table][1] {
			continue
		}
		event.Handled = true
		if stage < godEnteredStages[table] {
			return
		}
		if g.give(p, godTabletItemIDs[table], "You search the table and find a stone tablet. You take it.", nil) {
			g.advance(p, godFoundStages[table])
		}
		return
	}
	// Searchable clue scenery, tied to its placement.
	spotType, isScenery := godSceneryTypeByID[event.ObjectID]
	if !isScenery {
		return
	}
	area := godDungeonIndexAt(location.X, location.Y)
	if area < 0 || stage < godReadStages[area] {
		return
	}
	// The placement must be a recorded spot of this type.
	placed := false
	for _, spot := range godSearchableScenery {
		if spot.x == location.X && spot.y == location.Y &&
			godSceneryTypeByID[spot.id] == spotType {
			placed = true
		}
	}
	if !placed {
		return
	}
	event.Handled = true
	var siblings []godScenerySpot
	for _, spot := range godSearchableScenery {
		if godSceneryTypeByID[spot.id] == spotType &&
			godDungeonIndexAt(spot.x, spot.y) == area {
			siblings = append(siblings, spot)
		}
	}
	index := -1
	for i, spot := range siblings {
		if spot.x == location.X && spot.y == location.Y {
			index = i
		}
	}
	rewards := godOtherRewards[area+1][spotType]
	if index < 0 || index >= len(rewards) {
		godStatement(p, "You search, but find nothing of interest.", 0, nil)
		return
	}
	reward := rewards[index]
	if reward.item != 0 {
		var inspectContents func()
		if reward.contents != nil {
			contents := reward.contents
			inspectContents = func() { godStatement(p, contents.text, contents.model, nil) }
		}
		if p81Has(p, reward.item, 1) && inspectContents != nil {
			inspectContents()
		} else {
			g.give(p, reward.item, reward.text, inspectContents)
		}
		return
	}
	godStatement(p, reward.text, reward.model, nil)
}

func (g *gardenOfDeath) cutVines(p *game.Player) {
	if stage := g.quest.GetStage(p); stage < 22 || stage >= 24 {
		return
	}
	if !godHasSecateurs(p) {
		p.SendMessage("You need some secateurs to cut through these vines.")
		return
	}
	g.mu.Lock()
	if g.pending[p] != nil {
		g.mu.Unlock()
		return
	}
	token := &godPending{}
	g.pending[p] = token
	g.mu.Unlock()
	p.PerformAnimation(2275, 0)
	game.SendSoundEffect(p, 2440, 1, 0, 1)
	g.rt.p81Later(token, 3, func() {
		g.mu.Lock()
		current := g.pending[p] == token
		if current {
			delete(g.pending, p)
		}
		g.mu.Unlock()
		if !current {
			return
		}
		g.advance(p, 24)
		godStatement(p, "You cut through the vines.", 0, nil)
	})
}

func (g *gardenOfDeath) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if godVineObjectIDs[event.ObjectID] &&
		(event.ItemID == godSecateursID || event.ItemID == godMagicSecateursID) {
		event.Handled = true
		g.cutVines(event.Player)
	}
}

// rope claims the dungeon exit ropes from Ladders.
func (g *gardenOfDeath) rope(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	for _, dungeon := range godDungeons {
		if dungeon.rope == request.ObjectID {
			request.Handled = true
			g.travel(request.Player, dungeon.outside, 828, nil)
			return
		}
	}
}

// visibleWords is the foreign words the translations
// interface lists: the first dungeon's words always,
// later dungeons' once their tablet is read, plus any
// word a carving has revealed.
func (g *gardenOfDeath) visibleWords(p *game.Player) [][2]string {
	dungeon := -1
	for i, stage := range godReadStages {
		if g.quest.GetStage(p) >= stage {
			dungeon = i
		}
	}
	seen := map[string]bool{}
	if stored, ok := p.GetAttribute(godSeenWordsAttr).(string); ok {
		for _, word := range strings.Split(stored, "|") {
			seen[word] = true
		}
	}
	limit := []int{0, 14, 21, 29, 32}[dungeon+1]
	var out [][2]string
	for i, word := range godWords {
		if i < limit || seen[word[0]] {
			out = append(out, word)
		}
	}
	return out
}

func (g *gardenOfDeath) setOpened(p *game.Player, what string) {
	g.mu.Lock()
	if what == "" {
		delete(g.opened, p)
	} else {
		g.opened[p] = what
	}
	g.mu.Unlock()
}

func (g *gardenOfDeath) openedAs(p *game.Player) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.opened[p]
}

func (g *gardenOfDeath) openTranslations(p *game.Player) {
	if !p81Has(p, godTranslationsID, 1) {
		return
	}
	g.advance(p, 14)
	g.setOpened(p, "translations")
	known := g.translations(p)
	var text strings.Builder
	for _, word := range g.visibleWords(p) {
		meanings := godMeaningFor(word, known)
		shown := "???"
		if len(meanings) > 0 {
			shown = strings.Join(meanings, "/")
		}
		text.WriteString(word[0] + " - " + shown + "<br>")
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(godTranslationsGroup)
		sender.SendClientScript(6945, game.ClientScriptString(text.String()))
	}
}

// godPromptSender is the enter-input prompt surface.
type godPromptSender interface {
	SendEnterInputPrompt(title string)
}

func (g *gardenOfDeath) promptTranslation(p *game.Player) {
	if !p81Has(p, godTranslationsID, 1) || g.quest.GetStage(p) < 14 {
		return
	}
	g.setOpened(p, "")
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{
		Execute: func(input string) { g.translate(p, input) },
	})
	if sender, ok := p.Session.(godPromptSender); ok && sender != nil {
		sender.SendEnterInputPrompt("Enter a possible translation for a word you've found:")
	}
}

func (g *gardenOfDeath) translate(p *game.Player, input string) {
	if !p81Has(p, godTranslationsID, 1) || g.quest.GetStage(p) < 14 {
		return
	}
	answer := strings.ToLower(strings.TrimSpace(input))
	var word [2]string
	found := false
	for _, candidate := range godWords {
		for _, meaning := range strings.Split(strings.ToLower(candidate[1]), "/") {
			if meaning == answer {
				word, found = candidate, true
			}
		}
	}
	if !found {
		godStatement(p, "You can't think of any suitable translations for that word.", 0,
			func() { g.askAgain(p) })
		return
	}
	visible := false
	for _, candidate := range g.visibleWords(p) {
		if candidate == word {
			visible = true
		}
	}
	if !visible {
		godStatement(p, "You feel like that word has potential, but you can't think of any suitable translations for it at the moment.", 0,
			func() { g.askAgain(p) })
		return
	}
	known := g.translations(p)
	if known[answer] {
		godStatement(p, "You've already discovered that translation.", 0,
			func() { g.askAgain(p) })
		return
	}
	known[answer] = true
	learned := make([]string, 0, len(known))
	for meaning := range known {
		learned = append(learned, meaning)
	}
	sort.Strings(learned)
	p.SetAttribute(godWordsAttr, strings.Join(learned, "|"))
	dungeon := -1
	for i, stage := range godReadStages {
		if g.quest.GetStage(p) >= stage {
			dungeon = i
		}
	}
	solved := false
	if dungeon >= 0 && g.quest.GetStage(p) < godSolvedStages[dungeon] {
		solved = true
		for _, name := range godRequiredWords[dungeon] {
			required, _ := godWordNamed(name)
			if len(godMeaningFor(required, known)) == 0 {
				solved = false
			}
		}
	}
	if solved {
		g.advance(p, godSolvedStages[dungeon])
	}
	game.SendSoundEffect(p, 2671, 1, 0, 1)
	label := strings.ToUpper(answer[:1]) + answer[1:]
	godStatement(p, "You've discovered a new translation:<br>"+label+" = "+word[0], 0, func() {
		if solved {
			game.SendSoundEffect(p, 2655, 1, 0, 1)
			godStatement(p, "You feel that you've translated enough words to read some of the text on the stone tablet.", 0, nil)
		} else if !g.fullyTranslated(p) {
			g.askAgain(p)
		}
	})
}

func (g *gardenOfDeath) askAgain(p *game.Player) {
	g.api.SendMultiChatboxPrompt(p, "Attempt another translation?",
		"Yes.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			g.promptTranslation(player)
		}),
		"No.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			if sender := p81SenderOf(player); sender != nil {
				sender.SendInterfaceRemoval()
			}
		}))
}

// fullyTranslated reports (once) that every tablet word
// is understood, setting the fully-translated varbit.
func (g *gardenOfDeath) fullyTranslated(p *game.Player) bool {
	if p81Attr(p, godFullyAttr) != 0 {
		return false
	}
	known := g.translations(p)
	for _, words := range godContextWords {
		for _, word := range words {
			if word == "Zema-Tal" {
				continue
			}
			base := godContextBase[strings.ToLower(word)]
			if base == "" {
				base = strings.ToLower(word)
			}
			if !known[base] {
				return false
			}
		}
	}
	p.SetAttribute(godFullyAttr, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(godFullyVarbit, 1)
	}
	godStatement(p, "You feel that you've translated enough words to fully understand all of the stone tablets!", 0, nil)
	return true
}

var godTabletTokenPattern = regexp.MustCompile(`[A-Za-z]+(?:-[A-Za-z]+)?`)

// translatedTablet renders a tablet's text with the
// known meanings substituted: green where the meaning
// is the contextual one, blue where another accepted
// meaning stands in.
func godTranslatedTablet(index int, known map[string]bool) string {
	position := 0
	return godTabletTokenPattern.ReplaceAllStringFunc(godTabletText[index], func(token string) string {
		expected := godContextWords[index][position]
		position++
		var word [2]string
		found := false
		for _, candidate := range godWords {
			if strings.EqualFold(candidate[0], token) {
				word, found = candidate, true
			}
		}
		if !found {
			return token
		}
		meanings := godMeaningFor(word, known)
		if len(meanings) == 0 {
			return token
		}
		base := godContextBase[strings.ToLower(expected)]
		if base == "" {
			base = strings.ToLower(expected)
		}
		correct := false
		for _, meaning := range meanings {
			if strings.ToLower(meaning) == base {
				correct = true
			}
		}
		text := meanings[0]
		colour := "32b5ff"
		if correct {
			text = expected
			colour = "33cc59"
		}
		if token[0] >= 'A' && token[0] <= 'Z' {
			text = strings.ToUpper(text[:1]) + text[1:]
		} else {
			text = strings.ToLower(text)
		}
		return "<col=" + colour + ">" + text + "</col>"
	})
}

// shortcut: unrecorded answer combinations wrap at 75
// visible characters; add their native layouts when
// captured (upstream's note).
func godWrapTablet(text string) []string {
	var lines []string
	line := ""
	for _, word := range strings.Split(text, " ") {
		visible := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(line+" "+word, "")
		if len(strings.TrimSpace(visible)) > 75 {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func (g *gardenOfDeath) readTablet(p *game.Player, index int) {
	if g.quest.GetStage(p) < godFoundStages[index] || !p81Has(p, godTabletItemIDs[index], 1) {
		return
	}
	g.advance(p, godReadStages[index])
	if index == 3 && g.quest.GetStage(p) >= 50 {
		g.advance(p, 52)
	}
	g.syncScenery(p)
	opened := "tablet"
	if index == 0 && !p81Has(p, godTranslationsID, 1) {
		opened = "first-tablet"
	} else if index == 3 && g.quest.GetStage(p) >= 52 && !p81Has(p, godWarningNoteID, 1) {
		opened = "last-tablet"
	}
	g.setOpened(p, opened)
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	known := g.translations(p)
	sender.SendInterface(godTabletGroup)
	learned := map[string]bool{}
	for meaning := range known {
		initial := false
		for _, word := range godInitialWords {
			if word == meaning {
				initial = true
			}
		}
		if !initial {
			learned[meaning] = true
		}
	}
	var captured *godTabletLayout
	for i := range godTabletLayouts {
		layout := &godTabletLayouts[i]
		if layout.tablet != index || len(learned) != len(layout.answers) {
			continue
		}
		match := true
		for _, answer := range layout.answers {
			if !known[answer] {
				match = false
			}
		}
		if match {
			captured = layout
		}
	}
	if captured != nil {
		for child, text := range captured.lines {
			sender.SendString(text, (godTabletGroup<<16)|child)
		}
		return
	}
	for child := 3; child <= 13; child++ {
		sender.SendString("", (godTabletGroup<<16)|child)
	}
	original := godWrapTablet(godTabletText[index])
	var translated []string
	if g.quest.GetStage(p) >= 12 {
		translated = godWrapTablet(godTranslatedTablet(index, known))
	}
	extra := 0
	if len(translated) > 0 {
		extra = 1
	}
	start := 3 + (11-len(original)-len(translated)-extra)/2
	for line, text := range original {
		sender.SendString(text, (godTabletGroup<<16)|(start+line))
	}
	for line, text := range translated {
		sender.SendString(text, (godTabletGroup<<16)|(start+len(original)+1+line))
	}
}

func (g *gardenOfDeath) handleItem(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !g.quest.IsStarted(event.Player) {
		return
	}
	p, itemID := event.Player, event.ItemID
	switch {
	case itemID == godJournalItemID:
		event.Handled = true
		g.advance(p, 4)
		g.rt.openBook(p, "Kasonde's Journal", godJournalPages, nil)
	case itemID == godTranslationsID:
		event.Handled = true
		g.openTranslations(p)
	case itemID == godWarningNoteID:
		event.Handled = true
		if g.quest.GetStage(p) < 54 || !p81Has(p, godWarningNoteID, 1) {
			return
		}
		g.setOpened(p, "warning")
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterface(godNoteGroup)
			sender.SendClientScript(418,
				game.ClientScriptString(""), game.ClientScriptString(godWarningNote))
		}
	case itemID == godCompassID:
		event.Handled = true
		godStatement(p, "Rather than the usual labels, the compass points are instead marked as 'Makt', 'Uitt', 'Takam' and 'Silam'.", godCompassID, nil)
	default:
		for index, tabletID := range godTabletItemIDs {
			if itemID == tabletID {
				event.Handled = true
				g.readTablet(p, index)
				return
			}
		}
		for note, noteID := range []int{godDirtyNoteID, godDirtyNote2ID, godDirtyNote3ID} {
			if itemID == noteID {
				event.Handled = true
				if !p81Has(p, itemID, 1) {
					return
				}
				g.setOpened(p, "dirty-note")
				if sender := p81SenderOf(p); sender != nil {
					sender.SendInterface(godNoteGroup)
					sender.SendClientScript(418,
						game.ClientScriptString(""), game.ClientScriptString(godDirtyNotes[note]))
				}
				return
			}
		}
		for carving, carvingID := range godCarvingItemIDs {
			if itemID == carvingID {
				event.Handled = true
				seen := map[string]bool{}
				var order []string
				if stored, ok := p.GetAttribute(godSeenWordsAttr).(string); ok && stored != "" {
					for _, word := range strings.Split(stored, "|") {
						if !seen[word] {
							seen[word] = true
							order = append(order, word)
						}
					}
				}
				for _, word := range godCarvingWords[carving] {
					if !seen[word] {
						seen[word] = true
						order = append(order, word)
					}
				}
				p.SetAttribute(godSeenWordsAttr, strings.Join(order, "|"))
				if sender := p81SenderOf(p); sender != nil {
					sender.SendInterface(godCarvingGroups[carving])
				}
				return
			}
		}
	}
}

func (g *gardenOfDeath) handleClosed(payload any) {
	var event game.InterfaceClosedEvent
	switch closed := payload.(type) {
	case game.InterfaceClosedEvent:
		event = closed
	case *game.InterfaceClosedEvent:
		if closed == nil {
			return
		}
		event = *closed
	default:
		return
	}
	p := event.Player
	if p == nil {
		return
	}
	open := g.openedAs(p)
	if open == "" {
		return
	}
	if event.InterfaceID == godTabletGroup {
		g.setOpened(p, "")
		if open == "first-tablet" && !p81Has(p, godTranslationsID, 1) {
			g.rt.startTranscript(p, godKasondeNPCID, godPage,
				"the-first-dungeon-reading-the-stone-tablet", nil)
		} else if open == "last-tablet" && !p81Has(p, godWarningNoteID, 1) {
			g.rt.startTranscript(p, godKasondeNPCID, godPage,
				"the-fourth-dungeon-reading-the-stone-tablet-after-translating-it", nil)
		}
		return
	}
	if event.InterfaceID == godNoteGroup {
		g.setOpened(p, "")
		if open == "warning" && g.quest.GetStage(p) == 54 {
			g.quest.Complete(p, CompleteOptions{})
			g.rt.p81Later(p, 3, func() {
				godStatement(p, "Although you've now discovered the fate of the Old Ones, you feel that there could be more to find. Perhaps you should continue exploring and see if you can fully translate the stone tablets.", 0, nil)
			})
		}
	}
}

func (g *gardenOfDeath) handleButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.ButtonID != (godTranslationsGroup<<16)|5 {
		return false
	}
	if g.openedAs(event.Player) != "translations" {
		return false
	}
	event.Handled = true
	g.promptTranslation(event.Player)
	return true
}

func (g *gardenOfDeath) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != godKasondeNPCID {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "OooLjQ":
		return p81Answer(!godHasSecateurs(p))
	case "ChpYRu":
		return p81Answer(godHasSecateurs(p))
	case "98t8-D":
		return p81Answer(p81FreeSlots(p) < 1)
	case "Gy9FwW":
		return p81Answer(p81FreeSlots(p) > 0)
	}
	return nil
}

func (g *gardenOfDeath) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == godKasondeNPCID && event.Hook == godStartHook &&
		g.quest.GetStage(event.Player) == 0 {
		g.quest.SetStage(event.Player, godStageStarted)
	}
}

func (g *gardenOfDeath) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != godKasondeNPCID {
		return
	}
	items := map[string]int{
		"FLIJGW": godJournalItemID,
		"8YLvcl": godSecateursID,
		"fBeqSs": godTranslationsID,
		"YBLHVE": godWarningNoteID,
	}
	itemID, ok := items[event.StepID]
	if !ok {
		return
	}
	event.Handled = true
	if g.give(event.Player, itemID, event.Text, nil) {
		if itemID == godTranslationsID {
			g.advance(event.Player, 12)
		}
		if itemID == godWarningNoteID {
			g.advance(event.Player, 54)
		}
	}
}

func (g *gardenOfDeath) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	legacy := p.GetAttribute(godLegacyWordsAttr)
	if p81Attr(p, godVersionAttr) == 0 {
		stage := g.quest.GetStage(p)
		if stage > 0 && stage <= 7 && (stage%2 == 1 || legacy != nil) {
			g.quest.SetStage(p, []int{0, 2, 4, 16, 30, 40, 50, 56}[stage])
		}
		if bits := attrInt(legacy); bits > 0 {
			oldWords := []string{"island", "water", "time", "vessel", "garden", "north", "west", "poison", "animal", "body", "food", "earth", "air", "fire", "make", "yes", "no", "move", "arrive", "east", "south", "few", "big", "sun", "moon", "life", "mind", "home"}
			var words []string
			for i, word := range oldWords {
				if bits&(1<<i) != 0 {
					words = append(words, word)
				}
			}
			p.SetAttribute(godWordsAttr, strings.Join(words, "|"))
		}
		p.SetAttribute(godVersionAttr, 1)
	}
	g.syncScenery(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(godFullyVarbit, p81Attr(p, godFullyAttr))
	}
	g.rt.refreshQuestList(p, false)
}

func (g *gardenOfDeath) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	g.clearScenery(p)
	g.setOpened(p, "")
	g.mu.Lock()
	token := g.pending[p]
	delete(g.pending, p)
	g.mu.Unlock()
	if token != nil {
		g.rt.p81Cancel(token)
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
}

func (g *gardenOfDeath) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= godStageComplete {
		return []string{
			"<str>I discovered the fate of the Old Ones and Kasonde's warning.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= 4 {
		return []string{
			"I found and read Kasonde's journal.",
			"I should explore the ancient ruins and translate the stone tablets.",
		}
	}
	if stage >= godStageStarted {
		return []string{"I found Kasonde's journal. I should read it."}
	}
	return []string{
		"I can start this quest by searching the Tent at the campsite in the southern Kebos Lowlands.",
		"I need level 20 Farming.",
	}
}

func godReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillFarming, 10000)
}

func registerGardenOfDeath(rt *runtime, api *plugins.Api) *gardenOfDeath {
	g := &gardenOfDeath{
		rt: rt, api: api,
		opened:       map[*game.Player]string{},
		ownedScenery: map[*game.Player][]*game.GameObject{},
		pending:      map[*game.Player]*godPending{},
	}
	api.PersistAttribute(godLegacyWordsAttr)
	api.PersistAttribute(godVersionAttr, 0)
	api.PersistAttribute(godWordsAttr, "")
	api.PersistAttribute(godSeenWordsAttr, "")
	api.PersistAttribute(godFullyAttr, 0)
	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_garden_of_death",
		Name:            godPage,
		VarpID:          godVarp,
		VarbitID:        godVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(godStageStarted),
		CompletionValue: intPtr(godStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillFarming, Amount: 10000, Label: "Farming"},
		},
		BuildJournal: g.journal,
		OnReward:     godReward,
	})
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnObjectInteraction(g.handleObject)
	api.OnItemOnObject(g.handleItemOnObject, nil)
	api.OnItemAction(g.handleItem)
	api.OnCustomEvent("ladders:climb", g.rope)
	api.OnInterfaceActionButton([]int{(godTranslationsGroup << 16) | 5}, g.handleButton)
	api.OnCustomEvent(game.InterfaceClosedEventName, g.handleClosed)
	boundaries := make([]game.Boundary, 0, len(godDungeons))
	for _, dungeon := range godDungeons {
		boundaries = append(boundaries, game.NewBoundary(
			dungeon.bounds[0], dungeon.bounds[1],
			dungeon.bounds[2], dungeon.bounds[3], 0))
	}
	ruins := game.NewArea("The Garden of Death ruins", boundaries)
	ruins.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		player.SendMessage("An ancient magical force blocks your teleport.")
		no := false
		return &no
	}
	api.RegisterArea(ruins)
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(g.handleLogout)
	return g
}
