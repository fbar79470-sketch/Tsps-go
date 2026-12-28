package main

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/savesvc"
)

func TestSaveServerConfigValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  saveServerConfig
		ok   bool
	}{
		{"token any bind", saveServerConfig{addr: ":49610", token: "tok"}, true},
		{"no token refused", saveServerConfig{addr: ":49610"}, false},
		{"no token loopback refused without opt-in", saveServerConfig{addr: "127.0.0.1:49610"}, false},
		{"insecure loopback v4", saveServerConfig{addr: "127.0.0.1:49610", insecureLoopback: true}, true},
		{"insecure loopback name", saveServerConfig{addr: "localhost:49610", insecureLoopback: true}, true},
		{"insecure loopback v6", saveServerConfig{addr: "[::1]:49610", insecureLoopback: true}, true},
		{"insecure all-interfaces refused", saveServerConfig{addr: ":49610", insecureLoopback: true}, false},
		{"insecure LAN refused", saveServerConfig{addr: "192.168.1.5:49610", insecureLoopback: true}, false},
		{"tls cert without key", saveServerConfig{addr: ":49610", token: "tok", tlsCert: "c.pem"}, false},
		{"tls pair", saveServerConfig{addr: ":49610", token: "tok", tlsCert: "c.pem", tlsKey: "k.pem"}, true},
	}
	for _, tc := range cases {
		err := tc.cfg.validate()
		if tc.ok && err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: accepted, want refusal", tc.name)
		}
	}
}

func TestResolveMultiworldSaveService(t *testing.T) {
	store, err := savesvc.OpenStore(filepath.Join(t.TempDir(), "central.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(savesvc.NewServer(store, "tok", nil).Handler())
	defer srv.Close()

	// Remote world: client + service leases, no shared dir.
	mw, err := resolveMultiworld(Options{WorldID: 2, SaveServerURL: srv.URL, SaveServerToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if mw.saveClient == nil || mw.leases == nil || mw.sharedDir != "" {
		t.Fatalf("resolved %+v", mw)
	}
	release, ok, err := mw.leases.Acquire("alice")
	if err != nil || !ok {
		t.Fatalf("lease = %v %v", ok, err)
	}
	other, err := resolveMultiworld(Options{WorldID: 1, SaveServerURL: srv.URL, SaveServerToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := other.leases.Acquire("alice"); ok {
		t.Fatal("second world acquired held service lease")
	}
	release()

	// Shared dir + service URL together is an error.
	if _, err := resolveMultiworld(Options{
		SharedSaves: t.TempDir(), SaveServerURL: srv.URL, SaveServerToken: "tok",
	}); err == nil || !strings.Contains(err.Error(), "alternatives") {
		t.Fatalf("conflict err = %v", err)
	}
	// Wrong token fails closed at resolve (boot).
	if _, err := resolveMultiworld(Options{SaveServerURL: srv.URL, SaveServerToken: "wrong"}); err == nil {
		t.Fatal("wrong token resolved")
	}
	// Unreachable service fails closed.
	if _, err := resolveMultiworld(Options{SaveServerURL: "http://127.0.0.1:1", SaveServerToken: "tok"}); err == nil {
		t.Fatal("unreachable service resolved")
	}
	// No flags: unchanged single world.
	single, err := resolveMultiworld(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if single.saveClient != nil || single.leases != nil {
		t.Fatal("single-world default changed")
	}
}
