package socialbus

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FileBus is the shared-directory Bus (Phase 175 worlds on one
// machine): each world appends messages to its own JSONL file
// under <dir>/social/ (single writer per file, O_APPEND lines)
// and rewrites its own presence file atomically. Peers poll by
// per-file byte offsets. Message files rotate daily; files older
// than two days are pruned best-effort on publish.
type FileBus struct {
	dir     string // <shared>/social
	worldID int
	now     func() time.Time

	mu       sync.Mutex
	presence map[string]Presence // own world's rows, for rewrite
}

// NewFileBus builds a FileBus over the shared saves directory.
func NewFileBus(sharedDir string, worldID int) *FileBus {
	return &FileBus{
		dir:      filepath.Join(sharedDir, "social"),
		worldID:  worldID,
		now:      time.Now,
		presence: map[string]Presence{},
	}
}

func (b *FileBus) messagePath(day time.Time) string {
	return filepath.Join(b.dir, fmt.Sprintf("world-%d-%s.jsonl", b.worldID, day.UTC().Format("20060102")))
}

func (b *FileBus) presencePath(worldID int) string {
	return filepath.Join(b.dir, fmt.Sprintf("presence-%d.json", worldID))
}

// Publish appends one message line to this world's file.
func (b *FileBus) Publish(msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(b.messagePath(b.now()), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	b.pruneLocked()
	return nil
}

// pruneLocked removes message files older than two days. Best
// effort: a peer mid-poll just sees the file vanish and drops
// its offset.
func (b *FileBus) pruneLocked() {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return
	}
	cutoff := b.now().UTC().AddDate(0, 0, -2).Format("20060102")
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "world-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(name[strings.LastIndex(name, "-")+1:], ".jsonl")
		if len(day) == 8 && day < cutoff {
			_ = os.Remove(filepath.Join(b.dir, name))
		}
	}
}

// Poll reads new complete lines from peer message files. The
// cursor is a JSON map of filename to byte offset; an empty
// cursor starts every existing file at its end.
func (b *FileBus) Poll(cursor string) ([]Message, string, error) {
	offsets := map[string]int64{}
	fresh := cursor == ""
	if !fresh {
		if err := json.Unmarshal([]byte(cursor), &offsets); err != nil {
			// A corrupt cursor restarts at end-of-file rather
			// than replaying history.
			fresh = true
			offsets = map[string]int64{}
		}
	}
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, cursor, nil
		}
		return nil, cursor, err
	}
	names := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "world-") && strings.HasSuffix(name, ".jsonl") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var msgs []Message
	seen := map[string]bool{}
	for _, name := range names {
		seen[name] = true
		path := filepath.Join(b.dir, name)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		offset, known := offsets[name]
		if fresh || !known {
			// First sight of a file after boot: if the cursor
			// was fresh, skip backlog; a file appearing later
			// (peer started after us, or day rotation) is read
			// from the start.
			if fresh {
				offsets[name] = info.Size()
				continue
			}
			offset = 0
		}
		if info.Size() < offset {
			offset = 0 // truncated/rotated under us
		}
		if info.Size() == offset {
			offsets[name] = offset
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if _, err := f.Seek(offset, 0); err != nil {
			_ = f.Close()
			continue
		}
		reader := bufio.NewReader(f)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				// Partial last line (writer mid-append): leave
				// the offset before it for the next poll.
				break
			}
			offset += int64(len(line))
			var msg Message
			if json.Unmarshal(line, &msg) == nil && msg.Kind != "" {
				msgs = append(msgs, msg)
			}
		}
		_ = f.Close()
		offsets[name] = offset
	}
	for name := range offsets {
		if !seen[name] {
			delete(offsets, name)
		}
	}
	next, err := json.Marshal(offsets)
	if err != nil {
		return msgs, cursor, err
	}
	return msgs, string(next), nil
}

// PutPresence records one own-world presence row and rewrites
// this world's presence file.
func (b *FileBus) PutPresence(p Presence) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	p.World = b.worldID
	p.UpdatedAt = b.now().UnixMilli()
	b.presence[p.Account] = p
	return b.writePresenceLocked()
}

// DeletePresence drops one own-world presence row.
func (b *FileBus) DeletePresence(account string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.presence[account]; !ok {
		return nil
	}
	delete(b.presence, account)
	return b.writePresenceLocked()
}

func (b *FileBus) writePresenceLocked() error {
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return err
	}
	rows := make([]Presence, 0, len(b.presence))
	for _, row := range b.presence {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Account < rows[j].Account })
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	path := b.presencePath(b.worldID)
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Presence reads every world's presence file, dropping stale
// rows (older than PresenceTTLms) and unreadable files.
func (b *FileBus) Presence() ([]Presence, error) {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	nowMs := b.now().UnixMilli()
	var out []Presence
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "presence-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		if _, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "presence-"), ".json")); err != nil {
			continue // tmp files and strangers
		}
		data, err := os.ReadFile(filepath.Join(b.dir, name))
		if err != nil {
			continue
		}
		var rows []Presence
		if json.Unmarshal(data, &rows) != nil {
			continue
		}
		for _, row := range rows {
			if nowMs-row.UpdatedAt <= PresenceTTLms {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

var _ Bus = (*FileBus)(nil)
