package thieving

import (
	"math"
	"math/rand/v2"
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Blackjacking (Blackjacking.Thieving.js, 182 lines): Lure and
// Knock-Out on Pollnivneach bandits and Menaphite thugs, the
// unconscious state (2 pickpockets), and the
// thieving:pickpocket-target consumer that makes an
// unconscious target pickpocketable.
//
// Live limits (plan §1.5): Knock-Out and Lure are unreachable
// live in Go until quests exist — ready() requires The Feud
// stage >= 9 via quest:get-stage, and no Go answerer exists,
// so the stage reads 0 and the action is refused with the
// Feud line. Only the refusal is live-verifiable; the
// mechanics are unit-tested.

const (
	// knockoutTicks is the unconscious window (KNOCKOUT_TICKS).
	knockoutTicks = 6
	// strikeTicks is the ticks from a failed swing to the
	// target's strike (STRIKE_TICKS).
	strikeTicks = 1
	// feudBlackjackStage is the Feud stage that teaches
	// blackjacking (FEUD_BLACKJACK_STAGE).
	feudBlackjackStage = 9
	// feudQuestKey is the Feud's quest key (FEUD_QUEST_KEY).
	feudQuestKey = "the_feud"
	// knockoutSound is the swing sound (KNOCKOUT_SOUND).
	knockoutSound = 1842
	// blackjackClickDelayMs is the click-delay gate for
	// Knock-Out and the unconscious pickpocket (1200 ms).
	blackjackClickDelayMs = 1200
	// unconsciousPickpockets is the pickpockets an
	// unconscious target allows (remaining: 2).
	unconsciousPickpockets = 2
	// knockoutXP is the XP of a successful knock-out (10).
	knockoutXP = 10
)

// unconsciousState is one NPC's unconscious state
// (unconscious, Blackjacking.Thieving.js): the remaining
// pickpockets.
type unconsciousState struct {
	remaining int
}

// aggressionToken is the failed-swing token (aggression,
// Blackjacking.Thieving.js:162-169): an empty value whose
// identity guards the strike a tick later.
type aggressionToken struct{}

var blackjackName = regexp.MustCompile(`(?i)blackjack`)

// blackjackTargetFor resolves a supported NPC id to its
// pickpocket target (targetFor, Blackjacking.Thieving.js:28-31):
// Menaphite Thug for the two thug ids, else Bandit.
func (s *shared) blackjackTargetFor(npcID int) *targetRow {
	if s == nil || s.tables == nil {
		return nil
	}
	name := "Bandit"
	if npcID == 3549 || npcID == 3550 {
		name = "Menaphite Thug"
	}
	return s.tables.targetFor(name, npcID)
}

// blackjackReady is the shared gate (ready,
// Blackjacking.Thieving.js:34-56). It returns (ok, claimed):
// ok when the action may proceed, claimed when the click is
// owned even though the action is refused. An unsupported NPC
// is neither (the click falls through to the next handler).
func (s *shared) blackjackReady(event *plugins.NpcInteractionEvent) (bool, bool) {
	if event == nil || event.Player == nil || event.NPC == nil || s == nil || s.tables == nil {
		return false, false
	}
	if !s.tables.SupportedBandits[event.NpcID] {
		return false, false
	}
	player, npc := event.Player, event.NPC
	if questStage(s, player, feudQuestKey) < feudBlackjackStage {
		message(player, "You need to learn how to use a blackjack during The Feud first.")
		return false, true
	}
	weapon := ""
	if player.Equipment() != nil {
		if id := player.Equipment().ItemAt(game.WeaponSlot).ID(); id > 0 {
			weapon = player.ItemName(id)
		}
	}
	if !blackjackName.MatchString(weapon) {
		npc.GetCombat().Reset()
		message(player, "You need to equip a blackjack to do this.")
		return false, true
	}
	level := 65
	if target := s.blackjackTargetFor(event.NpcID); target != nil {
		level = target.Level
	}
	if thievingLevel(player) < level {
		message(player, "You need a Thieving level of at least "+itoa(level)+" to do this.")
		return false, true
	}
	return true, true
}

// knockoutChart is the target's own knock-out chart
// (knockoutChart, Blackjacking.Thieving.js:109-111): bandit
// 80/240, thug 78/240, defaulting to the bandit's.
func (s *shared) knockoutChart(npcID int) [2]int {
	if s != nil && s.tables != nil {
		if target := s.blackjackTargetFor(npcID); target != nil {
			if chart, ok := s.tables.BlackjackCharts[target.Key]; ok {
				return chart
			}
		}
	}
	return [2]int{80, 240}
}

// knockoutChance is the knock-out success chance (the
// skilling chart without bonuses, successChance,
// Blackjacking.Thieving.js:114-116).
func knockoutChance(low, high, level int) float64 {
	value := math.Floor(float64(low*(99-level))/98 + float64(high*(level-1))/98 + 0.5)
	return math.Max(0, math.Min(1, (1+value)/256))
}

// later schedules a one-shot task after ticks (later,
// Blackjacking.Thieving.js:66-71): unkeyed, it stops after
// one execution.
func (s *shared) later(ticks int, run func()) {
	if run == nil {
		return
	}
	s.schedule(game.NewTask(ticks, func(cycle int64) bool {
		run()
		return true
	}))
}

// lure is the Lure action (lure, Blackjacking.Thieving.js:73-79):
// the NPC stops attacking, follows the player, and the follow
// ends after 10 ticks.
func (s *shared) lure(event *plugins.NpcInteractionEvent) bool {
	ok, claimed := s.blackjackReady(event)
	if !ok {
		return claimed
	}
	player, npc := event.Player, event.NPC
	delete(s.aggression, npc)
	npc.GetCombat().Reset()
	npc.SetFollowing(player)
	message(player, "You lure the bandit away.")
	s.later(10, func() {
		if npc.GetFollowing() == &player.Mobile {
			npc.SetFollowing(nil)
		}
	})
	return true
}

// knockOut is the Knock-Out action (knockOut,
// Blackjacking.Thieving.js:118-175).
func (s *shared) knockOut(event *plugins.NpcInteractionEvent) bool {
	ok, claimed := s.blackjackReady(event)
	if !ok {
		return claimed
	}
	player, npc := event.Player, event.NPC
	if !player.ClickDelayElapsed(blackjackClickDelayMs) {
		return true
	}
	if _, unconscious := s.unconscious[npc]; unconscious {
		message(player, "I can't do that. They're unconscious.")
		return true
	}
	if game.InCombat(&player.Mobile) || game.InCombat(&npc.Mobile) {
		message(player, "You can't knock-out the bandit during combat.")
		return true
	}
	// Another supported bandit within 15 tiles with a
	// projectile line to the player sees it.
	for _, other := range s.npcsNear(player.Location(), 15, player.PrivateArea()) {
		if other == nil || other == npc || !s.tables.SupportedBandits[other.ID] {
			continue
		}
		if other.Location().Z != player.Location().Z {
			continue
		}
		if game.WithinApproachDistance(newCombatant(player), other.Location(), 15) {
			message(player, "Perhaps I shouldn't do this here, I think another bandit will see me.")
			return true
		}
	}
	delete(s.aggression, npc)
	npc.SetFollowing(nil)
	player.ResetClickDelay()
	animate(player, s.tables.BluntPoundSeqID, 0)
	sound(player, knockoutSound)
	low, high := s.knockoutChart(event.NpcID)[0], s.knockoutChart(event.NpcID)[1]
	if rand.Float64() >= knockoutChance(low, high, thievingLevel(player)) {
		spam(player, "Your blow only glances off the bandit's head.")
		npc.ForceChat("I'll kill you for that!")
		attempt := &aggressionToken{}
		s.aggression[npc] = attempt
		s.later(strikeTicks, func() {
			if s.aggression[npc] != attempt || !npc.IsRegistered() || !player.IsRegistered() {
				return
			}
			delete(s.aggression, npc)
			npc.GetCombat().Attack(&player.Mobile)
		})
		return true
	}
	state := &unconsciousState{remaining: unconsciousPickpockets}
	s.unconscious[npc] = state
	if s.emit != nil {
		s.emit("thieving:blackjack-knockout", &BlackjackKnockoutEvent{Player: player, NpcID: event.NpcID})
	}
	npc.MovementQueue().Reset(true)
	if npc.GetTimers() != nil {
		npc.GetTimers().Registers(game.TimerKeyStun, knockoutTicks)
		npc.GetTimers().Registers(game.TimerKeyAttackImmunity, knockoutTicks)
	}
	// 10 whole XP (knockoutXP), paid as 100 tenths.
	grantXp(player, knockoutXP*10, 1)
	s.later(1, func() {
		if s.unconscious[npc] != state {
			return
		}
		spam(player, "You smack the bandit over the head and render them unconscious.")
		npc.ForceChat("Zzzzzz")
		npc.PerformAnimation(s.tables.UnconsciousSeqID, 0)
	})
	s.later(knockoutTicks, func() {
		if s.unconscious[npc] != state {
			return
		}
		delete(s.unconscious, npc)
		if !npc.IsRegistered() {
			return
		}
		npc.ForceChat("Arghh my head.")
		npc.PerformAnimation(s.tables.ReadySeqID, 0)
	})
	return true
}

// blackjackPickpocketTarget consumes thieving:pickpocket-target
// (pickpocketTarget, Blackjacking.Thieving.js:177-186): an
// unconscious target is pickpocketable — always succeeding,
// with the unconscious animation, and each attempt consumes
// one of its remaining pickpockets.
func (s *shared) blackjackPickpocketTarget(payload any) {
	req, ok := payload.(*PickpocketTargetRequest)
	if !ok || req == nil || req.Player == nil || req.NPC == nil || s == nil || s.tables == nil {
		return
	}
	if !s.tables.SupportedBandits[req.NpcID] {
		return
	}
	delete(s.aggression, req.NPC)
	if req.NPC.GetCombat().Target() == &req.Player.Mobile {
		req.NPC.GetCombat().Reset()
	}
	state, ok := s.unconscious[req.NPC]
	if !ok || state.remaining <= 0 || !req.Player.ClickDelayElapsed(blackjackClickDelayMs) {
		return
	}
	if req.Player.Inventory().IsFull() && req.Player.Inventory().GetAmount(s.tables.CoinsID) == 0 {
		return
	}
	req.Unconscious = true
	if req.Target != nil {
		target := *req.Target
		target.PickpocketAnimation = unconsciousPickpocketAnimation
		req.Target = &target
	}
	req.OnAttempt = func() { state.remaining-- }
}
