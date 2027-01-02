package castlewars

// The lobby scoreboards (Scoreboard.CastleWars.js): View
// shows each team's season wins on the castlewars_score
// interface, View Stats the reader's own record. The game
// unit reports each real player's result and the winning
// team; team wins persist in
// data/saves/castle-wars-scoreboard.json, player records in
// saved attributes. A tie is a game played, neither won
// nor lost.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func (s *state) registerScoreboard(api *plugins.Api) {
	api.PersistAttribute(scoreboardGamesKey, 0)
	api.PersistAttribute(scoreboardWinsKey, 0)
	api.PersistAttribute(scoreboardLossesKey, 0)
	s.registerScoreboard240(api)
	api.OnCustomEvent("castlewars:player-result", s.scoreboardPlayerResult)
	api.OnCustomEvent("castlewars:game-won", s.scoreboardGameWon)
	api.OnObjectInteractionNamed("Scoreboard", map[string]plugins.ObjectInteractionHandler{
		"View":       s.scoreboardView,
		"View Stats": s.scoreboardViewStats,
	})
}

// scoreboardCount reads a record attribute tolerantly.
func scoreboardCount(p *game.Player, key string) int {
	value, ok := attrInt(p.GetAttribute(key))
	if !ok || value < 0 {
		return 0
	}
	return value
}

func bumpScoreboard(p *game.Player, key string) {
	p.SetAttribute(key, scoreboardCount(p, key)+1)
}

// scoreboardPlayerResult records one player's finished game.
func (s *state) scoreboardPlayerResult(payload any) {
	event, ok := payload.(*CastleWarsPlayerResultEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	bumpScoreboard(event.Player, scoreboardGamesKey)
	switch event.Result {
	case "win":
		bumpScoreboard(event.Player, scoreboardWinsKey)
	case "loss":
		bumpScoreboard(event.Player, scoreboardLossesKey)
	}
}

// scoreboardGameWon records a team's win and saves the
// totals.
func (s *state) scoreboardGameWon(payload any) {
	event, ok := payload.(*CastleWarsGameWonEvent)
	if !ok || event == nil {
		return
	}
	var winner team
	switch event.Team {
	case "saradomin":
		winner = teamSaradomin
	case "zamorak":
		winner = teamZamorak
	default:
		return
	}
	sup := s.sup()
	sup.mu.Lock()
	s.loadScoreboardLocked()
	sup.scoreboardWins[winner]++
	sup.mu.Unlock()
	s.saveScoreboard()
}

// loadScoreboardLocked reads the saved totals once; the
// caller holds sup.mu. A missing or corrupt file starts at
// zero.
func (s *state) loadScoreboardLocked() {
	sup := s.sup()
	if sup.scoreboardLoaded {
		return
	}
	sup.scoreboardLoaded = true
	data, err := os.ReadFile(sup.scoreboardFile)
	if err != nil {
		return
	}
	var saved struct {
		Saradomin int `json:"saradomin"`
		Zamorak   int `json:"zamorak"`
	}
	if json.Unmarshal(data, &saved) != nil {
		return
	}
	if saved.Saradomin > 0 {
		sup.scoreboardWins[teamSaradomin] = saved.Saradomin
	}
	if saved.Zamorak > 0 {
		sup.scoreboardWins[teamZamorak] = saved.Zamorak
	}
}

// scoreboardTotals returns the teams' season wins.
func (s *state) scoreboardTotals() [3]int {
	sup := s.sup()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	s.loadScoreboardLocked()
	return sup.scoreboardWins
}

// saveScoreboard writes the totals atomically (tmp +
// rename), warning instead of failing the game end.
func (s *state) saveScoreboard() {
	sup := s.sup()
	totals := s.scoreboardTotals()
	data, err := json.Marshal(map[string]int{
		"saradomin": totals[teamSaradomin],
		"zamorak":   totals[teamZamorak],
	})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(sup.scoreboardFile), 0o755)
	}
	if err == nil {
		tmp := sup.scoreboardFile + ".tmp"
		if err = os.WriteFile(tmp, data, 0o644); err == nil {
			err = os.Rename(tmp, sup.scoreboardFile)
		}
	}
	if err != nil {
		log.Printf("[castle-wars] scoreboard could not be saved: %v", err)
	}
}

// isScoreboard reports whether the clicked object is a
// Castle Wars scoreboard (by cache loc id; the named
// handler already matched the name "Scoreboard", which
// other scoreboards share).
func (s *state) isScoreboard(objectID int) bool {
	defs := s.sup().defs
	if defs == nil {
		return false
	}
	locID, ok, err := defs.GetLocId(scoreboardLocName)
	return err == nil && ok && objectID == locID
}

// scoreboardView opens castlewars_score with both totals
// written over the cache's placeholder lines.
func (s *state) scoreboardView(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil || !s.isScoreboard(e.ObjectID) {
		return false
	}
	defs := s.sup().defs
	interfaceID, ok, err := defs.GetInterfaceId(scoreboardInterfaceName)
	if err != nil || !ok {
		return false
	}
	snd := suppliesSenderOf(e.Player)
	if snd == nil {
		return true
	}
	totals := s.scoreboardTotals()
	snd.SendInterface(interfaceID)
	for _, t := range []team{teamSaradomin, teamZamorak} {
		component := scoreboardInterfaceName + ":castlewars_" + cwTeamKey(t) + "_totalscore"
		if uid, ok, err := defs.GetComponentId(component); err == nil && ok {
			snd.SendString(fmt.Sprintf("%s: %d", teams[t].name, totals[t]), uid)
		}
	}
	return true
}

func scoreboardStatsText(p *game.Player) string {
	return fmt.Sprintf("You've played %d games of Castle Wars.<br>Won: %d Lost: %d",
		scoreboardCount(p, scoreboardGamesKey),
		scoreboardCount(p, scoreboardWinsKey),
		scoreboardCount(p, scoreboardLossesKey))
}

// scoreboardViewStats shows the reader's own record.
func (s *state) scoreboardViewStats(e *plugins.ObjectInteractionEvent) bool {
	if e == nil || e.Player == nil || !s.isScoreboard(e.ObjectID) {
		return false
	}
	if dm := e.Player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewStatementDialogue(0, scoreboardStatsText(e.Player))))
	}
	return true
}
