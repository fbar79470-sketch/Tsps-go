package quests

import (
	"reflect"
	"strings"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Forgettable Tale... (members), ported from
// ForgettableTale.Quest.js (1,771 lines).
//
// The words come from the "Forgettable Tale..." transcript
// page; this file supplies the variant selectors, the
// prose-condition answers, the Kelda hops patch and
// Keldagrim brewery brewing, the Red Axe tunnel sequence,
// the memory-wipe cutscene and the reward.
//
// The stage numbers below are durable plugin stages.
// nativeProgress maps them to the native cache phases.
// Stage varbit: 822 "forget_quest" (varp 521, bits 0-7).
// The value order is this plugin's own; no cache consumer
// of 822 exists beyond the quest list. The sibling bits of
// varp 521 are driven the way the cache expects:
// 823 forget_farming (0-3 weeds->raked, 4-7 growing,
// 8 grown), 825 forget_boarding_removed,
// 826/827/828 forget_seed2/3/4_given (rowdy/Gauss/Khorvak),
// 829/830/831 ..._told, 833/834/835
// forget_room2_bookcase/paper1/paper2, 837
// forget_region_status, 838 forget_beer_given. Brewing
// varbits 736 brewing_vat_varbit_1 (water 1, malt 2,
// hops 68, yeast 69, brewed 71) and 738
// brewing_barrel_varbit_1 (3 = stout in the barrel) live
// on varp 510.
//
// Stages (varbit 822): 1 started, 2 dwarf told, 3 beer
// given + first seed, 4 four seeds, 5 Rind asked,
// 6 seeds planted, 7 hops harvested, 8 stout brewed,
// 9 stout collected, 10 story heard, 11 Veldaban briefed,
// 12 boarding removed, 13 tunnel entered, 14 eavesdropped,
// 15 archive searched, 16 memory wiped, 17 Veldaban told,
// 18 complete.
//
// Requirements: 22 Cooking, 17 Farming, The Giant Dwarf
// and Fishing Contest.
//
// Rewards: 2 Quest Points, 5,000 Cooking and Farming XP,
// 2 x Dwarven stout(m).
//
// Gaps / approximations (upstream's own, kept):
//   - The tunnel's cart platforms and junction interface
//     are not on this server's map (only Room 1's
//     machinery/box/cart, the listening room, the archive
//     and the cave entrances are placed). The nine junction
//     configurations are compressed into one solve per
//     chasm: search the box for stones, use the machinery,
//     then ride the cart.
//   - The secret minecart object is not placed at the
//     Keldagrim station; once the director has the boarding
//     removed, the southern cart conductor sends the player
//     into the tunnel.
//   - Cutscenes play their transcript lines and move the
//     player; no camera/interface effects.
//   - The Keldagrim pot and rake ground spawns are the
//     world's; a beer glass must be brought (pouring the
//     barrel needs one).
//   - The King's Axe Inn barman's post-brewing line is not
//     wired (hijacking his normal pub menu would stop beer
//     sales); the Laughing Miner barmaid's lost-stout
//     replacement is.
//   - Kelda hops grow and the stout ferments in 15 minutes;
//     agent:advance-time moves it.
//
// Fail-closed seams (named):
//   - Prerequisite "giant_dwarf" is not registered in Go
//     yet: k132aQuestComplete reads an unregistered key as
//     false, so the start action refuses until The Giant
//     Dwarf lands (upstream key "giant_dwarf", stage
//     attribute "quest.giant_dwarf.stage").
//   - Multiloc refresh (patch/vat/barrel/boarding) needs
//     the ObjectManager Find seam plus a session with
//     SendObject/SendObjectRemoval; without either, only
//     the varbit is sent and the loc re-renders on region
//     reload.
//   - Item names for the rowdy dwarf's [item] line come
//     from the player's item-definition source; without it
//     the line reads "item" (upstream's fallback).
//   - The "Continues below" resume reads the transcript
//     record through rt.transcripts; without that seam the
//     action plays no steps.

const (
	ftalePage = "Forgettable Tale..."

	ftaleVeldaban    = 2228
	ftaleVeldaban2   = 6045 // the Keldagrim spawn
	ftaleGiantStage  = "quest.giant_dwarf.stage"
	ftaleGiantStart  = 5
	ftaleGiantDone   = 50
	ftaleCompanyAttr = "quest.giant_dwarf.company"

	ftaleDrunkDwarf    = 322 // random-event twin
	ftaleDrunkDwarf2   = 2408
	ftaleDrunkDwarf4   = 2429 // cutscene twin
	ftaleDrunkDwarf5   = 4305
	ftaleDrunkDwarfKel = 3198 // dwarf_city_drunken_dwarf_multi, east Keldagrim spawn

	ftaleRedAxeDirector = 2227
	ftaleCutscenePatron = 2425 // forget_cutscene_patron2

	ftaleRind        = 2375
	ftaleElstan      = 2663
	ftaleBarmaid     = 2383 // the Laughing Miner
	ftaleRowdy       = 2393
	ftaleRowdy2      = 2430
	ftaleGauss       = 2402
	ftaleGauss2      = 2428
	ftaleKhorvak     = 4895
	ftaleKeldaSeed   = 6112
	ftaleKeldaHops   = 6113
	ftaleKeldaStout  = 6118
	ftaleStoneYell   = 6119 // square stone, yellow marking
	ftaleStoneGreen  = 6120 // square stone, green marking
	ftaleLetter      = 6121 // for Elstan of Falador
	ftaleBeer        = 1917
	ftaleBeer2       = 1918
	ftaleBeerGlass   = 1919
	ftaleQuestGlass  = 6123
	ftaleDwarfStout  = 1913
	ftaleAleYeast    = 5767
	ftaleBarleyMalt  = 6008
	ftaleBucketWater = 1929
	ftaleBucket      = 1925
	ftaleKebab       = 1971
	ftaleRake        = 5341
	ftaleSeedDibber  = 5343
	ftaleMarrentill  = 5292
	ftaleStoutM      = 5747
	ftalePot         = 1931

	ftalePatchMulti  = 8877 // farming_hops_patch_keldagrim, varbit-823 multiloc
	ftaleMachinery   = 8878 // Control
	ftaleRoomBox     = 8879 // Search
	ftalePuzzleIn    = 8881 // cave entrance, Go-through
	ftalePuzzleOut   = 8882
	ftaleStoryPrev   = 8883 // cave entrance, Enter
	ftaleStoryNext   = 8884 // cave entrance, Enter
	ftaleTunnelCart  = 8924 // Ride/Return
	ftaleReturnCart  = 8925 // Ride
	ftaleBookcase    = 8910 // Search
	ftaleCrateAdmin  = 8914 // Search
	ftaleCrateLetter = 8915 // Search
	ftaleCrateReport = 8916 // Search
	ftaleBoarded     = 8885 // keldagrim_boardedupdoor_multi, varbit-825 multiloc
	ftaleVatBase     = 11670
	ftaleBarrelBase  = 24957
	ftaleKeldaBarrel = 8870  // Level
	ftaleVatValve    = 23936 // Turn

	ftaleVarp          = 521
	ftaleVarbitStage   = 822 // forget_quest
	ftaleVarbitFarming = 823 // forget_farming
	ftaleVarbitBoard   = 825 // forget_boarding_removed
	ftaleVarbitSeed2   = 826
	ftaleVarbitSeed3   = 827
	ftaleVarbitSeed4   = 828
	ftaleVarbitTold2   = 829
	ftaleVarbitTold3   = 830
	ftaleVarbitTold4   = 831
	ftaleVarbitBook    = 833
	ftaleVarbitPaper1  = 834
	ftaleVarbitPaper2  = 835
	ftaleVarbitRegion  = 837
	ftaleVarbitBeer    = 838
	ftaleVarbitVat     = 736 // brewing_vat_varbit_1
	ftaleVarbitBarrel  = 738 // brewing_barrel_varbit_1

	ftaleStageStarted   = 1
	ftaleStageTold      = 2
	ftaleStageBeerGiven = 3
	ftaleStageSeeds     = 4
	ftaleStageRind      = 5
	ftaleStagePlanted   = 6
	ftaleStageHarvested = 7
	ftaleStageBrewed    = 8
	ftaleStageCollected = 9
	ftaleStageStory     = 10
	ftaleStageBriefed   = 11
	ftaleStageOpened    = 12
	ftaleStageEntered   = 13
	ftaleStageEaves     = 14
	ftaleStageLibrary   = 15
	ftaleStageWitnessed = 16
	ftaleStageReported  = 17
	ftaleStageComplete  = 18

	ftalePuzzleRoom1Stones = 1
	ftalePuzzleRoom1Set    = 2
	ftalePuzzleListening   = 3
	ftalePuzzleFinalSearch = 4
	ftalePuzzleFinalStones = 5
	ftalePuzzleFinalSet    = 6
	ftalePuzzleDone        = 7

	ftaleVatWater    = 1
	ftaleVatMalt     = 2
	ftaleVatHops     = 68
	ftaleVatYeast    = 69
	ftaleVatBrewed   = 71
	ftaleBarrelStout = 3

	ftaleSeedBase    = 1
	ftaleSeedRowdy   = 2
	ftaleSeedGauss   = 4
	ftaleSeedKhorvak = 8
	ftaleAllSeeds    = ftaleSeedBase | ftaleSeedRowdy | ftaleSeedGauss | ftaleSeedKhorvak

	ftaleLibAdmin  = 1
	ftaleLibLetter = 2
	ftaleLibReport = 4
	ftaleLibBook   = 8
	ftaleLibAll    = ftaleLibAdmin | ftaleLibLetter | ftaleLibReport | ftaleLibBook

	ftaleLetterOffered   = 0
	ftaleLetterDelivered = 1
	ftaleLetterRefused   = 2
	ftaleLetterRewarded  = 3

	ftaleSeedsAttr     = "quest.forgettable_tale.seeds"
	ftaleFarmingAttr   = "quest.forgettable_tale.farming"
	ftalePlantTimeAttr = "quest.forgettable_tale.plant-time"
	ftaleVatAttr       = "quest.forgettable_tale.vat"
	ftaleVatWaterAttr  = "quest.forgettable_tale.vat-water"
	ftaleVatMaltAttr   = "quest.forgettable_tale.vat-malt"
	ftaleBrewTimeAttr  = "quest.forgettable_tale.brew-time"
	ftaleBarrelAttr    = "quest.forgettable_tale.barrel"
	ftaleBoardAttr     = "quest.forgettable_tale.boarding"
	ftaleBeerAttr      = "quest.forgettable_tale.beer-given"
	ftaleLetterAttr    = "quest.forgettable_tale.letter"
	ftaleLibraryAttr   = "quest.forgettable_tale.library"
	ftalePuzzleAttr    = "quest.forgettable_tale.puzzle"
	ftaleRequestAttr   = "quest.forgettable_tale.item-request"
	ftaleStoutAttr     = "quest.forgettable_tale.had-stout"
	ftaleConductorAttr = "quest.forgettable_tale.conductor"

	ftaleGrowMS = 15 * 60 * 1000 // wiki: 15-20 minutes
	ftaleBrewMS = 15 * 60 * 1000 // wiki: 15-20 minutes
)

var (
	ftaleVeldabanIDs = map[int]bool{ftaleVeldaban: true, ftaleVeldaban2: true}
	ftaleDrunkIDs    = map[int]bool{
		ftaleDrunkDwarf: true, ftaleDrunkDwarf2: true,
		ftaleDrunkDwarf4: true, ftaleDrunkDwarf5: true,
		ftaleDrunkDwarfKel: true,
	}
	ftaleRowdyIDs     = map[int]bool{ftaleRowdy: true, ftaleRowdy2: true}
	ftaleGaussIDs     = map[int]bool{ftaleGauss: true, ftaleGauss2: true}
	ftaleConductorIDs = map[int]bool{
		2385: true, 2386: true, 2387: true, 2388: true,
		2389: true, 2390: true, 2391: true, 2392: true,
	}
	ftaleDirectorIDs = map[int]bool{
		5998: true, 5999: true, 6000: true, 6021: true,
		6022: true, 6023: true, 6024: true,
	}
	ftaleDirectorNames = []string{
		"Purple Pewter Director",
		"Blue Opal Director",
		"Yellow Fortune Director",
		"Green Gemstone Director",
		"White Chisel Director",
		"Silver Cog Director",
		"Brown Engine Director",
	}
	ftaleCompostIDs = map[int]bool{6032: true, 6033: true, 6034: true, 6035: true}
	// Kelda hops patch transforms (8861-8869).
	ftalePatchTransforms = map[int]bool{
		8861: true, 8862: true, 8863: true, 8864: true,
		8865: true, 8866: true, 8867: true, 8868: true, 8869: true,
	}
	// Fermenting vat transforms (8871-8874).
	ftaleVatTransforms = map[int]bool{
		8871: true, 8872: true, 8873: true, 8874: true,
	}
	// Every object this quest owns, so the global object
	// handler can bail immediately.
	ftaleObjectIDs = func() map[int]bool {
		ids := map[int]bool{
			ftalePatchMulti: true, ftaleMachinery: true,
			ftaleRoomBox: true, ftalePuzzleIn: true,
			ftalePuzzleOut: true, ftaleStoryPrev: true,
			ftaleStoryNext: true, ftaleTunnelCart: true,
			ftaleReturnCart: true, ftaleBookcase: true,
			ftaleCrateAdmin: true, ftaleCrateLetter: true,
			ftaleCrateReport: true, ftaleVatBase: true,
			ftaleBarrelBase: true, ftaleKeldaBarrel: true,
			ftaleVatValve: true,
		}
		for id := range ftalePatchTransforms {
			ids[id] = true
		}
		for id := range ftaleVatTransforms {
			ids[id] = true
		}
		return ids
	}()
	ftaleQuestNPCIDs = func() map[int]bool {
		ids := map[int]bool{
			ftaleRind: true, ftaleElstan: true,
			ftaleKhorvak: true, ftaleBarmaid: true,
			ftaleRedAxeDirector: true, ftaleCutscenePatron: true,
		}
		for _, set := range []map[int]bool{
			ftaleVeldabanIDs, ftaleDrunkIDs, ftaleRowdyIDs,
			ftaleGaussIDs, ftaleConductorIDs, ftaleDirectorIDs,
		} {
			for id := range set {
				ids[id] = true
			}
		}
		return ids
	}()
	// The rowdy dwarf's random request (wiki's list, trimmed
	// to obtainable items).
	ftaleRequestItems = []int{
		592,  // ashes
		1963, // banana
		1965, // cabbage
		1942, // potato
		1013, // pink skirt
		1007, // red cape
		1939, // swamp tar
		1919, // beer glass
		530,  // bat bones
		1595, // amulet mould
		690,  // broken glass
		1005, // white apron
	}
	ftaleCompanyNames = map[int]string{
		1: "Purple Pewter",
		2: "Yellow Fortune",
		3: "Blue Opal",
		4: "Green Gemstone",
		5: "White Chisel",
		6: "Silver Cog",
		7: "Brown Engine",
	}
	ftaleVatTile       = game.Location{X: 2917, Y: 10194, Z: 1}
	ftaleBarrelTile    = game.Location{X: 2917, Y: 10193, Z: 1}
	ftaleBoardTile     = game.Location{X: 2926, Y: 10158, Z: 0}
	ftaleDwarfHouse    = game.Location{X: 2913, Y: 10224, Z: 0}
	ftaleRoom1Tile     = game.Location{X: 1861, Y: 4955, Z: 1}
	ftaleListeningTile = game.Location{X: 1888, Y: 4982, Z: 2}
	ftaleLibraryTile   = game.Location{X: 1913, Y: 4965, Z: 2}
	ftaleReturnTile    = game.Location{X: 2922, Y: 10161, Z: 0}
	// The Laughing Miner (east pub) bounds.
	ftaleEastPub = [4]int{2905, 2932, 10185, 10200}
)

type forgettableTale struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	now   func() int64 // millis; tests pin it
}

func (f *forgettableTale) stageOf(p *game.Player) int { return f.quest.GetStage(p) }

func (f *forgettableTale) play(p *game.Player, npcID int, variant string) {
	f.rt.startTranscript(p, npcID, ftalePage, variant, nil)
}

func ftaleSendVarbit(p *game.Player, varbit, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

func ftaleBoolVarbit(on bool) int {
	if on {
		return 1
	}
	return 0
}

// ---- state helpers ----

func (f *forgettableTale) seeds(p *game.Player) int { return p81Attr(p, ftaleSeedsAttr) }

func (f *forgettableTale) hasSeed(p *game.Player, bit int) bool {
	return f.seeds(p)&bit != 0
}

func (f *forgettableTale) addSeed(p *game.Player, bit int) bool {
	if f.hasSeed(p, bit) {
		return false
	}
	p.SetAttribute(ftaleSeedsAttr, f.seeds(p)|bit)
	giveReward(p, ftaleKeldaSeed, 1)
	ftaleSendVarbit(p, ftaleVarbitSeed2, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedRowdy)))
	ftaleSendVarbit(p, ftaleVarbitSeed3, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedGauss)))
	ftaleSendVarbit(p, ftaleVarbitSeed4, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedKhorvak)))
	if f.seeds(p) == ftaleAllSeeds && f.stageOf(p) < ftaleStageSeeds {
		f.quest.SetStage(p, ftaleStageSeeds)
	}
	return true
}

func (f *forgettableTale) seedCount(p *game.Player) (expected, held int) {
	for _, bit := range []int{ftaleSeedBase, ftaleSeedRowdy, ftaleSeedGauss, ftaleSeedKhorvak} {
		if f.hasSeed(p, bit) {
			expected++
		}
	}
	if p.Inventory() != nil {
		held = p.Inventory().GetAmount(ftaleKeldaSeed)
	}
	return expected, held
}

func (f *forgettableTale) lostSeeds(p *game.Player) bool {
	expected, held := f.seedCount(p)
	return expected > 0 && held < expected
}

func (f *forgettableTale) farming(p *game.Player) int { return p81Attr(p, ftaleFarmingAttr) }

func (f *forgettableTale) setFarming(p *game.Player, value int) {
	p.SetAttribute(ftaleFarmingAttr, value)
	ftaleSendVarbit(p, ftaleVarbitFarming, value)
}

func (f *forgettableTale) boardingRemoved(p *game.Player) bool {
	return p81Flag(p, ftaleBoardAttr)
}

func (f *forgettableTale) setBoardingRemoved(p *game.Player) {
	p.SetAttribute(ftaleBoardAttr, true)
	ftaleSendVarbit(p, ftaleVarbitBoard, 1)
}

func (f *forgettableTale) beerGiven(p *game.Player) bool { return p81Flag(p, ftaleBeerAttr) }

func (f *forgettableTale) setBeerGiven(p *game.Player) {
	p.SetAttribute(ftaleBeerAttr, true)
	ftaleSendVarbit(p, ftaleVarbitBeer, 1)
}

func (f *forgettableTale) letterState(p *game.Player) int { return p81Attr(p, ftaleLetterAttr) }

func (f *forgettableTale) setLetterState(p *game.Player, value int) {
	p.SetAttribute(ftaleLetterAttr, value)
}

func (f *forgettableTale) library(p *game.Player) int { return p81Attr(p, ftaleLibraryAttr) }

func (f *forgettableTale) setLibrary(p *game.Player, value int) {
	p.SetAttribute(ftaleLibraryAttr, value)
	ftaleSendVarbit(p, ftaleVarbitBook, ftaleBoolVarbit(value&ftaleLibBook != 0))
	ftaleSendVarbit(p, ftaleVarbitPaper1, ftaleBoolVarbit(value&ftaleLibLetter != 0))
	ftaleSendVarbit(p, ftaleVarbitPaper2, ftaleBoolVarbit(value&ftaleLibReport != 0))
	if value&ftaleLibAll == ftaleLibAll && f.stageOf(p) < ftaleStageLibrary &&
		!f.quest.IsComplete(p) {
		f.quest.SetStage(p, ftaleStageLibrary)
	}
}

func (f *forgettableTale) puzzle(p *game.Player) int { return p81Attr(p, ftalePuzzleAttr) }

func (f *forgettableTale) setPuzzle(p *game.Player, value int) {
	p.SetAttribute(ftalePuzzleAttr, value)
}

func (f *forgettableTale) vat(p *game.Player) int { return p81Attr(p, ftaleVatAttr) }

func (f *forgettableTale) setVat(p *game.Player, value int) {
	p.SetAttribute(ftaleVatAttr, value)
	ftaleSendVarbit(p, ftaleVarbitVat, value)
	f.refreshObject(p, ftaleVatBase, ftaleVatTile)
}

func (f *forgettableTale) barrel(p *game.Player) int { return p81Attr(p, ftaleBarrelAttr) }

func (f *forgettableTale) setBarrel(p *game.Player, value int) {
	p.SetAttribute(ftaleBarrelAttr, value)
	ftaleSendVarbit(p, ftaleVarbitBarrel, value)
	f.refreshObject(p, ftaleBarrelBase, ftaleBarrelTile)
}

func (f *forgettableTale) conductorSpoken(p *game.Player) bool {
	return p81Flag(p, ftaleConductorAttr)
}

func (f *forgettableTale) requestedItemID(p *game.Player) (int, bool) {
	value := p81Attr(p, ftaleRequestAttr)
	return value, value > 0
}

func (f *forgettableTale) ensureRequestedItem(p *game.Player) (int, bool) {
	if _, ok := f.requestedItemID(p); !ok {
		pick := ftaleRequestItems[p81RandInt(len(ftaleRequestItems))]
		p.SetAttribute(ftaleRequestAttr, pick)
		ftaleSendVarbit(p, ftaleVarbitTold2, 1) // forget_seed2_told
	}
	return f.requestedItemID(p)
}

func ftaleItemName(p *game.Player, itemID int) string {
	if name := p.ItemName(itemID); name != "" {
		return name
	}
	return "item"
}

func ftaleCompanyName(p *game.Player) string {
	if name, ok := ftaleCompanyNames[p81Attr(p, ftaleCompanyAttr)]; ok {
		return name
	}
	return "your company"
}

func ftaleHasBeer(p *game.Player) bool {
	return p81Has(p, ftaleBeer, 1) || p81Has(p, ftaleBeer2, 1)
}

func ftaleHasStout(p *game.Player) bool { return p81Has(p, ftaleKeldaStout, 1) }

func ftaleHasBeerGlass(p *game.Player) bool {
	return p81Has(p, ftaleBeerGlass, 1) || p81Has(p, ftaleQuestGlass, 1)
}

func (f *forgettableTale) questActive(p *game.Player) bool {
	return f.stageOf(p) >= ftaleStageStarted && !f.quest.IsComplete(p)
}

// continuationSteps: a wiki "Continues below at ..." stage
// direction names the line the shared tail resumes at; the
// tail itself is the matching branch further down the
// variant.
func (f *forgettableTale) continuationSteps(variant, marker string) []definition.DialogueStep {
	record := f.rt.transcriptRecord(ftalePage)
	if record == nil {
		return nil
	}
	var walk func(list []definition.DialogueStep) []definition.DialogueStep
	walk = func(list []definition.DialogueStep) []definition.DialogueStep {
		for index, step := range list {
			text := step.Text
			if text == "" {
				text = step.NPCText
			}
			if strings.HasPrefix(text, marker) {
				return list[index:]
			}
			if nested := walk(step.Steps); nested != nil {
				return nested
			}
			for _, option := range step.Options {
				if branch := walk(option.Steps); branch != nil {
					return branch
				}
			}
		}
		return nil
	}
	return walk(record.Variants[variant])
}

// ---- map object refresh ----

type ftaleObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
}

// refreshObject re-renders a varbit multiloc (varbit
// multilocs do not re-render from the varbit alone).
// Fail-closed: without the ObjectManager seam or an object
// sender session this is a no-op and the varbit alone
// carries the state until the next region reload.
func (f *forgettableTale) refreshObject(p *game.Player, objectID int, at game.Location) {
	if f.api == nil || p == nil || p.Session == nil {
		return
	}
	manager := f.api.GetObjectManager()
	if manager == nil {
		return
	}
	object := manager.Find(p, objectID, at)
	if object == nil {
		return
	}
	sender, ok := p.Session.(ftaleObjectSender)
	if !ok {
		return
	}
	loc := object.Location()
	sender.SendObjectRemoval(object.ID(), loc.X, loc.Y, loc.Z, object.Type(), object.Face())
	sender.SendObject(object.ID(), loc.X, loc.Y, loc.Z, object.Type(), object.Face())
}

func (f *forgettableTale) refreshPatch(p *game.Player) {
	for x := 2853; x <= 2856; x++ {
		for y := 10203; y <= 10206; y++ {
			f.refreshObject(p, ftalePatchMulti, game.Location{X: x, Y: y, Z: 0})
		}
	}
}

// ---- growth / brewing timers ----

func (f *forgettableTale) settleGrowth(p *game.Player) bool {
	value := f.farming(p)
	if value < 4 || value >= 8 {
		return false
	}
	at := ejAttrInt64(p.GetAttribute(ftalePlantTimeAttr))
	if at == 0 || f.now()-at < ftaleGrowMS {
		return false
	}
	f.setFarming(p, 8)
	f.refreshPatch(p)
	p.SendMessage("Perhaps I should take a look and see if my Kelda hops have grown...")
	return true
}

func (f *forgettableTale) settleBrew(p *game.Player) bool {
	if f.vat(p) != ftaleVatYeast {
		return false
	}
	at := ejAttrInt64(p.GetAttribute(ftaleBrewTimeAttr))
	if at == 0 || f.now()-at < ftaleBrewMS {
		return false
	}
	f.setVat(p, ftaleVatBrewed)
	p.SendMessage("Perhaps I should have a look and see if my Kelda Stout has brewed...")
	return true
}

func (f *forgettableTale) handleAdvanceTime(payload any) {
	var player *game.Player
	var ms int64
	if request, ok := payload.(map[string]any); ok {
		player, _ = request["player"].(*game.Player)
		ms = ejAttrInt64(request["ms"])
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() == reflect.Struct {
			if field := value.FieldByName("Player"); field.IsValid() {
				player, _ = field.Interface().(*game.Player)
			}
			if field := value.FieldByName("Ms"); field.IsValid() {
				ms = ejAttrInt64(field.Interface())
			}
		}
	}
	if player == nil || ms <= 0 {
		return
	}
	for _, key := range []string{ftalePlantTimeAttr, ftaleBrewTimeAttr} {
		if value := ejAttrInt64(player.GetAttribute(key)); value > 0 {
			player.SetAttribute(key, max(int64(1), value-ms))
		}
	}
	f.settleGrowth(player)
	f.settleBrew(player)
}

// ---- login / bootstrap sync ----

func (f *forgettableTale) syncVarbits(p *game.Player) {
	ftaleSendVarbit(p, ftaleVarbitFarming, f.farming(p))
	ftaleSendVarbit(p, ftaleVarbitBoard, ftaleBoolVarbit(f.boardingRemoved(p)))
	ftaleSendVarbit(p, ftaleVarbitSeed2, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedRowdy)))
	ftaleSendVarbit(p, ftaleVarbitSeed3, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedGauss)))
	ftaleSendVarbit(p, ftaleVarbitSeed4, ftaleBoolVarbit(f.hasSeed(p, ftaleSeedKhorvak)))
	ftaleSendVarbit(p, ftaleVarbitBook, ftaleBoolVarbit(f.library(p)&ftaleLibBook != 0))
	ftaleSendVarbit(p, ftaleVarbitPaper1, ftaleBoolVarbit(f.library(p)&ftaleLibLetter != 0))
	ftaleSendVarbit(p, ftaleVarbitPaper2, ftaleBoolVarbit(f.library(p)&ftaleLibReport != 0))
	ftaleSendVarbit(p, ftaleVarbitRegion, ftaleBoolVarbit(f.stageOf(p) >= ftaleStageEntered))
	ftaleSendVarbit(p, ftaleVarbitBeer, ftaleBoolVarbit(f.beerGiven(p)))
	ftaleSendVarbit(p, ftaleVarbitVat, f.vat(p))
	ftaleSendVarbit(p, ftaleVarbitBarrel, f.barrel(p))
}

func (f *forgettableTale) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.settleGrowth(event.Player)
	f.settleBrew(event.Player)
	f.syncVarbits(event.Player)
}

func (f *forgettableTale) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		f.syncVarbits(p)
	}
}

// ---- variant selectors ----

func (f *forgettableTale) veldabanVariant(p *game.Player) string {
	stage := f.stageOf(p)
	switch {
	case stage >= ftaleStageComplete:
		return "post-quest-talking-to-veldaban"
	case stage == 0:
		if k132aQuestComplete(f.rt, p, "fishing_contest") {
			return "starting-out-talking-to-commander-veldaban"
		}
		return "starting-out-without-fishing-contest-completed"
	case stage >= ftaleStageReported:
		return "finishing-up-talking-to-veldaban-again"
	case stage >= ftaleStageWitnessed:
		return "finishing-up-talking-to-veldaban"
	case stage >= ftaleStageBriefed:
		if f.boardingRemoved(p) {
			return "exploring-the-closed-tunnel-before-entering-the-tunnel-talking-to-veldaban-after-talking-to-the-company-director"
		}
		if f.conductorSpoken(p) {
			return "exploring-the-closed-tunnel-before-entering-the-tunnel-talking-to-veldaban-after-speaking-to-the-cart-conductor"
		}
		return "brewing-talking-to-veldaban-after-hearing-the-drunken-dwarf-s-story"
	case stage >= ftaleStageStory:
		return "brewing-talking-to-veldaban-after-hearing-the-drunken-dwarf-s-story"
	}
	return "starting-out-talking-to-commander-veldaban-again"
}

// giantOwnsVeldaban: inactive Forgettable Tale yields to
// the prerequisite quest's Veldaban dialogue.
func ftaleGiantOwnsVeldaban(p *game.Player) bool {
	stage := p81Attr(p, ftaleGiantStage)
	return stage >= ftaleGiantStart && stage < ftaleGiantDone
}

func (f *forgettableTale) drunkDwarfVariant(p *game.Player) string {
	stage := f.stageOf(p)
	switch {
	case stage >= ftaleStageCollected && stage < ftaleStageStory:
		return "brewing-talking-to-the-drunken-dwarf-after-collecting-the-kelda-stout"
	case stage >= ftaleStagePlanted && stage < ftaleStageCollected:
		return "brewing-talking-to-the-drunken-dwarf-after-harvesting-the-kelda-hops"
	case stage == ftaleStageSeeds:
		return "starting-out-talking-to-the-drunken-dwarf-again-after-giving-him-a-beer"
	case stage >= ftaleStageRind:
		return "brewing-talking-to-the-drunken-dwarf-after-harvesting-the-kelda-hops"
	case stage >= ftaleStageBeerGiven:
		return "starting-out-talking-to-the-drunken-dwarf-again-after-giving-him-a-beer"
	case stage >= ftaleStageTold:
		return "starting-out-talking-to-the-drunken-dwarf-again"
	}
	return "starting-out-talking-to-the-drunken-dwarf"
}

func (f *forgettableTale) rindVariant(p *game.Player) string {
	stage := f.stageOf(p)
	if stage < ftaleStageSeeds || f.quest.IsComplete(p) {
		return ""
	}
	switch {
	case stage == ftaleStageSeeds:
		f.quest.SetStage(p, ftaleStageRind)
		return "brewing-talking-to-rind"
	case stage >= ftaleStageBrewed:
		return "brewing-speaking-to-rind-after-the-kelda-stout-has-finished-brewing"
	case stage >= ftaleStageHarvested:
		if p81Has(p, ftaleKeldaHops, 1) {
			return "brewing-speaking-to-rind-after-harvesting-the-kelda-hops"
		}
		return "brewing-speaking-to-rind-after-losing-the-kelda-hops"
	case f.farming(p) >= 4:
		switch {
		case f.vat(p) >= ftaleVatHops:
			return "brewing-speaking-to-rind-while-the-kelda-stout-is-brewing"
		case p81Has(p, ftaleLetter, 1) || f.letterState(p) == ftaleLetterOffered:
			return "brewing-talking-to-rind-after-offering-to-deliver-his-letter"
		case f.letterState(p) == ftaleLetterDelivered:
			return "brewing-talking-to-rind-after-delivering-his-letter"
		case f.letterState(p) == ftaleLetterRefused ||
			f.letterState(p) == ftaleLetterRewarded:
			return "brewing-talking-to-rind-after-finishing-or-refusing-his-letter-delivery"
		}
		return "brewing-talking-to-rind-again"
	}
	return "brewing-talking-to-rind-again"
}

func (f *forgettableTale) rowdyVariant(p *game.Player) string {
	stage := f.stageOf(p)
	if stage < ftaleStageBeerGiven || stage >= ftaleStageRind || f.hasSeed(p, ftaleSeedRowdy) {
		return ""
	}
	if _, ok := f.requestedItemID(p); ok {
		return "getting-the-seeds-talking-to-the-rowdy-dwarf-again"
	}
	return "getting-the-seeds-talking-to-the-rowdy-dwarf"
}

func (f *forgettableTale) gaussVariant(p *game.Player) string {
	stage := f.stageOf(p)
	if stage < ftaleStageBeerGiven || stage >= ftaleStageRind || f.hasSeed(p, ftaleSeedGauss) {
		return ""
	}
	ftaleSendVarbit(p, ftaleVarbitTold3, 1) // forget_seed3_told
	return "getting-the-seeds-talking-to-gauss"
}

func (f *forgettableTale) khorvakVariant(p *game.Player) string {
	stage := f.stageOf(p)
	if stage < ftaleStageBeerGiven || stage >= ftaleStageRind || f.hasSeed(p, ftaleSeedKhorvak) {
		return ""
	}
	ftaleSendVarbit(p, ftaleVarbitTold4, 1) // forget_seed4_told
	return "getting-the-seeds-talking-to-khorvak"
}

func (f *forgettableTale) barmaidVariant(p *game.Player) string {
	if f.stageOf(p) != ftaleStageCollected || f.quest.IsComplete(p) {
		return ""
	}
	return "brewing-talking-to-the-laughing-miner-barmaid-after-brewing-kelda-stout"
}

func (f *forgettableTale) conductorVariant(p *game.Player) string {
	stage := f.stageOf(p)
	if stage < ftaleStageBriefed || stage >= ftaleStageEntered || f.quest.IsComplete(p) {
		return ""
	}
	if f.boardingRemoved(p) {
		return "exploring-the-closed-tunnel-before-entering-the-tunnel-talking-to-the-cart-conductor-again"
	}
	return "exploring-the-closed-tunnel-before-entering-the-tunnel-talking-to-the-cart-conductor"
}

func (f *forgettableTale) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	var variant string
	switch {
	case ftaleVeldabanIDs[npcID]:
		if !f.questActive(p) && ftaleGiantOwnsVeldaban(p) {
			return nil
		}
		variant = f.veldabanVariant(p)
	case npcID == ftaleRind:
		variant = f.rindVariant(p)
	case npcID == ftaleElstan:
		if p81Has(p, ftaleLetter, 1) {
			variant = "brewing-talking-to-elstan"
		}
	case ftaleRowdyIDs[npcID]:
		variant = f.rowdyVariant(p)
	case ftaleGaussIDs[npcID]:
		variant = f.gaussVariant(p)
	case npcID == ftaleKhorvak:
		variant = f.khorvakVariant(p)
	case npcID == ftaleBarmaid:
		variant = f.barmaidVariant(p)
	case npcID == ftaleDrunkDwarf2 || npcID == ftaleDrunkDwarfKel:
		variant = f.drunkDwarfVariant(p)
	case ftaleConductorIDs[npcID]:
		variant = f.conductorVariant(p)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(ftalePage, variant)
}

// ---- prose-condition answers ----

func (f *forgettableTale) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !ftaleQuestNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "hJML4Q":
		return p81Answer(ftaleHasBeer(p))
	case "w19V3O":
		return p81Answer(!ftaleHasBeer(p))
	case "MQ6lYP":
		_, held := f.seedCount(p)
		return p81Answer(!f.lostSeeds(p) && held < 4)
	case "hXLJvV":
		return p81Answer(f.lostSeeds(p))
	case "dAdMmP":
		_, held := f.seedCount(p)
		return p81Answer(!f.lostSeeds(p) && held >= 4)
	case "qDq4Oo":
		itemID, ok := f.ensureRequestedItem(p)
		return p81Answer(ok && p81Has(p, itemID, 1))
	case "R0247e":
		itemID, ok := f.ensureRequestedItem(p)
		return p81Answer(!ok || !p81Has(p, itemID, 1))
	case "ZcKAPm":
		return p81Answer(p81Has(p, ftaleDwarfStout, 1))
	case "DBXhTl":
		return p81Answer(!p81Has(p, ftaleDwarfStout, 1))
	case "N6-Lzw":
		return p81Answer(ftaleHasBeer(p) || ftaleHasBeerGlass(p))
	case "xnlH60":
		return p81Answer(!ftaleHasBeer(p) && !ftaleHasBeerGlass(p))
	case "qG7LM-":
		return p81Answer(f.letterState(p) == ftaleLetterOffered && !p81Has(p, ftaleLetter, 1))
	case "bCP3fB", "pmJ0UH":
		return p81Answer(ftaleHasStout(p))
	case "591Xrj":
		return p81Answer(p81Flag(p, ftaleStoutAttr) && !ftaleHasStout(p))
	case "Qou1Ch":
		return p81Answer(!ftaleHasStout(p))
	}
	return nil
}

// ---- dialogue line / choice / action handlers ----

func (f *forgettableTale) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !ftaleQuestNPCIDs[event.NPCID] {
		return
	}
	p, npcID := event.Player, event.NPCID
	raw := event.Text
	if strings.Contains(raw, "[item]") {
		itemID, _ := f.ensureRequestedItem(p)
		event.Text = strings.ReplaceAll(raw, "[item]", ftaleItemName(p, itemID))
	} else if strings.Contains(raw, "[company name]") {
		event.Text = strings.ReplaceAll(raw, "[company name]", ftaleCompanyName(p))
	}
	switch {
	case npcID == ftaleRind && strings.HasPrefix(raw, "That's a little clumsy"):
		if !p81Has(p, ftaleLetter, 1) && f.letterState(p) == ftaleLetterOffered {
			giveReward(p, ftaleLetter, 1)
		}
	case ftaleVeldabanIDs[npcID] && strings.HasPrefix(raw, "Happy to hear that") &&
		f.stageOf(p) == ftaleStageStory:
		f.quest.SetStage(p, ftaleStageBriefed)
	case ftaleVeldabanIDs[npcID] && strings.HasPrefix(raw, "Poor ") &&
		strings.Contains(raw, "bewitched") && f.stageOf(p) == ftaleStageWitnessed:
		f.quest.SetStage(p, ftaleStageReported)
	case ftaleConductorIDs[npcID] && strings.Contains(raw, "influential friends"):
		if f.boardingRemoved(p) && f.stageOf(p) < ftaleStageEntered {
			f.tunnelEnter(p)
		}
	}
}

func (f *forgettableTale) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	switch {
	case event.Option == "I need to know about the Red Axe..." && ftaleDrunkIDs[npcID]:
		if f.stageOf(p) == ftaleStageStarted {
			f.quest.SetStage(p, ftaleStageTold)
		}
	case event.Option == "Ask about closed off tunnel." && ftaleConductorIDs[npcID]:
		p.SetAttribute(ftaleConductorAttr, true)
		ftaleSendVarbit(p, ftaleVarbitStage, f.nativeProgress(f.stageOf(p), p))
	case event.Option == "Can you help me with a boarded up tunnel?" && ftaleDirectorIDs[npcID]:
		if f.stageOf(p) >= ftaleStageBriefed && f.stageOf(p) < ftaleStageOpened {
			f.setBoardingRemoved(p)
			f.quest.SetStage(p, ftaleStageOpened)
			f.refreshObject(p, ftaleBoarded, ftaleBoardTile)
		}
	case npcID == ftaleRind && event.Option == "Alright, I'll deliver that letter for you.":
		f.setLetterState(p, ftaleLetterOffered)
	}
}

// Wiki: 22 Cooking and 17 Farming.
var ftaleRequiredSkills = []struct {
	skill int
	level int
	label string
}{
	{game.SkillCooking, 22, "Cooking"},
	{game.SkillFarming, 17, "Farming"},
}

func (f *forgettableTale) missingSkills(p *game.Player) []int {
	var missing []int
	for index, req := range ftaleRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			missing = append(missing, index)
		}
	}
	return missing
}

func (f *forgettableTale) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "oYdSOU": // "Continues below": resume at the shared start-prompt tail.
		event.Handled = true
		event.Steps = f.continuationSteps(
			"starting-out-talking-to-commander-veldaban",
			"But he seems to know something about the Red Axe")
	case "KmAed5":
		event.Handled = true
		if f.stageOf(p) == 0 {
			if missing := f.missingSkills(p); len(missing) > 0 {
				for _, index := range missing {
					req := ftaleRequiredSkills[index]
					p.SendMessage("You need a " + req.label + " level of at least " +
						itoa(req.level) + " to start this quest.")
				}
				return
			}
			// Fail-closed seam: "giant_dwarf" unregistered
			// in Go reads incomplete (see file header).
			if !k132aQuestComplete(f.rt, p, "giant_dwarf") {
				p.SendMessage("You must complete The Giant Dwarf to start this quest.")
				return
			}
			if !k132aQuestComplete(f.rt, p, "fishing_contest") {
				p.SendMessage("You must complete Fishing Contest to start this quest.")
				return
			}
			f.quest.SetStage(p, ftaleStageStarted)
		}
		p81Move(p, ftaleDwarfHouse)
	case "7E9t4X":
		event.Handled = true
		if p81Has(p, ftaleBeer, 1) {
			p81Delete(p, ftaleBeer, 1)
		} else if p81Has(p, ftaleBeer2, 1) {
			p81Delete(p, ftaleBeer2, 1)
		}
		f.setBeerGiven(p)
		if f.stageOf(p) < ftaleStageBeerGiven {
			f.quest.SetStage(p, ftaleStageBeerGiven)
		}
	case "l3edsC":
		event.Handled = true
		f.addSeed(p, ftaleSeedBase)
		if f.stageOf(p) < ftaleStageBeerGiven {
			f.quest.SetStage(p, ftaleStageBeerGiven)
		}
	case "5-Cvcz":
		event.Handled = true
		giveReward(p, ftaleKeldaSeed, 1)
	case "CNN_hK":
		event.Handled = true
		if itemID, ok := f.ensureRequestedItem(p); ok && p81Has(p, itemID, 1) {
			p81Delete(p, itemID, 1)
		}
	case "LG4J0x":
		event.Handled = true
		f.addSeed(p, ftaleSeedRowdy)
	case "1Ss_fy":
		event.Handled = true
		if p81Has(p, ftaleDwarfStout, 1) {
			p81Delete(p, ftaleDwarfStout, 1)
		}
	case "81z3Dh", "D41l86":
		event.Handled = true
		f.addSeed(p, ftaleSeedKhorvak)
	case "EtDfVN":
		event.Handled = true
		f.addSeed(p, ftaleSeedGauss)
	case "Xk9onS":
		event.Handled = true
		if !p81Has(p, ftaleLetter, 1) {
			giveReward(p, ftaleLetter, 1)
		}
		f.setLetterState(p, ftaleLetterOffered)
	case "9EYwOK":
		event.Handled = true
		if p81Has(p, ftaleLetter, 1) {
			p81Delete(p, ftaleLetter, 1)
		}
		f.setLetterState(p, ftaleLetterRefused)
	case "rn9wc4":
		event.Handled = true
		if p81Has(p, ftaleLetter, 1) {
			p81Delete(p, ftaleLetter, 1)
		}
		f.setLetterState(p, ftaleLetterDelivered)
	case "QDUHsY":
		event.Handled = true
		giveReward(p, ftaleMarrentill, 2)
		f.setLetterState(p, ftaleLetterRewarded)
	case "oKT26B":
		event.Handled = true
		giveReward(p, ftaleKeldaHops, 1)
		if f.stageOf(p) < ftaleStageHarvested {
			f.quest.SetStage(p, ftaleStageHarvested)
		}
	case "Z9bb9f":
		event.Handled = true
		giveReward(p, ftaleKeldaStout, 1)
		p.SetAttribute(ftaleStoutAttr, true)
		if f.stageOf(p) < ftaleStageCollected {
			f.quest.SetStage(p, ftaleStageCollected)
		}
	case "2auRCe":
		event.Handled = true
		if p81Has(p, ftaleKeldaStout, 1) {
			p81Delete(p, ftaleKeldaStout, 1)
		}
		f.quest.SetStage(p, ftaleStageStory)
	case "YiJ1SP":
		event.Handled = true
		f.quest.SetStage(p, ftaleStageWitnessed)
		p81Move(p, ftaleReturnTile)
	case "Y-itLl":
		event.Handled = true
		if !f.quest.IsComplete(p) {
			f.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- drunken dwarf, cart conductor and company director ----

// talkDrunkenDwarf owns the Keldagrim spawn: interactions
// carry the resolved content id (2408); 3198 is only the
// spawn id and its cache name is "null", so it has no
// indexed page. Registered for both ids on Talk-to; the
// variant selector above also answers 2408/3198, exactly
// as upstream registers both paths.
func (f *forgettableTale) talkDrunkenDwarf(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.NpcID != ftaleDrunkDwarfKel && event.NpcID != ftaleDrunkDwarf2 {
		return false
	}
	event.Handled = true
	p := event.Player
	if f.stageOf(p) == 0 {
		f.rt.startTranscript(p, event.NpcID, "Drunken Dwarf (Keldagrim)",
			"standard-dialogue-initial-dialogue", event.NPC)
		return true
	}
	f.rt.startTranscript(p, event.NpcID, ftalePage, f.drunkDwarfVariant(p), event.NPC)
	return true
}

func (f *forgettableTale) talkCartConductor(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ftaleConductorIDs[event.NpcID] {
		return false
	}
	p := event.Player
	stage := f.stageOf(p)
	if stage < ftaleStageBriefed || stage >= ftaleStageEntered || f.quest.IsComplete(p) {
		return false // the normal cart-conductor dialogue
	}
	event.Handled = true
	if variant := f.conductorVariant(p); variant != "" {
		f.rt.startTranscript(p, event.NpcID, ftalePage, variant, event.NPC)
	}
	return true
}

func (f *forgettableTale) talkDirector(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ftaleDirectorIDs[event.NpcID] {
		return false
	}
	p := event.Player
	stage := f.stageOf(p)
	if stage < ftaleStageStory || stage >= ftaleStageOpened || f.quest.IsComplete(p) {
		return false // the normal director dialogue
	}
	event.Handled = true
	f.rt.startTranscript(p, event.NpcID, ftalePage,
		"exploring-the-closed-tunnel-before-entering-the-tunnel-talking-to-the-company-director",
		event.NPC)
	return true
}

// Named Talk-to hooks count as handled unless they return
// false: anything else here is the NPC's own talk.
func (f *forgettableTale) talkBarmaid(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ftaleBarmaid ||
		f.stageOf(event.Player) != ftaleStageCollected {
		return false
	}
	event.Handled = true
	f.rt.startTranscript(event.Player, event.NpcID, ftalePage,
		"brewing-talking-to-the-laughing-miner-barmaid-after-brewing-kelda-stout", event.NPC)
	return true
}

func (f *forgettableTale) talkKhorvak(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != ftaleKhorvak {
		return false
	}
	if f.khorvakVariant(event.Player) == "" {
		return false
	}
	event.Handled = true
	f.rt.startTranscript(event.Player, event.NpcID, ftalePage,
		"getting-the-seeds-talking-to-khorvak", event.NPC)
	return true
}

// ---- tunnel entry, puzzles and the archive ----

func (f *forgettableTale) tunnelEnter(p *game.Player) {
	f.quest.SetStage(p, ftaleStageEntered)
	f.setPuzzle(p, 0)
	p81Move(p, ftaleRoom1Tile)
	ftaleSendVarbit(p, ftaleVarbitRegion, 1)
	f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-1-entering-the-tunnel")
}

func ftaleTakeStones(p *game.Player, green, yellow int) bool {
	if !p81Has(p, ftaleStoneGreen, green) || !p81Has(p, ftaleStoneYell, yellow) {
		return false
	}
	if green > 0 {
		p81Delete(p, ftaleStoneGreen, green)
	}
	if yellow > 0 {
		p81Delete(p, ftaleStoneYell, yellow)
	}
	return true
}

func (f *forgettableTale) machineryInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	noStones := func() {
		f.play(p, ftaleRedAxeDirector,
			"exploring-the-closed-tunnel-room-1-attempting-to-control-the-dwarven-machinery-without-any-square-stones")
	}
	switch f.puzzle(p) {
	case ftalePuzzleRoom1Stones:
		if !ftaleTakeStones(p, 1, 1) {
			noStones()
			return
		}
		f.setPuzzle(p, ftalePuzzleRoom1Set)
		p.SendMessage("You set the stones in the dwarven machinery; the cart tracks line up across the chasm.")
	case ftalePuzzleFinalStones:
		if !ftaleTakeStones(p, 2, 2) {
			noStones()
			return
		}
		f.setPuzzle(p, ftalePuzzleFinalSet)
		p.SendMessage("You set the stones in the dwarven machinery; the cart tracks line up across the chasm.")
	default:
		noStones()
	}
}

// ftaleRoomFor reports room for every [itemID, amount]
// together (Adds drops what has none, and the box moves
// the puzzle on as it gives): a stack needs one slot
// unless held, anything else a slot each. Without it, the
// inventory's own message. Fail-closed: no item-definition
// source reads every item as non-stackable.
func ftaleRoomFor(p *game.Player, items [][2]int) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	slots := 0
	for _, item := range items {
		itemID, amount := item[0], item[1]
		stackable := false
		if defs := p.ItemDefinitions(); defs != nil {
			stackable = defs.IsStackable(itemID)
		}
		if stackable {
			if !inv.ContainsNumber(itemID) {
				slots++
			}
		} else {
			slots += amount
		}
	}
	if inv.GetFreeSlots() >= slots {
		return true
	}
	inv.Full()
	return false
}

func (f *forgettableTale) roomBoxInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	switch f.puzzle(p) {
	case 0:
		if !ftaleRoomFor(p, [][2]int{{ftaleStoneGreen, 1}, {ftaleStoneYell, 1}}) {
			return
		}
		p81Give(p, ftaleStoneGreen, 1)
		p81Give(p, ftaleStoneYell, 1)
		f.setPuzzle(p, ftalePuzzleRoom1Stones)
		f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-1-searching-the-first-box")
	case ftalePuzzleFinalSearch:
		if !ftaleRoomFor(p, [][2]int{{ftaleStoneGreen, 2}, {ftaleStoneYell, 2}}) {
			return
		}
		p81Give(p, ftaleStoneGreen, 2)
		p81Give(p, ftaleStoneYell, 2)
		f.setPuzzle(p, ftalePuzzleFinalStones)
		f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-5-searching-the-first-box")
	default:
		f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-1-searching-a-box-again")
	}
}

func (f *forgettableTale) cartInteraction(event *plugins.ObjectInteractionEvent, option string) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	if equipment := p.Equipment(); equipment != nil &&
		(!equipment.IsSlotFree(game.WeaponSlot) || !equipment.IsSlotFree(game.ShieldSlot)) {
		p.SendMessage("You need both hands free to ride the cart.")
		return
	}
	if strings.EqualFold(option, "Return") {
		p81Move(p, ftaleRoom1Tile)
		f.play(p, ftaleRedAxeDirector,
			"exploring-the-closed-tunnel-room-1-returning-to-keldagrim-on-the-cart")
		return
	}
	switch f.puzzle(p) {
	case ftalePuzzleRoom1Set:
		f.setPuzzle(p, ftalePuzzleListening)
		f.quest.SetStage(p, ftaleStageEaves)
		p81Move(p, ftaleListeningTile)
		f.play(p, ftaleRedAxeDirector,
			"exploring-the-closed-tunnel-room-2-listening-in-on-the-red-axe")
	case ftalePuzzleFinalSet:
		f.setPuzzle(p, ftalePuzzleDone)
		f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-6")
	default:
		f.play(p, ftaleRedAxeDirector,
			"exploring-the-closed-tunnel-room-1-riding-the-cart-before-the-junction-is-switched")
	}
}

func (f *forgettableTale) bookcaseInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	if f.library(p)&ftaleLibBook == 0 {
		f.setLibrary(p, f.library(p)|ftaleLibBook)
		f.play(p, ftaleRedAxeDirector,
			"exploring-the-closed-tunnel-room-4-searching-the-bookcase")
		return
	}
	f.play(p, ftaleRedAxeDirector,
		"exploring-the-closed-tunnel-room-4-searching-the-bookcase-again")
}

func (f *forgettableTale) crateInteraction(event *plugins.ObjectInteractionEvent, objectID int) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	again := func() {
		f.play(p, ftaleRedAxeDirector, "exploring-the-closed-tunnel-room-1-searching-a-box-again")
	}
	state := f.library(p)
	switch objectID {
	case ftaleCrateAdmin:
		if state&ftaleLibAdmin == 0 {
			f.setLibrary(p, state|ftaleLibAdmin)
			f.play(p, ftaleRedAxeDirector,
				"exploring-the-closed-tunnel-room-4-searching-the-crate-with-administrative-info")
		} else {
			again()
		}
	case ftaleCrateLetter:
		if state&ftaleLibLetter == 0 {
			f.setLibrary(p, state|ftaleLibLetter)
			f.play(p, ftaleRedAxeDirector,
				"exploring-the-closed-tunnel-room-4-searching-the-crate-with-the-boatman-s-letter")
		} else {
			again()
		}
	default: // ftaleCrateReport
		if state&ftaleLibReport == 0 {
			f.setLibrary(p, state|ftaleLibReport)
			f.play(p, ftaleRedAxeDirector,
				"exploring-the-closed-tunnel-room-4-searching-the-third-crate")
		} else {
			again()
		}
	}
}

func (f *forgettableTale) caveEntranceInteraction(event *plugins.ObjectInteractionEvent, objectID int) {
	p := event.Player
	if f.stageOf(p) < ftaleStageEntered || f.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	switch objectID {
	case ftalePuzzleIn, ftaleStoryPrev:
		p81Move(p, ftaleRoom1Tile)
	case ftalePuzzleOut:
		// Upstream claims the click and does nothing.
	default: // ftaleStoryNext
		// The archive exit (x >= 1900) leads deeper; the
		// other one is the listening room's hole into the
		// archive.
		if event.Location.X >= 1900 {
			if f.library(p)&ftaleLibAll != ftaleLibAll {
				f.play(p, ftaleRedAxeDirector,
					"exploring-the-closed-tunnel-room-4-attempting-to-enter-the-next-room-without-inspecting-everything")
				return
			}
			if f.puzzle(p) < ftalePuzzleFinalSearch {
				f.setPuzzle(p, ftalePuzzleFinalSearch)
				p81Move(p, ftaleRoom1Tile)
				p.SendMessage("You take the cart deeper into the mines, to the final chasm.")
			}
			return
		}
		p81Move(p, ftaleLibraryTile)
		p.SendMessage("You crawl through the hole into another room.")
	}
}

// ---- farming patch ----

func (f *forgettableTale) patchInteraction(event *plugins.ObjectInteractionEvent, option string) {
	p := event.Player
	if f.stageOf(p) < ftaleStageRind || f.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	f.settleGrowth(p)
	value := f.farming(p)
	switch {
	case strings.EqualFold(option, "Rake"):
		if !p81Has(p, ftaleRake, 1) {
			p.SendMessage("You need a rake to do that.")
			return
		}
		if value < 3 {
			f.setFarming(p, value+1)
			f.refreshPatch(p)
			p.SendMessage("You rake the weeds from the patch.")
		} else {
			p.SendMessage("The patch is already clear.")
		}
	case strings.EqualFold(option, "Harvest"):
		if value == 8 {
			if !ftaleRoomFor(p, [][2]int{{ftaleKeldaHops, 1}}) {
				return
			}
			f.setFarming(p, 3)
			p81Give(p, ftaleKeldaHops, 1)
			f.refreshPatch(p)
			if f.stageOf(p) < ftaleStageHarvested {
				f.quest.SetStage(p, ftaleStageHarvested)
			}
			p.SendMessage("You pick the kelda hops.")
		} else {
			p.SendMessage("The kelda hops aren't ready to harvest yet.")
		}
	default: // Inspect
		switch {
		case value == 8:
			f.play(p, ftaleRind, "brewing-inspecting-the-fully-grown-kelda-hops")
		case value >= 4:
			p.SendMessage("The kelda hops are still growing.")
		default:
			p.SendMessage("The patch is empty.")
		}
	}
}

func (f *forgettableTale) plantSeeds(p *game.Player) {
	if f.stageOf(p) < ftaleStageRind {
		f.play(p, ftaleRind, "brewing-attempting-to-plant-kelda-seeds-before-asking-for-permission")
		return
	}
	if f.farming(p) != 3 {
		p.SendMessage("The hops patch needs raking first.")
		return
	}
	if !p81Has(p, ftaleKeldaSeed, 4) {
		p.SendMessage("You need four kelda seeds to plant the patch.")
		return
	}
	if !p81Has(p, ftaleSeedDibber, 1) {
		p.SendMessage("You need a seed dibber to do that.")
		return
	}
	p81Delete(p, ftaleKeldaSeed, 4)
	f.setFarming(p, 4)
	p.SetAttribute(ftalePlantTimeAttr, f.now())
	f.quest.SetStage(p, ftaleStagePlanted)
	f.refreshPatch(p)
	p.SendMessage("You plant the kelda seeds in the patch.")
}

// ---- brewing ----

func (f *forgettableTale) vatItem(event *plugins.ItemOnObjectEvent, itemID int) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageRind || f.quest.IsComplete(p) {
		return
	}
	f.settleBrew(p)
	switch itemID {
	case ftaleBucketWater:
		water := p81Attr(p, ftaleVatWaterAttr)
		if f.vat(p) >= ftaleVatMalt || water >= 2 {
			p.SendMessage("The vat already has enough water in it.")
			return
		}
		p81Delete(p, ftaleBucketWater, 1)
		p81Give(p, ftaleBucket, 1)
		p.SetAttribute(ftaleVatWaterAttr, water+1)
		if water+1 >= 2 {
			f.setVat(p, ftaleVatWater)
		}
		p.SendMessage("You add some water to the vat.")
	case ftaleBarleyMalt:
		water := p81Attr(p, ftaleVatWaterAttr)
		malt := p81Attr(p, ftaleVatMaltAttr)
		if water < 2 {
			p.SendMessage("You need to add water to the vat first.")
			return
		}
		if malt >= 2 || f.vat(p) >= ftaleVatHops {
			p.SendMessage("The vat already has enough barley malt in it.")
			return
		}
		p81Delete(p, ftaleBarleyMalt, 1)
		p.SetAttribute(ftaleVatMaltAttr, malt+1)
		if malt+1 >= 2 {
			f.setVat(p, ftaleVatMalt)
		}
		p.SendMessage("You add some barley malt to the vat.")
	case ftaleKeldaHops:
		if f.vat(p) < ftaleVatMalt {
			f.play(p, ftaleCutscenePatron, "brewing-attempting-to-add-kelda-hops-to-the-vat-prematurely")
			return
		}
		if f.vat(p) >= ftaleVatHops {
			return
		}
		p81Delete(p, ftaleKeldaHops, 1)
		f.setVat(p, ftaleVatHops)
		f.play(p, ftaleCutscenePatron, "brewing-adding-kelda-hops-to-the-vat")
	case ftaleAleYeast:
		if f.vat(p) != ftaleVatHops {
			p.SendMessage("You need to add kelda hops to the vat first.")
			return
		}
		if p81Has(p, ftaleAleYeast, 1) {
			p81Delete(p, ftaleAleYeast, 1)
		}
		p81Give(p, ftalePot, 1)
		f.setVat(p, ftaleVatYeast)
		p.SetAttribute(ftaleBrewTimeAttr, f.now())
		p.SendMessage("The vat begins to ferment.")
	}
}

func (f *forgettableTale) valveInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if f.stageOf(p) < ftaleStageRind || f.quest.IsComplete(p) {
		return
	}
	f.settleBrew(p)
	if f.vat(p) != ftaleVatBrewed {
		p.SendMessage("There's nothing ready in the vat to drain.")
		return
	}
	f.setBarrel(p, ftaleBarrelStout)
	f.play(p, ftaleCutscenePatron, "brewing-turning-the-vat-valve-after-the-kelda-stout-is-finished")
	if f.stageOf(p) < ftaleStageBrewed {
		f.quest.SetStage(p, ftaleStageBrewed)
	}
}

func (f *forgettableTale) barrelItem(event *plugins.ItemOnObjectEvent, itemID int) {
	p := event.Player
	if itemID != ftaleBeerGlass && itemID != ftaleQuestGlass {
		return
	}
	event.Handled = true
	if f.barrel(p) != ftaleBarrelStout {
		p.SendMessage("The barrel is empty.")
		return
	}
	if f.stageOf(p) < ftaleStageBrewed {
		return
	}
	p81Delete(p, itemID, 1)
	p81Give(p, ftaleKeldaStout, 1)
	p.SetAttribute(ftaleStoutAttr, true)
	f.setBarrel(p, 0)
	f.quest.SetStage(p, ftaleStageCollected)
	f.play(p, ftaleCutscenePatron, "brewing-collecting-the-kelda-stout")
}

// ---- object / item interactions ----

// ftaleResolvedID is ObjectDefinition.forPlayer's id: the
// event definition's id when present, else the clicked id.
func ftaleResolvedID(definition plugins.ObjectDefinition, objectID int) int {
	if definition != nil {
		return definition.ID()
	}
	return objectID
}

func ftaleObjectOption(event *plugins.ObjectInteractionEvent) string {
	if event.HasOption && event.Option != "" {
		return event.Option
	}
	if event.Definition != nil {
		actions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(actions) {
			return actions[event.ClickType-1]
		}
	}
	return ""
}

func (f *forgettableTale) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !ftaleObjectIDs[event.ObjectID] {
		return
	}
	resolvedID := ftaleResolvedID(event.Definition, event.ObjectID)
	switch {
	case resolvedID == ftalePatchMulti || ftalePatchTransforms[resolvedID]:
		f.patchInteraction(event, ftaleObjectOption(event))
	case event.ObjectID == ftaleMachinery:
		f.machineryInteraction(event)
	case event.ObjectID == ftaleRoomBox:
		f.roomBoxInteraction(event)
	case event.ObjectID == ftaleTunnelCart || event.ObjectID == ftaleReturnCart:
		f.cartInteraction(event, ftaleObjectOption(event))
	case event.ObjectID == ftaleBookcase:
		f.bookcaseInteraction(event)
	case event.ObjectID == ftaleCrateAdmin || event.ObjectID == ftaleCrateLetter ||
		event.ObjectID == ftaleCrateReport:
		f.crateInteraction(event, event.ObjectID)
	case event.ObjectID == ftalePuzzleIn || event.ObjectID == ftalePuzzleOut ||
		event.ObjectID == ftaleStoryPrev || event.ObjectID == ftaleStoryNext:
		f.caveEntranceInteraction(event, event.ObjectID)
	case event.ObjectID == ftaleVatValve:
		f.valveInteraction(event)
	case resolvedID == ftaleKeldaBarrel || event.ObjectID == ftaleBarrelBase:
		if strings.EqualFold(ftaleObjectOption(event), "Level") &&
			f.barrel(event.Player) == ftaleBarrelStout {
			event.Handled = true
			f.play(event.Player, ftaleCutscenePatron, "brewing-leveling-the-kelda-stout")
		}
	}
}

func (f *forgettableTale) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !ftaleObjectIDs[event.ObjectID] {
		return
	}
	p, itemID := event.Player, event.ItemID
	// The item-on-object event carries no definition; resolve
	// the forPlayer variant through the ObjectManager seam
	// when installed (fail-closed: the clicked id stands).
	resolvedID := event.ObjectID
	if f.api != nil {
		if manager := f.api.GetObjectManager(); manager != nil {
			if definition := manager.Definition(event.ObjectID, p); definition != nil {
				resolvedID = definition.ID()
			}
		}
	}
	switch {
	case ftalePatchTransforms[resolvedID] || event.ObjectID == ftalePatchMulti:
		event.Handled = true
		if itemID == ftaleKeldaSeed {
			f.plantSeeds(p)
		} else if ftaleCompostIDs[itemID] {
			p.SendMessage("The soil in this patch is very rich - it's doesn't need compost.")
		}
	case ftaleVatTransforms[resolvedID] || event.ObjectID == ftaleVatBase:
		f.vatItem(event, itemID)
	case resolvedID == ftaleKeldaBarrel || event.ObjectID == ftaleBarrelBase:
		f.barrelItem(event, itemID)
	}
}

func (f *forgettableTale) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == ftaleKeldaStout && event.Option == "Drink" {
		event.Handled = true
		f.play(event.Player, ftaleDrunkDwarfKel, "brewing-attempting-to-drink-the-kelda-stout")
	}
}

// Food and Potions swallow first-click Eat/Drink in
// onItemFirstAction (and close any open interface), so the
// final pub cutscene is claimed at the can-use gate that
// runs before them; the bite/drink is consumed here to
// keep it a real one.
func (f *forgettableTale) interceptPubMeal(event *plugins.CanUseItemEvent) {
	if event == nil || event.Player == nil || event.Action != "action" ||
		(event.Option != "Eat" && event.Option != "Drink") {
		return
	}
	if event.ItemID != ftaleKebab && event.ItemID != ftaleBeer && event.ItemID != ftaleBeer2 {
		return
	}
	p := event.Player
	if f.stageOf(p) != ftaleStageReported {
		return
	}
	loc := p.Location()
	if loc.X < ftaleEastPub[0] || loc.X > ftaleEastPub[1] ||
		loc.Y < ftaleEastPub[2] || loc.Y > ftaleEastPub[3] {
		return
	}
	allow := false
	event.Allow = &allow
	p81Delete(p, event.ItemID, 1)
	if event.ItemID == ftaleBeer || event.ItemID == ftaleBeer2 {
		p81Give(p, ftaleBeerGlass, 1)
	}
	f.play(p, ftaleDrunkDwarf4, "finishing-up-final-cutscene")
}

// ---- journal ----

func (f *forgettableTale) seedLine(p *game.Player, bit int, label string) string {
	if f.hasSeed(p, bit) {
		return "<str>I have the " + label + " Kelda seed.</str>"
	}
	return "I don't have the " + label + " Kelda seed yet."
}

func (f *forgettableTale) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ftaleStageComplete:
		return []string{
			"<str>Commander Veldaban asked me to find out what the Red Axe</str>",
			"<str>is up to after they left Keldagrim.</str>",
			"<str>I brewed Kelda stout, followed the drunken dwarf's tale into a</str>",
			"<str>hidden tunnel and saw the Red Axe's chaos dwarf army.</str>",
			"<str>Grunsh wiped my memory, but Veldaban promised to keep looking.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ftaleStageReported:
		return []string{
			"<str>I saw the Red Axe's chaos dwarf army, but Grunsh wiped my memory.</str>",
			"I have a strange craving for a beer and a kebab. I should have",
			"a beer and a kebab in the <col=800000>Laughing Miner</col> in east Keldagrim.",
		}
	case stage >= ftaleStageWitnessed:
		return []string{
			"Hi hi hi ha ha ha ha.",
			"Lalalalalalalalala.",
			"Rock hot nice butterfly bad wolf sing song down the river.",
			"I saw... I saw... I saw kebabs? Wearing silly hats! Yes!",
			"<col=800000>AHAHAHAHA, I've gone totally mad! AHAHAHAHA!</col>",
		}
	case stage >= ftaleStageEntered:
		lines := []string{
			"<str>Commander Veldaban asked me to find out what the Red Axe is up to.</str>",
			"<str>I brewed Kelda stout and heard the drunken dwarf's tale of a</str>",
			"<str>boarded up mine tunnel; the company director had it opened.</str>",
			"",
		}
		if stage == ftaleStageEaves || stage == ftaleStageLibrary {
			lines = append(lines,
				"I overheard the Red Axe plotting in the closed tunnel.",
				"I should explore the rest of the mines.")
		} else {
			lines = append(lines,
				"I should search the box, set the dwarven machinery and",
				"ride the cart across the chasm.")
		}
		return lines
	case stage >= ftaleStageOpened:
		return []string{
			"<str>Commander Veldaban asked me to find out what the Red Axe is up to.</str>",
			"<str>I brewed Kelda stout and heard the drunken dwarf's tale of a</str>",
			"<str>boarded up tunnel south of the cart station.</str>",
			"",
			"The director had the boarding removed. I should talk to the",
			"<col=800000>cart conductor</col> and ride into the tunnel.",
		}
	case stage >= ftaleStageStory:
		return []string{
			"<str>Commander Veldaban asked me to find out what the Red Axe is up to.</str>",
			"<str>I brewed Kelda stout for the drunken dwarf and heard his tale</str>",
			"<str>about a boarded up mine tunnel south of the cart station.</str>",
			"",
			"I should tell <col=800000>Commander Veldaban</col> what I heard.",
		}
	case stage >= ftaleStageCollected:
		return []string{
			"<str>I gathered four Kelda seeds and grew them into hops.</str>",
			"<str>I brewed the hops into Kelda stout at the Keldagrim brewery.</str>",
			"",
			"I should take the <col=800000>Kelda stout</col> to the <col=800000>drunken dwarf</col>",
			"in east Keldagrim.",
		}
	case stage >= ftaleStageHarvested:
		return []string{
			"<str>I gathered four Kelda seeds and grew them into hops.</str>",
			"",
			"I should brew the <col=800000>Kelda hops</col> into stout at the brewery",
			"upstairs in the <col=800000>Laughing Miner</col>.",
		}
	case stage >= ftaleStagePlanted:
		lines := []string{
			"<str>I gathered four Kelda seeds and Rind let me use the palace patch.</str>",
			"",
		}
		if f.farming(p) >= 8 {
			lines = append(lines, "My <col=800000>Kelda hops</col> are fully grown - I should harvest them.")
		} else {
			lines = append(lines, "My kelda seeds are growing in the palace garden patch.")
		}
		return lines
	case stage >= ftaleStageSeeds:
		return []string{
			"The drunken dwarf wants 'the REALLY good stuff' - Kelda stout.",
			"I have all four <col=800000>Kelda seeds</col>. I should ask",
			"<col=800000>Rind the gardener</col> in west Keldagrim how to grow them.",
		}
	}
	seedLines := []string{
		f.seedLine(p, ftaleSeedBase, "first"),
		f.seedLine(p, ftaleSeedRowdy, "rowdy dwarf's"),
		f.seedLine(p, ftaleSeedGauss, "Gauss's"),
		f.seedLine(p, ftaleSeedKhorvak, "Khorvak's"),
	}
	switch {
	case stage >= ftaleStageBeerGiven:
		return append([]string{
			"<str>Commander Veldaban asked me to spy on the Red Axe.</str>",
			"<str>I gave the drunken dwarf a beer; he wants Kelda stout.</str>",
			"",
			"I need <col=800000>four Kelda seeds</col> from his drinking buddies,",
			"then I must grow them into hops.",
		}, seedLines...)
	case stage >= ftaleStageTold:
		return []string{
			"<str>Commander Veldaban asked me to spy on the Red Axe.</str>",
			"",
			"The <col=800000>drunken dwarf</col> in east Keldagrim will talk for a",
			"beer. I should buy one at the Laughing Miner or the King's Axe Inn.",
		}
	case stage >= ftaleStageStarted:
		return []string{
			"<str>Commander Veldaban asked me to spy on the Red Axe.</str>",
			"",
			"I should talk to the <col=800000>drunken dwarf</col> in his house in",
			"east Keldagrim.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Commander Veldaban</col>",
		"in the Black Guard headquarters in <col=800000>Keldagrim</col>.",
	}
}

// ---- rewards ----

func (f *forgettableTale) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCooking, 5000)
	p.Skills().AddExperiences(game.SkillFarming, 5000)
	giveReward(p, ftaleStoutM, 1) // registerQuest adds the first
}

// nativeProgress: QH 06da90's forget_quest brewing/tunnel/
// memory phases; cache DB completes at 140. The authored
// compact stages and existing side-varbit saves remain
// unchanged.
func (f *forgettableTale) nativeProgress(stage int, p *game.Player) int {
	if stage == ftaleStageBriefed && p != nil && f.conductorSpoken(p) {
		return 80
	}
	phases := []int{0, 10, 20, 30, 30, 40, 40, 50, 50, 60, 70, 70, 100, 100, 105, 118, 120, 130, 140}
	return phases[max(0, min(stage, ftaleStageComplete))]
}

func registerForgettableTale(rt *runtime, api *plugins.Api) *forgettableTale {
	f := &forgettableTale{
		rt: rt, api: api,
		now: func() int64 { return time.Now().UnixMilli() },
	}
	for _, attr := range []string{
		ftaleSeedsAttr, ftaleFarmingAttr, ftalePlantTimeAttr,
		ftaleVatAttr, ftaleVatWaterAttr, ftaleVatMaltAttr,
		ftaleBrewTimeAttr, ftaleBarrelAttr, ftaleBoardAttr,
		ftaleBeerAttr, ftaleLetterAttr, ftaleLibraryAttr,
		ftalePuzzleAttr, ftaleRequestAttr, ftaleStoutAttr,
		ftaleConductorAttr,
	} {
		api.PersistAttribute(attr)
	}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:       "forgettable_tale",
		Name:      ftalePage,
		VarpID:    ftaleVarp,
		HasVarp:   true,
		VarbitID:  ftaleVarbitStage,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			return f.nativeProgress(stage, p)
		},
		StartedValue:    intPtr(ftaleStageStarted),
		CompletionValue: intPtr(ftaleStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillCooking, Amount: 5000, Label: "Cooking"},
			{SkillID: game.SkillFarming, Amount: 5000, Label: "Farming"},
		},
		RewardItemID:    intPtr(ftaleStoutM),
		RewardItemLabel: "2 x Dwarven stout(m)",
		BuildJournal:    f.buildJournal,
		OnReward:        f.grantReward,
	})

	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", f.handleLine)
	api.OnCustomEvent("agent:advance-time", f.handleAdvanceTime)
	// Upstream registers talkDrunkenDwarf as a bare
	// onNpcInteraction handler filtered by id (any click);
	// Go's named form cannot match 3198's "null" cache
	// name, so both ids bind every click type instead.
	for clickType := 1; clickType <= 5; clickType++ {
		api.OnNpcClick([]int{ftaleDrunkDwarf2, ftaleDrunkDwarfKel}, clickType, f.talkDrunkenDwarf)
	}
	api.OnNpcInteraction("Cart conductor", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkCartConductor,
	})
	api.OnNpcInteraction("Barmaid", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkBarmaid,
	})
	api.OnNpcInteraction("Khorvak, a dwarven engineer", map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.talkKhorvak,
	})
	for _, name := range ftaleDirectorNames {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": f.talkDirector,
		})
	}
	api.OnObjectInteraction(f.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(f.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(f.handleItemAction)
	api.OnCanUseItem(f.interceptPubMeal)
	api.OnPlayerLogin(f.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", f.handleBootstrap)
	return f
}
