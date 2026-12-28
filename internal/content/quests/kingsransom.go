package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// King's Ransom (members), ported from
// KingsRansom.Quest.js (1,498 lines) plus
// Riddle.KingsRansom.js (60 lines). Words come from the
// "King's Ransom" transcript page, plus the "Gossip"
// page's after-quest line and the "Guard (Sinclair
// Mansion)" page's post-quest line. This supplies the
// Talk-to selection for every quest NPC, the
// prose-condition answers, the evidence gathering
// (window, scrap-paper spawn, address form, bookcase),
// the trial (witness menu, testimony proof actions,
// verdict), the Keep Le Faye jail (vent, lockpick door,
// grail riddle), the fortress infiltration (black-armour
// gate, animate-rock freeing of Arthur) and the reward.
//
// Stages (varbit 3888 "kr_quest", varp 1049 bits 0-7):
// 5 started, 10 investigate, 15 evidence shown, 20
// history learned, 25 Anna met, 30 attorney, 35 verdict,
// 40 statue, 45 jail, 50 Merlin briefed, 55 Merlin
// escaped, 65 cell open, 70 grail recovered, 75
// Cromperty, 80 Arthur freed, 85 complete (wire 90; 85
// on the wire once the disguise is given). Rewards: 1
// QP, 33,000 Defence XP, 5,000 Magic XP, antique lamp
// (5,000 XP in any skill over 50, through xpreward),
// Knight Waves access. Completing this quest is what
// unlocks Chivalry/Piety in prayerunlocks (key
// "kings_ransom").
//
// Gaps (upstream's, kept): the black-armour gate is
// enforced on the basement ladder, not the fortress
// wall push; no Telekinetic Grab / Mastermind interface
// (knights' hand-outs supply a lockpick, the cell door
// plays the success message); a wrong grail box
// teleports with 5 damage, stat drain skipped; venting
// lands at the Catherby docks; trial witnesses are not
// spawned; evidence is presented by menu and not
// consumed; the scrap paper is registered per player.
// No Knight Waves training grounds here: the squire
// emits "knight-waves:squire" and falls back to the
// quest's own line unanswered. The grail-box and paper
// interfaces resolve by gameval name through the
// runtime seam (kr_jewellery_boxes, kr_address_form,
// kr_scrap_paper); the boxes fall back to cache group
// 390, the papers fail closed without the resolver.

const (
	krPage       = "King's Ransom"
	krGossipPage = "Gossip"
	krGuardPage  = "Guard (Sinclair Mansion)"
	krStartHook  = "quest:king-s-ransom:start"

	krVarp   = 1049
	krVarbit = 3888

	krStageStarted     = 5
	krStageInvestigate = 10
	krStageEvidence    = 15
	krStageHistory     = 20
	krStageAnnaMet     = 25
	krStageAttorney    = 30
	krStageVerdict     = 35
	krStageStatue      = 40
	krStageJail        = 45
	krStageMerlin      = 50
	krStageEscaped     = 55
	krStageCellOpen    = 65
	krStageGrail       = 70
	krStageCromperty   = 75
	krStageFreed       = 80
	krStageComplete    = 85

	krScrapPaperItem  = 11681
	krAddressFormItem = 11680
	krBlackHelmItem   = 11678
	krHairClipItem    = 11682
	krAntiqueLampItem = 11679
	krAnimateRockItem = 4428
	krHolyGrailItem   = 19
	krThreadItem      = 1809
	krBronzeMedItem   = 1139
	krIronChainItem   = 1101
	krBlackFullHelm   = 1165
	krBlackPlatebody  = 1125
	krVodkaItem       = 2015
	krAirRuneItem     = 556
	krLawRuneItem     = 563
	krVialItem        = 229
	krSharkItem       = 385
	krLogsItem        = 1511
	krLockpickItem    = 1523
	krLampXP          = 5000
	krLampMinLevel    = 50

	krGossipNPC        = 4219
	krMansionGuardNPC  = 4218
	krCourtGuard1NPC   = 4335
	krCourtGuard2NPC   = 4336
	krProsecutorNPC    = 4337
	krCourtAnnaNPC     = 1995
	krTrialAnnaNPC     = 4220
	krDonovanNPC       = 4212
	krPierreNPC        = 4213
	krHobbesNPC        = 4214
	krLouisaNPC        = 4215
	krMaryNPC          = 4216
	krStanfordNPC      = 4217
	krJailMerlinNPC    = 4341
	krMerlinNPC        = 3529
	krMerlin2NPC       = 4059
	krBasementArthur   = 4339
	krArthurNPC        = 3531
	krCrompertyNPC     = 8480
	krCromperty2NPC    = 8481
	krCrompertyArdyNPC = 5314
	krSquireNPC        = 4353
	krMorganNPC        = 3528
	krBlackKnightNPC   = 1545
	krSirKayJailNPC    = 4352

	krWindowObj         = 26123
	krBookcaseObj       = 26053
	krStatueObj         = 26073
	krVentObj           = 25880
	krCellDoorObj       = 25876
	krGrailTableObj     = 2650
	krJudgeObj          = 25956
	krCourtGateObj      = 26042
	krCourtStairsObj    = 26017
	krArthurStatueObj   = 25942
	krArthurStatueMulti = 25943
	krCamelotGate1Obj   = 26081
	krCamelotGate2Obj   = 26082
	krSinclairGate1Obj  = 2664
	krSinclairGate2Obj  = 2665
	krLadderDownObj     = 25843
	krLadderUpObj       = 25844

	krEvidenceForm  = 1 << 0
	krEvidencePaper = 1 << 1
	krEvidenceHelm  = 1 << 2
	krEvidenceAll   = krEvidenceForm | krEvidencePaper | krEvidenceHelm

	krHistoryFamily  = 1 << 0
	krHistoryMansion = 1 << 1
	krHistoryAnna    = 1 << 2
	krHistoryAll     = krHistoryFamily | krHistoryMansion | krHistoryAnna

	krRebuttalDagger = 1 << 0
	krRebuttalThread = 1 << 1
	krRebuttalPoison = 1 << 2
	krRebuttalNight  = 1 << 3
	krRebuttalAll    = krRebuttalDagger | krRebuttalThread |
		krRebuttalPoison | krRebuttalNight

	krEvidenceAttr = "quest.kings_ransom.evidence"
	krHistoryAttr  = "quest.kings_ransom.history"
	krRebuttalAttr = "quest.kings_ransom.rebuttal"
	krHandoutAttr  = "quest.kings_ransom.handouts"
	krDisguiseAttr = "quest.kings_ransom.disguise-given"

	krGrailBoxGroupFallback = 390
	krGrailToggleChild      = 8
	krGrailFirstBoxChild    = 9
	krGrailBoxCount         = 9
	krGrailCorrectBox       = 8
	krShowRiddleScript      = 171
)

var (
	krAnnaNPCs = map[int]bool{
		967: true, 969: true, krCourtAnnaNPC: true, krTrialAnnaNPC: true,
	}
	krArthurNPCs = map[int]bool{
		krArthurNPC: true, 4340: true, 5871: true, 8047: true,
	}
	krCrompertyNPCs = map[int]bool{
		krCrompertyNPC: true, krCromperty2NPC: true, krCrompertyArdyNPC: true,
	}
	krJailKnights = map[int]string{
		4350: "pelleas", 4351: "gawain", 4352: "kay",
	}
	krKeepKnights = map[int]string{
		4342: "lucan", 4344: "lancelot", 4345: "bedivere",
		4346: "tristram", 4347: "pelleas", 4348: "gawain",
		4349: "kay",
	}
	krServants = map[int]string{
		krDonovanNPC: "donovan", krPierreNPC: "pierre",
		krHobbesNPC: "hobbes", krLouisaNPC: "louisa",
		krMaryNPC: "mary", krStanfordNPC: "stanford",
	}
	krLockpickItems = map[int]bool{1523: true, 1524: true}
	krGraniteItems  = map[int]bool{
		6979: true, 6981: true, 6983: true,
		6980: true, 6982: true, 6984: true,
	}
	krBlackLegItems = map[int]bool{1077: true, 1089: true}
	krArthurStatues = map[int]bool{
		krArthurStatueObj: true, krArthurStatueMulti: true,
	}
	krCamelotGates  = map[int]bool{krCamelotGate1Obj: true, krCamelotGate2Obj: true}
	krSinclairGates = map[int]bool{krSinclairGate1Obj: true, krSinclairGate2Obj: true}

	krScrapPaperTile  = game.Location{X: 2746, Y: 3580, Z: 0}
	krJailTile        = game.Location{X: 1904, Y: 4275, Z: 0}
	krTrialTile       = game.Location{X: 1819, Y: 4270, Z: 0}
	krTrialAnnaTile   = game.Location{X: 1817, Y: 4270, Z: 0}
	krCourtReturnTile = game.Location{X: 2737, Y: 3470, Z: 0}
	krSecretRoomTile  = game.Location{X: 3016, Y: 3518, Z: 0}
	krBasementTile    = game.Location{X: 1867, Y: 4244, Z: 0}
	krVentExitTile    = game.Location{X: 2779, Y: 3400, Z: 0}
	krArdougneCave    = game.Location{X: 2611, Y: 3220, Z: 0}
	krWindowTile      = game.Location{X: 2748, Y: 3577, Z: 0}
	krCellDoorTile    = game.Location{X: 1904, Y: 4273, Z: 0}

	krKeepBounds     = krBounds{1689, 1701, 4250, 4264}
	krJailBounds     = krBounds{1895, 1912, 4260, 4286}
	krBasementBounds = krBounds{1855, 1880, 4225, 4255}

	krKnightHandouts = map[string]struct{ bit, item int }{
		"QqfR-m": {1 << 0, krVodkaItem},
		"eTmq_u": {1 << 1, krAirRuneItem},
		"ahWElu": {1 << 2, krSharkItem},
		"QjS9Gx": {1 << 3, krLawRuneItem},
		"UWmusj": {1 << 4, krLockpickItem},
		"8FOg7Q": {1 << 5, krLogsItem},
	}
	krTrialWitnesses = map[string]struct {
		npcID   int
		variant string
	}{
		"handyman":    {krDonovanNPC, "trials-and-tribulations-donovan"},
		"dog handler": {krPierreNPC, "trials-and-tribulations-pierre"},
		"butler":      {krHobbesNPC, "trials-and-tribulations-talking-to-hobbes"},
		"maid":        {krMaryNPC, "trials-and-tribulations-mary"},
	}
)

type krBounds struct{ minX, maxX, minY, maxY int }

func (b krBounds) contains(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= b.minX && loc.X <= b.maxX &&
		loc.Y >= b.minY && loc.Y <= b.maxY
}

type kingsRansomQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	trialAnnas     map[*game.Player]*game.NPC
	witnessPending map[*game.Player]bool
	grailOpen      map[*game.Player]bool
}

func (k *kingsRansomQuest) stage(p *game.Player) int { return k.quest.GetStage(p) }

func (k *kingsRansomQuest) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(k.rt, p, key)
}

func (k *kingsRansomQuest) giveItem(p *game.Player, itemID int) bool {
	if !p81Has(p, itemID, 1) && p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory slot.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func krAddBit(p *game.Player, key string, flag int) {
	p.SetAttribute(key, p81Attr(p, key)|flag)
}

func (k *kingsRansomQuest) play(p *game.Player, npcID int, variant string) bool {
	return k.rt.startTranscript(p, npcID, krPage, variant, nil)
}

func (k *kingsRansomQuest) playPage(p *game.Player, npcID int, page, variant string) bool {
	return k.rt.startTranscript(p, npcID, page, variant, nil)
}

// whenIdle runs action once the chatbox clears (a menu
// still owns it), polling every tick.
func (k *kingsRansomQuest) whenIdle(p *game.Player, action func()) {
	chatting := func() bool {
		if manager := p.GetDialogueManager(); manager != nil &&
			manager.IsActive() {
			return true
		}
		if registry := k.api.MultiChatboxPrompt(); registry != nil {
			_, _, pending := registry.GetPending(p)
			return pending
		}
		return false
	}
	if !chatting() {
		action()
		return
	}
	token := &struct{}{}
	k.rt.p81Every(token, func() bool {
		if !p.IsRegistered() {
			return false
		}
		if chatting() {
			return true
		}
		action()
		return false
	})
}

// crossObject moves the player to the other side of a
// blocking wall loc.
func krCrossObject(p *game.Player, loc game.Location) {
	pos := p.Location()
	dx, dy := pos.X-loc.X, pos.Y-loc.Y
	switch {
	case dx == 0 && dy == 0:
		p81Move(p, game.Location{X: loc.X - 1, Y: loc.Y, Z: loc.Z})
	case absInt(dx) > absInt(dy):
		step := 1
		if dx < 0 {
			step = -1
		}
		p81Move(p, game.Location{X: loc.X - step, Y: pos.Y, Z: loc.Z})
	default:
		step := 1
		if dy < 0 {
			step = -1
		}
		p81Move(p, game.Location{X: pos.X, Y: loc.Y - step, Z: loc.Z})
	}
}

func (k *kingsRansomQuest) wearingBlackArmour(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.HeadSlot).ID() == krBlackFullHelm &&
		p.Equipment().ItemAt(game.BodySlot).ID() == krBlackPlatebody &&
		krBlackLegItems[p.Equipment().ItemAt(game.LegSlot).ID()]
}

func (k *kingsRansomQuest) hasGranite(p *game.Player) bool {
	return ratcHeldAny(p, krGraniteItems)
}

func (k *kingsRansomQuest) disguiseGiven(p *game.Player) bool {
	return p81Flag(p, krDisguiseAttr)
}

func (k *kingsRansomQuest) needsGateJailRecovery(p *game.Player) bool {
	stage := k.stage(p)
	return stage > krStageStatue && (stage < krStageFreed ||
		(stage == krStageFreed && !k.disguiseGiven(p)))
}

// ensureScrapPaper registers the dining-room paper for
// the owner (11681 has no static spawn).
func (k *kingsRansomQuest) ensureScrapPaper(p *game.Player) {
	stage := k.stage(p)
	if stage < krStageInvestigate || stage >= krStageEvidence {
		return
	}
	if p81Has(p, krScrapPaperItem, 1) {
		return
	}
	manager := k.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, krScrapPaperItem,
		krScrapPaperTile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, krScrapPaperTile,
		krScrapPaperItem, 1, nil, false, -1, false, nil))
}

func (k *kingsRansomQuest) spawnTrialAnna(p *game.Player) {
	if k.trialAnnas[p] != nil {
		return
	}
	if npc := p81SpawnOwner(k.api, krTrialAnnaNPC, krTrialAnnaTile, p); npc != nil {
		k.trialAnnas[p] = npc
	}
}

func (k *kingsRansomQuest) removeTrialAnna(p *game.Player) {
	if npc := k.trialAnnas[p]; npc != nil {
		k.api.RemoveNpc(npc)
		delete(k.trialAnnas, p)
	}
}

// --- conditions, start hook, choices ---

func (k *kingsRansomQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "s73elp":
		return p81Answer(!p81Has(p, krScrapPaperItem, 1))
	case "FQJLRc":
		return p81Answer(p81Attr(p, krEvidenceAttr) == krEvidenceAll)
	case "Juwj4h":
		return p81Answer(!p81Has(p, krThreadItem, 1))
	case "tAo1yE":
		if !p81Has(p, krAnimateRockItem, 1) {
			k.giveItem(p, krAnimateRockItem)
			return p81Answer(false)
		}
		return p81Answer(true)
	case "M3q2hb":
		return p81Answer(!p81Has(p, krAnimateRockItem, 1))
	}
	return nil
}

var krRequiredQuests = []struct{ key, name string }{
	{"holy_grail", "Holy Grail"},
	{"one_small_favour", "One Small Favour"},
	{"murder_mystery", "Murder Mystery"},
	{"black_knights_fortress", "Black Knights' Fortress"},
}

func (k *kingsRansomQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != krStartHook || event.NPCID != krGossipNPC {
		return
	}
	p := event.Player
	if k.stage(p) != 0 {
		return
	}
	missing := false
	if p.Skills().MaxLevel(game.SkillDefence) < 65 {
		p.SendMessage("You need a Defence level of at least 65 to start this quest.")
		missing = true
	}
	if p.Skills().MaxLevel(game.SkillMagic) < 45 {
		p.SendMessage("You need a Magic level of at least 45 to start this quest.")
		missing = true
	}
	if missing {
		return
	}
	for _, req := range krRequiredQuests {
		if !k.questComplete(p, req.key) {
			p.SendMessage("You must complete " + req.name +
				" to start this quest.")
			missing = true
		}
	}
	if missing {
		return
	}
	k.quest.SetStage(p, krStageStarted)
}

func (k *kingsRansomQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, k.stage(event.Player)
	text := strings.ToLower(event.Option)
	switch {
	case event.NPCID == krMansionGuardNPC &&
		stage >= krStageInvestigate && stage < krStageEvidence:
		var flag, itemID int
		switch {
		case strings.Contains(text, "sinclairs have left"):
			flag, itemID = krEvidenceForm, krAddressFormItem
		case strings.Contains(text, "links the sinclairs to camelot"):
			flag, itemID = krEvidencePaper, krScrapPaperItem
		case strings.Contains(text, "proof of foul play"):
			flag, itemID = krEvidenceHelm, krBlackHelmItem
		default:
			return
		}
		if !p81Has(p, itemID, 1) {
			p.SendMessage("You no longer have that piece of evidence.")
			return
		}
		krAddBit(p, krEvidenceAttr, flag)
		if p81Attr(p, krEvidenceAttr) == krEvidenceAll {
			k.quest.SetStage(p, krStageEvidence)
		}
	case event.NPCID == krGossipNPC &&
		stage >= krStageEvidence && stage < krStageAttorney:
		var flag int
		switch {
		case strings.Contains(text, "tell me about the family"):
			flag = krHistoryFamily
		case strings.Contains(text, "tell me about the mansion"):
			flag = krHistoryMansion
		case strings.Contains(text, "tell me about anna sinclair"):
			flag = krHistoryAnna
		default:
			return
		}
		krAddBit(p, krHistoryAttr, flag)
		if p81Attr(p, krHistoryAttr) == krHistoryAll &&
			stage < krStageHistory {
			k.quest.SetStage(p, krStageHistory)
		}
	case krAnnaNPCs[event.NPCID] &&
		strings.Contains(text, "okay, i guess i don't have much of a choice"):
		k.giveItem(p, krThreadItem)
		if stage < krStageAttorney {
			k.quest.SetStage(p, krStageAttorney)
		}
	case event.NPCID == krProsecutorNPC &&
		stage >= krStageAttorney && stage < krStageVerdict:
		witness, ok := krTrialWitnesses[strings.TrimSpace(text)]
		if !ok || k.witnessPending[p] {
			return
		}
		k.witnessPending[p] = true
		k.whenIdle(p, func() {
			delete(k.witnessPending, p)
			if k.stage(p) != stage {
				return
			}
			k.play(p, witness.npcID, witness.variant)
		})
	case event.StepID == "M3q2hb":
		k.giveItem(p, krAnimateRockItem)
	}
}

// --- transcript actions ---

func (k *kingsRansomQuest) scheduleVerdict(p *game.Player) {
	k.whenIdle(p, func() {
		k.spawnTrialAnna(p)
		k.play(p, krProsecutorNPC,
			"trials-and-tribulations-after-successfully-disproving-all-four-evidences")
	})
}

func (k *kingsRansomQuest) recordRebuttal(p *game.Player, flag int, event *game.NpcDialogueActionEvent) {
	event.Handled = true
	krAddBit(p, krRebuttalAttr, flag)
	if p81Attr(p, krRebuttalAttr) != krRebuttalAll {
		return
	}
	if k.stage(p) < krStageVerdict {
		k.quest.SetStage(p, krStageVerdict)
	}
	event.End = true
	k.scheduleVerdict(p)
}

func (k *kingsRansomQuest) giveKnightJunk(p *game.Player, stepID string) {
	entry, ok := krKnightHandouts[stepID]
	if !ok || p81Attr(p, krHandoutAttr)&entry.bit != 0 {
		return
	}
	krAddBit(p, krHandoutAttr, entry.bit)
	k.giveItem(p, entry.item)
	if entry.item != krLockpickItem {
		k.giveItem(p, krVialItem)
	}
}

func (k *kingsRansomQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "gSJQlf":
		k.giveItem(p, krThreadItem)
		event.Handled = true
	case "oBThxS": // the courtroom cutscene begins
		p81Move(p, krTrialTile)
		k.whenIdle(p, func() {
			if k.stage(p) != krStageAttorney {
				return
			}
			k.play(p, krProsecutorNPC,
				"trials-and-tribulations-the-court-is-in-session")
		})
		event.Handled = true
	case "BqLxiV": // Morgan knocks the player out
		p81Move(p, krJailTile)
		if k.stage(p) < krStageJail {
			k.quest.SetStage(p, krStageJail)
		}
		event.Handled = true
	case "Bg9t9P": // the knights lift Merlin to the vent
		if k.stage(p) < krStageEscaped {
			k.quest.SetStage(p, krStageEscaped)
		}
		event.Handled = true
	case "Uu2oEW": // the knights lift the player out
		p81Move(p, krVentExitTile)
		event.Handled = true
	case "Sxgy3n": // the Holy Grail drops into the pack
		k.giveItem(p, krHolyGrailItem)
		if k.stage(p) < krStageGrail {
			k.quest.SetStage(p, krStageGrail)
		}
	case "iWIqF7": // booby-trapped box
		k.trapDamage(p)
		p81Move(p, krArdougneCave)
	case "hRG18k":
		k.quest.Complete(p, CompleteOptions{})
		event.Handled = true
	case "JvkVp2":
		k.recordRebuttal(p, krRebuttalDagger, event)
	case "Gxn2uM":
		k.recordRebuttal(p, krRebuttalThread, event)
	case "tEQvXa":
		k.recordRebuttal(p, krRebuttalPoison, event)
	case "awFvrM":
		k.recordRebuttal(p, krRebuttalNight, event)
	case "n9-seQ":
		// "You search the bookcase..." — helm next step.
	case "utgl2J":
		k.giveItem(p, krBlackHelmItem)
	default:
		if _, ok := krKnightHandouts[event.StepID]; ok {
			k.giveKnightJunk(p, event.StepID)
		}
	}
}

func (k *kingsRansomQuest) trapDamage(p *game.Player) {
	if p.GetCombat() != nil && p.GetCombat().HitQueue() != nil {
		p.GetCombat().HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(5, game.HitMaskRed)})
	}
}

// --- NPC Talk-to ---

func krTestimonyFragment(fragment string) string {
	if fragment == "hobbes" {
		return "hobbes"
	}
	return fragment + "-s"
}

func (k *kingsRansomQuest) servantVariant(stage int, fragment string) string {
	switch {
	case stage >= krStageComplete:
		return ""
	case stage >= krStageAttorney:
		return "ace-detective-part-2-" + krTestimonyFragment(fragment) + "-testimony"
	case stage >= krStageEvidence:
		return "snooping-around-" + fragment
	case stage >= krStageInvestigate:
		if fragment == "pierre" {
			return "peril-at-the-end-house-talking-to-pierre-after-talking-to-the-guard"
		}
		if fragment == "stanford" {
			return "peril-at-the-end-house-stanford-after-talking-to-the-guard"
		}
		return "breaking-and-entering-talking-to-" + fragment
	case stage >= krStageStarted:
		if fragment == "pierre" {
			return "peril-at-the-end-house-talking-to-pierre-before-talking-to-the-guard"
		}
		if fragment == "stanford" {
			return "peril-at-the-end-house-talking-to-stanford-before-talking-to-the-guard"
		}
	}
	return ""
}

func (k *kingsRansomQuest) talkGossip(p *game.Player, npcID, stage int) bool {
	switch {
	case stage >= krStageComplete:
		k.playPage(p, npcID, krGossipPage, "after-king-s-ransom")
	case stage < krStageStarted:
		// The opening thanks the player for solving Lord
		// Sinclair's murder; until Murder Mystery is done,
		// leave Gossip to that quest.
		if !k.questComplete(p, "murder_mystery") {
			return false
		}
		k.play(p, npcID, "strange-things-are-afoot-talking-to-gossip")
	case stage < krStageInvestigate:
		k.play(p, npcID, "strange-things-are-afoot-talking-to-gossip-again")
	case stage < krStageEvidence:
		k.play(p, npcID, "peril-at-the-end-house-talking-to-gossip-after-talking-to-the-guard")
	case stage < krStageHistory:
		k.play(p, npcID, "snooping-around-asking-gossip-about-the-sinclairs")
	case stage < krStageAttorney:
		k.play(p, npcID, "snooping-around-talking-to-gossip-again")
	case stage < krStageFreed:
		k.play(p, npcID, "devil-s-advocate-talking-to-gossip-after-becoming-an-attorney")
	default:
		k.play(p, npcID, "back-at-the-round-table-talking-to-gossip-before-finishing-the-quest")
	}
	return true
}

func (k *kingsRansomQuest) talkMansionGuard(p *game.Player, npcID, stage int) bool {
	switch {
	case stage >= krStageComplete:
		k.playPage(p, npcID, krGuardPage, "standard-dialogue-after-king-s-ransom")
	case stage < krStageStarted:
		return false
	case stage < krStageInvestigate:
		k.play(p, npcID, "peril-at-the-end-house-talking-to-the-guard")
		k.quest.SetStage(p, krStageInvestigate)
	case stage < krStageEvidence:
		k.play(p, npcID, "breaking-and-entering-returning-to-the-guard-with-the-evidence")
	case stage < krStageAnnaMet:
		k.play(p, npcID, "snooping-around-talking-to-the-guard-after-learning-about-anna")
	case stage < krStageFreed:
		k.play(p, npcID, "breaking-and-entering-talking-to-the-guard-after-giving-him-the-evidence")
	default:
		k.play(p, npcID, "back-at-the-round-table-talking-to-sinclair-guard-before-turning-in-the-quest")
	}
	return true
}

func (k *kingsRansomQuest) talkAnna(p *game.Player, npcID, stage int) bool {
	switch {
	case stage >= krStageComplete:
		return false
	case stage >= krStageStatue:
		k.play(p, npcID, "in-justice-has-prevailed-talking-to-anna-again")
	case stage >= krStageVerdict:
		if npcID == krTrialAnnaNPC {
			k.play(p, npcID, "trials-and-tribulations-talking-to-anna-after-winning-the-case")
		} else {
			k.play(p, npcID, "in-justice-has-prevailed-talking-to-anna-in-her-cell")
			k.quest.SetStage(p, krStageStatue)
		}
	case stage >= krStageAttorney:
		if !p81Has(p, krThreadItem, 1) {
			k.play(p, npcID, "devil-s-advocate-claiming-another-criminal-s-thread")
		} else {
			k.play(p, npcID, "devil-s-advocate-talking-to-anna-after-agreeing-to-help-her")
		}
	case stage >= krStageHistory:
		k.play(p, npcID, "devil-s-advocate-talking-to-anna")
		if stage < krStageAnnaMet {
			k.quest.SetStage(p, krStageAnnaMet)
		}
	default:
		return false
	}
	return true
}

// The jail Merlin and courthouse Anna are nameless cache
// parents resolving to the shared ids, told apart by
// where the NPC stands.
func (k *kingsRansomQuest) talkMerlin(p *game.Player, stage int, inJail bool) bool {
	if inJail {
		if stage < krStageJail || stage >= krStageCellOpen {
			return false
		}
		if stage < krStageMerlin {
			k.play(p, krMerlinNPC, "the-round-tables-have-turned-talking-to-merlin")
			k.quest.SetStage(p, krStageMerlin)
		} else {
			k.play(p, krMerlinNPC, "the-round-tables-have-turned-talking-to-merlin-again")
		}
		return true
	}
	if stage >= krStageComplete {
		k.play(p, krMerlinNPC, "post-quest-dialogue-talking-to-merlin")
		return true
	}
	return false
}

func (k *kingsRansomQuest) talkArthur(p *game.Player, stage int, inBasement bool) bool {
	if inBasement {
		if stage != krStageFreed {
			return false
		}
		switch {
		case k.disguiseGiven(p):
			k.play(p, krArthurNPC,
				"infiltrating-the-black-knights-fortress-again-talking-to-guard-arthur-again")
		case p81Has(p, krBronzeMedItem, 1) && p81Has(p, krIronChainItem, 1):
			p81Delete(p, krBronzeMedItem, 1)
			p81Delete(p, krIronChainItem, 1)
			p.SetAttribute(krDisguiseAttr, true)
			ratcSendVarbit(p, krVarbit, k.quest.VarbitValue(stage, p))
			k.play(p, krArthurNPC,
				"infiltrating-the-black-knights-fortress-again-talking-to-king-arthur-with-a-spare-disguise")
		default:
			k.play(p, krArthurNPC,
				"infiltrating-the-black-knights-fortress-again-talking-to-king-arthur-without-a-guard-disguise")
		}
		return true
	}
	switch {
	case stage >= krStageComplete:
		k.play(p, krArthurNPC, "post-quest-dialogue-talking-to-king-arthur-after-the-quest")
		return true
	case stage == krStageFreed && k.disguiseGiven(p):
		k.play(p, krArthurNPC, "back-at-the-round-table-talking-to-king-arthur")
		return true
	case stage == krStageFreed:
		k.play(p, krArthurNPC,
			"infiltrating-the-black-knights-fortress-again-talking-to-king-arthur-without-a-guard-disguise")
		return true
	}
	return false
}

func (k *kingsRansomQuest) talkCromperty(p *game.Player, npcID, stage int) bool {
	if stage >= krStageComplete || stage < krStageGrail {
		return false
	}
	if stage < krStageCromperty {
		k.play(p, npcID, "the-king-in-the-stone-talking-to-wizard-cromperty")
		k.quest.SetStage(p, krStageCromperty)
	} else {
		k.play(p, npcID, "the-king-in-the-stone-talking-to-wizard-cromperty-again")
	}
	return true
}

func (k *kingsRansomQuest) talkJailKnight(p *game.Player, npcID, stage int) bool {
	name, ok := krJailKnights[npcID]
	if !ok || stage < krStageJail {
		return false
	}
	switch {
	case stage < krStageMerlin:
		k.play(p, npcID,
			"the-round-tables-have-turned-talking-to-the-knights-before-talking-to-merlin-sir-"+name)
	case stage < krStageEscaped:
		k.play(p, npcID,
			"the-round-tables-have-turned-talking-to-the-knights-after-talking-to-merlin-sir-"+name)
	case stage < krStageCellOpen:
		k.play(p, npcID,
			"the-round-tables-have-turned-talking-to-the-knights-after-rescuing-merlin-sir-"+name)
	default:
		return false
	}
	return true
}

func (k *kingsRansomQuest) talkKeepKnight(p *game.Player, npcID, stage int) bool {
	name, ok := krKeepKnights[npcID]
	if !ok || stage < krStageCellOpen || stage >= krStageComplete {
		return false
	}
	if !krKeepBounds.contains(p.Location()) {
		return false
	}
	k.play(p, npcID, "prison-break-talking-to-knights-sir-"+name)
	return true
}

func (k *kingsRansomQuest) talkProsecutor(p *game.Player, npcID, stage int) bool {
	switch {
	case stage < krStageAttorney:
		return false
	case stage < krStageVerdict:
		if p81Attr(p, krRebuttalAttr) == krRebuttalAll {
			k.spawnTrialAnna(p)
			k.play(p, npcID,
				"trials-and-tribulations-after-successfully-disproving-all-four-evidences")
		} else {
			k.play(p, npcID, "trials-and-tribulations-the-court-is-in-session")
		}
	case stage < krStageComplete:
		k.play(p, npcID, "trials-and-tribulations-talking-to-prosecutor-after-the-case-is-over")
	default:
		return false
	}
	return true
}

func (k *kingsRansomQuest) talkSquire(event *plugins.NpcInteractionEvent, stage int) bool {
	p := event.Player
	if stage < krStageComplete {
		return false
	}
	request := map[string]any{
		"player": p, "npcId": event.NpcID, "npc": event.NPC,
		"handled": false,
	}
	k.api.EmitCustomEvent("knight-waves:squire", request)
	if handled, _ := request["handled"].(bool); handled {
		return true
	}
	k.play(p, event.NpcID, "post-quest-dialogue-talking-to-squire")
	return true
}

func (k *kingsRansomQuest) handleNpcTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID, stage := event.Player, event.NpcID, k.stage(event.Player)
	switch {
	case npcID == krGossipNPC:
		return k.talkGossip(p, npcID, stage)
	case npcID == krMansionGuardNPC:
		// Murder Mystery runs on this guard; leave him
		// until that quest is complete.
		if !k.questComplete(p, "murder_mystery") {
			return false
		}
		return k.talkMansionGuard(p, npcID, stage)
	case krAnnaNPCs[npcID]:
		return k.talkAnna(p, npcID, stage)
	case npcID == krJailMerlinNPC || npcID == krMerlinNPC ||
		npcID == krMerlin2NPC:
		return k.talkMerlin(p, stage, krJailBounds.contains(event.Location))
	case npcID == krBasementArthur || krArthurNPCs[npcID]:
		return k.talkArthur(p, stage, krBasementBounds.contains(event.Location))
	case krCrompertyNPCs[npcID]:
		return k.talkCromperty(p, npcID, stage)
	case krJailKnights[npcID] != "":
		return k.talkJailKnight(p, npcID, stage)
	case krKeepKnights[npcID] != "":
		return k.talkKeepKnight(p, npcID, stage)
	case npcID == krProsecutorNPC:
		return k.talkProsecutor(p, npcID, stage)
	case npcID == krSquireNPC:
		return k.talkSquire(event, stage)
	case krServants[npcID] != "":
		variant := k.servantVariant(stage, krServants[npcID])
		if variant == "" {
			return false
		}
		k.play(p, npcID, variant)
		return true
	case npcID == krCourtGuard1NPC || npcID == krCourtGuard2NPC:
		if stage < krStageHistory || stage >= krStageComplete {
			return false
		}
		which := "1"
		if npcID == krCourtGuard2NPC {
			which = "2"
		}
		k.play(p, npcID, "devil-s-advocate-talking-to-guard-"+which+"-at-the-courthouse")
		return true
	}
	return false
}

// --- objects ---

func (k *kingsRansomQuest) handleWindow(p *game.Player, option string, stage int) bool {
	switch option {
	case "Investigate":
		if stage < krStageStarted {
			return false
		}
		k.play(p, krMansionGuardNPC,
			"peril-at-the-end-house-investigating-the-smashed-window")
		return true
	case "Break":
		if stage < krStageStarted {
			return false
		}
		if stage < krStageInvestigate {
			k.play(p, krMansionGuardNPC,
				"peril-at-the-end-house-trying-to-break-in-without-a-permission")
			return true
		}
		k.ensureScrapPaper(p)
		krCrossObject(p, krWindowTile)
		return true
	}
	return false
}

func (k *kingsRansomQuest) handleBookcase(p *game.Player, option string, stage int) bool {
	if option != "Search" || stage < krStageInvestigate ||
		stage >= krStageEvidence {
		return false
	}
	if p81Has(p, krBlackHelmItem, 1) {
		k.play(p, krMansionGuardNPC,
			"breaking-and-entering-searching-the-bookcase-after-finding-the-helmet")
	} else {
		k.play(p, krMansionGuardNPC,
			"breaking-and-entering-searching-the-bookcase")
	}
	return true
}

func (k *kingsRansomQuest) handleStatue(p *game.Player, option string, stage int) bool {
	if option != "Search" {
		return false
	}
	if stage == krStageStatue {
		k.play(p, krMorganNPC,
			"in-justice-has-prevailed-searching-the-statue-near-camelot-castle")
		return true
	}
	if stage > krStageStatue && stage < krStageCellOpen {
		p81Move(p, krJailTile)
		return true
	}
	return false
}

func (k *kingsRansomQuest) handleVent(p *game.Player, option string, stage int) bool {
	if option != "Reach" {
		return false
	}
	if stage >= krStageMerlin && stage < krStageEscaped {
		k.play(p, krSirKayJailNPC,
			"the-round-tables-have-turned-talking-to-the-knights-after-talking-to-merlin-reaching-for-the-vent")
		k.quest.SetStage(p, krStageEscaped)
		return true
	}
	if stage >= krStageEscaped && stage < krStageCellOpen {
		k.play(p, krSirKayJailNPC,
			"the-round-tables-have-turned-venting-out-after-rescuing-merlin")
		p81Move(p, krVentExitTile)
		return true
	}
	return false
}

func (k *kingsRansomQuest) handleCellDoor(p *game.Player, option string, stage int) bool {
	if option != "Open" || stage < krStageJail ||
		stage >= krStageCellOpen {
		return false
	}
	if p81Has(p, krHairClipItem, 1) ||
		ratcHeldAny(p, krLockpickItems) {
		k.play(p, krSirKayJailNPC,
			"the-round-tables-have-turned-successfully-picking-the-lock")
		krCrossObject(p, krCellDoorTile)
		k.quest.SetStage(p, krStageCellOpen)
		return true
	}
	k.play(p, krSirKayJailNPC,
		"the-round-tables-have-turned-trying-to-open-the-doors-without-a-lockpick")
	return true
}

func (k *kingsRansomQuest) handleGrailTable(p *game.Player, option string, stage int) bool {
	if option != "Search" || stage < krStageCellOpen ||
		stage >= krStageComplete {
		return false
	}
	if p81Has(p, krHolyGrailItem, 1) {
		if stage < krStageGrail {
			k.quest.SetStage(p, krStageGrail)
			return true
		}
		k.play(p, krMerlinNPC, "prison-break-opening-the-grail-box-for-another-grail")
		return true
	}
	k.openGrailRiddle(p)
	return true
}

func (k *kingsRansomQuest) handleJudge(p *game.Player, option string, stage int) bool {
	if option != "Talk-to" {
		return false
	}
	if stage >= krStageAttorney && stage < krStageVerdict {
		if p81Attr(p, krRebuttalAttr) == krRebuttalAll {
			k.spawnTrialAnna(p)
			k.play(p, krProsecutorNPC,
				"trials-and-tribulations-after-successfully-disproving-all-four-evidences")
		} else {
			k.play(p, krProsecutorNPC,
				"trials-and-tribulations-the-court-is-in-session")
		}
		return true
	}
	if stage >= krStageVerdict && stage < krStageComplete {
		k.play(p, krProsecutorNPC,
			"trials-and-tribulations-talking-to-judge-after-the-case-is-over")
		return true
	}
	return false
}

func (k *kingsRansomQuest) handleJudgeRoute(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil ||
		event.ObjectID != krJudgeObj {
		return
	}
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = interactions[event.ClickType-1]
		}
	}
	if option != "Talk-to" {
		return
	}
	stage := k.stage(event.Player)
	if stage < krStageAttorney || stage >= krStageComplete {
		return
	}
	destination := event.SourceLocation
	event.Destination = &destination
}

func (k *kingsRansomQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, k.stage(event.Player)
	option := p81OptionOf(event)
	// p81OptionOf lower-cases; restore the capitalised
	// forms the handlers compare against.
	option = krTitleOption(option)
	claimed := false
	switch {
	case event.ObjectID == krWindowObj:
		claimed = k.handleWindow(p, option, stage)
	case event.ObjectID == krBookcaseObj:
		claimed = k.handleBookcase(p, option, stage)
	case event.ObjectID == krStatueObj:
		claimed = k.handleStatue(p, option, stage)
	case event.ObjectID == krVentObj:
		claimed = k.handleVent(p, option, stage)
	case event.ObjectID == krCellDoorObj &&
		event.Location.X == krCellDoorTile.X &&
		event.Location.Y == krCellDoorTile.Y:
		claimed = k.handleCellDoor(p, option, stage)
	case event.ObjectID == krGrailTableObj:
		claimed = k.handleGrailTable(p, option, stage)
	case event.ObjectID == krJudgeObj:
		claimed = k.handleJudge(p, option, stage)
	case event.ObjectID == krCourtGateObj:
		if option != "Exit" {
			return
		}
		k.removeTrialAnna(p)
		p81Move(p, krCourtReturnTile)
		claimed = true
	case krArthurStatues[event.ObjectID]:
		if option != "Free" {
			return
		}
		claimed = k.freeArthur(p)
	case krCamelotGates[event.ObjectID] || krSinclairGates[event.ObjectID]:
		if !k.needsGateJailRecovery(p) {
			return
		}
		p81Move(p, krJailTile)
		claimed = true
	}
	if claimed {
		event.Handled = true
	}
}

func krTitleOption(option string) string {
	switch option {
	case "investigate":
		return "Investigate"
	case "break":
		return "Break"
	case "search":
		return "Search"
	case "reach":
		return "Reach"
	case "open":
		return "Open"
	case "talk-to":
		return "Talk-to"
	case "exit":
		return "Exit"
	case "free":
		return "Free"
	}
	return option
}

// --- grail riddle (interface kr_jewellery_boxes) ---

func (k *kingsRansomQuest) grailBoxGroup() int {
	if group, ok := k.rt.gamevalID("interface", "kr_jewellery_boxes"); ok &&
		group > 0 {
		return group
	}
	return krGrailBoxGroupFallback
}

func (k *kingsRansomQuest) grailActive(p *game.Player) bool {
	stage := k.stage(p)
	return stage >= krStageCellOpen && stage < krStageComplete &&
		!p81Has(p, krHolyGrailItem, 1)
}

func (k *kingsRansomQuest) openGrailRiddle(p *game.Player) {
	k.grailOpen[p] = true
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(k.grailBoxGroup())
		sender.SendClientScript(krShowRiddleScript)
	}
}

func (k *kingsRansomQuest) chooseBox(p *game.Player, box int) {
	if k.stage(p) < krStageCellOpen {
		return
	}
	if box == krGrailCorrectBox {
		k.play(p, krMerlinNPC, "prison-break-solving-the-riddle-and-finding-the-grail")
		return
	}
	if k.play(p, krMerlinNPC, "prison-break-booby-trapped-box") {
		return
	}
	k.trapDamage(p)
	p81Move(p, krArdougneCave)
}

func (k *kingsRansomQuest) grailClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !k.grailOpen[p] {
		return
	}
	group := k.grailBoxGroup()
	if event.ButtonID>>16 != group {
		return
	}
	child := event.ButtonID & 0xffff
	if child < krGrailToggleChild ||
		child >= krGrailFirstBoxChild+krGrailBoxCount {
		return
	}
	event.Handled = true
	if !k.grailActive(p) {
		delete(k.grailOpen, p)
		return
	}
	if child == krGrailToggleChild {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendClientScript(krShowRiddleScript)
		}
		return
	}
	box := child - krGrailFirstBoxChild + 1
	delete(k.grailOpen, p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	k.chooseBox(p, box)
}

// --- Arthur, ladders, gates ---

func (k *kingsRansomQuest) freeArthur(p *game.Player) bool {
	stage := k.stage(p)
	if stage < krStageCromperty || stage >= krStageFreed {
		return false
	}
	if !p81Has(p, krAnimateRockItem, 1) ||
		!p81Has(p, krHolyGrailItem, 1) || !k.hasGranite(p) {
		k.play(p, krArthurNPC,
			"infiltrating-the-black-knights-fortress-again-trying-to-free-king-arthur-without-all-the-items")
		return true
	}
	if manager := p.GetDialogueManager(); manager != nil {
		chain := game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, krArthurNPC,
				"Thank you! I was afraid that would be the end of me.")).
			Add(game.NewPlayerDialogue(1,
				"There's no time to explain; we need to get you out of here before the Black Knights notice. I'll find you a guard disguise.")).
			Add(game.NewNpcDialogue(2, krArthurNPC,
				"Very well. I shall await you here."))
		manager.StartDialogues(chain)
	}
	k.quest.SetStage(p, krStageFreed)
	return true
}

func (k *kingsRansomQuest) handleLadderClaim(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	if request.ObjectID == krCourtStairsObj {
		stage := k.stage(p)
		if stage < krStageAttorney || stage >= krStageVerdict {
			return
		}
		request.Handled = true
		k.play(p, krCourtGuard1NPC, "trials-and-tribulations-climbing-down-the-stairs")
		return
	}
	if request.ObjectID != krLadderDownObj &&
		request.ObjectID != krLadderUpObj {
		return
	}
	stage := k.stage(p)
	if request.ObjectID == krLadderUpObj ||
		krBasementBounds.contains(p.Location()) {
		request.Handled = true
		p81Move(p, krSecretRoomTile)
		return
	}
	if stage >= krStageFreed && stage < krStageComplete {
		k.play(p, krArthurNPC,
			"infiltrating-the-black-knights-fortress-again-trying-to-climb-down-ladder-after-rescuing-arthur")
		request.Handled = true
		p81Move(p, krBasementTile)
		return
	}
	if stage >= krStageCromperty && stage < krStageFreed &&
		!k.wearingBlackArmour(p) {
		k.play(p, krBlackKnightNPC,
			"infiltrating-the-black-knights-fortress-again-attempting-to-push-the-wall-on-the-ground-floor-without-wearing-black-armour")
		request.Handled = true
		return
	}
	request.Handled = true
	p81Move(p, krBasementTile)
}

func (k *kingsRansomQuest) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if krCamelotGates[event.ObjectID] && k.needsGateJailRecovery(p) {
		event.Handled = true
		p81Move(p, krJailTile)
		return
	}
	if event.ObjectID == krCellDoorObj &&
		event.Location.X == krCellDoorTile.X &&
		event.Location.Y == krCellDoorTile.Y {
		stage := k.stage(p)
		if stage < krStageJail || stage >= krStageCellOpen {
			return
		}
		event.Handled = true
		k.handleCellDoor(p, "Open", stage)
	}
}

// --- items ---

func (k *kingsRansomQuest) readPaper(p *game.Player, itemID int) {
	name := "kr_scrap_paper"
	if itemID == krAddressFormItem {
		name = "kr_address_form"
	}
	group, ok := k.rt.gamevalID("interface", name)
	if !ok || group <= 0 {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(group)
	}
}

// Named item actions: PluginItemActionEvent.Option is
// the raw packet option and is "" in production, so the
// definition-derived option matching must name them.
func (k *kingsRansomQuest) readPaperItem(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		(event.ItemID != krAddressFormItem &&
			event.ItemID != krScrapPaperItem) {
		return false
	}
	k.readPaper(event.Player, event.ItemID)
	return true
}

func (k *kingsRansomQuest) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != krAntiqueLampItem {
		return false
	}
	p := event.Player
	slot := event.Slot
	rubbed := p.Inventory().Get(slot)
	k.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: krLampMinLevel,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			held := p.Inventory().Get(slot)
			if held.ID() != rubbed.ID() ||
				held.Amount() != rubbed.Amount() ||
				held.ID() != krAntiqueLampItem {
				return nil
			}
			skills := p.Skills()
			before := skills.Experience(skill)
			skills.AddExperienceWithMultipliers(skill, krLampXP, true)
			if skills.Experience(skill) == before {
				return nil
			}
			p.Inventory().DeleteAtSlot(slot, 1, true)
			text := "You rub the lamp and feel your " + name +
				" skill advance."
			return &text
		},
	})
	return true
}

func (k *kingsRansomQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if krArthurStatues[event.ObjectID] &&
		event.ItemID == krAnimateRockItem {
		if k.freeArthur(p) {
			event.Handled = true
		}
		return
	}
	if event.ObjectID == krCellDoorObj &&
		event.Location.X == krCellDoorTile.X &&
		event.Location.Y == krCellDoorTile.Y &&
		(krLockpickItems[event.ItemID] || event.ItemID == krHairClipItem) {
		if k.handleCellDoor(p, "Open", k.stage(p)) {
			event.Handled = true
		}
	}
}

// --- journal + registration ---

func (k *kingsRansomQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= krStageComplete:
		return []string{
			"<str>I gathered evidence that the Sinclairs had left for Camelot.</str>",
			"<str>I cleared Anna Sinclair of Lord Sinclair's murder.</str>",
			"<str>Merlin and the knights freed me, and I recovered the Holy Grail.</str>",
			"<str>I freed King Arthur from Morgan Le Faye's spell.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= krStageFreed:
		return []string{
			"<str>King Arthur is free of the statue.</str>",
			"Give him a <col=800000>bronze med helm</col> and an",
			"<col=800000>iron chainbody</col>, then meet him at Camelot.",
		}
	case stage >= krStageCromperty:
		return []string{
			"<str>Wizard Cromperty explained how to free King Arthur.</str>",
			"Take the <col=800000>animate rock scroll</col>, the",
			"<col=800000>Holy Grail</col> and <col=800000>granite</col> to his statue,",
			"wearing full <col=800000>black armour</col> to get to it.",
		}
	case stage >= krStageGrail:
		return []string{
			"<str>I took the Holy Grail from the box on the table.</str>",
			"Speak to <col=800000>Wizard Cromperty</col> in East Ardougne.",
		}
	case stage >= krStageCellOpen:
		return []string{
			"<str>I escaped the cell and the knights fight the guards.</str>",
			"Climb to the top of <col=800000>Keep Le Faye</col> and search the",
			"<col=800000>table</col> for the Holy Grail.",
		}
	case stage >= krStageEscaped:
		return []string{
			"<str>Merlin escaped through the vent.</str>",
			"Talk to the knights for a lockpick, then unlock the cell door.",
		}
	case stage >= krStageMerlin:
		return []string{
			"<str>Merlin explained Morgan Le Faye's plan.</str>",
			"Reach for the <col=800000>vent</col> in the cell wall.",
		}
	case stage >= krStageJail:
		return []string{
			"<str>Morgan Le Faye captured me at the Camelot statue.</str>",
			"Speak to <col=800000>Merlin</col> in the cell.",
		}
	case stage >= krStageStatue:
		return []string{
			"<str>Anna told me about the statue behind Camelot.</str>",
			"Search the <col=800000>statue</col> east of Camelot.",
		}
	case stage >= krStageVerdict:
		return []string{
			"<str>The jury found Anna not guilty.</str>",
			"Speak to Anna, then meet her in her cell.",
		}
	case stage >= krStageAttorney:
		return []string{
			"<str>Anna made a deal: clear her name and she reveals Camelot.</str>",
			"Ask the servants about the dagger, thread, poison and the",
			"night of the murder, then start the trial at the courthouse.",
		}
	case stage >= krStageAnnaMet:
		return []string{
			"<str>Anna says the evidence was forged and the murderer was framed.</str>",
			"Agree to be her defence lawyer.",
		}
	case stage >= krStageHistory:
		return []string{
			"<str>Gossip told me the Sinclair family history.</str>",
			"Speak to <col=800000>Anna</col> at the Seers' Village courthouse.",
		}
	case stage >= krStageEvidence:
		return []string{
			"<str>The guard accepted the three pieces of evidence.</str>",
			"Ask <col=800000>Gossip</col> about the family, the mansion and Anna.",
		}
	case stage >= krStageInvestigate:
		return []string{
			"<str>The guard asked me to break into the Sinclair Mansion.</str>",
			"Break the east <col=800000>window</col>, then take the",
			"<col=800000>scrap paper</col> and <col=800000>address form</col> and",
			"search the west <col=800000>bookcase</col> in the library.",
		}
	case stage >= krStageStarted:
		return []string{
			"<str>Gossip told me the Sinclairs vanished with King Arthur.</str>",
			"Speak to the guard by the mansion.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Gossip</col>",
		"outside the <col=800000>Sinclair Mansion</col>.",
	}
}

func registerKingsRansom(rt *runtime, api *plugins.Api) *kingsRansomQuest {
	k := &kingsRansomQuest{
		rt: rt, api: api,
		trialAnnas:     map[*game.Player]*game.NPC{},
		witnessPending: map[*game.Player]bool{},
		grailOpen:      map[*game.Player]bool{},
	}
	api.PersistAttribute(krEvidenceAttr)
	api.PersistAttribute(krHistoryAttr)
	api.PersistAttribute(krRebuttalAttr)
	api.PersistAttribute(krHandoutAttr)
	api.PersistAttribute(krDisguiseAttr)
	k.quest = rt.registerQuest(api, QuestDef{
		Key: "kings_ransom", Name: krPage,
		VarpID: krVarp, HasVarp: true,
		VarbitID: krVarbit, HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= krStageComplete {
				return 90
			}
			if stage == krStageFreed && p != nil && k.disguiseGiven(p) {
				return 85
			}
			return stage
		},
		StartedValue:    intPtr(krStageStarted),
		CompletionValue: intPtr(krStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillDefence, Amount: 33000, Label: "Defence"},
			{SkillID: game.SkillMagic, Amount: 5000, Label: "Magic"},
		},
		RewardItemID:    intPtr(krAntiqueLampItem),
		RewardItemLabel: "Antique lamp (5,000 XP in any skill over 50)",
		OtherRewards:    []string{"Access to the Knight Waves training grounds"},
		BuildJournal:    k.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillDefence, 33000)
			p.Skills().AddExperiences(game.SkillMagic, 5000)
		},
	})
	api.OnCustomEvent("npc-dialogue:hook", k.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", k.handleChoice)
	api.OnNpcDialogueCondition(k.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", k.handleAction)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": k.handleNpcTalk,
	})
	api.OnObjectInteraction(k.handleObjectInteraction)
	api.OnObjectRoute(k.handleJudgeRoute)
	noted := false
	api.OnItemOnObject(k.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Address form",
		map[string]plugins.ItemActionHandler{"Read": k.readPaperItem}, nil)
	api.OnItemActionNamed("Scrap paper",
		map[string]plugins.ItemActionHandler{"Read": k.readPaperItem}, nil)
	api.OnItemActionNamed("Antique lamp",
		map[string]plugins.ItemActionHandler{"Rub": k.rubLamp}, nil)
	api.OnInterfaceActionClick(k.grailClick)
	api.OnCustomEvent("ladders:climb", k.handleLadderClaim)
	api.OnCustomEvent("door:toggle", k.handleDoorToggle)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			k.ensureScrapPaper(event.Player)
			k.rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			k.removeTrialAnna(event.Player)
			delete(k.grailOpen, event.Player)
			delete(k.witnessPending, event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil && event.Player != nil {
			k.removeTrialAnna(event.Player)
			delete(k.grailOpen, event.Player)
		}
	})
	return k
}
