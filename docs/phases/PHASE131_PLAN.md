# Phase 131 — Combat Achievements slice 2 (Rewards + Fights/DerivedRules + tasks)

HEAD f3dd6cc (Phase 130 slice 1), content 213/577, 6,663 tests.
VM down, no deploy, no push (parent pushes/archives).

## Scope (upstream combatachievements/, 818 lines)

- `Rewards.CombatAchievements.js` (270): Ghommal/Laidee Gnonock
  claim dialogue (variant `combat-achievement-rewards`, tier/space
  conditions, claim on continuing past the hand-over line, lamp +
  hilt + Master lucky penny 27544), antique lamps via
  `xpreward:open` (5k/20 … 50k/70), Master-claimed thrall
  duration ×2 (`magic:thrall-duration`).
- `Fights.CombatAchievements.js` (347): per-player fight records
  from first hit either way to death (dealt hits, hits taken,
  killing blow + prayers, Defence-drain credit), rule registry
  by NPC name, summary predicates (only/onlyMelee/onlySpecials/
  onlyWeapons(Named)/damageTaken(OfType/OffPrayer)/prayedAtKill/
  loweredDefenceLast/killedByVengeance/within/solo).
- `DerivedRules.CombatAchievements.js` (80): description-derived
  rules (timed ± slayer task, no damage, only magic, protection
  prayer at kill, solo, only specials, no weapon, stab weapon);
  skipped for byEvent/ownRules monsters and kill-count tasks.
- `tasks/*.js` (121, 9 units): Barrows, GiantLairs, KQ, Giant
  Mole, Dagannoth Kings, Vorkath, Sarachnis, Scorpia, KBD —
  registered as upstream regardless of boss port state; Sarachnis/
  Scorpia read their boss plugins' NPC attributes
  (`sarachnis:ranged-twice`, `sarachnis:dealt-damage`,
  `scorpia:guardian-killed`), KBD reads dragonfire potion tier +
  protection gear. Boss-plugin CA units still land with bosses.

## Engine seam needed

`onPlayerDealtDamage` is not ported (no hook field; emit skipped
in `AddPendingHit`). Fights records dealt hits at queue time, so
add the family following the phase 26/54 precedent: game
`Hooks.OnPlayerDealtDamage` + emit in `AddPendingHit` (player
attacker, before protection-prayer read, CombatFactory.ts:932),
plugins `OnPlayerDealtDamage`/`EmitPlayerDealtDamage`, cmd/server
adapter. Also serves future boss units (Nex, Leviathan, …).

## Go shape

Extend `internal/content/combatachievements`: `rewards.go`,
`fights.go`, `derived.go`, `tasks.go`. Tick via
`api.Core().Cycle()` (test override). NPC name via cache defs
(ContentID, so transformed forms read current). Slayer check via
`slayer:on-task` struct payload. No verbatim imports; lamp table
and penny id transcribed. Content count unchanged (same entry).

## Verification

New unit tests (rewards claim/lamp/thrall, fight predicates,
derived patterns, task units, hook emit). build/vet/gofmt,
CGO-free build, race on affected packages, one full suite
counted from log. PORT_STATUS entry 126; content stays 213/577.
