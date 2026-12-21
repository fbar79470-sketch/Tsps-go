# Phase 127 — PlayerBots slice 3: AI depth

Tyler ordered bots (2026-12-20); slice plan in PHASE125_PLAN.md.
HEAD 169463c (content 212/577, quests 70/193, 6,633 tests).
VM down: no deploy; parent pushes/archives.

## Census (upstream ai/ depth surface)

- `Persona` 42: temperaments/chat-styles/focuses rolled once,
  kept in roster. `Roster` 93: data/saves/ai-bots.json
  {name, persona, provider, model, notes (max 12 × 120),
  location, createdAt}, coalesced atomic writes.
- `Tools` 134: say, reply_private, start_activity,
  follow_player, hang_around, trade_request/offer (≤8),
  trade_accept/decline, remember; validate() cleans text
  (strip <>, collapse space, caps 80/12/60/120).
- `Trade` 252: gift rules the model can't talk past — never
  accept losing > gifts.perTrade (10,000 GE value) nor
  > perPlayerPerDay (25,000, shared across bots, rolling
  day); protected tools never offered; confirm screen only
  accepts the exact agreed snapshot; 120s trade timeout,
  20s walk timeout, offer-change settle 1.5s.
- `Mind` 402: check-ins every checkInMinutes [8,15]
  (unwatched reasons login/idle/checkIn skipped with no real
  player within watchTiles 64), PM replies only to someone
  who PMed within 10 min, stale replies >30s dropped,
  situation prompt (persona, notes, where/doing, inventory,
  nearby, open trade, recent chat/events).
- `Presence` 107: logoutWhenEmptyMinutes (0 = stay): park
  (log out all AI bots) after that long with no real player,
  unpark staggered when one arrives; startup parked if
  empty. `Prompt` 89: disclose line both ways.
- Config additions: checkInMinutes, logoutWhenEmptyMinutes,
  gifts {perTrade, perPlayerPerDay}. Keys env only.

## Slice 3 design (Go)

- Roster persistence at data/saves/ai-bots.json (atomic
  tmp+rename, coalesced on tick): persona rolled once and
  kept, notes via remember tool, logout location restored
  on respawn, provider/model recorded. Player saves proper
  (levels/items) remain sessionless — named gap.
- Tools expanded to upstream list; every call validated/
  cleaned before apply (unknown/malformed dropped + event
  noted for next prompt). start_activity maps to slice-2
  modes (woodcutting/mining/fishing/roam) with optional
  place walk; follow_player walks with target each brain
  tick until hang_around/activity; trade_* drive
  game.Trading directly with gift caps enforced in Go
  (GE value via item-definition optional source; no source
  ⇒ value 0, caps still bound coin stacks by id 995 value).
- Trade hearing: OnTradeRequest (target = AI bot) and
  trade-state polling on brain tick (opened/offer-changed/
  partner-accepted/closed/timeout/confirm-snapshot) prompt
  the model; completed trades count loss toward daily cap
  via OnTradeCompleted.
- PMs: friends:private-message custom event prompts the
  addressed bot; reply_private emits
  friends:send-private-message, only within 10 min of
  their PM. Public chat + PMs + events kept (16/10) for
  the situation prompt.
- Check-ins: per-bot timer in [min,max] minutes; skipped
  (no call) when no real player within watchTiles.
  logoutWhenEmpty: park despawns AI bots via cmd/server
  QueueRemovePlayer seam after the empty interval, unpark
  respawns staggered on first real player; startup with
  empty world + setting on stays parked.
- Disclose already in system prompt; situation prompt now
  carries persona/notes/nearby/inventory/trade/chat.

## Gaps named in slice 3

Bot player-save persistence (levels/items across restart),
chatbox broadcast (overhead only), conversation/join-in/
bot-chain chat routing, defend/idle-wait brain holds,
activity catalogue beyond slice-2 modes, admin hold.
Next: slice 4 combat/PvP, slice 5 runtime depth.
