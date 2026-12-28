package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Family Crest (FamilyCrest.Quest.js, 501 lines,
// members). The words come from the "Family Crest"
// transcript page. Dimintheis, Caleb, Avan (as "Man", id
// 385), Boot, Johnathon and the Gem trader are indexed,
// so this plugin supplies the by-stage variant selector,
// the prose-condition answers, the start hook and the
// crest hand-in completion action. Stage machine (varp
// 148) ported from xrsps: 1 Dimintheis, 2 Caleb, 3
// Caleb's piece, 4 seeking Avan, 5 gem trader, 6 Avan, 7
// Boot, 8 Avan's piece, 9 Johnathon, 10 cured, 11
// complete.
//
// Ported interactions: crest-piece assembly (item on
// item), antipoison on Johnathon, mining perfect gold
// (object 11371), the fish/jewellery exchanges and the
// stage transitions driven by the transcript's
// choice/condition/message steps. Chronozon's four Blast
// spells print the wiki weakening message and Chronozon
// cannot die (he returns to full health) until the
// killer has landed all four. The first gauntlet
// enchantment is free, later changes cost 25,000 coins.
// The Witchaven lever/doors puzzle (aux varp 149) is not
// wired (upstream gap).
//
// Chronozon's weakening gate runs on OnCombatHitDamage:
// upstream's onNpcHitModify is unported in Go and the
// Horror from the Deep precedent carries the same facts
// (combat type, accuracy, damage, PendingHit spell).

const (
	familyPage              = "Family Crest"
	familyVarp              = 148
	familyStageDimintheis   = 1
	familyStageCaleb        = 2
	familyStageCalebPiece   = 3
	familyStageSeekingAvan  = 4
	familyStageGemTrader    = 5
	familyStageAvan         = 6
	familyStageBoot         = 7
	familyStageAvanPiece    = 8
	familyStageJohnathon    = 9
	familyStageCured        = 10
	familyStageComplete     = 11
	familyStartHook         = "quest:family-crest:start"
	familyCompleteActionID  = "QH4WTh" // "Congratulations! Quest complete!"
	familyGoldRockRegionX   = 42
	familyGoldRockRegionY   = 151
	familyGauntletCost      = 25000
	familyGoldRocksObjectID = 11371

	familySteelGauntletsID   = 778
	familyCookingGauntletsID = 775
	familyGoldsmithGauntlets = 776
	familyChaosGauntletsID   = 777
	familyCalebCrestID       = 779
	familyAvanCrestID        = 780
	familyJohnathonCrestID   = 781
	familyCrestItemID        = 782
	familyPerfectRingID      = 773
	familyPerfectNecklaceID  = 774
	familyPerfectGoldOreID   = 446
	familyGemTraderNPCID     = 2874
	familyBootNPCID          = 4985
	familyChronozonNPCID     = 4987

	// Choice texts (the transcript dump gives these
	// options no ids) and the message / condition step
	// ids that carry the stage transitions or hand-ins.
	familyCalebFishChoice      = "ok, i will get those"
	familyCalebBrothersChoice  = "what happened to the rest of it"
	familyGemTraderAvanChoice  = "avan fitzharmon"
	familyAvanIntroChoice      = "looking for a man named avan"
	familyBootGoldChoice       = "high quality gold"
	familyCalebFishMessageID   = "1xC7CR"
	familyCalebPieceReturnID   = "OvmzYQ"
	familyAvanJewelleryID      = "S9wqPO"
	familyJohnathonIntroID     = "gvVeH_"
	familyCalebAvanConditionID = "wAM0xw"
)

var familyDimintheisIDs = map[int]bool{4984: true, 12629: true}
var familyCalebIDs = map[int]bool{4317: true, 5433: true}
var familyAvanIDs = map[int]bool{385: true, 386: true, 387: true}
var familyJohnathonIDs = map[int]bool{5443: true, 5445: true}

var familyGauntletIDs = []int{
	familySteelGauntletsID, familyCookingGauntletsID,
	familyGoldsmithGauntlets, familyChaosGauntletsID,
}

var familyCrestPartIDs = []int{
	familyCalebCrestID, familyAvanCrestID, familyJohnathonCrestID,
}

var familyFishIDs = []int{315, 329, 361, 365, 373}

var familyAntipoisonIDs = map[int]bool{
	179: true, 177: true, 175: true, 2446: true, // antipoison (1)-(4)
	185: true, 183: true, 181: true, 2448: true, // superantipoison
	10931: true, 10929: true, 10927: true, 10925: true, // sanfew serum
}

// familyBlastElements: spell ids from CombatSpells.ts;
// Chronozon's weakening is per element.
var familyBlastElements = map[int]string{
	1172: "wind", 1175: "water", 1177: "earth", 1181: "fire",
}

type familyImbue struct {
	target int
	free   bool
}

// familyImbueSteps: message-step ids of each brother's
// imbue: the free first one (post-quest page) and the
// paid change (standard page).
var familyImbueSteps = map[string]familyImbue{
	"MOcYDq": {familyCookingGauntletsID, true},
	"Ajs0NX": {familyCookingGauntletsID, false},
	"P09-0v": {familyGoldsmithGauntlets, true},
	"aGBezT": {familyGoldsmithGauntlets, false},
	"oicU8Z": {familyChaosGauntletsID, true},
	"CWShbu": {familyChaosGauntletsID, false},
}

// Wiki: 59 Magic, 40 Mining, 40 Smithing, 40 Crafting.
var familyRequiredSkills = []struct {
	skill, level int
	label        string
}{
	{game.SkillMagic, 59, "Magic"},
	{game.SkillMining, 40, "Mining"},
	{game.SkillSmithing, 40, "Smithing"},
	{game.SkillCrafting, 40, "Crafting"},
}

type familyCrest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// weakened is Chronozon's per-player Blast elements
	// landed (the TS WeakMap).
	weakened map[*game.Player]map[string]bool
}

// Any pickaxe the player can use, as Mining judges them
// (crystal, infernal, 3rd age... not only bronze to
// rune).
func (f *familyCrest) hasPickaxe(p *game.Player) bool {
	request := &mining.BestPickaxeRequest{Player: p}
	f.rt.emitEvent("mining:best-pickaxe", request)
	return request.Pickaxe != nil
}

func familyJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Dimintheis</col> in south-east Varrock.",
			"",
			"I will need level 40 Mining, Smithing and Crafting, and level 59 Magic.",
		}
	}
	if stage >= familyStageComplete {
		return []string{
			"<str>I restored the Fitzharmon family crest.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	lines := []string{"<str>I agreed to restore the Fitzharmon family crest.</str>", ""}
	switch stage {
	case familyStageDimintheis:
		lines = append(lines, "I should find <col=800000>Caleb</col>, a chef beyond White Wolf Mountain.")
	case familyStageCaleb:
		lines = append(lines, "Caleb needs cooked shrimp, salmon, tuna, bass and swordfish.")
	case familyStageCalebPiece:
		lines = append(lines, "I have Caleb's piece. I should ask him where his brothers went.")
	case familyStageSeekingAvan:
		lines = append(lines, "A trader in <col=800000>Al Kharid</col> may know where Avan is.")
	case familyStageGemTrader:
		lines = append(lines, "I should find <col=800000>Avan</col> near the Al Kharid mine.")
	case familyStageAvan:
		lines = append(lines, "I should ask <col=800000>Boot</col> in the Dwarven Mine about perfect gold.")
	case familyStageBoot:
		lines = append(lines, "I need a perfect ruby ring and necklace for Avan.")
	case familyStageAvanPiece:
		lines = append(lines, "I should cure <col=800000>Johnathon</col> at the Jolly Boar Inn.")
	case familyStageJohnathon:
		lines = append(lines, "Johnathon needs a dose of poison cure.")
	case familyStageCured:
		lines = append(lines, "I must weaken Chronozon with all four Blast spells, kill him, and restore the crest.")
	}
	return lines
}

// The 3 November 2026 update's quest XP (Wiki:
// Update:Quest Month Kick Off), paid on completion; held
// back for a completion not played through
// (experience: false). The listed reward is the
// gauntlets, granted by the runtime.
func familyReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if !opts.experience() {
		return
	}
	p.Skills().AddExperiences(game.SkillMining, 2000)
	p.Skills().AddExperiences(game.SkillSmithing, 2000)
	p.Skills().AddExperiences(game.SkillCrafting, 2000)
}

// Plain steel gauntlets get the free first imbue;
// otherwise the brother's paid 25,000 coin change.
func familyGauntletPage(p *game.Player, brother, freeVariant string) *plugins.NpcDialogueVariantChoice {
	if p81Has(p, familySteelGauntletsID, 1) {
		return p81Variant(familyPage, freeVariant)
	}
	return p81Variant(brother, "standard-dialogue-after-completing-family-crest")
}

func (f *familyCrest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := f.quest.GetStage(p)
	page := func(variant string) *plugins.NpcDialogueVariantChoice {
		return p81Variant(familyPage, variant)
	}

	if familyDimintheisIDs[npcID] {
		if stage >= familyStageComplete {
			return p81Variant("Dimintheis", "standard-dialogue-after-completing-family-crest")
		}
		if p81Has(p, familyCrestItemID, 1) {
			return page("the-crest-reassembled-talking-to-dimintheis")
		}
		if stage >= familyStageCalebPiece {
			return page("starting-off-dimintheis-talking-to-dimintheis-again-after-obtaining-a-crest-piece")
		}
		if stage >= familyStageDimintheis {
			return page("starting-off-dimintheis-talking-to-dimintheis-again")
		}
		return page("starting-off-dimintheis")
	}

	if familyCalebIDs[npcID] {
		if stage >= familyStageComplete {
			return familyGauntletPage(p, "Caleb", "post-quest-dialogue-talking-to-caleb-after-the-quest")
		}
		if p81Has(p, familyCrestItemID, 1) {
			return page("caleb-talking-to-caleb-after-assembling-the-family-crest")
		}
		if stage >= familyStageCalebPiece {
			return page("caleb-talking-to-caleb-again-after-obtaining-the-first-crest-piece")
		}
		if stage >= familyStageCaleb {
			return page("caleb-talking-to-caleb-again")
		}
		if stage >= familyStageDimintheis {
			return page("caleb")
		}
		return nil
	}

	if npcID == familyGemTraderNPCID && stage == familyStageSeekingAvan {
		return page("avan-talking-to-the-gem-trader")
	}

	if familyAvanIDs[npcID] {
		if stage >= familyStageComplete {
			return familyGauntletPage(p, "Avan", "post-quest-dialogue-talking-to-avan-after-the-quest")
		}
		if stage >= familyStageAvanPiece {
			return page("avan-talking-to-avan-after-getting-his-crest-piece")
		}
		if stage >= familyStageBoot {
			if p81Has(p, familyPerfectRingID, 1) && p81Has(p, familyPerfectNecklaceID, 1) {
				return page("avan-talking-to-avan-after-talking-to-boot-if-the-player-has-the-jewellery")
			}
			return page("avan-talking-to-avan-after-talking-to-boot-if-the-player-has-not-made-the-jewellery")
		}
		if stage >= familyStageAvan {
			return page("avan-talking-to-avan-talking-to-avan-again")
		}
		if stage >= familyStageGemTrader {
			return page("avan-talking-to-avan")
		}
		if stage >= familyStageSeekingAvan {
			return page("avan-talking-to-avan-man-before-talking-to-the-gem-trader")
		}
		return nil
	}

	if npcID == familyBootNPCID && stage == familyStageAvan {
		return page("avan-boot")
	}

	if familyJohnathonIDs[npcID] {
		if stage >= familyStageComplete {
			return familyGauntletPage(p, "Johnathon", "post-quest-dialogue-talking-to-johnathon-after-the-quest")
		}
		if stage >= familyStageCured {
			return page("johnathon-talking-to-johnathon-again-2")
		}
		if stage >= familyStageJohnathon {
			return page("johnathon-talking-to-johnathon-again")
		}
		if stage >= familyStageAvanPiece {
			return page("johnathon")
		}
		return nil
	}

	return nil
}

func (f *familyCrest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	stage := f.quest.GetStage(p)
	if familyCalebIDs[event.NpcID] {
		cooking := p81Has(p, familyCookingGauntletsID, 1)
		other := false
		for _, id := range familyGauntletIDs {
			if id != familyCookingGauntletsID && p81Has(p, id, 1) {
				other = true
			}
		}
		if strings.Contains(value, "already has a pair of cooking gauntlets") {
			return p81Answer(cooking)
		}
		if strings.Contains(value, "does not have any other gauntlets") {
			return p81Answer(!cooking && !other)
		}
		if strings.Contains(value, "has another set of gauntlets") {
			return p81Answer(!cooking && other)
		}
		if strings.Contains(value, "does not have enough coins") {
			return p81Answer(!p81Has(p, coinsItemID, familyGauntletCost))
		}
	}
	allFish := true
	for _, id := range familyFishIDs {
		if !p81Has(p, id, 1) {
			allFish = false
		}
	}
	allParts := true
	for _, id := range familyCrestPartIDs {
		if !p81Has(p, id, 1) {
			allParts = false
		}
	}
	switch {
	case strings.Contains(value, "lacks one or more requirements"):
		return p81Answer(false)
	case strings.Contains(value, "does not have all the fish"):
		return p81Answer(!allFish)
	case strings.Contains(value, "has all the fish"):
		return p81Answer(allFish)
	case strings.Contains(value, "before finding avan"):
		return p81Answer(stage < familyStageSeekingAvan)
	case strings.Contains(value, "player has the first piece"):
		return p81Answer(p81Has(p, familyCalebCrestID, 1))
	case strings.Contains(value, "player has lost the crest piece"):
		return p81Answer(!p81Has(p, familyCalebCrestID, 1) && !p81Has(p, familyCrestItemID, 1))
	case strings.Contains(value, "player has all the crest pieces"):
		return p81Answer(allParts)
	case strings.Contains(value, "player has lost avan's crest piece"):
		return p81Answer(!p81Has(p, familyAvanCrestID, 1) && !p81Has(p, familyCrestItemID, 1))
	case strings.Contains(value, "player has lost the fragment"):
		return p81Answer(!p81Has(p, familyJohnathonCrestID, 1) && !p81Has(p, familyCrestItemID, 1))
	case strings.Contains(value, "crest isn't assembled"):
		return p81Answer(!p81Has(p, familyCrestItemID, 1))
	case strings.Contains(value, "crest is assembled"):
		return p81Answer(p81Has(p, familyCrestItemID, 1))
	}
	return nil
}

func familyMissingSkills(p *game.Player) []struct {
	skill, level int
	label        string
} {
	var missing []struct {
		skill, level int
		label        string
	}
	for _, requirement := range familyRequiredSkills {
		if p.Skills().MaxLevel(requirement.skill) < requirement.level {
			missing = append(missing, requirement)
		}
	}
	return missing
}

func (f *familyCrest) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !familyDimintheisIDs[event.NPCID] || event.Hook != familyStartHook {
		return
	}
	p := event.Player
	if f.quest.GetStage(p) >= familyStageDimintheis {
		return
	}
	missing := familyMissingSkills(p)
	if len(missing) > 0 {
		for _, requirement := range missing {
			p.SendMessage("You need a " + requirement.label +
				" level of at least " + itoa(requirement.level) +
				" to start this quest.")
		}
		return
	}
	f.quest.SetStage(p, familyStageDimintheis)
}

// The quest choices the transcript dump left without an
// id, matched on text.
func (f *familyCrest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	stage := f.quest.GetStage(p)
	text := strings.ToLower(event.Option)
	if familyCalebIDs[npcID] {
		if stage == familyStageDimintheis && strings.Contains(text, familyCalebFishChoice) {
			f.quest.SetStage(p, familyStageCaleb)
		} else if stage == familyStageCalebPiece && strings.Contains(text, familyCalebBrothersChoice) {
			f.quest.SetStage(p, familyStageSeekingAvan)
		}
		return
	}
	if npcID == familyGemTraderNPCID && stage == familyStageSeekingAvan &&
		strings.Contains(text, familyGemTraderAvanChoice) {
		f.quest.SetStage(p, familyStageGemTrader)
		return
	}
	if familyAvanIDs[npcID] && stage == familyStageGemTrader &&
		strings.Contains(text, familyAvanIntroChoice) {
		f.quest.SetStage(p, familyStageAvan)
		return
	}
	if npcID == familyBootNPCID && stage == familyStageAvan &&
		strings.Contains(text, familyBootGoldChoice) {
		f.quest.SetStage(p, familyStageBoot)
	}
}

// Caleb's "Before finding Avan" branch tells the player
// where Avan went.
func (f *familyCrest) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID != familyCalebAvanConditionID {
		return
	}
	if f.quest.GetStage(event.Player) == familyStageCalebPiece {
		f.quest.SetStage(event.Player, familyStageSeekingAvan)
	}
}

// The crest pieces combine on each other once all three
// are held.
func (f *familyCrest) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	isPart := false
	for _, id := range familyCrestPartIDs {
		if ids[0] == id || ids[1] == id {
			isPart = true
		}
	}
	if !isPart {
		return
	}
	p := event.Player
	for _, id := range familyCrestPartIDs {
		if !p81Has(p, id, 1) {
			p.SendMessage("You still need one more piece of the crest.")
			event.Handled = true
			return
		}
	}
	for _, id := range familyCrestPartIDs {
		p81Delete(p, id, 1)
	}
	p81Give(p, familyCrestItemID, 1)
	p.SendMessage("You have restored the Family Crest.")
	event.Handled = true
}

// Cure Johnathon with any antipoison.
func (f *familyCrest) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	if !familyAntipoisonIDs[event.ItemID] || !familyJohnathonIDs[event.NpcID] {
		return
	}
	p := event.Player
	if f.quest.GetStage(p) != familyStageJohnathon {
		p.SendMessage("Johnathon does not need that now.")
		event.Handled = true
		return
	}
	p81Delete(p, event.ItemID, 1)
	f.quest.SetStage(p, familyStageCured)
	p.SendMessage("Johnathon drinks the potion and is completely cured.")
	event.Handled = true
}

// Mine perfect gold from the Witchaven rock once Boot
// has told you where it is.
func (f *familyCrest) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil ||
		event.ObjectID != familyGoldRocksObjectID {
		return
	}
	loc := event.Location
	if loc.Z != 0 || loc.X/64 != familyGoldRockRegionX ||
		loc.Y/64 != familyGoldRockRegionY {
		return
	}
	if !strings.Contains(p81OptionOf(event), "mine") {
		return
	}
	p := event.Player
	if f.quest.GetStage(p) < familyStageBoot {
		p.SendMessage("This gold does not look special to you.")
		event.Handled = true
		return
	}
	if p.Skills().CurrentLevel(game.SkillMining) < 40 {
		p.SendMessage("You need level 40 Mining to mine this rock.")
	} else if !f.hasPickaxe(p) {
		p.SendMessage("You need a pickaxe to mine this rock.")
	} else {
		p81Give(p, familyPerfectGoldOreID, 1)
		p.SendMessage("You mine some perfect gold ore.")
	}
	event.Handled = true
}

// Chronozon drops Johnathon's crest piece once cured.
func (f *familyCrest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil ||
		event.NpcID != familyChronozonNPCID {
		return
	}
	killer := event.Killer
	f.mu.Lock()
	weakened := len(f.weakened[killer])
	delete(f.weakened, killer)
	f.mu.Unlock()
	if weakened != len(familyBlastElements) {
		return
	}
	if f.quest.GetStage(killer) != familyStageCured {
		return
	}
	if p81Has(killer, familyJohnathonCrestID, 1) ||
		p81Has(killer, familyCrestItemID, 1) {
		return
	}
	p81Give(killer, familyJohnathonCrestID, 1)
	killer.SendMessage("You tear Johnathon's crest piece from the demon's claws.")
}

// Action/message steps: the item exchanges and the final
// completion. Hand-ins leave Handled false so the
// transcript's own message still prints.
func (f *familyCrest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case familyCalebFishMessageID:
		if f.quest.GetStage(p) != familyStageCaleb {
			return
		}
		for _, id := range familyFishIDs {
			if !p81Has(p, id, 1) {
				return
			}
		}
		for _, id := range familyFishIDs {
			p81Delete(p, id, 1)
		}
		if !p81Has(p, familyCalebCrestID, 1) {
			p81Give(p, familyCalebCrestID, 1)
		}
		f.quest.SetStage(p, familyStageCalebPiece)
	case familyCalebPieceReturnID:
		if !p81Has(p, familyCalebCrestID, 1) && !p81Has(p, familyCrestItemID, 1) {
			p81Give(p, familyCalebCrestID, 1)
		}
	case familyAvanJewelleryID:
		if f.quest.GetStage(p) != familyStageBoot {
			return
		}
		if !p81Has(p, familyPerfectRingID, 1) ||
			!p81Has(p, familyPerfectNecklaceID, 1) {
			return
		}
		p81Delete(p, familyPerfectRingID, 1)
		p81Delete(p, familyPerfectNecklaceID, 1)
		if !p81Has(p, familyAvanCrestID, 1) {
			p81Give(p, familyAvanCrestID, 1)
		}
		f.quest.SetStage(p, familyStageAvanPiece)
	case familyJohnathonIntroID:
		if f.quest.GetStage(p) == familyStageAvanPiece {
			f.quest.SetStage(p, familyStageJohnathon)
		}
	case familyCompleteActionID:
		if !familyDimintheisIDs[event.NPCID] || f.quest.IsComplete(p) {
			return
		}
		if f.quest.GetStage(p) < familyStageCured {
			return
		}
		if p81Has(p, familyCrestItemID, 1) {
			p81Delete(p, familyCrestItemID, 1)
		}
		f.quest.Complete(p, CompleteOptions{})
	default:
		f.handleGauntletImbue(event)
	}
}

// The brothers imbue the gauntlets: free for plain steel
// ones, 25,000 coins to change an imbued pair.
func (f *familyCrest) handleGauntletImbue(event *game.NpcDialogueActionEvent) {
	imbue, ok := familyImbueSteps[event.StepID]
	if !ok {
		return
	}
	p := event.Player
	source := -1
	if imbue.free {
		if p81Has(p, familySteelGauntletsID, 1) {
			source = familySteelGauntletsID
		}
	} else {
		for _, id := range familyGauntletIDs {
			if id != imbue.target && p81Has(p, id, 1) {
				source = id
				break
			}
		}
	}
	refuse := func(message string) {
		p.SendMessage(message)
		event.Handled = true
		event.End = true
	}
	if source < 0 {
		refuse("You don't have any gauntlets for them to imbue.")
		return
	}
	if !imbue.free && !p81Has(p, coinsItemID, familyGauntletCost) {
		refuse("You need 25,000 coins to change your gauntlets.")
		return
	}
	if !imbue.free {
		p81Delete(p, coinsItemID, familyGauntletCost)
	}
	p81Delete(p, source, 1)
	p81Give(p, imbue.target, 1)
}

// The wiki confirms each of the four Blast spells on
// Chronozon with "Chronozon weakens..."; the killer's
// elements are tracked per player (see keepChronozonUp).
func (f *familyCrest) handleChronozonHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil || npc.ContentID() != familyChronozonNPCID {
		return
	}
	if event.CombatType != plugins.CombatTypeMagic || !event.Accurate {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); !ok ||
		damage == nil || damage.Damage() <= 0 {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || hit.Spell() == nil {
		return
	}
	element, ok := familyBlastElements[hit.Spell().SpellID()]
	if !ok {
		return
	}
	f.mu.Lock()
	if f.weakened == nil {
		f.weakened = map[*game.Player]map[string]bool{}
	}
	set := f.weakened[p]
	if set == nil {
		set = map[string]bool{}
		f.weakened[p] = set
	}
	if set[element] {
		f.mu.Unlock()
		return
	}
	set[element] = true
	f.mu.Unlock()
	p.SendMessage("Chronozon weakens...")
}

// Wiki: unless all four Blast spells have hit him,
// Chronozon returns to full health when nearly dead.
func (f *familyCrest) keepChronozonUp(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil ||
		event.NPC.ContentID() != familyChronozonNPCID {
		return
	}
	npc := event.NPC
	var killer *game.Player
	if combat := npc.GetCombat(); combat != nil {
		killer = combat.GetKiller(false)
	}
	if killer != nil {
		f.mu.Lock()
		weakened := len(f.weakened[killer])
		f.mu.Unlock()
		if weakened >= len(familyBlastElements) {
			return
		}
	}
	event.PreventDeath = true
	if definition := npc.Definition(); definition != nil {
		npc.SetHitpoints(definition.Hitpoints())
	}
	if combat := npc.GetCombat(); combat != nil {
		combat.Reset()
	}
}

func (f *familyCrest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		f.rt.refreshQuestList(event.Player, false)
	}
}

func registerFamilyCrest(rt *runtime, api *plugins.Api) *familyCrest {
	f := &familyCrest{
		rt: rt, api: api,
		weakened: map[*game.Player]map[string]bool{},
	}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "family_crest",
		Name:            "Family Crest",
		VarpID:          familyVarp,
		HasVarp:         true,
		StartedValue:    intPtr(familyStageDimintheis),
		CompletionValue: intPtr(familyStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: 2000, Label: "Mining"},
			{SkillID: game.SkillSmithing, Amount: 2000, Label: "Smithing"},
			{SkillID: game.SkillCrafting, Amount: 2000, Label: "Crafting"},
		},
		RewardItemID:    intPtr(familySteelGauntletsID),
		RewardItemLabel: "Steel gauntlets",
		OtherRewards:    []string{"The ability to enchant the gauntlets"},
		BuildJournal:    familyJournal,
		OnReward:        familyReward,
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", f.handleConditionStep)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnItemOnItem(f.handleItemOnItem, nil)
	api.OnItemOnNpc(f.handleItemOnNpc, nil)
	api.OnObjectInteraction(f.handleObject)
	api.OnCombatHitDamage(f.handleChronozonHit)
	api.OnNpcBeforeDeath(f.keepChronozonUp)
	api.OnNpcDeath(f.handleNpcDeath)
	api.OnPlayerLogin(f.handleLogin)
	return f
}
