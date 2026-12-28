package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// What Lies Below (members), ported from
// WhatLiesBelow.Quest.js (1,353 lines).
//
// The words come from the "What Lies Below" transcript
// page; this supplies the NPC variant selector (Rat
// Burgiss, Surok Magis, Zaff, Anna Jones), the
// prose-condition answers, the folder/paper loop, the
// outlaw paper drops, the Surok item hand-ins, the statue
// excavation/tunnel shortcut, the Zaff ring hand-out and
// the King Roald boss fight and completion.
//
// Stages (varp 992 "surok_main", varbit 3523
// "surok_quest"): 0 not started, 10 folder task, 20 folder
// handed in (letter to Surok), 30 Surok's briefing (wand
// + diary), 55 wand infused, 60 Surok's letter in hand,
// 70 letter delivered (visit Zaff), 80 Beacon ring +
// instructions, 110 King Roald fight, 120 King freed /
// Surok sealed, 140 complete. The completed stage is sent
// to cache varbit 3523 as 150 (quest DB completion
// threshold); the durable stage stays 140 so existing
// saves keep their post-quest dialogue.
//
// Sub-state: varbit 3525 "surok_foldercheck" is the
// folder's page count (0-5), varbit 3527 "surok_clothes"
// turns Surok into his Dagon'hai form for the fight.
// Varbit 3524 "surok_tunnelcheck" is deliberately NOT
// sent: the statue's client transform would swap it to
// the open model (23058) whose clicks the server map
// cannot resolve, so the excavate option stays and
// re-clicking an opened statue enters the tunnel instead.
//
// Rewards: 1 Quest Point, 8,000 Runecraft XP, 2,000
// Defence XP, the Beacon ring (given by Zaff during the
// quest), the Chaos Altar shortcut and 5 battlestaves in
// Zaff's shop (shop stock is not editable here).
//
// Gaps/approximations (upstream's own, kept):
// - The Dagon'hai history bookcase (objects 23091/23092)
//   is not implemented: the search message is not in any
//   transcript (the museum hand-in now exists in Go, but
//   upstream left this unbuilt).
// - Reading Sin'keth's diary quotes the diary
//   transcript's tunnel paragraph; there is no book
//   interface for the full multi-page text.
// - The statue never swaps to its open model (see
//   above); the tunnel entrance is a teleport to the
//   cave's stairs (3179,5190), and the tunnel portal
//   (23095) moves the player to the Chaos Maze's third
//   level (2276,4848,3). The portal's "needs a chaos
//   talisman/tiara" line is not in the transcript.
// - 42 Mining is answered as satisfied: the OSRS change
//   of 9 Nov 2022 made it a recommendation, not a
//   requirement.
// - The library fight is an approximation: an ownerOnly
//   King Roald (4163) is spawned and attacks; he cannot
//   be killed (before-death is prevented), the
//   low-hitpoint hint is sent from the hit hook, and
//   operating the ring teleports him away or restarts
//   the fight. The room-darkening cutscene and the door
//   escape are not simulated.
// - Surok's letter read/unread state is not tracked, so
//   the "destroyed after reading" branch (ku3VvI) is
//   answered false.
// - Surok has no post-quest variant on the page; after
//   completion his standard transcript page plays.
//
// Go seam named: the hit hook reads the pending damage
// through CombatHitDamageEvent (Damage is *game.HitDamage);
// if the ordering differs from upstream's hit-modify, the
// "summon Zaff" hint may land a tick early/late, and the
// before-death hook is the backstop.

const (
	wlbPage = "What Lies Below"

	wlbVarp            = 992
	wlbVarbit          = 3523
	wlbFolderVarbit    = 3525
	wlbClothesVarbit   = 3527
	wlbStageStarted    = 10
	wlbStageFolderBack = 20
	wlbStageBriefed    = 30
	wlbStageInfused    = 55
	wlbStageSurokNote  = 60
	wlbStageRatKnows   = 70
	wlbStageZaffRing   = 80
	wlbStageFight      = 110
	wlbStageKingFreed  = 120
	wlbStageComplete   = 140
	wlbVarbitComplete  = 150

	wlbRunecraftLevel = 35
	wlbPapersNeeded   = 5
	wlbRunesNeeded    = 15

	wlbRatNPC       = 4158
	wlbSurokNPC     = 4159
	wlbZaffNPC      = 2880
	wlbAnnaNPC      = 4162
	wlbFightKingNPC = 4163

	wlbDiaryItem        = 11002
	wlbEmptyFolderItem  = 11003
	wlbUsedFolderItem   = 11006
	wlbFullFolderItem   = 11007
	wlbPaperItem        = 11008
	wlbLetterToSurok    = 11009
	wlbSuroksLetter     = 11010
	wlbInstructionsItem = 11011
	wlbWandItem         = 11012
	wlbInfusedWandItem  = 11013
	wlbBeaconRingItem   = 11014
	wlbBronzePickaxe    = 1265
	wlbBowlItem         = 1923
	wlbChaosRune        = 562
	wlbChaosTalisman    = 1452
	wlbChaosTiara       = 5543
	wlbCatalyticTiara   = 26801
	wlbRunecraftCape    = 9765

	wlbStatueObject     = 23057
	wlbPortalObject     = 23095
	wlbChaosAltarObject = 34769

	wlbRingZaffRange   = 9
	wlbRingFarBlocks   = 100
	wlbLowKingHP       = 5
	wlbKingReviveHP    = 5
	wlbStartHook       = "quest:what-lies-below:start"
	wlbPapersAttribute = "what-lies-below:papers"
	wlbTunnelAttribute = "what-lies-below:tunnel"
	wlbStartOption     = "Shall I get them back for you?"
)

var (
	wlbKingSpawn    = game.Location{X: 3209, Y: 3495, Z: 0}
	wlbTunnelEntry  = game.Location{X: 3179, Y: 5190, Z: 0}
	wlbChaosMaze    = game.Location{X: 2276, Y: 4848, Z: 3}
	wlbZaffShop     = game.Location{X: 3204, Y: 3434, Z: 0}
	wlbVarrockSouth = game.Location{X: 3222, Y: 3380, Z: 0}
	wlbVarrockMidX  = 3212
	wlbVarrockMidY  = 3425

	wlbSurokNPCs = map[int]bool{4159: true, 4160: true}
	wlbZaffNPCs  = map[int]bool{2880: true, 4161: true}
	wlbKingNPCs  = map[int]bool{
		1399: true, 5215: true, 8042: true, 11019: true, 12621: true,
	}
	wlbOutlawNPCs = map[int]bool{
		4167: true, 4168: true, 4169: true, 4170: true, 4171: true,
		4172: true, 4173: true, 4174: true, 4175: true, 4176: true,
	}
)

func wlbIsQuestNPC(npcID int) bool {
	return npcID == wlbRatNPC || npcID == wlbAnnaNPC ||
		wlbSurokNPCs[npcID] || wlbZaffNPCs[npcID] || wlbKingNPCs[npcID]
}

// wlbContext is the transient per-interaction state
// upstream kept in a WeakMap.
type wlbContext struct {
	item            string
	read            string
	infusion        string
	ring            string
	annaTalk        bool
	excavate        bool
	talkDuringFight bool
}

type whatLiesBelow struct {
	rt        *runtime
	api       *plugins.Api
	quest     *Quest
	ctx       map[*game.Player]*wlbContext
	fightKing map[*game.Player]*game.NPC
	prompted  map[*game.Player]bool
	prompting map[*game.Player]bool
}

func (w *whatLiesBelow) contextOf(p *game.Player) *wlbContext {
	if ctx := w.ctx[p]; ctx != nil {
		return ctx
	}
	return &wlbContext{}
}

func (w *whatLiesBelow) meetsRequirements(p *game.Player) bool {
	if p.Skills().MaxLevel(game.SkillRunecrafting) < wlbRunecraftLevel {
		return false
	}
	return k132aQuestComplete(w.rt, p, "rune_mysteries")
}

func wlbGiveItem(p *game.Player, itemID int, message string) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p81Give(p, itemID, 1)
	if message != "" {
		p.SendMessage(message)
	}
	return true
}

func (w *whatLiesBelow) papersInFolder(p *game.Player) int {
	return p81Attr(p, wlbPapersAttribute)
}

func (w *whatLiesBelow) setPapers(p *game.Player, count int) {
	p.SetAttribute(wlbPapersAttribute, count)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(wlbFolderVarbit, count)
	}
}

func (w *whatLiesBelow) tunnelIsOpen(p *game.Player) bool {
	return p81Attr(p, wlbTunnelAttribute) == 1
}

func wlbHasChaosAccess(p *game.Player) bool {
	return p81Has(p, wlbChaosTalisman, 1) || p81Has(p, wlbChaosTiara, 1) ||
		p81Has(p, wlbCatalyticTiara, 1) || p81Has(p, wlbRunecraftCape, 1)
}

func wlbHasFolder(p *game.Player) bool {
	return p81Has(p, wlbEmptyFolderItem, 1) || p81Has(p, wlbUsedFolderItem, 1) ||
		p81Has(p, wlbFullFolderItem, 1)
}

func wlbHasBankedFolder(p *game.Player) bool {
	return k132aBanked(p, wlbEmptyFolderItem) || k132aBanked(p, wlbUsedFolderItem) ||
		k132aBanked(p, wlbFullFolderItem)
}

func wlbOwnsBeaconRing(p *game.Player) bool {
	if p81Has(p, wlbBeaconRingItem, 1) {
		return true
	}
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.RingSlot).ID() == wlbBeaconRingItem
}

// ---- variant selection ----

func (w *whatLiesBelow) ratVariant(p *game.Player, stage int) string {
	switch {
	case stage >= wlbStageComplete:
		return "post-quest-dialogue-talking-to-rat-burgiss"
	case stage >= wlbStageKingFreed:
		return "after-surok-has-been-defeated-talking-to-rat-burgiss"
	case stage >= wlbStageZaffRing:
		return "talking-to-rat-burgiss"
	case stage >= wlbStageRatKnows:
		return "giving-the-letter-to-rat-burgiss-talking-to-rat-burgiss-again"
	case stage >= wlbStageSurokNote:
		return "giving-the-letter-to-rat-burgiss"
	case stage >= wlbStageBriefed:
		return "talking-to-rat-burgiss-after-handing-the-letter-to-surok-magis"
	case stage >= wlbStageFolderBack:
		return "handing-the-completed-folder-over-to-rat-talking-to-rat-burgiss-again"
	case stage >= wlbStageStarted && p81Has(p, wlbFullFolderItem, 1):
		return "handing-the-completed-folder-over-to-rat"
	case stage >= wlbStageStarted:
		return "starting-the-quest-talking-to-rat-burgiss-again"
	}
	return "starting-the-quest-before-the-quest-is-started"
}

func (w *whatLiesBelow) surokVariant(p *game.Player, stage int) string {
	switch {
	case stage >= wlbStageComplete:
		return "" // sealed; his standard page plays
	case stage >= wlbStageKingFreed:
		return "after-surok-has-been-defeated-talking-to-surok"
	case stage >= wlbStageFight:
		return "" // handled by the NPC interaction claim
	case stage >= wlbStageZaffRing:
		return "confronting-surok-magis-2"
	case stage >= wlbStageRatKnows:
		return "confronting-surok-magis"
	case stage >= wlbStageSurokNote:
		return "talking-to-surok-after-imbuing-the-wand-talking-to-surok-magis-again"
	case stage >= wlbStageInfused:
		if p81Has(p, wlbInfusedWandItem, 1) {
			return "talking-to-surok-after-imbuing-the-wand-delivering-the-items"
		}
		return "talking-to-surok-after-imbuing-the-wand-missing-items"
	case stage >= wlbStageBriefed:
		return "talking-to-surok-magis-talking-to-surok-magis-again"
	case stage >= wlbStageFolderBack:
		return "talking-to-surok-magis"
	}
	return ""
}

func (w *whatLiesBelow) zaffVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= wlbStageComplete:
		return p81Variant("Zaff", "standard-dialogue-members-worlds")
	case stage >= wlbStageKingFreed:
		return p81Variant(wlbPage, "after-surok-has-been-defeated-talking-to-zaff")
	case stage >= wlbStageZaffRing:
		return p81Variant(wlbPage, "talking-to-zaff-talking-to-zaff-again")
	case stage >= wlbStageRatKnows:
		return p81Variant(wlbPage, "talking-to-zaff")
	}
	return nil // standard shop dialogue
}

func (w *whatLiesBelow) annaVariant(p *game.Player, stage int) string {
	if stage >= wlbStageComplete {
		if w.tunnelIsOpen(p) {
			return "after-excavating-the-statue"
		}
		return "after-completing-what-lies-below-while-the-statue-is-intact"
	}
	if stage >= wlbStageKingFreed || stage < wlbStageBriefed {
		return ""
	}
	if w.tunnelIsOpen(p) {
		w.ctx[p] = &wlbContext{annaTalk: true}
		return "statue-of-saradomin-talking-to-anna-jones-before-digging-the-statue-of-saradomin-excavating-the-statue-after-talking-to-anna-jones"
	}
	return "statue-of-saradomin-talking-to-anna-jones-before-digging-the-statue-of-saradomin"
}

func (w *whatLiesBelow) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	delete(w.ctx, p)
	stage := w.quest.GetStage(p)
	switch {
	case ctx.NpcID == wlbRatNPC:
		return p81Variant(wlbPage, w.ratVariant(p, stage))
	case wlbSurokNPCs[ctx.NpcID]:
		if variant := w.surokVariant(p, stage); variant != "" {
			return p81Variant(wlbPage, variant)
		}
	case wlbZaffNPCs[ctx.NpcID]:
		return w.zaffVariant(stage)
	case ctx.NpcID == wlbAnnaNPC:
		if variant := w.annaVariant(p, stage); variant != "" {
			return p81Variant(wlbPage, variant)
		}
	}
	return nil
}

// ---- prose conditions ----

func (w *whatLiesBelow) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !wlbIsQuestNPC(event.NpcID) || event.StepID == "" {
		return nil
	}
	p := event.Player
	ctx := w.contextOf(p)
	stage := w.quest.GetStage(p)
	full := p81FreeSlots(p) == 0
	held := func(itemID int) bool { return p81Has(p, itemID, 1) }
	switch event.StepID {
	case "0ANaEM":
		return p81Answer(!w.meetsRequirements(p))
	case "6PAV30":
		return p81Answer(w.meetsRequirements(p))
	case "TtRxLP":
		return p81Answer(!full)
	case "qptQTm":
		return p81Answer(full)
	case "c2lR7V":
		return p81Answer(!wlbHasFolder(p) && !wlbHasBankedFolder(p) && !full)
	case "_6Lthx":
		return p81Answer(wlbHasFolder(p))
	case "L6kB_b":
		return p81Answer(!wlbHasFolder(p) && !wlbHasBankedFolder(p))
	case "hPduM1":
		return p81Answer(wlbOwnsBeaconRing(p))
	case "S2p6HZ":
		return p81Answer(k132aBanked(p, wlbBeaconRingItem))
	case "xgclJB":
		return p81Answer(full)
	case "DkisA2":
		return p81Answer(ctx.item == "folder-on-rat" && held(wlbEmptyFolderItem))
	case "Y-C-DS":
		return p81Answer(ctx.item == "paper-on-rat" && held(wlbPaperItem))
	case "QXdII1":
		return p81Answer(ctx.item == "used-folder-on-rat" && held(wlbUsedFolderItem))
	case "QTx0ro":
		return p81Answer(ctx.read == "empty")
	case "uOJ9Jd":
		return p81Answer(ctx.read == "paper" || ctx.read == "used")
	case "qvwssm":
		return p81Answer(stage >= wlbStageFolderBack && stage < wlbStageBriefed &&
			!held(wlbLetterToSurok))
	case "CGePP_":
		return p81Answer(full)
	case "J91fkB":
		return p81Answer(!held(wlbLetterToSurok))
	case "931sqF":
		return p81Answer(held(wlbLetterToSurok))
	case "tQTE1L":
		return p81Answer(held(wlbWandItem))
	case "4iW4CH":
		return p81Answer(k132aBanked(p, wlbWandItem))
	case "IelRHo":
		return p81Answer(full)
	case "DXabfu":
		return p81Answer(!full)
	case "TvVDiA":
		return p81Answer(held(wlbDiaryItem))
	case "f8S0Sx":
		return p81Answer(!held(wlbDiaryItem))
	case "LhAzRW":
		return p81Answer(ctx.item == "wand-on-surok")
	case "DyhUGq":
		return p81Answer(ctx.item == "diary-on-surok")
	case "94DEdF":
		return p81Answer(!held(wlbBronzePickaxe))
	case "L6FzLy":
		return p81Answer(held(wlbBronzePickaxe))
	case "It3z_b":
		return p81Answer(false) // 42 Mining only recommended since 2022-11-09
	case "GWl36e":
		return p81Answer(!ctx.annaTalk)
	case "Brj0EL":
		return p81Answer(ctx.annaTalk)
	case "kzTnNi":
		return p81Answer(ctx.infusion == "fail")
	case "w4CP7z":
		return p81Answer(ctx.infusion == "ok")
	case "VuJsV1":
		return p81Answer(ctx.item == "infused-on-rat")
	case "J8y7Bj":
		return p81Answer(ctx.item == "diary-on-rat")
	case "rCFqEp":
		return p81Answer(stage >= wlbStageBriefed && !held(wlbInfusedWandItem))
	case "1Uud23":
		return p81Answer(held(wlbWandItem) && held(wlbInfusedWandItem))
	case "-hmr_B":
		return p81Answer(!held(wlbBowlItem))
	case "9pz6Xf":
		return p81Answer(held(wlbBowlItem))
	case "au4yB2":
		return p81Answer(stage >= wlbStageSurokNote && !held(wlbSuroksLetter))
	case "hT-QmA":
		return p81Answer(!full)
	case "b69y5y":
		return p81Answer(full)
	case "ku3VvI":
		return p81Answer(false) // read/unread is not tracked
	case "rvvSum":
		return p81Answer(p81FreeSlots(p) < 2)
	case "6_-P3t":
		return p81Answer(p81FreeSlots(p) >= 2)
	case "tM4ikL":
		return p81Answer(held(wlbBeaconRingItem))
	case "YD6w5n":
		return p81Answer(!held(wlbBeaconRingItem))
	case "7ohqD8":
		return p81Answer(full)
	case "lLdK13":
		return p81Answer(!full)
	case "IW31Z7":
		return p81Answer(held(wlbInstructionsItem))
	case "-Ar5Ko":
		return p81Answer(!held(wlbInstructionsItem) && full)
	case "sX3iUH":
		return p81Answer(!held(wlbInstructionsItem) && !full)
	case "teFD_r":
		return p81Answer(ctx.ring == "near")
	case "osSTCy":
		return p81Answer(ctx.ring == "far")
	case "74PA03":
		return p81Answer(ctx.ring == "nowhere")
	case "mlSs9c":
		return p81Answer(ctx.ring == "on-surok")
	case "Q0_EIR":
		return p81Answer(ctx.item == "instructions-on-surok")
	case "-qKxFI":
		return p81Answer(ctx.item == "instructions-on-rat")
	case "NrY1wQ":
		return p81Answer(ctx.item == "ring-on-rat")
	case "1iEx2D":
		return p81Answer(ctx.item == "")
	case "n9LDe2":
		return p81Answer(false) // the hint is sent from the hit hook
	case "zssjAg":
		return p81Answer(ctx.ring == "too-soon")
	case "N8-M5H":
		return p81Answer(ctx.ring == "success")
	case "gfTK6F":
		return p81Answer(ctx.talkDuringFight)
	case "bFWrLD":
		return p81Answer(ctx.ring == "on-surok-during-fight")
	case "8Iu-H7":
		return p81Answer(ctx.ring == "after")
	}
	return nil
}

// ---- start, actions, lines ----

func (w *whatLiesBelow) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != wlbRatNPC || event.Hook != wlbStartHook {
		return
	}
	if w.quest.GetStage(event.Player) == 0 {
		w.quest.SetStage(event.Player, wlbStageStarted)
	}
}

func (w *whatLiesBelow) startQuest(p *game.Player) {
	if w.quest.GetStage(p) != 0 {
		return
	}
	w.quest.SetStage(p, wlbStageStarted)
	if !wlbHasFolder(p) {
		w.setPapers(p, 0)
		wlbGiveItem(p, wlbEmptyFolderItem, "Rat Burgiss hands you an empty folder.")
	}
}

func (w *whatLiesBelow) handleStartChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != wlbRatNPC || event.Option != wlbStartOption {
		return
	}
	if w.quest.GetStage(p) != 0 || w.prompting[p] {
		return
	}
	w.prompting[p] = true
	w.rt.p81Later(p, 1, func() {
		delete(w.prompting, p)
		if !p.IsRegistered() || w.quest.GetStage(p) != 0 {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		w.api.SendMultiChatboxPrompt(p, "Do you want to help Rat Burgiss?",
			"Yes.", plugins.PromptCallback(func(p *game.Player, index int, label string) {
				w.startQuest(p)
			}),
			"No.", plugins.PromptCallback(func(p *game.Player, index int, label string) {}))
	})
}

func (w *whatLiesBelow) setSurokClothes(p *game.Player, robed bool) {
	value := 0
	if robed {
		value = 1
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(wlbClothesVarbit, value)
	}
}

func (w *whatLiesBelow) startFight(p *game.Player) {
	if w.fightKing[p] != nil {
		return
	}
	w.quest.SetStage(p, wlbStageFight)
	w.setSurokClothes(p, true)
	king := p81SpawnOwner(w.api, wlbFightKingNPC, wlbKingSpawn, p)
	if king == nil {
		return
	}
	w.fightKing[p] = king
	delete(w.prompted, p)
	if combat := king.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
}

func (w *whatLiesBelow) endFight(p *game.Player, retry bool) {
	if king := w.fightKing[p]; king != nil {
		delete(w.fightKing, p)
		w.api.RemoveNpc(king)
	}
	delete(w.prompted, p)
	if retry {
		w.quest.SetStage(p, wlbStageZaffRing)
	}
}

func (w *whatLiesBelow) giveBriefingItems(p *game.Player) bool {
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p81Delete(p, wlbLetterToSurok, 1)
	p81Give(p, wlbWandItem, 1)
	p81Give(p, wlbDiaryItem, 1)
	if w.quest.GetStage(p) < wlbStageBriefed {
		w.quest.SetStage(p, wlbStageBriefed)
	}
	return true
}

func (w *whatLiesBelow) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "-qkbDJ": // Zaff's post-quest replacement ring
		if !wlbZaffNPCs[event.NPCID] || !w.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		if !wlbOwnsBeaconRing(p) && !k132aBanked(p, wlbBeaconRingItem) {
			wlbGiveItem(p, wlbBeaconRingItem, "")
		}
	case "9OiX8O", "1zlpyj":
		event.Handled = true
		if !wlbHasFolder(p) && !wlbHasBankedFolder(p) {
			w.setPapers(p, 0)
			wlbGiveItem(p, wlbEmptyFolderItem, "")
		}
	case "hNHQSL":
		event.Handled = true
		p81Delete(p, wlbFullFolderItem, 1)
		if amount := p.Inventory().GetAmount(wlbPaperItem); amount > 0 {
			p81Delete(p, wlbPaperItem, amount)
		}
		w.setPapers(p, 0)
		if w.quest.GetStage(p) < wlbStageFolderBack {
			w.quest.SetStage(p, wlbStageFolderBack)
		}
	case "PtkroE", "FIIVR6":
		event.Handled = true
		wlbGiveItem(p, wlbLetterToSurok, "")
	case "fO5C1F":
		event.Handled = true
		w.giveBriefingItems(p)
	case "XFp_i-":
		event.Handled = true
		if !wlbGiveItem(p, wlbDiaryItem, "") {
			p81Drop(p, wlbDiaryItem, 1, p.Location())
		}
	case "nPRrax":
		event.Handled = true
		wlbGiveItem(p, wlbBronzePickaxe, "")
	case "APAgLV":
		event.Handled = true
		p.SetAttribute(wlbTunnelAttribute, 1)
	case "jqX-BV":
		event.Handled = true
		p81Move(p, wlbVarrockSouth)
	case "PepH7r":
		event.Handled = true
		p81Delete(p, wlbInfusedWandItem, 1)
		p81Delete(p, wlbBowlItem, 1)
		p81Give(p, wlbSuroksLetter, 1)
		w.quest.SetStage(p, wlbStageSurokNote)
	case "pRyGCh":
		event.Handled = true
		wlbGiveItem(p, wlbSuroksLetter, "")
	case "T1DY8H":
		event.Handled = true
		if !p81Has(p, wlbSuroksLetter, 1) {
			return
		}
		p81Delete(p, wlbSuroksLetter, 1)
		w.quest.SetStage(p, wlbStageRatKnows)
	case "ZpM2H-":
		event.Handled = true
		if p81FreeSlots(p) < 2 {
			p.SendMessage("You need two free inventory spaces.")
			return
		}
		p81Give(p, wlbBeaconRingItem, 1)
		p81Give(p, wlbInstructionsItem, 1)
		w.quest.SetStage(p, wlbStageZaffRing)
	case "fdFTWH":
		event.Handled = true
		wlbGiveItem(p, wlbBeaconRingItem, "")
	case "4w2LWG":
		event.Handled = true
		wlbGiveItem(p, wlbInstructionsItem, "")
	case "5eaQx8":
		event.Handled = true
		w.endFight(p, true)
		p81Move(p, wlbZaffShop)
	case "dkELhA":
		event.Handled = true
		w.startFight(p)
	case "GG-gcf":
		event.Handled = true
		w.endFight(p, false)
		if w.quest.GetStage(p) < wlbStageKingFreed {
			w.quest.SetStage(p, wlbStageKingFreed)
		}
	case "ZJvcFu":
		event.Handled = true
		event.End = true
		if !w.quest.IsComplete(p) {
			w.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (w *whatLiesBelow) handleFolderReplacement(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != wlbRatNPC || event.StepID != "c2lR7V" ||
		wlbHasFolder(p) || wlbHasBankedFolder(p) {
		return
	}
	if wlbGiveItem(p, wlbEmptyFolderItem, "") {
		w.setPapers(p, 0)
	}
}

func (w *whatLiesBelow) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if wlbSurokNPCs[event.NPCID] {
		if event.Text == "I have also given you a copy of a diary I...uh...acquired. It may also help you to find that which you seek." {
			stage := w.quest.GetStage(p)
			if stage >= wlbStageFolderBack && stage < wlbStageBriefed {
				w.giveBriefingItems(p)
			}
			return
		}
		if event.Text != "Here you are. Try not to lose this one!" &&
			event.Text != "Hmph! In the meantime, here's another metal wand. Go and make another infused wand for me...and be more careful this time! My patience is growing thin!" {
			return
		}
		if p81Has(p, wlbWandItem, 1) || p81Has(p, wlbInfusedWandItem, 1) {
			return
		}
		if p81FreeSlots(p) < 1 {
			return
		}
		p81Give(p, wlbWandItem, 1)
		return
	}
	if event.NPCID == wlbRatNPC &&
		event.Text == "I'm sure I don't know what you mean. Let me see the letter, please." {
		stage := w.quest.GetStage(p)
		if stage < wlbStageSurokNote || stage >= wlbStageRatKnows {
			return
		}
		if !p81Has(p, wlbSuroksLetter, 1) {
			return
		}
		p81Delete(p, wlbSuroksLetter, 1)
		w.quest.SetStage(p, wlbStageRatKnows)
	}
}

func wlbDropRandomStep(steps []definition.DialogueStep) []definition.DialogueStep {
	out := steps[:0:0]
	for _, step := range steps {
		if step.Type != "random" {
			out = append(out, step)
		}
	}
	return out
}

func (w *whatLiesBelow) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !wlbSurokNPCs[event.NpcID] || w.quest.GetStage(p) != wlbStageFight {
		return false
	}
	if !strings.EqualFold(p81NpcOptionOf(event), "talk-to") {
		return false
	}
	event.Handled = true
	w.ctx[p] = &wlbContext{talkDuringFight: true}
	w.rt.startTranscriptSelect(p, event.NpcID, wlbPage, "while-fighting-king-roald",
		event.NPC, wlbDropRandomStep)
	return true
}

// ---- items ----

func (w *whatLiesBelow) usePaperOnFolder(p *game.Player, emptyFolder bool) {
	if w.papersInFolder(p) == wlbPapersNeeded-1 {
		p81Delete(p, wlbPaperItem, 1)
		p81Delete(p, wlbUsedFolderItem, 1)
		p81Give(p, wlbFullFolderItem, 1)
		w.setPapers(p, wlbPapersNeeded)
		p.SendMessage("You add the last page to Rat's folder. You should take this back to Rat as soon as possible.")
		p.SendMessage("You have added all the pages to the folder that Rat gave to you. You should take this folder back to Rat.")
		return
	}
	p81Delete(p, wlbPaperItem, 1)
	if emptyFolder {
		p81Delete(p, wlbEmptyFolderItem, 1)
		p81Give(p, wlbUsedFolderItem, 1)
	}
	count := w.papersInFolder(p) + 1
	w.setPapers(p, count)
	p.SendMessage("You add the page to the folder that Rat gave you.")
	remaining := wlbPapersNeeded - count
	plural := "s"
	if remaining == 1 {
		plural = ""
	}
	p.SendMessage("You need to find " + itoa(remaining) + " more page" + plural + ".")
}

func (w *whatLiesBelow) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	folderID := 0
	switch {
	case event.UsedItemID == wlbPaperItem:
		folderID = event.UsedWithItemID
	case event.UsedWithItemID == wlbPaperItem:
		folderID = event.UsedItemID
	default:
		return
	}
	if folderID != wlbEmptyFolderItem && folderID != wlbUsedFolderItem {
		return
	}
	event.Handled = true
	if w.quest.IsComplete(p) || w.papersInFolder(p) >= wlbPapersNeeded {
		return
	}
	w.usePaperOnFolder(p, folderID == wlbEmptyFolderItem)
}

func (w *whatLiesBelow) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != wlbWandItem || event.ObjectID != wlbChaosAltarObject {
		return
	}
	event.Handled = true
	if w.quest.GetStage(p) < wlbStageBriefed {
		return
	}
	enough := p.Inventory().GetAmount(wlbChaosRune) >= wlbRunesNeeded
	infusion := "fail"
	if enough {
		infusion = "ok"
	}
	w.ctx[p] = &wlbContext{infusion: infusion}
	if enough {
		p81Delete(p, wlbChaosRune, wlbRunesNeeded)
		p81Delete(p, wlbWandItem, 1)
		p81Give(p, wlbInfusedWandItem, 1)
		if w.quest.GetStage(p) < wlbStageInfused {
			w.quest.SetStage(p, wlbStageInfused)
		}
	}
	w.rt.startTranscript(p, wlbSurokNPC, wlbPage, "imbuing-the-wand-at-the-chaos-altar", nil)
}

func (w *whatLiesBelow) startRatVariant(p *game.Player, variant string, ctx *wlbContext,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) {
	w.ctx[p] = ctx
	w.rt.startTranscriptSelect(p, wlbRatNPC, wlbPage, variant, nil, selectFn)
}

func (w *whatLiesBelow) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	switch {
	case event.NpcID == wlbRatNPC:
		switch event.ItemID {
		case wlbPaperItem:
			event.Handled = true
			w.startRatVariant(p, "collecting-the-pages-using-the-folder-and-pages-on-rat-burgiss",
				&wlbContext{item: "paper-on-rat"}, nil)
		case wlbEmptyFolderItem:
			event.Handled = true
			w.startRatVariant(p, "starting-the-quest-talking-to-rat-burgiss-again",
				&wlbContext{item: "folder-on-rat"},
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					out := steps[:0:0]
					for _, step := range steps {
						if step.ID == "DkisA2" {
							out = append(out, step)
						}
					}
					return out
				})
		case wlbUsedFolderItem:
			event.Handled = true
			w.startRatVariant(p, "collecting-the-pages-using-the-folder-and-pages-on-rat-burgiss",
				&wlbContext{item: "used-folder-on-rat"}, nil)
		case wlbInfusedWandItem:
			event.Handled = true
			w.startRatVariant(p, "imbuing-the-wand-at-the-chaos-altar-talking-to-rat-burgiss-with-the-infused-wand-diary",
				&wlbContext{item: "infused-on-rat"}, nil)
		case wlbDiaryItem:
			event.Handled = true
			w.startRatVariant(p, "imbuing-the-wand-at-the-chaos-altar-talking-to-rat-burgiss-with-the-infused-wand-diary",
				&wlbContext{item: "diary-on-rat"}, nil)
		case wlbInstructionsItem:
			event.Handled = true
			w.startRatVariant(p, "talking-to-rat-burgiss",
				&wlbContext{item: "instructions-on-rat"}, nil)
		case wlbBeaconRingItem:
			event.Handled = true
			w.startRatVariant(p, "talking-to-rat-burgiss",
				&wlbContext{item: "ring-on-rat"}, nil)
		}
	case wlbSurokNPCs[event.NpcID]:
		switch event.ItemID {
		case wlbWandItem:
			event.Handled = true
			w.ctx[p] = &wlbContext{item: "wand-on-surok"}
			w.rt.startTranscript(p, wlbSurokNPC, wlbPage,
				"talking-to-surok-magis-talking-to-surok-magis-again-using-the-wand-or-diary-on-surok-magis", event.Target)
		case wlbDiaryItem:
			event.Handled = true
			w.ctx[p] = &wlbContext{item: "diary-on-surok"}
			w.rt.startTranscript(p, wlbSurokNPC, wlbPage,
				"talking-to-surok-magis-talking-to-surok-magis-again-using-the-wand-or-diary-on-surok-magis", event.Target)
		case wlbInstructionsItem:
			event.Handled = true
			w.ctx[p] = &wlbContext{item: "instructions-on-surok"}
			w.rt.startTranscript(p, wlbZaffNPC, wlbPage,
				"talking-to-zaff-talking-to-zaff-again-interacting-with-zaff-s-instructions", nil)
		case wlbBeaconRingItem:
			event.Handled = true
			stage := w.quest.GetStage(p)
			switch {
			case stage >= wlbStageKingFreed:
				w.ctx[p] = &wlbContext{ring: "after"}
				w.rt.startTranscript(p, wlbZaffNPC, wlbPage, "after-surok-has-been-defeated", nil)
			case stage >= wlbStageFight:
				w.ctx[p] = &wlbContext{ring: "on-surok-during-fight"}
				w.rt.startTranscriptSelect(p, wlbZaffNPC, wlbPage,
					"while-fighting-king-roald", nil, wlbDropRandomStep)
			default:
				w.ctx[p] = &wlbContext{ring: "on-surok"}
				w.rt.startTranscript(p, wlbZaffNPC, wlbPage,
					"talking-to-zaff-talking-to-zaff-again-operating-the-ring", nil)
			}
		}
	case wlbKingNPCs[event.NpcID] && event.ItemID == wlbSuroksLetter:
		event.Handled = true
		w.ctx[p] = &wlbContext{}
		w.rt.startTranscript(p, event.NpcID, wlbPage,
			"talking-to-surok-after-imbuing-the-wand-talking-to-king-roald-with-surok-s-letter-in-their-inventory",
			event.Target)
	}
}

func (w *whatLiesBelow) operateRing(p *game.Player) {
	stage := w.quest.GetStage(p)
	switch {
	case stage >= wlbStageKingFreed:
		w.ctx[p] = &wlbContext{ring: "after"}
		w.rt.startTranscript(p, wlbZaffNPC, wlbPage, "after-surok-has-been-defeated", nil)
	case stage >= wlbStageFight:
		king := w.fightKing[p]
		ring := "too-soon"
		if king != nil && king.CurrentHitpoints() > 0 && king.CurrentHitpoints() < wlbLowKingHP {
			ring = "success"
		}
		w.ctx[p] = &wlbContext{ring: ring}
		w.rt.startTranscriptSelect(p, wlbZaffNPC, wlbPage,
			"while-fighting-king-roald", nil, wlbDropRandomStep)
	default:
		loc := p.Location()
		dx := loc.X - wlbVarrockMidX
		if dx < 0 {
			dx = -dx
		}
		dy := loc.Y - wlbVarrockMidY
		if dy < 0 {
			dy = -dy
		}
		zaffDx := loc.X - wlbZaffShop.X
		if zaffDx < 0 {
			zaffDx = -zaffDx
		}
		zaffDy := loc.Y - wlbZaffShop.Y
		if zaffDy < 0 {
			zaffDy = -zaffDy
		}
		ring := "far"
		switch {
		case loc.Z != 0 || dx > wlbRingFarBlocks || dy > wlbRingFarBlocks:
			ring = "nowhere"
		case zaffDx <= wlbRingZaffRange && zaffDy <= wlbRingZaffRange:
			ring = "near"
		}
		w.ctx[p] = &wlbContext{ring: ring}
		w.rt.startTranscript(p, wlbZaffNPC, wlbPage,
			"talking-to-zaff-talking-to-zaff-again-operating-the-ring", nil)
	}
}

func (w *whatLiesBelow) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	option := strings.ToLower(event.Option)
	if event.ItemID == wlbBeaconRingItem && option == "operate" {
		event.Handled = true
		w.operateRing(p)
		return
	}
	if option != "read" {
		return
	}
	switch event.ItemID {
	case wlbEmptyFolderItem:
		event.Handled = true
		w.ctx[p] = &wlbContext{read: "empty"}
		w.rt.startTranscript(p, wlbRatNPC, wlbPage,
			"collecting-the-pages-reading-the-documents", nil)
	case wlbUsedFolderItem, wlbFullFolderItem, wlbPaperItem:
		event.Handled = true
		w.ctx[p] = &wlbContext{read: "paper"}
		w.rt.startTranscript(p, wlbRatNPC, wlbPage,
			"collecting-the-pages-reading-the-documents", nil)
	case wlbDiaryItem:
		event.Handled = true
		p.SendMessage("Beneath the arrogant caricature of this worthless deity lies the entrance to our most sacred work yet: the Tunnel of Chaos.")
	}
}

// ---- objects ----

func (w *whatLiesBelow) handleStatueExcavate(p *game.Player) {
	if w.tunnelIsOpen(p) {
		p81Move(p, wlbTunnelEntry)
		return
	}
	stage := w.quest.GetStage(p)
	if stage < wlbStageBriefed || w.quest.IsComplete(p) ||
		!p81Has(p, wlbBronzePickaxe, 1) {
		w.rt.startTranscript(p, wlbAnnaNPC, wlbPage,
			"statue-of-saradomin-attempting-to-dig-the-statue-of-saradomin-before-talking-to-anna-jones", nil)
		return
	}
	w.ctx[p] = &wlbContext{excavate: true}
	w.rt.startTranscript(p, wlbAnnaNPC, wlbPage,
		"statue-of-saradomin-talking-to-anna-jones-before-digging-the-statue-of-saradomin-excavating-the-statue-after-talking-to-anna-jones", nil)
}

func (w *whatLiesBelow) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	objectID := event.ObjectID
	if event.Definition != nil {
		objectID = event.Definition.ID()
	}
	switch {
	case objectID == wlbStatueObject:
		event.Handled = true
		w.handleStatueExcavate(p)
	case event.ObjectID == wlbPortalObject:
		event.Handled = true
		if !wlbHasChaosAccess(p) {
			p.SendMessage("You need a chaos talisman or a chaos tiara to pass through this portal.")
			return
		}
		p81Move(p, wlbChaosMaze)
	}
}

// ---- outlaws and the fight ----

func (w *whatLiesBelow) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if wlbOutlawNPCs[event.NpcID] {
		killer := event.Killer
		if killer == nil || event.NPC == nil {
			return
		}
		stage := w.quest.GetStage(killer)
		if stage < wlbStageStarted || stage >= wlbStageFolderBack {
			return
		}
		if w.papersInFolder(killer)+killer.Inventory().GetAmount(wlbPaperItem) >= wlbPapersNeeded {
			return
		}
		p81Drop(killer, wlbPaperItem, 1, event.NPC.Location())
		return
	}
	if event.NpcID != wlbFightKingNPC || event.NPC == nil {
		return
	}
	for p, king := range w.fightKing {
		if king == event.NPC {
			w.endFight(p, true)
			return
		}
	}
}

func (w *whatLiesBelow) fightOwnerOf(npc *game.NPC) *game.Player {
	for p, king := range w.fightKing {
		if king == npc {
			return p
		}
	}
	return nil
}

func (w *whatLiesBelow) handleNpcBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	owner := w.fightOwnerOf(event.NPC)
	if owner == nil || w.quest.GetStage(owner) != wlbStageFight {
		return
	}
	event.PreventDeath = true
	event.NPC.SetHitpoints(wlbKingReviveHP)
	if !w.prompted[owner] {
		w.prompted[owner] = true
		owner.SendMessage("Now would be a good time to summon Zaff!")
	}
}

func (w *whatLiesBelow) handleHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	owner := w.fightOwnerOf(npc)
	if owner == nil || w.quest.GetStage(owner) != wlbStageFight || w.prompted[owner] {
		return
	}
	damage := 0
	if hit, ok := event.Damage.(*game.HitDamage); ok && hit != nil {
		damage = hit.Damage()
	}
	if npc.CurrentHitpoints()-damage >= wlbLowKingHP {
		return
	}
	w.prompted[owner] = true
	owner.SendMessage("Now would be a good time to summon Zaff!")
}

func (w *whatLiesBelow) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(wlbFolderVarbit, w.papersInFolder(p))
	}
	stage := w.quest.GetStage(p)
	w.setSurokClothes(p, stage >= wlbStageFight && stage < wlbStageComplete)
}

func (w *whatLiesBelow) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event.Player != nil && w.fightKing[event.Player] != nil {
		w.endFight(event.Player, true)
	}
}

func (w *whatLiesBelow) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	if event.Player != nil && w.fightKing[event.Player] != nil {
		w.endFight(event.Player, true)
	}
}

func (w *whatLiesBelow) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	prefaced := stage > 0
	struck := ""
	if prefaced {
		struck = "<str>Rat Burgiss asked me to recover his papers from the outlaws.</str>"
	}
	switch {
	case stage >= wlbStageComplete:
		return []string{
			"<str>Rat Burgiss asked me to recover his papers from the outlaws.</str>",
			"<str>I delivered his letter to Surok and infused the wand at the Chaos Altar.</str>",
			"<str>With Zaff's help I freed King Roald and sealed Surok in the library.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= wlbStageKingFreed:
		return []string{
			"<str>Rat Burgiss asked me to recover his papers from the outlaws.</str>",
			"<str>Zaff and I saved King Roald and dealt with Surok.</str>",
			"",
			"I should report back to <col=800000>Rat Burgiss</col> for my reward.",
		}
	case stage >= wlbStageFight:
		return []string{
			"<str>Rat Burgiss asked me to recover his papers from the outlaws.</str>",
			"The King is under Surok's mind control! When he is weak I must",
			"operate <col=800000>Zaff's beacon ring</col> to summon him.",
		}
	case stage >= wlbStageZaffRing:
		return []string{
			struck,
			"I have <col=800000>Zaff's instructions</col> and his <col=800000>beacon ring</col>.",
			"I must weaken <col=800000>King Roald</col> in the palace library, then",
			"operate the ring when he is near death.",
		}
	case stage >= wlbStageRatKnows:
		return []string{
			struck,
			"Rat revealed he leads the Varrock Palace Secret Guard.",
			"",
			"I should visit <col=800000>Zaff</col> at his staff shop in Varrock.",
		}
	case stage >= wlbStageSurokNote:
		return []string{
			struck,
			"<str>I infused the wand at the Chaos Altar.</str>",
			"",
			"Surok gave me a <col=800000>letter</col> for Rat Burgiss south of Varrock.",
		}
	case stage >= wlbStageInfused:
		return []string{
			struck,
			"Surok gave me a <col=800000>wand</col> and <col=800000>Sin'keth's diary</col>.",
			"",
			"I need to bring the <col=800000>infused wand</col> and an",
			"<col=800000>empty bowl</col> back to Surok.",
		}
	case stage >= wlbStageBriefed:
		return []string{
			struck,
			"Surok gave me a <col=800000>wand</col> and <col=800000>Sin'keth's diary</col>.",
			"",
			"I need to use the wand on the <col=800000>Chaos Altar</col> with",
			"15 <col=800000>chaos runes</col> in my inventory.",
		}
	case stage >= wlbStageFolderBack:
		return []string{
			struck,
			"",
			"I should take <col=800000>Rat's letter</col> to <col=800000>Surok Magis</col>",
			"in the <col=800000>Varrock Palace Library</col>.",
		}
	case stage >= wlbStageStarted:
		return []string{
			"<str>Rat Burgiss asked me to recover his papers.</str>",
			"",
			"I need to kill <col=800000>outlaws</col> in their camp north-west of",
			"Varrock and put the pages they drop into <col=800000>Rat's folder</col>.",
			"I have collected " + itoa(w.papersInFolder(p)) + "/" + itoa(wlbPapersNeeded) + " pages.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Rat Burgiss</col>,",
		"stranded south of <col=800000>Varrock</col>.",
		"",
		"I need level 35 Runecraft and to have completed <col=800000>Rune</col>",
		"<col=800000>Mysteries</col>.",
	}
}

func registerWhatLiesBelow(rt *runtime, api *plugins.Api) *whatLiesBelow {
	w := &whatLiesBelow{
		rt: rt, api: api,
		ctx:       map[*game.Player]*wlbContext{},
		fightKing: map[*game.Player]*game.NPC{},
		prompted:  map[*game.Player]bool{},
		prompting: map[*game.Player]bool{},
	}
	w.quest = rt.registerQuest(api, QuestDef{
		Key:             "what_lies_below",
		Name:            wlbPage,
		VarpID:          wlbVarp,
		HasVarp:         true,
		VarbitID:        wlbVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(wlbStageStarted),
		CompletionValue: intPtr(wlbStageComplete),
		// Script 4029 completes at the cache DB threshold
		// 150, so the final stage goes on the wire as 150.
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= wlbStageComplete {
				return wlbVarbitComplete
			}
			return stage
		},
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillRunecrafting, Amount: 8000, Label: "Runecraft"},
			{SkillID: game.SkillDefence, Amount: 2000, Label: "Defence"},
		},
		ScrollItemID: intPtr(wlbBeaconRingItem),
		OtherRewards: []string{
			"Access to the Chaos Altar shortcut",
			"5 Battlestaves in Zaff's store",
		},
		BuildJournal: w.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillRunecrafting, 8000)
			p.Skills().AddExperiences(game.SkillDefence, 2000)
		},
	})
	api.PersistAttribute(wlbPapersAttribute)
	api.PersistAttribute(wlbTunnelAttribute)

	api.OnNpcDialogueVariant(w.selectVariant)
	api.OnNpcDialogueCondition(w.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.handleNpcInteraction,
	})
	api.OnCustomEvent("npc-dialogue:hook", w.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", w.handleStartChoice)
	api.OnCustomEvent("npc-dialogue:action", w.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:condition", w.handleFolderReplacement)
	api.OnCustomEvent("npc-dialogue:line", w.handleDialogueLine)
	api.OnItemOnItem(w.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(w.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(w.handleItemOnNpc, nil)
	api.OnItemAction(w.handleItemAction)
	api.OnObjectInteraction(w.handleObjectInteraction)
	api.OnNpcDeath(w.handleNpcDeath)
	api.OnNpcBeforeDeath(w.handleNpcBeforeDeath)
	api.OnCombatHitDamage(w.handleHitDamage)
	api.OnPlayerLogin(w.handleLogin)
	api.OnPlayerLogout(w.handleLogout)
	api.OnPlayerDeath(w.handlePlayerDeath)
	return w
}
