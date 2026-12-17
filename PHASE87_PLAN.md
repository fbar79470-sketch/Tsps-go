# Phase 87 — more quests batch 3 census + plan

HEAD b7834a0: quests 60/193, content 75/577, 6,131 tests.
Upstream read-only `~/tsps-bfd81e3/server/plugins/quests`.
No deploy (VM down), no push from implementers, no verbatim
imports; transcribe data into Go tables citing upstream files.

## Picks — 8 quests, ~10,721 upstream lines

| Quest | Lines | Prereqs / gates | Why / seams |
|---|---:|---|---|
| In Aid of the Myreque | 2,427 | In Search of the Myreque (ported) | Myreque chain next step; Burgh de Rott rebuild, bank/shop unlock value. Existing scene/attribute seams. |
| Recruitment Drive | 314 + 1,952 support (`recruitmentdrive/`) | 12 QP class gates upstream | Temple Knight chain head; puzzle rooms (Cheevers/Course/Hynn/Kuam/Ren/Spishyus/Table/Tinley). |
| The Lost Tribe | 1,455 | Rune Mysteries, Goblin Diplomacy (ported) | Wanted! prereq; Dorgeshuun access value. |
| Wanted! | 1,585 | 32 QP, Lost Tribe, Recruitment Drive, Priest in Peril (ported) | Temple Knight chain; completes the pair deferred in Phase 86. |
| Witch's House | 1,005 | none | Seam-clean reserve from Phase 86; mouse/toy state. |
| Holy Grail | 728 | Merlin's Crystal (ported) | Camelot chain; seam-clean. |
| Sea Slug | 632 | 30 Firemaking upstream | Seam-clean filler. |
| Rag and Bone Man I | 623 | none | Bone wish-list; shares varp with part II (deferred). |

Deferred: Rag and Bone Man II, huge chains (DT2/SOTE/RFD/Sins),
fairy ring arc, diaries batch 2, Duel Arena, PlayerBots.

## Batch split

1. **Batch 1 — Myreque + Temple Knight heads:** In Aid of the
   Myreque, Recruitment Drive (+ support rooms).
2. **Batch 2 — Wanted! chain:** The Lost Tribe, Wanted!.
3. **Batch 3 — seam-clean reserves:** Witch's House, Holy
   Grail, Sea Slug, Rag and Bone Man I.

Each batch: implement TS-faithfully in
`internal/content/quests`, register in quests.go (count text +
register calls), metadata/start text/equipment gates where
upstream has them, tests for start gates, progression,
completion/rewards/journal and bespoke legs (new
`phase87batch<N>_test.go` or per-quest tests). Build/vet/gofmt
and targeted quest tests per batch; race
`internal/content/quests` at close; ONE full serialized suite
at phase close counted from log; CGO-free build. Update
PORT_STATUS at close-out: quests 60 -> 68, content expected
unchanged 75/577 unless a support piece registers as its own
content entry (flag if so).

Named-gap policy: fail closed where a supporting system is
unported, name it in code/PORT_STATUS; never invent protocol
deviations. `GATEWAY_SURVEY.md` and `caches/` untracked,
never commit.
