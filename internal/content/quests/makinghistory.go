package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Making History (members), ported from
// MakingHistory.Quest.js (1,541 lines) and its opening
// cutscene module makinghistory/Cutscene.MakingHistory.js
// (165 lines).
//
// The words come from the "Making History" transcript
// page, with the post-quest variants from the "Jorral",
// "Silver merchant", "Dron", "Blanin" and "King Lathas"
// pages. This supplies the variant selector for those
// NPCs, Talk-to interception for the Port Phasmatys ghosts
// (their spawned multi-NPCs are not indexed to the quest
// page), the wiki prose-condition answers, and the
// gameplay: the enchanted key's hot/cold "Feel" messages,
// digging the chest up north of Castle Wars, opening it
// for the journal, Droalak's sapphire-amulet task, Dron's
// quiz after Blanin, the letter to King Lathas and the
// reward.
//
// Durable stage (attribute) is 1 started, 2 complete, but
// the canonical wire "makinghistory_prog" (varbit 1383)
// is 0 not started, 1 started, 2 the letter to King Lathas
// is held, 3 King Lathas's reply is held and 4 complete -
// the cache completion threshold (quest DB row 92, column
// 19). The finer progress lives in persisted attributes
// and is mirrored to the real sibling varbits with
// SendVarbit as it advances; all of them are bit fields
// of varp 604 (cache: 1383 bits 0-2, 1384 bits 3-5, 1385
// bits 6-8, 1386 bits 9-12, 1387 bit 13, 1388 bit 14,
// 1390 objloc bit 20), so the server keeps the sibling
// bits when one of them is written. The wire values are
// live's (RSProx capture 20261111T015053-5ab63b4, rev
// 242, start to reward): 1384 trader 1 key / 2 chest
// (opening it keeps 2) / 4 journal read by Jorral, 1385
// warr 2 Blanin / 3 Dron / 4 told to Jorral, 1386 ghost 2
// Droalak / 4 Melina / 5 scroll / 6 scroll read by
// Jorral. Each moves on the continue past its line, as
// live sends it. Melina/Droalak presence is driven
// through their multi-NPC transform varbits (1387/1388),
// so they vanish for the player without touching the
// shared spawn. 1390 objloc turns the outpost into the
// museum at the finale's fade in, and enchantedkey
// (13717) is set on completion.
//
// From the capture: Jorral's "Tell me more." plays the
// camera tour with the transcript's Narration lines as
// fade-overlay captions; the dig and the key on the chest
// are message boxes whose continue hands the chest /
// journal over; Dron's wrong answers end the talk with
// one of his insults; Jorral takes every piece the player
// brings in one talk (journal, Dron's story, scroll, then
// the whole story and the letter), with a fade after
// "Well..." and before the museum.
//
// Rewards: 3 Quest points, 1,000 Prayer XP, 1,000
// Crafting XP, 750 coins and the enchanted key (the
// scroll shows the key). The key is Erin's, so it is only
// handed over when the player does not hold one; a lost
// key is bought back from the silver merchant for 500
// coins (the wiki's own post-quest conversation).
//
// Gaps (upstream's own, kept): the requirements (Priest in
// Peril and The Restless Ghost) are checked through
// public quest queries; the key's post-quest treasure
// digs (The Enchanted Key miniquest) are not implemented;
// the master-clue condition is answered false; Dron's
// "North West side of town" wrong answer is a transcript
// "unavailable" marker and closes silently; the hot/cold
// Feel messages and a key lost before the journal are not
// in the capture (transcript and Quest Helper); King
// Lathas is already in the throne room - the cache spawns
// npc 9228 there and the client transforms it to 9005 -
// so the owner-only copy is only spawned when that
// canonical NPC is missing; the Droalak/Melina variants
// are replayed with their conditions inlined because
// HandInTheSand's earlier global condition handler
// mis-answers their "inventory space" branch; the
// post-quest Droalak fade is also selected through the
// transcript selector for the indexed 3493/3494 fallback
// (the 6128 multi-parent can resolve nameless for a
// player), so if a client cannot render 6128 at all after
// completion that is a core multi-NPC resolution issue.
//
// Go seams named: a keyring-stored key
// (KeyAvailability.ownsStoredKey) is not counted - no
// keyring exists in Go yet (the Elemental Workshop I
// precedent), so ownsKey is held-or-banked only. The
// native King Lathas presence check reads the runtime's
// online NPC list seam; absent, the owner-only copy is
// spawned. The cutscene's scene varbits/varps resolve by
// gameval name through the runtime seam and its area song
// is not restored (no area-track seam reaches this
// package); the silence track and jingle still play.

const (
	mhPage               = "Making History"
	mhJorralPage         = "Jorral"
	mhSilverMerchantPage = "Silver merchant"
	mhDronPage           = "Dron"
	mhBlaninPage         = "Blanin"
	mhKingLathasPage     = "King Lathas"

	mhVarp                 = 604 // "makinghistory"
	mhVarbitProgress       = 1383
	mhVarbitTraderProgress = 1384
	mhVarbitWarrProgress   = 1385
	mhVarbitGhostProgress  = 1386
	mhVarbitMelinaPresent  = 1387
	mhVarbitDroalakPresent = 1388
	mhVarbitMuseum         = 1390
	mhVarbitEnchantedKey   = 13717

	mhStageStarted  = 1
	mhStageComplete = 2

	// Canonical varbit 1383 values (the durable stage
	// above is not the wire value).
	mhWireStarted      = 1
	mhWireJorralLetter = 2
	mhWireKingLetter   = 3
	mhWireComplete     = 4

	mhJorralNPC             = 3490
	mhKingLathasNativeNPC   = 9228
	mhDronNPC               = 3495
	mhBlaninNPC             = 3496
	mhMelinaFadeNPC         = 3491
	mhMelinaNPC             = 3492
	mhDroalakFadeNPC        = 3493
	mhDroalakNPC            = 3494
	mhEnchantedKeyItem      = 6754
	mhJournalItem           = 6755
	mhJorralLetterItem      = 6756 // "A sealed letter to the king"
	mhKingLetterItem        = 6757 // "A sealed letter to Jorral"
	mhScrollItem            = 6758
	mhChestItem             = 6759
	mhGhostspeakAmulet      = 552
	mhSapphireAmulet        = 1694
	mhSapphireAmuletU       = 1675
	mhCoinsItem             = 995
	mhDigX                  = 2442
	mhDigY                  = 3140
	mhDigRadius             = 1
	mhKingSearchRadius      = 2
	mhTraderNone            = 0
	mhTraderKey             = 1
	mhTraderChest           = 2
	mhTraderJournal         = 3
	mhGhostNone             = 0
	mhGhostAsked            = 1
	mhGhostAmulet           = 2
	mhGhostScroll           = 3
	mhWarrNone              = 0
	mhWarrBriefed           = 1
	mhWarrQuiz              = 2
	mhBitJournalDone        = 1 << 0
	mhBitScrollDone         = 1 << 1
	mhBitWarrDone           = 1 << 2
	mhBitFullStory          = 1 << 3
	mhBitKingSeen           = 1 << 4
	mhBitDroalakGone        = 1 << 5
	mhBitJorralLetterSeen   = 1 << 6
	mhStartHook             = "quest:making-history:start"
	mhDigMessageStep        = "qDSqmk"
	mhChestOpenedStep       = "CpO-Pc"
	mhReceiveJournalStep    = "RgX_fS"
	mhDropScrollStep        = "zc9Rw_"
	mhJournalReadStep       = "o3ZNzz"
	mhScrollReadStep        = "-yT7qi"
	mhFirstJorralLetterStep = "pmH3ww"
	mhReceiveKingLetterStep = "bbreqL"
	mhMelinaTakesAmuletStep = "Uu67E-"
	mhDroalakFadesStep      = "tsNvdU"
	mhCompleteStep          = "pMj4WQ"
	mhKingReadsLetterStep   = "kP8BlW"
	mhJorralReadsLetterStep = "D-blpi"
	mhJournalHandInCond     = "NMqy3p"
	mhWarriorHandInVariant  = "talking-to-dron-talking-to-jorral-after-receiving-information-from-dron"
	mhScrollHandInVariant   = "talking-to-droalak-talking-to-jorral"
	mhLastPersonVariant     = "after-talking-to-the-last-person"
	mhDeliveringVariant     = "delivering-the-letter-to-jorral"
	mhKingLetterCondition   = "Dr9Mvh"
	mhPauseFadeInTicks      = 3
	mhPauseResumeTicks      = 6
	mhGiveKeyPriceStep      = "57gscX"
	mhReceiveKeyStep        = "uDpunX"
	mhKeyPrice              = 500
	mhKeyAbsoluteVariant    = "navigating-with-the-enchanted-key-interacting-with-the-key-for-the-first-time"
	mhKeyRelativeVariant    = "navigating-with-the-enchanted-key-after-interacting-with-the-key"
	mhKeyFindingVariant     = "navigating-with-the-enchanted-key-finding-the-chest"
	mhPauseLine             = "Well..."
	mhFinalePauseLine       = "I can now continue with my plans for this place. Thank you."

	mhTraderAttr  = "quest.making_history.trader"
	mhGhostAttr   = "quest.making_history.ghost"
	mhWarrAttr    = "quest.making_history.warr"
	mhBitsAttr    = "quest.making_history.bits"
	mhKeyLastAttr = "quest.making_history.key_last"
)

var (
	mhMelinaNPCs         = map[int]bool{3491: true, 3492: true, 6127: true}
	mhDroalakNPCs        = map[int]bool{3493: true, 3494: true, 6128: true}
	mhSilverMerchantNPCs = map[int]bool{4582: true, 8722: true}
	mhKingLathasNPCs     = map[int]bool{
		8046: true, 8842: true, 8843: true, 9005: true, 11022: true,
	}
	mhKingLathasSpawn       = game.Location{X: 2579, Y: 3294, Z: 1}
	mhKingLathasNativeSpawn = game.Location{X: 2578, Y: 3293, Z: 1}
	// Every "A random incorrect dialogue from below is
	// shown." action in talking-to-dron-talking-to-dron-again.
	mhWrongAnswerSteps = map[string]bool{
		"wGDach": true, "TtGPlq": true, "GYDiBb": true, "_3oMUw": true,
		"EnC65O": true, "4saBHF": true, "YYdPuz": true, "CHhMLH": true,
		"91qTKK": true, "xtI1KH": true, "y0an97": true, "4gV141": true,
		"ngmyqv": true, "rGSYzg": true, "vuLXYx": true, "wOkPwO": true,
		"VAT5oQ": true, "UwGEVj": true, "SlEl4Q": true,
	}
	mhReceiveScrollSteps = map[string]bool{"RNo3Eh": true, "bAPjYf": true}
	mhCutsceneSteps      = map[string]bool{"QNbrzb": true, "kXluF_": true}
	mhMessageBoxSteps    = map[string]bool{
		mhJournalReadStep: true, mhScrollReadStep: true,
		mhKingReadsLetterStep: true, mhJorralReadsLetterStep: true,
	}
	// Enchanted key "Feel" conditions, in variant order.
	mhAbsoluteSteps        = []string{"wPalrl", "LkzTaF", "ylnnaL", "nRVZPr", "tBNM2n", "P2_Key"}
	mhRelativeFurtherSteps = []string{"1E-2e9", "gG5vHe", "nATeK8", "w69_Wp", "NTxYzf"}
	mhRelativeCloserSteps  = []string{"wTddPu", "rU9WUS", "SetUBu", "kh0PB_", "x7MiE_"}
	mhKeyDetailConditions  = map[string]string{
		"dig": "7eJupI", "chest": "mNP0yr", "delivered": "CKCM76",
		"journal": "LWdlYa", "open": "AFvMTo",
	}
	mhAskOutpostPattern = regexp.MustCompile(`(?i)ask about the outpost`)
	mhPlayerNamePattern = regexp.MustCompile(`(?i)\[player name\]`)
)

// mhKeyMode is the transient key-Feel context for
// conditions the runtime cannot tell apart by step id
// alone.
type mhKeyMode struct {
	kind     string // "absolute" or "relative"
	distance int
	last     int
}

type mhCutsceneTail struct {
	page    string
	variant string
	tail    []definition.DialogueStep
}

type makingHistory struct {
	rt        *runtime
	api       *plugins.Api
	quest     *Quest
	fade      *QuestScenes
	cutScenes *QuestScenes
	modes     map[*game.Player]*mhKeyMode
	king      map[*game.Player]*game.NPC
	paused    map[*game.Player][]definition.DialogueStep
	pending   map[*game.Player]*mhCutsceneTail
	cutscene  map[*game.Player]bool
}

func mhHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func (m *makingHistory) bankedKey(p *game.Player) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(mhEnchantedKeyItem) > 0 {
			return true
		}
	}
	return false
}

func (m *makingHistory) ownsKey(p *game.Player) bool {
	return mhHeld(p, mhEnchantedKeyItem) || m.bankedKey(p)
}

func (m *makingHistory) trader(p *game.Player) int { return p81Attr(p, mhTraderAttr) }
func (m *makingHistory) ghost(p *game.Player) int  { return p81Attr(p, mhGhostAttr) }
func (m *makingHistory) warr(p *game.Player) int   { return p81Attr(p, mhWarrAttr) }
func (m *makingHistory) bits(p *game.Player) int   { return p81Attr(p, mhBitsAttr) }
func (m *makingHistory) hasBit(p *game.Player, bit int) bool {
	return m.bits(p)&bit != 0
}
func (m *makingHistory) setBit(p *game.Player, bit int) {
	p.SetAttribute(mhBitsAttr, m.bits(p)|bit)
}

func (m *makingHistory) setTrader(p *game.Player, value int) {
	if m.trader(p) >= value {
		return
	}
	p.SetAttribute(mhTraderAttr, value)
	m.sendPathVarbits(p)
}
func (m *makingHistory) setGhost(p *game.Player, value int) {
	if m.ghost(p) >= value {
		return
	}
	p.SetAttribute(mhGhostAttr, value)
	m.sendPathVarbits(p)
}
func (m *makingHistory) setWarr(p *game.Player, value int) {
	if m.warr(p) >= value {
		return
	}
	p.SetAttribute(mhWarrAttr, value)
	m.sendPathVarbits(p)
}

// Native wire values of the three path varbits (Quest
// Helper reads these): 1384 trader 1 key / 2 chest / 3
// journal found / 4 journal given to Jorral, 1385 warr 2
// Blanin / 3 Dron / 4 Dron's account given to Jorral,
// 1386 ghost 2 Droalak / 4 Melina / 5 scroll / 6 scroll
// given to Jorral. The durable attributes keep their own
// 0..3 scale; only the wire is mapped.
func (m *makingHistory) traderWire(p *game.Player) int {
	// Opening the chest leaves the wire on 2; Jorral
	// reading the journal takes it to 4 (capture ticks
	// 315, 340, 1393: 3 is never sent).
	if m.hasBit(p, mhBitJournalDone) {
		return 4
	}
	if value := m.trader(p); value < mhTraderChest {
		return value
	}
	return mhTraderChest
}

func (m *makingHistory) warrWire(p *game.Player) int {
	value := m.warr(p)
	if value >= mhWarrQuiz {
		if m.hasBit(p, mhBitWarrDone) {
			return 4
		}
		return 3
	}
	if value >= mhWarrBriefed {
		return 2
	}
	return 0
}

func (m *makingHistory) ghostWire(p *game.Player) int {
	value := m.ghost(p)
	if value >= mhGhostScroll {
		if m.hasBit(p, mhBitScrollDone) {
			return 6
		}
		return 5
	}
	if value >= mhGhostAmulet {
		return 4
	}
	if value >= mhGhostAsked {
		return 2
	}
	return 0
}

// sendPathVarbits sends the three path progress varbits
// from the durable state.
func (m *makingHistory) sendPathVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(mhVarbitTraderProgress, m.traderWire(p))
	sender.SendVarbit(mhVarbitWarrProgress, m.warrWire(p))
	sender.SendVarbit(mhVarbitGhostProgress, m.ghostWire(p))
}

// sendProgressVarbits re-sends the per-path
// progress/presence varbits from persisted state.
func (m *makingHistory) sendProgressVarbits(p *game.Player) {
	m.sendPathVarbits(p)
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	// These share varp 604 with the login bootstrap's
	// all-spells varps.
	melina, droalak, museum := 0, 0, 0
	if m.ghost(p) >= mhGhostAmulet {
		melina = 1
	}
	if m.hasBit(p, mhBitDroalakGone) {
		droalak = 1
	}
	if m.quest.IsComplete(p) {
		museum = 1
	}
	sender.SendVarbit(mhVarbitMelinaPresent, melina)
	sender.SendVarbit(mhVarbitDroalakPresent, droalak)
	sender.SendVarbit(mhVarbitMuseum, museum)
	if m.quest.IsComplete(p) {
		sender.SendVarbit(mhVarbitEnchantedKey, 1)
	}
}

func mhWearingGhostspeak(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.AmuletSlot).ID() == mhGhostspeakAmulet
}

func (m *makingHistory) meetsRequirements(p *game.Player) bool {
	// Father Urhney gives the amulet before The Restless
	// Ghost is finished.
	ghostStarted := false
	if quest := m.rt.questByKey("the_restless_ghost"); quest != nil {
		ghostStarted = quest.IsStarted(p)
	}
	return ghostStarted && k132aQuestComplete(m.rt, p, "priest_in_peril")
}

// canonicalProgressValue: the canonical progress varbit
// is finer than the durable stage: the letter steps
// between "started" and "complete" are visible to cache
// quest scripts.
func (m *makingHistory) canonicalProgressValue(p *game.Player) int {
	switch {
	case m.quest.IsComplete(p):
		return mhWireComplete
	case m.hasBit(p, mhBitKingSeen):
		return mhWireKingLetter
	case m.hasBit(p, mhBitJorralLetterSeen) || mhHeld(p, mhJorralLetterItem):
		return mhWireJorralLetter
	case m.quest.GetStage(p) >= mhStageStarted:
		return mhWireStarted
	}
	return 0
}

func (m *makingHistory) sendCanonicalProgress(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mhVarbitProgress, m.canonicalProgressValue(p))
	}
}

func (m *makingHistory) allInformationDone(p *game.Player) bool {
	return m.hasBit(p, mhBitJournalDone) && m.hasBit(p, mhBitScrollDone) &&
		m.hasBit(p, mhBitWarrDone)
}

func mhDigDistance(p *game.Player) int {
	loc := p.Location()
	dx, dy := loc.X-mhDigX, loc.Y-mhDigY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

func mhAtDigSpot(p *game.Player) bool {
	return p.Location().Z == 0 && mhDigDistance(p) <= mhDigRadius
}

func mhAbsoluteTier(distance int) int {
	switch {
	case distance <= mhDigRadius:
		return 0
	case distance <= 50:
		return 1
	case distance <= 100:
		return 2
	case distance <= 150:
		return 3
	case distance <= 200:
		return 4
	}
	return 5
}

func mhRelativeTier(distance int) int {
	if tier := mhAbsoluteTier(distance); tier > 1 {
		return tier
	}
	return 1
}

// afterDialogue runs action once the player's dialogue
// closes (polling each tick, bounded).
func (m *makingHistory) afterDialogue(p *game.Player, action func(), attempts int) {
	m.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() && attempts > 0 {
			m.afterDialogue(p, action, attempts-1)
			return
		}
		action()
	})
}

func (m *makingHistory) playVariant(p *game.Player, npcID int, variant string) bool {
	return m.rt.startTranscript(p, npcID, mhPage, variant, nil)
}

// chooseConditionBranch/inlineConditions: HandInTheSand's
// global condition handler answers any prose containing
// "inventory space" before this quest's hook is consulted,
// and its fixed polarity is wrong for Droalak's "has
// enough inventory space". The Droalak/Melina variants are
// therefore replayed with their conditions resolved here
// and inlined, so the shared hook never sees them; the
// wiki words are untouched.
func (m *makingHistory) chooseConditionBranch(p *game.Player, condition definition.DialogueStep) []definition.DialogueStep {
	answer := m.answerDroalakCondition(p, condition.ID)
	if answer == nil {
		answer = m.answerMelinaCondition(p, condition.ID)
	}
	if answer != nil && *answer {
		return condition.Steps
	}
	return nil
}

func (m *makingHistory) inlineConditions(steps []definition.DialogueStep, p *game.Player) []definition.DialogueStep {
	var out []definition.DialogueStep
	for i := 0; i < len(steps); i++ {
		step := steps[i]
		if step.Type == "condition" {
			run := []definition.DialogueStep{step}
			next := i + 1
			for next < len(steps) && steps[next].Type == "condition" {
				run = append(run, steps[next])
				next++
			}
			i = next - 1
			var chosen []definition.DialogueStep
			for _, condition := range run {
				if chosen = m.chooseConditionBranch(p, condition); chosen != nil {
					break
				}
			}
			if chosen != nil {
				out = append(out, m.inlineConditions(chosen, p)...)
			}
			continue
		}
		copyStep := step
		if step.Steps != nil {
			copyStep.Steps = m.inlineConditions(step.Steps, p)
		}
		if step.Options != nil {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				options[j] = option
				options[j].Steps = m.inlineConditions(option.Steps, p)
			}
			copyStep.Options = options
		}
		out = append(out, copyStep)
	}
	return out
}

func (m *makingHistory) playGhostVariant(p *game.Player, npcID int, variant string) {
	m.rt.startTranscriptSelect(p, npcID, mhPage, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return m.inlineConditions(steps, p)
		})
}

func (m *makingHistory) playDronQuiz(p *game.Player) {
	m.playVariant(p, mhDronNPC, "talking-to-dron-talking-to-dron-again")
}

// ---- variant selection ----

// otherQuestNeedsJorral: Slug Menace owns Jorral while
// its pages are being translated.
func (m *makingHistory) otherQuestNeedsJorral(p *game.Player) bool {
	stage := k132aQuestStage(m.rt, p, "the_slug_menace")
	if m.rt.questByKey("the_slug_menace") == nil &&
		p.GetAttribute(stageAttribute("the_slug_menace")) == nil {
		return false
	}
	return stage == 5 || stage == 6
}

func (m *makingHistory) jorralVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= mhStageComplete:
		return p81Variant(mhJorralPage, "after-making-history")
	case stage < mhStageStarted:
		return p81Variant(mhPage, "starting-off-talking-to-jorral")
	case m.allInformationDone(p) && !m.hasBit(p, mhBitFullStory):
		return p81Variant(mhPage, mhLastPersonVariant)
	case m.hasBit(p, mhBitFullStory):
		if m.hasBit(p, mhBitKingSeen) {
			return p81Variant(mhPage, mhDeliveringVariant)
		}
		if mhHeld(p, mhJorralLetterItem) {
			return p81Variant(mhPage, "after-talking-to-the-last-person-talking-to-jorral-again")
		}
		return p81Variant(mhPage, mhLastPersonVariant) // the letter was lost: another copy
	case mhHeld(p, mhJournalItem) && !m.hasBit(p, mhBitJournalDone):
		return p81Variant(mhPage, mhKeyFindingVariant)
	case mhHeld(p, mhChestItem):
		return p81Variant(mhPage, mhKeyFindingVariant)
	case mhHeld(p, mhScrollItem) && !m.hasBit(p, mhBitScrollDone):
		return p81Variant(mhPage, mhScrollHandInVariant)
	case m.warr(p) >= mhWarrQuiz && !m.hasBit(p, mhBitWarrDone):
		return p81Variant(mhPage, mhWarriorHandInVariant)
	}
	return p81Variant(mhPage, "starting-off-talking-to-jorral-again-after-getting-the-information")
}

func (m *makingHistory) erinVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= mhStageComplete:
		return p81Variant(mhSilverMerchantPage, "after-making-history")
	case stage < mhStageStarted:
		return nil
	case mhHeld(p, mhJournalItem):
		return p81Variant(mhPage, mhKeyFindingVariant)
	case m.trader(p) <= mhTraderNone:
		return p81Variant(mhPage, "talking-to-erin")
	}
	return p81Variant(mhPage, "talking-to-erin-talking-to-erin-again")
}

func (m *makingHistory) dronVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= mhStageComplete:
		return p81Variant(mhDronPage, "standard-dialogue-after-making-history")
	case stage < mhStageStarted:
		return nil
	case m.warr(p) <= mhWarrNone:
		return p81Variant(mhPage, "talking-to-dron")
	}
	return p81Variant(mhPage, "talking-to-dron-talking-to-dron-again")
}

func (m *makingHistory) blaninVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= mhStageComplete:
		return p81Variant(mhBlaninPage, "after-making-history")
	case stage < mhStageStarted:
		return nil
	}
	return p81Variant(mhPage, "talking-to-dron-talking-to-blanin")
}

func (m *makingHistory) lathasVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	// Post-quest the generic King Lathas page already plays
	// standard-dialogue; return nil so Regicide and
	// Underground Pass can claim him at their steps.
	if stage >= mhStageComplete || stage < mhStageStarted || !m.hasBit(p, mhBitFullStory) {
		return nil
	}
	if m.hasBit(p, mhBitKingSeen) && mhHeld(p, mhKingLetterItem) {
		return p81Variant(mhPage, "talking-to-king-lathas-talking-to-king-lathas-again")
	}
	return p81Variant(mhPage, "talking-to-king-lathas")
}

func (m *makingHistory) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	stage := m.quest.GetStage(p)
	switch {
	case ctx.NpcID == mhJorralNPC:
		if m.otherQuestNeedsJorral(p) {
			return nil
		}
		// Before the quest starts the generic Jorral page is
		// the canonical start conversation (its own
		// conditions and start hook), so do not shadow it.
		if stage < mhStageStarted {
			return nil
		}
		return m.jorralVariant(p, stage)
	case mhSilverMerchantNPCs[ctx.NpcID]:
		return m.erinVariant(p, stage)
	case ctx.NpcID == mhDronNPC:
		return m.dronVariant(p, stage)
	case ctx.NpcID == mhBlaninNPC:
		return m.blaninVariant(p, stage)
	case mhKingLathasNPCs[ctx.NpcID]:
		return m.lathasVariant(p, stage)
	}
	// Fallback for the indexed ghost ids if Talk-to ever
	// reaches the generic handler instead of the intercept:
	// the fade page must stay reachable.
	if m.quest.IsComplete(p) {
		if mhDroalakNPCs[ctx.NpcID] {
			return p81Variant(mhPage, "post-quest-dialogue-talking-to-drolak")
		}
		if mhMelinaNPCs[ctx.NpcID] {
			return p81Variant(mhPage, "talking-to-droalak-talking-to-melina")
		}
	}
	return nil
}

// ---- condition answers ----

func (m *makingHistory) answerJorralCondition(p *game.Player, stepID string) *bool {
	switch stepID {
	case "rh-9rb":
		return p81Answer(false) // no master-clue hot/cold support here
	case "PwpLer", "zjWUw5":
		return p81Answer(!m.meetsRequirements(p))
	case "vVZ0NF", "QIdJ0k":
		return p81Answer(m.meetsRequirements(p))
	case "XYIvx0", "6iDOaH", "nMSvQw":
		// The last-person conversation is replayed once
		// every hand-in is done; the transcript's
		// cross-reference step is not runnable.
		return p81Answer(false)
	case "jH2gBM":
		return p81Answer(mhHeld(p, mhChestItem) && !mhHeld(p, mhJournalItem))
	case mhJournalHandInCond:
		return p81Answer(mhHeld(p, mhJournalItem) && !m.hasBit(p, mhBitJournalDone))
	case "3M2GSi":
		return p81Answer(p81FreeSlots(p) < 1)
	case "SbiDA6":
		return p81Answer(p81FreeSlots(p) >= 1)
	case "-Um3r4":
		return p81Answer(false)
	case "2f-Nnz":
		return p81Answer(m.hasBit(p, mhBitKingSeen) && !mhHeld(p, mhKingLetterItem))
	case mhKingLetterCondition:
		return p81Answer(mhHeld(p, mhKingLetterItem))
	case "7eJupI", "mNP0yr", "CKCM76", "LWdlYa", "AFvMTo", "m0t7Hg":
		// Key "Feel"/dig conditions belong to the key
		// handler, not Jorral's talk.
		return p81Answer(false)
	}
	return nil
}

func (m *makingHistory) answerErinCondition(p *game.Player, stepID string) *bool {
	switch stepID {
	case "ZWK7Se":
		return p81Answer(false) // stall theft is not tracked
	case "hkJriY":
		return p81Answer(true)
	case "m0t7Hg":
		return p81Answer(mhHeld(p, mhJournalItem))
	case "q_Kz9y":
		// The silver merchant's post-quest conversation:
		// without the key he sells it back for 500 coins,
		// with it he only comments on it.
		return p81Answer(!m.ownsKey(p))
	case "9kVLlg":
		return p81Answer(mhHeld(p, mhEnchantedKeyItem))
	case "PaZHfR":
		return p81Answer(p.Inventory().GetAmount(mhCoinsItem) < mhKeyPrice)
	case "PkuYso":
		return p81Answer(p81FreeSlots(p) < 1)
	case "q4Kcl6":
		return p81Answer(p81FreeSlots(p) >= 1 &&
			p.Inventory().GetAmount(mhCoinsItem) >= mhKeyPrice)
	case "hiIg7x":
		return p81Answer(m.bankedKey(p))
	case "07rNIp":
		return p81Answer(false) // no keyring in Go (named gap)
	case "APjFg8":
		return p81Answer(false) // Enchanted Key miniquest not implemented
	case "7eJupI", "mNP0yr", "CKCM76", "LWdlYa", "jH2gBM", "AFvMTo", mhJournalHandInCond:
		return p81Answer(false)
	}
	return nil
}

func (m *makingHistory) answerDroalakCondition(p *game.Player, stepID string) *bool {
	wearing := mhWearingGhostspeak(p)
	switch stepID {
	case "iW5n6C", "6xzPki":
		return p81Answer(!wearing)
	case "fZC1QO":
		return p81Answer(wearing && m.ghost(p) <= mhGhostNone)
	case "hM1g9O":
		return p81Answer(wearing && m.ghost(p) >= mhGhostAsked)
	case "ZDUkRW":
		return p81Answer(mhHeld(p, mhSapphireAmuletU))
	case "4aqOvO":
		return p81Answer(mhHeld(p, mhSapphireAmulet))
	case "b3wwxh":
		return p81Answer(!mhHeld(p, mhSapphireAmuletU) && !mhHeld(p, mhSapphireAmulet))
	case "axFcOE":
		return p81Answer(false)
	case "TpGMMm":
		return p81Answer(wearing && m.ghost(p) == mhGhostAmulet && !mhHeld(p, mhScrollItem))
	case "spIjDE":
		return p81Answer(p81FreeSlots(p) < 1)
	case "sO38jY":
		return p81Answer(p81FreeSlots(p) >= 1)
	case "zAXn1L":
		return p81Answer(wearing && m.ghost(p) >= mhGhostScroll &&
			!mhHeld(p, mhScrollItem) && !m.hasBit(p, mhBitScrollDone))
	case "2qi9sq":
		return p81Answer(mhHeld(p, mhScrollItem))
	}
	return nil
}

func (m *makingHistory) answerMelinaCondition(p *game.Player, stepID string) *bool {
	wearing := mhWearingGhostspeak(p)
	hasAmulet := mhHeld(p, mhSapphireAmulet)
	switch stepID {
	case "oY8tbR":
		return p81Answer(!wearing)
	case "aRPttN":
		return p81Answer(wearing)
	case "8xqcbg":
		return p81Answer(!hasAmulet || m.ghost(p) < mhGhostAsked)
	case "CO8UVi":
		return p81Answer(hasAmulet && m.ghost(p) >= mhGhostAsked)
	}
	return nil
}

func (m *makingHistory) answerLathasCondition(p *game.Player, stepID string) *bool {
	switch stepID {
	case "pK4P4-":
		return p81Answer(!mhHeld(p, mhJorralLetterItem) && !m.hasBit(p, mhBitKingSeen))
	case "AhLosO":
		return p81Answer(mhHeld(p, mhJorralLetterItem))
	case "89QH2K":
		return p81Answer(m.hasBit(p, mhBitKingSeen) && !mhHeld(p, mhKingLetterItem))
	}
	return nil
}

func mhAnswerKeyCondition(mode *mhKeyMode, stepID string) *bool {
	if mode.kind == "absolute" {
		return p81Answer(stepID == mhAbsoluteSteps[mhAbsoluteTier(mode.distance)])
	}
	if mode.kind == "relative" {
		tier := mhRelativeTier(mode.distance)
		ids := mhRelativeFurtherSteps
		if mode.distance <= mode.last {
			ids = mhRelativeCloserSteps
		}
		return p81Answer(stepID == ids[tier-1])
	}
	return nil
}

func (m *makingHistory) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.StepID == "" {
		return nil
	}
	p := event.Player
	if mode := m.modes[p]; mode != nil {
		return mhAnswerKeyCondition(mode, event.StepID)
	}
	switch {
	case event.NpcID == mhJorralNPC:
		return m.answerJorralCondition(p, event.StepID)
	case mhSilverMerchantNPCs[event.NpcID]:
		return m.answerErinCondition(p, event.StepID)
	case mhDroalakNPCs[event.NpcID]:
		return m.answerDroalakCondition(p, event.StepID)
	case mhMelinaNPCs[event.NpcID]:
		return m.answerMelinaCondition(p, event.StepID)
	case mhKingLathasNPCs[event.NpcID]:
		return m.answerLathasCondition(p, event.StepID)
	}
	return nil
}

// ---- quest actions ----

func (m *makingHistory) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != mhJorralNPC || event.Hook != mhStartHook {
		return
	}
	if m.quest.GetStage(p) >= mhStageStarted {
		return
	}
	// A fresh run after ::quest reset starts from clean
	// progress and presence.
	p.SetAttribute(mhTraderAttr, 0)
	p.SetAttribute(mhGhostAttr, 0)
	p.SetAttribute(mhWarrAttr, 0)
	p.SetAttribute(mhBitsAttr, 0)
	p.SetAttribute(mhKeyLastAttr, -1)
	m.sendProgressVarbits(p)
	m.quest.SetStage(p, mhStageStarted)
}

func (m *makingHistory) giveJorralLetter(p *game.Player) {
	if !mhHeld(p, mhJorralLetterItem) {
		p81Give(p, mhJorralLetterItem, 1)
	}
	m.setBit(p, mhBitJorralLetterSeen)
	m.ensureKingLathas(p)
	m.sendCanonicalProgress(p)
}

// ---- Jorral's hand-ins: one talk, as live plays it ----

func (m *makingHistory) variantSteps(page, variant string) []definition.DialogueStep {
	record := m.rt.transcriptRecord(page)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

// mhHandInBody is a hand-in's own lines: its greeting and
// its "if he was the last person" cross-reference go.
func mhHandInBody(steps []definition.DialogueStep) []definition.DialogueStep {
	if len(steps) <= 2 {
		return nil
	}
	var out []definition.DialogueStep
	for _, step := range steps[2:] {
		if step.Type != "condition" && step.Type != "end" {
			out = append(out, step)
		}
	}
	return out
}

func (m *makingHistory) journalHandIn() []definition.DialogueStep {
	for _, step := range m.variantSteps(mhPage, mhKeyFindingVariant) {
		if step.ID == mhJournalHandInCond {
			return mhHandInBody(step.Steps)
		}
	}
	return nil
}

func (m *makingHistory) journalDue(p *game.Player) bool {
	return mhHeld(p, mhJournalItem) && !m.hasBit(p, mhBitJournalDone)
}
func (m *makingHistory) warriorDue(p *game.Player) bool {
	return m.warr(p) >= mhWarrQuiz && !m.hasBit(p, mhBitWarrDone)
}
func (m *makingHistory) scrollDue(p *game.Player) bool {
	return mhHeld(p, mhScrollItem) && !m.hasBit(p, mhBitScrollDone)
}
func (m *makingHistory) handInDue(p *game.Player) bool {
	return m.journalDue(p) || m.warriorDue(p) || m.scrollDue(p)
}

// handInSteps: every piece the player has brought, in one
// talk: the journal, Dron's story and the scroll, in that
// order, then the last-person story once all three are in
// (capture ticks 1384-1415). Each hand-in's words are its
// own transcript section's, after one shared greeting.
func (m *makingHistory) handInSteps(p *game.Player) []definition.DialogueStep {
	greeting := m.variantSteps(mhPage, mhWarriorHandInVariant)
	if len(greeting) > 2 {
		greeting = greeting[:2]
	}
	steps := append([]definition.DialogueStep{}, greeting...)
	journal, warrior, scroll := m.journalDue(p), m.warriorDue(p), m.scrollDue(p)
	if journal {
		steps = append(steps, m.journalHandIn()...)
	}
	if warrior {
		steps = append(steps, mhHandInBody(m.variantSteps(mhPage, mhWarriorHandInVariant))...)
	}
	if scroll {
		steps = append(steps, mhHandInBody(m.variantSteps(mhPage, mhScrollHandInVariant))...)
	}
	all := (journal || m.hasBit(p, mhBitJournalDone)) &&
		(warrior || m.hasBit(p, mhBitWarrDone)) &&
		(scroll || m.hasBit(p, mhBitScrollDone))
	if all {
		steps = append(steps, m.variantSteps(mhPage, mhLastPersonVariant)...)
	}
	return steps
}

// playJorralSteps plays steps as Jorral, holding what
// follows a pause line for after its fade.
func (m *makingHistory) playJorralSteps(p *game.Player, steps []definition.DialogueStep) {
	pause := -1
	for i, step := range steps {
		if step.HasPlayer && step.PlayerText == mhPauseLine {
			pause = i
			break
		}
	}
	head := steps
	if pause >= 0 {
		head = steps[:pause+1]
		m.paused[p] = steps[pause+1:]
	} else {
		delete(m.paused, p)
	}
	m.rt.startTranscriptSelect(p, mhJorralNPC, mhPage, mhLastPersonVariant, nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return head })
}

func (m *makingHistory) playHandIn(p *game.Player) {
	m.playJorralSteps(p, m.handInSteps(p))
}

// pauseThenPlay: "Well..." (Dron's story) and "I can now
// continue with my plans..." (the finale): live closes
// the chat and fades the screen out on the continue,
// fades back in 3 ticks later and goes on 3 after that
// (capture ticks 1395-1401, 1521-1527).
func (m *makingHistory) pauseThenPlay(p *game.Player, atFadeIn func(), steps []definition.DialogueStep) {
	from := p.Location()
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	// Ours: held still through the black screen (the
	// capture shows no input there); a player moved away by
	// then (a teleport) does not get the rest of the talk.
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	m.fade.Fade(p, true)
	m.fade.Later(p, mhPauseFadeInTicks, func() {
		if !p.IsRegistered() {
			return
		}
		if atFadeIn != nil {
			atFadeIn()
		}
		m.fade.Fade(p, false)
	})
	m.fade.Later(p, mhPauseResumeTicks, func() {
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if !p.IsRegistered() || len(steps) == 0 {
			return
		}
		at := p.Location()
		dx, dy := at.X-from.X, at.Y-from.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if at.Z != from.Z || dx > 1 || dy > 1 {
			return
		}
		m.playJorralSteps(p, steps)
	})
}

// finaleTail is the finale's line after the fade: "Take a
// look at the artefacts...", then the completion.
func (m *makingHistory) finaleTail() []definition.DialogueStep {
	for _, step := range m.variantSteps(mhPage, mhDeliveringVariant) {
		if step.ID != mhKingLetterCondition {
			continue
		}
		for i, inner := range step.Steps {
			if inner.Type == "line" && inner.Text == mhFinalePauseLine {
				return step.Steps[i+1:]
			}
		}
	}
	return nil
}

// ---- the opening cutscene ----

// mhFindStep is the list holding the step with this id,
// and its index, anywhere in a variant's tree.
func mhFindStep(steps []definition.DialogueStep, id string) ([]definition.DialogueStep, int) {
	for i := range steps {
		step := &steps[i]
		if step.ID == id {
			return steps, i
		}
		if list, at := mhFindStep(step.Steps, id); list != nil {
			return list, at
		}
		for _, option := range step.Options {
			if list, at := mhFindStep(option.Steps, id); list != nil {
				return list, at
			}
		}
	}
	return nil, -1
}

func (m *makingHistory) cutsceneSource(stepID string) (string, string, []definition.DialogueStep, int, bool) {
	for _, page := range []string{mhJorralPage, mhPage} {
		record := m.rt.transcriptRecord(page)
		if record == nil {
			continue
		}
		for _, variant := range record.VariantOrder {
			if list, at := mhFindStep(record.Variants[variant], stepID); list != nil {
				return page, variant, list, at, true
			}
		}
	}
	return "", "", nil, -1, false
}

// playOpeningCutscene: the captions are the Narration
// lines after the action; the talk resumes at the first
// line after them (the Jorral page's "The cutscene
// disappears." action is the scene's end, so it goes).
func (m *makingHistory) playOpeningCutscene(p *game.Player, stepID string) {
	page, variant, list, at, ok := m.cutsceneSource(stepID)
	if !ok {
		return
	}
	after := list[at+1:]
	var captions []string
	resume := 0
	for resume < len(after) && after[resume].Type == "line" &&
		after[resume].Speaker == "Narration" {
		captions = append(captions, after[resume].Text)
		resume++
	}
	if resume < len(after) && after[resume].Type == "action" {
		resume++
	}
	m.pending[p] = &mhCutsceneTail{page: page, variant: variant, tail: after[resume:]}
	if !m.playCutscene(p, captions) {
		delete(m.pending, p)
	}
}

func (m *makingHistory) cutsceneEnded(p *game.Player) {
	pending := m.pending[p]
	delete(m.pending, p)
	if pending == nil || len(pending.tail) == 0 {
		return
	}
	tail := pending.tail
	m.rt.startTranscriptSelect(p, mhJorralNPC, pending.page, pending.variant, nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return tail })
}

// nativeKingLathasPresent: the cache already places King
// Lathas in the throne room (npc 9228, which the client's
// transform varbit turns into 9005). Only spawn an
// owner-only copy when that canonical NPC is not there.
// Owner-scoped copies are skipped: they belong to another
// player, not to the world.
func (m *makingHistory) nativeKingLathasPresent(p *game.Player) bool {
	if m.rt.npcsFunc == nil {
		return false
	}
	for _, npc := range m.rt.npcsFunc() {
		if npc == nil || npc.Owner() != nil {
			continue
		}
		if npc.Location().IsWithinDistance(mhKingLathasNativeSpawn, mhKingSearchRadius) &&
			mhKingLathasNPCs[npc.ID] {
			return true
		}
	}
	return false
}

func (m *makingHistory) ensureKingLathas(p *game.Player) {
	if p == nil || m.quest.GetStage(p) < mhStageStarted || m.quest.IsComplete(p) {
		return
	}
	if !m.hasBit(p, mhBitFullStory) || mhHeld(p, mhKingLetterItem) {
		return
	}
	if m.king[p] != nil || m.nativeKingLathasPresent(p) {
		return
	}
	if npc := p81SpawnOwner(m.api, 8046, mhKingLathasSpawn, p); npc != nil {
		m.king[p] = npc
	}
}

func (m *makingHistory) removeKingLathas(p *game.Player) {
	if npc := m.king[p]; npc != nil {
		m.api.RemoveNpc(npc)
	}
	delete(m.king, p)
}

func mhDropScroll(p *game.Player) {
	p81Drop(p, mhScrollItem, 1, p.Location())
}

// ---- Making History's opening cutscene ----
//
// The camera tour of the outpost that plays after
// Jorral's "That's what I like to hear. Let me tell you
// about the outpost...", as live plays it (RSProx capture
// 20261111T015053-5ab63b4, rev 242, ticks 30-87). Ticks
// count from the continue past that line (capture tick
// 30): 0 the chat closes and the screen fades out; 2 the
// cutscene starts (cutscene_status, minimap_state 2,
// fov_clamp, draw_distance_max_override, area-sound
// overrides; side tabs close; silence + the "outpost
// cutscene" jingle 141; camera jumps north of the
// outpost); captions at 4/14/24/34/48 clearing at
// 12/22/32/42, camera pans at 4/14/24/34/44; an empty
// message box holds the chat 0-57; 54 fade out; 57 the
// cutscene ends, camera resets, tabs return, fade in and
// Jorral asks "If all goes well...". The captions are the
// transcript's Narration lines, so the words stay the
// transcript's.

const (
	mhFadeUID        = (161 << 16) | 1
	mhFadeInterface  = 174
	mhFadeMessageUID = (174 << 16) | 4
	mhFadeScript     = 948
	mhSilenceTrack   = 147
	mhOutpostJingle  = 141
	mhCutStartTick   = 2
	mhCutEndTick     = 57
	mhCutLastFade    = 54
)

var (
	mhFadeOutArgs      = []int{0, 255, 0, 0, 50}
	mhCaptionFadeInArg = []int{0, 0, 0, 255, 30}
	mhFadeClearArgs    = []int{0, 255, 0, 255, 0}
	mhSceneVarbits     = []string{"fov_clamp", "draw_distance_max_override"}
	mhSceneVarps       = []struct {
		name  string
		value int
	}{{"option_areasounds_override", 30}, {"areasounds_override", 1}}
	mhCaptionTicks = [][2]int{{4, 0}, {14, 1}, {24, 2}, {34, 3}, {48, 4}}
	mhClearTicks   = []int{12, 22, 32, 42}
	// [tick, move, look, fast] camera cues; a zero look
	// height means no lookat.
	mhCameraCues = []struct {
		tick       int
		move, look [3]int
		fast       bool
	}{
		{mhCutStartTick, [3]int{2432, 3380, 1000}, [3]int{2436, 3346, 500}, true},
		{4, [3]int{2432, 3361, 1000}, [3]int{}, false},
		{14, [3]int{2445, 3361, 1000}, [3]int{}, false},
		{24, [3]int{2445, 3330, 1000}, [3]int{}, false},
		{34, [3]int{2432, 3330, 1000}, [3]int{}, false},
		{44, [3]int{2435, 3347, 800}, [3]int{2438, 3350, 525}, false},
	}
)

// mhSender is the cutscene presentation surface.
type mhSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendString(text string, uid int)
	SendVarbit(id, value int)
	SendVarp(id, value int)
	SendPacket(packet []byte)
	SendJingle(id, delay int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
}

func mhSenderOf(p *game.Player) mhSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(mhSender)
	return sender
}

// mhSendFade: live re-opens the overlay with its caption
// each time, then runs the fade (script 948).
func (m *makingHistory) mhSendFade(p *game.Player, args []int, text string) {
	sender := mhSenderOf(p)
	if sender == nil {
		return
	}
	scriptArgs := make([]protocol.ScriptArg, len(args))
	for i, arg := range args {
		scriptArgs[i] = protocol.ScriptArgInt(arg)
	}
	sender.MountSubInterfaceWithOptions(mhFadeUID, mhFadeInterface, 1,
		protocol.WidgetOpenSubOptions{PostScripts: []protocol.WidgetScript{
			{ScriptID: mhFadeScript, Args: scriptArgs},
		}})
	sender.SendString(text, mhFadeMessageUID)
}

func (m *makingHistory) mhSendSceneVars(p *game.Player, on bool) {
	sender := mhSenderOf(p)
	if sender == nil {
		return
	}
	for _, name := range mhSceneVarbits {
		if id, ok := m.rt.gamevalID("varbit", name); ok {
			value := 0
			if on {
				value = 1
			}
			sender.SendVarbit(id, value)
		}
	}
	for _, entry := range mhSceneVarps {
		if id, ok := m.rt.gamevalID("varp", entry.name); ok {
			value := 0
			if on {
				value = entry.value
			}
			sender.SendVarp(id, value)
		}
	}
}

func (m *makingHistory) mhCamera(p *game.Player, move, look [3]int, fast bool) {
	sender := mhSenderOf(p)
	if sender == nil {
		return
	}
	rate := 5
	if fast {
		rate = 100
	}
	motion := protocol.CameraMotionRates(rate, rate, false)
	if move != [3]int{} {
		sender.SendCameraMoveTo(move[0], move[1], move[2], motion)
	}
	if look != [3]int{} {
		sender.SendCameraLookAt(look[0], look[1], look[2], motion)
	}
}

func (m *makingHistory) mhCutAt(p *game.Player, tick int, action func()) {
	if tick == 0 {
		action()
		return
	}
	m.cutScenes.Later(p, tick, func() {
		if m.cutscene[p] && p.IsRegistered() {
			action()
		}
	})
}

// playCutscene plays the scene with these captions;
// cutsceneEnded carries the conversation on.
func (m *makingHistory) playCutscene(p *game.Player, captions []string) bool {
	if m.cutscene[p] {
		return false
	}
	m.cutscene[p] = true
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	// An empty message box the player cannot continue holds
	// the chat through the scene (tick 30).
	m.cutScenes.Hold(p)
	m.mhCutAt(p, 0, func() { m.mhSendFade(p, mhFadeOutArgs, "") })
	m.mhCutAt(p, mhCutStartTick, func() {
		m.cutScenes.Controls(p, true, true)
		m.mhSendSceneVars(p, true)
		m.cutScenes.HideTabs(p)
		if sender := mhSenderOf(p); sender != nil {
			sender.SendPacket(protocol.EncodePlaySong(mhSilenceTrack, protocol.SongFadeDefaults))
			sender.SendJingle(mhOutpostJingle, 0)
		}
	})
	for _, cue := range mhCameraCues {
		cue := cue
		m.mhCutAt(p, cue.tick, func() { m.mhCamera(p, cue.move, cue.look, cue.fast) })
	}
	for order, caption := range mhCaptionTicks {
		order, caption := order, caption
		m.mhCutAt(p, caption[0], func() {
			args := mhFadeClearArgs
			if order == 0 {
				args = mhCaptionFadeInArg
			}
			text := ""
			if caption[1] < len(captions) {
				text = captions[caption[1]]
			}
			m.mhSendFade(p, args, text)
		})
	}
	for _, tick := range mhClearTicks {
		m.mhCutAt(p, tick, func() { m.mhSendFade(p, mhFadeClearArgs, "") })
	}
	m.mhCutAt(p, mhCutLastFade, func() { m.mhSendFade(p, mhFadeOutArgs, "") })
	m.mhCutAt(p, mhCutEndTick, func() { m.finishCutscene(p, false) })
	return true
}

func (m *makingHistory) finishCutscene(p *game.Player, logout bool) {
	if !m.cutscene[p] {
		return
	}
	delete(m.cutscene, p)
	m.cutScenes.Cancel(p)
	if logout {
		return
	}
	m.mhSendSceneVars(p, false)
	m.cutScenes.Controls(p, false, false)
	if sender := mhSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
	m.cutScenes.RestoreTabs(p)
	// Ours: the overlay closes 3 ticks after this fade in;
	// live keeps it until the talk ends (tick 98). The area
	// song is not restored (no area-track seam, named gap).
	m.cutScenes.Fade(p, false)
	m.cutsceneEnded(p)
}

// ---- dialogue actions ----

func (m *makingHistory) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID
	switch {
	case event.Kind != "message" && mhCutsceneSteps[stepID]:
		event.Handled = true
		m.playOpeningCutscene(p, stepID)
	case event.Kind == "message" && stepID == mhDigMessageStep:
		// A message box; the chest comes on its continue
		// (capture ticks 294-315).
		event.Box = &game.NpcDialogueBox{Statement: true}
		event.After = func() {
			if mhHeld(p, mhChestItem) || mhHeld(p, mhJournalItem) ||
				m.hasBit(p, mhBitJournalDone) {
				return
			}
			p81Give(p, mhChestItem, 1)
			m.setTrader(p, mhTraderChest)
		}
	case event.Kind == "message" && stepID == mhChestOpenedStep:
		// A message box; its continue swaps the chest for
		// the journal (tick 340).
		event.Box = &game.NpcDialogueBox{Statement: true}
		event.After = func() {
			if !mhHeld(p, mhChestItem) {
				return
			}
			p81Delete(p, mhChestItem, 1)
			if !mhHeld(p, mhJournalItem) {
				p81Give(p, mhJournalItem, 1)
			}
			m.setTrader(p, mhTraderJournal)
		}
	case stepID == mhReceiveJournalStep:
		// The message box's continue above already swapped
		// the chest for the journal.
		event.Handled = true
	case event.Kind == "message" && mhMessageBoxSteps[stepID]:
		event.Box = &game.NpcDialogueBox{Statement: true}
	case mhReceiveScrollSteps[stepID]:
		event.Handled = true
		if !mhHeld(p, mhScrollItem) {
			// The first-scroll transcript branch already
			// requires a free slot; the lost-scroll recovery
			// branch does not, so drop it rather than lose it.
			if p81FreeSlots(p) < 1 {
				mhDropScroll(p)
			} else {
				p81Give(p, mhScrollItem, 1)
			}
		}
		m.setGhost(p, mhGhostScroll)
	case stepID == mhDropScrollStep:
		event.Handled = true
		mhDropScroll(p)
		m.setGhost(p, mhGhostScroll)
	case stepID == mhFirstJorralLetterStep:
		// Live hands the letter over on the continue past
		// "You've got that right!" (tick 1415).
		event.Handled = true
	case stepID == "FvpA_Y": // receive Jorral's letter
		event.Handled = true
		m.giveJorralLetter(p)
	case stepID == mhReceiveKingLetterStep:
		event.Handled = true
		p81Delete(p, mhJorralLetterItem, 1)
		if !mhHeld(p, mhKingLetterItem) {
			giveReward(p, mhKingLetterItem, 1)
		}
		m.removeKingLathas(p)
		m.setBit(p, mhBitKingSeen)
		m.sendCanonicalProgress(p)
	case stepID == mhGiveKeyPriceStep:
		event.Handled = true
		// The adjacent receive action validates and commits
		// the purchase together.
	case stepID == mhReceiveKeyStep:
		event.Handled = true
		if !m.quest.IsComplete(p) || m.ownsKey(p) {
			return
		}
		if p81FreeSlots(p) < 1 || p.Inventory().GetAmount(mhCoinsItem) < mhKeyPrice {
			return
		}
		before := p.Inventory().GetAmount(mhEnchantedKeyItem)
		p81Give(p, mhEnchantedKeyItem, 1)
		if p.Inventory().GetAmount(mhEnchantedKeyItem) == before+1 {
			p81Delete(p, mhCoinsItem, mhKeyPrice)
		}
	case stepID == mhMelinaTakesAmuletStep:
		event.Handled = true
		p81Delete(p, mhSapphireAmulet, 1)
		m.setGhost(p, mhGhostAmulet)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(mhVarbitMelinaPresent, 1)
		}
	case stepID == mhDroalakFadesStep:
		event.Handled = true
		m.setBit(p, mhBitDroalakGone)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(mhVarbitDroalakPresent, 1)
		}
	case stepID == mhCompleteStep:
		event.Handled = true
		event.End = true
		p81Delete(p, mhKingLetterItem, 1)
		m.removeKingLathas(p)
		if !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
		// The outpost becomes the museum (native objloc
		// switch, set at the finale's fade in).
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(mhVarbitMuseum, 1)
			sender.SendVarbit(mhVarbitEnchantedKey, 1)
		}
	case mhWrongAnswerSteps[stepID]:
		event.Handled = true
		event.End = true
		// Dron's insult straight after the pick, and the
		// talk ends there: the player talks to him again for
		// another go (capture ticks 738-742, 791-794).
		m.afterDialogue(p, func() {
			if !m.quest.IsComplete(p) {
				m.playVariant(p, mhDronNPC, "talking-to-dron-if-the-player-chooses-the-wrong-option")
			}
		}, 50)
	}
}

// lendKey: Erin lends the key on the continue past "Why
// not. I can't use it anyway." (capture tick 239). A key
// lost before the journal is handed in comes back from
// "Ask about the outpost" on a later talk (Quest Helper's
// key tooltip; no capture shows it).
func (m *makingHistory) lendKey(p *game.Player) {
	if m.quest.IsComplete(p) || m.hasBit(p, mhBitJournalDone) {
		return
	}
	if m.ownsKey(p) {
		m.setTrader(p, mhTraderKey)
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need more inventory space to take the key.") // ours: no source has it
		return
	}
	p81Give(p, mhEnchantedKeyItem, 1)
	m.setTrader(p, mhTraderKey)
}

func (m *makingHistory) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !mhSilverMerchantNPCs[event.NPCID] || !mhAskOutpostPattern.MatchString(event.Option) {
		return
	}
	p := event.Player
	if m.trader(p) < mhTraderKey || m.ownsKey(p) {
		return
	}
	m.lendKey(p)
}

// handleDialogueLine: progress moves on the continue past
// its line, as live sends it: Blanin's last line (tick
// 611), Dron's "You would." (864), Droalak's amulet
// request (1305), Jorral's journal, Dron and scroll
// hand-ins (1393, 1405, 1408) and the letter after
// "You've got that right!" (1415).
func (m *makingHistory) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	switch {
	case npcID == mhJorralNPC:
		switch {
		case text == "Interesting." && m.journalDue(p):
			event.After = func() {
				p81Delete(p, mhJournalItem, 1)
				m.setBit(p, mhBitJournalDone)
				m.sendPathVarbits(p)
			}
		case text == mhPauseLine && m.paused[p] != nil:
			event.After = func() {
				tail := m.paused[p]
				delete(m.paused, p)
				m.pauseThenPlay(p, nil, tail)
			}
		case strings.HasPrefix(text, "It seems you're lucky he didn't beat you up!") && m.warriorDue(p):
			event.After = func() {
				m.setBit(p, mhBitWarrDone)
				m.sendPathVarbits(p)
			}
		case strings.HasPrefix(text, "Very interesting. So there was a great battle") && m.scrollDue(p):
			event.After = func() {
				p81Delete(p, mhScrollItem, 1)
				m.setBit(p, mhBitScrollDone)
				m.sendPathVarbits(p)
			}
		case strings.HasPrefix(text, "It all makes sense now"):
			m.setBit(p, mhBitFullStory)
		case text == "You've got that right!":
			event.After = func() { m.giveJorralLetter(p) }
		case text == mhFinalePauseLine && mhHeld(p, mhKingLetterItem) && !m.quest.IsComplete(p):
			event.After = func() {
				m.pauseThenPlay(p, func() {
					if sender := p81SenderOf(p); sender != nil {
						sender.SendVarbit(mhVarbitMuseum, 1)
					}
				}, m.finaleTail())
			}
		}
	case mhSilverMerchantNPCs[npcID] && strings.HasPrefix(text, "Why not. I can't use it anyway."):
		event.After = func() { m.lendKey(p) }
	case npcID == mhDronNPC && text == "You would.":
		event.After = func() { m.setWarr(p, mhWarrQuiz) }
	case npcID == mhBlaninNPC && strings.HasPrefix(text, "I know this sounds strange"):
		event.After = func() { m.setWarr(p, mhWarrBriefed) }
	case mhDroalakNPCs[npcID] && strings.HasPrefix(text, "OK, well perhaps you could give her a strung sapphire amulet"):
		event.After = func() { m.setGhost(p, mhGhostAsked) }
	case mhKingLathasNPCs[npcID] && strings.HasPrefix(text, "Very well, take another."):
		if !mhHeld(p, mhKingLetterItem) {
			giveReward(p, mhKingLetterItem, 1)
		}
		m.removeKingLathas(p)
		m.setBit(p, mhBitKingSeen)
		m.sendCanonicalProgress(p)
	}
}

// fillTranscriptBlanks fills the wiki's "[player name]"
// blank (as Forsaken Tower's filler does).
func (m *makingHistory) fillTranscriptBlanks(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	npcID := event.NPCID
	ours := npcID == mhJorralNPC || npcID == mhDronNPC || npcID == mhBlaninNPC ||
		mhSilverMerchantNPCs[npcID] || mhKingLathasNPCs[npcID] ||
		mhDroalakNPCs[npcID] || mhMelinaNPCs[npcID]
	if !ours {
		return
	}
	if strings.Contains(event.Text, "[player name]") {
		event.Text = mhPlayerNamePattern.ReplaceAllString(event.Text, event.Player.GetDisplayName())
	}
}

// ---- gameplay interactions ----

func (m *makingHistory) playKeyVariant(p *game.Player, mode *mhKeyMode, variant string) {
	m.modes[p] = mode
	defer delete(m.modes, p)
	m.playVariant(p, mhJorralNPC, variant)
}

// playKeyDetail: one of the "finding the chest"
// conditions on its own: the chest and journal boxes
// continue after a click, and the variant's later
// conditions (talking to Jorral or Erin with the journal)
// must not run on from them.
func (m *makingHistory) playKeyDetail(p *game.Player, why string) {
	id := mhKeyDetailConditions[why]
	m.rt.startTranscriptSelect(p, mhJorralNPC, mhPage, mhKeyFindingVariant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.ID == id {
					return step.Steps
				}
			}
			return nil
		})
}

func (m *makingHistory) handleFeel(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil || !mhHeld(p, mhEnchantedKeyItem) {
		return false
	}
	if m.quest.GetStage(p) < mhStageStarted || m.quest.IsComplete(p) {
		return false
	}
	event.Handled = true
	switch {
	case m.hasBit(p, mhBitJournalDone) && !mhHeld(p, mhJournalItem):
		m.playKeyDetail(p, "delivered")
	case mhHeld(p, mhJournalItem):
		m.playKeyDetail(p, "journal")
	case m.trader(p) >= mhTraderChest && !m.hasBit(p, mhBitJournalDone):
		m.playKeyDetail(p, "chest")
	default:
		distance := mhDigDistance(p)
		last := p81Attr(p, mhKeyLastAttr)
		if p.GetAttribute(mhKeyLastAttr) != nil && last >= 0 {
			m.playKeyVariant(p, &mhKeyMode{kind: "relative", distance: distance, last: last},
				mhKeyRelativeVariant)
		} else {
			m.playKeyVariant(p, &mhKeyMode{kind: "absolute", distance: distance},
				mhKeyAbsoluteVariant)
		}
		p.SetAttribute(mhKeyLastAttr, distance)
	}
	return true
}

func (m *makingHistory) handleDig(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil || m.quest.GetStage(p) < mhStageStarted || m.quest.IsComplete(p) {
		return false
	}
	if !mhAtDigSpot(p) || !mhHeld(p, mhEnchantedKeyItem) {
		return false
	}
	event.Handled = true
	switch {
	case m.hasBit(p, mhBitJournalDone) && !mhHeld(p, mhJournalItem):
		m.playKeyDetail(p, "delivered")
	case mhHeld(p, mhJournalItem):
		m.playKeyDetail(p, "journal")
	case mhHeld(p, mhChestItem):
		m.playKeyDetail(p, "chest")
	case p81FreeSlots(p) < 1:
		p.SendMessage("You need more inventory space to dig up the chest.")
	default:
		m.playKeyDetail(p, "dig")
	}
	return true
}

func (m *makingHistory) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	first, second := event.UsedItemID, event.UsedWithItemID
	keyOnChest := (first == mhEnchantedKeyItem && second == mhChestItem) ||
		(first == mhChestItem && second == mhEnchantedKeyItem)
	if !keyOnChest {
		return
	}
	p := event.Player
	event.Handled = true
	if m.quest.GetStage(p) < mhStageStarted || m.quest.IsComplete(p) {
		return
	}
	if m.hasBit(p, mhBitJournalDone) {
		p.SendMessage("You've already delivered the journal.")
		return
	}
	if mhHeld(p, mhJournalItem) {
		p.SendMessage("You already have the journal.")
		return
	}
	m.playKeyDetail(p, "open")
}

func (m *makingHistory) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event.ItemID != mhSapphireAmulet || !mhMelinaNPCs[event.NpcID] {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) < mhStageStarted || m.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	m.playGhostVariant(p, mhMelinaNPC, "talking-to-droalak-talking-to-melina")
}

func (m *makingHistory) playDroalak(p *game.Player) {
	variant := "talking-to-droalak-talking-to-droalak-again"
	switch {
	case m.quest.IsComplete(p):
		variant = "post-quest-dialogue-talking-to-drolak"
	case m.ghost(p) < mhGhostAmulet:
		variant = "talking-to-droalak"
	}
	m.playGhostVariant(p, mhDroalakNPC, variant)
}

func (m *makingHistory) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	ghostNpc := mhDroalakNPCs[npcID] || mhMelinaNPCs[npcID]
	if ghostNpc {
		// The Port Phasmatys multi-NPCs can resolve to a
		// nameless parent whose actions are empty; keep
		// owning them on the Talk-to slot (slot 1).
		if event.ClickType != 1 {
			return false
		}
	} else if !strings.EqualFold(p81NpcOptionOf(event), "talk-to") {
		return false
	}
	if m.quest.GetStage(p) < mhStageStarted {
		return false
	}
	switch {
	case npcID == mhJorralNPC:
		if m.quest.IsComplete(p) || m.otherQuestNeedsJorral(p) || !m.handInDue(p) {
			return false
		}
		event.Handled = true
		m.playHandIn(p)
		return true
	case npcID == mhDronNPC:
		event.Handled = true
		switch {
		case m.quest.IsComplete(p):
			m.rt.startTranscript(p, mhDronNPC, mhDronPage,
				"standard-dialogue-after-making-history", event.NPC)
		case m.warr(p) <= mhWarrNone:
			m.playVariant(p, mhDronNPC, "talking-to-dron")
		default:
			m.playDronQuiz(p)
		}
		return true
	case mhDroalakNPCs[npcID]:
		// Post-quest without the amulet the generic
		// "Droalak" page has the right speech.
		if m.quest.IsComplete(p) && !mhWearingGhostspeak(p) {
			return false
		}
		event.Handled = true
		m.playDroalak(p)
		return true
	case mhMelinaNPCs[npcID]:
		event.Handled = true
		m.playGhostVariant(p, mhMelinaNPC, "talking-to-droalak-talking-to-melina")
		return true
	}
	return false
}

// ---- journal and rewards ----

func (m *makingHistory) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= mhStageComplete {
		return []string{
			"<str>Jorral asked me to uncover the history of the outpost so</str>",
			"<str>that King Lathas would not tear it down.</str>",
			"<str>I recovered Drozal's journal and Droalak's scroll, and</str>",
			"<str>learned the rest of the story from Dron.</str>",
			"<str>King Lathas has agreed to leave the outpost alone and</str>",
			"<str>Jorral will turn it into a museum.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= mhStageStarted {
		lines := []string{
			"Jorral has asked me to uncover the history of the outpost",
			"so that King Lathas will not tear it down.",
			"",
		}
		switch trader := m.trader(p); {
		case trader <= mhTraderNone:
			lines = append(lines, "I should ask Erin, the silver merchant in East Ardougne, about his great grandfather.")
		case trader == mhTraderKey:
			lines = append(lines, "Erin lent me an enchanted key. I should find the buried chest north of Castle Wars.")
		case trader == mhTraderChest:
			lines = append(lines, "I dug up a chest. I should open it with the enchanted key.")
		case !m.hasBit(p, mhBitJournalDone):
			lines = append(lines, "I found a journal. I should show it to Jorral.")
		default:
			lines = append(lines, "<str>I have shown the journal to Jorral.</str>")
		}
		switch ghost := m.ghost(p); {
		case ghost <= mhGhostNone:
			lines = append(lines, "I should find Droalak, the ghost in Port Phasmatys, and ask about the outpost.")
		case ghost == mhGhostAsked:
			lines = append(lines, "Droalak wants me to give Melina a strung sapphire amulet.")
		case ghost == mhGhostAmulet:
			lines = append(lines, "I have given Melina the amulet. I should get the scroll from Droalak.")
		case !m.hasBit(p, mhBitScrollDone):
			lines = append(lines, "I have Droalak's scroll. I should take it to Jorral.")
		default:
			lines = append(lines, "<str>I have given Droalak's scroll to Jorral.</str>")
		}
		switch warr := m.warr(p); {
		case warr <= mhWarrNone:
			lines = append(lines, "I should speak to Blanin in Rellekka about his brother Dron.")
		case warr == mhWarrBriefed:
			lines = append(lines, "Blanin told me about Dron. I should answer Dron's questions.")
		case !m.hasBit(p, mhBitWarrDone):
			lines = append(lines, "I have Dron's account of the battle. I should tell Jorral.")
		default:
			lines = append(lines, "<str>I have told Jorral what Dron knew.</str>")
		}
		if m.hasBit(p, mhBitFullStory) {
			switch {
			case m.hasBit(p, mhBitKingSeen):
				lines = append(lines, "I should ask King Lathas for another letter for Jorral.")
			case mhHeld(p, mhKingLetterItem):
				lines = append(lines, "I should take King Lathas's letter back to Jorral.")
			case mhHeld(p, mhJorralLetterItem):
				lines = append(lines, "I should deliver Jorral's letter to King Lathas at Ardougne Castle.")
			default:
				lines = append(lines, "I should ask Jorral for another letter for King Lathas.")
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by talking to <col=800000>Jorral</col> at the",
		"<col=800000>Outpost</col> north-west of Ardougne.",
	}
}

func (m *makingHistory) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	// registerQuest adds one coin for RewardItemID; top the
	// reward up to 750.
	giveReward(p, mhCoinsItem, 749)
	p.Skills().AddExperiences(game.SkillCrafting, 1000)
	p.Skills().AddExperiences(game.SkillPrayer, 1000)
	// Quest Helper advertises the enchanted key as a reward
	// item. The key is Erin's, so it is only handed over
	// when the player does not hold one; a full bag drops
	// it at the reward location, like the runtime's own
	// reward item.
	if !m.ownsKey(p) {
		giveReward(p, mhEnchantedKeyItem, 1)
	}
}

func (m *makingHistory) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	m.rt.refreshQuestList(p, false)
	m.sendProgressVarbits(p)
	m.sendCanonicalProgress(p)
	m.ensureKingLathas(p)
}

func (m *makingHistory) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	m.removeKingLathas(p)
	m.finishCutscene(p, true)
	delete(m.pending, p)
	delete(m.paused, p)
}

func registerMakingHistory(rt *runtime, api *plugins.Api) *makingHistory {
	m := &makingHistory{
		rt: rt, api: api,
		modes:    map[*game.Player]*mhKeyMode{},
		king:     map[*game.Player]*game.NPC{},
		paused:   map[*game.Player][]definition.DialogueStep{},
		pending:  map[*game.Player]*mhCutsceneTail{},
		cutscene: map[*game.Player]bool{},
	}
	m.fade = NewQuestScenes(api, SceneOptions{})
	m.cutScenes = NewQuestScenes(api, SceneOptions{})

	api.PersistAttribute(mhTraderAttr)
	api.PersistAttribute(mhGhostAttr)
	api.PersistAttribute(mhWarrAttr)
	api.PersistAttribute(mhBitsAttr)
	api.PersistAttribute(mhKeyLastAttr)

	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "making_history",
		Name:            mhPage,
		VarpID:          mhVarp,
		HasVarp:         true,
		VarbitID:        mhVarbitProgress,
		HasVarbit:       true,
		StartedValue:    intPtr(mhStageStarted),
		CompletionValue: intPtr(mhStageComplete),
		// Keep the durable 1/2 stage values (existing saves)
		// but send the cache's canonical 1..4 progress
		// values. The mapping is player-aware: the login
		// bootstrap re-sends every quest's wire value after
		// the login hooks, so a stage-only mapping would
		// replay 1 over the letter steps 2/3.
		VarbitValue: func(stage int, p *game.Player) int {
			if p != nil {
				return m.canonicalProgressValue(p)
			}
			if stage >= mhStageComplete {
				return mhWireComplete
			}
			if stage >= mhStageStarted {
				return mhWireStarted
			}
			return 0
		},
		QuestPoints: 3,
		// The scroll's lines and model as live shows them
		// (capture tick 1529).
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 1000, Label: "Prayer"},
			{SkillID: game.SkillCrafting, Amount: 1000, Label: "Crafting"},
		},
		RewardItemID:    intPtr(mhCoinsItem),
		RewardItemLabel: "750 Coins",
		OtherRewards:    []string{"The Enchanted Key"},
		ScrollItemID:    intPtr(mhEnchantedKeyItem),
		BuildJournal:    m.buildJournal,
		OnReward:        m.grantReward,
	})

	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:line", m.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:line", m.fillTranscriptBlanks)
	api.OnCustomEvent("npc-dialogue:choice", m.handleDialogueChoice)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.handleNpcInteraction,
	})
	api.OnItemActionNamed("Enchanted key", map[string]plugins.ItemActionHandler{
		"Feel": m.handleFeel,
	}, nil)
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": m.handleDig,
	}, nil)
	api.OnItemOnItem(m.handleItemOnItem, nil)
	api.OnItemOnNpc(m.handleItemOnNpc, nil)
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(m.handleLogout)
	return m
}
