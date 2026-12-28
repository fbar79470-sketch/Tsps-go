// The trials' scoreboards (Scoreboard.BarracudaTrials.js):
// View opens the statistics (933) as a main modal with the
// trial's title, the player's best times and this server's
// totals. The totals are kept in data/saves/barracuda-
// trials.json, written to a temp file then renamed.
package sailing

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Scoreboard constants (Scoreboard.BarracudaTrials.js).
const (
	trialScoreboardGroup = 933
	trialScriptRankIcon  = 8620
	trialRankIcon        = 7037
	trialScoreboardFile  = "data/saves/barracuda-trials.json"
)

// trialScoreFields is FIELD: the component ids of the
// values, by what they show (Scoreboard).
var trialScoreFields = map[string]int{
	"title": 7, "completions": 10, "sharks": 12,
	"pbSwordfish": 14, "pbShark": 16, "pbMarlin": 18,
	"swordfishes": 20, "marlins": 22,
	"bestSwordfish": 24, "bestShark": 26, "bestMarlin": 28,
}

// trialScoreboards is SCOREBOARDS: the scoreboard objects
// by trial (Scoreboard).
var trialScoreboards = map[int]string{
	58926: "tempor_tantrum",
	58927: "jubbly_jive",
	58928: "gwenith_glide",
}

// trialScoreRecord is one trial's server totals
// (Scoreboard trialRecord).
type trialScoreRecord struct {
	Completions int    `json:"completions"`
	Ranks       [3]int `json:"ranks"`
	Best        [3]int `json:"best"`
}

// trialScoreRecords is the saved totals, loaded once
// (Scoreboard records).
func (s *shared) trialScoreRecords() map[string]*trialScoreRecord {
	if s.trialState.scoreSaved != nil {
		return s.trialState.scoreSaved
	}
	s.trialState.scoreSaved = map[string]*trialScoreRecord{}
	data, err := os.ReadFile(s.trialState.scoreFile)
	if err != nil {
		return s.trialState.scoreSaved
	}
	var saved map[string]*trialScoreRecord
	if json.Unmarshal(data, &saved) == nil && saved != nil {
		s.trialState.scoreSaved = saved
	}
	return s.trialState.scoreSaved
}

// trialScoreSave writes the totals to a temp file, then
// renames it over the records file (Scoreboard save).
func (s *shared) trialScoreSave() {
	data, err := json.Marshal(s.trialScoreRecords())
	if err != nil {
		log.Printf("[barracuda-trials] could not save the scoreboard: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.trialState.scoreFile), 0o755); err != nil {
		log.Printf("[barracuda-trials] could not save the scoreboard: %v", err)
		return
	}
	tmp := s.trialState.scoreFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		log.Printf("[barracuda-trials] could not save the scoreboard: %v", err)
		return
	}
	if err := os.Rename(tmp, s.trialState.scoreFile); err != nil {
		log.Printf("[barracuda-trials] could not save the scoreboard: %v", err)
	}
}

// trialScoreRecordOf is Scoreboard trialRecord.
func (s *shared) trialScoreRecordOf(trial *TrialRow) *trialScoreRecord {
	all := s.trialScoreRecords()
	entry := all[trial.Key]
	if entry == nil {
		entry = &trialScoreRecord{}
		all[trial.Key] = entry
	}
	return entry
}

// trialScoreboardRecord is a completion: counted, and its
// time if it reached its rank and beat the server's best
// (Scoreboard record).
func (s *shared) trialScoreboardRecord(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	trial, _ := m["trial"].(*TrialRow)
	if trial == nil {
		return
	}
	rank := trialNum(m["rank"])
	ticks := trialNum(m["ticks"])
	achieved := trialBool(m["achieved"])
	entry := s.trialScoreRecordOf(trial)
	if achieved && rank >= 1 && rank <= 3 {
		// Live's total is exactly the three ranks' counts
		// added up (the Jubbly Jive's board).
		entry.Completions++
		entry.Ranks[rank-1]++
		if entry.Best[rank-1] == 0 || ticks < entry.Best[rank-1] {
			entry.Best[rank-1] = ticks
		}
	}
	s.trialScoreSave()
}

// trialScoreTime is Scoreboard time.
func trialScoreTime(ticks int) string {
	if ticks > 0 {
		return trialFormatTicks(ticks)
	}
	return "-"
}

// trialScoreboardShow opens the statistics (Scoreboard
// show).
func (s *shared) trialScoreboardShow(p *game.Player, trial *TrialRow) {
	entry := s.trialScoreRecordOf(trial)
	pbs := s.trialProgressOf(p, trial).pbs
	sendClientScript(p, trialScriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(trialScoreboardGroup)
	sendSubInterface(p, trialMainModal, trialScoreboardGroup, 0)
	set := func(field, text string) {
		sendString(p, text, (trialScoreboardGroup<<16)|trialScoreFields[field])
	}
	set("title", "The "+trial.Name+" Statistics")
	set("completions", trialGroupCount(entry.Completions))
	set("swordfishes", trialGroupCount(entry.Ranks[0]))
	set("sharks", trialGroupCount(entry.Ranks[1]))
	set("marlins", trialGroupCount(entry.Ranks[2]))
	set("pbSwordfish", trialScoreTime(pbs[0]))
	set("pbShark", trialScoreTime(pbs[1]))
	set("pbMarlin", trialScoreTime(pbs[2]))
	set("bestSwordfish", trialScoreTime(entry.Best[0]))
	set("bestShark", trialScoreTime(entry.Best[1]))
	set("bestMarlin", trialScoreTime(entry.Best[2]))
	sendClientScript(p, trialScriptRankIcon, game.ClientScriptInt(trialRankIcon))
}

// trialScoreboardView is Scoreboard view.
func (s *shared) trialScoreboardView(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	key := trialScoreboards[event.ObjectID]
	if key == "" || event.ClickType != 1 {
		return
	}
	trial := s.trialByKey(key)
	if trial == nil {
		return
	}
	event.Handled = true
	s.trialStopBoat(event.Player)
	s.trialScoreboardShow(event.Player, trial)
}
