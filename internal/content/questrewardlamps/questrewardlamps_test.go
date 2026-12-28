package questrewardlamps

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	open     bool
	messages []string
}

func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(int, int)                 {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) SendGameMessage(text string)       { s.messages = append(s.messages, text) }
func (s *fakeSender) SendTypedGameMessage(chatType int, text, from string) {
	s.messages = append(s.messages, text)
}

func testPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("lampplayer", game.Location{X: 3222, Y: 3218, Z: 0})
	sess := &fakeSender{open: true}
	p.Session = sess
	return p, sess
}

func newState() *state { return &state{pending: map[*game.Player]*lampRequest{}} }

func TestRubAndGrantAnySkill(t *testing.T) {
	s := newState()
	p, _ := testPlayer()
	p.Inventory().Adds(LampShieldOfArrav, 1)
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampShieldOfArrav, Slot: 0}) {
		t.Fatal("rub not claimed")
	}
	request := s.pending[p]
	if request == nil {
		t.Fatal("no pending lamp")
	}
	before := p.Skills().Experience(game.SkillCooking)
	text := s.grant(p, request, game.SkillCooking, "Cooking")
	if text == nil || *text != "<col=0000ff>Your wish has been granted!</col> You have been awarded 500 Cooking experience!" {
		t.Fatalf("grant text = %v", text)
	}
	if got := p.Skills().Experience(game.SkillCooking) - before; got != 500 {
		t.Fatalf("XP gained = %d, want 500", got)
	}
	if p.Inventory().Contains(LampShieldOfArrav) {
		t.Fatal("lamp not consumed")
	}
	// The same request cannot grant twice.
	if text := s.grant(p, request, game.SkillCooking, "Cooking"); text != nil {
		t.Fatalf("second grant = %q, want nil", *text)
	}
}

func TestRubUnknownFallsThroughAndSlotMismatchClaims(t *testing.T) {
	s := newState()
	p, _ := testPlayer()
	p.Inventory().Adds(995, 1)
	if s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: 995, Slot: 0}) {
		t.Fatal("coins claimed as a quest lamp")
	}
	// A known lamp id whose slot no longer holds it still
	// claims the click, but opens nothing.
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampErnestTheChicken, Slot: 0}) {
		t.Fatal("slot-mismatch rub not claimed")
	}
	if s.pending[p] != nil {
		t.Fatal("pending recorded for a slot mismatch")
	}
}

func TestCombatLampRestriction(t *testing.T) {
	s := newState()
	p, _ := testPlayer()
	p.Inventory().Adds(LampBlackKnightsFortress, 1)
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampBlackKnightsFortress, Slot: 0}) {
		t.Fatal("rub not claimed")
	}
	request := s.pending[p]
	if request == nil || len(request.lamp.skills) != len(combatSkills) {
		t.Fatalf("pending = %+v", request)
	}
	// A non-combat skill is refused and the lamp is kept.
	if text := s.grant(p, request, game.SkillCooking, "Cooking"); text != nil {
		t.Fatalf("cooking grant = %q, want nil", *text)
	}
	if !p.Inventory().Contains(LampBlackKnightsFortress) {
		t.Fatal("lamp consumed by a refused grant")
	}
	// Rub again and take Prayer: 1,000 XP, grouped.
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampBlackKnightsFortress, Slot: 0}) {
		t.Fatal("second rub not claimed")
	}
	before := p.Skills().Experience(game.SkillPrayer)
	text := s.grant(p, s.pending[p], game.SkillPrayer, "Prayer")
	if text == nil || !strings.Contains(*text, "1,000 Prayer experience") {
		t.Fatalf("grant text = %v", text)
	}
	if got := p.Skills().Experience(game.SkillPrayer) - before; got != 1000 {
		t.Fatalf("XP gained = %d, want 1000", got)
	}
}

func TestGrantRefusalsKeepLamp(t *testing.T) {
	s := newState()
	p, sess := testPlayer()
	p.Inventory().Adds(LampRomeoAndJuliet, 1)
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampRomeoAndJuliet, Slot: 0}) {
		t.Fatal("rub not claimed")
	}
	request := s.pending[p]
	// The slot changes under the open interface.
	p.Inventory().SetItem(0, game.NewItem(995, 1))
	if text := s.grant(p, request, game.SkillAttack, "Attack"); text != nil {
		t.Fatalf("grant after slot change = %q, want nil", *text)
	}
	// XP locked: refusal message, lamp kept.
	p.Inventory().SetItem(0, game.NewItem(LampRomeoAndJuliet, 1))
	p.SetAttribute(game.XPLockedAttribute, true)
	if !s.rub(&plugins.PluginItemActionEvent{Player: p, ItemID: LampRomeoAndJuliet, Slot: 0}) {
		t.Fatal("rub not claimed")
	}
	if text := s.grant(p, s.pending[p], game.SkillAttack, "Attack"); text != nil {
		t.Fatalf("XP-locked grant = %q, want nil", *text)
	}
	if !p.Inventory().Contains(LampRomeoAndJuliet) {
		t.Fatal("lamp consumed by an XP-locked grant")
	}
	found := false
	for _, message := range sess.messages {
		if message == "You cannot gain experience in that skill right now." {
			found = true
		}
	}
	if !found {
		t.Fatalf("refusal message not sent: %v", sess.messages)
	}
}

func TestGive(t *testing.T) {
	s := newState()
	p, _ := testPlayer()
	request := &GiveRequest{Player: p, Lamp: "BLACK_KNIGHTS_FORTRESS", Count: 2}
	s.give(request)
	if !request.Given {
		t.Fatal("given not reported")
	}
	count := 0
	for _, item := range p.Inventory().GetValidItems() {
		if item.ID() == LampBlackKnightsFortress {
			count += item.Amount()
		}
	}
	if count != 2 {
		t.Fatalf("lamps given = %d, want 2", count)
	}
	// Count floors at 1.
	request = &GiveRequest{Player: p, Lamp: "SHIELD_OF_ARRAV", Count: 0}
	s.give(request)
	if !request.Given || !p.Inventory().Contains(LampShieldOfArrav) {
		t.Fatal("count-0 give did not hand out one lamp")
	}
	// Unknown lamp and nil player are no-ops.
	request = &GiveRequest{Player: p, Lamp: "NOPE", Count: 1}
	s.give(request)
	if request.Given {
		t.Fatal("unknown lamp reported given")
	}
	s.give(&GiveRequest{Lamp: "DEMON_SLAYER", Count: 1})
	s.give(nil)
	s.give("not a request")
}

func TestGiveOverflowToFloor(t *testing.T) {
	s := newState()
	p, _ := testPlayer()
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		p.Inventory().SetItem(slot, game.NewItem(995+slot, 1))
	}
	dropped := 0
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		if item.ID() == LampDemonSlayer && owner == p {
			dropped += item.Amount()
		}
	}
	defer func() { game.Hooks.DropGroundItem = old }()
	request := &GiveRequest{Player: p, Lamp: "DEMON_SLAYER", Count: 1}
	s.give(request)
	if !request.Given || dropped != 1 {
		t.Fatalf("given=%v dropped=%d, want true/1", request.Given, dropped)
	}
}
