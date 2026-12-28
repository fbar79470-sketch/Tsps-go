package castlewars

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeBotSeams installs spawn/despawn/players fakes and
// returns the spawned and despawned trackers.
func fakeBotSeams(s *state) (spawned, despawned *[]*game.Player) {
	var all, gone []*game.Player
	s.botSpawn = func(username string, loc game.Location) *game.Player {
		p := game.NewPlayer(username, loc)
		p.Session = &fakeSession{}
		all = append(all, p)
		return p
	}
	s.botDespawn = func(p *game.Player) { gone = append(gone, p) }
	s.botPlayers = func() []*game.Player { return all }
	return &all, &gone
}

func botTestState() (*state, *int64) {
	s := newTestState()
	cycle := int64(100)
	s.cycleFn = func() int64 { return cycle }
	return s, &cycle
}

func TestBotSeeding(t *testing.T) {
	s, _ := botTestState()
	spawned, _ := fakeBotSeams(s)
	if got := s.seedBots(teamSaradomin); got != 3 {
		t.Fatalf("seedBots spawned %d, want 3", got)
	}
	want := []struct {
		name string
		role botRole
		team team
	}{
		{"CWBot1", roleAttacker, teamSaradomin},
		{"CWBot2", roleGuard, teamZamorak},
		{"CWBot3", roleFlag, teamZamorak},
	}
	for i, w := range want {
		bot := (*spawned)[i]
		st := s.bots[bot]
		if bot.Username != w.name || st == nil || st.role != w.role || st.team != w.team {
			t.Errorf("bot %d = %s %+v, want %s %s team %d", i, bot.Username, st, w.name, w.role, w.team)
		}
		if !bot.IsBot || bot.GetAttribute(skipPersistenceAttr) != true ||
			bot.GetAttribute(botRoleAttr) != string(w.role) {
			t.Errorf("bot %s attrs: IsBot=%v skip=%v role=%v", bot.Username, bot.IsBot,
				bot.GetAttribute(skipPersistenceAttr), bot.GetAttribute(botRoleAttr))
		}
		if s.waiting[bot] != w.team || bot.Location() != teams[w.team].waitingRoom {
			t.Errorf("bot %s queued %d at %v, want team %d waiting room %v",
				bot.Username, s.waiting[bot], bot.Location(), w.team, teams[w.team].waitingRoom)
		}
		if bot.Equipment().ItemAt(game.CapeSlot).ID() != teams[w.team].cloakID {
			t.Errorf("bot %s cape = %d, want team cloak %d", bot.Username,
				bot.Equipment().ItemAt(game.CapeSlot).ID(), teams[w.team].cloakID)
		}
	}
	// A second seed continues the serial, no name clash.
	if got := s.seedBots(teamZamorak); got != 3 || (*spawned)[3].Username != "CWBot4" {
		t.Errorf("second seed = %d, fourth bot %v", got, (*spawned)[3].Username)
	}
}

func TestBotSpawnFailClosedWithoutSeam(t *testing.T) {
	s, _ := botTestState()
	if got := s.seedBots(teamSaradomin); got != 0 {
		t.Errorf("seed without seam = %d, want 0", got)
	}
	if got := s.populateBots(teamSaradomin, defaultCWSettings()); got != 0 {
		t.Errorf("populate without seam = %d, want 0", got)
	}
	if len(s.waiting) != 0 || len(s.bots) != 0 {
		t.Errorf("state polluted: waiting=%d bots=%d", len(s.waiting), len(s.bots))
	}
}

func TestBotPopulateMixed(t *testing.T) {
	s, _ := botTestState()
	spawned, _ := fakeBotSeams(s)
	settings := cwSettings{teamSize: 3, opponent: "mixed", barricades: 10, botTier: "veteran"}
	if got := s.populateBots(teamSaradomin, settings); got != 5 {
		t.Fatalf("populate = %d, want 5 (human holds own slot 0)", got)
	}
	counts := s.queueCounts()
	if counts[teamSaradomin] != 2 || counts[teamZamorak] != 3 {
		t.Errorf("queue counts = %v, want 2 saradomin bots, 3 zamorak", counts)
	}
	byName := map[string]*game.Player{}
	for _, bot := range *spawned {
		byName[bot.Username] = bot
		if bot.GetAttribute(botTierAttr) != "veteran" {
			t.Errorf("bot %s tier = %v, want veteran", bot.Username, bot.GetAttribute(botTierAttr))
		}
	}
	if _, ok := byName["CWBotS0"]; ok {
		t.Error("CWBotS0 spawned; the human occupies own slot 0")
	}
	for _, name := range []string{"CWBotS1", "CWBotS2", "CWBotZ0", "CWBotZ1", "CWBotZ2"} {
		if byName[name] == nil {
			t.Errorf("missing bot %s", name)
		}
	}
	if st := s.bots[byName["CWBotZ0"]]; st.role != roleAttacker {
		t.Errorf("CWBotZ0 role = %s, want attacker (mix slot 0)", st.role)
	}
	// Repeated populate skips bots already in.
	if got := s.populateBots(teamSaradomin, settings); got != 0 {
		t.Errorf("second populate = %d, want 0 (stable names)", got)
	}
}

func TestBotPopulateOpponentModes(t *testing.T) {
	for _, tc := range []struct {
		opponent string
		own      botRole
		enemy    botRole
	}{
		{"scorer", roleDefender, roleScorer},
		{"defender", roleScorer, roleDefender},
	} {
		s, _ := botTestState()
		spawned, _ := fakeBotSeams(s)
		settings := cwSettings{teamSize: 2, opponent: tc.opponent, barricades: 10, botTier: "maxed"}
		if got := s.populateBots(teamZamorak, settings); got != 3 {
			t.Fatalf("%s populate = %d, want 3", tc.opponent, got)
		}
		for _, bot := range *spawned {
			st := s.bots[bot]
			want := tc.enemy
			if st.team == teamZamorak {
				want = tc.own
			}
			if st.role != want {
				t.Errorf("%s bot %s role = %s, want %s", tc.opponent, bot.Username, st.role, want)
			}
			if bot.GetAttribute(practiceMaxedAttr) != true || bot.GetAttribute(botTierAttr) != "veteran" {
				t.Errorf("%s bot %s maxed/tier = %v/%v, want true/veteran",
					tc.opponent, bot.Username, bot.GetAttribute(practiceMaxedAttr), bot.GetAttribute(botTierAttr))
			}
			if st.practice == nil || st.practice.role != string(want) {
				t.Errorf("%s bot %s practice state = %+v", tc.opponent, bot.Username, st.practice)
			}
		}
	}
	s, _ := botTestState()
	fakeBotSeams(s)
	if got := s.populateBots(teamSaradomin, cwSettings{teamSize: 30, opponent: "none"}); got != 0 {
		t.Errorf("opponent none populate = %d, want 0", got)
	}
	// Full default practice: 29 own + 30 enemy.
	if got := s.populateBots(teamSaradomin, defaultCWSettings()); got != 59 {
		t.Errorf("default populate = %d, want 59", got)
	}
}

func TestBotCountdownFifteenSeconds(t *testing.T) {
	s, _ := botTestState()
	fakeBotSeams(s)
	human, _ := newTestPlayer("human")
	s.waiting[human] = teamSaradomin
	s.seedBots(teamSaradomin)
	s.countdownCheck()
	if s.phase != phaseCountdown || s.ticksLeft != botStartCountdownSeconds*5/3 {
		t.Fatalf("bot countdown phase=%d ticks=%d, want countdown %d",
			s.phase, s.ticksLeft, botStartCountdownSeconds*5/3)
	}
	// Human-only queues keep the long countdown.
	s2, _ := botTestState()
	a, _ := newTestPlayer("a")
	b, _ := newTestPlayer("b")
	s2.waiting[a] = teamSaradomin
	s2.waiting[b] = teamZamorak
	s2.countdownCheck()
	if s2.ticksLeft != startCountdownTicks {
		t.Errorf("human countdown ticks = %d, want %d", s2.ticksLeft, startCountdownTicks)
	}
}

func TestBotLoadouts(t *testing.T) {
	s, cycle := botTestState()
	fakeBotSeams(s)
	*cycle = 1000
	spawn := func(role botRole, name, tier string, maxed bool) *game.Player {
		t.Helper()
		bot := s.spawnBot(teamSaradomin, role, name, tier, maxed)
		if bot == nil {
			t.Fatalf("spawn %s failed", name)
		}
		*cycle += 10 // past the loadout-spread deferral
		return bot
	}

	attacker := spawn(roleAttacker, "CWBotS10", "", false)
	attacker.Inventory().Adds(385, 5) // sharks stripped
	s.ensureBotLoadout(attacker, s.bots[attacker])
	if got := attacker.Equipment().ItemAt(game.WeaponSlot).ID(); got != 4151 {
		t.Errorf("attacker weapon = %d, want abyssal whip 4151", got)
	}
	if got := attacker.Equipment().ItemAt(game.CapeSlot).ID(); got != itemSaradominCloak {
		t.Errorf("attacker cape = %d, want saradomin cloak", got)
	}
	if got := attacker.Skills().MaxLevel(game.SkillAttack); got != 90 {
		t.Errorf("untiered attacker attack = %d, want 90 band", got)
	}
	if got := attacker.Inventory().GetAmount(385); got != 0 {
		t.Errorf("attacker kept %d sharks, want food stripped", got)
	}

	archer := spawn(roleArcher, "CWBotS11", "novice", false)
	s.ensureBotLoadout(archer, s.bots[archer])
	if got := archer.Equipment().ItemAt(game.WeaponSlot).ID(); got != 4734 {
		t.Errorf("archer weapon = %d, want karil's crossbow 4734", got)
	}
	if got := archer.Skills().MaxLevel(game.SkillRanged); got != 60 {
		t.Errorf("novice archer ranged = %d, want 60 band", got)
	}

	flag := spawn(roleFlag, "CWBotS12", "intermediate", false)
	s.ensureBotLoadout(flag, s.bots[flag])
	if got := flag.Equipment().ItemAt(game.WeaponSlot).ID(); got > 0 {
		t.Errorf("flag runner weapon slot = %d, want clear for the banner", got)
	}
	if got := flag.Skills().MaxLevel(game.SkillStrength); got != 75 {
		t.Errorf("intermediate flag strength = %d, want 75 band", got)
	}

	scorer := spawn(roleScorer, "CWBotS13", "veteran", true)
	scorer.Inventory().Adds(385, 3)
	s.ensureBotLoadout(scorer, s.bots[scorer])
	for slot, want := range map[int]int{
		game.HeadSlot: 27235, game.WeaponSlot: 26374, game.BodySlot: 27238,
		game.LegSlot: 27241, game.ShieldSlot: 12821, game.AmuletSlot: 6585,
		game.HandsSlot: 26235, game.FeetSlot: 13237, game.RingSlot: 19710,
		game.CapeSlot: itemSaradominCloak,
	} {
		if got := scorer.Equipment().ItemAt(slot).ID(); got != want {
			t.Errorf("scorer slot %d = %d, want %d", slot, got, want)
		}
	}
	if ammo := scorer.Equipment().ItemAt(game.AmmunitionSlot); ammo.ID() != 9245 || ammo.Amount() != scorerAmmo {
		t.Errorf("scorer ammo = %d x%d, want onyx bolts (e) x%d", ammo.ID(), ammo.Amount(), scorerAmmo)
	}
	if got := scorer.Inventory().GetAmount(itemBandages); got != 8 {
		t.Errorf("scorer bandages = %d, want 8", got)
	}
	if got := scorer.Inventory().GetAmount(385); got != 0 {
		t.Errorf("scorer kept %d sharks, want stripped to arena supplies", got)
	}
	if got := scorer.Skills().MaxLevel(game.SkillThieving); got != 99 {
		t.Errorf("maxed scorer thieving = %d, want 99", got)
	}
	if got := scorer.Skills().MaxLevel(game.SkillRanged); got != 99 {
		t.Errorf("maxed scorer ranged = %d, want 99", got)
	}

	defender := spawn(roleDefender, "CWBotS14", "veteran", true)
	s.ensureBotLoadout(defender, s.bots[defender])
	for slot, want := range map[int]int{
		game.HeadSlot: 21018, game.WeaponSlot: 21006, game.BodySlot: 21021,
		game.LegSlot: 21024, game.ShieldSlot: 27251, game.AmuletSlot: 12002,
		game.HandsSlot: 19544, game.FeetSlot: 13235, game.RingSlot: 28313,
	} {
		if got := defender.Equipment().ItemAt(slot).ID(); got != want {
			t.Errorf("defender slot %d = %d, want %d", slot, got, want)
		}
	}
	if defender.Spellbook() != game.SpellbookAncient {
		t.Errorf("defender spellbook = %v, want ancient", defender.Spellbook())
	}
	for _, rune := range []int{555, 565, 560} {
		if got := defender.Inventory().GetAmount(rune); got != 10000 {
			t.Errorf("defender rune %d = %d, want 10000", rune, got)
		}
	}
	if got := defender.Inventory().GetAmount(itemBarricade); got != 3 {
		t.Errorf("defender barricades = %d, want 3", got)
	}
}

func TestBotCleanupNoHumans(t *testing.T) {
	s, _ := botTestState()
	spawned, despawned := fakeBotSeams(s)
	human, _ := newTestPlayer("human")
	*spawned = append(*spawned, human) // world list seam sees the human
	s.waiting[human] = teamSaradomin
	game.MovePlayerTo(human, teams[teamSaradomin].waitingRoom)
	s.seedBots(teamSaradomin)
	// Human present (world list seam): bots stay.
	if s.releaseBotsIfNoHumans() || len(*despawned) != 0 {
		t.Fatal("bots released while a human is queued")
	}
	// Human leaves the arena bounds: bots despawn.
	delete(s.waiting, human)
	game.MovePlayerTo(human, game.Location{X: 3200, Y: 3200, Z: 0})
	if !s.releaseBotsIfNoHumans() {
		t.Fatal("bots not released with no humans")
	}
	if len(*despawned) != 3 || len(s.bots) != 0 || len(s.waiting) != 0 {
		t.Errorf("despawned=%d bots=%d waiting=%d, want 3/0/0",
			len(*despawned), len(s.bots), len(s.waiting))
	}
}

func TestBotOnlyMatchEndsAndDespawns(t *testing.T) {
	s, cycle := botTestState()
	spawned, despawned := fakeBotSeams(s)
	human, _ := newTestPlayer("human")
	*spawned = append(*spawned, human)
	s.waiting[human] = teamSaradomin
	game.MovePlayerTo(human, teams[teamSaradomin].waitingRoom)
	s.seedBots(teamSaradomin)
	s.countdownCheck()
	s.ticksLeft = 1
	s.tick(*cycle)
	if s.phase != phasePlaying {
		t.Fatalf("match not started, phase=%d", s.phase)
	}
	// Human leaves mid-game; next tick ends the bot-only
	// match and despawns the bots.
	s.leaveGame(human, "")
	game.MovePlayerTo(human, game.Location{X: 3200, Y: 3200, Z: 0})
	*cycle++
	s.tick(*cycle)
	if s.phase != phaseIdle {
		t.Errorf("phase = %d, want idle after bot-only end", s.phase)
	}
	if len(*despawned) != 3 || len(s.inGame) != 0 {
		t.Errorf("despawned=%d inGame=%d, want 3/0", len(*despawned), len(s.inGame))
	}
}

func TestJoinPracticePopulatesBots(t *testing.T) {
	s, _ := botTestState()
	fakeBotSeams(s)
	sup := s.sup()
	sup.mu.Lock()
	sup.settings = cwSettings{teamSize: 2, opponent: "mixed", barricades: 10, botTier: "maxed"}
	sup.mu.Unlock()
	human, _ := newTestPlayer("human")
	s.joinPractice(settingsContext{player: human, requestedTeam: teamSaradomin, portalGod: "saradomin"})
	counts := s.queueCounts()
	if counts[teamSaradomin] != 2 || counts[teamZamorak] != 2 {
		t.Fatalf("practice queue = %v, want 2v2 (human + 1 own bot, 2 enemy bots)", counts)
	}
	if !s.isPractice() {
		t.Error("practice flag not set")
	}
	if len(s.bots) != 3 {
		t.Errorf("bots = %d, want 3", len(s.bots))
	}
}

func TestSeedBotsConfigGate(t *testing.T) {
	s, _ := botTestState()
	spawned, _ := fakeBotSeams(s)
	human, _ := newTestPlayer("human")
	// No api/config: portal join seeds nothing.
	if !s.joinWaitingRoom(human, teamSaradomin) {
		t.Fatal("human join refused")
	}
	if len(*spawned) != 0 {
		t.Fatalf("seeded %d bots with config off", len(*spawned))
	}

	// Config on: the next human join seeds the 3 dev bots.
	s2, _ := botTestState()
	spawned2, _ := fakeBotSeams(s2)
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "CastleWars", Members: true,
		Config: map[string]plugins.ConfigDeclaration{
			seedBotsConfigKey: {Type: "boolean", Default: false, HasDefault: true},
		},
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{
		MembersWorld: true,
		PluginConfig: map[string]any{seedBotsConfigKey: true},
	})
	hub.Load()
	s2.api = api
	if !s2.seedsBotsEnabled() {
		t.Fatal("seedBots config not read as on")
	}
	human2, _ := newTestPlayer("human2")
	if !s2.joinWaitingRoom(human2, teamZamorak) {
		t.Fatal("human2 join refused")
	}
	if len(*spawned2) != 3 {
		t.Fatalf("seeded %d bots with config on, want 3", len(*spawned2))
	}
	counts := s2.queueCounts()
	if counts[teamZamorak] != 2 || counts[teamSaradomin] != 2 {
		t.Errorf("queue = %v, want human+attacker zamorak, guard+flag saradomin", counts)
	}
}

func TestBotNumberAndVariant(t *testing.T) {
	p, _ := newTestPlayer("CWBotZ42")
	if got := botNumber(p); got != 42 {
		t.Errorf("botNumber = %d, want 42", got)
	}
	if got := variantIndex(p, 4); got != 2 {
		t.Errorf("variantIndex(42,4) = %d, want 2", got)
	}
	if got := variantIndex(p, 0); got != 0 {
		t.Errorf("variantIndex(42,0) = %d, want 0", got)
	}
}
