package quests

import (
	"math/rand"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Depths of Despair (DepthsOfDespair.Quest.js, 977
// lines). Words come from "The Depths of Despair"
// transcript page; this file supplies the per-stage
// variant selector for the family and Galana, the start
// hook, the prose-condition answers, the Arceuus Library
// book search, the Crabclaw Caves traversal, the Sand
// Snake fight and the completion reward.
//
// Stages (varp 1671 hosidiusquest_main, varbit 6027
// hosidiusquest): 1 started, 2 spoke to Chef Olivia, 3
// spoke to Galana (book bay assigned), 4 read the Envoy to
// Varlamore (opens the caves), 5 met Artur, 6 killed the
// Sand Snake, 7 looted the Royal Accord, 8 Artur returned
// home, 9 complete. The wire names the next action: inside
// the caves at stage 4 it sends 6 (descend) / 7 (Artur's
// chamber), durable 5-9 send 8, 9, 10, 10, 11. Varbit 6028
// reward set on completion, 6029 favour untouched, 12153
// Artur-home visibility set when he returns.
//
// Requirements: Client of Kourend, 18 Agility (base level,
// not boostable). Rewards: 1 QP, 1,500 Agility XP, 4,000
// coins, Lunch by the Lancalliums memoir page, Hosidius
// graceful recolour, NMZ Sand Snake unlock.
//
// Gaps/approximations (upstream's, kept): Galana names a
// random floor/quadrant and any shelf in it works (OSRS
// pins one shelf); obstacle crossings always succeed at 18
// Agility; palace/King family variants (A Kingdom Divided)
// out of scope beyond the Lord-ownership windows; journal
// lines written here (wiki publishes none).

const (
	dodPage      = "The Depths of Despair"
	dodStartHook = "quest:the-depths-of-despair:start"
	dodAKDKey    = "a_kingdom_divided"
	dodAKDDone   = 150

	dodVarpID          = 1671 // hosidiusquest_main
	dodStageVarbit     = 6027 // hosidiusquest, bits 0-5
	dodRewardVarbit    = 6028 // hosidiusquest_reward
	dodArturHomeVarbit = 12153
	dodPageAddedVarbit = 7918 // kourend_diary_hos_teleport
	dodPageAddedAttr   = "depths-of-despair:memoir-page-added"
	dodBookBayAttr     = "quest.the-depths-of-despair.book-bay"
	dodAgilityReq      = 18
	dodAgilityXP       = 1500
	dodCoinsReward     = 4000

	dodStageStarted      = 1
	dodStageOlivia       = 2
	dodStageGalana       = 3
	dodStageReadBook     = 4
	dodStageMetArtur     = 5
	dodStageSnakeKilled  = 6
	dodStageAccordLooted = 7
	dodStageArturHome    = 8
	dodStageComplete     = 9

	dodWireEnterCaves = 4
	dodWireLowerCaves = 6
	dodWireArtur      = 7

	dodButlerNPCID   = 7900
	dodOliviaNPCID   = 7901
	dodGalanaNPCID   = 7902
	dodCaveSonNPCID  = 7898
	dodSandSnakeID   = 7903
	dodEnvoyItemID   = 21756
	dodAccordItemID  = 21758
	dodLunchPageID   = 21762
	dodMemoirsItemID = 21760
	dodMemoirs2ID    = 21761

	dodCaveEntranceID = 31690
	dodSandPileID     = 31691
	dodTunnelEntrID   = 31692
	dodRopeObjectID   = 31693
	dodCreviceInID    = 31695
	dodCreviceOutID   = 31696
	dodUpperRocksID   = 31697
	dodLowerRocksID   = 31698
	dodSteppingStone  = 31699
	dodChestObjectID  = 31703

	dodLibraryCenterX = 1633
	dodLibraryCenterY = 3808
)

var (
	dodLordNPCIDs   = map[int]bool{10966: true, 10971: true, 11033: true}
	dodElenaNPCIDs  = map[int]bool{10982: true, 11034: true}
	dodArturNPCIDs  = map[int]bool{7898: true, 7899: true}
	dodHouseZone    = k132aZone{minX: 1770, maxX: 1800, minY: 3555, maxY: 3585, levels: []int{0, 1, 2}}
	dodLibraryZone  = k132aZone{minX: 1600, maxX: 1665, minY: 3780, maxY: 3835, levels: []int{0, 1, 2}}
	dodCaveZone     = k132aZone{minX: 1630, maxX: 1730, minY: 9720, maxY: 9870, levels: []int{0, 1}}
	dodChamberZone  = k132aZone{minX: 1670, maxX: 1701, minY: 9742, maxY: 9763, levels: []int{0, 1}}
	dodCaveEntry    = game.Location{X: 1646, Y: 9847, Z: 0}
	dodCaveSurface  = game.Location{X: 1644, Y: 3448, Z: 0}
	dodCaveArtur    = game.Location{X: 1681, Y: 9748, Z: 0}
	dodCaveSnake    = game.Location{X: 1694, Y: 9750, Z: 0}
	dodLowerChamber = game.Location{X: 1678, Y: 9748, Z: 0}
	dodUpperCave    = game.Location{X: 1671, Y: 9800, Z: 0}
	dodCreviceSouth = game.Location{X: 1712, Y: 9819, Z: 0}
	dodCreviceNorth = game.Location{X: 1711, Y: 9825, Z: 0}
	dodStonesWest   = game.Location{X: 1701, Y: 9800, Z: 0}
	dodStonesEast   = game.Location{X: 1709, Y: 9800, Z: 0}
	dodUpperRocksW  = game.Location{X: 1686, Y: 9801, Z: 0}
	dodUpperRocksE  = game.Location{X: 1690, Y: 9801, Z: 0}
	dodLowerRocksW  = game.Location{X: 1684, Y: 9754, Z: 0}
	dodLowerRocksE  = game.Location{X: 1692, Y: 9752, Z: 0}

	// A Kingdom Divided only claims Lord Kandur in its own
	// stage windows; outside them he falls back here.
	dodAKDLordWindows = [][2]int{{110, 119}, {122, 138}, {138, 146}, {146, 150}}

	dodWrongShelfLines = []string{
		"None of them look very interesting.",
		"You find nothing to interest you.",
		"You don't find anything you'd ever want to read.",
	}

	// Transcript:Varlamore Envoy, one message box per
	// paragraph.
	dodBookParagraphs = []string{
		"Although it has been many years since the fighting ended, the war with Varlamore remains fresh in the minds of Kourend's people. The betrayal of Emperor Imafore is hard to forget and it is likely that this mistrust will continue for numerous lifetimes.",
		"In the hope of repairing the relationship with Varlamore, King Kharedst III ordered an envoy be sent to the Shining Kingdom. However, the envoy is not all that was sent.",
		"For over one hundred decades the original Royal Accord of Twill was kept safe within the Historical Archive of Kourend. The Accord survived the Long Winter, the Age of Strife and the War of the Five Houses but it did not survive the foolishness of our great King Kharedst.",
		"Despite the protests of many, the King insisted that the Accord be taken with the envoy to Varlamore to be displayed in the Grand Museum of Civitas illa Fortis. Alas, the Accord never made it to Varlamore.",
		"It was day 1,372 of the 135th decade when they departed. They left by ship from Port Piscarilius for the week long journey to the Civitas Port.",
		"Less than half way into the journey, disaster struck. The ship was travelling off the south coast of Kourend, when it was caught up in a great storm. The ship, the crew and the Accord itself were all lost beneath the waves. The only survivor was the envoy himself, saved by some passing fishermen.",
		"Following the loss of the Accord, the King ordered a great search be conducted in an attempt to recover it. For over fourty years, searches were conducted both above and below the waves in an attempt to find the Accord. Despite the efforts of many, it was never found.",
		"Many years later, rulership of Kourend was transferred to the Kourend Council. Not long after the Council took over, the search for the Accord was finally called off.",
		"Over time, the Accord was mostly forgotten, but there were still some who desired to see it return to Kourend. Many years after the search ended, a new lead was found. Not far from Land's End, a set of caves were discovered that led deep below the sea.",
		"Those searching for the Accord theorised that the ship may have sunk beneath the seabed and into the caves below. They assembled a search party and entered the caves.",
		"Alas, the search party consisted of historians, not adventurers. They were poorly equipped to face the perils of those caves. Of those who entered, only two returned, and the search for the Accord was once again over.",
		"Perhaps it is meant to be this way, perhaps the Accord was meant to stay lost. However, this may not be the end of the story. All it would need is for an adventurer to enter those caves and reach the bottom and the Accord may yet return to Kourend.",
	}
)

func dodWireValue(stage int, p *game.Player) int {
	if stage <= dodStageGalana {
		return stage
	}
	if stage == dodStageReadBook {
		if p != nil {
			loc := p.Location()
			if dodChamberZone.contains(loc) {
				return dodWireArtur
			}
			if dodCaveZone.contains(loc) {
				return dodWireLowerCaves
			}
		}
		return dodWireEnterCaves
	}
	switch stage {
	case dodStageMetArtur:
		return 8
	case dodStageSnakeKilled:
		return 9
	case dodStageAccordLooted, dodStageArturHome:
		return 10
	case dodStageComplete:
		return 11
	}
	return stage
}

type dodCaveEncounter struct {
	son   *game.NPC
	snake *game.NPC
}

type depthsOfDespair struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	caveEncounters map[*game.Player]*dodCaveEncounter
	pendingMoves   map[*game.Player]game.Location
	// random is the book-bay / wrong-shelf roll
	// (Math.random upstream); injectable for tests.
	random func() float64
}

func (d *depthsOfDespair) pageAdded(p *game.Player) bool {
	if attrInt(p.GetAttribute(dodPageAddedAttr)) > 0 {
		return true
	}
	sender := questSenderOf(p)
	return sender != nil && sender.GetVarbit(dodPageAddedVarbit) != 0
}

func (d *depthsOfDespair) lostLunchPage(p *game.Player) bool {
	return d.quest.GetStage(p) >= dodStageComplete &&
		!k132aOwns(p, dodLunchPageID) &&
		k132aOwns(p, dodMemoirsItemID) &&
		!d.pageAdded(p)
}

func (d *depthsOfDespair) akdOwnsLord(p *game.Player) bool {
	stage := k132aQuestStage(d.rt, p, dodAKDKey)
	for _, window := range dodAKDLordWindows {
		if stage >= window[0] && stage < window[1] {
			return true
		}
	}
	return false
}

func (d *depthsOfDespair) akdComplete(p *game.Player) bool {
	return k132aQuestStage(d.rt, p, dodAKDKey) >= dodAKDDone
}

func (d *depthsOfDespair) meetsRequirements(p *game.Player) bool {
	if p.Skills().MaxLevel(game.SkillAgility) < dodAgilityReq {
		return false
	}
	return k132aQuestComplete(d.rt, p, "client_of_kourend")
}

func (d *depthsOfDespair) canCross(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= dodAgilityReq
}

func (d *depthsOfDespair) syncArturVisibility(p *game.Player) {
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if d.quest.GetStage(p) >= dodStageArturHome {
			value = 1
		}
		sender.SendVarbit(dodArturHomeVarbit, value)
	}
}

func (d *depthsOfDespair) publishWire(p *game.Player) {
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(dodStageVarbit, dodWireValue(d.quest.GetStage(p), p))
	}
}

// ---- dialogue variants ----

func (d *depthsOfDespair) lordVariant(p *game.Player) string {
	stage := d.quest.GetStage(p)
	switch {
	case stage <= 0:
		return "starting-off"
	case stage >= dodStageComplete:
		if d.lostLunchPage(p) {
			return "if-the-player-lost-the-memoir-page-before-using-it-on-the-memoir"
		}
		return "standard-dialogue"
	case stage >= dodStageArturHome:
		return "finishing-up-returning-to-lord-hosidius"
	default:
		return "starting-off-talking-to-lord-hosidius-again"
	}
}

func (d *depthsOfDespair) jarvisVariant(p *game.Player) string {
	stage := d.quest.GetStage(p)
	switch {
	case stage <= 0:
		return "before-completing-the-depths-of-despair"
	case stage >= dodStageComplete:
		return "after-completing-the-depths-of-despair"
	case stage >= dodStageArturHome:
		return "finishing-up-talking-to-butler-jarvis-after-artur-returns"
	case stage >= dodStageOlivia:
		return "starting-off-talking-to-butler-jarvis-again"
	default:
		return "starting-off-talking-to-butler-jarvis"
	}
}

func (d *depthsOfDespair) oliviaVariant(p *game.Player) string {
	stage := d.quest.GetStage(p)
	switch {
	case stage <= 0:
		return "standard-dialogue-before-starting-the-depths-of-despair"
	case stage >= dodStageComplete:
		return "standard-dialogue-after-completing-the-depths-of-despair"
	case stage >= dodStageArturHome:
		return "finishing-up-talking-to-chef-olivia-after-artur-returns"
	case stage >= dodStageOlivia:
		return "starting-off-talking-to-chef-olivia-talking-to-chef-olivia-again"
	default:
		return "starting-off-talking-to-chef-olivia"
	}
}

func (d *depthsOfDespair) elenaVariant(p *game.Player) string {
	stage := d.quest.GetStage(p)
	switch {
	case stage <= 0:
		return "standard-dialogue-before-completing-the-depths-of-despair"
	case stage >= dodStageComplete:
		return "standard-dialogue-after-completing-the-depths-of-despair"
	case stage >= dodStageArturHome:
		return "finishing-up-talking-to-elena-hosidius-after-artur-returns"
	default:
		return "starting-off-talking-to-elena-hosidius"
	}
}

func (d *depthsOfDespair) galanaVariant(p *game.Player) string {
	stage := d.quest.GetStage(p)
	switch {
	case stage >= dodStageComplete:
		return "after-the-depths-of-despair"
	case stage <= dodStageStarted:
		return "before-the-depths-of-despair"
	case stage == dodStageOlivia:
		return "the-envoy-to-varlamore-talking-to-galana"
	default:
		return "the-envoy-to-varlamore-talking-to-galana-talking-to-galana-again"
	}
}

func (d *depthsOfDespair) arturVariant(p *game.Player, tile *game.Location) string {
	stage := d.quest.GetStage(p)
	if tile != nil && tile.Y > 9000 {
		switch stage {
		case dodStageReadBook:
			return "the-envoy-to-varlamore-talking-to-artur-hosidius"
		case dodStageMetArtur:
			return "the-envoy-to-varlamore-talking-to-artur-hosidius-talking-to-artur-hosidius-again"
		case dodStageSnakeKilled:
			return "the-envoy-to-varlamore-talking-to-artur-hosidius-after-killing-the-snake"
		case dodStageAccordLooted:
			return "the-envoy-to-varlamore-after-emptying-the-chest"
		}
		return ""
	}
	switch {
	case stage >= dodStageComplete:
		return "standard-dialogue-after-the-completion-of-the-depths-of-despair"
	case stage >= dodStageArturHome:
		return "finishing-up-talking-to-artur"
	}
	return ""
}

func (d *depthsOfDespair) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	var tile *game.Location
	if ctx.NPC != nil {
		loc := ctx.NPC.Location()
		tile = &loc
	}
	// No NPC object (tests): trust the id.
	at := func(zone k132aZone) bool {
		return tile == nil || zone.contains(*tile)
	}
	switch {
	case dodLordNPCIDs[ctx.NpcID]:
		if !at(dodHouseZone) || d.akdOwnsLord(player) {
			return nil
		}
		return plugins.DialogueVariant(d.lordVariant(player))
	case dodElenaNPCIDs[ctx.NpcID]:
		if !at(dodHouseZone) {
			return nil
		}
		if d.akdComplete(player) {
			return plugins.DialogueVariant("standard-dialogue-after-completing-a-kingdom-divided")
		}
		return plugins.DialogueVariant(d.elenaVariant(player))
	case ctx.NpcID == dodButlerNPCID:
		if !at(dodHouseZone) {
			return nil
		}
		if d.akdComplete(player) {
			return plugins.DialogueVariant("after-completing-a-kingdom-divided")
		}
		return plugins.DialogueVariant(d.jarvisVariant(player))
	case ctx.NpcID == dodOliviaNPCID:
		if !at(dodHouseZone) {
			return nil
		}
		if d.akdComplete(player) {
			return plugins.DialogueVariant("standard-dialogue-after-completing-a-kingdom-divided")
		}
		return plugins.DialogueVariant(d.oliviaVariant(player))
	case ctx.NpcID == dodGalanaNPCID:
		if !at(dodLibraryZone) {
			return nil
		}
		return plugins.DialogueVariant(d.galanaVariant(player))
	case dodArturNPCIDs[ctx.NpcID]:
		if tile == nil || dodCaveZone.contains(*tile) {
			return plugins.DialogueVariant(d.arturVariant(player, tile))
		}
		if !dodHouseZone.contains(*tile) {
			return nil
		}
		if d.akdComplete(player) {
			return plugins.DialogueVariant("standard-dialogue-after-the-completion-of-a-kingdom-divided")
		}
		return plugins.DialogueVariant(d.arturVariant(player, tile))
	}
	return nil
}

func (d *depthsOfDespair) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	answer := func(b bool) *bool { return &b }
	switch event.StepID {
	case "Kac5Aj":
		return answer(!d.meetsRequirements(player))
	case "TrbpPj":
		return answer(d.meetsRequirements(player))
	case "ke_p6B":
		return answer(!k132aHeld(player, dodAccordItemID))
	case "AsCy-M", "eYGFOA":
		return answer(k132aHeld(player, dodAccordItemID))
	case "VGsYqW", "5rX0VQ":
		return answer(player.Inventory().IsFull())
	case "WQKVh4":
		return answer(k132aHeld(player, dodEnvoyItemID))
	case "EUo3pD", "ksSr_q":
		return answer(d.canCross(player))
	case "XoOOyn", "sn3VWw":
		return answer(!d.canCross(player))
	}
	return nil
}

// ---- book bay ----

type dodBookBay struct {
	floor int
	north bool
	east  bool
}

func (d *depthsOfDespair) randomBookBay() dodBookBay {
	return dodBookBay{
		floor: int(d.random() * 3),
		north: d.random() < 0.5,
		east:  d.random() < 0.5,
	}
}

func (d *depthsOfDespair) storeBookBay(p *game.Player, bay dodBookBay) {
	ns, ew := "s", "w"
	if bay.north {
		ns = "n"
	}
	if bay.east {
		ew = "e"
	}
	p.SetAttribute(dodBookBayAttr, strconv.Itoa(bay.floor)+"|"+ns+"|"+ew)
}

func (d *depthsOfDespair) loadBookBay(p *game.Player) dodBookBay {
	raw, _ := p.GetAttribute(dodBookBayAttr).(string)
	parts := strings.Split(raw, "|")
	if len(parts) == 3 {
		floor, err := strconv.Atoi(parts[0])
		if err == nil && floor >= 0 && floor <= 2 &&
			(parts[1] == "n" || parts[1] == "s") &&
			(parts[2] == "e" || parts[2] == "w") {
			return dodBookBay{floor: floor, north: parts[1] == "n", east: parts[2] == "e"}
		}
	}
	bay := d.randomBookBay()
	d.storeBookBay(p, bay)
	return bay
}

func (d *depthsOfDespair) assignBookBay(p *game.Player) {
	d.storeBookBay(p, d.randomBookBay())
	if d.quest.GetStage(p) == dodStageOlivia {
		d.quest.SetStage(p, dodStageGalana)
	}
}

func (d *depthsOfDespair) shelfMatchesBay(loc game.Location, p *game.Player) bool {
	bay := d.loadBookBay(p)
	if loc.Z != bay.floor {
		return false
	}
	return (loc.Y >= dodLibraryCenterY) == bay.north &&
		(loc.X >= dodLibraryCenterX) == bay.east
}

func (d *depthsOfDespair) bookBayHint(p *game.Player) (string, string, string) {
	bay := d.loadBookBay(p)
	floor := "top"
	if bay.floor == 0 {
		floor = "bottom"
	} else if bay.floor == 1 {
		floor = "middle"
	}
	ns, ew := "south", "western"
	if bay.north {
		ns = "north"
	}
	if bay.east {
		ew = "eastern"
	}
	return floor, ns, ew
}

// ---- dialogue side effects ----

func (d *depthsOfDespair) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != dodStartHook {
		return
	}
	if d.quest.GetStage(event.Player) != 0 || !d.meetsRequirements(event.Player) {
		return
	}
	d.quest.SetStage(event.Player, dodStageStarted)
}

func dodIsQuestSpeaker(npcID int) bool {
	return dodLordNPCIDs[npcID] || dodElenaNPCIDs[npcID] || dodArturNPCIDs[npcID] ||
		npcID == dodButlerNPCID || npcID == dodOliviaNPCID || npcID == dodGalanaNPCID
}

func (d *depthsOfDespair) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, text := event.Player, event.Text
	if dodIsQuestSpeaker(event.NPCID) && strings.Contains(text, "[player name]") {
		text = strings.ReplaceAll(text, "[player name]", player.GetDisplayName())
		event.Text = text
	}
	if dodLordNPCIDs[event.NPCID] &&
		strings.Contains(text, "I assume you're after that reward I promised you") &&
		d.lostLunchPage(player) {
		if player.Inventory().GetFreeSlots() < 1 {
			player.SendMessage("You need a free inventory slot to take the memoir page.")
		} else {
			player.Inventory().Adds(dodLunchPageID, 1)
		}
	}
	switch {
	case event.NPCID == dodOliviaNPCID:
		if strings.Contains(text, "He's been spending a lot of time in the Arceuus Library recently") &&
			d.quest.GetStage(player) == dodStageStarted {
			d.quest.SetStage(player, dodStageOlivia)
		}
	case event.NPCID == dodGalanaNPCID:
		if strings.Contains(text, "It details how the original Accord was lost") {
			d.assignBookBay(player)
			return
		}
		if strings.Contains(text, "[top/middle/bottom]") {
			floor, ns, ew := d.bookBayHint(player)
			event.Text = strings.NewReplacer(
				"[top/middle/bottom]", floor,
				"[north/south]", ns,
				"[eastern/western]", ew,
			).Replace(text)
		}
	case dodArturNPCIDs[event.NPCID] && event.NPC != nil &&
		dodCaveZone.contains(event.NPC.Location()):
		if strings.HasPrefix(text, "Typical. Fine, I'll kill the snake") {
			if d.quest.GetStage(player) == dodStageReadBook {
				d.quest.SetStage(player, dodStageMetArtur)
			}
			return
		}
		if strings.HasPrefix(text, "Eugh. Fine, I'll go home") &&
			d.quest.GetStage(player) == dodStageAccordLooted {
			d.sendArturHome(player)
		}
	}
}

func (d *depthsOfDespair) sendArturHome(p *game.Player) {
	d.quest.SetStage(p, dodStageArturHome)
	d.syncArturVisibility(p)
	if tracked := d.caveEncounters[p]; tracked != nil && tracked.son != nil {
		d.api.RemoveNpc(tracked.son)
		tracked.son = nil
	}
}

// ---- cave traversal ----

func (d *depthsOfDespair) startMoveTranscript(p *game.Player, variant string, destination game.Location) {
	d.pendingMoves[p] = destination
	if !d.rt.startTranscript(p, dodCaveSonNPCID, dodPage, variant, nil) {
		delete(d.pendingMoves, p)
	}
}

func (d *depthsOfDespair) creviceDestination(p *game.Player) game.Location {
	if p.Location().Y >= 9822 {
		return dodCreviceSouth
	}
	return dodCreviceNorth
}

func (d *depthsOfDespair) stonesDestination(p *game.Player) game.Location {
	if p.Location().X > 1705 {
		return dodStonesWest
	}
	return dodStonesEast
}

func (d *depthsOfDespair) rocksDestination(p *game.Player, lower bool) game.Location {
	x := p.Location().X
	if lower {
		if x > 1687 {
			return dodLowerRocksW
		}
		return dodLowerRocksE
	}
	if x > 1688 {
		return dodUpperRocksW
	}
	return dodUpperRocksE
}

// routeSteppingStone lets the Cross action run from either
// authored bank; its transcript owns the crossing.
func (d *depthsOfDespair) routeSteppingStone(event *plugins.ObjectRouteEvent) {
	if event == nil || event.ObjectID != dodSteppingStone || event.ClickType != 1 {
		return
	}
	if event.Object == nil {
		return
	}
	source, target := event.SourceLocation, event.Object.Location()
	if source.Z != 0 || target.Z != 0 {
		return
	}
	bank := dodStonesWest
	if source.X > 1705 {
		bank = dodStonesEast
	}
	if target.Y == 9800 && (target.X == 1704 || target.X == 1706) {
		destination := bank
		event.Destination = &destination
	}
}

func (d *depthsOfDespair) applyPendingMove(p *game.Player) bool {
	destination, ok := d.pendingMoves[p]
	if !ok {
		return false
	}
	delete(d.pendingMoves, p)
	k132aMove(p, destination)
	return true
}

var dodMoveStepIDs = map[string]bool{
	"GL3IJy": true, // climb down into the cave
	"liq8sV": true, // squeeze through the crevice
	"oY3wLB": true, // make it to the other side
	"0QAGMq": true, // climb over the rocks
	"Y4ZprR": true, // climb down the rope
	"aXacAX": true, // climb up the rope
	"IAW0EN": true, // climb up the sand pile
}

func (d *depthsOfDespair) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case dodMoveStepIDs[event.StepID]:
		if d.applyPendingMove(player) {
			d.publishWire(player)
			if event.StepID == "Y4ZprR" {
				d.ensureCaveNpcs(player)
			}
		}
	case event.StepID == "r7iI2i": // You take a copy.
		if !k132aHeld(player, dodEnvoyItemID) && !player.Inventory().IsFull() {
			player.Inventory().Adds(dodEnvoyItemID, 1)
		}
	case event.StepID == "b_bfNd": // search the chest, find the Accord
		if !k132aHeld(player, dodAccordItemID) && !player.Inventory().IsFull() {
			player.Inventory().Adds(dodAccordItemID, 1)
			if d.quest.GetStage(player) < dodStageAccordLooted {
				d.quest.SetStage(player, dodStageAccordLooted)
			}
		}
	case event.StepID == "2AuI1C": // Quest complete!
		d.handInAccord(player)
		event.Handled = true
	}
}

func (d *depthsOfDespair) handInAccord(p *game.Player) {
	if !k132aHeld(p, dodAccordItemID) {
		return
	}
	p.Inventory().DeleteNumber(dodAccordItemID, 1)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(dodRewardVarbit, 1)
	}
	d.quest.Complete(p, CompleteOptions{})
}

func (d *depthsOfDespair) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch event.ObjectID {
	case dodCaveEntranceID:
		event.Handled = true
		d.enterCave(player)
	case dodSandPileID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-climbing-out-of-the-caves", dodCaveSurface)
	case dodTunnelEntrID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-climbing-down-the-tunnel-entrance", dodLowerChamber)
	case dodRopeObjectID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-climbing-up-the-rope", dodUpperCave)
	case dodCreviceInID, dodCreviceOutID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-entering-the-crevice", d.creviceDestination(player))
	case dodSteppingStone:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-crossing-the-stepping-stone", d.stonesDestination(player))
	case dodUpperRocksID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-climbing-the-rocks", d.rocksDestination(player, false))
	case dodLowerRocksID:
		event.Handled = true
		d.startMoveTranscript(player, "the-envoy-to-varlamore-climbing-the-rocks", d.rocksDestination(player, true))
	case dodChestObjectID:
		event.Handled = true
		d.searchChest(player)
	}
}

func (d *depthsOfDespair) enterCave(p *game.Player) {
	if d.quest.GetStage(p) < dodStageReadBook || d.quest.IsComplete(p) {
		p.SendMessage("You have no reason to go in there.")
		return
	}
	d.startMoveTranscript(p, "the-envoy-to-varlamore-entering-the-cave", dodCaveEntry)
}

func (d *depthsOfDespair) searchChest(p *game.Player) {
	stage := d.quest.GetStage(p)
	if d.quest.IsComplete(p) {
		p.SendMessage("You have already recovered the Accord.")
		return
	}
	if stage < dodStageSnakeKilled {
		return
	}
	// Searchable after Artur goes home too, so a lost
	// Accord can be fetched again.
	d.rt.startTranscript(p, dodCaveSonNPCID, dodPage,
		"the-envoy-to-varlamore-looting-the-chest", nil)
}

// searchBookshelf: the assigned floor/quadrant holds the
// Envoy. False falls through to the generic shelf search.
func (d *depthsOfDespair) searchBookshelf(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Handled {
		return false
	}
	player := event.Player
	if d.quest.GetStage(player) != dodStageGalana {
		return false
	}
	if !dodLibraryZone.contains(event.Location) {
		return false
	}
	if !d.shelfMatchesBay(event.Location, player) {
		player.SendMessage("You search the books.")
		index := int(d.random() * float64(len(dodWrongShelfLines)))
		if index >= len(dodWrongShelfLines) {
			index = len(dodWrongShelfLines) - 1
		}
		player.SendMessage(dodWrongShelfLines[index])
		return true
	}
	d.rt.startTranscript(player, dodGalanaNPCID, dodPage,
		"the-envoy-to-varlamore-searching-the-appropriate-bookshelf", nil)
	return true
}

// ---- reading / memoir page ----

func (d *depthsOfDespair) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != dodEnvoyItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	event.Handled = true
	d.readBook(event.Player)
	if d.quest.GetStage(event.Player) == dodStageGalana {
		d.quest.SetStage(event.Player, dodStageReadBook)
	}
}

func (d *depthsOfDespair) readBook(p *game.Player) {
	builder := game.NewDialogueChainBuilder()
	for index, paragraph := range dodBookParagraphs {
		builder.Add(game.NewStatementDialogue(index, paragraph))
	}
	builder.Add(game.NewEndDialogue(len(dodBookParagraphs)))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(builder)
	}
}

func (d *depthsOfDespair) useLunchPageOnMemoirs(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[dodLunchPageID] || !(pair[dodMemoirsItemID] || pair[dodMemoirs2ID]) {
		return
	}
	player := event.Player
	if d.pageAdded(player) {
		return
	}
	event.Handled = true
	player.Inventory().DeleteNumber(dodLunchPageID, 1)
	player.SetAttribute(dodPageAddedAttr, 1)
	if sender := questSenderOf(player); sender != nil {
		sender.SendVarbit(dodPageAddedVarbit, 1)
	}
	player.SendMessage("You add an entry to Kharedst's Memoirs.")
}

// ---- cave NPCs ----

func (d *depthsOfDespair) ensureCaveNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	stage := d.quest.GetStage(p)
	if stage < dodStageReadBook || stage > dodStageAccordLooted {
		return
	}
	tracked := d.caveEncounters[p]
	if tracked == nil {
		tracked = &dodCaveEncounter{}
		d.caveEncounters[p] = tracked
	}
	if tracked.son == nil {
		tracked.son = k132aSpawnOwner(d.api, dodCaveSonNPCID, dodCaveArtur, p)
	}
	if tracked.snake == nil && stage < dodStageSnakeKilled {
		tracked.snake = k132aSpawnOwner(d.api, dodSandSnakeID, dodCaveSnake, p)
	}
}

func (d *depthsOfDespair) clearCaveNpcs(p *game.Player) {
	tracked := d.caveEncounters[p]
	if tracked == nil {
		return
	}
	if tracked.son != nil {
		d.api.RemoveNpc(tracked.son)
	}
	if tracked.snake != nil {
		d.api.RemoveNpc(tracked.snake)
	}
	delete(d.caveEncounters, p)
}

func (d *depthsOfDespair) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != dodSandSnakeID || event.Killer == nil {
		return
	}
	owner := event.Killer
	tracked := d.caveEncounters[owner]
	if tracked == nil || tracked.snake != event.NPC {
		return
	}
	tracked.snake = nil
	if d.quest.GetStage(owner) < dodStageSnakeKilled && !d.quest.IsComplete(owner) {
		d.quest.SetStage(owner, dodStageSnakeKilled)
	}
}

// claimRopeClimb: the generic Ladders plugin owns objects
// named "Rope"; claim the lower rope climb.
func (d *depthsOfDespair) claimRopeClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != dodRopeObjectID {
		return
	}
	request.Handled = true
	d.startMoveTranscript(request.Player,
		"the-envoy-to-varlamore-climbing-up-the-rope", dodUpperCave)
}

// ---- journal / reward / login ----

func (d *depthsOfDespair) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= dodStageComplete {
		return []string{
			"<str>Lord Kandur Hosidius asked me to find his missing son Artur.</str>",
			"<str>I tracked Artur to the Crabclaw Caves and helped him recover</str>",
			"<str>the original Royal Accord of Twill.</str>",
			"<str>I returned the Accord to Lord Hosidius and claimed my reward.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage < dodStageStarted {
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Lord Kandur Hosidius</col> in his home in <col=800000>Hosidius</col>,",
			"north-west of the Vinery.",
			"",
			"I must have completed <col=800000>Client of Kourend</col> and have an",
			"<col=800000>Agility</col> level of 18 to start this quest.",
		}
	}
	lines := []string{
		"<str>Lord Kandur Hosidius asked me to find his missing son Artur.</str>",
	}
	if stage >= dodStageOlivia {
		lines = append(lines,
			"<str>Chef Olivia told me Artur was searching for the Royal Accord of</str>",
			"<str>Twill and had been spending his time in the Arceuus Library.</str>")
	}
	if stage >= dodStageGalana {
		lines = append(lines,
			"<str>Galana told me to look for 'The Envoy to Varlamore' in the library.</str>")
	}
	if stage >= dodStageReadBook {
		lines = append(lines,
			"<str>I read the book and learned the Accord sank with a ship in the</str>",
			"<str>Crabclaw Caves, south of the Woodcutting Guild.</str>")
	}
	if stage >= dodStageMetArtur {
		lines = append(lines,
			"<str>I found Artur in the caves. He asked me to kill the Sand Snake.</str>")
	}
	if stage >= dodStageSnakeKilled {
		lines = append(lines, "<str>I killed the Sand Snake.</str>")
	}
	if stage >= dodStageAccordLooted {
		lines = append(lines,
			"<str>I recovered the Royal Accord of Twill from the chest.</str>")
	}
	if stage >= dodStageArturHome {
		lines = append(lines,
			"<str>Artur has returned home.</str>",
			"",
			"I should return the Accord to <col=800000>Lord Kandur Hosidius</col>.")
	} else {
		lines = append(lines, "", "I should continue my search for <col=800000>Artur</col>.")
	}
	return lines
}

func (d *depthsOfDespair) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillAgility, dodAgilityXP)
	giveReward(p, coinsItemID, dodCoinsReward)
}

func (d *depthsOfDespair) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	d.syncArturVisibility(player)
	if sender := questSenderOf(player); sender != nil {
		claimed := 0
		if d.quest.GetStage(player) >= dodStageComplete {
			claimed = 1
		}
		sender.SendVarbit(dodRewardVarbit, claimed)
	}
	if d.pageAdded(player) {
		player.SetAttribute(dodPageAddedAttr, 1)
		if sender := questSenderOf(player); sender != nil {
			sender.SendVarbit(dodPageAddedVarbit, 1)
		}
	}
	d.publishWire(player)
	if dodCaveZone.contains(player.Location()) {
		d.ensureCaveNpcs(player)
	}
	d.rt.refreshQuestList(player, false)
}

func (d *depthsOfDespair) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		d.clearCaveNpcs(event.Player)
		delete(d.pendingMoves, event.Player)
	}
}

func registerDepthsOfDespair(rt *runtime, api *plugins.Api) *depthsOfDespair {
	d := &depthsOfDespair{
		rt: rt, api: api,
		caveEncounters: make(map[*game.Player]*dodCaveEncounter),
		pendingMoves:   make(map[*game.Player]game.Location),
		random:         rand.Float64,
	}
	api.PersistAttribute(dodBookBayAttr)
	api.PersistAttribute(dodPageAddedAttr, 0)
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_depths_of_despair",
		Name:            dodPage,
		VarpID:          dodVarpID,
		HasVarp:         true,
		VarbitID:        dodStageVarbit,
		HasVarbit:       true,
		VarpValue:       dodWireValue,
		StartedValue:    intPtr(dodStageStarted),
		CompletionValue: intPtr(dodStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: dodAgilityXP, Label: "Agility"},
		},
		RewardItemID:    intPtr(dodLunchPageID),
		RewardItemLabel: "Lunch by the Lancalliums",
		OtherRewards: []string{
			"4,000 Coins", "Hosidius graceful outfit recolour",
			"Nightmare Zone Sand Snake",
		},
		BuildJournal: d.journal,
		OnReward:     d.onReward,
	})
	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", d.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnObjectInteraction(d.handleObjectInteraction)
	api.OnObjectRoute(d.routeSteppingStone)
	api.OnCustomEvent("ladders:climb", d.claimRopeClimb)
	api.OnObjectInteractionNamed("Bookshelf", map[string]plugins.ObjectInteractionHandler{
		"Search": d.searchBookshelf,
	})
	api.OnItemAction(d.handleItemAction)
	api.OnItemOnItem(d.useLunchPageOnMemoirs, nil)
	api.OnNpcDeath(d.handleNpcDeath)
	api.OnZoneEnter(dodCaveZone.pluginZone(), func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			d.ensureCaveNpcs(event.Player)
		}
	})
	api.OnZoneExit(dodCaveZone.pluginZone(), func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			d.clearCaveNpcs(event.Player)
		}
	})
	api.OnPlayerLogin(d.handleLogin)
	api.OnPlayerLogout(d.handleLogout)
	return d
}
