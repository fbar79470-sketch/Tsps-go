
### 1.3 Hooks (all FIRABLE — no new hub family needed)

- `onNpcInteraction` ×N (loop over names — Go has no plural
  `onNpcsInteraction`; the fishing loop precedent,
  `fishing.go:449`, is the shape): Pickpocket registers "Pickpocket"
  on every target NPC name without an `option` (26 targets' `npcs`,
  deduped) + "Steal-from" on "Digsite workman"; Blackjacking registers
  "Lure" + "Knock-Out" on "Bandit" + "Menaphite Thug"; Stalls registers
  "Talk-to" + "Trade" on every stall owner name (merchant marking).
  Handlers return false to fall through (Go `NpcInteractionHandler`
  bool; `npcinteraction.go:294`).
- `onItemActionNamed` — CoinPouch registers "Open-all" + "Open" on
  "Coin pouch" (`itemaction.go:254`); Pickpocket registers "Check" on
  "Dodgy necklace" + "Gloves of silence" (woodcutting crystalaxe
  precedent).
- `onObjectInteraction` — Stalls registers "Steal-from" / "Steal from"
  / "Steal-From" per stall name (see §1.4); SoulChest + DorgeshKaan
  register "Picklock" / "Pick-lock" on "Chest" (different action
  names, so no conflict; each handler checks its own loc id and
  returns false otherwise).
- `onBeforeObjectInteraction` — ArdougneCastleDoors
  (`objects.go:573`) + HamTrapdoor (`objects.go:573`); both exist in Go.
- `onPlayerLogin` / `onPlayerLogout` — Stalls re-arms theft timers
  on login, stops them on logout (`api.go:131/145`).
- `onCustomEvent` — answerers: `thieving:pickpocket-target`
  (Blackjacking consumes it, Pickpocket emits it);
  `equipment:effects` (rogue set text — Go HAS a consumer,
  `game.EquipmentEffectsEventName`); `retribution:trigger` (no Go
  consumer — register anyway, harmless, same as Herblore's
  emit-only answerers). Emits with no Go consumers (verified by grep
  this phase): `thieving:loot`, `thieving:done`, `thieving:success`,
  `thieving:stall-watch`, `thieving:deplete-stall`,
  `thieving:blackjack-knockout` (emitted by Blackjacking, consumed
  only by nothing in Go — the pickpocket-target consumer is the
  in-plugin one), `loot-tracker:add-npc`, `storage:gather`,
  `seed-box:gather`, `rune-pouch:gather`, `coin-pouch:opened`,
  `chest:opened`, `diary:is-complete` / `diary:task`,
  `treasure-trails:can-receive` / `treasure-trails:missed-clue` /
  `treasure-trails:clue-item`, `quest:is-complete` /
  `quest:get-stage`, `skillcape:has-perk`, `greegree:form`,
  `herblore:unlocked` (not used here). `door:open` HAS a Go consumer
  (`internal/content/doors/doors.go:260`).
- `persistAttribute` — gloves failures (`thieving.gloves-of-silence-failures`,
  default 0), dodgy charges (`thieving.dodgy-necklace-charges`, default
  10), stall thefts (`thieving:stall-thefts`, default null — a
  `map[string][]string`, JSON-safe per the Slayer precedent).

### 1.4 Mechanics, per unit (TS line citations)

**Pickpocket (`Pickpocket.Thieving.js`):**
- Target lookup (`targetFor`, :128-132): an `ids` listing wins first,
  then a name-only target. Message name per §1.2.
- Gates, in order (`pickpocket`, :525-561): 1200 ms click delay
  (`ClickDelayElapsed` / `ResetClickDelay`, `forcemovement.go:72-85`);
  level refusal is a mesbox (`You need level N thieving to pick …'s
  pocket.`); quest / fire-cape requirement messages; the 3-tick
  caught-hold + stun-lock check (`getTicks(STUN) > 9-8` — Go
  `TimerKeyStun`, `timers.go:351`); in-combat refusals (player and NPC
  — Go `InCombat`, `combat_factory.go:788`); coin-pouch cap (28,
  `MAX_COIN_POUCHES`); full-inventory refusal (except pouch-only loot
  / unconscious + coins).
- Attempt (`:563-576`): movement reset, face NPC, attempt line
  (spam, or game channel for the workman), click delay reset, NPC
  attack-immunity 10 ticks (`TimerKeyAttackImmunity`, `timers.go:134`),
  unkeyed 1-tick task (`game.NewTask`, `task.go:84` — NOT keyed to the
  player: a new click must not cancel a resolving attempt).
- Success chance (`successChance`, :152-171): skilling chart
  `floor(low*(99-level)/98 + high*(level-1)/98 + 0.5)`, bonuses
  multiply low/high down (gloves +5%, cape +10%, `chanceBonus`),
  `(1+value)/256` clamped 0..1. `rateOf` parses `"n/d"`, `"Always"`, `"0"`.
- Loot roll (`rollLoot`, :263-288): `always` first, then `first` in
  order (a hit replaces the table; a clue while holding one of that
  tier gives nothing — `ownsClue` checks inventory + all bank tabs),
  then one weighted `table` pick with `tableRate` (farmingRate scales
  with Farming max level capped 85; `rateAfterQuest` after the loot
  quest). `giveLoot` (:305-333): rogue double (15% per piece, 5/5
  always doubles) × content `multiplier`; coins land as the target's
  coin pouch (a doubled pouch pays one pouch + the extra coins
  directly); gems go to an open gem bag (`storage:gather`, no Go
  consumer); Master Farmer seeds to an open seed box
  (`seed-box:gather`, no Go consumer); other runes to the rune pouch
  (`rune-pouch:gather`, no Go consumer); overflow falls to the floor
  (`forceAdd` — Go inventory `ForceAdd`, verify accessor at port time).
  Success line, loot lines (`lootLine`, :189-196: clue line, `steal`
  text, `lootLines: "count"` for the Master Farmer), pickpocket sound
  (Thieving pickpocket — resolve the sound id at port time; TS uses
  `core.Sound.THIEVING_PICKPOCKET`), loot-tracker emit, XP, `thieving:success`
  emit with `petBase` (no Go pet consumer — same as other skills'
  `:success` emits).
- Failure (`fail`, :366-378): Shadow Veil check first (Arceuus NOT
  STARTED in Go — no veil, see §1.5); fail line + NPC catch line
  (`forceChat` — Go `Mobile.ForceChat`, `chat.go:41`); gloves wear
  (`wearOutGloves`, :417-432: failure 62 breaks the pair); caught task
  (`caughtTask`, :383-415): a tick later the NPC turns + attack anim
  (`GetAttackAnim`, `mobile_animation.go:385`), block anim
  (`GetBlockAnim`, `:470`), stun sound, `StunTicks(player, 9, force,
  message=false)` (Go `combat_factory.go:1417` — **the stun graphic
  is skipped in Go**, deviation, §6); a tick after that, "You've been
  stunned!" (spam) + stun damage via the hit queue
  (`GetCombat().HitQueue().AddPendingDamage`, `combat_hitqueue.go:1274`)
  unless `painless`. Dodgy necklace (25%, 10 charges, checked before
  the stun lands) and Shadow Veil are the two avoids. A stun death
  must not trigger Retribution (`stunDeathSkipsRetribution` on
  `retribution:trigger` — no Go consumer).
- Gloves / necklace Check actions (`checkGloves`, `checkDodgyNecklace`,
  :396-415): condition table (62/34/20/10/2/1 failures left), charges line.
- Repeat (`thieving:done` + `pickpocketAgain`, :479-499): only while
  the player still tracks the NPC; a keyed 1-tick task
  (`task.Key = player.Index`, herblore `run` precedent) walks to the
  NPC wherever it wandered (`WalkToEntity` — Go
  `movement_queue.go:43-60`) and retries on arrival. A click between
  outcome and repeat ends the chain (the walk-to key is cancelled).
- Coin pouch cap counts only the target's own pouch id.

**CoinPouch (`CoinPouch.Thieving.js`):**
- `pouchCoins(pouchId)` rolls the target's coin range per pouch
  (`POUCH_COINS` from Pickpocket). Open-all pays the whole stack with
  the spam line `You open all of the pouches and receive a total of N
  coins.` + sound 2115; Open (one) pays one with `You open the pouch
  and find N coins.` Refusal when the coins would not fit
  (`NO_SPACE`), accounting for the slot the pouches free. Emits
  `coin-pouch:opened` (no Go consumer).

**Stalls (`Stalls.Thieving.js`):**
- Attempt (`handleStealFromStall`, :442-481): level refusal
  (`You need a Thieving level of at least N to do this.`); steal
  delay (1000 ms mainland, 3000 ms Port Roberts — `ClickDelayElapsed`);
  full-inventory refusal; face the stall; attempt message if any
  (spam); guard lookout (`caughtStealing`, :247-274) BEFORE the click
  delay reset; pickup animation (`human_pickuptable` seq — resolve at
  load) + sound 2581; 1-tick finish task.
- Guard lookout: NPCs within 5 tiles (`LOOKOUT_RADIUS` — the file
  flags it as a shortcut to verify against a live capture); a guard /
  owner the player is hidden from by line-of-sight does not see them
  (`hiddenFromGuards`: another character sharing the player's tile
  blocks sight); guards are `guard`, `market guard`, `black guard`,
  `knight of ardougne`, `paladin`, `hero`, `guard dog` (+ per-stall
  `guards`, e.g. `thief` for the Warrens fish stall) that are
  attackable, alive, and not already in combat; owners watch their
  own stall unless `safeUnderOwner` and sharing the tile (bakery).
  Line of sight is `canProjectileAttackBounds` — Go has no exported
  LOS helper; the seam uses `game.WithinApproachDistance(npc,
  playerLoc, 5)` (`combat_range.go:336-353`: bounds distance + open
  projectile line) — see §2. A lookout shouts `Hey! Get your hands
  off there!` (except silent `guard dog`s) and the nearest guard
  attacks (`npc.GetCombat().Attack(player)`, `combat.go:378`).
  **Seam needed:** `World.getNpcsNear` is NOT ported in Go
  (`visibility.go:49`) — the thieving package takes an adapter
  `NpcsNear(loc, radius, area)` seam from `cmd/server`, implemented
  over `world.NPCs().All()` with a Chebyshev filter + area match;
  nil seam = no guards (fail-open, documented). NPC names come from
  the cache `GetNpcNames()` map (slayer `Tables.NPCName` precedent);
  attackable via the `interface{ IsAttackable() bool }` assertion
  (`combat_factory.go:742` precedent).
- Finish (`finishTheft`, :408-440): full-inventory recheck; Ape Atoll
  `success` chart miss (`MISSED_THEFT_MESSAGE`, no stun); weighted
  reward roll (`randomReward`, :196-207) with the onyx pre-roll for
  the Mor Ul Rek gem counter (1/50,000); `storage:gather` for gems
  (no Go consumer); XP; steal line (`stealLine`, :214-219: "a"/"an"/
  "some" by name, or the row's own line); merchant marking
  (`rememberTheft`, :302-325: `thieving:stall-thefts` attribute +
  `marketthief_*` varbit sync, 10-minute expiry — `minutes` per stall,
  15 for bakery/fish, 6 for spice, 30 for TzHaar); `thieving:success`
  emit with `petBase`; depletion (`depleteStall`, :228-246: swap to
  the empty counterpart via `ObjectRegistry.Register/Deregister`,
  `objects.go:1024/1094`, respawn after `respawnTicks` — the Bakery
  stall 2 variant respawns after 16 ticks, not 4); `thieving:done`
  repeat only while the player stands where they stole from (keyed
  1-tick task, same-place recheck).
- Merchant interaction (`merchantInteraction`, :328-343): talking to
  or trading with a marked merchant makes them shout (`You're the one
  who stole something from me!` / Fortunato's own line), then `Guards
  guards!` 2 ticks later, and a nearby guard attacks. Port Roberts
  stalls never mark (`marksMerchant: false`).
- Login/logout: login re-arms every theft timer still in the attribute
  (the Wiki's consecutive-minutes rule restarts on logout — the timers
  are stopped on logout, `stopTheftTimers`).

**Blackjacking (`Blackjacking.Thieving.js`):**
- `ready` (:32-60): only the 6 supported NPC ids (Bandit 7-10,
  Menaphite Thug ×2 — resolve via `GetNpcId` at load; TS uses
  `NpcIdentifiers.BANDIT_7` etc.); The Feud stage ≥ 9 via
  `quest:get-stage` (**no Go answerer → stage 0 → refused with
  "You need to learn how to use a blackjack during The Feud first."**
  — Knock-Out/Lure are unreachable in Go until quests exist, §6);
  a blackjack equipped (name match `/blackjack/i` on the weapon
  slot); Thieving level ≥ the target's pickpocket level (65 bandit /
  thug, from `targetFor`).
- Lure (:62-71): clears aggression, resets combat, `SetFollowing`
  (`npc_interaction.go:325`), `You lure the bandit away.`, follow
  ends after 10 ticks.
- Knock-Out (:122-181): 1200 ms click delay; refuse if already
  unconscious; refuse in combat; refuse if another supported bandit
  within 15 tiles has projectile line to the player
  (`WithinApproachDistance` seam, same as stalls); swing animation
  (`human_blunt_pound` seq) + sound 1842; chart roll (80/240 bandit,
  78/240 thug, skilling-chart interpolation); failure: `Your blow only
  glances off the bandit's head.` + `I'll kill you for that!`, the
  target attacks a tick later (guarded by the `aggression` token);
  success: unconscious state (2 pickpockets), STUN + ATTACK_IMMUNITY
  6 ticks, 10 XP, `thieving:blackjack-knockout` emit; a tick later
  `You smack the bandit over the head and render them unconscious.` +
  `Zzzzzz` + unconscious anim; wake after 6 ticks (`Arghh my head.` +
  `human_ready` anim).
- Unconscious pickpocket (`pickpocketTarget`, :183-193): consumes
  `thieving:pickpocket-target` for supported NPCs — clears aggression
  / resets combat, sets `request.unconscious = true`, forces the
  pickpocket anim to 827, decrements the remaining count per attempt
  via `request.onAttempt`. (Pickpocket's `unconscious` path: always
  succeeds, 256/256 chart, coin pouch kept, full-inventory check
  relaxed to coins-only.)

**HamTrapdoor (`HamTrapdoor.Thieving.js`):**
- Entrance is object 5492 at (3166,3252,0) only (`isEntrance`).
  Click 1 (closed): `This trapdoor is locked.` Click 2 (open):
  varbit 235 → 0 (close). Click 5 (Pick-lock): 9-tick attempt loop,
  keyed to the player (`task.Key = player.Index` — a walk/click ends
  it); tick 1 pick anim 537 + sound 2402; tick 9 rolls the chart
  (10/250 bare-handed, 60/254 with lockpick or hair clip); success:
  `You pick the lock on the trapdoor.`, varbit 235 → 1, open anim 536,
  sound 52, 3.8 XP; failure: sound 2581, 0.5 XP, `fumbled` (Thieving
  current level −1, floor 1, + the numb message) and the loop restarts
  from tick 0 with the attempt message. Varbit read via the session
  `VarbitReader` seam (crafting `helpers.go:61-76` precedent); varbit
  send via the sender interface (slayer `slayer.go:497` precedent).
  The open variant's Climb-down is owned by "the existing captured
  transport" — **no such transport exists in Go** (no 5492 in any Go
  climb/ladder catalog, verified by grep) — pick-lock only, §6.
  `loc-teleports:arrived` (varbit reset on arrival) has **no Go
  equivalent** — §6.

**ArdougneCastleDoors (`ArdougneCastleDoors.Thieving.js`):**
- Two doors at (2572,3288,1) + (2572,3305,1), object id
  `DOOR_283` (resolve via `GetLocId("door_283")` at load — verify the
  gameval name with a cache probe). `onBeforeObjectInteraction`
  handler: if the door is already open (`RegionManager.CanMove`
  across the boundary — Go `regions.go:750`, no area parameter;
  castle doors are never instanced, deviation noted), claim and do
  nothing; if the player is inside and the option is "Open", fall
  through to the normal door system; if inside otherwise, emit
  `door:open`; if outside + "Open", `The door is locked from this
  side. Pick-lock it to open it.`; if outside + "Pick-lock",
  `tryPickLock`: trap roll first (200/270 chart — failure deals
  max-HP/10 damage via the hit queue), then level ≥ 61, then lock
  roll (4/40 chart — failure `You fail to pick the lock.`), then 50
  XP + `door:open` emit (Go doors package consumes it).

**DorgeshKaanRichChest (`DorgeshKaanRichChest.Thieving.js`):**
- Chest loc `dorgesh_rich_chest_closed` (resolve via `GetLocId` at
  load); 8 placements, first + second floors. Gates: max Thieving
  level ≥ 78 (unboostable — `MaxLevel`, `skills.go:916`), lockpick or
  hair clip, inventory not full. Attempt: face chest, sound 2419,
  `You attempt to pick the lock.` + `You manage to pick the lock.`
  (spam), keyed task (`task.Key = player.Index`); tick 1 busy varbit
  1; tick 2 `You open the chest.` + sound 52; tick 4 loot (anim
  `human_lockedchest`, `You find treasure inside!`, chest → open,
  650 XP, `diary:task` emit for the elite Lumbridge task — no Go
  consumer); tick 7 chest → closed-empty + busy 0; empty → full
  again after 499 ticks (per-chest, tracked by tile key). An attempt
  ends without loot if the player moves/dies/logs out or another
  player empties the chest first (checked every tick). Elite wire:
  2 cave goblin wire when the elite Lumbridge diary is complete
  (`diary:is-complete` — no Go answerer → false → 1 wire). Overflow:
  a wire that does not fit lands on the ground under the player
  (ground-item register — via the `cmd/server` ground-item seam;
  verify the accessor at port time, or fall back to the drops
  package's register path).

**SoulChest (`SoulChest.Thieving.js`):**
- Chest loc `sw_dungeon_thieving_chest_closed` (+ `_open` variant).
  Gates: Thieving ≥ 28, not already attempting, `ObstacleRunner.isBusy`
  false. Attempt: face chest, outcome rolled up front (chart -23/153,
  +26 both with a lockpick; fail → 1/6 trap); the step list runs
  through the runner (see §1.6). Ticks from the click: 0 attempt anim
  (`human_lockedchest`) + sound 1243 + attempt spam; 1 busy varbit 1;
  unlock at 2: open anim + sound 52 (delay 10), `You manage to unlock
  the chest.`; 3: `You steal some loot from the chest.`, loot + 150 XP
  + chest open (shared: other players' loots open it meanwhile); 4:
  sound 51 (delay 15); 5: chest closed + busy 0. Fail at 2: sound 2402
  + fail spam + busy 0. Trap at 2: as fail + cast anim
  (`human_castteleport`), teleport gfx (height 92), area sound 200
  (radius 10); 4: trap spam; 5: busy 0 + teleport to a random walkable
  tile of 2321-2327 × 2930-2936 (walkable per `RegionManager.blocked`
  — Go: `CanMove`-adjacent check; verify the exact Go accessor at
  port time, or precompute the walkable set from the cache at load).
  Loot fit is checked when it lands (whole-item fit via
  `GetAddableAmount`); a medium clue the player cannot hold
  (`treasure-trails:can-receive` — no Go answerer → allowed) is no
  loot. `chest:opened` emit (no Go consumer).

### 1.5 Cross-deps (all fail-open in Go unless noted)

- `quest:is-complete` / `quest:get-stage`: no Go answerers. Pickpocket's
  `questComplete` reads the `quest.<key>.stage` attribute when no
  answer — Go attributes have no such key, so the quest-gated targets
  (cave goblin, Fremennik citizens, vyres, both elf groups) are
  **locked in Go until quests exist** (fail-CLOSED, the honest port
  of TS's attribute fallback). The Dig Site `rateAfterQuest` likewise
  stays at the base rate. Blackjack's Feud stage gate fails closed
  the same way (stage 0 < 9).
- `diary:is-complete` / `diary:task`: no Go answerers — Dorgesh wire
  stays 1, diary task emit-only.
- `treasure-trails:*`: no Go answerers — `can-receive` returns null,
  not false, so the SoulChest medium clue is allowed (fail-open, as TS).
- `skillcape:has-perk`: no Go answerer — no +10% cape bonus.
- `greegree:form`: no Go answerer — Ape Atoll stalls never refuse for
  monkey form (fail-open, as TS with no answer).
- `equipment:effects`: Go HAS a consumer — the rogue set text (enum
  3047, text 22) is firable.
- `storage:gather` / `seed-box:gather` / `rune-pouch:gather`: no Go
  answerers — gems/seeds/runes always land in the inventory (the
  `stored: 0` path).
- Shadow Veil (`ArceuusSpells.hasShadowVeil`): Arceuus NOT STARTED —
  no veil in Go, the avoid never fires.
- `retribution:trigger`: no Go consumer — the stun-death guard is
  registered but never consulted.
- `thieving:pickpocket-target` / `thieving:loot` / `thieving:done`:
  in-plugin only (Blackjacking consumes the first; leagues consume
  the others — no Go consumers).
- `door:open`: Go doors package consumes it — firable.
- `player:world-input`: Go emits it (`listeners.go`) — the HAM
  cancel wires to it.
- `loc-teleports:arrived`: **no Go equivalent** — the HAM varbit
  reset on arrival is not portable (§6).
- `chest:opened`, `coin-pouch:opened`, `loot-tracker:add-npc`:
  emit-only in Go.

### 1.6 The ObstacleRunner trap — SoulChest boundary (stated, not silent)

The survey's trap line says Thieving "pulls
`agility/ObstacleRunner.Agility.js` (474) via its Guild/SoulChest
units". **In this tree there is no Thieving Guild unit** — `ls`
shows 8 files and the only `ObstacleRunner` require in the whole
Thieving entry is `SoulChest.Thieving.js:26`. The trap is SoulChest
only, and it is small: SoulChest uses exactly three Runner calls —
`isBusy(player)`, `init(api)` once, and `run({player, object}, steps,
{keepAnimation, onFinish})` — over a declarative step list whose
step kinds are: `{anim}`, `{sound}`, `{msg}`, `{wait}`, `{varbit}`,
`{gfx}`, `{areaSound}`, `{tele}`, `{run}`.

**Decision: port SoulChest in full with a minimal step-runner seam
inside the thieving package — do NOT port ObstacleRunner.**
The runner (`internal/content/thieving/steprunner.go`, ~150 lines)
executes SoulChest's step list on the world's task manager (1-tick
steps, `keepAnimation` + `onFinish(completed)` semantics, busy
tracking per player). It is NOT the generic Agility engine: no
force-movement, no crossing/hold logic, no `agility:crossing-until`,
no Agility XP, no obstacle definitions. The full 474-line
ObstacleRunner (force direction, step-towards, crossing windows) is
Agility's engine work and lands in Phase 58. The seam is named and
documented as SoulChest-scoped so Phase 58 does not mistake it for
the ported runner.

## 2. Go seams (verified this phase)

| Need | Go seam | Location |
| --- | --- | --- |
| NPC interaction by name | `api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler)`; loop over names for the TS plural | internal/plugins/npcinteraction.go:294 |
| NPC event fields | `NpcInteractionEvent{Player, NPC, NpcID, DefinitionName, Action, ClickType, Handled}` | internal/plugins/npcinteraction.go:59 |
| Item action by name | `api.OnItemActionNamed(name, actions, nil)` | internal/plugins/itemaction.go:254 |
| Object interaction | `api.OnObjectInteraction(name, actions)`; `ObjectInteractionEvent{Player, Object, ObjectID, ClickType, Option, HasOption, Location, Handled}` | internal/plugins/objects.go:154 |
| Before-object hook | `api.OnBeforeObjectInteraction(handler)` | internal/plugins/objects.go:573 |
| Login / logout | `api.OnPlayerLogin` / `api.OnPlayerLogout` | internal/plugins/api.go:131/145 |
| Custom events | `api.OnCustomEvent` / `api.EmitCustomEvent` | internal/plugins/api.go:249 |
| Persist attributes | `api.PersistAttribute(key, default)` | internal/plugins/api.go:304 |
| Click delay | `player.ClickDelayElapsed(ms)` / `player.ResetClickDelay()` | internal/game/forcemovement.go:72-85 |
| Skill levels / XP | `player.Skills().CurrentLevel(game.SkillThieving)` / `MaxLevel` / `AddExperiences(skill, xp int)` | internal/game/skills.go:455/899/916; `SkillThieving` at skills.go:186 |
| Stun | `game.StunTicks(character, ticks, force, message)` — **graphic skipped** | internal/game/combat_factory.go:1417 |
| Timers | `player.GetTimers().GetTicks(game.TimerKeyStun)`; `npc.GetTimers().Registers(game.TimerKeyAttackImmunity, 10)` / `Registers(game.TimerKeyStun, 6)` | internal/game/timers.go:134/351 |
| In combat | `game.InCombat(character)` | internal/game/combat_factory.go:788 |
| NPC attack | `npc.GetCombat().Attack(player)`; `npc.GetCombat().Reset()` | internal/game/combat.go:304/378/885 |
| NPC face / follow | `npc.SetPositionToFace(loc)`; `npc.SetFollowing(target)`; `player.SetPositionToFace(loc)` | internal/game/npc_interaction.go:259/325; player_facing.go:46 |
| NPC anims | `npc.GetAttackAnim(target)`; `mobile.GetBlockAnim()`; `player.PerformAnimation(id, 0)` | internal/game/mobile_animation.go:385/470; player.go:712 |
| Force chat | `mobile.ForceChat(text)` | internal/game/chat.go:41 |
| Sound | `game.SendSound(player, game.NewSound(id, 1, 0, 0))` | internal/content/herblore/herblore.go:544 |
| Spam message | `player.SendTypedMessage(chatTypeSpam, text)` (verify the constant name at port time — bankflows.go:670 precedent) | internal/game/bankflows.go:670 |
| Hit queue damage | `target.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{...})` | internal/game/combat.go:355; combat_hitqueue.go:1274 |
| Tasks (keyed) | `game.NewTask(delay, func(cycle int64) bool)`; `task.Key = player.Index`; `tm.Schedule(task)`; `tm.CancelTasks(player.Index)` | internal/game/task.go:42/84; herblore.go:578-605 |
| Task manager seam | package `taskManager()` resolving lazily (herblore precedent) | internal/content/herblore/herblore.go:558 |
| Object swap | `api.GetObjectManager()` → `ObjectManagerAPI.Register/Deregister(obj, true)` | internal/plugins/objects.go:895; internal/game/objects.go:1024/1094 |
| Door open emit | `api.EmitCustomEvent("door:open", payload)` — doors package consumes | internal/content/doors/doors.go:260 |
| Gameval resolution | `cache.CacheDefinitions.GetObjId / GetLocId / GetSeqId / GetVarbitId / GetNpcId` via an `IDResolver` + `LoadFromCache` | internal/cache/facade.go:744-766; herblore/tables.go:672 |
| NPC names | `CacheDefinitions.GetNpcNames()` → `map[int]string` (slayer `Tables.NPCName` precedent) | internal/cache/facade.go:863 |
| Varbit send | session `SendVarbit(id, value)` via a sender interface (slayer `slayer.go:497` precedent) | internal/content/slayer/slayer.go:497 |
| Varbit read | session `VarbitReader` interface (crafting `helpers.go:61-76` precedent) | internal/content/crafting/helpers.go:61-76 |
| Inventory | `player.Inventory()`: `Items`, `SetItem`, `Delete`, `Adds`, `GetAmount`, `GetAddableAmount`, `Full`, `Contains`, `GetFreeSlots`, `RefreshItems` | internal/game/container.go |
| Equipment | `player.Equipment().ItemAt(game.WeaponSlot/HandsSlot/AmuletSlot/CapeSlot)`; item name via `player.ItemName(id)` (verify accessor at port time) | internal/game/equipment.go:33-39 |
| Bank (clue check) | `player.Bank(tab)` / `player.BankCount()` | internal/game/player.go:618/630 |
| LOS check | `game.WithinApproachDistance(source, dest, range)` — bounds distance + open projectile line | internal/game/combat_range.go:336-353 |
| Region move check | `RegionManager.CanMove(sx, sy, ex, ey, level, xLen, yLen)` — no area parameter | internal/game/regions.go:750 |
| Members world | Package `SetMembersWorld(bool)` + `cmd/server` wiring (firemaking/slayer precedent) | internal/content/firemaking/firemaking.go:371-379 |
| Plugin registration | `plugins.Register(Plugin)` in `init()`, `plugins.Plugin{Name, Description, Members: true, Register}` | internal/content/slayer/slayer.go:425-446 |
| **NEW seam — NpcsNear** | `World.getNpcsNear` is NOT ported (`visibility.go:49`). The thieving package takes an adapter-installed `NpcsNear(loc, radius, area)` func (nil = no guards, fail-open); `cmd/server` implements it over `world.NPCs().All()` with a Chebyshev filter + area match. Names via `GetNpcNames()`; attackable via the `interface{ IsAttackable() bool }` assertion (`combat_factory.go:742` precedent). | — |
| **NEW seam — cycle** | Pickpocket's `caughtAt` needs the world cycle. The package takes a `cycle func() int64` seam installed by `cmd/server` from `world.ProcessCycle()` (`world.go:446`); nil = fall back to the click-delay clock. | — |
| **NEW seam — ground drop** | Dorgesh wire overflow drops the item under the player. Resolve the ground-item register accessor at port time (drops package path or a `cmd/server` seam); if no accessor exists, the overflow stays in the inventory when it fits and is dropped only when a seam lands — document the outcome in §7, do not invent a path. | — |

## 3. Scope boundary (stated, not silent)

IN SCOPE — the Thieving entry plugin in full: all 8 units
(Pickpocket, CoinPouch, Stalls, Blackjacking, HamTrapdoor,
ArdougneCastleDoors, DorgeshKaanRichChest, SoulChest) + the minimal
SoulChest step-runner seam (§1.6), all 26 pickpocket targets, all
stalls (mainland + Ape Atoll + Port Roberts + Mor Ul Rek), the
`thieving:pickpocket-target` answerer, and the `equipment:effects`
rogue-set answerer.

NOT IN SCOPE — do not silently include these:
- The full 474-line `ObstacleRunner.Agility.js` — Agility's engine
  work, Phase 58 (§1.6). The step-runner is SoulChest-scoped, not a
  generic port.
- The H.A.M. trapdoor Climb-down transport — no such transport exists
  in Go; pick-lock only (§1.4).
- `loc-teleports:arrived` — no Go equivalent; the HAM varbit reset on
  arrival is not portable (§6).
- A Thieving Guild unit — **none exists in this tree** (the survey's
  "Guild/SoulChest" phrasing is SoulChest only, §1.6).
- Quests (The Feud, Death to the Dorgeshuun, The Fremennik Trials,
  Sins of the Father, Mourning's End, Song of the Elves, Children of
  the Sun, The Dig Site) — the gates fail closed per §1.5; quests
  stay deferred per Tyler.
- Diaries (Ardougne, Lumbridge & Draynor elite) — no diary system in
  Go; the Ardougne +10% success and elite wire stay off.
- No other skills, no Bank PIN/capacity, no Woodcutting Guild, no
  Arceuus, no bundle/tsps-main/fork changes, no gateway work (parked).

## 4. Port design

### 4.1 Package layout (`internal/content/thieving/`)

- `thieving.go` — package singleton + `Plugin` value + `Register`
  (slayer.go:425-446 precedent), shared state (`Tables`, `members`,
  `api`, `emit`, `taskManager()`, `cycle()`, `npcsNear` seam),
  `SetTables` / `SetMembersWorld` / `SetWorldSeams` installers for
  `cmd/server`.
- `tables.go` — transcribed tables (`targetRows` with 183 loot rows,
  `stallRows`, `soulLootRows`, `dorgeshLootRows`, `blackjackCharts`)
  with `pickpocketing.json` / TS line citations per row group;
  `IDResolver` + `Load` / `LoadFromCache` (firemaking tables.go:349
  shape), failing closed with every missing gameval listed.
  Resolved indexes: targets by NPC name, targets by NPC id (the
  `ids` listings), stalls by object name + by loc name, pouches by
  item id.
- `common.go` — `successChance(low, high, level)` (skilling chart),
  `rateOf`, `roll`, `level` / `maxLevel`, `questComplete` /
  `questStage` (tri-state, §1.5), `diaryComplete`, `hasSkillcapePerk`,
  `spam` / `message` / `mesbox`, `sound` / `animate`, `grantXp`
  (tenths + epsilon, §4.3), `wornName`, `forceAdd` / `fits`.
- `pickpocket.go` — target lookup, gates, attempt + outcome tasks,
  loot roll/give, gloves/necklace wear + Check, repeat.
- `coinpouch.go` — `pouchCoins`, Open / Open-all.
- `stalls.go` — stall tables, attempt + finish, guard lookout,
  merchant marking, depletion/respawn, login/logout.
- `blackjacking.go` — ready/lure/knock-out, unconscious state,
  pickpocket-target consumer.
- `hamtrapdoor.go` — entrance check, pick-lock loop, varbit 235.
- `ardougne.go` — castle doors, trap/lock rolls, `door:open` emit.
- `dorgesh.go` — rich chests, per-tile empty/respawn state.
- `soulchest.go` — chest, outcome roll, step list, loot fit, trap.
- `steprunner.go` — the SoulChest-scoped step executor (§1.6):
  step kinds anim/sound/msg/wait/varbit/gfx/areaSound/tele/run,
  busy tracking, `keepAnimation`, `onFinish(completed)`.
- `events.go` — the `thieving:pickpocket-target` emit shape +
  `equipment:effects` answerer + payload types
  (`PickpocketTargetRequest`, `ThievingSuccessEvent`,
  `ThievingLootEvent`, `ThievingDoneEvent`).
- `thieving_test.go` (+ table tests) — unit tests against fake seams
  (fake task manager, fake emit, fake inventory via real `game`
  containers where cheap), following the fletching/cooking test shape.

### 4.2 Data transcription

- A generator script (kept OUT of the repo, in `/tmp` or the smoke
  root) reads `pickpocketing.json` and emits the Go row literals; a
  round-trip check re-parses the Go tables and diffs them against the
  JSON (Slayer §4.2 precedent). Gameval names are transcribed
  verbatim; ids resolve at load, never hardcoded.
- **First step of implementation: a temp cache probe** (Phase 54
  precedent — probe deleted after use) resolving EVERY gameval name
  the port needs: stall reward keys (e.g. `CAKE` → obj name), stall
  object names + empty counterparts (`FISH_STALL`, `MARKET_STALL_7`,
  `BAMBOO_DESK`, …), chest loc names
  (`sw_dungeon_thieving_chest_closed/_open`,
  `dorgesh_rich_chest_closed/_open/_closed_empty`), `door_283`,
  seqs (`human_pickuptable`, `human_lockedchest`, `human_openchest`,
  `human_castteleport`, `human_blunt_pound`, `human_unconscious`,
  `human_ready`), spotanim `teleport_casting`, varbits (`busy`,
  `marketthief_*`), NPC ids (Bandit 7-10, Menaphite Thug ×2), and
  the Thieving pickpocket/stun sounds. Any failure is a data gap to
  report, not a silent skip.
- Stall rewards are `ItemIdentifiers` keys in TS; the generator maps
  each key to its cache obj name (lowercase, underscores) and the
  probe verifies it. The Port Roberts / Mor Ul Rek stalls are keyed
  by cache loc name (`port_roberts_market_stall_veg`, …,
  `tzhaar_shopcounter_gem/_ore`) via `GetLocId` at load.

### 4.3 XP (tenths + truncation)

- Pickpocket + stall XP values are fractional in TS (14.5, 22.2,
  46.8, 28.5, 38.5, 49.5, 129.5, 306.9, 353.3, …). Tables store
  **tenths**; grants use the Phase 53 epsilon form
  (`floor(float64(tenths)*multiplier + 1e-6)` then `/10`) so a
  multiplied grant never loses a whole XP to float error — and the
  plain grant truncates (14.5 → 14), the same class as Herblore
  gap 38 (fractional XP truncates to whole XP in Go; TS stores
  tenths). Documented in §6, not fixed here.
- Blackjack knock-out pays a flat 10 XP; HAM success 3.8 / failure
  0.5 (0.5 truncates to 0 — same class); Ardougne doors 50;
  Dorgesh 650; SoulChest 150.

### 4.4 Timing (task semantics)

- Pickpocket attempt + caught tasks are **unkeyed** (`game.NewTask`
  with no `Key`): a new click must not cancel a resolving attempt
  (TS comment, `Pickpocket.Thieving.js:430/465`). The repeat is
  **keyed** (`task.Key = player.Index`) so a walk/click ends the
  chain. Stall finish + Dorgesh + HAM loops are keyed to the player.
  SoulChest steps run through the step-runner, which owns its own
  busy flag + `onFinish`.
- Tick offsets follow the TS captures: pickpocket success resolves
  on the next tick (workman: 3); the stun lands a tick after the
  failure, damage a tick after that; SoulChest unlock at tick 2,
  loot at tick 3, close at tick 5; Dorgesh busy 1 / open 2 / loot 4 /
  empty 7; HAM attempt resolves at tick 9.

### 4.5 Wiring (`cmd/server/thievingwiring.go`, firemaking/slayer precedent)

- New file `cmd/server/thievingwiring.go` (Herblore wiring precedent)
  installing the package: tables via `LoadFromCache`, members flag,
  task-manager + cycle + npcsNear seams from the world, then
  `plugins.Register`.
- `internal/content/thieving` must not import `cmd/server` (layering);
  all world access goes through the installed seams.

## 5. Verification plan

### 5.1 Unit tests

- Table round-trips: all 26 targets + 183 loot entries re-parsed
  against `pickpocketing.json`; stall tables (24 + 9 + 2) re-checked
  against the TS literals; SoulChest 20-row / Dorgesh 15-row tables
  sum-checked (200 / 15).
- `successChance` chart values at levels 1/50/99 for man (180/240),
  TzHaar-Hur (-200/200, negative low clamps), SoulChest (-23/153
  ± lockpick), HAM (10/250, 60/254), blackjack (80/240, 78/240),
  Ardougne trap (200/270) + lock (4/40).
- `targetFor` id-first-then-name (desert vs Pollnivneach bandits by
  id 695/734/736); `messageName` (ham ids, master farmer, properNames);
  `rollLoot` first/table/clue branches with a fixed RNG; `giveLoot`
  rogue-double + pouch + overflow paths; gloves/necklace wear tables;
  `pouchOpen` fit math (frees-slot rule); stall `randomReward`
  weights + onyx pre-roll; `emptyStallId` mapping; SoulChest
  `successChance` + `rollLoot` weights; step-runner step execution
  order (anim/sound/msg/wait/varbit/tele/run) + `onFinish(false)`
  resetting busy.
- Plugin wiring test (`cmd/server/pluginwiring_test.go` precedent):
  the Thieving plugin registers without error and the package
  installs its tables.

### 5.2 Live verification (`/home/hatch/smoke56/`, port 47156)

Copy `/home/hatch/smoke55/` to `/home/hatch/smoke56/` (same harness
shape: `main.go`, `modes.go`, `run_smoke56.sh`, fresh server per leg,
port 47156; never touch live36 on 43594). Harness notes carried
forward: `waitChat` matches ANY past chat — wait for the specific new
message; seed unstackables one per slot (Phase 55 finding);
type-655 goblins spawn only at (2955,3507)/(2964,3511) — the
Phase-50-grounded goblin is type 3036 at the Lumbridge goblin house
(3185,3244); finish a session before reseeding (a second login while
the first is live is rejected). Legs (resolve exact tiles/object ids
with the §4.2 cache probe at port time):

- **pickpocket** — Man in Lumbridge (level 1): attempt line, success
  loot (3 coins → pouch), XP; a failure leg is chance-based — assert
  the fail line + NPC catch line when it happens, or force it with a
  level-1 target at high level… (work out at port time; do not fake
  the roll server-side).
- **levelgate** — level 1 vs a level-40 Guard: mesbox refusal.
- **coinpouch** — seed pouches, Open one + Open-all, coin totals.
- **stalls** — Bakery stall (Varrock): steal, reward + XP, depletion
  to the empty stall + respawn; guard lookout: steal with a guard in
  sight → shout + attack (resolve the guard's tile at port time).
- **blackjack-refusal** — Bandit in Pollnivneach: Knock-Out refused
  by the Feud gate (stage 0) — the only live-reachable path (§1.4).
- **ham** — trapdoor (3166,3252,0): locked message, pick-lock
  attempt message + (on success) varbit 235 + 3.8 XP; failure drains
  Thieving by 1 (chance-based — run attempts until one of each
  outcome is observed, or assert the attempt path + drain on a
  failure when it happens).
- **ardougne** — castle door (2572,3288,1), level 61: Open refused
  (`locked from this side`), Pick-lock resolves (trap damage and/or
  lock result observed; 50 XP on success).
- **soulchest** — Isle of Souls chest: attempt line, unlock/fail/trap
  outcomes (chance-based — observe at least one unlock live; the
  trap teleport lands in 2321-2327 × 2930-2936).
- **dorgesh** — rich chest: lockpick gate, attempt lines, loot + 650
  XP, chest → open → empty → full after 499 ticks (assert the
  empty transition live; the 499-tick refill is asserted by the
  unit test + a short live wait if the harness allows, otherwise
  recorded as live-unobserved).
- **regression** — Phase-50 goblin (type 3036, 3185,3244) still drops
  loot on death; pickpocket still works after the other units land.

## 6. Residuals (to be confirmed at port time; none silent)

(a) Blackjack Knock-Out / Lure unreachable in Go until quests exist
    (Feud stage 9 gate fails closed); only the refusal is
    live-verifiable. The unconscious-pickpocket consumer is likewise
    unreachable without a knock-out.
(b) Quest-gated pickpocket targets locked in Go (cave goblin,
    Fremennik citizens, vyres, both elf groups); Dig Site
    `rateAfterQuest` stays at base rates.
(c) Ardougne +10% diary success and elite Dorgesh wire (2) off —
    no diary system in Go.
(d) HAM Climb-down transport NOT STARTED (no such transport in Go);
    `loc-teleports:arrived` has no Go equivalent.
(e) Stun graphic skipped by Go `StunTicks` (pickpocket stun shows no
    graphic; the "You've been stunned!" message + damage are ported).
(f) Fractional XP truncates to whole XP in Go (same class as Herblore
    gap 38): pickpocket 14.5 → 14, HAM failure 0.5 → 0, etc.
(g) Shadow Veil avoid never fires (Arceuus NOT STARTED).
(h) `storage:gather` / `seed-box:gather` / `rune-pouch:gather` have no
    Go answerers — gems/seeds/runes always land in the inventory.
(i) Gem-bag / seed-box / rune-pouch overflow and the Dorgesh wire
    ground-drop depend on the §2 ground seam — outcome recorded in §7.
(j) Guard lookout radius (5) is flagged as a shortcut in TS
    ("verify the exact radius against a live stall capture") — the
    port follows the TS constant; LOS uses `WithinApproachDistance`
    (bounds distance + projectile line) rather than TS's
    `canProjectileAttackBounds` over the near-query set — a small
    distance-metric deviation, recorded here.
(k) `RegionManager.CanMove` has no area parameter in Go (Ardougne
    already-open check) — castle doors are never instanced, so the
    check is equivalent in practice.
(l) Dorgesh 499-tick refill live-unobserved if the harness cannot
    wait it out (see §5.2).
(m) SoulChest trap-tile walkability: verify the Go accessor at port
    time (or precompute from the cache at load).
(n) No full OSRS parity claimed. No verbatim import used.

## 7. Live verification record

smoke56, port 47156, fresh server per leg, 2026-11-29: 11 of 11
legs PASS, 68 checks, 0 failures.

- pickpocket 8/8 — man 3106 at (3284,3199,0): first attempt
  failed + stunned, second succeeded; pouch 22521 in the live
  inventory and the save, 8 XP. The man has no `lootLines:
  "count"` in pickpocketing.json, so neither TS nor Go emits a
  loot line — the leg's "You steal 3 coins." check was removed.
- fail 4/4 — fail line, "You've been stunned!", stun damage [1].
- picklevelgate 3/3 — guard 5418 level-40 refusal mesbox on the
  wire, 0 XP.
- coinpouch 8/8: Open pays 3 coins
  (pouches 3→2), Open-all pays 6 more (coins 9, pouches 0),
  save agrees.
- stalls 11/11 — safe steal from the bakery stall (steal line,
  empty 634, restock, 16 XP, 1 good in the save) + the guard
  lookout (guard in range, caught theft pays no loot line, the
  guard attacks for damage, caught theft pays no XP).
- blackjack 4/4 — the spawned thug is the untransformed 6138
  (no "Knock-Out" action: varbit-340 transforms are never
  evaluated at spawn); the option-5 click falls through to the
  engine's "Nothing interesting happens." fallback, no Feud
  refusal, 0 XP. The Feud refusal is unit-covered.
- ham 3/3 — "This trapdoor is locked.", pick-lock opens the
  trapdoor (varbit 235), 3 XP.
- ardougne 4/4 — locked line, pick-lock opens the door
  (LOC_DEL), 50 XP, the player walks through to (2572,3287,1);
  a trap hit landed mid-run ("You trigger a trap and take
  damage.").
- soulchest 5/5 — trap landed at (2323,2932,0), unlock + loot
  line on the wire, 150 XP, loot in the inventory.
- dorgesh 8/8 — lockpick refusal, attempt + pick lines, loot
  line, chest opens (22683) then empties (22682), 650 XP, loot
  in the inventory.
- regression 10/10 — the smoke55 regression leg, unchanged
  (woodcutting/firemaking/goblin-drop/Prayer bury chain).

Live-found bug fixed in-phase (engine): the H.A.M. trapdoor was
unclickable — the vars seam was not installed, so the varbit-235
multiloc 5492 (default last transform -1) resolved to nothing and
`Find` dropped every click. Fixed by installing `sessionVarsReader`
in the registry wiring + the listener's `ObjectForPlayer` and the
hub's `objectDefinitionResolver` (see PORT_STATUS phase-56
paragraph). The examine seam still resolves with a nil reader.

Corrected leg premises (server correct throughout): coinpouch
Open-all clicked the emptied slot 0; stalls west tile has the
stall on the guards' projectile line (south-east corner instead)
and NPC melee never lands on a stationary target (smoke52 White
Knight precedent — walk-away shape); `ReplaceInPlace` emits no
LOC_DEL, so the 634 LOC_ADD is the depletion proof; blackjack
fall-through is the "Nothing interesting happens." fallback, not
silence; the SoulChest trap says "You fail..." before the trap
line; the Dorgesh seed was on the room's west wall tile.

Residual outcomes (§6): (i) the Dorgesh loot fit the inventory
live — the ground-drop path stays live-unobserved; (l) the
499-tick refill was not waited out — live-unobserved; (m) the
trap-tile walkability is verified live (landing (2323,2932,0)).
