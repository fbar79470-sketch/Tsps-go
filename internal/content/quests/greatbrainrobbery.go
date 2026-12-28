package quests

import (
	"sync"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Great Brain Robbery (members), ported from
// GreatBrainRobbery.Quest.js (1,817 lines). Words come from
// the "The Great Brain Robbery" transcript page; this file
// supplies variant selection, prose-condition answers and
// effects, the missing map objects, item/object
// interactions and the reward.
//
// Stages (varp 980 brain_quest_var, wire values mapped
// 0,10,20,...130): 1 accepted/teleported to Harmony,
// 2 overheard Mi-Gor, 3 reported/sent for prayer book,
// 4 book obtained, 5 back in the gas, 6 gas warded,
// 7 fetch Dr Fenkenstrain, 8 doctor told, 9 Rufus arranged
// shipment, 10 crate built, 11 false bottom, 12 cats filled,
// 13 shipping order, 14 doctor shipped, 15 implements list,
// 16 temple door blown, 17 operation done, 18 deal with
// Mi-Gor, 19 Barrelchest defeated, 20 complete.
//
// Requirements: 16 Crafting, 30 Construction, 50 Prayer,
// Creature of Fenkenstrain, Cabin Fever and Recipe for
// Disaster (Pirate Pete rescue).
// Rewards: 2 QP, 6,000 Prayer / 3,000 Crafting / 2,000
// Construction XP, blessed lamp (5,000 XP, min level 30),
// Barrelchest anchor from the boss.
//
// Gaps (upstream's, kept): quest statue/peephole/stairs/crate
// hotspot have no map placements, registered here at their
// wiki tiles (shared, not per-player owner objects — the Go
// object manager has no owner-scoped loc seam in this file's
// reach, so transforms are world-visible); crate building
// consumes fixed materials; Sorebones drops deterministic;
// Barrelchest a normal owner-only spawn, anchor drops where
// it dies; visible Tranquility/Fenkenstrain copies spawned
// per player beside the null cache spawns; holy symbol
// stands in for the blessed symbol.
//
// Fail-closed seams: the Pirate Pete rescue check emits
// "recipe-for-disaster:rescue-status" — Recipe for Disaster
// is not registered in Go yet, so unanswered reads false and
// the start gate refuses. Without an object manager the
// statue/peephole/stairs/crate objects cannot spawn and
// those legs fail closed (dialogue actions still advance).

const (
	gbrPage      = "The Great Brain Robbery"
	gbrStartHook = "quest:the-great-brain-robbery:start"

	gbrVarp             = 980
	gbrVarbitEntrance   = 3393
	gbrVarbitMonk       = 3407
	gbrStageStarted     = 1
	gbrStageSpied       = 2
	gbrStageReported    = 3
	gbrStageBook        = 4
	gbrStageGas         = 5
	gbrStageWarded      = 6
	gbrStageDoctorTask  = 7
	gbrStageDoctorTold  = 8
	gbrStageRufus       = 9
	gbrStageCrateBuilt  = 10
	gbrStageBottomBuilt = 11
	gbrStageCatsFilled  = 12
	gbrStageOrder       = 13
	gbrStageDoctorSent  = 14
	gbrStageList        = 15
	gbrStageDoorBlown   = 16
	gbrStageOperation   = 17
	gbrStageBoss        = 18
	gbrStageBossKilled  = 19
	gbrStageComplete    = 20

	gbrTranquilityChat = 550
	gbrFenkenstrainNPC = 1269
	gbrRufusChat       = 6478
	gbrMiGorNPC        = 547
	gbrMonkChat        = 542
	gbrBarrelchestNPC  = 600

	gbrFuseItem     = 10884
	gbrKegItem      = 10885
	gbrAnchorItem   = 10887
	gbrLampItem     = 10889
	gbrPrayerBook   = 10890
	gbrWoodenCat    = 10891
	gbrWoodenCatN   = 10892
	gbrClampItem    = 10893
	gbrTongsItem    = 10894
	gbrBellJarItem  = 10895
	gbrWhistleItem  = 10896
	gbrOrderItem    = 10897
	gbrCratePart    = 10899
	gbrStapleItem   = 10904
	gbrHammerItem   = 2347
	gbrPlankItem    = 960
	gbrTinderbox    = 590
	gbrFishbowl     = 7534
	gbrDiving       = 7535
	gbrMedallion    = 32386
	gbrHolySymbolIt = 1718
	gbrHallowed     = 24725
	gbrCharosItem   = 4202
	gbrCharosA      = 6465
	gbrCatTarget    = 10
	gbrCrateParts   = 6
	gbrCrateNails   = 20
	gbrBottomPlanks = 4
	gbrBottomNails  = 8
	gbrStairsPlanks = 4
	gbrStairsNails  = 10
	gbrStaplesReq   = 30

	gbrStatueObj      = 22353
	gbrStatuePulled   = 22354
	gbrPeepholeObj    = 22097
	gbrLockerObj      = 22298
	gbrLockerOpenObj  = 22299
	gbrBrokenStairs   = 22368
	gbrFixedStairs    = 22369
	gbrCrateHotspot   = 22457
	gbrCrateBottomles = 22453
	gbrCrateEmpty     = 22454
	gbrCrateFilled    = 22455
	gbrCrateClosed    = 31943
	gbrBookcaseObj    = 380
	gbrEntranceObj    = 22119

	gbrAttrPeephole  = "quest.great_brain_robbery.peephole"
	gbrAttrBookRead  = "quest.great_brain_robbery.book-read"
	gbrAttrStairsFix = "quest.great_brain_robbery.stairs-fixed"
	gbrAttrRufus     = "quest.great_brain_robbery.rufus"
	gbrAttrDocTold   = "quest.great_brain_robbery.doctor-told"
	gbrAttrDocList   = "quest.great_brain_robbery.doctor-list"
	gbrAttrCats      = "quest.great_brain_robbery.cats"
	gbrAttrLampPend  = "great-brain-robbery:pending-lamp-reward"
)

var (
	gbrTranquilityIDs = map[int]bool{550: true, 551: true, 552: true, 1953: true, 1954: true, 1964: true}
	gbrRufusIDs       = map[int]bool{546: true, 6478: true}
	gbrFenkenIDs      = map[int]bool{1269: true, 1955: true}
	gbrMonkIDs        = map[int]bool{542: true, 543: true, 544: true, 545: true, 557: true, 558: true, 559: true, 560: true, 1956: true, 1957: true, 1958: true, 1959: true}
	gbrSorebonesIDs   = map[int]bool{561: true, 562: true}
	gbrChatheads      = map[int]bool{550: true, 551: true, 552: true, 1269: true, 6478: true, 547: true, 542: true}
	gbrCrateIDs       = map[int]bool{gbrCrateHotspot: true, gbrCrateBottomles: true, gbrCrateEmpty: true, gbrCrateFilled: true, gbrCrateClosed: true}
	gbrNailIDs        = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}
	gbrWireValues     = []int{0, 10, 20, 30, 40, 40, 50, 60, 60, 60, 60, 60, 60, 60, 70, 80, 90, 100, 110, 120, 130}

	gbrStatueTile    = game.Location{X: 3796, Y: 2845, Z: 0}
	gbrPeepholeTile  = game.Location{X: 3817, Y: 2844, Z: 0}
	gbrStairsTile    = game.Location{X: 3785, Y: 9254, Z: 0}
	gbrCrateTile     = game.Location{X: 3550, Y: 3554, Z: 2}
	gbrBookcaseTile  = game.Location{X: 3049, Y: 3483, Z: 0}
	gbrTunnelTile    = game.Location{X: 3786, Y: 9254, Z: 0}
	gbrSecretTile    = game.Location{X: 3818, Y: 2844, Z: 0}
	gbrHarmonyTile   = game.Location{X: 3788, Y: 2830, Z: 0}
	gbrMosTile       = game.Location{X: 3681, Y: 2963, Z: 0}
	gbrMiGorTile     = game.Location{X: 3819, Y: 2844, Z: 0}
	gbrEntranceTile  = game.Location{X: 3805, Y: 2844, Z: 0}
	gbrDoctorTile    = game.Location{X: 3785, Y: 9225, Z: 0}
	gbrTranqMos      = game.Location{X: 3680, Y: 2963, Z: 0}
	gbrTranqHarmony  = game.Location{X: 3786, Y: 2824, Z: 0}
	gbrTranqBasement = game.Location{X: 3787, Y: 9224, Z: 0}

	gbrMonasteryZone = k132aZone{minX: 3808, maxX: 3832, minY: 2828, maxY: 2856, levels: []int{0}}
	gbrBasementZone  = k132aZone{minX: 3776, maxX: 3794, minY: 9218, maxY: 9232, levels: []int{0}}

	gbrSorebonesDrops = []struct{ id, amount int }{
		{gbrClampItem, 1}, {gbrTongsItem, 1}, {gbrBellJarItem, 3}, {gbrStapleItem, gbrStaplesReq},
	}
)

type gbrLampRequest struct {
	item game.Item
	slot int
}

type greatBrainRobbery struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu         sync.Mutex
	bookAction map[*game.Player]string
	stairsAct  map[*game.Player]string
	fuseNear   map[*game.Player]bool
	lampPend   map[*game.Player]*gbrLampRequest
	npcs       map[*game.Player]map[string]*game.NPC
}

func (g *greatBrainRobbery) stage(p *game.Player) int { return g.quest.GetStage(p) }

func (g *greatBrainRobbery) ensureStage(p *game.Player, value int) {
	if g.stage(p) < value {
		g.quest.SetStage(p, value)
	}
}

func gbrFlag(p *game.Player, key string) bool { return p.GetAttribute(key) == true }
func gbrSetFlag(p *game.Player, key string)   { p.SetAttribute(key, true) }
func gbrHeld(p *game.Player, id, amount int) bool {
	return p81Has(p, id, amount)
}

func gbrEquipped(p *game.Player, slot, id int) bool {
	return p.Equipment() != nil && p.Equipment().ItemAt(slot).ID() == id
}

func gbrDivingGear(p *game.Player) bool {
	return (gbrEquipped(p, game.HeadSlot, gbrFishbowl) && gbrEquipped(p, game.CapeSlot, gbrDiving)) ||
		gbrEquipped(p, game.AmuletSlot, gbrMedallion)
}

func gbrHolySymbol(p *game.Player) bool {
	return gbrEquipped(p, game.AmuletSlot, gbrHolySymbolIt) || gbrEquipped(p, game.AmuletSlot, gbrHallowed)
}

func gbrCharos(p *game.Player) bool {
	return gbrEquipped(p, game.RingSlot, gbrCharosItem) || gbrEquipped(p, game.RingSlot, gbrCharosA)
}

func (g *greatBrainRobbery) rescueComplete(p *game.Player) bool {
	request := map[string]any{"player": p, "rescue": "pirate-pete", "complete": false}
	g.api.EmitCustomEvent("recipe-for-disaster:rescue-status", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (g *greatBrainRobbery) hasStartRequirements(p *game.Player) bool {
	skills := p.Skills()
	return skills.MaxLevel(game.SkillCrafting) >= 16 &&
		skills.MaxLevel(game.SkillConstruction) >= 30 &&
		skills.MaxLevel(game.SkillPrayer) >= 50 &&
		k132aQuestComplete(g.rt, p, "creature_of_fenkenstrain") &&
		k132aQuestComplete(g.rt, p, "cabin_fever") &&
		g.rescueComplete(p)
}

func gbrTotalNails(p *game.Player) int {
	total := 0
	for _, id := range gbrNailIDs {
		total += p.Inventory().GetAmount(id)
	}
	return total
}

func gbrDeleteNails(p *game.Player, count int) {
	for _, id := range gbrNailIDs {
		if count <= 0 {
			return
		}
		take := min(p.Inventory().GetAmount(id), count)
		if take > 0 {
			p81Delete(p, id, take)
			count -= take
		}
	}
}

func gbrGive(p *game.Player, id, amount int) bool {
	if p81FreeSlots(p) <= 0 && !gbrHeld(p, id, 1) {
		p.SendMessage("You do not have enough free inventory space.")
		return false
	}
	p81Give(p, id, amount)
	return true
}

func gbrNear(loc, tile game.Location, radius int) bool {
	return loc.Z == tile.Z && absInt(loc.X-tile.X) <= radius && absInt(loc.Y-tile.Y) <= radius
}

func (g *greatBrainRobbery) catCount(p *game.Player) int { return p81Attr(p, gbrAttrCats) }

func gbrCanBuildCrate(p *game.Player) bool {
	return gbrHeld(p, gbrHammerItem, 1) && gbrTotalNails(p) >= gbrCrateNails && gbrHeld(p, gbrCratePart, gbrCrateParts)
}
func gbrCanBuildBottom(p *game.Player) bool {
	return gbrHeld(p, gbrHammerItem, 1) && gbrTotalNails(p) >= gbrBottomNails && gbrHeld(p, gbrPlankItem, gbrBottomPlanks)
}
func gbrStairsMaterials(p *game.Player) bool {
	return gbrHeld(p, gbrHammerItem, 1) && gbrTotalNails(p) >= gbrStairsNails && gbrHeld(p, gbrPlankItem, gbrStairsPlanks)
}
func gbrAllImplements(p *game.Player) bool {
	return gbrHeld(p, gbrClampItem, 1) && gbrHeld(p, gbrTongsItem, 1) &&
		gbrHeld(p, gbrBellJarItem, 3) && gbrHeld(p, gbrStapleItem, gbrStaplesReq) &&
		gbrHeld(p, gbrHammerItem, 1)
}

func (g *greatBrainRobbery) play(p *game.Player, npcID int, variant string) bool {
	return g.rt.startTranscript(p, npcID, gbrPage, variant, nil)
}

func (g *greatBrainRobbery) playSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	return g.rt.startTranscriptSelect(p, npcID, gbrPage, variant, nil, selectFn)
}

func gbrSelectCondition(conditionID string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for _, step := range steps {
			if step.Type == "condition" && step.ID == conditionID {
				return []definition.DialogueStep{step}
			}
		}
		return steps
	}
}

// ---- world objects / NPCs ----

func (g *greatBrainRobbery) swapObject(tile game.Location, fromIDs map[int]bool, newID int) {
	manager := g.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, obj := range manager.ObjectsAt(tile) {
		if fromIDs[obj.ID()] {
			manager.Deregister(obj, true)
		}
	}
	if newID > 0 {
		manager.Register(game.NewGameObject(newID, tile, 10, 0, nil), true)
	}
}

func (g *greatBrainRobbery) ensureObject(tile game.Location, wanted int, ids map[int]bool) {
	manager := g.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, obj := range manager.ObjectsAt(tile) {
		if obj.ID() == wanted {
			return
		}
	}
	g.swapObject(tile, ids, wanted)
}

func (g *greatBrainRobbery) crateObjectFor(p *game.Player) int {
	stage := g.stage(p)
	switch {
	case stage >= gbrStageDoctorSent:
		return 0
	case stage >= gbrStageOrder:
		return gbrCrateClosed
	case stage >= gbrStageCatsFilled:
		return gbrCrateFilled
	case stage >= gbrStageBottomBuilt:
		return gbrCrateEmpty
	case stage >= gbrStageCrateBuilt:
		return gbrCrateBottomles
	default:
		return gbrCrateHotspot
	}
}

func (g *greatBrainRobbery) ensureQuestObjects(p *game.Player) {
	statue := gbrStatueObj
	if g.stage(p) >= gbrStageSpied {
		statue = gbrStatuePulled
	}
	g.ensureObject(gbrStatueTile, statue, map[int]bool{gbrStatueObj: true, gbrStatuePulled: true})
	g.ensureObject(gbrPeepholeTile, gbrPeepholeObj, map[int]bool{gbrPeepholeObj: true})
	stairs := gbrBrokenStairs
	if gbrFlag(p, gbrAttrStairsFix) {
		stairs = gbrFixedStairs
	}
	g.ensureObject(gbrStairsTile, stairs, map[int]bool{gbrBrokenStairs: true, gbrFixedStairs: true})
	if wanted := g.crateObjectFor(p); wanted > 0 {
		g.ensureObject(gbrCrateTile, wanted, gbrCrateIDs)
	} else {
		g.swapObject(gbrCrateTile, gbrCrateIDs, 0)
	}
}

func (g *greatBrainRobbery) npcEntry(p *game.Player) map[string]*game.NPC {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry := g.npcs[p]
	if entry == nil {
		entry = map[string]*game.NPC{}
		g.npcs[p] = entry
	}
	return entry
}

func (g *greatBrainRobbery) ensureNPC(p *game.Player, key string, id int, tile game.Location) {
	entry := g.npcEntry(p)
	if entry[key] == nil {
		entry[key] = p81SpawnOwner(g.api, id, tile, p)
	}
}

func (g *greatBrainRobbery) ensureWorldNPCs(p *game.Player) {
	g.ensureNPC(p, "tranqMos", gbrTranquilityChat, gbrTranqMos)
	g.ensureNPC(p, "tranqHarmony", gbrTranquilityChat, gbrTranqHarmony)
	g.ensureNPC(p, "tranqBasement", gbrTranquilityChat, gbrTranqBasement)
	if g.stage(p) >= gbrStageList {
		g.ensureNPC(p, "doctor", gbrFenkenstrainNPC, gbrDoctorTile)
	}
	if g.stage(p) == gbrStageBoss {
		entry := g.npcEntry(p)
		if entry["migor"] == nil && entry["barrelchest"] == nil {
			g.ensureNPC(p, "migor", gbrMiGorNPC, gbrMiGorTile)
		}
	}
}

func (g *greatBrainRobbery) removeNPC(p *game.Player, key string) {
	entry := g.npcEntry(p)
	if entry[key] != nil {
		g.api.RemoveNpc(entry[key])
		delete(entry, key)
	}
}

func (g *greatBrainRobbery) spawnBarrelchest(p *game.Player) {
	g.ensureNPC(p, "barrelchest", gbrBarrelchestNPC,
		game.Location{X: gbrMiGorTile.X + 1, Y: gbrMiGorTile.Y, Z: gbrMiGorTile.Z})
}

// ---- NPC talks ----

func (g *greatBrainRobbery) talkTranquility(p *game.Player) bool {
	stage := g.stage(p)
	if stage >= gbrStageComplete && gbrFlag(p, gbrAttrLampPend) {
		if p81FreeSlots(p) > 0 {
			p81Give(p, gbrLampItem, 1)
			p.SetAttribute(gbrAttrLampPend, false)
		}
	}
	var variant string
	switch {
	case stage >= gbrStageComplete:
		variant = "post-quest-dialogue-talking-to-brother-tranquility"
	case stage >= gbrStageBossKilled:
		variant = "talking-to-brother-tranquility"
		g.quest.Complete(p, CompleteOptions{})
	case stage >= gbrStageOperation:
		if stage == gbrStageOperation {
			g.quest.SetStage(p, gbrStageBoss)
		}
		variant = "giving-brother-tranquility-the-good-news"
	case stage >= gbrStageList:
		variant = "talking-to-brother-tranquility-at-harmony-island"
	case stage >= gbrStageDoctorSent:
		variant = "talking-to-brother-tranquility-at-mos-le-harmless"
	case stage >= gbrStageDoctorTask:
		variant = "at-harmony-island-cursed-with-poison-gas-talking-to-brother-tranquility-after-reciting-the-prayer-talking-to-brother-tranquility-again"
	case stage == gbrStageWarded:
		variant = "at-harmony-island-cursed-with-poison-gas-talking-to-brother-tranquility-after-reciting-the-prayer"
	case stage == gbrStageGas:
		variant = "at-harmony-island-cursed-with-poison-gas-talking-to-brother-tranquility"
	case stage >= gbrStageReported:
		variant = "reporting-back-to-brother-tranquility-talking-to-brother-tranquility-at-mos-le-harmless"
	case stage >= gbrStageSpied:
		variant = "reporting-back-to-brother-tranquility"
	case stage >= gbrStageStarted:
		variant = "starting-off-talking-to-brother-tranquility-again-after-being-teleported-to-harmony-island"
	default:
		variant = "starting-off"
	}
	return g.play(p, gbrTranquilityChat, variant)
}

func (g *greatBrainRobbery) talkRufus(p *game.Player) bool {
	stage := g.stage(p)
	if stage >= gbrStageOrder && stage < gbrStageDoctorSent && !gbrHeld(p, gbrOrderItem, 1) {
		gbrGive(p, gbrOrderItem, 1)
	}
	variant := "talking-to-rufus"
	if stage >= gbrStageCrateBuilt {
		variant = "talking-to-rufus-talking-to-rufus-again"
	}
	return g.play(p, gbrRufusChat, variant)
}

func (g *greatBrainRobbery) talkFenkenstrainHarmony(p *game.Player) bool {
	stage := g.stage(p)
	switch {
	case stage >= gbrStageComplete:
		return g.play(p, gbrFenkenstrainNPC, "post-quest-dialogue-talking-to-dr-fenkenstrain")
	case stage >= gbrStageOperation:
		return g.play(p, gbrFenkenstrainNPC, "retrieving-the-items-for-dr-fenkenstrain-talking-to-dr-fenkenstrain-again")
	case gbrAllImplements(p):
		return g.play(p, gbrFenkenstrainNPC, "retrieving-the-items-for-dr-fenkenstrain-retrieving-the-items-for-dr-fenkenstrain-checking-the-requirements")
	case !gbrFlag(p, gbrAttrDocList):
		gbrSetFlag(p, gbrAttrDocList)
		return g.play(p, gbrFenkenstrainNPC, "talking-to-dr-fenkenstrain-at-harmony-island")
	default:
		return g.play(p, gbrFenkenstrainNPC, "talking-to-dr-fenkenstrain-at-harmony-island-talking-to-dr-fenkenstrain-again")
	}
}

func (g *greatBrainRobbery) talkFenkenstrainCastle(p *game.Player) bool {
	stage := g.stage(p)
	if !gbrFlag(p, gbrAttrDocTold) {
		gbrSetFlag(p, gbrAttrDocTold)
		g.ensureStage(p, gbrStageDoctorTold)
		return g.play(p, gbrFenkenstrainNPC, "talking-to-dr-fenkenstrain")
	}
	switch {
	case stage <= gbrStageRufus:
		return g.play(p, gbrFenkenstrainNPC, "talking-to-rufus-talking-to-dr-fenkenstrain-before-building-the-crate")
	case stage == gbrStageCrateBuilt:
		return g.play(p, gbrFenkenstrainNPC, "building-the-crate-talking-to-dr-fenkenstrain-before-building-the-false-bottom")
	case stage == gbrStageBottomBuilt:
		return g.play(p, gbrFenkenstrainNPC, "building-the-crate-building-the-false-bottom-talking-to-dr-fenkenstrain-after-building-the-false-bottom")
	default:
		return g.play(p, gbrFenkenstrainNPC, "building-the-crate-storing-the-mechanical-cats-talking-to-dr-fenkenstrain-after-filling-up-the-crate-with-mechanical-cats")
	}
}

func (g *greatBrainRobbery) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	action := p81NpcOptionOf(event)
	if event.NpcID == gbrMiGorNPC {
		if (action != "Confront" && action != "Talk-to") || g.stage(p) != gbrStageBoss {
			return false
		}
		event.Handled = true
		return g.play(p, gbrMiGorNPC, "confronting-mi-gor")
	}
	if action != "Talk-to" {
		return false
	}
	switch {
	case gbrTranquilityIDs[event.NpcID]:
		event.Handled = true
		return g.talkTranquility(p)
	case gbrRufusIDs[event.NpcID]:
		if g.stage(p) < gbrStageDoctorTask {
			return false
		}
		event.Handled = true
		return g.talkRufus(p)
	case gbrFenkenIDs[event.NpcID]:
		if gbrNear(event.Location, gbrDoctorTile, 12) {
			if g.stage(p) < gbrStageList {
				return false
			}
			event.Handled = true
			return g.talkFenkenstrainHarmony(p)
		}
		if g.stage(p) < gbrStageDoctorTask {
			return false
		}
		event.Handled = true
		return g.talkFenkenstrainCastle(p)
	case gbrMonkIDs[event.NpcID]:
		stage := g.stage(p)
		if stage < gbrStageBoss || stage > gbrStageBossKilled {
			return false
		}
		event.Handled = true
		variant := "talking-to-the-cured-monks-with-partial-prayer-points"
		if p.Skills().CurrentLevel(game.SkillPrayer) >= p.Skills().MaxLevel(game.SkillPrayer) {
			variant = "talking-to-the-cured-monks-with-full-prayer-points"
		}
		return g.play(p, gbrMonkChat, variant)
	}
	return false
}

func (g *greatBrainRobbery) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if event.NpcID == gbrBarrelchestNPC {
		if p != nil {
			g.removeNPC(p, "barrelchest")
			if g.stage(p) == gbrStageBoss {
				g.quest.SetStage(p, gbrStageBossKilled)
				p.SendMessage("The Barrelchest has dropped its anchor! If you could get it fixed, then it would make a formidable weapon...")
			}
			p81Drop(p, gbrAnchorItem, 1, event.Location)
		}
		return
	}
	if !gbrSorebonesIDs[event.NpcID] || p == nil || g.stage(p) != gbrStageDoorBlown {
		return
	}
	for _, drop := range gbrSorebonesDrops {
		if p.Inventory().GetAmount(drop.id) < drop.amount {
			p81Drop(p, drop.id, drop.amount, event.Location)
			return
		}
	}
}

// ---- objects / items ----

func (g *greatBrainRobbery) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	option := p81OptionOf(event)
	claim := func() { event.Handled = true }
	switch event.ObjectID {
	case gbrStatueObj:
		if option != "pull" {
			return
		}
		claim()
		if !g.quest.IsStarted(p) || g.quest.IsComplete(p) {
			return
		}
		g.swapObject(gbrStatueTile, map[int]bool{gbrStatueObj: true}, gbrStatuePulled)
		g.playSelect(p, gbrTranquilityChat,
			"starting-off-exploring-the-island-before-investigating-the-statue-pulling-the-saradomin-statue",
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 2 {
					return steps[:2]
				}
				return steps
			})
	case gbrStatuePulled:
		if option != "climb-down" {
			return
		}
		claim()
		if !g.quest.IsStarted(p) || g.quest.IsComplete(p) {
			return
		}
		gear := gbrDivingGear(p)
		cond := "znLFz8"
		if gear {
			cond = "STglHL"
		}
		g.playSelect(p, gbrTranquilityChat,
			"starting-off-exploring-the-island-before-investigating-the-statue-pulling-the-saradomin-statue",
			gbrSelectCondition(cond))
		if gear {
			p81Move(p, gbrTunnelTile)
		}
	case gbrPeepholeObj:
		if option != "peer-through" {
			return
		}
		claim()
		if !g.quest.IsStarted(p) || g.quest.IsComplete(p) {
			p.SendMessage("You do not think there will be anything interesting to see through that.")
			return
		}
		cond := "MRxv-w"
		if gbrFlag(p, gbrAttrPeephole) {
			cond = "v0Tj_f"
		}
		g.playSelect(p, gbrTranquilityChat, "starting-off-sneaking-past-the-tunnel-into-the-library",
			gbrSelectCondition(cond))
	case gbrBrokenStairs:
		g.handleBrokenStairs(event, option)
	case gbrFixedStairs:
		if option != "climb" {
			return
		}
		claim()
		if g.quest.IsStarted(p) && !g.quest.IsComplete(p) {
			p81Move(p, gbrSecretTile)
		}
	case gbrLockerObj:
		if option == "open" {
			claim()
			g.swapObject(event.Location, map[int]bool{gbrLockerObj: true}, gbrLockerOpenObj)
		}
	case gbrLockerOpenObj:
		if option == "close" {
			claim()
			g.swapObject(event.Location, map[int]bool{gbrLockerOpenObj: true}, gbrLockerObj)
		} else if option == "search" {
			claim()
			if g.stage(p) < gbrStageList || g.quest.IsComplete(p) {
				p.SendMessage("You do not need some fuse from there right now.")
				return
			}
			g.play(p, gbrFenkenstrainNPC, "retrieving-the-items-for-dr-fenkenstrain-zombie-ship-taking-the-fuse")
		}
	case gbrBookcaseObj:
		if option != "search" || !gbrNear(event.Location, gbrBookcaseTile, 2) {
			return
		}
		claim()
		if g.stage(p) < gbrStageReported || g.quest.IsComplete(p) {
			p.SendMessage("You search the books...")
			p.SendMessage("You find nothing to interest you.")
			return
		}
		g.play(p, gbrTranquilityChat, "finding-the-book-of-prayers")
	case gbrCrateHotspot:
		if option != "build" {
			return
		}
		claim()
		if g.stage(p) < gbrStageRufus || g.quest.IsComplete(p) {
			return
		}
		built := gbrCanBuildCrate(p)
		if built {
			p81Delete(p, gbrCratePart, gbrCrateParts)
			gbrDeleteNails(p, gbrCrateNails)
			p.SetAttribute(gbrAttrCats, 0)
			g.swapObject(gbrCrateTile, map[int]bool{gbrCrateHotspot: true}, gbrCrateBottomles)
			g.ensureStage(p, gbrStageCrateBuilt)
		}
		g.play(p, gbrFenkenstrainNPC, "building-the-crate")
	case gbrCrateBottomles:
		if option != "add-bottom" {
			return
		}
		claim()
		if g.stage(p) == gbrStageCrateBuilt {
			g.play(p, gbrFenkenstrainNPC, "building-the-crate-building-the-false-bottom")
		}
	}
}

func (g *greatBrainRobbery) handleBrokenStairs(event *plugins.ObjectInteractionEvent, option string) {
	if option != "repair" && option != "climb" {
		return
	}
	event.Handled = true
	p := event.Player
	if !g.quest.IsStarted(p) || g.quest.IsComplete(p) {
		return
	}
	g.mu.Lock()
	g.stairsAct[p] = option
	g.mu.Unlock()
	g.play(p, gbrTranquilityChat,
		"starting-off-exploring-the-island-before-investigating-the-statue-interacting-with-the-stairs-while-underwater")
}

func (g *greatBrainRobbery) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID == gbrOrderItem && (event.ObjectID == gbrCrateFilled || event.ObjectID == gbrCrateClosed) {
		event.Handled = true
		if g.stage(p) == gbrStageOrder {
			g.play(p, gbrFenkenstrainNPC, "smuggling-dr-fenkenstrain-out-of-the-castle-sending-dr-fenkenstrain-to-harmony-island")
		}
		return
	}
	if (event.ItemID == gbrWoodenCat || event.ItemID == gbrWoodenCatN) && event.ObjectID == gbrCrateEmpty {
		event.Handled = true
		if g.stage(p) != gbrStageBottomBuilt {
			return
		}
		p81Delete(p, event.ItemID, 1)
		p.SetAttribute(gbrAttrCats, g.catCount(p)+1)
		g.play(p, gbrFenkenstrainNPC, "building-the-crate-storing-the-mechanical-cats")
		return
	}
	if gbrCrateIDs[event.ObjectID] && g.stage(p) >= gbrStageRufus {
		event.Handled = true
		p.SendMessage("Nothing interesting happens.")
	}
}

func (g *greatBrainRobbery) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !ids[gbrFuseItem] || !ids[gbrKegItem] {
		return
	}
	event.Handled = true
	p := event.Player
	if g.stage(p) < gbrStageList || g.stage(p) > gbrStageDoorBlown {
		return
	}
	g.mu.Lock()
	g.fuseNear[p] = gbrNear(p.Location(), gbrEntranceTile, 1)
	g.mu.Unlock()
	g.play(p, gbrFenkenstrainNPC, "retrieving-the-items-for-dr-fenkenstrain-lighting-the-fuse")
}

func (g *greatBrainRobbery) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	p := event.Player
	if event.GroundItemID != gbrKegItem || g.stage(p) < gbrStageList || g.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	if gbrHeld(p, gbrKegItem, 1) {
		p.SendMessage("You already have a barrel of gunpowder. You do not need another.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You do not have enough free inventory space to take that.")
		return
	}
	g.play(p, gbrFenkenstrainNPC, "retrieving-the-items-for-dr-fenkenstrain-zombie-ship-taking-the-keg-of-gunpowder")
}

func (g *greatBrainRobbery) setBookAction(p *game.Player, action string) {
	g.mu.Lock()
	g.bookAction[p] = action
	g.mu.Unlock()
}

func (g *greatBrainRobbery) readPrayerBook(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != gbrPrayerBook {
		return false
	}
	g.setBookAction(event.Player, "read")
	gbrSetFlag(event.Player, gbrAttrBookRead)
	g.playSelect(event.Player, gbrTranquilityChat,
		"finding-the-book-of-prayers-interacting-with-the-book-of-prayers", gbrSelectCondition("HDXjv4"))
	return true
}

func (g *greatBrainRobbery) cureWithPrayerBook(p *game.Player) {
	if !gbrHeld(p, gbrPrayerBook, 1) || !gbrFlag(p, gbrAttrBookRead) || !gbrHolySymbol(p) {
		return
	}
	if !p.IsPoisoned() && !p.IsVenomed() {
		return
	}
	prayer := p.Skills().CurrentLevel(game.SkillPrayer)
	if prayer <= 0 || p.PoisonDamage() <= 0 {
		return
	}
	if p.IsVenomed() {
		lastHit := p.PoisonDamage()
		p.Skills().SetCurrentLevel(game.SkillPrayer, max(0, prayer-50), true)
		p.SetPoisonDamage(max(0, lastHit*5-4))
		p.SetVenomed(false)
		p.SendMessage("Your venom has been reduced to poison.")
		return
	}
	// Severity is ~10x the per-hit damage; cost is half the hit.
	damage := max(1, (p.PoisonDamage()+9)/10)
	cost := max(0, (damage-1)/2)
	spent := min(prayer, cost)
	p.Skills().SetCurrentLevel(game.SkillPrayer, prayer-spent, true)
	if prayer >= cost {
		p.SetPoisonDamage(0)
	} else {
		p.SetPoisonDamage(max(0, p.PoisonDamage()-spent*10))
	}
	if p.IsPoisoned() {
		p.SendMessage("...and the power of Saradomin weakens the poison.")
	} else {
		p.SendMessage("...and the power of Saradomin cures you of poison.")
	}
}

func (g *greatBrainRobbery) recitePrayerBook(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != gbrPrayerBook {
		return false
	}
	if !gbrFlag(p, gbrAttrBookRead) {
		g.setBookAction(p, "recite")
		g.playSelect(p, gbrTranquilityChat,
			"finding-the-book-of-prayers-interacting-with-the-book-of-prayers", gbrSelectCondition("hP9pnH"))
		return true
	}
	if g.stage(p) == gbrStageGas {
		cond := "5Kh-Fz"
		if gbrHolySymbol(p) {
			cond = "x-JYH8"
		}
		g.playSelect(p, gbrTranquilityChat,
			"at-harmony-island-cursed-with-poison-gas-talking-to-brother-tranquility", gbrSelectCondition(cond))
		return true
	}
	g.setBookAction(p, "recite")
	cond := "Geotyj"
	if gbrHolySymbol(p) {
		cond = "5a53gY"
	}
	g.playSelect(p, gbrTranquilityChat,
		"finding-the-book-of-prayers-interacting-with-the-book-of-prayers", gbrSelectCondition(cond))
	return true
}

func (g *greatBrainRobbery) blowWhistle(event *plugins.PluginItemActionEvent) bool {
	if event.ItemID != gbrWhistleItem || g.stage(event.Player) != gbrStageCatsFilled {
		return false
	}
	g.play(event.Player, gbrRufusChat, "smuggling-dr-fenkenstrain-out-of-the-castle-summoning-rufus")
	return true
}

func (g *greatBrainRobbery) prayOverLamp(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != gbrLampItem || !gbrHeld(p, gbrLampItem, 1) {
		return false
	}
	item := p.Inventory().Get(event.Slot)
	request := &gbrLampRequest{item: item, slot: event.Slot}
	g.mu.Lock()
	if g.lampPend[p] != nil && g.lampPend[p].slot == event.Slot && g.lampPend[p].item.ID() == item.ID() {
		g.mu.Unlock()
		return false
	}
	g.lampPend[p] = request
	g.mu.Unlock()
	g.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: 30,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, statName string) *string {
			return g.confirmLamp(p, request, skill, statName)
		},
	})
	return true
}

func (g *greatBrainRobbery) confirmLamp(p *game.Player, request *gbrLampRequest, skill int, statName string) *string {
	g.mu.Lock()
	if g.lampPend[p] != request {
		g.mu.Unlock()
		return nil
	}
	delete(g.lampPend, p)
	g.mu.Unlock()
	inv := p.Inventory()
	if held := inv.Get(request.slot); held.ID() != request.item.ID() {
		return nil
	}
	before := p.Skills().Experience(skill)
	p.Skills().AddExperienceWithMultipliers(skill, 5000, true)
	if p.Skills().Experience(skill) == before {
		return nil
	}
	inv.DeleteAtSlot(request.slot, 1, true)
	name := statName
	if name == "" {
		name = game.SkillName(skill)
	}
	text := "<col=0000ff>Your wish has been granted!</col> You have been awarded 5,000 " + name + " experience!"
	return &text
}

// ---- dialogue conditions / actions ----

func (g *greatBrainRobbery) conditionAnswer(p *game.Player, stepID string) (bool, bool) {
	g.mu.Lock()
	bookAct := g.bookAction[p]
	stairsAct := g.stairsAct[p]
	fuseNear := g.fuseNear[p]
	g.mu.Unlock()
	afflicted := p.IsPoisoned() || p.IsVenomed()
	free := p81FreeSlots(p)
	switch stepID {
	case "zsGywr":
		return !g.hasStartRequirements(p), true
	case "jfYyLX":
		return g.hasStartRequirements(p), true
	case "STglHL", "ZTi5gG":
		return gbrDivingGear(p), true
	case "0wZEHp", "znLFz8":
		return !gbrDivingGear(p), true
	case "k9SY56":
		return stairsAct == "repair" && !gbrStairsMaterials(p), true
	case "lwrLNw":
		return stairsAct == "climb" && !gbrFlag(p, gbrAttrStairsFix), true
	case "ifiDXn":
		return stairsAct == "repair" && gbrStairsMaterials(p), true
	case "dhS1ko", "lIgCfE", "ozy2bM", "TQ_hIy", "_NgwsM", "Olp2wC", "-sgLFX", "Tuzetx", "-6aApd":
		return false, true
	case "MRxv-w":
		return !gbrFlag(p, gbrAttrPeephole), true
	case "v0Tj_f":
		return gbrFlag(p, gbrAttrPeephole), true
	case "xbT4_u", "2NXPy8":
		return !gbrHeld(p, gbrPrayerBook, 1), true
	case "KgNSpr", "Dd20UD":
		return gbrHeld(p, gbrPrayerBook, 1), true
	case "pQtKI-", "hP9pnH":
		return !gbrFlag(p, gbrAttrBookRead), true
	case "2fPj_D":
		return gbrFlag(p, gbrAttrBookRead), true
	case "nxxcZ1", "5Kh-Fz":
		return !gbrHolySymbol(p), true
	case "XVf9lp", "x-JYH8":
		return gbrHolySymbol(p), true
	case "HDXjv4":
		return bookAct == "read", true
	case "Geotyj":
		return bookAct == "recite" && !gbrHolySymbol(p), true
	case "5a53gY":
		return bookAct == "recite" && gbrHolySymbol(p), true
	case "LWjR89":
		return !afflicted, true
	case "gyOFgt":
		return afflicted, true
	case "Dd9_bz":
		return p.Skills().CurrentLevel(game.SkillPrayer) <= 0, true
	case "1JqdZv":
		return p.Skills().CurrentLevel(game.SkillPrayer) > 0, true
	case "66qPLS", "FbFkPO":
		return !gbrCharos(p), true
	case "K5nAIL":
		return gbrCharos(p), true
	case "ahKuot", "jEEuzO", "K70N9u", "9ilwOr", "oqr6vd", "Ic7we3":
		return free < 1, true
	case "VqdO2N", "zAYiRc", "qNgtxQ", "tEPhpt", "zfNp3_", "NlnahY":
		return free >= 1, true
	case "n0yk8i":
		return !gbrHeld(p, gbrWhistleItem, 1), true
	case "nN85zm":
		return !gbrHeld(p, gbrCratePart, 1), true
	case "iOHuTD":
		return !gbrFlag(p, gbrAttrRufus), true
	case "gG96j4":
		return gbrFlag(p, gbrAttrRufus), true
	case "GeClIU":
		return !gbrCanBuildCrate(p), true
	case "V6O5Wk":
		return gbrCanBuildCrate(p), true
	case "CfTdWV", "VDkh8H", "yHzx5k", "YR9f06", "7Ork37", "6j_tbb":
		return true, true
	case "thuAxc":
		return !gbrCanBuildBottom(p), true
	case "7p4CMa":
		return gbrCanBuildBottom(p), true
	case "YSxZaM":
		return g.catCount(p) < gbrCatTarget, true
	case "1WI7yE":
		return g.catCount(p) >= gbrCatTarget, true
	case "luP6Sa":
		return gbrEquipped(p, game.HeadSlot, gbrFishbowl), true
	case "rUSl3k":
		return gbrCharos(p) && !gbrEquipped(p, game.HeadSlot, gbrFishbowl), true
	case "UWnXBQ":
		return gbrHeld(p, gbrFuseItem, 1), true
	case "jaDawz":
		return gbrHeld(p, gbrKegItem, 1), true
	case "tX9fK6":
		return !fuseNear, true
	case "CnQmqi":
		return !gbrHeld(p, gbrTinderbox, 1), true
	case "QgHr_7":
		return gbrHeld(p, gbrTinderbox, 1), true
	case "kKgbe0":
		return gbrHeld(p, gbrHammerItem, 1), true
	case "SQWmiM":
		return gbrHeld(p, gbrStapleItem, gbrStaplesReq), true
	case "qPsu7i":
		return gbrHeld(p, gbrClampItem, 1), true
	case "9v7JyY":
		return gbrHeld(p, gbrTongsItem, 1), true
	case "sSVXIU":
		return gbrHeld(p, gbrBellJarItem, 1) && !gbrHeld(p, gbrBellJarItem, 2), true
	case "DLBFty":
		return gbrHeld(p, gbrBellJarItem, 2), true
	case "oVNz0H":
		return !gbrAllImplements(p), true
	case "5XpYrd":
		return gbrAllImplements(p), true
	case "xsj1t-":
		return g.stage(p) >= gbrStageBossKilled, true
	}
	return false, false
}

func (g *greatBrainRobbery) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !gbrChatheads[event.NpcID] {
		return nil
	}
	if answer, ok := g.conditionAnswer(event.Player, event.StepID); ok {
		return p81Answer(answer)
	}
	return nil
}

func (g *greatBrainRobbery) sendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (g *greatBrainRobbery) handleConditionEffect(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || !gbrChatheads[event.NPCID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "MRxv-w":
		gbrSetFlag(p, gbrAttrPeephole)
		if g.stage(p) == gbrStageStarted {
			g.quest.SetStage(p, gbrStageSpied)
		}
	case "ifiDXn":
		gbrDeleteNails(p, gbrStairsNails)
		p81Delete(p, gbrPlankItem, gbrStairsPlanks)
		g.swapObject(gbrStairsTile, map[int]bool{gbrBrokenStairs: true}, gbrFixedStairs)
		gbrSetFlag(p, gbrAttrStairsFix)
	case "VqdO2N":
		gbrSetFlag(p, gbrAttrRufus)
		if !gbrHeld(p, gbrCratePart, 1) {
			gbrGive(p, gbrCratePart, gbrCrateParts)
		}
		g.ensureStage(p, gbrStageRufus)
	case "zAYiRc":
		gbrSetFlag(p, gbrAttrRufus)
		if !gbrHeld(p, gbrWhistleItem, 1) {
			gbrGive(p, gbrWhistleItem, 1)
		}
		g.ensureStage(p, gbrStageRufus)
	case "qNgtxQ":
		gbrGive(p, gbrWhistleItem, 1)
	case "tEPhpt":
		gbrGive(p, gbrCratePart, gbrCrateParts)
	case "VDkh8H":
		p81Delete(p, gbrPlankItem, gbrBottomPlanks)
		gbrDeleteNails(p, gbrBottomNails)
		g.swapObject(gbrCrateTile, map[int]bool{gbrCrateBottomles: true}, gbrCrateEmpty)
		g.ensureStage(p, gbrStageBottomBuilt)
	case "1WI7yE":
		g.swapObject(gbrCrateTile, map[int]bool{gbrCrateEmpty: true}, gbrCrateFilled)
		g.ensureStage(p, gbrStageCatsFilled)
	case "QgHr_7":
		p81Delete(p, gbrFuseItem, 1)
		p81Delete(p, gbrKegItem, 1)
		g.sendVarbit(p, gbrVarbitEntrance, 5)
		g.ensureStage(p, gbrStageDoorBlown)
	case "5XpYrd":
		p81Delete(p, gbrClampItem, 1)
		p81Delete(p, gbrTongsItem, 1)
		p81Delete(p, gbrBellJarItem, 3)
		p81Delete(p, gbrStapleItem, gbrStaplesReq)
		p81Delete(p, gbrHammerItem, 1)
		g.ensureStage(p, gbrStageOperation)
		g.sendVarbit(p, gbrVarbitMonk, 1)
	}
}

func (g *greatBrainRobbery) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Hook != gbrStartHook || !gbrTranquilityIDs[event.NPCID] {
		return
	}
	if g.stage(event.Player) == 0 && g.hasStartRequirements(event.Player) {
		g.quest.SetStage(event.Player, gbrStageStarted)
	}
}

func (g *greatBrainRobbery) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || !gbrChatheads[event.NPCID] {
		return
	}
	p := event.Player
	handled := func() { event.Handled = true }
	switch event.StepID {
	case "rsYDSe":
		handled()
		if g.hasStartRequirements(p) {
			g.quest.SetStage(p, gbrStageStarted)
			p81Move(p, gbrHarmonyTile)
		}
	case "tfWNLf", "F6MVz8":
		handled()
		p81Move(p, gbrMosTile)
	case "HRJL7U":
		handled()
		g.ensureStage(p, gbrStageReported)
		p81Move(p, gbrMosTile)
	case "RzcjDw":
		handled()
		g.quest.SetStage(p, gbrStageGas)
		p81Move(p, gbrHarmonyTile)
	case "UoQUsd":
		handled()
		g.quest.SetStage(p, gbrStageDoctorTask)
		p81Move(p, gbrMosTile)
	case "JfLzr7":
		handled()
		g.quest.SetStage(p, gbrStageList)
		g.ensureWorldNPCs(p)
		p81Move(p, gbrHarmonyTile)
	case "DjDfxn":
		gbrGive(p, gbrPrayerBook, 1)
		g.ensureStage(p, gbrStageBook)
	case "5iPKK_":
		handled()
		gbrGive(p, gbrFuseItem, 1)
	case "I3miMQ":
		handled()
		gbrGive(p, gbrKegItem, 1)
	case "7ypfDH":
		handled()
		gbrGive(p, gbrWhistleItem, 1)
	case "yEM6vg":
		handled()
		gbrGive(p, gbrCratePart, gbrCrateParts)
	case "0ckhw5":
		handled()
		p81Delete(p, gbrWhistleItem, 1)
		if !gbrGive(p, gbrOrderItem, 1) {
			gbrGive(p, gbrWhistleItem, 1)
			return
		}
		g.swapObject(gbrCrateTile, map[int]bool{gbrCrateFilled: true}, gbrCrateClosed)
		g.ensureStage(p, gbrStageOrder)
	case "A61QHe":
		p81Delete(p, gbrOrderItem, 1)
		g.swapObject(gbrCrateTile, map[int]bool{gbrCrateClosed: true, gbrCrateFilled: true}, 0)
		g.ensureStage(p, gbrStageDoctorSent)
	case "9qzrXT":
		g.ensureStage(p, gbrStageWarded)
	case "LvauA0":
		handled()
		p.SendMessage("The temple door explodes, leaving a sizeable hole.")
		g.ensureStage(p, gbrStageDoorBlown)
	case "95z_Qu":
		handled()
		p.Skills().SetCurrentLevel(game.SkillPrayer, p.Skills().MaxLevel(game.SkillPrayer), true)
		p.SendMessage("The player is restored with full Prayer points.")
	case "tMiAlp":
		handled()
		p.SendMessage("You think " + itoaSmall(max(0, gbrCatTarget-g.catCount(p))) + " more will cover it.")
	case "ib-nyK":
		handled()
		p.SendMessage("Mi-Gor teleports away and Barrelchest strikes the player with its anchor.")
		g.removeNPC(p, "migor")
		g.spawnBarrelchest(p)
	case "0ayRsR":
		handled()
		p.SendMessage("Barrelchest rises up from the ground behind Mi-Gor.")
	case "gtjBNw":
		handled()
		p.SendMessage("The monk blesses the player with a symbol of Saradomin over the player's head.")
	case "61sNa3":
		handled()
		p.SendMessage("A redacted cutscene of Dr Fenkenstrain operating on a brain has been replaced with a kitten playing with a ball of string.")
	case "c9bmGx":
		handled()
		p.SendMessage("A cutscene begins.")
	case "C2JcKC":
		handled()
		p.SendMessage("The cutscene ends.")
	case "gxfU1O":
		handled()
		p.SendMessage("A cutscene starts with the player pondering on where to get the cats...")
	case "ubN0Yb":
		handled()
		p.SendMessage("Elfinlocks walks by Rufus' store with their mechanical cat.")
	case "l0AWhd":
		handled()
		p81Move(p, gbrTranqHarmony)
		p.SendMessage("The player collapses, and is sent back to the granary.")
	case "rCFhoj":
		handled()
	case "hnbBxH":
		handled()
		g.cureWithPrayerBook(p)
	case "vPCEhg":
		handled()
		p.SendMessage("The player enters water-flooded stairs.")
	case "734DAl":
		handled()
		p.SendMessage("The player begins building the crate and may bend a few nails.")
	}
}

func (g *greatBrainRobbery) handleDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request.ObjectID != gbrEntranceObj || !gbrNear(request.Location, gbrEntranceTile, 1) {
		return
	}
	p := request.Player
	if p == nil || !g.quest.IsStarted(p) || g.quest.IsComplete(p) || g.stage(p) >= gbrStageDoorBlown {
		return
	}
	request.Handled = true
	p.SendMessage("You cannot go in there now; it would probably give away the monks' plan.")
}

func (g *greatBrainRobbery) handleLadders(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	if request.ObjectID == gbrBrokenStairs && g.quest.IsStarted(p) && !g.quest.IsComplete(p) {
		request.Handled = true
		option := "climb"
		if request.ClickType == 1 {
			option = "repair"
		}
		g.handleBrokenStairs(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: request.ObjectID,
			Option: option, HasOption: true, Location: gbrStairsTile,
		}, option)
	}
	if request.ObjectID == gbrFixedStairs &&
		g.quest.IsStarted(p) && !g.quest.IsComplete(p) {
		request.Handled = true
		p81Move(p, gbrSecretTile)
	}
}

func (g *greatBrainRobbery) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event.Key != "great_brain_robbery" || event.Player == nil {
		return
	}
	g.ensureWorldNPCs(event.Player)
}

func (g *greatBrainRobbery) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	g.ensureQuestObjects(p)
	g.ensureWorldNPCs(p)
	if g.stage(p) >= gbrStageOperation {
		g.sendVarbit(p, gbrVarbitMonk, 1)
	}
	entrance := 0
	if g.stage(p) >= gbrStageDoorBlown {
		entrance = 5
	}
	g.sendVarbit(p, gbrVarbitEntrance, entrance)
}

func (g *greatBrainRobbery) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	g.mu.Lock()
	entry := g.npcs[p]
	delete(g.npcs, p)
	delete(g.bookAction, p)
	delete(g.stairsAct, p)
	delete(g.fuseNear, p)
	delete(g.lampPend, p)
	g.mu.Unlock()
	for _, npc := range entry {
		g.api.RemoveNpc(npc)
	}
}

func (g *greatBrainRobbery) grantRewards(p *game.Player) {
	p.Skills().AddExperiences(game.SkillPrayer, 6000)
	p.Skills().AddExperiences(game.SkillCrafting, 3000)
	p.Skills().AddExperiences(game.SkillConstruction, 2000)
	if p81FreeSlots(p) > 0 {
		p81Give(p, gbrLampItem, 1)
		p.SetAttribute(gbrAttrLampPend, false)
	} else {
		p.SetAttribute(gbrAttrLampPend, true)
	}
}

func (g *greatBrainRobbery) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= gbrStageComplete:
		return []string{
			"<str>Brother Tranquility asked me to help the monks of Harmony</str>",
			"<str>Island, whose brains had been swapped into zombie pirates.</str>",
			"<str>I spied on Mi-Gor, warded the granary against the gas and</str>",
			"<str>brought Dr Fenkenstrain to reverse the operations.</str>",
			"<str>I defeated Mi-Gor's Barrelchest, and the monks rewarded me.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= gbrStageBossKilled:
		return []string{"I defeated the Barrelchest. I should report back to", "<col=800000>Brother Tranquility</col> for my reward."}
	case stage >= gbrStageBoss:
		return []string{"Dr Fenkenstrain has finished the operations.", "I must deal with <col=800000>Mi-Gor</col> in the monastery; the", "cured monks can bless me before I go."}
	case stage >= gbrStageOperation:
		return []string{"The operation is done. I should speak to", "<col=800000>Brother Tranquility</col>."}
	case stage >= gbrStageList:
		return []string{
			"Dr Fenkenstrain needs a cranial clamp, brain tongs, three bell",
			"jars, thirty skull staples and a hammer.",
			"The implements are held by the <col=800000>Sorebones</col> in the",
			"monastery; the fuse is in the ship's locker and the gunpowder keg",
			"on its upper deck. I must blow the temple door open.",
		}
	case stage >= gbrStageDoctorSent:
		return []string{"The crate was shipped. I should speak to", "<col=800000>Brother Tranquility</col> at Mos Le'Harmless", "for transport back to Harmony."}
	case stage >= gbrStageRufus:
		return []string{
			"I need to build Rufus' meat crate in Fenkenstrain's castle,",
			"add a false bottom, fill it with ten wooden cats and blow the",
			"<col=800000>wolf whistle</col> so he inspects the shipment.",
		}
	case stage >= gbrStageDoctorTask:
		return []string{"I must ask <col=800000>Dr Fenkenstrain</col> in his castle to", "help the monks, and arrange transport to Harmony Island."}
	case stage >= gbrStageWarded:
		return []string{
			"The granary is warded against the pirates' gas.",
			"I should speak to <col=800000>Brother Tranquility</col> about",
			"getting the monks' brains put back in the right bodies.",
		}
	case stage >= gbrStageGas:
		return []string{
			"The pirates have released the gas! I must wear my holy symbol",
			"and recite the <col=800000>prayer from the book</col> inside the",
			"granary to ward it off.",
		}
	case stage >= gbrStageBook:
		return []string{
			"I have the book of prayers. I should read it, wear a",
			"<col=800000>holy symbol</col> and speak to",
			"<col=800000>Brother Tranquility</col> at Mos Le'Harmless",
			"for transport back to Harmony Island.",
		}
	case stage >= gbrStageSpied:
		return []string{
			"I overheard Mi-Gor planning to knock the monks out with",
			"sleeping gas. I must warn <col=800000>Brother Tranquility</col>.",
		}
	case stage >= gbrStageStarted:
		return []string{
			"Brother Tranquility took me to Harmony Island, where zombie",
			"pirates have overrun the monastery.",
			"The secret tunnel is under the <col=800000>Saradomin statue</col>",
			"in the garden; I need my diving apparatus and fishbowl helmet",
			"to swim the flooded tunnel.",
		}
	}
	return []string{
		"I can start this quest by talking to",
		"<col=800000>Brother Tranquility</col> at Mos Le'Harmless.",
	}
}

func registerGreatBrainRobbery(rt *runtime, api *plugins.Api) *greatBrainRobbery {
	g := &greatBrainRobbery{
		rt: rt, api: api,
		bookAction: map[*game.Player]string{},
		stairsAct:  map[*game.Player]string{},
		fuseNear:   map[*game.Player]bool{},
		lampPend:   map[*game.Player]*gbrLampRequest{},
		npcs:       map[*game.Player]map[string]*game.NPC{},
	}
	for _, key := range []string{gbrAttrPeephole, gbrAttrBookRead, gbrAttrStairsFix,
		gbrAttrRufus, gbrAttrDocTold, gbrAttrDocList, gbrAttrCats} {
		api.PersistAttribute(key)
	}
	api.PersistAttribute(gbrAttrLampPend, false)

	g.quest = rt.registerQuest(api, QuestDef{
		Key: "great_brain_robbery", Name: gbrPage,
		VarpID: gbrVarp, HasVarp: true,
		VarpValue: func(stage int, p *game.Player) int {
			return gbrWireValues[min(max(stage, 0), gbrStageComplete)]
		},
		StartedValue: intPtr(gbrStageStarted), CompletionValue: intPtr(gbrStageComplete),
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 6000, Label: "Prayer"},
			{SkillID: game.SkillCrafting, Amount: 3000, Label: "Crafting"},
			{SkillID: game.SkillConstruction, Amount: 2000, Label: "Construction"},
		},
		RewardItemLabel: "Blessed lamp (5,000 XP in a skill of your choice)",
		OtherRewards:    []string{"Barrelchest anchor (from the Barrelchest)"},
		BuildJournal:    g.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			g.grantRewards(p)
		},
	})

	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleNpcInteraction, "Confront": g.handleNpcInteraction,
	})
	api.OnNpcDeath(g.handleNpcDeath)
	api.OnObjectInteraction(g.handleObjectInteraction)
	api.OnItemOnObject(g.handleItemOnObject, nil)
	api.OnItemOnItem(g.handleItemOnItem, nil)
	api.OnItemActionNamed("Prayer book", map[string]plugins.ItemActionHandler{
		"Read": g.readPrayerBook, "Recite-prayer": g.recitePrayerBook,
	}, nil)
	api.OnCustomEvent("poison:cure-from-orb", func(payload any) {
		if event, ok := payload.(*consumables.CureFromOrbRequest); ok && !event.Handled {
			event.Handled = g.recitePrayerBook(&plugins.PluginItemActionEvent{
				Player: event.Player, ItemID: gbrPrayerBook})
		}
	})
	api.OnItemActionNamed("Wolf whistle", map[string]plugins.ItemActionHandler{
		"Blow": g.blowWhistle,
	}, nil)
	api.OnItemActionNamed("Blessed lamp", map[string]plugins.ItemActionHandler{
		"Pray-over": g.prayOverLamp,
	}, nil)
	api.OnGroundItemPickup(g.handleGroundItemPickup)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleHook)
	api.OnCustomEvent("npc-dialogue:condition", g.handleConditionEffect)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnCustomEvent("door:toggle", g.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", g.handleLadders)
	api.OnCustomEvent("quest:stage-changed", g.handleStageChanged)
	api.OnZoneEnter(gbrMonasteryZone.pluginZone(), func(event *plugins.ZoneEvent) {
		g.ensureWorldNPCs(event.Player)
	})
	api.OnZoneEnter(gbrBasementZone.pluginZone(), func(event *plugins.ZoneEvent) {
		g.ensureWorldNPCs(event.Player)
	})
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(g.handleLogout)
	return g
}
