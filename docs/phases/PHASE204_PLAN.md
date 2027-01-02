# Phase 204 — Gap-fixing batch 4 (2027-01-01)

HEAD f7e638b (Phase 203, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS inert paragraphs, docs/SEAMS.md known
limits, 76 per-file "Named gaps" headers (~218 clauses
remaining after Phase 203), plus a hub-event census: 706
distinct literal emit names, 124 whose literal appears only
at emit sites (mostly notifications / optional hooks with
working fallbacks). Highest impact fixable — dead actions
whose owner core already landed:

1. Grouping (interfaces/grouping.go) never answers the
   GroupIronman events: grouping:create/-rename/-kick/
   -unkick/-promote/-cancel-step-down/-of-account are
   emitted by batch8_a with no listener, so no group can
   be created/renamed/kicked through the GIM node,
   settings or sidepanel, and account:banned finds no
   groups. Its snapshot also lacks name/stepDown/kicked
   (tab/settings rows show defaults), and invite/join
   never ask grouping:can-join, so the GIM join
   restrictions batch8_a answers are bypassed.
2. Sorceress's Garden (batch196) never answers
   sorceress-s-garden:osman-help-status/-helped: the
   minigame-teleport gate always refuses ("speak to
   Osman"), Prince Ali re-offers the help menu forever,
   Contact's sq'irk line records nothing.
3. SkillCapes never answers skillcapes:buy/-hood: the
   Mudfoot's Big Adventure Defence-cape dialogue options
   are dead (no coins taken, no cape/hood given).
4. Construction never answers construction:in-menagerie:
   the Fremennik diary pet-rock task is fail-closed
   forever despite the menagerie core existing.

## Fixes

- Grouping: name/stepDown/kicked on the group record,
  snapshot and groups.json (back-compatible omitempty);
  listeners for create/rename/kick(mark)/unkick/
  promote(sets step-down successor)/cancel-step-down/
  of-account; grouping:can-join asked at invite and
  join stages, refusal reason surfaced. ::group kick /
  promote keep their immediate semantics.
- Sorceress's Garden: persisted osman-helped flag;
  status answered in both payload shapes (map
  unlocked/asked, struct Asked); helped sets it.
- SkillCapes: skillcapes:buy/-hood answered by skill
  key through the existing sell/giveHood paths (99
  gate, 99,000 coins, room checks, refusal messages).
- Construction: construction:in-menagerie answered
  from the active house instance room at the player's
  tile (own house, not building mode, menagerie room).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked-member removal after a leaving period
and step-down completion timing (no period data),
grouping leave/disband/stay events (no emitter),
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
chatbox-driven interfaces, in-process registries,
Phase 200 engine-owned persistence limits. None
live/phone-verified.
