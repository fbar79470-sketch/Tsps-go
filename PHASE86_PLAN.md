# Phase 86 — more quests batch 2 census + plan

HEAD bc7ec4e: quests 50/193, content 75/577, 6,117 tests.
Upstream read-only `~/tsps-bfd81e3/server/plugins/quests/quests`.
No deploy (Tyler VM down), no push from implementers, no verbatim
imports; transcribe data into Go tables citing upstream files.

## Picks — 10 quests, 8,905 upstream lines, 17 QP

| Quest | Lines | Prereqs / gates | Why / seams |
|---|---:|---|---|
| In Search of the Myreque | 822 | Nature Spirit (ported), 25 Agility | Myreque chain head; boat/bridge, owner-only Skeleton Hellhound, journal flags. Existing scene/spawn/attribute seams. |
| Shilo Village | 1,773 | Jungle Potion (ported), Crafting/Agility/Hitpoints checks upstream | Shilo access, high downstream value. Scene props, Nazastarool drops, completion-gated shop sales; stored-key check remains held-or-banked gap from Phase 85. |
| Heroes' Quest | 562 | Shield of Arrav, Lost City, Merlin's Crystal, Dragon Slayer I (all ported), 55 QP, Cooking/Fishing/Mining/Herblore | All prereqs now ported; current quest set provides well over 55 QP. Gang route/proofs on existing quest seams. |
| Scorpion Catcher | 486 | Barcrawl (ported); 31 Prayer to reach Thormac | Small, cage captures + battlestaff service interface. |
| The Fremennik Trials | 2,139 | skill recommendations/checks upstream | Anchor/highest unlock: Fremennik access, lyre, downstream Lunar/Isles/Exiles/etc. Seven bespoke trials, Koschei forms; no new engine system expected. |
| Murder Mystery | 611 | none | Evidence/attribute state, 3 QP, seam-clean. |
| Family Crest | 501 | 59 Magic, 40 Mining/Smithing/Crafting | Chronozon weakness via hit-modify seam; gauntlet enchant service quest-local. |
| Fight Arena | 883 | none (combat recommended) | Owner-only arena boss chain/jail; existing combat/spawn/scene seams. |
| Clock Tower | 635 | none | Cog/lever state, seam-clean filler. |
| Tribal Totem | 493 | 21 Thieving | Combination door/trapped stairs, seam-clean filler. |

Deferred: Recruitment Drive (314 headline + 1,952 support) and
Wanted! (1,585; pair them later), In Aid of the Myreque (2,427;
next Myreque step), Witch's House (1,005 reserve), huge chains.

## Batch split

1. **Batch 1 — chain heads/access (3,643 lines):** In Search of
   the Myreque, Shilo Village, Heroes' Quest, Scorpion Catcher.
2. **Batch 2 — anchor (2,139 lines):** The Fremennik Trials alone.
3. **Batch 3 — seam-clean reserves (3,123 lines):** Murder
   Mystery, Family Crest, Fight Arena, Clock Tower, Tribal Totem.

Each batch: implement TS-faithfully in
`internal/content/quests`, register metadata/start text/equipment
gates where upstream has them, tests for start gates, progression,
completion/rewards/journal and bespoke legs. Build/vet/gofmt and
targeted quest tests per batch; race `internal/content/quests`;
ONE full serialized suite at phase close, counted from log.
CGO-free build. Update PORT_STATUS at close-out: quests 50 -> 60,
content expected unchanged 75/577 unless a support piece registers
as its own content entry (flag if so).

Named-gap policy: fail closed where a supporting system is
unported (stored keys/keyring, enchanted-lyre teleport if absent,
shop/cart content), name it in code/PORT_STATUS; never invent
protocol deviations. `GATEWAY_SURVEY.md` and `caches/` untracked,
never commit.
