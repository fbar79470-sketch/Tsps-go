package session

// UpDispatcher chains the G5 up translators (clicks/movement,
// chat/commands/social/clan, interface/trade/design) behind one
// handler for UpReader, plus the clan resync requests DownClans
// answers. Unclaimed packets are dropped and counted.
type UpDispatcher struct {
	clicks *UpClicks
	chat   *UpChat
	iface  *UpInterface
	clans  *DownClans

	dropped map[string]int
}

// UpOptions wires the dispatcher's seams.
type UpOptions struct {
	SendTsps         func(packet []byte)
	HuffmanDecode    func(data []byte) (string, int, error)
	Trade            *DownTrade
	WelcomeShown     func() bool
	Varp             func(id int) int32
	IdentKitCount    int
	WorldEntityIndex func(worldID int) (int, bool)
	Clans            *DownClans
	OnDrop           func(name string)
}

func NewUpDispatcher(opts UpOptions) *UpDispatcher {
	d := &UpDispatcher{clans: opts.Clans, dropped: map[string]int{}}
	drop := func(name string) {
		d.dropped[name]++
		if opts.OnDrop != nil {
			opts.OnDrop(name)
		}
	}
	d.clicks = NewUpClicks(UpClickOptions{SendTsps: opts.SendTsps, WorldEntityIndex: opts.WorldEntityIndex})
	d.chat = NewUpChat(UpChatOptions{SendTsps: opts.SendTsps, Huffman: opts.HuffmanDecode, OnDrop: drop})
	d.iface = NewUpInterface(UpIfaceOptions{
		SendTsps: opts.SendTsps, Trade: opts.Trade, WelcomeShown: opts.WelcomeShown,
		Varp: opts.Varp, IdentKitCount: opts.IdentKitCount, OnDrop: drop,
	})
	return d
}

// Handle translates one client packet; returned messages go to
// the client (trade count script, clan resync).
func (d *UpDispatcher) Handle(name string, payload []byte) ([]Message, error) {
	if handled, err := d.clicks.Handle(name, payload); handled || err != nil {
		return nil, err
	}
	if handled, err := d.chat.Handle(name, payload); handled || err != nil {
		return nil, err
	}
	msgs, handled, err := d.iface.Handle(name, payload)
	if handled || err != nil {
		return msgs, err
	}
	if d.clans != nil && len(payload) >= 1 {
		clanType := int(int8(payload[0]))
		switch name {
		case "CLANCHANNEL_FULL_REQUEST":
			return d.clans.ResyncChannel(clanType), nil
		case "CLANSETTINGS_FULL_REQUEST":
			return d.clans.ResyncSettings(clanType), nil
		}
	}
	d.dropped[name]++
	return nil, nil
}

// Dropped counts unclaimed client packets by prot name.
func (d *UpDispatcher) Dropped() map[string]int {
	out := map[string]int{}
	for k, v := range d.dropped {
		out[k] = v
	}
	for k, v := range d.clicks.Dropped() {
		out[k] += v
	}
	return out
}
