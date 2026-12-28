package quests

import (
	"math"
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Tourist Trap (TouristTrap.Quest.js, 1,105 lines).
// Words come from "The Tourist Trap" transcript page;
// this file supplies variant selection, prose-condition
// answers, item hand-outs/consumption, the camp/mine/
// barrel object route and the final two-skill XP choice.
//
// Stages (varp 197): 1 Irena, 2 metal key, 4 entering
// the camp, 7 slave clothes, 8/9 mining camp guard, 10
// Al Shabim's task, 11/12 Captain Siad's plans, 13/15
// prototype dart, 16 Tenti pineapple, 17 guard
// distracted, 18-26 Ana's barrel route, 27 escaped to
// Shantay Pass, 30 complete. The cache keeps the camp
// captain (4636), Irena (6233/6234), the camp slave
// (6232) and the winch barrel / flatback cart (locs
// 18963/2682) as transform parents; varbits 2803/2805/
// 2807/2808/2809 (varp 907) are driven from the stage
// so the real character/loc, its options and transcript
// appear.

const (
	ttPage      = "The Tourist Trap"
	ttVarp      = 197
	ttStartHook = "quest:the-tourist-trap:start"

	ttStageStarted         = 1
	ttStageMetalKey        = 2
	ttStageEnteredCamp     = 4
	ttStageSlaveClothes    = 7
	ttStageGuardTalked     = 8
	ttStageLeftCamp        = 9
	ttStageShabimTask      = 10
	ttStageSearchedBook    = 11
	ttStageHasPlans        = 12
	ttStageDartTip         = 13
	ttStagePrototypeDart   = 15
	ttStageHasPineapple    = 16
	ttStageGuardDistracted = 17
	ttStageInDeepMine      = 18
	ttStageHasBarrel       = 19
	ttStageEastMine        = 20
	ttStageAnaInBarrel     = 21
	ttStageAnaOnCart       = 22
	ttStageAnaSentUp       = 23
	ttStageAnaSurface      = 24
	ttStageAnaOnCampCart   = 25
	ttStageEscaped         = 26
	ttStageReturned        = 27
	ttStageComplete        = 30

	ttVarbitMineSlave     = 2803 // 0 male slave, 1 escaping slave
	ttVarbitAnaState      = 2805 // 0 underground Ana, 1 hidden
	ttVarbitIrenaState    = 2807 // 0 sad, 1 happy
	ttVarbitAnaWinch      = 2808 // Ana in barrel west of winch
	ttVarbitCartAna       = 2809 // 0 empty, 1 Ana on it, 2 gone
	ttDriverBribeCoins    = 100
	ttQuestXP             = 4650
	ttDartFletchingXP     = 10
	ttFeathersRequired    = 10
	ttBronzeBarsRequired  = 1
	ttStageVersion        = 1
	ttCaptainNPC          = 4635
	ttSiadNPC             = 15049
	ttShabimNPC           = 4637
	ttDriverNPC           = 4653
	ttAnaNPC              = 4629
	ttEscapingSlaveNPC    = 4633
	ttAnaBarrelItem       = 1842
	ttBarrelItem          = 1841
	ttMetalKeyItem        = 1839
	ttWroughtKeyItem      = 1843
	ttBedabinKeyItem      = 1852
	ttDesertShirtItem     = 1833
	ttDesertRobeItem      = 1835
	ttDesertBootsItem     = 1837
	ttSlaveShirtItem      = 1844
	ttSlaveRobeItem       = 1845
	ttSlaveBootsItem      = 1846
	ttPlansItem           = 1850
	ttDartTipItem         = 1853
	ttDartItem            = 1849
	ttPineappleItem       = 1851
	ttBronzeBarItem       = 2349
	ttFeatherItem         = 314
	ttHammerItem          = 2347
	ttCoinsItem           = 995
	ttCellDoorKeyItem     = 1840
	ttBookcaseObject      = 2678
	ttChestObject         = 2677
	ttAnvilObject         = 2672
	ttCartAnaBarrelObject = 2681
	ttWinchBucketObject   = 18951
	ttWinchObject         = 18888
	ttMineCartObject      = 2684

	ttStageVersionAttr   = "the-tourist-trap:stage-version"
	ttLegacyVersionAttr  = "quest.the_tourist_trap.stage-version"
	ttSearchedBookAttr   = "the-tourist-trap:searched-bookcase"
	ttDistractedSiadAttr = "the-tourist-trap:distracted-siad"
	ttXPChoicesAttr      = "the-tourist-trap:xp-choices"
	ttCartAnaAttr        = "the-tourist-trap:cart-ana-retrieved"
	ttEscapingSlaveAttr  = "the-tourist-trap:escaping-slave-turned-back"

	ttGiveKeyStep        = "hY0BOS"
	ttCompleteStep       = "ByiIGp"
	ttShabimKeyStep      = "pdpFAf"
	ttShabimPineapple    = "NJ2t2J"
	ttShabimReplaceKey   = "AgNSAO"
	ttSlaveRobeStep      = "Q30ZW_"
	ttEscapingBackStep   = "nxSDg3"
	ttSiadDistractedStep = "HorYZZ"
	ttFeathersStep       = "XnpHhn"
	ttPineappleStep      = "A30Q5M"
	ttGuardTalkedStep    = "jZJCvV"
	ttCaptainAttackStep  = "elFnbt"
	ttCartAnaPickupStep  = "8u_7h_"
	ttDriverCoinsCond    = "UcVjZ2"

	ttCaptainKeyLine = "The mercenary captain drops a metal key on the floor. You quickly grab the key and add it to your inventory."
	ttCaptainKeyBox  = "The mercenary captain drops a metal key on the floor.<br>You quickly grab the key and add it to your inventory."
	ttPineappleVar   = "the-quest-for-tenti-s-using-the-tenti-pineapple-on-the-guard-in-the-cave"
	ttCartAnaSearch  = "the-deeper-mine-searching-the-full-barrel-by-the-mining-cart-after-sending-ana"
)

var (
	ttIrenaNPCs       = map[int]bool{4640: true, 4641: true, 6233: true, 6234: true}
	ttAnaNPCs         = map[int]bool{4629: true, 4630: true, 4677: true, 6230: true, 6231: true}
	ttMaleSlaveNPCs   = map[int]bool{4632: true, 4670: true, 4671: true}
	ttFemaleSlaveNPCs = map[int]bool{4631: true, 4672: true, 4673: true}
	ttMineGuardNPCs   = map[int]bool{
		4660: true, 4661: true, 4662: true, 4663: true, 4664: true,
		4665: true, 4666: true, 4667: true, 4668: true, 4669: true, 4678: true,
	}
	ttMercenaryGuardNPCs = map[int]bool{4656: true, 4657: true, 4658: true, 4659: true}
	ttCampGateObjects    = map[int]bool{2673: true, 2674: true}
	ttMineDoorObjects    = map[int]bool{2675: true, 2676: true, 2690: true, 2691: true}
	ttMineCaveObjects    = map[int]bool{2698: true, 2699: true}
	ttMineBarrelObjects  = map[int]bool{2680: true, 2681: true}
	ttAnaBarrelObjects   = map[int]bool{18963: true, 18962: true}
	ttCampCartObjects    = map[int]bool{2682: true, 18958: true, 18959: true}

	ttCampGateTile     = game.Location{X: 3274, Y: 3029, Z: 0}
	ttCampExitTile     = game.Location{X: 3272, Y: 3029, Z: 0}
	ttMineSurfaceTile  = game.Location{X: 3301, Y: 3036, Z: 0}
	ttMine1Tile        = game.Location{X: 3279, Y: 9427, Z: 0}
	ttDeepMineTile     = game.Location{X: 3284, Y: 9414, Z: 0}
	ttEastMineTile     = game.Location{X: 3318, Y: 9430, Z: 0}
	ttWestMineCartTile = game.Location{X: 3303, Y: 9417, Z: 0}
	ttCampWinchTile    = game.Location{X: 3279, Y: 3018, Z: 0}
	ttShantayPassTile  = game.Location{X: 3304, Y: 3112, Z: 0}
	ttCartAnaBarrelLoc = game.Location{X: 3303, Y: 9418, Z: 0}

	// Wiki skilling success charts (Mod Ash): Smithing
	// 24%-96%, Fletching 24%-99% (low/high out of 256).
	ttDartTipChance = [2]int{61, 245}
	ttDartChance    = [2]int{61, 254}

	ttXPChoiceSkills = map[string]int{
		"fletching.": game.SkillFletching,
		"agility.":   game.SkillAgility,
		"smithing.":  game.SkillSmithing,
		"thieving":   game.SkillThieving,
		"thieving.":  game.SkillThieving,
	}
)

type touristTrap struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// roll is the skilling success roll (tests pin it).
	roll func() float64
}

func (q *touristTrap) stage(p *game.Player) int { return q.quest.GetStage(p) }

func ttEquipped(p *game.Player, slot, itemID int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(slot).ID() == itemID
}

func (q *touristTrap) hasSlaveClothes(p *game.Player) bool {
	return (p83Held(p, ttSlaveShirtItem, 1) || ttEquipped(p, game.BodySlot, ttSlaveShirtItem)) &&
		(p83Held(p, ttSlaveRobeItem, 1) || ttEquipped(p, game.LegSlot, ttSlaveRobeItem)) &&
		(p83Held(p, ttSlaveBootsItem, 1) || ttEquipped(p, game.FeetSlot, ttSlaveBootsItem))
}

func (q *touristTrap) wearingSlaveClothes(p *game.Player) bool {
	return ttEquipped(p, game.BodySlot, ttSlaveShirtItem) &&
		ttEquipped(p, game.LegSlot, ttSlaveRobeItem) &&
		ttEquipped(p, game.FeetSlot, ttSlaveBootsItem)
}

func (q *touristTrap) hasDesertInInventory(p *game.Player) bool {
	return p83Held(p, ttDesertShirtItem, 1) && p83Held(p, ttDesertRobeItem, 1) &&
		p83Held(p, ttDesertBootsItem, 1)
}

func (q *touristTrap) hasDesertClothes(p *game.Player) bool {
	return (p83Held(p, ttDesertShirtItem, 1) || ttEquipped(p, game.BodySlot, ttDesertShirtItem)) &&
		(p83Held(p, ttDesertRobeItem, 1) || ttEquipped(p, game.LegSlot, ttDesertRobeItem)) &&
		(p83Held(p, ttDesertBootsItem, 1) || ttEquipped(p, game.FeetSlot, ttDesertBootsItem))
}

func ttSkillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	if level := p.Skills().CurrentLevel(skill); level > 0 {
		return level
	}
	return 1
}

// applyVarbits keeps the cache's transform varbits in
// step with the quest (applyVarbits).
func (q *touristTrap) applyVarbits(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	stage := q.stage(p)
	escaping := stage >= ttStageSlaveClothes && !p83AttrBool(p, ttEscapingSlaveAttr)
	anaInBarrel := p83Held(p, ttAnaBarrelItem, 1)
	set := func(varbit, value int) {
		if sender.GetVarbit(varbit) != value {
			sender.SendVarbit(varbit, value)
		}
	}
	boolInt := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	set(ttVarbitMineSlave, boolInt(escaping))
	set(ttVarbitAnaState, boolInt(stage >= ttStageAnaInBarrel))
	set(ttVarbitIrenaState, boolInt(stage >= ttStageReturned))
	set(ttVarbitAnaWinch, boolInt(stage >= ttStageAnaSurface &&
		stage < ttStageAnaOnCampCart && !anaInBarrel))
	cart := 0
	if stage >= ttStageReturned {
		cart = 2
	} else if stage >= ttStageAnaOnCampCart {
		cart = 1
	}
	set(ttVarbitCartAna, cart)
}

func (q *touristTrap) advance(p *game.Player, stage int) bool {
	p.SetAttribute(ttStageVersionAttr, ttStageVersion)
	changed := q.stage(p) < stage
	if changed {
		q.quest.SetStage(p, stage)
	}
	q.applyVarbits(p)
	return changed
}

func (q *touristTrap) giveItem(p *game.Player, itemID, amount int) bool {
	inventory := p.Inventory()
	before := inventory.GetAmount(itemID)
	if inventory.GetFreeSlots() < 1 && before == 0 {
		inventory.Full()
		p.SendMessage("Not enough space in your inventory.")
		return false
	}
	inventory.Adds(itemID, amount)
	return inventory.GetAmount(itemID) >= before+amount
}

func (q *touristTrap) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ttStageComplete:
		return []string{
			"<str>I rescued Ana from the desert mining camp.</str>",
			"<str>I returned her safely to Irena.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ttStageReturned:
		return []string{"Ana is in a barrel.", "I must return her to <col=800000>Irena</col> south of the Shantay Pass."}
	case stage >= ttStageEscaped:
		return []string{"I escaped the mining camp with Ana.", "I must take her to <col=800000>Irena</col>."}
	case stage >= ttStageAnaOnCampCart:
		return []string{"Ana is on the wooden cart.", "I must escape the camp with the mine cart driver."}
	case stage >= ttStageAnaInBarrel:
		return []string{"Ana is hidden in a barrel.", "I must get her to the surface and onto the wooden cart."}
	case stage >= ttStageHasBarrel:
		return []string{"I have found a barrel in the deeper mine.", "I need to find <col=800000>Ana</col> and put her in it."}
	case stage >= ttStageGuardDistracted:
		return []string{"The guard is distracted by the Tenti pineapple.", "I should enter the deeper mine."}
	case stage >= ttStageHasPineapple:
		return []string{"Al Shabim gave me a Tenti pineapple.", "I should use it on the guard by the cave opening."}
	case stage >= ttStagePrototypeDart:
		return []string{"I have a prototype dart.", "I should bring it to <col=800000>Al Shabim</col>."}
	case stage >= ttStageDartTip:
		return []string{"I have a prototype dart tip.", "I need to attach 10 feathers to it."}
	case stage >= ttStageHasPlans:
		return []string{"I have the technical plans.", "I should make a prototype dart on the experimental anvil."}
	case stage >= ttStageShabimTask:
		return []string{"Al Shabim wants Captain Siad's technical plans.", "I must search his bookcase, distract him and open his chest."}
	case stage >= ttStageSlaveClothes:
		return []string{"I am disguised as a slave.", "I should talk to the guard in the mine, then report to <col=800000>Al Shabim</col>."}
	case stage >= ttStageMetalKey:
		return []string{"I have the mining camp key.", "I should enter the camp in desert clothes and trade them for slave clothes."}
	case stage >= ttStageStarted:
		return []string{"Irena's daughter Ana is imprisoned in the mining camp.", "I should deal with the <col=800000>Mercenary Captain</col>."}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>Irena</col>",
			"at the Shantay Pass.",
			"It requires 20 Smithing and 10 Fletching.",
		}
	}
}

func (q *touristTrap) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	text := strings.ToLower(strings.TrimSpace(event.Option))
	if ttMaleSlaveNPCs[event.NPCID] && text == "yes, i'll trade." {
		q.tradeForSlaveClothes(p)
		return
	}
	if event.NPCID == ttShabimNPC {
		if text != "i am looking for a pineapple." {
			return
		}
		if q.stage(p) < ttStageHasPineapple || q.stage(p) >= ttStageInDeepMine {
			return
		}
		if p83Held(p, ttPineappleItem, 1) {
			return
		}
		q.giveItem(p, ttPineappleItem, 1)
		return
	}
	if !ttIrenaNPCs[event.NPCID] || q.stage(p) < ttStageReturned {
		return
	}
	skill, ok := ttXPChoiceSkills[text]
	if !ok {
		return
	}
	chosen := p83AttrInt(p, ttXPChoicesAttr)
	if chosen >= 2 {
		return
	}
	p.SetAttribute(ttXPChoicesAttr, chosen+1)
	p.Skills().AddExperiences(skill, ttQuestXP)
	label := strings.TrimSuffix(event.Option, ".")
	p.SendMessage("You gain 4,650 " + label + " experience.")
}

func (q *touristTrap) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := plugins.DialogueVariant
	switch {
	case ttIrenaNPCs[ctx.NpcID]:
		switch {
		case stage == 0:
			return variant("starting-off")
		case stage >= ttStageReturned && stage < ttStageComplete:
			if p83AttrInt(p, ttXPChoicesAttr) > 0 {
				return variant("finishing-up-talking-to-irena-after-choosing-the-first-skill")
			}
			if p83Held(p, ttAnaBarrelItem, 1) {
				return variant("finishing-up-talking-to-irena-while-holding-ana-in-a-barrel")
			}
			return variant("finishing-up-talking-to-irena-after-rescuing-ana")
		case stage >= ttStageComplete:
			return variant("standard-dialogue-after-tourist-trap")
		default:
			return variant("starting-off-talking-to-irena-again")
		}
	case ttAnaNPCs[ctx.NpcID]:
		if stage >= ttStageAnaInBarrel {
			return variant("the-deeper-mine-talking-to-ana-talking-to-ana-again")
		}
		return variant("the-deeper-mine-talking-to-ana")
	case ttFemaleSlaveNPCs[ctx.NpcID]:
		return plugins.DialogueVariantOnPage("Female slave", "overhead-dialogue-when-spoken-to")
	case ctx.NpcID == ttEscapingSlaveNPC:
		return variant("inside-the-camp-talking-to-the-escaping-slave")
	case ttMaleSlaveNPCs[ctx.NpcID]:
		switch {
		case q.hasSlaveClothes(p):
			return variant("inside-the-camp-talking-to-the-male-slave-while-wearing-slave-clothes")
		case q.hasDesertClothes(p):
			return variant("inside-the-camp-talking-to-the-male-slave-after-he-offers-to-trade")
		case stage >= ttStageSlaveClothes:
			return variant("inside-the-camp-talking-to-the-male-slave-after-losing-the-slave-clothes")
		default:
			return variant("inside-the-camp-talking-to-male-slave-by-the-mine-door-entrance")
		}
	case ttMineGuardNPCs[ctx.NpcID]:
		switch {
		case stage >= ttStageGuardDistracted:
			return variant("the-quest-for-tenti-s-talking-to-the-guard-in-the-cave-after-giving-him-the-tenti-pineapple")
		case stage == ttStageHasPineapple && p83Held(p, ttPineappleItem, 1):
			return variant(ttPineappleVar)
		default:
			return variant("getting-a-tenti-pineapple-talking-to-the-guard-by-the-cave-opening")
		}
	case ctx.NpcID == ttShabimNPC:
		switch {
		case p83Held(p, ttDartItem, 1):
			return variant("the-quest-for-tenti-s-talking-to-al-shabim-while-holding-the-prototype-dart")
		case p83Held(p, ttPlansItem, 1):
			return variant("the-quest-for-tenti-s-talking-to-al-shabim-while-holding-the-technical-plans")
		case stage >= ttStageHasPineapple && stage < ttStageInDeepMine:
			if p83Held(p, ttPineappleItem, 1) {
				return variant("the-quest-for-tenti-s-talking-to-al-shabim-with-the-pineapple-in-bank-or-inventory")
			}
			return variant("the-quest-for-tenti-s-talking-to-al-shabim-after-losing-the-pineapple")
		case stage >= ttStageShabimTask && !p83Held(p, ttBedabinKeyItem, 1) && stage < ttStageHasPlans:
			return variant("the-quest-for-tenti-s-after-losing-the-bedabin-key")
		case stage >= ttStageShabimTask || stage >= ttStageLeftCamp:
			return variant("the-quest-for-tenti-s-talking-to-al-shabim")
		default:
			return variant("getting-into-the-camp-talking-to-al-shabim-after-accepting-to-kill-al-zaba-bhasim")
		}
	case ctx.NpcID == ttCaptainNPC:
		if stage >= ttStageStarted {
			return variant("getting-into-the-camp-talking-to-the-mercenary-captain")
		}
		return variant("getting-into-the-camp-talking-to-a-mercenary")
	case ctx.NpcID == ttSiadNPC:
		if stage >= ttStageComplete {
			return variant("standard-dialogue-after-the-tourist-trap")
		}
		return variant("the-quest-for-tenti-s-talking-to-captain-siad")
	case ctx.NpcID == ttDriverNPC:
		if stage >= ttStageAnaOnCampCart {
			return variant("returning-to-the-surface-talking-to-mine-cart-driver")
		}
		return variant("inside-the-camp-talking-to-the-mine-cart-driver")
	}
	return nil
}

func (q *touristTrap) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	known := ttIrenaNPCs[event.NpcID] || ttAnaNPCs[event.NpcID] ||
		ttMaleSlaveNPCs[event.NpcID] || event.NpcID == ttEscapingSlaveNPC ||
		ttMineGuardNPCs[event.NpcID] || event.NpcID == ttShabimNPC ||
		event.NpcID == ttCaptainNPC || event.NpcID == ttSiadNPC ||
		event.NpcID == ttDriverNPC
	if !known {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	has := func(itemID, amount int) bool { return p83Held(p, itemID, amount) }
	answer := func(v bool) *bool { return &v }
	switch {
	case event.NpcID == ttDriverNPC && event.HasStepID && event.StepID == ttDriverCoinsCond:
		return answer(!has(ttCoinsItem, ttDriverBribeCoins))
	case strings.Contains(value, "does not have 5 coins"):
		return answer(!has(ttCoinsItem, 5))
	case strings.Contains(value, "has any filled waterskins"):
		return answer(false)
	case strings.Contains(value, "already placed a bet"):
		return answer(true)
	case strings.Contains(value, "doesn't have enough gold"),
		strings.Contains(value, "does not have enough coins"):
		return answer(false)
	case strings.Contains(value, "not wearing slave clothes"):
		return answer(!q.wearingSlaveClothes(p))
	case strings.Contains(value, "has the slave clothes"):
		return answer(q.hasSlaveClothes(p))
	case strings.Contains(value, "lost the slave clothes"):
		return answer(!q.hasSlaveClothes(p))
	case strings.Contains(value, "does not have the wrought iron key"):
		return answer(!has(ttWroughtKeyItem, 1))
	case strings.Contains(value, "does not have the metal key"):
		return answer(!has(ttMetalKeyItem, 1))
	case strings.Contains(value, "does not have the bedabin key"):
		return answer(!has(ttBedabinKeyItem, 1))
	case strings.Contains(value, "does not have the cell door key"):
		return answer(!has(ttCellDoorKeyItem, 1))
	case strings.Contains(value, "holding the key"):
		return answer(has(ttWroughtKeyItem, 1) || has(ttMetalKeyItem, 1))
	case strings.Contains(value, "player is holding ana in a barrel"):
		return answer(has(ttAnaBarrelItem, 1))
	case strings.Contains(value, "already has a barrel"):
		return answer(has(ttAnaBarrelItem, 1))
	case strings.Contains(value, "has no inventory space"):
		return answer(p.Inventory().IsFull())
	case strings.Contains(value, "missing the desert robe, desert shirt, and desert boots"):
		return answer(!q.hasDesertClothes(p))
	case strings.Contains(value, "missing the desert robe and desert shirt"):
		return answer(!has(ttDesertRobeItem, 1) && !has(ttDesertShirtItem, 1))
	case strings.Contains(value, "missing the desert shirt and desert boots"):
		return answer(!has(ttDesertShirtItem, 1) && !has(ttDesertBootsItem, 1))
	case strings.Contains(value, "missing the desert robe and desert boots"):
		return answer(!has(ttDesertRobeItem, 1) && !has(ttDesertBootsItem, 1))
	case strings.Contains(value, "missing the desert robe"):
		return answer(!has(ttDesertRobeItem, 1))
	case strings.Contains(value, "missing the desert shirt"):
		return answer(!has(ttDesertShirtItem, 1))
	case strings.Contains(value, "missing the desert boots"):
		return answer(!has(ttDesertBootsItem, 1))
	case strings.Contains(value, "seen the sailing book"):
		return answer(p83AttrBool(p, ttSearchedBookAttr))
	case strings.Contains(value, "talked to al shabim about the plans"):
		return answer(q.stage(p) >= ttStageShabimTask)
	case strings.Contains(value, "already had the key in the bank"):
		return answer(false)
	case strings.Contains(value, "no inventory space"),
		strings.Contains(value, "no free inventory"):
		return answer(p.Inventory().IsFull())
	}
	return nil
}

func (q *touristTrap) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !ttIrenaNPCs[event.NPCID] || event.Hook != ttStartHook {
		return
	}
	if q.stage(event.Player) == 0 {
		q.advance(event.Player, ttStageStarted)
	}
}

// handleDriverLine commits the riot/bribe agreement on
// continuing the accepting line (handleDriverAgreement).
func (q *touristTrap) handleDriverLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ttDriverNPC || q.stage(event.Player) != ttStageAnaOnCampCart {
		return
	}
	riot := event.Text == "Oh, right... Okay, you'd better jump in the cart then! Quickly!"
	bribe := event.Text == "Okay, get in the back of the cart then!"
	if !riot && !bribe {
		return
	}
	event.After = func() {
		p := event.Player
		if q.stage(p) != ttStageAnaOnCampCart {
			return
		}
		if bribe {
			if p.Inventory().GetAmount(ttCoinsItem) < ttDriverBribeCoins {
				p.SendMessage("You no longer have enough coins.")
				return
			}
			p.Inventory().DeleteNumber(ttCoinsItem, ttDriverBribeCoins)
		}
		q.advance(p, ttStageEscaped)
	}
}

func (q *touristTrap) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case ttCaptainAttackStep:
		if event.NPCID != ttCaptainNPC || q.stage(p) < ttStageStarted ||
			event.NPC == nil || !event.NPC.IsRegistered() {
			return
		}
		event.Handled = true
		event.End = true
		if sender := questSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		event.NPC.GetCombat().Attack(&p.Mobile)
	case ttGiveKeyStep:
		if !ttIrenaNPCs[event.NPCID] || p83Held(p, ttWroughtKeyItem, 1) {
			return
		}
		q.giveItem(p, ttWroughtKeyItem, 1)
	case ttShabimKeyStep:
		if event.NPCID != ttShabimNPC {
			return
		}
		if p83Held(p, ttBedabinKeyItem, 1) {
			q.advance(p, ttStageShabimTask)
			return
		}
		if q.giveItem(p, ttBedabinKeyItem, 1) {
			q.advance(p, ttStageShabimTask)
		}
	case ttShabimReplaceKey:
		if event.NPCID != ttShabimNPC || p83Held(p, ttBedabinKeyItem, 1) {
			return
		}
		q.giveItem(p, ttBedabinKeyItem, 1)
	case ttShabimPineapple:
		if event.NPCID != ttShabimNPC {
			return
		}
		if q.stage(p) >= ttStageHasPineapple || p83Held(p, ttPineappleItem, 1) {
			return
		}
		if !q.giveItem(p, ttPineappleItem, 1) {
			return
		}
		// Only the prototype dart changes hands; the
		// plans stay for the anvil.
		p.Inventory().DeleteNumber(ttDartItem, 1)
		q.advance(p, ttStageHasPineapple)
	case ttEscapingBackStep:
		if event.NPCID != ttEscapingSlaveNPC {
			return
		}
		p.SetAttribute(ttEscapingSlaveAttr, true)
		q.applyVarbits(p)
	case ttSlaveRobeStep:
		if !ttMaleSlaveNPCs[event.NPCID] {
			return
		}
		q.tradeForSlaveClothes(p)
	case ttSiadDistractedStep:
		if event.NPCID != ttSiadNPC || !p83AttrBool(p, ttSearchedBookAttr) {
			return
		}
		p.SetAttribute(ttDistractedSiadAttr, true)
		q.advance(p, ttStageSearchedBook)
	case ttGuardTalkedStep:
		if !ttMineGuardNPCs[event.NPCID] {
			return
		}
		if q.stage(p) >= ttStageSlaveClothes {
			q.advance(p, ttStageGuardTalked)
		}
	case ttPineappleStep:
		if !ttMineGuardNPCs[event.NPCID] || q.stage(p) != ttStageHasPineapple ||
			!p83Held(p, ttPineappleItem, 1) {
			return
		}
		p.Inventory().DeleteNumber(ttPineappleItem, 1)
		q.advance(p, ttStageGuardDistracted)
	case ttCartAnaPickupStep:
		if event.NPCID != ttAnaNPC || q.stage(p) != ttStageAnaSentUp ||
			p83Held(p, ttAnaBarrelItem, 1) || p83AttrBool(p, ttCartAnaAttr) ||
			!q.giveItem(p, ttAnaBarrelItem, 1) {
			event.Handled = true
			return
		}
		p.SetAttribute(ttCartAnaAttr, true)
	case ttFeathersStep:
		if !p.Inventory().Contains(ttDartTipItem) {
			return
		}
		p.Inventory().DeleteNumber(ttDartTipItem, 1)
		if !p83Held(p, ttDartItem, 1) {
			p.Inventory().Adds(ttDartItem, 1)
		}
		q.advance(p, ttStagePrototypeDart)
	case ttCompleteStep:
		if !ttIrenaNPCs[event.NPCID] {
			return
		}
		if q.stage(p) < ttStageReturned || q.quest.IsComplete(p) {
			return
		}
		p.Inventory().DeleteNumber(ttAnaBarrelItem, 1)
		q.quest.Complete(p, CompleteOptions{})
		event.Handled = true
		event.End = true
	}
}

func (q *touristTrap) tradeForSlaveClothes(p *game.Player) bool {
	if q.hasSlaveClothes(p) {
		return false
	}
	if !q.hasDesertInInventory(p) {
		p.SendMessage("I need a desert robe, a desert shirt and desert boots if you want these clothes off me.")
		return false
	}
	p.Inventory().DeleteNumber(ttDesertShirtItem, 1)
	p.Inventory().DeleteNumber(ttDesertRobeItem, 1)
	p.Inventory().DeleteNumber(ttDesertBootsItem, 1)
	p.Inventory().Adds(ttSlaveRobeItem, 1)
	p.Inventory().Adds(ttSlaveShirtItem, 1)
	p.Inventory().Adds(ttSlaveBootsItem, 1)
	q.advance(p, ttStageSlaveClothes)
	return true
}

func (q *touristTrap) grantPlans(p *game.Player) bool {
	if p83Held(p, ttPlansItem, 1) {
		return true
	}
	if !q.giveItem(p, ttPlansItem, 1) {
		return false
	}
	q.advance(p, ttStageHasPlans)
	return true
}

// handleDropContext owns the captain's automatic key
// reward so the shared drop-table row cannot also leave
// a ground key.
func (q *touristTrap) handleDropContext(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || event.NpcID != ttCaptainNPC ||
		event.Player == nil || event.Context == nil ||
		q.stage(event.Player) < ttStageStarted {
		return
	}
	p := event.Player
	if event.Context.HandledItemIDs == nil {
		event.Context.HandledItemIDs = map[int]bool{}
	}
	if p83Held(p, ttMetalKeyItem, 1) {
		event.Context.HandledItemIDs[ttMetalKeyItem] = true
	} else if q.giveItem(p, ttMetalKeyItem, 1) {
		event.Context.HandledItemIDs[ttMetalKeyItem] = true
		p.SendMessage(ttCaptainKeyLine)
		p83ItemStatement(p, ttMetalKeyItem, ttCaptainKeyBox)
	}
}

func (q *touristTrap) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	killer := event.Killer
	if ttMercenaryGuardNPCs[event.NpcID] {
		if q.stage(killer) < ttStageMetalKey || p83Held(killer, ttMetalKeyItem, 1) {
			return
		}
		if !q.giveItem(killer, ttMetalKeyItem, 1) {
			killer.SendMessage("The guard drops a metal key, but you have no space to pick it up.")
			return
		}
		killer.SendMessage("The guard drops a metal key. You pick it up.")
		return
	}
	if event.NpcID != ttCaptainNPC || q.stage(killer) < ttStageStarted {
		return
	}
	q.advance(killer, ttStageMetalKey)
}

func (q *touristTrap) inMiningCamp(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 3274 && loc.X <= 3305 && loc.Y >= 3014 && loc.Y <= 3037
}

func (q *touristTrap) hasKey(p *game.Player, itemID int) bool {
	if p83Held(p, itemID, 1) {
		return true
	}
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	q.api.EmitCustomEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

func (q *touristTrap) openCampGate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !ttCampGateObjects[event.ObjectID] {
		return false
	}
	p := event.Player
	stage := q.stage(p)
	leave := func() bool {
		p.SendMessage("You leave the mining camp.")
		p83MoveTo(p, ttCampExitTile)
		return true
	}
	switch {
	case stage >= ttStageGuardTalked && stage < ttStageShabimTask:
		p.SendMessage("You leave the mining camp.")
		q.advance(p, ttStageLeftCamp)
		p83MoveTo(p, ttCampExitTile)
		return true
	case stage >= ttStageHasPlans && stage < ttStageHasPineapple:
		return leave()
	case q.inMiningCamp(p):
		// Guards only search on the way in.
		return leave()
	}
	if !q.hasKey(p, ttMetalKeyItem) {
		p.SendMessage("This gate needs a key in order to be opened.")
		return true
	}
	if !q.hasDesertClothes(p) && !q.hasSlaveClothes(p) {
		p.SendMessage("The guards will not let you in without desert clothes.")
		return true
	}
	p.SendMessage("The guards search you thoroughly as you go through the gates.")
	if stage < ttStageShabimTask {
		q.advance(p, ttStageEnteredCamp)
	}
	p83MoveTo(p, ttCampGateTile)
	return true
}

func (q *touristTrap) openMineDoor(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !ttMineDoorObjects[event.ObjectID] {
		return false
	}
	p := event.Player
	if event.ObjectID == 2690 || event.ObjectID == 2691 {
		p.SendMessage("You return to the surface.")
		if q.stage(p) >= ttStageGuardTalked && q.stage(p) < ttStageHasPlans {
			q.advance(p, ttStageLeftCamp)
		}
		p83MoveTo(p, ttMineSurfaceTile)
		return true
	}
	if !q.wearingSlaveClothes(p) {
		p.SendMessage("Only slaves may go down there.")
		return true
	}
	if q.stage(p) < ttStageEnteredCamp {
		q.advance(p, ttStageEnteredCamp)
	}
	p.SendMessage("The doors open with some effort!")
	p83MoveTo(p, ttMine1Tile)
	return true
}

func (q *touristTrap) enterDeepMine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !ttMineCaveObjects[event.ObjectID] {
		return false
	}
	p := event.Player
	if q.stage(p) < ttStageGuardDistracted {
		return false
	}
	if q.stage(p) >= ttStageAnaSentUp {
		p.SendMessage("You return to the surface.")
		p83MoveTo(p, ttMine1Tile)
		return true
	}
	p.SendMessage("You walk into the darkness of the cavern...")
	q.advance(p, ttStageInDeepMine)
	p83MoveTo(p, ttDeepMineTile)
	return true
}

func (q *touristTrap) searchBookcase(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttBookcaseObject {
		return false
	}
	p := event.Player
	if q.stage(p) >= ttStageShabimTask {
		p.SetAttribute(ttSearchedBookAttr, true)
		p.SendMessage("You notice several books on the subject of sailing.")
	}
	return true
}

func (q *touristTrap) openChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttChestObject {
		return false
	}
	p := event.Player
	if q.stage(p) < ttStageShabimTask {
		return true
	}
	switch {
	case !p83Held(p, ttBedabinKeyItem, 1):
		p.SendMessage("This chest needs a key to unlock it.")
	case !p83AttrBool(p, ttDistractedSiadAttr):
		p.SendMessage("The captain spots you before you manage to open the chest...")
	case !p83AttrBool(p, ttSearchedBookAttr):
		p.SendMessage("You have not found anything to talk to the captain about.")
	default:
		if q.grantPlans(p) {
			p.SendMessage("While the Captain's distracted, you quickly unlock the chest and take the plans.")
		}
	}
	return true
}

// succeeds is OSRS's skilling roll: low at level 1 to
// high at 99, out of 256.
func (q *touristTrap) succeeds(chance [2]int, level int) bool {
	clamped := min(99, max(1, level))
	low, high := float64(chance[0]), float64(chance[1])
	probability := (1 + math.Floor(low*float64(99-clamped)/98+
		high*float64(clamped-1)/98+0.5)) / 256
	return q.roll() < probability
}

func (q *touristTrap) useAnvil(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttAnvilObject {
		return false
	}
	p := event.Player
	if q.stage(p) < ttStageHasPlans {
		return true
	}
	switch {
	case p83Held(p, ttDartItem, 1) || p83Held(p, ttDartTipItem, 1):
		p.SendMessage("You have already made the prototype dart.")
	case !p83Held(p, ttPlansItem, 1) || !p83Held(p, ttHammerItem, 1) ||
		!p83Held(p, ttBronzeBarItem, ttBronzeBarsRequired):
		p.SendMessage("You need the technical plans, a hammer and a bronze bar.")
	case ttSkillLevel(p, game.SkillSmithing) < 20:
		p.SendMessage("You need a Smithing level of 20 to make the prototype dart tip.")
	case !q.succeeds(ttDartTipChance, ttSkillLevel(p, game.SkillSmithing)):
		// The bar may be destroyed on failure (rate
		// unrecorded); upstream keeps it.
		p.SendMessage("You fail to forge the prototype dart tip.")
	default:
		p.Inventory().DeleteNumber(ttBronzeBarItem, ttBronzeBarsRequired)
		if !q.giveItem(p, ttDartTipItem, 1) {
			p.Inventory().Adds(ttBronzeBarItem, ttBronzeBarsRequired)
			return true
		}
		p.SendMessage("You follow the plans carefully and forge a prototype dart tip.")
		q.advance(p, ttStageDartTip)
	}
	return true
}

func (q *touristTrap) lookBarrel(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	switch {
	case ttAnaBarrelObjects[event.ObjectID]:
		event.Player.SendMessage("You look into the barrel and see Ana.")
		return true
	case ttMineBarrelObjects[event.ObjectID]:
		event.Player.SendMessage("This looks like a mining barrel.")
		return true
	}
	return false
}

func (q *touristTrap) searchBarrel(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if event.ObjectID == ttCartAnaBarrelObject && event.Location == ttCartAnaBarrelLoc &&
		q.stage(p) == ttStageAnaSentUp {
		if p83Held(p, ttAnaBarrelItem, 1) || p83AttrBool(p, ttCartAnaAttr) {
			p.SendMessage("The barrel is empty.")
			return true
		}
		// Old stage-23 saves cannot distinguish blocked
		// retrieval from prior loading; one recovery.
		q.rt.startTranscript(p, ttAnaNPC, ttPage, ttCartAnaSearch, nil)
		return true
	}
	if ttAnaBarrelObjects[event.ObjectID] {
		switch {
		case q.stage(p) < ttStageAnaSurface || q.stage(p) >= ttStageAnaOnCampCart:
			p.SendMessage("This looks like an interesting mining barrel.")
		case p83Held(p, ttAnaBarrelItem, 1):
			p.SendMessage("The barrel is empty.")
		default:
			if q.giveItem(p, ttAnaBarrelItem, 1) {
				p.SendMessage("You search the barrel and find Ana.")
				q.advance(p, ttStageAnaSurface)
			}
		}
		return true
	}
	if !ttMineBarrelObjects[event.ObjectID] {
		return false
	}
	if q.stage(p) < ttStageInDeepMine {
		return true
	}
	if p83Held(p, ttAnaBarrelItem, 1) || p83Held(p, ttBarrelItem, 1) {
		p.SendMessage("You can only manage one of these at a time.")
		return true
	}
	if q.giveItem(p, ttBarrelItem, 1) {
		p.SendMessage("You take the barrel, it's not that heavy, just awkward.")
		q.advance(p, ttStageHasBarrel)
	}
	return true
}

func (q *touristTrap) searchMineCart(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttMineCartObject {
		return false
	}
	p := event.Player
	switch q.stage(p) {
	case ttStageHasBarrel:
		p.SendMessage("You squeeze yourself into the cart.")
		q.advance(p, ttStageEastMine)
		p83MoveTo(p, ttEastMineTile)
	case ttStageAnaOnCart:
		p.SendMessage("The cart returns to the barrel loading room.")
		q.advance(p, ttStageAnaSentUp)
		p83MoveTo(p, ttWestMineCartTile)
	}
	return true
}

func (q *touristTrap) useWinchBucket(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttWinchBucketObject {
		return false
	}
	p := event.Player
	if q.stage(p) < ttStageAnaSentUp {
		return false
	}
	if p83Held(p, ttAnaBarrelItem, 1) {
		before := p.Inventory().GetAmount(ttAnaBarrelItem)
		p.Inventory().DeleteNumber(ttAnaBarrelItem, 1)
		if p.Inventory().GetAmount(ttAnaBarrelItem) != before-1 {
			return true
		}
		p.SetAttribute(ttCartAnaAttr, true)
	}
	p.SendMessage("You place Ana in the winch bucket and send her to the surface.")
	q.advance(p, ttStageAnaSentUp)
	return true
}

func (q *touristTrap) operateWinch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != ttWinchObject {
		return false
	}
	p := event.Player
	if q.stage(p) < ttStageAnaSentUp {
		return false
	}
	p.SendMessage("You operate the winch and haul the barrel containing Ana onto the side.")
	q.advance(p, ttStageAnaSurface)
	p83MoveTo(p, ttCampWinchTile)
	return true
}

func (q *touristTrap) searchWoodenCart(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !ttCampCartObjects[event.ObjectID] {
		return false
	}
	p := event.Player
	switch q.stage(p) {
	case ttStageEscaped:
		p.SendMessage("You climb onto the cart and escape the camp.")
		if !p83Held(p, ttAnaBarrelItem, 1) && !q.giveItem(p, ttAnaBarrelItem, 1) {
			p.SendMessage("You have no space for Ana in the barrel.")
			return true
		}
		q.advance(p, ttStageReturned)
		p83MoveTo(p, ttShantayPassTile)
		return true
	case ttStageAnaSurface:
		if !p83Held(p, ttAnaBarrelItem, 1) {
			return false
		}
		p.Inventory().DeleteNumber(ttAnaBarrelItem, 1)
		p.SendMessage("You place Ana in the barrel carefully on the cart.")
		q.advance(p, ttStageAnaOnCampCart)
		return true
	}
	return false
}

func (q *touristTrap) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == ttBarrelItem && ttAnaNPCs[event.NpcID] &&
		q.stage(p) >= ttStageEastMine:
		event.Handled = true
		p.Inventory().DeleteNumber(ttBarrelItem, 1)
		p.Inventory().Adds(ttAnaBarrelItem, 1)
		p.SendMessage("You hide Ana in a barrel.")
		q.advance(p, ttStageAnaInBarrel)
	case event.ItemID == ttPineappleItem && ttMineGuardNPCs[event.NpcID] &&
		q.stage(p) >= ttStageHasPineapple && p83Held(p, ttPineappleItem, 1):
		event.Handled = true
		variant := ttPineappleVar
		if q.stage(p) >= ttStageGuardDistracted {
			variant = "the-quest-for-tenti-s-using-a-second-tenti-pineapple-on-the-guard-in-the-cave"
		}
		q.rt.startTranscript(p, event.NpcID, ttPage, variant, event.Target)
	}
}

func (q *touristTrap) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == ttAnaBarrelItem && ttCampCartObjects[event.ObjectID] &&
		q.stage(p) >= ttStageAnaSurface && q.stage(p) < ttStageAnaOnCampCart:
		event.Handled = true
		p.Inventory().DeleteNumber(ttAnaBarrelItem, 1)
		p.SendMessage("You place Ana in the barrel carefully on the cart.")
		q.advance(p, ttStageAnaOnCampCart)
	case event.ItemID == ttAnaBarrelItem && event.ObjectID == ttMineCartObject &&
		q.stage(p) >= ttStageEastMine && q.stage(p) < ttStageAnaOnCart:
		event.Handled = true
		before := p.Inventory().GetAmount(ttAnaBarrelItem)
		if before < 1 {
			return
		}
		p.Inventory().DeleteNumber(ttAnaBarrelItem, 1)
		if p.Inventory().GetAmount(ttAnaBarrelItem) != before-1 {
			return
		}
		p.SetAttribute(ttCartAnaAttr, false)
		p.SendMessage("You place Ana in the barrel into the mine cart.")
		q.advance(p, ttStageAnaOnCart)
		p83MoveTo(p, ttWestMineCartTile)
	}
}

func (q *touristTrap) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	isFeather := event.UsedItemID == ttFeatherItem || event.UsedWithItemID == ttFeatherItem
	isTip := event.UsedItemID == ttDartTipItem || event.UsedWithItemID == ttDartTipItem
	if !isFeather || !isTip {
		return
	}
	p := event.Player
	if !p83Held(p, ttFeatherItem, ttFeathersRequired) {
		p.SendMessage("You need 10 feathers to fletch the prototype dart.")
		return
	}
	if ttSkillLevel(p, game.SkillFletching) < 10 {
		event.Handled = true
		p.SendMessage("You need a Fletching level of 10 to attach the feathers.")
		return
	}
	event.Handled = true
	p.Inventory().DeleteNumber(ttFeatherItem, ttFeathersRequired)
	if !q.succeeds(ttDartChance, ttSkillLevel(p, game.SkillFletching)) {
		// A failure spends the ten feathers.
		p.SendMessage("You fail to attach the feathers to the dart tip.")
		return
	}
	p.Inventory().DeleteNumber(ttDartTipItem, 1)
	p.Inventory().Adds(ttDartItem, 1)
	p.Skills().AddExperiences(game.SkillFletching, ttDartFletchingXP)
	p.SendMessage("You successfully attach the feathers to the dart tip.")
	q.advance(p, ttStagePrototypeDart)
}

func (q *touristTrap) migrateLegacyStage(p *game.Player) {
	if p83AttrInt(p, ttStageVersionAttr) == ttStageVersion {
		return
	}
	if p83AttrInt(p, ttLegacyVersionAttr) == ttStageVersion {
		p.SetAttribute(ttStageVersionAttr, ttStageVersion)
		p.SetAttribute(ttLegacyVersionAttr, 0)
		return
	}
	legacy := q.stage(p)
	migrated := legacy
	switch legacy {
	case 10:
		migrated = ttStageSlaveClothes
	case 20, 22:
		migrated = ttStageShabimTask
	case 25:
		migrated = ttStageAnaInBarrel
	}
	if migrated != legacy {
		q.quest.SetStage(p, migrated)
	}
	p.SetAttribute(ttStageVersionAttr, ttStageVersion)
}

func registerTouristTrap(rt *runtime, api *plugins.Api) *touristTrap {
	q := &touristTrap{rt: rt, api: api, roll: rand.Float64}
	rt.touristTrap = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_tourist_trap",
		Name:            "The Tourist Trap",
		VarpID:          ttVarp,
		HasVarp:         true,
		StartedValue:    intPtr(ttStageStarted),
		CompletionValue: intPtr(ttStageComplete),
		QuestPoints:     2,
		OtherRewards: []string{
			"4,650 XP in two chosen skills (Agility, Fletching, Smithing or Thieving)",
			"The ability to smith darts",
		},
		BuildJournal: q.journal,
	})
	api.PersistAttribute(ttStageVersionAttr, 0)
	// PlayerSave restores registered keys only; retain
	// this input until old saves migrate.
	api.PersistAttribute(ttLegacyVersionAttr, 0)
	api.PersistAttribute(ttSearchedBookAttr, false)
	api.PersistAttribute(ttDistractedSiadAttr, false)
	api.PersistAttribute(ttXPChoicesAttr, 0)
	api.PersistAttribute(ttCartAnaAttr, false)
	api.PersistAttribute(ttEscapingSlaveAttr, false)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleDriverLine)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnCustomEvent("npc-drops:context", q.handleDropContext)
	api.OnObjectInteractionNamed("Gate",
		map[string]plugins.ObjectInteractionHandler{"Open": q.openCampGate})
	api.OnObjectInteractionNamed("Mine door entrance",
		map[string]plugins.ObjectInteractionHandler{"Open": q.openMineDoor})
	api.OnObjectInteractionNamed("Mine cave",
		map[string]plugins.ObjectInteractionHandler{"Walk through": q.enterDeepMine})
	api.OnObjectInteractionNamed("Bookcase",
		map[string]plugins.ObjectInteractionHandler{"Search": q.searchBookcase})
	api.OnObjectInteractionNamed("Chest",
		map[string]plugins.ObjectInteractionHandler{"Open": q.openChest})
	api.OnObjectInteractionNamed("An experimental anvil",
		map[string]plugins.ObjectInteractionHandler{"Use": q.useAnvil})
	api.OnObjectInteractionNamed("Barrel", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchBarrel, "Look-in": q.lookBarrel, "Look in": q.lookBarrel,
	})
	api.OnObjectInteractionNamed("Mine Cart",
		map[string]plugins.ObjectInteractionHandler{"Search": q.searchMineCart})
	api.OnObjectInteractionNamed("Winch bucket",
		map[string]plugins.ObjectInteractionHandler{"Use": q.useWinchBucket})
	api.OnObjectInteractionNamed("Winch",
		map[string]plugins.ObjectInteractionHandler{"Operate": q.operateWinch})
	api.OnObjectInteractionNamed("Wooden cart",
		map[string]plugins.ObjectInteractionHandler{"Search": q.searchWoodenCart})
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnItemOnObject(q.handleItemOnObject, nil)
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.migrateLegacyStage(event.Player)
		q.applyVarbits(event.Player)
		rt.refreshQuestList(event.Player, false)
	})
	return q
}
