package ircclient

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
)

// IRCServer is a minimal single-channel IRC server fronting one game
// Client. Connect any IRC client, join #osrs: plain text is public
// chat, !commands drive the character, game output is broadcast.
type IRCServer struct {
	client  *Client
	channel string
	mu      sync.Mutex
	peers   map[*ircPeer]bool
}

type ircPeer struct {
	conn net.Conn
	nick string
	mu   sync.Mutex
}

func (p *ircPeer) send(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.conn, "%s\r\n", line)
}

// NewIRCServer builds the front-end; call Serve with a listener.
func NewIRCServer(c *Client, channel string) *IRCServer {
	if channel == "" {
		channel = "#osrs"
	}
	return &IRCServer{client: c, channel: channel, peers: map[*ircPeer]bool{}}
}

// Serve accepts IRC connections and broadcasts game events until the
// listener or game connection closes.
func (s *IRCServer) Serve(ln net.Listener) error {
	go s.broadcastLoop()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		p := &ircPeer{conn: conn, nick: "guest"}
		s.mu.Lock()
		s.peers[p] = true
		s.mu.Unlock()
		go s.handle(p)
	}
}

func (s *IRCServer) broadcastLoop() {
	for ev := range s.client.Events() {
		from := ev.From
		if from == "" {
			from = "game"
		}
		s.broadcast(fmt.Sprintf(":%s!game@osrs PRIVMSG %s :%s", sanitizeNick(from), s.channel, ev.Text))
	}
}

func (s *IRCServer) broadcast(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.peers {
		p.send(line)
	}
}

func sanitizeNick(s string) string {
	s = strings.ReplaceAll(s, " ", "_")
	var b strings.Builder
	for _, r := range s {
		if r > 32 && r < 127 && !strings.ContainsRune("!@:#", r) {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "game"
	}
	return b.String()
}

func (s *IRCServer) handle(p *ircPeer) {
	defer func() {
		s.mu.Lock()
		delete(s.peers, p)
		s.mu.Unlock()
		p.conn.Close()
	}()
	sc := bufio.NewScanner(p.conn)
	sc.Buffer(make([]byte, 4096), 8192)
	registered := false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		cmd, rest := splitIRC(line)
		switch strings.ToUpper(cmd) {
		case "NICK":
			p.nick = sanitizeNick(strings.TrimSpace(rest))
		case "USER":
			if !registered {
				registered = true
				p.send(fmt.Sprintf(":osrs 001 %s :welcome to the osrs text client", p.nick))
				p.send(fmt.Sprintf(":osrs 375 %s :- %s", p.nick, HelpText))
			}
		case "JOIN":
			p.send(fmt.Sprintf(":%s!irc@osrs JOIN %s", p.nick, s.channel))
			p.send(fmt.Sprintf(":osrs 332 %s %s :osrs-go-server text client — %s", p.nick, s.channel, HelpText))
			p.send(fmt.Sprintf(":osrs 353 %s = %s :%s game", p.nick, s.channel, p.nick))
			p.send(fmt.Sprintf(":osrs 366 %s %s :End of /NAMES list", p.nick, s.channel))
		case "PART":
			p.send(fmt.Sprintf(":%s!irc@osrs PART %s", p.nick, s.channel))
		case "PING":
			p.send("PONG :" + strings.TrimPrefix(strings.TrimSpace(rest), ":"))
		case "PRIVMSG":
			_, text, ok := strings.Cut(rest, ":")
			if !ok {
				continue
			}
			for _, reply := range s.client.HandleCommand(text) {
				p.send(fmt.Sprintf(":game!game@osrs PRIVMSG %s :%s", s.channel, reply))
			}
		case "QUIT":
			return
		}
	}
}

func splitIRC(line string) (cmd, rest string) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, ":") { // prefix, drop it
		if i := strings.Index(line, " "); i >= 0 {
			line = line[i+1:]
		}
	}
	cmd, rest, _ = strings.Cut(line, " ")
	return cmd, rest
}
