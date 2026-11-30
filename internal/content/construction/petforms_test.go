package construction

import (
	"testing"
)

func TestVarbitForMenagerieEnumUnknown(t *testing.T) {
	// An enum with no entry leaves the base object unchanged.
	if got := varbitForMenagerieEnum(999999); got != -1 {
		t.Errorf("varbitForMenagerieEnum unknown: got %d, want -1", got)
	}
}

func TestVarbitForMenagerieEnumNoTables(t *testing.T) {
	old := plugin.tables
	plugin.tables = nil
	t.Cleanup(func() { plugin.tables = old })
	// A known enum still resolves to -1 without tables.
	if got := varbitForMenagerieEnum(1686); got != -1 {
		t.Errorf("varbitForMenagerieEnum no tables: got %d, want -1", got)
	}
}

func TestMultiformTableSize(t *testing.T) {
	// The table is transcribed from PetForms: 30 entries.
	if got := len(multiformVarbitsByEnum); got != 30 {
		t.Errorf("multiformVarbitsByEnum: got %d entries, want 30", got)
	}
	// The two "mutliform" misspellings are preserved.
	if got := multiformVarbitsByEnum[2788]; got != "poh_menagerie_mutliform_phoenixpet" {
		t.Errorf("multiform phoenix: got %q, want the mutliform spelling", got)
	}
	if got := multiformVarbitsByEnum[2849]; got != "poh_menagerie_mutliform_farmingpet" {
		t.Errorf("multiform farming: got %q, want the mutliform spelling", got)
	}
}
