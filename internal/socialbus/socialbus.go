// Package socialbus is the Phase 180 cross-world social bus:
// presence, private messages and friends-chat channel events
// between world processes that share central saves. Two backends
// implement Bus, matching the two central-saves backends: the
// save service (internal/savesvc, Phase 179) for worlds on
// different machines, and a shared directory (FileBus here,
// Phase 175) for worlds on one machine.
//
// The bus is a trusted-backend channel: presence carries friend/
// ignore hashes so a peer world can apply the same visibility and
// PM-accept rules the local relations code applies. It is never
// exposed to clients.
package socialbus

// Message kinds.
const (
	KindPrivateMessage = "pm"
	KindChannelChat    = "channel-chat"
	KindChannelJoin    = "channel-join"
	KindChannelLeave   = "channel-leave"
	KindChannelKick    = "channel-kick"
	KindChannelClose   = "channel-close"
	KindChannelProfile = "channel-profile"
)

// Presence is one online player's published social state. Status
// is the private-chat status (game.PrivateChatStatus: 0 on,
// 1 friends-only, 2 off). Friends/Ignores are long-username
// hashes, as relations store them.
type Presence struct {
	Account string  `json:"account"` // normalized account key
	Display string  `json:"display"` // shown display name
	World   int     `json:"world"`
	Status  int     `json:"status"`
	Friends []int64 `json:"friends,omitempty"`
	Ignores []int64 `json:"ignores,omitempty"`
	// Channel is the friends-chat owner key the player is in,
	// "" when not in a channel. Informational for peers.
	Channel string `json:"channel,omitempty"`
	// UpdatedAt is unix ms, stamped by the backend on write.
	UpdatedAt int64 `json:"updatedAt,omitempty"`
}

// VisibleTo reports whether this presence shows online to a
// viewer with the given long-username hash, mirroring
// PlayerRelations.IsVisibleTo: off is invisible, on is visible to
// everyone, friends-only to listed friends.
func (p Presence) VisibleTo(viewerHash int64) bool {
	switch p.Status {
	case 2: // off
		return false
	case 1: // friends only
		for _, friend := range p.Friends {
			if friend == viewerHash {
				return true
			}
		}
		return false
	default: // on
		return true
	}
}

// IgnoresHash reports whether the presence ignores hash.
func (p Presence) IgnoresHash(hash int64) bool {
	for _, ignore := range p.Ignores {
		if ignore == hash {
			return true
		}
	}
	return false
}

// ChannelProfile is a friends-chat owner's replicated setup:
// name, rank gates, and the friend/ignore/rank tables member
// rank checks read. Published by the owner's world on login and
// on setup/relation changes.
type ChannelProfile struct {
	OwnerName   string        `json:"ownerName"`
	ChannelName string        `json:"channelName"`
	EntryRank   int           `json:"entryRank"`
	TalkRank    int           `json:"talkRank"`
	KickRank    int           `json:"kickRank"`
	Friends     []int64       `json:"friends,omitempty"`
	Ignores     []int64       `json:"ignores,omitempty"`
	FriendRanks map[int64]int `json:"friendRanks,omitempty"`
}

// Message is one bus event. Fields are kind-specific; unused
// fields stay zero. FromWorld is stamped by the publisher's
// wiring; backends do not rewrite it, and receivers ignore
// messages from their own world.
type Message struct {
	Kind string `json:"kind"`
	// FromAccount/FromDisplay/FromWorld identify the actor.
	FromAccount string `json:"fromAccount"`
	FromDisplay string `json:"fromDisplay,omitempty"`
	FromWorld   int    `json:"fromWorld"`
	// ToAccount is the PM recipient or kick target account key.
	ToAccount string `json:"toAccount,omitempty"`
	// Channel is the friends-chat owner key for channel kinds.
	Channel string `json:"channel,omitempty"`
	// ChannelName is the channel display name at publish time.
	ChannelName string `json:"channelName,omitempty"`
	// Text is the PM / channel chat body (already cleaned by the
	// publishing world; receivers re-clean defensively).
	Text string `json:"text,omitempty"`
	// Rank is the actor's channel rank (join/chat).
	Rank int `json:"rank,omitempty"`
	// BanUntil is unix ms for kick bans.
	BanUntil int64 `json:"banUntil,omitempty"`
	// Profile carries KindChannelProfile payloads.
	Profile *ChannelProfile `json:"profile,omitempty"`
	// SentAt is unix ms, stamped by the publisher.
	SentAt int64 `json:"sentAt,omitempty"`
}

// Bus is one world's view of the cross-world social bus.
// Implementations must be safe for concurrent use; the game tick
// publishes and polls from goroutines, never inline.
type Bus interface {
	// Publish appends one message for peer worlds.
	Publish(msg Message) error
	// Poll returns messages published by peer worlds since
	// cursor, plus the next cursor. An empty cursor starts at
	// the current end (no backlog replay). Messages from the
	// polling world's own id are excluded by the caller-visible
	// contract: implementations may return them and callers skip
	// by FromWorld, or filter themselves.
	Poll(cursor string) (msgs []Message, next string, err error)
	// PutPresence publishes/refreshes one player's presence.
	PutPresence(p Presence) error
	// DeletePresence removes one player's presence (logout).
	DeletePresence(account string) error
	// Presence returns every world's fresh presence rows,
	// including the caller's own world (callers filter).
	Presence() ([]Presence, error)
}

// PresenceTTL bounds how old a presence row may be before peers
// treat the player as offline. Publishers refresh well inside
// it; a crashed world frees its presence after it.
const PresenceTTLms = 45_000
