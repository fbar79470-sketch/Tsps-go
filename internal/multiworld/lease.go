package multiworld

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// LeaseTTL is how long an account lease survives without refresh.
// The holding process refreshes well inside this; a crashed world
// frees its accounts after the TTL.
const LeaseTTL = 45 * time.Second

type leaseFile struct {
	Account   string `json:"account"`
	WorldID   int    `json:"worldId"`
	PID       int    `json:"pid"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expiresAt"` // unix ms
}

// LeaseStore grants cross-process account leases from a shared
// directory: one O_EXCL lease file per account. Same-process
// re-acquire of a held account refcounts (second LOGIN packet on
// an entered connection); another process is refused until release
// or expiry.
type LeaseStore struct {
	dir     string
	worldID int
	now     func() time.Time

	mu   sync.Mutex
	held map[string]*heldLease
}

type heldLease struct {
	token string
	refs  int
	stop  chan struct{}
}

// NewLeaseStore creates a store rooted at dir (leases under
// dir/leases).
func NewLeaseStore(dir string, worldID int) *LeaseStore {
	return &LeaseStore{dir: dir, worldID: worldID, now: time.Now, held: map[string]*heldLease{}}
}

func leaseKey(account string) string {
	// Account keys arrive pendingKey-form (lowercase/underscores);
	// sanitize anyway so a name can never escape the leases dir.
	var b strings.Builder
	for _, r := range strings.ToLower(account) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

func (s *LeaseStore) path(account string) string {
	return filepath.Join(s.dir, "leases", leaseKey(account)+".json")
}

// Acquire takes the lease for account. ok=false means another
// process holds a live lease. The returned release is idempotent.
func (s *LeaseStore) Acquire(account string) (release func(), ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, exists := s.held[account]; exists {
		h.refs++
		return s.releaser(account), true, nil
	}
	path := s.path(account)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	token := fmt.Sprintf("%d-%d-%d", os.Getpid(), s.worldID, s.now().UnixNano())
	for attempt := 0; attempt < 2; attempt++ {
		lf := leaseFile{Account: account, WorldID: s.worldID, PID: os.Getpid(), Token: token,
			ExpiresAt: s.now().Add(LeaseTTL).UnixMilli()}
		data, _ := json.Marshal(lf)
		f, ferr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if ferr == nil {
			_, werr := f.Write(data)
			cerr := f.Close()
			if werr != nil || cerr != nil {
				_ = os.Remove(path)
				return nil, false, fmt.Errorf("multiworld: writing lease %s: %v %v", path, werr, cerr)
			}
			h := &heldLease{token: token, refs: 1, stop: make(chan struct{})}
			s.held[account] = h
			go s.refresh(account, h)
			return s.releaser(account), true, nil
		}
		if !os.IsExist(ferr) {
			return nil, false, ferr
		}
		// Existing lease: steal only when expired/unreadable.
		existing, rerr := readLease(path)
		if rerr == nil && existing.ExpiresAt > s.now().UnixMilli() {
			return nil, false, nil
		}
		if rerr != nil {
			// Unreadable could be a writer mid-create; check age.
			if info, serr := os.Stat(path); serr == nil && s.now().Sub(info.ModTime()) < LeaseTTL {
				return nil, false, nil
			}
		}
		_ = os.Remove(path)
	}
	return nil, false, nil
}

func readLease(path string) (leaseFile, error) {
	var lf leaseFile
	data, err := os.ReadFile(path)
	if err != nil {
		return lf, err
	}
	err = json.Unmarshal(data, &lf)
	return lf, err
}

func (s *LeaseStore) refresh(account string, h *heldLease) {
	ticker := time.NewTicker(LeaseTTL / 3)
	defer ticker.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-ticker.C:
			s.mu.Lock()
			if s.held[account] == h {
				lf := leaseFile{Account: account, WorldID: s.worldID, PID: os.Getpid(), Token: h.token,
					ExpiresAt: s.now().Add(LeaseTTL).UnixMilli()}
				data, _ := json.Marshal(lf)
				path := s.path(account)
				tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
				if os.WriteFile(tmp, data, 0o644) == nil {
					_ = os.Rename(tmp, path)
				}
			}
			s.mu.Unlock()
		}
	}
}

func (s *LeaseStore) releaser(account string) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			h, exists := s.held[account]
			if !exists {
				return
			}
			h.refs--
			if h.refs > 0 {
				return
			}
			delete(s.held, account)
			close(h.stop)
			path := s.path(account)
			if existing, err := readLease(path); err == nil && existing.Token == h.token {
				_ = os.Remove(path)
			}
		})
	}
}
