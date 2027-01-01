# Phase 186 — Small playable batch 2 (2027-01-01)

HEAD 4c25ddb (Phase 185, content 340/685, quests 198/198).
Tyler approved processing; parent merges/pushes/archives, no
deploy. Worktree ~/workspace/tsps-go-phase186, branch
phase186-smallbatch2. Upstream reference ~/workspace/tsps-main
(685 `*.plugin.js` entries), read-only; nothing copied
verbatim — ids/data transcribed, logic reimplemented.

## Census (remaining by area, from Phase 185)

363 upstream entries not loaded (~355 truly absent after
renames/default-off): items 118, npcs 50, minigames 49,
bosses 44, world 36, combat 19, objects 14, commands 8,
modes 5, interface 4, areas 2, quests helpers 2, and single
accounts/achievements/bots/events/skills entries. True size
per entry was measured by following local `require()`s from
each entry file (most small entries are wrappers over large
unit trees — Bonecrusher, RunePouch, Canoes, KeyChests etc.
are not small). This phase takes the genuinely small
self-contained entries whose Go seams already exist and
whose producers/answerers are already live, so each lands
playable rather than inert:

- magic:charge-cast is emitted (combat_spells.go) with no
  subscriber; bounty-hunter:weapon-area is answered by
  construction combat rings + areas FFA with no asker;
  npc-drops:table is emitted with no picker;
  diary:is-complete, combat-achievements:count and
  desert-treasure-ii:boss-defeated are answered;
  quest:is-complete / quest:completed are live;
  player:world-input reaches move packets as
  game.MovementRequest; onCanAttack / onNpcRoute /
  onNpcDialogueCondition / npc-dialogue:action /
  npc-dialogue:start all fire in production paths.

## Batch (18 entries, ~990 upstream lines incl. dummy data)

Extends internal/content/smallbatch (cache definitions
already installed there by cmd/server). Members flags as
upstream: 9 members, 9 free. Plugin-list tests: members
+18, F2P +9. Content 340 -> 358/685 if all land.

| Entry | Up | Seam |
|---|---|---|
| PvpTutorial | 26 | onPlayerLogin -> pvptut_active_tutorial varp -1 |
| RisingSunInn | 27 | onNpcRoute Emily (1315) range 2 across bar |
| SkullPrevention | 28 | onCanAttack + varbit 13131 + WouldSkull |
| BountyHunterWeapons | 29 | onCanAttack + bounty-hunter:weapon-area |
| DesertTreasureScoreboards | 31 | login/quest:completed -> dt2_scoreboards varbit |
| ClickTeleport | 32 | player:world-input move, ::tele rights |
| ChargeFade | 48 | magic:charge-cast + task, logout cancel |
| LeafyPalmTree | 48 | object Shake -> palm leaf, 35s/tree cooldown |
| ZombiePirates | 49 | npc-drops:table + diary:is-complete |
| SandPits | 54 | item-on-object bucket fill task, sand-pit:filled |
| Baraek | 60 | dialogue condition + npc-dialogue:action fur sale |
| MartinThwait | 61 | dialogue condition + Trade -> npc-dialogue:start |
| Spade | 62 | item Dig anim/sound, spade:before-dig, fallback |
| AttackDummies | 62+data | object Attack, XP to level 7, dummies:hit |
| AncientRings | 67 | onCanEquip + CA count / DT2 boss-defeated |
| RingOfRecoil | 72 | item Check/Break dialogue |
| TrainingSkeleton | 38 | onNpcDeath instant respawn at post |
| RingOfLife | 169 | incoming-damage modifier + phoenix will-trigger ask (gap fix, below) |

Gap fixes (Tyler, "Fix gaps", interleaved): Phase 185's
three named gaps closed — Land of the Goblins emits
goblin-form:ended on form end (GoblinMail repair now runs
on the transition, not only bootstrap/equipment change);
RingOfLife (above) asks phoenix-necklace:will-trigger
before saving, with skillcape:ring-of-life,
respawn-point:location, ring-of-life:can-escape/activate
and Toggle-respawn; rock cake reads the new
game.Player.HitpointsAfterPendingDamage seam
(current - HitQueue.AccumulatedDamage, upstream
Mobile.getHitpointsAfterPendingDamage), so per-tick
clicks cannot take the last Hitpoint. Supporting seam:
game.CheckTeleportPlayerReqs extracted from
CheckTeleportReqs (upstream playerReqs) for the
can-escape path; NPC.SkipDefaultRespawn getter added.

PORT_STATUS gaps census: 12,218 lines, append-only
history; "gap" appears 361 times on 325 lines, "named
gap" on 10 lines, "inert" on 27 — most are historical
phase records, many superseded by later phases, so the
count is not a current-gap count. 77 Go files carry
"Named gaps" headers (the live per-file record). The
three Phase 185 gaps above were the current named set
for smallbatch; all three are fixed here.

Named gaps expected: onCanAttack has no message field, so
SkullPrevention/BountyHunterWeapons send the refusal line
themselves only on method-carrying (chosen-attack) checks,
silent on secondary checks; AttackDummies defend animation
goes to the hitter only (no world-players broadcast seam in
plugins; upstream sends within 15 tiles); SandPits Chart
exclusion reads the base cache definition (no forPlayer
transform resolution, no cache = no exclusion);
DesertTreasureScoreboards/PvpTutorial silently skip when
cache gamevals are unavailable (upstream throws for the
scoreboard varbit); LeafyPalmTree leaf uses the standard
owner-then-global ground registration. None
live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, race on smallbatch +
cmd/server (plugin list), ONE full suite
`go test ./... -p 1 -count=1 -v` counted from log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).
