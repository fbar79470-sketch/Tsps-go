package quests

import (
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Monkey Madness I (MonkeyMadnessI.Quest.js 2,060 lines +
// Greegrees.MonkeyMadnessI.js 168 + Puzzle.MonkeyMadnessI.js
// 86). Words come from the "Monkey Madness I" transcript
// page plus post-quest character pages; this file supplies
// the variant selector for every quest NPC, the prose-
// condition answers, the chapter machines, and (in
// monkeymadness_world.go) the jail, objects, climbs,
// greegree exchanges and sliding puzzle.
//
// Saved stages (varp 365 mm_main): 1 started/seal, 2 spoke
// Caranock, 3 orders received, 4 orders delivered Daero,
// 5 reinitialised, 6 Crash Island, 7 Ape Atoll chapter 2,
// 8 greegree made chapters 3-4, 9 complete, 10 Daero
// training claimed. The wire value follows the live scale:
// 3-6 send 2, 7 sends 3, 8 sends 4 (5 monkey delivered,
// 6 demon killed). mm_gnomes varbits 121-127 track the
// helpers.
//
// Gaps preserved from upstream: monkey NPCs are not made
// aggressive; no guard patrol (jail door pick-lock only);
// the Monkey's Aunt catch and item-on-child variant are
// not simulated, child waits are a 30 s timer; teleports
// use fixed tiles, the squad does not fight, no cutscenes;
// teleporting losing the zoo monkey is not enforced; the
// puzzle scramble is not recorded live.

const (
	mmPage = "Monkey Madness I"
	mmVarp = 365

	mmStageStarted       = 1
	mmStageShipyard      = 2
	mmStageOrders        = 3
	mmStageDaero         = 4
	mmStageReinitialised = 5
	mmStageCrashIsland   = 6
	mmStageAtoll         = 7
	mmStageChapters      = 8
	mmStageComplete      = 9
	mmStageTraining      = 10

	mmVarbitNarnode   = 121
	mmVarbitCaranock  = 122
	mmVarbitDaero     = 123
	mmVarbitWaydar    = 124
	mmVarbitLumdo     = 125
	mmVarbitGarkor    = 126
	mmVarbitZooknock  = 127
	mmStartHook       = "quest:monkey-madness-i:start"
	mmGloughPrice     = 200000
	mmChildWaitMs     = 30000
	mmBananasForChild = 5
	mmMinderRange     = 3
	mmKnockedOut      = "You have been hit by poisoned arrows and knocked out!"

	// Items.
	spareControlsItemID    = 4002
	gnomeRoyalSealItemID   = 4004
	narnodesOrdersItemID   = 4005
	monkeyDenturesItemID   = 4006
	enchantedBarItemID     = 4007
	mamuletMouldItemID     = 4020
	mspeakAmuletItemID     = 4021
	mspeakUnstrungItemID   = 4022
	monkeyTalismanItemID   = 4023
	karamjanGreegreeItemID = 4031
	monkeyItemID           = 4033
	squadSigilItemID       = 4035
	goldBarItemID          = 2357
	diamondItemID          = 1601
	stuffedMonkeyItemID    = 3169
	dragonSqShieldItemID   = 1187
)

var (
	mmHangarLanding       = game.Location{X: 2394, Y: 9889, Z: 0}
	mmStrongholdLanding   = game.Location{X: 2395, Y: 3500, Z: 0}
	mmCrashLanding        = game.Location{X: 2892, Y: 2725, Z: 0}
	mmAtollLanding        = game.Location{X: 2803, Y: 2707, Z: 0}
	mmJailCell            = game.Location{X: 2772, Y: 2795, Z: 0}
	mmJailExit            = game.Location{X: 2779, Y: 2802, Z: 0}
	mmThroneRoom          = game.Location{X: 2800, Y: 2762, Z: 0}
	mmMouldRoomLanding    = game.Location{X: 2765, Y: 9165, Z: 0}
	mmDentureHouse        = game.Location{X: 2770, Y: 2767, Z: 0}
	mmTempleDungeon       = game.Location{X: 2808, Y: 9200, Z: 0}
	mmTempleSurface       = game.Location{X: 2807, Y: 2784, Z: 0}
	mmAtollSurface        = game.Location{X: 2805, Y: 2786, Z: 0}
	mmArenaPlayer         = game.Location{X: 2713, Y: 9174, Z: 1}
	mmArenaDemon          = game.Location{X: 2713, Y: 9168, Z: 1}
	mmArenaGarkor         = game.Location{X: 2711, Y: 9175, Z: 1}
	mmArenaZooknock       = game.Location{X: 2715, Y: 9175, Z: 1}
	mmZooPen              = game.Location{X: 2602, Y: 3280, Z: 0}
	mmZooOutside          = game.Location{X: 2596, Y: 3276, Z: 0}
	mmWatchtowerLanding   = game.Location{X: 2730, Y: 2766, Z: 0}
	mmBridgeTopLanding    = game.Location{X: 2803, Y: 2733, Z: 2}
	mmBridgeBottomLanding = game.Location{X: 2803, Y: 2735, Z: 0}
	mmBridgeJumpLanding   = game.Location{X: 2806, Y: 2724, Z: 0}
	mmHangarExit          = game.Location{X: 2393, Y: 3466, Z: 0}
	mmBambooSouth         = game.Location{X: 2720, Y: 2765, Z: 0}
	mmBambooNorth         = game.Location{X: 2720, Y: 2767, Z: 0}

	mmZooZone    = plugins.Zone{MinX: 2594, MaxX: 2612, MinY: 3272, MaxY: 3286}
	mmDemonRoom  = struct{ minX, maxX, minY, maxY int }{2671, 2749, 9151, 9214}
	mmWestValley = plugins.Zone{
		MinX: 2687, MaxX: 2737, MinY: 2738, MaxY: 2766, Levels: []int{0},
	}
	mmHangarZones = []struct{ minX, maxX, minY, maxY int }{
		{2380, 2406, 9869, 9913},
		{2635, 2662, 4492, 4533},
	}
	mmJailCountLines = map[int]string{
		10: "rpSCo_", 15: "2JIjG3", 20: "KVGnoh", 50: "k9jVap", 100: "YoHOAf",
	}
)

func mmIDSet(ids ...int) map[int]bool {
	set := make(map[int]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

var (
	mmForemanIDs    = mmIDSet(1429)
	mmWorkerIDs     = mmIDSet(1430, 3904, 3905, 5457, 5729)
	mmCaranockIDs   = mmIDSet(1460)
	mmDaeroIDs      = mmIDSet(1444, 1445)
	mmWaydarIDs     = mmIDSet(1446, 6675)
	mmLumdoIDs      = mmIDSet(1453, 1454)
	mmGarkorIDs     = mmIDSet(1434, 7111, 7158, 7159)
	mmLumoIDs       = mmIDSet(1435, 7112, 7160, 7161)
	mmZooknockIDs   = mmIDSet(1442, 7113, 7170, 7171)
	mmKaramIDs      = mmIDSet(1439, 7172, 7173, 7174)
	mmKrukIDs       = mmIDSet(5257, 6804, 7099)
	mmElderGuardIDs = mmIDSet(5277, 5278)
	mmChildIDs      = mmIDSet(5268)
	mmMinderIDs     = mmIDSet(5235)
	mmZooMonkeyIDs  = mmIDSet(5279, 5280)
	mmWaymottinIDs  = mmIDSet(1441, 7168, 7169)
	mmBonzaraIDs    = mmIDSet(5284)
)

const (
	mmAwowogeiObject   = 4771
	mmAwowogeiChathead = 5264
	mmAwowogeiMM2Head  = 6812
	mmJungleDemonNPC   = 1443
	mmCrateChathead    = 1444
	mmDungeonChathead  = 1442
	mmGarkorChathead   = 1434
)

// Persisted attribute keys (upstream spellings).
const (
	mmDeclinedAttr        = "quest.monkey_madness_i.declined"
	mmForemanMetAttr      = "quest.monkey_madness_i.foreman-met"
	mmDaeroStateAttr      = "quest.monkey_madness_i.mm-daero"
	mmWaydarStateAttr     = "quest.monkey_madness_i.mm-waydar"
	mmLumdoStateAttr      = "quest.monkey_madness_i.mm-lumdo"
	mmHangarIntroAttr     = "quest.monkey_madness_i.hangar-intro"
	mmPostPuzzleAttr      = "quest.monkey_madness_i.post-puzzle-talk"
	mmWaydarCrashAttr     = "quest.monkey_madness_i.waydar-crash"
	mmLumdoTalksAttr      = "quest.monkey_madness_i.lumdo-talks"
	mmJailStateAttr       = "quest.monkey_madness_i.jail"
	mmJailCountAttr       = "quest.monkey_madness_i.jail-count"
	mmGarkorMetAttr       = "quest.monkey_madness_i.garkor-met"
	mmGarkorAskedAttr     = "quest.monkey_madness_i.garkor-asked"
	mmGarkorDisguisedAttr = "quest.monkey_madness_i.garkor-disguised"
	mmChapter4SeenAttr    = "quest.monkey_madness_i.chapter4-seen"
	mmSigilGivenAttr      = "quest.monkey_madness_i.sigil-given"
	mmSigilUsedAttr       = "quest.monkey_madness_i.sigil-used"
	mmDemonKilledAttr     = "quest.monkey_madness_i.demon-killed"
	mmZooknockMetAttr     = "quest.monkey_madness_i.zooknock-met"
	mmNarnodeHelperAttr   = "monkey-madness-i:narnode-progress"
	mmCaranockHelperAttr  = "monkey-madness-i:caranock-progress"
	mmGarkorHelperAttr    = "monkey-madness-i:garkor-progress"
	mmZooknockHelperAttr  = "monkey-madness-i:zooknock-progress"
	mmMouldGivenAttr      = "quest.monkey_madness_i.mould-given"
	mmDenturesGivenAttr   = "quest.monkey_madness_i.dentures-given"
	mmBarGivenAttr        = "quest.monkey_madness_i.bar-given"
	mmTalismanGivenAttr   = "quest.monkey_madness_i.talisman-given"
	mmRemainsGivenAttr    = "quest.monkey_madness_i.remains-given"
	mmChildTalksAttr      = "quest.monkey_madness_i.child-talks"
	mmChildUncleAttr      = "quest.monkey_madness_i.child-uncle"
	mmChildWantedAttr     = "quest.monkey_madness_i.child-wanted"
	mmChildBananasAtAttr  = "quest.monkey_madness_i.child-bananas-at"
	mmChildToyAttr        = "quest.monkey_madness_i.child-toy"
	mmChildToyLostAtAttr  = "quest.monkey_madness_i.child-toy-lost-at"
	mmLumoTalksAttr       = "quest.monkey_madness_i.lumo-talks"
	mmMonkeyCapturedAttr  = "quest.monkey_madness_i.monkey-captured"
	mmAwowogeiMetAttr     = "quest.monkey_madness_i.awowogei-met"
	mmMonkeyDeliveredAttr = "quest.monkey_madness_i.monkey-delivered"
	mmTrainingClaimedAttr = "quest.monkey_madness_i.training-claimed"
	mmExchangeAttr        = "monkey-madness-i:greegree-exchange"
)

var mmPersistedAttrs = []string{
	mmDeclinedAttr, mmForemanMetAttr, mmDaeroStateAttr,
	mmWaydarStateAttr, mmLumdoStateAttr, mmHangarIntroAttr,
	mmPostPuzzleAttr, mmWaydarCrashAttr, mmLumdoTalksAttr,
	mmJailStateAttr, mmGarkorMetAttr, mmGarkorAskedAttr,
	mmGarkorDisguisedAttr, mmChapter4SeenAttr, mmSigilGivenAttr,
	mmSigilUsedAttr, mmDemonKilledAttr, mmZooknockMetAttr,
	mmMouldGivenAttr, mmDenturesGivenAttr, mmBarGivenAttr,
	mmTalismanGivenAttr, mmRemainsGivenAttr,
	mmChildTalksAttr, mmChildUncleAttr, mmChildWantedAttr,
	mmChildBananasAtAttr, mmChildToyAttr, mmChildToyLostAtAttr,
	mmLumoTalksAttr, mmMonkeyCapturedAttr, mmAwowogeiMetAttr,
	mmMonkeyDeliveredAttr, mmTrainingClaimedAttr,
}

// monkeyMadness is the quest content state.
type monkeyMadness struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	arena  map[*game.Player][]*game.NPC
	puzzle *mmPuzzle
	nowMs  func() int64
}

func (m *monkeyMadness) stage(p *game.Player) int { return m.quest.GetStage(p) }

func (m *monkeyMadness) setStage(p *game.Player, value int) {
	if m.stage(p) != value {
		m.quest.SetStage(p, value)
	}
}

func (m *monkeyMadness) wireStage(stage int, p *game.Player) int {
	switch {
	case stage <= mmStageShipyard || stage >= mmStageComplete:
		return stage
	case stage < mmStageAtoll:
		return 2
	case stage == mmStageAtoll:
		return 3
	case p81Flag(p, mmDemonKilledAttr):
		return 6
	case p81Flag(p, mmMonkeyDeliveredAttr):
		return 5
	default:
		return 4
	}
}

func (m *monkeyMadness) sendWireStage(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(mmVarp, m.quest.VarpValue(m.stage(p), p))
	}
}

func (m *monkeyMadness) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	m.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

func (m *monkeyMadness) otherQuestStage(p *game.Player, key string) int {
	request := &game.QuestStageRequest{Player: p, Key: key}
	m.api.EmitCustomEvent("quest:get-stage", request)
	if request.Answered {
		return request.Stage
	}
	return 0
}

func mmMonkeyForm(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().GetWeapon().ID() == karamjanGreegreeItemID
}

func mmHasSpeakAmulet(p *game.Player) bool {
	if p81Has(p, mspeakAmuletItemID, 1) {
		return true
	}
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.AmuletSlot).ID() == mspeakAmuletItemID
}

func mmInZone(loc game.Location, minX, maxX, minY, maxY int) bool {
	return loc.X >= minX && loc.X <= maxX && loc.Y >= minY && loc.Y <= maxY
}

func mmInHangar(p *game.Player) bool {
	loc := p.Location()
	if loc.Z != 0 {
		return false
	}
	for _, zone := range mmHangarZones {
		if mmInZone(loc, zone.minX, zone.maxX, zone.minY, zone.maxY) {
			return true
		}
	}
	return false
}

func (m *monkeyMadness) inArena(p *game.Player) bool {
	if _, ok := m.arena[p]; !ok {
		return false
	}
	loc := p.Location()
	return (loc.Z == 0 || loc.Z == 1) &&
		mmInZone(loc, mmDemonRoom.minX, mmDemonRoom.maxX, mmDemonRoom.minY, mmDemonRoom.maxY)
}

func mmOnCrashIsland(p *game.Player) bool { return p.Location().X >= 2850 }

func (m *monkeyMadness) setHelper(p *game.Player, attr string, varbit, value int) {
	p.SetAttribute(attr, value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

func (m *monkeyMadness) daeroState(p *game.Player) int { return p81Attr(p, mmDaeroStateAttr) }
func (m *monkeyMadness) setDaeroState(p *game.Player, v int) {
	m.setHelper(p, mmDaeroStateAttr, mmVarbitDaero, v)
}
func (m *monkeyMadness) waydarState(p *game.Player) int { return p81Attr(p, mmWaydarStateAttr) }
func (m *monkeyMadness) setWaydarState(p *game.Player, v int) {
	m.setHelper(p, mmWaydarStateAttr, mmVarbitWaydar, v)
}
func (m *monkeyMadness) lumdoState(p *game.Player) int { return p81Attr(p, mmLumdoStateAttr) }
func (m *monkeyMadness) setLumdoState(p *game.Player, v int) {
	m.setHelper(p, mmLumdoStateAttr, mmVarbitLumdo, v)
}

func (m *monkeyMadness) syncGnomeVarps(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(mmVarbitNarnode, p81Attr(p, mmNarnodeHelperAttr))
	sender.SendVarbit(mmVarbitCaranock, p81Attr(p, mmCaranockHelperAttr))
	sender.SendVarbit(mmVarbitDaero, m.daeroState(p))
	sender.SendVarbit(mmVarbitWaydar, m.waydarState(p))
	sender.SendVarbit(mmVarbitLumdo, m.lumdoState(p))
	sender.SendVarbit(mmVarbitGarkor, p81Attr(p, mmGarkorHelperAttr))
	sender.SendVarbit(mmVarbitZooknock, p81Attr(p, mmZooknockHelperAttr))
}

func (m *monkeyMadness) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= mmStageComplete:
		lines := []string{
			"<str>King Narnode Shareen sent me to find the missing 10th squad of the Royal Guard.</str>",
			"<str>I tracked them to Ape Atoll, where Zooknock's magic let me pass as a Karamjan monkey.</str>",
			"<str>I won King Awowogei's trust and joined the 10th squad to defeat the Jungle Demon.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
		if stage >= mmStageTraining {
			lines = append(lines, "", "<str>I completed the Royal Guard training programme with Daero.</str>")
		} else {
			lines = append(lines, "", "I can train with <col=800000>Daero</col> in the Grand Tree as a member of the 10th squad.")
		}
		return lines
	case stage >= mmStageChapters:
		lines := []string{"<str>I was disguised as a monkey and met the 10th squad on Ape Atoll.</str>"}
		if p81Flag(p, mmMonkeyDeliveredAttr) {
			lines = append(lines, "<str>I rescued a monkey from Ardougne Zoo and won Awowogei's trust.</str>")
		} else {
			lines = append(lines, "I must win <col=800000>King Awowogei's</col> trust by bringing him a monkey from Ardougne Zoo.")
		}
		switch {
		case p81Flag(p, mmDemonKilledAttr):
			lines = append(lines,
				"<str>We defeated the Jungle Demon in the underground banana plantation.</str>", "",
				"I should report back to <col=800000>King Narnode</col> in the Grand Tree.")
		case p81Flag(p, mmSigilGivenAttr):
			lines = append(lines, "I have the 10th squad sigil: wearing it will summon me to the final battle.")
		default:
			lines = append(lines, "I should speak to <col=800000>Sergeant Garkor</col> outside the Marim temple.")
		}
		return lines
	case stage >= mmStageAtoll:
		lines := []string{"<str>I landed on Ape Atoll and was thrown into the monkeys' jail.</str>"}
		switch {
		case p81Has(p, karamjanGreegreeItemID, 1):
			lines = append(lines, "<str>Zooknock turned my monkey talisman into a greegree.</str>")
		case p81Has(p, monkeyTalismanItemID, 1):
			lines = append(lines, "I have the monkey talisman; <col=800000>Zooknock</col> can make it into a greegree.")
		case p81Has(p, mspeakUnstrungItemID, 1) || p81Has(p, enchantedBarItemID, 1):
			lines = append(lines, "I should take the enchanted bar to the <col=800000>wall of flame</col> in the temple dungeon.")
		case mmHasSpeakAmulet(p):
			lines = append(lines, "I can now understand the monkeys. I need a monkey talisman from the monkey child.")
		default:
			lines = append(lines, "I must gather a gold bar, monkey dentures and an m'amulet mould for <col=800000>Zooknock</col>.")
		}
		if p81Attr(p, mmJailStateAttr) == 1 {
			lines = append(lines, "", "I am locked in a cell; the door lock can be picked.")
		}
		return lines
	case stage >= mmStageCrashIsland:
		return []string{
			"<str>Daero sent me to the underground military glider hangar.</str>",
			"<str>I broke Glough's reinitialisation code and flew south with Waydar.</str>",
			"",
			"We crashed-landed on <col=800000>Crash Island</col>. I must reach the island to the west.",
		}
	case stage >= mmStageReinitialised:
		return []string{
			"<str>Daero sent me to the underground military glider hangar.</str>",
			"<str>Glough's reinitialisation code has been entered.</str>",
			"",
			"I should speak to <col=800000>Waydar</col> to fly south.",
		}
	case stage >= mmStageDaero:
		return []string{
			"<str>I investigated the shipyard and reported back to King Narnode.</str>",
			"<str>I delivered the King's orders to Daero at the Grand Tree.</str>",
			"",
			"In the <col=800000>underground hangar</col> I must help complete the",
			"<col=800000>reinitialisation</col> (the control panel, or Glough for 200,000 coins).",
		}
	case stage >= mmStageOrders:
		return []string{
			"<str>I investigated Glough's old shipyard for the 10th squad.</str>",
			"",
			"King Narnode gave me <col=800000>his orders</col> to deliver to",
			"<col=800000>Daero</col>, the new Head Tree Guardian on the Grand Tree.",
		}
	case stage >= mmStageShipyard:
		return []string{
			"<str>King Narnode asked me to find the missing 10th squad.</str>",
			"<str>I questioned G.L.O. Caranock at the Karamja shipyard.</str>",
			"",
			"I should report back to <col=800000>King Narnode</col> in the Grand Tree.",
		}
	case stage >= mmStageStarted:
		return []string{
			"<str>King Narnode asked me to find the missing 10th squad of the Royal Guard.</str>",
			"",
			"I should take the <col=800000>Gnome royal seal</col> to Glough's old",
			"shipyard on the eastern coast of <col=800000>Karamja</col>.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>King Narnode Shareen</col>",
			"in the <col=800000>Grand Tree</col>.",
			"",
			"I need to have completed <col=800000>The Grand Tree</col> and",
			"<col=800000>Tree Gnome Village</col>.",
		}
	}
}

// giveReward is the reward overflow path: inventory if
// room, else dropped at the player's feet.
func mmGiveReward(p *game.Player, itemID, amount int) {
	for i := 0; i < amount; i++ {
		if p.Inventory() != nil && !p.Inventory().IsFull() {
			p.Inventory().Adds(itemID, 1)
		} else {
			p81Drop(p, itemID, 1, p.Location())
		}
	}
}

func (m *monkeyMadness) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := m.stage(p)
	page := func(variant string) *plugins.NpcDialogueVariantChoice {
		if variant == "" {
			return nil
		}
		return p81Variant(mmPage, variant)
	}
	switch {
	case narnodeIDs[npcID]:
		if stage >= mmStageComplete && m.otherQuestStage(p, "monkey_madness_ii") > 0 {
			return nil
		}
		if stage >= mmStageComplete {
			return p81Variant("King Narnode Shareen", "after-monkey-madness-i")
		}
		if stage >= mmStageChapters {
			if p81Flag(p, mmDemonKilledAttr) {
				return page("chapter-4-returning-to-king-narnode")
			}
			return page("chapter-1-talking-to-king-narnode-after-starting-the-quest")
		}
		if stage >= mmStageStarted && !p81Has(p, gnomeRoyalSealItemID, 1) {
			return page("chapter-1-talking-to-king-narnode-shareen")
		}
		if stage == 0 {
			if p81Flag(p, mmDeclinedAttr) {
				return page("chapter-1-talking-to-king-narnode-again-after-previously-declining-to-help")
			}
			return page("chapter-1-talking-to-king-narnode-shareen")
		}
		if stage == mmStageShipyard {
			return page("chapter-1-returning-to-king-narnode")
		}
		return page("chapter-1-talking-to-king-narnode-after-starting-the-quest")
	case mmForemanIDs[npcID]:
		return page("chapter-1-talking-to-the-foreman")
	case mmWorkerIDs[npcID]:
		if stage == 0 {
			return nil
		}
		return page("chapter-1-trying-to-enter-the-ship-yard")
	case mmCaranockIDs[npcID]:
		if stage >= mmStageComplete {
			return p81Variant("G.L.O. Caranock", "after-monkey-madness-i")
		}
		if stage == mmStageStarted {
			return page("chapter-1-talking-to-g-l-o-caranock")
		}
		if stage >= mmStageShipyard {
			return page("chapter-1-talking-to-caranock-again")
		}
		return nil
	case mmDaeroIDs[npcID]:
		if stage >= mmStageComplete {
			return page("post-quest-daero")
		}
		if stage >= mmStageReinitialised && mmInHangar(p) {
			if !p81Flag(p, mmPostPuzzleAttr) {
				return page("chapter-1-the-underground-hangar-speaking-to-daero-in-the-underground-hangar-after-the-puzzle-is-complete")
			}
			return page("chapter-1-speaking-to-waydar-after-solving-the-puzzle-talking-to-daero-again")
		}
		if stage >= mmStageReinitialised {
			return page("chapter-1-the-underground-hangar-talking-to-daero-outside-of-the-bunker")
		}
		if stage >= mmStageDaero {
			if mmInHangar(p) {
				if !p81Flag(p, mmHangarIntroAttr) {
					p81SetFlag(p, mmHangarIntroAttr, true)
					if m.daeroState(p) < 5 {
						m.setDaeroState(p, 5)
					}
					return page("chapter-1-the-underground-hangar-speaking-to-daero-in-the-underground-hangar")
				}
				return page("chapter-1-the-underground-hangar-talking-to-daero-in-the-hangar-before-completing-the-puzzle")
			}
			return page("chapter-1-the-underground-hangar-talking-to-daero-outside-of-the-bunker")
		}
		if stage == mmStageOrders {
			return page("chapter-1-speaking-to-daero")
		}
		return nil
	case mmWaydarIDs[npcID]:
		if stage >= mmStageComplete {
			return p81Variant("Waydar", "after-monkey-madness-i")
		}
		if stage >= mmStageReinitialised {
			if mmOnCrashIsland(p) {
				if !p81Flag(p, mmWaydarCrashAttr) {
					p81SetFlag(p, mmWaydarCrashAttr, true)
					return page("chapter-1-landing-on-crash-island-speaking-to-waydar-on-crash-island")
				}
				return page("chapter-1-landing-on-crash-island-returning-to-waydar-on-crash-island")
			}
			if mmInHangar(p) {
				if p81Flag(p, mmPostPuzzleAttr) {
					return page("chapter-1-speaking-to-waydar-after-solving-the-puzzle-travelling-with-waydar")
				}
				return page("chapter-1-speaking-to-waydar-after-solving-the-puzzle")
			}
			return nil
		}
		if stage >= mmStageDaero && mmInHangar(p) {
			if p81Flag(p, mmHangarIntroAttr) {
				return page("chapter-1-the-underground-hangar-talking-to-waydar-before-completing-the-puzzle")
			}
			return page("chapter-1-the-underground-hangar-talking-to-waydar-before-daero")
		}
		return nil
	case mmLumdoIDs[npcID]:
		if stage >= mmStageComplete {
			return nil
		}
		if stage >= mmStageAtoll {
			if mmOnCrashIsland(p) {
				return page("chapter-2-talking-to-lumbo-on-crash-island")
			}
			return page("chapter-2-talking-to-lumbo-on-ape-atoll")
		}
		if stage >= mmStageCrashIsland {
			talks := p81Attr(p, mmLumdoTalksAttr)
			if m.lumdoState(p) < 3 {
				p.SetAttribute(mmLumdoTalksAttr, talks+1)
				if talks == 0 {
					return page("chapter-1-landing-on-crash-island-speaking-to-lumdo")
				}
				return page("chapter-1-landing-on-crash-island-talking-to-lumbo-again")
			}
			return page("chapter-2-talking-to-lumbo-on-crash-island")
		}
		return nil
	case mmGarkorIDs[npcID]:
		if stage >= mmStageComplete {
			return p81Variant("Garkor", "standard-dialogue-after-monkey-madness-i")
		}
		if stage < mmStageAtoll {
			return nil
		}
		if p81Flag(p, mmDemonKilledAttr) {
			return page("chapter-4-talking-to-garkor-after-killing-the-jungle-demon")
		}
		if m.inArena(p) {
			return page("chapter-4-talking-to-garkor-or-zooknock-during-the-final-battle")
		}
		if stage >= mmStageChapters {
			switch {
			case p81Flag(p, mmSigilGivenAttr):
				return page("chapter-4-talking-to-garkor-again")
			case p81Flag(p, mmChapter4SeenAttr):
				return page("chapter-4")
			case p81Flag(p, mmMonkeyDeliveredAttr):
				return page("chapter-3-returning-to-garkor")
			case p81Flag(p, mmGarkorDisguisedAttr):
				return page("chapter-3-talking-to-garkor-again-after-showing-him-a-karamjam-monkey-disguise")
			case !p81Flag(p, mmGarkorAskedAttr):
				return page("chapter-2-talking-to-garkor-again")
			case mmMonkeyForm(p):
				return page("chapter-3-talking-to-garkor-while-disguised")
			default:
				return page("chapter-3-talking-to-garkor-while-not-disguised")
			}
		}
		switch {
		case !p81Flag(p, mmGarkorMetAttr):
			return page("chapter-2-talking-to-garkor")
		case !p81Flag(p, mmGarkorAskedAttr):
			return page("chapter-2-talking-to-garkor-again")
		case mmMonkeyForm(p):
			return page("chapter-3-talking-to-garkor-while-disguised")
		default:
			return page("chapter-2-talking-to-garkor-again")
		}
	case mmLumoIDs[npcID]:
		if stage >= mmStageComplete {
			return page("post-quest-lumo")
		}
		if stage < mmStageAtoll {
			return nil
		}
		talks := p81Attr(p, mmLumoTalksAttr)
		p.SetAttribute(mmLumoTalksAttr, talks+1)
		if talks == 0 {
			return page("chapter-2-talking-to-lumo")
		}
		return page("chapter-2-talking-to-lumo-again")
	case mmZooknockIDs[npcID]:
		if m.exchangeOwns(p, npcID) && stage >= mmStageChapters {
			return page("chapter-3-talking-to-zooknock")
		}
		if stage >= mmStageChapters {
			switch {
			case p81Flag(p, mmDemonKilledAttr):
				return page("chapter-4-talking-to-zooknock")
			case m.inArena(p):
				return page("chapter-4-talking-to-garkor-or-zooknock-during-the-final-battle")
			default:
				return page("chapter-3-talking-to-zooknock")
			}
		}
		if stage < mmStageAtoll {
			return nil
		}
		switch {
		case !p81Flag(p, mmZooknockMetAttr):
			return page("chapter-2-talking-to-zooknock")
		case !p81Flag(p, mmGarkorAskedAttr):
			return page("chapter-2-talking-to-zooknock-talking-to-zooknock-again-while-having-not-yet-talked-to-garkor")
		default:
			return page("chapter-2-talking-to-zooknock-talking-to-zooknock-again-after-talking-to-garkor")
		}
	case mmKaramIDs[npcID]:
		if stage >= mmStageComplete {
			return page("post-quest-karam")
		}
		if stage >= mmStageAtoll {
			return page("chapter-2-talking-to-karam")
		}
		return nil
	case mmKrukIDs[npcID]:
		if p81Flag(p, mmSigilGivenAttr) {
			return page("chapter-3-talking-to-kruk-2")
		}
		if stage >= mmStageChapters && mmMonkeyForm(p) {
			m.setStage(p, mmStageChapters)
			return page("chapter-3-talking-to-kruk")
		}
		return page("chapter-3-talking-to-kruk-early")
	case mmElderGuardIDs[npcID]:
		if stage >= mmStageChapters && mmMonkeyForm(p) {
			if p81Flag(p, mmAwowogeiMetAttr) && !p81Flag(p, mmMonkeyDeliveredAttr) {
				p81Move(p, mmThroneRoom)
			}
			return page("chapter-3-talking-to-an-elder-guard")
		}
		return page("chapter-3-talking-to-an-elder-guard-early")
	case mmChildIDs[npcID]:
		if stage < mmStageAtoll {
			return nil
		}
		if !mmHasSpeakAmulet(p) {
			return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-without-a-m-speak-amulet")
		}
		if !p81Flag(p, mmChildUncleAttr) {
			talks := p81Attr(p, mmChildTalksAttr)
			p.SetAttribute(mmChildTalksAttr, talks+1)
			if talks == 0 {
				return page("chapter-2-monkey-talisman-talking-to-the-monkey-child")
			}
			return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-again")
		}
		if !p81Flag(p, mmChildWantedAttr) {
			return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-again-after-selecting-the-uncle-option")
		}
		bananasAt := int64(p81Attr(p, mmChildBananasAtAttr))
		if bananasAt == 0 {
			bananas := 0
			if p.Inventory() != nil {
				bananas = p.Inventory().GetAmount(bananaItemID)
			}
			switch {
			case bananas >= mmBananasForChild:
				return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-with-at-least-five-bananas")
			case bananas > 0:
				return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-with-less-than-five-bananas")
			default:
				return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-without-any-bananas")
			}
		}
		if !p81Flag(p, mmChildToyAttr) {
			if m.nowMs()-bananasAt < mmChildWaitMs {
				return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-before-he-receives-the-toy")
			}
			return page("chapter-2-monkey-talisman-talking-to-the-monkey-child-after-he-receives-the-toy")
		}
		lostAt := int64(p81Attr(p, mmChildToyLostAtAttr))
		switch {
		case lostAt > 0 && m.nowMs()-lostAt < mmChildWaitMs:
			return page("chapter-2-monkey-talisman-trying-to-talk-to-the-child-while-they-are-crying")
		case lostAt > 0:
			return page("chapter-2-monkey-talisman-if-enough-time-has-passed-or-the-player-has-logged-in-and-out-after-taking-the-toy")
		default:
			return page("chapter-2-monkey-talisman-if-the-player-has-previously-taken-a-toy-from-the-monkey-child")
		}
	case mmZooMonkeyIDs[npcID]:
		if stage < mmStageChapters || !p81Flag(p, mmMonkeyCapturedAttr) {
			return nil
		}
		if !mmInZone(p.Location(), mmZooZone.MinX, mmZooZone.MaxX, mmZooZone.MinY, mmZooZone.MaxY) {
			return nil
		}
		if p81Has(p, monkeyItemID, 1) {
			return nil
		}
		p81SetFlag(p, mmMonkeyCapturedAttr, true)
		p81Give(p, monkeyItemID, 1)
		return page("chapter-3-talking-to-a-monkey-in-the-cage")
	case mmWaymottinIDs[npcID]:
		if stage < mmStageChapters {
			return nil
		}
		if p81Flag(p, mmSigilGivenAttr) && !p81Has(p, squadSigilItemID, 1) {
			return page("chapter-4-talking-to-waymottin-without-a-sigil")
		}
		return nil
	case gloughIDs[npcID]:
		if stage >= mmStageComplete {
			return page("post-quest-glough")
		}
		if stage == mmStageDaero && mmInHangar(p) {
			return page("chapter-1-the-underground-hangar-talking-to-glough")
		}
		return nil
	case mmBonzaraIDs[npcID]:
		return page("chapter-4-talking-to-bonzara")
	}
	return nil
}

func (m *monkeyMadness) dialogueNPC(npcID int) bool {
	return narnodeIDs[npcID] || mmForemanIDs[npcID] || mmWorkerIDs[npcID] ||
		mmCaranockIDs[npcID] || mmDaeroIDs[npcID] || mmWaydarIDs[npcID] ||
		mmLumdoIDs[npcID] || mmGarkorIDs[npcID] || mmLumoIDs[npcID] ||
		mmZooknockIDs[npcID] || mmKaramIDs[npcID] || mmKrukIDs[npcID] ||
		mmElderGuardIDs[npcID] || mmChildIDs[npcID] || mmMinderIDs[npcID] ||
		mmZooMonkeyIDs[npcID] || mmWaymottinIDs[npcID] || gloughIDs[npcID] ||
		mmBonzaraIDs[npcID] || npcID == mmAwowogeiChathead
}

func (m *monkeyMadness) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	if !m.dialogueNPC(event.NpcID) {
		return nil
	}
	switch event.StepID {
	case "--UmOz", "1_PS2g":
		return p81Answer(!p81Has(p, gnomeRoyalSealItemID, 1))
	case "hzCMP2", "hVcRIB":
		return p81Answer(p81Has(p, gnomeRoyalSealItemID, 1))
	case "zRu1bI":
		if p81Flag(p, mmForemanMetAttr) {
			return p81Answer(false)
		}
		p81SetFlag(p, mmForemanMetAttr, true)
		return p81Answer(true)
	case "URAAQm":
		return p81Answer(p81Has(p, narnodesOrdersItemID, 1))
	case "xEU-at", "o78CFE":
		return p81Answer(!p81Has(p, narnodesOrdersItemID, 1))
	case "ZHBiez":
		return p81Answer(p81Has(p, narnodesOrdersItemID, 1))
	case "g8q_br":
		return p81Answer(!p81Has(p, coinsItemID, mmGloughPrice))
	case "LE1sym":
		return p81Answer(p81Has(p, coinsItemID, mmGloughPrice))
	case "_hsne3":
		return p81Answer(p81Attr(p, mmLumoTalksAttr) <= 1)
	case "OJ0Xrw":
		return p81Answer(p81Attr(p, mmLumoTalksAttr) > 1)
	case "rpSCo_", "2JIjG3", "KVGnoh", "k9jVap", "YoHOAf":
		return p81Answer(mmJailCountLines[p81Attr(p, mmJailCountAttr)] == event.StepID)
	case "FWuuCv":
		return p81Answer(p.Equipment() == nil ||
			p.Equipment().ItemAt(game.ShieldSlot).ID() != dragonSqShieldItemID)
	case "AiCWc7":
		return p81Answer(p.Equipment() != nil &&
			p.Equipment().ItemAt(game.ShieldSlot).ID() == dragonSqShieldItemID)
	case "rcHC7i":
		return p81Answer(!p81Flag(p, mmGarkorAskedAttr))
	case "1hF4h6":
		return p81Answer(p81Flag(p, mmGarkorAskedAttr))
	case "aH18LQ":
		return p81Answer(p81Flag(p, mmMouldGivenAttr) &&
			p81Flag(p, mmDenturesGivenAttr) && p81Flag(p, mmBarGivenAttr))
	case "KQRiu4", "tcp8pc":
		return p81Answer(!mmMonkeyForm(p))
	case "CdRyEO", "XCc1uo", "0Uwg_-":
		return p81Answer(mmMonkeyForm(p))
	case "VcMNHp":
		first := !p81Flag(p, mmSigilUsedAttr)
		p81SetFlag(p, mmSigilUsedAttr, true)
		return p81Answer(first)
	case "pgN5Sw":
		return p81Answer(p81Flag(p, mmSigilUsedAttr))
	case "AYjoK1":
		return p81Answer(p.Appearance().IsMale())
	case "c39yGh":
		return p81Answer(!p.Appearance().IsMale())
	}
	return nil
}

func (m *monkeyMadness) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Hook != mmStartHook || !narnodeIDs[event.NPCID] {
		return
	}
	p := event.Player
	if m.stage(p) != 0 {
		return
	}
	if !m.questComplete(p, "grand_tree") || !m.questComplete(p, "tree_gnome_village") {
		p.SendMessage("You need to have completed The Grand Tree and Tree Gnome Village before Narnode can ask for your help.")
		return
	}
	m.quest.SetStage(p, mmStageStarted)
}

func (m *monkeyMadness) reinitialised(p *game.Player) {
	if m.stage(p) < mmStageReinitialised {
		m.setStage(p, mmStageReinitialised)
	}
	if m.daeroState(p) < 6 {
		m.setDaeroState(p, 6)
	}
	if m.waydarState(p) < 1 {
		m.setWaydarState(p, 1)
	}
}

func (m *monkeyMadness) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if m.exchangeAction(event) {
		return
	}
	p, stepID := event.Player, event.StepID
	if !m.dialogueNPC(event.NPCID) {
		return
	}
	switch stepID {
	case "AT80aC":
		if m.stage(p) < mmStageStarted {
			event.Handled = true
			return
		}
		p81Grant(p, gnomeRoyalSealItemID)
	case "1b-5vN", "g-Kuxc":
		p81Grant(p, narnodesOrdersItemID)
		if stepID == "1b-5vN" && m.stage(p) == mmStageShipyard {
			m.setStage(p, mmStageOrders)
			m.setHelper(p, mmNarnodeHelperAttr, mmVarbitNarnode, 7)
		}
	case "S_fRY7":
		p81Delete(p, narnodesOrdersItemID, 1)
		m.setStage(p, mmStageDaero)
		if m.daeroState(p) < 1 {
			m.setDaeroState(p, 1)
		}
	case "XnjEtK", "OnuJ6p", "JSK0NB", "ggX5ck":
		event.Handled = true
		if m.stage(p) < mmStageDaero {
			m.setStage(p, mmStageDaero)
		}
		if m.daeroState(p) < 1 {
			m.setDaeroState(p, 1)
		}
		p81Move(p, mmHangarLanding)
	case "wkgbIS":
		event.Handled = true
		p81Grant(p, spareControlsItemID)
	case "q7BmfR":
		m.reinitialised(p)
	case "G7pVRU":
		event.Handled = true
		m.reinitialised(p)
	case "7EU-SF":
		event.Handled = true
		if m.stage(p) < mmStageAtoll {
			m.setStage(p, mmStageAtoll)
		}
		if m.lumdoState(p) < 3 {
			m.setLumdoState(p, 3)
		}
	case "aogNZK":
		event.Handled = true
		p81Move(p, mmStrongholdLanding)
	case "bJv66b":
		p81Move(p, mmMouldRoomLanding)
	case "zVVEXd":
		event.Handled = true
		p81Grant(p, mamuletMouldItemID)
	case "7s1ZAu":
		event.Handled = true
		p81Grant(p, monkeyDenturesItemID)
	case "1f0YD3":
		if p81Has(p, mamuletMouldItemID, 1) && !p81Flag(p, mmMouldGivenAttr) {
			p81Delete(p, mamuletMouldItemID, 1)
			p81SetFlag(p, mmMouldGivenAttr, true)
		}
	case "2VHtUj":
		if p81Has(p, monkeyDenturesItemID, 1) && !p81Flag(p, mmDenturesGivenAttr) {
			p81Delete(p, monkeyDenturesItemID, 1)
			p81SetFlag(p, mmDenturesGivenAttr, true)
		}
	case "FYkajk":
		if p81Flag(p, mmMouldGivenAttr) && p81Flag(p, mmDenturesGivenAttr) {
			p81Delete(p, goldBarItemID, 1)
			p81SetFlag(p, mmBarGivenAttr, true)
		}
	case "URF9yW":
		if !p81Flag(p, mmBarGivenAttr) || !p81Flag(p, mmMouldGivenAttr) ||
			!p81Flag(p, mmDenturesGivenAttr) {
			event.Handled = true
			return
		}
		p81Grant(p, enchantedBarItemID)
		p81Grant(p, mamuletMouldItemID)
		p81SetFlag(p, mmMouldGivenAttr, false)
		p81SetFlag(p, mmDenturesGivenAttr, false)
		p81SetFlag(p, mmBarGivenAttr, false)
	case "QOZti5":
		p81Delete(p, bananaItemID, mmBananasForChild)
		p.SetAttribute(mmChildBananasAtAttr, int(m.nowMs()))
	case "795Rk5":
		if !p81Flag(p, mmChildToyAttr) {
			p81SetFlag(p, mmChildToyAttr, true)
			p81Give(p, monkeyTalismanItemID, 1)
		}
	case "jZpa3c":
		p.SetAttribute(mmChildToyLostAtAttr, int(m.nowMs()))
	case "VHxVxt":
		event.Handled = true
		p.SetAttribute(mmChildToyLostAtAttr, 0)
		p81SetFlag(p, mmChildToyAttr, true)
		p81Give(p, monkeyTalismanItemID, 1)
	case "AhUbiz":
		event.Handled = true
		p81Move(p, mmThroneRoom)
	case "1ZViOR":
		p81SetFlag(p, mmSigilGivenAttr, true)
		m.setHelper(p, mmGarkorHelperAttr, mmVarbitGarkor, 6)
		p81Grant(p, squadSigilItemID)
	case "5DPD9f":
		p81Grant(p, squadSigilItemID)
	case "vEetSW":
		m.spawnArena(p)
		p81Move(p, mmArenaPlayer)
	case "NP0anE":
		event.Handled = true
		p81SetFlag(p, mmChapter4SeenAttr, true)
	case "owLeUo", "44E_SM":
		event.Handled = true
		m.clearArena(p)
		p81Move(p, mmAtollSurface)
	case "rB_S-V":
		mmGiveReward(p, stuffedMonkeyItemID, 1)
	case "iKXnuQ":
		event.Handled = true
		if !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
	case "KpGxV1", "2R3K5Y":
		event.Handled = true
		m.grantTraining(p, stepID)
	}
}

func (m *monkeyMadness) grantTraining(p *game.Player, stepID string) {
	if m.stage(p) < mmStageComplete {
		return
	}
	if p81Flag(p, mmTrainingClaimedAttr) {
		p.SendMessage("Daero has already trained you.")
		return
	}
	p81SetFlag(p, mmTrainingClaimedAttr, true)
	if m.quest.ExperienceWithheld(p) {
		p.SendMessage("Several hours later...")
		m.setStage(p, mmStageTraining)
		return
	}
	if stepID == "KpGxV1" {
		p.Skills().AddExperiences(game.SkillStrength, 35000)
		p.Skills().AddExperiences(game.SkillHitpoints, 35000)
		p.Skills().AddExperiences(game.SkillAttack, 20000)
		p.Skills().AddExperiences(game.SkillDefence, 20000)
	} else {
		p.Skills().AddExperiences(game.SkillAttack, 35000)
		p.Skills().AddExperiences(game.SkillDefence, 35000)
		p.Skills().AddExperiences(game.SkillStrength, 20000)
		p.Skills().AddExperiences(game.SkillHitpoints, 20000)
	}
	p.SendMessage("Several hours later...")
	m.setStage(p, mmStageTraining)
}

func (m *monkeyMadness) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	m.exchangeChoice(event)
	p, npcID, option := event.Player, event.NPCID, event.Option
	if !m.dialogueNPC(npcID) && npcID != mmAwowogeiChathead {
		return
	}
	switch {
	case narnodeIDs[npcID] && option == "No.":
		p81SetFlag(p, mmDeclinedAttr, true)
	case gloughIDs[npcID] && option == "Ok then. You win again, Glough.":
		if !p81Has(p, coinsItemID, mmGloughPrice) {
			return
		}
		p81Delete(p, coinsItemID, mmGloughPrice)
		m.reinitialised(p)
		p.SendMessage("Glough takes your coins and remotely reinitialises the hangar.")
	case mmChildIDs[npcID] && option == "Well I'll be a monkey's uncle!":
		p81SetFlag(p, mmChildUncleAttr, true)
	case mmChildIDs[npcID] && option == "How many bananas did Aunty want?":
		p81SetFlag(p, mmChildWantedAttr, true)
	case mmChildIDs[npcID] && option == "I've lost that toy you gave me...":
		p.SetAttribute(mmChildToyLostAtAttr, int(m.nowMs()))
	}
}

func (m *monkeyMadness) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	m.exchangeLine(event)
	p, npcID, text := event.Player, event.NPCID, event.Text
	if !m.dialogueNPC(npcID) {
		return
	}
	switch {
	case mmCaranockIDs[npcID] && m.stage(p) == mmStageStarted &&
		text == "I shall personally see to the decommission. You should report to the King immediately.":
		m.setStage(p, mmStageShipyard)
		m.setHelper(p, mmCaranockHelperAttr, mmVarbitCaranock, 3)
	case mmGarkorIDs[npcID] && m.stage(p) >= mmStageAtoll &&
		!p81Flag(p, mmGarkorMetAttr) &&
		text == "Just go and find my squad mage, human.":
		p81SetFlag(p, mmGarkorMetAttr, true)
		p81SetFlag(p, mmGarkorAskedAttr, true)
		m.setHelper(p, mmGarkorHelperAttr, mmVarbitGarkor, 2)
	case mmGarkorIDs[npcID] && p81Flag(p, mmGarkorAskedAttr) &&
		!p81Flag(p, mmGarkorDisguisedAttr) && mmMonkeyForm(p) &&
		text == "I need you now to seek audience with Awowogei. Claim you are an envoy from the monkeys of Karamja and are seeking an alliance.":
		p81SetFlag(p, mmGarkorDisguisedAttr, true)
		m.setHelper(p, mmGarkorHelperAttr, mmVarbitGarkor, 3)
	case mmZooknockIDs[npcID] && !p81Flag(p, mmZooknockMetAttr) &&
		text == "I am Zooknock, the 10th squad mage. These are Bunkwicket and Waymottin, two of our finest sappers. I assume you will want to know how we got here?":
		p81SetFlag(p, mmZooknockMetAttr, true)
	case mmZooknockIDs[npcID] && p81Flag(p, mmGarkorAskedAttr) &&
		text == "Garkor had long decided that we need a monkey insider. I have the necessary magic to perform the shapeshifting spell, but we needed a human to transform.":
		m.setHelper(p, mmZooknockHelperAttr, mmVarbitZooknock, 5)
	case mmDaeroIDs[npcID] && m.stage(p) >= mmStageReinitialised &&
		!p81Flag(p, mmPostPuzzleAttr) &&
		text == "Well done, adventurer. You have managed to break Glough's code. Now the process of reinitialisation is complete, you can truly begin your journey into the unknown.":
		p81SetFlag(p, mmPostPuzzleAttr, true)
		m.setDaeroState(p, 7)
	case mmWaydarIDs[npcID] && text == "Yes, let's go.":
		if mmInHangar(p) {
			if m.stage(p) < mmStageCrashIsland {
				m.setStage(p, mmStageCrashIsland)
			}
			p81Move(p, mmCrashLanding)
		} else if mmOnCrashIsland(p) {
			p81Move(p, mmStrongholdLanding)
		}
	case mmLumdoIDs[npcID] && text == "As you wish.":
		if mmOnCrashIsland(p) {
			if m.stage(p) < mmStageAtoll {
				m.setStage(p, mmStageAtoll)
			}
			p81Move(p, mmAtollLanding)
		} else {
			p81Move(p, mmCrashLanding)
		}
	}
}

func (m *monkeyMadness) spawnArena(p *game.Player) {
	m.clearArena(p)
	var npcs []*game.NPC
	if !p81Flag(p, mmDemonKilledAttr) {
		if demon := p81SpawnOwner(m.api, mmJungleDemonNPC, mmArenaDemon, p); demon != nil {
			npcs = append(npcs, demon)
			if combat := demon.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
	}
	if garkor := p81SpawnOwner(m.api, 1434, mmArenaGarkor, p); garkor != nil {
		npcs = append(npcs, garkor)
	}
	if zooknock := p81SpawnOwner(m.api, 1442, mmArenaZooknock, p); zooknock != nil {
		npcs = append(npcs, zooknock)
	}
	m.arena[p] = npcs
}

func (m *monkeyMadness) clearArena(p *game.Player) {
	for _, npc := range m.arena[p] {
		m.api.RemoveNpc(npc)
	}
	delete(m.arena, p)
}

func registerMonkeyMadness(rt *runtime, api *plugins.Api) *monkeyMadness {
	m := &monkeyMadness{
		rt: rt, api: api,
		arena: make(map[*game.Player][]*game.NPC),
		nowMs: func() int64 { return time.Now().UnixMilli() },
	}
	m.puzzle = newMmPuzzle(m)
	rt.monkeyMadness = m
	for _, attr := range mmPersistedAttrs {
		switch attr {
		case mmDaeroStateAttr, mmWaydarStateAttr, mmLumdoStateAttr,
			mmLumdoTalksAttr, mmJailStateAttr, mmChildTalksAttr,
			mmChildBananasAtAttr, mmChildToyLostAtAttr, mmLumoTalksAttr:
			api.PersistAttribute(attr, 0)
		default:
			api.PersistAttribute(attr, false)
		}
	}
	api.PersistAttribute(mmJailCountAttr, 0)
	api.PersistAttribute(mmNarnodeHelperAttr, 0)
	api.PersistAttribute(mmCaranockHelperAttr, 0)
	api.PersistAttribute(mmGarkorHelperAttr, 0)
	api.PersistAttribute(mmZooknockHelperAttr, 0)
	api.PersistAttribute(mmExchangeAttr, 0)
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "monkey_madness_i",
		Name:            "Monkey Madness I",
		VarpID:          mmVarp,
		HasVarp:         true,
		StartedValue:    intPtr(mmStageStarted),
		CompletionValue: intPtr(mmStageComplete),
		VarpValue:       m.wireStage,
		QuestPoints:     3,
		RewardItemID:    intPtr(coinsItemID),
		RewardItemLabel: "10,000 Coins",
		OtherRewards: []string{
			"3 Diamonds",
			"The ability to buy and wield the Dragon scimitar",
			"Full access to Ape Atoll",
		},
		BuildJournal: m.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			mmGiveReward(p, coinsItemID, 9999)
			mmGiveReward(p, diamondItemID, 3)
		},
	})
	m.registerWorld(api)
	return m
}
