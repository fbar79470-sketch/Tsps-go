# Phase 190 — Small playable batch 6 + gap fixes (2027-01-01)

HEAD a3d3daa (Phase 189, content 430/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Worktree
~/workspace/tsps-go-phase190, branch phase190-smallbatch6.
Upstream reference ~/workspace/tsps-main (685 `*.plugin.js`
entries), read-only; nothing copied verbatim — ids/data
transcribed, logic reimplemented. gopls ~/go/bin/gopls
per file (multi-file check can OOM, docs/SEAMS.md).

## Census (remaining)

Method as Phase 185: upstream entry filenames vs the
members-world loaded list in
cmd/server/pluginwiring_test.go (430 loaded). 273 upstream
entries are not loaded by filename; ~18 are renames already
counted (Poison/Freeze/Vengeance Timer, Standard
Bindings/Curses, Ancient Pyramid Mummies, Monster Inspect,
Hitpoints XP Rate, World Map Players, Buff Bar Start, …)
and a few more are live as engine/builtin code without a
plugin registration (Autosave, ArceuusQuestLock,
Reanimation, MultiCombatApi) — not re-claimed here. True
size measured by following local `require()`s from each
entry. This phase takes the smallest self-contained
entries whose Go seams already exist or whose missing seam
is one of this phase's gap fixes: hit-resolved/incoming
modifiers (NaturesRecurve, VsHelm, RingOfSuffering,
SerpentineHelm, AmuletOfBloodFury, DrygoreBlowpipe),
combat-method resolver + ammo handlers (EclipseAtlatl,
Salamanders, KingsBarrage, Chinchompas), NPC combat
method providers (SulphurNagua, UndeadDruids,
SkeletalWyvern, Wyrms), dialogue variant/condition/line/
choice/action (ShiloCart, SirVyvin, SirRenitee), item
actions/meta charges (GiantEggSac, RingOfEndurance),
object/npc interaction + areas (CamdozaalGolems,
CountDraynor), cast-committed + interface button
(Frostweaver), settings/hit sounds (PlayerHitSounds),
animation-stall hook (AnimationStalls, gap fix 3).

## Batch (24 entries)

Extends internal/content/smallbatch (batch190*.go).
Members flags as upstream: 20 members, 4 free
(AnimationStalls, CamdozaalGolems, CountDraynor,
PlayerHitSounds). Plugin-list tests: members +24,
F2P +4. Content 430 -> 454/685 if all land.

| Entry | Seam |
|---|---|
| AnimationStalls | onAnimationStall hook (gap fix 3); no current rows |
| NaturesRecurve | onCombatHitResolved, league:profile/pact-echo-hit |
| EclipseAtlatl | resolver wrapping ranged, attack-speed hook, equipment:effects |
| Frostweaver | magic:cast-committed, toggle button/varbit, equipment:effects |
| VsHelm | incoming-damage modifier, combat-special:cost, slayer:helmet |
| RingOfSuffering | onCombatHitResolved recoil, item meta charges, enter-amount |
| Salamanders | resolver by style, ranged ammo handler, death-item-drop |
| SerpentineHelm | hit-resolved venom, process upkeep/immunity, meta charges |
| KingsBarrage | resolver twin hits, ranged hit modifier, Toggle-Freeze |
| Chinchompas | resolver blast, ranged accuracy modifier, ammo handler |
| DrygoreBlowpipe | onCombatHitRoll force-accurate, hit-resolved burn |
| RingOfEndurance | potions:stamina-effect, run-energy drain modifier |
| AmuletOfBloodFury | combat:hit-queued, hit-resolved refund, meta charges |
| GiantEggSac | item actions, item-on-item, bank inventory op |
| SulphurNagua | NPC method provider, twin splats, prayer drain task |
| UndeadDruids | NPC method provider, melee/magic hybrid |
| SkeletalWyvern | NPC method provider, breath/freeze |
| Wyrms | NPC method providers, melee/magic by adjacency |
| CamdozaalGolems | npc Awaken, transformation, area process/leave |
| ShiloCart | dialogue variant/condition/line/action, cart object |
| CountDraynor | coffin object, spawn, garlic hit modifiers |
| SirVyvin | npc death score, dialogue condition/action shop |
| SirRenitee | dialogue condition/line/choice/action crest |
| PlayerHitSounds | settings:option-chosen, login varbit, hit-resolved |

## Gap fixes (named in file headers / SEAMS.md)

1. NpcDeathEvent has no lastDamagerWeaponId (Keris reads
   the worn weapon): Combat.AddDamage captures the
   damager's worn weapon id, death capture carries it
   through CombatDeathEvent to plugins.NpcDeathEvent;
   Keris's sun-partisan heal reads it.
2. PlayerDyingEvent's killer is *Player only, so
   consumers cannot tell an NPC killer from an
   environmental death: Combat tracks the last NPC
   damager, death capture carries KillerNPC on
   PlayerDyingEvent, and PvpStatistics' eligibility map
   carries it. Counting is unchanged — upstream counts
   an NPC killer as an other death.
3. emitAnimationStall is not ported (no hook field):
   game.Hooks.OnAnimationStall + plugins
   Api.OnAnimationStall, consulted in OnAnimationStarted
   (kind none/partial/full, ticks, holdsHits), wired in
   cmd/server; AnimationStalls answers from its row table
   (empty, as upstream).

Supporting seams for batch entries (not counted as gap
fixes): combat-special:cost wired in cmd/server over
Hooks.SpecialAttackCost with a phase carrier
("check" affordability vs "drain" at DrainSpecial, so
VsHelm's stored free special is spent only on drain);
equipment:effects set texts. GiantEggSac cut-open asks
league:near-bank, which still has no Go answerer (same
gap as hunter pouches), so cut-open refuses until it
lands; Remove-eggs/Check/bank Empty are live.

## Named gaps expected

League-gated entries (NaturesRecurve, VsHelm,
KingsBarrage, DrygoreBlowpipe) stay inert until
LeagueMode answers league:profile; weapon profiles
(atlatl/barrage/drygore animation/projectile) have no Go
registry, cache data carries the shot; EclipseAtlatl
full-set query and SerpentineHelm protection query have
no Go askers yet; CountDraynor's private instance is a
spawned owner-only NPC without the PrivateArea canAttack
gate, and NPC combat-XP multipliers (nagua 1.05, Count
0.025) plus Count's garlic stat override have no Go
seam; Camdozaal golem ids resolve through the cache
(cache-less Awaken refuses); PlayerHitSounds reflected
damage awaits a combat:reflected-damage emitter;
GiantEggSac cut-open awaits league:near-bank.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).
