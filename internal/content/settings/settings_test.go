package settings

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// fakeSender implements SessionPort + the plugin sender surface.
type fakeSender struct {
	open     bool
	varps    [][2]int
	varbits  [][2]int
	varpVals map[int]int
	scripts  []int
	mounts   [][3]int
	closes   []int
	flags    [][4]int
	packets  [][]byte
	removals int
}

func newFakeSender() *fakeSender                        { return &fakeSender{open: true, varpVals: map[int]int{}} }
func (s *fakeSender) SendPacket(p []byte)               { s.packets = append(s.packets, p) }
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) SendVarp(id, value int) {
	s.varps = append(s.varps, [2]int{id, value})
	s.varpVals[id] = value
}
func (s *fakeSender) SendVarbit(id, value int) { s.varbits = append(s.varbits, [2]int{id, value}) }
func (s *fakeSender) GetVarp(id int) int       { return s.varpVals[id] }
func (s *fakeSender) GetVarbit(id int) int {
	for i := len(s.varbits) - 1; i >= 0; i-- {
		if s.varbits[i][0] == id {
			return s.varbits[i][1]
		}
	}
	return 0
}
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
}
func (s *fakeSender) CloseSubInterface(target int) { s.closes = append(s.closes, target) }
func (s *fakeSender) SendInterfaceRemoval()        { s.removals++ }
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}

func newTestPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", game.Location{X: 3200, Y: 3200, Z: 0})
	sess := newFakeSender()
	p.Session = sess
	return p, sess
}

func click(p *game.Player, buttonID, slot int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: buttonID, Action: 1, Slot: slot, HasSlot: true,
	}
}

// seedCatalog installs a synthetic catalog for handler tests.
func seedCatalog(t *testing.T) {
	t.Helper()
	catalogMu.Lock()
	old := catalog
	catalog = &settingsCatalog{
		byCategory: map[int][]int{0: {1, 2, 44, 55, 56, 57, 58, 8, 12, 206, 468, 393, 394, 395, 87, 107, 16}},
		all:        []int{1, 2, 44, 55, 56, 57, 58, 8, 12, 206, 468, 393, 394, 395, 87, 107, 16},
		settings: map[int]catalogSetting{
			1:   {category: 0, typ: settingTypeToggle},
			2:   {category: 0, typ: settingTypeToggle},
			44:  {category: 0, typ: settingTypeDropdown, optionCount: 3},
			55:  {category: 0, typ: settingTypeDropdown, optionCount: 5},
			56:  {category: 0, typ: settingTypeDropdown, optionCount: 4},
			57:  {category: 0, typ: settingTypeToggle},
			58:  {category: 0, typ: settingTypeToggle},
			8:   {category: 0, typ: settingTypeToggle},
			12:  {category: 0, typ: settingTypeDropdown, optionCount: 5},
			206: {category: 0, typ: settingTypeToggle},
			468: {category: 0, typ: settingTypeToggle},
			393: {category: 0, typ: settingTypeToggle},
			394: {category: 0, typ: settingTypeToggle},
			395: {category: 0, typ: settingTypeToggle},
			87:  {category: 0, typ: settingTypeToggle},
			107: {category: 0, typ: settingTypeToggle},
			16:  {category: 0, typ: settingTypeDropdown, optionCount: 14},
		},
	}
	catalogMu.Unlock()
	t.Cleanup(func() {
		catalogMu.Lock()
		catalog = old
		catalogMu.Unlock()
	})
}

func TestRowsTranscribed(t *testing.T) {
	if len(settingRows) != 316 {
		t.Fatalf("rows = %d, want 316", len(settingRows))
	}
	if row, _ := rowFor(55); !row.hasVarp || row.varp != 1107 {
		t.Errorf("row 55 = %+v", row)
	}
	if row, _ := rowFor(44); len(row.options) != 3 {
		t.Errorf("row 44 options = %v", row.options)
	}
	if row, _ := rowFor(218); !row.hasVarbit || row.varbit != 13775 {
		t.Errorf("quest row 218 = %+v", row)
	}
}

func TestToggleAppliesPersistsAndScript(t *testing.T) {
	seedCatalog(t)
	p, sess := newTestPlayer()
	if !toggleSetting(p, 1) {
		t.Fatal("toggle row 1 not handled")
	}
	if savedSettings(p)["varbit:6374"] != 1 {
		t.Errorf("saved = %v", savedSettings(p))
	}
	if !toggleSetting(p, 1) || savedSettings(p)["varbit:6374"] != 0 {
		t.Errorf("second toggle saved = %v", savedSettings(p))
	}
	// Row 119 has a script; seed it.
	catalogMu.Lock()
	catalog.settings[119] = catalogSetting{typ: settingTypeToggle}
	catalogMu.Unlock()
	if !toggleSetting(p, 119) || len(sess.scripts) != 1 || sess.scripts[0] != 4586 {
		t.Errorf("scripts = %v", sess.scripts)
	}
	if toggleSetting(p, 9999) {
		t.Error("unknown row toggled")
	}
}

func TestChooseOptionDropdowns(t *testing.T) {
	seedCatalog(t)
	p, sess := newTestPlayer()
	// Attack options via side-panel slots (option = slot-1).
	if !chooseSettingOption(p, 55, 2) || !chooseSettingOption(p, 56, 0) {
		t.Fatal("attack options not handled")
	}
	if savedSettings(p)["varp:1107"] != 2 || savedSettings(p)["varp:1306"] != 0 {
		t.Errorf("saved = %v", savedSettings(p))
	}
	// Options-map row 44 sets both varbits.
	if !chooseSettingOption(p, 44, 1) {
		t.Fatal("row 44 not handled")
	}
	if savedSettings(p)["varbit:12274"] != 1 || savedSettings(p)["varbit:1627"] != 1 {
		t.Errorf("saved = %v", savedSettings(p))
	}
	if chooseSettingOption(p, 55, 5) || chooseSettingOption(p, 55, -1) {
		t.Error("out-of-range option handled")
	}
	_ = sess
}

func TestRestoreSettingsSavedAndDefaults(t *testing.T) {
	p, sess := newTestPlayer()
	p.SetAttribute(SettingsValuesAttribute, map[string]any{
		"varp:1107": float64(4), "varbit:6374": float64(1),
	})
	restoreSettings(p)
	found := map[[2]int]bool{}
	for _, v := range sess.varps {
		found[v] = true
	}
	if !found[[2]int{1107, 4}] {
		t.Errorf("varps = %v, want 1107=4 restored", sess.varps)
	}
	// Default row 2 (varbit 4609 default 1) sent; row 449 varp default.
	if sess.GetVarbit(4609) != 1 {
		t.Errorf("default varbit 4609 = %d", sess.GetVarbit(4609))
	}
	if !found[[2]int{4850, 1000}] {
		t.Errorf("varps missing default 4850=1000: %v", sess.varps)
	}
}

func TestRestoreMigrations(t *testing.T) {
	p, _ := newTestPlayer()
	p.SetAttribute(SettingsValuesAttribute, map[string]any{
		"varbit:13775": float64(1), "varbit:13113": float64(1), "varbit:6374": float64(1),
	})
	restoreSettings(p)
	saved := savedSettings(p)
	if _, ok := saved["varbit:13775"]; ok {
		t.Error("quest-list show value not migrated out")
	}
	if _, ok := saved["varbit:13113"]; ok {
		t.Error("gravestone confirm value not migrated out")
	}
	if saved["varbit:6374"] == nil {
		t.Error("unrelated saved value lost")
	}
}

func TestClickSettingRowAndCategory(t *testing.T) {
	seedCatalog(t)
	p, _ := newTestPlayer()
	p.SetAttribute(settingsViewAttribute, 0)
	if !clickSetting(click(p, allSettingsSettings, 0)) {
		t.Fatal("row click not handled")
	}
	if savedSettings(p)["varbit:6374"] != 1 {
		t.Errorf("saved = %v", savedSettings(p))
	}
	if clickSetting(click(p, allSettingsSettings, 999)) {
		t.Error("out-of-range row handled")
	}
}

func TestKeybinds(t *testing.T) {
	p, _ := newTestPlayer()
	syncPlayerKeybindings(p)
	if getKeybind(p, 4675) != 1 || getKeybind(p, 4678) != 13 || getEscCloses(p) != 1 {
		t.Errorf("defaults wrong: %d %d %d", getKeybind(p, 4675), getKeybind(p, 4678), getEscCloses(p))
	}
	// Binding F1 to Stats clears Combat.
	if !applyKeybind(p, 4676, 1) || getKeybind(p, 4675) != 0 || getKeybind(p, 4676) != 1 {
		t.Errorf("rebind failed: combat=%d stats=%d", getKeybind(p, 4675), getKeybind(p, 4676))
	}
	if applyKeybind(p, 4676, 14) || applyKeybind(p, 9999, 1) {
		t.Error("invalid keybind applied")
	}
	restoreDefaultKeybindings(p)
	if getKeybind(p, 4675) != 1 || getKeybind(p, 4676) != 2 {
		t.Error("restore defaults failed")
	}
	toggleEscCloses(p)
	if getEscCloses(p) != 0 {
		t.Error("esc toggle failed")
	}
}

func TestLayoutDropdown(t *testing.T) {
	p, sess := newTestPlayer()
	if !applyGameframeLayout(click(p, protocol.DisplaySettingsDropdownButtonsUID, 2)) {
		t.Fatal("layout slot 2 not handled")
	}
	if root, _ := attrInt(p.GetAttribute(clientLayoutAttribute)); root != 164 {
		t.Errorf("root = %d, want 164", root)
	}
	if len(sess.packets) == 0 {
		t.Error("no root/flags packets sent")
	}
	if applyGameframeLayout(click(p, protocol.DisplaySettingsDropdownButtonsUID, 9)) {
		t.Error("out-of-range layout handled")
	}
}

func TestVolumeMuteAndSliders(t *testing.T) {
	p, _ := newTestPlayer()
	p.SetAudioSettings(nil)
	// Slider release (zigzag varint 50 -> 100).
	e := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (116 << 16) | 109, ScriptTrigger: true,
		ArgsData: []byte{100}, // zigzag 50
	}
	if !releaseVolumeSlider(e) || p.GetAudioSettings()[168] != 50 {
		t.Errorf("music volume = %d, want 50", p.GetAudioSettings()[168])
	}
	// Mute music: saves 50 packed, volume 0; unmute restores.
	mute := click(p, (116<<16)|110, 0)
	if !toggleMute(mute) || p.GetAudioSettings()[168] != 0 || p.GetAudioSettings()[3109]&0xff != 50 {
		t.Errorf("mute failed: %v", p.GetAudioSettings())
	}
	if !toggleMute(mute) || p.GetAudioSettings()[168] != 50 {
		t.Errorf("unmute failed: %v", p.GetAudioSettings())
	}
}

func TestColourPickerAndReset(t *testing.T) {
	seedCatalog(t)
	p, sess := newTestPlayer()
	if !openColour(p, 87) {
		t.Fatal("colour open failed")
	}
	action := p.GetEnteredAmountAction()
	if action == nil || !action.AcceptsZero || !action.AcceptsNegative {
		t.Fatal("colour action not armed correctly")
	}
	action.Execute(0x123456)
	if savedSettings(p)["varp:2992"] != 0x123457 {
		t.Errorf("saved colour = %v", savedSettings(p))
	}
	// Reset row 107 clears opaque chat colours.
	p.SetAttribute(settingsViewAttribute, 0)
	row := 15 // index of 107 in seeded category
	if !clickSetting(click(p, allSettingsSettings, row)) {
		t.Fatal("reset row not handled")
	}
	if savedSettings(p)["varp:2992"] != 0 {
		t.Errorf("reset saved = %v", savedSettings(p))
	}
	_ = sess
}

func TestXpDropsToggleAndSetup(t *testing.T) {
	p, sess := newTestPlayer()
	e := &plugins.InterfaceActionClickEvent{Player: p, Action: 1, HasOpID: true, OpID: 1}
	if !clickXpDrops(e) || p.GetAttribute(xpDropsEnabledAttribute) != true {
		t.Fatal("xp drops enable failed")
	}
	if sess.GetVarbit(xpDropsEnabledVarbit) != 1 {
		t.Error("enabled varbit not sent")
	}
	saveXpDropsSetup(p, 1229, 5000)
	saveXpDropsSetup(p, xpDropsSetupStateVarp, 0xffffffff)
	p2, sess2 := newTestPlayer()
	p2.SetAttribute(xpDropsSetupAttribute, p.GetAttribute(xpDropsSetupAttribute))
	restoreXpDropsSetup(p2)
	if sess2.GetVarp(1229) != 5000 {
		t.Errorf("tracker varp restored = %d", sess2.GetVarp(1229))
	}
	if sess2.GetVarp(xpDropsSetupStateVarp) != xpDropsSetupStateMask {
		t.Errorf("state varp = %x", sess2.GetVarp(xpDropsSetupStateVarp))
	}
}

func TestMinimenuSpacing(t *testing.T) {
	p, sess := newTestPlayer()
	setMinimenuSpacing(p, 250)
	row, _ := rowFor(minimenuSpacingSetting)
	if savedSettings(p)[varKey(row)] != 100 {
		t.Errorf("spacing saved = %v", savedSettings(p))
	}
	if len(sess.scripts) != 1 || sess.scripts[0] != minimenuSpacingScript {
		t.Errorf("scripts = %v", sess.scripts)
	}
}

func TestOpenAllSettingsAndSearch(t *testing.T) {
	p, sess := newTestPlayer()
	if !openAllSettings(p) || p.GetInterfaceId() != allSettingsInterfaceID {
		t.Fatal("open all settings failed")
	}
	if len(sess.mounts) != 1 || len(sess.flags) != 3 {
		t.Errorf("mounts=%v flags=%v", sess.mounts, sess.flags)
	}
	startSettingsSearch(p)
	if sess.GetVarbit(floaterIsSearchingVarbit) != 1 {
		t.Error("search varbit not set")
	}
	endSettingsSearch(game.InterfaceClosedEvent{Player: p, InterfaceID: allSettingsInterfaceID})
	if sess.GetVarbit(floaterIsSearchingVarbit) != 0 {
		t.Error("search varbit not cleared on close")
	}
}
