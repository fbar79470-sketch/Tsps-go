# Phase 180 — Cross-world chat/friends/PM + hopping + multiworld GE

Tyler: cross-world chat/friends/PM, in-game world hopping,
multiworld Grand Exchange.

## Census (HEAD e9b5d8b)

- Social is per-process: `internal/content/interfaces/friendschat.go`
  (FriendsList plugin) owns friends-chat channels (the only clan/
  channel system; no separate clan system exists), private
  messages, chat filters, and the friends snapshot. Presence is
  `fcOnlinePlayer` over local players; snapshot world is hardcoded
  1. Relations (friends/ignores/ranks/channel setup) persist in the
  character save, so they already travel between worlds sharing
  saves (Phase 175 shared dir / Phase 179 save service). Channel
  profiles for offline owners load from the save through the
  `offlineProfile` seam — that already works cross-world when saves
  are central. What does not cross: presence, PM delivery, channel
  membership/chat/kick/bans, profile updates.
- Tick model: game state mutates on the tick goroutine;
  `game.TaskManager` is explicitly not goroutine-safe. Bus I/O must
  happen off-tick and deliver through a recurring tick task.
- Grand Exchange (`internal/content/grandexchange`, Phase 90):
  offers/limits/history/collection persist in player attributes in
  the character save; fills are simulated (completesAt timer, no
  cross-player matching book exists). Timers stop on logout;
  `restoreCompletedOffers` on login re-arms or completes past-due
  offers exactly once (`Finished` + `HistoryRecorded` guards).
  With central saves the GE is therefore already multiworld:
  place on world 1, hop, collect on world 2; the account lease
  (175/179) prevents two worlds completing/collecting at once.
  This phase verifies that with a hop test and documents it
  rather than building a central matching book (which would
  change simulated-fill parity and add a dupe surface: offer state
  would live in both save and book).
- Hopping: no hop flow exists. `worldAdapter.QueueLogout` is the
  clean logout path (save + lease release on disconnect). The
  client picks the next world at the login screen (RuneLite
  worldlist / browser /api/worlds); no client change this phase.

## Design

New package `internal/socialbus`: `Presence` (account, display,
world, private-chat status, friend/ignore hashes), `Message`
(pm / channel chat / join / leave / kick / close / profile), and
a `Bus` interface (Publish, Poll with opaque cursor,
PutPresence/Presence/DeletePresence). Two backends, matching the
two central-saves backends:

1. Save service (Phase 179): `social_messages` +
   `social_presence` tables in the central SQLite DB, bearer-auth
   `/v1/social/*` endpoints, client implements `Bus`. Messages
   pruned after 1h; presence read filters stale (>45s) rows.
2. Shared directory (Phase 175): per-world append-only JSONL
   (`social/world-<id>-<date>.jsonl`, single writer per file) +
   per-world presence files (atomic rename, like heartbeats).
   Poll cursor is per-file offsets; boot starts at end-of-file
   (backlog is for players who were offline anyway).

Interfaces package (`crossworld.go` + friendschat edits), active
only when cmd/server installs a bus (multiworld with a central
backend); single-world behavior unchanged:

- Presence published on login/logout/filter/relation change and
  refreshed ~15s; remote presence merges into the friends
  snapshot with the real world id, visibility from the published
  status + friend list (same rules as `IsVisibleTo`).
- PM to a player online on another world: sender-side checks use
  published presence (status/ignores/friends), publish, echo
  locally; recipient world re-checks local relations on delivery.
- Friends-chat: join/leave/kick/close/profile/chat events
  published; remote members tracked per channel and merged into
  snapshots with world ids; kick of a remote member publishes
  kick+ban, target world removes and notifies; owner profile
  updates (setup/ranks/friends) replicate to worlds holding the
  channel. System channels stay local (admit/rank funcs cannot
  replicate).
- Poll: recurring tick task (every 2 ticks) drains an inbox;
  fetch runs in a goroutine. Publish is async from the tick;
  failures surface as a sender notice, never stall the tick.
- `::worlds` lists configured worlds; `::hop <id>` messages the
  target host/ports and queues a clean logout (save + lease
  release), so the player can log straight into the other world.

GE: hop test (offer placed, save round-trip, login on a fresh
state completes once, no double history/collect) + docs.

## Gaps / later

- No delivery ack for PMs: if the recipient logs out between
  presence read and poll, the message drops (presence TTL bounds
  the window). No offline PM queue.
- Channel member ranks for remote members are as published at
  join; owner rank changes replicate via profile events but a
  member's displayed rank refreshes on next snapshot broadcast.
- System channels, grouping, and trade/duel invites stay
  per-world. Public chat stays per-world (as in OSRS).
- GE fills remain simulated; no cross-player matching book.
- Hop is logout-to-login-screen; no in-client auto-reconnect
  (browser client phase may add it).
