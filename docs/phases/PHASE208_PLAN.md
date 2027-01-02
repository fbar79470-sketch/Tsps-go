# Phase 208 — Gap-fixing batch 8 (2027-01-01)

HEAD 52ed10d (Phase 207, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

~188 named-gap clauses after Phase 207 (parent estimate).
Hub census: 239 literal emit names / 828 listen names
(OnCustomEvent + SubscribeCustomEvent), 75 literal
emit-only — mostly notifications; candidates hand-checked,
plus a payload-shape census (listener assertion kind vs
producer payload kind) and a stale-gap scan ("Go has no X"
where X has since landed). Highest impact fixable — dead
actions whose owner core already landed:

1. Player NPC transformation landed phase 81 (Greegrees,
   Player.SetNpcTransformationID), but Demon Slayer's
   vision and The Corsair Curse's Colin/Gnocci scenes
   still carry the model id and drop it ("no Go form"
   comments predate phase 81): both cutscenes play
   untransformed. Likewise equipment RefreshItems never
   sends the worn inventory for transformed players
   (Equipment.SendWornInventory exists, adapter handles
   ContainerWornInventory; the refresh branch was skipped
   as "no transformation state").
2. Mortimer's clue-scroll modifier: Slayer's clueChance
   computes the boost and pushes no rule ("TertiaryChanceRule
   has no multiplier carrier") — the Multiplier field has
   since landed (imbued ring of wealth), so the modifier
   still does nothing on task.
3. equipment:changed is emitted typed
   (*game.EquipmentChangedEvent, Player only), but two
   listeners assert map[string]any and never fire: Ides of
   Milk's cowbell charge varbit refresh on equip, and
   HolidayRewards marking a worn holiday item used.
4. equipment:effects is emitted typed
   (*game.EquipmentEffectsRequest) by EquipmentStats, but
   Construction's carpenter-outfit answerer asserts a map
   and appends a string to setTexts; it never fires.

## Fixes

- Demon Slayer vision sets the Wally transformation when
  the scene model is set and clears it in endVision;
  Corsair beginScene applies scene.model (>= 0) and
  endScene clears it. Stale header comments updated.
- Equipment refresh: when the player is transformed,
  RefreshItems also sends the worn inventory
  (SendWornInventory), per Equipment.ts:72-74.
- Slayer clueChance pushes a multiplier rule
  (/^clue scroll/i, boost) when the Mortimer clue
  modifier gives boost > 1.
- Ides of Milk listens typed (map shape kept for the
  stash re-emit); HolidayRewards scans worn items on
  equipment:changed and marks holiday pieces used.
- Carpenter outfit answers the typed request, appending
  its line to Lines (map shape kept).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving
period and step-down completion timing (no period
duration data), book:open viewer, league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing (no
producer data), PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave (temperature
decay semantics ungrounded), song-of-the-elves:
claims-light-pillar (no player in payload), Below Ice
Mountain Marley stretch (which step transforms is
ungrounded — crew NPC plays Marley), quest music-track
unlock table, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits.
None live/phone-verified.
