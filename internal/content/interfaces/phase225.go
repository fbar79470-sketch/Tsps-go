package interfaces

// Phase 225 gap fix: group matchmaking.
//
// Groups could only form by direct invite; there was no
// queue. grouping:matchmake {player, activity, size}
// queues a groupless (or solo-group) player for an
// activity; when the queue reaches its target size the
// first queued player leads a formed group with the
// rest, grouping:matched is emitted, and the formed
// players leave the queue. Target size is the payload's
// size, else the activity's registered maxSize
// (grouping:activity), capped at the group cap; with
// neither it is 2. grouping:matchmake-cancel (and
// logout) dequeues. ::group matchmake <activity> /
// ::group unqueue are the chat surface. Queues are
// in-process (a restart clears them; named gap).

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type matchQueue225 struct {
	activity string
	size     int
	players  []*game.Player
}

var (
	matchMu225     sync.Mutex
	matchQueues225 = map[string]*matchQueue225{}
)

// matchTarget225 resolves a queue's target size.
func matchTarget225(activity string, size int) int {
	if size <= 0 {
		shared.mu.Lock()
		size = groupActivities[activity]
		shared.mu.Unlock()
	}
	if size < 2 {
		size = 2
	}
	if size > groupMemberCap {
		size = groupMemberCap
	}
	return size
}

// matchQueued225 reports the activity a player is queued
// for and their 1-based position, or ""/0.
func matchQueued225(p *game.Player) (string, int) {
	matchMu225.Lock()
	defer matchMu225.Unlock()
	for activity, queue := range matchQueues225 {
		for i, queued := range queue.players {
			if queued == p {
				return activity, i + 1
			}
		}
	}
	return "", 0
}

// matchDequeue225 removes a player from every queue.
// True when they were queued.
func matchDequeue225(p *game.Player) bool {
	matchMu225.Lock()
	defer matchMu225.Unlock()
	removed := false
	for activity, queue := range matchQueues225 {
		kept := queue.players[:0]
		for _, queued := range queue.players {
			if queued == p {
				removed = true
				continue
			}
			kept = append(kept, queued)
		}
		queue.players = kept
		if len(queue.players) == 0 {
			delete(matchQueues225, activity)
		}
	}
	return removed
}

// matchForm225 forms a group from the first size queued
// players: the first leads, the rest join directly
// (grouping:can-join still gates each join; a refused
// player is dequeued and the next in line takes the
// slot). Returns the formed group, nil when the queue
// cannot fill yet.
func matchForm225(activity string) *playerGroup {
	for {
		matchMu225.Lock()
		queue := matchQueues225[activity]
		if queue == nil || len(queue.players) < queue.size {
			matchMu225.Unlock()
			return nil
		}
		members := append([]*game.Player(nil),
			queue.players[:queue.size]...)
		matchMu225.Unlock()

		leader := members[0]
		me := groupIdentify(leader)
		if me == nil {
			matchDequeue225(leader)
			continue
		}
		group := groupOf(me.profile, me.account)
		if group == nil {
			group = groupCreateStore(me.profile, me.account,
				groupNow())
		}
		if group == nil {
			return nil
		}
		formed := []*game.Player{leader}
		for _, member := range members[1:] {
			id := groupIdentify(member)
			if id == nil || !groupFree(groupOf(id.profile, id.account)) &&
				groupOf(id.profile, id.account) != group {
				matchDequeue225(member)
				continue
			}
			if allowed, _ := groupCanJoin("matchmake", member,
				leader, group); !allowed {
				matchDequeue225(member)
				continue
			}
			if current := groupOf(id.profile, id.account); current != nil &&
				current != group {
				groupDissolve(current, id.account)
			}
			shared.mu.Lock()
			group.members[id.account] = true
			group.joined[id.account] = groupNow()
			delete(group.invites, id.account)
			groupMembersOf[groupSlot(group.profile, id.account)] = group
			groupsSaveLocked()
			shared.mu.Unlock()
			formed = append(formed, member)
		}
		if len(formed) < len(members) {
			// A slot freed up; only a full group counts as
			// matched, so keep queueing the rest. The
			// partial group stands (members may invite).
			for _, member := range formed {
				matchDequeue225(member)
			}
			return nil
		}
		for _, member := range formed {
			matchDequeue225(member)
			groupTell(member, fmt.Sprintf(
				"Matchmaking found you a group for %s (%d players).",
				activity, len(formed)))
		}
		shared.emit("grouping:matched", map[string]any{
			"activity": activity, "group": groupSnapshot(group),
			"players": formed, "size": len(formed),
		})
		groupChanged("joined", group, &me.account, nil, nil)
		return group
	}
}

// matchmake225 is the grouping:matchmake core. Returns
// (queued, matched, position, refusal).
func matchmake225(p *game.Player, activity string,
	size int) (bool, bool, int, string) {
	activity = strings.TrimSpace(activity)
	if p == nil || activity == "" {
		return false, false, 0, "Name an activity to queue for."
	}
	me := groupIdentify(p)
	if me == nil {
		return false, false, 0, "You can't queue right now."
	}
	if group := groupOf(me.profile, me.account); !groupFree(group) {
		return false, false, 0,
			"You are already in a group; leave it before queueing."
	}
	if queuedFor, position := matchQueued225(p); queuedFor != "" {
		if strings.EqualFold(queuedFor, activity) {
			return true, false, position, ""
		}
		return false, false, 0, "You are already queued for " +
			queuedFor + "; ::group unqueue first."
	}
	target := matchTarget225(activity, size)
	matchMu225.Lock()
	queue := matchQueues225[activity]
	if queue == nil {
		queue = &matchQueue225{activity: activity, size: target}
		matchQueues225[activity] = queue
	}
	queue.players = append(queue.players, p)
	position := len(queue.players)
	matchMu225.Unlock()

	if group := matchForm225(activity); group != nil {
		if groupOf(me.profile, me.account) == group {
			return false, true, 0, ""
		}
	}
	_, position = matchQueued225(p)
	return true, false, position, ""
}

func registerMatchmaking225(api *plugins.Api) {
	api.OnCustomEvent("grouping:matchmake", func(payload any) {
		m := payloadMap(payload)
		if m == nil {
			return
		}
		activity, _ := m["activity"].(string)
		size, _ := attrInt(m["size"])
		queued, matched, position, refusal := matchmake225(
			payloadPlayer(payload), activity, size)
		m["queued"] = queued
		m["matched"] = matched
		m["position"] = position
		m["reason"] = refusal
	})
	api.OnCustomEvent("grouping:matchmake-cancel", func(payload any) {
		m := payloadMap(payload)
		if m == nil {
			return
		}
		m["cancelled"] = matchDequeue225(payloadPlayer(payload))
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			matchDequeue225(event.Player)
		}
	})
}
