# Phase 80 — Warriors' Guild (Burthorpe)

HEAD aa1b884 (Phase 79 CharterShips, content 68/577, 6,033 tests).
Tyler VM down: no deploy, local commits only, no push.
GATEWAY_SURVEY.md untracked, never committed.

## Census (upstream read-only ~/tsps-bfd81e3, all read in full)

Entry `server/plugins/areas/WarriorsGuild.plugin.js` (28 lines,
members:true, areas/ so doors/ladders precede objects/Doors+Ladders)
+ `warriors-guild/` units: Common 226, Tokens 123, Entrance 47,
Animator 234, Dummies 160, Catapult 214, ShotPut 184, Kegs 177,
Cyclopes 382, Chatter 58. Tests: warriors-guild-{animator-presets,
ca-tokens-native,cyclops-relog,cyclops-teleported-in,
keg-double-click}.test.cjs (preset refusal/dupe-close, CA multiplier
gating + minigame:points order, room relog clock/tier/grace,
teleported-in drain, keg double-click + helmet-in-window).
No data file: all tables inline; ids via generated identifiers
(Item/Npc/ObjectIdentifiers.ts). Transcribe into Go tables; no
verbatim import (none needed).

### Common
- Items: token 8851, defensive shield 8856, 18lb shot 8858,
  22lb shot 8859, one barrel 8860 (+1..4), ground ashes 8865.
- NPCs: Ghommal GHOMMAL_3 13613, Harrallak 13615, Sloane 13616,
  Gamfred 2459, Ajjat 2460, Kamfreena 2461, Shanomi 2462,
  Jimmy 6072, Ref 6073, Ref_2 6074, Lorelai 2135.
  NOTE spawn file places Ghommal 13646 / Harrallak 13648 /
  Sloane 13649 (dialogue index keys 13613/13615/13616): Go accepts
  both ids everywhere id-keyed (documented deviation, fixes
  upstream mismatch); name-keyed interactions unaffected.
- Ledger attribute `warriors-guild:tokens` (persisted): credit =
  minigame:points emit {player,minigame:"warriors-guild",points}
  first, then x CA multiplier (Easy claimed+threshold=2, +Medium=3,
  via combat-achievements:tier {player,tier,claimed,
  currentThresholdMet}); payOut as item 8851 if room.
  CA unported in Go -> multiplier 1 fail-closed (emit still fires).
- talk(): DialogueChainBuilder npc/player/statement/action steps;
  playTranscript: npc-dialogue:start {player,npcId,npc,variant,
  handled}; crossDoor: remove door leaf for player, ForceMovement
  1 tile/30 cycles anim 819, restore leaf at +3 ticks;
  spawnFor: owner-only NPC, no respawn; wearsAttackCape:
  skillcape:has-perk {player,skill:"ATTACK",result} (no answerer
  in Go -> false fail-closed; cape entry inert until SkillCapes).

### Entrance
Door tile (2877,3546,0), inside (2876,3546), outside (2877,3546).
Enter needs base Attack or Strength 99, or sum >=130 (boosts no);
leave free. Refusal: Ghommal 2 lines (Near-Reality wording).
Dialogue conditions for Ghommal transcript (meets/does-not-meet).

### Tokens
Staff Claim-Tokens: Gamfred/Ajjat/Kamfreena/Shanomi/Ref/Lorelai/
Sloane (plain lines; Shanomi Yoda lines). Transcript conditions
(earned/full/eligible variants), npc-dialogue:action pay-out on
/warrior guild tokens/i (non-message), npc-dialogue:line blank
fill ([number]/[amount]/[X] token[s], [player name], [Madam/Sir],
[he/she]-style male-first pairs, [brave warrior/fair lady]) for
staff + Ghommal/Harrallak/Jimmy.

### Animator (Shanomi)
Sets bronze..rune: helm/body/legs ids (1155/1117/1075, 1153/1115/
1067, 1157/1119/1069, 1165/1125/1077, 1159/1121/1071,
1161/1123/1073, 1163/1127/1079) -> animated NPCs 2450..2456.
Magical Animator object 23955 Animate + item-on-object (wrong item
-> Shanomi transcript variant; preset-only set -> "Preset items
cannot be used for this."; preset/untradeable/unbankable pieces
never consumed, plain copies preferred). One at a time; place
anim 827, statement, step north at +3, spawn at +6 (rise 4166,
"I'm ALIVE!", hint), step +7, attack owner +8. Lifetime 500 ticks
(5 min) then Shanomi keeps set: `warriors-guild:lost-armour`
persisted list of [helm,body,legs]; same on owner death/logout,
with dying-killer certainty logic (drop certain only when death
task will find logged-in killer; logout-in-death-cycle keeps).
No-killer death -> Shanomi at once. Shanomi variant when lost
sets held; conditions free slots <3/>=3; action "the set of lost
armour" hands one set back. Owner-only token drops x CA
multiplier via npc-drops:roll. Melee-only (Cyclopes unit).

### Dummies (Ajjat)
7 dummies (objects 23958..23964, holes 23965,24297..24302) at
(2856,3554,f0)(2858,3554,f0)(2860,3553,f1)(2860,3551,f1 +
2855,3552,f3 controlled double)(2859,3549,f2)(2857,3549,f2)
(2855,3550,f3), plane 0. Global round: random dummy up 4..15
ticks, fall anim 4164 at ticks==2 to viewers within 15, down at
1. Hit (melee only, once/player/round): right style/type
(accurate/slash/aggressive/controlled/crush/stab/defensive)
-> 15 Attack XP + credit 2; wrong -> dizzy graphic 80, stun 3.
Information Scroll 24908 View -> interface 412 (dummy key);
24909 -> 410 (catapult key). Object swap via ObjectManager
Register/Deregister (hole<->dummy locs).

### Catapult (Gamfred)
Target (2842,3545,1), launch (2842,3554,1), catapult obj 23950
at (2840,3552,1). Cycle 8: anim 4157 at 0, projectile at 3
(random shot: spiky 679/block4169/fall4172, anvil 680/4168/4173,
blades 681/4171/4174, magic 682/4170/4175), land at 6: on-target
without shield -> Gamfred transcript + knock step; right stance
-> block anim + 10 Defence XP + credit 1; wrong -> fall anim +
1..5 damage. Stances: interface 411 buttons 6/8/10/12 (uids).
Shield wielded on target: hide tabs 161 slots 78/81/82/87/88/89,
equipment tab 80 -> 411; restore 387 + 629/541/218/116/216/239.
Shield auto-unequips off target (if inventory room). CanEquip:
shield only on target, both hands free. Gamfred Claim-Shield +
conditions + action "Defensive shield".

### ShotPut (Refs)
Heavy doors 15658/15659: 50 base Strength, push anim 4188,
message, Strength XP (north 0-11 avg~3, south 0/1), cross +1 tick.
Lanes: pile 15664 (18lb, tokens+1, stand 2861,3553,1, Ref north)
15665 (22lb, +3, 2861,3547,1, Ref south); object-route override
to stand tile. Throw: hands (weapon/shield/gloves) empty, run
energy >=5, pick-up anim 827, style prompt (Standing +30/4181,
Step +20/4182, Spin +10/4183). Power X = Strength + energy +
style + dusted5 - weight; distance thresholds
58..216 -> 1..14 yards; fumble if rand >= X/250 (1 dmg, toe);
energy -= X*0.1; projectile graphic 690; land: ground shot item,
Strength XP X*0.7, credit tokens+distance, Ref dialogue line.
Ground shot pickup refused (guild property). Ashes 592 +
pestle/mortar 233 -> ground ashes 8865 (anim 364); Dust-hands
item action sets `warriors-guild:dusted-hands` (unpersisted).

### Kegs (Jimmy)
Keg locs 15669..15673 -> varbits 2253,2254,2255,2256,2252.
Room x2861..2878 y3535..3543 z1. Head+hands empty; pick-up anim
4180, lands +2 ticks (recheck worn/room/taken/max5: double-click
counts once); head item 8860+kegs-1, varbit hide own keg, Jimmy
overhead taunts (<=3 / 4-5), balance render anims
[4179,823,4178,820,821,822,4178] (NO Go render-anim state:
residual, head item still shows). Per tick in room: drain 9 run
energy every 10 ticks; fall if running or energy*rand <= rand
0..15: graphic 689-kegs, 2..4 dmg, "Ouch!", if kegs>1 Strength
XP 10*kegs and keg ledger += 10*kegs + ticks/2; 5-keg Jimmy
line. Leave room/logout/death: clear silently. Head unequip
blocked while balancing; equipping head/weapon/shield/gloves
drops stack. Jimmy ledger `warriors-guild:keg-tokens` persisted;
dialogue conditions + action /scribbles the tokens/ -> credit()
into main ledger (CA multiplier applies there), zero keg ledger.

### Cyclopes (Kamfreena top / Lorelai basement)
Entry 100 tokens carried, 10 taken on entry + 10/minute (100
ticks), grace minute at <10 then exit tile + transcript; Attack
cape free (inert, see Common) and cape unequip blocked inside.
Top doors (2847,3540|3541,2), lobby x2838..2846 y3537..3542,
room z2 x2838..2877 y3534..3557 minus lobby. Basement door
(2911,9968,0), rooms [2905..2941 x 9957..9965]+[2912..2941 x
9966..9974]; ladders (2833,3542,0)->(2907,9968,0) anim827,
(2906,9968,0)->(2834,3542,0) anim828. Basement unlock: show
rune+ defender (carried tier>=6) once, `warriors-guild:
basement-unlocked` persisted; Lorelai conditions/action unlock,
item-on-Lorelai/Kamfreena defender variants (Kamfreena: any
defender remembers tier, other item refusal variant).
Defenders bronze..rune 8844..8850, rune(t) 23230 tier6, dragon
12954 / dragon(t) 19722 / avernic 22322 tier7. Owned tier scans
inventory+equipment+all bank tabs; `warriors-guild:defender`
persisted best-earned. Top drop = min(owned+1,6) fixed at entry,
1/50; basement dragon 1/100. npc-drops:roll strips table
defenders first (npc-drops.json cyclops tables list them), then
rolls only if killer inside matching room + same plane.
Room state `warriors-guild:room` persisted {room,tier,ticks,
graceTicks} mirrored every tick: relog resumes clock/tier/grace
no fee; login inside with no/corrupt state -> shown out;
teleported-in (no door) starts clock no entry fee, tier from
owned. Melee-only: cyclopes top 2463..2468, basement 2137..2142,
animated 2450..2456 take 0 ranged/magic (onCombatHitDamage;
onNpcHitModify unfired in Go).

### Chatter
Shanomi 10 lines in order every 15 ticks; Kamfreena 6 lines
random every 50 (overhead forceChat).

### Shops (already covered, verify only)
data/definitions/shops.json: 1370 Warrior Guild Armoury
(npc 2471 Anton, slot3, 39 stock rows), 1371 Food Shop (2469
Lidio), 1372 Potion Shop (2470 Lilly) — shopkeepers bindings
already live. No new wiring; test pins rows/bindings.

## Go seams
Package internal/content/warriorsguild, plugin WarriorsGuild
members:true, blank import in cmd/server/pluginwiring.go,
SetRegisterGroundItem wiring in cmd/server/server.go (shot land).
Doors/ladders/heavy-door via OnBeforeObjectInteraction (areas
precedence; Doors/Ladders register earlier by init order).
Named object/NPC/item interactions, OnObjectFirstClick kegs,
OnItemOnObject animator, OnItemOnNpc defenders, OnItemOnItemNamed
ashes, OnItemActionNamed dust-hands, OnGroundItemPickup shots,
OnCanEquip/Unequip shield/kegs/cape, OnInterfaceActionButton
stances, OnObjectRoute lanes, OnPlayerProcess (track players for
global rooms + animator lifetime/catapult shield watch/keg
balance/cyclops clock), OnServerStartup global tick task
(dummies/catapult/chatter), login/logout/death, OnNpcDeath/
BeforeDeath animator, npc-drops:roll, dialogue variant/condition
hooks + npc-dialogue:{start,action,line,condition} custom events.
Session sender interface: varbit, interface, tab, close-sub,
interface-removal, projectile, object-animation. Door leaf
removal/restore per-player has no session send in Go: crossDoor
glide only (residual; leaf stays visible during 2-tick glide).
Entity hint likewise no send (residual).
Tasks via Api.GetTaskManager lazily; later/every helpers.
Random injectable for tests. State per-registration struct.

## Residuals (fail-closed, documented)
CA multiplier 1 (Combat Achievements unported); Attack-cape free
entry inert (SkillCapes unported); keg render animations absent;
door-leaf hide + entity hint sends absent; shot-put XP int
truncation (Go XP int); NPC-near via LocalNPCs, global-room
viewers via player-process registry.
