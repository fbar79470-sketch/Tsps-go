package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Phase 173: --gateway=go|java|none (Tyler).
//
//   - go:   the in-binary Go gateway (phases 154-160).
//   - java: launch the Kotlin runelite-gateway sidecar as a child
//     process, stopped with the server.
//   - none: no gateway.
//
// Flag unset keeps the old behavior exactly: GATEWAY_PORT set means
// the Go gateway on that port, unset means no gateway. With the flag
// set, GATEWAY_PORT still chooses the port (default 43594), and
// --gateway=none wins over a set GATEWAY_PORT.

type gatewayMode string

const (
	gatewayNone gatewayMode = "none"
	gatewayGo   gatewayMode = "go"
	gatewayJava gatewayMode = "java"
)

const defaultGatewayPort = 43594

type gatewayConfig struct {
	mode gatewayMode
	port int // 0 when mode is none
}

// resolveGatewayConfig folds the --gateway flag and GATEWAY_PORT env
// into one decision. flagValue is "" when the flag was not given.
func resolveGatewayConfig(flagValue string) (gatewayConfig, error) {
	rawPort := strings.TrimSpace(os.Getenv("GATEWAY_PORT"))
	port := 0
	if rawPort != "" {
		p, err := strconv.Atoi(rawPort)
		if err != nil || p <= 0 || p > 65535 {
			return gatewayConfig{}, fmt.Errorf("invalid GATEWAY_PORT %q", rawPort)
		}
		port = p
	}
	switch gatewayMode(strings.ToLower(strings.TrimSpace(flagValue))) {
	case "":
		// Legacy: GATEWAY_PORT alone enabled the Go gateway.
		if port == 0 {
			return gatewayConfig{mode: gatewayNone}, nil
		}
		return gatewayConfig{mode: gatewayGo, port: port}, nil
	case gatewayNone:
		return gatewayConfig{mode: gatewayNone}, nil
	case gatewayGo, gatewayJava:
		if port == 0 {
			port = defaultGatewayPort
		}
		return gatewayConfig{mode: gatewayMode(strings.ToLower(strings.TrimSpace(flagValue))), port: port}, nil
	default:
		return gatewayConfig{}, fmt.Errorf("invalid --gateway %q: want go, java, or none", flagValue)
	}
}

// javaGateway is a located Java sidecar: either a launcher executable
// (the Gradle distribution's bin/tsps-gateway) or a jar run with
// `java -jar`.
type javaGateway struct {
	bin  string // launcher executable, when found
	jar  string // jar path, when found
	root string // working directory for the child
}

// javaGatewayCandidates lists where the sidecar is looked for, in
// order, after the GATEWAY_BIN / GATEWAY_JAR env overrides. Paths are
// returned as searched so the missing-sidecar error can name them.
func javaGatewayCandidates() (bins, jars []string) {
	home, _ := os.UserHomeDir()
	if home != "" {
		bins = append(bins, filepath.Join(home, "gateway", "tsps-gateway", "bin", "tsps-gateway"))
	}
	bins = append(bins,
		filepath.Join("tsps-gateway", "bin", "tsps-gateway"),
		filepath.Join("gateway", "tsps-gateway", "bin", "tsps-gateway"),
	)
	jars = append(jars, "runelite-gateway.jar")
	if home != "" {
		jars = append(jars, filepath.Join(home, "gateway", "runelite-gateway.jar"))
	}
	return bins, jars
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// gatewayRootFor derives the sidecar working directory. The Kotlin
// gateway resolves server/target.txt, .env and its RSA key relative
// to its root (the folder holding server/ and tsps-gateway/), so a
// bin/tsps-gateway launcher runs two levels up; a jar runs in its own
// directory. GATEWAY_ROOT overrides both.
func gatewayRootFor(bin, jar string) string {
	if root := os.Getenv("GATEWAY_ROOT"); root != "" {
		return root
	}
	if bin != "" {
		abs, err := filepath.Abs(bin)
		if err == nil {
			// <root>/tsps-gateway/bin/tsps-gateway -> <root>
			return filepath.Dir(filepath.Dir(filepath.Dir(abs)))
		}
		return filepath.Dir(bin)
	}
	abs, err := filepath.Abs(jar)
	if err == nil {
		return filepath.Dir(abs)
	}
	return filepath.Dir(jar)
}

// findJavaGateway locates the sidecar or returns a clear error naming
// everything searched and how to point at it.
func findJavaGateway() (*javaGateway, error) {
	if bin := os.Getenv("GATEWAY_BIN"); bin != "" {
		if !executableFile(bin) {
			return nil, fmt.Errorf("--gateway=java: GATEWAY_BIN %q is not an executable file", bin)
		}
		return &javaGateway{bin: bin, root: gatewayRootFor(bin, "")}, nil
	}
	if jar := os.Getenv("GATEWAY_JAR"); jar != "" {
		if !regularFile(jar) {
			return nil, fmt.Errorf("--gateway=java: GATEWAY_JAR %q is not a file", jar)
		}
		if err := requireJava(); err != nil {
			return nil, err
		}
		return &javaGateway{jar: jar, root: gatewayRootFor("", jar)}, nil
	}
	bins, jars := javaGatewayCandidates()
	for _, bin := range bins {
		if executableFile(bin) {
			return &javaGateway{bin: bin, root: gatewayRootFor(bin, "")}, nil
		}
	}
	for _, jar := range jars {
		if regularFile(jar) {
			if err := requireJava(); err != nil {
				return nil, err
			}
			return &javaGateway{jar: jar, root: gatewayRootFor("", jar)}, nil
		}
	}
	searched := append(append([]string{}, bins...), jars...)
	return nil, fmt.Errorf("--gateway=java: Java gateway sidecar not found (searched %s); set GATEWAY_BIN to the tsps-gateway launcher or GATEWAY_JAR to the gateway jar, or use --gateway=go", strings.Join(searched, ", "))
}

func requireJava() error {
	java := os.Getenv("JAVA_BIN")
	if java == "" {
		java = "java"
	}
	if _, err := exec.LookPath(java); err != nil {
		return fmt.Errorf("--gateway=java: %q not found on PATH (needed to run the gateway jar); install a JRE or set JAVA_BIN", java)
	}
	return nil
}

// javaGatewayProcess is the running sidecar child.
type javaGatewayProcess struct {
	cmd  *exec.Cmd
	done chan struct{} // closed when the sidecar exits
	err  error         // exit error, valid after done closes
	once sync.Once
}

// startJavaGateway launches the sidecar on cfg.port, bridging to the
// game server on gamePort. Child output goes to the server log with a
// [gateway-java] prefix.
func (s *Server) startJavaGateway(cfg gatewayConfig) (*javaGatewayProcess, error) {
	sidecar, err := findJavaGateway()
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if sidecar.bin != "" {
		cmd = exec.Command(sidecar.bin)
	} else {
		java := os.Getenv("JAVA_BIN")
		if java == "" {
			java = "java"
		}
		args := []string{}
		if opts := strings.TrimSpace(os.Getenv("JAVA_OPTS")); opts != "" {
			args = append(args, strings.Fields(opts)...)
		}
		args = append(args, "-jar", sidecar.jar)
		cmd = exec.Command(java, args...)
	}
	cmd.Dir = sidecar.root
	bindHost := os.Getenv("GATEWAY_BIND_HOST")
	if bindHost == "" {
		// Match start-server-gateway.sh: the Java gateway serves LAN
		// clients by default.
		bindHost = "0.0.0.0"
	}
	env := append([]string{}, os.Environ()...)
	env = setEnv(env, "GATEWAY_PORT", strconv.Itoa(cfg.port))
	gamePort := s.Port(0)
	env = setEnv(env, "WEBSOCKET_PORT", strconv.Itoa(gamePort))
	env = setEnv(env, "GATEWAY_BIND_HOST", bindHost)
	if _, ok := os.LookupEnv("JAVA_OPTS"); !ok && sidecar.bin != "" {
		env = setEnv(env, "JAVA_OPTS", "-Xmx512m")
	}
	cmd.Env = env
	// Own process group so Stop can signal the launcher and the JVM
	// it execs/forks together.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logR, logW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = logW
	cmd.Stderr = logW
	if err := cmd.Start(); err != nil {
		logR.Close()
		logW.Close()
		return nil, fmt.Errorf("--gateway=java: launching sidecar: %w", err)
	}
	logW.Close()
	proc := &javaGatewayProcess{cmd: cmd, done: make(chan struct{})}
	go s.pipeGatewayLog(logR)
	go func() {
		proc.err = cmd.Wait()
		close(proc.done)
		s.logger.Printf("[gateway-java] sidecar exited: %v", proc.err)
	}()
	gatewayStats.enabled.Store(true)
	gatewayStats.port.Store(int64(cfg.port))
	what := sidecar.bin
	if what == "" {
		what = sidecar.jar
	}
	s.logger.Printf("[gateway-java] sidecar pid %d (%s) on %s:%d, bridging to game port %d", cmd.Process.Pid, what, bindHost, cfg.port, gamePort)
	return proc, nil
}

func (s *Server) pipeGatewayLog(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		s.logger.Printf("[gateway-java] %s", scanner.Text())
	}
}

// stop terminates the sidecar process group, escalating to SIGKILL
// after a grace period. Safe to call once via Server.Stop.
func (p *javaGatewayProcess) stop() {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	p.once.Do(func() {
		// Negative pid signals the whole process group.
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
			<-p.done
		}
	})
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}
