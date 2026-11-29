package game

import "testing"

// TestMobileIsPlayerAsPlayer pins the Mobile kind predicate seam
// (Mobile.ts:967 isPlayer, :981 getAsPlayer): a player-bound
// Mobile answers true and yields its Player; an NPC-bound
// Mobile answers false and yields nil; an unbound Mobile and a
// nil Mobile fail closed (false/nil), the unknownCombatant
// answer. Binding happens through the typed GetCombat
// (combat.go), as in the combat pipeline.
func TestMobileIsPlayerAsPlayer(t *testing.T) {
	loc := Location{X: 3200, Y: 3200, Z: 0}

	p := NewPlayer("seeker", loc)
	p.GetCombat() // binds the player identity
	m := &p.Mobile
	if !m.IsPlayer() {
		t.Error("player-bound Mobile IsPlayer() = false, want true")
	}
	if got := m.AsPlayer(); got != p {
		t.Errorf("player-bound Mobile AsPlayer() = %v, want the player", got)
	}

	n := NewNPC(1, loc)
	n.GetCombat() // binds the NPC identity
	nm := &n.Mobile
	if nm.IsPlayer() {
		t.Error("NPC-bound Mobile IsPlayer() = true, want false")
	}
	if got := nm.AsPlayer(); got != nil {
		t.Errorf("NPC-bound Mobile AsPlayer() = %v, want nil", got)
	}

	// A bare Mobile whose owner never bound an identity fails
	// closed, even though a Player value embeds it.
	bare := NewPlayer("unbound", loc)
	bm := &bare.Mobile
	if bm.IsPlayer() {
		t.Error("unbound Mobile IsPlayer() = true, want false")
	}
	if got := bm.AsPlayer(); got != nil {
		t.Errorf("unbound Mobile AsPlayer() = %v, want nil", got)
	}

	var nilMobile *Mobile
	if nilMobile.IsPlayer() {
		t.Error("nil Mobile IsPlayer() = true, want false")
	}
	if got := nilMobile.AsPlayer(); got != nil {
		t.Errorf("nil Mobile AsPlayer() = %v, want nil", got)
	}
}

// TestMobileIsPlayerShadowing pins that the typed receivers keep
// their own answers: Player.IsPlayer/AsPlayer and
// NPC.IsPlayer/AsPlayer shadow the Mobile methods and do not
// depend on identity binding.
func TestMobileIsPlayerShadowing(t *testing.T) {
	loc := Location{X: 3200, Y: 3200, Z: 0}
	p := NewPlayer("shadow", loc)
	if !p.IsPlayer() || p.AsPlayer() != p {
		t.Error("Player.IsPlayer/AsPlayer must answer true/self without binding")
	}
	n := NewNPC(1, loc)
	if n.IsPlayer() || n.AsPlayer() != nil {
		t.Error("NPC.IsPlayer/AsPlayer must answer false/nil without binding")
	}
}

// TestMobileAsNPC pins the Mobile kind predicate seam's NPC side
// (Mobile.ts:992 getAsNpc): an NPC-bound Mobile yields its NPC;
// a player-bound Mobile yields nil; an unbound Mobile and a nil
// Mobile fail closed (nil), the unknownCombatant answer. Binding
// happens through the typed GetCombat (combat.go), as in the
// combat pipeline.
func TestMobileAsNPC(t *testing.T) {
	loc := Location{X: 3200, Y: 3200, Z: 0}

	n := NewNPC(1, loc)
	n.GetCombat() // binds the NPC identity
	nm := &n.Mobile
	if got := nm.AsNPC(); got != n {
		t.Errorf("NPC-bound Mobile AsNPC() = %v, want the NPC", got)
	}

	p := NewPlayer("seeker", loc)
	p.GetCombat() // binds the player identity
	m := &p.Mobile
	if got := m.AsNPC(); got != nil {
		t.Errorf("player-bound Mobile AsNPC() = %v, want nil", got)
	}

	// A bare Mobile whose owner never bound an identity fails
	// closed, even though an NPC value embeds it.
	bare := NewNPC(2, loc)
	bm := &bare.Mobile
	if got := bm.AsNPC(); got != nil {
		t.Errorf("unbound Mobile AsNPC() = %v, want nil", got)
	}

	var nilMobile *Mobile
	if got := nilMobile.AsNPC(); got != nil {
		t.Errorf("nil Mobile AsNPC() = %v, want nil", got)
	}
}

// TestNPCCombatantHitpointsZeroStaysZero is the finisher
// regression: an NPC reduced to 0 HP (a gargoyle kept alive
// by PreventDeath) must read 0, not its definition maximum.
// Hitpoints() used to treat 0 as "unset" and fall back to the
// definition, so every later hit "healed" the NPC and the
// rock hammer always saw it as too strong.
func TestNPCCombatantHitpointsZeroStaysZero(t *testing.T) {
	loc := Location{X: 3200, Y: 3200, Z: 0}
	n := NewNPC(412, loc)
	def := newCombatFakeDef()
	def.hitpoints = 105
	n.SetDefinition(def)
	n.GetCombat() // binds the NPC identity
	c := combatantFor(&n.Mobile)
	// Unset: the definition fallback still applies.
	if got := c.Hitpoints(); got != 105 {
		t.Fatalf("unset Hitpoints() = %d, want 105", got)
	}
	n.SetHitpoints(105)
	if got := c.Hitpoints(); got != 105 {
		t.Fatalf("set Hitpoints() = %d, want 105", got)
	}
	n.SetHitpoints(0)
	if got := c.Hitpoints(); got != 0 {
		t.Fatalf("0-HP Hitpoints() = %d, want 0", got)
	}
}
