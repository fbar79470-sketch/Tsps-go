# Phase 201 — Gap-fixing batch (2027-01-01)

HEAD cd515fa (Phase 200, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS.md inert/named-gap paragraphs
(Phases 185-200), docs/SEAMS.md known limits, and per-file
"Named gaps" headers (76 files under internal/). The
highest-impact class is not the encounter-core long tail
(private instances, HUDs, exact rotations — each needs its
own instance/HUD seam work) but unanswered asks whose
answerer has since landed as a core and never wired the
seam, plus asks that bypass a live engine gate:

1. `league:profile` — LeagueMode landed Phase 199 but
   answers only `league:points`. DevilsElement (187),
   NaturesRecurve/VsHelm/KingsBarrage/DrygoreBlowpipe
   (190) and FangOfTheHound (191) stay inert on league
   characters.
2. `toa:in-tombs` — TombsOfAmascut landed Phase 199;
   Keris (189, key `inside`) and Tumeken's shadow (193,
   key `inTombs`) ask, nobody answers, so the in-tombs
   bonuses never fire inside the raid core.
3. `colosseum:has-rank` — Colosseum landed Phase 198 with
   best-Glory/title tracking; jewellery box, jewellery
   destinations and respawn points ask for Hero/Challenger
   and always read false.
4. `account:chat-icon` — StaffCrowns asks; Ironman landed
   Phase 194 with modes but never answers, so ironman
   chat icons never show.
5. Servant banking emits custom `bank:can-bank` /
   `bank:can-bank-item` nobody answers, bypassing the
   live hub can-bank/can-bank-item gates (BankPin).
6. `GameUpdate:shutdown-due` (193) has no consumer:
   countdown reaches zero and nothing shuts down.
7. EscapeCrystal `escape-crystal:settings/-claimed`
   (191) unanswered: auto-afk/ring settings read defaults
   forever and raids never claim the crystal.

## Fixes

- LeagueMode answers `league:profile` (league 6 on the
  league profile, nil otherwise; points/regions/relics
  alongside).
- TombsOfAmascut answers `toa:in-tombs` from the raid
  core's inside flag, both payload keys.
- Colosseum answers `colosseum:has-rank` from best Glory
  (rank thresholds shared with the title table).
- Ironman answers `account:chat-icon` by mode and emits
  `account:refresh-chat-icons` on mode change.
- Construction servants ask the hub gates
  (EmitCanBank/EmitCanBankItem) instead of dead custom
  events.
- cmd/server consumes GameUpdate shutdown-due through a
  smallbatch hook and runs the graceful shutdown path.
- EscapeCrystal owns persisted settings (command-driven,
  chatbox precedent) and answers settings/claimed
  (claimed while inside Theatre of Blood).

## Remaining (named, not hidden)

Encounter/minigame cores still lack private instances,
HUDs/scoreboards, exact rotations/hazard scripts and
group matchmaking; league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing have no
producer data to answer from; book:open has no exported
book-viewer seam; chatbox-driven interfaces, in-process
registries and the Phase 200 engine-owned persistence
limits stand. None live/phone-verified.
