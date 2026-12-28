package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Writing's on the Wall (members, 1 Quest Point),
// ported from TheWritingsOnTheWall.Quest.js (1,604 lines).
//
// Betty at Land's End, Sergeant Hudson's permission, the
// Land's End evidence and witnesses, the report to Hudson,
// Betty and the clues at her uncle's house in Hosidius,
// Port Piscarilius (the cell, Jensen's house), the
// Shayzien crime scene, the island hideout and the finale,
// and the reward.
//
// The generated npc-dialogues export has no transcript for
// these NPCs, so upstream replays the conversations from
// the Wiki transcript text; this port transcribes them
// equivalently through the p85 step player (the Daddy's
// Home precedent). The Wiki marks the transcript
// incomplete; those cases are not invented.
//
// Cache facts (rev 242): quest id 219, start NPC Betty
// (16845 base; child 16850), completion value 48,
// requirements Agility 22 and Thieving 20, rewards 2,500
// Agility and 2,500 Thieving XP and an amulet of sight.
// The stage is varbit 16800 ("wotw", bits 0-8 of varp
// 6242); flag varbits 16801-16834 live in varps 6242/6243.
// The cache's NPC/loc transforms key visibility on the
// stage value, so the stage numbers sit inside those
// windows: 0 not started, 1 told to find Hudson, 4
// permission to investigate, 8 all Land's End evidence
// found, 12 reported and at the uncle's house (10 unused),
// 16 in the basement, 20 all Hosidius clues found, 22 the
// arrest (passed through), 24 in the cell, 26 plank out,
// 30 Jensen's house done, 32 back in the cell, 34 the cell
// wall read, 36 the war tent scene done, 40 all Shayzien
// clues found, 44 the finale seen, 48 complete.
//
// Durable sub-state: "writings-on-the-wall:flags" (the
// evidence flag levels, mirrored to their varbits) and
// "writings-on-the-wall:asked" (question-menu history).
//
// Gaps/approximations (upstream's own, kept): the guard
// catch rule in Jensen's house is an unconfirmed guess;
// several cutscenes are statement lines; the drawers'
// blood flag has no cache varbit.

const (
	wotwStageVarbit = 16800
	wotwVarp        = 6242

	wotwBettyNPC          = 16850
	wotwBettyPreRevealNPC = 16853
	wotwHudsonNPC         = 16861
	wotwBreimanNPC        = 16866
	wotwCampterNPC        = 16871
	wotwGuardOneNPC       = 16867
	wotwGuardTwoNPC       = 16872
	wotwMonkNPC           = 16873
	wotwJoyceNPC          = 16874
	wotwHugorNPC          = 7478
	wotwLanNPC            = 16805
	wotwKyleNPC           = 16875

	wotwAgilityRequirement  = 22
	wotwThievingRequirement = 20

	wotwStageStarted      = 1
	wotwStagePermitted    = 4
	wotwStageReport       = 8
	wotwStageReported     = 10
	wotwStageUncle        = 12
	wotwStageBasement     = 16
	wotwStageClues        = 20
	wotwStagePiscarilius  = 22
	wotwStageCell         = 24
	wotwStageEscaped      = 26
	wotwStageJensenDone   = 30
	wotwStageCellBlood    = 32
	wotwStageDecode       = 34
	wotwStageShayzien     = 36
	wotwStageShayzienDone = 40
	wotwStageFinale       = 44
	wotwStageComplete     = 48

	wotwFlagsAttribute = "writings-on-the-wall:flags"
	wotwAskedAttribute = "writings-on-the-wall:asked"

	wotwCertificateInterface = 984
	wotwDrawersInterface     = 985
	wotwLetterHosidiusIface  = 986
	wotwLetterLandsEndIface  = 987
	wotwNewsInterface        = 988
	wotwHideoutInterface     = 989
	wotwBloodLandsEndIface   = 990
	wotwBloodCellInterface   = 991
	wotwBloodShayzienIface   = 992

	wotwJacksLetterItem   = 34756
	wotwNewspaperItem     = 34757
	wotwBloodyKnifeItem   = 34758
	wotwHumanHeadItem     = 34759
	wotwBernardsLetter    = 34760
	wotwCertificateItem   = 34761
	wotwAmuletOfSightItem = 34762
	wotwCoinsItem         = 995
	wotwAmuletPrice       = 1500

	wotwShelvesLandsEnd = 50798
	wotwButcherBed      = 50799
	wotwFrontDoor       = 50800
	wotwBackDoor        = 50801
	wotwWindow          = 50803
	wotwCompostBin      = 50808
	wotwBookcase        = 50810
	wotwCellWall        = 50812
	wotwDrawersJensen   = 50819
	wotwWardrobeJensen  = 63314
	wotwBedJensen       = 63315
	wotwPlant           = 63325
	wotwHideoutLadder   = 63326
	wotwShelvesShayzien = 63322
	wotwBasementLadder  = 41428
	wotwHouseLadder     = 41427

	wotwStartMessage = "You've started a new quest: <col=081190>The Writing's on the Wall</col>"
)

// wotwFlagVarbits maps each evidence flag to its cache
// varbit (0 = no cache varbit).
var wotwFlagVarbits = map[string]int{
	"letter": 16801, "hands": 16802, "wall": 16803, "news": 16804,
	"knife": 16805, "butcherQuestioned": 16806, "history": 16807,
	"bettyAlibi": 16808, "hugorAlibi": 16809, "foundWindow": 16811,
	"hosidiusHead": 16812, "certificate": 16813, "uncleJob": 16816,
	"drinkingHabits": 16817, "strangerInfo": 16818,
	"confrontationInfo": 16819, "piscHead": 16820, "piscFeet": 16821,
	"cellBlood": 16822, "piscTorso": 16823, "piscDagger": 16824,
	"piscWardrobe": 16825, "piscBed": 16826, "plankRemoved": 16834,
	"drawersBlood": 0, "shayzienWall": 16827, "shayzienShelves": 16828,
	"shayzienEyes": 16829, "shayzienVictimInfo": 16830,
	"shayzienWitness": 16831, "shayzienHands": 16832,
}

// wotwRequiredLevel is the flag level at which evidence
// counts (default 1).
var wotwRequiredLevel = map[string]int{
	"letter": 2, "news": 2, "hosidiusHead": 2, "certificate": 2,
}

var (
	wotwLandsEndEvidence = []string{
		"letter", "news", "wall", "knife", "butcherQuestioned",
		"history", "hugorAlibi",
	}
	wotwHosidiusClues = []string{
		"hosidiusHead", "certificate", "uncleJob", "strangerInfo",
		"drinkingHabits", "confrontationInfo",
	}
	wotwShayzienClues = []string{
		"shayzienWall", "shayzienShelves", "shayzienEyes",
		"shayzienHands", "shayzienWitness",
	}
	wotwJensenClues = []string{
		"piscHead", "piscFeet", "piscTorso", "piscDagger",
		"piscWardrobe", "piscBed",
	}

	wotwBodyLandsEnd  = map[int]bool{50789: true, 50790: true, 50791: true, 50792: true}
	wotwBloodLandsEnd = map[int]bool{50793: true, 50794: true, 50795: true}
	wotwBodyBasement  = map[int]bool{50804: true, 50805: true, 50806: true}
	wotwBodyJensen    = map[int]bool{50815: true, 50816: true, 50817: true}
	wotwBloodCell     = map[int]bool{63309: true, 63310: true}
	wotwBodyEdwards   = map[int]bool{63316: true, 63317: true, 63318: true}
	wotwBloodShayzien = map[int]bool{63320: true, 63321: true}
	wotwBloodHideout  = map[int]bool{63327: true, 63328: true}
)

// Approximate tiles: Land's End from the quest start map,
// Hosidius from the Wiki's house polygon.
var (
	wotwTileBetty          = game.Location{X: 1519, Y: 3438, Z: 0}
	wotwTileHudson         = game.Location{X: 1518, Y: 3440, Z: 0}
	wotwTileBreiman        = game.Location{X: 1521, Y: 3441, Z: 0}
	wotwTileCampter        = game.Location{X: 1517, Y: 3437, Z: 0}
	wotwTileBettyOutside   = game.Location{X: 1786, Y: 3519, Z: 0}
	wotwTileBettyInside    = game.Location{X: 1748, Y: 9936, Z: 0}
	wotwTileJoyce          = game.Location{X: 1777, Y: 3524, Z: 0}
	wotwTileCellBetty      = game.Location{X: 1787, Y: 3781, Z: 0}
	wotwTileGuardOne       = game.Location{X: 1757, Y: 3776, Z: 0}
	wotwTileGuardTwo       = game.Location{X: 1757, Y: 3780, Z: 0}
	wotwTileShayzienArrive = game.Location{X: 1451, Y: 3638, Z: 0}
	wotwTileShayzienHudson = game.Location{X: 1451, Y: 3640, Z: 0}
	wotwTileShayzienBreim  = game.Location{X: 1453, Y: 3639, Z: 0}
	wotwTileShayzienCampt  = game.Location{X: 1449, Y: 3638, Z: 0}
	wotwTileKyle           = game.Location{X: 1452, Y: 3629, Z: 0}
	wotwTileHudsonHideout  = game.Location{X: 1624, Y: 9940, Z: 0}
	wotwTileHudsonAdmin    = game.Location{X: 1521, Y: 3567, Z: 0}
	wotwTileMonk           = game.Location{X: 1787, Y: 3512, Z: 0}
	wotwTileCell           = game.Location{X: 1788, Y: 3781, Z: 0}
	wotwTileBasementArrive = game.Location{X: 1749, Y: 9936, Z: 0}
	wotwTileBasementExit   = game.Location{X: 1785, Y: 3524, Z: 0}
	wotwTileHideoutArrive  = game.Location{X: 1623, Y: 9934, Z: 0}
	wotwTileIslandExit     = game.Location{X: 1617, Y: 3584, Z: 0}
	wotwTileCellWall       = game.Location{X: 1787, Y: 3782, Z: 0}
)

// wotwBox is an axis-aligned tile area (z 0).
type wotwBox struct{ minX, maxX, minY, maxY int }

func (b wotwBox) contains(loc game.Location) bool {
	return loc.X >= b.minX && loc.X <= b.maxX &&
		loc.Y >= b.minY && loc.Y <= b.maxY
}

var (
	wotwHouseBox       = wotwBox{1784, 1789, 3521, 3527}
	wotwCellBox        = wotwBox{1786, 1790, 3779, 3782}
	wotwJensenHouseBox = wotwBox{1752, 1760, 3773, 3785}
	wotwWarTentBox     = wotwBox{1480, 1490, 3631, 3641}
)

type writingsOnTheWall struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	tracked map[*game.Player]map[string]*game.NPC
}

// ---- state ----

func wotwObjectAttr(p *game.Player, key string) map[string]any {
	if saved, ok := p.GetAttribute(key).(map[string]any); ok {
		return saved
	}
	return map[string]any{}
}

func (w *writingsOnTheWall) flagsOf(p *game.Player) map[string]any {
	return wotwObjectAttr(p, wotwFlagsAttribute)
}

func (w *writingsOnTheWall) flagLevel(p *game.Player, name string) int {
	return attrInt(w.flagsOf(p)[name])
}

func (w *writingsOnTheWall) hasFlag(p *game.Player, name string) bool {
	required := wotwRequiredLevel[name]
	if required == 0 {
		required = 1
	}
	return w.flagLevel(p, name) >= required
}

func (w *writingsOnTheWall) allFlags(p *game.Player, names []string) bool {
	for _, name := range names {
		if !w.hasFlag(p, name) {
			return false
		}
	}
	return true
}

func (w *writingsOnTheWall) askedOf(p *game.Player) map[string]any {
	return wotwObjectAttr(p, wotwAskedAttribute)
}

func (w *writingsOnTheWall) sendFlags(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	flags := w.flagsOf(p)
	for name, varbit := range wotwFlagVarbits {
		if varbit != 0 {
			sender.SendVarbit(varbit, attrInt(flags[name]))
		}
	}
}

func (w *writingsOnTheWall) setFlag(p *game.Player, name string, level ...int) {
	want := 1
	if len(level) > 0 {
		want = level[0]
	}
	if w.flagLevel(p, name) >= want {
		return
	}
	flags := map[string]any{}
	for key, value := range w.flagsOf(p) {
		flags[key] = value
	}
	flags[name] = want
	p.SetAttribute(wotwFlagsAttribute, flags)
	w.sendFlags(p)
	stage := w.quest.GetStage(p)
	if stage >= wotwStagePermitted && stage < wotwStageReport &&
		w.allFlags(p, wotwLandsEndEvidence) {
		w.setStage(p, wotwStageReport)
	}
	if stage >= wotwStageBasement && stage < wotwStageClues &&
		w.allFlags(p, wotwHosidiusClues) {
		w.setStage(p, wotwStageClues)
	}
	if stage >= wotwStageEscaped && stage < wotwStageJensenDone &&
		w.allFlags(p, wotwJensenClues) {
		w.setStage(p, wotwStageJensenDone)
	}
	if stage >= wotwStageShayzien && stage < wotwStageShayzienDone &&
		w.allFlags(p, wotwShayzienClues) {
		w.setStage(p, wotwStageShayzienDone)
	}
}

func (w *writingsOnTheWall) asked(p *game.Player, key string) {
	asked := map[string]any{}
	for k, value := range w.askedOf(p) {
		asked[k] = value
	}
	asked[key] = true
	p.SetAttribute(wotwAskedAttribute, asked)
}

func (w *writingsOnTheWall) setStage(p *game.Player, stage int) {
	w.quest.SetStage(p, stage)
	w.syncNpcs(p)
}

func (w *writingsOnTheWall) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= wotwAgilityRequirement &&
		p.Skills().MaxLevel(game.SkillThieving) >= wotwThievingRequirement
}

// ---- spawned NPCs ----

func (w *writingsOnTheWall) spawn(p *game.Player, key string, id int, tile game.Location) {
	byKey := w.tracked[p]
	if byKey == nil {
		byKey = map[string]*game.NPC{}
		w.tracked[p] = byKey
	}
	if existing := byKey[key]; existing != nil && existing.ID == id {
		return
	}
	w.remove(p, key)
	if npc := p81SpawnOwner(w.api, id, tile, p); npc != nil {
		byKey[key] = npc
	}
}

func (w *writingsOnTheWall) remove(p *game.Player, key string) {
	byKey := w.tracked[p]
	if byKey == nil || byKey[key] == nil {
		return
	}
	w.api.RemoveNpc(byKey[key])
	delete(byKey, key)
}

// syncNpcs applies the cache's visibility windows: who
// stands where at each stage.
func (w *writingsOnTheWall) syncNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := w.quest.GetStage(p)
	at := func(key string, show bool, id int, tile game.Location) {
		if show {
			w.spawn(p, key, id, tile)
		} else {
			w.remove(p, key)
		}
	}
	at("hudson", stage <= wotwStageReport, wotwHudsonNPC, wotwTileHudson)
	at("breiman", stage <= wotwStageReport, wotwBreimanNPC, wotwTileBreiman)
	at("campter", stage <= wotwStageReport, wotwCampterNPC, wotwTileCampter)
	at("betty-lands-end", stage < wotwStageUncle, wotwBettyNPC, wotwTileBetty)
	at("betty-outside", stage >= wotwStageUncle && stage < wotwStageBasement,
		wotwBettyNPC, wotwTileBettyOutside)
	at("betty-inside", stage >= wotwStageBasement && stage <= wotwStageClues,
		wotwBettyNPC, wotwTileBettyInside)
	at("joyce", stage >= wotwStageUncle && stage < wotwStagePiscarilius,
		wotwJoyceNPC, wotwTileJoyce)
	at("monk", stage >= wotwStageUncle && stage < wotwStagePiscarilius,
		wotwMonkNPC, wotwTileMonk)
	at("betty-cell", stage >= wotwStageCell && stage < wotwStageCellBlood,
		wotwBettyNPC, wotwTileCellBetty)
	shayzien := stage >= wotwStageShayzien && stage <= wotwStageShayzienDone
	at("hudson-shayzien", shayzien, wotwHudsonNPC, wotwTileShayzienHudson)
	at("breiman-shayzien", shayzien, wotwBreimanNPC, wotwTileShayzienBreim)
	at("campter-shayzien", shayzien, wotwCampterNPC, wotwTileShayzienCampt)
	at("kyle", shayzien, wotwKyleNPC, wotwTileKyle)
	at("hudson-hideout", stage == wotwStageFinale, wotwHudsonNPC, wotwTileHudsonHideout)
	at("hudson-administration", stage >= wotwStageComplete,
		wotwHudsonNPC, wotwTileHudsonAdmin)
	at("guard-one", stage >= wotwStagePiscarilius && stage <= wotwStageCellBlood,
		wotwGuardOneNPC, wotwTileGuardOne)
	at("guard-two", stage >= wotwStagePiscarilius && stage <= wotwStageCellBlood,
		wotwGuardTwoNPC, wotwTileGuardTwo)
}

// ---- dialogue ----

// Step constructors mirroring upstream's play() entries:
// N npc line, P player line, S statement box, I item
// statement, A action, O menu.
func wotwN(npcID int, text string) p85Step { return p85NPC(npcID, text) }
func wotwP(text string) p85Step            { return p85Player(text) }
func wotwS(text string) p85Step            { return p85Statement(text) }
func wotwI(itemID int, text string) p85Step {
	return p85ItemStatement(itemID, text)
}
func wotwA(fn func()) p85Step {
	return p85Act(func(*game.Player) { fn() })
}

type wotwOption struct {
	label string
	fn    func()
}

func wotwMenu(title string, options ...wotwOption) p85Step {
	_ = title // p85 choices carry no title; upstream titles are all "Select an option" style
	opts := make([]p85Option, 0, len(options))
	for _, option := range options {
		option := option
		if option.fn == nil {
			opts = append(opts, p85Opt(option.label))
		} else {
			opts = append(opts, p85Opt(option.label, wotwA(option.fn)))
		}
	}
	return p85Choice(opts...)
}

// wotwSay builds [speaker, text] pairs: "P" is the player,
// anything else the NPC.
func wotwSay(npcID int, lines ...[2]string) []p85Step {
	steps := make([]p85Step, 0, len(lines))
	for _, line := range lines {
		if line[0] == "P" {
			steps = append(steps, wotwP(line[1]))
		} else {
			steps = append(steps, wotwN(npcID, line[1]))
		}
	}
	return steps
}

func wotwPlay(p *game.Player, steps ...p85Step) { p85Play(p, steps) }

type wotwQuestion struct {
	label string
	lines []p85Step
	after func()
}

// questionMenu is a menu of questions ending in the
// transcript's exit line.
func (w *writingsOnTheWall) questionMenu(p *game.Player, npcID int, key string,
	questions []wotwQuestion, farewell, exitLabel string) {
	options := make([]wotwOption, 0, len(questions)+1)
	for _, question := range questions {
		question := question
		options = append(options, wotwOption{question.label, func() {
			w.asked(p, key+":"+question.label)
			steps := append([]p85Step(nil), question.lines...)
			steps = append(steps, wotwA(func() {
				if question.after != nil {
					question.after()
				}
				w.questionMenu(p, npcID, key, questions, farewell, exitLabel)
			}))
			p85Play(p, steps)
		}})
	}
	any := false
	for _, question := range questions {
		if w.askedOf(p)[key+":"+question.label] == true {
			any = true
		}
	}
	exit := exitLabel
	if exit == "" {
		if any {
			exit = "That's all for now."
		} else {
			exit = "Actually, I'll be back later."
		}
	}
	options = append(options, wotwOption{exit, func() {
		lines := [][2]string{{"P", exit}}
		if farewell != "" {
			lines = append(lines, [2]string{"N", farewell})
		}
		p85Play(p, wotwSay(npcID, lines...))
	}})
	wotwPlay(p, wotwMenu("Select an option", options...))
}

// ---- Betty ----

func (w *writingsOnTheWall) startQuest(p *game.Player) {
	if w.quest.GetStage(p) != 0 {
		return
	}
	wotwPlay(p,
		wotwP("Of course."),
		wotwN(wotwBettyNPC, "Thank you. Talk to Sergeant Hudson. He's in charge of the investigation. You'll need his permission to help."),
		wotwA(func() {
			w.setStage(p, wotwStageStarted)
			p.SendMessage(wotwStartMessage)
		}),
	)
}

func (w *writingsOnTheWall) talkBetty(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wotwBettyNPC {
		return false
	}
	stage := w.quest.GetStage(p)
	switch {
	case stage == 0:
		open := []p85Step{
			wotwP("Hello there. Who are you?"),
			wotwN(wotwBettyNPC, "Oh... Hello. The name's Betty."),
			wotwP("You seem upset. What's wrong?"),
		}
		if !w.meetsRequirements(p) {
			p85Play(p, append(open,
				wotwN(wotwBettyNPC, "Nothing you can help me with.")))
			return true
		}
		p85Play(p, append(open,
			wotwN(wotwBettyNPC, "My father, Jack. He's been murdered! The authorities are here, but they don't seem to care! I don't know what to do."),
			wotwP("Well, maybe I could help. I could do some investigating of my own."),
			wotwN(wotwBettyNPC, "You... You'd do that?"),
			wotwMenu("Start The Writing's on the Wall quest?",
				wotwOption{"Yes.", func() { w.startQuest(p) }},
				wotwOption{"No.", func() {
					p85Play(p, wotwSay(wotwBettyNPC,
						[2]string{"P", "Well... No. Sorry, but I don't have time. I hope it all works out for you though."},
						[2]string{"N", "I... Thank you."}))
				}},
			),
		))
	case stage == wotwStageStarted:
		p85Play(p, wotwSay(wotwBettyNPC,
			[2]string{"N", "Have you spoken to Sergeant Hudson yet?"},
			[2]string{"P", "Not yet."},
			[2]string{"N", "Please hurry."}))
	case stage >= wotwStagePermitted && stage < wotwStageReported:
		w.landsEndBetty(p, stage)
	case stage == wotwStageUncle:
		w.uncleOutside(p)
	case stage >= wotwStageBasement && stage <= wotwStageClues:
		w.uncleBasement(p, stage)
	case stage == wotwStageCell:
		p85Play(p, wotwSay(wotwBettyNPC,
			[2]string{"N", "Have you found a way out yet?"},
			[2]string{"P", "Not yet."},
			[2]string{"N", "Please hurry. We need to find out what's happened."}))
	case stage >= wotwStageEscaped && stage < wotwStageCellBlood &&
		!w.anyFlagLevel(p, wotwJensenClues):
		// The Wiki's transcript has no Betty line once
		// Jensen's body has been seen, so none is invented.
		p85Play(p, wotwSay(wotwBettyNPC,
			[2]string{"N", "What are you doing back here? You need to get over to Captain Jensen's house and then investigate whatever has happened there! Hurry!"},
			[2]string{"P", "I'll go right away."}))
	default:
		return false
	}
	return true
}

func (w *writingsOnTheWall) anyFlagLevel(p *game.Player, names []string) bool {
	for _, name := range names {
		if w.flagLevel(p, name) > 0 {
			return true
		}
	}
	return false
}

func (w *writingsOnTheWall) landsEndBetty(p *game.Player, stage int) {
	everything := stage >= wotwStageReport
	found := false
	for _, name := range wotwLandsEndEvidence {
		if w.hasFlag(p, name) {
			found = true
		}
	}
	var opening []p85Step
	if everything {
		opening = []p85Step{
			wotwN(wotwBettyNPC, "Have you found anything yet?"),
			wotwP("Nothing totally solid, but I've definitely uncovered some things that the authorities will want to know about."),
			wotwN(wotwBettyNPC, "I guess you should let Sergeant Hudson know."),
		}
	} else {
		reply := "Not yet."
		if found {
			reply = "I've found a few things, but I think there's still more to uncover."
		}
		opening = []p85Step{
			wotwN(wotwBettyNPC, "Have you found anything yet?"),
			wotwP(reply),
			wotwN(wotwBettyNPC, "Please hurry."),
		}
	}
	var bettyMenu func()
	bettyMenu = func() {
		questions := []wotwQuestion{
			{
				label: "Did you see or hear anything before your father's death?",
				lines: wotwSay(wotwBettyNPC,
					[2]string{"P", "Did you see or hear anything before your father's death?"},
					[2]string{"N", "No, I wasn't here when it happened. I was doing some shopping up in Shayzien. Everything seemed normal when I left, but then I came back and I found him like... like that..."}),
				after: func() { w.setFlag(p, "bettyAlibi") },
			},
			{
				label: "Do you know why someone would want your father dead?",
				lines: wotwSay(wotwBettyNPC,
					[2]string{"P", "Do you know why someone would want your father dead?"},
					[2]string{"N", "Maybe... but... it surely can't be possible..."},
					[2]string{"P", "What is it?"},
					[2]string{"N", "It was a long time ago, when I was just a child. My mother and sister were murdered, right here in Land's End, but they never found the killer..."},
					[2]string{"N", "My father used to be a judge you see. A lot of criminals would have considered him an enemy. Most likely one of them killed my family to get to him."},
					[2]string{"N", "But that was so long ago... Could they really have come back now?"},
					[2]string{"P", "Hopefully not, but we can't rule anything out at this point."}),
				after: func() { w.setFlag(p, "history") },
			},
		}
		options := make([]wotwOption, 0, len(questions)+1)
		for _, question := range questions {
			question := question
			options = append(options, wotwOption{question.label, func() {
				steps := append([]p85Step(nil), question.lines...)
				steps = append(steps, wotwA(func() {
					if question.after != nil {
						question.after()
					}
					bettyMenu()
				}))
				p85Play(p, steps)
			}})
		}
		options = append(options, wotwOption{"I'll get back to it.", func() {
			p85Play(p, wotwSay(wotwBettyNPC, [2]string{"P", "I'll get back to it."}))
		}})
		wotwPlay(p, wotwMenu("Select an option", options...))
	}
	p85Play(p, append(opening, wotwA(bettyMenu)))
}

func (w *writingsOnTheWall) uncleOutside(p *game.Player) {
	if w.askedOf(p)["betty:outside"] == true {
		p85Play(p, wotwSay(wotwBettyNPC,
			[2]string{"N", "Have you found a way inside yet?"},
			[2]string{"P", "Not yet. I'll keep working on it."},
			[2]string{"N", "Thanks. This is very unusual..."}))
		return
	}
	w.asked(p, "betty:outside")
	p85Play(p, wotwSay(wotwBettyNPC,
		[2]string{"N", "You made it."},
		[2]string{"P", "Hey, Betty. Is your uncle not around?"},
		[2]string{"N", "I don't know... The doors are locked, which is very odd..."},
		[2]string{"P", "He doesn't normally lock them?"},
		[2]string{"N", "No. This is a very safe area. He never normally needs to."},
		[2]string{"P", "Curious... Let me see if I can find a way inside."}))
}

func (w *writingsOnTheWall) uncleBasement(p *game.Player, stage int) {
	if stage >= wotwStageClues {
		wotwPlay(p,
			wotwN(wotwBettyNPC, "Have you found anything yet?"),
			wotwP("Yes, I've found a few things that might be of note, but the main one is that I found some symbols, just like the ones back at your home."),
			wotwN(wotwBettyNPC, "Symbols? What do they mean?"),
			wotwP("They seem to be part of some sort of cipher. There was also a letter back at your home that had the same symbols on it."),
			wotwN(wotwBettyNPC, "A cipher...? I don't understand. Why would the killer be doing this?"),
			wotwP("I'm not sure, but it seems they want us to translate the letter. They're clearly intentionally leaving clues for how to do so."),
			wotwN(wotwBettyNPC, "But... if they're leaving clues, yet you don't have enough to translate the letter yet, that can only mean..."),
			wotwP("They plan to strike again... if they haven't already. Betty, we need to get you to safety. We need to go to Sergeant Hudson."),
			wotwN(wotwBettyNPC, "No... We can't trust him! This kingdom is rotten to its core. It's the very thing my father spent so long fighting. We can't trust anyone of authority here."),
			wotwP("Surely there must be someone?"),
			wotwN(wotwBettyNPC, "My father... he was good friends with a Shayzien captain, before they both retired. Captain Jensen is her name. She was one of the good ones. She can help us. I trust her."),
			wotwP("Hmm... Alright, where can we find her?"),
			wotwN(wotwBettyNPC, "She lives in Port Piscarilius now."),
			wotwP("In that case, let's head over there. It's not safe for you to travel alone, so we'll go together."),
			wotwN(wotwBettyNPC, "Okay... Just let me know when you're ready to go."),
			wotwMenu("Select an option",
				wotwOption{"Let's get going.", func() { w.depart(p) }},
				wotwOption{"I need to do something else first.", func() {
					p85Play(p, wotwSay(wotwBettyNPC,
						[2]string{"P", "I need to do something else first."},
						[2]string{"N", "Okay... Just, please don't take too long."}))
				}},
			),
		)
		return
	}
	found := false
	for _, name := range wotwHosidiusClues {
		if w.hasFlag(p, name) {
			found = true
		}
	}
	reply := "Not yet."
	if found {
		reply = "I've found a few things, but I think there's still more to uncover."
	}
	opening := []p85Step{
		wotwN(wotwBettyNPC, "Have you found anything yet?"),
		wotwP(reply),
		wotwN(wotwBettyNPC, "Okay..."),
	}
	var menu func()
	menu = func() {
		questions := []wotwQuestion{
			{
				label: "Do you know why someone would want your uncle dead?",
				lines: wotwSay(wotwBettyNPC,
					[2]string{"P", "Do you know why someone would want your uncle dead?"},
					[2]string{"N", "No. Uncle Bernard wasn't like my father, working some dangerous job. Before he retired, he was just a clerical assistant. He spent his days filing papers! He wasn't even a proper member of the army!"}),
			},
			{
				label: "Was your uncle a big drinker?",
				lines: wotwSay(wotwBettyNPC,
					[2]string{"P", "Was your uncle a big drinker?"},
					[2]string{"N", "I suppose so. He was always a big fan of wine."},
					[2]string{"P", "Would he drink with others, or alone?"},
					[2]string{"N", "Mostly alone. He liked his privacy. He'd always be happy to get a bottle or two out if he did have visitors though. He'd always insist on me or my father having at least one drink with him if we visited."}),
				after: func() { w.setFlag(p, "drinkingHabits") },
			},
		}
		if w.hasFlag(p, "certificate") {
			questions = append(questions, wotwQuestion{
				label: "Have you heard of the Keystone Lodge?",
				lines: wotwSay(wotwBettyNPC,
					[2]string{"P", "Have you heard of the Keystone Lodge?"},
					[2]string{"N", "Yes... It was some special group Uncle Bernard was part of. Father was a member as well. I don't really know what it was all about. Something to do with self- betterment for the good of all, I think."},
					[2]string{"N", "It all seemed a bit silly to me, but it kept them happy, at least... until the group closed down a few months ago."},
					[2]string{"P", "Do you know why it closed?"},
					[2]string{"N", "Lack of new members apparently."}),
				after: func() { w.setFlag(p, "confrontationInfo") },
			})
		}
		options := make([]wotwOption, 0, len(questions)+1)
		for _, question := range questions {
			question := question
			options = append(options, wotwOption{question.label, func() {
				steps := append([]p85Step(nil), question.lines...)
				steps = append(steps, wotwA(func() {
					if question.after != nil {
						question.after()
					}
					menu()
				}))
				p85Play(p, steps)
			}})
		}
		options = append(options, wotwOption{"I'll get back to it.", func() {
			p85Play(p, wotwSay(wotwBettyNPC, [2]string{"P", "I'll get back to it."}))
		}})
		wotwPlay(p, wotwMenu("Select an option", options...))
	}
	p85Play(p, append(opening, wotwA(menu)))
}

// depart plays the arrest transcript up to the cell.
func (w *writingsOnTheWall) depart(p *game.Player) {
	wotwPlay(p,
		wotwP("Let's get going."),
		wotwS("You depart for Port Piscarilius with Betty."),
		wotwN(wotwHudsonNPC, "So here you are."),
		wotwP("Sergeant Hudson? What is this?"),
		wotwN(wotwHudsonNPC, "What this is, is the two of you now being suspects in a murder investigation. You were spotted at a crime scene, and yet you chose not to report what happened there."),
		wotwP("Hang on! We can explain!"),
		wotwN(wotwHudsonNPC, "I hope you can, and you will very much get your chance to do so. Corporal, find a cell for them in the local guardhouse. We'll question them once we're done here."),
		wotwS("The corporal escorts you and Betty to a cell in the nearby guardhouse."),
		wotwN(wotwBettyNPC, "No, no, no! This can't be happening..."),
		wotwN(wotwBettyNPC, "Can't those fools see what they're doing?! Something horrible is happening, and rather than doing anything about it, they just throw us in a cell instead!"),
		wotwP("They're not wrong though. We did fail to report a murder to them."),
		wotwN(wotwBettyNPC, "With good reason!"),
		wotwP("Well, let's hope we can explain that to them when they come to question us."),
		wotwN(wotwBettyNPC, "What? We can't just stay here! Don't you see? They were already here when we arrived! They can't have known where we were going. Something bad must have happened! We need to find out what!"),
		wotwP("How? Betty, we're locked in a cell."),
		wotwN(wotwBettyNPC, "This is hardly the Shayzien Prison. These walls are rotting away! There must be a way through one of them."),
		wotwP("Perhaps, but breaking out of here is going to make us look even more guilty!"),
		wotwN(wotwBettyNPC, "We don't have a choice. You need to get out of here, get over to Captain Jensen's house and then investigate whatever has happened there."),
		wotwP("And what about you?"),
		wotwN(wotwBettyNPC, "I'll stay here. I can throw the guards off your scent if they find out you're gone. And if the killer is after me, I'll hopefully be a little bit safer here... for now at least."),
		wotwP("I don't like this, Betty, but alright. I'll see if I can find a way out."),
		wotwA(func() {
			w.setStage(p, wotwStageCell)
			p81Move(p, wotwTileCell)
		}),
	)
}

// ---- Shayzien soldiers ----

func (w *writingsOnTheWall) talkHudson(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wotwHudsonNPC {
		return false
	}
	stage := w.quest.GetStage(p)
	switch {
	case stage == 0:
		p85Play(p, wotwSay(wotwHudsonNPC,
			[2]string{"P", "What's going on here?"},
			[2]string{"N", "I'm afraid there's been a murder. Now please, move along. We need space to conduct our investigation."}))
	case stage == wotwStageStarted:
		wotwPlay(p,
			wotwP("Are you Sergeant Hudson?"),
			wotwN(wotwHudsonNPC, "That's right. What do you need?"),
			wotwP("Betty said you were the one in charge of the investigation into her father's murder. I was wondering if I could help."),
			wotwN(wotwHudsonNPC, "Well, thank you for the offer, but we've got this in hand."),
			wotwP("Betty doesn't seem to feel that way. She doesn't think you care."),
			wotwN(wotwHudsonNPC, "The girl has just lost her father. Of course she's going to be emotional right now. She has nothing to fear though. We'll get to the bottom of this."),
			wotwP("Perhaps you'll get to the bottom of it faster with an extra pair of hands. I could be quite useful."),
			wotwN(wotwHudsonNPC, "Hmm... Well if it makes Betty feel better, then fine. Feel free to have a look around the house. Just don't go messing up any evidence."),
			wotwA(func() { w.setStage(p, wotwStagePermitted) }),
		)
	case stage == wotwStageReport:
		w.reportToHudson(p)
	case stage >= wotwStageComplete:
		w.postQuestHudson(p)
	case stage == wotwStageFinale:
		w.finaleHudson(p)
	case stage >= wotwStageShayzien && stage <= wotwStageShayzienDone:
		w.shayzienHudson(p, stage)
	case stage >= wotwStagePermitted && stage < wotwStageReport:
		p85Play(p, wotwSay(wotwHudsonNPC,
			[2]string{"P", "What do I need to be doing?"},
			[2]string{"N", "You don't need to be doing anything. We have everything in hand here."},
			[2]string{"P", "You know what I mean..."},
			[2]string{"N", "If you wish to investigate the crime scene, I won't stop you, but I'm not going to waste time telling you how to do it. I'm busy enough as it is."}))
	default:
		return false
	}
	return true
}

func (w *writingsOnTheWall) reportToHudson(p *game.Player) {
	wotwPlay(p,
		wotwP("I've found some interesting things that you should know about."),
		wotwN(wotwHudsonNPC, "There's a good chance we've found them ourselves already, but let's hear them."),
		wotwP("The victim was seemingly killed by a stab wound to the heart, and it seems they were specifically targeted by the killer. Some sort of encoded message was left on them, and there were more symbols on the wall as well."),
		wotwN(wotwHudsonNPC, "And?"),
		wotwP("The victim was once a judge and made a fair few enemies. It's possible one of them specifically targeted him. If so, it might not be the first time. Many years ago, his wife and daughter were killed as well."),
		wotwN(wotwHudsonNPC, "Yes, Betty told us that as well, but none of this gives us much to go on. As you said, he likely had multiple enemies. We need something more specific."),
		wotwP("Well, from what a neighbour overheard, the killer was likely known to the victim."),
		wotwN(wotwHudsonNPC, "That's not too surprising and doesn't actually narrow things down much. He knew a lot of people, and would remember a lot more from his past."),
		wotwN(wotwHudsonNPC, "Unfortunately, it doesn't seem you've really uncovered anything that will help us. Still, maybe your work will reassure Betty a bit. Now, it's time we started wrapping up here."),
		wotwP("Well, hang on... What about the local butcher?"),
		wotwN(wotwHudsonNPC, "What about him?"),
		wotwP("An odd acting butcher who has no produce, yet did have a blood-covered knife hidden under his bed. Does that not seem a bit suspicious?"),
		wotwN(wotwHudsonNPC, "A blood-covered knife? We missed that..."),
		wotwN(wotwHudsonNPC, "Still, it's hardly proof of anything. We haven't found any real link between him and the victim, nor do we have any more information on the odd symbols."),
		wotwN(wotwHudsonNPC, "However, I would say we have enough reason to take him in for questioning. I'll have the corporals arrange it..."),
		wotwS("A cutscene begins. Sergeant Hudson and the player approach Betty."),
		wotwN(wotwHudsonNPC, "Right, I think we've done all we need to here. Someone will be out soon to take care of your father's body. In the meantime, Betty, do you have anywhere else you can go?"),
		wotwN(wotwBettyNPC, "To my uncle's south of Hosidius, but... is that it? You're not going to do anything else?"),
		wotwN(wotwHudsonNPC, "We'll continue our investigation back at the Shayzien Administration. We have some leads to explore and a person of interest to question further. We'll let you know if we learn anything."),
		wotwN(wotwBettyNPC, "And in the meantime, the killer gets to remain loose?! What if they come back?! What if I'm next?!"),
		wotwN(wotwHudsonNPC, "I promise you, we don't want a killer out there any longer than they need to be. We will find them, Betty. You have my word."),
		wotwN(wotwHudsonNPC, "For now, if you're feeling unsafe, I can arrange for you to have some protection."),
		wotwN(wotwBettyNPC, "Protection? From you? I know what you people are like. Father told me more than a few stories about the 'honourable' Shayzien Constabulary..."),
		wotwN(wotwBettyNPC, "No. You people can't protect me. I'll be better off on my own."),
		wotwN(wotwHudsonNPC, "I'm sorry you feel that way. Will you at least allow me to arrange an escort to take you to your uncle's home?"),
		wotwN(wotwBettyNPC, "No... I'll make my own way there... after I've properly said goodbye to my father."),
		wotwN(wotwHudsonNPC, "If you're sure... Take care of yourself, Betty. We'll be in touch soon."),
		wotwS("The cutscene ends."),
		wotwP("Would you like me to take you to Hosidius?"),
		wotwN(wotwBettyNPC, "No. Thank you, but I'd like some time alone. A quiet walk is the sort of thing I need. But..."),
		wotwP("What is it?"),
		wotwN(wotwBettyNPC, "I shouldn't ask any more of you... but I just don't trust the authorities to see this through. Could you meet me at my uncle's house? I want to talk through everything a bit more."),
		wotwP("Of course. It's not a problem."),
		wotwN(wotwBettyNPC, "Thank you. My uncle lives south of the city itself, just north west of the Tithe Farm. I'll meet you there."),
		wotwA(func() { w.setStage(p, wotwStageUncle) }),
	)
}

func (w *writingsOnTheWall) talkCorporal(npcID int) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		p := event.Player
		if event.NpcID != npcID {
			return false
		}
		stage := w.quest.GetStage(p)
		switch {
		case stage == 0:
			p85Play(p, wotwSay(npcID,
				[2]string{"P", "What's going on here?"},
				[2]string{"N", "There's been a murder. No need to worry though, we're here to get to the bottom of it."}))
		case stage == wotwStageStarted:
			p85Play(p, wotwSay(npcID,
				[2]string{"P", "What's going on here?"},
				[2]string{"N", "There's been a murder. No need to worry though, we're here to get to the bottom of it."},
				[2]string{"P", "Anything I can help with?"},
				[2]string{"N", "We have things under control. That said, if you think you can contribute, you might want to speak to Sergeant Hudson. He's in charge here."}))
		case stage >= wotwStageShayzien && stage <= wotwStageShayzienDone:
			if npcID == wotwBreimanNPC {
				p85Play(p, wotwSay(npcID,
					[2]string{"N", "Sorry, but I do need to keep an eye on you. Sergeant's orders."},
					[2]string{"P", "Fair enough."}))
			} else {
				p85Play(p, wotwSay(npcID,
					[2]string{"N", "If it's any consolation, friend, I don't think you're guilty. Hopefully you understand that we can't be too careful though."},
					[2]string{"P", "I understand, and thank you."}))
			}
		case stage >= wotwStagePermitted && stage <= wotwStageReport:
			if npcID == wotwBreimanNPC {
				w.permittedBreiman(p)
			} else {
				w.permittedCampter(p)
			}
		default:
			return false
		}
		return true
	}
}

func (w *writingsOnTheWall) permittedBreiman(p *game.Player) {
	p85Play(p, wotwSay(wotwBreimanNPC,
		[2]string{"N", "How goes it? You're the one doing some of your own investigating, right?"},
		[2]string{"P", "That's right."},
		[2]string{"N", "Pleased to meet you. I'm Corporal Michael Breiman. I work with Corporal Campter and Sergeant Hudson."},
		[2]string{"P", "And you guys at the ones who investigate things like this?"},
		[2]string{"N", "Like murder? Yup, that's our domain. Very cheery."},
		[2]string{"N", "We work for the Shayzien Constabulary. It's part of the Shayzien Military. We investigate crimes all across the kingdom."},
		[2]string{"P", "I see. What are your thoughts so far?"},
		[2]string{"N", "Well, it's still a bit early to suggest too much. That said, this one doesn't look good."},
		[2]string{"P", "Do any murders look good?"},
		[2]string{"N", "Well... No, but this one could be particularly nasty. You see, there are generally three kinds of murder."},
		[2]string{"N", "First, you've got your petty crime that gets out of hand. Thievery and the like. From time to time, a thief ends up biting off more than they can chew, and the victim fights back."},
		[2]string{"N", "Both parties panic in that situation, and it sometimes ends badly."},
		[2]string{"N", "Then you've got your domestic violence. An argument breaks out between the victim and someone close to them and it spirals out of control. It's by far the most common type of murder we see."},
		[2]string{"N", "Now, the thing about those first two is that the killer never sets out to kill someone. One thing leads to another and then there's a body on the floor. That's what's so dangerous about the third kind."},
		[2]string{"N", "You see, with the third kind of murder, the killer wants the victim dead. They plan for it, sometimes for months. They set out with the intention of ending someone's life."},
		[2]string{"P", "And you think that's what we're dealing with here?"},
		[2]string{"N", "It definitely looks that way. Our victim here was a bit of a public figure before he retired. I even remember hearing stories about him when I was a kid."},
		[2]string{"N", "That, combined with the lovely decoration on the wall, and the way the victim's been dismembered... Well, it doesn't paint a good picture..."},
		[2]string{"N", "Anyway, I'll let you get on with your investigation. If you need anything, just let me or my partner know. She should be outside somewhere."},
		[2]string{"P", "Will do. Thanks."}))
}

func (w *writingsOnTheWall) permittedCampter(p *game.Player) {
	p85Play(p, wotwSay(wotwCampterNPC,
		[2]string{"P", "Hello there."},
		[2]string{"N", "Hello, citizen. I hear you're going to be doing some investigating with us."},
		[2]string{"P", "That's right. Not that your boss seemed very happy about it."},
		[2]string{"N", "Ah, don't worry about him. He can be a bit short with people sometimes. It's how he is when he's in his thinking mode."},
		[2]string{"P", "Thinking mode?"},
		[2]string{"N", "That's right. He's the brains of the operation you see. I'm Corporal Sarah Campter. It's my job, along with my partner, to gather up any evidence and interview the witnesses."},
		[2]string{"N", "Once we've done that, we present it to the Sergeant and he pieces it all together. He's caught more killers than you could count!"},
		[2]string{"P", "I see. So, any tips for my investigation?"},
		[2]string{"N", "Well, when it comes to murder, there are a few things we generally look at. First, there's the body itself. Determining the cause of death is a good start for any investigation."},
		[2]string{"N", "After that, there's searching the crime scene, or any other areas of interest. We look for anything the killer might have left behind, but also possible hints at a motive that could be hidden amongst the victim's possessions."},
		[2]string{"N", "Finally, the witnesses. We'll interview anyone who we think might have seen something, or who might have had contact with the victim before their death. Neighbours... family... Those kinds of people,"},
		[2]string{"N", "They can often fill in critical gaps in the evidence, but be careful. Even when not guilty, people have a habit of telling lies."},
		[2]string{"P", "I see. Thanks for the help."},
		[2]string{"N", "Don't mention it. If you need anything else, my partner should be over in the house. He might have some useful information for you."}))
}

// ---- witnesses ----

func (w *writingsOnTheWall) inInvestigation(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	return stage >= wotwStagePermitted && stage <= wotwStageReport
}

func (w *writingsOnTheWall) talkHugor(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wotwHugorNPC || !w.inInvestigation(p) {
		return false
	}
	wotwPlay(p,
		wotwN(wotwHugorNPC, "Got any *hic* wine?"),
		wotwP("No... But I did want to ask you some questions about the murder that happened up the road."),
		wotwN(wotwHugorNPC, "Ah, yeah... *hic* Go on then."),
		wotwA(func() {
			w.questionMenu(p, wotwHugorNPC, "hugor", []wotwQuestion{
				{
					label: "What do you know about the victim?",
					lines: wotwSay(wotwHugorNPC,
						[2]string{"P", "What do you know about the victim?"},
						[2]string{"N", "*hic* Jack Holland! That was his name. Older *hic* chap. Lived here a long time with his daughter, Betty."},
						[2]string{"P", "And did you know him well?"},
						[2]string{"N", "Well? No I don't think he *hic* is very well. Someone killed him!"},
						[2]string{"P", "Yes, I'm aware. I meant 'well' as in 'familiar'."},
						[2]string{"N", "Oh! No not really. He was a *hic* private sort. Never looked happy really. Probably could have done with having a bit of wine."}),
				},
				{
					label: "Did you see or hear anything around the time of the murder?",
					lines: wotwSay(wotwHugorNPC,
						[2]string{"P", "Did you see or hear anything around the time of the murder?"},
						[2]string{"N", "That I did! I was just pouring myself a bit of *hic* wine, when I heard someone shout something."},
						[2]string{"P", "What was it?"},
						[2]string{"N", "Oh... er... I think it was... 'You!'"},
						[2]string{"P", "Hmm... Interesting..."}),
					after: func() { w.setFlag(p, "hugorAlibi") },
				},
				{
					label: "Do you know why someone would want the victim dead?",
					lines: wotwSay(wotwHugorNPC,
						[2]string{"P", "Do you know why someone would want the victim dead?"},
						[2]string{"N", "No, I don't *hic* think so. I didn't know him too well though."}),
				},
			}, "", "")
		}),
	)
	return true
}

func (w *writingsOnTheWall) talkLan(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wotwLanNPC || !w.inInvestigation(p) {
		return false
	}
	questions := []wotwQuestion{
		{
			label: "What do you know about the victim?",
			lines: wotwSay(wotwLanNPC,
				[2]string{"P", "What do you know about the victim?"},
				[2]string{"N", "Well... er... he didn't used to live 'ere all the time. I think this was his holiday home or somethin' like that. Then 'bout ten years ago he moved here permanently."},
				[2]string{"P", "And you were living here back then as well?"},
				[2]string{"N", "Yup. I've been runnin' me butchers here for a long time. A long time indeed..."},
				[2]string{"P", "You must have interacted with each other quite a bit then in that time?"},
				[2]string{"N", "Nope. He kept 'imself to 'imself. I like to do the same. It's nice an' peaceful here. No disturbances. You can get on with things without people botherin' you."},
				[2]string{"P", "Business must be slow if you're running a butchers in a quiet place like this. Especially given you don't seem to have much product around..."},
				[2]string{"N", "Heh! I don't keep it up here, do I? It's all down in the basement. I keep it there, that I do."},
				[2]string{"P", "What basement?"},
				[2]string{"N", "..."},
				[2]string{"P", "..."},
				[2]string{"N", "..."},
				[2]string{"P", "Maybe I should take a look around..."}),
			after: func() { w.setFlag(p, "butcherQuestioned") },
		},
		{
			label: "Did you see or hear anything around the time of the murder?",
			lines: wotwSay(wotwLanNPC,
				[2]string{"P", "Did you see or hear anything around the time of the murder?"},
				[2]string{"N", "Nope. I was sleepin'. Guess that's what he's doing now, heh!"},
				[2]string{"P", "You find murder funny?"},
				[2]string{"N", "No... Was just sayin', I was..."}),
		},
		{
			label: "Do you know why someone would want the victim dead?",
			lines: wotwSay(wotwLanNPC,
				[2]string{"P", "Do you know why someone would want the victim dead?"},
				[2]string{"N", "Maybe his daughter killed him 'cause he was snoring too loud?"},
				[2]string{"P", "That doesn't seem likely..."},
				[2]string{"N", "No? It's a very small house for two people. I wouldn't blame her if she'd got a bit sick of 'im."},
				[2]string{"P", "So you can't think of any actual reason why someone would want him dead?"},
				[2]string{"N", "Nope. I think he was some big important somebody up in Shayzien once, but that was a long time ago. By the end he was just a nobody. Forgotten. Just like the rest of us..."}),
		},
	}
	if w.hasFlag(p, "knife") {
		questions = append(questions, wotwQuestion{
			label: "I found this knife under your bed...",
			lines: []p85Step{
				wotwP("I found this knife under your bed..."),
				wotwS("You show the knife to Lan."),
				wotwN(wotwLanNPC, "Hey, that's my knife! I've been lookin' for that for a long while... A very long while indeed."),
				wotwP("Why does it have blood on it?"),
				wotwN(wotwLanNPC, "From the meat."),
				wotwP("I see..."),
			},
		})
	}
	wotwPlay(p,
		wotwN(wotwLanNPC, "What d'ya want?"),
		wotwP("I'm looking into the murder that happened just up the road. I wanted to ask you a few questions."),
		wotwN(wotwLanNPC, "Oh... I guess tha's okay..."),
		wotwA(func() { w.questionMenu(p, wotwLanNPC, "lan", questions, "", "") }),
	)
	return true
}

func (w *writingsOnTheWall) hosidiusWitness(npcID int, key string,
	questions func(p *game.Player) []wotwQuestion, farewell string) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		p := event.Player
		stage := w.quest.GetStage(p)
		if event.NpcID != npcID || stage < wotwStageBasement || stage > wotwStageClues {
			return false
		}
		greeting := "Questions? Yes, I suppose so."
		if npcID == wotwMonkNPC {
			greeting = "Go ahead, my child."
		}
		wotwPlay(p,
			wotwP("Hello there. I was wondering if I could ask you some questions?"),
			wotwN(npcID, greeting),
			wotwA(func() {
				w.questionMenu(p, npcID, key, questions(p), farewell, "")
			}),
		)
		return true
	}
}

func (w *writingsOnTheWall) monkQuestions(p *game.Player) []wotwQuestion {
	return []wotwQuestion{
		{
			label: "Do you know anything about the person who lives in this house?",
			lines: wotwSay(wotwMonkNPC,
				[2]string{"P", "Do you know anything about the person who lives in this house?"},
				[2]string{"N", "Ah, you mean that blaspheming dissident! He is not someone worth knowing about, but alas, I have had the misfortune of interacting with him."},
				[2]string{"P", "Okay, there's clearly a story here."},
				[2]string{"N", "That there is, my child. I am from the nearby camp of peaceful monks. We spend our days dedicating ourselves to Saradomin, and sometimes spreading his teachings across the kingdom."},
				[2]string{"N", "I regularly travel around here, sharing the word of our holy lord. That is what I am doing right now, in fact, and it was what I was doing when he came and confronted me."},
				[2]string{"P", "What did he confront you about?"},
				[2]string{"N", "He said I had no business spreading the word of Saradomin anywhere near his home. He said it was an affront to his order, whatever that means. He then threatened to get violent if I did it again!"},
				[2]string{"P", "I see..."}),
			after: func() { w.setFlag(p, "strangerInfo") },
		},
		{
			label: "Have you seen anything odd around here lately?",
			lines: wotwSay(wotwMonkNPC,
				[2]string{"P", "Have you seen anything odd around here lately?"},
				[2]string{"N", "No, I don't think so. Everything has been nice and quiet."},
				[2]string{"P", "No one acting suspicious at all? Or even just someone you didn't recognise?"},
				[2]string{"N", "No one at all. I'm very good at remembering people. It's an important part of my work."},
				[2]string{"P", "I see. Fair enough."}),
		},
	}
}

func (w *writingsOnTheWall) joyceQuestions(p *game.Player) []wotwQuestion {
	return []wotwQuestion{
		{
			label: "Do you know anything about the person who lives in that house?",
			lines: wotwSay(wotwJoyceNPC,
				[2]string{"P", "Do you know anything about the person who lives in that house?"},
				[2]string{"N", "Aye, that's the home of Bernard Holland. He's not the most social of people, but he's normally friendly enough. Always says hello when he heads out to tend to his onions."},
				[2]string{"P", "So he's a farmer as well then?"},
				[2]string{"N", "Not like we are. I think for him it's more of a hobby. I seem to recall that he didn't always live around here. Shayzien is where he used to be from I think."}),
			after: func() { w.setFlag(p, "uncleJob") },
		},
		{
			label: "Have you seen anything odd around here lately?",
			lines: wotwSay(wotwJoyceNPC,
				[2]string{"P", "Have you seen anything odd around here lately?"},
				[2]string{"N", "Odd? Like what?"},
				[2]string{"P", "Maybe someone new passing through and acting suspicious, or something like that."},
				[2]string{"N", "Someone new? We don't get many new people coming through here. We're nice and out of the way. Typically it's just people heading past to go to the Tithe Farm."}),
		},
	}
}

// ---- Land's End and Hosidius objects ----

func wotwGive(p *game.Player, itemID int) { giveReward(p, itemID, 1) }

func (w *writingsOnTheWall) sendInterface(p *game.Player, id int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(id)
	}
}

type wotwBodyPart struct {
	label  string
	text   string
	icon   int
	action func()
}

// inspectBody is the four-way body inspection menu; a
// part with no action returns to the menu.
func (w *writingsOnTheWall) inspectBody(p *game.Player, parts []wotwBodyPart) {
	options := make([]wotwOption, 0, len(parts)+1)
	for _, part := range parts {
		part := part
		options = append(options, wotwOption{part.label, func() {
			var step p85Step
			if part.icon != 0 {
				step = wotwI(part.icon, part.text)
			} else {
				step = wotwS(part.text)
			}
			wotwPlay(p, step, wotwA(func() {
				if part.action != nil {
					part.action()
				} else {
					w.inspectBody(p, parts)
				}
			}))
		}})
	}
	options = append(options, wotwOption{"Nothing.", nil})
	wotwPlay(p, wotwMenu("What would you like to do?", options...))
}

func (w *writingsOnTheWall) inspectJack(p *game.Player) {
	var parts []wotwBodyPart
	parts = []wotwBodyPart{
		{"Inspect the head.", "You inspect the victim's head. His eyes are wide open and are looking towards the wall by the door.", 0, nil},
		{"Inspect the arms.", "You inspect the victim's arms. They are coated in blood and both hands have been removed.", 0,
			func() { w.setFlag(p, "hands"); w.inspectBody(p, parts) }},
		{"Inspect the torso.", "You inspect the victim's torso. There's a single stab wound to the heart that is almost certainly the cause of death. You also spot a letter, hidden under the victim.", wotwJacksLetterItem,
			func() { w.takeLetter(p, parts) }},
		{"Inspect the legs.", "You inspect the victim's legs. You don't find anything of note.", 0, nil},
	}
	w.inspectBody(p, parts)
}

func (w *writingsOnTheWall) takeLetter(p *game.Player, parts []wotwBodyPart) {
	if w.flagLevel(p, "letter") >= 2 {
		w.inspectBody(p, parts)
		return
	}
	wotwPlay(p, wotwMenu("Take the letter?",
		wotwOption{"Yes.", func() {
			wotwGive(p, wotwJacksLetterItem)
			w.setFlag(p, "letter", 2)
			wotwPlay(p,
				wotwI(wotwJacksLetterItem, "You take the letter from under the body."),
				wotwA(func() { w.inspectBody(p, parts) }))
		}},
		wotwOption{"No.", nil},
	))
}

func (w *writingsOnTheWall) inspectBernard(p *game.Player) {
	w.inspectBody(p, []wotwBodyPart{
		{"Inspect the head.", "You can't inspect the victim's head as it has been completely removed.", 0, nil},
		{"Inspect the arms.", "You inspect the victim's arms. Next to one of the hands is a half-drunk bottle of wine. Curiously, the fluid inside appears to have separated in a way that you wouldn't expect from wine.", 0, nil},
		{"Inspect the torso.", "You inspect the victim's torso. There's a single stab wound to the heart that is almost certainly the cause of death.", 0, nil},
		{"Inspect the legs.", "You inspect the victim's legs. The shoes are covered in dirt.", 0, nil},
	})
}

func (w *writingsOnTheWall) bodyOption(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	option := strings.ToLower(p81OptionOf(event))
	stage := w.quest.GetStage(p)
	switch {
	case wotwBodyLandsEnd[event.ObjectID]:
		switch {
		case option == "inspect" && stage >= wotwStagePermitted:
			w.inspectJack(p)
		case option == "search":
			p.SendMessage("You search the body, but find nothing of note.")
		default:
			return false
		}
		return true
	case wotwBodyBasement[event.ObjectID] && option == "inspect" &&
		stage >= wotwStageBasement:
		w.inspectBernard(p)
		return true
	case wotwBodyJensen[event.ObjectID] && option == "inspect" &&
		stage >= wotwStageEscaped && stage <= wotwStageCellBlood:
		w.inspectJensen(p)
		return true
	case wotwBodyEdwards[event.ObjectID] && option == "inspect" &&
		stage >= wotwStageShayzien && stage <= wotwStageShayzienDone:
		w.inspectEdwards(p)
		return true
	}
	return false
}

func (w *writingsOnTheWall) bloodInspect(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	switch {
	case wotwBloodCell[event.ObjectID]:
		return w.cellBlood(p)
	case wotwBloodShayzien[event.ObjectID]:
		return w.shayzienBlood(p)
	case wotwBloodHideout[event.ObjectID]:
		return w.hideoutBlood(p)
	}
	if !wotwBloodLandsEnd[event.ObjectID] ||
		w.quest.GetStage(p) < wotwStagePermitted {
		return false
	}
	w.sendInterface(p, wotwBloodLandsEndIface)
	w.setFlag(p, "wall")
	return true
}

func (w *writingsOnTheWall) shelvesSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID == wotwShelvesShayzien {
		return w.shayzienShelves(p)
	}
	if event.ObjectID != wotwShelvesLandsEnd ||
		w.quest.GetStage(p) < wotwStagePermitted {
		return false
	}
	if w.flagLevel(p, "news") < 2 {
		wotwGive(p, wotwNewspaperItem)
		w.setFlag(p, "news", 2)
	}
	return true
}

func (w *writingsOnTheWall) butcherBed(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID == wotwBedJensen {
		return w.jensenBed(p)
	}
	if event.ObjectID != wotwButcherBed ||
		w.quest.GetStage(p) < wotwStagePermitted {
		return false
	}
	if w.hasFlag(p, "knife") {
		p.SendMessage("You search the bed, but find nothing of note.")
		return true
	}
	wotwGive(p, wotwBloodyKnifeItem)
	w.setFlag(p, "knife")
	wotwPlay(p, wotwI(wotwBloodyKnifeItem,
		"You search the bed and find a bloody knife under it."))
	return true
}

func (w *writingsOnTheWall) doorOpen(p *game.Player, objectID int) bool {
	if objectID != wotwFrontDoor && objectID != wotwBackDoor {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStageUncle || stage >= wotwStageBasement {
		return false
	}
	if !wotwHouseBox.contains(p.Location()) || w.flagLevel(p, "foundWindow") < 1 {
		wotwPlay(p, wotwS("The door is securely locked."))
		return true
	}
	wotwPlay(p,
		wotwP("That's the door open. No sign of your uncle though..."),
		wotwN(wotwBettyNPC, "Maybe he's downstairs... Wait here. I'll go have a look."),
		wotwS("Betty climbs down to the basement."),
		wotwN(wotwBettyNPC, "No!"),
		wotwP("Betty?!"),
		wotwS("The cutscene ends with the player in the basement, finding a headless body."),
		wotwN(wotwBettyNPC, "He's... He's..."),
		wotwN(wotwBettyNPC, "This can't be happening... This can't be happening!"),
		wotwP("We'd better get to Shayzien right away. We need to tell Sergeant Hudson about this."),
		wotwN(wotwBettyNPC, "What? No!"),
		wotwP("Betty..."),
		wotwN(wotwBettyNPC, "Don't you see? We can't trust him! We can't trust anyone! No. We need to work out what happened on our own."),
		wotwP("We can't keep the authorities out of this, Betty. But... maybe I could take a look around first. I could at least make sure we know what happened before we speak to them."),
		wotwN(wotwBettyNPC, "Yes... Do it."),
		wotwA(func() {
			p81Move(p, wotwTileBasementArrive)
			w.setStage(p, wotwStageBasement)
		}),
	)
	return true
}

// beforeDoor: the generic door handler would open these
// doors first, so the quest answers before the named
// hooks run.
func (w *writingsOnTheWall) beforeDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ObjectID != wotwFrontDoor && event.ObjectID != wotwBackDoor {
		return
	}
	if strings.ToLower(p81OptionOf(event)) != "open" {
		return
	}
	if w.doorOpen(event.Player, event.ObjectID) {
		event.Handled = true
	}
}

func (w *writingsOnTheWall) windowClimb(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := w.quest.GetStage(p)
	if event.ObjectID != wotwWindow || stage < wotwStageUncle ||
		stage >= wotwStageBasement {
		return false
	}
	outside := !wotwHouseBox.contains(p.Location())
	x := 1782
	if outside {
		x = 1784
	}
	p81Move(p, game.Location{X: x, Y: 3525, Z: 0})
	if outside {
		w.setFlag(p, "foundWindow")
	}
	p.SendMessage("You climb through the window.")
	return true
}

func (w *writingsOnTheWall) climbUpLadder(event *plugins.ObjectInteractionEvent) bool {
	return w.basementLadder(event) || w.hideoutLadder(event)
}

func (w *writingsOnTheWall) houseLadderDown(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := w.quest.GetStage(p)
	if event.ObjectID != wotwHouseLadder || stage < wotwStageBasement ||
		stage > wotwStageClues {
		return false
	}
	destination := wotwTileBasementArrive
	w.api.EmitCustomEvent("ladders:climbDown", &ladders.ClimbEvent{
		Player: p, Destination: &destination,
	})
	return true
}

func (w *writingsOnTheWall) basementLadder(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	stage := w.quest.GetStage(p)
	if event.ObjectID != wotwBasementLadder || stage < wotwStageBasement ||
		stage > wotwStageClues {
		return false
	}
	destination := wotwTileBasementExit
	w.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: p, Destination: &destination,
	})
	return true
}

func (w *writingsOnTheWall) compostSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwCompostBin ||
		w.quest.GetStage(p) < wotwStageBasement {
		return false
	}
	if w.flagLevel(p, "hosidiusHead") >= 1 {
		p.SendMessage("You search the compost bin, but all you find is compost.")
		return true
	}
	wotwGive(p, wotwHumanHeadItem)
	w.setFlag(p, "hosidiusHead")
	wotwPlay(p, wotwI(wotwHumanHeadItem,
		"You search the compost bin and find a decapitated head hidden in it."))
	return true
}

func (w *writingsOnTheWall) bookcaseSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwBookcase ||
		w.quest.GetStage(p) < wotwStageBasement {
		return false
	}
	if w.flagLevel(p, "certificate") >= 2 {
		p.SendMessage("You search the bookcase, but find nothing of note.")
		return true
	}
	wotwGive(p, wotwCertificateItem)
	w.setFlag(p, "certificate", 2)
	wotwPlay(p, wotwI(wotwCertificateItem,
		"You search the bookcase and find a certificate."))
	return true
}

func (w *writingsOnTheWall) readLetter(event *plugins.PluginItemActionEvent) bool {
	switch event.ItemID {
	case wotwJacksLetterItem:
		w.sendInterface(event.Player, wotwLetterLandsEndIface)
	case wotwBernardsLetter:
		w.sendInterface(event.Player, wotwLetterHosidiusIface)
	default:
		return false
	}
	return true
}

func (w *writingsOnTheWall) readNewspaper(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != wotwNewspaperItem {
		return false
	}
	w.sendInterface(event.Player, wotwNewsInterface)
	return true
}

func (w *writingsOnTheWall) readCertificate(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != wotwCertificateItem {
		return false
	}
	w.sendInterface(event.Player, wotwCertificateInterface)
	return true
}

func (w *writingsOnTheWall) inspectKnife(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != wotwBloodyKnifeItem {
		return false
	}
	wotwPlay(event.Player, wotwI(wotwBloodyKnifeItem,
		"It's a sharp knife that's covered in blood."))
	return true
}

func (w *writingsOnTheWall) inspectHead(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != wotwHumanHeadItem {
		return false
	}
	if w.flagLevel(p, "hosidiusHead") < 2 {
		wotwGive(p, wotwBernardsLetter)
		w.setFlag(p, "hosidiusHead", 2)
		wotwPlay(p, wotwI(wotwHumanHeadItem,
			"You take a closer look at the head and notice the tongue is missing. In its place is a letter. You take it."))
	} else {
		wotwPlay(p, wotwI(wotwHumanHeadItem,
			"You take a closer look at the head and notice the tongue is missing. In its place is a letter."))
	}
	return true
}

// ---- Port Piscarilius ----

func (w *writingsOnTheWall) cellWallRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID != wotwCellWall {
		return
	}
	if event.Object != nil && event.Object.Location() != wotwTileCellWall {
		return
	}
	stage := w.quest.GetStage(event.Player)
	if stage < wotwStageCell || stage >= wotwStageDecode {
		return
	}
	y := 3783
	if wotwCellBox.contains(event.Player.Location()) {
		y = 3781
	}
	destination := game.Location{X: 1787, Y: y, Z: 0}
	event.Destination = &destination
}

func (w *writingsOnTheWall) removePlank(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwCellWall {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStageCell || stage >= wotwStageDecode {
		return false
	}
	wotwPlay(p,
		wotwS("You inspect the wall and notice there's a plank that's coming loose."),
		wotwA(func() {
			w.setFlag(p, "plankRemoved")
			if w.quest.GetStage(p) == wotwStageCell {
				w.setStage(p, wotwStageEscaped)
			}
		}),
	)
	return true
}

func (w *writingsOnTheWall) climbOver(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwCellWall {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStageCell || stage >= wotwStageDecode {
		return false
	}
	inside := wotwCellBox.contains(p.Location())
	y := 3781
	if inside {
		y = 3783
	}
	p.SendMessage("You climb through the gap in the wall.")
	p81Move(p, game.Location{X: 1787, Y: y, Z: 0})
	if !inside && stage == wotwStageJensenDone {
		w.setStage(p, wotwStageCellBlood)
	}
	return true
}

func (w *writingsOnTheWall) inspectJensen(p *game.Player) {
	var parts []wotwBodyPart
	parts = []wotwBodyPart{
		{"Inspect the head.", "You inspect the victim's head. It seems to have been severed from the body. The victim's eyes are wide open and are looking towards the drawers. Curiously, they have no tongue.", 0,
			func() { w.setFlag(p, "piscHead"); w.inspectBody(p, parts) }},
		{"Inspect the arms.", "You inspect the victim's arms. They are coated in blood, but you don't find anything of note.", 0, nil},
		{"Inspect the torso.", "You inspect the victim's torso. There's a single stab wound to the heart that is almost certainly the cause of death. The victim's hands are clutching their chest.", 0,
			func() { w.setFlag(p, "piscTorso"); w.inspectBody(p, parts) }},
		{"Inspect the legs.", "You inspect the victim's legs. The victim's feet are missing, leaving nothing but bloody stumps.", 0,
			func() { w.setFlag(p, "piscFeet"); w.inspectBody(p, parts) }},
	}
	w.inspectBody(p, parts)
}

func (w *writingsOnTheWall) drawersInspect(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwDrawersJensen {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStagePiscarilius || stage >= wotwStageShayzienDone {
		return false
	}
	var menu func()
	menu = func() {
		wotwPlay(p, wotwMenu("What would you like to do?",
			wotwOption{"Inspect the blood.", func() {
				w.sendInterface(p, wotwDrawersInterface)
				w.setFlag(p, "drawersBlood")
				menu()
			}},
			wotwOption{"Search the drawers.", func() {
				w.setFlag(p, "piscDagger")
				wotwPlay(p,
					wotwS("You search the drawers and find a bloody dagger."),
					wotwA(menu))
			}},
			wotwOption{"Nothing.", nil},
		))
	}
	menu()
	return true
}

func (w *writingsOnTheWall) wardrobeSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwWardrobeJensen ||
		w.quest.GetStage(p) < wotwStageEscaped {
		return false
	}
	w.setFlag(p, "piscWardrobe")
	wotwPlay(p, wotwS(
		"You search the wardrobe. It's filled with clothes and weapons. One of the clothes has the symbol of the Shayzien Army on it."))
	return true
}

func (w *writingsOnTheWall) jensenBed(p *game.Player) bool {
	if w.quest.GetStage(p) < wotwStageEscaped {
		return false
	}
	w.setFlag(p, "piscBed")
	wotwPlay(p, wotwS(
		"You search the bed and find a bundle of coins under the pillow."))
	return true
}

func (w *writingsOnTheWall) cellBlood(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	if stage < wotwStageCellBlood || stage >= wotwStageDecode {
		return false
	}
	w.sendInterface(p, wotwBloodCellInterface)
	w.setFlag(p, "cellBlood")
	if stage == wotwStageCellBlood {
		w.setStage(p, wotwStageDecode)
	}
	return true
}

// jensenHouseGuard is the process hook for Jensen's
// house: the guards catch a player who walks within a
// tile of them during the escape window.
func (w *writingsOnTheWall) jensenHouseGuard(actor game.AreaActor) {
	p := actor.AsPlayer()
	if p == nil {
		return
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStageEscaped || stage >= wotwStageCellBlood {
		return
	}
	loc := p.Location()
	for _, guardTile := range []game.Location{wotwTileGuardOne, wotwTileGuardTwo} {
		dx, dy := loc.X-guardTile.X, loc.Y-guardTile.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= 1 && dy <= 1 {
			if byKey := w.tracked[p]; byKey != nil && byKey["guard-one"] != nil {
				byKey["guard-one"].ForceChat("Hey! You're meant to be in a cell!")
			}
			p81Move(p, wotwTileCell)
			wotwPlay(p, wotwS("You are spotted and thrown back in your cell."))
			return
		}
	}
}

// cellCanTeleport: teleporting out of the cell is blocked
// during the escape window.
func (w *writingsOnTheWall) cellCanTeleport(p *game.Player, _ int, _ any) *bool {
	stage := w.quest.GetStage(p)
	if stage < wotwStageCell || stage >= wotwStageCellBlood {
		return nil
	}
	p.SendMessage("You cannot teleport out of the cell.")
	denied := false
	return &denied
}

// ---- Shayzien ----

func (w *writingsOnTheWall) warTentScene(actor game.AreaActor) {
	p := actor.AsPlayer()
	if p == nil || w.quest.GetStage(p) != wotwStageDecode {
		return
	}
	w.setStage(p, wotwStageShayzien)
	wotwPlay(p,
		wotwS("A cutscene begins, with Sergeant Hudson interrogating the player."),
		wotwN(wotwHudsonNPC, "Right. Let's start from the beginning. Tell me everything you know."),
		wotwP("Alright. I need you to listen carefully, because I think something big is happening here."),
		wotwP("It starts with Betty's father, Jack. He was murdered, and the killer left some symbols, presumably part of a cipher, on his body and on the wall of his home."),
		wotwP("They also left an encoded letter, hidden under Jack's body. I can only assume they wanted someone to find it."),
		wotwP("I investigated the crime scene and talked to the witnesses. Betty told me that her mother and sister were also murdered many years ago, with the killer never caught. I concluded that the killings were likely related."),
		wotwP("A neighbour overheard Jack shout 'You!' before he died. He clearly knew the killer."),
		wotwP("There was also the odd-acting butcher. I found a bloody knife under his bed, but I don't think it was the murder weapon. He claimed the blood was from meat, but I'm not sure that holds up."),
		wotwN(wotwHudsonNPC, "It doesn't. We tested it, and the blood wasn't from an animal."),
		wotwP("Interesting. So either he really is the killer, or it was planted there to make it look that way."),
		wotwN(wotwHudsonNPC, "Please continue."),
		wotwP("Right. Next, Betty and I went to her uncle's home. Bernard was his name. We found him dead in the basement, with his head removed. The symbols were there too, written in his blood."),
		wotwP("The head had been hidden in the compost bin. The tongue had been removed and an encoded letter had been left in its place."),
		wotwP("Betty told me Bernard was a former member of the Shayzien Army, but was only a clerical assistant. However, I found a certificate that said he was a member of something called the Keystone Lodge. It also mentioned your name."),
		wotwP("Betty said that Jack was a member as well, and that the lodge had closed down. The certificate made it sound like you had something to do with that."),
		wotwP("I also spoke to witnesses in Hosidius. A monk told me that Bernard had confronted him for preaching near his home, and had threatened him if he did it again. Bernard said it was an affront to his order."),
		wotwN(wotwHudsonNPC, "That would be the Keystone Lodge. It was formed to better the lives of the kingdom's citizens. However, it was also based on a series of philosophical teachings that the monks would consider heretical."),
		wotwN(wotwHudsonNPC, "Bernard was always a very passionate member. I'm not surprised he got angry when he saw the monk preaching."),
		wotwP("Betty also told me that Bernard liked his wine. We found a bottle next to his body that had clearly been tampered with. I suspect he was drugged. The killer clearly didn't want him to struggle."),
		wotwP("At that point, I started to suspect that the killer would strike again. Betty wanted to go to her father's friend, Captain Jensen, for protection. You arrested us before we could get to her though."),
		wotwN(wotwHudsonNPC, "I arrested you because you failed to report a murder. I also had a reason to suspect you were responsible for that murder."),
		wotwP("And do you still suspect me?"),
		wotwN(wotwHudsonNPC, "I'm listening..."),
		wotwP("Right. So you arrested us, and threw us in a cell, but we knew something must have happened to Captain Jensen, so I escaped. Betty stayed behind, to keep the guards distracted if they checked on us."),
		wotwP("I broke into Captain Jensen's home and found her dead, with her head and feet removed. Once again, there was a stab wound to the heart, and the tongue had been removed. I also found a bloody dagger in a drawer."),
		wotwP("Like with Bernard, the killer wanted us to see the symbols. They'd been written in her blood on the drawers. Also like Bernard, she was a former member of the Shayzien Army. I found her old uniform in the wardrobe."),
		wotwP("The killer also seems to have been looking for something in Jensen's home. The bed was messy, as though someone had been searching it. Yet, despite this, I found a stash of coins under the pillow. They clearly weren't looking for money."),
		wotwP("After that, I returned to the cell. It was then I noticed the blood on the wall. I translated what I could. It said something about Shayzien, and I think... Edward? Does that mean anything to you?"),
		wotwN(wotwHudsonNPC, "...Yes. I fear it means a great deal."),
		wotwP("What is it?"),
		wotwN(wotwHudsonNPC, "I think I understand the pattern now. I understand what the killer is doing, and who their next victim will be. We need to go to Shayzien. Right away."),
		wotwS("The cutscene ends with the player arriving in Shayzien."),
		wotwA(func() { p81Move(p, wotwTileShayzienArrive) }),
	)
}

func (w *writingsOnTheWall) shayzienHudson(p *game.Player, stage int) {
	if stage >= wotwStageShayzienDone {
		wotwPlay(p,
			wotwN(wotwHudsonNPC, "Have you found anything yet?"),
			wotwP("Yes, I think so."),
			wotwN(wotwHudsonNPC, "Go on then. Let's hear it."),
			wotwP("As before, the victim had a single stab wound to the heart. His eyes had been removed and a dagger had been left in the back of his neck. There were more symbols on the wall and the shelves."),
			wotwN(wotwHudsonNPC, "And?"),
			wotwP("The victim was a former member of the Shayzien Army, just like the previous two. However, he was still living in the city, rather than in some out-of-the-way location like the others."),
			wotwP("That suggests he was targeted where he lived, rather than the killer choosing to target him because of where he lived."),
			wotwP("If the killer is targeting members of the Keystone Lodge, it suggests they're not willing to let it close down."),
			wotwP("However, it might be that the killer just wants us to think that. I don't know if you've noticed, but there's a distinct lack of... something with all these crimes."),
			wotwN(wotwHudsonNPC, "What's that?"),
			wotwP("Signs of a struggle. None of the victims put up a fight."),
			wotwP("Jack and Jensen were known to the killer. Bernard was likely drugged. The victim here was killed in his sleep."),
			wotwP("Also, we know the killer left clues for us, to help translate the letters. Well, the most recent clue told us that... we're not the target. The letters aren't meant for us."),
			wotwN(wotwHudsonNPC, "Then... who are they for?"),
			wotwP("I don't know, but I think the letters will tell us. There must be one around here somewhere. We need to find it."),
			wotwN(wotwHudsonNPC, "Maybe not. There was a witness here who... Corporal! Bring the witness here."),
			wotwS("A cutscene begins. The corporal brings Kyle to the crime scene."),
			wotwN(wotwHudsonNPC, "Tell this person what you told me."),
			wotwN(wotwKyleNPC, "I... I was walking down the road here earlier when I saw someone in a dark robe leaving the house. It was very strange... He didn't look like he was from around here."),
			wotwP("And what did you do?"),
			wotwN(wotwKyleNPC, "I thought something might be wrong, so I went inside and... I found... I found the body... I ran straight to the administration building."),
			wotwP("Did the man drop anything when he left? A letter maybe?"),
			wotwN(wotwKyleNPC, "A letter? No. He didn't have anything on him. He was just wearing a robe. No bag or weapons or anything."),
			wotwP("Hmm... That doesn't sound right. That can't be the killer..."),
			wotwN(wotwHudsonNPC, "Unless... he is the killer, but he didn't take the letter with him because he's already given it to the person it's intended for..."),
			wotwP("Which means it's already been delivered..."),
			wotwN(wotwHudsonNPC, "Damn! If the killer is giving these letters to someone, then..."),
			wotwP("Betty! She's the only person who's been around for all of this. She has to be involved!"),
			wotwN(wotwHudsonNPC, "No... That can't be. She's not the one the letters are for. She's..."),
			wotwP("Wait. What do you know?"),
			wotwN(wotwHudsonNPC, "Damn. I'm such a fool. Betty is in danger. We need to find her. Right now."),
			wotwP("How? We don't know where she is."),
			wotwN(wotwHudsonNPC, "I know where she'll be. There's an island south of Shayzien. We can get there through a tunnel near the city walls. We need to hurry."),
			wotwA(func() { w.setStage(p, wotwStageShayzienDone) }),
		)
		return
	}
	wotwPlay(p,
		wotwP("Sergeant, what's going on? Who is this?"),
		wotwN(wotwHudsonNPC, "His name is Captain Edward Edwards. He was a former member of the Shayzien Army, and... a member of the Keystone Lodge."),
		wotwP("Wait, so..."),
		wotwN(wotwHudsonNPC, "Yes. It seems the killer is targeting members of the Keystone Lodge. That's how I knew who their next victim would be."),
		wotwP("But how? How did you know that?"),
		wotwN(wotwHudsonNPC, "The letters... When you told me the symbols mentioned 'Edward', it was clear to me that it could only be referring to Captain Edwards. Not many Edwards in Shayzien, and this is the only one in the Keystone Lodge."),
		wotwP("Then... you must have the final piece of the cipher?"),
		wotwN(wotwHudsonNPC, "Yes. The Keystone Lodge has a key..."),
		wotwP("Very original..."),
		wotwN(wotwHudsonNPC, "It was an amulet. All members of the lodge had one. It gave us access to a hidden meeting place. The amulet had the symbol of the Keystone Lodge on it, and was designed to decode our secret messages."),
		wotwP("But surely this means the killer is also a member of the Keystone Lodge? How else would they know about all this?"),
		wotwN(wotwHudsonNPC, "That's what I'm afraid of. The killer is clearly targeting members of the lodge, and I don't know who they could be. I'm... I'm the only remaining member now."),
		wotwP("Unless..."),
		wotwN(wotwHudsonNPC, "What?"),
		wotwP("You said you were the one who closed the lodge down. Why did you do that?"),
		wotwN(wotwHudsonNPC, "The lodge... It was meant to do good, but... People started to take things too far. The secrecy... the ciphers... It became an obsession. It was getting dangerous. I had to put a stop to it."),
		wotwN(wotwHudsonNPC, "Most people understood, but there were a few who were very upset. They wanted the lodge to continue. They wanted it to continue as it had before."),
		wotwP("And you think one of them is responsible for this?"),
		wotwN(wotwHudsonNPC, "Possibly. For now, though, we need to focus on the investigation. Look around here and see what you can find. I'll have the corporals keep an eye on things here."),
	)
}

func (w *writingsOnTheWall) talkKyle(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != wotwKyleNPC {
		return false
	}
	stage := w.quest.GetStage(p)
	if stage < wotwStageShayzien || stage > wotwStageShayzienDone {
		return false
	}
	wotwPlay(p,
		wotwN(wotwKyleNPC, "Hello. Do you need something?"),
		wotwP("I wanted to ask you some questions about what happened here."),
		wotwN(wotwKyleNPC, "Ah, yes. I suppose so."),
		wotwA(func() {
			w.questionMenu(p, wotwKyleNPC, "kyle", []wotwQuestion{
				{
					label: "What do you know about the victim?",
					lines: wotwSay(wotwKyleNPC,
						[2]string{"P", "What do you know about the victim?"},
						[2]string{"N", "Oh, Captain Edwards? He was a good man. He was in the army once, but that was before my time. He kept to himself, mostly."},
						[2]string{"P", "And you live nearby, I take it?"},
						[2]string{"N", "Aye, that's right. Just up the road here."}),
					after: func() { w.setFlag(p, "shayzienVictimInfo") },
				},
				{
					label: "What did you see?",
					lines: wotwSay(wotwKyleNPC,
						[2]string{"P", "What did you see?"},
						[2]string{"N", "I was walking down the road here earlier when I saw someone in a dark robe leaving the house. It was very strange... He didn't look like he was from around here."},
						[2]string{"P", "And what did you do?"},
						[2]string{"N", "I thought something might be wrong, so I went inside and... I found... I found the body... I ran straight to the administration building."},
						[2]string{"P", "Did you see anything else?"},
						[2]string{"N", "No. That was it."}),
					after: func() { w.setFlag(p, "shayzienWitness") },
				},
				{
					label: "Do you know why someone would want the victim dead?",
					lines: wotwSay(wotwKyleNPC,
						[2]string{"P", "Do you know why someone would want the victim dead?"},
						[2]string{"N", "No, I don't know of any reason. He was a good man."}),
				},
			}, "", "")
		}),
	)
	return true
}

func (w *writingsOnTheWall) inspectEdwards(p *game.Player) {
	var parts []wotwBodyPart
	parts = []wotwBodyPart{
		{"Inspect the head.", "You inspect the victim's head. The eyes have been removed, and there's a dagger in the back of his neck.", 0,
			func() { w.setFlag(p, "shayzienEyes"); w.inspectBody(p, parts) }},
		{"Inspect the arms.", "You inspect the victim's arms. They're coated in blood, and his hands have been removed.", 0,
			func() { w.setFlag(p, "shayzienHands"); w.inspectBody(p, parts) }},
		{"Inspect the torso.", "You inspect the victim's torso. There's a single stab wound to the heart that is almost certainly the cause of death.", 0, nil},
		{"Inspect the legs.", "You inspect the victim's legs. You don't find anything of note.", 0, nil},
	}
	w.inspectBody(p, parts)
}

func (w *writingsOnTheWall) shayzienBlood(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	if stage < wotwStageShayzien || stage >= wotwStageShayzienDone {
		return false
	}
	w.sendInterface(p, wotwBloodShayzienIface)
	w.setFlag(p, "shayzienWall")
	return true
}

func (w *writingsOnTheWall) shayzienShelves(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	if stage < wotwStageShayzien || stage >= wotwStageShayzienDone {
		return false
	}
	w.setFlag(p, "shayzienShelves")
	wotwPlay(p, wotwS(
		"You search the shelves. There's a collection of books here, but all of them are covered in blood. You spot some symbols written in the blood on the shelves."))
	return true
}

// ---- hideout and finale ----

func (w *writingsOnTheWall) plantInspect(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwPlant ||
		w.quest.GetStage(p) < wotwStageShayzienDone {
		return false
	}
	wotwPlay(p,
		wotwS("You spot a ladder hidden under the plant. It leads to a small tunnel that seems to head to a nearby island."),
		wotwMenu("Select an option",
			wotwOption{"Go down.", func() {
				if sender := p81SenderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
				p81Move(p, wotwTileHideoutArrive)
			}},
			wotwOption{"Leave.", nil},
		),
	)
	return true
}

func (w *writingsOnTheWall) hideoutLadder(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != wotwHideoutLadder ||
		w.quest.GetStage(p) < wotwStageShayzienDone {
		return false
	}
	destination := wotwTileIslandExit
	w.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: p, Destination: &destination,
	})
	return true
}

func (w *writingsOnTheWall) hideoutBlood(p *game.Player) bool {
	stage := w.quest.GetStage(p)
	if stage < wotwStageShayzienDone || stage > wotwStageFinale {
		return false
	}
	w.sendInterface(p, wotwHideoutInterface)
	if stage == wotwStageFinale {
		return true
	}
	w.setStage(p, wotwStageFinale)
	w.finaleScene(p)
	return true
}

func (w *writingsOnTheWall) finaleScene(p *game.Player) {
	wotwPlay(p,
		wotwS("You read the symbols on the wall. They say: 'It's you. You're the killer.'"),
		wotwN(wotwBettyNPC, "Adventurer!"),
		wotwP("Betty! You're here!"),
		wotwN(wotwBettyNPC, "Of course I'm here. What did you think?"),
		wotwP("I thought... We thought you were in danger. We thought the killer was coming for you."),
		wotwN(wotwBettyNPC, "I see. And you came to rescue me?"),
		wotwP("Yes!"),
		wotwN(wotwBettyNPC, "That's sweet of you. It really is. But I'm afraid you're too late."),
		wotwP("What do you mean?"),
		wotwN(wotwBettyNPC, "The killer has already been here. The killer has already done their work."),
		wotwP("Then... where are they?"),
		wotwN(wotwBettyNPC, "Right here, Adventurer. Right here."),
		wotwS("A cutscene begins. Betty is revealed as the killer."),
		wotwP("Betty... You..."),
		wotwN(wotwBettyNPC, "Yes. It was me. It was always me."),
		wotwP("But... your father... your uncle..."),
		wotwN(wotwBettyNPC, "Oh, please. Don't you get it? The Keystone Lodge was supposed to be something great. It was supposed to change the world for the better. But it was taken away from us."),
		wotwN(wotwBettyNPC, "My father... my uncle... they were members of the lodge, but they let it die. They let Sergeant Hudson kill it, and they did nothing to stop him."),
		wotwP("So you killed them?"),
		wotwN(wotwBettyNPC, "I gave them a chance. I gave them all a chance. I sent them letters, telling them what I was going to do. I told them that if they wanted to live, they needed to bring the lodge back."),
		wotwN(wotwBettyNPC, "But they didn't. They chose to die instead. They chose to let the lodge die with them."),
		wotwP("And Captain Jensen? Captain Edwards?"),
		wotwN(wotwBettyNPC, "They were all members. They all had a chance. They all chose to die."),
		wotwP("And the symbols? The ciphers?"),
		wotwN(wotwBettyNPC, "I wanted Sergeant Hudson to know. I wanted him to understand what he had done. I wanted him to feel the pain of losing everything he cared about."),
		wotwP("But why involve me?"),
		wotwN(wotwBettyNPC, "I needed someone to investigate. Someone to find the clues and bring them to Sergeant Hudson. Someone he would listen to."),
		wotwP("And now?"),
		wotwN(wotwBettyNPC, "Now, it's time for Sergeant Hudson to pay for what he did. And you, Adventurer... you've served your purpose."),
		wotwS("Sergeant Hudson arrives."),
		wotwN(wotwHudsonNPC, "Betty! Stop this madness!"),
		wotwN(wotwBettyNPC, "Ah, Sergeant. You're just in time."),
		wotwN(wotwHudsonNPC, "Betty, please. This has to stop."),
		wotwN(wotwBettyNPC, "It will stop when you pay for what you did. When you understand the pain you've caused."),
		wotwN(wotwHudsonNPC, "I understand, Betty. I understand that I hurt you. But this isn't the way."),
		wotwN(wotwBettyNPC, "It's the only way."),
		wotwS("Betty attacks Sergeant Hudson, but he disarms her."),
		wotwN(wotwHudsonNPC, "I'm sorry, Betty. I'm so sorry."),
		wotwS("Betty is taken away by the corporals."),
		wotwN(wotwHudsonNPC, "Adventurer... Thank you. Thank you for everything you've done."),
		wotwP("I... I don't know what to say."),
		wotwN(wotwHudsonNPC, "There's nothing to say. It's over now. Come and see me at the Shayzien Administration when you're ready. I owe you a proper thank you."),
	)
}

func (w *writingsOnTheWall) finaleHudson(p *game.Player) {
	wotwPlay(p,
		wotwN(wotwHudsonNPC, "Adventurer. Thank you for coming."),
		wotwP("How are you doing, Sergeant?"),
		wotwN(wotwHudsonNPC, "I've been better. But... it's over now. Betty is in custody, and she'll face justice for what she's done."),
		wotwP("And the Keystone Lodge?"),
		wotwN(wotwHudsonNPC, "It's gone. For good this time. And that's for the best."),
		wotwP("I suppose so."),
		wotwN(wotwHudsonNPC, "Here. I want you to have this. It's the amulet of sight. It was the key to the Keystone Lodge. It should help you see things more clearly."),
		wotwA(func() {
			w.quest.Complete(p, CompleteOptions{})
			w.syncNpcs(p)
		}),
	)
}

func (w *writingsOnTheWall) postQuestHudson(p *game.Player) {
	wotwPlay(p,
		wotwN(wotwHudsonNPC, "Adventurer."),
		wotwP("Hello, Sergeant."),
		wotwMenu("Select an option",
			wotwOption{"How are you doing?", func() {
				wotwPlay(p,
					wotwP("How are you doing?"),
					wotwN(wotwHudsonNPC, "I'm doing as well as can be expected. It's been a difficult time, but I'm getting through it."),
					wotwA(func() { w.postQuestHudson(p) }))
			}},
			wotwOption{"Can I get another amulet of sight?", func() {
				w.buyAmulet(p)
			}},
			wotwOption{"Goodbye.", func() {
				wotwPlay(p,
					wotwP("Goodbye."),
					wotwN(wotwHudsonNPC, "Take care, Adventurer."))
			}},
		),
	)
}

func (w *writingsOnTheWall) buyAmulet(p *game.Player) {
	wotwPlay(p,
		wotwP("Can I get another amulet of sight?"),
		wotwN(wotwHudsonNPC, "Of course. That'll be 1,500 coins."),
		wotwMenu("Select an option",
			wotwOption{"Pay 1,500 coins.", func() { w.payAmulet(p) }},
			wotwOption{"No thanks.", func() {
				wotwPlay(p,
					wotwP("No thanks."),
					wotwN(wotwHudsonNPC, "Alright. Let me know if you change your mind."),
					wotwA(func() { w.postQuestHudson(p) }))
			}},
		),
	)
}

func (w *writingsOnTheWall) payAmulet(p *game.Player) {
	coins := 0
	if inv := p.Inventory(); inv != nil {
		coins = inv.GetAmount(wotwCoinsItem)
	}
	if coins < wotwAmuletPrice {
		wotwPlay(p,
			wotwP("I don't have that many coins."),
			wotwN(wotwHudsonNPC, "Then I'm afraid I can't help you."),
			wotwA(func() { w.postQuestHudson(p) }))
		return
	}
	if p81FreeSlots(p) < 1 {
		wotwPlay(p,
			wotwP("I don't have room for that."),
			wotwN(wotwHudsonNPC, "Then come back when you do."),
			wotwA(func() { w.postQuestHudson(p) }))
		return
	}
	p81Delete(p, wotwCoinsItem, wotwAmuletPrice)
	wotwGive(p, wotwAmuletOfSightItem)
	wotwPlay(p,
		wotwN(wotwHudsonNPC, "Here you go."),
		wotwA(func() { w.postQuestHudson(p) }))
}

// ---- journal, registration ----

func wotwJournal(p *game.Player, q *Quest, stage int, _ *Row) []string {
	switch {
	case stage == 0:
		return []string{
			"I can start this quest by talking to <col=8f0000>Betty</col> in <col=8f0000>Land's End</col>.",
			"", "Requirements:",
			"22 Agility",
			"20 Thieving",
		}
	case stage == wotwStageStarted:
		return []string{
			"Betty's father has been murdered. I need to speak to",
			"Sergeant Hudson to get permission to investigate.",
		}
	case stage >= wotwStagePermitted && stage < wotwStageReport:
		return []string{
			"I have permission to investigate the murder at Land's",
			"End. I should examine the crime scene and talk to",
			"witnesses.",
		}
	case stage >= wotwStageReport && stage < wotwStageUncle:
		return []string{
			"I've found evidence at Land's End. I should report",
			"back to Sergeant Hudson.",
		}
	case stage == wotwStageUncle:
		return []string{
			"Betty has gone to her uncle's house south of",
			"Hosidius. I should meet her there.",
		}
	case stage == wotwStageBasement:
		return []string{
			"Betty's uncle has been murdered in his basement. I",
			"should investigate the basement and talk to",
			"witnesses nearby.",
		}
	case stage >= wotwStageClues && stage < wotwStageCell:
		return []string{
			"I've found clues in Hosidius. Betty wants to go to",
			"Captain Jensen in Port Piscarilius for protection.",
		}
	case stage == wotwStageCell:
		return []string{
			"I've been arrested and thrown in a cell in Port",
			"Piscarilius. I need to find a way out.",
		}
	case stage >= wotwStageEscaped && stage < wotwStageJensenDone:
		return []string{
			"I've escaped the cell. I need to investigate",
			"Captain Jensen's house.",
		}
	case stage >= wotwStageJensenDone && stage < wotwStageCellBlood:
		return []string{
			"I've investigated Captain Jensen's house. I should",
			"return to the cell.",
		}
	case stage == wotwStageCellBlood:
		return []string{
			"I'm back in the cell. I should look at the blood",
			"on the wall.",
		}
	case stage == wotwStageDecode:
		return []string{
			"The blood on the cell wall mentioned Shayzien and",
			"Edward. I should go to the war tent in Shayzien.",
		}
	case stage >= wotwStageShayzien && stage < wotwStageShayzienDone:
		return []string{
			"Captain Edwards has been murdered in Shayzien. I",
			"should investigate the crime scene and talk to",
			"witnesses.",
		}
	case stage == wotwStageShayzienDone:
		return []string{
			"Betty is in danger. I need to find the island",
			"hideout south of Shayzien.",
		}
	case stage == wotwStageFinale:
		return []string{
			"The killer has been revealed. I should speak to",
			"Sergeant Hudson at the Shayzien Administration.",
		}
	default:
		return []string{
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
}

func registerWritingsOnTheWall(rt *runtime, api *plugins.Api) *writingsOnTheWall {
	w := &writingsOnTheWall{
		rt: rt, api: api,
		tracked: map[*game.Player]map[string]*game.NPC{},
	}
	w.quest = rt.registerQuest(api, QuestDef{
		Key: "writings_on_the_wall", Name: "The Writing's on the Wall",
		VarbitID: wotwStageVarbit, HasVarbit: true,
		StartedValue: intPtr(wotwStageStarted), CompletionValue: intPtr(wotwStageComplete),
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 2500},
			{SkillID: game.SkillThieving, Amount: 2500},
		},
		RewardItemID: intPtr(wotwAmuletOfSightItem), RewardItemLabel: "An amulet of sight",
		ScrollItemID: intPtr(wotwAmuletOfSightItem),
		BuildJournal: wotwJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			_ = opts
			w.syncNpcs(p)
		},
	})
	api.PersistAttribute(wotwFlagsAttribute, map[string]any{})
	api.PersistAttribute(wotwAskedAttribute, map[string]any{})

	api.OnNpcInteraction("Betty", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkBetty,
	})
	api.OnNpcInteraction("Sergeant Hudson", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkHudson,
	})
	api.OnNpcInteraction("Corporal Breiman", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkCorporal(wotwBreimanNPC),
	})
	api.OnNpcInteraction("Corporal Campter", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkCorporal(wotwCampterNPC),
	})
	api.OnNpcInteraction("Hugor", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkHugor,
	})
	api.OnNpcInteraction("Lan the Butcher", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkLan,
	})
	api.OnNpcInteraction("Monk", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.hosidiusWitness(wotwMonkNPC, "monk", w.monkQuestions,
			"May Saradomin watch over you."),
	})
	api.OnNpcInteraction("Joyce", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.hosidiusWitness(wotwJoyceNPC, "joyce", w.joyceQuestions, ""),
	})
	api.OnNpcInteraction("Kyle", map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.talkKyle,
	})

	api.OnObjectInteractionNamed("Dead Body", map[string]plugins.ObjectInteractionHandler{
		"Inspect": w.bodyOption,
		"Search":  w.bodyOption,
	})
	api.OnObjectInteractionNamed("Blood", map[string]plugins.ObjectInteractionHandler{
		"Inspect": w.bloodInspect,
	})
	api.OnObjectInteractionNamed("Shelves", map[string]plugins.ObjectInteractionHandler{
		"Search": w.shelvesSearch,
	})
	api.OnObjectInteractionNamed("Bed", map[string]plugins.ObjectInteractionHandler{
		"Search": w.butcherBed,
	})
	api.OnBeforeObjectInteraction(w.beforeDoor)
	api.OnObjectRoute(w.cellWallRoute)
	api.OnObjectInteractionNamed("Window", map[string]plugins.ObjectInteractionHandler{
		"Climb-through": w.windowClimb,
	})
	api.OnObjectInteractionNamed("Ladder", map[string]plugins.ObjectInteractionHandler{
		"Climb-up":   w.climbUpLadder,
		"Climb-down": w.houseLadderDown,
	})
	api.OnObjectInteractionNamed("Plant", map[string]plugins.ObjectInteractionHandler{
		"Inspect": w.plantInspect,
	})
	api.OnObjectInteractionNamed("Compost Bin", map[string]plugins.ObjectInteractionHandler{
		"Search": w.compostSearch,
	})
	api.OnObjectInteractionNamed("Wall", map[string]plugins.ObjectInteractionHandler{
		"Remove-plank": w.removePlank,
		"Climb-over":   w.climbOver,
	})
	api.OnObjectInteractionNamed("Drawers", map[string]plugins.ObjectInteractionHandler{
		"Inspect": w.drawersInspect,
	})
	api.OnObjectInteractionNamed("Wardrobe", map[string]plugins.ObjectInteractionHandler{
		"Search": w.wardrobeSearch,
	})
	api.OnObjectInteractionNamed("Bookcase", map[string]plugins.ObjectInteractionHandler{
		"Search": w.bookcaseSearch,
	})

	api.OnItemActionNamed("Letter", map[string]plugins.ItemActionHandler{
		"Read": w.readLetter,
	}, nil)
	api.OnItemActionNamed("Newspaper cutting", map[string]plugins.ItemActionHandler{
		"Read": w.readNewspaper,
	}, nil)
	api.OnItemActionNamed("Certificate", map[string]plugins.ItemActionHandler{
		"Read": w.readCertificate,
	}, nil)
	api.OnItemActionNamed("Bloody knife", map[string]plugins.ItemActionHandler{
		"Inspect": w.inspectKnife,
	}, nil)
	api.OnItemActionNamed("Human head", map[string]plugins.ItemActionHandler{
		"Inspect": w.inspectHead,
	}, nil)

	jensenHouse := game.NewArea("writings-on-the-wall:jensen-house",
		[]game.Boundary{game.NewBoundary(
			wotwJensenHouseBox.minX, wotwJensenHouseBox.maxX,
			wotwJensenHouseBox.minY, wotwJensenHouseBox.maxY, 0)})
	jensenHouse.ProcessHook = w.jensenHouseGuard
	api.RegisterArea(jensenHouse)
	cell := game.NewArea("writings-on-the-wall:cell",
		[]game.Boundary{game.NewBoundary(
			wotwCellBox.minX, wotwCellBox.maxX,
			wotwCellBox.minY, wotwCellBox.maxY, 0)})
	cell.CanTeleportHook = w.cellCanTeleport
	api.RegisterArea(cell)
	warTent := game.NewArea("writings-on-the-wall:war-tent",
		[]game.Boundary{game.NewBoundary(
			wotwWarTentBox.minX, wotwWarTentBox.maxX,
			wotwWarTentBox.minY, wotwWarTentBox.maxY, 0)})
	warTent.ProcessHook = w.warTentScene
	api.RegisterArea(warTent)

	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil || event.Player.IsBot {
			return
		}
		w.sendFlags(event.Player)
		rt.refreshQuestList(event.Player, false)
		w.syncNpcs(event.Player)
	})
	return w
}
