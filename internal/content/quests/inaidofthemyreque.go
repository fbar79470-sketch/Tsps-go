package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/enchantjewellery"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// In Aid of the Myreque (InAidOfTheMyreque.Quest.js,
// 2,427 lines, members). The words come from the "In Aid
// of the Myreque" transcript page; this plugin supplies
// the Talk-to interception for the quest's cast (most
// world spawns for these NPCs are cache placeholders),
// the prose-condition answers, the start hook, the Burgh
// de Rott rebuild (cellar rubble, general store, bank,
// furnace), the Gadderanks fight, the Ivan escort and
// the Rod of Ivandis chain, plus the completion reward.
//
// Stages (varbit 1990 "myreque_2_quest"; the sub-flags
// in varps 705/706 are kept as persisted attributes):
// 0 unstarted, 20 Veliaf briefed, 30 food placed at the
// gate, 50 told about the inn cellar, 60 entrance rubble
// mined, 80 trapdoor opened, 100 cellar cleared, 120
// agreed to fix the store, 150 roof fixed, 160 wall
// fixed, 165 crate given, 170 crate handed in, 180 bank
// booth fixed, 190 bank wall fixed, 200 Cornelius
// recruited, 205 furnace hole fixed, 210 furnace
// fuelled, 220 furnace lit (Castle Drakan cutscene), 230
// Gadderanks in the store, 240 fight, 260 Gadderanks
// wounded, 280 Gadderanks dead / Gadderhammer, 290
// Veliaf back at the store, 300 return talk at the
// hideout, 310 Ivan escort, 320 Ivan delivered, 350
// library key, 360 library opened, 370 The Sleeping
// Seven read, 380 boards removed, 390 rod mould, 400
// silvthrill rod enchanted, 410 Rod of Ivandis blessed,
// 420 complete. The native completion threshold is 430,
// so the wire mapper emits 430 for the completed stage
// while durable saves stay at 420.
//
// Gaps (upstream's, kept): the Burgh de Rott quest
// scenery is not placed in this cache's maps, so it is
// registered as runtime objects and swapped on repair;
// the swaps are world-global, so a second player sees a
// repaired world. Placeholder NPCs are spawned
// owner-only at the canonical tiles; Florin, Aurel and
// the swamp juvinates come from the map. No instances:
// the Ivan escort spawns two juvinate attackers at the
// swamp trek tiles and moves the player back to
// Paterdomus when they die; Ivan's health/food
// teleport-out roll and the long/short route choice are
// simplified to the short route. Lvl-1 Enchant on the
// silvthrill rod uses the standard jewellery spell cast
// with a quest-provided result recipe. "The Sleeping
// Seven" read text is not in the transcript pack; a
// short standalone line is sent. Go-side: the
// chosen-condition event carries no page list, so
// condition side effects key on the anchor step id
// alone (the ids are page-unique in practice); a
// pickaxe used on rubble is judged by the player's best
// usable pickaxe (mining:pickaxe's payload is not
// exported), not the used item.

const (
	iaPage      = "In Aid of the Myreque"
	iaAurelPage = "Aurel"
	iaDrezelPg  = "Drezel"
	iaStartHook = "quest:in-aid-of-the-myreque:start"
	iaVarbit    = 1990

	iaStageStarted        = 20
	iaStageFoodPlaced     = 30
	iaStageToldInn        = 50
	iaStageEntranceMined  = 60
	iaStageTrapdoorOpen   = 80
	iaStageCellarCleared  = 100
	iaStageStoreAgreed    = 120
	iaStageRoofFixed      = 150
	iaStageWallFixed      = 160
	iaStageCrateGiven     = 165
	iaStageCrateHanded    = 170
	iaStageBoothFixed     = 180
	iaStageBankWallFixed  = 190
	iaStageBanker         = 200
	iaStageFurnaceFixed   = 205
	iaStageFurnaceFuelled = 210
	iaStageFurnaceLit     = 220
	iaStageGadderanks     = 230
	iaStageFight          = 240
	iaStageWounded        = 260
	iaStageGadderDead     = 280
	iaStageVeliafStore    = 290
	iaStageHideoutTalk    = 300
	iaStageEscort         = 310
	iaStageDrezel         = 320
	iaStageLibraryKey     = 350
	iaStageLibraryOpen    = 360
	iaStageBookRead       = 370
	iaStageBoardsRemoved  = 380
	iaStageMould          = 390
	iaStageRodEnchanted   = 400
	iaStageRodBlessed     = 410
	iaStageComplete       = 420
	iaStageCompleteWire   = 430

	iaAurelNPCID     = 4445
	iaFlorinNPCID    = 4454
	iaDrezelNPCID    = 9636
	iaCorneliusNPCID = 4470
	iaRazvanNPCID    = 4468
	iaPolmafiNPCID   = 5052
	iaRadigadNPCID   = 5051
	iaElisabetaNPCID = 4444
	iaTeodorNPCID    = 4459
	iaGabrielaNPCID  = 4461

	iaGadderPeaceID   = 4483
	iaGadderFightID   = 4484
	iaGadderWoundedID = 4485
	iaJuviFight1ID    = 4486
	iaJuviFight2ID    = 4487
	iaJuviPeace1ID    = 3694
	iaJuviPeace2ID    = 3695
	iaWiskitNPCID     = 4480
	iaIvanSpawnID     = 5053
	iaVeliafSpawnID   = 5048

	iaRubbleEntranceID   = 12746
	iaTrapdoorClosedID   = 12744
	iaTrapdoorOpenID     = 12745
	iaPileOfRubbleID     = 12747
	iaBrokenRoofID       = 12782
	iaRepairedRoofID     = 12783
	iaDamagedWallID      = 12787
	iaRepairedWallID     = 12786
	iaBrokenBoothID      = 12799
	iaWorkingBoothID     = 12798
	iaBrokenFurnaceID    = 12806
	iaRepairedFurnaceID  = 12807
	iaFuelledFurnaceID   = 12808
	iaWorkingFurnaceID   = 12809
	iaWoodenBoardsID     = 12773
	iaLibraryTrapdoorID  = 12763
	iaOpenChestID        = 12736
	iaRubblePileID       = 12749
	iaBrokenWallInnID    = 12737
	iaShopLadderUpID     = 12780
	iaShopLadderDownID   = 12781
	iaHideoutLadderID    = 12779
	iaLibraryLadderID    = 12764
	iaCaveEntranceTombID = 12770
	iaCoffinID           = 12802
	iaKeyholeID          = 12765
	iaBookcaseSevenID    = 12767
	iaBookcaseOtherID    = 12766
	iaPaterdomusWellID   = 3485

	iaBucketItemID        = 1925
	iaBucketRubbleItemID  = 7622
	iaSpadeItemID         = 952
	iaSwampPasteItemID    = 1941
	iaBronzeAxeItemID     = 1351
	iaRawMackerelItemID   = 353
	iaSteelBarItemID      = 2353
	iaCoalItemID          = 453
	iaSoftClayItemID      = 1761
	iaRopeItemID          = 954
	iaSilverBarItemID     = 2355
	iaMithrilBarItemID    = 2359
	iaSapphireItemID      = 1607
	iaCrateEmptyItemID    = 7630
	iaCrateFullItemID     = 7631
	iaLibraryKeyItemID    = 7632
	iaSleepingSevenItemID = 7633
	iaRodMouldItemID      = 7649
	iaSilvthrillRodItemID = 7637
	iaEnchantedRodItemID  = 7638
	iaRodOfIvandisItemID  = 7639
	iaGadderhammerItemID  = 7668
	iaSteelHelmItemID     = 1141
	iaSteelChainItemID    = 1105
	iaSteelLegsItemID     = 1069
	iaSilverSickleItemID  = 2961
	iaPlasterFragmentID   = 7628
	iaDustyScrollID       = 7629

	iaBitsAttr        = "quest.in_aid_of_the_myreque.bits"
	iaCrateAxesAttr   = "quest.in_aid_of_the_myreque.crate.axes"
	iaCrateFishAttr   = "quest.in_aid_of_the_myreque.crate.fish"
	iaCrateFishTypeAt = "quest.in_aid_of_the_myreque.crate.fishtype"
	iaCrateFishSetAt  = "quest.in_aid_of_the_myreque.fishtype.set"
	iaCrateTinderAttr = "quest.in_aid_of_the_myreque.crate.tinder"
	iaCrateRefusedAt  = "quest.in_aid_of_the_myreque.crate.refused"
	iaIvanFoodAttr    = "quest.in_aid_of_the_myreque.ivan.food"
	iaEncounterAttr   = "quest.in_aid_of_the_myreque.encounter"
	iaFightAttr       = "quest.in_aid_of_the_myreque.fight"

	iaBitAurelMet        = 1 << 0
	iaBitAurelAgain      = 1 << 1
	iaBitGadderTalked    = 1 << 2
	iaBitJuviTalked      = 1 << 3
	iaBitWiskitTalked    = 1 << 4
	iaBitMembersInformed = 1 << 5
	iaBitIvanHelm        = 1 << 6
	iaBitIvanBody        = 1 << 7
	iaBitIvanLegs        = 1 << 8
	iaBitIvanSickle      = 1 << 9
	iaBitRubble1         = 1 << 10
	iaBitRubble2         = 1 << 11
	iaBitRubble3         = 1 << 12
	iaBitVeliafHideout   = 1 << 13

	iaCrateAxesNeeded   = 10
	iaCrateFishNeeded   = 10
	iaCrateTinderNeeded = 3
	iaIvanFoodMax       = 15
	iaRewardXP          = 2000
)

var iaVeliafNPCIDs = map[int]bool{989: true, 5048: true, 15879: true, 15885: true}
var iaIvanNPCIDs = map[int]bool{
	4440: true, 4441: true, 5053: true, 9531: true, 9532: true,
	9533: true, 9534: true, 9535: true, 9536: true, 9631: true,
}
var iaGadderNPCIDs = map[int]bool{4483: true, 4484: true, 4485: true, 9635: true}
var iaWiskitNPCIDs = map[int]bool{4480: true, 9634: true}
var iaJuviPeacefulIDs = map[int]bool{3694: true, 3695: true}
var iaJuviFightIDs = map[int]bool{4486: true, 4487: true}
var iaRazvanGroupIDs = map[int]bool{4467: true, 4468: true, 4469: true}
var iaBurghGateIDs = map[int]bool{12816: true, 12817: true}
var iaHammerItemIDs = map[int]bool{2347: true, 2348: true}

var iaBasementRubbleIDs = []int{12812, 12813, 12814}
var iaNailItemIDs = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}
var iaSnailMeatIDs = map[int]bool{3369: true, 3371: true, 3373: true}
var iaCrateSnailIDs = map[int]bool{
	3363: true, 3365: true, 3367: true, 3369: true, 3371: true, 3373: true,
}
var iaIvanFoodIDs = map[int]bool{
	3381: true, 329: true, 2003: true, 3369: true, 3371: true, 3373: true,
}

// iaFoodItemIDs is any edible food the gate chest
// accepts (the wiki asks for "any food").
var iaFoodItemIDs = map[int]bool{
	315: true, 319: true, 325: true, 329: true, 333: true, 347: true,
	355: true, 361: true, 365: true, 373: true, 379: true, 385: true,
	2309: true, 2003: true, 1891: true, 2327: true, 2142: true,
	2140: true, 353: true, 3369: true, 3371: true, 3373: true,
}

var (
	iaVeliafHideoutTile   = game.Location{X: 3506, Y: 9837, Z: 0}
	iaVeliafStoreTile     = game.Location{X: 3515, Y: 3242, Z: 0}
	iaVeliafBasementTile  = game.Location{X: 3494, Y: 9628, Z: 0}
	iaRazvanTile          = game.Location{X: 3493, Y: 3235, Z: 0}
	iaCorneliusTile       = game.Location{X: 3495, Y: 3211, Z: 0}
	iaWiskitTile          = game.Location{X: 3512, Y: 3241, Z: 0}
	iaGadderTile          = game.Location{X: 3514, Y: 3241, Z: 0}
	iaPolmafiTile         = game.Location{X: 3509, Y: 9838, Z: 0}
	iaRadigadTile         = game.Location{X: 3508, Y: 9840, Z: 0}
	iaIvanTile            = game.Location{X: 3511, Y: 9841, Z: 0}
	iaDrezelTile          = game.Location{X: 3439, Y: 9896, Z: 0}
	iaSwampTrekTile       = game.Location{X: 2859, Y: 4564, Z: 0}
	iaCoffinRoomTile      = game.Location{X: 3505, Y: 9863, Z: 0}
	iaLibraryTile         = game.Location{X: 3355, Y: 9902, Z: 0}
	iaRoofTile            = game.Location{X: 3515, Y: 3240, Z: 2}
	iaShopWallTile        = game.Location{X: 3517, Y: 3238, Z: 0}
	iaBankWallTile        = game.Location{X: 3491, Y: 3211, Z: 0}
	iaBoothTile           = game.Location{X: 3494, Y: 3211, Z: 0}
	iaFurnaceTile         = game.Location{X: 3528, Y: 3210, Z: 0}
	iaEntranceTrapTile    = game.Location{X: 3490, Y: 3232, Z: 0}
	iaBasementLanding     = game.Location{X: 3494, Y: 9627, Z: 0}
	iaBasementPileTile    = game.Location{X: 3492, Y: 9627, Z: 0}
	iaBoardsTile          = game.Location{X: 3484, Y: 9832, Z: 0}
	iaLibraryTrapdoorTile = game.Location{X: 3441, Y: 9899, Z: 0}
)

var iaBasementRubbleTiles = []game.Location{
	{X: 3489, Y: 9627, Z: 0}, {X: 3491, Y: 9627, Z: 0}, {X: 3493, Y: 9627, Z: 0},
}

type inAidOfTheMyreque struct {
	rt        *runtime
	api       *plugins.Api
	quest     *Quest
	spawned   map[*game.Player]map[string]*game.NPC
	installed []plugins.GameObject
	objectsUp bool
}

// ---- small helpers ----

func (q *inAidOfTheMyreque) give(p *game.Player, itemID, amount int) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, itemID, amount)
	return true
}

func (q *inAidOfTheMyreque) hasBit(p *game.Player, bit int) bool {
	return p81Attr(p, iaBitsAttr)&bit != 0
}

func (q *inAidOfTheMyreque) setBit(p *game.Player, bit int) {
	p.SetAttribute(iaBitsAttr, p81Attr(p, iaBitsAttr)|bit)
}

func (q *inAidOfTheMyreque) advance(p *game.Player, stage int) {
	if q.quest.GetStage(p) >= stage {
		return
	}
	q.quest.SetStage(p, stage)
	q.applyStageSpawns(p)
}

func (q *inAidOfTheMyreque) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, iaPage, variant, nil)
}

func (q *inAidOfTheMyreque) hasHammer(p *game.Player) bool {
	for id := range iaHammerItemIDs {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *inAidOfTheMyreque) countNails(p *game.Player) int {
	total := 0
	if p.Inventory() != nil {
		for _, id := range iaNailItemIDs {
			total += p.Inventory().GetAmount(id)
		}
	}
	return total
}

func (q *inAidOfTheMyreque) removeNails(p *game.Player, amount int) {
	left := amount
	for _, id := range iaNailItemIDs {
		if left <= 0 || p.Inventory() == nil {
			return
		}
		take := min(p.Inventory().GetAmount(id), left)
		if take > 0 {
			p81Delete(p, id, take)
			left -= take
		}
	}
}

func (q *inAidOfTheMyreque) hasRepairKit(p *game.Player, planks, nails int) bool {
	return q.hasHammer(p) && p81Has(p, plankItemID, planks) &&
		q.countNails(p) >= nails
}

func (q *inAidOfTheMyreque) consumeRepair(p *game.Player, planks, nails int) bool {
	if !q.hasRepairKit(p, planks, nails) {
		return false
	}
	p81Delete(p, plankItemID, planks)
	q.removeNails(p, nails)
	return true
}

func (q *inAidOfTheMyreque) countFish(p *game.Player) int {
	total := 0
	if p.Inventory() != nil {
		total += p.Inventory().GetAmount(iaRawMackerelItemID)
		for id := range iaCrateSnailIDs {
			total += p.Inventory().GetAmount(id)
		}
	}
	return total
}

// hasPickaxe is any pickaxe the player can use, as
// Mining judges them (mining:best-pickaxe).
func (q *inAidOfTheMyreque) hasPickaxe(p *game.Player) bool {
	request := &mining.BestPickaxeRequest{Player: p}
	q.rt.emitEvent("mining:best-pickaxe", request)
	return request.Pickaxe != nil
}

func (q *inAidOfTheMyreque) wearingRod(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == iaRodOfIvandisItemID
}

var iaOwnTextNPCIDs = func() map[int]bool {
	out := map[int]bool{}
	for _, set := range []map[int]bool{
		iaVeliafNPCIDs, iaIvanNPCIDs, iaGadderNPCIDs, iaWiskitNPCIDs,
		iaJuviPeacefulIDs, iaJuviFightIDs,
	} {
		for id := range set {
			out[id] = true
		}
	}
	for _, id := range []int{
		iaAurelNPCID, iaFlorinNPCID, iaRazvanNPCID, iaCorneliusNPCID,
		iaPolmafiNPCID, iaRadigadNPCID, iaDrezelNPCID,
	} {
		out[id] = true
	}
	return out
}()

// iaHouseLocationNames is the native POH_HOUSE_LOCATION
// enum order.
var iaHouseLocationNames = map[int]string{
	1: "Rimmington", 2: "Taverley", 3: "Pollnivneach", 8: "Hosidius",
	4: "Rellekka", 13: "Aldarin", 5: "Brimhaven", 6: "Yanille",
	9: "Prifddinas",
}

func iaPlayerHouseLocation(p *game.Player) string {
	if save, ok := p.GetAttribute("construction:house").(map[string]any); ok {
		if name, ok := iaHouseLocationNames[attrInt(save["location"])]; ok {
			return name
		}
	}
	return "Rimmington"
}

// fillTranscriptText fills the wiki transcript's prose
// placeholders with live values (npc-dialogue:line).
func (q *inAidOfTheMyreque) fillTranscriptText(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !iaOwnTextNPCIDs[event.NPCID] {
		return
	}
	// The crate handout with a full inventory: drop the
	// follow-up line and clear the refusal flag.
	if event.Text == "There you go. You can put them in that." &&
		p81Attr(p, iaCrateRefusedAt) != 0 {
		p.SetAttribute(iaCrateRefusedAt, 0)
		event.Skip = true
		return
	}
	text := event.Text
	if strings.Contains(text, "[He/She]") {
		pronoun := "He"
		if p.Appearance() != nil && !p.Appearance().IsMale() {
			pronoun = "She"
		}
		text = strings.ReplaceAll(text, "[He/She]", pronoun)
	}
	if strings.Contains(strings.ToLower(text), "[player name]") {
		text = replaceFoldAll(text, "[player name]", p.GetDisplayName())
	}
	if strings.Contains(text, "[citizen name]") {
		name := q.rt.npcDefinitionName(event.NPCID, p)
		if name == "" {
			name = "Citizen"
		}
		text = strings.ReplaceAll(text, "[citizen name]", name)
	}
	if strings.Contains(text, "[location of player-owned house]") {
		text = strings.ReplaceAll(text,
			"[location of player-owned house]", iaPlayerHouseLocation(p))
	}
	event.Text = text
}

// replaceFoldAll is a case-insensitive ReplaceAll.
func replaceFoldAll(text, old, replacement string) string {
	lower := strings.ToLower(text)
	needle := strings.ToLower(old)
	var out strings.Builder
	for {
		index := strings.Index(lower, needle)
		if index < 0 {
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:index])
		out.WriteString(replacement)
		text = text[index+len(old):]
		lower = lower[index+len(old):]
	}
}

// ---- spawns ----

func (q *inAidOfTheMyreque) spawnKey(p *game.Player, key string, npcID int, tile game.Location) {
	// Load-test bots run every login hook; never give
	// them owner-only quest NPCs.
	if p == nil || p.IsPlayerBot() {
		return
	}
	if q.spawned == nil {
		q.spawned = map[*game.Player]map[string]*game.NPC{}
	}
	byKey := q.spawned[p]
	if byKey == nil {
		byKey = map[string]*game.NPC{}
		q.spawned[p] = byKey
	}
	if existing := byKey[key]; existing != nil {
		if existing.ID == npcID && existing.Location() == tile {
			return
		}
		q.api.RemoveNpc(existing)
		delete(byKey, key)
	}
	if npc := p81SpawnOwner(q.api, npcID, tile, p); npc != nil {
		byKey[key] = npc
	}
}

func (q *inAidOfTheMyreque) despawnKey(p *game.Player, key string) {
	byKey := q.spawned[p]
	npc := byKey[key]
	if npc == nil {
		return
	}
	q.api.RemoveNpc(npc)
	delete(byKey, key)
}

func (q *inAidOfTheMyreque) despawnAll(p *game.Player) {
	for _, npc := range q.spawned[p] {
		q.api.RemoveNpc(npc)
	}
	delete(q.spawned, p)
}

// applyStageSpawns ensures exactly the static quest
// NPCs the current stage needs are present.
func (q *inAidOfTheMyreque) applyStageSpawns(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := q.quest.GetStage(p)
	// Veliaf in the Hollows hideout at the start and
	// again before the escort.
	if stage < iaStageStarted ||
		(stage >= iaStageVeliafStore && stage < iaStageDrezel) {
		q.spawnKey(p, "veliaf_old", iaVeliafSpawnID, iaVeliafHideoutTile)
	} else {
		q.despawnKey(p, "veliaf_old")
	}
	if stage >= iaStageFoodPlaced && stage < iaStageStoreAgreed {
		q.spawnKey(p, "razvan", iaRazvanNPCID, iaRazvanTile)
	} else {
		q.despawnKey(p, "razvan")
	}
	if stage >= iaStageCrateHanded && stage < iaStageComplete {
		q.spawnKey(p, "cornelius", iaCorneliusNPCID, iaCorneliusTile)
	} else {
		q.despawnKey(p, "cornelius")
	}
	// The blood-tithe scene in the general store.
	if stage >= iaStageGadderanks && stage < iaStageFight {
		q.spawnKey(p, "gad_peace", iaGadderPeaceID, iaGadderTile)
		q.spawnKey(p, "juv_peace1", iaJuviPeace1ID, game.Location{X: 3513, Y: 3241, Z: 0})
		q.spawnKey(p, "juv_peace2", iaJuviPeace2ID, game.Location{X: 3513, Y: 3242, Z: 0})
		q.spawnKey(p, "wiskit", iaWiskitNPCID, iaWiskitTile)
	} else {
		q.despawnKey(p, "gad_peace")
		q.despawnKey(p, "juv_peace1")
		q.despawnKey(p, "juv_peace2")
		if stage < iaStageGadderanks || stage >= iaStageDrezel {
			q.despawnKey(p, "wiskit")
		}
	}
	// The fight itself (re-spawns whatever has not died
	// yet after a login).
	if stage == iaStageFight {
		deaths := p81Attr(p, iaFightAttr)
		q.spawnKey(p, "gad_fight", iaGadderFightID, iaGadderTile)
		if deaths < 1 {
			q.spawnKey(p, "juv_fight1", iaJuviFight1ID, game.Location{X: 3512, Y: 3242, Z: 0})
		}
		if deaths < 2 {
			q.spawnKey(p, "juv_fight2", iaJuviFight2ID, game.Location{X: 3514, Y: 3242, Z: 0})
		}
	} else {
		q.despawnKey(p, "gad_fight")
		q.despawnKey(p, "juv_fight1")
		q.despawnKey(p, "juv_fight2")
	}
	if stage >= iaStageWounded && stage < iaStageGadderDead {
		q.spawnKey(p, "gad_wounded", iaGadderWoundedID, iaGadderTile)
	} else {
		q.despawnKey(p, "gad_wounded")
	}
	if stage >= iaStageGadderDead && stage < iaStageVeliafStore {
		q.spawnKey(p, "veliaf_store", iaVeliafSpawnID, iaVeliafStoreTile)
	} else {
		q.despawnKey(p, "veliaf_store")
	}
	// The Myreque, back in the Hollows for the escort.
	if stage >= iaStageVeliafStore && stage < iaStageDrezel {
		q.spawnKey(p, "polmafi", iaPolmafiNPCID, iaPolmafiTile)
		q.spawnKey(p, "radigad", iaRadigadNPCID, iaRadigadTile)
		q.spawnKey(p, "ivan", iaIvanSpawnID, iaIvanTile)
	} else {
		q.despawnKey(p, "polmafi")
		q.despawnKey(p, "radigad")
		q.despawnKey(p, "ivan")
	}
	// The escort ambush (only after it has started).
	if stage == iaStageEscort {
		deaths := p81Attr(p, iaEncounterAttr)
		if deaths < 1 {
			q.spawnKey(p, "escort1", iaJuviFight1ID, game.Location{X: 2855, Y: 4560, Z: 0})
		}
		if deaths < 2 {
			q.spawnKey(p, "escort2", iaJuviFight2ID, game.Location{X: 2863, Y: 4568, Z: 0})
		}
	} else {
		q.despawnKey(p, "escort1")
		q.despawnKey(p, "escort2")
	}
	// Drezel receives Ivan and stays in the temple
	// afterwards (the lost-library-key recovery page is
	// only reachable if he remains present).
	if stage >= iaStageDrezel {
		q.spawnKey(p, "drezel", iaDrezelNPCID, iaDrezelTile)
	} else {
		q.despawnKey(p, "drezel")
	}
	// Veliaf at the new Burgh de Rott hideout for the
	// rod hand-in and afterwards.
	if stage >= iaStageComplete {
		q.despawnKey(p, "veliaf_old")
		q.despawnKey(p, "veliaf_store")
		q.spawnKey(p, "veliaf_base", iaVeliafSpawnID, iaVeliafBasementTile)
	} else if stage >= iaStageHideoutTalk {
		q.spawnKey(p, "veliaf_base", iaVeliafSpawnID, iaVeliafBasementTile)
	} else {
		q.despawnKey(p, "veliaf_base")
	}
}

// ---- runtime quest scenery ----

func (q *inAidOfTheMyreque) registerObject(objectID int, tile game.Location) {
	object := game.NewGameObject(objectID, tile, 10, 0, nil)
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
	q.installed = append(q.installed, object)
}

func (q *inAidOfTheMyreque) installedAt(objectID int, tile game.Location) bool {
	for _, object := range q.installed {
		if object.ID() == objectID && object.Location() == tile {
			return true
		}
	}
	return false
}

func (q *inAidOfTheMyreque) installQuestObjects() {
	if q.objectsUp {
		return
	}
	q.objectsUp = true
	q.registerObject(iaRubbleEntranceID, iaEntranceTrapTile)
	for index, id := range iaBasementRubbleIDs {
		q.registerObject(id, iaBasementRubbleTiles[index])
	}
	q.registerObject(iaBrokenRoofID, iaRoofTile)
	q.registerObject(iaDamagedWallID, iaShopWallTile)
	q.registerObject(iaDamagedWallID, iaBankWallTile)
	q.registerObject(iaBrokenBoothID, iaBoothTile)
	q.registerObject(iaBrokenFurnaceID, iaFurnaceTile)
	q.registerObject(iaWoodenBoardsID, iaBoardsTile)
}

// swapObject replaces one installed object with the
// repaired/next-state id.
func (q *inAidOfTheMyreque) swapObject(oldID, newID int, tile game.Location) {
	q.removeInstalled(oldID, tile)
	q.registerObject(newID, tile)
}

func (q *inAidOfTheMyreque) removeInstalled(objectID int, tile game.Location) {
	kept := q.installed[:0]
	for _, object := range q.installed {
		if object.ID() == objectID && object.Location() == tile {
			if manager := q.api.GetObjectManager(); manager != nil {
				manager.Deregister(object, true)
			}
			continue
		}
		kept = append(kept, object)
	}
	q.installed = kept
}

// ---- requirements ----

var iaRequiredQuests = []struct{ key, name string }{
	{"in_search_of_the_myreque", "In Search of the Myreque"},
	{"nature_spirit", "Nature Spirit"},
	{"priest_in_peril", "Priest in Peril"},
	{"the_restless_ghost", "The Restless Ghost"},
}

var iaRequiredSkills = []struct {
	skill, level int
	label        string
}{
	{game.SkillCrafting, 25, "Crafting"},
	{game.SkillMining, 15, "Mining"},
	{game.SkillMagic, 7, "Magic"},
	{game.SkillAgility, 25, "Agility"},
}

func (q *inAidOfTheMyreque) questComplete(p *game.Player, key string) bool {
	quest := q.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

func (q *inAidOfTheMyreque) meetsRequirements(p *game.Player) bool {
	for _, requirement := range iaRequiredQuests {
		if !q.questComplete(p, requirement.key) {
			return false
		}
	}
	for _, entry := range iaRequiredSkills {
		if p.Skills().MaxLevel(entry.skill) < entry.level {
			return false
		}
	}
	return true
}

func (q *inAidOfTheMyreque) requirementsMessage(p *game.Player) {
	for _, requirement := range iaRequiredQuests {
		if !q.questComplete(p, requirement.key) {
			p.SendMessage("You must have completed " + requirement.name +
				" to start this quest.")
		}
	}
	for _, entry := range iaRequiredSkills {
		if p.Skills().MaxLevel(entry.skill) < entry.level {
			p.SendMessage("You need " + itoa(entry.level) + " " +
				entry.label + " to start this quest.")
		}
	}
}

// ---- journal and rewards ----

func (q *inAidOfTheMyreque) crateProgressLines(p *game.Player) []string {
	fishName := "raw mackerel"
	if p81Attr(p, iaCrateFishTypeAt) == 1 {
		fishName = "snail meat"
	}
	return []string{
		"Bronze axes: " + itoa(p81Attr(p, iaCrateAxesAttr)) + "/" + itoa(iaCrateAxesNeeded),
		fishName + ": " + itoa(p81Attr(p, iaCrateFishAttr)) + "/" + itoa(iaCrateFishNeeded),
		"Tinderboxes: " + itoa(p81Attr(p, iaCrateTinderAttr)) + "/" + itoa(iaCrateTinderNeeded),
	}
}

func (q *inAidOfTheMyreque) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= iaStageComplete {
		return []string{
			"<str>Veliaf asked me to help the Myreque find a new home in</str>",
			"<str>Burgh de Rott. I cleared the inn cellar, repaired and</str>",
			"<str>stocked the general store and bank, and lit the furnace.</str>",
			"<str>We defeated Gadderanks and his juvinates, and I escorted</str>",
			"<str>Ivan to Paterdomus, where Drezel gave me the library key.</str>",
			"<str>I made the Rod of Ivandis and gave it to Veliaf.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Veliaf Hurtz</col>",
			"in the <col=800000>Myreque Hideout</col> beneath the Canifis pub.",
			"",
			"I have completed In Search of the Myreque, Nature Spirit,",
			"Priest in Peril and The Restless Ghost, with 25 Crafting,",
			"15 Mining, 7 Magic and 25 Agility.",
		}
	}
	lines := []string{
		"<str>Veliaf asked me to find a new base for the Myreque in</str>",
		"<str>Burgh de Rott and to win over the townspeople.</str>",
		"",
	}
	switch {
	case stage < iaStageFoodPlaced:
		lines = append(lines, "I should travel to <col=800000>Burgh de Rott</col> south of Mort'ton.")
	case stage < iaStageToldInn:
		lines = append(lines, "The gate is barred. I need a citizen to talk to me about the town.")
	case stage < iaStageCellarCleared:
		lines = append(lines, "I need to clear the <col=800000>rubble</col> out of the inn cellar.")
	case stage < iaStageCrateHanded:
		lines = append(lines, "I am helping <col=800000>Aurel</col> fix up the general store.")
		if stage >= iaStageCrateGiven {
			lines = append(lines, "The crate needs:")
			lines = append(lines, q.crateProgressLines(p)...)
		}
	case stage < iaStageBanker:
		lines = append(lines, "I am repairing the <col=800000>bank</col> in Burgh de Rott.")
	case stage < iaStageFurnaceLit:
		lines = append(lines, "I am repairing and lighting the <col=800000>furnace</col>.")
	case stage < iaStageGadderDead:
		lines = append(lines,
			"Gadderanks is taking a blood tithe from Burgh de Rott.",
			"I should defend the town.")
	case stage < iaStageHideoutTalk:
		lines = append(lines, "I should speak with <col=800000>Veliaf</col> and return to the hideout.")
	case stage < iaStageDrezel:
		lines = append(lines, "I am escorting <col=800000>Ivan Strom</col> to Paterdomus.")
	case stage < iaStageLibraryOpen:
		lines = append(lines, "I should ask <col=800000>Drezel</col> about Ivandis' tomb.")
	case stage < iaStageBoardsRemoved:
		lines = append(lines, "I should search the <col=800000>library</col> under Paterdomus.")
	case stage < iaStageRodBlessed:
		lines = append(lines, "I am recreating the <col=800000>Rod of Ivandis</col> from the tomb.")
	case stage < iaStageComplete:
		lines = append(lines, "I should give the <col=800000>Rod of Ivandis</col> to Veliaf in Burgh de Rott.")
	}
	return lines
}

var iaRewardSkills = []struct {
	skill int
	label string
}{
	{game.SkillAttack, "Attack"},
	{game.SkillStrength, "Strength"},
	{game.SkillCrafting, "Crafting"},
	{game.SkillDefence, "Defence"},
}

func (q *inAidOfTheMyreque) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	if opts.experience() {
		for _, reward := range iaRewardSkills {
			p.Skills().AddExperiences(reward.skill, iaRewardXP)
		}
	}
	// Completion does not run advance(), so sync spawns
	// here: the hideout and store copies go, the Burgh
	// cellar Veliaf stays for the post-quest talk.
	q.applyStageSpawns(p)
}

// ---- dialogue conditions ----

func (q *inAidOfTheMyreque) crateFilledCount(p *game.Player) int {
	return p81Attr(p, iaCrateAxesAttr) + p81Attr(p, iaCrateFishAttr) +
		p81Attr(p, iaCrateTinderAttr)
}

func (q *inAidOfTheMyreque) crateComplete(p *game.Player) bool {
	return p81Attr(p, iaCrateAxesAttr) >= iaCrateAxesNeeded &&
		p81Attr(p, iaCrateFishAttr) >= iaCrateFishNeeded &&
		p81Attr(p, iaCrateTinderAttr) >= iaCrateTinderNeeded
}

func (q *inAidOfTheMyreque) resetCrate(p *game.Player) {
	p.SetAttribute(iaCrateAxesAttr, 0)
	p.SetAttribute(iaCrateFishAttr, 0)
	p.SetAttribute(iaCrateTinderAttr, 0)
}

func (q *inAidOfTheMyreque) ivanHasSteel(p *game.Player) bool {
	return q.hasBit(p, iaBitIvanHelm) && q.hasBit(p, iaBitIvanBody) &&
		q.hasBit(p, iaBitIvanLegs)
}

func (q *inAidOfTheMyreque) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID, stage := event.Player, event.NpcID, q.quest.GetStage(event.Player)
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	answer := p81Answer
	switch event.StepID {
	// Repairs.
	case "36z-of", "kBrHJW", "CX67v-": // missing items
		return answer(!q.hasRepairKit(p, 3, 12))
	case "QvHBD5", "JHVR_s", "5z92aE": // has items
		return answer(q.hasRepairKit(p, 3, 12))
	case "kpavfL": // booth, missing items
		return answer(!q.hasRepairKit(p, 2, 8) || !has(iaSwampPasteItemID))
	case "kwODKc": // furnace hole, missing items
		return answer(!q.hasHammer(p) || !p81Has(p, iaSteelBarItemID, 2))
	case "EEIDrs": // booth
		return answer(q.hasRepairKit(p, 2, 8) && has(iaSwampPasteItemID))
	case "h2dEwU": // furnace hole
		return answer(q.hasHammer(p) && p81Has(p, iaSteelBarItemID, 2))
	case "qRh9jX":
		return answer(!has(iaCoalItemID))
	case "6cW9G2":
		return answer(has(iaCoalItemID))
	case "iGHWLk":
		return answer(!has(tinderboxItemID))
	case "hnlXcN":
		return answer(has(tinderboxItemID))
	// Crate state.
	case "kiuzfV":
		return answer(q.crateFilledCount(p) == 0)
	case "0xNk84":
		return answer(q.crateComplete(p))
	case "1ERwdb":
		return answer(q.crateFilledCount(p) > 0 && !q.crateComplete(p))
	case "q11mmS":
		return answer(stage < iaStageCrateHanded)
	case "0EKc0N":
		return answer(stage >= iaStageCrateHanded)
	// Aurel's talk branches.
	case "UXJgpJ":
		return answer(!q.hasBit(p, iaBitAurelMet))
	case "_npW-_":
		return answer(q.hasBit(p, iaBitAurelMet))
	case "tg-CGu":
		return answer(stage >= iaStageWallFixed && !q.hasBit(p, iaBitAurelAgain))
	case "otUEZ9":
		return answer(stage >= iaStageWallFixed && q.hasBit(p, iaBitAurelAgain))
	case "4l7-ER":
		return answer(stage >= iaStageCrateHanded)
	case "I7YCBd":
		return answer(stage < iaStageStoreAgreed)
	case "LaTy2V":
		return answer(stage >= iaStageStoreAgreed && stage < iaStageWallFixed)
	case "Dc8raD":
		return answer(stage >= iaStageWallFixed)
	case "JUDmdl":
		return answer(stage >= iaStageCellarCleared && stage < iaStageStoreAgreed)
	case "p6H5tu":
		return answer(stage >= iaStageStoreAgreed)
	case "J1ZK_f":
		return answer(stage < iaStageWallFixed)
	case "A1yJWY":
		return answer(stage >= iaStageWallFixed && stage < iaStageCrateGiven)
	case "IWXcv-":
		return answer(stage >= iaStageCrateGiven)
	case "FKIrpJ":
		return answer(stage < iaStageWallFixed)
	case "z5DSgt":
		return answer(stage >= iaStageWallFixed)
	// Bank.
	case "cv08Lr":
		return answer(stage < iaStageBanker)
	case "Ku941Z":
		return answer(stage < iaStageBoothFixed)
	case "lUjsKV", "R_OWWb":
		return answer(stage >= iaStageBoothFixed && stage < iaStageBankWallFixed)
	case "XNcdpB", "A9Xs3G":
		return answer(stage >= iaStageBankWallFixed)
	// Gadderanks.
	case "c4DZLI":
		return answer(!q.hasBit(p, iaBitGadderTalked))
	case "4mjtys":
		return answer(q.hasBit(p, iaBitGadderTalked))
	case "a-RBs3":
		return answer(!q.hasBit(p, iaBitJuviTalked))
	case "dV-Otl":
		return answer(q.hasBit(p, iaBitJuviTalked))
	case "K_irY5", "DVPoL8":
		return answer(npcID == iaAurelNPCID)
	case "-zGBqj", "Wirdep":
		return answer(npcID != iaAurelNPCID)
	// Citizens' "What do you do here?" lines.
	case "Cd-uBv":
		return answer(npcID == iaFlorinNPCID)
	case "YkY6P5":
		return answer(iaRazvanGroupIDs[npcID])
	case "QgfxfQ":
		return answer(false)
	case "LI091z":
		return answer(npcID == iaElisabetaNPCID)
	case "MOCofG":
		return answer(npcID == iaTeodorNPCID)
	case "W7PXmc":
		return answer(npcID == iaAurelNPCID)
	case "DFVOiZ":
		return answer(npcID == iaCorneliusNPCID)
	case "pSicFq":
		return answer(npcID == iaGabrielaNPCID)
	// Myreque hideout.
	case "KOQqfF": // Veliaf speaking again
		return answer(true)
	case "PUItB3":
		return answer(q.hasBit(p, iaBitVeliafHideout))
	case "ozeyLw", "M-pMre", "RRQbon", "lcbila":
		return answer(!q.hasBit(p, iaBitMembersInformed))
	case "bj6iRI", "OawSE5", "VOV-Bw", "7S1TlN":
		return answer(q.hasBit(p, iaBitMembersInformed))
	case "_MNE1A": // pet follower: not modelled
		return answer(false)
	// Ivan supplies.
	case "dTqNhq", "s-QcHN":
		return answer(true)
	case "yx_fD0":
		return answer(!q.ivanHasSteel(p))
	case "3Afh_y":
		return answer(q.ivanHasSteel(p))
	case "h_id_c":
		return answer(p81Attr(p, iaIvanFoodAttr) < iaIvanFoodMax)
	case "8w23PY":
		return answer(p81Attr(p, iaIvanFoodAttr) >= iaIvanFoodMax)
	// Escort.
	case "4TpgGc": // short route
		return answer(true)
	case "SSTgQ7", "zTSrDo":
		return answer(false)
	// Drezel's lost-library-key recovery (post-quest).
	case "P91CrU":
		return answer(q.quest.IsComplete(p) && !has(iaLibraryKeyItemID))
	// Aurel's lost-Gadderhammer recovery page.
	case "HxmbYb":
		return answer(!p81Has(p, coinsItemID, 3000))
	case "Z1JkRV":
		return answer(p81Has(p, coinsItemID, 3000))
	// Ivandis rod states.
	case "VJNcJx", "NqM8Y3":
		return answer(has(iaSilvthrillRodItemID))
	case "l6rC-6", "ymxsId", "38l0pm":
		return answer(has(iaEnchantedRodItemID))
	case "gmv8V1":
		return answer(has(iaSilvthrillRodItemID))
	case "_YvKq_":
		return answer(has(iaRopeItemID))
	case "uxovdc":
		return answer(!has(iaRopeItemID))
	case "RaJqfs":
		return answer(q.wearingRod(p))
	case "io8V2U":
		return answer(!q.wearingRod(p))
	}
	return nil
}

// handleChosenCondition runs the chosen-condition side
// effects (npc-dialogue:condition).
func (q *inAidOfTheMyreque) handleChosenCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "QvHBD5": // roof fixed
		if q.consumeRepair(p, 3, 12) {
			q.swapObject(iaBrokenRoofID, iaRepairedRoofID, iaRoofTile)
			q.advance(p, iaStageRoofFixed)
		}
	case "JHVR_s": // shop wall fixed
		if q.consumeRepair(p, 3, 12) {
			q.swapObject(iaDamagedWallID, iaRepairedWallID, iaShopWallTile)
			q.advance(p, iaStageWallFixed)
		}
	case "EEIDrs": // booth fixed
		if q.hasRepairKit(p, 2, 8) && p81Has(p, iaSwampPasteItemID, 1) {
			p81Delete(p, plankItemID, 2)
			q.removeNails(p, 8)
			p81Delete(p, iaSwampPasteItemID, 1)
			q.removeInstalled(iaBrokenBoothID, iaBoothTile)
			q.advance(p, iaStageBoothFixed)
		}
	case "5z92aE": // bank wall fixed
		if q.consumeRepair(p, 3, 12) {
			q.swapObject(iaDamagedWallID, iaRepairedWallID, iaBankWallTile)
			q.advance(p, iaStageBankWallFixed)
		}
	case "h2dEwU": // furnace hole fixed
		if q.hasHammer(p) && p81Has(p, iaSteelBarItemID, 2) {
			p81Delete(p, iaSteelBarItemID, 2)
			q.swapObject(iaBrokenFurnaceID, iaRepairedFurnaceID, iaFurnaceTile)
			q.advance(p, iaStageFurnaceFixed)
		}
	case "6cW9G2": // furnace fuelled
		if p81Has(p, iaCoalItemID, 1) {
			p81Delete(p, iaCoalItemID, 1)
			q.swapObject(iaRepairedFurnaceID, iaFuelledFurnaceID, iaFurnaceTile)
			q.advance(p, iaStageFurnaceFuelled)
		}
	case "hnlXcN": // furnace lit
		if p81Has(p, tinderboxItemID, 1) {
			q.swapObject(iaFuelledFurnaceID, iaWorkingFurnaceID, iaFurnaceTile)
			q.lightFurnaceCutscene(p)
		}
	case "A1yJWY": // after fixing, first time asking
		alreadyHasCrate := p81Has(p, iaCrateEmptyItemID, 1) ||
			p81Has(p, iaCrateFullItemID, 1)
		if !alreadyHasCrate {
			if !q.give(p, iaCrateEmptyItemID, 1) {
				// Full inventory: stay at 160 so the
				// offer can be retried.
				p.SetAttribute(iaCrateRefusedAt, 1)
				return
			}
			q.resetCrate(p)
		}
		p.SetAttribute(iaCrateRefusedAt, 0)
		if p81Attr(p, iaCrateFishSetAt) == 0 {
			// The store alternates between raw mackerel
			// and snail meat per player.
			fishType := 0
			if rand.Float64() >= 0.5 {
				fishType = 1
			}
			p.SetAttribute(iaCrateFishTypeAt, fishType)
			p.SetAttribute(iaCrateFishSetAt, 1)
		}
		q.advance(p, iaStageCrateGiven)
	case "RRQbon", "lcbila": // Polmafi/Radigad told first
		q.setBit(p, iaBitMembersInformed)
		if stage := q.quest.GetStage(p); stage >= iaStageVeliafStore &&
			stage < iaStageHideoutTalk {
			q.advance(p, iaStageHideoutTalk)
		}
	case "c4DZLI":
		q.setBit(p, iaBitGadderTalked)
	case "a-RBs3":
		q.setBit(p, iaBitJuviTalked)
	case "UXJgpJ":
		q.setBit(p, iaBitAurelMet)
	case "tg-CGu":
		q.setBit(p, iaBitAurelAgain)
	}
}

// handleDialogueAction runs the action/message step
// side effects (npc-dialogue:action).
func (q *inAidOfTheMyreque) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "jbm4VZ": // Florin throws something
	case "xw81NT": // plaster fragment found
		q.give(p, iaPlasterFragmentID, 1)
	case "NMW9RQ": // dusty scroll found
		q.give(p, iaDustyScrollID, 1)
	case "3SyWCq": // one vampyre down
		p.SendMessage("Veliaf: Fear not my friend! I will come to your aid!")
	case "GHoygq": // Gadderanks passes away
		q.despawnKey(p, "gad_wounded")
	case "p2YbVD": // Gadderanks and the juvinates attack
		event.Handled = true
		event.End = true
		q.despawnKey(p, "gad_peace")
		q.despawnKey(p, "juv_peace1")
		q.despawnKey(p, "juv_peace2")
		p.SetAttribute(iaFightAttr, 0)
		q.advance(p, iaStageFight)
	case "G9lEti": // Aurel gives the Gadderhammer
		if !p81Has(p, iaGadderhammerItemID, 1) {
			q.give(p, iaGadderhammerItemID, 1)
		}
		q.advance(p, iaStageGadderDead)
	case "6qLnJV": // buy back a lost Gadderhammer
		if !p81Has(p, coinsItemID, 3000) {
			return
		}
		if !p81Has(p, iaGadderhammerItemID, 1) && p81FreeSlots(p) < 1 &&
			p.Inventory().GetAmount(coinsItemID) > 3000 {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p81Delete(p, coinsItemID, 3000)
		if !p81Has(p, iaGadderhammerItemID, 1) {
			q.give(p, iaGadderhammerItemID, 1)
		}
	case "OCv2XT": // Veliaf heads back to the Hollows
		q.advance(p, iaStageVeliafStore)
	case "rqRnfa": // Cornelius becomes the banker
		q.swapObject(iaBrokenBoothID, iaWorkingBoothID, iaBoothTile)
		q.advance(p, iaStageBanker)
	case "LM3qbj": // "Aurel gives you a crate."
		if p81Attr(p, iaCrateRefusedAt) != 0 {
			event.Handled = true
		}
	case "UsJ9P-": // full crate handed to Aurel
		if p81Has(p, iaCrateFullItemID, 1) {
			p81Delete(p, iaCrateFullItemID, 1)
		} else if p81Has(p, iaCrateEmptyItemID, 1) {
			p81Delete(p, iaCrateEmptyItemID, 1)
		}
		q.advance(p, iaStageCrateHanded)
	case "fTKBGC", "B_kRtc": // Drezel gives the key
		// A full bag must not consume the key branch.
		if !p81Has(p, iaLibraryKeyItemID, 1) &&
			!q.give(p, iaLibraryKeyItemID, 1) {
			return
		}
		q.advance(p, iaStageLibraryKey)
	case "7Z6IoI": // Drezel's library-key recovery
		if !p81Has(p, iaLibraryKeyItemID, 1) && q.quest.IsComplete(p) {
			q.give(p, iaLibraryKeyItemID, 1)
		}
	case "3xpYaZ": // key in the keyhole
		q.openLibraryTrapdoor(p)
	case "l-COOf": // the escort route choice
		q.startEscort(p)
	case "ruxiLW": // the rod handed to Veliaf
		if p81Has(p, iaRodOfIvandisItemID, 1) {
			p81Delete(p, iaRodOfIvandisItemID, 1)
		}
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
		q.applyStageSpawns(p)
	}
}

func (q *inAidOfTheMyreque) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	switch {
	case event.Option == "Are there any 'out of the way' places here?" &&
		stage >= iaStageFoodPlaced && stage < iaStageToldInn:
		q.advance(p, iaStageToldInn)
	case event.Option == "I'd like to help fix up the town." &&
		stage >= iaStageCellarCleared && stage < iaStageStoreAgreed:
		q.advance(p, iaStageStoreAgreed)
	case event.Option == "What should I do now?" &&
		stage >= iaStageCrateGiven && stage < iaStageCrateHanded &&
		!p81Has(p, iaCrateEmptyItemID, 1) && !p81Has(p, iaCrateFullItemID, 1):
		// Ask Aurel what to do now for another crate.
		itemID := iaCrateEmptyItemID
		if q.crateComplete(p) {
			itemID = iaCrateFullItemID
		}
		if q.give(p, itemID, 1) {
			p.SendMessage("Aurel gives you another crate.")
		}
	}
}

func (q *inAidOfTheMyreque) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != iaStartHook || !iaVeliafNPCIDs[event.NPCID] {
		return
	}
	p := event.Player
	if q.quest.GetStage(p) != 0 {
		return
	}
	if !q.meetsRequirements(p) {
		q.requirementsMessage(p)
		return
	}
	q.advance(p, iaStageStarted)
}

// ---- Talk-to handlers (the quest's cast) ----

// inSearchActive: while In Search of the Myreque runs,
// its own Veliaf conversation must win.
func (q *inAidOfTheMyreque) inSearchActive(p *game.Player) bool {
	quest := q.rt.questByKey("in_search_of_the_myreque")
	if quest == nil {
		return false
	}
	stage := quest.GetStage(p)
	return stage >= 1 && stage < myrequeStageComplete
}

// tasteNeedsVeliafRod: A Taste of Hope needs its
// canonical Veliaf rod hand-over (unported; fails
// closed to false, as upstream with the quest absent).
func (q *inAidOfTheMyreque) tasteNeedsVeliafRod(p *game.Player) bool {
	request := map[string]any{"player": p, "needsRod": false}
	q.rt.emitEvent("taste-of-hope:needs-veliaf-rod", request)
	needs, _ := request["needsRod"].(bool)
	return needs
}

func (q *inAidOfTheMyreque) talkVeliaf(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !iaVeliafNPCIDs[event.NpcID] {
		return false
	}
	p, npcID := event.Player, event.NpcID
	stage := q.quest.GetStage(p)
	if q.quest.IsComplete(p) {
		if q.tasteNeedsVeliafRod(p) {
			return false
		}
		// The page has no post-quest variant; greet with
		// the final conversation's opening line only.
		q.rt.startTranscriptSelect(p, npcID, iaPage,
			"rod-of-ivandis-talking-to-veliaf-with-the-finalized-rod", event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 1 {
					return steps[:1]
				}
				return steps
			})
		return true
	}
	if stage == 0 {
		if q.inSearchActive(p) {
			return false
		}
		if !q.meetsRequirements(p) {
			q.requirementsMessage(p)
			return true
		}
		q.play(p, npcID, "the-myreque-s-job-offer-veliaf-hurtz")
		return true
	}
	switch {
	case stage < iaStageGadderDead:
		q.play(p, npcID, "the-myreque-s-job-offer-veliaf-hurtz")
	case stage < iaStageVeliafStore:
		q.play(p, npcID, "gadderanks-arrives-at-burgh-de-rott-at-the-general-store-veliaf")
	case stage < iaStageHideoutTalk:
		q.play(p, npcID, "at-the-myreque-hideout")
		q.setBit(p, iaBitVeliafHideout)
		q.advance(p, iaStageHideoutTalk)
	case stage < iaStageDrezel:
		q.play(p, npcID, "at-the-myreque-hideout-veliaf")
	case stage < iaStageBoardsRemoved:
		q.play(p, npcID, "rod-of-ivandis-at-the-new-myreque-hideout-veliaf-before-finding-the-tomb")
	case stage < iaStageMould:
		q.play(p, npcID, "rod-of-ivandis-at-the-new-myreque-hideout-veliaf-after-finding-the-tomb")
	case stage < iaStageRodEnchanted:
		q.play(p, npcID, "rod-of-ivandis-at-the-new-myreque-hideout-veliaf-after-making-a-mould")
	case stage < iaStageRodBlessed || !p81Has(p, iaRodOfIvandisItemID, 1):
		q.play(p, npcID, "rod-of-ivandis-at-the-new-myreque-hideout-veliaf-after-making-a-silvthrill-rod")
	default:
		q.play(p, npcID, "rod-of-ivandis-talking-to-veliaf-with-the-finalized-rod")
	}
	return true
}

func (q *inAidOfTheMyreque) talkAurel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaAurelNPCID {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageCellarCleared {
		return false
	}
	if stage >= iaStageGadderDead {
		variant := "standard-dialogue"
		if !p81Has(p, iaGadderhammerItemID, 1) {
			variant = "if-the-player-has-lost-the-gadderhammer"
		}
		q.rt.startTranscript(p, event.NpcID, iaAurelPage, variant, event.NPC)
		return true
	}
	if stage < iaStageCrateHanded && p81Has(p, iaCrateFullItemID, 1) {
		q.play(p, event.NpcID, "entering-burgh-de-rott-fixing-the-general-store-handing-in-store-stock")
		return true
	}
	q.play(p, event.NpcID, "entering-burgh-de-rott-fixing-the-general-store-aurel")
	return true
}

func (q *inAidOfTheMyreque) talkFlorin(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaFlorinNPCID {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageStarted {
		return false
	}
	switch {
	case stage < iaStageFoodPlaced:
		q.play(p, event.NpcID, "entering-burgh-de-rott-attempting-to-enter")
	case stage < iaStageToldInn:
		q.play(p, event.NpcID, "entering-burgh-de-rott-depositing-food-speaking-to-florin-after-using-food-on-the-chest")
	default:
		q.play(p, event.NpcID, "entering-burgh-de-rott-speaking-to-citizens")
	}
	return true
}

func (q *inAidOfTheMyreque) talkRazvan(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaRazvanNPCID {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageFoodPlaced {
		return false
	}
	switch {
	case stage >= iaStageGadderanks && stage < iaStageDrezel:
		q.play(p, event.NpcID, "gadderanks-arrives-at-burgh-de-rott-speaking-to-citizens-after-fixing-the-furnace")
	case stage >= iaStageBanker && stage < iaStageGadderanks:
		q.play(p, event.NpcID, "entering-burgh-de-rott-fixing-the-furnace-speaking-to-citizens-while-fixing-the-furnace")
	default:
		q.play(p, event.NpcID, "entering-burgh-de-rott-speaking-to-citizens")
	}
	return true
}

func (q *inAidOfTheMyreque) talkCornelius(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaCorneliusNPCID {
		return false
	}
	stage := q.quest.GetStage(event.Player)
	if stage < iaStageBankWallFixed || stage >= iaStageBanker {
		return false
	}
	q.play(event.Player, event.NpcID, "entering-burgh-de-rott-fixing-the-bank-recruiting-cornelius")
	return true
}

func (q *inAidOfTheMyreque) talkWiskit(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !iaWiskitNPCIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageGadderanks || stage >= iaStageFight {
		return false
	}
	q.play(p, event.NpcID, "gadderanks-arrives-at-burgh-de-rott-at-the-general-store-wiskit")
	q.setBit(p, iaBitWiskitTalked)
	return true
}

func (q *inAidOfTheMyreque) talkGadderanks(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !iaGadderNPCIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage >= iaStageGadderanks && stage < iaStageFight {
		ready := q.hasBit(p, iaBitGadderTalked) && q.hasBit(p, iaBitJuviTalked) &&
			q.hasBit(p, iaBitWiskitTalked)
		if ready {
			q.play(p, event.NpcID, "gadderanks-arrives-at-burgh-de-rott-at-the-general-store-after-speaking-to-all-three")
		} else {
			q.play(p, event.NpcID, "gadderanks-arrives-at-burgh-de-rott-at-the-general-store-gadderanks")
		}
		return true
	}
	if stage >= iaStageWounded && stage < iaStageGadderDead {
		q.rt.startTranscriptSelect(p, event.NpcID, iaPage,
			"gadderanks-arrives-at-burgh-de-rott-at-the-general-store-after-speaking-to-all-three",
			event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for _, step := range steps {
					if step.ID == "s-bYSS" && len(step.Steps) > 0 {
						return step.Steps
					}
				}
				return steps
			})
		return true
	}
	return false
}

func (q *inAidOfTheMyreque) talkJuvinate(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !iaJuviPeacefulIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageGadderanks || stage >= iaStageFight {
		return false
	}
	q.play(p, event.NpcID, "gadderanks-arrives-at-burgh-de-rott-at-the-general-store-vampyre-juvinate")
	q.setBit(p, iaBitJuviTalked)
	return true
}

func (q *inAidOfTheMyreque) talkPolmafi(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaPolmafiNPCID {
		return false
	}
	stage := q.quest.GetStage(event.Player)
	if stage < iaStageVeliafStore || stage >= iaStageDrezel {
		return false
	}
	q.play(event.Player, event.NpcID, "at-the-myreque-hideout-polmafi")
	return true
}

func (q *inAidOfTheMyreque) talkRadigad(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaRadigadNPCID {
		return false
	}
	stage := q.quest.GetStage(event.Player)
	if stage < iaStageVeliafStore || stage >= iaStageDrezel {
		return false
	}
	q.play(event.Player, event.NpcID, "at-the-myreque-hideout-radigad")
	return true
}

func (q *inAidOfTheMyreque) talkIvan(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !iaIvanNPCIDs[event.NpcID] {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageHideoutTalk || stage >= iaStageEscort {
		return false
	}
	if !q.hasBit(p, iaBitMembersInformed) {
		q.play(p, event.NpcID, "at-the-myreque-hideout-ivan")
		return true
	}
	q.play(p, event.NpcID, "escorting-ivan-to-paterdomus-talking-to-ivan")
	return true
}

func (q *inAidOfTheMyreque) talkDrezel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != iaDrezelNPCID {
		return false
	}
	p, stage := event.Player, q.quest.GetStage(event.Player)
	if stage < iaStageDrezel {
		return false
	}
	if stage >= iaStageComplete {
		// Only claim him to replace a lost library key.
		if p81Has(p, iaLibraryKeyItemID, 1) {
			return false
		}
		q.rt.startTranscript(p, event.NpcID, iaDrezelPg,
			"standard-dialogue-after-priest-in-peril", event.NPC)
		return true
	}
	if stage < iaStageLibraryKey ||
		(!p81Has(p, iaLibraryKeyItemID, 1) && stage < iaStageLibraryOpen) {
		q.play(p, event.NpcID, "asking-drezel-about-ivandis")
	} else {
		q.play(p, event.NpcID, "asking-drezel-about-ivandis-talking-to-drezel-afterwards")
	}
	return true
}

// ---- Ivan's supplies (item-on-NPC) ----

func (q *inAidOfTheMyreque) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !iaIvanNPCIDs[event.NpcID] {
		return
	}
	p := event.Player
	if q.quest.GetStage(p) != iaStageHideoutTalk {
		return
	}
	event.Handled = true
	npcID := event.NpcID
	supplies := "escorting-ivan-to-paterdomus-giving-ivan-supplies"
	switch {
	case event.ItemID == iaSteelHelmItemID:
		q.giveIvanSteel(p, npcID, iaBitIvanHelm, event.ItemID)
	case event.ItemID == iaSteelChainItemID:
		q.giveIvanSteel(p, npcID, iaBitIvanBody, event.ItemID)
	case event.ItemID == iaSteelLegsItemID:
		q.giveIvanSteel(p, npcID, iaBitIvanLegs, event.ItemID)
	case event.ItemID == iaSilverSickleItemID:
		if !q.hasBit(p, iaBitIvanSickle) {
			p81Delete(p, iaSilverSickleItemID, 1)
			q.setBit(p, iaBitIvanSickle)
		}
		q.play(p, npcID, supplies)
	case iaIvanFoodIDs[event.ItemID]:
		room := iaIvanFoodMax - p81Attr(p, iaIvanFoodAttr)
		amount := 0
		if p.Inventory() != nil {
			amount = min(p.Inventory().GetAmount(event.ItemID), max(0, room))
		}
		if amount > 0 {
			p81Delete(p, event.ItemID, amount)
			p.SetAttribute(iaIvanFoodAttr, p81Attr(p, iaIvanFoodAttr)+amount)
		}
		q.play(p, npcID, supplies)
	default:
		p.SendMessage("Ivan: Thanks for the kind offer of some armour, but I can only wear a steel medium helm, steel chainbody and steel platelegs.")
	}
}

func (q *inAidOfTheMyreque) giveIvanSteel(p *game.Player, npcID, bit, itemID int) {
	if !q.hasBit(p, bit) {
		p81Delete(p, itemID, 1)
		q.setBit(p, bit)
	}
	q.play(p, npcID, "escorting-ivan-to-paterdomus-giving-ivan-supplies")
}

// ---- escort and fight ----

func (q *inAidOfTheMyreque) startEscort(p *game.Player) {
	p81Move(p, iaSwampTrekTile)
	p.SetAttribute(iaEncounterAttr, 0)
	q.advance(p, iaStageEscort)
}

func (q *inAidOfTheMyreque) refreshEncounterSpawns(p *game.Player) {
	if q.quest.GetStage(p) != iaStageEscort {
		return
	}
	deaths := p81Attr(p, iaEncounterAttr)
	if deaths < 1 {
		q.spawnKey(p, "escort1", iaJuviFight1ID, game.Location{X: 2855, Y: 4560, Z: 0})
	}
	if deaths < 2 {
		q.spawnKey(p, "escort2", iaJuviFight2ID, game.Location{X: 2863, Y: 4568, Z: 0})
	}
}

func (q *inAidOfTheMyreque) finishEscort(p *game.Player) {
	q.despawnKey(p, "escort1")
	q.despawnKey(p, "escort2")
	q.play(p, iaIvanSpawnID, "escorting-ivan-to-paterdomus-after-finishing-the-encounter")
	p81Move(p, iaDrezelTile)
	p.SendMessage("You make your way down to Drezel beneath the Paterdomus temple.")
	q.advance(p, iaStageDrezel)
}

func (q *inAidOfTheMyreque) lightFurnaceCutscene(p *game.Player) {
	q.play(p, iaGadderPeaceID, "at-castle-drakan")
	q.advance(p, iaStageFurnaceLit)
	q.quest.SetStage(p, iaStageGadderanks)
	q.applyStageSpawns(p)
}

func (q *inAidOfTheMyreque) despawnTrackedNpc(p *game.Player, npc *game.NPC) {
	if p == nil || npc == nil {
		return
	}
	for key, tracked := range q.spawned[p] {
		if tracked == npc {
			delete(q.spawned[p], key)
			break
		}
	}
	q.api.RemoveNpc(npc)
}

func (q *inAidOfTheMyreque) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, stage := event.Killer, q.quest.GetStage(event.Killer)
	if iaJuviFightIDs[event.NpcID] && stage == iaStageEscort {
		q.despawnTrackedNpc(p, event.NPC)
		deaths := p81Attr(p, iaEncounterAttr) + 1
		p.SetAttribute(iaEncounterAttr, deaths)
		if deaths >= 2 {
			q.finishEscort(p)
		}
		return
	}
	if stage != iaStageFight {
		return
	}
	if iaJuviFightIDs[event.NpcID] {
		q.despawnTrackedNpc(p, event.NPC)
		deaths := p81Attr(p, iaFightAttr) + 1
		p.SetAttribute(iaFightAttr, deaths)
		if deaths == 1 {
			p.SendMessage("Veliaf Hurtz: Fear not my friend! I will come to your aid!")
		}
		if deaths >= 2 {
			q.endGadderanksFight(p)
		}
		return
	}
	if event.NpcID == iaGadderFightID {
		q.despawnTrackedNpc(p, event.NPC)
		q.endGadderanksFight(p)
	}
}

func (q *inAidOfTheMyreque) endGadderanksFight(p *game.Player) {
	if q.quest.GetStage(p) >= iaStageWounded {
		return
	}
	q.despawnKey(p, "juv_fight1")
	q.despawnKey(p, "juv_fight2")
	q.despawnKey(p, "gad_fight")
	q.advance(p, iaStageWounded)
}

// ---- object interactions ----

func (q *inAidOfTheMyreque) stepThrough(p *game.Player, location game.Location) {
	current := p.Location()
	dx, dy := current.X-location.X, current.Y-location.Y
	var destination game.Location
	if abs(dx) >= abs(dy) {
		step := 1
		if dx < 0 {
			step = -1
		}
		destination = game.Location{X: location.X - step, Y: location.Y, Z: current.Z}
	} else {
		step := 1
		if dy < 0 {
			step = -1
		}
		destination = game.Location{X: location.X, Y: location.Y - step, Z: current.Z}
	}
	p81Move(p, destination)
}

func (q *inAidOfTheMyreque) mineEntranceRubble(p *game.Player) {
	if q.quest.GetStage(p) < iaStageToldInn {
		p.SendMessage("You should find out whether the townspeople want you here first.")
		return
	}
	if !q.hasPickaxe(p) {
		p.SendMessage("You need a pickaxe to clear this rubble.")
		return
	}
	p.SendMessage("You swing your pickaxe at the rubble...")
	p.SendMessage("...and successfully break it down.")
	q.swapObject(iaRubbleEntranceID, iaTrapdoorClosedID, iaEntranceTrapTile)
	q.advance(p, iaStageEntranceMined)
}

func (q *inAidOfTheMyreque) mineBasementRubble(p *game.Player, objectID int, tile game.Location) {
	if q.quest.GetStage(p) < iaStageTrapdoorOpen {
		p.SendMessage("You should open the trapdoor and climb down first.")
		return
	}
	if !q.hasPickaxe(p) {
		p.SendMessage("You need a pickaxe to clear this rubble.")
		return
	}
	index := -1
	for i, id := range iaBasementRubbleIDs {
		if id == objectID {
			index = i
		}
	}
	if index < 0 {
		return
	}
	bit := []int{iaBitRubble1, iaBitRubble2, iaBitRubble3}[index]
	if q.hasBit(p, bit) {
		return
	}
	q.setBit(p, bit)
	p.SendMessage("You manage to mine the rubble to pieces.")
	q.removeInstalled(objectID, tile)
	remaining := 0
	for _, rubbleBit := range []int{iaBitRubble1, iaBitRubble2, iaBitRubble3} {
		if !q.hasBit(p, rubbleBit) {
			remaining++
		}
	}
	if remaining == 1 {
		p.SendMessage("You manage to mine the rubble to pieces. You should be able to move what's left out of the cellar now. Though you'll need something to carry it in.")
	}
	if remaining == 0 {
		q.registerObject(iaPileOfRubbleID, iaBasementPileTile)
		p.SendMessage("You clear out the last of the rubble.")
		p.SendMessage("As you clear away the last of the rubble, you notice a dusty looking wall plaque which you hadn't spotted before.")
	}
}

func (q *inAidOfTheMyreque) scoopRubble(p *game.Player) {
	if q.quest.GetStage(p) < iaStageTrapdoorOpen {
		p.SendMessage("You should open the trapdoor and climb down first.")
		return
	}
	if !p81Has(p, iaSpadeItemID, 1) {
		p.SendMessage("You need a spade to scoop up the rubble.")
		return
	}
	if !p81Has(p, iaBucketItemID, 1) && !p81Has(p, iaBucketRubbleItemID, 1) {
		p.SendMessage("You need something to carry the rubble in.")
		return
	}
	if !q.hasBit(p, iaBitRubble1) || !q.hasBit(p, iaBitRubble2) ||
		!q.hasBit(p, iaBitRubble3) {
		p.SendMessage("There is still rubble to mine here.")
		return
	}
	p.SendMessage("You use a spade to scoop the rubble into a bucket.")
	if p81Has(p, iaBucketItemID, 1) {
		p81Delete(p, iaBucketItemID, 1)
		p81Give(p, iaBucketRubbleItemID, 1)
	}
	q.advance(p, iaStageCellarCleared)
}

func (q *inAidOfTheMyreque) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID, stage := event.Player, event.ObjectID, q.quest.GetStage(event.Player)
	switch {
	case objectID == iaOpenChestID:
		event.Handled = true
		if stage < iaStageFoodPlaced {
			p.SendMessage("The chest contains some empty packages. It looks like they were used to hold food.")
		} else {
			p.SendMessage("The chest contains some empty packages.")
		}
	case objectID == iaBrokenWallInnID:
		event.Handled = true
		q.stepThrough(p, event.Location)
	case objectID == iaRubbleEntranceID:
		event.Handled = true
		q.mineEntranceRubble(p)
	case objectID == iaTrapdoorClosedID:
		event.Handled = true
		if stage >= iaStageEntranceMined {
			q.swapObject(iaTrapdoorClosedID, iaTrapdoorOpenID, iaEntranceTrapTile)
			p.SendMessage("You open the trapdoor.")
			q.advance(p, iaStageTrapdoorOpen)
		} else {
			p.SendMessage("The trapdoor is buried under rubble.")
		}
	case containsInt(iaBasementRubbleIDs, objectID):
		event.Handled = true
		q.mineBasementRubble(p, objectID, event.Location)
	case objectID == iaBrokenRoofID:
		event.Handled = true
		if stage < iaStageStoreAgreed {
			p.SendMessage("The roof looks like it's seen better days. The planks are all rotten and the nails have gone rusty.")
			return
		}
		if stage >= iaStageRoofFixed {
			p.SendMessage("The roof has already been repaired.")
			return
		}
		q.play(p, iaAurelNPCID, "entering-burgh-de-rott-fixing-the-general-store-fixing-the-roof")
	case objectID == iaDamagedWallID:
		event.Handled = true
		if stage < iaStageStoreAgreed {
			p.SendMessage("The wall has a large hole in it surrounded by rotten wood and rusty metal.")
			return
		}
		if event.Location.X == iaBankWallTile.X && event.Location.Y == iaBankWallTile.Y {
			if stage >= iaStageBankWallFixed {
				p.SendMessage("The wall has already been repaired.")
				return
			}
			q.play(p, iaCorneliusNPCID, "entering-burgh-de-rott-fixing-the-bank-fixing-the-bank-wall")
			return
		}
		if stage >= iaStageWallFixed {
			p.SendMessage("The wall has already been repaired.")
			return
		}
		q.play(p, iaAurelNPCID, "entering-burgh-de-rott-fixing-the-general-store-fixing-the-wall")
	case objectID == iaBrokenBoothID:
		event.Handled = true
		if stage < iaStageCrateHanded {
			p.SendMessage("This bank booth is in an awful condition. There's a lot of broken glass and most of the wooden structure of the booth has been destroyed.")
			return
		}
		q.play(p, iaCorneliusNPCID, "entering-burgh-de-rott-fixing-the-bank-fixing-the-bank-booth")
	case objectID == iaBrokenFurnaceID:
		event.Handled = true
		if stage < iaStageBanker {
			p.SendMessage("There's a large hole in the chimney of the furnace which is probably why it doesn't work.")
			return
		}
		q.play(p, iaRazvanNPCID, "entering-burgh-de-rott-fixing-the-furnace-fixing-the-hole-in-the-furnace")
	case objectID == iaRepairedFurnaceID:
		event.Handled = true
		q.play(p, iaRazvanNPCID, "entering-burgh-de-rott-fixing-the-furnace-refuelling-the-furnace")
	case objectID == iaFuelledFurnaceID:
		event.Handled = true
		q.play(p, iaRazvanNPCID, "entering-burgh-de-rott-fixing-the-furnace-lighting-the-furnace")
	case objectID == iaCaveEntranceTombID:
		event.Handled = true
		if stage < iaStageBoardsRemoved {
			p.SendMessage("There's some boards blocking the cave entrance.")
			return
		}
		p81Move(p, iaCoffinRoomTile)
		p.SendMessage("You enter the cave.")
	case objectID == iaCoffinID:
		event.Handled = true
		p.SendMessage("It's an ancient coffin with a strange rod fused to the top. The rod gives out a mixture of both mortal and divine energies and seems to be made out of a unique silver and mithril alloy.")
	case objectID == iaKeyholeID:
		event.Handled = true
		p.SendMessage("You inspect the panel. It looks like there's some sort of keyhole in it.")
		q.useLibraryKey(p)
	case objectID == iaBookcaseSevenID:
		event.Handled = true
		if stage < iaStageLibraryOpen {
			p.SendMessage("You can't reach this bookcase yet.")
			return
		}
		p.SendMessage("You find a book called The Sleeping Seven.")
		if !p81Has(p, iaSleepingSevenItemID, 1) {
			q.give(p, iaSleepingSevenItemID, 1)
		}
	case objectID == iaBookcaseOtherID:
		event.Handled = true
		p.SendMessage("You find a book called Histories of the Hallowland.")
		p.SendMessage("You find a book called Modern day Morytania.")
	case objectID == iaLibraryTrapdoorID:
		event.Handled = true
		p81Move(p, iaLibraryTile)
		p.SendMessage("You climb down into the library.")
	}
}

func (q *inAidOfTheMyreque) openLibraryTrapdoor(p *game.Player) {
	if !q.installedAt(iaLibraryTrapdoorID, iaLibraryTrapdoorTile) {
		q.registerObject(iaLibraryTrapdoorID, iaLibraryTrapdoorTile)
	}
	q.advance(p, iaStageLibraryOpen)
}

func (q *inAidOfTheMyreque) useLibraryKey(p *game.Player) {
	if !p81Has(p, iaLibraryKeyItemID, 1) {
		return
	}
	p.SendMessage("You use the library key in the keyhole and you hear a click to the left of you.")
	q.openLibraryTrapdoor(p)
}

// ---- item-on-object ----

func (q *inAidOfTheMyreque) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	stage := q.quest.GetStage(p)
	switch {
	case objectID == iaOpenChestID && iaFoodItemIDs[itemID] &&
		stage >= iaStageStarted && stage < iaStageFoodPlaced:
		event.Handled = true
		p81Delete(p, itemID, 1)
		q.play(p, iaFlorinNPCID, "entering-burgh-de-rott-depositing-food-using-food-on-the-chest")
		q.advance(p, iaStageFoodPlaced)
	case objectID == iaRubbleEntranceID && q.hasPickaxe(p):
		event.Handled = true
		q.mineEntranceRubble(p)
	case containsInt(iaBasementRubbleIDs, objectID) && q.hasPickaxe(p):
		event.Handled = true
		q.mineBasementRubble(p, objectID, event.Location)
	case objectID == iaPileOfRubbleID && itemID == iaSpadeItemID:
		event.Handled = true
		q.scoopRubble(p)
	case objectID == iaRubblePileID && itemID == iaBucketRubbleItemID:
		event.Handled = true
		p81Delete(p, iaBucketRubbleItemID, 1)
		p81Give(p, iaBucketItemID, 1)
		p.SendMessage("You empty the rubble onto the pile.")
	case objectID == iaBrokenRoofID && itemID == plankItemID:
		event.Handled = true
		if stage >= iaStageRoofFixed {
			return
		}
		if q.consumeRepair(p, 3, 12) {
			p.SendMessage("You use some wooden planks and nails to patch up the hole in the roof.")
			q.swapObject(iaBrokenRoofID, iaRepairedRoofID, iaRoofTile)
			q.advance(p, iaStageRoofFixed)
		} else {
			p.SendMessage("You do not have the required items to do that. You need a hammer, 3 basic planks and 12 nails of any kind.")
		}
	case objectID == iaDamagedWallID && itemID == plankItemID:
		event.Handled = true
		if event.Location.X == iaBankWallTile.X && event.Location.Y == iaBankWallTile.Y {
			if stage >= iaStageBankWallFixed {
				return
			}
			if q.consumeRepair(p, 3, 12) {
				p.SendMessage("You use some wooden planks and nails to fix up the wall.")
				q.swapObject(iaDamagedWallID, iaRepairedWallID, iaBankWallTile)
				q.advance(p, iaStageBankWallFixed)
			} else {
				p.SendMessage("You do not have the required items to do that. You need a hammer, 3 basic planks and 12 nails of any kind.")
			}
			return
		}
		if stage >= iaStageWallFixed {
			return
		}
		if q.consumeRepair(p, 3, 12) {
			p.SendMessage("You use some wooden planks and nails to fix up the wall.")
			q.swapObject(iaDamagedWallID, iaRepairedWallID, iaShopWallTile)
			q.advance(p, iaStageWallFixed)
		} else {
			p.SendMessage("You do not have the required items to do that. You need a hammer, 3 basic planks and 12 nails of any kind.")
		}
	case objectID == iaBrokenFurnaceID && itemID == iaSteelBarItemID:
		event.Handled = true
		if stage >= iaStageFurnaceFixed {
			return
		}
		if q.hasHammer(p) && p81Has(p, iaSteelBarItemID, 2) {
			p81Delete(p, iaSteelBarItemID, 2)
			p.SendMessage("You use some steel bars to fix the hole in the furnace chimney.")
			q.swapObject(iaBrokenFurnaceID, iaRepairedFurnaceID, iaFurnaceTile)
			q.advance(p, iaStageFurnaceFixed)
		} else {
			p.SendMessage("You do not have the required items to do that. You need a hammer and 2 steel bars.")
		}
	case (objectID == iaRepairedFurnaceID || objectID == iaBrokenFurnaceID) &&
		itemID == iaCoalItemID:
		event.Handled = true
		if stage == iaStageFurnaceFixed {
			p81Delete(p, iaCoalItemID, 1)
			p.SendMessage("You place some coal into the newly fixed furnace.")
			q.swapObject(iaRepairedFurnaceID, iaFuelledFurnaceID, iaFurnaceTile)
			q.advance(p, iaStageFurnaceFuelled)
		} else {
			p.SendMessage("The furnace has not been repaired yet.")
		}
	case (objectID == iaFuelledFurnaceID || objectID == iaRepairedFurnaceID) &&
		itemID == tinderboxItemID:
		event.Handled = true
		if stage == iaStageFurnaceFuelled {
			p.SendMessage("You light the furnace...")
			q.swapObject(iaFuelledFurnaceID, iaWorkingFurnaceID, iaFurnaceTile)
			q.lightFurnaceCutscene(p)
		} else {
			p.SendMessage("The furnace needs to be repaired and refuelled first.")
		}
	case itemID == iaSilverBarItemID &&
		(objectID == iaWorkingFurnaceID || q.isFurnaceObject(event)):
		onRodStep := stage >= iaStageMould && p81Has(p, iaRodMouldItemID, 1)
		if onRodStep || objectID == iaWorkingFurnaceID {
			event.Handled = true
			q.craftSilvthrillRod(p)
		}
	case objectID == iaWoodenBoardsID && iaHammerItemIDs[itemID]:
		event.Handled = true
		if stage < iaStageBookRead {
			p.SendMessage("There's some boards blocking the cave entrance.")
			return
		}
		if stage >= iaStageBoardsRemoved {
			return
		}
		p.SendMessage("You manage to break up the boards using a hammer.")
		q.removeInstalled(iaWoodenBoardsID, iaBoardsTile)
		q.advance(p, iaStageBoardsRemoved)
	case objectID == iaCoffinID && itemID == iaSoftClayItemID:
		event.Handled = true
		if stage < iaStageBoardsRemoved {
			return
		}
		p81Delete(p, iaSoftClayItemID, 1)
		p.SendMessage("You use some clay to create a mould of the rod.")
		if !p81Has(p, iaRodMouldItemID, 1) {
			q.give(p, iaRodMouldItemID, 1)
		}
		q.advance(p, iaStageMould)
	case objectID == iaPaterdomusWellID && itemID == iaEnchantedRodItemID:
		event.Handled = true
		if !p81Has(p, iaRopeItemID, 1) {
			p.SendMessage("You'd lose the rod if you just dropped it down there.")
			return
		}
		p81Delete(p, iaEnchantedRodItemID, 1)
		p81Give(p, iaRodOfIvandisItemID, 1)
		p.SendMessage("You lower the rod into the Salve and withdraw it shortly after. It seems to glow in a rather strange way.")
		q.advance(p, iaStageRodBlessed)
	case objectID == iaKeyholeID && itemID == iaLibraryKeyItemID:
		event.Handled = true
		q.useLibraryKey(p)
	}
}

// isFurnaceObject: the helper's rod step says any
// furnace; match the skill plugin's furnace names
// through the object manager's definition seam.
func (q *inAidOfTheMyreque) isFurnaceObject(event *plugins.ItemOnObjectEvent) bool {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return false
	}
	definition := manager.Definition(event.ObjectID, event.Player)
	if definition == nil {
		return false
	}
	name := definition.Name()
	return name == "Furnace" || name == "Small Furnace"
}

func (q *inAidOfTheMyreque) craftSilvthrillRod(p *game.Player) {
	if !p81Has(p, iaRodMouldItemID, 1) {
		p.SendMessage("You need a rod mould first.")
		return
	}
	if !p81Has(p, iaMithrilBarItemID, 1) || !p81Has(p, iaSapphireItemID, 1) {
		p.SendMessage("You need a mithril bar and a cut sapphire to make the rod.")
		return
	}
	p81Delete(p, iaSilverBarItemID, 1)
	p81Delete(p, iaMithrilBarItemID, 1)
	p81Delete(p, iaSapphireItemID, 1)
	p81Give(p, iaSilvthrillRodItemID, 1)
	p.SendMessage("You use the mould, silver, mithril and sapphire to craft a Silvthrill rod.")
	q.advance(p, iaStageMould)
}

// ---- crate, enchant, item actions ----

func (q *inAidOfTheMyreque) addToCrate(p *game.Player, itemID int) {
	var attribute, itemName string
	var needed int
	switch {
	case itemID == iaBronzeAxeItemID:
		attribute, needed, itemName = iaCrateAxesAttr, iaCrateAxesNeeded, "bronze axes"
	case itemID == tinderboxItemID:
		attribute, needed, itemName = iaCrateTinderAttr, iaCrateTinderNeeded, "tinderboxes"
	case itemID == iaRawMackerelItemID || iaCrateSnailIDs[itemID]:
		wantedSnail := p81Attr(p, iaCrateFishTypeAt) == 1
		if (itemID == iaRawMackerelItemID) == wantedSnail {
			p.SendMessage("The crate does not need any more of those.")
			return
		}
		attribute, needed = iaCrateFishAttr, iaCrateFishNeeded
		itemName = "raw mackerel"
		if wantedSnail {
			itemName = "snail meat"
		}
	default:
		return
	}
	have := p81Attr(p, attribute)
	amount := 0
	if p.Inventory() != nil {
		amount = min(p.Inventory().GetAmount(itemID), max(0, needed-have))
	}
	if amount <= 0 {
		p.SendMessage("You've already filled the crate with " + itemName + ".")
		return
	}
	p81Delete(p, itemID, amount)
	p.SetAttribute(attribute, have+amount)
	p.SendMessage("You add " + itoa(amount) + " " + itemName + " to the crate.")
	if q.crateComplete(p) {
		if p81Has(p, iaCrateEmptyItemID, 1) {
			p81Delete(p, iaCrateEmptyItemID, 1)
		}
		if !p81Has(p, iaCrateFullItemID, 1) {
			p81Give(p, iaCrateFullItemID, 1)
		}
		p.SendMessage("The crate is now packed with stock. You should return it to the store.")
		return
	}
	fishName := "raw mackerel"
	if p81Attr(p, iaCrateFishTypeAt) == 1 {
		fishName = "snail meat"
	}
	p.SendMessage("More still needs adding to the crate. You need to collect " +
		itoa(iaCrateAxesNeeded-p81Attr(p, iaCrateAxesAttr)) + " bronze axes, " +
		itoa(iaCrateFishNeeded-p81Attr(p, iaCrateFishAttr)) + " " + fishName +
		", and " + itoa(iaCrateTinderNeeded-p81Attr(p, iaCrateTinderAttr)) +
		" tinderboxes.")
}

func (q *inAidOfTheMyreque) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.UsedItemID == iaCrateEmptyItemID ||
		event.UsedWithItemID == iaCrateEmptyItemID {
		other := event.UsedWithItemID
		if event.UsedItemID != iaCrateEmptyItemID {
			other = event.UsedItemID
		}
		if other != iaCrateEmptyItemID {
			event.Handled = true
			q.addToCrate(event.Player, other)
		}
	}
}

func (q *inAidOfTheMyreque) provideRodEnchantRecipe(payload any) {
	request, ok := payload.(*enchantjewellery.EnchantRecipeRequest)
	if !ok || request == nil || request.ItemID != iaSilvthrillRodItemID ||
		request.SpellName != "Lvl-1 Enchant" {
		return
	}
	request.ResultID = iaEnchantedRodItemID
	request.Message = "As you cast the enchantment on the rod, it seems to vibrate and glow."
}

func (q *inAidOfTheMyreque) finishRodEnchant(payload any) {
	request, ok := payload.(*enchantjewellery.EnchantRecipeRequest)
	if !ok || request == nil || request.Player == nil ||
		request.ItemID != iaSilvthrillRodItemID ||
		request.ResultID != iaEnchantedRodItemID {
		return
	}
	if q.quest.GetStage(request.Player) < iaStageRodEnchanted {
		q.advance(request.Player, iaStageRodEnchanted)
	}
}

func (q *inAidOfTheMyreque) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ItemID == iaSleepingSevenItemID &&
		(event.Option == "" || strings.Contains(strings.ToLower(event.Option), "read")) {
		event.Handled = true
		p.SendMessage("You read about the Seven Priestly Warriors and the secret of Ivandis Seergaze's resting place.")
		if q.quest.GetStage(p) == iaStageLibraryOpen {
			q.advance(p, iaStageBookRead)
		}
		return
	}
	if (event.ItemID == iaSilvthrillRodItemID ||
		event.ItemID == iaEnchantedRodItemID ||
		event.ItemID == iaRodOfIvandisItemID) &&
		strings.Contains(strings.ToLower(event.Option), "inspect") {
		event.Handled = true
		q.play(p, iaVeliafSpawnID, "rod-of-ivandis-inspecting-the-rod")
	}
}

// ---- gate and ladders ----

func (q *inAidOfTheMyreque) claimGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil ||
		!iaBurghGateIDs[request.ObjectID] {
		return
	}
	p := request.Player
	if q.quest.GetStage(p) < iaStageFoodPlaced {
		request.Handled = true
		q.play(p, iaFlorinNPCID, "entering-burgh-de-rott-attempting-to-open-the-gate")
		return
	}
	request.Handled = true
	inside := p.Location().Y < 3244
	destY := 3242
	if inside {
		destY = 3246
	}
	p81Move(p, game.Location{X: 3485, Y: destY, Z: 0})
}

func (q *inAidOfTheMyreque) claimLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil ||
		request.ClickType != 1 || request.Object == nil {
		return
	}
	p, location := request.Player, request.Object.Location()
	stage := q.quest.GetStage(p)
	switch {
	case request.ObjectID == iaShopLadderUpID && location.Z == 0:
		request.Handled = true
		p81Move(p, game.Location{X: 3513, Y: 3238, Z: 2})
	case request.ObjectID == iaShopLadderDownID && location.Z == 2:
		request.Handled = true
		p81Move(p, game.Location{X: 3513, Y: 3238, Z: 0})
	case request.ObjectID == iaHideoutLadderID && location.Z == 0 &&
		stage >= iaStageTrapdoorOpen:
		request.Handled = true
		p81Move(p, game.Location{X: 3489, Y: 3232, Z: 0})
	case request.ObjectID == iaTrapdoorOpenID:
		request.Handled = true
		p81Move(p, iaBasementLanding)
	case request.ObjectID == iaLibraryTrapdoorID:
		request.Handled = true
		p81Move(p, iaLibraryTile)
	case request.ObjectID == iaLibraryLadderID:
		request.Handled = true
		p81Move(p, iaLibraryTrapdoorTile)
	}
}

// ---- lifecycle and registration ----

func (q *inAidOfTheMyreque) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	q.installQuestObjects()
	q.rt.refreshQuestList(p, false)
	q.applyStageSpawns(p)
	q.refreshEncounterSpawns(p)
}

func registerInAidOfTheMyreque(rt *runtime, api *plugins.Api) *inAidOfTheMyreque {
	q := &inAidOfTheMyreque{
		rt: rt, api: api,
		spawned: map[*game.Player]map[string]*game.NPC{},
	}
	for _, attribute := range []string{
		iaBitsAttr, iaCrateAxesAttr, iaCrateFishAttr, iaCrateFishTypeAt,
		iaCrateFishSetAt, iaCrateTinderAttr, iaIvanFoodAttr,
		iaEncounterAttr, iaFightAttr,
	} {
		api.PersistAttribute(attribute, 0)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "in_aid_of_the_myreque",
		Name:            "In Aid of the Myreque",
		VarbitID:        iaVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(iaStageStarted),
		CompletionValue: intPtr(iaStageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= iaStageComplete {
				return iaStageCompleteWire
			}
			return stage
		},
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: iaRewardXP, Label: "Attack"},
			{SkillID: game.SkillStrength, Amount: iaRewardXP, Label: "Strength"},
			{SkillID: game.SkillCrafting, Amount: iaRewardXP, Label: "Crafting"},
			{SkillID: game.SkillDefence, Amount: iaRewardXP, Label: "Defence"},
		},
		OtherRewards: []string{
			"Access to Burgh de Rott",
			"The ability to make the Rod of Ivandis",
		},
		BuildJournal: q.journal,
		OnReward:     q.grantReward,
	})
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", q.handleChosenCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:line", q.fillTranscriptText)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("door:toggle", q.claimGate)
	api.OnCustomEvent("ladders:climb", q.claimLadder)
	talk := func(handler func(*plugins.NpcInteractionEvent) bool) map[string]plugins.NpcInteractionHandler {
		return map[string]plugins.NpcInteractionHandler{"Talk-to": handler}
	}
	api.OnNpcInteraction("Veliaf Hurtz", talk(q.talkVeliaf))
	api.OnNpcInteraction("Aurel", talk(q.talkAurel))
	api.OnNpcInteraction("Florin", talk(q.talkFlorin))
	api.OnNpcInteraction("Razvan", talk(q.talkRazvan))
	api.OnNpcInteraction("Cornelius", talk(q.talkCornelius))
	api.OnNpcInteraction("Wiskit", talk(q.talkWiskit))
	api.OnNpcInteraction("Gadderanks", talk(q.talkGadderanks))
	api.OnNpcInteraction("Vampyre Juvinate", talk(q.talkJuvinate))
	api.OnNpcInteraction("Polmafi Ferdygris", talk(q.talkPolmafi))
	api.OnNpcInteraction("Radigad Ponfit", talk(q.talkRadigad))
	api.OnNpcInteraction("Ivan Strom", talk(q.talkIvan))
	api.OnNpcInteraction("Drezel", talk(q.talkDrezel))
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnCustomEvent("magic:enchant-item-recipe", q.provideRodEnchantRecipe)
	api.OnCustomEvent("magic:enchant-item-cast", q.finishRodEnchant)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemAction(q.handleItemAction)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		q.installQuestObjects()
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.handleLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.despawnAll(event.Player)
		}
	})
	rt.inAid = q
	return q
}
