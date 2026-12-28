package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Daddy's Home (DaddysHome.Quest.js, 1,054 lines,
// members, 1 QP from rev 242; Mahogany Homes prerequisite
// content). Stages: 1 talk to Old Man Yarlo, 2 remove the
// seven old furnishings, 3/4 removed, 5-9 rebuild (stools,
// tables, chair, carpet, waxwood bed), 10-12 Marlo's
// reward, 13 complete (varbit 10570, varp 393 bits
// 19-22). Furniture varbits 10563-10569 (0 broken no
// option, 1 broken Demolish/Remove, 2 hotspot Build, 3
// fixed); durable state in "daddys-home:furniture".
//
// No transcript page exists upstream, so conversations
// are replayed from the Wiki transcript here (Marlo,
// Yarlo, sawmill operator) through the p85 step player.
// Yarlo's Construction demonstration is the isolated
// parlour scene (chunk 232,887), not retail-room parity.
// Nails bend per nail with the captured message.

const (
	dhVarp          = 393
	dhVarbitStatus  = 10570
	dhStageStarted  = 1
	dhStageRemove   = 2
	dhStageRemoved  = 3
	dhStageBuild    = 5
	dhStageBuilt    = 9
	dhStageReward   = 10
	dhStageComplete = 13

	dhStateBroken  = 1
	dhStateHotspot = 2
	dhStateBuilt   = 3

	dhMarloID      = 10408
	dhMarlo2ID     = 10409
	dhYarloID      = 10425
	dhSawmillID    = 3101
	dhBuilderID    = 10426
	dhWaxwoodLog   = 24938
	dhWaxwoodPlank = 24939
	dhMarlosCrate  = 24940
	dhCrateObject  = 40214

	dhPlankID      = 960
	dhHammerID     = 2347
	dhSawID        = 8794
	dhCrystalSawID = 9625
	dhAmysSawID    = 24880
	dhBoltClothID  = 8790
	dhCoinsID      = 995

	dhBuildAnim  = 3676
	dhCarpetAnim = 3683
	dhRemoveAnim = 3685
	dhBuildSound = 938

	dhFurnitureAttr   = "daddys-home:furniture"
	dhCrateOpenedAttr = "daddys-home:crate-opened"
	dhLectureExitAttr = "daddys-home:lecture-exit"
	dhQPCreditedAttr  = "daddys-home:quest-point-credited"
	dhStartMessage    = "You've started a new quest: <col=081190>Daddy's Home</col>"

	dhCutsceneX = 232 * 8
	dhCutsceneY = 887 * 8
)

var dhFurnitureVarbits = []int{10563, 10564, 10565, 10566, 10567, 10568, 10569}
var dhRemoveSounds = []int{2097, 2098}

var dhNailBendBase = map[int]float64{
	4819: 0.50, 4820: 0.45, 1539: 0.40, 4821: 0.35,
	4822: 0.30, 4823: 0.25, 4824: 0.20, 31406: 0.15,
}

// Best nails first.
var dhNailIDs = []int{31406, 4824, 4823, 4822, 4821, 1539, 4820, 4819}
var dhSawIDs = []int{dhSawID, dhCrystalSawID, dhAmysSawID}

type dhPiece struct {
	name        string
	removalDesc string
	planks      int
	nails       int
	waxwood     int
	cloth       int
	xp          int
	animation   int
}

var dhPieces = []dhPiece{
	{"stool", "A broken stool in the kitchen", 1, 2, 0, 0, 29, 0},
	{"stool", "A broken stool in the bedroom", 1, 2, 0, 0, 29, 0},
	{"chair", "A broken chair in the bedroom", 2, 2, 0, 0, 58, 0},
	{"table", "A broken table in the kitchen", 3, 4, 0, 0, 87, 0},
	{"table", "A broken table in the bedroom", 3, 4, 0, 0, 87, 0},
	{"bed", "The old campbed", 0, 0, 3, 2, 207, 0},
	{"carpet", "The rotten carpet", 0, 0, 0, 3, 45, dhCarpetAnim},
}

var dhPieceByLoc = map[int]int{
	40300: 0, 40301: 1, 40302: 2, 40223: 3, 40224: 4,
	40303: 5, 40304: 6, 40305: 6, 40306: 6,
}

var dhCrateContents = [][2]int{
	{961, 25},  // noted planks
	{4822, 50}, // mithril nails
	{2354, 5},  // noted steel bars
	{8779, 10}, // noted oak planks
	{8791, 8},  // noted bolts of cloth
	{8013, 5},  // teleport to house
	{8009, 1},  // Falador teleport
}

var dhCutsceneLines = []string{
	"As a builder, in your own house, you can create your own rooms full of furniture. A house may start out very basic...",
	"... but in Building Mode, you'll see what you can add to it...",
	"Old Man Yarlo builds a fully furnished parlour.",
	"... with fancier options available as your Construction level rises.",
	"Old Man Yarlo removes several furniture and builds fancier ones.",
	"You can add lots more rooms, and build their furniture too, unlocking really handy features.",
	"For example, in a study, you could build a lectern for creating spell tablets, powerful items that can cast spells without runes. You could sell your tablets to other people too.",
	"A Teleport Nexus can take you to a huge range of destinations, making your home a powerful travel hub.",
	"Show your dedication to the gods by building an altar, where you can sacrifice bones for bonus Prayer XP.",
	"With a regeneration pool, you can get healed quickly, before you teleport back to the action.",
	"The Estate Agents can redecorate your house in different styles, if you want something a little more impressive.",
	"And, of course, to make your house feel truly like a home, you can fill it with adorable critters...",
	"... and drop your guests into the monster pit beneath your throne room.",
	"All this could be yours, if you train Construction!",
}

type daddysHome struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	// lecture state per scene
	lectureNPC      map[*Scene]int
	lectureFinished map[*Scene]bool
	builds          map[*game.Player]*dhBuild
}

type dhBuild struct {
	index     int
	location  game.Location
	remaining int
	attempts  int
}

func (d *daddysHome) stateOf(p *game.Player) []int {
	state := make([]int, len(dhPieces))
	switch saved := p.GetAttribute(dhFurnitureAttr).(type) {
	case []any:
		for i := 0; i < len(saved) && i < len(state); i++ {
			state[i] = attrInt(saved[i])
		}
	case []int:
		copy(state, saved)
	}
	stage := d.quest.GetStage(p)
	for i, value := range state {
		switch {
		case stage < dhStageRemove:
			state[i] = 0
		case value == 0 || value < 0 || value > dhStateBuilt:
			state[i] = dhStateBroken
		}
	}
	return state
}

func (d *daddysHome) saveState(p *game.Player, state []int) {
	saved := make([]any, len(state))
	for i, value := range state {
		saved[i] = value
	}
	p.SetAttribute(dhFurnitureAttr, saved)
}

func (d *daddysHome) sendFurniture(p *game.Player) {
	state := d.stateOf(p)
	d.saveState(p, state)
	if sender := p81SenderOf(p); sender != nil {
		for i, varbit := range dhFurnitureVarbits {
			sender.SendVarbit(varbit, state[i])
		}
	}
}

func (d *daddysHome) creditQuestPoint(p *game.Player) {
	if p81Flag(p, dhQPCreditedAttr) {
		return
	}
	p81SetFlag(p, dhQPCreditedAttr, true)
	if !d.quest.IsComplete(p) {
		return
	}
	points := attrInt(p.GetAttribute(questPointsAttribute)) + 1
	p.SetAttribute(questPointsAttribute, points)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(questPointsVarp, points)
	}
	d.rt.refreshQuestList(p, false)
}

func (d *daddysHome) setPieceState(p *game.Player, index, value int) []int {
	state := d.stateOf(p)
	state[index] = value
	d.saveState(p, state)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(dhFurnitureVarbits[index], value)
	}
	return state
}

func dhAllRemoved(state []int) bool {
	for _, value := range state {
		if value < dhStateHotspot {
			return false
		}
	}
	return true
}

func dhAllBuilt(state []int) bool {
	for _, value := range state {
		if value != dhStateBuilt {
			return false
		}
	}
	return true
}

func dhInHouse(loc game.Location) bool {
	return loc.X >= 3235 && loc.X <= 3247 && loc.Y >= 3390 && loc.Y <= 3400 && loc.Z == 0
}

func (d *daddysHome) ownsCrate(p *game.Player) bool { return p83Owned(p, dhMarlosCrate) }

func (d *daddysHome) hasSaw(p *game.Player) bool {
	for _, id := range dhSawIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	offhand := celWorn(p, game.ShieldSlot)
	for _, id := range dhSawIDs {
		if offhand == id {
			return true
		}
	}
	return false
}

// say plays npc/player lines, then runs then (a menu or
// state change) as the closing action.
func dhSay(p *game.Player, npcID int, lines []string, then func()) {
	steps := make([]p85Step, 0, len(lines)+1)
	for _, line := range lines {
		if strings.HasPrefix(line, "\x00player:") {
			steps = append(steps, p85Player(strings.TrimPrefix(line, "\x00player:")))
		} else {
			steps = append(steps, p85NPC(npcID, line))
		}
	}
	if then != nil {
		steps = append(steps, p85Act(func(*game.Player) { then() }))
	}
	p85Play(p, steps)
}

func dhPlayerLine(text string) string { return "\x00player:" + text }

func dhClose(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

type dhMenuEntry struct {
	label string
	fn    func()
}

func dhChoose(p *game.Player, entries []dhMenuEntry) {
	options := make([]p85Option, 0, len(entries))
	for _, entry := range entries {
		entry := entry
		options = append(options, p85Opt(entry.label, p85Act(func(*game.Player) {
			if entry.fn != nil {
				entry.fn()
			} else {
				dhClose(p)
			}
		})))
	}
	p85Play(p, []p85Step{p85Choice(options...)})
}

func (d *daddysHome) nailBendChance(p *game.Player, nailID int) float64 {
	level := p.Skills().CurrentLevel(game.SkillConstruction)
	base, ok := dhNailBendBase[nailID]
	if !ok {
		base = 0.4
	}
	factor := 1 - float64(max(1, level)-1)*0.06
	if factor < 0.05 {
		factor = 0.05
	}
	chance := base * factor
	if chance < 0 {
		return 0
	}
	return chance
}

func dhBuildRequirements(piece dhPiece) string {
	var parts []string
	name := func(amount int, singular, plural string) string {
		if amount == 1 {
			return "1 " + singular
		}
		return itoa(amount) + " " + plural
	}
	if piece.planks > 0 {
		parts = append(parts, name(piece.planks, "plank", "planks"))
	}
	if piece.waxwood > 0 {
		parts = append(parts, name(piece.waxwood, "waxwood plank", "waxwood planks"))
	}
	if piece.cloth > 0 {
		parts = append(parts, name(piece.cloth, "bolt of cloth", "bolts of cloth"))
	}
	if piece.nails > 0 {
		parts = append(parts, name(piece.nails, "nail", "nails"))
	}
	return strings.Join(parts, ", ")
}

func (d *daddysHome) canBuild(p *game.Player, piece dhPiece, nails int) bool {
	if piece.planks > 0 && p.Inventory().GetAmount(dhPlankID) < piece.planks {
		return false
	}
	if piece.waxwood > 0 && p.Inventory().GetAmount(dhWaxwoodPlank) < piece.waxwood {
		return false
	}
	if piece.cloth > 0 && p.Inventory().GetAmount(dhBoltClothID) < piece.cloth {
		return false
	}
	if nails > 0 {
		total := 0
		for _, id := range dhNailIDs {
			total += p.Inventory().GetAmount(id)
		}
		if total < nails {
			return false
		}
	}
	return true
}

func (d *daddysHome) missingToolMessage(p *game.Player) string {
	var missing []string
	if !p81Has(p, dhHammerID, 1) {
		missing = append(missing, "a hammer")
	}
	if !d.hasSaw(p) {
		missing = append(missing, "a saw")
	}
	switch len(missing) {
	case 0:
		return ""
	case 2:
		return "You need a hammer and a saw to build that."
	default:
		return "You need " + missing[0] + " to build that."
	}
}

func (d *daddysHome) giveTool(p *game.Player, itemID int) {
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need a free inventory slot to take that.")
		return
	}
	p81Give(p, itemID, 1)
	if itemID == dhHammerID {
		p.SendMessage("Yarlo gives you a hammer.")
	} else {
		p.SendMessage("Yarlo gives you a saw.")
	}
}

// Furniture build: one nail attempt per tick, then built
// state/XP on the next tick.
func (d *daddysHome) startBuild(p *game.Player, index int) {
	if existing := d.builds[p]; existing != nil && existing.index == index {
		return
	}
	build := &dhBuild{index: index, location: p.Location(), remaining: dhPieces[index].nails}
	d.builds[p] = build
	d.animateBuild(p, build, 0)
	d.rt.p81Every(build, func() bool {
		return d.buildTick(p, build)
	})
}

func (d *daddysHome) animateBuild(p *game.Player, build *dhBuild, tick int) {
	anim := dhPieces[build.index].animation
	if anim == 0 {
		anim = dhBuildAnim
	}
	p.PerformAnimation(anim, 0)
	if tick%2 == 0 {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(dhBuildSound, 0, 0)
		}
	}
}

func (d *daddysHome) cancelBuild(p *game.Player, build *dhBuild) bool {
	if d.builds[p] == build {
		delete(d.builds, p)
	}
	return false
}

// buildTick returns false to stop.
func (d *daddysHome) buildTick(p *game.Player, build *dhBuild) bool {
	piece := dhPieces[build.index]
	if d.builds[p] != build || !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
		p.Location() != build.location || d.quest.GetStage(p) < dhStageBuild ||
		d.stateOf(p)[build.index] != dhStateHotspot {
		return d.cancelBuild(p, build)
	}
	if toolMessage := d.missingToolMessage(p); toolMessage != "" || !d.canBuild(p, piece, 0) {
		if toolMessage == "" {
			toolMessage = "You need " + dhBuildRequirements(piece) + " to build that."
		}
		p.SendMessage(toolMessage)
		return d.cancelBuild(p, build)
	}
	if build.remaining > 0 {
		nail := 0
		for _, id := range dhNailIDs {
			if p81Has(p, id, 1) {
				nail = id
				break
			}
		}
		if nail == 0 || build.attempts >= piece.nails*10 {
			p.SendMessage("You need more nails to finish that.")
			return d.cancelBuild(p, build)
		}
		p81Delete(p, nail, 1)
		build.attempts++
		if rand.Float64() < d.nailBendChance(p, nail) {
			p.SendMessage("You accidentally bend a nail.")
		} else {
			p.SendMessage("You use a nail.")
			build.remaining--
		}
		if build.remaining > 0 {
			d.animateBuild(p, build, build.attempts)
		}
		return true
	}
	if piece.planks > 0 {
		p81Delete(p, dhPlankID, piece.planks)
	}
	if piece.waxwood > 0 {
		p81Delete(p, dhWaxwoodPlank, piece.waxwood)
	}
	if piece.cloth > 0 {
		p81Delete(p, dhBoltClothID, piece.cloth)
	}
	d.setPieceState(p, build.index, dhStateBuilt)
	delete(d.builds, p)
	p.Skills().AddExperiences(game.SkillConstruction, piece.xp)
	if dhAllBuilt(d.stateOf(p)) && d.quest.GetStage(p) < dhStageBuilt {
		d.quest.SetStage(p, dhStageBuilt)
	}
	return false
}

func (d *daddysHome) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.ObjectID == dhCrateObject && dhInHouse(event.Location) {
		event.Handled = true
		stage := d.quest.GetStage(p)
		switch {
		case stage < dhStageBuild:
			p.SendMessage("I've no reason to search through their crates.")
		case d.stateOf(p)[5] == dhStateBuilt:
			p.SendMessage("The crate is empty.")
		case p.Inventory().GetAmount(dhWaxwoodLog) >= 3 || p.Inventory().GetAmount(dhWaxwoodPlank) >= 3:
			p.SendMessage("You already have the waxwood you need.")
		case p81FreeSlots(p) < 3:
			p.Inventory().Full()
		default:
			p81Give(p, dhWaxwoodLog, 3)
			p85Play(p, []p85Step{p85ItemStatement(dhWaxwoodLog,
				"The crate contains that water-repellant waxwood Old Man Yarlo described. You take some.")})
		}
		return
	}
	index, ok := dhPieceByLoc[event.ObjectID]
	if !ok || !dhInHouse(event.Location) {
		return
	}
	stage := d.quest.GetStage(p)
	piece := dhPieces[index]
	state := d.stateOf(p)[index]
	option := p81OptionOf(event)
	switch option {
	case "demolish", "remove":
		event.Handled = true
		if stage < dhStageRemove || state >= dhStateHotspot {
			return
		}
		d.setPieceState(p, index, dhStateHotspot)
		p.PerformAnimation(dhRemoveAnim, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(dhRemoveSounds[p81RandInt(len(dhRemoveSounds))], 0, 0)
		}
		p.SendMessage("You remove the broken " + piece.name + ".")
		if dhAllRemoved(d.stateOf(p)) && stage < dhStageRemoved {
			d.quest.SetStage(p, dhStageRemoved)
		}
	case "build":
		event.Handled = true
		if stage < dhStageBuild {
			p.SendMessage("I should talk to Old Man Yarlo about his plans first.")
			return
		}
		if state != dhStateHotspot {
			return
		}
		if toolMessage := d.missingToolMessage(p); toolMessage != "" {
			p.SendMessage(toolMessage)
			return
		}
		if !d.canBuild(p, piece, piece.nails) {
			suffix := ""
			if piece.nails > 0 {
				suffix = " of any type"
			}
			p.SendMessage("You need " + dhBuildRequirements(piece) + suffix + " to build that.")
			return
		}
		d.startBuild(p, index)
	}
}

func (d *daddysHome) hasWaxwoodReady(p *game.Player) bool {
	return d.quest.GetStage(p) >= dhStageBuild && d.stateOf(p)[5] != dhStateBuilt &&
		p.Inventory().GetAmount(dhWaxwoodLog) >= 3
}

func (d *daddysHome) convertWaxwood(p *game.Player, npcID int) {
	if p.Inventory().GetAmount(dhWaxwoodLog) < 3 {
		dhSay(p, npcID, []string{"You'll need to bring me some more of that waxwood."}, nil)
		return
	}
	p81Delete(p, dhWaxwoodLog, 3)
	p81Give(p, dhWaxwoodPlank, 3)
	dhSay(p, npcID, []string{"That old geezer? Oh, alright. I won't charge for this, since it's for him."},
		func() { p.SendMessage("The sawmill operator gives you three waxwood planks.") })
}

func (d *daddysHome) sawmillTalk(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NpcID != dhSawmillID {
		return
	}
	if strings.ToLower(p81NpcOptionOf(event)) != "talk-to" || !d.hasWaxwoodReady(event.Player) {
		return
	}
	event.Handled = true
	p, npcID := event.Player, event.NpcID
	dhSay(p, npcID, []string{
		"Do you want me to make some planks for you? I can make planks from wood, oak, teak and mahogany logs. Or would you like to buy some other housing supplies?",
	}, func() {
		dhChoose(p, []dhMenuEntry{
			{"I need some waxwood planks for Old Man Yarlo.", func() { d.convertWaxwood(p, npcID) }},
			{"Nothing, thanks.", func() {
				dhSay(p, npcID, []string{"Well come back when you want some. You'll struggle to find quality planks anywhere but here!"}, nil)
			}},
		})
	})
}

// ---- Yarlo ----

func (d *daddysHome) remainingFurniture(p *game.Player) []dhPiece {
	state := d.stateOf(p)
	var left []dhPiece
	for i, piece := range dhPieces {
		if state[i] < dhStateHotspot {
			left = append(left, piece)
		}
	}
	return left
}

func dhDescribeRemaining(left []dhPiece) []string {
	var lines []string
	first := []string{"You still need to remove:"}
	for i := 0; i < len(left) && i < 3; i++ {
		first = append(first, "- "+left[i].removalDesc)
	}
	lines = append(lines, strings.Join(first, "<br>"))
	for i := 3; i < len(left); i += 3 {
		var rows []string
		for j := i; j < len(left) && j < i+3; j++ {
			rows = append(rows, "- "+left[j].removalDesc)
		}
		lines = append(lines, strings.Join(rows, "<br>"))
	}
	return lines
}

func (d *daddysHome) yarloIntro(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"What brings you here, young man?",
		dhPlayerLine("Marlo sent me to fix your furniture."),
		"My boy Marlo sent you? Oh yes, you've come to help with my furniture. It's in a terrible state. You'll want to start by removing all the tatty old furniture.",
		"There are two stools, two tables, a chair and a rotten carpet to replace. I need a better bed too. Let me know when you've removed all the old furniture.",
	}, func() {
		d.quest.SetStage(p, dhStageRemove)
		d.sendFurniture(p)
	})
}

func (d *daddysHome) yarloRemovalProgress(p *game.Player, npcID int) {
	left := d.remainingFurniture(p)
	if len(left) == 0 {
		d.yarloAfterRemoval(p, npcID)
		return
	}
	if len(left) == len(dhPieces) {
		dhSay(p, npcID, []string{
			"Ah, young man, how's the redecoration coming on?",
			dhPlayerLine("What am I supposed to be doing again?"),
			"You'll want to start by removing all the tatty old furniture. There are two stools, two tables, a chair and a rotten carpet to remove, as well as the campbed. Let me know when you've done that.",
		}, nil)
		return
	}
	lines := []string{
		"Ah, young man, how's the redecoration coming on?",
		dhPlayerLine("I've been removing the old furniture."),
	}
	lines = append(lines, dhDescribeRemaining(left)...)
	dhSay(p, npcID, lines, nil)
}

func (d *daddysHome) furnitureBriefing(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"Now, I was just getting round to telling you about the furniture I want you to build for me. For a start, I'd like two new stools, two new tables and a new chair.",
		"Some basic wooden planks and some nails should do, for those. I won't ask for anything more fancy - it'd only get stolen anyway, in this neighbourhood.",
		"I'll want a new carpet too. They can really change the atmosphere of a room, you know! You can buy cloth at the sawmill to make one.",
		"Now, for the bed, I've got something special in mind. This town's quite damp, and I don't want the moisture rising up the bed into my blankets. But I've found some wood that resists water.",
		"Those abandoned crates in the kitchen were here when I moved in, and I found they contain waxwood logs. Waxwood isn't much used in carpentry, but it resists water, so I want a bed made from that.",
		"You'll have to take three logs from the crate to the sawmill. The chap there will turn them into planks if you mention my name - I've known his family for years.",
		"I think that's everything - two stools, two tables, a chair, a bed and a carpet. Off you trot, young man. I'll be here if you have any questions.",
	}, func() {
		d.quest.SetStage(p, dhStageBuild)
		d.sendFurniture(p)
	})
}

func (d *daddysHome) playLecture(p *game.Player, npcID int) {
	if d.scenes.Get(p) != nil {
		return
	}
	d.scenes.Fade(p, true)
	d.scenes.Hold(p)
	d.scenes.Controls(p, true, true)
	home := game.Location{X: 3240, Y: 3395, Z: 0}
	at := SourceTile{X: dhCutsceneX + 3, Y: dhCutsceneY + 3, Z: 0}
	scene := d.scenes.Open(p, "daddys-home-lecture",
		[]SceneBounds{{dhCutsceneX, dhCutsceneX + 7, dhCutsceneY, dhCutsceneY + 7, 0}},
		SceneRules{}, OpenOptions{
			Instance: &SceneInstance{SourceChunkX: 232, SourceChunkY: 887, Size: 1},
			At:       &at,
			Exit:     &home,
		})
	if scene == nil {
		return
	}
	d.lectureNPC[scene] = npcID
	d.lectureFinished[scene] = false
	face := SourceTile{X: dhCutsceneX + 4, Y: dhCutsceneY + 3, Z: 0}
	d.scenes.Actor(scene, dhBuilderID, SourceTile{X: dhCutsceneX + 5, Y: dhCutsceneY + 5, Z: 0}, &face)
	d.scenes.Later(scene, 2, func() {
		if d.scenes.Get(p) != scene {
			return
		}
		d.scenes.Camera(p,
			CameraTile{X: dhCutsceneX + 3, Y: dhCutsceneY + 7, Height: 350},
			CameraTile{X: dhCutsceneX + 3, Y: dhCutsceneY + 3, Height: 50},
			DefaultCameraRates)
		d.scenes.Fade(p, false)
		d.scenes.Loc(scene, SceneLoc{ID: 6752, Tile: SourceTile{X: dhCutsceneX + 4, Y: dhCutsceneY + 3, Z: 0}, Type: 10, Face: 2}, nil)
		d.scenes.Loc(scene, SceneLoc{ID: 6768, Tile: SourceTile{X: dhCutsceneX, Y: dhCutsceneY + 1, Z: 0}, Type: 10, Face: 0}, nil)
		d.scenes.Loc(scene, SceneLoc{ID: 6780, Tile: SourceTile{X: dhCutsceneX + 3, Y: dhCutsceneY + 7, Z: 0}, Type: 10, Face: 1}, nil)
	})
	for index, line := range dhCutsceneLines {
		line := line
		d.scenes.Later(scene, 8+index*8, func() {
			if d.scenes.Get(p) != scene {
				return
			}
			game.SendStatementDialogue(p, line, false)
		})
	}
	d.scenes.Later(scene, 8+len(dhCutsceneLines)*8+20, func() {
		d.finishLecture(p, scene)
	})
}

func (d *daddysHome) finishLecture(p *game.Player, scene *Scene) {
	if scene == nil || d.lectureFinished[scene] {
		return
	}
	d.lectureFinished[scene] = true
	d.scenes.Fade(p, true)
	d.scenes.Later(scene, 2, func() {
		d.scenes.End(p, false)
		p81Move(p, game.Location{X: 3240, Y: 3395, Z: 0})
		d.scenes.Fade(p, false)
		d.scenes.Controls(p, false, false)
		d.quest.SetStage(p, dhStageBuild)
		d.sendFurniture(p)
		d.furnitureBriefing(p, d.lectureNPC[scene])
	})
}

func (d *daddysHome) onCutsceneEnd(p *game.Player, scene *Scene, logout bool) {
	if scene == nil || scene.Name != "daddys-home-lecture" {
		return
	}
	d.scenes.CloseFade(p)
	if d.lectureFinished[scene] {
		return
	}
	if !logout {
		p81Move(p, game.Location{X: 3240, Y: 3395, Z: 0})
	}
	d.quest.SetStage(p, dhStageBuild)
	d.sendFurniture(p)
	if !logout {
		p.SendMessage("You can ask Old Man Yarlo about Construction again.")
	}
}

func (d *daddysHome) yarloLecture(p *game.Player, npcID int, listen bool) {
	if listen {
		d.playLecture(p, npcID)
		return
	}
	dhSay(p, npcID, []string{
		"You young people are always rushing around trying to optimise the fun out of life. There are other ways to enjoy the world, you know! But I'm sure you know best.",
	}, func() { d.furnitureBriefing(p, npcID) })
}

func (d *daddysHome) yarloAfterRemoval(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"Ah, young man, how's the redecoration coming on?",
		dhPlayerLine("I've finished removing all the old furniture."),
		"Jolly good, young man. Now, we'll need to have a talk about what you'll build for me to replace it.",
	}, func() {
		dhChoose(p, []dhMenuEntry{
			{"Listen to Yarlo.", func() { d.yarloLecture(p, npcID, true) }},
			{"Skip Yarlo's lecture. He'll offer it later if you like.", func() { d.yarloLecture(p, npcID, false) }},
		})
	})
}

func (d *daddysHome) offerTools(p *game.Player, npcID int) {
	var missing []int
	if !p81Has(p, dhHammerID, 1) {
		missing = append(missing, dhHammerID)
	}
	if !d.hasSaw(p) {
		missing = append(missing, dhSawID)
	}
	if len(missing) == 0 {
		dhSay(p, npcID, []string{"You've got a hammer and a saw. I wouldn't be able to offer you anything else."}, nil)
		return
	}
	var offerNext func()
	offerNext = func() {
		if len(missing) == 0 {
			dhClose(p)
			return
		}
		itemID := missing[0]
		missing = missing[1:]
		name := "saw"
		if itemID == dhHammerID {
			name = "hammer"
		}
		dhSay(p, npcID, []string{"Would you like a " + name + "? I can spare one."}, func() {
			dhChoose(p, []dhMenuEntry{
				{"Yes please.", func() { d.giveTool(p, itemID); offerNext() }},
				{"No thanks.", func() { offerNext() }},
			})
		})
	}
	offerNext()
}

func (d *daddysHome) yarloBuildingHelp(p *game.Player, npcID int) {
	dhChoose(p, []dhMenuEntry{
		{"How do I build furniture?", func() {
			dhSay(p, npcID, []string{
				"Ah. Look in the place where the new furniture will go...",
				"A talented builder will see a vision there of the furniture they could build. Interact with that, and you should find you can build furniture.",
				"You'll need a hammer and saw. I can supply those if you need them.",
			}, nil)
		}},
		{"Where do I get planks, nails and cloth?", func() {
			dhSay(p, npcID, []string{
				"From the sawmill! They sell nails and cloth at reasonable prices. You'd have to take your own logs there, though, to get planks, but there are plenty of trees to chop nearby.",
				"Watch out, though - nails can bend, if you're not careful. You should probably get some spares, just in case.",
			}, nil)
		}},
		{"I need some tools.", func() { d.offerTools(p, npcID) }},
		{"Tell me about the waxwood for the bed.", func() {
			dhSay(p, npcID, []string{
				"This town's quite damp, and I don't want the moisture rising up the bed into my blankets. But I've found some wood that resists water.",
				"Those abandoned crates in the kitchen were here when I moved in, and I found they contain waxwood logs. Waxwood isn't much used in carpentry, but it resists water, so I want a bed made from that.",
				"You'll have to take three logs from the crate to the sawmill. The chap there will turn them into planks if you mention my name.",
			}, nil)
		}},
		{"I'll get on with it.", func() { dhClose(p) }},
	})
}

func (d *daddysHome) yarloBuilding(p *game.Player, npcID int) {
	if dhAllBuilt(d.stateOf(p)) {
		if d.quest.GetStage(p) < dhStageReward {
			d.quest.SetStage(p, dhStageReward)
		}
		dhSay(p, npcID, []string{
			"That's everything! Thank you so much, young man. Trot off back to my boy Marlo, now. He'll have something for you.",
			dhPlayerLine("Okay, I'll head back to Marlo."),
		}, nil)
		return
	}
	dhSay(p, npcID, []string{"Do you need some help with the building work, young man?"},
		func() { d.yarloBuildingHelp(p, npcID) })
}

func (d *daddysHome) yarloTalk(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NpcID != dhYarloID {
		return
	}
	if strings.ToLower(p81NpcOptionOf(event)) != "talk-to" {
		return
	}
	p := event.Player
	stage := d.quest.GetStage(p)
	if stage == 0 {
		return
	}
	event.Handled = true
	switch {
	case stage == dhStageStarted:
		d.yarloIntro(p, event.NpcID)
	case stage < dhStageBuild:
		d.yarloRemovalProgress(p, event.NpcID)
	case stage < dhStageReward:
		d.yarloBuilding(p, event.NpcID)
	case stage < dhStageComplete:
		dhSay(p, event.NpcID, []string{
			"Hello again, young man. Has my boy Marlo rewarded you yet?",
			dhPlayerLine("Not yet. I'll get round to visiting him soon."),
			"Yes, you should do that. You've earned it.",
		}, nil)
	default:
		dhSay(p, event.NpcID, []string{
			"Hello again, young man. You really did wonders for my little home. I feel so much happier living here now.",
		}, func() {
			dhChoose(p, []dhMenuEntry{
				{"That's good to hear. Goodbye now.", func() { dhClose(p) }},
				{"Tell me about more things I can do with Construction.", func() {
					dhSay(p, event.NpcID, []string{
						"As a builder, in your own house, you can create your own rooms full of furniture.",
						"All this could be yours, if you train Construction!",
					}, nil)
				}},
			})
		})
	}
}

// ---- Marlo ----

func (d *daddysHome) marloCompanyInfo(p *game.Player, npcID int, back func()) {
	dhSay(p, npcID, []string{
		"Oh, we redecorate people's houses, fixing things and building new furniture. Mending cabinets, building new chairs and tables - things like that.",
		"When a client hires us to redecorate their house, we send a builder round to do the job, and we ensure the builder's paid for their work.",
		"We can't hire you for that kind of work now, but perhaps you could do me a little favour instead, if you're willing. I can pay!",
	}, back)
}

func (d *daddysHome) marloMainMenu(p *game.Player, npcID int) {
	dhChoose(p, []dhMenuEntry{
		{"What kind of favour do you want me to do?", func() { d.marloFavour(p, npcID) }},
		{"What does this Mahogany Homes company do?", func() {
			d.marloCompanyInfo(p, npcID, func() { d.marloMainMenu(p, npcID) })
		}},
		{"Maybe another time.", func() { dhClose(p) }},
	})
}

func (d *daddysHome) marloFavour(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"Well, you see, it's about my dad. His house is really decrepit. I need someone to rip out the broken furniture and build him some better stuff. I'll pay you if you do it.",
	}, func() {
		dhChoose(p, []dhMenuEntry{
			{"Aren't you in a construction company yourself though?", func() { d.marloFavourConcern(p, npcID, true) }},
			{"Why has he got such a bad house?", func() { d.marloFavourConcern(p, npcID, false) }},
			{"Tell me more about the job.", func() { d.marloJobDetails(p, npcID) }},
			{"I'd rather not.", func() { dhSay(p, npcID, []string{"Okay, suit yourself."}, nil) }},
		})
	})
}

func (d *daddysHome) marloFavourConcern(p *game.Player, npcID int, company bool) {
	var lines []string
	if company {
		lines = []string{
			"See, my dad just - um - found the house. No-one was using it, so he just settled in. It's all perfectly harmless, and he's a sick old man anyway, so...",
			"Basically, he's not really meant to be there. And we'd prefer that the landlord not find out, so we're keeping this job off the record. I'll pay you myself.",
		}
	} else {
		lines = []string{
			"Some kind of economic downturn wiped out his pension plans. It happens more often than you'd think. But I'd rather not talk about it. Can you help him, though?",
		}
	}
	dhSay(p, npcID, lines, func() { d.marloFavour(p, npcID) })
}

func (d *daddysHome) marloJobDetails(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"Nothing too hard. You'll have to rip out the broken furniture, then build replacements. Dad will talk you through it - he's a retired carpenter himself. He loves talking about construction.",
	}, func() {
		dhChoose(p, []dhMenuEntry{
			{"Aren't you in a construction company yourself though?", func() { d.marloFavourConcern(p, npcID, true) }},
			{"Why has he got such a bad house?", func() { d.marloFavourConcern(p, npcID, false) }},
			{"Tell me where he lives, and I'll do the job.", func() { d.marloAccept(p, npcID) }},
			{"I'd rather not.", func() { dhSay(p, npcID, []string{"Okay, suit yourself."}, nil) }},
		})
	})
}

func (d *daddysHome) marloAccept(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{
		"Fabulous! Dad lives in the south-east of Varrock, west of Aubury's Rune Shop. His name's Yarlo. Old Man Yarlo, they call him.",
	}, func() {
		if d.quest.GetStage(p) < dhStageStarted {
			d.quest.SetStage(p, dhStageStarted)
			p.SendMessage(dhStartMessage)
		}
	})
}

func (d *daddysHome) marloProgress(p *game.Player, npcID int) {
	dhSay(p, npcID, []string{"How are you getting on with helping my dad?"}, func() {
		dhChoose(p, []dhMenuEntry{
			{"Where did you say he lived?", func() {
				dhSay(p, npcID, []string{
					"Dad lives in the south-east of Varrock, west of Aubury's Rune Shop. His name's Yarlo. Old Man Yarlo, they call him. He's sure to be at home, so keep looking around.",
				}, nil)
			}},
			{"Maybe another time.", func() { dhClose(p) }},
		})
	})
}

func (d *daddysHome) marloReward(p *game.Player, npcID int, ownsHouse *bool) {
	var lines []string
	if ownsHouse != nil && !*ownsHouse {
		lines = []string{
			"Now, I can't spare very much money, but I've persuaded the Estate Agent to let me give you a house of your own. You'll be able to decorate it, like you did for my dad's house.",
			"Normally a new house costs 1,000 coins, so that's a bit of a saving. Also, I've got a crate of supplies to help you decorate it.",
			"I've included some handy spell tablets that'll take you to your house, to cut down on the walking a bit, as well as one for visiting my boss in Falador. Let me tell you some tricks of the trade too...",
		}
	} else {
		lines = []string{
			"Now, I can't spare very much money, but I've got some supplies in this crate that might help with your own Construction work.",
			"I've included some handy spell tablets that'll take you to your house, to cut down on the walking a bit, as well as one for visiting my boss in Falador. Now, let me tell you some tricks of the trade too...",
		}
	}
	dhSay(p, npcID, lines, func() { d.quest.Complete(p, CompleteOptions{}) })
}

func (d *daddysHome) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillConstruction, 400)
	grant := map[string]any{"player": p, "granted": false}
	d.api.EmitCustomEvent("construction:grant-house", grant)
	if granted, _ := grant["granted"].(bool); !granted {
		giveReward(p, dhCoinsID, 1000)
	}
}

func (d *daddysHome) marloRewardMenu(p *game.Player, npcID int) {
	owns := map[string]any{"player": p}
	d.api.EmitCustomEvent("construction:owns-house", owns)
	var ownsHouse *bool
	if value, ok := owns["owns"].(bool); ok {
		ownsHouse = &value
	}
	dhSay(p, npcID, []string{
		dhPlayerLine("I've finished building the new furniture for your dad."),
		"That's wonderful news! Dad's going to be so much happier. I'm very grateful! Now, I promised to pay you for your work...",
	}, func() {
		dhChoose(p, []dhMenuEntry{
			{"Yeah, what have you got for me?", func() { d.marloReward(p, npcID, ownsHouse) }},
			{"Can I do some other kind of building work for you?", func() {
				dhSay(p, npcID, []string{
					"I'm so sorry, but you're not qualified to do contracts for Mahogany Homes yet. Just keep helping my dad, for now, and perhaps I can sort that out for you.",
				}, nil)
			}},
			{"Maybe another time.", func() { dhClose(p) }},
		})
	})
}

func (d *daddysHome) marloTalk(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.NpcID != dhMarloID && event.NpcID != dhMarlo2ID {
		return
	}
	if strings.ToLower(p81NpcOptionOf(event)) != "talk-to" {
		return
	}
	p := event.Player
	stage := d.quest.GetStage(p)
	if stage >= dhStageComplete {
		if d.ownsCrate(p) || p81Attr(p, dhCrateOpenedAttr) == 1 {
			return
		}
		event.Handled = true
		dhSay(p, event.NpcID, []string{
			"I haven't forgotten that I promised to pay you for your help. Did you lose that crate I gave you?",
			dhPlayerLine("Yes, I'm afraid so."),
			"Here, take another one. Try not to lose it this time!",
		}, func() {
			if p81FreeSlots(p) == 0 {
				p.SendMessage("You need a free inventory slot to take the crate.")
				return
			}
			p81Give(p, dhMarlosCrate, 1)
		})
		return
	}
	event.Handled = true
	switch {
	case stage == 0:
		dhSay(p, event.NpcID, []string{
			"Hello - it's lovely to see a Mahogany Homes contractor on their rounds! Now, can I help you with something? Or might you be able to do me a little favour?",
		}, func() { d.marloMainMenu(p, event.NpcID) })
	case stage < dhStageReward:
		d.marloProgress(p, event.NpcID)
	default:
		d.marloRewardMenu(p, event.NpcID)
	}
}

func (d *daddysHome) crateSlotsNeeded(p *game.Player) int {
	needed := 0
	defs := p.ItemDefinitions()
	for _, content := range dhCrateContents {
		itemID, amount := content[0], content[1]
		if defs != nil && defs.IsStackable(itemID) {
			if p.Inventory().GetAmount(itemID) == 0 {
				needed++
			}
		} else {
			needed += amount
		}
	}
	return needed
}

func (d *daddysHome) openCrate(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != dhMarlosCrate {
		return false
	}
	p, slot := event.Player, event.Slot
	if p.Inventory().ItemAt(slot).ID() != dhMarlosCrate {
		return false
	}
	if p81Attr(p, dhCrateOpenedAttr) == 1 {
		p.Inventory().DeleteAtSlot(slot, 1, true)
		p.SendMessage("You have already opened Marlo's crate.")
		return true
	}
	needed := max(0, d.crateSlotsNeeded(p)-1)
	if p81FreeSlots(p) < needed {
		p.SendMessage("You need " + itoa(needed) + " free inventory slots to open Marlo's crate.")
		return true
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	p.SetAttribute(dhCrateOpenedAttr, 1)
	for _, content := range dhCrateContents {
		p81Give(p, content[0], content[1])
	}
	p85Play(p, []p85Step{p85ItemStatement(dhMarlosCrate,
		"You open Marlo's crate and take out the Construction supplies inside.")})
	return true
}

func (d *daddysHome) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dhStageComplete:
		return []string{
			"<str>I helped Marlo's father renovate his house.</str>",
			"<str>Marlo rewarded me with a crate of Construction supplies.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	case stage >= dhStageReward:
		return []string{"Old Man Yarlo is pleased with his new furniture.",
			"I should return to <col=800000>Marlo</col> in Varrock for my reward."}
	case stage >= dhStageBuilt:
		return []string{"I've rebuilt all the furniture in <col=800000>Old Man Yarlo's</col> house.",
			"I should talk to him again."}
	case stage >= dhStageBuild:
		return []string{
			"I need to build two stools, two tables, a chair, a carpet and a bed.",
			"The bed needs <col=800000>waxwood planks</col>; the crate in the kitchen has the logs.",
		}
	case stage >= dhStageRemoved:
		return []string{"I've removed all the old furniture.",
			"I should talk to <col=800000>Old Man Yarlo</col> again."}
	case stage >= dhStageRemove:
		return []string{"I need to remove the broken furniture in Yarlo's house:",
			"two stools, two tables, a chair, the campbed and the rotten carpet."}
	case stage >= dhStageStarted:
		return []string{"Marlo asked me to help his father, <col=800000>Old Man Yarlo</col>,",
			"in his house in south-east Varrock, west of Aubury's Rune Shop."}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Marlo</col> in the",
			"<col=800000>Varrock Estate Agent's</col> office.",
		}
	}
}

func registerDaddysHome(rt *runtime, api *plugins.Api) *daddysHome {
	d := &daddysHome{
		rt: rt, api: api,
		lectureNPC:      map[*Scene]int{},
		lectureFinished: map[*Scene]bool{},
		builds:          map[*game.Player]*dhBuild{},
	}
	d.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd:             d.onCutsceneEnd,
		RecoveryAttribute: dhLectureExitAttr,
	})
	api.PersistAttribute(dhFurnitureAttr, []any{0, 0, 0, 0, 0, 0, 0})
	api.PersistAttribute(dhCrateOpenedAttr, 0)
	api.PersistAttribute(dhQPCreditedAttr, false)
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "daddys_home",
		Name:            "Daddy's Home",
		VarpID:          dhVarp,
		HasVarp:         true,
		VarbitID:        dhVarbitStatus,
		HasVarbit:       true,
		StartedValue:    intPtr(dhStageStarted),
		CompletionValue: intPtr(dhStageComplete),
		QuestPoints:     1,
		RewardItemID:    intPtr(dhMarlosCrate),
		ScrollItemID:    intPtr(dhSawID),
		OtherRewards: []string{
			"A house in Rimmington",
			"400 Construction XP",
			"A crate of supplies",
		},
		OnReward:     d.onReward,
		BuildJournal: d.journal,
	})
	api.OnBeforeNpcInteraction(d.marloTalk)
	api.OnBeforeNpcInteraction(d.yarloTalk)
	api.OnBeforeNpcInteraction(d.sawmillTalk)
	api.OnObjectInteraction(d.handleObject)
	api.OnItemActionNamed("Marlo's crate", map[string]plugins.ItemActionHandler{
		"Open": d.openCrate,
	}, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			d.sendFurniture(event.Player)
			d.creditQuestPoint(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(d.builds, event.Player)
		}
	})
	return d
}
