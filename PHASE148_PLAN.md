# Phase 148 — Castle Wars slice 1

Tyler queued; upstream new entries done (328/685). Based on
uncommitted PHASE139_PLAN.md census: upstream CastleWars
7,170 lines (Bots 2,894 bulk). Data transcribed/cache-read;
no verbatim imports.

## Slice 1 (this phase): lobby/game core/flags/scoring

- Data tables: teams, bounds, coords, vars, item/object ids.
- Lobby portals (Saradomin/Zamorak/Guthix balance), entry
  refusals (cape worn, food carried), team-full, waiting
  rooms + exit portals, team colours, waiting overlay.
- Match: 120s countdown when both teams queued (cancel if
  side empties), 20-min game, end/rewards (15-min minimum,
  tickets 3/2/1/1/2), return to lobby, cleanup game items.
- Rules: multi, no friendly fire, no teleport, status
  overlay, safe death respawn in start room, login-inside
  returned to lobby, spawn idle eject.
- Flags: take enemy standard, score at own stand, return
  own, dropped flag + pickup, drop on death/leave/unequip,
  stepping-stone return, hint arrow.
- Emits: castlewars:player-result, minigame:points,
  castlewars:game-won, castlewars:reset,
  castlewars:started-player (fail-closed if unheard).

## Slice 2: castle mechanics + supplies + shop

Doors, tunnels/rockslides, catapults, barricades,
explosives, ropes, navigation, supplies, bandages/brew,
bracelet charges, cloaks, reward shop (Lanthus),
scoreboard, settings/practice, god-form transformation.

## Slice 3 (if wanted): bots

Upstream Bots unit on PlayerBots seams.

## Expected slice-1 gaps

No bots/practice/settings, no mechanics/supplies/shop/
scoreboard, no god-form, bracelet spend deferred.
