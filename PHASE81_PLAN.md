# Phase 81 — Monkey Madness I + The Grand Tree + Tree Gnome Village

HEAD 2b0c7b8 (Phase 80 WarriorsGuild, content 69/577, quests
25/193 registered, 6,052 tests). Tyler VM down: no deploy,
local commits only, no push. GATEWAY_SURVEY.md untracked,
never committed. Pre-existing untracked `caches/` is the
242 MB rev-242 cache download (caches.json +
osrs-242_2026-11-03/): left in place, not scratch.

Tyler's queue order is Monkey Madness I with its prereqs;
the prereqs are The Grand Tree and Tree Gnome Village, so
all three land this phase and MM1's start gate reads the
other two complete.

## Census (upstream read-only ~/tsps-bfd81e3, all read in full)

Quest files (server/plugins/quests/quests/):
- MonkeyMadnessI.Quest.js 2,060 + Greegrees.MonkeyMadnessI.js
  168 (Zooknock exchanges) + Puzzle.MonkeyMadnessI.js 86
  (Waydar sliding puzzle, interface 306).
- GrandTree.Quest.js 1,032 + grandtree/Demon.GrandTree.js
  123 (black-demon cutscene/fight) + areas/GrandTree.plugin.js
  102 (tree front doors 1967/1968).
- TreeGnomeVillage.Quest.js 913.
Total quest-side 4,484 lines (task estimate 4,442 for the
three quest files alone: 2,060+1,032+913 = 4,005; with the
three helpers 4,484).

Quest-required content the task names, also read in full:
- items/Greegrees.plugin.js 272 (monkey form: 9 greegrees,
  transform NPCs 1462-1469 + Kruk 6804, Ape Atoll/dungeons/
  zoo zones, wrench-off, canAttack/aggression area rules,
  greegree:form answerer).
- world/GnomeGliders.plugin.js 238 + data/gnome-gliders.json
  (7 destinations; needs The Grand Tree; Feldip/Ape Atoll
  locked behind unported One Small Favour / MM2).
- world/SpiritTrees.plugin.js 397 + data/spirit-trees.json
  (14 trees; needs Tree Gnome Village, Stronghold tree
  leave needs The Grand Tree; Farming grown patches and
  Construction house tree answer through custom events —
  Farming already emits spirit-trees:open/grown in Go).
- quests/Equipment.Quests.js 83 + data/quest-equipment.json
  (dragon scimitar 4587 + (or) behind MM1; rune platebody
  family behind Dragon Slayer I; every other row's quest is
  unregistered in Go, and TS fails open for a quest the
  server does not have, so transcribing the DS1 + MM1 rows
  is functionally complete for the current registry — rows
  for future quests arrive with those quests).
No verbatim imports: all tables transcribed into Go.

Words come from the already-imported npc-dialogues.json
transcript pages ("Tree Gnome Village", "The Grand Tree",
"Monkey Madness I" + post-quest character pages); the Go
files supply variant selectors, prose-condition answers,
and the stage machines, exactly as Phases 72/78.

## Per-quest shape

### Tree Gnome Village (913) — varp 111, stages 1..9, 2 QP
Start King Bolren 4963 (hook quest:tree-gnome-village:start);
Montai 4964 six logs (1511); tracker gnomes 4975/4976/4977
(mask + random ballista x 0..3 persisted; varbits 598-602
on varp 279); ballista 2181 Fire (choice 0001-0004, launch
seq 730, spear projectile 182/impact 183 at 2502,3250);
chest 2183/2182 orb 587; Elkoy 4967/4968/6265/6266 maze
guide (fade + move 2504,3191 / 2515,3159); Khazard warlord
4971 spawn / 7621 / 7622 combat (owner-only fighter beside
the talker, leash task, varbit 3460, orbs 588 drop);
complete at Bolren. Reward 11,450 Attack XP, gnome amulet
589 (+ post-quest reclaim), spirit tree network.
Stronghold door 2184 guard via door:toggle.

### The Grand Tree (1,032 + 123 + 102) — varp 150, stages
10..160 in tens, 5 QP
Start King Narnode 8019/8020 (bark 783 + translation book
784); Hazelmere 1422/4647 scroll 786; Glough 1425/2061/
7100/7115; Charlie 1428 prisoner; cupboard 2434/2435
journal 785; arrest cell 2464,3496,3, prison king actor,
release door 3367; Captain Errdo glider escape to
2924,3055 (gnome-gliders:glider claim) / Femi 1431 sneak
(1,000 coins) back inside; shipyard gate 2438/2439 password
(KaLoMon picks) or worker 1430 -> attacker 5457; foreman
1429 office actor + quiz, lumber order 787 (or kill);
Charlie clue; Anita 7156/7157 key 788; chest 2436 invasion
plans 794; twigs 789-792 on pillars 2440-2443 (T-U-Z-O,
ground-item letter displays); watchtower tree 2447 climb
(25 Agility) to 2485,3465,2; trapdoor 2444/26243 at
2487,3464,2 -> demon scene (Glough actor, black demon
1432, chamber 2481-2495,9858-9872) or cave 2492,9863;
broken ladder 17028 refusal; roots 1985/1986 Daconia rock
793 on second search; complete at Narnode. Reward 18,400
Attack / 7,900 Agility / 2,150 Magic XP, gliders + spirit
trees. Foundations cutscene variant at 2464,9896.
Area plugin: tree doors 1967/1968 -> open leaves 1969/1970
in place, sound 62, forced walk across, shut after 5 ticks.

### Monkey Madness I (2,060 + 168 + 86) — varp 365 wire
scale, saved stages 1..10, 3 QP
Prereqs Grand Tree + Tree Gnome Village complete.
Ch1: Narnode seal 4004; shipyard gate (seal) / worker;
Caranock 1460; orders 4005; Daero 1444/1445 blindfold to
hangar 2394,9889; spare controls 4002 crate 4746;
reinitialisation panel 4871 sliding puzzle (interface 306,
varp 261 = 7, inventory 221, pieces reinitialisation_01..24
via gameval seam) or Glough 200,000 coins; Waydar 1446/
6675 flight to Crash Island 2892,2725; Lumdo 1453/1454
boat to Ape Atoll 2803,2707. mm_gnomes varbits 121-127.
Ch2: jail (west valley zone + bamboo gate 4787/4788 human
catch, count persisted, Lumo lines at 10/15/20/50/100,
stuffed monkey 3169 at 100, pick-lock 4799/4800 out);
Garkor 1434.., Zooknock 1442../7170 tunnel exchanges;
mould 4020 (crate 4724 via hole crate 4714), dentures 4006
(crate 4715, doorway 4710), gold bar 2357 -> enchanted bar
4007 + mould back; wall of flame 4765/4766 -> unstrung
4022; wool 1759 -> mspeak amulet 4021; monkey child 5268
(5 bananas 1963 from crates 4722/4723 / trees 4749-4754,
30 s waits) talisman 4023; greegree exchange (talisman +
monkey bones 3183 / corpse 3166 first; repeat exchanges
for ninja/gorilla/zombie/ancient remains -> 4024-4030).
Ch3: monkey form (greegree 4031 wielded); Kruk 5257..;
elder guards 5277/5278; Awowogei throne object 4771
(chathead 5264); Ardougne Zoo minder 5235 capture/escape,
zoo monkey 5279/5280 -> monkey 4033, diary:task emit;
deliver monkey. Ch4: sigil 4035 (can-equip gate + Wear),
arena 2713,9174,1 owner-only Jungle Demon 1443 + Garkor +
Zooknock actors, demon kill flag, Bonzara 5284 / Zooknock
teleport out; report Narnode complete. Reward 10,000 coins
+ 3 diamonds 1601 (forceAdd overflow), dragon scimitar
gate. Post-quest Daero training (stage 10, 35k/20k XP
split, withheld-XP aware). Six quest climbs via
ladders:climb claims (temple trapdoor 4879/4880, ropes
4881/4889, watchtower ladder 4776, bridge ladders
4743/4744) + end of bridge 4745 jump, teleportation
device 4868-4870 hangar exit. Travel options Daero/Waydar/
Lumdo. Waymottin 1441.. replica sigil.

## Seam census (Go, checked)
Present: quest runtime (registerQuest, journals, varpValue,
complete/rewards, answerers), transcript variant/condition
hooks + npc-dialogue:hook/choice/line/action/condition
events, startTranscript (runtime.go), QuestScenes factory
(fade/controls/camera/actors/later), object/item-on-object/
item-on-npc/item-on-item/item-action hooks, can-equip gate,
npc death, zone enter, door:toggle + ladders:climb custom
events, SpawnNpc/RemoveNpc, areas (canAttack/npcAggression/
process/postLeave), dialogue chain builder (statement/item
statement), ground-item drop hook, object manager,
interface action button/click, task manager, multi-chatbox
prompt, gameval resolver (quest runtime seam), equipment
slots, diary:task emit shape.
Missing, to build once:
1. Player NPC transformation: no state on Player, appearance
   block never carries it (appearance.go gap note,
   liveappearance.go NOT carried). Build: transformation id
   on Player (Mobile.ts:715-722 shape), appearance input +
   cmd/server rebuild passes it, flag APPEARANCE on change;
   transformed sync animations from the NPC definition if
   reachable, else named gap.
2. Sliding puzzle board logic (Puzzle.TreasureTrails solved/
   slide/scramble): small, transcribe into the MM file;
   interface/inventory ids via the gameval seam with
   transcribed fallbacks checked against cache names.
3. Quest equipment gate (Equipment.Quests): can-equip hook
   in the quests package + quest:can-equip answerer;
   config switch quests:equipment-requirements via
   GetPluginConfig; bots exempt; unregistered quests fail
   open (TS).
4. ObstacleRunner cross-package: agility's runner is
   package-private. Quest walks (prison release, shipyard
   gate cross, tree-door crossing) use ForceMovement/task
   walks as Dragon Slayer does; named deviation where the
   glide differs from a stepped walk.
5. Ground-item registerLocation with owner/telegrab denial
   (twig pillar letters, warlord orbs, full-bag orb/amulet):
   game.Hooks.DropGroundItem precedent (Dragon Slayer);
   pillar letters may need the object-manager loc form —
   check at build, name any gap.
6. sendObjectAnimation / projectile / graphic sender forms:
   dsSender precedent (ballista launch + spear).
7. Unequip-to-inventory/ground for greegree wrench-off:
   check equip listener seam; else move item manually +
   refresh (named).
8. Interface-closed event + interface action click payload
   shapes for glider/spirit menus: check plugins events;
   adapt or name gap.

## Registration order
TGV, Grand Tree, MM1 register after Below Ice Mountain and
before Shield of Arrav (Shield stays last). Grand Tree
before MM1: its Narnode/Glough selectors yield once GT is
complete / MM1 started, and MM1's foreman selector would
otherwise shadow GT's shipyard window. New content
packages greegrees / gnomegliders / spirittrees / grandtree
(area doors) register as their own plugins (members),
wired in cmd/server/pluginwiring.go. Content recount:
69 + Greegrees + GnomeGliders + SpiritTrees + GrandTree
(area) = 73/577 if all four land; Quests entry unchanged
(28/193 quests).

## Tests / verification
Per quest: variant windows, start/progress/complete/reward
legs through the dialogue events, boss/access legs
(warlord, black demon, jungle demon, ballista, jail,
greegree exchange + form, glider flight, spirit travel,
equip gate). Build/vet/gofmt clean, CGO-free build, full
serialized suite (-p 1) to a log under ~/workspace, race
affected packages, AgentMcp live sample if feasible
(scratch ports, memory saves, kill after). PORT_STATUS
paragraph + row recount, gaps named fail-closed.
