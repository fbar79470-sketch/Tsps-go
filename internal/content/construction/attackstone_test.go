package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestAttackStoneCrackDigits(t *testing.T) {
	// No damage yet: all zeros.
	if got := attackStoneCrackDigits([3]int{0, 0, 0}, 100); got != "000" {
		t.Errorf("crackDigits none: got %q, want 000", got)
	}
	// Full damage in one style: 3 cracks.
	if got := attackStoneCrackDigits([3]int{100, 0, 0}, 100); got != "300" {
		t.Errorf("crackDigits full stab: got %q, want 300", got)
	}
	// Half damage: floor(4*50/100) = 2.
	if got := attackStoneCrackDigits([3]int{0, 50, 0}, 100); got != "020" {
		t.Errorf("crackDigits half slash: got %q, want 020", got)
	}
	// A quarter: floor(4*25/100) = 1, capped at 3.
	if got := attackStoneCrackDigits([3]int{25, 25, 25}, 100); got != "111" {
		t.Errorf("crackDigits quarters: got %q, want 111", got)
	}
	// Overkill still caps at 3.
	if got := attackStoneCrackDigits([3]int{500, 0, 0}, 100); got != "300" {
		t.Errorf("crackDigits overkill: got %q, want 300", got)
	}
	// Zero max HP never divides by zero.
	if got := attackStoneCrackDigits([3]int{10, 0, 0}, 0); got != "000" {
		t.Errorf("crackDigits zero max: got %q, want 000", got)
	}
}

func TestAttackStoneWinner(t *testing.T) {
	a := newC2Player("a")
	b := newC2Player("b")
	if got := attackStoneWinner(map[*game.Player]int{}); got != nil {
		t.Errorf("winner empty: got %v, want nil", got)
	}
	if got := attackStoneWinner(map[*game.Player]int{a: 10, b: 20}); got != b {
		t.Errorf("winner: got %v, want b", got)
	}
	// A tie has no winner.
	if got := attackStoneWinner(map[*game.Player]int{a: 10, b: 10}); got != nil {
		t.Errorf("winner tie: got %v, want nil", got)
	}
}

func TestGiveStoneExperienceCarryOver(t *testing.T) {
	p := newC2Player("striker")
	st := &attackStoneState{owed: map[*game.Player]map[int]float64{}}
	// A fractional grant is carried, not paid.
	giveStoneExperience(st, p, []int{game.SkillAttack}, 0.25)
	if got := st.owed[p][game.SkillAttack]; got != 0.25 {
		t.Errorf("owed after 0.25: got %v, want 0.25", got)
	}
	// Another 0.75 completes a whole XP, which is paid and
	// the carry resets.
	giveStoneExperience(st, p, []int{game.SkillAttack}, 0.75)
	if got := st.owed[p][game.SkillAttack]; got != 0 {
		t.Errorf("owed after payout: got %v, want 0", got)
	}
	// A whole grant pays immediately with no carry.
	giveStoneExperience(st, p, []int{game.SkillAttack}, 40)
	if got := st.owed[p][game.SkillAttack]; got != 0 {
		t.Errorf("owed after 40: got %v, want 0", got)
	}
	// A nil state or a zero grant is a no-op, never a panic.
	giveStoneExperience(nil, p, []int{game.SkillAttack}, 10)
	giveStoneExperience(st, p, []int{game.SkillAttack}, 0)
}

func TestResetStone(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "CLAY_ATTACK_STONE"})
	// A live stone finishes only in building mode.
	attackStoneMu.Lock()
	attackStones[h] = &attackStoneState{stone: "CLAY", damage: map[*game.Player]int{}}
	attackStoneMu.Unlock()
	t.Cleanup(func() {
		attackStoneMu.Lock()
		delete(attackStones, h)
		attackStoneMu.Unlock()
	})
	resetStone(h)
	attackStoneMu.Lock()
	_, still := attackStones[h]
	attackStoneMu.Unlock()
	if !still {
		t.Error("resetStone outside building mode: stone finished, want kept")
	}
	h.BuildingMode = true
	resetStone(h)
	attackStoneMu.Lock()
	_, still = attackStones[h]
	attackStoneMu.Unlock()
	if still {
		t.Error("resetStone in building mode: stone survives, want finished")
	}
}
