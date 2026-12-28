// The A Kingdom Divided lock matrix (ArceuusQuestLock.plugin.js).
package arceuus

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// lockEvent builds a SpellDisabledEvent and runs the lock.
func lockEvent(a *arceuus, p *game.Player, book game.Spellbook, spellID int) *plugins.SpellDisabledEvent {
	ev := &plugins.SpellDisabledEvent{Player: p, Spellbook: book, SpellID: spellID}
	a.lockArceuusSpell(ev)
	return ev
}

func disabled(ev *plugins.SpellDisabledEvent) bool {
	return ev.Disabled != nil && *ev.Disabled
}

func TestAKDLockRefusesLockedSpells(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("akd")
	// Every Slice C self-cast is locked without the quest.
	for i := range arceuusSpells {
		ev := lockEvent(a, p, game.SpellbookArceuus, arceuusSpells[i].spellID)
		if !disabled(ev) {
			t.Errorf("%s not disabled by the AKD lock", arceuusSpells[i].name)
		}
	}
	if !hasMessage(sess, akdRefusal) {
		t.Errorf("refusal message missing; messages %v", sess.messages)
	}
}

func TestAKDLockOpenSet(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("akdopen")
	open := map[int]string{
		21826: "Ghostly Grasp",
		20398: "Inferior Demonbane",
		11997: "Basic Reanimation",
		2885:  "Adept Reanimation",
		6208:  "Expert Reanimation",
		6888:  "Master Reanimation",
		777:   "Resurrect Crops",
		778:   "Arceuus Library Teleport",
		779:   "Barrows Teleport",
	}
	a.spellNameResolver = func(spellID int) (string, bool) {
		name, ok := open[spellID]
		return name, ok
	}
	for id, name := range open {
		if ev := lockEvent(a, p, game.SpellbookArceuus, id); disabled(ev) {
			t.Errorf("%s (id %d) disabled; the open set must stay open", name, id)
		}
	}
	if hasMessage(sess, akdRefusal) {
		t.Error("refusal sent for an open spell")
	}
}

func TestAKDLockLifts(t *testing.T) {
	a, hooks := newTestArceuus(t)
	p, _ := newTestPlayer("akdlift")
	wardID := spellFor("ward of arceuus").spellID
	if ev := lockEvent(a, p, game.SpellbookArceuus, wardID); !disabled(ev) {
		t.Fatal("baseline: ward not locked")
	}
	// quest:is-complete lifts.
	hooks.questComplete = true
	if ev := lockEvent(a, p, game.SpellbookArceuus, wardID); disabled(ev) {
		t.Error("quest-complete did not lift the lock")
	}
	hooks.questComplete = false
	// magic:spell-unlocked lifts.
	hooks.unlocked = true
	if ev := lockEvent(a, p, game.SpellbookArceuus, wardID); disabled(ev) {
		t.Error("spell-unlocked did not lift the lock")
	}
	hooks.unlocked = false
	// The world's config switch lifts (through a fake Api
	// is out of reach here; questRequirementsOff reads the
	// api — cover it via the plugin config seam below).
}

func TestAKDLockConfigLift(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("akdconfig")
	// Install a hub whose plugin config lifts requirements.
	hub := plugins.NewHub([]plugins.Plugin{a.plugin()}, plugins.HubOptions{
		PluginConfig: map[string]any{"quests:equipment-requirements": false},
		MembersWorld: true,
	})
	hub.Load()
	if !a.questRequirementsOff() {
		t.Fatal("questRequirementsOff false with the config switch off")
	}
	wardID := spellFor("ward of arceuus").spellID
	if ev := lockEvent(a, p, game.SpellbookArceuus, wardID); disabled(ev) {
		t.Error("config lift did not open the lock")
	}
}

func TestAKDLockGuards(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, sess := newTestPlayer("akdguards")
	wardID := spellFor("ward of arceuus").spellID
	// Another book is untouched.
	if ev := lockEvent(a, p, game.SpellbookNormal, wardID); disabled(ev) {
		t.Error("Normal-book cast disabled")
	}
	if ev := lockEvent(a, p, game.SpellbookLunar, wardID); disabled(ev) {
		t.Error("Lunar-book cast disabled")
	}
	// Spell id 0 (the teleports) and negative ids pass.
	if ev := lockEvent(a, p, game.SpellbookArceuus, 0); disabled(ev) {
		t.Error("spell id 0 disabled")
	}
	if ev := lockEvent(a, p, game.SpellbookArceuus, -1); disabled(ev) {
		t.Error("spell id -1 disabled")
	}
	// An unresolved name does not lock (TS returns).
	if ev := lockEvent(a, p, game.SpellbookArceuus, 424242); disabled(ev) {
		t.Error("unresolved spell id disabled")
	}
	// No resolver at all: inert.
	a.spellNameResolver = nil
	if ev := lockEvent(a, p, game.SpellbookArceuus, wardID); disabled(ev) {
		t.Error("disabled with no resolver installed")
	}
	if hasMessage(sess, akdRefusal) {
		t.Error("refusal sent by a guard case")
	}
	// A nil event and a player-less event are safe.
	a.lockArceuusSpell(nil)
	a.lockArceuusSpell(&plugins.SpellDisabledEvent{Spellbook: game.SpellbookArceuus, SpellID: wardID})
}

func TestAKDLockNameNormalization(t *testing.T) {
	a, _ := newTestArceuus(t)
	p, _ := newTestPlayer("akdname")
	a.spellNameResolver = func(spellID int) (string, bool) {
		switch spellID {
		case 1:
			return "  Ghostly Grasp  ", true // trimmed + lowercased before the open check
		case 2:
			return "Skeletal Grasp", true // locked combat spell
		case 3:
			return "Ape Atoll Teleport", true // teleport suffix
		}
		return "", false
	}
	if ev := lockEvent(a, p, game.SpellbookArceuus, 1); disabled(ev) {
		t.Error("Ghostly Grasp disabled despite normalization")
	}
	if ev := lockEvent(a, p, game.SpellbookArceuus, 2); !disabled(ev) {
		t.Error("Skeletal Grasp not disabled")
	}
	if ev := lockEvent(a, p, game.SpellbookArceuus, 3); disabled(ev) {
		t.Error("Ape Atoll Teleport disabled despite the suffix rule")
	}
}
