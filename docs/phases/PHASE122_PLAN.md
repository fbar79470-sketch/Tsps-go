# Phase 122 — Areas batch 3

Tyler: port all areas. HEAD 9b15e27 (content 197/577,
quests 70/193). Medium batch from PHASE121_PLAN.md
remaining 15. All members:true upstream. Data transcribed
to Go literals; no verbatim import (dorgesh-kaan-lamps,
werewolf-skullball, fossil-storage JSON included).
Identifier ids transcribed from upstream
elvarg/util/{Npc,Object,Item}Identifiers.ts; gamevals
resolve through cache definitions, fail-closed absent.

- CatacombsOfKourend 272: King Rada statue Investigate
  (kneel/hinges/fade to 1666,10050) + Read scroll 625,
  vine ladder back up, four corner vines opening saved
  surface exits (cata_hole1-4 varbits, login resync),
  Giants' Den loc-teleport arrival opens its passage,
  Enter on opened holes/passages, prayer:bone-restore
  inside catacombs bounds.
- ColossalWyrmAgility 272: termite marker spawn on
  agility:lap (~35%), scoop on agility:obstacle
  (11-14 basic / 16-21 advanced, 80% 22-38 blessed
  bone shards, agility:course-item/find-taken), marker
  persisted + login varbit, Worm Tongue omnishop open
  (Shop + dialogue open_shop), describe texts, graceful
  kit purchase swaps six plain pieces for Varlamore.
- DorgeshKaanLamps 206 + data 66: 64 lamps, ten broken
  per player (persisted), six city part areas syncing
  dorgesh_light_bulb_all bits, Fix / light-orb-on-lamp
  at 52 Firemaking+Crafting, 500 XP each, batch-50
  2,500 XP, another lamp breaks.
- MorUiRek 230 + Names 36: cave exit to volcano,
  hot vent doors (fire-cape access gate, ignore-clipping
  2-tile pass), TzHaar caste title fill in dialogue
  lines/menus, caste + guard conditions, cape shown
  step / cape-on-guard grants access (persisted),
  mor-ul-rek:grant-access.
- WerewolfAgility 250: Charos trapdoor open/close,
  guard welcome/refusal, ladders:climb claims down/up,
  stick removed on ladder/logout, Agility Boss throws
  stick on first stepping stone (projectile + ground
  stick after 5 ticks), trainer overhead lines on
  obstacle-start, Talk-To variants by ring.
- WerewolfSkullball 308 + data: boss dialogue actions
  spawn/new ball (25 Agility) / give up, ball NPC from
  spawnholes with hint arrow, Tap/Kick/Shoot 1/4/9
  tiles rolling a tile a tick with wall bounce, ten
  goals in order + first again, timer from first goal,
  750 XP under 4 min less 8 per 3s over, scoreboard
  interface, Show-Goal hint, trainer goal lines,
  arena leave/logout removes ball.
- PortPhasmatysBarrier 344: energy barrier Pass /
  Pay-toll(2-Ecto), bedsheet refusal, free after
  Ghosts Ahoy stage 7 / complete, entering toll 2
  ecto-tokens (exit free), ghostspeak requirement,
  guard variants/conditions, guard pay step crosses,
  after-quest wave-through, face-then-walk crossing.
- FossilStorage 330 + data: crate interface open
  (bank-pin guard), deposit/withdraw 1/5/10/All/X +
  Deposit/Withdraw All, 30 fossil types cap 510 each
  persisted + varbits, fossil-on-crate, bench build
  (5 planks/nails/hammer, 5 Construction, 100 XP),
  fossil-on-bench cleaning with archaeology kit,
  one per 6 ticks, login varbit sync.

Content 197 -> 205/577 expected.

Remaining after batch (7): DeathsOffice 1567,
FeroxEnclave 692, FossilIslandUnderwater 736,
MotherlodeMine 1203, RevenantCaves 410, Wilderness
remainder, WildernessObelisks 416.
