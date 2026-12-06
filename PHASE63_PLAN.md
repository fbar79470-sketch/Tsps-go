# Phase 63: Arceuus — plan

Status: COMPLETE (2026-12-05). Working base: `4a90345` (Phase 62 Sailing, 6,411 tests).
Grounded in `PORT_STATUS.md` (gaps 14, 29, 34), `PHASE51_PLAN.md` §2.4 (the
Arceuus survey), the post-Sailing queue packet §1, and the upstream TS tree at
`~/tsps-bfd81e3` (read-only). This phase finishes Tyler's 2026-11-21
instruction "fully add magic and all it's spells": Arceuus is the last Magic
piece. Content rows 41 (Arceuus) and 42 (Reanimation) of 577.

## 1. Grounding

### 1.1 Upstream units

| Unit | Lines | Go destination |
|---|---:|---|
| `ArceuusSpells.ts` (self-casts + teleports) | 453 | `internal/content/arceuus/` + engine teleport table |
| `ArceuusItemSpells.ts` (4 reanimations) | 89 | `internal/content/arceuus/reanimation.go` |
| `ArceuusOfferings.ts` (bone/ash tables) | 80 | `internal/content/arceuus/offerings.go` |
| `ArceuusThralls.ts` (thrall system) | 110 | `internal/game/combat_thralls.go` |
| `ArceuusUtilities.ts` (mark/corruption/death charge/ward helpers) | 39 | `internal/content/arceuus/utilities.go` |
| `CombatSpells.ts:1475-1609` (grasps, demonbanes, Dark Lure, target-cast Mark/corruption) | ~135 | `internal/game/combat_spells_arceuus.go` |
| `server/plugins/skills/Reanimation.plugin.js` (Prayer XP + Zealot's robes) | 63 | `internal/content/arceuus/reanimation.go` |
| `server/plugins/combat/ArceuusQuestLock.plugin.js` (A Kingdom Divided lock) | 63 | `internal/content/arceuus/questlock.go` |

42 spells: 10 combat (3 grasps, 3 demonbanes, Dark Lure, target-cast Mark of
Darkness, Lesser Corruption, Greater Corruption), 19 self-cast (Ward of
Arceuus, Mark of Darkness, Lesser/Greater Corruption, Demonic/Sinister
Offering, Death Charge, Degrime, Shadow Veil, Vile Vigour, 9 Resurrect
thralls), 12 teleports, 4 reanimations. Per PHASE51_PLAN §2.4 the self-cast
Mark/Lesser/Greater are canonical; the combat-target versions
(`CombatSpells.ts:1547-1591`) are duplicates with different semantics and are
**not** ported (documented residual, §6).

Rune ids: air 556, earth 557, fire 554, water 555, mind 558, body 559, death
560, nature 561, chaos 562, law 563, cosmic 564, blood 565, soul 566, wrath
21880. Purging staffs: 29594, 29595. Book of the dead: 25818.

### 1.2 Self-cast spells (`ArceuusSpells.ts:152-230`, ArceuusSelfSpell.cast)

Cast order: handleSpell pre-checks (remains/herbs/run-energy) → cooldown
check (attribute expiry > cycle → message, handled) → `blocked` check →
canCast check → canCast pay → animation/graphic/message → effect → Magic XP. Cooldowns are attribute timestamps; durations in ms become
ticks via the spellBase /600 rule. All Arceuus spells are members (TS
Spell.ts:78: non-Normal books are members-only).

| Spell | id | lvl | XP | Runes | Cooldown | Notes |
|---|---:|---:|---:|---|---|---|
| Ward of Arceuus | 20763 | 73 | 83 | soul×4, nature×2, cosmic | 30s | graphic 1851; `arceuus:ward-until` = cycle + current Magic level. Effects: demon NPC damage −floor(dmg/10) (CombatFactory.ts:252-255); grasp bind on warded player = 1 tick. |
| Mark of Darkness | 20392 | 59 | 70 | soul, cosmic | — | graphic 1852; ticks = base Magic ×3 (×5 more with purging staff, ×15 total: TS `magic*3*(purging?5:1)`); token-guarded 1-tick task (not keyed to player): 10-tick warning "Your Mark of Darkness is about to run out.", expiry graphic 1886 + "Your Mark of Darkness has faded away." Cast message has no trailing period. |
| Lesser Corruption | 10511 | 64 | 75 | death, soul×2 | 30s shared | graphic 1877; primes 6 drains. |
| Greater Corruption | 20762 | 85 | 95 | blood, soul×3 | 30s shared | graphic 1878; primes 12 drains. Shared cooldown attr `arceuus:corruption-cooldown`, message "You can only cast corruption spells every 30 seconds." `primeCorruption` stamps `arceuus:corruption` + `arceuus:corruption-marked` (has Mark at cast time). |
| Demonic Offering | 15346 | 84 | 175 | soul, wrath | 5.4s shared | anim 8975, graphic 1871; ashes (ArceuusOfferings.demonic reads ASH_XP). |
| Sinister Offering | 8796 | 92 | 180 | blood, wrath | 5.4s shared | graphic 1872; bones (ArceuusOfferings.sinister reads BONE_XP). Shared cooldown `arceuus:offering-until` (9 ticks), no message. Up to 3 items; XP = table×3; Prayer restored 2 for ourg/dagannoth/hydra/superior dragon bones + infernal ashes, else 1, capped at max Prayer. Sinister pre-rune refusal: max Prayer <70 with only superior dragon bones → "You require a Prayer level of 70 to do that."; superior bones excluded from the offering when Prayer <70. No remains → "You do not have any suitable remains in your inventory." |
| Death Charge | 15309 | 80 | 90 | death, blood, soul | 60s | graphic 1854; `arceuus:death-charge-until` = cycle+100; varbits `arceuus_death_charge_cooldown`/`arceuus_death_charge_active`; highlighted messages via `@mes_hl_pur@` tags (Go chat resolves them, protocol/chat.go:127-147); sounds 5034/5056. 100-tick task: cooldown varbit→0; if spent (until null) stop; else expire with faded message + sound. `useDeathCharge` on NPC death (lastDamager): charge present, footprint distance ≤16, ticksSinceAttackedByPlayer >10 → +15 special % (cap 100), graphic 1855, restored message. Cooldown message: "You already have a Death Charge pending on you." if charged, else "You can only cast Death Charge every 60 seconds." |
| Degrime | 15345 | 70 | 83 | earth×4, nature×2 | — | anim 8980, graphic 1885; via `herblore:clean` event + `skills:level-boost` (HERBLORE); eligible if current Herblore + max(0,boost) ≥ clean level; cleans ALL eligible grimy herbs in place; Herblore XP = sum(xp/2). None eligible → "You don't have any grimy herbs to clean." (TS wording is a guess; port as-is). |
| Shadow Veil | 15344 | 47 | 58 | earth×5, fire×5, cosmic×5 | 30s | anim 8979, graphic 1881; `arceuus:shadow-veil-until` = cycle + base Magic level. Consumer: Thieving (gap 34(h) closes when the attribute is set). |
| Vile Vigour | 15304 | 66 | 76 | soul, air×3 | 10.2s | anim 8978, graphic 1876; spent = min(current Prayer, 100−runEnergy); Prayer −spent, runEnergy += spent (cap 100). Pre-checks: runEnergy ≥100 → "You're already at maximum run energy."; Prayer ≤0 → "You don't have enough prayer points to cast that spell." (TS-guessed wordings, port as-is). |
| Resurrect thralls ×9 | 25506–25514 | 38/57/76 | 55/70/88 | lesser mind×5+air×10+cosmic; superior death×5+earth×10+cosmic; greater blood×5+fire×10+cosmic | 10s shared (`arceuus:thrall-until`) | NPC ids ghost 10878-80, skeleton 10881-83, zombie 10884-86. Prayer cost 2/4/6, maxHit 1/2/3, attack distance 6 (ghost/skeleton) / 1 (zombie). Shared cast delay. Anim 8973; cast graphics 1873/1874/1875; impact 1903/1904/1905; rise anims 13683/13684/13685. Gates: PvP combat (target or attacker is a player) → "You cannot summon a Thrall during PvP combat."; Book of the dead equipped + Prayer ≥ cost → "You need the Book of the dead and enough Prayer points to summon that Thrall." |

Corruption application (`applyCorruption`, called from PendingHit when the hit
is accurate and both combatants are players, PendingHit.ts:447,509):
validTarget = registered && HP>0 && !hasWard; clears primed state; 50%
chance (certain if marked); graphic 1879 (lesser) / 1880 (greater); drains
[1,2,3] / [2,4,6] Prayer every 10 ticks (5 if marked); the drain task checks
validTarget each tick and stops when invalid.

Offerings tables (ArceuusOfferings.ts:9-18, transcribed with line citations;
item ids resolved from the ItemIds enum via cache/gamevals at transcription):
BONE_XP — bones 4.5, wolf 4.5, monkey 5, bat 5.3, big 15, jogre 15, wyrmling
21, zogre 22.5, shaikahan 25, babydragon 30, wyrm 50, strykewyrm 60, dragon
72, wyvern 72 (6812), drake 80, fayrg 84, lava dragon 85, raurg 96, frost
dragon 100, hydra 110, dagannoth 125, ourg 140, superior dragon 150. ASH_XP —
fiendish 10, vile 25, malicious 65, abyssal 85, infernal 110. The Go prayer
package already carries bone/ash tables; reuse item ids where they match,
transcribe the Arceuus XP values (they are the offering values, ×3 at cast).

### 1.3 Teleports (`ArceuusSpells.ts:231-247`, ArceuusTeleportSpell.cast)

Flow: quest gate (config `quests:equipment-requirements` !== false → emit
`quest:is-complete`; incomplete → quest message or "You need to complete
${name} to cast this spell.") → checkReqs + canCast check → confirm →
canCast pay → Magic XP → teleport (ARCEUUS type). spellId() returns 0
(name-routed), which also exempts teleports from the AKD lock.

| Teleport | lvl | XP | Runes | Destination | Quest |
|---|---:|---:|---|---|---|
| Arceuus Library | 6 | 9.5 | earth×2, law | (1632,3838) | — |
| Draynor Manor | 17 | 16 | earth, water, law | (3108,3352) | — |
| Battlefront | 23 | 19 | earth, fire, law | (1348,3739) | — |
| Mind Altar | 28 | 22 | mind, law×2 | (2980,3510) | — |
| Respawn | 34 | 27 | soul, law | DEFAULT_LOCATION | — |
| Salve Graveyard | 40 | 30 | soul×2, law | (3432,3461) | Priest in Peril ("You must have completed Priest in Peril and received Drezel's warning to cast this spell.") |
| Fenkenstrain's Castle | 48 | 50 | earth, soul, law | (3548,3528) | Priest in Peril (same message) |
| West Ardougne | 61 | 68 | soul×2, law×2 | (2500,3291) | Biohazard |
| Harmony Island | 65 | 74 | soul, nature, law | (3797,2866) | The Great Brain Robbery |
| Cemetery | 71 | 82 | blood, soul, law | (2978,3763) | — |
| Barrows | 83 | 90 | soul×2, blood, law×2 | (3565,3315) | Priest in Peril |
| Ape Atoll | 90 | 100 | soul×2, blood×2, law×2 | (2770,9100) | Monkey Madness I |

Respawn destination is GameConstants.DEFAULT_LOCATION — resolve to the Go
default spawn location.

### 1.4 Combat spells (`CombatSpells.ts:82-185, 1475-1609`)

`CombatArceuusSpell`: hitDelay demonbane 2 / grasp 1 (fixed at any distance);
attackSpeed 4; book ARCEUUS; members.

- **Grasps** (anim 8972; start graphics 1856/1859/1862; bound 1857/1860/1863;
  unbound 1858/1861/1864): bind rolled in onHitCalc when the hit is accurate —
  chance 10%/25%/50%, doubled if the caster has Mark of Darkness; bound/unbound
  graphic sent with delay 30 cycles (GRASP_IMPACT_DELAY), FIFO queue per
  target; finishCast: if bound, freeze 2/3/4 ticks (ticks×0.6s via
  Freeze(seconds)); 1 tick if the target player has Ward of Arceuus. Ghostly
  Grasp: maxHit 12, XP 22.5, lvl 35, air×4+chaos, id 21826. Skeletal Grasp:
  17, 33, 56, earth×8+death, 21829. Undead Grasp: 24, 46.5, 79, fire×12+blood,
  21832.
- **Demonbanes** (anim 8977; start graphics 1865/1867/1869, end
  1866/1868/1870): Inferior maxHit 16, XP 27, lvl 44, fire×3+chaos, id 20398.
  Superior 23, 36, 62, fire×5+soul, 20399. Dark 30, 43.5, 82, fire×7+soul×2,
  20400. canCastOnTarget: NPC target must be a demon, else "This spell only
  affects demons." (player targets rejected by the same path). Multipliers:
  damage — no Mark 1; Mark 1.25 (purging staff 1.5); accuracy — no Mark 1.2;
  Mark 1.4 (purging 1.8); both scaled by the target's
  `combat:demonbane-vulnerability` attribute when >0: 1+(mult−1)×vuln.
  Accuracy consumed in AccuracyFormulasDpsCalc.ts:727-730 (after
  applyAccuracyTraits, scaleSpecial); damage in DamageFormulas.ts:232-235
  (after applyMagicDamageBonus, before applyMagicHitModifiers, scaleSpecial).
  **scaleSpecial (DamageFormulas.ts:51) must be read before implementing.**
- **Dark Lure** (effect spell, cooldown `arceuus:dark-lure-cooldown` 10.2s):
  anim 8974, projectile 1883 (0,20,43,31), start graphic 1882, end graphic
  1884 HIGH, XP 60, death+nature, lvl 50, id 15303. Effect (NPC only):
  movementQueue.reset(); `arceuus:dark-lure-until` = cycle+102;
  target.combat.attack(caster). Consumer: Combat.ts:822 — an NPC will not
  retreat while dark-lure is active (shouldRetreat returns false).

### 1.5 Reanimation (`ArceuusItemSpells.ts`, `Reanimation.plugin.js`)

Spell ids: Basic 11997, Adept 2885, Expert 6208, Master 6888. Tiers: Basic
lvl 16 XP 32 body×4+nature×2; Adept 41/80 body×4+nature×3+soul; Expert 72/138
blood+nature×3+soul×2; Master 90/170 blood×2+nature×4+soul×4. NPC_BY_HEAD
(23 heads): goblin 7018, monkey 7019, imp 7020, minotaur 7021, scorpion 7022,
bear 7023, unicorn 7024 (Basic); dog 7025, chaos druid 7026, giant 7027, ogre
7028, elf 7029, troll 7030, horror 7031 (Adept); kalphite 7032, dagannoth
7033, bloodveld 7034, tzhaar 7035, demon 7036, hellhound 11463 (Expert);
aviansie 7037, abyssal 7038, dragon 7039 (Master). castOnItem: spell id must
be one of the four; item name must match `^ensouled (.+) head$`; wrong tier or
no match → "That head cannot be reanimated by this spell."; canCast check+pay;
emit `reanimation:head-consumed` {player, saved} — Zealot's robes may save the
head (else delete 1 head); spawn the NPC at the player's tile, skipRespawn,
owner = player; anim 7198, graphic 1288; Magic XP. Routed from
MagicOnItemPacketListener.ts:481-485 before the generic MAGIC_ITEMS handler.

Reanimation plugin: onNpcDeath → if npcId in PRAYER_XP table && npc.owner ===
killer && owner is a player → Prayer XP (130 goblin … 1560 dragon; full table
Reanimation.plugin.js:11-17). Zealot's robes: pieces from bone-altars.json
`zealot.pieces` = gameval names ["shades_prayer_helm", "shades_prayer_top",
"shades_prayer_bottom", "shades_prayer_boots"], chance 0.0125 per piece;
saved → "Your Zealot's robes save the ensouled head but still grant you
experience." Resolve gameval names to item ids via cache at transcription
(cache-resolved ids at load, the established Go precedent). The bone-altars.json
file itself is NOT imported (Phase 64 owns BoneAltars); only the four piece
names + chance are transcribed.

### 1.6 A Kingdom Divided lock (`ArceuusQuestLock.plugin.js`)

onSpellDisabled: if spellbook ARCEUUS && config
`quests:equipment-requirements` !== false && spellId > 0: resolve the cache
spell name (lowercased); open if name ∈ {ghostly grasp, inferior demonbane,
resurrect crops, basic/adept/expert/master reanimation} or name ends with
" teleport"; else if `quest:is-complete`(a_kingdom_divided) or
`magic:spell-unlocked` {player, spellId, unlocked} → allow; else disabled +
"You need to complete A Kingdom Divided to cast this spell." There is no quest
system in Go, so the lock **fails closed**: every non-open Arceuus spell
refuses until a quest system answers. State plainly in PORT_STATUS. (Resurrect
Crops is already registered by Farming, Phase 57; the lock must not break it —
it is in the open set.)

### 1.7 Go seams (surveyed)

- **Teleport engine** (`internal/game/combat_spells_teleports.go`):
  `teleportSpellDefs` table; `lookupTeleportSpell` is name-only, first match —
  "ape atoll teleport" collides with the Normal row. Phase 63 makes lookup
  book-aware (name+book) and adds 12 Arceuus rows. `TeleportTypeArceuus` and
  the Arceuus case of `TeleportTypeForSpellbook` already exist; the 5×5
  landing pick applies only to Normal (correct). `teleportSpellBase` id is 0
  (teleports exempt from the AKD lock, matching TS). Quest gates need a new
  engine seam: `Hooks.QuestGate func(player, key) bool` (true = may cast),
  wired by cmd/server to the plugin config (`Hub.GetPluginConfig`) +
  `quest:is-complete` custom-event emit; nil seam fails closed. Standard-book
  quest locks stay unenforced (Phase 51 residual, unchanged).
- **Quest fail-closed precedent** (`internal/content/lunar/cast.go:29-73`):
  `questRequirementsOff()` + `quest:is-complete` emit + `magic:spell-unlocked`
  lift (`game.MagicSpellUnlockedPayload{Player, Name, Unlocked}` — the AKD
  lock emits Name = lowercase spell name; TS emits spellId, documented
  deviation of payload shape only).
- **canCastSpell** (`combat_spells.go:513`): level → Hooks.SpellDisabled →
  book → runes → consume (shared delay/cooldown, rune saving,
  endSpellbookSwap, cast-committed event). Content self-casts mirror Lunar's
  cast.go (castable/checkOnly/pay) and call `game.Hooks.SpellDisabled`
  directly (lunar/cast.go:97 precedent).
- **Combat spells**: `CombatSpell` interface + optional OnHitCalc
  (combat_magic.go Hits); `magicHitDelay` honors HitDelay() ≥0 (grasps 1,
  demonbanes 2 slot straight in); Ancient pattern in
  `combat_spells_ancient.go` (`InstallAncientSpells` called at
  cmd/server/server.go:549 — add `InstallArceuusSpells` beside it). Autocast
  slots 53–58 already map to the 6 Arceuus combat spell ids and resolve nil
  until registered — registering lights up autocast. `Freeze`/`FreezeTicks`
  exist (Freeze(seconds) → ceil(seconds×1000/600)).
- **Formula seams**: Ward reduction at the `// Ward of Arceuus: skipped` point
  in RollHitDamage (combat_factory.go, after the rebalance-zero step) using
  the victim's ward-until attribute + attacker `IsDemon()` (combatant.go:46).
  Demonbane accuracy in `attackMagicRoll` (combat_formulas.go:507-513) after
  applyAccuracyTraits; demonbane damage in `GetMagicHitBounds`
  (combat_formulas.go:878-904) after ApplyMagicDamageBonus — both via optional
  spell interfaces mirroring TS `?.demonbaneAccuracyMultiplier?.()` /
  `?.demonbaneDamageMultiplier?.()`, with scaleSpecial semantics. Corruption:
  new `Hooks` seam invoked at the two Go PendingHit construction paths where
  accuracy resolves for player-vs-player hits (combat_hitqueue.go ~754/834),
  wired by the arceuus content package at Load, resolved at call time (the
  Phase 32/48/50 lesson: never snapshot nil seams at Load).
- **Death Charge**: content-side onNpcDeath handler reading
  `npc.Combat().LastDamager()` + `TicksSinceAttackedByPlayer()` (combat.go:995,
  1115) + `EdgeDistance` (footprint distance, combat_magic.go);
  `SpecialPercentage`/`SetSpecialPercentage` (combat.go:1228-1241). Varbits by
  name via the Phase 54 `VarbitID("...")` precedent.
- **Routing**: listeners.go spell-cast path — OnSpellCast hub runs before
  HandleTeleportSelf/HandleSelfSpell. Arceuus self-casts claim via OnSpellCast
  (Lunar precedent, lunar.go:190); teleport names are not claimed (engine
  table route). Reanimation claims via OnSpellOnItem (Superheat precedent,
  matched by spell name). Spell name resolution from cache exists
  (resolveSpellName; CacheDefinitions.GetSpellName).
- **Thralls**: `Api.SpawnNpc(id, loc, owner)` (plugins/spawnnpc.go:79);
  NPC.SetOwner/SetPet/SetFollowing; Combat.SetUntargetable;
  World.QueueRemoveNPC; HitQueue.AddPendingDamage; Mobile.GetAttackAnim;
  OverlapsEntities/RangedDestination/naiveEntityDestination (engine-internal —
  the thrall task lives in the engine, §2). Custom events from engine via
  Player.EmitCustomEvent (magic:thrall-duration/attack/max-hit payloads
  defined in engine, the MagicChargeCastPayload precedent).
- **Herblore**: `herblore:clean` answerer exists
  (internal/content/herblore/events.go:31); check `skills:level-boost`
  existence in Go during implementation.
- **Content package pattern**: Lunar (`internal/content/lunar/`). Arceuus
  package mirrors it; registration via init() + cmd/server wiring for
  cache-dependent seams (Slayer LoadFromCache precedent for the AKD lock's
  spell-name resolver).
- **Live legs**: seed `spellBook.interfaceId` = 39999 (Arceuus) in the save
  (smoke51 seedSpellbook precedent); Spellbook Swap can also swap to Arceuus.

## 2. Scope boundary

In scope: the 42 Arceuus spells (minus the 3 combat-target duplicates, §6),
the Reanimation entry plugin, the AKD quest lock (fail-closed), the teleport
quest gates (fail-closed), the thrall NPC system, offerings tables,
corruption/death-charge/ward/mark timers, reanimation NPC spawn, and the
formula seams (Ward reduction, demonbane multipliers, grasp bind, Dark Lure
no-retreat, corruption application).

Out of scope (deferred, not silently ported):
- Quest content (A Kingdom Divided, Priest in Peril, Biohazard, The Great
  Brain Robbery, Monkey Madness I) — gates fail closed; no quest system.
- The 3 combat-target Mark/corruption spells (PHASE51_PLAN §2.4 decision).
- BoneAltars (Phase 64) — only the Zealot piece names/chance are transcribed
  for the Reanimation plugin; bone-altars.json is not imported.
- Standard-book teleport quest locks (Phase 51 residual, unchanged).
- Diary gates, lectern/library content, spellbook-switching quests (the
  upstream arceuus-lectern/library tests cover content outside the spellbook).
- Player-death Death Charge path: TS triggers useDeathCharge from
  NPCDeathTask only (NPC deaths). If a player-kill caller exists in TS it is
  out of scope until surveyed; NPC-death path only.

No verbatim data-file import is needed: all tables are transcribed into Go
source with line citations + round-trip tests. If implementation finds a part
that needs a verbatim import, that part stops and is reported with file +
SHA-256 for Tyler's approval.

## 3. Design

Engine vs content split (TS structure): combat spells, teleports, thrall
system, and formula seams in `internal/game`; self-cast spells, reanimation
item spells, AKD lock, and the Reanimation plugin in
`internal/content/arceuus` (one plugin, "Arceuus", members).

- **Combat spells** (`combat_spells_arceuus.go`): table-driven like Ancient.
  Grasps implement OnHitCalc (bind roll + delayed graphic queue) and
  FinishCast (freeze). Demonbanes implement CanCastOnTarget (demon check) and
  the two multiplier interfaces. Dark Lure is an effect spell (combatEffectSpell
  pattern) with its cooldown attribute; its no-retreat consumer lands in the
  NPC retreat check (one attribute read).
- **Teleports**: 12 rows in `teleportSpellDefs` (book Arceuus, members) +
  quest fields {key, name, message}; book-aware lookup; Arceuus cast path
  mirrors castStandardTeleport with the quest gate before checkReqs
  (TS order: quest gate first, then checkReqs/canCast, confirm, pay, XP,
  teleport). Confirm via the standard SpellTeleportConfirmRequest event (no
  Arceuus destination is Wilderness, so the warning path is inert; the event
  keeps plugin confirm behavior uniform).
- **QuestGate seam**: `Hooks.QuestGate func(player *Player, key string) bool`.
  cmd/server wires it: config `quests:equipment-requirements` === false →
  true; else emit `quest:is-complete` with `game.QuestCompleteRequest{Player,
  Key, Complete}` and return Complete. Nil seam → false (fail closed).
- **Self-casts** (`internal/content/arceuus/`): cast plumbing mirrors Lunar's
  cast.go with ArceuusSelfSpell.cast order (cooldown message → blocked →
  canCast check/pay → anim/graphic/message → effect → XP). Effects:
  ward/mark/corruption-prime/offerings/death-charge/degrime/shadow-veil/
  vile-vigour/thrall-summon. Timers: token-guarded tasks on the package's
  1-tick task (Lunar ensureTask pattern), attributes for expiry.
- **Thralls** (`combat_thralls.go`, engine): `SummonThrall(player, spec)`
  removes the previous thrall, charges Prayer, spawns via the NPC spawn path
  (owner, pet, untargetable, following, skipDefaultRespawn), plays rise
  anim/impact graphic, emits `magic:thrall-duration`; a per-thrall 1-tick
  task drives targeting (player's NPC combat target if valid), movement
  (pursuit checkpoint / ranged destination / route), and the 4-tick attack
  (attack anim, `magic:thrall-attack` cancel event, `magic:thrall-max-hit`,
  hit 0..maxHit RED source=player origin "thrall", onApplied addDamage).
  Duration = current Magic level ticks.
- **Corruption**: engine seam `Hooks.OnAccuratePlayerHit(attacker, target
  *Player)` called at the two PendingHit accuracy-resolution paths when both
  combatants are players; arceuus content wires it at Load (call-time
  resolution) to applyCorruption + the drain task.
- **Death Charge**: content onNpcDeath handler (LastDamager path) + the
  100-tick expiry task + varbits.
- **AKD lock**: content onSpellDisabled handler; spell-name resolution via a
  cache-backed resolver seam installed by cmd/server wiring (unit tests use a
  fake resolver). Config lift + quest:is-complete + magic:spell-unlocked
  (Name payload) mirror Lunar's Dream Mentor gate.
- **Reanimation**: OnSpellOnItem handler matched by spell name; head table
  transcribed; NPC spawn via Api.SpawnNpc with owner set + skipRespawn;
  `reanimation:head-consumed` custom event answered by the same package's
  Zealot handler (worn-piece roll). onNpcDeath Prayer XP handler checks
  npc.Owner() === killer.

## 4. Slices

- **A. Engine combat spells**: grasps + demonbanes + Dark Lure; Ward
  reduction; demonbane multipliers (read scaleSpecial first); Dark Lure
  no-retreat; InstallArceuusSpells + cmd/server call; autocast slots light
  up. Unit tests incl. formula seams.
- **B. Engine teleports**: book-aware lookup; 12 rows + quest fields;
  QuestGate seam + cmd/server wiring; Arceuus cast path. Unit tests (incl.
  Ape Atoll book disambiguation, quest refusal, config lift).
- **C. Content self-casts + AKD lock**: package skeleton, cast plumbing,
  ward/mark/corruption-prime/offerings/death-charge/degrime/shadow-veil/
  vile-vigour, corruption drain task + engine seam wiring, AKD lock handler.
  Unit tests per spell + lock matrix.
- **D. Thralls + reanimation**: engine thrall system; Resurrect self-casts;
  reanimation item spells; Reanimation plugin (Prayer XP, Zealot). Unit
  tests.

## 5. Tests and live verification

Unit tests per slice (round-trip tests for transcribed tables: offerings XP,
head→NPC tiers, teleport rows, spell stats). Full suite serialized `-p 1 -v`
counted from the log; race run `-timeout 60m`, GOTMPDIR=/home/hatch/.gotmp,
logs under ~/workspace. `gofmt -l .` clean before commit.

Live legs under /home/hatch/smoke63/, port 47163, fresh server per leg, save
seeded with spellBook.interfaceId 39999 + Magic/Prayer levels + runes. The
AKD lock fails closed, so live legs split:
- Open spells live: Ghostly Grasp (bind on goblin 3036 at (3185,3244)),
  Inferior Demonbane (refusal on non-demon + hit on a demon spawn), Basic
  Reanimation (ensouled goblin head → NPC 7018 spawns, kill it → Prayer XP),
  ungated teleports (Library, Draynor Manor, Mind Altar, Cemetery, Respawn),
  quest-gated teleport refusal (Barrows), locked-spell refusal (Ward of
  Arceuus → AKD message).
- Locked-spell effects (mark/corruption/offerings/death charge/degrime/
  shadow veil/vile vigour/thralls/ward effect) are unit-covered; live legs
  for them run only if the harness lifts the lock via
  `quests:equipment-requirements: false` in the smoke world config (the
  config seam exists for exactly this; legs state which mode they ran in).
  Plan: lift the lock in the smoke world for effect legs, and run one
  lock-on leg asserting refusals. waitChat waits for the specific new
  message (never any past chat).

## 6. Residuals expected

- Combat-target Mark/Lesser/Greater not ported (self-cast canonical).
- AKD lock + teleport quest gates fail closed (no quest system) — most
  Arceuus utility/combat spells refuse in production until quests land or
  the config lifts requirements.
- Standard-book teleport quest locks remain unenforced (Phase 51 residual).
- Degrime/Vile Vigour refusal wordings are TS guesses, ported as-is.
- Death Charge player-kill path not ported (NPC deaths only, per TS).
- Demonbane vulnerability attribute has no content writer yet (no demon
  content sets `combat:demonbane-vulnerability`); multiplier reads it when
  present.

## 7. Completion status

COMPLETE (2026-12-05). All four slices landed as planned (A engine combat
spells, B engine teleports, C content self-casts + AKD lock + thieving Shadow
Veil wiring, D thralls + reanimation), plus coordinator integration
(thrall wiring, AKD resolvers, plugin list).

- Tests: 6,501 passing (5,197 top-level + 1,304 subtests), 48 packages,
  0 failures — counted from the serialized verbose log. `go build`/`go vet`/
  `gofmt -l .` clean. Race: clean (exit 0, 48/48 ok, 0 DATA RACE).
- Live (smoke63, port 47163): 8 of 8 legs PASS, 52 checks — lock (8),
  grasp (4), demonbane (5), teleports (10), selfcasts (11), thralls (5),
  reanimation (7), regression (2).
- Live-found bugs fixed in-phase (both ENGINE):
  1. Death Charge could never trigger: `beginDeath`'s `GetKiller(true)`
     clears the damage map, so `Combat.LastDamager()` read nil at death
     dispatch. The death events now carry the last damager captured at
     death start (TS NPCDeathTask.ts:42), through `CombatDeathEvent` →
     adapter → `NpcDeathEvent.LastDamager`
     (`TestNpcDeathEventCarriesLastDamager`).
  2. A player could not attack a target standing on their tile at range:
     `RangedDestination` returns the attacker's own tile on overlap, so
     pursuit queued no route and gave up. Found via the reanimated goblin
     spawning on the player's tile; `combatRouteDestination` now steps
     off overlapping targets (TS routes with `calculateEntityRoute`).
- Scope boundary as implemented (§2 held): no quest content (AKD lock +
  teleport gates fail closed), combat-target Mark/corruption duplicates
  not ported, BoneAltars untouched (Zealot piece names transcribed only),
  standard-book teleport quest locks still unenforced, Death Charge
  player-kill path not ported. No verbatim import was needed.
- Residuals: PORT_STATUS gap 46 (a)–(p). Gaps 34(a), 34(h), and 34(f)'s
  Ape Atoll shared-name case are closed.
- Deviations from this plan, all TS-faithful: Demonic Offering reads
  ASH_XP and Sinister reads BONE_XP (plan §1.2 had them swapped;
  corrected); handleSpell pre-checks run before the cooldown check;
  Mark duration is base Magic ×3, ×15 with a purging staff
  (`magic*3*(purging?5:1)`); reanimation tier rule is exact-match
  (Master on a goblin head also refuses); Harmony Island quest key is
  TS's `great_brain_robbery`; demonbane end graphics play from
  FinishCast; the AKD unlock emit carries Name (Go payload shape).
