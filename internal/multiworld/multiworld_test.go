package multiworld

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testConfig(t *testing.T) *Config {
	t.Helper()
	cfg := &Config{Worlds: []World{
		{ID: 2, Name: "World 2", Host: "192.168.1.12", GamePort: 43597, Members: true},
		{ID: 1, Name: "World 1", Host: "192.168.1.11", GamePort: 43596},
	}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestValidateAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "worlds.json")
	if err := os.WriteFile(path, []byte(`{"worlds":[{"id":1,"host":"example.com","gamePort":43596}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Worlds[0].GatewayPort != 43594 || cfg.Worlds[0].Activity != "tsps" {
		t.Fatalf("defaults not filled: %+v", cfg.Worlds[0])
	}
	for _, bad := range []string{
		`{"worlds":[]}`,
		`{"worlds":[{"id":1,"host":"a","gamePort":1},{"id":1,"host":"b","gamePort":2}]}`,
		`{"worlds":[{"id":1,"host":"http://x/","gamePort":1}]}`,
		`{"worlds":[{"id":0,"host":"a","gamePort":1}]}`,
		`{"worlds":[{"id":1,"host":"a","gamePort":0}]}`,
	} {
		if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("Load(%s) succeeded, want error", bad)
		}
	}
}

func TestWorldListBinary(t *testing.T) {
	cfg := testConfig(t)
	body := cfg.WorldListBinary(map[int]int{1: 42})
	length := binary.BigEndian.Uint32(body)
	if int(length) != len(body)-4 {
		t.Fatalf("length %d, body %d", length, len(body)-4)
	}
	if count := binary.BigEndian.Uint16(body[4:]); count != 2 {
		t.Fatalf("count %d", count)
	}
	// First world sorted by id: id 1, flags 0, host, activity, loc, pop 42.
	rest := body[6:]
	if id := binary.BigEndian.Uint16(rest); id != 1 {
		t.Fatalf("first id %d", id)
	}
	if !strings.Contains(string(body), "192.168.1.11\x00World 1\x00") {
		t.Fatalf("world 1 record missing: %q", body)
	}
	if !strings.Contains(string(body), "192.168.1.12\x00World 2\x00") {
		t.Fatalf("world 2 record missing: %q", body)
	}
	// Members flag on world 2.
	idx := strings.Index(string(body), "192.168.1.12")
	flags := binary.BigEndian.Uint32(body[idx-4:])
	if flags&0x1 == 0 {
		t.Fatalf("members flag missing: %d", flags)
	}
}

func TestJavConfig(t *testing.T) {
	cfg := testConfig(t)
	self, _ := cfg.Find(2)
	body := JavConfig(self, 242, "", 0)
	if !strings.Contains(body, "param=12=2\n") {
		t.Errorf("param=12 missing:\n%s", body)
	}
	if !strings.Contains(body, "param=17=http://192.168.1.12:43597/gateway/worldlist.ws\n") {
		t.Errorf("worldlist URL wrong:\n%s", body)
	}
	if !strings.Contains(body, "param=25=242\n") {
		t.Errorf("revision missing")
	}
}

func TestHeartbeatStatuses(t *testing.T) {
	cfg := testConfig(t)
	dir := t.TempDir()
	now := time.Now()
	if err := WriteHeartbeat(dir, 1, 7, now); err != nil {
		t.Fatal(err)
	}
	if err := WriteHeartbeat(dir, 2, 9, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	statuses := cfg.Statuses(dir, now)
	if !statuses[0].Online || statuses[0].Players != 7 {
		t.Fatalf("world1 status %+v", statuses[0])
	}
	if statuses[1].Online || statuses[1].Players != 0 {
		t.Fatalf("stale world2 should be offline: %+v", statuses[1])
	}
	if got := Populations(statuses)[1]; got != 7 {
		t.Fatalf("population %d", got)
	}
}

func TestLeaseExclusionAndExpiry(t *testing.T) {
	dir := t.TempDir()
	a := NewLeaseStore(dir, 1)
	b := NewLeaseStore(dir, 2)
	release, ok, err := a.Acquire("test_account")
	if err != nil || !ok {
		t.Fatalf("acquire a: ok=%v err=%v", ok, err)
	}
	if _, ok, err := b.Acquire("test_account"); err != nil || ok {
		t.Fatalf("acquire b while held: ok=%v err=%v", ok, err)
	}
	// Same store refcounts.
	release2, ok, err := a.Acquire("test_account")
	if err != nil || !ok {
		t.Fatalf("re-acquire a: ok=%v err=%v", ok, err)
	}
	release()
	if _, ok, _ := b.Acquire("test_account"); ok {
		t.Fatal("b acquired while refcount held")
	}
	release2()
	releaseB, ok, err := b.Acquire("test_account")
	if err != nil || !ok {
		t.Fatalf("acquire b after release: ok=%v err=%v", ok, err)
	}
	releaseB()

	// Expired lease is stealable (crashed world).
	now := time.Now()
	a.now = func() time.Time { return now }
	releaseA, ok, _ := a.Acquire("crashed")
	if !ok {
		t.Fatal("acquire crashed")
	}
	_ = releaseA // never released: simulate crash
	b.now = func() time.Time { return now.Add(LeaseTTL + time.Second) }
	if _, ok, err := b.Acquire("crashed"); err != nil || !ok {
		t.Fatalf("steal expired: ok=%v err=%v", ok, err)
	}
}
