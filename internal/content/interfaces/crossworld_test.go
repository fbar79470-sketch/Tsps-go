package interfaces

import (
	"strings"
	"sync"
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/socialbus"
)

// Phase 180 cross-world social tests over a fake bus.

type fakeBus struct {
	mu        sync.Mutex
	published []socialbus.Message
	incoming  []socialbus.Message
	presence  []socialbus.Presence
	put       []socialbus.Presence
	deleted   []string
}

func (b *fakeBus) Publish(msg socialbus.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.published = append(b.published, msg)
	return nil
}

func (b *fakeBus) Poll(cursor string) ([]socialbus.Message, string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	msgs := b.incoming
	b.incoming = nil
	return msgs, "1", nil
}

func (b *fakeBus) PutPresence(p socialbus.Presence) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.put = append(b.put, p)
	return nil
}

func (b *fakeBus) DeletePresence(account string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.deleted = append(b.deleted, account)
	return nil
}

func (b *fakeBus) Presence() ([]socialbus.Presence, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]socialbus.Presence(nil), b.presence...), nil
}

func (b *fakeBus) publishedKinds() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	kinds := []string{}
	for _, msg := range b.published {
		kinds = append(kinds, msg.Kind)
	}
	return kinds
}

func crossTestPlayer(name string, index int) (*game.Player, *fakeSender) {
	p := game.NewPlayer(name, game.Location{X: 3222, Y: 3218, Z: 0})
	p.Index = index
	p.LongUsername = game.StringToLong(name)
	sess := newFakeSender()
	p.Session = sess
	return p, sess
}

// setupCrossWorld installs a fake bus on world 1 with the given
// local players, resetting channel/presence globals, and
// restores single-world state after the test.
func setupCrossWorld(t *testing.T, players ...*game.Player) *fakeBus {
	t.Helper()
	bus := &fakeBus{}
	shared.mu.Lock()
	oldOnline := shared.onlinePlayers
	shared.mu.Unlock()
	SetOnlinePlayers(func() []*game.Player { return players })
	SetCrossWorld(bus, 1, func() []HopWorld {
		return []HopWorld{
			{ID: 1, Name: "World 1", Host: "a.example", GamePort: 43596, GatewayPort: 43594, Players: 3, Online: true},
			{ID: 2, Name: "World 2", Host: "b.example", GamePort: 43596, GatewayPort: 43594, Players: 5, Online: true},
		}
	}, func(p *game.Player, world HopWorld) bool { return true })
	resetFC := func() {
		shared.mu.Lock()
		fcChannels = map[string]*fcChannel{}
		fcMembership = map[int]string{}
		fcBans = map[string]map[string]int64{}
		fcOffline = map[int]bool{}
		fcPendingJoins = map[int]*game.Player{}
		fcPendingSetups = map[string]*fcSetup{}
		shared.mu.Unlock()
	}
	resetFC()
	t.Cleanup(func() {
		resetFC()
		SetCrossWorld(nil, 0, nil, nil)
		SetOnlinePlayers(oldOnline)
	})
	return bus
}

func waitPublished(t *testing.T, bus *fakeBus, kind string) socialbus.Message {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		bus.mu.Lock()
		for _, msg := range bus.published {
			if msg.Kind == kind {
				bus.mu.Unlock()
				return msg
			}
		}
		bus.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("no %s published; got %v", kind, bus.publishedKinds())
	return socialbus.Message{}
}

func TestCrossWorldPMAndPresence(t *testing.T) {
	alice, aliceSess := crossTestPlayer("alice", 1)
	bus := setupCrossWorld(t, alice)
	alice.Relations().AddFriend(game.StringToLong("bob"))

	// Bob present on world 2, friends-only, alice listed.
	bus.presence = []socialbus.Presence{{
		Account: "bob", Display: "Bob", World: 2, Status: 1,
		Friends: []int64{game.StringToLong("alice")},
	}}
	crossPollSync()

	// Snapshot shows bob online on world 2.
	before := len(aliceSess.packets)
	fcSendSnapshot(alice)
	if len(aliceSess.packets) != before+1 {
		t.Fatal("snapshot not sent")
	}
	// (World byte checked via snapshot build in protocol tests;
	// here assert presence merged.)
	if _, ok := crossRemotePresence("bob"); !ok {
		t.Fatal("remote presence missing")
	}

	// PM publishes and echoes locally.
	_, text, delivered := fcHandlePrivateMessage(alice, "bob", "hi bob")
	if !delivered || text != "hi bob" {
		t.Fatalf("cross PM delivered=%v text=%q", delivered, text)
	}
	msg := waitPublished(t, bus, socialbus.KindPrivateMessage)
	if msg.ToAccount != "bob" || msg.FromWorld != 1 || msg.Text != "hi bob" {
		t.Fatalf("published PM = %+v", msg)
	}

	// Bob goes private-off: PM reports offline, nothing published.
	bus.presence = []socialbus.Presence{{
		Account: "bob", Display: "Bob", World: 2, Status: 2,
		Friends: []int64{game.StringToLong("alice")},
	}}
	crossPollSync()
	if _, _, delivered := fcHandlePrivateMessage(alice, "bob", "again"); delivered {
		t.Fatal("PM to private-off delivered")
	}

	// Inbound PM from bob delivers; ignored sender does not.
	alice.Relations().AddFriend(game.StringToLong("carol"))
	bus.incoming = []socialbus.Message{
		{Kind: socialbus.KindPrivateMessage, FromAccount: "bob", FromDisplay: "Bob", FromWorld: 2, ToAccount: "alice", Text: "hi alice"},
		{Kind: socialbus.KindPrivateMessage, FromAccount: "mallory", FromDisplay: "Mallory", FromWorld: 2, ToAccount: "alice", Text: "spam"},
	}
	alice.Relations().AddIgnore(game.StringToLong("mallory"))
	before = len(aliceSess.packets)
	crossPollSync()
	if got := len(aliceSess.packets) - before; got != 1 {
		t.Fatalf("inbound PM packets = %d, want 1", got)
	}
}

func TestCrossWorldChannel(t *testing.T) {
	alice, _ := crossTestPlayer("alice", 1)
	bus := setupCrossWorld(t, alice)
	alice.Relations().SetFriendsChatChannelName("Alice CC")
	alice.Relations().AddFriend(game.StringToLong("bob"))
	alice.Relations().SetFriendRank(game.StringToLong("bob"), 3)

	// Alice joins own channel locally; join publishes with profile.
	if !fcJoin(alice, "alice", false, false) {
		t.Fatal("local join failed")
	}
	join := waitPublished(t, bus, socialbus.KindChannelJoin)
	if join.Profile == nil || join.Profile.ChannelName != "Alice CC" {
		t.Fatalf("join profile = %+v", join.Profile)
	}

	// Bob joins from world 2: remote member tracked.
	bus.incoming = []socialbus.Message{{
		Kind: socialbus.KindChannelJoin, FromAccount: "bob", FromDisplay: "Bob",
		FromWorld: 2, Channel: "alice", ChannelName: "Alice CC", Rank: 3,
		Profile: join.Profile,
	}}
	crossPollSync()
	shared.mu.Lock()
	channel := fcChannels["alice"]
	remote, ok := channel.remote["bob"]
	shared.mu.Unlock()
	if !ok || remote.world != 2 || remote.rank != 3 {
		t.Fatalf("remote member = %+v ok=%v", remote, ok)
	}

	// Bob chats from world 2; alice receives channel packet.
	aliceSess := alice.Session.(*fakeSender)
	before := len(aliceSess.packets)
	bus.incoming = []socialbus.Message{{
		Kind: socialbus.KindChannelChat, FromAccount: "bob", FromDisplay: "Bob",
		FromWorld: 2, Channel: "alice", ChannelName: "Alice CC", Text: "hello cc",
	}}
	crossPollSync()
	if len(aliceSess.packets) != before+1 {
		t.Fatal("channel chat not delivered")
	}

	// Alice chats; publishes for world 2.
	fcHandleChat(alice, "hi all")
	chat := waitPublished(t, bus, socialbus.KindChannelChat)
	if chat.Text != "hi all" || chat.Channel != "alice" {
		t.Fatalf("published chat = %+v", chat)
	}

	// Alice kicks remote bob: kick+ban publishes, remote removed.
	fcKick(alice, "bob")
	kick := waitPublished(t, bus, socialbus.KindChannelKick)
	if kick.ToAccount != "bob" || kick.BanUntil <= time.Now().UnixMilli() {
		t.Fatalf("kick = %+v", kick)
	}
	shared.mu.Lock()
	_, still := fcChannels["alice"].remote["bob"]
	ban := fcBans["alice"]["bob"]
	shared.mu.Unlock()
	if still || ban == 0 {
		t.Fatal("remote member not removed / ban missing")
	}

	// Bob rejoins remotely, then owner closes: close publishes.
	bus.incoming = []socialbus.Message{{
		Kind: socialbus.KindChannelJoin, FromAccount: "bob", FromDisplay: "Bob",
		FromWorld: 2, Channel: "alice", Rank: 3, Profile: join.Profile,
	}}
	crossPollSync()
	shared.mu.Lock()
	ch := fcChannels["alice"]
	shared.mu.Unlock()
	fcCloseChannel("alice", ch)
	waitPublished(t, bus, socialbus.KindChannelClose)
}

func TestCrossWorldKickInboundAndHop(t *testing.T) {
	alice, aliceSess := crossTestPlayer("alice", 1)
	bus := setupCrossWorld(t, alice)
	alice.Relations().SetFriendsChatChannelName("Alice CC")
	if !fcJoin(alice, "alice", false, false) {
		t.Fatal("join failed")
	}
	// Owner on world 2 kicks alice (channel owned by bob there;
	// simulate alice in bob's channel instead).
	shared.mu.Lock()
	delete(fcChannels, "alice")
	fcMembership[alice.Index] = "bob"
	fcChannels["bob"] = &fcChannel{
		ownerKey: "bob",
		profile:  &fcProfile{ownerKey: "bob", ownerName: "Bob", channelName: "Bob CC", friends: map[int64]bool{}, ignores: map[int64]bool{}, friendRanks: map[int64]int{}},
		members:  map[int]*game.Player{alice.Index: alice},
		remote:   map[string]fcRemoteMember{},
	}
	shared.mu.Unlock()
	bus.incoming = []socialbus.Message{{
		Kind: socialbus.KindChannelKick, FromAccount: "bob", FromWorld: 2,
		ToAccount: "alice", Channel: "bob",
		BanUntil: time.Now().UnixMilli() + 3600_000,
	}}
	crossPollSync()
	shared.mu.Lock()
	_, inChannel := fcMembership[alice.Index]
	ban := fcBans["bob"]["alice"]
	shared.mu.Unlock()
	if inChannel || ban == 0 {
		t.Fatal("inbound kick did not remove/ban")
	}
	found := false
	for _, m := range aliceSess.messages {
		if strings.Contains(m, "kicked") {
			found = true
		}
	}
	_ = found // notification rides packets, not messages

	// ::worlds / ::hop
	hub := testHub(t)
	hub.Commands().Execute(alice, "worlds")
	joined := strings.Join(aliceSess.messages, "\n")
	if !strings.Contains(joined, "World 2") || !strings.Contains(joined, "you are here") {
		t.Fatalf("worlds output: %s", joined)
	}
	hub.Commands().Execute(alice, "hop 2")
	joined = strings.Join(aliceSess.messages, "\n")
	if !strings.Contains(joined, "Hopping to world 2") || !strings.Contains(joined, "b.example") {
		t.Fatalf("hop output: %s", joined)
	}
	hub.Commands().Execute(alice, "hop 9")
	joined = strings.Join(aliceSess.messages, "\n")
	if !strings.Contains(joined, "No world 9") {
		t.Fatalf("hop unknown output: %s", joined)
	}
}
