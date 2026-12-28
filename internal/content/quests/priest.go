package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Priest in Peril (PriestInPeril.Quest.js, 1,187 lines).
// Words come from the "Priest in Peril" transcript page
// (King Roald and Drezel post-quest pages for their
// standard dialogue); this file supplies variant
// selection, prose conditions, the start hook, the
// monuments, the well, the cell gate, the coffin, the
// essence hand-in and the holy barrier — the
// Canifis/Morytania access gate. Monument study lines
// are transcribed (upstream takes them from the wiki
// Transcript:Monument page, outside the dialogue dump).
//
// Saved stages: 10 started, 20 guardian killed, 30 told
// King Roald, 40 met Drezel, 43 cell unlocked, 46
// vampyre sealed, 50 meet in mausoleum, 55 repairing
// barrier, 60 complete. The client sees varp 302's
// OSRS values via wireValue (1-8, essence 10-60, 60
// complete awaiting blessing, 61 blessed).

const (
	priestPage      = "Priest in Peril"
	priestDrezelPg  = "Drezel"
	priestVarp      = 302
	priestStartHook = "quest:priest-in-peril:start"

	ppStageStarted    = 10
	ppStageGuardian   = 20
	ppStageToldKing   = 30
	ppStageMetDrezel  = 40
	ppStageCellOpen   = 43
	ppStageSealed     = 46
	ppStageMeet       = 50
	ppStageRepairing  = 55
	ppStageComplete   = 60
	ppEssenceRequired = 50

	ppDrezelNPC        = 9636
	ppGuardianNPC      = 7620
	ppGuardianWorldNPC = 3487
	ppVoiceNPC         = 12240

	ppGoldenKeyItem   = 2944
	ppIronKeyItem     = 2945
	ppBucketItem      = 1925
	ppBucketWaterItem = 1929
	ppMurkyWaterItem  = 2953
	ppBlessedItem     = 2954
	ppRuneEssenceItem = 1436
	ppPureEssenceItem = 7936
	ppWolfbaneItem    = 2952
	ppWolfbane2Item   = 16502

	ppNorthTrapdoorOpen = 1581
	ppCellGateObject    = 3463
	ppMausoleumGateObj  = 3444
	ppCoffinObject      = 3480
	ppWellObject        = 3485
	ppHolyBarrierObject = 3443

	ppCompleteAction   = "5wj46V"
	ppBlessingMessage  = "feQ9cD"
	ppWolfbaneAction   = "cb-Z4u"
	ppCombatWarningMsg = "gtY6Dq"
	ppFinalVariant     = "giving-drezel-the-last-of-the-essence"
	ppFinalMessage     = "4daSZa"
	ppPostQuestVariant = "standard-dialogue-after-priest-in-peril"
	ppUnlockVariant    = "talking-to-drezel-with-the-iron-key-unlocking-drezel-s-cell"
	ppDogRequestLine   = "Then please, deal with that dog for me."
	ppEssenceBlank     = "[1-50]"

	ppDoorAnsweredAttr  = "priest-in-peril:door-answered"
	ppEssenceHandedAttr = "priest-in-peril:essence-handed-in"
	ppBlessingsAttr     = "priest-in-peril:blessings"
	ppSouvenirsAttr     = "priest-in-peril:souvenirs"
	ppGateUnlockedAttr  = "priest-in-peril:mausoleum-gate-unlocked"
	ppAwaitingAttr      = "priest-in-peril:awaiting-blessing"

	ppMonumentWindowGroup = 272
	ppCellUnlockSound     = 2419
	ppBlessingGraphic     = 84
	ppBlessingSeq         = 710
	ppBlessingSound       = 166
	ppWellFillSeq         = 832
	ppWellFillSound       = 2615
	ppCoffinPourSeq       = 1077
	ppCoffinSpellGraphic  = 272
	ppCoffinPourSound     = 1733
)

var (
	ppKingRoaldNPCs = map[int]bool{
		1399: true, 5215: true, 8042: true, 11019: true, 12621: true,
	}
	ppGuardianNPCs   = map[int]bool{ppGuardianNPC: true, ppGuardianWorldNPC: true}
	ppHoodedMonkNPCs = map[int]bool{3486: true, 16273: true}
	ppLargeDoorObjs  = map[int]bool{3489: true, 3490: true}
	ppNorthTrapdoors = map[int]bool{1579: true, 1581: true}
	ppChurchTrapdoor = map[int]bool{3432: true, 3433: true}
	ppNotedEssence   = []int{1437, 7937}
	ppEssenceMsgs    = map[string]bool{"4daSZa": true, "ViQ2ji": true}
	ppPlayerBlessing = map[string]bool{"R9VGgf": true, "ab5TxS": true}
	ppShieldHandIn   = []int{769, 763, 765, 11173, 11174}

	ppNorthTrapdoorTile  = game.Location{X: 3405, Y: 3507, Z: 0}
	ppChurchTrapdoorTile = game.Location{X: 3422, Y: 3485, Z: 0}
	ppNorthApproach      = game.Location{X: 3405, Y: 3506, Z: 0}
	ppChurchApproach     = game.Location{X: 3421, Y: 3485, Z: 0}
	ppNorthLanding       = game.Location{X: 3405, Y: 9906, Z: 0}
	ppBarrierLanding     = game.Location{X: 3423, Y: 3485, Z: 0}
	ppCellGateTile       = game.Location{X: 3415, Y: 3489, Z: 2}
	ppCoffinTile         = game.Location{X: 3413, Y: 3486, Z: 2}
	ppWellTile           = game.Location{X: 3423, Y: 9890, Z: 0}
	ppMausoleumGateTile  = game.Location{X: 3405, Y: 9895, Z: 0}
)

// ppMonument is one of the seven monuments around the
// well: cache loc, souvenir name, the plain item(s) it
// swaps and the golden item (the north-east one holds
// the iron key instead).
type ppMonument struct {
	id     int
	name   string
	items  []int
	golden int
	key    bool
	study  string
}

var ppMonuments = []ppMonument{
	{3493, "pot", []int{1931}, 2948, false,
		"Saradomin is the vessel that keeps us safe from harm."},
	{3494, "hammer", []int{2347}, 2949, false,
		"Saradomin is the hammer that crushes evil everywhere."},
	{3495, "feather", []int{314}, 2950, false,
		"Saradomin is the delicate touch that brushes us with love."},
	{3496, "needle", []int{1733}, 2951, false,
		"Saradomin is the needle that binds our lives together."},
	{3497, "key", nil, 0, true,
		"Saradomin is the key that unlocks the mysteries of life."},
	{3498, "tinderbox", []int{590}, 2946, false,
		"Saradomin is the spark that lights the fire in our hearts."},
	{3499, "candle", []int{36, 33}, 2947, false,
		"Saradomin is the light that shines throughout our lives."},
}

type priestInPeril struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (q *priestInPeril) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *priestInPeril) agreedToKillDog(p *game.Player) bool {
	return p83AttrBool(p, ppDoorAnsweredAttr)
}

func (q *priestInPeril) essenceCount(p *game.Player) int {
	return p.Inventory().GetAmount(ppRuneEssenceItem) +
		p.Inventory().GetAmount(ppPureEssenceItem)
}

func (q *priestInPeril) essenceHandedIn(p *game.Player) int {
	return p83AttrInt(p, ppEssenceHandedAttr)
}

func (q *priestInPeril) awaitingBlessing(p *game.Player) bool {
	return p83AttrBool(p, ppAwaitingAttr)
}

// wireValue is varp 302 as live OSRS sends it: 1
// started, 2 agreed to kill the dog, 3 dog killed, 4
// King told, 5 met Drezel, 6 cell unlocked, 7 coffin
// sealed, 8 meet in the mausoleum, 10-60 essence handed
// in, 60 complete, 61 blessed for Morytania.
func (q *priestInPeril) wireValue(stage int, p *game.Player) int {
	switch {
	case stage >= ppStageComplete:
		if q.awaitingBlessing(p) {
			return 60
		}
		return 61
	case stage >= ppStageRepairing:
		return 10 + min(ppEssenceRequired, q.essenceHandedIn(p))
	case stage >= ppStageMeet:
		return 8
	case stage >= ppStageSealed:
		return 7
	case stage >= ppStageCellOpen:
		return 6
	case stage >= ppStageMetDrezel:
		return 5
	case stage >= ppStageToldKing:
		return 4
	case stage >= ppStageGuardian:
		return 3
	case stage >= ppStageStarted:
		if q.agreedToKillDog(p) {
			return 2
		}
		return 1
	default:
		return 0
	}
}

// giveEssenceToDrezel takes only what is still owed, so
// a full inventory never overpays; hand-ins are banked
// in the attribute (50 unnoted essence do not fit in
// one inventory).
func (q *priestInPeril) giveEssenceToDrezel(p *game.Player) {
	owed := ppEssenceRequired - q.essenceHandedIn(p)
	for _, itemID := range []int{ppRuneEssenceItem, ppPureEssenceItem} {
		amount := min(owed, p.Inventory().GetAmount(itemID))
		if amount > 0 {
			p.Inventory().DeleteNumber(itemID, amount)
			owed -= amount
		}
	}
	p.SetAttribute(ppEssenceHandedAttr, ppEssenceRequired-owed)
	if q.stage(p) == ppStageRepairing {
		q.quest.SetStage(p, ppStageRepairing)
	}
}

func ppInMausoleum(npc *game.NPC) bool {
	return npc != nil && npc.Location().Y >= 9000
}

func (q *priestInPeril) playPage(p *game.Player, variant string) bool {
	return q.rt.startTranscript(p, ppDrezelNPC, priestPage, variant, nil)
}

func (q *priestInPeril) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ppStageComplete:
		return []string{
			"<str>I restored the River Salve barrier.</str>",
			"<str>Drezel can safely guard the temple again.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ppStageRepairing:
		owed := ppEssenceRequired - q.essenceHandedIn(p)
		return []string{
			"<str>I freed Drezel and sealed the vampyre's coffin.</str>",
			"Drezel needs <col=800000>" + itoa(owed) + " more rune or pure essence</col>",
			"to restore the River Salve barrier.",
		}
	case stage >= ppStageMeet:
		return []string{
			"<str>I freed Drezel and sealed the vampyre's coffin.</str>",
			"I should meet <col=800000>Drezel</col> in the mausoleum.",
		}
	case stage >= ppStageSealed:
		return []string{
			"<str>I sealed the vampyre's coffin with blessed water.</str>",
			"I should talk to <col=800000>Drezel</col> again.",
		}
	case stage >= ppStageCellOpen:
		return []string{
			"<str>I unlocked Drezel's cell.</str>",
			"Drezel can bless <col=800000>water from the Salve</col> to deal",
			"with the vampyre in the coffin.",
		}
	case stage >= ppStageMetDrezel:
		return []string{
			"<str>I found Drezel imprisoned at the top of the temple.</str>",
			"I need to find the <col=800000>key to his cell</col> and deal",
			"with the vampyre in the coffin.",
		}
	case stage >= ppStageToldKing:
		return []string{
			"King Roald explained that the creature guarded Misthalin.",
			"I must return to the temple and rescue <col=800000>Drezel</col>.",
		}
	case stage >= ppStageGuardian:
		return []string{
			"<str>I killed the creature at the temple.</str>",
			"I should report back to <col=800000>King Roald</col>.",
		}
	case stage >= ppStageStarted:
		return []string{
			"King Roald sent me to check on <col=800000>Drezel</col>.",
			"I should investigate the temple east of Varrock.",
		}
	default:
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>King Roald</col> in Varrock Palace.",
		}
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

func (q *priestInPeril) kingRoaldVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	// Yield only when Shield of Arrav has a hand-in
	// conversation to claim (stages 4-6 with an item).
	shieldStage := attrInt(p.GetAttribute("quest.shield_of_arrav.stage"))
	if shieldStage >= 4 && shieldStage < 7 {
		for _, id := range ppShieldHandIn {
			if p83Held(p, id, 1) {
				return nil
			}
		}
	}
	switch {
	case stage >= ppStageComplete:
		return plugins.DialogueVariantOnPage("King Roald",
			"standard-dialogue-after-priest-in-peril")
	case stage >= ppStageMeet:
		return plugins.DialogueVariant(
			"after-drezel-is-freed-and-the-vampyre-is-sealed-talking-to-king-roald-again")
	case stage >= ppStageCellOpen:
		return plugins.DialogueVariant(
			"talking-to-drezel-with-the-iron-key-updating-king-roald")
	case stage >= ppStageMetDrezel:
		return plugins.DialogueVariant(
			"saving-drezel-and-the-world-updating-king-roald")
	case stage >= ppStageToldKing:
		return plugins.DialogueVariant("you-killed-a-dog-talking-to-him-again")
	case stage >= ppStageGuardian:
		q.quest.SetStage(p, ppStageToldKing)
		return plugins.DialogueVariant(
			"you-killed-a-dog-talking-to-king-roald-about-the-now-dead-dog")
	case stage >= ppStageStarted:
		if q.agreedToKillDog(p) {
			return plugins.DialogueVariant(
				"at-the-temple-talking-to-king-roald-after-accepting-to-kill-the-dog")
		}
		return plugins.DialogueVariant("starting-the-quest-talking-to-king-roald-again")
	default:
		return plugins.DialogueVariant("starting-the-quest")
	}
}

func (q *priestInPeril) essenceAllHandedIn(p *game.Player) bool {
	return q.stage(p) == ppStageRepairing &&
		q.essenceHandedIn(p) >= ppEssenceRequired
}

func (q *priestInPeril) mausoleumDrezelVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= ppStageComplete:
		return plugins.DialogueVariantOnPage(priestDrezelPg, ppPostQuestVariant)
	case stage >= ppStageRepairing:
		if q.essenceAllHandedIn(p) {
			return plugins.DialogueVariant(ppFinalVariant)
		}
		if q.essenceCount(p) > 0 {
			if q.essenceHandedIn(p)+q.essenceCount(p) >= ppEssenceRequired {
				return plugins.DialogueVariant(ppFinalVariant)
			}
			return plugins.DialogueVariant("repairing-the-barrier-bringing-drezel-essence")
		}
		for _, id := range ppNotedEssence {
			if p83Held(p, id, 1) {
				return plugins.DialogueVariant(
					"repairing-the-barrier-bringing-drezel-noted-essence")
			}
		}
		if q.essenceHandedIn(p) > 0 {
			return plugins.DialogueVariant("repairing-the-barrier-talking-to-drezel-again-2")
		}
		return plugins.DialogueVariant("repairing-the-barrier-talking-to-drezel-again")
	case stage >= ppStageMeet:
		q.quest.SetStage(p, ppStageRepairing)
		return plugins.DialogueVariant("repairing-the-barrier")
	default:
		return nil
	}
}

func (q *priestInPeril) cellDrezelVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= ppStageMeet:
		return plugins.DialogueVariant(
			"after-drezel-is-freed-and-the-vampyre-is-sealed-talking-to-drezel-again")
	case stage >= ppStageSealed:
		q.quest.SetStage(p, ppStageMeet)
		return plugins.DialogueVariant(
			"after-drezel-is-freed-and-the-vampyre-is-sealed")
	case stage >= ppStageCellOpen:
		return plugins.DialogueVariant(
			"talking-to-drezel-with-the-iron-key-talking-to-drezel-with-blessed-water")
	case stage >= ppStageMetDrezel:
		if p83Held(p, ppIronKeyItem, 1) {
			return plugins.DialogueVariant("talking-to-drezel-with-the-iron-key")
		}
		if p83Held(p, ppGoldenKeyItem, 1) {
			return plugins.DialogueVariant(
				"saving-drezel-and-the-world-talking-to-drezel-with-the-golden-key")
		}
		if p83Held(p, ppMurkyWaterItem, 1) {
			return plugins.DialogueVariant(
				"saving-drezel-and-the-world-talking-to-drezel-with-murky-water-before-unlocking-the-cell")
		}
		return plugins.DialogueVariant(
			"saving-drezel-and-the-world-talking-to-drezel-again")
	default:
		q.quest.SetStage(p, ppStageMetDrezel)
		return plugins.DialogueVariant("saving-drezel-and-the-world-meeting-drezel")
	}
}

func (q *priestInPeril) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := q.stage(ctx.Player)
	if ppKingRoaldNPCs[ctx.NpcID] {
		return q.kingRoaldVariant(stage, ctx.Player)
	}
	if ctx.NpcID != ppDrezelNPC {
		return nil
	}
	if ppInMausoleum(ctx.NPC) {
		return q.mausoleumDrezelVariant(stage, ctx.Player)
	}
	if stage >= ppStageComplete {
		return nil
	}
	return q.cellDrezelVariant(stage, ctx.Player)
}

func (q *priestInPeril) ownsWolfbane(p *game.Player) bool {
	for _, id := range []int{ppWolfbaneItem, ppWolfbane2Item} {
		if p83Held(p, id, 1) || p.Equipment().GetAmount(id) > 0 ||
			p83InBank(p, id) {
			return true
		}
	}
	return false
}

func (q *priestInPeril) blessings(p *game.Player) int {
	return p83AttrInt(p, ppBlessingsAttr)
}

func (q *priestInPeril) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "attempts to use magic spells on the guardian"):
		return answer(true)
	case strings.Contains(value, "doesn't have murky water"):
		return answer(!p83Held(p, ppMurkyWaterItem, 1))
	case strings.Contains(value, "has murky water"):
		return answer(p83Held(p, ppMurkyWaterItem, 1))
	case strings.Contains(value, "first time blessing water"):
		// Asked right after the blessing message, so the
		// blessing just given counts.
		return answer(q.blessings(p) <= 1)
	}
	if event.NpcID != ppDrezelNPC || !q.quest.IsComplete(p) {
		return nil
	}
	switch {
	case strings.Contains(value, "has lost their wolfbane dagger"):
		return answer(!q.ownsWolfbane(p))
	case strings.Contains(value, "inventory isn't full"):
		return answer(!p.Inventory().IsFull())
	case strings.Contains(value, "inventory is full"):
		return answer(p.Inventory().IsFull())
	}
	return nil
}

func (q *priestInPeril) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !ppKingRoaldNPCs[event.NPCID] || event.Hook != priestStartHook {
		return
	}
	if q.stage(event.Player) < ppStageStarted {
		q.quest.SetStage(event.Player, ppStageStarted)
	}
}

// playBlessing is Drezel's prayer, for the water and
// for the player alike (captured graphic/seq/sound).
func (q *priestInPeril) playBlessing(p *game.Player, npc *game.NPC) {
	p.PerformGraphic(ppBlessingGraphic, 120, 0)
	if npc != nil {
		npc.PerformAnimation(ppBlessingSeq, 0)
	}
	p83Sound(p, ppBlessingSound, 0)
}

// blessWater blesses every bucket of murky water carried.
func (q *priestInPeril) blessWater(p *game.Player, npc *game.NPC) {
	amount := p.Inventory().GetAmount(ppMurkyWaterItem)
	if amount <= 0 {
		return
	}
	p.Inventory().DeleteNumber(ppMurkyWaterItem, amount)
	p.Inventory().Adds(ppBlessedItem, amount)
	p.SetAttribute(ppBlessingsAttr, q.blessings(p)+1)
	q.playBlessing(p, npc)
}

// blessPlayer: varp 302 goes 60 -> 61, opening
// Morytania through the holy barrier.
func (q *priestInPeril) blessPlayer(p *game.Player, npc *game.NPC) {
	if !q.quest.IsComplete(p) || !q.awaitingBlessing(p) {
		return
	}
	p.SetAttribute(ppAwaitingAttr, false)
	if sender := p83SenderOf(p); sender != nil {
		sender.SendVarp(priestVarp, q.wireValue(q.stage(p), p))
	}
	q.playBlessing(p, npc)
}

func (q *priestInPeril) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Kind == "message" && event.StepID == ppCombatWarningMsg {
		if p.Skills().CombatLevel() >= 15 {
			event.Handled = true
		}
		return
	}
	if event.NPCID != ppDrezelNPC {
		return
	}
	switch {
	case event.Kind == "message" && event.StepID == ppBlessingMessage:
		if q.stage(p) == ppStageCellOpen {
			q.blessWater(p, event.NPC)
		}
	case event.Kind == "message" && ppPlayerBlessing[event.StepID]:
		q.blessPlayer(p, event.NPC)
	case event.StepID == ppWolfbaneAction:
		if q.quest.IsComplete(p) && !q.ownsWolfbane(p) &&
			!p.Inventory().IsFull() {
			p.Inventory().Adds(ppWolfbaneItem, 1)
		}
		event.Handled = true
	case event.Kind == "message" && ppEssenceMsgs[event.StepID]:
		if q.stage(p) == ppStageRepairing {
			q.giveEssenceToDrezel(p)
		}
	case event.StepID == ppCompleteAction:
		if q.stage(p) == ppStageRepairing &&
			q.essenceHandedIn(p) >= ppEssenceRequired {
			// Set first, so completing keeps 60; the
			// blessing a few lines on sends 61.
			p.SetAttribute(ppAwaitingAttr, true)
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// fillEssenceLine fills Drezel's "[1-50] more" blank.
func (q *priestInPeril) fillEssenceLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ppDrezelNPC || !strings.Contains(event.Text, ppEssenceBlank) {
		return
	}
	remaining := max(0, ppEssenceRequired-q.essenceHandedIn(event.Player))
	event.Text = strings.Replace(event.Text, ppEssenceBlank, itoa(remaining), 1)
}

// agreeToKillDog: past the voice's request line the
// player has agreed (varp 302 value 2).
func (q *priestInPeril) agreeToKillDog(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ppVoiceNPC || event.Text != ppDogRequestLine {
		return
	}
	p := event.Player
	if q.stage(p) != ppStageStarted || q.agreedToKillDog(p) {
		return
	}
	after := event.After
	event.After = func() {
		if after != nil {
			after()
		}
		p.SetAttribute(ppDoorAnsweredAttr, true)
		q.quest.SetStage(p, ppStageStarted)
	}
}

// showVoiceHeads: the two voices wear monks' chatheads.
func (q *priestInPeril) showVoiceHeads(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != ppVoiceNPC ||
		event.SpeakerID != nil {
		return
	}
	heads := map[string]int{
		"Mysterious Voice":   3484,
		"Mysterious Voice 2": 3486,
	}
	if head, ok := heads[event.Step.Speaker]; ok {
		event.SpeakerID = &head
	}
}

// handleGuardianDeath: killing the temple guardian,
// once the monks asked for it, advances the quest.
func (q *priestInPeril) handleGuardianDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || !ppGuardianNPCs[event.NpcID] {
		return
	}
	p := event.Killer
	if q.stage(p) != ppStageStarted || !q.agreedToKillDog(p) {
		return
	}
	q.quest.SetStage(p, ppStageGuardian)
	q.rt.startTranscript(p, ppDrezelNPC, priestPage, "you-killed-a-dog", nil)
}

// handleHoodedMonkDeath: the hooded monk drops the
// golden key from the King's warning until the coffin
// is sealed (the generated drop table's unconditional
// tertiary is skipped by NpcDrops, so the quest drops
// it).
func (q *priestInPeril) handleHoodedMonkDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || !ppHoodedMonkNPCs[event.NpcID] {
		return
	}
	p := event.Killer
	stage := q.stage(p)
	if stage < ppStageToldKing || stage >= ppStageSealed {
		return
	}
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(
			game.NewItem(ppGoldenKeyItem, 1), event.Location, p)
	}
	p.SendMessage("<col=ef1020>Untradeable drop: Golden key</col>")
}

func (q *priestInPeril) inTemple(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 3409 && loc.X <= 3419 &&
		loc.Y >= 3483 && loc.Y <= 3494
}

// handleLargeDoor: knocking asks the Mysterious Voice
// about the dog before the kill and thanks after it.
// Once the King has been told, and for anyone inside,
// the doors swing normally (no claim).
func (q *priestInPeril) handleLargeDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil ||
		!ppLargeDoorObjs[request.ObjectID] {
		return
	}
	p := request.Player
	stage := q.stage(p)
	if stage >= ppStageToldKing || q.inTemple(p) {
		return
	}
	variant := "at-the-temple"
	switch {
	case stage < ppStageStarted:
		variant = "pre-quest-at-the-temple-before-starting-the-quest"
	case stage >= ppStageGuardian:
		variant = "you-killed-a-dog-letting-the-monks-know-you-did-the-deed"
	case q.agreedToKillDog(p):
		variant = "at-the-temple-knocking-on-the-door-after-accepting-to-kill-the-dog"
	}
	if q.rt.startTranscript(p, ppVoiceNPC, priestPage, variant, nil) {
		request.Handled = true
	}
}

// handleMausoleumGate: securely locked until the golden
// key opens it once; the monument side always opens.
func (q *priestInPeril) handleMausoleumGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled ||
		request.Player == nil || request.ObjectID != ppMausoleumGateObj {
		return
	}
	if request.Location.X != ppMausoleumGateTile.X ||
		request.Location.Y != ppMausoleumGateTile.Y {
		return
	}
	p := request.Player
	if q.stage(p) >= ppStageCellOpen ||
		p83AttrBool(p, ppGateUnlockedAttr) {
		return
	}
	if p.Location().Y < ppMausoleumGateTile.Y {
		return
	}
	if p83Held(p, ppGoldenKeyItem, 1) {
		p.SetAttribute(ppGateUnlockedAttr, true)
		return
	}
	q.playPage(p, "pre-quest-attempting-to-open-the-gate")
	request.Handled = true
}

// claimNorthTrapdoorClimb: the open north trapdoor's
// Climb-down lands beside the mausoleum ladder.
func (q *priestInPeril) claimNorthTrapdoorClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled ||
		request.Player == nil ||
		request.ObjectID != ppNorthTrapdoorOpen || request.Object == nil {
		return
	}
	loc := request.Object.Location()
	if loc.X != ppNorthTrapdoorTile.X || loc.Y != ppNorthTrapdoorTile.Y {
		return
	}
	request.Player.SendMessage("You climb down through the trapdoor...")
	destination := ppNorthLanding
	q.api.EmitCustomEvent("ladders:climbDown", &ladders.ClimbEvent{
		Player: request.Player, Destination: &destination,
	})
	request.Handled = true
}

// routeTrapdoor: the trapdoors are ground decoration;
// route to a walkable tile beside one first.
func (q *priestInPeril) routeTrapdoor(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Object == nil {
		return
	}
	adjacent := func(tile game.Location) bool {
		return max(absInt(event.SourceLocation.X-tile.X),
			absInt(event.SourceLocation.Y-tile.Y)) <= 1
	}
	loc := event.Object.Location()
	switch {
	case ppNorthTrapdoors[event.ObjectID] &&
		loc.X == ppNorthTrapdoorTile.X && loc.Y == ppNorthTrapdoorTile.Y:
		dest := ppNorthApproach
		if adjacent(ppNorthTrapdoorTile) {
			dest = event.SourceLocation
		}
		event.Destination = &dest
	case ppChurchTrapdoor[event.ObjectID] &&
		loc.X == ppChurchTrapdoorTile.X && loc.Y == ppChurchTrapdoorTile.Y:
		dest := ppChurchApproach
		if adjacent(ppChurchTrapdoorTile) {
			dest = event.SourceLocation
		}
		event.Destination = &dest
	}
}

// handleObject claims the quest's named objects (holy
// barrier, cell gate, coffin, well, monuments).
func (q *priestInPeril) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case ppHolyBarrierObject:
		if !q.quest.IsComplete(p) {
			if q.stage(p) >= ppStageMeet {
				q.playPage(p, "after-drezel-is-freed-and-the-vampyre-is-sealed-attempting-to-pass-the-holy-barrier-before-securing-the-barrier")
			} else {
				p.SendMessage("You need to complete Priest in Peril before passing through this barrier.")
			}
			event.Handled = true
			return
		}
		p83MoveTo(p, ppBarrierLanding)
		p.SendTypedMessage(protocol.ChatTypeSpam,
			"You pass through the holy barrier.", "")
		event.Handled = true
	case ppCellGateObject:
		if event.Location != ppCellGateTile {
			return
		}
		q.openCellGate(event)
		event.Handled = true
	case ppCoffinObject:
		if event.Location != ppCoffinTile {
			return
		}
		if q.stage(p) >= ppStageSealed {
			q.playPage(p, "talking-to-drezel-with-the-iron-key-attempting-to-open-the-coffin-again")
		} else {
			q.playPage(p, "saving-drezel-and-the-world-attempting-to-open-the-coffin-on-the-top-floor")
		}
		event.Handled = true
	case ppWellObject:
		if event.Location != ppWellTile {
			return
		}
		if q.quest.IsComplete(p) {
			p83Statement(p, "You look down the well and see the fresh water of the River Salve<br>moving swiftly along.")
		} else {
			q.playPage(p, "talking-to-drezel-with-the-iron-key-searching-the-well")
		}
		event.Handled = true
	default:
		if monument := ppMonumentFor(event.ObjectID); monument != nil {
			option := strings.ToLower(event.Option)
			if strings.Contains(option, "take") {
				q.takeFromMonument(p, monument)
			} else {
				q.studyMonument(p, monument)
			}
			event.Handled = true
		}
	}
}

func (q *priestInPeril) passCellGate(p *game.Player, object plugins.GameObject) {
	if object != nil {
		q.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{
			Player: p, Object: object,
		})
	}
}

// unlockCellGate leaves the player outside the cell:
// the gate is only unlocked, and the iron key is used
// up.
func (q *priestInPeril) unlockCellGate(p *game.Player) {
	p.Inventory().DeleteNumber(ppIronKeyItem, 1)
	q.quest.SetStage(p, ppStageCellOpen)
	p83Sound(p, ppCellUnlockSound, 0)
	q.playPage(p, ppUnlockVariant)
}

func (q *priestInPeril) openCellGate(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := q.stage(p)
	switch {
	case stage >= ppStageCellOpen:
		q.passCellGate(p, event.Object)
	case stage >= ppStageMetDrezel && p83Held(p, ppIronKeyItem, 1):
		q.unlockCellGate(p)
	case stage >= ppStageToldKing:
		if choice := q.cellDrezelVariant(stage, p); choice != nil {
			q.playPage(p, choice.Variant)
		}
	default:
		q.playPage(p, "pre-quest-attempting-to-open-the-gate")
	}
}

func ppMonumentFor(objectID int) *ppMonument {
	for i := range ppMonuments {
		if ppMonuments[i].id == objectID {
			return &ppMonuments[i]
		}
	}
	return nil
}

// monumentsGuarded: the monuments hold their items
// until the blessed water seals the coffin.
func (q *priestInPeril) monumentsGuarded(p *game.Player) bool {
	return q.stage(p) < ppStageSealed
}

func (q *priestInPeril) studyMonument(p *game.Player, monument *ppMonument) {
	if q.quest.IsStarted(p) && q.monumentsGuarded(p) {
		if sender := p83SenderOf(p); sender != nil {
			itemID := monument.golden
			if monument.key {
				itemID = ppIronKeyItem
			}
			sender.SendInterface(ppMonumentWindowGroup)
			sender.SendString(monument.study,
				(ppMonumentWindowGroup<<16)|7)
			sender.SendItemOnInterfaces(
				(ppMonumentWindowGroup<<16)|8, itemID, 1)
		}
		return
	}
	p83Statement(p, "A monument dedicated to the fallen.")
}

func (q *priestInPeril) takeFromMonument(p *game.Player, monument *ppMonument) {
	if !q.quest.IsStarted(p) || !q.monumentsGuarded(p) {
		p83Statement(p, "It would be wrong to dishonour this monument.")
		return
	}
	p.SendMessage("You try to take the " + monument.name +
		" from the monument but a holy power stops you!")
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(1, game.HitMaskRed)})
	}
}

func (q *priestInPeril) souvenirsTaken(p *game.Player) int {
	return p83AttrInt(p, ppSouvenirsAttr)
}

func (q *priestInPeril) useItemOnMonument(p *game.Player, monument *ppMonument, itemID int) bool {
	if !q.quest.IsStarted(p) || !q.monumentsGuarded(p) {
		return false
	}
	inventory := p.Inventory()
	if monument.key {
		switch itemID {
		case ppGoldenKeyItem:
			if p83Held(p, ppIronKeyItem, 1) || p83InBank(p, ppIronKeyItem) {
				p83Statement(p, "You have already swapped the golden key for the iron key.")
				return true
			}
			inventory.DeleteNumber(ppGoldenKeyItem, 1)
			inventory.Adds(ppIronKeyItem, 1)
			p83SwapStatement(p, ppGoldenKeyItem, ppIronKeyItem,
				"You swap your Golden key for the iron key.")
			return true
		case ppIronKeyItem:
			p83PlayerLine(p,
				"I think this key is more useful to me right now than the golden key is.", 0)
			return true
		}
		return false
	}
	index := 0
	for i := range ppMonuments {
		if ppMonuments[i].id == monument.id {
			index = i
		}
	}
	bit := 1 << index
	if itemID == monument.golden {
		p83PlayerLine(p, "You know... I think I'd rather keep the valuable solid gold "+monument.name+".", 0)
		return true
	}
	plain := false
	for _, id := range monument.items {
		if id == itemID {
			plain = true
		}
	}
	if !plain {
		return false
	}
	if q.souvenirsTaken(p)&bit != 0 {
		p83Statement(p, "You have already taken the Golden "+monument.name+".")
		return true
	}
	// Only a last item or an unstacked one frees the
	// slot the golden souvenir takes.
	stackable := false
	if defs := p.ItemDefinitions(); defs != nil {
		stackable = defs.IsStackable(itemID)
	}
	freesSlot := inventory.GetAmount(itemID) == 1 || !stackable
	if inventory.IsFull() && !freesSlot {
		inventory.Full()
		return true
	}
	inventory.DeleteNumber(itemID, 1)
	inventory.Adds(monument.golden, 1)
	p.SetAttribute(ppSouvenirsAttr, q.souvenirsTaken(p)|bit)
	p83SwapStatement(p, itemID, monument.golden,
		"You swap your "+monument.name+" for the golden "+monument.name+".")
	return true
}

func (q *priestInPeril) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	handled := false
	switch {
	case event.ObjectID == ppCellGateObject && event.Location == ppCellGateTile:
		stage := q.stage(p)
		switch {
		case event.ItemID == ppIronKeyItem && stage >= ppStageCellOpen:
			q.passCellGate(p, event.Object)
			handled = true
		case event.ItemID == ppIronKeyItem && stage >= ppStageMetDrezel:
			q.unlockCellGate(p)
			handled = true
		case event.ItemID == ppGoldenKeyItem &&
			stage >= ppStageMetDrezel && stage < ppStageCellOpen:
			q.playPage(p, "saving-drezel-and-the-world-using-the-golden-key-on-the-lock")
			handled = true
		}
	case event.ObjectID == ppCoffinObject && event.Location == ppCoffinTile:
		handled = q.useItemOnCoffin(p, event.ItemID)
	case event.ObjectID == ppWellObject && event.Location == ppWellTile:
		if event.ItemID == ppBucketItem && !q.quest.IsComplete(p) {
			p.Inventory().DeleteNumber(ppBucketItem, 1)
			p.Inventory().Adds(ppMurkyWaterItem, 1)
			p.PerformAnimation(ppWellFillSeq, 0)
			p83Sound(p, ppWellFillSound, 0)
			q.playPage(p, "talking-to-drezel-with-the-iron-key-filling-a-bucket-from-the-well")
			handled = true
		}
	default:
		if monument := ppMonumentFor(event.ObjectID); monument != nil {
			handled = q.useItemOnMonument(p, monument, event.ItemID)
		}
	}
	if handled {
		event.Handled = true
	}
}

func (q *priestInPeril) useItemOnCoffin(p *game.Player, itemID int) bool {
	stage := q.stage(p)
	if itemID == ppBlessedItem {
		if stage != ppStageCellOpen {
			return false
		}
		p.Inventory().DeleteNumber(ppBlessedItem, 1)
		p.Inventory().Adds(ppBucketItem, 1)
		q.quest.SetStage(p, ppStageSealed)
		p.PerformAnimation(ppCoffinPourSeq, 0)
		if sender := p83SenderOf(p); sender != nil {
			for _, tile := range []game.Location{
				{X: 3413, Y: 3486, Z: 2}, {X: 3413, Y: 3487, Z: 2},
			} {
				sender.SendGraphic(ppCoffinSpellGraphic, 0, 34,
					tile.X, tile.Y, tile.Z)
			}
		}
		p83Sound(p, ppCoffinPourSound, 30)
		q.playPage(p, "talking-to-drezel-with-the-iron-key-pouring-blessed-water-on-the-coffin")
		return true
	}
	if stage >= ppStageSealed {
		return false
	}
	switch itemID {
	case ppMurkyWaterItem:
		q.playPage(p, "talking-to-drezel-with-the-iron-key-attempting-to-pour-murky-water-on-the-coffin")
		return true
	case ppBucketWaterItem:
		q.playPage(p, "talking-to-drezel-with-the-iron-key-attempting-to-pour-normal-water-on-the-coffin")
		return true
	}
	return false
}

// Drezel Talk-to claims that slice a variant (the
// transcript runtime cannot slice through the variant
// selector): unlocked cell without blessed water,
// paid-in-full resume, unblessed resume, lost Wolfbane.
func (q *priestInPeril) talkToDrezel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Handled ||
		event.NpcID != ppDrezelNPC || event.ClickType != 1 {
		return false
	}
	p := event.Player
	mausoleum := ppInMausoleum(event.NPC)
	sliceAfter := func(stepID string) func([]definition.DialogueStep) []definition.DialogueStep {
		return func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i, step := range steps {
				if step.ID == stepID {
					return steps[i+1:]
				}
			}
			return steps
		}
	}
	switch {
	case !mausoleum && q.stage(p) == ppStageCellOpen &&
		(p83Held(p, ppMurkyWaterItem, 1) || !p83Held(p, ppBlessedItem, 1)):
		return q.rt.startTranscriptSelect(p, ppDrezelNPC, priestPage,
			ppUnlockVariant, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 2 {
					return steps[2:]
				}
				return steps
			})
	case mausoleum && q.essenceAllHandedIn(p):
		return q.rt.startTranscriptSelect(p, ppDrezelNPC, priestPage,
			ppFinalVariant, event.NPC, sliceAfter(ppFinalMessage))
	case mausoleum && q.quest.IsComplete(p) && q.awaitingBlessing(p):
		return q.rt.startTranscriptSelect(p, ppDrezelNPC, priestPage,
			ppFinalVariant, event.NPC, sliceAfter(ppCompleteAction))
	case q.quest.IsComplete(p) && !q.awaitingBlessing(p) &&
		!q.ownsWolfbane(p):
		return q.rt.startTranscript(p, ppDrezelNPC, priestDrezelPg,
			ppPostQuestVariant, event.NPC)
	}
	return false
}

// guardianRoomArea: the guardian before the quest, and
// against spells.
func (q *priestInPeril) guardianCanAttack(attacker, target game.AreaActor, method any) *bool {
	player, ok := attacker.(*game.Player)
	if !ok || player == nil {
		return nil
	}
	npc, ok := target.(*game.NPC)
	if !ok || npc == nil || !ppGuardianNPCs[npc.ID] {
		return nil
	}
	deny := false
	if !q.quest.IsStarted(player) {
		player.SendMessage("You have no reason to do that!")
		return &deny
	}
	if combat := player.GetCombat(); combat != nil &&
		combat.SelectedSpell() != nil {
		player.SendMessage("Your spells do not seem to affect it.")
		return &deny
	}
	return nil
}

// ---- temple monks' captured spell-casting ----
//
// The Paterdomus monks punch every 4 ticks and now and
// then cast instead (rev 241 captures): 3484 Weaken/
// Curse, 3485 Weaken/Confuse, 3486 Fire Bolt, at the
// captured cast shares. A landed Weaken/Confuse/Curse
// drains 5% of the level plus 1 and says "You feel
// weakened."; no hitsplat for a splash or a curse;
// Fire Bolt max hit 5. Cast animation/projectile ids
// are the captured ones.

type ppMonkSpell struct {
	game.CombatSpell
	anim       int
	projectile int
	launch     int
	end        int
	skill      int // -1 for Fire Bolt
}

func (s *ppMonkSpell) MaximumHit() int {
	if s.skill < 0 {
		return 5
	}
	return s.CombatSpell.MaximumHit()
}

func (s *ppMonkSpell) StartCast(caster, target *game.Mobile) {
	caster.PerformAnimation(s.anim, 0)
	var source, victim game.ProjectileMobile
	if npc := caster.AsNPC(); npc != nil {
		source = npc
	} else if player := caster.AsPlayer(); player != nil {
		source = player
	}
	if player := target.AsPlayer(); player != nil {
		victim = player
	} else if npc := target.AsNPC(); npc != nil {
		victim = npc
	}
	if source != nil && victim != nil {
		game.CreateProjectile(source, victim, s.projectile,
			s.launch, s.end, 43, 31).SendProjectile()
	}
}

func (s *ppMonkSpell) FinishCast(attacker, target *game.Mobile, accurate bool, damage int) {
	if s.skill < 0 {
		s.CombatSpell.FinishCast(attacker, target, accurate, damage)
		return
	}
	if !accurate {
		return
	}
	p := target.AsPlayer()
	if p == nil || p.Skills() == nil {
		return
	}
	skills := p.Skills()
	current := skills.CurrentLevel(s.skill)
	// Like the standard curses, a lowered skill is left
	// alone (not captured; upstream's reading).
	if current < skills.MaxLevel(s.skill) {
		return
	}
	skills.SetCurrentLevelCombat(s.skill,
		max(0, current-(current*5/100+1)))
	skills.UpdateSkill(s.skill)
	p.SendMessage("You feel weakened.")
}

var ppMonkSpellDefs = map[string]*ppMonkSpell{}

func ppMonkSpellFor(name string) *ppMonkSpell {
	if spell, ok := ppMonkSpellDefs[name]; ok {
		return spell
	}
	defs := map[string]struct {
		spellID, anim, projectile, launch, end, skill int
	}{
		"weaken":   {1157, 11426, 106, 44, 60, game.SkillStrength},
		"confuse":  {1153, 11424, 103, 61, 90, game.SkillAttack},
		"curse":    {1161, 11428, 109, 51, 90, game.SkillDefence},
		"firebolt": {1169, 9144, 127, 51, 90, -1},
	}
	def, ok := defs[name]
	if !ok {
		return nil
	}
	base := game.GetCombatSpell(def.spellID)
	if base == nil {
		return nil
	}
	spell := &ppMonkSpell{
		CombatSpell: base, anim: def.anim,
		projectile: def.projectile, launch: def.launch,
		end: def.end, skill: def.skill,
	}
	ppMonkSpellDefs[name] = spell
	return spell
}

var ppMonkCasters = map[int]struct {
	spells []string
	chance float64
}{
	3484:  {[]string{"weaken", "curse"}, 3.0 / 26},
	3485:  {[]string{"weaken", "confuse"}, 5.0 / 20},
	3486:  {[]string{"firebolt"}, 2.0 / 4},
	16271: {[]string{"weaken", "curse"}, 3.0 / 26},
	16272: {[]string{"weaken", "confuse"}, 5.0 / 20},
	16273: {[]string{"firebolt"}, 2.0 / 4},
}

// ppMonkCombat picks melee or a cast per swing; they
// close to punch range (attack distance 1).
type ppMonkCombat struct {
	active game.CombatMethod
}

func newPPMonkCombat() *ppMonkCombat {
	return &ppMonkCombat{active: game.MeleeMethod}
}

func (m *ppMonkCombat) Type() game.CombatType { return m.active.Type() }

func (m *ppMonkCombat) Start(attacker, target *game.Mobile) {
	m.active = game.MeleeMethod
	if npc := attacker.AsNPC(); npc != nil {
		if caster, ok := ppMonkCasters[npc.ID]; ok &&
			rand.Float64() < caster.chance {
			name := caster.spells[rand.Intn(len(caster.spells))]
			if spell := ppMonkSpellFor(name); spell != nil {
				attacker.GetCombat().SetCastSpell(spell)
				m.active = game.MagicMethod
			}
		}
	}
	m.active.Start(attacker, target)
}

func (m *ppMonkCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := m.active.Hits(attacker, target)
	if m.active != game.MagicMethod {
		return hits
	}
	spell, _ := attacker.GetCombat().SelectedSpell().(*ppMonkSpell)
	for _, hit := range hits {
		// No splat for a splash, nor for a curse (it
		// works on landing instead).
		if hit.TotalDamage() == 0 || (spell != nil && spell.skill >= 0) {
			hit.WithoutHitsplat()
		}
	}
	return hits
}

func (m *ppMonkCombat) Finished(attacker, target *game.Mobile) {
	m.active.Finished(attacker, target)
	attacker.GetCombat().SetCastSpell(nil)
}

func (m *ppMonkCombat) OnCombatBegan(fighter *game.Mobile) {
	m.active.OnCombatBegan(fighter)
}
func (m *ppMonkCombat) OnCombatEnded(fighter *game.Mobile) {
	m.active.OnCombatEnded(fighter)
}
func (m *ppMonkCombat) HandleAfterHitEffects(hit *game.PendingHit) {
	m.active.HandleAfterHitEffects(hit)
}
func (m *ppMonkCombat) PlaysBlockAnimation() bool {
	return m.active.PlaysBlockAnimation()
}
func (m *ppMonkCombat) SplitsDefensiveMagicExperience() bool {
	return m.active.SplitsDefensiveMagicExperience()
}
func (m *ppMonkCombat) CanAttack(attacker, target *game.Mobile) bool {
	return m.active.CanAttack(attacker, target)
}
func (m *ppMonkCombat) CanPursue(attacker, target *game.Mobile) bool {
	return m.active.CanPursue(attacker, target)
}
func (m *ppMonkCombat) ShouldRenew(attacker, target *game.Mobile) bool {
	return m.active.ShouldRenew(attacker, target)
}
func (m *ppMonkCombat) AttackSpeed(attacker *game.Mobile) int {
	return game.MeleeMethod.AttackSpeed(attacker)
}
func (m *ppMonkCombat) AttackDistance(attacker *game.Mobile) int { return 1 }
func (m *ppMonkCombat) AccuracyDefenceType(t game.CombatType) *game.CombatType {
	return m.active.AccuracyDefenceType(t)
}

func registerPriestInPeril(rt *runtime, api *plugins.Api) *priestInPeril {
	q := &priestInPeril{rt: rt, api: api}
	rt.priestInPeril = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "priest_in_peril",
		Name:            "Priest in Peril",
		VarpID:          priestVarp,
		HasVarp:         true,
		VarpValue:       q.wireValue,
		StartedValue:    intPtr(ppStageStarted),
		CompletionValue: intPtr(ppStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 1406, Label: "Prayer"},
		},
		RewardItemID:    intPtr(ppWolfbaneItem),
		RewardItemLabel: "Wolfbane dagger",
		OtherRewards:    []string{"Access to Morytania"},
		BuildJournal:    q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillPrayer, 1406)
			}
		},
	})
	api.PersistAttribute(ppDoorAnsweredAttr, false)
	api.PersistAttribute(ppEssenceHandedAttr, 0)
	api.PersistAttribute(ppBlessingsAttr, 0)
	api.PersistAttribute(ppSouvenirsAttr, 0)
	api.PersistAttribute(ppGateUnlockedAttr, false)
	api.PersistAttribute(ppAwaitingAttr, false)

	guardianRoom := game.NewArea("Paterdomus mausoleum", []game.Boundary{
		game.NewBoundary(3398, 3412, 9896, 9910, 0),
	})
	guardianRoom.CanAttackHook = q.guardianCanAttack
	api.RegisterArea(guardianRoom)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.fillEssenceLine)
	api.OnCustomEvent("npc-dialogue:line", q.agreeToKillDog)
	api.OnCustomEvent("npc-dialogue:line", q.showVoiceHeads)
	api.OnCustomEvent("door:toggle", q.handleLargeDoor)
	api.OnCustomEvent("door:toggle", q.handleMausoleumGate)
	api.OnCustomEvent("ladders:climb", q.claimNorthTrapdoorClimb)
	api.OnNpcDeath(q.handleGuardianDeath)
	api.OnNpcDeath(q.handleHoodedMonkDeath)
	monkIDs := make([]int, 0, len(ppMonkCasters))
	for id := range ppMonkCasters {
		monkIDs = append(monkIDs, id)
	}
	api.RegisterNpcCombatMethodProvider(monkIDs,
		func(npc *game.NPC) any { return newPPMonkCombat() }, false)
	api.OnNpcClick([]int{ppDrezelNPC}, 1, q.talkToDrezel)
	api.OnObjectRoute(q.routeTrapdoor)
	api.OnObjectInteraction(q.handleObject)
	api.OnItemOnObject(q.handleItemOnObject,
		&plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	return q
}

func boolPtr(v bool) *bool { return &v }
