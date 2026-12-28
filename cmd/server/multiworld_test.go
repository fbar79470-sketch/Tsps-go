package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveMultiworldAndResolver(t *testing.T) {
	dir := t.TempDir()
	worlds := filepath.Join(dir, "worlds.json")
	if err := os.WriteFile(worlds, []byte(`{"worlds":[
		{"id":1,"name":"World 1","host":"192.168.1.11","gamePort":43596,"gatewayPort":43594},
		{"id":2,"name":"World 2","host":"192.168.1.12","gamePort":43597,"gatewayPort":43594,"members":true}
	]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(dir, "shared")
	mw, err := resolveMultiworld(Options{WorldID: 2, WorldsFile: worlds, SharedSaves: shared})
	if err != nil {
		t.Fatal(err)
	}
	if mw.self.ID != 2 || mw.leases == nil {
		t.Fatalf("resolved %+v", mw.self)
	}
	resolve := mw.resolver(242)
	ct, body, ok := resolve("/gateway/jav_config.ws")
	if !ok || !strings.Contains(string(body), "param=12=2") {
		t.Fatalf("jav_config ct=%q ok=%v body=%s", ct, ok, body)
	}
	if _, body, ok := resolve("/gateway/worldlist.ws"); !ok || len(body) < 10 {
		t.Fatalf("worldlist ok=%v len=%d", ok, len(body))
	}
	if _, body, ok := resolve("/api/worlds"); !ok || !strings.Contains(string(body), `"id":2`) {
		t.Fatalf("api/worlds ok=%v body=%s", ok, body)
	}
	if _, _, ok := resolve("/nope"); ok {
		t.Fatal("unknown path resolved")
	}
	// Lease exclusion through the wiring store.
	release, ok, err := mw.leases.Acquire("someone")
	if err != nil || !ok {
		t.Fatalf("lease ok=%v err=%v", ok, err)
	}
	other, err := resolveMultiworld(Options{WorldID: 1, WorldsFile: worlds, SharedSaves: shared})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := other.leases.Acquire("someone"); ok {
		t.Fatal("second world acquired held lease")
	}
	release()

	// Single-world default: no resolver, no leases.
	single, err := resolveMultiworld(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if single.resolver(242) != nil || single.leases != nil {
		t.Fatal("single-world default changed")
	}
	// Unknown world id is an error.
	if _, err := resolveMultiworld(Options{WorldID: 9, WorldsFile: worlds}); err == nil {
		t.Fatal("unknown world id accepted")
	}
}
