package duelarena

import (
	"math"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Rank and Reward Points (Rank.DuelArena.js), and the
// Official 1v1 Duels group snapshots (Group.DuelArena.js).

const blightedSurgeSackID = 26705

func (s *state) rankOf(player *game.Player) int {
	if value, ok := attrInt(player.GetAttribute(rankAttr)); ok {
		return value
	}
	return rankedData.startRank
}

func (s *state) setRank(player *game.Player, value int) int {
	next := value
	if next < 0 {
		next = 0
	}
	if next > rankedData.maxRank {
		next = rankedData.maxRank
	}
	player.SetAttribute(rankAttr, next)
	s.varbit(player, "pvpa_rank_points", next)
	return next
}

func (s *state) addRank(player *game.Player, amount int) int {
	return s.setRank(player, s.rankOf(player)+amount)
}

func (s *state) pointsOf(player *game.Player) int {
	return attrNumber(player, rewardPointsAttr)
}

func (s *state) addPoints(player *game.Player, amount int) int {
	next := s.pointsOf(player) + amount
	if next > rankedData.pointsCap {
		next = rankedData.pointsCap
	}
	player.SetAttribute(rewardPointsAttr, next)
	s.varbit(player, "pvpa_points_currency", next)
	return next
}

func expectedScore(a, b int) float64 {
	return 1 / (1 + math.Pow(10, float64(b-a)/400))
}

func stakeAgainst(own, other int) int {
	return int(math.Round(float64(rankedData.k) * expectedScore(own, other)))
}

func gainAgainst(own, other int) int {
	return int(math.Round(float64(rankedData.k) * (1 - expectedScore(own, other))))
}

func (s *state) winPoints(player *game.Player) int {
	streak := attrNumber(player, winStreakAttr)
	player.SetAttribute(winStreakAttr, streak+1)
	bonus := streak
	if bonus > rankedData.streakBonusCap {
		bonus = rankedData.streakBonusCap
	}
	return rankedData.winPoints + bonus
}

func (s *state) endStreak(player *game.Player) {
	player.SetAttribute(winStreakAttr, 0)
}

func tierOf(value int) rankTier {
	index := 0
	for i, tier := range rankTiers {
		if value >= tier.from {
			index = i
		}
	}
	return rankTiers[index]
}

var numerals = []string{"I", "II", "III", "IV"}

func rankTitle(value int) string {
	tier := tierOf(value)
	if value >= numeralTiersBelow {
		return tier.title
	}
	step := (value - tier.from) / 250
	if step > 3 {
		step = 3
	}
	if step < 0 {
		step = 0
	}
	return tier.title + " " + numerals[step]
}

func weeklyBuild(nowMs int64) int {
	from, err := time.Parse(time.RFC3339, rotationFrom)
	if err != nil {
		return rotationBuilds[0]
	}
	weeks := int(math.Floor(float64(nowMs-from.UnixMilli()) /
		float64(7*24*60*60*1000)))
	index := ((weeks % len(rotationBuilds)) + len(rotationBuilds)) % len(rotationBuilds)
	return rotationBuilds[index]
}

func (s *state) rankLogin(player *game.Player) {
	s.varbit(player, "pvpa_rank_points", s.rankOf(player))
	s.varbit(player, "pvpa_points_currency", s.pointsOf(player))
}

func (s *state) showRank(player *game.Player) bool {
	value := s.rankOf(player)
	icon := s.tables.objID(tierOf(value).icon)
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewItemStatementDialogue(0, icon, message("rankLine",
		map[string]string{"rank": itoa(value), "title": rankTitle(value)})))
	player.GetDialogueManager().StartDialogues(builder)
	return true
}

func (s *state) rewardShopDelivery(payload any) {
	event, ok := payload.(*game.ShopDeliveryEvent)
	if !ok {
		return
	}
	if event.Currency == "PVP ARENA POINTS" && event.ItemID == blightedSurgeSackID {
		event.Amount = 50
	}
}

// --- the group (Group.DuelArena.js) ---

const (
	clanListened    = -1
	clanPvpArena    = 2
	clanNoSlot      = 0xffff
	clanOwnerRank   = 126
	clanViewerRank  = -1
	clanInvitedRank = 112
)

var runeDayEpochMs = time.Date(2002, 2, 27, 0, 0, 0, 0, time.UTC).UnixMilli()

func runeDay(ms int64) int {
	return int(math.Floor(float64(ms-runeDayEpochMs) / float64(24*60*60*1000)))
}

func (s *state) tierRank(player *game.Player) int {
	tier := s.rankOf(player) / 1000
	if tier > 6 {
		tier = 6
	}
	if tier < 0 {
		tier = 0
	}
	return 100 + tier
}

func (s *state) channelRank(player *game.Player) int {
	state, ok := s.members[player]
	if !ok {
		return clanViewerRank
	}
	if state == "invited" {
		return clanInvitedRank
	}
	return s.tierRank(player)
}

func (s *state) settingsSnapshot() *protocol.ClanSettingsSnapshot {
	joined := runeDay(s.nowMs())
	created, _ := time.Parse(time.RFC3339, groupData.created)
	members := []protocol.ClanSettingsMember{{
		Name: groupData.owner, Rank: clanOwnerRank, JoinRuneDay: joined,
	}}
	for player, state := range s.members {
		rank := 0
		if state == "invited" {
			rank = clanInvitedRank
		}
		members = append(members, protocol.ClanSettingsMember{
			Name: player.GetDisplayName(), Rank: rank, JoinRuneDay: joined,
		})
	}
	return &protocol.ClanSettingsSnapshot{
		UpdateNum:            s.groupSeq,
		CreationTime:         runeDay(created.UnixMilli()),
		Name:                 groupData.name,
		AllowGuests:          true,
		OwnerSlot:            0,
		ReplacementOwnerSlot: clanNoSlot,
		Members:              members,
		Settings: []protocol.ClanSetting{
			{ID: groupData.typeSetting, Value: rankedBattle},
		},
	}
}

func (s *state) channelSnapshot() *protocol.ClanChannelSnapshot {
	users := []protocol.ClanChannelUser{}
	for player := range s.viewers {
		users = append(users, protocol.ClanChannelUser{
			Name: player.GetDisplayName(), Rank: s.channelRank(player),
			World: rankedData.world,
		})
	}
	for player := range s.members {
		users = append(users, protocol.ClanChannelUser{
			Name: player.GetDisplayName(), Rank: s.channelRank(player),
			World: rankedData.world,
		})
	}
	return &protocol.ClanChannelSnapshot{
		Key: groupData.key, UpdateNum: s.groupSeq, Name: groupData.name,
		Users: users,
	}
}

func (s *state) groupBroadcast() {
	s.groupSeq++
	settings := s.settingsSnapshot()
	channel := s.channelSnapshot()
	for player := range s.viewers {
		if snd := senderOf(player); snd != nil {
			snd.SendPacket(protocol.EncodeClanSettingsFull(clanListened, settings))
			snd.SendPacket(protocol.EncodeClanChannelFull(clanListened, channel))
		}
	}
	for player := range s.members {
		if snd := senderOf(player); snd != nil {
			snd.SendPacket(protocol.EncodeClanSettingsFull(clanPvpArena, settings))
			snd.SendPacket(protocol.EncodeClanChannelFull(clanPvpArena, channel))
		}
	}
}

func (s *state) groupDropSlot(player *game.Player, clanType int) {
	if snd := senderOf(player); snd != nil {
		snd.SendPacket(protocol.EncodeClanSettingsFull(clanType, nil))
		snd.SendPacket(protocol.EncodeClanChannelFull(clanType, nil))
	}
}

func (s *state) groupLoading(player *game.Player, text string, then func()) {
	snd := senderOf(player)
	if snd != nil {
		snd.SendSubInterface(s.component("chatbox:chatmodal"),
			s.interfaceID("loading_icon_modal"), 0)
		snd.SendSubInterface(s.component("loading_icon_modal:main"),
			s.interfaceID("loading_icon"), 1)
		s.interfaceScript(player, 4217, []protocol.ScriptArg{
			protocol.ScriptArgInt(s.component("loading_icon_modal:main")),
			protocol.ScriptArgInt(s.component("loading_icon_modal:text")),
			protocol.ScriptArgInt(3787), protocol.ScriptArgInt(10),
			protocol.ScriptArgInt(1000), protocol.ScriptArgInt(3000),
			protocol.ScriptArgInt(512), protocol.ScriptArgInt(1024),
			protocol.ScriptArgInt(0), protocol.ScriptArgInt(3),
			protocol.ScriptArgString(text),
		}, nil, nil)
	}
	s.later(1, func() {
		if !player.IsRegistered() {
			return
		}
		if snd != nil {
			snd.CloseSubInterface(s.component("chatbox:chatmodal"))
		}
		then()
	})
}

func (s *state) groupView(player *game.Player) {
	if s.viewers[player] || s.members[player] != "" {
		return
	}
	s.groupLoading(player, groupData.seeking, func() {
		s.emitEvent("clans:release-guest", map[string]any{"player": player})
		s.varbit(player, "clan_guest_affinitystatus", 2)
		s.viewers[player] = true
		s.groupBroadcast()
		s.varbit(player, "clan_guest_affinitystatus", 3)
		s.varbit(player, "clan_guest_affinity_joined", 3)
		if snd := senderOf(player); snd != nil {
			snd.SendClientScript(915, game.ClientScriptInt(7))
		}
	})
}

func (s *state) groupJoin(player *game.Player, then func()) {
	s.groupLoading(player, groupData.requesting, func() {
		if s.viewers[player] {
			delete(s.viewers, player)
			s.groupDropSlot(player, clanListened)
			s.varbit(player, "clan_guest_affinitystatus", 1)
			s.varbit(player, "clan_guest_affinity_joined", 0)
		}
		s.members[player] = "signed"
		then()
		s.groupBroadcast()
	})
}

func (s *state) groupInvited(player *game.Player) {
	if s.members[player] == "" {
		return
	}
	s.members[player] = "invited"
	s.groupBroadcast()
}

func (s *state) groupLeave(player *game.Player) {
	if s.members[player] == "" {
		return
	}
	delete(s.members, player)
	s.groupDropSlot(player, clanPvpArena)
	s.groupBroadcast()
}

func (s *state) groupForget(player *game.Player) {
	was := s.viewers[player] || s.members[player] != ""
	delete(s.viewers, player)
	delete(s.members, player)
	if was {
		s.groupBroadcast()
	}
}
