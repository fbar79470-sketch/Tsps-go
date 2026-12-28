package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestParseAuthorizedKeys(t *testing.T) {
	k1 := testSigner(t)
	k2 := testSigner(t)
	data := []byte(strings.Join([]string{
		"# a comment",
		"",
		strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k1.PublicKey()))) + " user@host",
		"restrict " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k2.PublicKey()))),
		"this is not a key",
		"ssh-ed25519 not-base64!!!",
		"   ",
	}, "\n"))
	keys, warnings := parseAuthorizedKeys(data)
	if len(keys) != 2 {
		t.Fatalf("got %d keys, want 2", len(keys))
	}
	if warnings != 2 {
		t.Fatalf("got %d warnings, want 2", warnings)
	}
	if !keys[string(k1.PublicKey().Marshal())] || !keys[string(k2.PublicKey().Marshal())] {
		t.Fatal("parsed keys do not match generated keys")
	}
	if keys, warnings := parseAuthorizedKeys(nil); len(keys) != 0 || warnings != 0 {
		t.Fatalf("empty input: got %d keys %d warnings", len(keys), warnings)
	}
}

func TestNoAuthRefused(t *testing.T) {
	if _, err := newSSHServer(config{}, nil, testSigner(t), "/bin/sh"); err == nil {
		t.Fatal("server with no auth method was accepted")
	}
	if _, err := newSSHServer(config{password: "x"}, nil, testSigner(t), "/bin/sh"); err != nil {
		t.Fatalf("password-only server refused: %v", err)
	}
	keys := map[string]bool{string(testSigner(t).PublicKey().Marshal()): true}
	if _, err := newSSHServer(config{}, keys, testSigner(t), "/bin/sh"); err != nil {
		t.Fatalf("key-only server refused: %v", err)
	}
}

// startTestServer runs the SSH server on a loopback ephemeral port
// with /bin/sh as the shell.
func startTestServer(t *testing.T, cfg config, keys map[string]bool) string {
	t.Helper()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on test host")
	}
	srv, err := newSSHServer(cfg, keys, testSigner(t), "/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go srv.serve(ln)
	return ln.Addr().String()
}

func dial(t *testing.T, addr string, auth ssh.AuthMethod) (*ssh.Client, error) {
	t.Helper()
	return ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{auth},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
}

func TestPasswordAuthAndExec(t *testing.T) {
	addr := startTestServer(t, config{password: "correct horse"}, nil)

	if _, err := dial(t, addr, ssh.Password("wrong")); err == nil {
		t.Fatal("wrong password accepted")
	}
	client, err := dial(t, addr, ssh.Password("correct horse"))
	if err != nil {
		t.Fatalf("right password rejected: %v", err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	out, err := sess.Output("echo hello-from-exec")
	if err != nil {
		t.Fatalf("exec failed: %v", err)
	}
	if strings.TrimSpace(string(out)) != "hello-from-exec" {
		t.Fatalf("exec output = %q", out)
	}

	sess, err = client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	err = sess.Run("exit 3")
	exitErr, ok := err.(*ssh.ExitError)
	if !ok || exitErr.ExitStatus() != 3 {
		t.Fatalf("exit status: got %v, want ExitError(3)", err)
	}
}

func TestPublicKeyAuthExecAndShell(t *testing.T) {
	clientKey := testSigner(t)
	keys := map[string]bool{string(clientKey.PublicKey().Marshal()): true}
	addr := startTestServer(t, config{}, keys)

	if _, err := dial(t, addr, ssh.PublicKeys(testSigner(t))); err == nil {
		t.Fatal("unauthorized key accepted")
	}
	client, err := dial(t, addr, ssh.PublicKeys(clientKey))
	if err != nil {
		t.Fatalf("authorized key rejected: %v", err)
	}
	defer client.Close()

	// Exec with a PTY requested.
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatalf("pty request: %v", err)
	}
	out, err := sess.Output("echo hello-from-pty")
	if err != nil {
		t.Fatalf("pty exec failed: %v", err)
	}
	if !strings.Contains(string(out), "hello-from-pty") {
		t.Fatalf("pty exec output = %q", out)
	}

	// Interactive shell over pipes.
	sess, err = client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	sess.Stdin = strings.NewReader("echo hello-from-shell\nexit\n")
	sess.Stdout = &buf
	if err := sess.Shell(); err != nil {
		t.Fatalf("shell request: %v", err)
	}
	if err := sess.Wait(); err != nil {
		t.Fatalf("shell wait: %v", err)
	}
	if !strings.Contains(buf.String(), "hello-from-shell") {
		t.Fatalf("shell output = %q", buf.String())
	}
}

func TestDirectTCPIP(t *testing.T) {
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			conn, err := echoLn.Accept()
			if err != nil {
				return
			}
			go io.Copy(conn, conn)
		}
	}()

	addr := startTestServer(t, config{password: "pw"}, nil)
	client, err := dial(t, addr, ssh.Password("pw"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	conn, err := client.Dial("tcp", echoLn.Addr().String())
	if err != nil {
		t.Fatalf("direct-tcpip dial: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestHostKeyPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "host_key")
	first, err := loadOrCreateHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("host key mode = %o, want 600", info.Mode().Perm())
	}
	second, err := loadOrCreateHostKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if ssh.FingerprintSHA256(first.PublicKey()) != ssh.FingerprintSHA256(second.PublicKey()) {
		t.Fatal("host key changed across loads")
	}

	// A corrupt existing key must error, never be silently replaced.
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateHostKey(path); err == nil {
		t.Fatal("corrupt host key accepted")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "not a key" {
		t.Fatal("corrupt host key file was overwritten")
	}

	// Ephemeral mode just yields a signer.
	if _, err := loadOrCreateHostKey(""); err != nil {
		t.Fatal(err)
	}
}
