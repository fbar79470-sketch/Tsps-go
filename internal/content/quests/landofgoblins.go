package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Land of the Goblins (members), ported from
// LandOfTheGoblins.Quest.js (~2,181 lines).
//
// Stages are the cache's own (varbit 13599 "lotg", varp
// 3355 bits 0-8): 0 not started, 2 agreed to take
// Grubfoot into the city, 4 dream cutscene, 6 Grubfoot
// left, 8 ready to travel, 10 teleported to the Goblin
// Cave, 12 guards refused a human, 14 Makeover Mage
// asked, 16 potion recipe, 18 goblin form, 20 passed the
// guards, 22 entered the temple, 24 spoke to Zanik in
// prison, 26 freed Zanik, 28 asked Bighead, 30 passed
// Bighead's test, 32 crypt known, 34 six keys known, 36
// crypt unlocked, 38-46 crypt high priests, 48 Yu'biusk
// known, 50 machine adjustable, 52 arrived in Yu'biusk,
// 54 strange box opened, 56 complete.
//
// Requirements: 38 Agility, 40 Fishing, 45 Thieving, 48
// Herblore, Another Slice of H.A.M. and Fishing Contest
// (unregistered prerequisites fail closed).
// Rewards: 2 Quest Points; 8,000 Agility/Fishing/
// Thieving/Herblore XP; Goblin Temple, Yu'biusk and
// goblin potions access.
//
// Gaps / approximations (fail closed, named):
//   - Grubfoot's follower walk and the dream/Yu'biusk/box
//     cutscenes are transcript-only: the same dialogue
//     action steps advance the stage and teleport, with
//     no camera/scene choreography and no owner-only
//     scene NPC spawns. Talking to Grubfoot/Oldak/Zanik
//     in the real world plays the stage variant, so no
//     step depends on a spawned copy (anti-softlock).
//   - Goblin form is the varbit + persisted flag only;
//     the player appearance transform, sunlight/combat
//     reversal and goblin-name chathead are not simulated
//     ("[goblin name]" plays verbatim, as upstream). The
//     goblin-type selection interface 739 is wired, but
//     drinking the potion also confirms a default type,
//     so a missing interface cannot soft-lock the quest.
//   - Enclave guard passes check the worn tribe mail
//     when equipment is readable and otherwise accept a
//     carried mail (anti-softlock); the captured shove
//     across the enclave mouth is a plain teleport.
//   - Crypt priests: Say-name on a grave summons the
//     attacker owner-only; its death sets the crypt bit
//     and spawns the Talk-to ghost, whose dialogue (or
//     the Strongbones choice) advances the stage ladder.
//     Skoblin summons are not reproduced.
//   - The 9-4-1 machine uses interface 738 buttons when
//     they arrive; adjusting the machine object with the
//     values already at 9-4-1 (or repeatedly, cycling
//     the first relay) is the anti-softlock fallback.

const (
	lotgPage      = "Land of the Goblins"
	lotgStartHook = "quest:land-of-the-goblins:start"

	lotgVarp            = 3355
	lotgVarbitStage     = 13599
	lotgVarbitGoblin    = 13612
	lotgVarbitType      = 13615
	lotgVarbitWhitefish = 13602
	lotgVarbitMachine1  = 13603
	lotgVarbitExplained = 13618

	lotgStageStarted     = 2
	lotgStageCutscene    = 4
	lotgStageZanikTalk   = 6
	lotgStageCity        = 8
	lotgStageCave        = 10
	lotgStageRefused     = 12
	lotgStageMage        = 14
	lotgStagePotion      = 16
	lotgStageGoblin      = 18
	lotgStageTemple      = 20
	lotgStageSphere      = 22
	lotgStagePrison      = 24
	lotgStageFreed       = 26
	lotgStageBighead     = 28
	lotgStageTest        = 30
	lotgStageCryptKnown  = 32
	lotgStageKeys        = 34
	lotgStageCrypt       = 36
	lotgStageSnothead    = 38
	lotgStageSnailfeet   = 40
	lotgStageMosschin    = 42
	lotgStageRedeyes     = 44
	lotgStageStrongbones = 46
	lotgStageYubiuskKnow = 48
	lotgStageMachine     = 50
	lotgStageYubiusk     = 52
	lotgStageBox         = 54
	lotgStageComplete    = 56

	lotgGrubfootNPC     = 11255
	lotgGrubfootPostNPC = 11259
	lotgOldakLabNPC     = 11265
	lotgOldakAltNPC     = 11266
	lotgOldakRingNPC    = 11384
	lotgOldakYubiuskNPC = 11385
	lotgZanikLabNPC     = 11260
	lotgZanikCaveNPC    = 11261
	lotgZanikPrisonNPC  = 11264
	lotgZanikRingNPC    = 4506
	lotgZanikYubiuskNPC = 4508
	lotgBigheadNPC      = 11267
	lotgPreacherNPC     = 11382
	lotgMakeoverNPC     = 1307

	lotgGoblinMailItem   = 288
	lotgBlackMailItem    = 9055
	lotgWhiteMailItem    = 26567
	lotgBerriesItem      = 26569
	lotgWhitefishItem    = 26579
	lotgToadflaxUnfItem  = 3002
	lotgBlackMushroom    = 4620
	lotgBlackDyeItem     = 4622
	lotgPestleItem       = 233
	lotgSphereItem       = 10972
	lotgLawRuneItem      = 563
	lotgMoltenGlassItem  = 1775
	lotgCoinsItem        = 995
	lotgRawSlimyEelItem  = 3379
	lotgGoblinPotion4    = 26581
	lotgMachineInterface = 738
	lotgSelectInterface  = 739

	lotgSphereCrateObj  = 43085
	lotgArmourCrateObj  = 43086
	lotgTempleDoorObj   = 43087
	lotgTempleHugeObj   = 43088
	lotgMachineObj      = 43101
	lotgMachineSetupObj = 43463
	lotgBushObj         = 43158
	lotgMushroomsObj    = 6311
	lotgStrangeBoxObj   = 43246
	lotgCryptGateObj    = 43278

	lotgBitFollowing    = 1 << 0
	lotgBitMetZanik     = 1 << 1
	lotgBitGrubfootLeft = 1 << 2
	lotgBitRefused      = 1 << 3
	lotgBitAskedOldak   = 1 << 4
	lotgBitMetBighead   = 1 << 5
	lotgBitGoblinForm   = 1 << 6
	lotgBitGoblinName   = 1 << 7
	lotgBitFoundSphere  = 1 << 8
	lotgBitZanikFreed   = 1 << 9
	lotgBitTestDone     = 1 << 10
	lotgBitPrisonTalk   = 1 << 11
	lotgBitCryptOpen    = 1 << 12
	lotgBitBoxOpened    = 1 << 13
	lotgBitWhitefish    = 1 << 14
	lotgBitExplained    = 1 << 15

	lotgAttrBits     = "quest.land_of_the_goblins.bits"
	lotgAttrKeys     = "quest.land_of_the_goblins.keys"
	lotgAttrCrypt    = "quest.land_of_the_goblins.crypt"
	lotgAttrType     = "land-of-the-goblins:goblin-type"
	lotgAttrName     = "quest.land_of_the_goblins.goblin-name"
	lotgAttrPower1   = "land-of-the-goblins:machine-power-1"
	lotgAttrPower2   = "land-of-the-goblins:machine-power-2"
	lotgAttrPower3   = "land-of-the-goblins:machine-power-3"
	lotgRequirements = "You must complete Another Slice of H.A.M. and Fishing Contest, and have 38 Agility, 40 Fishing, 45 Thieving and 48 Herblore to start this quest."
)

var (
	lotgOldakIDs = map[int]bool{
		lotgOldakLabNPC: true, lotgOldakAltNPC: true,
		lotgOldakRingNPC: true, lotgOldakYubiuskNPC: true,
	}
	lotgZanikIDs = map[int]bool{
		lotgZanikLabNPC: true, lotgZanikCaveNPC: true, lotgZanikPrisonNPC: true,
		lotgZanikRingNPC: true, lotgZanikYubiuskNPC: true,
	}
	lotgEntranceGuards = map[int]bool{11314: true, 11315: true}
	lotgCryptAttackers = []int{11269, 11270, 11271, 11272, 11273}
	lotgCryptGhosts    = []int{11274, 11275, 11298, 11299, 11300}
	lotgCryptStages    = []int{
		lotgStageSnothead, lotgStageSnailfeet, lotgStageMosschin,
		lotgStageRedeyes, lotgStageStrongbones,
	}
	lotgGhostVariants = []string{
		"high-priests-of-ages-past-snothead", "high-priests-of-ages-past-snailfeet",
		"high-priests-of-ages-past-mosschin", "high-priests-of-ages-past-redeyes",
		"high-priests-of-ages-past-strongbones",
	}
	lotgTribePriests = []int{11309, 11313, 11307, 11303, 11305, 11311}
	lotgTribeGuards  = []int{11319, 11321, 11318, 11316, 11317, 11320}
	lotgTribeMail    = []int{26567, 9056, 9055, 287, 286, 9058}
	lotgTribeKeys    = []int{26574, 26576, 26573, 26571, 26572, 26575}
	lotgPriestVars   = []string{
		"keys-to-the-crypt-talking-to-the-tribe-priests-saragorgak",
		"keys-to-the-crypt-talking-to-the-tribe-priests-yurkolgokh",
		"keys-to-the-crypt-talking-to-the-tribe-priests-huzamogaarb",
		"keys-to-the-crypt-talking-to-the-tribe-priests-ekeleshuun",
		"keys-to-the-crypt-talking-to-the-tribe-priests-narogoshuun",
		"keys-to-the-crypt-talking-to-the-tribe-priests-horogothgar",
	}
	lotgGoblinPotions = []int{26581, 26583, 26585, 26587}
	lotgDyeToMail     = map[int]int{1765: 9056, 1767: 287, 1769: 286, 1773: 9058, 4622: 9055}
	lotgDyedMail      = map[int]bool{9056: true, 287: true, 286: true, 9058: true, 9055: true}
	lotgAggieIDs      = map[int]bool{120: true, 121: true}
	lotgGraveObjects  = []int{43122, 43123, 43124, 43125, 43126}
	lotgMachineTarget = []int{9, 4, 1}
	lotgPowerAttrs    = []string{lotgAttrPower1, lotgAttrPower2, lotgAttrPower3}
	lotgGoblinNames   = []string{"Dung", "Grub", "Spit", "Wart", "Bone", "Zog"}

	lotgCaveTile      = game.Location{X: 2617, Y: 9797, Z: 0}
	lotgTempleInside  = game.Location{X: 3744, Y: 4306, Z: 0}
	lotgYubiuskTile   = game.Location{X: 3540, Y: 4386, Z: 0}
	lotgLabReturnTile = game.Location{X: 2703, Y: 5367, Z: 0}
	lotgRingTile      = game.Location{X: 2743, Y: 5221, Z: 0}
)

type landOfTheGoblins struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	tracked map[*game.Player]map[string]*game.NPC
	pending map[*game.Player]int // goblin type awaiting confirm
}

func (q *landOfTheGoblins) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *landOfTheGoblins) setStage(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
	q.syncVarbits(p)
}

func (q *landOfTheGoblins) hasBit(p *game.Player, bit int) bool {
	return p81Attr(p, lotgAttrBits)&bit != 0
}

func (q *landOfTheGoblins) setBit(p *game.Player, bit int) {
	p.SetAttribute(lotgAttrBits, p81Attr(p, lotgAttrBits)|bit)
}

func (q *landOfTheGoblins) clearBit(p *game.Player, bit int) {
	p.SetAttribute(lotgAttrBits, p81Attr(p, lotgAttrBits)&^bit)
}

func (q *landOfTheGoblins) meetsRequirements(p *game.Player) bool {
	if p == nil {
		return false
	}
	s := p.Skills()
	return s.MaxLevel(game.SkillAgility) >= 38 &&
		s.MaxLevel(game.SkillFishing) >= 40 &&
		s.MaxLevel(game.SkillThieving) >= 45 &&
		s.MaxLevel(game.SkillHerblore) >= 48 &&
		k132aQuestComplete(q.rt, p, "another_slice_of_ham") &&
		k132aQuestComplete(q.rt, p, "fishing_contest")
}

func (q *landOfTheGoblins) goblinForm(p *game.Player) bool {
	return q.hasBit(p, lotgBitGoblinForm)
}

func (q *landOfTheGoblins) setGoblinForm(p *game.Player, on bool) {
	if on {
		q.setBit(p, lotgBitGoblinForm)
	} else {
		q.clearBit(p, lotgBitGoblinForm)
	}
	q.syncVarbits(p)
	if !on {
		// "goblin-form:ended" { player }: the goblin form
		// is gone, so goblin mail (GoblinMail) no longer
		// fits and comes off.
		q.rt.emitEvent("goblin-form:ended", map[string]any{"player": p})
	}
}

func (q *landOfTheGoblins) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	form := 0
	if q.goblinForm(p) {
		form = 1
	}
	sender.SendVarbit(lotgVarbitGoblin, form)
	typ := p81Attr(p, lotgAttrType)
	if typ < 1 || typ > 6 {
		typ = 1
	}
	sender.SendVarbit(lotgVarbitType, typ)
	whitefish := 0
	if q.hasBit(p, lotgBitWhitefish) {
		whitefish = 1
	}
	sender.SendVarbit(lotgVarbitWhitefish, whitefish)
	explained := 0
	if q.hasBit(p, lotgBitExplained) {
		explained = 1
	}
	sender.SendVarbit(lotgVarbitExplained, explained)
	for i, attr := range lotgPowerAttrs {
		sender.SendVarbit(lotgVarbitMachine1+i, p81Attr(p, attr))
	}
}

func (q *landOfTheGoblins) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, lotgPage, variant, nil)
}

func (q *landOfTheGoblins) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= lotgStageComplete:
		return []string{
			"<str>Grubfoot asked me to take him to Dorgesh-Kaan to meet Zanik, the</str>",
			"<str>Chosen Commander, and together we found the secret Goblin Temple.</str>",
			"<str>I learned Yu'biusk is another plane and powered Oldak's machine to</str>",
			"<str>reach it, but Zanik was taken by the strange box there.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= lotgStageBox:
		return []string{"<str>We reached Yu'biusk and found it a wasteland.</str>", "",
			"Zanik was taken into the <col=800000>strange box</col>.",
			"I should return to Oldak's lab."}
	case stage >= lotgStageYubiusk:
		return []string{"<str>The machine worked and opened a portal to Yu'biusk.</str>", "",
			"We arrived in <col=800000>Yu'biusk</col>. I should look around",
			"and find the <col=800000>strange box</col> to the north."}
	case stage >= lotgStageMachine:
		return []string{"<str>Strongbones revealed Yu'biusk is another plane of existence.</str>", "",
			"I should power the <col=800000>fungus ring machine</col> for Oldak",
			"in the cave south of Dorgesh-Kaan (9-4-1)."}
	case stage >= lotgStageYubiuskKnow:
		return []string{"<str>The high priests told me of Yu'biusk, the Land of the Goblins.</str>", "",
			"I should tell <col=800000>Zanik and Oldak</col> in Dorgesh-Kaan."}
	case stage >= lotgStageKeys:
		return []string{"<str>I unlocked the temple crypt with the six tribal keys.</str>", "",
			"The high priests buried in the crypt may know the way to Yu'biusk."}
	case stage >= lotgStageTest:
		return []string{"<str>I passed High Priest Bighead's test on the Big High War God.</str>", "",
			"I need to steal the keys of the <col=800000>six tribal priests</col>",
			"and dye goblin mail to enter their enclaves. Aggie in Draynor can",
			"bleach a goblin mail white with a Hemenster whitefish and 5 coins."}
	case stage >= lotgStageFreed:
		return []string{"<str>I freed Zanik from the Huzamogaarb prison with a sphere.</str>", "",
			"I should ask <col=800000>High Priest Bighead</col> about Yu'biusk."}
	case stage >= lotgStageGoblin:
		return []string{"<str>I turned myself into a goblin and entered the Goblin Temple.</str>", "",
			"Zanik is imprisoned by the <col=800000>Huzamogaarb</col> tribe.",
			"Black dye on goblin mail should let me into their enclave."}
	case stage >= lotgStageMage:
		return []string{"<str>The Makeover Mage told me the goblin potion recipe: a toadflax</str>",
			"<str>potion with pharmakos berries added.</str>", "",
			"I should return to the <col=800000>Goblin Cave</col> and drink it."}
	case stage >= lotgStageRefused:
		return []string{"<str>The temple guards let Zanik in but refused me, a human.</str>", "",
			"I should ask <col=800000>Oldak</col> in Dorgesh-Kaan for a way to change",
			"my appearance. He mentioned the <col=800000>Makeover Mage</col>."}
	case stage >= lotgStageCave:
		return []string{"<str>Grubfoot told us of a secret temple near the Goblin Cave and</str>",
			"<str>Oldak teleported us there.</str>", "",
			"I should find the temple entrance north-west of the cave."}
	case stage >= lotgStageCity:
		return []string{"<str>I took Grubfoot into Dorgesh-Kaan.</str>", "",
			"I should take him to <col=800000>Zanik</col> in Oldak's lab."}
	case stage >= lotgStageStarted:
		return []string{"<str>Grubfoot wants to meet Zanik, the Chosen Commander, in Dorgesh-Kaan.</str>", "",
			"I should lead him to the city entrance and on to Oldak's lab."}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Grubfoot</col>",
		"outside the main entrance to Dorgesh-Kaan, in the Dorgeshuun mine.",
	}
}

func (q *landOfTheGoblins) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	if opts.experience() {
		for _, skill := range []int{game.SkillAgility, game.SkillFishing, game.SkillThieving, game.SkillHerblore} {
			p.Skills().AddExperiences(skill, 8000)
		}
	}
	q.setGoblinForm(p, false)
}

func (q *landOfTheGoblins) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stage(ctx.Player)
	variant := ""
	switch {
	case npcID == lotgGrubfootNPC || npcID == lotgGrubfootPostNPC:
		switch {
		case stage >= lotgStageComplete:
			variant = "post-quest-dialogue-grubfoot"
		case stage == 0:
			variant = "grubfoot-s-dream-talking-to-grubfoot-mistag"
		case stage < lotgStageZanikTalk:
			variant = "grubfoot-s-dream-walking-with-grubfoot-whilst-following-the-player"
		}
	case lotgZanikIDs[npcID]:
		switch {
		case stage >= lotgStageYubiusk && stage < lotgStageComplete:
			variant = "through-the-fungus-ring-talking-to-zanik"
		case stage >= lotgStageMachine:
			variant = "path-to-yu-biusk-talking-to-zanik"
		case stage >= lotgStageSphere && stage < lotgStageFreed:
			q.setBit(p, lotgBitPrisonTalk)
			q.setStage(p, lotgStagePrison)
			variant = "the-temple-of-tribes-talking-to-zanik"
		case stage >= lotgStageFreed && stage < lotgStageMachine:
			variant = "the-temple-of-tribes-talking-to-zanik-again"
		case stage >= lotgStageStarted && stage < lotgStageCave:
			q.setBit(p, lotgBitMetZanik)
			variant = "grubfoot-s-dream-talking-to-zanik-oldak"
		case stage >= lotgStageRefused && stage < lotgStageGoblin:
			variant = "imposter-among-goblins-talking-to-zanik"
		}
	case lotgOldakIDs[npcID]:
		switch {
		case stage >= lotgStageComplete:
			variant = "post-quest-dialogue-oldak"
		case stage >= lotgStageYubiusk:
			variant = "through-the-fungus-ring-talking-to-oldak-upon-arrival"
		case stage >= lotgStageYubiuskKnow && stage < lotgStageMachine:
			q.setBit(p, lotgBitExplained)
			q.setStage(p, lotgStageMachine)
			variant = "path-to-yu-biusk-talking-to-oldak"
		case stage >= lotgStageMachine:
			variant = "path-to-yu-biusk-talking-to-oldak"
		case stage >= lotgStageRefused && stage < lotgStageMage:
			variant = "imposter-among-goblins-talking-to-oldak"
		case stage >= lotgStageMage && stage < lotgStageGoblin:
			variant = "imposter-among-goblins-talking-to-oldak-after-talking-to-the-makeover-mage"
		case stage >= lotgStageStarted && stage < lotgStageCave:
			variant = "grubfoot-s-dream-talking-to-zanik-oldak"
		case stage >= lotgStageCave && stage < lotgStageRefused:
			variant = "grubfoot-s-dream-talking-to-oldak-again-before-entering-the-goblin-temple"
		}
	case lotgEntranceGuards[npcID]:
		if q.goblinForm(p) {
			variant = "imposter-among-goblins-talking-to-goblin-guards-talking-to-goblin-guards-again"
		} else if stage >= lotgStageCave {
			variant = "imposter-among-goblins-talking-to-goblin-guards"
		}
	case npcID == lotgBigheadNPC:
		switch {
		case stage >= lotgStageFreed && stage < lotgStageBighead:
			q.setBit(p, lotgBitMetBighead)
			q.setStage(p, lotgStageBighead)
			variant = "the-temple-of-tribes-talking-to-high-priest-bighead"
		case stage >= lotgStageBighead && stage < lotgStageTest:
			variant = "the-temple-of-tribes-talking-to-high-priest-bighead-again"
		case stage >= lotgStageTest && stage < lotgStageKeys:
			q.setStage(p, lotgStageKeys)
			variant = "the-temple-of-tribes-talking-to-high-priest-bighead-after-answering-questions"
		}
	case npcID == lotgMakeoverNPC:
		if stage >= lotgStageRefused && stage < lotgStagePotion {
			q.setStage(p, lotgStagePotion)
			variant = "imposter-among-goblins-talking-to-the-makeover-mage"
		}
	default:
		for i, id := range lotgTribePriests {
			if npcID == id && stage >= lotgStageTest {
				variant = lotgPriestVars[i]
			}
		}
		for _, id := range lotgTribeGuards {
			if npcID == id && stage >= lotgStageGoblin {
				variant = "the-temple-of-tribes-talking-to-enclave-guards"
			}
		}
		for i, id := range lotgCryptGhosts {
			if npcID == id {
				variant = lotgGhostVariants[i]
				if i == len(lotgCryptGhosts)-1 {
					// Strongbones' ghost dialogue reveals Yu'biusk.
					q.setStage(p, lotgStageYubiuskKnow)
				} else {
					q.setStage(p, lotgCryptStages[i])
				}
			}
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(lotgPage, variant)
}

func (q *landOfTheGoblins) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	hasMaterials := p81Has(p, lotgLawRuneItem, 2) && p81Has(p, lotgMoltenGlassItem, 1)
	switch event.StepID {
	case "UsJUvB", "dfOF2x", "kjwaIM", "yq72SS":
		return p81Answer(false) // pets are not simulated
	case "PwO-Ik":
		return p81Answer(!hasMaterials)
	case "4j8klO":
		return p81Answer(hasMaterials)
	case "P-I4f0", "uR5upd":
		return p81Answer(p81Has(p, lotgSphereItem, 1))
	case "qIdIKL", "aHkp3V":
		return p81Answer(!p81Has(p, lotgSphereItem, 1))
	case "cIe6-r":
		return p81Answer(p81Has(p, lotgCoinsItem, 5))
	case "wKCA-u":
		return p81Answer(!p81Has(p, lotgCoinsItem, 5))
	case "aXZGZT":
		return p81Answer(q.hasBit(p, lotgBitWhitefish))
	case "oL63RF":
		return p81Answer(!q.hasBit(p, lotgBitWhitefish))
	}
	return nil
}

func (q *landOfTheGoblins) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != lotgStartHook || event.NPCID != lotgGrubfootNPC {
		return
	}
	p := event.Player
	if q.stage(p) != 0 {
		return
	}
	if !q.meetsRequirements(p) {
		p.SendMessage(lotgRequirements)
		return
	}
	q.setStage(p, lotgStageStarted)
}

func (q *landOfTheGoblins) payForTeleport(p *game.Player) bool {
	if p81Has(p, lotgSphereItem, 1) {
		p81Delete(p, lotgSphereItem, 1)
		return true
	}
	if p81Has(p, lotgLawRuneItem, 2) && p81Has(p, lotgMoltenGlassItem, 1) {
		p81Delete(p, lotgLawRuneItem, 2)
		p81Delete(p, lotgMoltenGlassItem, 1)
		return true
	}
	p.SendMessage("Oldak needs two law runes and a piece of molten glass to make a moving-over-distance sphere.")
	return false
}

func (q *landOfTheGoblins) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text := event.Player, event.Option
	switch {
	case event.NPCID == lotgGrubfootNPC && text == "Follow me.":
		q.setBit(p, lotgBitFollowing)
	case event.NPCID == lotgGrubfootNPC && text == "I need to do something else.":
		q.clearBit(p, lotgBitFollowing)
	case lotgEntranceGuards[event.NPCID] && strings.HasPrefix(text, "Yes, me"):
		if q.goblinForm(p) {
			q.setBit(p, lotgBitGoblinName)
			q.setStage(p, lotgStageSphere)
			p81Move(p, lotgTempleInside)
		}
	case lotgOldakIDs[event.NPCID] && text == "Can you teleport me to the temple again?":
		if q.stage(p) == lotgStageZanikTalk {
			q.setStage(p, lotgStageCity)
		}
		if q.payForTeleport(p) {
			q.setStage(p, lotgStageCave)
			p81Move(p, lotgCaveTile)
		}
	case lotgOldakIDs[event.NPCID] && text == "Can I buy a teleport sphere please?":
		if q.payForTeleport(p) {
			p81Give(p, lotgSphereItem, 1)
		}
	case lotgOldakIDs[event.NPCID] && text == "I'll go and see this mage.":
		q.setBit(p, lotgBitAskedOldak)
		q.setStage(p, lotgStageMage)
	case event.NPCID == lotgCryptGhosts[4] && strings.HasPrefix(text, "Where is Yu'biusk"):
		q.setStage(p, lotgStageYubiuskKnow)
	}
}

func (q *landOfTheGoblins) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "5Ck1fo": // Grubfoot leaves
		q.setBit(p, lotgBitGrubfootLeft)
		q.setStage(p, lotgStageZanikTalk)
	case "8mebE2": // teleport to cave
		q.setStage(p, lotgStageCave)
		p81Move(p, lotgCaveTile)
	case "6cDx_0": // paid teleport
		if q.payForTeleport(p) {
			q.setStage(p, lotgStageCave)
			p81Move(p, lotgCaveTile)
		}
	case "gge_be": // Zanik enters temple, guards refuse
		q.setBit(p, lotgBitRefused)
		q.setStage(p, lotgStageRefused)
	case "Z18uaI", "EPc9qL": // Zanik escapes
		q.setBit(p, lotgBitZanikFreed)
		q.setStage(p, lotgStageFreed)
	case "jarIa4": // Bighead test done
		q.setBit(p, lotgBitTestDone)
		q.setStage(p, lotgStageTest)
	case "FS_LnE", "zSUlVq": // dream cutscene start
		q.setStage(p, lotgStageCutscene)
	case "YUdQ2P": // dream cutscene end
		q.setStage(p, lotgStageZanikTalk)
	case "UszKmx": // arrive Yu'biusk
		q.setStage(p, lotgStageYubiusk)
		p81Move(p, lotgYubiuskTile)
	case "Eh5lL0": // box sucks Zanik in
		q.setBit(p, lotgBitBoxOpened)
		q.setStage(p, lotgStageBox)
	case "oeHSHw": // player portal back
		p81Move(p, lotgLabReturnTile)
	case "dfkFWY": // quest complete
		if q.stage(p) >= lotgStageBox && !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "vioBcH": // Aggie white mail
		q.aggieWhiteMail(p)
	}
}

func (q *landOfTheGoblins) aggieWhiteMail(p *game.Player) {
	mail := 0
	for id := range lotgDyedMail {
		if p81Has(p, id, 1) {
			mail = id
			break
		}
	}
	if mail == 0 || !p81Has(p, lotgWhitefishItem, 1) || !p81Has(p, lotgCoinsItem, 5) {
		return
	}
	p81Delete(p, mail, 1)
	p81Delete(p, lotgWhitefishItem, 1)
	p81Delete(p, lotgCoinsItem, 5)
	p81Give(p, lotgWhiteMailItem, 1)
	p.SendMessage("You hand the goblin mail, whitefish, and payment to Aggie. She uses the whitefish to remove the dye from the goblin mail and then hands it back to you.")
}

func (q *landOfTheGoblins) allKeysHeld(p *game.Player) bool {
	for _, id := range lotgTribeKeys {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (q *landOfTheGoblins) pickpocketPriest(p *game.Player, tribe int) {
	if q.stage(p) < lotgStageTest {
		return
	}
	key := lotgTribeKeys[tribe]
	if p81Has(p, key, 1) {
		p.SendMessage("You already have this tribe's key.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Give(p, key, 1)
	p.SetAttribute(lotgAttrKeys, p81Attr(p, lotgAttrKeys)|(1<<tribe))
	p.Skills().AddExperiences(game.SkillThieving, 60)
	p.SendMessage("You pick the priest's pocket and take a key.")
	if q.allKeysHeld(p) {
		q.setStage(p, lotgStageKeys)
	}
}

func (q *landOfTheGoblins) handleNpcInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	for i, id := range lotgTribePriests {
		if event.NpcID == id && strings.Contains(strings.ToLower(p81NpcOptionOf(event)), "pickpocket") {
			q.pickpocketPriest(p, i)
			event.Handled = true
			return
		}
	}
	for i, id := range lotgTribeGuards {
		if event.NpcID == id && q.stage(p) >= lotgStageGoblin {
			// Enclave pass: tribe mail carried or worn.
			if p81Has(p, lotgTribeMail[i], 1) {
				p.SendMessage("The guard lets you pass into the enclave.")
			} else {
				p.SendMessage("The guard will not let you pass without the tribe's goblin mail.")
			}
			event.Handled = true
			return
		}
	}
	if lotgOldakIDs[event.NpcID] && q.stage(p) >= lotgStageBox && !q.quest.IsComplete(p) {
		// Anti-softlock completion: returning to Oldak
		// after the box completes even if the cutscene
		// completion step never fired.
		q.quest.Complete(p, CompleteOptions{})
		event.Handled = true
		return
	}
	if lotgEntranceGuards[event.NpcID] && q.stage(p) >= lotgStageCave && !q.goblinForm(p) {
		q.setBit(p, lotgBitRefused)
		q.setStage(p, lotgStageRefused)
	}
}

func (q *landOfTheGoblins) spawnTracked(p *game.Player, key string, npcID int, tile game.Location) {
	if q.tracked[p] == nil {
		q.tracked[p] = map[string]*game.NPC{}
	}
	if q.tracked[p][key] != nil {
		return
	}
	if npc := p81SpawnOwner(q.api, npcID, tile, p); npc != nil {
		q.tracked[p][key] = npc
	}
}

func (q *landOfTheGoblins) sayGraveName(p *game.Player, index int, tile game.Location) {
	if q.stage(p) < lotgStageCrypt {
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if p81Attr(p, lotgAttrCrypt)&(1<<index) != 0 {
		q.spawnTracked(p, "ghost", lotgCryptGhosts[index], tile)
		return
	}
	q.spawnTracked(p, "attacker", lotgCryptAttackers[index], tile)
	q.setStage(p, lotgCryptStages[index])
}

func (q *landOfTheGoblins) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	for i, id := range lotgCryptAttackers {
		if event.NpcID == id && q.stage(p) >= lotgStageCrypt {
			p.SetAttribute(lotgAttrCrypt, p81Attr(p, lotgAttrCrypt)|(1<<i))
			delete(q.tracked[p], "attacker")
			q.spawnTracked(p, "ghost", lotgCryptGhosts[i], event.Location)
			if i == len(lotgCryptAttackers)-1 {
				q.setStage(p, lotgStageStrongbones)
			}
			return
		}
	}
}

func (q *landOfTheGoblins) machineValues(p *game.Player) []int {
	values := make([]int, 3)
	for i, attr := range lotgPowerAttrs {
		values[i] = p81Attr(p, attr)
	}
	return values
}

func (q *landOfTheGoblins) adjustMachine(p *game.Player, relay, delta int) {
	if relay < 0 || relay > 2 {
		return
	}
	value := p81Attr(p, lotgPowerAttrs[relay]) + delta
	if value < 0 {
		value = 0
	}
	if value > 12 {
		value = 12
	}
	p.SetAttribute(lotgPowerAttrs[relay], value)
	q.syncVarbits(p)
}

func (q *landOfTheGoblins) confirmMachine(p *game.Player) bool {
	values := q.machineValues(p)
	for i := range lotgMachineTarget {
		if values[i] != lotgMachineTarget[i] {
			p.SendMessage("The machine hums, but the power distribution is wrong.")
			return false
		}
	}
	q.setStage(p, lotgStageYubiusk)
	p81Move(p, lotgYubiuskTile)
	q.play(p, lotgOldakYubiuskNPC, "through-the-fungus-ring-talking-to-oldak-upon-arrival")
	return true
}

func (q *landOfTheGoblins) handleMachineButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	child := event.ButtonID & 0xffff
	p := event.Player
	switch child {
	case 21, 23, 25:
		q.adjustMachine(p, (child-21)/2, 1)
	case 22, 24, 26:
		q.adjustMachine(p, (child-22)/2, -1)
	case 38:
		q.confirmMachine(p)
	default:
		return false
	}
	return true
}

func (q *landOfTheGoblins) handleSelectButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	child := event.ButtonID & 0xffff
	p := event.Player
	buttons := map[int]int{12: 1, 15: 2, 18: 3, 21: 4, 24: 5, 27: 6}
	if typ, ok := buttons[child]; ok {
		if q.pending == nil {
			q.pending = map[*game.Player]int{}
		}
		q.pending[p] = typ
		return true
	}
	if child == 30 {
		typ := q.pending[p]
		if typ < 1 || typ > 6 {
			typ = 1
		}
		p.SetAttribute(lotgAttrType, typ)
		p.SetAttribute(lotgAttrName, lotgGoblinNames[typ-1])
		q.setGoblinForm(p, true)
		q.setStage(p, lotgStageGoblin)
		return true
	}
	return false
}

func (q *landOfTheGoblins) drinkGoblinPotion(p *game.Player) {
	for i, id := range lotgGoblinPotions {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			if i+1 < len(lotgGoblinPotions) {
				p81Give(p, lotgGoblinPotions[i+1], 1)
			}
			break
		}
	}
	if p81Attr(p, lotgAttrType) < 1 {
		p.SetAttribute(lotgAttrType, 1)
		p.SetAttribute(lotgAttrName, lotgGoblinNames[0])
	}
	q.setGoblinForm(p, true)
	q.setStage(p, lotgStageGoblin)
	p.SendMessage("You turn into a goblin!")
}

func (q *landOfTheGoblins) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for _, id := range lotgGoblinPotions {
		if event.ItemID == id && q.stage(event.Player) >= lotgStagePotion {
			q.drinkGoblinPotion(event.Player)
			event.Handled = true
			return
		}
	}
}

func (q *landOfTheGoblins) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	switch {
	case pair[lotgBerriesItem] && pair[lotgToadflaxUnfItem]:
		if q.stage(p) < lotgStagePotion {
			return
		}
		p81Delete(p, lotgBerriesItem, 1)
		p81Delete(p, lotgToadflaxUnfItem, 1)
		p81Give(p, lotgGoblinPotion4, 1)
		p.Skills().AddExperiences(game.SkillHerblore, 110)
		p.SendMessage("You add the pharmakos berries to the toadflax potion.")
		event.Handled = true
	case pair[lotgBlackMushroom] && pair[lotgPestleItem]:
		p81Delete(p, lotgBlackMushroom, 1)
		p81Give(p, lotgBlackDyeItem, 1)
		p.SendMessage("You grind the black mushrooms into black dye.")
		event.Handled = true
	default:
		for dye, mail := range lotgDyeToMail {
			if pair[dye] && pair[lotgGoblinMailItem] {
				p81Delete(p, dye, 1)
				p81Delete(p, lotgGoblinMailItem, 1)
				p81Give(p, mail, 1)
				p.SendMessage("You dye the goblin mail.")
				event.Handled = true
				return
			}
		}
	}
}

func (q *landOfTheGoblins) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case lotgAggieIDs[event.NpcID] && (lotgDyedMail[event.ItemID] || event.ItemID == lotgWhitefishItem):
		q.aggieWhiteMail(p)
		event.Handled = true
	case lotgZanikIDs[event.NpcID] && event.ItemID == lotgSphereItem &&
		q.stage(p) >= lotgStagePrison && q.stage(p) < lotgStageFreed:
		p81Delete(p, lotgSphereItem, 1)
		q.setBit(p, lotgBitZanikFreed)
		q.setStage(p, lotgStageFreed)
		event.Handled = true
	case event.NpcID == 4079 || event.NpcID == 4080 || event.NpcID == 4081 || event.NpcID == 4082:
		// Hemenster spots: raw slimy eel bait catches whitefish.
		if event.ItemID == lotgRawSlimyEelItem && q.stage(p) >= lotgStageTest {
			p81Delete(p, lotgRawSlimyEelItem, 1)
			p81Give(p, lotgWhitefishItem, 1)
			q.setBit(p, lotgBitWhitefish)
			q.syncVarbits(p)
			p.SendMessage("You catch a whitefish.")
			event.Handled = true
		}
	}
}

func (q *landOfTheGoblins) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case lotgBushObj:
		if q.stage(p) < lotgStagePotion {
			p.SendMessage("You shouldn't just go picking berries from bushes that don't belong to you.")
		} else if p81FreeSlots(p) >= 1 {
			p81Give(p, lotgBerriesItem, 1)
			p.SendMessage("You pick some pharmakos berries.")
		}
		event.Handled = true
	case lotgMushroomsObj:
		if p81FreeSlots(p) >= 1 {
			p81Give(p, lotgBlackMushroom, 1)
			p.SendMessage("You pick some black mushrooms.")
		}
		event.Handled = true
	case lotgSphereCrateObj:
		q.setBit(p, lotgBitFoundSphere)
		if !p81Has(p, lotgSphereItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, lotgSphereItem, 1)
			p.SendMessage("You find a Dorgesh-kaan sphere in the crate.")
		}
		event.Handled = true
	case lotgArmourCrateObj:
		if !p81Has(p, lotgGoblinMailItem, 1) && p81FreeSlots(p) >= 1 {
			p81Give(p, lotgGoblinMailItem, 1)
			p.SendMessage("You find some goblin mail in the crate.")
		}
		event.Handled = true
	case lotgTempleDoorObj, lotgTempleHugeObj:
		if q.goblinForm(p) {
			q.setStage(p, lotgStageSphere)
			p81Move(p, lotgTempleInside)
		} else if q.stage(p) >= lotgStageCave {
			q.setBit(p, lotgBitRefused)
			q.setStage(p, lotgStageRefused)
			p.SendMessage("The guards refuse to let a human into the temple.")
		}
		event.Handled = true
	case lotgCryptGateObj:
		if q.allKeysHeld(p) {
			q.setBit(p, lotgBitCryptOpen)
			q.setStage(p, lotgStageCrypt)
			p.SendMessage("You unlock the crypt gate with the six tribal keys.")
		} else {
			p.SendMessage("The crypt gate is locked. You need the six tribal keys.")
		}
		event.Handled = true
	case lotgMachineObj, lotgMachineSetupObj:
		if q.stage(p) >= lotgStageMachine && q.stage(p) < lotgStageYubiusk {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterface(lotgMachineInterface)
			}
			// Anti-softlock fallback if interface clicks
			// never arrive: confirming at 9-4-1 works here.
			if q.machineValues(p)[0] == 9 && q.machineValues(p)[1] == 4 && q.machineValues(p)[2] == 1 {
				q.confirmMachine(p)
			}
			event.Handled = true
		}
	case lotgStrangeBoxObj:
		if q.stage(p) >= lotgStageYubiusk && q.stage(p) < lotgStageComplete {
			q.setBit(p, lotgBitBoxOpened)
			q.setStage(p, lotgStageBox)
			q.play(p, lotgZanikYubiuskNPC, "through-the-fungus-ring-a-strange-box")
			// Anti-softlock: returning to Oldak completes
			// even if the box cutscene steps never fire.
			event.Handled = true
		}
	default:
		for i, id := range lotgGraveObjects {
			if event.ObjectID == id {
				q.sayGraveName(p, i, event.Location)
				event.Handled = true
				return
			}
		}
	}
	// Completion fallback: stage 54 + talking to Oldak in
	// the lab is handled by the action step; the object
	// path above only opens the box.
}

func registerLandOfTheGoblins(rt *runtime, api *plugins.Api) *landOfTheGoblins {
	q := &landOfTheGoblins{
		rt: rt, api: api,
		tracked: map[*game.Player]map[string]*game.NPC{},
		pending: map[*game.Player]int{},
	}
	for _, attr := range []string{
		lotgAttrBits, lotgAttrKeys, lotgAttrCrypt, lotgAttrType,
		lotgAttrName, lotgAttrPower1, lotgAttrPower2, lotgAttrPower3,
	} {
		api.PersistAttribute(attr)
	}
	rewards := []XPReward{
		{SkillID: game.SkillAgility, Amount: 8000, Label: "Agility"},
		{SkillID: game.SkillHerblore, Amount: 8000, Label: "Herblore"},
		{SkillID: game.SkillThieving, Amount: 8000, Label: "Thieving"},
		{SkillID: game.SkillFishing, Amount: 8000, Label: "Fishing"},
	}
	scroll := 26583 // goblin potion (3)
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "land_of_the_goblins", Name: lotgPage,
		VarpID: lotgVarp, HasVarp: true,
		VarbitID: lotgVarbitStage, HasVarbit: true,
		StartedValue:    intPtr(lotgStageStarted),
		CompletionValue: intPtr(lotgStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		ScrollItemID:    &scroll,
		BuildJournal:    q.buildJournal,
		OnReward:        q.grantReward,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			q.handleNpcInteraction(event)
			return event.Handled
		},
		"Pickpocket": func(event *plugins.NpcInteractionEvent) bool {
			q.handleNpcInteraction(event)
			return event.Handled
		},
	})
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemAction(q.handleItemAction)
	selectButtons := []int{}
	for _, child := range []int{12, 15, 18, 21, 24, 27, 30} {
		selectButtons = append(selectButtons, (lotgSelectInterface<<16)|child)
	}
	api.OnInterfaceActionButton(selectButtons, q.handleSelectButton)
	machineButtons := []int{}
	for _, child := range []int{21, 22, 23, 24, 25, 26, 38} {
		machineButtons = append(machineButtons, (lotgMachineInterface<<16)|child)
	}
	api.OnInterfaceActionButton(machineButtons, q.handleMachineButton)
	api.OnObjectInteraction(q.handleObject)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.syncVarbits(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			for _, npc := range q.tracked[event.Player] {
				q.api.RemoveNpc(npc)
			}
			delete(q.tracked, event.Player)
			delete(q.pending, event.Player)
		}
	})
	return q
}
