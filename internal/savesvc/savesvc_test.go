package savesvc

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"osrs-go-server/internal/persist"
)

func testSave(name string) *persist.PlayerSave {
	inventory := make([]persist.Item, persist.InventorySize)
	equipment := make([]persist.Item, persist.EquipmentSize)
	for i := range inventory {
		inventory[i] = persist.EmptyItem()
	}
	for i := range equipment {
		equipment[i] = persist.EmptyItem()
	}
	return &persist.PlayerSave{
		DisplayName: name,
		Position:    &persist.Location{X: 3222, Y: 3218, Z: 0},
		Inventory:   inventory,
		Equipment:   equipment,
		Skills:      persist.DefaultSkills(),
	}
}

func testService(t *testing.T, token string) (*Store, *httptest.Server, *Client) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "central.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	srv := httptest.NewServer(NewServer(store, token, nil).Handler())
	t.Cleanup(srv.Close)
	client, err := NewClient(srv.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	return store, srv, client
}

func TestAuthRefusal(t *testing.T) {
	_, srv, client := testService(t, "s3cret-token")
	if err := client.Ping(); err != nil {
		t.Fatalf("authed ping: %v", err)
	}
	for name, header := range map[string]string{
		"none":      "",
		"wrong":     "Bearer wrong-token",
		"prefix":    "Bearer s3cret-token-extra",
		"no-bearer": "s3cret-token",
		"empty":     "Bearer ",
		"basic":     "Basic czNjcmV0LXRva2Vu",
		"lowercase": "bearer s3cret-token",
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/ping", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, resp.StatusCode)
		}
	}
	// Character/document routes refuse too, healthz is open.
	resp, err := http.Get(srv.URL + "/v1/characters/alice")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauth character GET: %d", resp.StatusCode)
	}
	resp, err = http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("healthz: %d", resp.StatusCode)
	}
	// Wrong-token client fails Ping (boot fail-closed).
	bad, _ := NewClient(srv.URL, "nope")
	if err := bad.Ping(); err == nil {
		t.Fatal("wrong-token ping succeeded")
	}
}

func TestDocumentCASRoundTrip(t *testing.T) {
	_, _, client := testService(t, "tok")
	body, version, found, changed, err := client.LoadDocument(DocAccounts, 0)
	if err != nil || found || changed || version != 0 || body != nil {
		t.Fatalf("absent load = %v %d %v %v %v", body, version, found, changed, err)
	}
	doc := []byte(`{"accounts":{"alice":{"createdAt":1,"characters":[{"name":"Alice","createdAt":1,"lastPlayedAt":0}]}},"deleted":{}}`)
	version, err = client.SaveDocument(DocAccounts, doc, 0)
	if err != nil || version != 1 {
		t.Fatalf("create = %d %v", version, err)
	}
	// Stale CAS conflicts.
	if _, err := client.SaveDocument(DocAccounts, doc, 0); !errors.Is(err, persist.ErrDocumentConflict) {
		t.Fatalf("stale CAS err = %v", err)
	}
	// Unchanged check via ETag.
	_, version, found, changed, err = client.LoadDocument(DocAccounts, 1)
	if err != nil || !found || changed || version != 1 {
		t.Fatalf("etag load = %d %v %v %v", version, found, changed, err)
	}
	body, version, found, changed, err = client.LoadDocument(DocAccounts, 0)
	if err != nil || !found || !changed || version != 1 || !strings.Contains(string(body), "alice") {
		t.Fatalf("load = %s %d %v %v %v", body, version, found, changed, err)
	}
	// Invalid document body and unknown document are refused.
	if _, err := client.SaveDocument(DocAccounts, []byte(`{"deleted":5}`), 1); err == nil {
		t.Fatal("invalid accounts document accepted")
	}
	if _, err := client.SaveDocument("nope", []byte(`{}`), 0); err == nil {
		t.Fatal("unknown document accepted")
	}
}

func TestCharacterRoundTrip(t *testing.T) {
	_, _, client := testService(t, "tok")
	saves := client.SaveStore()
	if _, err := saves.Load("Alice", persist.ProfileMain); !errors.Is(err, persist.ErrSaveNotFound) {
		t.Fatalf("missing load err = %v", err)
	}
	if saves.Exists("Alice", persist.ProfileMain) {
		t.Fatal("exists before save")
	}
	save := testSave("Alice")
	save.PasswordHashWithSalt = "salt:hash"
	if err := saves.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	if !saves.Exists("alice", persist.ProfileMain) {
		t.Fatal("not exists after save")
	}
	loaded, err := saves.Load("ALICE", persist.ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DisplayName != "Alice" || loaded.Position.X != 3222 ||
		loaded.PasswordHashWithSalt != "salt:hash" || len(loaded.Inventory) != persist.InventorySize {
		t.Fatalf("loaded = %+v", loaded)
	}
	// Profile separation.
	league := testSave("Alice")
	league.Profile = persist.ProfileLeague
	league.Position.X = 1111
	if err := saves.Save(league, "logout"); err != nil {
		t.Fatal(err)
	}
	loaded, err = saves.Load("Alice", persist.ProfileLeague)
	if err != nil || loaded.Position.X != 1111 {
		t.Fatalf("league loaded = %+v %v", loaded, err)
	}
	list, err := saves.List(persist.ProfileMain)
	if err != nil || len(list) != 1 || list[0].DisplayName != "Alice" {
		t.Fatalf("list = %v %v", list, err)
	}
	// Invalid save refused client-side like local stores.
	broken := testSave("Bob")
	broken.Inventory = nil
	if err := saves.Save(broken, "logout"); err == nil {
		t.Fatal("invalid save accepted")
	}
	// Delete, then gone.
	if err := saves.Delete("Alice", persist.ProfileMain); err != nil {
		t.Fatal(err)
	}
	if saves.Exists("Alice", persist.ProfileMain) {
		t.Fatal("exists after delete")
	}
	if !saves.Exists("Alice", persist.ProfileLeague) {
		t.Fatal("league save deleted with main")
	}
}

func TestLeaseConflictExpiryRelease(t *testing.T) {
	store, _, client := testService(t, "tok")
	store.leaseTTL = 300 * time.Millisecond
	world1 := client.Leases(1)
	world2 := client.Leases(2)

	release, ok, err := world1.Acquire("alice")
	if err != nil || !ok {
		t.Fatalf("acquire = %v %v", ok, err)
	}
	// Same process refcounts.
	release2, ok, err := world1.Acquire("alice")
	if err != nil || !ok {
		t.Fatalf("re-acquire = %v %v", ok, err)
	}
	// Other world refused (already-online semantics).
	if _, ok, err := world2.Acquire("alice"); err != nil || ok {
		t.Fatalf("conflicting acquire = %v %v", ok, err)
	}
	release2()
	if _, ok, _ := world2.Acquire("alice"); ok {
		t.Fatal("lease freed while refcount held")
	}
	release()
	release() // idempotent
	releaseB, ok, err := world2.Acquire("alice")
	if err != nil || !ok {
		t.Fatalf("acquire after release = %v %v", ok, err)
	}
	// Heartbeat keeps it past the TTL.
	time.Sleep(200 * time.Millisecond)
	if _, ok, _ := world1.Acquire("alice"); ok {
		t.Fatal("lease expired despite heartbeat")
	}
	// Crashed holder: stop heartbeats by abandoning the lease
	// (close stop without release), expiry frees it.
	world2.mu.Lock()
	held := world2.held["alice"]
	close(held.stop)
	delete(world2.held, "alice")
	world2.mu.Unlock()
	_ = releaseB
	deadline := time.Now().Add(3 * time.Second)
	for {
		releaseC, ok, err := world1.Acquire("alice")
		if err == nil && ok {
			releaseC()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expired lease never freed")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestConcurrentAccess(t *testing.T) {
	_, _, client := testService(t, "tok")
	saves := client.SaveStore()
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	// Concurrent character writes, distinct keys.
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprintf("Player%d", i)
			if err := saves.Save(testSave(name), "autosave"); err != nil {
				errs <- err
				return
			}
			if _, err := saves.Load(name, persist.ProfileMain); err != nil {
				errs <- err
			}
		}(i)
	}
	// Concurrent lease acquires on one account: exactly one wins.
	wins := make(chan func(), 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(world int) {
			defer wg.Done()
			release, ok, err := client.Leases(world + 1).Acquire("contended")
			if err != nil {
				errs <- err
				return
			}
			if ok {
				wins <- release
			}
		}(i)
	}
	// Concurrent document CAS on one version: exactly one wins.
	docWins := make(chan struct{}, 16)
	doc := []byte(`{"accounts":{},"deleted":{}}`)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.SaveDocument(DocAccounts, doc, 0); err == nil {
				docWins <- struct{}{}
			} else if !errors.Is(err, persist.ErrDocumentConflict) {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	close(wins)
	close(docWins)
	for err := range errs {
		t.Error(err)
	}
	winCount := 0
	for release := range wins {
		winCount++
		release()
	}
	if winCount != 1 {
		t.Errorf("lease winners = %d, want 1", winCount)
	}
	if n := len(docWins); n != 1 {
		t.Errorf("document CAS winners = %d, want 1", n)
	}
	list, err := saves.List(persist.ProfileMain)
	if err != nil || len(list) != 16 {
		t.Errorf("list = %d %v, want 16", len(list), err)
	}
}

func TestHeartbeatRoundTrip(t *testing.T) {
	_, _, client := testService(t, "tok")
	if err := client.PutHeartbeat(2, 17); err != nil {
		t.Fatal(err)
	}
	if err := client.PutHeartbeat(1, 3); err != nil {
		t.Fatal(err)
	}
	heartbeats, err := client.Heartbeats()
	if err != nil || len(heartbeats) != 2 || heartbeats[0].WorldID != 1 || heartbeats[1].Players != 17 {
		t.Fatalf("heartbeats = %+v %v", heartbeats, err)
	}
}

func TestImportDirMigration(t *testing.T) {
	_, _, client := testService(t, "tok")
	src := t.TempDir()
	// Shared-dir layout: registries, punishment lists, JSON
	// characters, and a players.sqlite with an extra character
	// plus a duplicate of a JSON one.
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("accounts.json", `{"accounts":{"alice":{"createdAt":1,"characters":[{"name":"Alice","createdAt":1,"lastPlayedAt":9}]}},"deleted":{}}`)
	write("display-names.json", `{"accounts":{"alice":{"name":"Alicia","changedAt":2,"held":[]}}}`)
	write("Bans.txt", "Mallory\n")
	write("Mutes.txt", "")
	aliceJSON, err := persist.EncodeSave(testSave("Alice"))
	if err != nil {
		t.Fatal(err)
	}
	write("characters/alice.json", string(aliceJSON))
	leagueJSON, err := persist.EncodeSave(testSave("Alice"))
	if err != nil {
		t.Fatal(err)
	}
	write("characters/league/alice.json", string(leagueJSON))
	write("characters/broken.json", `{"displayName":`)
	dbStore, err := persist.NewSQLiteStore(filepath.Join(src, "players.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := dbStore.Save(testSave("Bob"), "logout"); err != nil {
		t.Fatal(err)
	}
	dupe := testSave("Alice")
	dupe.Position.X = 9999
	if err := dbStore.Save(dupe, "logout"); err != nil {
		t.Fatal(err)
	}
	if err := dbStore.Close(); err != nil {
		t.Fatal(err)
	}
	sourceBefore, err := os.ReadFile(filepath.Join(src, "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}

	summary, err := ImportDir(client, src, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.DocumentsImported != 3 || summary.CharactersImported != 3 ||
		summary.CharactersFound != 3 || summary.DuplicatesSkipped != 1 ||
		len(summary.InvalidFiles) != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	// JSON copy won the duplicate.
	loaded, err := client.SaveStore().Load("Alice", persist.ProfileMain)
	if err != nil || loaded.Position.X != 3222 {
		t.Fatalf("alice = %+v %v", loaded, err)
	}
	if _, err := client.SaveStore().Load("Bob", persist.ProfileMain); err != nil {
		t.Fatal(err)
	}
	if _, err := client.SaveStore().Load("Alice", persist.ProfileLeague); err != nil {
		t.Fatal(err)
	}
	// Registries landed.
	accounts, err := persist.LoadAccounts(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.EnableRemote(client, DocAccounts); err != nil {
		t.Fatal(err)
	}
	if _, found := accounts.AccountOf("Alice"); !found {
		t.Fatal("imported accounts document missing Alice")
	}
	punishment, err := persist.LoadPunishment(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := punishment.EnableRemote(client, DocPunishments); err != nil {
		t.Fatal(err)
	}
	if !punishment.Banned("mallory") {
		t.Fatal("imported punishments missing ban")
	}
	// Source untouched.
	sourceAfter, _ := os.ReadFile(filepath.Join(src, "accounts.json"))
	if string(sourceBefore) != string(sourceAfter) {
		t.Fatal("source modified")
	}
	// Idempotent re-run: everything skipped.
	summary, err = ImportDir(client, src, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.DocumentsImported != 0 || summary.DocumentsSkipped != 3 ||
		summary.CharactersImported != 0 || summary.CharactersSkipped != 3 {
		t.Fatalf("re-run summary = %+v", summary)
	}
	// Overwrite re-imports.
	summary, err = ImportDir(client, src, true)
	if err != nil {
		t.Fatal(err)
	}
	if summary.DocumentsImported != 3 || summary.CharactersImported != 3 {
		t.Fatalf("overwrite summary = %+v", summary)
	}
}
