package quests

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Gertrude's Cat (GertrudesCat.Quest.js, 576 lines, members).
// Gertrude (7284/7723) and the boys Shilop (3501) / Wilough
// (3503) are indexed on the "Gertrude's Cat" transcript page;
// this file selects the variant by stage, runs the start
// hook, consumes the 100 coins hand-in and completes on the
// "finishing-up" action. Fluffs (3497) is indexed only for
// her post-quest catspeak pages, so her quest interactions
// are replayed from the quest page by stage, and her
// milk/sardine/kitten hand-overs, the doogle-sardine recipe
// and NPC-crate search are supplied here.
//
// Stages (varp 180): 1 started, 2 paid the boy, 3 gave milk,
// 4 gave sardine, 5 rescued the kitten, 6 complete.
//
// The kitten stays in one random crate while the mews move
// between crates; the target is private and persisted, and
// ambient mews do not reveal it. At completion Gertrude
// plays her generic page dialogue. The reward kitten is an
// item grant only: pet following/raising and catspeak are
// unported (the plan's decision), and the Ring of Charos(a)
// kitten-choice menu has no Go producer yet, so wearing the
// ring leaves the quest at stage 5 until it is removed —
// upstream's cancel shape, named as a gap.

const (
	gertrudesCatVarp          = 180
	gertrudeStageStarted      = 1
	gertrudeStagePaidBoy      = 2
	gertrudeStageGaveMilk     = 3
	gertrudeStageGaveSardine  = 4
	gertrudeStageRescued      = 5
	gertrudeStageComplete     = 6
	gertrudeNPCID             = 7284
	gertrudeNPCID2            = 7723
	shilopNPCID               = 3501
	wiloughNPCID              = 3503
	fluffsNPCID               = 3497
	lostKittenNPCID           = 3498
	lumberyardCrateNPCID      = 3499
	gertrudesCatPage          = "Gertrude's Cat"
	gertrudeReturnVariant     = "making-seasoned-sardines-returning-the-kitten-to-fluffs"
	gertrudeKittenSpeaker     = "Fluffs' kitten"
	gertrudeFluffsSpeaker     = "Fluffs"
	gertrudeRanOffActionID    = "9c0VXK"
	gertrudeKittenLingerTicks = 8
	gertrudeStartHook         = "quest:gertrude-s-cat:start"
	gertrudeCoinsActionID     = "YQId7G"
	gertrudeCompleteActionID  = "Rf4BAK"
	gertrudeReplaceActionID   = "Q44J0B"
	gertrudeHintBoxPrefix     = "fluffs-hint-box:"
	gertrudeKittenCrateAttr   = "gertrudes-cat:kitten-crate"
	gertrudeMewMinTicks       = 25
	gertrudeMewMaxTicks       = 49
	gertrudeMewSoundID        = 339
)

const (
	rawSardineItemID      = 327
	bottomlessMilkItemID  = 33089
	seasonedSardineItemID = 1552
	fluffsKittenItemID    = 1554
	doogleLeavesItemID    = 1573
	chocolateCakeItemID   = 1897
	stewItemID            = 2003
)

var gertrudeKittenItems = []int{1555, 1556, 1557, 1558, 1559, 1560}

// The six lumber-yard crate spawn tiles (npc-spawns.json,
// NPC 3499 inside the yard bounds), transcribed.
var gertrudeCrateTiles = []string{
	"3298,3514", "3303,3506", "3305,3500",
	"3307,3507", "3310,3499", "3315,3515",
}

var gertrudeFluffsHints = map[int]map[string]string{
	gertrudeStagePaidBoy: {
		"pick-up": "finding-fluffs-pick-up-fluffs",
		"stroke":  "finding-fluffs-stroke-fluffs",
	},
	gertrudeStageGaveMilk: {
		"pick-up": "finding-fluffs-pick-up-fluffs-2",
		"stroke":  "finding-fluffs-pick-up-fluffs-2",
	},
	gertrudeStageGaveSardine: {
		"pick-up": "making-seasoned-sardines-pick-up-fluffs",
		"stroke":  "making-seasoned-sardines-pick-up-fluffs",
	},
}

// The statement step each Fluffs hint becomes.
var gertrudeHintStages = map[string]int{
	"0lp0da": gertrudeStagePaidBoy,
	"hvqx21": gertrudeStagePaidBoy,
	"019G3T": gertrudeStageGaveMilk,
	"nPc5q9": gertrudeStageGaveSardine,
}

// gertrudeKittenMenuRequest is the
// "gertrude:initial-kitten-menu" query (Ring of Charos(a)
// kitten choice); no Go producer opens it yet.
type gertrudeKittenMenuRequest struct {
	Player *game.Player
	Opened bool
	Cancel func()
	Choose func(kitten int)
}

// bottomlessMilkSpendRequest is the "bottomless-milk:spend"
// query; unanswered reads unspent, as upstream.
type bottomlessMilkSpendRequest struct {
	Player *game.Player
	Type   int
	Item   game.Item
	Spent  bool
}

type gertrudesCat struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	returnedKittens map[*game.Player]*game.NPC
	returningFluffs map[*game.Player]*game.NPC
	chosenKittens   map[*game.Player]int
	scrollKittens   map[*game.Player]int
	initialMenus    map[*game.Player]any
	mewCountdowns   map[*game.NPC]int
}

func gertrudeIsGertrude(npcID int) bool {
	return npcID == gertrudeNPCID || npcID == gertrudeNPCID2
}

func gertrudeIsQuestNPC(npcID int) bool {
	return gertrudeIsGertrude(npcID) || npcID == shilopNPCID ||
		npcID == wiloughNPCID || npcID == fluffsNPCID
}

func gertrudesCatJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= gertrudeStageComplete:
		return []string{
			"<str>I found Fluffs and returned her kitten.</str>",
			"<str>Gertrude gave me a kitten of my own.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= gertrudeStageRescued:
		return []string{"Fluffs ran home with her kitten.",
			"I should return to <col=800000>Gertrude</col>."}
	case stage >= gertrudeStageGaveSardine:
		return []string{
			"Fluffs is fed but afraid to leave.",
			"I can hear a <col=800000>kitten mewing in the lumber yard crates</col>.",
		}
	case stage >= gertrudeStageGaveMilk:
		return []string{
			"Fluffs is no longer thirsty.",
			"Gertrude said she likes a raw sardine seasoned with <col=800000>doogle leaves</col>.",
		}
	case stage >= gertrudeStagePaidBoy:
		return []string{
			"Shilop saw Fluffs at the abandoned lumber yard",
			"north-east of the Jolly Boar Inn.",
		}
	case stage >= gertrudeStageStarted:
		return []string{"Gertrude asked me to speak to",
			"<col=800000>Shilop and Wilough</col> in Varrock marketplace."}
	}
	return []string{"I can start this quest by talking to <col=800000>Gertrude</col> in her house just west of <col=800000>Varrock</col>."}
}

func (g *gertrudesCat) reward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillCooking, 1525)
	}
	p81Give(p, chocolateCakeItemID, 1)
	p81Give(p, stewItemID, 1)
	kitten, chosen := g.chosenKittens[p]
	if !chosen {
		kitten = gertrudeKittenItems[p81RandInt(len(gertrudeKittenItems))]
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		giveReward(p, kitten, 1)
	} else {
		p81Give(p, kitten, 1)
	}
	if opts.scroll() {
		g.scrollKittens[p] = kitten
	}
}

func (g *gertrudesCat) scrollKitten(p *game.Player) (int, bool) {
	kitten, ok := g.scrollKittens[p]
	delete(g.scrollKittens, p)
	return kitten, ok
}

func gertrudeVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= gertrudeStageComplete:
		return p81Variant("Gertrude", "standard-dialogue-on-pay-to-play-worlds")
	case stage >= gertrudeStageRescued:
		return p81Variant(gertrudesCatPage, "finishing-up")
	case stage >= gertrudeStageGaveSardine:
		return p81Variant(gertrudesCatPage, "making-seasoned-sardines-talking-to-gertrude-after-giving-fluffs-the-sardine")
	case stage >= gertrudeStageGaveMilk:
		return p81Variant(gertrudesCatPage, "finding-fluffs-talking-to-gertrude-again")
	case stage >= gertrudeStagePaidBoy:
		return p81Variant(gertrudesCatPage, "talking-to-shilop-and-wilough-talking-to-gertrude-again")
	case stage >= gertrudeStageStarted:
		return p81Variant(gertrudesCatPage, "starting-off-talking-to-gertrude-again")
	}
	return p81Variant(gertrudesCatPage, "starting-off")
}

func gertrudeBoyVariant(npcID, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= gertrudeStageRescued:
		return nil
	case stage >= gertrudeStageGaveSardine:
		return p81Variant(gertrudesCatPage, "finding-fluffs-talking-to-shilop-and-wilough-again")
	case stage >= gertrudeStagePaidBoy:
		if npcID == wiloughNPCID {
			return p81Variant(gertrudesCatPage, "talking-to-shilop-and-wilough-talking-to-them-again")
		}
		return p81Variant("Shilop", "standard-dialogue-after-paying-him")
	case stage >= gertrudeStageStarted:
		return p81Variant(gertrudesCatPage, "talking-to-shilop-and-wilough")
	}
	return nil
}

func (g *gertrudesCat) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := g.quest.GetStage(ctx.Player)
	if gertrudeIsGertrude(ctx.NpcID) {
		return gertrudeVariant(stage)
	}
	if ctx.NpcID == shilopNPCID || ctx.NpcID == wiloughNPCID {
		return gertrudeBoyVariant(ctx.NpcID, stage)
	}
	return nil
}

// handleGertrudeInteraction replays Gertrude's quest talk
// from the quest page while the quest is live.
func (g *gertrudesCat) handleGertrudeInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !gertrudeIsGertrude(event.NpcID) {
		return false
	}
	stage := g.quest.GetStage(event.Player)
	if stage < gertrudeStageStarted || stage >= gertrudeStageComplete {
		return false
	}
	variant := gertrudeVariant(stage)
	g.rt.startTranscript(event.Player, event.NpcID, variant.Page, variant.Variant, event.NPC)
	return true
}

func (g *gertrudesCat) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	// Gertrude's pages only; other quests share the same
	// prose and must answer it themselves.
	if !gertrudeIsGertrude(event.NpcID) && event.NpcID != shilopNPCID && event.NpcID != wiloughNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	coins := event.Player.Inventory().GetAmount(coinsItemID)
	full := event.Player.Inventory().IsFull()
	switch {
	case strings.Contains(value, "does not have at least 100 coins"):
		return p81Answer(coins < 100)
	case strings.Contains(value, "at least 100 coins"):
		return p81Answer(coins >= 100)
	case strings.Contains(value, "no free inventory space"):
		return p81Answer(full)
	case strings.Contains(value, "free inventory space"):
		return p81Answer(!full)
	}
	return nil
}

func (g *gertrudesCat) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != gertrudeStartHook {
		return
	}
	if g.quest.GetStage(event.Player) < gertrudeStageStarted {
		g.quest.SetStage(event.Player, gertrudeStageStarted)
	}
}

func (g *gertrudesCat) wearingCharosRing(p *game.Player) bool {
	return p.Equipment() != nil && p.Equipment().Get(game.RingSlot).ID() == ringOfCharosItemID
}

func (g *gertrudesCat) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := g.quest.GetStage(p)
	// The dump wraps wiki conditionals as unavailable steps
	// mid-branch; skip past them for this quest's NPCs.
	if gertrudeIsQuestNPC(event.NPCID) &&
		(event.Step.Type == "unavailable" || event.Step.Type == "reference") {
		event.Handled = true
		event.End = false
		return
	}
	// Fluffs' hints are a message box with its chat line;
	// the dump has them as action steps, so each is handed
	// back as a statement step.
	if event.NPCID == fluffsNPCID && gertrudeHintStages[event.StepID] == stage && stage != 0 {
		event.Steps = []definition.DialogueStep{{
			Type: "message", ID: gertrudeHintBoxPrefix + event.StepID, Text: event.Text,
		}}
		event.Handled = true
		return
	}
	if event.Kind == "message" && strings.HasPrefix(event.StepID, gertrudeHintBoxPrefix) {
		event.Box = &game.NpcDialogueBox{Statement: true}
		event.Handled = true
		return
	}
	if event.StepID == gertrudeRanOffActionID {
		g.removeKitten(p)
		p.SendMessage(event.Text)
		event.Handled = true
		return
	}
	switch event.StepID {
	case gertrudeCoinsActionID:
		if stage >= gertrudeStagePaidBoy {
			event.Handled = true
			return
		}
		if p.Inventory().GetAmount(coinsItemID) < 100 {
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, coinsItemID, 100)
		p.SendMessage("You give the lad 100 coins.")
		g.quest.SetStage(p, gertrudeStagePaidBoy)
		event.Handled = true
	case gertrudeCompleteActionID:
		g.handleCompleteAction(event, stage)
	case gertrudeReplaceActionID:
		event.Handled = true
		if p.Inventory().GetAmount(coinsItemID) < 100 {
			p.SendMessage("You need 100 coins to buy another kitten.")
			event.End = true
			return
		}
		if p.Inventory().IsFull() {
			p.SendMessage("You need a free inventory slot.")
			event.End = true
			return
		}
		p81Delete(p, coinsItemID, 100)
		p81Give(p, gertrudeKittenItems[0], 1)
		p.SendMessage("Gertrude gives you another kitten.")
	}
}

func (g *gertrudesCat) handleCompleteAction(event *game.NpcDialogueActionEvent, stage int) {
	p := event.Player
	if !g.quest.IsComplete(p) && stage >= gertrudeStageRescued && p81FreeSlots(p) < 3 {
		p.SendMessage("You need three free inventory slots to receive Gertrude's rewards.")
		event.Handled = true
		event.End = true
		return
	}
	if !g.quest.IsComplete(p) && stage >= gertrudeStageRescued {
		if !g.wearingCharosRing(p) {
			delete(g.initialMenus, p)
			g.quest.Complete(p, CompleteOptions{})
		} else {
			token := &struct{}{}
			g.initialMenus[p] = token
			cancel := func() {
				if g.initialMenus[p] == token {
					delete(g.initialMenus, p)
				}
			}
			request := &gertrudeKittenMenuRequest{
				Player: p,
				Cancel: cancel,
				Choose: func(kitten int) {
					if g.initialMenus[p] != token {
						return
					}
					delete(g.initialMenus, p)
					if g.quest.IsComplete(p) || g.quest.GetStage(p) != gertrudeStageRescued {
						return
					}
					if !g.wearingCharosRing(p) {
						p.SendMessage("Wear your Ring of Charos(a) to choose a kitten. Talk to Gertrude again.")
						return
					}
					if p81FreeSlots(p) < 3 {
						p.SendMessage("You need three free inventory slots to receive Gertrude's rewards.")
						return
					}
					valid := false
					for _, id := range gertrudeKittenItems {
						if id == kitten {
							valid = true
						}
					}
					if !valid {
						return
					}
					g.chosenKittens[p] = kitten
					g.quest.Complete(p, CompleteOptions{})
					delete(g.chosenKittens, p)
				},
			}
			g.rt.emitEvent("gertrude:initial-kitten-menu", request)
			if !request.Opened {
				cancel()
			}
		}
	}
	event.Handled = true
	event.End = true
}

// handleItemOnCat is Fluffs' hand-overs: milk, seasoned
// sardine, then her kitten.
func (g *gertrudesCat) handleItemOnCat(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.NpcID != fluffsNPCID {
		return
	}
	p := event.Player
	stage := g.quest.GetStage(p)
	switch {
	case (event.ItemID == bucketOfMilkItemID || event.ItemID == bottomlessMilkItemID) &&
		stage == gertrudeStagePaidBoy:
		if event.ItemID == bucketOfMilkItemID {
			p81Delete(p, bucketOfMilkItemID, 1)
			p81Give(p, bucketItemID, 1)
		} else {
			use := &bottomlessMilkSpendRequest{Player: p, Type: bucketOfMilkItemID, Item: event.Item}
			g.rt.emitEvent("bottomless-milk:spend", use)
			if !use.Spent {
				p.SendMessage("Fluffs is not interested right now.")
				event.Handled = true
				return
			}
		}
		g.quest.SetStage(p, gertrudeStageGaveMilk)
		p.SendMessage("Fluffs laps up the milk.")
		event.Handled = true
	case event.ItemID == seasonedSardineItemID && stage == gertrudeStageGaveMilk:
		p81Delete(p, seasonedSardineItemID, 1)
		g.quest.SetStage(p, gertrudeStageGaveSardine)
		p.SendMessage("Fluffs eats the seasoned sardine, but still seems afraid.")
		event.Handled = true
	case event.ItemID == fluffsKittenItemID && stage == gertrudeStageGaveSardine:
		p81Delete(p, fluffsKittenItemID, 1)
		g.quest.SetStage(p, gertrudeStageRescued)
		g.returnKitten(p, event.Target)
		event.Handled = true
	case event.ItemID == bucketOfMilkItemID || event.ItemID == bottomlessMilkItemID ||
		event.ItemID == seasonedSardineItemID || event.ItemID == fluffsKittenItemID:
		p.SendMessage("Fluffs is not interested right now.")
		event.Handled = true
	}
}

// returnKitten plays the return scene: Fluffs and her
// kitten purr, then run off home together.
func (g *gertrudesCat) returnKitten(p *game.Player, fluffs *game.NPC) {
	g.removeKitten(p)
	if fluffs != nil {
		g.returningFluffs[p] = fluffs
	}
	var kitten *game.NPC
	if fluffs != nil {
		at := fluffs.Location()
		kitten = p81SpawnOwner(g.api, lostKittenNPCID,
			game.Location{X: at.X, Y: at.Y - 1, Z: at.Z}, p)
	}
	if kitten != nil {
		g.returnedKittens[p] = kitten
		scheduleLater(g.rt, gertrudeKittenLingerTicks, func() {
			if g.returnedKittens[p] == kitten {
				g.removeKitten(p)
			}
		})
	}
	if !g.rt.startTranscript(p, fluffsNPCID, gertrudesCatPage, gertrudeReturnVariant, fluffs) {
		g.removeKitten(p)
	}
}

func (g *gertrudesCat) removeKitten(p *game.Player) {
	delete(g.returningFluffs, p)
	kitten := g.returnedKittens[p]
	if kitten == nil {
		return
	}
	delete(g.returnedKittens, p)
	g.api.RemoveNpc(kitten)
}

// bindKittenLine binds the return scene's overhead purrs to
// the Fluffs handed to and the kitten actor.
func (g *gertrudesCat) bindKittenLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Step.Presentation != "overhead" {
		return
	}
	speaker := event.Step.Speaker
	var actor *game.NPC
	switch speaker {
	case gertrudeKittenSpeaker:
		actor = g.returnedKittens[event.Player]
	case gertrudeFluffsSpeaker:
		actor = g.returningFluffs[event.Player]
	default:
		return
	}
	if g.returningFluffs[event.Player] == nil && g.returnedKittens[event.Player] == nil {
		return
	}
	if actor != nil {
		event.Actors = []game.DialogueActor{actor}
	} else {
		event.Skip = true
	}
}

func gertrudeFluffsVariant(action string, stage int) string {
	if action == "talk-to" {
		return "finding-fluffs-talk-to-fluffs"
	}
	hints, ok := gertrudeFluffsHints[stage]
	if !ok {
		hints = gertrudeFluffsHints[gertrudeStagePaidBoy]
	}
	return hints[action]
}

// handleFluffsInteraction replays Fluffs' stage-appropriate
// quest variant, claiming the click before the catspeak
// conversation or generic fallback.
func (g *gertrudesCat) handleFluffsInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != fluffsNPCID {
		return false
	}
	stage := g.quest.GetStage(event.Player)
	if stage >= gertrudeStageRescued {
		return false
	}
	action := strings.ToLower(p81NpcOptionOf(event))
	variant := gertrudeFluffsVariant(action, stage)
	if variant == "" {
		return false
	}
	g.rt.startTranscript(event.Player, fluffsNPCID, gertrudesCatPage, variant, event.NPC)
	return true
}

func (g *gertrudesCat) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return ids[0] == id || ids[1] == id }
	if !has(doogleLeavesItemID) || !has(rawSardineItemID) {
		return
	}
	p := event.Player
	p81Delete(p, doogleLeavesItemID, 1)
	p81Delete(p, rawSardineItemID, 1)
	p81Give(p, seasonedSardineItemID, 1)
	p.SendMessage("You rub the doogle leaves all over the sardine.")
	event.Handled = true
}

func gertrudeIsLumberyardCrate(npcID int, at game.Location) bool {
	return npcID == lumberyardCrateNPCID && at.Z == 0 &&
		at.X >= 3298 && at.X <= 3315 && at.Y >= 3499 && at.Y <= 3515
}

func (g *gertrudesCat) kittenCrate(p *game.Player) string {
	tile, _ := p.GetAttribute(gertrudeKittenCrateAttr).(string)
	for _, known := range gertrudeCrateTiles {
		if tile == known {
			return tile
		}
	}
	// Lazy selection also covers saves already at stage 4.
	tile = gertrudeCrateTiles[p81RandInt(len(gertrudeCrateTiles))]
	p.SetAttribute(gertrudeKittenCrateAttr, tile)
	return tile
}

func (g *gertrudesCat) resetKittenCrate(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key == "gertrudes_cat" && event.Stage == 0 {
		event.Player.SetAttribute(gertrudeKittenCrateAttr, nil)
	}
}

// processCrateArea mews from the lumber-yard crates on a
// per-crate countdown, independent of the kitten's crate.
func (g *gertrudesCat) processCrateArea(actor game.AreaActor) {
	if actor == nil || !actor.IsNPC() {
		return
	}
	npc := actor.AsNPC()
	if npc == nil || !gertrudeIsLumberyardCrate(npc.ContentID(), npc.Location()) {
		return
	}
	remaining, known := g.mewCountdowns[npc]
	if !known {
		remaining = gertrudeMewMinTicks + p81RandInt(gertrudeMewMaxTicks-gertrudeMewMinTicks+1)
	}
	if remaining > 1 {
		g.mewCountdowns[npc] = remaining - 1
		return
	}
	npc.ForceChat("Mew!")
	at := npc.Location()
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: gertrudeMewSoundID, X: at.X, Y: at.Y, Level: at.Z,
		Radius: 10, Source: npc,
	})
	delete(g.mewCountdowns, npc)
}

// handleCrateSearch: only the player's fixed crate contains
// the kitten.
func (g *gertrudesCat) handleCrateSearch(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	at := event.Location
	if event.NPC != nil {
		at = event.NPC.Location()
	}
	if !gertrudeIsLumberyardCrate(event.NpcID, at) {
		return false
	}
	if strings.ToLower(p81NpcOptionOf(event)) != "search" {
		return false
	}
	p := event.Player
	if g.quest.GetStage(p) != gertrudeStageGaveSardine || p81Has(p, fluffsKittenItemID, 1) {
		p.SendMessage("You search the crate but find nothing.")
		return true
	}
	if fmt.Sprintf("%d,%d", at.X, at.Y) != g.kittenCrate(p) {
		p.SendMessage("You search the crate but find nothing.")
		return true
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory slot.")
		return true
	}
	p81Give(p, fluffsKittenItemID, 1)
	p.SendMessage("You find Fluffs' kitten!")
	return true
}

func registerGertrudesCat(rt *runtime, api *plugins.Api) *gertrudesCat {
	g := &gertrudesCat{
		rt: rt, api: api,
		returnedKittens: make(map[*game.Player]*game.NPC),
		returningFluffs: make(map[*game.Player]*game.NPC),
		chosenKittens:   make(map[*game.Player]int),
		scrollKittens:   make(map[*game.Player]int),
		initialMenus:    make(map[*game.Player]any),
		mewCountdowns:   make(map[*game.NPC]int),
	}
	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "gertrudes_cat",
		Name:            "Gertrude's Cat",
		VarpID:          gertrudesCatVarp,
		HasVarp:         true,
		StartedValue:    intPtr(gertrudeStageStarted),
		CompletionValue: intPtr(gertrudeStageComplete),
		QuestPoints:     1,
		XPRewards:       []XPReward{{SkillID: game.SkillCooking, Amount: 1525, Label: "Cooking"}},
		ScrollItemFunc:  g.scrollKitten,
		RewardItemLabel: "A pet kitten",
		OtherRewards:    []string{"A chocolate cake and a bowl of stew", "The ability to raise cats"},
		BuildJournal:    gertrudesCatJournal,
		OnReward:        g.reward,
	})
	api.PersistAttribute(gertrudeKittenCrateAttr, nil)
	area := game.NewArea("Gertrude's Cat lumber yard",
		[]game.Boundary{game.NewBoundary(3298, 3315, 3499, 3515, 0)})
	area.ProcessHook = g.processCrateArea
	api.RegisterArea(area)
	api.OnCustomEvent("quest:stage-changed", g.resetKittenCrate)
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcInteraction("Gertrude", map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleGertrudeInteraction,
	})
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnCustomEvent("npc-dialogue:line", g.bindKittenLine)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			g.removeKitten(event.Player)
		}
	})
	fluffsActions := map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleFluffsInteraction,
		"Pick-up": g.handleFluffsInteraction,
		"Stroke":  g.handleFluffsInteraction,
	}
	api.OnNpcInteraction("Gertrude's cat", fluffsActions)
	noted := false
	api.OnItemOnNpc(g.handleItemOnCat, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(g.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcInteraction("Crate", map[string]plugins.NpcInteractionHandler{
		"Search": g.handleCrateSearch,
	})
	return g
}
