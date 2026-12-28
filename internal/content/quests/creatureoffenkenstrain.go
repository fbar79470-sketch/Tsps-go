package quests

// Creature of Fenkenstrain (members).
//
// The words come from the "Creature of Fenkenstrain" transcript page (plus
// the "Gardener Ghost" and "Lord Rologarth" post-quest pages); this plugin
// supplies the variant selector for Dr Fenkenstrain, the Gardener Ghost and
// the creature, the prose-condition answers, the signpost start, the grave
// robbing (spade on the graves), the amulet/bookcase/cupboard/brush/
// conductor gameplay, the lightning repair, the monster spawn/death and the
// Ring of Charos ending.
//
// Saved gameplay stages (the legacy varp-399 route):
//   1 body parts, 2 sewing (needle + 5 thread), 3 conductor,
//   4 creature alive, 5 creature loose, 6 creature convinced, 7 complete.
// Cache-241 progress is FENK_QUEST varbit 13715, with completion at 9.
// Per-part found/given, sewing, and clock/star/follow/mould bits are kept
// in persisted "quest.creature_of_fenkenstrain.*" attributes.
//
// Gaps (upstream's, kept): doors/ladders/travel are not simulated (the
// star-locked easternmost memorial is the only cave entrance); the
// Gardener Ghost does not physically follow the player, but digging his
// grave in the Haunted Woods still yields the head; the costume-needle
// branch and the letter's readable text are not reproduced; and the ground
// pickled brain is not removed after purchase. Dr Fenkenstrain and the
// Gardener Ghost are the world's multi-NPC spawns (2014 and 2013), which
// resolve to 1269 and 1272 for interactions; only the loose monster is
// spawned owner-only.

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	cfPage = "Creature of Fenkenstrain"

	cfDrFenkenstrainNPC = 1269
	cfMonsterNPC        = 1270
	cfLordRologarthNPC  = 1271
	cfGardenerGhostNPC  = 1272
	cfRoavarNPC         = 6527

	cfVarp   = 3403 // parent of cache-241 FENK_QUEST
	cfVarbit = 13715

	cfStageBodyParts     = 1
	cfStageSewing        = 2
	cfStageConductor     = 3
	cfStageCreatureAlive = 4
	cfStageCreatureLoose = 5
	cfStageConvinced     = 6
	cfStageComplete      = 7

	cfStarAmulet       = 4183
	cfCavernKey        = 4184
	cfTowerKey         = 4185
	cfShedKey          = 4186
	cfMarbleAmulet     = 4187
	cfObsidianAmulet   = 4188
	cfGardenCane       = 4189
	cfGardenBrush      = 4190
	cfExtendedBrush    = 4191
	cfExtendedBrush2   = 4192
	cfExtendedBrush3   = 4193
	cfTorso            = 4194
	cfArms             = 4195
	cfLegs             = 4196
	cfDecapitatedHead  = 4197
	cfDecapitatedHead2 = 4198 // head with brain
	cfPickledBrain     = 4199
	cfConductorMould   = 4200
	cfConductor        = 4201
	cfRingOfCharos     = 4202
	cfLetter           = 4204
	cfNeedle           = 1733
	cfThread           = 1734
	cfBronzeWire       = 1794
	cfSilverBar        = 2355
	cfCoins            = 995

	cfSignpostObject = 5164
	cfClockObject    = 5161
	cfBookcaseObject = 5166
	cfMemorialObject = 5167
	cfPileOfCanes    = 5158

	cfStartHook = "quest:creature-of-fenkenstrain:start"

	cfPartsFoundAttr = "quest.creature_of_fenkenstrain.parts_found"
	cfPartsGivenAttr = "quest.creature_of_fenkenstrain.parts_given"
	cfSewingAttr     = "quest.creature_of_fenkenstrain.sewing"
	cfFlagsAttr      = "quest.creature_of_fenkenstrain.flags"

	cfFlagClockWound        = 1
	cfFlagStarInserted      = 2
	cfFlagGardenerFollowing = 4
	cfFlagMouldTaken        = 8
)

var (
	cfGhostspeakAmulets = map[int]bool{552: true, 4250: true}
	cfSpades            = map[int]bool{952: true, 953: true}
	cfBrushItems        = map[int]bool{cfGardenBrush: true, cfExtendedBrush: true, cfExtendedBrush2: true, cfExtendedBrush3: true}
	cfNextBrush         = map[int]int{cfGardenBrush: cfExtendedBrush, cfExtendedBrush: cfExtendedBrush2, cfExtendedBrush2: cfExtendedBrush3}
	cfExperimentNPCs    = map[int]bool{1273: true, 1274: true, 1275: true}
	cfGraveObjects      = map[int]bool{5168: true, 5169: true}
	cfCupboardObjects   = map[int]bool{5156: true, 5157: true}
	cfChestObjects      = map[int]bool{5162: true, 5163: true}
	cfConductorObjects  = map[int]bool{5176: true, 5177: true}
	cfFireplaceObjects  = map[int]bool{5165: true, 5178: true, 5179: true}

	cfPartConditions = map[string]struct {
		bit    int
		itemID int
	}{
		"DCVR7X": {1, cfDecapitatedHead2},
		"3GHXfa": {2, cfTorso},
		"C8FP_Z": {4, cfArms},
		"lEsF5c": {8, cfLegs},
	}
	cfGardenerReturnActions = map[string]bool{"O1bfvN": true, "lJLMRR": true, "zfyEVH": true}
)

// Grave dig rewards, keyed by the grave objects' own tiles.
var cfGraveParts = []struct {
	x, y    int
	bit     int
	itemID  int
	message string
}{
	{3502, 3576, 2, cfTorso, "... and you unearth a torso."},
	{3504, 3577, 4, cfArms, "... and you unearth a pair of arms."},
	{3506, 3576, 8, cfLegs, "... and you unearth a pair of legs."},
	{3608, 3491, 1, cfDecapitatedHead, "... and you unearth a decapitated head."},
}

// Inscriptions keyed by the gravestone tile (reference data).
var cfGraveNames = []struct {
	x, y int
	name string
}{
	{3608, 3491, "Ed Lestwit"},
	{3594, 3491, "Isla Skye"},
	{3596, 3479, "Kandik Kludge"},
	{3588, 3472, "Jayna Harrow"},
	{3604, 3466, "Korvic Frey"},
	{3608, 3466, "Marcus Harrow"},
	{3619, 3469, "Anton Hayes"},
	{3616, 3478, "Serra Alcanthric"},
	{3631, 3476, "Petrik Corbo"},
	{3639, 3470, "Jayna Corbo"},
	{3629, 3483, "Eryn Treforest"},
	{3634, 3503, "Domin O'Raleigh"},
	{3626, 3495, "Callum Elding"},
	{3593, 3509, "Elena Frey"},
	{3585, 3497, "Marabella Kludge"},
	{3502, 3576, "Rolomere, 14th Lord of the North Coast"},
	{3504, 3577, "Rolovanne, 13th Lord of the North Coast"},
	{3506, 3576, "Rologray, 12th Lord of the North Coast"},
	{3542, 3486, "Unknown"},
	{3541, 3471, "Unknown"},
	{3572, 3527, "Unknown"},
	{3576, 3526, "Unknown"},
}

type creatureOfFenkenstrainQuest struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	monster map[*game.Player]*game.NPC
}

func cfAt(loc game.Location, x, y, radius int) bool {
	return absInt(loc.X-x) <= radius && absInt(loc.Y-y) <= radius
}

func (c *creatureOfFenkenstrainQuest) hasBit(p *game.Player, attr string, bit int) bool {
	return p81Attr(p, attr)&bit != 0
}

func (c *creatureOfFenkenstrainQuest) setBit(p *game.Player, attr string, bit int) {
	p.SetAttribute(attr, p81Attr(p, attr)|bit)
}

func (c *creatureOfFenkenstrainQuest) hasFlag(p *game.Player, flag int) bool {
	return c.hasBit(p, cfFlagsAttr, flag)
}

func (c *creatureOfFenkenstrainQuest) setFlag(p *game.Player, flag int) {
	c.setBit(p, cfFlagsAttr, flag)
}

func (c *creatureOfFenkenstrainQuest) partFound(p *game.Player, bit int) bool {
	return c.hasBit(p, cfPartsFoundAttr, bit) || c.hasBit(p, cfPartsGivenAttr, bit)
}

func (c *creatureOfFenkenstrainQuest) allPartsGiven(p *game.Player) bool {
	return p81Attr(p, cfPartsGivenAttr)&0xf == 0xf
}

func (c *creatureOfFenkenstrainQuest) needleGiven(p *game.Player) bool {
	return p81Attr(p, cfSewingAttr)&1 != 0
}

func (c *creatureOfFenkenstrainQuest) threadsGiven(p *game.Player) int {
	return p81Attr(p, cfSewingAttr) >> 1
}

func (c *creatureOfFenkenstrainQuest) addThreads(p *game.Player, amount int) {
	value := p81Attr(p, cfSewingAttr)
	needle := value & 1
	threads := (value >> 1) + amount
	if threads > 5 {
		threads = 5
	}
	p.SetAttribute(cfSewingAttr, needle|(threads<<1))
}

func cfWearingGhostspeak(p *game.Player) bool {
	return cfGhostspeakAmulets[p.Equipment().ItemAt(game.AmuletSlot).ID()]
}

func (c *creatureOfFenkenstrainQuest) journalPart(p *game.Player, bit int, label string) string {
	if c.partFound(p, bit) {
		return "<str>" + label + "</str>"
	}
	return label
}

func (c *creatureOfFenkenstrainQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= cfStageComplete {
		return []string{
			"<str>Dr Fenkenstrain hired me to assemble a creature from the</str>",
			"<str>bodies in the Morytanian graves.</str>",
			"<str>I repaired the lightning conductor and the creature was</str>",
			"<str>brought to life, but it turned on its maker.</str>",
			"<str>I stole the Ring of Charos and ended his experiments.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= cfStageConvinced {
		return []string{
			"<str>The creature told me the truth about Fenkenstrain.</str>",
			"",
			"I must take the <col=800000>Ring of Charos</col> from",
			"<col=800000>Dr Fenkenstrain</col> to stop his experiments.",
		}
	}
	if stage >= cfStageCreatureLoose {
		return []string{
			"<str>I repaired the lightning conductor and the creature came alive.</str>",
			"",
			"Fenkenstrain says the creature is loose in the tower.",
			"I should deal with it - and take the fight out of it.",
		}
	}
	if stage >= cfStageCreatureAlive {
		return []string{
			"<str>Fenkenstrain sewed the body parts together and the creature</str>",
			"<str>was brought to life by the lightning.</str>",
			"",
			"I should speak to <col=800000>Dr Fenkenstrain</col>.",
		}
	}
	if stage >= cfStageConductor {
		return []string{
			"<str>The body is sewn and waiting for the spark of life.</str>",
			"",
			"I need to repair the <col=800000>lightning conductor</col> on the",
			"balcony above the castle. A conductor can be cast from a",
			"<col=800000>silver bar</col> with the conductor mould.",
			"The mould can be brushed out of a chimney with an",
			"<col=800000>extended brush</col>.",
		}
	}
	if stage >= cfStageSewing {
		lines := []string{
			"<str>I gave Fenkenstrain the body parts.</str>",
			"",
			"He needs a <col=800000>needle</col> and <col=800000>5 lots of thread</col>",
			"to sew the parts together.",
		}
		if c.needleGiven(p) {
			lines = append(lines, "<str>I have given him the needle.</str>")
		} else {
			lines = append(lines, "I still need the needle.")
		}
		threads := c.threadsGiven(p)
		if threads >= 5 {
			lines = append(lines, "<str>I have given him all 5 lots of thread.</str>")
		} else {
			lines = append(lines, "I have given him "+itoa(threads)+", and need "+itoa(5-threads)+" more.")
		}
		return lines
	}
	if stage >= cfStageBodyParts {
		return []string{
			"<str>I offered my grave-digging service to Dr Fenkenstrain, who</str>",
			"<str>wants body parts for a creature he plans to bring to life.</str>",
			"",
			"I need to dig up:",
			c.journalPart(p, 2, "a torso"),
			c.journalPart(p, 4, "a pair of arms"),
			c.journalPart(p, 8, "a pair of legs"),
			c.journalPart(p, 1, "a head"),
		}
	}
	return []string{
		"I can start this quest by reading the <col=800000>signpost</col> in",
		"the centre of <col=800000>Canifis</col>, or by speaking to",
		"<col=800000>Dr Fenkenstrain</col> in the castle to the north-east.",
		"",
		"I must be able to defeat a <col=800000>level 51 monster</col>.",
		"Requirements: 20 Crafting, 25 Thieving,",
		"<col=800000>Priest in Peril</col> and <col=800000>The Restless Ghost</col>.",
	}
}

/** Which transcript variant each speaker plays, by quest stage. */
func (c *creatureOfFenkenstrainQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := c.quest.GetStage(p)
	switch ctx.NpcID {
	case cfDrFenkenstrainNPC:
		if stage >= cfStageComplete {
			return p81Variant(cfPage, "post-quest-dialogue-dr-fenkenstrain")
		}
		if stage >= cfStageConvinced {
			return p81Variant(cfPage, "convincing-dr-fenkenstrain-to-stop-his-experiments")
		}
		if stage >= cfStageCreatureAlive {
			// The post-repair conversation sends the player to destroy the
			// creature in the tower and hands over the tower key (no action
			// id in the dump).
			if stage < cfStageCreatureLoose {
				c.quest.SetStage(p, cfStageCreatureLoose)
				if !p81Has(p, cfTowerKey, 1) {
					p81Give(p, cfTowerKey, 1)
				}
				c.ensureMonster(p)
			}
			return p81Variant(cfPage, "talking-to-dr-fenkenstrain-after-using-the-conductor")
		}
		if stage >= cfStageConductor {
			return p81Variant(cfPage, "talking-to-dr-fenkenstrain-with-the-body-parts-talking-to-dr-fenkenstrain-again-after-sewing-the-body-parts-together")
		}
		if stage >= cfStageSewing {
			return p81Variant(cfPage, "talking-to-dr-fenkenstrain-with-the-body-parts-talking-to-dr-fenkenstrain-again")
		}
		if stage >= cfStageBodyParts {
			carryingPart := p81Has(p, cfDecapitatedHead2, 1) || p81Has(p, cfTorso, 1) || p81Has(p, cfArms, 1) || p81Has(p, cfLegs, 1)
			if carryingPart || c.allPartsGiven(p) {
				return p81Variant(cfPage, "talking-to-dr-fenkenstrain-with-the-body-parts")
			}
			return p81Variant(cfPage, "dr-fenkenstrain-talking-to-dr-fenkenstrain-talking-to-dr-fenkenstrain-again")
		}
		return p81Variant(cfPage, "dr-fenkenstrain-talking-to-dr-fenkenstrain")
	case cfMonsterNPC:
		if stage == cfStageCreatureLoose {
			// First conversation sobers the creature and moves the quest on.
			c.quest.SetStage(p, cfStageConvinced)
			c.removeMonster(p)
			return p81Variant(cfPage, "talking-to-the-creature-of-fenkenstrain")
		}
		if stage == cfStageConvinced {
			return p81Variant(cfPage, "talking-to-the-creature-of-fenkenstrain-talking-to-the-creature-of-fenkenstrain-again")
		}
		return nil
	case cfLordRologarthNPC:
		if stage >= cfStageComplete {
			return p81Variant("Lord Rologarth", "after-creature-of-fenkenstrain")
		}
		return nil
	case cfGardenerGhostNPC:
		if stage >= cfStageComplete {
			return p81Variant("Gardener Ghost", "after-creature-of-fenkenstrain")
		}
		if stage >= cfStageCreatureAlive {
			return p81Variant(cfPage, "talking-to-the-gardener-ghost-after-using-the-conductor")
		}
		if stage >= cfStageSewing {
			return p81Variant(cfPage, "getting-help-from-the-gardener-ghost")
		}
		if stage >= cfStageBodyParts {
			return p81Variant(cfPage, "decapitated-head-talking-to-the-gardener-ghost")
		}
		return nil
	}
	return nil
}

/** Answer the page's prose conditions (nil for the ones we do not own). */
func (c *creatureOfFenkenstrainQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	value := strings.ToLower(event.Text)
	has := func(itemID int) bool { return p81Has(p, itemID, 1) }
	if strings.Contains(value, "not wearing the amulet of ghostspeak") || strings.Contains(value, "not wearing the ghostspeak amulet") {
		return p81Answer(!cfWearingGhostspeak(p))
	}
	if strings.Contains(value, "wearing the amulet of ghostspeak") || strings.Contains(value, "wearing the ghostspeak amulet") {
		return p81Answer(cfWearingGhostspeak(p))
	}
	if strings.Contains(value, "reads the signpost") {
		return p81Answer(true)
	}
	if strings.Contains(value, "already found the head") {
		return p81Answer(has(cfDecapitatedHead) || has(cfDecapitatedHead2) || c.partFound(p, 1))
	}
	if strings.Contains(value, "does not have the head") {
		return p81Answer(!c.partFound(p, 1))
	}
	if strings.Contains(value, "gardener was following the player") {
		return p81Answer(c.hasFlag(p, cfFlagGardenerFollowing))
	}

	// Body-part hand-in (the first matching part is the one given this time).
	if strings.Contains(value, "brought all parts to dr fenkenstrain") {
		return p81Answer(c.allPartsGiven(p))
	}
	if strings.Contains(value, "has the decapitated head with the brain") {
		return p81Answer(has(cfDecapitatedHead2))
	}
	if strings.Contains(value, "has the torso") {
		return p81Answer(has(cfTorso))
	}
	if strings.Contains(value, "has the arms") {
		return p81Answer(has(cfArms))
	}
	if strings.Contains(value, "has the legs") {
		return p81Answer(has(cfLegs))
	}

	// Needle and thread.
	hasNeedle := has(cfNeedle)
	hasThread := has(cfThread)
	if strings.Contains(value, "does not have either the needle or five thread") {
		return p81Answer(!hasNeedle && !hasThread && !c.needleGiven(p) && c.threadsGiven(p) == 0)
	}
	if strings.Contains(value, "has a costume needle") {
		return p81Answer(false)
	}
	if strings.Contains(value, "only has a needle in their inventory") {
		return p81Answer(!c.needleGiven(p) && hasNeedle && !hasThread)
	}
	if strings.Contains(value, "only has 1-5 thread in their inventory") {
		completing := c.needleGiven(p) && c.threadsGiven(p)+p.Inventory().GetAmount(cfThread) >= 5
		return p81Answer(!hasNeedle && hasThread && !completing)
	}
	if strings.Contains(value, "only brought the needle and speaks to him again") {
		return p81Answer(c.needleGiven(p) && c.threadsGiven(p) < 5 && !hasThread && !hasNeedle)
	}
	if strings.Contains(value, "only brought the thread and speaks to him again") {
		return p81Answer(!c.needleGiven(p) && c.threadsGiven(p) > 0 && !hasThread && !hasNeedle)
	}
	if strings.Contains(value, "brought the needle and five thread to dr fenkenstrain") {
		return p81Answer((hasNeedle || c.needleGiven(p)) &&
			c.threadsGiven(p)+p.Inventory().GetAmount(cfThread) >= 5)
	}

	// Pickled brain and the decapitated head.
	coins := p.Inventory().GetAmount(cfCoins)
	if strings.Contains(value, "attempts to pick up the pickled brain") {
		return p81Answer(!has(cfPickledBrain) && !has(cfDecapitatedHead2))
	}
	if strings.Contains(value, "attempts to take the pickled brain whilst having one") {
		return p81Answer(has(cfPickledBrain) || has(cfDecapitatedHead2))
	}
	if strings.Contains(value, "does not have 50 coins") {
		return p81Answer(coins < 50)
	}
	if strings.Contains(value, "has 50 coins") {
		return p81Answer(coins >= 50)
	}
	if strings.Contains(value, "uses the decapitated head on the brain") {
		return p81Answer(false)
	}

	// Amulets.
	if strings.Contains(value, "does not have the marble amulet") {
		return p81Answer(!has(cfMarbleAmulet) && !has(cfStarAmulet))
	}
	if strings.Contains(value, "marble or star amulet is in the player's inventory") {
		return p81Answer(has(cfMarbleAmulet) || has(cfStarAmulet))
	}
	if strings.Contains(value, "without the obsidian amulet") {
		return p81Answer(!has(cfObsidianAmulet) && !has(cfStarAmulet))
	}
	if strings.Contains(value, "obsidian or star amulet is in the backpack") {
		return p81Answer(has(cfObsidianAmulet) || has(cfStarAmulet))
	}
	if strings.Contains(value, "combines the marble and obsidian amulets") {
		return p81Answer(false)
	}
	if strings.Contains(value, "pickpockets dr fenkenstrain") {
		return p81Answer(true)
	}
	return nil
}

func (c *creatureOfFenkenstrainQuest) startQuest(p *game.Player) {
	if c.quest.GetStage(p) != 0 {
		return
	}
	missingSkills := []struct {
		skill int
		level int
		label string
	}{
		{game.SkillCrafting, 20, "Crafting"},
		{game.SkillThieving, 25, "Thieving"},
	}
	blocked := false
	for _, requirement := range missingSkills {
		if p.Skills().MaxLevel(requirement.skill) < requirement.level {
			p.SendMessage("You need a " + requirement.label + " level of at least " + itoa(requirement.level) + " to start this quest.")
			blocked = true
		}
	}
	if blocked {
		return
	}
	for _, requirement := range []struct{ key, name string }{
		{"priest_in_peril", "Priest in Peril"},
		{"the_restless_ghost", "The Restless Ghost"},
	} {
		if !k132aQuestComplete(c.rt, p, requirement.key) {
			p.SendMessage("You must complete " + requirement.name + " to start this quest.")
			blocked = true
		}
	}
	if blocked {
		return
	}
	c.quest.SetStage(p, cfStageBodyParts)
}

func (c *creatureOfFenkenstrainQuest) handleHook(event *game.NpcDialogueHookEvent) {
	if event.Hook != cfStartHook {
		return
	}
	if event.NPCID != cfDrFenkenstrainNPC && event.NPCID != cfGardenerGhostNPC {
		return
	}
	c.startQuest(event.Player)
}

/** The grave-digging interview branch starts the quest (no hook slug in the dump). */
func (c *creatureOfFenkenstrainQuest) handleChoice(event *game.NpcDialogueChoiceEvent) {
	if event.NPCID != cfDrFenkenstrainNPC {
		return
	}
	if c.quest.GetStage(event.Player) != 0 {
		return
	}
	if event.Option == "Grave-digging." {
		c.startQuest(event.Player)
	}
}

/** Handing a body part over when its condition branch is chosen. */
func (c *creatureOfFenkenstrainQuest) handleCondition(event *game.NpcDialogueConditionEvent) {
	p := event.Player
	if event.NPCID != cfDrFenkenstrainNPC {
		return
	}
	switch event.StepID {
	case "5WlRUO": // all parts
		if c.allPartsGiven(p) && c.quest.GetStage(p) == cfStageBodyParts {
			c.quest.SetStage(p, cfStageSewing)
		}
		return
	case "_AO8vg": // sewing complete
		if p81Has(p, cfNeedle, 1) {
			p81Delete(p, cfNeedle, 1)
		}
		thread := p.Inventory().GetAmount(cfThread)
		if thread > 5 {
			thread = 5
		}
		if thread > 0 {
			p81Delete(p, cfThread, thread)
		}
		if c.quest.GetStage(p) == cfStageSewing {
			c.quest.SetStage(p, cfStageConductor)
		}
		return
	case "oEzclq": // "Ah, a needle. Wonderful."
		if p81Has(p, cfNeedle, 1) {
			p81Delete(p, cfNeedle, 1)
		}
		c.setBit(p, cfSewingAttr, 1)
		return
	case "hSMvAF": // "Some thread, excellent."
		thread := p.Inventory().GetAmount(cfThread)
		if thread > 5 {
			thread = 5
		}
		if thread > 0 {
			p81Delete(p, cfThread, thread)
			c.addThreads(p, thread)
		}
		return
	}
	part, ok := cfPartConditions[event.StepID]
	if !ok {
		return
	}
	if p81Has(p, part.itemID, 1) {
		p81Delete(p, part.itemID, 1)
	}
	c.setBit(p, cfPartsGivenAttr, part.bit)
}

/** Item hand-outs embedded in transcript message/action steps. */
func (c *creatureOfFenkenstrainQuest) handleAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if p == nil || event.StepID == "" {
		return
	}
	if event.Kind == "message" {
		switch event.StepID {
		case "2ZQ6Ev", "QswIf0": // signpost note / quest started
			c.startQuest(p)
		case "UzDkk6": // chest key
			if c.quest.GetStage(p) >= cfStageBodyParts && !p81Has(p, cfCavernKey, 1) {
				p81Give(p, cfCavernKey, 1)
			}
		}
		return
	}
	grant := func(itemID int) {
		if !p81Has(p, itemID, 1) {
			p81Give(p, itemID, 1)
		}
		event.Handled = true
	}
	switch event.StepID {
	case "4dkVij": // head receive
		grant(cfDecapitatedHead)
	case "KK0w2z": // brain receive (buy for 50 coins)
		if p.Inventory().GetAmount(cfCoins) < 50 {
			return
		}
		if p81Has(p, cfPickledBrain, 1) || p81Has(p, cfDecapitatedHead2, 1) {
			event.Handled = true
			event.End = true
			return
		}
		// Paying can free a slot (the coin stack), so account for it.
		free := p81FreeSlots(p)
		if p.Inventory().GetAmount(cfCoins) == 50 {
			free++
		}
		if free < 1 {
			p.SendMessage("You don't have enough inventory space.")
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, cfCoins, 50)
		grant(cfPickledBrain)
	case "45fvPu": // head with brain
		grant(cfDecapitatedHead2)
	case "T6feip":
		grant(cfMarbleAmulet)
	case "3AyrSG":
		grant(cfObsidianAmulet)
	case "W49-XR":
		grant(cfStarAmulet)
	case "Ups3ip":
		grant(cfTorso)
	case "nY3Vjg":
		grant(cfArms)
	case "kWK_ph":
		grant(cfLegs)
	case "HVGcWZ": // mould
		c.setFlag(p, cfFlagMouldTaken)
		grant(cfConductorMould)
	case "1tyc-N": // conductor cast in dialogue
		p.Skills().AddExperiences(game.SkillCrafting, 50)
		grant(cfConductor)
	case "YdgU5T":
		grant(cfShedKey)
	case "sm2wO-":
		grant(cfGardenBrush)
	case "EElqdY": // letter
		c.setFlag(p, cfFlagClockWound)
		grant(cfLetter)
	case "GTM4ho": // ring steal XP / completion
		event.Handled = true
		event.End = true
		if !c.quest.IsComplete(p) && c.quest.GetStage(p) >= cfStageConvinced {
			c.quest.Complete(p, CompleteOptions{})
		}
	case "bbby0M": // gardener follows
		c.setFlag(p, cfFlagGardenerFollowing)
		event.Handled = true
	default:
		if cfGardenerReturnActions[event.StepID] {
			p.SetAttribute(cfFlagsAttr, p81Attr(p, cfFlagsAttr) & ^cfFlagGardenerFollowing)
			event.Handled = true
		}
	}
}

func cfNearestGravePart(loc game.Location, radius int) (found bool, bit, itemID int, message string) {
	best := radius + 1
	for _, grave := range cfGraveParts {
		distance := absInt(grave.x - loc.X)
		if dy := absInt(grave.y - loc.Y); dy > distance {
			distance = dy
		}
		if distance <= radius && distance < best {
			best = distance
			found, bit, itemID, message = true, grave.bit, grave.itemID, grave.message
		}
	}
	return found, bit, itemID, message
}

func (c *creatureOfFenkenstrainQuest) digGrave(p *game.Player, loc game.Location) {
	hasSpade := false
	for id := range cfSpades {
		if p81Has(p, id, 1) {
			hasSpade = true
		}
	}
	if !hasSpade {
		p.SendMessage("You don't have anything to dig with.")
		return
	}
	p.SendMessage("You start digging...")
	found, bit, itemID, message := false, 0, 0, ""
	if c.quest.GetStage(p) >= cfStageBodyParts {
		found, bit, itemID, message = cfNearestGravePart(loc, 2)
	}
	heldAlready := false
	if found {
		if bit == 1 {
			heldAlready = p81Has(p, cfDecapitatedHead, 1) || p81Has(p, cfDecapitatedHead2, 1)
		} else {
			heldAlready = p81Has(p, itemID, 1)
		}
	}
	if !found || heldAlready || c.hasBit(p, cfPartsGivenAttr, bit) {
		p.SendMessage("...but the grave is empty.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space for what you've found.")
		return
	}
	c.setBit(p, cfPartsFoundAttr, bit)
	p81Give(p, itemID, 1)
	p.SendMessage(message)
	if bit == 1 && c.hasFlag(p, cfFlagGardenerFollowing) {
		p.SendMessage("This is the place where I met me' maker.")
		p.SetAttribute(cfFlagsAttr, p81Attr(p, cfFlagsAttr) & ^cfFlagGardenerFollowing)
	}
}

func cfReadGrave(p *game.Player, loc game.Location) {
	best := 3
	name := ""
	for _, grave := range cfGraveNames {
		distance := absInt(grave.x - loc.X)
		if dy := absInt(grave.y - loc.Y); dy > distance {
			distance = dy
		}
		if distance <= 2 && distance < best {
			best = distance
			name = grave.name
		}
	}
	if name == "" {
		return
	}
	p.SendMessage("The grave says:")
	p.SendMessage("'Here lies " + name + " - REST IN PEACE'")
}

func (c *creatureOfFenkenstrainQuest) repairConductor(p *game.Player) {
	stage := c.quest.GetStage(p)
	if stage > cfStageConductor {
		p.SendMessage("The lightning conductor is now beyond repair.")
		return
	}
	if !p81Has(p, cfConductor, 1) {
		p.SendMessage("You don't have anything to repair the conductor with.")
		return
	}
	p81Delete(p, cfConductor, 1)
	p.SendMessage("You repair the lightning conductor not one moment too soon - a tremendous bolt of lightning melts the new lightning conductor, and power blazes throughout the castle, if only briefly.")
	if stage >= cfStageConductor {
		c.quest.SetStage(p, cfStageCreatureAlive)
	}
}

func (c *creatureOfFenkenstrainQuest) searchCupboard(p *game.Player) {
	hasBrush := false
	for id := range cfBrushItems {
		if p81Has(p, id, 1) {
			hasBrush = true
		}
	}
	if !hasBrush {
		p81Give(p, cfGardenBrush, 1)
		p.SendMessage("You find a garden brush in the cupboard.")
	} else {
		p.SendMessage("You search the cupboard but find nothing.")
	}
}

func (c *creatureOfFenkenstrainQuest) searchBookcase(p *game.Player, loc game.Location) {
	west := cfAt(loc, 3542, 3558, 1)
	east := cfAt(loc, 3555, 3558, 1)
	if !west && !east {
		p.SendMessage("It is a bookcase full of books.")
		return
	}
	itemID := cfObsidianAmulet
	which := "an obsidian"
	if west {
		itemID = cfMarbleAmulet
		which = "a marble"
	}
	if p81Has(p, itemID, 1) || p81Has(p, cfStarAmulet, 1) || c.hasFlag(p, cfFlagStarInserted) {
		p.SendMessage("The secret compartment is empty.")
		return
	}
	p81Give(p, itemID, 1)
	p.SendMessage("You find " + which + " amulet in the secret compartment.")
}

func (c *creatureOfFenkenstrainQuest) pushMemorial(p *game.Player, loc game.Location) {
	if cfAt(loc, 3578, 3527, 0) {
		if !c.hasFlag(p, cfFlagStarInserted) {
			p.SendMessage("The coffin is incredible heavy, and does not budge.")
			return
		}
		p81Move(p, game.Location{X: 3577, Y: 9927, Z: 0})
		return
	}
	if cfAt(loc, 3505, 3571, 0) {
		p81Move(p, game.Location{X: 3504, Y: 9969, Z: 0})
		return
	}
	p.SendMessage("The coffin is incredible heavy, and does not budge.")
}

func (c *creatureOfFenkenstrainQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	loc := event.Location
	option := strings.ToLower(p81OptionOf(event))
	switch {
	case event.ObjectID == cfSignpostObject:
		event.Handled = true
		if c.quest.GetStage(p) >= cfStageBodyParts {
			p.SendMessage("The signpost has a note pinned onto it. The note says:'~~~Braindead Butler Position Filled~~~****No Further Applicants Please****'")
			return
		}
		c.rt.startTranscript(p, cfDrFenkenstrainNPC, cfPage, "reading-the-signpost-at-the-centre-of-canifis", nil)
	case event.ObjectID == cfClockObject:
		event.Handled = true
		if !c.hasFlag(p, cfFlagClockWound) && !p81Has(p, cfLetter, 1) {
			c.setFlag(p, cfFlagClockWound)
			p81Give(p, cfLetter, 1)
			p.SendMessage("As you wind the old clock a letter falls out. Judging by the thick covering of dust it must have been here for some time.")
		} else {
			p.SendMessage("You wind the old clock.")
		}
	case event.ObjectID == cfBookcaseObject:
		event.Handled = true
		c.searchBookcase(p, loc)
	case event.ObjectID == cfMemorialObject:
		event.Handled = true
		if option == "push" {
			c.pushMemorial(p, loc)
			return
		}
		if cfAt(loc, 3578, 3527, 0) {
			if c.hasFlag(p, cfFlagStarInserted) {
				p.SendMessage("The memorial stone holds a star amulet in place on its lid.")
			} else {
				p.SendMessage("You find a depression in the memorial stone in the shape of a six-pointed star.")
			}
			return
		}
		p.SendMessage("You find nothing remarkable about the memorial stone.")
	case cfGraveObjects[event.ObjectID]:
		event.Handled = true
		if option == "dig" {
			c.digGrave(p, loc)
		} else {
			cfReadGrave(p, loc)
		}
	case cfCupboardObjects[event.ObjectID]:
		event.Handled = true
		if option == "open" || option == "search" {
			c.searchCupboard(p)
		}
	case event.ObjectID == cfPileOfCanes:
		event.Handled = true
		p81Give(p, cfGardenCane, 1)
		p.SendMessage("You take a garden cane from the pile.")
	case cfChestObjects[event.ObjectID]:
		event.Handled = true
		if option == "close" {
			return
		}
		if c.quest.GetStage(p) >= cfStageBodyParts && !p81Has(p, cfCavernKey, 1) {
			p81Give(p, cfCavernKey, 1)
			p.SendMessage("You take a key out of the chest.")
		} else {
			p.SendMessage("The chest is empty.")
		}
	case cfConductorObjects[event.ObjectID]:
		event.Handled = true
		if event.ObjectID == 5177 {
			p.SendMessage("The lightning conductor is now beyond repair.")
			return
		}
		c.repairConductor(p)
	}
}

func (c *creatureOfFenkenstrainQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	loc := event.Location
	switch {
	case cfSpades[event.ItemID] && cfGraveObjects[event.ObjectID]:
		event.Handled = true
		c.digGrave(p, loc)
	case event.ItemID == cfStarAmulet && event.ObjectID == cfMemorialObject:
		event.Handled = true
		if !cfAt(loc, 3578, 3527, 0) {
			p.SendMessage("Nothing interesting happens.")
			return
		}
		p81Delete(p, cfStarAmulet, 1)
		c.setFlag(p, cfFlagStarInserted)
		p.SendMessage("The star amulet fits exactly into the depression on the coffin lid.")
	case event.ItemID == cfConductor && cfConductorObjects[event.ObjectID]:
		event.Handled = true
		c.repairConductor(p)
	case cfBrushItems[event.ItemID] && cfFireplaceObjects[event.ObjectID]:
		event.Handled = true
		if event.ItemID != cfExtendedBrush3 {
			p.SendMessage("You stick the garden brush up the chimney, but it is not long enough to clear the blockage.")
			return
		}
		if cfAt(loc, 3544, 3555, 1) && !p81Has(p, cfConductorMould, 1) && !c.hasFlag(p, cfFlagMouldTaken) {
			c.setFlag(p, cfFlagMouldTaken)
			p81Give(p, cfConductorMould, 1)
			p.SendMessage("A lightning conductor mould falls down out of the chimney.")
			return
		}
		p.SendMessage("You give the chimney a jolly good clean out.")
	}
}

/** Use a silver bar on any furnace with the conductor mould to cast the rod. */
func (c *creatureOfFenkenstrainQuest) handleSilverOnFurnace(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != cfSilverBar {
		return false
	}
	p := event.Player
	// Only the conductor step of this quest owns silver on a furnace, and
	// only with the conductor mould: without it the bar goes on to the
	// other silver recipes. Returning false lets the next handler run.
	if !c.quest.IsStarted(p) || c.quest.IsComplete(p) || !p81Has(p, cfConductorMould, 1) {
		return false
	}
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillCrafting) < 20 {
		p.SendMessage("You need level 20 Crafting to cast the conductor.")
		return true
	}
	p81Delete(p, cfSilverBar, 1)
	p81Delete(p, cfConductorMould, 1)
	p81Give(p, cfConductor, 1)
	p.Skills().AddExperiences(game.SkillCrafting, 50)
	p.SendMessage("You pour the molten silver into the conductor mould and cast a lightning conductor.")
	return true
}

func (c *creatureOfFenkenstrainQuest) extendBrush(p *game.Player, used, usedWith int) bool {
	ids := map[int]bool{used: true, usedWith: true}
	cane := ids[cfGardenCane]
	brush := 0
	for id := range cfBrushItems {
		if ids[id] {
			brush = id
		}
	}
	if !cane && brush == 0 {
		return false
	}
	if !cane || brush == 0 {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	if brush == cfExtendedBrush3 {
		p.SendMessage("The brush is too long to attach any more canes.")
		return true
	}
	if !p81Has(p, cfBronzeWire, 1) {
		p.SendMessage("You try to attach the canes, but you need something suitable to hold them together.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 20 {
		p.SendMessage("You need level 20 Crafting to attach the cane to the brush.")
		return true
	}
	p81Delete(p, cfBronzeWire, 1)
	p81Delete(p, cfGardenCane, 1)
	p81Delete(p, brush, 1)
	p81Give(p, cfNextBrush[brush], 1)
	p.SendMessage("You attach the cane to the brush.")
	return true
}

func (c *creatureOfFenkenstrainQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case ids[cfMarbleAmulet] && ids[cfObsidianAmulet]:
		event.Handled = true
		p81Delete(p, cfMarbleAmulet, 1)
		p81Delete(p, cfObsidianAmulet, 1)
		p81Give(p, cfStarAmulet, 1)
		p.SendMessage("The marble and obsidian amulets snap together tightly to form a six-pointed amulet.")
	case ids[cfDecapitatedHead] && ids[cfPickledBrain]:
		event.Handled = true
		p81Delete(p, cfDecapitatedHead, 1)
		p81Delete(p, cfPickledBrain, 1)
		p81Give(p, cfDecapitatedHead2, 1)
		p.SendMessage("You squeeze the pickled brain into the decapitated head.")
	case ids[cfBronzeWire] && (ids[cfGardenCane] || cfBrushItems[event.UsedItemID] || cfBrushItems[event.UsedWithItemID]):
		event.Handled = true
		p.SendMessage("Nothing interesting happens.")
	case ids[cfGardenCane] || cfBrushItems[event.UsedItemID] || cfBrushItems[event.UsedWithItemID]:
		if c.extendBrush(p, event.UsedItemID, event.UsedWithItemID) {
			event.Handled = true
		}
	}
}

/** Spade right-click Dig while standing next to one of the quest graves. */
func (c *creatureOfFenkenstrainQuest) handleSpadeDig(event *plugins.PluginItemActionEvent) bool {
	if !cfSpades[event.ItemID] {
		return false
	}
	if !strings.EqualFold(event.Option, "dig") {
		return false
	}
	// Returning false off the graves lets other quests' dig spots run.
	if found, _, _, _ := cfNearestGravePart(event.Player.Location(), 2); !found {
		return false
	}
	event.Handled = true
	c.digGrave(event.Player, event.Player.Location())
	return true
}

/** Picking the pub's pickled brain opens Roavar's sale dialogue. */
func (c *creatureOfFenkenstrainQuest) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event.GroundItemID != cfPickledBrain {
		return
	}
	event.Handled = true
	c.rt.startTranscript(event.Player, cfRoavarNPC, cfPage, "decapitated-head-finding-the-brains", nil)
}

/** Pickpocketing the doctor drives the Ring of Charos ending. */
func (c *creatureOfFenkenstrainQuest) handleNpcInteraction(event *plugins.NpcInteractionEvent) {
	if event.NpcID != cfDrFenkenstrainNPC {
		return
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "pickpocket") {
		return
	}
	event.Handled = true
	p := event.Player
	if c.quest.IsComplete(p) {
		return
	}
	if c.quest.GetStage(p) >= cfStageConvinced {
		if p.Skills().CurrentLevel(game.SkillThieving) < 25 {
			p.SendMessage("You need level 25 Thieving to pickpocket Dr Fenkenstrain.")
			return
		}
		c.rt.startTranscript(p, cfDrFenkenstrainNPC, cfPage, "convincing-dr-fenkenstrain-to-stop-his-experiments-stealing-the-ring-of-charos", nil)
		return
	}
	c.rt.startTranscript(p, cfDrFenkenstrainNPC, cfPage, "dr-fenkenstrain-attempting-to-pickpocket-dr-fenkenstrain-before-starting-the-quest", nil)
}

/** Experiments in the cave drop the cavern key; the monster dying convinces it. */
func (c *creatureOfFenkenstrainQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	player := event.Killer
	if cfExperimentNPCs[event.NpcID] {
		if player != nil && c.quest.GetStage(player) == cfStageBodyParts && !p81Has(player, cfCavernKey, 1) {
			p81Give(player, cfCavernKey, 1)
		}
		return
	}
	if event.NpcID == cfMonsterNPC && player != nil && c.quest.GetStage(player) == cfStageCreatureLoose {
		c.removeMonster(player)
		c.quest.SetStage(player, cfStageConvinced)
	}
}

func (c *creatureOfFenkenstrainQuest) ensureMonster(p *game.Player) {
	if p == nil || c.quest.GetStage(p) != cfStageCreatureLoose {
		return
	}
	if c.monster[p] == nil {
		if npc := p81SpawnOwner(c.api, cfMonsterNPC, game.Location{X: 3547, Y: 3555, Z: 2}, p); npc != nil {
			c.monster[p] = npc
		}
	}
}

func (c *creatureOfFenkenstrainQuest) removeMonster(p *game.Player) {
	if npc := c.monster[p]; npc != nil {
		c.api.RemoveNpc(npc)
		delete(c.monster, p)
	}
}

func registerCreatureOfFenkenstrain(rt *runtime, api *plugins.Api) *creatureOfFenkenstrainQuest {
	c := &creatureOfFenkenstrainQuest{rt: rt, api: api, monster: map[*game.Player]*game.NPC{}}

	api.PersistAttribute(cfPartsFoundAttr)
	api.PersistAttribute(cfPartsGivenAttr)
	api.PersistAttribute(cfSewingAttr)
	api.PersistAttribute(cfFlagsAttr)

	c.quest = rt.registerQuest(api, QuestDef{
		Key:       "creature_of_fenkenstrain",
		Name:      "Creature of Fenkenstrain",
		VarpID:    cfVarp,
		HasVarp:   true,
		VarbitID:  cfVarbit,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= cfStageComplete {
				return 9
			}
			return stage
		},
		StartedValue:    intPtr(cfStageBodyParts),
		CompletionValue: intPtr(cfStageComplete),
		QuestPoints:     2,
		XPRewards:       []XPReward{{SkillID: game.SkillThieving, Amount: 1000, Label: "Thieving"}},
		// The runtime only shows xpRewards on the scroll; the experience
		// itself is paid here.
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 1000)
		},
		RewardItemID:    intPtr(cfRingOfCharos),
		RewardItemLabel: "Ring of Charos",
		OtherRewards:    []string{"Access to the Werewolf Agility Course"},
		BuildJournal:    c.buildJournal,
	})

	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			c.handleHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueChoiceEvent); ok {
			c.handleChoice(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:condition", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueConditionEvent); ok {
			c.handleCondition(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			c.handleAction(event)
		}
	})
	api.OnObjectInteraction(c.handleObjectInteraction)
	api.OnItemOnObject(c.handleItemOnObject, nil)
	api.OnItemOnObjectNamed("Silver bar", "Furnace", c.handleSilverOnFurnace, nil)
	api.OnItemOnItem(c.handleItemOnItem, nil)
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{"Dig": c.handleSpadeDig}, nil)
	api.OnGroundItemPickup(c.handleGroundItemPickup)
	api.OnBeforeNpcInteraction(c.handleNpcInteraction)
	api.OnNpcDeath(c.handleNpcDeath)
	api.OnZoneEnter((&k132aZone{minX: 3520, maxX: 3580, minY: 3520, maxY: 3590, levels: []int{0, 1, 2}}).pluginZone(), func(event *plugins.ZoneEvent) {
		c.ensureMonster(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		c.removeMonster(event.Player)
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		c.ensureMonster(event.Player)
		c.rt.refreshQuestList(event.Player, false)
	})
	return c
}
