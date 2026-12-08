package game

import "testing"

type restoreScript struct {
	id   int
	args []int
}

type restoreScriptSession struct {
	*fakeSession
	scripts []restoreScript
}

func (s *restoreScriptSession) SendClientScript(scriptID int, args ...ClientScriptArg) {
	converted := make([]int, len(args))
	for i, arg := range args {
		converted[i] = arg.num
	}
	s.scripts = append(s.scripts, restoreScript{id: scriptID, args: converted})
}

func newRestorePlayer() (*Player, *restoreScriptSession) {
	p := NewPlayer("alice", Location{X: 3200, Y: 3200, Z: 0})
	session := &restoreScriptSession{fakeSession: newFakeSession()}
	p.Session = session
	lvl := make([]int, SkillCount)
	max := make([]int, SkillCount)
	xp := make([]int, SkillCount)
	for i := range lvl {
		lvl[i], max[i] = 1, 1
	}
	lvl[SkillHitpoints], max[SkillHitpoints], xp[SkillHitpoints] = 10, 10, ExperienceForLevel(10)
	lvl[SkillAttack], max[SkillAttack], xp[SkillAttack] = 5, 10, ExperienceForLevel(10)
	lvl[SkillDefence], max[SkillDefence], xp[SkillDefence] = 9, 10, ExperienceForLevel(10)
	lvl[SkillPrayer], max[SkillPrayer], xp[SkillPrayer] = 1, 10, ExperienceForLevel(10)
	p.Skills().SetSkills(lvl, max, xp)
	return p, session
}

func setPrayerActive(p *Player, prayer int, active bool) {
	prayerStateFor(&p.Mobile).active[prayer] = active
}

func TestProcessStatRestorationCycle(t *testing.T) {
	p, session := newRestorePlayer()
	var timerEvents int
	p.EmitCustomEvent = func(name string, payload any) {
		if name == RestoreTimerSentEventName {
			timerEvents++
		}
	}
	p.ProcessStatRestoration(0)
	if got := p.Skills().CurrentLevel(SkillAttack); got != 5 {
		t.Fatalf("Attack at cycle 0 = %d, want 5 (timer only started)", got)
	}
	if len(session.scripts) != 1 || session.scripts[0].id != restoreUpTimerScript || session.scripts[0].args[2] != 100 {
		t.Fatalf("scripts at cycle 0 = %+v, want restore timer 100", session.scripts)
	}
	p.ProcessStatRestoration(25)
	if len(session.scripts) != 2 || session.scripts[1].args[2] != 75 {
		t.Fatalf("scripts at cycle 25 = %+v, want restore timer 75", session.scripts)
	}
	if timerEvents != 2 {
		t.Fatalf("restore-timer-sent events = %d, want 2", timerEvents)
	}
	p.ProcessStatRestoration(100)
	if got := p.Skills().CurrentLevel(SkillAttack); got != 6 {
		t.Fatalf("Attack at cycle 100 = %d, want 6", got)
	}
	if got := p.Skills().CurrentLevel(SkillDefence); got != 10 {
		t.Fatalf("Defence at cycle 100 = %d, want 10", got)
	}
	if got := p.Skills().CurrentLevel(SkillPrayer); got != 1 {
		t.Fatalf("Prayer at cycle 100 = %d, want 1 (Prayer never naturally restores)", got)
	}
	// Rapid Restore starts its own timer and adds a second
	// point when both timers land together.
	setPrayerActive(p, PrayerRapidRestore, true)
	p.ProcessStatRestoration(100)
	last := session.scripts[len(session.scripts)-1]
	if last.args[0] != 1 || last.args[1] != 100 || last.args[2] != 100 {
		t.Fatalf("rapid restore start script = %+v, want (1,100,100)", last)
	}
	p.ProcessStatRestoration(200)
	if got := p.Skills().CurrentLevel(SkillAttack); got != 8 {
		t.Fatalf("Attack at cycle 200 = %d, want 8 (restore + rapid restore)", got)
	}
	setPrayerActive(p, PrayerRapidRestore, false)
	p.ProcessStatRestoration(201)
	last = session.scripts[len(session.scripts)-1]
	if last.args[0] != 1 || last.args[1] != 0 || last.args[2] != 0 {
		t.Fatalf("rapid restore stop script = %+v, want (1,0,0)", last)
	}
}

func TestProcessStatRestorationGate(t *testing.T) {
	p, _ := newRestorePlayer()
	p.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*NaturalRestoreRequest); ok {
			req.Allowed = false
		}
	}
	p.ProcessStatRestoration(0)
	p.ProcessStatRestoration(100)
	if got := p.Skills().CurrentLevel(SkillAttack); got != 5 {
		t.Fatalf("Attack with restore gated = %d, want 5", got)
	}
}

func TestHitpointsRegenCycle(t *testing.T) {
	p, _ := newRestorePlayer()
	p.Skills().SetCurrentLevel(SkillHitpoints, 5, false)
	p.ProcessStatRestoration(0)
	p.ProcessStatRestoration(50)
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 5 {
		t.Fatalf("HP at cycle 50 = %d, want 5 (slow regen waits 100)", got)
	}
	p.ProcessStatRestoration(100)
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 6 {
		t.Fatalf("HP at cycle 100 = %d, want 6", got)
	}
	// Rapid Heal restarts the countdown and halves it.
	setPrayerActive(p, PrayerRapidHeal, true)
	p.ProcessStatRestoration(101)
	p.ProcessStatRestoration(151)
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 7 {
		t.Fatalf("HP at cycle 151 = %d, want 7 (rapid heal)", got)
	}
	// Overheal decays a point a minute; bots keep boosts.
	p.Skills().SetCurrentLevel(SkillHitpoints, 12, false)
	p.ProcessStatRestoration(251)
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 11 {
		t.Fatalf("HP overheal at cycle 251 = %d, want 11", got)
	}
	p.IsBot = true
	p.Skills().SetCurrentLevel(SkillHitpoints, 12, false)
	p.ProcessStatRestoration(351)
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 12 {
		t.Fatalf("bot HP overheal at cycle 351 = %d, want 12 (bots keep boosts)", got)
	}
}

func TestHitpointsRegenGearQuery(t *testing.T) {
	p, _ := newRestorePlayer()
	p.Skills().SetCurrentLevel(SkillHitpoints, 5, false)
	calls := 0
	p.EmitCustomEvent = func(name string, payload any) {
		req, ok := payload.(*HitpointsRegenRequest)
		if !ok {
			return
		}
		calls++
		if calls == 1 {
			req.Amount = 1
		} else {
			req.Amount = 3
		}
	}
	p.ProcessStatRestoration(0)
	p.ProcessStatRestoration(50)
	if calls != 1 {
		t.Fatalf("regen queries at cycle 50 = %d, want 1", calls)
	}
	// An equipment change clears the cached answer, keeping
	// the countdown.
	p.onEquipmentChanged()
	p.ProcessStatRestoration(100)
	if calls != 2 {
		t.Fatalf("regen queries at cycle 100 = %d, want 2", calls)
	}
	if got := p.Skills().CurrentLevel(SkillHitpoints); got != 8 {
		t.Fatalf("HP = %d, want 8 (second gear answer healed 3)", got)
	}
}

func TestFireImmunityTimer(t *testing.T) {
	p := NewPlayer("alice", Location{X: 3200, Y: 3200, Z: 0})
	combat := p.GetCombat()
	if got := combat.FireImmunitySecondsRemaining(); got != 0 {
		t.Fatalf("fresh fire timer = %d, want 0", got)
	}
	combat.StartFireImmunity(360)
	if got := combat.FireImmunitySecondsRemaining(); got != 360 {
		t.Fatalf("started fire timer = %d, want 360", got)
	}
	if combat.FireImmunityTimer() == nil {
		t.Fatal("FireImmunityTimer returned nil")
	}
	combat.StopFireImmunity()
	if got := combat.FireImmunitySecondsRemaining(); got != 0 {
		t.Fatalf("stopped fire timer = %d, want 0", got)
	}
	combat.RestoreFireImmunityFromSave(45)
	if got := combat.FireImmunitySecondsRemaining(); got != 45 {
		t.Fatalf("restored fire timer = %d, want 45", got)
	}
	combat.RestoreFireImmunityFromSave(0)
	if got := combat.FireImmunitySecondsRemaining(); got != 0 {
		t.Fatalf("zero-restored fire timer = %d, want 0", got)
	}
}
