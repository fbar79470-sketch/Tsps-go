package quests

import (
	"math"
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sea Slug (SeaSlug.Quest.js, 632 lines, members, plus
// seaslug/Scenes.SeaSlug.js in seaslug_scenes.go). The
// words come from the "Sea Slug" transcript page.
// Caroline, Bailey, Kennith, Kent and the Holgart ids
// are all indexed, so this plugin supplies the variant
// selector, the prose-condition answers, the start
// hook, the completion action and the stage transitions
// the transcript does not carry.
//
// Stages (varp 159): 1 started, 2 needs swamp paste, 3
// boat repaired, 4 spoken to Kennith, 5 sailed to Kent,
// 6 spoken to Kent, 7 lit torch, 8 Kennith needs
// escape, 9 panel opened, 10 needs crane, 11 saved
// Kennith, 12 complete. 1 quest point, 7,175 Fishing
// XP, oyster pearls.
//
//   - Holgart's boat (stage 3 on): every crossing,
//     Talk-to or Travel, is a ferries rowing trip. The
//     Ferries plugin is unported in Go, so the crossing
//     emits "ferries:travel" and falls back to the
//     plain move, exactly as upstream does without it.
//   - The swamp paste goes on "You give Holgart the
//     swamp paste." (1 -> 3), then the boat repair
//     cutscene plays, as do Kent's grab, the panel kick
//     and the crane.
//   - The platform's and cabin's doors are ordinary
//     doors: live opens them in place and walks the
//     player through.
//   - The platform Holgart is the world's 6241, which
//     shows 5070 while slug2_npc_track1 is 0.
//
// Gaps: the swamp-paste mixing recipe (flour + swamp
// tar on a fire) is not wired here (upstream's own).

const (
	ssPage                    = "Sea Slug"
	ssVarp                    = 159
	ssStageStarted            = 1
	ssStageNeedsSwampPaste    = 2
	ssStageBoatRepaired       = 3
	ssStageSpokenToKennith    = 4
	ssStageSailedToKent       = 5
	ssStageSpokenToKent       = 6
	ssStageLitTorch           = 7
	ssStageKennithNeedsEscape = 8
	ssStagePanelOpened        = 9
	ssStageNeedsCrane         = 10
	ssStageSavedKennith       = 11
	ssStageComplete           = 12
	ssStartHook               = "quest:sea-slug:start"
	ssCompleteActionID        = "U0muMo"
	ssKentActionID            = "EkOxin"
	ssKentFirstVariant        = "at-the-shipwreck-island-talking-to-kent"
	ssCarolineNPCID           = 5067
	ssBaileyNPCID             = 5066
	ssKentNPCID               = 5074
	ssSwampPasteItemID        = 1941
	ssSwampTarItemID          = 1939
	ssLitTorchItemID          = 594
	ssUnlitTorchItemID        = 596
	ssDrySticksItemID         = 1468
	ssDampSticksItemID        = 1467
	ssOysterPearlsItemID      = 413
	ssScrollItemID            = 1466 // seasluginv
	ssCompletionJingle        = 154  // quest complete 3
	ssLoosePanelObjectID      = 18251
	ssCraneObjectID2          = 18327 // seaslug_crane
	ssPlatformLadderID        = 18324 // seaslug_ladder (Climb-up)
	ssPlatformMinX            = 2750
	ssFiremakingRequirement   = 30
	// Torch lighting: 77.34% (198/256) at level 30, 100%
	// from level 43 (wiki chart).
	ssTorchChanceAt30     = 198.0 / 256
	ssTorchMaxLevel       = 43
	ssDryingSeq           = 4809 // seaslug_player_drying_sticks
	ssDryingGraphic       = 791  // seaslug_drying_sticks
	ssDryingSound         = 3023 // slug_dry_sticks
	ssDryingDelay         = 15
	ssTorchLitSound       = 3028 // slug_torch_lit
	ssTorchLadderMsg      = "The fishermen seem afraid of your torch."
	ssUnlitLadderVariant  = "rescuing-kennith-attempting-to-go-upstairs-with-an-unlit-torch"
	ssLadderSmackActionID = "wgQntK" // "The player is dealt 4 Hitpoints."
	ssLadderSmackDamage   = 4
	ssSwampPasteGivenStep = "rSdV8b" // "You give Holgart the swamp paste."
	ssBoatRepairActionID  = "YlJKOo" // "Cutscene starts, focusing on Holgart fixing the boat."
	ssUnlitTorchDropID    = "ab-u4V" // full bag: "The unlit torch is dropped to the ground."
	ssCraneFarVariant     = "freeing-kennith-using-the-crane"
	ssRewardFishingXP     = 7175

	// Holgart's crossings (the ferries routes).
	ssRoutePlatform     = "sea-slug-platform"
	ssRouteIsland       = "sea-slug-island"
	ssRouteIslandReturn = "sea-slug-island-return"
	ssRouteWitchaven    = "sea-slug-witchaven"
)

var ssKennithNPCIDs = map[int]bool{5062: true, 5063: true}
var ssHolgartNPCIDs = map[int]bool{
	5068: true, 5069: true, 5070: true, 7324: true,
	5072: true, 5073: true, 7789: true,
}

var (
	ssPlatformTile = game.Location{X: 2784, Y: 3276, Z: 0}
	ssIslandTile   = game.Location{X: 2794, Y: 3320, Z: 0}
	ssShoreTile    = game.Location{X: 2720, Y: 3305, Z: 0}
)

// ssTravelSteps maps transcript travel steps to routes.
var ssTravelSteps = map[string]string{
	"46f1OE": ssRoutePlatform,     // "You arrive at the fishing platform."
	"zUdSJX": ssRouteIsland,       // "You arrive on a small island."
	"w8c3IN": ssRouteWitchaven,    // "Holgart takes the player back to Witchaven."
	"Jn71UA": ssRouteIslandReturn, // "You arrive at the fishing platform."
	"i9MI4w": ssRouteWitchaven,    // "The boat arrives at Witchaven."
}

var ssRouteFallback = map[string]game.Location{
	ssRoutePlatform:     ssPlatformTile,
	ssRouteIsland:       ssIslandTile,
	ssRouteIslandReturn: ssPlatformTile,
	ssRouteWitchaven:    ssShoreTile,
}

var ssUnlitTorchReceiveIDs = map[string]bool{"G6lOss": true, "o9pnQL": true}

// ssTorchBoxStepIDs: "Bailey gives you a torch." — an
// item box with the unlit torch, the torch after it.
var ssTorchBoxStepIDs = map[string]bool{"05RBJj": true, "wKrin9": true}

// FerriesTravelEvent is the "ferries:travel" payload:
// the player and the route, claimed by the Ferries
// plugin when it exists. No Go ferries producer answers
// yet, so crossings fall back to the plain move, as
// upstream does without the plugin (named limit).
type FerriesTravelEvent struct {
	Player  *game.Player
	Route   string
	Handled bool
}

// SeaSlugHolgartBoatEvent is the
// "sea-slug:holgart-boat" payload: The Slug Menace sets
// Lost once it has taken Holgart's boat, and answers
// his Travel itself then.
type SeaSlugHolgartBoatEvent struct {
	Player *game.Player
	Lost   bool
}

type seaSlug struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *ssScenes
	// random is the torch-lighting roll (Math.random
	// upstream); injectable for tests.
	random func() float64
}

func (s *seaSlug) held(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1)
}

// advance moves from -> to, only from that stage.
func (s *seaSlug) advance(p *game.Player, from, to int) {
	if s.quest.GetStage(p) == from {
		s.quest.SetStage(p, to)
	}
}

func (s *seaSlug) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	history := []string{
		"<str>I agreed to find Caroline's husband Kent and son Kennith.</str>",
		"",
	}
	switch stage {
	case 0:
		return []string{
			"I can start this quest by speaking to <col=800000>Caroline</col>",
			"on the coast <col=800000>east of Ardougne</col>.",
			"",
			"I need level 30 <col=800000>Firemaking</col>.",
		}
	case ssStageStarted:
		return append(history, "I should speak to <col=800000>Holgart</col> about reaching the Fishing Platform.")
	case ssStageNeedsSwampPaste:
		if s.held(p, ssSwampPasteItemID) {
			return append(history, "I should give my <col=800000>swamp paste</col> to Holgart.")
		}
		return append(history, "Holgart needs <col=800000>swamp paste</col> to repair his boat.")
	case ssStageBoatRepaired:
		return append(history, "Holgart's boat is repaired. I should sail to the <col=800000>Fishing Platform</col>.")
	case ssStageSpokenToKennith, ssStageSailedToKent:
		return append(history, "I found Kennith hiding on the platform. I need to find <col=800000>Kent</col>.")
	case ssStageSpokenToKent:
		return append(history, "Sea slugs fear heat. I need Bailey's torch and a way to <col=800000>light it</col>.")
	case ssStageLitTorch:
		return append(history, "My torch keeps the fishermen away. I should return to <col=800000>Kennith</col>.")
	case ssStageKennithNeedsEscape:
		return append(history, "Kennith needs another escape route. The nearby wall panel looks weak.")
	case ssStagePanelOpened:
		return append(history, "I opened the wall. I should tell <col=800000>Kennith</col>.")
	case ssStageNeedsCrane:
		return append(history, "I need to use the <col=800000>crane</col> to lower Kennith into Holgart's boat.")
	case ssStageSavedKennith:
		return append(history, "Kennith is safe. I should return to <col=800000>Caroline</col>.")
	default:
		return append(history,
			"<str>I rescued Kennith and helped reunite Caroline's family.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
}

func ssReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillFishing, ssRewardFishingXP)
	}
}

func (s *seaSlug) carolineVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= ssStageComplete:
		return nil
	case stage >= ssStageSavedKennith:
		return p81Variant(ssPage, "freeing-kennith-talking-to-caroline")
	case stage >= ssStageStarted:
		return p81Variant(ssPage, "starting-off-talking-to-caroline-again")
	default:
		return p81Variant(ssPage, "starting-off")
	}
}

func (s *seaSlug) holgartVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage < ssStageStarted:
		return nil
	case stage == ssStageStarted:
		// Live goes straight from 1 to 3 when the paste is
		// already in the pack.
		if !s.held(p, ssSwampPasteItemID) {
			s.quest.SetStage(p, ssStageNeedsSwampPaste)
		}
		return p81Variant(ssPage, "talking-to-holgart")
	case stage == ssStageNeedsSwampPaste:
		if s.held(p, ssSwampPasteItemID) {
			return p81Variant(ssPage, "talking-to-holgart")
		}
		return p81Variant(ssPage, "talking-to-holgart-talking-to-holgart-again")
	case stage == ssStageBoatRepaired:
		return p81Variant(ssPage, "talking-to-holgart-talking-to-holgart-after-fixing-the-boat")
	case stage == ssStageSpokenToKennith:
		return p81Variant(ssPage, "talking-to-holgart-after-talking-to-kennith")
	case stage == ssStageSailedToKent:
		return p81Variant(ssPage, "at-the-shipwreck-island-talking-to-holgart")
	case stage == ssStageSpokenToKent:
		return p81Variant(ssPage, "at-the-shipwreck-island-talking-to-holgart-again-before-returning-to-the-fishing-platform")
	case stage >= ssStageSavedKennith:
		return p81Variant(ssPage, "freeing-kennith-talking-to-holgart")
	case stage >= ssStageLitTorch:
		return p81Variant(ssPage, "at-the-fishing-platform-talking-to-holgart-at-the-fishing-platform")
	default:
		return p81Variant(ssPage, "at-the-shipwreck-island-talking-to-holgart")
	}
}

func (s *seaSlug) kennithVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage == ssStageBoatRepaired:
		return p81Variant(ssPage, "at-the-fishing-platform-talking-to-kennith")
	case stage >= ssStageSpokenToKennith && stage <= ssStageSpokenToKent:
		return p81Variant(ssPage, "at-the-fishing-platform-subsequent-dialogue-with-kennith")
	case stage == ssStageLitTorch || stage == ssStageKennithNeedsEscape:
		return p81Variant(ssPage, "rescuing-kennith-talking-to-kennith")
	case stage == ssStagePanelOpened:
		return p81Variant(ssPage, "freeing-kennith-talking-to-kennith-after-making-a-hole-in-the-wall")
	case stage >= ssStageNeedsCrane:
		return p81Variant(ssPage, "freeing-kennith-subsequent-dialogue-with-kennith")
	default:
		return nil
	}
}

func (s *seaSlug) baileyVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= ssStageSavedKennith:
		return p81Variant(ssPage, "freeing-kennith-talking-to-bailey-after-freeing-kennith")
	case stage == ssStageSpokenToKent:
		if s.held(p, ssUnlitTorchItemID) {
			return p81Variant(ssPage, "rescuing-kennith-talking-to-bailey-again-with-the-unlit-torch")
		}
		return p81Variant(ssPage, "rescuing-kennith-talking-to-bailey")
	case stage >= ssStageLitTorch && stage < ssStageSavedKennith:
		if s.held(p, ssLitTorchItemID) {
			return p81Variant(ssPage, "rescuing-kennith-talking-to-bailey-with-the-lit-torch")
		}
		// A lost torch is replaced by the first
		// conversation's "loses their unlit torch" branch;
		// the "again with the unlit torch" line would
		// leave the player stuck.
		if !s.held(p, ssUnlitTorchItemID) {
			return p81Variant(ssPage, "rescuing-kennith-talking-to-bailey")
		}
		return p81Variant(ssPage, "rescuing-kennith-talking-to-bailey-again-with-the-unlit-torch")
	default:
		return p81Variant(ssPage, "at-the-fishing-platform-talking-to-bailey")
	}
}

func (s *seaSlug) kentVariant(stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage == ssStageSailedToKent:
		return p81Variant(ssPage, ssKentFirstVariant)
	case stage >= ssStageSpokenToKent:
		return p81Variant(ssPage, "at-the-shipwreck-island-subsequent-dialogue-with-kent")
	default:
		return nil
	}
}

func (s *seaSlug) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := s.quest.GetStage(p)
	if stage >= ssStageComplete {
		// Let the named-NPC pages own their canonical
		// post-quest dialogue (and The Slug Menace's
		// shared Holgart/Bailey conversations) once this
		// quest is done.
		if npcID == ssCarolineNPCID {
			return p81Variant("Caroline", "after-sea-slug")
		}
		return nil
	}
	switch {
	case npcID == ssCarolineNPCID:
		return s.carolineVariant(stage)
	case ssHolgartNPCIDs[npcID]:
		return s.holgartVariant(stage, p)
	case ssKennithNPCIDs[npcID]:
		if stage == ssStageBoatRepaired {
			s.quest.SetStage(p, ssStageSpokenToKennith)
		}
		if stage == ssStageLitTorch {
			s.quest.SetStage(p, ssStageKennithNeedsEscape)
		}
		if stage == ssStagePanelOpened {
			s.quest.SetStage(p, ssStageNeedsCrane)
		}
		return s.kennithVariant(stage)
	case npcID == ssBaileyNPCID:
		return s.baileyVariant(stage, p)
	case npcID == ssKentNPCID:
		return s.kentVariant(stage)
	}
	return nil
}

func (s *seaSlug) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	firemaking := p.Skills().CurrentLevel(game.SkillFiremaking)
	full := p.Inventory() != nil && p.Inventory().IsFull()
	switch {
	case strings.Contains(value, "firemaking level is less than 30"):
		return p81Answer(firemaking < 30)
	case strings.Contains(value, "firemaking level is 30 or above"):
		return p81Answer(firemaking >= 30)
	case strings.Contains(value, "no space in their inventory"):
		return p81Answer(full)
	case strings.Contains(value, "one free space in their"):
		// Bailey's hand-out: the player has room for the
		// torch and has not had it yet.
		return p81Answer(!full && s.quest.GetStage(p) == ssStageSpokenToKent)
	case strings.Contains(value, "already has one swamp paste"):
		return p81Answer(p.Inventory() != nil &&
			p.Inventory().GetAmount(ssSwampPasteItemID) >= 1)
	case strings.Contains(value, "does not have swamp tar"):
		return p81Answer(!s.held(p, ssSwampTarItemID))
	case strings.Contains(value, "has swamp tar"):
		return p81Answer(s.held(p, ssSwampTarItemID))
	case strings.Contains(value, "loses their unlit torch"):
		// Only after the torch stage: before it the player
		// never carried one.
		return p81Answer(s.quest.GetStage(p) >= ssStageLitTorch &&
			!s.held(p, ssUnlitTorchItemID))
	case strings.Contains(value, "has an unlit torch"):
		return p81Answer(s.held(p, ssUnlitTorchItemID))
	case strings.Contains(value, "does not have an unlit torch"):
		return p81Answer(!s.held(p, ssUnlitTorchItemID))
	case strings.Contains(value, "no sea slugs or fishermen nearby"):
		return p81Answer(true)
	case strings.Contains(value, "sea slugs or fishermen nearby"):
		return p81Answer(false)
	case strings.Contains(value, "kicks the loose panel near kennith after talking to bailey"):
		return p81Answer(s.quest.GetStage(p) >= ssStageKennithNeedsEscape)
	case strings.Contains(value, "kicks the loose panel near kennith"):
		return p81Answer(s.quest.GetStage(p) < ssStageKennithNeedsEscape)
	case strings.Contains(value, "too far away from the crane"):
		return p81Answer(!s.atCraneControls(p))
	case strings.Contains(value, "one tile from the crane"):
		return p81Answer(s.atCraneControls(p))
	}
	return nil
}

func (s *seaSlug) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ssCarolineNPCID || event.Hook != ssStartHook {
		return
	}
	if s.quest.GetStage(event.Player) < ssStageStarted {
		s.quest.SetStage(event.Player, ssStageStarted)
	}
}

// registerPlayerGroundItem registers a player-owned
// quest item when a dialogue handout cannot fit.
func (s *seaSlug) registerPlayerGroundItem(p *game.Player, itemID int, position game.Location) bool {
	manager := s.api.GetItemOnGroundManager()
	if manager == nil {
		return false
	}
	if manager.GetGroundItem(p.Username, itemID, position) != nil {
		return false
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, position,
		itemID, 1, nil, false, -1, false, nil))
	return true
}

func (s *seaSlug) grantUnlitTorch(p *game.Player) {
	if s.held(p, ssUnlitTorchItemID) || s.held(p, ssLitTorchItemID) {
		return
	}
	p81Give(p, ssUnlitTorchItemID, 1)
}

// dropUnlitTorch: full bag, so the torch goes to the
// floor instead of being lost.
func (s *seaSlug) dropUnlitTorch(p *game.Player) {
	if s.held(p, ssUnlitTorchItemID) || s.held(p, ssLitTorchItemID) {
		return
	}
	s.registerPlayerGroundItem(p, ssUnlitTorchItemID, p.Location())
}

// row hands a crossing to the Ferries plugin's rowing
// trip; without it, the plain move.
func (s *seaSlug) row(p *game.Player, route string, fallback game.Location) bool {
	request := &FerriesTravelEvent{Player: p, Route: route}
	if s.api != nil {
		s.api.EmitCustomEvent("ferries:travel", request)
	}
	if !request.Handled {
		p81Move(p, fallback)
	}
	return request.Handled
}

// travelStep: a transcript travel step — the trip
// replaces the step's own message, which is the box it
// lands with.
func (s *seaSlug) travelStep(event *game.NpcDialogueActionEvent) bool {
	route, ok := ssTravelSteps[event.StepID]
	if !ok {
		return false
	}
	event.Handled = true
	event.End = true
	if route == ssRouteIsland {
		s.advance(event.Player, ssStageSpokenToKennith, ssStageSailedToKent)
	}
	s.row(event.Player, route, ssRouteFallback[route])
	return true
}

func (s *seaSlug) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if s.scenes.marker(event) {
		return
	}
	switch {
	case stepID == ssCompleteActionID:
		if npcID == ssCarolineNPCID && !s.quest.IsComplete(p) {
			if s.quest.GetStage(p) < ssStageSavedKennith {
				return
			}
			s.quest.Complete(p, CompleteOptions{})
		}
	case stepID == ssKentActionID && npcID == ssKentNPCID:
		if s.quest.GetStage(p) >= ssStageSpokenToKent {
			return
		}
		s.quest.SetStage(p, ssStageSpokenToKent)
		// Live closes the conversation here and Kent calls
		// the player back three ticks later.
		event.Handled = true
		event.End = true
		s.scenes.startKent(p, event.NPC, npcID, ssKentFirstVariant)
	case s.travelStep(event):
		// handled above
	case stepID == ssSwampPasteGivenStep && ssHolgartNPCIDs[npcID]:
		s.handSwampPaste(p)
	case stepID == ssBoatRepairActionID && ssHolgartNPCIDs[npcID]:
		// The overhead lines after it belong to the
		// cutscene; the conversation ends here.
		event.Handled = true
		event.End = true
		if s.quest.GetStage(p) == ssStageBoatRepaired {
			s.scenes.boatRepair(p)
		}
	case ssTorchBoxStepIDs[stepID] && event.Kind == "message":
		event.Box = &game.NpcDialogueBox{Items: []int{ssUnlitTorchItemID}}
	case ssUnlitTorchReceiveIDs[stepID]:
		s.grantUnlitTorch(p)
	case stepID == ssUnlitTorchDropID:
		s.dropUnlitTorch(p)
	case stepID == ssLadderSmackActionID:
		event.Handled = true
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(ssLadderSmackDamage, game.HitMaskRed)})
		}
	}
}

// handSwampPaste: "You give Holgart the swamp paste." —
// the paste goes and the boat is mended (1 or 2 -> 3).
func (s *seaSlug) handSwampPaste(p *game.Player) {
	if s.quest.GetStage(p) >= ssStageBoatRepaired || !s.held(p, ssSwampPasteItemID) {
		return
	}
	p81Delete(p, ssSwampPasteItemID, 1)
	s.quest.SetStage(p, ssStageBoatRepaired)
}

// atCraneControls: the crane works from its controls on
// the north side (live: refused from west of it, used
// from the north row, then the player steps to
// 2772,3291). The whole north row counts.
func (s *seaSlug) atCraneControls(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 1 && loc.Y == 3291 && loc.X >= 2770 && loc.X <= 2773
}

func ssIsCraneObjectLocation(loc game.Location) bool {
	return loc.Z == 1 && loc.X >= 2770 && loc.X <= 2773 &&
		loc.Y >= 3287 && loc.Y <= 3290
}

func ssWithinRadius(position, tile game.Location, radius int) bool {
	return max(absInt(position.X-tile.X), absInt(position.Y-tile.Y)) <= radius
}

// handleHolgartTravel is Holgart's Travel option: the
// crossing the current stage's Talk-to offers, without
// words.
func (s *seaSlug) handleHolgartTravel(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < ssStageBoatRepaired {
		return false
	}
	// The Slug Menace takes his boat once he has told the
	// player about it; that quest answers his Travel then.
	boat := &SeaSlugHolgartBoatEvent{Player: p}
	if s.api != nil {
		s.api.EmitCustomEvent("sea-slug:holgart-boat", boat)
	}
	if boat.Lost {
		return false
	}
	position := p.Location()
	switch {
	case ssWithinRadius(position, ssIslandTile, 16):
		s.row(p, ssRouteIslandReturn, ssPlatformTile)
		return true
	case ssWithinRadius(position, ssPlatformTile, 16):
		// The stage 4 Talk-to is the only captured way to
		// the island.
		if stage == ssStageSpokenToKennith {
			s.advance(p, ssStageSpokenToKennith, ssStageSailedToKent)
			s.row(p, ssRouteIsland, ssIslandTile)
			return true
		}
		s.row(p, ssRouteWitchaven, ssShoreTile)
		return true
	case ssWithinRadius(position, ssShoreTile, 16):
		s.row(p, ssRoutePlatform, ssPlatformTile)
		return true
	}
	return false
}

// handleGlassOnSticks: Broken glass on Damp sticks —
// the sticks dry (the glass is kept).
func (s *seaSlug) handleGlassOnSticks(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	p81Delete(p, ssDampSticksItemID, 1)
	p81Give(p, ssDrySticksItemID, 1)
	p.PerformAnimation(ssDryingSeq, ssDryingDelay)
	p.PerformGraphic(ssDryingGraphic, 0, ssDryingDelay)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(ssDryingSound, 1, ssDryingDelay)
	}
	event.Handled = true
	return true
}

// ssTorchLightChance is the OSRS torch-lighting success:
// 198/256 at 30, 256/256 from 43 (wiki chart).
func ssTorchLightChance(firemaking int) float64 {
	if firemaking >= ssTorchMaxLevel {
		return 1
	}
	if firemaking <= ssFiremakingRequirement {
		return ssTorchChanceAt30
	}
	steps := ssTorchMaxLevel - ssFiremakingRequirement
	return (198 + math.Round(float64(firemaking-ssFiremakingRequirement)*58/float64(steps))) / 256
}

// handleRubSticks is Dry sticks' "Rub-together": light
// the unlit torch (30 Firemaking), stage 6 -> 7.
func (s *seaSlug) handleRubSticks(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	firemaking := p.Skills().CurrentLevel(game.SkillFiremaking)
	if firemaking < ssFiremakingRequirement {
		p.SendMessage("You rub together the dry sticks but nothing happens.")
		p.SendMessage("You need a Firemaking level of 30 or above.")
		event.Handled = true
		return true
	}
	roll := s.random
	if roll == nil {
		roll = rand.Float64
	}
	if roll() >= ssTorchLightChance(firemaking) {
		p.SendMessage("You rub together the dry sticks and the sticks smoke momentarily then die out.")
		event.Handled = true
		return true
	}
	p.SendMessage("You rub together the dry sticks and the sticks catch alight.")
	if !s.held(p, ssUnlitTorchItemID) {
		// The transcript's no-torch branch dies out; keep
		// the sticks so the player can still light the
		// torch after Bailey replaces it.
		p.SendMessage("The sticks smoke momentarily then die out.")
		event.Handled = true
		return true
	}
	// The dry sticks stay in the pack: only the torch
	// changes.
	p.SendMessage("You place the smoulding twigs to your torch.")
	p.SendMessage("Your torch lights.")
	p81Delete(p, ssUnlitTorchItemID, 1)
	p81Give(p, ssLitTorchItemID, 1)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(ssTorchLitSound, 1, 0)
	}
	s.advance(p, ssStageSpokenToKent, ssStageLitTorch)
	event.Handled = true
	return true
}

// kickPanel: at stage 8 the timed kick; before, the
// transcript's "nothing interesting".
func (s *seaSlug) kickPanel(p *game.Player) {
	if s.quest.GetStage(p) == ssStageKennithNeedsEscape {
		s.scenes.kickPanel(p)
		return
	}
	if s.quest.GetStage(p) < ssStageKennithNeedsEscape {
		// The same kick as stage 8's; the transcript's
		// lines say the player kicks it.
		p.PerformAnimation(ssPanelKickSeq, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(ssPanelKickSound, 1, 0)
		}
		s.rt.startTranscriptSelect(p, 5062, ssPage,
			"at-the-fishing-platform-subsequent-dialogue-with-kennith", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var out []definition.DialogueStep
				for _, step := range steps {
					if step.ID == "tVEAUZ" {
						out = append(out, step)
					}
				}
				return out
			})
	}
}

func (s *seaSlug) rotateCrane(p *game.Player) {
	if s.quest.GetStage(p) != ssStageNeedsCrane {
		// The transcript's "If the player rotates the crane
		// upstairs" line, before it is needed.
		s.rt.startTranscriptSelect(p, ssBaileyNPCID, ssPage,
			"rescuing-kennith-interacting-with-the-items", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var out []definition.DialogueStep
				for _, step := range steps {
					if step.ID == "na1ZP2" {
						out = append(out, step)
					}
				}
				return out
			})
		return
	}
	if s.atCraneControls(p) {
		s.scenes.crane(p)
	} else {
		s.rt.startTranscript(p, ssBaileyNPCID, ssPage, ssCraneFarVariant, nil)
	}
}

func (s *seaSlug) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == ssLoosePanelObjectID {
		event.Handled = true
		s.kickPanel(p)
		return
	}
	if event.ObjectID == ssCraneObjectID2 && ssIsCraneObjectLocation(event.Location) {
		if s.quest.GetStage(p) >= ssStageComplete {
			return
		}
		event.Handled = true
		s.rotateCrane(p)
	}
}

// climbPlatformLadder: the platform ladder while the
// fishermen are possessed (stages 6-10): with the lit
// torch the climb lands with "The fishermen seem afraid
// of your torch."; without it the transcript's
// unlit-torch lines play and the climb is refused.
func (s *seaSlug) climbPlatformLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled {
		return
	}
	if request.ObjectID != ssPlatformLadderID {
		return
	}
	p := request.Player
	stage := s.quest.GetStage(p)
	if stage < ssStageSpokenToKent || stage >= ssStageSavedKennith {
		return
	}
	if p.Location().X < ssPlatformMinX {
		return
	}
	request.Handled = true
	if !s.held(p, ssLitTorchItemID) {
		s.rt.startTranscript(p, ssBaileyNPCID, ssPage, ssUnlitLadderVariant, nil)
		return
	}
	if s.api != nil {
		var location *game.Location
		if request.Object != nil {
			loc := request.Object.Location()
			location = &loc
		}
		s.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
			Player: p, Object: request.Object, ObjectID: request.ObjectID,
			SourceLocation: location,
			OnArrival:      func() { p.SendMessage(ssTorchLadderMsg) },
		})
	}
}

func registerSeaSlug(rt *runtime, api *plugins.Api) *seaSlug {
	s := &seaSlug{rt: rt, api: api}
	s.scenes = newSSScenes(s, api)
	s.quest = rt.registerQuest(api, QuestDef{
		Key:                "sea_slug",
		Name:               ssPage,
		VarpID:             ssVarp,
		HasVarp:            true,
		StartedValue:       intPtr(ssStageStarted),
		CompletionValue:    intPtr(ssStageComplete),
		QuestPoints:        1,
		CompletionJingleID: intPtr(ssCompletionJingle),
		XPRewards: []XPReward{
			{SkillID: game.SkillFishing, Amount: ssRewardFishingXP, Label: "Fishing"},
		},
		RewardItemID: intPtr(ssOysterPearlsItemID),
		OtherRewards: []string{"Fishing Platform Access", "Some Oyster Pearls"},
		ScrollItemID: intPtr(ssScrollItemID),
		BuildJournal: s.journal,
		OnReward:     ssReward,
	})
	rt.seaSlug = s
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("ladders:climb", s.climbPlatformLadder)
	api.OnObjectInteraction(s.handleObjectInteraction)
	noted := false
	api.OnItemOnItemNamed("Broken glass", "Damp sticks", s.handleGlassOnSticks,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Dry sticks", map[string]plugins.ItemActionHandler{
		"Rub-together": s.handleRubSticks,
	}, nil)
	api.OnNpcInteraction("Holgart", map[string]plugins.NpcInteractionHandler{
		"Travel": s.handleHolgartTravel,
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnPlayerLogout(s.scenes.interrupted)
	return s
}
