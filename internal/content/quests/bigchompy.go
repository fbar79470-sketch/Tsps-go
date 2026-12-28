package quests

import (
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Big Chompy Bird Hunting (BigChompyBirdHunting.Quest.js,
// 910 lines, members).
//
// The words come from the "Big Chompy Bird Hunting"
// transcript page; Rantz, Fycie and Bugs are indexed, so
// this plugin supplies the by-stage variant selector, the
// prose-condition answers, the start hook (granting the
// quest start), the ogre-arrow hand-in (MSG "Rantz takes
// six ogre arrows off you.") and the seasoned-chompy
// completion action. The xrsps stage machine (varp 293)
// and its kill counter (varp 294) are ported here.
//
// The child shops, arrow fletching, cave/chest,
// bellows/toad bait, chompy kill/pluck, ingredient order
// and spit-roast cooking are wired below as quest-local
// interaction hooks. Arrow fletching itself is owned by
// the Fletching plugin.
//
// Revision 241 spawns Rantz as the nameless parent 1470;
// interaction events carry the varbit-resolved content
// id 14793 (NpcIdentifiers.RANTZ), so both are accepted
// alongside the historical 4855-4857 ids.
//
// Named gaps: the bait hint arrow has no session sender,
// so it goes out as the hint-arrow packet (the barrows
// precedent); the demonstration camera likewise rides
// the session camera surface. The hunt's landing-tile
// search reads the runtime clipping seam and the live
// NPC list (bigchompy_hunt.go).

const (
	bcPage      = "Big Chompy Bird Hunting"
	bcRantzPage = "Rantz"
	bcFyciePage = "Fycie"
	bcBugsPage  = "Bugs"

	bcVarp      = 293
	bcVarpKills = 294

	bcStageStarted            = 5
	bcStageGivenArrows        = 10
	bcStageKidsExplainedToads = 15
	bcStageBellowsTaken       = 20
	bcStageShownToad          = 25
	bcStageWaitingChompy      = 30
	bcStageChompyMissed       = 35
	bcStageRantzMissed        = 40
	bcStageGivenBow           = 45
	bcStageKilledChompy       = 50
	bcStageToldToCook         = 55
	bcStageChompyCooked       = 60
	bcStageComplete           = 65

	bcStartHook = "quest:big-chompy-bird-hunting:start"
	// "Rantz hands over an ogre bow. It's huge! ..."
	bcGiveBowMessageID = "u_dBhh"
	// Lost-bow reclaim: "You hand over the coins... and
	// Rantz hands over the bow."
	bcReclaimBowMessageID = "JRiYWE"
	// Bugs sells a knife and chisel for 10 coins.
	bcBugsToolsMessageID = "x2E72Z"
	// Fycie sells 25 feathers for 50 coins.
	bcFycieFeathersMessageID = "EA27SG"
	bcFycieFeatherPrice      = 50
	bcFycieFeatherAmount     = 25
	// "You show the bloated toad to Rantz. He nods with
	// approval."
	bcShowToadMessageID = "rAqfRS"
	// "Congratulations! Quest complete!" in
	// handing-the-chompy-to-rantz.
	bcCompleteActionID = "cmDp4e"

	// NPC ids (NpcIdentifiers in the cache dump).
	bcFycieNPCID     = 1471
	bcSwampToadNPCID = 1473
	bcChompyNPCID    = 1475
	bcDeadChompyID   = 1476

	// Item ids (ItemIdentifiers in the cache dump).
	bcOgreArrowID     = 2866
	bcOgreBowID       = 2883
	bcBloatedToadID   = 2875
	bcRawChompyID     = 2876
	bcSeasonedChompy  = 2882
	bcCookedChompyID  = 2878
	bcCookedChompy2ID = 2879
	bcBellowsID       = 2871
	bcBellows3ID      = 2872
	bcBellows2ID      = 2873
	bcBellows1ID      = 2874
	bcFeatherID       = 314
	bcPotatoID        = 1942
	bcOnionID         = 1957
	bcTomatoID        = 1982
	bcDoogleLeavesID  = 1573
	bcCabbageID       = 1965
	bcEquaLeavesID    = 2128
	bcKnifeID         = 946
	bcChiselID        = 1755

	// Object ids (ObjectIdentifiers in the cache dump).
	bcSwampBubblesID  = 684
	bcSwampBubbles2ID = 735
	bcCaveEntranceID  = 3379
	bcCaveExit8ID     = 3380
	bcCaveExit9ID     = 3381
	bcLockedChestID   = 3377
	bcOpenChestID     = 3378
	// MULTI_CHOMPYBIRD_SPITROAST_ENTITY has no generated
	// ObjectIdentifiers entry.
	bcSpitRoastID = 6895

	bcHuntWaitTicks   = 5
	bcHuntShotTicks   = 2
	bcHuntSettleTicks = 3
	bcBowReclaimCost  = 500

	bcRantzIngredientKey = "big-chompy-bird-hunting:rantz-ingredient"
	bcBugsIngredientKey  = "big-chompy-bird-hunting:bugs-ingredient"
	bcFycieIngredientKey = "big-chompy-bird-hunting:fycie-ingredient"
	bcBugsToolsKey       = "big-chompy-bird-hunting:bugs-tools-bought"
	bcFycieFeathersKey   = "big-chompy-bird-hunting:fycie-feathers-bought"
	bcKillsKey           = "big-chompy-bird-hunting:chompy-kills"
	bcHatsClaimedKey     = "big-chompy-bird-hunting:hats-claimed"

	bcRewardFletching = 262
	bcRewardCooking   = 1470
	bcRewardRanged    = 735
)

// "Rantz takes six ogre arrows off you." (Talk-to and
// item-use variants).
var bcTakeArrowsMessageIDs = map[string]bool{"pzg8li": true, "uvhloX": true}

// Rantz has more than one cache id but all reach the
// same transcript pages.
var (
	bcRantzIDs = map[int]bool{
		1470: true, 14793: true, 4855: true, 4856: true, 4857: true, 14794: true,
	}
	bcBugsIDs        = map[int]bool{1472: true, 7969: true}
	bcCookedChompy   = map[int]bool{bcCookedChompyID: true, bcCookedChompy2ID: true}
	bcBellowsStates  = []int{bcBellowsID, bcBellows1ID, bcBellows2ID, bcBellows3ID}
	bcCaveExits      = map[int]bool{bcCaveExit8ID: true, bcCaveExit9ID: true}
	bcReclaimSteps   = map[string]bool{"BmgmUE": true, "Zlt_Rt": true}
	bcBugsCoinSteps  = map[string]bool{"71iNkU": true, "4Q95fX": true}
	bcFycieCoinSteps = map[string]bool{"CMSJar": true, "GMF66H": true}

	// Cache loc 3379 is the 3x2 "Cave entrance" at
	// (2629,2998) with Enter. Its +6400 interior
	// footprint (2629-2631,9398-9399) is blocked terrain
	// (clip 0x220100), so the mouth's westmost walkable
	// tile is (2635,9397); the chest's south approach
	// (2637,9397) is reachable from there. q006 native
	// landed at the blocked 2630,9398. The exit lands on
	// the walkable south step of that same surface
	// entrance (2630,2997). The old -6400 mirror
	// (2647,2977) is a separate collision-enclosed
	// pocket: the real routefinder cannot reach Rantz,
	// the toad clearing or the swamp from it.
	bcCaveInside    = game.Location{X: 2635, Y: 9397, Z: 0}
	bcCaveSurface   = game.Location{X: 2630, Y: 2997, Z: 0}
	bcToadClearing  = game.Location{X: 2635, Y: 2966, Z: 0}
	bcSpitRoastTile = game.Location{X: 2630, Y: 2990, Z: 0}
)

// Ogre bow show/hat trade uses the bow's kill marks;
// thresholds and item ids come from cache examines
// 2978-2995 (Ogre Bowman 30 ... Expert Dragon Archer
// 4000).
type bcHat struct {
	label string
	kills int
	item  int
}

var bcHats = func() []bcHat {
	hats := []bcHat{
		{"ogre bowman", 30, 2978},
		{"bowman", 40, 2979},
		{"ogre yeoman", 50, 2980},
		{"yeoman", 70, 2981},
		{"ogre marksman", 95, 2982},
		{"marksman", 125, 2983},
		{"ogre woodsman", 170, 2984},
		{"woodsman", 225, 2985},
		{"ogre forester", 300, 2986},
		{"forester", 400, 2987},
		{"ogre bowmaster", 550, 2988},
		{"bowmaster", 700, 2989},
		{"ogre expert", 1000, 2990},
		{"expert", 1300, 2991},
		{"ogre dragon archer", 1700, 2992},
		{"dragon archer", 2250, 2993},
		{"expert ogre dragon archer", 3000, 2994},
		{"expert dragon archer", 4000, 2995},
	}
	sort.SliceStable(hats, func(i, j int) bool {
		return len(hats[i].label) > len(hats[j].label)
	})
	return hats
}()

// How each seasoning is named in the transcript's
// "Remember what the Ogre family wanted?" line.
var bcIngredientNames = map[int]string{
	bcPotatoID:       "potato",
	bcOnionID:        "onion",
	bcTomatoID:       "tomato",
	bcDoogleLeavesID: "doogle leaves",
	bcCabbageID:      "cabbage",
	bcEquaLeavesID:   "equa leaves",
}

// bcKillCredit is the
// "big-chompy-bird-hunting:kill-credit" payload:
// content may count a kill as more than one (a league
// fragment).
type bcKillCredit struct {
	Player *game.Player
	Kills  int
}

// bcHatClaimed is the
// "big-chompy-bird-hunting:hat-claimed" payload (the
// Western diary listens).
type bcHatClaimed struct {
	Player *game.Player
	Hat    string
	Kills  int
}

// bcPlucked is the "chompy:plucked" payload.
type bcPlucked struct {
	Player *game.Player
	NPC    *game.NPC
}

type bcFirstHunt struct {
	key any
	npc *game.NPC
}

type bigChompy struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	hunt  *bcHunt

	mu           sync.Mutex
	firstHunts   map[*game.Player]*bcFirstHunt
	firstChompy  map[*game.NPC]bool
	baitHintSeen map[*game.Player]bool
}

func bcHasBow(p *game.Player) bool {
	if p81Has(p, bcOgreBowID, 1) {
		return true
	}
	if p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == bcOgreBowID {
			return true
		}
	}
	return false
}

func (b *bigChompy) kills(p *game.Player) int { return p81Attr(p, bcKillsKey) }

func (b *bigChompy) hatsClaimed(p *game.Player) int { return p81Attr(p, bcHatsClaimedKey) }

func (b *bigChompy) hatClaimed(p *game.Player, index int) bool {
	return b.hatsClaimed(p)&(1<<index) != 0
}

func (b *bigChompy) claimableHat(p *game.Player) int {
	kills := b.kills(p)
	for index, hat := range bcHats {
		if kills >= hat.kills && !b.hatClaimed(p, index) {
			return index
		}
	}
	return -1
}

func bcHatForText(text string) (bcHat, int, bool) {
	value := strings.ToLower(text)
	for index, hat := range bcHats {
		if strings.Contains(value, hat.label) {
			return hat, index, true
		}
	}
	return bcHat{}, -1, false
}

func (b *bigChompy) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= bcStageComplete:
		return []string{"<str>I hunted and cooked a seasoned chompy for Rantz.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= bcStageChompyCooked:
		return []string{"Give the <col=800000>seasoned chompy</col> to Rantz."}
	case stage >= bcStageToldToCook:
		return []string{"Ask <col=800000>Bugs</col> and <col=800000>Fycie</col> which flavours they want,", "then cook the raw chompy on Rantz's spit roast."}
	case stage >= bcStageKilledChompy:
		return []string{"Pluck the dead chompy and show its raw meat to <col=800000>Rantz</col>."}
	case stage >= bcStageGivenBow:
		return []string{"Shoot the chompy with the <col=800000>ogre bow</col> and ogre arrows."}
	case stage >= bcStageRantzMissed:
		return []string{"Talk to <col=800000>Rantz</col> and ask him to let you use the ogre bow."}
	case stage >= bcStageChompyMissed:
		return []string{"Wait for Rantz to finish shooting at the chompy."}
	case stage >= bcStageWaitingChompy:
		return []string{"Wait for the chompy to come to the bait."}
	case stage >= bcStageShownToad:
		return []string{"Drop a <col=800000>bloated toad</col> in the clearing south of Rantz."}
	case stage >= bcStageBellowsTaken:
		return []string{"Fill the ogre bellows at swamp bubbles, inflate a swamp toad,", "then show the bloated toad to <col=800000>Rantz</col>."}
	case stage >= bcStageKidsExplainedToads:
		return []string{"Open the rock-covered chest in the cave for ogre bellows."}
	case stage >= bcStageGivenArrows:
		return []string{"Ask Rantz how to attract a chompy, then speak to his children."}
	case stage >= bcStageStarted:
		return []string{"Make six ogre arrows from achey logs, wolf bones and feathers,", "then give the arrows to <col=800000>Rantz</col>."}
	default:
		return []string{"I can start this quest by talking to <col=800000>Rantz</col> by the eastern coast of the <col=800000>Feldip Hills</col>."}
	}
}

func bcReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillFletching, bcRewardFletching)
	skills.AddExperiences(game.SkillCooking, bcRewardCooking)
	skills.AddExperiences(game.SkillRanged, bcRewardRanged)
}

func (b *bigChompy) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := b.quest.GetStage(p)

	if bcRantzIDs[ctx.NpcID] {
		switch {
		case stage >= bcStageComplete:
			return p81Variant(bcRantzPage, "after-big-chompy-bird-hunting")
		case stage >= bcStageChompyCooked:
			return p81Variant(bcPage, "handing-the-chompy-to-rantz-or-trying-to-cook-another-raw-chompy")
		case stage >= bcStageToldToCook:
			return p81Variant(bcPage, "talking-to-rantz-with-a-raw-chompy-talking-to-rantz-again-before-cooking-the-chompy")
		case stage >= bcStageGivenBow:
			if p81Has(p, bcRawChompyID, 1) {
				return p81Variant(bcPage, "talking-to-rantz-with-a-raw-chompy")
			}
			if stage < bcStageKilledChompy && !bcHasBow(p) {
				return p81Variant(bcPage, "talking-to-rantz-after-he-failed-reclaiming-a-lost-bow")
			}
			return p81Variant(bcPage, "talking-to-rantz-after-he-failed-talking-to-rantz-before-hunting-the-chompy")
		case stage >= bcStageRantzMissed:
			return p81Variant(bcPage, "talking-to-rantz-after-he-failed")
		case stage == bcStageShownToad:
			return p81Variant(bcPage, "returning-to-rantz-with-the-bloated-toad-talking-to-rantz-again")
		case stage >= bcStageShownToad:
			return p81Variant(bcPage, "successfully-attracting-a-chompy-after-the-chompy-eats-the-toad")
		case stage >= bcStageKidsExplainedToads:
			if p81Has(p, bcBloatedToadID, 1) {
				return p81Variant(bcPage, "returning-to-rantz-with-the-bloated-toad")
			}
			return p81Variant(bcPage, "using-ogre-arrows-made-by-the-player-on-rantz-returning-to-rantz-without-a-bloated-toad")
		case stage >= bcStageGivenArrows:
			return p81Variant(bcPage, "using-ogre-arrows-made-by-the-player-on-rantz-returning-to-rantz-without-a-bloated-toad")
		case stage >= bcStageStarted:
			if p81Has(p, bcOgreArrowID, 6) {
				return p81Variant(bcPage, "returning-to-rantz-with-six-or-more-ogre-arrows")
			}
			return p81Variant(bcPage, "starting-off-returning-to-rantz-without-ogre-arrows")
		default:
			return p81Variant(bcPage, "starting-off")
		}
	}

	if ctx.NpcID == bcFycieNPCID {
		switch {
		case stage >= bcStageComplete:
			return p81Variant(bcFyciePage, "after-big-chompy-bird-hunting")
		case stage >= bcStageToldToCook:
			return p81Variant(bcPage, "talking-to-rantz-with-a-raw-chompy-getting-the-ingredient-order-from-fycie")
		case stage >= bcStageKidsExplainedToads:
			return p81Variant(bcPage, "returning-to-rantz-with-the-bloated-toad-talking-to-fycie")
		case stage >= bcStageGivenArrows:
			return p81Variant(bcPage, "using-ogre-arrows-made-by-the-player-on-rantz-talking-to-fycie")
		case stage >= bcStageStarted:
			if p81Attr(p, bcFycieFeathersKey) != 0 {
				return p81Variant(bcPage, "starting-off-talking-to-fycie-talking-to-fycie-after-buying-her-feathers")
			}
			return p81Variant(bcPage, "starting-off-talking-to-fycie")
		default:
			return nil
		}
	}

	if bcBugsIDs[ctx.NpcID] {
		switch {
		case stage >= bcStageComplete:
			return p81Variant(bcBugsPage, "after-big-chompy-bird-hunting")
		case stage >= bcStageToldToCook:
			return p81Variant(bcPage, "talking-to-rantz-with-a-raw-chompy-getting-the-ingredient-order-from-bugs")
		case stage >= bcStageKidsExplainedToads:
			return p81Variant(bcPage, "returning-to-rantz-with-the-bloated-toad-talking-to-bugs")
		case stage >= bcStageGivenArrows:
			return p81Variant(bcPage, "using-ogre-arrows-made-by-the-player-on-rantz-talking-to-bugs")
		case stage >= bcStageStarted:
			if p81Attr(p, bcBugsToolsKey) != 0 {
				return p81Variant(bcPage, "starting-off-talking-to-bugs-without-a-chisel-and-knife-talking-to-bugs-after-buying-his-chisel-and-knife")
			}
			return p81Variant(bcPage, "starting-off-talking-to-bugs-without-a-chisel-and-knife")
		default:
			return nil
		}
	}
	return nil
}

func bcCanReceiveFeathers(p *game.Player) bool {
	return p.Inventory() != nil &&
		p.Inventory().GetAddableAmount(game.NewItem(bcFeatherID, bcFycieFeatherAmount)) == bcFycieFeatherAmount
}

// Answer the transcript's prose conditions, scoped to
// this quest's NPCs and steps.
func (b *bigChompy) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	isOurs := bcRantzIDs[event.NpcID] || event.NpcID == bcFycieNPCID || bcBugsIDs[event.NpcID]
	if !isOurs {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "more than six ogre arrows not made by themselves"):
		return p81Answer(false)
	case strings.Contains(value, "has less than six ogre arrows"):
		return p81Answer(!p81Has(p, bcOgreArrowID, 6))
	case strings.Contains(value, "has six or more ogre arrows"):
		return p81Answer(p81Has(p, bcOgreArrowID, 6))
	case strings.Contains(value, "using a raw chompy on rantz"):
		return p81Answer(false)
	case strings.Contains(value, "using ogre arrows not made by the player"):
		return p81Answer(false)
	case strings.Contains(value, "missing at least one requirement"):
		if !bcRantzIDs[event.NpcID] || event.StepID != "THE8iv" {
			return nil
		}
		skills := p.Skills()
		return p81Answer(skills.MaxLevel(game.SkillRanged) < 30 ||
			skills.MaxLevel(game.SkillCooking) < 30 ||
			skills.MaxLevel(game.SkillFletching) < 5)
	case strings.Contains(value, "does not have the bow"):
		return p81Answer(!bcHasBow(p))
	case strings.Contains(value, "has an ogre bow"):
		return p81Answer(bcHasBow(p))
	case strings.Contains(value, "already claimed all newly claimable hats"):
		return p81Answer(b.kills(p) >= 30 && b.claimableHat(p) < 0)
	case strings.Contains(value, "has 0 chompy kills"):
		return p81Answer(b.kills(p) == 0)
	case strings.Contains(value, "at least one but less than 30 chompy kills"):
		kills := b.kills(p)
		return p81Answer(kills >= 1 && kills < 30)
	case strings.Contains(value, "obtained enough chompy kills for a new hat"):
		return p81Answer(b.claimableHat(p) >= 0)
	case strings.Contains(value, "full inventory at any point now or below"):
		return p81Answer(p81FreeSlots(p) <= 0)
	case strings.Contains(value, "has enough inventory space"):
		return p81Answer(p81FreeSlots(p) > 0)
	case strings.Contains(value, "not claimed the") && strings.Contains(value, "hat before"):
		if hat, index, ok := bcHatForText(value); ok {
			return p81Answer(b.kills(p) >= hat.kills && !b.hatClaimed(p, index))
		}
		return nil
	case strings.Contains(value, "doesn't have enough coins") ||
		strings.Contains(value, "has enough coins"):
		if !bcRantzIDs[event.NpcID] || !bcReclaimSteps[event.StepID] {
			return nil
		}
		if strings.Contains(value, "doesn't") {
			return p81Answer(!p81Has(p, coinsItemID, bcBowReclaimCost))
		}
		return p81Answer(p81Has(p, coinsItemID, bcBowReclaimCost))
	case strings.Contains(value, "does not have 10 coins") ||
		strings.Contains(value, "has 10 coins and inventory space"):
		if !bcBugsIDs[event.NpcID] || !bcBugsCoinSteps[event.StepID] {
			return nil
		}
		if strings.Contains(value, "does not") {
			return p81Answer(!p81Has(p, coinsItemID, 10))
		}
		return p81Answer(p81Has(p, coinsItemID, 10) && p81FreeSlots(p) >= 2)
	case strings.Contains(value, "does not have 50 coins") ||
		strings.Contains(value, "has 50 coins and inventory space"):
		if event.NpcID != bcFycieNPCID || !bcFycieCoinSteps[event.StepID] {
			return nil
		}
		if strings.Contains(value, "does not") {
			return p81Answer(!p81Has(p, coinsItemID, bcFycieFeatherPrice))
		}
		return p81Answer(p81Has(p, coinsItemID, bcFycieFeatherPrice) &&
			p81FreeSlots(p) >= 1 && bcCanReceiveFeathers(p))
	}
	return nil
}

func (b *bigChompy) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !bcRantzIDs[event.NPCID] || event.Hook != bcStartHook {
		return
	}
	if b.quest.GetStage(event.Player) < bcStageStarted {
		b.quest.SetStage(event.Player, bcStageStarted)
	}
}

// Bellows on swamp bubbles, and raw chompy on Rantz's
// spit-roast.
func (b *bigChompy) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == bcSwampBubblesID || event.ObjectID == bcSwampBubbles2ID {
		if b.quest.GetStage(p) < bcStageKidsExplainedToads {
			return
		}
		isBellows := false
		for _, id := range bcBellowsStates {
			if id == event.ItemID {
				isBellows = true
			}
		}
		if !isBellows || !p81Has(p, event.ItemID, 1) {
			return
		}
		event.Handled = true
		if event.ItemID == bcBellows3ID {
			p.SendMessage("Your ogre bellows are already full of swamp gas.")
			return
		}
		p81Delete(p, event.ItemID, 1)
		p81Give(p, bcBellows3ID, 1)
		p.SendMessage("You fill the ogre bellows with thick swamp gas.")
		return
	}
	if event.ObjectID == bcSpitRoastID && event.ItemID == bcRawChompyID {
		location := event.Location
		if location.X != bcSpitRoastTile.X || location.Y != bcSpitRoastTile.Y {
			return
		}
		b.cookChompy(event)
	}
}

// Cook only once Rantz and both children have named
// their ingredient.
func (b *bigChompy) cookChompy(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	stage := b.quest.GetStage(p)
	if stage < bcStageToldToCook || b.quest.IsComplete(p) {
		return
	}
	if stage >= bcStageChompyCooked && p81Has(p, bcSeasonedChompy, 1) {
		return
	}
	if !p81Has(p, bcRawChompyID, 1) {
		return
	}
	event.Handled = true
	wanted := []int{
		p81Attr(p, bcRantzIngredientKey),
		p81Attr(p, bcBugsIngredientKey),
		p81Attr(p, bcFycieIngredientKey),
	}
	for _, id := range wanted {
		if id == 0 {
			p.SendMessage("Ask Rantz, Bugs and Fycie what they want with their chompy first.")
			return
		}
	}
	for _, id := range wanted {
		if !p81Has(p, id, 1) {
			// Both lines of the transcript's refusal
			// (npc-dialogues,
			// "…without-the-requested-ingredients"). The
			// second is a template there — "[potato/onion]"
			// and friends are the Wiki's either/or notation
			// for the random pairs — so it is filled from
			// what the family actually asked for, in the
			// transcript's order: Rantz, then Fycie, then
			// Bugs.
			p.SendMessage("You don't have all the ingredients yet to cook the chompy bird for the ogre family.")
			p.SendMessage("Remember what the Ogre family wanted? Rantz wanted " +
				bcIngredientNames[wanted[0]] + ". Fycie wanted " +
				bcIngredientNames[wanted[2]] + ". Bugs wanted " +
				bcIngredientNames[wanted[1]] + ".")
			return
		}
	}
	p81Delete(p, bcRawChompyID, 1)
	for _, id := range wanted {
		p81Delete(p, id, 1)
	}
	p81Give(p, bcSeasonedChompy, 1)
	if stage < bcStageChompyCooked {
		b.quest.SetStage(p, bcStageChompyCooked)
	}
	p.SendMessage("You add the other ingredients and cook the food.")
}

// Cave entrance/exit and the ogre chest.
func (b *bigChompy) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == bcCaveEntranceID {
		if b.quest.GetStage(p) < bcStageKidsExplainedToads {
			return
		}
		event.Handled = true
		p81Move(p, bcCaveInside)
		return
	}
	if bcCaveExits[event.ObjectID] {
		if b.quest.GetStage(p) < bcStageKidsExplainedToads {
			return
		}
		event.Handled = true
		p81Move(p, bcCaveSurface)
		return
	}
	if event.ObjectID != bcLockedChestID && event.ObjectID != bcOpenChestID {
		return
	}
	stage := b.quest.GetStage(p)
	if stage < bcStageKidsExplainedToads {
		return
	}
	event.Handled = true
	for _, id := range bcBellowsStates {
		if p81Has(p, id, 1) {
			p.SendMessage("You already have some ogre bellows.")
			return
		}
	}
	p81Give(p, bcBellowsID, 1)
	p.SendMessage("You take a pair of bellows.")
	if stage < bcStageBellowsTaken {
		b.quest.SetStage(p, bcStageBellowsTaken)
	}
}

// Inflate a swamp toad and pluck the dead chompy.
func (b *bigChompy) handleNpcInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	action := strings.ToLower(p81NpcOptionOf(event))
	if event.NpcID == bcSwampToadNPCID && strings.Contains(action, "inflate") {
		b.inflateToad(event)
		return
	}
	if event.NpcID == bcDeadChompyID && strings.Contains(action, "pluck") {
		b.pluckChompy(event)
	}
}

func (b *bigChompy) inflateToad(event *plugins.NpcInteractionEvent) {
	p := event.Player
	if b.quest.GetStage(p) < bcStageBellowsTaken {
		return
	}
	bellowsState := 0
	for _, id := range []int{bcBellows3ID, bcBellows2ID, bcBellows1ID} {
		if p81Has(p, id, 1) {
			bellowsState = id
			break
		}
	}
	if bellowsState == 0 {
		p.SendMessage("You need ogre bellows filled with swamp gas.")
		event.Handled = true
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You need an empty inventory slot for the bloated toad.")
		event.Handled = true
		return
	}
	nextState := bcBellowsID
	switch bellowsState {
	case bcBellows3ID:
		nextState = bcBellows2ID
	case bcBellows2ID:
		nextState = bcBellows1ID
	}
	p81Delete(p, bellowsState, 1)
	p81Give(p, nextState, 1)
	p81Give(p, bcBloatedToadID, 1)
	if event.NPC != nil {
		b.api.RemoveNpc(event.NPC)
	}
	p.SendMessage("You manage to catch the toad and inflate it with the swamp gas.")
	event.Handled = true
}

func (b *bigChompy) pluckChompy(event *plugins.NpcInteractionEvent) {
	p, npc := event.Player, event.NPC
	if b.quest.GetStage(p) < bcStageKilledChompy {
		return
	}
	event.Handled = true
	if !p.IsRegistered() || p.Busy() || npc == nil ||
		!b.hunt.ownsCarcass(p, npc) || !npc.IsRegistered() ||
		npc.Owner() != p || npc.PrivateArea() != p.PrivateArea() ||
		!p.Location().IsWithinDistance(npc.Location(), 1) {
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You need an empty inventory slot to pluck the chompy.")
		return
	}
	p81Give(p, bcRawChompyID, 1)
	b.hunt.forgetCarcass(npc)
	if area := npc.PrivateArea(); area != nil {
		area.Detach(npc)
	}
	b.api.RemoveNpc(npc)
	p.SendMessage("You pluck the chompy bird.")
	b.api.EmitCustomEvent("chompy:plucked", &bcPlucked{Player: p, NPC: npc})
}

func (b *bigChompy) spawnCarcass(p *game.Player, location game.Location, area *game.PrivateArea) *game.NPC {
	npc := b.api.SpawnNpc(bcDeadChompyID, location, p)
	if npc == nil {
		return nil
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	if area != nil {
		area.Add(npc)
	}
	b.hunt.trackCarcass(npc, p)
	return npc
}

// bcCameraSender is the session camera surface.
type bcCameraSender interface {
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendPacket(packet []byte)
}

func bcCamera(p *game.Player, move, look *[3]int) {
	if p == nil || p.Session == nil {
		return
	}
	sender, ok := p.Session.(bcCameraSender)
	if !ok {
		return
	}
	motion := protocol.CameraMotionRates(232, 100, false)
	if move != nil {
		sender.SendCameraMoveTo(move[0], move[1], move[2], motion)
	}
	if look != nil {
		sender.SendCameraLookAt(look[0], look[1], look[2], motion)
	}
}

func bcCameraReset(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	if sender, ok := p.Session.(bcCameraSender); ok {
		sender.SendCameraReset()
	}
}

func (b *bigChompy) nearbyRantz(p *game.Player) *game.NPC {
	if b.rt.npcsFunc == nil {
		return nil
	}
	for _, npc := range b.rt.npcsFunc() {
		if npc != nil && bcRantzIDs[npc.ContentID()] &&
			npc.Location().IsWithinDistance(p.Location(), 16) &&
			npc.PrivateArea() == p.PrivateArea() {
			return npc
		}
	}
	return nil
}

// Ends Rantz's claim on the demonstration bird. The bird
// is not removed: it stays the player's hunted chompy
// and can be killed with the ogre bow if it is still
// there when the bow is given (Wiki: "If you're quick
// getting the bow, the already spawned chompy bird can
// be killed").
func (b *bigChompy) releaseDemonstrationChompy(p *game.Player) {
	b.mu.Lock()
	hunt := b.firstHunts[p]
	if hunt != nil && hunt.npc != nil {
		delete(b.firstChompy, hunt.npc)
		hunt.npc = nil
	}
	b.mu.Unlock()
}

func (b *bigChompy) cancelFirstHunt(p *game.Player) {
	b.mu.Lock()
	hunt := b.firstHunts[p]
	delete(b.firstHunts, p)
	b.mu.Unlock()
	if hunt != nil {
		b.rt.p81Cancel(hunt.key)
	}
	// releaseDemonstrationChompy reads firstHunts, which
	// is now cleared; drop the claim directly.
	if hunt != nil && hunt.npc != nil {
		b.mu.Lock()
		delete(b.firstChompy, hunt.npc)
		b.mu.Unlock()
	}
	bcCameraReset(p)
}

// The demonstration starts only after a bait actually
// attracts a bird.
func (b *bigChompy) startFirstHunt(p *game.Player, npc *game.NPC) {
	b.mu.Lock()
	if _, exists := b.firstHunts[p]; exists {
		b.mu.Unlock()
		return
	}
	key := &struct{ _ int }{}
	hunt := &bcFirstHunt{key: key, npc: npc}
	b.firstHunts[p] = hunt
	b.firstChompy[npc] = true
	b.mu.Unlock()
	npc.ForceChat("Sqwirk!")
	b.quest.SetStage(p, bcStageWaitingChompy)
	at := npc.Location()
	bcCamera(p, &[3]int{at.X + 9, at.Y + 9, 400}, &[3]int{at.X, at.Y, 100})
	p.SendMessage("A chompy swoops down!")
	current := func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.firstHunts[p] == hunt
	}
	b.rt.p81Later(key, bcHuntWaitTicks, func() {
		if !current() || b.quest.GetStage(p) != bcStageWaitingChompy {
			return
		}
		b.quest.SetStage(p, bcStageChompyMissed)
		rantz := b.nearbyRantz(p)
		if rantz != nil {
			rantz.ForceChat("Hey, dere's da chompy, I's gonna shoot it.")
		}
		p.SendMessage("Rantz: Hey, dere's da chompy, I's gonna shoot it.")
		bcCamera(p, nil, &[3]int{at.X, at.Y, 100})
		b.rt.p81Later(key, bcHuntShotTicks, func() {
			if !current() || b.quest.GetStage(p) != bcStageChompyMissed {
				return
			}
			p.SendMessage("Rantz keeps missing the chompy bird...")
			if rantz != nil {
				rantz.ForceChat("Grrr...de'ese arrows are rubbish.")
			}
			b.releaseDemonstrationChompy(p)
			bcCameraReset(p)
			b.rt.p81Later(key, bcHuntSettleTicks, func() {
				if !current() {
					return
				}
				if !p.IsRegistered() || b.quest.GetStage(p) != bcStageChompyMissed {
					b.mu.Lock()
					delete(b.firstHunts, p)
					b.mu.Unlock()
					return
				}
				b.mu.Lock()
				delete(b.firstHunts, p)
				b.mu.Unlock()
				b.quest.SetStage(p, bcStageRantzMissed)
				p.SendMessage("Rantz: Grrr...de'ese arrows are rubbish.")
			})
		})
	})
}

func (b *bigChompy) handleAttracted(p *game.Player, npc *game.NPC) {
	stage := b.quest.GetStage(p)
	if stage >= bcStageShownToad && stage < bcStageRantzMissed &&
		p.PrivateArea() == npc.PrivateArea() &&
		p.Location().IsWithinDistance(npc.Location(), 32) {
		b.startFirstHunt(p, npc)
	}
}

func (b *bigChompy) handleBaitExpired(p *game.Player, remaining int) {
	b.mu.Lock()
	_, demonstrating := b.firstHunts[p]
	b.mu.Unlock()
	if remaining == 0 && b.quest.GetStage(p) == bcStageWaitingChompy && !demonstrating {
		b.quest.SetStage(p, bcStageShownToad)
	}
}

func (b *bigChompy) incrementKills(p *game.Player) int {
	// Content may count a kill as more than one
	// ("big-chompy-bird-hunting:kill-credit", a league
	// fragment).
	credit := &bcKillCredit{Player: p, Kills: 1}
	b.api.EmitCustomEvent("big-chompy-bird-hunting:kill-credit", credit)
	amount := 1
	if credit.Kills > 1 {
		amount = credit.Kills
	}
	kills := b.kills(p) + amount
	p.SetAttribute(bcKillsKey, kills)
	if sender, ok := p.Session.(interface{ SendVarp(int, int) }); ok && p.Session != nil {
		sender.SendVarp(bcVarpKills, kills)
	}
	return kills
}

func (b *bigChompy) grantHat(p *game.Player, text string) {
	if b.quest.GetStage(p) < bcStageComplete || !bcHasBow(p) || p81FreeSlots(p) <= 0 {
		return
	}
	hat, index, ok := bcHatForText(text)
	if !ok || b.hatClaimed(p, index) {
		return
	}
	if !p81Has(p, hat.item, 1) {
		p81Give(p, hat.item, 1)
		b.api.EmitCustomEvent("collection-log:obtain", map[string]any{
			"player": p, "itemId": hat.item, "amount": 1,
		})
	}
	p.SetAttribute(bcHatsClaimedKey, b.hatsClaimed(p)|(1<<index))
	b.api.EmitCustomEvent("big-chompy-bird-hunting:hat-claimed",
		&bcHatClaimed{Player: p, Hat: hat.label, Kills: b.kills(p)})
}

// Chompys can only be hurt with the ogre bow and ogre
// arrows.
func (b *bigChompy) handleCanAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil {
		return
	}
	deny := func(message string) {
		allowed := false
		event.Allow = &allowed
		attacker.SendMessage(message)
	}
	if b.hunt.isLeaving(target) {
		allowed := false
		event.Allow = &allowed
		return
	}
	b.mu.Lock()
	demonstration := b.firstChompy[target]
	b.mu.Unlock()
	if demonstration {
		deny("Rantz is shooting this chompy.")
		return
	}
	if !b.hunt.ownsBird(attacker, target) {
		return
	}
	if b.quest.GetStage(attacker) < bcStageGivenBow {
		deny("Talk to Rantz about the ogre bow first.")
		return
	}
	weapon, arrows := -1, -1
	if attacker.Equipment() != nil {
		weapon = attacker.Equipment().ItemAt(game.WeaponSlot).ID()
		arrows = attacker.Equipment().ItemAt(game.AmmunitionSlot).ID()
	}
	if weapon != bcOgreBowID || arrows != bcOgreArrowID {
		deny("Chompys can only be hurt with an ogre bow and ogre arrows.")
	}
}

// The hunted chompy leaves a pluckable carcass for the
// player who killed it.
func (b *bigChompy) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != bcChompyNPCID || event.Killer == nil ||
		event.NPC == nil {
		return
	}
	p := event.Killer
	if !b.hunt.ownsBird(p, event.NPC) {
		return
	}
	b.hunt.removeBird(event.NPC)
	stage := b.quest.GetStage(p)
	location := event.Location
	if stage >= bcStageGivenBow && stage < bcStageKilledChompy {
		b.quest.SetStage(p, bcStageKilledChompy)
	} else if stage < bcStageKilledChompy && !b.quest.IsComplete(p) {
		return
	}
	if b.quest.IsComplete(p) {
		b.incrementKills(p)
	}
	b.spawnCarcass(p, location, event.NPC.PrivateArea())
	p.SendMessage("You killed the chompy bird.")
}

// Cache Drop places bait; Release / Release All let the
// toads escape instead.
func (b *bigChompy) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != bcBloatedToadID {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	if option == "release" || option == "release all" {
		event.Handled = true
		inventory := p.Inventory()
		if inventory == nil || inventory.ItemAt(event.Slot).ID() != bcBloatedToadID {
			return
		}
		if option == "release all" {
			for slot := 0; slot < inventory.Capacity(); slot++ {
				if inventory.ItemAt(slot).ID() == bcBloatedToadID {
					inventory.DeleteAtSlot(slot, inventory.ItemAt(slot).Amount(), true)
				}
			}
		} else {
			inventory.DeleteAtSlot(event.Slot, 1, true)
		}
		p.ForceChat("Free the fatsy toady!")
		return
	}
	if option != "drop" {
		return
	}
	stage := b.quest.GetStage(p)
	if stage < bcStageShownToad {
		p.SendMessage("You should ask Rantz where to place this toad.")
		event.Handled = true
		return
	}
	event.Handled = true
	if stage >= bcStageKilledChompy && !b.quest.IsComplete(p) {
		if p81Has(p, bcRawChompyID, 1) || p81Has(p, bcSeasonedChompy, 1) ||
			b.hunt.hasCarcass(p) {
			p.SendMessage("You have no reason to place another toad right now.")
			return
		}
	}
	if stage >= bcStageRantzMissed && stage < bcStageGivenBow {
		p.SendMessage("Talk to Rantz about the ogre bow first.")
		return
	}
	if !p81Has(p, bcBloatedToadID, 1) {
		return
	}
	if !b.hunt.place(p) {
		return
	}
	p81Delete(p, bcBloatedToadID, 1)
	p.SendMessage("You place the bloated toad on the ground.")
	if stage == bcStageShownToad {
		b.quest.SetStage(p, bcStageWaitingChompy)
	}
}

// QH uses the ogre arrows on Rantz; that route has its
// own hand-in message.
func (b *bigChompy) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !bcRantzIDs[event.NpcID] {
		return
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	if b.quest.IsComplete(p) && bcCookedChompy[event.ItemID] {
		p81Delete(p, event.ItemID, 1)
		event.Handled = true
		b.rt.startTranscript(p, event.NpcID, bcRantzPage, "giving-rantz-a-cooked-chompy", event.Target)
		return
	}
	if event.ItemID != bcOgreArrowID || stage < bcStageStarted {
		return
	}
	variant := "starting-off-using-less-than-6-ogre-arrows-on-rantz"
	switch {
	case stage >= bcStageGivenArrows:
		variant = "using-ogre-arrows-made-by-the-player-on-rantz-using-ogre-arrows-on-rantz-after-giving-him-some-already"
	case p81Has(p, bcOgreArrowID, 6):
		variant = "using-ogre-arrows-made-by-the-player-on-rantz"
	}
	event.Handled = true
	b.rt.startTranscript(p, event.NpcID, bcPage, variant, event.Target)
}

// Ask the key question, then show the bloated toad to
// move on.
func (b *bigChompy) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !bcRantzIDs[event.NPCID] {
		return
	}
	if b.quest.GetStage(event.Player) != bcStageGivenArrows {
		return
	}
	if strings.Contains(event.Option, "How do we make the chompys come?") {
		b.quest.SetStage(event.Player, bcStageKidsExplainedToads)
	}
}

// Record what Rantz/Bugs/Fycie ask for as their dialogue
// is played.
func (b *bigChompy) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := b.quest.GetStage(p)
	value := strings.ToLower(event.Text)
	// Rantz names his ingredient twice: in the cooking
	// request when the raw chompy is shown (stage 50),
	// and again in the "again before cooking" page
	// (stage 55+), where the pair is rolled fresh.
	// Record whichever he said last, or the player is
	// told "Potato" and the cook still demands the
	// "Onion" recorded earlier, which is the one
	// combination that works (#3807).
	if bcRantzIDs[event.NPCID] && stage >= bcStageKilledChompy &&
		stage < bcStageChompyCooked {
		if strings.Contains(value, "wants onion") {
			p.SetAttribute(bcRantzIngredientKey, bcOnionID)
		} else if strings.Contains(value, "wants potato") {
			p.SetAttribute(bcRantzIngredientKey, bcPotatoID)
		}
		// Advance only once Rantz has named his
		// ingredient, so closing the dialogue before this
		// line leaves stage 50 and replays the full
		// cooking request.
		if strings.Contains(value, "particular about our chompy yumms") {
			b.quest.SetStage(p, bcStageToldToCook)
		}
		return
	}
	if bcBugsIDs[event.NPCID] && stage >= bcStageToldToCook &&
		stage < bcStageChompyCooked {
		if strings.Contains(value, "equa leaves") {
			p.SetAttribute(bcBugsIngredientKey, bcEquaLeavesID)
		} else if strings.Contains(value, "cabbage") {
			p.SetAttribute(bcBugsIngredientKey, bcCabbageID)
		}
		return
	}
	if event.NPCID == bcFycieNPCID && stage >= bcStageToldToCook &&
		stage < bcStageChompyCooked {
		if strings.Contains(value, "tomato") {
			p.SetAttribute(bcFycieIngredientKey, bcTomatoID)
		} else if strings.Contains(value, "doogle leaves") {
			p.SetAttribute(bcFycieIngredientKey, bcDoogleLeavesID)
		}
	}
}

func (b *bigChompy) buyBugsTools(p *game.Player) {
	if p81Attr(p, bcBugsToolsKey) != 0 {
		return
	}
	if !p81Has(p, coinsItemID, 10) || p81FreeSlots(p) < 2 {
		return
	}
	p81Delete(p, coinsItemID, 10)
	p81Give(p, bcKnifeID, 1)
	p81Give(p, bcChiselID, 1)
	p.SetAttribute(bcBugsToolsKey, 1)
}

func (b *bigChompy) buyFycieFeathers(p *game.Player) {
	if p81Attr(p, bcFycieFeathersKey) != 0 {
		return
	}
	if !p81Has(p, coinsItemID, bcFycieFeatherPrice) || p81FreeSlots(p) < 1 ||
		!bcCanReceiveFeathers(p) {
		return
	}
	p81Delete(p, coinsItemID, bcFycieFeatherPrice)
	p81Give(p, bcFeatherID, bcFycieFeatherAmount)
	p.SetAttribute(bcFycieFeathersKey, 1)
}

// The transcript's item hand-outs and hand-ins.
func (b *bigChompy) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if bcRantzIDs[event.NPCID] &&
		strings.Contains(strings.ToLower(event.Text), "this is the hat for") {
		b.grantHat(p, event.Text)
		return
	}
	if bcBugsIDs[event.NPCID] && event.StepID == bcBugsToolsMessageID {
		b.buyBugsTools(p)
		return
	}
	if event.NPCID == bcFycieNPCID && event.StepID == bcFycieFeathersMessageID {
		b.buyFycieFeathers(p)
		return
	}
	if !bcRantzIDs[event.NPCID] {
		return
	}
	stage := b.quest.GetStage(p)
	switch {
	case bcTakeArrowsMessageIDs[event.StepID]:
		if stage < bcStageStarted || stage >= bcStageGivenArrows ||
			!p81Has(p, bcOgreArrowID, 6) {
			return
		}
		p81Delete(p, bcOgreArrowID, 6)
		b.quest.SetStage(p, bcStageGivenArrows)
	case event.StepID == bcShowToadMessageID:
		if stage < bcStageBellowsTaken || stage >= bcStageShownToad ||
			!p81Has(p, bcBloatedToadID, 1) {
			return
		}
		b.quest.SetStage(p, bcStageShownToad)
	case event.StepID == bcGiveBowMessageID:
		if stage < bcStageRantzMissed || stage >= bcStageGivenBow {
			return
		}
		if !bcHasBow(p) {
			if p81FreeSlots(p) <= 0 {
				event.Handled = true
				p.SendMessage("You need an empty inventory slot for the ogre bow.")
				return
			}
			p81Give(p, bcOgreBowID, 1)
		}
		b.quest.SetStage(p, bcStageGivenBow)
	case event.StepID == bcReclaimBowMessageID:
		if stage < bcStageGivenBow || stage >= bcStageKilledChompy || bcHasBow(p) {
			return
		}
		if !p81Has(p, coinsItemID, bcBowReclaimCost) {
			return
		}
		if p81FreeSlots(p) <= 0 {
			event.Handled = true
			p.SendMessage("You need an empty inventory slot for the ogre bow.")
			return
		}
		p81Delete(p, coinsItemID, bcBowReclaimCost)
		p81Give(p, bcOgreBowID, 1)
	case event.StepID == bcCompleteActionID:
		if stage < bcStageChompyCooked || b.quest.IsComplete(p) {
			return
		}
		if !p81Has(p, bcSeasonedChompy, 1) {
			return
		}
		p81Delete(p, bcSeasonedChompy, 1)
		b.quest.Complete(p, CompleteOptions{})
	}
}

func (b *bigChompy) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Placed bait and the demonstration are transient;
	// interrupted saves need a retry.
	stage := b.quest.GetStage(p)
	if stage == bcStageWaitingChompy || stage == bcStageChompyMissed {
		b.quest.SetStage(p, bcStageShownToad)
	}
	if sender, ok := p.Session.(interface{ SendVarp(int, int) }); ok && p.Session != nil {
		sender.SendVarp(bcVarpKills, b.kills(p))
	}
	b.rt.refreshQuestList(p, false)
}

// Later login hooks (including Temple of the Eye) reset
// the hint channel. Restore this quest's saved placement
// marker after all of those hooks.
func (b *bigChompy) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		b.syncBaitHint(p)
	}
}

func (b *bigChompy) syncBaitHint(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	sender, ok := p.Session.(bcCameraSender)
	if !ok {
		return
	}
	if b.quest.GetStage(p) == bcStageShownToad {
		sender.SendPacket(protocol.EncodeHintArrow(2,
			bcToadClearing.X, bcToadClearing.Y, 0, 0))
		b.mu.Lock()
		b.baitHintSeen[p] = true
		b.mu.Unlock()
		return
	}
	b.mu.Lock()
	seen := b.baitHintSeen[p]
	delete(b.baitHintSeen, p)
	b.mu.Unlock()
	if seen {
		sender.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
	}
}

func (b *bigChompy) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key == "big_chompy_bird_hunting" {
		b.syncBaitHint(event.Player)
	}
}

func (b *bigChompy) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	b.mu.Lock()
	delete(b.baitHintSeen, p)
	b.mu.Unlock()
	b.cancelFirstHunt(p)
	b.hunt.cleanup(p)
}

func (b *bigChompy) handleShutdown(event *plugins.ServerLifecycleEvent) {
	b.hunt.shutdown()
}

func registerBigChompyBirdHunting(rt *runtime, api *plugins.Api) *bigChompy {
	b := &bigChompy{
		rt: rt, api: api,
		firstHunts:   map[*game.Player]*bcFirstHunt{},
		firstChompy:  map[*game.NPC]bool{},
		baitHintSeen: map[*game.Player]bool{},
	}
	b.hunt = newBCHunt(b, api)
	api.PersistAttribute(bcRantzIngredientKey, 0)
	api.PersistAttribute(bcBugsIngredientKey, 0)
	api.PersistAttribute(bcFycieIngredientKey, 0)
	api.PersistAttribute(bcBugsToolsKey, 0)
	api.PersistAttribute(bcFycieFeathersKey, 0)
	api.PersistAttribute(bcKillsKey, 0)
	api.PersistAttribute(bcHatsClaimedKey, 0)

	b.quest = rt.registerQuest(api, QuestDef{
		Key:             "big_chompy_bird_hunting",
		Name:            "Big Chompy Bird Hunting",
		VarpID:          bcVarp,
		HasVarp:         true,
		StartedValue:    intPtr(bcStageStarted),
		CompletionValue: intPtr(bcStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillFletching, Amount: bcRewardFletching, Label: "Fletching"},
			{SkillID: game.SkillCooking, Amount: bcRewardCooking, Label: "Cooking"},
			{SkillID: game.SkillRanged, Amount: bcRewardRanged, Label: "Ranged"},
		},
		// The bow is handed over by Rantz at the hunt step,
		// not added again at completion; the completion
		// scroll still shows it as the quest's item reward.
		ScrollItemID:    intPtr(bcOgreBowID),
		RewardItemLabel: "An ogre bow",
		OtherRewards: []string{
			"Ability to hunt chompy birds",
			"Chompy bird hats from Rantz",
		},
		BuildJournal: b.journal,
		OnReward:     bcReward,
	})

	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", b.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", b.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", b.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:line", b.handleDialogueLine)
	api.OnCustomEvent("quest:stage-changed", b.handleStageChanged)
	api.OnCustomEvent("player:bootstrap-complete", b.handleBootstrap)
	noted := false
	api.OnItemOnObject(b.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(b.handleItemOnNpc, nil)
	api.OnItemAction(b.handleItemAction)
	api.OnObjectInteraction(b.handleObjectInteraction)
	// Upstream's plain onNpcInteraction: Inflate/Pluck
	// ride the any-NPC named-action form, with the
	// action read from the event.
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Inflate": func(event *plugins.NpcInteractionEvent) bool {
			b.handleNpcInteraction(event)
			return event.Handled
		},
		"Pluck": func(event *plugins.NpcInteractionEvent) bool {
			b.handleNpcInteraction(event)
			return event.Handled
		},
	})
	api.OnNpcDeath(b.handleNpcDeath)
	api.OnCanAttack(b.handleCanAttack)
	api.OnPlayerLogin(b.handleLogin)
	api.OnPlayerLogout(b.handleLogout)
	api.OnServerShutdown(b.handleShutdown)
	return b
}
