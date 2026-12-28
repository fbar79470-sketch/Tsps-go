package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Murder Mystery (MurderMystery.Quest.js, 611 lines,
// members). The words come from the "Murder Mystery"
// transcript page; this plugin supplies the guard /
// suspect / poison-salesman variant selector, the start
// hook, the prose-condition answers, the physical
// evidence gathering (smashed window, barrels, flour,
// flypaper), the flour / flypaper fingerprint recipes,
// the poison salesman proof and the guard's completion
// action.
//
// Stages (varp 192): 0 not started, 1 started, 2
// complete. Extra state is kept in player attributes
// (murderer, poison proof, evidence flags) because the
// wiki's 193/194/195 varps are not read by this runtime.
//
// The crime-scene criminal's dagger and pungent pot come
// from the static ground spawns (ground-items.json).
// Gaps (upstream's own): the drain/gate investigate-prose
// is reduced to the wiki's clue messages; the guard dog
// itself has no dialogue.

const (
	murderPage            = "Murder Mystery"
	murderVarp            = 192
	murdererVarp          = 195
	murderStageStarted    = 1
	murderStageComplete   = 2
	murderStartHook       = "quest:murder-mystery:start"
	murderCompleteAction  = "uvOs6C"
	murderEvidenceAttr    = "quest.murder_mystery.evidence"
	murderPoisonAttr      = "quest.murder_mystery.poison"
	murdererAttr          = "quest.murder_mystery.murderer"
	murderPoisonSalesmanQ = 1
	murderPoisonMurdererQ = 2
	murderPoisonChecked   = 3
	murderEvidenceThread  = 1 << 1
	murderEvidencePrints  = 1 << 2

	// npc-spawns.json spawns the mansion family and one
	// guard under ids the identifiers dump does not name;
	// 4220-4225 are the same characters' older ids.
	murderGuardMansionID = 6194
	murderGuardID        = 4218 // GUARD_61
	murderGossipID       = 4219
	murderPoisonSellerID = 4227
	murderDonovanID      = 4212
	murderPierreID       = 4213
	murderHobbesID       = 4214
	murderLouisaID       = 4215
	murderMaryID         = 4216
	murderStanfordID     = 4217

	murderPotItemID        = 1931
	murderPotOfFlourItemID = 1933
	murderFlypaperItemID   = 1811
	murderDaggerItemID     = 1813
	murderDustedDaggerID   = 1814
	murderUnknownPrintID   = 1822
	murderKillersPrintID   = 1815

	murderFlourBarrelObjectID   = 26122 // BARREL_OF_FLOUR_2
	murderFlypaperSacksObjectID = 2663  // SACKS_6
)

// murderSmashedWindowIDs: the murder-room smashed window
// on the map is 26123, unnamed in the dump.
var murderSmashedWindowIDs = map[int]bool{
	26110: true, 26111: true, 26112: true, 26123: true,
}

var murderSturdyGateIDs = map[int]bool{2664: true, 2665: true}

type murderSuspect struct {
	id           int
	name         string
	npcID        int
	original     int
	dusted       int
	print        int
	thread       int
	barrelIDs    [2]int
	poisonLocID  int
	poisonTarget string
	alibiEnd     string
}

// murderSuspects transcribes MURDERERS: the cache has two
// placements of every suspect barrel; both are named and
// searched.
var murderSuspects = []murderSuspect{
	{1, "Anna", 4220, 1796, 1797, 1816, 1809, [2]int{2656, 25723}, 26120, "compost heap",
		"kill off some of the wildlife living in it."},
	{2, "Bob", 4221, 1798, 1799, 1817, 1808, [2]int{2657, 25724}, 26121, "beehive",
		"I decided I would deal with it myself. So I did."},
	{3, "Carol", 4222, 1800, 1801, 1818, 1808, [2]int{2658, 25725}, 2652, "drain",
		"I felt I had to do it myself."},
	{4, "David", 4223, 1802, 1803, 1819, 1809, [2]int{2659, 25726}, 26109, "spiders' nest",
		"fire the whole workshy lot of them!"},
	{5, "Elizabeth", 4224, 1804, 1805, 1820, 1810, [2]int{2660, 25727}, 2654, "fountain",
		"Doesn't everyone?"},
	{6, "Frank", 4225, 1806, 1807, 1821, 1810, [2]int{2661, 25728}, 2655, "family crest",
		"It's cleaned up a bit now."},
}

// murderEvidenceItemIDs: evidence confiscated from the
// inventory at completion.
var murderEvidenceItemIDs = []int{
	1813, 1814, // criminal's dagger (+ dusted)
	1808, 1809, 1810, // criminal's thread x3
	1822, 1815, // unknown / killer's print
	1816, 1817, 1818, 1819, 1820, 1821, // suspects' prints
	1796, 1797, 1798, 1799, 1800, 1801,
	1802, 1803, 1804, 1805, 1806, 1807, // silver belongings (+ dusted)
	1812, 1811, // pungent pot, flypaper
}

// murderMansionNPCIDs: the mansion family/guard spawn
// under these cache ids, which npc-dialogue-index lacks.
var murderMansionNPCIDs = map[int]bool{
	6194: true, 6195: true, 6196: true, 6197: true,
	6198: true, 6199: true, 6200: true,
}

// murderSpeakerFragment: Murder Mystery page -> the
// variant name fragment for each speaker.
var murderSpeakerFragment = map[int]string{
	4220: "anna", 4221: "bob", 4222: "carol", 4223: "david",
	968: "david", 4224: "elizabeth", 4225: "frank",
	6195: "anna", 6196: "bob", 6197: "carol",
	6198: "david", 6199: "elizabeth", 6200: "frank",
	murderGossipID: "gossip", murderDonovanID: "donovan",
	murderPierreID: "pierre", murderHobbesID: "hobbes",
	murderLouisaID: "louisa", murderMaryID: "mary",
	murderStanfordID: "stanford",
}

var murderFamilyIDs = map[int]bool{
	4220: true, 4222: true, 4224: true, murderMaryID: true,
	6195: true, 6197: true, 6199: true,
}

var murderMenIDs = map[int]bool{
	4221: true, 4223: true, 968: true, 4225: true,
	6196: true, 6198: true, 6200: true,
}

var murderServantsWithBefore = map[int]bool{
	murderDonovanID: true, murderPierreID: true,
	murderHobbesID: true, murderLouisaID: true,
	murderStanfordID: true,
}

type murderMystery struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func murderIsGuard(npcID int) bool {
	return npcID == murderGuardID || npcID == murderGuardMansionID
}

func (m *murderMystery) murdererOf(p *game.Player) murderSuspect {
	id := p81Attr(p, murdererAttr)
	if id < 1 || id > len(murderSuspects) {
		id = 1
	}
	return murderSuspects[id-1]
}

func (m *murderMystery) setEvidence(p *game.Player, flag int) {
	p.SetAttribute(murderEvidenceAttr, p81Attr(p, murderEvidenceAttr)|flag)
}

func (m *murderMystery) sendMurdererVarp(p *game.Player) {
	id := p81Attr(p, murdererAttr)
	if id < 1 || id > len(murderSuspects) {
		id = 0
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarp(murdererVarp, id)
	}
}

// The physical evidence the all-evidence hand-in needs,
// not just the durable flags. The wiki says the silver
// belonging, dagger and pot can be dropped once the
// prints match, so only the thread and the killer's
// print are shown to the guard.
func (m *murderMystery) hasHandInEvidence(p *game.Player) bool {
	return p81Has(p, m.murdererOf(p).thread, 1) &&
		p81Has(p, murderKillersPrintID, 1)
}

func (m *murderMystery) conclusiveEvidence(p *game.Player) bool {
	evidence := p81Attr(p, murderEvidenceAttr)
	return evidence&murderEvidenceThread != 0 &&
		evidence&murderEvidencePrints != 0 &&
		p81Attr(p, murderPoisonAttr) >= murderPoisonChecked
}

func murderJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= murderStageComplete {
		return []string{
			"<str>I gathered three independent pieces of evidence.</str>",
			"<str>I identified Lord Sinclair's murderer.</str>",
			"<col=ff0000>Quest complete!</col>",
		}
	}
	if stage < murderStageStarted {
		return []string{
			"I can start this quest by speaking to a",
			"<col=800000>guard<col=000080> outside the Sinclair Mansion.",
		}
	}
	evidence := p81Attr(p, murderEvidenceAttr)
	threadLine := "I should investigate the broken study window."
	if evidence&murderEvidenceThread != 0 {
		threadLine = "<str>I found coloured thread at the broken window.</str>"
	}
	printLine := "I should compare fingerprints from the dagger and silver belongings."
	if evidence&murderEvidencePrints != 0 {
		printLine = "<str>I matched a family member's prints to the dagger.</str>"
	}
	poisonLine := "I should ask the poison salesman and inspect where each suspect used poison."
	if p81Attr(p, murderPoisonAttr) >= murderPoisonChecked {
		poisonLine = "<str>I proved one family member lied about using poison.</str>"
	}
	return []string{
		"The guards asked me to investigate Lord Sinclair's murder.",
		threadLine, printLine, poisonLine,
		"When all three clues agree, I should report to the guard.",
	}
}

func murderReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCrafting, 1406)
	for _, itemID := range murderEvidenceItemIDs {
		if amount := p.Inventory().GetAmount(itemID); amount > 0 {
			p.Inventory().DeleteNumber(itemID, amount)
		}
	}
	// registerQuest adds the rewardItemId coin; top the
	// stack up to 2,000. forceAdd merges into a coin
	// stack or drops the overflow on a full bag.
	giveReward(p, coinsItemID, 1999)
}

func (m *murderMystery) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := m.quest.GetStage(p)
	variant := m.variantFor(p, npcID, stage)
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariant(variant)
}

func (m *murderMystery) variantFor(p *game.Player, npcID, stage int) string {
	if murderIsGuard(npcID) {
		if stage >= murderStageComplete {
			return "post-quest-talking-to-the-guard-after-the-quest"
		}
		if stage == 0 {
			return "getting-started-talking-to-guard"
		}
		if m.conclusiveEvidence(p) && m.hasHandInEvidence(p) {
			return "presenting-the-evidence-talking-to-the-guard-with-all-evidence"
		}
		// Proof, not just progress: the salesman or a
		// suspect's claim is not evidence. Banked or
		// dropped evidence also belongs here; the guard
		// cannot take what is absent.
		if m.conclusiveEvidence(p) || p81Attr(p, murderEvidenceAttr) != 0 ||
			p81Attr(p, murderPoisonAttr) >= murderPoisonChecked {
			return "presenting-the-evidence-talking-to-the-guard-with-some-but-not-all-evidence"
		}
		return "getting-started-talking-to-the-guard-after-starting-the-quest"
	}
	if npcID == murderPoisonSellerID {
		if stage == murderStageStarted {
			return "visiting-the-poison-salesman-talking-to-the-poison-salesman"
		}
		if stage >= murderStageComplete {
			return "post-quest-talking-to-the-poison-salesman-after-the-quest"
		}
		return ""
	}
	fragment, ok := murderSpeakerFragment[npcID]
	if !ok {
		return ""
	}
	if stage == murderStageStarted {
		// Once the salesman has named the buyers everyone
		// gets the "why the poison" menu; only the family
		// have that exact question (Gossip has neither).
		if npcID != murderGossipID &&
			p81Attr(p, murderPoisonAttr) >= murderPoisonSalesmanQ {
			return "visiting-the-poison-salesman-talking-to-" + fragment + "-after-learning-about-the-poison"
		}
		return "questioning-the-inhabitants-talking-to-" + fragment
	}
	if stage >= murderStageComplete {
		if npcID == murderGossipID {
			return "post-quest-talking-to-gossip-after-the-quest"
		}
		if npcID == murderPierreID {
			return "" // no post-quest transcript variant
		}
		return "post-quest-talking-to-" + fragment + "-after-the-quest"
	}
	// Not started: only some NPCs have a "before
	// starting" snub variant.
	if murderServantsWithBefore[npcID] {
		return "before-starting-talking-to-" + fragment
	}
	if murderFamilyIDs[npcID] {
		return "before-starting-talking-to-anna-carol-mary-or-elizabeth"
	}
	if murderMenIDs[npcID] {
		return "before-starting-talking-to-frank-david-or-bob"
	}
	return ""
}

// The mansion family and the inside guard are spawned as
// cache ids 6194-6200, which npc-dialogue-index.json
// does not list. Their cache names are empty, so the
// generic name fallback cannot reach the "Murder
// Mystery" page either. Play the same transcript variant
// explicitly for those spawned ids. The poison salesman
// is played directly too, as upstream.
func (m *murderMystery) handleTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if action := p81NpcOptionOf(event); action != "" && action != "Talk-to" {
		return false
	}
	p, npcID := event.Player, event.NpcID
	if murderMansionNPCIDs[npcID] {
		variant := m.variantFor(p, npcID, m.quest.GetStage(p))
		if variant == "" {
			return false
		}
		return m.rt.startTranscript(p, npcID, murderPage, variant, event.NPC)
	}
	if npcID == murderPoisonSellerID && m.quest.GetStage(p) == murderStageStarted {
		return m.rt.startTranscript(p, npcID, murderPage,
			m.variantFor(p, npcID, m.quest.GetStage(p)), event.NPC)
	}
	return false
}

func (m *murderMystery) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID := event.Player, event.NpcID
	if !murderIsGuard(npcID) && murderSpeakerFragment[npcID] == "" &&
		npcID != murderPoisonSellerID {
		return nil
	}
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "criminal's thread is red") {
		return p81Answer(m.murdererOf(p).thread == 1808)
	}
	if strings.Contains(value, "thread isn't red") {
		return p81Answer(m.murdererOf(p).thread != 1808)
	}
	if strings.Contains(value, "full inventory") {
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	}
	// The guard's evidence menu: each option is only
	// shown when that clue is held.
	if strings.HasPrefix(value, "if the player has the thread evidence") {
		return p81Answer(p81Attr(p, murderEvidenceAttr)&murderEvidenceThread != 0)
	}
	if strings.HasPrefix(value, "if the player has poison evidence") {
		return p81Answer(p81Attr(p, murderPoisonAttr) >= murderPoisonChecked)
	}
	if strings.HasPrefix(value, "if the player has fingerprint evidence") {
		return p81Answer(p81Attr(p, murderEvidenceAttr)&murderEvidencePrints != 0)
	}
	// The guard's per-suspect tellings; without this the
	// first unanswered one wins.
	for _, suspect := range murderSuspects {
		if strings.HasPrefix(value,
			"if "+strings.ToLower(suspect.name)+" is the murderer") {
			return p81Answer(m.murdererOf(p).name == suspect.name)
		}
	}
	return nil
}

// Deterministic per-account culprit (the wiki picks one
// at random per player).
func murderPickMurderer(p *game.Player) int {
	name := strings.ToLower(p.Username)
	var hash int32
	for _, r := range name {
		hash = hash*31 + r
	}
	abs := int64(hash)
	if abs < 0 {
		abs = -abs
	}
	return int(abs%int64(len(murderSuspects))) + 1
}

func (m *murderMystery) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !murderIsGuard(event.NPCID) || event.Hook != murderStartHook {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) != 0 {
		return
	}
	p.SetAttribute(murdererAttr, murderPickMurderer(p))
	p.SetAttribute(murderPoisonAttr, 0)
	p.SetAttribute(murderEvidenceAttr, 0)
	m.quest.SetStage(p, murderStageStarted)
	m.sendMurdererVarp(p)
}

func (m *murderMystery) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !murderIsGuard(event.NPCID) || event.StepID != murderCompleteAction {
		return
	}
	p := event.Player
	if m.quest.IsComplete(p) {
		return
	}
	if !m.hasHandInEvidence(p) {
		p.SendMessage("You need to bring all the evidence to the guard before handing it over.")
		return
	}
	p.SetAttribute(murdererAttr, 0)
	p.SetAttribute(murderPoisonAttr, 0)
	p.SetAttribute(murderEvidenceAttr, 0)
	m.sendMurdererVarp(p)
	m.quest.Complete(p, CompleteOptions{})
}

func (m *murderMystery) investigationBlocked(p *game.Player) bool {
	if m.quest.GetStage(p) != murderStageStarted {
		p.SendMessage("You need the guard's permission to investigate.")
		return true
	}
	return false
}

func (m *murderMystery) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID := event.Player, event.ObjectID
	switch {
	case murderSmashedWindowIDs[objectID]:
		m.handleWindow(event, p)
	case objectID == murderFlourBarrelObjectID:
		if m.investigationBlocked(p) {
			return
		}
		if !p81Has(p, murderPotItemID, 1) {
			p.SendMessage("You need an empty pot to hold the flour.")
			event.Handled = true
			return
		}
		p81Delete(p, murderPotItemID, 1)
		p81Give(p, murderPotOfFlourItemID, 1)
		p.SendMessage("You fill the pot with finely sifted flour.")
		event.Handled = true
	case objectID == murderFlypaperSacksObjectID:
		if m.investigationBlocked(p) {
			return
		}
		if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory slot.")
			event.Handled = true
			return
		}
		p81Give(p, murderFlypaperItemID, 1)
		p.SendMessage("You take a piece of sticky flypaper.")
		event.Handled = true
	case murderSturdyGateIDs[objectID]:
		// The sturdy wooden gate is the guard-dog clue:
		// no intruder could pass the dog.
		if m.quest.GetStage(p) != murderStageStarted {
			p.SendMessage("I need the guards' permission to do that.")
			event.Handled = true
			return
		}
		p.SendMessage("As you approach the gate the guard dog starts barking loudly at you. There is no way an intruder could have committed the murder. It must have been someone the dog knew to get past it quietly.")
		event.Handled = true
	default:
		for _, suspect := range murderSuspects {
			if objectID == suspect.barrelIDs[0] || objectID == suspect.barrelIDs[1] {
				m.handleBarrel(event, p, suspect)
				return
			}
			if objectID == suspect.poisonLocID {
				m.handlePoisonLocation(event, p, suspect)
				return
			}
		}
	}
}

// Coloured thread is caught on the smashed study window.
func (m *murderMystery) handleWindow(event *plugins.ObjectInteractionEvent, p *game.Player) {
	if m.investigationBlocked(p) {
		return
	}
	if p81OptionOf(event) == "break" {
		p.SendMessage("You don't want to damage evidence!")
		event.Handled = true
		return
	}
	thread := m.murdererOf(p).thread
	if !p81Has(p, thread, 1) {
		if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory slot.")
			event.Handled = true
			return
		}
		p81Give(p, thread, 1)
	}
	m.setEvidence(p, murderEvidenceThread)
	p.SendMessage("You take coloured thread caught on a nail in the smashed window.")
	event.Handled = true
}

// Each suspect's barrel hides a silver belonging.
func (m *murderMystery) handleBarrel(event *plugins.ObjectInteractionEvent, p *game.Player, suspect murderSuspect) {
	if m.investigationBlocked(p) {
		return
	}
	if p81Has(p, suspect.original, 1) || p81Has(p, suspect.dusted, 1) ||
		p81Has(p, suspect.print, 1) {
		p.SendMessage("You already took " + suspect.name + "'s silver belonging.")
		event.Handled = true
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory slot.")
		event.Handled = true
		return
	}
	p81Give(p, suspect.original, 1)
	p.SendMessage("You find " + suspect.name + "'s silver belonging in the barrel.")
	event.Handled = true
}

func (m *murderMystery) handlePoisonLocation(event *plugins.ObjectInteractionEvent, p *game.Player, suspect murderSuspect) {
	if m.investigationBlocked(p) {
		return
	}
	if p81Attr(p, murderPoisonAttr) < murderPoisonMurdererQ {
		p.SendMessage("It is the Sinclair " + suspect.poisonTarget + ".")
		event.Handled = true
		return
	}
	if p81Attr(p, murdererAttr) == suspect.id {
		p.SetAttribute(murderPoisonAttr, murderPoisonChecked)
		p.SendMessage("The " + suspect.poisonTarget + " is untouched. " +
			suspect.name + " lied about using poison here.")
	} else {
		p.SendMessage("The " + suspect.poisonTarget +
			" shows clear traces of recently used poison.")
	}
	event.Handled = true
}

// Flour + silver -> empty pot + dusted item; flypaper +
// dusted -> original + print. The crime-scene dagger
// follows the same recipe and yields the unknown print.
func (m *murderMystery) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	hasID := func(id int) bool { return ids[0] == id || ids[1] == id }
	switch {
	case hasID(murderPotOfFlourItemID) && hasID(murderDaggerItemID):
		p81Delete(p, murderPotOfFlourItemID, 1)
		p81Delete(p, murderDaggerItemID, 1)
		p81Give(p, murderPotItemID, 1)
		p81Give(p, murderDustedDaggerID, 1)
		p.SendMessage("You sprinkle a small amount of flour on the murder weapon.")
		event.Handled = true
	case hasID(murderFlypaperItemID) && hasID(murderDustedDaggerID):
		p81Delete(p, murderFlypaperItemID, 1)
		p81Delete(p, murderDustedDaggerID, 1)
		p81Give(p, murderDaggerItemID, 1)
		p81Give(p, murderUnknownPrintID, 1)
		p.SendMessage("You have a clean impression of the murderer's finger prints.")
		event.Handled = true
	case hasID(murderPotOfFlourItemID):
		for _, suspect := range murderSuspects {
			if hasID(suspect.original) {
				p81Delete(p, murderPotOfFlourItemID, 1)
				p81Delete(p, suspect.original, 1)
				p81Give(p, murderPotItemID, 1)
				p81Give(p, suspect.dusted, 1)
				p.SendMessage("You coat " + suspect.name +
					"'s silver with a thin layer of flour.")
				event.Handled = true
				return
			}
		}
	case hasID(murderFlypaperItemID):
		for _, suspect := range murderSuspects {
			if hasID(suspect.dusted) {
				p81Delete(p, murderFlypaperItemID, 1)
				p81Delete(p, suspect.dusted, 1)
				p81Give(p, suspect.original, 1)
				p81Give(p, suspect.print, 1)
				p.SendMessage("You lift a clean fingerprint from " +
					suspect.name + "'s silver.")
				event.Handled = true
				return
			}
		}
	case hasID(murderUnknownPrintID):
		for _, suspect := range murderSuspects {
			if !hasID(suspect.print) {
				continue
			}
			if p81Attr(p, murdererAttr) != suspect.id {
				p81Delete(p, suspect.print, 1)
				p.SendMessage("The prints do not match. This clears " +
					suspect.name + ".")
				event.Handled = true
				return
			}
			p81Delete(p, murderUnknownPrintID, 1)
			p81Delete(p, suspect.print, 1)
			p81Give(p, murderKillersPrintID, 1)
			m.setEvidence(p, murderEvidencePrints)
			p.SendMessage(suspect.name +
				"'s fingerprints exactly match those on the murder weapon.")
			event.Handled = true
			return
		}
	}
}

// Record the alibi only after the actual culprit has
// finished explaining it.
func (m *murderMystery) handlePoisonLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) != murderStageStarted {
		return
	}
	if event.NPCID == murderPoisonSellerID &&
		strings.Contains(event.Text,
			"all bought a bottle! In fact they bought the last of my supplies!") {
		if p81Attr(p, murderPoisonAttr) < murderPoisonSalesmanQ {
			p.SetAttribute(murderPoisonAttr, murderPoisonSalesmanQ)
		}
		return
	}
	suspect := m.murdererOf(p)
	if murderSpeakerFragment[event.NPCID] != strings.ToLower(suspect.name) ||
		p81Attr(p, murderPoisonAttr) != murderPoisonSalesmanQ {
		return
	}
	if strings.HasSuffix(event.Text, suspect.alibiEnd) {
		p.SetAttribute(murderPoisonAttr, murderPoisonMurdererQ)
	}
}

func (m *murderMystery) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	m.rt.refreshQuestList(event.Player, false)
	m.sendMurdererVarp(event.Player)
}

func (m *murderMystery) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		m.sendMurdererVarp(p)
	}
}

func registerMurderMystery(rt *runtime, api *plugins.Api) *murderMystery {
	m := &murderMystery{rt: rt, api: api}
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "murder_mystery",
		Name:            "Murder Mystery",
		VarpID:          murderVarp,
		HasVarp:         true,
		StartedValue:    intPtr(murderStageStarted),
		CompletionValue: intPtr(murderStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 1406, Label: "Crafting"},
		},
		RewardItemID:    intPtr(coinsItemID),
		RewardItemLabel: "2,000 coins",
		BuildJournal:    murderJournal,
		OnReward:        murderReward,
	})
	api.PersistAttribute(murderEvidenceAttr)
	api.PersistAttribute(murderPoisonAttr)
	api.PersistAttribute(murdererAttr)
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.handleTalk,
	})
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:line", m.handlePoisonLine)
	api.OnObjectInteraction(m.handleObject)
	api.OnItemOnItem(m.handleItemOnItem, nil)
	api.OnPlayerLogin(m.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", m.handleBootstrap)
	return m
}
