package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hopespear's Will (miniquest, after Land of the Goblins),
// ported from HopespearsWill.Quest.js (303 lines).
//
// Hopespear's ghost in the Goblin Temple crypt asks the
// player to beat the five old high priests without weapons,
// armour or spells and bury their bones in Yu'biusk.
//
// Stages (varbit 13619): 1 started (his "You must defeat
// high priests..." line), 2 complete (fifth bone buried; no
// scroll, jingle or chat line). Per-priest varbits
// 13620-13624 mirror the buried mask. Prayer XP per bone:
// 1,250 / 2,500 / 5,000 / 10,000 / 20,000 (38,750 total).
//
// Gaps: none known beyond upstream's own (the Yu'biusk box
// is cut short of the crypt, a wrong grave name raises
// nothing, burying outside Yu'biusk restates the request).

const (
	hopespearPage        = "Ghost (Hopespear)"
	hopespearVarbit      = 13619
	hopespearStageStart  = 1
	hopespearStageDone   = 2
	hopespearNPC         = 11391 // lotg_hopespear
	hopespearVisibleNPC  = 11301 // lotg_hopespear_there
	hopespearStartLine   = "You must defeat high priests without using any weapons, armour or spells."
	hopespearGhostCond   = "Ck-Tdl"
	hopespearNoGhostCond = "SX39ir"
	hopespearInvokeAnim  = 9289 // lotg_player_invokes_high_priest
	hopespearRiseAnim    = 9311 // lotg_clawing_out_of_the_ground
	hopespearRiseGraphic = 2056
	hopespearRiseSound   = 5333
	hopespearBuryAnim    = 827 // human_pickupfloor
	hopespearBurySound   = 2738
	hopespearBonesItem   = 526

	hopespearAttrBuried  = "quest.hopespears_will.buried"
	hopespearAttrBurying = "quest.hopespears_will.burying"
)

var (
	// Index 0-4: Snothead, Snailfeet, Mosschin, Redeyes, Strongbones.
	hopespearNames       = []string{"Snothead", "Snailfeet", "Mosschin", "Redeyes", "Strongbones"}
	hopespearPriestVarb  = []int{13620, 13621, 13622, 13623, 13624}
	hopespearGraveObjs   = []int{43122, 43123, 43124, 43125, 43126}
	hopespearPriestNPCs  = []int{11269, 11270, 11271, 11272, 11273}
	hopespearBoneItems   = []int{26589, 26590, 26591, 26592, 26593}
	hopespearBoneXP      = []int{1250, 2500, 5000, 10000, 20000}
	hopespearPriestTiles = []game.Location{
		{X: 3739, Y: 4385, Z: 0}, {X: 3745, Y: 4385, Z: 0},
		{X: 3739, Y: 4389, Z: 0}, {X: 3745, Y: 4389, Z: 0},
		{X: 3742, Y: 4392, Z: 0},
	}
	hopespearTile = game.Location{X: 3744, Y: 4391, Z: 0}
	// Yu'biusk, cut short of the crypt (3738-3746).
	hopespearYubiusk = k132aZone{minX: 3500, maxX: 3650, minY: 4340, maxY: 4420, levels: []int{0}}

	hopespearGhostspeak = map[int]bool{552: true, 4250: true}
	hopespearMoryLegs   = map[int]bool{13113: true, 13114: true, 13115: true}
	// Nothing worn but a ghostspeak amulet and a ring of
	// visibility or shadows.
	hopespearRitualItems = map[int]bool{
		552: true, 4250: true, 16918: true, 17771: true, // ghostspeak amulets
		4657: true, 16459: true, // ring of visibility
		28327: true, 28328: true, 28329: true, // ring of shadows (+uncharged)
	}
)

type hopespearsWill struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu       sync.Mutex
	summoned map[*game.Player]*game.NPC
}

func (h *hopespearsWill) stage(p *game.Player) int { return h.quest.GetStage(p) }

func (h *hopespearsWill) buried(p *game.Player) int { return p81Attr(p, hopespearAttrBuried) }

func (h *hopespearsWill) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	mask := h.buried(p)
	for i, varbit := range hopespearPriestVarb {
		sender.SendVarbit(varbit, (mask>>i)&1)
	}
}

func hopespearWearsGhostspeak(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return hopespearGhostspeak[p.Equipment().ItemAt(game.AmuletSlot).ID()] ||
		hopespearMoryLegs[p.Equipment().ItemAt(game.LegSlot).ID()]
}

func hopespearUnarmed(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return true
	}
	for _, slot := range []int{game.HeadSlot, game.CapeSlot, game.AmuletSlot,
		game.WeaponSlot, game.BodySlot, game.ShieldSlot, game.LegSlot,
		game.HandsSlot, game.FeetSlot, game.RingSlot} {
		id := p.Equipment().ItemAt(slot).ID()
		if id > 0 && !hopespearRitualItems[id] {
			return false
		}
	}
	return true
}

func (h *hopespearsWill) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil ||
		(ctx.NpcID != hopespearNPC && ctx.NpcID != hopespearVisibleNPC) {
		return nil
	}
	switch stage := h.stage(ctx.Player); {
	case stage >= hopespearStageDone:
		return p81Variant(hopespearPage, "hopespear-s-will-returning-to-hopespear")
	case stage >= hopespearStageStart:
		return p81Variant(hopespearPage, "hopespear-s-will-talking-to-hopespear-talking-to-hopespear-again")
	default:
		return p81Variant(hopespearPage, "hopespear-s-will-talking-to-hopespear")
	}
}

func (h *hopespearsWill) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil ||
		(event.NpcID != hopespearNPC && event.NpcID != hopespearVisibleNPC) {
		return nil
	}
	switch event.StepID {
	case hopespearGhostCond:
		return p81Answer(hopespearWearsGhostspeak(event.Player))
	case hopespearNoGhostCond:
		return p81Answer(!hopespearWearsGhostspeak(event.Player))
	}
	return nil
}

func (h *hopespearsWill) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil ||
		(event.NPCID != hopespearNPC && event.NPCID != hopespearVisibleNPC) {
		return
	}
	if strings.Contains(event.Text, hopespearStartLine) && h.stage(event.Player) < hopespearStageStart {
		h.quest.SetStage(event.Player, hopespearStageStart)
	}
}

// sayName plays the grave's "Select an option" menu of the
// five names; the chosen name is the player's line, then
// the priest rises (a name that isn't this grave's raises
// nothing).
func (h *hopespearsWill) sayName(p *game.Player, graveIndex int) {
	options := make([]string, len(hopespearNames))
	for i, name := range hopespearNames {
		options[i] = name + "."
	}
	var menu *game.OptionDialogue
	menu = game.NewOptionDialogue(0, p85OptionAction(func(option game.DialogueOption) {
		if p.GetDialogueManager().GetCurrent() != menu {
			return
		}
		chosen := int(option) // Go options are 0-based
		if chosen < 0 || chosen >= len(hopespearNames) {
			return
		}
		p.PerformAnimation(hopespearInvokeAnim, 0)
		chain := game.NewDialogueChainBuilder().
			Add(game.NewPlayerDialogue(0, hopespearNames[chosen]+".")).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				if sender := p81SenderOf(p); sender != nil {
					sender.SendInterfaceRemoval()
				}
				if chosen == graveIndex {
					h.raisePriest(p, graveIndex)
				}
			})))
		p.GetDialogueManager().StartDialogues(chain)
	}), options...)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(menu))
}

func (h *hopespearsWill) raisePriest(p *game.Player, index int) {
	h.mu.Lock()
	current := h.summoned[p]
	h.mu.Unlock()
	if current != nil && current.IsRegistered() {
		return
	}
	p.SendMessage("An undead goblin high priest rises from the grave...")
	npc := p81SpawnOwner(h.api, hopespearPriestNPCs[index], hopespearPriestTiles[index], p)
	if npc == nil {
		return
	}
	h.mu.Lock()
	h.summoned[p] = npc
	h.mu.Unlock()
	npc.PerformAnimation(hopespearRiseAnim, 0)
	npc.PerformGraphic(hopespearRiseGraphic, 0, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(hopespearRiseSound, 1, 0)
	}
}

func (h *hopespearsWill) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	index := -1
	for i, id := range hopespearGraveObjs {
		if event.ObjectID == id {
			index = i
		}
	}
	if index == -1 || !k132aQuestComplete(h.rt, event.Player, "land_of_the_goblins") {
		return
	}
	event.Handled = true
	h.sayName(event.Player, index)
}

// withholdBone: the bone is always on the priest's table;
// it stays off the floor unless the ritual was kept. Plain
// bones never drop.
func (h *hopespearsWill) withholdBone(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || event.Context == nil {
		return
	}
	index := -1
	for i, id := range hopespearPriestNPCs {
		if event.NpcID == id {
			index = i
		}
	}
	if index == -1 {
		return
	}
	if event.Context.HandledItemIDs == nil {
		event.Context.HandledItemIDs = map[int]bool{}
	}
	event.Context.HandledItemIDs[hopespearBonesItem] = true
	if event.Player == nil || !h.owesBone(event.Player, index) {
		event.Context.HandledItemIDs[hopespearBoneItems[index]] = true
	}
}

func (h *hopespearsWill) owesBone(p *game.Player, index int) bool {
	if h.stage(p) != hopespearStageStart {
		return false
	}
	if (h.buried(p)>>index)&1 == 1 {
		return false
	}
	if p81Has(p, hopespearBoneItems[index], 1) {
		return false
	}
	return hopespearUnarmed(p)
}

func (h *hopespearsWill) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	h.mu.Lock()
	if h.summoned[event.Killer] == event.NPC {
		delete(h.summoned, event.Killer)
	}
	h.mu.Unlock()
}

func (h *hopespearsWill) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !strings.EqualFold(event.Option, "Bury") {
		return
	}
	index := -1
	for i, id := range hopespearBoneItems {
		if event.ItemID == id {
			index = i
		}
	}
	if index == -1 {
		return
	}
	event.Handled = true
	p := event.Player
	if !hopespearYubiusk.contains(p.Location()) || h.stage(p) != hopespearStageStart ||
		(h.buried(p)>>index)&1 == 1 {
		p.SendMessage("Hopespear asked you to bury these bones in Yu'biusk.")
		return
	}
	if p81Flag(p, hopespearAttrBurying) {
		return
	}
	p81SetFlag(p, hopespearAttrBurying, true)
	p.SendMessage("You dig a hole in the ground...")
	p.PerformAnimation(hopespearBuryAnim, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(hopespearBurySound, 1, 0)
	}
	h.rt.p81Later(p, 1, func() { h.finishBurial(p, index) })
}

func (h *hopespearsWill) finishBurial(p *game.Player, index int) {
	p81SetFlag(p, hopespearAttrBurying, false)
	if !p81Has(p, hopespearBoneItems[index], 1) {
		return
	}
	p81Delete(p, hopespearBoneItems[index], 1)
	p.SendMessage("You bury the bones and feel a wave of gratitude from the spirit of " +
		hopespearNames[index] + ".")
	p.SetAttribute(hopespearAttrBuried, h.buried(p)|(1<<index))
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(hopespearPriestVarb[index], 1)
	}
	p.Skills().AddExperiences(game.SkillPrayer, hopespearBoneXP[index])
	if h.buried(p) == 0b11111 {
		h.quest.Complete(p, CompleteOptions{Scroll: boolPtr(false), Announce: boolPtr(false)})
	}
}

func (h *hopespearsWill) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= hopespearStageDone:
		return []string{
			"<str>I buried the bones of the five goblin high priests in Yu'biusk,</str>",
			"<str>as Hopespear asked.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	case stage >= hopespearStageStart:
		var left []string
		for i, name := range hopespearNames {
			if (h.buried(p)>>i)&1 == 0 {
				left = append(left, name)
			}
		}
		return []string{
			"Hopespear asked me to defeat the high priests in the crypt",
			"without weapons, armour or spells, and bury their bones in",
			"Yu'biusk.",
			"",
			"Still to bury: " + strings.Join(left, ", ") + ".",
		}
	}
	return nil
}

func registerHopespearsWill(rt *runtime, api *plugins.Api) *hopespearsWill {
	h := &hopespearsWill{rt: rt, api: api, summoned: map[*game.Player]*game.NPC{}}
	api.PersistAttribute(hopespearAttrBuried, 0)
	h.quest = rt.registerQuest(api, QuestDef{
		Key: "hopespears_will", Name: "Hopespear's Will",
		VarbitID: hopespearVarbit, HasVarbit: true,
		StartedValue: intPtr(hopespearStageStart), CompletionValue: intPtr(hopespearStageDone),
		QuestPoints:  0,
		OtherRewards: []string{"38,750 Prayer experience (from burying the bones)"},
		BuildJournal: h.buildJournal,
	})
	api.OnServerStartup(func(event *plugins.ServerLifecycleEvent) {
		if npc := api.SpawnNpc(hopespearNPC, hopespearTile, nil); npc != nil {
			if coordinator := npc.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
		}
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnCustomEvent("npc-drops:context", h.withholdBone)
	api.OnObjectInteraction(h.handleObjectInteraction)
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnItemAction(h.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			h.syncVarbits(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		h.mu.Lock()
		npc := h.summoned[event.Player]
		delete(h.summoned, event.Player)
		h.mu.Unlock()
		if npc != nil && npc.IsRegistered() {
			api.RemoveNpc(npc)
		}
	})
	return h
}
