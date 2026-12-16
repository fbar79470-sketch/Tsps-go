package quests

import (
	"math/rand"
	"strconv"
	"strings"

	"tsps-go/internal/content/doors"
	"tsps-go/internal/content/ladders"
	"tsps-go/internal/definition"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Death Plateau (DeathPlateau.Quest.js, 807 lines).
// Words come from the "Death Plateau" transcript page;
// this file supplies the variant selector for Denulth,
// Eohric, Harold, Saba, Tenzing, Dunstan and the castle
// archers, the start hook, the prose-condition answers,
// the item hand-outs keyed off transcript message ids,
// and the final map + combination hand-in that completes
// the quest.
//
// Stages (varp 314): 10 started, 20 spoken to Eohric, 30
// met Harold, 40 learned his weakness, 50 given ale, 55
// IOU, 60 read combination, 65 equipment room unlocked,
// 70 Saba, 72 climbing boots, 73 met Dunstan, 75 spiked
// boots, 77 map, 78 scouted, 80 complete.
//
// shortcut: the optional Transcendent archer detour is
// not wired (upstream's own shortcut).

const (
	dpPage      = "Death Plateau"
	dpVarp      = 314
	dpStartHook = "quest:death-plateau:start"

	dpStageStarted   = 10
	dpStageEohric    = 20
	dpStageHarold    = 30
	dpStageWeakness  = 40
	dpStageAle       = 50
	dpStageIOU       = 55
	dpStageCombo     = 60
	dpStageRoom      = 65
	dpStageSaba      = 70
	dpStageClimbing  = 72
	dpStageDunstan   = 73
	dpStageBoots     = 75
	dpStageMap       = 77
	dpStageScouted   = 78
	dpStageComplete  = 80
	dpAttackXP       = 3000
	dpEohricNPC      = 4103
	dpHaroldNPC      = 4101
	dpSabaNPC        = 4093
	dpTenzingNPC     = 4094
	dpDunstanNPC     = 4105
	dpBreadItem      = 2309
	dpTroutItem      = 333
	dpIronBarItem    = 2351
	dpAleItem        = 1905
	dpBlurberryItem  = 2064
	dpPremadeItem    = 2028
	dpCombinationItm = 3102
	dpIOUItem        = 3103
	dpMapItem        = 3104
	dpClimbingItem   = 3105
	dpSpikedItem     = 3107
	dpCertificateItm = 3114
	dpCoinsItem      = 995
	dpSteelClawsItem = 3097

	dpDrunkAttr       = "death-plateau:harold-drunk"
	dpGambleBankAttr  = "death-plateau:harold-coins"
	dpGambleIOUAttr   = "death-plateau:harold-owes-iou"
	dpCertDelivAttr   = "death-plateau:certificate-delivered"
	dpCertIssuedAttr  = "death-plateau:certificate-issued"
	dpPuzzleAttr      = "death-plateau:stone-balls"
	dpMapReceivedAttr = "death-plateau:map-received"
	dpMapDelivAttr    = "death-plateau:map-delivered"
	dpComboDelivAttr  = "death-plateau:combination-delivered"

	dpEquipmentDoorObj = 3743
	dpHaroldDoorObj    = 3747
	dpHaroldKnockSound = 1735

	dpCombinationScroll = "messagescroll_handwriting"
	dpGambleInterface   = "Gambling"
	dpGambleGroupName   = "death_dice"
	dpGambleFinishVar   = "finding-the-combination-finishing-a-gamble"
	dpGambleIOUMinimum  = 60
	dpGambleMaximum     = 1000
	// Wiki quick guide: a 101-coin win immediately
	// bankrupts Harold.
	dpHaroldStartingCoins = 100
	dpClimbingBootsPrice  = 12
	dpTenzingSupplyAmount = 10

	// Hand-over lines that consume what the transcript
	// says the player gives.
	dpReadIOUStep       = "abx6jE"
	dpGiveMapStep       = "sdE5c5"
	dpGiveComboStep     = "liaDgz"
	dpGiveBlurberryStep = "VZS4Rq"
	dpGiveCertStep      = "jmuuX8"
)

var (
	dpDenulthNPCs = map[int]bool{4083: true, 8050: true}
	dpArcherNPCs  = map[int]bool{4096: true, 4097: true, 4098: true}
	dpMechanisms  = map[int]bool{3676: true, 3677: true}
	// Cache 241 ball colours; Wiki's arrangement on the
	// cache's six mechanism tiles.
	dpBallIDs      = []int{3109, 3110, 3111, 3112, 3113}
	dpBallSolution = map[string]int{
		"2894,3563": dpBallIDs[0], "2894,3562": dpBallIDs[1],
		"2895,3562": dpBallIDs[2], "2895,3563": dpBallIDs[3],
		"2895,3564": dpBallIDs[4],
	}
	dpPuzzleBounds = game.NewBoundary(2893, 2896, 3561, 3565, 0)
	// Wiki: continue east past the second goat. Quest
	// Helper marks the endpoint at 2865,3609.
	dpScoutBounds     = game.NewBoundary(2864, 2870, 3608, 3612, 0)
	dpCombinationText = []string{
		"Red is North of Blue. Yellow is South of Purple.",
		"Green is North of Purple. Blue is West of",
		"Yellow. Purple is East of Red.",
	}
	// RSProx 3252 (castle) and 3247 (inn): these stairs
	// change floors without a climb animation.
	dpStairs = map[int]struct{ from, to game.Location }{
		4626:  {from: game.Location{X: 2897, Y: 3566, Z: 0}, to: game.Location{X: 2897, Y: 3569, Z: 1}},
		4625:  {from: game.Location{X: 2897, Y: 3567, Z: 1}, to: game.Location{X: 2897, Y: 3565, Z: 0}},
		15645: {from: game.Location{X: 2914, Y: 3539, Z: 0}, to: game.Location{X: 2914, Y: 3542, Z: 1}},
		15648: {from: game.Location{X: 2914, Y: 3540, Z: 1}, to: game.Location{X: 2914, Y: 3538, Z: 0}},
	}
	dpBuyBootsSteps = map[string]bool{"FgkYXO": true, "7mwtJo": true}
	dpCompleteSteps = map[string]bool{"-0mf7N": true, "IRymYG": true}
	dpGiveAleSteps  = map[string]bool{"_ELP6x": true, "7gOtrA": true}
	dpGiveIOUSteps  = map[string]bool{
		"4p9H2-": true, "MBm6Sz": true, "mhKulF": true,
		"wAz_jn": true, "23tpMt": true, "mUS50D": true,
	}
	dpGiveMapSteps = map[string]bool{
		"yDYvE0": true, "MtULDz": true, "TgL2Wy": true,
	}
	dpGiveClimbingSteps = map[string]bool{
		"aZ5-DY": true, "FG69_B": true, "gUxInm": true,
	}
	dpGiveSpikedSteps = map[string]bool{
		"AuWfYt": true, "MKP0WU": true, "1TFYaK": true, "WryBLk": true,
	}
	dpGiveCertSteps  = map[string]bool{"KZG0PG": true, "VuuQKK": true}
	dpHaroldDoorTile = game.Location{X: 2906, Y: 3543, Z: 1}
)

// dpSender is the session surface Death Plateau sends
// through beyond p83Sender (the gamble interface).
type dpSender interface {
	p83Sender
	SendInterfaceRemoval()
	SendInterfaceDisplayState(uid int, hide bool)
	SendInterfaceAngle(uid, angleX, angleY, zoom int)
	SendInterfaceAnimation(uid, animationID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

func dpSenderOf(p *game.Player) dpSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(dpSender)
	return sender
}

type dpGamble struct {
	phase      string
	loc        game.Location
	amount     int
	bank       int
	drunk      bool
	harold     [2]int
	draw       bool
	won        bool
	outOfMoney bool
}

type deathPlateau struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	gambles map[*game.Player]*dpGamble
	// rollDie is Harold's dice (tests pin it).
	rollDie func() int
}

func (q *deathPlateau) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *deathPlateau) drunk(p *game.Player) bool {
	return p83AttrBool(p, dpDrunkAttr)
}
func (q *deathPlateau) hasBoots(p *game.Player) bool {
	return p83Held(p, dpClimbingItem, 1) || p83Held(p, dpSpikedItem, 1)
}
func (q *deathPlateau) hasMap(p *game.Player) bool {
	return p83Held(p, dpMapItem, 1)
}
func (q *deathPlateau) hasCombination(p *game.Player) bool {
	return p83Held(p, dpCombinationItm, 1)
}
func (q *deathPlateau) hasCertificate(p *game.Player) bool {
	return p83Held(p, dpCertificateItm, 1)
}
func (q *deathPlateau) mapReceived(p *game.Player) bool {
	return p83AttrBool(p, dpMapReceivedAttr) ||
		q.stage(p) >= dpStageMap || q.hasMap(p)
}
func (q *deathPlateau) readyToFinish(p *game.Player) bool {
	return q.stage(p) >= dpStageScouted &&
		(q.hasMap(p) || p83AttrBool(p, dpMapDelivAttr)) &&
		(q.hasCombination(p) || p83AttrBool(p, dpComboDelivAttr))
}

func (q *deathPlateau) giveIOU(p *game.Player) {
	itemID := dpIOUItem
	if q.stage(p) >= dpStageCombo {
		itemID = dpCombinationItm
	}
	if !p83Held(p, itemID, 1) {
		p.Inventory().Adds(itemID, 1)
	}
	if q.stage(p) < dpStageIOU {
		q.quest.SetStage(p, dpStageIOU)
	}
	if p83Held(p, itemID, 1) {
		p.SetAttribute(dpGambleIOUAttr, false)
	}
}

// ---- the gamble ----

func (q *deathPlateau) gambleGroup() int {
	group, _ := q.rt.gamevalID("interface", dpGambleGroupName)
	return group
}

func (q *deathPlateau) gambleComponent(name string) int {
	component, _ := q.rt.gamevalID("component",
		dpGambleGroupName+":death_gamble_"+name)
	return component
}

func (q *deathPlateau) gambleBank(p *game.Player) int {
	if value := p.GetAttribute(dpGambleBankAttr); value != nil {
		return attrInt(value)
	}
	return dpHaroldStartingCoins
}

func (q *deathPlateau) canGamble(p *game.Player) bool {
	stage := q.stage(p)
	return stage >= dpStageAle && stage < dpStageIOU
}

func dpAtGamble(p *game.Player, gamble *dpGamble) bool {
	return p.Location() == gamble.loc
}

func (q *deathPlateau) enterWager(p *game.Player) {
	if sender := dpSenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	gamble := &dpGamble{phase: "input", loc: p.Location()}
	q.gambles[p] = gamble
	var input *game.EnteredAmountAction
	input = &game.EnteredAmountAction{
		AcceptsZero: true, AcceptsNegative: true,
		Execute: func(amount int) {
			if q.gambles[p] != gamble || gamble.phase != "input" ||
				p.GetEnteredAmountAction() != input ||
				!q.canGamble(p) || !dpAtGamble(p, gamble) {
				return
			}
			if amount < 0 {
				amount = 0
			}
			gamble.amount = amount
			gamble.phase = "offer"
			variant := "finding-the-combination-talking-to-harold-after-learning-his-weakness"
			if q.drunk(p) {
				variant = "finding-the-combination-talking-to-harold-after-giving-him-a-blurberry-special"
			}
			// Resume the canonical validation and
			// pre-roll lines after the amount prompt.
			q.rt.startTranscriptSelect(p, dpHaroldNPC, dpPage, variant, nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					for _, step := range steps {
						if step.Type != "choice" {
							continue
						}
						for _, option := range step.Options {
							if option.Text != "Would you like to gamble?" {
								continue
							}
							for i, branch := range option.Steps {
								if branch.Type == "input" {
									return option.Steps[i+1:]
								}
							}
							return option.Steps
						}
					}
					return nil
				})
		},
	}
	p.SetEnteredAmountAction(input)
	if sender := dpSenderOf(p); sender != nil {
		// sendEnterAmountPrompt: client script 108.
		sender.SendClientScript(108, game.ClientScriptString("Enter amount:"))
	}
}

func (q *deathPlateau) openGamble(p *game.Player) {
	gamble := q.gambles[p]
	if gamble == nil || gamble.phase != "offer" ||
		!q.canGamble(p) || !dpAtGamble(p, gamble) {
		return
	}
	amount := gamble.amount
	if amount < 1 || amount > dpGambleMaximum ||
		!p83Held(p, dpCoinsItem, amount) {
		return
	}
	sender := dpSenderOf(p)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	gamble.phase = "roll"
	gamble.bank = q.gambleBank(p)
	gamble.drunk = q.drunk(p)
	gamble.harold = [2]int{q.rollDie(), q.rollDie()}
	// Harold's warning: leaving after his first roll
	// forfeits the stake.
	p.Inventory().DeleteNumber(dpCoinsItem, amount)
	p.SetAttribute(dpGambleBankAttr, gamble.bank+amount)
	if sender == nil {
		return
	}
	sender.SendInterface(q.gambleGroup())
	sender.SendString(p.GetDisplayName(), q.gambleComponent("playername"))
	sender.SendString(strconv.Itoa(amount), q.gambleComponent("player_stake"))
	sender.SendString(strconv.Itoa(amount), q.gambleComponent("harold_stake"))
	for _, side := range []string{"harold", "player"} {
		for pile := 1; pile <= 10; pile++ {
			sender.SendInterfaceDisplayState(
				q.gambleComponent(side+"_gold"+strconv.Itoa(pile)), pile != 1)
		}
		sender.SendItemOnInterfaces(
			q.gambleComponent(side+"_gold1"), dpCoinsItem, amount)
		sender.SendInterfaceAngle(
			q.gambleComponent(side+"_gold1"), 149, 1698, 445)
	}
	sender.SendInterfaceDisplayState(q.gambleComponent("result"), true)
	sender.SendInterfaceDisplayState(q.gambleComponent("continue"), true)
	sender.SendInterfaceDisplayState(q.gambleComponent("roll"), false)
	for die := 1; die <= 2; die++ {
		seq, _ := q.rt.gamevalID("seq",
			"dice_roll_"+strconv.Itoa(gamble.harold[die-1]))
		sender.SendInterfaceAnimation(
			q.gambleComponent("harold_dice"+strconv.Itoa(die)), seq)
		idle, _ := q.rt.gamevalID("seq", "dice_idle")
		sender.SendInterfaceAnimation(
			q.gambleComponent("player_dice"+strconv.Itoa(die)), idle)
	}
}

func (q *deathPlateau) gambleClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ButtonID>>16 != q.gambleGroup() {
		return
	}
	roll := event.ButtonID == q.gambleComponent("roll_button")
	next := event.ButtonID == q.gambleComponent("continue_button")
	if !roll && !next {
		return
	}
	event.Handled = true
	gamble := q.gambles[p]
	if gamble == nil || p.GetInterfaceId() != q.gambleGroup() ||
		!q.canGamble(p) || !dpAtGamble(p, gamble) {
		return
	}
	sender := dpSenderOf(p)
	switch {
	case roll && gamble.phase == "roll":
		gamble.phase = "result"
		dice := [2]int{q.rollDie(), q.rollDie()}
		total := dice[0] + dice[1]
		opponent := gamble.harold[0] + gamble.harold[1]
		// shortcut: no OSRS tie capture is available;
		// refund equal totals until verified (upstream).
		gamble.draw = !gamble.drunk && total == opponent
		gamble.won = gamble.drunk || total > opponent
		gamble.outOfMoney = gamble.won && gamble.amount > gamble.bank &&
			gamble.amount >= dpGambleIOUMinimum
		if gamble.won || gamble.draw {
			winnings := 0
			if gamble.won {
				winnings = gamble.amount
				if winnings > gamble.bank {
					winnings = gamble.bank
				}
			}
			giveReward(p, dpCoinsItem, gamble.amount+winnings)
			p.SetAttribute(dpGambleBankAttr, gamble.bank-winnings)
		}
		if gamble.outOfMoney {
			p.SetAttribute(dpGambleIOUAttr, true)
		}
		if sender == nil {
			return
		}
		for die := 1; die <= 2; die++ {
			seq, _ := q.rt.gamevalID("seq",
				"dice_roll_"+strconv.Itoa(dice[die-1]))
			sender.SendInterfaceAnimation(
				q.gambleComponent("player_dice"+strconv.Itoa(die)), seq)
		}
		result := "You lose!"
		if gamble.draw {
			result = "It's a draw!"
		} else if gamble.won {
			result = "You win!"
		}
		sender.SendString(result, q.gambleComponent("result"))
		sender.SendInterfaceDisplayState(q.gambleComponent("result"), false)
		sender.SendInterfaceDisplayState(q.gambleComponent("roll"), true)
		sender.SendInterfaceDisplayState(q.gambleComponent("continue"), false)
	case next && gamble.phase == "result":
		gamble.phase = "outro"
		if sender != nil {
			sender.SendInterfaceRemoval()
		}
		if !gamble.draw {
			q.rt.startTranscript(p, dpHaroldNPC, dpPage,
				dpGambleFinishVar, nil)
		}
	}
}

func (q *deathPlateau) closeGamble(payload any) {
	var player *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		player, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			player, interfaceID = event.Player, event.InterfaceID
		}
	}
	if player == nil || interfaceID != q.gambleGroup() {
		return
	}
	if gamble := q.gambles[player]; gamble == nil || gamble.phase != "outro" {
		delete(q.gambles, player)
	}
}

func (q *deathPlateau) forgetGamble(p *game.Player) {
	delete(q.gambles, p)
}

// ---- journal / variants / conditions ----

func (q *deathPlateau) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dpStageComplete:
		return []string{
			"<str>I found a secret route to Death Plateau.</str>",
			"<str>The Burthorpe Imperial Guard can use the route.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dpStageScouted:
		return []string{
			"I checked the secret path. It is safe for the Imperial Guard.",
			"I should report back to <col=800000>Denulth</col>.",
		}
	case q.mapReceived(p):
		return []string{"I should follow the secret path north and east from Tenzing's hut before returning to Denulth."}
	case stage >= dpStageBoots:
		return []string{"I should bring the spiked boots, ten bread and ten trout to Tenzing."}
	case stage >= dpStageSaba:
		return []string{
			"Tenzing showed me the secret route.",
			"I need <col=800000>Dunstan</col> to add spikes to the climbing boots.",
		}
	case stage >= dpStageRoom:
		return []string{
			"I unlocked the equipment room.",
			"I should ask <col=800000>Saba</col> about another route.",
		}
	case stage >= dpStageCombo:
		return []string{"I should use the combination to arrange the stone balls in Burthorpe Castle."}
	case stage >= dpStageIOU:
		return []string{"I should read Harold's IOU."}
	case stage >= dpStageAle:
		return []string{"I can gamble with Harold, or offer him a Blurberry special."}
	case stage >= dpStageWeakness:
		return []string{"I should buy <col=800000>Harold</col> an Asgarnian ale."}
	case stage >= dpStageHarold:
		return []string{"Harold won't talk. I should ask <col=800000>Eohric</col> for help."}
	case stage >= dpStageEohric:
		return []string{
			"Harold may know how the trolls reach the plateau.",
			"He drinks in the <col=800000>Toad and Chicken</col> in Burthorpe.",
		}
	case stage >= dpStageStarted:
		return []string{
			"<col=800000>Denulth</col> needs a secret route to Death Plateau.",
			"I should speak to <col=800000>Eohric</col> in Burthorpe Castle.",
		}
	default:
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Denulth</col> in the Burthorpe training camp.",
		}
	}
}

// trollStrongholdActive: Denulth, Tenzing and Dunstan
// also front Troll Stronghold once Death Plateau is
// done.
func (q *deathPlateau) trollStrongholdActive(p *game.Player) bool {
	troll := q.rt.byKey["troll_stronghold"]
	return troll != nil && troll.IsStarted(p) && !troll.IsComplete(p)
}

func dpSharedWithTroll(npcID int) bool {
	return dpDenulthNPCs[npcID] || npcID == dpTenzingNPC ||
		npcID == dpDunstanNPC
}

// selectVariant: which transcript variant each speaker
// plays, by quest stage.
func (q *deathPlateau) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := plugins.DialogueVariant
	if ctx.NpcID == dpTenzingNPC && q.quest.IsComplete(p) &&
		!q.trollStrongholdActive(p) {
		return plugins.DialogueVariantOnPage("Tenzing", "after-death-plateau")
	}
	if dpSharedWithTroll(ctx.NpcID) &&
		(q.quest.IsComplete(p) || q.trollStrongholdActive(p)) {
		return nil
	}
	switch {
	case dpDenulthNPCs[ctx.NpcID]:
		switch {
		case stage == 0:
			return variant("getting-started-talking-to-denulth")
		case stage < dpStageRoom:
			return variant("getting-started-talking-to-denulth-again")
		case stage >= dpStageScouted:
			return variant("finishing-up-talking-to-denulth-after-opening-the-equipment-room-and-exploring-the-path")
		case stage >= dpStageDunstan && stage < dpStageBoots &&
			!q.hasCertificate(p) && !p83AttrBool(p, dpCertDelivAttr):
			if p83AttrBool(p, dpCertIssuedAttr) {
				return variant("new-route-up-death-plateau-talking-to-denulth-after-losing-the-certificate")
			}
			return variant("new-route-up-death-plateau-talking-to-denulth-after-talking-to-dunstan")
		default:
			return variant("new-route-up-death-plateau-talking-to-denulth-after-opening-the-equipment-room")
		}
	case ctx.NpcID == dpEohricNPC:
		if stage == dpStageStarted {
			q.quest.SetStage(p, dpStageEohric)
		}
		switch {
		case stage >= dpStageRoom:
			return variant("finding-the-combination-talking-to-eohric-after-opening-the-equipment-room")
		case stage >= dpStageWeakness:
			return variant("finding-the-combination-talking-to-eohric-again-after-learning-harold-s-weakness")
		case stage >= dpStageHarold:
			q.quest.SetStage(p, dpStageWeakness)
			return variant("finding-the-combination-talking-to-eohric-after-talking-to-harold")
		case stage >= dpStageEohric:
			return variant("finding-the-combination-talking-to-eohric-talking-to-eohric-again")
		default:
			return variant("finding-the-combination-talking-to-eohric")
		}
	case ctx.NpcID == dpHaroldNPC:
		if stage >= dpStageAle && stage < dpStageCombo &&
			!p83Held(p, dpIOUItem, 1) && !q.hasCombination(p) &&
			p83AttrBool(p, dpGambleIOUAttr) {
			q.gambles[p] = &dpGamble{
				phase: "outro", won: true, outOfMoney: true,
				drunk: q.drunk(p), loc: p.Location(),
			}
			return variant(dpGambleFinishVar)
		}
		switch {
		case stage >= dpStageIOU:
			if !q.hasCombination(p) && !p83Held(p, dpIOUItem, 1) {
				return variant("finding-the-combination-talking-to-harold-after-losing-the-iou")
			}
			if q.drunk(p) {
				return variant("finding-the-combination-talking-to-harold-while-still-holding-the-iou-if-harold-is-drunk")
			}
			return variant("finding-the-combination-talking-to-harold-while-still-holding-the-iou-if-harold-is-not-drunk")
		case q.drunk(p):
			return variant("finding-the-combination-talking-to-harold-after-giving-him-a-blurberry-special")
		case stage >= dpStageAle:
			return variant("finding-the-combination-talking-to-harold-after-giving-him-an-asgarnian-ale")
		case stage >= dpStageWeakness:
			return variant("finding-the-combination-talking-to-harold-after-learning-his-weakness")
		case stage >= dpStageHarold:
			return variant("finding-the-combination-talking-to-harold-again")
		default:
			if stage >= dpStageEohric {
				q.quest.SetStage(p, dpStageHarold)
			}
			return variant("finding-the-combination-talking-to-harold")
		}
	case ctx.NpcID == dpSabaNPC:
		if stage == dpStageRoom {
			q.quest.SetStage(p, dpStageSaba)
		}
		switch {
		case stage >= dpStageSaba:
			return variant("new-route-up-death-plateau-talking-to-saba-after-getting-the-map")
		case stage >= dpStageRoom:
			return variant("new-route-up-death-plateau-talking-to-saba")
		default:
			return variant("new-route-up-death-plateau-talking-to-saba-before-visiting-tenzing")
		}
	case ctx.NpcID == dpTenzingNPC:
		switch {
		case q.mapReceived(p) && !q.hasMap(p):
			return variant("new-route-up-death-plateau-talking-to-tenzing-after-losing-the-map")
		case stage >= dpStageScouted:
			return variant("finishing-up-talking-to-tenzing-after-scouting-the-path")
		case q.hasMap(p):
			return variant("new-route-up-death-plateau-talking-to-tenzing-while-holding-the-map")
		case stage >= dpStageSaba:
			if !q.hasBoots(p) {
				if stage >= dpStageClimbing {
					return variant("new-route-up-death-plateau-talking-to-tenzing-without-climbing-or-spiked-boots")
				}
				return variant("new-route-up-death-plateau-talking-to-tenzing")
			}
			return variant("new-route-up-death-plateau-talking-to-tenzing-while-holding-climbing-or-spiked-boots")
		default:
			return variant("new-route-up-death-plateau-talking-to-tenzing-before-fixing-the-boots")
		}
	case ctx.NpcID == dpDunstanNPC:
		switch {
		case stage >= dpStageBoots:
			if p83Held(p, dpSpikedItem, 1) {
				return variant("new-route-up-death-plateau-talking-to-dunstan-after-getting-the-spiked-boots")
			}
			return variant("new-route-up-death-plateau-talking-to-dunstan-before-getting-the-spiked-boots")
		case stage >= dpStageDunstan:
			if p83AttrBool(p, dpCertDelivAttr) {
				return variant("new-route-up-death-plateau-talking-to-dunstan-before-getting-the-spiked-boots")
			}
			if q.hasCertificate(p) {
				return variant("new-route-up-death-plateau-talking-to-dunstan-while-holding-the-certificate")
			}
			return variant("new-route-up-death-plateau-talking-to-dunstan-again")
		default:
			if stage >= dpStageClimbing {
				q.quest.SetStage(p, dpStageDunstan)
			}
			return variant("new-route-up-death-plateau-talking-to-dunstan")
		}
	case dpArcherNPCs[ctx.NpcID]:
		return variant("finding-the-combination-talking-to-archer-upstairs-in-the-equipment-room")
	}
	return nil
}

// answerCondition answers the page's prose conditions.
func (q *deathPlateau) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	if event.NpcID == dpTenzingNPC && q.quest.IsComplete(p) {
		if strings.Contains(value, "does not have enough coins") ||
			strings.Contains(value, "does not have enough money") {
			return answer(!p83Held(p, dpCoinsItem, dpClimbingBootsPrice))
		}
		if strings.Contains(value, "has enough coins") ||
			strings.Contains(value, "has 12 gp") {
			return answer(p83Held(p, dpCoinsItem, dpClimbingBootsPrice))
		}
	}
	// Same shared speakers as selectVariant: once Troll
	// Stronghold owns them, its conditions are not ours.
	if dpSharedWithTroll(event.NpcID) &&
		(q.quest.IsComplete(p) || q.trollStrongholdActive(p)) {
		return nil
	}
	gamble := q.gambles[p]
	if event.NpcID == dpHaroldNPC {
		switch {
		case value == "if harold is not drunk and harold wins:":
			return answer(gamble != nil && !gamble.drunk && !gamble.won)
		case value == "if harold is not drunk and the player wins:":
			return answer(gamble != nil && !gamble.drunk && gamble.won)
		case value == "if harold still has money:":
			return answer(gamble != nil && !gamble.outOfMoney)
		case value == "if harold is out of money:":
			return answer(gamble != nil && gamble.outOfMoney)
		case strings.Contains(value, "if the player enters 0"):
			return answer(gamble != nil && gamble.amount == 0)
		case strings.Contains(value, "if the player enters more than they are holding"):
			return answer(gamble != nil &&
				gamble.amount > p.Inventory().GetAmount(dpCoinsItem))
		case strings.Contains(value, "if the player enters more than 1000"):
			return answer(gamble != nil && gamble.amount > dpGambleMaximum)
		}
	}
	has := func(itemID, amount int) bool { return p83Held(p, itemID, amount) }
	switch {
	case value == "if harold is drunk:":
		return answer(q.drunk(p))
	case value == "if harold is not drunk:":
		return answer(!q.drunk(p))
	case strings.Contains(value, "does not have an asgarnian ale"):
		return answer(!has(dpAleItem, 1))
	case strings.Contains(value, "has an asgarnian ale"):
		return answer(has(dpAleItem, 1))
	case strings.Contains(value, "does not have a blurberry special"):
		return answer(!has(dpBlurberryItem, 1) && !has(dpPremadeItem, 1))
	case strings.Contains(value, "has not yet read the iou"):
		return answer(q.stage(p) < dpStageCombo)
	case strings.Contains(value, "has read the iou"):
		return answer(q.stage(p) >= dpStageCombo)
	case strings.Contains(value, "has the boots and an iron bar"):
		return answer(q.hasBoots(p) && has(dpIronBarItem, 1))
	case strings.Contains(value, "neither climbing boots nor iron bar"):
		return answer(!q.hasBoots(p) && !has(dpIronBarItem, 1))
	case strings.Contains(value, "does not have the climbing boots"):
		return answer(!q.hasBoots(p))
	case strings.Contains(value, "does not have an iron bar"):
		return answer(!has(dpIronBarItem, 1))
	case strings.Contains(value, "missing spiked boots, bread, and trout"):
		return answer(!has(dpSpikedItem, 1) &&
			!has(dpBreadItem, dpTenzingSupplyAmount) &&
			!has(dpTroutItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "missing spiked boots and bread"):
		return answer(!has(dpSpikedItem, 1) &&
			!has(dpBreadItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "missing spiked boots and trout"):
		return answer(!has(dpSpikedItem, 1) &&
			!has(dpTroutItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "missing bread and trout"):
		return answer(!has(dpBreadItem, dpTenzingSupplyAmount) &&
			!has(dpTroutItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "missing spiked boots"):
		return answer(!has(dpSpikedItem, 1))
	case strings.Contains(value, "missing bread"):
		return answer(!has(dpBreadItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "missing trout"):
		return answer(!has(dpTroutItem, dpTenzingSupplyAmount))
	case strings.Contains(value, "doesn't have the map"):
		return answer(!q.hasMap(p) && !p83AttrBool(p, dpMapDelivAttr))
	case strings.Contains(value, "has the map"):
		return answer(q.hasMap(p) || p83AttrBool(p, dpMapDelivAttr))
	case strings.Contains(value, "doesn't have the combination"):
		return answer(!q.hasCombination(p) && !p83AttrBool(p, dpComboDelivAttr))
	case strings.Contains(value, "has the combination"):
		return answer(q.hasCombination(p) || p83AttrBool(p, dpComboDelivAttr))
	case strings.HasPrefix(value, "if the player has not turned in all the items"):
		return answer(!q.readyToFinish(p))
	case strings.HasPrefix(value, "if the player has turned in all the items"):
		return answer(q.readyToFinish(p))
	}
	return nil
}

func (q *deathPlateau) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !dpDenulthNPCs[event.NPCID] || event.Hook != dpStartHook {
		return
	}
	if q.stage(event.Player) < dpStageStarted {
		q.quest.SetStage(event.Player, dpStageStarted)
	}
}

// handleAction: transcript message hand-outs and the
// final hand-in.
func (q *deathPlateau) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == dpHaroldNPC && event.Step.Type == "input" {
		event.Handled, event.End = true, true
		if q.canGamble(p) {
			q.enterWager(p)
		}
		return
	}
	if event.NPCID == dpHaroldNPC && event.Action == "open_interface" &&
		event.Target == dpGambleInterface {
		event.Handled, event.End = true, true
		q.openGamble(p)
		return
	}
	if dpDenulthNPCs[event.NPCID] && dpCompleteSteps[event.StepID] {
		if q.readyToFinish(p) {
			p.Inventory().DeleteNumber(dpMapItem, 1)
			p.Inventory().DeleteNumber(dpCombinationItm, 1)
			p.Inventory().DeleteNumber(dpIOUItem, 1)
			q.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	// Only message events consume and hand out items.
	if event.Kind != "message" {
		return
	}
	switch {
	case event.NPCID == dpHaroldNPC && event.StepID == dpReadIOUStep &&
		p83Held(p, dpIOUItem, 1):
		p.Inventory().DeleteNumber(dpIOUItem, 1)
		if !q.hasCombination(p) {
			p.Inventory().Adds(dpCombinationItm, 1)
		}
		if q.stage(p) < dpStageCombo {
			q.quest.SetStage(p, dpStageCombo)
		}
	case event.StepID == dpGiveMapStep && dpDenulthNPCs[event.NPCID] &&
		q.stage(p) >= dpStageScouted && q.hasMap(p):
		p.Inventory().DeleteNumber(dpMapItem, 1)
		p.SetAttribute(dpMapDelivAttr, true)
	case event.StepID == dpGiveComboStep && dpDenulthNPCs[event.NPCID] &&
		q.stage(p) >= dpStageScouted && q.hasCombination(p):
		p.Inventory().DeleteNumber(dpCombinationItm, 1)
		p.SetAttribute(dpComboDelivAttr, true)
	case event.NPCID == dpTenzingNPC && dpBuyBootsSteps[event.StepID]:
		inventory := p.Inventory()
		coins := inventory.GetAmount(dpCoinsItem)
		if !q.quest.IsComplete(p) || coins < dpClimbingBootsPrice {
			event.Handled, event.End = true, true
			return
		}
		if inventory.IsFull() && coins > dpClimbingBootsPrice {
			inventory.Full()
			event.Handled, event.End = true, true
			return
		}
		inventory.DeleteNumber(dpCoinsItem, dpClimbingBootsPrice)
		inventory.Adds(dpClimbingItem, 1)
	case dpGiveAleSteps[event.StepID]:
		p.Inventory().DeleteNumber(dpAleItem, 1)
		if q.stage(p) < dpStageAle {
			q.quest.SetStage(p, dpStageAle)
		}
	case event.StepID == dpGiveBlurberryStep:
		itemID := dpPremadeItem
		if p83Held(p, dpBlurberryItem, 1) {
			itemID = dpBlurberryItem
		}
		p.Inventory().DeleteNumber(itemID, 1)
		p.SetAttribute(dpDrunkAttr, true)
	case event.StepID == dpGiveCertStep:
		p.Inventory().DeleteNumber(dpCertificateItm, 1)
		p.SetAttribute(dpCertDelivAttr, true)
	case dpGiveIOUSteps[event.StepID]:
		q.giveIOU(p)
	case dpGiveClimbingSteps[event.StepID]:
		if !q.hasBoots(p) {
			p.Inventory().Adds(dpClimbingItem, 1)
		}
		if q.stage(p) < dpStageClimbing {
			q.quest.SetStage(p, dpStageClimbing)
		}
	case event.NPCID == dpTenzingNPC && dpGiveMapSteps[event.StepID]:
		if !q.mapReceived(p) {
			if !p83Held(p, dpSpikedItem, 1) ||
				!p83Held(p, dpBreadItem, dpTenzingSupplyAmount) ||
				!p83Held(p, dpTroutItem, dpTenzingSupplyAmount) {
				event.Handled, event.End = true, true
				return
			}
			// Exchange together so closing the dialogue
			// cannot strand the quest without boots.
			p.Inventory().DeleteNumber(dpSpikedItem, 1)
			p.Inventory().DeleteNumber(dpBreadItem, dpTenzingSupplyAmount)
			p.Inventory().DeleteNumber(dpTroutItem, dpTenzingSupplyAmount)
		}
		p.SetAttribute(dpMapReceivedAttr, true)
		if !q.hasMap(p) {
			p.Inventory().Adds(dpMapItem, 1)
		}
		if q.stage(p) < dpStageMap {
			q.quest.SetStage(p, dpStageMap)
		}
	case event.NPCID == dpDunstanNPC && dpGiveSpikedSteps[event.StepID]:
		if !p83Held(p, dpSpikedItem, 1) {
			if !p83Held(p, dpClimbingItem, 1) ||
				!p83Held(p, dpIronBarItem, 1) {
				event.Handled, event.End = true, true
				return
			}
			p.Inventory().DeleteNumber(dpIronBarItem, 1)
			// In place (setId keeps the boots' meta:
			// preset climbing boots make preset spiked
			// boots).
			slot := p.Inventory().GetSlotForItemID(dpClimbingItem)
			if slot >= 0 {
				converted := p.Inventory().ForSlot(slot)
				converted.SetID(dpSpikedItem)
				p.Inventory().SetItem(slot, converted)
			} else {
				p.Inventory().DeleteNumber(dpClimbingItem, 1)
				p.Inventory().Adds(dpSpikedItem, 1)
			}
			p.Inventory().RefreshItems()
		}
		if q.stage(p) < dpStageBoots {
			q.quest.SetStage(p, dpStageBoots)
		}
	case dpGiveCertSteps[event.StepID]:
		if !q.hasCertificate(p) && !p83AttrBool(p, dpCertDelivAttr) {
			p.Inventory().Adds(dpCertificateItm, 1)
			if q.hasCertificate(p) {
				p.SetAttribute(dpCertIssuedAttr, true)
			} else {
				event.Handled = true
			}
		}
	}
}

// ---- item actions / drink ----

func (q *deathPlateau) readIOU(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != dpIOUItem || !p83Held(event.Player, dpIOUItem, 1) {
		return false
	}
	return q.rt.startTranscript(event.Player, dpHaroldNPC, dpPage,
		"finding-the-combination-reading-the-iou", nil)
}

func (q *deathPlateau) readCombination(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != dpCombinationItm ||
		!q.hasCombination(event.Player) {
		return false
	}
	sender := dpSenderOf(event.Player)
	if sender == nil {
		return true
	}
	group, _ := q.rt.gamevalID("interface", dpCombinationScroll)
	sender.SendInterface(group)
	// The handwritten note centers its three lines in
	// the middle of the parchment.
	for index, line := range dpCombinationText {
		component, _ := q.rt.gamevalID("component",
			dpCombinationScroll+":messagescroll"+strconv.Itoa(index+5)+"_hw")
		sender.SendString(line, component)
	}
	return true
}

func (q *deathPlateau) useDrinkOnHarold(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled ||
		event.NpcID != dpHaroldNPC {
		return
	}
	if event.ItemID != dpAleItem && event.ItemID != dpBlurberryItem &&
		event.ItemID != dpPremadeItem {
		return
	}
	p := event.Player
	stage := q.stage(p)
	if stage < dpStageWeakness || stage >= dpStageIOU ||
		!p83Held(p, event.ItemID, 1) {
		return
	}
	if event.ItemID == dpAleItem && stage >= dpStageAle {
		return
	}
	if event.ItemID != dpAleItem && stage < dpStageAle {
		return
	}
	variant := "finding-the-combination-talking-to-harold-after-learning-his-weakness"
	if event.ItemID == dpAleItem {
		event.Handled = q.rt.startTranscript(p, dpHaroldNPC, dpPage, variant, nil)
		return
	}
	event.Handled = q.rt.startTranscriptSelect(p, dpHaroldNPC, dpPage,
		variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var out []definition.DialogueStep
			for _, step := range steps {
				if step.Type != "choice" {
					continue
				}
				for _, option := range step.Options {
					if option.Text == "Can I buy you a drink?" {
						out = append(out, option.Steps...)
					}
				}
			}
			return out
		})
}

// ---- stone-ball puzzle ----

func dpMechanismKey(loc game.Location) (string, bool) {
	if loc.X < 2894 || loc.X > 2895 || loc.Y < 3562 || loc.Y > 3564 ||
		!dpPuzzleBounds.Inside(loc) {
		return "", false
	}
	return strconv.Itoa(loc.X) + "," + strconv.Itoa(loc.Y), true
}

// dpBalls reads the placed-balls attribute (a
// tile -> ball-id map; JSON round-trips numbers as
// float64).
func (q *deathPlateau) dpBalls(p *game.Player) map[string]int {
	balls := make(map[string]int)
	switch value := p.GetAttribute(dpPuzzleAttr).(type) {
	case map[string]int:
		for key, id := range value {
			balls[key] = id
		}
	case map[string]any:
		for key, id := range value {
			balls[key] = attrInt(id)
		}
	}
	return balls
}

func (q *deathPlateau) setBalls(p *game.Player, balls map[string]int) {
	stored := make(map[string]any, len(balls))
	for key, id := range balls {
		stored[key] = id
	}
	p.SetAttribute(dpPuzzleAttr, stored)
}

func (q *deathPlateau) syncPuzzle(p *game.Player) {
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	for key, itemID := range q.dpBalls(p) {
		parts := strings.Split(key, ",")
		if len(parts) != 2 {
			continue
		}
		x, _ := strconv.Atoi(parts[0])
		y, _ := strconv.Atoi(parts[1])
		tile := game.Location{X: x, Y: y, Z: 0}
		if manager.GetGroundItem(p.Username, itemID, tile) == nil {
			// registerNonGlobals: seen by the owner
			// only, never goes global.
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, p.Username, tile,
				itemID, 1, nil, false, -1, false, nil))
		}
	}
}

func (q *deathPlateau) placeBall(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Handled ||
		!dpMechanisms[event.ObjectID] ||
		!containsInt(dpBallIDs, event.ItemID) {
		return false
	}
	key, ok := dpMechanismKey(event.Location)
	if !ok || !p83Held(event.Player, event.ItemID, 1) {
		return false
	}
	event.Handled = true
	p := event.Player
	balls := q.dpBalls(p)
	previous := balls[key]
	manager := q.api.GetItemOnGroundManager()
	tile := game.Location{X: event.Location.X, Y: event.Location.Y, Z: 0}
	if previous != 0 && manager != nil {
		if ground := manager.GetGroundItem(p.Username, previous, tile); ground != nil {
			manager.Deregister(ground)
		}
	}
	p.Inventory().DeleteNumber(event.ItemID, 1)
	if previous != 0 {
		p.Inventory().Adds(previous, 1)
	}
	balls[key] = event.ItemID
	q.setBalls(p, balls)
	q.syncPuzzle(p)
	if q.stage(p) == dpStageCombo && len(balls) == len(dpBallSolution) {
		solved := true
		for position, id := range dpBallSolution {
			if balls[position] != id {
				solved = false
			}
		}
		if solved {
			q.quest.SetStage(p, dpStageRoom)
			p.SendMessage("The equipment room door has unlocked.")
		}
	}
	return true
}

func (q *deathPlateau) takePlacedBall(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.Handled ||
		event.GroundItem == nil {
		return
	}
	key, ok := dpMechanismKey(event.Location)
	balls := q.dpBalls(event.Player)
	if !ok || balls[key] != event.GroundItemID ||
		event.GroundItem.Owner != event.Player.Username {
		return
	}
	event.Handled = true
	inventory := event.Player.Inventory()
	if inventory.IsFull() {
		inventory.Full()
		return
	}
	delete(balls, key)
	q.setBalls(event.Player, balls)
	inventory.Adds(event.GroundItemID, 1)
	if manager := q.api.GetItemOnGroundManager(); manager != nil {
		manager.Deregister(event.GroundItem)
	}
}

// ---- areas / doors / stairs ----

func (q *deathPlateau) scoutPath(p *game.Player) {
	stage := q.stage(p)
	if stage < dpStageBoots || stage >= dpStageScouted ||
		!q.hasMap(p) || !dpScoutBounds.Inside(p.Location()) {
		return
	}
	q.quest.SetStage(p, dpStageScouted)
	q.rt.startTranscript(p, dpTenzingNPC, dpPage,
		"new-route-up-death-plateau-walking-far-enough-up-the-death-plateau-trail",
		nil)
}

func (q *deathPlateau) guardFinalReport(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	stage := q.stage(p)
	if q.quest.IsComplete(p) || stage < dpStageBoots ||
		stage >= dpStageScouted || !q.mapReceived(p) {
		return false
	}
	p.SendMessage("I should follow Tenzing's secret path north and east and check it is safe before reporting to Denulth.")
	return true
}

func (q *deathPlateau) guardQuestDoors(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	if request.ObjectID == dpEquipmentDoorObj && q.stage(p) < dpStageRoom {
		p.SendMessage("The equipment room door is locked. I should read the combination and arrange the stone balls.")
		request.Handled = true
		return
	}
	if request.ObjectID != dpHaroldDoorObj {
		return
	}
	if q.stage(p) < dpStageEohric {
		// Transcript:Death_Plateau "Trying to enter
		// Harold's room before talking to Eohric": the
		// player's line.
		p.GetDialogueManager().StartDialogues(
			game.NewDialogueChainBuilder().
				Add(game.NewPlayerDialogue(0,
					"I'd better not go into someone's bedroom without a reason!")).
				Add(game.NewEndDialogue(1)))
		request.Handled = true
		return
	}
	// Leaving the room is no knock: the door's
	// pass-through opens it.
	if p.Location().Y < dpHaroldDoorTile.Y {
		return
	}
	// "Entering Harold's room": the knock box (with
	// synth 1735), "Harold: Come in!", then in.
	request.Handled = true
	object := request.Object
	p83Sound(p, dpHaroldKnockSound, 0)
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, "You knock on the door.")).
			Add(game.NewNpcDialogue(1, dpHaroldNPC, "Come in!")).
			Add(game.NewActionDialogue(2, game.DialogueActionFunc(func() {
				q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
					Player: p, Object: object,
				})
			}))))
}

func (q *deathPlateau) walkQuestStairs(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	stairs, ok := dpStairs[request.ObjectID]
	if !ok || request.Object == nil ||
		request.Object.Location() != stairs.from {
		return
	}
	request.Handled = true
	direction := "ladders:climbDown"
	if stairs.to.Z > stairs.from.Z {
		direction = "ladders:climbUp"
	}
	destination := stairs.to
	animate := false
	q.api.EmitCustomEvent(direction, &ladders.ClimbEvent{
		Player: request.Player, Object: request.Object,
		Destination: &destination, Animate: &animate,
	})
}

func registerDeathPlateau(rt *runtime, api *plugins.Api) *deathPlateau {
	q := &deathPlateau{
		rt: rt, api: api,
		gambles: make(map[*game.Player]*dpGamble),
		rollDie: func() int { return rand.Intn(6) + 1 },
	}
	rt.deathPlateau = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "death_plateau",
		Name:            "Death Plateau",
		VarpID:          dpVarp,
		HasVarp:         true,
		StartedValue:    intPtr(dpStageStarted),
		CompletionValue: intPtr(dpStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: dpAttackXP, Label: "Attack"},
		},
		RewardItemID:    intPtr(dpSteelClawsItem),
		RewardItemLabel: "Steel claws",
		OtherRewards:    []string{"The ability to make climbing boots and steel claws"},
		BuildJournal:    q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillAttack, dpAttackXP)
			}
		},
	})
	// Climbing boots (and their ornament copy) equip
	// only after Death Plateau (quest-equipment.json
	// row, transcribed with the quest).
	equipmentRequirements[dpClimbingItem] = equipmentRequirement{
		questKey: "death_plateau", questName: "Death Plateau",
	}
	equipmentRequirements[23413] = equipmentRequirement{
		questKey: "death_plateau", questName: "Death Plateau",
	}
	api.PersistAttribute(dpDrunkAttr, false)
	api.PersistAttribute(dpGambleBankAttr, dpHaroldStartingCoins)
	api.PersistAttribute(dpGambleIOUAttr, false)
	api.PersistAttribute(dpCertDelivAttr, false)
	api.PersistAttribute(dpCertIssuedAttr, false)
	api.PersistAttribute(dpPuzzleAttr)
	api.PersistAttribute(dpMapReceivedAttr, false)
	api.PersistAttribute(dpMapDelivAttr, false)
	api.PersistAttribute(dpComboDelivAttr, false)

	puzzleArea := game.NewArea("Death Plateau stone mechanism",
		[]game.Boundary{dpPuzzleBounds})
	puzzleArea.ProcessHook = func(actor game.AreaActor) {
		if player := actor.AsPlayer(); player != nil {
			q.syncPuzzle(player)
		}
	}
	api.RegisterArea(puzzleArea)
	scoutArea := game.NewArea("Death Plateau secret path",
		[]game.Boundary{dpScoutBounds})
	scoutArea.PostEnterHook = func(actor game.AreaActor) {
		if player := actor.AsPlayer(); player != nil {
			q.scoutPath(player)
		}
	}
	scoutArea.ProcessHook = scoutArea.PostEnterHook
	api.RegisterArea(scoutArea)

	noted := false
	api.OnItemActionNamed("Iou",
		map[string]plugins.ItemActionHandler{"Read": q.readIOU}, nil)
	api.OnItemActionNamed("Combination",
		map[string]plugins.ItemActionHandler{"Read": q.readCombination}, nil)
	api.OnItemOnNpc(q.useDrinkOnHarold,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Stone ball", "Stone Mechanism",
		q.placeBall, &plugins.ItemUseFilter{Noted: &noted})
	api.OnGroundItemPickup(q.takePlacedBall)
	api.OnNpcInteraction("Denulth",
		map[string]plugins.NpcInteractionHandler{
			"Talk-to": q.guardFinalReport,
		})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnInterfaceActionClick(q.gambleClick)
	api.OnCustomEvent("interface:closed", q.closeGamble)
	api.OnCustomEvent("door:toggle", q.guardQuestDoors)
	api.OnCustomEvent("ladders:climb", q.walkQuestStairs)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.forgetGamble(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil && event.Player != nil {
			q.forgetGamble(event.Player)
		}
	})
	return q
}
