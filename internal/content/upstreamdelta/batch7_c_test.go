package upstreamdelta

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch7c-prefixed) ---

const (
	batch7cTestLeechfin = 91001
	batch7cTestSac      = 91002
	batch7cTestVial     = 91003
	batch7cTestBlood    = 91004
	batch7cTestKnife    = 91005
	batch7cTestFletch   = 91006
)

type batch7cHarness struct {
	state     *batch7cState
	scheduled []func() bool
	emits     []string
	rands     []float64
	prompt    []any
	title     string
}

func batch7cNewHarness() *batch7cHarness {
	h := &batch7cHarness{}
	h.state = newBatch7cState()
	h.state.leechfinID = batch7cTestLeechfin
	h.state.sacID = batch7cTestSac
	h.state.vialID = batch7cTestVial
	h.state.bloodID = batch7cTestBlood
	h.state.knifeIDs = [2]int{batch7cTestKnife, batch7cTestFletch}
	h.state.scheduleFn = func(_ int, fn func() bool) bool {
		h.scheduled = append(h.scheduled, fn)
		return true
	}
	h.state.randFn = func() float64 {
		if len(h.rands) > 0 {
			v := h.rands[0]
			h.rands = h.rands[1:]
			return v
		}
		return 0.99
	}
	h.state.emit = func(name string, _ any) { h.emits = append(h.emits, name) }
	h.state.promptFn = func(_ *game.Player, title string, pairs ...any) bool {
		h.title = title
		h.prompt = pairs
		return true
	}
	return h
}

func (h *batch7cHarness) tick() {
	pending := h.scheduled
	h.scheduled = nil
	for _, fn := range pending {
		if !fn() {
			h.scheduled = append(h.scheduled, fn)
		}
	}
}

func batch7cGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func TestBatch7CMetadata(t *testing.T) {
	for _, c := range []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{LeechfinFishingPlugin, "LeechfinFishing", true},
		{CustomSpritesPlugin, "CustomSprites", false},
		{GroundItemsEditorPlugin, "GroundItemsEditor", false},
		{MapEditorCommandsPlugin, "MapEditorCommands", false},
		{AccountManagementPlugin, "AccountManagement", false},
	} {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want %s members=%v", c.plugin, c.name, c.members)
		}
	}
}

// --- LeechfinFishing ---

func TestBatch7CCutting(t *testing.T) {
	h := batch7cNewHarness()
	h.rands = []float64{0.1, 0.9, 0.2} // sac, none, sac
	p, _ := batch4cPlayer()
	batch7cGive(p, 0, batch7cTestKnife, 1)
	for slot := 1; slot <= 3; slot++ {
		batch7cGive(p, slot, batch7cTestLeechfin, 1)
	}
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch7cTestLeechfin,
		UsedWithItemID: batch7cTestKnife,
	}
	h.state.batch7cItemOnItem(event)
	if !event.Handled {
		t.Fatal("knife on leechfin not handled")
	}
	if len(h.emits) != 1 || h.emits[0] != "river-fishing:stop" {
		t.Fatalf("emits = %v, want river-fishing:stop", h.emits)
	}
	// First cut is immediate.
	if got := p.Inventory().GetAmount(batch7cTestLeechfin); got != 2 {
		t.Fatalf("leechfins after first cut = %d, want 2", got)
	}
	if got := p.Inventory().GetAmount(batch7cTestSac); got != 1 {
		t.Fatalf("sacs after first cut = %d, want 1", got)
	}
	h.tick()
	h.tick()
	if got := p.Inventory().GetAmount(batch7cTestLeechfin); got != 0 {
		t.Fatalf("leechfins after ticks = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(batch7cTestSac); got != 2 {
		t.Fatalf("sacs = %d, want 2", got)
	}
	if got := p.Skills().Experience(game.SkillCooking); got != 60 {
		t.Fatalf("cooking xp = %d, want 60", got)
	}
	// The task ends itself once none are left.
	h.tick()
	if len(h.scheduled) != 0 {
		t.Fatalf("scheduled = %d, want 0", len(h.scheduled))
	}
	// A non-knife pair falls through.
	other := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch7cTestLeechfin, UsedWithItemID: 995,
	}
	h.state.batch7cItemOnItem(other)
	if other.Handled {
		t.Fatal("leechfin on coins handled")
	}
	// Either order, fletching knife too.
	batch7cGive(p, 5, batch7cTestLeechfin, 1)
	reverse := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch7cTestFletch,
		UsedWithItemID: batch7cTestLeechfin,
	}
	h.state.batch7cItemOnItem(reverse)
	if !reverse.Handled || p.Inventory().Contains(batch7cTestLeechfin) {
		t.Fatal("fletching knife on leechfin did not cut")
	}
}

func TestBatch7CCuttingStops(t *testing.T) {
	h := batch7cNewHarness()
	p, _ := batch4cPlayer()
	for slot := 0; slot < 3; slot++ {
		batch7cGive(p, slot, batch7cTestLeechfin, 1)
	}
	h.state.batch7cStartCutting(p)
	// Walking away stops it before the next cut.
	p.SetLocation(game.Location{X: 3201, Y: 3200})
	h.tick()
	if got := p.Inventory().GetAmount(batch7cTestLeechfin); got != 2 {
		t.Fatalf("leechfins after walking = %d, want 2", got)
	}
	// Logout stops it too.
	p.SetLocation(game.Location{X: 3200, Y: 3200})
	h.state.batch7cStartCutting(p)
	h.state.batch7cStopCutting(p)
	h.tick()
	if got := p.Inventory().GetAmount(batch7cTestLeechfin); got != 1 {
		t.Fatalf("leechfins after logout stop = %d, want 1", got)
	}
}

func TestBatch7CSqueeze(t *testing.T) {
	h := batch7cNewHarness()
	p, sess := batch4cPlayer()
	// With a vial but too few sacs.
	batch7cGive(p, 0, batch7cTestVial, 1)
	batch7cGive(p, 1, batch7cTestSac, 49)
	h.state.batch7cSqueeze(p)
	if !sess.has(batch7cTooFew) {
		t.Fatalf("messages = %v, want too-few", sess.messages)
	}
	// 50 sacs + vial -> vial of blood.
	batch7cGive(p, 2, batch7cTestSac, 1)
	h.state.batch7cSqueeze(p)
	if p.Inventory().Contains(batch7cTestSac) ||
		p.Inventory().Contains(batch7cTestVial) ||
		p.Inventory().GetAmount(batch7cTestBlood) != 1 {
		t.Fatal("squeeze with vial did not make vial of blood")
	}
	// No vial: warning prompt; Yes spends one sac.
	batch7cGive(p, 3, batch7cTestSac, 1)
	batch7cGive(p, 4, batch7cTestSac, 1)
	h.state.batch7cSqueeze(p)
	if h.title != batch7cWarning || len(h.prompt) != 4 {
		t.Fatalf("prompt = %q %v, want warning with Yes/No", h.title, h.prompt)
	}
	yes := h.prompt[1].(plugins.PromptCallback)
	yes(p, 0, "Yes.")
	if got := p.Inventory().GetAmount(batch7cTestSac); got != 1 {
		t.Fatalf("sacs after floor squeeze = %d, want 1", got)
	}
	if !sess.has(batch7cFloorMessage) {
		t.Fatalf("messages = %v, want floor message", sess.messages)
	}
	// No: interface removal, sac kept.
	h.state.batch7cSqueeze(p)
	no := h.prompt[3].(plugins.PromptCallback)
	no(p, 1, "No.")
	if sess.removals != 1 || p.Inventory().GetAmount(batch7cTestSac) != 1 {
		t.Fatalf("removals = %d sacs = %d, want 1/1",
			sess.removals, p.Inventory().GetAmount(batch7cTestSac))
	}
}

// --- CustomSprites / ClientArtwork ---

func batch7cBannerPNG() string {
	raw := make([]byte, 64)
	copy(raw, batch7cPNGSignature)
	copy(raw[12:], "IHDR")
	binary.BigEndian.PutUint32(raw[16:], 699)
	binary.BigEndian.PutUint32(raw[20:], 191)
	copy(raw[len(raw)-8:], "IEND")
	return base64.StdEncoding.EncodeToString(raw)
}

func batch7cBackgroundJPEG(width, height int) string {
	raw := []byte{0xff, 0xd8, 0xff, 0xc0, 0x00, 0x11, 0x08,
		byte(height >> 8), byte(height), byte(width >> 8), byte(width),
		0x03, 0x01, 0x22, 0x00, 0x02, 0x11, 0x01, 0x03, 0x11, 0x01,
		0xff, 0xd9}
	return base64.StdEncoding.EncodeToString(raw)
}

func batch7cWriteFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func batch7cWriteArtwork(t *testing.T, root, id, data string) {
	t.Helper()
	encoded, _ := json.Marshal(data)
	batch7cWriteFile(t,
		filepath.Join(root, "data", "client-artwork", id+".json"),
		string(encoded))
}

func TestBatch7CArtworkValidation(t *testing.T) {
	if !batch7cIsValidArtwork("banner", batch7cBannerPNG()) {
		t.Fatal("valid banner rejected")
	}
	if batch7cIsValidArtwork("banner", batch7cBackgroundJPEG(800, 600)) {
		t.Fatal("jpeg accepted as banner")
	}
	if !batch7cIsValidArtwork("background", batch7cBackgroundJPEG(1280, 720)) {
		t.Fatal("valid background rejected")
	}
	if batch7cIsValidArtwork("background", batch7cBackgroundJPEG(1281, 720)) {
		t.Fatal("oversize background accepted")
	}
	if batch7cIsValidArtwork("other", batch7cBannerPNG()) {
		t.Fatal("unknown artwork id accepted")
	}
	if batch7cIsValidArtwork("banner", "not base64!!") {
		t.Fatal("garbage accepted as banner")
	}
}

func TestBatch7CCustomSprites(t *testing.T) {
	h := batch7cNewHarness()
	root := t.TempDir()
	h.state.dataRoot = root
	batch7cWriteFile(t, filepath.Join(root, "data", "sprites", "30001-star.png"), "star")
	batch7cWriteFile(t, filepath.Join(root, "data", "sprites", "30002.png"), "moon")
	batch7cWriteFile(t, filepath.Join(root, "data", "sprites", "notes.txt"), "no")
	batch7cWriteFile(t, filepath.Join(root, "data", "sprites", "12-Bad.png"), "no")
	h.state.batch7cLoadSprites()
	if h.state.spriteErr != nil {
		t.Fatal(h.state.spriteErr)
	}
	ids := h.state.batch7cSpritesResource(nil, nil).([]int)
	if len(ids) != 2 || ids[0] != 30001 || ids[1] != 30002 {
		t.Fatalf("sprite ids = %v, want [30001 30002]", ids)
	}
	one := h.state.batch7cSpritesResource(nil, []string{"30001"}).(map[string]any)
	if one["id"] != 30001 ||
		one["png"] != base64.StdEncoding.EncodeToString([]byte("star")) {
		t.Fatalf("sprite = %v", one)
	}
	if got := h.state.batch7cSpritesResource(nil, []string{"99999"}); got != nil {
		t.Fatalf("missing sprite = %v, want nil", got)
	}
	if got := h.state.batch7cSpritesResource(nil, []string{"abc"}); got != nil {
		t.Fatalf("non-numeric sprite = %v, want nil", got)
	}
	if got := h.state.batch7cSpritesResource(nil, []string{"30001", "x"}); got != nil {
		t.Fatalf("deep sprite path = %v, want nil", got)
	}
	// Banner artwork answers as 30000 and joins the list.
	banner := batch7cBannerPNG()
	batch7cWriteArtwork(t, root, "banner", banner)
	ids = h.state.batch7cSpritesResource(nil, nil).([]int)
	if len(ids) != 3 || ids[2] != 30000 {
		t.Fatalf("sprite ids with banner = %v", ids)
	}
	got := h.state.batch7cSpritesResource(nil, []string{"30000"}).(map[string]any)
	if got["png"] != banner {
		t.Fatalf("banner sprite = %v", got)
	}
	// Login screen: defaults, then settings + background.
	login := h.state.batch7cLoginScreenResource(nil, nil).(map[string]any)
	if login["showFlames"] != true || login["showLogo"] != true {
		t.Fatalf("login defaults = %v", login)
	}
	if _, has := login["jpg"]; has {
		t.Fatalf("login jpg without background = %v", login)
	}
	batch7cWriteFile(t,
		filepath.Join(root, "data", "client-artwork", "login-screen.json"),
		`{"showFlames":false}`)
	jpg := batch7cBackgroundJPEG(800, 600)
	batch7cWriteArtwork(t, root, "background", jpg)
	login = h.state.batch7cLoginScreenResource(nil, nil).(map[string]any)
	if login["showFlames"] != false || login["showLogo"] != true ||
		login["jpg"] != jpg {
		t.Fatalf("login = %v", login)
	}
	if got := h.state.batch7cLoginScreenResource(nil, []string{"x"}); got != nil {
		t.Fatalf("deep login path = %v, want nil", got)
	}
	// Save/remove artwork through the exported helper shape.
	if err := h.state.batch7cSaveArtwork("banner", &jpg); err == nil {
		t.Fatal("jpeg saved as banner")
	}
	if err := h.state.batch7cSaveArtwork("banner", nil); err != nil {
		t.Fatal(err)
	}
	if got := h.state.batch7cReadArtwork("banner"); got != "" {
		t.Fatalf("banner after remove = %q", got)
	}
}

// --- GroundItemsEditor / MapEditFiles ---

func batch7cPlacement(id, x, y, z int, extra map[string]any) map[string]any {
	placement := map[string]any{
		"id":       float64(id),
		"location": map[string]any{"x": float64(x), "y": float64(y), "z": float64(z)},
	}
	for key, value := range extra {
		placement[key] = value
	}
	return placement
}

func TestBatch7CGroundItemsEditor(t *testing.T) {
	h := batch7cNewHarness()
	root := t.TempDir()
	h.state.dataRoot = root
	counter := 0
	h.state.uuidFn = func() string {
		counter++
		return "aaaaaaaa-0000-4000-8000-" + strings.Repeat("0", 11) +
			string(rune('0'+counter))
	}
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	h.state.nowFn = func() time.Time { return base }

	edits, err := h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 0 {
		t.Fatalf("empty edits = %v %v", edits, err)
	}
	// Remove of an unsaved placement commits nothing.
	removed, err := h.state.batch7cUpdateGroundItem(
		batch7cPlacement(995, 3200, 3200, 0, nil), true)
	if err != nil || removed {
		t.Fatalf("remove unsaved = %v %v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "map-edits")); !os.IsNotExist(err) {
		t.Fatalf("map-edits created by no-op remove: %v", err)
	}
	// Add, then merge-update the same placement.
	added, err := h.state.batch7cUpdateGroundItem(
		batch7cPlacement(995, 3200, 3200, 0, map[string]any{"amt": float64(5)}), false)
	if err != nil || !added {
		t.Fatalf("add = %v %v", added, err)
	}
	updated, err := h.state.batch7cUpdateGroundItem(
		batch7cPlacement(995, 3200, 3200, 0, map[string]any{"respawn": float64(30)}), false)
	if err != nil || !updated {
		t.Fatalf("update = %v %v", updated, err)
	}
	edits, err = h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 1 {
		t.Fatalf("edits = %v %v", edits, err)
	}
	entry := edits[0].(map[string]any)
	if entry["amt"] != float64(5) || entry["respawn"] != float64(30) {
		t.Fatalf("merged placement = %v", entry)
	}
	// The second automatic save pruned the first layer.
	layers, err := os.ReadDir(filepath.Join(root, "data", "map-edits"))
	if err != nil || len(layers) != 1 {
		t.Fatalf("layers = %v %v, want 1", layers, err)
	}
	// The definition source registers and loads the edits.
	registry := definition.NewRegistry()
	old := batch7c
	batch7c = h.state
	defer func() { batch7c = old }()
	if err := RegisterBatch7CGroundItemsSource(registry); err != nil {
		t.Fatal(err)
	}
	if names := registry.SourceNames("ground_items"); len(names) != 1 ||
		names[0] != "map-editor" {
		t.Fatalf("source names = %v", names)
	}
	// Remove commits an empty list.
	removed, err = h.state.batch7cUpdateGroundItem(
		batch7cPlacement(995, 3200, 3200, 0, nil), true)
	if err != nil || !removed {
		t.Fatalf("remove = %v %v", removed, err)
	}
	edits, err = h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 0 {
		t.Fatalf("edits after remove = %v %v", edits, err)
	}
}

func TestBatch7CMapEditLayers(t *testing.T) {
	h := batch7cNewHarness()
	root := t.TempDir()
	h.state.dataRoot = root
	// Base file visible with no layers.
	batch7cWriteFile(t,
		filepath.Join(root, "data", "definitions", "ground-items-custom.json"),
		`[{"id":1,"location":{"x":1,"y":2,"z":0}}]`)
	edits, err := h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 1 {
		t.Fatalf("base edits = %v %v", edits, err)
	}
	// A tombstone layer hides it.
	layer := filepath.Join(root, "data", "map-edits",
		"2026-01-01T00-00-00-000Z-aaaaaaaa-0000-4000-8000-000000000001")
	batch7cWriteFile(t, filepath.Join(layer, "manifest.json"),
		`[{"path":"definitions/ground-items-custom.json","exists":false}]`)
	edits, err = h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 0 {
		t.Fatalf("tombstoned edits = %v %v", edits, err)
	}
	// An uncommitted layer (no manifest) is invisible.
	batch7cWriteFile(t, filepath.Join(root, "data", "map-edits",
		"2026-01-02T00-00-00-000Z-aaaaaaaa-0000-4000-8000-000000000002",
		"definitions", "ground-items-custom.json"), `[]`)
	edits, err = h.state.batch7cReadGroundItemEdits()
	if err != nil || len(edits) != 0 {
		t.Fatalf("uncommitted edits = %v %v", edits, err)
	}
	// A manifest naming a disallowed path is an error.
	batch7cWriteFile(t, filepath.Join(root, "data", "map-edits",
		"2026-01-03T00-00-00-000Z-aaaaaaaa-0000-4000-8000-000000000003",
		"manifest.json"), `[{"path":"../evil.json","exists":true}]`)
	if _, err := h.state.batch7cReadGroundItemEdits(); err == nil ||
		!strings.Contains(err.Error(), "Invalid map edit manifest") {
		t.Fatalf("invalid manifest err = %v", err)
	}
}

// --- MapEditorCommands ---

func TestBatch7CReloadMap(t *testing.T) {
	h := batch7cNewHarness()
	root := t.TempDir()
	h.state.dataRoot = root
	p, sess := batch4cPlayer()
	run := func(parts ...string) {
		h.state.batch7cReloadMap(&game.CommandEvent{
			Player: p, Base: "reloadmap", Parts: parts,
		})
	}
	run("reloadmap")
	run("reloadmap", "abc")
	run("reloadmap", "123456")
	if len(sess.messages) != 3 {
		t.Fatalf("messages = %v", sess.messages)
	}
	for _, message := range sess.messages {
		if message != "Usage: ::reloadmap region [region ...]" {
			t.Fatalf("usage message = %q", message)
		}
	}
	// No saved pack.
	sess.messages = nil
	run("reloadmap", "12345")
	if len(sess.messages) != 1 ||
		sess.messages[0] != "No saved pack for region 12345" {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Pack present but no reloader wired: fail closed.
	batch7cWriteFile(t, filepath.Join(root, "data", "regions", "12345.pack"), "pack")
	batch7cWriteFile(t, filepath.Join(root, "data", "regions", "999.pack"), "pack")
	sess.messages = nil
	run("reloadmap", "12345")
	if len(sess.messages) != 1 ||
		!strings.Contains(sess.messages[0], "no saved-map reloader is wired") {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Wired reloader: dedup, counts, failure line.
	var reloaded []int
	h.state.mapReloader = func(regionID int, packPath string) (int, int, error) {
		reloaded = append(reloaded, regionID)
		if !strings.HasSuffix(packPath, filepath.Join("regions", "12345.pack")) &&
			regionID == 12345 {
			t.Fatalf("pack path = %s", packPath)
		}
		if regionID == 999 {
			return 2, 1, nil
		}
		return 3, 0, nil
	}
	sess.messages = nil
	run("reloadmap", "12345", "12345", "999")
	if len(reloaded) != 2 || reloaded[0] != 12345 || reloaded[1] != 999 {
		t.Fatalf("reloaded = %v", reloaded)
	}
	want := []string{
		"Region 12345 loaded. Updated 3 connected clients.",
		"Region 999 loaded. Updated 2 connected clients.",
		"1 clients could not receive region 999. They can relog to pick it up.",
	}
	if len(sess.messages) != len(want) {
		t.Fatalf("messages = %v", sess.messages)
	}
	for i := range want {
		if sess.messages[i] != want[i] {
			t.Fatalf("message %d = %q, want %q", i, sess.messages[i], want[i])
		}
	}
	// A reloader error stops the command with its message.
	h.state.mapReloader = func(int, string) (int, int, error) {
		return 0, 0, errBatch7cClipping
	}
	sess.messages = nil
	run("reloadmap", "12345", "999")
	if len(sess.messages) != 1 || sess.messages[0] != errBatch7cClipping.Error() {
		t.Fatalf("messages = %v", sess.messages)
	}
}

var errBatch7cClipping = &batch7cTestError{"Could not load clipping for region 12345"}

type batch7cTestError struct{ text string }

func (e *batch7cTestError) Error() string { return e.text }

// --- AccountManagement ---

func TestBatch7CAccountManagement(t *testing.T) {
	h := batch7cNewHarness()
	p, sess := batch4cPlayer()
	// Login with no saved tab sends nothing.
	h.state.batch7cSendAccountTab(p)
	if len(sess.varbits) != 0 {
		t.Fatalf("varbits = %v", sess.varbits)
	}
	// Clicking Useful Links (109:18) saves and sends tab 2.
	clicked := h.state.batch7cAccountTabClicked(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: batch7cAccountTabButton(18),
	})
	if !clicked || sess.varbits[batch7cAccountTabVarbit] != 2 {
		t.Fatalf("clicked = %v varbits = %v", clicked, sess.varbits)
	}
	if got := batch7cSavedAccountTab(p); got != 2 {
		t.Fatalf("saved tab = %d, want 2", got)
	}
	// Login resends the saved tab; a JSON-round-tripped
	// float value reads the same.
	p.SetAttribute(batch7cAccountTabAttr, float64(1))
	sess.varbits = map[int]int{}
	h.state.batch7cSendAccountTab(p)
	if sess.varbits[batch7cAccountTabVarbit] != 1 {
		t.Fatalf("login varbits = %v", sess.varbits)
	}
	// Bots get nothing; junk attributes read as tab 0.
	p.IsBot = true
	sess.varbits = map[int]int{}
	h.state.batch7cSendAccountTab(p)
	if len(sess.varbits) != 0 {
		t.Fatalf("bot varbits = %v", sess.varbits)
	}
	p.IsBot = false
	p.SetAttribute(batch7cAccountTabAttr, "junk")
	if got := batch7cSavedAccountTab(p); got != 0 {
		t.Fatalf("junk tab = %d, want 0", got)
	}
	p.SetAttribute(batch7cAccountTabAttr, 7)
	if got := batch7cSavedAccountTab(p); got != 0 {
		t.Fatalf("out-of-range tab = %d, want 0", got)
	}
	// An unrelated button falls through.
	if h.state.batch7cAccountTabClicked(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: batch7cAccountTabButton(3),
	}) {
		t.Fatal("unrelated button claimed")
	}
}
