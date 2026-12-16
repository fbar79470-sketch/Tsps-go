# Phase 82 — Lost City

HEAD 7621bc1 (Phase 81 MM chain, content 73/577, quests
28/193, 6,059 tests). Tyler VM down: no deploy, local
commits only, no push. GATEWAY_SURVEY.md + caches/
untracked, never committed.

## Census (upstream read-only ~/tsps-bfd81e3, read in full)

- quests/quests/LostCity.Quest.js 511 lines: adventurers
  1157-1160, Shamus 1162, tree spirit 1163, cave monk
  1164, tool leprechauns; varp 147 stages 1..6; journal;
  31 Crafting / 36 Woodcutting requirement prose condition;
  leprechaun tree 2409 chop spawns Shamus (owner-only,
  3139,3211); dramen tree 1292 chop spawns spirit
  (2860,9737) then woodcutting:chop branch 771;
  knife+branch -> staff 772; shed door 2406 wielded staff
  -> step to 3202,3169, 1-tick task, custom teleport
  (startTick 3, anim 3265 delay 30, end 3266, graphic
  569, sound 1098) to Zanaris 2452,4473, complete on
  arrival; cave monk descent action + ladder 2408 at
  2820,3374 claim -> 2822,9774; reward 3 QP, 1,500
  Woodcutting + 1,500 Crafting XP, scroll staff, access
  lines. Words from imported "Lost City" / "Warrior
  (Lost City)" / "Cave monk" transcript pages.
- npcs/Entrana.plugin.js 123 + data/entrana-items.json
  4,510 B (SHA-256 e46321df...178e8): ferry monks
  1165-1170, item search (allowed/forbidden/supply name
  lists, forbidden ids, wearPos exceptions, bonus-param
  check, looting bag/tackle box via storage:contents,
  impling jars, noted exempt), board 2834,3331,1 /
  return 3048,3231,1, entrana:check-items answerer.
  Quest route needs it; lands as its own content entry.
  Lists transcribed into Go, no verbatim import.
- quests/data/quest-equipment.json Lost City row:
  dragon longsword 1305 + dragon dagger 1215/1231/
  5680/5698 behind lost_city (Equipment.Quests gate
  already in Go; row arrives with the quest per Phase 81
  note). Cosmic runes: runecrafting altar gate already
  reads quest state generically — verify, name gap if
  not.

## Seam census (Go, checked)
Present: quest runtime + transcript variant/condition/
hook/action events, startTranscript, SpawnNpc+SetOwnerOnly
+RemoveNpc, npc death, item-on-item, ladders:climb claim,
woodcutting:chop/success payloads (dramen tree row in
woodcutting tables), can-equip gate, item name/bonus/
slot/noted sources, task manager, Teleport handler.
Missing, to build:
1. Custom teleport type row (Zanaris shed) in
   teleport_type.go table.
2. Object claim precedence: woodcutting named handler
   would claim dramen tree / doors claim shed door before
   quest generic handler depending on load order — use
   OnBeforeObjectInteraction for the three quest objects
   (TS intent: quest owns them).
3. storage:contents answerers (looting bag/tackle box)
   unported in Go: Entrana refuses uninspectable
   containers, exactly TS when owner absent.
4. Entrana plugin registration + pluginwiring import;
   content 73 -> 74/577 (Entrana), quests 28 -> 29/193.

## Tests
Start hook + variant windows + low-skill condition;
Shamus spawn/dialogue advance; spirit spawn/death;
branch chop + staff craft gates; shed door refusals +
teleport/complete/reward; cave monk + ladder; Entrana
search reasons/board/return; equip gate rows. Full
serialized suite, race affected, AgentMcp live sample
if feasible. PORT_STATUS paragraph + recount.
