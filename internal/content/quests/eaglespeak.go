package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Eagles' Peak (EaglesPeak.Quest.js, 1,275 lines,
// members). The words come from the "Eagles' Peak"
// transcript page (plus the "Charlie", "Asyff" and
// "Nickolaus" pages for the post-quest conversations).
// This file supplies the variant selectors for Charlie,
// Asyff and Nickolaus, the prose condition answers
// (Hunter level, coins, disguise checks, reset lever),
// the camp-site book/metal feather flow, the rocky
// outcrop and cave entrance, the three feather puzzles
// (winches, tracking kebbit, birdseed feeders), the
// stone door, the giant eagle walk-past, the ferret
// tutorial and the Charlie hand-in.
//
// The stage numbers below are durable plugin stages.
// nativeProgress maps them to the native cache phases.
//
// Stages (varbit 2780 "eaglepeak_quest", varp 934, bits
// 0-5): 1 accepted the search for Nickolaus (Charlie), 2
// read the bird book / has the metal feather (camp-site),
// 3 opened the rocky outcrop with the metal feather, 4
// met Nickolaus across the chasm (disguise requested), 5
// Asyff made the eagle disguise, 6 gave Nickolaus his
// disguise (he leaves the nest), 7 caught the ferret
// with Nickolaus at the camp, 8 gave the ferret to
// Charlie (complete). The OSRS side varbits in the same
// varp (3087-3113: unblocked eagles, winches, net trap,
// tracking, metal birds/gates, eagle door) are tracked
// in persisted "quest.eagles_peak.*" attributes instead;
// only the stage varbit is mirrored for the client.
//
// Camp-site scenery and the bronze feather's pedestal
// are script-spawned in OSRS and absent from this
// cache's map, so the plugin places them at their wiki
// tiles: campfire 19884 at 2316,3502, books 19886 at
// 2319,3502, rocky outcrop 19925 at 2328,3494 (swapped
// for cave entrance 19926 once opened) and stone
// pedestal 19984 at 1974,4914. The gold pedestal 19950
// is map-placed at 1928,4907; the winches, four gold
// levers, birdseed holder, nine feeders, the silver
// tracking rocks/pedestal/opening and the stone door are
// map objects.
//
// Gaps / approximations (upstream's own, kept):
// - the metal birds and wing gates of the gold puzzle
//   are varbit locs absent from this cache's map, so the
//   golden pedestal unlocks after feeding six distinct
//   feeders and operating all four levers (any order; the
//   wiki's exact eleven-step sequence is not simulated);
// - the rocky outcrop/cave passage is one global state,
//   not per-player: it stays open for everyone once
//   opened and closes on a server restart;
// - the winches cannot be checked against the real
//   net-trap geometry, so the "before the trap" state
//   replays the wiki's "doesn't turn any further" line;
// - the golden pedestal sends a plain game message while
//   the puzzle is unsolved;
// - the spawned quest kebbit has no combat definition in
//   this cache, so the Threaten -> Taunt path is the
//   reliable one; the death drop is wired anyway;
// - the eagle transport system (the eagles, rope lasso
//   and the jungle/desert nest access) is
//   plugins/world/EagleTransport.plugin.js (unported
//   here);
// - extra eagle costumes (5 feathers, swamp tar, yellow
//   dye, 25 gp) are described by Asyff's repeat dialogue
//   but not sold;
// - the dungeon tunnel pairs are inferred (the real
//   partners are not in this cache): gold 19894 <->
//   19903, bronze 19906 <-> 19897, silver 19900 <->
//   19909.
// Go-side: the kebbit's silver-feather death drop rides
// the ground-item manager's owner-only Register
// (upstream registerLocation); the eagle swipe's
// sequences resolve through the gameval seam and are
// skipped when unresolved, as upstream's null check.

const (
	epCharlieNPCID       = 1495
	epAsyffNPCID         = 2887
	epNickolausChasmID   = 1484 // Shout-to
	epNickolausNestID    = 1485 // Talk-to
	epGiantEagleNPCID    = 1490 // Walk-past
	epQuestKebbitNPCID   = 1494 // Attack/Threaten
	epBirdBookItemID     = 10173
	epMetalFeatherID     = 10174
	epEagleFeatherID     = 10167
	epEagleCapeID        = 10171
	epFakeBeakID         = 10172
	epBronzeFeatherID    = 10177
	epSilverFeatherID    = 10176
	epGoldenFeatherID    = 10175
	epOddBirdSeedID      = 10178
	epFerretItemID       = 10092
	epBoxTrapItemID      = 10008
	epSwampTarItemID     = 1939
	epYellowDyeItemID    = 1765
	epCoinsItemID        = 995
	epCampfireObjectID   = 19884 // Inspect
	epBooksObjectID      = 19886 // Inspect
	epRockyOutcropObjID  = 19925 // Inspect
	epCaveEntranceObjID  = 19926 // Enter
	epDungeonExitObjID   = 19891 // Exit
	epGiantFeathersObjID = 19922 // Take
	epBirdseedHolderID   = 19919 // Take-from
	epResetLeverObjectID = 19945 // Pull
	epGoldPedestalObjID  = 19950 // Take-from
	epBronzePedestalID   = 19984 // Take-from
	epSilverPedestalID   = 19473 // Inspect
	epKebbitOpeningID    = 19456 // Inspect
	epSilverRockFirstID  = 19458
	epSilverRockSecondID = 19461
	epSilverRockWrongID  = 19464

	epBitsAttribute       = "quest.eagles_peak.bits"
	epGoldFedAttribute    = "quest.eagles_peak.gold-fed"
	epGoldLeversAttribute = "quest.eagles_peak.gold-levers"
	epBitBookTaken        = 1 << 0
	epBitBookRead         = 1 << 1
	epBitTrapSprung       = 1 << 2
	epBitTrail1           = 1 << 7
	epBitTrail2           = 1 << 8
	epBitKebbitDealt      = 1 << 9
	epBitKebbitOut        = 1 << 10
	epBitAsyffAsked       = 1 << 11
	epBitOutfitShouted    = 1 << 12
	epBitSilverPedestal   = 1 << 16

	epVarp        = 934
	epVarbitStage = 2780

	epStageStarted      = 1
	epStageMetalFeather = 2
	epStageEntered      = 3
	epStageMetNickolaus = 4
	epStageDisguise     = 5
	epStageRescued      = 6
	epStageHasFerret    = 7
	epStageComplete     = 8

	epHunterRequirement  = 27
	epCostumeFeatherCost = 10
	epCostumeCoinCost    = 50
	epGoldFeedersNeeded  = 6
	epGoldAllLevers      = 0b1111
	epWinchAllBits       = (1 << 3) | (1 << 4) | (1 << 5) | (1 << 6)
	epDoorAllFeathers    = (1 << 13) | (1 << 14) | (1 << 15)

	epPage = "Eagles' Peak"
	// Chathead anchor for the page's message-only
	// variants (no NPC lines).
	epPageSpeakerNPCID = epNickolausChasmID

	// The stone door leaves are 1 tile wide on x=2003;
	// cross them at the player's y.
	epStoneDoorX           = 2003
	epStoneDoorWestLanding = 2002
	epStoneDoorEastLanding = 2004

	// The eagle's swipe without the disguise, from rsprox
	// 2821 (rev 230): on the walk-past the player
	// stumbles back two tiles facing the eagle while it
	// attacks, with synths 421 and 2455; a tick later a 0
	// hit, synth 511 and the message box. The recording's
	// exactmove has two segments (one tile by cycle 20,
	// the second by 46); ForceMovement has one, so this
	// slides both tiles by cycle 46.
	epEagleSwipeMessage  = "As you approach the eagle it takes a swipe at you with its beak. It seems to object to you trying to get past."
	epEagleSwipePlayerSq = "human_priority_stumble_back"
	epEagleSwipeEagleSq  = "giant_eagle_attack"
	epEagleSwipeDelay    = 24
	epEagleSwipeBack     = 2
	epEagleSwipeEndCycle = 46
)

var (
	epWinchObjectIDs = map[int]bool{19976: true, 19977: true, 19978: true, 19979: true}
	epFeederIndex    = map[int]int{
		19936: 0, 19937: 1, 19938: 2, 19939: 3, 19940: 4,
		19941: 5, 19942: 6, 19943: 7, 19944: 8,
	}
	// Nameless gold-puzzle levers, map-placed at
	// 1925-1978 / 4891-4915 (Pull-down|Push-up).
	epGoldLeverBits = map[int]int{
		19946: 1 << 0, 19947: 1 << 1, 19948: 1 << 2, 19949: 1 << 3,
	}
	// Nameless map-placed stone door leaves (cache loc
	// dump: 19843/2003,4947 and 19991/2003,4948, option
	// Open); the named children 19914-19918 can surface
	// once the door's varbits resolve.
	epStoneDoorObjectIDs = map[int]bool{
		19843: true, 19991: true,
		19914: true, 19915: true, 19916: true, 19917: true, 19918: true,
	}
	epTunnelLinks = map[int]game.Location{
		19894: {X: 1988, Y: 4972, Z: 3}, // gold out to the nest
		19903: {X: 1958, Y: 4908, Z: 2}, // gold back to the corridor
		19906: {X: 2021, Y: 4982, Z: 3}, // bronze out to the nest
		19897: {X: 1974, Y: 4911, Z: 2}, // bronze back to the winches
		19900: {X: 1988, Y: 4949, Z: 3}, // silver out to the nest
		19909: {X: 1947, Y: 4871, Z: 2}, // silver back to the pedestal
	}
	epWinchBitByObject = map[int]int{
		19976: 1 << 3, 19977: 1 << 4, 19978: 1 << 5, 19979: 1 << 6,
	}
	epDoorFeatherBit = map[int]int{
		epBronzeFeatherID: 1 << 13,
		epSilverFeatherID: 1 << 14,
		epGoldenFeatherID: 1 << 15,
	}

	epCampfireTile       = game.Location{X: 2316, Y: 3502, Z: 0}
	epBooksTile          = game.Location{X: 2319, Y: 3502, Z: 0}
	epOutcropTile        = game.Location{X: 2328, Y: 3494, Z: 0}
	epSurfaceLandingTile = game.Location{X: 2328, Y: 3496, Z: 0}
	epCampNickolausTile  = game.Location{X: 2318, Y: 3503, Z: 0}
	epDungeonLandingTile = game.Location{X: 1994, Y: 4984, Z: 3}
	epNestTile           = game.Location{X: 2016, Y: 4947, Z: 3}
	epEagleTile          = game.Location{X: 2006, Y: 4951, Z: 3}
	epKebbitTile         = game.Location{X: 1971, Y: 4885, Z: 2}
	epBronzePedestalTile = game.Location{X: 1974, Y: 4914, Z: 2}

	epCampZone    = &plugins.Zone{MinX: 2280, MaxX: 2410, MinY: 3430, MaxY: 3620, Levels: []int{0}}
	epDungeonZone = &plugins.Zone{MinX: 1870, MaxX: 2070, MinY: 4840, MaxY: 5020, Levels: []int{2, 3}}

	epEagleSwipeSounds = [][2]int{{421, 0}, {2455, 5}}
)

type eaglesPeak struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	campObjectsInstalled bool
	outcropObject        plugins.GameObject
	cavePassageOpen      bool

	eagleByPlayer          map[*game.Player]*game.NPC
	shoutNickolausByPlayer map[*game.Player]*game.NPC
	nestNickolausByPlayer  map[*game.Player]*game.NPC
	campNickolausByPlayer  map[*game.Player]*game.NPC
	kebbitByPlayer         map[*game.Player]*game.NPC
}

func epHeld(p *game.Player, itemID, amount int) bool { return p81Has(p, itemID, amount) }

func (e *eaglesPeak) bits(p *game.Player) int { return p81Attr(p, epBitsAttribute) }

func (e *eaglesPeak) hasBit(p *game.Player, bit int) bool {
	return e.bits(p)&bit != 0
}

func (e *eaglesPeak) setBit(p *game.Player, bit int) {
	p.SetAttribute(epBitsAttribute, e.bits(p)|bit)
}

func (e *eaglesPeak) hasAllBits(p *game.Player, mask int) bool {
	return e.bits(p)&mask == mask
}

func epHunterLevel(p *game.Player) int {
	return p.Skills().MaxLevel(game.SkillHunter)
}

func epHasCoins(p *game.Player) bool { return epHeld(p, epCoinsItemID, epCostumeCoinCost) }

func epHasCostumeMaterials(p *game.Player) bool {
	return epHeld(p, epEagleFeatherID, epCostumeFeatherCost) &&
		epHeld(p, epSwampTarItemID, 1) && epHeld(p, epYellowDyeItemID, 1)
}

func epWearingEagleDisguise(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.CapeSlot).ID() == epEagleCapeID &&
		p.Equipment().ItemAt(game.HeadSlot).ID() == epFakeBeakID
}

func epHasSpareDisguise(p *game.Player) bool {
	return epHeld(p, epEagleCapeID, 1) && epHeld(p, epFakeBeakID, 1)
}

func epInDungeon(p *game.Player) bool { return p.Location().Y > 4000 }

func epGrantItem(p *game.Player, itemID int) bool {
	if !epHeld(p, itemID, 1) && p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You don't have enough free inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (e *eaglesPeak) playVariant(p *game.Player, variant string) bool {
	return e.rt.startTranscript(p, epPageSpeakerNPCID, epPage, variant, nil)
}

func epDamage(p *game.Player, amount int) {
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
}

// resolvedObjectId dispatches on the player-resolved loc
// (varbit transforms) when the cache has one.
func (e *eaglesPeak) resolvedObjectId(objectID int, p *game.Player) int {
	if manager := e.api.GetObjectManager(); manager != nil {
		if definition := manager.Definition(objectID, p); definition != nil {
			return definition.ID()
		}
	}
	return objectID
}

// questObjectId: the stone door's map ids encode varbit
// states; everything else is a fixed id.
func (e *eaglesPeak) questObjectId(objectID int, p *game.Player) int {
	if epStoneDoorObjectIDs[objectID] {
		return e.resolvedObjectId(objectID, p)
	}
	return objectID
}

// ---- spawns and quest scenery ----

func (e *eaglesPeak) registerObject(objectID int, tile game.Location) plugins.GameObject {
	manager := e.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	object := game.NewGameObject(objectID, tile, 10, 0, nil)
	manager.Register(object, true)
	return object
}

// installCampObjects places the camp-site scenery and
// the rocky outcrop, absent from this cache's map.
func (e *eaglesPeak) installCampObjects() {
	if e.campObjectsInstalled {
		return
	}
	e.campObjectsInstalled = true
	e.registerObject(epCampfireObjectID, epCampfireTile)
	e.registerObject(epBooksObjectID, epBooksTile)
	e.registerObject(epBronzePedestalID, epBronzePedestalTile)
	e.outcropObject = e.registerObject(epRockyOutcropObjID, epOutcropTile)
}

func (e *eaglesPeak) openCavePassage() {
	if e.cavePassageOpen {
		return
	}
	e.cavePassageOpen = true
	if e.outcropObject != nil {
		if manager := e.api.GetObjectManager(); manager != nil {
			manager.Deregister(e.outcropObject, true)
		}
		e.outcropObject = nil
	}
	e.registerObject(epCaveEntranceObjID, epOutcropTile)
}

func (e *eaglesPeak) spawnOwnedNpc(
	byPlayer map[*game.Player]*game.NPC, p *game.Player, id int, tile game.Location,
) *game.NPC {
	npc := p81SpawnOwner(e.api, id, tile, p)
	if npc != nil {
		byPlayer[p] = npc
	}
	return npc
}

func (e *eaglesPeak) removeOwnedNpc(byPlayer map[*game.Player]*game.NPC, p *game.Player) {
	npc := byPlayer[p]
	if npc == nil {
		return
	}
	delete(byPlayer, p)
	e.api.RemoveNpc(npc)
}

func (e *eaglesPeak) ensureEagle(p *game.Player) {
	if e.eagleByPlayer[p] == nil {
		e.spawnOwnedNpc(e.eagleByPlayer, p, epGiantEagleNPCID, epEagleTile)
	}
}

func (e *eaglesPeak) ensureShoutNickolaus(p *game.Player) {
	if e.shoutNickolausByPlayer[p] == nil {
		e.spawnOwnedNpc(e.shoutNickolausByPlayer, p, epNickolausChasmID, epNestTile)
	}
}

func (e *eaglesPeak) ensureNestNickolaus(p *game.Player) {
	if e.nestNickolausByPlayer[p] == nil {
		e.spawnOwnedNpc(e.nestNickolausByPlayer, p, epNickolausNestID, epNestTile)
	}
}

func (e *eaglesPeak) ensureCampNickolaus(p *game.Player) {
	if e.quest.GetStage(p) < epStageRescued {
		return
	}
	if e.campNickolausByPlayer[p] == nil {
		e.spawnOwnedNpc(e.campNickolausByPlayer, p, epNickolausNestID, epCampNickolausTile)
	}
}

func (e *eaglesPeak) ensureKebbit(p *game.Player) {
	if e.kebbitByPlayer[p] == nil {
		e.spawnOwnedNpc(e.kebbitByPlayer, p, epQuestKebbitNPCID, epKebbitTile)
	}
}

// ensureDungeonSpawns keeps the per-player dungeon NPCs
// in step with the stage and the door.
func (e *eaglesPeak) ensureDungeonSpawns(p *game.Player) {
	if !epInDungeon(p) {
		return
	}
	e.ensureEagle(p)
	stage := e.quest.GetStage(p)
	if stage >= epStageEntered && stage < epStageRescued {
		if e.doorUnlocked(p) {
			e.removeOwnedNpc(e.shoutNickolausByPlayer, p)
			e.ensureNestNickolaus(p)
		} else {
			e.removeOwnedNpc(e.nestNickolausByPlayer, p)
			e.ensureShoutNickolaus(p)
		}
	} else {
		e.removeOwnedNpc(e.shoutNickolausByPlayer, p)
		e.removeOwnedNpc(e.nestNickolausByPlayer, p)
	}
	if e.hasBit(p, epBitKebbitOut) && !e.hasBit(p, epBitKebbitDealt) &&
		!epHeld(p, epSilverFeatherID, 1) {
		e.ensureKebbit(p)
	} else {
		e.removeOwnedNpc(e.kebbitByPlayer, p)
	}
}

func (e *eaglesPeak) clearOwnedNpcs(p *game.Player) {
	e.removeOwnedNpc(e.eagleByPlayer, p)
	e.removeOwnedNpc(e.shoutNickolausByPlayer, p)
	e.removeOwnedNpc(e.nestNickolausByPlayer, p)
	e.removeOwnedNpc(e.campNickolausByPlayer, p)
	e.removeOwnedNpc(e.kebbitByPlayer, p)
}

// ---- variant selection and condition answers ----

func (e *eaglesPeak) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := e.quest.GetStage(p)
	switch ctx.NpcID {
	case epCharlieNPCID:
		switch {
		case e.quest.IsComplete(p):
			return plugins.DialogueVariant("standard-dialogue-after-completing-eagles-peak")
		case stage >= epStageHasFerret:
			return plugins.DialogueVariant("finishing-up")
		case stage >= epStageStarted:
			return plugins.DialogueVariant("starting-out-talking-to-charlie-again")
		default:
			return plugins.DialogueVariant("starting-out-before-starting-eagle-s-peak")
		}
	case epAsyffNPCID:
		switch {
		case stage < epStageMetNickolaus || e.quest.IsComplete(p):
			return nil
		case stage >= epStageDisguise:
			return plugins.DialogueVariant("getting-a-bird-costume-asking-for-another-costume")
		case !e.hasBit(p, epBitAsyffAsked):
			return plugins.DialogueVariant("getting-a-bird-costume")
		case epHasCostumeMaterials(p):
			return plugins.DialogueVariant("getting-a-bird-costume-returning-to-asyff-with-the-materials")
		default:
			return plugins.DialogueVariant("getting-a-bird-costume-returning-to-asyff-without-the-materials")
		}
	case epNickolausNestID:
		if epInDungeon(p) {
			switch {
			case stage >= epStageRescued:
				return plugins.DialogueVariant("saving-nickolaus-talking-to-nickolaus-again")
			case stage >= epStageDisguise:
				return plugins.DialogueVariant("saving-nickolaus-with-eagle-outfit")
			default:
				return nil
			}
		}
		switch {
		case e.quest.IsComplete(p):
			return plugins.DialogueVariant("after-eagles-peak")
		case stage >= epStageHasFerret:
			return plugins.DialogueVariant("after-eagles-peak")
		case stage >= epStageRescued:
			return plugins.DialogueVariant("saving-nickolaus-talking-to-nickolaus-by-the-camp")
		default:
			return nil
		}
	}
	return nil
}

func (e *eaglesPeak) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	switch event.NpcID {
	case epCharlieNPCID:
		switch event.StepID {
		case "EI4KEb":
			return p81Answer(epHunterLevel(p) < epHunterRequirement)
		case "lf198B":
			return p81Answer(epHunterLevel(p) >= epHunterRequirement)
		}
		return nil
	case epAsyffNPCID:
		switch event.StepID {
		case "guIJ1-":
			return p81Answer(!epHasCoins(p) || !epHasCostumeMaterials(p))
		case "G6Owrt":
			return p81Answer(epHasCoins(p) && epHasCostumeMaterials(p))
		}
		return nil
	case epNickolausChasmID:
		switch event.StepID {
		case "-t7KBZ":
			return p81Answer(epHasSpareDisguise(p))
		case "SnpQQ4":
			return p81Answer(!epHasSpareDisguise(p))
		}
	case epNickolausNestID:
		switch event.StepID {
		case "s8BAWs":
			return p81Answer(epWearingEagleDisguise(p))
		case "7lpXS1":
			return p81Answer(epHasSpareDisguise(p))
		case "6htIhv":
			return p81Answer(!epHasSpareDisguise(p))
		}
	}
	// Message-only variants play with the page speaker;
	// scope them by step id.
	switch event.StepID {
	case "Fm5was":
		return p81Answer(epHunterLevel(p) < epHunterRequirement)
	case "INx7WC":
		return p81Answer(epHunterLevel(p) >= epHunterRequirement)
	case "gWbslG":
		return p81Answer(!e.hasGoldPuzzleState(p))
	case "wpwc4i":
		return p81Answer(e.hasGoldPuzzleState(p))
	}
	return nil
}

func (e *eaglesPeak) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != epNickolausChasmID {
		return
	}
	if event.Text == "I'm afraid not yet.'''" {
		event.Text = "I'm afraid not yet."
	}
}

// epOptionText: wiki option text carries double spaces;
// compare on a collapsed form.
func epOptionText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func (e *eaglesPeak) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	choice := epOptionText(event.Option)
	switch {
	case event.NPCID == epCharlieNPCID && choice == "Sure. Any idea where I should start looking?":
		if e.quest.GetStage(p) == 0 {
			if epHunterLevel(p) < epHunterRequirement {
				p.SendMessage("You need a Hunter level of at least 27 to start this quest.")
				return
			}
			e.quest.SetStage(p, epStageStarted)
		}
	case event.NPCID == epNickolausChasmID && choice == "Could I help at all?":
		if e.quest.GetStage(p) == epStageEntered {
			e.quest.SetStage(p, epStageMetNickolaus)
		}
	case event.NPCID == epAsyffNPCID && choice == "Well, specifically I'm after a couple of bird costumes.":
		e.setBit(p, epBitAsyffAsked)
	}
}

func (e *eaglesPeak) handleDialogueCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	switch event.StepID {
	case "G6Owrt":
		e.handInCostumeMaterials(event.Player)
	case "7lpXS1":
		e.handOverDisguise(event.Player)
	case "wpwc4i":
		event.Player.SetAttribute(epGoldFedAttribute, 0)
		event.Player.SetAttribute(epGoldLeversAttribute, 0)
	}
}

func (e *eaglesPeak) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "9dUo1i", "GS8QEB":
		event.Handled = true
		e.setBit(p, epBitBookRead)
		if e.quest.GetStage(p) < epStageMetalFeather {
			e.quest.SetStage(p, epStageMetalFeather)
		}
		if !epHeld(p, epMetalFeatherID, 1) {
			epGrantItem(p, epMetalFeatherID)
		}
	case "aBNXro":
		event.Handled = true
		p.SendMessage("A giant Kebbit jumps out of the cave.")
		e.setBit(p, epBitKebbitOut)
		e.ensureKebbit(p)
	case "PuOM27":
		event.Handled = true
		p.SendMessage("The Kebbit goes into the opening while dropping the Silver feather.")
		e.setBit(p, epBitKebbitDealt)
		e.removeOwnedNpc(e.kebbitByPlayer, p)
		if !epHeld(p, epSilverFeatherID, 1) {
			epGrantItem(p, epSilverFeatherID)
		}
	case "HkXWU8":
		event.Handled = true
		p.SendMessage("Cutscene starts.")
	case "OjrdFa":
		event.Handled = true
		p.SendMessage("A ferret goes into the box trap.")
	case "w-9QTz":
		event.Handled = true
		p.SendMessage("Cutscene ends.")
		if e.quest.GetStage(p) == epStageRescued {
			if !epHeld(p, epFerretItemID, 1) {
				epGrantItem(p, epFerretItemID)
			}
			if !epHeld(p, epBoxTrapItemID, 1) {
				epGrantItem(p, epBoxTrapItemID)
			}
			e.quest.SetStage(p, epStageHasFerret)
		}
	case "YUPVwJ":
		event.Handled = true
		event.End = true
		if e.quest.GetStage(p) >= epStageHasFerret && epHeld(p, epFerretItemID, 1) {
			p81Delete(p, epFerretItemID, 1)
			e.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (e *eaglesPeak) handInCostumeMaterials(p *game.Player) {
	if !epHasCoins(p) || !epHasCostumeMaterials(p) {
		return
	}
	p81Delete(p, epEagleFeatherID, epCostumeFeatherCost)
	p81Delete(p, epSwampTarItemID, 1)
	p81Delete(p, epYellowDyeItemID, 1)
	p81Delete(p, epCoinsItemID, epCostumeCoinCost)
	// The step frees at most 3 slots and gives 4 items,
	// inside a dialogue, so what doesn't fit goes to the
	// ground. One at a time, as neither stacks and a
	// batch would lie as one item of amount 2.
	for _, itemID := range []int{epEagleCapeID, epEagleCapeID, epFakeBeakID, epFakeBeakID} {
		giveReward(p, itemID, 1)
	}
	if e.quest.GetStage(p) < epStageDisguise {
		e.quest.SetStage(p, epStageDisguise)
	}
}

func (e *eaglesPeak) handOverDisguise(p *game.Player) {
	if !epHasSpareDisguise(p) {
		return
	}
	p81Delete(p, epEagleCapeID, 1)
	p81Delete(p, epFakeBeakID, 1)
	if e.quest.GetStage(p) < epStageRescued {
		e.quest.SetStage(p, epStageRescued)
	}
	e.removeOwnedNpc(e.nestNickolausByPlayer, p)
	e.removeOwnedNpc(e.shoutNickolausByPlayer, p)
	e.ensureCampNickolaus(p)
}

// ---- item actions and item-on-object ----

func (e *eaglesPeak) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != epBirdBookItemID {
		return
	}
	if event.Option != "" {
		if event.Option != "Read" {
			return
		}
	} else if event.ClickType != 1 {
		return
	}
	event.Handled = true
	if e.hasBit(event.Player, epBitBookRead) {
		return
	}
	e.playVariant(event.Player, "nickolaus-s-camp-opening-the-bird-book")
}

func (e *eaglesPeak) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := e.questObjectId(event.ObjectID, p)
	switch {
	case event.ItemID == epMetalFeatherID:
		switch {
		case objectID == epRockyOutcropObjID:
			event.Handled = true
			if e.cavePassageOpen {
				e.playVariant(p, "nickolaus-s-camp-using-the-metal-feather-on-the-cave-entrance")
				return
			}
			e.playVariant(p, "nickolaus-s-camp-using-the-metal-feather-on-the-rocky-outcrop")
			e.openCavePassage()
			if e.quest.GetStage(p) < epStageEntered {
				e.quest.SetStage(p, epStageEntered)
			}
		case objectID == epCaveEntranceObjID:
			event.Handled = true
			e.playVariant(p, "nickolaus-s-camp-using-the-metal-feather-on-the-cave-entrance")
		case e.isStoneDoor(objectID, event.Location):
			event.Handled = true
			e.playVariant(p,
				"bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door-using-the-metal-feather-on-the-door")
		}
	case event.ItemID == epEagleFeatherID && e.isStoneDoor(objectID, event.Location):
		event.Handled = true
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door-using-an-eagle-feather-on-the-door")
	case epDoorFeatherBit[event.ItemID] != 0 && e.isStoneDoor(objectID, event.Location):
		event.Handled = true
		e.insertDoorFeather(p, event.ItemID)
	case event.ItemID == epOddBirdSeedID && epFeederIndex[objectID] >= 0 && isFeeder(objectID):
		event.Handled = true
		e.feedFeeder(p, objectID)
	}
}

func isFeeder(objectID int) bool {
	_, ok := epFeederIndex[objectID]
	return ok
}

// ---- camp-site interactions ----

func (e *eaglesPeak) inspectBooks(p *game.Player) {
	switch {
	case e.quest.GetStage(p) == 0:
		e.playVariant(p, "nickolaus-s-camp-interacting-with-the-books-again")
	case epHeld(p, epBirdBookItemID, 1) || epHeld(p, epMetalFeatherID, 1):
		e.playVariant(p, "nickolaus-s-camp-interacting-with-the-books-again")
	case e.hasBit(p, epBitBookRead) && !e.quest.IsComplete(p):
		e.playVariant(p, "nickolaus-s-camp-reclaiming-a-lost-feather")
		epGrantItem(p, epMetalFeatherID)
	default:
		e.playVariant(p, "nickolaus-s-camp-picking-up-the-bird-book")
		e.setBit(p, epBitBookTaken)
		epGrantItem(p, epBirdBookItemID)
	}
}

func (e *eaglesPeak) enterDungeon(p *game.Player) {
	if e.quest.GetStage(p) < epStageStarted {
		return
	}
	p81Move(p, epDungeonLandingTile)
	if epInDungeon(p) {
		e.ensureDungeonSpawns(p)
	}
}

// ---- feather puzzles ----

func (e *eaglesPeak) takeGiantFeather(p *game.Player) {
	if !epGrantItem(p, epEagleFeatherID) {
		return
	}
	switch stage := e.quest.GetStage(p); {
	case stage == epStageEntered:
		e.rt.startTranscript(p, epNickolausChasmID, epPage,
			"nickolaus-s-camp-approaching-nickolaus-across-the-chasm", nil)
	case stage == epStageDisguise && !e.hasBit(p, epBitOutfitShouted):
		e.setBit(p, epBitOutfitShouted)
		variant := "bringing-over-the-outfit-to-nickolaus-talking-to-nickolaus-while-not-wearing-the-eagle-outfit"
		if epWearingEagleDisguise(p) {
			variant = "bringing-over-the-outfit-to-nickolaus-talking-to-nickolaus-while-wearing-the-eagle-outfit"
		}
		e.rt.startTranscript(p, epNickolausChasmID, epPage, variant, nil)
	}
}

func (e *eaglesPeak) allWinchesWound(p *game.Player) bool {
	return e.hasAllBits(p, epWinchAllBits)
}

func (e *eaglesPeak) operateWinch(p *game.Player, objectID int) {
	bit := epWinchBitByObject[objectID]
	if bit == 0 {
		return
	}
	if !e.hasBit(p, epBitTrapSprung) || e.hasBit(p, bit) {
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-bronze-feather-winding-a-winch-again")
		return
	}
	e.setBit(p, bit)
	e.playVariant(p, "bringing-over-the-outfit-to-nickolaus-bronze-feather-winding-a-winch")
}

func (e *eaglesPeak) takeBronzeFeather(p *game.Player) {
	switch {
	case epHeld(p, epBronzeFeatherID, 1):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-bronze-feather-attempting-to-take-a-second-bronze-feather")
	case !e.hasBit(p, epBitTrapSprung):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-bronze-feather-when-interacting-with-the-pedestal")
		e.setBit(p, epBitTrapSprung)
	case !e.allWinchesWound(p):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-bronze-feather-when-interacting-with-the-pedestal")
	default:
		epGrantItem(p, epBronzeFeatherID)
	}
}

func (e *eaglesPeak) inspectSilverPedestal(p *game.Player) {
	if !e.hasBit(p, epBitSilverPedestal) {
		e.setBit(p, epBitSilverPedestal)
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-when-inspecting-the-stone-pedestal")
		return
	}
	e.playVariant(p,
		"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-the-stone-pedestal-again")
}

func (e *eaglesPeak) inspectTrailRock(p *game.Player, which string) {
	if which == "first" {
		if e.hasBit(p, epBitTrail1) {
			e.playVariant(p,
				"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-a-correct-rock-again")
			return
		}
		e.setBit(p, epBitTrail1)
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-when-inspecting-the-first-rock")
		return
	}
	switch {
	case !e.hasBit(p, epBitTrail1):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-an-incorrect-rock")
	case e.hasBit(p, epBitTrail2):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-a-correct-rock-again")
	default:
		e.setBit(p, epBitTrail2)
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-when-inspecting-the-second-rock")
	}
}

func (e *eaglesPeak) inspectKebbitOpening(p *game.Player) {
	switch {
	case epHeld(p, epSilverFeatherID, 1):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-the-tunnel-after-getting-the-silver-feather")
	case !e.hasBit(p, epBitTrail2) || e.hasBit(p, epBitKebbitOut):
		return
	case e.hasBit(p, epBitKebbitDealt):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-reclaiming-the-silver-feather-if-it-has-been-lost")
		epGrantItem(p, epSilverFeatherID)
	default:
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-silver-feather-when-inspecting-the-opening")
	}
}

func (e *eaglesPeak) goldFedMask(p *game.Player) int {
	return p81Attr(p, epGoldFedAttribute)
}

func (e *eaglesPeak) goldLeversMask(p *game.Player) int {
	return p81Attr(p, epGoldLeversAttribute)
}

func (e *eaglesPeak) hasGoldPuzzleState(p *game.Player) bool {
	return e.goldFedMask(p) != 0 || e.goldLeversMask(p) != 0
}

func (e *eaglesPeak) goldPuzzleSolved(p *game.Player) bool {
	fed := e.goldFedMask(p)
	fedCount := 0
	for index := 0; index < 9; index++ {
		if fed&(1<<index) != 0 {
			fedCount++
		}
	}
	return fedCount >= epGoldFeedersNeeded &&
		e.goldLeversMask(p)&epGoldAllLevers == epGoldAllLevers
}

func (e *eaglesPeak) takeBirdSeed(p *game.Player) {
	if !epGrantItem(p, epOddBirdSeedID) {
		return
	}
	e.playVariant(p,
		"bringing-over-the-outfit-to-nickolaus-gold-feather-taking-from-the-birdseed-holder")
}

func (e *eaglesPeak) feedFeeder(p *game.Player, objectID int) {
	index, ok := epFeederIndex[objectID]
	if !ok {
		return
	}
	mask := e.goldFedMask(p)
	if mask&(1<<index) != 0 {
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-gold-feather-putting-feed-in-a-feeder-that-a-stone-eagle-is-already-at")
		return
	}
	if !epHeld(p, epOddBirdSeedID, 1) {
		return
	}
	p81Delete(p, epOddBirdSeedID, 1)
	p.SetAttribute(epGoldFedAttribute, mask|(1<<index))
}

func (e *eaglesPeak) operateGoldLever(p *game.Player, objectID int) {
	bit := epGoldLeverBits[objectID]
	if bit == 0 {
		return
	}
	p.SetAttribute(epGoldLeversAttribute, e.goldLeversMask(p)|bit)
	e.playVariant(p, "bringing-over-the-outfit-to-nickolaus-gold-feather-pulling-an-eagle-lever")
}

func (e *eaglesPeak) takeGoldenFeather(p *game.Player) {
	switch {
	case epHeld(p, epGoldenFeatherID, 1):
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-gold-feather-attempting-to-take-a-second-golden-feather")
	case !e.goldPuzzleSolved(p):
		p.SendMessage("The pedestal is still out of reach.")
	default:
		epGrantItem(p, epGoldenFeatherID)
	}
}

// ---- stone door ----

func (e *eaglesPeak) doorUnlocked(p *game.Player) bool {
	return e.hasAllBits(p, epDoorAllFeathers) || e.quest.IsComplete(p)
}

func (e *eaglesPeak) insertDoorFeather(p *game.Player, itemID int) {
	bit := epDoorFeatherBit[itemID]
	if bit == 0 {
		return
	}
	if e.hasBit(p, bit) {
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door-using-a-feather-on-the-door-after-it-is-unlocked")
		return
	}
	p81Delete(p, itemID, 1)
	e.setBit(p, bit)
	if e.doorUnlocked(p) {
		e.playVariant(p,
			"bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door-when-using-the-last-remaining-feather-on-the-door")
		if e.quest.GetStage(p) >= epStageMetNickolaus {
			e.removeOwnedNpc(e.shoutNickolausByPlayer, p)
			e.ensureNestNickolaus(p)
		}
		return
	}
	e.playVariant(p,
		"bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door-when-using-any-of-the-metal-feathers-on-the-door")
}

func (e *eaglesPeak) isStoneDoor(objectID int, location game.Location) bool {
	if epStoneDoorObjectIDs[objectID] {
		return true
	}
	return location.X == epStoneDoorX &&
		(location.Y == 4947 || location.Y == 4948) && location.Z == 3
}

func (e *eaglesPeak) openStoneDoor(p *game.Player) {
	if !e.doorUnlocked(p) {
		e.playVariant(p, "bringing-over-the-outfit-to-nickolaus-interacting-with-the-stone-door")
		return
	}
	current := p.Location()
	x := epStoneDoorWestLanding
	if current.X <= epStoneDoorWestLanding {
		x = epStoneDoorEastLanding
	}
	p81Move(p, game.Location{X: x, Y: current.Y, Z: current.Z})
}

// ---- NPC interactions ----

func (e *eaglesPeak) shoutToNickolaus(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != epNickolausChasmID {
		return false
	}
	p := event.Player
	event.Handled = true
	var variant string
	switch e.quest.GetStage(p) {
	case epStageEntered:
		variant = "nickolaus-s-camp-approaching-nickolaus-across-the-chasm"
	case epStageMetNickolaus:
		variant = "nickolaus-s-camp-visiting-nickolaus-after-agreeing-to-help-him"
	case epStageDisguise:
		variant = "bringing-over-the-outfit-to-nickolaus-talking-to-nickolaus-while-not-wearing-the-eagle-outfit"
		if epWearingEagleDisguise(p) {
			variant = "bringing-over-the-outfit-to-nickolaus-talking-to-nickolaus-while-wearing-the-eagle-outfit"
		}
	default:
		variant = "nickolaus-s-camp-shouting-at-nickolaus"
	}
	e.rt.startTranscript(p, epNickolausChasmID, epPage, variant, event.NPC)
	return true
}

func (e *eaglesPeak) walkPastEagle(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != epGiantEagleNPCID {
		return false
	}
	event.Handled = true
	p := event.Player
	if epWearingEagleDisguise(p) {
		e.playVariant(p, "saving-nickolaus-passing-the-eagle")
		return true
	}
	e.eagleSwipe(p, event.NPC)
	return true
}

func (e *eaglesPeak) eagleSwipe(p *game.Player, eagle *game.NPC) {
	sender := p81SenderOf(p)
	if seq, ok := e.rt.gamevalID("seq", epEagleSwipeEagleSq); ok && eagle != nil {
		eagle.PerformAnimation(seq, 0)
	}
	if seq, ok := e.rt.gamevalID("seq", epEagleSwipePlayerSq); ok {
		p.PerformAnimation(seq, epEagleSwipeDelay)
	}
	force := game.NewForceMovementTask(p, 2, &game.ForceMovement{
		Start:        p.Location(),
		Delta:        game.Location{X: 0, Y: -epEagleSwipeBack, Z: 0},
		Speed:        0,
		ReverseSpeed: epEagleSwipeEndCycle,
		Direction:    0,
		Animation:    -1,
	})
	if tasks := e.rt.taskManager(); tasks != nil {
		tasks.Schedule(force.Task())
	}
	if sender != nil {
		for _, sound := range epEagleSwipeSounds {
			sender.SendSound(sound[0], 1, sound[1])
		}
	}
	e.rt.p81Later(p, 1, func() {
		epDamage(p, 0)
		if sender != nil {
			sender.SendSound(511, 1, 20)
		}
		epStatement(p, epEagleSwipeMessage)
	})
}

func epStatement(p *game.Player, text string) {
	chain := game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (e *eaglesPeak) threatenKebbit(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != epQuestKebbitNPCID {
		return false
	}
	p := event.Player
	if e.kebbitByPlayer[p] != event.NPC {
		return false
	}
	event.Handled = true
	// 1494 has no transcript index; play the page's
	// variant through its speaker id.
	e.rt.startTranscript(p, epPageSpeakerNPCID, epPage,
		"bringing-over-the-outfit-to-nickolaus-silver-feather-threatening-the-kebbit", nil)
	return true
}

func (e *eaglesPeak) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.NpcID != epQuestKebbitNPCID {
		return
	}
	player := event.Killer
	if player == nil || e.kebbitByPlayer[player] != event.NPC {
		player = event.NPC.Owner()
	}
	if player == nil || e.kebbitByPlayer[player] != event.NPC {
		return
	}
	delete(e.kebbitByPlayer, player)
	e.setBit(player, epBitKebbitDealt)
	location := event.Location
	if manager := e.api.GetItemOnGroundManager(); manager != nil {
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, player.Username, location,
			epSilverFeatherID, 1, nil, false, -1, false, nil))
	}
}

// ---- object interactions ----

func (e *eaglesPeak) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := e.questObjectId(event.ObjectID, p)
	if destination, ok := epTunnelLinks[objectID]; ok {
		event.Handled = true
		e.playVariant(p, "nickolaus-s-camp-entering-any-tunnel-in-the-cave")
		p81Move(p, destination)
		return
	}
	switch {
	case e.isStoneDoor(objectID, event.Location):
		event.Handled = true
		e.openStoneDoor(p)
	case epWinchObjectIDs[objectID]:
		event.Handled = true
		e.operateWinch(p, objectID)
	case epGoldLeverBits[objectID] != 0:
		event.Handled = true
		e.operateGoldLever(p, objectID)
	default:
		switch objectID {
		case epCampfireObjectID:
			event.Handled = true
			e.playVariant(p, "nickolaus-s-camp-interacting-with-the-campfire")
		case epBooksObjectID:
			event.Handled = true
			e.inspectBooks(p)
		case epRockyOutcropObjID:
			event.Handled = true
			e.playVariant(p, "nickolaus-s-camp-interacting-with-the-rocky-outcrop")
		case epCaveEntranceObjID:
			event.Handled = true
			e.enterDungeon(p)
		case epDungeonExitObjID:
			event.Handled = true
			p81Move(p, epSurfaceLandingTile)
		case epGiantFeathersObjID:
			event.Handled = true
			e.takeGiantFeather(p)
		case epBronzePedestalID:
			event.Handled = true
			e.takeBronzeFeather(p)
		case epGoldPedestalObjID:
			event.Handled = true
			e.takeGoldenFeather(p)
		case epBirdseedHolderID:
			event.Handled = true
			e.takeBirdSeed(p)
		case epResetLeverObjectID:
			event.Handled = true
			e.playVariant(p,
				"bringing-over-the-outfit-to-nickolaus-gold-feather-using-the-reset-lever")
		case epSilverPedestalID:
			event.Handled = true
			e.inspectSilverPedestal(p)
		case epSilverRockFirstID:
			event.Handled = true
			e.inspectTrailRock(p, "first")
		case epSilverRockSecondID:
			event.Handled = true
			e.inspectTrailRock(p, "second")
		case epSilverRockWrongID:
			event.Handled = true
			e.playVariant(p,
				"bringing-over-the-outfit-to-nickolaus-silver-feather-inspecting-an-incorrect-rock")
		case epKebbitOpeningID:
			event.Handled = true
			e.inspectKebbitOpening(p)
		}
	}
}

// ---- journal and rewards ----

func (e *eaglesPeak) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= epStageComplete:
		return []string{
			"<str>Charlie at the Ardougne Zoo asked me to find the missing</str>",
			"<str>hunter Nickolaus near Eagles' Peak.</str>",
			"<str>I found him trapped in a giant eagle's nest and helped him</str>",
			"<str>escape with an eagle disguise from the Varrock fancy dress shop.</str>",
			"<str>Nickolaus taught me to catch a ferret, which I took to Charlie.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= epStageHasFerret:
		return []string{
			"<str>Nickolaus taught me how to capture a ferret.</str>",
			"",
			"I should take the <col=800000>ferret</col> to <col=800000>Charlie</col> at the",
			"<col=800000>Ardougne Zoo</col>.",
		}
	case stage >= epStageRescued:
		return []string{
			"<str>I gave Nickolaus his eagle disguise so he could escape the nest.</str>",
			"",
			"I should meet <col=800000>Nickolaus</col> at the <col=800000>camp-site</col> north",
			"of Eagles' Peak so he can teach me to catch a ferret.",
		}
	case stage >= epStageDisguise:
		return []string{
			"<str>Nickolaus is trapped in a giant eagle's nest.</str>",
			"<str>The fancy dress shop owner made me two eagle disguises.</str>",
			"",
			"I should take a disguise to <col=800000>Nickolaus</col> in the cave.",
		}
	case stage >= epStageMetNickolaus:
		return []string{
			"<str>I found Nickolaus trapped in a giant eagle's nest.</str>",
			"",
			"Nickolaus needs an eagle <col=800000>disguise</col>; the fancy dress",
			"shop owner in <col=800000>Varrock</col> can make one from 10 giant",
			"eagle feathers, swamp tar and yellow dye.",
			"",
			"The three feathers on the <col=800000>stone door</col> are still missing.",
		}
	case stage >= epStageEntered:
		return []string{
			"<str>I found Nickolaus' abandoned camp and a metal feather in a book.</str>",
			"<str>The metal feather opened a passage into the mountain.</str>",
			"",
			"I should explore the cave and look for <col=800000>Nickolaus</col>.",
		}
	case stage >= epStageMetalFeather:
		return []string{
			"<str>I found an abandoned camp-site and a metal feather inside a book.</str>",
			"",
			"Maybe the <col=800000>metal feather</col> fits the strange part of the",
			"cliff face found by climbing the rocks north of the camp-site.",
		}
	case stage >= epStageStarted:
		return []string{
			"Charlie at the <col=800000>Ardougne Zoo</col> asked me to find the",
			"hunter <col=800000>Nickolaus</col>, last seen west of the",
			"<col=800000>Gnome Stronghold</col> at <col=800000>Eagles' Peak</col>.",
			"",
			"I should look for his camp-site on the north side of the mountain.",
		}
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Charlie</col> at the",
			"<col=800000>East Ardougne Zoo</col>.",
			"",
			"I need level 27 Hunter.",
		}
	}
}

func epReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillHunter, 2500)
}

// ---- login / zones ----

func (e *eaglesPeak) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	e.rt.refreshQuestList(p, false)
	e.installCampObjects()
	if epInDungeon(p) {
		e.ensureDungeonSpawns(p)
	}
	e.ensureCampNickolaus(p)
}

func (e *eaglesPeak) handleZoneEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	e.installCampObjects()
	if epInDungeon(p) {
		e.ensureDungeonSpawns(p)
	}
	e.ensureCampNickolaus(p)
}

func (e *eaglesPeak) handlePlayerGone(p *game.Player) {
	if p != nil {
		e.clearOwnedNpcs(p)
	}
}

// epNativeProgress: native eaglepeak_quest phases from
// QH 06da90; cache DB endstate is 40. Keep the compact
// durable stages used by dialogue, puzzles and existing
// saves.
func epNativeProgress(stage int, p *game.Player) int {
	phases := []int{0, 5, 10, 15, 15, 20, 25, 35, 40}
	if stage < 0 {
		stage = 0
	}
	if stage > epStageComplete {
		stage = epStageComplete
	}
	return phases[stage]
}

func registerEaglesPeak(rt *runtime, api *plugins.Api) *eaglesPeak {
	e := &eaglesPeak{
		rt: rt, api: api,
		eagleByPlayer:          map[*game.Player]*game.NPC{},
		shoutNickolausByPlayer: map[*game.Player]*game.NPC{},
		nestNickolausByPlayer:  map[*game.Player]*game.NPC{},
		campNickolausByPlayer:  map[*game.Player]*game.NPC{},
		kebbitByPlayer:         map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(epBitsAttribute)
	api.PersistAttribute(epGoldFedAttribute)
	api.PersistAttribute(epGoldLeversAttribute)
	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "eagles_peak",
		Name:            epPage,
		VarpID:          epVarp,
		HasVarp:         true,
		VarbitID:        epVarbitStage,
		HasVarbit:       true,
		VarbitValue:     epNativeProgress,
		StartedValue:    intPtr(epStageStarted),
		CompletionValue: intPtr(epStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillHunter, Amount: 2500, Label: "Hunter"},
		},
		OtherRewards: []string{
			"Ability to use box traps",
			"Access to the eagle transport system",
			"A box trap",
		},
		BuildJournal: e.journal,
		OnReward:     epReward,
	})
	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", e.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:choice", e.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:condition", e.handleDialogueCondition)
	api.OnCustomEvent("npc-dialogue:action", e.handleDialogueAction)
	api.OnItemAction(e.handleItemAction)
	api.OnObjectInteraction(e.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcInteraction("Nickolaus", map[string]plugins.NpcInteractionHandler{
		"Shout-to": e.shoutToNickolaus,
	})
	api.OnNpcInteraction("Eagle", map[string]plugins.NpcInteractionHandler{
		"Walk-past": e.walkPastEagle,
	})
	api.OnNpcInteraction("Kebbit", map[string]plugins.NpcInteractionHandler{
		"Threaten": e.threatenKebbit,
	})
	api.OnNpcDeath(e.handleNpcDeath)
	api.OnZoneEnter(epCampZone, e.handleZoneEnter)
	api.OnZoneEnter(epDungeonZone, e.handleZoneEnter)
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		e.installCampObjects()
	})
	api.OnPlayerLogin(e.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			e.handlePlayerGone(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			e.handlePlayerGone(event.Player)
		}
	})
	return e
}
