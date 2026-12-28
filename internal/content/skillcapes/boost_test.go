package skillcapes

// Tests for Boost, plus the shared fixtures the Teleports
// and Options tests use. Behaviour mirrors upstream
// tests/skillcapes.test.cjs ("Boost raises the skill to
// 100 once until it drops back; Hitpoints waits a minute").

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// capeMsgSender captures messages, varbits and the menu
// interface sends.
type capeMsgSender struct {
	game.SessionPort
	messages []string
	varbits  map[int]int
	subs     [][3]int
	closed   []int
	scripts  []int
}

func (s *capeMsgSender) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *capeMsgSender) SendTypedGameMessage(_ int, message, _ string) {
	s.messages = append(s.messages, message)
}
func (s *capeMsgSender) SendPacket([]byte)                  {}
func (s *capeMsgSender) SendRunEnergy(int, bool, int, int)  {}
func (s *capeMsgSender) SendDestination(int, int)           {}
func (s *capeMsgSender) SendVarp(int, int)                  {}
func (s *capeMsgSender) FlushTick(int64) error              { return nil }
func (s *capeMsgSender) Close(int, string)                  {}
func (s *capeMsgSender) IsOpen() bool                       { return true }
func (s *capeMsgSender) SendChatboxInterface(int, bool)     {}
func (s *capeMsgSender) SendString(string, int)             {}
func (s *capeMsgSender) SendItemOnInterfaces(int, int, int) {}
func (s *capeMsgSender) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = map[int]int{}
	}
	s.varbits[id] = value
}
func (s *capeMsgSender) SendInterfaceRemoval() {}
func (s *capeMsgSender) SendSubInterface(targetUID, groupID, typ int) {
	s.subs = append(s.subs, [3]int{targetUID, groupID, typ})
}
func (s *capeMsgSender) CloseSubInterface(targetUID int) {
	s.closed = append(s.closed, targetUID)
}
func (s *capeMsgSender) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptID)
}
func (s *capeMsgSender) SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptID)
}
func (s *capeMsgSender) SendInterfaceFlagsRange(int, int, int, int) {}

func (s *capeMsgSender) lastMessage() string {
	if len(s.messages) == 0 {
		return ""
	}
	return s.messages[len(s.messages)-1]
}

func (s *capeMsgSender) hasMessage(substr string) bool {
	for _, message := range s.messages {
		if strings.Contains(message, substr) {
			return true
		}
	}
	return false
}

// capeTestPlayer is a bare player at Lumbridge with the
// capturing sender attached.
func capeTestPlayer(username string) (*game.Player, *capeMsgSender) {
	p := game.NewPlayer(username, game.Location{X: 3222, Y: 3218, Z: 0})
	p.SetItemDefinitions(capeFixtureDefs{})
	sender := &capeMsgSender{}
	p.Session = sender
	return p, sender
}

// setCapeSkill sets a skill's base and current level.
func setCapeSkill(p *game.Player, skillKey string, base, current int) {
	skill, ok := skillIndex(skillKey)
	if !ok {
		panic("unknown skill " + skillKey)
	}
	p.Skills().SetMaxLevels(skill, base, false)
	p.Skills().SetCurrentLevel(skill, current, false)
}

func capeSkillCurrent(p *game.Player, skillKey string) int {
	skill, _ := skillIndex(skillKey)
	return p.Skills().CurrentLevel(skill)
}

// capeIDFor is the skill's untrimmed cape id from the
// common table.
func capeIDFor(t *testing.T, skillKey string) int {
	t.Helper()
	c := capeBySkill[skillKey]
	if c == nil {
		t.Fatalf("no cape row for %s", skillKey)
	}
	return c.Cape
}

func resetBoostState() {
	boostMu.Lock()
	boostLast = map[string]map[string]int64{}
	boostWornCape = map[*game.Player]int{}
	boostMu.Unlock()
}

func TestBoostApplyAndRefusal(t *testing.T) {
	resetBoostState()
	s := newState()
	p, _ := capeTestPlayer("booster")
	mining := capeBySkill["MINING"]
	if mining == nil {
		t.Fatal("no MINING cape row")
	}

	// Below 99 base: no boost.
	setCapeSkill(p, "MINING", 98, 98)
	s.boostCape(p, mining)
	if got := capeSkillCurrent(p, "MINING"); got != 98 {
		t.Errorf("below-99 boost: current = %d, want 98", got)
	}

	// 99 base, 99 current: 100. Again above 99: stays.
	setCapeSkill(p, "MINING", 99, 99)
	s.boostCape(p, mining)
	if got := capeSkillCurrent(p, "MINING"); got != 100 {
		t.Fatalf("boost: current = %d, want 100", got)
	}
	s.boostCape(p, mining)
	if got := capeSkillCurrent(p, "MINING"); got != 100 {
		t.Errorf("second boost above 99: current = %d, want 100", got)
	}

	// Drained to 98: boosts by 1, to 99.
	setCapeSkill(p, "MINING", 99, 98)
	s.boostCape(p, mining)
	if got := capeSkillCurrent(p, "MINING"); got != 99 {
		t.Errorf("drained boost: current = %d, want 99", got)
	}
}

func TestBoostOptionWornOnly(t *testing.T) {
	resetBoostState()
	s := newState()
	p, _ := capeTestPlayer("optioner")
	setCapeSkill(p, "MINING", 99, 99)
	capeID := capeIDFor(t, "MINING")

	// Inventory click: not the worn Boost option.
	inv := &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeID, InterfaceID: game.InventoryInterfaceID,
		ClickType: 3, Option: "Boost",
	}
	s.boostOption(inv)
	if inv.Handled || capeSkillCurrent(p, "MINING") != 99 {
		t.Errorf("inventory Boost handled=%v current=%d, want unhandled 99",
			inv.Handled, capeSkillCurrent(p, "MINING"))
	}

	// Equipment tab Boost: handled, 100.
	worn := &plugins.PluginItemActionEvent{
		Player: p, ItemID: capeID, InterfaceID: game.EquipmentInventoryInterfaceID,
		ClickType: 3, Option: "Boost",
	}
	s.boostOption(worn)
	if !worn.Handled || capeSkillCurrent(p, "MINING") != 100 {
		t.Errorf("worn Boost handled=%v current=%d, want handled 100",
			worn.Handled, capeSkillCurrent(p, "MINING"))
	}
}

func TestBoostHitpointsCooldown(t *testing.T) {
	resetBoostState()
	s := newState()
	cycle := int64(1000)
	s.cycleFn = func() int64 { return cycle }
	hp := capeBySkill["HITPOINTS"]
	if hp == nil {
		t.Fatal("no HITPOINTS cape row")
	}
	p, sender := capeTestPlayer("tanky")
	setCapeSkill(p, "HITPOINTS", 99, 99)
	s.boostCape(p, hp)
	if got := capeSkillCurrent(p, "HITPOINTS"); got != 100 {
		t.Fatalf("first HP boost: current = %d, want 100", got)
	}

	// Back to 99 inside the minute: refused with the line.
	setCapeSkill(p, "HITPOINTS", 99, 99)
	s.boostCape(p, hp)
	if got := capeSkillCurrent(p, "HITPOINTS"); got != 99 {
		t.Errorf("cooldown boost: current = %d, want 99", got)
	}
	want := "Your Skillcape of Hitpoints can only provide a hitpoint boost once per minute."
	if sender.lastMessage() != want {
		t.Errorf("cooldown message = %q, want %q", sender.lastMessage(), want)
	}

	// A relog (new Player, same username) does not clear it.
	relogged, relogSender := capeTestPlayer("tanky")
	setCapeSkill(relogged, "HITPOINTS", 99, 99)
	s.boostCape(relogged, hp)
	if relogSender.lastMessage() != want {
		t.Errorf("relog cooldown message = %q, want %q", relogSender.lastMessage(), want)
	}

	// Another player is unaffected.
	other, _ := capeTestPlayer("other")
	setCapeSkill(other, "HITPOINTS", 99, 99)
	s.boostCape(other, hp)
	if got := capeSkillCurrent(other, "HITPOINTS"); got != 100 {
		t.Errorf("other player boost: current = %d, want 100", got)
	}

	// After 100 ticks the boost is available again.
	cycle += boostCooldown
	s.boostCape(p, hp)
	if got := capeSkillCurrent(p, "HITPOINTS"); got != 100 {
		t.Errorf("post-cooldown boost: current = %d, want 100", got)
	}
}

func TestBoostOnWear(t *testing.T) {
	resetBoostState()
	s := newState()
	p, _ := capeTestPlayer("wearer")
	setCapeSkill(p, "MINING", 99, 99)
	setCapeSkill(p, "STRENGTH", 99, 99)
	miningID := capeIDFor(t, "MINING")
	strengthID := capeIDFor(t, "STRENGTH")

	// Login with no cape, then wear the Mining cape.
	s.rememberOnLogin(&plugins.PlayerLoginEvent{Player: p, Username: "wearer"})
	equipCape(p, miningID)
	s.boostOnWear(&game.EquipmentChangedEvent{Player: p})
	if got := capeSkillCurrent(p, "MINING"); got != 100 {
		t.Fatalf("wear boost: Mining = %d, want 100", got)
	}

	// Same cape refresh (trimmed swap resolves to the same
	// cape): no second boost after dropping back to 99.
	setCapeSkill(p, "MINING", 99, 99)
	equipCape(p, capeBySkill["MINING"].Trimmed)
	s.boostOnWear(&game.EquipmentChangedEvent{Player: p})
	if got := capeSkillCurrent(p, "MINING"); got != 99 {
		t.Errorf("trimmed swap boost: Mining = %d, want 99", got)
	}

	// Swapping to a different cape boosts that skill.
	equipCape(p, strengthID)
	s.boostOnWear(&game.EquipmentChangedEvent{Player: p})
	if got := capeSkillCurrent(p, "STRENGTH"); got != 100 {
		t.Errorf("swap boost: Strength = %d, want 100", got)
	}

	// Taking the cape off boosts nothing.
	setCapeSkill(p, "STRENGTH", 99, 99)
	equipCape(p, -1)
	s.boostOnWear(&game.EquipmentChangedEvent{Player: p})
	if got := capeSkillCurrent(p, "STRENGTH"); got != 99 {
		t.Errorf("unequip boost: Strength = %d, want 99", got)
	}
}
