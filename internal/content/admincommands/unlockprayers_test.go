// ::unlockprayers tests (AdminCommands.plugin.js:
// 1645-1649): the argument mapping, the OWNER rights
// gate, and the end-to-end grant through PrayerUnlocks.
package admincommands

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func ownerRights(p *game.Player) int { return game.RightsOwner }

// unlockRecorder subscribes to prayer:unlock and
// records every payload.
type unlockRecorder struct {
	events []*prayerunlocks.UnlockPrayerRequest
}

func (r *unlockRecorder) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name: "UnlockRecorder",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent(prayerunlocks.UnlockEventName, func(payload any) {
				if ev, ok := payload.(*prayerunlocks.UnlockPrayerRequest); ok {
					r.events = append(r.events, ev)
				}
			})
		},
	}
}

// testUnlockRegistry builds a hub holding AdminCommands
// plus the recorder (and any extra plugins), loaded,
// with the registry seams installed.
func testUnlockRegistry(t *testing.T, rightsOf func(*game.Player) int, extra ...plugins.Plugin) (*game.CommandRegistry, *unlockRecorder) {
	t.Helper()
	recorder := &unlockRecorder{}
	all := append([]plugins.Plugin{Plugin, recorder.plugin()}, extra...)
	hub := plugins.NewHub(all, plugins.HubOptions{
		Logger:       log.New(io.Discard, "", 0),
		MembersWorld: true,
	})
	hub.Load()
	reg := hub.Commands()
	if reg == nil {
		t.Fatal("hub has no command registry after Load")
	}
	reg.SetMessenger(func(p *game.Player, msg string) { p.SendMessage(msg) })
	reg.SetRightsSource(rightsOf)
	return reg, recorder
}

func TestUnlockPrayersMapping(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"unlockprayers 0", game.PrayerPreserve},
		{"unlockprayers 1", game.PrayerRigour},
		{"unlockprayers 2", game.PrayerAugury},
		{"unlockprayers 1abc", game.PrayerRigour}, // JS parseInt stops at 'a'
		{"unlockprayers 01", game.PrayerRigour},
		{"unlockprayers", -1},     // missing argument
		{"unlockprayers 3", -1},   // out of range
		{"unlockprayers -1", -1},  // out of range
		{"unlockprayers abc", -1}, // unparsable
		{"unlockprayers 2 extra", game.PrayerAugury},
	}
	for _, tc := range cases {
		reg, recorder := testUnlockRegistry(t, ownerRights)
		p, session := testPlayer()
		if !reg.Execute(p, tc.raw) {
			t.Fatalf("Execute(%q) returned false", tc.raw)
		}
		// TS emits unconditionally (an invalid argument
		// emits an undefined prayer, Go's -1).
		if len(recorder.events) != 1 {
			t.Fatalf("Execute(%q): prayer:unlock emits = %d, want 1", tc.raw, len(recorder.events))
		}
		if recorder.events[0].Prayer != tc.want || recorder.events[0].Player != p {
			t.Errorf("Execute(%q): payload = %+v, want prayer %d for the player", tc.raw, recorder.events[0], tc.want)
		}
		if len(session.gameMessages) != 0 {
			t.Errorf("Execute(%q): messages = %q, want none (the command is silent)", tc.raw, session.gameMessages)
		}
	}
}

func TestUnlockPrayersRightsGate(t *testing.T) {
	// OWNER (3): an administrator (2) is denied, and
	// nothing emits.
	reg, recorder := testUnlockRegistry(t, adminRights)
	p, session := testPlayer()
	if !reg.Execute(p, "unlockprayers 1") {
		t.Fatal("Execute(unlockprayers 1) returned false for an administrator")
	}
	if len(session.gameMessages) != 1 || session.gameMessages[0] != "You do not have permission to use this command." {
		t.Fatalf("messages = %q; want the denial line", session.gameMessages)
	}
	if len(recorder.events) != 0 {
		t.Errorf("prayer:unlock emitted for a denied command: %v", recorder.events)
	}
	// No rights at all: also denied.
	reg, recorder = testUnlockRegistry(t, noRights)
	p, _ = testPlayer()
	if !reg.Execute(p, "unlockprayers 1") {
		t.Fatal("Execute(unlockprayers 1) returned false for a plain player")
	}
	if len(recorder.events) != 0 {
		t.Errorf("prayer:unlock emitted for a denied command: %v", recorder.events)
	}
}

func TestUnlockPrayersRegistered(t *testing.T) {
	reg, _ := testUnlockRegistry(t, ownerRights)
	owner, _ := testPlayer()
	found := false
	for _, cmd := range reg.RegisteredCommands(owner) {
		if cmd.Command == "unlockprayers" {
			found = true
			if cmd.Description != "Unlock prayer" {
				t.Fatalf("unlockprayers description = %q; want \"Unlock prayer\"", cmd.Description)
			}
		}
	}
	if !found {
		t.Fatalf("RegisteredCommands(owner) = %v; want unlockprayers listed", reg.RegisteredCommands(owner))
	}
	// The rights filter hides it below OWNER.
	reg.SetRightsSource(adminRights)
	for _, cmd := range reg.RegisteredCommands(owner) {
		if cmd.Command == "unlockprayers" {
			t.Fatalf("RegisteredCommands(administrator) = %v; want unlockprayers hidden", reg.RegisteredCommands(owner))
		}
	}
}

// varbitSession extends capturingSession with varbit
// recording for the end-to-end grant.
type varbitSession struct {
	capturingSession
	varbits map[int]int
}

func (s *varbitSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}

func TestUnlockPrayersGrantsThroughPrayerUnlocks(t *testing.T) {
	reg, _ := testUnlockRegistry(t, ownerRights, prayerunlocks.Plugin)
	p, _ := testPlayer()
	session := &varbitSession{}
	p.Session = session

	if !reg.Execute(p, "unlockprayers 1") {
		t.Fatal("Execute(unlockprayers 1) returned false")
	}
	if p.GetAttribute(prayerunlocks.RigourUnlockedAttribute) != true {
		t.Error("Rigour attribute not set by ::unlockprayers 1")
	}
	if session.varbits[5451] != 1 {
		t.Errorf("varbit 5451 = %d, want 1", session.varbits[5451])
	}
	if len(session.gameMessages) != 0 {
		t.Errorf("messages = %q, want none", session.gameMessages)
	}

	// An out-of-range argument grants nothing.
	if !reg.Execute(p, "unlockprayers 9") {
		t.Fatal("Execute(unlockprayers 9) returned false")
	}
	if p.GetAttribute(prayerunlocks.PreserveUnlockedAttribute) == true ||
		p.GetAttribute(prayerunlocks.AuguryUnlockedAttribute) == true {
		t.Error("::unlockprayers 9 granted a prayer")
	}
	// 0 and 2 grant Preserve and Augury.
	if !reg.Execute(p, "unlockprayers 0") || !reg.Execute(p, "unlockprayers 2") {
		t.Fatal("Execute(unlockprayers 0/2) returned false")
	}
	if p.GetAttribute(prayerunlocks.PreserveUnlockedAttribute) != true ||
		p.GetAttribute(prayerunlocks.AuguryUnlockedAttribute) != true {
		t.Error("::unlockprayers 0/2 did not grant Preserve/Augury")
	}
	if session.varbits[5453] != 1 || session.varbits[5452] != 1 {
		t.Errorf("varbits = %v, want 5453/5452 = 1", session.varbits)
	}
}
