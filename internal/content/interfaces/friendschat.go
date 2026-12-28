package interfaces

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/socialbus"
)

// FriendsChatManager (FriendsChatManager.js): friends-chat
// channels, snapshots, private messages, chat filters.
// Offline owner profiles load through the injected source
// (PLAYER_PERSISTENCE.load); unwired, joining an offline
// owner's channel reports it does not exist, fail-closed.

const (
	rankUnranked = -1
	rankFriend   = 0
	rankRecruit  = 1
	rankCorporal = 2
	rankSergeant = 3
	rankGeneral  = 6
	rankOwner    = 7
	rankJMod     = 127
)

var friendsChatRanks = map[string]int{
	"Unranked": -1, "Friend": 0, "Recruit": 1, "Corporal": 2,
	"Sergeant": 3, "Lieutenant": 4, "Captain": 5, "General": 6,
	"Owner": 7, "JagexModerator": 127,
}

const (
	chatFiltersAttr    = "chat.filters"
	clanChatAttr       = "clan-chat:channel"
	friendsPanelAttr   = "friends-list:panel"
	friendsPanelVarbit = 6516
	socialTabUID       = (161 << 16) | 85
)

var rankOptions = []string{
	"Anyone", "Any friends", "Recruit+", "Corporal+", "Sergeant+",
	"Lieutenant+", "Captain+", "General+", "Only me",
}

type fcProfile struct {
	system      bool
	ownerKey    string
	ownerName   string
	channelName string
	entryRank   int
	talkRank    int
	kickRank    int
	friends     map[int64]bool
	ignores     map[int64]bool
	friendRanks map[int64]int
	admits      func(*game.Player) bool
	rankOf      func(*game.Player) int
}

type fcChannel struct {
	ownerKey string
	profile  *fcProfile
	members  map[int]*game.Player
	// remote: members online on peer worlds (Phase 180),
	// keyed by account key.
	remote map[string]fcRemoteMember
}

var (
	fcChannels       = map[string]*fcChannel{}
	fcMembership     = map[int]string{}
	fcBans           = map[string]map[string]int64{}
	fcOffline        = map[int]bool{}
	fcPendingJoins   = map[int]*game.Player{}
	fcPendingSetups  = map[string]*fcSetup{}
	fcSystemProfiles = map[string]*fcProfile{}
)

type fcSetup struct {
	channelName string
	entryRank   int
	talkRank    int
	kickRank    int
}

// OfflineChannelProfile is an offline owner's saved channel
// setup (profileFromSave).
type OfflineChannelProfile struct {
	ChannelName string
	EntryRank   int
	TalkRank    int
	KickRank    int
	Friends     []int64
	Ignores     []int64
	FriendRanks map[int64]int
}

type accountRef struct {
	key     string
	display string
	encoded int64
	system  bool
}

var accountNamePattern = regexp.MustCompile(`^[a-z0-9 ]+$`)
var channelNamePattern = regexp.MustCompile(`(?i)^[a-z0-9 _-]+$`)

func accountNameOf(value string) *accountRef {
	key := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(value, "_", " ")), " "))
	if len(key) < 1 || len(key) > 12 || !accountNamePattern.MatchString(key) {
		return nil
	}
	encoded := game.StringToLong(key)
	if encoded <= 0 {
		return nil
	}
	return &accountRef{key: key, display: game.FormatName(strings.ReplaceAll(key, " ", "_")), encoded: encoded}
}

func resolveDisplayName(value string) string {
	shared.mu.Lock()
	source := shared.displayNames
	shared.mu.Unlock()
	if source != nil && source.Resolve != nil {
		if resolved, ok := source.Resolve(value); ok {
			return resolved
		}
		return ""
	}
	return value
}

func typedAccount(value string) *accountRef {
	return accountNameOf(resolveDisplayName(value))
}

func shownName(key, fallback string) string {
	shared.mu.Lock()
	source := shared.displayNames
	shared.mu.Unlock()
	if source != nil && source.EntryOf != nil {
		if name, _, ok := source.EntryOf(key); ok && name != "" {
			return name
		}
	}
	return fallback
}

func previousNameOf(key string) string {
	shared.mu.Lock()
	source := shared.displayNames
	shared.mu.Unlock()
	if source != nil && source.PreviousNameOf != nil {
		return source.PreviousNameOf(key)
	}
	return ""
}

func fcSendPacket(p *game.Player, packet []byte) {
	if s := senderOf(p); s != nil {
		s.SendPacket(packet)
	}
}

func fcNotification(p *game.Player, text string) {
	fcSendPacket(p, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindGame, Text: text, PlayerID: -1,
		ChatType: 11, HasChatType: true,
	}))
}

func fcPersist(p *game.Player) {
	shared.mu.Lock()
	requester := shared.saveRequester
	shared.mu.Unlock()
	if requester != nil {
		requester(p, "clan-roster")
	}
}

func fcOnlinePlayer(name *accountRef) *game.Player {
	for _, candidate := range shared.players() {
		if ref := accountNameOf(candidate.Username); ref != nil && ref.key == name.key {
			shared.mu.Lock()
			offline := fcOffline[candidate.Index]
			shared.mu.Unlock()
			if !offline {
				return candidate
			}
			return nil
		}
	}
	return nil
}

func fcMemberRank(profile *fcProfile, p *game.Player) int {
	if shared.rightsID(p) > 0 {
		return rankJMod
	}
	if profile.system {
		if profile.rankOf != nil {
			return profile.rankOf(p)
		}
		return rankUnranked
	}
	if owner := accountNameOf(profile.ownerName); owner != nil && p.GetLongUsername() == owner.encoded {
		return rankOwner
	}
	if !profile.friends[p.GetLongUsername()] {
		return rankUnranked
	}
	if rank, ok := profile.friendRanks[p.GetLongUsername()]; ok {
		return rank
	}
	return rankFriend
}

func fcProfileFromPlayer(p *game.Player, owner *accountRef) *fcProfile {
	relations := p.Relations()
	profile := &fcProfile{
		ownerKey: owner.key, ownerName: p.Username,
		channelName: relations.GetFriendsChatChannelName(),
		entryRank:   relations.GetFriendsChatEntryRank(),
		talkRank:    relations.GetFriendsChatTalkRank(),
		kickRank:    relations.GetFriendsChatKickRank(),
		friends:     map[int64]bool{}, ignores: map[int64]bool{},
		friendRanks: map[int64]int{},
	}
	for _, friend := range relations.GetFriendList() {
		profile.friends[friend] = true
		profile.friendRanks[friend] = relations.GetFriendRank(friend)
	}
	for _, ignore := range relations.GetIgnoreList() {
		profile.ignores[ignore] = true
	}
	return profile
}

func fcLoadOwnerProfile(owner *accountRef) *fcProfile {
	shared.mu.Lock()
	system := fcSystemProfiles[owner.key]
	source := shared.offlineProfile
	shared.mu.Unlock()
	if system != nil {
		return system
	}
	if online := fcOnlinePlayer(owner); online != nil {
		return fcProfileFromPlayer(online, owner)
	}
	if source == nil {
		return nil
	}
	saved, ok := source(owner.display)
	if !ok {
		return nil
	}
	profile := &fcProfile{
		ownerKey: owner.key, ownerName: owner.display,
		channelName: saved.ChannelName, entryRank: saved.EntryRank,
		talkRank: saved.TalkRank, kickRank: saved.KickRank,
		friends: map[int64]bool{}, ignores: map[int64]bool{},
		friendRanks: map[int64]int{},
	}
	for _, friend := range saved.Friends {
		profile.friends[friend] = true
	}
	for _, ignore := range saved.Ignores {
		profile.ignores[ignore] = true
	}
	for encoded, rank := range saved.FriendRanks {
		if profile.friends[encoded] {
			profile.friendRanks[encoded] = clampInt(rank, 0, 6)
		}
	}
	return profile
}

func fcSystemOwner(raw string) *accountRef {
	key := nameKey(raw)
	shared.mu.Lock()
	profile := fcSystemProfiles[key]
	shared.mu.Unlock()
	if profile == nil {
		return nil
	}
	return &accountRef{key: key, display: profile.ownerName, system: true}
}

// fcRegisterSystemChannel is registerSystemChannel.
func fcRegisterSystemChannel(rawKey string, fields map[string]any) {
	key := nameKey(rawKey)
	profile := &fcProfile{
		system: true, ownerKey: key,
		entryRank: rankUnranked, talkRank: rankUnranked, kickRank: rankOwner,
		friends: map[int64]bool{}, ignores: map[int64]bool{}, friendRanks: map[int64]int{},
	}
	profile.ownerName, _ = fields["ownerName"].(string)
	profile.channelName, _ = fields["channelName"].(string)
	if rank, ok := attrInt(fields["entryRank"]); ok {
		profile.entryRank = rank
	}
	if rank, ok := attrInt(fields["talkRank"]); ok {
		profile.talkRank = rank
	}
	if rank, ok := attrInt(fields["kickRank"]); ok {
		profile.kickRank = rank
	}
	profile.admits, _ = fields["admits"].(func(*game.Player) bool)
	profile.rankOf, _ = fields["rankOf"].(func(*game.Player) int)
	shared.mu.Lock()
	fcSystemProfiles[key] = profile
	channel := fcChannels[key]
	if channel != nil {
		channel.profile = profile
	}
	shared.mu.Unlock()
	if channel != nil {
		fcBroadcastChannel(key)
	}
}

func fcRemoveSystemChannel(rawKey string) {
	key := nameKey(rawKey)
	shared.mu.Lock()
	delete(fcSystemProfiles, key)
	channel := fcChannels[key]
	shared.mu.Unlock()
	if channel != nil {
		fcCloseChannel(key, channel)
	}
}

func fcBroadcastChannel(ownerKey string) {
	shared.mu.Lock()
	channel := fcChannels[ownerKey]
	var members []*game.Player
	if channel != nil {
		for _, member := range channel.members {
			members = append(members, member)
		}
	}
	shared.mu.Unlock()
	for _, member := range members {
		fcSendSnapshot(member)
	}
}

func fcRemoveMember(ownerKey string, playerIndex int) {
	shared.mu.Lock()
	channel := fcChannels[ownerKey]
	if channel == nil {
		shared.mu.Unlock()
		return
	}
	member := channel.members[playerIndex]
	delete(channel.members, playerIndex)
	delete(fcMembership, playerIndex)
	empty := len(channel.members) == 0 && len(channel.remote) == 0
	if empty {
		if _, pending := fcPendingSetups[ownerKey]; !pending {
			delete(fcChannels, ownerKey)
		}
		delete(fcBans, ownerKey)
	}
	shared.mu.Unlock()
	if member != nil {
		member.SetAttribute(clanChatAttr, nil)
		if ref := accountNameOf(member.Username); ref != nil && !channel.profile.system {
			crossPublish(socialbus.Message{
				Kind: socialbus.KindChannelLeave, FromAccount: ref.key,
				FromDisplay: shared.displayNameOf(member), Channel: ownerKey,
			}, "")
			crossPublishPresence(member)
		}
	}
	if !empty {
		fcBroadcastChannel(ownerKey)
	}
	if member != nil {
		shared.emit("friends-chat:left", map[string]any{"player": member, "channelKey": ownerKey})
	}
}

func fcCloseChannel(ownerKey string, channel *fcChannel) {
	if !channel.profile.system {
		crossPublish(socialbus.Message{
			Kind: socialbus.KindChannelClose, FromAccount: ownerKey,
			Channel: ownerKey, ChannelName: channel.profile.channelName,
		}, "")
	}
	shared.mu.Lock()
	delete(fcChannels, ownerKey)
	delete(fcBans, ownerKey)
	members := make([]*game.Player, 0, len(channel.members))
	for _, member := range channel.members {
		members = append(members, member)
		delete(fcMembership, member.Index)
	}
	shared.mu.Unlock()
	if owner := accountNameOf(ownerKey); owner != nil {
		if online := fcOnlinePlayer(owner); online != nil {
			fcNotification(online, "Your chat-channel has now been disabled!")
		}
	}
	for _, member := range members {
		member.SetAttribute(clanChatAttr, nil)
		member.Relations().SetFriendsChatLastOwner("")
		fcPersist(member)
		fcNotification(member, "You have been removed from this channel.")
		fcSendSnapshot(member)
		shared.emit("friends-chat:left", map[string]any{"player": member, "channelKey": ownerKey})
	}
}

// fcJoin is FriendsChatManager.join.
func fcJoin(p *game.Player, rawOwnerName string, notify, rejoin bool) bool {
	ownerName := fcSystemOwner(rawOwnerName)
	if ownerName == nil {
		ownerName = accountNameOf(rawOwnerName)
	}
	if ownerName == nil {
		if notify {
			fcNotification(p, "The channel you tried to join does not exist.")
		}
		return false
	}
	shared.mu.Lock()
	channel := fcChannels[ownerName.key]
	shared.mu.Unlock()
	var profile *fcProfile
	if channel != nil {
		profile = channel.profile
	} else {
		profile = fcLoadOwnerProfile(ownerName)
	}
	if profile == nil || profile.channelName == "" {
		if notify {
			fcNotification(p, "The channel you tried to join does not exist.")
		}
		return false
	}
	if rejoin {
		fcNotification(p, "Attempting to join chat-channel...")
	}
	memberName := accountNameOf(p.Username)
	rank := fcMemberRank(profile, p)
	privileged := rank == rankJMod
	if !privileged && memberName != nil &&
		(profile.ignores[memberName.encoded] || (profile.admits != nil && !profile.admits(p))) {
		if notify {
			fcNotification(p, "You are not allowed to join this user's chat-channel.")
		}
		return false
	}
	shared.mu.Lock()
	bannedUntil := int64(0)
	if bans := fcBans[ownerName.key]; bans != nil && memberName != nil {
		bannedUntil = bans[memberName.key]
	}
	previous := fcMembership[p.Index]
	shared.mu.Unlock()
	if !privileged && bannedUntil > time.Now().UnixMilli() {
		if notify {
			fcNotification(p, "You are temporarily banned from this chat-channel.")
		}
		return false
	}
	if !privileged && rank < profile.entryRank {
		if notify {
			fcNotification(p, "You do not have a high enough rank to join this chat-channel.")
		}
		return false
	}
	if previous == ownerName.key {
		fcSendSnapshot(p)
		return true
	}
	if previous != "" {
		fcRemoveMember(previous, p.Index)
	}
	shared.mu.Lock()
	channel = fcChannels[ownerName.key]
	if channel == nil {
		channel = &fcChannel{ownerKey: ownerName.key, profile: profile, members: map[int]*game.Player{}}
		fcChannels[ownerName.key] = channel
	}
	full := len(channel.members) >= 500
	var candidate *game.Player
	candidateRank := 0
	if full {
		for _, member := range channel.members {
			memberRank := fcMemberRank(profile, member)
			if memberRank < rank && (candidate == nil || memberRank < candidateRank) {
				candidate, candidateRank = member, memberRank
			}
		}
	}
	shared.mu.Unlock()
	if full {
		if candidate == nil {
			if notify {
				fcNotification(p, "This chat-channel is currently full.")
			}
			return false
		}
		candidate.Relations().SetFriendsChatLastOwner("")
		fcRemoveMember(ownerName.key, candidate.Index)
		fcSendSnapshot(candidate)
		fcNotification(candidate, "You have been removed from this channel.")
	}
	shared.mu.Lock()
	channel.members[p.Index] = p
	fcMembership[p.Index] = ownerName.key
	shared.mu.Unlock()
	p.SetAttribute(clanChatAttr, channel)
	if profile.system {
		p.Relations().SetFriendsChatLastOwner(ownerName.key)
	} else {
		p.Relations().SetFriendsChatLastOwner(profile.ownerName)
	}
	fcPersist(p)
	if notify {
		fcNotification(p, "Now talking in chat-channel "+profile.channelName)
		fcNotification(p, "To talk, start each line of chat with the / symbol.")
	}
	fcBroadcastChannel(ownerName.key)
	shared.emit("friends-chat:joined", map[string]any{
		"player": p, "channelKey": ownerName.key, "rejoin": rejoin,
	})
	if !profile.system {
		if ref := accountNameOf(p.Username); ref != nil {
			crossPublish(socialbus.Message{
				Kind: socialbus.KindChannelJoin, FromAccount: ref.key,
				FromDisplay: shared.displayNameOf(p), Channel: ownerName.key,
				ChannelName: profile.channelName, Rank: rank,
				Profile: fcProfileToBus(profile),
			}, "")
			crossPublishPresence(p)
		}
	}
	return true
}

func fcLeave(p *game.Player, notify bool) {
	shared.mu.Lock()
	ownerKey := fcMembership[p.Index]
	delete(fcPendingJoins, p.Index)
	shared.mu.Unlock()
	p.Relations().SetFriendsChatLastOwner("")
	fcPersist(p)
	if ownerKey == "" {
		fcSendSnapshot(p)
		return
	}
	fcRemoveMember(ownerKey, p.Index)
	fcSendSnapshot(p)
	if notify {
		fcNotification(p, "You have left the channel.")
	}
}

func fcRequestJoin(p *game.Player, rawOwnerName string) {
	shared.mu.Lock()
	_, inChannel := fcMembership[p.Index]
	_, pending := fcPendingJoins[p.Index]
	if !inChannel && !pending {
		fcPendingJoins[p.Index] = p
	}
	shared.mu.Unlock()
	if inChannel {
		fcNotification(p, "Please wait until you are logged out of your previous chat-channel.")
		return
	}
	if pending {
		return
	}
	fcNotification(p, "Attempting to join chat-channel...")
	shared.later(1, func() {
		shared.mu.Lock()
		if fcPendingJoins[p.Index] != p {
			shared.mu.Unlock()
			return
		}
		delete(fcPendingJoins, p.Index)
		shared.mu.Unlock()
		if system := fcSystemOwner(rawOwnerName); system != nil {
			fcJoin(p, system.key, true, false)
		} else {
			fcJoin(p, resolveDisplayName(rawOwnerName), true, false)
		}
	})
}

// fcRecordBan stores a channel ban. Called again after member
// removal: emptying a channel deletes its ban table, and the
// ban must outlive that (rejoin recreates the channel).
func fcRecordBan(ownerKey, account string, until int64) {
	shared.mu.Lock()
	if fcBans[ownerKey] == nil {
		fcBans[ownerKey] = map[string]int64{}
	}
	fcBans[ownerKey][account] = until
	shared.mu.Unlock()
}

func fcKick(p *game.Player, rawTargetName string) {
	shared.mu.Lock()
	ownerKey := fcMembership[p.Index]
	channel := fcChannels[ownerKey]
	shared.mu.Unlock()
	targetName := typedAccount(rawTargetName)
	if ownerKey == "" || channel == nil || targetName == nil {
		return
	}
	kickerRank := fcMemberRank(channel.profile, p)
	if kickerRank != rankJMod && kickerRank < max(rankCorporal, channel.profile.kickRank) {
		fcNotification(p, "You are not a high enough rank to kick from this chat-channel.")
		return
	}
	var target *game.Player
	shared.mu.Lock()
	for _, member := range channel.members {
		if member.GetLongUsername() == targetName.encoded {
			target = member
		}
	}
	remoteTarget, isRemote := channel.remote[targetName.key]
	shared.mu.Unlock()
	if target == nil && isRemote {
		// Cross-world kick: publish kick+ban; the target's
		// world removes and notifies them.
		if remoteTarget.rank >= kickerRank {
			fcNotification(p, "You can only kick chat-channel members with a lower rank.")
			return
		}
		banUntil := time.Now().UnixMilli() + 60*60*1000
		shared.mu.Lock()
		if fcBans[ownerKey] == nil {
			fcBans[ownerKey] = map[string]int64{}
		}
		fcBans[ownerKey][targetName.key] = banUntil
		delete(channel.remote, targetName.key)
		shared.mu.Unlock()
		if ref := accountNameOf(p.Username); ref != nil {
			crossPublish(socialbus.Message{
				Kind: socialbus.KindChannelKick, FromAccount: ref.key,
				FromDisplay: shared.displayNameOf(p), ToAccount: targetName.key,
				Channel: ownerKey, BanUntil: banUntil,
			}, "")
		}
		fcBroadcastChannel(ownerKey)
		return
	}
	if target == nil || target == p || fcMemberRank(channel.profile, target) >= kickerRank {
		fcNotification(p, "You can only kick chat-channel members with a lower rank.")
		return
	}
	banUntil := time.Now().UnixMilli() + 60*60*1000
	shared.mu.Lock()
	if fcBans[ownerKey] == nil {
		fcBans[ownerKey] = map[string]int64{}
	}
	fcBans[ownerKey][targetName.key] = banUntil
	shared.mu.Unlock()
	if ref := accountNameOf(p.Username); ref != nil && !channel.profile.system {
		crossPublish(socialbus.Message{
			Kind: socialbus.KindChannelKick, FromAccount: ref.key,
			FromDisplay: shared.displayNameOf(p), ToAccount: targetName.key,
			Channel: ownerKey, BanUntil: banUntil,
		}, "")
	}
	target.Relations().SetFriendsChatLastOwner("")
	fcPersist(target)
	fcNotification(target, "You have been kicked from the channel.")
	fcRemoveMember(ownerKey, target.Index)
	fcRecordBan(ownerKey, targetName.key, banUntil)
	fcSendSnapshot(target)
}

// FriendsChannelView is the plugin-facing channel view
// (channelOf/channelByKey).
type FriendsChannelView struct {
	Key       string
	OwnerName string
	Name      string
	Members   []*game.Player
	KickRank  int
	RankOf    func(*game.Player) int
}

func fcChannelByKey(ownerKey string) *FriendsChannelView {
	if ownerKey == "" {
		return nil
	}
	shared.mu.Lock()
	channel := fcChannels[ownerKey]
	shared.mu.Unlock()
	if channel == nil {
		return nil
	}
	view := &FriendsChannelView{
		Key: ownerKey, OwnerName: channel.profile.ownerName,
		Name:     channel.profile.channelName,
		KickRank: max(rankCorporal, channel.profile.kickRank),
	}
	shared.mu.Lock()
	for _, member := range channel.members {
		view.Members = append(view.Members, member)
	}
	shared.mu.Unlock()
	profile := channel.profile
	view.RankOf = func(member *game.Player) int { return fcMemberRank(profile, member) }
	return view
}

func fcChannelOf(p *game.Player) *FriendsChannelView {
	shared.mu.Lock()
	key := fcMembership[p.Index]
	shared.mu.Unlock()
	return fcChannelByKey(key)
}

func fcCleanMessage(value string, maxLength int) string {
	cleaned := strings.TrimSpace(strings.NewReplacer("<", "", ">", "").Replace(value))
	if len(cleaned) > maxLength {
		cleaned = cleaned[:maxLength]
	}
	return cleaned
}

func fcAllowChat(p *game.Player, text string) bool {
	if shared.isMuted(p) {
		p.SendMessage("You are muted and cannot chat.")
		return false
	}
	shared.mu.Lock()
	blocked := shared.blockedWord
	shared.mu.Unlock()
	if blocked != nil && blocked(text) {
		p.SendMessage("Your message did not make it past the filter.")
		return false
	}
	return true
}

func fcDeliverPrivateMessage(senderPlayer, recipient *game.Player, rawText string) bool {
	text := fcCleanMessage(rawText, 160)
	if text == "" || recipient == nil || !recipient.Relations().CanReceivePrivateMessageFrom(senderPlayer) {
		return false
	}
	fcSendPacket(recipient, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPrivateIn, Text: text,
		From: shared.displayNameOf(senderPlayer), PlayerID: senderPlayer.Index,
		ChatType: 3, HasChatType: true,
	}))
	fcSendPacket(senderPlayer, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindPrivateOut, Text: text,
		From: shared.displayNameOf(recipient), PlayerID: recipient.Index,
		ChatType: 6, HasChatType: true,
	}))
	return true
}

func fcHandlePrivateMessage(p *game.Player, rawRecipient, rawText string) (*game.Player, string, bool) {
	recipientName := typedAccount(rawRecipient)
	text := fcCleanMessage(rawText, 160)
	if text == "" || !fcAllowChat(p, text) {
		return nil, "", false
	}
	if recipientName == nil || !p.Relations().HasFriend(recipientName.encoded) {
		p.SendMessage("Please add that player to your friends list first.")
		return nil, "", false
	}
	recipient := fcOnlinePlayer(recipientName)
	if recipient == nil {
		// Phase 180: online on a peer world?
		if crossSendPM(p, recipientName, text) {
			if int(p.Relations().GetStatus()) == 2 {
				fcSetChatFilters(p, p.Relations().GetPublicChatMode(), 1, p.Relations().GetTradeChatMode())
			}
			return nil, text, true
		}
		p.SendMessage("This player is currently offline.")
		return nil, "", false
	}
	if !recipient.Relations().CanReceivePrivateMessageFrom(p) {
		p.SendMessage("This player is currently offline.")
		return nil, "", false
	}
	if int(p.Relations().GetStatus()) == 2 {
		fcSetChatFilters(p, p.Relations().GetPublicChatMode(), 1, p.Relations().GetTradeChatMode())
	}
	fcDeliverPrivateMessage(p, recipient, text)
	return recipient, text, true
}

func fcSetChatFilters(p *game.Player, publicMode, privateMode, tradeMode int) {
	p.Relations().SetChatModes(publicMode, privateMode, tradeMode)
	relations := p.Relations()
	p.SetAttribute(chatFiltersAttr, []any{
		relations.GetPublicChatMode(), int(relations.GetStatus()), relations.GetTradeChatMode(),
	})
	fcSendSnapshot(p)
	fcRefreshFriendWatchers(p.GetLongUsername(), p)
	crossPublishPresence(p)
}

func fcHandleChat(p *game.Player, rawText string) {
	shared.mu.Lock()
	ownerKey := fcMembership[p.Index]
	channel := fcChannels[ownerKey]
	shared.mu.Unlock()
	if channel == nil {
		fcNotification(p, "You are not currently in a chat-channel.")
		return
	}
	text := fcCleanMessage(rawText, 160)
	if text == "" || !fcAllowChat(p, text) {
		return
	}
	rank := fcMemberRank(channel.profile, p)
	if rank != rankJMod && rank < channel.profile.talkRank {
		fcNotification(p, "You are not a high enough rank to talk in this chat-channel.")
		return
	}
	shared.mu.Lock()
	members := make([]*game.Player, 0, len(channel.members))
	for _, member := range channel.members {
		members = append(members, member)
	}
	shared.mu.Unlock()
	for _, member := range members {
		shared.mu.Lock()
		offline := fcOffline[member.Index]
		shared.mu.Unlock()
		if offline || member.Relations().HasIgnore(p.GetLongUsername()) {
			continue
		}
		fcSendPacket(member, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
			Kind: protocol.ChatKindChannel, Text: text,
			From: shared.displayNameOf(p), Prefix: channel.profile.channelName,
			PlayerID: p.Index, ChatType: 9, HasChatType: true,
		}))
	}
	if !channel.profile.system {
		if ref := accountNameOf(p.Username); ref != nil {
			crossPublish(socialbus.Message{
				Kind: socialbus.KindChannelChat, FromAccount: ref.key,
				FromDisplay: shared.displayNameOf(p), Channel: channel.ownerKey,
				ChannelName: channel.profile.channelName, Text: text, Rank: rank,
			}, ref.key)
		}
	}
}

func fcSendSnapshot(p *game.Player) {
	shared.mu.Lock()
	if fcOffline[p.Index] {
		shared.mu.Unlock()
		return
	}
	ownerKey := fcMembership[p.Index]
	channel := fcChannels[ownerKey]
	shared.mu.Unlock()
	relations := p.Relations()
	selfWorld := localWorldID()
	snapshot := protocol.FriendsChatSnapshot{}
	for _, encoded := range relations.GetFriendList() {
		display := game.FormatName(game.LongToString(encoded))
		online := fcOnlinePlayer(&accountRef{key: strings.ToLower(display), display: display, encoded: encoded})
		visible := online != nil && online.Relations().IsVisibleTo(p)
		name := shownName(display, display)
		if online != nil {
			name = shared.displayNameOf(online)
		}
		world := 0
		if visible {
			world = selfWorld
		} else if presence, ok := crossRemotePresence(strings.ToLower(display)); ok &&
			presence.VisibleTo(p.GetLongUsername()) {
			visible = true
			world = presence.World
			if presence.Display != "" {
				name = presence.Display
			}
		}
		snapshot.Friends = append(snapshot.Friends, protocol.FriendsChatFriend{
			Name: name, PreviousName: previousNameOf(display),
			World: world, Rank: relations.GetFriendRank(encoded), IsOnline: visible,
		})
	}
	sort.Slice(snapshot.Friends, func(i, j int) bool {
		if snapshot.Friends[i].IsOnline != snapshot.Friends[j].IsOnline {
			return snapshot.Friends[i].IsOnline
		}
		return snapshot.Friends[i].Name < snapshot.Friends[j].Name
	})
	for _, encoded := range relations.GetIgnoreList() {
		display := game.FormatName(game.LongToString(encoded))
		snapshot.Ignores = append(snapshot.Ignores, protocol.FriendsChatIgnore{
			Name: shownName(display, display), PreviousName: previousNameOf(display),
		})
	}
	sort.Slice(snapshot.Ignores, func(i, j int) bool {
		return snapshot.Ignores[i].Name < snapshot.Ignores[j].Name
	})
	if channel != nil {
		block := &protocol.FriendsChatChannel{
			Name:        channel.profile.channelName,
			Owner:       shownName(channel.ownerKey, channel.profile.ownerName),
			MinKickRank: channel.profile.kickRank,
			LocalRank:   fcMemberRank(channel.profile, p),
		}
		// Copy under the lock, build outside it: displayNameOf
		// and fcMemberRank (rightsID) take shared.mu themselves.
		shared.mu.Lock()
		localMembers := make([]*game.Player, 0, len(channel.members))
		for _, member := range channel.members {
			if !fcOffline[member.Index] {
				localMembers = append(localMembers, member)
			}
		}
		remoteMembers := make([]fcRemoteMember, 0, len(channel.remote))
		for _, remote := range channel.remote {
			remoteMembers = append(remoteMembers, remote)
		}
		shared.mu.Unlock()
		for _, member := range localMembers {
			block.Members = append(block.Members, protocol.FriendsChatChannelMember{
				Name: shared.displayNameOf(member), World: selfWorld,
				Rank: fcMemberRank(channel.profile, member),
			})
		}
		for _, remote := range remoteMembers {
			block.Members = append(block.Members, protocol.FriendsChatChannelMember{
				Name: remote.display, World: remote.world, Rank: remote.rank,
			})
		}
		sort.Slice(block.Members, func(i, j int) bool {
			return block.Members[i].Name < block.Members[j].Name
		})
		snapshot.Channel = block
	}
	fcSendPacket(p, protocol.EncodeFriendsChatSnapshot(snapshot))
}

func fcRefreshFriendWatchers(friend int64, excluded *game.Player) {
	for _, player := range shared.players() {
		if player == excluded {
			continue
		}
		shared.mu.Lock()
		offline := fcOffline[player.Index]
		shared.mu.Unlock()
		if !offline && player.Relations().HasFriend(friend) {
			fcSendSnapshot(player)
		}
	}
}

func fcRefreshOwnedChannel(p *game.Player) {
	owner := accountNameOf(p.Username)
	if owner == nil {
		return
	}
	shared.mu.Lock()
	channel := fcChannels[owner.key]
	_, system := fcSystemProfiles[owner.key]
	_, pending := fcPendingSetups[owner.key]
	shared.mu.Unlock()
	if channel == nil || system {
		return
	}
	old := channel.profile
	channel.profile = fcProfileFromPlayer(p, owner)
	if pending {
		channel.profile.channelName = old.channelName
		channel.profile.entryRank = old.entryRank
		channel.profile.talkRank = old.talkRank
		channel.profile.kickRank = old.kickRank
	}
	fcBroadcastChannel(owner.key)
	crossPublishProfile(p)
}

func fcHandleRelationAction(p *game.Player, action string, name string, rank int) {
	target := typedAccount(name)
	if target == nil {
		p.SendMessage("Unable to find a player with that name.")
		return
	}
	relations := p.Relations()
	wasIgnored := relations.HasIgnore(target.encoded)
	switch action {
	case "add_friend":
		relations.AddFriend(target.encoded)
	case "remove_friend":
		relations.DeleteFriend(target.encoded)
	case "set_friend_rank":
		if !relations.SetFriendRank(target.encoded, rank) {
			p.SendMessage("This player is not on your friends list.")
		}
	case "add_ignore":
		relations.AddIgnore(target.encoded)
	case "remove_ignore":
		relations.DeleteIgnore(target.encoded)
	}
	fcPersist(p)
	fcSendSnapshot(p)
	fcRefreshFriendWatchers(p.GetLongUsername(), p)
	crossPublishPresence(p)
	owner := accountNameOf(p.Username)
	if owner == nil {
		return
	}
	shared.mu.Lock()
	_, system := fcSystemProfiles[owner.key]
	channel := fcChannels[owner.key]
	shared.mu.Unlock()
	if system {
		return
	}
	fcRefreshOwnedChannel(p)
	if action == "add_ignore" && !wasIgnored && relations.HasIgnore(target.encoded) && channel != nil {
		var member *game.Player
		shared.mu.Lock()
		for _, candidate := range channel.members {
			if candidate.GetLongUsername() == target.encoded {
				member = candidate
			}
		}
		shared.mu.Unlock()
		if member != nil {
			member.Relations().SetFriendsChatLastOwner("")
			fcRemoveMember(owner.key, member.Index)
			fcSendSnapshot(member)
		}
	}
}

func fcRestorePanel(p *game.Player) {
	if value, _ := attrInt(p.GetAttribute(friendsPanelAttr)); value != 1 {
		return
	}
	if s := senderOf(p); s != nil {
		s.SendVarbit(friendsPanelVarbit, 1)
		s.SendSubInterface(socialTabUID, 432, 1)
	}
}

func fcRankLabel(rank int) string {
	return rankOptions[clampInt(rank, -1, 7)+1]
}

func fcSyncSetupText(p *game.Player) {
	s := senderOf(p)
	if s == nil {
		return
	}
	relations := p.Relations()
	name := relations.GetFriendsChatChannelName()
	if name == "" {
		name = "Chat disabled"
	}
	s.SendString(name, (94<<16)|10)
	s.SendString(fcRankLabel(relations.GetFriendsChatEntryRank()), (94<<16)|13)
	s.SendString(fcRankLabel(relations.GetFriendsChatTalkRank()), (94<<16)|16)
	s.SendString(fcRankLabel(relations.GetFriendsChatKickRank()), (94<<16)|19)
}

func fcSetupIsLive(p *game.Player) bool {
	owner := accountNameOf(p.Username)
	if owner == nil {
		return false
	}
	shared.mu.Lock()
	_, pending := fcPendingSetups[owner.key]
	shared.mu.Unlock()
	return p.Relations().GetFriendsChatChannelName() != "" || pending
}

func fcChangeSetup(p *game.Player, change func(*game.PlayerRelations)) {
	owner := accountNameOf(p.Username)
	if owner == nil {
		return
	}
	before := fcProfileFromPlayer(p, owner)
	relations := p.Relations()
	change(relations)
	fcPersist(p)
	fcSyncSetupText(p)
	shared.mu.Lock()
	_, existed := fcPendingSetups[owner.key]
	fcPendingSetups[owner.key] = &fcSetup{
		channelName: relations.GetFriendsChatChannelName(),
		entryRank:   relations.GetFriendsChatEntryRank(),
		talkRank:    relations.GetFriendsChatTalkRank(),
		kickRank:    relations.GetFriendsChatKickRank(),
	}
	if _, hasChannel := fcChannels[owner.key]; !hasChannel {
		fcChannels[owner.key] = &fcChannel{ownerKey: owner.key, profile: before, members: map[int]*game.Player{}}
	}
	shared.mu.Unlock()
	if existed {
		return
	}
	fcSendPacket(p, protocol.EncodeChatMessage(protocol.OutgoingChatMessage{
		Kind: protocol.ChatKindGame, PlayerID: -1, ChatType: 30, HasChatType: true,
		Text: "Changes will take effect on your friends channel in the next 60 seconds.",
	}))
	shared.later(100, func() { fcApplySetup(owner) })
}

func fcApplySetup(owner *accountRef) {
	shared.mu.Lock()
	setup := fcPendingSetups[owner.key]
	channel := fcChannels[owner.key]
	delete(fcPendingSetups, owner.key)
	shared.mu.Unlock()
	if setup == nil || channel == nil {
		return
	}
	channel.profile.channelName = setup.channelName
	channel.profile.entryRank = setup.entryRank
	channel.profile.talkRank = setup.talkRank
	channel.profile.kickRank = setup.kickRank
	if setup.channelName == "" {
		fcCloseChannel(owner.key, channel)
		return
	}
	shared.mu.Lock()
	empty := len(channel.members) == 0 && len(channel.remote) == 0
	if empty {
		delete(fcChannels, owner.key)
		delete(fcBans, owner.key)
	}
	shared.mu.Unlock()
	if !empty {
		fcBroadcastChannel(owner.key)
	}
	if ownerPlayer := fcOnlinePlayer(owner); ownerPlayer != nil {
		crossPublishProfile(ownerPlayer)
	}
}

func fcRequestName(p *game.Player, title string, callback func(string)) {
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: callback})
	if s := senderOf(p); s != nil {
		s.SendEnterInputPrompt(title)
	}
}

func fcHandleWidgetAction(p *game.Player, groupID, childID int, option string, opID int) bool {
	if strings.TrimSpace(option) == "" {
		option = fcOptionFromWidget(groupID, childID, opID)
	}
	normalized := strings.ToLower(strings.TrimSpace(option))
	s := senderOf(p)
	switch {
	case groupID == 429 && normalized == "view ignore list":
		p.SetAttribute(friendsPanelAttr, 1)
		if s != nil {
			s.SendVarbit(friendsPanelVarbit, 1)
			s.SendSubInterface(socialTabUID, 432, 1)
		}
		return true
	case groupID == 432 && normalized == "view friends list":
		p.SetAttribute(friendsPanelAttr, 0)
		if s != nil {
			s.SendVarbit(friendsPanelVarbit, 0)
			s.SendSubInterface(socialTabUID, 429, 1)
		}
		return true
	case groupID == 7:
		switch normalized {
		case "setup":
			if s != nil {
				s.SendSubInterface(mainModalUID, 94, 0)
			}
			fcSyncSetupText(p)
			return true
		case "join":
			fcRequestName(p, "Enter the name of the chat-channel owner:", func(name string) {
				fcRequestJoin(p, name)
			})
			return true
		case "leave":
			fcLeave(p, true)
			return true
		}
		return false
	case groupID != 94:
		return false
	}
	switch normalized {
	case "set prefix":
		fcRequestName(p, "Enter a name for your chat-channel:", func(rawName string) {
			name := strings.Join(strings.Fields(rawName), " ")
			if len(name) < 1 || len(name) > 12 || !channelNamePattern.MatchString(name) {
				fcNotification(p, "Invalid chat-channel name entered!")
				return
			}
			if fcSetupIsLive(p) {
				fcChangeSetup(p, func(relations *game.PlayerRelations) {
					relations.SetFriendsChatChannelName(name)
				})
				return
			}
			p.Relations().SetFriendsChatChannelName(name)
			fcPersist(p)
			fcSyncSetupText(p)
			fcNotification(p, "Your chat-channel has now been enabled!")
			fcNotification(p, "Join your channel by clicking 'Join Chat' and typing: "+shared.displayNameOf(p))
		})
		return true
	case "disable":
		if fcSetupIsLive(p) {
			fcChangeSetup(p, func(relations *game.PlayerRelations) {
				relations.SetFriendsChatChannelName("")
			})
		}
		return true
	case "back", "close":
		if s != nil {
			s.CloseInterface(94)
		}
		return true
	}
	rank := -2
	for index, candidate := range rankOptions {
		if strings.EqualFold(candidate, strings.TrimSpace(option)) {
			rank = index - 1
		}
	}
	if rank == -2 {
		return false
	}
	var setRanks func(*game.PlayerRelations)
	switch childID {
	case 13:
		setRanks = func(relations *game.PlayerRelations) {
			relations.SetFriendsChatRanks(rank, relations.GetFriendsChatTalkRank(), relations.GetFriendsChatKickRank())
		}
	case 16:
		setRanks = func(relations *game.PlayerRelations) {
			relations.SetFriendsChatRanks(relations.GetFriendsChatEntryRank(), rank, relations.GetFriendsChatKickRank())
		}
	case 19:
		setRanks = func(relations *game.PlayerRelations) {
			relations.SetFriendsChatRanks(relations.GetFriendsChatEntryRank(), relations.GetFriendsChatTalkRank(), rank)
		}
	default:
		return false
	}
	if fcSetupIsLive(p) {
		fcChangeSetup(p, setRanks)
	} else {
		setRanks(p.Relations())
		fcPersist(p)
		fcSyncSetupText(p)
	}
	return true
}

func fcOptionFromWidget(groupID, childID, opID int) string {
	switch {
	case groupID == 429 && childID == 1 && opID == 1:
		return "View Ignore List"
	case groupID == 432 && childID == 1 && opID == 1:
		return "View Friends List"
	case groupID == 7 && childID == 20 && opID == 1:
		return "Setup"
	case groupID != 94:
		return ""
	case childID == 10 && opID >= 1 && opID <= 2:
		return []string{"Set prefix", "Disable"}[opID-1]
	case (childID == 13 || childID == 16) && opID >= 1 && opID <= len(rankOptions):
		return rankOptions[opID-1]
	case childID == 19 && opID >= 4 && opID <= len(rankOptions):
		return rankOptions[opID-1]
	}
	return ""
}

func fcOnLogin(p *game.Player) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(friendsPanelVarbit, 0)
	}
	shared.mu.Lock()
	delete(fcOffline, p.Index)
	shared.mu.Unlock()
	if filters, ok := p.GetAttribute(chatFiltersAttr).([]any); ok && len(filters) == 3 {
		publicMode, _ := attrInt(filters[0])
		privateMode, _ := attrInt(filters[1])
		tradeMode, _ := attrInt(filters[2])
		p.Relations().SetChatModes(publicMode, privateMode, tradeMode)
	}
	p.Relations().OnLogin()
	fcRefreshOwnedChannel(p)
	fcSendSnapshot(p)
	fcRefreshFriendWatchers(p.GetLongUsername(), p)
	crossStartPolling()
	crossPublishPresence(p)
	crossPublishProfile(p)
	if lastOwner := p.Relations().GetFriendsChatLastOwner(); lastOwner != "" {
		fcJoin(p, lastOwner, true, true)
	}
}

func fcOnLogout(p *game.Player) {
	shared.mu.Lock()
	if fcOffline[p.Index] {
		shared.mu.Unlock()
		return
	}
	fcOffline[p.Index] = true
	delete(fcPendingJoins, p.Index)
	ownerKey := fcMembership[p.Index]
	shared.mu.Unlock()
	if ownerKey != "" {
		fcRemoveMember(ownerKey, p.Index)
	}
	fcRefreshOwnedChannel(p)
	fcRefreshFriendWatchers(p.GetLongUsername(), p)
	crossDeletePresence(p)
}

func fcOnDisplayNameChanged(p *game.Player) {
	shared.mu.Lock()
	offline := fcOffline[p.Index]
	ownerKey := fcMembership[p.Index]
	shared.mu.Unlock()
	if offline {
		return
	}
	fcSendSnapshot(p)
	renamed := p.GetLongUsername()
	for _, other := range shared.players() {
		if other == p {
			continue
		}
		shared.mu.Lock()
		otherOffline := fcOffline[other.Index]
		shared.mu.Unlock()
		if !otherOffline && (other.Relations().HasFriend(renamed) || other.Relations().HasIgnore(renamed)) {
			fcSendSnapshot(other)
		}
	}
	if ownerKey != "" {
		fcBroadcastChannel(ownerKey)
	}
	if owned := accountNameOf(p.Username); owned != nil && owned.key != ownerKey {
		fcBroadcastChannel(owned.key)
	}
}
