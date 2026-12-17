# Phase 92 — Quest Cape (census)

Tyler picked 2026-12-17. HEAD 30fdfdd (content 127/577, quests
68/193, 6,301 tests). VM down: no deploy; parent pushes/archives.
Usage 80% weekly: small phase, one full suite at the end.

## Upstream census (read-only ~/tsps-bfd81e3)

- `server/plugins/quests/QuestCape.plugin.js` — 10 lines: name
  QuestCape, members: true, attach only.
- `server/plugins/quests/QuestCape.QuestCape.js` — 210 lines:
  - Eligibility `allQuestsComplete`: cache DB table 0 rows with
    type 0, no parent (column 21), questpoints_override (17) > 0
    or has_subquests (22) = 1, name from column 1; canonical-name
    match (strip leading/trailing article, lowercase, strip
    non-alphanumerics, perliousmoons -> perilousmoons) against
    every registered quest, exact count equality, duplicates or
    missing fail closed; each required quest asked via
    `quest:is-complete`.
  - Seller: Wise Old Man Talk-to, only claims when eligible
    (else falls through to his normal dialogue); prompt, then
    buy re-checks eligibility, 99,000 coins, two free slots
    counting the freed coin slot; gives cape 9813 + hood 9814.
  - Trim/Untrim item options (9813 <-> 13068): gated on
    `diary:all-complete`, allowed even when quests incomplete.
  - Teleport item option: Legends' Guild gate (2727, 3349, 0),
    checkReqs + confirm + NORMAL teleport; eligibility-gated.
  - Equip gate + login removal of an unearned worn cape
    (unequip, else bank, else destroy; ultimate ironman never
    banks), both skipped when pluginConfig
    `quests:equipment-requirements` is false or player is a bot.
  - `quest:completed` -> claim message when catalogue complete.
  - `quest-cape:can-use` answerer (the Emotes skillcape-emote
    gate; sequence 4945/graphic 816 already in Go Emotes).
- `server/docs/quest-cape.md` — 17 lines: gate stays closed
  until every cache quest is implemented.
- `server/tests/quest-cape.test.cjs` — 268 lines: eligibility
  fail-closed, purchase + freed coin slot, trim by diary, cape
  use query, invalid-cape bank/destroy/ultimate, emote gate,
  config/bot bypass.

## Cache verification (rev 242, this phase)

DB table 0 columns: 1 sortname, 4 type, 17 questpoints_override,
21 parent_quest, 22 has_subquests — matches upstream's raw
indices. Required catalogue = 187 quests; Go registers 68, so
the gate is closed in real play exactly as upstream documents
until the remaining quests land. No verbatim imports; ids
9813/9814/13068 transcribed from ItemIdentifiers.

## Go seams (all existing)

- quests package: runtime registry + IsComplete, cache quest
  table metadata (needs has_subquests column added), equipment
  gate config constant, quest:completed emit.
- achievementdiaries: diary:all-complete answerer (map payload),
  Emotes quest-cape:can-use emit (map payload).
- plugins: OnNpcInteraction, OnItemActionNamed, OnCanEquip,
  OnPlayerLogin, SendMultiChatboxPrompt, GetPluginConfig.
- game: CheckTeleportReqs/ConfirmTeleport/Teleport (skillcapes
  Common.teleport shape), containers, CapeSlot.
- listeners.Unequip (already imported by quests/misthalin.go).

## Plan

One plugin value QuestCape (members) in internal/content/quests
(questcape.go), registered beside Quests; metadata gains
HasSubquests. Content 127 -> 128/577. Tests mirror upstream
test file. Gaps named in file header: catalogue incomplete
(187 vs 68, fail-closed by design), worn-option label path
(same as SkillCapes), Ironman unported (attribute never set).
