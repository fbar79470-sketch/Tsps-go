package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Ratcatchers (members), ported from
// Ratcatchers.Quest.js (1,468 lines) plus
// ratcatchers/CatNaming.Ratcatchers.js (235 lines). The
// words come from the "Ratcatchers" transcript page (plus
// the post-quest pages of its NPCs); this supplies the
// variant selector, the start hook, the prose-condition
// answers, the rat-counting tasks, the warehouse /
// rat-hole / King Rat / Smokin' Joe interactions, the
// snake-charmer deal, the completion reward and
// Felkrash's cat-naming interface (group 61).
//
// Stages (varbit 1404 "ratcatch_var", varp 607 bits 0-7;
// the wire values are Quest Helper's loadSteps keys, see
// ratcStageVarbitValues): 1 started, 2 Sisters Grime
// task, 3 8 rats caught, 4 Jimmy's task, 5 at the
// mansion, 6 mansion cleared, 7 returned to Jimmy, 8
// Jack's task, 9 holes poisoned, 10 Pox poisoned, 11 cat
// antipoison, 12 sent to kill the King Rat, 13 King Rat
// killed, 14 sent to Smokin' Joe, 15 Joe's task, 16 rats
// smoked out, 17 sent to The Face, 18 Felkrash's task,
// 19 story heard, 20 music scroll + snake charm, 21 rats
// charmed, 22 complete. Rewards: 2 QP, 4,500 Thieving
// XP, rat pole, wily-cat training, Rat Pits access.
//
// Gaps (upstream's, kept): no observable "cat catches
// vermin" event, so the 8-sewer-rat and 6-mansion-rat
// tasks count player kills of rats inside the task zone;
// the King Rat fight is scripted through the challenge
// dialogue; the Port Sarim tune is Play on the snake
// charm in Port Sarim; the Sisters' sniff and the
// mansion are not instanced; lighting a pot of weeds
// uses a short functional message.
// Go seams, fail-closed: the pets system is unported, so
// "pets:wily-cat-status" / "pets:train-wily-cat" /
// "pets:naming-candidate" are emitted as map payloads and
// unanswered reads fall back to the held/follower cat
// checks below (training itself does not happen until a
// pets answerer exists). Cat naming keeps the interface,
// arrows, saved name and the Felkrash continuation, but
// not upstream's mount/owner/range revalidation.

const (
	ratcPage      = "Ratcatchers"
	ratcStartHook = "quest:ratcatchers:start"

	ratcVarp              = 607
	ratcVarbitStage       = 1404
	ratcVarbitCatDrill    = 1410
	ratcGertrudeNPC       = 7284
	ratcGertrude2NPC      = 7723
	ratcGrimesquitNPC     = 4586
	ratcPhingspetNPC      = 4587
	ratcJackNPC           = 4588
	ratcJimmyNPC          = 4589
	ratcFaceNPC           = 4590
	ratcFelkrashNPC       = 4591
	ratcJoeNPC            = 4592
	ratcKingRatNPC        = 4595
	ratcAliNPC            = 3542
	ratcBadirNPC          = 11883
	ratcPoxNPC            = 4574
	ratcPox2NPC           = 4575
	ratcApothecaryNPC     = 5036
	ratcCatNPC            = 1619
	ratcMansionRatNWNPC   = 6224
	ratcMansionRatSE2NPC  = 6225
	ratcMansionRatSE1NPC  = 6226
	ratcStageStarted      = 1
	ratcStageSistersTask  = 2
	ratcStageRatsCaught   = 3
	ratcStageJimmyTask    = 4
	ratcStageAtManor      = 5
	ratcStageManorCleared = 6
	ratcStageJimmyTold    = 7
	ratcStageJackTask     = 8
	ratcStageHoles        = 9
	ratcStagePox          = 10
	ratcStageAntipoison   = 11
	ratcStageJackTold     = 12
	ratcStageKingRat      = 13
	ratcStageJackTold2    = 14
	ratcStageJoeTask      = 15
	ratcStageSmoked       = 16
	ratcStageJoeTold      = 17
	ratcStageFelkrashTask = 18
	ratcStageStory        = 19
	ratcStageCharm        = 20
	ratcStageCharmed      = 21
	ratcStageComplete     = 22

	ratcCheeseItem         = 1985
	ratcRatPoisonItem      = 24
	ratcRatPoison2Item     = 16603
	ratcPoisonedCheeseItem = 6768
	ratcVialItem           = 229
	ratcKwuarmItem         = 263
	ratcRedSpidersEggsItem = 223
	ratcMarrentillItem     = 251
	ratcUnicornDustItem    = 235
	ratcBucketOfMilkItem   = 1927
	ratcCatAntipoisonItem  = 6766
	ratcMusicScrollItem    = 6769
	ratcSnakeCharmItem     = 4605
	ratcDirectionsItem     = 6770
	ratcPotOfWeedsItem     = 6771
	ratcSmoulderingPotItem = 6772
	ratcRatPoleItem        = 6773
	ratcTinderboxItem      = 590
	ratcCoinsItem          = 995

	ratcKingRatHoleObj   = 10320
	ratcManholeObj       = 10321
	ratcTrellisObj       = 10323
	ratcKeldagrimHole    = 10350
	ratcMoneyPotObj      = 6230
	ratcRatsToCatch      = 8
	ratcManorRatsToCatch = 6

	ratcRatsAttr       = "quest.ratcatchers.rats"
	ratcManorAttr      = "quest.ratcatchers.manor"
	ratcManorUpperAttr = "ratcatchers:upper-floor-rat-flags"
	ratcHolesAttr      = "quest.ratcatchers.holes"
	ratcSmokeAttr      = "quest.ratcatchers.smoke"
	ratcCatNameAttr    = "ratcatchers:cat-name"
)

// ratcStageVarbitValues maps durable stages onto the
// cache "ratcatch_var" wire values (Quest Helper's
// loadSteps keys; 127 is the cache DB completion
// threshold). Stage 2 reads 15 once 8 rats are caught.
var ratcStageVarbitValues = map[int]int{
	ratcStageStarted: 5, ratcStageSistersTask: 10,
	ratcStageRatsCaught: 20, ratcStageJimmyTask: 25,
	ratcStageAtManor: 30, ratcStageManorCleared: 35,
	ratcStageJimmyTold: 40, ratcStageJackTask: 50,
	ratcStageHoles: 55, ratcStagePox: 60,
	ratcStageAntipoison: 70, ratcStageJackTold: 80,
	ratcStageKingRat: 85, ratcStageJackTold2: 90,
	ratcStageJoeTask: 95, ratcStageSmoked: 100,
	ratcStageJoeTold: 105, ratcStageFelkrashTask: 110,
	ratcStageStory: 115, ratcStageCharm: 120,
	ratcStageCharmed: 125, ratcStageComplete: 127,
}

var (
	ratcGertrudeNPCs = map[int]bool{ratcGertrudeNPC: true, ratcGertrude2NPC: true}
	ratcSisterNPCs   = map[int]bool{ratcGrimesquitNPC: true, ratcPhingspetNPC: true}
	ratcAliNPCs      = map[int]bool{ratcAliNPC: true, ratcBadirNPC: true}
	ratcPoxNPCs      = map[int]bool{ratcPoxNPC: true, ratcPox2NPC: true}
	ratcQuestNPCs    = map[int]bool{
		ratcGertrudeNPC: true, ratcGertrude2NPC: true,
		ratcGrimesquitNPC: true, ratcPhingspetNPC: true,
		ratcJimmyNPC: true, ratcJackNPC: true,
		ratcApothecaryNPC: true, ratcJoeNPC: true,
		ratcFaceNPC: true, ratcFelkrashNPC: true,
		ratcAliNPC: true, ratcBadirNPC: true,
		ratcPoxNPC: true, ratcPox2NPC: true, ratcKingRatNPC: true,
	}
	ratcRatPoisonItems = map[int]bool{ratcRatPoisonItem: true, ratcRatPoison2Item: true}
	ratcWeedsItems     = map[int]bool{6055: true, 6056: true, 13822: true}
	ratcPotItems       = map[int]bool{1931: true, 1932: true}
	ratcBeerItems      = map[int]bool{1917: true, 1918: true}
	ratcCatMedalItems  = map[int]bool{1575: true, 1576: true}
	ratcCatspeakItems  = map[int]bool{4677: true, 6544: true, 17002: true, 17040: true}
	ratcCharosItems    = map[int]bool{4202: true, 17581: true, 6465: true, 17756: true}
	ratcCatItems       = map[int]bool{
		1561: true, 1562: true, 1563: true, 1564: true,
		1565: true, 1566: true, 1567: true, 1568: true,
		1569: true, 1570: true, 1571: true, 1572: true,
		7582: true, 7581: true,
	}
	ratcOvergrownCatItems = map[int]bool{
		1567: true, 1568: true, 1569: true, 1570: true,
		1571: true, 1572: true, 7581: true,
	}
	ratcGrownCatNames = map[string]bool{
		"Cat": true, "Hellcat": true,
		"Overgrown cat": true, "Overgrown hellcat": true,
	}
	ratcOvergrownCatNames = map[string]bool{
		"Overgrown cat": true, "Overgrown hellcat": true,
	}
	ratcCatSpeakerNames = map[string]bool{
		"Cat": true, "Hellcat": true, "Overgrown cat": true,
		"Overgrown hellcat": true, "Kitten": true,
		"Hell-kitten": true, "Wily cat": true,
		"Wily hellcat": true, "Lazy cat": true,
		"Lazy hellcat": true,
	}
	// Warehouse rat holes upstairs: object id -> bit.
	ratcWarehouseHoleBits = map[int]int{
		10346: 1 << 0, 10347: 1 << 1, 10348: 1 << 2, 10349: 1 << 3,
	}
	ratcHoleVarbits   = []int{1406, 1407, 1408, 1409}
	ratcCaughtVarbits = []int{1424, 1425, 1426}
	// Upstairs party rats: npc id -> caught-flag bit.
	ratcManorUpperRatFlags = map[int]int{
		ratcMansionRatNWNPC:  1 << 0,
		ratcMansionRatSE2NPC: 1 << 1,
		ratcMansionRatSE1NPC: 1 << 2,
	}
	ratcSewersZone      = ratcZone{3150, 3350, 9800, 9950}
	ratcMansionZone     = ratcZone{2800, 2940, 5040, 5130}
	ratcArdougneZone    = ratcZone{2420, 2730, 3200, 3500}
	ratcPortSarimZone   = ratcZone{2995, 3050, 3190, 3245}
	ratcMansionArrival  = game.Location{X: 2848, Y: 5108, Z: 0}
	ratcArdougneArrival = game.Location{X: 2562, Y: 3321, Z: 0}
)

type ratcZone struct{ minX, maxX, minY, maxY int }

func (z ratcZone) contains(loc game.Location) bool {
	return loc.X >= z.minX && loc.X <= z.maxX &&
		loc.Y >= z.minY && loc.Y <= z.maxY
}

type ratcatchersQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// Cat-naming interface state per player.
	naming map[*game.Player]*ratcNamingState
}

func (r *ratcatchersQuest) stage(p *game.Player) int { return r.quest.GetStage(p) }

func (r *ratcatchersQuest) setStage(p *game.Player, value int) {
	switch value {
	case ratcStageStarted, 0:
		p.SetAttribute(ratcRatsAttr, 0)
		p.SetAttribute(ratcManorAttr, 0)
		p.SetAttribute(ratcManorUpperAttr, 0)
		p.SetAttribute(ratcHolesAttr, 0)
		p.SetAttribute(ratcSmokeAttr, 0)
	case ratcStageSistersTask:
		p.SetAttribute(ratcRatsAttr, 0)
	case ratcStageAtManor:
		p.SetAttribute(ratcManorAttr, 0)
		p.SetAttribute(ratcManorUpperAttr, 0)
	case ratcStageJackTask:
		p.SetAttribute(ratcHolesAttr, 0)
	case ratcStageJoeTask:
		p.SetAttribute(ratcSmokeAttr, 0)
	}
	r.quest.SetStage(p, value)
}

func (r *ratcatchersQuest) ratsCaught(p *game.Player) int {
	return p81Attr(p, ratcRatsAttr)
}

func (r *ratcatchersQuest) stageVarbitValue(stage int, p *game.Player) int {
	if stage == ratcStageSistersTask && p != nil &&
		r.ratsCaught(p) >= ratcRatsToCatch {
		return 15
	}
	return ratcStageVarbitValues[stage]
}

func (r *ratcatchersQuest) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(r.rt, p, key)
}

func ratcHeldAny(p *game.Player, items map[int]bool) bool {
	for id := range items {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

// ratcOwned is carried, worn or banked (core Bank.owns
// upstream; p83Owned covers inventory + bank, equipment
// is checked here).
func ratcOwned(p *game.Player, itemID int) bool {
	if p83Owned(p, itemID) {
		return true
	}
	if p != nil && p.Equipment() != nil {
		for _, item := range p.Equipment().Items() {
			if item.ID() == itemID {
				return true
			}
		}
	}
	return false
}

func (r *ratcatchersQuest) ownsCharmerTools(p *game.Player) bool {
	return ratcOwned(p, ratcSnakeCharmItem) &&
		ratcOwned(p, ratcMusicScrollItem)
}

func ratcSendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func (r *ratcatchersQuest) syncHelperProgress(p *game.Player) {
	if p == nil {
		return
	}
	holes := p81Attr(p, ratcHolesAttr)
	for index, bit := range []int{1, 2, 4, 8} {
		ratcSendVarbit(p, ratcHoleVarbits[index], boolInt(holes&bit != 0))
	}
	ratcSendVarbit(p, ratcVarbitCatDrill,
		boolInt(p81Attr(p, ratcSmokeAttr)&1 != 0))
	flags := p81Attr(p, ratcManorUpperAttr)
	for index, varbit := range ratcCaughtVarbits {
		ratcSendVarbit(p, varbit, boolInt(flags&(1<<index) != 0))
	}
}

func (r *ratcatchersQuest) grantRatPole(p *game.Player) bool {
	if p81Has(p, ratcRatPoleItem, 1) {
		return true
	}
	if p81FreeSlots(p) < 1 {
		if p.Inventory() != nil {
			p.Inventory().Full()
		}
		return false
	}
	p81Give(p, ratcRatPoleItem, 1)
	return p81Has(p, ratcRatPoleItem, 1)
}

func ratcWearing(p *game.Player, slot int, items map[int]bool) bool {
	return p != nil && p.Equipment() != nil &&
		items[p.Equipment().ItemAt(slot).ID()]
}

func (r *ratcatchersQuest) wearingCatspeak(p *game.Player) bool {
	return ratcWearing(p, game.AmuletSlot, ratcCatspeakItems)
}

func (r *ratcatchersQuest) wearingCharos(p *game.Player) bool {
	return ratcWearing(p, game.RingSlot, ratcCharosItems)
}

// followerCats lists the player's owned cat NPCs.
func (r *ratcatchersQuest) followerCats(p *game.Player) []*game.NPC {
	if r.rt.npcsFunc == nil || p == nil {
		return nil
	}
	var out []*game.NPC
	for _, npc := range r.rt.npcsFunc() {
		if npc == nil || !npc.IsRegistered() || npc.Owner() != p {
			continue
		}
		if ratcCatSpeakerNames[r.rt.npcDefinitionName(npc.ID, p)] {
			out = append(out, npc)
		}
	}
	return out
}

func (r *ratcatchersQuest) followerCatNames(p *game.Player) map[string]bool {
	names := map[string]bool{}
	for _, npc := range r.followerCats(p) {
		names[r.rt.npcDefinitionName(npc.ID, p)] = true
	}
	return names
}

func (r *ratcatchersQuest) hasGrownCat(p *game.Player) bool {
	if ratcHeldAny(p, ratcCatItems) {
		return true
	}
	for name := range r.followerCatNames(p) {
		if ratcGrownCatNames[name] {
			return true
		}
	}
	return false
}

func (r *ratcatchersQuest) hasOvergrownCat(p *game.Player) bool {
	if ratcHeldAny(p, ratcOvergrownCatItems) {
		return true
	}
	for name := range r.followerCatNames(p) {
		if ratcOvergrownCatNames[name] {
			return true
		}
	}
	return false
}

func (r *ratcatchersQuest) catNpcID(p *game.Player) int {
	for _, npc := range r.followerCats(p) {
		if ratcGrownCatNames[r.rt.npcDefinitionName(npc.ID, p)] {
			return npc.ID
		}
	}
	return ratcCatNPC
}

// wilyCatStatus asks the pets system; unanswered (no Go
// pets answerer yet) it falls back to the local
// overgrown check and no wily cat.
func (r *ratcatchersQuest) wilyCatStatus(p *game.Player) (overgrown, wily bool) {
	request := map[string]any{"player": p, "overgrown": false, "wily": false}
	r.api.EmitCustomEvent("pets:wily-cat-status", request)
	overgrown, _ = request["overgrown"].(bool)
	wily, _ = request["wily"].(bool)
	if !overgrown && !wily {
		overgrown = r.hasOvergrownCat(p)
	}
	return overgrown, wily
}

func (r *ratcatchersQuest) trainWilyCat(p *game.Player) {
	r.api.EmitCustomEvent("pets:train-wily-cat",
		map[string]any{"player": p, "trained": false})
}

func ratcHasPoisonIngredients(p *game.Player) bool {
	return p81Has(p, ratcVialItem, 1) &&
		p81Has(p, ratcKwuarmItem, 1) &&
		p81Has(p, ratcRedSpidersEggsItem, 1)
}

func ratcHasApothecaryIngredients(p *game.Player) bool {
	return p81Has(p, ratcBucketOfMilkItem, 1) &&
		p81Has(p, ratcUnicornDustItem, 1) &&
		p81Has(p, ratcMarrentillItem, 1)
}

func (r *ratcatchersQuest) allHolesPoisoned(p *game.Player) bool {
	return p81Attr(p, ratcHolesAttr)&0xf == 0xf
}

func (r *ratcatchersQuest) play(p *game.Player, npcID int, page, variant string) bool {
	return r.rt.startTranscript(p, npcID, page, variant, nil)
}

// --- variant selection ---

func (r *ratcatchersQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := r.stage(p)
	page := func(pageName, variant string) *plugins.NpcDialogueVariantChoice {
		return plugins.DialogueVariantOnPage(pageName, variant)
	}
	questPage := func(variant string) *plugins.NpcDialogueVariantChoice {
		return page(ratcPage, variant)
	}
	if stage >= ratcStageComplete {
		switch {
		case ratcSisterNPCs[npcID] && !p81Has(p, ratcRatPoleItem, 1):
			name := "Grimesquit"
			if npcID == ratcPhingspetNPC {
				name = "Phingspet"
			}
			return page(name, "standard-dialogue-after-the-quest-without-a-rat-pole")
		case npcID == ratcGrimesquitNPC:
			return page("Grimesquit", "standard-dialogue-after-the-completion-of-ratcatchers")
		case npcID == ratcPhingspetNPC:
			return page("Phingspet", "standard-dialogue-after-the-completion-of-ratcatchers")
		case npcID == ratcJimmyNPC:
			return page("Jimmy Dazzler", "standard-dialogue-after-completing-ratcatchers")
		case npcID == ratcJackNPC:
			return page("Hooknosed Jack", "standard-dialogue-after-completing-ratcatchers")
		case npcID == ratcJoeNPC:
			return page("Smokin' Joe", "standard-dialogue-after-completing-ratcatchers")
		case npcID == ratcFaceNPC:
			return page("The Face", "standard-dialogue-after-ratcatchers")
		case npcID == ratcFelkrashNPC:
			return page("Felkrash", "standard-dialogue-after-ratcatchers")
		case ratcPoxNPCs[npcID]:
			if r.wearingCatspeak(p) {
				return page("Pox", "standard-dialogue-after-finishing-ratcatchers-with-a-catspeak-amulet")
			}
			return page("Pox", "standard-dialogue-after-finishing-ratcatchers-without-a-catspeak-amulet")
		}
		return nil
	}
	switch {
	case ratcSisterNPCs[npcID]:
		switch {
		case stage < ratcStageStarted:
			return nil
		case stage == ratcStageStarted:
			return questPage("grimesquit-phingspet-after-speaking-with-gertrude")
		case stage == ratcStageSistersTask:
			if !r.hasGrownCat(p) {
				return questPage("grimesquit-phingspet-talking-to-the-sisters-without-your-cat-with-you")
			}
			if r.ratsCaught(p) >= ratcRatsToCatch {
				return questPage("grimesquit-phingspet-talking-to-the-sisters-after-completing-their-task")
			}
			return questPage("grimesquit-phingspet-before-catching-8-rats")
		default:
			return questPage("grimesquit-phingspet-talking-to-the-sisters-again")
		}
	case npcID == ratcJimmyNPC:
		switch {
		case stage < ratcStageRatsCaught:
			return nil
		case stage == ratcStageRatsCaught:
			return questPage("jimmy-dazzler-s-task-after-helping-grimesquit-and-phingspet")
		case stage <= ratcStageAtManor:
			return questPage("jimmy-dazzler-s-task-before-following-the-map")
		case stage == ratcStageManorCleared:
			return questPage("jimmy-dazzler-s-task-returning-to-jimmy")
		}
		return nil
	case npcID == ratcJackNPC:
		switch {
		case stage < ratcStageJimmyTold:
			return nil
		case stage == ratcStageJimmyTold:
			return questPage("hooknosed-jack-receiving-jack-s-task")
		case stage == ratcStageJackTask:
			return questPage("hooknosed-jack-before-poisoning-the-rat-holes")
		case stage == ratcStageHoles:
			return questPage("hooknosed-jack-after-poisoning-the-rat-holes")
		case stage == ratcStagePox || stage == ratcStageAntipoison:
			return questPage("hooknosed-jack-returning-to-jack")
		case stage == ratcStageJackTold:
			return questPage("hooknosed-jack-talking-to-jack-before-killing-the-king-rat")
		default:
			return questPage("hooknosed-jack-returning-to-jack-2")
		}
	case npcID == ratcApothecaryNPC:
		switch {
		case stage < ratcStagePox:
			return nil
		case stage == ratcStagePox:
			return questPage("hooknosed-jack-to-the-apothecary")
		case stage == ratcStageAntipoison:
			if p81Has(p, ratcCatAntipoisonItem, 1) {
				return questPage("hooknosed-jack-to-the-apothecary-talking-to-the-apothecary-after-he-has-given-the-player-cat-antipoison")
			}
			if ratcHasApothecaryIngredients(p) {
				return questPage("hooknosed-jack-to-the-apothecary")
			}
			return questPage("hooknosed-jack-to-the-apothecary-talking-to-the-apothecary-again-without-all-the-ingredients")
		}
		return nil
	case ratcPoxNPCs[npcID]:
		if stage == ratcStagePox || stage == ratcStageAntipoison {
			return page("Pox", "standard-dialogue-during-ratcatchers-while-pox-is-poisoned")
		}
		return nil
	case npcID == ratcJoeNPC:
		switch {
		case stage < ratcStageJackTold2:
			return nil
		case stage == ratcStageJackTold2:
			return questPage("smokin-joe-meeting-joe")
		case stage == ratcStageJoeTask:
			return questPage("smokin-joe-talking-to-joe-again-before-smoking-out-the-rats")
		case stage == ratcStageSmoked:
			return questPage("smokin-joe-returning-to-smokin-joe")
		}
		return nil
	case npcID == ratcFaceNPC:
		switch {
		case stage < ratcStageJoeTold:
			return nil
		case stage == ratcStageJoeTold:
			return questPage("port-sarim-the-face")
		case stage == ratcStageFelkrashTask:
			return questPage("port-sarim-returning-to-the-face-for-ideas")
		case stage < ratcStageCharmed:
			return questPage("port-sarim-returning-to-the-face-for-ideas-after-hearing-the-story")
		default:
			return questPage("back-to-port-sarim-talking-to-the-face-after-charming-the-rats")
		}
	case npcID == ratcFelkrashNPC:
		switch {
		case stage < ratcStageJoeTold:
			return nil
		case stage == ratcStageJoeTold:
			return questPage("port-sarim-meeting-felkrash")
		case stage == ratcStageFelkrashTask:
			return questPage("port-sarim-meeting-felkrash-speaking-with-felkrash-again-before-ridding-the-port-of-rats")
		case stage < ratcStageCharmed:
			return questPage("port-sarim-returning-to-the-face-for-ideas-speaking-to-felkrash-after-hearing-the-face-s-story")
		default:
			return questPage("back-to-port-sarim-returning-to-felkrash")
		}
	case ratcAliNPCs[npcID]:
		switch stage {
		case ratcStageStory:
			if r.ownsCharmerTools(p) {
				return questPage("learning-to-charm-animals-talking-to-the-snake-charmer-again")
			}
			return questPage("learning-to-charm-animals-using-a-coin-on-the-snake-charmer-s-money-pot")
		case ratcStageCharm:
			if r.ownsCharmerTools(p) {
				return questPage("learning-to-charm-animals-talking-to-the-snake-charmer-again")
			}
			return questPage("learning-to-charm-animals-reclaiming-the-snake-charm-if-lost")
		}
		return nil
	case npcID == ratcKingRatNPC:
		return questPage("hooknosed-jack-fighting-the-king-rat-using-the-cat-on-the-hole-in-wall")
	}
	return nil
}

// --- condition answers ---

func (r *ratcatchersQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	// Cat-naming eligibility (Felkrash's page) first.
	if answer := r.namingCondition(event); answer != nil {
		return answer
	}
	p := event.Player
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if name == "" {
		name = r.rt.npcDefinitionName(event.NpcID, p)
	}
	if !ratcQuestNPCs[event.NpcID] && !ratcCatSpeakerNames[name] {
		return nil
	}
	stage := r.stage(p)
	switch event.StepID {
	case "li-06O":
		return p81Answer(ratcHeldAny(p, ratcCatMedalItems))
	case "ISEuKW", "_XnXUZ", "rRPak0", "BhFO88":
		return p81Answer(r.wearingCatspeak(p))
	case "22paRj", "4BWQj8", "N9Bofo", "YmvVQG":
		return p81Answer(!r.wearingCatspeak(p))
	case "69pSR8":
		return p81Answer(r.ratsCaught(p) > 0)
	case "pLdpkw":
		return p81Answer(r.ratsCaught(p) == 0)
	case "zR3O1D", "BYgsaP":
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case "l4gLK1":
		return p81Answer(!p81Has(p, ratcDirectionsItem, 1))
	case "AFPtqQ":
		return p81Answer(p81Has(p, ratcDirectionsItem, 1))
	case "bo7ayW":
		return p81Answer(ratcArdougneZone.contains(p.Location()))
	case "yDwv53":
		return p81Answer(!ratcArdougneZone.contains(p.Location()))
	case "5NkB3q":
		return p81Answer(!r.hasGrownCat(p))
	case "vF77Xl":
		return p81Answer(stage < ratcStageManorCleared)
	case "FNXjCb":
		return p81Answer(stage >= ratcStageJimmyTold)
	case "vQqpQQ":
		return p81Answer(ratcHeldAny(p, ratcRatPoisonItems))
	case "D8_-jY":
		return p81Answer(!ratcHeldAny(p, ratcRatPoisonItems))
	case "5oihvY":
		return p81Answer(ratcHasPoisonIngredients(p))
	case "wtHzOM":
		return p81Answer(!ratcHasPoisonIngredients(p))
	case "PU8SsX", "35pa5j":
		return p81Answer(ratcHasApothecaryIngredients(p))
	case "8I4xiD", "f-gOyn":
		return p81Answer(p81Has(p, ratcCatAntipoisonItem, 1))
	case "BjUxQ6", "zOKZ9O":
		return p81Answer(!p81Has(p, ratcCatAntipoisonItem, 1))
	case "jxmWwl":
		return p81Answer(!ratcHasApothecaryIngredients(p))
	case "urtVm-":
		return p81Answer(ratcHeldAny(p, ratcBeerItems))
	case "t5vHT4":
		return p81Answer(!ratcHeldAny(p, ratcBeerItems))
	case "IiDjIT":
		return p81Answer(r.wearingCharos(p))
	case "bdEDyk":
		return p81Answer(!r.wearingCharos(p))
	case "ycyeAF", "hsahNP":
		return p81Answer(p81Has(p, ratcSnakeCharmItem, 1))
	case "SpbdeZ":
		return p81Answer(!ratcOwned(p, ratcSnakeCharmItem))
	case "NqCxPD":
		return p81Answer(!ratcOwned(p, ratcMusicScrollItem))
	case "nqrJQU":
		return p81Answer(!ratcOwned(p, ratcSnakeCharmItem) &&
			!ratcOwned(p, ratcMusicScrollItem))
	case "zwP5KS":
		overgrown, wily := r.wilyCatStatus(p)
		return p81Answer(overgrown && !wily)
	case "y2nrAo":
		_, wily := r.wilyCatStatus(p)
		return p81Answer(wily)
	case "MaGFY6":
		overgrown, wily := r.wilyCatStatus(p)
		return p81Answer(!overgrown && !wily)
	case "xdcQte":
		return p81Answer(!r.hasOvergrownCat(p))
	case "FUEPJO":
		return p81Answer(r.hasOvergrownCat(p))
	}
	// Apothecary partial-ingredient branches.
	milk := p81Has(p, ratcBucketOfMilkItem, 1)
	dust := p81Has(p, ratcUnicornDustItem, 1)
	herb := p81Has(p, ratcMarrentillItem, 1)
	switch event.StepID {
	case "YxIHPp":
		return p81Answer(!milk && !dust && !herb)
	case "JsJWNW":
		return p81Answer(milk && !dust && !herb)
	case "Oes1zP":
		return p81Answer(!milk && dust && !herb)
	case "P-9UZj":
		return p81Answer(!milk && !dust && herb)
	case "7MacdK":
		return p81Answer(milk && herb && !dust)
	case "qHPXZ9":
		return p81Answer(milk && dust && !herb)
	case "6XvDHd":
		return p81Answer(dust && herb && !milk)
	}
	return nil
}

// --- dialogue hooks, actions, choices, lines ---

func (r *ratcatchersQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		!ratcGertrudeNPCs[event.NPCID] || event.Hook != ratcStartHook {
		return
	}
	if r.stage(event.Player) == 0 {
		r.setStage(event.Player, ratcStageStarted)
	}
}

// Gertrude only offers the quest once Gertrude's Cat,
// Icthlarin's Little Helper and Giant Dwarf (started)
// are done, and not during A Tail of Two Cats stages
// 3-4; otherwise her own dialogue wins.
func (r *ratcatchersQuest) talkToGertrude(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !ratcGertrudeNPCs[event.NpcID] {
		return false
	}
	p := event.Player
	if r.stage(p) != 0 {
		return false
	}
	if !r.questComplete(p, "gertrudes_cat") ||
		!r.questComplete(p, "ictlharins_little_helper") {
		return false
	}
	if giant := r.rt.questByKey("giant_dwarf"); giant == nil ||
		!giant.IsStarted(p) {
		return false
	}
	if tail := k132aQuestStage(r.rt, p, "a_tail_of_two_cats"); tail == 3 || tail == 4 {
		return false
	}
	r.play(p, event.NpcID, ratcPage, "talking-to-gertrude")
	return true
}

func (r *ratcatchersQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Cat naming opens on its two action steps.
	if r.namingAction(event) {
		return
	}
	switch event.StepID {
	case "y8ZblR": // the Sisters sniff the cat
		if r.stage(p) == ratcStageStarted {
			r.setStage(p, ratcStageSistersTask)
		}
	case "VYB0Uo": // rat pole hand-out
		if r.stage(p) < ratcStageRatsCaught {
			if !r.grantRatPole(p) {
				return
			}
			r.setStage(p, ratcStageRatsCaught)
		}
	case "9yRU1Y": // Jimmy's directions
		if r.stage(p) == ratcStageRatsCaught {
			p81Grant(p, ratcDirectionsItem)
			r.setStage(p, ratcStageJimmyTask)
		}
	case "3XEhOl": // follow the directions to the mansion
		if r.stage(p) <= ratcStageAtManor {
			r.setStage(p, ratcStageAtManor)
			p81Move(p, ratcMansionArrival)
		}
	case "LtbH8O": // read the directions back to Ardougne
		p81Move(p, ratcArdougneArrival)
	case "YtwZ2O": // Jack mixes rat poison
		if ratcHasPoisonIngredients(p) {
			p81Delete(p, ratcVialItem, 1)
			p81Delete(p, ratcKwuarmItem, 1)
			p81Delete(p, ratcRedSpidersEggsItem, 1)
			p81Give(p, ratcRatPoisonItem, 1)
		}
	case "MJKZu1": // the Apothecary mixes cat antipoison
		if ratcHasApothecaryIngredients(p) {
			p81Delete(p, ratcBucketOfMilkItem, 1)
			p81Delete(p, ratcUnicornDustItem, 1)
			p81Delete(p, ratcMarrentillItem, 1)
			p81Give(p, ratcCatAntipoisonItem, 1)
			r.setStage(p, ratcStageAntipoison)
		}
	case "RCYv7q": // hand the antipoison to Jack
		if r.stage(p) == ratcStageAntipoison &&
			p81Has(p, ratcCatAntipoisonItem, 1) {
			p81Delete(p, ratcCatAntipoisonItem, 1)
			r.setStage(p, ratcStageJackTold)
		}
	case "3-zmem":
		// The wily-cat line completes the quest (the
		// transcript's congratulations step sits behind an
		// end marker and is unreachable in replay).
		if r.stage(p) == ratcStageCharmed && r.hasOvergrownCat(p) &&
			!r.quest.IsComplete(p) {
			r.quest.Complete(p, CompleteOptions{})
			r.trainWilyCat(p)
		}
	case "_ltgrJ": // Felkrash's post-quest training
		if r.quest.IsComplete(p) {
			r.trainWilyCat(p)
		}
	case "LHwBkP":
		if r.stage(p) >= ratcStageCharmed && r.hasOvergrownCat(p) {
			event.Handled = true
			event.End = true
			if !r.quest.IsComplete(p) {
				r.quest.Complete(p, CompleteOptions{})
			}
		}
	}
}

func (r *ratcatchersQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == ratcKingRatNPC && r.stage(p) == ratcStageJackTold {
		if event.Option == "Be careful in there, cat!" ||
			event.Option == "Go get that nasty rat, don't back down!" {
			r.setStage(p, ratcStageKingRat)
		}
		return
	}
	if event.NPCID == ratcFaceNPC &&
		event.Option == "I just don't think Felkrash was that impressive." &&
		r.stage(p) == ratcStageFelkrashTask {
		r.setStage(p, ratcStageStory)
	}
}

func (r *ratcatchersQuest) grantSnakeCharmerTools(p *game.Player) {
	cost := 100
	if r.wearingCharos(p) {
		cost = 50
	}
	if p81Count(p, ratcCoinsItem) < cost {
		p.SendMessage("You need " + strconv.Itoa(cost) +
			" coins to pay the snake charmer.")
		return
	}
	var wanted []int
	for _, id := range []int{ratcSnakeCharmItem, ratcMusicScrollItem} {
		if !ratcOwned(p, id) {
			wanted = append(wanted, id)
		}
	}
	if len(wanted) == 0 {
		r.setStage(p, ratcStageCharm)
		return
	}
	freed := 0
	if p81Count(p, ratcCoinsItem) == cost {
		freed = 1
	}
	if p81FreeSlots(p)+freed < len(wanted) {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Delete(p, ratcCoinsItem, cost)
	for _, id := range wanted {
		p81Give(p, id, 1)
	}
	r.setStage(p, ratcStageCharm)
}

func (r *ratcatchersQuest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	r.namingLine(event)
	p, stage, text := event.Player, r.stage(event.Player), event.Text
	switch {
	case stage >= ratcStageComplete && ratcSisterNPCs[event.NPCID] &&
		text == "Here you go." && !p81Has(p, ratcRatPoleItem, 1):
		r.grantRatPole(p)
	case event.NPCID == ratcJimmyNPC &&
		(stage == ratcStageJimmyTask || stage == ratcStageAtManor) &&
		strings.Contains(text, "Here you go, don't lose this one."):
		p81Grant(p, ratcDirectionsItem)
	case event.NPCID == ratcJimmyNPC && stage == ratcStageManorCleared &&
		strings.Contains(text, "tell him to look out for you"):
		r.setStage(p, ratcStageJimmyTold)
	case event.NPCID == ratcJackNPC && stage == ratcStageJimmyTold &&
		strings.Contains(text, "no slacking"):
		r.setStage(p, ratcStageJackTask)
	case event.NPCID == ratcJackNPC && stage == ratcStageHoles &&
		strings.Contains(text, "Go quickly."):
		r.setStage(p, ratcStagePox)
	case event.NPCID == ratcJackNPC && stage == ratcStageKingRat &&
		strings.Contains(text, "seek out Smokin' Joe"):
		r.setStage(p, ratcStageJackTold2)
	case event.NPCID == ratcJoeNPC && stage == ratcStageJackTold2 &&
		strings.Contains(text, "Great. I'll get to it."):
		r.setStage(p, ratcStageJoeTask)
	case event.NPCID == ratcJoeNPC && stage == ratcStageSmoked &&
		strings.Contains(text, "you've earned it"):
		r.setStage(p, ratcStageJoeTold)
	case event.NPCID == ratcFelkrashNPC && stage == ratcStageJoeTold &&
		strings.Contains(text, "It was worth a shot"):
		r.setStage(p, ratcStageFelkrashTask)
	case ratcAliNPCs[event.NPCID] && stage == ratcStageStory &&
		strings.Contains(text, "Here, take these."):
		r.grantSnakeCharmerTools(p)
	case ratcAliNPCs[event.NPCID] && stage == ratcStageStory &&
		strings.HasPrefix(text, "Well, play the music that's on the sheet") &&
		r.ownsCharmerTools(p):
		// Already owning both tools skips the sale; his
		// line moves the quest on as the sale would.
		before := event.Before
		event.Before = func() {
			if before != nil {
				before()
			}
			if r.stage(p) == ratcStageStory && r.ownsCharmerTools(p) {
				r.setStage(p, ratcStageCharm)
			}
		}
	case ratcAliNPCs[event.NPCID] && stage == ratcStageCharm &&
		strings.Contains(text, "There you go. Now if you don't mind"):
		if !ratcOwned(p, ratcSnakeCharmItem) {
			giveReward(p, ratcSnakeCharmItem, 1)
		}
		if !ratcOwned(p, ratcMusicScrollItem) {
			giveReward(p, ratcMusicScrollItem, 1)
		}
	}
}

// --- items and objects ---

func (r *ratcatchersQuest) readDirections(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != ratcDirectionsItem {
		return false
	}
	p, stage := event.Player, r.stage(event.Player)
	if stage < ratcStageJimmyTask {
		return false
	}
	if ratcMansionZone.contains(p.Location()) {
		variant := "jimmy-dazzler-s-task-at-the-manor-reading-the-directions-while-at-the-mansion"
		if stage >= ratcStageManorCleared {
			variant = "jimmy-dazzler-s-task-at-the-manor-leaving-through-the-gates"
		}
		r.play(p, ratcJimmyNPC, ratcPage, variant)
		return true
	}
	r.play(p, ratcJimmyNPC, ratcPage, "jimmy-dazzler-s-task-reading-the-scroll")
	return true
}

func (r *ratcatchersQuest) playSnakeCharm(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != ratcSnakeCharmItem {
		return false
	}
	p, stage := event.Player, r.stage(event.Player)
	if stage < ratcStageCharm {
		return false
	}
	if stage >= ratcStageCharmed {
		r.play(p, ratcAliNPC, ratcPage,
			"back-to-port-sarim-playing-the-correct-song-again-after-charming-the-rats")
		return true
	}
	if ratcPortSarimZone.contains(p.Location()) {
		r.setStage(p, ratcStageCharmed)
		r.play(p, ratcAliNPC, ratcPage, "back-to-port-sarim-charming-the-rats")
		return true
	}
	r.play(p, ratcAliNPC, ratcPage,
		"back-to-port-sarim-attempting-to-charm-the-rats-at-the-wrong-location")
	return true
}

func (r *ratcatchersQuest) eatPoisonedCheese(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != ratcPoisonedCheeseItem {
		return false
	}
	r.play(event.Player, ratcJackNPC, ratcPage,
		"hooknosed-jack-before-poisoning-the-rat-holes-attempting-to-eat-poisoned-cheese")
	return true
}

func (r *ratcatchersQuest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := []int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return pair[0] == id || pair[1] == id }
	stage := r.stage(p)
	switch {
	case (ratcRatPoisonItems[pair[0]] || ratcRatPoisonItems[pair[1]]) &&
		has(ratcCheeseItem):
		if stage != ratcStageJackTask {
			return
		}
		event.Handled = true
		p81Delete(p, ratcCheeseItem, 1)
		p81Give(p, ratcPoisonedCheeseItem, 1)
		r.play(p, ratcJackNPC, ratcPage,
			"hooknosed-jack-before-poisoning-the-rat-holes-poisoning-the-cheese")
	default:
		weed, pot := 0, 0
		for _, id := range pair {
			if ratcWeedsItems[id] {
				weed = id
			}
			if ratcPotItems[id] {
				pot = id
			}
		}
		if weed != 0 && pot != 0 {
			if stage != ratcStageJoeTask {
				return
			}
			event.Handled = true
			p81Delete(p, weed, 1)
			p81Delete(p, pot, 1)
			p81Give(p, ratcPotOfWeedsItem, 1)
			r.play(p, ratcJoeNPC, ratcPage,
				"smokin-joe-talking-to-joe-again-before-smoking-out-the-rats-placing-weeds-into-a-pot")
			return
		}
		if has(ratcTinderboxItem) && has(ratcPotOfWeedsItem) {
			if stage != ratcStageJoeTask {
				return
			}
			event.Handled = true
			p81Delete(p, ratcPotOfWeedsItem, 1)
			p81Give(p, ratcSmoulderingPotItem, 1)
			p.SendMessage("You light the pot of weeds. It begins to smoulder.")
		}
	}
}

func (r *ratcatchersQuest) handleWarehouseHole(event *plugins.ItemOnObjectEvent, stage int) {
	p := event.Player
	if stage == ratcStageJackTask {
		switch event.ItemID {
		case ratcPoisonedCheeseItem:
			event.Handled = true
			p81Delete(p, ratcPoisonedCheeseItem, 1)
			if bit, ok := ratcWarehouseHoleBits[event.ObjectID]; ok {
				p.SetAttribute(ratcHolesAttr, p81Attr(p, ratcHolesAttr)|bit)
				for index, candidate := range []int{1, 2, 4, 8} {
					if candidate == bit {
						ratcSendVarbit(p, ratcHoleVarbits[index], 1)
					}
				}
			}
			if r.allHolesPoisoned(p) {
				r.setStage(p, ratcStageHoles)
			}
			r.play(p, ratcJackNPC, ratcPage, "hooknosed-jack-poisoning-the-rat-holes")
		case ratcCheeseItem:
			event.Handled = true
			r.play(p, ratcJackNPC, ratcPage,
				"hooknosed-jack-before-poisoning-the-rat-holes-putting-unpoisoned-cheese-in-the-rat-hole")
		}
		return
	}
	if (stage == ratcStageHoles || stage == ratcStagePox) &&
		event.ItemID == ratcPoisonedCheeseItem {
		event.Handled = true
		r.play(p, ratcJackNPC, ratcPage,
			"hooknosed-jack-using-any-item-on-the-poisoned-rat-holes")
	}
}

func (r *ratcatchersQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, r.stage(event.Player)
	switch {
	case ratcWarehouseHoleBits[event.ObjectID] != 0:
		r.handleWarehouseHole(event, stage)
	case event.ObjectID == ratcKingRatHoleObj:
		if !ratcCatItems[event.ItemID] {
			return
		}
		if stage == ratcStageJackTold {
			event.Handled = true
			r.play(p, ratcKingRatNPC, ratcPage,
				"hooknosed-jack-fighting-the-king-rat-using-the-cat-on-the-hole-in-wall")
		} else if stage == ratcStageKingRat {
			event.Handled = true
			r.play(p, ratcKingRatNPC, ratcPage,
				"hooknosed-jack-fighting-the-king-rat-after-defeating-the-king-rat")
		}
	case event.ObjectID == ratcKeldagrimHole:
		if stage != ratcStageJoeTask || event.ItemID != ratcSmoulderingPotItem {
			return
		}
		event.Handled = true
		mask := p81Attr(p, ratcSmokeAttr)
		if mask&1 == 0 {
			p.SetAttribute(ratcSmokeAttr, mask|1)
			ratcSendVarbit(p, ratcVarbitCatDrill, 1)
			r.play(p, ratcJoeNPC, ratcPage,
				"smokin-joe-talking-to-joe-again-before-smoking-out-the-rats-using-a-smouldering-pot-on-the-rat-hole")
			return
		}
		if mask&2 == 0 {
			p.SetAttribute(ratcSmokeAttr, mask|2)
			r.setStage(p, ratcStageSmoked)
			r.play(p, r.catNpcID(p), ratcPage,
				"smokin-joe-talking-to-joe-again-before-smoking-out-the-rats-smoking-out-the-rat-hole-again")
		}
	case event.ObjectID == ratcMoneyPotObj && event.ItemID == ratcCoinsItem:
		if stage != ratcStageStory {
			return
		}
		event.Handled = true
		p81Delete(p, ratcCoinsItem, 1)
		r.play(p, ratcAliNPC, ratcPage,
			"learning-to-charm-animals-using-a-coin-on-the-snake-charmer-s-money-pot")
	}
}

func (r *ratcatchersQuest) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil ||
		event.ObjectID != ratcTrellisObj {
		return
	}
	event.Handled = true
	loc := event.Location
	p81Move(event.Player, game.Location{X: loc.X, Y: loc.Y - 1, Z: 1})
}

// The Rat Pits manholes open during the quest: Port
// Sarim's once Smokin' Joe sends the player to The Face
// (17), Varrock's once Jack points it out (14).
func (r *ratcatchersQuest) guardRatPitManholes(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled ||
		request.Object == nil || request.ObjectID != ratcManholeObj {
		return
	}
	at := request.Object.Location()
	var opensAt, npcID int
	var page, refusal string
	switch {
	case at.X == 3018 && at.Y == 3232 && at.Z == 0:
		opensAt, npcID = ratcStageJoeTold, ratcFaceNPC
		page = "The Face"
		refusal = "historical-dialogue-attempting-to-enter-the-manhole-before-smokin-joe-tells-the-player-about-the-face-in-ratcatchers"
	case at.X == 3267 && at.Y == 3400 && at.Z == 0:
		opensAt, npcID = ratcStageJackTold2, ratcJackNPC
		page = "Hooknosed Jack"
		refusal = "standard-dialogue-attempting-to-enter-the-rat-pits"
	default:
		return
	}
	if r.stage(request.Player) >= opensAt {
		return
	}
	request.Handled = true
	r.play(request.Player, npcID, page, refusal)
}

func (r *ratcatchersQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if r.rt.npcDefinitionName(event.NpcID, p) != "Rat" {
		return
	}
	stage := r.stage(p)
	if stage == ratcStageSistersTask && ratcSewersZone.contains(event.Location) {
		caught := r.ratsCaught(p) + 1
		p.SetAttribute(ratcRatsAttr, caught)
		if caught >= ratcRatsToCatch {
			ratcSendVarbit(p, ratcVarbitStage, 15)
			r.play(p, r.catNpcID(p), ratcPage,
				"grimesquit-phingspet-upon-catching-the-8th-rat")
		}
		return
	}
	if stage == ratcStageAtManor && ratcMansionZone.contains(event.Location) {
		caught := p81Attr(p, ratcManorAttr) + 1
		p.SetAttribute(ratcManorAttr, caught)
		if event.Location.Z == 1 {
			if flag, ok := ratcManorUpperRatFlags[event.NpcID]; ok &&
				p81Attr(p, ratcManorUpperAttr)&flag == 0 {
				p.SetAttribute(ratcManorUpperAttr,
					p81Attr(p, ratcManorUpperAttr)|flag)
				for index, candidate := range []int{1, 2, 4} {
					if candidate == flag {
						ratcSendVarbit(p, ratcCaughtVarbits[index], 1)
					}
				}
			}
		}
		if caught >= ratcManorRatsToCatch {
			r.setStage(p, ratcStageManorCleared)
			r.play(p, r.catNpcID(p), ratcPage,
				"jimmy-dazzler-s-task-at-the-manor-after-catching-the-final-rat")
		}
	}
}

// --- journal + registration ---

func (r *ratcatchersQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ratcStageComplete:
		return []string{
			"<str>I helped the ratcatchers of Gielinor: the Sisters Grime,</str>",
			"<str>Jimmy Dazzler, Hooknosed Jack, Smokin' Joe and Felkrash.</str>",
			"",
			"<str>Felkrash said she would train overgrown cats into wily cats.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ratcStageCharmed:
		return []string{
			"I charmed every rat in Port Sarim into the sea.",
			"I should speak to <col=800000>Felkrash</col> in the Port Sarim Rat Pits.",
		}
	case stage >= ratcStageStory:
		return []string{
			"The Face let slip that Felkrash used a magic flute to",
			"charm the Port Sarim rats into the sea.",
			"They charm snakes in Pollnivneach - maybe they charm",
			"rats too. I need 100 coins (50 with a Ring of Charos(a)).",
		}
	case stage >= ratcStageFelkrashTask:
		return []string{
			"Felkrash wants every rat in Port Sarim dead in one action.",
			"The Face might let something slip about how she did it.",
		}
	case stage >= ratcStageJoeTold:
		return []string{
			"Smokin' Joe sent me to <col=800000>The Face</col> in Port Sarim",
			"to learn about training wily cats.",
		}
	case stage >= ratcStageSmoked:
		return []string{
			"My cat ambushed the rats when I smoked their hole.",
			"I should return to <col=800000>Smokin' Joe</col> in Keldagrim.",
		}
	case stage >= ratcStageJoeTask:
		return []string{
			"Smokin' Joe needs the rats smoked out of their hole.",
			"Make a <col=800000>pot of weeds</col>, light it with a tinderbox",
			"and use the smouldering pot on the rat hole east of him.",
		}
	case stage >= ratcStageJackTold2:
		return []string{
			"Hooknosed Jack sent me to <col=800000>Smokin' Joe</col> in Keldagrim",
			"to learn more about the ratcatching business.",
		}
	case stage >= ratcStageKingRat:
		return []string{
			"My cat killed the King Rat in the Varrock warehouse.",
			"I should tell <col=800000>Hooknosed Jack</col>.",
		}
	case stage >= ratcStageJackTold:
		return []string{
			"Jack sent me to kill the <col=800000>King Rat</col> in the",
			"warehouse south of him. Use my cat on the hole in the wall",
			"upstairs; fish can be passed through to heal it.",
		}
	case stage >= ratcStageAntipoison:
		return []string{
			"The Apothecary mixed a <col=800000>cat antipoison</col>.",
			"I should hurry it to <col=800000>Hooknosed Jack</col> in Varrock.",
		}
	case stage >= ratcStagePox:
		return []string{
			"Jack's cat Pox ate the poisoned rats.",
			"The <col=800000>Apothecary</col> in west Varrock can help;",
			"he needs a bucket of milk, unicorn horn dust and marrentill.",
		}
	case stage >= ratcStageHoles:
		return []string{
			"I poisoned the four rat holes in the Varrock warehouse.",
			"I should report back to <col=800000>Hooknosed Jack</col>.",
		}
	case stage >= ratcStageJackTask:
		return []string{
			"Hooknosed Jack wants the warehouse rat holes poisoned.",
			"Use <col=800000>rat poison on cheese</col> (or bring Jack a vial,",
			"kwuarm and red spiders' eggs) and put it in the four holes upstairs.",
		}
	case stage >= ratcStageJimmyTold:
		return []string{
			"Jimmy Dazzler sent me to <col=800000>Hooknosed Jack</col>",
			"in south-east Varrock to learn about grown cats.",
		}
	case stage >= ratcStageManorCleared:
		return []string{
			"I cleared the mansion of rats without being caught.",
			"Read the <col=800000>directions</col> to return to Ardougne",
			"and report to <col=800000>Jimmy Dazzler</col>.",
		}
	case stage >= ratcStageAtManor:
		return []string{
			"I followed Jimmy's directions to the mansion.",
			"I must catch the six rats inside without the guards",
			"spotting me. Read the directions to leave afterwards.",
		}
	case stage >= ratcStageJimmyTask:
		return []string{
			"Jimmy Dazzler gave me a map of a mansion near Ardougne.",
			"Read the <col=800000>directions</col> to travel there and",
			"clear it of rats with my cat.",
		}
	case stage >= ratcStageRatsCaught:
		return []string{
			"The Sisters Grime gave me a rat pole.",
			"They said <col=800000>Jimmy Dazzler</col> in Ardougne",
			"could teach me more about ratcatching.",
		}
	case stage >= ratcStageSistersTask:
		return []string{
			"The Sisters Grime want my cat to catch 8 rats",
			"in the <col=800000>Varrock Sewers</col>.",
			"Caught so far: " + strconv.Itoa(r.ratsCaught(p)) + "/8.",
		}
	case stage >= ratcStageStarted:
		return []string{
			"Gertrude said two ratcatchers, the Sisters Grime, are",
			"looking for adventurers with cats.",
			"They can be found in the <col=800000>Varrock Sewers</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Gertrude</col>",
		"in her house west of Varrock.",
	}
}

func registerRatcatchers(rt *runtime, api *plugins.Api) *ratcatchersQuest {
	r := &ratcatchersQuest{
		rt: rt, api: api,
		naming: map[*game.Player]*ratcNamingState{},
	}
	api.PersistAttribute(ratcRatsAttr, 0)
	api.PersistAttribute(ratcManorAttr, 0)
	api.PersistAttribute(ratcManorUpperAttr, 0)
	api.PersistAttribute(ratcHolesAttr, 0)
	api.PersistAttribute(ratcSmokeAttr, 0)
	api.PersistAttribute(ratcCatNameAttr, "")
	r.quest = rt.registerQuest(api, QuestDef{
		Key: "ratcatchers", Name: ratcPage,
		VarpID: ratcVarp, HasVarp: true,
		VarbitID: ratcVarbitStage, HasVarbit: true,
		VarbitValue:     r.stageVarbitValue,
		StartedValue:    intPtr(ratcStageStarted),
		CompletionValue: intPtr(ratcStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 4500, Label: "Thieving"},
		},
		ScrollItemID:    intPtr(ratcRatPoleItem),
		RewardItemLabel: "A rat pole",
		OtherRewards: []string{
			"The ability to train overgrown cats into wily cats",
			"Access to the Rat Pits",
		},
		BuildJournal: r.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 4500)
		},
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", r.handleLine)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			r.syncHelperProgress(p)
		}
	})
	api.OnNpcInteraction("Gertrude", map[string]plugins.NpcInteractionHandler{
		"Talk-to": r.talkToGertrude,
	})
	api.OnItemActionNamed("Directions",
		map[string]plugins.ItemActionHandler{"Read": r.readDirections}, nil)
	api.OnItemActionNamed("Snake charm",
		map[string]plugins.ItemActionHandler{"Play": r.playSnakeCharm}, nil)
	api.OnItemActionNamed("Poisoned cheese",
		map[string]plugins.ItemActionHandler{"Eat": r.eatPoisonedCheese}, nil)
	noted := false
	api.OnItemOnItem(r.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(r.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(r.handleObjectInteraction)
	api.OnCustomEvent("ladders:climb", r.guardRatPitManholes)
	api.OnNpcDeath(r.handleNpcDeath)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			r.rt.refreshQuestList(event.Player, false)
		}
	})
	r.registerCatNaming(api)
	return r
}

// --- Felkrash's cat naming (interface group 61) ---

const (
	ratcNamingGroup    = 61
	ratcNamingEnter    = 32
	ratcNamingAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ "
)

// Arrow children -> (column, direction). Cache 241 names
// the last pair in reverse numeric order.
var ratcNamingArrows = map[int][2]int{
	17: {0, -1}, 18: {0, 1}, 19: {1, -1}, 20: {1, 1},
	21: {2, -1}, 22: {2, 1}, 23: {3, -1}, 24: {3, 1},
	25: {4, -1}, 26: {4, 1}, 27: {5, 1}, 28: {5, -1},
}

var ratcNamingNameChildren = []int{10, 11, 12, 13, 14, 15}

type ratcNamingState struct {
	letters    []byte
	actionID   string
	followerID int // 0 when the candidate is a held cat
	continued  bool
}

// namingCandidate asks the pets system; unanswered, a
// held cat item or a follower cat counts.
func (r *ratcatchersQuest) namingCandidate(p *game.Player) (followerID int, ok bool) {
	request := map[string]any{"player": p, "candidate": nil}
	r.api.EmitCustomEvent("pets:naming-candidate", request)
	if request["candidate"] != nil {
		return 0, true
	}
	if cats := r.followerCats(p); len(cats) > 0 {
		return cats[0].ID, true
	}
	return 0, ratcHeldAny(p, ratcCatItems) ||
		ratcHeldAny(p, map[int]bool{
			1555: true, 1556: true, 1557: true,
			1558: true, 1559: true, 1560: true,
		})
}

func (r *ratcatchersQuest) understandsCats(p *game.Player) bool {
	return r.wearingCatspeak(p) ||
		r.questComplete(p, "dragon_slayer_ii")
}

// namingCondition answers Felkrash's has-cat / no-cat and
// the continuation's speak/meow conditions.
func (r *ratcatchersQuest) namingCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.NpcID != ratcFelkrashNPC {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "ekmcUN":
		_, ok := r.namingCandidate(p)
		return p81Answer(ok)
	case "IZ8YJ3":
		_, ok := r.namingCandidate(p)
		return p81Answer(!ok)
	case "C9zc6-", "IiK5N-":
		state := r.naming[p]
		return p81Answer(state != nil && state.continued &&
			state.followerID != 0 && r.understandsCats(p))
	case "2MM0pm", "SsSxEV":
		state := r.naming[p]
		return p81Answer(state != nil && state.continued &&
			state.followerID != 0 && !r.understandsCats(p))
	}
	return nil
}

func (r *ratcatchersQuest) namingShowLetters(p *game.Player, letters []byte) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i, child := range ratcNamingNameChildren {
		sender.SendString(string(letters[i]),
			(ratcNamingGroup<<16)|child)
	}
}

// namingAction opens the naming interface on Felkrash's
// train/rename action steps; true when claimed.
func (r *ratcatchersQuest) namingAction(event *game.NpcDialogueActionEvent) bool {
	if event.NPCID != ratcFelkrashNPC ||
		(event.StepID != "NWmYMN" && event.StepID != "8JxRbr") {
		return false
	}
	p := event.Player
	event.Handled = true
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	delete(r.naming, p)
	followerID, ok := r.namingCandidate(p)
	if !r.quest.IsComplete(p) || !ok {
		return true
	}
	initial := "AAAAAA"
	if old, _ := p.GetAttribute(ratcCatNameAttr).(string); len(old) == 6 {
		valid := true
		for _, c := range old {
			if !strings.ContainsRune(ratcNamingAlphabet, c) {
				valid = false
			}
		}
		if valid {
			initial = old
		}
	}
	state := &ratcNamingState{
		letters: []byte(initial), actionID: event.StepID,
		followerID: followerID,
	}
	r.naming[p] = state
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterface(ratcNamingGroup)
	}
	r.namingShowLetters(p, state.letters)
	return true
}

// namingSuffix is the Felkrash variant tail after the
// naming action step, for the continuation replay.
func ratcNamingSuffix(actionID string) func([]definition.DialogueStep) []definition.DialogueStep {
	optionText := "Can you rename my cat?"
	guardID := "ekmcUN"
	if actionID == "NWmYMN" {
		optionText = "Can you train my cat for me?"
		guardID = "zwP5KS"
	}
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for _, step := range steps {
			if step.Type != "choice" {
				continue
			}
			for _, option := range step.Options {
				if option.Text != optionText {
					continue
				}
				for _, inner := range option.Steps {
					if inner.ID != guardID {
						continue
					}
					for i, sub := range inner.Steps {
						if sub.ID == actionID {
							return inner.Steps[i+1:]
						}
					}
				}
			}
		}
		return nil
	}
}

func (r *ratcatchersQuest) namingPress(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.ButtonID>>16 != ratcNamingGroup {
		return false
	}
	child := event.ButtonID & 0xffff
	arrow, isArrow := ratcNamingArrows[child]
	if !isArrow && child != ratcNamingEnter {
		return false
	}
	p := event.Player
	if event.Action != 1 {
		return true
	}
	state := r.naming[p]
	if state == nil || state.continued || !r.quest.IsComplete(p) {
		delete(r.naming, p)
		return true
	}
	if isArrow {
		column, direction := arrow[0], arrow[1]
		index := strings.IndexByte(ratcNamingAlphabet, state.letters[column])
		index = (index + direction + len(ratcNamingAlphabet)) %
			len(ratcNamingAlphabet)
		state.letters[column] = ratcNamingAlphabet[index]
		if sender := p81SenderOf(p); sender != nil {
			sender.SendString(string(state.letters[column]),
				(ratcNamingGroup<<16)|ratcNamingNameChildren[column])
		}
		return true
	}
	value := string(state.letters)
	if strings.TrimSpace(value) == "" {
		return true
	}
	p.SetAttribute(ratcCatNameAttr, value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	state.continued = true
	if !r.rt.startTranscriptSelect(p, ratcFelkrashNPC, "Felkrash",
		"standard-dialogue-after-ratcatchers", nil,
		ratcNamingSuffix(state.actionID)) {
		delete(r.naming, p)
	}
	return true
}

// namingLine fills the [cat name] placeholder and the
// cat's reply speaker during the continuation.
func (r *ratcatchersQuest) namingLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	state := r.naming[p]
	if state == nil || !state.continued ||
		event.NPCID != ratcFelkrashNPC {
		return
	}
	name, _ := p.GetAttribute(ratcCatNameAttr).(string)
	isNameLine := strings.Contains(strings.ToLower(event.Text), "[cat name]")
	if isNameLine {
		event.Text = strings.ReplaceAll(event.Text, "[cat name]", name)
		event.Text = strings.ReplaceAll(event.Text, "[Cat name]", name)
	}
	speaker := event.Step.Speaker
	isCatReply := (strings.EqualFold(speaker, "Cat") ||
		strings.EqualFold(speaker, "Kitty")) &&
		(strings.Contains(strings.ToLower(event.Text),
			"finally got around to naming") ||
			strings.EqualFold(event.Text, "Miaaow!"))
	if isCatReply && state.followerID != 0 {
		id := state.followerID
		event.SpeakerID = &id
		event.SpeakerName = &speaker
	}
	if isNameLine || (isCatReply && strings.EqualFold(event.Text, "Miaaow!")) {
		after := event.After
		event.After = func() {
			if after != nil {
				after()
			}
			if r.naming[p] == state {
				delete(r.naming, p)
			}
		}
	}
}

func (r *ratcatchersQuest) registerCatNaming(api *plugins.Api) {
	buttons := []int{(ratcNamingGroup << 16) | ratcNamingEnter}
	for child := range ratcNamingArrows {
		buttons = append(buttons, (ratcNamingGroup<<16)|child)
	}
	api.OnInterfaceActionButton(buttons, r.namingPress)
	clear := func(p *game.Player) {
		if p != nil {
			delete(r.naming, p)
		}
	}
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			clear(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			clear(event.Player)
		}
	})
}
