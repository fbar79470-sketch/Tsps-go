package main

import (
	"reflect"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestConfigDefaults(t *testing.T) {
	cfg, err := loadConfigFrom(envFrom(nil), false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.sshPort != 22 || cfg.tsnetHostname != "osrs-go-server" || cfg.tsnetDir != "/root/tsnet" {
		t.Fatalf("defaults: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.proxyPorts, []int{43594, 43596, 49600}) {
		t.Fatalf("default proxy ports: %v", cfg.proxyPorts)
	}

	cfg, err = loadConfigFrom(envFrom(nil), true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.tsnetDir != "/persist/tsnet" {
		t.Fatalf("persist tsnet dir: %s", cfg.tsnetDir)
	}
}

func TestConfigOverrides(t *testing.T) {
	cfg, err := loadConfigFrom(envFrom(map[string]string{
		"OSRS_SSH_PORT":          "2222",
		"OSRS_SSH_PASSWORD":      "pw",
		"OSRS_AUTHORIZED_KEYS":   "/persist/authorized_keys",
		"OSRS_HOST_KEY_FILE":     "/persist/host_key",
		"OSRS_TSNET_AUTHKEY":     "tskey-auth-x",
		"OSRS_TSNET_HOSTNAME":    "myserver",
		"OSRS_TSNET_DIR":         "/data/tsnet",
		"OSRS_TSNET_CONTROL_URL": "https://headscale.example.com",
		"OSRS_PROXY_PORTS":       "43594, 8080,43594",
	}), true)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.sshPort != 2222 || cfg.password != "pw" ||
		cfg.authorizedKeysPath != "/persist/authorized_keys" ||
		cfg.hostKeyFile != "/persist/host_key" ||
		cfg.tsnetAuthKey != "tskey-auth-x" || cfg.tsnetHostname != "myserver" ||
		cfg.tsnetDir != "/data/tsnet" ||
		cfg.tsnetControlURL != "https://headscale.example.com" {
		t.Fatalf("overrides: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.proxyPorts, []int{43594, 8080}) {
		t.Fatalf("proxy ports dedupe/order: %v", cfg.proxyPorts)
	}
}

func TestConfigInvalid(t *testing.T) {
	for _, env := range []map[string]string{
		{"OSRS_SSH_PORT": "0"},
		{"OSRS_SSH_PORT": "70000"},
		{"OSRS_SSH_PORT": "ssh"},
		{"OSRS_PROXY_PORTS": "43594,nope"},
		{"OSRS_PROXY_PORTS": "-1"},
	} {
		if _, err := loadConfigFrom(envFrom(env), false); err == nil {
			t.Fatalf("env %v accepted", env)
		}
	}
}

func TestParseProxyPorts(t *testing.T) {
	cases := map[string][]int{
		"":            {43594, 43596, 49600},
		"none":        nil,
		"NONE":        nil,
		"22":          {22},
		" 80 , 443 ,": {80, 443},
		"80,80,80":    {80},
	}
	for in, want := range cases {
		got, err := parseProxyPorts(in)
		if err != nil {
			t.Fatalf("parseProxyPorts(%q): %v", in, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("parseProxyPorts(%q) = %v, want %v", in, got, want)
		}
	}
}
