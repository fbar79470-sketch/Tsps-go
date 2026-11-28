package game

import (
	"testing"
)

// Phase 52 prayer interface tests: CanUsePrayer gates, varbit
// glow sends, the prayer:activated event, and the button/config
// lookups in combat_prayer.go, grounded in PrayerHandler.ts
// (canUse 320-399, activatePrayer 285-294, deactivatePrayer
// 401-418, syncUpgrade 85-89, UPGRADES 59-65, PrayerData
// 600-630). Fixtures only: combatTestPlayer, setPlayerLevels,
// and fakeSession come from combat_test_helpers_test.go /
// fake_session_test.go. Sounds are not asserted here: the
// fake session implements no SoundSender, so sends drop —
// the sound ids themselves are pinned by TestPrayerSoundIDs.

func TestCanUsePrayerLevelGates(t *testing.T) {
	p, _ := combatTestPlayer(t, "gate", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 69, SkillDefence: 69})

	// Piety needs 70 Prayer.
	if ok, refusal := CanUsePrayer(p, PrayerPiety); ok || refusal != "You need a Prayer level of at least 70 to use Piety." {
		t.Errorf("CanUsePrayer(Piety) at 69 Prayer = (%v, %q), want (false, level message)", ok, refusal)
	}
	// Thick Skin at 69 Prayer passes.
	if ok, refusal := CanUsePrayer(p, PrayerThickSkin); !ok || refusal != "" {
		t.Errorf("CanUsePrayer(Thick Skin) at 69 Prayer = (%v, %q), want (true, \"\")", ok, refusal)
	}
	// Piety at 70 Prayer but 69 Defence: the Defence gate.
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 69})
	if ok, refusal := CanUsePrayer(p, PrayerPiety); ok || refusal != "You need a Defence level of at least 70 to use Piety." {
		t.Errorf("CanUsePrayer(Piety) at 69 Defence = (%v, %q), want (false, Defence message)", ok, refusal)
	}
	// Rigour and Augury share the Defence 70 gate with the
	// "that prayer" wording.
	if ok, refusal := CanUsePrayer(p, PrayerRigour); ok || refusal != "You need a Defence level of at least 70 to use that prayer." {
		t.Errorf("CanUsePrayer(Rigour) at 69 Defence = (%v, %q), want (false, that-prayer message)", ok, refusal)
	}
	if ok, refusal := CanUsePrayer(p, PrayerAugury); ok || refusal != "You need a Defence level of at least 70 to use that prayer." {
		t.Errorf("CanUsePrayer(Augury) at 69 Defence = (%v, %q), want (false, that-prayer message)", ok, refusal)
	}
	// Chivalry needs Defence 65.
	if ok, refusal := CanUsePrayer(p, PrayerChivalry); !ok || refusal != "" {
		t.Errorf("CanUsePrayer(Chivalry) at 69 Defence = (%v, %q), want (true, \"\") — 69 clears 65", ok, refusal)
	}
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 64})
	if ok, refusal := CanUsePrayer(p, PrayerChivalry); ok || refusal != "You need a Defence level of at least 65 to use Chivalry." {
		t.Errorf("CanUsePrayer(Chivalry) at 64 Defence = (%v, %q), want (false, Defence message)", ok, refusal)
	}
	// Nil player / out-of-range prayer: refused, no message.
	if ok, _ := CanUsePrayer(nil, PrayerPiety); ok {
		t.Error("CanUsePrayer(nil) = true, want false")
	}
	if ok, _ := CanUsePrayer(p, PrayerCount); ok {
		t.Error("CanUsePrayer(out of range) = true, want false")
	}
}

func TestCanUsePrayerUpgrades(t *testing.T) {
	p, _ := combatTestPlayer(t, "upgrade", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 61, SkillDefence: 99})
	// Unlearnt upgrade: no upgrade gate — Eagle Eye at 61
	// Prayer passes (44 required, upgrade not learnt).
	if ok, _ := CanUsePrayer(p, PrayerEagleEye); !ok {
		t.Error("CanUsePrayer(Eagle Eye) with unlearnt Deadeye = false, want true")
	}
	// Learnt Deadeye needs 62 Prayer.
	p.SetAttribute("prayer:deadeye-unlocked", true)
	if ok, refusal := CanUsePrayer(p, PrayerEagleEye); ok || refusal != "You need a Prayer level of at least 62 to use Deadeye." {
		t.Errorf("CanUsePrayer(Eagle Eye) with Deadeye at 61 Prayer = (%v, %q), want (false, Deadeye message)", ok, refusal)
	}
	setPlayerLevels(p, map[int]int{SkillPrayer: 62, SkillDefence: 99})
	if ok, _ := CanUsePrayer(p, PrayerEagleEye); !ok {
		t.Error("CanUsePrayer(Eagle Eye) with Deadeye at 62 Prayer = false, want true")
	}
	// Learnt Mystic Vigour needs 63 Prayer.
	p.SetAttribute("prayer:mystic-vigour-unlocked", true)
	setPlayerLevels(p, map[int]int{SkillPrayer: 62, SkillDefence: 99})
	if ok, refusal := CanUsePrayer(p, PrayerMysticMight); ok || refusal != "You need a Prayer level of at least 63 to use Mystic Vigour." {
		t.Errorf("CanUsePrayer(Mystic Might) with Mystic Vigour at 62 Prayer = (%v, %q), want (false, Mystic Vigour message)", ok, refusal)
	}
}

func TestCanUsePrayerProtectItemRedSkull(t *testing.T) {
	p, _ := combatTestPlayer(t, "skull", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	// Unskulled: Protect Item passes.
	if ok, _ := CanUsePrayer(p, PrayerProtectItem); !ok {
		t.Error("CanUsePrayer(Protect Item) unskulled = false, want true")
	}
	// White skull: passes (only red skulls refuse).
	p.SetSkullTimer(600)
	p.SetSkullType(SkullTypeWhite)
	if ok, _ := CanUsePrayer(p, PrayerProtectItem); !ok {
		t.Error("CanUsePrayer(Protect Item) white-skulled = false, want true")
	}
	// Red skull: refused, with NO message (the statement
	// dialogue is commented out in TS, PrayerHandler.ts:379).
	p.SetSkullType(SkullTypeRed)
	if ok, refusal := CanUsePrayer(p, PrayerProtectItem); ok || refusal != "" {
		t.Errorf("CanUsePrayer(Protect Item) red-skulled = (%v, %q), want (false, \"\")", ok, refusal)
	}
}

func TestPrayerVarbitGlow(t *testing.T) {
	p, fs := combatTestPlayer(t, "glow", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	varbits := func() [][2]int { return fs.varbits }

	if !ActivatePrayer(p, PrayerThickSkin) {
		t.Fatal("Thick Skin activation failed")
	}
	if got := varbits(); len(got) != 1 || got[0] != [2]int{4104, 1} {
		t.Errorf("varbits after Thick Skin activation = %v, want [[4104 1]]", got)
	}
	// Conflict reset: Rock Skin lights its glow and puts
	// Thick Skin's out (silently — no sound assertion).
	fs.varbits = nil
	if !ActivatePrayer(p, PrayerRockSkin) {
		t.Fatal("Rock Skin activation failed")
	}
	if got := varbits(); len(got) != 2 || got[0] != [2]int{4104, 0} || got[1] != [2]int{4107, 1} {
		t.Errorf("varbits after Rock Skin activation = %v, want [[4104 0] [4107 1]]", got)
	}
	// Deactivation sends the glow off.
	fs.varbits = nil
	DeactivatePrayer(p, PrayerRockSkin)
	if got := varbits(); len(got) != 1 || got[0] != [2]int{4107, 0} {
		t.Errorf("varbits after Rock Skin deactivation = %v, want [[4107 0]]", got)
	}
	// Deactivating an inactive prayer is a no-op: no varbit.
	fs.varbits = nil
	DeactivatePrayer(p, PrayerRockSkin)
	if len(varbits()) != 0 {
		t.Errorf("varbits after inactive deactivation = %v, want none", varbits())
	}
	// No-points activation: glow off, message, no activation.
	p.Skills().SetCurrentLevel(SkillPrayer, 0, false)
	fs.varbits = nil
	fs.messages = nil
	if ActivatePrayer(p, PrayerThickSkin) {
		t.Error("activation with 0 Prayer points succeeded, want failure")
	}
	if got := varbits(); len(got) != 1 || got[0] != [2]int{4104, 0} {
		t.Errorf("varbits after no-points activation = %v, want [[4104 0]]", got)
	}
	if len(fs.messages) == 0 || fs.messages[0] != "You do not have enough Prayer points." {
		t.Errorf("messages = %v, want the no-points message", fs.messages)
	}
}

func TestPrayerUpgradeGlow(t *testing.T) {
	p, fs := combatTestPlayer(t, "upglow", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	p.SetAttribute("prayer:deadeye-unlocked", true)
	if !ActivatePrayer(p, PrayerEagleEye) {
		t.Fatal("Eagle Eye activation failed")
	}
	if got := fs.varbits; len(got) != 2 || got[0] != [2]int{4126, 1} || got[1] != [2]int{16090, 1} {
		t.Errorf("varbits after Eagle Eye activation = %v, want [[4126 1] [16090 1]]", got)
	}
	fs.varbits = nil
	DeactivatePrayer(p, PrayerEagleEye)
	if got := fs.varbits; len(got) != 2 || got[0] != [2]int{4126, 0} || got[1] != [2]int{16090, 0} {
		t.Errorf("varbits after Eagle Eye deactivation = %v, want [[4126 0] [16090 0]]", got)
	}
	// Unlearnt upgrade: no upgrade varbit either way.
	p2, fs2 := combatTestPlayer(t, "upglow2", 3000, 3000)
	setPlayerLevels(p2, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	if !ActivatePrayer(p2, PrayerEagleEye) {
		t.Fatal("Eagle Eye activation failed")
	}
	if got := fs2.varbits; len(got) != 1 || got[0] != [2]int{4126, 1} {
		t.Errorf("varbits after Eagle Eye activation (unlearnt) = %v, want [[4126 1]]", got)
	}
}

func TestPrayerActivatedEvent(t *testing.T) {
	p, _ := combatTestPlayer(t, "event", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	var seenName string
	var seen *PrayerActivatedEvent
	p.EmitCustomEvent = func(name string, payload any) {
		seenName = name
		seen, _ = payload.(*PrayerActivatedEvent)
	}
	if !ActivatePrayer(p, PrayerProtectFromMelee) {
		t.Fatal("Protect from Melee activation failed")
	}
	if seenName != PrayerActivatedEventName {
		t.Errorf("event name = %q, want %q", seenName, PrayerActivatedEventName)
	}
	if seen == nil || seen.Player != p || seen.PrayerID != PrayerProtectFromMelee {
		t.Errorf("event = %+v, want player + prayer 18", seen)
	}
	// No sink installed: activation still succeeds.
	p2, _ := combatTestPlayer(t, "event2", 3000, 3000)
	setPlayerLevels(p2, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	p2.EmitCustomEvent = nil
	if !ActivatePrayer(p2, PrayerThickSkin) {
		t.Error("activation with no event sink failed, want success")
	}
}

func TestPrayerButtonAndConfigLookups(t *testing.T) {
	if prayer, ok := PrayerForButton(5623); !ok || prayer != PrayerProtectFromMelee {
		t.Errorf("PrayerForButton(5623) = (%d, %v), want (18, true)", prayer, ok)
	}
	if prayer, ok := PrayerForButton(5610); !ok || prayer != PrayerBurstOfStrength {
		t.Errorf("PrayerForButton(5610) = (%d, %v), want (1, true)", prayer, ok)
	}
	if _, ok := PrayerForButton(9999); ok {
		t.Error("PrayerForButton(9999) = true, want false (not a prayer button)")
	}
	if _, ok := PrayerForButton(-1); ok {
		t.Error("PrayerForButton(-1) = true, want false (Zeal has no button)")
	}
	if got := PrayerConfigID(PrayerPiety); got != 4129 {
		t.Errorf("PrayerConfigID(Piety) = %d, want 4129", got)
	}
	if got := PrayerConfigID(PrayerCount); got != -1 {
		t.Errorf("PrayerConfigID(out of range) = %d, want -1", got)
	}
}

func TestPrayerSoundIDs(t *testing.T) {
	// PRAYER_INSUFFICIENT / PRAYER_TURN_OFF (TS Sound enum,
	// Sound.ts:225,235) already exist in Go sounds.go — no
	// addition needed. Pin the ids so a renumber is caught.
	if got := SoundPrayerInsufficient.ID(); got != 447 {
		t.Errorf("SoundPrayerInsufficient id = %d, want 447", got)
	}
	if got := SoundPrayerTurnOff.ID(); got != 2663 {
		t.Errorf("SoundPrayerTurnOff id = %d, want 2663", got)
	}
}
