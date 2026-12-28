// The Corsair Curse tests: variant/condition matrix,
// start/travel, the three crew investigations and their
// wire varbits, the Colin/Gnocci/telescope/fire scenes,
// traitor flags to confession and proof, the Ithoi hut
// fight and his wrapped spells, completion and rewards,
// Yusuf's bank flip, and login/logout.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func corsairVariantOf(q *corsairCurse, p *game.Player, npcID int, loc game.Location) string {
	npc := game.NewNPC(npcID, loc)
	got := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NPC: npc, NpcID: npcID})
	if got == nil {
		return ""
	}
	return got.Variant
}

func corsairLine(q *corsairCurse, p *game.Player, npcID int, text string) {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	q.renderLine(event)
	if event.Before != nil {
		event.Before()
	}
	if event.After != nil {
		event.After()
	}
}

func corsairAction(q *corsairCurse, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	q.handleDialogueAction(event)
	return event
}

func TestCorsairStartTravelAndVariants(t *testing.T) {
	h := newHarness(t)
	q := h.rt.corsair
	if q == nil {
		t.Fatal("corsair not registered")
	}
	// Shield still registers last.
	if h.rt.quests[len(h.rt.quests)-1].Key() != "shield_of_arrav" {
		t.Fatalf("last quest = %s", h.rt.quests[len(h.rt.quests)-1].Key())
	}
	p, session := newTestPlayer("corsairstart")

	if got := corsairVariantOf(q, p, captainTockStartNPCID, corsairTockTile); got != "the-cursed-crew-talking-to-captain-tock" {
		t.Fatalf("tock 0 = %q", got)
	}
	if got := corsairVariantOf(q, p, ithoiNPCID, corsairIthoiTile); got != "before-the-corsair-curse" {
		t.Fatalf("ithoi 0 = %q", got)
	}
	if got := corsairVariantOf(q, p, yusufNPCID, corsairCoveLanding); got != "before-completion-of-the-corsair-curse" {
		t.Fatalf("yusuf 0 = %q", got)
	}
	menu := &game.NpcDialogueMenuEvent{Player: p, NPCID: captainTockStartNPCID, Prompt: "Start The Corsair Curse quest?"}
	q.menuWarning(menu)
	if !strings.Contains(menu.Warning, "recommended level of 20") {
		t.Fatalf("menu warning = %q", menu.Warning)
	}
	corsairLine(q, p, captainTockStartNPCID, "Sure, I'll try to help with your curse.")
	if q.quest.GetStage(p) != corsairStageStarted ||
		!session.hasMessage("You've started a new quest: <col=081190>The Corsair Curse</col>") {
		t.Fatalf("start stage %d messages %v", q.quest.GetStage(p), session.messages)
	}
	if session.varbitStat[corsairVarbitProgress] != 5 {
		t.Fatalf("wire started = %d", session.varbitStat[corsairVarbitProgress])
	}
	// Tock leaves: departed flips the wire to 10.
	event := corsairAction(q, p, captainTockStartNPCID, corsairActionTockLeaves)
	if !event.Handled || event.Box == nil || !event.Box.Statement ||
		session.varbitStat[corsairVarbitProgress] != 10 {
		t.Fatalf("tock leaves handled %v wire %d", event.Handled, session.varbitStat[corsairVarbitProgress])
	}
	// Ship scene line, then the sail action.
	corsairLine(q, p, captainTockStartNPCID, "Now, I've a ship moored west of Rimmington.")
	if q.scenes[p] == nil || q.scenes[p].kind != "ship" {
		t.Fatal("ship scene not begun")
	}
	h.processTicks(30)
	if q.scenes[p] != nil {
		t.Fatal("ship scene not ended")
	}
	event = corsairAction(q, p, captainTockFerryNPCID, corsairActionSailCove)
	if !event.Handled || q.quest.GetStage(p) != corsairStageArrived {
		t.Fatalf("sail stage %d", q.quest.GetStage(p))
	}
	h.processTicks(4)
	if p.Location() != corsairCoveLanding {
		t.Fatalf("cove landing = %v", p.Location())
	}
	// Travel flips: Rimmington Tock sails to the cove, the
	// cove Tock sails back; not-started refuses.
	rimmy := game.NewNPC(captainTockFerryNPCID, corsairRimmingtonTile)
	if !q.handleTravel(&plugins.NpcInteractionEvent{Player: p, NPC: rimmy}) ||
		p.Location() != corsairCoveLanding {
		t.Fatal("travel to cove failed")
	}
	cove := game.NewNPC(captainTockPostNPCID, corsairPostTockTile)
	if !q.handleTravel(&plugins.NpcInteractionEvent{Player: p, NPC: cove}) ||
		p.Location() != corsairRimmingtonLand {
		t.Fatal("travel to rimmington failed")
	}
	fresh, _ := newTestPlayer("corsairfresh")
	if q.handleTravel(&plugins.NpcInteractionEvent{Player: fresh, NPC: rimmy}) {
		t.Fatal("not-started travel claimed")
	}
	// Choice sail-back.
	q.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: captainTockPostNPCID, Option: "Please take me back to Rimmington.",
	})
	if p.Location() != corsairRimmingtonLand {
		t.Fatal("choice sail-back failed")
	}
	// Ithoi opens the investigation.
	if got := corsairVariantOf(q, p, ithoiNPCID, corsairIthoiTile); got != "the-cursed-crew-talking-to-ithoi" {
		t.Fatalf("ithoi arrived = %q", got)
	}
	corsairLine(q, p, ithoiNPCID, "Okay, it doesn't sound like you know what's going on.")
	if q.quest.GetStage(p) != corsairStageInvestigating || q.navigator(p) != navigatorTold ||
		session.varbitStat[corsairVarbitNavigator] != 1 {
		t.Fatalf("investigating stage %d navigator %d", q.quest.GetStage(p), q.navigator(p))
	}
}

func TestCorsairInvestigation(t *testing.T) {
	h := newHarness(t)
	q := h.rt.corsair
	p, session := newTestPlayer("corsaircrew")
	q.quest.SetStage(p, corsairStageInvestigating)
	p.SetLocation(corsairCoveLanding)

	// Arsen: story heard (wire 1), artefact, Tess, report, told.
	if got := corsairVariantOf(q, p, arsenNPCID, corsairArsenTile); got != "arsen-s-curse-talking-to-arsen" {
		t.Fatalf("arsen 0 = %q", got)
	}
	corsairLine(q, p, arsenNPCID, "I'd hoped I could use my amazing thieving skills.")
	if q.thief(p) != thiefHeard || session.varbitStat[corsairVarbitThief] != 1 {
		t.Fatalf("thief heard %d wire %d", q.thief(p), session.varbitStat[corsairVarbitThief])
	}
	if got := corsairVariantOf(q, p, chiefTessNPCID, corsairCoveLanding); got != "arsen-s-curse-talking-to-chief-tess-before-talking-to-captain-tock" {
		t.Fatalf("tess heard = %q", got)
	}
	cond := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: arsenNPCID},
		StepID:             corsairCondNoTockYet,
	})
	if cond == nil || !*cond {
		t.Fatal("no-tock-yet should answer true")
	}
	event := corsairAction(q, p, captainTockPostNPCID, corsairActionReceive)
	if event.Handled || !idesHeld(p, ogreArtefactItemID) || q.thief(p) != thiefHasArtefact ||
		session.varbitStat[corsairVarbitThief] != 3 {
		t.Fatalf("receive handled %v thief %d", event.Handled, q.thief(p))
	}
	if got := corsairVariantOf(q, p, chiefTessNPCID, corsairCoveLanding); got != "arsen-s-curse-talking-to-chief-tess-after-talking-to-captain-tock" {
		t.Fatalf("tess artefact = %q", got)
	}
	event = corsairAction(q, p, chiefTessNPCID, corsairActionPresent)
	if event.Handled || idesHeld(p, ogreArtefactItemID) {
		t.Fatal("present artefact failed")
	}
	corsairLine(q, p, chiefTessNPCID, "Dis is tooth-pick. We have many.")
	if q.thief(p) != thiefReturnedRelic || session.varbitStat[corsairVarbitThief] != 4 {
		t.Fatalf("returned %d wire %d", q.thief(p), session.varbitStat[corsairVarbitThief])
	}
	corsairLine(q, p, arsenNPCID, "Their chief, Tess, says it's a tooth-pick.")
	if session.varbitStat[corsairVarbitThief] != 5 {
		t.Fatalf("report wire %d", session.varbitStat[corsairVarbitThief])
	}
	corsairLine(q, p, arsenNPCID, "She didn't care - she's got lots of them.")
	if q.thief(p) != thiefTold || session.varbitStat[corsairVarbitThief] != 6 {
		t.Fatalf("thief told %d wire %d", q.thief(p), session.varbitStat[corsairVarbitThief])
	}

	// Colin: scene heard, telescope scene, told.
	corsairAction(q, p, colinNPCID, "Gsd1jQ")
	if q.scenes[p] == nil || q.scenes[p].kind != "colin" {
		t.Fatal("colin scene not begun")
	}
	h.processTicks(3)
	corsairAction(q, p, colinNPCID, "p6ox6g")
	h.processTicks(3)
	if q.cabinboy(p) != cabinboyHeard || q.scenes[p] != nil {
		t.Fatalf("cabinboy heard %d scene %v", q.cabinboy(p), q.scenes[p])
	}
	// Telescope object claims and the scene action advances.
	obj := &plugins.ObjectInteractionEvent{Player: p, ObjectID: telescopeObjectID}
	q.handleObjectInteraction(obj)
	if !obj.Handled {
		t.Fatal("telescope not claimed")
	}
	corsairAction(q, p, ithoiNPCID, "36K07h")
	if q.scenes[p] == nil || q.scenes[p].kind != "telescope" {
		t.Fatal("telescope scene not begun")
	}
	h.processTicks(25)
	if q.cabinboy(p) != cabinboyTelescope || q.scenes[p] != nil {
		t.Fatalf("cabinboy telescope %d", q.cabinboy(p))
	}
	if len(session.closedSubs) == 0 || session.closedSubs[len(session.closedSubs)-1] != corsairOverlayUID {
		t.Fatalf("overlay not closed: %v", session.closedSubs)
	}
	corsairLine(q, p, colinNPCID, "Oh. Oh, I see. Okay...")
	if q.cabinboy(p) != cabinboyTold {
		t.Fatalf("cabinboy told %d", q.cabinboy(p))
	}

	// Gnocci: scene, burial, dig choice + doll, told.
	cond = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: gnocciNPCID},
		StepID:             corsairCondNoCrafting,
	})
	if cond == nil || !*cond {
		t.Fatal("no-crafting should answer true at level 1")
	}
	p.Skills().SetCurrentLevel(game.SkillCrafting, 18, true)
	cond = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: gnocciNPCID},
		StepID:             corsairCondCrafting,
	})
	if cond == nil || !*cond {
		t.Fatal("crafting should answer true at 18")
	}
	corsairAction(q, p, gnocciNPCID, "Cs_rhQ")
	if q.scenes[p] == nil || q.scenes[p].kind != "gnocci" {
		t.Fatal("gnocci scene not begun")
	}
	h.processTicks(3)
	corsairAction(q, p, gnocciNPCID, "OV-LNe")
	h.processTicks(25)
	if q.cook(p) != cookHeard || q.scenes[p] != nil {
		t.Fatalf("cook heard %d scene %v", q.cook(p), q.scenes[p])
	}
	// Dig claim near the dig tile.
	p.SetLocation(corsairDigTile)
	dig := &plugins.CanUseItemEvent{Player: p, ItemID: corsairSpadeItemID, Option: "Dig"}
	q.claimDig(dig)
	if dig.Allow == nil || *dig.Allow {
		t.Fatal("dig not claimed")
	}
	q.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: gnocciNPCID,
		Option: "Search for the possessed doll and face the consequences.",
	})
	h.processTicks(2)
	if q.cook(p) != cookDug || q.dolls[p] == nil {
		t.Fatalf("cook dug %d doll %v", q.cook(p), q.dolls[p])
	}
	h.processTicks(12)
	if q.dolls[p] != nil {
		t.Fatal("doll not removed")
	}
	corsairLine(q, p, gnocciNPCID, "Clockwork? Oh, that explains it.")
	if q.cook(p) != cookTold || !q.crewResolved(p) ||
		session.varbitStat[corsairVarbitProgress] != 20 {
		t.Fatalf("cook told %d wire %d", q.cook(p), session.varbitStat[corsairVarbitProgress])
	}
	// Journal strikes the three crew lines.
	journal := q.journal(p, q.quest, corsairStageInvestigating, nil)
	if !strings.Contains(journal[4], "<str>") || !strings.Contains(journal[6], "<str>") {
		t.Fatalf("journal crew lines %v", journal)
	}
}

func TestCorsairTraitorToCompletion(t *testing.T) {
	h := newHarness(t)
	q := h.rt.corsair
	p, session := newTestPlayer("corsairtraitor")
	q.quest.SetStage(p, corsairStageInvestigating)
	q.setThief(p, thiefTold)
	q.setCabinboy(p, cabinboyTold)
	q.setCook(p, cookTold)
	p.Inventory().Adds(tinderboxItemID, 1)

	corsairLine(q, p, captainTockPostNPCID, "Arrr, I don't rightly know. It began after dinner.")
	if q.quest.GetStage(p) != corsairStageTraitorKnown ||
		session.varbitStat[corsairVarbitProgress] != 25 {
		t.Fatalf("traitor known %d wire %d", q.quest.GetStage(p), session.varbitStat[corsairVarbitProgress])
	}
	corsairLine(q, p, gnocciNPCID, "Anyway I didn't dare try to fish that day.")
	if q.quest.GetStage(p) != corsairStageTraitorKnown ||
		session.varbitStat[corsairVarbitProgress] != 30 {
		t.Fatalf("gnocci flag stage %d wire %d", q.quest.GetStage(p), session.varbitStat[corsairVarbitProgress])
	}
	corsairLine(q, p, arsenNPCID, "My brother, Francois, says the Captain may dismiss him.")
	if q.quest.GetStage(p) != corsairStageFiringKnown {
		t.Fatalf("firing known %d", q.quest.GetStage(p))
	}
	// Feather on Ithoi claims.
	ithoi := game.NewNPC(ithoiNPCID, corsairIthoiTile)
	use := &plugins.PluginItemOnNpcEvent{Player: p, Target: ithoi, ItemID: corsairFeatherItemID}
	q.handleItemOnNpc(use)
	if !use.Handled {
		t.Fatal("feather on ithoi not claimed")
	}
	corsairLine(q, p, ithoiNPCID, "Arrr! Too clever ye be, land-lubber.")
	if q.quest.GetStage(p) != corsairStageConfessed {
		t.Fatalf("confessed %d", q.quest.GetStage(p))
	}
	// Driftwood before the proof plan: transcript, no scene.
	light := &plugins.ItemOnObjectEvent{Player: p, ItemID: tinderboxItemID, ObjectID: driftwoodParentID}
	q.handleItemOnObject(light)
	if !light.Handled || q.scenes[p] != nil {
		t.Fatal("early driftwood light mishandled")
	}
	corsairLine(q, p, ithoiNPCID, "The Corsairs all think I'm sick too, see.")
	if session.varbitStat[corsairVarbitProgress] != 45 {
		t.Fatalf("proof wire %d", session.varbitStat[corsairVarbitProgress])
	}
	// Light it: fire scene proves him.
	p.SetLocation(game.Location{X: 2529, Y: 2838, Z: 0})
	light = &plugins.ItemOnObjectEvent{Player: p, ItemID: tinderboxItemID, ObjectID: driftwoodObjectID}
	q.handleItemOnObject(light)
	h.processTicks(3)
	if q.scenes[p] == nil || q.scenes[p].kind != "fire" ||
		session.varbitStat[corsairVarbitProgress] != 49 {
		t.Fatalf("fire scene %v wire %d", q.scenes[p], session.varbitStat[corsairVarbitProgress])
	}
	h.processTicks(40)
	if q.quest.GetStage(p) != corsairStageProved || q.scenes[p] != nil {
		t.Fatalf("proved %d scene %v", q.quest.GetStage(p), q.scenes[p])
	}
	if p.Location() != (game.Location{X: 2529, Y: 2838, Z: 0}) {
		t.Fatalf("fire return tile %v", p.Location())
	}
	// Wet driftwood now refuses.
	wet := &plugins.ItemOnObjectEvent{Player: p, ItemID: tinderboxItemID, ObjectID: wetDriftwoodID}
	q.handleItemOnObject(wet)
	if !wet.Handled || !session.hasMessage("The driftwood is too wet to light.") {
		t.Fatal("wet driftwood not refused")
	}
	// Kill order, hut fight, death, completion.
	corsairLine(q, p, captainTockPostNPCID, "Arrr! So he was never sick at all!")
	if q.quest.GetStage(p) != corsairStageKillOrder {
		t.Fatalf("kill order %d", q.quest.GetStage(p))
	}
	if got := corsairVariantOf(q, p, ithoiNPCID, corsairIthoiTile); got != "" {
		t.Fatalf("ithoi kill-order variant = %q", got)
	}
	p.SetLocation(game.Location{X: 2529, Y: 2837, Z: 1})
	q.processHut(p)
	fight := q.fights[p]
	if fight == nil || fight.npc.ContentID() != ithoiFightNPCID ||
		p.PrivateArea() != fight.arena {
		t.Fatalf("hut fight %v", fight)
	}
	q.ithoiDying(&plugins.NpcBeforeDeathEvent{NPC: fight.npc})
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: fight.npc, NpcID: ithoiFightNPCID})
	if q.quest.GetStage(p) != corsairStageKilled || q.fights[p] != nil {
		t.Fatalf("killed %d fights %v", q.quest.GetStage(p), q.fights[p])
	}
	// Yusuf's bank still closed before completion.
	if !q.useYusufBank(&plugins.NpcInteractionEvent{Player: p}) || game.BankIsOpen(p) {
		t.Fatal("bank opened before completion")
	}
	corsairAction(q, p, captainTockPostNPCID, corsairActionComplete)
	if !q.quest.IsComplete(p) || session.varbitStat[corsairVarbitProgress] != 60 {
		t.Fatalf("complete stage %d wire %d", q.quest.GetStage(p), session.varbitStat[corsairVarbitProgress])
	}
	if len(session.jingles) == 0 || session.jingles[len(session.jingles)-1] != corsairJingle {
		t.Fatalf("jingle %v", session.jingles)
	}
	if shieldAttr(p, questPointsAttribute) != 2 {
		t.Fatalf("quest points %d", shieldAttr(p, questPointsAttribute))
	}
	// Bank and dock flips after completion.
	if !q.useYusufBank(&plugins.NpcInteractionEvent{Player: p}) || !game.BankIsOpen(p) {
		t.Fatal("bank not opened after completion")
	}
	if got := corsairVariantOf(q, p, colinPostNPCID, corsairRimmingtonTile); got != "after-the-corsair-curse-rimmington" {
		t.Fatalf("colin post rimmington = %q", got)
	}
	q.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: colinPostNPCID, Option: "Yes please.",
	})
	if p.Location() != corsairCoveLanding {
		t.Fatalf("colin sail to cove %v", p.Location())
	}
}

type corsairFakeSpell struct{ maxHit int }

func (s *corsairFakeSpell) SpellID() int                    { return 1158 }
func (s *corsairFakeSpell) MaximumHit() int                 { return s.maxHit }
func (s *corsairFakeSpell) BaseExperience() int             { return 0 }
func (s *corsairFakeSpell) SplashExperience() int           { return 0 }
func (s *corsairFakeSpell) AttackSpeed() int                { return 0 }
func (s *corsairFakeSpell) HitDelay() int                   { return -1 }
func (s *corsairFakeSpell) CanCast(*game.Player, bool) bool { return true }
func (s *corsairFakeSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s *corsairFakeSpell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s *corsairFakeSpell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s *corsairFakeSpell) SpellRadius() int                                 { return 0 }

func TestCorsairIthoiSpellsAndObjects(t *testing.T) {
	h := newHarness(t)
	q := h.rt.corsair
	p, session := newTestPlayer("corsairspells")

	// Strike cap and Curse drain.
	fire := &ithoiSpell{CombatSpell: &corsairFakeSpell{maxHit: 8}, index: 3, projectile: 100}
	if fire.MaximumHit() != 6 {
		t.Fatalf("fire cap %d", fire.MaximumHit())
	}
	wind := &ithoiSpell{CombatSpell: &corsairFakeSpell{maxHit: 2}, index: 0, projectile: 91}
	if wind.MaximumHit() != 2 {
		t.Fatalf("wind max %d", wind.MaximumHit())
	}
	curse := &ithoiSpell{CombatSpell: &corsairFakeSpell{maxHit: 0}, index: 4, projectile: 109}
	p.Skills().SetLevel(game.SkillDefence, 40)
	npc := game.NewNPC(ithoiFightNPCID, corsairIthoiTile)
	_ = p.GetCombat()
	_ = npc.GetCombat()
	curse.FinishCast(&npc.Mobile, &p.Mobile, true, 0)
	if p.Skills().CurrentLevel(game.SkillDefence) != 38 ||
		!session.hasMessage("You feel weakened.") {
		t.Fatalf("curse drain %d messages %v", p.Skills().CurrentLevel(game.SkillDefence), session.messages)
	}
	// Below full Defence the drain does not re-apply.
	curse.FinishCast(&npc.Mobile, &p.Mobile, true, 0)
	if p.Skills().CurrentLevel(game.SkillDefence) != 38 {
		t.Fatalf("curse re-drain %d", p.Skills().CurrentLevel(game.SkillDefence))
	}
	// Method: speed 5, Curse hits zeroed.
	method := newIthoiCombat()
	if method.AttackSpeed(&npc.Mobile) != 5 || method.Type() != game.CombatTypeMagic {
		t.Fatal("ithoi method speed/type")
	}
	npc.GetCombat().SetCastSpell(curse)
	hits := method.Hits(&npc.Mobile, &p.Mobile)
	for _, hit := range hits {
		if hit.TotalDamage() != 0 {
			t.Fatalf("curse hit damage %d", hit.TotalDamage())
		}
	}
	method.Finished(&npc.Mobile, &p.Mobile)
	if npc.GetCombat().CastSpell() != nil {
		t.Fatal("finished did not clear spell")
	}

	// Object takes and climbs.
	obj := &plugins.ObjectInteractionEvent{Player: p, ObjectID: spadeObjectID}
	q.handleObjectInteraction(obj)
	obj = &plugins.ObjectInteractionEvent{Player: p, ObjectID: tinderboxObjectID}
	q.handleObjectInteraction(obj)
	if !idesHeld(p, corsairSpadeItemID) || !idesHeld(p, tinderboxItemID) {
		t.Fatal("spade/tinderbox take failed")
	}
	p.SetLocation(game.Location{X: 2523, Y: 2862, Z: 0})
	obj = &plugins.ObjectInteractionEvent{Player: p, ObjectID: dungeonHoleObjectID}
	q.handleObjectInteraction(obj)
	h.processTicks(2)
	if p.Location() != (game.Location{X: 2012, Y: 9006, Z: 1}) {
		t.Fatalf("vine enter %v", p.Location())
	}
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: vineLadderObjectID}
	q.claimClimb(claim)
	h.processTicks(2)
	if !claim.Handled || p.Location() != (game.Location{X: 2523, Y: 2862, Z: 0}) {
		t.Fatalf("vine leave handled %v loc %v", claim.Handled, p.Location())
	}
	obj = &plugins.ObjectInteractionEvent{Player: p, ObjectID: ogreCaveObjectID}
	q.handleObjectInteraction(obj)
	if p.Location() != corsairDungeonLanding {
		t.Fatalf("ogre cave %v", p.Location())
	}
	// Hut stairs claim emits the one-way climb.
	stairs := game.NewGameObject(hutStairsObjectID, game.Location{X: 2531, Y: 2833, Z: 0}, 10, 0, nil)
	claim = &ladders.ClimbClaimEvent{Player: p, ObjectID: hutStairsObjectID, Object: stairs}
	q.claimClimb(claim)
	if !claim.Handled {
		t.Fatal("stairs not claimed")
	}

	// Login progress + logout cleanup.
	q.quest.SetStage(p, corsairStageInvestigating)
	q.setCabinboy(p, cabinboyHeard)
	q.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if session.varbitStat[corsairVarbitCabinboy] != cabinboyHeard ||
		session.varbitStat[corsairVarbitProgress] != 15 {
		t.Fatalf("login varbits cabinboy %d progress %d",
			session.varbitStat[corsairVarbitCabinboy], session.varbitStat[corsairVarbitProgress])
	}
	q.beginScene(p, "colin", game.Location{X: 2528, Y: 2841, Z: 1}, colin2NPCID)
	q.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if q.scenes[p] != nil {
		t.Fatal("logout did not end scene")
	}
}
