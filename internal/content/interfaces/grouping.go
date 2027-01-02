package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Grouping (Grouping.plugin.js + grouping/): groups of up
// to five, persisted whole to data/saves/groups.json
// (OSRS_GROUPS_FILE), with activity and group chat-channels
// as FriendsList system channels.

const (
	groupMemberCap    = 5
	groupAttr         = "grouping:group"
	groupRoleAttr     = "grouping:role"
	groupInviteExpiry = 2 * 60 * 1000
	// groupRemovalPeriod is how long a kicked/leaving
	// member stays listed before the sweep removes them
	// (core table; Phase 221).
	groupRemovalPeriod = 7 * 24 * 60 * 60 * 1000
)

// groupNow is the grouping clock (ms); tests pin it.
var groupNow = func() int64 { return time.Now().UnixMilli() }

type playerGroup struct {
	id      int
	profile string
	name    string
	leader  int64
	// stepDown is the successor account the leader has
	// named (grouping:promote), 0 when none stands.
	stepDown int64
	members  map[int64]bool
	joined   map[int64]int64
	invites  map[int64]int64
	// kicked marks members the leader has removed through
	// grouping:kick; they stay listed until the leader
	// unkicks them or the removal period lapses
	// (kickedAt, Phase 221).
	kicked   map[int64]bool
	kickedAt map[int64]int64
	// leaving marks members who asked to leave a formed
	// group (grouping:leave); grouping:stay clears it,
	// otherwise the sweep removes them once the leaving
	// period lapses (leavingAt, Phase 221).
	leaving   map[int64]bool
	leavingAt map[int64]int64
}

var (
	groupsLoaded    bool
	groupsByID      = map[int]*playerGroup{}
	groupsNextID    = 1
	groupMembersOf  = map[string]*playerGroup{}
	groupPresent    = map[string]bool{}
	groupSpellings  = map[int64]string{}
	groupActivities = map[string]int{}
	groupInviteAt   = map[*game.Player]int64{}
	groupAwaited    = map[string]int{}
	groupToken      = 1
	activityKeys    = map[string]bool{}
)

// resetGroupStoreForTest clears the in-memory store so a
// test can point OSRS_GROUPS_FILE at a temp file.
func resetGroupStoreForTest() {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	groupsLoaded = false
	groupsByID = map[int]*playerGroup{}
	groupsNextID = 1
	groupMembersOf = map[string]*playerGroup{}
	groupPresent = map[string]bool{}
	groupSpellings = map[int64]string{}
	groupActivities = map[string]int{}
	groupInviteAt = map[*game.Player]int64{}
	groupAwaited = map[string]int{}
}

func groupSlot(profile string, account int64) string {
	return profile + "|" + strconv.FormatInt(account, 10)
}

func groupsFile() string {
	if file := os.Getenv("OSRS_GROUPS_FILE"); file != "" {
		return file
	}
	return filepath.Join("data", "saves", "groups.json")
}

type savedGroupMember struct {
	Account   string `json:"account"`
	Name      string `json:"name"`
	Joined    int64  `json:"joined"`
	Kicked    bool   `json:"kicked,omitempty"`
	KickedAt  int64  `json:"kickedAt,omitempty"`
	Leaving   bool   `json:"leaving,omitempty"`
	LeavingAt int64  `json:"leavingAt,omitempty"`
}

type savedGroup struct {
	ID       int                `json:"id"`
	Profile  string             `json:"profile"`
	Name     string             `json:"name,omitempty"`
	Leader   string             `json:"leader"`
	StepDown string             `json:"stepDown,omitempty"`
	Members  []savedGroupMember `json:"members"`
}

// groupsLoadLocked reads the store once; a corrupt file
// keeps failing so save cannot replace it (Store.load).
func groupsLoadLocked() error {
	if groupsLoaded {
		return nil
	}
	raw, err := os.ReadFile(groupsFile())
	if err != nil {
		if os.IsNotExist(err) {
			groupsLoaded = true
			return nil
		}
		return err
	}
	var saved struct {
		NextID int          `json:"nextId"`
		Groups []savedGroup `json:"groups"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return err
	}
	loaded := map[int]*playerGroup{}
	for _, record := range saved.Groups {
		leader, _ := strconv.ParseInt(record.Leader, 10, 64)
		stepDown, _ := strconv.ParseInt(record.StepDown, 10, 64)
		group := &playerGroup{
			id: record.ID, profile: record.Profile, name: record.Name,
			leader: leader, stepDown: stepDown,
			members: map[int64]bool{}, joined: map[int64]int64{},
			invites: map[int64]int64{}, kicked: map[int64]bool{},
			kickedAt: map[int64]int64{}, leaving: map[int64]bool{},
			leavingAt: map[int64]int64{},
		}
		for _, member := range record.Members {
			account, _ := strconv.ParseInt(member.Account, 10, 64)
			group.members[account] = true
			group.joined[account] = member.Joined
			if member.Kicked {
				group.kicked[account] = true
				group.kickedAt[account] = member.KickedAt
			}
			if member.Leaving {
				group.leaving[account] = true
				group.leavingAt[account] = member.LeavingAt
			}
			if member.Name != "" {
				groupSpellings[account] = member.Name
			}
		}
		loaded[group.id] = group
	}
	groupsByID = loaded
	groupsNextID = max(1, saved.NextID)
	groupMembersOf = map[string]*playerGroup{}
	for _, group := range groupsByID {
		for account := range group.members {
			groupMembersOf[groupSlot(group.profile, account)] = group
		}
	}
	groupsLoaded = true
	return nil
}

func groupsSaveLocked() {
	if err := groupsLoadLocked(); err != nil {
		return
	}
	saved := struct {
		NextID int          `json:"nextId"`
		Groups []savedGroup `json:"groups"`
	}{NextID: groupsNextID, Groups: []savedGroup{}}
	ids := make([]int, 0, len(groupsByID))
	for id := range groupsByID {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		group := groupsByID[id]
		record := savedGroup{
			ID: group.id, Profile: group.profile, Name: group.name,
			Leader: strconv.FormatInt(group.leader, 10),
		}
		if group.stepDown != 0 {
			record.StepDown = strconv.FormatInt(group.stepDown, 10)
		}
		for _, account := range groupOrdered(group) {
			member := savedGroupMember{
				Account:   strconv.FormatInt(account, 10),
				Name:      groupSpellings[account],
				Joined:    group.joined[account],
				Kicked:    group.kicked[account],
				KickedAt:  group.kickedAt[account],
				Leaving:   group.leaving[account],
				LeavingAt: group.leavingAt[account],
			}
			record.Members = append(record.Members, member)
		}
		saved.Groups = append(saved.Groups, record)
	}
	raw, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return
	}
	target := groupsFile()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return
	}
	temporary := target + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(temporary, target)
}

type groupIdentity struct {
	profile string
	account int64
	key     string
}

func groupIdentify(p *game.Player) *groupIdentity {
	if p == nil {
		return nil
	}
	name := accountNameOf(p.Username)
	if name == nil {
		return nil
	}
	return &groupIdentity{profile: shared.profile(p), account: name.encoded, key: name.key}
}

func groupKeyOf(account int64) string {
	if name := accountNameOf(game.LongToString(account)); name != nil {
		return name.key
	}
	return ""
}

func groupNameOf(account int64) string {
	key := groupKeyOf(account)
	if name := shownName(key, ""); name != "" {
		return name
	}
	shared.mu.Lock()
	spelling := groupSpellings[account]
	shared.mu.Unlock()
	if spelling == "" {
		spelling = game.FormatName(strings.ReplaceAll(key, " ", "_"))
	}
	return shownName(spelling, spelling)
}

func groupOf(profile string, account int64) *playerGroup {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := groupsLoadLocked(); err != nil {
		return nil
	}
	return groupMembersOf[groupSlot(profile, account)]
}

func groupByID(id int) *playerGroup {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := groupsLoadLocked(); err != nil {
		return nil
	}
	return groupsByID[id]
}

func groupByTenure(group *playerGroup) []int64 {
	members := []int64{}
	for account := range group.members {
		if account != group.leader {
			members = append(members, account)
		}
	}
	sort.Slice(members, func(i, j int) bool {
		return group.joined[members[i]] < group.joined[members[j]]
	})
	return members
}

func groupOrdered(group *playerGroup) []int64 {
	return append([]int64{group.leader}, groupByTenure(group)...)
}

func groupRoleOf(group *playerGroup, account int64) string {
	if group == nil || !group.members[account] {
		return ""
	}
	if group.leader == account {
		return "leader"
	}
	return "member"
}

func groupIsPresent(profile string, account int64) bool {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return groupPresent[groupSlot(profile, account)]
}

func groupOnlinePlayer(profile string, account int64) *game.Player {
	if !groupIsPresent(profile, account) {
		return nil
	}
	for _, player := range shared.players() {
		if player.IsPlayerBot() {
			continue
		}
		if me := groupIdentify(player); me != nil && me.profile == profile && me.account == account {
			return player
		}
	}
	return nil
}

// groupSnapshot is Members.snapshot.
func groupSnapshot(group *playerGroup) any {
	if group == nil {
		return nil
	}
	now := time.Now().UnixMilli()
	members := []map[string]any{}
	for _, account := range groupOrdered(group) {
		members = append(members, map[string]any{
			"account": groupKeyOf(account), "name": groupNameOf(account),
			"role":    groupRoleOf(group, account),
			"online":  groupIsPresent(group.profile, account),
			"joined":  group.joined[account],
			"kicked":  group.kicked[account],
			"leaving": group.leaving[account],
		})
	}
	invites := []map[string]any{}
	for account, expires := range group.invites {
		if expires > now {
			invites = append(invites, map[string]any{
				"account": groupKeyOf(account), "name": groupNameOf(account), "expires": expires,
			})
		}
	}
	snapshot := map[string]any{
		"id": group.id, "profile": group.profile, "cap": groupMemberCap,
		"name": group.name, "leader": groupKeyOf(group.leader),
		"members": members, "invites": invites, "stepDown": nil,
	}
	if group.stepDown != 0 && group.members[group.stepDown] {
		snapshot["stepDown"] = map[string]any{
			"successor": groupKeyOf(group.stepDown),
		}
	}
	return snapshot
}

func groupTell(p *game.Player, text string) bool {
	if p != nil {
		p.SendMessage(text)
	}
	return false
}

func groupTellGroup(group *playerGroup, text string, except int64) {
	for account := range group.members {
		if account != except {
			groupTell(groupOnlinePlayer(group.profile, account), text)
		}
	}
}

func groupMirror(p *game.Player, group *playerGroup, account int64) {
	if p == nil {
		return
	}
	id := 0
	if group != nil && group.members[account] {
		id = group.id
	}
	p.SetAttribute(groupAttr, id)
	p.SetAttribute(groupRoleAttr, groupRoleOf(group, account))
}

// groupChanged mirrors members and emits grouping:changed,
// then keeps the panel and channels in step (the two
// grouping:changed listeners).
func groupChanged(changeType string, group *playerGroup, actor, target *int64, others []int64) {
	accounts := map[int64]bool{}
	for account := range group.members {
		accounts[account] = true
	}
	for account := range group.invites {
		accounts[account] = true
	}
	for _, account := range others {
		accounts[account] = true
	}
	if actor != nil {
		accounts[*actor] = true
	}
	if target != nil {
		accounts[*target] = true
	}
	players := []*game.Player{}
	for account := range accounts {
		player := groupOnlinePlayer(group.profile, account)
		if player == nil {
			continue
		}
		groupMirror(player, groupOf(group.profile, account), account)
		players = append(players, player)
	}
	event := map[string]any{
		"type": changeType, "profile": group.profile, "groupId": group.id,
		"group": groupSnapshot(group), "players": players,
		"actor": nil, "target": nil,
	}
	if actor != nil {
		event["actor"] = groupKeyOf(*actor)
	}
	if target != nil {
		event["target"] = groupKeyOf(*target)
	}
	shared.emit("grouping:changed", event)
	groupPanelRefresh(players)
	groupChannelChanged(changeType, group, event)
}

func groupCreateStore(profile string, leader, now int64) *playerGroup {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := groupsLoadLocked(); err != nil {
		return nil
	}
	group := &playerGroup{
		id: groupsNextID, profile: profile, leader: leader,
		members: map[int64]bool{leader: true},
		joined:  map[int64]int64{leader: now}, invites: map[int64]int64{},
		kicked: map[int64]bool{}, kickedAt: map[int64]int64{},
		leaving: map[int64]bool{}, leavingAt: map[int64]int64{},
	}
	groupsNextID++
	groupsByID[group.id] = group
	groupMembersOf[groupSlot(profile, leader)] = group
	groupsSaveLocked()
	return group
}

func groupInvitationStands(group *playerGroup, account, now int64) bool {
	expires, ok := group.invites[account]
	if !ok {
		return false
	}
	if expires > now {
		return true
	}
	delete(group.invites, account)
	return false
}

func groupInvitationsFor(profile string, account, now int64) []*playerGroup {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := groupsLoadLocked(); err != nil {
		return nil
	}
	invitations := []*playerGroup{}
	for _, group := range groupsByID {
		if group.profile == profile && groupInvitationStands(group, account, now) {
			invitations = append(invitations, group)
		}
	}
	sort.Slice(invitations, func(i, j int) bool {
		return invitations[i].invites[account] < invitations[j].invites[account]
	})
	return invitations
}

func groupWithdrawInvitations(profile string, account int64) []*playerGroup {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := groupsLoadLocked(); err != nil {
		return nil
	}
	touched := []*playerGroup{}
	for _, group := range groupsByID {
		if group.profile == profile {
			if _, ok := group.invites[account]; ok {
				delete(group.invites, account)
				touched = append(touched, group)
			}
		}
	}
	return touched
}

const (
	groupMsgNotIn      = "You aren't in a group."
	groupMsgAlready    = "You are already in a group."
	groupMsgLeaveFirst = "You must leave your group before joining another."
	groupMsgLeaderOnly = "Only the group leader can do that."
	groupMsgCannotInv  = "That player can't be invited right now."
)

func groupCreate(p *game.Player) bool {
	me := groupIdentify(p)
	if me == nil {
		return false
	}
	if groupOf(me.profile, me.account) != nil {
		return groupTell(p, groupMsgAlready)
	}
	group := groupCreateStore(me.profile, me.account, time.Now().UnixMilli())
	if group == nil {
		return false
	}
	groupTell(p, "You have formed a group. Invite players from the Find tab of ::group, or with ::group invite <name>.")
	groupChanged("created", group, &me.account, nil, nil)
	return true
}

func groupFree(group *playerGroup) bool { return group == nil || len(group.members) == 1 }

// groupCanJoin asks grouping:can-join (the GroupIronman
// restrictions answer it); unanswered allows. A refusal
// carries its reason for the asker to surface.
func groupCanJoin(stage string, player, inviter *game.Player, group *playerGroup) (bool, string) {
	request := map[string]any{
		"player": player, "inviter": inviter, "stage": stage,
		"group": groupSnapshot(group), "allowed": true, "reason": "",
	}
	shared.emit("grouping:can-join", request)
	if allowed, _ := request["allowed"].(bool); !allowed {
		reason, _ := request["reason"].(string)
		return false, reason
	}
	return true, ""
}

func groupInvite(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	if me == nil || !hasAccount {
		return groupTell(p, groupMsgCannotInv)
	}
	now := time.Now().UnixMilli()
	group := groupOf(me.profile, me.account)
	if group != nil && group.leader != me.account {
		return groupTell(p, groupMsgLeaderOnly)
	}
	if account == me.account {
		return groupTell(p, "You can't invite yourself.")
	}
	if p.Relations().HasIgnore(account) {
		return groupTell(p, "You can't invite a player on your ignore list.")
	}
	shared.mu.Lock()
	lastInvite := groupInviteAt[p]
	if now-lastInvite < 2000 && lastInvite != 0 {
		seconds := max(1, int((2000-(now-lastInvite)+999)/1000))
		shared.mu.Unlock()
		noun := "seconds"
		if seconds == 1 {
			noun = "second"
		}
		return groupTell(p, fmt.Sprintf("You must wait another %d %s before sending more invitations.", seconds, noun))
	}
	groupInviteAt[p] = now
	shared.mu.Unlock()
	target := groupOnlinePlayer(me.profile, account)
	if target == nil || !target.Relations().IsVisibleTo(p) || target.Relations().HasIgnore(me.account) {
		return groupTell(p, groupMsgCannotInv)
	}
	name := groupNameOf(account)
	if group != nil && group.members[account] {
		return groupTell(p, name+" is already in your group.")
	}
	theirs := groupOf(me.profile, account)
	if theirs != nil && groupFree(group) && groupInvitationStands(theirs, me.account, now) {
		return groupJoin(p, me, theirs, now)
	}
	if !groupFree(theirs) {
		return groupTell(p, name+" is already in a group.")
	}
	if group != nil && len(group.members) >= groupMemberCap {
		return groupTell(p, "Your group is full.")
	}
	if allowed, reason := groupCanJoin("invite", target, p, group); !allowed {
		if reason == "" {
			reason = groupMsgCannotInv
		}
		return groupTell(p, reason)
	}
	if group != nil && groupInvitationStands(group, account, now) {
		group.invites[account] = now + groupInviteExpiry
		return groupTell(p, "You have already invited "+name+".")
	}
	if group == nil {
		group = groupCreateStore(me.profile, me.account, now)
		if group == nil {
			return false
		}
		groupChanged("created", group, &me.account, nil, nil)
	}
	group.invites[account] = now + groupInviteExpiry
	groupTell(p, "You invite "+name+" to join your group.")
	groupTell(target, groupNameOf(me.account)+" has invited you to join their group. Type ::group to answer.")
	groupChanged("invited", group, &me.account, &account, nil)
	return true
}

func groupJoin(p *game.Player, me *groupIdentity, group *playerGroup, now int64) bool {
	current := groupOf(me.profile, me.account)
	if current == group {
		delete(group.invites, me.account)
		return groupTell(p, groupMsgAlready)
	}
	if !groupFree(current) {
		return groupTell(p, groupMsgLeaveFirst)
	}
	leader := groupOnlinePlayer(group.profile, group.leader)
	if p.Relations().HasIgnore(group.leader) ||
		(leader != nil && leader.Relations().HasIgnore(me.account)) {
		delete(group.invites, me.account)
		groupChanged("invite-withdrawn", group, &me.account, &me.account, nil)
		return groupTell(p, "That invitation is no longer valid.")
	}
	if len(group.members) >= groupMemberCap {
		delete(group.invites, me.account)
		groupChanged("invite-withdrawn", group, &me.account, &me.account, nil)
		return groupTell(p, "That group is full.")
	}
	if allowed, reason := groupCanJoin("join", p, leader, group); !allowed {
		if reason == "" {
			reason = "You can't join that group right now."
		}
		return groupTell(p, reason)
	}
	if current != nil {
		groupDissolve(current, me.account)
	}
	withdrawn := []*playerGroup{}
	for _, other := range groupWithdrawInvitations(me.profile, me.account) {
		if other != group {
			withdrawn = append(withdrawn, other)
		}
	}
	shared.mu.Lock()
	group.members[me.account] = true
	group.joined[me.account] = now
	delete(group.invites, me.account)
	groupMembersOf[groupSlot(group.profile, me.account)] = group
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTell(p, "You have joined "+groupNameOf(group.leader)+"'s group.")
	groupTellGroup(group, groupNameOf(me.account)+" has joined the group.", me.account)
	for _, other := range withdrawn {
		groupChanged("invite-withdrawn", other, &me.account, &me.account, nil)
	}
	groupChanged("joined", group, &me.account, &me.account, nil)
	return true
}

func groupAccept(p *game.Player, group *playerGroup) bool {
	me := groupIdentify(p)
	if me == nil {
		return false
	}
	now := time.Now().UnixMilli()
	if group == nil || group.profile != me.profile || !groupInvitationStands(group, me.account, now) {
		return groupTell(p, "You don't have an invitation from that group.")
	}
	return groupJoin(p, me, group, now)
}

func groupDecline(p *game.Player, group *playerGroup) bool {
	me := groupIdentify(p)
	if me == nil || group == nil || group.profile != me.profile {
		return groupTell(p, "You don't have an invitation from that group.")
	}
	if _, ok := group.invites[me.account]; !ok {
		return groupTell(p, "You don't have an invitation from that group.")
	}
	delete(group.invites, me.account)
	groupTell(p, "You decline "+groupNameOf(group.leader)+"'s invitation.")
	groupTell(groupOnlinePlayer(group.profile, group.leader),
		groupNameOf(me.account)+" has declined your invitation.")
	groupChanged("declined", group, &me.account, &me.account, nil)
	return true
}

func groupLedGroup(p *game.Player, me *groupIdentity) *playerGroup {
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		groupTell(p, groupMsgNotIn)
		return nil
	}
	if group.leader != me.account {
		groupTell(p, groupMsgLeaderOnly)
		return nil
	}
	return group
}

func groupWithdraw(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if !hasAccount {
		return groupTell(p, "You haven't invited that player.")
	}
	if _, ok := group.invites[account]; !ok {
		return groupTell(p, "You haven't invited that player.")
	}
	delete(group.invites, account)
	groupTell(p, "You withdraw your invitation to "+groupNameOf(account)+".")
	groupChanged("invite-withdrawn", group, &me.account, &account, nil)
	return true
}

func groupPromote(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if hasAccount && account == me.account {
		return groupTell(p, "You are already the group leader.")
	}
	if !hasAccount || !group.members[account] {
		return groupTell(p, "That player isn't in your group.")
	}
	name := groupNameOf(account)
	if groupOnlinePlayer(group.profile, account) == nil {
		return groupTell(p, name+" must be online to lead the group.")
	}
	shared.mu.Lock()
	group.leader = account
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTellGroup(group, name+" is now the group leader.", -1)
	groupChanged("promoted", group, &me.account, &account, nil)
	return true
}

func groupRemoveMemberStore(group *playerGroup, account int64) {
	shared.mu.Lock()
	delete(group.members, account)
	delete(group.joined, account)
	delete(group.kicked, account)
	delete(group.kickedAt, account)
	delete(group.leaving, account)
	delete(group.leavingAt, account)
	if group.stepDown == account {
		group.stepDown = 0
	}
	delete(groupMembersOf, groupSlot(group.profile, account))
	groupsSaveLocked()
	shared.mu.Unlock()
}

func groupKick(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if hasAccount && account == me.account {
		return groupTell(p, "You can't remove yourself. Leave the group instead.")
	}
	if !hasAccount || !group.members[account] {
		return groupTell(p, "That player isn't in your group.")
	}
	groupRemoveMemberStore(group, account)
	groupTell(groupOnlinePlayer(group.profile, account), "You have been removed from the group.")
	groupTellGroup(group, groupNameOf(account)+" has been removed from the group.", -1)
	groupChanged("kicked", group, &me.account, &account, nil)
	return true
}

// The grouping:* event actions below are the GroupIronman
// node/settings/sidepanel surface; ::group keeps the
// immediate kick/promote above.

// groupRenameEvent is grouping:rename (leader only).
func groupRenameEvent(p *game.Player, name string) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return groupTell(p, "Your group's name can't be empty.")
	}
	if runes := []rune(name); len(runes) > 32 {
		name = string(runes[:32])
	}
	shared.mu.Lock()
	group.name = name
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTellGroup(group, "Your group is now called "+name+".", -1)
	groupChanged("renamed", group, &me.account, nil, nil)
	return true
}

// groupKickEvent is grouping:kick: the member is marked
// kicked and stays listed (unkick reverses it) until the
// removal period lapses and the sweep removes them.
func groupKickEvent(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if hasAccount && account == me.account {
		return groupTell(p, "You can't remove yourself. Leave the group instead.")
	}
	if !hasAccount || !group.members[account] {
		return groupTell(p, "That player isn't in your group.")
	}
	shared.mu.Lock()
	if group.kicked == nil {
		group.kicked = map[int64]bool{}
	}
	if group.kickedAt == nil {
		group.kickedAt = map[int64]int64{}
	}
	group.kicked[account] = true
	group.kickedAt[account] = groupNow()
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTell(groupOnlinePlayer(group.profile, account),
		"You have been removed from the group.")
	groupTellGroup(group, groupNameOf(account)+" has been removed from the group.", account)
	groupChanged("kicked", group, &me.account, &account, nil)
	return true
}

// groupUnkickEvent is grouping:unkick.
func groupUnkickEvent(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if !hasAccount || !group.members[account] || !group.kicked[account] {
		return groupTell(p, "That player isn't being removed from your group.")
	}
	shared.mu.Lock()
	delete(group.kicked, account)
	delete(group.kickedAt, account)
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTellGroup(group, groupNameOf(account)+" will stay in the group.", -1)
	groupChanged("unkicked", group, &me.account, &account, nil)
	return true
}

// groupPromoteEvent is grouping:promote: the leader names
// a step-down successor (cancel-step-down withdraws it);
// leadership itself moves when the leader leaves.
func groupPromoteEvent(p *game.Player, account int64, hasAccount bool) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if hasAccount && account == me.account {
		return groupTell(p, "You are already the group leader.")
	}
	if !hasAccount || !group.members[account] {
		return groupTell(p, "That player isn't in your group.")
	}
	shared.mu.Lock()
	group.stepDown = account
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTellGroup(group, groupNameOf(account)+
		" will become the group leader when "+
		groupNameOf(me.account)+" steps down.", -1)
	groupChanged("step-down", group, &me.account, &account, nil)
	return true
}

// groupCancelStepDownEvent is grouping:cancel-step-down.
func groupCancelStepDownEvent(p *game.Player) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	if group.stepDown == 0 {
		return groupTell(p, "You aren't stepping down.")
	}
	successor := group.stepDown
	shared.mu.Lock()
	group.stepDown = 0
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTellGroup(group, groupNameOf(me.account)+
		" is no longer stepping down.", -1)
	groupChanged("step-down-cancelled", group, &me.account, &successor, nil)
	return true
}

// groupLeaveEvent is grouping:leave (the GIM node,
// settings and creation sidepanel). A formed group has a
// leaving period (grouping:leaving-period, answered by
// GroupIronman): the member is marked leaving and
// grouping:stay cancels it; the sweep removes them once
// the removal period lapses. Without a period the member
// leaves immediately, as ::group leave does.
func groupLeaveEvent(p *game.Player) bool {
	me := groupIdentify(p)
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		return groupTell(p, groupMsgNotIn)
	}
	if group.leaving[me.account] {
		return true
	}
	request := map[string]any{
		"player": p, "groupId": group.id, "period": true,
	}
	shared.emit("grouping:leaving-period", request)
	if period, _ := request["period"].(bool); !period {
		return groupLeave(p)
	}
	shared.mu.Lock()
	if group.leaving == nil {
		group.leaving = map[int64]bool{}
	}
	if group.leavingAt == nil {
		group.leavingAt = map[int64]int64{}
	}
	group.leaving[me.account] = true
	group.leavingAt[me.account] = groupNow()
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTell(p, "You will leave the group after the leaving period. "+
		"You can choose to stay in the group settings.")
	groupTellGroup(group, groupNameOf(me.account)+
		" will leave the group after the leaving period.", me.account)
	groupChanged("leaving", group, &me.account, &me.account, nil)
	return true
}

// groupStayEvent is grouping:stay: cancel a pending leave.
func groupStayEvent(p *game.Player) bool {
	me := groupIdentify(p)
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		return groupTell(p, groupMsgNotIn)
	}
	if !group.leaving[me.account] {
		return groupTell(p, "You aren't leaving the group.")
	}
	shared.mu.Lock()
	delete(group.leaving, me.account)
	delete(group.leavingAt, me.account)
	groupsSaveLocked()
	shared.mu.Unlock()
	groupTell(p, "You will stay in the group.")
	groupTellGroup(group, groupNameOf(me.account)+
		" will stay in the group.", me.account)
	groupChanged("staying", group, &me.account, &me.account, nil)
	return true
}

// groupSweepRemovals removes kicked/leaving members
// whose removal period has lapsed (Phase 221; before
// this they stayed listed forever). Legacy marks with no
// timestamp are stamped now, so they get a full period.
// A removed leader hands over first (step-down successor
// or longest tenure, skipping members on their way out);
// a group left empty dissolves. Returns removals made.
func groupSweepRemovals(now int64) int {
	shared.mu.Lock()
	if err := groupsLoadLocked(); err != nil {
		shared.mu.Unlock()
		return 0
	}
	groups := make([]*playerGroup, 0, len(groupsByID))
	for _, group := range groupsByID {
		groups = append(groups, group)
	}
	shared.mu.Unlock()
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].id < groups[j].id
	})
	removed := 0
	for _, group := range groups {
		expired := []int64{}
		stamped := false
		shared.mu.Lock()
		if group.kickedAt == nil {
			group.kickedAt = map[int64]int64{}
		}
		if group.leavingAt == nil {
			group.leavingAt = map[int64]int64{}
		}
		for account := range group.members {
			for _, mark := range []struct {
				on bool
				at map[int64]int64
			}{
				{group.kicked[account], group.kickedAt},
				{group.leaving[account], group.leavingAt},
			} {
				if !mark.on {
					continue
				}
				if mark.at[account] == 0 {
					mark.at[account] = now
					stamped = true
					continue
				}
				if now-mark.at[account] >= groupRemovalPeriod {
					expired = append(expired, account)
					break
				}
			}
		}
		if stamped {
			groupsSaveLocked()
		}
		shared.mu.Unlock()
		sort.Slice(expired, func(i, j int) bool {
			return group.joined[expired[i]] < group.joined[expired[j]]
		})
		for _, account := range expired {
			if !group.members[account] {
				continue
			}
			if len(group.members) == 1 {
				groupDissolve(group, account)
				removed++
				continue
			}
			if group.leader == account {
				if groupHandOver(group, true) == nil {
					groupHandOver(group, false)
				}
			}
			groupRemoveMemberStore(group, account)
			groupTell(groupOnlinePlayer(group.profile, account),
				"You have been removed from the group.")
			groupTellGroup(group, groupNameOf(account)+
				" has been removed from the group.", -1)
			groupChanged("removed", group, &account, &account, nil)
			removed++
		}
	}
	return removed
}

// groupOfAccount answers grouping:of-account: every group
// (any profile) the named account belongs to.
func groupOfAccount(name string) []any {
	account, ok := groupTypedAccount(name)
	if !ok {
		return []any{}
	}
	shared.mu.Lock()
	if err := groupsLoadLocked(); err != nil {
		shared.mu.Unlock()
		return []any{}
	}
	ids := make([]int, 0, len(groupsByID))
	for id := range groupsByID {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	mine := []*playerGroup{}
	for _, id := range ids {
		if group := groupsByID[id]; group.members[account] {
			mine = append(mine, group)
		}
	}
	shared.mu.Unlock()
	// Snapshot after unlocking: it locks shared.mu itself
	// (groupNameOf/groupIsPresent).
	groups := []any{}
	for _, group := range mine {
		groups = append(groups, groupSnapshot(group))
	}
	return groups
}

func groupHandOver(group *playerGroup, online bool) *int64 {
	candidates := groupByTenure(group)
	if group.stepDown != 0 && group.members[group.stepDown] &&
		group.stepDown != group.leader {
		candidates = append([]int64{group.stepDown}, candidates...)
	}
	for _, account := range candidates {
		// Phase 221: a member on their way out (kicked or
		// leaving) never inherits leadership.
		if group.kicked[account] || group.leaving[account] {
			continue
		}
		if online && !groupIsPresent(group.profile, account) {
			continue
		}
		shared.mu.Lock()
		group.leader = account
		if group.stepDown == account {
			group.stepDown = 0
		}
		groupsSaveLocked()
		shared.mu.Unlock()
		groupTellGroup(group, groupNameOf(account)+" is now the group leader.", -1)
		successor := account
		return &successor
	}
	return nil
}

func groupLeave(p *game.Player) bool {
	me := groupIdentify(p)
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		return groupTell(p, groupMsgNotIn)
	}
	groupTell(p, "You have left the group.")
	if len(group.members) == 1 {
		groupDissolve(group, me.account)
		return true
	}
	if group.leader == me.account {
		if groupHandOver(group, true) == nil {
			groupHandOver(group, false)
		}
	}
	groupRemoveMemberStore(group, me.account)
	groupTellGroup(group, groupNameOf(me.account)+" has left the group.", -1)
	groupChanged("left", group, &me.account, &me.account, nil)
	return true
}

func groupDissolve(group *playerGroup, actor int64) {
	before := &playerGroup{
		id: group.id, profile: group.profile, name: group.name,
		leader: group.leader, stepDown: group.stepDown,
		members: map[int64]bool{}, joined: group.joined,
		invites: map[int64]int64{}, kicked: group.kicked,
		kickedAt: group.kickedAt, leaving: group.leaving,
		leavingAt: group.leavingAt,
	}
	for account := range group.members {
		before.members[account] = true
	}
	for account, expires := range group.invites {
		before.invites[account] = expires
	}
	group.invites = map[int64]int64{}
	shared.mu.Lock()
	for account := range group.members {
		delete(groupMembersOf, groupSlot(group.profile, account))
	}
	delete(groupsByID, group.id)
	groupsSaveLocked()
	shared.mu.Unlock()
	groupChanged("disbanded", before, &actor, nil, nil)
}

func groupDisband(p *game.Player) bool {
	me := groupIdentify(p)
	group := groupLedGroup(p, me)
	if group == nil {
		return false
	}
	groupTellGroup(group, "The group has been disbanded.", -1)
	groupDissolve(group, me.account)
	return true
}

// --- lifecycle ---------------------------------------------

func groupLogin(p *game.Player) {
	me := groupIdentify(p)
	if me == nil || p.IsPlayerBot() {
		return
	}
	shared.mu.Lock()
	groupPresent[groupSlot(me.profile, me.account)] = true
	delete(groupAwaited, groupSlot(me.profile, me.account))
	if groupSpellings[me.account] != p.Username {
		groupSpellings[me.account] = p.Username
		if err := groupsLoadLocked(); err == nil {
			for _, group := range groupsByID {
				if group.members[me.account] {
					groupsSaveLocked()
					break
				}
			}
		}
	}
	shared.mu.Unlock()
	// Phase 221: lapsed kicked/leaving removals land
	// before the login mirror reads the group.
	groupSweepRemovals(groupNow())
	group := groupOf(me.profile, me.account)
	saved, _ := attrInt(p.GetAttribute(groupAttr))
	groupMirror(p, group, me.account)
	if group == nil {
		if saved != 0 {
			groupTell(p, "You are no longer in a group.")
		}
		return
	}
	groupChanged("online", group, &me.account, &me.account, nil)
}

func groupLogout(p *game.Player) {
	me := groupIdentify(p)
	if me == nil || !groupIsPresent(me.profile, me.account) {
		return
	}
	shared.mu.Lock()
	delete(groupPresent, groupSlot(me.profile, me.account))
	shared.mu.Unlock()
	group := groupOf(me.profile, me.account)
	for _, other := range groupWithdrawInvitations(me.profile, me.account) {
		if other != group {
			groupChanged("invite-withdrawn", other, &me.account, &me.account, nil)
		}
	}
	if group == nil {
		return
	}
	if group.leader != me.account {
		groupChanged("offline", group, &me.account, &me.account, nil)
		return
	}
	lapsed := []int64{}
	for account := range group.invites {
		lapsed = append(lapsed, account)
	}
	group.invites = map[int64]int64{}
	shared.mu.Lock()
	token := groupToken
	groupToken++
	groupAwaited[groupSlot(me.profile, me.account)] = token
	shared.mu.Unlock()
	groupID, account := group.id, me.account
	shared.later(100, func() { groupSettleLead(groupID, account, token) })
	groupChanged("offline", group, &me.account, &me.account, lapsed)
}

func groupSettleLead(groupID int, account int64, token int) {
	group := groupByID(groupID)
	if group == nil {
		return
	}
	key := groupSlot(group.profile, account)
	shared.mu.Lock()
	if groupAwaited[key] != token {
		shared.mu.Unlock()
		return
	}
	delete(groupAwaited, key)
	shared.mu.Unlock()
	if group.leader != account || groupIsPresent(group.profile, account) {
		return
	}
	if len(group.members) == 1 {
		groupDissolve(group, account)
		return
	}
	if successor := groupHandOver(group, true); successor != nil {
		groupChanged("promoted", group, &account, successor, nil)
	}
}

// --- channels ----------------------------------------------

var groupingChannelsData struct {
	Channels map[string]string `json:"channels"`
}
var groupingChannelsOK = decodeData(groupingChannelsJSON, &groupingChannelsData)

func groupChannelKey(group *playerGroup) string {
	return "#group-" + strconv.Itoa(group.id)
}

func groupRegisterChannel(group *playerGroup) {
	id := group.id
	fcRegisterSystemChannel(groupChannelKey(group), map[string]any{
		"ownerName":   groupNameOf(group.leader),
		"channelName": "Group",
		"kickRank":    rankGeneral,
		"admits": func(p *game.Player) bool {
			me := groupIdentify(p)
			current := groupByID(id)
			return me != nil && current != nil && current.profile == me.profile && current.members[me.account]
		},
		"rankOf": func(p *game.Player) int {
			me := groupIdentify(p)
			current := groupByID(id)
			if me == nil || current == nil || !current.members[me.account] {
				return rankUnranked
			}
			if current.leader == me.account {
				return rankOwner
			}
			return rankRecruit
		},
	})
}

func groupRegisterAllChannels() {
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs != nil && groupingChannelsOK {
		if values, err := defs.GetEnumValues(849); err == nil {
			for _, value := range values {
				name, ok := value.(string)
				if !ok || name == "" {
					continue
				}
				key := nameKey(name)
				channelName := groupingChannelsData.Channels[key]
				if channelName == "" {
					continue
				}
				shared.mu.Lock()
				activityKeys[key] = true
				shared.mu.Unlock()
				fcRegisterSystemChannel(key, map[string]any{
					"ownerName": name, "channelName": channelName, "kickRank": rankGeneral,
				})
			}
		}
	}
	shared.mu.Lock()
	_ = groupsLoadLocked()
	groups := make([]*playerGroup, 0, len(groupsByID))
	for _, group := range groupsByID {
		groups = append(groups, group)
	}
	shared.mu.Unlock()
	for _, group := range groups {
		groupRegisterChannel(group)
	}
}

func groupJoinChannelIfFree(p *game.Player, group *playerGroup) {
	if p == nil {
		return
	}
	current := fcChannelOf(p)
	if current != nil && current.Key == groupChannelKey(group) {
		return
	}
	if current == nil {
		fcJoin(p, groupChannelKey(group), true, false)
	} else {
		groupTell(p, "Your group talks in its own chat-channel. Use ::group chat to switch to it.")
	}
}

func groupChannelChanged(changeType string, group *playerGroup, event map[string]any) {
	key := "#group-" + strconv.Itoa(group.id)
	if changeType == "disbanded" {
		fcRemoveSystemChannel(key)
		return
	}
	current := groupByID(group.id)
	if current == nil {
		return
	}
	groupRegisterChannel(current)
	players, _ := event["players"].([]*game.Player)
	playerFor := func(accountKey any) *game.Player {
		name, _ := accountKey.(string)
		for _, player := range players {
			if me := groupIdentify(player); me != nil && me.key == name {
				return player
			}
		}
		return nil
	}
	switch changeType {
	case "created":
		groupJoinChannelIfFree(playerFor(event["actor"]), current)
	case "joined":
		groupJoinChannelIfFree(playerFor(event["target"]), current)
	case "left", "kicked":
		if player := playerFor(event["target"]); player != nil {
			if channel := fcChannelOf(player); channel != nil && channel.Key == key {
				fcLeave(player, true)
			}
		}
	}
}

func groupOnChannelJoined(p *game.Player, channelKey string, rejoin bool) {
	shared.mu.Lock()
	isActivity := activityKeys[channelKey]
	shared.mu.Unlock()
	if rejoin || !isActivity {
		return
	}
	me := groupIdentify(p)
	if me == nil {
		return
	}
	group := groupOf(me.profile, me.account)
	if group == nil || group.leader != me.account {
		return
	}
	channelName := channelKey
	if channel := fcChannelOf(p); channel != nil {
		channelName = channel.Name
	}
	for account := range group.members {
		if account == me.account {
			continue
		}
		member := groupOnlinePlayer(group.profile, account)
		if member == nil {
			continue
		}
		current := fcChannelOf(member)
		if current != nil && current.Key == channelKey {
			continue
		}
		if current == nil || current.Key == groupChannelKey(group) {
			if fcJoin(member, channelKey, true, false) {
				groupTell(member, "Your group leader has brought the group to this chat-channel.")
			}
		} else {
			groupTell(member, groupNameOf(me.account)+" has taken the group to the "+channelName+
				" chat-channel. You can join it from the Grouping tab.")
		}
	}
}

func groupSwitchToChannel(p *game.Player) bool {
	me := groupIdentify(p)
	var group *playerGroup
	if me != nil {
		group = groupOf(me.profile, me.account)
	}
	if group == nil {
		return groupTell(p, groupMsgNotIn)
	}
	if channel := fcChannelOf(p); channel != nil && channel.Key == groupChannelKey(group) {
		return groupTell(p, "You are already talking in your group's chat-channel.")
	}
	groupRegisterChannel(group)
	return fcJoin(p, groupChannelKey(group), true, false)
}

// --- activities --------------------------------------------

func groupTooBigFor(group *playerGroup) []string {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	tooBig := []string{}
	for name, maxSize := range groupActivities {
		if len(group.members) > maxSize {
			tooBig = append(tooBig, fmt.Sprintf("%s (%d)", name, maxSize))
		}
	}
	sort.Strings(tooBig)
	return tooBig
}

var _ = plugins.BoolPtr
