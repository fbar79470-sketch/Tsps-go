# Phase 206 — Gap-fixing batch 6 (2027-01-01)

HEAD 2666884 (Phase 205, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS inert paragraphs (~209 named-gap
clauses after Phase 205), docs/SEAMS.md known limits,
per-file "Named gaps" headers, plus a hub-event census
(812 emit names / 841 listen names by literal+const scan;
235+ emit-only, mostly optional modifier hooks whose
default is the intended behaviour, and ~300 listen-only,
mostly diary-task listeners whose producers emit through
helpers the scan cannot see — each candidate checked by
hand) and a payload-shape census (listener assertion kind
vs emitter payload kind). Highest impact fixable — dead
actions whose owner core already landed:

1. skillcape:has-perk is answered for the typed
   game.SkillcapePerkRequest and the map shape, but
   Herblore and Consumables (Prayer cape) ask with their
   own local struct types, so those two cape perks never
   answer.
2. hunter:rumours-completed is answered only in the map
   shape; Cooking asks with a typed request, so
   rumours-gated cooking reads 0 forever.
3. farming:use-water is answered only for Farming's
   typed request; Construction's garden plants ask in
   the map shape, so POH garden planting always refuses
   for want of a watering can.
4. slayer:check is answered only for the typed event;
   the slayer ring (Jewellery) and slayer helm ask in
   the map shape, so their Check option does nothing.
5. construction:random-house (rotten potato Setup POH)
   and party-room:fill-chest (rotten potato on the party
   chest) have no listeners; Construction and PartyRoom
   both landed.
6. item-retrieval:items has no answerer; Gravestones
   landed (batch196) and holds the grave/office items
   Hunter rumours and Treasure Trails capacity ask for.
7. Pandemonium's sailing seams port-tasks:assign,
   port-tasks:release and sailing:grant-boat have no
   listeners; Sailing's port-task slots and GiveBoat
   landed, so Jim's cargo task and raft grant are
   dialogue-only.

## Fixes

- Herblore/Consumables skillcape perk requests alias
  game.SkillcapePerkRequest.
- Hunter answers hunter:rumours-completed in the typed
  shape too (reflection, Completed field).
- Farming answers farming:use-water in the map shape
  too ({player, check, used}).
- Slayer answers slayer:check in the map shape too
  ({player, handled}).
- Construction answers construction:random-house:
  grants a house at a random location/style when the
  player has none (handled either way; an existing
  house is left alone).
- PartyRoom answers party-room:fill-chest: fills the
  chest offers up to capacity, Result OK/full/
  unavailable (non-chest object falls through).
- Gravestones answers item-retrieval:items from grave
  + office items ({itemId, amount} rows).
- Sailing answers port-tasks:assign (first free slot,
  accepted=false when held/full/unknown),
  port-tasks:release (clears the slot holding the id)
  and sailing:grant-boat (GiveBoat at the named dock,
  accepted/slot written back).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving
period and step-down completion timing (no period
duration data), book:open viewer, league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing (no
producer data), PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave (temperature
decay semantics ungrounded), sailing:shipyard-visit
and sailing:pandemonium-tutorial-ship (shipyard-shown
boat / tutorial scene state), quest-song-of-the-elves:
claim-arianwyn, clans:release-guest, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits. None
live/phone-verified.
