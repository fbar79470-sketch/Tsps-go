# Phase 109 — Treasure Trails / clue scrolls

Upstream `plugins/treasuretrails/` 30 files, 4,047 lines, five
plugin values: BeginnerTreasureTrails (no members flag),
CasketRewardScreen, ClueCapacity, RewardCaskets (members),
TreasureTrails (members). One Go package
`internal/content/treasuretrails`, five plugin values.
Content 153 -> 158/577 if all five land.

## Census

- Catalogue (211) + beginner Data (70): steps are Jagex's
  clue-helper cache DB rows (`cluehelper_clue_*` families:
  anagram/cipher/coordinate/cryptic/emote/fairyring/hotcold/
  map/music/skillchallenge + falobard songs + skillchallenge
  tasks), targets (`cluehelper_target_*`: npc/loc/key/kill/
  coord/none), outfits (`wearpos_*`, item-group param 258,
  blank-object empty slot), challenge questions, combat
  encounters, puzzle/light boxes. Go cache facade HAS the DB
  surface (`GetDbTableId/Rows/Column(s)`, `GetDbRow(Name)`,
  gameval id/name lookups, Obj/Npc/Loc types with Params and
  Transforms), so steps load from the installed cache at
  runtime exactly as upstream — no step transcription.
  NoCache (defs nil): catalogues empty; clue reads/caskets
  fail closed with a message, capacity still counts by item
  name table transcribed below.
- Runtime (752): per-tier trail state in item meta
  `treasure-trails:<tier>` {version,token,revision,completed,
  length,row,+step progress}; fresh scroll starts a random
  rollable step; lengths easy 2-4, medium 3-5, hard 4-6,
  elite 5-7, master 6-8 (trail-length event may clamp);
  read (text interface / map interface / anagram-cipher-
  fairyring-music wrappers / coordinate words), Check steps;
  talk (anagram/cryptic/cipher/music NPC targets, transcript
  lines via npc-dialogue:start exact+select, challenge-scroll
  hand-out + answer prompt, puzzle/light hand-out + solved
  hand-back, Uri emote hand-over with refusal/standard
  variants); search (loc/key targets, key drop via
  npc-drops:add, locked message); dig (map/cryptic/coordinate/
  fairyring coord targets, encounter summon + defeated gate,
  tier dig message); emote (radius 3, outfit/group/empty-slot,
  double-agent encounter on hard+, Uri spawn, medium second
  emote); music (audio:play-song track, radius 5); kill steps
  (next clue/casket drops at NPC, red message); rollable
  filter (kill NPC spawned — npc-spawns.json equivalent is
  NOT in Go: see residuals; Sherlock task supported; master
  three-part parts >= 3; hot/cold never rolled); completed
  counts + collection varbits + Uri-transform unlock at 300
  hard; category-count; last-read current-step.
- Beginner Runtime (324): length 1/2/3 at 10/45/45%, anagram/
  npc/charlie/hotcold(R reldo)/map/emote steps, Charlie tasks
  (8 items), strange device Feel (temperature bands, sounds,
  previous-distance), dig map exact / hotcold <=4, Uri,
  Explore emote gate at 600, count varbit, close button.
- Caskets (251) + beginner Rewards (139) + Rolls (79):
  reward tables are exporter JSON outside the plugin dir:
  `data/definitions/clue-caskets.json` (321K, easy-master;
  SHA-256 87d26369d2408d11b19cb4bace5c741d628ac3283d29bcc2f6cc80b4df560c29)
  and `reward-caskets.json` beginner section (SHA-256
  4bf2d9f7d11432258623ee4c2080a55dd9753aa6e674d21cb4520298e2e2903b).
  Tyler approved data imports generally 2026-12-17; both are
  embedded verbatim under `data/` with hashes recorded here
  and in code. Rolls: weighted entries (joint items),
  tertiaries, Entrana filter (beginner refuses outright),
  unique multiplier via drops:chance, casket-rolls clamp,
  milestone items (scroll cases via capacity, other items
  re-obtainable), clue tertiary capacity/box conversion,
  pet split via pets:definitions/award, Mimic roll via
  treasure-trails:mimic-casket (no Go answerer yet — event
  emitted, unanswered = ordinary casket, as upstream with
  Mimic plugin absent), reward screen (interface from cache
  `trail_rewardscreen`, inventory 141, script 1065), worth
  message, collection-log:obtain, casket-opened.
  Beginner uniques gated on account age (restrictions in
  table; CreationDateMillis).
- CasketRewardScreen (59): pending rewards attribute,
  settle on interface 73 close + login, forceAdd overflow.
- Capacity (312) + beginner Capacity (96) + Vessels (63):
  per-tier capacity 1 pre-X-Marks, else 2 + minor/major/
  mimic cases (scroll-boxes event may override); counts
  clue/box/bottle/nest/geode across inventory+bank by name
  form; can-receive / clue-item / capacity / missed-clue
  (warning varbits 10693-95/10723-25) / npc-drops:roll
  filter+box conversion / ground-items take+taken /
  open scroll box (active-clue refusal incl. grave/retrieval
  queries) / open vessels (nest/bottle/geode, bird nest on
  members) / open cases + varbit sync + milestone-rewards
  answerer; Arthur vessel-drop toggle (conditions 4LpQvD/
  6VYtZ4, vessel-chance). Existing Go producers
  (woodcutting/fishing/mining clue vessels) emit fragmented
  payload struct types: answered by reflection over fields.
- Stash (186): build (Construction level/planks/nails/saw/
  hammer/gold leaf master, XP, anim, varbit), deposit
  (outfit from inventory, equipped if varbit 17938, preset/
  untradeable refusal), withdraw, bank-pin guard, login
  varbit restore, stashes list event.
- Puzzle (143): 5x5 sliding, 101-slide scramble, board kept
  per player+step, enum 1864 pieces, trail_slidepuzzle +
  trail_puzzleinv, solved/already messages, sliding-puzzle:
  opened claim. Light (98): 8 random masks density .35,
  unlit bits in meta, trail_lights varp, buttons.
- Skills (163) + skill-challenges.json (53, SHA-256
  892059c93d310ea1b3d14d17cbb8b0a6ad0f6592db7b7bfb1f9135ccf133bcdc;
  transcribed to Go literals with item/npc ids resolved from
  upstream Item/NpcIdentifiers, prayer 25): Sherlock hand-out
  (elite scroll / master clue is task), task choice by stat
  requirements (client-id skill mapping), event matching
  (match/worn/area), done message.
- Falo (101): song pick/again, Fremennik Trials gate, item-
  on-NPC answer (list or group 258, noted refused), messages.
- HotCold (152): Jorral device hand-out (Making History
  gate), aim at master hotcold target, Feel (temperature +
  3-8 damage + hurts), dig 9x9 summon/defeated, cools.
- Parts (245) + master-parts.json (20, SHA-256
  4e929abd79710122558e1c0a4d03ab4be929fc517ecde876f34231dc9d47642d;
  transcribed): three cryptic parts, torn part items,
  conditions (bonuses/outfit/notWorn/wornAny/requirement
  event), talk/loc(Juna)/dig hand-overs, combine/inspect.
- Watson (116): four lower clues in, master clue/box out,
  Check, varbits, multi-chatbox prompt, master-clue joke.
- Dialogue (159): transcript capture + lines/speech/message/
  branch extraction, player-name fill, play/hand-over/item
  box/mesbox chains.
- map-interfaces.json (34, SHA-256
  833222615230491f5baedfa5bf60ff14e0d26da557ec5d2bd6f0ff03e0130e9a;
  transcribed): map step -> interface gameval name.

## Scope decision

The runtime is tier-generic upstream, so the coherent slice
is the full port: all six tiers, all step families above,
caskets, capacity, vessels. Named residuals only where a Go
seam is absent (each fail-closed or event-unanswered, never
silently half-wired):

- Kill-step rollable filter needs the world spawn set
  (upstream npc-spawns.json + 3 named spawns). Go has no
  spawn-id registry seam for content; steps whose kill NPC
  may be unspawned stay rollable (deviation, named) unless a
  seam is found during implementation.
- Mimic / pets:award answerers do not exist in Go yet;
  events emitted with upstream payloads, unanswered behaves
  as upstream without those plugins.
- Members-world flag via SetMembersWorld (guilds/shantaypass
  precedent) for capacity/vessel/casket gates; plugin
  Members flags still gate TreasureTrails/RewardCaskets.
- Free-tile choice for Uri/encounters: region blocked/
  canMovestart seam checked during implementation; fallback
  is the four neighbours in upstream order without the
  collision check (named if so).

## Verification

gofmt, build, vet, CGO_ENABLED=0 build, race on the new
package, ONE full serialized suite to
~/workspace/phase109-tests.log. Commit locally, no push,
no deploy (VM down).
