package construction

import (
	"testing"
)

func TestHangmanPattern(t *testing.T) {
	found := map[rune]bool{'a': true, 'p': true}
	// "apple": a p p _ _.
	if got := hangmanPattern("apple", found); got != "app__" {
		t.Errorf("hangmanPattern apple: got %q, want app__", got)
	}
	if got := hangmanPattern("apple", map[rune]bool{}); got != "_____" {
		t.Errorf("hangmanPattern none found: got %q, want _____", got)
	}
	if got := hangmanPattern("", found); got != "" {
		t.Errorf("hangmanPattern empty: got %q, want empty", got)
	}
}

func TestHangmanGuess(t *testing.T) {
	// Guessing the last missing letter wins.
	g := &hangmanGame{word: "cat", found: map[rune]bool{'c': true, 'a': true}}
	won, lost, right := hangmanGuess(g, []rune{'t'})
	if !won || lost || !right {
		t.Errorf("hangmanGuess winning: got won=%v lost=%v right=%v, want true/false/true", won, lost, right)
	}
	// A wrong letter counts against the player.
	g2 := &hangmanGame{word: "cat", found: map[rune]bool{}}
	won, lost, right = hangmanGuess(g2, []rune{'z'})
	if won || lost || right {
		t.Errorf("hangmanGuess wrong: got won=%v lost=%v right=%v, want false/false/false", won, lost, right)
	}
	if g2.wrong != 1 {
		t.Errorf("hangmanGuess wrong count: got %d, want 1", g2.wrong)
	}
	// Ten wrong guesses loses the game.
	g3 := &hangmanGame{word: "cat", found: map[rune]bool{}, wrong: 9}
	won, lost, right = hangmanGuess(g3, []rune{'z'})
	if won || !lost || right {
		t.Errorf("hangmanGuess tenth wrong: got won=%v lost=%v right=%v, want false/true/false", won, lost, right)
	}
	// A repeated guess of a found letter is not right.
	g4 := &hangmanGame{word: "cat", found: map[rune]bool{'c': true}}
	won, lost, right = hangmanGuess(g4, []rune{'c'})
	if won || lost || right {
		t.Errorf("hangmanGuess repeat: got won=%v lost=%v right=%v, want false/false/false", won, lost, right)
	}
}

func TestResetHangman(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "HANGMAN"})
	hangmanMu.Lock()
	hangmanGames[h] = &hangmanGame{word: "cat", found: map[rune]bool{}}
	hangmanMu.Unlock()
	t.Cleanup(func() {
		hangmanMu.Lock()
		delete(hangmanGames, h)
		hangmanMu.Unlock()
	})
	resetHangman(h)
	hangmanMu.Lock()
	_, still := hangmanGames[h]
	hangmanMu.Unlock()
	if !still {
		t.Error("resetHangman outside building mode: game ended, want kept")
	}
	h.BuildingMode = true
	resetHangman(h)
	hangmanMu.Lock()
	_, still = hangmanGames[h]
	hangmanMu.Unlock()
	if still {
		t.Error("resetHangman in building mode: game survives, want ended")
	}
}
