// Command uinit is the tsps-go u-root image's uinit: it brings up
// networking, optionally mounts a persistent disk, then supervises the
// game server (restarting it on crash). It is built by
// deploy/uroot/build.sh and packed into the initramfs as
// /bin/tsps-init; it is not used outside that image.
//
// Behaviour is tuned with kernel command-line parameters, all
// optional (see deploy/uroot/README.md):
//
//	tsps.gateway=0|1        RuneLite gateway on GATEWAY_PORT (default 1)
//	tsps.gateway_port=N     gateway TCP port (default 43594)
//	tsps.websocket_port=N   game WebSocket/HTTP port (default 43596
//	                        with the gateway, else 43594)
//	tsps.public_host=HOST   host advertised to clients (default: the
//	                        first non-loopback IPv4 after DHCP)
//	tsps.no_cache=1         pass --no-cache to the server
//	tsps.persist=DEV|none   ext4 disk for saves/cache/keys (default:
//	                        first of /dev/vda, /dev/sda, /dev/nvme0n1)
//	tsps.admin=0|1          WorldAdmin on 0.0.0.0:49600 with a token
//	                        (default 1; token printed to the console)
//	tsps.bots=0|1           PlayerBots (default 0 in the image)
//	tsps.dhcp=0|1           DHCP on the first ethernet interface
//	                        (default 1; static QEMU user-net fallback)
package main

import (
	"strconv"
	"strings"
)

// Config is the parsed tsps.* kernel command line.
type Config struct {
	Gateway       bool
	GatewayPort   int
	WebSocketPort int // 0 = derive from Gateway
	PublicHost    string
	NoCache       bool
	Persist       string // "" = auto-detect, "none" = RAM only
	Admin         bool
	Bots          bool
	DHCP          bool
}

func defaultConfig() Config {
	return Config{
		Gateway:     true,
		GatewayPort: 43594,
		Admin:       true,
		DHCP:        true,
	}
}

// parseCmdline extracts tsps.* parameters from a kernel command line.
// Unknown parameters (console=, uroot.*, ...) are ignored; malformed
// values keep the default rather than failing the boot.
func parseCmdline(cmdline string) Config {
	cfg := defaultConfig()
	for _, field := range strings.Fields(cmdline) {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch key {
		case "tsps.gateway":
			cfg.Gateway = parseBool(value, cfg.Gateway)
		case "tsps.gateway_port":
			cfg.GatewayPort = parsePort(value, cfg.GatewayPort)
		case "tsps.websocket_port":
			cfg.WebSocketPort = parsePort(value, cfg.WebSocketPort)
		case "tsps.public_host":
			cfg.PublicHost = value
		case "tsps.no_cache":
			cfg.NoCache = parseBool(value, cfg.NoCache)
		case "tsps.persist":
			cfg.Persist = value
		case "tsps.admin":
			cfg.Admin = parseBool(value, cfg.Admin)
		case "tsps.bots":
			cfg.Bots = parseBool(value, cfg.Bots)
		case "tsps.dhcp":
			cfg.DHCP = parseBool(value, cfg.DHCP)
		}
	}
	return cfg
}

func parseBool(value string, fallback bool) bool {
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return fallback
}

func parsePort(value string, fallback int) int {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 65535 {
		return fallback
	}
	return n
}

// websocketPort resolves the game port: explicit value wins, else
// 43596 when the gateway owns 43594, else the usual 43594.
func (c Config) websocketPort() int {
	if c.WebSocketPort != 0 {
		return c.WebSocketPort
	}
	if c.Gateway {
		return 43596
	}
	return 43594
}

// serverEnv builds the environment for the server process. publicHost
// and adminToken are resolved at boot (DHCP address / generated
// token); empty values omit the variable.
func (c Config) serverEnv(publicHost, adminToken string) []string {
	env := []string{
		"PATH=/bbin:/bin",
		"HOME=/root",
		"WEBSOCKET_PORT=" + strconv.Itoa(c.websocketPort()),
	}
	if publicHost != "" {
		env = append(env, "PUBLIC_HOST="+publicHost)
	}
	if c.Gateway {
		env = append(env,
			"GATEWAY_PORT="+strconv.Itoa(c.GatewayPort),
			"GATEWAY_BIND_HOST=0.0.0.0",
		)
	}
	if c.Admin && adminToken != "" {
		env = append(env,
			"WORLD_ADMIN_BIND=0.0.0.0",
			"WORLD_ADMIN_TOKEN="+adminToken,
		)
	}
	if !c.Bots {
		env = append(env, "DISABLE_PLAYER_BOTS=1")
	}
	return env
}

// serverArgs builds the server command line.
func (c Config) serverArgs(root string) []string {
	args := []string{"--root", root}
	if c.NoCache {
		args = append(args, "--no-cache")
	}
	return args
}
