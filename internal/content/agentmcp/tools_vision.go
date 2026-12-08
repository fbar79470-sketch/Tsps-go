package agentmcp

// Vision tools: vision_screenshot, vision_clip
// (Vision.AgentMcp.js). Each call spawns the TS client
// capture harness (client/tests/vision-capture.browser.cjs)
// headlessly: it logs the named player in through the real
// browser client (taking over any headless session), aims
// the camera, captures, and shuts down. Results are file
// paths as text; agents read the PNGs back. The handler
// blocks only its HTTP goroutine while the harness runs, so
// the world keeps ticking (TS's async-spawn deadlock note).
//
// Export layout under <exportsRoot>/<run>/:
//   logs/run.log, logs/harness-t<TICK>-<label>.json,
//   screenshots/t<TICK>-<label>.png,
//   videos/t<TICK>-<label>.mp4 (+ <base>-frames/ fallback).
// Toggles: VISION_EXPORTS=0|false|off (temp dir, no logs),
// VISION_KEEP_FRAMES=1, VISION_EXPORT_DIR, VISION_CLIENT_URL,
// VISION_BOT_PASSWORD (default vision1234). Go additions:
// VISION_HARNESS_PATH (default <cwd>/client/tests/
// vision-capture.browser.cjs, the TS worktree-relative
// resolution), VISION_NODE (default "node"), and
// VISION_RENDERER (default "webgpu", the TS behavior;
// "webgl" selects the client's WebGL renderer for headless
// browsers that cannot present a WebGPU swapchain).
// VISION_CHROME_PATH / VISION_CHROME_FLAGS are read by the
// harness itself and pass through the environment.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func visionExportsEnabled() bool {
	v := strings.ToLower(os.Getenv("VISION_EXPORTS"))
	if v == "" {
		v = "1"
	}
	return !(v == "0" || v == "false" || v == "off")
}

func visionKeepFrames() bool {
	return os.Getenv("VISION_KEEP_FRAMES") == "1"
}

func visionExportsRoot() string {
	if dir := os.Getenv("VISION_EXPORT_DIR"); dir != "" {
		return dir
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return filepath.Join(cwd, "exports")
}

func visionClientURL() string {
	if url := os.Getenv("VISION_CLIENT_URL"); url != "" {
		return url
	}
	return "http://localhost:3000"
}

func visionHarnessPath() string {
	if path := os.Getenv("VISION_HARNESS_PATH"); path != "" {
		return path
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return filepath.Join(cwd, "client", "tests", "vision-capture.browser.cjs")
}

func visionNodePath() string {
	if node := os.Getenv("VISION_NODE"); node != "" {
		return node
	}
	return "node"
}

func visionStamp() string {
	iso := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	iso = strings.NewReplacer(":", "-", ".", "-").Replace(iso)
	if len(iso) > 19 {
		iso = iso[:19]
	}
	return iso
}

var visionLabelBadChars = regexp.MustCompile(`[^a-zA-Z0-9-_]+`)

func visionSanitizeLabel(label, fallback string) string {
	clean := visionLabelBadChars.ReplaceAllString(label, "-")
	clean = strings.Trim(clean, "-")
	if len(clean) > 60 {
		clean = clean[:60]
	}
	if clean == "" {
		return fallback
	}
	return clean
}

// visionResolveRunDir creates <base>/<runId>/{logs,
// screenshots,videos} (TS resolveRunDir).
func visionResolveRunDir(runLabel, username string) (runDir, runID string, enabled bool, err error) {
	enabled = visionExportsEnabled()
	runID = visionSanitizeLabel(runLabel, visionStamp()+"-"+strings.ToLower(username))
	base := visionExportsRoot()
	if !enabled {
		base = filepath.Join(os.TempDir(), "tsps-vision")
	}
	runDir = filepath.Join(base, runID)
	for _, sub := range []string{"logs", "screenshots", "videos"} {
		if err := os.MkdirAll(filepath.Join(runDir, sub), 0o755); err != nil {
			return "", "", false, err
		}
	}
	return runDir, runID, enabled, nil
}

func visionLogRun(runDir, line string) {
	f, err := os.OpenFile(filepath.Join(runDir, "logs", "run.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), line)
}

func visionUniquePath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return candidate
}

// visionSummary is the harness's JSON summary (last stdout
// line carrying an "ok" key), kept generic so fields pass
// through as the harness produced them.
type visionSummary map[string]any

func (s visionSummary) str(key string) string {
	if v, ok := s[key].(string); ok {
		return v
	}
	return ""
}

func (s visionSummary) sub(key string) visionSummary {
	if v, ok := s[key].(map[string]any); ok {
		return v
	}
	return nil
}

// visionRunHarness spawns the capture harness and parses its
// summary (TS runHarness). Error strings are TS-verbatim.
func visionRunHarness(args []string, timeoutMs int) (visionSummary, error) {
	harness := visionHarnessPath()
	if _, err := os.Stat(harness); err != nil {
		return nil, fmt.Errorf("vision harness missing: %s", harness)
	}
	started := time.Now()
	budget := timeoutMs
	if budget < 60000 {
		budget = 60000
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(budget)*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, visionNodePath(), append([]string{harness}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("vision harness exceeded %dms", budget)
	}
	if runErr != nil {
		if _, isExit := runErr.(*exec.ExitError); !isExit {
			return nil, fmt.Errorf("vision harness failed to run: %v", runErr)
		}
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	var summary visionSummary
	for i := len(lines) - 1; i >= 0; i-- {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &parsed); err != nil {
			continue
		}
		if _, hasOK := parsed["ok"]; hasOK {
			summary = parsed
			break
		}
	}
	if summary == nil {
		code := 0
		if exitErr, isExit := runErr.(*exec.ExitError); isExit {
			code = exitErr.ExitCode()
		}
		errText := stderr.String()
		if len(errText) > 300 {
			errText = errText[:300]
		}
		return nil, fmt.Errorf("vision harness produced no summary (exit %d): %s", code, errText)
	}
	summary["wallMs"] = time.Since(started).Milliseconds()
	if ok, _ := summary["ok"].(bool); !ok {
		failures := ""
		if failuresRaw, present := summary["typeDecodeFailures"]; present && failuresRaw != nil {
			encoded, _ := json.Marshal(failuresRaw)
			failures = fmt.Sprintf(" (typeDecodeFailures %s)", encoded)
		}
		errText := summary.str("error")
		if errText == "" {
			errText = "unknown"
		}
		return nil, fmt.Errorf("vision capture failed: %s%s", errText, failures)
	}
	return summary, nil
}

func visionDecodeFailures(summary visionSummary) map[string]any {
	if failures, present := summary["typeDecodeFailures"]; present && failures != nil {
		return map[string]any{"typeDecodeFailures": failures}
	}
	return nil
}

func visionBaseArgs(username string, yaw, pitch *int) []string {
	password := os.Getenv("VISION_BOT_PASSWORD")
	if password == "" {
		password = "vision1234"
	}
	// VISION_RENDERER is a Go addition: TS always captures
	// through WebGPU (the harness default). Machines whose
	// headless Chromium cannot present a WebGPU swapchain
	// (SwiftShader GL in the Playwright headless shell
	// destroys the device on swapchain resize) can select
	// the client's WebGL renderer instead.
	renderer := os.Getenv("VISION_RENDERER")
	if renderer == "" {
		renderer = "webgpu"
	}
	args := []string{"--url", visionClientURL(), "--user", username, "--pass", password, "--settle-ms", "2500", "--renderer", renderer}
	if yaw != nil {
		args = append(args, "--yaw", fmt.Sprint(*yaw))
	}
	if pitch != nil {
		args = append(args, "--pitch", fmt.Sprint(*pitch))
	}
	return args
}

func visionWriteHarnessLog(runDir, fileBase string, summary visionSummary) {
	encoded, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(runDir, "logs", "harness-"+fileBase+".json"), encoded, 0o644)
}

func registerVisionTools(s *Server) {
	yawSchema := schemaInt("Camera yaw (0-2047). Omit to keep the player's current view.", intPtr(0), intPtr(2047))
	pitchSchema := schemaInt("Camera pitch (0 level - 512 down). Omit to keep the player's current view.", intPtr(0), intPtr(512))
	runSchema := schemaString("Run label grouping captures into one exports/<run>/ folder (default: timestamped per call).")
	labelSchema := schemaString("Short label for the file names, e.g. lumbridge, araxxor-lair (default: tool name).")

	tool(s, "vision_screenshot",
		"Capture what the named online player sees right now through a headless game client (WebGPU): logs them in through it, aims the optional camera, screenshots to PNG under exports/<run>/screenshots with the server tick in the name. Arrange the scene first (command/teleport, interact, ...). Returns paths for inspection.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"yaw":    yawSchema,
			"pitch":  pitchSchema,
			"run":    runSchema,
			"label":  labelSchema,
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Yaw    *int   `json:"yaw"`
				Pitch  *int   `json:"pitch"`
				Run    string `json:"run"`
				Label  string `json:"label"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			tickStart := rt.cycle()
			runDir, runID, enabled, err := visionResolveRunDir(args.Run, args.Player)
			if err != nil {
				return nil, err
			}
			harnessArgs := visionBaseArgs(args.Player, args.Yaw, args.Pitch)
			tickShot := rt.cycle()
			fileBase := fmt.Sprintf("t%07d-%s", tickShot, visionSanitizeLabel(args.Label, "screenshot"))
			out := visionUniquePath(filepath.Join(runDir, "screenshots"), fileBase+".png")
			summary, err := visionRunHarness(append(harnessArgs, "--out", out), 240000)
			if err != nil {
				return nil, err
			}
			tickEnd := rt.cycle()
			if enabled {
				visionWriteHarnessLog(runDir, fileBase, summary)
				shotRel, _ := filepath.Rel(runDir, summary.str("screenshot"))
				cameraJSON, _ := json.Marshal(summary["camera"])
				visionLogRun(runDir, fmt.Sprintf("tick %d->%d tool=vision_screenshot player=%s camera=%s files=%s",
					tickStart, tickEnd, args.Player, cameraJSON, shotRel))
			}
			result := map[string]any{
				"run":        runID,
				"exported":   enabled,
				"screenshot": summary.str("screenshot"),
				"tick":       tickEnd,
				"camera":     summary["camera"],
				"client":     summary["client"],
				"ms":         summary["wallMs"],
			}
			for k, v := range visionDecodeFailures(summary) {
				result[k] = v
			}
			return result, nil
		})

	tool(s, "vision_clip",
		"Record a short clip of what the named online player sees (CDP screencast frames assembled to MP4 with ffmpeg when available, else JPEG frames), stored under exports/<run>/videos with the server tick in the name. Keep under ~15 seconds. Returns paths for inspection.",
		schemaObject(map[string]any{
			"player":  playerSchema(),
			"yaw":     yawSchema,
			"pitch":   pitchSchema,
			"run":     runSchema,
			"label":   labelSchema,
			"seconds": schemaInt("Clip length in seconds.", intPtr(1), intPtr(30)),
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player  string `json:"player"`
				Yaw     *int   `json:"yaw"`
				Pitch   *int   `json:"pitch"`
				Run     string `json:"run"`
				Label   string `json:"label"`
				Seconds *int   `json:"seconds"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			seconds := 8
			if args.Seconds != nil {
				seconds = *args.Seconds
			}
			if seconds < 1 || seconds > 30 {
				return nil, fmt.Errorf("seconds must be between 1 and 30")
			}
			tickStart := rt.cycle()
			runDir, runID, enabled, err := visionResolveRunDir(args.Run, args.Player)
			if err != nil {
				return nil, err
			}
			harnessArgs := visionBaseArgs(args.Player, args.Yaw, args.Pitch)
			tickShot := rt.cycle()
			base := fmt.Sprintf("t%07d-%s", tickShot, visionSanitizeLabel(args.Label, "clip"))
			videoDir := filepath.Join(runDir, "videos")
			summary, err := visionRunHarness(append(harnessArgs,
				"--out", visionUniquePath(filepath.Join(runDir, "screenshots"), base+".png"),
				"--clip-secs", fmt.Sprint(seconds), "--clip-fps", "10",
				"--clip-out", filepath.Join(videoDir, base+".mp4"),
				"--frames-dir", filepath.Join(videoDir, base+"-frames")), 240000+seconds*1000)
			if err != nil {
				return nil, err
			}
			tickEnd := rt.cycle()
			clip := summary.sub("clip")
			framesDeleted := false
			if clip != nil && clip.str("video") != "" && clip.str("framesDir") != "" && !visionKeepFrames() {
				if err := os.RemoveAll(clip.str("framesDir")); err == nil {
					framesDeleted = true
				}
			}
			if enabled {
				visionWriteHarnessLog(runDir, base, summary)
				var files []string
				for _, f := range []string{summary.str("screenshot"), clipStr(clip, "video"), clipStr(clip, "framesDir")} {
					if f != "" {
						if rel, err := filepath.Rel(runDir, f); err == nil {
							files = append(files, rel)
						}
					}
				}
				cameraJSON, _ := json.Marshal(summary["camera"])
				framesNote := ""
				if framesDeleted {
					framesNote = " frames=deleted"
				}
				visionLogRun(runDir, fmt.Sprintf("tick %d->%d tool=vision_clip player=%s seconds=%d camera=%s%s files=%s",
					tickStart, tickEnd, args.Player, seconds, cameraJSON, framesNote, strings.Join(files, ",")))
			}
			var video, videoCodec, videoError, framesDir any
			var frames any = 0
			if clip != nil {
				video = nilIfEmpty(clip.str("video"))
				videoCodec = nilIfEmpty(clip.str("videoCodec"))
				videoError = nilIfEmpty(clip.str("videoError"))
				if f, present := clip["frames"]; present && f != nil {
					frames = f
				}
				if !framesDeleted {
					framesDir = nilIfEmpty(clip.str("framesDir"))
				}
			}
			result := map[string]any{
				"run":           runID,
				"exported":      enabled,
				"video":         video,
				"videoCodec":    videoCodec,
				"videoError":    videoError,
				"frames":        frames,
				"framesDir":     framesDir,
				"framesDeleted": framesDeleted,
				"screenshot":    nilIfEmpty(summary.str("screenshot")),
				"tick":          tickEnd,
				"ms":            summary["wallMs"],
			}
			for k, v := range visionDecodeFailures(summary) {
				result[k] = v
			}
			return result, nil
		})
}

func clipStr(clip visionSummary, key string) string {
	if clip == nil {
		return ""
	}
	return clip.str(key)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
