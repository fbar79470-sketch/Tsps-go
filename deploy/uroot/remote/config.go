package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// config is everything osrs-remote needs, sourced from the environment
// only. The supervisor (osrs-init) is expected to set these from the
// kernel command line / persist disk; nothing is read from files except
// the authorized_keys and host key paths named here.
type config struct {
	sshPort            int
	password           string
	authorizedKeysPath string
	hostKeyFile        string
	shell              string // optional override; empty = autodetect gosh/sh

	tsnetAuthKey    string
	tsnetHostname   string
	tsnetDir        string
	tsnetControlURL string

	proxyPorts []int
}

const (
	defaultSSHPort       = 22
	defaultTSNetHostname = "osrs-go-server"
	defaultProxyPorts    = "43594,43596,49600"
)

// loadConfig reads the process environment.
func loadConfig() (config, error) {
	_, persistErr := os.Stat("/persist")
	return loadConfigFrom(os.Getenv, persistErr == nil)
}

// loadConfigFrom is loadConfig with injectable inputs for tests.
// persistExists reports whether /persist is present, which decides the
// default tsnet state directory.
func loadConfigFrom(getenv func(string) string, persistExists bool) (config, error) {
	cfg := config{
		sshPort:            defaultSSHPort,
		password:           getenv("OSRS_SSH_PASSWORD"),
		authorizedKeysPath: getenv("OSRS_AUTHORIZED_KEYS"),
		hostKeyFile:        getenv("OSRS_HOST_KEY_FILE"),
		shell:              getenv("OSRS_SHELL"),

		tsnetAuthKey:    getenv("OSRS_TSNET_AUTHKEY"),
		tsnetHostname:   getenv("OSRS_TSNET_HOSTNAME"),
		tsnetDir:        getenv("OSRS_TSNET_DIR"),
		tsnetControlURL: getenv("OSRS_TSNET_CONTROL_URL"),
	}
	if cfg.tsnetHostname == "" {
		cfg.tsnetHostname = defaultTSNetHostname
	}
	if cfg.tsnetDir == "" {
		if persistExists {
			cfg.tsnetDir = "/persist/tsnet"
		} else {
			cfg.tsnetDir = "/root/tsnet"
		}
	}
	if v := getenv("OSRS_SSH_PORT"); v != "" {
		port, err := parsePort(v)
		if err != nil {
			return config{}, fmt.Errorf("OSRS_SSH_PORT: %w", err)
		}
		cfg.sshPort = port
	}
	ports, err := parseProxyPorts(getenv("OSRS_PROXY_PORTS"))
	if err != nil {
		return config{}, fmt.Errorf("OSRS_PROXY_PORTS: %w", err)
	}
	cfg.proxyPorts = ports
	return cfg, nil
}

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("invalid port %q", s)
	}
	return n, nil
}

// parseProxyPorts parses the comma-separated OSRS_PROXY_PORTS list.
// Empty means the default set; "none" disables tailnet TCP proxies.
func parseProxyPorts(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = defaultProxyPorts
	}
	if strings.EqualFold(s, "none") {
		return nil, nil
	}
	var ports []int
	seen := make(map[int]bool)
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		port, err := parsePort(part)
		if err != nil {
			return nil, err
		}
		if !seen[port] {
			seen[port] = true
			ports = append(ports, port)
		}
	}
	return ports, nil
}
