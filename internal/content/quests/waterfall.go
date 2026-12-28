package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Waterfall Quest (WaterfallQuest.Quest.js, 1,321
// lines). Words come from the "Waterfall Quest"
// transcript page (Hudon's post-quest page for his
// standard dialogue); this file supplies variant
// selection, prose conditions, the start hook and the
// whole mandatory route: log raft to Hudon, swim/roped
// rock/dead tree/barrel downstream, Hadley bookcase +
// Book on Baxtorian, Tree Gnome Village key/gate/Golrie,
// Glarial's tombstone restricted-items rule, tomb chest
// and coffin, waterfall ledge door (amulet worn),
// dungeon crate key and locked doors, six pillars,
// statue, and Glarial's urn on the Chalice of Eternity.
// Travel beats use the captured fade overlay 174/script
// 948 and messagebox 229 through the scenes factory; no
// camera moves are invented. Journal and book text are
// transcribed from the upstream capture notes.

const (
	wfPage      = "Waterfall Quest"
	wfVarp      = 65
	wfStartHook = "quest:waterfall-quest:start"

	wfStageStarted  = 1
	wfStageHudon    = 2
	wfStageBook     = 3
	wfStageTomb     = 4
	wfStageDungeon  = 5
	wfStageDoor     = 6
	wfStageAmulet   = 8
	wfStageComplete = 10

	wfAlmeraNPC = 4181
	wfHudonNPC  = 4182
	wfHadleyNPC = 4179
	wfGeraldNPC = 4180
	wfGolrieNPC = 4183

	wfBookItem       = 292
	wfGolrieKeyItem  = 293
	wfBaxtorianKey   = 298
	wfPebbleItem     = 294
	wfAmuletItem     = 295
	wfUrnItem        = 296
	wfUrnEmptyItem   = 297
	wfAirRuneItem    = 556
	wfWaterRuneItem  = 555
	wfEarthRuneItem  = 557
	wfRopeItem       = 954
	wfDiamondItem    = 1601
	wfGoldBarItem    = 2357
	wfMithrilSeeds   = 299
	wfAttackXP       = 13750
	wfStrengthXP     = 13750
	wfGeraldVarbit   = 9108
	wfHadleyVarbit   = 9109
	wfGolrieVarbit   = 9110
	wfPillarsAttr    = "waterfall-quest:pillars"
	wfGolrieGateAttr = "waterfall-quest:golrie-gate"
	wfTombOpenAttr   = "waterfall-quest:tombstone-open"
	wfRopeTreeAttr   = "waterfall-quest:rope-on-tree"
	wfGotPebbleAttr  = "waterfall-quest:got-pebble"
	wfGeraldMetAttr  = "waterfall-quest:gerald-met"
	wfHadleyMetAttr  = "waterfall-quest:hadley-met"
	wfVersionAttr    = "waterfall-quest:version"

	wfLogRaftObject      = 1987
	wfBookcaseObject     = 1989
	wfGolrieCrateObject  = 1990
	wfGolrieGateObject   = 1991
	wfTombstoneObject    = 1992
	wfTombObject         = 1993
	wfChestObject        = 1994
	wfCrossingRockObject = 1996
	wfRopedRockObject    = 1997
	wfCrossingRopeObject = 1998
	wfSwimPointObject    = 10283
	wfBaxtorianCrateObj  = 1999
	wfBaxtorianDoorObj   = 2002
	wfPillarObject       = 2005
	wfStatueObject       = 2006
	wfWaterfallDoorObj   = 2010
	wfDungeonExitDoorObj = 2000
	wfChaliceObject      = 2014
	wfDeadTreeObject     = 2020
	wfBarrelObject       = 2022
)

var (
	wfGolrieNPCs = map[int]bool{892: true, wfGolrieNPC: true}
	wfRuneTypes  = []int{wfAirRuneItem, wfWaterRuneItem, wfEarthRuneItem}

	wfHudonIsland     = game.Location{X: 2512, Y: 3481, Z: 0}
	wfRockRouteTile   = game.Location{X: 2512, Y: 3476, Z: 0}
	wfSwimRouteTile   = game.Location{X: 2511, Y: 3477, Z: 0}
	wfTreeRouteTile   = game.Location{X: 2513, Y: 3466, Z: 0}
	wfLedgeTile       = game.Location{X: 2511, Y: 3463, Z: 0}
	wfDownstreamShore = game.Location{X: 2527, Y: 3413, Z: 0}
	wfTombLanding     = game.Location{X: 2555, Y: 9844, Z: 0}
	wfDungeonLanding  = game.Location{X: 2575, Y: 9861, Z: 0}
	wfChaliceRoomExit = game.Location{X: 2566, Y: 9900, Z: 0}
	wfStatueLanding   = game.Location{X: 2603, Y: 9914, Z: 0}

	wfCrossingSouth = [][2]int{
		{2512, 3476}, {2512, 3475}, {2512, 3474}, {2512, 3473},
		{2512, 3472}, {2512, 3471}, {2512, 3470}, {2512, 3469},
		{2513, 3468}, {2513, 3467}, {2513, 3466},
	}
	wfCrossingNorth = [][2]int{
		{2513, 3467}, {2513, 3468}, {2512, 3469}, {2512, 3470},
		{2512, 3471}, {2512, 3472}, {2512, 3473}, {2512, 3474},
		{2512, 3475}, {2512, 3476},
	}
	// Six pillars in three room placements.
	wfPillarRooms = []struct{ minX, maxX, minY int }{
		{2562, 2569, 9910}, {2600, 2607, 9909}, {2536, 2543, 9909},
	}
	wfTombRestrictedSlots = map[int]bool{
		0: true, 1: true, 3: true, 4: true, 5: true,
		7: true, 9: true, 10: true, 13: true,
	}
)

const wfAllPillarsMask = (1 << 18) - 1

type wfTravelToken struct{ onArrive func() }

type wfRopeState struct {
	ropedRock *game.GameObject
	ropes     []*game.GameObject
}

type wfCrossingState struct {
	previous bool
	token    *struct{}
	path     [][2]int
}

type waterfallQuest struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	travelLocks   map[*game.Player]*wfTravelToken
	crossingRopes map[*game.Player]*wfRopeState
	ropeThrows    map[*game.Player]*struct{}
	crossingMoves map[*game.Player]*wfCrossingState
	treeClimbs    map[*game.Player]*struct{}
}

func (q *waterfallQuest) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *waterfallQuest) flag(p *game.Player, key string) int {
	return p83AttrInt(p, key)
}
func (q *waterfallQuest) setFlag(p *game.Player, key string) {
	p.SetAttribute(key, 1)
}
func (q *waterfallQuest) wearingAmulet(p *game.Player) bool {
	return p.Equipment().ItemAt(game.AmuletSlot).ID() == wfAmuletItem
}

func (q *waterfallQuest) isDisallowedTombItem(p *game.Player, item game.Item) bool {
	id := item.ID()
	if id <= 0 {
		return false
	}
	if defs := p.ItemDefinitions(); defs != nil {
		if wfTombRestrictedSlots[defs.EquipmentSlot(id)] {
			return true
		}
	}
	name := strings.ToLower(p.ItemName(id))
	return strings.HasSuffix(name, " rune") ||
		strings.HasSuffix(name, " runes") ||
		strings.HasSuffix(name, "logs")
}

func (q *waterfallQuest) hasDisallowedTombItem(p *game.Player) bool {
	for _, item := range p.Inventory().Items() {
		if q.isDisallowedTombItem(p, item) {
			return true
		}
	}
	for _, item := range p.Equipment().Items() {
		if q.isDisallowedTombItem(p, item) {
			return true
		}
	}
	return false
}

func (q *waterfallQuest) pillarMask(p *game.Player) int {
	return p83AttrInt(p, wfPillarsAttr)
}

func wfPillarIndex(loc game.Location) int {
	for _, room := range wfPillarRooms {
		if loc.Y < room.minY || loc.Y > room.minY+4 {
			continue
		}
		if loc.X != room.minX && loc.X != room.maxX {
			continue
		}
		column := 0
		if loc.X == room.maxX {
			column = 3
		}
		return column + (loc.Y-room.minY)/2
	}
	return -1
}

func wfRuneBit(loc game.Location, runeID int) int {
	index := wfPillarIndex(loc)
	runeIndex := -1
	for i, id := range wfRuneTypes {
		if id == runeID {
			runeIndex = i
		}
	}
	if index < 0 || runeIndex < 0 {
		return -1
	}
	return 1 << (index*len(wfRuneTypes) + runeIndex)
}

func (q *waterfallQuest) allRunesPlaced(p *game.Player) bool {
	return q.pillarMask(p)&wfAllPillarsMask == wfAllPillarsMask
}

// migrate: old saves used 4 for "has the pebble" and 5
// for "has both relics"; the capture shows 4 is tomb
// entry and 5 dungeon entry.
func (q *waterfallQuest) migrate(p *game.Player) {
	if p83AttrInt(p, wfVersionAttr) == 1 {
		return
	}
	p.SetAttribute(wfVersionAttr, 1)
	switch q.stage(p) {
	case wfStageTomb:
		q.setFlag(p, wfGotPebbleAttr)
		q.quest.SetStage(p, wfStageBook)
	case wfStageDungeon:
		q.quest.SetStage(p, wfStageBook)
	case wfStageAmulet:
		if !p83Held(p, wfUrnItem, 1) {
			q.setFlag(p, wfTombOpenAttr)
			q.quest.SetStage(p, wfStageBook)
		}
	}
}

func (q *waterfallQuest) sendVarbits(p *game.Player) {
	if p == nil {
		return
	}
	q.migrate(p)
	sender := p83SenderOf(p)
	if sender == nil {
		return
	}
	bit := func(key string) int {
		if q.flag(p, key) != 0 {
			return 1
		}
		return 0
	}
	sender.SendVarbit(wfGeraldVarbit, bit(wfGeraldMetAttr))
	sender.SendVarbit(wfHadleyVarbit, bit(wfHadleyMetAttr))
	sender.SendVarbit(wfGolrieVarbit, bit(wfGotPebbleAttr))
}

var wfJournalSections = map[string][]string{
	"almeraStart": {
		"I spoke to Almera in her home next to Baxtorian Falls. She",
		"asked me to check on her son, Hudon, who has been searching",
		"for treasure near Baxtorian Falls. I can use the raft behind",
		"Almera's house to get down the river.",
	},
	"almeraDone": {
		"I spoke to Almera in her home next to Baxtorian Falls. She",
		"asked me to check on her son, Hudon, who has been searching",
		"for treasure near Baxtorian Falls.",
	},
	"hudonDone": {
		"I found Hudon down the river from Almera's house. He was",
		"convinced that there was some treasure hidden nearby.",
	},
	"bookDone": {
		"I found a book in the nearby tourist office. The book detailed",
		"the sad story of Baxtorian and Glarial, two elves that once",
		"ruled the area around Baxtorian Falls. According to the book,",
		"Baxtorian and Glarial were the only ones able to enter the",
		"waterfall but Baxtorian sealed himself inside after Glarial's",
		"apparent death. The book also mentioned that Glarial herself",
		"is buried near the waterfall, and that the key to her tomb,",
		"Glarial's Pebble, was taken by gnomes and hidden beneath",
		"Tree Gnome Village.",
	},
	"pebbleDone": {
		"I recovered Glarial's Pebble from beneath Tree Gnome Village",
		"and used it to enter her tomb.",
	},
	"amuletDone": {
		"I found Glarial's Amulet within her tomb and used it to enter",
		"Baxtorian Falls.",
	},
	"chaliceFloat": {
		"I found a Chalice within Baxtorian Falls which looks like it",
		"contains Baxtorian's Treasure. However, it is floating out of",
		"reach. I'll need to work out how to get to it.",
	},
	"chaliceRaised": {
		"I found a Chalice within Baxtorian Falls which looks like it",
		"contains Baxtorian's Treasure. The Chalice was floating out of",
		"reach but I worked out how to raise the floor to get to it. Now I",
		"just need to retrieve the treasure from it.",
	},
	"treasure": {
		"I found a Chalice within Baxtorian Falls which contained",
		"Baxtorian's Treasure. The Chalice was floating out of reach",
		"but I worked out how to raise the floor to get to it. I then",
		"managed to obtain the treasure by swapping it for Glarial's",
		"Ashes.",
	},
}

func wfJournalSection(lines []string, prefix string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if prefix == "<str>" {
			out = append(out, "<str>"+line+"</str>")
		} else {
			out = append(out, prefix+line)
		}
	}
	return out
}

func (q *waterfallQuest) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	done := func(name string) []string {
		return wfJournalSection(wfJournalSections[name], "<str>")
	}
	current := func(name string) []string {
		return wfJournalSection(wfJournalSections[name], "<col=000080>")
	}
	var lines []string
	switch {
	case stage >= wfStageComplete:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, done("bookDone")...)
		lines = append(lines, done("pebbleDone")...)
		lines = append(lines, done("amuletDone")...)
		lines = append(lines, done("treasure")...)
		lines = append(lines, "", "<col=ff0000>QUEST COMPLETE!</col>")
	case stage >= wfStageAmulet:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, done("bookDone")...)
		lines = append(lines, done("pebbleDone")...)
		lines = append(lines, done("amuletDone")...)
		lines = append(lines, current("chaliceRaised")...)
	case stage >= wfStageDoor:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, done("bookDone")...)
		lines = append(lines, done("pebbleDone")...)
		lines = append(lines, done("amuletDone")...)
		lines = append(lines, current("chaliceFloat")...)
	case stage >= wfStageDungeon:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, done("bookDone")...)
		lines = append(lines, done("pebbleDone")...)
		lines = append(lines, current("amuletDone")...)
	case stage >= wfStageTomb:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, done("bookDone")...)
		lines = append(lines, current("pebbleDone")...)
	case stage >= wfStageBook:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, done("hudonDone")...)
		lines = append(lines, current("bookDone")...)
	case stage >= wfStageHudon:
		lines = append(lines, done("almeraDone")...)
		lines = append(lines, current("hudonDone")...)
	case stage >= wfStageStarted:
		lines = current("almeraStart")
	default:
		lines = []string{
			"I can start this quest by speaking to",
			"<col=800000>Almera</col> beside Baxtorian Falls.",
		}
	}
	return lines
}

// Book on Baxtorian spread, transcribed from the
// upstream capture notes (lines 44-75 of the book
// interface).
func wfBookPages() []BookPage {
	left := []string{
		"<u>The Missing Relics</u>", "",
		"Many artefacts of elven", "history were lost after the",
		"Fourth Age, following the", "departure of the elves from",
		"these lands. The greatest loss", "to our collections of elf",
		"history were the hidden", "treasures of Baxtorian.", "",
		"Some believe these treasures", "are still unclaimed, but it is",
		"more commonly believed that", "dwarf miners recovered them",
	}
	right := []string{
		"early in the Fifth Age.", "",
		"Another great loss was", "Glarial's pebble, a key which",
		"allowed her family to visit her", "tomb. The pebble was taken",
		"by a gnome family over a", "century ago. It is hoped that",
		"descendants of that gnome", "may still have the pebble",
		"hidden in their cave under", "the Tree Gnome Village.",
		"", "", "",
	}
	lines := make(map[int]string)
	for i, line := range left {
		lines[44+i] = line
	}
	for i, line := range right {
		lines[60+i] = line
	}
	return []BookPage{{Lines: lines}}
}

// ---- travel beats ----

func (q *waterfallQuest) showStatement(p *game.Player, text string, onContinue func()) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		p.GetDialogueManager().Reset()
		if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
			sender.SendInterfaceRemoval()
		}
		if onContinue != nil {
			onContinue()
		}
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (q *waterfallQuest) finishTravel(p *game.Player, token *wfTravelToken) {
	if q.travelLocks[p] != token {
		return
	}
	delete(q.travelLocks, p)
	p.MovementQueue().SetBlockMovement(false)
	q.scenes.CloseFade(p)
	if token.onArrive != nil {
		token.onArrive()
	}
}

func (q *waterfallQuest) watchTravel(p *game.Player, token *wfTravelToken) {
	q.scenes.Later(p, 1, func() {
		if q.travelLocks[p] != token {
			return
		}
		if !p.GetDialogueManager().IsActive() {
			q.finishTravel(p, token)
		} else {
			q.watchTravel(p, token)
		}
	})
}

// travel is the captured beat: fade out, messagebox,
// teleport, fade in, messagebox with continue.
func (q *waterfallQuest) travel(p *game.Player, first, second string,
	destination game.Location, onArrive func(), animation int) {
	token := &wfTravelToken{onArrive: onArrive}
	q.travelLocks[p] = token
	p.MovementQueue().Reset(true)
	p.MovementQueue().SetBlockMovement(true)
	if animation > 0 {
		p.PerformAnimation(animation, 0)
	}
	q.scenes.Fade(p, true)
	game.SendStatementDialogue(p, first, false)
	q.scenes.Later(p, 2, func() {
		if q.travelLocks[p] != token {
			return
		}
		p83MoveTo(p, destination)
		q.scenes.Fade(p, false)
		q.showStatement(p, second, func() { q.finishTravel(p, token) })
		if q.travelLocks[p] == token {
			q.watchTravel(p, token)
		}
	})
}

func (q *waterfallQuest) floodDownstream(p *game.Player, lines []string) {
	for _, line := range lines[:len(lines)-1] {
		p.SendMessage(line)
	}
	last := lines[len(lines)-1]
	q.travel(p, last, last, wfDownstreamShore, nil, 0)
}

// ---- rope crossing ----

func (q *waterfallQuest) finishCrossingMove(p *game.Player) {
	state := q.crossingMoves[p]
	if state == nil {
		return
	}
	delete(q.crossingMoves, p)
	p.MovementQueue().SetIgnoreClipping(state.previous)
}

func (q *waterfallQuest) queueCrossingPath(p *game.Player, path [][2]int) {
	here := p.Location()
	start := 0
	for i, tile := range path {
		if tile[0] == here.X && tile[1] == here.Y {
			start = i
			break
		}
	}
	for i := start; i < len(path); i++ {
		p.MovementQueue().AddSteps(
			game.Location{X: path[i][0], Y: path[i][1], Z: here.Z})
	}
}

func (q *waterfallQuest) pollCrossingMove(p *game.Player, token *struct{}, ticks int) {
	state := q.crossingMoves[p]
	if state == nil || state.token != token {
		return
	}
	here := p.Location()
	end := state.path[len(state.path)-1]
	arrived := here.X == end[0] && here.Y == end[1]
	if p.MovementQueue().Size() == 0 && !arrived && ticks > 0 {
		q.queueCrossingPath(p, state.path)
	}
	if p.MovementQueue().Size() == 0 || ticks <= 0 {
		q.finishCrossingMove(p)
		return
	}
	q.scenes.Later(p, 1, func() { q.pollCrossingMove(p, token, ticks-1) })
}

// walkCrossing queues the captured path with the
// ignore-clipping flag scoped to these steps.
func (q *waterfallQuest) walkCrossing(p *game.Player, path [][2]int) {
	q.finishCrossingMove(p)
	token := &struct{}{}
	q.crossingMoves[p] = &wfCrossingState{
		previous: false, token: token, path: path,
	}
	p.MovementQueue().SetIgnoreClipping(true)
	q.queueCrossingPath(p, path)
	q.pollCrossingMove(p, token, len(path)+6)
}

func (q *waterfallQuest) cancelCrossing(p *game.Player) {
	delete(q.ropeThrows, p)
	q.finishCrossingMove(p)
}

func (q *waterfallQuest) removeCrossingRope(p *game.Player) {
	state := q.crossingRopes[p]
	if state == nil {
		return
	}
	delete(q.crossingRopes, p)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(state.ropedRock, true)
		for _, rope := range state.ropes {
			manager.Deregister(rope, true)
		}
	}
}

func (q *waterfallQuest) clearCrossingRope(p *game.Player) {
	q.finishCrossingMove(p)
	q.removeCrossingRope(p)
}

// retractCrossingRope removes each rope piece once the
// player has passed its tile; the roped rock reverts
// with the last piece.
func (q *waterfallQuest) retractCrossingRope(p *game.Player, state *wfRopeState, southward bool) {
	if q.crossingRopes[p] != state {
		return
	}
	y := p.Location().Y
	var kept []*game.GameObject
	for _, rope := range state.ropes {
		ropeY := rope.Location().Y
		if (southward && ropeY <= y) || (!southward && ropeY >= y) {
			kept = append(kept, rope)
		} else if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(rope, true)
		}
	}
	state.ropes = kept
	if len(kept) == 0 {
		q.removeCrossingRope(p)
		return
	}
	q.scenes.Later(p, 1, func() { q.retractCrossingRope(p, state, southward) })
}

// showCrossingRope registers the owner-only roped rock
// and seven rope pieces (type 10, rotation 2).
func (q *waterfallQuest) showCrossingRope(p *game.Player, southward bool) {
	if q.crossingRopes[p] != nil {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	ropedRock := game.NewGameObject(wfRopedRockObject,
		game.Location{X: 2512, Y: 3468, Z: 0}, 10, 2, nil).SetOwner(p)
	manager.Register(ropedRock, true)
	var ropes []*game.GameObject
	for y := 3469; y <= 3475; y++ {
		rope := game.NewGameObject(wfCrossingRopeObject,
			game.Location{X: 2512, Y: y, Z: 0}, 10, 2, nil).SetOwner(p)
		manager.Register(rope, true)
		ropes = append(ropes, rope)
	}
	state := &wfRopeState{ropedRock: ropedRock, ropes: ropes}
	q.crossingRopes[p] = state
	q.scenes.Later(p, 1, func() { q.retractCrossingRope(p, state, southward) })
	q.scenes.Later(p, 40, func() { q.clearCrossingRope(p) })
}

// ---- dialogue ----

func (q *waterfallQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := func(name string) *plugins.NpcDialogueVariantChoice {
		return plugins.DialogueVariant(name)
	}
	switch {
	case ctx.NpcID == wfAlmeraNPC:
		switch {
		case stage >= wfStageTomb:
			return variant("obtaining-the-pebble-talking-to-almera-after-visiting-glarial-s-tomb")
		case stage >= wfStageBook:
			return variant("starting-out-talking-to-almera-after-reading-the-book")
		case stage >= wfStageHudon:
			return variant("starting-out-talking-to-almera-after-talking-to-hudon")
		case stage >= wfStageStarted:
			return variant("starting-out-talking-to-almera-talking-to-almera-again")
		default:
			return variant("starting-out-talking-to-almera")
		}
	case ctx.NpcID == wfHudonNPC:
		switch {
		case stage >= wfStageComplete:
			return plugins.DialogueVariantOnPage("Hudon",
				"standard-dialogue-after-the-completion-of-waterfall-quest")
		case stage >= wfStageDungeon:
			return variant("accessing-the-waterfall-dungeon-talking-to-hudon-after-discovering-the-chalice")
		case stage >= wfStageTomb:
			return variant("obtaining-the-pebble-talking-to-hudon-after-visiting-glarial-s-tomb")
		case stage >= wfStageBook:
			return variant("starting-out-talking-to-hudon-after-reading-the-book")
		case stage >= wfStageHudon:
			return variant("starting-out-talking-to-hudon-again")
		case stage >= wfStageStarted:
			return variant("starting-out-using-the-raft")
		default:
			return nil
		}
	case ctx.NpcID == wfHadleyNPC:
		return variant("starting-out-talking-to-hadley")
	case ctx.NpcID == wfGeraldNPC:
		if stage < wfStageHudon {
			return nil
		}
		if q.flag(p, wfGeraldMetAttr) == 0 {
			return variant("starting-out-getting-washed-down-the-waterfall-after-talking-to-hudon")
		}
		return variant("starting-out-talking-to-gerald-again-before-learning-about-the-treasure")
	case wfGolrieNPCs[ctx.NpcID]:
		if stage < wfStageBook {
			return nil
		}
		if q.flag(p, wfGotPebbleAttr) != 0 {
			return variant("obtaining-the-pebble-talking-to-golrie-talking-to-golrie-again-without-the-pebble")
		}
		return variant("obtaining-the-pebble-talking-to-golrie")
	}
	return nil
}

func (q *waterfallQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	known := event.NpcID == wfAlmeraNPC || event.NpcID == wfHudonNPC ||
		event.NpcID == wfHadleyNPC || event.NpcID == wfGeraldNPC ||
		wfGolrieNPCs[event.NpcID]
	if !known {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "combat level lower than 25"):
		return answer(p.Skills().CombatLevel() < 25)
	case strings.Contains(value, "doesn't have the book"),
		strings.Contains(value, "does not have the book"):
		return answer(!p83Held(p, wfBookItem, 1))
	case strings.Contains(value, "already has the book"),
		strings.Contains(value, "has the book"):
		return answer(p83Held(p, wfBookItem, 1))
	case strings.Contains(value, "no inventory space"):
		return answer(p.Inventory().IsFull())
	case strings.Contains(value, "doesn't have the key"),
		strings.Contains(value, "does not have the key"):
		return answer(!p83Held(p, wfGolrieKeyItem, 1))
	case strings.Contains(value, "has the key"):
		return answer(p83Held(p, wfGolrieKeyItem, 1))
	case strings.Contains(value, "does not have glarial's amulet"):
		return answer(!p83Held(p, wfAmuletItem, 1))
	case strings.Contains(value, "already has glarial's amulet"):
		return answer(p83Held(p, wfAmuletItem, 1))
	case strings.Contains(value, "does not have glarial's urn"):
		return answer(!p83Held(p, wfUrnItem, 1))
	case strings.Contains(value, "already has glarial's urn"):
		return answer(p83Held(p, wfUrnItem, 1))
	case strings.Contains(value, "not wearing glarial's amulet"):
		return answer(!q.wearingAmulet(p))
	case strings.Contains(value, "wearing glarial's amulet"):
		return answer(q.wearingAmulet(p))
	case strings.Contains(value, "no disallowed items"):
		return answer(!q.hasDisallowedTombItem(p))
	case strings.Contains(value, "disallowed items"):
		return answer(q.hasDisallowedTombItem(p))
	case strings.Contains(value, "not yet placed all the runes"):
		return answer(!q.allRunesPlaced(p))
	case strings.Contains(value, "placed all the runes"):
		return answer(q.allRunesPlaced(p))
	}
	return nil
}

func (q *waterfallQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != wfAlmeraNPC || event.Hook != wfStartHook {
		return
	}
	if q.stage(event.Player) < wfStageStarted {
		q.quest.SetStage(event.Player, wfStageStarted)
		event.Player.SendMessage(
			"You've started a new quest: <col=081190>Waterfall Quest</col>")
	}
}

func (q *waterfallQuest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.NPCID {
	case wfHudonNPC:
		if strings.Contains(event.Text, "I'm fine alone") {
			after := event.After
			event.After = func() {
				if after != nil {
					after()
				}
				if q.stage(p) == wfStageStarted {
					q.quest.SetStage(p, wfStageHudon)
				}
			}
		}
	case wfGeraldNPC:
		q.setFlag(p, wfGeraldMetAttr)
	case wfHadleyNPC:
		if q.flag(p, wfHadleyMetAttr) == 0 {
			q.setFlag(p, wfHadleyMetAttr)
			q.sendVarbits(p)
		}
	}
}

// handleAction: Golrie's pebble/key message steps.
func (q *waterfallQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "2-d8NO", "rXLNXI": // pebble first / reclaim
		if q.stage(p) >= wfStageBook && !p83Held(p, wfPebbleItem, 1) &&
			!p.Inventory().IsFull() {
			p.Inventory().Adds(wfPebbleItem, 1)
			event.Box = &game.NpcDialogueBox{Items: []int{wfPebbleItem}}
			q.setFlag(p, wfGotPebbleAttr)
			q.sendVarbits(p)
		}
	case "2HNViG": // give Golrie the key
		if p83Held(p, wfGolrieKeyItem, 1) {
			p.Inventory().DeleteNumber(wfGolrieKeyItem, 1)
			event.Box = &game.NpcDialogueBox{Items: []int{wfGolrieKeyItem}}
		}
	case "4oakcM": // Golrie gives a key back
		if !p83Held(p, wfGolrieKeyItem, 1) && !p.Inventory().IsFull() {
			p.Inventory().Adds(wfGolrieKeyItem, 1)
			event.Box = &game.NpcDialogueBox{Items: []int{wfGolrieKeyItem}}
		}
	}
}

func (q *waterfallQuest) widenHudonTalkRange(event *plugins.NpcRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType == 0 {
		return
	}
	q.cancelCrossing(event.Player)
	if event.NpcID == wfHudonNPC && q.stage(event.Player) == wfStageStarted {
		event.Range = 4
	}
}

// ---- world interactions ----

func (q *waterfallQuest) readBook(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != wfBookItem {
		return false
	}
	p := event.Player
	if q.stage(p) < wfStageHudon {
		p.SendMessage("The book is difficult to read right now.")
		return true
	}
	if q.stage(p) < wfStageBook {
		q.quest.SetStage(p, wfStageBook)
	}
	q.rt.openBook(p, "Book on Baxtorian", wfBookPages(), nil)
	return true
}

func (q *waterfallQuest) boardRaft(p *game.Player) {
	if q.stage(p) < wfStageStarted {
		p.SendMessage("You're not sure if the raft is safe to use. Best to leave it alone.")
		return
	}
	firstTrip := q.stage(p) == wfStageStarted
	var onArrive func()
	if firstTrip {
		onArrive = func() {
			q.rt.startTranscript(p, wfHudonNPC, wfPage,
				"starting-out-using-the-raft", nil)
		}
	}
	q.travel(p, "You board the small raft and push off down stream...",
		"...you crash into a small island.", wfHudonIsland, onArrive, 0)
}

func (q *waterfallQuest) swimFromRock(p *game.Player) {
	q.travel(p, "You swim out into the water...",
		"...but the current is too strong, washing you downstream.",
		wfDownstreamShore, nil, 772)
}

// climbToLedge: the tree island down to the ledge as
// one exact_move with the wading animation.
func (q *waterfallQuest) climbToLedge(p *game.Player) {
	if q.treeClimbs[p] != nil || q.travelLocks[p] != nil {
		return
	}
	token := &struct{}{}
	q.treeClimbs[p] = token
	start := p.Location()
	p.MovementQueue().Reset(true)
	p.MovementQueue().SetBlockMovement(true)
	p.SetForceMovement(&game.ForceMovement{
		Start: start,
		Delta: game.Location{
			X: wfLedgeTile.X - start.X, Y: wfLedgeTile.Y - start.Y,
		},
		Speed: 30, ReverseSpeed: 90, Direction: 2, Animation: 776,
	})
	p.PerformAnimation(776, 30)
	q.scenes.Later(p, 3, func() {
		if q.treeClimbs[p] != token {
			return
		}
		delete(q.treeClimbs, p)
		p.SetForceMovement(nil)
		p83MoveTo(p, wfLedgeTile)
		p.MovementQueue().SetBlockMovement(false)
		q.showStatement(p,
			"You tie the rope to the tree and climb down to the ledge below.", nil)
	})
}

func (q *waterfallQuest) climbDeadTree(p *game.Player) {
	if p83Held(p, wfRopeItem, 1) || q.flag(p, wfRopeTreeAttr) != 0 {
		q.climbToLedge(p)
		return
	}
	q.floodDownstream(p, []string{
		"You try to use the tree to climb down...",
		"...but you slip and fall into the water.",
	})
}

func (q *waterfallQuest) searchGolrieCrate(p *game.Player) {
	// Roving Elves is unregistered, so its crate-key
	// shutoff never applies yet (upstream reads the
	// registered handle).
	if q.stage(p) < wfStageBook || p83Held(p, wfGolrieKeyItem, 1) {
		p.SendMessage("You search the crate but find nothing of interest.")
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space to take the key.")
		return
	}
	p.Inventory().Adds(wfGolrieKeyItem, 1)
	p83ItemStatement(p, wfGolrieKeyItem, "You find a key in the crate.")
}

func (q *waterfallQuest) insideGolrieCell(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 2502 && loc.X <= 2523 && loc.Y >= 9576 && loc.Y <= 9593
}

// unlockGolrieGate: from inside it opens; from outside
// it takes the key every time.
func (q *waterfallQuest) unlockGolrieGate(p *game.Player) bool {
	if q.insideGolrieCell(p) {
		p.SendMessage("You open the gate and walk through.")
		return true
	}
	if !p83Held(p, wfGolrieKeyItem, 1) {
		q.rt.startTranscript(p, wfGolrieNPC, wfPage,
			"obtaining-the-pebble-opening-door-to-golrie-from-the-outside", nil)
		return false
	}
	q.setFlag(p, wfGolrieGateAttr)
	p.SendMessage("You use the key to unlock the gate.")
	return true
}

func (q *waterfallQuest) searchBookcase(p *game.Player) {
	if q.stage(p) < wfStageHudon {
		p.SendMessage("You search the books but find nothing of interest.")
		return
	}
	if p83Held(p, wfBookItem, 1) {
		p.SendMessage("You search the bookcase but find nothing of interest.")
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		return
	}
	p.Inventory().Adds(wfBookItem, 1)
	p83ItemStatement(p, wfBookItem,
		"You find a book named 'Book on Baxtorian' on the bookcase.")
}

func (q *waterfallQuest) openWaterfallDoor(p *game.Player) {
	if q.stage(p) >= wfStageComplete || q.wearingAmulet(p) {
		p83MoveTo(p, wfDungeonLanding)
		if q.stage(p) < wfStageDungeon {
			q.quest.SetStage(p, wfStageDungeon)
		}
		q.scenes.Fade(p, false)
		q.showStatement(p, "You enter the waterfall.",
			func() { q.scenes.CloseFade(p) })
		return
	}
	q.floodDownstream(p, []string{
		"You try to open the door, but the ledge is suddenly flooded with water...",
		"...you are pushed over the waterfall and into the river.",
		"Ouch!",
	})
}

// openBaxtorianDoor returns true when the click is
// claimed (locked); false lets Doors swing it.
func (q *waterfallQuest) openBaxtorianDoor(p *game.Player) bool {
	if !p83Held(p, wfBaxtorianKey, 1) {
		p.SendMessage("The door is locked.")
		return true
	}
	if q.stage(p) >= wfStageDungeon && q.stage(p) < wfStageDoor {
		q.quest.SetStage(p, wfStageDoor)
	}
	p.SendMessage("You use the key to unlock the door.")
	return false
}

func (q *waterfallQuest) handleDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	p := request.Player
	switch {
	case request.ObjectID == wfGolrieGateObject:
		request.Handled = !q.unlockGolrieGate(p)
	case request.ObjectID == wfDungeonExitDoorObj &&
		request.Location.X == wfDungeonLanding.X &&
		request.Location.Y == wfDungeonLanding.Y:
		request.Handled = true
		p83MoveTo(p, wfLedgeTile)
	case request.ObjectID == wfBaxtorianDoorObj:
		if (request.Location.X == 2606 && request.Location.Y == 9892) ||
			(request.Location.X == 2604 && request.Location.Y == 9900) {
			request.Handled = true
			p83MoveTo(p, wfChaliceRoomExit)
			return
		}
		request.Handled = q.openBaxtorianDoor(p)
	}
}

func (q *waterfallQuest) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	q.cancelCrossing(p)
	switch event.ObjectID {
	case wfLogRaftObject:
		q.boardRaft(p)
	case wfBookcaseObject:
		q.searchBookcase(p)
	case wfGolrieCrateObject:
		q.searchGolrieCrate(p)
	case wfGolrieGateObject:
		if q.unlockGolrieGate(p) && event.Object != nil {
			q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
				Player: p, Object: event.Object,
			})
		}
	case wfTombstoneObject:
		if q.flag(p, wfTombOpenAttr) == 0 {
			return
		}
		if q.hasDisallowedTombItem(p) {
			p.SendMessage("The tomb refuses you while you carry restricted items.")
		} else {
			p.SendMessage("You climb down the open tombstone.")
			p83MoveTo(p, wfTombLanding)
		}
	case wfTombObject:
		if p83Held(p, wfUrnItem, 1) {
			p.SendMessage("You search the tomb but find nothing.")
		} else if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory space.")
		} else {
			p.Inventory().Adds(wfUrnItem, 1)
			p83ItemStatement(p, wfUrnItem,
				"You find an urn full of ashes in the tomb.")
		}
	case wfChestObject:
		if p83Held(p, wfAmuletItem, 1) {
			p.SendMessage("You search the chest but find nothing.")
		} else if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory space.")
		} else {
			p.Inventory().Adds(wfAmuletItem, 1)
			p83ItemStatement(p, wfAmuletItem,
				"You find a small amulet in the chest.")
		}
	case wfCrossingRockObject, wfSwimPointObject:
		q.swimFromRock(p)
	case wfBaxtorianCrateObj:
		if p83Held(p, wfBaxtorianKey, 1) {
			p.SendMessage("You search the crate but find nothing of interest.")
		} else if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory space to take the key.")
		} else {
			p.Inventory().Adds(wfBaxtorianKey, 1)
			p83ItemStatement(p, wfBaxtorianKey, "You find a key in the crate.")
		}
	case wfBaxtorianDoorObj:
		event.Handled = q.openBaxtorianDoor(p)
		return
	case wfWaterfallDoorObj:
		q.openWaterfallDoor(p)
	case wfDeadTreeObject:
		q.climbDeadTree(p)
	case wfBarrelObject:
		message := "You climb into the barrel and push off the edge. You are carried down the river."
		q.travel(p, message, message, wfDownstreamShore, nil, 4188)
	case wfChaliceObject:
		if q.stage(p) >= wfStageComplete {
			p.SendMessage("The chalice only contains some old ashes.")
		} else {
			q.floodDownstream(p, []string{
				"You go to take the treasure from the chalice. However, water floods into the room as you do...",
				"...you are washed out of the cave and down the river.",
			})
		}
	default:
		return
	}
	event.Handled = true
}

func (q *waterfallQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	q.cancelCrossing(p)
	handled := false
	switch {
	case event.ObjectID == wfGolrieGateObject && event.ItemID == wfGolrieKeyItem,
		event.ObjectID == wfBaxtorianDoorObj && event.ItemID == wfBaxtorianKey:
		request := &doors.DoorToggleEvent{
			Player: p, Object: event.Object, ObjectID: event.ObjectID,
			Location: event.Location,
		}
		q.handleDoorToggle(request)
		if !request.Handled && event.Object != nil {
			q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
				Player: p, Object: event.Object,
			})
		}
		handled = true
	case event.ObjectID == wfTombstoneObject && event.ItemID == wfPebbleItem:
		if q.hasDisallowedTombItem(p) {
			p.SendMessage("You place the pebble in the gravestone's small indent but nothing happens.")
			handled = true
			break
		}
		p.Inventory().DeleteNumber(wfPebbleItem, 1)
		q.setFlag(p, wfTombOpenAttr)
		q.setFlag(p, wfGotPebbleAttr)
		if q.stage(p) < wfStageTomb {
			q.quest.SetStage(p, wfStageTomb)
		}
		message := "You place the pebble in the gravestone's small indent. The stone slab slides back revealing a ladder. You climb down it."
		q.travel(p, message, message, wfTombLanding, nil, 0)
		handled = true
	case (event.ObjectID == wfCrossingRockObject ||
		event.ObjectID == wfRopedRockObject) && event.ItemID == wfRopeItem:
		token := &struct{}{}
		q.ropeThrows[p] = token
		q.removeCrossingRope(p)
		southward := p.Location().Y > 3475
		throwTile := game.Location{X: 2512, Y: 3470, Z: 0}
		if southward {
			throwTile.Y = 3474
		}
		p.MovementQueue().Reset(true)
		p.PerformAnimation(774, 0)
		if sender := p83SenderOf(p); sender != nil {
			sender.SendGraphic(67, 0, 3, throwTile.X, throwTile.Y, 0)
		}
		q.scenes.Later(p, 1, func() {
			if q.ropeThrows[p] != token {
				return
			}
			delete(q.ropeThrows, p)
			q.showCrossingRope(p, southward)
			if southward {
				q.walkCrossing(p, wfCrossingSouth)
			} else {
				q.walkCrossing(p, wfCrossingNorth)
			}
		})
		handled = true
	case event.ObjectID == wfDeadTreeObject && event.ItemID == wfRopeItem:
		q.setFlag(p, wfRopeTreeAttr)
		q.climbToLedge(p)
		handled = true
	case event.ObjectID == wfPillarObject:
		bit := wfRuneBit(event.Location, event.ItemID)
		if bit < 0 {
			return
		}
		if q.pillarMask(p)&bit != 0 {
			p.SendMessage("You've already put that type of rune on this pillar.")
		} else if p83Held(p, event.ItemID, 1) {
			p.Inventory().DeleteNumber(event.ItemID, 1)
			p.SetAttribute(wfPillarsAttr, q.pillarMask(p)|bit)
			p.SendMessage("You place the rune on the pillar. It disappears in a puff of smoke.")
		}
		handled = true
	case event.ObjectID == wfStatueObject && event.ItemID == wfAmuletItem:
		switch {
		case q.stage(p) >= wfStageComplete:
			p.SendMessage("Glarial's statue is already at rest.")
			handled = true
		case q.stage(p) < wfStageDungeon:
			return
		case !q.allRunesPlaced(p):
			q.floodDownstream(p, []string{
				"You go to place the amulet around the neck of the statue. However, water floods into the room as you do...",
				"...you are washed out of the cave and down the river.",
			})
			handled = true
		default:
			p.Inventory().DeleteNumber(wfAmuletItem, 1)
			if q.stage(p) < wfStageAmulet {
				q.quest.SetStage(p, wfStageAmulet)
			}
			message := "You place the amulet around the neck of the statue. You hear a loud rumble from beneath as the floor rises."
			q.travel(p, message, message, wfStatueLanding, nil, 0)
			handled = true
		}
	case event.ObjectID == wfChaliceObject && event.ItemID == wfUrnItem:
		switch {
		case q.stage(p) >= wfStageComplete:
			p.SendMessage("The chalice only contains some old ashes.")
			handled = true
		case q.stage(p) < wfStageAmulet:
			return
		default:
			p.Inventory().DeleteNumber(wfUrnItem, 1)
			if !p.Inventory().IsFull() {
				p.Inventory().Adds(wfUrnEmptyItem, 1)
			}
			q.showStatement(p,
				"You carefully pour the ashes into the chalice and remove Baxtorian's treasure...",
				func() {
					if !q.quest.IsComplete(p) {
						q.quest.Complete(p, CompleteOptions{})
					}
				})
			handled = true
		}
	}
	if handled {
		event.Handled = true
	}
}

// routeCrossing: the rock/rope and swim point are used
// from the north bank, not their own tile.
func (q *waterfallQuest) routeCrossing(event *plugins.ObjectRouteEvent) {
	if event == nil {
		return
	}
	var dest game.Location
	switch event.ObjectID {
	case wfCrossingRockObject, wfRopedRockObject:
		if event.SourceLocation.Y <= 3475 {
			dest = wfTreeRouteTile
		} else {
			dest = wfRockRouteTile
		}
	case wfSwimPointObject:
		dest = wfSwimRouteTile
	case wfDeadTreeObject:
		dest = wfTreeRouteTile
	default:
		return
	}
	dest.Z = event.SourceLocation.Z
	event.Destination = &dest
}

func (q *waterfallQuest) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.scenes.Cancel(p)
	delete(q.travelLocks, p)
	delete(q.treeClimbs, p)
	delete(q.ropeThrows, p)
	q.clearCrossingRope(p)
	p.MovementQueue().SetBlockMovement(false)
	q.scenes.CloseFade(p)
}

func registerWaterfallQuest(rt *runtime, api *plugins.Api) *waterfallQuest {
	q := &waterfallQuest{
		rt: rt, api: api,
		scenes:        NewQuestScenes(api, SceneOptions{}),
		travelLocks:   make(map[*game.Player]*wfTravelToken),
		crossingRopes: make(map[*game.Player]*wfRopeState),
		ropeThrows:    make(map[*game.Player]*struct{}),
		crossingMoves: make(map[*game.Player]*wfCrossingState),
		treeClimbs:    make(map[*game.Player]*struct{}),
	}
	rt.waterfallQuest = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:                "waterfall_quest",
		Name:               "Waterfall Quest",
		VarpID:             wfVarp,
		HasVarp:            true,
		StartedValue:       intPtr(wfStageStarted),
		CompletionValue:    intPtr(wfStageComplete),
		QuestPoints:        1,
		CompletionJingleID: intPtr(154),
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: wfAttackXP, Label: "Attack"},
			{SkillID: game.SkillStrength, Amount: wfStrengthXP, Label: "Strength"},
		},
		ScrollItemID: intPtr(wfUrnItem),
		OtherRewards: []string{
			"2 Diamonds", "2 Gold bars", "40 Mithril seeds",
			"Access to the Waterfall Dungeon",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillAttack, wfAttackXP)
			p.Skills().AddExperiences(game.SkillStrength, wfStrengthXP)
			giveReward(p, wfDiamondItem, 2)
			giveReward(p, wfGoldBarItem, 2)
			giveReward(p, wfMithrilSeeds, 40)
		},
	})
	api.PersistAttribute(wfPillarsAttr, 0)
	api.PersistAttribute(wfGolrieGateAttr, 0)
	api.PersistAttribute(wfTombOpenAttr, 0)
	api.PersistAttribute(wfVersionAttr, 0)
	api.PersistAttribute(wfRopeTreeAttr, 0)
	api.PersistAttribute(wfGotPebbleAttr, 0)
	api.PersistAttribute(wfGeraldMetAttr, 0)
	api.PersistAttribute(wfHadleyMetAttr, 0)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnNpcRoute(q.widenHudonTalkRange)
	api.OnPlayerLogout(q.handleLogout)
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil && event.Player != nil {
			q.clearCrossingRope(event.Player)
		}
	})
	api.OnItemActionNamed("Book on Baxtorian",
		map[string]plugins.ItemActionHandler{"Read": q.readBook}, nil)
	api.OnObjectInteraction(q.handleObject)
	api.OnItemOnObject(q.handleItemOnObject,
		&plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnObjectRoute(q.routeCrossing)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.sendVarbits(event.Player)
		}
	})
	return q
}
