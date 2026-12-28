package interfaces

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/socialbus"
)

// Phase 180 cross-world social: presence, private messages and
// friends-chat channel events between world processes sharing
// central saves, over a socialbus.Bus (save service or shared
// directory). Installed by cmd/server only in multiworld mode
// with a central backend; unwired, every leg here is inert and
// single-world behavior is unchanged.
//
// Threading: game state mutates on the tick goroutine. Bus I/O
// runs in goroutines; results land in an inbox a recurring tick
// task drains. Publish failures surface as a sender notice.

type HopWorld struct {
	ID          int
	Name        string
	Host        string
	GamePort    int
	GatewayPort int
	Players     int
	Online      bool
}

// fcRemoteMember is a friends-chat member online on a peer world.
type fcRemoteMember struct {
	display string
	world   int
	rank    int
}

type crossNotice struct {
	account string
	text    string
}

type crossInbox struct {
	msgs     []socialbus.Message
	presence []socialbus.Presence
	notice   *crossNotice
}

// SetCrossWorld installs the cross-world bus, this world's id,
// the world list source for ::worlds/::hop, and the hop logout
// leg. A nil bus disables cross-world social.
func SetCrossWorld(bus socialbus.Bus, worldID int, worlds func() []HopWorld, hop func(p *game.Player, world HopWorld) bool) {
	shared.mu.Lock()
	shared.crossBus = bus
	shared.crossWorldID = worldID
	shared.crossWorlds = worlds
	shared.crossHop = hop
	shared.crossCursor = ""
	shared.crossPresence = map[string]socialbus.Presence{}
	shared.crossStarted = false
	shared.mu.Unlock()
}

func crossBus() (socialbus.Bus, int) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return shared.crossBus, shared.crossWorldID
}

// localWorldID is this world's id for snapshot world fields;
// single-world reads 1, as before.
func localWorldID() int {
	_, id := crossBus()
	if id <= 0 {
		return 1
	}
	return id
}

// crossPublish sends one message to peer worlds asynchronously.
// noticeAccount, when set, gets a chat notice if publishing
// fails (PM/channel chat senders).
func crossPublish(msg socialbus.Message, noticeAccount string) {
	bus, worldID := crossBus()
	if bus == nil {
		return
	}
	msg.FromWorld = worldID
	msg.SentAt = time.Now().UnixMilli()
	go func() {
		if err := bus.Publish(msg); err != nil && noticeAccount != "" {
			shared.mu.Lock()
			shared.crossInbox = append(shared.crossInbox, crossInbox{
				notice: &crossNotice{account: noticeAccount,
					text: "Your message could not be delivered to the other world."},
			})
			shared.mu.Unlock()
		}
	}()
}

func crossPresenceOf(p *game.Player) (socialbus.Presence, bool) {
	ref := accountNameOf(p.Username)
	if ref == nil {
		return socialbus.Presence{}, false
	}
	relations := p.Relations()
	shared.mu.Lock()
	channel := fcMembership[p.Index]
	shared.mu.Unlock()
	return socialbus.Presence{
		Account: ref.key,
		Display: shared.displayNameOf(p),
		Status:  int(relations.GetStatus()),
		Friends: relations.GetFriendList(),
		Ignores: relations.GetIgnoreList(),
		Channel: channel,
	}, true
}

func crossPublishPresence(p *game.Player) {
	bus, _ := crossBus()
	if bus == nil || p == nil {
		return
	}
	presence, ok := crossPresenceOf(p)
	if !ok {
		return
	}
	go func() { _ = bus.PutPresence(presence) }()
}

func crossDeletePresence(p *game.Player) {
	bus, _ := crossBus()
	if bus == nil || p == nil {
		return
	}
	ref := accountNameOf(p.Username)
	if ref == nil {
		return
	}
	go func() { _ = bus.DeletePresence(ref.key) }()
}

// crossStartPolling arms the recurring tick task once per bus
// install. Called from fcOnLogin (tick goroutine, api bound).
func crossStartPolling() {
	bus, _ := crossBus()
	if bus == nil {
		return
	}
	shared.mu.Lock()
	if shared.crossStarted {
		shared.mu.Unlock()
		return
	}
	shared.crossStarted = true
	shared.mu.Unlock()
	api := shared.pluginAPI()
	if api == nil {
		return
	}
	if tm := api.GetTaskManager(); tm != nil {
		task := game.NewTask(2, func(int64) bool {
			crossTick()
			return false // recurring
		})
		task.Name = "crossworld-social"
		tm.Schedule(task)
	}
}

// crossTick drains the inbox on the tick goroutine and kicks
// off the next fetch. Presence refresh rides every ~15s.
func crossTick() {
	shared.mu.Lock()
	inbox := shared.crossInbox
	shared.crossInbox = nil
	shared.crossTickCount++
	refresh := shared.crossTickCount%12 == 0
	fetch := !shared.crossFetching
	if fetch {
		shared.crossFetching = true
	}
	cursor := shared.crossCursor
	shared.mu.Unlock()

	for _, item := range inbox {
		if item.notice != nil {
			if p := fcLocalPlayerByAccount(item.notice.account); p != nil {
				fcNotification(p, item.notice.text)
			}
		}
		if item.presence != nil {
			crossApplyPresence(item.presence)
		}
		for _, msg := range item.msgs {
			crossDeliver(msg)
		}
	}
	if refresh {
		for _, p := range shared.players() {
			shared.mu.Lock()
			offline := fcOffline[p.Index]
			shared.mu.Unlock()
			if !offline {
				crossPublishPresence(p)
			}
		}
	}
	if !fetch {
		return
	}
	bus, _ := crossBus()
	if bus == nil {
		shared.mu.Lock()
		shared.crossFetching = false
		shared.mu.Unlock()
		return
	}
	go func() {
		msgs, next, err := bus.Poll(cursor)
		presence, perr := bus.Presence()
		shared.mu.Lock()
		shared.crossFetching = false
		if err == nil {
			shared.crossCursor = next
		}
		item := crossInbox{}
		if err == nil {
			item.msgs = msgs
		}
		if perr == nil {
			item.presence = presence
		}
		if item.msgs != nil || item.presence != nil {
			shared.crossInbox = append(shared.crossInbox, item)
		}
		shared.mu.Unlock()
	}()
}

// crossPollSync fetches and delivers inline. Tests use it; the
// production path is crossTick's async fetch + inbox.
func crossPollSync() {
	bus, _ := crossBus()
	if bus == nil {
		return
	}
	shared.mu.Lock()
	cursor := shared.crossCursor
	shared.mu.Unlock()
	msgs, next, err := bus.Poll(cursor)
	if err == nil {
		shared.mu.Lock()
		shared.crossCursor = next
		shared.mu.Unlock()
	}
	if presence, perr := bus.Presence(); perr == nil {
		crossApplyPresence(presence)
	}
	for _, msg := range msgs {
		crossDeliver(msg)
	}
}

// crossApplyPresence replaces the remote-presence table and
// refreshes snapshots of local players watching changed
// accounts.
func crossApplyPresence(rows []socialbus.Presence) {
	_, worldID := crossBus()
	next := map[string]socialbus.Presence{}
	for _, row := range rows {
		if row.World == worldID || row.Account == "" {
			continue
		}
		if fcLocalPlayerByAccount(row.Account) != nil {
			continue // local truth wins (hop overlap)
		}
		next[row.Account] = row
	}
	shared.mu.Lock()
	changed := []string{}
	for account, row := range next {
		if old, ok := shared.crossPresence[account]; !ok || old.World != row.World || old.Status != row.Status {
			changed = append(changed, account)
		}
	}
	for account := range shared.crossPresence {
		if _, ok := next[account]; !ok {
			changed = append(changed, account)
		}
	}
	shared.crossPresence = next
	shared.mu.Unlock()
	for _, account := range changed {
		if ref := accountNameOf(account); ref != nil {
			fcRefreshFriendWatchers(ref.encoded, nil)
		}
	}
}

func crossRemotePresence(account string) (socialbus.Presence, bool) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	row, ok := shared.crossPresence[account]
	return row, ok
}

func fcLocalPlayerByAccount(account string) *game.Player {
	for _, candidate := range shared.players() {
		if ref := accountNameOf(candidate.Username); ref != nil && ref.key == account {
			shared.mu.Lock()
			offline := fcOffline[candidate.Index]
			shared.mu.Unlock()
			if offline {
				return nil
			}
			return candidate
		}
	}
	return nil
}

// crossDeliver applies one peer message on the tick goroutine.
func crossDeliver(msg socialbus.Message) {
	_, worldID := crossBus()
	if msg.FromWorld == worldID || msg.FromWorld <= 0 {
		return
	}
	switch msg.Kind {
	case socialbus.KindPrivateMessage:
		crossDeliverPM(msg)
	case socialbus.KindChannelChat:
		crossDeliverChannelChat(msg)
	case socialbus.KindChannelJoin:
		crossChannelJoin(msg)
	case socialbus.KindChannelLeave:
		crossChannelLeave(msg)
	case socialbus.KindChannelKick:
		crossChannelKick(msg)
	case socialbus.KindChannelClose:
		crossChannelClose(msg)
	case socialbus.KindChannelProfile:
		crossChannelProfile(msg)
	}
}

func crossDeliverPM(msg socialbus.Message) {
	recipient := fcLocalPlayerByAccount(msg.ToAccount)
	sender := accountNameOf(msg.FromAccount)
	if recipient == nil || sender == nil {
		return // logged out since presence read; no offline queue
	}
	if !canReceiveFromHash(recipient, sender.encoded) {
		return
	}
	text := fcCleanMessage(msg.Text, 160)
	if text == "" {
		return
	}
	display := msg.FromDisplay
	if display == "" {
		display = shownName(msg.FromAccount, sender.display)
	}
	fcSendPacket(recipient, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPrivateIn, Text: text,
		From: display, PlayerID: -1,
		ChatType: 3, HasChatType: true,
	}))
	shared.emit("friends:private-message", map[string]any{
		"sender": nil, "recipient": recipient, "text": text,
		"senderAccount": msg.FromAccount, "senderWorld": msg.FromWorld,
	})
}

// canReceiveFromHash is CanReceivePrivateMessageFrom for a
// sender who is not a local player.
func canReceiveFromHash(recipient *game.Player, senderHash int64) bool {
	relations := recipient.Relations()
	if relations.HasIgnore(senderHash) {
		return false
	}
	switch relations.GetStatus() {
	case game.PrivateChatOff:
		return false
	case game.PrivateChatFriendsOnly:
		return relations.HasFriend(senderHash)
	default:
		return true
	}
}

// crossSendPM publishes a PM to a player present on a peer
// world. ok=false means not present / not accepting, and the
// caller reports offline as before.
func crossSendPM(p *game.Player, recipientName *accountRef, text string) bool {
	presence, ok := crossRemotePresence(recipientName.key)
	if !ok {
		return false
	}
	senderRef := accountNameOf(p.Username)
	if senderRef == nil || !presence.VisibleTo(senderRef.encoded) ||
		presence.IgnoresHash(senderRef.encoded) {
		return false
	}
	crossPublish(socialbus.Message{
		Kind:        socialbus.KindPrivateMessage,
		FromAccount: senderRef.key,
		FromDisplay: shared.displayNameOf(p),
		ToAccount:   recipientName.key,
		Text:        text,
	}, senderRef.key)
	fcSendPacket(p, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPrivateOut, Text: text,
		From: presence.Display, PlayerID: -1,
		ChatType: 6, HasChatType: true,
	}))
	return true
}

func crossDeliverChannelChat(msg socialbus.Message) {
	shared.mu.Lock()
	channel := fcChannels[msg.Channel]
	var members []*game.Player
	if channel != nil {
		for _, member := range channel.members {
			members = append(members, member)
		}
	}
	shared.mu.Unlock()
	if channel == nil || len(members) == 0 {
		return
	}
	sender := accountNameOf(msg.FromAccount)
	text := fcCleanMessage(msg.Text, 160)
	if sender == nil || text == "" {
		return
	}
	name := msg.ChannelName
	if name == "" {
		name = channel.profile.channelName
	}
	display := msg.FromDisplay
	if display == "" {
		display = shownName(msg.FromAccount, sender.display)
	}
	for _, member := range members {
		shared.mu.Lock()
		offline := fcOffline[member.Index]
		shared.mu.Unlock()
		if offline || member.Relations().HasIgnore(sender.encoded) {
			continue
		}
		fcSendPacket(member, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
			Kind: protocol.ChatKindChannel, Text: text,
			From: display, Prefix: name,
			PlayerID: -1, ChatType: 9, HasChatType: true,
		}))
	}
}

// crossChannelFor returns the local channel, creating it from a
// replicated profile when absent. Nil when no profile is known.
func crossChannelFor(ownerKey string, profile *socialbus.ChannelProfile) *fcChannel {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if channel := fcChannels[ownerKey]; channel != nil {
		return channel
	}
	if profile == nil {
		return nil
	}
	channel := &fcChannel{
		ownerKey: ownerKey,
		profile:  fcProfileFromBus(ownerKey, profile),
		members:  map[int]*game.Player{},
		remote:   map[string]fcRemoteMember{},
	}
	fcChannels[ownerKey] = channel
	return channel
}

func crossChannelJoin(msg socialbus.Message) {
	if fcLocalPlayerByAccount(msg.FromAccount) != nil {
		return
	}
	channel := crossChannelFor(msg.Channel, msg.Profile)
	if channel == nil {
		return
	}
	shared.mu.Lock()
	if channel.remote == nil {
		channel.remote = map[string]fcRemoteMember{}
	}
	channel.remote[msg.FromAccount] = fcRemoteMember{
		display: msg.FromDisplay, world: msg.FromWorld, rank: msg.Rank,
	}
	shared.mu.Unlock()
	fcBroadcastChannel(msg.Channel)
}

func crossChannelLeave(msg socialbus.Message) {
	shared.mu.Lock()
	channel := fcChannels[msg.Channel]
	if channel != nil {
		delete(channel.remote, msg.FromAccount)
	}
	shared.mu.Unlock()
	if channel != nil {
		fcMaybeDropChannel(msg.Channel)
		fcBroadcastChannel(msg.Channel)
	}
}

func crossChannelKick(msg socialbus.Message) {
	if msg.BanUntil > 0 {
		fcRecordBan(msg.Channel, msg.ToAccount, msg.BanUntil)
	}
	// Remote member record goes regardless of where target is.
	shared.mu.Lock()
	if channel := fcChannels[msg.Channel]; channel != nil {
		delete(channel.remote, msg.ToAccount)
	}
	shared.mu.Unlock()
	if target := fcLocalPlayerByAccount(msg.ToAccount); target != nil {
		shared.mu.Lock()
		ownerKey := fcMembership[target.Index]
		shared.mu.Unlock()
		if ownerKey == msg.Channel {
			target.Relations().SetFriendsChatLastOwner("")
			fcPersist(target)
			fcNotification(target, "You have been kicked from the channel.")
			fcRemoveMember(msg.Channel, target.Index)
			if msg.BanUntil > 0 {
				fcRecordBan(msg.Channel, msg.ToAccount, msg.BanUntil)
			}
			fcSendSnapshot(target)
			return
		}
	}
	fcMaybeDropChannel(msg.Channel)
	if msg.BanUntil > 0 {
		fcRecordBan(msg.Channel, msg.ToAccount, msg.BanUntil)
	}
	fcBroadcastChannel(msg.Channel)
}

func crossChannelClose(msg socialbus.Message) {
	shared.mu.Lock()
	channel := fcChannels[msg.Channel]
	shared.mu.Unlock()
	if channel == nil {
		return
	}
	// Like fcCloseChannel, minus republishing.
	shared.mu.Lock()
	delete(fcChannels, msg.Channel)
	delete(fcBans, msg.Channel)
	members := make([]*game.Player, 0, len(channel.members))
	for _, member := range channel.members {
		members = append(members, member)
		delete(fcMembership, member.Index)
	}
	shared.mu.Unlock()
	for _, member := range members {
		member.SetAttribute(clanChatAttr, nil)
		member.Relations().SetFriendsChatLastOwner("")
		fcPersist(member)
		fcNotification(member, "You have been removed from this channel.")
		fcSendSnapshot(member)
		shared.emit("friends-chat:left", map[string]any{"player": member, "channelKey": msg.Channel})
	}
}

func crossChannelProfile(msg socialbus.Message) {
	if msg.Profile == nil {
		return
	}
	shared.mu.Lock()
	channel := fcChannels[msg.Channel]
	if channel == nil || channel.profile.system {
		shared.mu.Unlock()
		return
	}
	channel.profile = fcProfileFromBus(msg.Channel, msg.Profile)
	shared.mu.Unlock()
	fcBroadcastChannel(msg.Channel)
}

// fcMaybeDropChannel deletes a channel with no local or remote
// members (and no pending setup), mirroring fcRemoveMember.
func fcMaybeDropChannel(ownerKey string) {
	shared.mu.Lock()
	channel := fcChannels[ownerKey]
	if channel != nil && len(channel.members) == 0 && len(channel.remote) == 0 {
		if _, pending := fcPendingSetups[ownerKey]; !pending {
			delete(fcChannels, ownerKey)
		}
		delete(fcBans, ownerKey)
	}
	shared.mu.Unlock()
}

func fcProfileToBus(profile *fcProfile) *socialbus.ChannelProfile {
	if profile == nil || profile.system {
		return nil
	}
	out := &socialbus.ChannelProfile{
		OwnerName:   profile.ownerName,
		ChannelName: profile.channelName,
		EntryRank:   profile.entryRank,
		TalkRank:    profile.talkRank,
		KickRank:    profile.kickRank,
		FriendRanks: map[int64]int{},
	}
	for friend := range profile.friends {
		out.Friends = append(out.Friends, friend)
		out.FriendRanks[friend] = profile.friendRanks[friend]
	}
	for ignore := range profile.ignores {
		out.Ignores = append(out.Ignores, ignore)
	}
	sort.Slice(out.Friends, func(i, j int) bool { return out.Friends[i] < out.Friends[j] })
	sort.Slice(out.Ignores, func(i, j int) bool { return out.Ignores[i] < out.Ignores[j] })
	return out
}

func fcProfileFromBus(ownerKey string, in *socialbus.ChannelProfile) *fcProfile {
	profile := &fcProfile{
		ownerKey: ownerKey, ownerName: in.OwnerName,
		channelName: in.ChannelName,
		entryRank:   in.EntryRank, talkRank: in.TalkRank, kickRank: in.KickRank,
		friends: map[int64]bool{}, ignores: map[int64]bool{},
		friendRanks: map[int64]int{},
	}
	for _, friend := range in.Friends {
		profile.friends[friend] = true
		profile.friendRanks[friend] = clampInt(in.FriendRanks[friend], 0, 6)
	}
	for _, ignore := range in.Ignores {
		profile.ignores[ignore] = true
	}
	return profile
}

// crossPublishProfile replicates the owner's channel profile.
func crossPublishProfile(p *game.Player) {
	owner := accountNameOf(p.Username)
	if owner == nil {
		return
	}
	profile := fcProfileFromPlayer(p, owner)
	if profile.channelName == "" {
		return
	}
	crossPublish(socialbus.Message{
		Kind:        socialbus.KindChannelProfile,
		FromAccount: owner.key,
		FromDisplay: shared.displayNameOf(p),
		Channel:     owner.key,
		ChannelName: profile.channelName,
		Profile:     fcProfileToBus(profile),
	}, "")
}

// --- ::worlds / ::hop --------------------------------------------

func crossWorldsList() []HopWorld {
	shared.mu.Lock()
	fn := shared.crossWorlds
	shared.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func worldsCommand(event *game.CommandEvent) bool {
	p := event.Player
	worlds := crossWorldsList()
	if len(worlds) == 0 {
		p.SendMessage("This server has one world.")
		return true
	}
	_, selfID := crossBus()
	for _, world := range worlds {
		state := "offline"
		if world.Online {
			state = fmt.Sprintf("%d online", world.Players)
		}
		marker := ""
		if world.ID == selfID {
			marker = " (you are here)"
		}
		p.SendMessage(fmt.Sprintf("World %d: %s - %s%s", world.ID, world.Name, state, marker))
	}
	p.SendMessage("Use ::hop <world> to switch worlds.")
	return true
}

func hopCommand(event *game.CommandEvent) bool {
	p := event.Player
	worlds := crossWorldsList()
	if len(worlds) == 0 {
		p.SendMessage("This server has one world.")
		return true
	}
	if len(event.Parts) < 2 {
		p.SendMessage("Usage: ::hop <world> (see ::worlds)")
		return true
	}
	id, err := strconv.Atoi(strings.TrimSpace(event.Parts[1]))
	if err != nil {
		p.SendMessage("Usage: ::hop <world> (see ::worlds)")
		return true
	}
	_, selfID := crossBus()
	for _, world := range worlds {
		if world.ID != id {
			continue
		}
		if world.ID == selfID {
			p.SendMessage("You are already on that world.")
			return true
		}
		shared.mu.Lock()
		hop := shared.crossHop
		shared.mu.Unlock()
		if hop == nil {
			p.SendMessage("World hopping is not available here.")
			return true
		}
		p.SendMessage(fmt.Sprintf(
			"Hopping to world %d (%s). Logging out - reconnect at %s (gateway port %d, game port %d) and log back in.",
			world.ID, world.Name, world.Host, world.GatewayPort, world.GamePort))
		if !hop(p, world) {
			p.SendMessage("Could not hop right now.")
		}
		return true
	}
	p.SendMessage(fmt.Sprintf("No world %d. See ::worlds.", id))
	return true
}
