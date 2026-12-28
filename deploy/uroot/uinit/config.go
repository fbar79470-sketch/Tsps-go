// Command uinit is the osrs-go-server u-root image's uinit: it brings up
// networking, optionally mounts a persistent disk, then supervises the
// game server (restarting it on crash). It is built by
// deploy/uroot/build.sh and packed into the initramfs as
// /bin/osrs-init; it is not used outside that image.
//
// Behaviour is tuned with kernel command-line parameters, all
// optional (see deploy/uroot/README.md):
//
//	osrs.gateway=0|1        RuneLite gateway on GATEWAY_PORT (default 1)
//	osrs.gateway_port=N     gateway TCP port (default 43594)
//	osrs.websocket_port=N   game WebSocket/HTTP port (default 43596
//	                        with the gateway, else 43594)
//	osrs.public_host=HOST   host advertised to clients (default: the
//	                        first non-loopback IPv4 after DHCP)
//	osrs.no_cache=1         pass --no-cache to the server
//	osrs.persist=DEV|none   ext4 disk for saves/cache/keys (default:
//	                        first of /dev/vda, /dev/sda, /dev/nvme0n1)
//	osrs.admin=0|1          WorldAdmin on 0.0.0.0:49600 with a token
//	                        (default 1; token printed to the console)
//	osrs.bots=0|1           PlayerBots (default 0 in the image)
//	osrs.dhcp=0|1           DHCP on the first ethernet interface
//	                        (default 1; static QEMU user-net fallback)
//	osrs.ssh=0|1            SSH server (default 1; password printed
//	                        to the console, persisted on the disk)
//	osrs.ssh_port=N         SSH TCP port (default 22)
//	osrs.tsnet=0|1          embedded Tailscale (tsnet); only starts
//	                        with an auth key (default 1)
//	osrs.tsnet_authkey=KEY  Tailscale auth key (or the file
//	                        /persist/tsnet-authkey; cmdline is
//	                        visible in /proc, prefer the file)
//	osrs.tsnet_hostname=H   tailnet hostname (default osrs-go-server)
//	osrs.tsnet_control_url=U  control server (Headscale) URL
//	osrs.build=0|1          builder images: download latest source
//	                        and build the server on boot (default:
//	                        on in builder images, off in runner)
//	osrs.repo=OWNER/NAME    GitHub repo for builder mode
//	osrs.branch=NAME        branch for builder mode (default main)
package main

import (
	"strconv"
	"strings"
)

// Config is the parsed osrs.* kernel command line.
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
	SSH           bool
	SSHPort       int
	TSNet         bool
	TSNetAuthKey  string
	TSNetHostname string
	TSNetControl  string
	Build         *bool // nil = image default (builder vs runner)
	Repo          string
	Branch        string
}

func defaultConfig() Config {
	return Config{
		Gateway:       true,
		GatewayPort:   43594,
		Admin:         true,
		DHCP:          true,
		SSH:           true,
		SSHPort:       22,
		TSNet:         true,
		TSNetHostname: "osrs-go-server",
		Repo:          "fbar79470-sketch/osrs-go-server",
		Branch:        "main",
	}
}

// parseCmdline extracts osrs.* parameters from a kernel command line.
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
		case "osrs.gateway":
			cfg.Gateway = parseBool(value, cfg.Gateway)
		case "osrs.gateway_port":
			cfg.GatewayPort = parsePort(value, cfg.GatewayPort)
		case "osrs.websocket_port":
			cfg.WebSocketPort = parsePort(value, cfg.WebSocketPort)
		case "osrs.public_host":
			cfg.PublicHost = value
		case "osrs.no_cache":
			cfg.NoCache = parseBool(value, cfg.NoCache)
		case "osrs.persist":
			cfg.Persist = value
		case "osrs.admin":
			cfg.Admin = parseBool(value, cfg.Admin)
		case "osrs.bots":
			cfg.Bots = parseBool(value, cfg.Bots)
		case "osrs.dhcp":
			cfg.DHCP = parseBool(value, cfg.DHCP)
		case "osrs.ssh":
			cfg.SSH = parseBool(value, cfg.SSH)
		case "osrs.ssh_port":
			cfg.SSHPort = parsePort(value, cfg.SSHPort)
		case "osrs.tsnet":
			cfg.TSNet = parseBool(value, cfg.TSNet)
		case "osrs.tsnet_authkey":
			cfg.TSNetAuthKey = value
		case "osrs.tsnet_hostname":
			cfg.TSNetHostname = value
		case "osrs.tsnet_control_url":
			cfg.TSNetControl = value
		case "osrs.build":
			b := parseBool(value, false)
			cfg.Build = &b
		case "osrs.repo":
			cfg.Repo = value
		case "osrs.branch":
			cfg.Branch = value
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

// buildEnabled resolves builder mode: explicit osrs.build wins,
// else the image mode marker ("builder" images build on boot).
func (c Config) buildEnabled(imageMode string) bool {
	if c.Build != nil {
		return *c.Build
	}
	return imageMode == "builder"
}

// sourceTarballURL is the GitHub snapshot the builder downloads.
// There is no git binary in the image; a branch tarball is the
// "pull latest" equivalent (no history, no .git).
func (c Config) sourceTarballURL() string {
	return "https://codeload.github.com/" + c.Repo +
		"/tar.gz/refs/heads/" + c.Branch
}
