package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolveGatewayConfig(t *testing.T) {
	cases := []struct {
		name     string
		flag     string
		envPort  string // "" = unset
		wantMode gatewayMode
		wantPort int
		wantErr  string
	}{
		{"legacy unset", "", "", gatewayNone, 0, ""},
		{"legacy env enables go", "", "43594", gatewayGo, 43594, ""},
		{"legacy env custom port", "", "44000", gatewayGo, 44000, ""},
		{"go default port", "go", "", gatewayGo, 43594, ""},
		{"go env port", "go", "44001", gatewayGo, 44001, ""},
		{"java default port", "java", "", gatewayJava, 43594, ""},
		{"java env port", "java", "44002", gatewayJava, 44002, ""},
		{"none", "none", "", gatewayNone, 0, ""},
		{"none beats env", "none", "43594", gatewayNone, 0, ""},
		{"case and space tolerant", " Java ", "", gatewayJava, 43594, ""},
		{"invalid flag", "kotlin", "", "", 0, "invalid --gateway"},
		{"invalid env port", "", "abc", "", 0, "invalid GATEWAY_PORT"},
		{"env port out of range", "go", "70000", "", 0, "invalid GATEWAY_PORT"},
		{"env port zero", "go", "0", "", 0, "invalid GATEWAY_PORT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.envPort == "" {
				t.Setenv("GATEWAY_PORT", "")
				os.Unsetenv("GATEWAY_PORT")
			} else {
				t.Setenv("GATEWAY_PORT", tc.envPort)
			}
			cfg, err := resolveGatewayConfig(tc.flag)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if cfg.mode != tc.wantMode || cfg.port != tc.wantPort {
				t.Fatalf("cfg = %+v, want mode %q port %d", cfg, tc.wantMode, tc.wantPort)
			}
		})
	}
}

func TestFindJavaGatewayMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GATEWAY_BIN", "")
	t.Setenv("GATEWAY_JAR", "")
	os.Unsetenv("GATEWAY_BIN")
	os.Unsetenv("GATEWAY_JAR")
	t.Chdir(t.TempDir())
	_, err := findJavaGateway()
	if err == nil {
		t.Fatal("expected missing-sidecar error")
	}
	for _, want := range []string{"--gateway=java", "not found", "GATEWAY_BIN", "GATEWAY_JAR", "--gateway=go", "tsps-gateway"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestFindJavaGatewayEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "tsps-gateway", "bin", "tsps-gateway")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_BIN", bin)
	t.Setenv("GATEWAY_ROOT", "")
	os.Unsetenv("GATEWAY_ROOT")
	got, err := findJavaGateway()
	if err != nil {
		t.Fatal(err)
	}
	if got.bin != bin {
		t.Fatalf("bin = %q, want %q", got.bin, bin)
	}
	if got.root != dir {
		t.Fatalf("root = %q, want sidecar root %q", got.root, dir)
	}

	t.Setenv("GATEWAY_BIN", filepath.Join(dir, "nope"))
	if _, err := findJavaGateway(); err == nil || !strings.Contains(err.Error(), "GATEWAY_BIN") {
		t.Fatalf("missing GATEWAY_BIN err = %v", err)
	}
}

func TestFindJavaGatewayJarNeedsJava(t *testing.T) {
	dir := t.TempDir()
	jar := filepath.Join(dir, "runelite-gateway.jar")
	if err := os.WriteFile(jar, []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_BIN", "")
	os.Unsetenv("GATEWAY_BIN")
	t.Setenv("GATEWAY_JAR", jar)
	t.Setenv("JAVA_BIN", filepath.Join(dir, "no-java-here"))
	if _, err := findJavaGateway(); err == nil || !strings.Contains(err.Error(), "JAVA_BIN") {
		t.Fatalf("missing java err = %v", err)
	}
	// A real executable as JAVA_BIN satisfies the check.
	fakeJava := filepath.Join(dir, "java")
	if err := os.WriteFile(fakeJava, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_BIN", fakeJava)
	got, err := findJavaGateway()
	if err != nil {
		t.Fatal(err)
	}
	if got.jar != jar || got.root != dir {
		t.Fatalf("got %+v, want jar %q root %q", got, jar, dir)
	}
}

// TestStartJavaGatewayFakeSidecar launches a shell script standing in
// for the sidecar: it records its env and cwd, prints a line, and
// sleeps until stopped.
func TestStartJavaGatewayFakeSidecar(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "tsps-gateway", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, "record.txt")
	script := "#!/bin/sh\n" +
		"echo \"port=$GATEWAY_PORT ws=$WEBSOCKET_PORT bind=$GATEWAY_BIND_HOST pwd=$(pwd)\" > " + record + "\n" +
		"echo sidecar-ready\n" +
		"exec sleep 60\n"
	bin := filepath.Join(binDir, "tsps-gateway")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_BIN", bin)
	t.Setenv("GATEWAY_ROOT", "")
	os.Unsetenv("GATEWAY_ROOT")
	t.Setenv("GATEWAY_BIND_HOST", "")
	os.Unsetenv("GATEWAY_BIND_HOST")

	s := &Server{logger: log.New(os.Stderr, "", 0)}
	proc, err := s.startJavaGateway(gatewayConfig{mode: gatewayJava, port: 44994})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		data, err = os.ReadFile(record)
		if err == nil && len(data) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(data) == 0 {
		proc.stop()
		t.Fatal("sidecar did not record its env")
	}
	got := string(data)
	for _, want := range []string{"port=44994", "bind=0.0.0.0", "pwd=" + dir} {
		if !strings.Contains(got, want) {
			t.Errorf("record %q missing %q", got, want)
		}
	}
	if !gatewayStats.enabled.Load() || gatewayStats.port.Load() != 44994 {
		t.Errorf("gatewayStats enabled=%v port=%d, want true/44994", gatewayStats.enabled.Load(), gatewayStats.port.Load())
	}
	proc.stop()
	select {
	case <-proc.done:
	default:
		t.Fatal("sidecar still running after stop")
	}
}
