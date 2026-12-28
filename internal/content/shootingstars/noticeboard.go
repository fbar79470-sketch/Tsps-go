// The Shooting Star Noticeboard at the Observatory
// (Noticeboard.ShootingStars.js): Read lists the last
// five stars that landed on the world, oldest first, with
// who found each, and how many the reader has found. The
// interface is the cache's star_noticeboard (47). The
// world's list is kept in data/saves/shooting-stars.json,
// as plugins have no world store (the sailing
// trial-scoreboard persistence shape).
package shootingstars

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// noticeboardFile is the board's save file
// (Noticeboard.ShootingStars.js file).
const noticeboardFile = "data/saves/shooting-stars.json"

// boardRecord is one board entry: when the star landed
// (unix ms) and who found it (nil while undiscovered).
type boardRecord struct {
	LandedAt int64   `json:"landedAt"`
	Finder   *string `json:"finder"`
}

// boardSave is the save file's shape ({ stars: [...] }).
type boardSave struct {
	Stars []boardRecord `json:"stars"`
}

// noticeboard is the board's state (Noticeboard's records
// / persist module state).
type noticeboard struct {
	records []boardRecord
	loaded  bool
	persist bool
	file    string
}

func newNoticeboard() *noticeboard {
	return &noticeboard{persist: true, file: noticeboardFile}
}

// load reads the board once (Noticeboard.load): no file
// yet, or unreadable, is an empty board.
func (b *noticeboard) load() []boardRecord {
	if b.loaded {
		return b.records
	}
	b.loaded = true
	b.records = []boardRecord{}
	data, err := os.ReadFile(b.file)
	if err != nil {
		return b.records
	}
	var saved boardSave
	if json.Unmarshal(data, &saved) == nil && saved.Stars != nil {
		b.records = saved.Stars
		if len(b.records) > NoticeboardSize {
			b.records = b.records[len(b.records)-NoticeboardSize:]
		}
	}
	return b.records
}

// save writes the board (Noticeboard.save), to a temp
// file then renamed (the sailing scoreboard shape).
func (b *noticeboard) save() {
	if !b.persist {
		return
	}
	data, err := json.MarshalIndent(boardSave{Stars: b.load()}, "", "  ")
	if err != nil {
		log.Printf("[shooting-stars] could not save the noticeboard: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(b.file), 0o755); err != nil {
		log.Printf("[shooting-stars] could not save the noticeboard: %v", err)
		return
	}
	tmp := b.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		log.Printf("[shooting-stars] could not save the noticeboard: %v", err)
		return
	}
	if err := os.Rename(tmp, b.file); err != nil {
		log.Printf("[shooting-stars] could not save the noticeboard: %v", err)
	}
}

// boardLanded is the "shooting-stars:landed" listener
// (Noticeboard.landed): the star goes on the board,
// undiscovered.
func (s *stars) boardLanded(payload any) {
	event, ok := payload.(*landedEvent)
	if !ok || event == nil || event.star == nil {
		return
	}
	records := s.board.load()
	records = append(records, boardRecord{LandedAt: event.star.landedAt})
	for len(records) > NoticeboardSize {
		records = records[1:]
	}
	s.board.records = records
	s.board.save()
}

// boardDiscovered records a star's finder beside it, and
// the finder has found one more star
// (Noticeboard.discovered).
func (s *stars) boardDiscovered(player *game.Player, star *starState) {
	if player == nil || star == nil {
		return
	}
	records := s.board.load()
	for i := range records {
		if records[i].LandedAt == star.landedAt {
			finder := player.Username
			records[i].Finder = &finder
			s.board.save()
			break
		}
	}
	found := attributeInt(player, StarsFoundAttribute)
	player.SetAttribute(StarsFoundAttribute, found+1)
}

// boardAgo renders how long ago a star landed
// (Noticeboard.ago).
func boardAgo(landedAt, now int64) string {
	minutes := (now - landedAt) / 60000
	if minutes < 0 {
		minutes = 0
	}
	hours := minutes / 60
	if hours > 0 {
		return fmt.Sprintf("%d hour %d minutes ago", hours, minutes%60)
	}
	return fmt.Sprintf("%d minutes ago", minutes)
}

// boardLines is the board's text for a reader
// (Noticeboard.lines): the landing times, the finders and
// the personal count, oldest first.
func (s *stars) boardLines(player *game.Player, now int64) (times, finders []string, personal string) {
	records := s.board.load()
	times = make([]string, len(NoticeboardLandingTimes))
	finders = make([]string, len(NoticeboardFinders))
	for row := range times {
		if row < len(records) {
			times[row] = boardAgo(records[row].LandedAt, now)
		}
	}
	for row := range finders {
		if row < len(records) && records[row].Finder != nil {
			finders[row] = *records[row].Finder
		}
	}
	personal = fmt.Sprintf("Stars Personally Found: %d", attributeInt(player, StarsFoundAttribute))
	return times, finders, personal
}

// readBoard is the Shooting Star Noticeboard Read option
// (Noticeboard.read): the interface with its strings.
func (s *stars) readBoard(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	times, finders, personal := s.boardLines(player, s.nowMs())
	if player.Session == nil {
		return true
	}
	sender, ok := player.Session.(interfaceSender)
	if !ok {
		return true
	}
	sender.SendInterface(NoticeboardInterface)
	for row, component := range NoticeboardLandingTimes {
		sender.SendString(times[row], (NoticeboardInterface<<16)|component)
	}
	for row, component := range NoticeboardFinders {
		sender.SendString(finders[row], (NoticeboardInterface<<16)|component)
	}
	sender.SendString(personal, (NoticeboardInterface<<16)|NoticeboardPersonalCount)
	return true
}

// resetBoardForTests starts the board empty and never
// touches the save file (Noticeboard.resetForTests).
func (s *stars) resetBoardForTests() {
	s.board.records = []boardRecord{}
	s.board.loaded = true
	s.board.persist = false
}
