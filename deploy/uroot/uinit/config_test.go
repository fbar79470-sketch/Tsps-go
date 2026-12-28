package main

import (
	"slices"
	"testing"
)

func TestParseCmdlineDefaults(t *testing.T) {
	cfg := parseCmdline("console=ttyS0 quiet")
	if !cfg.Gateway || cfg.GatewayPort != 43594 || cfg.websocketPort() != 43596 {
		t.Errorf("gateway defaults = %+v, ws %d", cfg, cfg.websocketPort())
	}
	if !cfg.Admin || !cfg.DHCP || cfg.Bots || cfg.NoCache || cfg.Persist != "" {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestParseCmdlineOverrides(t *testing.T) {
	cfg := parseCmdline("console=ttyS0 tsps.gateway=0 tsps.no_cache=1 " +
		"tsps.public_host=192.168.1.10 tsps.persist=/dev/vdb tsps.bots=yes " +
		"tsps.admin=off tsps.websocket_port=40000 tsps.gateway_port=bogus")
	if cfg.Gateway || !cfg.NoCache || cfg.PublicHost != "192.168.1.10" ||
		cfg.Persist != "/dev/vdb" || !cfg.Bots || cfg.Admin {
		t.Errorf("overrides = %+v", cfg)
	}
	if cfg.websocketPort() != 40000 {
		t.Errorf("websocketPort = %d, want explicit 40000", cfg.websocketPort())
	}
	if cfg.GatewayPort != 43594 {
		t.Errorf("GatewayPort = %d, want default kept on bogus value", cfg.GatewayPort)
	}
}

func TestWebsocketPortWithoutGateway(t *testing.T) {
	if got := parseCmdline("tsps.gateway=0").websocketPort(); got != 43594 {
		t.Errorf("websocketPort = %d, want 43594", got)
	}
}

func TestServerEnv(t *testing.T) {
	env := defaultConfig().serverEnv("10.0.2.15", "tokentokentokentokentoken")
	for _, want := range []string{
		"WEBSOCKET_PORT=43596",
		"PUBLIC_HOST=10.0.2.15",
		"GATEWAY_PORT=43594",
		"GATEWAY_BIND_HOST=0.0.0.0",
		"WORLD_ADMIN_BIND=0.0.0.0",
		"WORLD_ADMIN_TOKEN=tokentokentokentokentoken",
		"DISABLE_PLAYER_BOTS=1",
	} {
		if !slices.Contains(env, want) {
			t.Errorf("env %v missing %q", env, want)
		}
	}

	env = parseCmdline("tsps.gateway=0 tsps.admin=0 tsps.bots=1").serverEnv("", "")
	for _, unwanted := range []string{"GATEWAY_PORT=43594", "DISABLE_PLAYER_BOTS=1"} {
		if slices.Contains(env, unwanted) {
			t.Errorf("env %v should not contain %q", env, unwanted)
		}
	}
	if !slices.Contains(env, "WEBSOCKET_PORT=43594") {
		t.Errorf("env %v missing WEBSOCKET_PORT=43594", env)
	}
}

func TestServerArgs(t *testing.T) {
	if got := defaultConfig().serverArgs("/tsps"); !slices.Equal(got, []string{"--root", "/tsps"}) {
		t.Errorf("args = %v", got)
	}
	if got := parseCmdline("tsps.no_cache=1").serverArgs("/tsps"); !slices.Contains(got, "--no-cache") {
		t.Errorf("args = %v, want --no-cache", got)
	}
}

func TestParseCmdlineRemoteAndBuilder(t *testing.T) {
	cfg := defaultConfig()
	if !cfg.SSH || cfg.SSHPort != 22 || !cfg.TSNet || cfg.TSNetHostname != "tsps-go" {
		t.Errorf("remote defaults = %+v", cfg)
	}
	if cfg.buildEnabled("runner") || !cfg.buildEnabled("builder") {
		t.Errorf("build default should follow image mode")
	}
	cfg = parseCmdline("tsps.ssh=0 tsps.ssh_port=2222 tsps.tsnet=0 " +
		"tsps.tsnet_hostname=myworld tsps.build=1 tsps.branch=dev")
	if cfg.SSH || cfg.SSHPort != 2222 || cfg.TSNet || cfg.TSNetHostname != "myworld" {
		t.Errorf("remote overrides = %+v", cfg)
	}
	if !cfg.buildEnabled("runner") {
		t.Errorf("tsps.build=1 should build even in runner image")
	}
	if got := cfg.sourceTarballURL(); got !=
		"https://codeload.github.com/fbar79470-sketch/Tsps-go/tar.gz/refs/heads/dev" {
		t.Errorf("sourceTarballURL = %q", got)
	}
	if parseCmdline("tsps.build=0").buildEnabled("builder") {
		t.Errorf("tsps.build=0 should skip builder mode")
	}
}
