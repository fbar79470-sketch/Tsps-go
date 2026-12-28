//go:build linux

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	serverRoot  = "/osrs"
	serverBin   = "/bin/server"
	persistRoot = "/persist"
)

func main() {
	log.SetPrefix("[osrs-init] ")
	log.SetFlags(log.LstdFlags)
	if err := run(); err != nil {
		log.Fatalf("%v", err)
	}
}

func run() error {
	cmdline, _ := os.ReadFile("/proc/cmdline")
	cfg := parseCmdline(string(cmdline))
	log.Printf("osrs-go-server u-root image: gateway=%v websocket=%d no-cache=%v bots=%v",
		cfg.Gateway, cfg.websocketPort(), cfg.NoCache, cfg.Bots)

	ensureBaseMounts()
	if cfg.DHCP {
		bringUpNetwork()
		ensureDNS()
	}
	publicHost := cfg.PublicHost
	if publicHost == "" {
		publicHost = firstIPv4()
	}
	if publicHost == "" {
		publicHost = "127.0.0.1"
		log.Printf("WARNING: no network address found; PUBLIC_HOST=%s (clients off-box will not reach the server)", publicHost)
	}

	persisted := mountPersist(cfg)
	linkState(persisted)

	adminToken := ""
	if cfg.Admin {
		adminToken = loadOrCreateToken(persisted)
	}

	sshPassword := ""
	if cfg.SSH {
		sshPassword = loadOrCreateSecret(persisted, "ssh-password")
		startRemote(cfg, persisted, sshPassword)
	}

	bin := serverBin
	mode := imageMode()
	if cfg.buildEnabled(mode) {
		workRoot := "/root/builder"
		if persisted {
			workRoot = filepath.Join(persistRoot, "builder")
		}
		_ = os.MkdirAll(workRoot, 0o755)
		if built, err := buildLatest(cfg, workRoot); err != nil {
			log.Printf("WARNING: builder failed (%v); falling back to prebuilt %s", err, serverBin)
		} else {
			bin = built
		}
	}

	printBanner(cfg, publicHost, adminToken, persisted, sshPassword, mode, bin)
	return supervise(cfg, publicHost, adminToken, bin)
}

// ensureBaseMounts covers kernels/setups where u-root's init has not
// already mounted the pseudo-filesystems. Failures are non-fatal:
// the mounts usually already exist.
func ensureBaseMounts() {
	for _, m := range []struct{ src, dst, fstype string }{
		{"proc", "/proc", "proc"},
		{"sysfs", "/sys", "sysfs"},
		{"devtmpfs", "/dev", "devtmpfs"},
		{"tmpfs", "/tmp", "tmpfs"},
	} {
		_ = os.MkdirAll(m.dst, 0o755)
		if err := syscall.Mount(m.src, m.dst, m.fstype, 0, ""); err != nil {
			log.Printf("mount %s on %s: %v (continuing)", m.fstype, m.dst, err)
		}
	}
	_ = os.MkdirAll("/root", 0o700)
	// Go's resolver and TLS stack want these; DHCP may rewrite
	// resolv.conf, the CA bundle is packed into the image.
	if _, err := os.Stat("/etc/resolv.conf"); err != nil {
		_ = os.MkdirAll("/etc", 0o755)
		_ = os.WriteFile("/etc/resolv.conf", []byte("nameserver 10.0.2.3\nnameserver 1.1.1.1\n"), 0o644)
	}
}

// bringUpNetwork runs u-root's dhclient on the first ethernet
// interface, falling back to QEMU user-net static addressing
// (10.0.2.15/24, gateway 10.0.2.2, DNS 10.0.2.3) when DHCP fails or
// no dhclient is packed.
func bringUpNetwork() {
	iface := firstEthernet()
	if iface == "" {
		log.Printf("WARNING: no ethernet interface found (kernel may lack the NIC driver; see deploy/uroot/README.md)")
		return
	}
	runCmd("/bbin/ip", "link", "set", "lo", "up")
	runCmd("/bbin/ip", "link", "set", iface, "up")

	if _, err := os.Stat("/bbin/dhclient"); err == nil {
		log.Printf("DHCP on %s ...", iface)
		cmd := exec.Command("/bbin/dhclient", "-ipv6=false", "-timeout=5", "-retry=2", iface)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err == nil && firstIPv4() != "" {
			log.Printf("DHCP done: %s", firstIPv4())
			return
		} else {
			log.Printf("DHCP failed (%v); trying static QEMU user-net address", err)
		}
	}
	// QEMU -netdev user defaults, including its DNS proxy. A failed
	// DHCP attempt may have left an unusable resolv.conf behind.
	runCmd("/bbin/ip", "addr", "add", "10.0.2.15/24", "dev", iface)
	runCmd("/bbin/ip", "route", "add", "default", "via", "10.0.2.2")
	_ = os.WriteFile("/etc/resolv.conf", []byte("nameserver 10.0.2.3\n"), 0o644)
	if firstIPv4() == "" {
		log.Printf("WARNING: static address also failed; networking may be down")
	}
}

// ensureDNS probes name resolution (the cache download needs it).
// DHCP under QEMU user networking can hand out a DNS server that is
// unreachable from the guest; if the probe fails, fall back to the
// QEMU user-net DNS proxy address and probe again.
func ensureDNS() {
	probe := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, err := net.DefaultResolver.LookupHost(ctx, "archive.openrs2.org")
		return err
	}
	if err := probe(); err == nil {
		return
	} else {
		log.Printf("DNS probe failed (%v); trying QEMU user-net DNS 10.0.2.3", err)
	}
	_ = os.MkdirAll("/etc", 0o755)
	_ = os.WriteFile("/etc/resolv.conf", []byte("nameserver 10.0.2.3\nnameserver 1.1.1.1\n"), 0o644)
	if err := probe(); err != nil {
		log.Printf("WARNING: DNS still failing (%v); cache download will fail", err)
	}
}

func firstEthernet() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(iface.Name, "e") {
			return iface.Name
		}
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback == 0 {
			return iface.Name
		}
	}
	return ""
}

func firstIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				if ip4 := ipnet.IP.To4(); ip4 != nil {
					return ip4.String()
				}
			}
		}
	}
	return ""
}

// mountPersist mounts the optional ext4 state disk at /persist and
// reports whether state will survive a reboot. Without a disk the
// image is RAM-only: saves, the downloaded cache, the gateway RSA
// key, and the WorldAdmin token all vanish on reboot.
func mountPersist(cfg Config) bool {
	if cfg.Persist == "none" {
		log.Printf("osrs.persist=none: RAM-only state")
		return false
	}
	devices := []string{cfg.Persist}
	if cfg.Persist == "" {
		devices = []string{"/dev/vda", "/dev/sda", "/dev/nvme0n1"}
	}
	for _, dev := range devices {
		if _, err := os.Stat(dev); err != nil {
			continue
		}
		_ = os.MkdirAll(persistRoot, 0o755)
		if err := syscall.Mount(dev, persistRoot, "ext4", 0, ""); err != nil {
			log.Printf("mount %s (ext4) on %s: %v", dev, persistRoot, err)
			continue
		}
		log.Printf("persistent state on %s mounted at %s", dev, persistRoot)
		return true
	}
	log.Printf("WARNING: no persistent disk found; saves/cache/keys are RAM-only and lost on reboot")
	return false
}

// linkState points the server's writable paths at /persist when
// available, so the read-only-ish initramfs layout still keeps
// state. The definitions themselves stay in the image.
func linkState(persisted bool) {
	if !persisted {
		for _, dir := range []string{
			filepath.Join(serverRoot, "data", "saves"),
			filepath.Join(serverRoot, "caches"),
			filepath.Join(serverRoot, "keys"),
		} {
			_ = os.MkdirAll(dir, 0o755)
		}
		return
	}
	links := map[string]string{
		filepath.Join(serverRoot, "data", "saves"): filepath.Join(persistRoot, "saves"),
		filepath.Join(serverRoot, "caches"):        filepath.Join(persistRoot, "caches"),
		filepath.Join(serverRoot, "keys"):          filepath.Join(persistRoot, "keys"),
	}
	for link, target := range links {
		_ = os.MkdirAll(target, 0o755)
		_ = os.MkdirAll(filepath.Dir(link), 0o755)
		_ = os.RemoveAll(link)
		if err := os.Symlink(target, link); err != nil {
			log.Printf("symlink %s -> %s: %v", link, target, err)
		}
	}
}

// loadOrCreateToken returns the WorldAdmin token, persisted on the
// state disk when there is one. The token is printed to the console
// by printBanner: the console is the operator's, and the panel is
// useless without it.
func loadOrCreateToken(persisted bool) string {
	if persisted {
		path := filepath.Join(persistRoot, "world-admin.token")
		if body, err := os.ReadFile(path); err == nil {
			if token := strings.TrimSpace(string(body)); len(token) >= 24 {
				return token
			}
		}
		token := generateToken()
		if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
			log.Printf("saving WorldAdmin token: %v", err)
		}
		return token
	}
	return generateToken()
}

func generateToken() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("generating WorldAdmin token: %v", err)
	}
	return hex.EncodeToString(buf)
}

// imageMode reads the marker build.sh baked in ("runner" or
// "builder"); missing marker means runner.
func imageMode() string {
	body, err := os.ReadFile("/etc/osrs-mode")
	if err != nil {
		return "runner"
	}
	if mode := strings.TrimSpace(string(body)); mode != "" {
		return mode
	}
	return "runner"
}

// loadOrCreateSecret is loadOrCreateToken for other console-printed
// secrets (the SSH password): persisted on the state disk when
// there is one.
func loadOrCreateSecret(persisted bool, name string) string {
	if persisted {
		path := filepath.Join(persistRoot, name)
		if body, err := os.ReadFile(path); err == nil {
			if secret := strings.TrimSpace(string(body)); len(secret) >= 16 {
				return secret
			}
		}
		secret := generateToken()
		if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
			log.Printf("saving %s: %v", name, err)
		}
		return secret
	}
	return generateToken()
}

// startRemote launches /bin/osrs-remote (SSH server + optional
// tsnet) in the background, restarting it if it exits. SSH is how
// the operator gets a shell on a headless image; tsnet additionally
// puts SSH and the game ports on the tailnet (NAT traversal)
// when an auth key is configured via osrs.tsnet_authkey or
// /persist/tsnet-authkey.
func startRemote(cfg Config, persisted bool, sshPassword string) {
	if _, err := os.Stat("/bin/osrs-remote"); err != nil {
		log.Printf("WARNING: /bin/osrs-remote missing; SSH/tsnet unavailable")
		return
	}
	authKey := ""
	if cfg.TSNet {
		authKey = cfg.TSNetAuthKey
		if authKey == "" && persisted {
			if body, err := os.ReadFile(filepath.Join(persistRoot, "tsnet-authkey")); err == nil {
				authKey = strings.TrimSpace(string(body))
			}
		}
		if authKey == "" {
			log.Printf("tsnet: no auth key (osrs.tsnet_authkey or /persist/tsnet-authkey); tailnet disabled, LAN SSH only")
		}
	}
	env := []string{
		"PATH=/bbin:/bin",
		"HOME=/root",
		"OSRS_SSH_PORT=" + fmt.Sprint(cfg.SSHPort),
		"OSRS_SSH_PASSWORD=" + sshPassword,
	}
	proxyPorts := []string{fmt.Sprint(cfg.websocketPort())}
	if cfg.Gateway {
		proxyPorts = append([]string{fmt.Sprint(cfg.GatewayPort)}, proxyPorts...)
	}
	if cfg.Admin {
		proxyPorts = append(proxyPorts, "49600")
	}
	env = append(env, "OSRS_PROXY_PORTS="+strings.Join(proxyPorts, ","))
	if persisted {
		env = append(env,
			"OSRS_AUTHORIZED_KEYS="+filepath.Join(persistRoot, "authorized_keys"),
			"OSRS_HOST_KEY_FILE="+filepath.Join(persistRoot, "ssh-host-key"),
			"OSRS_TSNET_DIR="+filepath.Join(persistRoot, "tsnet"),
		)
	}
	if authKey != "" {
		env = append(env,
			"OSRS_TSNET_AUTHKEY="+authKey,
			"OSRS_TSNET_HOSTNAME="+cfg.TSNetHostname,
		)
		if cfg.TSNetControl != "" {
			env = append(env, "OSRS_TSNET_CONTROL_URL="+cfg.TSNetControl)
		}
	}
	go func() {
		for {
			cmd := exec.Command("/bin/osrs-remote")
			cmd.Env = env
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				log.Printf("osrs-remote exited: %v; restarting in 5s", err)
			} else {
				log.Printf("osrs-remote exited cleanly; restarting in 5s")
			}
			time.Sleep(5 * time.Second)
		}
	}()
}

func printBanner(cfg Config, publicHost, adminToken string, persisted bool, sshPassword, mode, bin string) {
	fmt.Println("============================================================")
	fmt.Printf("osrs-go-server (u-root %s image, server %s)\n", mode, bin)
	fmt.Printf("  game WebSocket/HTTP : %s:%d\n", publicHost, cfg.websocketPort())
	if cfg.Gateway {
		fmt.Printf("  RuneLite gateway    : %s:%d (JS5+login+game)\n", publicHost, cfg.GatewayPort)
		fmt.Printf("  jav_config          : http://%s:%d/gateway/jav_config.ws\n", publicHost, cfg.websocketPort())
		fmt.Println("  gateway RSA modulus : printed in the server log at startup")
	}
	if cfg.Admin && adminToken != "" {
		fmt.Printf("  WorldAdmin          : http://%s:49600/?token=%s\n", publicHost, adminToken)
	}
	if cfg.SSH && sshPassword != "" {
		fmt.Printf("  SSH                 : ssh -p %d root@%s (password %s)\n", cfg.SSHPort, publicHost, sshPassword)
		fmt.Println("                        (or a key in /persist/authorized_keys)")
	}
	if cfg.TSNet {
		fmt.Printf("  tsnet               : hostname %s when an auth key is configured\n", cfg.TSNetHostname)
	}
	if persisted {
		fmt.Println("  state               : persistent disk at /persist")
	} else {
		fmt.Println("  state               : RAM only (lost on reboot)")
	}
	if !cfg.NoCache {
		fmt.Println("  first start downloads the rev-242 cache from OpenRS2")
	}
	fmt.Println("============================================================")
}

// supervise runs the server, restarting it after a crash with a
// short backoff. SIGINT/SIGTERM are forwarded for a graceful
// shutdown (saves flushed), then uinit exits and u-root drops to a
// shell on the console.
func supervise(cfg Config, publicHost, adminToken, bin string) error {
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	for attempt := 1; ; attempt++ {
		cmd := exec.Command(bin, cfg.serverArgs(serverRoot)...)
		cmd.Dir = serverRoot
		cmd.Env = cfg.serverEnv(publicHost, adminToken)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("starting %s: %w", bin, err)
		}
		log.Printf("server started (pid %d, attempt %d)", cmd.Process.Pid, attempt)

		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		select {
		case sig := <-signals:
			log.Printf("caught %s; forwarding to server", sig)
			_ = cmd.Process.Signal(sig)
			<-done
			return nil
		case err := <-done:
			if err == nil {
				log.Printf("server exited cleanly")
				return nil
			}
			backoff := min(2*time.Second<<min(attempt-1, 4), 30*time.Second)
			log.Printf("server exited: %v; restarting in %s (Ctrl-C to stop)", err, backoff)
			select {
			case <-signals:
				return nil
			case <-time.After(backoff):
			}
		}
	}
}

func runCmd(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Printf("%s %s: %v", name, strings.Join(args, " "), err)
	}
}
