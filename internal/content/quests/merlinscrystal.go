package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Merlin's Crystal (MerlinsCrystal.Quest.js, 822 lines,
// members). Words come from the "Merlin's Crystal" transcript
// page. The plugin supplies the variant selector for King
// Arthur, the Knights of the Round Table, Morgan Le Faye, Sir
// Mordred, Merlin, Thrantax, the candle maker, Arhein and the
// Lady of the Lake/beggar test, plus the prose-condition
// answers, the start hook and the candle / Excalibur /
// crystal / finish conversation actions.
//
// Stages (varp 14): 1 started, 2 asked Gawain, 3 asked
// Lancelot, 4 met Morgan, 5 Excalibur bound, 6 Merlin freed,
// 7 complete. 6 quest points, 1,000 Firemaking XP.
//
// The transcript carries the journal-unfriendly parts, so the
// plugin owns them: the Catherby crate (object 63) cutscene
// into Keep Le Faye, Sir Mordred's death spawning Morgan Le
// Faye, the trapped Merlin spawn by the giant crystal, the
// Port Sarim beggar during the Lady of the Lake's test, the
// beehive wax, the chaos altar check, the ritual drop of bat
// bones (the star scenery itself is absent from the map),
// lighting the black candle and smashing the crystal.

const (
	merlinPage            = "Merlin's Crystal"
	merlinVarp            = 14
	merlinStageStarted    = 1
	merlinStageGawain     = 2
	merlinStageLancelot   = 3
	merlinStageMorgan     = 4
	merlinStageBound      = 5
	merlinStageFreed      = 6
	merlinStageComplete   = 7
	merlinStartHook       = "quest:merlin-s-crystal:start"
	merlinCandleActionID  = "nlk77H"
	merlinReclaimActionID = "eytHdp"
	merlinCrateStepID     = "X6UH6e"
	merlinShatterActionID = "q6WlmM"
	merlinCompleteAction  = "pVUc-a"
	merlinMordredMsgID    = "hIw3H-"
	merlinMorganMsgID     = "wJ33io"
	merlinReadAttr        = "quest.merlin-s-crystal:read-incantation"
	merlinLadyTestAttr    = "quest.merlin-s-crystal:lady-s-test"
	merlinBeggarDoneAttr  = "quest.merlin-s-crystal:beggar-rewarded"
	merlinHiveAttr        = "quest.merlin-s-crystal:hive-repelled"
)

const (
	catherbyCrateObjectID = 63
	giantCrystalObjectID  = 62
	chaosAltarObjectID    = 61
	beehiveObjectID       = 68
	jewellersDoorObjectID = 59
	excaliburItemID       = 35
	blackCandleItemID     = 38
	litBlackCandleItemID  = 32
	bucketOfWaxItemID     = 30
	batBonesItemID        = 530
	breadItemID           = 2309
	thrantaxNPCID         = 3518
	candleMakerNPCID      = 3199
	arheinNPCID           = 3200
	ladyOfLakeNPCID       = 3530
	beggarNPCID           = 3532
	merlinNPCID           = 3529
	merlin2NPCID          = 4059
	morganNPCID           = 3528
	morgan2NPCID          = 4320
	mordredNPCID          = 3527
)

var (
	merlinRitualTile    = game.Location{X: 2780, Y: 3515, Z: 0}
	merlinCrystalTile   = game.Location{X: 2767, Y: 3493, Z: 2}
	merlinTowerTile     = game.Location{X: 2766, Y: 3493, Z: 2}
	merlinCrateArrival  = game.Location{X: 2779, Y: 3400, Z: 0}
	merlinMorganTile    = game.Location{X: 2771, Y: 3403, Z: 2}
	merlinBeggarTile    = game.Location{X: 3016, Y: 3247, Z: 0}
	merlinJewellersDoor = game.Location{X: 3016, Y: 3246, Z: 0}
)

var (
	arthurNPCIDs   = map[int]bool{3531: true, 4340: true, 5871: true, 8047: true}
	morganNPCIDs   = map[int]bool{morganNPCID: true, morgan2NPCID: true}
	merlinNPCIDs   = map[int]bool{merlinNPCID: true, merlin2NPCID: true}
	gawainNPCIDs   = map[int]bool{3520: true, 4348: true, 4351: true, 4356: true}
	lancelotNPCIDs = map[int]bool{3519: true, 4344: true, 4354: true}
)

var (
	merlinMorganVanishSteps = map[string]bool{"N1Z186": true, "J8gccZ": true}
	merlinWrongSteps        = map[string]bool{"vYwlTM": true, "zIiS0O": true}
	merlinBeggarBreadSteps  = map[string]bool{"emEYqa": true, "aS5Xkw": true}
	merlinExcaliburSteps    = map[string]bool{"4DJqdx": true, "IgIzfo": true}
	merlinWrongIncantations = map[string]bool{
		"Snarthtrick Candanto Termon": true,
		"Snarthanto Candon Termtrick": true,
	}
	beekeeperItemIDs = []int{25129, 25131, 25133, 25135, 25137}
)

type merlinKnight struct {
	entrapment, keep, search string
}

var merlinKnights = map[int]merlinKnight{
	3519: {"investigating-merlin-s-entrapment-sir-lancelot", "investigating-keep-le-faye-sir-lancelot", ""},
	4344: {"investigating-merlin-s-entrapment-sir-lancelot", "investigating-keep-le-faye-sir-lancelot", ""},
	3520: {"investigating-merlin-s-entrapment-sir-gawain", "", "searching-for-excalibur-asking-the-knights-sir-gawain"},
	4351: {"investigating-merlin-s-entrapment-sir-gawain", "", "searching-for-excalibur-asking-the-knights-sir-gawain"},
	3521: {"investigating-merlin-s-entrapment-sir-kay", "investigating-keep-le-faye-sir-kay", "searching-for-excalibur-asking-the-knights-sir-kay"},
	4352: {"investigating-merlin-s-entrapment-sir-kay", "investigating-keep-le-faye-sir-kay", "searching-for-excalibur-asking-the-knights-sir-kay"},
	3522: {"investigating-merlin-s-entrapment-sir-bedivere", "investigating-keep-le-faye-sir-bedivere", "searching-for-excalibur-asking-the-knights-sir-bedivere"},
	3523: {"investigating-merlin-s-entrapment-sir-tristram", "investigating-keep-le-faye-sir-tristram", "searching-for-excalibur-asking-the-knights-sir-tristram"},
	3524: {"investigating-merlin-s-entrapment-sir-pelleas", "investigating-keep-le-faye-sir-pelleas", "searching-for-excalibur-asking-the-knights-sir-pelleas"},
	4350: {"investigating-merlin-s-entrapment-sir-pelleas", "investigating-keep-le-faye-sir-pelleas", "searching-for-excalibur-asking-the-knights-sir-pelleas"},
	3525: {"investigating-merlin-s-entrapment-sir-lucan", "investigating-keep-le-faye-sir-lucan", "searching-for-excalibur-asking-the-knights-sir-lucan"},
	3526: {"investigating-merlin-s-entrapment-sir-palomedes", "investigating-keep-le-faye-sir-palomedes", "searching-for-excalibur-asking-the-knights-sir-palomedes"},
}

type merlinsCrystal struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	tracked map[*game.Player]map[string]*game.NPC
}

func (m *merlinsCrystal) wielded(p *game.Player, itemID int) bool {
	return p != nil && p.Equipment() != nil &&
		p.Equipment().GetWeapon().ID() == itemID
}

// ownsExcalibur: inventory, bank or weapon slot.
func (m *merlinsCrystal) ownsExcalibur(p *game.Player) bool {
	return p83Owned(p, excaliburItemID) || m.wielded(p, excaliburItemID)
}

// carriesExcalibur: in hand; a banked sword does not count.
func (m *merlinsCrystal) carriesExcalibur(p *game.Player) bool {
	return p81Has(p, excaliburItemID, 1) || m.wielded(p, excaliburItemID)
}

// canRepeatLadyTest: losing Excalibur must not strand the
// quest; while the sword is missing the test can be repeated.
func (m *merlinsCrystal) canRepeatLadyTest(p *game.Player) bool {
	if !m.quest.IsStarted(p) || m.quest.IsComplete(p) {
		return false
	}
	stage := m.quest.GetStage(p)
	if stage < merlinStageMorgan || stage >= merlinStageFreed {
		return false
	}
	return !m.ownsExcalibur(p)
}

func merlinJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= merlinStageComplete:
		return []string{
			"<str>I freed Merlin from his crystal and was made</str>",
			"<str>a Knight of the Round Table.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= merlinStageFreed:
		return []string{"I freed Merlin. I should report back to <col=800000>King Arthur</col>."}
	case stage >= merlinStageBound:
		return []string{"Thrantax bound the spell to Excalibur. I can now smash <col=800000>Merlin's crystal</col>."}
	case stage >= merlinStageMorgan:
		return []string{
			"I must drop <col=800000>bat bones</col> on the magic symbol north-east of Camelot",
			"while carrying a <col=800000>lit black candle</col>, then shatter the crystal with",
			"<col=800000>Excalibur</col>.",
		}
	case stage >= merlinStageLancelot:
		return []string{"I can hide in <col=800000>Arhein's crate</col> in Catherby to reach Keep Le Faye."}
	case stage >= merlinStageGawain:
		return []string{"Morgan Le Faye is responsible. <col=800000>Sir Lancelot</col> may know how to enter her keep."}
	case stage >= merlinStageStarted:
		return []string{"The <col=800000>Knights of the Round Table</col> may know who trapped Merlin."}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>King Arthur</col>",
			"in Camelot Castle.",
		}
	}
}

func merlinKnightVariant(k merlinKnight, stage int) string {
	if stage >= merlinStageLancelot && k.search != "" {
		return k.search
	}
	if stage >= merlinStageGawain && k.keep != "" {
		return k.keep
	}
	return k.entrapment
}

func (m *merlinsCrystal) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := m.quest.GetStage(p)
	if arthurNPCIDs[npcID] {
		if m.quest.IsComplete(p) {
			return p81Variant("King Arthur", "standard-dialogue-after-completing-merlin-s-crystal")
		}
		switch {
		case stage >= merlinStageFreed:
			return p81Variant(merlinPage, "finishing-up")
		case stage >= merlinStageStarted:
			return p81Variant(merlinPage, "starting-off-subsequent-dialogue")
		default:
			return p81Variant(merlinPage, "starting-off")
		}
	}
	if k, ok := merlinKnights[npcID]; ok {
		if stage < merlinStageStarted {
			return nil
		}
		return p81Variant(merlinPage, merlinKnightVariant(k, stage))
	}
	if morganNPCIDs[npcID] {
		if stage < merlinStageLancelot || stage >= merlinStageBound {
			return nil
		}
		return p81Variant(merlinPage, "inside-keep-le-faye-defeating-sir-mordred")
	}
	if npcID == mordredNPCID {
		return p81Variant(merlinPage, "inside-keep-le-faye-encountering-sir-mordred")
	}
	if merlinNPCIDs[npcID] {
		if npcID != merlinNPCID || stage < merlinStageFreed {
			return nil
		}
		return p81Variant(merlinPage, "smashing-talking-to-merlin-again")
	}
	if npcID == thrantaxNPCID {
		return p81Variant(merlinPage,
			"performing-the-ritual-dropping-bat-bones-on-the-ritual-circle-with-a-lit-black-candle-after-reading-the-incantation")
	}
	if npcID == candleMakerNPCID {
		if stage < merlinStageMorgan || stage >= merlinStageBound {
			return nil
		}
		if p81Has(p, bucketOfWaxItemID, 1) {
			return p81Variant(merlinPage, "obtaining-the-black-candle-returning-to-the-candle-maker")
		}
		return p81Variant(merlinPage, "obtaining-the-black-candle-talking-to-the-candle-maker")
	}
	if npcID == arheinNPCID {
		if stage >= merlinStageLancelot && stage < merlinStageMorgan {
			return p81Variant(merlinPage, "infiltrating-the-keep-talking-to-arhein")
		}
		return nil
	}
	if npcID == ladyOfLakeNPCID {
		if m.quest.IsComplete(p) {
			return p81Variant("The Lady of the Lake", "after-completing-merlin-s-crystal")
		}
		if stage >= merlinStageMorgan && stage < merlinStageBound {
			return p81Variant(merlinPage, "searching-for-excalibur-the-lady-of-the-lake")
		}
		if m.canRepeatLadyTest(p) {
			return p81Variant(merlinPage, "searching-for-excalibur-the-lady-of-the-lake")
		}
		return nil
	}
	if npcID == beggarNPCID {
		if !m.quest.IsStarted(p) || m.quest.IsComplete(p) {
			return nil
		}
		if !p81Flag(p, merlinLadyTestAttr) {
			return nil
		}
		if p81Flag(p, merlinBeggarDoneAttr) && !m.canRepeatLadyTest(p) {
			return nil
		}
		if stage < merlinStageMorgan || stage >= merlinStageFreed {
			return nil
		}
		if p81Has(p, breadItemID, 1) {
			return p81Variant(merlinPage, "searching-for-excalibur-attempting-to-enter-the-jewellery-shop")
		}
		return p81Variant(merlinPage, "searching-for-excalibur-talking-to-the-beggar-again-if-they-were-not-given-bread-initially")
	}
	return nil
}

func (m *merlinsCrystal) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := m.quest.GetStage(p)
	switch {
	case strings.Contains(value, "does not have the bucket of wax"):
		return p81Answer(!p81Has(p, bucketOfWaxItemID, 1))
	case strings.Contains(value, "has the bucket of wax"):
		return p81Answer(p81Has(p, bucketOfWaxItemID, 1))
	case strings.Contains(value, "has no bread"):
		return p81Answer(!p81Has(p, breadItemID, 1))
	case strings.Contains(value, "has bread"):
		return p81Answer(p81Has(p, breadItemID, 1))
	case strings.Contains(value, "does not have excalibur in their bank or inventory"):
		return p81Answer(!m.ownsExcalibur(p))
	case strings.Contains(value, "has excalibur in their bank or inventory"):
		return p81Answer(m.ownsExcalibur(p))
	case strings.Contains(value, "has at least 500 coins"):
		return p81Answer(p81Has(p, coinsItemID, 500))
	case strings.Contains(value, "does not have at least 500 coins"):
		return p81Answer(!p81Has(p, coinsItemID, 500))
	case strings.Contains(value, "doesn't have excalibur but has a hammer"):
		return p81Answer(!m.carriesExcalibur(p) && p81Has(p, hammerItemID, 1))
	case strings.Contains(value, "doesn't have excalibur"):
		return p81Answer(!m.carriesExcalibur(p) && !p81Has(p, hammerItemID, 1))
	case strings.Contains(value, "excalibur but doesn't have thrantax"):
		return p81Answer(m.carriesExcalibur(p) && stage < merlinStageBound)
	case strings.Contains(value, "excalibur and thrantax"):
		return p81Answer(m.carriesExcalibur(p) && stage >= merlinStageBound)
	}
	return nil
}

func (m *merlinsCrystal) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !arthurNPCIDs[event.NPCID] || event.Hook != merlinStartHook {
		return
	}
	if m.quest.GetStage(event.Player) < merlinStageStarted {
		m.quest.SetStage(event.Player, merlinStageStarted)
	}
}

func (m *merlinsCrystal) advanceTo(p *game.Player, stage int) {
	if m.quest.GetStage(p) < stage {
		m.quest.SetStage(p, stage)
	}
}

// ---- owner-only quest NPCs ----

func (m *merlinsCrystal) spawnTracked(p *game.Player, key string, id int, tile game.Location) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	if m.tracked == nil {
		m.tracked = map[*game.Player]map[string]*game.NPC{}
	}
	entry := m.tracked[p]
	if entry == nil {
		entry = map[string]*game.NPC{}
		m.tracked[p] = entry
	}
	if entry[key] != nil {
		return
	}
	if npc := p81SpawnOwner(m.api, id, tile, p); npc != nil {
		npc.SetOwner(p)
		entry[key] = npc
	}
}

func (m *merlinsCrystal) removeTracked(p *game.Player, key string) {
	entry := m.tracked[p]
	if entry == nil || entry[key] == nil {
		return
	}
	if m.api != nil {
		m.api.RemoveNpc(entry[key])
	}
	delete(entry, key)
}

func (m *merlinsCrystal) clearTracked(p *game.Player) {
	if p == nil {
		return
	}
	for _, npc := range m.tracked[p] {
		if m.api != nil {
			m.api.RemoveNpc(npc)
		}
	}
	delete(m.tracked, p)
}

func (m *merlinsCrystal) ensureTowerMerlin(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	if !m.quest.IsStarted(p) || m.quest.GetStage(p) < merlinStageFreed {
		m.removeTracked(p, "merlin")
		return
	}
	m.spawnTracked(p, "merlin", merlinNPCID, merlinTowerTile)
}

func (m *merlinsCrystal) ensureBeggar(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	if !p81Flag(p, merlinLadyTestAttr) {
		return
	}
	if p81Flag(p, merlinBeggarDoneAttr) && !m.canRepeatLadyTest(p) {
		return
	}
	m.spawnTracked(p, "beggar", beggarNPCID, merlinBeggarTile)
}

// merlinObjectHider is the session ObjectSync hide/show
// surface (ObjectManager.hideMapObjectFor upstream).
type merlinObjectHider interface {
	HideMapObjectFor(id, x, y, z int) bool
	ShowMapObjectFor(id, x, y, z int)
}

type merlinObjectsAccessor interface {
	Objects() merlinObjectHider
}

// ensureCrystal: once Merlin is freed the crystal is gone for
// that player; it is back after the quest.
func (m *merlinsCrystal) ensureCrystal(p *game.Player) {
	if p == nil || p.IsPlayerBot() || p.Session == nil {
		return
	}
	acc, ok := p.Session.(merlinObjectsAccessor)
	if !ok || acc.Objects() == nil {
		return
	}
	tile := merlinCrystalTile
	if m.quest.IsStarted(p) && m.quest.GetStage(p) == merlinStageFreed {
		acc.Objects().HideMapObjectFor(giantCrystalObjectID, tile.X, tile.Y, tile.Z)
	} else {
		acc.Objects().ShowMapObjectFor(giantCrystalObjectID, tile.X, tile.Y, tile.Z)
	}
}

func (m *merlinsCrystal) ensureQuestNpcs(p *game.Player) {
	m.ensureCrystal(p)
	m.ensureTowerMerlin(p)
	m.ensureBeggar(p)
}

// ---- conversations ----

func (m *merlinsCrystal) destroyBlackCandle(p *game.Player) {
	if p81Has(p, litBlackCandleItemID, 1) {
		p81Delete(p, litBlackCandleItemID, 1)
		return
	}
	if p81Has(p, blackCandleItemID, 1) {
		p81Delete(p, blackCandleItemID, 1)
	}
}

func (m *merlinsCrystal) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Option
	if gawainNPCIDs[npcID] && text == "Do you know how Merlin got trapped?" {
		m.advanceTo(p, merlinStageGawain)
		return
	}
	if lancelotNPCIDs[npcID] && text == "Any ideas on how to get into Morgan Le Faye's stronghold?" {
		m.advanceTo(p, merlinStageLancelot)
		return
	}
	if morganNPCIDs[npcID] {
		if text == "OK I will do all that." || text == "Ok then." {
			m.advanceTo(p, merlinStageMorgan)
			m.removeTracked(p, "morgan")
		}
		return
	}
	if npcID == thrantaxNPCID {
		if text == "Snarthon Candtrick Termanto" {
			m.advanceTo(p, merlinStageBound)
			m.removeTracked(p, "thrantax")
			return
		}
		if merlinWrongIncantations[text] {
			m.destroyBlackCandle(p)
		}
		return
	}
	if npcID == ladyOfLakeNPCID && text == "I seek the sword Excalibur." {
		p81SetFlag(p, merlinLadyTestAttr, true)
		m.ensureBeggar(p)
	}
}

func (m *merlinsCrystal) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	switch {
	case stepID == merlinCandleActionID && npcID == candleMakerNPCID:
		if !p81Has(p, bucketOfWaxItemID, 1) {
			return
		}
		if p81Has(p, blackCandleItemID, 1) || p81Has(p, litBlackCandleItemID, 1) {
			p.SendMessage("You already have a black candle.")
			return
		}
		p81Delete(p, bucketOfWaxItemID, 1)
		p81Give(p, blackCandleItemID, 1)
	case stepID == merlinReclaimActionID && npcID == ladyOfLakeNPCID:
		if m.ownsExcalibur(p) {
			return
		}
		if !p81Has(p, coinsItemID, 500) {
			return
		}
		if p81FreeSlots(p) < 1 && p81Has(p, coinsItemID, 501) {
			p.SendMessage("You need a free inventory space to receive Excalibur.")
			return
		}
		p81Delete(p, coinsItemID, 500)
		p81Give(p, excaliburItemID, 1)
	case stepID == merlinShatterActionID:
		m.advanceTo(p, merlinStageFreed)
		m.removeTracked(p, "merlin")
		m.ensureCrystal(p)
		m.ensureTowerMerlin(p)
	case stepID == merlinCompleteAction && arthurNPCIDs[npcID]:
		if !m.quest.IsComplete(p) {
			m.quest.Complete(p, CompleteOptions{})
		}
		m.ensureCrystal(p)
	case merlinBeggarBreadSteps[stepID]:
		if p81Has(p, breadItemID, 1) {
			p81Delete(p, breadItemID, 1)
		}
	case merlinExcaliburSteps[stepID]:
		if !m.ownsExcalibur(p) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for Excalibur.")
				return
			}
			p81Give(p, excaliburItemID, 1)
		}
		p81SetFlag(p, merlinBeggarDoneAttr, true)
		m.removeTracked(p, "beggar")
	case stepID == merlinCrateStepID:
		loc := p.Location()
		if absInt(loc.X-merlinCrateArrival.X) > 10 || absInt(loc.Y-merlinCrateArrival.Y) > 10 {
			p81Move(p, merlinCrateArrival)
		}
	case merlinMorganVanishSteps[stepID]:
		m.removeTracked(p, "morgan")
	case merlinWrongSteps[stepID]:
		m.destroyBlackCandle(p)
		p.SendMessage(event.Text)
	case stepID == merlinMorganMsgID || stepID == merlinMordredMsgID:
		p.SendMessage(event.Text)
	}
}

// handleNpcDeath: Sir Mordred yields; Morgan Le Faye appears
// for whoever struck the blow.
func (m *merlinsCrystal) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != mordredNPCID || event.Killer == nil {
		return
	}
	p := event.Killer
	if !m.quest.IsStarted(p) {
		return
	}
	stage := m.quest.GetStage(p)
	if stage < merlinStageLancelot || stage >= merlinStageMorgan {
		return
	}
	m.spawnTracked(p, "morgan", morganNPCID, merlinMorganTile)
	scheduleLater(m.rt, 1, func() {
		if !p.IsRegistered() {
			return
		}
		m.rt.startTranscript(p, morganNPCID, merlinPage,
			"inside-keep-le-faye-defeating-sir-mordred", nil)
	})
}

// ---- objects, items and the ritual ----

func (m *merlinsCrystal) hideInCatherbyCrate(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != catherbyCrateObjectID {
		return false
	}
	stage := m.quest.GetStage(event.Player)
	if stage < merlinStageLancelot || stage >= merlinStageComplete {
		return false
	}
	m.rt.startTranscript(event.Player, arheinNPCID, merlinPage,
		"infiltrating-the-keep-hiding-in-arhein-s-crate", nil)
	return true
}

// enterJewelleryShop claims the jeweller's door during the
// Lady of the Lake's test: the beggar appears and her plea
// starts, the door stays shut until the test is passed.
func (m *merlinsCrystal) enterJewelleryShop(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != jewellersDoorObjectID {
		return
	}
	option := ""
	if request.Definition != nil {
		interactions := request.Definition.Interactions()
		if request.ClickType >= 1 && request.ClickType <= len(interactions) {
			option = interactions[request.ClickType-1]
		}
	}
	if option != "" && option != "Open" {
		return
	}
	loc := request.Location
	if request.Object != nil {
		loc = request.Object.Location()
	}
	if loc != merlinJewellersDoor {
		return
	}
	p := request.Player
	if !p81Flag(p, merlinLadyTestAttr) {
		return
	}
	if p81Flag(p, merlinBeggarDoneAttr) && !m.canRepeatLadyTest(p) {
		return
	}
	stage := m.quest.GetStage(p)
	if stage < merlinStageMorgan || stage >= merlinStageFreed {
		return
	}
	m.ensureBeggar(p)
	m.rt.startTranscript(p, beggarNPCID, merlinPage,
		"searching-for-excalibur-attempting-to-enter-the-jewellery-shop", nil)
	request.Handled = true
}

func (m *merlinsCrystal) smashCrystal(p *game.Player) {
	if m.quest.GetStage(p) >= merlinStageFreed {
		p.SendMessage("The giant crystal lies shattered.")
		return
	}
	m.rt.startTranscript(p, merlinNPCID, merlinPage, "smashing", nil)
}

func (m *merlinsCrystal) smashGiantCrystal(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != giantCrystalObjectID {
		return false
	}
	m.smashCrystal(event.Player)
	return true
}

func (m *merlinsCrystal) excaliburOnCrystal(event *plugins.ItemOnObjectEvent) bool {
	m.smashCrystal(event.Player)
	return true
}

func (m *merlinsCrystal) checkChaosAltar(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != chaosAltarObjectID {
		return false
	}
	p := event.Player
	stage := m.quest.GetStage(p)
	if stage < merlinStageMorgan || stage >= merlinStageBound {
		return false
	}
	p81SetFlag(p, merlinReadAttr, true)
	m.rt.startTranscript(p, thrantaxNPCID, merlinPage, "searching-the-altar-for-the-spell", nil)
	return true
}

func (m *merlinsCrystal) wearingBeekeeperOutfit(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	worn := map[int]bool{}
	for _, item := range p.Equipment().Items() {
		worn[item.ID()] = true
	}
	for _, id := range beekeeperItemIDs {
		if !worn[id] {
			return false
		}
	}
	return true
}

func (m *merlinsCrystal) collectWax(p *game.Player) bool {
	if !p81Has(p, bucketItemID, 1) {
		p.SendMessage("I need an empty bucket to collect the wax.")
		return true
	}
	if !p81Flag(p, merlinHiveAttr) && !m.wearingBeekeeperOutfit(p) {
		p.SendMessage("Bees fly out of the hive and sting you!")
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(2, game.HitMaskRed)})
		}
		p.SendMessage("Maybe you can find something to drive them away briefly.")
		m.rt.emitEvent("bees:stung", map[string]any{"player": p})
		return true
	}
	p81Delete(p, bucketItemID, 1)
	p81Give(p, bucketOfWaxItemID, 1)
	p81SetFlag(p, merlinHiveAttr, false)
	p.SendMessage("You collect a bucket of wax from the beehive.")
	return true
}

func (m *merlinsCrystal) repellentOnHive(event *plugins.ItemOnObjectEvent) bool {
	if event.ObjectID != beehiveObjectID {
		return false
	}
	p81SetFlag(event.Player, merlinHiveAttr, true)
	event.Player.SendMessage("You spray the beehive with the insect repellent. The bees calm down.")
	return true
}

func (m *merlinsCrystal) bucketOnHive(event *plugins.ItemOnObjectEvent) bool {
	if event.ObjectID != beehiveObjectID {
		return false
	}
	return m.collectWax(event.Player)
}

func (m *merlinsCrystal) takeFromHive(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != beehiveObjectID {
		return false
	}
	return m.collectWax(event.Player)
}

func (m *merlinsCrystal) lightBlackCandle(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	p81Delete(p, blackCandleItemID, 1)
	p81Give(p, litBlackCandleItemID, 1)
	p.SendMessage("You light the black candle.")
	return true
}

// batBonesOnCircle: dropping bat bones inside the ritual
// circle. The words have to be learnt first and a lit black
// candle carried, then Thrantax appears.
func (m *merlinsCrystal) batBonesOnCircle(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil || event.ItemID != batBonesItemID {
		return
	}
	p := event.Player
	stage := m.quest.GetStage(p)
	if stage < merlinStageMorgan || stage >= merlinStageBound || m.quest.IsComplete(p) {
		return
	}
	loc := p.Location()
	if loc.Z != merlinRitualTile.Z ||
		absInt(loc.X-merlinRitualTile.X) > 1 ||
		absInt(loc.Y-merlinRitualTile.Y) > 1 {
		return
	}
	const summonVariant = "performing-the-ritual-dropping-bat-bones-on-the-ritual-circle-with-a-lit-black-candle-after-reading-the-incantation"
	if !p81Flag(p, merlinReadAttr) {
		event.Handled = true
		m.rt.startTranscript(p, thrantaxNPCID, merlinPage,
			"performing-the-ritual-dropping-bat-bones-on-the-ritual-circle-with-a-lit-black-candle-without-having-read-the-incantation", nil)
		return
	}
	if !p81Has(p, litBlackCandleItemID, 1) {
		event.Handled = true
		m.rt.startTranscript(p, thrantaxNPCID, merlinPage,
			"performing-the-ritual-dropping-bat-bones-on-the-ritual-circle-without-a-lit-black-candle", nil)
		return
	}
	event.Handled = true
	p81Delete(p, batBonesItemID, 1)
	m.spawnTracked(p, "thrantax", thrantaxNPCID, merlinRitualTile)
	m.rt.startTranscript(p, thrantaxNPCID, merlinPage, summonVariant, nil)
}

func merlinReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillFiremaking, 1000)
}

func registerMerlinsCrystal(rt *runtime, api *plugins.Api) *merlinsCrystal {
	m := &merlinsCrystal{rt: rt, api: api, tracked: map[*game.Player]map[string]*game.NPC{}}
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "merlins_crystal",
		Name:            "Merlin's Crystal",
		VarpID:          merlinVarp,
		HasVarp:         true,
		StartedValue:    intPtr(merlinStageStarted),
		CompletionValue: intPtr(merlinStageComplete),
		QuestPoints:     6,
		XPRewards: []XPReward{
			{SkillID: game.SkillFiremaking, Amount: 1000, Label: "Firemaking"},
		},
		ScrollItemID:    intPtr(excaliburItemID),
		RewardItemLabel: "Excalibur",
		OtherRewards:    []string{"Become a Knight of the Round Table"},
		BuildJournal:    merlinJournal,
		OnReward:        merlinReward,
	})
	api.PersistAttribute(merlinReadAttr, false)
	api.PersistAttribute(merlinLadyTestAttr, false)
	api.PersistAttribute(merlinBeggarDoneAttr, false)
	api.PersistAttribute(merlinHiveAttr, false)
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("door:toggle", m.enterJewelleryShop)
	api.OnObjectInteractionNamed("Crate", map[string]plugins.ObjectInteractionHandler{
		"Hide-in": m.hideInCatherbyCrate,
	})
	api.OnObjectInteractionNamed("Giant crystal", map[string]plugins.ObjectInteractionHandler{
		"Smash": m.smashGiantCrystal,
	})
	api.OnObjectInteractionNamed("Chaos altar", map[string]plugins.ObjectInteractionHandler{
		"Check": m.checkChaosAltar,
	})
	api.OnObjectInteractionNamed("Beehive", map[string]plugins.ObjectInteractionHandler{
		"Take-from": m.takeFromHive,
	})
	noted := false
	api.OnItemOnObjectNamed("Excalibur", "Giant crystal", m.excaliburOnCrystal, nil)
	api.OnItemOnObjectNamed("Insect repellent", "Beehive", m.repellentOnHive, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Bucket", "Beehive", m.bucketOnHive, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItemNamed("Tinderbox", "Black candle", m.lightBlackCandle, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemDropPolicy(m.batBonesOnCircle)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{MinX: 2764, MaxX: 2771, MinY: 3489, MaxY: 3496, Levels: []int{2}},
		func(event *plugins.ZoneEvent) {
			if event != nil {
				m.ensureQuestNpcs(event.Player)
			}
		})
	api.OnZoneEnter(&plugins.Zone{MinX: 3010, MaxX: 3020, MinY: 3242, MaxY: 3254, Levels: []int{0}},
		func(event *plugins.ZoneEvent) {
			if event != nil {
				m.ensureQuestNpcs(event.Player)
			}
		})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			m.ensureQuestNpcs(event.Player)
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			m.clearTracked(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			m.clearTracked(event.Player)
		}
	})
	return m
}
