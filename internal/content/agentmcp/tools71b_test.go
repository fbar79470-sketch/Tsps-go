package agentmcp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// --- Phase 71b: Load / Perf / Vision tests ---

type fake71bSession struct{ open bool }

func (f *fake71bSession) SendPacket([]byte)                 {}
func (f *fake71bSession) SendRunEnergy(int, bool, int, int) {}
func (f *fake71bSession) SendDestination(int, int)          {}
func (f *fake71bSession) SendVarp(int, int)                 {}
func (f *fake71bSession) FlushTick(int64) error             { return nil }
func (f *fake71bSession) Close(int, string)                 { f.open = false }
func (f *fake71bSession) IsOpen() bool                      { return f.open }

// setup71bWorld installs a fresh world + empty load registry
// on the package runtime and restores the previous state.
func setup71bWorld(t *testing.T) *game.World {
	t.Helper()
	world := game.NewWorld(game.Location{X: 3222, Y: 3218})
	prevWorld := rt.seams.World
	prevLoad := rt.loadPlayers
	rt.seams.World = world
	rt.loadMu.Lock()
	rt.loadPlayers = map[string]*loadEntry{}
	rt.loadMu.Unlock()
	t.Cleanup(func() {
		rt.seams.World = prevWorld
		rt.loadMu.Lock()
		rt.loadPlayers = prevLoad
		rt.loadMu.Unlock()
	})
	return world
}

func add71bPlayer(t *testing.T, world *game.World, name string) *game.Player {
	t.Helper()
	p := game.NewPlayer(name, game.Location{X: 3222, Y: 3218})
	p.Session = &fake71bSession{open: true}
	world.QueueAddPlayer(p)
	world.Process()
	if world.PlayerByName(name) != p {
		t.Fatalf("player %s not registered after Process", name)
	}
	return p
}

func call71bTool(t *testing.T, name, args string) (any, error) {
	t.Helper()
	server := NewToolServer()
	tool, ok := server.tools[name]
	if !ok {
		t.Fatalf("tool %s not registered", name)
	}
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			rt.queue.drain()
			time.Sleep(time.Millisecond)
		}
	}()
	defer close(stop)
	return tool.Handler(json.RawMessage(args))
}

func TestLoadNextIndex(t *testing.T) {
	setup71bWorld(t)
	if got := rt.loadNextIndex("load"); got != 1 {
		t.Fatalf("empty nextIndex = %d, want 1", got)
	}
	rt.loadMu.Lock()
	rt.loadPlayers["load1"] = &loadEntry{}
	rt.loadPlayers["load7"] = &loadEntry{}
	rt.loadPlayers["bot3"] = &loadEntry{}
	rt.loadMu.Unlock()
	if got := rt.loadNextIndex("load"); got != 8 {
		t.Fatalf("nextIndex = %d, want 8", got)
	}
	if got := rt.loadNextIndex("bot"); got != 4 {
		t.Fatalf("bot nextIndex = %d, want 4", got)
	}
}

func TestLoadRandomTileWithinRadius(t *testing.T) {
	world := setup71bWorld(t)
	_ = world
	for i := 0; i < 50; i++ {
		tile := rt.loadRandomTile(3222, 3218, 0, 10)
		if tile.X < 3212 || tile.X > 3232 || tile.Y < 3208 || tile.Y > 3228 || tile.Z != 0 {
			t.Fatalf("tile %+v outside radius", tile)
		}
	}
	if tile := rt.loadRandomTile(3222, 3218, 2, 0); tile != (game.Location{X: 3222, Y: 3218, Z: 2}) {
		t.Fatalf("radius-0 tile = %+v, want centre", tile)
	}
}

func TestLoadSpawnValidation(t *testing.T) {
	setup71bWorld(t)
	for _, args := range []string{
		`{"count":0,"x":3222,"y":3218}`,
		`{"count":501,"x":3222,"y":3218}`,
		`{"count":1,"x":3222,"y":3218,"prefix":"Load"}`,
		`{"count":1,"x":3222,"y":3218,"prefix":"toolongname"}`,
		`{"count":1,"x":3222,"y":3218,"z":4}`,
		`{"count":1,"x":3222,"y":3218,"radius":65}`,
		`{"count":1,"x":3222,"y":3218,"wanderChance":1.5}`,
	} {
		if _, err := call71bTool(t, "load_spawn", args); err == nil {
			t.Fatalf("load_spawn %s succeeded, want validation error", args)
		}
	}
}

func TestLoadSpawnCap(t *testing.T) {
	setup71bWorld(t)
	rt.loadMu.Lock()
	for i := 1; i <= maxLoadPlayers; i++ {
		rt.loadPlayers[fmt.Sprintf("load%d", i)] = &loadEntry{}
	}
	rt.loadMu.Unlock()
	_, err := call71bTool(t, "load_spawn", `{"count":1,"x":3222,"y":3218}`)
	if err == nil || !strings.Contains(err.Error(), "At most 2000 load players; 2000 already online") {
		t.Fatalf("err = %v, want cap error", err)
	}
}

func TestLoadStatusGroupingAndDespawn(t *testing.T) {
	world := setup71bWorld(t)
	l1 := add71bPlayer(t, world, "load1")
	l2 := add71bPlayer(t, world, "load2")
	b1 := add71bPlayer(t, world, "bot1")
	rt.loadMu.Lock()
	rt.loadPlayers["load1"] = &loadEntry{player: l1, x: 3222, y: 3218, z: 0, radius: 10, wanderChance: 0.1}
	rt.loadPlayers["load2"] = &loadEntry{player: l2, x: 3222, y: 3218, z: 0, radius: 10, wanderChance: 0.1}
	rt.loadPlayers["bot1"] = &loadEntry{player: b1, x: 3000, y: 3000, z: 1, radius: 5, wanderChance: 1}
	rt.loadMu.Unlock()

	result, err := call71bTool(t, "load_status", `{}`)
	if err != nil {
		t.Fatalf("load_status: %v", err)
	}
	status := result.(map[string]any)
	if status["loadPlayers"] != 3 || status["playersOnline"] != 3 {
		t.Fatalf("status = %v", status)
	}
	spots := status["spots"].(map[string]int)
	if spots["3222,3218,0 r10 wander=0.1"] != 2 || spots["3000,3000,1 r5 wander=1"] != 1 {
		t.Fatalf("spots = %v", spots)
	}

	result, err = call71bTool(t, "load_despawn", `{"prefix":"load"}`)
	if err != nil {
		t.Fatalf("load_despawn: %v", err)
	}
	despawn := result.(map[string]any)
	if despawn["removed"] != 2 || despawn["loadPlayers"] != 1 {
		t.Fatalf("despawn = %v", despawn)
	}
	world.Process()
	world.Process()
	if got := world.Players().Len(); got != 1 {
		t.Fatalf("players after despawn ticks = %d, want 1 (bot1)", got)
	}
}

func TestWanderStepMovesAndPrunes(t *testing.T) {
	world := setup71bWorld(t)
	p := add71bPlayer(t, world, "load1")
	var opcodes []byte
	p.TurnHandler = func(_ *game.Player, pkt game.TurnPacket, _ int64) {
		opcodes = append(opcodes, pkt.Opcode)
	}
	rt.loadMu.Lock()
	rt.loadPlayers["load1"] = &loadEntry{player: p, x: 3222, y: 3218, z: 0, radius: 10, wanderChance: 1}
	rt.loadPlayers["gone1"] = &loadEntry{player: game.NewPlayer("gone1", game.Location{}), x: 1, y: 1}
	rt.loadMu.Unlock()

	rt.wanderStep()
	p.Process(1)
	if len(opcodes) != 1 || opcodes[0] != byte(protocol.ClientWalk) {
		t.Fatalf("opcodes = %v, want one ClientWalk", opcodes)
	}
	rt.loadMu.Lock()
	_, gonePresent := rt.loadPlayers["gone1"]
	rt.loadMu.Unlock()
	if gonePresent {
		t.Fatal("offline entry not pruned by wanderStep")
	}

	// wanderChance 0 never moves.
	rt.loadMu.Lock()
	rt.loadPlayers["load1"].wanderChance = 0
	rt.loadMu.Unlock()
	rt.wanderStep()
	p.Process(2)
	if len(opcodes) != 1 {
		t.Fatalf("opcodes after chance-0 step = %v, want still 1", opcodes)
	}
}

func TestServerPerfToolShape(t *testing.T) {
	world := setup71bWorld(t)
	world.Perf().BeginTick(1, 0, 0, 0, 0)
	world.Perf().AddPhaseDuration("world.process_players", 1)
	world.Perf().EndTick(3, 0, 0, 0)
	result, err := call71bTool(t, "server_perf", `{"ticks":60}`)
	if err != nil {
		t.Fatalf("server_perf: %v", err)
	}
	summary := result.(map[string]any)
	if summary["ticks"] != 1 || summary["avgTickMs"] != 3.0 {
		t.Fatalf("summary = %v", summary)
	}
	phases := summary["topPhases"].([]any)
	if len(phases) != 1 || phases[0].(map[string]any)["name"] != "world.process_players" {
		t.Fatalf("topPhases = %v", phases)
	}
}

func TestVisionSanitizeLabel(t *testing.T) {
	cases := []struct{ in, fallback, want string }{
		{"lumbridge", "x", "lumbridge"},
		{"Araxxor Lair!", "x", "Araxxor-Lair"},
		{"--weird--", "x", "weird"},
		{"", "screenshot", "screenshot"},
		{"!!!", "clip", "clip"},
		{strings.Repeat("a", 80), "x", strings.Repeat("a", 60)},
	}
	for _, c := range cases {
		if got := visionSanitizeLabel(c.in, c.fallback); got != c.want {
			t.Fatalf("sanitize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestVisionUniquePath(t *testing.T) {
	dir := t.TempDir()
	first := visionUniquePath(dir, "shot.png")
	if err := os.WriteFile(first, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := visionUniquePath(dir, "shot.png")
	if filepath.Base(second) != "shot-2.png" {
		t.Fatalf("second = %s, want shot-2.png", second)
	}
}

func TestVisionResolveRunDirExportsOff(t *testing.T) {
	t.Setenv("VISION_EXPORTS", "0")
	runDir, runID, enabled, err := visionResolveRunDir("my run", "VisionBot")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(runDir)
	if enabled {
		t.Fatal("exports reported enabled with VISION_EXPORTS=0")
	}
	if runID != "my-run" {
		t.Fatalf("runID = %q", runID)
	}
	if !strings.HasPrefix(runDir, filepath.Join(os.TempDir(), "tsps-vision")) {
		t.Fatalf("runDir = %s, want temp base", runDir)
	}
	for _, sub := range []string{"logs", "screenshots", "videos"} {
		if _, err := os.Stat(filepath.Join(runDir, sub)); err != nil {
			t.Fatalf("missing %s: %v", sub, err)
		}
	}
}

func writeFakeHarness(t *testing.T, body string) string {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not available")
	}
	path := filepath.Join(t.TempDir(), "harness.cjs")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISION_HARNESS_PATH", path)
	return path
}

func TestVisionRunHarnessMissing(t *testing.T) {
	t.Setenv("VISION_HARNESS_PATH", filepath.Join(t.TempDir(), "nope.cjs"))
	_, err := visionRunHarness(nil, 1000)
	if err == nil || !strings.HasPrefix(err.Error(), "vision harness missing: ") {
		t.Fatalf("err = %v", err)
	}
}

func TestVisionRunHarnessParsesSummary(t *testing.T) {
	writeFakeHarness(t, `
console.log("boot noise");
console.log(JSON.stringify({ok:true, screenshot:"/tmp/shot.png", camera:{yaw:10}}));
`)
	summary, err := visionRunHarness(nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if summary.str("screenshot") != "/tmp/shot.png" {
		t.Fatalf("summary = %v", summary)
	}
	if _, present := summary["wallMs"]; !present {
		t.Fatalf("wallMs missing: %v", summary)
	}
}

func TestVisionRunHarnessFailures(t *testing.T) {
	writeFakeHarness(t, `
console.log(JSON.stringify({ok:false, error:"no WebGPU-capable Chromium found. Tried: x", typeDecodeFailures:{a:1}}));
`)
	_, err := visionRunHarness(nil, 1000)
	if err == nil || !strings.Contains(err.Error(), "vision capture failed: no WebGPU-capable Chromium found") ||
		!strings.Contains(err.Error(), "typeDecodeFailures") {
		t.Fatalf("err = %v", err)
	}

	writeFakeHarness(t, `
console.error("boom detail");
console.log("not json");
process.exit(3);
`)
	_, err = visionRunHarness(nil, 1000)
	if err == nil || !strings.Contains(err.Error(), "vision harness produced no summary (exit 3): boom detail") {
		t.Fatalf("err = %v", err)
	}
}

func TestVisionScreenshotToolWithFakeHarness(t *testing.T) {
	setup71bWorld(t)
	exports := t.TempDir()
	t.Setenv("VISION_EXPORT_DIR", exports)
	writeFakeHarness(t, `
const fs = require("fs");
const args = process.argv.slice(2);
const out = args[args.indexOf("--out") + 1];
fs.writeFileSync(out, Buffer.from([0x89,0x50,0x4e,0x47]));
console.log(JSON.stringify({ok:true, screenshot: out, camera:{yaw:5,pitch:100}, client:{adapter:"swiftshader"}}));
`)
	result, err := call71bTool(t, "vision_screenshot", `{"player":"visionbot","run":"test-run","label":"lumbridge"}`)
	if err != nil {
		t.Fatal(err)
	}
	shot := result.(map[string]any)
	if shot["run"] != "test-run" || shot["exported"] != true {
		t.Fatalf("result = %v", shot)
	}
	shotPath, _ := shot["screenshot"].(string)
	if !strings.Contains(shotPath, "t0000000-lumbridge.png") {
		t.Fatalf("screenshot path = %q", shotPath)
	}
	if _, err := os.Stat(shotPath); err != nil {
		t.Fatalf("screenshot file: %v", err)
	}
	logPath := filepath.Join(exports, "test-run", "logs", "harness-t0000000-lumbridge.json")
	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("harness log: %v", err)
	}
	runLog, err := os.ReadFile(filepath.Join(exports, "test-run", "logs", "run.log"))
	if err != nil || !strings.Contains(string(runLog), "tool=vision_screenshot") {
		t.Fatalf("run.log = %q, %v", runLog, err)
	}
}
