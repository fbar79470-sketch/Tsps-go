# Phase 138 — Smalls batch

Tyler picked "Smalls" Dec 24. Census:
~/workspace/proactivity/next-pick-census-2026-12-22.md.
HEAD 5665225, content 215/577, quests 120/193, 6,749 tests.
Server down — no deploy. Phase 137 partial quest work
uncommitted in tree: untouched, uncommitted, not resumed.

| Item | Upstream | Go package |
|---|---|---|
| Collection Log | achievements/CollectionLog + collectionlog/, 605 lines | internal/content/collectionlog |
| Cerberus | bosses/Cerberus + cerberus/, 777 lines | internal/content/cerberus |
| Tears of Guthix minigame | minigames/TearsOfGuthix + tearsofguthix/, 863 lines | internal/content/tearsofguthix |
| Eagle transport | world/EagleTransport + eagletransport/, 430 lines | internal/content/eagletransport |

Rules: transcribe/cache-read data; no verbatim upstream
imports without Tyler approval. Workers own only their
package dir; coordinator wires cmd/server, updates
PORT_STATUS, runs build/vet/gofmt, CGO-free, race, ONE
full suite counted as actually ran, commits only phase
files, does not push.
