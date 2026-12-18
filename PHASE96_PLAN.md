# Phase 96 — Sawmill

Tyler 2026-12-17. HEAD 9fcedd8 (content 129/577, 6,338 tests).
Usage 84%: small phase, one full suite.

## Census

Upstream (read-only ~/tsps-bfd81e3): `server/plugins/npcs/Sawmill.plugin.js`
187 lines + `plugins/npcs/data/sawmill.json` 28 lines (transcribed into Go
tables, no verbatim import) + `server/tests/sawmill.test.cjs`.

Behaviour: Buy-plank (both operator name casings) and Talk-to's
"Yes, please make me some planks." (npc-dialogue:action open_interface /
Plank-making, menu deferred 1 tick) open the skillmulti CreationMenu
("How many do you wish to make?", mode 0, labels "Wood - 100gp" …
"Rosewood - 7,500gp", max = logs carried, opens on last amount chosen,
`sawmill:last-amount`). Conversion plank-by-plank on the spot: coupon for
that plank pays the fee instead of coins (used before a voucher, voucher
kept; rosewood has no coupon), else coins, voucher doubles one log when
≥2 free slots. Refusals as operator dialogue ("You'll need to bring me
some more logs." / "Those planks cost {cost} coins…"). Coupon redeem spam
line. Log used on operator (noted:false) converts one. Plank sack takes
planks first via `storage:gather`. Sawdust (9468) ground stack at player,
200-tick despawn, deduped. Diary emits: normal plank →
varrock/make-a-normal-plank-at-the-sawmill; ≥20 mahogany in one choice →
varrock/make-20-mahogany-planks-in-one-go (both currently fail-closed in
Phase 94; diary:task consumer exists).

Trade / housing supplies shop: already shops.json-bound, not this plugin.

## Go seams

- OnNpcInteraction Buy-plank; OnCustomEvent npc-dialogue:action;
  OnItemOnNpc noted:false. CreationMenu + CreationMenuSender exist.
- storage:gather: woodcutting.StorageGatherRequest shape; no plank-sack
  gather answerer in Go yet (construction answers amount/take only) —
  Stored stays 0, planks land in inventory (named gap).
- Sawdust: package ground seams (register/get) installed in cmd/server
  like firemaking; GetGroundItem has no private-area scoping (firemaking
  precedent).
- PersistAttribute sawmill:last-amount.

Content 129 → 130/577 expected.
