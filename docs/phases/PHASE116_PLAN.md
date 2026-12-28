# Phase 116 — Finish smalls

Tyler queued. HEAD 0bee472, content 175/577, quests 70/193,
6,512 tests. Close Phase 113 gaps. Data transcribed; no
verbatim imports beyond Tyler-approved tables.

## Census (upstream vs Go)

1. **BrokenItems/Perdu** (items/BrokenItems.plugin.js 18 +
   brokenitems/{Common 146, Death 69, Perdu 265} +
   data/broken-items.json 75 transcribed): NOT in Go.
   PvP-death breaking (<=20 wild broken, >20 lockable lost /
   locked mangled, killer coins), Perdu repair/lock/unlock
   via item-on-Perdu, pay inv-then-bank. Forms resolved by
   cache name scan (lowest real id, notes/placeholders
   skipped) via new smalls.SetCacheDefinitions seam.
   Ancient sceptre fee + GE price of Ancient staff: GE price
   via definition store seam if wired, else base fee (gap).
   Bob generic repair: already Barrows repair (Phase 101,
   Bob/Aneirin/Dunstan/Tindel Repair/Talk-to) — census
   only, no duplicate.
   Content 175 -> 176/577.
2. **Slayer helm recolours/boost/unlock**: recolours need
   gameval obj ids (heads, helm forms) + unlock varbits —
   resolve via CacheDefinitions GetObjId/GetVarbitId seam;
   head-on-plain-helm prompt, learn-first statement,
   disassemble returns head (Radiant none), imbue recoloured
   plain -> (i). Boost: melee 7/6, imbued ranged/magic
   23/20 accuracy+damage on task, salve/superseded queries,
   slayer:imbued-active + imbued-ranged-bonus. Needs new
   game modifier registries (accuracy x3, ranged/magic hit;
   melee hit exists). Unlock producer: varbit
   slayer_helm_unlocked read via session GetVarbit (Rewards
   interface already buys the bit) + attribute fallback.
3. **Stray dogs**: pet seq human_pickupfloor via GetSeqId;
   indoor follow pause via RegionManager.IsUnderRoof seam
   (export + smalls.SetWorldSeams); private-area mismatch
   stops follow; cat detection via cache NPC name of
   pets:current pet.
4. **Lantern equipped ids**: copy full set already
   transcribed in slayertower/lightsource.go (Kandarin
   13137-40, bruma 20720/21, abyssal 26824-49).
5. **Neitiznot Olaf**: jaw-on-Olaf plays transcript variant
   after-the-fremennik-trials exact + select from "You show
   the Basilisk Jaw to Olaf." step (npc-dialogue:start seam
   exists); show-box on that message step; learn on action
   step (already). Fallback direct learn only if transcript
   unhandled (NoCache).
6. **Splitbark helm fee**: verified 6,000 coins (OSRS Wiki
   Splitbark helm: 2 bark + 2 fine cloth + 6,000 coins to
   Wizard Jalarast). Comment updated, no behaviour change.
