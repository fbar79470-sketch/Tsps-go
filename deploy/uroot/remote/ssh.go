package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"
)

// shellCandidates is the fallback chain for the login shell: u-root's
// busybox-style build puts gosh in /bbin, other layouts in /bin.
var shellCandidates = []string{"/bbin/gosh", "/bin/gosh", "/bin/sh"}

func findShell(override string) (string, error) {
	if override != "" {
		if isExecutable(override) {
			return override, nil
		}
		return "", fmt.Errorf("OSRS_SHELL %q is not executable", override)
	}
	for _, path := range shellCandidates {
		if isExecutable(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("no shell found (tried %s)", strings.Join(shellCandidates, ", "))
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

// parseAuthorizedKeys parses authorized_keys file contents. Blank lines
// and comments are ignored; unparseable lines are counted as warnings
// and skipped rather than failing the whole file. Keys are returned as
// a set keyed by their wire-format marshaling.
func parseAuthorizedKeys(data []byte) (keys map[string]bool, warnings int) {
	keys = make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			warnings++
			continue
		}
		keys[string(key.Marshal())] = true
	}
	return keys, warnings
}

// loadAuthorizedKeys reads the configured authorized_keys file. An empty
// path or a missing file yields no keys (the caller decides whether
// that is fatal); other read errors are reported the same way, loudly.
func loadAuthorizedKeys(path string) map[string]bool {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		log.Printf("warning: cannot read authorized_keys %s: %v", path, err)
		return nil
	}
	keys, warnings := parseAuthorizedKeys(data)
	if warnings > 0 {
		log.Printf("warning: %s: skipped %d unparseable line(s)", path, warnings)
	}
	log.Printf("loaded %d authorized key(s) from %s", len(keys), path)
	return keys
}

// loadOrCreateHostKey returns the SSH host signer. With a file path it
// loads the persisted key, generating and persisting a fresh ed25519
// key on first use; an existing but unparseable file is a hard error
// (never silently replaced, which would change the host identity).
// Without a path the key is ephemeral and clients will see a new host
// key on every boot.
func loadOrCreateHostKey(path string) (ssh.Signer, error) {
	if path == "" {
		log.Printf("warning: OSRS_HOST_KEY_FILE unset; using an ephemeral host key (clients will see a new key every boot)")
		signer, _, err := generateHostKey()
		return signer, err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			return nil, fmt.Errorf("parse host key %s: %w", path, err)
		}
		log.Printf("host key loaded from %s (%s)", path, ssh.FingerprintSHA256(signer.PublicKey()))
		return signer, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read host key %s: %w", path, err)
	}
	signer, priv, err := generateHostKey()
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("marshal host key: %w", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create host key directory %s: %w", dir, err)
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create host key %s: %w", path, err)
	}
	if _, err := f.Write(pemBytes); err != nil {
		f.Close()
		return nil, fmt.Errorf("write host key %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("write host key %s: %w", path, err)
	}
	log.Printf("generated host key at %s (%s)", path, ssh.FingerprintSHA256(signer.PublicKey()))
	return signer, nil
}

func generateHostKey() (ssh.Signer, ed25519.PrivateKey, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate host key: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("generate host key: %w", err)
	}
	return signer, priv, nil
}

// sshServer is the SSH service shared by the LAN listener and the
// tsnet listener.
type sshServer struct {
	cfg   *ssh.ServerConfig
	shell string
}

// newSSHServer builds the server config. It refuses to construct a
// server with no authentication method: an open shell on the LAN or
// tailnet must never be reachable by accident.
func newSSHServer(cfg config, authorizedKeys map[string]bool, hostKey ssh.Signer, shell string) (*sshServer, error) {
	if cfg.password == "" && len(authorizedKeys) == 0 {
		return nil, errors.New("no SSH authentication configured: set OSRS_SSH_PASSWORD and/or OSRS_AUTHORIZED_KEYS (refusing to run an open SSH server)")
	}
	serverCfg := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-osrs-remote",
		MaxAuthTries:  10,
		AuthLogCallback: func(conn ssh.ConnMetadata, method string, err error) {
			if method == "none" && err != nil {
				return // clients probe with "none" first; not a failure
			}
			if err != nil {
				log.Printf("ssh auth failure: user=%q method=%s remote=%s: %v", conn.User(), method, conn.RemoteAddr(), err)
			} else {
				log.Printf("ssh auth success: user=%q method=%s remote=%s", conn.User(), method, conn.RemoteAddr())
			}
		},
	}
	if cfg.password != "" {
		want := sha256.Sum256([]byte(cfg.password))
		serverCfg.PasswordCallback = func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			got := sha256.Sum256(password)
			if subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
				return nil, nil
			}
			// Slow down online guessing a little; the handshake
			// deadline and MaxAuthTries bound it further.
			time.Sleep(200 * time.Millisecond)
			return nil, errors.New("invalid password")
		}
	}
	if len(authorizedKeys) > 0 {
		serverCfg.PublicKeyCallback = func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if authorizedKeys[string(key.Marshal())] {
				return nil, nil
			}
			return nil, errors.New("unauthorized public key")
		}
	}
	serverCfg.AddHostKey(hostKey)
	return &sshServer{cfg: serverCfg, shell: shell}, nil
}

// serve accepts SSH connections on ln until it is closed.
func (s *sshServer) serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("accept on %s: %v", ln.Addr(), err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go s.handleConn(conn)
	}
}

func (s *sshServer) handleConn(nConn net.Conn) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic handling connection from %s: %v", nConn.RemoteAddr(), r)
		}
		nConn.Close()
	}()
	// Bound the handshake so idle or slow-loris connections cannot
	// pile up; cleared once authenticated.
	nConn.SetDeadline(time.Now().Add(60 * time.Second))
	serverConn, chans, reqs, err := ssh.NewServerConn(nConn, s.cfg)
	if err != nil {
		log.Printf("ssh handshake from %s failed: %v", nConn.RemoteAddr(), err)
		return
	}
	nConn.SetDeadline(time.Time{})
	log.Printf("ssh connection: user=%q remote=%s client=%s", serverConn.User(), serverConn.RemoteAddr(), serverConn.ClientVersion())
	go handleGlobalRequests(reqs)
	for chReq := range chans {
		switch chReq.ChannelType() {
		case "session":
			ch, requests, err := chReq.Accept()
			if err != nil {
				log.Printf("accept session channel: %v", err)
				continue
			}
			go s.handleSession(serverConn, ch, requests)
		case "direct-tcpip":
			ch, requests, err := chReq.Accept()
			if err != nil {
				log.Printf("accept direct-tcpip channel: %v", err)
				continue
			}
			go handleDirectTCPIP(ch, requests, chReq.ExtraData())
		default:
			chReq.Reject(ssh.UnknownChannelType, "unsupported channel type")
		}
	}
	log.Printf("ssh disconnected: user=%q remote=%s", serverConn.User(), serverConn.RemoteAddr())
}

func handleGlobalRequests(reqs <-chan *ssh.Request) {
	for req := range reqs {
		// Answer keepalives so clients do not drop idle sessions;
		// refuse everything else (no tcpip-forward listener support).
		if req.WantReply {
			req.Reply(req.Type == "keepalive@openssh.com", nil)
		}
	}
}

// --- direct-tcpip (local port forwarding, ssh -L) ---

type directTCPIPRequest struct {
	Host       string
	Port       uint32
	OriginHost string
	OriginPort uint32
}

func handleDirectTCPIP(ch ssh.Channel, requests <-chan *ssh.Request, payload []byte) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in direct-tcpip handler: %v", r)
		}
		ch.Close()
	}()
	go ssh.DiscardRequests(requests)
	var req directTCPIPRequest
	if err := ssh.Unmarshal(payload, &req); err != nil {
		log.Printf("direct-tcpip: bad payload: %v", err)
		return
	}
	target := net.JoinHostPort(req.Host, fmt.Sprint(req.Port))
	// The caller is already authenticated and could run anything in a
	// shell, so forwarding is not restricted to loopback targets.
	upstream, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		log.Printf("direct-tcpip to %s failed: %v", target, err)
		return
	}
	defer upstream.Close()
	proxyConns(ch, upstream)
}

// proxyEndpoint is satisfied by net.Conn and ssh.Channel alike.
type proxyEndpoint interface {
	io.Reader
	io.Writer
	Close() error
}

// proxyConns copies bidirectionally between a and b until both
// directions finish, half-closing where supported.
func proxyConns(a, b proxyEndpoint) {
	done := make(chan struct{}, 2)
	copyOne := func(dst, src proxyEndpoint) {
		io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		} else {
			dst.Close()
		}
		done <- struct{}{}
	}
	go copyOne(a, b)
	go copyOne(b, a)
	<-done
	<-done
}

// --- sessions ---

type ptyRequest struct {
	Term     string
	Columns  uint32
	Rows     uint32
	WidthPx  uint32
	HeightPx uint32
	Modelist string
}

type windowChangeRequest struct {
	Columns  uint32
	Rows     uint32
	WidthPx  uint32
	HeightPx uint32
}

type envRequest struct {
	Name  string
	Value string
}

type execRequest struct {
	Command string
}

type signalRequest struct {
	Signal string
}

type exitStatusRequest struct {
	Status uint32
}

type session struct {
	srv  *sshServer
	user string
	ch   ssh.Channel

	mu      sync.Mutex
	term    string
	ptyReq  *ptyRequest
	started bool
	cmd     *exec.Cmd
	ptmx    *os.File
	done    chan struct{} // closed when the command exits
}

func (s *sshServer) handleSession(conn *ssh.ServerConn, ch ssh.Channel, requests <-chan *ssh.Request) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in session handler: %v", r)
		}
		ch.Close()
	}()
	sess := &session{srv: s, user: conn.User(), ch: ch, done: make(chan struct{})}
	for req := range requests {
		sess.handleRequest(req)
	}
	// Requests channel closed: the client went away (or we closed the
	// channel after the command finished). Do not leave a shell or
	// command running behind a dead connection.
	sess.mu.Lock()
	cmd, started := sess.cmd, sess.started
	sess.mu.Unlock()
	if started && cmd != nil && cmd.Process != nil {
		select {
		case <-sess.done:
		default:
			log.Printf("ssh session ended with command still running; killing pid %d", cmd.Process.Pid)
			killProcessGroup(cmd)
		}
	}
}

func (sess *session) handleRequest(req *ssh.Request) {
	switch req.Type {
	case "pty-req":
		var p ptyRequest
		if err := ssh.Unmarshal(req.Payload, &p); err != nil {
			req.Reply(false, nil)
			return
		}
		sess.mu.Lock()
		sess.ptyReq = &p
		if p.Term != "" {
			sess.term = p.Term
		}
		sess.mu.Unlock()
		req.Reply(true, nil)
	case "window-change":
		var w windowChangeRequest
		if err := ssh.Unmarshal(req.Payload, &w); err != nil {
			return
		}
		sess.mu.Lock()
		if sess.ptyReq != nil {
			sess.ptyReq.Columns, sess.ptyReq.Rows = w.Columns, w.Rows
			sess.ptyReq.WidthPx, sess.ptyReq.HeightPx = w.WidthPx, w.HeightPx
		}
		ptmx := sess.ptmx
		sess.mu.Unlock()
		if ptmx != nil {
			pty.Setsize(ptmx, &pty.Winsize{
				Rows: uint16(w.Rows), Cols: uint16(w.Columns),
				X: uint16(w.WidthPx), Y: uint16(w.HeightPx),
			})
		}
		// window-change never wants a reply.
	case "env":
		var e envRequest
		if err := ssh.Unmarshal(req.Payload, &e); err != nil {
			req.Reply(false, nil)
			return
		}
		// Only TERM is passed through; arbitrary client env is not
		// trusted into the shell.
		if e.Name == "TERM" && e.Value != "" {
			sess.mu.Lock()
			sess.term = e.Value
			sess.mu.Unlock()
			req.Reply(true, nil)
		} else {
			req.Reply(false, nil)
		}
	case "shell":
		if !sess.markStarted() {
			req.Reply(false, nil)
			return
		}
		req.Reply(true, nil)
		go sess.run(nil)
	case "exec":
		var e execRequest
		if err := ssh.Unmarshal(req.Payload, &e); err != nil {
			req.Reply(false, nil)
			return
		}
		if !sess.markStarted() {
			req.Reply(false, nil)
			return
		}
		req.Reply(true, nil)
		cmd := e.Command
		go sess.run(&cmd)
	case "signal":
		var sig signalRequest
		if err := ssh.Unmarshal(req.Payload, &sig); err == nil {
			sess.forwardSignal(sig.Signal)
		}
	default:
		if req.WantReply {
			req.Reply(false, nil)
		}
	}
}

func (sess *session) markStarted() bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.started {
		return false
	}
	sess.started = true
	return true
}

var sshSignals = map[string]syscall.Signal{
	"HUP": syscall.SIGHUP, "INT": syscall.SIGINT, "QUIT": syscall.SIGQUIT,
	"TERM": syscall.SIGTERM, "KILL": syscall.SIGKILL, "USR1": syscall.SIGUSR1,
	"USR2": syscall.SIGUSR2, "PIPE": syscall.SIGPIPE, "ALRM": syscall.SIGALRM,
	"CONT": syscall.SIGCONT, "STOP": syscall.SIGSTOP, "TSTP": syscall.SIGTSTP,
}

func (sess *session) forwardSignal(name string) {
	sig, ok := sshSignals[name]
	if !ok {
		return
	}
	sess.mu.Lock()
	cmd := sess.cmd
	sess.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Signal(sig)
	}
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	// Commands run in their own session/process group (pty.Start and
	// Setsid below), so a negative pid takes down children too.
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		cmd.Process.Kill()
	}
}

// run executes the shell (command == nil) or `shell -c command`, with a
// PTY if the client requested one, then reports exit-status and closes
// the channel.
func (sess *session) run(command *string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic running session command: %v", r)
		}
		// done before Close: closing the channel ends the request
		// loop, which checks done to decide whether to kill.
		close(sess.done)
		sess.ch.Close()
	}()

	sess.mu.Lock()
	ptyReq, term := sess.ptyReq, sess.term
	sess.mu.Unlock()

	var cmd *exec.Cmd
	if command == nil {
		cmd = exec.Command(sess.srv.shell)
	} else {
		cmd = exec.Command(sess.srv.shell, "-c", *command)
	}
	cmd.Env = sessionEnv(term, sess.user)
	if _, err := os.Stat("/root"); err == nil {
		cmd.Dir = "/root"
	} else {
		cmd.Dir = "/"
	}

	sess.mu.Lock()
	sess.cmd = cmd
	sess.mu.Unlock()

	var err error
	if ptyReq != nil {
		err = sess.runPTY(cmd, ptyReq)
	} else {
		err = sess.runPipes(cmd)
	}
	status := exitStatus(err)
	sess.ch.SendRequest("exit-status", false, ssh.Marshal(exitStatusRequest{Status: uint32(status)}))
}

func (sess *session) runPTY(cmd *exec.Cmd, ptyReq *ptyRequest) error {
	size := &pty.Winsize{
		Rows: uint16(ptyReq.Rows), Cols: uint16(ptyReq.Columns),
		X: uint16(ptyReq.WidthPx), Y: uint16(ptyReq.HeightPx),
	}
	if size.Rows == 0 {
		size.Rows = 24
	}
	if size.Cols == 0 {
		size.Cols = 80
	}
	ptmx, err := pty.StartWithSize(cmd, size)
	if err != nil {
		fmt.Fprintf(sess.ch.Stderr(), "osrs-remote: start shell: %v\r\n", err)
		return err
	}
	sess.mu.Lock()
	sess.ptmx = ptmx
	sess.mu.Unlock()
	defer ptmx.Close()

	go func() {
		io.Copy(ptmx, sess.ch)
		// Client EOF: nudge the shell with ^D so an interactive
		// session can exit instead of hanging on a dead channel.
		ptmx.Write([]byte{4})
	}()
	io.Copy(sess.ch, ptmx)
	return cmd.Wait()
}

func (sess *session) runPipes(cmd *exec.Cmd) error {
	cmd.Stdin = sess.ch
	cmd.Stdout = sess.ch
	cmd.Stderr = sess.ch.Stderr()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(sess.ch.Stderr(), "osrs-remote: start shell: %v\n", err)
		return err
	}
	return cmd.Wait()
}

func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
	}
	return 1
}

// sessionEnv builds the shell environment: inherit the supervisor's
// environment, guarantee a PATH that includes the u-root command dirs,
// and pass through the client's TERM.
func sessionEnv(term, user string) []string {
	if term == "" {
		term = "xterm"
	}
	env := make(map[string]string)
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	// Do not leak our own secrets into shells.
	delete(env, "OSRS_SSH_PASSWORD")
	delete(env, "OSRS_TSNET_AUTHKEY")
	if env["PATH"] == "" {
		env["PATH"] = "/bbin:/bin:/usr/bin:/sbin:/usr/sbin"
	} else if !strings.Contains(env["PATH"], "/bbin") {
		env["PATH"] = "/bbin:" + env["PATH"]
	}
	if env["HOME"] == "" {
		env["HOME"] = "/root"
	}
	env["TERM"] = term
	if user != "" {
		env["USER"] = user
		env["LOGNAME"] = user
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}
