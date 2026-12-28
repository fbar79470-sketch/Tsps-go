// Package tutorialisland is the Go port of TutorialIsland
// (plugins/areas/TutorialIsland.plugin.js + tutorialisland/
// Common, Interface, Instructors, Skills, Combat, Paths and
// Leave units, 1,908 lines, commit bfd81e3; Phase 102,
// PHASE102_PLAN.md). Progress is the OSRS tutorial varp (281)
// value; step data is transcribed in data.go; instructor words
// come from the npc-dialogues.json "Learning the Ropes" page.
//
// Off by default, as upstream ships it ("plugins":
// {"TutorialIsland": false} in world.json): a world turns it on
// in world.local.json with {"plugins":{"TutorialIsland":true}}.
package tutorialisland

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	progressAttribute   = "tutorial-island:progress"
	bankCoinsAttribute  = "tutorial-island:bank-coins-given"
	experienceAttribute = "tutorial-island:experience"
	legacyStageAttr     = "tutorial.island.stage"
	skipPendingAttr     = "tutorial-island:skip-pending"
	bankCoins           = 25
	coinsItem           = 995
)

// Step values (tutorial-island.json step names).
const (
	stepPastExperience    = 1
	stepGielinorTalk      = 2
	stepOpenSettings      = 3
	stepSettingsOpened    = 7
	stepGielinorDoor      = 10
	stepSurvivalTalk      = 20
	stepOpenInventory     = 30
	stepFish              = 40
	stepOpenSkills        = 50
	stepSkillsOpened      = 60
	stepChopTree          = 70
	stepLightFire         = 80
	stepCookShrimp        = 90
	stepSurvivalGate      = 120
	stepChefDoor          = 130
	stepChefTalk          = 140
	stepMakeDough         = 150
	stepBakeBread         = 160
	stepChefExit          = 170
	stepQuestDoor         = 200
	stepQuestTalk         = 220
	stepOpenQuests        = 230
	stepQuestsOpened      = 240
	stepQuestLadder       = 250
	stepMiningTalk        = 260
	stepMineTin           = 300
	stepMineCopper        = 310
	stepSmelt             = 320
	stepBarSmelted        = 330
	stepUseAnvil          = 340
	stepSmithDagger       = 350
	stepMiningGate        = 360
	stepCombatTalk        = 370
	stepOpenEquipment     = 390
	stepOpenEquipmentStat = 400
	stepEquipDagger       = 405
	stepDaggerEquipped    = 410
	stepEquipSwordShield  = 420
	stepOpenCombat        = 430
	stepEnterRatPen       = 440
	stepAttackRat         = 450
	stepFightingRat       = 460
	stepRatKilled         = 470
	stepRangeRat          = 480
	stepRangingRat        = 490
	stepCombatLadder      = 500
	stepOpenBank          = 510
	stepPollBooth         = 520
	stepBankDoor          = 525
	stepAccountTalk       = 530
	stepOpenAccount       = 531
	stepAccountOpened     = 532
	stepAccountDoor       = 540
	stepPrayerTalk        = 550
	stepOpenPrayer        = 560
	stepPrayerOpened      = 570
	stepPrayerDoor        = 610
	stepMagicTalk         = 620
	stepOpenMagic         = 630
	stepMagicOpened       = 640
	stepCastWindStrike    = 650
	stepWindStrikeCast    = 670
	stepLeaveTalk         = 671
	stepHomeTeleport      = 680
	stepCompleted         = 1000
)

// Tutorial NPC ids, including duplicate secondary ids (IDS).
var (
	idsGielinor = []int{3308, 9476}
	idsSurvival = []int{8503, 9477}
	idsChef     = []int{3305}
	idsQuest    = []int{3312, 9480}
	idsMining   = []int{3311, 9481}
	idsCombat   = []int{3307, 9482}
	idsMagic    = []int{3309, 9487}
	idsAccount  = []int{3310}
	idsPrayer   = []int{3319, 9485}
	idsIronman  = []int{7941, 7942, 9486}
)

const (
	npcRat         = 3313
	npcChicken     = 3316
	npcFishingSpot = 3317
)

var tutorialNPCs = func() map[int]bool {
	m := map[int]bool{}
	for _, ids := range [][]int{idsGielinor, idsSurvival, idsChef, idsQuest, idsMining, idsCombat, idsMagic, idsAccount, idsPrayer, idsIronman} {
		for _, id := range ids {
			m[id] = true
		}
	}
	return m
}()

func inIDs(ids []int, id int) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// legacyStages maps the pre-varp 0..53 stage index to a step value.
var legacyStages = []int{
	2, 2, 2, 3, 10, 20, 30, 40, 50, 60, 70, 80, 90, 120, 130, 140, 150, 160, 170, 200, 220, 230, 250, 260,
	300, 320, 330, 340, 360, 370, 390, 400, 405, 410, 430, 450, 470, 500, 510, 520, 530, 531, 540, 550, 560,
	610, 620, 620, 630, 650, 650, 671, 680, 1000,
}

var stepByValue = func() map[int]*stepData {
	m := map[int]*stepData{}
	for i := range steps {
		m[steps[i].value] = &steps[i]
	}
	return m
}()

// sender is the per-player packet surface the Interface unit
// uses; *session.Session satisfies it.
type sender interface {
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendInterface(id int)
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendGameframeTabSetup(group int)
	SendInterfaceRemoval()
	SendSound(soundID, volume, delay int)
	SendPacket(packet []byte)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type arrowState struct {
	value int
	far   bool
	x, y  int
	index int
}

type state struct {
	mu  sync.Mutex
	api *plugins.Api

	shown         map[*game.Player]bool
	openTabs      map[*game.Player]map[int]bool
	arrowFollow   map[*game.Player]*arrowState
	attackedRat   map[*game.Player]*game.NPC
	lastWeapon    map[*game.Player]int
	textUp        map[*game.Player]bool
	compHighlight map[*game.Player][]int
	busy          map[*game.Player]any
	opening       map[*passage]bool
	passedSkip    map[*game.Player]bool

	// World seams (cmd/server tutorialwiring.go).
	npcs         func() []*game.NPC
	spawn        game.Location
	hasSpawn     bool
	membersWorld bool
}

var shared = &state{
	shown:         map[*game.Player]bool{},
	openTabs:      map[*game.Player]map[int]bool{},
	arrowFollow:   map[*game.Player]*arrowState{},
	attackedRat:   map[*game.Player]*game.NPC{},
	lastWeapon:    map[*game.Player]int{},
	textUp:        map[*game.Player]bool{},
	compHighlight: map[*game.Player][]int{},
	busy:          map[*game.Player]any{},
	opening:       map[*passage]bool{},
	passedSkip:    map[*game.Player]bool{},
	membersWorld:  true,
}

// SetWorldSeams installs the world-backed seams: the NPC list
// (hint-arrow finder), the world spawn (complete) and the
// members-world flag (dialogue conditions). cmd/server calls it
// once the world is built.
func SetWorldSeams(npcs func() []*game.NPC, spawn game.Location, members bool) {
	shared.npcs = npcs
	shared.spawn = spawn
	shared.hasSpawn = true
	shared.membersWorld = members
}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

func (s *state) later(ticks int, action func()) {
	if s.api == nil || action == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	tm.Schedule(game.NewTask(ticks, func(int64) bool {
		action()
		return true
	}))
}

// attrInt reads a numeric attribute; ok=false when absent or
// non-numeric (Number(undefined) is NaN upstream).
func attrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case float32:
		return int(n), true
	}
	return 0, false
}

// appliesTo: league characters have their own onboarding.
func appliesTo(p *game.Player) bool {
	return p != nil && p.Profile != "league"
}

// progress reads progress, migrating a legacy stage index the
// first time; -1 when not participating.
func (s *state) progress(p *game.Player) int {
	if !appliesTo(p) {
		return -1
	}
	if v, ok := attrInt(p.GetAttribute(progressAttribute)); ok {
		return v
	}
	legacy, ok := attrInt(p.GetAttribute(legacyStageAttr))
	if !ok {
		return -1
	}
	if legacy < 0 {
		legacy = 0
	}
	if legacy > len(legacyStages)-1 {
		legacy = len(legacyStages) - 1
	}
	migrated := legacyStages[legacy]
	p.SetAttribute(progressAttribute, migrated)
	p.SetAttribute(legacyStageAttr, nil)
	return migrated
}

func (s *state) isActive(p *game.Player) bool {
	v := s.progress(p)
	return v >= stepPastExperience && v < stepCompleted
}

// stepEvent is the "tutorial:step" payload Learning the Ropes
// listens to (upstream Tutorial.onStep).
type stepEvent struct {
	Player *game.Player
	Value  int
}

func (s *state) setProgress(p *game.Player, value int) {
	finishing := value == stepCompleted && s.isActive(p)
	p.SetAttribute(progressAttribute, value)
	s.render(p, value)
	s.emit("tutorial:step", &stepEvent{Player: p, Value: value})
	if finishing {
		s.emit("tutorial:completed", &stepEvent{Player: p, Value: value})
	}
}

// advance moves on to value unless already there or further.
func (s *state) advance(p *game.Player, value int) bool {
	if !s.isActive(p) || s.progress(p) >= value {
		return false
	}
	s.setProgress(p, value)
	return true
}

// advanceFrom moves on to `to` only from `from`.
func (s *state) advanceFrom(p *game.Player, from, to int) bool {
	if s.progress(p) != from {
		return false
	}
	s.setProgress(p, to)
	return true
}

func inTutorial(loc game.Location) bool {
	if loc.Z != 0 {
		return false
	}
	if loc.X < 3060 || loc.X > 3165 {
		return false
	}
	return (loc.Y >= 3060 && loc.Y <= 3165) || (loc.Y >= 9400 && loc.Y <= 9620)
}

func atTutorial(p *game.Player) bool {
	return p != nil && inTutorial(p.Location())
}

func hasItem(p *game.Player, itemID int) bool {
	return p.Inventory().GetAmount(itemID) > 0 || p.Equipment().GetAmount(itemID) > 0
}

func worn(p *game.Player, itemID int) bool {
	return p.Equipment().GetAmount(itemID) > 0
}

// pronoun fills "[he/she]" by appearance.
func pronoun(p *game.Player, text string) string {
	male := true
	if p != nil && p.Appearance() != nil {
		male = p.Appearance().IsMale()
	}
	word := "he"
	if !male {
		word = "she"
	}
	return strings.ReplaceAll(text, "[he/she]", word)
}

// giveBankCoins gives the tutorial's 25 bank coins, once.
func (s *state) giveBankCoins(p *game.Player) {
	if p.GetAttribute(bankCoinsAttribute) == true {
		return
	}
	p.SetAttribute(bankCoinsAttribute, true)
	if bank := p.Bank(0); bank != nil {
		bank.Adds(coinsItem, bankCoins)
	}
}

type box struct {
	item  int // -1 = none
	items []int
	npc   int // -1 = none
	text  string
}

// showBoxes plays boxes one after another in the chatbox.
func (s *state) showBoxes(p *game.Player, boxes []box, then func()) {
	chain := game.NewDialogueChainBuilder()
	index := 0
	for _, b := range boxes {
		text := pronoun(p, b.text)
		switch {
		case len(b.items) >= 2:
			chain.Add(game.NewDoubleItemStatementDialogue(index, b.items[0], b.items[1], text))
		case b.item >= 0:
			chain.Add(game.NewItemStatementDialogue(index, b.item, text))
		case b.npc >= 0:
			chain.Add(game.NewNpcDialogue(index, b.npc, text))
		default:
			chain.Add(game.NewStatementDialogue(index, text))
		}
		index++
	}
	if then != nil {
		chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(then)))
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(chain)
	}
}

func boolPtr(b bool) *bool { return &b }

// Plugin is the registered TutorialIsland plugin value.
var Plugin = plugins.Plugin{
	Name:        "TutorialIsland",
	Description: "The Tutorial Island onboarding for new players: guided steps, starter items and the route to Lumbridge.",
	Enabled:     boolPtr(false),
	Config: map[string]plugins.ConfigDeclaration{
		"TutorialIsland:allowSkip": {
			Type:       "boolean",
			Label:      "Allow skipping Tutorial Island",
			Default:    true,
			HasDefault: true,
			Help:       "The Gielinor Guide offers new players to skip the island, which misses some starter items and steps. Turn off to make everyone complete it.",
		},
	},
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnCustomEvent("tutorial:availability", func(payload any) {
			if q, ok := payload.(*availabilityQuery); ok {
				q.Available = true
			}
		})
		shared.registerInterface(api)
		shared.registerInstructors(api)
		shared.registerSkills(api)
		shared.registerCombat(api)
		shared.registerPaths(api)
		shared.registerLeave(api)
	},
}

type availabilityQuery struct {
	Available bool
}

func init() { plugins.Register(Plugin) }

// hintPacket builds a hint-arrow packet (protocol.EncodeHintArrow).
func hintPacket(typ, a, b, c, d int) []byte {
	return protocol.EncodeHintArrow(typ, a, b, c, d)
}
