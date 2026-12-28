package quests

import (
	"math"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shilo Village (ShiloVillage.Quest.js, 1,773 lines,
// members, requires Jungle Potion, 20 Crafting, 32
// Agility). The words come from the "Shilo Village",
// "Mosol Rei" and "Trufitus" transcript pages; this
// plugin selects Mosol Rei's and Trufitus' variants by
// stage, answers the page's prose conditions, runs the
// start hook, replays the quest's scene variants (mound,
// fissure, Ah Za Rhoon props, gallows, dolmens, tomb
// gates) through the dialogue runtime, and drives the
// item chain (Wampum belt, corpse, bone shard, bone key,
// bone beads, Beads of the Dead).
//
// Stages (varp 116, the OSRS Zombie Queen varp): 0 not
// started, 1 started, 2 found mound, 3 searched mound, 4
// dug, 5 lit, 6 roped, 7 entered Ah Za Rhoon, 8 left Ah
// Za Rhoon, 9 entered Bervirius' tomb, 10 bone key opened
// Rashiliyia's tomb, 11 entered wearing the Beads of the
// Dead, 12 three bones unlocked the tomb door, 14 corpse
// taken, 15 complete.
//
// The crafting/door/Nazastarool progress lives in the
// persisted "quest.shilo_village.mechanisms" bits: bit 0
// read crumpled scroll, bit 1 found the bone lock, bit 2
// table wood used, bit 3 searched the palm trees, bits
// 7-8 bones placed, bits 9-11 Nazastarool form defeated.
//
// Rashiliyia's tomb doors are the cache's multilocs 34657
// and 34673, on varbit 8180: 0 jungle plants, 1 carved
// doors, 2 hillside entrance.
//
// Gaps: no world object hot-swapping for opened doors and
// no raft/waterfall/cave-in cinematic — the waterfall
// exit and Bervirius crawl teleport straight to the next
// tile; Shilo's roaming undead and Rashiliyia's timed
// summon are only spawned by the transcript's own action
// markers; the locating crystal's leading "missing"
// export step aborts that transcript, so its glow tiers
// are sent directly and the always-draw option is not
// offered; the scrolls and notes show their text in the
// message scroll interface, which is inferred; Trufitus
// is shared with Jungle Potion, so once this quest has
// started the plugin plays his Shilo variant itself from
// a Talk-to interaction instead of relying on selector
// registration order; the requirements condition only
// checks combat level. ObstacleRunner has no exported Go
// surface, so the cart climb, village gate, tomb rocks
// and bridge fall walk queued steps / schedule their
// lines instead of a runner run (the Black Knights'
// passage precedent); the busy check reads the runner's
// "agility.obstacle" attribute.

const (
	shiloPage                 = "Shilo Village"
	shiloVarp                 = 116
	shiloStageStarted         = 1
	shiloStageFoundMound      = 2
	shiloStageSearchedMound   = 3
	shiloStageDugMound        = 4
	shiloStageLitMound        = 5
	shiloStageRopedMound      = 6
	shiloStageEnteredTemple   = 7
	shiloStageLeftTemple      = 8
	shiloStageEnteredBerv     = 9
	shiloStageUnlockedTomb    = 10
	shiloStageEnteredBeads    = 11
	shiloStageUnlockedDoor    = 12
	shiloStageRetrievedCorpse = 14
	shiloStageComplete        = 15

	shiloStartHook = "quest:shilo-village:start"

	shiloActionWampum      = "10Zz1R"
	shiloActionSpawnTwo    = "Xkfm6o"
	shiloActionEnterTemple = "hD81Mw"
	shiloActionBoneShard   = "jlQo6F"
	shiloActionSpawnUndead = "vNDeU9"
	shiloActionGateUndead  = "UTuQLV"
	shiloActionComplete    = "l7zrz_"
	shiloReadTattered      = "WH07P-"
	shiloReadCrumpled      = "n7hNYR"
	shiloReadNotesYellow   = "7aG-WD"
	shiloReadNotesWhite    = "0uSJB3"
	shiloReadNotesOrange   = "i8hwtu"
	shiloNazSpawn1         = "KPnwZH"
	shiloNazContinues1     = "1sBGNX"
	shiloNazSpawn2         = "dKXOjT"
	shiloNazContinues2     = "naCrkQ"
	shiloNazSpawn3         = "fwg4og"
	shiloNazContinues3     = "cRaa-L"
	shiloNazDeath1         = "7tIfZW"
	shiloNazDeath2         = "LrgBDG"
	shiloNazVoice          = "1uC0er"
	shiloNazCorpse         = "dBR0dC"
	shiloWaterfallSuccess  = "k-JIXW"
	shiloClimbSuccess      = "EeRyCh"
	shiloMosolLeads        = "SfsaEg"
	shiloMosolLeaves       = "uAQHgJ"

	shiloMechAttr        = "quest.shilo_village.mechanisms"
	shiloPendingBoneAttr = "quest.shilo_village.pending_bone"
	shiloPrismSoldAttr   = "quest.shilo_village.prism_sold"

	shiloMechReadCrumpled  = 1 << 0
	shiloMechFoundBoneDoor = 1 << 1
	shiloMechUsedTableWood = 1 << 2
	shiloMechSearchedPalm  = 1 << 3
	shiloMechDefeated1     = 1 << 9
	shiloMechDefeated2     = 1 << 10
	shiloMechDefeated3     = 1 << 11
	shiloBonesShift        = 7
	shiloBonesMask         = 0x3

	trufitusShiloNPCID = 4625
	zadimusSpiritNPCID = 5341
	rashiliyiaNPCID    = 5352
	undeadOneNPCID     = 5342
	yanniNPCID         = 5361

	wampumBeltItemID      = 625
	zadimusCorpseItemID   = 610
	boneShardItemID       = 604
	boneKeyItemID         = 605
	stonePlaqueItemID     = 606
	tatteredScrollItemID  = 607
	crumpledScrollItemID  = 608
	rashiliyiaCorpseID    = 609
	locatingCrystalItemID = 611
	beadsOfTheDeadItemID  = 616
	boneBeadsItemID       = 618
	swordPommelItemID     = 623
	berviriusNotesItemID  = 624
	berviriusNotes2ItemID = 18033
	bronzeWireItemID      = 1794
	chiselItemID          = 1755
	bonesItemID           = 526
	blackPrismItemID      = 4808

	moundOfEarthObjectID   = 2217
	fissureObjectID        = 2218
	ropeFissureObjectID    = 2219
	caveInObjectID         = 2220
	strangeStoneObjectID   = 2221
	looseRocksObjectID     = 2222
	oldSacksObjectID       = 2223
	ancientGallowsObjectID = 2224
	waterfallRocksObjectID = 2225
	smashedTableObjectID   = 2226
	wellStackedRocksID     = 2234
	tombDolmenObjectID     = 2235
	climbingRocksObjectID  = 2236
	palmTreeObjectID       = 2237
	tombDolmenRashObjectID = 2258
	tombRocksObjectID      = 2257
	varbitTombDoors        = 8180
	tombDoorsHidden        = 0
	tombDoorsClosed        = 1
	tombDoorsOpen          = 2
	brokenCartObjectID     = 2216
	shiloCartMiddleX       = 2878
	shiloVillageGateSound  = 71
	shiloCartLine          = "You nimbly jump from one side of the cart to the other, and climb down again."
	shiloVillageGateLine   = "You open the gates and make your way through into the village."
	shiloBridgeLow         = 75
	shiloBridgeHigh        = 250
	shiloBridgeXP          = 10
	shiloBridgeRerollTicks = 20
	shiloBridgeKeepBalance = "You manage to keep your balance on the bridge."
	shiloBridgeFall        = "You lose your balance and fall into the river!"
	shiloScrollInterface   = "messagescroll" // 220
	shiloScrollLines       = 15
	shiloScrollLineWidth   = 55
)

var mosolReiNPCIDs = map[int]bool{5340: true, 8696: true}

var nazastaroolForms = []int{5353, 5354, 5355}

var locatingCrystalIDs = map[int]bool{
	611: true, 612: true, 613: true, 614: true, 615: true,
}

var lightSourceItemIDs = map[int]bool{
	33:  true, // lit candle
	32:  true, // lit black candle
	594: true, // lit torch
}

var fissureObjectIDs = map[int]bool{
	fissureObjectID: true, ropeFissureObjectID: true,
}

var carvedDoorsObjectIDs = map[int]bool{2240: true, 2241: true}

var tombExitObjectIDs = map[int]bool{
	2242: true, 2243: true, 2253: true, 2254: true,
}

var tombDoorObjectIDs = map[int]bool{
	2246: true, 2247: true, 2248: true, 2249: true, 2250: true,
}

var ancientMetalGateIDs = map[int]bool{2255: true, 2256: true}

var hiddenTombDoorLocs = map[int]bool{34657: true, 34673: true}

var villageGateObjectIDs = map[int]bool{2259: true, 2260: true}

var (
	shiloMoundTile        = game.Location{X: 2921, Y: 2999, Z: 0}
	shiloAhZaRhoonTile    = game.Location{X: 2898, Y: 9401, Z: 0}
	shiloBerviriusTile    = game.Location{X: 2760, Y: 9389, Z: 0}
	shiloRashTombTile     = game.Location{X: 2929, Y: 9525, Z: 0}
	shiloTombExitTile     = game.Location{X: 2916, Y: 3093, Z: 0}
	shiloWaterfallExit    = game.Location{X: 2928, Y: 2947, Z: 0}
	shiloClimbOutTile     = game.Location{X: 2764, Y: 2976, Z: 0}
	shiloCaveInUpperTile  = game.Location{X: 2888, Y: 9283, Z: 0}
	shiloCaveInLowerTile  = game.Location{X: 2887, Y: 9374, Z: 0}
	shiloCartInsideTile   = game.Location{X: 2876, Y: 2952, Z: 0}
	shiloCartOutsideTile  = game.Location{X: 2880, Y: 2952, Z: 0}
	shiloVillageInside    = game.Location{X: 2874, Y: 2952, Z: 0}
	shiloBridgeLanding    = game.Location{X: 2782, Y: 2979, Z: 0}
	shiloRocksTopTile     = game.Location{X: 2929, Y: 9515, Z: 0}
	shiloRocksBottomTile  = game.Location{X: 2928, Y: 9511, Z: 0}
	shiloTombCenterX      = 2916
	shiloTombCenterY      = 3092
	shiloTombRocksMiddleY = 9512
)

var shiloRocksDownPath = []game.Location{
	{X: 2928, Y: 9514, Z: 0}, {X: 2928, Y: 9513, Z: 0},
	{X: 2928, Y: 9512, Z: 0}, shiloRocksBottomTile,
}

var shiloRocksUpPath = []game.Location{
	{X: 2928, Y: 9512, Z: 0}, {X: 2928, Y: 9513, Z: 0},
	{X: 2929, Y: 9514, Z: 0}, shiloRocksTopTile,
}

var trufitusItemVariants = map[int]string{
	wampumBeltItemID:     "starting-out-using-the-wampum-belt-on-trufitus",
	zadimusCorpseItemID:  "visiting-ah-za-rhoon-using-the-zadimus-corpse-on-trufitus",
	stonePlaqueItemID:    "visiting-ah-za-rhoon-using-the-stone-plaque-on-trufitus",
	tatteredScrollItemID: "visiting-ah-za-rhoon-using-the-tattered-scroll-on-trufitus",
	crumpledScrollItemID: "visiting-ah-za-rhoon-using-the-crumpled-scroll-on-trufitus",
	boneShardItemID:      "visiting-ah-za-rhoon-using-the-bone-shard-on-trufitus",
	swordPommelItemID:    "visiting-the-tomb-of-bervirius-using-the-sword-pommel-on-trufitus",
	berviriusNotesItemID: "visiting-the-tomb-of-bervirius-using-bervirius-notes-on-trufitus",
	boneBeadsItemID:      "visiting-the-tomb-of-bervirius-using-bone-beads-on-trufitus",
	beadsOfTheDeadItemID: "visiting-the-tomb-of-bervirius-using-beads-of-the-dead-on-trufitus",
	boneKeyItemID:        "visiting-the-tomb-of-bervirius-using-the-bone-key-on-trufitus",
	rashiliyiaCorpseID:   "visiting-the-tomb-of-rashiliyia-using-rashiliyias-remains-on-trufitus",
}

type yanniSale struct {
	price   int
	variant string
	asks    bool
}

// yanniSales is what Yanni Salika pays for the quest's
// leftovers; the black prism is a choice.
var yanniSales = func() map[int]yanniSale {
	out := map[int]yanniSale{
		boneKeyItemID:         {100, "using-antiques-on-yanni-bone-key", false},
		crumpledScrollItemID:  {100, "using-antiques-on-yanni-crumpled-scroll", false},
		tatteredScrollItemID:  {100, "using-antiques-on-yanni-tattered-scroll", false},
		berviriusNotesItemID:  {100, "using-antiques-on-yanni-bervirius-notes", false},
		berviriusNotes2ItemID: {100, "using-antiques-on-yanni-bervirius-notes", false},
		stonePlaqueItemID:     {100, "using-antiques-on-yanni-stone-plaque", false},
		beadsOfTheDeadItemID:  {1000, "using-antiques-on-yanni-beads-of-the-dead", false},
		blackPrismItemID:      {5000, "using-antiques-on-yanni-black-prism", true},
	}
	for id := range locatingCrystalIDs {
		out[id] = yanniSale{500, "using-antiques-on-yanni-locating-crystal", false}
	}
	return out
}()

// shiloScrolls transcribes the Wiki's scroll/note texts
// by transcript reference id; the wrapping and the
// choice of interface are upstream's.
var shiloScrolls = map[string]string{
	shiloReadTattered: "Bervirius, son of King Danthalas, was killed in battle. His devout mother Rashiliyia was so heartbroken " +
		"that she swore fealty to Zamorak if he would return her son to her. Bervirius returned as an undead " +
		"creature and terrorized the King and Queen. Many guards died fighting the undead Bervirius. Eventually " +
		"the undead Bervirius was set on fire and soon only the bones remained. His remains were taken far to the " +
		"South, and then towards the setting sun to a tomb that is surrounded by and level with the sea. This is " +
		"the only way to contain the spirits of witches and the undead.",
	shiloReadCrumpled: "Rashiliyia's rage went unchecked. She killed without mercy for revenge of her son's life. Like a spectre " +
		"through the night she entered houses and one by one quietly strangled life from the occupants. It is said " +
		"only a handful survived, protected by the necklace wards to keep the Witch Queen at bay.",
	shiloReadNotesYellow: "...and rest like your mother who is silent in the peace of her tomb far to the North of Ah Za Rhoon. Near " +
		"the sea, and under the hills deep in the underground to watch all nature from the darkness of her final " +
		"resting place.",
	shiloReadNotesWhite: "...Rashiliyia did so love objects of beauty. Her tomb was adorned with crystals that glowed brightly when " +
		"near to each other.",
	shiloReadNotesOrange: "...the sphere is activated when power of a spiritual nature is expended upon it, this can be very draining " +
		"on the body...",
}

type pendingPrismSale struct {
	itemID int
	slot   int
	item   game.Item
}

type shiloBridgeState struct {
	tick int64
	x    int
}

type shiloVillage struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	nazastarool  map[*game.Player]*game.NPC
	nazNarration map[*game.Player]int
	pendingLight map[*game.Player]int
	pendingPrism map[*game.Player]pendingPrismSale
	moundObject  map[*game.Player]*game.GameObject
	bridgeState  map[*game.Player]*shiloBridgeState
	bridgeTick   map[*game.Player]int64
}

func (s *shiloVillage) mech(p *game.Player) int { return p81Attr(p, shiloMechAttr) }

func (s *shiloVillage) mechTest(p *game.Player, bit int) bool {
	return s.mech(p)&bit != 0
}

func (s *shiloVillage) mechSet(p *game.Player, bit int, on bool) {
	value := s.mech(p)
	if on {
		value |= bit
	} else {
		value &^= bit
	}
	p.SetAttribute(shiloMechAttr, value)
}

func (s *shiloVillage) bonesPlaced(p *game.Player) int {
	return (s.mech(p) >> shiloBonesShift) & shiloBonesMask
}

func (s *shiloVillage) setBonesPlaced(p *game.Player, count int) {
	value := s.mech(p)
	p.SetAttribute(shiloMechAttr,
		(value&^(shiloBonesMask<<shiloBonesShift))|
			((count&shiloBonesMask)<<shiloBonesShift))
}

func (s *shiloVillage) advance(p *game.Player, stage int) {
	if s.quest.IsComplete(p) {
		return
	}
	if s.quest.GetStage(p) < stage {
		s.quest.SetStage(p, stage)
	}
}

// scene replays one of the quest's scene variants
// through the dialogue runtime (startTranscript on the
// Shilo Village page).
func (s *shiloVillage) scene(p *game.Player, npcID int, variant string) {
	delete(s.pendingLight, p)
	s.rt.startTranscript(p, npcID, shiloPage, variant, nil)
}

func (s *shiloVillage) wearingBeads(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().Get(game.AmuletSlot).ID() == beadsOfTheDeadItemID
}

func (s *shiloVillage) inSacredZone(p *game.Player) bool {
	pos := p.Location()
	return pos.X >= 2794 && pos.X <= 2806 && pos.Y >= 3087 && pos.Y <= 3102
}

func (s *shiloVillage) crystalDistance(p *game.Player) int {
	pos := p.Location()
	return max(absInt(pos.X-shiloTombCenterX), absInt(pos.Y-shiloTombCenterY))
}

func (s *shiloVillage) tombDoorState(p *game.Player) int {
	if s.quest.GetStage(p) >= shiloStageUnlockedTomb {
		return tombDoorsOpen
	}
	// A save from before the doors could be seen, which
	// got as far as their lock, has searched.
	if s.mechTest(p, shiloMechSearchedPalm) ||
		s.mechTest(p, shiloMechFoundBoneDoor) {
		return tombDoorsClosed
	}
	return tombDoorsHidden
}

func (s *shiloVillage) syncTombDoors(p *game.Player) {
	if p == nil {
		return
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(varbitTombDoors, s.tombDoorState(p))
	}
}

func (s *shiloVillage) openScroll(p *game.Player, text string) {
	var lines []string
	line := ""
	for _, word := range strings.Split(text, " ") {
		if line != "" && len(line)+1+len(word) > shiloScrollLineWidth {
			lines = append(lines, line)
			line = word
		} else if line != "" {
			line += " " + word
		} else {
			line = word
		}
	}
	lines = append(lines, line)
	sender := p83SenderOf(p)
	if sender == nil {
		return
	}
	group, _ := s.rt.gamevalID("interface", shiloScrollInterface)
	sender.SendInterface(group)
	for index := 0; index < shiloScrollLines; index++ {
		text := ""
		if index < len(lines) {
			text = lines[index]
		}
		component, _ := s.rt.gamevalID("component",
			shiloScrollInterface+":messcroll"+strconv.Itoa(index+1))
		sender.SendString(text, component)
	}
}

// ensureMoundObject: the saved stage decides which
// fissure (or none) this player sees after login. The
// cache places the 3x3 mound at 2921,2999 shape 10,
// rotation 0.
func (s *shiloVillage) ensureMoundObject(p *game.Player) {
	if p == nil {
		return
	}
	stage := s.quest.GetStage(p)
	if stage < shiloStageDugMound {
		return
	}
	wanted := fissureObjectID
	if stage >= shiloStageRopedMound {
		wanted = ropeFissureObjectID
	}
	if existing := s.moundObject[p]; existing != nil && existing.ID() == wanted {
		return
	}
	s.clearMoundObject(p)
	obj := game.NewGameObject(wanted, shiloMoundTile, 10, 0, nil).SetOwner(p)
	s.moundObject[p] = obj
	if manager := s.api.GetObjectManager(); manager != nil {
		manager.Register(obj, true)
	}
}

func (s *shiloVillage) clearMoundObject(p *game.Player) {
	if existing := s.moundObject[p]; existing != nil {
		if manager := s.api.GetObjectManager(); manager != nil {
			manager.Deregister(existing, true)
		}
		delete(s.moundObject, p)
	}
}

func (s *shiloVillage) ownedMoundObject(p *game.Player) *game.GameObject {
	return s.moundObject[p]
}

func shiloJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= shiloStageComplete:
		return []string{
			"<str>Mosol Rei asked me to save Shilo Village from the</str>",
			"<str>undead of Rashiliyia, the Zombie Queen.</str>",
			"<str>I found Ah Za Rhoon, buried Zadimus, explored the</str>",
			"<str>tomb of Bervirius and defeated Nazastarool.</str>",
			"",
			"<str>I laid Rashiliyia's remains on Bervirius' dolmen and</str>",
			"<str>put her spirit to rest.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= shiloStageRetrievedCorpse:
		return []string{
			"I have Rashiliyia's remains.",
			"I should lay them to rest on the dolmen in <col=800000>Bervirius' tomb</col>.",
		}
	case stage >= shiloStageUnlockedDoor:
		return []string{
			"I placed three bones in the skeletal door of",
			"<col=800000>Rashiliyia's tomb</col> and it opened.",
			"I should search the <col=800000>tomb dolmen</col> for her remains.",
		}
	case stage >= shiloStageUnlockedTomb:
		return []string{
			"I unlocked <col=800000>Rashiliyia's tomb</col> with a bone key.",
			"The <col=800000>Beads of the Dead</col> should protect me inside.",
		}
	case stage >= shiloStageEnteredBerv:
		return []string{
			"I searched <col=800000>Bervirius' tomb</col> and found a crystal,",
			"some notes and an ivory sword pommel.",
			"I should craft a <col=800000>bone key</col> and look for",
			"Rashiliyia's final resting place.",
		}
	case stage >= shiloStageEnteredTemple:
		return []string{
			"I entered the ruined temple of <col=800000>Ah Za Rhoon</col>.",
			"I should search it for clues about Rashiliyia's kin.",
		}
	case stage >= shiloStageDugMound:
		return []string{
			"I excavated the <col=800000>mound of earth</col> and found a fissure.",
			"I should light it up and find a way down.",
		}
	case stage >= shiloStageStarted:
		return []string{
			"Mosol Rei gave me a <col=800000>Wampum belt</col> and I took it",
			"to <col=800000>Trufitus</col> in Tai Bwo Wannai.",
			"I must find the location of '<col=800000>Ah Za Rhoon</col>'.",
		}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>Mosol Rei</col>",
			"outside Shilo Village in southern Karamja.",
			"",
			"I need <col=800000>Jungle Potion</col>, 20 Crafting, 32 Agility",
			"and the ability to defeat a level 86 monster.",
		}
	}
}

func shiloReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillCrafting, 3875)
	}
}

func (s *shiloVillage) trufitusVariant(p *game.Player) string {
	stage := s.quest.GetStage(p)
	switch {
	case stage >= shiloStageComplete:
		return "after-completing-shilo-village"
	case stage >= shiloStageUnlockedTomb:
		return "visiting-the-tomb-of-rashiliyia-talking-to-trufitus-after-visiting-the-tomb-of-rashiliyia"
	case stage >= shiloStageEnteredBerv:
		return "visiting-the-tomb-of-bervirius-talking-to-trufitus-after-visiting-bervirius-tomb"
	case stage >= shiloStageEnteredTemple:
		return "visiting-ah-za-rhoon-talking-to-trufitus-after-visiting-ah-za-rhoon"
	case stage >= shiloStageStarted:
		return "starting-out-talking-to-trufitus-again"
	}
	return ""
}

func (s *shiloVillage) mosolVariant(p *game.Player) string {
	if s.quest.GetStage(p) >= shiloStageComplete {
		return "standard-dialogue-after-shilo-village"
	}
	if s.quest.GetStage(p) >= shiloStageStarted || p81Has(p, wampumBeltItemID, 1) {
		return "starting-out-talking-to-mosol-rei-after-getting-the-wampum-belt"
	}
	return "starting-out-talking-to-mosol-rei"
}

func (s *shiloVillage) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if ctx.NpcID == trufitusShiloNPCID {
		if variant := s.trufitusVariant(ctx.Player); variant != "" {
			return p81Variant(shiloPage, variant)
		}
		return nil
	}
	if mosolReiNPCIDs[ctx.NpcID] {
		return p81Variant(shiloPage, s.mosolVariant(ctx.Player))
	}
	return nil
}

// yanniQuoted is the six items Yanni's quote lists, by
// the transcript's condition wording.
var yanniQuoted = []struct {
	name string
	ids  []int
}{
	{"bone key", []int{boneKeyItemID}},
	{"stone-plaque", []int{stonePlaqueItemID}},
	{"tattered scroll", []int{tatteredScrollItemID}},
	{"crumpled scroll", []int{crumpledScrollItemID}},
	{"locating crystal", []int{611, 612, 613, 614, 615}},
	{"beads of the dead", []int{beadsOfTheDeadItemID}},
}

// yanniCondition answers Yanni's standard dialogue
// conditions; nil when value is not one of them.
func (s *shiloVillage) yanniCondition(p *game.Player, value string) *bool {
	// What he quotes is the six items the transcript
	// lists, and only those he would really buy from
	// this player.
	carries := func(ids []int) bool {
		if p.Inventory() == nil {
			return false
		}
		for _, item := range p.Inventory().Items() {
			for _, id := range ids {
				if item.ID() == id && s.yanniBuys(p, item) {
					return true
				}
			}
		}
		return false
	}
	quoted := 0
	for _, entry := range yanniQuoted {
		if carries(entry.ids) {
			quoted++
		}
	}
	switch {
	case strings.Contains(value, "doesn't have an item yanni can buy"):
		return p81Answer(quoted == 0)
	case strings.Contains(value, "only one of the above items"):
		return p81Answer(quoted == 1)
	case strings.Contains(value, "more than one of the above items"):
		return p81Answer(quoted > 1)
	case strings.Contains(value, "already has the beads of the dead in their inventory or bank"):
		return p81Answer(p81Has(p, beadsOfTheDeadItemID, 1) ||
			s.bankedBeads(p) ||
			(p.Equipment() != nil && p.Equipment().GetAmount(beadsOfTheDeadItemID) > 0))
	case strings.Contains(value, "does not have the beads of the dead"):
		return p81Answer(!p81Has(p, beadsOfTheDeadItemID, 1))
	}
	for _, entry := range yanniQuoted {
		if strings.Contains(value, "has the "+entry.name+" in their inventory") {
			return p81Answer(carries(entry.ids))
		}
	}
	return nil
}

func (s *shiloVillage) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if event.NpcID == yanniNPCID {
		if answer := s.yanniCondition(p, value); answer != nil {
			return answer
		}
	}
	crafting := p.Skills().CurrentLevel(game.SkillCrafting)
	switch {
	case strings.Contains(value, "does not have all the requirements"):
		junglePotion := p81Attr(p, "quest.jungle_potion.stage")
		return p81Answer(junglePotion < 12 ||
			p.Skills().CurrentLevel(game.SkillHitpoints) < 45)
	case strings.Contains(value, "does not have 20 crafting"):
		return p81Answer(crafting < 20)
	case strings.Contains(value, "has 20 crafting"):
		return p81Answer(crafting >= 20)
	case strings.Contains(value, "fails to climb the rock"):
		return p81Answer(false)
	case strings.Contains(value, "successfully climbs the rock"):
		return p81Answer(true)
	case strings.Contains(value, "player succeeds"):
		return p81Answer(true)
	case strings.Contains(value, "player fails"):
		return p81Answer(false)
	case strings.Contains(value, "not wearing the beads"):
		return p81Answer(!s.wearingBeads(p))
	case strings.Contains(value, "wearing the beads"):
		return p81Answer(s.wearingBeads(p))
	case strings.Contains(value, "first bone"):
		return p81Answer(p81Attr(p, shiloPendingBoneAttr) == 0)
	case strings.Contains(value, "second bone"):
		return p81Answer(p81Attr(p, shiloPendingBoneAttr) == 1)
	case strings.Contains(value, "third bone"):
		return p81Answer(p81Attr(p, shiloPendingBoneAttr) == 2)
	case strings.Contains(value, "tomb of rashiliyia"):
		distance := s.crystalDistance(p)
		switch {
		case strings.Contains(value, "too far"):
			return p81Answer(distance > 200)
		case strings.Contains(value, "within 200 squares"):
			return p81Answer(distance > 100 && distance <= 200)
		}
		// The three "within [unknown squares]"
		// conditions share their text; the generator
		// only left distinct step ids. 100/50/10 are
		// the reference cuts.
		switch event.StepID {
		case "DHF9Uw":
			return p81Answer(distance > 50 && distance <= 100)
		case "w8CW6-":
			return p81Answer(distance > 10 && distance <= 50)
		case "BEZoJ0":
			return p81Answer(distance <= 10)
		}
		return p81Answer(distance <= 200)
	}
	return nil
}

func (s *shiloVillage) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != trufitusShiloNPCID || event.Hook != shiloStartHook {
		return
	}
	s.advance(event.Player, shiloStageStarted)
	if p81Has(event.Player, wampumBeltItemID, 1) {
		p81Delete(event.Player, wampumBeltItemID, 1)
	}
}

// handleTrufitusTalk: Jungle Potion registers its
// Trufitus variants first and would otherwise shadow
// this quest's; take the click directly once Shilo
// Village has started.
func (s *shiloVillage) handleTrufitusTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	delete(s.pendingLight, event.Player)
	if s.quest.GetStage(event.Player) < shiloStageStarted {
		return false
	}
	s.scene(event.Player, trufitusShiloNPCID, s.trufitusVariant(event.Player))
	return true
}

// ---- Yanni Salika ----

func (s *shiloVillage) yannisScene(p *game.Player, variant string) {
	delete(s.pendingLight, p)
	s.rt.startTranscript(p, yanniNPCID, "Yanni Salika", variant, nil)
}

// shiloRestricted: preset, untradeable and unbankable
// copies keep their restrictions, so he takes none.
func shiloRestricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

func (s *shiloVillage) questDone(p *game.Player, key string) bool {
	quest := s.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

// yanniBuys: he buys after the completion of Shilo
// Village, and the prism only after Zogre Flesh Eaters
// (selling it earlier would strand that quest).
func (s *shiloVillage) yanniBuys(p *game.Player, item game.Item) bool {
	sale, ok := yanniSales[item.ID()]
	if !ok || shiloRestricted(item) || !s.quest.IsComplete(p) {
		return false
	}
	return !sale.asks || s.questDone(p, "zogre_flesh_eaters")
}

func (s *shiloVillage) sellToYanni(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	sale, ok := yanniSales[event.ItemID]
	if !ok || !s.yanniBuys(p, event.Item) {
		return
	}
	event.Handled = true
	if sale.asks {
		if p81Attr(p, shiloPrismSoldAttr) == 1 {
			p.SendMessage("Sorry Bwana, you have nothing I am interested in.")
			return
		}
		s.pendingPrism[p] = pendingPrismSale{
			itemID: event.ItemID, slot: event.Slot, item: event.Item,
		}
		s.yannisScene(p, sale.variant)
		return
	}
	if s.paidFor(p, event.ItemID, event.Slot, event.Item, sale.price) {
		s.yannisScene(p, sale.variant)
	}
}

// takeEveryPrism: once he has bought a prism he
// automatically takes ALL prisms owned, carried or
// banked.
func (s *shiloVillage) takeEveryPrism(p *game.Player) {
	if p.Inventory() != nil {
		p81Delete(p, blackPrismItemID, p.Inventory().GetAmount(blackPrismItemID))
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue // search tab repeats the others
		}
		if bank := p.Bank(tab); bank != nil {
			if amount := bank.GetAmount(blackPrismItemID); amount > 0 {
				bank.DeleteNumber(blackPrismItemID, amount)
			}
		}
	}
}

func (s *shiloVillage) bankedBeads(p *game.Player) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil &&
			bank.GetAmount(beadsOfTheDeadItemID) > 0 {
			return true
		}
	}
	return false
}

// priceFits: room for price coins once item (one of it)
// is sold: now, or in the slot it frees when there's no
// plain stack.
func (s *shiloVillage) priceFits(p *game.Player, item game.Item, price int) bool {
	inventory := p.Inventory()
	if inventory == nil {
		return false
	}
	if inventory.GetAddableAmount(game.NewItem(coinsItemID, price)) >= price {
		return true
	}
	plainStack := false
	for _, held := range inventory.Items() {
		if held.ID() == coinsItemID && held.Meta() == nil {
			plainStack = true
		}
	}
	return item.Amount() == 1 && !plainStack
}

// shiloSameMeta compares two items' meta (the slot
// identity check upstream makes by reference).
func shiloSameMeta(a, b game.Item) bool {
	am, bm := a.Meta(), b.Meta()
	if len(am) != len(bm) {
		return false
	}
	for key, value := range am {
		if string(bm[key]) != string(value) {
			return false
		}
	}
	return true
}

func (s *shiloVillage) paidFor(p *game.Player, itemID, slot int, item game.Item, price int) bool {
	inventory := p.Inventory()
	if inventory == nil || slot < 0 || slot >= len(inventory.Items()) {
		return false
	}
	held := inventory.Items()[slot]
	if held.ID() != itemID || held.Amount() != item.Amount() ||
		!shiloSameMeta(held, item) {
		return false
	}
	// The sold item goes only if every coin of its price
	// fits: the add stops at the stack cap.
	if !s.priceFits(p, item, price) {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	inventory.DeleteAtSlot(slot, 1, true)
	p81Give(p, coinsItemID, price)
	return true
}

// ---- item uses ----

func (s *shiloVillage) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.NpcID == yanniNPCID {
		s.sellToYanni(event)
		return
	}
	if event.NpcID != trufitusShiloNPCID {
		return
	}
	p := event.Player
	delete(s.pendingLight, p)
	event.Handled = true
	variant, ok := trufitusItemVariants[event.ItemID]
	if !ok && locatingCrystalIDs[event.ItemID] {
		variant = "visiting-the-tomb-of-bervirius-using-the-locating-crystal-on-trufitus"
	}
	if variant == "" {
		variant = "starting-out-use-any-unrelated-item-on-trufitus"
	}
	s.scene(p, trufitusShiloNPCID, variant)
}

func (s *shiloVillage) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	p := event.Player
	switch {
	case pair[chiselItemID] && pair[swordPommelItemID]:
		event.Handled = true
		s.craftBoneBeads(p)
	case pair[chiselItemID] && pair[boneShardItemID]:
		event.Handled = true
		s.craftBoneKey(p)
	case pair[bronzeWireItemID] && pair[boneBeadsItemID]:
		event.Handled = true
		s.craftBeadsOfTheDead(p)
	}
}

func (s *shiloVillage) craftBoneBeads(p *game.Player) {
	if p.Skills().CurrentLevel(game.SkillCrafting) < 15 {
		p.SendMessage("You need a Crafting level of at least 15 to complete this task.")
		return
	}
	p81Delete(p, swordPommelItemID, 1)
	p81Give(p, boneBeadsItemID, 1)
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-use-chisel-on-sword-pommel")
}

func (s *shiloVillage) craftBeadsOfTheDead(p *game.Player) {
	if !s.mechTest(p, shiloMechReadCrumpled) {
		p.SendMessage("You're not really sure how this would fit together. Maybe Ah Za Rhoon has some instructions on this?")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 16 {
		p.SendMessage("You need a Crafting level of at least 16 to complete this task.")
		return
	}
	p81Delete(p, boneBeadsItemID, 1)
	p81Delete(p, bronzeWireItemID, 1)
	p81Give(p, beadsOfTheDeadItemID, 1)
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-use-bronze-wire-on-bone-beads")
}

func (s *shiloVillage) craftBoneKey(p *game.Player) {
	if !s.mechTest(p, shiloMechFoundBoneDoor) {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-using-chisel-on-bone-shard")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 20 {
		p.SendMessage("You need to have a Crafting level of at least 20 to work this material.")
		return
	}
	p81Delete(p, boneShardItemID, 1)
	p81Give(p, boneKeyItemID, 1)
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-use-chisel-on-bone-shard")
}

func (s *shiloVillage) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID := event.Player, event.ItemID
	option := strings.ToLower(event.Option)
	switch {
	case itemID == zadimusCorpseItemID && strings.Contains(option, "bury"):
		event.Handled = true
		s.buryZadimus(p)
	case strings.Contains(option, "read") && itemID == tatteredScrollItemID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-read-tattered-scroll")
	case strings.Contains(option, "read") && itemID == crumpledScrollItemID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-read-crumpled-scroll")
	case strings.Contains(option, "read") && itemID == stonePlaqueItemID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-read-stone-plaque")
	case strings.Contains(option, "read") && itemID == berviriusNotesItemID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-read-the-bervirius-notes")
	case strings.Contains(option, "inspect") && itemID == boneShardItemID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-inspect-bone-shard")
	case strings.Contains(option, "activate") && locatingCrystalIDs[itemID]:
		event.Handled = true
		s.activateCrystal(p)
	}
}

func (s *shiloVillage) buryZadimus(p *game.Player) {
	if s.inSacredZone(p) {
		p81Delete(p, zadimusCorpseItemID, 1)
		s.scene(p, zadimusSpiritNPCID, "visiting-ah-za-rhoon-burying-the-zadimus-corpse-in-the-right-place")
		return
	}
	s.scene(p, zadimusSpiritNPCID, "visiting-ah-za-rhoon-burying-the-zadimus-corpse-in-the-wrong-place")
}

// activateCrystal: the crystal transcript opens with a
// "missing" export step, which the runtime treats as
// unavailable, so the tiers are sent directly instead.
func (s *shiloVillage) activateCrystal(p *game.Player) {
	if s.quest.IsComplete(p) {
		p.SendMessage("The crystal does not respond anymore.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillPrayer) < 10 {
		p.SendMessage("You need a Prayer level of at least 10 for the crystal to work.")
		return
	}
	switch distance := s.crystalDistance(p); {
	case distance > 200:
		p.SendMessage("There is nothing different about the crystal. You're most likely not close enough for it to be active.")
	case distance > 100:
		p.SendMessage("The crystal glows faintly.")
	case distance > 50:
		p.SendMessage("The crystal glows brightly.")
	case distance > 10:
		p.SendMessage("The crystal is very bright.")
	default:
		p.SendMessage("The crystal blazes brilliantly.")
	}
}

// ---- cart and village gate ----

func shiloObstacleBusy(p *game.Player) bool {
	return p != nil && p.GetAttribute(obstacleBusyAttribute) != nil &&
		p.GetAttribute(obstacleBusyAttribute) != false
}

// climbCart: after the quest the cart is "Climb over"
// (op 2): across to the other side of it. Captured
// sequence 828, sounds 4035/4033/4034, then the line and
// the landing a tick later.
func (s *shiloVillage) climbCart(p *game.Player) {
	if shiloObstacleBusy(p) {
		return
	}
	landing := shiloCartInsideTile
	if p.Location().X < shiloCartMiddleX {
		landing = shiloCartOutsideTile
	}
	p.PerformAnimation(828, 15)
	game.SendSound(p, game.NewSound(4035, 1, 0, 0))
	game.SendSound(p, game.NewSound(4033, 1, 13, 0))
	game.SendSound(p, game.NewSound(4034, 1, 19, 0))
	scheduleLater(s.rt, 1, func() {
		p.SendMessage(shiloCartLine)
		p81Move(p, landing)
		p.PerformAnimation(-1, 0)
	})
}

// passVillageGate: the village's gate after the quest,
// through it by the captured walk and line; out again is
// the same walk back. From the road the engine's own
// route has already walked the player onto the gate's
// tile when this runs, so standing on it counts as the
// road side.
func (s *shiloVillage) passVillageGate(p *game.Player, location game.Location) {
	if shiloObstacleBusy(p) {
		return
	}
	queue := p.MovementQueue()
	if queue == nil {
		return
	}
	if p.Location().X >= location.X {
		queue.AddSteps(game.Location{X: location.X, Y: location.Y, Z: location.Z})
		queue.AddSteps(game.Location{X: location.X - 1, Y: location.Y, Z: location.Z})
		scheduleLater(s.rt, 1, func() {
			p.SendMessage(shiloVillageGateLine)
			game.SendSound(p, game.NewSound(shiloVillageGateSound, 1, 0, 0))
		})
		return
	}
	queue.AddSteps(game.Location{X: location.X, Y: location.Y, Z: location.Z})
	queue.AddSteps(game.Location{X: location.X + 1, Y: location.Y, Z: location.Z})
	scheduleLater(s.rt, 1, func() {
		game.SendSound(p, game.NewSound(shiloVillageGateSound, 1, 0, 0))
	})
}

// handleVillageGate: the village's gates ask before the
// Doors plugin, which knows "Metal gate" by name and
// would open this one as a plain door.
func (s *shiloVillage) handleVillageGate(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if !villageGateObjectIDs[event.ObjectID] || event.ClickType != 1 ||
		!s.quest.IsComplete(event.Player) {
		return
	}
	event.Handled = true
	s.passVillageGate(event.Player, event.Location)
}

// ---- object interactions ----

func (s *shiloVillage) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID, clickType := event.Player, event.ObjectID, event.ClickType
	switch {
	case objectID == brokenCartObjectID:
		if clickType != 2 || !s.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		s.climbCart(p)
	case objectID == moundOfEarthObjectID:
		event.Handled = true
		s.handleMound(p, clickType)
	case fissureObjectIDs[objectID]:
		event.Handled = true
		s.handleFissure(p, clickType)
	case objectID == strangeStoneObjectID:
		event.Handled = true
		s.handleStrangeStone(p, clickType)
	case objectID == looseRocksObjectID:
		event.Handled = true
		s.searchLooseRocks(p)
	case objectID == oldSacksObjectID:
		event.Handled = true
		s.searchOldSacks(p)
	case objectID == ancientGallowsObjectID:
		event.Handled = true
		s.searchGallows(p, clickType)
	case objectID == smashedTableObjectID:
		event.Handled = true
		s.handleSmashedTable(p, clickType)
	case objectID == waterfallRocksObjectID:
		event.Handled = true
		if clickType == 1 {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-waterfall-rocks")
		} else {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-waterfall-rocks")
		}
	case objectID == caveInObjectID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-cave-in")
	case objectID == wellStackedRocksID:
		event.Handled = true
		if clickType == 1 {
			s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-investigate-well-stacked-rocks")
		} else {
			s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-search-well-stacked-rocks")
		}
	case objectID == climbingRocksObjectID:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-climb-climbing-rocks")
	case objectID == tombDolmenObjectID:
		event.Handled = true
		s.handleBerviriusDolmen(p, clickType)
	case objectID == tombDolmenRashObjectID:
		event.Handled = true
		s.searchRashiliyiaDolmen(p)
	case objectID == palmTreeObjectID:
		event.Handled = true
		s.mechSet(p, shiloMechSearchedPalm, true)
		s.syncTombDoors(p)
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-search-palm-tree")
	case hiddenTombDoorLocs[objectID]:
		event.Handled = true
		if s.tombDoorState(p) == tombDoorsOpen {
			p81Move(p, shiloRashTombTile)
		} else if s.tombDoorState(p) == tombDoorsClosed {
			s.handleCarvedDoors(p, clickType)
		}
	case objectID == tombRocksObjectID && shiloInTombRocks(event.Location):
		event.Handled = true
		s.climbTombRocks(p)
	case carvedDoorsObjectIDs[objectID]:
		event.Handled = true
		s.handleCarvedDoors(p, clickType)
	case tombExitObjectIDs[objectID]:
		event.Handled = true
		s.handleTombExit(p, clickType)
	case ancientMetalGateIDs[objectID]:
		event.Handled = true
		s.handleAncientMetalGate(event)
	case tombDoorObjectIDs[objectID]:
		event.Handled = true
		s.handleTombDoors(event)
	}
}

func (s *shiloVillage) handleMound(p *game.Player, clickType int) {
	if s.quest.GetStage(p) >= shiloStageDugMound {
		if clickType == 1 {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-fissure")
		} else {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-fissure")
		}
		return
	}
	if clickType == 2 {
		s.advance(p, shiloStageSearchedMound)
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-mound-of-earth")
		return
	}
	s.advance(p, shiloStageFoundMound)
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-mound-of-earth")
}

func (s *shiloVillage) handleFissure(p *game.Player, clickType int) {
	stage := s.quest.GetStage(p)
	if stage >= shiloStageDugMound && stage < shiloStageRopedMound &&
		!s.quest.IsComplete(p) {
		if clickType == 1 {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-fissure")
		} else {
			s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-fissure")
		}
		return
	}
	if clickType == 2 && p.Skills().CurrentLevel(game.SkillAgility) < 32 {
		p.SendMessage("You need a level 32 agility to attempt this.")
		return
	}
	if clickType == 1 {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-fissure-after-rope-is-attached")
	} else {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-fissure-after-rope-is-attached")
	}
}

func (s *shiloVillage) handleStrangeStone(p *game.Player, clickType int) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-ah-za-rhoon-look-at-or-investigate-strange-looking-stone")
		return
	}
	if clickType == 1 {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-strange-looking-stone")
	} else {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-investigate-strange-looking-stone")
	}
}

func (s *shiloVillage) searchLooseRocks(p *game.Player) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-ah-za-rhoon-search-loose-rocks")
		return
	}
	if !p81Has(p, tatteredScrollItemID, 1) {
		p81Give(p, tatteredScrollItemID, 1)
	}
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-loose-rocks")
}

func (s *shiloVillage) searchOldSacks(p *game.Player) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-ah-za-rhoon-search-old-sacks")
		return
	}
	if !p81Has(p, crumpledScrollItemID, 1) {
		p81Give(p, crumpledScrollItemID, 1)
	}
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-old-sacks")
}

func (s *shiloVillage) searchGallows(p *game.Player, clickType int) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-ah-za-rhoon-look-at-or-search-the-ancient-gallows")
		return
	}
	if clickType == 1 {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-ancient-gallows")
		return
	}
	if !p81Has(p, zadimusCorpseItemID, 1) && !p81Has(p, boneShardItemID, 1) &&
		!p81Has(p, boneKeyItemID, 1) {
		p81Give(p, zadimusCorpseItemID, 1)
	}
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-search-ancient-gallows")
}

func (s *shiloVillage) handleSmashedTable(p *game.Player, clickType int) {
	if clickType == 1 {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-look-at-smashed-table")
		return
	}
	if s.mechTest(p, shiloMechUsedTableWood) {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-craft-smashed-table-after-using-up-the-wood")
	} else {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-craft-smashed-table")
	}
}

func (s *shiloVillage) handleBerviriusDolmen(p *game.Player, clickType int) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-tomb-of-bervirius-inspect-or-search-tomb-dolmen")
		return
	}
	if clickType == 1 {
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-inspect-tomb-dolmen")
		return
	}
	if !p81Has(p, swordPommelItemID, 1) {
		p81Give(p, swordPommelItemID, 1)
	}
	if !p81Has(p, locatingCrystalItemID, 1) {
		p81Give(p, locatingCrystalItemID, 1)
	}
	if !p81Has(p, berviriusNotesItemID, 1) {
		p81Give(p, berviriusNotesItemID, 1)
	}
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-bervirius-search-tomb-dolmen")
}

// storedKey asks the steel key ring (KeyAvailability):
// stored reusable keys are available only with a carried
// ring.
func (s *shiloVillage) storedKey(p *game.Player, itemID int) bool {
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	if s.api != nil {
		s.api.EmitCustomEvent("steel-key-ring:contains", request)
	}
	available, _ := request["available"].(bool)
	return available
}

func (s *shiloVillage) handleCarvedDoors(p *game.Player, clickType int) {
	if clickType == 1 {
		if s.storedKey(p, boneKeyItemID) && s.tombDoorState(p) == tombDoorsClosed {
			p.SendMessage("You use your keyring to unlock the door.")
			s.unlockCarvedDoors(p)
			return
		}
		if s.quest.GetStage(p) >= shiloStageUnlockedTomb && !s.quest.IsComplete(p) {
			p81Move(p, shiloRashTombTile)
			return
		}
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-open-carved-doors")
		return
	}
	s.mechSet(p, shiloMechFoundBoneDoor, true)
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-search-carved-doors")
}

func shiloInTombRocks(location game.Location) bool {
	return location.X >= 2925 && location.X <= 2932 &&
		location.Y >= 9509 && location.Y <= 9517
}

// climbTombRocks: without the Beads of the Dead "you
// will be unable to continue". The refusal's wording is
// upstream's, and not needing them once the quest is
// complete is inferred. The way down's lines are the
// transcript's; it has none for the way up.
func (s *shiloVillage) climbTombRocks(p *game.Player) {
	if shiloObstacleBusy(p) {
		return
	}
	queue := p.MovementQueue()
	if queue == nil {
		return
	}
	walkPath := func(start game.Location, path []game.Location) {
		if p.Location() != start {
			queue.AddSteps(start)
		}
		for _, tile := range path {
			queue.AddSteps(tile)
		}
	}
	if p.Location().Y > shiloTombRocksMiddleY {
		if !s.quest.IsComplete(p) && !s.wearingBeads(p) {
			p.SendMessage("You can't bring yourself to climb down there without some protection.")
			return
		}
		// A walk down the rocks, not a teleport; the
		// transcript's lines follow.
		walkPath(shiloRocksTopTile, shiloRocksDownPath)
		scheduleLater(s.rt, len(shiloRocksDownPath)+1, func() {
			s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-climb-rocks")
		})
		return
	}
	walkPath(shiloRocksBottomTile, shiloRocksUpPath)
}

func (s *shiloVillage) handleTombExit(p *game.Player, clickType int) {
	if clickType == 2 {
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-search-tomb-exit")
		return
	}
	if p81Has(p, boneKeyItemID, 1) {
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-open-tomb-exit")
		return
	}
	p81Move(p, shiloTombExitTile)
}

func (s *shiloVillage) handleAncientMetalGate(event *plugins.ObjectInteractionEvent) {
	p, location := event.Player, event.Location
	inside := p.Location().Y > location.Y
	if s.wearingBeads(p) {
		s.advance(p, shiloStageEnteredBeads)
	}
	s.scene(p, rashiliyiaNPCID, "visiting-the-tomb-of-rashiliyia-open-ancient-metal-gate")
	destY := location.Y + 1
	if inside {
		destY = location.Y - 1
	}
	p81Move(p, game.Location{X: location.X, Y: destY, Z: location.Z})
}

func (s *shiloVillage) handleTombDoors(event *plugins.ObjectInteractionEvent) {
	p, location := event.Player, event.Location
	if event.ClickType == 2 {
		variant := "visiting-the-tomb-of-rashiliyia-search-tomb-doors-three-bones-put-in"
		switch s.bonesPlaced(p) {
		case 0:
			variant = "visiting-the-tomb-of-rashiliyia-search-tomb-doors-no-bones-put-in"
		case 1:
			variant = "visiting-the-tomb-of-rashiliyia-search-tomb-doors-one-bone-put-in"
		case 2:
			variant = "visiting-the-tomb-of-rashiliyia-search-tomb-doors-two-bones-put-in"
		}
		s.scene(p, trufitusShiloNPCID, variant)
		return
	}
	if s.quest.GetStage(p) < shiloStageUnlockedDoor {
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-open-tomb-doors-before-placing-bones")
		return
	}
	destY := location.Y - 1
	if p.Location().Y <= location.Y {
		destY = location.Y + 1
	}
	p81Move(p, game.Location{X: location.X, Y: destY, Z: location.Z})
}

func (s *shiloVillage) searchRashiliyiaDolmen(p *game.Player) {
	if s.quest.IsComplete(p) {
		s.scene(p, trufitusShiloNPCID, "post-quest-rashiliyia-s-tomb-look-at-or-search-tomb-dolmen")
		return
	}
	if s.mechTest(p, shiloMechDefeated3) {
		if !p81Has(p, rashiliyiaCorpseID, 1) && p81FreeSlots(p) > 0 {
			s.advance(p, shiloStageRetrievedCorpse)
			p81Give(p, rashiliyiaCorpseID, 1)
			s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-take-rashiliyia-corpse")
		}
		return
	}
	if s.nazastarool[p] != nil {
		p.SendMessage("The dolmen remains silent.")
		return
	}
	start := 0
	if s.mechTest(p, shiloMechDefeated1) {
		if s.mechTest(p, shiloMechDefeated2) {
			start = 2
		} else {
			start = 1
		}
	}
	s.startNazastaroolScene(p, start)
}

func (s *shiloVillage) startNazastaroolScene(p *game.Player, start int) {
	s.nazNarration[p] = start
	s.scene(p, nazastaroolForms[0], "visiting-the-tomb-of-rashiliyia-look-at-or-search-tomb-dolmen")
}

func (s *shiloVillage) spawnNazastarool(p *game.Player, index int) {
	if previous := s.nazastarool[p]; previous != nil && s.api != nil {
		s.api.RemoveNpc(previous)
	}
	pos := p.Location()
	if npc := p81SpawnOwner(s.api, nazastaroolForms[index],
		game.Location{X: pos.X + 1, Y: pos.Y, Z: pos.Z}, p); npc != nil {
		s.nazastarool[p] = npc
	}
}

// ---- item on object ----

func (s *shiloVillage) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	switch {
	case itemID == spadeItemID &&
		(objectID == moundOfEarthObjectID || fissureObjectIDs[objectID]):
		event.Handled = true
		s.digMound(p)
	case lightSourceItemIDs[itemID] && fissureObjectIDs[objectID]:
		event.Handled = true
		s.illuminateFissure(p, itemID)
	case itemID == ropeItemID && fissureObjectIDs[objectID]:
		event.Handled = true
		s.ropeFissure(p)
	case itemID == chiselItemID && objectID == strangeStoneObjectID:
		event.Handled = true
		s.cutPlaque(p)
	case itemID == boneKeyItemID &&
		(carvedDoorsObjectIDs[objectID] || hiddenTombDoorLocs[objectID]):
		state := s.tombDoorState(p)
		if hiddenTombDoorLocs[objectID] && state == tombDoorsHidden {
			return
		}
		event.Handled = true
		if state == tombDoorsOpen {
			p81Move(p, shiloRashTombTile)
		} else {
			s.unlockCarvedDoors(p)
		}
	case itemID == boneKeyItemID && tombExitObjectIDs[objectID]:
		event.Handled = true
		s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-use-bone-key-on-tomb-exit")
		p81Move(p, shiloTombExitTile)
	case itemID == bonesItemID && tombDoorObjectIDs[objectID]:
		event.Handled = true
		s.useBonesOnTombDoors(p)
	case itemID == rashiliyiaCorpseID && objectID == tombDolmenObjectID:
		event.Handled = true
		s.scene(p, rashiliyiaNPCID, "visiting-the-tomb-of-rashiliyia-using-rashiliyias-remains-on-the-dolmen")
	}
}

func (s *shiloVillage) digMound(p *game.Player) {
	if s.quest.GetStage(p) >= shiloStageDugMound {
		s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-use-spade-on-fissure")
		return
	}
	s.advance(p, shiloStageDugMound)
	s.ensureMoundObject(p)
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-use-spade-on-mound-of-earth")
}

func (s *shiloVillage) illuminateFissure(p *game.Player, itemID int) {
	if s.quest.GetStage(p) >= shiloStageLitMound {
		p.SendMessage("You have already seen inside the fissure.")
		return
	}
	if s.quest.GetStage(p) != shiloStageDugMound ||
		s.ownedMoundObject(p) == nil ||
		s.ownedMoundObject(p).ID() != fissureObjectID {
		return
	}
	variant := "visiting-ah-za-rhoon-use-lit-candle-on-fissure"
	if itemID == 32 { // lit black candle
		variant = "visiting-ah-za-rhoon-use-lit-black-candle-on-fissure"
	}
	s.scene(p, trufitusShiloNPCID, variant)
	s.pendingLight[p] = itemID
}

func (s *shiloVillage) ropeFissure(p *game.Player) {
	stage := s.quest.GetStage(p)
	if stage < shiloStageLitMound {
		p.SendMessage("It's too dark to clearly see where to fix that.")
		return
	}
	if stage >= shiloStageRopedMound {
		p.SendMessage("There is already a rope attached!")
		return
	}
	p81Delete(p, ropeItemID, 1)
	s.advance(p, shiloStageRopedMound)
	s.ensureMoundObject(p)
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-use-rope-on-fissure")
}

func (s *shiloVillage) cutPlaque(p *game.Player) {
	if p81Has(p, stonePlaqueItemID, 1) {
		p.SendMessage("It looks as if something has been cut from this stone.")
		return
	}
	p81Give(p, stonePlaqueItemID, 1)
	s.scene(p, trufitusShiloNPCID, "visiting-ah-za-rhoon-use-chisel-on-strange-looking-stone")
}

func (s *shiloVillage) unlockCarvedDoors(p *game.Player) {
	s.mechSet(p, shiloMechFoundBoneDoor, true)
	s.advance(p, shiloStageUnlockedTomb)
	s.syncTombDoors(p)
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-use-bone-key-on-carved-doors")
}

func (s *shiloVillage) useBonesOnTombDoors(p *game.Player) {
	placed := s.bonesPlaced(p)
	if placed >= 3 {
		s.scene(p, trufitusShiloNPCID, "post-quest-rashiliyia-s-tomb-using-bones-on-the-tomb-door")
		return
	}
	p.SetAttribute(shiloPendingBoneAttr, placed)
	s.setBonesPlaced(p, placed+1)
	p81Delete(p, bonesItemID, 1)
	if placed+1 == 3 {
		s.advance(p, shiloStageUnlockedDoor)
	}
	s.scene(p, trufitusShiloNPCID, "visiting-the-tomb-of-rashiliyia-using-bones-on-tomb-doors")
}

// ---- transcript actions / conditions / choices ----

func (s *shiloVillage) handleNazastaroolAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	start, ok := s.nazNarration[p]
	if !ok {
		return
	}
	switch event.StepID {
	case shiloNazSpawn1:
		event.Handled = true
		if start == 0 {
			s.spawnNazastarool(p, 0)
		}
	case shiloNazContinues1:
		event.Handled = true
		if start == 0 {
			event.End = true
		}
	case shiloNazDeath1:
		event.Handled = start != 1
	case shiloNazSpawn2:
		event.Handled = true
		if start == 1 {
			s.spawnNazastarool(p, 1)
		}
	case shiloNazContinues2:
		event.Handled = true
		if start <= 1 {
			event.End = true
		}
	case shiloNazDeath2:
		event.Handled = start != 2
	case shiloNazSpawn3:
		event.Handled = true
		if start == 2 {
			s.spawnNazastarool(p, 2)
		}
	case shiloNazContinues3:
		event.Handled = true
		if start <= 2 {
			event.End = true
		}
	case shiloNazVoice, shiloNazCorpse:
		if start != 3 {
			event.Handled = true
		}
	}
}

func (s *shiloVillage) handleNazastaroolLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	start, narrating := s.nazNarration[event.Player]
	if !narrating {
		return
	}
	text := event.Text
	if start >= 1 && strings.Contains(text, "I am Nazastarool! Prepare to die!") {
		event.Skip = true
		return
	}
	if start >= 2 && (strings.Contains(text, "Quake in fear, for I am reborn!") ||
		strings.Contains(text, "Your death will be swift.")) {
		event.Skip = true
		return
	}
	if start >= 3 && (strings.Contains(text, "Nazastarool returns with vengeance!") ||
		strings.Contains(text, "Soon you will serve Rashiliyia.")) {
		event.Skip = true
	}
}

func (s *shiloVillage) spawnUndead(p *game.Player, count int) {
	pos := p.Location()
	for i := 0; i < count; i++ {
		dx := -1
		if i%2 == 0 {
			dx = 1
		}
		dy := 0
		if i < 2 {
			dy = 1
		}
		if npc := p81SpawnOwner(s.api, undeadOneNPCID,
			game.Location{X: pos.X + dx, Y: pos.Y + dy, Z: pos.Z}, p); npc != nil {
			if coordinator := npc.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(3)
			}
		}
	}
}

func (s *shiloVillage) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case shiloMosolLeaves:
		// The transcript's "Mosol leaves you by the
		// gate": the player is inside the village,
		// Mosol is back out.
		p81Move(p, shiloVillageInside)
	case shiloActionWampum:
		if !p81Has(p, wampumBeltItemID, 1) {
			p81Give(p, wampumBeltItemID, 1)
		}
		event.Handled = true
	case shiloActionSpawnTwo:
		s.spawnUndead(p, 2)
		event.Handled = true
	case shiloActionEnterTemple:
		s.advance(p, shiloStageEnteredTemple)
		p81Move(p, shiloAhZaRhoonTile)
		event.Handled = true
	case shiloActionBoneShard:
		if !p81Has(p, boneShardItemID, 1) {
			p81Give(p, boneShardItemID, 1)
		}
		event.Handled = true
	case shiloActionSpawnUndead, shiloActionGateUndead:
		s.spawnUndead(p, 1+p81RandInt(3))
		event.Handled = true
	case shiloActionComplete:
		if !s.quest.IsComplete(p) {
			p81Delete(p, rashiliyiaCorpseID, 1)
			s.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	default:
		if text, isScroll := shiloScrolls[event.StepID]; isScroll {
			if event.StepID == shiloReadCrumpled {
				s.mechSet(p, shiloMechReadCrumpled, true)
			}
			event.Handled = true
			event.End = true
			// After the dialogue's own close, which
			// would shut it too.
			scheduleLater(s.rt, 1, func() { s.openScroll(p, text) })
			return
		}
		s.handleNazastaroolAction(event)
	}
}

func (s *shiloVillage) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == shiloWaterfallSuccess {
		s.advance(event.Player, shiloStageLeftTemple)
		p81Move(event.Player, shiloWaterfallExit)
		return
	}
	if event.StepID == shiloClimbSuccess {
		p81Move(event.Player, shiloClimbOutTile)
	}
}

// handleMosolFollow: Follow (op 1) on the finished-quest
// Mosol Rei: the transcript's Yes, without the questions.
func (s *shiloVillage) handleMosolFollow(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !s.quest.IsComplete(p) {
		return false
	}
	p.SendMessage("Mosol leads you into the village.")
	p.SendMessage("Mosol leaves you by the gate and walks back out into the jungle.")
	p81Move(p, shiloVillageInside)
	return true
}

// handleNazastaroolDrops: Rashiliyia's corpse is the
// ghost's drop only; the generated table gives all three
// forms the same row, and the corpse only appears once
// the third form is down.
func (s *shiloVillage) handleNazastaroolDrops(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil {
		return
	}
	if event.NpcID != nazastaroolForms[0] && event.NpcID != nazastaroolForms[1] {
		return
	}
	kept := event.Drops[:0]
	for _, drop := range event.Drops {
		if drop.ItemID != rashiliyiaCorpseID {
			kept = append(kept, drop)
		}
	}
	event.Drops = kept
}

func (s *shiloVillage) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == yanniNPCID {
		if sale, pending := s.pendingPrism[p]; pending {
			if strings.HasPrefix(event.Option, "Yes, I'll sell it for 5000") {
				delete(s.pendingPrism, p)
				if s.paidFor(p, sale.itemID, sale.slot, sale.item,
					yanniSales[sale.itemID].price) {
					p.SetAttribute(shiloPrismSoldAttr, 1)
					s.takeEveryPrism(p)
				}
			} else if strings.HasPrefix(event.Option, "No, I think I'll hold on it") {
				delete(s.pendingPrism, p)
			}
			return
		}
	}
	if event.NPCID != trufitusShiloNPCID {
		return
	}
	option := event.Option
	if pendingLight, ok := s.pendingLight[p]; ok {
		delete(s.pendingLight, p)
		if option == "Yes" &&
			s.quest.GetStage(p) == shiloStageDugMound &&
			s.ownedMoundObject(p) != nil &&
			s.ownedMoundObject(p).ID() == fissureObjectID &&
			p81Has(p, pendingLight, 1) {
			p81Delete(p, pendingLight, 1)
			s.advance(p, shiloStageLitMound)
		}
		return
	}
	if strings.Contains(option, "I can think of nothing nicer") {
		if p.Skills().CurrentLevel(game.SkillAgility) < 32 {
			p.SendMessage("You need an Agility level of at least 32 to squeeze in there.")
			return
		}
		s.advance(p, shiloStageEnteredBerv)
		p81Move(p, shiloBerviriusTile)
		return
	}
	if strings.Contains(option, "I'll wriggle through") {
		if p.Location().Y > 9344 {
			p81Move(p, shiloCaveInUpperTile)
		} else {
			p81Move(p, shiloCaveInLowerTile)
		}
	}
}

func (s *shiloVillage) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	index := -1
	for i, form := range nazastaroolForms {
		if event.NpcID == form {
			index = i
		}
	}
	if index == -1 || s.nazastarool[p] == nil {
		return
	}
	if s.quest.GetStage(p) < shiloStageUnlockedDoor || s.quest.IsComplete(p) {
		return
	}
	delete(s.nazastarool, p)
	switch index {
	case 0:
		s.mechSet(p, shiloMechDefeated1, true)
	case 1:
		s.mechSet(p, shiloMechDefeated2, true)
	case 2:
		s.mechSet(p, shiloMechDefeated3, true)
	}
	s.startNazastaroolScene(p, index+1)
}

func (s *shiloVillage) clearNazastarool(p *game.Player) {
	if npc := s.nazastarool[p]; npc != nil && s.api != nil {
		s.api.RemoveNpc(npc)
	}
	delete(s.nazastarool, p)
	delete(s.nazNarration, p)
}

func (s *shiloVillage) handleLogout(p *game.Player) {
	if p == nil {
		return
	}
	s.clearNazastarool(p)
	delete(s.pendingLight, p)
	delete(s.pendingPrism, p)
	delete(s.bridgeState, p)
	delete(s.bridgeTick, p)
	s.clearMoundObject(p)
}

func (s *shiloVillage) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	s.clearNazastarool(p)
	delete(s.pendingLight, p)
	s.ensureMoundObject(p)
	s.rt.refreshQuestList(p, false)
}

// ---- Cairn Isle bridge ----

// shiloBridgeChance is the Wiki's success chance for a
// skill chart: (1 + floor(low*(99-L)/98 + high*(L-1)/98
// + 0.5)) / 256.
func shiloBridgeChance(level int) float64 {
	chance := (1 + math.Floor((shiloBridgeLow*float64(99-level))/98+
		(shiloBridgeHigh*float64(level-1))/98+0.5)) / 256
	return min(chance, 1)
}

// rollOnBridge: a player on the Cairn Isle bridge rolls
// Agility every 20 ticks, and only after moving since
// the last roll (standing still would be an AFK farm).
// The last roll is kept until logout, not cleared on
// leaving, so stepping off and on does not pay. Success
// is the captured line and 10 XP; failure is three hits
// of floor(HP/11), the fall line and landing being
// upstream's own. The bridge tiles are x 2776-2781 on
// y 2979; only players standing there roll (the upstream
// Area process, ridden here on the player process tick).
func (s *shiloVillage) rollOnBridge(p *game.Player) {
	if p == nil {
		return
	}
	s.bridgeTick[p]++
	at := p.Location()
	if at.Z != 0 || at.Y != 2979 || at.X < 2776 || at.X > 2781 {
		return
	}
	if shiloObstacleBusy(p) {
		return
	}
	tick := s.bridgeTick[p]
	if last := s.bridgeState[p]; last != nil &&
		(tick-last.tick < shiloBridgeRerollTicks || last.x == at.X) {
		return
	}
	s.bridgeState[p] = &shiloBridgeState{tick: tick, x: at.X}
	if float64(p81RandInt(100000))/100000 <
		shiloBridgeChance(p.Skills().CurrentLevel(game.SkillAgility)) {
		p.SendMessage(shiloBridgeKeepBalance)
		p.Skills().AddExperiences(game.SkillAgility, shiloBridgeXP)
		return
	}
	hit := p.Skills().CurrentLevel(game.SkillHitpoints) / 11
	p.SendMessage(shiloBridgeFall)
	p81Move(p, shiloBridgeLanding)
	for i := 0; i < 3; i++ {
		scorpionSting(p, hit)
	}
}

// handleInterfaceClose: a closed chatbox cancels the
// pending light confirmation.
func (s *shiloVillage) handleInterfaceClose(payload any) {
	switch event := payload.(type) {
	case *plugins.InterfaceCloseEvent:
		if event != nil {
			delete(s.pendingLight, event.Player)
		}
	case plugins.InterfaceCloseEvent:
		delete(s.pendingLight, event.Player)
	}
}

func registerShiloVillage(rt *runtime, api *plugins.Api) *shiloVillage {
	s := &shiloVillage{
		rt: rt, api: api,
		nazastarool:  map[*game.Player]*game.NPC{},
		nazNarration: map[*game.Player]int{},
		pendingLight: map[*game.Player]int{},
		pendingPrism: map[*game.Player]pendingPrismSale{},
		moundObject:  map[*game.Player]*game.GameObject{},
		bridgeState:  map[*game.Player]*shiloBridgeState{},
		bridgeTick:   map[*game.Player]int64{},
	}
	api.PersistAttribute(shiloMechAttr, 0)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:             "shilo_village",
		Name:            "Shilo Village",
		VarpID:          shiloVarp,
		HasVarp:         true,
		StartedValue:    intPtr(shiloStageStarted),
		CompletionValue: intPtr(shiloStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 3875, Label: "Crafting"},
		},
		ScrollItemID: intPtr(beadsOfTheDeadItemID),
		OtherRewards: []string{"Access to Shilo Village"},
		BuildJournal: shiloJournal,
		OnReward:     shiloReward,
	})
	api.OnNpcInteraction("Trufitus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.handleTrufitusTalk,
	})
	// The cache's complete form of Mosol Rei (8696) has
	// Follow as its first option; we lead the player in.
	api.OnNpcInteraction("Mosol Rei", map[string]plugins.NpcInteractionHandler{
		"Follow": s.handleMosolFollow,
	})
	api.OnCustomEvent("npc-drops:roll", s.handleNazastaroolDrops)
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", s.handleCondition)
	api.OnCustomEvent("npc-dialogue:line", s.handleNazastaroolLine)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnCustomEvent("interface:close", s.handleInterfaceClose)
	noted := false
	api.OnItemOnNpc(s.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(s.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(s.handleItemAction)
	api.OnItemOnObject(s.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnBeforeObjectInteraction(s.handleVillageGate)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event != nil {
			s.rollOnBridge(event.Player)
		}
	})
	api.PersistAttribute(shiloPrismSoldAttr, 0)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.handleLogout(event.Player)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			s.handleLogin(event.Player)
		}
	})
	// After the login bootstrap, which clobbers shared
	// varps; 8180 shares 1785 with My Arm's quest.
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			s.syncTombDoors(p)
		}
	})
	return s
}
