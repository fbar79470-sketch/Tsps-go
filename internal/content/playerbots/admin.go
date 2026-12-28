package playerbots

// WorldAdmin panel management (Phase 129 addition): bot
// list/status, spawn/despawn/behaviour, AI enable/count,
// provider status and call-cap usage. Called through
// cmd/server seams marshaled onto the tick goroutine.

import (
	"fmt"
	"strings"
	"time"

	"osrs-go-server/internal/game"
)

// limiterUsage reports calls in the last minute.
func (l *callLimiter) usage() (int, map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := l.now().Add(-time.Minute)
	l.all = prune(l.all, cutoff)
	perBot := map[string]int{}
	for name, ts := range l.perBot {
		l.perBot[name] = prune(ts, cutoff)
		if len(l.perBot[name]) > 0 {
			perBot[name] = len(l.perBot[name])
		}
	}
	return len(l.all), perBot
}

// AdminStatus is the panel snapshot (JSON-ready).
func AdminStatus() map[string]any {
	s := shared
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adminStatusLocked()
}

func (s *state) adminStatusLocked() map[string]any {
	cfg := s.config()
	providers := []map[string]any{}
	for _, p := range s.provider {
		providers = append(providers, map[string]any{
			"name": p.Name(), "model": p.Model()})
	}
	used, perBot := s.limiter.usage()
	avg, p95, max, n := s.tickStats()
	bots := []map[string]any{}
	for _, b := range s.bots {
		loc := b.player.Location()
		provider := ""
		if b.provider != nil {
			provider = b.provider.Name() + "/" + b.provider.Model()
		}
		bots = append(bots, map[string]any{
			"name": b.player.Username, "displayName": b.player.GetDisplayName(),
			"kind": s.botKind(b), "place": b.place.Name,
			"x": loc.X, "y": loc.Y, "z": loc.Z,
			"hpPercent": int(hpRatio(b.player) * 100),
			"provider":  provider, "manual": b.manual,
			"callsLastMinute": perBot[b.player.Username],
		})
	}
	return map[string]any{
		"aiEnabled": cfg.Enabled, "aiCount": cfg.Count,
		"parked": s.parked, "providers": providers,
		"caps": map[string]any{
			"perBotPerMinute": cfg.CallsPerBotPerMin,
			"perMinute":       cfg.CallsPerMinute,
			"usedLastMinute":  used,
		},
		"tick": map[string]any{
			"avgMs":   float64(avg) / float64(time.Millisecond),
			"p95Ms":   float64(p95) / float64(time.Millisecond),
			"maxMs":   float64(max) / float64(time.Millisecond),
			"samples": n, "stepBudget": botStepBudget,
		},
		"stress": map[string]any{"want": s.stressWant, "spawned": s.stressSpawned},
		"bots":   bots,
	}
}

// AdminAction applies one panel action and returns the new
// status. Actions: spawn{behaviour}, despawn{name},
// behaviour{name,behaviour}, ai{enabled,count}.
func AdminAction(body map[string]any) (map[string]any, error) {
	s := shared
	s.mu.Lock()
	defer s.mu.Unlock()
	action, _ := body["action"].(string)
	switch action {
	case "spawn":
		behaviour, _ := body["behaviour"].(string)
		if behaviour == "" {
			behaviour = "woodcutting"
		}
		if !contains(botBehaviours, behaviour) {
			return nil, fmt.Errorf("unknown behaviour %q", behaviour)
		}
		anchor := &game.Player{}
		anchor.Username = "panel"
		loc := game.Location{X: 3222, Y: 3218}
		if s.players != nil {
			for _, p := range s.players() {
				if p != nil && !p.IsBot {
					loc = p.Location()
					anchor = p
					break
				}
			}
		}
		if anchor.Username == "panel" {
			anchor.SetLocation(loc)
		}
		s.ensureTask()
		if b := s.spawnCommandBot(anchor, behaviour); b == nil {
			return nil, fmt.Errorf("unable to spawn a bot right now")
		}
	case "despawn":
		name, _ := body["name"].(string)
		b := s.findBot(name)
		if b == nil || b.botme {
			return nil, fmt.Errorf("no bot %q", name)
		}
		s.removeBot(b)
	case "behaviour":
		name, _ := body["name"].(string)
		behaviour, _ := body["behaviour"].(string)
		b := s.findBot(name)
		if b == nil {
			return nil, fmt.Errorf("no bot %q", name)
		}
		if behaviour == "manual" {
			b.manual = true
			b.follow = ""
			break
		}
		if !contains(botBehaviours, behaviour) {
			return nil, fmt.Errorf("unknown behaviour %q", behaviour)
		}
		if s.assignBehaviour(b, nil, behaviour) == "" {
			return nil, fmt.Errorf("failed to switch %s to %s", b.player.Username, behaviour)
		}
	case "ai":
		cfg := s.config()
		if v, ok := body["enabled"].(bool); ok {
			cfg.Enabled = v
		}
		if v, ok := num(body["count"]); ok && v >= 0 && v <= 100 {
			cfg.Count = int(v)
		}
		s.cfg = cfg
		s.cfgRead = true
		if cfg.Enabled {
			if len(s.provider) == 0 {
				timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
				if timeout <= 0 {
					timeout = 45 * time.Second
				}
				s.provider = CreateProviders(cfg.Providers, s.getenv, nil, timeout)
			}
			s.parked = false
			s.ensureTask()
		}
		// Reconcile live AI bots with enabled/count: excess
		// despawn now, shortfall spawns on the brain tick.
		ai := 0
		var keep []*bot
		for _, b := range s.bots {
			if b.entry != nil && (!cfg.Enabled || ai >= cfg.Count) {
				if s.despawn != nil {
					s.despawn(b.player)
				}
				continue
			}
			if b.entry != nil {
				ai++
			}
			keep = append(keep, b)
		}
		s.bots = keep
		s.spawned = ai
	default:
		return nil, fmt.Errorf("unknown action %q", strings.TrimSpace(action))
	}
	return s.adminStatusLocked(), nil
}

func (s *state) removeBot(b *bot) {
	for i, other := range s.bots {
		if other == b {
			s.bots = append(s.bots[:i], s.bots[i+1:]...)
			break
		}
	}
	s.releaseClaim(b)
	s.releaseTrainClaim(b)
	if s.despawn != nil {
		s.despawn(b.player)
	}
}
