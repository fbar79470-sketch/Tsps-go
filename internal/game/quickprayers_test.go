package game

import (
	"testing"
)

// Phase 77 Quick Prayers tests, grounded in QuickPrayers.ts
// and PrayerHandler.ts (bookPrayer 46-48, canUse 320-399,
// deactivatePrayer checkActive 418, deactivatePrayers
// 435-436).

func qpPlayer(t *testing.T) (*Player, *fakeSession) {
	t.Helper()
	p, fs := combatTestPlayer(t, "qp", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 99, SkillDefence: 99})
	return p, fs
}

func selectedIDs(p *Player) []int {
	var ids []int
	for id, on := range QuickPrayerSelection(p) {
		if on {
			ids = append(ids, id)
		}
	}
	return ids
}

func TestQuickPrayerSelectionConflicts(t *testing.T) {
	p, fs := qpPlayer(t)
	s := quickPrayerStateFor(p)

	// Select Steel Skin (mask slot 9), then Thick Skin
	// (slot 0): the defence conflict clears Steel Skin.
	if !HandleQuickPrayerWidgetAction(p, 77, 4, 1, 9, true) {
		t.Fatal("setup slot click not claimed")
	}
	if got := selectedIDs(p); len(got) != 1 || got[0] != PrayerSteelSkin {
		t.Fatalf("selection = %v, want [SteelSkin]", got)
	}
	// Mask: Steel Skin slot 9 -> bit 9.
	found := false
	for _, vb := range fs.varbits {
		if vb == [2]int{4102, 1 << 9} {
			found = true
		}
	}
	if !found {
		t.Errorf("varbits = %v, want a [4102 512] selection mask", fs.varbits)
	}
	HandleQuickPrayerWidgetAction(p, 77, 4, 1, 0, true)
	if got := selectedIDs(p); len(got) != 1 || got[0] != PrayerThickSkin {
		t.Errorf("selection after Thick Skin = %v, want [ThickSkin] only", got)
	}
	// Toggle the same slot off.
	HandleQuickPrayerWidgetAction(p, 77, 4, 1, 0, true)
	if got := selectedIDs(p); len(got) != 0 {
		t.Errorf("selection after toggle off = %v, want empty", got)
	}
	// Piety clears defence/strength/attack/ranged/magic
	// selections; Protect from Melee (overhead) survives.
	s.toggleSelection(p, PrayerUltimateStrength)
	s.toggleSelection(p, PrayerEagleEye) // clears strength too
	s.toggleSelection(p, PrayerProtectFromMelee)
	s.toggleSelection(p, PrayerPiety)
	got := selectedIDs(p)
	if len(got) != 2 || got[0] != PrayerProtectFromMelee || got[1] != PrayerPiety {
		t.Errorf("selection = %v, want [ProtectFromMelee Piety]", got)
	}
	// Unknown setup slot falls through unclaimed.
	if HandleQuickPrayerWidgetAction(p, 77, 4, 1, 99, true) {
		t.Error("unknown setup slot claimed, want fallthrough")
	}
	// No slot: unclaimed.
	if HandleQuickPrayerWidgetAction(p, 77, 4, 1, -1, false) {
		t.Error("slotless setup click claimed, want fallthrough")
	}
}

func TestQuickPrayerSelectionRefusedByLevel(t *testing.T) {
	p, fs := combatTestPlayer(t, "qp-low", 3000, 3000)
	setPlayerLevels(p, map[int]int{SkillPrayer: 10, SkillDefence: 99})
	// Piety (slot 26) at 10 Prayer: refusal message + glow
	// varbit 0, nothing selected.
	HandleQuickPrayerWidgetAction(p, 77, 4, 1, 26, true)
	if got := selectedIDs(p); len(got) != 0 {
		t.Errorf("selection = %v, want empty after refusal", got)
	}
	if len(fs.messages) != 1 || fs.messages[0] != "You need a Prayer level of at least 70 to use Piety." {
		t.Errorf("messages = %v, want the Piety level refusal", fs.messages)
	}
	found := false
	for _, vb := range fs.varbits {
		if vb == [2]int{PrayerConfigID(PrayerPiety), 0} {
			found = true
		}
	}
	if !found {
		t.Errorf("varbits = %v, want Piety glow-off", fs.varbits)
	}
}

func TestQuickPrayerTogglePreset(t *testing.T) {
	p, fs := qpPlayer(t)
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerPiety)
	s.toggleSelection(p, PrayerProtectFromMelee)
	fs.varbits = nil

	// Prayer-book quick button turns the preset on.
	if !HandleQuickPrayerWidgetAction(p, 541, 4, 1, -1, false) {
		t.Fatal("quick button not claimed")
	}
	if !QuickPrayersEnabled(p) {
		t.Error("preset not enabled after toggle on")
	}
	if !PrayerActive(&p.Mobile, PrayerPiety) || !PrayerActive(&p.Mobile, PrayerProtectFromMelee) {
		t.Error("preset prayers not active")
	}
	// 4101 carries the selected mask: Piety slot 26, Protect
	// from Melee slot 14.
	wantMask := (1 << 26) | (1 << 14)
	foundMask, foundState := false, false
	for _, vb := range fs.varbits {
		if vb == [2]int{4101, wantMask} {
			foundMask = true
		}
		if vb == [2]int{4103, 1} {
			foundState = true
		}
	}
	if !foundMask || !foundState {
		t.Errorf("varbits = %v, want [4101 %d] and [4103 1]", fs.varbits, wantMask)
	}

	// Toggle off: prayers deactivate, 4101 clears, state off.
	fs.varbits = nil
	HandleQuickPrayerWidgetAction(p, 541, 4, 1, -1, false)
	if QuickPrayersEnabled(p) {
		t.Error("preset still enabled after toggle off")
	}
	if PrayerActive(&p.Mobile, PrayerPiety) || PrayerActive(&p.Mobile, PrayerProtectFromMelee) {
		t.Error("preset prayers still active after toggle off")
	}
	foundMask, foundState = false, false
	for _, vb := range fs.varbits {
		if vb == [2]int{4101, 0} {
			foundMask = true
		}
		if vb == [2]int{4103, 0} {
			foundState = true
		}
	}
	if !foundMask || !foundState {
		t.Errorf("varbits = %v, want [4101 0] and [4103 0]", fs.varbits)
	}
}

func TestQuickPrayerToggleEmptyAndNoPoints(t *testing.T) {
	p, fs := qpPlayer(t)
	HandleQuickPrayerWidgetAction(p, 541, 4, 1, -1, false)
	if len(fs.messages) != 1 || fs.messages[0] != "You have not setup any quick-prayers yet." {
		t.Errorf("messages = %v, want the empty-preset line", fs.messages)
	}
	if QuickPrayersEnabled(p) {
		t.Error("empty preset enabled")
	}
	// No prayer points: refused before anything, no state
	// send (TS returns early).
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerThickSkin)
	p.Skills().SetCurrentLevel(SkillPrayer, 0, false)
	fs.varbits, fs.messages = nil, nil
	HandleQuickPrayerWidgetAction(p, 541, 4, 1, -1, false)
	if len(fs.messages) != 1 || fs.messages[0] != "You don't have enough Prayer points." {
		t.Errorf("messages = %v, want the no-points line", fs.messages)
	}
	for _, vb := range fs.varbits {
		if vb[0] == 4103 {
			t.Errorf("varbits = %v, want no 4103 send on no-points refusal", fs.varbits)
		}
	}
}

func TestQuickPrayerToggleBlocked(t *testing.T) {
	p, fs := qpPlayer(t)
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerProtectFromMelee)
	// Prayer-block the protection prayers, then toggle: the
	// blocked refusal fires and nothing activates.
	p.GetCombat().StartPrayerBlock(100)
	fs.messages = nil
	HandleQuickPrayerWidgetAction(p, 541, 4, 1, -1, false)
	if QuickPrayersEnabled(p) || PrayerActive(&p.Mobile, PrayerProtectFromMelee) {
		t.Error("blocked preset activated")
	}
	if len(fs.messages) != 1 || fs.messages[0] != "You have been disabled and can no longer use protection prayers." {
		t.Errorf("messages = %v, want the prayer-block refusal", fs.messages)
	}
}

func TestQuickPrayerCheckActive(t *testing.T) {
	p, _ := qpPlayer(t)
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerPiety)
	s.toggleSelection(p, PrayerProtectFromMelee)
	s.toggleQuickPrayers(p)
	if !QuickPrayersEnabled(p) {
		t.Fatal("preset not enabled")
	}
	// Manually deactivating a preset prayer turns the preset
	// state off (checkActive).
	DeactivatePrayer(p, PrayerProtectFromMelee)
	if QuickPrayersEnabled(p) {
		t.Error("preset still enabled after manual deactivate")
	}
	// Re-enable, then activate a conflicting prayer: the
	// conflict reset checks and disables the preset.
	s.toggleQuickPrayers(p)
	if !QuickPrayersEnabled(p) {
		t.Fatal("preset not re-enabled")
	}
	ActivatePrayer(p, PrayerSteelSkin)
	if QuickPrayersEnabled(p) {
		t.Error("preset still enabled after conflicting activation displaced Piety")
	}
	// DeactivatePrayers (death/drain) clears the state too.
	s.toggleQuickPrayers(p)
	DeactivatePrayers(&p.Mobile)
	if QuickPrayersEnabled(p) {
		t.Error("preset still enabled after DeactivatePrayers")
	}
}

func TestQuickPrayerSetupOpenDone(t *testing.T) {
	p, fs := qpPlayer(t)
	SetPrayerOrbIDs([]int{(160 << 16) | 10})
	defer SetPrayerOrbIDs(nil)
	// Orb right-click opens setup: tab 5 mount 17200, tab
	// switch script 915, flags range on 77:4.
	if !HandleQuickPrayerWidgetAction(p, 160, 10, 2, -1, false) {
		t.Fatal("orb right-click not claimed")
	}
	if len(fs.tabInterfaces) != 1 || fs.tabInterfaces[0] != [2]int{5, 17200} {
		t.Errorf("tabInterfaces = %v, want [[5 17200]]", fs.tabInterfaces)
	}
	if len(fs.flagsRanges) != 1 || fs.flagsRanges[0] != [4]int{(77 << 16) | 4, 0, 28, 2} {
		t.Errorf("flagsRanges = %v, want [[77:4 0 28 2]]", fs.flagsRanges)
	}
	if len(fs.clientScripts) != 1 || fs.clientScripts[0][0] != 915 {
		t.Errorf("clientScripts = %v, want script 915", fs.clientScripts)
	}
	// Done restores the prayer book tab.
	if !HandleQuickPrayerWidgetAction(p, 77, 5, 1, -1, false) {
		t.Fatal("done click not claimed")
	}
	if got := fs.tabInterfaces[len(fs.tabInterfaces)-1]; got != [2]int{5, 5608} {
		t.Errorf("last tabInterface = %v, want [5 5608]", got)
	}
	// Orb left-click toggles (empty preset message).
	HandleQuickPrayerWidgetAction(p, 160, 10, 1, -1, false)
	if len(fs.messages) == 0 || fs.messages[len(fs.messages)-1] != "You have not setup any quick-prayers yet." {
		t.Errorf("messages = %v, want empty-preset line from orb toggle", fs.messages)
	}
}

func TestQuickPrayerSetFromActive(t *testing.T) {
	p, _ := qpPlayer(t)
	ActivatePrayer(p, PrayerSteelSkin)
	ActivatePrayer(p, PrayerProtectFromMagic)
	// Right-click the quick button: selection := active set.
	HandleQuickPrayerWidgetAction(p, 541, 4, 2, -1, false)
	got := selectedIDs(p)
	if len(got) != 2 || got[0] != PrayerSteelSkin || got[1] != PrayerProtectFromMagic {
		t.Errorf("selection = %v, want [SteelSkin ProtectFromMagic]", got)
	}
	if QuickPrayersEnabled(p) {
		t.Error("set-from-active enabled the preset, want disabled")
	}
}

func TestQuickPrayerBookPrayerZeal(t *testing.T) {
	p, _ := qpPlayer(t)
	if got := BookPrayer(p, PrayerPiety); got != PrayerPiety {
		t.Errorf("BookPrayer(Piety) = %d, want Piety", got)
	}
	p.SetAttribute("prayer:zeal-unlocked", true)
	if got := BookPrayer(p, PrayerPiety); got != PrayerZeal {
		t.Errorf("BookPrayer(Piety) with zeal unlocked = %d, want Zeal", got)
	}
	if got := BookPrayer(p, PrayerRigour); got != PrayerRigour {
		t.Errorf("BookPrayer(Rigour) = %d, want Rigour", got)
	}
	// Preset with Piety selected activates Zeal; checkActive
	// compares against the book-mapped set, so it stays on.
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerPiety)
	s.toggleQuickPrayers(p)
	if !PrayerActive(&p.Mobile, PrayerZeal) || PrayerActive(&p.Mobile, PrayerPiety) {
		t.Error("zeal preset did not activate Zeal in Piety's place")
	}
	if !QuickPrayersEnabled(p) {
		t.Error("zeal preset not enabled")
	}
}

func TestQuickPrayerSaveEntriesRoundTrip(t *testing.T) {
	p, _ := qpPlayer(t)
	s := quickPrayerStateFor(p)
	s.toggleSelection(p, PrayerPiety)
	s.toggleSelection(p, PrayerProtectFromMelee)
	entries := QuickPrayerSaveEntries(p)
	if len(entries) != PrayerCount {
		t.Fatalf("entries = %d, want %d", len(entries), PrayerCount)
	}
	piety := entries[PrayerPiety]
	if !piety.Selected || piety.ConfigID != 4129 || piety.PrayerID != PrayerPiety || piety.Name != "Piety" {
		t.Errorf("piety entry = %+v, want selected config 4129", piety)
	}
	if entries[PrayerThickSkin].Selected {
		t.Error("Thick Skin entry selected, want null slot")
	}
	// Hydration resolves by config id.
	if id, ok := PrayerForConfigID(4129); !ok || id != PrayerPiety {
		t.Errorf("PrayerForConfigID(4129) = (%d, %v), want Piety", id, ok)
	}
	if _, ok := PrayerForConfigID(999999); ok {
		t.Error("PrayerForConfigID(unknown) ok, want false")
	}
	// SetQuickPrayerSelection normalizes and disables.
	s.toggleQuickPrayers(p)
	SetQuickPrayerSelection(p, []bool{true})
	if QuickPrayersEnabled(p) {
		t.Error("SetQuickPrayerSelection left preset enabled")
	}
	if got := selectedIDs(p); len(got) != 1 || got[0] != PrayerThickSkin {
		t.Errorf("selection = %v, want [ThickSkin]", got)
	}
}

func TestQuickPrayerLegacyButtons(t *testing.T) {
	p, fs := qpPlayer(t)
	// Setup button opens; selection range acts only while
	// selecting and returns true; toggle/setup return false.
	if HandleQuickPrayerButton(p, 1506) {
		t.Error("setup button returned true, want false (TS)")
	}
	if !HandleQuickPrayerButton(p, 17202+PrayerSteelSkin) {
		t.Error("selection button returned false, want true")
	}
	if got := selectedIDs(p); len(got) != 1 || got[0] != PrayerSteelSkin {
		t.Errorf("selection = %v, want [SteelSkin]", got)
	}
	if HandleQuickPrayerButton(p, 17232) {
		t.Error("confirm button returned true, want false (TS)")
	}
	if got := fs.tabInterfaces[len(fs.tabInterfaces)-1]; got != [2]int{5, 5608} {
		t.Errorf("last tabInterface = %v, want [5 5608] after confirm", got)
	}
	if HandleQuickPrayerButton(p, 1500) {
		t.Error("toggle button returned true, want false (TS)")
	}
	if !PrayerActive(&p.Mobile, PrayerSteelSkin) {
		t.Error("legacy toggle did not activate the preset")
	}
}
