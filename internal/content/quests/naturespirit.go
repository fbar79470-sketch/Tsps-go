package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Nature Spirit (NatureSpirit.Quest.js, 1,355 lines,
// members). Words come from the "Nature Spirit" transcript
// page. The plugin supplies the variant selector for Drezel
// (9636, shared with Priest in Peril, which owns him while
// that quest runs), Filliman Tarlock (943) and the Nature
// Spirit (944), the prose-condition answers, the start hook
// (Restless Ghost + Priest in Peril required), the
// completion action and the key item interactions
// (mirror/journal on Filliman, casting the Bloom spell,
// blessing the sickle).
//
// Stages (varp 307) step by 5: 5 started, 10 entered swamp,
// 15 failed talk, 20 spoken to Filliman, 25 shown mirror,
// 30 given journal, 35 received spell, 40 blessed, 45 cast
// spell, 50 picked fungi, 55 spoken again, 60 ritual, 65
// entered grotto, 70 full transform, 75 blessed sickle, 80
// sickle bloom, 90 pouch, then the three ghast stages
// (95/100/105), 110 complete. 2 quest points, 3,000
// Crafting + 2,000 Hitpoints + 2,000 Defence XP.
//
// The world edits live here too: the swamp gate writes stage
// 10, the washing bowl at the camp hides the mirror, the
// Bloom spell sprouts fungi on a rotting log, the
// fungus/used spell go on the nature/spirit stones, the
// Nature Spirit blesses the silver sickle and hands over
// the druid pouch, the blessed sickle blooms swamp plants
// into pouch charges, and the swamp's invisible ghasts
// attack players (rotting food, or 1-3 damage with none).
// A filled pouch spends a charge to reveal an attacker
// instead, so its food stays fresh; using a filled pouch on
// one reveals it too.

const (
	naturePage           = "Nature Spirit"
	natureVarp           = 307
	natureStageStarted   = 5
	natureStageSwamp     = 10
	natureStageFailed    = 15
	natureStageSpoken    = 20
	natureStageMirror    = 25
	natureStageJournal   = 30
	natureStageSpell     = 35
	natureStageBlessed   = 40
	natureStageCast      = 45
	natureStageFungi     = 50
	natureStageSpoken2   = 55
	natureStageRitual    = 60
	natureStageGrotto    = 65
	natureStageTransform = 70
	natureStageSickle    = 75
	natureStageBloom     = 80
	natureStagePouch     = 90
	natureStageGhast3    = 105
	natureStageComplete  = 110

	natureStartHook       = "quest:nature-spirit:start"
	natureCompleteAction  = "b8LYWU"
	natureFoodMessageID   = "LAAzzo"
	natureSickleMessageID = "zcAIZC"
	naturePouchMessageID  = "bf6r0R"
	natureItemVariant     = "finding-filliman-subsequent-dialogue-with-filliman"
	natureMirrorCondID    = "ASJiE8"
	natureJournalCondID   = "LvFssE"
	natureGhostCondID     = "GQYpTB"
	natureJournalGivenID  = "JPq1Gd"

	natureFungusOfferingAttr = "nature-spirit:fungus-offering"
	natureSpellOfferingAttr  = "nature-spirit:spell-offering"

	// Priest in Peril's stage attribute; while that quest
	// runs it owns Drezel's conversation.
	priestStageAttr     = "quest.priest_in_peril.stage"
	priestStageStarted  = 10
	priestStageComplete = 60
)

const (
	drezelNPCID       = 9636
	fillimanNPCID     = 943
	natureSpiritNPCID = 944
	ghastNPCID        = 945
	ghastVisibleNPCID = 946

	ghostspeakAmuletItemID = 552
	meatPieItemID          = 2327
	applePieItemID         = 2323
	druidPouchItemID       = 2957
	druidPouchFilledItemID = 2958
	rottenFoodItemID       = 2959
	silverSickleItemID     = 2961
	silverSickleBItemID    = 2963
	washingBowlItemID      = 2964
	mirrorItemID           = 2966
	journalItemID          = 2967
	druidicSpellItemID     = 2968
	usedSpellItemID        = 2969
	mortMyreFungusItemID   = 2970
	mortMyreStemItemID     = 2972
	mortMyrePearItemID     = 2974
	morytaniaLegs4ItemID   = 13115
	vineFlowerItemID       = 29556

	swampGateObjectID1  = 3506
	swampGateObjectID2  = 3507
	rottingLogObjectID  = 3508
	fungiOnLogObjectID  = 3509
	rottingBranchID     = 3510
	buddingBranchID     = 3511
	smallBushObjectID   = 3512
	pearBushObjectID    = 3513
	grottoObjectID      = 3516
	grottoTreeObjectID  = 3517
	grottoInnerObjectID = 3520
	altarOfNatureID     = 3521
	grottoExitObjectID  = 3525
	grottoExit2ObjectID = 3526
	natureStoneObjectID = 3527
	faithStoneObjectID  = 3528
	spiritStoneObjectID = 3529
)

const (
	ghastAttackAnim      = 1087
	ghastAttackRange     = 8
	ghastMinDelay        = 12
	ghastMaxDelay        = 30
	ghastMissChance      = 0.7
	ghastDiaryIgnore     = 0.5
	bloomRadius          = 1
	bloomAnim            = 1100
	bloomPlayerGraphic   = 264
	bloomPlantGraphic    = 263
	bloomSound           = 1493
	bloomDelayTicks      = 3
	bloomSuccessChance   = 2.0 / 3.0
	pouchGraphic         = 255
	pouchDelayTicks      = 1
	swampGatePassageMinX = 3443
	swampGatePassageMaxX = 3444
	swampGatePassageY    = 3458
)

var (
	natureGrottoInterior = game.Location{X: 3441, Y: 9736, Z: 0}
	natureGrottoSurface  = game.Location{X: 3440, Y: 3337, Z: 0}
	natureFillimanCamp   = game.Location{X: 3440, Y: 3336, Z: 0}
	natureSpiritCamp     = game.Location{X: 3441, Y: 9738, Z: 0}
	natureWashingBowl    = game.Location{X: 3437, Y: 3337, Z: 0}
)

var invisibleGhastIDs = map[int]bool{945: true, 5622: true, 5623: true, 5624: true}

var bloomedPlant = map[int]int{
	rottingLogObjectID: fungiOnLogObjectID,
	rottingBranchID:    buddingBranchID,
	smallBushObjectID:  pearBushObjectID,
}

var plantHarvest = map[int]int{
	fungiOnLogObjectID: mortMyreFungusItemID,
	buddingBranchID:    mortMyreStemItemID,
	pearBushObjectID:   mortMyrePearItemID,
}

var pouchProduceIDs = []int{
	mortMyrePearItemID, mortMyreStemItemID, mortMyreFungusItemID, vineFlowerItemID,
}

const natureEnterSwampMessage = "You walk into the gloomy atmosphere of Mort Myre."
const natureSwampGateNotice = "Mort Myre is a dangerous Ghast infested swamp. Do not enter if you value your life. " +
	"All persons wishing to enter must see Drezel."

type natureSpirit struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	spawned      map[*game.Player]map[*game.NPC]bool
	visible      map[*game.NPC]natureReveal
	gateApproach map[*game.Player]game.Location
	ghastNext    map[*game.Player]int
	bloomWait    map[*game.Player]bool
	pouchWait    map[*game.Player]bool
	randFloat    func() float64
}

type natureReveal struct {
	owner  *game.Player
	source *game.NPC
}

func (n *natureSpirit) random() float64 {
	if n.randFloat != nil {
		return n.randFloat()
	}
	return rand.Float64()
}

func natureWearingGhostspeak(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().ItemAt(game.AmuletSlot).ID() == ghostspeakAmuletItemID
}

func natureInGrotto(p *game.Player) bool {
	at := p.Location()
	return at.X >= 3435 && at.X <= 3448 && at.Y >= 9733 && at.Y <= 9746
}

// ---- owner-only quest NPCs ----

func (n *natureSpirit) trackSpawn(p *game.Player, npc *game.NPC) *game.NPC {
	if npc == nil {
		return nil
	}
	if n.spawned == nil {
		n.spawned = map[*game.Player]map[*game.NPC]bool{}
	}
	set := n.spawned[p]
	if set == nil {
		set = map[*game.NPC]bool{}
		n.spawned[p] = set
	}
	set[npc] = true
	return npc
}

func (n *natureSpirit) clearSpawns(p *game.Player) {
	for npc := range n.spawned[p] {
		if n.api != nil {
			n.api.RemoveNpc(npc)
		}
	}
	delete(n.spawned, p)
}

func (n *natureSpirit) despawn(p *game.Player, npcID int) {
	for npc := range n.spawned[p] {
		if npc.ID == npcID {
			if n.api != nil {
				n.api.RemoveNpc(npc)
			}
			delete(n.spawned[p], npc)
		}
	}
}

func (n *natureSpirit) hasSpawn(p *game.Player, npcID int) bool {
	for npc := range n.spawned[p] {
		if npc.ID == npcID {
			return true
		}
	}
	return false
}

func (n *natureSpirit) spawnAt(p *game.Player, npcID int, tile game.Location) *game.NPC {
	return n.trackSpawn(p, p81SpawnOwner(n.api, npcID, tile, p))
}

// ensureQuestNpcs: the surface entrance summons Filliman;
// later stages restore the actor inside the grotto.
func (n *natureSpirit) ensureQuestNpcs(p *game.Player, summon bool) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	stage := n.quest.GetStage(p)
	if stage >= natureStageGrotto {
		id := fillimanNPCID
		if stage >= natureStageTransform {
			id = natureSpiritNPCID
		}
		tile := natureSpiritCamp
		if stage >= natureStageComplete {
			tile.Z = 1
		}
		for npc := range n.spawned[p] {
			at := npc.Location()
			if npc.ID != id || at.Y < 9000 || at.Z != tile.Z {
				n.despawn(p, npc.ID)
			}
		}
		if !n.hasSpawn(p, id) {
			n.spawnAt(p, id, tile)
		}
		return
	}
	if summon && stage >= natureStageSwamp && !n.hasSpawn(p, fillimanNPCID) {
		n.spawnAt(p, fillimanNPCID, natureFillimanCamp)
	}
}

// ---- journal / reward ----

func natureJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= natureStageComplete:
		return []string{"<str>I helped Filliman become a Nature Spirit.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= natureStagePouch:
		killed := 0
		if stage >= natureStageGhast3 {
			killed = 3
		} else if stage >= 100 {
			killed = 2
		} else if stage >= 95 {
			killed = 1
		}
		second := "Defeat Ghasts with charges from my druid pouch."
		if killed == 3 {
			second = "Return to the <col=800000>Nature Spirit</col>."
		}
		return []string{
			"I have released " + itoa(killed) + " of the 3 Ghasts.",
			second,
		}
	case stage >= natureStageSickle:
		return []string{
			"Use the blessed sickle to make swamp plants bloom,",
			"then fill the <col=800000>druid pouch</col> with their produce.",
		}
	case stage >= natureStageTransform:
		return []string{"Bring the Nature Spirit a <col=800000>silver sickle</col> to bless."}
	case stage >= natureStageGrotto || stage >= natureStageRitual:
		return []string{"Enter the grotto and speak to Filliman to complete his transformation."}
	case stage >= natureStageSpoken2 || stage >= natureStageFungi:
		return []string{
			"Place the fungus on the nature stone and the used spell on",
			"the spirit stone, then speak to Filliman on the faith stone.",
		}
	case stage >= natureStageCast || stage >= natureStageBlessed:
		return []string{"Pick <col=800000>Mort myre fungus</col> grown by the Bloom spell."}
	case stage >= natureStageSpell:
		return []string{"Ask <col=800000>Drezel</col> to bless me, then cast Filliman's spell in the swamp."}
	case stage >= natureStageJournal:
		return []string{"Ask Filliman how I can help him become a nature spirit."}
	case stage >= natureStageMirror:
		return []string{"Find Filliman's <col=800000>journal</col> in the grotto tree and give it to him."}
	case stage >= natureStageSwamp:
		return []string{"Wear an amulet of ghostspeak, find a mirror, and convince Filliman he is dead."}
	case stage >= natureStageStarted:
		return []string{"Enter Mort Myre swamp and find <col=800000>Filliman Tarlock</col>."}
	default:
		return []string{"I can start this quest by talking to <col=800000>Drezel</col> in the basement of the <col=800000>Paterdomus Temple</col>."}
	}
}

func (n *natureSpirit) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillCrafting, 3000)
		p.Skills().AddExperiences(game.SkillHitpoints, 2000)
		p.Skills().AddExperiences(game.SkillDefence, 2000)
	}
	if natureInGrotto(p) {
		at := p.Location()
		p81Move(p, game.Location{X: at.X, Y: at.Y, Z: 1})
	}
	n.ensureQuestNpcs(p, false)
}

// ---- dialogue ----

func (n *natureSpirit) drezelVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	if stage >= natureStageComplete {
		return p81Variant("Drezel", "standard-dialogue-after-priest-in-peril-after-nature-spirit")
	}
	if stage == natureStageSpell {
		n.quest.SetStage(p, natureStageBlessed)
		return p81Variant(naturePage, "talking-to-drezel")
	}
	switch {
	case stage >= natureStageGrotto:
		return p81Variant(naturePage, "entering-filliman-s-grove-talking-to-drezel")
	case stage >= natureStageBlessed:
		return p81Variant(naturePage, "talking-to-drezel-subsequent-dialogue-with-drezel")
	case stage == natureStageFailed:
		return p81Variant(naturePage, "finding-filliman-talking-to-drezel-after-talking-to-filliman-without-a-ghostspeak-amulet")
	case stage >= natureStageStarted:
		return p81Variant(naturePage, "starting-off-talking-to-drezel-again")
	default:
		return p81Variant(naturePage, "starting-off-talking-to-drezel")
	}
}

func (n *natureSpirit) ritualReady(p *game.Player) bool {
	return p81Flag(p, natureFungusOfferingAttr) && p81Flag(p, natureSpellOfferingAttr)
}

func (n *natureSpirit) fillimanVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= natureStageComplete:
		return p81Variant(naturePage, "returning-to-filliman-s-grove-attempting-to-talk-to-him-again-before-he-disappears")
	case stage >= natureStageGhast3:
		return p81Variant(naturePage, "returning-to-filliman-s-grove")
	case stage >= natureStagePouch:
		return p81Variant(naturePage, "entering-filliman-s-grove-subsequent-dialogue-with-filliman")
	case stage >= natureStageTransform:
		return p81Variant(naturePage, "entering-filliman-s-grove-talking-to-filliman-inside-his-grotto-again")
	case stage >= natureStageGrotto:
		return p81Variant(naturePage, "entering-filliman-s-grove-talking-to-filliman-inside-his-grove")
	case stage >= natureStageRitual:
		return p81Variant(naturePage, "talking-to-filliman-talking-to-filliman-outside-the-grove-again")
	case stage >= natureStageSpoken2:
		if n.ritualReady(p) {
			n.quest.SetStage(p, natureStageRitual)
		}
		return p81Variant(naturePage, "talking-to-filliman-talking-to-filliman-again-on-the-orange-stone")
	case stage >= natureStageFungi:
		n.quest.SetStage(p, natureStageSpoken2)
		return p81Variant(naturePage, "talking-to-filliman")
	case stage >= natureStageCast:
		return p81Variant(naturePage, "talking-to-filliman")
	case stage >= natureStageSpell:
		return p81Variant(naturePage, "finding-filliman-subsequent-dialogue-with-filliman-2")
	case stage >= natureStageJournal:
		return p81Variant(naturePage, "finding-filliman-subsequent-dialogue-with-filliman-2")
	case stage >= natureStageMirror:
		return p81Variant(naturePage, "finding-filliman-talking-to-filliman-again-after-using-a-mirror-on-him")
	case stage >= natureStageSpoken:
		return p81Variant(naturePage, natureItemVariant)
	case stage >= natureStageSwamp:
		if !natureWearingGhostspeak(p) {
			n.quest.SetStage(p, natureStageFailed)
		} else {
			n.quest.SetStage(p, natureStageSpoken)
		}
		return p81Variant(naturePage, "finding-filliman-talking-to-filliman")
	}
	return nil
}

func (n *natureSpirit) priestInPerilActive(p *game.Player) bool {
	stage := p81Attr(p, priestStageAttr)
	return stage >= priestStageStarted && stage < priestStageComplete
}

func (n *natureSpirit) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := n.quest.GetStage(ctx.Player)
	if ctx.NpcID == drezelNPCID {
		if n.priestInPerilActive(ctx.Player) {
			return nil
		}
		return n.drezelVariant(stage, ctx.Player)
	}
	if ctx.NpcID == fillimanNPCID || ctx.NpcID == natureSpiritNPCID {
		return n.fillimanVariant(stage, ctx.Player)
	}
	return nil
}

// meetsRequirements: The Restless Ghost and Priest in Peril.
func (n *natureSpirit) meetsRequirements(p *game.Player) bool {
	return questCompleteVia(n.api, p, "the_restless_ghost") &&
		questCompleteVia(n.api, p, "priest_in_peril")
}

func (n *natureSpirit) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if event.NpcID != drezelNPCID && event.NpcID != fillimanNPCID && event.NpcID != natureSpiritNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := n.quest.GetStage(p)
	switch {
	case strings.Contains(value, "player searches the grotto"):
		return p81Answer(stage >= natureStageGrotto)
	case strings.Contains(value, "does not meet the requirements"):
		return p81Answer(!n.meetsRequirements(p))
	case strings.Contains(value, "meets the requirements"):
		return p81Answer(n.meetsRequirements(p))
	case strings.Contains(value, "talks to him again after speaking to him with a ghostspeak amulet"):
		return p81Answer(natureWearingGhostspeak(p) && stage >= natureStageSpoken)
	case strings.Contains(value, "without wearing a ghostspeak amulet") ||
		strings.Contains(value, "without wearing the ghostspeak amulet") ||
		strings.Contains(value, "not wearing the ghostspeak amulet") ||
		strings.Contains(value, "not wearing their ghostspeak amulet"):
		return p81Answer(!natureWearingGhostspeak(p))
	case strings.Contains(value, "wearing the ghostspeak amulet"):
		return p81Answer(natureWearingGhostspeak(p))
	case strings.Contains(value, "did not go offer their help yet"):
		return p81Answer(stage < natureStageSpell)
	case strings.Contains(value, "offered their help"):
		return p81Answer(stage >= natureStageSpell)
	case strings.Contains(value, "has the silver sickle in their inventory"):
		return p81Answer(p81Has(p, silverSickleItemID, 1) || p81Has(p, silverSickleBItemID, 1))
	case strings.Contains(value, "does not have the sickle in their inventory"):
		return p81Answer(!p81Has(p, silverSickleItemID, 1) && !p81Has(p, silverSickleBItemID, 1))
	case strings.Contains(value, "does not have any inventory space"),
		strings.Contains(value, "does not have inventory space"):
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case strings.Contains(value, "has one free inventory space"):
		return p81Answer(p.Inventory() == nil || !p.Inventory().IsFull())
	case strings.Contains(value, "has not cast the bloom spell"):
		return p81Answer(stage < natureStageCast)
	case strings.Contains(value, "nothing rotten is nearby"),
		strings.Contains(value, "nearby rotten remnants"):
		return p81Answer(false)
	case strings.Contains(value, "after casting the bloom spell"):
		return p81Answer(stage >= natureStageCast)
	case strings.Contains(value, "items are not all on their respective stones"):
		return p81Answer(!n.ritualReady(p))
	case strings.Contains(value, "all the items are placed onto their respective stones"):
		return p81Answer(n.ritualReady(p))
	case strings.Contains(value, "has killed 1 ghast"):
		return p81Answer(stage >= 95)
	case strings.Contains(value, "has killed 2 ghasts"):
		return p81Answer(stage >= 100)
	case strings.Contains(value, "has killed 3 ghass"), strings.Contains(value, "has killed 3 ghasts"):
		return p81Answer(stage >= natureStageGhast3)
	case strings.Contains(value, "does not have all three items"):
		return p81Answer(!(p81Has(p, mirrorItemID, 1) && p81Has(p, journalItemID, 1)))
	}
	return nil
}

func (n *natureSpirit) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != drezelNPCID || event.Hook != natureStartHook {
		return
	}
	if !n.meetsRequirements(event.Player) {
		return
	}
	if n.quest.GetStage(event.Player) < natureStageStarted {
		n.quest.SetStage(event.Player, natureStageStarted)
	}
}

func (n *natureSpirit) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if npcID == fillimanNPCID && stepID == natureJournalGivenID && event.Kind == "message" {
		if n.quest.GetStage(p) != natureStageMirror || !p81Has(p, journalItemID, 1) ||
			!natureWearingGhostspeak(p) {
			return
		}
		p81Delete(p, journalItemID, 1)
		n.quest.SetStage(p, natureStageJournal)
		return
	}
	if stepID == natureFoodMessageID {
		// Drezel's food hand-over; only the message event
		// acts so the chat line still shows once.
		if event.Kind == "message" && npcID == drezelNPCID {
			p81Give(p, meatPieItemID, 3)
			p81Give(p, applePieItemID, 3)
		}
		return
	}
	if stepID == natureSickleMessageID || stepID == naturePouchMessageID {
		if event.Kind != "message" {
			return
		}
		if npcID != natureSpiritNPCID && npcID != fillimanNPCID {
			return
		}
		if stepID == natureSickleMessageID {
			if p81Has(p, silverSickleItemID, 1) {
				p81Delete(p, silverSickleItemID, 1)
				if !p81Has(p, silverSickleBItemID, 1) {
					p81Give(p, silverSickleBItemID, 1)
				}
			}
			if n.quest.GetStage(p) < natureStageSickle {
				n.quest.SetStage(p, natureStageSickle)
			}
			return
		}
		if !p81Has(p, druidPouchItemID, 1) && !p81Has(p, druidPouchFilledItemID, 1) {
			p81Give(p, druidPouchItemID, 1)
		}
		if n.quest.GetStage(p) < natureStagePouch {
			n.quest.SetStage(p, natureStagePouch)
		}
		return
	}
	if stepID != natureCompleteAction {
		return
	}
	if npcID != fillimanNPCID && npcID != natureSpiritNPCID {
		return
	}
	if n.quest.GetStage(p) >= natureStageGhast3 && !n.quest.IsComplete(p) {
		n.quest.Complete(p, CompleteOptions{})
	}
}

func (n *natureSpirit) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != fillimanNPCID && event.NPCID != natureSpiritNPCID {
		return
	}
	p, text := event.Player, event.Text
	if event.NPCID == fillimanNPCID && strings.HasPrefix(text, "It must be a sign...") {
		event.After = func() {
			stage := n.quest.GetStage(p)
			if stage >= natureStageSwamp && stage < natureStageMirror &&
				p81Has(p, mirrorItemID, 1) && natureWearingGhostspeak(p) {
				n.quest.SetStage(p, natureStageMirror)
			}
		}
	}
	if event.NPCID == fillimanNPCID &&
		strings.HasPrefix(text, "It is required if you're to cast this druid spell.") {
		event.After = func() {
			if n.quest.GetStage(p) != natureStageJournal || !natureWearingGhostspeak(p) {
				return
			}
			if !p81Has(p, druidicSpellItemID, 1) {
				if p81FreeSlots(p) < 1 {
					p.SendMessage("You don't have enough inventory space for the spell.")
					return
				}
				p81Give(p, druidicSpellItemID, 1)
			}
			n.quest.SetStage(p, natureStageSpell)
		}
	}
	if n.quest.GetStage(p) >= natureStageTransform {
		id := natureSpiritNPCID
		event.SpeakerID = &id
	}
	if n.quest.GetStage(p) == natureStageGrotto &&
		strings.HasPrefix(text, "I must complete the transformation now.") {
		event.After = func() {
			if n.quest.GetStage(p) != natureStageGrotto {
				return
			}
			n.quest.SetStage(p, natureStageTransform)
			n.ensureQuestNpcs(p, false)
			for npc := range n.spawned[p] {
				npc.PerformGraphic(bloomPlantGraphic, 0, 0)
			}
		}
	}
	if strings.HasPrefix(text, "Hmmm, good, the transformation is complete.") {
		event.HoldTicks = bloomDelayTicks
	}
}

// ---- item on Filliman ----

func natureStepBranch(condID string) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for _, step := range steps {
			if step.ID == condID {
				return step.Steps
			}
		}
		return nil
	}
}

func (n *natureSpirit) handleItemOnFilliman(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.NpcID != fillimanNPCID && event.NpcID != natureSpiritNPCID {
		return
	}
	p := event.Player
	stage := n.quest.GetStage(p)
	cond := natureGhostCondID
	if natureWearingGhostspeak(p) {
		cond = ""
	}
	if event.ItemID == mirrorItemID {
		if stage < natureStageSwamp || stage >= natureStageMirror || !p81Has(p, mirrorItemID, 1) {
			return
		}
		if cond == "" {
			cond = natureMirrorCondID
		}
		event.Handled = n.rt.startTranscriptSelect(p, fillimanNPCID, naturePage,
			natureItemVariant, event.Target, natureStepBranch(cond))
		return
	}
	if event.ItemID == journalItemID {
		if stage != natureStageMirror || !p81Has(p, journalItemID, 1) {
			return
		}
		if cond == "" {
			cond = natureJournalCondID
		}
		event.Handled = n.rt.startTranscriptSelect(p, fillimanNPCID, naturePage,
			natureItemVariant, event.Target, natureStepBranch(cond))
	}
}

// ---- bloom / pouch / ghasts ----

// replaceObject swaps a scenery object for another id in
// place (the reference's loc change).
func replaceObjectVia(api *plugins.Api, object plugins.GameObject, newID int) {
	if api == nil || object == nil {
		return
	}
	manager := api.GetObjectManager()
	if manager == nil {
		return
	}
	manager.Deregister(object, true)
	manager.Register(game.NewGameObject(newID, object.Location(),
		object.Type(), object.Face(), nil), true)
}

// bloomablePlants: every adjacent plant of the given ids,
// deduplicating the map and runtime views of a loc.
func (n *natureSpirit) bloomablePlants(p *game.Player, ids map[int]bool) []plugins.GameObject {
	if n.api == nil {
		return nil
	}
	manager := n.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	at := p.Location()
	plants := map[string]plugins.GameObject{}
	consider := func(object plugins.GameObject) {
		if object == nil || !ids[object.ID()] {
			return
		}
		loc := object.Location()
		if loc.Z != at.Z {
			return
		}
		if maxInt(absInt(loc.X-at.X), absInt(loc.Y-at.Y)) > bloomRadius {
			return
		}
		key := itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(object.Type())
		plants[key] = object
	}
	for dx := -bloomRadius; dx <= bloomRadius; dx++ {
		for dy := -bloomRadius; dy <= bloomRadius; dy++ {
			tile := game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z}
			for _, object := range manager.MapObjectsAt(tile) {
				consider(object)
			}
			for _, object := range manager.ObjectsAt(tile) {
				consider(object)
			}
		}
	}
	out := make([]plugins.GameObject, 0, len(plants))
	for _, object := range plants {
		out = append(out, object)
	}
	return out
}

func (n *natureSpirit) playBloom(p *game.Player) {
	p.PerformAnimation(bloomAnim, 10)
	p.PerformGraphic(bloomPlayerGraphic, 30, 200)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSoundEffect(bloomSound, 35, 0, 0)
		at := p.Location()
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx != 0 || dy != 0 {
					sender.SendGraphic(bloomPlantGraphic, 15, 150,
						at.X+dx, at.Y+dy, at.Z)
				}
			}
		}
	}
	if n.bloomWait == nil {
		n.bloomWait = map[*game.Player]bool{}
	}
	n.bloomWait[p] = true
	scheduleLater(n.rt, bloomDelayTicks, func() { delete(n.bloomWait, p) })
}

// handleSpellAction: casting the druidic Bloom spell while
// blessed turns it into the used spell and grows fungi on a
// nearby rotting log.
func (n *natureSpirit) handleSpellAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != druidicSpellItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "cast") {
		return
	}
	p := event.Player
	stage := n.quest.GetStage(p)
	if stage < natureStageBlessed || stage >= natureStageFungi {
		return
	}
	if !p81Has(p, druidicSpellItemID, 1) {
		return
	}
	if n.bloomWait[p] {
		event.Handled = true
		return
	}
	plants := n.bloomablePlants(p, map[int]bool{rottingLogObjectID: true})
	if len(plants) == 0 {
		p.SendMessage("You cast the spell in the swamp.")
		p.SendMessage("There is no suitable material to be affected in this area.")
		event.Handled = true
		return
	}
	n.playBloom(p)
	replaceObjectVia(n.api, plants[0], bloomedPlant[plants[0].ID()])
	p81Delete(p, druidicSpellItemID, 1)
	p81Give(p, usedSpellItemID, 1)
	if stage < natureStageCast {
		n.quest.SetStage(p, natureStageCast)
	}
	p.SendMessage("The Bloom spell makes fungi erupt from the rotting logs.")
	event.Handled = true
}

// hasBloomOption: every sickle and flail whose cache menu
// carries Bloom.
func natureHasBloomOption(p *game.Player, itemID int) bool {
	src, ok := p.ItemDefinitions().(game.ItemActionSource)
	if !ok || src == nil {
		return false
	}
	for _, action := range src.InventoryActions(itemID) {
		if strings.Contains(strings.ToLower(action), "bloom") {
			return true
		}
	}
	return false
}

func (n *natureSpirit) handleSickleAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !natureHasBloomOption(p, event.ItemID) {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "bloom") {
		return
	}
	if n.quest.GetStage(p) < natureStageSickle {
		return
	}
	event.Handled = true
	if n.bloomWait[p] {
		return
	}
	prayer := p.Skills().CurrentLevel(game.SkillPrayer)
	if prayer <= 0 {
		p.SendMessage("You need some Prayer points to cast Bloom.")
		return
	}
	drain := 1 + int(n.random()*6)
	if prayer-drain < 0 {
		drain = prayer
	}
	p.Skills().SetCurrentLevels(game.SkillPrayer, prayer-drain)
	p.Skills().UpdateSkill(game.SkillPrayer)
	n.playBloom(p)
	ids := map[int]bool{}
	for id := range bloomedPlant {
		ids[id] = true
	}
	plants := n.bloomablePlants(p, ids)
	if len(plants) == 0 {
		p.SendMessage("There is no suitable material to be affected in this area.")
		return
	}
	for _, plant := range plants {
		if n.random() < bloomSuccessChance {
			replaceObjectVia(n.api, plant, bloomedPlant[plant.ID()])
		}
	}
	if n.quest.GetStage(p) < natureStageBloom {
		n.quest.SetStage(p, natureStageBloom)
	}
	p.SendMessage("The blessed sickle makes the swamp plants bloom.")
}

func (n *natureSpirit) diaryComplete(p *game.Player, tier string) bool {
	request := &diaryCompleteRequest{Player: p, Diary: "morytania", Tier: tier}
	if n.api != nil {
		n.api.EmitCustomEvent("diary:is-complete", request)
	}
	return request.Complete
}

// diaryCompleteRequest is the "diary:is-complete" query
// payload (the achievement-diaries answerer reads it by
// field shape).
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (n *natureSpirit) handleBloomPick(event *plugins.ObjectInteractionEvent) bool {
	harvest, ok := plantHarvest[event.ObjectID]
	if !ok {
		return false
	}
	option := p81OptionOf(event)
	if !strings.Contains(option, "pick") && !strings.Contains(option, "take") {
		return false
	}
	p := event.Player
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	p81Give(p, harvest, 1)
	if event.ObjectID == fungiOnLogObjectID && p81FreeSlots(p) > 0 &&
		n.diaryComplete(p, "hard") {
		p81Give(p, harvest, 1)
	}
	for source, bloomed := range bloomedPlant {
		if bloomed == event.ObjectID && event.Object != nil {
			replaceObjectVia(n.api, event.Object, source)
		}
	}
	switch event.ObjectID {
	case fungiOnLogObjectID:
		stage := n.quest.GetStage(p)
		if stage >= natureStageCast && stage < natureStageFungi {
			n.quest.SetStage(p, natureStageFungi)
		}
		p.SendMessage("You pick the fungus from the dead log.")
	case buddingBranchID:
		p.SendMessage("You take a cutting from the budding branch.")
	default:
		p.SendMessage("You pick the pear from the bush.")
	}
	return true
}

// handleStoneOffering: fungus on the nature stone, the used
// spell on the spirit stone; the faith stone takes neither.
func (n *natureSpirit) handleStoneOffering(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := n.quest.GetStage(p)
	if stage < natureStageFungi || stage >= natureStageGrotto {
		return
	}
	if event.ObjectID == natureStoneObjectID && event.ItemID == mortMyreFungusItemID {
		if p81Flag(p, natureFungusOfferingAttr) {
			p.SendMessage("The stone seems to be complete already.")
		} else {
			p81Delete(p, mortMyreFungusItemID, 1)
			p81SetFlag(p, natureFungusOfferingAttr, true)
			p.SendMessage("The stone seems to absorb the fungus.")
		}
		event.Handled = true
		return
	}
	if event.ObjectID == spiritStoneObjectID && event.ItemID == usedSpellItemID {
		if p81Flag(p, natureSpellOfferingAttr) {
			p.SendMessage("The stone seems to be complete already.")
		} else {
			p81Delete(p, usedSpellItemID, 1)
			p81SetFlag(p, natureSpellOfferingAttr, true)
			p.SendMessage("The stone seems to absorb the used spell.")
			p.SendMessage("Aha, yes, that seems right - well done!")
		}
		event.Handled = true
		return
	}
	if event.ObjectID == natureStoneObjectID || event.ObjectID == spiritStoneObjectID {
		p.SendMessage("You try to place the item onto the stone, but it just moves off.")
		event.Handled = true
	} else if event.ObjectID == faithStoneObjectID {
		p.SendMessage("Nothing interesting happens.")
		event.Handled = true
	}
}

// ensureWashingBowl: the mirror hides under the washing
// bowl on the camp bench; if the world spawn is gone, put
// one back so the quest can still be finished.
func (n *natureSpirit) ensureWashingBowl(p *game.Player) {
	if n.api == nil {
		return
	}
	manager := n.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem("", washingBowlItemID, natureWashingBowl) != nil {
		return
	}
	if manager.GetGroundItem(p.Username, washingBowlItemID, natureWashingBowl) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, natureWashingBowl,
		washingBowlItemID, 1, nil, false, -1, false, nil))
}

func (n *natureSpirit) handleWashingBowlPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != washingBowlItemID {
		return
	}
	if event.Location.X != natureWashingBowl.X || event.Location.Y != natureWashingBowl.Y {
		return
	}
	p := event.Player
	if p81Has(p, mirrorItemID, 1) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space to take the mirror.")
		return
	}
	p81Give(p, mirrorItemID, 1)
	p.SendMessage("You find a small mirror under the washing bowl.")
}

// fillPouch packs three pieces of produce, favouring the
// produce that grants more charges (pear 3, stem 2, else 1).
func (n *natureSpirit) fillPouch(p *game.Player, produceID int) bool {
	if !p81Has(p, produceID, 1) ||
		(!p81Has(p, druidPouchItemID, 1) && !p81Has(p, druidPouchFilledItemID, 1)) {
		return false
	}
	var produce []int
	for _, id := range pouchProduceIDs {
		for i := 0; i < p.Inventory().GetAmount(id) && len(produce) < 3; i++ {
			produce = append(produce, id)
		}
	}
	if len(produce) < 3 {
		p.SendMessage("You need at least three pieces of nature's bounty to fill the pouch.")
		return true
	}
	charges := 0
	for _, id := range produce {
		p81Delete(p, id, 1)
		switch id {
		case mortMyrePearItemID:
			charges += 3
		case mortMyreStemItemID:
			charges += 2
		default:
			charges++
		}
	}
	if p81Has(p, druidPouchItemID, 1) {
		p81Delete(p, druidPouchItemID, 1)
	}
	p81Give(p, druidPouchFilledItemID, charges)
	p.SendMessage("You fill the druid pouch with nature's bounty.")
	return true
}

func natureFirstProduce(p *game.Player) int {
	for _, id := range pouchProduceIDs {
		if p81Has(p, id, 1) {
			return id
		}
	}
	return 0
}

func (n *natureSpirit) handlePouchFill(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID != druidPouchItemID && event.ItemID != druidPouchFilledItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "fill") {
		return
	}
	produce := natureFirstProduce(event.Player)
	if produce == 0 {
		event.Player.SendMessage("You have nothing to fill the druid pouch with.")
		event.Handled = true
		return
	}
	if n.fillPouch(event.Player, produce) {
		event.Handled = true
	}
}

func (n *natureSpirit) handleProduceOnPouch(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	produce, other := 0, 0
	for _, id := range pouchProduceIDs {
		if event.UsedItemID == id {
			produce, other = id, event.UsedWithItemID
		}
		if event.UsedWithItemID == id {
			produce, other = id, event.UsedItemID
		}
	}
	if produce == 0 {
		return
	}
	if other != druidPouchItemID && other != druidPouchFilledItemID {
		return
	}
	if n.fillPouch(event.Player, produce) {
		event.Handled = true
	}
}

// ---- ghasts ----

func (n *natureSpirit) visibleGhastFor(p *game.Player, source *game.NPC) *game.NPC {
	for npc, reveal := range n.visible {
		if reveal.source == source && reveal.owner == p {
			return npc
		}
	}
	return nil
}

func (n *natureSpirit) spawnVisibleGhast(p *game.Player, ghast *game.NPC) *game.NPC {
	if existing := n.visibleGhastFor(p, ghast); existing != nil {
		return existing
	}
	if n.api == nil {
		return nil
	}
	visible := n.api.SpawnNpc(ghastVisibleNPCID, ghast.Location(), p)
	if visible == nil {
		return nil
	}
	visible.SetOwnerOnly(true)
	if coordinator := visible.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(ghastAttackRange)
	}
	if n.visible == nil {
		n.visible = map[*game.NPC]natureReveal{}
	}
	n.visible[visible] = natureReveal{owner: p, source: ghast}
	if combat := visible.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
	return visible
}

// revealGhast spends a filled-pouch charge to make a ghast
// visible and attackable.
func (n *natureSpirit) revealGhast(p *game.Player, ghast *game.NPC) bool {
	if n.visibleGhastFor(p, ghast) != nil {
		return true
	}
	if !p81Has(p, druidPouchFilledItemID, 1) {
		p.SendMessage("You have nothing left in your druid pouch!")
		return false
	}
	p81Delete(p, druidPouchFilledItemID, 1)
	if !p81Has(p, druidPouchFilledItemID, 1) {
		p81Give(p, druidPouchItemID, 1)
	}
	n.spawnVisibleGhast(p, ghast)
	p.SendMessage("The druid pouch makes the ghast visible.")
	return true
}

func (n *natureSpirit) handlePouchOnGhast(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !invisibleGhastIDs[event.NpcID] {
		return
	}
	if event.ItemID != druidPouchItemID && event.ItemID != druidPouchFilledItemID {
		return
	}
	p := event.Player
	if n.quest.GetStage(p) < natureStagePouch {
		return
	}
	if event.ItemID == druidPouchItemID {
		p.SendMessage("You have nothing left in your druid pouch!")
		event.Handled = true
		return
	}
	event.Handled = true
	if n.pouchWait[p] {
		return
	}
	if n.revealGhast(p, event.Target) {
		p.PerformGraphic(pouchGraphic, 0, 0)
		if n.pouchWait == nil {
			n.pouchWait = map[*game.Player]bool{}
		}
		n.pouchWait[p] = true
		scheduleLater(n.rt, pouchDelayTicks, func() { delete(n.pouchWait, p) })
	}
}

func (n *natureSpirit) handleGhastDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	reveal, ok := n.visible[event.NPC]
	if !ok {
		return
	}
	delete(n.visible, event.NPC)
	p := event.Killer
	if p == nil {
		p = reveal.owner
	}
	stage := n.quest.GetStage(p)
	if stage < natureStagePouch || stage >= natureStageGhast3 {
		return
	}
	next := 95
	if stage >= 100 {
		next = natureStageGhast3
	} else if stage >= 95 {
		next = 100
	}
	n.quest.SetStage(p, next)
	switch next {
	case 95:
		p.SendMessage("That's one Ghast, 2 more to kill.")
	case 100:
		p.SendMessage("That's two Ghasts, 1 more to kill.")
	default:
		p.SendMessage("That's all three Ghasts!")
	}
}

func natureIsFood(p *game.Player, itemID int) bool {
	src, ok := p.ItemDefinitions().(game.ItemActionSource)
	if !ok || src == nil {
		return false
	}
	for _, action := range src.InventoryActions(itemID) {
		if strings.EqualFold(action, "eat") {
			return true
		}
	}
	return false
}

func natureHasFood(p *game.Player) bool {
	if p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if item.ID() > 0 && natureIsFood(p, item.ID()) {
			return true
		}
	}
	return false
}

// rotFood turns the first edible item into rotten food.
func natureRotFood(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, item := range inv.Items() {
		if item.ID() <= 0 || !natureIsFood(p, item.ID()) {
			continue
		}
		if item.Amount() > 1 {
			inv.DeleteNumber(item.ID(), 1)
			inv.Adds(rottenFoodItemID, 1)
		} else {
			inv.DeleteNumber(item.ID(), 1)
			inv.Adds(rottenFoodItemID, 1)
		}
		return true
	}
	return false
}

// ghastAttack: a filled pouch spends a charge to reveal the
// attacker instead; else 7/10 miss, else rot one food item
// or hit 1-3 when there is none. The easy Morytania diary
// makes half of the ghasts ignore the player; Morytania
// legs 4 block the rotting attack outright.
func (n *natureSpirit) ghastAttack(p *game.Player, ghast *game.NPC) {
	if n.ghastNext == nil {
		n.ghastNext = map[*game.Player]int{}
	}
	n.ghastNext[p] = ghastMinDelay + int(n.random()*(ghastMaxDelay-ghastMinDelay+1))
	if n.diaryComplete(p, "easy") && n.random() < ghastDiaryIgnore {
		return
	}
	if n.random() < ghastMissChance {
		return
	}
	if p81Has(p, druidPouchFilledItemID, 1) && n.revealGhast(p, ghast) {
		if visible := n.visibleGhastFor(p, ghast); visible != nil {
			visible.PerformAnimation(ghastAttackAnim, 0)
		}
		return
	}
	if p.Equipment() != nil &&
		p.Equipment().ItemAt(game.LegSlot).ID() == morytaniaLegs4ItemID &&
		natureHasFood(p) {
		return
	}
	if !natureRotFood(p) {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			damage := 1 + int(n.random()*3)
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
		}
	}
}

func (n *natureSpirit) nearestInvisibleGhast(p *game.Player) *game.NPC {
	if n.rt.npcsFunc == nil {
		return nil
	}
	at := p.Location()
	var nearest *game.NPC
	nearestDistance := ghastAttackRange + 1
	for _, npc := range n.rt.npcsFunc() {
		if npc == nil || !invisibleGhastIDs[npc.ID] {
			continue
		}
		if n.visibleGhastFor(p, npc) != nil {
			continue
		}
		loc := npc.Location()
		if loc.Z != at.Z {
			continue
		}
		distance := maxInt(absInt(loc.X-at.X), absInt(loc.Y-at.Y))
		if distance < nearestDistance {
			nearest, nearestDistance = npc, distance
		}
	}
	return nearest
}

// processSwamp runs the ghast attacker loop and the gate
// crossing check for one player in Mort Myre.
func (n *natureSpirit) processSwamp(actor game.AreaActor) {
	if actor == nil || !actor.IsPlayer() {
		return
	}
	p := actor.AsPlayer()
	if p == nil || p.PrivateArea() != nil {
		return
	}
	n.checkSwampGateCrossing(p)
	if n.ghastNext == nil {
		n.ghastNext = map[*game.Player]int{}
	}
	next, known := n.ghastNext[p]
	if !known {
		n.ghastNext[p] = ghastMinDelay
		return
	}
	if next > 0 {
		n.ghastNext[p] = next - 1
		return
	}
	ghast := n.nearestInvisibleGhast(p)
	if ghast == nil {
		return
	}
	n.ghastAttack(p, ghast)
}

func (n *natureSpirit) processGateApproach(actor game.AreaActor) {
	if actor == nil || !actor.IsPlayer() {
		return
	}
	p := actor.AsPlayer()
	if p == nil || p.PrivateArea() != nil {
		return
	}
	n.checkSwampGateCrossing(p)
}

// ---- swamp gate ----

func (n *natureSpirit) recordSwampEntry(p *game.Player) bool {
	stage := n.quest.GetStage(p)
	if stage < natureStageStarted || stage >= natureStageSwamp {
		return false
	}
	n.quest.SetStage(p, natureStageSwamp)
	p.SendMessage(natureEnterSwampMessage)
	n.ensureWashingBowl(p)
	return true
}

func (n *natureSpirit) handleSwampGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != swampGateObjectID1 && request.ObjectID != swampGateObjectID2 {
		return
	}
	p := request.Player
	if p.Location().Y >= swampGatePassageY && n.quest.GetStage(p) < natureStageStarted {
		request.Handled = true
		p.SendMessage(natureSwampGateNotice)
		return
	}
	if p.Location().Y < swampGatePassageY {
		p.SendMessage("You skip gladly out of murky Mort Myre.")
		return
	}
	if !n.recordSwampEntry(p) {
		p.SendMessage(natureEnterSwampMessage)
	}
}

// checkSwampGateCrossing credits walking through another
// player's open gate.
func (n *natureSpirit) checkSwampGateCrossing(p *game.Player) {
	stage := n.quest.GetStage(p)
	if stage < natureStageStarted || stage >= natureStageSwamp {
		delete(n.gateApproach, p)
		return
	}
	at := p.Location()
	previous, known := n.gateApproach[p]
	if n.gateApproach == nil {
		n.gateApproach = map[*game.Player]game.Location{}
	}
	n.gateApproach[p] = at
	if !known || previous.Z != 0 || at.Z != 0 {
		return
	}
	if previous.Y >= swampGatePassageY && at.Y < swampGatePassageY &&
		maxInt(absInt(at.X-previous.X), absInt(at.Y-previous.Y)) <= 2 &&
		minInt(previous.X, at.X) <= swampGatePassageMaxX &&
		maxInt(previous.X, at.X) >= swampGatePassageMinX {
		n.recordSwampEntry(p)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---- grotto / altar ----

func (n *natureSpirit) handleGrotto(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	option := p81OptionOf(event)
	if event.ObjectID == grottoObjectID && strings.Contains(option, "enter") {
		stage := n.quest.GetStage(p)
		if stage < natureStageRitual {
			n.ensureQuestNpcs(p, true)
			if stage >= natureStageSwamp && stage < natureStageSpoken {
				variant := n.fillimanVariant(stage, p)
				if variant != nil {
					n.rt.startTranscript(p, fillimanNPCID, naturePage, variant.Variant, nil)
				}
				return true
			}
			p.SendMessage("You prepare to enter the Druid's grotto.")
			return true
		}
		interior := natureGrottoInterior
		if n.quest.IsComplete(p) {
			interior.Z = 1
		}
		p81Move(p, interior)
		if n.quest.GetStage(p) >= natureStageRitual &&
			n.quest.GetStage(p) < natureStageTransform {
			n.quest.SetStage(p, natureStageGrotto)
		}
		n.ensureQuestNpcs(p, false)
		return true
	}
	if (event.ObjectID == grottoExitObjectID || event.ObjectID == grottoExit2ObjectID) &&
		(strings.Contains(option, "exit") || strings.Contains(option, "leave")) {
		p.SendMessage("You prepare to exit the Druid's grotto.")
		scheduleLater(n.rt, 1, func() {
			p.SendMessage("You crawl back out of the grotto.")
			p81Move(p, natureGrottoSurface)
		})
		return true
	}
	if event.ObjectID == grottoInnerObjectID && strings.Contains(option, "search") {
		if n.quest.GetStage(p) < natureStageGrotto {
			return false
		}
		n.ensureQuestNpcs(p, false)
		npcID := fillimanNPCID
		if n.quest.GetStage(p) >= natureStageTransform {
			npcID = natureSpiritNPCID
		}
		variant := n.fillimanVariant(n.quest.GetStage(p), p)
		if variant != nil {
			n.rt.startTranscript(p, npcID, naturePage, variant.Variant, nil)
		}
		return true
	}
	if event.ObjectID == grottoTreeObjectID && strings.Contains(option, "search") {
		stage := n.quest.GetStage(p)
		if stage < natureStageMirror || stage >= natureStageJournal ||
			p81Has(p, journalItemID, 1) {
			return false
		}
		p81Give(p, journalItemID, 1)
		p.SendMessage("You find a journal hidden in the branches of the grotto tree.")
		return true
	}
	return false
}

func (n *natureSpirit) blessReplacementSickle(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID != silverSickleItemID {
		return
	}
	if event.ObjectID != grottoInnerObjectID && event.ObjectID != altarOfNatureID {
		return
	}
	p := event.Player
	if n.quest.GetStage(p) < natureStageSickle {
		return
	}
	event.Handled = true
	if !p81Has(p, silverSickleItemID, 1) {
		return
	}
	p81Delete(p, silverSickleItemID, 1)
	p81Give(p, silverSickleBItemID, 1)
	p.SendMessage("You bless the silver sickle.")
}

// prayAtNatureAltar: after the quest the altar of nature
// recharges Prayer to max+2.
func (n *natureSpirit) prayAtNatureAltar(p *game.Player) bool {
	if p == nil || !n.quest.IsComplete(p) {
		return false
	}
	maximum := p.Skills().MaxLevel(game.SkillPrayer) + 2
	if p.Skills().CurrentLevel(game.SkillPrayer) >= maximum {
		return true
	}
	p.PerformAnimation(645, 0)
	p.Skills().SetCurrentLevels(game.SkillPrayer, maximum)
	p.Skills().UpdateSkill(game.SkillPrayer)
	game.SendSoundEffect(p, 2674, 1, 0, 0)
	p.SendMessage("You recharge your prayer points at the altar of nature.")
	return true
}

func (n *natureSpirit) handleNatureAltarRequest(payload any) {
	if req, ok := payload.(*prayer.NatureQuestPrayerRequest); ok && req != nil {
		if n.prayAtNatureAltar(req.Player) {
			req.Handled = true
		}
	}
}

func (n *natureSpirit) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if n.quest.IsComplete(p) && natureInGrotto(p) && p.Location().Z == 0 {
		at := p.Location()
		p81Move(p, game.Location{X: at.X, Y: at.Y, Z: 1})
	}
	n.rt.refreshQuestList(p, false)
	n.ensureQuestNpcs(p, false)
	if n.quest.GetStage(p) >= natureStageSwamp {
		n.ensureWashingBowl(p)
	}
}

func (n *natureSpirit) handleLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(n.bloomWait, p)
	delete(n.pouchWait, p)
	delete(n.gateApproach, p)
	delete(n.ghastNext, p)
	n.clearSpawns(p)
	for npc, reveal := range n.visible {
		if reveal.owner != p {
			continue
		}
		delete(n.visible, npc)
		if n.api != nil {
			n.api.RemoveNpc(npc)
		}
	}
}

func registerNatureSpirit(rt *runtime, api *plugins.Api) *natureSpirit {
	n := &natureSpirit{
		rt: rt, api: api,
		spawned:      map[*game.Player]map[*game.NPC]bool{},
		visible:      map[*game.NPC]natureReveal{},
		gateApproach: map[*game.Player]game.Location{},
		ghastNext:    map[*game.Player]int{},
		bloomWait:    map[*game.Player]bool{},
		pouchWait:    map[*game.Player]bool{},
	}
	n.quest = rt.registerQuest(api, QuestDef{
		Key:             "nature_spirit",
		Name:            "Nature Spirit",
		VarpID:          natureVarp,
		HasVarp:         true,
		StartedValue:    intPtr(natureStageStarted),
		CompletionValue: intPtr(natureStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 3000, Label: "Crafting"},
			{SkillID: game.SkillHitpoints, Amount: 2000, Label: "Hitpoints"},
			{SkillID: game.SkillDefence, Amount: 2000, Label: "Defence"},
		},
		ScrollItemID:    intPtr(silverSickleBItemID),
		RewardItemLabel: "Silver sickle (b)",
		OtherRewards: []string{
			"An altar of nature",
			"Ability to fight Ghasts",
			"Access to Mort Myre swamp produce",
		},
		BuildJournal: natureJournal,
		OnReward:     n.grantReward,
	})
	api.PersistAttribute(natureFungusOfferingAttr, false)
	api.PersistAttribute(natureSpellOfferingAttr, false)
	api.OnNpcDialogueVariant(n.selectVariant)
	api.OnNpcDialogueCondition(n.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", n.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", n.handleAction)
	api.OnCustomEvent("npc-dialogue:line", n.handleLine)
	api.OnCustomEvent("door:toggle", n.handleSwampGate)
	api.OnNpcDeath(n.handleGhastDeath)
	noted := false
	api.OnItemOnNpc(n.handleItemOnFilliman, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(n.handlePouchOnGhast, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(n.handleProduceOnPouch, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(n.handleStoneOffering, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(n.blessReplacementSickle, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(n.handleSpellAction)
	api.OnItemAction(n.handleSickleAction)
	api.OnItemAction(n.handlePouchFill)
	api.OnGroundItemPickup(n.handleWashingBowlPickup)
	api.OnObjectInteraction(func(e *plugins.ObjectInteractionEvent) { n.handleGrotto(e) })
	api.OnObjectInteraction(func(e *plugins.ObjectInteractionEvent) { n.handleBloomPick(e) })
	api.OnCustomEvent("altar:nature-quest-prayer", n.handleNatureAltarRequest)
	api.OnObjectInteractionNamed("Altar of nature", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": func(event *plugins.ObjectInteractionEvent) bool {
			return n.prayAtNatureAltar(event.Player)
		},
	})
	api.OnPlayerLogin(n.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			n.handleLogout(event.Player)
		}
	})
	swamp := game.NewArea("Mort Myre Swamp",
		[]game.Boundary{game.NewBoundary(3380, 3590, 3310, 3457, 0)})
	swamp.PostEnterHook = func(actor game.AreaActor) {
		if actor == nil || !actor.IsPlayer() {
			return
		}
		p := actor.AsPlayer()
		if p == nil || p.PrivateArea() != nil {
			return
		}
		if n.api != nil {
			n.api.EmitCustomEvent("mort-myre:entered",
				map[string]any{"player": p})
		}
	}
	swamp.ProcessHook = n.processSwamp
	api.RegisterArea(swamp)
	approach := game.NewArea("Mort Myre gate approach",
		[]game.Boundary{game.NewBoundary(
			swampGatePassageMinX-2, swampGatePassageMaxX+2,
			swampGatePassageY, swampGatePassageY+2, 0)})
	approach.ProcessHook = n.processGateApproach
	api.RegisterArea(approach)
	return n
}
