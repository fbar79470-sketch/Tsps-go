package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/session"
)

// Scorpion Catcher (ScorpionCatcher.Quest.js, 486 lines,
// members). The words come from the "Scorpion Catcher"
// transcript page: Thormac (5232) starting-off-* ->
// finishing-up, Seer (5231) first-scorpion-* ->
// second-and-third-scorpions-*. This plugin supplies the
// variant selector for Thormac and the Seer, the start
// hook, the prose-condition answers, the cage-on-scorpion
// catching and the completion action. The quest scorpions
// (5228-5230) are spawned by the world, and Peksa's quest
// variant is replayed because the index gives him a
// separate standard page with no variant selector.
//
// Stages: 0 unstarted, 1 cage received, 2 first hint
// known, 3 optional second Seer detail, 4 complete. After
// the first hint the three scorpions may be caught in any
// order. Durable completion stage 4 is sent as varp 76
// value 6: cache quest DB row 126 requires >= 6.
//
// Requirements: Alfred Grimhand's Barcrawl is the only
// required-to-start gate (answered through the quest
// runtime by key); 31 Prayer is needed to enter the
// Monastery first floor, shared Doors/Ladders content
// this plugin does not own, and is not treated as a
// substitute. Picking a scorpion up stings for 3
// hitpoints; the post-quest battlestaff service uses
// cache interface 332 "thormac".

const (
	scorpionPage             = "Scorpion Catcher"
	scorpionVarp             = 76
	scorpionWireComplete     = 6
	scorpionStageStarted     = 1
	scorpionStageFirstHint   = 2
	scorpionStageSecondHint  = 3
	scorpionStageComplete    = 4
	scorpionStartHook        = "quest:scorpion-catcher:start"
	scorpionCompleteActionID = "QeBozC"
	scorpionStingDamage      = 3

	thormacNPCID       = 5232
	seerNPCID          = 5231
	peksaNPCID         = 2872
	secretWallObjectID = 2117 // OLD_WALL

	scorpionEmptyCageItemID = 456
	scorpionFullCageItemID  = 463

	thormacEnchantInterface   = 332
	thormacMainModalTargetUID = (161 << 16) | 16
	thormacEnchantTarget      = "Thormac's battlestaff enchanting"
	thormacEnchantPrice       = 40000
	thormacHardEnchantPrice   = 30000
	thormacEliteEnchantPrice  = 20000

	seerFirstOption     = "I need to locate some scorpions."
	seerRetrievedOption = "I've retrieved the scorpion from near the spiders."
)

// scorpionEnchantStaffByButton transcribes
// ENCHANT_STAFF_BY_BUTTON: the interface's "Enchant"
// buttons, one per elemental battlestaff (cache script
// 330), child id -> battlestaff item id.
var scorpionEnchantStaffByButton = map[int]int{
	3:  11998, // smoke
	4:  1397,  // air
	5:  1395,  // water
	6:  1399,  // earth
	7:  1393,  // fire
	8:  3053,  // lava
	9:  6562,  // mud
	10: 11787, // steam
	11: 20730, // mist
	12: 20736, // dust
}

// scorpionMysticByBattlestaff transcribes
// MYSTIC_STAFF_BY_BATTLESTAFF: an elemental battlestaff
// becomes the mystic staff of the same element; the
// ornamented steam and lava battlestaves become the
// ornamented mystic staves.
var scorpionMysticByBattlestaff = map[int]int{
	1397:  1405,  // air
	1395:  1403,  // water
	1399:  1407,  // earth
	1393:  1401,  // fire
	3053:  3054,  // lava
	6562:  6563,  // mud
	11787: 11789, // steam
	11998: 12000, // smoke
	20730: 20733, // mist
	20736: 20739, // dust
	12795: 12796, // steam (ornamented)
	21198: 21200, // lava (ornamented)
}

// scorpionOrnamentedByBattlestaff: the steam and lava
// buttons also show the ornamented staff and take
// whichever is held, the plain one first.
var scorpionOrnamentedByBattlestaff = map[int]int{
	11787: 12795,
	3053:  21198,
}

// scorpionCageMaskByItem: cage item -> which scorpions
// it holds (bit 1 first, 2 second, 4 third).
var scorpionCageMaskByItem = map[int]int{
	456: 0,
	457: 1,
	460: 2,
	462: 4,
	458: 3,
	459: 5,
	461: 6,
	463: 7,
}

var scorpionCageItemByMask = func() map[int]int {
	out := make(map[int]int, len(scorpionCageMaskByItem))
	for itemID, mask := range scorpionCageMaskByItem {
		out[mask] = itemID
	}
	return out
}()

var scorpionBitByNPC = map[int]int{
	5228: 1, // KHARID_SCORPION
	5229: 2, // KHARID_SCORPION_2
	5230: 4, // KHARID_SCORPION_3
}

type scorpionCatcher struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// enchanting is the players with Thormac's
	// enchanting interface open (the TS WeakSet).
	enchanting map[*game.Player]bool
}

func (s *scorpionCatcher) barcrawlComplete(p *game.Player) bool {
	barcrawl := s.rt.questByKey("alfred-grimhands-barcrawl")
	return barcrawl != nil && barcrawl.IsComplete(p)
}

func (s *scorpionCatcher) ownsAnyCage(p *game.Player) bool {
	for itemID := range scorpionCageMaskByItem {
		if p81Has(p, itemID, 1) {
			return true
		}
	}
	return false
}

func (s *scorpionCatcher) ownsFullCage(p *game.Player) bool {
	return p81Has(p, scorpionFullCageItemID, 1)
}

func scorpionJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= scorpionStageComplete {
		return []string{
			"<str>I returned all three Kharid scorpions to Thormac.</str>",
			"<str>He can now enchant battlestaves for me.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Thormac</col>",
			"in the <col=800000>Sorcerer's Tower</col> south-west of Catherby.",
			"",
			"I need to complete Alfred Grimhand's Barcrawl first.",
		}
	}
	lines := []string{"<str>Thormac asked me to recover his three Kharid scorpions.</str>", ""}
	hasFirst := p81Has(p, 457, 1) || p81Has(p, 458, 1) || p81Has(p, 459, 1) ||
		p81Has(p, scorpionFullCageItemID, 1)
	hasSecond := p81Has(p, 460, 1) || p81Has(p, 458, 1) || p81Has(p, 461, 1) ||
		p81Has(p, scorpionFullCageItemID, 1)
	hasThird := p81Has(p, 462, 1) || p81Has(p, 459, 1) || p81Has(p, 461, 1) ||
		p81Has(p, scorpionFullCageItemID, 1)
	if stage == scorpionStageStarted {
		return append(lines, "I should ask a <col=800000>Seer</col> where the scorpions escaped to.")
	}
	if stage >= scorpionStageFirstHint {
		if hasFirst {
			lines = append(lines, "<str>I caught the scorpion in the secret room near spiders and coffins.</str>")
		} else {
			lines = append(lines, "One scorpion is in a <col=800000>secret room</col> near spiders and two coffins.")
		}
	}
	if stage >= scorpionStageSecondHint {
		if hasSecond {
			lines = append(lines, "<str>I caught the scorpion hidden at the Barbarian Outpost.</str>")
		} else {
			lines = append(lines, "One scorpion was taken to the <col=800000>Barbarian Outpost</col>.")
		}
		if hasThird {
			lines = append(lines, "<str>I caught the scorpion upstairs in the Edgeville Monastery.</str>")
		} else {
			lines = append(lines, "One scorpion is upstairs by brown robes in the <col=800000>Monastery</col>.")
		}
	} else {
		if hasSecond {
			lines = append(lines, "<str>I caught the scorpion hidden at the Barbarian Outpost.</str>")
		}
		if hasThird {
			lines = append(lines, "<str>I caught the scorpion upstairs in the Edgeville Monastery.</str>")
		}
	}
	if hasFirst && hasSecond && hasThird {
		lines = append(lines, "", "I should take the full cage back to <col=800000>Thormac</col>.")
	}
	return lines
}

func scorpionReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillStrength, 6625)
	}
}

// sting applies a hit the player takes, like the trap
// damage other quests apply.
func scorpionSting(p *game.Player, amount int) {
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
	}
}

func (s *scorpionCatcher) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := s.quest.GetStage(p)
	if npcID == thormacNPCID {
		// After completion the Thormac page owns the
		// thank-you and battlestaff service.
		if stage >= scorpionStageComplete {
			return nil
		}
		if stage >= scorpionStageStarted && s.ownsFullCage(p) {
			return p81Variant(scorpionPage, "finishing-up")
		}
		if stage == 0 {
			if s.barcrawlComplete(p) {
				return p81Variant(scorpionPage, "starting-off-with-the-requirements")
			}
			return p81Variant(scorpionPage, "starting-off-without-the-requirements")
		}
		return p81Variant(scorpionPage, "starting-off-subsequent-dialogue")
	}
	if npcID == seerNPCID {
		// Leave the standard Seer page alone when this
		// quest is unstarted or finished.
		if stage < scorpionStageStarted || stage >= scorpionStageComplete {
			return nil
		}
		if stage == scorpionStageStarted {
			return p81Variant(scorpionPage, "first-scorpion-help-from-a-seer")
		}
		if stage == scorpionStageFirstHint {
			if p81Has(p, 457, 1) || p81Has(p, 458, 1) || p81Has(p, 459, 1) ||
				s.ownsFullCage(p) {
				return p81Variant(scorpionPage, "second-and-third-scorpions-more-help-from-a-seer")
			}
			return p81Variant(scorpionPage, "first-scorpion-subsequent-dialogue")
		}
		return p81Variant(scorpionPage, "second-and-third-scorpions-more-help-from-a-seer")
	}
	return nil
}

func (s *scorpionCatcher) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if event.NpcID != thormacNPCID && event.NpcID != seerNPCID {
		return nil
	}
	if strings.Contains(strings.ToLower(event.Text), "full inventory") {
		return p81Answer(false)
	}
	return nil
}

func (s *scorpionCatcher) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != thormacNPCID || event.Hook != scorpionStartHook {
		return
	}
	p := event.Player
	if s.quest.GetStage(p) < scorpionStageStarted {
		if !s.ownsAnyCage(p) {
			p81Give(p, scorpionEmptyCageItemID, 1)
		}
		s.quest.SetStage(p, scorpionStageStarted)
	}
}

func (s *scorpionCatcher) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == thormacNPCID && event.Action == "open_interface" &&
		event.Target == thormacEnchantTarget {
		s.openEnchantInterface(event)
		return
	}
	if event.NPCID != thormacNPCID || event.StepID != scorpionCompleteActionID {
		return
	}
	p := event.Player
	if s.quest.IsComplete(p) || !s.ownsFullCage(p) {
		return
	}
	event.Handled = true
	p81Delete(p, scorpionFullCageItemID, 1)
	s.quest.Complete(p, CompleteOptions{})
}

// thormacSender is the session surface the enchanting
// service sends through beyond questSender: the main
// modal mount check (getSubInterfaceAt upstream).
type thormacSender interface {
	SendInterface(id int)
}

type thormacMountChecker interface {
	GetSubInterfaceAt(targetUID int) (*session.SubInterfaceMount, bool)
}

// openEnchantInterface is the post-quest battlestaff
// service: Thormac's standard page opens the cache
// interface "thormac". The screen stays open after the
// conversation ends, until the player closes it.
func (s *scorpionCatcher) openEnchantInterface(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if !s.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	event.End = true
	s.enchanting[p] = true
	// Ending the conversation closes its window on this
	// tick, which would remove an interface opened now.
	// Open Thormac's screen once that close has finished.
	scheduleLater(s.rt, 1, func() {
		if !s.enchanting[p] || !s.quest.IsComplete(p) {
			return
		}
		if checker, ok := p.Session.(thormacMountChecker); ok && checker != nil {
			// A newer main interface takes priority over
			// this deferred optional service.
			if _, mounted := checker.GetSubInterfaceAt(thormacMainModalTargetUID); mounted {
				delete(s.enchanting, p)
				return
			}
		}
		if sender, ok := p.Session.(thormacSender); ok && sender != nil {
			sender.SendInterface(thormacEnchantInterface)
		}
	})
}

func (s *scorpionCatcher) enchantPrice(p *game.Player) int {
	if s.diaryComplete(p, "elite") {
		return thormacEliteEnchantPrice
	}
	if s.diaryComplete(p, "hard") {
		return thormacHardEnchantPrice
	}
	return thormacEnchantPrice
}

func (s *scorpionCatcher) diaryComplete(p *game.Player, tier string) bool {
	request := &diaryCompleteRequest{Player: p, Diary: "kandarin", Tier: tier}
	if s.api != nil {
		s.api.EmitCustomEvent("diary:is-complete", request)
	}
	return request.Complete
}

// handleEnchantClick is "Enchant" on one of the
// interface's battlestaff buttons.
func (s *scorpionCatcher) handleEnchantClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !event.HasGroupID || event.GroupID != thormacEnchantInterface {
		return
	}
	p := event.Player
	if !s.enchanting[p] {
		return
	}
	button, ok := scorpionEnchantStaffByButton[event.ChildID]
	if event.HasItemID {
		if _, isStaff := scorpionMysticByBattlestaff[event.ItemID]; isStaff {
			button, ok = event.ItemID, true
		}
	}
	if !ok {
		return
	}
	event.Handled = true
	staff := button
	if ornamented, has := scorpionOrnamentedByBattlestaff[button]; has &&
		!p81Has(p, button, 1) && p81Has(p, ornamented, 1) {
		staff = ornamented
	}
	if !p81Has(p, staff, 1) {
		p.SendMessage("You do not have that battlestaff.")
		return
	}
	price := s.enchantPrice(p)
	if !p81Has(p, coinsItemID, price) {
		p.SendMessage("You do not have enough coins to pay for that.")
		return
	}
	p81Delete(p, staff, 1)
	p81Delete(p, coinsItemID, price)
	p81Give(p, scorpionMysticByBattlestaff[staff], 1)
	p.SendMessage("Thormac enchants your battlestaff into a mystic staff.")
}

// handleChoice: the Seer's first and second
// conversations publish the hints the catches key on.
func (s *scorpionCatcher) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != seerNPCID {
		return
	}
	stage := s.quest.GetStage(event.Player)
	if event.Option == seerFirstOption && stage == scorpionStageStarted {
		s.quest.SetStage(event.Player, scorpionStageFirstHint)
	} else if event.Option == seerRetrievedOption && stage == scorpionStageFirstHint {
		s.quest.SetStage(event.Player, scorpionStageSecondHint)
	}
}

// handleThormacRecovery: a lost cage can be replaced by
// talking to Thormac again while in progress.
func (s *scorpionCatcher) handleThormacRecovery(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != thormacNPCID {
		return false
	}
	if action := p81NpcOptionOf(event); action != "" && action != "Talk-to" {
		return false
	}
	p := event.Player
	stage := s.quest.GetStage(p)
	if stage < scorpionStageStarted || stage >= scorpionStageComplete {
		return false
	}
	if !s.ownsAnyCage(p) {
		p81Give(p, scorpionEmptyCageItemID, 1)
	}
	return false
}

// handlePeksa: Peksa's quest variant has the scorpion
// information; the index only defaults to his shop page.
func (s *scorpionCatcher) handlePeksa(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != peksaNPCID {
		return false
	}
	if action := p81NpcOptionOf(event); action != "" && action != "Talk-to" {
		return false
	}
	stage := s.quest.GetStage(event.Player)
	if stage < scorpionStageFirstHint || stage >= scorpionStageComplete {
		return false
	}
	s.rt.startTranscript(event.Player, peksaNPCID, scorpionPage,
		"second-and-third-scorpions-brotherly-love", event.NPC)
	return true
}

// handleScorpionInteraction: picking a scorpion up
// stings for 3 hitpoints; the cage is the way to catch
// it.
func (s *scorpionCatcher) handleScorpionInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if _, ok := scorpionBitByNPC[event.NpcID]; !ok {
		return false
	}
	if len(event.Actions) > 0 {
		if p81NpcOptionOf(event) != "Pick-up" {
			return false
		}
	}
	event.Player.SendMessage("The scorpion stings you!")
	scorpionSting(event.Player, scorpionStingDamage)
	return true
}

func (s *scorpionCatcher) onCageOnScorpion(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	scorpionBit, ok := scorpionBitByNPC[event.NpcID]
	if !ok {
		return
	}
	currentMask, ok := scorpionCageMaskByItem[event.ItemID]
	if !ok {
		return
	}
	p := event.Player
	// Once the Seer gives the first location, all three
	// scorpions may be caught in any order.
	if s.quest.GetStage(p) < scorpionStageFirstHint {
		p.SendMessage("You do not know where this scorpion belongs.")
		return
	}
	if currentMask&scorpionBit != 0 {
		p.SendMessage("You've already caught this scorpion.")
		return
	}
	nextItemID, ok := scorpionCageItemByMask[currentMask|scorpionBit]
	if !ok {
		return
	}
	event.Handled = true
	p81Delete(p, event.ItemID, 1)
	p81Give(p, nextItemID, 1)
	p.SendMessage("You catch a scorpion!")
}

// handleSecretWall: the secret room wall by the spiders
// opens once the first hint is known.
func (s *scorpionCatcher) handleSecretWall(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != secretWallObjectID {
		return
	}
	p := event.Player
	if s.quest.GetStage(p) < scorpionStageFirstHint {
		p.SendMessage("It looks like an ordinary wall.")
		event.Handled = true
		return
	}
	here := p.Location()
	wall := event.Location
	// The wall is the south edge of the secret room;
	// cross the side the player is standing on, moving
	// in Y for the usual approach, X when alongside it.
	useY := absInt(here.Y-wall.Y) >= absInt(here.X-wall.X)
	targetX, targetY := wall.X, wall.Y
	if useY {
		if here.Y < wall.Y {
			targetY = wall.Y + 1
		} else {
			targetY = wall.Y - 1
		}
	} else if here.X < wall.X {
		targetX = wall.X + 1
	} else {
		targetX = wall.X - 1
	}
	p81Move(p, game.Location{X: targetX, Y: targetY, Z: wall.Z})
	p.SendMessage("You've found a secret door.")
	event.Handled = true
}

func (s *scorpionCatcher) handleInterfaceClosed(payload any) {
	var player *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		player, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			player, interfaceID = event.Player, event.InterfaceID
		}
	default:
		return
	}
	// Dialogue end also emits a close for the chatbox.
	// Only Thormac's screen ends the enchanting service.
	if interfaceID != thormacEnchantInterface || player == nil {
		return
	}
	delete(s.enchanting, player)
}

func registerScorpionCatcher(rt *runtime, api *plugins.Api) *scorpionCatcher {
	s := &scorpionCatcher{
		rt: rt, api: api, enchanting: map[*game.Player]bool{},
	}
	s.quest = rt.registerQuest(api, QuestDef{
		Key:     "scorpion_catcher",
		Name:    "Scorpion Catcher",
		VarpID:  scorpionVarp,
		HasVarp: true,
		// Durable saves stay on stage 4; the native
		// wire needs varp 76 >= 6.
		VarpValue: func(stage int, p *game.Player) int {
			if stage >= scorpionStageComplete {
				return scorpionWireComplete
			}
			return stage
		},
		StartedValue:    intPtr(scorpionStageStarted),
		CompletionValue: intPtr(scorpionStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillStrength, Amount: 6625, Label: "Strength"},
		},
		OtherRewards: []string{
			"Thormac can enchant elemental battlestaves into mystic staves for 40,000 coins",
		},
		BuildJournal: scorpionJournal,
		OnReward:     scorpionReward,
	})
	api.OnNpcDialogueVariant(s.selectVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", s.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", s.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", s.handleChoice)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			if s.handlePeksa(event) {
				return true
			}
			return s.handleThormacRecovery(event)
		},
		"Pick-up": s.handleScorpionInteraction,
	})
	noted := false
	api.OnItemOnNpc(s.onCageOnScorpion, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(s.handleSecretWall)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnInterfaceActionClick(s.handleEnchantClick)
	api.OnCustomEvent("interface:closed", s.handleInterfaceClosed)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			delete(s.enchanting, event.Player)
		}
	})
	return s
}
