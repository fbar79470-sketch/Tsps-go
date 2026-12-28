package persist

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Cross-process file lock for shared registries (Phase 175
// multiworld): an O_EXCL lock file beside the registry, spun on
// with a stale steal. Portable (no flock syscall), CGO-free.
// Locks are held only across one read-modify-write, never across
// user think time, so contention is milliseconds.

const (
	fileLockStaleAfter = 30 * time.Second
	fileLockTimeout    = 10 * time.Second
)

// acquireFileLock takes the lock at path+".lock", returning a
// release func. A lock older than fileLockStaleAfter is stolen
// (holder crashed mid-write).
func acquireFileLock(path string) (func(), error) {
	lockPath := path + ".lock"
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, err
	}
	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	deadline := time.Now().Add(fileLockTimeout)
	for {
		f, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, _ = f.WriteString(token)
			_ = f.Close()
			return func() {
				if data, err := os.ReadFile(lockPath); err == nil && string(data) == token {
					_ = os.Remove(lockPath)
				}
			}, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if info, serr := os.Stat(lockPath); serr == nil && time.Since(info.ModTime()) > fileLockStaleAfter {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("persist: timed out locking %s (another world process holds it)", lockPath)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// fileStamp identifies a file version for change detection.
type fileStamp struct {
	mtimeNano int64
	size      int64
	exists    bool
}

func stampOf(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mtimeNano: info.ModTime().UnixNano(), size: info.Size(), exists: true}
}
