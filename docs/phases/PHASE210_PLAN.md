# Phase 210 — Gap-fixing batch 10 (2027-01-01)

HEAD 89dd9ae (Phase 209, content 685/685, quests 198/198,
~175 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 235 literal emit names / 828 listen names, 73
literal emit-only (mostly notifications / optional modifier
hooks), 175 listen-only by mention scan (many contributor /
answerer APIs with no asker yet), plus a payload-shape census
(listener assertion kind vs producer payload kind, both
directions). Highest impact fixable — dead actions whose
owner core already landed:

1. equipment:changed is emitted typed with Player only; the
   change detail (Equipped/ItemID/Slot) is never filled, so
   Varrock's spottier-cape diary task (requires the act of
   equipping, fail-closed by design until detail exists) can
   never complete, and Ardougne's salve task only works via
   its worn-amulet fallback. Shadow of the Storm's
   equipment:changed listener still asserts map[string]any
   and never fires (darklight-removal scene trigger dead).
2. interface:closed is emitted as a value
   game.InterfaceClosedEvent, but three inline listeners
   assert map[string]any and never fire: Patchy (batch192),
   Book of scrolls busy varbit and the transform-ring
   unmorph (batch192_items).
3. player:bootstrap-complete is emitted as *game.Player, but
   Fallen from Grace's listener asserts map[string]any, so
   its flag varps are never sent on login.
4. agent:advance-time is emitted as a typed
   *farming.AdvanceTimeRequest, but BankPin's listener
   asserts map[string]any, so the advance_time tool never
   moves PIN timers (every other listener reads both shapes).

## Fixes

- Player tracks the last equipment snapshot;
  onEquipmentChanged diffs it and records the change detail
  (first equipped slot preferred, else first removal; first
  refresh is the baseline with no detail, so login-worn gear
  is not credited as an equip act). The cmd/server wiring
  emits equipment:changed with that detail.
- Shadow of the Storm reads the typed shape (map kept).
- The three interface:closed listeners read the typed shape
  via a shared smallbatch helper (map kept).
- Fallen from Grace bootstrap reads *game.Player (map kept).
- BankPin advance-time reads the typed shape by reflection
  (Player/Ms/HandledBy; map kept).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond the
boss bar, group matchmaking, shared/PvP minigame instances,
kicked/leaving removal after the leaving period and
step-down completion timing (no period duration data),
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits. None live/phone-verified.
