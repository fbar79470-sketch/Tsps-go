# Phase 98 — Pickable, all pickables

Tyler queued 2026-12-17. HEAD 0bd7fab, content 131/577, 6,350 tests.
Usage 85%: one full suite, no reruns.

## Census (upstream, read-only)

`server/plugins/objects/Pickable.plugin.js` (154 lines) +
`objects/data/pickables.json` (60 lines, transcribed to Go
literals, no verbatim import). Seven pickables matched by object
name + Pick/pick/pick-flax: Wheat→Grain 1947 (deplete 1,
respawn 20), Potato 1942 (1, 50), Onion 1957 (1, 50),
Cabbage 1965 (1, 40–80), Sweetcorn 5986 (1, 20, empty swap
51829→51831 / 51830→51832), Flax 1779 (3/16, 10),
Nettles 4241 (never depletes; gloves rule, sting 1–2 green
hitsplat without gloves).

## Port (`internal/content/pickable`, content +1)

- Pick claims the tile (picked set, upstream key x,y,z), refuses
  full inventory, faces plant, anim 827; one tick later item +
  message + sound 2581 + `world:picked` emit, then deplete roll:
  deregister (or empty-version swap) for everyone, respawn task
  at respawnTicks-1 (counted from pick start) re-registers the
  original and frees the tile. Non-depleting picks free the tile
  immediately. Unregistered player at second tick frees tile.
- Nettles gloves: hands item name contains
  glove/gauntlet/vambrace/vambs/bracers or also-list (Bunny
  paws, Crab claw, Crabclaw hook, Holy wraps, Pirate's hook,
  Regen bracelet), never Beekeeper's gloves; trailing "(...)"
  stripped for also/not matching.
- No diary emits upstream (only `world:picked`, league consumer
  unported — emit anyway).

## Windmill (Tyler addition)

Upstream `objects/Windmill.plugin.js` (231 lines) exists and
is included as a second plugin value in the same package:
Hopper Fill (grain; sweetcorn via item-on-object), Hopper
controls Operate, Flour bin Empty into pot (flour 1933 /
cornflour 7468), per-player hopper/bin/kind attributes
persisted, count varbits 4920/4923 + state 5325, login sync,
kind/full guards, `windmill:flour-collected` emit. Wheat
picking is the Wheat row above. Content +2 total.

## Gaps (named)

- Sweetcorn rare seed not modelled upstream either.
- Picked key has no private-area term (upstream-faithful).
- Windmill operate leg does not re-send nearest flour bin
  (no map-object enumeration in ObjectManagerAPI); varbits
  sent, bin model refreshes on region reload / Empty click
  (which re-sends its bin via loc-add-change).
- Not live/phone-verified (VM down).

## Verify

build/vet/gofmt, CGO-free, race pickable, ONE full serialized
suite counted from log.
