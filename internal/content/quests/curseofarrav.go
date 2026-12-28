package quests

import (
	"math"
	"math/rand/v2"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Curse of Arrav (members), ported from
// CurseOfArrav.Quest.js (1,206 lines) plus
// coa/SpearTraps.CurseOfArrav.js (201 lines). The words
// come from the "The Curse of Arrav" transcript page; this
// file supplies the Elias White (12610) variant selector,
// the start hook, the prose-condition answers for the
// lever/key sequence, the skeleton loot, the canopic-jar
// chain, the fort/tapestry hand-in, the base infiltration,
// the heart cutscene that completes the quest, and the
// mastaba spear traps.
//
// Stages (varbit 11479 "coa", in varp 4498): 2 started,
// 4 entered the Uzer Mastaba, 6 first lever, 8 both
// levers, 10 golem guard defeated, 12 lower level, 14 jar
// (oil) found, 16 jar filled, 18 jar shown to Elias, 20
// Trollweiss tunnels, 30 climbed into the fort, 32 spoke
// to Arrav, 34 tapestry searched, 38 plans given, 42 Elias
// departs, 44 met Elias at the base, 46 code chest, 48
// vault metal doors, 50 grappled, 52 heart taken, 58
// complete (native varbit 60 at completion).
//
// Rewards: 2 QP, 40,000 Mining/Thieving/Agility XP,
// access to Zemouregal's Fort.
//
// Gaps (upstream's): the actionless placed levers
// (50203/50204) are replaced with the pull-able lever
// (50205) at startup/login, the tunnel Cave (55779) at the
// closed entrance (50583) and the base trapdoor (50141) at
// 50689; the floor-tile puzzle is not simulated and the
// rubble/sewer mazes are compressed (tunnel cave straight
// to the fort cellar, kitchen pipe straight to storage);
// the Arrav fight and vault-code interface are not
// fought/solved — the pedestal plays the taking-the-heart
// + escape transcript in one go; the pulled-lever model
// transforms are not simulated, only the real lever
// varbits (11481/11482) sent.

const (
	coaPage       = "The Curse of Arrav"
	coaStartHook  = "quest:the-curse-of-arrav:start"
	coaVarp       = 4498
	coaVarbit     = 11479
	coaLeverNorth = 11481
	coaLeverSouth = 11482

	coaStageStarted    = 2
	coaStageEntered    = 4
	coaStageOneLever   = 6
	coaStageDoorsOpen  = 8
	coaStageGolemDead  = 10
	coaStageLower      = 12
	coaStageJarTaken   = 14
	coaStageJarFilled  = 16
	coaStageJarShown   = 18
	coaStageTunnels    = 20
	coaStageFort       = 30
	coaStageArravMet   = 32
	coaStageTapestry   = 34
	coaStagePlansGiven = 38
	coaStageDeparts    = 42
	coaStageMetAtBase  = 44
	coaStageCodeKey    = 46
	coaStageMetalDoors = 48
	coaStageGrappled   = 50
	coaStageHeart      = 52
	coaStageComplete   = 58

	coaEliasNPC      = 12610
	coaArravNPC      = 14129
	coaGolemNPC      = 14125
	coaZemouregalNPC = 12614

	coaDwellberriesItem = 2126
	coaRingOfLifeItem   = 2570
	coaMastabaKeyItem   = 30308
	coaMastabaKey2Item  = 30309
	coaBasePlansItem    = 30310
	coaBaseKeyItem      = 30311
	coaJarOilItem       = 30312
	coaJarBerriesItem   = 30313
	coaJarFullItem      = 30314
	coaCodeKeyItem      = 30316
	coaDecoderItem      = 30317

	coaPlacedNorthLeverObj = 50203
	coaPlacedSouthLeverObj = 50204
	coaLeverObj            = 50205
	coaTunnelClosedObj     = 50583
	coaTrapdoorClosedObj   = 50689
	coaImposingDoorsObj    = 50211
	coaTunnelCaveObj       = 55779
	coaShelvesObj          = 55796
	coaFortStairsObj       = 50508
	coaFortDoorObj         = 50514
	coaTapestryObj         = 50516
	coaBaseGateObj         = 50537
	coaBaseInnerDoorObj    = 50529
	coaKitchenPipeObj      = 50523
	coaStorageChestObj     = 50530
	coaPedestalObj         = 50539
	coaHeartPedestalObj    = 50538
	coaTrapdoorOpenObj     = 50142
	coaTrapdoorReplaceObj  = 50141

	coaBitsAttr        = "quest.curse_of_arrav.bits"
	coaBitRecipe       = 1 << 3
	coaBitBaseKeyUsed  = 1 << 5
	coaBitTableNotes   = 1 << 6
	coaBitLeverNorth   = 1 << 7
	coaBitLeverSouth   = 1 << 8
	coaCrossingAttr    = "curse-of-arrav:spear-trap-crossing"
	coaEnteredFromAttr = "curse-of-arrav:spear-trap-entered-from"
)

var (
	coaSkeletonObjs = map[int]string{
		50348: "tomb-raiding-searching-the-skeleton-by-the-dais",
		50349: "tomb-raiding-searching-the-skeleton-by-the-entrance-of-the-room-with-the-boat",
		50350: "tomb-raiding-searching-the-south-skeleton-in-the-tunnel",
		50351: "tomb-raiding-searching-the-skeleton-south-of-the-boat",
		50352: "tomb-raiding-searching-the-north-skeleton-in-the-tunnel",
		50353: "tomb-raiding-searching-the-skeleton-by-the-boat",
	}
	coaMuralObjs = map[int]string{
		55787: "tomb-raiding-inspecting-the-east-mural",
		55790: "tomb-raiding-inspecting-the-south-mural",
		55793: "tomb-raiding-inspecting-the-west-mural",
	}
	coaStorageTables = map[int]bool{50532: true, 50533: true, 50534: true}
	coaMetalDoors    = map[int]bool{50517: true, 50518: true}
	coaGrapplePipes  = map[int]bool{50542: true, 50543: true}
	coaPageNPCs      = map[int]bool{
		coaEliasNPC: true, coaArravNPC: true, coaGolemNPC: true, coaZemouregalNPC: true,
	}

	coaBaseEliasTile   = game.Location{X: 3341, Y: 3516, Z: 0}
	coaOasisEliasTile  = game.Location{X: 3505, Y: 3037, Z: 0}
	coaFortArravTile   = game.Location{X: 2856, Y: 3871, Z: 0}
	coaGolemTile       = game.Location{X: 3865, Y: 4595, Z: 0}
	coaBaseLanding     = game.Location{X: 3560, Y: 4552, Z: 0}
	coaCellarLanding   = game.Location{X: 2811, Y: 10266, Z: 0}
	coaFortLanding     = game.Location{X: 2850, Y: 3871, Z: 0}
	coaStorageLanding  = game.Location{X: 3613, Y: 4568, Z: 0}
	coaGrappleLandingX = 3627
	coaMastabaZone     = &plugins.Zone{MinX: 3842, MaxX: 3900, MinY: 4547, MaxY: 4603, Levels: []int{0}}
	coaLowerTombZone   = &plugins.Zone{MinX: 3719, MaxX: 3900, MinY: 4674, MaxY: 4732, Levels: []int{0}}
	coaRequiredSkills  = []struct {
		skill, level int
		label        string
	}{
		{game.SkillMining, 64, "Mining"}, {game.SkillThieving, 62, "Thieving"},
		{game.SkillRanged, 62, "Ranged"}, {game.SkillAgility, 61, "Agility"},
		{game.SkillStrength, 58, "Strength"}, {game.SkillSlayer, 37, "Slayer"},
	}
	coaRequiredQuests = []struct{ key, name string }{
		{"defender_of_varrock", "Defender of Varrock"},
		{"troll_romance", "Troll Romance"},
	}
)

type curseOfArrav struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	worldReady    bool
	baseElias     map[*game.Player]*game.NPC
	leverContext  map[*game.Player]string
	random        func() float64
	crossingCycle map[*game.Player]int64
	cycle         func() int64
}

func (c *curseOfArrav) stage(p *game.Player) int { return c.quest.GetStage(p) }
func (c *curseOfArrav) bits(p *game.Player) int  { return p81Attr(p, coaBitsAttr) }
func (c *curseOfArrav) hasBit(p *game.Player, bit int) bool {
	return c.bits(p)&bit != 0
}
func (c *curseOfArrav) setBit(p *game.Player, bit int) {
	p.SetAttribute(coaBitsAttr, c.bits(p)|bit)
}
func (c *curseOfArrav) active(p *game.Player) bool {
	return c.stage(p) >= coaStageStarted && !c.quest.IsComplete(p)
}
func (c *curseOfArrav) ensureStage(p *game.Player, stage int) {
	if c.stage(p) < stage && !c.quest.IsComplete(p) {
		c.quest.SetStage(p, stage)
	}
}
func (c *curseOfArrav) play(p *game.Player, variant string) {
	c.rt.startTranscript(p, coaGolemNPC, coaPage, variant, nil)
}

// stepAcross mirrors the player to the first free tile on
// the far side of an object (upstream stepAcross).
func (c *curseOfArrav) stepAcross(p *game.Player, loc game.Location) bool {
	cur := p.Location()
	dx, dy := cur.X-loc.X, cur.Y-loc.Y
	blocked := func(x, y int) bool {
		return c.rt.clipping != nil && c.rt.clipping(x, y, cur.Z)&game.BlockedMask != 0
	}
	if coaAbs(dx) >= coaAbs(dy) {
		step := 1
		if dx >= 0 {
			step = -1
		}
		for n := 1; n <= 3; n++ {
			if !blocked(loc.X+step*n, cur.Y) {
				p81Move(p, game.Location{X: loc.X + step*n, Y: cur.Y, Z: cur.Z})
				return true
			}
		}
		return false
	}
	step := 1
	if dy >= 0 {
		step = -1
	}
	for n := 1; n <= 3; n++ {
		if !blocked(cur.X, loc.Y+step*n) {
			p81Move(p, game.Location{X: cur.X, Y: loc.Y + step*n, Z: cur.Z})
			return true
		}
	}
	return false
}

func coaAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// stepThrough mirrors the player one tile past a blocking
// object.
func (c *curseOfArrav) stepThrough(p *game.Player, loc game.Location) {
	cur := p.Location()
	dx, dy := cur.X-loc.X, cur.Y-loc.Y
	var dest game.Location
	if coaAbs(dx) >= coaAbs(dy) {
		step := -1
		if dx >= 0 {
			step = 1
		}
		dest = game.Location{X: loc.X - step, Y: loc.Y, Z: cur.Z}
	} else {
		step := -1
		if dy >= 0 {
			step = 1
		}
		dest = game.Location{X: loc.X, Y: loc.Y - step, Z: cur.Z}
	}
	p81Move(p, dest)
}

// ---- world install ----

func (c *curseOfArrav) replacePlaced(baseID int, loc game.Location, newID, typ, face int) {
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	if base := manager.Get(baseID, loc); base != nil {
		manager.Deregister(base, true)
	}
	manager.Register(game.NewGameObject(newID, loc, typ, face, nil), true)
}

func (c *curseOfArrav) spawnIfMissing(id int, tile game.Location) {
	if c.rt.npcsFunc != nil {
		for _, npc := range c.rt.npcsFunc() {
			if npc != nil && npc.ID == id {
				loc := npc.Location()
				if coaAbs(loc.X-tile.X) < 12 && coaAbs(loc.Y-tile.Y) < 12 {
					return
				}
			}
		}
	}
	if npc := c.api.SpawnNpc(id, tile, nil); npc != nil {
		if coord := npc.MovementCoordinator(); coord != nil {
			coord.SetRadius(0)
		}
	}
}

func (c *curseOfArrav) installWorld() {
	if c.worldReady {
		return
	}
	c.worldReady = true
	c.replacePlaced(coaPlacedNorthLeverObj, game.Location{X: 3894, Y: 4598, Z: 0}, coaLeverObj, 4, 2)
	c.replacePlaced(coaPlacedSouthLeverObj, game.Location{X: 3894, Y: 4553, Z: 0}, coaLeverObj, 4, 2)
	c.replacePlaced(coaTunnelClosedObj, game.Location{X: 2808, Y: 3860, Z: 0}, coaTunnelCaveObj, 10, 1)
	c.replacePlaced(coaTrapdoorClosedObj, game.Location{X: 3343, Y: 3515, Z: 0}, coaTrapdoorReplaceObj, 10, 1)
	c.spawnIfMissing(coaEliasNPC, coaOasisEliasTile)
	c.spawnIfMissing(coaArravNPC, coaFortArravTile)
	c.spawnIfMissing(coaGolemNPC, coaGolemTile)
}

// syncBaseElias: the base Elias exists only for players on
// the heist (stage 42+).
func (c *curseOfArrav) syncBaseElias(p *game.Player) {
	wanted := c.stage(p) >= coaStageDeparts && !c.quest.IsComplete(p)
	existing := c.baseElias[p]
	if wanted && existing == nil {
		if npc := p81SpawnOwner(c.api, coaEliasNPC, coaBaseEliasTile, p); npc != nil {
			c.baseElias[p] = npc
		}
		return
	}
	if !wanted && existing != nil {
		c.api.RemoveNpc(existing)
		delete(c.baseElias, p)
	}
}

func (c *curseOfArrav) sendLeverVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(coaLeverNorth, 2*boolInt(c.hasBit(p, coaBitLeverNorth)))
	sender.SendVarbit(coaLeverSouth, 2*boolInt(c.hasBit(p, coaBitLeverSouth)))
}

// ---- journal ----

func (c *curseOfArrav) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= coaStageComplete:
		return []string{
			"<str>I spoke to Elias White in the Uzer Oasis and agreed to help",
			"<str>free Arrav from Zemouregal by recovering his Heart.</str>",
			"<str>I prepared a Canopic Jar in the Uzer Mastaba and tracked",
			"<str>Arrav's Heart to Zemouregal's Base, where Elias and I",
			"<str>stole it back from under Zemouregal's nose.</str>",
			"<str>Elias took the Heart to research how to free Arrav, and",
			"<str>promised to contact me once he had made progress.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= coaStageMetAtBase:
		return []string{
			"<str>I spoke to Elias White in the Uzer Oasis and agreed to help</str>",
			"<str>free Arrav from Zemouregal by recovering his Heart.</str>",
			"<str>I prepared a Canopic Jar and followed the plans to</str>",
			"<str>Zemouregal's Base in Silvarea.</str>", "",
			"I infiltrated <col=800000>Zemouregal's Base</col> with <col=800000>Elias'</col> help.",
			"I should recover <col=800000>Arrav's Heart</col> from the vault.",
		}
	case stage >= coaStagePlansGiven:
		return []string{
			"<str>I recovered a Canopic Jar in the Uzer Mastaba and</str>",
			"<str>followed the plans from Zemouregal's Fort.</str>", "",
			"<col=800000>Elias</col> and I inspected the <col=800000>Plans</col> and formed a plan",
			"to steal <col=800000>Arrav's Heart</col>. I need insulated protection, a",
			"<col=800000>Crossbow</col>, a <col=800000>Grappling Hook</col>, the <col=800000>Canopic Jar</col> and the",
			"<col=800000>Base key</col>, then meet <col=800000>Elias</col> outside the base.",
		}
	case stage >= coaStageTapestry:
		return []string{
			"<str>I entered the tunnels from the peak of Trollweiss Mountain</str>",
			"<str>and found a way through them into Zemouregal's Fort.</str>", "",
			"Inside the <col=800000>Fort</col> I met <col=800000>Arrav</col>. Before he was called",
			"away, he directed me to the <col=800000>Plans</col> hidden behind the",
			"<col=800000>Tapestry</col>. I should take them to <col=800000>Elias</col>.",
		}
	case stage >= coaStageFort:
		return []string{
			"<str>I prepared a Canopic Jar from the Mastaba.</str>", "",
			"According to <col=800000>Elias'</col> contact, <col=800000>Zemouregal</col> was seen at a",
			"<col=800000>Fort</col> near <col=800000>Trollweiss Mountain</col>. I entered its tunnels",
			"and should explore the <col=800000>Fort</col>.",
		}
	case stage >= coaStageJarShown:
		return []string{
			"<str>Following Elias' suggestion, I entered the Mastaba in the</str>",
			"<str>Uzer Oasis and found how to preserve Arrav's Heart.</str>", "",
			"I showed the filled <col=800000>Canopic Jar</col> to <col=800000>Elias</col>. One of his",
			"contacts saw <col=800000>Zemouregal</col> entering a <col=800000>Fort</col> near",
			"<col=800000>Trollweiss Mountain</col>; I can reach it through tunnels on the peak.",
		}
	case stage >= coaStageJarFilled:
		return []string{
			"<str>I entered the Mastaba in the Uzer Oasis and found how to</str>",
			"<str>preserve Arrav's Heart.</str>", "",
			"I filled the <col=800000>Canopic Jar</col> with three <col=800000>Dwellberries</col> and a",
			"<col=800000>Ring of Life</col>. I should return to <col=800000>Elias</col> in the Uzer Oasis.",
		}
	case stage >= coaStageEntered:
		return []string{
			"<str>I spoke to Elias White in the Uzer Oasis. He asked for my</str>",
			"<str>help in freeing Arrav from Zemouregal by recovering his Heart.</str>", "",
			"Elias reckons the <col=800000>Mastaba</col> in the Uzer Oasis holds the",
			"knowledge to preserve the Heart. I should search it and find",
			"a way to keep the Heart beating.",
		}
	case stage >= coaStageStarted:
		return []string{
			"I spoke to <col=800000>Elias White</col> in the <col=800000>Uzer Oasis</col>. He asked",
			"for my help in freeing <col=800000>Arrav</col> from <col=800000>Zemouregal</col>.",
			"I should speak to him again and see how I can help.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Elias White</col> in the",
		"<col=800000>Uzer Oasis</col>.",
	}
}

// ---- dialogue ----

func (c *curseOfArrav) atBase(p *game.Player) bool {
	loc := p.Location()
	return coaAbs(loc.X-coaBaseEliasTile.X) <= 10 && coaAbs(loc.Y-coaBaseEliasTile.Y) <= 10
}

func (c *curseOfArrav) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != coaEliasNPC {
		return nil
	}
	p, stage := ctx.Player, c.stage(ctx.Player)
	variant := ""
	switch {
	case stage >= coaStageComplete:
		if c.atBase(p) {
			variant = "heart-heist-talking-to-elias-again"
		} else {
			variant = "fort-invasion-talking-to-elias-again"
		}
	case stage == 0:
		variant = "starting-the-quest"
	case stage < coaStageJarShown:
		if stage >= coaStageJarFilled && p81Has(p, coaJarFullItem, 1) {
			variant = "fort-invasion-talking-to-elias"
		} else {
			variant = "tomb-raiding-talking-to-elias-again"
		}
	case stage < coaStageTapestry:
		variant = "fort-invasion-talking-to-elias-again"
	case stage < coaStageDeparts:
		variant = "heart-heist-talking-to-elias"
	case c.atBase(p):
		if stage >= coaStageMetAtBase {
			variant = "heart-heist-talking-to-elias-again"
		} else {
			variant = "heart-heist-meeting-elias-at-the-base"
		}
	default:
		variant = "fort-invasion-talking-to-elias-again"
	}
	return plugins.DialogueVariantOnPage(coaPage, variant)
}

func (c *curseOfArrav) leverKeyed(p *game.Player, which string) bool {
	if which == "north" {
		return c.hasBit(p, coaBitLeverNorth)
	}
	return c.hasBit(p, coaBitLeverSouth)
}
func (c *curseOfArrav) pulledLevers(p *game.Player) int {
	n := 0
	if c.hasBit(p, coaBitLeverNorth) {
		n++
	}
	if c.hasBit(p, coaBitLeverSouth) {
		n++
	}
	return n
}
func (c *curseOfArrav) holdsAnyJar(p *game.Player) bool {
	return p81Has(p, coaJarOilItem, 1) || p81Has(p, coaJarBerriesItem, 1) || p81Has(p, coaJarFullItem, 1)
}

func (c *curseOfArrav) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, stage := event.Player, c.stage(event.Player)
	switch event.StepID {
	case "lVsGF3": // not entered tomb
		return p81Answer(stage < coaStageEntered)
	case "QXZXpt": // entered tomb, recipe not learned
		return p81Answer(stage >= coaStageEntered && !c.hasBit(p, coaBitRecipe))
	case "L54m1t": // learned recipe
		return p81Answer(c.hasBit(p, coaBitRecipe))
	case "qRYEJO": // jar empty
		return p81Answer(!p81Has(p, coaJarBerriesItem, 1) && !p81Has(p, coaJarFullItem, 1))
	case "2_tSJQ": // jar partial/full
		return p81Answer(p81Has(p, coaJarBerriesItem, 1) || p81Has(p, coaJarFullItem, 1))
	case "2cxLE0", "xQ4fBc", "_xW2b5", "Bc9dvD":
		which := c.leverContext[p]
		if which == "" {
			return nil
		}
		if event.StepID == "Bc9dvD" {
			return p81Answer(c.leverKeyed(p, which))
		}
		if c.leverKeyed(p, which) {
			return p81Answer(false)
		}
		needed, other := coaMastabaKeyItem, coaMastabaKey2Item
		if which != "north" {
			needed, other = other, needed
		}
		switch event.StepID {
		case "2cxLE0":
			return p81Answer(!p81Has(p, coaMastabaKeyItem, 1) && !p81Has(p, coaMastabaKey2Item, 1))
		case "xQ4fBc":
			return p81Answer(!p81Has(p, needed, 1) && p81Has(p, other, 1))
		default:
			return p81Answer(p81Has(p, needed, 1))
		}
	case "2yJM4V":
		return p81Answer(c.pulledLevers(p) == 0)
	case "5aaE38":
		return p81Answer(c.pulledLevers(p) == 1)
	case "T2jv3H":
		return p81Answer(p81FreeSlots(p) < 2)
	case "Tc9jJ8":
		return p81Answer(p81FreeSlots(p) >= 2)
	case "pKHmJR", "8K0dI7":
		return p81Answer(!p81Has(p, coaJarFullItem, 1))
	case "6bQt1o", "P9txhe":
		return p81Answer(p81Has(p, coaJarFullItem, 1))
	case "xAKtDX":
		return p81Answer(false)
	}
	return nil
}

func (c *curseOfArrav) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != coaStartHook || event.NPCID != coaEliasNPC {
		return
	}
	p := event.Player
	if c.stage(p) < coaStageStarted {
		missingSkill := false
		for _, req := range coaRequiredSkills {
			if p.Skills().MaxLevel(req.skill) < req.level {
				missingSkill = true
				p.SendMessage("You need a " + req.label + " level of at least " + itoa(req.level) + " to start this quest.")
			}
		}
		if missingSkill {
			event.End = true
			return
		}
		missingQuest := false
		for _, req := range coaRequiredQuests {
			if !k132aQuestComplete(c.rt, p, req.key) {
				missingQuest = true
				p.SendMessage("You must complete " + req.name + " to start this quest.")
			}
		}
		if missingQuest {
			event.End = true
			return
		}
	}
	c.ensureStage(p, coaStageStarted)
}

func (c *curseOfArrav) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil || event.NPCID != coaEliasNPC {
		return
	}
	if event.Option == "Ready when you are." {
		c.ensureStage(event.Player, coaStageMetAtBase)
	}
}

func (c *curseOfArrav) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != 0 && !coaPageNPCs[event.NPCID] {
		return
	}
	switch event.StepID {
	case "dXNfnD", "TfZ1WT": // lever pulls
		which := c.leverContext[p]
		if which == "" || c.leverKeyed(p, which) {
			return
		}
		keyID, bit, varbit := coaMastabaKeyItem, coaBitLeverNorth, coaLeverNorth
		if which != "north" {
			keyID, bit, varbit = coaMastabaKey2Item, coaBitLeverSouth, coaLeverSouth
		}
		if !p81Has(p, keyID, 1) {
			return
		}
		p81Delete(p, keyID, 1)
		c.setBit(p, bit)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(varbit, 2)
		}
		if c.pulledLevers(p) >= 2 {
			c.ensureStage(p, coaStageDoorsOpen)
		} else {
			c.ensureStage(p, coaStageOneLever)
		}
	case "rMlrad": // jar found
		if c.holdsAnyJar(p) {
			return
		}
		p81Give(p, coaJarOilItem, 1)
		c.ensureStage(p, coaStageJarTaken)
	case "BPu3RX": // recipe mural
		c.setBit(p, coaBitRecipe)
	case "uv7vDM": // jar shown
		c.ensureStage(p, coaStageJarShown)
	case "oRUl9x": // plans given
		p81Delete(p, coaBasePlansItem, 1)
		c.ensureStage(p, coaStagePlansGiven)
	case "Umb_at": // Elias departs
		c.ensureStage(p, coaStageDeparts)
		c.syncBaseElias(p)
	case "wLnYFS": // tapestry found
		if !c.hasBit(p, coaBitBaseKeyUsed) && !p81Has(p, coaBaseKeyItem, 1) {
			p81Give(p, coaBaseKeyItem, 1)
		}
		if !p81Has(p, coaBasePlansItem, 1) {
			p81Give(p, coaBasePlansItem, 1)
		}
		c.ensureStage(p, coaStageTapestry)
	case "Gkvvt9", "4QJiv7": // Elias gives a jar
		if !p81Has(p, coaJarFullItem, 1) {
			p81Give(p, coaJarFullItem, 1)
		}
	case "4cfDVS": // table notes
		c.setBit(p, coaBitTableNotes)
	case "g3M02d": // code key found
		if p81Has(p, coaCodeKeyItem, 1) {
			return
		}
		p81Give(p, coaCodeKeyItem, 1)
		c.ensureStage(p, coaStageCodeKey)
	case "zKzGTb": // quest complete
		event.Handled, event.End = true, true
		if !c.quest.IsComplete(p) && c.stage(p) >= coaStageHeart {
			c.quest.Complete(p, CompleteOptions{})
			c.syncBaseElias(p)
		}
	}
}

func (c *curseOfArrav) talkToArrav(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != coaArravNPC {
		return false
	}
	event.Handled = true
	if !c.active(event.Player) {
		return true
	}
	c.ensureStage(event.Player, coaStageArravMet)
	c.rt.startTranscript(event.Player, coaArravNPC, coaPage,
		"fort-invasion-talking-to-arrav-in-the-fort", event.NPC)
	return true
}

// ---- objects ----

func (c *curseOfArrav) hasRoom(p *game.Player) bool {
	if p81FreeSlots(p) > 0 {
		return true
	}
	p.SendMessage("You find something, but you don't have enough room to take it.")
	return false
}

func (c *curseOfArrav) defenderActive(p *game.Player) bool {
	// Defender of Varrock has its own key/dialogue/entry on
	// the shared trapdoor; fail closed to it while active.
	return k132aQuestStage(c.rt, p, "defender_of_varrock") >= 1 &&
		!k132aQuestComplete(c.rt, p, "defender_of_varrock")
}

func (c *curseOfArrav) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, loc := event.Player, event.Location
	claim := func() bool { event.Handled = true; return true }
	switch {
	case event.ObjectID == coaLeverObj:
		claim()
		if loc.Y >= 4570 {
			c.leverContext[p] = "north"
		} else {
			c.leverContext[p] = "south"
		}
		if c.active(p) && c.stage(p) >= coaStageEntered {
			c.play(p, "tomb-raiding-pulling-the-lever")
		}
		return true
	case coaSkeletonObjs[event.ObjectID] != "":
		claim()
		if !c.active(p) {
			return true
		}
		var keyItem int
		var lever string
		if event.ObjectID == 50350 {
			keyItem, lever = coaMastabaKeyItem, "north"
		} else if event.ObjectID == 50353 {
			keyItem, lever = coaMastabaKey2Item, "south"
		}
		if keyItem != 0 {
			if p81Has(p, keyItem, 1) || c.leverKeyed(p, lever) {
				p.SendMessage("You search the skeleton, but find nothing of interest.")
				return true
			}
			if !c.hasRoom(p) {
				return true
			}
			p81Give(p, keyItem, 1)
		}
		c.play(p, coaSkeletonObjs[event.ObjectID])
		return true
	case event.ObjectID == coaImposingDoorsObj:
		claim()
		if !c.active(p) {
			return true
		}
		if c.pulledLevers(p) >= 2 || c.quest.IsComplete(p) {
			c.stepAcross(p, loc)
		} else {
			c.play(p, "tomb-raiding-opening-the-imposing-stone-doors-without-pulling-the-levers")
		}
		return true
	case event.ObjectID == coaShelvesObj:
		claim()
		if !c.active(p) || c.stage(p) < coaStageLower {
			return true
		}
		if c.holdsAnyJar(p) {
			p.SendMessage("You search the shelves, but find nothing of interest.")
			return true
		}
		if c.hasRoom(p) {
			c.play(p, "tomb-raiding-searching-the-shelves")
		}
		return true
	case coaMuralObjs[event.ObjectID] != "":
		claim()
		if !c.active(p) {
			return true
		}
		if event.ObjectID == 55790 {
			c.setBit(p, coaBitRecipe)
		}
		c.play(p, coaMuralObjs[event.ObjectID])
		return true
	case event.ObjectID == coaFortDoorObj:
		claim()
		c.stepAcross(p, loc)
		return true
	case event.ObjectID == coaTapestryObj:
		claim()
		if c.active(p) && c.stage(p) >= coaStageArravMet && c.stage(p) < coaStageTapestry {
			c.play(p, "fort-invasion-searching-the-tapestry")
		}
		return true
	case event.ObjectID == coaBaseGateObj || event.ObjectID == coaBaseInnerDoorObj:
		claim()
		if !c.active(p) {
			return true
		}
		if !p81Has(p, coaBaseKeyItem, 1) && !c.hasBit(p, coaBitBaseKeyUsed) {
			c.play(p, "fort-invasion-attempting-to-open-the-south-or-west-doors-in-the-base")
			return true
		}
		if !c.hasBit(p, coaBitBaseKeyUsed) {
			c.setBit(p, coaBitBaseKeyUsed)
			p81Delete(p, coaBaseKeyItem, 1)
		}
		c.stepAcross(p, loc)
		return true
	case event.ObjectID == coaKitchenPipeObj:
		claim()
		if c.active(p) {
			p81Move(p, coaStorageLanding)
		}
		return true
	case coaStorageTables[event.ObjectID]:
		claim()
		if !c.active(p) {
			return true
		}
		if event.ObjectID == 50533 {
			if !p81Has(p, coaDecoderItem, 1) {
				p81Give(p, coaDecoderItem, 1)
			}
			c.play(p, "heart-heist-searching-the-west-table")
		} else if !c.hasBit(p, coaBitTableNotes) {
			c.play(p, "heart-heist-searching-the-east-table")
		}
		return true
	case event.ObjectID == coaStorageChestObj:
		claim()
		if c.active(p) && c.stage(p) >= coaStageMetAtBase &&
			!p81Has(p, coaCodeKeyItem, 1) && c.hasRoom(p) {
			c.play(p, "heart-heist-searching-the-chest")
		}
		return true
	case coaMetalDoors[event.ObjectID]:
		claim()
		if !c.active(p) {
			return true
		}
		c.openMetalDoors(loc)
		c.stepThrough(p, loc)
		c.ensureStage(p, coaStageMetalDoors)
		return true
	case coaGrapplePipes[event.ObjectID]:
		claim()
		if !c.active(p) {
			return true
		}
		x := coaStorageLanding.X
		if event.ObjectID == 50542 {
			x = coaGrappleLandingX
		}
		cur := p.Location()
		p81Move(p, game.Location{X: x, Y: cur.Y, Z: cur.Z})
		c.ensureStage(p, coaStageGrappled)
		return true
	case event.ObjectID == coaPedestalObj || event.ObjectID == coaHeartPedestalObj:
		claim()
		if !c.active(p) || c.stage(p) < coaStageMetAtBase {
			return true
		}
		c.ensureStage(p, coaStageHeart)
		c.playHeartCutscene(p)
		return true
	case event.ObjectID == coaTunnelCaveObj:
		claim()
		if !c.active(p) || c.stage(p) < coaStageJarShown {
			return true
		}
		c.ensureStage(p, coaStageTunnels)
		p81Move(p, coaCellarLanding)
		return true
	case event.ObjectID == coaTrapdoorReplaceObj:
		if c.defenderActive(p) {
			return false
		}
		claim()
		c.replacePlaced(coaTrapdoorReplaceObj, loc, coaTrapdoorOpenObj, 10, 1)
		return true
	case event.ObjectID == coaTrapdoorOpenObj:
		if c.defenderActive(p) {
			return false
		}
		claim()
		p81Move(p, coaBaseLanding)
		return true
	}
	return false
}

// openMetalDoors removes the two solid metal-door leaves
// around the clicked tile.
func (c *curseOfArrav) openMetalDoors(loc game.Location) {
	manager := c.api.GetObjectManager()
	if manager == nil {
		return
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			tile := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
			for id := range coaMetalDoors {
				if leaf := manager.Get(id, tile); leaf != nil {
					manager.Deregister(leaf, true)
				}
			}
		}
	}
}

func (c *curseOfArrav) playHeartCutscene(p *game.Player) {
	record := c.rt.transcriptRecord(coaPage)
	var ending []definition.DialogueStep
	if record != nil {
		ending = record.Variants["heart-heist-escaping-and-finishing-up"]
	}
	if len(ending) == 0 {
		c.rt.startTranscript(p, coaZemouregalNPC, coaPage, "heart-heist-taking-the-heart", nil)
		return
	}
	c.rt.startTranscriptSelect(p, coaZemouregalNPC, coaPage, "heart-heist-taking-the-heart", nil,
		func(taking []definition.DialogueStep) []definition.DialogueStep {
			return append(append([]definition.DialogueStep{}, taking...), ending...)
		})
}

func (c *curseOfArrav) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event.Player == nil || event.ObjectID != coaFortDoorObj {
		return
	}
	if c.active(event.Player) {
		c.stepThrough(event.Player, event.Location)
	}
}

func (c *curseOfArrav) handleClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request.Player == nil || request.ObjectID != coaFortStairsObj {
		return
	}
	request.Handled = true
	if !c.active(request.Player) {
		return
	}
	dest := coaFortLanding
	c.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
		Player: request.Player, ObjectID: request.ObjectID,
		Destination: &dest,
	})
	c.ensureStage(request.Player, coaStageFort)
}

// ---- items ----

func (c *curseOfArrav) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := func(a, b int) bool {
		return (event.UsedItemID == a && event.UsedWithItemID == b) ||
			(event.UsedItemID == b && event.UsedWithItemID == a)
	}
	switch {
	case pair(coaDwellberriesItem, coaJarOilItem):
		event.Handled = true
		if !c.active(p) || !p81Has(p, coaDwellberriesItem, 3) || !p81Has(p, coaJarOilItem, 1) {
			return
		}
		p81Delete(p, coaDwellberriesItem, 3)
		p81Delete(p, coaJarOilItem, 1)
		p81Give(p, coaJarBerriesItem, 1)
		c.play(p, "tomb-raiding-using-dwellberries-on-the-canopic-jar")
	case pair(coaRingOfLifeItem, coaJarBerriesItem):
		event.Handled = true
		if !c.active(p) || !p81Has(p, coaRingOfLifeItem, 1) || !p81Has(p, coaJarBerriesItem, 1) {
			return
		}
		p81Delete(p, coaRingOfLifeItem, 1)
		p81Delete(p, coaJarBerriesItem, 1)
		p81Give(p, coaJarFullItem, 1)
		c.ensureStage(p, coaStageJarFilled)
		c.play(p, "tomb-raiding-using-a-ring-of-life-on-the-canopic-jar")
	}
}

// ---- spear traps (SpearTraps.CurseOfArrav.js) ----

type coaCorridor struct {
	name                   string
	minX, maxX, minY, maxY int
	markings               [][2]int
}

var coaCorridors = []coaCorridor{
	{"south", 3891, 3892, 4552, 4553, [][2]int{{3891, 4553}, {3892, 4553}, {3891, 4551}, {3892, 4551}}},
	{"north", 3891, 3892, 4598, 4599, [][2]int{{3892, 4597}, {3891, 4597}, {3891, 4599}, {3892, 4599}}},
}

func coaCorridorAt(x, y, z int) *coaCorridor {
	if z != 0 {
		return nil
	}
	for i := range coaCorridors {
		c := &coaCorridors[i]
		if x >= c.minX && x <= c.maxX && y >= c.minY && y <= c.maxY {
			return c
		}
	}
	return nil
}
func coaCorridorOf(loc game.Location) *coaCorridor {
	if loc.Z != 0 {
		return nil
	}
	for i := range coaCorridors {
		c := &coaCorridors[i]
		if loc.X >= c.minX && loc.X <= c.maxX && loc.Y >= c.minY-1 && loc.Y <= c.maxY+1 {
			return c
		}
	}
	return nil
}

// coaDisableChance is the Wiki skilling chart (low 10,
// high 300 of 256, from 62; sure from 84).
func coaDisableChance(level int) float64 {
	if level < 62 {
		return 0
	}
	capped := min(99, level)
	v := (1 + math.Floor((10*float64(99-capped))/98+(300*float64(capped-1))/98+0.5)) / 256
	return math.Min(1, v)
}
func coaRollHit(random float64) int {
	return 1 + min(18, int(random*19))
}

func (c *curseOfArrav) nowCycle() int64 {
	if c.cycle != nil {
		return c.cycle()
	}
	if core := c.api.Core(); core != nil {
		return core.Cycle()
	}
	return 0
}

// crossingState reads the transient crossing attribute:
// "<corridor>:<cycle>:<on>".
func (c *curseOfArrav) crossing(p *game.Player) (string, bool) {
	raw, _ := p.GetAttribute(coaCrossingAttr).(string)
	if raw == "" {
		return "", false
	}
	var name string
	var on bool
	// Format written by searchMarkings/enterCorridor.
	parts := coaSplitColon(raw)
	if len(parts) != 3 {
		return "", false
	}
	name, on = parts[0], parts[2] == "1"
	if on || c.nowCycle()-c.crossingCycle[p] <= 2 {
		return name, true
	}
	p.SetAttribute(coaCrossingAttr, nil)
	return "", false
}
func coaSplitColon(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
func (c *curseOfArrav) setCrossing(p *game.Player, corridor string, on bool) {
	c.crossingCycle[p] = c.nowCycle()
	p.SetAttribute(coaCrossingAttr, corridor+":"+itoa(int(c.nowCycle()))+":"+itoa(boolInt(on)))
}

func coaFarSide(corridor *coaCorridor, at game.Location, enteredFrom string) game.Location {
	west := at.X < corridor.minX || (at.X <= corridor.maxX && enteredFrom == "west")
	x := corridor.minX - 1
	if west {
		x = corridor.maxX + 1
	}
	y := max(corridor.minY, min(corridor.maxY, at.Y))
	return game.Location{X: x, Y: y, Z: at.Z}
}

func (c *curseOfArrav) searchMarkings(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	corridor := coaCorridorOf(event.Location)
	if corridor == nil {
		return false
	}
	event.Handled = true
	if _, ok := c.crossing(p); ok {
		return true
	}
	level := p.Skills().CurrentLevel(game.SkillThieving)
	sender := p81SenderOf(p)
	if c.random() >= coaDisableChance(level) {
		p.SendMessage("You find a trap! You try to disable it, but fail to do so.")
		if sender != nil {
			sender.SendSound(4978, 255, 0)
		}
		return true
	}
	p.SendMessage("You find a trap, but you successfully manage to disable it.")
	if sender != nil {
		sender.SendSound(2387, 255, 0)
	}
	c.setCrossing(p, corridor.name, false)
	enteredFrom, _ := p.GetAttribute(coaEnteredFromAttr).(string)
	if queue := p.MovementQueue(); queue != nil {
		run := false
		queue.RequestWalk(coaFarSide(corridor, p.Location(), enteredFrom), &run)
	}
	return true
}

func (c *curseOfArrav) releaseSpears(p *game.Player, corridor *coaCorridor) {
	manager := c.api.GetObjectManager()
	viewers := append([]*game.Player{p}, p.LocalPlayers()...)
	for _, tile := range corridor.markings {
		loc := game.Location{X: tile[0], Y: tile[1], Z: 0}
		var marking plugins.GameObject
		if manager != nil {
			for _, obj := range manager.MapObjectsAt(loc) {
				marking = obj
				break
			}
		}
		if marking == nil {
			continue
		}
		for _, viewer := range viewers {
			if sender := p81SenderOf(viewer); sender != nil {
				sender.SendObjectAnimation(marking.ID(), loc.X, loc.Y, loc.Z,
					marking.Type(), marking.Face(), 459)
			}
		}
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(1394, 255, 0)
	}
}

func (c *curseOfArrav) setOffTrap(p *game.Player, corridor *coaCorridor) {
	c.rt.p81Later(p, 1, func() {
		at := p.Location()
		if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			coaCorridorAt(at.X, at.Y, at.Z) != corridor {
			return
		}
		p.SendMessage("You accidentally set off a trap!")
		p.ForceChat("Ouch!")
		c.releaseSpears(p, corridor)
		c.rt.p81Later(p, 1, func() {
			if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
				return
			}
			p.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(coaRollHit(c.random()), game.HitMaskRed)})
		})
	})
}

func (c *curseOfArrav) enterCorridor(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	at := p.Location()
	corridor := coaCorridorAt(at.X, at.Y, at.Z)
	if corridor == nil {
		return
	}
	side := "east"
	if at.X == corridor.minX {
		side = "west"
	}
	p.SetAttribute(coaEnteredFromAttr, side)
	if name, ok := c.crossing(p); ok && name == corridor.name {
		c.setCrossing(p, corridor.name, true)
		return
	}
	c.setOffTrap(p, corridor)
}
func (c *curseOfArrav) leaveCorridor(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	event.Player.SetAttribute(coaCrossingAttr, nil)
	event.Player.SetAttribute(coaEnteredFromAttr, nil)
}

// ---- login / zones / death ----

func (c *curseOfArrav) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	c.installWorld()
	c.rt.refreshQuestList(event.Player, false)
	c.sendLeverVarbits(event.Player)
	c.syncBaseElias(event.Player)
}
func (c *curseOfArrav) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if npc := c.baseElias[event.Player]; npc != nil {
		c.api.RemoveNpc(npc)
		delete(c.baseElias, event.Player)
	}
	delete(c.leverContext, event.Player)
}
func (c *curseOfArrav) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if ok && event.Player != nil && event.Key == "curse_of_arrav" {
		c.syncBaseElias(event.Player)
	}
}
func (c *curseOfArrav) handleMastabaEnter(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil && c.active(event.Player) &&
		c.stage(event.Player) >= coaStageStarted {
		c.ensureStage(event.Player, coaStageEntered)
	}
}
func (c *curseOfArrav) handleLowerEnter(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil && c.active(event.Player) &&
		c.stage(event.Player) >= coaStageGolemDead {
		c.ensureStage(event.Player, coaStageLower)
	}
}
func (c *curseOfArrav) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != coaGolemNPC || event.Killer == nil {
		return
	}
	if c.active(event.Killer) {
		c.ensureStage(event.Killer, coaStageGolemDead)
	}
}

func registerCurseOfArrav(rt *runtime, api *plugins.Api) *curseOfArrav {
	c := &curseOfArrav{
		rt: rt, api: api,
		baseElias:     map[*game.Player]*game.NPC{},
		leverContext:  map[*game.Player]string{},
		crossingCycle: map[*game.Player]int64{},
		random:        rand.Float64,
	}
	c.quest = rt.registerQuest(api, QuestDef{
		Key: "curse_of_arrav", Name: coaPage, VarpID: coaVarp, HasVarp: true,
		VarbitID: coaVarbit, HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= coaStageComplete {
				return 60
			}
			return stage
		},
		StartedValue: intPtr(coaStageStarted), CompletionValue: intPtr(coaStageComplete),
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: 40000, Label: "Mining"},
			{SkillID: game.SkillThieving, Amount: 40000, Label: "Thieving"},
			{SkillID: game.SkillAgility, Amount: 40000, Label: "Agility"},
		},
		OtherRewards: []string{"Access to Zemouregal's Fort"},
		BuildJournal: c.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillMining, 40000)
			p.Skills().AddExperiences(game.SkillThieving, 40000)
			p.Skills().AddExperiences(game.SkillAgility, 40000)
		},
	})
	api.PersistAttribute(coaBitsAttr)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { c.installWorld() })
	api.OnPlayerLogin(c.handleLogin)
	api.OnPlayerLogout(c.handleLogout)
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", c.handleHook)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", c.handleChoice)
	api.OnCustomEvent("quest:stage-changed", c.handleStageChanged)
	api.OnCustomEvent("door:toggle", c.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", c.handleClimb)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{"Talk-to": c.talkToArrav})
	api.OnNpcDeath(c.handleNpcDeath)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		c.handleObjectInteraction(event)
	})
	api.OnObjectInteractionNamed("Odd markings",
		map[string]plugins.ObjectInteractionHandler{"Search": c.searchMarkings})
	noted := false
	api.OnItemOnItem(c.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnZoneEnter(coaMastabaZone, c.handleMastabaEnter)
	api.OnZoneEnter(coaLowerTombZone, c.handleLowerEnter)
	for _, corridor := range coaCorridors {
		zone := &plugins.Zone{MinX: corridor.minX, MaxX: corridor.maxX,
			MinY: corridor.minY, MaxY: corridor.maxY, Levels: []int{0}}
		api.OnZoneEnter(zone, c.enterCorridor)
		api.OnZoneExit(zone, c.leaveCorridor)
	}
	return c
}
