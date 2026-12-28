package socialbus

import (
	"testing"
	"time"
)

func TestFileBusPublishPollPresence(t *testing.T) {
	dir := t.TempDir()
	a := NewFileBus(dir, 1)
	b := NewFileBus(dir, 2)

	// Boot cursor skips backlog.
	if err := a.Publish(Message{Kind: KindPrivateMessage, FromAccount: "alice", FromWorld: 1, ToAccount: "bob", Text: "old"}); err != nil {
		t.Fatal(err)
	}
	msgs, cursor, err := b.Poll("")
	if err != nil || len(msgs) != 0 {
		t.Fatalf("backlog poll = %v, %v", msgs, err)
	}
	if err := a.Publish(Message{Kind: KindPrivateMessage, FromAccount: "alice", FromWorld: 1, ToAccount: "bob", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Publish(Message{Kind: KindChannelChat, FromAccount: "bob", FromWorld: 2, Channel: "alice", Text: "yo"}); err != nil {
		t.Fatal(err)
	}
	msgs, cursor, err = b.Poll(cursor)
	if err != nil {
		t.Fatal(err)
	}
	// Own messages are included; callers skip by FromWorld.
	if len(msgs) != 2 || msgs[0].Text != "hi" || msgs[1].Text != "yo" {
		t.Fatalf("poll = %+v", msgs)
	}
	msgs, _, err = b.Poll(cursor)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("repoll = %v, %v", msgs, err)
	}

	// Presence round-trip + delete + stale filter.
	if err := a.PutPresence(Presence{Account: "alice", Display: "Alice", Status: 1, Friends: []int64{42}}); err != nil {
		t.Fatal(err)
	}
	rows, err := b.Presence()
	if err != nil || len(rows) != 1 || rows[0].Account != "alice" || rows[0].World != 1 {
		t.Fatalf("presence = %+v, %v", rows, err)
	}
	if !rows[0].VisibleTo(42) || rows[0].VisibleTo(7) {
		t.Fatal("friends-only visibility wrong")
	}
	// Stale: peer clock far ahead sees the row expired.
	b.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if rows, _ = b.Presence(); len(rows) != 0 {
		t.Fatalf("stale presence = %+v", rows)
	}
	b.now = time.Now
	if err := a.DeletePresence("alice"); err != nil {
		t.Fatal(err)
	}
	if rows, _ = b.Presence(); len(rows) != 0 {
		t.Fatalf("presence after delete = %+v", rows)
	}
}

func TestPresenceVisibility(t *testing.T) {
	on := Presence{Status: 0}
	friends := Presence{Status: 1, Friends: []int64{5}}
	off := Presence{Status: 2, Friends: []int64{5}}
	if !on.VisibleTo(9) || friends.VisibleTo(9) || !friends.VisibleTo(5) || off.VisibleTo(5) {
		t.Fatal("visibility matrix wrong")
	}
	if !(Presence{Ignores: []int64{3}}).IgnoresHash(3) {
		t.Fatal("ignore check wrong")
	}
}
