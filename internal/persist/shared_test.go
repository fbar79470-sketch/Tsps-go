package persist

import (
	"path/filepath"
	"testing"
	"time"
)

// Two registries over one file simulate two world processes.
func TestSharedAccountsCrossProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	a, err := LoadAccounts(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadAccounts(path)
	if err != nil {
		t.Fatal(err)
	}
	a.EnableShared()
	b.EnableShared()

	if _, err := a.Ensure("Alice", 1000); err != nil {
		t.Fatal(err)
	}
	// B sees A's account on read (reload on change).
	if _, ok := b.AccountOf("Alice"); !ok {
		t.Fatal("b does not see alice")
	}
	// B creates another account; A's must not be clobbered.
	if _, err := b.Ensure("Bob", 2000); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.AccountOf("Bob"); !ok {
		t.Fatal("a does not see bob")
	}
	if _, ok := a.AccountOf("Alice"); !ok {
		t.Fatal("alice clobbered")
	}
	// Alt added on B visible on A; delete on A not resurrected by B write.
	if _, err := b.AddCharacter("alice", "AliceAlt", 3000); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.AccountOf("AliceAlt"); !ok {
		t.Fatal("a does not see alt")
	}
	if removed, err := a.RemoveCharacter("alice", "AliceAlt", 4000); err != nil || !removed {
		t.Fatalf("remove alt: %v %v", removed, err)
	}
	if _, err := b.Ensure("Carol", 5000); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.AccountOf("AliceAlt"); ok {
		t.Fatal("deleted alt resurrected")
	}
	if !b.IsDeleted("AliceAlt") {
		t.Fatal("tombstone lost")
	}
	// Last-played dirty merge survives a reload triggered by B.
	a.TouchLastPlayed("alice", "Alice", 9999)
	if _, err := b.Ensure("Dave", 6000); err != nil {
		t.Fatal(err)
	}
	entry, ok := a.EntryOf("alice")
	if !ok || len(entry.Characters) == 0 || entry.Characters[0].LastPlayedAt != 9999 {
		t.Fatalf("last-played lost: %+v", entry)
	}
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	entry, _ = b.EntryOf("alice")
	if entry.Characters[0].LastPlayedAt != 9999 {
		t.Fatalf("last-played not flushed to b: %+v", entry)
	}
}

func TestSharedDisplayNamesAndPunishment(t *testing.T) {
	dir := t.TempDir()
	dnPath := filepath.Join(dir, "display-names.json")
	a, err := LoadDisplayNames(dnPath)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadDisplayNames(dnPath)
	if err != nil {
		t.Fatal(err)
	}
	a.EnableShared()
	b.EnableShared()
	now := time.UnixMilli(100000)
	if err := a.Set("alice", "AliceTheGreat", now, 1000); err != nil {
		t.Fatal(err)
	}
	if got := b.NameOf("alice"); got != "AliceTheGreat" {
		t.Fatalf("b name = %q", got)
	}
	if err := b.Set("bob", "BobTheBold", now, 1000); err != nil {
		t.Fatal(err)
	}
	if got := a.NameOf("alice"); got != "AliceTheGreat" {
		t.Fatalf("alice display clobbered: %q", got)
	}

	pa, err := LoadPunishment(dir)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := LoadPunishment(dir)
	if err != nil {
		t.Fatal(err)
	}
	pa.EnableShared()
	pb.EnableShared()
	if err := pa.Ban("mallory"); err != nil {
		t.Fatal(err)
	}
	if !pb.Banned("mallory") {
		t.Fatal("ban not visible cross-process")
	}
}
