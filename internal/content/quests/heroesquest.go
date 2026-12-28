package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Heroes' Quest (HeroesQuest.Quest.js, 562 lines,
// members). The words come from the "Heroes' Quest"
// transcript page. This plugin supplies the variant
// selector for Achietties and the Phoenix / Black Arm
// contacts, the start hook, the prose-condition answers,
// the three-proof hand-in, Gerrant's slime, the
// blamish-oil / oily-rod crafting, the ice gloves / fire
// feather drops, the Grip keyring and the two candlestick
// hand-ins.
//
// Stages (varp 188): 1 started, 2 Phoenix told by
// Straven, 3 Alfonse, 4 Charlie, 5 Grip (Phoenix), 6
// Phoenix armband; 7 Black Arm told by Katrine, 8 Grubor,
// 9 Trobert's papers, 10 mansion (Grip), 11 candlestick,
// 12 Katrine, 13 Black Arm armband; 15 complete. (Stage
// 11 is STAGE_BLACK_GRIP in upstream's naming for the
// papers hand-over, stage 12 the candlestick taken.)
//
// Gaps (no dump/index support): Gerrant (2891) is not
// indexed, so he is replayed from an interaction; the
// lava-fishing spot (2630) is not in ObjectIdentifiers,
// so raw lava eels must be obtained elsewhere and only
// the cook step is wired. The gang route is the player's
// Shield of Arrav gang (shield-of-arrav.gang): Straven
// and the Phoenix steps are for Phoenix members, Katrine
// and the Black Arm steps for Black Arm members. Each
// gang step is written on the answer that earns it.

const (
	heroesPage              = "Heroes' Quest"
	heroesVarp              = 188
	heroesRequiredQP        = 55
	heroesStageStarted      = 1
	heroesStagePhoenixStrav = 2
	heroesStagePhoenixAlf   = 3
	heroesStagePhoenixChar  = 4
	heroesStagePhoenixGrip  = 5
	heroesStagePhoenixArm   = 6
	heroesStageBlackKatrine = 7
	heroesStageBlackHQ      = 8
	heroesStageBlackPapers  = 9
	heroesStageBlackMansion = 10
	heroesStageBlackGrip    = 11
	heroesStageBlackCandle  = 12
	heroesStageBlackArm     = 13
	heroesStageComplete     = 15

	heroesStartHook       = "quest:heroes-quest:start"
	heroesCompleteAction  = "AVQOM4"
	heroesSlimeAction     = "PTUCAO"
	heroesPapersMessageID = "7k6mux"

	heroesGuildDoorX = 2902

	fireFeatherItemID   = 1583
	cookedLavaEelItemID = 2149
	rawLavaEelItemID    = 2148
	thievesArmbandID    = 1579
	iceGlovesItemID     = 1580
	blamishSlimeItemID  = 1581
	blamishOilItemID    = 1582
	harralanderUnfID    = 97
	oilyRodItemID       = 1585
	gripsKeyringItemID  = 1588
	petesCandlestickID  = 1577
	idPapersItemID      = 1584
	miscKeyItemID       = 1586

	alfonseNPCID  = 4920
	charlieNPCID  = 4921
	garvNPCID     = 4915
	gruborNPCID   = 4916
	trobertNPCID  = 4917
	gripNPCID     = 4919
	gerrantNPCID  = 2891
	iceQueenNPCID = 4922
	firebirdNPCID = 4927
)

var achiettiesNPCIDs = map[int]bool{
	4923: true, 8054: true, 8156: true, 8164: true, 8172: true,
}

var heroesDialogueNPCIDs = func() map[int]bool {
	out := map[int]bool{}
	for id := range achiettiesNPCIDs {
		out[id] = true
	}
	for _, id := range []int{
		stravenNPCID, alfonseNPCID, charlieNPCID, garvNPCID,
		gruborNPCID, trobertNPCID, gripNPCID, katrineNPCID,
		gerrantNPCID, iceQueenNPCID, firebirdNPCID,
	} {
		out[id] = true
	}
	return out
}()

var candlestickChestIDs = map[int]bool{2632: true, 2633: true}

// heroesGuildDoors are the guild door's two leaves, on
// the guild's east wall (x 2902).
var heroesGuildDoors = map[int]bool{2624: true, 2625: true}

// heroesRequiredQuests must be complete before Achietties
// will talk about membership.
var heroesRequiredQuests = []string{
	"shield_of_arrav", "lost_city", "merlins_crystal", "dragon_slayer_i",
}

type heroesSkillRequirement struct {
	skill int
	level int
	label string
}

// Wiki: 53 Cooking, 53 Fishing, 50 Mining, 25 Herblore.
var heroesRequiredSkills = []heroesSkillRequirement{
	{game.SkillCooking, 53, "Cooking"},
	{game.SkillFishing, 53, "Fishing"},
	{game.SkillMining, 50, "Mining"},
	{game.SkillHerblore, 25, "Herblore"},
}

var heroesBlackArmour = []int{1165, 1125, 1077}

type heroesQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (h *heroesQuest) hasAllProofs(p *game.Player) bool {
	return p81Has(p, fireFeatherItemID, 1) &&
		p81Has(p, cookedLavaEelItemID, 1) &&
		p81Has(p, thievesArmbandID, 1)
}

// gangOf is Shield of Arrav's gang attribute: 1 Phoenix,
// 2 Black Arm. Heroes' Quest needs Shield of Arrav done,
// so it is always set.
func (h *heroesQuest) gangOf(p *game.Player) int {
	return p81Attr(p, shieldGangAttr)
}

func (h *heroesQuest) wearingBlackArmour(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for _, id := range heroesBlackArmour {
		if !p.Equipment().Contains(id) {
			return false
		}
	}
	return true
}

// handleChoice: the gang steps are written on the answer
// that earns them (the choices and lines of the
// transcript), not when a conversation opens, so a wrong
// password or a declined mission moves nothing. Straven's
// variant has no menu and writes when it is picked.
func (h *heroesQuest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	stage := h.quest.GetStage(p)
	switch {
	case npcID == alfonseNPCID && stage == heroesStagePhoenixStrav &&
		option == "Do you sell Gherkins?":
		h.quest.SetStage(p, heroesStagePhoenixAlf)
	case npcID == charlieNPCID && stage == heroesStagePhoenixAlf &&
		option == "I want to steal Scarface Pete's candlesticks.":
		h.quest.SetStage(p, heroesStagePhoenixChar)
	case npcID == katrineNPCID && stage == heroesStageStarted &&
		h.gangOf(p) == gangBlackArm &&
		option == "Is there any way I can get the rank of master thief?":
		h.quest.SetStage(p, heroesStageBlackKatrine)
	case npcID == gruborNPCID && stage == heroesStageBlackKatrine &&
		option == "Four leaved clover.":
		h.quest.SetStage(p, heroesStageBlackHQ)
	case npcID == trobertNPCID && option == "I volunteer to undertake that mission!":
		// Trobert hands over the Id papers here (no item
		// step in the transcript); a lost set comes from
		// him again, up to the hand-over to Grip.
		if stage != heroesStageBlackHQ && stage != heroesStageBlackPapers &&
			stage != heroesStageBlackMansion {
			return
		}
		if !p81Has(p, idPapersItemID, 1) {
			giveReward(p, idPapersItemID, 1)
			// A full bag takes nothing (the papers drop
			// under the player through forceAdd; upstream
			// stays on the same stage when they did not
			// land in the bag).
			if !p81Has(p, idPapersItemID, 1) {
				p.SendMessage("You don't have room for the I.D. papers. Make some space and ask Trobert again.")
				return
			}
		}
		if stage == heroesStageBlackHQ {
			h.quest.SetStage(p, heroesStageBlackPapers)
		}
	}
}

// handleLine: Garv lets a Hartigen in black armour with
// the papers through on his "You'd better come in then"
// line.
func (h *heroesQuest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != garvNPCID ||
		!strings.HasPrefix(event.Text, "You'd better come in then") {
		return
	}
	p := event.Player
	if h.quest.GetStage(p) != heroesStageBlackPapers {
		return
	}
	event.After = func() {
		if h.quest.GetStage(p) == heroesStageBlackPapers {
			h.quest.SetStage(p, heroesStageBlackMansion)
		}
	}
}

func heroesJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= heroesStageComplete {
		return []string{
			"<str>I proved myself worthy of the Heroes' Guild.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{"I can start this quest by talking to <col=800000>Achietties</col> by the entrance to the <col=800000>Heroes' Guild</col>, between <col=800000>Taverley</col> and <col=800000>Burthorpe</col>."}
	}
	strike := func(done bool, text string) string {
		if done {
			return "<str>" + text + "</str>"
		}
		return text
	}
	return []string{
		"Achietties requires three proofs:",
		strike(p81Has(p, fireFeatherItemID, 1), "An Entranan firebird feather"),
		strike(p81Has(p, cookedLavaEelItemID, 1), "A cooked lava eel"),
		strike(stage == heroesStagePhoenixArm || stage >= heroesStageBlackArm ||
			p81Has(p, thievesArmbandID, 1), "A master thief's armband"),
		"Work with your Shield of Arrav gang contacts in Brimhaven.",
	}
}

func heroesReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	skills := p.Skills()
	skills.AddExperiences(game.SkillAttack, 3075)
	skills.AddExperiences(game.SkillDefence, 3075)
	skills.AddExperiences(game.SkillStrength, 3075)
	skills.AddExperiences(game.SkillHitpoints, 3075)
	skills.AddExperiences(game.SkillRanged, 2075)
	skills.AddExperiences(game.SkillFishing, 2725)
	skills.AddExperiences(game.SkillCooking, 2825)
	skills.AddExperiences(game.SkillWoodcutting, 1575)
	skills.AddExperiences(game.SkillFiremaking, 1575)
	skills.AddExperiences(game.SkillSmithing, 2275)
	skills.AddExperiences(game.SkillMining, 2575)
	skills.AddExperiences(game.SkillHerblore, 1325)
}

func (h *heroesQuest) achiettiesVariant(p *game.Player) string {
	if h.hasAllProofs(p) {
		return "handing-in-the-items-speaking-to-achietties"
	}
	if p81Has(p, rawLavaEelItemID, 1) && !p81Has(p, cookedLavaEelItemID, 1) {
		return "handing-in-the-items-trying-to-hand-in-an-uncooked-lava-eel"
	}
	return "the-greatest-heroes-of-the-land-talking-to-achietties-or-trying-to-enter-the-guild-again-without-the-three-items"
}

func (h *heroesQuest) stravenVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	// Straven also fronts Shield of Arrav's Phoenix Gang;
	// defer until Heroes' Quest begins.
	if stage < heroesStageStarted {
		return nil
	}
	if stage == heroesStageStarted {
		if h.gangOf(p) != gangPhoenix {
			return nil
		}
		h.quest.SetStage(p, heroesStagePhoenixStrav)
		return p81Variant(heroesPage, "master-thieves-armband-phoenix-gang-talking-to-straven")
	}
	if stage == heroesStagePhoenixGrip && p81Has(p, petesCandlestickID, 1) {
		p81Delete(p, petesCandlestickID, 1)
		if !p81Has(p, thievesArmbandID, 1) {
			p81Give(p, thievesArmbandID, 1)
		}
		h.quest.SetStage(p, heroesStagePhoenixArm)
		return p81Variant(heroesPage, "master-thieves-armband-phoenix-gang-handing-in-pete-s-candlestick")
	}
	if stage == heroesStagePhoenixGrip {
		return p81Variant(heroesPage, "master-thieves-armband-phoenix-gang-attempting-to-hand-in-pete-s-candlestick-if-you-ve-obtained-it-too-early")
	}
	if stage >= heroesStagePhoenixArm && !p81Has(p, thievesArmbandID, 1) {
		return p81Variant(heroesPage, "master-thieves-armband-phoenix-gang-talking-to-straven-after-the-quest-without-having-a-master-thief-armband")
	}
	return p81Variant(heroesPage, "master-thieves-armband-phoenix-gang-talking-to-straven-again")
}

func (h *heroesQuest) katrineVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	// Katrine also fronts Shield of Arrav's Black Arm
	// Gang; defer until Heroes' Quest begins.
	if stage < heroesStageStarted {
		return nil
	}
	if stage == heroesStageBlackCandle && p81Has(p, petesCandlestickID, 1) {
		p81Delete(p, petesCandlestickID, 1)
		if !p81Has(p, thievesArmbandID, 1) {
			p81Give(p, thievesArmbandID, 1)
		}
		h.quest.SetStage(p, heroesStageBlackArm)
		return p81Variant(heroesPage, "master-thieves-armband-black-arm-gang-handing-in-pete-s-candlestick")
	}
	if stage == heroesStageBlackCandle {
		return p81Variant(heroesPage, "master-thieves-armband-black-arm-gang-attempting-to-hand-in-pete-s-candlestick-if-you-ve-obtained-it-too-early")
	}
	if h.gangOf(p) != gangBlackArm {
		return nil
	}
	return p81Variant(heroesPage, "master-thieves-armband-black-arm-gang-katrine-s-request")
}

func (h *heroesQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := h.quest.GetStage(p)
	variant := func(name string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(heroesPage, name)
	}
	switch {
	case achiettiesNPCIDs[npcID]:
		if stage >= heroesStageComplete {
			return nil // no post-quest transcript (gap)
		}
		if stage >= heroesStageStarted {
			return variant(h.achiettiesVariant(p))
		}
		return variant("the-greatest-heroes-of-the-land-talking-to-achietties-or-trying-to-enter-the-guild")
	case npcID == stravenNPCID:
		return h.stravenVariant(p)
	case npcID == katrineNPCID:
		return h.katrineVariant(p)
	case npcID == alfonseNPCID:
		if stage == heroesStagePhoenixStrav {
			return variant("master-thieves-armband-phoenix-gang-talking-to-alfonse")
		}
		return variant("master-thieves-armband-phoenix-gang-trying-to-go-into-the-kitchen-early")
	case npcID == charlieNPCID:
		if stage == heroesStagePhoenixAlf {
			return variant("master-thieves-armband-phoenix-gang-talking-to-charlie")
		}
		return nil
	case npcID == garvNPCID:
		if stage == heroesStageBlackPapers {
			return variant("master-thieves-armband-black-arm-gang-infiltration")
		}
		return variant("master-thieves-armband-phoenix-gang-talking-to-garv")
	case npcID == gruborNPCID:
		if stage == heroesStageBlackKatrine {
			return variant("master-thieves-armband-black-arm-gang-talking-to-grubor")
		}
		if stage >= heroesStageBlackHQ && stage < heroesStageComplete {
			return variant("master-thieves-armband-black-arm-gang-talking-to-grubor-again")
		}
		return variant("master-thieves-armband-phoenix-gang-trying-to-enter-grubor-s-house")
	case npcID == trobertNPCID:
		if stage == heroesStageBlackHQ ||
			((stage == heroesStageBlackPapers || stage == heroesStageBlackMansion) &&
				!p81Has(p, idPapersItemID, 1)) {
			return variant("master-thieves-armband-black-arm-gang-trobert-s-plan")
		}
		if stage == heroesStageBlackPapers {
			return variant("master-thieves-armband-black-arm-gang-talking-to-trobert-again")
		}
		return nil
	case npcID == gripNPCID:
		if stage == heroesStageBlackMansion {
			return variant("master-thieves-armband-black-arm-gang-reporting-in")
		}
		if stage >= heroesStageBlackGrip && stage < heroesStageComplete {
			return variant("master-thieves-armband-black-arm-gang-when-searching-through-his-drinks-cabinet")
		}
		return nil
	}
	return nil
}

func (h *heroesQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !heroesDialogueNPCIDs[event.NpcID] {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "not wearing black armour"):
		return p81Answer(!h.wearingBlackArmour(p))
	case strings.Contains(value, "wearing black armour"):
		return p81Answer(h.wearingBlackArmour(p))
	case strings.Contains(value, "do not have the id papers") ||
		strings.Contains(value, "lost the id papers"):
		return p81Answer(!p81Has(p, idPapersItemID, 1))
	case strings.Contains(value, "has the id papers"):
		return p81Answer(p81Has(p, idPapersItemID, 1))
	case strings.Contains(value, "does not have a miscellaneous key"):
		return p81Answer(!p81Has(p, miscKeyItemID, 1))
	case strings.Contains(value, "has a miscellaneous key"):
		return p81Answer(p81Has(p, miscKeyItemID, 1))
	case strings.Contains(value, "skill levels are lower than the quest requirements"):
		return p81Answer(false)
	case strings.Contains(value, "full inventory"):
		return p81Answer(false)
	case strings.Contains(value, "quest requirements to start"):
		return p81Answer(!h.meetsRequirements(p))
	}
	return nil
}

func (h *heroesQuest) questComplete(p *game.Player, key string) bool {
	quest := h.rt.questByKey(key)
	return quest != nil && quest.IsComplete(p)
}

func (h *heroesQuest) missingSkillRequirements(p *game.Player) []heroesSkillRequirement {
	var missing []heroesSkillRequirement
	for _, requirement := range heroesRequiredSkills {
		if p.Skills().MaxLevel(requirement.skill) < requirement.level {
			missing = append(missing, requirement)
		}
	}
	return missing
}

func (h *heroesQuest) notifyRequirements(p *game.Player) {
	for _, requirement := range h.missingSkillRequirements(p) {
		p.SendMessage("You need a " + requirement.label +
			" level of at least " + itoa(requirement.level) +
			" to start this quest.")
	}
}

// meetsRequirements is the start gate: 55 quest points,
// the four prerequisite quests and the skill levels.
func (h *heroesQuest) meetsRequirements(p *game.Player) bool {
	if attrInt(p.GetAttribute(questPointsAttribute)) < heroesRequiredQP {
		return false
	}
	for _, key := range heroesRequiredQuests {
		if !h.questComplete(p, key) {
			return false
		}
	}
	return len(h.missingSkillRequirements(p)) == 0
}

func (h *heroesQuest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !achiettiesNPCIDs[event.NPCID] || event.Hook != heroesStartHook {
		return
	}
	p := event.Player
	if !h.meetsRequirements(p) {
		if h.quest.GetStage(p) == 0 {
			h.notifyRequirements(p)
		}
		return
	}
	if h.quest.GetStage(p) < heroesStageStarted {
		h.quest.SetStage(p, heroesStageStarted)
	}
}

func (h *heroesQuest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if stepID == heroesSlimeAction && npcID == gerrantNPCID {
		if !p81Has(p, blamishSlimeItemID, 1) {
			p81Give(p, blamishSlimeItemID, 1)
			p.SendMessage("Gerrant gives you a jar of blamish snail slime.")
		}
		return
	}
	if stepID == heroesPapersMessageID && npcID == gripNPCID {
		if h.quest.GetStage(p) == heroesStageBlackMansion &&
			p81Has(p, idPapersItemID, 1) {
			p81Delete(p, idPapersItemID, 1)
			h.quest.SetStage(p, heroesStageBlackGrip)
		}
		return
	}
	if !achiettiesNPCIDs[npcID] || stepID != heroesCompleteAction {
		return
	}
	if h.quest.IsComplete(p) || !h.hasAllProofs(p) {
		return
	}
	p81Delete(p, fireFeatherItemID, 1)
	p81Delete(p, cookedLavaEelItemID, 1)
	p81Delete(p, thievesArmbandID, 1)
	h.quest.Complete(p, CompleteOptions{})
}

// handleGerrant: Gerrant is not indexed for this page;
// replay the lava-eel conversation.
func (h *heroesQuest) handleGerrant(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != gerrantNPCID {
		return false
	}
	p := event.Player
	if h.quest.GetStage(p) < heroesStageStarted {
		return false
	}
	variant := "cooked-lava-eel-talking-to-gerrant"
	if p81Has(p, blamishSlimeItemID, 1) || p81Has(p, blamishOilItemID, 1) ||
		p81Has(p, oilyRodItemID, 1) {
		variant = "cooked-lava-eel-talking-to-gerrant-again-with-blamish-snail-slime-blamish-oil-or-an-oily-fishing-rod"
	}
	h.rt.startTranscript(p, gerrantNPCID, heroesPage, variant, event.NPC)
	return true
}

const (
	blamishOilLevel = 25
	blamishOilXP    = 80
)

// handleSlimeOnPotion: blamish slime + unfinished
// harralander potion -> blamish oil (25 Herblore, 80 XP;
// the refusal is the Herblore plugin's combine line).
func (h *heroesQuest) handleSlimeOnPotion(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !ids[blamishSlimeItemID] || !ids[harralanderUnfID] {
		return
	}
	p := event.Player
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillHerblore) < blamishOilLevel {
		p.SendMessage("You need a Herblore level of 25 to combine those.")
		return
	}
	p81Delete(p, blamishSlimeItemID, 1)
	p81Delete(p, harralanderUnfID, 1)
	p81Give(p, blamishOilItemID, 1)
	p.Skills().AddExperiences(game.SkillHerblore, blamishOilXP)
	p.SendMessage("You mix the slime into your potion.")
}

// handleOilOnRod: blamish oil + fishing rod -> oily
// fishing rod.
func (h *heroesQuest) handleOilOnRod(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !ids[blamishOilItemID] || !ids[fishingRodItemID] {
		return
	}
	p := event.Player
	p81Delete(p, blamishOilItemID, 1)
	p81Delete(p, fishingRodItemID, 1)
	p81Give(p, oilyRodItemID, 1)
	p.SendMessage("You rub the oil into the fishing rod.")
	event.Handled = true
}

func (h *heroesQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	switch event.NpcID {
	case iceQueenNPCID:
		if h.quest.GetStage(p) >= heroesStageStarted &&
			!p81Has(p, iceGlovesItemID, 1) {
			p81Give(p, iceGlovesItemID, 1)
			p.SendMessage("You take the Queen of Ice's gloves.")
		}
	case firebirdNPCID:
		if h.quest.GetStage(p) >= heroesStageStarted &&
			!p81Has(p, fireFeatherItemID, 1) {
			p81Give(p, fireFeatherItemID, 1)
			p.SendMessage("The firebird's feather is cool enough to take.")
		}
	case gripNPCID:
		stage := h.quest.GetStage(p)
		// Only this kill gives a keyring, and stage 5
		// moves on, so a lost one comes from him again.
		lost := stage == heroesStagePhoenixGrip &&
			!p81Has(p, gripsKeyringItemID, 1) &&
			!p81Has(p, petesCandlestickID, 1)
		if stage != heroesStagePhoenixChar && stage != heroesStageBlackGrip && !lost {
			return
		}
		// "Once he dies, pick up Grip's keyring": a full
		// bag leaves it on the ground (forceAdd).
		if !p81Has(p, gripsKeyringItemID, 1) {
			giveReward(p, gripsKeyringItemID, 1)
		}
		if stage == heroesStagePhoenixChar {
			h.quest.SetStage(p, heroesStagePhoenixGrip)
		}
	}
}

// handleChestItem: the candlestick chest opens with
// Grip's keyring.
func (h *heroesQuest) handleChestItem(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if !candlestickChestIDs[event.ObjectID] || event.ItemID != gripsKeyringItemID {
		return
	}
	p := event.Player
	stage := h.quest.GetStage(p)
	// Only this chest gives a candlestick, and stage 12
	// moves on, so a lost one comes from it again.
	lost := stage == heroesStageBlackCandle && !p81Has(p, petesCandlestickID, 1)
	if stage != heroesStagePhoenixGrip && stage != heroesStageBlackGrip && !lost {
		return
	}
	if !p81Has(p, petesCandlestickID, 1) && p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		event.Handled = true
		return
	}
	if !p81Has(p, petesCandlestickID, 1) {
		p81Give(p, petesCandlestickID, 1)
	}
	p.SendMessage("You unlock the chest and take Scarface Pete's candlestick.")
	if stage == heroesStageBlackGrip {
		h.quest.SetStage(p, heroesStageBlackCandle)
	}
	event.Handled = true
}

// handleItemAction cooks a raw lava eel (the eel itself
// is obtained elsewhere).
func (h *heroesQuest) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ItemID != rawLavaEelItemID {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "cook") {
		return
	}
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillCooking) < 53 {
		return
	}
	p81Delete(p, rawLavaEelItemID, 1)
	p81Give(p, cookedLavaEelItemID, 1)
	p.Skills().AddExperiences(game.SkillCooking, 140)
	p.SendMessage("You cook the lava eel.")
	event.Handled = true
}

// guardGuildDoor: the Heroes' Guild is only accessible
// to members who have completed the Heroes' Quest. Its
// door (2624/2625 at 2902,3510-3511) is refused going
// in; anyone inside may always leave. The generic Doors
// plugin asks door:toggle before opening any door.
func (h *heroesQuest) guardGuildDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if !heroesGuildDoors[request.ObjectID] {
		return
	}
	p := request.Player
	if h.quest.IsComplete(p) || p.Location().X < heroesGuildDoorX {
		return
	}
	request.Handled = true
	p.SendMessage("You need to complete the Heroes' Quest before you can enter the Heroes' Guild.")
}

func registerHeroesQuest(rt *runtime, api *plugins.Api) *heroesQuest {
	h := &heroesQuest{rt: rt, api: api}
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "heroes_quest",
		Name:            "Heroes' Quest",
		VarpID:          heroesVarp,
		HasVarp:         true,
		StartedValue:    intPtr(heroesStageStarted),
		CompletionValue: intPtr(heroesStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: 3075, Label: "Attack"},
			{SkillID: game.SkillDefence, Amount: 3075, Label: "Defence"},
			{SkillID: game.SkillStrength, Amount: 3075, Label: "Strength"},
			{SkillID: game.SkillHitpoints, Amount: 3075, Label: "Hitpoints"},
			{SkillID: game.SkillRanged, Amount: 2075, Label: "Ranged"},
			{SkillID: game.SkillFishing, Amount: 2725, Label: "Fishing"},
			{SkillID: game.SkillCooking, Amount: 2825, Label: "Cooking"},
			{SkillID: game.SkillWoodcutting, Amount: 1575, Label: "Woodcutting"},
			{SkillID: game.SkillFiremaking, Amount: 1575, Label: "Firemaking"},
			{SkillID: game.SkillSmithing, Amount: 2275, Label: "Smithing"},
			{SkillID: game.SkillMining, Amount: 2575, Label: "Mining"},
			{SkillID: game.SkillHerblore, Amount: 1325, Label: "Herblore"},
		},
		RewardItemID:    intPtr(thievesArmbandID),
		RewardItemLabel: "A master thief's armband",
		OtherRewards:    []string{"Access to the Heroes' Guild", "Access to the Fountain of Heroes"},
		BuildJournal:    heroesJournal,
		OnReward:        heroesReward,
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", h.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnNpcInteraction("Gerrant", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.handleGerrant,
	})
	noted := false
	api.OnItemOnItem(h.handleSlimeOnPotion, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(h.handleOilOnRod, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnItemOnObject(h.handleChestItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(h.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnCustomEvent("door:toggle", h.guardGuildDoor)
	return h
}
