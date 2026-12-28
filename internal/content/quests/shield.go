package quests

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shield of Arrav (ShieldOfArrav.Quest.js, 1,055 lines).
// Words come from npc-dialogues.json; this file supplies
// the Reldo/Baraek/Charlie/Katrine/Straven/Weaponsmaster/
// curator/King variant selectors and condition answers
// (first-talk bits, coins, crossbows, intel report,
// certificate/shield halves), the start hook and combat-10
// menu warning, gang choice (Straven/Katrine tasks), the
// Baraek/Charlie payments, report/crossbow hand-ins, the
// bookcase book and the group-392 book reader (pages
// transcribed from data/shield-of-arrav-book.json), the
// gang doors through door:toggle (weapon-store key incl.
// the steel key ring, Black Arm/Phoenix hideout gates),
// Jonny's intel-report drop, the weapons-store area
// (fellow-Phoenix attack refusal) and crossbow pickup
// protection, the Phoenix chest / Black Arm cupboard
// shield halves, the curator certificate halves (give,
// replace), certificate combine/inspect/read (interface
// 526), item-on-player handover drops and trade
// eligibility for the key/crossbow/certificate halves,
// and completion at King Roald paying 600 coins and the
// antique lamp through quest-lamps:give. Registered last
// among the Varrock-sharing quests, as upstream, so the
// shared NPCs fall back to it.
//
// Named gaps: the per-player LOC_ADD_CHANGE cupboard
// open/close sends have no Go content seam (the Ernest/
// Pirate's precedent); the animation, sounds, transcript
// and timing still run. The ground-item registerLocation
// owner-only visibility rides game.Hooks.DropGroundItem,
// which registers for the named player.

const (
	shieldVarp           = 145
	shieldBlackArmVarp   = 146
	shieldVarbit         = 13716
	shieldReldoMetBit    = 11509
	shieldCharlieMetBit  = 11510
	shieldCharliePaidBit = 11511
	charlieFullPayment   = 10

	shieldStageStarted     = 1
	shieldStageReadBook    = 2
	shieldStageGangTask    = 3
	shieldStageJoinedGang  = 4
	shieldStageCertificate = 6
	shieldStageComplete    = 7

	shieldBookItemID      = 757   // Book
	weaponStoreKeyItemID  = 759   // Weapon store key
	intelReportItemID     = 761   // Intel report
	phoenixShieldHalfID   = 763   // Broken shield
	blackArmShieldHalfID  = 765   // Broken shield
	phoenixCrossbowItemID = 767   // Phoenix crossbow
	certificateItemID     = 769   // Certificate
	phoenixHalfCertID     = 11173 // Half certificate
	blackArmHalfCertID    = 11174 // Half certificate
	shieldCoinsItemID     = 995
	shieldScrollItemID    = 11165 // Phoenix crossbow picture

	reldoRefNPCID         = 6203
	weaponsmasterRefNPCID = 5211
	jonnyRefNPCID         = 5213
	charlieTrampNPCID     = 5209
	katrineNPCID          = 5210
	stravenNPCID          = 5212
	curatorHaigHalenNPCID = 5214

	shieldBookcaseID       = 2402 // Bookcase
	blackArmCupboardID     = 2400 // Cupboard
	blackArmCupboardOpenID = 2401 // Cupboard
	phoenixChestID         = 2403 // Chest
	phoenixChestOpenID     = 2404 // Chest
	phoenixHideoutDoorID   = 2397 // Door
	weaponStoreDoorID      = 2398 // Door
	blackArmDoorID         = 2399 // Door

	gangPhoenix  = 1
	gangBlackArm = 2

	certificateInterface  = 526
	openCupboardAnimation = 536
	cupboardOpenSound     = 58
	cupboardFindSound     = 57
	shieldCoinsReward     = 600

	shieldGangAttr         = "shield-of-arrav.gang"
	shieldPhoenixLocAttr   = "shield-of-arrav.phoenix-location-known"
	shieldCharliePaidAttr  = "shield-of-arrav.charlie-paid"
	shieldCharlieMetAttr   = "shield-of-arrav:charlie-met"
	shieldReldoMetAttr     = "shield-of-arrav.reldo-met"
	shieldDirectionsAttr   = "shield-of-arrav:reldo-directions"
	shieldPhoenixTaskAttr  = "shield-of-arrav:phoenix-task"
	shieldBlackArmTaskAttr = "shield-of-arrav:black-arm-task"

	shieldPage      = "Shield of Arrav"
	shieldStartHook = "quest:shield-of-arrav:start"

	charlieHasCoinsCondition = "Vd68yh"
	charlieNoCoinsCondition  = "jyd1Up"
	charlieGiftAction        = "SPAjYU"
	stravenKeyMessage        = "G02Ai7"
	katrineHandinMessage     = "i8Y3sS"
	katrineHandinAction      = "q34K2Z"
	curatorCertMessage       = "2pltJk"
	curatorReplaceMessage    = "g7REXu"
	curatorShieldVariant     = "finishing-up-talking-to-curator-haig-halen"
	curatorReplaceVariant    = "finishing-up-talking-to-the-curator-again-after-giving-him-the-shield-half"
	bookcaseFindMessage      = "SIJP5j"
	baraekCoinsMessage       = "shield-of-arrav:baraek-coins"
	cupboardFindMessage      = "OVz4IP"
	cupboardEmptyMessage     = "fxdAOt"
	cupboardNoHalfCondition  = "T17vKO"
	cupboardHasHalfCondition = "ZP1-L8"
	curatorShowMessage       = "qmfYSC"
	kingShowMessage          = "kE3cQ-"
	weaponsmasterAttackStep  = "12WBZW"
	certificateText          = "The bearer <redacted> this certificate has brought half of the legendary Shield of Arrav to me, Haig Halen, Curator of the Varrock Museum. I have examined the shield and am satisfied as to its authenticity. I recommend to His Majesty, King Roald III, that the bearer <redacted> rewarded as per Proclimation 262 of the year 143 of the 5th Age, by King Roald II."
)

var (
	reldoNPCIDs         = map[int]bool{reldoRefNPCID: true, 4242: true, 4243: true}
	baraekNPCIDs        = map[int]bool{2881: true, 10683: true}
	weaponsmasterNPCIDs = map[int]bool{weaponsmasterRefNPCID: true, 14137: true}
	kingRoaldNPCIDs     = map[int]bool{1399: true, 5215: true, 8042: true, 11019: true, 12621: true}
	jonnyNPCIDs         = map[int]bool{jonnyRefNPCID: true, 14138: true, 14139: true}
	phoenixChestIDs     = map[int]bool{phoenixChestID: true, phoenixChestOpenID: true}
	blackArmCupboardIDs = map[int]bool{blackArmCupboardID: true, blackArmCupboardOpenID: true}
	shieldHandoverIDs   = map[int]bool{
		weaponStoreKeyItemID: true, phoenixCrossbowItemID: true,
		phoenixHalfCertID: true, blackArmHalfCertID: true,
	}
	baraekPayActions        = map[string]bool{"6ECylA": true, "5UTIVW": true}
	charlieTenCoinMessages  = map[string]bool{"-YbdFO": true, "OfFGS6": true}
	charlieFiveCoinMessages = map[string]bool{"24Nlqb": true, "Fo_zeD": true, "DSC-L4": true, "7GfBwz": true}
	stravenHandinActions    = map[string]bool{"XSi6qr": true}
	stravenLostKeyMessages  = map[string]bool{"zyd3U3": true, "xWwA_D": true}
	kingCompleteActions     = map[string]bool{"25_j1f": true, "e0pTWp": true}
)

// shieldBookPages transcribes data/shield-of-arrav-book.json
// (component id -> line, two 392 spreads).
var shieldBookPages = []BookPage{
	{Lines: map[int]string{
		44: "The Shield of Arrav", 45: "", 46: "by A. R. Wright", 47: "", 48: "",
		49: "Arrav is probably the best", 50: "known hero of the 4th Age.",
		51: "Many legends are told of his", 52: "heroics, most notably his role",
		53: "in the defence of Avarrocka", 54: "against the zombie hordes of",
		55: "the Mahjarrat Zemouregal.", 56: "", 57: "One surviving artefact from",
		58: "the 4th Age is a fabulous",
		60: "shield. This shield once", 61: "belonged to Arrav and is now",
		62: "indeed known as the Shield of", 63: "Arrav. For over 150 years, it",
		64: "was the prize piece in the", 65: "Varrock Museum.", 66: "",
		67: "However, in the year 143 of", 68: "the 5th Age, a group of",
		69: "thieves known as the Phoenix", 70: "Gang broke into the museum",
		71: "and stole the shield in a", 72: "daring raid. As a result,",
		73: "Misthalin's ruler at the time,", 74: "King Roald II, put a 1,200",
	}},
	{Lines: map[int]string{
		44: "gold bounty (a massive sum", 45: "of money in those days) on",
		46: "the return of the shield,", 47: "hoping that one of the",
		48: "culprits would betray their", 49: "fellows out of greed. Alas, this",
		50: "tactic did not work.", 51: "", 52: "Many years after the",
		53: "original theft of the shield, a", 54: "rift resulted in a splinter",
		55: "group of the Phoenix Gang", 56: "forming their own criminal",
		57: "organisation, the Black Arm", 58: "Gang.",
		60: "Reports on which of the two", 61: "gangs ended up in possession",
		62: "of the Shield of Arrav were", 63: "inconsistent, so the location of",
		64: "the shield is now sadly", 65: "unknown. However, King",
		66: "Roald III has recently", 67: "declared that the reward for",
		68: "its return still stands.", 69: "", 70: "", 71: "", 72: "", 73: "", 74: "",
	}},
}

// shield is the quest content state; the maps are the TS
// WeakMap/WeakSet.
type shield struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	reldoFirstTalk     map[*game.Player]bool
	pendingStart       map[*game.Player]bool
	pendingKatrineTask map[*game.Player]bool
	charlieFirstAsk    map[*game.Player]bool
}

func shieldAttr(p *game.Player, key string) int {
	if v, ok := p.GetAttribute(key).(bool); ok {
		if v {
			return 1
		}
		return 0
	}
	return attrInt(p.GetAttribute(key))
}

func shieldHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func shieldHeldAmount(p *game.Player, itemID, amount int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) >= amount
}

func shieldCoins(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(shieldCoinsItemID)
}

func (s *shield) questStageOf(p *game.Player, key string) (int, bool) {
	request := &game.QuestStageRequest{Player: p, Key: key}
	s.api.EmitCustomEvent("quest:get-stage", request)
	return request.Stage, request.Answered
}

func (s *shield) tailOfTwoCatsOwnsReldo(p *game.Player) bool {
	stage, answered := s.questStageOf(p, "a_tail_of_two_cats")
	return answered && (stage == 4 || stage == 5)
}

func (s *shield) theGolemOwnsCurator(p *game.Player) bool {
	stage, answered := s.questStageOf(p, "the_golem")
	return answered && stage >= 1 && stage <= 3
}

func shieldCharliePaid(p *game.Player) int {
	if v, ok := p.GetAttribute(shieldCharliePaidAttr).(bool); ok && v {
		return charlieFullPayment
	}
	return attrInt(p.GetAttribute(shieldCharliePaidAttr))
}

func shieldGang(p *game.Player) int { return shieldAttr(p, shieldGangAttr) }

func (s *shield) gangChosen(p *game.Player) bool { return shieldGang(p) != 0 }
func (s *shield) isPhoenix(p *game.Player) bool  { return shieldGang(p) == gangPhoenix }
func (s *shield) isBlackArm(p *game.Player) bool { return shieldGang(p) == gangBlackArm }

func (s *shield) joinedGang(p *game.Player) bool {
	return s.gangChosen(p) && s.quest.GetStage(p) >= shieldStageJoinedGang
}

func (s *shield) phoenixTask(p *game.Player) bool {
	return shieldAttr(p, shieldPhoenixTaskAttr) != 0 ||
		(s.isPhoenix(p) && s.quest.GetStage(p) == shieldStageGangTask)
}

func (s *shield) blackArmTask(p *game.Player) bool {
	return shieldAttr(p, shieldBlackArmTaskAttr) != 0 ||
		(s.isBlackArm(p) && s.quest.GetStage(p) == shieldStageGangTask)
}

func shieldBankHasItem(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func (s *shield) phoenixProgress(p *game.Player) int {
	stage := s.quest.GetStage(p)
	if s.joinedGang(p) && s.isPhoenix(p) {
		if stage >= shieldStageComplete {
			return 10
		}
		return 9
	}
	if s.phoenixTask(p) {
		return 8
	}
	if shieldAttr(p, shieldPhoenixLocAttr) != 0 {
		return 4
	}
	if shieldAttr(p, shieldDirectionsAttr) != 0 {
		return 3
	}
	if stage < shieldStageReadBook {
		return stage
	}
	return shieldStageReadBook
}

func (s *shield) syncGangProgress(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	stage := s.quest.GetStage(p)
	sender.SendVarp(shieldVarp, s.phoenixProgress(p))
	blackArm := 0
	switch {
	case s.joinedGang(p) && s.isBlackArm(p):
		if stage >= shieldStageComplete {
			blackArm = 4
		} else {
			blackArm = 3
		}
	case s.blackArmTask(p):
		blackArm = 2
	case shieldAttr(p, shieldDirectionsAttr) != 0:
		blackArm = 1
	}
	sender.SendVarp(shieldBlackArmVarp, blackArm)
	varbit := 0
	if stage >= shieldStageComplete {
		varbit = 2
	} else if stage >= shieldStageStarted {
		varbit = 1
	}
	sender.SendVarbit(shieldVarbit, varbit)
	sender.SendVarbit(shieldReldoMetBit, shieldAttr(p, shieldReldoMetAttr))
	sender.SendVarbit(shieldCharlieMetBit, shieldAttr(p, shieldCharlieMetAttr))
	paid := 0
	if shieldCharliePaid(p) >= charlieFullPayment {
		paid = 1
	}
	sender.SendVarbit(shieldCharliePaidBit, paid)
}

func (s *shield) markCharlieMet(p *game.Player) {
	if shieldAttr(p, shieldCharlieMetAttr) != 0 {
		return
	}
	p.SetAttribute(shieldCharlieMetAttr, true)
	s.syncGangProgress(p)
}

func shieldGiveItem(p *game.Player, itemID int, message string) bool {
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p.Inventory().Adds(itemID, 1)
	if message != "" {
		p.SendMessage(message)
	}
	return true
}

func shieldGiveItems(p *game.Player, itemID, quantity int, message string) bool {
	if p.Inventory().GetFreeSlots() < quantity {
		p.SendMessage("You need more inventory space.")
		return false
	}
	p.Inventory().Adds(itemID, quantity)
	if message != "" {
		p.SendMessage(message)
	}
	return true
}

// ownShieldAndCert is the player's gang shield half and
// certificate half; ok false before a gang is chosen.
func (s *shield) ownShieldAndCert(p *game.Player) (shieldHalf, certHalf int, ok bool) {
	if !s.gangChosen(p) {
		return 0, 0, false
	}
	if s.isPhoenix(p) {
		return phoenixShieldHalfID, phoenixHalfCertID, true
	}
	return blackArmShieldHalfID, blackArmHalfCertID, true
}

func shieldHasShieldHalf(p *game.Player) bool {
	return shieldHeld(p, phoenixShieldHalfID) || shieldHeld(p, blackArmShieldHalfID)
}

func shieldHasCertHalf(p *game.Player) bool {
	return shieldHeld(p, phoenixHalfCertID) || shieldHeld(p, blackArmHalfCertID)
}

func (s *shield) handInReport(p *game.Player) bool {
	if !s.phoenixTask(p) || s.joinedGang(p) || s.quest.GetStage(p) != shieldStageGangTask {
		return false
	}
	if !shieldHeld(p, intelReportItemID) {
		return false
	}
	p.Inventory().DeleteNumber(intelReportItemID, 1)
	shieldGiveItem(p, weaponStoreKeyItemID, "")
	p.SetAttribute(shieldGangAttr, gangPhoenix)
	s.quest.SetStage(p, shieldStageJoinedGang)
	return true
}

func (s *shield) handInShieldHalf(p *game.Player) bool {
	shieldHalf, certHalf, ok := s.ownShieldAndCert(p)
	if !ok || s.quest.GetStage(p) != shieldStageJoinedGang {
		return false
	}
	if !shieldHeld(p, shieldHalf) {
		return false
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p.Inventory().DeleteNumber(shieldHalf, 1)
	shieldGiveItems(p, certHalf, 2, "")
	s.quest.SetStage(p, shieldStageCertificate)
	return true
}

func (s *shield) handInCrossbows(p *game.Player) bool {
	if !s.blackArmTask(p) || s.joinedGang(p) || s.quest.GetStage(p) != shieldStageGangTask {
		return false
	}
	if !shieldHeldAmount(p, phoenixCrossbowItemID, 2) {
		return false
	}
	p.Inventory().DeleteNumber(phoenixCrossbowItemID, 2)
	p.SetAttribute(shieldGangAttr, gangBlackArm)
	s.quest.SetStage(p, shieldStageJoinedGang)
	return true
}

func (s *shield) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{"I can start this quest by speaking to", "<col=800000>Reldo</col> in Varrock Palace library."}
	}
	if stage >= shieldStageComplete {
		return []string{"<str>I returned the Shield of Arrav to Varrock.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	}
	lines := []string{"Reldo told me about the stolen Shield of Arrav."}
	if stage == shieldStageStarted {
		return append(lines, "I should search the marked bookcase and read the book.")
	}
	if stage < shieldStageJoinedGang {
		if shieldAttr(p, shieldDirectionsAttr) == 0 {
			lines = append(lines, "I should speak to Reldo about the gangs in the book.")
		} else {
			lines = append(lines, "I can investigate the Phoenix Gang through Baraek,", "or the Black Arm Gang through Charlie the Tramp.")
		}
		if s.phoenixTask(p) {
			lines = append(lines, "Straven wants Jonny the Beard's intelligence report.")
		}
		if s.blackArmTask(p) {
			lines = append(lines, "Katrine wants two Phoenix crossbows.")
		}
		return lines
	}
	phoenix := s.isPhoenix(p)
	gangName := "Black Arm"
	if phoenix {
		gangName = "Phoenix"
	}
	lines = append(lines, fmt.Sprintf("I chose to work with the <col=800000>%s Gang</col>.", gangName))
	if stage == shieldStageJoinedGang {
		shieldHalf := blackArmShieldHalfID
		cache := "Black Arm cupboard"
		if phoenix {
			shieldHalf = phoenixShieldHalfID
			cache = "Phoenix chest"
		}
		if shieldHeld(p, shieldHalf) {
			lines = append(lines, "I have my half of the shield and should take it to the curator.")
		} else {
			lines = append(lines, fmt.Sprintf("I should search the %s for my half of the shield.", cache))
		}
	} else if stage >= shieldStageCertificate {
		if shieldHeld(p, certificateItemID) {
			lines = append(lines, "I have a completed certificate to show King Roald.")
		} else {
			lines = append(lines, "I need to exchange a certificate half with a member", "of the opposite gang, then combine the two halves.")
		}
	}
	return lines
}

func shieldVariant(variant string) *plugins.NpcDialogueVariantChoice {
	return &plugins.NpcDialogueVariantChoice{Page: shieldPage, Variant: variant}
}

func (s *shield) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := s.quest.GetStage(p)

	if reldoNPCIDs[npcID] {
		if s.tailOfTwoCatsOwnsReldo(p) {
			return nil
		}
		switch {
		case stage == 0:
			s.reldoFirstTalk[p] = shieldAttr(p, shieldReldoMetAttr) == 0
			return shieldVariant("shared-starting-talking-to-reldo")
		case stage == shieldStageStarted:
			if shieldHeld(p, shieldBookItemID) {
				return shieldVariant("shared-starting-talking-to-reldo-before-reading-the-book")
			}
			return shieldVariant("shared-starting-talking-to-reldo-before-finding-the-book")
		case stage >= shieldStageReadBook && stage < shieldStageJoinedGang:
			return shieldVariant("shared-starting-talking-to-reldo-after-reading-the-book")
		case stage >= shieldStageJoinedGang && stage < shieldStageComplete && shieldHasShieldHalf(p):
			if shieldHeld(p, phoenixShieldHalfID) {
				return shieldVariant("phoenix-gang-talking-to-reldo-with-half-of-the-shield")
			}
			return shieldVariant("black-arm-gang-talking-to-reldo-with-half-of-the-shield")
		}
		return nil
	}

	if baraekNPCIDs[npcID] {
		if stage >= shieldStageReadBook && stage < shieldStageJoinedGang &&
			shieldAttr(p, shieldPhoenixLocAttr) == 0 {
			return shieldVariant("phoenix-gang-talking-to-baraek")
		}
		return nil
	}

	if npcID == charlieTrampNPCID {
		if s.isPhoenix(p) && s.joinedGang(p) {
			s.markCharlieMet(p)
			return shieldVariant("phoenix-gang-learning-the-location-of-the-black-arm-gang-from-charlie-the-tramp")
		}
		if stage == shieldStageGangTask && s.blackArmTask(p) {
			s.markCharlieMet(p)
			return shieldVariant("black-arm-gang-talking-to-charlie-the-tramp-after-accepting-katrine-s-task")
		}
		if stage >= shieldStageReadBook && shieldAttr(p, shieldDirectionsAttr) != 0 {
			s.charlieFirstAsk[p] = shieldAttr(p, shieldCharlieMetAttr) == 0
			return shieldVariant("black-arm-gang-talking-to-charlie-the-tramp")
		}
		return nil
	}

	if npcID == katrineNPCID {
		if s.joinedGang(p) {
			if s.isPhoenix(p) {
				return shieldVariant("phoenix-gang-talking-to-katrine-after-joining-the-phoenix-gang")
			}
			if stage >= shieldStageComplete {
				return shieldVariant("post-quest-talking-to-katrine-as-a-member-of-the-black-arm-gang")
			}
			return shieldVariant("black-arm-gang-talking-to-katrine-after-joining-the-black-arm-gang")
		}
		if s.blackArmTask(p) {
			return shieldVariant("black-arm-gang-talking-to-katrine-again-after-accepting-her-task")
		}
		return shieldVariant("black-arm-gang-talking-to-katrine")
	}

	if npcID == stravenNPCID {
		if s.joinedGang(p) {
			if s.isBlackArm(p) {
				return shieldVariant("black-arm-gang-talking-to-straven-after-joining-the-black-arm-gang")
			}
			if stage >= shieldStageComplete {
				if shieldHeld(p, weaponStoreKeyItemID) {
					return shieldVariant("post-quest-talking-to-straven-as-a-member-of-the-phoenix-gang")
				}
				return shieldVariant("post-quest-if-you-lost-the-weapon-store-key")
			}
			if shieldHeld(p, weaponStoreKeyItemID) {
				return shieldVariant("phoenix-gang-talking-to-straven-after-joining-the-phoenix-gang")
			}
			return shieldVariant("phoenix-gang-talking-to-straven-after-losing-the-weapon-store-key")
		}
		if s.phoenixTask(p) {
			return shieldVariant("phoenix-gang-talking-to-straven-or-opening-the-door-after-accepting-his-task")
		}
		return shieldVariant("phoenix-gang-talking-to-straven-or-attempting-to-open-the-door")
	}

	if weaponsmasterNPCIDs[npcID] {
		if s.isPhoenix(p) {
			return shieldVariant("phoenix-gang-talking-to-the-weaponsmaster-after-joining-the-phoenix-gang")
		}
		return shieldVariant("black-arm-gang-talking-to-the-weaponsmaster")
	}

	if npcID == curatorHaigHalenNPCID {
		if s.theGolemOwnsCurator(p) {
			return nil
		}
		shieldHalf, certHalf, ok := s.ownShieldAndCert(p)
		if !ok || stage < shieldStageJoinedGang || stage >= shieldStageComplete {
			return nil
		}
		if stage == shieldStageJoinedGang && shieldHeld(p, shieldHalf) {
			return shieldVariant(curatorShieldVariant)
		}
		if stage == shieldStageCertificate && !shieldHeld(p, certificateItemID) && !shieldHeld(p, certHalf) {
			return shieldVariant(curatorReplaceVariant)
		}
		return nil
	}

	if kingRoaldNPCIDs[npcID] {
		if stage >= shieldStageJoinedGang && stage < shieldStageComplete && shieldHeld(p, certificateItemID) {
			return shieldVariant("finishing-up-talking-to-king-roald-with-a-full-certificate")
		}
		if stage >= shieldStageJoinedGang && stage < shieldStageComplete &&
			(shieldHasShieldHalf(p) || shieldHasCertHalf(p)) {
			return shieldVariant("finishing-up-talking-to-king-roald-without-a-full-certificate")
		}
		return nil
	}

	return nil
}

func (s *shield) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID, stepID := event.Player, event.NpcID, event.StepID
	answer := func(v bool) *bool { return &v }
	onShieldPage := true
	if len(event.Pages) > 0 {
		onShieldPage = false
		for _, entry := range event.Pages {
			if entry.Page == shieldPage {
				onShieldPage = true
			}
		}
	}
	if (stepID == "Vl3BPs" || stepID == "JaT1Z6") && onShieldPage {
		return answer(p.Inventory().IsFull())
	}
	if stepID == cupboardNoHalfCondition && onShieldPage {
		return answer(!shieldHeld(p, blackArmShieldHalfID))
	}
	if stepID == cupboardHasHalfCondition && onShieldPage {
		return answer(shieldHeld(p, blackArmShieldHalfID))
	}
	value := strings.ToLower(event.Text)

	if reldoNPCIDs[npcID] {
		if strings.Contains(value, "combat level is less than 10") {
			return answer(false)
		}
		if strings.Contains(value, "first time ever") || strings.Contains(value, "otherwise") {
			first, seen := s.reldoFirstTalk[p]
			if !seen {
				first = shieldAttr(p, shieldReldoMetAttr) == 0
			}
			if strings.Contains(value, "first time ever") {
				return answer(first)
			}
			return answer(!first)
		}
		return nil
	}

	if baraekNPCIDs[npcID] {
		if strings.Contains(value, "doesn't have 20 coins") || strings.Contains(value, "does not have 20 coins") {
			return answer(shieldCoins(p) < 20)
		}
		if strings.Contains(value, "has 20 coins") {
			return answer(shieldCoins(p) >= 20)
		}
		return nil
	}

	if npcID == charlieTrampNPCID {
		if strings.Contains(value, "combat level is less than 10") {
			return answer(p.Skills().CombatLevel() < 10)
		}
		if len(event.Pages) > 0 && !onShieldPage {
			return nil
		}
		if stepID == charlieHasCoinsCondition {
			return answer(shieldCoins(p) > 0)
		}
		if stepID == charlieNoCoinsCondition {
			return answer(shieldCoins(p) <= 0)
		}
		if strings.Contains(value, "haven't yet paid charlie") || strings.Contains(value, "hasn't yet paid charlie") {
			return answer(shieldCharliePaid(p) < charlieFullPayment)
		}
		if strings.Contains(value, "already paying charlie") {
			return answer(shieldCharliePaid(p) >= charlieFullPayment)
		}
		if strings.Contains(value, "first time") || strings.Contains(value, "otherwise") {
			first, seen := s.charlieFirstAsk[p]
			if !seen {
				first = shieldAttr(p, shieldCharlieMetAttr) == 0
			}
			if strings.Contains(value, "first time") {
				return answer(first)
			}
			return answer(!first)
		}
		return nil
	}

	if npcID == katrineNPCID {
		crossbows := p.Inventory().GetAmount(phoenixCrossbowItemID)
		switch {
		case strings.Contains(value, "no phoenix crossbows"):
			return answer(crossbows < 1)
		case strings.Contains(value, "one phoenix crossbow"):
			return answer(crossbows == 1)
		case strings.Contains(value, "two phoenix crossbows"):
			return answer(crossbows >= 2)
		}
		return nil
	}

	if npcID == stravenNPCID {
		report := shieldHeld(p, intelReportItemID) || shieldBankHasItem(p, intelReportItemID)
		switch {
		case strings.Contains(value, "doesn't have the intel report") || strings.Contains(value, "does not have the intel report"):
			return answer(!report)
		case strings.Contains(value, "has the intel report"):
			return answer(report)
		case strings.Contains(value, "intel report is in the bank"):
			return answer(!shieldHeld(p, intelReportItemID) && shieldBankHasItem(p, intelReportItemID))
		case strings.Contains(value, "intel report is in the inventory"):
			return answer(shieldHeld(p, intelReportItemID))
		}
		return nil
	}

	if kingRoaldNPCIDs[npcID] {
		switch {
		case strings.Contains(value, "has a half-certificate"):
			return answer(shieldHasCertHalf(p))
		case strings.Contains(value, "has a shield half"):
			return answer(shieldHasShieldHalf(p))
		case strings.Contains(value, "has no certificate"):
			return answer(!shieldHeld(p, certificateItemID))
		}
		return nil
	}

	return nil
}

func (s *shield) startQuest(p *game.Player) {
	if s.quest.GetStage(p) >= shieldStageStarted {
		return
	}
	s.quest.SetStage(p, shieldStageStarted)
	p.SendMessage("You've started a new quest: <col=0ab0ff>Shield of Arrav</col>")
}

func (s *shield) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook == shieldStartHook {
		s.pendingStart[event.Player] = true
	}
}

func (s *shield) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if strings.Contains(event.Prompt, "Start the Shield of Arrav quest") &&
		event.Player.Skills().CombatLevel() < 10 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 10."
	}
}

func (s *shield) handleGangChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if s.joinedGang(p) || s.quest.GetStage(p) < shieldStageReadBook {
		return
	}
	if event.NPCID == stravenNPCID && event.Option == "I'd like to offer you my services." {
		p.SetAttribute(shieldPhoenixTaskAttr, true)
		s.quest.SetStage(p, shieldStageGangTask)
		s.syncGangProgress(p)
	}
	if event.NPCID == katrineNPCID && (event.Option == "Okay, no problem." || event.Option == "Okay, I'll do it.") {
		s.pendingKatrineTask[p] = true
	}
}

func (s *shield) acceptKatrineTask(p *game.Player) {
	if s.joinedGang(p) || s.quest.GetStage(p) < shieldStageReadBook {
		return
	}
	p.SetAttribute(shieldBlackArmTaskAttr, true)
	s.quest.SetStage(p, shieldStageGangTask)
	s.syncGangProgress(p)
}

// handleDialogueLine is renderQuestLine + fillReldoPlayerName.
func (s *shield) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	if reldoNPCIDs[npcID] && strings.Contains(strings.ToLower(text), "[player name]") {
		// Replace case-insensitively, as the TS /gi replace.
		for {
			lower := strings.ToLower(event.Text)
			index := strings.Index(lower, "[player name]")
			if index < 0 {
				break
			}
			event.Text = event.Text[:index] + p.GetDisplayName() + event.Text[index+len("[player name]"):]
		}
		text = event.Text
	}
	if reldoNPCIDs[npcID] && s.pendingStart[p] && strings.HasPrefix(text, "Well, if you look around for book") {
		event.After = func() {
			delete(s.pendingStart, p)
			s.startQuest(p)
		}
	}
	if npcID == katrineNPCID && s.pendingKatrineTask[p] && event.Step.HasPlayer {
		event.After = func() {
			delete(s.pendingKatrineTask, p)
			s.acceptKatrineTask(p)
		}
	}
	if reldoNPCIDs[npcID] && text == "Sounds like a very noble goal!" && shieldAttr(p, shieldReldoMetAttr) == 0 {
		event.After = func() {
			p.SetAttribute(shieldReldoMetAttr, true)
			s.syncGangProgress(p)
		}
	}
	if npcID == charlieTrampNPCID && strings.HasPrefix(text, "You never know") && shieldAttr(p, shieldCharlieMetAttr) == 0 {
		event.After = func() { s.markCharlieMet(p) }
	}
	if (npcID == katrineNPCID && strings.HasPrefix(text, "Thinking about it")) ||
		(npcID == curatorHaigHalenNPCID && strings.HasPrefix(text, "The two of you can then swap")) {
		event.Skip = true
		return
	}
	if reldoNPCIDs[npcID] && strings.HasPrefix(text, "There are rumours that they are based") {
		event.Before = func() {
			p.SetAttribute(shieldDirectionsAttr, true)
			s.syncGangProgress(p)
		}
	}
	if strings.Contains(event.Text, "[Phoenix Gang/Black Arm Gang]") {
		own, other := "Black Arm Gang", "Phoenix Gang"
		if s.isPhoenix(p) {
			own, other = "Phoenix Gang", "Black Arm Gang"
		}
		event.Text = strings.Replace(event.Text, "[Phoenix Gang/Black Arm Gang]", own, 1)
		event.Text = strings.Replace(event.Text, "[Black Arm Gang/Phoenix Gang]", other, 1)
	}
}

func (s *shield) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID

	if kingRoaldNPCIDs[npcID] && event.Step.Type == "end" &&
		s.quest.GetStage(p) == shieldStageCertificate && shieldHeld(p, certificateItemID) {
		event.Handled = true
		event.End = false
		return
	}
	if stepID == "" {
		return
	}

	if baraekNPCIDs[npcID] && baraekPayActions[stepID] {
		if shieldCoins(p) < 20 {
			return
		}
		p.Inventory().DeleteNumber(shieldCoinsItemID, 20)
		p.SetAttribute(shieldPhoenixLocAttr, true)
		s.syncGangProgress(p)
		event.Handled = true
		event.Steps = []definition.DialogueStep{
			{Type: "message", Text: "You give 20 coins to Baraek.", HasText: true, ID: baraekCoinsMessage},
		}
		return
	}
	if stepID == baraekCoinsMessage {
		event.Box = &game.NpcDialogueBox{Items: []int{shieldCoinsItemID}}
		return
	}

	if npcID == charlieTrampNPCID && stepID == charlieGiftAction {
		if shieldCoins(p) <= 0 {
			event.Handled = true
			event.End = true
			return
		}
		p.Inventory().DeleteNumber(shieldCoinsItemID, 1)
		event.Handled = true
		return
	}

	if npcID == charlieTrampNPCID && (charlieTenCoinMessages[stepID] || charlieFiveCoinMessages[stepID]) {
		cost := 5
		if charlieTenCoinMessages[stepID] {
			cost = charlieFullPayment
		}
		if shieldCoins(p) < cost {
			return
		}
		p.Inventory().DeleteNumber(shieldCoinsItemID, cost)
		paid := shieldCharliePaid(p) + cost
		if paid > charlieFullPayment {
			paid = charlieFullPayment
		}
		p.SetAttribute(shieldCharliePaidAttr, paid)
		s.syncGangProgress(p)
		return
	}

	if weaponsmasterNPCIDs[npcID] && stepID == weaponsmasterAttackStep {
		if !s.isPhoenix(p) && event.NPC != nil && event.NPC.GetCombat() != nil {
			event.NPC.GetCombat().Attack(&p.Mobile)
		}
		event.Handled = true
		return
	}

	if npcID == stravenNPCID {
		if stepID == stravenKeyMessage || stravenHandinActions[stepID] {
			s.handInReport(p)
			if stravenHandinActions[stepID] {
				event.Handled = true
			}
			return
		}
		if stravenLostKeyMessages[stepID] {
			shieldGiveItem(p, weaponStoreKeyItemID, "")
			return
		}
	}

	if npcID == katrineNPCID && (stepID == katrineHandinMessage || stepID == katrineHandinAction) {
		handedIn := s.handInCrossbows(p)
		if stepID == katrineHandinAction {
			event.Handled = true
		} else if handedIn {
			event.Box = &game.NpcDialogueBox{Items: []int{phoenixCrossbowItemID}}
		}
		return
	}

	if stepID == bookcaseFindMessage {
		if !shieldGiveItem(p, shieldBookItemID, "") {
			event.Handled = true
			event.End = true
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{shieldBookItemID}}
		return
	}
	if stepID == cupboardFindMessage {
		if !shieldGiveItem(p, blackArmShieldHalfID, "") {
			event.Handled = true
			event.End = true
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{blackArmShieldHalfID}}
		return
	}
	if stepID == cupboardEmptyMessage {
		event.Box = statementBox()
		return
	}

	if npcID == curatorHaigHalenNPCID && stepID == curatorShowMessage {
		if shieldHalf, _, ok := s.ownShieldAndCert(p); ok && shieldHeld(p, shieldHalf) {
			event.Box = &game.NpcDialogueBox{Items: []int{shieldHalf}}
		}
		return
	}
	if kingRoaldNPCIDs[npcID] && stepID == kingShowMessage {
		if shieldHeld(p, certificateItemID) {
			event.Box = &game.NpcDialogueBox{Items: []int{certificateItemID}}
		}
		return
	}

	if npcID == curatorHaigHalenNPCID {
		if stepID == curatorCertMessage {
			shieldHalf, certHalf, _ := s.ownShieldAndCert(p)
			if !s.handInShieldHalf(p) {
				event.Handled = true
			} else {
				event.Text = "You give the shield half to the curator and he gives you two half-certificates."
				event.Box = &game.NpcDialogueBox{Items: []int{shieldHalf, certHalf}}
			}
			return
		}
		if stepID == curatorReplaceMessage {
			_, certHalf, ok := s.ownShieldAndCert(p)
			if !ok || s.quest.GetStage(p) != shieldStageCertificate || shieldHeld(p, certHalf) {
				event.Handled = true
				return
			}
			if !shieldGiveItems(p, certHalf, 2, "") {
				event.Handled = true
			}
			return
		}
	}

	if kingRoaldNPCIDs[npcID] && kingCompleteActions[stepID] {
		if !shieldHeld(p, certificateItemID) {
			return
		}
		p.Inventory().DeleteNumber(certificateItemID, 1)
		s.quest.Complete(p, CompleteOptions{})
		event.Handled = true
		event.End = true
	}
}

// handleNpcInteraction replays the curator's Shield
// variant (he is not indexed to the page).
func (s *shield) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != curatorHaigHalenNPCID {
		return false
	}
	if !strings.EqualFold(event.Action, "talk-to") {
		return false
	}
	p := event.Player
	if s.theGolemOwnsCurator(p) {
		return false
	}
	stage := s.quest.GetStage(p)
	shieldHalf, certHalf, ok := s.ownShieldAndCert(p)
	if !ok || stage < shieldStageJoinedGang || stage >= shieldStageComplete {
		return false
	}
	if stage == shieldStageJoinedGang && shieldHeld(p, shieldHalf) {
		return s.rt.startTranscript(p, curatorHaigHalenNPCID, shieldPage, curatorShieldVariant, event.NPC)
	}
	if stage == shieldStageCertificate && !shieldHeld(p, certificateItemID) && !shieldHeld(p, certHalf) {
		return s.rt.startTranscript(p, curatorHaigHalenNPCID, shieldPage, curatorReplaceVariant, event.NPC)
	}
	return false
}

func (s *shield) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		s.syncGangProgress(event.Player)
	}
}

func (s *shield) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key == "shield_of_arrav" {
		s.syncGangProgress(event.Player)
	}
}

func (s *shield) readBook(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != shieldBookItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	if !shieldHeld(event.Player, shieldBookItemID) {
		return
	}
	s.rt.openBook(event.Player, "The Shield of Arrav", shieldBookPages, nil)
	if s.quest.GetStage(event.Player) == shieldStageStarted {
		s.quest.SetStage(event.Player, shieldStageReadBook)
	}
	event.Handled = true
}

func (s *shield) readCertificate(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != certificateItemID ||
		!strings.EqualFold(event.Option, "read") || !shieldHeld(event.Player, certificateItemID) {
		return
	}
	if sender := questSenderOf(event.Player); sender != nil {
		sender.SendInterface(certificateInterface)
		sender.SendString(certificateText, (certificateInterface<<16)|3)
	}
	event.Handled = true
}

func (s *shield) closeCertificate(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if sender := questSenderOf(event.Player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	return true
}

func (s *shield) inspectQuestItem(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !strings.EqualFold(event.Option, "inspect") {
		return
	}
	p, itemID := event.Player, event.ItemID
	if !shieldHeld(p, itemID) {
		return
	}
	switch itemID {
	case phoenixHalfCertID, blackArmHalfCertID:
		if shieldHeld(p, phoenixHalfCertID) && shieldHeld(p, blackArmHalfCertID) {
			s.api.SendMultiChatboxPrompt(p, "Combine the two half-certificates?",
				"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
					s.combineCertificateHalves(&plugins.PluginItemOnItemEvent{
						Player: p, UsedItemID: phoenixHalfCertID, UsedWithItemID: blackArmHalfCertID,
					})
				}), "No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
		} else {
			p.SendMessage("It's half of a certificate for claiming a reward from King Roald. If you're working with a player who's restricted from trading, you can still give them this item by using it on them.")
		}
	case weaponStoreKeyItemID:
		p.SendMessage("It's the key to the Phoenix Gang's weapons store. If you're working with a player who's restricted from trading, you can give them the item by using it on them.")
	case phoenixCrossbowItemID:
		p.SendMessage("If you need to give this item to a player who's restricted from trading, you can give them the item by using it on them.")
	default:
		return
	}
	event.Handled = true
}

func (s *shield) combineCertificateHalves(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[phoenixHalfCertID] || !pair[blackArmHalfCertID] {
		return
	}
	p := event.Player
	if s.quest.GetStage(p) != shieldStageCertificate {
		return
	}
	if !shieldHeld(p, phoenixHalfCertID) || !shieldHeld(p, blackArmHalfCertID) {
		return
	}
	p.Inventory().DeleteNumber(phoenixHalfCertID, 1)
	p.Inventory().DeleteNumber(blackArmHalfCertID, 1)
	p.Inventory().Adds(certificateItemID, 1)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewItemStatementDialogue(0, certificateItemID, "You combine the two halves to make a complete certificate.")))
	}
	event.Handled = true
}

func (s *shield) handReportToStraven(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != intelReportItemID || event.NpcID != stravenNPCID {
		return
	}
	if s.handInReport(event.Player) {
		event.Handled = true
	}
}

func (s *shield) crossDoor(p *game.Player, object plugins.GameObject) {
	if object == nil {
		return
	}
	_, destination, ok := doors.CrossingFor(object.Type(), object.Face(), object.Location(), p.Location())
	if ok {
		p.SetLocation(destination)
	}
}

func (s *shield) useKeyOnDoor(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ItemID != weaponStoreKeyItemID ||
		event.ObjectID != weaponStoreDoorID {
		return
	}
	if !shieldHeld(event.Player, weaponStoreKeyItemID) {
		return
	}
	event.Player.SendMessage("You unlock the door using the key you're carrying.")
	s.crossDoor(event.Player, event.Object)
	event.Handled = true
}

// allowTradeItem: the handover items trade despite their
// cache exchange flag (un-noted id).
func (s *shield) allowTradeItem(payload any) {
	request, ok := payload.(*game.TradeItemEligibilityRequest)
	if !ok || request == nil {
		return
	}
	// The request carries no player, so no item-definition
	// source is reachable to un-note with; the handover ids
	// themselves are the un-noted forms.
	if shieldHandoverIDs[request.Item.ID()] {
		request.Allowed = true
	}
}

func (s *shield) handleItemOnPlayer(event *plugins.PluginItemOnPlayerEvent) {
	if event == nil || event.Player == nil || event.Target == nil {
		return
	}
	p, target, itemID := event.Player, event.Target, event.ItemID
	if !shieldHandoverIDs[itemID] || !shieldHeld(p, itemID) {
		return
	}
	label := "certificate"
	if itemID == weaponStoreKeyItemID {
		label = "key"
	} else if itemID == phoenixCrossbowItemID {
		label = "crossbow"
	}
	event.Handled = true
	s.api.SendMultiChatboxPrompt(p,
		fmt.Sprintf("Drop your %s for %s to take?", label, target.GetDisplayName()),
		"Yes", plugins.PromptCallback(func(*game.Player, int, string) {
			if !shieldHeld(p, itemID) {
				return
			}
			location := p.Location()
			if p.PrivateArea() != target.PrivateArea() ||
				!target.Location().IsWithinDistance(location, 1) {
				return
			}
			if game.Hooks.DropGroundItem != nil {
				game.Hooks.DropGroundItem(game.NewItem(itemID, 1), location, target)
			}
			p.Inventory().DeleteNumber(itemID, 1)
			p.SendMessage(fmt.Sprintf("%s can now take the item from the ground.", target.GetDisplayName()))
			target.SendMessage(fmt.Sprintf("<col=ef1020>%s has dropped something for you to take.</col>", p.GetDisplayName()))
		}), "No", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

func (s *shield) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID := event.Player, event.ObjectID
	option := strings.ToLower(event.Option)
	switch {
	case objectID == shieldBookcaseID && strings.Contains(option, "search"):
		s.searchBookcase(p)
		event.Handled = true
	case phoenixChestIDs[objectID] && (strings.Contains(option, "open") || strings.Contains(option, "search")):
		s.searchShieldCache(p, true)
		event.Handled = true
	case blackArmCupboardIDs[objectID] && (strings.Contains(option, "open") || strings.Contains(option, "search")):
		if s.quest.GetStage(p) == shieldStageJoinedGang && s.isBlackArm(p) {
			s.openBlackArmCupboard(p)
		} else {
			s.searchShieldCache(p, false)
		}
		event.Handled = true
	}
}

// storedKey asks the steel key ring (KeyAvailability).
func (s *shield) storedKey(p *game.Player, itemID int) bool {
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	s.api.EmitCustomEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

func (s *shield) hasKey(p *game.Player, itemID int) bool {
	return shieldHeld(p, itemID) || s.storedKey(p, itemID)
}

func (s *shield) handleGangDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if request.ObjectID != weaponStoreDoorID && request.ObjectID != blackArmDoorID &&
		request.ObjectID != phoenixHideoutDoorID {
		return
	}
	request.Handled = true
	p := request.Player
	switch request.ObjectID {
	case weaponStoreDoorID:
		if !s.hasKey(p, weaponStoreKeyItemID) {
			p.SendMessage("The door is securely locked.")
			return
		}
		if !shieldHeld(p, weaponStoreKeyItemID) {
			p.SendMessage("You use your keyring to unlock the door.")
		} else {
			p.SendMessage("You unlock the door using the key you're carrying.")
		}
	case blackArmDoorID:
		if !s.isBlackArm(p) || s.quest.GetStage(p) < shieldStageJoinedGang {
			if s.isPhoenix(p) && s.joinedGang(p) {
				p.SendMessage("The door is securely locked.")
			} else {
				p.SendMessage("This door seems to be locked from the inside.")
			}
			return
		}
	case phoenixHideoutDoorID:
		if !s.isPhoenix(p) || s.quest.GetStage(p) < shieldStageJoinedGang {
			p.SendMessage("The door is securely locked.")
			return
		}
	}
	s.crossDoor(p, request.Object)
}

func (s *shield) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	if !jonnyNPCIDs[event.NpcID] {
		return
	}
	killer := event.Killer
	if !s.phoenixTask(killer) || s.joinedGang(killer) || s.quest.GetStage(killer) != shieldStageGangTask {
		return
	}
	if shieldHeld(killer, intelReportItemID) {
		return
	}
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(intelReportItemID, 1), event.Location, killer)
	}
}

func (s *shield) protectPhoenixCrossbows(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if event.GroundItem.ItemID != phoenixCrossbowItemID {
		return
	}
	tile := event.GroundItem.Position
	if tile.Z != 1 || tile.X < 3242 || tile.X > 3253 || tile.Y < 3380 || tile.Y > 3390 {
		return
	}
	var weaponsmaster *game.NPC
	if s.rt.npcsFunc != nil {
		for _, npc := range s.rt.npcsFunc() {
			if npc != nil && weaponsmasterNPCIDs[npc.ContentID()] && npc.CurrentHitpoints() > 0 && !npc.Dying {
				weaponsmaster = npc
				break
			}
		}
	}
	if weaponsmaster == nil {
		return
	}
	event.Handled = true
	if s.joinedGang(event.Player) && s.isPhoenix(event.Player) {
		weaponsmaster.ForceChat("Hey! That's Straven's! He won't like you messing with that!")
		return
	}
	weaponsmaster.ForceChat("Stop! Thief!")
	if weaponsmaster.GetCombat() != nil {
		weaponsmaster.GetCombat().Attack(&event.Player.Mobile)
	}
}

func (s *shield) searchBookcase(p *game.Player) {
	if s.quest.GetStage(p) != shieldStageStarted {
		p.SendMessage("A large collection of books.")
		return
	}
	if shieldHeld(p, shieldBookItemID) {
		p.SendMessage("You already have The Shield of Arrav.")
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		return
	}
	s.rt.startTranscript(p, reldoRefNPCID, shieldPage, "shared-starting-searching-the-right-bookcase", nil)
}

func (s *shield) later(key any, ticks int, fn func()) {
	tasks := s.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// openBlackArmCupboard: animation/sound, a tick later the
// contents transcript, then shut. The per-player loc
// swaps are the named gap in the file header.
func (s *shield) openBlackArmCupboard(p *game.Player) {
	p.PerformAnimation(openCupboardAnimation, 0)
	game.SendSoundEffect(p, cupboardOpenSound, 1, 0, 1)
	s.later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		game.SendSoundEffect(p, cupboardFindSound, 1, 45, 1)
		if !shieldHeld(p, blackArmShieldHalfID) && p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory space.")
		} else {
			s.rt.startTranscript(p, katrineNPCID, shieldPage, "black-arm-gang-searching-the-black-arm-gang-s-cupboard", nil)
		}
		s.later(p, 2, func() {})
	})
}

func (s *shield) searchShieldCache(p *game.Player, phoenix bool) {
	if s.quest.GetStage(p) != shieldStageJoinedGang || s.isPhoenix(p) != phoenix {
		p.SendMessage("You find nothing of interest.")
		return
	}
	itemID := blackArmShieldHalfID
	if phoenix {
		itemID = phoenixShieldHalfID
	}
	if shieldHeld(p, itemID) {
		if phoenix {
			p.SendMessage("You open the chest, but don't find anything of interest inside.")
		} else {
			p.SendMessage("You open the cupboard, but don't find anything of interest inside.")
		}
		return
	}
	if phoenix {
		p.SendMessage("You search the chest.")
		shieldGiveItem(p, itemID, "You open the chest and find half of a shield inside.")
	} else {
		shieldGiveItem(p, itemID, "You open the cupboard and find half of a shield inside.")
	}
}

func (s *shield) onReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, shieldCoinsItemID, shieldCoinsReward)
	if opts.Experience != nil && !*opts.Experience {
		return
	}
	s.api.EmitCustomEvent(questrewardlamps.GiveEventName, &questrewardlamps.GiveRequest{
		Player: p, Lamp: "SHIELD_OF_ARRAV", Count: 1,
	})
}

func registerShieldOfArrav(rt *runtime, api *plugins.Api) *shield {
	s := &shield{
		rt: rt, api: api,
		reldoFirstTalk:     make(map[*game.Player]bool),
		pendingStart:       make(map[*game.Player]bool),
		pendingKatrineTask: make(map[*game.Player]bool),
		charlieFirstAsk:    make(map[*game.Player]bool),
	}
	rt.shield = s
	scrollItem := shieldScrollItemID
	s.quest = rt.registerQuest(api, QuestDef{
		Key:       "shield_of_arrav",
		Name:      "Shield of Arrav",
		VarpID:    shieldVarp,
		HasVarp:   true,
		VarbitID:  shieldVarbit,
		HasVarbit: true,
		VarpValue: func(stage int, p *game.Player) int { return s.phoenixProgress(p) },
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= shieldStageComplete {
				return 2
			}
			if stage >= shieldStageStarted {
				return 1
			}
			return 0
		},
		StartedValue:    intPtr(shieldStageStarted),
		CompletionValue: intPtr(shieldStageComplete),
		QuestPoints:     1,
		OtherRewards:    []string{"An antique lamp giving 500 XP"},
		ScrollItemID:    &scrollItem,
		RewardItemLabel: "600 Coins",
		BuildJournal:    s.journal,
		OnReward:        s.onReward,
	})
	api.PersistAttribute(shieldDirectionsAttr, false)
	api.PersistAttribute(shieldPhoenixTaskAttr, false)
	api.PersistAttribute(shieldBlackArmTaskAttr, false)
	api.PersistAttribute(shieldGangAttr, nil)
	api.PersistAttribute(shieldPhoenixLocAttr, nil)
	api.PersistAttribute(shieldCharliePaidAttr, 0)
	api.PersistAttribute(shieldCharlieMetAttr, false)
	api.PersistAttribute(shieldReldoMetAttr, false)

	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:menu", s.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:choice", s.handleGangChoice)
	api.OnCustomEvent("npc-dialogue:action", s.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:line", s.handleDialogueLine)
	api.OnCustomEvent("quest:stage-changed", s.handleStageChanged)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.handleNpcInteraction,
	})
	api.OnPlayerLogin(s.handleLogin)
	api.OnItemAction(s.readBook)
	api.OnItemAction(s.inspectQuestItem)
	api.OnItemAction(s.readCertificate)
	api.OnInterfaceActionButton([]int{(certificateInterface << 16) | 4}, s.closeCertificate)
	api.OnItemOnItem(s.combineCertificateHalves, nil)
	api.OnItemOnNpc(s.handReportToStraven, nil)
	api.OnItemOnObject(s.useKeyOnDoor, nil)
	api.OnItemOnPlayer(s.handleItemOnPlayer, nil)
	api.OnCustomEvent("trade:item-eligibility", s.allowTradeItem)
	api.OnObjectInteraction(s.handleObjectInteraction)
	api.OnCustomEvent("door:toggle", s.handleGangDoor)
	api.OnNpcDeath(s.handleNpcDeath)
	api.OnGroundItemPickup(s.protectPhoenixCrossbows)

	area := game.NewArea("WeaponsStoreArea", []game.Boundary{
		game.NewBoundary(3242, 3253, 3380, 3390, 1),
	})
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		player, ok := attacker.(*game.Player)
		if !ok || player == nil {
			return nil
		}
		npc, ok := target.(*game.NPC)
		if !ok || npc == nil || !weaponsmasterNPCIDs[npc.ContentID()] {
			return nil
		}
		if s.joinedGang(player) && s.isPhoenix(player) && !s.quest.IsComplete(player) {
			player.SendMessage("He's a fellow Phoenix Gang member.")
			no := false
			return &no
		}
		return nil
	}
	api.RegisterArea(area)
	return s
}
