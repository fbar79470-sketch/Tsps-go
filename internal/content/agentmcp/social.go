package agentmcp

// The social packet consumer. Go decodes social packets and
// emits them on the hub, but before Phase 70 nothing consumed
// them: friend/ignore/PM/clan packets were no-ops for real
// clients too. This consumer wires them to PlayerRelations and
// a small in-memory friends-chat channel registry, so the MCP
// social tools (which inject the same packets a client sends)
// and real clients behave the same. It runs on the tick
// goroutine (hub emits happen inside player processing).
//
// DEVIATION (documented in PORT_STATUS gap 53): TS opens a
// friends-chat setup interface whose clicks edit the channel
// name/ranks; Go has no setup screen, so clan_chat_setup
// applies the Relations setters directly. The observable end
// state (channel name, ranks, membership) matches.

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/session"
)

var friendRanks = []string{"Friend", "Recruit", "Corporal", "Sergeant", "Lieutenant", "Captain", "General"}

var channelRanks = []string{"Anyone", "Any friends", "Recruit+", "Corporal+", "Sergeant+", "Lieutenant+", "Captain+", "General+", "Only me"}

// channelRankValue maps a CHANNEL_RANKS label to its stored
// value (label index - 1: Anyone -1 ... Only me 7).
func channelRankValue(label string) (int, bool) {
	for i, l := range channelRanks {
		if strings.EqualFold(l, label) {
			return i - 1, true
		}
	}
	return 0, false
}

func channelRankLabel(value int) string {
	idx := value + 1
	if idx < 0 || idx >= len(channelRanks) {
		return channelRanks[0]
	}
	return channelRanks[idx]
}

func friendRankLabel(value int) string {
	if value < 0 || value >= len(friendRanks) {
		return friendRanks[0]
	}
	return friendRanks[value]
}

func friendRankValue(label string) (int, bool) {
	for i, l := range friendRanks {
		if strings.EqualFold(l, label) {
			return i, true
		}
	}
	return 0, false
}

// clanChannel is one live friends-chat channel: its owner and
// current members (owner included).
type clanChannel struct {
	owner   *game.Player
	members map[*game.Player]bool
}

// clanRegistry tracks live channels by owner and each player's
// current channel. Tick-goroutine state, but guarded anyway:
// logout hooks and tool reads also touch it.
type clanRegistry struct {
	mu       sync.Mutex
	byOwner  map[*game.Player]*clanChannel
	byMember map[*game.Player]*clanChannel
}

func newClanRegistry() *clanRegistry {
	return &clanRegistry{
		byOwner:  map[*game.Player]*clanChannel{},
		byMember: map[*game.Player]*clanChannel{},
	}
}

func (c *clanRegistry) channelOf(p *game.Player) *clanChannel {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byMember[p]
}

func (c *clanRegistry) join(p, owner *game.Player) *clanChannel {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.byMember[p]; old != nil {
		delete(old.members, p)
	}
	ch := c.byOwner[owner]
	if ch == nil {
		ch = &clanChannel{owner: owner, members: map[*game.Player]bool{}}
		c.byOwner[owner] = ch
	}
	// The owner is a member of their own channel (TS
	// FriendsChat: the owner speaks in it without joining).
	ch.members[owner] = true
	c.byMember[owner] = ch
	ch.members[p] = true
	c.byMember[p] = ch
	return ch
}

func (c *clanRegistry) leave(p *game.Player) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch := c.byMember[p]; ch != nil {
		delete(ch.members, p)
		delete(c.byMember, p)
	}
}

func (c *clanRegistry) kick(owner, target *game.Player) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch := c.byOwner[owner]; ch != nil && ch.members[target] {
		delete(ch.members, target)
		delete(c.byMember, target)
	}
}

func (c *clanRegistry) members(ch *clanChannel) []*game.Player {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []*game.Player{}
	for m := range ch.members {
		out = append(out, m)
	}
	return out
}

// rankOf returns the rank owner has assigned to viewer
// (FriendsChat rank check): the owner ranks General+ (6);
// friends carry their set rank; everyone else is -1 (Anyone).
func rankOf(owner, viewer *game.Player) int {
	if owner == viewer {
		return 6
	}
	return owner.Relations().GetFriendRank(viewer.GetLongUsername())
}

func (r *runtime) onSocialPacket(e *plugins.SocialPacketEvent) {
	p := e.Player
	if p == nil {
		return
	}
	pkt := e.Packet
	switch pkt.Kind {
	case game.SocialPacketFriendsChatAction:
		r.handleFriendsChatAction(p, pkt)
		e.Handled = true
	case game.SocialPacketPrivateMessage:
		r.handlePrivateMessage(p, pkt)
		e.Handled = true
	case game.SocialPacketChat:
		r.handleChannelChat(p, pkt)
		e.Handled = true
	case game.SocialPacketChatFilter:
		p.Relations().SetChatModes(pkt.PublicMode, pkt.PrivateMode, pkt.TradeMode)
		e.Handled = true
	}
}

func (r *runtime) handleFriendsChatAction(p *game.Player, pkt game.SocialPacket) {
	rel := p.Relations()
	switch pkt.Action {
	case "add_friend":
		rel.AddFriend(game.StringToLong(pkt.Name))
		rel.UpdateLists(true)
	case "remove_friend":
		rel.DeleteFriend(game.StringToLong(pkt.Name))
		rel.UpdateLists(true)
	case "add_ignore":
		rel.AddIgnore(game.StringToLong(pkt.Name))
		rel.UpdateLists(true)
	case "remove_ignore":
		rel.DeleteIgnore(game.StringToLong(pkt.Name))
		rel.UpdateLists(true)
	case "set_friend_rank":
		rel.SetFriendRank(game.StringToLong(pkt.Name), pkt.Rank)
		rel.UpdateLists(true)
	case "join":
		owner := r.findPlayerOrNil(pkt.Name)
		if owner == nil {
			p.SendMessage("That player is not online.")
			return
		}
		if owner.Relations().GetFriendsChatChannelName() == "" {
			p.SendMessage("That player does not have a friends chat channel.")
			return
		}
		if rankOf(owner, p) < owner.Relations().GetFriendsChatEntryRank() {
			p.SendMessage("You do not have a high enough rank to join that channel.")
			return
		}
		r.clans.join(p, owner)
		p.Relations().SetFriendsChatLastOwner(owner.GetDisplayName())
		p.SendMessage("You have joined " + owner.GetDisplayName() + "'s friends chat channel.")
	case "leave":
		r.clans.leave(p)
		p.SendMessage("You have left the channel.")
	case "kick":
		target := r.findPlayerOrNil(pkt.Name)
		if target == nil {
			return
		}
		ch := r.clans.channelOf(p)
		if ch == nil {
			return
		}
		owner := ch.owner
		if p != owner && rankOf(owner, p) < owner.Relations().GetFriendsChatKickRank() {
			p.SendMessage("You do not have a high enough rank to kick from that channel.")
			return
		}
		r.clans.kick(owner, target)
		target.SendMessage("You have been kicked from the channel.")
	}
}

func (r *runtime) handlePrivateMessage(p *game.Player, pkt game.SocialPacket) {
	target := r.findPlayerOrNil(pkt.Recipient)
	if target == nil {
		p.SendMessage("This player is currently offline.")
		return
	}
	packed, size := session.PackChatText(pkt.Text)
	p.Relations().Message(target, packed, size)
}

func (r *runtime) handleChannelChat(p *game.Player, pkt game.SocialPacket) {
	ch := r.clans.channelOf(p)
	if ch == nil {
		p.SendMessage("You are not in a friends chat channel.")
		return
	}
	owner := ch.owner
	if rankOf(owner, p) < owner.Relations().GetFriendsChatTalkRank() {
		p.SendMessage("You do not have a high enough rank to talk in that channel.")
		return
	}
	for _, member := range r.clans.members(ch) {
		if sess := concreteSession(member); sess != nil {
			sess.SendSpecialMessage(p.GetDisplayName(), 9, pkt.Text)
		}
	}
}

// socialMap is the TS social() shape. Tick goroutine only.
func (r *runtime) socialMap(p *game.Player) map[string]any {
	rel := p.Relations()
	friends := []map[string]any{}
	for _, hash := range rel.GetFriendList() {
		name := game.FormatName(game.LongToString(hash))
		online := false
		if other := r.findPlayerOrNil(name); other != nil {
			online = true
			name = other.GetDisplayName()
		}
		friends = append(friends, map[string]any{
			"name":   name,
			"rank":   friendRankLabel(rel.GetFriendRank(hash)),
			"online": online,
		})
	}
	ignores := []string{}
	for _, hash := range rel.GetIgnoreList() {
		ignores = append(ignores, game.FormatName(game.LongToString(hash)))
	}
	var ownChannel any
	if name := rel.GetFriendsChatChannelName(); name != "" {
		ownChannel = map[string]any{
			"name":  name,
			"entry": channelRankLabel(rel.GetFriendsChatEntryRank()),
			"talk":  channelRankLabel(rel.GetFriendsChatTalkRank()),
			"kick":  channelRankLabel(rel.GetFriendsChatKickRank()),
		}
	}
	var clanChat any
	if ch := r.clans.channelOf(p); ch != nil {
		members := []string{}
		for _, m := range r.clans.members(ch) {
			members = append(members, m.GetDisplayName())
		}
		clanChat = map[string]any{
			"name":    ch.owner.Relations().GetFriendsChatChannelName(),
			"owner":   ch.owner.GetDisplayName(),
			"members": members,
		}
	}
	return map[string]any{
		"friends":    friends,
		"ignores":    ignores,
		"ownChannel": ownChannel,
		"clanChat":   clanChat,
	}
}
