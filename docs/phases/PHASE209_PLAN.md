# Phase 209 — Gap-fixing batch 9 (2027-01-01)

HEAD 5660bbb (Phase 208, content 685/685, quests 198/198,
~183 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 241 literal emit names / 822 listen names, 74
literal emit-only (mostly notifications / optional modifier
hooks with working defaults; candidates hand-checked), plus
a listen-only scan (answerer/listener with no emitter
mention anywhere) and an Answered-flag scan. Highest impact
fixable — dead diary tasks and dead asks whose owner core
already landed:

1. diary:* answerers set Complete/Started/Done/Claimed but
   never Answered; Herblore and Ectofuntus diary-bonus asks
   require Answered, so both bonuses read false forever.
2. Five diary-task listeners have no producer although the
   producer core landed: ferries:departed (Ferries sails,
   emits only arrived), stealing-artefacts:handed-in
   (Captain Khaled hand-in), gnome-restaurant:delivered
   (delivery completion), kharedst:teleported (memoirs menu
   passes no emit name, unlike the talisman; diary also
   reads "city", the teleport payload carries
   "destination"), garden-of-tranquillity:white-tree-fruit
   (fruit pick). Those diary tasks can never complete.
3. diary:tokkul (elite Karamja doubles TokKul) is answered
   but never asked: Fight Cave, Inferno and TzHaar-Ket-Rak
   (both reward sites) give the undoubled amount.
4. collection-log:kill-count is asked by Group Ironman
   restrictions and answered by nobody; CollectionLog keeps
   the category tally (categoryCounts) it asks for.

## Fixes

- Diary answerers also set Answered (map + typed shapes)
  whenever they answer; invalid input stays unanswered.
- Ferries emits ferries:departed {player, route, from} at
  departure; StealingArtefacts emits handed-in on a paid
  hand-in; GnomeRestaurant emits delivered on an on-time
  delivery; memoirs menu emits kharedst:teleported and the
  teleport payload gains "city" beside "destination";
  Garden of Tranquillity emits white-tree-fruit on a pick.
- Fight Cave / Inferno / Ket-Rak ask diary:tokkul before
  giving the reward.
- CollectionLog answers collection-log:kill-count from
  categoryCounts for the named category (unknown category
  leaves count at the asker's default).

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond the
boss bar, group matchmaking, shared/PvP minigame instances,
kicked/leaving removal after the leaving period and
step-down completion timing (no period duration data),
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer
(no game loop, so trouble-brewing:completed still has no
emitter), random-event completion/rewards (mime etc., so
emotes:unlock still has no asker), adminpanel:
teleport-destinations contributors (no panel asker),
chatbox-driven interfaces, in-process registries, Phase 200
engine-owned persistence limits. None live/phone-verified.
