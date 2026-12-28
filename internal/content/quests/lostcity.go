package quests

import (
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lost City (LostCity.Quest.js, 511 lines). Words come
// from the "Lost City" transcript page (adventurers
// 1157-1160, Shamus 1162, cave monk 1164, tool
// leprechauns); the warrior's post-quest talk is the
// "Warrior (Lost City)" page and the cave monk's his own
// page. This file supplies variant selection, the
// low-skill prose condition, the start hook, and the
// gathering gameplay: chopping the leprechaun tree
// spawns Shamus, chopping the dramen tree spawns the
// tree spirit then yields a branch, a knife carves the
// staff, and the shed door wielding it teleports to
// Zanaris and completes the quest. The Entrana ferry
// search/boat travel is the entrana package; the cave
// monk descent and one-way ladder are here.
//
// Stages (varp 147): 1 started, 2 spoken to Shamus,
// 3 spirit defeated, 4 branch chopped, 5 staff made,
// 6 complete. Shamus and the spirit are owner-only,
// reused on repeated chops, reaped on logout/complete.

const (
	lostCityPage = "Lost City"
	lostCityVarp = 147

	lcStageStarted        = 1
	lcStageSpokenShamus   = 2
	lcStageSpiritDefeated = 3
	lcStageTreeChopped    = 4
	lcStageStaffMade      = 5
	lcStageComplete       = 6

	lcArcherNPC   = 1157
	lcWarriorNPC  = 1158
	lcMonkNPC     = 1159
	lcWizardNPC   = 1160
	lcShamusNPC   = 1162
	lcSpiritNPC   = 1163
	lcCaveMonkNPC = 1164

	lcBranchItem = 771
	lcStaffItem  = 772
	lcKnifeItem  = 946

	lcLeprechaunTree = 2409 // TREE_12
	lcDramenTree     = 1292
	lcZanarisDoor    = 2406 // DOOR_72
	lcEntranaLadder  = 2408

	lcStartHook       = "quest:lost-city:start"
	lcCaveDescentStep = "u31XRz"
)

var (
	lcToolLeprechauns = map[int]bool{7757: true, 12109: true, 12765: true}
	lcAxeItems        = []int{
		1351, 1349, 1353, 1361, 1355, 1357, 1359,
		6739, 13241, 20011, 23673, 28217,
	}
	lcShamusTile    = game.Location{X: 3139, Y: 3211, Z: 0}
	lcSpiritTile    = game.Location{X: 2860, Y: 9737, Z: 0}
	lcZanarisTile   = game.Location{X: 2452, Y: 4473, Z: 0}
	lcShedEntryTile = game.Location{X: 3202, Y: 3169, Z: 0}
	lcLadderTile    = game.Location{X: 2820, Y: 3374, Z: 0}
	lcDungeonTile   = game.Location{X: 2822, Y: 9774, Z: 0}
	lcShamusSteps   = map[string]bool{"qdoJ9W": true, "OyPO7t": true}
)

type lostCity struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	shamus  map[*game.Player]*game.NPC
	spirit  map[*game.Player]*game.NPC
	pending map[*game.Player]bool
}

func (l *lostCity) stage(p *game.Player) int { return l.quest.GetStage(p) }

func (l *lostCity) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= lcStageComplete:
		return []string{
			"<str>An adventurer revealed that a leprechaun knows the way to Zanaris.</str>",
			"<str>I entered Zanaris through the swamp shed.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= lcStageStaffMade:
		return []string{
			"<str>I made a Dramen staff.</str>",
			"I should wield it and enter the <col=800000>shed in Lumbridge Swamp</col>.",
		}
	case stage >= lcStageTreeChopped:
		return []string{
			"<str>I defeated the Tree spirit and cut a Dramen branch.</str>",
			"I should carve the branch into a staff with a <col=800000>knife</col>.",
		}
	case stage >= lcStageSpiritDefeated:
		return []string{
			"<str>I defeated the Tree spirit.</str>",
			"I can now cut a <col=800000>Dramen branch</col> from the tree.",
		}
	case stage >= lcStageSpokenShamus:
		return []string{
			"<str>An adventurer revealed that a leprechaun knows the way to Zanaris.</str>",
			"Shamus told me to obtain a branch from the <col=800000>Dramen tree</col>",
			"beneath Entrana.",
		}
	case stage >= lcStageStarted:
		return []string{
			"<str>An adventurer revealed that a leprechaun knows the way to Zanaris.</str>",
			"I should chop the unusual <col=800000>trees</col> near the swamp camp",
			"to find him.",
		}
	default:
		return []string{
			"I can start this quest by speaking to the <col=800000>adventurers</col>",
			"in Lumbridge Swamp.",
			"",
			"Level 31 Crafting",
			"Level 36 Woodcutting",
			"I must defeat a spirit without bringing weapons to Entrana.",
		}
	}
}

func lcMissingSkills(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillCrafting) < 31 ||
		p.Skills().MaxLevel(game.SkillWoodcutting) < 36
}

func (l *lostCity) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(event.Text), "lower than 45 combat") {
		answer := event.Player.Skills().CombatLevel() < 45 && lcMissingSkills(event.Player)
		return &answer
	}
	return nil
}

func lcAdventurerVariant(stage int, first, again, afterShamus string) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= lcStageSpokenShamus:
		return plugins.DialogueVariant(afterShamus)
	case stage >= lcStageStarted:
		return plugins.DialogueVariant(again)
	default:
		return plugins.DialogueVariant(first)
	}
}

func (l *lostCity) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := l.stage(ctx.Player)
	switch ctx.NpcID {
	case lcWarriorNPC:
		if stage >= lcStageComplete {
			return plugins.DialogueVariantOnPage("Warrior (Lost City)", "standard-dialogue-after-lost-city")
		}
		return lcAdventurerVariant(stage,
			"starting-out-adventurer-camp-warrior",
			"starting-out-adventurer-camp-talking-to-warrior-again-after-learning-about-zanaris",
			"talking-to-a-tool-leprechaun-leprechaun-in-a-tree-talking-to-warrior-after-talking-to-shamus")
	case lcArcherNPC:
		return lcAdventurerVariant(stage,
			"starting-out-adventurer-camp-archer",
			"starting-out-adventurer-camp-talking-to-archer-again-after-learning-about-zanaris",
			"talking-to-a-tool-leprechaun-leprechaun-in-a-tree-talking-to-archer-after-talking-to-shamus")
	case lcMonkNPC:
		return lcAdventurerVariant(stage,
			"starting-out-adventurer-camp-monk",
			"starting-out-adventurer-camp-talking-to-monk-again-after-learning-about-zanaris",
			"talking-to-a-tool-leprechaun-leprechaun-in-a-tree-talking-to-monk-after-talking-to-shamus")
	case lcWizardNPC:
		return lcAdventurerVariant(stage,
			"starting-out-adventurer-camp-wizard",
			"starting-out-adventurer-camp-talking-to-wizard-again-after-learning-about-zanaris",
			"talking-to-a-tool-leprechaun-leprechaun-in-a-tree-talking-to-wizard-after-talking-to-shamus")
	case lcShamusNPC:
		switch {
		case stage >= lcStageSpokenShamus:
			return plugins.DialogueVariant("talking-to-a-tool-leprechaun-leprechaun-in-a-tree-subsequent-talks")
		case stage >= lcStageStarted:
			return plugins.DialogueVariant("talking-to-a-tool-leprechaun-leprechaun-in-a-tree-first-talk")
		default:
			return plugins.DialogueVariant("talking-to-a-tool-leprechaun-leprechaun-in-a-tree-talking-to-shamus-before-starting-the-quest")
		}
	case lcCaveMonkNPC:
		return plugins.DialogueVariantOnPage("Cave monk", "standard-dialogue")
	default:
		if lcToolLeprechauns[ctx.NpcID] {
			return plugins.DialogueVariant("talking-to-a-tool-leprechaun")
		}
		return nil
	}
}

func (l *lostCity) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != lcWarriorNPC || event.Hook != lcStartHook {
		return
	}
	if l.stage(event.Player) < lcStageStarted {
		l.quest.SetStage(event.Player, lcStageStarted)
	}
}

func (l *lostCity) tracked(m map[*game.Player]*game.NPC, p *game.Player) *game.NPC {
	npc := m[p]
	if npc == nil || !npc.IsRegistered() {
		return nil
	}
	return npc
}

func (l *lostCity) spawnTracked(m map[*game.Player]*game.NPC, p *game.Player, id int, tile game.Location, wander int) *game.NPC {
	if existing := l.tracked(m, p); existing != nil {
		return existing
	}
	npc := l.api.SpawnNpc(id, tile, p)
	if npc == nil {
		return nil
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(wander)
	}
	m[p] = npc
	return npc
}

func (l *lostCity) clearTracked(m map[*game.Player]*game.NPC, p *game.Player) {
	npc := m[p]
	delete(m, p)
	if npc != nil && npc.IsRegistered() {
		l.api.RemoveNpc(npc)
	}
}

func (l *lostCity) reap(p *game.Player) {
	l.clearTracked(l.shamus, p)
	l.clearTracked(l.spirit, p)
}

func lcHasAxe(p *game.Player) bool {
	weapon := p.Equipment().GetWeapon()
	for _, id := range lcAxeItems {
		if p.Inventory().GetAmount(id) > 0 || weapon.ID() == id {
			return true
		}
	}
	return false
}

// handleObject claims the quest's three objects before
// woodcutting/doors (upstream quest ownership).
func (l *lostCity) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	switch event.ObjectID {
	case lcLeprechaunTree:
		l.chopLeprechaunTree(event)
	case lcDramenTree:
		l.chopDramenTree(event)
	case lcZanarisDoor:
		l.zanarisDoor(event)
	}
}

func (l *lostCity) chopLeprechaunTree(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if !lcHasAxe(p) {
		p.SendMessage("You need an axe to chop this tree.")
		event.Handled = true
		return
	}
	if l.stage(p) != lcStageStarted {
		p.SendMessage("It looks like an ordinary tree.")
		event.Handled = true
		return
	}
	l.spawnTracked(l.shamus, p, lcShamusNPC, lcShamusTile, 5)
	p.SendMessage("A leprechaun jumps out of the tree!")
	event.Handled = true
}

func (l *lostCity) chopDramenTree(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := l.stage(p)
	if stage < lcStageSpokenShamus {
		p.SendMessage("The tree has an ominous aura. You cannot bring yourself to chop it.")
		event.Handled = true
		return
	}
	if !lcHasAxe(p) {
		p.SendMessage("You need an axe to chop this tree.")
		event.Handled = true
		return
	}
	if p.Skills().CurrentLevel(game.SkillWoodcutting) < 36 {
		p.SendMessage("You need level 36 Woodcutting to chop this tree.")
		event.Handled = true
		return
	}
	if stage == lcStageSpokenShamus {
		l.spawnTracked(l.spirit, p, lcSpiritNPC, lcSpiritTile, 0)
		p.SendMessage("A Tree spirit appears: 'You must defeat me before touching the tree!'")
		event.Handled = true
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space.")
		event.Handled = true
		return
	}
	l.api.EmitCustomEvent("woodcutting:chop", &woodcutting.ChopRequest{
		Player: p, Object: event.Object, LogID: lcBranchItem,
	})
	event.Handled = true
}

func (l *lostCity) woodcuttingSuccess(payload any) {
	event, ok := payload.(*woodcutting.WoodcuttingSuccessEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.LogID == lcBranchItem && l.stage(event.Player) == lcStageSpiritDefeated {
		l.quest.SetStage(event.Player, lcStageTreeChopped)
	}
}

func (l *lostCity) handleSpiritDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != lcSpiritNPC || event.Killer == nil {
		return
	}
	if event.NPC == nil || l.spirit[event.Killer] != event.NPC {
		return
	}
	delete(l.spirit, event.Killer)
	if l.stage(event.Killer) == lcStageSpokenShamus {
		l.quest.SetStage(event.Killer, lcStageSpiritDefeated)
		event.Killer.SendMessage("With the Tree spirit defeated, you may now chop the tree.")
	}
}

func (l *lostCity) handleStaffCraft(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return ids[0] == id || ids[1] == id }
	if !has(lcKnifeItem) || !has(lcBranchItem) {
		return
	}
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillCrafting) < 31 {
		p.SendMessage("You need level 31 Crafting to carve a Dramen staff.")
		event.Handled = true
		return
	}
	if seq, ok := l.rt.gamevalID("seq", "human_fletching"); ok {
		p.PerformAnimation(seq, 0)
	}
	p.Inventory().DeleteNumber(lcBranchItem, 1)
	p.Inventory().Adds(lcStaffItem, 1)
	if l.stage(p) == lcStageTreeChopped {
		l.quest.SetStage(p, lcStageStaffMade)
	}
	p.SendMessage("You carve the branch into a Dramen staff.")
	event.Handled = true
}

func (l *lostCity) zanarisDoor(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p.Equipment().GetWeapon().ID() != lcStaffItem {
		return // ordinary door handling
	}
	if l.stage(p) < lcStageStaffMade {
		p.SendMessage("The staff does not yet respond to this doorway.")
		event.Handled = true
		return
	}
	event.Handled = true
	if l.pending[p] || p.Teleporting() {
		return
	}
	at := p.Location()
	if at.Z != lcShedEntryTile.Z ||
		maxInt(absInt(at.X-lcShedEntryTile.X), absInt(at.Y-lcShedEntryTile.Y)) > 1 {
		return
	}
	p.MovementQueue().Reset(true)
	if at != lcShedEntryTile {
		p.SetLocation(lcShedEntryTile)
		p.SetWalkingDirection(game.DirectionFromDeltas(
			lcShedEntryTile.X-at.X, lcShedEntryTile.Y-at.Y))
		p.MovementQueue().HandleRegionChange()
	}
	p.MovementQueue().SetBlockMovement(true)
	l.pending[p] = true
	scheduleLater(l.rt, 1, func() {
		delete(l.pending, p)
		p.MovementQueue().SetBlockMovement(false)
		p.MovementQueue().Reset(true)
		if !p.IsRegistered() || p.Location() != lcShedEntryTile ||
			p.Equipment().GetWeapon().ID() != lcStaffItem {
			return
		}
		p.SendMessage("The world starts to shimmer...")
		game.Teleport(p, lcZanarisTile, game.TeleportTypeZanarisShed, func() {
			if !l.quest.IsComplete(p) {
				l.quest.Complete(p, CompleteOptions{})
			}
			l.reap(p)
		}, nil)
	})
}

func (l *lostCity) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if lcShamusSteps[event.StepID] && event.NPCID == lcShamusNPC {
		if l.stage(p) == lcStageStarted {
			l.quest.SetStage(p, lcStageSpokenShamus)
		}
		l.clearTracked(l.shamus, p)
		event.Handled = true
		return
	}
	if event.StepID == lcCaveDescentStep && event.NPCID == lcCaveMonkNPC {
		p.MovementQueue().Reset(true)
		p.SetLocation(lcDungeonTile)
		p.MovementQueue().HandleRegionChange()
		event.Handled = true
	}
}

// claimEntranaLadder: ladder 2408 has no pair in the
// cache; play the cave monk's descent warning.
func (l *lostCity) claimEntranaLadder(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != lcEntranaLadder || event.Object == nil {
		return
	}
	if event.Object.Location() != lcLadderTile {
		return
	}
	event.Handled = true
	l.rt.startTranscript(event.Player, lcCaveMonkNPC, "Cave monk",
		"when-trying-to-go-down-the-ladder", nil)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func registerLostCity(rt *runtime, api *plugins.Api) *lostCity {
	l := &lostCity{
		rt: rt, api: api,
		shamus:  make(map[*game.Player]*game.NPC),
		spirit:  make(map[*game.Player]*game.NPC),
		pending: make(map[*game.Player]bool),
	}
	rt.lostCity = l
	l.quest = rt.registerQuest(api, QuestDef{
		Key:             "lost_city",
		Name:            "Lost City",
		VarpID:          lostCityVarp,
		HasVarp:         true,
		StartedValue:    intPtr(lcStageStarted),
		CompletionValue: intPtr(lcStageComplete),
		QuestPoints:     3,
		XPRewards: []XPReward{
			{SkillID: game.SkillWoodcutting, Amount: 1500, Label: "Woodcutting"},
			{SkillID: game.SkillCrafting, Amount: 1500, Label: "Crafting"},
		},
		ScrollItemID: intPtr(lcStaffItem),
		OtherRewards: []string{
			"Access to Zanaris",
			"Ability to craft Cosmic Runes",
			"Ability to buy and wield Dragon Daggers & Longswords",
		},
		BuildJournal: l.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillWoodcutting, 1500)
			p.Skills().AddExperiences(game.SkillCrafting, 1500)
		},
	})

	api.OnNpcDialogueVariant(l.selectVariant)
	api.OnNpcDialogueCondition(l.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", l.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", l.handleDialogueAction)
	api.OnCustomEvent("ladders:climb", l.claimEntranaLadder)
	api.OnCustomEvent("woodcutting:success", l.woodcuttingSuccess)
	api.OnNpcDeath(l.handleSpiritDeath)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(l.pending, event.Player)
			l.reap(event.Player)
		}
	})
	api.OnBeforeObjectInteraction(l.handleObject)
	api.OnItemOnItem(l.handleStaffCraft, nil)
	return l
}
