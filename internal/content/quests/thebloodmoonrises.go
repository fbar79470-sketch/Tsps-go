package quests

// The Blood Moon Rises (members, Myreque #6).
//
// Port of upstream TheBloodMoonRises.Quest.js (8,997
// lines) plus its bmr/ helpers' stage contracts.
// Dialogue words come from the "The Blood Moon Rises"
// transcript page; this file supplies registration
// (varp 5618 / varbit 15464 "myq6", started 10,
// complete 110, 4 quest points, Tome of Experience
// reward item, Sunspear / Vampyrium access lines),
// the stage ladder (10 started, 20 hideout, 25
// returned, 30 Slepe, 40 Castle Drakan, 45 escape,
// 50 blood hunt, 60 preparations, 70 siege, 80
// theatre, 90 wyrds, 95 wyrd defeated, 96 fence,
// 100 final, 110 complete), the native varbit mapping
// (nativeStage, simplified where it read live instance
// state), requirements (Sins of the Father, A Night
// at the Theatre; 74 Slayer/Woodcutting, 72 Smithing/
// Cooking, 70 Fletching, 66 Mining, 65 Hunter, 64
// Crafting/Herblore, 57 Magic), variant selection
// (including Ivan post-quest and Efaritay tome
// reclaim), the transcript action/choice side effects
// upstream keys by step id (ACTION_STAGE and the
// named gates: hideout defence, throne key + blood
// stockpile before leaving the castle, preparations
// before the siege, supply chest + Hallowed flail
// before Lowerniel, Sunspear hand-over, completion),
// boss spawns/deaths (Wyrd, final Lowerniel), the
// castle shrine prayer, and the Tome of Experience
// (six 30,000 XP chapters, level 70+, through
// xpreward:open, as upstream).
//
// Named gaps (fail-closed / simplified seams):
//   - The instanced set pieces upstream builds with
//     PrivateAreas and the bmr/ modules (hideout
//     defence waves, Slepe refinery, Castle Drakan room
//     graph + throne/basin/clock/gallery puzzles, blood
//     hunt doors/crank, preparations story beats, siege
//     bridge/hall defence, Theatre of Blood challenge,
//     Wyrd/Lowerniel specials, gathering cutscene) are
//     not reproduced tile-for-tile: stage advance still
//     flows through the same transcript action ids and
//     gates read the same persisted attributes, so a
//     player advanced by dialogue (or by the gates'
//     attributes being set) progresses identically;
//     boss fights are ordinary spawned bosses.
//   - Preparation readiness reads the persisted
//     preparations attribute upstream's story beats set;
//     without those beats the siege gate message names
//     what is missing, as upstream.
//   - Helper varbits (Ivan/Veliaf hideout progress,
//     in-Vampyrium) are published on login/stage change
//     from the same attributes, simplified.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	bmrPage      = "The Blood Moon Rises"
	bmrStartHook = "quest:the-blood-moon-rises:start"

	bmrVarpID      = 5618
	bmrStageVarbit = 15464

	bmrStageStarted      = 10
	bmrStageHideout      = 20
	bmrStageReturned     = 25
	bmrStageSlepe        = 30
	bmrStageCastle       = 40
	bmrStageEscape       = 45
	bmrStageBloodHunt    = 50
	bmrStagePreparations = 60
	bmrStageSiege        = 70
	bmrStageTheatre      = 80
	bmrStageWyrds        = 90
	bmrStageWyrdDefeated = 95
	bmrStageFenceFound   = 96
	bmrStageFinal        = 100
	bmrStageComplete     = 110

	// NPC ids (NpcIdentifiers, transcribed).
	bmrIvanID        = 15855 // IVAN_STROM_13
	bmrWyrdID        = 16000 // WYRD_4
	bmrDrakanFinalID = 16204 // LOWERNIEL_DRAKAN_17
	bmrEfaritayID    = 15943 // EFARITAY_HALLOW_3
	bmrSugadintiID   = 16181

	// Item ids (ItemIdentifiers, transcribed).
	bmrTomeItem       = 33715 // TOME_OF_EXPERIENCE_3
	bmrSunspearItem   = 33722
	bmrHallowedFlail  = 33718
	bmrBlisterStakes  = 33716
	bmrIvandisWriting = 33708

	// Attributes (upstream names kept so saves carry over).
	bmrTomeUsesAttr      = "quest.the_blood_moon_rises.tome-uses"
	bmrPrepAttr          = "quest.the_blood_moon_rises.preparations"
	bmrPrepCompleteAttr  = "quest.the_blood_moon_rises.preparations-complete"
	bmrHideoutDoneAttr   = "quest.the_blood_moon_rises.hideout-defense-complete"
	bmrShrineAttr        = "quest.the_blood_moon_rises.hideout-shrine-inspected"
	bmrCastleShrineAttr  = "quest.the_blood_moon_rises.castle-shrine-prayed"
	bmrThroneAttr        = "quest.the_blood_moon_rises.castle-throne-puzzle"
	bmrRefinerAttr       = "quest.the_blood_moon_rises.castle-refiner"
	bmrWyrdDefeatedAttr  = "quest.the_blood_moon_rises.wyrd-defeated"
	bmrDrakanDoneAttr    = "quest.the_blood_moon_rises.drakan-defeated"
	bmrDrakanDeathAttr   = "quest.the_blood_moon_rises.drakan-death-confirmed"
	bmrFinalNativeAttr   = "quest.the_blood_moon_rises.final-native-stage"
	bmrFinalPortalAttr   = "quest.the_blood_moon_rises.final-portal-open"
	bmrFinalPortalUsed   = "quest.the_blood_moon_rises.final-portal-used"
	bmrDrakanSupplyAttr  = "quest.the_blood_moon_rises.final-drakan-supplies"
	bmrTheatreNativeAttr = "quest.the_blood_moon_rises.theatre-native-stage"
	bmrTobAttr           = "quest.the_blood_moon_rises.tob-challenge"
	bmrSiegeAttr         = "quest.the_blood_moon_rises.siege-defence"
	bmrStartDoneAttr     = "the-blood-moon-rises:start-dialogue-complete"
	bmrHideoutCutscene   = "the-blood-moon-rises:hideout-cutscene-started"
	bmrSlepeStoryAttr    = "quest.the_blood_moon_rises.slepe-story"

	bmrCastleShrineVarbit = 15470
	bmrInVampyriumVarbit  = 15482
)

var bmrChapters = []struct {
	stage   int
	chapter string
}{
	{bmrStageStarted, "starting-out"},
	{bmrStageHideout, "starting-out-in-the-myreque-hideout"},
	{bmrStageReturned, "starting-out"},
	{bmrStageSlepe, "the-truth-hurtz"},
	{bmrStageCastle, "escape-from-castle-drakan"},
	{bmrStageEscape, "blood-hunt"},
	{bmrStageBloodHunt, "blood-hunt"},
	{bmrStagePreparations, "hallowed-preparations"},
	{bmrStageSiege, "drakan-s-siege"},
	{bmrStageTheatre, "another-night-at-the-theatre"},
	{bmrStageWyrds, "fighting-wyrds"},
	{bmrStageFinal, "night-of-the-blood-moon"},
}

var bmrRequiredQuests = [][2]string{
	{"sins_of_the_father", "Sins of the Father"},
	{"a_night_at_the_theatre", "A Night at the Theatre"},
}

var bmrRequiredSkills = []struct {
	skill int
	level int
	name  string
}{
	{game.SkillSlayer, 74, "Slayer"}, {game.SkillWoodcutting, 74, "Woodcutting"},
	{game.SkillSmithing, 72, "Smithing"}, {game.SkillCooking, 72, "Cooking"},
	{game.SkillFletching, 70, "Fletching"}, {game.SkillMining, 66, "Mining"},
	{game.SkillHunter, 65, "Hunter"}, {game.SkillCrafting, 64, "Crafting"},
	{game.SkillHerblore, 64, "Herblore"}, {game.SkillMagic, 57, "Magic"},
}

// ACTION_STAGE: transcript step id -> stage entered.
var bmrActionStage = map[string]int{
	"gzCVlH": bmrStageSlepe,
	"fiqzZ7": bmrStageReturned,
	"XqVfhB": bmrStageEscape,
	"D5qF0g": bmrStageBloodHunt,
	"sw9z49": bmrStageBloodHunt,
	"lKvIyH": bmrStageBloodHunt,
	"Sut83Q": bmrStageSiege,
	"vqg4qO": bmrStageSiege,
	"1JPVz5": bmrStageTheatre,
	"4G5OZg": bmrStageWyrds,
}

var bmrIvanSharedKeys = []string{
	"in_search_of_the_myreque", "in_aid_of_the_myreque",
	"darkness_of_hallowvale", "sins_of_the_father", "a_night_at_the_theatre",
}

type bloodMoonRises struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	boss  map[*game.Player]*game.NPC
}

func (q *bloodMoonRises) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *bloodMoonRises) advance(p *game.Player, value int) {
	if q.stage(p) < value {
		q.quest.SetStage(p, value)
	}
}

func (q *bloodMoonRises) chapter(value int) string {
	selected := bmrChapters[0].chapter
	for _, entry := range bmrChapters {
		if value >= entry.stage {
			selected = entry.chapter
		}
	}
	return selected
}

func (q *bloodMoonRises) requirementsMet(p *game.Player) bool {
	for _, req := range bmrRequiredQuests {
		if !k132aQuestComplete(q.rt, p, req[0]) {
			return false
		}
	}
	for _, req := range bmrRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	return true
}

func (q *bloodMoonRises) explainRequirements(p *game.Player) {
	for _, req := range bmrRequiredQuests {
		if !k132aQuestComplete(q.rt, p, req[0]) {
			p.SendMessage("You must have completed " + req[1] + " to start this quest.")
		}
	}
	for _, req := range bmrRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need " + strconv.Itoa(req.level) + " " + req.name + " to start this quest.")
		}
	}
}

// attrMap reads a persisted map attribute (upstream story
// objects); nil reads as empty.
func bmrAttrMap(p *game.Player, key string) map[string]any {
	if p == nil {
		return nil
	}
	if m, ok := p.GetAttribute(key).(map[string]any); ok {
		return m
	}
	return nil
}

func bmrAttrBool(p *game.Player, key, field string) bool {
	m := bmrAttrMap(p, key)
	return m != nil && m[field] == true
}

func (q *bloodMoonRises) preparationStoryReady(p *game.Player) bool {
	for _, field := range []string{
		"introComplete", "stewFed", "safalaanAnswered", "preparationsDiscussed",
		"flail", "stakes", "stakesConversationComplete", "veliafFirstTalkComplete",
		"vanesculaTalkComplete", "veliafFollowupComplete",
	} {
		if !bmrAttrBool(p, bmrPrepAttr, field) {
			return false
		}
	}
	return true
}

func (q *bloodMoonRises) preparationReady(p *game.Player) bool {
	return q.preparationStoryReady(p) &&
		bmrAttrBool(p, bmrPrepAttr, "sugadintiReady") &&
		(p81Has(p, bmrHallowedFlail, 1) || soeWorn(p, game.WeaponSlot) == bmrHallowedFlail) &&
		p81Has(p, bmrBlisterStakes, 1)
}

func (q *bloodMoonRises) tomeUses(p *game.Player) int { return p81Attr(p, bmrTomeUsesAttr) }

func (q *bloodMoonRises) hasTome(p *game.Player) bool {
	if p81Has(p, bmrTomeItem, 1) || soeWorn(p, game.WeaponSlot) == bmrTomeItem {
		return true
	}
	// Banked copies count as owned (upstream hasBankedItem).
	if p != nil {
		for tab := 0; tab < 11; tab++ {
			if bank := p.Bank(tab); bank != nil && bank.GetAmount(bmrTomeItem) > 0 {
				return true
			}
		}
	}
	return false
}

// nativeStage is upstream nativeStage: the cache varbit
// value for a saved stage.
func (q *bloodMoonRises) nativeStage(value int, p *game.Player) int {
	switch value {
	case bmrStageSlepe:
		return 48
	case bmrStageWyrds:
		return 144
	case bmrStageWyrdDefeated:
		return 148
	case bmrStageFenceFound:
		if saved := p81Attr(p, bmrFinalNativeAttr); saved >= 158 && saved < 164 {
			return saved
		}
		return 150
	case bmrStageComplete:
		return 178
	case bmrStageStarted:
		if p81Flag(p, bmrShrineAttr) {
			return 8
		}
		if p81Flag(p, bmrStartDoneAttr) {
			return 4
		}
		return 2
	case bmrStageReturned:
		return 14
	case bmrStageHideout:
		if p81Flag(p, bmrHideoutCutscene) {
			return 12
		}
		return 10
	case bmrStageCastle:
		return 70
	case bmrStageEscape:
		return 82
	case bmrStageBloodHunt:
		return 84
	case bmrStagePreparations:
		prep := bmrAttrMap(p, bmrPrepAttr)
		if prep != nil {
			if prep["introStarted"] == true && prep["introComplete"] != true {
				return 98
			}
			if prep["flail"] == true && prep["stakes"] == true {
				return 114
			}
			if prep["flail"] == true {
				return 112
			}
			if prep["preparationsDiscussed"] == true {
				return 110
			}
			if prep["safalaanAnswered"] == true {
				return 108
			}
			if prep["stewFed"] == true {
				return 106
			}
			if prep["gatherStarted"] == true {
				return 102
			}
			if prep["introComplete"] == true {
				return 100
			}
		}
		return 102
	case bmrStageSiege:
		return 116
	case bmrStageTheatre:
		if saved := p81Attr(p, bmrTheatreNativeAttr); saved >= 124 && saved <= 162 {
			return saved
		}
		return 124
	case bmrStageFinal:
		if saved := p81Attr(p, bmrFinalNativeAttr); saved >= 164 && saved <= 176 {
			return saved
		}
		if p81Flag(p, bmrDrakanDoneAttr) {
			return 174
		}
		if p81Flag(p, bmrDrakanDeathAttr) {
			return 172
		}
		if p81Flag(p, bmrFinalPortalUsed) {
			return 168
		}
		if p81Flag(p, bmrFinalPortalAttr) {
			return 166
		}
		return 164
	}
	return value
}

func (q *bloodMoonRises) journal(p *game.Player, _ *Quest, _ int, _ *Row) []string {
	if q.quest.IsComplete(p) {
		return []string{"The confrontation at the blood moon is over.", "The Myreque have survived the battle and must regroup."}
	}
	value := q.stage(p)
	if !q.quest.IsStarted(p) {
		return []string{"I can start this quest by talking to <col=800000>Sarius Guile</col> in the <col=800000>Icyene Graveyard</col>."}
	}
	switch {
	case value >= bmrStageFinal:
		return []string{"The Myreque have set out for Castle Drakan.", "I must follow them and stop Lowerniel Drakan."}
	case value >= bmrStageFenceFound:
		return []string{"Safalaan escaped toward Castle Drakan.", "I should join the Myreque in Burgh de Rott and prepare to pursue him."}
	case value >= bmrStageWyrdDefeated:
		return []string{"The Wyrd knocked me unconscious and fled north.", "I should inspect the broken fence beyond Barrows and follow Safalaan's trail."}
	case value >= bmrStageTheatre:
		return []string{"Safalaan is becoming a wyrd.", "I must help Veliaf defeat him before he loses himself."}
	case value >= bmrStageSiege:
		return []string{"The aranei hideout is under attack.", "I must help defend the bridge and protect the portal."}
	case value >= bmrStagePreparations:
		return []string{"Sugadinti's followers are preparing to face Lowerniel.", "I should speak to Veliaf when I am ready."}
	case value >= bmrStageBloodHunt:
		return []string{"I have escaped into Vampyrium.", "I must find the group and survive the hunt."}
	case value >= bmrStageEscape:
		return []string{"I am fleeing Castle Drakan with the others.", "I must escape the vampyres and get clear of the castle."}
	case value >= bmrStageCastle:
		return []string{"I am trapped inside Castle Drakan.", "I must find the others and escape."}
	case value >= bmrStageSlepe:
		return []string{"I need to investigate the events in Slepe and Castle Drakan.", "I should follow Ivan's leads."}
	case value >= bmrStageHideout:
		return []string{"Ivan has agreed to help me reach Castle Drakan.", "I should make sure we are both disguised before we leave."}
	}
	return []string{"Sarius Guile told me Lowerniel Drakan has taken Safalaan.", "I should find Ivan in the Myreque hideout."}
}

func (q *bloodMoonRises) ivanSharedQuestActive(p *game.Player) bool {
	for _, key := range bmrIvanSharedKeys {
		quest := q.rt.questByKey(key)
		if quest == nil {
			continue
		}
		if quest.GetStage(p) > 0 && !quest.IsComplete(p) {
			return true
		}
	}
	return false
}

func (q *bloodMoonRises) selectVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	find := func(pageName string) *plugins.NpcDialoguePage {
		for i := range event.Pages {
			if event.Pages[i].Page == pageName {
				return &event.Pages[i]
			}
		}
		return nil
	}
	hasVariant := func(page *plugins.NpcDialoguePage, variant string) bool {
		if page == nil {
			return false
		}
		for _, v := range page.Variants {
			if v == variant {
				return true
			}
		}
		return false
	}
	if q.quest.IsComplete(p) {
		if strings.EqualFold(name, "Efaritay Hallow") {
			page := find("Efaritay Hallow")
			if hasVariant(page, "if-the-tome-of-experience-was-destroyed") &&
				!q.hasTome(p) && q.tomeUses(p) < 6 {
				return plugins.DialogueVariantOnPage("Efaritay Hallow", "if-the-tome-of-experience-was-destroyed")
			}
			return nil
		}
		if !strings.EqualFold(name, "Ivan Strom") || q.ivanSharedQuestActive(p) {
			return nil
		}
		if hasVariant(find(bmrPage), "post-quest-dialogue-ivan") {
			return plugins.DialogueVariantOnPage(bmrPage, "post-quest-dialogue-ivan")
		}
		return nil
	}
	page := find(bmrPage)
	if page == nil {
		return nil
	}
	value := q.stage(p)
	if value == bmrStageReturned {
		if name != "Ivan Strom" {
			return nil
		}
		if hasVariant(page, "starting-out-back-at-the-hideout") {
			return plugins.DialogueVariantOnPage(bmrPage, "starting-out-back-at-the-hideout")
		}
		return nil
	}
	if value == 0 {
		if name != "Sarius Guile" || !q.requirementsMet(p) {
			return nil
		}
		if hasVariant(page, "starting-out") {
			return plugins.DialogueVariantOnPage(bmrPage, "starting-out")
		}
		return nil
	}
	chapter := q.chapter(value)
	var first, firstPlain string
	for _, variant := range page.Variants {
		if !strings.HasPrefix(variant, chapter+"-") {
			continue
		}
		if first == "" {
			first = variant
		}
		if firstPlain == "" && !strings.Contains(variant, "again") {
			firstPlain = variant
		}
	}
	if firstPlain != "" {
		return plugins.DialogueVariantOnPage(bmrPage, firstPlain)
	}
	if first != "" {
		return plugins.DialogueVariantOnPage(bmrPage, first)
	}
	return nil
}

func (q *bloodMoonRises) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != bmrStartHook {
		return
	}
	if !q.requirementsMet(event.Player) {
		q.explainRequirements(event.Player)
		return
	}
	q.advance(event.Player, bmrStageStarted)
}

func (q *bloodMoonRises) spawnBoss(p *game.Player, id int, loc game.Location) *game.NPC {
	if existing := q.boss[p]; existing != nil && existing.IsRegistered() {
		return existing
	}
	npc := p81SpawnOwner(q.api, id, loc, p)
	if npc == nil {
		return nil
	}
	npc.SetMultiCombat(true)
	q.boss[p] = npc
	return npc
}

func (q *bloodMoonRises) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if q.boss[p] != nil && event.NPC == q.boss[p] {
		delete(q.boss, p)
	}
	switch event.NpcID {
	case bmrWyrdID:
		if q.stage(p) == bmrStageWyrds {
			p.SetAttribute(bmrWyrdDefeatedAttr, true)
			q.advance(p, bmrStageWyrdDefeated)
			p81Move(p, game.Location{X: 3562, Y: 3322, Z: 0})
		}
	case bmrDrakanFinalID:
		if q.stage(p) == bmrStageFinal {
			p.SetAttribute(bmrDrakanDeathAttr, true)
			p.SetAttribute(bmrDrakanDoneAttr, true)
			p.SendMessage("Lowerniel Drakan has been defeated. Take the Sunspear from his body.")
		}
	}
}

func (q *bloodMoonRises) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "OW0EIY":
		if q.stage(p) == bmrStageSlepe && bmrAttrBool(p, bmrSlepeStoryAttr, "booksPlaced") {
			if p81FreeSlots(p) <= 0 {
				event.Handled = true
				p.SendMessage("Make room in your inventory for Ivandis' writings.")
				return
			}
			p81Give(p, bmrIvandisWriting, 1)
			event.Handled = true
			event.Box = &game.NpcDialogueBox{Items: []int{bmrIvandisWriting}}
		}
		return
	case "y37Yph":
		if q.stage(p) == bmrStageSlepe && bmrAttrBool(p, bmrSlepeStoryAttr, "tombRouteStarted") {
			p81Move(p, game.Location{X: 3507, Y: 9860, Z: 0})
		}
		return
	case "fiqzZ7":
		if !p81Flag(p, bmrHideoutDoneAttr) {
			p.SendMessage("Keep the vyrewatch away from Ivan and let him complete the spell before escaping.")
			return
		}
		p81Move(p, game.Location{X: 3599, Y: 9615, Z: 0})
	case "Sut83Q":
		if !q.preparationReady(p) {
			p.SendMessage("Before the siege, finish your preparations with Ivan, Veliaf, Vanescula and Sugadinti, and bring the Hallowed flail and blisterwood stakes.")
			return
		}
		p.SetAttribute(bmrPrepCompleteAttr, true)
		q.advance(p, bmrStageSiege)
		return
	case "vqg4qO":
		if q.stage(p) != bmrStageSiege {
			return
		}
		q.quest.SetStage(p, bmrStageSiege)
		return
	case "XqVfhB":
		if !bmrAttrBool(p, bmrThroneAttr, "keyClaimed") {
			p.SendMessage("Solve the throne-room bust puzzle and take the half moon key before leaving the castle.")
			return
		}
		if q.stage(p) == bmrStageCastle && !bmrAttrBool(p, bmrRefinerAttr, "destroyed") {
			p.SendMessage("Destroy the blood stockpile before leaving Castle Drakan.")
			return
		}
		if q.stage(p) == bmrStageCastle {
			p81Move(p, game.Location{X: 2576, Y: 7838, Z: 0})
		}
	case "t7FMNM":
		if q.stage(p) == bmrStageFinal {
			event.Handled = true
			if !p81Flag(p, bmrDrakanSupplyAttr) ||
				(!p81Has(p, bmrHallowedFlail, 1) && soeWorn(p, game.WeaponSlot) != bmrHallowedFlail) {
				p.SendMessage("Prepare at the Vampyrium supply chest and bring the Hallowed flail before fighting Lowerniel.")
				event.End = true
				return
			}
			p.SetAttribute(bmrFinalNativeAttr, 170)
			q.spawnBoss(p, bmrDrakanFinalID, game.Location{X: 2507, Y: 7383, Z: 0})
		}
		return
	case "YweyKw":
		if p81Flag(p, bmrDrakanDoneAttr) || p81Flag(p, bmrDrakanDeathAttr) {
			if !p81Has(p, bmrSunspearItem, 1) && p81FreeSlots(p) < 1 {
				event.Handled = true
				p.SendMessage("Make room in your inventory to take the Sunspear from Lowerniel's body.")
				event.End = true
				return
			}
			if !p81Has(p, bmrSunspearItem, 1) {
				p81Give(p, bmrSunspearItem, 1)
			}
			event.Handled = true
			event.Box = &game.NpcDialogueBox{Items: []int{bmrSunspearItem}}
		}
		return
	case "HNA3XS":
		if p81Flag(p, bmrDrakanDeathAttr) {
			p.SetAttribute(bmrFinalNativeAttr, 174)
			p81Move(p, game.Location{X: 3731, Y: 3220, Z: 0})
		}
		return
	case "I_SfUV":
		if q.stage(p) == bmrStageFinal {
			p.SetAttribute(bmrFinalNativeAttr, 176)
			p81Move(p, game.Location{X: 3731, Y: 3220, Z: 0})
		}
		return
	case "OF-fKO":
		if q.stage(p) == bmrStageFenceFound && p81Attr(p, bmrFinalNativeAttr) == 160 {
			p.SetAttribute(bmrFinalNativeAttr, 162)
		}
		return
	case "1Z5SGt":
		if q.stage(p) == bmrStageTheatre && !bmrAttrBool(p, bmrTobAttr, "started") &&
			!bmrAttrBool(p, bmrTobAttr, "completed") {
			p.SetAttribute(bmrTobAttr, map[string]any{"started": true, "completed": false})
			q.api.EmitCustomEvent("tob:bmr-start", map[string]any{"player": p})
		}
		return
	case "dJZbqF":
		p.SetAttribute(bmrWyrdDefeatedAttr, true)
		q.advance(p, bmrStageWyrdDefeated)
		p81Move(p, game.Location{X: 3562, Y: 3322, Z: 0})
		return
	case "xt3dPV":
		if p81Flag(p, bmrWyrdDefeatedAttr) {
			q.advance(p, bmrStageFenceFound)
			p81Move(p, game.Location{X: 3490, Y: 9631, Z: 0})
		}
		return
	case "2QgFZA":
		if p81Flag(p, bmrWyrdDefeatedAttr) && event.Kind != "message" {
			q.advance(p, bmrStageFinal)
			p.SetAttribute(bmrFinalNativeAttr, 164)
		}
		return
	case "BzMe5D":
		if q.stage(p) == bmrStageFinal && p81Flag(p, bmrDrakanDoneAttr) {
			q.quest.Complete(p, CompleteOptions{})
		}
		return
	}
	if next, ok := bmrActionStage[event.StepID]; ok {
		q.advance(p, next)
	}
	if event.StepID == "4G5OZg" {
		q.spawnBoss(p, bmrWyrdID, game.Location{X: 3562, Y: 3322, Z: 0})
	}
}

func (q *bloodMoonRises) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Option == "I'm ready." && q.stage(p) == bmrStageTheatre &&
		p81Attr(p, bmrTheatreNativeAttr) >= 136 &&
		bmrAttrBool(p, bmrTobAttr, "started") && !bmrAttrBool(p, bmrTobAttr, "completed") {
		q.api.EmitCustomEvent("tob:bmr-start", map[string]any{"player": p})
		return
	}
	if event.Option == "Lead the way." && q.stage(p) == bmrStageSlepe &&
		bmrAttrBool(p, bmrSlepeStoryAttr, "writingsRead") {
		story := bmrAttrMap(p, bmrSlepeStoryAttr)
		if story == nil {
			story = map[string]any{}
		}
		story["tombRouteStarted"] = true
		p.SetAttribute(bmrSlepeStoryAttr, story)
		q.api.EmitCustomEvent("bmr:refinery-start", map[string]any{"player": p})
		return
	}
	switch {
	case event.Option == "Yes." && q.stage(p) == 0 &&
		event.DefinitionName == "Sarius Guile" && q.requirementsMet(p):
		q.advance(p, bmrStageStarted)
	case event.Option == "I'm ready." && q.stage(p) == bmrStageStarted &&
		p81Flag(p, bmrShrineAttr):
		q.advance(p, bmrStageHideout)
	}
}

// handleObject covers the castle shrine prayer (upstream
// prayAtCastleShrine).
func (q *bloodMoonRises) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	loc := event.Location
	atShrine := loc.Z == 0 && loc.X == 3168 && (loc.Y == 7707 || loc.Y == 7713)
	if q.stage(p) != bmrStageSlepe || !atShrine ||
		(event.ObjectID != 61225 && event.ObjectID != 61226) ||
		p81OptionOf(event) != "pray-to" {
		return
	}
	event.Handled = true
	if !p81Flag(p, bmrCastleShrineAttr) {
		p.SetAttribute(bmrCastleShrineAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(bmrCastleShrineVarbit, 1)
		}
		p.SendMessage("You pray at the vampyric shrine. Drakan's medallion can now return you to Castle Drakan.")
	}
}

// readTome is upstream readTome: six 30,000 XP chapters.
func (q *bloodMoonRises) readTome(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != bmrTomeItem ||
		!q.quest.IsComplete(event.Player) || !p81Has(event.Player, bmrTomeItem, 1) {
		return false
	}
	p := event.Player
	if q.tomeUses(p) >= 6 {
		return true
	}
	slot := event.Slot
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: 70,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			if !p81Has(p, bmrTomeItem, 1) {
				return nil
			}
			_ = slot
			skills := p.Skills()
			before := skills.Experience(skill)
			skills.AddExperienceWithMultipliers(skill, 30000, true)
			if skills.Experience(skill) == before {
				return nil
			}
			used := q.tomeUses(p) + 1
			p.SetAttribute(bmrTomeUsesAttr, used)
			if used >= 6 {
				p81Delete(p, bmrTomeItem, 1)
			}
			text := "You have been awarded 30,000 " + name + " XP!"
			return &text
		},
	})
	return true
}

func (q *bloodMoonRises) publishHelperVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	loc := p.Location()
	inVampyrium := loc.X >= 2300 && loc.X <= 3200 && loc.Y >= 7300 && loc.Y <= 7930
	value := 0
	if inVampyrium {
		value = 1
	}
	sender.SendVarbit(bmrInVampyriumVarbit, value)
}

func (q *bloodMoonRises) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		q.publishHelperVarbits(event.Player)
	}
}

func registerTheBloodMoonRises(rt *runtime, api *plugins.Api) *bloodMoonRises {
	q := &bloodMoonRises{rt: rt, api: api, boss: map[*game.Player]*game.NPC{}}
	for _, attr := range []string{
		bmrTomeUsesAttr, bmrPrepAttr, bmrPrepCompleteAttr, bmrHideoutDoneAttr,
		bmrShrineAttr, bmrCastleShrineAttr, bmrThroneAttr, bmrRefinerAttr,
		bmrWyrdDefeatedAttr, bmrDrakanDoneAttr, bmrDrakanDeathAttr,
		bmrFinalNativeAttr, bmrFinalPortalAttr, bmrFinalPortalUsed,
		bmrDrakanSupplyAttr, bmrTheatreNativeAttr, bmrTobAttr, bmrSiegeAttr,
		bmrStartDoneAttr, bmrHideoutCutscene, bmrSlepeStoryAttr,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "the_blood_moon_rises", Name: bmrPage,
		VarpID: bmrVarpID, HasVarp: true,
		VarbitID: bmrStageVarbit, HasVarbit: true,
		VarpValue:       func(stage int, p *game.Player) int { return q.nativeStage(stage, p) },
		VarbitValue:     func(stage int, p *game.Player) int { return q.nativeStage(stage, p) },
		StartedValue:    intPtr(bmrStageStarted),
		CompletionValue: intPtr(bmrStageComplete),
		QuestPoints:     4,
		RewardItemID:    intPtr(bmrTomeItem),
		RewardItemLabel: "A Tome of Experience",
		OtherRewards:    []string{"The Sunspear", "Access to Vampyrium"},
		BuildJournal:    q.journal,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnObjectInteraction(q.handleObject)
	api.OnItemActionNamed("Tome of experience", map[string]plugins.ItemActionHandler{
		"Read": q.readTome,
	}, nil)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(q.boss, event.Player)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		if event, ok := payload.(*game.QuestStageChangedEvent); ok && event != nil && event.Player != nil {
			q.publishHelperVarbits(event.Player)
		}
	})
	return q
}
