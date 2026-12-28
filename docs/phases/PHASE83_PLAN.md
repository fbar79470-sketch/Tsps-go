# Phase 83 — Desert Treasure I chain (8 quests, 3 batches)

HEAD 4ea9e69 (Phase 82 Lost City, content 74/577, quests
29/193, 6,064 tests). Tyler VM down: no deploy, local
commits only, no push (parent pushes/archives).
GATEWAY_SURVEY.md + caches/ untracked, never committed.

Tyler's queue: Desert Treasure I + prereqs. DT1 needs
The Dig Site, Temple of Ikov, The Tourist Trap, Troll
Stronghold, Priest in Peril and Waterfall Quest; Troll
Stronghold needs Death Plateau. That is the 8 below.
Upstream read-only ~/tsps-bfd81e3
(server/plugins/quests/quests/*.Quest.js); quest files
total 8,116 lines. Words for every quest come from the
already-imported npc-dialogues.json transcript pages;
Go supplies variant selectors, prose-condition answers
and stage machines (Phases 72/78/81/82 pattern). All
tables transcribed into Go; NO verbatim import. The
only upstream data files in scope are
quests/data/troll-stronghold-pickpocket.json (batch 2,
transcribe the guard table; flag if a verbatim import
is ever wanted — needs Tyler approval with hash) and
quests/data/quest-equipment.json rows (Ancient staff
behind DT1, climbing boots behind Death Plateau;
transcribed rows arrive with those quests, per the
Phase 81 rule). No other verbatim candidate found.

## Census (per quest)

### Priest in Peril — 1,187 lines, varp 302, 1 QP
Saved stages 10 started, 20 guardian killed, 30 told
King Roald, 40 met Drezel, 43 cell unlocked, 46
vampyre sealed, 50 meet in mausoleum, 55 repairing
barrier, 60 complete; wire varp is OSRS's own 0-8 /
10-60 essence count / 60 / 61 blessed (VarpValue map).
NPCs: King Roald 1399/5215/8042/11019/12621, Drezel
9636 (cell z=2 vs mausoleum y>=9000 by tile), temple
guardian 7620/3487, hooded Monk of Zamorak
3486/16273 (golden key drop), temple monks
3484-3486/16271-16273 (captured spell-casting combat
method), Mysterious Voice 12240 (door knock, monk
chatheads). Locs: large doors 3489/3490 (door:toggle
knock), north trapdoor 1579/1581 at 3405,3507
(ladders:climb claim to 3405,9906), church trapdoor
3432/3433, mausoleum gate 3444 at 3405,9895 (golden
key once), cell gate 3463 at 3415,3489,2, coffin 3480
at 3413,3486,2, well 3485 at 3423,9890, monuments
3493-3499 (study window 272, take-from 1-damage,
golden souvenir swaps, iron key 2945 for golden key
2944), holy barrier 3443 (Pass-through to 3423,3485 —
the Canifis/Morytania access gate). Items: bucket
1925/murky 2953/blessed 2954 water, 50 rune/pure
essence 1436/7936 (noted refused, banked hand-ins),
Wolfbane 2952 reward + lost-dagger reclaim. Reward
1,406 Prayer XP, Wolfbane, Morytania access. Seams:
dialogue variant/condition/hook/action/line, NPC
interaction claims (unlocked-cell / paid-in-full /
unblessed / lost-Wolfbane Talk-to slices via
startTranscriptSelect), door:toggle, ladders:climb,
object + item-on-object, NPC death (guardian, hooded
monk ground-item drop), guardian-room area canAttack
(no-reason / spell-immune), monk combat method
(captured casts — check Go NPC combat-method seam;
name gap if absent), persisted attributes (door
answered, essence handed, blessings, souvenirs,
mausoleum gate, awaiting blessing). King Roald yields
to Shield of Arrav hand-in window. No skill gate;
combat-15 warning message suppression.

### Waterfall Quest — 1,321 lines, varp 65, 1 QP
Stages 1 started, 2 spoken Hudon, 3 read book, 4
entered tomb, 5 entered dungeon, 6 Baxtorian door
opened, 8 amulet placed, 10 complete; jingle 154.
NPCs: Almera 4181, Hudon 4182, Hadley 4179, Gerald
4180, Golrie 892/4183; chat varbits 9108-9110.
Locs: log raft 1987 (to Hudon island 2512,3481),
bookcase 1989, Golrie crate 1990 / gate 1991 (key
293), tombstone 1992 (pebble 294, restricted-items
rule: worn/inventory equipment slots + runes/logs),
tomb 1993 (urn 296), chest 1994 (amulet 295),
crossing rock 1996/1997 + rope pieces 1998 (rope 954
throw, owner-only scenery, ignore-clipping crossing
walk), swim point 10283, dead tree 2020 (rope to
ledge 2511,3463), barrel 2022 (downstream 2527,3413),
waterfall door 2010 (amulet worn or flood), dungeon
exit 2000, Baxtorian crate 1999 (key 298), Baxtorian
door 2002 (door:toggle key gate; raised-room copies
2606,9892 / 2604,9900 exit), pillars 2005 x6 (air/
water/earth runes 556/555/557, 18-bit mask, three
room placements), statue 2006 (amulet, flood if runes
missing, raised room 2603,9914), chalice 2014 (urn
swap completes; bare take floods). Book on Baxtorian
292 read via books seam (pages transcribed).
Reward 13,750 Attack + 13,750 Strength XP, 2 diamonds
1601, 2 gold bars 2357, 40 mithril seeds 299.
Seams: dialogue variant/condition/hook/line/action
(Golrie pebble/key steps), object + item-on-object,
door:toggle, item action (Read), travel beats
(fade 174/948 + statement boxes via scenes helpers),
force-movement tree climb, object-route destinations
(rock/swim/tree approach tiles — check Go seam),
walk-route crossing cancel, persisted flags
(pillars, golrie gate, tombstone open, rope on tree,
got pebble, gerald/hadley met, version migration).

### The Dig Site — 586 lines, varp 131, 2 QP
Stages 1 started, 2-4 exams passed, 7 chemical
compound, 8 ancient talisman, 9 complete. Skill gate
25 Thieving / 10 Herblore / 10 Agility at start hook.
NPCs: examiners 3635-3637, students 3632/3633/3634
(green/purple/orange sign certificates 691/692/693 —
upstream stand-in for the quiz exams), researcher
3638, Terry Balando 3639 (compound 707 -> talisman
681 -> complete action), curator 5214 (letter stamp;
yields while The Golem active — unregistered, so
never yields yet), panning guide 3640 (tea 1978 /
nettle teas 4239/4240/4242/4243/4245/4246, varbit
2544), workmen 3628/3630/3631, Doug Deeping 3629.
Letter loop: unstamped 682 -> sealed 683 -> examiner
takes it (stamped/delivered attributes, lost-letter
re-issue conditions). Side content in-file: teddy
673 bush 2358 search, panning point (tray 677 -> mud
679, 4-tick task, 2 Fishing + 2 Mining XP, tray
search reward table /40 incl. special cup 672).
Reward 15,300 Mining + 2,000 Herblore XP, ancient
talisman. Seams: dialogue variant/condition/hook/
action/line, item-on-NPC (letters, tea), object
(Bush Search, Panning point Pan), item action (tray
Search), login varbit resend, persisted attributes.
Upstream gaps carried: exams are sign-the-certificate,
digging/winch/explosive minigames not simulated.

### Temple of Ikov — 645 lines, varp 26, 1 QP (batch 2)
Stages 10 started, 50 crossed lava, 60 Fire Warrior
killed, 70 has Staff of Armadyl, 80 complete. NPCs:
Lucien placeholders 3443/3444 -> private spawns 13608
(inn 2573,3321) / 13607 (house 3122,3483, fight),
Winelda (20 limpwurt roots, lava teleports),
Guardians of Armadyl (side choice attribute, Armadyl
pendant vs Lucien's pendant), Fire Warrior 3448
(door 93 at 2646,9870 spawn, canAttack gate: ice
arrows only). Push-wall, ice-arrow chest (5/search).
Reward 10,500 Ranged + 8,000 Fletching XP, boots of
lightness. Seams: owner-only private NPC spawns +
logout/completion reap, dialogue line/action, NPC
interaction, object, canAttack, NPC death x2, skill
gate check at start.

### Death Plateau — 807 lines, varp 314, 1 QP (batch 2)
Stages 10..80 in 14 steps (Eohric, Harold, weakness,
ale, IOU, combination, room, Saba, climbing boots,
Dunstan, spiked boots, map, scouted, complete).
NPCs: Denulth, Eohric, Harold (ale/blurberry, dice
gamble interface death_dice components, IOU), Saba,
Tenzing, Dunstan (boots -> spiked boots), castle
archers. Stone-ball mechanism puzzle (5 balls, cache
tiles 2894-2895,3562-3564, puzzle area), scout area,
equipment-room door, stairs ladders:climb claim,
item actions (read IOU/combination), item-on-NPC
drink, ground-item pickup of placed balls. Reward
3,000 Attack XP, steel claws; climbing-boots equip
row arrives. Seams: interface action click + closed
(gamble), areas x2, door:toggle guard, dialogue
action item hand-outs, shared Denulth/Tenzing/Dunstan
variants with Troll Stronghold (register order /
active-quest yield both ways).

### Troll Stronghold — 932 lines, varp 317, 1 QP (batch 2)
Needs Death Plateau complete (+ skill gate). Stages
10 started, 20 Dad killed (surrender, not death), 30
prison key, 40 both cell keys, 45 one freed (wire
40), 50 complete. NPCs: Denulth, Tenzing, Dunstan,
Eadgar, Godric, Dad (arena area, challenge on enter/
talk, before-death spare, "Prepare to die!" kill
turns spectators), Twig/Berry pickpocket (30
Thieving, guard outcome branch surgery on transcript
steps + troll-stronghold-pickpocket.json table
transcribed) or kill for cell keys. Prison key from
Troll general drop table gated by npc-drops:context.
Cell doors unlock/swing/relock per player, prison
door, secret door, cave/stronghold enter-exit locs,
arena gates door:toggle guard. Reward law talisman
+ completion XP table. Seams: npc before-death,
npc attack option, areas, drop-context answerer,
dialogue line wake-guard, object family.

### The Tourist Trap — 1,105 lines, varp 197, 2 QP (batch 3)
Stages 1..30 (Irena, metal key, camp entry, slave
clothes, guard, Al Shabim, Siad's plans, prototype
dart, Tenti pineapple, distraction, Ana barrel route
18-26, escape 27, complete 30); varbits drive
transform-parent spawns (captain 4636, Irena
6233/6234, slave 6232, barrel/cart locs 18963/2682).
Camp gate / mine door / deep mine, bookcase, chest,
experimental anvil (dart smithing), barrel/winch/
mine-cart/wooden-cart route, item-on-NPC/object/item
chains, captain key drop context, driver riot/bribe
(100 coins) line timing, final two-of-four 4,650 XP
choice (Agility/Fletching/Smithing/Thieving).
Seams: varbit stage sync, dialogue choice/action/
line, drop context, object family, persisted flags.

### Desert Treasure I — 1,533 lines, varp 440/varbit 358, 3 QP (batch 3)
Stages 1..15 (translation, bandits, Eblis mirrors,
diamond hunt 11, placed 12, pyramid 13, complete
15); stage on varbit 358 so sibling varp bits
(diamonds/staff/mirror/ladder/timer) survive. Prereqs:
the other six chain quests (registered handles) +
skill gates. NPCs: Asgarnia Smith (+684), Terry
Balando (shared with Dig Site — variant yield),
Bedabin bartender, Eblis (+1966/1967, mirror
materials), Rasolo (gilded cross / ring of
visibility, shadow ladder), Malak (pot blood/garlic/
spice), Ruantun, Entrana High Priest, troll child +
parents (ice), Azzanadra (+1973, completion).
Bosses: Fareed (smoke: well, 4 torches, burnt chest
warm key, gate), Kamil (ice gate/ledge spiked boots,
smash-ice parents), Damis (shadow dungeon), Dessous
(tomb, garlic powder) — diamond drops, before-death
placement, zone-enter spawns. Bandit chest, ancient
pyramid obelisks/entrance (object route + ladders
claim), placed-diamond mask. Reward 20,000 Magic XP,
ancient staff + Ancient Magicks spellbook access
(spellbook unlock seam check) + staff equip row.
Upstream gaps: cold/smoke drain, torch timer,
pyramid traps unmodelled.

## Batch order
1. Priest in Peril, Waterfall Quest, The Dig Site
   (this batch; independent, unlock Morytania access,
   Terry Balando sharing noted for DT1).
2. Temple of Ikov, Death Plateau, Troll Stronghold
   (Death Plateau before Troll Stronghold; shared
   Denulth/Tenzing/Dunstan variant arbitration).
3. The Tourist Trap, Desert Treasure I (DT1 last:
   all six prereqs registered, Terry yield, ancient
   spellbook + staff equip row).
Quests 29 -> 32/193 after batch 1, 35 after batch 2,
37 after batch 3. Content rows unchanged (quests
entry only) unless a batch lands a support plugin.

## Seam census (Go, checked for batch 1)
Present: quest runtime (registerQuest, VarpValue map,
journals, complete/rewards, answerers), transcript
variant/condition/hook/action/line events,
startTranscript + startTranscriptSelect (step slices),
dialogue chain builder (statement/item/double-item/
player/action), books reader, object + before-object
+ item-on-object + item-on-NPC + item-action + NPC
interaction hooks, door:toggle/door:open events,
ladders:climb claims, NPC death, areas with
CanAttackHook, ground-item drop hook, task manager,
persisted attributes, equipment slots + can-equip
gate, bank reads, varp/varbit sends.
Check at build, name gaps: NPC combat-method provider
(Priest monks' captured casts), object-route
destination hook (Waterfall crossing approach tiles,
Priest trapdoors), walk-route cancel, ignore-clipping
movement flag (rope crossing), owner-only scenery
objects (rope pieces), statement-box travel beats
(fade helpers exist in scenes.go), item definition
equipment-slot/name reads (tomb restriction),
forceAdd reward overflow (Waterfall items).

## Tests
Per quest: variant windows, start hook (+ skill gate
Dig Site), each stage transition, refusals (barrier,
tomb items, flood, letter), completion + reward XP/
items/QP, journal spot checks, access legs (holy
barrier, waterfall door, panning). Registered-quest
count 29 -> 32. Build/vet/gofmt, quests package
tests, full serialized suite (log
~/workspace/phase83-batch1-tests.log, count from
log). PORT_STATUS paragraph + recount at batch end.
