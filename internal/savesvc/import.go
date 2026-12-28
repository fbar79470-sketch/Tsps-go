package savesvc

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"osrs-go-server/internal/persist"
)

// ImportSummary is the migration report: what the service
// counted, plus what the reader found locally.
type ImportSummary struct {
	ImportResult
	// CharactersFound counts distinct character keys read from
	// the source (JSON files + players.sqlite).
	CharactersFound int
	// DuplicatesSkipped counts keys present in both the JSON
	// directory and players.sqlite (the JSON copy wins; see
	// ImportDir).
	DuplicatesSkipped int
	// InvalidFiles names source files that did not parse and
	// were not sent.
	InvalidFiles []string
	// DocumentsFound names registry documents present in the
	// source.
	DocumentsFound []string
}

const importBatchSize = 25

// ImportDir migrates a shared-saves directory (Phase 175 layout)
// or a single-world data/saves directory into the service:
//
//	<dir>/accounts.json        -> accounts document
//	<dir>/display-names.json   -> display-names document
//	<dir>/Bans.txt etc.        -> punishments document
//	<dir>/characters/*.json    -> character saves (main profile)
//	<dir>/characters/league|hardcore/*.json -> profile saves
//	<dir>/players.sqlite       -> character saves (read-only)
//
// The source is never modified: files are only read and the
// SQLite database is opened mode=ro. A character present as both
// JSON and a database row imports from JSON (counted in
// DuplicatesSkipped) — pick one backend's copy deliberately by
// removing the other if that is wrong. Without overwrite,
// anything already in the service is skipped, so re-running is
// idempotent. Registry documents are validated before anything
// is sent; a malformed document aborts the import.
func ImportDir(client *Client, dir string, overwrite bool) (ImportSummary, error) {
	var summary ImportSummary
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return summary, fmt.Errorf("savesvc: import source %s is not a directory", dir)
	}
	documents := map[string]json.RawMessage{}
	for name, file := range map[string]string{
		DocAccounts:     "accounts.json",
		DocDisplayNames: "display-names.json",
	} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return summary, fmt.Errorf("savesvc: reading %s: %w", file, err)
		}
		if err := documentValidators[name](data); err != nil {
			return summary, fmt.Errorf("savesvc: %s: %w", file, err)
		}
		documents[name] = data
		summary.DocumentsFound = append(summary.DocumentsFound, name)
	}
	if doc, found, err := readPunishments(dir); err != nil {
		return summary, err
	} else if found {
		documents[DocPunishments] = doc
		summary.DocumentsFound = append(summary.DocumentsFound, DocPunishments)
	}
	sort.Strings(summary.DocumentsFound)

	characters, duplicates, invalid, err := readCharacters(dir)
	if err != nil {
		return summary, err
	}
	summary.CharactersFound = len(characters)
	summary.DuplicatesSkipped = duplicates
	summary.InvalidFiles = invalid

	// Documents ride the first batch; characters batch after.
	first := ImportRequest{Overwrite: overwrite, Documents: documents}
	batch := characters
	if len(batch) > importBatchSize {
		first.Characters = batch[:importBatchSize]
		batch = batch[importBatchSize:]
	} else {
		first.Characters = batch
		batch = nil
	}
	result, err := client.Import(first)
	if err != nil {
		return summary, err
	}
	summary.Add(result)
	for len(batch) > 0 {
		n := importBatchSize
		if len(batch) < n {
			n = len(batch)
		}
		result, err := client.Import(ImportRequest{
			Overwrite:  overwrite,
			Characters: batch[:n],
		})
		if err != nil {
			return summary, err
		}
		summary.Add(result)
		batch = batch[n:]
	}
	return summary, nil
}

// readPunishments builds the punishments document from the four
// list files, entries verbatim (split on \n, no trimming — the
// persist parser's exact rule).
func readPunishments(dir string) ([]byte, bool, error) {
	lists := map[string][]string{}
	found := false
	for _, file := range []string{"Bans.txt", "IPBans.txt", "IPMutes.txt", "Mutes.txt"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if errors.Is(err, os.ErrNotExist) {
			lists[file] = []string{}
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("savesvc: reading %s: %w", file, err)
		}
		found = true
		lists[file] = strings.Split(string(data), "\n")
	}
	if !found {
		return nil, false, nil
	}
	return persist.MarshalPunishmentsDocument(
		lists["Bans.txt"], lists["IPBans.txt"],
		lists["IPMutes.txt"], lists["Mutes.txt"]), true, nil
}

// readCharacters collects character saves from the JSON directory
// and players.sqlite, JSON winning duplicates.
func readCharacters(dir string) (characters []ImportCharacter, duplicates int, invalid []string, err error) {
	byKey := map[string]json.RawMessage{}
	add := func(key string, data []byte, source string) {
		if _, exists := byKey[key]; exists {
			duplicates++
			return
		}
		if _, err := persist.DecodeSave(data, profileOfKey(key)); err != nil {
			invalid = append(invalid, source)
			return
		}
		byKey[key] = append(json.RawMessage(nil), data...)
	}
	for _, profile := range persist.Profiles {
		charDir := filepath.Join(dir, "characters")
		if profile != persist.ProfileMain {
			charDir = filepath.Join(charDir, string(profile))
		}
		entries, err := os.ReadDir(charDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, 0, nil, fmt.Errorf("savesvc: reading %s: %w", charDir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(charDir, entry.Name()))
			if err != nil {
				return nil, 0, nil, fmt.Errorf("savesvc: reading %s: %w", entry.Name(), err)
			}
			name := strings.TrimSuffix(entry.Name(), ".json")
			key := persist.ProfileStorageKey(name, profile)
			add(key, data, filepath.Join(charDir, entry.Name()))
		}
	}
	dbPath := filepath.Join(dir, "players.sqlite")
	if _, err := os.Stat(dbPath); err == nil {
		rows, err := readSQLiteSaves(dbPath)
		if err != nil {
			return nil, 0, nil, err
		}
		for key, data := range rows {
			add(key, data, dbPath+" ("+key+")")
		}
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		characters = append(characters, ImportCharacter{Key: key, Save: byKey[key]})
	}
	sort.Strings(invalid)
	return characters, duplicates, invalid, nil
}

// readSQLiteSaves reads player_saves rows without modifying the
// database (mode=ro; no WAL checkpoint, no schema creation). A
// database without the table reads as empty.
func readSQLiteSaves(path string) (map[string][]byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	dsn := (&url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("savesvc: opening %s read-only: %w", path, err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT username, save_json FROM player_saves")
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return map[string][]byte{}, nil
		}
		return nil, fmt.Errorf("savesvc: reading %s: %w", path, err)
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var key, saveJSON string
		if err := rows.Scan(&key, &saveJSON); err != nil {
			return nil, err
		}
		out[key] = []byte(saveJSON)
	}
	return out, rows.Err()
}
