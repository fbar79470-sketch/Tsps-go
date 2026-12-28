package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Roving Elves (members), ported from RovingElves.Quest.js
// (476 lines).
//
// Stages (varp 402): 1 started (Islwyn), 2 spoken to
// Eluned, 3 seed recovered, 4 seed enchanted, 5 seed
// planted, 6 complete. Requirements: Regicide and Waterfall
// Quest. Rewards: 1 QP, 10,000 Strength XP and a used
// crystal bow or shield (500 charges), chosen in dialogue.
//
// The roving pair is not in the world spawns, so a
// per-player owner-only copy of Islwyn, Eluned and Ilfeen is
// spawned at the start spot once Regicide is complete, and
// removed on logout.
//
// Gaps (upstream's): Glarial's Tomb restricted-items rule
// not enforced; Waterfall Dungeon travel not modelled (seed
// planted in place in the throne room); Ilfeen's post-quest
// crystal chant and Islwyn's bow/shield sales not
// implemented; no variant before Regicide (NPCs not spawned).

const (
	rovingPage = "Roving Elves"
	rovingVarp = 402

	rovingStageStarted   = 1
	rovingStageEluned    = 2
	rovingStageSeed      = 3
	rovingStageEnchanted = 4
	rovingStagePlanted   = 5
	rovingStageComplete  = 6

	rovingIslwynNPC = 7780
	rovingElunedNPC = 8766
	rovingIlfeenNPC = 8676

	rovingPebbleItem        = 294  // Glarial's pebble
	rovingOldSeedItem       = 4205 // consecration seed
	rovingEnchantedSeedItem = 4206
	rovingSpadeItem         = 952
	rovingCrystalBowItem    = 4212
	rovingCrystalShieldItem = 4224
	rovingStrengthXP        = 10000

	rovingTombstoneObj = 1992
	rovingTombLadder   = 17387

	rovingStartHook         = "quest:roving-elves:start"
	rovingHandSeedStep      = "MCntL9"
	rovingReceiveStep       = "Bt02mM"
	rovingReplacementStep   = "yqMnm8"
	rovingCompleteStep      = "xMZIqj"
	rovingAttrIlfeenMet     = "quest.roving_elves.ilfeen-met"
	rovingAttrRewardChoice  = "quest.roving_elves.reward-choice"
	rovingRewardBow         = 1
	rovingRewardShield      = 2
	rovingNoSpadeVariant    = "rest-in-peace-planting-the-seed-trying-to-plant-the-seed-without-a-spade"
	rovingWrongPlaceVariant = "rest-in-peace-planting-the-seed-trying-to-plant-the-seed-at-an-incorrect-location"
	rovingPlantedVariant    = "rest-in-peace-planting-the-seed-planting-the-seed-in-the-chalice-of-eternity-cavern"
)

var (
	rovingIslwynNPCs = map[int]bool{7780: true, 8675: true}
	rovingElunedNPCs = map[int]bool{8766: true, 5304: true, 8767: true}
	rovingIlfeenNPCs = map[int]bool{8676: true, 8769: true}

	rovingTombLadderTile = game.Location{X: 2556, Y: 9844, Z: 0}
	rovingTombEntry      = game.Location{X: 2556, Y: 9845, Z: 0}
	rovingTombExit       = game.Location{X: 2557, Y: 3445, Z: 0}
	rovingChaliceZone    = k132aZone{minX: 2599, maxX: 2608, minY: 9901, maxY: 9916, levels: []int{0}}
	rovingIslwynTile     = game.Location{X: 2289, Y: 3146, Z: 0}
	rovingElunedTile     = game.Location{X: 2290, Y: 3145, Z: 0}
	rovingIlfeenTile     = game.Location{X: 2291, Y: 3148, Z: 0}
)

type rovingElves struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu      sync.Mutex
	spawned map[*game.Player][]*game.NPC
}

func (r *rovingElves) stage(p *game.Player) int { return r.quest.GetStage(p) }

func rovingOwned(npcID int) bool {
	return rovingIslwynNPCs[npcID] || rovingElunedNPCs[npcID] || rovingIlfeenNPCs[npcID]
}

func (r *rovingElves) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= rovingStageComplete:
		return []string{
			"<str>I helped Islwyn consecrate Glarial's new resting place in</str>",
			"<str>the Waterfall Dungeon, and he rewarded me with crystal equipment.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= rovingStagePlanted:
		return []string{
			"I planted the enchanted crystal seed close to Glarial's remains",
			"in the Chalice of Eternity cavern.",
			"I should tell <col=800000>Islwyn</col> the ritual is done.",
		}
	case stage >= rovingStageEnchanted:
		if p81Has(p, rovingEnchantedSeedItem, 1) {
			return []string{
				"Eluned enchanted the consecration seed. I should plant it close",
				"to Glarial's remains in the Waterfall Dungeon.",
				"",
				"I will need a <col=800000>spade</col>.",
			}
		}
		return []string{"I lost the enchanted seed. <col=800000>Eluned</col> can make another."}
	case stage >= rovingStageSeed:
		return []string{
			"I recovered the consecration seed from Glarial's old tomb.",
			"I should take it to <col=800000>Eluned</col> so she can enchant it.",
		}
	case stage >= rovingStageEluned:
		return []string{
			"<col=800000>Eluned</col> told me to retrieve the consecration seed",
			"from Glarial's old tomb, south-east of Baxtorian Falls.",
			"A Moss Guardian in the tomb protects it.",
		}
	case stage >= rovingStageStarted:
		return []string{
			"Islwyn wants Glarial's new resting place consecrated before",
			"he will take me to Arianwyn.",
			"I should speak to <col=800000>Eluned</col> about the ritual.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Islwyn</col>",
		"in the elven woods of Isafdar.",
		"",
		"This quest has the following requirements:",
		"Regicide",
		"Waterfall Quest",
	}
}

func (r *rovingElves) chosenReward(p *game.Player) int {
	switch p81Attr(p, rovingAttrRewardChoice) {
	case rovingRewardShield:
		return rovingCrystalShieldItem
	case rovingRewardBow:
		return rovingCrystalBowItem
	}
	if p81Has(p, rovingCrystalShieldItem, 1) || k132aBanked(p, rovingCrystalShieldItem) {
		return rovingCrystalShieldItem
	}
	return rovingCrystalBowItem
}

func (r *rovingElves) islwynVariant(p *game.Player) string {
	switch stage := r.stage(p); {
	case stage >= rovingStageComplete:
		return "post-quest-talking-to-islwyn"
	case stage >= rovingStagePlanted:
		return "rest-in-peace-talking-to-islwyn"
	case stage >= rovingStageEnchanted:
		return "enchanting-the-seed-talking-to-islwyn-after-enchanting-the-crystal-seed"
	case stage >= rovingStageSeed:
		if p81Has(p, rovingOldSeedItem, 1) {
			return "enchanting-the-seed-talking-to-islwyn-with-the-crystal-seed"
		}
		return "consecrating-the-tomb-talking-to-islwyn-again"
	case stage >= rovingStageEluned:
		return "consecrating-the-tomb-talking-to-islwyn-again"
	case stage >= rovingStageStarted:
		return "roving-elves-talking-to-islwyn-again"
	default:
		return "roving-elves-talking-to-islwyn-or-eluned"
	}
}

func (r *rovingElves) elunedVariant(p *game.Player) string {
	stage := r.stage(p)
	switch {
	case stage >= rovingStageComplete:
		return "post-quest-talking-to-eluned"
	case stage >= rovingStagePlanted:
		return "rest-in-peace-talking-to-eluned"
	case stage >= rovingStageEnchanted:
		if p81Has(p, rovingEnchantedSeedItem, 1) {
			return "enchanting-the-seed-talking-to-eluned-with-the-enchanted-seed"
		}
		return "enchanting-the-seed-talking-to-eluned-after-losing-the-enchanted-seed"
	case stage >= rovingStageSeed:
		if p81Has(p, rovingOldSeedItem, 1) {
			return "enchanting-the-seed-talking-to-eluned-with-the-crystal-seed"
		}
		return "consecrating-the-tomb-talking-to-eluned-again"
	case stage >= rovingStageStarted && p81Has(p, rovingOldSeedItem, 1):
		// Seed recovered before speaking to Eluned: hand it over.
		r.quest.SetStage(p, rovingStageSeed)
		return "enchanting-the-seed-talking-to-eluned-with-the-crystal-seed"
	case stage >= rovingStageEluned:
		return "consecrating-the-tomb-talking-to-eluned-again"
	case stage >= rovingStageStarted:
		r.quest.SetStage(p, rovingStageEluned)
		return "consecrating-the-tomb-talking-to-eluned"
	default:
		return "roving-elves-talking-to-islwyn-or-eluned"
	}
}

func (r *rovingElves) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	switch {
	case rovingIslwynNPCs[ctx.NpcID]:
		return p81Variant(rovingPage, r.islwynVariant(p))
	case rovingElunedNPCs[ctx.NpcID]:
		return p81Variant(rovingPage, r.elunedVariant(p))
	case rovingIlfeenNPCs[ctx.NpcID]:
		if r.stage(p) < rovingStageComplete {
			return p81Variant(rovingPage, "roving-elves-talking-to-ilfeen")
		}
		if p81Attr(p, rovingAttrIlfeenMet) != 1 {
			p.SetAttribute(rovingAttrIlfeenMet, 1)
			return p81Variant(rovingPage, "post-quest-talking-to-ilfeen-for-the-first-time-after-the-quest")
		}
		return p81Variant("Ilfeen", "after-roving-elves-after-the-first-time")
	}
	return nil
}

// answerCondition answers the prose conditions on the
// Roving Elves / Ilfeen pages.
func (r *rovingElves) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !rovingOwned(event.NpcID) {
		return nil
	}
	p := event.Player
	text := strings.ToLower(event.Text)
	switch {
	case strings.Contains(text, "inventory space"):
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	case strings.Contains(text, "eyes of glouphrie"):
		return p81Answer(k132aQuestComplete(r.rt, p, "the_eyes_of_glouphrie"))
	case strings.Contains(text, "without the requirements for mourning"):
		return p81Answer(!r.canProceedToMourningsEnd(p))
	case strings.Contains(text, "with the requirements for mourning"):
		return p81Answer(r.canProceedToMourningsEnd(p))
	}
	return nil
}

func (r *rovingElves) canProceedToMourningsEnd(p *game.Player) bool {
	if !r.quest.IsComplete(p) {
		return false
	}
	// Mourning's End Part I is not ported yet; its
	// start-requirements event has no answerer, so this
	// fails closed as upstream's unanswered request does.
	return k132aQuestStage(r.rt, p, "mournings_end_part_i") > 0
}

func (r *rovingElves) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != rovingStartHook {
		return
	}
	if !rovingIslwynNPCs[event.NPCID] && !rovingElunedNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if !k132aQuestComplete(r.rt, p, "regicide") {
		return
	}
	if !k132aQuestComplete(r.rt, p, "waterfall_quest") {
		p.SendMessage("You must complete Waterfall Quest to start this quest.")
		return
	}
	if r.stage(p) < rovingStageStarted {
		r.quest.SetStage(p, rovingStageStarted)
	}
}

func (r *rovingElves) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil || !rovingOwned(event.NPCID) {
		return
	}
	p := event.Player
	switch event.StepID {
	case rovingHandSeedStep:
		if p81Has(p, rovingOldSeedItem, 1) {
			p81Delete(p, rovingOldSeedItem, 1)
		}
	case rovingReceiveStep:
		if !p81Has(p, rovingEnchantedSeedItem, 1) {
			p81Give(p, rovingEnchantedSeedItem, 1)
		}
		if r.stage(p) < rovingStageEnchanted {
			r.quest.SetStage(p, rovingStageEnchanted)
		}
	case rovingReplacementStep:
		if !p81Has(p, rovingEnchantedSeedItem, 1) {
			p81Give(p, rovingEnchantedSeedItem, 1)
		}
	case rovingCompleteStep:
		// Full bag: stay at planted so the reward isn't lost.
		if !r.quest.IsComplete(p) && !(p.Inventory() != nil && p.Inventory().IsFull()) {
			r.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
	}
}

func (r *rovingElves) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil || !rovingIslwynNPCs[event.NPCID] {
		return
	}
	option := strings.ToLower(event.Option)
	switch {
	case strings.Contains(option, "bow"):
		event.Player.SetAttribute(rovingAttrRewardChoice, rovingRewardBow)
	case strings.Contains(option, "shield"):
		event.Player.SetAttribute(rovingAttrRewardChoice, rovingRewardShield)
	}
}

func (r *rovingElves) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != rovingPebbleItem || event.ObjectID != rovingTombstoneObj {
		return
	}
	if r.stage(event.Player) < rovingStageStarted || r.quest.IsComplete(event.Player) {
		return
	}
	event.Handled = true
	p81Move(event.Player, rovingTombEntry)
}

func (r *rovingElves) claimTombLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.ObjectID != rovingTombLadder {
		return
	}
	if request.Object == nil || request.Object.Location() != rovingTombLadderTile {
		return
	}
	request.Handled = true
	p81Move(request.Player, rovingTombExit)
}

// Moss Guardians drop the seed via the drop tables; picking
// it up advances the stage.
func (r *rovingElves) handleSeedPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItemID != rovingOldSeedItem {
		return
	}
	stage := r.stage(event.Player)
	if stage >= rovingStageStarted && stage < rovingStageSeed && p81FreeSlots(event.Player) > 0 {
		r.quest.SetStage(event.Player, rovingStageSeed)
	}
}

func (r *rovingElves) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != rovingEnchantedSeedItem ||
		!strings.Contains(strings.ToLower(event.Option), "plant") {
		return
	}
	p := event.Player
	if stage := r.stage(p); stage < rovingStageEnchanted || stage >= rovingStagePlanted {
		return
	}
	event.Handled = true
	switch {
	case !p81Has(p, rovingSpadeItem, 1):
		r.rt.startTranscript(p, rovingElunedNPC, rovingPage, rovingNoSpadeVariant, nil)
	case !rovingChaliceZone.contains(p.Location()):
		r.rt.startTranscript(p, rovingElunedNPC, rovingPage, rovingWrongPlaceVariant, nil)
	default:
		p81Delete(p, rovingEnchantedSeedItem, 1)
		r.quest.SetStage(p, rovingStagePlanted)
		r.rt.startTranscript(p, rovingElunedNPC, rovingPage, rovingPlantedVariant, nil)
	}
}

func (r *rovingElves) spawnRovingElves(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	r.mu.Lock()
	_, exists := r.spawned[p]
	r.mu.Unlock()
	if exists || !k132aQuestComplete(r.rt, p, "regicide") {
		return
	}
	var spawned []*game.NPC
	for _, spawn := range []struct {
		id   int
		tile game.Location
	}{{rovingIslwynNPC, rovingIslwynTile}, {rovingElunedNPC, rovingElunedTile},
		{rovingIlfeenNPC, rovingIlfeenTile}} {
		if npc := p81SpawnOwner(r.api, spawn.id, spawn.tile, p); npc != nil {
			spawned = append(spawned, npc)
		}
	}
	r.mu.Lock()
	r.spawned[p] = spawned
	r.mu.Unlock()
}

func (r *rovingElves) removeRovingElves(p *game.Player) {
	r.mu.Lock()
	spawned := r.spawned[p]
	delete(r.spawned, p)
	r.mu.Unlock()
	for _, npc := range spawned {
		r.api.RemoveNpc(npc)
	}
}

func registerRovingElves(rt *runtime, api *plugins.Api) *rovingElves {
	r := &rovingElves{rt: rt, api: api, spawned: map[*game.Player][]*game.NPC{}}
	api.PersistAttribute(rovingAttrIlfeenMet, 0)
	api.PersistAttribute(rovingAttrRewardChoice, 0)
	r.quest = rt.registerQuest(api, QuestDef{
		Key: "roving_elves", Name: rovingPage,
		VarpID: rovingVarp, HasVarp: true,
		StartedValue: intPtr(rovingStageStarted), CompletionValue: intPtr(rovingStageComplete),
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillStrength, Amount: rovingStrengthXP, Label: "Strength"},
		},
		ScrollItemFunc: func(p *game.Player) (int, bool) { return r.chosenReward(p), true },
		OtherRewards:   []string{"Ability to wield crystal equipment"},
		BuildJournal:   r.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillStrength, rovingStrengthXP)
			p81Give(p, r.chosenReward(p), 1)
		},
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("ladders:climb", r.claimTombLadder)
	noted := false
	api.OnItemOnObject(r.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(r.handleItemAction)
	api.OnGroundItemPickup(r.handleSeedPickup)
	api.OnCustomEvent("quest:completed", func(payload any) {
		if event, ok := payload.(*game.QuestCompletedEvent); ok && event.Key == "regicide" {
			r.spawnRovingElves(event.Player)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
			r.spawnRovingElves(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			r.removeRovingElves(event.Player)
		}
	})
	return r
}
