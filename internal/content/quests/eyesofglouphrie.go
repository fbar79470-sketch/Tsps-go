package quests

import (
	"regexp"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Eyes of Glouphrie (members), ported from
// EyesOfGlouphrie.Quest.js (1,148 lines).
//
// The words come from the "The Eyes of Glouphrie" transcript
// page. This file supplies the Brimstail and King Narnode
// Talk-to interception (their world spawns, 4913 and 1423, are
// not in the dialogue index), Hazelmere's variant selector, the
// prose-condition answers, the room inspection and machine
// interactions, the crystal-disc value puzzle, the
// evil-creature hunt and the completion reward.
//
// Stages (varp 844 "eyeglo_var1"; the stage itself is varbit
// 2497 "eyeglo_quest" bits 0-5, so the varp's
// sabotage/panel/eye sibling bits are left alone): 1 started,
// 2 sent to Hazelmere, 3 violet pentagon received, 4 machine
// sabotaged, 5 told to inspect the damage, 6 damage inspected,
// 7 machine repaired, 8 repair reported and discs received,
// 9 front panel unlocked, 10 machine activated, 11 all six
// spies killed, 12 complete. nativeProgress maps the durable
// stages to the native cache phases (0/1/5/15/20/20/20/25/27/
// 35/36-or-40/50/60; cache DB completes at 60).
//
// Requirements: The Grand Tree, 5 Construction (not boostable)
// and 46 Magic (not boostable, not needed to start upstream;
// the start hook checks all three, Magic also being the
// transcript's own mind-link condition). Grand Tree is read
// through the quest registry.
//
// Rewards: 2 Quest Points, 12,000 Magic / 2,500 Woodcutting /
// 6,000 Runecraft / 250 Construction XP and a crystal saw seed.
//
// Gaps/approximations (upstream's own, kept):
//   - the lock and control-panel numbers are fixed (4; 16 with
//     one slot, 30 with two, 48 with three) rather than
//     randomised. The panel previews inventory slots and
//     consumes the six discs on activation; the unlocking disc
//     remains in inventory. Retail unlocking-disc disposition
//     and relog behaviour are not established.
//   - all four activation controls validate the complete
//     six-disc puzzle; retail per-row button behaviour is not
//     established.
//   - Oaknock's exchanger is worked by using a disc on it; it
//     deterministically splits one disc into two of equal total
//     value instead of offering random exchanges.
//   - Brimstail's "three random discs" are a fixed set (green
//     square, blue triangle, yellow pentagon) so the fixed
//     puzzle is always solvable; the real quest rolls them.
//   - the six spies are spawned per player (owner-only) when
//     the machine activates, at fixed tiles; the cute-creature
//     models, the Brimstail-kills-his-creature case and the
//     entrance re-spawn are not simulated.
//   - cutscene stage directions (camera, maps, flashbacks) are
//     chatbox text only.
//   - while this quest is in progress Hazelmere plays its
//     variants; the shared Grand Tree dialogue resumes when it
//     is not (Grand Tree registers after this quest upstream;
//     in Go the coordinator's registration order decides).
//   - pre-sabotage machine clicks and the interface-less
//     puzzle steps answer with short system messages where the
//     wiki transcript has no matching line.
//   - Monkey Madness I is registered in Go but upstream answers
//     its "progressed far enough" condition false always; kept.
//   - the singing bowl's crystal-saw conversion is implemented;
//     crystal saw charges (varbit 2514) are not tracked, and
//     extracting sap from the pine tree is not.

const (
	eogPage      = "The Eyes of Glouphrie"
	eogStartHook = "quest:the-eyes-of-glouphrie:start"

	eogVarp            = 844 // "eyeglo_var1"
	eogVarbitQuest     = 2497
	eogVarbitBowlSeen  = 2515 // varp 845 bit 24, "eyeglo_bowl_seen"
	eogVarbitMachSeen  = 2516 // varp 845 bit 25, "eyeglo_machine_seen"
	eogStageStarted    = 1
	eogStageSent       = 2
	eogStageMetHazel   = 3
	eogStageSabotaged  = 4
	eogStageToldInsp   = 5
	eogStageInspected  = 6
	eogStageRepaired   = 7
	eogStageReported   = 8
	eogStageUnlocked   = 9
	eogStageOperation  = 10
	eogStageSpiesDead  = 11
	eogStageComplete   = 12
	eogConstructionReq = 5
	eogMagicReq        = 46

	eogBrimstailSpawn = 4913 // npc-spawns "Brimstail"

	eogMudRune       = 4698
	eogGroundMud     = 9594
	eogMagicGlue     = 9592
	eogBucketSap     = 4687
	eogPestleMortar  = 233
	eogOakLogs       = 1521
	eogMapleLogs     = 1517
	eogSaw           = 8794
	eogHammer        = 2347
	eogCrystalSaw    = 9625
	eogCrystalSeed   = 9626
	eogRedSquare     = 9599
	eogYellowTri     = 9606
	eogYellowPent    = 9608
	eogGreenSquare   = 9611
	eogBlueTri       = 9614
	eogVioletPent    = 9624
	eogMachineBroken = 17246 // Repair
	eogMachineLocked = 17247 // Unlock
	eogMachineFixed  = 17245 // Operate
	eogExchanger     = 17248 // Use
	eogMachinePanel  = 17272 // Inspect
	eogSingingBowl   = 17239 // Inspect / Sing-crystal
	eogBowlRange     = 3

	eogBitsAttr        = "quest.the_eyes_of_glouphrie.bits"
	eogBitBowlSeen     = 1 << 0
	eogBitPanelSeen    = 1 << 1
	eogBitFixedDiscs   = 1 << 2
	eogBitExtraDiscs   = 1 << 3
	eogBitSpokeNarnode = 1 << 4
	eogBitSpokeAfter   = 1 << 5

	eogUnlockValue = 4 // red square

	eogLockInterface  = 145
	eogMachInterface  = 189
	eogDiscSideIface  = 185
	eogDiscInventory  = 440
	eogInventoryInit  = 149
	eogSideModalUID   = (161 << 16) | 74
	eogDiscSideUID    = eogDiscSideIface << 16
	eogInspectBroken  = "the-anti-illusion-machine-inspecting-the-broken-machine"
	eogInspectAgain   = "the-anti-illusion-machine-inspecting-the-broken-machine-again"
	eogMakeGlue       = "the-anti-illusion-machine-making-magic-glue"
	eogRepairing      = "the-anti-illusion-machine-repairing-the-machine"
	eogPanelVariant   = "the-anti-illusion-machine-inspecting-the-machine-panel"
	eogNotOperational = "the-anti-illusion-machine-using-the-machine-attempting-to-activate-the-machine-without-the-correct-discs"
	eogAlreadyWorking = "the-anti-illusion-machine-attempting-to-operate-the-machine-after-it-activates"
	eogWrongUnlock    = "the-anti-illusion-machine-using-the-machine-attempting-to-unlock-the-machine-without-the-correct-disc"
	eogUnlockedPanel  = "the-anti-illusion-machine-using-the-machine-unlocking-the-machine-s-front-panel"
	eogExchangeOK     = "the-anti-illusion-machine-using-the-machine-accepting-an-exchange"
	eogExchangerEmpty = "the-anti-illusion-machine-using-the-machine-attempting-to-accept-an-exchange-without-a-disc-in-the-exchanger"
	eogActivation     = "the-anti-illusion-machine-unlocking-the-machine"
	eogAllSpiesDead   = "assassination-killing-all-evil-creatures"
)

var (
	eogBrimstailIDs = map[int]bool{4913: true, 4914: true, 11430: true, 11431: true}
	eogHazelmereIDs = map[int]bool{1422: true, 4647: true}
	eogBowlRim      = game.Location{X: 2388, Y: 9817, Z: 0}
	eogCaveBox      = [4]int{2370, 2410, 9800, 9840} // minX maxX minY maxY
	eogOperateSlots = []int{1, 2, 3}
	// green square; blue triangle + yellow pentagon;
	// red square + yellow triangle + violet pentagon.
	eogOperateValues = []int{16, 30, 48}
	eogSpySpawns     = []struct {
		id  int
		loc game.Location
	}{
		{1241, game.Location{X: 2406, Y: 9817, Z: 0}}, // by Brimstail
		{1244, game.Location{X: 2465, Y: 3496, Z: 0}}, // by King Narnode
		{1247, game.Location{X: 2466, Y: 3497, Z: 3}}, // top of the Grand Tree
		{1250, game.Location{X: 2413, Y: 3528, Z: 0}}, // tortoise pen
		{1253, game.Location{X: 2459, Y: 3446, Z: 0}}, // Stronghold spirit tree
		{1256, game.Location{X: 2461, Y: 3386, Z: 0}}, // Stronghold entrance
	}
	// Wiki export markers that would end the branch; the
	// conversation continues after them (the Hazelmere
	// magic-level conditions sit behind one).
	eogContinueMarkers = map[string]bool{
		"nEEScV": true, "B-nJgN": true, "Lhdq1_": true, "ggcPD6": true,
	}
	eogPanelButtons = func() []int {
		buttons := []int{}
		for _, child := range []int{8, 12, 13} {
			buttons = append(buttons, (eogLockInterface<<16)|child)
		}
		for _, child := range []int{24, 25, 26, 27, 28, 29, 38, 39, 42} {
			buttons = append(buttons, (eogMachInterface<<16)|child)
		}
		return append(buttons, eogDiscSideUID)
	}()
)

// Crystal disc values: colour (red 1 .. violet 7) x shape
// (circle 1, triangle 3, square 4, pentagon 5). The disc items
// run 9597..9624, four per colour in circle/triangle/square/
// pentagon order.
var eogDiscValueByItem = func() map[int]int {
	shapes := []int{1, 3, 4, 5}
	values := map[int]int{}
	for colour := 0; colour < 7; colour++ {
		for shape, value := range shapes {
			values[9597+colour*4+shape] = (colour + 1) * value
		}
	}
	return values
}()

// One canonical item per value, for the exchanger's splits.
// Iteration order is item-id ascending so the canonical pick
// matches upstream's insertion-ordered map.
var eogItemByValue, eogValuesDescending = func() (map[int]int, []int) {
	byValue := map[int]int{}
	for id := 9597; id <= 9624; id++ {
		if _, ok := byValue[eogDiscValueByItem[id]]; !ok {
			byValue[eogDiscValueByItem[id]] = id
		}
	}
	values := make([]int, 0, len(byValue))
	for value := range byValue {
		values = append(values, value)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(values)))
	return byValue, values
}()

func eogSpyBit(index int) int { return 1 << (6 + index) }

type eogDiscRef struct {
	slot int
	id   int
}

type eogPanelState struct {
	group    int
	selected *eogDiscRef
	lock     *eogDiscRef
	groups   [3][]eogDiscRef
}

type eogSpy struct {
	index int
	npc   *game.NPC
}

type eyesOfGlouphrie struct {
	rt              *runtime
	api             *plugins.Api
	quest           *Quest
	objectsDone     bool
	spies           map[*game.Player][]eogSpy
	puzzle          map[*game.Player]*eogPanelState
	normaliseRegexp *regexp.Regexp
}

func (e *eyesOfGlouphrie) bits(p *game.Player) int { return p81Attr(p, eogBitsAttr) }

func (e *eyesOfGlouphrie) hasBit(p *game.Player, bit int) bool {
	return e.bits(p)&bit != 0
}

func (e *eyesOfGlouphrie) setBit(p *game.Player, bit int) {
	p.SetAttribute(eogBitsAttr, e.bits(p)|bit)
}

func (e *eyesOfGlouphrie) killCount(p *game.Player) int {
	count := 0
	for i := range eogSpySpawns {
		if e.hasBit(p, eogSpyBit(i)) {
			count++
		}
	}
	return count
}

func (e *eyesOfGlouphrie) normalise(text string) string {
	text = strings.ToLower(text)
	text = strings.NewReplacer("'", "", "\u2019", "").Replace(text)
	return strings.TrimSpace(e.normaliseRegexp.ReplaceAllString(text, " "))
}

// ownsSawOrSeed: a crystal saw or seed held, worn, or in any
// bank tab but the search tab (a placeholder, amount 0, is not
// a seed).
func eogOwnsSawOrSeed(p *game.Player) bool {
	for _, id := range []int{eogCrystalSaw, eogCrystalSeed} {
		if p81Has(p, id, 1) {
			return true
		}
		if p.Equipment() != nil && p.Equipment().Contains(id) {
			return true
		}
		for tab := 0; tab < game.TotalBankTabs; tab++ {
			if tab == game.BankSearchTabIndex {
				continue
			}
			if bank := p.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
				return true
			}
		}
	}
	return false
}

func (e *eyesOfGlouphrie) meetsStartRequirements(p *game.Player) bool {
	return k132aQuestComplete(e.rt, p, "grand_tree") &&
		p.Skills().MaxLevel(game.SkillConstruction) >= eogConstructionReq &&
		p.Skills().MaxLevel(game.SkillMagic) >= eogMagicReq
}

func (e *eyesOfGlouphrie) notifyStartRequirements(p *game.Player) {
	if p.Skills().MaxLevel(game.SkillConstruction) < eogConstructionReq {
		p.SendMessage("You need a Construction level of at least 5 to start this quest.")
	}
	if p.Skills().MaxLevel(game.SkillMagic) < eogMagicReq {
		p.SendMessage("You need a Magic level of at least 46 to start this quest.")
	}
}

func eogHasRepairItems(p *game.Player) bool {
	return p81Has(p, eogOakLogs, 1) && p81Has(p, eogMapleLogs, 1) &&
		p81Has(p, eogMagicGlue, 1) && p81Has(p, eogSaw, 1) && p81Has(p, eogHammer, 1)
}

func (e *eyesOfGlouphrie) playVariant(p *game.Player, npcID int, variant string) {
	e.rt.startTranscript(p, npcID, eogPage, variant, nil)
}

func eogGrantItem(p *game.Player, itemID, amount int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	if p81FreeSlots(p) < amount {
		p.SendMessage("You need more inventory space.")
		return false
	}
	p81Give(p, itemID, amount)
	return true
}

func (e *eyesOfGlouphrie) ensureFixedDiscs(p *game.Player) {
	if e.hasBit(p, eogBitFixedDiscs) {
		return
	}
	if p81FreeSlots(p) < 2 {
		p.SendMessage("You need two free inventory slots.")
		return
	}
	e.setBit(p, eogBitFixedDiscs)
	p81Give(p, eogRedSquare, 1)
	p81Give(p, eogYellowTri, 1)
}

func (e *eyesOfGlouphrie) ensureExtraDiscs(p *game.Player) {
	if e.hasBit(p, eogBitExtraDiscs) {
		return
	}
	if p81FreeSlots(p) < 3 {
		p.SendMessage("You need three free inventory slots.")
		return
	}
	e.setBit(p, eogBitExtraDiscs)
	p81Give(p, eogGreenSquare, 1)
	p81Give(p, eogBlueTri, 1)
	p81Give(p, eogYellowPent, 1)
}

// eogSplitDisc splits a disc value into two valid disc values,
// largest first.
func eogSplitDisc(value int) (int, int, bool) {
	for _, high := range eogValuesDescending {
		if high >= value {
			continue
		}
		if low, ok := eogItemByValue[value-high]; ok {
			return eogItemByValue[high], low, true
		}
	}
	return 0, 0, false
}

// ---- journal and rewards ----

func (e *eyesOfGlouphrie) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= eogStageComplete:
		return []string{
			"<str>Brimstail asked me to help him understand Oaknock's</str>",
			"<str>anti-illusion machine. I repaired and restarted it,</str>",
			"<str>exposing Arposandran spies hidden in the Stronghold.</str>",
			"",
			"<str>King Narnode rewarded me with a crystal saw seed.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= eogStageSpiesDead:
		return []string{"I have killed all six spies. I should tell <col=800000>King Narnode</col>."}
	case stage >= eogStageOperation:
		return []string{
			"The machine revealed six evil creatures spying on the Stronghold.",
			"I have killed " + itoa(e.killCount(p)) + " of them so far.",
			"",
			"Speak to <col=800000>Brimstail</col> if the spying creatures trouble me.",
		}
	case stage >= eogStageUnlocked:
		return []string{"The machine's front panel is unlocked; I must match its numbers with crystal discs."}
	case stage >= eogStageReported:
		return []string{"Brimstail gave me crystal discs. I must unlock the machine's front panel."}
	case stage >= eogStageRepaired:
		return []string{"I repaired Oaknock's machine, but it is locked. Talk to <col=800000>Brimstail</col>."}
	case stage >= eogStageInspected:
		return []string{
			"The machine needs maple and oak logs and magic glue,",
			"with a saw and a hammer, to be repaired.",
		}
	case stage >= eogStageToldInsp:
		return []string{"Brimstail asked me to look at the damage to the machine."}
	case stage >= eogStageSabotaged:
		return []string{"The machine has been sabotaged! Talk to <col=800000>Brimstail</col>."}
	case stage >= eogStageMetHazel:
		return []string{"I have Hazelmere's violet pentagon. I should return to <col=800000>Brimstail</col>."}
	case stage >= eogStageSent:
		return []string{"Brimstail wants me to visit <col=800000>Hazelmere</col>, east of Yanille."}
	case stage >= eogStageStarted:
		return []string{"Brimstail asked me to look carefully around the next room and report back."}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Brimstail</col>",
		"in his cave in the <col=800000>Tree Gnome Stronghold</col>.",
		"",
		"Requirements: The Grand Tree, 5 Construction, 46 Magic.",
	}
}

func (e *eyesOfGlouphrie) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillMagic, 12000)
	skills.AddExperiences(game.SkillWoodcutting, 2500)
	skills.AddExperiences(game.SkillRunecrafting, 6000)
	skills.AddExperiences(game.SkillConstruction, 250)
}

// ---- dialogue: variant selection ----

// Hazelmere is indexed, so his Eyes variants are selected here.
func (e *eyesOfGlouphrie) selectHazelmereVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if !eogHazelmereIDs[ctx.NpcID] {
		return nil
	}
	stage := e.quest.GetStage(ctx.Player)
	switch {
	case stage >= eogStageComplete:
		if k132aQuestComplete(e.rt, ctx.Player, "grand_tree") {
			return p81Variant("Hazelmere", "standard-dialogue-after-the-eyes-of-glouphrie")
		}
		return nil
	case stage >= eogStageMetHazel:
		return p81Variant(eogPage, "discussion-with-hazelmere-talking-to-hazelmere-again-before-going-back-to-brimstail")
	case stage >= eogStageSent:
		return p81Variant(eogPage, "discussion-with-hazelmere-speaking-with-hazelmere")
	}
	return nil
}

func (e *eyesOfGlouphrie) brimstailVariant(p *game.Player) string {
	stage := e.quest.GetStage(p)
	switch {
	case stage >= eogStageSpiesDead:
		return "assassination-talking-to-brimstail-after-killing-all-evil-creatures"
	case stage >= eogStageOperation:
		if e.hasBit(p, eogSpyBit(0)) {
			return "assassination-talking-to-brimstail-after-killing-his-evil-creature"
		}
		if e.hasBit(p, eogBitSpokeAfter) {
			return "assassination-talking-to-brimstail-again"
		}
		return "assassination-talking-to-brimstail-after-activating-the-machine"
	case stage >= eogStageUnlocked:
		return "the-anti-illusion-machine-talking-to-brimstail-after-unlocking-the-machine-s-front-panel"
	case stage >= eogStageReported:
		return "the-anti-illusion-machine-talking-to-brimstail-again-before-unlocking-the-machine"
	case stage >= eogStageRepaired:
		return "the-anti-illusion-machine-after-repairing-the-machine"
	case stage >= eogStageInspected:
		return "the-anti-illusion-machine-talking-to-brimstail-again-after-inspecting-the-machine"
	case stage >= eogStageToldInsp:
		return "the-anti-illusion-machine-talking-to-brimstail-again-without-inspecting-the-machine"
	case stage >= eogStageSabotaged:
		return "the-anti-illusion-machine-speaking-to-brimstail-after-the-sabotage"
	case stage >= eogStageMetHazel:
		return "the-anti-illusion-machine-returning-to-brimstail"
	case stage >= eogStageSent:
		return "investigating-the-next-room-talking-to-brimstail-again-before-going-to-hazelmere"
	case stage >= eogStageStarted:
		if e.hasBit(p, eogBitBowlSeen) && e.hasBit(p, eogBitPanelSeen) {
			return "investigating-the-next-room-after-looking-at-the-room"
		}
		return "investigating-the-next-room-talking-to-brimstail-again-before-looking-at-the-room"
	}
	return "getting-started"
}

// The world Brimstail (4913) is not in the dialogue index, so
// Talk-to is owned here.
func (e *eyesOfGlouphrie) talkToBrimstail(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := e.quest.GetStage(p)
	if stage >= eogStageComplete {
		return false // standard post-quest page handles the crystal seed
	}
	if stage == 0 && !e.meetsStartRequirements(p) {
		return false
	}
	e.rt.startTranscript(p, event.NpcID, eogPage, e.brimstailVariant(p), event.NPC)
	return true
}

// The world King Narnode (1423) is not in the dialogue index
// either.
func (e *eyesOfGlouphrie) talkToNarnode(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := e.quest.GetStage(p)
	if stage < eogStageOperation || stage >= eogStageComplete {
		return false
	}
	var variant string
	switch {
	case stage >= eogStageSpiesDead:
		variant = "assassination-talking-to-narnode-again-2"
	case e.hasBit(p, eogBitSpokeNarnode):
		variant = "assassination-talking-to-narnode-again"
	default:
		variant = "assassination-talking-to-narnode"
		e.setBit(p, eogBitSpokeNarnode)
	}
	e.rt.startTranscript(p, event.NpcID, eogPage, variant, event.NPC)
	return true
}

// ---- dialogue: conditions, choices, hooks, actions ----

func (e *eyesOfGlouphrie) answerBrimstailCondition(p *game.Player, text, stepID string) *bool {
	switch stepID {
	case "OhN7qs": // doesn't have glue
		return p81Answer(!p81Has(p, eogMagicGlue, 1))
	case "tYl51e": // doesn't have oak logs
		return p81Answer(!p81Has(p, eogOakLogs, 1))
	case "d9P2K-": // doesn't have maple logs
		return p81Answer(!p81Has(p, eogMapleLogs, 1))
	case "Ip4VzN": // doesn't have a saw
		return p81Answer(!p81Has(p, eogSaw, 1))
	case "2DnRda": // doesn't have a hammer
		return p81Answer(!p81Has(p, eogHammer, 1))
	case "Rb59-2": // doesn't have a bucket of sap
		return p81Answer(!p81Has(p, eogBucketSap, 1))
	case "HXYWYK": // has a bucket of sap
		return p81Answer(p81Has(p, eogBucketSap, 1))
	case "r8Ly0u": // has not received the three extra discs
		return p81Answer(!e.hasBit(p, eogBitExtraDiscs))
	case "cHfg5Y": // progressed far enough into Monkey Madness I
		return p81Answer(false)
	case "b8Zhn0": // hasn't progressed far enough into Monkey Madness I
		return p81Answer(true)
	}
	value := strings.ToLower(text)
	switch {
	case strings.Contains(value, "before the eyes of glouphrie"):
		return p81Answer(e.quest.GetStage(p) == 0 && e.meetsStartRequirements(p))
	case strings.Contains(value, "after the eyes of glouphrie"):
		return p81Answer(e.quest.IsComplete(p))
	case strings.Contains(value, "does not have a crystal saw or crystal seed"):
		// Owned counts the bank: inventory only, a banked saw or
		// seed let Brimstail hand out seeds forever.
		return p81Answer(!eogOwnsSawOrSeed(p))
	case strings.Contains(value, "has a crystal saw or crystal seed"):
		return p81Answer(eogOwnsSawOrSeed(p))
	case strings.Contains(value, "crystal seed or uses it on brimstail"):
		return p81Answer(p81Has(p, eogCrystalSeed, 1))
	}
	return nil
}

func (e *eyesOfGlouphrie) answerHazelmereCondition(p *game.Player, text, stepID string) *bool {
	magic := p.Skills().MaxLevel(game.SkillMagic)
	if stepID == "IhqB-U" {
		return p81Answer(magic < eogMagicReq)
	}
	if stepID == "qErm7A" {
		return p81Answer(magic >= eogMagicReq)
	}
	value := strings.ToLower(text)
	if strings.Contains(value, "crystal saw seed") {
		return p81Answer(p81Has(p, eogCrystalSeed, 1))
	}
	if strings.Contains(value, "crystal saw") {
		return p81Answer(p81Has(p, eogCrystalSaw, 1))
	}
	return nil
}

func (e *eyesOfGlouphrie) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if eogBrimstailIDs[event.NpcID] {
		return e.answerBrimstailCondition(event.Player, event.Text, event.StepID)
	}
	if eogHazelmereIDs[event.NpcID] {
		return e.answerHazelmereCondition(event.Player, event.Text, event.StepID)
	}
	return nil
}

func (e *eyesOfGlouphrie) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !eogBrimstailIDs[event.NPCID] {
		return
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	switch e.normalise(event.Option) {
	case "ive had a look in the other room now":
		if stage == eogStageStarted {
			e.quest.SetStage(p, eogStageSent)
		}
	case "ive visited hazelmere he told me all sorts of interesting things":
		if stage == eogStageMetHazel {
			e.quest.SetStage(p, eogStageSabotaged)
		}
	case "the machine is broken i suspect sabotage":
		if stage == eogStageSabotaged {
			e.quest.SetStage(p, eogStageToldInsp)
		}
	case "i think ive fixed the machine now":
		if stage == eogStageRepaired {
			e.quest.SetStage(p, eogStageReported)
			e.ensureFixedDiscs(p)
		}
	case "phew ive got that machine working now what do i need to do now":
		e.setBit(p, eogBitSpokeAfter)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(eogVarbitQuest, e.nativeProgress(stage, p))
		}
	}
}

func (e *eyesOfGlouphrie) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != eogStartHook || !eogBrimstailIDs[event.NPCID] {
		return
	}
	p := event.Player
	if e.quest.GetStage(p) != 0 {
		return
	}
	if !e.meetsStartRequirements(p) {
		e.notifyStartRequirements(p)
		return
	}
	e.quest.SetStage(p, eogStageStarted)
}

func (e *eyesOfGlouphrie) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case eogContinueMarkers[event.StepID]:
		event.Handled = true
	case event.StepID == "23cJOm": // Hazelmere gives the violet pentagon
		event.Handled = true
		if eogGrantItem(p, eogVioletPent, 1) && e.quest.GetStage(p) == eogStageSent {
			e.quest.SetStage(p, eogStageMetHazel)
		}
	case event.StepID == "9SVXs_": // Brimstail gives the red square and yellow triangle
		event.Handled = true
		e.ensureFixedDiscs(p)
	case event.StepID == "zghUpW": // Brimstail gives three random discs
		event.Handled = true
		e.ensureExtraDiscs(p)
	case event.StepID == "GVEki3": // post-quest Brimstail hands back the crystal seed
		event.Handled = true
		eogGrantItem(p, eogCrystalSeed, 1)
	case event.StepID == "eSgfmS": // final "Congratulations" message from King Narnode
		event.Handled = true
		event.End = true
		if e.quest.GetStage(p) >= eogStageSpiesDead && !e.quest.IsComplete(p) {
			e.quest.Complete(p, CompleteOptions{})
		}
	}
}

// Fill the wiki's "[player name]" blank in Brimstail's and
// Hazelmere's lines.
func (e *eyesOfGlouphrie) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !eogBrimstailIDs[event.NPCID] && !eogHazelmereIDs[event.NPCID] {
		return
	}
	if !strings.Contains(strings.ToLower(event.Text), "[player name]") {
		return
	}
	// Case-insensitive replace, as upstream's /gi regex.
	lower := strings.ToLower(event.Text)
	name := event.Player.GetDisplayName()
	var out strings.Builder
	for {
		idx := strings.Index(lower, "[player name]")
		if idx < 0 {
			out.WriteString(event.Text)
			break
		}
		out.WriteString(event.Text[:idx])
		out.WriteString(name)
		event.Text = event.Text[idx+len("[player name]"):]
		lower = lower[idx+len("[player name]"):]
	}
	event.Text = out.String()
}

// ---- objects ----

func (e *eyesOfGlouphrie) ensureQuestObjects() {
	if e.objectsDone {
		return
	}
	e.objectsDone = true
	manager := e.api.GetObjectManager()
	if manager == nil {
		return
	}
	// Machine and exchanger tiles: the cave map carries only
	// the platform and pipe.
	for _, placed := range []struct {
		id, x, y int
	}{
		{eogMachineBroken, 2390, 9824},
		{eogMachineLocked, 2390, 9825},
		{eogMachineFixed, 2391, 9825},
		{eogExchanger, 2391, 9824},
	} {
		manager.Register(game.NewGameObject(placed.id,
			game.Location{X: placed.x, Y: placed.y, Z: 0}, 10, 0, nil), true)
	}
}

func eogInCave(loc game.Location) bool {
	return loc.X >= eogCaveBox[0] && loc.X <= eogCaveBox[1] &&
		loc.Y >= eogCaveBox[2] && loc.Y <= eogCaveBox[3]
}

func (e *eyesOfGlouphrie) repairMachine(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogMachineBroken {
		return false
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	switch {
	case stage < eogStageSabotaged:
		p.SendMessage("The machine doesn't look like it needs repairing.")
	case stage >= eogStageRepaired:
		p.SendMessage("Oaknock's machine looks like it has already been repaired.")
	case p.Skills().MaxLevel(game.SkillConstruction) < eogConstructionReq:
		p.SendMessage("You need a Construction level of 5 to repair this machine.")
	case !eogHasRepairItems(p):
		first := stage < eogStageInspected
		if first {
			e.quest.SetStage(p, eogStageInspected)
		}
		variant := eogInspectAgain
		if first {
			variant = eogInspectBroken
		}
		e.playVariant(p, eogBrimstailSpawn, variant)
	default:
		p81Delete(p, eogOakLogs, 1)
		p81Delete(p, eogMapleLogs, 1)
		p81Delete(p, eogMagicGlue, 1)
		e.quest.SetStage(p, eogStageRepaired)
		e.playVariant(p, eogBrimstailSpawn, eogRepairing)
	}
	return true
}

func (e *eyesOfGlouphrie) unlockMachine(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogMachineLocked {
		return false
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	switch {
	case stage < eogStageRepaired:
		e.playVariant(p, eogBrimstailSpawn, eogNotOperational)
	case stage >= eogStageUnlocked:
		e.playVariant(p, eogBrimstailSpawn, eogAlreadyWorking)
	default:
		e.openMachinePanel(p, eogLockInterface)
	}
	return true
}

func (e *eyesOfGlouphrie) operateMachine(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogMachineFixed {
		return false
	}
	p := event.Player
	stage := e.quest.GetStage(p)
	switch {
	case stage < eogStageUnlocked:
		e.playVariant(p, eogBrimstailSpawn, eogNotOperational)
	case stage >= eogStageOperation:
		e.playVariant(p, eogBrimstailSpawn, eogAlreadyWorking)
	default:
		e.openMachinePanel(p, eogMachInterface)
	}
	return true
}

func (e *eyesOfGlouphrie) useExchanger(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogExchanger {
		return false
	}
	e.playVariant(event.Player, eogBrimstailSpawn, eogExchangerEmpty)
	return true
}

func (e *eyesOfGlouphrie) inspectBowl(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogSingingBowl {
		return false
	}
	p := event.Player
	e.setBit(p, eogBitBowlSeen)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(eogVarbitBowlSeen, 1)
	}
	p.SendMessage("You look into the singing bowl. A faint crystal hum fills the air.")
	return true
}

func (e *eyesOfGlouphrie) routeBowlInspect(event *plugins.ObjectRouteEvent) {
	if event.ObjectID != eogSingingBowl || event.ClickType != 1 || event.Object == nil {
		return
	}
	at := event.Player.Location()
	bowl := event.Object.Location()
	if at.Z != bowl.Z {
		return
	}
	distance := max(absInt(at.X-bowl.X), absInt(at.Y-bowl.Y))
	if distance <= eogBowlRange {
		dest := at
		event.Destination = &dest
	} else {
		dest := eogBowlRim
		event.Destination = &dest
	}
}

func (e *eyesOfGlouphrie) singCrystal(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogSingingBowl {
		return false
	}
	p := event.Player
	switch {
	case p81Has(p, eogCrystalSaw, 1):
		p.SendMessage("The bowl hums back at the crystal saw.")
	case !p81Has(p, eogCrystalSeed, 1):
		p.SendMessage("You have nothing to sing into the bowl.")
	default:
		p81Delete(p, eogCrystalSeed, 1)
		p81Give(p, eogCrystalSaw, 1)
		p.SendMessage("You sing to the crystal seed and it forms into a crystal saw.")
		e.api.EmitCustomEvent("crystal-saw:made", map[string]any{"player": p})
	}
	return true
}

func (e *eyesOfGlouphrie) inspectPanel(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != eogMachinePanel || !eogInCave(event.Location) {
		return false
	}
	p := event.Player
	e.setBit(p, eogBitPanelSeen)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(eogVarbitMachSeen, 1)
	}
	e.playVariant(p, eogBrimstailSpawn, eogPanelVariant)
	return true
}

// ---- items / panel ----

func eogLiveDisc(p *game.Player, ref *eogDiscRef) bool {
	if ref == nil || ref.slot < 0 || ref.slot >= 28 {
		return false
	}
	item := p.Inventory().ItemAt(ref.slot)
	_, isDisc := eogDiscValueByItem[ref.id]
	return item.ID() == ref.id && item.Amount() > 0 && isDisc
}

func (e *eyesOfGlouphrie) renderPanel(p *game.Player, state *eogPanelState) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	slots := make([]protocol.ItemSlot, 28)
	for i, item := range p.Inventory().Items() {
		if i >= 28 {
			break
		}
		if item.ID() >= 0 {
			slots[i] = protocol.ItemSlot{Slot: i, ItemID: item.ID(), Quantity: item.Amount()}
		}
	}
	sender.SendInventory(eogDiscInventory, 28, slots)
	// sendConfig upstream is the varp send.
	selectedID := -1
	if eogLiveDisc(p, state.selected) {
		selectedID = state.selected.id
	}
	sender.SendVarp(856, selectedID)
	sender.SendVarbit(2510, eogUnlockValue)
	for i, value := range eogOperateValues {
		sender.SendVarbit(2511+i, value)
	}
	lockID := -1
	if state.lock != nil {
		lockID = state.lock.id
	}
	sender.SendVarp(849, lockID)
	var discs [6]*eogDiscRef
	// Upstream reads fixed positions: group0[0], group1[0..1],
	// group2[0..2]; a short group reads empty there.
	positions := [][2]int{{0, 0}, {1, 0}, {1, 1}, {2, 0}, {2, 1}, {2, 2}}
	for i, pos := range positions {
		if pos[1] < len(state.groups[pos[0]]) {
			ref := state.groups[pos[0]][pos[1]]
			discs[i] = &ref
		}
	}
	for i, ref := range discs {
		id := -1
		if ref != nil {
			id = ref.id
		}
		sender.SendVarp(850+i, id)
	}
	lockValue := 0
	if state.lock != nil {
		lockValue = eogDiscValueByItem[state.lock.id]
	}
	sender.SendVarbit(2539, lockValue)
	for i, group := range state.groups {
		total := 0
		for _, ref := range group {
			total += eogDiscValueByItem[ref.id]
		}
		sender.SendVarbit(2540+i, total)
	}
}

func (e *eyesOfGlouphrie) openMachinePanel(p *game.Player, group int) {
	state := &eogPanelState{group: group}
	e.puzzle[p] = state
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(group)
	sender.SendSubInterface(eogSideModalUID, eogDiscSideIface, 3)
	e.renderPanel(p, state)
	sender.SendClientScript(eogInventoryInit,
		game.ClientScriptInt(eogDiscSideUID), game.ClientScriptInt(eogDiscInventory),
		game.ClientScriptInt(4), game.ClientScriptInt(7), game.ClientScriptInt(0),
		game.ClientScriptInt(-1), game.ClientScriptString("Select"),
		game.ClientScriptString(""), game.ClientScriptString(""),
		game.ClientScriptString(""), game.ClientScriptString(""))
	sender.SendInterfaceFlagsRange(eogDiscSideUID, 0, 27, 2)
}

func (e *eyesOfGlouphrie) clearPanel(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.InterfaceID == eogLockInterface || event.InterfaceID == eogMachInterface ||
		event.InterfaceID == eogDiscSideIface {
		delete(e.puzzle, event.Player)
	}
}

func (e *eyesOfGlouphrie) machineButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	state := e.puzzle[p]
	if state == nil || p.GetInterfaceId() != state.group || event.Action != 1 {
		return false
	}
	stage := e.quest.GetStage(p)
	if (state.group == eogLockInterface && (stage < eogStageRepaired || stage >= eogStageUnlocked)) ||
		(state.group == eogMachInterface && stage != eogStageUnlocked) {
		delete(e.puzzle, p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		return true
	}
	group, child := event.ButtonID>>16, event.ButtonID&0xffff
	if event.ButtonID == eogDiscSideUID {
		selected := &eogDiscRef{slot: event.Slot, id: event.ItemID}
		if !eogLiveDisc(p, selected) {
			return true
		}
		state.selected = selected
		e.renderPanel(p, state)
		return true
	}
	if group != state.group {
		return false
	}
	switch {
	case (group == eogLockInterface && child == 13) || (group == eogMachInterface && child == 42):
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		delete(e.puzzle, p)
		return true
	case group == eogLockInterface && child == 8:
		if !eogLiveDisc(p, state.selected) {
			return true
		}
		state.lock = state.selected
		state.selected = nil
	case group == eogLockInterface && child == 12:
		if !eogLiveDisc(p, state.lock) || eogDiscValueByItem[state.lock.id] != eogUnlockValue {
			e.playVariant(p, eogBrimstailSpawn, eogWrongUnlock)
			return true
		}
		// The existing quest retains the unlocking disc; retail
		// disposition is unverified.
		delete(e.puzzle, p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		e.quest.SetStage(p, eogStageUnlocked)
		e.playVariant(p, eogBrimstailSpawn, eogUnlockedPanel)
		return true
	case group == eogMachInterface && child >= 24 && child <= 26:
		if !eogLiveDisc(p, state.selected) {
			return true
		}
		index := child - 24
		if len(state.groups[index]) >= eogOperateSlots[index] {
			return true
		}
		for _, groupRefs := range state.groups {
			for _, ref := range groupRefs {
				if ref.slot == state.selected.slot {
					return true
				}
			}
		}
		state.groups[index] = append(state.groups[index], *state.selected)
		state.selected = nil
	case group == eogMachInterface && child == 38:
		state.groups = [3][]eogDiscRef{}
		state.selected = nil
	case group == eogMachInterface && (child == 27 || child == 28 || child == 29 || child == 39):
		entries := []eogDiscRef{}
		valid := true
		for i, groupRefs := range state.groups {
			total := 0
			for _, ref := range groupRefs {
				total += eogDiscValueByItem[ref.id]
			}
			if len(groupRefs) != eogOperateSlots[i] || total != eogOperateValues[i] {
				valid = false
			}
			entries = append(entries, groupRefs...)
		}
		seen := map[int]bool{}
		for _, ref := range entries {
			refCopy := ref
			if !eogLiveDisc(p, &refCopy) || seen[ref.slot] {
				valid = false
			}
			seen[ref.slot] = true
		}
		if !valid || len(seen) != 6 {
			e.playVariant(p, eogBrimstailSpawn, eogNotOperational)
			return true
		}
		// Commit one replacement array. If setting the stage
		// fails before it advances, restore the original
		// inventory; never undo payment after activation
		// advances. Go has no throw here, so the restore runs
		// when activation did not advance the stage.
		inventory := p.Inventory()
		original := inventory.Items()
		replacement := inventory.Items()
		for _, ref := range entries {
			item := original[ref.slot]
			if item.Amount() > 1 {
				item.SetAmount(item.Amount() - 1)
				replacement[ref.slot] = item
			} else {
				replacement[ref.slot] = game.NewItem(-1, 0)
			}
		}
		inventory.SetItems(replacement)
		e.activateMachine(p)
		if e.quest.GetStage(p) < eogStageOperation {
			inventory.SetItems(original)
		}
		delete(e.puzzle, p)
		inventory.RefreshItems()
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		return true
	}
	e.renderPanel(p, state)
	return true
}

func (e *eyesOfGlouphrie) activateMachine(p *game.Player) {
	if e.quest.GetStage(p) < eogStageUnlocked {
		return
	}
	e.quest.SetStage(p, eogStageOperation)
	e.ensureSpies(p)
	e.playVariant(p, eogBrimstailSpawn, eogActivation)
}

func (e *eyesOfGlouphrie) exchangeDisc(p *game.Player, itemID int) {
	if e.quest.GetStage(p) < eogStageRepaired {
		e.playVariant(p, eogBrimstailSpawn, eogNotOperational)
		return
	}
	high, low, ok := eogSplitDisc(eogDiscValueByItem[itemID])
	if !ok {
		p.SendMessage("The exchanger can't break that disc down any further.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory slot for the exchange.")
		return
	}
	p81Delete(p, itemID, 1)
	p81Give(p, high, 1)
	p81Give(p, low, 1)
	e.playVariant(p, eogBrimstailSpawn, eogExchangeOK)
}

func (e *eyesOfGlouphrie) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if _, isDisc := eogDiscValueByItem[event.ItemID]; !isDisc {
		return
	}
	switch event.ObjectID {
	case eogMachineLocked:
		event.Handled = true
		e.unlockMachine(&plugins.ObjectInteractionEvent{Player: p, ObjectID: event.ObjectID})
	case eogMachineFixed:
		event.Handled = true
		e.operateMachine(&plugins.ObjectInteractionEvent{Player: p, ObjectID: event.ObjectID})
	case eogMachineBroken:
		event.Handled = true
		e.playVariant(p, eogBrimstailSpawn, eogNotOperational)
	case eogExchanger:
		event.Handled = true
		e.exchangeDisc(p, event.ItemID)
	}
}

func (e *eyesOfGlouphrie) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case ids[eogMudRune] && ids[eogPestleMortar]:
		event.Handled = true
		// A rune taken from a larger stack frees no slot, and
		// adds drops what has no room.
		inventory := p.Inventory()
		if inventory.GetAddableAmount(game.NewItem(eogGroundMud, 1)) < 1 &&
			inventory.GetAmount(eogMudRune) > 1 {
			inventory.Full()
			return
		}
		p81Delete(p, eogMudRune, 1)
		p81Give(p, eogGroundMud, 1)
	case ids[eogGroundMud] && ids[eogBucketSap]:
		event.Handled = true
		p81Delete(p, eogGroundMud, 1)
		p81Delete(p, eogBucketSap, 1)
		p81Give(p, eogMagicGlue, 1)
		e.playVariant(p, eogBrimstailSpawn, eogMakeGlue)
	}
}

// ---- spies ----

func (e *eyesOfGlouphrie) ensureSpies(p *game.Player) {
	entries := e.spies[p]
	for index, spot := range eogSpySpawns {
		if e.hasBit(p, eogSpyBit(index)) {
			continue
		}
		present := false
		for _, entry := range entries {
			if entry.index == index {
				present = true
			}
		}
		if present {
			continue
		}
		if npc := p81SpawnOwner(e.api, spot.id, spot.loc, p); npc != nil {
			entries = append(entries, eogSpy{index: index, npc: npc})
		}
	}
	e.spies[p] = entries
}

func (e *eyesOfGlouphrie) despawnSpies(p *game.Player) {
	for _, entry := range e.spies[p] {
		e.api.RemoveNpc(entry.npc)
	}
	delete(e.spies, p)
}

func (e *eyesOfGlouphrie) handleNpcDeath(event *plugins.NpcDeathEvent) {
	var owner *game.Player
	if event.Killer != nil {
		for _, entry := range e.spies[event.Killer] {
			if entry.npc == event.NPC {
				owner = event.Killer
			}
		}
	}
	if owner == nil && event.NPC != nil && event.NPC.Owner() != nil {
		owner = event.NPC.Owner()
	}
	if owner == nil {
		return
	}
	entries := e.spies[owner]
	position := -1
	for i, entry := range entries {
		if entry.npc == event.NPC {
			position = i
		}
	}
	if position < 0 {
		return
	}
	index := entries[position].index
	e.spies[owner] = append(entries[:position], entries[position+1:]...)
	if e.hasBit(owner, eogSpyBit(index)) {
		return
	}
	e.setBit(owner, eogSpyBit(index))
	count := e.killCount(owner)
	if count >= len(eogSpySpawns) {
		if e.quest.GetStage(owner) >= eogStageOperation && !e.quest.IsComplete(owner) {
			e.quest.SetStage(owner, eogStageSpiesDead)
			e.playVariant(owner, eogBrimstailSpawn, eogAllSpiesDead)
		}
		return
	}
	owner.SendMessage("I've killed " + itoa(count) +
		" spying creatures so far, maybe there are more to find...")
}

// ---- lifecycle ----

func (e *eyesOfGlouphrie) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	e.ensureQuestObjects()
	e.rt.refreshQuestList(p, false)
	if sender := p81SenderOf(p); sender != nil {
		bowl, panel := 0, 0
		if e.hasBit(p, eogBitBowlSeen) {
			bowl = 1
		}
		if e.hasBit(p, eogBitPanelSeen) {
			panel = 1
		}
		sender.SendVarbit(eogVarbitBowlSeen, bowl)
		sender.SendVarbit(eogVarbitMachSeen, panel)
	}
	if e.quest.GetStage(p) >= eogStageOperation && !e.quest.IsComplete(p) {
		e.ensureSpies(p)
	}
}

func (e *eyesOfGlouphrie) handleLogout(event *plugins.PlayerLogoutEvent) {
	delete(e.puzzle, event.Player)
	e.despawnSpies(event.Player)
}

// nativeProgress: Quest Helper's eyeglo_quest phases; cache DB
// completes at 60. Activation (36) and Brimstail's follow-up
// (40) share one durable stage plus its saved flag.
func (e *eyesOfGlouphrie) nativeProgress(stage int, p *game.Player) int {
	if stage == eogStageOperation && p != nil && e.hasBit(p, eogBitSpokeAfter) {
		return 40
	}
	phases := []int{0, 1, 5, 15, 20, 20, 20, 25, 27, 35, 36, 50, 60}
	if stage < 0 {
		stage = 0
	}
	if stage > eogStageComplete {
		stage = eogStageComplete
	}
	return phases[stage]
}

func registerEyesOfGlouphrie(rt *runtime, api *plugins.Api) *eyesOfGlouphrie {
	e := &eyesOfGlouphrie{
		rt: rt, api: api,
		spies:           map[*game.Player][]eogSpy{},
		puzzle:          map[*game.Player]*eogPanelState{},
		normaliseRegexp: regexp.MustCompile(`[^a-z0-9]+`),
	}
	e.quest = rt.registerQuest(api, QuestDef{
		Key:       "the_eyes_of_glouphrie",
		Name:      eogPage,
		VarpID:    eogVarp,
		HasVarp:   true,
		VarbitID:  eogVarbitQuest,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			return e.nativeProgress(stage, p)
		},
		StartedValue:    intPtr(eogStageStarted),
		CompletionValue: intPtr(eogStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: 12000, Label: "Magic"},
			{SkillID: game.SkillWoodcutting, Amount: 2500, Label: "Woodcutting"},
			{SkillID: game.SkillRunecrafting, Amount: 6000, Label: "Runecraft"},
			{SkillID: game.SkillConstruction, Amount: 250, Label: "Construction"},
		},
		RewardItemID:    intPtr(eogCrystalSeed),
		RewardItemLabel: "Crystal saw seed",
		BuildJournal:    e.buildJournal,
		OnReward:        e.grantReward,
	})
	api.PersistAttribute(eogBitsAttr)

	api.OnNpcInteraction("Brimstail", map[string]plugins.NpcInteractionHandler{
		"Talk-to": e.talkToBrimstail,
	})
	api.OnNpcInteraction("King Narnode Shareen", map[string]plugins.NpcInteractionHandler{
		"Talk-to": e.talkToNarnode,
	})
	api.OnNpcDialogueVariant(e.selectHazelmereVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", e.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:hook", e.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", e.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", e.handleAction)
	api.OnObjectInteractionNamed("Oaknock's Machine", map[string]plugins.ObjectInteractionHandler{
		"Repair": e.repairMachine, "Unlock": e.unlockMachine, "Operate": e.operateMachine,
	})
	api.OnObjectInteractionNamed("Oaknock's exchanger", map[string]plugins.ObjectInteractionHandler{
		"Use": e.useExchanger,
	})
	api.OnObjectInteractionNamed("Singing bowl", map[string]plugins.ObjectInteractionHandler{
		"Inspect": e.inspectBowl, "Sing-crystal": e.singCrystal,
	})
	api.OnObjectRoute(e.routeBowlInspect)
	api.OnObjectInteractionNamed("Machine panel", map[string]plugins.ObjectInteractionHandler{
		"Inspect": e.inspectPanel,
	})
	noted := false
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnInterfaceActionButton(eogPanelButtons, e.machineButton)
	api.OnCustomEvent("interface:closed", e.clearPanel)
	api.OnItemOnItem(e.handleItemOnItem, nil)
	api.OnNpcDeath(e.handleNpcDeath)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { e.ensureQuestObjects() })
	api.OnPlayerLogin(e.handleLogin)
	api.OnPlayerLogout(e.handleLogout)
	return e
}
