# Phase 97 — Stronghold of Security full

Tyler queued 2026-12-17. HEAD a8e456a, content 130/577, 6,346 tests.
Usage 84%: one full suite, no reruns.

## Census (upstream, read-only)

`server/plugins/areas/strongholdofsecurity/`: plugin 32, Data 52,
Dialogues 51, Doors 157, Rewards 129, Sceptre 295, Travel 144
(landed Phase 95 in `internal/content/shortcuts`), plus
`areas/data/stronghold-of-security.json` 747 lines — transcribed
into Go tables (floors/rewards/boots/sceptre literals; 33 security
questions generated to Go literals by script, round-trip counted),
no verbatim JSON import. SHA-256 of source JSON recorded in
stronghold_questions.go header.

## Port (extend shortcuts package; SoS completes => content +1)

- Doors: paired-door gap logic (partner = nearest same-name type-0
  same-axis door within 4 along passage axis, via registry seam
  installed in cmd/server), leaving gap asks a random question
  unless last-answered door or all 4 floors claimed; any answer
  passes. Pass: busy varbit 12393, drag anim 4282, sound 2858,
  move next tick (same tick after question), appear 4283 + unbusy
  tick after. Door chat = NpcDialogue head/speaker (door_chathead
  4281 has no Go expression seam — named gap), multi prompt.
  Claimed via OnBeforeObjectInteraction (generic Doors registers
  first, Phase 95 ladders precedent).
- Rewards: Gift of Peace 2,000 / Grain of Plenty 3,000 / Box of
  Health 5,000 + full stat restore; opening statement, inventory
  space check at claim, claim sets sos.claimed + emote varbit
  2309-2312, jingle, congratulations. Cradle of Life: statements,
  double-item boxes, CreationMenu mode 23 boots (fancy 9005 /
  fighting 9006 / fancier 28672), repeatable, first claim unlocks
  Stamp Foot. Login restores emote varbits.
- Sceptre: pieces 9007/9008/9010/9011 combine to 9009/9012/9013
  with item boxes; Invoke teleport to surface (3081,3421),
  Wilderness limit 20, charge spent on arrival, diary:task
  varrock teleport-to-barbarian-village-with-a-skull-scept;
  Divine charges message. Charges 10 + 4/Varrock tier
  (diary:is-complete), shared pool as charges-spent attribute;
  unimbued crumbles at 0 (worn/inventory), pool refills.
  Solztun imbue: transcript conditions/actions by step id,
  item-on-npc variant emit, converts carried/worn/banked
  sceptres to 21276, varbit 5638, login restore. Imbued recharge
  by pieces (3/5/3/3 +1/tier per part) and bone fragments 25139;
  chisel 1755 breaks pieces/combined into fragments.

## Gaps (named)

- Door chathead animation 4281: Go NpcDialogue expression seam
  has no door expression; head/name/text faithful.
- Partner lookup needs registry+name seams; without them doors
  pass without questions (fail-open travel, never stuck).
- Solztun transcript itself is npc-dialogues data (already
  imported); conditions/actions only here.

## Verify

build/vet/gofmt, CGO-free, race shortcuts, ONE full serialized
suite counted from log. Commit local, no push/deploy (VM down).
