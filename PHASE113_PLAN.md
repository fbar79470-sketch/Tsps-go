# Phase 113 — Smalls batch

Tyler queued. HEAD 22b591c, content 162/577, quests 70/193,
6,479 tests. One package `internal/content/smalls`, several
plugin values; data transcribed, no verbatim JSON.

## Census (upstream vs Go)

Missing in Go, seams present, landing (10 upstream entries,
162 -> 172/577):
1. LightSources (items, 208) + OilLights (items, 63) +
   Darkness (world, 187): tinderbox lighting table, candle
   lantern assembly, torch-on-fire/range, extinguish
   (helmet/torch), oil still distil/fill, lens fitting;
   Lumbridge Swamp Caves darkness (warn 15t, swarm+1/tick
   30t, no attack unlit) via OnPlayerProcess/OnCanAttack.
   Abyssal-lantern/Kandarin/bruma equipped ids transcribed
   where ids known (mining helmet); rest named gap.
2. Tanning (npcs, 109 + data/tanning.json transcribed):
   interface 324, Ellis/Tanner/Sbott Trade, Eodan Tan-hides
   (Kourend diary multiplier via diary:is-complete),
   Sbott prices, tanning:open/done.
3. AlKharidGate (objects, 292): door:toggle claim on leaves
   44598/44599, Pay-toll(10gp), free at Prince Ali stage
   >=100, cross via agility obstacle runner, gate sound.
   Gap: Border Guard transcript not in Go — fresh faithful
   guard dialogue instead; swing visuals simplified to
   hide/show leaves for the crossing player (no viewer-wide
   open-leaf swap).
4. StrayDogs (npcs, 149) + Gertrude (npcs, 166): Pet/
   Shoo-away/feed, cat-ears flee, follow 100t, diary:task
   varrock give-a-dog-a-bone emit (diary answers it);
   kitten colour menu (100gp, Charos (a), quest gate,
   gertrude:kitten-colour-chosen + initial-menu events).
   Gap: indoor follow pause (no roof seam used), pet seq
   name resolution (human_pickupfloor id unknown — skip).
5. AbyssalTentacle (items, 199): combine/dissolve/check,
   10,000 charges meta, per-swing charge + degrade,
   25% poison(20) on accurate damaging melee hit.
   Charge timing via combat:attack-started/finished if
   produced, else hit-damage/resolved fallback.
6. SlayerHelmet (items, 430): creation half only per queue
   (assemble 55 Crafting + unlock varbit, imbue scroll,
   disassemble, check -> slayer:check, Partner/Log claim).
   Recolours: head ids/unlock varbits need cache gameval
   resolution not exposed to content — plain/imbued forms
   land; recolour table transcribed but inert without ids
   (named gap). Boost effects: not found in Go slayer pkg
   (protection only) — named gap, out of queued scope.
7. NeitiznotFaceguard (items, 204): jaw+helm attach/
   dismantle gated on story attribute + varbit 9472;
   Olaf story via npc-dialogue condition/action hooks if
   transcript present, else jaw-on-Olaf sets story with
   show box (Fremennik Exiles quest unported: exiles gate
   answers not-false, upstream-faithful).

Fresh (Tyler-ordered, no upstream entry, not counted):
8. Highwayman toll dialogue: Talk-to on Highwayman, 10gp
   toll, pay/refuse/fight options; fight = NPC attacks.
9. Splitbark: Wizard Jalarast menu; bark+fine cloth+coins
   per piece (helm 2/2/6000 unverified fee, body 4/4/37000,
   legs 3/3/32000, gauntlets/boots 1/1/1000; set total
   11/11 matches sources). No Crafting level (Jalarast
   makes it); wear reqs are equipment data.

Census only:
10. Bob's repair: no dedicated upstream plugin; repair
    lives in BrokenItems/Perdu (items/brokenitems) —
    not ported in Go, no generic route. Gap named.
11. Saradomin sword spec: upstream combat/specials/
    SaradominSword (part of SpecialAttacks entry, not
    counted): register special (11838, drain 100, x1.1
    damage, slash defence) + Saradomin's Lightning
    1-16 magic hit on accurate hit, Protect from Magic
    splash, magic/hp XP. Seam: game.RegisterCombatSpecial
    (blowpipe precedent) + OnCombatHitResolved.
