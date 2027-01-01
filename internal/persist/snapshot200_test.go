package persist

import "testing"

// Phase 200: ListSnapshots/RestoreSnapshot + PBKDF2 core.

func TestSQLiteSnapshots200(t *testing.T) {
	store := openSQLiteTestStore(t)
	save := validTestSave("Snap Shot")
	save.RunEnergy = 10
	if err := store.Save(save, "logout"); err != nil {
		t.Fatal(err)
	}
	save.RunEnergy = 90
	if err := store.Save(save, "autosave"); err != nil {
		t.Fatal(err)
	}
	snapshots, err := store.ListSnapshots("Snap Shot", 15, ProfileMain)
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("snapshots = %v, %v", snapshots, err)
	}
	if snapshots[0].Reason != "autosave" {
		t.Fatal("newest first")
	}
	oldest := snapshots[len(snapshots)-1]
	restored, err := store.RestoreSnapshot("Snap Shot", oldest.ID, ProfileMain)
	if err != nil || restored == nil || restored.ID != oldest.ID {
		t.Fatalf("restore = %v, %v", restored, err)
	}
	loaded, err := store.Load("Snap Shot", ProfileMain)
	if err != nil || loaded.RunEnergy != 10 {
		t.Fatalf("rolled back energy = %v, %v", loaded, err)
	}
	// Pre-rollback + rollback copies recorded.
	snapshots, _ = store.ListSnapshots("Snap Shot", 15, ProfileMain)
	reasons := map[string]bool{}
	for _, snap := range snapshots {
		reasons[snap.Reason] = true
	}
	// The pre-rollback copy dedupes against the newest
	// history copy (recordHistory hash check, upstream too),
	// since the current row equals the last autosave copy.
	if !reasons["rollback"] {
		t.Fatalf("history reasons = %v", reasons)
	}
	missing, err := store.RestoreSnapshot("Snap Shot", 999999, ProfileMain)
	if err != nil || missing != nil {
		t.Fatal("missing snapshot must be nil, nil")
	}
}

func TestPBKDF2Password200(t *testing.T) {
	hash, err := HashPasswordPBKDF2("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPasswordPBKDF2("hunter2", hash) {
		t.Fatal("correct password rejected")
	}
	if CheckPasswordPBKDF2("hunter3", hash) {
		t.Fatal("wrong password accepted")
	}
	if CheckPasswordPBKDF2("hunter2", "pbkdf2:junk") ||
		CheckPasswordPBKDF2("hunter2", "") {
		t.Fatal("malformed hash accepted")
	}
	if got := IndexedDbSaveFileName("Bob Smith", ProfileLeague); got != "league-bob_smith.json" {
		t.Fatalf("handoff name = %q", got)
	}
	if got := IndexedDbSaveFileName("Bob", ProfileMain); got != "bob.json" {
		t.Fatalf("handoff main name = %q", got)
	}
}
