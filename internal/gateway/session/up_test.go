package session

import "testing"

func TestUpDispatcherDropsUnclaimed(t *testing.T) {
	var sent [][]byte
	d := NewUpDispatcher(UpOptions{SendTsps: func(p []byte) { sent = append(sent, p) }})
	msgs, err := d.Handle("NO_SUCH_PACKET", nil)
	if err != nil || msgs != nil {
		t.Fatalf("msgs=%v err=%v", msgs, err)
	}
	if d.Dropped()["NO_SUCH_PACKET"] != 1 {
		t.Fatalf("dropped=%v", d.Dropped())
	}
	if len(sent) != 0 {
		t.Fatalf("sent %d packets", len(sent))
	}
}
