package quests

import (
	"strings"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// A Night at the Theatre (members), ported from
// ANightAtTheTheatre.Quest.js (378 lines). Dialogue: the
// bundled OSRS Wiki transcript pages "A Night at the
// Theatre" and "Mysterious Stranger"; mechanics per the
// wiki quick guide and the cache gamevals tobquest
// (varbit 12276 / varp 3055).
//
// Stages are the durable values upstream keeps: 0 not
// started, 10 started (recover Ranis' head), 14 head
// handed in, 20 first memory viewed, 22 sent to the nest,
// 30 strange spider eggs, 31 eggs handed in, 32 second
// memory, 33 third memory, 35 sent for hespori bark, 40
// Nature Spirit asked, 41 hespori challenge begun, 44
// hespori defeated, 48 bark handed in, 50 fourth memory,
// 52 fifth memory, 56 sent to the Theatre of Blood, 78
// raid complete, 80 complete. The cache DB row completes
// at varbit 12276 >= 86 and the client stores progress on
// the native even grid, so VarbitValue maps stage >= 80
// to 86 and rounds odd mid-conversation stages up.
//
// Sibling varbits on varp 3055: 12972 done_tob and 12974
// given_acid are re-sent at bootstrap for the client
// transforms.
//
// Requirement: A Taste of Hope (key "taste_of_hope",
// unported, so the start refuses closed until it lands,
// exactly as upstream with that quest absent).
//
// Rewards: 2 Quest Points, four antique lamps (20,000
// combat XP each, level 50+) and "A friend of Sugadinti".
// Lamps are claimed/reclaimed through the Mysterious
// Stranger, counting inventory and every bank tab except
// the search tab.
//
// Gaps (fail-closed, named):
//   - Theatre of Blood is unported in Go: nothing answers
//     "tob:has-completion" or emits "tob:completed" yet,
//     so hasRaidCompletion reads false and the stage-56
//     raid leg cannot advance until ToB lands. The
//     handlers are wired for its payloads ({player} /
//     map with "player"/"complete").
//   - The hespori island crossing uses a QuestScenes
//     private area (multi, hespori:quest-process /
//     -can-attack / -leave forwarded as upstream's
//     PrivateArea subclass does); the escape stone loc is
//     placed through the scene factory instead of
//     ObjectManager.register.

const (
	natPage           = "A Night at the Theatre"
	natStrangerPage   = "Mysterious Stranger"
	natStartHook      = "quest:a-night-at-the-theatre:start"
	natFirstMemoryVar = "talking-to-the-mysterious-stranger-after-getting-ranis-head-after-finishing-the-first-memory-cutscene"
	natStrangerShop   = 1240

	natLampsAttr  = "night-at-the-theatre:lamps-used"
	natNoteAttr   = "night-at-the-theatre:note-read"
	natAcidAttr   = "night-at-the-theatre:acid-given"
	natHeadAttr   = "night-at-the-theatre:head-removed"
	natGateAttr   = "night-at-the-theatre:crypt-unlocked"
	natEggsAttr   = "night-at-the-theatre:egg-sac-opened"
	natLampItem   = 25753 // ANTIQUE_LAMP_23
	natVarp       = 3055
	natVarbit     = 12276 // tobquest
	natVarbitTob  = 12972 // done_tob
	natVarbitAcid = 12974 // given_acid

	natCryptEntrance = 42523
	natCryptExit     = 42524
	natCryptGate     = 42529
	natCoffin        = 30243
	natEmptyCoffin   = 42532
	natEggSac        = 33111
	natAcidEggSac    = 42601
	natOpenEggSac    = 42603
	natSearchSkel    = 42605
	natWildHespori   = 42591
	natDeadHespori   = 42592
	natSkeleton      = 33112
	natHespori       = 31952
	natSteppingStone = 42588
	natEscapeStone   = 42589

	natRanisHead   = 25964
	natCryptKey    = 25963
	natStickyNote  = 25967
	natSpiderEggs  = 25965
	natSulphAcid   = 25966
	natHesporiBark = 25968
	natSaw         = 8794
	natCrystalSaw  = 9625
	natGhostspeak  = 552

	natStageStarted  = 10
	natStageComplete = 80
)

var (
	natCryptVyres  = map[int]bool{11169: true, 11170: true, 11171: true, 11172: true} // VYREWATCH_76..79
	natMoryLegs    = map[int]bool{13113: true, 13114: true, 13115: true}
	natCombatSkill = []int{
		game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic, game.SkillHitpoints,
	}
)

type aNightAtTheTheatre struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
}

func (n *aNightAtTheTheatre) stage(p *game.Player) int { return n.quest.GetStage(p) }

func (n *aNightAtTheTheatre) advance(p *game.Player, next int) {
	if n.stage(p) < next {
		n.quest.SetStage(p, next)
	}
}

func natHeld(p *game.Player, id int) bool { return p81Has(p, id, 1) }

func natEquipped(p *game.Player, id int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		if p.Equipment().ItemAt(slot).ID() == id {
			return true
		}
	}
	return false
}

func natValue(p *game.Player, key string) int { return p81Attr(p, key) }

// natGive is upstream's give: already-held counts, a full
// inventory refuses with the message.
func natGive(p *game.Player, id int) bool {
	if natHeld(p, id) {
		return true
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p81Give(p, id, 1)
	return true
}

func (n *aNightAtTheTheatre) play(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	return n.rt.startTranscript(p, npcID, natPage, variant, npc)
}

func (n *aNightAtTheTheatre) requirement(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "taste_of_hope"}
	n.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

// hasRaidCompletion asks ToB; unanswered reads false
// (fail-closed until Theatre of Blood lands).
func (n *aNightAtTheTheatre) hasRaidCompletion(p *game.Player) bool {
	request := map[string]any{"player": p, "complete": false}
	n.api.EmitCustomEvent("tob:has-completion", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (n *aNightAtTheTheatre) claimLamps(p *game.Player) {
	// Lamps banked in any tab count; the search tab holds
	// copies, so it is left out.
	banked := 0
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil {
			banked += bank.GetAmount(natLampItem)
		}
	}
	claimed := natValue(p, natLampsAttr) + p.Inventory().GetAmount(natLampItem) + banked
	for claimed < 4 && p81FreeSlots(p) > 0 {
		p81Give(p, natLampItem, 1)
		claimed++
	}
	if claimed < 4 {
		p.SendMessage("Make room and speak to the Mysterious Stranger to collect your remaining lamps.")
	}
}

func (n *aNightAtTheTheatre) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage == 0:
		return []string{"Speak to the Mysterious Stranger at Ver Sinhaza.", "I must complete A Taste of Hope."}
	case stage < 14:
		return []string{"Recover Ranis' head from the crypt north-east of the Theatre.", "Kill a Vyrewatch for a crypt key. Bring a saw and an Ivandis or Blisterwood flail."}
	case stage < 22:
		return []string{"Speak to the Mysterious Stranger and finish viewing Ranis' first memory."}
	case stage < 30:
		return []string{"Find the egg sac in the nest north of Darkmeyer.", "Read the skeleton's sticky note and ask Daer Krand in the Sisterhood Sanctuary for sulphuric acid."}
	case stage < 35:
		return []string{"Bring the strange spider eggs to the Mysterious Stranger and view Ranis' memories."}
	case stage < 44:
		return []string{"Ask the Nature Spirit about a wild hespori.", "Cross the stepping stone to the island east of the grotto. Bring an axe and combat gear."}
	case stage < 48:
		return []string{"Chop the defeated hespori and bring its bark to the Mysterious Stranger."}
	case stage < 56:
		return []string{"Finish viewing Ranis' final memories with the Mysterious Stranger."}
	case stage < 78:
		return []string{"Complete the Theatre of Blood with the Mysterious Stranger.", "Enter the Theatre at Ver Sinhaza. Leaving the raid resets its challenges."}
	case stage < 80:
		return []string{"Return to the Mysterious Stranger to view Verzik's memory."}
	default:
		return []string{"I have completed A Night at the Theatre.", "The Mysterious Stranger can replace my unused antique lamps."}
	}
}

func (n *aNightAtTheTheatre) talkStranger(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	// There are other Mysterious Strangers (e.g. Draynor);
	// only claim Ver Sinhaza.
	if event.NPC != nil {
		loc := event.NPC.Location()
		if loc.X < 3650 || loc.X > 3690 || loc.Y < 3190 || loc.Y > 3240 {
			return false
		}
	}
	s := n.stage(p)
	if s >= natStageComplete {
		n.claimLamps(p)
		// Keep the post-quest Stranger conversation
		// available: it includes the canonical crystal shop
		// option. claimLamps is idempotent after all four
		// lamps have been used or banked.
		if n.rt.startTranscript(p, event.NpcID, natStrangerPage, "after-a-night-at-the-theatre", event.NPC) {
			return true
		}
		p.SendMessage("Sugadinti is grateful for your help.")
		return true
	}
	if s == 0 && !n.requirement(p) {
		n.rt.startTranscript(p, event.NpcID, natStrangerPage, "initial-dialogue", event.NPC)
		return true
	}
	var variant string
	switch {
	case s == 0:
		if n.hasRaidCompletion(p) {
			variant = "starting-off-if-the-player-has-cleared-the-theatre-at-least-once"
		} else {
			variant = "starting-off-if-the-player-hasn-t-cleared-the-theatre-before"
		}
	case s < 14:
		if natHeld(p, natRanisHead) {
			variant = "talking-to-the-mysterious-stranger-after-getting-ranis-head"
		} else {
			variant = "starting-off-talking-to-the-mysterious-stranger-after-being-told-to-get-ranis-head"
		}
	case s < 20:
		variant = "talking-to-the-mysterious-stranger-after-getting-ranis-head-after-giving-the-mysterious-stranger-ranis-head"
	case s < 22:
		variant = natFirstMemoryVar
	case s < 31:
		if s == 30 {
			variant = "talking-to-the-mysterious-stranger-after-getting-the-eggs"
		} else {
			variant = "talking-to-the-mysterious-stranger-after-getting-ranis-head-after-being-told-to-explore-the-nest"
		}
	case s < 32:
		variant = "talking-to-the-mysterious-stranger-after-getting-the-eggs-after-giving-the-mysterious-stranger-the-eggs"
	case s < 33:
		variant = "talking-to-the-mysterious-stranger-after-getting-the-eggs-after-the-second-memory-cutscene"
	case s < 35:
		variant = "talking-to-the-mysterious-stranger-after-getting-the-eggs-after-the-third-memory-cutscene"
	case s < 48:
		if natHeld(p, natHesporiBark) {
			variant = "talking-to-the-mysterious-stranger-after-killing-the-hespori"
		} else {
			variant = "talking-to-the-mysterious-stranger-after-getting-the-eggs-after-being-told-to-retrieve-hespori-bark"
		}
	case s < 50:
		variant = "talking-to-the-mysterious-stranger-after-killing-the-hespori-after-giving-the-mysterious-stranger-the-bark"
	case s < 52:
		variant = "talking-to-the-mysterious-stranger-after-killing-the-hespori-after-the-fourth-memory-cutscene"
	case s < 56:
		variant = "talking-to-the-mysterious-stranger-after-killing-the-hespori-after-the-fifth-memory-cutscene"
	case s < 78:
		variant = "talking-to-the-mysterious-stranger-after-killing-the-hespori-after-being-told-to-complete-the-theatre-of-blood"
	default:
		variant = "the-final-memory-talking-to-the-mysterious-stranger-after-completing-the-theatre-of-blood"
	}
	n.play(p, event.NpcID, variant, event.NPC)
	return true
}

func (n *aNightAtTheTheatre) talkNature(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if n.stage(p) < 35 || n.stage(p) >= 48 {
		return false
	}
	legs := false
	for id := range natMoryLegs {
		if natEquipped(p, id) {
			legs = true
		}
	}
	if !natEquipped(p, natGhostspeak) && !legs {
		p.SendMessage("You need to wear a ghostspeak amulet or Morytania legs 2 or better.")
		return true
	}
	variant := "the-hespori-bark-talking-to-the-nature-spirit-again"
	if n.stage(p) < 40 {
		variant = "the-hespori-bark-talking-to-the-nature-spirit"
	}
	n.play(p, event.NpcID, variant, event.NPC)
	return true
}

func (n *aNightAtTheTheatre) talkDaer(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if n.stage(p) < 22 || n.stage(p) >= 30 {
		return false
	}
	if natValue(p, natNoteAttr) == 0 {
		p.SendMessage("Daer Krand is busy. Perhaps you should read the sticky note from the nest first.")
		return true
	}
	variant := "the-strange-spider-eggs-talking-to-daer-krand"
	if natValue(p, natAcidAttr) != 0 {
		variant = "the-strange-spider-eggs-talking-to-daer-krand-talking-to-daer-krand-again-after-getting-the-sulphuric-acid"
	}
	n.play(p, event.NpcID, variant, event.NPC)
	return true
}

func (n *aNightAtTheTheatre) npcName(p *game.Player, npcID int, definitionName string) string {
	if definitionName != "" {
		return definitionName
	}
	return n.rt.npcDefinitionName(npcID, p)
}

func (n *aNightAtTheTheatre) startQuest(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook == natStartHook && n.stage(event.Player) == 0 && n.requirement(event.Player) {
		n.quest.SetStage(event.Player, natStageStarted)
	}
}

func natQuestVariant(pages []game.TranscriptPageRef) string {
	for _, page := range pages {
		if strings.TrimPrefix(page.Page, "Transcript:") == natPage && len(page.Variants) > 0 {
			return page.Variants[0]
		}
	}
	return ""
}

func (n *aNightAtTheTheatre) line(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	name := n.npcName(event.Player, event.NPCID, event.DefinitionName)
	if name != "Mysterious Stranger" && name != "Nature Spirit" {
		return
	}
	p := event.Player
	s := n.stage(p)
	after := func(next int) {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			n.advance(p, next)
		}
	}
	// The hand-in conversation and the "So about that
	// memory..." conversation share this line, so only the
	// stage-20 conversation may open the nest leg.
	if s >= 20 && s < 22 && event.Text == "My associates would prefer I remain here." &&
		natQuestVariant(event.Pages) == natFirstMemoryVar {
		after(22)
	}
	if s >= 33 && s < 35 && event.Text == "Perfect. I will await your return." {
		after(35)
	}
	if s >= 35 && s < 40 && event.Text == "For you my friend, it is no problem at all." {
		after(40)
	}
	// The fifth-memory bark conversation ends on the notice
	// board line, which is the stage-52 line of
	// "after-killing-the-hespori".
	if s >= 52 && s < 56 && event.Text == "You can still take other people in as well of course. Just use the notice board to set up a party and find suitable allies. Once you're ready, I will join you in the Theatre." {
		after(56)
	}
}

func (n *aNightAtTheTheatre) action(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	name := n.npcName(event.Player, event.NPCID, event.DefinitionName)
	if name != "Mysterious Stranger" && name != "Daer Krand" {
		return
	}
	p := event.Player
	s := n.stage(p)
	switch event.StepID {
	case "T6VA-h":
		if s < 14 && natHeld(p, natRanisHead) {
			p81Delete(p, natRanisHead, 1)
			n.advance(p, 14)
		}
	case "evA_XO":
		if s == 14 {
			n.advance(p, 20)
		}
	case "7jQW6q":
		// "Can I get those teleport crystals you mentioned?"
		// opens the Stranger's shop one tick later, after the
		// chatbox closes.
		event.Handled = true
		event.End = true
		n.rt.p81Later(p, 1, func() {
			if n.api.Core() != nil {
				if manager := n.api.Core().ShopManager(); manager != nil {
					manager.Open(p, natStrangerShop, true)
				}
			}
		})
	case "DqxBs2":
		if s == 30 && natHeld(p, natSpiderEggs) {
			p81Delete(p, natSpiderEggs, 1)
			n.advance(p, 31)
		}
	case "0vgPPw":
		if s == 31 {
			n.advance(p, 32)
		}
	case "Jb3C2v":
		if s == 32 {
			n.advance(p, 33)
		}
	case "IU5Rz7", "Qs0rAF", "5e1Ac5":
		if s >= 22 && s < 30 && natGive(p, natSulphAcid) {
			p.SetAttribute(natAcidAttr, 1)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(natVarbitAcid, 1)
			}
		}
	case "iMEbae":
		if s >= 44 && s < 48 && natHeld(p, natHesporiBark) {
			p81Delete(p, natHesporiBark, 1)
			n.advance(p, 48)
		}
	case "MyJYx0":
		if s == 48 {
			n.advance(p, 50)
		}
	case "BZhXee":
		if s == 50 {
			n.advance(p, 52)
		}
	case "dUYNsb":
		if s == 78 {
			n.quest.Complete(p, CompleteOptions{})
		}
	}
}

func (n *aNightAtTheTheatre) condition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	pages := make([]string, 0, len(event.Pages))
	for _, page := range event.Pages {
		pages = append(pages, strings.TrimPrefix(page.Page, "Transcript:"))
	}
	// The Stranger's Sinhaza shroud conditions are answered
	// by the Theatre of Blood's Stats unit.
	found := false
	for _, page := range pages {
		if page == natPage {
			found = true
		}
	}
	if !found {
		return nil
	}
	p := event.Player
	free := p81FreeSlots(p)
	conditions := map[string]bool{
		"YudDDA": !natHeld(p, natRanisHead),
		"tv61D-": !natHeld(p, natSpiderEggs),
		"UuYs_j": !natHeld(p, natHesporiBark),
		"ULZ-yE": free == 0, "GK3KT6": free == 0, "RPwP26": free == 0,
		"11lery": free > 0, "KZDbMD": free > 0,
		"RLqDip": natHeld(p, natSulphAcid),
		"IYw4qN": n.hasRaidCompletion(p), "2wfGJX": !n.hasRaidCompletion(p),
		"68FhqQ": n.hasRaidCompletion(p), "5RKmz0": false, "RwZBOo": true,
		"4d363P": false, "BwlWuy": true,
		"tGIC8d": n.hasRaidCompletion(p), "tmwAkb": !n.hasRaidCompletion(p),
		"feGjHi": n.hasRaidCompletion(p),
	}
	if value, ok := conditions[event.StepID]; ok {
		return p81Answer(value)
	}
	return nil
}

func (n *aNightAtTheTheatre) cryptEntry(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natCryptEntrance {
		return false
	}
	if n.stage(event.Player) < natStageStarted {
		event.Player.SendMessage("The crypt is closed to you.")
		return true
	}
	p81Move(event.Player, game.Location{X: 3680, Y: 9649, Z: 0})
	return true
}

func (n *aNightAtTheTheatre) cryptExit(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natCryptExit {
		return false
	}
	p81Move(event.Player, game.Location{X: 3682, Y: 3230, Z: 0})
	return true
}

func (n *aNightAtTheTheatre) cryptGate(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natCryptGate {
		return false
	}
	p := event.Player
	if natValue(p, natGateAttr) == 0 {
		if !natHeld(p, natCryptKey) {
			p.SendMessage("The gate is locked.")
			return true
		}
		p81Delete(p, natCryptKey, 1)
		p.SetAttribute(natGateAttr, 1)
	}
	y := 9636
	if p.Location().Y > 9635 {
		y = 9634
	}
	p81Move(p, game.Location{X: 3680, Y: y, Z: 0})
	return true
}

func (n *aNightAtTheTheatre) coffin(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natCoffin && event.ObjectID != natEmptyCoffin {
		return false
	}
	p := event.Player
	if n.stage(p) < natStageStarted || n.stage(p) >= 14 {
		return true
	}
	if natValue(p, natHeadAttr) == 0 && !natHeld(p, natSaw) && !natHeld(p, natCrystalSaw) {
		p.SendMessage("You need a saw to remove Ranis' head.")
		return true
	}
	if natGive(p, natRanisHead) {
		p.SetAttribute(natHeadAttr, 1)
		p.SendMessage("You recover the head of Ranis Drakan.")
	}
	return true
}

func (n *aNightAtTheTheatre) skeleton(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natSkeleton && event.ObjectID != natSearchSkel {
		return false
	}
	p := event.Player
	if n.stage(p) >= 22 && n.stage(p) < 30 && natGive(p, natStickyNote) {
		p.SendMessage("You find a sticky note. Read it to learn how to open the egg sac.")
	}
	return true
}

func (n *aNightAtTheTheatre) eggSac(p *game.Player, objectID int) bool {
	if objectID != natEggSac && objectID != natAcidEggSac && objectID != natOpenEggSac {
		return false
	}
	if n.stage(p) < 22 || n.stage(p) > 30 {
		return true
	}
	if natHeld(p, natSpiderEggs) {
		p.SendMessage("You already have some strange spider eggs.")
		return true
	}
	if !natHeld(p, natSulphAcid) && natValue(p, natEggsAttr) == 0 {
		p.SendMessage("You try to rip open the egg sac, but it's too strong.")
		return true
	}
	if p81FreeSlots(p) == 0 && !natHeld(p, natSulphAcid) {
		p.SendMessage("You need a free inventory space.")
		return true
	}
	if natHeld(p, natSulphAcid) {
		p81Delete(p, natSulphAcid, 1)
	}
	if natGive(p, natSpiderEggs) {
		p.SetAttribute(natEggsAttr, 1)
		n.advance(p, 30)
		p.SendMessage("You take some strange spider eggs from the opened egg sac.")
	}
	return true
}

func (n *aNightAtTheTheatre) eggSacObject(event *plugins.ObjectInteractionEvent) bool {
	return n.eggSac(event.Player, event.ObjectID)
}

func (n *aNightAtTheTheatre) acidOnSac(event *plugins.ItemOnObjectEvent) bool {
	if event.ItemID != natSulphAcid {
		return false
	}
	return n.eggSac(event.Player, event.ObjectID)
}

func (n *aNightAtTheTheatre) routeToStone(event *plugins.ObjectRouteEvent) {
	if event == nil || (event.ObjectID != natSteppingStone && event.ObjectID != natEscapeStone) {
		return
	}
	if event.Object == nil {
		return
	}
	loc := event.Object.Location()
	if loc.X != 3499 || loc.Y != 3355 {
		return
	}
	x := 3497
	if event.Player.Location().X > 3499 {
		x = 3501
	}
	destination := game.Location{X: x, Y: 3355, Z: 0}
	event.Destination = &destination
}

func (n *aNightAtTheTheatre) crossing(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natSteppingStone && event.ObjectID != natEscapeStone {
		return false
	}
	p := event.Player
	if event.ObjectID == natEscapeStone || p.Location().X > 3499 {
		n.scenes.End(p, false)
		p81Move(p, game.Location{X: 3497, Y: 3355, Z: 0})
		return true
	}
	scene := n.scenes.Open(p, "hespori-island",
		[]SceneBounds{{MinX: 3499, MaxX: 3520, MinY: 3345, MaxY: 3370, Z: 0}},
		SceneRules{
			Multi: true,
			Process: func(actor game.AreaActor) {
				if player := actor.AsPlayer(); player != nil {
					n.api.EmitCustomEvent("hespori:quest-process", map[string]any{"player": player})
				}
			},
			CanAttack: func(attacker, target game.AreaActor, method any) *bool {
				allow := (*bool)(nil)
				n.api.EmitCustomEvent("hespori:quest-can-attack", map[string]any{
					"attacker": attacker, "target": target, "allow": &allow,
				})
				return allow
			},
		}, OpenOptions{})
	p81Move(p, game.Location{X: 3501, Y: 3355, Z: 0})
	n.scenes.Loc(scene, SceneLoc{
		ID: natEscapeStone, Tile: SourceTile{X: 3499, Y: 3355, Z: 0}, Type: 22, Face: 0,
	}, nil)
	return true
}

func (n *aNightAtTheTheatre) chop(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != natHespori && event.ObjectID != natWildHespori && event.ObjectID != natDeadHespori {
		return false
	}
	p := event.Player
	if n.stage(p) < 40 || n.stage(p) >= 48 {
		return true
	}
	request := &woodcutting.AxeRequest{Player: p}
	n.api.EmitCustomEvent("woodcutting:axe", request)
	if request.Axe == nil {
		p.SendMessage("You'll need an axe that you have the Woodcutting level to use.")
		return true
	}
	if n.stage(p) >= 44 {
		if natGive(p, natHesporiBark) {
			p.SendMessage("You chop some bark from the hespori.")
		}
		return true
	}
	scene := n.scenes.Get(p)
	if scene == nil || scene.Name != "hespori-island" {
		p.SendMessage("Cross the stepping stone to reach the hespori.")
		return true
	}
	n.advance(p, 41)
	n.api.EmitCustomEvent("hespori:quest-challenge", map[string]any{
		"player":   p,
		"area":     scene.Area(),
		"location": game.Location{X: 3506, Y: 3356, Z: 0},
	})
	return true
}

func (n *aNightAtTheTheatre) hesporiDefeated(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := event["player"].(*game.Player); p != nil && n.stage(p) == 41 {
		n.advance(p, 44)
	}
}

func (n *aNightAtTheTheatre) npcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || n.stage(p) < natStageStarted || n.stage(p) >= 14 {
		return
	}
	loc := event.Location
	if loc.X < 3660 || loc.X > 3700 || loc.Y < 9600 || loc.Y > 9660 {
		return
	}
	if natCryptVyres[event.NpcID] {
		natGive(p, natCryptKey)
	}
}

func (n *aNightAtTheTheatre) itemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	if event.ItemID == natStickyNote && option == "read" {
		event.Handled = true
		p.SetAttribute(natNoteAttr, 1)
		p.SendMessage("The sticky note mentions sulphuric acid. Daer Krand at the Sisterhood Sanctuary may have some.")
	}
	if event.ItemID != natLampItem || option != "rub" || !n.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	n.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: 50,
		Skills:   natCombatSkill,
		OnConfirm: func(skill int, name string) *string {
			if !natHeld(p, natLampItem) || natValue(p, natLampsAttr) >= 4 {
				return nil
			}
			allowed := false
			for _, candidate := range natCombatSkill {
				if candidate == skill {
					allowed = true
				}
			}
			if !allowed {
				return nil
			}
			manager := p.Skills()
			before := manager.Experience(skill)
			manager.AddExperienceWithMultipliers(skill, 20000, true)
			if manager.Experience(skill) == before {
				return nil
			}
			p81Delete(p, natLampItem, 1)
			p.SetAttribute(natLampsAttr, natValue(p, natLampsAttr)+1)
			text := "You have been awarded 20,000 " + name + " XP!"
			return &text
		},
	})
}

func (n *aNightAtTheTheatre) reclaimLamps(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p == nil || !n.quest.IsComplete(p) {
		return
	}
	n.claimLamps(p)
	event["handled"] = true
}

func (n *aNightAtTheTheatre) raidCompleted(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p == nil {
		return
	}
	if n.stage(p) >= 52 && n.stage(p) < 78 {
		n.advance(p, 78)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(natVarbitTob, 1)
	}
}

func (n *aNightAtTheTheatre) raidSkip(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if n.npcName(event.Player, event.NPCID, event.DefinitionName) != "Mysterious Stranger" {
		return
	}
	p := event.Player
	if n.stage(p) >= 52 && n.stage(p) < 56 && event.Option == "Yes." && n.hasRaidCompletion(p) {
		n.advance(p, 78)
	}
}

func (n *aNightAtTheTheatre) bootstrap(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil {
		return
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(natVarbitAcid, natValue(p, natAcidAttr))
		done := 0
		if n.hasRaidCompletion(p) {
			done = 1
		}
		sender.SendVarbit(natVarbitTob, done)
	}
}

func (n *aNightAtTheTheatre) login(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	loc := event.Player.Location()
	if loc.X >= 3500 && loc.X <= 3520 && loc.Y >= 3345 && loc.Y <= 3370 {
		p81Move(event.Player, game.Location{X: 3497, Y: 3355, Z: 0})
	}
}

func registerANightAtTheTheatre(rt *runtime, api *plugins.Api) *aNightAtTheTheatre {
	n := &aNightAtTheTheatre{rt: rt, api: api}
	n.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd: func(player *game.Player, scene *Scene, logout bool) {
			if scene != nil && scene.Name == "hespori-island" {
				api.EmitCustomEvent("hespori:quest-leave", map[string]any{"player": player})
			}
		},
	})
	for _, key := range []string{natLampsAttr, natNoteAttr, natAcidAttr, natHeadAttr, natGateAttr, natEggsAttr} {
		api.PersistAttribute(key, 0)
	}
	n.quest = rt.registerQuest(api, QuestDef{
		Key:             "a_night_at_the_theatre",
		Name:            natPage,
		VarpID:          natVarp,
		HasVarp:         true,
		VarbitID:        natVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(1),
		CompletionValue: intPtr(natStageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= natStageComplete {
				return 86
			}
			if stage%2 != 0 {
				return stage + 1
			}
			return stage
		},
		QuestPoints:  2,
		OtherRewards: []string{"Four antique lamps (20,000 combat XP each, level 50+)", "A friend of Sugadinti"},
		BuildJournal: n.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			n.claimLamps(p)
		},
	})
	api.OnNpcInteraction("Mysterious Stranger", map[string]plugins.NpcInteractionHandler{
		"Talk-to": n.talkStranger,
	})
	api.OnNpcInteraction("Nature Spirit", map[string]plugins.NpcInteractionHandler{
		"Talk-to": n.talkNature,
	})
	api.OnNpcInteraction("Daer Krand", map[string]plugins.NpcInteractionHandler{
		"Talk-to": n.talkDaer,
	})
	api.OnObjectInteractionNamed("Staircase", map[string]plugins.ObjectInteractionHandler{
		"Climb-down": n.cryptEntry,
	})
	api.OnObjectInteractionNamed("Door", map[string]plugins.ObjectInteractionHandler{
		"Exit": n.cryptExit,
	})
	api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
		"Open": n.cryptGate,
	})
	api.OnObjectInteractionNamed("Coffin", map[string]plugins.ObjectInteractionHandler{
		"Search": n.coffin,
	})
	api.OnObjectInteractionNamed("Skeleton", map[string]plugins.ObjectInteractionHandler{
		"Search": n.skeleton,
	})
	api.OnObjectInteractionNamed("Egg Sac", map[string]plugins.ObjectInteractionHandler{
		"Open": n.eggSacObject, "Search": n.eggSacObject,
	})
	noted := false
	api.OnItemOnObjectNamed("Sulphuric acid", "Egg Sac", n.acidOnSac, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectRoute(n.routeToStone)
	api.OnObjectInteractionNamed("Stepping stone", map[string]plugins.ObjectInteractionHandler{
		"Cross": n.crossing, "Escape": n.crossing,
	})
	api.OnObjectInteractionNamed("Hespori", map[string]plugins.ObjectInteractionHandler{
		"Chop": n.chop,
	})
	api.OnItemAction(n.itemAction)
	api.OnNpcDeath(n.npcDeath)
	api.OnNpcDialogueCondition(n.condition)
	api.OnCustomEvent("npc-dialogue:hook", n.startQuest)
	api.OnCustomEvent("npc-dialogue:line", n.line)
	api.OnCustomEvent("npc-dialogue:action", n.action)
	api.OnCustomEvent("npc-dialogue:choice", n.raidSkip)
	api.OnCustomEvent("hespori:quest-defeated", n.hesporiDefeated)
	api.OnCustomEvent("tob:completed", n.raidCompleted)
	api.OnCustomEvent("night-at-the-theatre:claim-lamps", n.reclaimLamps)
	api.OnCustomEvent("player:bootstrap-complete", n.bootstrap)
	api.OnPlayerLogin(n.login)
	return n
}
