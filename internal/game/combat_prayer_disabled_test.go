package game

import (
	"testing"
)

// Phase 64 prayer-gate tests: the onPrayerDisabled wiring
// in combat_prayer.go (CanUsePrayer precedence,
// ActivatePrayer direct-call refusal, chat vs messageBox
// delivery, the default message), the PrayerName /
// SyncPrayerUpgrade exports, and PlayerBusy, grounded in
// PrayerHandler.ts (canUse 320-399, messageBox 312-318,
// syncUpgrade 85-89) and PluginManager.ts
// (emitPrayerDisabled 1689-1695). Fixtures only:
// combatTestPlayer, setPlayerLevels, and fakeSession come
// from combat_test_helpers_test.go / fake_session_test.go.

// installPrayerDisabled installs a Hooks.PrayerDisabled
// answer for one test and restores the previous seam.
func installPrayerDisabled(t *testing.T, fn func(player *Player, prayer int) (bool, string, bool)) {
	t.Helper()
	prev := Hooks.PrayerDisabled
	Hooks.PrayerDisabled = fn
	t.Cleanup(func() { Hooks.PrayerDisabled = prev })
}

// prayerBoxSession is fakeSession plus the DialogueSender
// surface, so a statement dialogue's chatbox mount is
// observable next to the varbit/message records
// fakeSession already keeps. fakeSession's SendString
// satisfies the interface's SendString unchanged.
type prayerBoxSession struct {
	*fakeSession
	chatboxes []int
}

func (s *prayerBoxSession) SendChatboxInterface(groupID int, unclamp bool) {
	s.chatboxes = append(s.chatboxes, groupID)
}
func (s *prayerBoxSession) SendNpcHeadOnInterface(npcID, uid int) {}
func (s *prayerBoxSession) SendPlayerHeadOnInterface(uid int)     {}
func (s *prayerBoxSession) SendInterfaceAnimation(uid, anim int)  {}
func (s *prayerBoxSession) SendClientScript(scriptID int, args ...ClientScriptArg) {
}
func (s *prayerBoxSession) SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int) {
}
func (s *prayerBoxSession) SendItemOnInterfaces(uid, itemID, amount int) {}
func (s *prayerBoxSession) SendInterfaceScript(scriptID int)             {}
func (s *prayerBoxSession) SendInterfaceRemoval()                        {}
func (s *prayerBoxSession) IsChatboxInterface(groupID int) bool {
	return len(s.chatboxes) > 0 && s.chatboxes[len(s.chatboxes)-1] == groupID
}
func (s *prayerBoxSession) WithChatboxOwner(owner any, present func()) { present() }

// prayerBoxPlayer builds a registered player on a
// prayerBoxSession, for messageBox assertions.
func prayerBoxPlayer(t *testing.T, name string) (*Player, *prayerBoxSession) {
	t.Helper()
	p := NewPlayer(name, Location{X: 3000, Y: 3000, Z: 0})
	p.SetRegistered(true)
	s := &prayerBoxSession{fakeSession: newFakeSession()}
	p.Session = s
	p.GetCombat() // bind identity
	return p, s
}

func TestCanUsePrayerDisabledBeatsLevel(t *testing.T) {
	installPrayerDisabled(t, func(player *Player, prayer int) (bool, string, bool) {
		if prayer == PrayerRigour {
			return true, "You have not unlocked that prayer.", false
		}
		return false, "", false
	})
	p, _ := combatTestPlayer(t, "locked", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 1, SkillDefence: 1})

	// Disabled AND under-level: the lock message wins
	// (TS canUse consults the gate before the level
	// checks, PrayerHandler.ts:322-335).
	if ok, refusal := CanUsePrayer(p, PrayerRigour); ok || refusal != "You have not unlocked that prayer." {
		t.Errorf("CanUsePrayer(Rigour) locked at 1 Prayer = (%v, %q), want (false, lock message)", ok, refusal)
	}
	// Not disabled: the level message still answers.
	if ok, refusal := CanUsePrayer(p, PrayerPiety); ok || refusal != "You need a Prayer level of at least 70 to use Piety." {
		t.Errorf("CanUsePrayer(Piety) at 1 Prayer = (%v, %q), want (false, level message)", ok, refusal)
	}
	// The gate answers per prayer: Thick Skin passes.
	if ok, refusal := CanUsePrayer(p, PrayerThickSkin); !ok || refusal != "" {
		t.Errorf("CanUsePrayer(Thick Skin) = (%v, %q), want (true, \"\")", ok, refusal)
	}
}

func TestCanUsePrayerDisabledMessageBox(t *testing.T) {
	installPrayerDisabled(t, func(player *Player, prayer int) (bool, string, bool) {
		return true, "<col=000080>Redemption</col> is currently disabled here.", true
	})
	p, s := prayerBoxPlayer(t, "boxed")
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})

	// A messageBox refusal opens the statement dialogue
	// from CanUsePrayer and returns no chat message (the
	// widget branch then sends only the glow-off varbit).
	if ok, refusal := CanUsePrayer(p, PrayerRedemption); ok || refusal != "" {
		t.Errorf("CanUsePrayer(Redemption) boxed = (%v, %q), want (false, \"\")", ok, refusal)
	}
	if len(s.chatboxes) != 1 || s.chatboxes[0] != statementDialogueGroupID {
		t.Errorf("chatboxes = %v, want [%d] (the statement group)", s.chatboxes, statementDialogueGroupID)
	}
	if len(s.messages) != 0 {
		t.Errorf("messages = %v, want none (the box carries the text)", s.messages)
	}
	// The statement text went to the box component, and
	// the mesbox chat line rode along (sendBoxChatLine).
	wantUID := widgetUID(statementDialogueGroupID, 3)
	found := false
	for _, str := range s.strings {
		if str[0] == "<col=000080>Redemption</col> is currently disabled here." && str[1] == wantUID {
			found = true
		}
	}
	if !found {
		t.Errorf("strings = %v, want the statement text at uid %d", s.strings, wantUID)
	}
	if len(s.typedMessages) != 1 || s.typedMessages[0][0] != chatTypeMesbox {
		t.Errorf("typedMessages = %v, want one mesbox line", s.typedMessages)
	}
}

func TestActivatePrayerDisabledChatRefusal(t *testing.T) {
	installPrayerDisabled(t, func(player *Player, prayer int) (bool, string, bool) {
		if prayer == PrayerRigour {
			return true, "You have not unlocked that prayer.", false
		}
		return false, "", false
	})
	p, fs := combatTestPlayer(t, "direct", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})

	// A direct ActivatePrayer call (no CanUsePrayer first)
	// refuses: glow off, chat message, prayer stays off.
	if ActivatePrayer(p, PrayerRigour) {
		t.Fatal("ActivatePrayer(Rigour) succeeded while disabled, want refusal")
	}
	if PrayerActive(&p.Mobile, PrayerRigour) {
		t.Error("Rigour is active after a disabled refusal")
	}
	if got := fs.varbits; len(got) != 1 || got[0] != [2]int{5464, 0} {
		t.Errorf("varbits = %v, want [[5464 0]] (Rigour glow off)", got)
	}
	if len(fs.messages) != 1 || fs.messages[0] != "You have not unlocked that prayer." {
		t.Errorf("messages = %v, want the lock message", fs.messages)
	}
	// An undisabled prayer still activates through the gate.
	fs.varbits = nil
	fs.messages = nil
	if !ActivatePrayer(p, PrayerThickSkin) {
		t.Fatal("ActivatePrayer(Thick Skin) failed, want success")
	}
	if !PrayerActive(&p.Mobile, PrayerThickSkin) {
		t.Error("Thick Skin is not active after activation")
	}
}

func TestActivatePrayerDisabledMessageBoxRefusal(t *testing.T) {
	installPrayerDisabled(t, func(player *Player, prayer int) (bool, string, bool) {
		return true, "You cannot use that prayer here.", true
	})
	p, s := prayerBoxPlayer(t, "directbox")
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})

	if ActivatePrayer(p, PrayerPiety) {
		t.Fatal("ActivatePrayer(Piety) succeeded while disabled, want refusal")
	}
	if PrayerActive(&p.Mobile, PrayerPiety) {
		t.Error("Piety is active after a disabled refusal")
	}
	// Glow off first (TS order), then the statement box;
	// no plain chat message.
	if got := s.varbits; len(got) != 1 || got[0] != [2]int{4129, 0} {
		t.Errorf("varbits = %v, want [[4129 0]] (Piety glow off)", got)
	}
	if len(s.chatboxes) != 1 || s.chatboxes[0] != statementDialogueGroupID {
		t.Errorf("chatboxes = %v, want [%d]", s.chatboxes, statementDialogueGroupID)
	}
	if len(s.messages) != 0 {
		t.Errorf("messages = %v, want none", s.messages)
	}
}

func TestActivatePrayerDisabledDefaultMessage(t *testing.T) {
	// A hook that disables with an empty message: the
	// game gate defaults it (the emitPrayerDisabled
	// contract, PluginManager.ts:1693).
	installPrayerDisabled(t, func(player *Player, prayer int) (bool, string, bool) {
		return true, "", false
	})
	p, fs := combatTestPlayer(t, "bare", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	if ActivatePrayer(p, PrayerPreserve) {
		t.Fatal("ActivatePrayer(Preserve) succeeded while disabled, want refusal")
	}
	if len(fs.messages) != 1 || fs.messages[0] != "You cannot use that prayer here." {
		t.Errorf("messages = %v, want the default refusal", fs.messages)
	}
	if ok, refusal := CanUsePrayer(p, PrayerPreserve); ok || refusal != "You cannot use that prayer here." {
		t.Errorf("CanUsePrayer(Preserve) = (%v, %q), want (false, default refusal)", ok, refusal)
	}
}

func TestPrayerName(t *testing.T) {
	cases := map[int]string{
		PrayerThickSkin:        "Thick Skin",
		PrayerProtectFromMelee: "Protect from Melee",
		PrayerRigour:           "Rigour",
		PrayerZeal:             "Zeal",
	}
	for prayer, want := range cases {
		if got := PrayerName(prayer); got != want {
			t.Errorf("PrayerName(%d) = %q, want %q", prayer, got, want)
		}
	}
	if got := PrayerName(PrayerCount); got != "" {
		t.Errorf("PrayerName(out of range) = %q, want \"\"", got)
	}
	if got := PrayerName(-1); got != "" {
		t.Errorf("PrayerName(-1) = %q, want \"\"", got)
	}
}

func TestSyncPrayerUpgrade(t *testing.T) {
	p, fs := combatTestPlayer(t, "sync", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	p.SetAttribute("prayer:deadeye-unlocked", true)

	// Learnt but slot off: nothing sends (syncUpgrade
	// lights the varbit only over an active slot).
	SyncPrayerUpgrade(p, PrayerEagleEye)
	if len(fs.varbits) != 0 {
		t.Errorf("varbits after inactive sync = %v, want none", fs.varbits)
	}
	// Slot on: the upgrade varbit lights.
	if !ActivatePrayer(p, PrayerEagleEye) {
		t.Fatal("Eagle Eye activation failed")
	}
	fs.varbits = nil
	SyncPrayerUpgrade(p, PrayerEagleEye)
	if got := fs.varbits; len(got) != 1 || got[0] != [2]int{16090, 1} {
		t.Errorf("varbits after active sync = %v, want [[16090 1]]", got)
	}
	// A prayer with no upgrade row sends nothing.
	fs.varbits = nil
	SyncPrayerUpgrade(p, PrayerThickSkin)
	if len(fs.varbits) != 0 {
		t.Errorf("varbits after Thick Skin sync = %v, want none", fs.varbits)
	}

	// Unlearnt upgrade over an active slot: nothing sends.
	p2, fs2 := combatTestPlayer(t, "sync2", 3000, 3000)
	setPlayerLevels(p2, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	if !ActivatePrayer(p2, PrayerMysticMight) {
		t.Fatal("Mystic Might activation failed")
	}
	fs2.varbits = nil
	SyncPrayerUpgrade(p2, PrayerMysticMight)
	if len(fs2.varbits) != 0 {
		t.Errorf("varbits after unlearnt sync = %v, want none", fs2.varbits)
	}
	// Learnt Mystic Vigour over the active slot lights 16091.
	p2.SetAttribute("prayer:mystic-vigour-unlocked", true)
	SyncPrayerUpgrade(p2, PrayerMysticMight)
	if got := fs2.varbits; len(got) != 1 || got[0] != [2]int{16091, 1} {
		t.Errorf("varbits after Mystic Vigour sync = %v, want [[16091 1]]", got)
	}

	// A nil player is a no-op.
	SyncPrayerUpgrade(nil, PrayerEagleEye)
}

func TestPlayerBusy(t *testing.T) {
	if !PlayerBusy(nil) {
		t.Error("PlayerBusy(nil) = false, want true (fail closed)")
	}
	p, _ := combatTestPlayer(t, "idle", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillHitpoints: 99})
	if PlayerBusy(p) {
		t.Error("PlayerBusy(idle) = true, want false")
	}

	cases := map[string]func(p *Player){
		"interface open":  func(p *Player) { p.SetInterfaceId(1151) },
		"dead":            func(p *Player) { setPlayerLevels(p, map[int]int{SkillHitpoints: 0}) },
		"needs placement": func(p *Player) { p.NeedsPlacement = true },
		"teleporting":     func(p *Player) { p.SetTeleporting(true) },
		"modal status":    func(p *Player) { p.SetStatus(PlayerStatusBanking) },
		"force movement":  func(p *Player) { p.SetForceMovement(&ForceMovement{}) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			p, _ := combatTestPlayer(t, "busy", 3000, 3000)
			setPlayerLevels(p, map[int]int{SkillHitpoints: 99})
			setup(p)
			if !PlayerBusy(p) {
				t.Errorf("PlayerBusy with %s = false, want true", name)
			}
		})
	}
}
