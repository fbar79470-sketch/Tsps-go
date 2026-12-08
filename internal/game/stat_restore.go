package game

// Natural stat restoration: the port of
// Player.processStatRestoration (Player.ts:586-645) and
// sendRestoreTimers (Player.ts:652-664). Lowered stats other
// than Hitpoints and Prayer regain a point every 100 ticks
// (one minute); Rapid Restore adds a point on its own
// 100-tick timer from when it is switched on. Hitpoints
// regenerate a point every 100 ticks, every 50 with Rapid
// Heal (or gear answering the "stats:hitpoints-regen"
// query), and Hitpoints above base decay a point a minute
// (player bots keep their boosts). Switching Rapid Heal on
// or off restarts the Hitpoints countdown. Boost decay is
// the Potions content cycle, not this one.

const (
	statRestoreTicks        = 100
	fastHitpointsRegenTicks = 50
	restoreUpTimerScript    = 4517
	restoreTimerSendTicks   = 25
)

// NaturalRestoreEventName is the custom-event name for the
// natural-restoration gate ("stats:natural-restore",
// Player.ts:610-612): an area (Rogues' Den) may pause
// non-Hitpoints restoration by clearing Allowed.
const NaturalRestoreEventName = "stats:natural-restore"

// NaturalRestoreRequest is the payload of
// "stats:natural-restore": the player and the gate answer,
// which starts true. Handlers receive a pointer so clearing
// Allowed is visible to the emitter.
type NaturalRestoreRequest struct {
	Player  *Player
	Allowed bool
}

// HitpointsRegenEventName is the custom-event name for the
// Hitpoints regen gear query ("stats:hitpoints-regen",
// Player.ts:628-631).
const HitpointsRegenEventName = "stats:hitpoints-regen"

// HitpointsRegenRequest is the payload of
// "stats:hitpoints-regen": the player, whether this regen
// countdown is fast (Rapid Heal, or a Hitpoints cape
// answering true), and how much one regen heals (a regen
// bracelet doubles it). It is asked once per countdown and
// again after an equipment change. Handlers receive a
// pointer so their writes are visible to the emitter.
type HitpointsRegenRequest struct {
	Player *Player
	Fast   bool
	Amount int
}

// RestoreTimerSentEventName is the custom-event name sent
// with each restore-timer script ("stats:restore-timer-sent",
// Player.ts:658): the Potions boost-drain timer rides it.
const RestoreTimerSentEventName = "stats:restore-timer-sent"

// RestoreTimerSentEvent is the payload of
// "stats:restore-timer-sent".
type RestoreTimerSentEvent struct {
	Player *Player
}

// hitpointsRegenState is the cached gear answer for the
// current Hitpoints countdown (Player.hitpointsRegen).
type hitpointsRegenState struct {
	fast   bool
	amount int
}

// ProcessStatRestoration runs one natural-restoration tick
// for cycle (Player.processStatRestoration). The caller
// (Player.Process) gates on Hitpoints > 0, as TS does.
func (p *Player) ProcessStatRestoration(cycle int64) {
	if p == nil || p.skills == nil {
		return
	}
	skills := p.skills
	if p.statRestoreDue < 0 {
		p.statRestoreDue = cycle + statRestoreTicks
	}
	restoreDue := cycle >= p.statRestoreDue
	if restoreDue {
		p.statRestoreDue = cycle + statRestoreTicks
	}

	rapidRestore := PrayerActive(&p.Mobile, PrayerRapidRestore)
	rapidRestoreWasOn := p.rapidRestoreDue >= 0
	if !rapidRestore {
		p.rapidRestoreDue = -1
	} else if p.rapidRestoreDue < 0 {
		p.rapidRestoreDue = cycle + statRestoreTicks
	}
	rapidRestoreDue := rapidRestore && cycle >= p.rapidRestoreDue
	if rapidRestoreDue {
		p.rapidRestoreDue = cycle + statRestoreTicks
	}
	if !p.IsPlayerBot() {
		p.sendRestoreTimers(cycle, rapidRestore && (!rapidRestoreWasOn || rapidRestoreDue), rapidRestoreWasOn && !rapidRestore)
	}

	if restoreDue || rapidRestoreDue {
		request := &NaturalRestoreRequest{Player: p, Allowed: true}
		p.emitCustomEvent(NaturalRestoreEventName, request)
		if request.Allowed {
			points := 0
			if restoreDue {
				points++
			}
			if rapidRestoreDue {
				points++
			}
			for skill := 0; skill < SkillCount; skill++ {
				if skill == SkillHitpoints || skill == SkillPrayer {
					continue
				}
				resting := skills.RestingLevel(skill)
				if skills.CurrentLevel(skill) < resting {
					skills.IncreaseCurrentLevel(skill, points, resting)
				}
			}
		}
	}

	rapidHeal := PrayerActive(&p.Mobile, PrayerRapidHeal)
	if p.hitpointsTimerStart < 0 || rapidHeal != p.rapidHealWasActive {
		p.restartHitpointsTimer(cycle)
	}
	p.rapidHealWasActive = rapidHeal
	elapsed := cycle - p.hitpointsTimerStart
	if elapsed < fastHitpointsRegenTicks {
		return
	}
	current := skills.CurrentLevel(SkillHitpoints)
	max := skills.MaxLevel(SkillHitpoints)
	if current < max {
		if p.hitpointsRegen == nil {
			request := &HitpointsRegenRequest{Player: p, Fast: rapidHeal, Amount: 1}
			p.emitCustomEvent(HitpointsRegenEventName, request)
			p.hitpointsRegen = &hitpointsRegenState{fast: request.Fast, amount: request.Amount}
		}
		if !p.hitpointsRegen.fast && elapsed < statRestoreTicks {
			return
		}
		skills.IncreaseCurrentLevel(SkillHitpoints, p.hitpointsRegen.amount, max)
	} else if elapsed < statRestoreTicks {
		return
	} else if current > max && !p.IsPlayerBot() {
		skills.DecreaseCurrentLevel(SkillHitpoints, 1, max)
	}
	p.restartHitpointsTimer(cycle)
}

// sendRestoreTimers sends the modified-stats overlay timers
// (Player.sendRestoreTimers): the restore countdown every
// 25 ticks of its cycle (with the restore-timer-sent event),
// and Rapid Restore's own timer when it starts, restores,
// and stops. Bots never reach here (the caller skips them).
func (p *Player) sendRestoreTimers(cycle int64, rapidRestoreRestarted, rapidRestoreStopped bool) {
	remaining := p.statRestoreDue - cycle
	if remaining%restoreTimerSendTicks == 0 {
		p.sendClientScript(restoreUpTimerScript, 0, statRestoreTicks, int(remaining))
		p.emitCustomEvent(RestoreTimerSentEventName, &RestoreTimerSentEvent{Player: p})
	}
	if rapidRestoreRestarted {
		p.sendClientScript(restoreUpTimerScript, 1, statRestoreTicks, statRestoreTicks)
	} else if rapidRestoreStopped {
		p.sendClientScript(restoreUpTimerScript, 1, 0, 0)
	}
}

func (p *Player) restartHitpointsTimer(cycle int64) {
	p.hitpointsTimerStart = cycle
	p.hitpointsRegen = nil
}

// emitCustomEvent fires a custom event through the player's
// installed sink, nil-guarded (the skills.go precedent).
func (p *Player) emitCustomEvent(name string, payload any) {
	if p != nil && p.EmitCustomEvent != nil {
		p.EmitCustomEvent(name, payload)
	}
}

// sendClientScript runs a client script with integer args
// through the session's script sender, when the session
// offers one (the dialogue sender surface).
func (p *Player) sendClientScript(scriptID int, args ...int) {
	if p == nil || p.Session == nil {
		return
	}
	sender, ok := p.Session.(interface {
		SendClientScript(scriptID int, args ...ClientScriptArg)
	})
	if !ok {
		return
	}
	converted := make([]ClientScriptArg, len(args))
	for i, arg := range args {
		converted[i] = ClientScriptInt(arg)
	}
	sender.SendClientScript(scriptID, converted...)
}
