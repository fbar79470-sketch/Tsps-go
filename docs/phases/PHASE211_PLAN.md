# Phase 211 — Gap-fixing batch 11 (2027-01-01)

HEAD 0216626 (Phase 210, content 685/685, quests 198/198,
~168 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 234 literal EmitCustomEvent names / 828
OnCustomEvent names, 73 literal emit-only (mostly
notifications / optional modifier hooks), plus a
payload-shape census both directions (listener assertion
kind vs producer payload kind, value-vs-pointer forms)
and a diary-producer payload check. Highest impact
fixable — dead actions whose owner core already landed:

1. `storage:contents` typed shape (Entrana's
   ContentsRequest{Player, Item, Contents []game.Item,
   Handled}) is never answered correctly: LootingBag sets
   Contents to []graveItem196 through reflection (type
   mismatch — reflect Set panics, hub permitting) and
   never sets Handled; StorageItems (tackle box etc.)
   only answers the map shape's amount key. Entrana
   therefore refuses every looting bag and tackle box,
   empty or not.
2. `setPayloadField197` reflect-Sets without a type
   check, so any answerer/asker field-type mismatch is a
   panic instead of a skipped write (the class behind 1).
3. `charter-ships:arrived` carries `from`/`to` as
   *destination structs whose slug field is unexported;
   the Karamja diary's reflection read of From.Slug
   always yields "", so the shipyard charter task can
   never complete.

## Fixes

- batch211.go: typed storage:contents answers —
  StorageItems matches the payload Item's name against
  its containers and answers Contents []game.Item +
  Handled (map amount shape kept); LootingBag answers
  the same when the item is the bag (or unnamed, the old
  owned check), converting grave rows to game.Item.
- setPayloadField197: assignable/convertible check
  before Set.
- Charter producer emits from/to as slug strings (the
  diary already accepts the string form; no other
  listener reads the struct).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving
period and step-down completion timing (no period
duration data), book:open viewer, league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing (no
producer data), PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave,
song-of-the-elves:claims-light-pillar, Trouble Brewing
game-end producer, random-event completion/rewards,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries,
Phase 200 engine-owned persistence limits. None
live/phone-verified.
