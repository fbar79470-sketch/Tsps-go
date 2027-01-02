# Phase 207 — Gap-fixing batch 7 (2027-01-01)

HEAD 5acc23e (Phase 206, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

~198 named-gap clauses after Phase 206. Hub census:
767 literal emit names / 818 listen names
(OnCustomEvent + SubscribeCustomEvent), 238 emit-only —
mostly notifications and optional modifier/veto hooks
whose default is the intended behaviour; candidates
hand-checked. Highest impact fixable — dead actions
whose owner core already landed:

1. Sailing static ships landed (spawn/board/leave, the
   tutorial ship and Red Reef ships in the static-ship
   table, take-helm/set-supplied-sails map-aware), but
   Pandemonium's sailing:shipyard-visit and
   sailing:pandemonium-tutorial-ship and The Red Reef's
   sailing:red-reef-ships / sailing:leave-static-ship
   have no listeners: the shipyard visit falls back to a
   tile teleport, the tutorial voyage plays at the dock,
   the Zenith/pirate ships never spawn. Also
   sailing:leave-supplied-panel is answered only for the
   typed request; Pandemonium emits the map shape, so
   the panel lease never ends.
2. Song of the Elves landed, but
   quest-song-of-the-elves:claim-arianwyn has no
   answerer: Mourning's End Part II intercepts Arianwyn
   Talk-to after its completion and plays its own
   after-page, so SOTE's chapter dialogue (variant
   selection) never runs for him.
3. Clans landed (own clan, roster, clans:own) but has
   no guest state: Duel Arena's clans:release-guest
   fires unheard and there is no way to guest in a clan.
4. Ironman landed, but its restrictions do not answer
   the veto hooks other cores emit: duelarena:can-stake
   (ironmen could stake duels) and
   grand-exchange:can-open (ironmen could open the GE).
5. Construction costume-room storage landed, but
   construction:costume-retrieve has no answerer:
   Diango's HolidayRewards reclaim does not see a
   holiday item stored in the costume room and hands
   out a free duplicate instead of retrieving it.

## Fixes

- Sailing answers sailing:shipyard-visit (beginVisit
  for the docked boat at the named dock, questVisit
  honoured, accepted written back),
  sailing:pandemonium-tutorial-ship (spawn/reuse the
  owner-only tutorial static ship, board it, grant the
  supplied panel, accepted/boat written back),
  sailing:red-reef-ships (spawn/reuse each named
  owner-only static ship, accepted) and
  sailing:leave-static-ship (leaveStaticShip).
  Quest ships are tracked per player so repeated
  requests reuse the live ship. leave-supplied-panel
  accepts the map shape too.
- ME2's claim contract grows fallthrough: SOTE answers
  claim-arianwyn when started and not complete with
  fallthrough=true, ME2 returns false and generic
  dialogue + SOTE variant selection plays.
- Clans gains persisted guest state: ::clans guest
  <name> / ::clans guest leave, clans:guest ask, and
  clans:release-guest clears the guest clan (own clan
  untouched).
- Ironman answers duelarena:can-stake (typed request
  by reflection; Allow=false + message for any ironman
  mode) and grand-exchange:can-open (map allow/message).
- Construction answers construction:costume-retrieve:
  inspect counts the family across costume hotspots;
  retrieve removes one stored family item and gives
  the output item (taken), so Diango retrieves instead
  of duplicating.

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
claims-light-pillar (no player in payload, claim
chapter ungrounded), chatbox-driven interfaces,
in-process registries, Phase 200 engine-owned
persistence limits. None live/phone-verified.
