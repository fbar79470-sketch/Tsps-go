package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Contact! (members), ported from Contact.Quest.js
// (1,253 lines) plus contact/Traps.Contact.js (327
// lines). The words come from the "Contact!" transcript
// page (plus the "Jex", "Osman" and "Sophanem Guard"
// pages); this file supplies the variant selectors for the
// High Priest, Jex, the Sophanem guards, Maisa and Osman,
// the prose-condition answers (requirements,
// tinderbox/torch purchases, Maisa's Prince Ali quiz, the
// Keris hand-out), the three cut scenes, the temple
// cellar/dungeon route, Kaleef's body, the Giant Scarab
// fight, the completion reward, the combat lamp and the
// dungeon spike/spear traps.
//
// Stages (varbit 3274 "contact", varp 964): 10 agreed,
// 20 cut scene 1 done, 30 asked about a way in, 40 Jex
// told, 50 parchment taken, 60 Maisa convinced, 70 Osman
// agreed, 90 cut scene 2 done, 100 scarab active, 110
// scarab dead, 120 Osman's account heard, 130 complete.
// Sibling varbits: 3275 people visible, 3276 bankers,
// 3279 been downstairs, 3284 Maisa invisible, 3287 lamp
// wishes, 13866-13871 progress mirrors.
//
// Requirements: Prince Ali Rescue and Icthlarin's Little
// Helper (upstream key spelling "ictlharins_little_helper").
// Rewards: 1 QP, 7,000 Thieving XP, combat lamp (two
// 7,000 XP wishes), Keris dagger, Sophanem dungeon/bank/
// shops access.
//
// Gaps (upstream's): the scarab's summoned riders and the
// cave-in are not modelled; Kaleef's body (44597) cannot
// leave the searchable range; a wrong Prince Ali answer
// replays the full quiz; the Sophanem bank booths are not
// closed pre-quest; no post-quest Jex variant, so a
// completed player replays the beetle-battle variant.
// Trap failure chance below 84 is upstream's 1-in-10.

const (
	contactPage    = "Contact!"
	contactJexPage = "Jex"
	contactVarp    = 964
	contactVarbit  = 3274

	contactStageStarted   = 10
	contactStageCutscene1 = 20
	contactStageAsked     = 30
	contactStageJexTold   = 40
	contactStageBody      = 50
	contactStageMaisa     = 60
	contactStageOsman     = 70
	contactStageCaves     = 90
	contactStageBoss      = 100
	contactStageBossDead  = 110
	contactStageOsmanTalk = 120
	contactStageComplete  = 130

	contactJexNPC       = 3875
	contactMaisaNPC     = 3876
	contactMaisaMulti   = 6164
	contactOsmanNPC     = 4286
	contactOsmanDungeon = 11568
	contactCoenusNPC    = 11499
	contactScarabNPC    = 797
	contactGuardChatNPC = 3881

	contactTempleLadderObj = 20275
	contactTrapdoorObj     = 20340
	contactBossLadderObj   = 20287
	contactBodyObj         = 44597
	contactSpikeTrapObj    = 20271
	contactSpearTrapObj    = 20272

	contactTinderboxItem = 590
	contactLitTorchItem  = 594
	contactTorchItem     = 595
	contactUnlitTorch    = 596
	contactCoinsItem     = 995
	contactKerisItem     = 10581
	contactParchmentItem = 10585
	contactLampItem      = 10586

	contactTinderboxPrice = 50
	contactTorchPrice     = 200
	contactKerisPrice     = 20000
	contactLampXP         = 7000

	contactBitsAttr       = "quest.contact.bits"
	contactLampWishesAttr = "contact:lamp-wishes"
	contactBitHPMenu      = 1 << 0
	contactBitOsmanMet    = 1 << 1
	contactBitKeris       = 1 << 2
	contactBitBody        = 1 << 3
	contactCrossingAttr   = "contact:trap-crossing"
)

var (
	contactHighPriests = map[int]bool{4206: true, 11502: true}
	contactMaisaNPCs   = map[int]bool{contactMaisaNPC: true, contactMaisaMulti: true}
	contactGuards      = map[int]bool{3881: true, 3882: true, 3883: true, 3884: true}
	contactOwnedNPCs   = map[int]bool{
		contactMaisaNPC: true, contactOsmanNPC: true,
		contactOsmanDungeon: true, contactScarabNPC: true,
	}
	contactLampSkills = []struct {
		skill   int
		message string
	}{
		{game.SkillAttack, "You wish for strengthened Attack - your wish comes true as you gain 7000 XP."},
		{game.SkillStrength, "You wish for strengthened Strength - your muscles bulge as you gain 7000 XP."},
		{game.SkillDefence, "You wish for strengthened Defence - your wish comes true as you gain 7000 XP."},
		{game.SkillHitpoints, "You wish for strengthened Hitpoints - you feel tougher as you gain 7000 XP."},
		{game.SkillRanged, "You wish for strengthened Ranged skill - your eye becomes keener as you gain 7000 XP."},
		{game.SkillMagic, "You wish for strengthened Magic skill - your mind feels expansive as you gain 7000 XP."},
	}
	contactCellarLanding = game.Location{X: 2765, Y: 5131, Z: 0}
	contactMazeEntry     = game.Location{X: 2166, Y: 4409, Z: 2}
	contactBossLanding   = game.Location{X: 2297, Y: 4298, Z: 0}
	contactBossSpawn     = game.Location{X: 2269, Y: 4316, Z: 0}
	contactOsmanSpawn    = game.Location{X: 2274, Y: 4315, Z: 0}
	contactParchment     = []string{
		"Kaleef,",
		"Your mission is to relieve our agent inside Menaphos. We know of a tunnel beneath the " +
			"Temple of the Lesser Gods you can use to bypass the lockdown. Be vigilant of traps and " +
			"the hostile natives. They're about as welcoming as the Menaphites, only slightly better " +
			"looking.",
		"Os",
	}
	contactCameras = map[string]struct {
		move, look CameraTile
		shake      bool
	}{
		"starting-out-cut-scene-1-sophanem-and-menaphos-meet": {
			CameraTile{3278, 2786, 480}, CameraTile{3261, 2783, 320}, false},
		"i-spy-with-my-little-eye-cut-scene-2-osman-sneaks-into-sophanem": {
			CameraTile{3297, 2799, 500}, CameraTile{3314, 2799, 340}, false},
		"beetle-battle-cut-scene-3-osman-and-maisa-speak-below-sophanem": {
			CameraTile{2263, 4327, 610}, CameraTile{2260, 4313, 410}, true},
	}
)

type contactQuest struct {
	rt           *runtime
	api          *plugins.Api
	quest        *Quest
	scenes       *QuestScenes
	answersRight map[*game.Player]int
	guardAsked   map[*game.Player]bool
	osmanWrong   map[*game.Player]bool
	tracked      map[*game.Player]map[string]*game.NPC
	cameraToken  map[*game.Player]int
	lampSlot     map[*game.Player]int
	lampWishesAt map[*game.Player]int
	random       func() float64
	// trap timing state (Traps.Contact.js)
	pendingSetOff map[*game.Player][]func()
	setOffCycle   map[*game.Player]int64
	clickCycle    map[*game.Player]int64
	passWaiting   map[*game.Player]bool
	crossingCycle map[*game.Player]int64
	cycle         func() int64
}

func (c *contactQuest) stage(p *game.Player) int { return c.quest.GetStage(p) }
func (c *contactQuest) bits(p *game.Player) int  { return p81Attr(p, contactBitsAttr) }
func (c *contactQuest) hasBit(p *game.Player, bit int) bool {
	return c.bits(p)&bit != 0
}
func (c *contactQuest) setBit(p *game.Player, bit int) {
	p.SetAttribute(contactBitsAttr, c.bits(p)|bit)
}
func (c *contactQuest) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(c.rt, p, "prince_ali_rescue") &&
		k132aQuestComplete(c.rt, p, "ictlharins_little_helper")
}
func (c *contactQuest) hasTorch(p *game.Player) bool {
	return p81Has(p, contactLitTorchItem, 1) || p81Has(p, contactTorchItem, 1) ||
		p81Has(p, contactUnlitTorch, 1)
}
func (c *contactQuest) hasKeris(p *game.Player) bool {
	return c.hasBit(p, contactBitKeris) || p81Has(p, contactKerisItem, 1)
}
func contactNorm(s string) string {
	return strings.TrimRight(strings.TrimSpace(strings.ToLower(s)), ".!?")
}
func contactNear(npc *game.NPC, x, y int) bool {
	if npc == nil {
		return false
	}
	loc := npc.Location()
	return max(coaAbs(loc.X-x), coaAbs(loc.Y-y)) <= 10
}
func contactInDungeon(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	loc := npc.Location()
	return loc.X >= 2100 && loc.X <= 2500 && loc.Y >= 4200 && loc.Y <= 4500
}
func contactInDungeonArea(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 2100 && loc.X <= 2500 && loc.Y >= 4200 && loc.Y <= 4500
}

// ---- cut scenes ----

type contactShakeSender interface {
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
}

func (c *contactQuest) playCutscene(p *game.Player, npcID int, variant string) {
	if shot, ok := contactCameras[variant]; ok {
		c.stopCamera(p)
		c.scenes.Controls(p, true, true)
		c.scenes.Camera(p, shot.move, shot.look, DefaultCameraRates)
		c.watchCamera(p, shot.shake)
	}
	c.rt.startTranscript(p, npcID, contactPage, variant, nil)
}
func (c *contactQuest) watchCamera(p *game.Player, shake bool) {
	c.cameraToken[p]++
	token := c.cameraToken[p]
	if shake {
		for i := 0; i < 5; i++ {
			c.scenes.Later(p, 38+i*4, func() {
				if c.cameraToken[p] != token {
					return
				}
				if sender, ok := p.Session.(contactShakeSender); ok && sender != nil {
					// CameraShake "atmospheric", 0, 5, 0, 0 upstream.
					sender.SendCameraShake(0, 5, 0, 0)
				}
			})
		}
	}
	var poll func()
	poll = func() {
		if c.cameraToken[p] != token {
			return
		}
		if c.scenes.ChatOpen(p) {
			c.scenes.Later(p, 1, poll)
			return
		}
		c.stopCamera(p)
	}
	c.scenes.Later(p, 1, poll)
}
func (c *contactQuest) stopCamera(p *game.Player) {
	if _, ok := c.cameraToken[p]; !ok {
		return
	}
	delete(c.cameraToken, p)
	c.scenes.Cancel(p)
	c.scenes.Controls(p, false, false)
	if sender := arsSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
}
func (c *contactQuest) scheduleCutscene(p *game.Player, npcID int, variant string) {
	c.rt.p81Later(p, 1, func() { c.playCutscene(p, npcID, variant) })
}

// ---- tracked NPCs ----

func (c *contactQuest) trackNpc(p *game.Player, key string, id int, loc game.Location) *game.NPC {
	tracked := c.tracked[p]
	if tracked == nil {
		tracked = map[string]*game.NPC{}
		c.tracked[p] = tracked
	}
	if existing := tracked[key]; existing != nil && existing.IsRegistered() {
		return existing
	}
	delete(tracked, key)
	npc := p81SpawnOwner(c.api, id, loc, p)
	if npc != nil {
		tracked[key] = npc
	}
	return npc
}
func (c *contactQuest) removeTracked(p *game.Player, key string) {
	if tracked := c.tracked[p]; tracked != nil && tracked[key] != nil {
		c.api.RemoveNpc(tracked[key])
		delete(tracked, key)
	}
}
func (c *contactQuest) removeOwnedNpcs(p *game.Player) {
	for key := range c.tracked[p] {
		c.removeTracked(p, key)
	}
	delete(c.tracked, p)
	if c.rt.npcsFunc != nil {
		for _, npc := range c.rt.npcsFunc() {
			if npc != nil && npc.Owner() == p && contactOwnedNPCs[npc.ID] {
				c.api.RemoveNpc(npc)
			}
		}
	}
}
func (c *contactQuest) syncMaisaVisibility(p *game.Player) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3284, boolInt(c.stage(p) >= contactStageBoss))
	}
}
func (c *contactQuest) ensureDungeonOsman(p *game.Player) {
	if c.stage(p) == contactStageBossDead {
		c.trackNpc(p, "osman", contactOsmanDungeon, contactOsmanSpawn)
	}
}
func (c *contactQuest) buy(p *game.Player, itemID, price int) bool {
	if p.Inventory().IsFull() {
		p.SendMessage("You don't have enough room in your inventory.")
		return false
	}
	if !p81Has(p, contactCoinsItem, price) {
		p.SendMessage("You don't have enough coins.")
		return false
	}
	p81Delete(p, contactCoinsItem, price)
	p81Give(p, itemID, 1)
	return true
}

// ---- variants ----

func (c *contactQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	variant := ""
	switch {
	case contactHighPriests[ctx.NpcID]:
		if !k132aQuestComplete(c.rt, p, "ictlharins_little_helper") {
			return nil
		}
		switch stage := c.stage(p); {
		case stage == 0:
			variant = "starting-out-talking-to-the-high-priest"
		case stage <= contactStageCutscene1:
			if c.hasBit(p, contactBitHPMenu) {
				variant = "starting-out-talking-to-high-priest-after-the-cutscene-talking-to-the-high-priest-again-before-asking-if-there-is-a-way-in-from-below"
			} else {
				variant = "starting-out-talking-to-high-priest-after-the-cutscene"
			}
		case stage == contactStageAsked:
			variant = "starting-out-talking-to-high-priest-again-before-visiting-jex"
		case stage < contactStageOsmanTalk:
			variant = "the-route-into-menaphos-talking-to-high-priest-before-entering-the-cellar"
		case stage < contactStageComplete:
			variant = "contact-established"
		default:
			variant = "standard-dialogue-after-finishing-contact"
		}
	case ctx.NpcID == contactJexNPC:
		switch stage := c.stage(p); {
		case stage < contactStageAsked:
			variant = "standard-dialogue"
		case stage == contactStageAsked:
			variant = "the-route-into-menaphos-talking-to-jex"
		case stage == contactStageJexTold:
			variant = "the-route-into-menaphos-talking-to-jex-again-before-entering-the-cellar"
		case stage < contactStageCaves:
			variant = "the-sect-of-scabaras-talking-to-jex-after-entering-the-tunnels"
		case c.quest.IsComplete(p):
			variant = "standard-dialogue"
		default:
			variant = "beetle-battle-talking-to-jex"
		}
	case contactGuards[ctx.NpcID]:
		if c.quest.IsComplete(p) {
			variant = "sophanem-bank"
		} else {
			c.guardAsked[p] = false
			variant = "the-sect-of-scabaras-talking-to-sophanem-guard-before-entering-the-tunnels"
		}
	case contactMaisaNPCs[ctx.NpcID]:
		if !contactInDungeon(ctx.NPC) {
			return nil
		}
		switch stage := c.stage(p); {
		case stage < contactStageJexTold:
			return nil
		case stage <= contactStageBody:
			c.answersRight[p] = 0
			variant = "kaleef-s-corpse-talking-to-maisa"
		case stage == contactStageMaisa:
			variant = "kaleef-s-corpse-talking-to-maisa-again-after-correctly-answering-but-before-speaking-to-osman"
		default:
			return nil
		}
	case ctx.NpcID == contactOsmanNPC:
		stage := c.stage(p)
		switch {
		case contactInDungeon(ctx.NPC):
			if stage != contactStageBossDead {
				return nil
			}
			variant = "beetle-battle-talking-to-osman-after-the-battle"
		case stage >= contactStageComplete:
			variant = "standard-dialogue-after-contact"
		case contactNear(ctx.NPC, 3289, 2818): // Sophanem Osman
			if stage != contactStageOsman {
				return nil
			}
			variant = "i-spy-with-my-little-eye-talking-to-osman-outside-sophanem"
		case contactNear(ctx.NPC, 3286, 3180): // Al Kharid Osman
			switch {
			case stage == contactStageMaisa:
				c.osmanWrong[p] = false
				if c.hasBit(p, contactBitOsmanMet) {
					variant = "i-spy-with-my-little-eye-talking-to-osman-at-al-kharid-again-after-failing-to-persuade-him"
				} else {
					variant = "i-spy-with-my-little-eye-talking-to-osman-at-al-kharid"
				}
			case stage == contactStageOsman:
				variant = "i-spy-with-my-little-eye-talking-to-osman-at-al-kharid-again-after-succeeding-to-persuade-him"
			case stage > contactStageOsman && stage < contactStageComplete:
				variant = "i-spy-with-my-little-eye-speaking-to-not-osman-in-al-kharid"
			default:
				return nil
			}
		default:
			return nil
		}
	default:
		return nil
	}
	// Jex's standard page and the guard bank page are not
	// on the Contact! page upstream (bare variant names).
	if variant == "standard-dialogue" || variant == "sophanem-bank" {
		return plugins.DialogueVariant(variant)
	}
	return plugins.DialogueVariantOnPage(contactPage, variant)
}

// widenMaisaTalkRange: talk across the chasm on Maisa's
// quiz stages.
func (c *contactQuest) widenMaisaTalkRange(event *plugins.NpcRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType == 0 {
		return
	}
	if !contactMaisaNPCs[event.NpcID] || (event.NPC != nil && event.NPC.Owner() != nil) {
		return
	}
	if stage := c.stage(event.Player); stage >= contactStageJexTold && stage <= contactStageMaisa {
		event.Range = 10
	}
}

// ---- conditions / choices / actions ----

func (c *contactQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "qOPORa":
		return p81Answer(k132aQuestComplete(c.rt, p, "ictlharins_little_helper"))
	case "al2pYK":
		return p81Answer(c.stage(p) >= contactStageStarted)
	case "eHzg2g":
		return p81Answer(!c.meetsRequirements(p))
	case "LIHxRe", "aPBeLE":
		return p81Answer(p81Has(p, contactTinderboxItem, 1))
	case "RN1-ss", "tREXKm":
		return p81Answer(!p81Has(p, contactTinderboxItem, 1))
	case "doqSMl":
		return p81Answer(c.hasTorch(p))
	case "953AIu":
		return p81Answer(!c.hasTorch(p))
	case "IjxRNT":
		return p81Answer(c.answersRight[p] == 0)
	case "PeJYOi":
		return p81Answer(c.answersRight[p] == 1)
	case "qEP0VV":
		return p81Answer(c.answersRight[p] >= 2)
	case "2GWmuO", "3M8FWU":
		return p81Answer(!c.hasKeris(p))
	case "fvwmsv":
		return p81Answer(!p.Inventory().IsFull() && p81Has(p, contactCoinsItem, contactKerisPrice))
	case "J1tNbh":
		return p81Answer(!p81Has(p, contactCoinsItem, contactKerisPrice))
	case "uFe5fC":
		return p81Answer(p.Inventory().IsFull())
	case "vfn6Zm":
		return p81Answer(!p81Has(p, contactCoinsItem, contactTinderboxPrice))
	case "e8_z0u":
		return p81Answer(p81Has(p, contactCoinsItem, contactTinderboxPrice))
	case "uVRbPq":
		return p81Answer(!p81Has(p, contactCoinsItem, contactTorchPrice))
	case "pnDEHH":
		return p81Answer(p81Has(p, contactCoinsItem, contactTorchPrice))
	case "xZ1Dh7":
		return p81Answer(!c.guardAsked[p])
	case "97VNU2":
		return p81Answer(c.guardAsked[p])
	case "seRhY5":
		return p81Answer(!c.osmanWrong[p])
	case "S-upHg":
		return p81Answer(c.osmanWrong[p])
	}
	return nil
}

func (c *contactQuest) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if ok && event.Player != nil && contactMaisaNPCs[event.NPCID] && event.StepID == "qEP0VV" {
		c.quest.SetStage(event.Player, contactStageMaisa)
	}
}

func (c *contactQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	p, value := event.Player, contactNorm(event.Option)
	switch {
	case contactHighPriests[event.NPCID]:
		if c.stage(p) <= contactStageCutscene1 {
			c.setBit(p, contactBitHPMenu)
			if value == "is there any way into menaphos from below" {
				c.quest.SetStage(p, contactStageAsked)
			}
		}
	case event.NPCID == contactJexNPC:
		if c.stage(p) == contactStageAsked && value == "i'd better get down there" {
			c.quest.SetStage(p, contactStageJexTold)
		}
	case contactGuards[event.NPCID]:
		switch value {
		case "what are you doing down here", "do you have a tinderbox",
			"do you have a torch", "how come you're not spotty":
			c.guardAsked[p] = true
		}
	case contactMaisaNPCs[event.NPCID]:
		if value == "draynor village" || value == "leela" {
			c.answersRight[p] = min(2, c.answersRight[p]+1)
		}
	case event.NPCID == contactOsmanNPC:
		stage := c.stage(p)
		switch {
		case stage >= contactStageComplete && value == "i'd like to talk about sq'irks":
			c.api.EmitCustomEvent("sorceress-s-garden:osman-helped",
				map[string]any{"player": p})
		case value == "it could drive a wedge between the menaphite cities":
			if stage == contactStageMaisa {
				c.quest.SetStage(p, contactStageOsman)
			}
		case value == "it must be boring here" ||
			value == "there might be treasures underneath sophanem" ||
			value == "it would give you the chance to spy first hand" ||
			value == "i don't know":
			c.osmanWrong[p] = true
		case value == "i want to talk to you about sophanem":
			if stage == contactStageMaisa {
				c.setBit(p, contactBitOsmanMet)
			}
		}
	}
}

func (c *contactQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "DFAYNr": // cut scene 1 begins
		event.Handled = true
		if c.stage(p) == 0 {
			c.quest.SetStage(p, contactStageStarted)
		}
		c.scheduleCutscene(p, contactCoenusNPC,
			"starting-out-cut-scene-1-sophanem-and-menaphos-meet")
	case "tEWAER": // end of cut scene 1
		event.Handled, event.End = true, true
		if c.stage(p) == contactStageStarted {
			c.quest.SetStage(p, contactStageCutscene1)
		}
	case "vATumM", "5mF9rl": // guard tinderbox
		if !c.buy(p, contactTinderboxItem, contactTinderboxPrice) {
			event.Handled, event.End = true, true
		}
	case "uBuEbx", "cnHVxj": // guard unlit torch
		if !c.buy(p, contactUnlitTorch, contactTorchPrice) {
			event.Handled, event.End = true, true
		}
	case "CtRXdK": // cut scene 2 begins
		event.Handled = true
		if c.stage(p) == contactStageOsman {
			c.scheduleCutscene(p, contactOsmanNPC,
				"i-spy-with-my-little-eye-cut-scene-2-osman-sneaks-into-sophanem")
		}
	case "1qe3Gi": // after cut scene 2
		event.Handled = true
		if c.stage(p) == contactStageOsman {
			c.quest.SetStage(p, contactStageCaves)
		}
	case "_dkntA": // the Giant Scarab attacks
		event.Handled, event.End = true, true
		if c.stage(p) == contactStageCaves {
			c.quest.SetStage(p, contactStageBoss)
			c.syncMaisaVisibility(p)
			c.spawnGiantScarab(p)
		}
	case "1Ipn6a": // Osman leaves the cavern
		c.removeTracked(p, "osman")
		if c.stage(p) == contactStageBossDead {
			c.quest.SetStage(p, contactStageOsmanTalk)
			c.syncMaisaVisibility(p)
			c.sendPeopleVisible(p)
		}
	case "Rc_Gnh": // Osman hands over the unclaimed Keris
		if p.Inventory().IsFull() {
			event.Handled = true
			p.SendMessage("You don't have enough room to carry the dagger.")
			return
		}
		p81Give(p, contactKerisItem, 1)
		c.setBit(p, contactBitKeris)
	case "wxq343": // replacement Keris
		if c.buy(p, contactKerisItem, contactKerisPrice) {
			c.setBit(p, contactBitKeris)
		} else {
			event.Handled, event.End = true, true
		}
	case "5AdqF8": // quest complete
		event.Handled, event.End = true, true
		if c.stage(p) >= contactStageOsmanTalk && !c.quest.IsComplete(p) {
			c.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- dungeon ----

func (c *contactQuest) spawnGiantScarab(p *game.Player) {
	if tracked := c.tracked[p]; tracked != nil && tracked["boss"] != nil &&
		tracked["boss"].IsRegistered() {
		return
	}
	c.trackNpc(p, "boss", contactScarabNPC, contactBossSpawn)
	c.removeTracked(p, "maisa")
}

func (c *contactQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != contactScarabNPC || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if owner := event.NPC.Owner(); owner != nil && owner != p {
		return
	}
	if tracked := c.tracked[p]; tracked == nil || tracked["boss"] != event.NPC {
		return
	}
	delete(c.tracked[p], "boss")
	if c.stage(p) != contactStageBoss {
		return
	}
	c.quest.SetStage(p, contactStageBossDead)
	p81Drop(p, contactKerisItem, 1, event.NPC.Location())
	c.ensureDungeonOsman(p)
}

func (c *contactQuest) handleLadderClaim(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request.Player == nil || request.Handled {
		return
	}
	switch request.ObjectID {
	case contactTempleLadderObj:
		request.Handled = true
		c.useTempleLadder(request.Player)
	case contactTrapdoorObj:
		request.Handled = true
		c.useCellarTrapdoor(request.Player)
	case contactBossLadderObj:
		request.Handled = true
		c.useBossLadder(request.Player)
	}
}
func (c *contactQuest) useTempleLadder(p *game.Player) {
	if c.stage(p) >= contactStageJexTold || c.quest.IsComplete(p) {
		p81Move(p, contactCellarLanding)
		return
	}
	c.rt.startTranscript(p, contactJexNPC, contactJexPage,
		"standard-dialogue-attempting-to-climb-down-the-nearby-ladder", nil)
}
func (c *contactQuest) useBossLadder(p *game.Player) {
	if c.stage(p) < contactStageJexTold && !c.quest.IsComplete(p) {
		p.SendMessage("You should speak to Jex about these tunnels first.")
		return
	}
	p81Move(p, contactBossLanding)
	if c.stage(p) != contactStageCaves {
		return
	}
	if tracked := c.tracked[p]; tracked == nil || tracked["boss"] == nil ||
		!tracked["boss"].IsRegistered() {
		c.scheduleCutscene(p, contactOsmanNPC,
			"beetle-battle-cut-scene-3-osman-and-maisa-speak-below-sophanem")
	}
}
func (c *contactQuest) useCellarTrapdoor(p *game.Player) {
	stage := c.stage(p)
	if stage < contactStageJexTold && !c.quest.IsComplete(p) {
		p.SendMessage("You should speak to Jex about these tunnels first.")
		return
	}
	p81Move(p, contactMazeEntry)
	if stage == contactStageBossDead {
		c.ensureDungeonOsman(p)
		return
	}
	if stage == contactStageJexTold {
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(3279, 1)
		}
		c.rt.startTranscript(p, contactGuardChatNPC, contactPage,
			"the-sect-of-scabaras-talking-to-sophanem-guard-when-entering-the-tunnels", nil)
	}
}

func (c *contactQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if event.ObjectID == contactSpikeTrapObj || event.ObjectID == contactSpearTrapObj {
		return c.clickTrap(event)
	}
	if event.ObjectID != contactBodyObj {
		return false
	}
	event.Handled = true
	if c.stage(p) < contactStageJexTold {
		return true
	}
	if c.hasBit(p, contactBitBody) || p81Has(p, contactParchmentItem, 1) {
		p.SendMessage("There is nothing else of interest on the body.")
		return true
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You don't have enough room to take anything.")
		return true
	}
	p81Give(p, contactParchmentItem, 1)
	c.setBit(p, contactBitBody)
	if c.stage(p) == contactStageJexTold {
		c.quest.SetStage(p, contactStageBody)
	}
	p.SendMessage("You search the body and find a bloody parchment.")
	return true
}

// ---- items: combat lamp + parchment ----

func (c *contactQuest) lampWishes(p *game.Player) int {
	return max(0, min(2, p81Attr(p, contactLampWishesAttr)))
}
func (c *contactQuest) setLampWishes(p *game.Player, wishes int) {
	p.SetAttribute(contactLampWishesAttr, wishes)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3287, wishes)
	}
}
func (c *contactQuest) openLampMenu(p *game.Player, more bool) {
	var pairs []any
	add := func(label string, fn func()) {
		pairs = append(pairs, label, plugins.PromptCallback(
			func(*game.Player, int, string) { fn() }))
	}
	if more {
		add("Ranged.", func() { c.chooseLamp(p, 4) })
		add("Magic.", func() { c.chooseLamp(p, 5) })
		add("Nothing at the moment.", func() { c.closeLamp(p) })
		add("Previous wishes.", func() { c.openLampMenu(p, false) })
	} else {
		add("Attack.", func() { c.chooseLamp(p, 0) })
		add("Strength.", func() { c.chooseLamp(p, 1) })
		add("Defence.", func() { c.chooseLamp(p, 2) })
		add("Hitpoints.", func() { c.chooseLamp(p, 3) })
		add("Another wish.", func() { c.openLampMenu(p, true) })
	}
	c.api.SendMultiChatboxPrompt(p, "<col=000080>Which stat do you wish for?", pairs...)
}
func (c *contactQuest) closeLamp(p *game.Player) {
	delete(c.lampSlot, p)
	delete(c.lampWishesAt, p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}
func (c *contactQuest) lampInSlot(p *game.Player) bool {
	slot, ok := c.lampSlot[p]
	return ok && p.Inventory().Get(slot).ID() == contactLampItem
}
func (c *contactQuest) chooseLamp(p *game.Player, index int) {
	wishes, ok := c.lampWishesAt[p]
	if !ok || wishes != c.lampWishes(p) || !c.lampInSlot(p) || wishes >= 2 {
		c.closeLamp(p)
		return
	}
	choice := contactLampSkills[index]
	skills := p.Skills()
	before := skills.Experience(choice.skill)
	skills.AddExperienceWithMultipliers(choice.skill, contactLampXP, true)
	if skills.Experience(choice.skill) == before {
		c.closeLamp(p)
		p.SendMessage("You cannot gain experience in that skill right now.")
		return
	}
	slot := c.lampSlot[p]
	p.SendMessage(choice.message)
	c.setLampWishes(p, wishes+1)
	c.closeLamp(p)
	if wishes+1 >= 2 {
		p.SendMessage("The lamp dissipates into smoke that drifts away.")
		p.Inventory().DeleteAtSlot(slot, 1, true)
	}
}
func (c *contactQuest) rubLamp(event *plugins.PluginItemActionEvent) {
	p := event.Player
	if c.lampWishes(p) >= 2 {
		p.SendMessage("The lamp has already granted both of its wishes.")
		return
	}
	if p.Inventory().Get(event.Slot).ID() != contactLampItem {
		return
	}
	c.lampSlot[p] = event.Slot
	c.lampWishesAt[p] = c.lampWishes(p)
	c.openLampMenu(p, false)
}
func (c *contactQuest) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	option := strings.ToLower(event.Option)
	switch {
	case event.ItemID == contactLampItem && strings.Contains(option, "rub"):
		event.Handled = true
		c.rubLamp(event)
	case event.ItemID == contactParchmentItem && strings.Contains(option, "read"):
		event.Handled = true
		manager := event.Player.GetDialogueManager()
		if manager == nil {
			return
		}
		builder := game.NewDialogueChainBuilder()
		for i, paragraph := range contactParchment {
			builder.Add(game.NewStatementDialogue(i, paragraph))
		}
		builder.Add(game.NewEndDialogue(len(contactParchment)))
		manager.StartDialogues(builder)
	}
}
func (c *contactQuest) handleGroundItemPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != contactKerisItem {
		return
	}
	if !event.Player.Inventory().IsFull() {
		c.setBit(event.Player, contactBitKeris)
	}
}

// ---- login / journal / reward ----

func (c *contactQuest) sendPeopleVisible(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(3275, boolInt(c.stage(p) >= contactStageOsmanTalk))
	sender.SendVarbit(3276, boolInt(c.quest.IsComplete(p)))
}
func (c *contactQuest) syncProgress(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := c.stage(p)
	sender.SendVarbit(3279, boolInt(stage >= contactStageJexTold))
	sender.SendVarbit(13866, boolInt(stage >= contactStageCutscene1))
	sender.SendVarbit(13867, boolInt(stage >= contactStageBody))
	sender.SendVarbit(13868, boolInt(stage >= contactStageMaisa))
	sender.SendVarbit(13869, boolInt(stage >= contactStageOsman))
	sender.SendVarbit(13870, boolInt(stage >= contactStageCaves))
	sender.SendVarbit(13871, boolInt(stage >= contactStageOsmanTalk))
}
func (c *contactQuest) syncVarps(p *game.Player) {
	c.sendPeopleVisible(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3287, c.lampWishes(p))
	}
	c.syncProgress(p)
}
func (c *contactQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	c.rt.refreshQuestList(p, false)
	c.sendPeopleVisible(p)
	c.syncMaisaVisibility(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3287, c.lampWishes(p))
	}
	c.syncProgress(p)
	if contactInDungeonArea(p) {
		c.ensureDungeonOsman(p)
	}
}
func (c *contactQuest) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	delete(c.lampSlot, p)
	delete(c.lampWishesAt, p)
	c.stopCamera(p)
	c.removeOwnedNpcs(p)
}

func (c *contactQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= contactStageComplete:
		return []string{
			"<str>I spoke to the High Priest of Icthlarin about the citizens of</str>",
			"<str>Sophanem trapped in Menaphos.</str>",
			"<str>With Maisa's help they were smuggled home disguised among the</str>",
			"<str>Menaphite dead, and the Giant Scarab in the tunnels was slain.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= contactStageOsmanTalk:
		return []string{
			"I defeated the <col=800000>Giant Scarab</col> and Osman told me Maisa has",
			"agreed to help the citizens of Sophanem return home.", "",
			"I should let the <col=800000>High Priest</col> know the good news.",
		}
	case stage >= contactStageBossDead:
		return []string{
			"I defeated the <col=800000>Giant Scarab</col> in the tunnels.", "",
			"I should speak to <col=800000>Osman</col>.",
		}
	case stage == contactStageCaves || stage == contactStageBoss:
		return []string{
			"Osman has gone into the tunnels beneath Sophanem. He told me to",
			"give him two hours, so I should look for him in the caves.",
		}
	case stage >= contactStageOsman:
		return []string{
			"Osman has agreed to meet Maisa. He told me to meet him outside",
			"the gates to <col=800000>Sophanem</col>.",
		}
	case stage == contactStageMaisa:
		return []string{
			"I found Maisa in the cavern below Sophanem. She will help the",
			"citizens escape if I can convince <col=800000>Osman</col> to meet her.", "",
			"He is in <col=800000>Al Kharid</col>, outside the palace.",
		}
	case stage == contactStageBody:
		return []string{
			"I found Kaleef's body in the tunnels and took a bloody parchment.",
			"It orders him to relieve an agent in Menaphos through tunnels",
			"beneath the Temple of the Lesser Gods.", "",
			"There was a woman, <col=800000>Maisa</col>, just to the west.",
		}
	case stage == contactStageJexTold:
		// Upstream's first of two stage-40 branches wins.
		return []string{
			"I climbed down the trapdoor into the tunnels beneath Sophanem.",
			"I should look for a way through to Menaphos.",
		}
	case stage == contactStageAsked:
		return []string{
			"The High Priest suggested I ask <col=800000>Jex</col> about the Sect of",
			"Scabaras. He is at the <col=800000>Temple of the Lesser Gods</col> in the",
			"north east corner of Sophanem.",
		}
	case stage >= contactStageStarted:
		return []string{
			"The High Priest wants to free the citizens of Sophanem trapped in",
			"Menaphos. I agreed to help, and saw the Menaphites fire on his",
			"delegation when he tried to cross the bridge.", "",
			"I should ask him about ways into the city.",
		}
	}
	return []string{
		"I can start this quest by talking to the <col=800000>High Priest</col> of",
		"Icthlarin in the <col=800000>Great Temple</col> in Sophanem.", "",
		"I must have completed <col=800000>Icthlarin's Little Helper</col> and",
		"<col=800000>Prince Ali Rescue</col>.",
	}
}

// ---- dungeon traps (Traps.Contact.js) ----

type contactTrap struct {
	name                   string
	spike                  bool
	axisX                  bool
	minX, maxX, minY, maxY int
	locs                   [][2]int
}

func contactSpikes(x, y int) contactTrap {
	return contactTrap{name: "spikes", spike: true, axisX: true,
		minX: x, maxX: x + 1, minY: y, maxY: y + 1,
		locs: [][2]int{{x, y}, {x, y + 1}, {x + 1, y}, {x + 1, y + 1}}}
}
func contactSpears(minX, minY int, axisX bool, locs [][2]int) contactTrap {
	return contactTrap{name: "spears", axisX: axisX,
		minX: minX, maxX: minX + 1, minY: minY, maxY: minY + 1, locs: locs}
}

var contactTraps = []contactTrap{
	contactSpikes(2138, 4408), contactSpikes(2148, 4403),
	contactSpikes(2158, 4403), contactSpikes(2169, 4356),
	contactSpears(2120, 4401, false, [][2]int{{2119, 4401}, {2119, 4402}, {2121, 4401}, {2121, 4402}}),
	contactSpears(2128, 4377, false, [][2]int{{2127, 4377}, {2127, 4378}, {2129, 4377}, {2129, 4378}}),
	contactSpears(2152, 4373, true, [][2]int{{2152, 4372}, {2153, 4372}, {2152, 4374}, {2153, 4374}}),
	contactSpears(2155, 4377, true, [][2]int{{2155, 4376}, {2156, 4376}, {2155, 4378}, {2156, 4378}}),
	contactSpears(2165, 4378, false, [][2]int{{2164, 4378}, {2164, 4379}, {2166, 4378}, {2166, 4379}}),
	contactSpears(2169, 4388, false, [][2]int{{2168, 4388}, {2168, 4389}, {2170, 4388}, {2170, 4389}}),
}

func contactTrapAt(x, y, z int) *contactTrap {
	if z != 2 {
		return nil
	}
	for i := range contactTraps {
		t := &contactTraps[i]
		if x >= t.minX && x <= t.maxX && y >= t.minY && y <= t.maxY {
			return t
		}
	}
	return nil
}
func contactTrapOf(spike bool, loc game.Location) *contactTrap {
	if loc.Z != 2 {
		return nil
	}
	for i := range contactTraps {
		t := &contactTraps[i]
		if t.spike != spike {
			continue
		}
		for _, tile := range t.locs {
			if tile[0] == loc.X && tile[1] == loc.Y {
				return t
			}
		}
	}
	return nil
}
func contactTrapDamage(hitpoints int) int { return max(0, hitpoints)/10 + 10 }

func (c *contactQuest) nowCycle() int64 {
	if c.cycle != nil {
		return c.cycle()
	}
	if core := c.api.Core(); core != nil {
		return core.Cycle()
	}
	return 0
}
func (c *contactQuest) crossing(p *game.Player) (string, bool) {
	raw, _ := p.GetAttribute(contactCrossingAttr).(string)
	if raw == "" {
		return "", false
	}
	parts := coaSplitColon(raw)
	if len(parts) != 4 {
		return "", false
	}
	if parts[3] == "1" || c.nowCycle()-c.crossingCycle[p] <= 2 {
		return parts[0], true
	}
	p.SetAttribute(contactCrossingAttr, nil)
	return "", false
}
func contactTrapKey(t *contactTrap) string {
	return t.name + "-" + itoa(t.minX) + "-" + itoa(t.minY)
}
func contactFarSide(t *contactTrap, at, loc game.Location) game.Location {
	p, lo, hi, l := at.Y, t.minY, t.maxY, loc.Y
	if t.axisX {
		p, lo, hi, l = at.X, t.minX, t.maxX, loc.X
	}
	dir := 0
	switch {
	case p < lo:
		dir = 1
	case p > hi:
		dir = -1
	case l != p:
		if l > p {
			dir = 1
		} else {
			dir = -1
		}
	case p-lo <= hi-p:
		dir = -1
	default:
		dir = 1
	}
	along := lo - 1
	if dir > 0 {
		along = hi + 1
	}
	if t.axisX {
		return game.Location{X: along, Y: max(t.minY, min(t.maxY, at.Y)), Z: at.Z}
	}
	return game.Location{X: max(t.minX, min(t.maxX, at.X)), Y: along, Z: at.Z}
}

func (c *contactQuest) trapHit(p *game.Player) {
	if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	damage := contactTrapDamage(p.Skills().CurrentLevel(game.SkillHitpoints))
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}
func (c *contactQuest) releaseTrap(p *game.Player, t *contactTrap) {
	anim, sound := 459, 1394
	if t.spike {
		anim, sound = 1111, 1383
	}
	manager := c.api.GetObjectManager()
	viewers := append([]*game.Player{p}, p.LocalPlayers()...)
	for _, tile := range t.locs {
		loc := game.Location{X: tile[0], Y: tile[1], Z: 2}
		var obj plugins.GameObject
		if manager != nil {
			for _, candidate := range manager.MapObjectsAt(loc) {
				obj = candidate
				break
			}
		}
		if obj == nil {
			continue
		}
		for _, viewer := range viewers {
			if sender := p81SenderOf(viewer); sender != nil {
				sender.SendObjectAnimation(obj.ID(), loc.X, loc.Y, loc.Z,
					obj.Type(), obj.Face(), anim)
			}
		}
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(sound, 255, 0)
	}
}

func (c *contactQuest) passTrap(p *game.Player, t *contactTrap, loc game.Location) {
	if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	if raw, ok := c.crossing(p); ok {
		_ = raw
		parts := coaSplitColon(p.GetAttribute(contactCrossingAttr).(string))
		if len(parts) == 4 {
			target := game.Location{X: atoiSmall(parts[1]), Y: atoiSmall(parts[2]), Z: 2}
			if queue := p.MovementQueue(); queue != nil {
				run := false
				queue.RequestWalk(target, &run)
			}
		}
		return
	}
	skill := game.SkillThieving
	if t.spike {
		skill = game.SkillAgility
	}
	failed := p.Skills().CurrentLevel(skill) < 84 && c.random() < 0.1
	at := p.Location()
	on := contactTrapAt(at.X, at.Y, at.Z) == t
	target := contactFarSide(t, at, loc)
	if failed {
		if t.spike {
			p.SendMessage("You fail to evade the trap!")
		} else {
			p.SendMessage("You fail to disable the trap!")
		}
		p.ForceChat("Ouch!")
		c.releaseTrap(p, t)
		steps := max(coaAbs(target.X-at.X), coaAbs(target.Y-at.Y))
		c.rt.p81Later(p, steps, func() { c.trapHit(p) })
	} else {
		if t.spike {
			p.SendMessage("You successfully evade the trap.")
		} else {
			p.SendMessage("You successfully disable the trap.")
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2387, 255, 0)
		}
	}
	c.crossingCycle[p] = c.nowCycle()
	p.SetAttribute(contactCrossingAttr, contactTrapKey(t)+":"+itoa(target.X)+":"+
		itoa(target.Y)+":"+itoa(boolInt(on)))
	if queue := p.MovementQueue(); queue != nil {
		run := false
		queue.RequestWalk(target, &run)
	}
}

func atoiSmall(s string) int {
	n, sign := 0, 1
	for i := 0; i < len(s); i++ {
		if i == 0 && s[i] == '-' {
			sign = -1
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			break
		}
		n = n*10 + int(s[i]-'0')
	}
	return sign * n
}

func (c *contactQuest) clickTrap(event *plugins.ObjectInteractionEvent) bool {
	p, loc := event.Player, event.Location
	t := contactTrapOf(event.ObjectID == contactSpikeTrapObj, loc)
	if t == nil {
		return false
	}
	option := strings.ToLower(p81OptionOf(event))
	if (t.spike && option != "" && option != "evade") ||
		(!t.spike && option != "" && option != "disable") {
		return false
	}
	event.Handled = true
	pass := func() { c.passTrap(p, t, loc) }
	if _, pending := c.pendingSetOff[p]; pending {
		c.pendingSetOff[p] = append(c.pendingSetOff[p], pass)
	} else if c.setOffCycle[p] == c.nowCycle() && c.clickCycle[p] == c.nowCycle() && c.nowCycle() != 0 {
		c.rt.p81Later(p, 2, pass)
	} else if c.setOffCycle[p] == c.nowCycle() && c.nowCycle() != 0 {
		c.passWaiting[p] = true
		c.rt.p81Later(p, 1, func() {
			delete(c.passWaiting, p)
			pass()
		})
	} else {
		pass()
	}
	return true
}
func (c *contactQuest) noteTrapClick(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	loc := event.Object.Location()
	if loc.Z == 2 && (contactTrapOf(true, loc) != nil || contactTrapOf(false, loc) != nil) {
		c.clickCycle[event.Player] = c.nowCycle()
	}
}
func (c *contactQuest) hitWhenStill(p *game.Player, waits int) {
	if waits > 0 && p.IsRegistered() &&
		(c.passWaiting[p] || (p.MovementQueue() != nil && p.MovementQueue().Size() > 0)) {
		c.rt.p81Later(p, 1, func() { c.hitWhenStill(p, waits-1) })
		return
	}
	c.trapHit(p)
}
func (c *contactQuest) setOffTrap(p *game.Player, t *contactTrap) {
	if _, ok := c.pendingSetOff[p]; !ok {
		c.pendingSetOff[p] = nil
	}
	c.rt.p81Later(p, 1, func() {
		queued := c.pendingSetOff[p]
		delete(c.pendingSetOff, p)
		if len(queued) > 0 {
			c.rt.p81Later(p, 1, func() {
				for _, run := range queued {
					run()
				}
			})
		}
		at := p.Location()
		if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			contactTrapAt(at.X, at.Y, at.Z) != t {
			return
		}
		c.setOffCycle[p] = c.nowCycle()
		p.SendMessage("You accidentally set off a trap!")
		p.ForceChat("Ouch!")
		c.releaseTrap(p, t)
		c.rt.p81Later(p, 1, func() { c.hitWhenStill(p, 30) })
	})
}
func (c *contactQuest) enterTrap(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	at := p.Location()
	t := contactTrapAt(at.X, at.Y, at.Z)
	if t == nil {
		return
	}
	if key, ok := c.crossing(p); ok && key == contactTrapKey(t) {
		parts := coaSplitColon(p.GetAttribute(contactCrossingAttr).(string))
		if len(parts) == 4 {
			parts[3] = "1"
			p.SetAttribute(contactCrossingAttr, strings.Join(parts, ":"))
		}
		return
	}
	c.setOffTrap(p, t)
}
func (c *contactQuest) leaveTrap(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		event.Player.SetAttribute(contactCrossingAttr, nil)
	}
}

func registerContact(rt *runtime, api *plugins.Api) *contactQuest {
	c := &contactQuest{
		rt: rt, api: api, scenes: NewQuestScenes(api, SceneOptions{}),
		answersRight:  map[*game.Player]int{},
		guardAsked:    map[*game.Player]bool{},
		osmanWrong:    map[*game.Player]bool{},
		tracked:       map[*game.Player]map[string]*game.NPC{},
		cameraToken:   map[*game.Player]int{},
		lampSlot:      map[*game.Player]int{},
		lampWishesAt:  map[*game.Player]int{},
		pendingSetOff: map[*game.Player][]func(){},
		setOffCycle:   map[*game.Player]int64{},
		clickCycle:    map[*game.Player]int64{},
		passWaiting:   map[*game.Player]bool{},
		crossingCycle: map[*game.Player]int64{},
		random:        rand.Float64,
	}
	c.quest = rt.registerQuest(api, QuestDef{
		Key: "contact", Name: contactPage, VarpID: contactVarp, HasVarp: true,
		VarbitID: contactVarbit, HasVarbit: true,
		StartedValue: intPtr(contactStageStarted), CompletionValue: intPtr(contactStageComplete),
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 7000, Label: "Thieving"},
		},
		RewardItemID: intPtr(contactLampItem), RewardItemLabel: "Combat lamp",
		OtherRewards: []string{
			"Access to the Sophanem dungeon",
			"Access to Sophanem's bank and shops",
			"Keris dagger",
		},
		BuildJournal: c.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 7000)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(3275, 1)
			}
			c.removeOwnedNpcs(p)
		},
	})
	api.PersistAttribute(contactBitsAttr)
	api.PersistAttribute(contactLampWishesAttr, 0)
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", c.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:choice", c.handleChoice)
	api.OnCustomEvent("ladders:climb", c.handleLadderClaim)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			c.syncVarps(p)
		}
	})
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		c.handleObjectInteraction(event)
	})
	api.OnObjectRoute(c.noteTrapClick)
	api.OnNpcRoute(c.widenMaisaTalkRange)
	api.OnItemAction(c.handleItemAction)
	api.OnGroundItemPickup(c.handleGroundItemPickup)
	api.OnNpcDeath(c.handleNpcDeath)
	api.OnPlayerLogin(c.handleLogin)
	api.OnPlayerLogout(c.handleLogout)
	for _, t := range contactTraps {
		zone := &plugins.Zone{MinX: t.minX, MaxX: t.maxX,
			MinY: t.minY, MaxY: t.maxY, Levels: []int{2}}
		api.OnZoneEnter(zone, c.enterTrap)
		api.OnZoneExit(zone, c.leaveTrap)
	}
	return c
}
