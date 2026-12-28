package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// In Search of the Myreque (InSearchOfTheMyreque.Quest.js,
// 822 lines, members). The words come from the "In Search
// of the Myreque" transcript page; this plugin supplies
// the variant selector for Vanstrom Klause, Cyreg
// Paddlehorn, Curpile Fyod, Veliaf Hurtz, the five
// hideout members and the post-quest Stranger, the
// prose-condition answers, the start hook, the Curpile
// quiz routing, the boat/rope-bridge/hideout traversal
// and the Skeleton Hellhound fight.
//
// Stages (varp 387): 5 agreed, 10 refused delivery, 15
// persuaded boatman, 20 gave planks, 25 reached Hollows,
// 52 questioned by Curpile, 55 answered, 60 entered
// hideout, 65 met Veliaf, 67 weapons accepted, 70
// delivered weapons (cutscene), 80 hellhound summoned, 85
// killed hellhound, 90 shown way out, 95 in inn basement,
// 97 escaped to Canifis, 105 complete.
//
// Gaps: the quest NPCs themselves are not spawned by this
// file (central registration/world spawns own them); only
// the Skeleton Hellhound is spawned owner-only. The
// Curpile quiz dump lists all six questions as one menu,
// so the runtime only ever plays one question — a single
// correct answer passes (the wiki dump flattens the
// three-random-question quiz). Curpile's 3-damage punch
// is not applied. Per-player bridge rungs live in a
// persisted attribute mirrored to varbits 176-178/3928;
// the world clipping is not edited.

const (
	myrequePage           = "In Search of the Myreque"
	myrequeVarp           = 387
	myrequeStageUnstarted = 0
	myrequeStageStarted   = 5
	myrequeStageRefused   = 10
	myrequeStagePersuaded = 15
	myrequeStagePlanks    = 20
	myrequeStageHollows   = 25
	myrequeStageQuestion  = 52
	myrequeStageAnswered  = 55
	myrequeStageHideout   = 60
	myrequeStageMetVeliaf = 65
	myrequeStageAccepted  = 67
	myrequeStageDelivered = 70
	myrequeStageSummoned  = 80
	myrequeStageKilled    = 85
	myrequeStageWayOut    = 90
	myrequeStageBasement  = 95
	myrequeStageEscaped   = 97
	myrequeStageComplete  = 105

	myrequeStartHook         = "quest:in-search-of-the-myreque:start"
	myrequeQuizStartAction   = "sXzRb_"
	myrequeQuizPassCondition = "P7_hRO"
	myrequeShowPouchMessage  = "BKpf08"
	myrequePlanksMessage     = "DsO5TF"
	myrequeGiveWeaponsCond   = "VLPyT3"
	myrequeCutsceneAction    = "bLWS_j"
	myrequeSummonAction      = "OFmcmp"
	myrequeAgilityReq        = 25

	vanstromNPCID = 5056
	cyregNPCID    = 5046
	curpileNPCID  = 9619
	strangerNPCID = 5055

	steelLongswordItemID = 1295
	steelShortswordID    = 1281
	steelDaggerItemID    = 1207
	steelMaceItemID      = 1424
	steelWarhammerID     = 1339
	steelNailsItemID     = 1539

	ropeBridgeObjectID    = 5002
	bridgeTreeParentID    = 5003
	surfaceDoorsObjectID  = 5061
	caveEntranceObjectID  = 5046
	stalagmiteObjectID    = 5050
	fakeWallObjectID      = 5052
	tavernLadderObjectID  = 5054
	tavernTrapdoorID      = 5055
	mortTonBoatObjectID   = 6969
	hollowsBoatObjectID   = 6970
	hollowsSignObjectID   = 26255
	skeletonHellhoundID   = 5054
	skeletonHellhound2ID  = 6387
	myrequeBridgeAttr     = "quest.in_search_of_the_myreque.bridge"
	myrequeQuizCorrectAtt = "quest.in_search_of_the_myreque.quiz.correct"
	myrequeQuizQuestionAt = "quest.in_search_of_the_myreque.quiz.question"
)

var veliafNPCIDs = map[int]bool{
	989: true, 5048: true, 15879: true, 15885: true,
}

var hellhoundNPCIDs = map[int]bool{
	skeletonHellhoundID: true, skeletonHellhound2ID: true,
}

type myrequeMember struct {
	name  string
	slug  string
	flag  string
	after string
}

// myrequeMembers maps npc id -> member slug (page
// variant stem) and met flag.
var myrequeMembers = map[int]myrequeMember{
	9622: {"Sani Piliu", "sani-piliu", "met_sani", ""},
	9623: {"Sani Piliu", "sani-piliu", "met_sani", ""},
	9624: {"Harold Evans", "harold-evans", "met_harold", ""},
	9625: {"Harold Evans", "harold-evans", "met_harold", ""},
	5051: {"Radigad Ponfit", "radigad-ponfit", "met_radigad",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-radigad-ponfit"},
	5052: {"Polmafi Ferdygris", "polmafi-ferdygris", "met_polmafi",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-polmafi-ferdygris"},
	4440: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	4441: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	5053: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9531: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9532: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9533: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9534: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9535: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9536: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
	9631: {"Ivan Strom", "ivan-strom", "met_ivan",
		"myreque-hideout-after-defeating-the-skeleton-hellhound-ivan-strom"},
}

var ringOfCharosAItemIDs = []int{6465, 17756}
var druidPouchItemIDs = []int{2957, 2958, 7547}

type myrequeWeapon struct {
	itemID int
	amount int
	label  string
}

// myrequeWeapons is the steel delivery Vanstrom asks for
// (amounts matter for two swords).
var myrequeWeapons = []myrequeWeapon{
	{steelLongswordItemID, 1, "1 x Steel longsword"},
	{steelShortswordID, 2, "2 x Steel shortsword"},
	{steelDaggerItemID, 1, "1 x Steel dagger"},
	{steelMaceItemID, 1, "1 x Steel mace"},
	{steelWarhammerID, 1, "1 x Steel warhammer"},
}

var myrequeJournalMembers = []myrequeMember{
	myrequeMembers[9622], myrequeMembers[9624],
	myrequeMembers[5051], myrequeMembers[5052],
	myrequeMembers[4440],
}

var brokenBridgeObjectIDs = map[int]bool{
	26244: true, 26245: true, 26246: true, 26247: true,
}

// bridgeRungVarbits maps broken-rung object ids to
// their varbits.
var bridgeRungVarbits = map[int]int{26245: 176, 26246: 177, 26247: 178}

var bridgeTreeObjectIDs = map[int]bool{26248: true, 26249: true}

var hideoutDoorObjectIDs = map[int]bool{5056: true, 5057: true}

// "Curpile knocks you out and takes you back to
// Mort'ton." after one, two or three wrong answers.
var myrequeKnockoutMessages = map[string]bool{
	"OGn3Rx": true, "Dssih6": true, "SGfUg5": true,
}

var myrequeFirstSpeakingFlags = map[string]string{
	"k_vzYt": "met_harold",
	"_g5SY-": "met_radigad",
	"25JBP_": "met_polmafi",
	"C5YuIy": "met_sani",
	"KI2Pb0": "met_ivan",
	"a8YEIJ": "veliaf_after",
}

// myrequeQuizAnswers: the one quiz question the runtime
// plays -> its correct option text.
var myrequeQuizAnswers = map[int]string{
	1: "Sani Piliu.",
	2: "Ivan Strom.",
	3: "Veliaf Hurtz.",
	4: "Polmafi Ferdygris.",
	5: "Cyreg Paddlehorn.",
	6: "Drakan.",
}

var myrequeHellhoundSpot = game.Location{X: 3507, Y: 9838, Z: 0}

type inSearchOfTheMyreque struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	hound map[*game.Player]*game.NPC
}

func (m *inSearchOfTheMyreque) hasAllWeapons(p *game.Player) bool {
	for _, weapon := range myrequeWeapons {
		if !p81Has(p, weapon.itemID, weapon.amount) {
			return false
		}
	}
	return true
}

func (m *inSearchOfTheMyreque) hasDruidPouch(p *game.Player) bool {
	// The pouch's stack size is its remaining charges
	// (Nature Spirit fills it).
	charges := 0
	for _, itemID := range druidPouchItemIDs {
		if p.Inventory() != nil {
			charges += p.Inventory().GetAmount(itemID)
		}
	}
	return charges >= 5
}

func myrequeMetFlag(p *game.Player, flag string) bool {
	return p != nil &&
		p.GetAttribute("quest.in_search_of_the_myreque."+flag) == true
}

func myrequeSetMetFlag(p *game.Player, flag string) {
	if p != nil {
		p.SetAttribute("quest.in_search_of_the_myreque."+flag, true)
	}
}

func (m *inSearchOfTheMyreque) allMembersMet(p *game.Player) bool {
	for _, member := range myrequeJournalMembers {
		if !myrequeMetFlag(p, member.flag) {
			return false
		}
	}
	return true
}

func (m *inSearchOfTheMyreque) quizCorrect(p *game.Player) int {
	return p81Attr(p, myrequeQuizCorrectAtt)
}

// ---- rope bridge rungs ----

func (m *inSearchOfTheMyreque) rungRepaired(p *game.Player, varbit int) bool {
	return p81Attr(p, myrequeBridgeAttr)&(1<<(varbit-176)) != 0
}

func (m *inSearchOfTheMyreque) markRungRepaired(p *game.Player, varbit int) {
	p.SetAttribute(myrequeBridgeAttr,
		p81Attr(p, myrequeBridgeAttr)|(1<<(varbit-176)))
}

func (m *inSearchOfTheMyreque) bridgeRepaired(p *game.Player) bool {
	for _, varbit := range []int{176, 177, 178} {
		if !m.rungRepaired(p, varbit) {
			return false
		}
	}
	return true
}

func (m *inSearchOfTheMyreque) firstBrokenRung(p *game.Player) (int, bool) {
	for _, varbit := range []int{176, 177, 178} {
		if !m.rungRepaired(p, varbit) {
			return varbit, true
		}
	}
	return 0, false
}

func (m *inSearchOfTheMyreque) hasBridgeMaterials(p *game.Player) bool {
	return p81Has(p, plankItemID, 1) && p81Has(p, steelNailsItemID, 75) &&
		p81Has(p, hammerItemID, 1)
}

// ---- journal ----

func (m *inSearchOfTheMyreque) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= myrequeStageComplete {
		return []string{
			"<str>Vanstrom Klause asked me to take steel weapons to the</str>",
			"<str>Myreque, but he was a vampyre who followed me to their</str>",
			"<str>hideout. Sani and Harold were killed before I defeated</str>",
			"<str>the Skeleton Hellhound he summoned.</str>",
			"",
			"<str>I found a quicker route between Mort'ton and Canifis.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage < myrequeStageStarted {
		return []string{
			"I can start this quest by speaking to the",
			"<col=800000>stranger</col> in the 'Hair of the Dog Inn' in Canifis.",
			"",
			"I need to have completed Nature Spirit and have 25 Agility.",
		}
	}
	lines := []string{"<str>Vanstrom Klause asked me to take steel weapons to the Myreque.</str>"}
	if stage < myrequeStageDelivered {
		lines = append(lines, "The weapons he asked for:")
		for _, weapon := range myrequeWeapons {
			if p81Has(p, weapon.itemID, weapon.amount) {
				lines = append(lines, "<str>"+weapon.label+"</str>")
			} else {
				lines = append(lines, "<col=800000>"+weapon.label+"</col>")
			}
		}
	}
	if stage >= myrequeStageRefused && stage < myrequeStagePersuaded {
		lines = append(lines, "The boatman Cyreg in Mort'ton won't take me to the hideout yet.")
	}
	if stage >= myrequeStagePersuaded && stage < myrequeStagePlanks {
		lines = append(lines, "Cyreg needs 6 planks: 3 for his boat and 3 for the bridge.")
	}
	if stage >= myrequeStagePlanks && stage < myrequeStageHollows {
		lines = append(lines, "I can use Cyreg's boat to travel north to the Hollows.")
	}
	if stage >= myrequeStageHollows && stage < myrequeStageAnswered {
		lines = append(lines, "I reached the Hollows; Curpile Fyod guards the way to the Myreque.")
	}
	if stage >= myrequeStageAnswered && stage < myrequeStageHideout {
		lines = append(lines, "I answered Curpile's questions; the doors behind the tree are open.")
	}
	if stage >= myrequeStageHideout && stage < myrequeStageMetVeliaf {
		lines = append(lines, "I entered the hideout; I should look for the Myreque members.")
	}
	if stage >= myrequeStageMetVeliaf && stage < myrequeStageDelivered {
		lines = append(lines, "I need to introduce myself to:")
		for _, member := range myrequeJournalMembers {
			if myrequeMetFlag(p, member.flag) {
				lines = append(lines, "<str>"+member.name+"</str>")
			} else {
				lines = append(lines, "<col=800000>"+member.name+"</col>")
			}
		}
	}
	if stage >= myrequeStageAccepted && stage < myrequeStageDelivered {
		lines = append(lines, "I should hand the weapons over to Veliaf.")
	}
	if stage >= myrequeStageSummoned && stage < myrequeStageKilled {
		lines = append(lines, "Vanstrom summoned a Skeleton Hellhound! I must kill it.")
	}
	if stage >= myrequeStageKilled && stage < myrequeStageWayOut {
		lines = append(lines, "I killed the hellhound; I should ask Veliaf for a way out.")
	}
	if stage >= myrequeStageWayOut && stage < myrequeStageBasement {
		lines = append(lines, "I should search the wall in the tunnel for the hidden door.")
	}
	if stage >= myrequeStageBasement && stage < myrequeStageEscaped {
		lines = append(lines, "I should climb the ladder out of the inn basement.")
	}
	if stage >= myrequeStageEscaped {
		lines = append(lines, "I escaped to Canifis; I should find the stranger in the tavern.")
	}
	return lines
}

func myrequeReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	skills := p.Skills()
	skills.AddExperiences(game.SkillAttack, 600)
	skills.AddExperiences(game.SkillDefence, 600)
	skills.AddExperiences(game.SkillStrength, 600)
	skills.AddExperiences(game.SkillHitpoints, 600)
	skills.AddExperiences(game.SkillCrafting, 600)
}

// ---- dialogue ----

func (m *inSearchOfTheMyreque) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := m.quest.GetStage(p)
	variant := func(name string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(myrequePage, name)
	}
	switch {
	case npcID == vanstromNPCID:
		if stage == myrequeStageUnstarted {
			return variant("starting-out-vanstrom-klause")
		}
		if stage < myrequeStageEscaped {
			return variant("starting-out-talking-to-vanstrom-klause-again")
		}
		return nil
	case npcID == cyregNPCID:
		if stage < myrequeStageStarted {
			return nil
		}
		if stage < myrequeStageRefused {
			return variant("convincing-cyreg-paddlehorn-talking-to-cyreg")
		}
		if stage < myrequeStagePersuaded {
			return variant("convincing-cyreg-paddlehorn-talking-to-cyreg-again")
		}
		if stage < myrequeStagePlanks {
			return variant("convincing-cyreg-paddlehorn-talking-to-cyreg-after-convincing-him")
		}
		return variant("convincing-cyreg-paddlehorn-talking-to-cyreg-after-fixing-the-boaty")
	case npcID == curpileNPCID:
		if stage < myrequeStageHollows {
			return nil
		}
		if stage < myrequeStageQuestion {
			return variant("convincing-curpile-fyod-talking-to-curpile-fyod")
		}
		if stage < myrequeStageAnswered {
			return variant("convincing-curpile-fyod-talking-to-curpile-fyod-again-before-convincing-him")
		}
		return variant("convincing-curpile-fyod-talking-to-curpile-fyod-again-after-convincing-him")
	}
	if member, ok := myrequeMembers[npcID]; ok {
		if stage >= myrequeStageKilled && stage < myrequeStageComplete {
			if member.after == "" {
				return nil
			}
			return variant(member.after)
		}
		if stage == myrequeStageHideout {
			return variant("myreque-hideout-speaking-to-myreque-members-before-speaking-to-veliaf-" + member.slug)
		}
		if stage >= myrequeStageMetVeliaf && stage < myrequeStageSummoned {
			return variant("myreque-hideout-speaking-to-myreque-members-" + member.slug)
		}
		return nil
	}
	if veliafNPCIDs[npcID] {
		if stage == myrequeStageHideout {
			m.quest.SetStage(p, myrequeStageMetVeliaf)
			return variant("myreque-hideout-talking-to-veliaf")
		}
		if stage >= myrequeStageMetVeliaf && stage < myrequeStageSummoned {
			if m.allMembersMet(p) {
				return variant("myreque-hideout-speaking-to-veliaf-after-introduced-to-other-members")
			}
			return variant("myreque-hideout-talking-to-veliaf-talking-to-veliaf-before-speaking-to-all-other-myreque-members")
		}
		if stage >= myrequeStageKilled && stage < myrequeStageComplete {
			return variant("myreque-hideout-after-defeating-the-skeleton-hellhound-veliaf-hurtz")
		}
		return nil
	}
	if npcID == strangerNPCID && stage >= myrequeStageEscaped &&
		stage < myrequeStageComplete {
		return variant("myreque-hideout-finishing-up")
	}
	return nil
}

func myrequeConditionFlag(npcID int) string {
	if member, ok := myrequeMembers[npcID]; ok {
		return member.flag
	}
	return "veliaf_after"
}

func (m *inSearchOfTheMyreque) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "does not have a druid pouch"):
		return p81Answer(!m.hasDruidPouch(p))
	case strings.Contains(value, "has a druid pouch"):
		return p81Answer(m.hasDruidPouch(p))
	case strings.Contains(value, "does not have the correct weapons"):
		return p81Answer(!m.hasAllWeapons(p))
	case strings.Contains(value, "answered zero out of three questions correctly"):
		return p81Answer(m.quizCorrect(p) == 0)
	// The dump flattens the 3-question quiz into one
	// menu, so a single correct answer stands in for
	// all three.
	case strings.Contains(value, "answered one out of three questions correctly"):
		return p81Answer(false)
	case strings.Contains(value, "answered two out of three questions correctly"):
		return p81Answer(false)
	case strings.Contains(value, "answered three out of three questions correctly"):
		return p81Answer(m.quizCorrect(p) >= 1)
	case strings.Contains(value, "if first time speaking"):
		return p81Answer(!myrequeMetFlag(p, myrequeConditionFlag(event.NpcID)))
	case strings.Contains(value, "if speaking again"):
		return p81Answer(myrequeMetFlag(p, myrequeConditionFlag(event.NpcID)))
	case strings.Contains(value, "does not have the weapons"):
		return p81Answer(!m.hasAllWeapons(p))
	case strings.Contains(value, "does have the weapons"):
		return p81Answer(m.hasAllWeapons(p))
	}
	return nil
}

func (m *inSearchOfTheMyreque) meetsSkillRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillAgility) >= myrequeAgilityReq
}

func (m *inSearchOfTheMyreque) natureSpiritComplete(p *game.Player) bool {
	quest := m.rt.questByKey("nature_spirit")
	return quest != nil && quest.IsComplete(p)
}

func (m *inSearchOfTheMyreque) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != myrequeStartHook || event.NPCID != vanstromNPCID {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) != myrequeStageUnstarted {
		return
	}
	if !m.meetsSkillRequirements(p) {
		event.End = true
		p.SendMessage("You need an Agility level of at least 25 to start this quest.")
		return
	}
	if !m.natureSpiritComplete(p) {
		event.End = true
		p.SendMessage("You must complete Nature Spirit to start this quest.")
		return
	}
	m.quest.SetStage(p, myrequeStageStarted)
}

func (m *inSearchOfTheMyreque) handInWeapons(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < myrequeStageMetVeliaf || stage >= myrequeStageDelivered {
		return
	}
	if !m.hasAllWeapons(p) {
		return
	}
	for _, weapon := range myrequeWeapons {
		p81Delete(p, weapon.itemID, weapon.amount)
	}
	m.quest.SetStage(p, myrequeStageDelivered)
}

func (m *inSearchOfTheMyreque) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	if event.StepID == myrequeQuizPassCondition {
		stage := m.quest.GetStage(p)
		if stage >= myrequeStageQuestion && stage < myrequeStageAnswered {
			m.quest.SetStage(p, myrequeStageAnswered)
		}
		return
	}
	if event.StepID == myrequeGiveWeaponsCond {
		m.handInWeapons(p)
		return
	}
	flag, ok := myrequeFirstSpeakingFlags[event.StepID]
	if !ok {
		return
	}
	myrequeSetMetFlag(p, flag)
	if flag == "veliaf_after" {
		// The first-time page already describes the wall
		// and ladder; release the exit leg.
		if m.quest.GetStage(p) == myrequeStageKilled {
			m.quest.SetStage(p, myrequeStageWayOut)
		}
		return
	}
	if m.allMembersMet(p) {
		stage := m.quest.GetStage(p)
		if stage >= myrequeStageMetVeliaf && stage < myrequeStageAccepted {
			m.quest.SetStage(p, myrequeStageAccepted)
		}
	}
}

var myrequeDialogueOption = regexp.MustCompile(`^Dialogue (\d)$`)

func (m *inSearchOfTheMyreque) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text := event.Player, event.Option
	if match := myrequeDialogueOption.FindStringSubmatch(text); match != nil {
		question, _ := strconv.Atoi(match[1])
		p.SetAttribute(myrequeQuizQuestionAt, question)
		return
	}
	question := p81Attr(p, myrequeQuizQuestionAt)
	if myrequeQuizAnswers[question] == text && text != "" {
		p.SetAttribute(myrequeQuizCorrectAtt, m.quizCorrect(p)+1)
		return
	}
	stage := m.quest.GetStage(p)
	if event.NPCID == cyregNPCID && stage == myrequeStageStarted {
		m.quest.SetStage(p, myrequeStageRefused)
		return
	}
	if event.NPCID == curpileNPCID &&
		text == "I've come to help the Myreque. I've brought weapons." {
		if stage >= myrequeStageHollows && stage < myrequeStageQuestion &&
			m.hasAllWeapons(p) {
			m.quest.SetStage(p, myrequeStageQuestion)
		}
		return
	}
	if text == "How do I get out of here again?" && stage == myrequeStageKilled {
		m.quest.SetStage(p, myrequeStageWayOut)
	}
}

func (m *inSearchOfTheMyreque) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch {
	case event.StepID == myrequeShowPouchMessage:
		stage := m.quest.GetStage(p)
		if stage >= myrequeStageRefused && stage < myrequeStagePersuaded {
			m.quest.SetStage(p, myrequeStagePersuaded)
		}
	case event.StepID == myrequePlanksMessage:
		if !p81Has(p, plankItemID, 3) {
			event.Handled = true
			p.SendMessage("You don't have three planks to give him.")
			return
		}
		p81Delete(p, plankItemID, 3)
		if m.quest.GetStage(p) == myrequeStagePersuaded {
			m.quest.SetStage(p, myrequeStagePlanks)
		}
	case event.StepID == myrequeQuizStartAction:
		p.SetAttribute(myrequeQuizCorrectAtt, 0)
		p.SetAttribute(myrequeQuizQuestionAt, 0)
	case myrequeKnockoutMessages[event.StepID]:
		p81Move(p, game.Location{X: 3522, Y: 3285, Z: 0})
	case event.StepID == myrequeCutsceneAction ||
		event.StepID == myrequeSummonAction:
		m.summonHellhound(p)
	}
}

func (m *inSearchOfTheMyreque) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != strangerNPCID || event.Text != "I definitely have!" {
		return
	}
	p := event.Player
	if m.quest.GetStage(p) >= myrequeStageEscaped && !m.quest.IsComplete(p) {
		m.quest.Complete(p, CompleteOptions{})
	}
}

// ---- Skeleton Hellhound ----

func (m *inSearchOfTheMyreque) ensureHellhound(p *game.Player) {
	if m.quest.GetStage(p) != myrequeStageSummoned || m.hound[p] != nil {
		return
	}
	if npc := p81SpawnOwner(m.api, skeletonHellhoundID, myrequeHellhoundSpot, p); npc != nil {
		m.hound[p] = npc
	}
}

func (m *inSearchOfTheMyreque) removeHellhound(p *game.Player) {
	if npc := m.hound[p]; npc != nil && m.api != nil {
		m.api.RemoveNpc(npc)
	}
	delete(m.hound, p)
}

func (m *inSearchOfTheMyreque) summonHellhound(p *game.Player) {
	stage := m.quest.GetStage(p)
	if stage < myrequeStageDelivered {
		return
	}
	if stage < myrequeStageSummoned {
		m.quest.SetStage(p, myrequeStageSummoned)
	}
	m.ensureHellhound(p)
}

func (m *inSearchOfTheMyreque) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || !hellhoundNPCIDs[event.NpcID] {
		return
	}
	p := event.Killer
	if m.quest.GetStage(p) != myrequeStageSummoned {
		return
	}
	m.removeHellhound(p)
	m.quest.SetStage(p, myrequeStageKilled)
	p.SendMessage("You have defeated the Skeleton Hellhound.")
}

// ---- object interactions ----

func (m *inSearchOfTheMyreque) crossBridge(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := m.quest.GetStage(p)
	event.Handled = true
	if stage < myrequeStageHollows {
		p.SendMessage("You have no reason to cross here.")
		return
	}
	if !m.bridgeRepaired(p) {
		p.SendMessage("This bridge looks pretty old. The wooden boards break apart beneath your feet.")
		return
	}
	north := p.Location().Y >= 3430
	dest := game.Location{X: 3503, Y: 3431, Z: event.Location.Z}
	if north {
		dest = game.Location{X: 3502, Y: 3425, Z: event.Location.Z}
	}
	p81Move(p, dest)
}

func (m *inSearchOfTheMyreque) repairBridgeRung(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if m.quest.GetStage(p) < myrequeStageHollows {
		return
	}
	varbit, ok := bridgeRungVarbits[event.ObjectID]
	if !ok {
		varbit, ok = m.firstBrokenRung(p)
	}
	if !ok || m.rungRepaired(p, varbit) {
		p.SendMessage("This bridge run already looks fixed, that's why you're able to stand on it.")
		return
	}
	if !m.hasBridgeMaterials(p) {
		p.SendMessage("You don't have the required materials to fix this part of the bridge.")
		return
	}
	p81Delete(p, plankItemID, 1)
	p81Delete(p, steelNailsItemID, 75)
	m.markRungRepaired(p, varbit)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(varbit, 1)
	}
	p.SendMessage("You repair this part of the rope bridge.")
	if m.bridgeRepaired(p) {
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(3928, 7)
		}
		p.SendMessage("The rope bridge is now fully repaired.")
	}
}

func (m *inSearchOfTheMyreque) useStalagmite(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if event.ClickType == 1 {
		p.SendMessage("It looks like an ordinary stalagmite, however, beyond it you can see that there is a small cave entrance.")
		return
	}
	p81Move(p, game.Location{X: 3505, Y: 9832, Z: 0})
	if m.quest.GetStage(p) == myrequeStageSummoned {
		m.ensureHellhound(p)
	}
}

func (m *inSearchOfTheMyreque) enterSurfaceDoors(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if m.quest.GetStage(p) < myrequeStageAnswered {
		p.SendMessage("There seems to be a strange combination on the door. It would take ages to work it out.")
		return
	}
	p81Move(p, game.Location{X: 3500, Y: 9812, Z: 0})
	p.SendMessage("You push open the doors and descend into the cave.")
}

func (m *inSearchOfTheMyreque) enterHiddenCave(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if m.quest.GetStage(p) < myrequeStageAnswered {
		return
	}
	loc := p.Location()
	if loc.X >= 3502 && loc.Y >= 9829 {
		p81Move(p, game.Location{X: 3500, Y: 9812, Z: 0})
		p.SendMessage("You squeeze back out into the main cave.")
		return
	}
	if m.quest.GetStage(p) == myrequeStageAnswered {
		m.quest.SetStage(p, myrequeStageHideout)
	}
	p81Move(p, game.Location{X: 3505, Y: 9832, Z: 0})
	p.SendMessage("You squeeze through the hidden entrance into the Myreque hideout.")
}

func (m *inSearchOfTheMyreque) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, objectID := event.Player, event.ObjectID
	stage := m.quest.GetStage(p)
	switch {
	case objectID == surfaceDoorsObjectID:
		m.enterSurfaceDoors(event)
	case objectID == caveEntranceObjectID:
		m.enterHiddenCave(event)
	case objectID == ropeBridgeObjectID || objectID == bridgeTreeParentID ||
		bridgeTreeObjectIDs[objectID]:
		m.crossBridge(event)
	case brokenBridgeObjectIDs[objectID]:
		m.repairBridgeRung(event)
	case objectID == stalagmiteObjectID:
		m.useStalagmite(event)
	case objectID == fakeWallObjectID:
		event.Handled = true
		if stage < myrequeStageWayOut {
			p.SendMessage("You see nothing interesting with this wall.")
			return
		}
		p.SendMessage("You search the wall and find the door which Veliaf told you about.")
		if stage == myrequeStageWayOut {
			m.quest.SetStage(p, myrequeStageBasement)
		}
		p81Move(p, game.Location{X: 3477, Y: 9845, Z: 0})
		p.SendMessage("You walk through.")
	case objectID == tavernLadderObjectID:
		event.Handled = true
		p.SendMessage("You climb the ladder out into the outside.")
		if stage == myrequeStageBasement {
			m.quest.SetStage(p, myrequeStageEscaped)
		}
		p81Move(p, game.Location{X: 3495, Y: 3466, Z: 0})
		p.SendMessage("You emerge to the south of the 'Hair of the Dog' tavern in Canifis.")
	case objectID == tavernTrapdoorID:
		event.Handled = true
		if !m.quest.IsComplete(p) {
			p.SendMessage("This trap door seems locked, you're not really sure where it would lead to.")
			return
		}
		p81Move(p, game.Location{X: 3477, Y: 9845, Z: 0})
		p.SendMessage("You open the trapdoor and find yourself in the inn basement.")
	case hideoutDoorObjectIDs[objectID]:
		event.Handled = true
		if stage < myrequeStageAnswered {
			p.SendMessage("There seems to be a strange combination on the door. It would take ages to work it out.")
			return
		}
		if stage == myrequeStageAnswered {
			m.quest.SetStage(p, myrequeStageHideout)
		}
		p81Move(p, game.Location{X: 3500, Y: 9812, Z: 0})
		p.SendMessage("You push open the heavy doors and descend towards the hideout.")
	case objectID == mortTonBoatObjectID:
		event.Handled = true
		if stage < myrequeStagePlanks {
			p.SendMessage("You don't have the boatman's permission to use his boat.")
			return
		}
		hasCharos := false
		if p.Equipment() != nil {
			worn := p.Equipment().Get(game.RingSlot).ID()
			for _, id := range ringOfCharosAItemIDs {
				if worn == id {
					hasCharos = true
				}
			}
		}
		if !hasCharos {
			if !p81Has(p, coinsItemID, 10) {
				p.SendMessage("You need 10 coins to rent the boat.")
				return
			}
			p81Delete(p, coinsItemID, 10)
		}
		if stage == myrequeStagePlanks {
			m.quest.SetStage(p, myrequeStageHollows)
		}
		p81Move(p, game.Location{X: 3498, Y: 3380, Z: 0})
		p.SendMessage("You board the boat and journey to the Hollows.")
		m.rt.emitEvent("transport:swamp-boaty", map[string]any{
			"player": p, "from": "mortton", "to": "hollows",
		})
	case objectID == hollowsBoatObjectID:
		event.Handled = true
		p81Move(p, game.Location{X: 3522, Y: 3285, Z: 0})
		p.SendMessage("You board the boat and journey back to Mort'ton.")
		m.rt.emitEvent("transport:swamp-boaty", map[string]any{
			"player": p, "from": "hollows", "to": "mortton",
		})
	case objectID == hollowsSignObjectID:
		event.Handled = true
		p.SendMessage("The sign reads: 'The Hollows'.")
	}
}

func (m *inSearchOfTheMyreque) handleLogin(p *game.Player) {
	if p == nil {
		return
	}
	m.rt.refreshQuestList(p, false)
	if sender := questSenderOf(p); sender != nil {
		if m.bridgeRepaired(p) {
			for _, varbit := range []int{176, 177, 178} {
				sender.SendVarbit(varbit, 1)
			}
			sender.SendVarbit(3928, 7)
		} else {
			for _, varbit := range []int{176, 177, 178} {
				if m.rungRepaired(p, varbit) {
					sender.SendVarbit(varbit, 1)
				}
			}
		}
	}
	m.ensureHellhound(p)
}

func registerInSearchOfTheMyreque(rt *runtime, api *plugins.Api) *inSearchOfTheMyreque {
	m := &inSearchOfTheMyreque{
		rt: rt, api: api, hound: map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(myrequeBridgeAttr, 0)
	api.PersistAttribute(myrequeQuizCorrectAtt, 0)
	api.PersistAttribute(myrequeQuizQuestionAt, 0)
	for _, flag := range []string{
		"met_sani", "met_harold", "met_radigad",
		"met_polmafi", "met_ivan", "veliaf_after",
	} {
		api.PersistAttribute("quest.in_search_of_the_myreque."+flag, false)
	}
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "in_search_of_the_myreque",
		Name:            "In Search of the Myreque",
		VarpID:          myrequeVarp,
		HasVarp:         true,
		StartedValue:    intPtr(myrequeStageStarted),
		CompletionValue: intPtr(myrequeStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: 600, Label: "Attack"},
			{SkillID: game.SkillDefence, Amount: 600, Label: "Defence"},
			{SkillID: game.SkillStrength, Amount: 600, Label: "Strength"},
			{SkillID: game.SkillHitpoints, Amount: 600, Label: "Hitpoints"},
			{SkillID: game.SkillCrafting, Amount: 600, Label: "Crafting"},
		},
		OtherRewards: []string{
			"Access to the Hollows",
			"A boat shortcut between Mort'ton and the Hollows",
		},
		BuildJournal: m.journal,
		OnReward:     myrequeReward,
	})
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", m.handleCondition)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:line", m.handleLine)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnObjectInteraction(m.handleObjectInteraction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			m.handleLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			m.removeHellhound(event.Player)
		}
	})
	return m
}
