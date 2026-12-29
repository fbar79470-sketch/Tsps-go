// Command irc-client logs one account into osrs-go-server headlessly
// and serves it over IRC (#osrs) and an SSH TUI, sharing one client.
//
//	go run ./cmd/irc-client -server ws://192.168.161.129:43596 \
//	    -user alice -pass secret -irc :6667 -ssh :2222
//
// Then: /join #osrs in any IRC client, or ssh -p 2222 anyone@localhost.
// Plain text is public chat; !help lists commands. Set -ssh-pass to
// require an SSH password (empty = no auth, LAN only).
package main

import (
	"flag"
	"log"
	"net"
	"os"

	"osrs-go-server/internal/ircclient"
)

func main() {
	server := flag.String("server", "ws://127.0.0.1:43596", "game server WebSocket URL")
	user := flag.String("user", "", "game username (created on first login)")
	pass := flag.String("pass", "", "game password")
	ircAddr := flag.String("irc", ":6667", "IRC listen address (empty disables)")
	sshAddr := flag.String("ssh", ":2222", "SSH listen address (empty disables)")
	sshPass := flag.String("ssh-pass", "", "SSH password (empty = no auth)")
	flag.Parse()
	if *user == "" {
		log.Fatal("-user required")
	}
	client, err := ircclient.Dial(*server, *user, *pass)
	if err != nil {
		log.Fatalf("dial %s: %v", *server, err)
	}
	defer client.Close()

	errs := make(chan error, 2)
	if *ircAddr != "" {
		ln, err := net.Listen("tcp", *ircAddr)
		if err != nil {
			log.Fatalf("irc listen: %v", err)
		}
		log.Printf("IRC on %s, join #osrs", *ircAddr)
		go func() { errs <- ircclient.NewIRCServer(client, "#osrs").Serve(ln) }()
	}
	if *sshAddr != "" {
		ln, err := net.Listen("tcp", *sshAddr)
		if err != nil {
			log.Fatalf("ssh listen: %v", err)
		}
		log.Printf("SSH TUI on %s (ssh -p %s anyone@localhost)", *sshAddr, portOf(*sshAddr))
		go func() { errs <- ircclient.NewSSHServer(client, *sshPass).Serve(ln) }()
	}
	select {
	case err := <-errs:
		log.Fatalf("serve: %v", err)
	case <-client.Done():
		log.Print("game connection ended")
		os.Exit(1)
	}
}

func portOf(addr string) string {
	if _, port, err := net.SplitHostPort(addr); err == nil {
		return port
	}
	return addr
}
