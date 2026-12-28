package quests

import (
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/crafting"
	"osrs-go-server/internal/content/enchantjewellery"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// A Taste of Hope (members), Myreque #4, ported from
// TasteOfHope.Quest.js (1,981 lines).
//
// Garth's tale at Ver Sinhaza sends the player spying on
// Ranis and Vanstrom, into Serafina's house for the blood
// potion puzzle, through the abomination trap in the north
// hideout, to the making of the Ivandis flail, and finally
// to the Ranis Drakan fight. Words come from the "A Taste
// of Hope" transcript page.
//
// Stages (varp 1736, sent as the native myq4 varbit 6396
// through the wire map below): 1 started, 5 Safalaan
// briefed, 10 mercenaries spoken to, 20 Harpert paid, 26
// spied, 30 reported, 35 Flaygian, 45 house directed, 75 at
// Serafina's house, 91 notes delivered, 95 trap, 100
// abomination, 110 abandoned hideout, 115 new base, 120
// notes received, 125 notes read, 130 flail, 135 sent to
// Ranis, 145 speech, 150 fight, 155 Ranis dead, 160 speech
// done, 165 finishing, 166 complete.
//
// Rewards: 1 Quest point, the Ivandis flail, Drakan's
// medallion and a Tome of Experience (3 chapters of 2,500
// XP in a skill over level 35).
//
// Gaps (upstream's, carried): the hideouts are not
// instanced (the entry warning teleports a "No" back out;
// the abomination and Ranis are owner-only NPCs at the
// canonical tiles); the roof route is click-to-teleport
// between vent/roof/jump tiles and the steam does not
// damage; Ranis keeps his combat form, is invulnerable
// while his vyrewatch live, and the enrage is gated only
// by the final pair dying; only the four summoned
// vyrewatch and Ranis are gated behind the flail/rod (no
// vampyre immunity in the combat core for city vyrewatch);
// the epilogue cutscene and Ranis' blood bombs are flavour
// only. Go-side: the hit gate runs on OnCombatHitDamage
// (one hitsplat at a time, as the other boss gates do).

const (
	tohPage = "A Taste of Hope"

	tohVarp           = 1736
	tohVarbitStage    = 6396
	tohVarbitBook     = 6397
	tohVarbitRod      = 6398
	tohVarbitTome     = 6399
	tohStageStarted   = 1
	tohStageSafalaan  = 5
	tohStageMercs     = 10
	tohStageHarpert   = 20
	tohStageSpied     = 26
	tohStageReported  = 30
	tohStageFlaygian  = 35
	tohStageHouseDir  = 45
	tohStageAtHouse   = 75
	tohStageNotes     = 91
	tohStageTrap      = 95
	tohStageAbom      = 100
	tohStageAbandoned = 110
	tohStageNewBase   = 115
	tohStageNotesRecv = 120
	tohStageNotesRead = 125
	tohStageFlail     = 130
	tohStageSent      = 135
	tohStageSpeech    = 145
	tohStageFight     = 150
	tohStageRanisDead = 155
	tohStageSpeechEnd = 160
	tohStageFinishing = 165
	tohStageComplete  = 166

	tohAttrBits     = "quest.taste_of_hope.bits"
	tohAttrTome     = "quest.taste_of_hope.tome"
	tohAttrAbomHP   = "quest.taste_of_hope.abomination.hp"
	tohAttrRanisHP  = "quest.taste_of_hope.ranis.hp"
	tohAttrRanisPh  = "quest.taste_of_hope.ranis.phase"
	tohBitHerb      = 1 << 0
	tohBitMeat      = 1 << 1
	tohBitVial      = 1 << 2
	tohBitPestle    = 1 << 3
	tohBitDiary     = 1 << 4
	tohBitHouseMet  = 1 << 5
	tohBitPotionChk = 1 << 6
	tohBitDoorOpen  = 1 << 7
	tohBitBloodVial = 1 << 8
	tohBitNotesTake = 1 << 9
	tohBitNotesGive = 1 << 10
	tohBitNotesRecv = 1 << 11
	tohBitNotesRead = 1 << 12
	tohBitAskedRod  = 1 << 13
	tohBitRodClaim  = 1 << 14
	tohBitFlailMade = 1 << 15
	tohBitSickle    = 1 << 16
	tohBitChain     = 1 << 17

	// NPCs.
	tohSafalaanHouseNPC = 8311
	tohSafalaanBaseNPC  = 8312
	tohVertidaNPC       = 8220
	tohRanisHumanNPC    = 8241
	tohGuardNPC         = 8251
	tohPropNPC          = 8211
	tohHarpertNPC       = 15834
	tohVanesculaNPC     = 8249

	// Items.
	tohCoinsItem        = 995
	tohVialItem         = 229
	tohVialWaterItem    = 227
	tohPestleItem       = 233
	tohTabletItem       = 8017
	tohSickleBItem      = 2963
	tohRodItem          = 7639 // Rod of Ivandis (10)
	tohHerbItem         = 22402
	tohMeatItem         = 22403
	tohCrushedMeatItem  = 22404
	tohVialBloodItem    = 22405
	tohUnfinBloodItem   = 22406
	tohBloodPotionItem  = 22407
	tohUnfinPotionItem  = 22408
	tohPotionItem       = 22409
	tohOldNotesItem     = 22410
	tohOldDiaryItem     = 22411
	tohFlaygianNoteItem = 22413
	tohChainItem        = 22414
	tohTomeItem         = 22415
	tohEmeraldSickle    = 22433
	tohEnchSickleItem   = 22435
	tohFlailItem        = 22398
	tohMedallionItem    = 22400

	// Objects.
	tohSpyWindowObj   = 32548
	tohRubbleObj      = 32549
	tohRubbleMultiObj = 32650
	tohVentObj        = 32551
	tohRoofJumpObj    = 32553
	tohRoofUpObj      = 32554
	tohRoofDownObj    = 32555
	tohFountainObj    = 32557
	tohFountainMulti  = 32651
	tohBedObj         = 32559
	tohStairsDownObj  = 32560
	tohStairsUpObj    = 32561
	tohDoorObj        = 32562
	tohHerbBarrelObj  = 32564
	tohMeatCrateObj   = 32567
	tohVialCrateObj   = 32566
	tohPestleCrateObj = 32568
	tohChestClosedObj = 32572
	tohChestOpenObj   = 32573
	tohSickleCrateObj = 32575
	tohChainCrateObj  = 32576
	tohFlailPrice     = 20000
	tohHarpertPrice   = 1000
	tohTomeChapters   = 3
	tohTomeXP         = 2500
	tohTomeMinLevel   = 35
)

var (
	tohGarthIDs       = map[int]bool{8206: true, 8207: true, 15833: true}
	tohHarpertIDs     = map[int]bool{8212: true, 15834: true}
	tohMercenaryIDs   = map[int]bool{8213: true, 8214: true, 8215: true, 8308: true, 8309: true, 8310: true}
	tohSafalaanIDs    = map[int]bool{3775: true, 8216: true, 8217: true, 8218: true, 8219: true, 15893: true, 15894: true, 15895: true, 15896: true, 15897: true, 15898: true, 8311: true, 8312: true, 6160: true}
	tohVertidaIDs     = map[int]bool{3773: true, 8220: true, 8221: true, 8222: true, 8223: true, 8313: true}
	tohFlaygianIDs    = map[int]bool{8224: true, 8225: true}
	tohKaelIDs        = map[int]bool{8230: true, 8231: true, 8232: true, 8233: true, 8317: true, 8318: true, 8319: true}
	tohVeliafIDs      = map[int]bool{989: true, 5048: true, 15879: true, 15885: true}
	tohRanisFightIDs  = map[int]bool{8244: true, 8245: true, 8246: true, 8247: true, 8248: true}
	tohVyreFightIDs   = map[int]bool{8256: true, 8257: true, 8258: true, 8259: true}
	tohAbominationIDs = map[int]bool{8260: true, 8261: true, 8262: true}
	tohPestleIDs      = map[int]bool{233: true, 234: true, 15247: true}
	tohEmptyCrates    = map[int]bool{32565: true, 32569: true, 32570: true, 32571: true}

	tohWallTopTile    = game.Location{X: 3642, Y: 3207, Z: 1}
	tohHouseLanding   = game.Location{X: 3593, Y: 9670, Z: 0}
	tohHouseTile      = game.Location{X: 3594, Y: 9674, Z: 0}
	tohNewBaseTile    = game.Location{X: 3600, Y: 9615, Z: 0}
	tohVertidaTile    = game.Location{X: 3599, Y: 9611, Z: 0}
	tohKaelTile       = game.Location{X: 3594, Y: 9613, Z: 0}
	tohAbomTile       = game.Location{X: 3627, Y: 9645, Z: 0}
	tohRanisTile      = game.Location{X: 3649, Y: 3227, Z: 0}
	tohRanisPlayer    = game.Location{X: 3649, Y: 3234, Z: 0}
	tohHideoutSurface = game.Location{X: 3639, Y: 3251, Z: 0}

	// Internal stage -> native myq4 wire value.
	tohWireStages = map[int]int{
		0: 0, tohStageStarted: 15, tohStageSafalaan: 20,
		tohStageMercs: 30, tohStageHarpert: 40, tohStageSpied: 45,
		tohStageReported: 55, tohStageFlaygian: 65,
		tohStageHouseDir: 75, tohStageNotes: 90, tohStageTrap: 95,
		tohStageAbom: 100, tohStageAbandoned: 110,
		tohStageNewBase: 115, tohStageNotesRecv: 120,
		tohStageNotesRead: 125, tohStageFlail: 130,
		tohStageSent: 135, tohStageSpeech: 140, tohStageFight: 140,
		tohStageRanisDead: 145, tohStageSpeechEnd: 150,
		tohStageFinishing: 160, tohStageComplete: 165,
	}
)

type tohFight struct {
	ranis *game.NPC
	phase int
	vyre  map[*game.NPC]bool
}

type tasteOfHope struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu            sync.Mutex
	spawned       map[*game.Player]map[string]*game.NPC
	fights        map[*game.Player]*tohFight
	warningPend   map[*game.Player]bool
	flailPend     map[*game.Player]bool
	lastImmuneMsg map[*game.Player]int64
}

func (t *tasteOfHope) stage(p *game.Player) int { return t.quest.GetStage(p) }

func (t *tasteOfHope) bits(p *game.Player) int { return p81Attr(p, tohAttrBits) }

func (t *tasteOfHope) hasBit(p *game.Player, bit int) bool {
	return t.bits(p)&bit != 0
}

func (t *tasteOfHope) setBit(p *game.Player, bit int) {
	if !t.hasBit(p, bit) {
		p.SetAttribute(tohAttrBits, t.bits(p)|bit)
	}
}

func tohRodIDs() []int {
	return []int{7639, 7640, 7641, 7642, 7643, 7644, 7645, 7646, 7647, 7648}
}

func (t *tasteOfHope) hasRod(p *game.Player) bool {
	for _, id := range tohRodIDs() {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (t *tasteOfHope) deleteRod(p *game.Player) {
	for _, id := range tohRodIDs() {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			return
		}
	}
}

func tohWearing(p *game.Player, itemID int) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.WeaponSlot).ID() == itemID
}

func (t *tasteOfHope) wearingFlailOrRod(p *game.Player) bool {
	if tohWearing(p, tohFlailItem) {
		return true
	}
	if p == nil || p.Equipment() == nil {
		return false
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
	for _, id := range tohRodIDs() {
		if weapon == id {
			return true
		}
	}
	return false
}

func (t *tasteOfHope) hasFlail(p *game.Player) bool {
	return t.hasBit(p, tohBitFlailMade) || p81Has(p, tohFlailItem, 1) ||
		tohWearing(p, tohFlailItem)
}

func (t *tasteOfHope) needsVeliafRod(p *game.Player) bool {
	stage := t.stage(p)
	return stage >= tohStageNotesRecv && stage < tohStageSent &&
		t.hasBit(p, tohBitAskedRod) && !t.hasRod(p) &&
		!t.hasBit(p, tohBitRodClaim)
}

// give is upstream give(): a full backpack refuses.
func tohGive(p *game.Player, itemID int) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (t *tasteOfHope) advance(p *game.Player, stage int) {
	if t.stage(p) >= stage {
		return
	}
	t.quest.SetStage(p, stage)
	t.applyStageSpawns(p)
}

func (t *tasteOfHope) deferLater(p *game.Player, action func()) {
	if t.rt.taskManager() == nil {
		action()
		return
	}
	t.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			action()
		}
	})
}

func (t *tasteOfHope) play(p *game.Player, npcID int, variant string) bool {
	return t.rt.startTranscript(p, npcID, tohPage, variant, nil)
}

func (t *tasteOfHope) healToFull(p *game.Player) {
	skills := p.Skills()
	skills.SetCurrentLevels(game.SkillHitpoints, skills.MaxLevel(game.SkillHitpoints))
	skills.SetCurrentLevels(game.SkillPrayer, skills.MaxLevel(game.SkillPrayer))
	p.SetRunEnergy(100)
}

func (t *tasteOfHope) syncTome(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	chapters := p81Attr(p, tohAttrTome)
	if chapters > tohTomeChapters {
		chapters = tohTomeChapters
	}
	sender.SendVarbit(tohVarbitTome, chapters)
	book, rod := 0, 0
	if t.hasBit(p, tohBitDiary) {
		book = 1
	}
	if t.hasBit(p, tohBitRodClaim) {
		rod = 1
	}
	sender.SendVarbit(tohVarbitBook, book)
	sender.SendVarbit(tohVarbitRod, rod)
}

func (t *tasteOfHope) wireStage(stage int, p *game.Player) int {
	if stage == tohStageAtHouse && p != nil {
		switch {
		case t.hasBit(p, tohBitNotesGive):
			return 90
		case t.hasBit(p, tohBitNotesTake) || t.hasBit(p, tohBitDoorOpen):
			return 85
		case t.hasBit(p, tohBitPotionChk):
			return 82
		case t.hasBit(p, tohBitHouseMet):
			return 80
		}
		return 75
	}
	if wire, ok := tohWireStages[stage]; ok {
		return wire
	}
	return stage
}

func (t *tasteOfHope) syncWire(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(tohVarbitStage, t.wireStage(t.stage(p), p))
	}
}

func (t *tasteOfHope) requirementsMet(p *game.Player) bool {
	if !k132aQuestComplete(t.rt, p, "darkness_of_hallowvale") {
		return false
	}
	skills := p.Skills()
	return skills.MaxLevel(game.SkillCrafting) >= 48 &&
		skills.MaxLevel(game.SkillAgility) >= 45 &&
		skills.MaxLevel(game.SkillAttack) >= 40 &&
		skills.MaxLevel(game.SkillHerblore) >= 40 &&
		skills.MaxLevel(game.SkillSlayer) >= 38
}

// ---- spawns ----

func (t *tasteOfHope) spawnKey(p *game.Player, key string, npcID int, tile game.Location) *game.NPC {
	if p == nil || p.IsPlayerBot() {
		return nil
	}
	t.mu.Lock()
	byKey := t.spawned[p]
	if byKey == nil {
		byKey = map[string]*game.NPC{}
		t.spawned[p] = byKey
	}
	existing := byKey[key]
	t.mu.Unlock()
	if existing != nil {
		if existing.ID == npcID && existing.Location() == tile {
			return existing
		}
		t.api.RemoveNpc(existing)
		t.mu.Lock()
		delete(byKey, key)
		t.mu.Unlock()
	}
	npc := p81SpawnOwner(t.api, npcID, tile, p)
	if npc != nil {
		t.mu.Lock()
		byKey[key] = npc
		t.mu.Unlock()
	}
	return npc
}

func (t *tasteOfHope) despawnKey(p *game.Player, key string) {
	t.mu.Lock()
	npc := t.spawned[p][key]
	if npc != nil {
		delete(t.spawned[p], key)
	}
	t.mu.Unlock()
	if npc != nil {
		t.api.RemoveNpc(npc)
	}
}

func (t *tasteOfHope) despawnAll(p *game.Player) {
	t.mu.Lock()
	byKey := t.spawned[p]
	delete(t.spawned, p)
	t.mu.Unlock()
	for _, npc := range byKey {
		t.api.RemoveNpc(npc)
	}
}

func (t *tasteOfHope) forgetSpawn(p *game.Player, npc *game.NPC) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, tracked := range t.spawned[p] {
		if tracked == npc {
			delete(t.spawned[p], key)
			return
		}
	}
}

func (t *tasteOfHope) applyStageSpawns(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := t.stage(p)
	if stage >= tohStageAbandoned && stage < tohStageComplete {
		t.spawnKey(p, "safalaan_base", 8216, tohNewBaseTile)
	} else {
		t.despawnKey(p, "safalaan_base")
	}
	if stage >= tohStageAbandoned {
		t.spawnKey(p, "vertida_base", tohVertidaNPC, tohVertidaTile)
	} else {
		t.despawnKey(p, "vertida_base")
	}
	if (stage >= tohStageAbandoned && stage < tohStageSent) ||
		stage >= tohStageComplete {
		t.spawnKey(p, "kael_base", 8230, tohKaelTile)
	} else {
		t.despawnKey(p, "kael_base")
	}
	if stage == tohStageAbom {
		t.ensureAbomination(p)
	} else {
		t.despawnKey(p, "abomination")
	}
	if stage == tohStageFight || stage == tohStageRanisDead {
		t.ensureRanisFight(p)
	} else {
		t.clearRanisFight(p)
	}
}

// ---- journal / reward ----

func (t *tasteOfHope) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= tohStageComplete:
		return []string{
			"<str>I spied on Ranis Drakan and Vanstrom Klause at Ver Sinhaza, and</str>",
			"<str>found the trap they set for the Myreque. I survived the</str>",
			"<str>abomination and helped make the Ivandis flail.</str>",
			"",
			"<str>I killed Ranis Drakan at Ver Sinhaza and gave the people of</str>",
			"<str>Meiyerditch a taste of hope. The Myreque prevail.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage <= 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Garth</col> outside the",
			"Theatre of Blood in <col=800000>Ver Sinhaza</col>.",
			"",
			"I need to have completed <col=800000>Darkness of Hallowvale</col>.",
		}
	case stage < tohStageSpied:
		lines := []string{"<str>Safalaan asked me to investigate Ver Sinhaza.</str>"}
		switch {
		case stage < tohStageMercs:
			lines = append(lines, "I should talk to the <col=800000>mercenaries</col> near the theatre.")
		case stage < tohStageHarpert:
			lines = append(lines, "I should climb the rubble by the bank - Harpert can distract the guard.")
		default:
			lines = append(lines, "I should climb the rubble and spy on Ranis and Vanstrom.")
		}
		return lines
	case stage < tohStageReported:
		return []string{"I saw Ranis and Vanstrom with Lady Verzik. I should report to <col=800000>Safalaan</col>."}
	case stage < tohStageFlaygian:
		return []string{"Safalaan wants to know what <col=800000>Flaygian</col> has found in the haemalchemy book."}
	case stage < tohStageHouseDir:
		return []string{"Flaygian thinks Serafina found a weapon against the vampyres. I should tell Safalaan."}
	case stage < tohStageAtHouse:
		return []string{
			"Safalaan says Serafina once lived in sector four of Meiyerditch,",
			"south of the broken fountain. I should meet him there.",
		}
	case stage < tohStageNotes:
		lines := []string{"At Serafina's house, Safalaan and I found a locked door."}
		switch {
		case p81Has(p, tohOldNotesItem, 1):
			lines = append(lines, "I have some <col=800000>old notes</col> from the chest; I should show them to Safalaan.")
		case t.hasBit(p, tohBitPotionChk):
			lines = append(lines, "A potion of blood may open the door.")
		default:
			lines = append(lines, "I should search the crates and make a potion for the door.")
		}
		return lines
	case stage < tohStageAbom:
		return []string{"Safalaan and I were tricked - the notes were bait. I should return to the hideout."}
	case stage < tohStageAbandoned:
		return []string{"An abomination attacked the hideout! I must kill it."}
	case stage < tohStageNotesRecv:
		return []string{"The hideout is lost. I should speak to <col=800000>Safalaan</col> in the old base under Old Man Ral's house."}
	case stage < tohStageFlail:
		return []string{
			"I am making the <col=800000>Ivandis flail</col> from Flaygian's notes:",
			"a rod of Ivandis, an enchanted emerald sickle and a chain.",
		}
	case stage < tohStageSent:
		return []string{"I made the <col=800000>Ivandis flail</col>. I should tell Safalaan."}
	case stage < tohStageSpeechEnd:
		return []string{"Ranis Drakan is at Ver Sinhaza. I should meet <col=800000>Kael</col> there and strike."}
	case stage < tohStageFinishing:
		return []string{"Ranis Drakan is dead. I should return to Safalaan in the old base."}
	}
	return []string{"I should speak to <col=800000>Safalaan</col> to finish the quest."}
}

func (t *tasteOfHope) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !p81Has(p, tohTomeItem, 1) {
		giveReward(p, tohTomeItem, 1)
	}
	if !p81Has(p, tohMedallionItem, 1) {
		giveReward(p, tohMedallionItem, 1)
	}
	t.applyStageSpawns(p)
}

// ---- variant selection ----

func tohNear(loc, tile game.Location, radius int) bool {
	dx, dy := loc.X-tile.X, loc.Y-tile.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dy > dx {
		dx = dy
	}
	return dx <= radius
}

func (t *tasteOfHope) safalaanHouseVariant(p *game.Player) string {
	switch {
	case t.hasBit(p, tohBitNotesGive):
		return "the-myth-of-serafina-talking-to-safalaan-after-obtaining-the-old-notes-talking-to-safalaan-after-giving-him-the-old-notes"
	case p81Has(p, tohOldNotesItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-after-obtaining-the-old-notes"
	case !t.hasBit(p, tohBitHouseMet):
		t.setBit(p, tohBitHouseMet)
		t.syncWire(p)
		return "the-myth-of-serafina-talking-to-safalaan"
	case t.hasBit(p, tohBitDoorOpen):
		return "the-myth-of-serafina-talking-to-safalaan-again-if-the-blood-potion-has-been-made-and-was-used-on-the-door"
	case p81Has(p, tohBloodPotionItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-if-the-blood-potion-has-been-made-but-not-used-on-the-door"
	case p81Has(p, tohUnfinBloodItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-if-the-blood-potion-has-been-partially-made"
	case p81Has(p, tohVialBloodItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-getting-the-vial-of-blood"
	case t.hasBit(p, tohBitBloodVial):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-losing-the-vial-of-blood"
	case t.hasBit(p, tohBitPotionChk):
		if p81Has(p, tohVialItem, 1) {
			return "the-myth-of-serafina-talking-to-safalaan-again-after-using-the-potion-on-the-door"
		}
		return "the-myth-of-serafina-talking-to-safalaan-again-if-the-player-did-not-have-an-empty-vial"
	case p81Has(p, tohPotionItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-making-the-potion-but-before-checking-the-door"
	case p81Has(p, tohUnfinPotionItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-making-the-unfinished-potion-but-before-checking-the-door"
	case p81Has(p, tohMeatItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-finding-the-mysterious-meat-but-before-checking-the-door"
	case p81Has(p, tohHerbItem, 1):
		return "the-myth-of-serafina-talking-to-safalaan-again-after-finding-the-mysterious-herb-but-before-checking-the-door"
	}
	return "the-myth-of-serafina-talking-to-safalaan-again-before-finding-any-ingredients-or-checking-the-door"
}

func (t *tasteOfHope) safalaanNorthVariant(p *game.Player, stage int) string {
	switch {
	case stage >= tohStageStarted && stage < tohStageSafalaan:
		t.quest.SetStage(p, tohStageSafalaan)
		return "starting-out-talking-to-safalaan"
	case stage >= tohStageSafalaan && stage < tohStageSpied:
		return "starting-out-talking-to-safalaan-talking-to-safalaan-again"
	case stage >= tohStageSpied && stage < tohStageReported:
		t.quest.SetStage(p, tohStageReported)
		return "vampyric-espionage-reporting-back-to-safalaan"
	case stage >= tohStageFlaygian && stage < tohStageHouseDir:
		t.quest.SetStage(p, tohStageHouseDir)
		return "vampyric-espionage-talking-to-safalaan"
	case stage >= tohStageHouseDir && stage < tohStageNotes:
		return "vampyric-espionage-talking-to-safalaan-talking-to-safalaan-again"
	case stage >= tohStageNotes && stage < tohStageAbom:
		t.quest.SetStage(p, tohStageTrap)
		return "it-s-a-trap-talking-to-safalaan"
	}
	return ""
}

func (t *tasteOfHope) safalaanNewBaseVariant(p *game.Player, stage int) string {
	switch {
	case stage >= tohStageComplete:
		return ""
	case stage >= tohStageAbandoned && stage < tohStageNewBase:
		t.quest.SetStage(p, tohStageNewBase)
		return "the-legendary-weapon-talking-to-safalaan"
	case stage >= tohStageSent && stage < tohStageRanisDead:
		return "the-legendary-weapon-talking-to-safalaan-again-2"
	case stage >= tohStageRanisDead && stage < tohStageComplete:
		t.quest.SetStage(p, tohStageFinishing)
		return "finishing-up-returning-to-safalaan"
	case stage >= tohStageFlail && t.hasFlail(p):
		t.quest.SetStage(p, tohStageSent)
		return "the-legendary-weapon-talking-to-safalaan-after-creating-the-ivandis-flail"
	}
	return "the-legendary-weapon-talking-to-safalaan-again"
}

func (t *tasteOfHope) vertidaVariant(p *game.Player, stage int, atNewBase bool) string {
	if !atNewBase {
		if stage >= tohStageNotes && stage < tohStageAbandoned {
			return "it-s-a-trap-talking-to-vertida"
		}
		return ""
	}
	switch {
	case stage >= tohStageAbandoned && stage < tohStageNewBase:
		return "the-legendary-weapon-talking-to-vertida"
	case stage >= tohStageNewBase && stage < tohStageNotesRecv &&
		!p81Has(p, tohFlaygianNoteItem, 1):
		return "the-legendary-weapon-talking-to-vertida-after-talking-to-safalaan"
	case stage >= tohStageSent && stage < tohStageRanisDead:
		return "the-legendary-weapon-talking-to-vertida-2"
	case stage >= tohStageRanisDead:
		return "finishing-up-talking-to-vertida"
	case t.hasBit(p, tohBitNotesRead) || p81Has(p, tohFlaygianNoteItem, 1):
		if t.hasFlail(p) {
			return "the-legendary-weapon-talking-to-vertida-after-talking-to-safalaan-after-creating-the-ivandis-flail"
		}
		return "the-legendary-weapon-talking-to-vertida-after-talking-to-safalaan-after-reading-flaygian-s-notes"
	}
	return ""
}

func tohKaelVariant(stage int) string {
	switch {
	case stage >= tohStageAbandoned && stage < tohStageFlail:
		return "the-legendary-weapon-talking-to-kael"
	case stage >= tohStageFlail && stage < tohStageSent:
		return "the-legendary-weapon-talking-to-kael-after-talking-to-safalaan"
	case stage >= tohStageSent && stage < tohStageRanisDead:
		return "the-taste-of-hope-talking-to-kael"
	case stage >= tohStageRanisDead && stage < tohStageComplete:
		return "finishing-up"
	case stage >= tohStageComplete:
		return "finishing-up-talking-to-kael"
	}
	return ""
}

func (t *tasteOfHope) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := t.stage(p)
	var variant string
	switch {
	case tohGarthIDs[npcID]:
		if stage == 0 {
			variant = "starting-out-talking-to-garth"
		}
	case tohMercenaryIDs[npcID]:
		switch {
		case stage >= tohStageSafalaan && stage < tohStageMercs:
			t.quest.SetStage(p, tohStageMercs)
			variant = "vampyric-espionage-talking-to-the-mercenaries"
		case stage >= tohStageMercs && stage < tohStageSpied:
			variant = "vampyric-espionage-talking-to-the-mercenaries-talking-to-the-mercenaries-again"
		}
	case tohHarpertIDs[npcID]:
		switch {
		case stage >= tohStageMercs && stage < tohStageHarpert:
			variant = "vampyric-espionage-talking-to-harpert"
		case stage >= tohStageHarpert && stage < tohStageSpied:
			variant = "vampyric-espionage-talking-to-harpert-talking-to-harper-after-giving-him-1-000-coins"
		}
	case tohSafalaanIDs[npcID]:
		switch {
		case ctx.NPC != nil && tohNear(ctx.NPC.Location(), tohHouseTile, 6):
			variant = t.safalaanHouseVariant(p)
		case (ctx.NPC != nil && tohNear(ctx.NPC.Location(), tohNewBaseTile, 6)) ||
			npcID == tohSafalaanBaseNPC:
			variant = t.safalaanNewBaseVariant(p, stage)
		default:
			variant = t.safalaanNorthVariant(p, stage)
		}
	case tohVertidaIDs[npcID]:
		atNewBase := stage >= tohStageAbandoned ||
			(ctx.NPC != nil && tohNear(ctx.NPC.Location(), tohVertidaTile, 6))
		variant = t.vertidaVariant(p, stage, atNewBase)
	case tohFlaygianIDs[npcID]:
		switch {
		case stage >= tohStageReported && stage < tohStageFlaygian:
			t.quest.SetStage(p, tohStageFlaygian)
			variant = "vampyric-espionage-talking-to-flaygian"
		case stage >= tohStageFlaygian && stage < tohStageAbom:
			variant = "vampyric-espionage-talking-to-flaygian-again"
		}
	case tohKaelIDs[npcID]:
		variant = tohKaelVariant(stage)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(tohPage, variant)
}

// ---- prose conditions ----

func (t *tasteOfHope) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if len(event.Pages) > 0 {
		ours := false
		for _, page := range event.Pages {
			if page.Page == tohPage {
				ours = true
			}
		}
		if !ours {
			return nil
		}
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "doesn't have 1000 coins"):
		return p81Answer(!p81Has(p, tohCoinsItem, tohHarpertPrice))
	case strings.Contains(value, "does not have an empty vial"):
		return p81Answer(!p81Has(p, tohVialItem, 1))
	case strings.Contains(value, "doesn't have inventory space"):
		return p81Answer(p81FreeSlots(p) < 1)
	case strings.Contains(value, "has inventory space"):
		return p81Answer(p81FreeSlots(p) >= 1)
	case strings.Contains(value, "does not have the rod of ivandis"):
		return p81Answer(!t.hasRod(p))
	case strings.Contains(value, "doesn't have the rod of ivandis"):
		return p81Answer(!t.hasRod(p) && !t.hasBit(p, tohBitRodClaim))
	case strings.Contains(value, "has the rod of ivandis"):
		return p81Answer(t.hasRod(p))
	case strings.Contains(value, "has one free inventory space"):
		return p81Answer(p81FreeSlots(p) >= 1)
	case strings.Contains(value, "has no free inventory space"):
		return p81Answer(p81FreeSlots(p) < 1)
	case strings.Contains(value, "already have one in the inventory"):
		return p81Answer(t.hasRod(p))
	case strings.Contains(value, "already claimed one from veliaf"):
		return p81Answer(t.hasBit(p, tohBitRodClaim))
	case strings.Contains(value, "inventory is full"):
		return p81Answer(p81FreeSlots(p) < 1)
	case strings.Contains(value, "has enough coins"):
		return p81Answer(p81Has(p, tohCoinsItem, tohFlailPrice))
	case strings.Contains(value, "doesn't have enough coins"):
		return p81Answer(!p81Has(p, tohCoinsItem, tohFlailPrice))
	}
	return nil
}

// ---- choices ----

func (t *tasteOfHope) flailReclaimNeeded(p *game.Player) bool {
	return t.quest.IsComplete(p) && !p81Has(p, tohFlailItem, 1) &&
		!tohWearing(p, tohFlailItem)
}

func (t *tasteOfHope) buyAnotherFlail(p *game.Player) {
	if !p81Has(p, tohCoinsItem, tohFlailPrice) {
		p.SendMessage("You need 20,000 coins to buy another flail.")
		return
	}
	if !tohGive(p, tohFlailItem) {
		return
	}
	p81Delete(p, tohCoinsItem, tohFlailPrice)
	p.SendMessage("You buy an Ivandis flail from Vertida.")
}

func (t *tasteOfHope) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Option
	t.mu.Lock()
	flailPend := t.flailPend[p]
	if flailPend {
		delete(t.flailPend, p)
	}
	warning := t.warningPend[p]
	if warning && (text == "Yes." || text == "No.") {
		delete(t.warningPend, p)
	}
	t.mu.Unlock()
	switch {
	case flailPend:
		if text == "Yes." && tohVertidaIDs[npcID] {
			t.buyAnotherFlail(p)
		}
	case warning && (text == "Yes." || text == "No."):
		if text == "No." {
			p81Move(p, tohHideoutSurface)
			p.SendMessage("You decide not to enter the hideout.")
		}
	case text == "I'm ready.":
		if !tohKaelIDs[npcID] {
			return
		}
		if stage := t.stage(p); stage < tohStageSent || stage >= tohStageFight {
			return
		}
		t.quest.SetStage(p, tohStageSpeech)
		t.deferLater(p, func() {
			p81Move(p, tohRanisPlayer)
			t.play(p, tohRanisHumanNPC, "the-taste-of-hope-ranis-speech")
		})
	case text == "I need the Rod of Ivandis.":
		if tohVertidaIDs[npcID] {
			t.setBit(p, tohBitAskedRod)
		}
	case text == "I need another flail" || text == "I need another flail.":
		if !tohVertidaIDs[npcID] {
			return
		}
		if t.stage(p) < tohStageSent && !t.quest.IsComplete(p) {
			return
		}
		t.mu.Lock()
		t.flailPend[p] = true
		t.mu.Unlock()
	case text == "Do you have another Drakan's medallion?":
		if !tohKaelIDs[npcID] || !t.quest.IsComplete(p) {
			return
		}
		if p81Has(p, tohMedallionItem, 1) {
			p.SendMessage("You already have one.")
			return
		}
		if tohGive(p, tohMedallionItem) {
			p.SendMessage("Kael hands you another Drakan's medallion.")
		}
	}
}

// Veliaf's hand-over has no action step; the nested
// condition step J8N5DP is where he gives the rod.
func (t *tasteOfHope) handleDialogueCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID != "J8N5DP" {
		return
	}
	p := event.Player
	if stage := t.stage(p); stage < tohStageNotesRecv || stage >= tohStageSent {
		return
	}
	if t.hasRod(p) || t.hasBit(p, tohBitRodClaim) {
		return
	}
	if !tohGive(p, tohRodItem) {
		return
	}
	t.setBit(p, tohBitRodClaim)
	t.syncTome(p)
	p.SendMessage("Veliaf hands you the Rod of Ivandis.")
}

func (t *tasteOfHope) answerVeliafRodNeed(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, ok := request["player"].(*game.Player); ok && p != nil {
		request["needsRod"] = t.needsVeliafRod(p)
	}
}

func (t *tasteOfHope) handleFlailReclaimRequest(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, ok := request["player"].(*game.Player); ok && p != nil {
		request["needed"] = t.flailReclaimNeeded(p)
	}
}

// ---- actions / lines ----

var tohIgnoredActions = map[string]bool{
	"xPW9OM": true, "eDw67j": true, "772aOb": true,
	"-uzoYw": true, "DBeIxc": true, "4RaLGn": true,
	"ul84ZV": true, "PRrMZY": true, "EBKOIp": true,
}

func (t *tasteOfHope) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	if tohIgnoredActions[event.StepID] {
		return
	}
	p := event.Player
	switch event.StepID {
	case "O2i4uQ":
		event.Handled = true
		if t.stage(p) != 0 {
			return
		}
		if !t.requirementsMet(p) {
			p.SendMessage("You need Darkness of Hallowvale and 48 Crafting, 45 Agility, 40 Attack, 40 Herblore and 38 Slayer to start this quest.")
			return
		}
		t.quest.SetStage(p, tohStageStarted)
		p.SendMessage("As Garth talks, you watch Vanstrom Klause and Ranis Drakan arrive at Ver Sinhaza and enter the Theatre of Blood.")
		p.SendMessage("You should tell Safalaan about this.")
	case "Sf4pJy":
		event.Handled = true
		t.healToFull(p)
		t.advance(p, tohStageSpied)
	case "lZWjHD":
		if p81Has(p, tohVialItem, 1) {
			p81Delete(p, tohVialItem, 1)
		}
		if !p81Has(p, tohVialBloodItem, 1) {
			tohGive(p, tohVialBloodItem)
		}
		t.setBit(p, tohBitBloodVial)
	case "u67nbM":
		if event.Kind != "message" {
			return
		}
		if t.stage(p) < tohStageHarpert && p81Has(p, tohCoinsItem, tohHarpertPrice) {
			p81Delete(p, tohCoinsItem, tohHarpertPrice)
			t.advance(p, tohStageHarpert)
		}
	case "3rZqGF":
		if event.Kind == "message" {
			p81Move(p, tohWallTopTile)
		}
	case "doCEET":
		t.mu.Lock()
		delete(t.warningPend, p)
		t.mu.Unlock()
	case "e8_lm1":
		if event.Kind != "message" {
			return
		}
		if !p81Has(p, tohVialBloodItem, 1) {
			tohGive(p, tohVialBloodItem)
		}
		if p81Has(p, tohVialItem, 1) {
			p81Delete(p, tohVialItem, 1)
		}
		t.setBit(p, tohBitBloodVial)
	case "1jhUsU":
		if event.Kind != "message" {
			return
		}
		if !t.hasBit(p, tohBitNotesTake) && !p81Has(p, tohOldNotesItem, 1) {
			if !tohGive(p, tohOldNotesItem) {
				return
			}
			t.setBit(p, tohBitNotesTake)
			t.syncWire(p)
		}
	case "nIsw3D":
		if event.Kind != "message" {
			return
		}
		if p81Has(p, tohOldNotesItem, 1) {
			p81Delete(p, tohOldNotesItem, 1)
		}
		t.setBit(p, tohBitNotesGive)
		t.advance(p, tohStageNotes)
	case "n2DGut":
		if event.Kind != "message" {
			return
		}
		if !p81Has(p, tohFlaygianNoteItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, tohFlaygianNoteItem, 1)
			t.setBit(p, tohBitNotesRecv)
			t.advance(p, tohStageNotesRecv)
		}
	case "8he9JR":
		if event.Kind == "message" && !p81Has(p, tohMedallionItem, 1) {
			tohGive(p, tohMedallionItem)
		}
	case "GRRtbS":
		event.Handled = true
		t.quest.SetStage(p, tohStageFight)
		t.ensureRanisFight(p)
	case "4unz2S":
		event.Handled = true
		event.End = true
		p.SendMessage("Congratulations! Quest complete!")
		if !t.quest.IsComplete(p) {
			t.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (t *tasteOfHope) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	switch {
	case strings.Contains(text, "He used us as bait"):
		if !tohSafalaanIDs[npcID] {
			return
		}
		if stage := t.stage(p); stage < tohStageTrap || stage >= tohStageAbom {
			return
		}
		t.quest.SetStage(p, tohStageAbom)
		event.After = func() {
			t.deferLater(p, func() {
				t.play(p, tohVertidaNPC, "it-s-a-trap-attack-of-the-abomination")
				t.ensureAbomination(p)
			})
		}
	case strings.Contains(text, "we'll let you get off"):
		if !tohSafalaanIDs[npcID] || t.stage(p) < tohStageFinishing {
			return
		}
		event.After = func() {
			t.deferLater(p, func() {
				t.play(p, tohVanesculaNPC, "finishing-up-epilogue")
			})
		}
	case strings.Contains(text, "Myreque prevail!") && t.stage(p) == tohStageRanisDead:
		t.quest.SetStage(p, tohStageSpeechEnd)
	}
}

// ---- boss fights ----

func (t *tasteOfHope) ensureAbomination(p *game.Player) {
	if t.stage(p) != tohStageAbom {
		return
	}
	npc := t.spawnKey(p, "abomination", 8262, tohAbomTile)
	if saved := p81Attr(p, tohAttrAbomHP); npc != nil && saved > 0 &&
		npc.CurrentHitpoints() > saved {
		npc.SetHitpoints(saved)
	}
}

func (t *tasteOfHope) fightState(p *game.Player) *tohFight {
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.fights[p]
	if state == nil {
		state = &tohFight{vyre: map[*game.NPC]bool{}}
		t.fights[p] = state
	}
	return state
}

func (t *tasteOfHope) clearRanisFight(p *game.Player) {
	t.mu.Lock()
	state := t.fights[p]
	delete(t.fights, p)
	t.mu.Unlock()
	if state == nil {
		return
	}
	if state.ranis != nil {
		t.api.RemoveNpc(state.ranis)
	}
	for npc := range state.vyre {
		t.api.RemoveNpc(npc)
	}
}

func (t *tasteOfHope) spawnVyrewatchPair(p *game.Player, ids [2]int) {
	state := t.fightState(p)
	tiles := [2]game.Location{
		{X: tohRanisTile.X - 1, Y: tohRanisTile.Y, Z: 0},
		{X: tohRanisTile.X + 1, Y: tohRanisTile.Y, Z: 0},
	}
	for i, id := range ids {
		npc := t.spawnKey(p, "ranis_vyre_"+itoa(id), id, tiles[i])
		if npc != nil {
			npc.SetMultiCombat(true)
			t.mu.Lock()
			state.vyre[npc] = true
			t.mu.Unlock()
		}
	}
}

func (t *tasteOfHope) ensureRanisFight(p *game.Player) {
	if t.stage(p) != tohStageFight {
		return
	}
	state := t.fightState(p)
	if state.ranis != nil && state.ranis.IsRegistered() &&
		state.ranis.CurrentHitpoints() > 0 {
		return
	}
	t.clearRanisFight(p)
	fresh := t.fightState(p)
	fresh.phase = p81Attr(p, tohAttrRanisPh)
	fresh.ranis = t.spawnKey(p, "ranis", 8244, tohRanisTile)
	if fresh.ranis != nil {
		fresh.ranis.SetMultiCombat(true)
		if saved := p81Attr(p, tohAttrRanisHP); saved > 0 &&
			fresh.ranis.CurrentHitpoints() > saved {
			fresh.ranis.SetHitpoints(saved)
		}
	}
	switch fresh.phase {
	case 1:
		t.spawnVyrewatchPair(p, [2]int{8256, 8257})
	case 3:
		t.spawnVyrewatchPair(p, [2]int{8258, 8259})
	}
}

func (t *tasteOfHope) ranisPhase(p *game.Player, from, to int, ids [2]int, variant string) {
	state := t.fightState(p)
	if state.phase != from {
		return
	}
	state.phase = to
	p.SetAttribute(tohAttrRanisPh, to)
	t.spawnVyrewatchPair(p, ids)
	t.deferLater(p, func() { t.play(p, tohRanisHumanNPC, variant) })
}

func (t *tasteOfHope) immuneMessage(p *game.Player) {
	now := time.Now().UnixMilli()
	t.mu.Lock()
	last := t.lastImmuneMsg[p]
	if last <= now-1500 {
		t.lastImmuneMsg[p] = now
	}
	t.mu.Unlock()
	if last > now-1500 {
		return
	}
	p.SendMessage("Your weapon cannot harm the vyrewatch - only the Ivandis flail or Rod of Ivandis can.")
}

func (t *tasteOfHope) handleHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	p := event.Attacker.AsPlayer()
	if npc == nil || p == nil {
		return
	}
	damage, ok := event.Damage.(*game.HitDamage)
	if !ok || damage == nil {
		return
	}
	npcID := npc.ContentID()
	if tohAbominationIDs[npcID] {
		after := npc.CurrentHitpoints() - damage.Damage()
		if after < 0 {
			after = 0
		}
		p.SetAttribute(tohAttrAbomHP, after)
		return
	}
	isRanis, isVyre := tohRanisFightIDs[npcID], tohVyreFightIDs[npcID]
	if !isRanis && !isVyre {
		return
	}
	if isRanis && !tohWearing(p, tohFlailItem) {
		damage.SetDamage(0)
		p.SendMessage("Ranis can only be harmed by the Ivandis flail.")
		return
	}
	if isVyre && !t.wearingFlailOrRod(p) {
		damage.SetDamage(0)
		t.immuneMessage(p)
		return
	}
	if !isRanis {
		return
	}
	state := t.fightState(p)
	if state.ranis != npc {
		state.ranis = npc
	}
	if state.phase == 1 || state.phase == 3 {
		damage.SetDamage(0)
		p.SendMessage("Ranis is airborne - deal with his vyrewatch first!")
		return
	}
	maxHP := npc.Definition().Hitpoints()
	if maxHP <= 0 {
		maxHP = 400
	}
	after := npc.CurrentHitpoints() - damage.Damage()
	if after < 0 {
		after = 0
	}
	p.SetAttribute(tohAttrRanisHP, after)
	p.SetAttribute(tohAttrRanisPh, state.phase)
	switch {
	case state.phase == 0 && float64(after) <= float64(maxHP)*0.65:
		t.ranisPhase(p, 0, 1, [2]int{8256, 8257},
			"the-taste-of-hope-the-fight-with-ranis-after-reaching-65-of-his-health")
	case state.phase == 2 && float64(after) <= float64(maxHP)*0.25:
		t.ranisPhase(p, 2, 3, [2]int{8258, 8259},
			"the-taste-of-hope-the-fight-with-ranis-after-reaching-25-of-his-health")
	}
}

func (t *tasteOfHope) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, npc := event.Killer, event.NPC
	switch {
	case tohAbominationIDs[event.NpcID]:
		t.forgetSpawn(p, npc)
		if npc != nil {
			t.api.RemoveNpc(npc)
		}
		p.SetAttribute(tohAttrAbomHP, 0)
		if t.stage(p) != tohStageAbom {
			return
		}
		t.quest.SetStage(p, tohStageAbandoned)
		t.applyStageSpawns(p)
		t.deferLater(p, func() {
			t.play(p, tohVertidaNPC, "it-s-a-trap-the-abomination-s-death")
		})
	case tohVyreFightIDs[event.NpcID]:
		state := t.fightState(p)
		t.mu.Lock()
		_, tracked := state.vyre[npc]
		if tracked {
			delete(state.vyre, npc)
		}
		remaining := len(state.vyre)
		t.mu.Unlock()
		if !tracked || remaining > 0 {
			return
		}
		t.forgetSpawn(p, npc)
		switch state.phase {
		case 1:
			state.phase = 2
			p.SetAttribute(tohAttrRanisPh, 2)
			t.deferLater(p, func() {
				t.play(p, tohRanisHumanNPC,
					"the-taste-of-hope-the-fight-with-ranis-after-killing-a-vyrewatch")
			})
		case 3:
			state.phase = 4
			p.SetAttribute(tohAttrRanisPh, 4)
			t.deferLater(p, func() {
				t.play(p, tohRanisHumanNPC,
					"the-taste-of-hope-the-fight-with-ranis-after-killing-the-final-vyrewatch")
			})
		}
	case tohRanisFightIDs[event.NpcID]:
		state := t.fightState(p)
		if state.ranis != npc {
			return
		}
		t.clearRanisFight(p)
		p.SetAttribute(tohAttrRanisHP, 0)
		p.SetAttribute(tohAttrRanisPh, 0)
		if t.stage(p) != tohStageFight {
			return
		}
		t.quest.SetStage(p, tohStageRanisDead)
		t.deferLater(p, func() {
			t.play(p, tohRanisHumanNPC, "the-taste-of-hope-a-speech-of-hope")
		})
	}
}

// ---- objects ----

func tohResolvedID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		return event.Definition.ID()
	}
	return event.ObjectID
}

func (t *tasteOfHope) searchCrate(event *plugins.ObjectInteractionEvent, bit, itemID int, found, empty string, repeatable bool) {
	p := event.Player
	event.Handled = true
	if !repeatable && t.hasBit(p, bit) {
		p.SendMessage(empty)
		return
	}
	if !tohGive(p, itemID) {
		return
	}
	t.setBit(p, bit)
	p.SendMessage(found)
}

func (t *tasteOfHope) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID := event.Player, event.ObjectID
	resolved := tohResolvedID(event)
	switch {
	case objectID == tohSpyWindowObj:
		event.Handled = true
		if t.stage(p) < tohStageMercs {
			p.SendMessage("You can't see much through the dusty glass.")
			return
		}
		t.play(p, tohRanisHumanNPC, "vampyric-espionage-spying-on-ranis-and-vanstrom")
	case resolved == tohFountainObj || objectID == tohFountainObj:
		if t.stage(p) >= tohStageAtHouse {
			event.Handled = true
			t.play(p, tohPropNPC, "the-myth-of-serafina-inspecting-the-broken-fountain")
		}
	case objectID == tohRubbleMultiObj || objectID == tohRubbleObj ||
		resolved == tohRubbleObj:
		event.Handled = true
		switch stage := t.stage(p); {
		case stage < tohStageSafalaan:
			p.SendMessage("You have no reason to climb up there.")
		case stage < tohStageHarpert:
			t.play(p, tohGuardNPC, "vampyric-espionage-attempting-to-climb-up-the-rubble-near-the-bank")
		case stage >= tohStageHouseDir:
			p.SendMessage("There is nothing up there for you now.")
		default:
			t.play(p, tohHarpertNPC, "vampyric-espionage-attempting-to-climb-up-the-rubble-near-the-bank-after-paying-harpert")
		}
	case objectID == tohVentObj && event.ClickType == 1:
		event.Handled = true
		loc := p.Location()
		if loc.Z < 3 {
			loc.Z++
		}
		p81Move(p, loc)
	case objectID == tohRoofJumpObj && event.ClickType == 1:
		event.Handled = true
		loc := p.Location()
		if loc.Z > 0 {
			loc.Z--
		}
		p81Move(p, loc)
	case objectID == tohRoofUpObj && event.ClickType == 1:
		event.Handled = true
		loc := p.Location()
		if loc.Z < 3 {
			loc.Z++
		}
		p81Move(p, loc)
	case objectID == tohRoofDownObj && event.ClickType == 1:
		event.Handled = true
		loc := p.Location()
		if loc.Z > 0 {
			loc.Z--
		}
		p81Move(p, loc)
	case objectID == tohDoorObj:
		event.Handled = true
		if t.hasBit(p, tohBitDoorOpen) {
			y := 9682
			if p.Location().Y >= 9680 {
				y = 9678
			}
			p81Move(p, game.Location{X: 3596, Y: y, Z: 0})
			return
		}
		p.SendMessage("The door is locked firm. There is some writing carved into it, but it is hard to read.")
	case objectID == tohHerbBarrelObj:
		t.searchCrate(event, tohBitHerb, tohHerbItem,
			"You search the barrel and find a mysterious herb.",
			"The barrel holds nothing but dust.", true)
	case objectID == tohMeatCrateObj:
		t.searchCrate(event, tohBitMeat, tohMeatItem,
			"You search the crate and find some mysterious meat.",
			"The crate is empty.", true)
	case objectID == tohVialCrateObj:
		t.searchCrate(event, tohBitVial, tohVialItem,
			"You find an empty vial.", "The crate is empty.", true)
	case objectID == tohPestleCrateObj:
		t.searchCrate(event, tohBitPestle, tohPestleItem,
			"You find a pestle and mortar.", "The crate is empty.", true)
	case tohEmptyCrates[objectID]:
		event.Handled = true
		p.SendMessage("There is nothing useful in there.")
	case objectID == tohChestClosedObj:
		event.Handled = true
		switch {
		case t.hasBit(p, tohBitNotesTake):
			p.SendMessage("The chest is empty.")
		case !t.hasBit(p, tohBitDoorOpen):
			p.SendMessage("The chest is behind the locked door.")
		default:
			t.play(p, tohPropNPC, "the-myth-of-serafina-searching-the-chest")
		}
	case objectID == tohChestOpenObj:
		event.Handled = true
		p.SendMessage("The chest is empty.")
	case objectID == tohBedObj:
		event.Handled = true
		if t.hasBit(p, tohBitDiary) {
			p.SendMessage("There is nothing else in the bed.")
			return
		}
		if !tohGive(p, tohOldDiaryItem) {
			return
		}
		t.setBit(p, tohBitDiary)
		t.syncTome(p)
		p.SendMessage("You find an old diary tucked under the mattress.")
	case objectID == tohSickleCrateObj:
		t.searchCrate(event, tohBitSickle, tohSickleBItem,
			"You find a silver sickle (b).", "The crate is empty.", false)
	case objectID == tohChainCrateObj:
		t.searchCrate(event, tohBitChain, tohChainItem,
			"You find a length of chain.", "The crate is empty.", false)
	}
}

func (t *tasteOfHope) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	resolved := event.ObjectID
	if definition := t.api.ObjectDefinition(event.ObjectID, p); definition != nil {
		resolved = definition.ID()
	}
	fountain := event.ObjectID == tohFountainMulti ||
		event.ObjectID == tohFountainObj || resolved == tohFountainObj
	switch {
	case fountain && event.ItemID == tohVialItem:
		event.Handled = true
		if t.stage(p) < tohStageHouseDir {
			p.SendMessage("The fountain is bone dry.")
			return
		}
		inv := p.Inventory()
		if inv.ItemAt(event.ItemSlot).ID() == tohVialItem {
			inv.SetItem(event.ItemSlot, game.NewItem(tohVialWaterItem, 1))
		} else {
			p81Delete(p, tohVialItem, 1)
			p81Give(p, tohVialWaterItem, 1)
		}
		p.SendMessage("You fill the vial with water from the fountain.")
	case event.ObjectID == tohDoorObj && event.ItemID == tohPotionItem:
		event.Handled = true
		p81Delete(p, tohPotionItem, 1)
		t.setBit(p, tohBitPotionChk)
		t.syncWire(p)
		p.SendMessage("You pour the potion over the door. The liquid sinks into the wood.")
		p.SendMessage("Faint writing appears: \"Blood is the price of victory.\"")
	case event.ObjectID == tohDoorObj && event.ItemID == tohBloodPotionItem:
		event.Handled = true
		p81Delete(p, tohBloodPotionItem, 1)
		t.setBit(p, tohBitPotionChk)
		t.setBit(p, tohBitDoorOpen)
		t.syncWire(p)
		p.SendMessage("You pour the blood potion over the door. It swings open.")
	}
}

// ---- item combining / reading ----

func (t *tasteOfHope) allowEmeraldSickle(payload any) {
	request, ok := payload.(*crafting.GemSickleAllowedRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.Product == tohEmeraldSickle &&
		t.stage(request.Player) >= tohStageStarted {
		request.Allowed = true
	}
}

func (t *tasteOfHope) provideSickleEnchantRecipe(payload any) {
	request, ok := payload.(*enchantjewellery.EnchantRecipeRequest)
	if !ok || request == nil || request.Player == nil ||
		request.ItemID != tohEmeraldSickle ||
		request.SpellName != "Lvl-2 Enchant" {
		return
	}
	if t.stage(request.Player) < tohStageNotesRead {
		request.Declined = true
		request.Message = "You have no reason to enchant this yet."
		return
	}
	request.ResultID = tohEnchSickleItem
	request.Message = "As you cast Lvl-2 Enchant, the sickle vibrates and glows."
}

func (t *tasteOfHope) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	hasPestle := false
	for id := range tohPestleIDs {
		if pair[id] {
			hasPestle = true
		}
	}
	combine := func(a, b, product int, message string) {
		event.Handled = true
		p81Delete(p, a, 1)
		p81Delete(p, b, 1)
		p81Give(p, product, 1)
		p.SendMessage(message)
	}
	switch {
	case pair[tohMeatItem] && hasPestle:
		event.Handled = true
		if p81Has(p, tohCrushedMeatItem, 1) {
			return
		}
		p81Delete(p, tohMeatItem, 1)
		p81Give(p, tohCrushedMeatItem, 1)
		p.SendMessage("You grind the mysterious meat into a paste with the pestle and mortar.")
	case pair[tohHerbItem] && pair[tohVialWaterItem]:
		combine(tohHerbItem, tohVialWaterItem, tohUnfinPotionItem,
			"You mix the mysterious herb into the vial of water.")
	case pair[tohHerbItem] && pair[tohVialBloodItem]:
		combine(tohHerbItem, tohVialBloodItem, tohUnfinBloodItem,
			"You mix the mysterious herb into the vial of blood.")
	case pair[tohCrushedMeatItem] && pair[tohUnfinPotionItem]:
		combine(tohCrushedMeatItem, tohUnfinPotionItem, tohPotionItem,
			"You add the crushed meat to the unfinished potion.")
	case pair[tohCrushedMeatItem] && pair[tohUnfinBloodItem]:
		combine(tohCrushedMeatItem, tohUnfinBloodItem, tohBloodPotionItem,
			"You add the crushed meat to the unfinished blood potion.")
	case pair[tohEmeraldSickle] && pair[tohTabletItem]:
		event.Handled = true
		if t.stage(p) < tohStageNotesRead {
			p.SendMessage("You have no reason to enchant this yet.")
			return
		}
		combine(tohTabletItem, tohEmeraldSickle, tohEnchSickleItem,
			"You enchant the emerald sickle with the tablet.")
	case pair[tohChainItem] && (pair[tohEnchSickleItem] || t.pairHasRod(pair)):
		event.Handled = true
		if !p81Has(p, tohEnchSickleItem, 1) || !p81Has(p, tohChainItem, 1) ||
			!t.hasRod(p) {
			p.SendMessage("You need the chain, an enchanted emerald sickle (b) and the Rod of Ivandis.")
			return
		}
		p81Delete(p, tohChainItem, 1)
		p81Delete(p, tohEnchSickleItem, 1)
		t.deleteRod(p)
		p81Give(p, tohFlailItem, 1)
		t.setBit(p, tohBitFlailMade)
		t.advance(p, tohStageFlail)
		p.SendMessage("You join the enchanted sickle to the rod with the chain.")
		p.SendMessage("You have created the Ivandis flail.")
	}
}

func (t *tasteOfHope) pairHasRod(pair map[int]bool) bool {
	for _, id := range tohRodIDs() {
		if pair[id] {
			return true
		}
	}
	return false
}

func (t *tasteOfHope) readFlaygiansNotes(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tohFlaygianNoteItem {
		return false
	}
	p := event.Player
	p.SendMessage("I have been translating the Haemalchemy book. Vampyre immunities come from two factors: mundane weapons barely scratch them, so a silver weapon is needed, and stronger vampyres dodge any predictable attack.")
	p.SendMessage("To overcome that, a weapon must strike unpredictably: a flail. Three parts: a shaft, a head and a chain. The Rod of Ivandis will make a good shaft, a reinforced silver sickle - an emerald enchantment - the head, and any sturdy chain will join them.")
	if !t.hasBit(p, tohBitNotesRead) {
		t.setBit(p, tohBitNotesRead)
		t.advance(p, tohStageNotesRead)
	}
	return true
}

func (t *tasteOfHope) readOldNotes(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tohOldNotesItem {
		return false
	}
	event.Player.SendMessage("The notes are a rambling mess. You can make neither head nor tail of them.")
	return true
}

func (t *tasteOfHope) readOldDiary(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tohOldDiaryItem {
		return false
	}
	event.Player.SendMessage("The diary belonged to Serafina. It ends with her walking into the Theatre of Blood for her brother's sake.")
	return true
}

func (t *tasteOfHope) readTome(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tohTomeItem {
		return false
	}
	p, slot := event.Player, event.Slot
	if p81Attr(p, tohAttrTome) >= tohTomeChapters {
		p.SendMessage("The tome's pages are all blank.")
		return true
	}
	t.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: tohTomeMinLevel,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			before := p.Skills().Experience(skill)
			p.Skills().AddExperienceWithMultipliers(skill, tohTomeXP, true)
			if p.Skills().Experience(skill) == before {
				return nil
			}
			chapters := p81Attr(p, tohAttrTome) + 1
			p.SetAttribute(tohAttrTome, chapters)
			t.syncTome(p)
			if chapters >= tohTomeChapters &&
				p.Inventory().ItemAt(slot).ID() == tohTomeItem {
				p.Inventory().DeleteAtSlot(slot, 1, true)
				p.SendMessage("The book crumbles into a dust cloud of knowledge.")
			}
			if name == "" {
				name = game.SkillName(skill)
			}
			text := "You read a fascinating chapter and earn experience! You have been awarded 2,500 " + name + " experience!"
			return &text
		},
	})
	return true
}

// ---- named talks / ladders / zone ----

func (t *tasteOfHope) talkVeliafRod(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tohVeliafIDs[event.NpcID] {
		return false
	}
	if !t.needsVeliafRod(event.Player) {
		return false
	}
	return t.play(event.Player, event.NpcID, "the-legendary-weapon-talking-to-veliaf")
}

func (t *tasteOfHope) restartRanisSpeech(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		t.stage(event.Player) != tohStageRanisDead {
		return false
	}
	return t.play(event.Player, tohRanisHumanNPC, "the-taste-of-hope-a-speech-of-hope")
}

func (t *tasteOfHope) talkHarpert(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.DefinitionName != "Harpert" {
		return false
	}
	p := event.Player
	switch stage := t.stage(p); {
	case stage >= tohStageMercs && stage < tohStageHarpert:
		return t.play(p, tohHarpertNPC, "vampyric-espionage-talking-to-harpert")
	case stage >= tohStageHarpert && stage < tohStageSpied:
		return t.play(p, tohHarpertNPC,
			"vampyric-espionage-talking-to-harpert-talking-to-harper-after-giving-him-1-000-coins")
	}
	return false
}

func (t *tasteOfHope) claimLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != tohStairsDownObj && request.ObjectID != tohStairsUpObj {
		return
	}
	p := request.Player
	if request.ObjectID == tohStairsDownObj {
		if stage := t.stage(p); stage >= tohStageHouseDir && stage < tohStageAtHouse {
			request.Handled = true
			t.quest.SetStage(p, tohStageAtHouse)
			p81Move(p, tohHouseLanding)
		}
	}
}

func (t *tasteOfHope) handleHideoutEnter(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil || event.Player.IsPlayerBot() {
		return
	}
	p := event.Player
	if stage := t.stage(p); stage < tohStageNotes || stage >= tohStageAbom {
		return
	}
	t.mu.Lock()
	t.warningPend[p] = true
	t.mu.Unlock()
	t.deferLater(p, func() {
		if t.stage(p) < tohStageNotes {
			return
		}
		t.play(p, tohPropNPC, "it-s-a-trap-attempting-to-enter-the-hideout")
	})
}

// ---- lifecycle ----

func (t *tasteOfHope) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.rt.refreshQuestList(event.Player, false)
	t.applyStageSpawns(event.Player)
	t.syncTome(event.Player)
}

func (t *tasteOfHope) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	t.despawnAll(event.Player)
	t.mu.Lock()
	delete(t.fights, event.Player)
	delete(t.warningPend, event.Player)
	delete(t.flailPend, event.Player)
	t.mu.Unlock()
}

func (t *tasteOfHope) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != "taste_of_hope" {
		return
	}
	p := event.Player
	if event.Stage <= 0 {
		for _, attr := range []string{
			tohAttrBits, tohAttrAbomHP, tohAttrRanisHP, tohAttrRanisPh,
		} {
			p.SetAttribute(attr, 0)
		}
		t.despawnAll(p)
	}
	t.applyStageSpawns(p)
}

func registerTasteOfHope(rt *runtime, api *plugins.Api) *tasteOfHope {
	t := &tasteOfHope{
		rt: rt, api: api,
		spawned:       map[*game.Player]map[string]*game.NPC{},
		fights:        map[*game.Player]*tohFight{},
		warningPend:   map[*game.Player]bool{},
		flailPend:     map[*game.Player]bool{},
		lastImmuneMsg: map[*game.Player]int64{},
	}
	for _, attr := range []string{
		tohAttrBits, tohAttrTome, tohAttrAbomHP, tohAttrRanisHP, tohAttrRanisPh,
	} {
		api.PersistAttribute(attr, 0)
	}
	t.quest = rt.registerQuest(api, QuestDef{
		Key: "taste_of_hope", Name: "A Taste of Hope",
		VarpID: tohVarp, HasVarp: true,
		VarbitID: tohVarbitStage, HasVarbit: true,
		VarbitValue:     t.wireStage,
		StartedValue:    intPtr(tohStageStarted),
		CompletionValue: intPtr(tohStageComplete),
		QuestPoints:     1,
		ScrollItemID:    intPtr(tohTomeItem),
		RewardItemLabel: "Ivandis flail, Drakan's medallion and Tome of Experience",
		OtherRewards: []string{
			"The Ivandis flail can harm the vyrewatch",
			"Darkmeyer access (later)",
		},
		BuildJournal: t.buildJournal,
		OnReward:     t.grantReward,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", t.handleDialogueCondition)
	api.OnCustomEvent("taste-of-hope:needs-veliaf-rod", t.answerVeliafRodNeed)
	api.OnCustomEvent("taste-of-hope:flail-reclaim", t.handleFlailReclaimRequest)
	api.OnNpcInteraction("Veliaf Hurtz", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkVeliafRod,
	})
	api.OnNpcInteraction("Harpert", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkHarpert,
	})
	api.OnNpcInteraction("Kael Forshaw", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.restartRanisSpeech,
	})
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", t.handleLine)
	api.OnCustomEvent("quest:stage-changed", t.handleStageChanged)
	api.OnCustomEvent("ladders:climb", t.claimLadder)
	api.OnCombatHitDamage(t.handleHitDamage)
	api.OnNpcDeath(t.handleNpcDeath)
	api.OnObjectInteraction(t.handleObject)
	api.OnItemOnObject(t.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItem(t.handleItemOnItem, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnCustomEvent("crafting:gem-sickle-allowed", t.allowEmeraldSickle)
	api.OnCustomEvent("magic:enchant-item-recipe", t.provideSickleEnchantRecipe)
	api.OnItemActionNamed("Flaygian's notes", map[string]plugins.ItemActionHandler{
		"Read": t.readFlaygiansNotes,
	}, nil)
	api.OnItemActionNamed("Old notes", map[string]plugins.ItemActionHandler{
		"Read": t.readOldNotes,
	}, nil)
	api.OnItemActionNamed("Old diary", map[string]plugins.ItemActionHandler{
		"Read": t.readOldDiary,
	}, nil)
	api.OnItemActionNamed("Tome of Experience", map[string]plugins.ItemActionHandler{
		"Read": t.readTome,
	}, nil)
	hideout := k132aZone{minX: 3615, maxX: 3648, minY: 9595, maxY: 9660, levels: []int{0}}
	api.OnZoneEnter(hideout.pluginZone(), t.handleHideoutEnter)
	api.OnPlayerLogin(t.handleLogin)
	api.OnPlayerLogout(t.handleLogout)
	return t
}
