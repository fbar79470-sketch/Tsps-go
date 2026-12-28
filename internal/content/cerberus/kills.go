package cerberus

// kills.go is Kills.Cerberus.js: her death. Her souls
// and lava go with her, the kill is counted ("Your
// Cerberus kill count is: N.", varp total_cerberus_kills,
// through Combat Achievements — Cerberus is already in
// its counted-by-event set) and a task kill is worth 690
// Slayer experience (Wiki).

import (
	"fmt"

	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// countKill counts the kill through Combat Achievements;
// announce tells the player the count before any task
// finishes. It returns the total, or -1 when nothing
// answered.
func (s *state) countKill(player *game.Player, ownKills int, announce func(int)) int {
	announced := false
	request := map[string]any{
		"player":  player,
		"monster": monsterName,
		"count":   ownKills,
		"announce": func(kills int) {
			announced = true
			announce(kills)
		},
	}
	s.emitEvent("combat-achievements:kill", request)
	if !announced {
		announce(ownKills)
	}
	if total, ok := request["total"].(int); ok {
		return total
	}
	return -1
}

func (s *state) cerberusDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || !s.isCerberus(event.NPC) {
		return
	}
	npc := event.NPC
	if f := s.fightOf(npc); f != nil {
		f.stop()
		if f.arena.fight == f {
			f.arena.fight = nil
		}
		// Her fire wall goes as she despawns.
		s.clearFireWall(f.arena)
	}
	player := event.Killer
	if player == nil || !player.IsRegistered() {
		return
	}
	own := attrInt(player, killsAttribute) + 1
	total := s.countKill(player, own, func(kills int) {
		interfaces.SendBossKillCount(player,
			fmt.Sprintf("Your Cerberus kill count is: <col=ff0000>%d</col>.", kills))
	})
	player.SetAttribute(killsAttribute, max(own, total))
	if total < 0 {
		player.SendVarp(killCountVarp, own)
	}
}

// slayerXP answers "slayer:task-kill": Cerberus' Slayer
// experience is her own, not her hitpoints.
func (s *state) slayerXP(payload any) {
	kill, ok := payload.(*slayer.SlayerTaskKillEvent)
	if !ok || kill == nil {
		return
	}
	if s.isCerberus(kill.NPC) {
		kill.XP = slayerXP
	}
}

// sendKillCount restores the kill-count varp on login.
func (s *state) sendKillCount(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if kills := attrInt(event.Player, killsAttribute); kills > 0 {
		event.Player.SendVarp(killCountVarp, kills)
	}
}
