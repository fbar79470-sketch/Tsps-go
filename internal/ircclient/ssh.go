package ircclient

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// SSHServer is an SSH TUI fronting the same game Client as the IRC
// server: state header, scrolling chat log, menu, and an input line
// taking the same !commands (plain text = public chat).
type SSHServer struct {
	client   *Client
	password string // empty = no auth (LAN only)
}

// NewSSHServer builds the front-end. password gates SSH login when set.
func NewSSHServer(c *Client, password string) *SSHServer {
	return &SSHServer{client: c, password: password}
}

// Serve accepts SSH connections until the listener closes. The host
// key is ephemeral (new fingerprint each run) — basic/LAN scope.
func (s *SSHServer) Serve(ln net.Listener) error {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return err
	}
	cfg := &ssh.ServerConfig{}
	if s.password == "" {
		cfg.NoClientAuth = true
	} else {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if string(pass) == s.password {
				return nil, nil
			}
			return nil, fmt.Errorf("bad password")
		}
	}
	cfg.AddHostKey(signer)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handleConn(conn, cfg)
	}
}

func (s *SSHServer) handleConn(nConn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(nConn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for chReq := range chans {
		if chReq.ChannelType() != "session" {
			chReq.Reject(ssh.UnknownChannelType, "session only")
			continue
		}
		ch, requests, err := chReq.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(ch, requests)
	}
}

type tui struct {
	ch     ssh.Channel
	client *Client
	mu     sync.Mutex
	log    []string
	input  []rune
}

func (s *SSHServer) handleSession(ch ssh.Channel, requests <-chan *ssh.Request) {
	for req := range requests {
		switch req.Type {
		case "pty-req", "shell", "window-change":
			req.Reply(true, nil)
			if req.Type == "shell" {
				t := &tui{ch: ch, client: s.client}
				t.run()
				ch.Close()
				return
			}
		default:
			req.Reply(false, nil)
		}
	}
}

func (t *tui) addLog(line string) {
	t.mu.Lock()
	t.log = append(t.log, line)
	if len(t.log) > 200 {
		t.log = t.log[len(t.log)-200:]
	}
	t.mu.Unlock()
	t.draw()
}

func (t *tui) draw() {
	s := t.client.Snapshot()
	t.mu.Lock()
	log := append([]string(nil), t.log...)
	input := string(t.input)
	t.mu.Unlock()
	if len(log) > 18 {
		log = log[len(log)-18:]
	}
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	fmt.Fprintf(&b, "osrs-go-server text client — %s at %d,%d plane %d  run %d%%  combat %d  total %d\r\n",
		s.Display, s.X, s.Y, s.Level, s.RunEnergy, s.Combat, s.TotalLevel)
	b.WriteString("menu: !look !inv !stats !move <x> <y> !npc <i> [opt] !obj <id> <x> <y> !logout | plain text = chat\r\n")
	b.WriteString(strings.Repeat("-", 78) + "\r\n")
	for _, line := range log {
		b.WriteString(line + "\r\n")
	}
	for i := len(log); i < 18; i++ {
		b.WriteString("\r\n")
	}
	b.WriteString(strings.Repeat("-", 78) + "\r\n")
	b.WriteString("> " + input)
	fmt.Fprint(t.ch, b.String())
}

func (t *tui) run() {
	fmt.Fprint(t.ch, "\x1b[?1049h")       // alternate screen
	defer fmt.Fprint(t.ch, "\x1b[?1049l") // restore
	events := t.client.Events()
	go func() {
		for ev := range events {
			if ev.From != "" {
				t.addLog(ev.From + ": " + ev.Text)
			} else {
				t.addLog(ev.Text)
			}
		}
	}()
	go func() { // periodic header refresh (position/run energy)
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for range tick.C {
			t.draw()
		}
	}()
	t.addLog(HelpText)
	buf := make([]byte, 64)
	for {
		n, err := t.ch.Read(buf)
		if err != nil {
			return
		}
		for _, r := range string(buf[:n]) {
			switch r {
			case '\r', '\n':
				line := string(t.input)
				t.mu.Lock()
				t.input = nil
				t.mu.Unlock()
				if strings.TrimSpace(line) != "" {
					t.addLog("> " + line)
					for _, reply := range t.client.HandleCommand(line) {
						t.addLog(reply)
					}
				}
				t.draw()
			case 3: // Ctrl-C
				return
			case 127, 8: // backspace
				t.mu.Lock()
				if len(t.input) > 0 {
					t.input = t.input[:len(t.input)-1]
				}
				t.mu.Unlock()
				t.draw()
			default:
				if r >= 32 {
					t.mu.Lock()
					t.input = append(t.input, r)
					t.mu.Unlock()
					t.draw()
				}
			}
		}
	}
}
