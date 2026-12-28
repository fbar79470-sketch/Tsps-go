package castlewars

import (
	"testing"

	"osrs-go-server/internal/game"
)

// botRoleTestState is a playing match with a pinned cycle.
func botRoleTestState(cycle *int64) *state {
	s := newTestState()
	s.phase = phasePlaying
	s.cycleFn = func() int64 { return *cycle }
	return s
}

// botRoleTestPlayer adds a participant at loc with hp/max
// Hitpoints.
func botRoleTestPlayer(s *state, name string, t team,
	loc game.Location, hp, max int) *game.Player {
	p, _ := newTestPlayer(name)
	p.SetLocation(loc)
	p.Skills().SetMaxLevels(game.SkillHitpoints, max, false)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, hp)
	s.inGame[p] = &participant{team: t}
	return p
}

func TestBotNearestEnemyRanges(t *testing.T) {
	var cycle int64
	s := botRoleTestState(&cycle)
	bot := botRoleTestPlayer(s, "CWBotS1", teamSaradomin,
		game.Location{X: 2400, Y: 3100}, 99, 99)
	near := botRoleTestPlayer(s, "near", teamZamorak,
		game.Location{X: 2403, Y: 3100}, 99, 99)
	botRoleTestPlayer(s, "far", teamZamorak,
		game.Location{X: 2409, Y: 3100}, 99, 99)
	botRoleTestPlayer(s, "mate", teamSaradomin,
		game.Location{X: 2401, Y: 3100}, 99, 99)
	botRoleTestPlayer(s, "upstairs", teamZamorak,
		game.Location{X: 2401, Y: 3100, Z: 1}, 99, 99)
	dead := botRoleTestPlayer(s, "dead", teamZamorak,
		game.Location{X: 2401, Y: 3101}, 0, 99)
	_ = dead

	if got := s.botNearestEnemy(bot, teamSaradomin, botAttackerEngageRange, nil); got != near {
		t.Errorf("engage range 4 picked %v, want near", got)
	}
	if got := s.botNearestEnemy(bot, teamSaradomin, 2, nil); got != nil {
		t.Errorf("range 2 picked %v, want nil", got)
	}
	// A carrier further out is preferred over a nearer enemy.
	carrier := botRoleTestPlayer(s, "carrier", teamZamorak,
		game.Location{X: 2406, Y: 3100}, 99, 99)
	s.flagState[teamSaradomin] = flagCarried
	s.flagCarrier[teamSaradomin] = carrier
	carrier.Equipment().Set(game.WeaponSlot, game.NewItem(itemSaradominBanner, 1))
	if got := s.botNearestEnemyCarrier(bot, teamSaradomin, botGuardEngageRange, nil); got != carrier {
		t.Errorf("carrier search picked %v, want carrier", got)
	}
	st := &botState{role: roleGuard, team: teamSaradomin}
	if !s.botAttackEnemies(bot, st, teamSaradomin, botGuardEngageRange, nil, botGuardLeash) {
		t.Fatal("guard attack found nobody")
	}
	if bot.GetCombat().Target() != &carrier.Mobile {
		t.Errorf("guard targeted %v, want the carrier", bot.GetCombat().Target())
	}
}

func TestBotCurrentTargetLeash(t *testing.T) {
	var cycle int64
	s := botRoleTestState(&cycle)
	stand := teams[teamSaradomin].standLocation
	bot := botRoleTestPlayer(s, "CWBotS2", teamSaradomin, stand, 99, 99)
	enemy := botRoleTestPlayer(s, "enemy", teamZamorak,
		game.Location{X: stand.X + 5, Y: stand.Y, Z: stand.Z}, 99, 99)
	bot.GetCombat().Attack(&enemy.Mobile)
	if got := s.botCurrentEnemyTarget(bot, teamSaradomin, &stand, botGuardLeash); got != enemy {
		t.Errorf("inside leash: got %v, want enemy", got)
	}
	// Dragged beyond the leash of the post: drop the fight.
	enemy.SetLocation(game.Location{X: stand.X + botGuardLeash + 1, Y: stand.Y, Z: stand.Z})
	if got := s.botCurrentEnemyTarget(bot, teamSaradomin, &stand, botGuardLeash); got != nil {
		t.Errorf("beyond leash: got %v, want nil", got)
	}
}

func TestBotBandageThresholds(t *testing.T) {
	var cycle int64 = 100
	s := botRoleTestState(&cycle)
	loc := game.Location{X: 2400, Y: 3100}
	bot := botRoleTestPlayer(s, "CWBotS3", teamSaradomin, loc, 99, 99)
	bot.Inventory().Adds(itemBandages, 4)
	// Teammate at exactly 75% is healed; 76% is not.
	mate := botRoleTestPlayer(s, "mate", teamSaradomin,
		game.Location{X: 2401, Y: 3100}, 75, 100)
	if got := s.botBandageChoice(bot, teamSaradomin); got != mate {
		t.Errorf("75%% teammate: got %v, want mate", got)
	}
	mate.Skills().SetCurrentLevels(game.SkillHitpoints, 76)
	if got := s.botBandageChoice(bot, teamSaradomin); got != nil {
		t.Errorf("76%% teammate: got %v, want nil", got)
	}
	// Out of reach (3 tiles, not carrying): no heal.
	mate.Skills().SetCurrentLevels(game.SkillHitpoints, 10)
	mate.SetLocation(game.Location{X: 2403, Y: 3100})
	if got := s.botBandageChoice(bot, teamSaradomin); got != nil {
		t.Errorf("mate at 3 tiles: got %v, want nil", got)
	}
	// The flag bearer is reached from 3 tiles and wins.
	mate.Equipment().Set(game.WeaponSlot, game.NewItem(itemZamorakBanner, 1))
	if got := s.botBandageChoice(bot, teamSaradomin); got != mate {
		t.Errorf("carrier at 3 tiles: got %v, want mate", got)
	}
	mate.Equipment().Set(game.WeaponSlot, game.NewItem(-1, 0))
	// Self only at or below 40%.
	bot.Skills().SetMaxLevels(game.SkillHitpoints, 100, false)
	bot.Skills().SetCurrentLevels(game.SkillHitpoints, 41)
	if got := s.botBandageChoice(bot, teamSaradomin); got != nil {
		t.Errorf("self at 41%%: got %v, want nil", got)
	}
	bot.Skills().SetCurrentLevels(game.SkillHitpoints, 40)
	if got := s.botBandageChoice(bot, teamSaradomin); got != bot {
		t.Errorf("self at 40%%: got %v, want self", got)
	}
	// The action consumes a bandage and throttles.
	st := &botState{role: roleGuard, team: teamSaradomin}
	if !s.botBandageTeammate(bot, st, teamSaradomin) {
		t.Fatal("bandage action refused")
	}
	if got := bot.Inventory().GetAmount(itemBandages); got != 3 {
		t.Errorf("bandages left = %d, want 3", got)
	}
	if s.botBandageTeammate(bot, st, teamSaradomin) {
		t.Error("bandage action not throttled")
	}
}

func TestBotDensestCluster(t *testing.T) {
	var cycle int64
	s := botRoleTestState(&cycle)
	bot := botRoleTestPlayer(s, "CWBotS4", teamSaradomin,
		game.Location{X: 2415, Y: 3087}, 99, 99)
	if _, ok := s.botDensestEnemyCluster(bot, teamSaradomin); ok {
		t.Error("cluster with no enemies")
	}
	// A lone enemy, then a trio within radius 2 of each other,
	// plus an upstairs enemy who does not count.
	botRoleTestPlayer(s, "lone", teamZamorak,
		game.Location{X: 2380, Y: 3120}, 99, 99)
	botRoleTestPlayer(s, "a", teamZamorak,
		game.Location{X: 2400, Y: 3100}, 99, 99)
	botRoleTestPlayer(s, "b", teamZamorak,
		game.Location{X: 2401, Y: 3101}, 99, 99)
	botRoleTestPlayer(s, "c", teamZamorak,
		game.Location{X: 2402, Y: 3100}, 99, 99)
	botRoleTestPlayer(s, "up", teamZamorak,
		game.Location{X: 2400, Y: 3100, Z: 2}, 99, 99)
	got, ok := s.botDensestEnemyCluster(bot, teamSaradomin)
	if !ok || botChebyshev(got, game.Location{X: 2401, Y: 3100}) > 1 {
		t.Errorf("cluster = %v,%v, want the trio around 2401,3100", got, ok)
	}
}

func TestBotSelectorGuardFightsIntruder(t *testing.T) {
	var cycle int64 = 10
	s := botRoleTestState(&cycle)
	stand := teams[teamSaradomin].standLocation
	bot := botRoleTestPlayer(s, "CWBotS5", teamSaradomin, stand, 99, 99)
	intruder := botRoleTestPlayer(s, "intruder", teamZamorak,
		game.Location{X: stand.X - 4, Y: stand.Y, Z: stand.Z}, 99, 99)
	st := &botState{role: roleGuard, team: teamSaradomin}
	processBotRole(s, bot, st)
	if bot.GetCombat().Target() != &intruder.Mobile {
		t.Errorf("guard target = %v, want intruder", bot.GetCombat().Target())
	}
}

func TestBotSelectorAttackerBashesDoor(t *testing.T) {
	var cycle int64 = 10
	s := botRoleTestState(&cycle)
	// Outside the Zamorak large door, no enemies about: the
	// door swing beats the route/hold nodes.
	bot := botRoleTestPlayer(s, "CWBotS6", teamSaradomin,
		game.Location{X: 2371, Y: 3118}, 99, 99)
	st := &botState{role: roleAttacker, team: teamSaradomin, outDone: true}
	processBotRole(s, bot, st)
	m := s.mech()
	m.mu.Lock()
	attack := m.attackers[bot]
	m.mu.Unlock()
	if attack == nil || attack.owner != teamZamorak {
		t.Errorf("door attack = %+v, want Zamorak door", attack)
	}
}

func TestBotSelectorFlagCapturesAtStand(t *testing.T) {
	var cycle int64 = 10
	s := botRoleTestState(&cycle)
	stand := teams[teamZamorak].standLocation
	bot := botRoleTestPlayer(s, "CWBotS7", teamSaradomin, stand, 99, 99)
	st := &botState{role: roleFlag, team: teamSaradomin}
	processBotRole(s, bot, st)
	if got := s.cwCarriedFlagTeam(bot); got != teamZamorak {
		t.Errorf("carried = %d, want Zamorak flag", got)
	}
	if st.flagMode != botFlagHome {
		t.Errorf("flagMode = %q, want home", st.flagMode)
	}
}

func TestBotSelectorScorerBurstThenCooldown(t *testing.T) {
	var cycle int64 = 10
	s := botRoleTestState(&cycle)
	bot := botRoleTestPlayer(s, "CWBotS8", teamSaradomin,
		game.Location{X: 2400, Y: 3100}, 99, 99)
	enemy := botRoleTestPlayer(s, "enemy", teamZamorak,
		game.Location{X: 2405, Y: 3100}, 99, 99)
	st := &botState{role: roleScorer, team: teamSaradomin}
	if !s.botScorerCombat(bot, st, teamSaradomin) {
		t.Fatal("scorer did not engage")
	}
	if bot.GetCombat().Target() != &enemy.Mobile {
		t.Errorf("scorer target = %v, want enemy", bot.GetCombat().Target())
	}
	if st.practiceCombatUntil == 0 || st.nextPracticeCombatAt == 0 {
		t.Error("practice combat timers not armed")
	}
	// Burst over, cooldown running: no re-engage.
	st.practiceCombatUntil = 1
	if s.botScorerCombat(bot, st, teamSaradomin) {
		t.Error("scorer re-engaged during cooldown")
	}
}

func TestBotRecoverOwnFlagFirst(t *testing.T) {
	var cycle int64 = 10
	s := botRoleTestState(&cycle)
	// Own standard dropped inside the own castle next to a
	// guard: recovery beats fighting the intruder beside it.
	loc := game.Location{X: 2429, Y: 3076, Z: 3}
	bot := botRoleTestPlayer(s, "CWBotS9", teamSaradomin, loc, 99, 99)
	botRoleTestPlayer(s, "intruder", teamZamorak,
		game.Location{X: 2428, Y: 3076, Z: 3}, 99, 99)
	s.flagState[teamSaradomin] = flagDropped
	s.flagDropLoc[teamSaradomin] = game.Location{X: 2430, Y: 3076, Z: 3}
	st := &botState{role: roleGuard, team: teamSaradomin}
	processBotRole(s, bot, st)
	if got := s.cwFlagStateOf(teamSaradomin); got != flagSafe {
		t.Errorf("own flag state = %d, want safe (returned)", got)
	}
	if bot.GetCombat().Target() != nil {
		t.Error("guard fought instead of recovering the flag")
	}
}
