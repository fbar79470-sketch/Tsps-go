package combatachievements

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// counts reads saved kill counts by monster name; numeric keys
// are pre-name saves read through legacyMonsterKeys.
func (s *state) counts(p *game.Player) map[string]int {
	out := map[string]int{}
	raw, _ := p.GetAttribute(killsAttribute).(map[string]any)
	if typed, ok := p.GetAttribute(killsAttribute).(map[string]int); ok {
		for name, n := range typed {
			out[name] = n
		}
		return out
	}
	for key, value := range raw {
		name := key
		if n, err := strconv.Atoi(key); err == nil {
			legacy, ok := legacyMonsterKeys[n]
			if !ok {
				continue
			}
			name = legacy
		}
		if anyInt(value) > out[name] {
			out[name] = anyInt(value)
		}
	}
	return out
}

func (s *state) killCount(p *game.Player, m *monster) int {
	return s.counts(p)[m.name]
}

func (s *state) sendKillCount(p *game.Player, m *monster) {
	if len(m.killVarps) != 1 {
		return
	}
	p.SendVarp(m.killVarps[0], s.killCount(p, m))
}

func (s *state) checkTasks(p *game.Player, m *monster, silent bool) {
	count := s.killCount(p, m)
	for _, t := range m.tasks {
		if t.killCount >= 0 && count >= t.killCount {
			s.complete(p, t, silent)
		}
	}
}

func (s *state) setCount(p *game.Player, m *monster, value int) {
	if value < 0 {
		value = 0
	}
	all := s.counts(p)
	all[m.name] = value
	p.SetAttribute(killsAttribute, all)
	s.sendKillCount(p, m)
}

// addKill: one more kill (or amount), raised to the plugin's
// own count when ahead; announce hears it before tasks finish.
func (s *state) addKill(p *game.Player, m *monster, amount, count int, hasCount bool, announce func(int)) {
	if p == nil || m == nil {
		return
	}
	next := s.killCount(p, m) + amount
	if hasCount && count > next {
		next = count
	}
	s.setCount(p, m, next)
	if announce != nil {
		announce(next)
	}
	s.checkTasks(p, m, false)
}

func (s *state) onNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	if event.NPC.Definition() != nil && event.NPC.Definition().Hitpoints() == 1 {
		return
	}
	name := ""
	s.mu.Lock()
	if s.defs != nil {
		if npc := s.defs.GetNpc(event.NpcID); npc != nil {
			name = npc.Name
		}
	}
	s.mu.Unlock()
	m := s.load().byNPCName[lower(name)]
	if m == nil || m.byEvent {
		return
	}
	s.addKill(event.Killer, m, 1, 0, false, nil)
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// restoreKills is Kills.restore: plugin counts catch up, every
// count sent, reached tasks finished silently.
func (s *state) restoreKills(p *game.Player) {
	request := map[string]any{
		"player": p, "counts": map[string]any{}, "exact": map[string]any{},
	}
	s.emit("combat-achievements:kill-count", request)
	counts, _ := request["counts"].(map[string]any)
	exact, _ := request["exact"].(map[string]any)
	all := s.counts(p)
	d := s.load()
	for name, value := range counts {
		m := d.monsterNamed(name)
		count := anyInt(value)
		if m == nil || count < 0 {
			continue
		}
		if count > all[m.name] || exact[name] == true {
			all[m.name] = count
		}
	}
	p.SetAttribute(killsAttribute, all)
	for _, m := range d.monsters {
		if s.killCount(p, m) > 0 {
			s.sendKillCount(p, m)
			s.checkTasks(p, m, true)
		}
	}
}

func (s *state) resetKills(p *game.Player) {
	all := s.counts(p)
	p.SetAttribute(killsAttribute, map[string]int{})
	d := s.load()
	for name := range all {
		if m := d.monsterNamed(name); m != nil {
			s.sendKillCount(p, m)
		}
	}
}
