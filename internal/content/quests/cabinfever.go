package quests

import (
	"math/rand/v2"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Cabin Fever (members), ported from CabinFever.Quest.js
// (2,629 lines).
//
// Stages are the durable 1-9 values upstream keeps; the
// wire varp 655 is mapped through cabinWireStage (cache
// DB completes at 140, each objective's own action adds
// the odd 10). Gameplay state lives in the real varbits
// 1741-1765 (cannon, holes, plunder, fuse, book, gold),
// persisted here as one attribute per varbit and resent
// on login/bootstrap, where upstream persists the packed
// varps 656/657/658.
//
// Requirements: 42 Agility, 45 Crafting, 50 Smithing, 40
// Ranged; Pirate's Treasure, Rum Deal and Priest in Peril.
// Rewards: 2 Quest Points; 7,000 Crafting/Smithing/
// Agility XP; the Book o' Piracy; Mos Le'Harmless access;
// 10,000 coins claimable from Bill after the quest.
//
// Gaps / approximations (fail closed, named):
//   - The battle ships are the static map, not an
//     instance; per-player varbits and owned locker/rope
//     locs keep each player's ship apart (upstream).
//   - Timed sequences (fuse lay/burn, barrel swap, shot
//     flight, rope swing, locker opening, sail fades) are
//     compressed: state changes land at once, with the
//     upstream animations/sounds/messages and transcript
//     variants, instead of the capture's tick choreography
//     and exactmove slides. A swing still consumes the
//     rope, can fall (1 in 3 at 42+ Agility, always below
//     it) and drains run energy on a fall.
//   - The end cutscene is transcript-only: the player is
//     moved to The Other Inn, handed the book and played
//     "end-of-quest-cutscene"; completion rides its
//     action step, with a direct finish if the transcript
//     cannot start and login reconciliation if a logout
//     lands between the third hole and completion.
//   - The Book o' Piracy opens with a short summary, not
//     the upstream book text (no verbatim data import).
//   - The port-ship Bill spawn-row swap (4013 -> 4014)
//     and the plunder-chest route claim are not wired;
//     Talk-to on every Bill id is claimed by name instead.
//   - Teleporting out of the battle is not wired
//     (upstream gap, carried).

const (
	cabinPage     = "Cabin Fever"
	cabinBillPage = "Bill Teach"

	cabinVarp = 655

	cabinVBCannon       = 1741
	cabinVBCannonPowder = 1742
	cabinVBCannonTamp   = 1743
	cabinVBCannonAmmo   = 1744
	cabinVBCannonFuse   = 1745
	cabinVBCannonClean  = 1746
	cabinVBEnemyCannon  = 1749
	cabinVBHullHoles    = 1750
	cabinVBHole1        = 1751
	cabinVBPlunder      = 1752
	cabinVBCrate        = 1753
	cabinVBChest        = 1754
	cabinVBBarrel       = 1755
	cabinVBGunpowder    = 1756
	cabinVBHole2        = 1757
	cabinVBHole3        = 1758
	cabinVBHolesPatched = 1759
	cabinVBHolesProofed = 1760
	cabinVBFuse1        = 1761
	cabinVBFuse2        = 1762
	cabinVBGivenBook    = 1763
	cabinVBGold         = 1765
	cabinVBSwingOver    = 1740
	cabinVBSwingBack    = 1764

	cabinStageStarted  = 1
	cabinStageSailing  = 2
	cabinStageCannon   = 3
	cabinStageLeaks    = 4
	cabinStagePlunder  = 5
	cabinStageFix      = 6
	cabinStageFire     = 7
	cabinStageSink     = 8
	cabinStageComplete = 9

	cabinCannonEmpty    = 0
	cabinCannonExploded = 1
	cabinCannonStripped = 2
	cabinCannonArmed    = 3
	cabinAmmoBall       = 1
	cabinAmmoCanister   = 2

	cabinBillPub       = 4011
	cabinBillPub2      = 4012
	cabinBillPortRow   = 4013
	cabinBillShip      = 4014
	cabinBillMosInn    = 4015
	cabinBillMosShip   = 4016
	cabinMosPirateBase = 4023
	cabinPirateBase    = 4043

	cabinObjGangplank    = 11209
	cabinObjCannon       = 11213
	cabinObjEnemyCrate   = 11227
	cabinObjEnemyChest   = 11230
	cabinObjEnemyBarrel  = 11233
	cabinObjPlunderStore = 11236
	cabinObjPowderBarrel = 11237
	cabinObjFuse1        = 11241
	cabinObjFuse2        = 11242
	cabinObjNetDown      = 11244
	cabinObjPowder       = 11245
	cabinObjRepairLocker = 11246
	cabinObjRepairOpen   = 11247
	cabinObjGunLocker    = 11248
	cabinObjGunOpen      = 11249
	cabinObjNetUp        = 11310
	cabinObjSwingRope    = 11311

	cabinItemFuse         = 7109
	cabinItemGunpowder    = 7108
	cabinItemCanister     = 7118
	cabinItemCanisterAlt  = 7149
	cabinItemCannonBall   = 7119
	cabinItemRamrod       = 7120
	cabinItemPlank        = 7121
	cabinItemPlunder      = 7143
	cabinItemBook         = 7144
	cabinItemCannonBarrel = 7145
	cabinItemBrokenCannon = 7146
	cabinItemPlankAlt     = 7148
	cabinItemTacks        = 7150
	cabinItemRopeAlt      = 7155
	cabinItemTinderAlt    = 7156
	cabinItemSwampPaste   = 1941
	cabinItemHammer       = 2347
	cabinItemTinderbox    = 590
	cabinItemRope         = 954
	cabinItemSteelBall    = 2
	cabinItemCoins        = 995

	cabinFlagsAttr     = "quest.cabin_fever.flags"
	cabinCrewHitsAttr  = "cabin-fever:crew-hits"
	cabinSwingLandAttr = "quest.cabin_fever.swing_landing"
	cabinFlagShipTalk  = 1 << 0
	cabinFlagClean     = 1 << 1

	cabinGunIface    = 501
	cabinRepairIface = 502

	cabinStartHook   = "quest:cabin-fever:start"
	cabinArriveStep  = "cabin-fever:arrive"
	cabinCrewHitsReq = 1
	cabinCanisterDmg = 52
)

var (
	cabinBillIDs = map[int]bool{
		cabinBillPub: true, cabinBillPub2: true, cabinBillPortRow: true,
		cabinBillShip: true, cabinBillMosInn: true, cabinBillMosShip: true,
	}
	cabinHoleByObject = map[int]int{
		11221: cabinVBHole1, 11222: cabinVBHole2, 11223: cabinVBHole3,
	}
	cabinSailObjects = map[int]bool{
		11280: true, 11281: true, 11282: true, 11283: true,
		11292: true, 11293: true, 11294: true, 11297: true,
		11298: true, 11299: true, 11300: true, 11301: true,
		11303: true, 11304: true,
	}
	cabinTinderboxes = map[int]bool{590: true, 591: true, cabinItemTinderAlt: true, 2946: true}
	cabinBullseyes   = map[int]bool{4548: true, 4549: true, 4550: true}
	cabinVarbits     = []int{
		cabinVBSwingOver, cabinVBCannon, cabinVBCannonPowder, cabinVBCannonTamp,
		cabinVBCannonAmmo, cabinVBCannonFuse, cabinVBCannonClean, cabinVBEnemyCannon,
		cabinVBHullHoles, cabinVBHole1, cabinVBPlunder, cabinVBCrate, cabinVBChest,
		cabinVBBarrel, cabinVBGunpowder, cabinVBHole2, cabinVBHole3,
		cabinVBHolesPatched, cabinVBHolesProofed, cabinVBFuse1, cabinVBFuse2,
		cabinVBGivenBook, cabinVBSwingBack, cabinVBGold,
	}
	cabinBattleDeck  = game.Location{X: 1815, Y: 4833, Z: 1}
	cabinPortDeck    = game.Location{X: 3714, Y: 3497, Z: 1}
	cabinMosInn      = game.Location{X: 3665, Y: 2980, Z: 0}
	cabinPortPhasm   = game.Location{X: 3679, Y: 3494, Z: 0}
	cabinWestYardarm = game.Location{X: 1816, Y: 4830, Z: 2}
	cabinEastYardarm = game.Location{X: 1823, Y: 4835, Z: 2}
	cabinWestNet     = game.Location{X: 1817, Y: 4831, Z: 1}
	cabinEastNet     = game.Location{X: 1824, Y: 4834, Z: 1}
	cabinObjectives  = []struct {
		at   int
		text string
	}{
		{cabinStageLeaks, "Take rope and a fuse below deck and destroy the enemy cannon."},
		{cabinStagePlunder, "Repair the three holes in the Adventurous' hull."},
		{cabinStageFix, "Steal ten loads of plunder from the enemy ship."},
		{cabinStageSink, "Hit the enemy pirates with canister shot."},
		{cabinStageComplete, "Sink the enemy ship with three cannonball hits."},
	}
	cabinReturning = map[int]string{
		cabinStageCannon:  "dealing-with-the-cannon-the-enemy-reappears",
		cabinStageLeaks:   "sort-out-the-leaks-returning-to-battle-after-dealing-with-the-cannon",
		cabinStagePlunder: "time-to-plunder-returning-to-plunder-from-the-port",
		cabinStageFix:     "fixing-up-the-cannon-returning-to-fix-the-cannon-from-the-port",
		cabinStageFire:    "talking-to-bill-teach-again-before-firing-the-cannon-returning-to-fire-the-cannon-from-the-port",
		cabinStageSink:    "sinking-the-enemy-ship-returning-to-sinking-from-the-port",
	}
)

type cabinPlunderSource struct {
	varbit  int
	amount  int
	refill  int
	variant string
}

var cabinPlunderSources = map[int]cabinPlunderSource{
	cabinObjEnemyChest:  {cabinVBChest, 3, 300, "time-to-plunder-plundering-the-chest"},
	cabinObjEnemyCrate:  {cabinVBCrate, 2, 200, "time-to-plunder-looting-the-crate"},
	cabinObjEnemyBarrel: {cabinVBBarrel, 1, 100, "time-to-plunder-ransacking-the-barrel"},
}

type cabinFever struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	rand   func() float64

	plunderOutcome map[*game.Player]string
	fireOutcome    map[*game.Player]string
	refillGen      map[*game.Player]map[int]int
	ownedLocs      map[*game.Player]map[string]*game.GameObject
	endPlaying     map[*game.Player]bool
}

func (q *cabinFever) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *cabinFever) setStage(p *game.Player, value int) {
	if q.stageOf(p) != value {
		q.quest.SetStage(p, value)
	}
}

func cabinVBAttr(id int) string { return "quest.cabin_fever.vb" + itoa(id) }

func (q *cabinFever) vb(p *game.Player, id int) int { return p81Attr(p, cabinVBAttr(id)) }

func (q *cabinFever) setVB(p *game.Player, id, value int) {
	p.SetAttribute(cabinVBAttr(id), value)
	pogSendVarbit(p, id, value)
}

func (q *cabinFever) flags(p *game.Player) int { return p81Attr(p, cabinFlagsAttr) }

func (q *cabinFever) hasFlag(p *game.Player, flag int) bool { return q.flags(p)&flag != 0 }

func (q *cabinFever) setFlag(p *game.Player, flag int) {
	p.SetAttribute(cabinFlagsAttr, q.flags(p)|flag)
}

func (q *cabinFever) crewHits(p *game.Player) int { return p81Attr(p, cabinCrewHitsAttr) }

func (q *cabinFever) holesFixed(p *game.Player) bool {
	return q.vb(p, cabinVBHole1) >= 2 && q.vb(p, cabinVBHole2) >= 2 &&
		q.vb(p, cabinVBHole3) >= 2
}

func (q *cabinFever) objectiveDone(p *game.Player, stage int) bool {
	switch stage {
	case cabinStageCannon:
		return q.vb(p, cabinVBEnemyCannon) != 0
	case cabinStageLeaks:
		return q.holesFixed(p)
	case cabinStagePlunder:
		return q.vb(p, cabinVBPlunder) >= 10
	case cabinStageFix:
		return q.vb(p, cabinVBCannon) == cabinCannonEmpty
	case cabinStageFire:
		return q.crewHits(p) >= cabinCrewHitsReq
	}
	return false
}

func (q *cabinFever) wireStage(stage int, p *game.Player) int {
	base, ok := map[int]int{
		0: 0, cabinStageStarted: 10, cabinStageSailing: 20, cabinStageCannon: 30,
		cabinStageLeaks: 50, cabinStagePlunder: 70, cabinStageFix: 90,
		cabinStageFire: 110, cabinStageSink: 130, cabinStageComplete: 140,
	}[stage]
	if !ok {
		if stage >= cabinStageComplete {
			return 140
		}
		return 0
	}
	if p != nil && q.objectiveDone(p, stage) {
		return base + 10
	}
	return base
}

func (q *cabinFever) syncQuestVarp(p *game.Player) {
	if s := p81SenderOf(p); s != nil {
		s.SendVarp(cabinVarp, q.wireStage(q.stageOf(p), p))
	}
}

func (q *cabinFever) resetState(p *game.Player) {
	for _, id := range cabinVarbits {
		q.setVB(p, id, 0)
	}
	p.SetAttribute(cabinFlagsAttr, 0)
	p.SetAttribute(cabinCrewHitsAttr, 0)
	p.SetAttribute(cabinSwingLandAttr, nil)
	delete(q.plunderOutcome, p)
	delete(q.fireOutcome, p)
	delete(q.refillGen, p)
	q.clearOwnedLocs(p)
}

func (q *cabinFever) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= 42 &&
		p.Skills().MaxLevel(game.SkillCrafting) >= 45 &&
		p.Skills().MaxLevel(game.SkillSmithing) >= 50 &&
		p.Skills().MaxLevel(game.SkillRanged) >= 40 &&
		k132aQuestComplete(q.rt, p, "pirates_treasure") &&
		k132aQuestComplete(q.rt, p, "rum_deal") &&
		k132aQuestComplete(q.rt, p, "priest_in_peril")
}

func (q *cabinFever) later(p *game.Player, ticks int, fn func()) {
	if ticks <= 0 || q.rt.taskManager() == nil {
		fn()
		return
	}
	q.rt.p81Later(new(int), ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func (q *cabinFever) whenIdle(p *game.Player, fn func()) {
	if q.rt.taskManager() == nil {
		fn()
		return
	}
	var step func()
	step = func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			q.rt.p81Later(new(int), 2, step)
			return
		}
		fn()
	}
	q.rt.p81Later(new(int), 2, step)
}

func cabinAnimate(p *game.Player, id int) { p.PerformAnimation(id, 0) }

func cabinSound(p *game.Player, id int) {
	if s := p81SenderOf(p); s != nil {
		s.SendSound(id, 1, 0)
	}
}

func (q *cabinFever) play(p *game.Player, variant string) bool {
	return q.rt.startTranscript(p, cabinBillShip, cabinPage, variant, nil)
}

// ---- owned locs (open lockers, swing rope) ----

func cabinLocKey(loc game.Location) string {
	return itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
}

func (q *cabinFever) showOwnedLoc(p *game.Player, id int, loc game.Location, face int) {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	locs := q.ownedLocs[p]
	if locs == nil {
		locs = map[string]*game.GameObject{}
		q.ownedLocs[p] = locs
	}
	if previous := locs[cabinLocKey(loc)]; previous != nil {
		manager.Deregister(previous, true)
	}
	object := game.NewGameObject(id, loc, 10, face, nil).SetOwner(p)
	manager.Register(object, true)
	locs[cabinLocKey(loc)] = object
}

func (q *cabinFever) hideOwnedLoc(p *game.Player, loc game.Location) {
	locs := q.ownedLocs[p]
	object := locs[cabinLocKey(loc)]
	if object == nil {
		return
	}
	delete(locs, cabinLocKey(loc))
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(object, true)
	}
}

func (q *cabinFever) clearOwnedLocs(p *game.Player) {
	for _, object := range q.ownedLocs[p] {
		if manager := q.api.GetObjectManager(); manager != nil {
			manager.Deregister(object, true)
		}
	}
	delete(q.ownedLocs, p)
}

// ---- variant selection ----

func (q *cabinFever) pirateVariant(npcID int, p *game.Player) string {
	stage := q.stageOf(p)
	if stage < cabinStageCannon || stage >= cabinStageComplete {
		return ""
	}
	return "dealing-with-the-cannon-talking-to-enemy-pirates-pirate-" +
		itoa((npcID-cabinPirateBase)%8+1)
}

func (q *cabinFever) billVariant(npcID int, p *game.Player) string {
	stage := q.stageOf(p)
	if npcID == cabinBillPub || npcID == cabinBillPub2 {
		switch {
		case stage >= cabinStageComplete:
			return "standard-dialogue-after-completing-cabin-fever-inside-the-green-ghost"
		case stage >= cabinStageCannon:
			return "dealing-with-the-cannon-talking-to-bill-teach-in-the-pub-after-running-away"
		case stage >= cabinStageStarted:
			return "speaking-to-bill-teach-again-at-the-pub"
		}
		return "starting-the-quest"
	}
	if stage >= cabinStageComplete {
		if q.vb(p, cabinVBGold) == 0 {
			return "end-of-quest-cutscene-claiming-the-loot-from-bill-teach-after-the-quest"
		}
		return "standard-dialogue-after-completing-cabin-fever-on-board-the-adventurous"
	}
	switch stage {
	case cabinStageCannon:
		if q.vb(p, cabinVBEnemyCannon) != 0 {
			q.setStage(p, cabinStageLeaks)
			return "sort-out-the-leaks"
		}
		return "dealing-with-the-cannon-talking-to-bill-teach-on-the-deck"
	case cabinStageLeaks:
		if q.holesFixed(p) {
			q.setStage(p, cabinStagePlunder)
			return "sort-out-the-leaks-after-all-the-holes-have-been-fixed"
		}
		return "sort-out-the-leaks-talking-to-bill-teach-again-before-patching-the-leaks"
	case cabinStagePlunder:
		if q.vb(p, cabinVBPlunder) >= 10 {
			q.setStage(p, cabinStageFix)
			return "fixing-up-the-cannon"
		}
		return "time-to-plunder-talking-to-bill-teach-before-plundering"
	case cabinStageFix:
		if q.vb(p, cabinVBCannon) == cabinCannonEmpty {
			q.setStage(p, cabinStageFire)
			return "fixing-up-the-cannon-talking-to-bill-teach-after-replacing-the-barrel"
		}
		return "fixing-up-the-cannon-talking-to-bill-teach-before-fixing-the-cannon"
	case cabinStageFire:
		if q.crewHits(p) >= cabinCrewHitsReq {
			q.setStage(p, cabinStageSink)
			return "sinking-the-enemy-ship"
		}
		return "talking-to-bill-teach-again-before-firing-the-cannon"
	case cabinStageSink:
		return "sinking-the-enemy-ship-talking-to-bill-teach-before-sinking-the-enemy-ship"
	}
	return ""
}

func (q *cabinFever) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	if npcID >= cabinPirateBase && npcID < cabinPirateBase+10 {
		if variant := q.pirateVariant(npcID, p); variant != "" {
			return p81Variant(cabinPage, variant)
		}
		return nil
	}
	if cabinBillIDs[npcID] {
		if variant := q.billVariant(npcID, p); variant != "" {
			return p81Variant(cabinPage, variant)
		}
		return nil
	}
	// Mos Le'Harmless pirates speak plainly only to a book carrier.
	for _, page := range ctx.Pages {
		hasWithout := false
		for _, variant := range page.Variants {
			if variant == "standard-dialogue-without-book-o-piracy" {
				hasWithout = true
			}
		}
		if !hasWithout {
			continue
		}
		if !p81Has(p, cabinItemBook, 1) {
			return p81Variant(page.Page, "standard-dialogue-without-book-o-piracy")
		}
		own := "standard-dialogue-with-book-o-piracy-pirate-" + itoa(npcID-cabinMosPirateBase+1)
		for _, variant := range page.Variants {
			if variant == "standard-dialogue-with-book-o-piracy" {
				return p81Variant(page.Page, variant)
			}
		}
		for _, variant := range page.Variants {
			if variant == own {
				return p81Variant(page.Page, own)
			}
		}
		return nil
	}
	return nil
}

func (q *cabinFever) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "tOUrYm":
		return p81Answer(!q.meetsRequirements(p))
	case "sI29_K":
		return p81Answer(k132aQuestComplete(q.rt, p, "pandemonium"))
	case "nYB5Ct", "i_o3EW", "nv5rAi":
		return p81Answer(q.plunderOutcome[p] == "recently")
	case "P2hlqW":
		return p81Answer(!p81Has(p, cabinItemPlunder, 1))
	case "lmQHxO":
		return p81Answer(q.vb(p, cabinVBPlunder) >= 10)
	case "bstDB6":
		return p81Answer(p81Has(p, cabinItemPlunder, 1))
	case "w1Zyh9":
		return p81Answer(q.vb(p, cabinVBCannonClean) == 1)
	case "_NOmCU":
		return p81Answer(q.vb(p, cabinVBCannonPowder) == 1)
	case "67EEol":
		return p81Answer(q.vb(p, cabinVBCannonPowder) == 1 && q.vb(p, cabinVBCannonTamp) == 0)
	case "KdivQ3":
		return p81Answer(q.vb(p, cabinVBCannonAmmo) != 0)
	case "yB3kDW":
		return p81Answer(q.vb(p, cabinVBCannonAmmo) != 0 &&
			q.vb(p, cabinVBCannonPowder) == 1 && q.vb(p, cabinVBCannonTamp) == 1)
	case "vxCacB":
		return p81Answer(q.vb(p, cabinVBCannonAmmo) != 0 &&
			!(q.vb(p, cabinVBCannonPowder) == 1 && q.vb(p, cabinVBCannonTamp) == 1))
	case "u0ykQP", "OZhmZH":
		return p81Answer(q.fireOutcome[p] == "hit")
	case "6SgoXA", "S_IaKw":
		return p81Answer(q.fireOutcome[p] == "miss")
	case "3Wo2Mp":
		return p81Answer(p.Location().Y > 3200)
	case "_N7OXw":
		return p81Answer(p.Location().Y <= 3200)
	case "hO36Ny":
		return p81Answer(!p81Has(p, cabinItemBook, 1))
	}
	return nil
}

func (q *cabinFever) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID != "bstDB6" {
		return
	}
	if q.stageOf(event.Player) != cabinStageFix {
		return
	}
	if extra := event.Player.Inventory().GetAmount(cabinItemPlunder); extra > 0 {
		p81Delete(event.Player, cabinItemPlunder, extra)
	}
}

// ---- Bill, sailing, return home ----

func (q *cabinFever) inBattle(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 1800 && loc.X <= 1840 && loc.Y >= 4810 && loc.Y <= 4850
}

func (q *cabinFever) battleStage(p *game.Player) bool {
	stage := q.stageOf(p)
	return stage >= cabinStageCannon && stage < cabinStageComplete
}

func cabinIsPortShipBill(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID == cabinBillShip {
		return true
	}
	if event.NpcID != cabinBillPub && event.NpcID != cabinBillPortRow {
		return false
	}
	loc := event.Location
	return loc.Z == 1 && loc.X >= 3708 && loc.X <= 3720 && loc.Y >= 3488 && loc.Y <= 3508
}

func (q *cabinFever) talkToBill(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !cabinBillIDs[event.NpcID] ||
		q.inBattle(event.Player) || !cabinIsPortShipBill(event) {
		return false
	}
	p := event.Player
	if q.battleStage(p) {
		return q.rt.startTranscript(p, cabinBillShip, cabinPage,
			"dealing-with-the-cannon-talking-to-bill-teach-on-the-adventurous-after-running-away", nil)
	}
	if stage := q.stageOf(p); stage != cabinStageStarted && stage != cabinStageSailing {
		return false
	}
	if q.hasFlag(p, cabinFlagShipTalk) {
		q.rt.startTranscript(p, cabinBillShip, cabinPage,
			"speaking-to-bill-teach-on-the-ship-talking-to-bill-teach-again-before-setting-sail", nil)
	} else {
		q.setFlag(p, cabinFlagShipTalk)
		q.rt.startTranscript(p, cabinBillShip, cabinPage, "speaking-to-bill-teach-on-the-ship", nil)
	}
	return true
}

func (q *cabinFever) talkToPirate(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID < cabinPirateBase || event.NpcID >= cabinPirateBase+10 {
		return false
	}
	variant := q.pirateVariant(event.NpcID, event.Player)
	if variant == "" {
		return false
	}
	return q.rt.startTranscript(event.Player, event.NpcID, cabinPage, variant, event.NPC)
}

func (q *cabinFever) billReturnHome(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != cabinBillShip ||
		!q.battleStage(event.Player) || !q.inBattle(event.Player) {
		return false
	}
	return q.play(event.Player, "dealing-with-the-cannon-choosing-the-return-home-option")
}

func (q *cabinFever) sail(p *game.Player) {
	q.setStage(p, cabinStageSailing)
	q.whenIdle(p, func() {
		played := q.rt.startTranscriptSelect(p, cabinBillShip, cabinPage, "cutscene-on-the-ship", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return append(steps, definition.DialogueStep{Type: "action", ID: cabinArriveStep})
			})
		if !played {
			q.arriveOnBattleShip(p)
		}
	})
}

func (q *cabinFever) arriveOnBattleShip(p *game.Player) {
	if q.stageOf(p) != cabinStageSailing {
		return
	}
	q.setVB(p, cabinVBCannon, cabinCannonExploded)
	q.setFlag(p, cabinFlagClean)
	q.setStage(p, cabinStageCannon)
	p81Move(p, cabinBattleDeck)
}

func (q *cabinFever) returnToPort(p *game.Player) bool {
	if !q.battleStage(p) || !q.inBattle(p) {
		return false
	}
	if plunder := p.Inventory().GetAmount(cabinItemPlunder); plunder > 0 {
		p81Delete(p, cabinItemPlunder, plunder)
	}
	q.clearOwnedLocs(p)
	q.scenes.Fade(p, true)
	p81Move(p, cabinPortDeck)
	q.scenes.Fade(p, false)
	q.scenes.CloseFade(p)
	return true
}

func (q *cabinFever) sailBack(p *game.Player) bool {
	if !q.battleStage(p) || q.inBattle(p) {
		return false
	}
	q.scenes.Fade(p, true)
	p81Move(p, cabinBattleDeck)
	q.scenes.Fade(p, false)
	q.scenes.CloseFade(p)
	if variant := cabinReturning[q.stageOf(p)]; variant != "" {
		q.play(p, variant)
	}
	return true
}

func (q *cabinFever) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !cabinBillIDs[event.NPCID] {
		return
	}
	p := event.Player
	switch event.Option {
	case "Yes.", "Yes, I am a man of my word.", "Yes, I am a woman of my word.":
		if q.stageOf(p) == 0 && q.meetsRequirements(p) {
			q.setStage(p, cabinStageStarted)
		}
	case "Let's go Cap'n!":
		if stage := q.stageOf(p); stage == cabinStageStarted || stage == cabinStageSailing {
			q.sail(p)
		} else {
			q.whenIdle(p, func() { q.sailBack(p) })
		}
	}
}

func (q *cabinFever) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		!cabinBillIDs[event.NPCID] || event.Hook != cabinStartHook {
		return
	}
	if q.stageOf(event.Player) != 0 {
		return
	}
	if !q.meetsRequirements(event.Player) {
		event.End = true
		return
	}
	q.setStage(event.Player, cabinStageStarted)
}

// ---- completion, book, gold ----

func (q *cabinFever) giveBook(p *game.Player) bool {
	if p81Has(p, cabinItemBook, 1) {
		return false
	}
	if p81FreeSlots(p) < 1 {
		p81Drop(p, cabinItemBook, 1, p.Location())
		return true
	}
	p81Give(p, cabinItemBook, 1)
	return true
}

func (q *cabinFever) handOverBook(p *game.Player) {
	if p81FreeSlots(p) == 0 && !p81Has(p, cabinItemBook, 1) {
		return
	}
	q.giveBook(p)
	q.setVB(p, cabinVBGivenBook, 1)
}

func (q *cabinFever) finishQuest(p *game.Player) bool {
	if q.stageOf(p) != cabinStageSink || q.vb(p, cabinVBHullHoles) < 3 {
		return false
	}
	if !q.quest.IsComplete(p) {
		q.quest.Complete(p, CompleteOptions{})
	}
	q.setVB(p, cabinVBGivenBook, 1)
	if p.Location() != cabinMosInn {
		p81Move(p, cabinMosInn)
	}
	delete(q.endPlaying, p)
	return true
}

func (q *cabinFever) playEnd(p *game.Player) {
	if q.stageOf(p) != cabinStageSink || q.vb(p, cabinVBHullHoles) < 3 || q.endPlaying[p] {
		return
	}
	q.endPlaying[p] = true
	p81Move(p, cabinMosInn)
	q.handOverBook(p)
	if !q.play(p, "end-of-quest-cutscene") {
		q.finishQuest(p)
	}
}

func (q *cabinFever) claimGold(p *game.Player) bool {
	if !q.quest.IsComplete(p) || q.vb(p, cabinVBGold) != 0 {
		return false
	}
	before := p.Inventory().GetAmount(cabinItemCoins)
	p81Give(p, cabinItemCoins, 10000)
	if p.Inventory().GetAmount(cabinItemCoins)-before < 10000 {
		p.SendMessage("You need a free inventory space for the coins.")
		return false
	}
	q.setVB(p, cabinVBGold, 1)
	return true
}

func (q *cabinFever) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case cabinArriveStep:
		event.Handled = true
		q.arriveOnBattleShip(p)
	case "jL6Wr9", "KyzlKD", "nB1f3U", "VtGqie", "iPgikU", "dvv3hz", "LK2o0B", "ZKsa3t", "ASsVuT":
		event.Handled = true
	case "z_5d-M":
		event.Handled = true
		p.SendMessage("You don't need a Ramrod right now.")
	case "7Zv7QG":
		if q.stageOf(p) != cabinStageSink || q.vb(p, cabinVBHullHoles) < 3 {
			return
		}
		event.Handled = true
		q.whenIdle(p, func() { q.playEnd(p) })
	case "8EJUBr":
		event.Handled = true
		q.returnToPort(p)
	case "V-4Bls":
		event.Handled = true
		q.finishQuest(p)
	case "RMIMnr":
		event.Handled = true
		q.claimGold(p)
	case "5mdRTN":
		if !q.quest.IsComplete(p) || p81Has(p, cabinItemBook, 1) {
			return
		}
		event.Handled = true
		q.giveBook(p)
	case "ovllfq":
		if !q.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		p81Move(p, cabinMosInn)
	case "fvjsNS":
		if !q.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		p81Move(p, cabinPortPhasm)
	}
}

func cabinBookSide(lines ...string) []BookLine {
	out := make([]BookLine, len(lines))
	for i, line := range lines {
		out[i] = BookLine{Text: line}
	}
	return out
}

func (q *cabinFever) readBook(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != cabinItemBook ||
		!p81Has(event.Player, cabinItemBook, 1) {
		return false
	}
	// Summary only: the upstream book text is not imported.
	q.rt.openBook(event.Player, "The Little Book o' Piracy", bookPagesFromSpreads([]BookSpread{
		{cabinBookSide(
			"Chapter 1; So you've decided", "to become a pirate.", "",
			"Piracy is a life of adventure", "and romance, and the book",
			"congratulates the reader on", "the career choice.",
		), cabinBookSide(
			"Chapter 2; Looking like", "a pirate.", "",
			"A pirate must look nautical:", "striped trousers, a tattered",
			"uniform, and piratical", "accessories.",
		)},
		{cabinBookSide(
			"Chapter 3; Pirate to", "Gielinorian phrasebook.", "",
			"Arr, scurvy, cap'n and", "landlubber are explained",
			"for the new pirate.",
		), nil},
	}), nil)
	return true
}

// ---- gangplank, lockers ----

func (q *cabinFever) handleGangplank(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil ||
		request.ObjectID != cabinObjGangplank || q.stageOf(request.Player) != 0 {
		return
	}
	request.Handled = true
	q.rt.startTranscript(request.Player, cabinBillPub, cabinPage,
		"starting-the-quest-trying-to-board-the-adventurous-before-starting-the-quest", nil)
}

func (q *cabinFever) crossGangplank(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != cabinObjGangplank ||
		q.stageOf(event.Player) != 0 {
		return false
	}
	q.rt.startTranscript(event.Player, cabinBillPub, cabinPage,
		"starting-the-quest-trying-to-board-the-adventurous-before-starting-the-quest", nil)
	return true
}

type cabinLocker struct {
	open     int
	loc      game.Location
	face     int
	faceOpen int
	iface    int
}

var cabinLockers = map[int]cabinLocker{
	cabinObjRepairLocker: {cabinObjRepairOpen, game.Location{X: 1814, Y: 4832, Z: 0}, 3, 3, cabinRepairIface},
	cabinObjGunLocker:    {cabinObjGunOpen, game.Location{X: 1816, Y: 4833, Z: 0}, 1, 1, cabinGunIface},
}

func (q *cabinFever) lockerStage(p *game.Player) bool {
	stage := q.stageOf(p)
	return stage >= cabinStageCannon && stage < cabinStageComplete
}

func (q *cabinFever) openLocker(p *game.Player, objectID int) bool {
	locker, ok := cabinLockers[objectID]
	if !ok || !q.lockerStage(p) {
		return false
	}
	cabinAnimate(p, 536)
	cabinSound(p, 58)
	q.showOwnedLoc(p, locker.open, locker.loc, locker.faceOpen)
	return true
}

func (q *cabinFever) searchLocker(p *game.Player, objectID int) bool {
	for _, locker := range cabinLockers {
		if locker.open != objectID {
			continue
		}
		if !q.lockerStage(p) {
			return false
		}
		if s := p81SenderOf(p); s != nil {
			s.SendInterfaceScriptWithArgs(2524, game.ClientScriptInt(12433572), game.ClientScriptInt(125))
			s.SendInterface(locker.iface)
		}
		p.SetInterfaceId(locker.iface)
		return true
	}
	return false
}

func (q *cabinFever) closeLocker(p *game.Player, objectID int) bool {
	for _, locker := range cabinLockers {
		if locker.open == objectID {
			q.hideOwnedLoc(p, locker.loc)
			return true
		}
	}
	return false
}

func cabinTake(p *game.Player, itemID, amount int, message string) bool {
	stacks := itemID == cabinItemTacks && p81Has(p, cabinItemTacks, 1)
	slots := amount
	if stacks {
		slots = 0
	} else if itemID == cabinItemTacks || itemID == cabinItemSwampPaste {
		slots = 1
	}
	if p81FreeSlots(p) < slots {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, itemID, amount)
	p.SendMessage(message)
	return true
}

func cabinEnough(p *game.Player, itemID, have, limit int, name string) bool {
	if p.Inventory().GetAmount(itemID)+have < limit {
		return false
	}
	p.SendMessage("You already have enough " + name + ".")
	return true
}

func (q *cabinFever) holesNeeding(p *game.Player, below int) int {
	count := 0
	for _, id := range []int{cabinVBHole1, cabinVBHole2, cabinVBHole3} {
		if q.vb(p, id) < below {
			count++
		}
	}
	return count
}

func cabinButton(group, child int) int { return group<<16 | child }

func (q *cabinFever) repairLockerButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.Player.GetInterfaceId() != cabinRepairIface || !q.lockerStage(event.Player) {
		return false
	}
	p := event.Player
	switch event.ButtonID {
	case cabinButton(cabinRepairIface, 8):
		if !cabinEnough(p, cabinItemRope, p.Inventory().GetAmount(cabinItemRopeAlt), 4, "Rope") {
			cabinTake(p, cabinItemRope, 1, "You take a coil of rope.")
		}
	case cabinButton(cabinRepairIface, 9):
		if !cabinEnough(p, cabinItemHammer, 0, 1, "Hammers") {
			cabinTake(p, cabinItemHammer, 1, "You take a hammer.")
		}
	case cabinButton(cabinRepairIface, 10):
		limit := q.holesNeeding(p, 1) * 10
		if limit < 1 {
			limit = 1
		}
		if !cabinEnough(p, cabinItemTacks, 0, limit, "Tacks") {
			cabinTake(p, cabinItemTacks, 10, "You take a handful of tacks.")
		}
	case cabinButton(cabinRepairIface, 11):
		if p.Inventory().GetAmount(cabinItemPlank)+p.Inventory().GetAmount(cabinItemPlankAlt) >= 6 {
			p.SendMessage("You already have enough Repair Planks.")
		} else {
			cabinTake(p, cabinItemPlankAlt, 2, "You take a set of repair planks.")
		}
	case cabinButton(cabinRepairIface, 12):
		limit := q.holesNeeding(p, 2)
		if limit < 1 {
			limit = 1
		}
		if !cabinEnough(p, cabinItemSwampPaste, 0, limit, "Swamp Paste") {
			cabinTake(p, cabinItemSwampPaste, 1, "You take a load of swamp paste.")
		}
	default:
		return false
	}
	return true
}

func (q *cabinFever) cannonBroken(p *game.Player) bool {
	state := q.vb(p, cabinVBCannon)
	return state == cabinCannonExploded || state == cabinCannonStripped
}

func (q *cabinFever) gunLockerButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.Player.GetInterfaceId() != cabinGunIface || !q.lockerStage(event.Player) {
		return false
	}
	p, stage := event.Player, q.stageOf(event.Player)
	firing := stage == cabinStageFire || stage == cabinStageSink
	refuse := func(what string) { p.SendMessage("You do not need " + what + " right now.") }
	switch event.ButtonID {
	case cabinButton(cabinGunIface, 8):
		if stage < cabinStageFix || !q.cannonBroken(p) {
			refuse("a cannon barrel")
		} else {
			cabinTake(p, cabinItemCannonBarrel, 1, "You take a cannon barrel.")
		}
	case cabinButton(cabinGunIface, 9):
		if stage == cabinStageFix {
			refuse("any fuse")
		} else {
			cabinTake(p, cabinItemFuse, 1, "You take some fuse.")
		}
	case cabinButton(cabinGunIface, 10):
		if !firing {
			refuse("a ramrod")
		} else {
			cabinTake(p, cabinItemRamrod, 1, "You take a Ramrod.")
		}
	case cabinButton(cabinGunIface, 11):
		if stage != cabinStageSink {
			refuse("a cannon ball")
		} else {
			cabinTake(p, cabinItemCannonBall, 1, "You take a cannon ball.")
		}
	case cabinButton(cabinGunIface, 12):
		if stage != cabinStageFire {
			refuse("a canister round")
		} else {
			cabinTake(p, cabinItemCanisterAlt, 1, "You take a canister round.")
		}
	default:
		return false
	}
	return true
}

func (q *cabinFever) takePowder(p *game.Player) {
	stage := q.stageOf(p)
	if stage < cabinStageCannon || stage >= cabinStageComplete {
		return
	}
	if !p81Has(p, cabinItemGunpowder, 1) {
		p81Give(p, cabinItemGunpowder, 1)
		p.SendMessage("You take some gunpowder")
		cabinAnimate(p, 832)
		cabinSound(p, 2581)
	}
}

// ---- enemy cannon fuse ----

func (q *cabinFever) attachFuse(p *game.Player) bool {
	if q.stageOf(p) != cabinStageCannon || q.vb(p, cabinVBEnemyCannon) != 0 {
		return false
	}
	if q.vb(p, cabinVBFuse1) == 1 && q.vb(p, cabinVBFuse2) == 1 {
		return false
	}
	if !p81Has(p, cabinItemFuse, 1) {
		return false
	}
	p81Delete(p, cabinItemFuse, 1)
	q.setVB(p, cabinVBGunpowder, 2)
	p.SendMessage("You attach the fuse to the barrel.")
	cabinAnimate(p, 832)
	cabinSound(p, 1423)
	q.setVB(p, cabinVBFuse1, 1)
	q.setVB(p, cabinVBFuse2, 1)
	return true
}

func (q *cabinFever) blowUpEnemyCannon(p *game.Player) bool {
	if q.stageOf(p) != cabinStageCannon || q.vb(p, cabinVBEnemyCannon) != 0 ||
		q.vb(p, cabinVBGunpowder) != 2 {
		return false
	}
	q.setVB(p, cabinVBFuse1, 0)
	q.setVB(p, cabinVBFuse2, 0)
	q.setVB(p, cabinVBGunpowder, 1)
	p.SendMessage("...and destroy the barrel and the cannon.")
	q.setVB(p, cabinVBEnemyCannon, 1)
	q.syncQuestVarp(p)
	return true
}

func (q *cabinFever) lightFuse(p *game.Player, itemID int) bool {
	if q.stageOf(p) != cabinStageCannon {
		return false
	}
	if q.vb(p, cabinVBFuse1) != 1 || q.vb(p, cabinVBFuse2) != 1 {
		return false
	}
	if !cabinTinderboxes[itemID] && !cabinBullseyes[itemID] {
		return false
	}
	if cabinBullseyes[itemID] {
		q.play(p, "dealing-with-the-cannon-using-fuse-on-the-barrel-attempting-to-light-the-fuse-using-a-bullseye-lantern")
		return true
	}
	cabinAnimate(p, 827)
	cabinSound(p, 1435)
	p.SendMessage("You light the fuse...")
	cabinSound(p, 2598)
	cabinSound(p, 1487)
	return q.blowUpEnemyCannon(p)
}

// ---- plunder ----

func (q *cabinFever) lootPlunder(p *game.Player, source cabinPlunderSource) bool {
	if q.stageOf(p) != cabinStagePlunder {
		return false
	}
	if q.vb(p, source.varbit) == 1 {
		q.plunderOutcome[p] = "recently"
		q.play(p, source.variant)
		return false
	}
	if p81FreeSlots(p) < source.amount {
		p.SendMessage("You do not have enough free inventory space for that.")
		return false
	}
	q.setVB(p, source.varbit, 1)
	gens := q.refillGen[p]
	if gens == nil {
		gens = map[int]int{}
		q.refillGen[p] = gens
	}
	gens[source.varbit]++
	generation := gens[source.varbit]
	q.later(p, source.refill, func() {
		if q.refillGen[p][source.varbit] == generation && q.vb(p, source.varbit) == 1 {
			q.setVB(p, source.varbit, 0)
		}
	})
	p81Give(p, cabinItemPlunder, source.amount)
	q.plunderOutcome[p] = "found"
	q.play(p, source.variant)
	return true
}

func (q *cabinFever) storePlunder(p *game.Player) bool {
	if q.stageOf(p) != cabinStagePlunder {
		return false
	}
	carried := p.Inventory().GetAmount(cabinItemPlunder)
	stored := q.vb(p, cabinVBPlunder)
	if stored >= 10 {
		q.play(p, "time-to-plunder-counting-the-plunder-in-the-storage-attempting-to-plunder-more-after-filling-up-the-storage")
		return false
	}
	if carried == 0 {
		q.play(p, "time-to-plunder-storing-the-loot-in-the-storage")
		return false
	}
	amount := carried
	if space := 10 - stored; amount > space {
		amount = space
	}
	p81Delete(p, cabinItemPlunder, amount)
	q.setVB(p, cabinVBPlunder, stored+amount)
	q.syncQuestVarp(p)
	if carried > amount {
		p.SendMessage("You deposit as much plunder as you can.")
	} else if amount == 1 {
		p.SendMessage("You deposit 1 load of plunder in the chest.")
	} else {
		p.SendMessage("You deposit " + itoa(amount) + " loads of plunder in the chest.")
	}
	return true
}

func (q *cabinFever) countPlunder(p *game.Player) bool {
	if q.stageOf(p) < cabinStagePlunder {
		return false
	}
	switch stored := q.vb(p, cabinVBPlunder); {
	case stored >= 10:
		p.SendMessage("This chest is full of plunder.")
	case stored == 0:
		p.SendMessage("This chest is empty.")
	default:
		p.SendMessage("This chest has " + itoa(stored) + " loads of plunder inside.")
	}
	return true
}

// ---- cannon repair / load / fire ----

func (q *cabinFever) repairCannon(p *game.Player) bool {
	stage := q.stageOf(p)
	if stage < cabinStageFix || stage >= cabinStageComplete || !q.cannonBroken(p) {
		return false
	}
	if !p81Has(p, cabinItemCannonBarrel, 1) {
		p.SendMessage("You need a cannon barrel to repair this cannon.")
		return true
	}
	if q.vb(p, cabinVBCannon) == cabinCannonExploded {
		q.setVB(p, cabinVBCannon, cabinCannonStripped)
		cabinAnimate(p, 832)
		cabinSound(p, 1426)
		if p81FreeSlots(p) > 0 {
			p81Give(p, cabinItemBrokenCannon, 1)
		}
		p.SendMessage("You remove the broken cannon barrel.")
	}
	p81Delete(p, cabinItemCannonBarrel, 1)
	q.setVB(p, cabinVBCannon, cabinCannonEmpty)
	q.setVB(p, cabinVBCannonClean, 0)
	q.setVB(p, cabinVBCannonPowder, 0)
	q.setVB(p, cabinVBCannonTamp, 0)
	q.setVB(p, cabinVBCannonAmmo, 0)
	q.setVB(p, cabinVBCannonFuse, 0)
	q.play(p, "fixing-up-the-cannon-using-a-new-barrel-on-the-cannon")
	cabinAnimate(p, 832)
	cabinSound(p, 1422)
	q.syncQuestVarp(p)
	return true
}

func (q *cabinFever) emptyCannonLoad(p *game.Player, dirty *bool) {
	q.setVB(p, cabinVBCannon, cabinCannonEmpty)
	q.setVB(p, cabinVBCannonPowder, 0)
	q.setVB(p, cabinVBCannonTamp, 0)
	q.setVB(p, cabinVBCannonAmmo, 0)
	q.setVB(p, cabinVBCannonFuse, 0)
	if dirty != nil {
		q.setVB(p, cabinVBCannonClean, boolInt(*dirty))
	}
}

func cabinRangedChance(p *game.Player) float64 {
	level := p.Skills().MaxLevel(game.SkillRanged)
	chance := 0.06 + float64(level-1)*(0.94-0.06)/98
	if chance < 0.06 {
		return 0.06
	}
	if chance > 0.94 {
		return 0.94
	}
	return chance
}

func (q *cabinFever) hitPirateWithCanister(p *game.Player) bool {
	if q.rt.npcsFunc == nil {
		return false
	}
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || npc.ID < cabinPirateBase || npc.ID >= cabinPirateBase+10 ||
			!npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
			continue
		}
		loc := npc.Location()
		if loc.Z > 1 || loc.X < 1819 || loc.X > 1827 || loc.Y < 4824 || loc.Y > 4843 {
			continue
		}
		if combat := npc.GetCombat(); combat != nil {
			combat.AddDamage(&p.Mobile, cabinCanisterDmg)
			hit := game.NewHitDamage(cabinCanisterDmg, game.HitMaskRed).SetSource(&p.Mobile)
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{hit})
		}
		return true
	}
	return false
}

func (q *cabinFever) fireCannon(p *game.Player) bool {
	stage := q.stageOf(p)
	if stage != cabinStageFire && stage != cabinStageSink {
		return false
	}
	if q.vb(p, cabinVBCannon) != cabinCannonArmed {
		return false
	}
	powder, tamp := q.vb(p, cabinVBCannonPowder), q.vb(p, cabinVBCannonTamp)
	ammo, dirty := q.vb(p, cabinVBCannonAmmo), q.vb(p, cabinVBCannonClean) == 1
	noAmmo := "talking-to-bill-teach-again-before-firing-the-cannon-firing-the-cannon-firing-the-cannon-without-adding-ammunition"
	noPowder := "talking-to-bill-teach-again-before-firing-the-cannon-firing-the-cannon-firing-the-cannon-without-adding-powder-or-ammunition"
	if ammo == 0 {
		q.emptyCannonLoad(p, nil)
		if powder == 0 {
			q.play(p, noPowder)
		} else {
			q.play(p, noAmmo)
		}
		return true
	}
	if stage == cabinStageFire && ammo != cabinAmmoCanister {
		return false
	}
	if stage == cabinStageSink && ammo != cabinAmmoBall {
		return false
	}
	if powder == 0 {
		q.emptyCannonLoad(p, nil)
		q.play(p, noPowder)
		return true
	}
	if dirty || tamp == 0 {
		clean := false
		q.emptyCannonLoad(p, &clean)
		q.setVB(p, cabinVBCannon, cabinCannonExploded)
		if combat := p.GetCombat(); combat != nil {
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(5, game.HitMaskRed)})
		}
		q.play(p, "talking-to-bill-teach-again-before-firing-the-cannon-using-the-cannon-in-the-correct-order-blowing-up-the-cannon")
		return true
	}
	hit := q.rand() < cabinRangedChance(p)
	canister := ammo == cabinAmmoCanister
	if canister {
		p.SendMessage("You fire the cannon at the crew!")
	} else {
		p.SendMessage("You shoot the cannon ball at the enemy ship!")
	}
	dirtyAfter := true
	q.emptyCannonLoad(p, &dirtyAfter)
	cabinAnimate(p, 832)
	cabinSound(p, 1424)
	if hit {
		q.fireOutcome[p] = "hit"
	} else {
		q.fireOutcome[p] = "miss"
	}
	if canister {
		if !hit {
			p.SendMessage("You missed!")
			p.SendMessage("Try waiting for there to be pirates in front of the cannon next time you fire!")
			return true
		}
		if q.stageOf(p) == cabinStageFire {
			p.SetAttribute(cabinCrewHitsAttr, q.crewHits(p)+1)
		}
		q.syncQuestVarp(p)
		p.SendMessage("You hit them!")
		cabinSound(p, 1425)
		q.hitPirateWithCanister(p)
		return true
	}
	if !hit {
		p.SendMessage("You fail to damage the hull.")
		return true
	}
	holes := q.vb(p, cabinVBHullHoles) + 1
	q.setVB(p, cabinVBHullHoles, holes)
	if holes >= 3 {
		q.playEnd(p)
		return true
	}
	if holes == 1 {
		p.SendMessage("You put a hole in the hull!")
	} else {
		p.SendMessage("You put another hole in the hull!")
	}
	return true
}

func (q *cabinFever) handleCannonClick(p *game.Player, option string) bool {
	stage := q.stageOf(p)
	if stage < cabinStageCannon || stage >= cabinStageComplete {
		return false
	}
	switch option {
	case "repair":
		return q.repairCannon(p)
	case "inspect":
		if stage < cabinStageFire {
			return false
		}
		q.play(p, "talking-to-bill-teach-again-before-firing-the-cannon-using-the-cannon-in-the-correct-order-inspecting-the-cannon")
		return true
	case "empty-out":
		if stage != cabinStageFire && stage != cabinStageSink {
			return false
		}
		q.emptyCannonLoad(p, nil)
		q.play(p, "talking-to-bill-teach-again-before-firing-the-cannon-using-the-cannon-in-the-correct-order-cleaning-the-cannon")
		return true
	case "fire!":
		if stage != cabinStageFire && stage != cabinStageSink {
			return false
		}
		return q.fireCannon(p)
	}
	return false
}

func (q *cabinFever) useOnCannon(p *game.Player, itemID int) bool {
	stage := q.stageOf(p)
	if stage < cabinStageCannon || stage >= cabinStageComplete {
		return false
	}
	if itemID == cabinItemCannonBarrel {
		return q.repairCannon(p)
	}
	if !p81Has(p, itemID, 1) || q.vb(p, cabinVBCannon) != cabinCannonEmpty {
		return false
	}
	firing := stage == cabinStageFire || stage == cabinStageSink
	switch itemID {
	case cabinItemGunpowder:
		if !firing || q.vb(p, cabinVBCannonPowder) == 1 {
			return false
		}
		p81Delete(p, cabinItemGunpowder, 1)
		q.setVB(p, cabinVBCannonPowder, 1)
		p.SendMessage("You pour the powder into the cannon.")
		cabinAnimate(p, 832)
		cabinSound(p, 1430)
	case cabinItemRamrod:
		if !firing {
			return false
		}
		cleans := q.vb(p, cabinVBCannonClean) == 1
		tamps := q.vb(p, cabinVBCannonPowder) == 1 && q.vb(p, cabinVBCannonTamp) == 0
		if !cleans && !tamps {
			return false
		}
		if cleans {
			q.setVB(p, cabinVBCannonClean, 0)
		} else {
			q.setVB(p, cabinVBCannonTamp, 1)
		}
		p.SendMessage("You shove the Ramrod into the cannon barrel.")
		cabinAnimate(p, 3136)
		cabinSound(p, 1431)
	case cabinItemCanister, cabinItemCanisterAlt, cabinItemCannonBall:
		canister := itemID != cabinItemCannonBall
		if (canister && stage != cabinStageFire) || (!canister && stage != cabinStageSink) ||
			q.vb(p, cabinVBCannonAmmo) != 0 {
			return false
		}
		p81Delete(p, itemID, 1)
		if canister {
			q.setVB(p, cabinVBCannonAmmo, cabinAmmoCanister)
			p.SendMessage("You roll the canister round into the cannon.")
			cabinAnimate(p, 3133)
			cabinSound(p, 1432)
		} else {
			q.setVB(p, cabinVBCannonAmmo, cabinAmmoBall)
			p.SendMessage("You roll the cannonball into the cannon.")
			cabinAnimate(p, 3134)
			cabinSound(p, 1429)
		}
		cabinAnimate(p, 3135)
	case cabinItemSteelBall:
		if !firing {
			return false
		}
		p.SendMessage("This cannonball is far too big.")
	case cabinItemFuse:
		if !firing {
			return false
		}
		p81Delete(p, cabinItemFuse, 1)
		q.setVB(p, cabinVBCannon, cabinCannonArmed)
		p.SendMessage("You ready the cannon for firing.")
	default:
		return false
	}
	return true
}

// ---- hull holes ----

func (q *cabinFever) syncHoleCounters(p *game.Player) {
	patched, proofed := 0, 0
	for _, id := range []int{cabinVBHole1, cabinVBHole2, cabinVBHole3} {
		if q.vb(p, id) >= 1 {
			patched++
		}
		if q.vb(p, id) >= 2 {
			proofed++
		}
	}
	q.setVB(p, cabinVBHolesPatched, patched)
	q.setVB(p, cabinVBHolesProofed, proofed)
}

func (q *cabinFever) plankHole(p *game.Player, objectID int) bool {
	holeVB, ok := cabinHoleByObject[objectID]
	if !ok {
		return false
	}
	switch stage := q.stageOf(p); {
	case stage == cabinStageCannon:
		q.play(p, "dealing-with-the-cannon-trying-to-fill-the-ship-hull-before-taking-out-the-cannon")
		return true
	case stage != cabinStageLeaks:
		return false
	}
	if q.vb(p, holeVB) != 0 {
		p.SendMessage("This hole has already been planked.")
		return true
	}
	if !p81Has(p, cabinItemHammer, 1) {
		q.play(p, "sort-out-the-leaks-returning-to-battle-after-dealing-with-the-cannon-trying-to-repair-a-hole-without-a-hammer")
		return true
	}
	if p.Inventory().GetAmount(cabinItemPlank)+p.Inventory().GetAmount(cabinItemPlankAlt) < 2 {
		q.play(p, "sort-out-the-leaks-returning-to-battle-after-dealing-with-the-cannon-trying-to-patch-a-hole-without-planks")
		return true
	}
	if !p81Has(p, cabinItemTacks, 10) {
		q.play(p, "sort-out-the-leaks-returning-to-battle-after-dealing-with-the-cannon-trying-to-patch-a-hole-without-tacks")
		return true
	}
	remaining := 2
	for _, plankID := range []int{cabinItemPlank, cabinItemPlankAlt} {
		take := remaining
		if have := p.Inventory().GetAmount(plankID); take > have {
			take = have
		}
		if take > 0 {
			p81Delete(p, plankID, take)
			remaining -= take
		}
	}
	p81Delete(p, cabinItemTacks, 10)
	q.setVB(p, holeVB, 1)
	q.syncHoleCounters(p)
	q.play(p, "sort-out-the-leaks-planking-up-a-hole")
	cabinAnimate(p, 3137)
	cabinSound(p, 1427)
	return true
}

func (q *cabinFever) waterproofHole(p *game.Player, objectID int) bool {
	holeVB, ok := cabinHoleByObject[objectID]
	if !ok {
		return false
	}
	switch stage := q.stageOf(p); {
	case stage == cabinStageCannon:
		q.play(p, "dealing-with-the-cannon-trying-to-fill-the-ship-hull-before-taking-out-the-cannon")
		return true
	case stage != cabinStageLeaks:
		return false
	}
	switch q.vb(p, holeVB) {
	case 0:
		p.SendMessage("You need to nail planks over the hole first.")
		return true
	case 1:
	default:
		p.SendMessage("This hole has already been waterproofed.")
		return true
	}
	if !p81Has(p, cabinItemSwampPaste, 1) {
		q.play(p, "sort-out-the-leaks-planking-up-a-hole-trying-to-waterproof-a-hole-without-swamp-paste")
		return true
	}
	p81Delete(p, cabinItemSwampPaste, 1)
	q.setVB(p, holeVB, 2)
	q.syncHoleCounters(p)
	q.play(p, "sort-out-the-leaks-patching-up-a-hole")
	cabinAnimate(p, 832)
	cabinSound(p, 1433)
	if q.holesFixed(p) {
		q.syncQuestVarp(p)
	}
	return true
}

// ---- rope swing ----

func (q *cabinFever) swingToOtherShip(p *game.Player, itemID int) bool {
	stage := q.stageOf(p)
	if stage < cabinStageCannon || stage >= cabinStageComplete {
		return false
	}
	if itemID != cabinItemRope && itemID != cabinItemRopeAlt {
		return false
	}
	if !p81Has(p, itemID, 1) || p.Location().Z < 2 {
		return false
	}
	over := p.Location().X < 1819
	falls := p.Skills().MaxLevel(game.SkillAgility) < 42 || q.rand() < 1.0/3.0
	p81Delete(p, itemID, 1)
	cabinAnimate(p, 3132)
	cabinSound(p, 1439)
	p.SendMessage("You attach a rope to the sails.")
	if over {
		q.setVB(p, cabinVBSwingOver, 1)
		q.showOwnedLoc(p, cabinObjSwingRope, game.Location{X: 1817, Y: 4830, Z: 1}, 0)
		defer q.hideOwnedLoc(p, game.Location{X: 1817, Y: 4830, Z: 1})
		defer q.setVB(p, cabinVBSwingOver, 0)
		p81Move(p, game.Location{X: 1822, Y: 4830, Z: 1})
	} else {
		q.setVB(p, cabinVBSwingBack, 1)
		q.showOwnedLoc(p, cabinObjSwingRope, game.Location{X: 1819, Y: 4835, Z: 1}, 2)
		defer q.hideOwnedLoc(p, game.Location{X: 1819, Y: 4835, Z: 1})
		defer q.setVB(p, cabinVBSwingBack, 0)
		p81Move(p, game.Location{X: 1817, Y: 4835, Z: 1})
	}
	if falls {
		q.play(p, "dealing-with-the-cannon-using-a-rope-swing-falling-on-a-rope-swing")
		cabinAnimate(p, 3131)
		cabinSound(p, 1421)
		cabinSound(p, 2496)
		p.SetRunEnergy(0)
	} else {
		q.play(p, "dealing-with-the-cannon-using-a-rope-swing")
		cabinAnimate(p, 3130)
		cabinSound(p, 1438)
	}
	return true
}

func (q *cabinFever) handleGroundPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	var itemID int
	switch {
	case event.GroundItemID == cabinItemRopeAlt &&
		event.Location == (game.Location{X: 1822, Y: 4827, Z: 1}):
		itemID = cabinItemRope
	case event.GroundItemID == cabinItemTinderAlt &&
		event.Location == (game.Location{X: 1814, Y: 4825, Z: 0}):
		itemID = cabinItemTinderbox
	default:
		return
	}
	event.Handled = true
	if p81FreeSlots(event.Player) < 1 {
		event.Player.SendMessage("You do not have enough free inventory space to take that.")
		return
	}
	p81Give(event.Player, itemID, 1)
}

// ---- object / item interactions ----

func (q *cabinFever) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	switch {
	case cabinHoleByObject[objectID] != 0:
		if itemID != cabinItemPlank && itemID != cabinItemPlankAlt &&
			itemID != cabinItemSwampPaste {
			return
		}
		if !p81Has(p, itemID, 1) {
			return
		}
		event.Handled = true
		if itemID == cabinItemSwampPaste {
			q.waterproofHole(p, objectID)
		} else {
			q.plankHole(p, objectID)
		}
	case cabinSailObjects[objectID]:
		if q.swingToOtherShip(p, itemID) {
			event.Handled = true
		}
	case objectID == cabinObjPowderBarrel:
		if itemID == cabinItemFuse {
			if q.attachFuse(p) {
				event.Handled = true
			}
		} else if cabinTinderboxes[itemID] || cabinBullseyes[itemID] {
			event.Handled = true
			q.play(p, "dealing-with-the-cannon-using-fuse-on-the-barrel-attempting-to-light-the-barrel-instead-of-the-fuse")
		}
	case objectID == cabinObjFuse1 || objectID == cabinObjFuse2:
		if q.lightFuse(p, itemID) {
			event.Handled = true
		}
	case objectID == cabinObjCannon:
		if q.useOnCannon(p, itemID) {
			event.Handled = true
		}
	case objectID == cabinObjPlunderStore && itemID == cabinItemPlunder:
		if q.storePlunder(p) {
			event.Handled = true
		}
	}
}

func (q *cabinFever) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	option := p81OptionOf(event)
	switch {
	case cabinHoleByObject[objectID] != 0:
		handled := false
		if option == "fill" {
			handled = q.plankHole(p, objectID)
		} else if option == "waterproof" {
			handled = q.waterproofHole(p, objectID)
		}
		event.Handled = handled
	case objectID == cabinObjCannon:
		event.Handled = true
		q.handleCannonClick(p, option)
	case objectID == cabinObjPlunderStore:
		if option == "store-plunder" {
			event.Handled = q.storePlunder(p)
		} else if option == "count-plunder" {
			event.Handled = q.countPlunder(p)
		}
	case objectID == cabinObjPowder || objectID == cabinObjPowderBarrel:
		if option != "take-powder" {
			return
		}
		if stage := q.stageOf(p); stage < cabinStageCannon || stage >= cabinStageComplete {
			return
		}
		event.Handled = true
		q.takePowder(p)
	case cabinLockers[objectID].open != 0:
		if option == "open" {
			event.Handled = q.openLocker(p, objectID)
		}
	case objectID == cabinObjRepairOpen || objectID == cabinObjGunOpen:
		if option == "search" {
			event.Handled = q.searchLocker(p, objectID)
		} else if option == "close" {
			event.Handled = q.closeLocker(p, objectID)
		}
	case cabinPlunderSources[objectID].amount != 0:
		if option != "loot" && option != "plunder" && option != "ransack" {
			return
		}
		stage := q.stageOf(p)
		if stage >= cabinStageCannon && stage < cabinStagePlunder &&
			objectID != cabinObjEnemyCrate {
			event.Handled = true
			q.play(p, "dealing-with-the-cannon-trying-to-plunder-the-chest-or-ransack-the-barrel-before-dealing-with-the-cannon")
			return
		}
		if stage != cabinStagePlunder {
			return
		}
		q.lootPlunder(p, cabinPlunderSources[objectID])
		event.Handled = true
	case objectID == cabinObjNetUp:
		if option != "climb" {
			return
		}
		event.Handled = true
		cabinAnimate(p, 828)
		p.SendMessage("You climb up the net.")
		if p.Location().X < 1819 {
			p81Move(p, cabinWestYardarm)
		} else {
			p81Move(p, cabinEastYardarm)
		}
	case objectID == cabinObjNetDown:
		if option != "climb-down" {
			return
		}
		event.Handled = true
		if p.Location().X < 1819 {
			p81Move(p, cabinWestNet)
		} else {
			p81Move(p, cabinEastNet)
		}
	}
}

// ---- journal / rewards / login ----

func (q *cabinFever) buildJournal(_ *game.Player, _ *Quest, stage int, _ *Row) []string {
	objectives := make([]string, 0, len(cabinObjectives))
	for i, objective := range cabinObjectives {
		text := "Objective " + itoa(i+1) + ": " + objective.text
		if stage >= objective.at {
			text = "<str>" + text + "</str>"
		}
		objectives = append(objectives, text)
	}
	if stage >= cabinStageComplete {
		return append(objectives, "",
			"<str>Bill Teach recruited me to help sail the Adventurous to</str>",
			"<str>Mos Le'Harmless, past the pirate captain who wanted to</str>",
			"<str>sink her. I destroyed the enemy cannon, patched the</str>",
			"<str>hull, plundered their hold and sank their ship.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
	if stage < cabinStageStarted {
		return append(objectives, "",
			"I can start this quest by talking to <col=800000>Bill Teach</col>",
			"in <col=800000>The Green Ghost</col> in Port Phasmatys.")
	}
	lines := append(objectives, "",
		"<str>Bill Teach recruited me to help sail the Adventurous to</str>",
		"<str>Mos Le'Harmless, past the pirate captain who wanted to</str>",
		"<str>sink her.</str>", "")
	switch stage {
	case cabinStageStarted:
		lines = append(lines,
			"I should board <col=800000>The Adventurous</col> and speak to",
			"<col=800000>Bill Teach</col> to set sail.")
	case cabinStageSailing:
		lines = append(lines, "We are setting sail for Mos Le'Harmless.")
	case cabinStageCannon:
		lines = append(lines,
			"I must take out the enemy cannon: take a rope from the",
			"repair locker and a fuse from the gun locker, swing over",
			"and blow up the barrel of gunpowder beside their cannon.")
	case cabinStageLeaks:
		lines = append(lines,
			"The Adventurous is taking on water. I need planks, tacks,",
			"a hammer and swamp paste from the repair locker to patch",
			"the three holes in the hull.")
	case cabinStagePlunder:
		lines = append(lines,
			"I must steal ten loads of plunder from the enemy ship and",
			"store it in the plunder storage in the Adventurous' hold.")
	case cabinStageFix:
		lines = append(lines, "Our cannon needs a new barrel from the gun locker.")
	case cabinStageFire:
		lines = append(lines,
			"I must load the cannon (powder, ramrod, canister, fuse)",
			"and fire it at the enemy crew.")
	case cabinStageSink:
		lines = append(lines,
			"I must put three holes in the enemy ship's hull with",
			"cannonballs to sink her.")
	}
	return lines
}

func (q *cabinFever) removeSupplies(p *game.Player) {
	for _, itemID := range []int{
		cabinItemFuse, cabinItemGunpowder, cabinItemRamrod, cabinItemCanister,
		cabinItemCanisterAlt, cabinItemCannonBall, cabinItemCannonBarrel,
		cabinItemBrokenCannon, cabinItemPlank, cabinItemPlankAlt, cabinItemTacks,
		cabinItemPlunder,
	} {
		if amount := p.Inventory().GetAmount(itemID); amount > 0 {
			p81Delete(p, itemID, amount)
		}
	}
}

func (q *cabinFever) grantRewards(p *game.Player, _ *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillCrafting, 7000)
		p.Skills().AddExperiences(game.SkillSmithing, 7000)
		p.Skills().AddExperiences(game.SkillAgility, 7000)
	}
	q.removeSupplies(p)
	q.giveBook(p)
	for _, id := range []int{
		cabinVBCannonClean, cabinVBHullHoles, cabinVBHole1, cabinVBHole2, cabinVBHole3,
		cabinVBPlunder, cabinVBGunpowder, cabinVBHolesPatched, cabinVBHolesProofed,
		cabinVBEnemyCannon,
	} {
		q.setVB(p, id, 0)
	}
	q.clearOwnedLocs(p)
}

func (q *cabinFever) restore(p *game.Player) {
	if q.stageOf(p) == 0 {
		q.resetState(p)
	} else {
		for _, id := range cabinVarbits {
			pogSendVarbit(p, id, q.vb(p, id))
		}
		if !q.hasFlag(p, cabinFlagClean) {
			if stage := q.stageOf(p); stage >= cabinStageCannon && stage < cabinStageComplete {
				q.setVB(p, cabinVBCannonClean, 1-q.vb(p, cabinVBCannonClean))
			}
			q.setFlag(p, cabinFlagClean)
		}
		if dummy := p.Inventory().GetAmount(cabinItemCanister); dummy > 0 {
			p81Delete(p, cabinItemCanister, dummy)
			p81Give(p, cabinItemCanisterAlt, dummy)
		}
		if q.stageOf(p) == cabinStageSink && q.vb(p, cabinVBHullHoles) >= 3 &&
			!q.endPlaying[p] {
			q.finishQuest(p)
		}
		q.syncQuestVarp(p)
	}
	p.SetAttribute(cabinSwingLandAttr, nil)
	q.setVB(p, cabinVBSwingOver, 0)
	q.setVB(p, cabinVBSwingBack, 0)
	q.setVB(p, cabinVBCrate, 0)
	q.setVB(p, cabinVBChest, 0)
	q.setVB(p, cabinVBBarrel, 0)
}

func registerCabinFever(rt *runtime, api *plugins.Api) *cabinFever {
	q := &cabinFever{
		rt: rt, api: api, scenes: NewQuestScenes(api, SceneOptions{}),
		rand:           rand.Float64,
		plunderOutcome: map[*game.Player]string{},
		fireOutcome:    map[*game.Player]string{},
		refillGen:      map[*game.Player]map[int]int{},
		ownedLocs:      map[*game.Player]map[string]*game.GameObject{},
		endPlaying:     map[*game.Player]bool{},
	}
	api.PersistAttribute(cabinFlagsAttr, 0)
	api.PersistAttribute(cabinCrewHitsAttr, 0)
	api.PersistAttribute(cabinSwingLandAttr)
	for _, id := range cabinVarbits {
		api.PersistAttribute(cabinVBAttr(id), 0)
	}
	rewards := []XPReward{
		{SkillID: game.SkillCrafting, Amount: 7000, Label: "Crafting"},
		{SkillID: game.SkillSmithing, Amount: 7000, Label: "Smithing"},
		{SkillID: game.SkillAgility, Amount: 7000, Label: "Agility"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "cabin_fever", Name: cabinPage,
		VarpID: cabinVarp, HasVarp: true,
		VarpValue:       q.wireStage,
		StartedValue:    intPtr(cabinStageStarted),
		CompletionValue: intPtr(cabinStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		ScrollItemID:    intPtr(cabinItemBook),
		RewardItemLabel: "Book o' Piracy",
		OtherRewards: []string{
			"Access to Mos Le'Harmless",
			"Access to the Trouble Brewing minigame",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantRewards,
	})
	api.OnNpcInteraction("Bill Teach", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToBill, "Return-Home": q.billReturnHome,
	})
	api.OnNpcInteraction("Pirate", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToPirate,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionChosen)
	api.OnCustomEvent("ladders:climb", q.handleGangplank)
	api.OnItemActionNamed("Book o' Piracy", map[string]plugins.ItemActionHandler{
		"Read": q.readBook,
	}, nil)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnGroundItemPickup(q.handleGroundPickup)
	api.OnObjectInteractionNamed("Gangplank", map[string]plugins.ObjectInteractionHandler{
		"Cross": q.crossGangplank,
	})
	for _, name := range []string{"Repair Locker", "Gun Locker"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Open":   func(e *plugins.ObjectInteractionEvent) bool { q.handleObject(e); return e.Handled },
			"Search": func(e *plugins.ObjectInteractionEvent) bool { q.handleObject(e); return e.Handled },
			"Close":  func(e *plugins.ObjectInteractionEvent) bool { q.handleObject(e); return e.Handled },
		})
	}
	repairButtons := []int{}
	gunButtons := []int{}
	for _, child := range []int{8, 9, 10, 11, 12} {
		repairButtons = append(repairButtons, cabinButton(cabinRepairIface, child))
		gunButtons = append(gunButtons, cabinButton(cabinGunIface, child))
	}
	api.OnInterfaceActionButton(repairButtons, q.repairLockerButton)
	api.OnInterfaceActionButton(gunButtons, q.gunLockerButton)
	api.OnObjectInteraction(q.handleObject)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			if q.quest.IsComplete(event.Player) {
				q.removeSupplies(event.Player)
			}
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.clearOwnedLocs(event.Player)
			delete(q.endPlaying, event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.restore(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		event, ok := payload.(*game.QuestStageChangedEvent)
		if ok && event != nil && event.Player != nil &&
			event.Key == "cabin_fever" && event.Stage == 0 {
			q.resetState(event.Player)
		}
	})
	return q
}
