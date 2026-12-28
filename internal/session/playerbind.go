package session

import "osrs-go-server/internal/game"

// Player binding: the world adapter binds the game.Player a
// session serves at AddPlayer time, so the login bootstrap's
// completion hook (LoginDeps.OnBootstrapComplete, TS's
// player:bootstrap-complete emit) can name the player. The
// field lives on Session under its mu; this file carries the
// accessors because session.go deliberately stays game-free.

// SetPlayer binds the game.Player this session serves.
func (s *Session) SetPlayer(p *game.Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.player = p
}

// Player returns the bound game.Player, or nil when none was
// bound (session-only tests).
func (s *Session) Player() *game.Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.player
}
