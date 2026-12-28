package persist

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakeDocumentStore is an in-memory DocumentStore with CAS
// semantics, shared by two registry instances to simulate two
// worlds on one save service.
type fakeDocumentStore struct {
	mu   sync.Mutex
	docs map[string]fakeDoc
}

type fakeDoc struct {
	body    []byte
	version int64
}

func newFakeDocumentStore() *fakeDocumentStore {
	return &fakeDocumentStore{docs: map[string]fakeDoc{}}
}

func (f *fakeDocumentStore) LoadDocument(name string, knownVersion int64) ([]byte, int64, bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	doc, ok := f.docs[name]
	if !ok {
		return nil, 0, false, knownVersion != 0, nil
	}
	if doc.version == knownVersion {
		return nil, doc.version, true, false, nil
	}
	return append([]byte(nil), doc.body...), doc.version, true, true, nil
}

func (f *fakeDocumentStore) SaveDocument(name string, body []byte, version int64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	current := f.docs[name].version
	if current != version {
		return 0, ErrDocumentConflict
	}
	next := current + 1
	f.docs[name] = fakeDoc{body: append([]byte(nil), body...), version: next}
	return next, nil
}

// expireThrottle makes a registry's next read re-check the
// document version immediately.
func expireThrottle(r *remoteDocument) {
	r.lastCheck = time.Now().Add(-2 * remoteReloadInterval)
}

func TestRemoteAccountsTwoWorlds(t *testing.T) {
	store := newFakeDocumentStore()
	dir := t.TempDir()
	worldA, err := LoadAccounts(filepath.Join(dir, "a", "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	worldB, err := LoadAccounts(filepath.Join(dir, "b", "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := worldA.EnableRemote(store, "accounts"); err != nil {
		t.Fatal(err)
	}
	if err := worldB.EnableRemote(store, "accounts"); err != nil {
		t.Fatal(err)
	}
	if _, err := worldA.Ensure("Alice", 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := worldA.AddCharacter("alice", "AliceAlt", 2000); err != nil {
		t.Fatal(err)
	}
	// B sees A's account after its read throttle expires.
	expireThrottle(worldB.remote)
	if key, found := worldB.AccountOf("AliceAlt"); !found || key != "alice" {
		t.Fatalf("world B AccountOf = %q,%v", key, found)
	}
	// B's structural write starts from A's state (no clobber).
	if _, err := worldB.Ensure("Bob", 3000); err != nil {
		t.Fatal(err)
	}
	expireThrottle(worldA.remote)
	if _, found := worldA.AccountOf("Bob"); !found {
		t.Fatal("world A lost Bob")
	}
	if _, found := worldA.AccountOf("AliceAlt"); !found {
		t.Fatal("world A lost AliceAlt after B's write")
	}
	// Last-played flush travels too.
	worldA.TouchLastPlayed("alice", "Alice", 5000)
	if err := worldA.Flush(); err != nil {
		t.Fatal(err)
	}
	expireThrottle(worldB.remote)
	entry, ok := worldB.EntryOf("alice")
	if !ok || len(entry.Characters) == 0 || entry.Characters[0].LastPlayedAt != 5000 {
		t.Fatalf("world B entry = %+v ok=%v", entry, ok)
	}
	// No local files were written in remote mode.
	if _, err := LoadAccounts(filepath.Join(dir, "a", "accounts.json")); err != nil {
		t.Fatal(err)
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, "a", "*")); len(entries) != 0 {
		t.Fatalf("remote mode wrote local files: %v", entries)
	}
}

func TestRemoteAccountsConflictAndAbsentGuard(t *testing.T) {
	store := newFakeDocumentStore()
	dir := t.TempDir()
	// Local state + absent document = fail closed.
	local, err := LoadAccounts(filepath.Join(dir, "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := local.Ensure("Carol", 1000); err != nil {
		t.Fatal(err)
	}
	if err := local.EnableRemote(store, "accounts"); err == nil {
		t.Fatal("EnableRemote over absent document with local state succeeded")
	}
	// CAS conflict surfaces as ErrDocumentConflict.
	worldA, _ := LoadAccounts(filepath.Join(dir, "a.json"))
	worldB, _ := LoadAccounts(filepath.Join(dir, "b.json"))
	if err := worldA.EnableRemote(store, "accounts"); err != nil {
		t.Fatal(err)
	}
	if err := worldB.EnableRemote(store, "accounts"); err != nil {
		t.Fatal(err)
	}
	if _, err := worldA.Ensure("Dave", 1000); err != nil {
		t.Fatal(err)
	}
	// Simulate B writing from a stale version: rewind B's known
	// version, then a save must conflict, not clobber. (The
	// structural path force-reloads first, so drive saveLocked
	// directly to pin the CAS contract.)
	worldB.mu.Lock()
	worldB.remote.version = 0
	err = worldB.saveLocked()
	worldB.mu.Unlock()
	if !errors.Is(err, ErrDocumentConflict) {
		t.Fatalf("stale save err = %v, want ErrDocumentConflict", err)
	}
	expireThrottle(worldB.remote)
	if _, found := worldB.AccountOf("Dave"); !found {
		t.Fatal("Dave lost after conflict")
	}
}

func TestRemoteDisplayNamesAndPunishment(t *testing.T) {
	store := newFakeDocumentStore()
	dir := t.TempDir()
	namesA, err := LoadDisplayNames(filepath.Join(dir, "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	namesB, err := LoadDisplayNames(filepath.Join(dir, "b.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := namesA.EnableRemote(store, "display-names"); err != nil {
		t.Fatal(err)
	}
	if err := namesB.EnableRemote(store, "display-names"); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(100_000)
	if err := namesA.Set("alice", "Alicia", now, 60_000); err != nil {
		t.Fatal(err)
	}
	expireThrottle(namesB.remote)
	if got := namesB.NameOf("alice"); got != "Alicia" {
		t.Fatalf("world B NameOf = %q", got)
	}
	if owner, ok := namesB.OwnerOf("Alicia", now); !ok || owner != "alice" {
		t.Fatalf("world B OwnerOf = %q,%v", owner, ok)
	}

	punA, err := LoadPunishment(filepath.Join(dir, "pa"))
	if err != nil {
		t.Fatal(err)
	}
	punB, err := LoadPunishment(filepath.Join(dir, "pb"))
	if err != nil {
		t.Fatal(err)
	}
	if err := punA.EnableRemote(store, "punishments"); err != nil {
		t.Fatal(err)
	}
	if err := punB.EnableRemote(store, "punishments"); err != nil {
		t.Fatal(err)
	}
	if err := punA.Ban("Mallory"); err != nil {
		t.Fatal(err)
	}
	if err := punA.AddBannedIP("203.0.113.7"); err != nil {
		t.Fatal(err)
	}
	expireThrottle(punB.remote)
	if !punB.Banned("mallory") {
		t.Fatal("world B does not see ban")
	}
	if !punB.IPBanned("203.0.113.7") {
		t.Fatal("world B does not see IP ban")
	}
	if err := punB.Unban("Mallory"); err != nil {
		t.Fatal(err)
	}
	expireThrottle(punA.remote)
	if punA.Banned("mallory") {
		t.Fatal("world A still sees lifted ban")
	}
	if !punA.IPBanned("203.0.113.7") {
		t.Fatal("unban clobbered IP ban")
	}
	// Absent-document guard for punishments with local entries.
	punC, err := LoadPunishment(filepath.Join(dir, "pc"))
	if err != nil {
		t.Fatal(err)
	}
	if err := punC.Ban("Eve"); err != nil {
		t.Fatal(err)
	}
	if err := punC.EnableRemote(newFakeDocumentStore(), "punishments"); err == nil {
		t.Fatal("punishment EnableRemote over absent document with local bans succeeded")
	}
}
