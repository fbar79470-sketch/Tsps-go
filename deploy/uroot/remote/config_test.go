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
	if cfg.sshPort != 22 || cfg.tsnetHostname != "tsps-go" || cfg.tsnetDir != "/root/tsnet" {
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
		"TSPS_SSH_PORT":          "2222",
		"TSPS_SSH_PASSWORD":      "pw",
		"TSPS_AUTHORIZED_KEYS":   "/persist/authorized_keys",
		"TSPS_HOST_KEY_FILE":     "/persist/host_key",
		"TSPS_TSNET_AUTHKEY":     "tskey-auth-x",
		"TSPS_TSNET_HOSTNAME":    "myserver",
		"TSPS_TSNET_DIR":         "/data/tsnet",
		"TSPS_TSNET_CONTROL_URL": "https://headscale.example.com",
		"TSPS_PROXY_PORTS":       "43594, 8080,43594",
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
		{"TSPS_SSH_PORT": "0"},
		{"TSPS_SSH_PORT": "70000"},
		{"TSPS_SSH_PORT": "ssh"},
		{"TSPS_PROXY_PORTS": "43594,nope"},
		{"TSPS_PROXY_PORTS": "-1"},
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
