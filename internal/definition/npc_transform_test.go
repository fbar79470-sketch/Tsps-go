package definition

import (
	"testing"
)

// NPC transform tests: Store.NPCForPlayer resolves the
// per-player variant (NPC.getCurrentDefinition /
// CacheDefinitions.resolveNpc), mirroring the loc
// multiloc tests in object_test.go. The Aubury shape from
// Phase 59 is the model: the spawned id is a nameless
// parent whose transforms select the form by varp 63, the
// Rune Mysteries stage.

// npcTransforms adds an opcode-106 transform block (the NPC
// twin of locTransforms' opcode-77 block for locs): varbit,
// varp, and the transform ids (the last entry is the
// default; -1 is encoded as 65535). The decoder appends a
// trailing -1 of its own.
func npcTransforms(varbit, varp int, ids ...int) func(*opStream) {
	return func(s *opStream) {
		s.op(106)
		if varbit < 0 {
			s.u16(65535)
		} else {
			s.u16(varbit)
		}
		if varp < 0 {
			s.u16(65535)
		} else {
			s.u16(varp)
		}
		s.u8(len(ids) - 1)
		for _, id := range ids {
			if id < 0 {
				s.u16(65535)
			} else {
				s.u16(id)
			}
		}
	}
}

func npcTransformSpec() fakeCacheSpec {
	return fakeCacheSpec{
		npcs: map[int][]byte{
			// Varp parent: form 1 at stage 0, form 2 at
			// stage 1; the default (last) transform is
			// the decoder's trailing -1, so an unset var
			// reader resolves to nothing.
			0: npcEntry("null", npcTransforms(-1, 63, 1, 2)),
			1: npcEntry("Form A", npcAction(0, "Talk-to")),
			2: npcEntry("Form B", npcAction(0, "Talk-to"), npcAction(1, "Teleport")),
			// Varbit parent: form 4 at 0, form 5 at 1.
			3: npcEntry("null", npcTransforms(7, -1, 4, 5)),
			4: npcEntry("Varbit A", npcAction(0, "Talk-to")),
			5: npcEntry("Varbit B", npcAction(0, "Talk-to"), npcAction(1, "Claim")),
			// First entry -1: stage 0 hides the NPC.
			6: npcEntry("null", npcTransforms(-1, 64, -1, 7)),
			7: npcEntry("Shown", npcAction(0, "Talk-to")),
			// Plain NPC, no transforms.
			8: npcEntry("Plain", npcAction(0, "Talk-to")),
		},
	}
}

func TestNPCForPlayer(t *testing.T) {
	store := loadNPCs(t, minimalFiles(), npcTransformSpec())

	// Varp 63 = 0 selects the first transform.
	if def, ok := store.NPCForPlayer(0, testVarReader{varps: map[int]int{63: 0}}); !ok || def.ID() != 1 || def.Name() != "Form A" {
		t.Errorf("varp 0: got %v, %v, want Form A (id 1)", ok, def)
	}
	// Varp 63 = 1 selects the second transform, with its
	// Teleport action.
	def, ok := store.NPCForPlayer(0, testVarReader{varps: map[int]int{63: 1}})
	if !ok || def.ID() != 2 || def.Name() != "Form B" {
		t.Fatalf("varp 1: got %v, %v, want Form B (id 2)", ok, def)
	}
	actions := def.Actions()
	if len(actions) < 2 || actions[1] != "Teleport" {
		t.Errorf("Form B actions: got %v, want Teleport at slot 1", actions)
	}
	// An out-of-range varp falls back to the default
	// transform, which is the decoder's trailing -1: no
	// NPC at all.
	if _, ok := store.NPCForPlayer(0, testVarReader{varps: map[int]int{63: 5}}); ok {
		t.Error("varp 5: want no NPC (default transform is -1)")
	}
	// A nil reader means "no vars set": same default.
	if _, ok := store.NPCForPlayer(0, nil); ok {
		t.Error("nil vars: want no NPC (default transform is -1)")
	}

	// Varbit parent: the varbit selects the form.
	if def, ok := store.NPCForPlayer(3, testVarReader{varbits: map[int]int{7: 0}}); !ok || def.ID() != 4 {
		t.Errorf("varbit 0: got %v, %v, want id 4", ok, def)
	}
	if def, ok := store.NPCForPlayer(3, testVarReader{varbits: map[int]int{7: 1}}); !ok || def.ID() != 5 {
		t.Errorf("varbit 1: got %v, %v, want id 5", ok, def)
	}

	// First entry -1: stage 0 hides the NPC, stage 1
	// shows it.
	if _, ok := store.NPCForPlayer(6, testVarReader{varps: map[int]int{64: 0}}); ok {
		t.Error("varp 64 = 0: want no NPC (first transform is -1)")
	}
	if def, ok := store.NPCForPlayer(6, testVarReader{varps: map[int]int{64: 1}}); !ok || def.ID() != 7 {
		t.Errorf("varp 64 = 1: got %v, %v, want id 7", ok, def)
	}

	// A plain NPC resolves to itself with any reader.
	if def, ok := store.NPCForPlayer(8, nil); !ok || def.ID() != 8 || def.Name() != "Plain" {
		t.Errorf("plain NPC: got %v, %v, want Plain (id 8)", ok, def)
	}
}
