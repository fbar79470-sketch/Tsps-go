package ircclient

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"osrs-go-server/internal/protocol"
)

// fakeGame is a minimal WS game server: accepts login, sends state,
// records client packets.
type fakeGame struct {
	packets chan protocol.Packet
}

func startFakeGame(t *testing.T) (*fakeGame, string) {
	t.Helper()
	fg := &fakeGame{packets: make(chan protocol.Packet, 64)}
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeWelcome(600, 0))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeLoginResponse(true, -1, "", "alice", "tok"))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeHandshake(7, "alice", false, nil, nil, true))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
			Kind: protocol.ChatKindPublic, Text: "hello world", From: "Bob", PlayerID: 3,
		}))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeInventorySnapshot([]protocol.ItemSlot{
			{Slot: 0, ItemID: 995, Quantity: 1000}, {Slot: 1, ItemID: -1},
		}))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeSkillsSnapshot(
			[]protocol.SkillView{{ID: 0, XP: 1000, BaseLevel: 10, CurrentLevel: 10}}, 100, 50))
		ws.WriteMessage(websocket.BinaryMessage, protocol.EncodeFinePosition(&protocol.FinePositionView{
			Index: 7, X: 3089, Y: 3524, Level: 0, Active: true,
		}))
		for {
			_, frame, err := ws.ReadMessage()
			if err != nil {
				return
			}
			packets, err := protocol.DecodeFrame(frame)
			if err != nil {
				// Native opcodes are not in the high-level table.
				if len(frame) > 0 {
					fg.packets <- protocol.Packet{Opcode: frame[0], Payload: frame[1:]}
				}
				continue
			}
			for _, p := range packets {
				fg.packets <- p
			}
		}
	}))
	t.Cleanup(srv.Close)
	return fg, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func waitState(t *testing.T, c *Client) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s := c.Snapshot()
		if s.LoggedIn && s.HasPos && len(s.Inventory) == 1 && len(s.Skills) == 1 {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("state never populated: %+v", c.Snapshot())
	return State{}
}

func TestClientStateAndCommands(t *testing.T) {
	fg, url := startFakeGame(t)
	c, err := Dial(url, "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := waitState(t, c)
	if s.Display != "alice" || s.X != 3089 || s.Y != 3524 || s.TotalLevel != 100 {
		t.Fatalf("state = %+v", s)
	}
	if got := c.HandleCommand("!look"); len(got) != 1 || !strings.Contains(got[0], "3089,3524") {
		t.Fatalf("!look = %v", got)
	}
	if got := c.HandleCommand("!inv"); len(got) != 1 || !strings.Contains(got[0], "item 995 x1000") {
		t.Fatalf("!inv = %v", got)
	}
	if got := c.HandleCommand("!stats"); len(got) != 1 || !strings.Contains(got[0], "total 100") {
		t.Fatalf("!stats = %v", got)
	}
	// Plain text, move, npc, obj reach the game server decodably.
	c.HandleCommand("hi there")
	c.HandleCommand("!move 3100 3530")
	c.HandleCommand("!npc 42 2")
	c.HandleCommand("!obj 1234 3089 3525 Open")
	seen := map[byte]protocol.Packet{}
	deadline := time.After(5 * time.Second)
	for len(seen) < 6 { // login, handshake, chat, walk, npc, loc
		select {
		case p := <-fg.packets:
			seen[p.Opcode] = p
		case <-deadline:
			t.Fatalf("packets seen: %v", seen)
		}
	}
	chat, err := protocol.DecodeChat(seen[protocol.ClientChat].Payload)
	if err != nil || chat.Text != "hi there" {
		t.Fatalf("chat = %+v err %v", chat, err)
	}
	npc, err := protocol.DecodeNpcOption(protocol.NativeOpNpc2, seen[protocol.NativeOpNpc2].Payload)
	if err != nil || npc.Index != 42 || npc.ClickType != 2 {
		t.Fatalf("npc = %+v err %v", npc, err)
	}
	loc, err := protocol.DecodeLocInteract(seen[protocol.ClientLocInteract].Payload)
	if err != nil || loc.ID != 1234 || loc.X != 3089 || loc.Action != "Open" {
		t.Fatalf("loc = %+v err %v", loc, err)
	}
	if walk := seen[protocol.ClientWalk].Payload; len(walk) != 5 || walk[1] != 0x1c {
		t.Fatalf("walk payload = %x", walk)
	}
}

func TestIRCInterface(t *testing.T) {
	_, url := startFakeGame(t)
	c, err := Dial(url, "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	waitState(t, c)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go NewIRCServer(c, "#osrs").Serve(ln)

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(conn)
	readUntil := func(want string) string {
		var all strings.Builder
		for !strings.Contains(all.String(), want) {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("reading IRC, want %q, got %q: %v", want, all.String(), err)
			}
			all.WriteString(line)
		}
		return all.String()
	}
	conn.Write([]byte("NICK tyler\r\nUSER tyler 0 * :tyler\r\nJOIN #osrs\r\n"))
	readUntil("366")
	conn.Write([]byte("PRIVMSG #osrs :!look\r\n"))
	if got := readUntil("3089,3524"); !strings.Contains(got, "PRIVMSG #osrs") {
		t.Fatalf("irc !look reply = %q", got)
	}
}

func TestSSHInterface(t *testing.T) {
	_, url := startFakeGame(t)
	c, err := Dial(url, "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	waitState(t, c)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go NewSSHServer(c, "").Serve(ln)

	cfg := &ssh.ClientConfig{User: "anyone", HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}
	sc, err := ssh.Dial("tcp", ln.Addr().String(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	sess, err := sc.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	stdin, _ := sess.StdinPipe()
	stdout, _ := sess.StdoutPipe()
	if err := sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}
	out := make(chan string, 1)
	go func() {
		var all strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				all.Write(buf[:n])
				if strings.Contains(all.String(), "3089,3524") && strings.Contains(all.String(), "!look") {
					out <- all.String()
					return
				}
			}
			if err != nil {
				out <- all.String()
				return
			}
		}
	}()
	stdin.Write([]byte("!look\r"))
	select {
	case got := <-out:
		if !strings.Contains(got, "osrs-go-server text client") {
			t.Fatalf("ssh TUI output missing header: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ssh TUI never rendered position")
	}
}
