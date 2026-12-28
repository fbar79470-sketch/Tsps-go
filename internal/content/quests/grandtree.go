package quests

import (
	"strings"

	"osrs-go-server/internal/content/gnomegliders"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Grand Tree (GrandTree.Quest.js 1,032 lines +
// grandtree/Demon.GrandTree.js 123). Words come from the
// "The Grand Tree" transcript page; this file supplies the
// variant selector for Narnode, Hazelmere, Glough,
// Charlie, Anita, the foreman, the shipyard worker, Femi,
// Errdo, the guards and the jogres, the prose-condition
// answers, the start hook, the foundations/shipyard/
// prison interactions, the twig pillars and trapdoor, and
// the black-demon scene that gates the Daconia rock.
//
// Stages (varp 150, tens): 10 started, 20 told Hazelmere,
// 30 relayed, 40 told Glough, 50 found prisoner, 60 spoke
// prisoner, 70 found journal, 80 released, 90 lumber
// order, 100 Charlie clue, 110 invasion plans, 120 twigs,
// 130 trapdoor, 140 demon defeated, 150 searching Daconia,
// 160 complete.
//
// Named gaps: the prison-release and shipyard-gate walks
// step tile by tile through the movement queue where TS
// glides with ObstacleRunner (the agility runner is
// package-private); pillar twig letters display as ground
// items without the upstream telegrab denial (no content
// seam for registerLocation's telegrab flag).

const (
	gtPage = "The Grand Tree"
	gtVarp = 150

	gtStageStarted          = 10
	gtStageToldHazelmere    = 20
	gtStageRelayed          = 30
	gtStageToldGlough       = 40
	gtStageFoundPrisoner    = 50
	gtStageSpokePrisoner    = 60
	gtStageFoundJournal     = 70
	gtStageReleased         = 80
	gtStageLumberOrder      = 90
	gtStageCharlieClue      = 100
	gtStageInvasionPlans    = 110
	gtStageTwigs            = 120
	gtStageTrapdoor         = 130
	gtStageDemonDefeated    = 140
	gtStageSearchingDaconia = 150
	gtStageComplete         = 160

	gtPillarsAttr  = "grand-tree:pillars-placed"
	gtPasswordAttr = "grand-tree:shipyard-password"
	gtRootsAttr    = "grand-tree:roots-searched"
	gtFemiAttr     = "grand-tree:femi-helped"
	gtStartHook    = "quest:the-grand-tree:start"

	gtCupboardClosed    = 2434
	gtCupboardOpen      = 2435
	gtChestClosed       = 2436
	gtWatchtowerTree    = 2447
	gtTrapdoorMap       = 2444
	gtTrapdoorOpen      = 26243
	gtCaveLadder        = 17028
	gtShipyardGateSouth = 2438
	gtShipyardGateNorth = 2439
	gtPrisonDoor        = 3367
	gtFemiFare          = 1000
	gtWatchtowerAgility = 25
	gtGloughPassword    = "KaLuMin"

	barkSampleItemID       = 783
	translationBookItemID  = 784
	gloughsJournalItemID   = 785
	hazelmeresScrollItemID = 786
	lumberOrderItemID      = 787
	gloughsKeyItemID       = 788
	daconiaRockItemID      = 793
	invasionPlansItemID    = 794
)

var (
	gtTwigs              = []int{789, 790, 791, 792}
	gtPillars            = []int{2440, 2441, 2442, 2443}
	gtRoots              = []int{1985, 1986}
	gtPillarIndex        = map[int]int{2440: 0, 2441: 1, 2442: 2, 2443: 3}
	gtWatchtowerTop      = game.Location{X: 2485, Y: 3465, Z: 2}
	gtTrapdoorAt         = game.Location{X: 2487, Y: 3464, Z: 2}
	gtCaveLanding        = game.Location{X: 2492, Y: 9863, Z: 0}
	gtCaveLadderAt       = game.Location{X: 2492, Y: 9864, Z: 0}
	gtShipyardOffice     = game.Location{X: 2954, Y: 3025, Z: 0}
	gtOfficeForemanAt    = game.Location{X: 2954, Y: 3024, Z: 0}
	gtShipyardCrash      = game.Location{X: 2924, Y: 3055, Z: 0}
	gtStrongholdInside   = game.Location{X: 2466, Y: 3495, Z: 0}
	gtFoundationsReturn  = game.Location{X: 2464, Y: 3497, Z: 0}
	gtFoundationsLanding = game.Location{X: 2464, Y: 9896, Z: 0}
	gtCell               = game.Location{X: 2464, Y: 3496, Z: 3}
	gtRelease            = game.Location{X: 2465, Y: 3496, Z: 3}
	gtPrisonKing         = game.Location{X: 2466, Y: 3496, Z: 3}

	narnodeIDs   = map[int]bool{8019: true, 8020: true}
	hazelmereIDs = map[int]bool{1422: true, 4647: true}
	gloughIDs    = map[int]bool{1425: true, 2061: true, 7100: true, 7115: true}
	gtErrdoIDs   = map[int]bool{
		6088: true, 6091: true, 10467: true, 10468: true, 10469: true,
		10470: true, 10471: true, 10472: true, 10473: true,
	}
	gtGuardIDs      = map[int]bool{6081: true, 6082: true}
	gtJogreIDs      = map[int]bool{2094: true, 2234: true}
	gtPasswordParts = map[string]bool{
		"Ka": true, "Ko": true, "Ke": true,
		"Lo": true, "Lu": true, "Le": true,
		"Mon": true, "Min": true, "Men": true,
	}
)

const (
	charlieNPC          = 1428
	anitaNPC            = 7156
	anita2NPC           = 7157
	foremanNPC          = 1429
	shipyardWorkerNPC   = 1430
	shipyardAttackerNPC = 5457
	femiNPC             = 1431
	gtDemonNPC          = 1432
)

// grandTree is the quest content state.
type grandTree struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	demon  *gtDemonScene

	officeForemen map[*game.Player]*game.NPC
	attackers     map[*game.Player]*game.NPC
}

func (g *grandTree) stage(p *game.Player) int { return g.quest.GetStage(p) }

func (g *grandTree) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= gtStageComplete:
		return []string{
			"<str>I exposed Glough and saved the Grand Tree.</str>",
			"<str>The gnome gliders and spirit trees are open to me.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= gtStageSearchingDaconia:
		return []string{"I should search the <col=800000>roots</col> for a Daconia rock."}
	case stage >= gtStageDemonDefeated:
		return []string{"I should report back to <col=800000>King Narnode</col>."}
	case stage >= gtStageTrapdoor:
		return []string{"Glough's trapdoor is open. Something waits below."}
	case stage >= gtStageTwigs:
		return []string{"I should place the four twigs in the <col=800000>pillars</col>."}
	case stage >= gtStageInvasionPlans:
		return []string{"I should show the invasion plans to <col=800000>King Narnode</col>."}
	case stage >= gtStageCharlieClue:
		return []string{"<col=800000>Anita</col> may have a key to Glough's chest."}
	case stage >= gtStageLumberOrder:
		return []string{"I should take the lumber order to <col=800000>Charlie</col>."}
	case stage >= gtStageReleased:
		return []string{"I need the <col=800000>lumber order</col> from the shipyard foreman."}
	case stage >= gtStageFoundJournal:
		return []string{"I have Glough's journal. I should show <col=800000>King Narnode</col>."}
	case stage >= gtStageSpokePrisoner:
		return []string{"I should search <col=800000>Glough's cupboard</col>."}
	case stage >= gtStageFoundPrisoner:
		return []string{"I should speak to the prisoner, <col=800000>Charlie</col>."}
	case stage >= gtStageToldGlough:
		return []string{"The king wants me to check on the prisoner."}
	case stage >= gtStageRelayed:
		return []string{"I should tell <col=800000>Glough</col> what Hazelmere said."}
	case stage >= gtStageToldHazelmere:
		return []string{"I should relay Hazelmere's words to <col=800000>King Narnode</col>."}
	case stage >= gtStageStarted:
		return []string{"I should take the bark sample to <col=800000>Hazelmere</col>."}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>King Narnode Shareen</col>",
			"in the Tree Gnome Stronghold.",
		}
	}
}

func (g *grandTree) grantMissing(p *game.Player, itemID int) {
	if !p81Has(p, itemID, 1) {
		p81Give(p, itemID, 1)
	}
}

func (g *grandTree) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || !narnodeIDs[event.NPCID] || event.Hook != gtStartHook {
		return
	}
	p := event.Player
	if g.stage(p) >= gtStageStarted {
		return
	}
	g.quest.SetStage(p, gtStageStarted)
	g.grantMissing(p, barkSampleItemID)
	g.grantMissing(p, translationBookItemID)
}

func gtNarnodeVariant(p *game.Player, stage int) string {
	switch {
	case stage >= gtStageSearchingDaconia:
		if p81Has(p, daconiaRockItemID, 1) {
			return "returning-the-daconia-rock"
		}
		return "returning-the-daconia-rock-talking-to-king-narnode-without-the-daconia-rock"
	case stage >= gtStageDemonDefeated:
		return "returning-the-daconia-rock-talking-to-king-narnode-before-he-sends-you-to-get-the-daconia-rock"
	case stage >= gtStageTwigs:
		return "gloughs-journal-talking-to-king-narnode-after-getting-the-twigs"
	case stage >= gtStageInvasionPlans:
		return "gloughs-journal-talking-to-king-narnode-after-finding-the-invasion-plans"
	case stage >= gtStageCharlieClue:
		return "gloughs-journal-talking-to-king-narnode-after-talking-to-charlie-about-the-lumber-order"
	case stage >= gtStageLumberOrder:
		return "gloughs-journal-talking-to-king-narnode-after-getting-the-lumber-order"
	case stage >= gtStageReleased:
		return "gloughs-journal-talking-to-king-narnode-after-being-released-from-prison"
	case stage >= gtStageFoundJournal:
		return "gloughs-journal-talking-to-king-narnode-after-finding-gloughs-journal"
	case stage >= gtStageSpokePrisoner:
		return "gloughs-journal-talking-to-king-narnode-after-talking-to-charlie"
	case stage >= gtStageFoundPrisoner:
		return "gloughs-journal-talking-to-king-narnode-after-finding-charlie"
	case stage >= gtStageToldGlough:
		return "the-dying-tree-talking-to-king-narnode-after-talking-to-glough"
	case stage >= gtStageRelayed:
		return "the-dying-tree-talking-to-king-narnode-after-talking-to-hazelmere"
	case stage >= gtStageToldHazelmere:
		return "the-dying-tree-talking-to-king-narnode-after-hazelmere-gives-you-the-scroll"
	case stage >= gtStageStarted:
		return "the-dying-tree-talking-to-king-narnode-after-starting-the-quest"
	default:
		return "the-dying-tree"
	}
}

func gtHazelmereVariant(p *game.Player, stage int) string {
	switch {
	case stage >= gtStageRelayed:
		return "the-dying-tree-talking-to-hazelmere-afterwards"
	case stage >= gtStageToldHazelmere:
		return "the-dying-tree-talking-to-hazelmere-after-he-gives-you-the-scroll"
	case stage >= gtStageStarted:
		if p81Has(p, barkSampleItemID, 1) {
			return "the-dying-tree-talking-to-hazelmere"
		}
		return "the-dying-tree-talking-to-hazelmere-without-the-bark-sample"
	default:
		return ""
	}
}

func (g *grandTree) gloughVariant(p *game.Player, stage int) string {
	if stage >= gtStageComplete {
		if g.rt.monkeyMadness != nil && g.rt.monkeyMadness.stage(p) >= mmStageStarted {
			return ""
		}
		return "after-the-completion-of-the-grand-tree"
	}
	switch {
	case stage >= gtStageTwigs:
		return "gloughs-journal-talking-to-glough-after-getting-the-twigs"
	case stage >= gtStageInvasionPlans:
		return "gloughs-journal-talking-to-glough-after-finding-the-invasion-plans"
	case stage >= gtStageCharlieClue:
		return "gloughs-journal-talking-to-glough-after-talking-to-charlie-about-the-lumber-order"
	case stage >= gtStageLumberOrder:
		return "gloughs-journal-talking-to-glough-after-getting-the-lumber-order"
	case stage >= gtStageReleased:
		return "gloughs-journal-talking-to-glough-after-being-released-from-prison"
	case stage >= gtStageFoundJournal:
		return "gloughs-journal-talking-to-glough-after-finding-gloughs-journal"
	case stage >= gtStageSpokePrisoner:
		return "gloughs-journal-talking-to-glough-after-talking-to-charlie"
	case stage >= gtStageFoundPrisoner:
		return "gloughs-journal-talking-to-glough-after-finding-charlie"
	case stage >= gtStageToldGlough:
		return "the-dying-tree-talking-to-glough-after-talking-to-hazelmere"
	case stage >= gtStageRelayed:
		return "the-dying-tree-talking-to-glough"
	case stage >= gtStageStarted:
		return "the-dying-tree-talking-to-glough-before-talking-to-hazelmere"
	default:
		return "the-dying-tree-talking-to-glough-before-starting-the-grand-tree"
	}
}

func gtCharlieVariant(stage int) string {
	switch {
	case stage >= gtStageCharlieClue:
		return "gloughs-journal-talking-to-charlie-after-talking-to-him-about-the-lumber-order"
	case stage >= gtStageLumberOrder:
		return "gloughs-journal-talking-to-charlie-with-the-lumber-order"
	case stage >= gtStageReleased:
		return "gloughs-journal-talking-to-charlie-after-being-released-from-prison"
	case stage >= gtStageFoundJournal:
		return "gloughs-journal-talking-to-charlie-after-finding-gloughs-journal"
	case stage >= gtStageSpokePrisoner:
		return "gloughs-journal-talking-to-charlie-again"
	case stage >= gtStageFoundPrisoner:
		return "gloughs-journal-talking-to-charlie"
	case stage >= gtStageToldGlough:
		return "gloughs-journal-finding-charlie"
	default:
		return ""
	}
}

func gtAnitaVariant(stage int) string {
	switch {
	case stage >= gtStageInvasionPlans:
		return "gloughs-journal-talking-to-anita-after-finding-the-invasion-plans"
	case stage >= gtStageCharlieClue:
		return "gloughs-journal-talking-to-anita"
	case stage >= gtStageLumberOrder:
		return "gloughs-journal-talking-to-anita-before-talking-to-charlie-about-the-lumber-order"
	default:
		return ""
	}
}

func gtForemanVariant(stage int) string {
	switch {
	case stage >= gtStageLumberOrder:
		return "gloughs-journal-talking-to-the-foreman-after-getting-the-lumber-order"
	case stage >= gtStageReleased:
		return "gloughs-journal-talking-to-the-foreman"
	default:
		return ""
	}
}

func (g *grandTree) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, npcID := ctx.Player, ctx.NpcID
	stage := g.stage(p)
	switch {
	case narnodeIDs[npcID]:
		// Once complete, Narnode belongs to Monkey
		// Madness I (its selector answers next).
		if stage >= gtStageComplete {
			return nil
		}
		return p81Variant(gtPage, gtNarnodeVariant(p, stage))
	case hazelmereIDs[npcID]:
		if variant := gtHazelmereVariant(p, stage); variant != "" {
			return p81Variant(gtPage, variant)
		}
		return nil
	case gloughIDs[npcID]:
		variant := g.gloughVariant(p, stage)
		if variant == "" {
			return nil
		}
		if stage >= gtStageComplete {
			return p81Variant("Glough", variant)
		}
		return p81Variant(gtPage, variant)
	case npcID == charlieNPC:
		if variant := gtCharlieVariant(stage); variant != "" {
			return p81Variant(gtPage, variant)
		}
		return nil
	case npcID == anitaNPC || npcID == anita2NPC:
		if variant := gtAnitaVariant(stage); variant != "" {
			return p81Variant(gtPage, variant)
		}
		return nil
	case npcID == foremanNPC:
		if g.rt.monkeyMadness != nil && g.rt.monkeyMadness.stage(p) >= mmStageStarted {
			return nil
		}
		if variant := gtForemanVariant(stage); variant != "" {
			return p81Variant(gtPage, variant)
		}
		return nil
	case npcID == shipyardWorkerNPC:
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			return p81Variant(gtPage, "gloughs-journal-talking-to-a-shipyard-worker")
		}
		return nil
	case npcID == femiNPC:
		if stage == 0 {
			return p81Variant("Femi",
				"attemping-to-enter-the-tree-gnome-stronghold-for-the-first-time")
		}
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			return p81Variant(gtPage, "gloughs-journal-talking-to-femi")
		}
		return nil
	case gtErrdoIDs[npcID]:
		if stage >= gtStageReleased && stage < gtStageLumberOrder &&
			p.Location().Z == 3 {
			return p81Variant(gtPage, "gloughs-journal-talking-to-captain-errdo")
		}
		return nil
	case gtGuardIDs[npcID]:
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			return p81Variant(gtPage, "gloughs-journal-talking-to-a-gnome-guard")
		}
		return nil
	case gtJogreIDs[npcID]:
		if stage >= gtStageStarted && stage < gtStageComplete {
			return p81Variant(gtPage, "the-dying-tree-talking-to-a-jogre")
		}
		return nil
	}
	return nil
}

func (g *grandTree) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "below level 50 combat"):
		return p81Answer(p.Skills().CombatLevel() < 50)
	case strings.Contains(text, "lost bark sample"):
		return p81Answer(!p81Has(p, barkSampleItemID, 1))
	case strings.Contains(text, "lost translation book"):
		return p81Answer(!p81Has(p, translationBookItemID, 1))
	case strings.Contains(text, "lost twigs"):
		for _, twig := range gtTwigs {
			if !p81Has(p, twig, 1) {
				return p81Answer(true)
			}
		}
		return p81Answer(false)
	case strings.Contains(text, "inventory space for twigs"):
		missing := 0
		for _, twig := range gtTwigs {
			if !p81Has(p, twig, 1) {
				missing++
			}
		}
		return p81Answer(p81FreeSlots(p) >= missing)
	case strings.Contains(text, "translation quiz"):
		// The king's quiz answers are staged: the correct
		// branch always plays, the wrong one never does.
		return p81Answer(strings.Contains(text, "correct"))
	}
	return nil
}

func (g *grandTree) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	stage := g.stage(p)
	advance := func(from, to int) {
		if stage == from {
			g.quest.SetStage(p, to)
		}
	}
	switch {
	case narnodeIDs[npcID] && strings.HasPrefix(text, "OK! I'll be back soon."):
		advance(gtStageToldHazelmere, gtStageRelayed)
	case gloughIDs[npcID] && text == "Your type can't be trusted!":
		advance(gtStageRelayed, gtStageToldGlough)
	case narnodeIDs[npcID] && strings.HasPrefix(text, "Certainly. He's on the top level"):
		advance(gtStageToldGlough, gtStageFoundPrisoner)
	case npcID == charlieNPC && text == "Good luck!":
		advance(gtStageFoundPrisoner, gtStageSpokePrisoner)
	case npcID == charlieNPC && text == "Okay, I'll see what I can find.":
		if stage == gtStageLumberOrder {
			p81Delete(p, lumberOrderItemID, p.Inventory().GetAmount(lumberOrderItemID))
			g.quest.SetStage(p, gtStageCharlieClue)
		}
	case narnodeIDs[npcID] && strings.HasPrefix(text, "A reward will have to wait though"):
		advance(gtStageDemonDefeated, gtStageSearchingDaconia)
	case npcID == shipyardWorkerNPC &&
		strings.HasPrefix(text, "Sorry to have kept you."):
		if password, _ := p.GetAttribute(gtPasswordAttr).(string); password != gtGloughPassword {
			event.Text = "You have no idea!"
		}
	case npcID == foremanNPC && text == "The player is attacked by the Foreman.":
		if office := g.officeForemen[p]; office != nil && office.IsRegistered() {
			if combat := office.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
	}
}

func (g *grandTree) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != shipyardWorkerNPC || !gtPasswordParts[event.Option] {
		return
	}
	p := event.Player
	current, _ := p.GetAttribute(gtPasswordAttr).(string)
	if len(current) >= 6 {
		current = ""
	}
	p.SetAttribute(gtPasswordAttr, current+event.Option)
}

// crossShipyardGate walks the player through the gate row.
func (g *grandTree) crossShipyardGate(p *game.Player) {
	at := p.Location()
	target := game.Location{X: at.X + 2, Y: at.Y, Z: at.Z}
	if at.X >= 2945 {
		target.X = at.X - 2
	}
	p81WalkTo(p, target, nil)
}

func (g *grandTree) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stepID := event.Player, event.StepID
	stage := g.stage(p)
	switch stepID {
	case "2lKQYT": // Hazelmere's scroll
		if stage == gtStageStarted && p81Has(p, barkSampleItemID, 1) {
			p81Delete(p, barkSampleItemID, 1)
			g.grantMissing(p, hazelmeresScrollItemID)
			g.quest.SetStage(p, gtStageToldHazelmere)
		}
	case "Sa6sOu", "g1AfH0": // replacement bark
		if stage == gtStageStarted {
			g.grantMissing(p, barkSampleItemID)
		}
	case "4e6OhA": // replacement translation book
		g.grantMissing(p, translationBookItemID)
	case "r6XvDD": // replacement scroll
		if stage >= gtStageToldHazelmere && stage < gtStageRelayed {
			g.grantMissing(p, hazelmeresScrollItemID)
		}
	case "WguHnH": // into the foundations
		p81Move(p, gtFoundationsLanding)
	case "4N-LXD", "Ad8Cjj": // back out of the foundations
		p81Move(p, gtFoundationsReturn)
	case "pkr5F6": // arrested
		if stage >= gtStageFoundJournal && stage < gtStageReleased {
			p81Move(p, gtCell)
		}
	case "cAaPZv": // the king visits the cell
		if stage >= gtStageFoundJournal && stage < gtStageReleased {
			p81Move(p, gtPrisonKing)
		}
	case "GdAMEV": // released: out through the prison door
		if stage >= gtStageFoundJournal && stage < gtStageReleased {
			p81Move(p, gtRelease)
			g.quest.SetStage(p, gtStageReleased)
			event.After = func() {
				g.rt.startTranscript(p, 8019, gtPage,
					"gloughs-journal-being-released-from-prison", nil)
			}
		}
	case "ucBYLo": // Errdo's glider escape
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			p81Move(p, gtShipyardCrash)
		}
	case "6QWAFm": // Femi sneaks you in, unpaid
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			p81Move(p, gtStrongholdInside)
		}
	case "Op5eXj": // Femi's fare
		if stage >= gtStageReleased && stage < gtStageLumberOrder &&
			p81Has(p, coinsItemID, gtFemiFare) {
			p81Delete(p, coinsItemID, gtFemiFare)
			p.SetAttribute(gtFemiAttr, true)
			p81Move(p, gtStrongholdInside)
		}
	case "CDM9ud": // correct password: through the gate
		g.crossShipyardGate(p)
	case "svX7Pp": // wrong password: the worker attacks
		attacker := p81SpawnOwner(g.api, shipyardAttackerNPC, p.Location(), p)
		if attacker != nil {
			g.attackers[p] = attacker
			if combat := attacker.GetCombat(); combat != nil {
				combat.Attack(&p.Mobile)
			}
		}
	case "eQHe7h": // into the foreman's office
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			if old := g.officeForemen[p]; old != nil {
				g.api.RemoveNpc(old)
			}
			g.officeForemen[p] = p81SpawnOwner(g.api, foremanNPC, gtOfficeForemanAt, p)
			p81Move(p, gtShipyardOffice)
		}
	case "TXgXt3": // the lumber order
		if stage >= gtStageReleased && stage < gtStageLumberOrder {
			if p.Inventory() != nil && p.Inventory().IsFull() {
				p.SendMessage("You don't have enough inventory space.")
				return
			}
			g.grantMissing(p, lumberOrderItemID)
			g.quest.SetStage(p, gtStageLumberOrder)
			if office := g.officeForemen[p]; office != nil {
				g.api.RemoveNpc(office)
				delete(g.officeForemen, p)
			}
		}
	case "XNT7yS": // Anita's key
		if stage >= gtStageCharlieClue && stage < gtStageInvasionPlans {
			g.grantMissing(p, gloughsKeyItemID)
		}
	case "QV47Iy", "xC2-c6": // the twigs
		if stage >= gtStageInvasionPlans && stage < gtStageTrapdoor {
			missing := 0
			for _, twig := range gtTwigs {
				if !p81Has(p, twig, 1) {
					missing++
				}
			}
			if p81FreeSlots(p) < missing {
				p.SendMessage("You don't have enough inventory space.")
				return
			}
			for _, twig := range gtTwigs {
				g.grantMissing(p, twig)
			}
			p81Delete(p, invasionPlansItemID, p.Inventory().GetAmount(invasionPlansItemID))
			if stage < gtStageTwigs {
				g.quest.SetStage(p, gtStageTwigs)
			}
		}
	case "PJWrB9": // complete
		if stage >= gtStageSearchingDaconia && !g.quest.IsComplete(p) &&
			p81Has(p, daconiaRockItemID, 1) {
			p81Delete(p, daconiaRockItemID, 1)
			g.quest.Complete(p, CompleteOptions{})
		}
	}
}

// claimGliderEscape claims Errdo's glider while the quest
// needs the crash landing (gnome-gliders:glider).
func (g *grandTree) claimGliderEscape(payload any) {
	event, ok := payload.(*gnomegliders.GliderRequestEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	stage := g.stage(p)
	if stage < gtStageReleased || stage >= gtStageLumberOrder {
		return
	}
	if !gtErrdoIDs[event.NpcID] || p.Location().Z != 3 {
		return
	}
	event.Handled = true
	g.rt.startTranscript(p, event.NpcID, gtPage,
		"gloughs-journal-talking-to-captain-errdo", nil)
}

func (g *grandTree) searchCupboard(p *game.Player) {
	stage := g.stage(p)
	switch {
	case p81Has(p, gloughsJournalItemID, 1) || stage >= gtStageFoundJournal:
		p.SendMessage("The cupboard is empty.")
	case stage < gtStageSpokePrisoner:
		p.SendMessage("You search the cupboard but find nothing.")
	case p.Inventory() != nil && p.Inventory().IsFull():
		p.SendMessage("You don't have enough inventory space.")
	default:
		p81Give(p, gloughsJournalItemID, 1)
		p.SendMessage("You've found Glough's Journal!")
		g.quest.SetStage(p, gtStageFoundJournal)
	}
}

func (g *grandTree) openChest(p *game.Player) {
	stage := g.stage(p)
	switch {
	case p81Has(p, invasionPlansItemID, 1):
		p.SendMessage("The chest is empty.")
	case stage >= gtStageInvasionPlans:
		if p.Inventory() != nil && p.Inventory().IsFull() {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p81Give(p, invasionPlansItemID, 1)
		p.SendMessage("You have found a scroll!")
	case stage < gtStageCharlieClue || !p81Has(p, gloughsKeyItemID, 1):
		p.SendMessage("The chest is locked.")
	case p.Inventory() != nil && p.Inventory().IsFull():
		p.SendMessage("You don't have enough inventory space.")
	default:
		p81Delete(p, gloughsKeyItemID, 1)
		p81Give(p, invasionPlansItemID, 1)
		p.SendMessage("You have found a scroll!")
		g.quest.SetStage(p, gtStageInvasionPlans)
	}
}

func (g *grandTree) searchRoots(p *game.Player) {
	stage := g.stage(p)
	if stage < gtStageSearchingDaconia || p81Has(p, daconiaRockItemID, 1) {
		p.SendMessage("You search the roots but find nothing.")
		return
	}
	searches := p81Attr(p, gtRootsAttr)
	p.SetAttribute(gtRootsAttr, searches+1)
	if searches == 0 {
		p.SendMessage("You search the roots but find nothing.")
		return
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p81Give(p, daconiaRockItemID, 1)
	p.SendMessage("You've found a Daconia rock!")
}

// placeTwig slots a twig into its pillar.
func (g *grandTree) placeTwig(event *plugins.ItemOnObjectEvent) bool {
	index, ok := gtPillarIndex[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	stage := g.stage(p)
	if stage < gtStageTwigs {
		return false
	}
	mask := p81Attr(p, gtPillarsAttr)
	if mask&(1<<index) != 0 {
		p.SendMessage("There is already a twig in this pillar.")
		return true
	}
	if event.ItemID != gtTwigs[index] {
		p.SendMessage("That twig doesn't fit this pillar.")
		return true
	}
	p81Delete(p, event.ItemID, 1)
	mask |= 1 << index
	p.SetAttribute(gtPillarsAttr, mask)
	at := event.Location
	if event.Object != nil {
		at = event.Object.Location()
	}
	p81Drop(p, event.ItemID, 1, at)
	if mask == 0b1111 && stage < gtStageTrapdoor {
		p.SendMessage("With a grinding of machinery, a trapdoor snaps open!")
		g.quest.SetStage(p, gtStageTrapdoor)
	}
	return true
}

func (g *grandTree) useTrapdoor(p *game.Player) {
	stage := g.stage(p)
	if stage == gtStageTrapdoor {
		g.demon.start(p)
		return
	}
	if stage > gtStageTrapdoor {
		p81Move(p, gtCaveLanding)
	}
}

func (g *grandTree) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p, objectID := event.Player, event.ObjectID
	option := p81OptionOf(event)
	switch {
	case (objectID == gtCupboardClosed || objectID == gtCupboardOpen) &&
		(option == "search" || option == "open"):
		g.searchCupboard(p)
		event.Handled = true
	case objectID == gtChestClosed && (option == "open" || option == "search"):
		g.openChest(p)
		event.Handled = true
	case objectID == gtWatchtowerTree && option == "climb":
		if p.Skills().CurrentLevel(game.SkillAgility) < gtWatchtowerAgility {
			p.SendMessage("You need an Agility level of 25 to climb this tree.")
		} else {
			p81Move(p, gtWatchtowerTop)
		}
		event.Handled = true
	case (objectID == gtTrapdoorMap || objectID == gtTrapdoorOpen) &&
		option == "climb-down" && event.Object != nil &&
		event.Object.Location() == gtTrapdoorAt:
		if g.stage(p) >= gtStageTrapdoor {
			g.useTrapdoor(p)
			event.Handled = true
		}
	case objectID == gtCaveLadder && option == "climb-up" &&
		event.Object != nil && event.Object.Location() == gtCaveLadderAt:
		p.SendMessage("The ladder is broken. You can't climb it.")
		event.Handled = true
	case (objectID == gtRoots[0] || objectID == gtRoots[1]) && option == "search":
		g.searchRoots(p)
		event.Handled = true
	case (objectID == gtShipyardGateSouth || objectID == gtShipyardGateNorth) &&
		option == "open":
		stage := g.stage(p)
		if stage >= gtStageReleased && stage < gtStageLumberOrder &&
			p.Location().X < 2945 {
			p.SetAttribute(gtPasswordAttr, "")
			g.rt.startTranscript(p, shipyardWorkerNPC, gtPage,
				"gloughs-journal-entering-the-shipyard", nil)
			event.Handled = true
		}
	}
}

func (g *grandTree) handleItemOnObject(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID == gtChestClosed && event.ItemID == gloughsKeyItemID {
		g.openChest(event.Player)
		return true
	}
	return g.placeTwig(event)
}

// claimTrapdoorClimb keeps the generic Ladders climb off
// Glough's trapdoor once the quest owns it.
func (g *grandTree) claimTrapdoorClimb(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.Object == nil {
		return
	}
	if (event.ObjectID != gtTrapdoorMap && event.ObjectID != gtTrapdoorOpen) ||
		event.Object.Location() != gtTrapdoorAt {
		return
	}
	if g.stage(event.Player) < gtStageTrapdoor {
		return
	}
	event.Handled = true
	g.useTrapdoor(event.Player)
}

func (g *grandTree) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != foremanNPC || event.NPC == nil {
		return
	}
	p := event.Killer
	if p == nil && len(event.Damagers) > 0 {
		p = event.Damagers[0]
	}
	if p == nil || g.officeForemen[p] != event.NPC {
		return
	}
	delete(g.officeForemen, p)
	stage := g.stage(p)
	if stage >= gtStageReleased && stage < gtStageLumberOrder {
		g.grantMissing(p, lumberOrderItemID)
		g.quest.SetStage(p, gtStageLumberOrder)
	}
}

func (g *grandTree) handleLogout(p *game.Player) {
	if office := g.officeForemen[p]; office != nil {
		g.api.RemoveNpc(office)
		delete(g.officeForemen, p)
	}
	if attacker := g.attackers[p]; attacker != nil {
		g.api.RemoveNpc(attacker)
		delete(g.attackers, p)
	}
	g.demon.clear(p)
}

func (g *grandTree) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	g.demon.resume(event.Player)
}

func registerGrandTree(rt *runtime, api *plugins.Api) *grandTree {
	g := &grandTree{
		rt: rt, api: api,
		scenes:        NewQuestScenes(api, SceneOptions{}),
		officeForemen: make(map[*game.Player]*game.NPC),
		attackers:     make(map[*game.Player]*game.NPC),
	}
	g.demon = newGtDemonScene(g)
	rt.grandTree = g
	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "grand_tree",
		Name:            "The Grand Tree",
		VarpID:          gtVarp,
		HasVarp:         true,
		StartedValue:    intPtr(gtStageStarted),
		CompletionValue: intPtr(gtStageComplete),
		QuestPoints:     5,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: 18400, Label: "Attack"},
			{SkillID: game.SkillAgility, Amount: 7900, Label: "Agility"},
			{SkillID: game.SkillMagic, Amount: 2150, Label: "Magic"},
		},
		RewardItemID:    intPtr(daconiaRockItemID),
		RewardItemLabel: "Access to the Grand Tree mine",
		OtherRewards:    []string{"Gnome gliders", "Spirit Tree travel"},
		BuildJournal:    g.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAttack, 18400)
			p.Skills().AddExperiences(game.SkillAgility, 7900)
			p.Skills().AddExperiences(game.SkillMagic, 2150)
		},
	})
	api.PersistAttribute(gtPillarsAttr, 0)
	api.PersistAttribute(gtPasswordAttr, "")
	api.PersistAttribute(gtRootsAttr, 0)
	api.PersistAttribute(gtFemiAttr, false)

	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", g.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", g.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnCustomEvent("gnome-gliders:glider", g.claimGliderEscape)
	api.OnCustomEvent("ladders:climb", g.claimTrapdoorClimb)
	api.OnObjectInteraction(g.handleObjectInteraction)
	api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
		if g.handleItemOnObject(event) {
			event.Handled = true
		}
	}, nil)
	api.OnNpcDeath(g.handleNpcDeath)
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			g.handleLogout(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil && event.Player != nil {
			g.handleLogout(event.Player)
		}
	})
	// The demon scene's own hooks.
	g.demon.register(api)
	return g
}
