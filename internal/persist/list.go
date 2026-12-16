package persist

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Save listing (Phase 76, WorldAdmin players page): every save in one
// profile, for the admin player list. Upstream Players.WorldAdmin.js
// reads the SQLite table or the JSON directory directly; the Go port
// lists through the active store instead, so the page sees exactly
// the backend the server runs. Malformed entries are skipped (the
// upstream JSON reader likewise drops unparseable saves to {} and the
// row still shows; here a save that cannot decode has no trustworthy
// username, so it is omitted rather than invented).

// List returns all saves in profile from the memory store, sorted by
// storage key.
func (m *MemoryStore) List(profile Profile) ([]*PlayerSave, error) {
	if !profile.Valid() {
		return nil, fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0, len(m.saves))
	for key := range m.saves {
		if profile == ProfileMain {
			if strings.Contains(key, ":") {
				continue
			}
		} else if !strings.HasPrefix(key, string(profile)+":") {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]*PlayerSave, 0, len(keys))
	for _, key := range keys {
		var save PlayerSave
		if err := json.Unmarshal(m.saves[key], &save); err != nil {
			continue
		}
		save.Profile = profile
		out = append(out, &save)
	}
	return out, nil
}

// List returns all saves in profile from the JSON directory, sorted
// by file name. A missing directory lists empty, as upstream does.
func (s *JSONFileStore) List(profile Profile) ([]*PlayerSave, error) {
	if !profile.Valid() {
		return nil, fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	dir := s.dir
	if profile != ProfileMain {
		dir = filepath.Join(dir, string(profile))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("persist: listing saves in %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	out := make([]*PlayerSave, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var save PlayerSave
		if err := json.Unmarshal(data, &save); err != nil {
			continue
		}
		normalizeLoadedSave(&save, profile)
		out = append(out, &save)
	}
	return out, nil
}

// List returns all saves in profile from the SQLite table, sorted by
// storage key. Other profiles' prefixed rows are excluded in Go
// (the prefix contains no LIKE wildcards, but a plain scan keeps the
// rule identical across backends).
func (s *SQLiteStore) List(profile Profile) ([]*PlayerSave, error) {
	if !profile.Valid() {
		return nil, fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query("SELECT username, save_json FROM player_saves ORDER BY username")
	if err != nil {
		return nil, fmt.Errorf("persist: listing saves: %w", err)
	}
	defer rows.Close()
	var out []*PlayerSave
	for rows.Next() {
		var key, saveJSON string
		if err := rows.Scan(&key, &saveJSON); err != nil {
			return nil, fmt.Errorf("persist: listing saves: %w", err)
		}
		if profile == ProfileMain {
			if strings.Contains(key, ":") {
				continue
			}
		} else if !strings.HasPrefix(key, string(profile)+":") {
			continue
		}
		var save PlayerSave
		if err := json.Unmarshal([]byte(saveJSON), &save); err != nil {
			continue
		}
		normalizeLoadedSave(&save, profile)
		out = append(out, &save)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("persist: listing saves: %w", err)
	}
	return out, nil
}
