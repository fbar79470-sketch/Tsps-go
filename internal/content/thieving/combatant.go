package thieving

import "osrs-go-server/internal/game"

// combatantAdapter is the minimal game.Combatant for a LOS
// check (game.WithinApproachDistance, combat_range.go:336):
// only Mobile() and Size() are consulted — the rest are zero
// stubs. The Go engine has no exported Combatant accessor
// for a Mobile (combatantFor / npcCombatant / playerCombatant
// are unexported), so the thieving LOS checks (the stall
// guard lookout, the blackjack witness check) adapt through
// this type instead.
type combatantAdapter struct {
	mobile   *game.Mobile
	size     int
	player   *game.Player
	npc      *game.NPC
	isPlayer bool
}

func newCombatant(player *game.Player) *combatantAdapter {
	if player == nil {
		return &combatantAdapter{}
	}
	return &combatantAdapter{mobile: &player.Mobile, size: 1, player: player, isPlayer: true}
}

func newNPCCombatant(npc *game.NPC) *combatantAdapter {
	if npc == nil {
		return &combatantAdapter{}
	}
	return &combatantAdapter{mobile: &npc.Mobile, size: npc.Size(), npc: npc}
}

func (c *combatantAdapter) Mobile() *game.Mobile { return c.mobile }
func (c *combatantAdapter) IsPlayer() bool {
	if c == nil {
		return false
	}
	return c.isPlayer
}
func (c *combatantAdapter) Name() string { return "" }
func (c *combatantAdapter) Size() int {
	if c == nil || c.size <= 0 {
		return 1
	}
	return c.size
}
func (c *combatantAdapter) Hitpoints() int                     { return 0 }
func (c *combatantAdapter) SetHitpoints(hp int)                {}
func (c *combatantAdapter) MaxHitpoints() int                  { return 0 }
func (c *combatantAdapter) Dying() bool                        { return false }
func (c *combatantAdapter) SetDying(dying bool)                {}
func (c *combatantAdapter) CurrentLevel(skill int) int         { return 0 }
func (c *combatantAdapter) AttackBonus(index int) int          { return 0 }
func (c *combatantAdapter) DefenceBonus(index int) int         { return 0 }
func (c *combatantAdapter) OtherBonus(index int) int           { return 0 }
func (c *combatantAdapter) MovementQueue() *game.MovementQueue { return nil }
func (c *combatantAdapter) Skills() *game.SkillManager         { return nil }
func (c *combatantAdapter) Equipment() *game.Equipment         { return nil }
func (c *combatantAdapter) ItemDefinitions() game.ItemDefinitionSource {
	return nil
}
func (c *combatantAdapter) SendMessage(text string)                             {}
func (c *combatantAdapter) SendTypedMessage(chatType int, message, from string) {}
func (c *combatantAdapter) IsPlayerBot() bool                                   { return false }
func (c *combatantAdapter) Username() string                                    { return "" }
func (c *combatantAdapter) Player() *game.Player {
	if c == nil {
		return nil
	}
	return c.player
}
func (c *combatantAdapter) NPC() *game.NPC {
	if c == nil {
		return nil
	}
	return c.npc
}
func (c *combatantAdapter) NPCDef() game.NPCCombatDefinition { return nil }
