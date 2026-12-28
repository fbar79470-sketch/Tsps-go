package playerbots

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

func TestActivityRegistryAndPick(t *testing.T) {
	if len(Activities()) != 12 {
		t.Fatalf("activities = %d, want 12", len(Activities()))
	}
	if a := PickActivity("woodcutting", 1); a == nil || a.ID != "normal_trees" {
		t.Fatalf("wc1 = %+v", a)
	}
	if a := PickActivity("woodcutting", 35); a == nil || a.ID != "willow_trees" {
		t.Fatalf("wc35 = %+v", a)
	}
	if a := PickActivity("fishing", 99); a == nil || a.ID != "harpoon_fishing" {
		t.Fatalf("fish99 = %+v", a)
	}
	if a := PickActivity("combat_training", 99); a != nil {
		t.Fatalf("combat deferred, got %+v", a)
	}
	if tiers["experts"].SkillMax != 99 || tiers["novices"].CombatMax != 30 {
		t.Fatalf("tiers = %+v", tiers)
	}
}

func TestSitesConfigDefaultsAndOverride(t *testing.T) {
	cfg := ReadSitesConfig(nil)
	if len(cfg.Sites) != 1 || cfg.Sites[0].Enabled {
		t.Fatalf("shipped lumbridge must stay disabled: %+v", cfg.Sites)
	}
	if jobs := scriptedQueue(cfg); len(jobs) != 0 {
		t.Fatalf("disabled site queued %d jobs", len(jobs))
	}
	cfg = ReadSitesConfig(map[string]any{
		"activities": true,
		"lumbridge": map[string]any{
			"enabled": true,
			"bots":    map[string]any{"woodcutting": float64(2), "fishing": float64(1)},
		},
	})
	if !cfg.Activities || !cfg.Sites[0].Enabled || cfg.Sites[0].Bots["woodcutting"] != 2 {
		t.Fatalf("override = %+v", cfg)
	}
	if jobs := scriptedQueue(cfg); len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(jobs))
	}
}

func TestScriptedSpawnAssignAndDispose(t *testing.T) {
	s := &state{
		limiter: &callLimiter{now: time.Now},
		rand:    func() float64 { return 0.1 },
		now:     time.Now,
		getenv:  func(string) string { return "" },
		cfg:     DefaultConfig(), cfgRead: true,
		sites: ReadSitesConfig(map[string]any{
			"lumbridge": map[string]any{"enabled": true,
				"bots": map[string]any{"woodcutting": float64(1)}},
		}),
		sitesRead: true,
	}
	s.jobs = scriptedQueue(s.sites)
	s.spawn = func(username string, loc game.Location) *game.Player {
		return game.NewPlayer(username, loc)
	}
	s.spawnScripted()
	if len(s.bots) != 1 {
		t.Fatalf("bots = %d", len(s.bots))
	}
	b := s.bots[0]
	if b.work == nil || b.work.activity == nil || b.work.activity.Mode != "woodcutting" {
		t.Fatalf("work = %+v", b.work)
	}
	if !b.player.Inventory().Contains(1351) {
		t.Fatal("bronze axe not granted")
	}
	if b.player.Skills().CurrentLevel(game.SkillAgility) != 99 {
		t.Fatal("agility not 99 (SiteSpawner)")
	}
	// Full inventory -> disposition drop clears resources.
	res := b.work.activity.Resources[0]
	for b.player.Inventory().GetFreeSlots() > 0 {
		b.player.Inventory().Adds(res, 1)
	}
	b.work.dispose = "drop"
	b.work.phase = phaseDispose
	s.stepDispose(b)
	if b.player.Inventory().Contains(res) || b.work.phase != phaseSeek {
		t.Fatal("drop disposition did not clear logs / return to seek")
	}
	// Bank disposition deposits at a booth tile.
	b.player.Inventory().Adds(res, 3)
	b.player.SetLocation(nearestBank(b.player.Location()))
	b.work.dispose = "bank"
	b.work.phase = phaseDispose
	s.stepDispose(b)
	if b.player.Inventory().Contains(res) || b.player.Bank(0).GetAmount(res) != 3 {
		t.Fatal("bank disposition did not deposit")
	}
}

func TestClaimsSpread(t *testing.T) {
	s := &state{claims: map[string]*bot{}}
	a, b := &bot{}, &bot{}
	key := claimKeyOf(1276, game.Location{X: 3200, Y: 3200})
	s.claims[key] = a
	if !s.claimedByOther(key, b) || s.claimedByOther(key, a) {
		t.Fatal("claim ownership wrong")
	}
	a.work = &botWork{claimKey: key}
	s.releaseClaim(a)
	if s.claimedByOther(key, b) {
		t.Fatal("claim not released")
	}
}
