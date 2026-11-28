# Phase 52 — Prayer skill: burying bones, scattering ashes, prayer-book interface, altar recharge

## Status
- Survey: DONE (coordinator, 2026-11-28). Port: NOT STARTED.
- Tyler picked this phase 2026-11-28 ("Let's do prayer before herblore" — Prayer is Phase 52, Herblore Phase 55 after Firemaking/Slayer).
- Baseline: HEAD 09e21f8 (Phase 51: 5,383 tests, 36 packages).

## 1. Scope boundary (stated, not silent)

The Prayer **entry plugin** (`Prayer.plugin.js`, 355 lines) is ONLY burying bones and
scattering ashes plus four custom events — it is not the whole skill. The prayer combat
surface (30 prayers, conflicts, drain) already exists in Go (`combat_prayer.go`, Phase 16)
but its **interface layer** (tab clicks, level gates, varbit glow, `prayer:activated`)
does not, and the **altar recharge** half lives in a separate plugin
(`objects/Altars.plugin.js`, 302 lines), most of which is spellbook switching. This phase
lands the three pieces that together are "the Prayer skill":

1. **Prayer.plugin.js in full** — burying (one-per-click + sequential), scattering
   demonic ashes, ground-only bones, and the `prayer:bury` / `prayer:bone` /
   `prayer:bone-restore` / `prayer:buried` custom events.
2. **The prayer-book interface** — widget group 541 clicks → `togglePrayer` with the
   `canUse` level gates, varbit glow sends, upgrade varbits, `prayer:activated` event.
   The drain loop itself is already wired (`player.go:1125-1127` calls `ProcessDrain`).
3. **The prayer-recharge altar actions** from `Altars.plugin.js` — `prayerAltar`,
   `prayAtChaosAltar`, `natureAltar`, `prayAtShrine` (+ `Shrine of Ralos` Bask, which
   is a one-line registration to the same handler). Diary-task events are emitted as
   custom events with no consumers yet (same pattern as NpcDrops' `npc-drops:*`).

What does NOT land (separate entries / follow-ups, listed as residuals in §6):
- **PrayerUnlocks** (314 lines, members) — scroll-reading unlocks for Rigour/Augury/
  Preserve/Deadeye/Mystic Vigour + the Zeal replacement. Needs `quest:is-complete`
  (no Go producers) and `onPrayerDisabled` (not started). Zeal has no button of its
  own (buttonId -1); the Piety-slot replacement stays with PrayerUnlocks.
- **BoneAltars** (239 lines, 269 true) — offering bones at altars for 2.5x/4x XP; it
  consumes the `prayer:bone` answerer built here.
- **BarbarianPyres** (266), **Ectofuntus** (747) — separate entries; Ectofuntus owns
  the `bonemeal` rows of `bones.json` (NOT transcribed here — see §2.1).
- **Quick Prayers** (426-line `QuickPrayers.ts`) — the orb + selection UI. The save
  shape already exists in Go (30 slots, `persist/apply.go:928-934`); the runtime
  (selecting prayers into slots, orb toggle, quick-prayer varbits) is a second
  interface surface and stays a follow-up.
- **Spellbook-switching altars** (Ancient/Lunar/Dark/Occult + Jaldraocht) — Magic
  content, quest-gated (`SpellbookLocks`); the Jaldraocht altar also drains Prayer
  to 0. Follow-up under Magic, not this phase.
- **onPrayerDisabled hub family** — no content registers it yet; the `Hooks.PrayerDisabled`
  seam already exists and `ActivatePrayer` already consults it. The family itself is
  a residual, not a blocker.

## 2. Survey (grounded, file:line citations)

### 2.1 The Prayer entry plugin (upstream)
`~/tsps-bfd81e3/server/plugins/skills/Prayer.plugin.js` (355 lines, F2P):
- Data: `data/bones.json` (76 lines; **37 bone rows** + 31 bonemeal rows) and
  `data/ashes.json` (10 lines; **5 ash rows**). Rows are keyed by obj gameval
  (`bones`, `dragon_bones`, `fiendish_ashes`, …) and resolved to item ids at first
  use via `CacheDefinitions.getObjId` (`Prayer.plugin.js:52-60`, `rowsByItemId`).
  Bone fields: `xp` (burying), `restore` (Prayer points given back only when a
  `prayer:bone-restore` subscriber answers — see below), `bonemeal` (Ectofuntus),
  `groundOnly` (bull bones 40 XP, giant bones 150 XP — handled on the ground, never
  in inventory/altars/Ectofuntus), `crush: false` (bonecrusher skips; dorgesh
  curved/straight bone), `level` (superior dragon bones need 70 Prayer),
  `blessed`/`shards` (Ralos' Rise — not this phase). Ash fields: `xp` only
  (Fiendish 10, Vile 25, Malicious 65, Abyssal 85, Infernal 110); ashes restore
  no Prayer and cannot be offered at altars.
- **No verbatim import is needed.** The tables are small and transcribing their
  values into Go source with line citations is normal porting methodology (Phase 33
  precedent). Item ids resolve at load through the Go cache's `GetObjId`
  (`internal/cache/facade.go:771`), the exact equivalent of TS `getObjId` — the
  content must resolve lazily like TS (`rowsByItemId` builds the map on first use),
  never hardcode ids. The `bonemeal` rows are Ectofuntus data: do NOT transcribe
  them; the Ectofuntus phase transcribes them with its own citations.
- `buryBone` (`Prayer.plugin.js:224-245`, via `onItemFirstAction`): click-delay
  1200 ms (`BURY_DELAY_MS`, two ticks), slot must still hold the item, level gate
  with the message `You need a Prayer level of N to bury these bones.`, then
  `buryOnce` (default) or `burySequence` (when the `Prayer:sequentialBurying`
  plugin config is true, default false).
- `buryOnce` (284-299): `stopSkillable`, interface removal, consume the bone with
  the dig message `You dig a hole in the ground...`, animation 827
  (`human_pickupfloor`), `Sound.BURY_BONES`, XP; `You bury the bones.` arrives on
  the NEXT tick via a 1-tick `CountdownTask`. Both messages are on the SPAM
  channel; the animation/sound/XP/bone come on the click's tick.
- `burySequence` (301-368): the clicked bone, then every eligible bone left in the
  inventory in slot order, one every two ticks, until the player does anything
  else. `stillBurying` (247-252): registered, alive, same tile, movement queue
  empty, no force movement. Registered as a cancellable skilling action
  (`player.setSkill(action)`, `cancel: () => task.stop()`); a level-up pauses it
  (`pauseBurial` via `pauseForLevelUp`, `level-up:popup-opened`). Members-world
  check skips members items on F2P worlds.
- `scatterAshes` (370-397, via `onItemFirstAction`): same 1200 ms click delay;
  resolves on the click's tick (no next-tick message): animation 2295
  (`farming_ingredient_sprinkle`), sound 2444 (`farming_sprinkle`), spam
  `You scatter the ashes.`, XP, no restore. No spotanim.
- `prayer:bury` (`buryRequest`, 126-134): a bone buried without the spade (the
  bonecrusher) or ashes scattered (a league fragment); `ashes: true` takes only
  ashes; `crushed` skips `crush: false` bones and all ashes; `scale` multiplies
  the XP (default 1); sets `handled` when the item is a bone/ashes.
- `prayer:bone` (`boneRequest`, 137-139): sets `bone` to the bone's row when the
  item is a bone (inventory bones only — `groundOnly` rows answer null); BoneAltars
  is the consumer.
- `prayer:bone-restore` (`restorePrayer`, 98-109): emitted after every burial with
  `{player, itemId, points: bone.restore, restore: 0}`; the subscriber (Catacombs
  of Kourend, dragonbone necklace) sets `restore` once so two sources never stack.
  **With no subscriber, `restore` stays 0 and nothing is restored — a plain burial
  does NOT restore Prayer points.** Do not implement a default restore.
- `prayer:buried` (emitted by `consumeBone`, 262-268): `{player, itemId}` on every
  hand burial; no Go consumer yet.
- Ground-only bones: `takeGroundOnlyBones` (`onGroundItemPickup`, 142-150) —
  handled + `I don't think those will fit in my backpack...`; `buryGroundOnlyBone`
  (`onGroundItemClick(itemId, 3, ...)`, 160-187) — deregister the ground item,
  animation 827, `Sound.BURY_BONES`, XP; asks first via a 3-option
  `sendMultiChatboxPrompt` (`Bury the bones? (This grants Prayer XP)` /
  Yes / No / `Yes, don't ask me again`) unless the persisted attribute
  `giant-lairs:bury-without-asking` is true (`persistAttribute`, default false);
  `preventGroundOnlyBoneTransfer` (`ground-items:take`, 152-155) — `allow = false`;
  `preventGroundOnlyBoneTelegrab` (`magic:can-telekinetic-grab`, 157-159).
- Interrupts: `stopBurial` on logout/disconnect/death; `interruptBurialForItem`
  (`onCanUseItem`, 200-203) — any item use except the `bonus` action stops a
  burial in progress.
- XP is fractional (4.5, 5.3, 15.1, 21.2 …). Go's `SkillManager` stores
  experience in **tenths** (`internal/game/skills.go:488+`, "the tenths step keeps
  tenths and drops the rest") — transcribe XP as tenths (4.5 → 45) and call
  `AddExperiences(SkillPrayer, tenths)`, following the cooking/fletching tables.
  A Prayer level-up restores nothing else (TS `SkillManager.ts:177-191`: the
  current level rises by the levels gained, "a level-up restores nothing else").

### 2.2 What is already in Go (reuse as-is)
- **Prayer combat surface** (`internal/game/combat_prayer.go`, Phase 16): all 30
  prayers with level/drain/button/config ids (verified row-for-row against TS
  `PrayerHandler.ts:600-630` — same values), conflict groups, `ActivatePrayer` /
  `TogglePrayer` / `DeactivatePrayer(s)`, `ProtectingPrayer`, `HeadHint`, drain
  loop `ProcessDrain` (resistance `60 + 2 x prayer bonus`, free activation tick,
  run-out message `PrayerRunOutMessage`), `DrainPrayer` (Smite), Deadeye
  (varbit 16090, level 62) / Mystic Vigour (16091, level 63) attribute reads.
  **NOT in Go (this phase adds them):** the `canUse` level gates, varbit glow
  sends, the `prayer:activated` event, activation sounds.
- **Drain is wired:** `internal/game/player.go:1125-1127` calls `ProcessDrain`
  every player tick. `PrayerState` is session-only (active prayers are not saved;
  only the 30-slot quick-prayer selection persists).
- **Sounds exist:** `SoundBuryBones` (2738) and `SoundPrayerRecharge` (2674) in
  `internal/game/sounds.go:225,255` with name entries at 391/421. Worker E verifies
  `PRAYER_INSUFFICIENT` / `PRAYER_TURN_OFF` (TS `Sound` enum) exist in Go; if
  either is missing, add it from the TS enum with a citation or record as residual.
- **Click delay exists:** `clickDelayCycle` + `ClickDelayElapsed` /
  `ResetClickDelay` (`internal/game/player.go:277-284`, `forcemovement.go:61`).
- **Custom events exist:** `Hub.EmitCustomEvent` / `Api.EmitCustomEvent`
  (`internal/plugins/events.go:42-47`, `api.go:244-253`); `OnCustomEvent`
  (`events.go:32`); `Api.GetPluginConfig` (`api.go:267`); `Api.PersistAttribute`
  (`api.go:304`).
- **Level-up pause exists:** `skillactions.PauseForLevelUp` +
  `LevelUpPopupOpenedEventName` (`internal/plugins/skillactions/skillactions.go:18-81`),
  used by Woodcutting (`woodcutting.go:558`).
- **Multi-chatbox prompt exists:** `game.MultiChatboxPrompt`
  (`internal/game/multi_chatbox_prompt.go:9-24`); `Session.SendInterfaceRemoval`
  (`internal/session/dialogue_sender.go:109-120`); `SkillManager.SetCurrentLevels`
  (`internal/game/skills.go:1083`); `SkillManager.IncreaseCurrentLevel`
  (`skills.go:1127`); `Api.OnObjectInteractionNamed`
  (`internal/plugins/objects.go:486`).
- **Item-action seams are firable:** `OnItemFirstAction` + `OnCanUseItem`
  (`internal/plugins/itemaction.go:304,329`), fired by the item-action listener
  through the cmd/server adapter (`internal/listeners/itemaction.go` — gate runs
  first for first and non-first clicks alike; first-action emit before the equip
  fallback). The `bonus`-action distinction for `onCanUseItem` is in the event
  (`CanUseItemEvent.Action`); Worker C verifies the field name at port time.
- **Telegrab check is emitted:** `canGrabGroundItem`
  (`internal/listeners/magicitem.go:691-701`) emits `magic:can-telekinetic-grab`
  with an `Allow` flag — the Prayer subscriber only sets `Allow = false`.

### 2.3 The prayer-book interface (upstream core, not a plugin)
- TS dispatch is one line (`NetworkBuilder.ts:1033`): group **541** + `PrayerHandler.
  isButton(childId)` → `togglePrayer(player, childId)` (`PrayerHandler.ts:31-36`:
  active → deactivate, else activate; the button→prayer map is `PrayerData.
  actionButton`, built from the same button ids already in Go's `prayerTable`).
  The prayerbook interface id is 5608 (`Prayerbook.ts:22`); the widget group the
  client clicks is **541**.
- `canUse` (`PrayerHandler.ts:320-399`) — the checks Go's `ActivatePrayer` does
  NOT have: Prayer level requirement (message `You need a Prayer level of at
  least N to use NAME.`), Deadeye 62 / Mystic Vigour 63 upgrade levels, Chivalry
  Defence 65, Piety/Rigour/Augury Defence 70, Protect Item + red skull (refused,
  message suppressed — the statement dialogue is commented out in TS), and the
  content `emitPrayerDisabled` gate (Go's `Hooks.PrayerDisabled` seam, already
  consulted by `ActivatePrayer`). Prayer-block and duel NO_PRAYER checks already
  live in `ActivatePrayer` (`combat_prayer.go`) — do NOT duplicate them; `CanUsePrayer`
  adds only the missing checks. Every `canUse` refusal with `msg=true` also sends
  `sendVarbit(configId, 0)` (glow off).
- Varbit glow: activation sends `sendVarbit(configId, 1)` + the upgrade varbit 1
  when the upgrade is learnt with its slot already on (`syncUpgrade`,
  `PrayerHandler.ts:85-89`); deactivation sends both 0
  (`PrayerHandler.ts:401-418`) + `Sound.PRAYER_TURN_OFF` when audible. Go sends
  varbits from game code today (`p.SendVarbit` — see `autocasting.go:403`,
  `bankSendVarbit` in `bankflows.go:550`); Worker E follows that precedent.
- `prayer:activated` (`PrayerHandler.ts:294`): emitted after activation with
  `{player, prayerId}`. Worker E finds the existing game→hub custom-event seam
  (grep `EmitCustomEvent` in `internal/game` for the established pattern) and uses
  it; if none fits, add a `Hooks` func field following the `Hooks.PrayerDisabled`
  precedent — do not invent a new mechanism.
- Zeal (84, drain 24, config 16577, buttonId -1) has no button and is never
  clickable; `zealReplacesPiety` (`PrayerHandler.ts:93-99`) is PrayerUnlocks
  territory (attribute or the `prayer:zeal-replaces-piety` event).

### 2.4 Altars recharge (upstream `objects/Altars.plugin.js`, 302 lines)
- The prayer half: `handlePrayerAltar` (78-99) — full-Prayer message, else
  animation 645, `Sound.PRAYER_RECHARGE`, set current Prayer to max, `updateSkill`,
  reset the drain accumulator (`setPrayerPointDrain(0)` — in Go, reset
  `PrayerState.pointDrain` to 0; the drain loop itself keeps running while prayers
  are active), SPAM message `You recharge your Prayer points.`
- `prayerAltar` (194-252): dead/dying guard (`return false` so other hooks can
  answer); Jaldraocht altar (id 6552) branches to the quest-gated switch — OUT
  (see §1); emits `altar:prayed`, `altars:prayed` (with `restored` gain), and
  `prayer:restored-at-altar` when points were actually restored; diary tasks for
  East Ardougne church altar (2617,3309,0), Varrock Palace altar (3208,3494,1,
  only while Smite is active), Kourend Castle altar (id 18258 at 1617,3672,2).
- `prayAtChaosAltar` (256-267): same recharge; id `CHAOS_ALTAR_3` falls through
  (the Yanille dungeon trapdoor altar); Western Chaos Altar (2947,3820,0) diary task.
- `natureAltar` (269-280): same recharge; answers first so Nature Spirit's own
  Pray-at hook cannot restore; emits `altar:nature` when points were restored
  below max. `prayAtShrine` (282-285): same recharge with the full message
  `You already have full Prayer Points.` (capital P, as captured).
- Registrations (`Altars.plugin.js:287-291`): `OnObjectInteractionNamed("Altar",
  {"Pray-at", Pray})`, `"Altar of Guthix" {"Pray-at"}`, `"Chaos altar"
  {"Pray-at"}`, `"Altar of nature" {"Pray-at"}`, `"Shrine" {"Pray-at"}`,
  `"Shrine of Ralos" {"Bask": prayerAltar}`.
- The spellbook half (`handleAncientAltar`, `lunarAltar`, `darkAltar`,
  `handleOccultAltar`, `switchAtOccultAltar`, `venerateOccultAltar`,
  `handleJaldraochtAltar`) is OUT — Magic follow-up (§1).

### 2.5 Ground-item seams (the engine work this phase needs)
- `onGroundItemPickup` / `onGroundItemClick` are NOT hub families in Go
  (`internal/plugins/hooks.go:259` — "GroundItemManager and the pickup listener
  exist but call no hub emit"). TS contracts: `emitGroundItemPickup`
  (`PluginManager.ts:1908-1913`) runs ALL hooks, returns `handled === true`;
  `emitGroundItemInteraction` (`PluginManager.ts:1995-2015`) short-circuits on
  handled. Event shape (`PluginGroundItemInteractionEvent`): `{player,
  groundItem, groundItemId, clickType, location, handled}`.
- Pickup order (TS `ItemOnGroundManager.pickup:225-248`): membership/pending/
  private-area checks → plane + `reachedObj` → `canOperate` → **emitGroundItemPickup
  (handled → return, no pickup)** → transfer → sound + reach animation + pickup
  stamp. Go's `pickup()` (`internal/listeners/pickup.go:266-300`) matches that
  order except the emit, which is a documented GAP at `pickup.go:284`
  ("degenerates to proceed"). Worker E adds the emit at that site.
- `ground-items:take` (TS `transferPrepared`, `ItemOnGroundManager.ts:325-330`):
  `{player, groundItem, source, itemId, amount, discard, allow: true, error: null}`;
  `allow !== true` (or an error, or an out-of-range amount/discard) → transfer
  returns 0. Go's `transferToInventory` (`pickup.go`) has no such emit (GAP at
  `pickup.go:335`). Worker E adds it inside the transfer path with `source`
  `"pickup"` / `"telegrab"` (Go's transfer is shared with the telegrab landing —
  TS shares the same function, so the event fires for both sources, matching TS).
  `ground-items:reward` (noted-item request) is NOT needed by Prayer — leave it
  a GAP, do not build it.
- Second ground-item option: TS `NetworkBuilder.groundItemAction:1836-1866` —
  a named option matching the cache `groundActions` routes to
  `SecondGroundItemOptionPacketListener.interact` (walk-to, re-check operable +
  same tile, face the item, `emitGroundItemInteraction`; unhandled →
  `Nothing interesting happens.`); an unnamed option defaults to 3, and option 3
  with no action picks up. Go mirrors the routing in `routeGroundItemAction`
  (`internal/listeners/listeners.go:1440-1495`) but both non-take branches
  `drop(ReasonSecondGroundItemOption)` — "requires plugin-owned ground-item
  interactions — NOT STARTED". Worker E implements the walk-to + emit path there
  (following `routePickup` + the pickup listener's walk-to-arrival shape), with
  the `Nothing interesting happens.` fallback. The ground-only bones' `Bury`
  action is option 3 in the cache `groundActions` — Worker C verifies the cache
  row at port time (a wrong option index fails closed: the click picks up
  instead of burying, which the live leg catches).
- `onPlayerLogout` / `onPlayerDisconnect` / `onPlayerDeath` (for `stopBurial`) and
  the skilling-action slot (`player.setSkill(action)` / `StartSkillable` /
  `StopSkillable`, Phase 20): Worker C verifies the Go family names and the
  Woodcutting sequential-action pattern at port time and follows them; do not
  invent a new task/slot mechanism. The 2-tick burial task follows the Enchant
  Jewellery pattern (per-player session + one global 1-tick TaskManager task) or
  the Woodcutting loop pattern — whichever the code already supports; the plan
  does not prescribe a new one.

### 2.6 Go-side state (already in Go, reuse as-is)
- `SkillPrayer` (skill ordinal 5, `skills.go:174`); `AddExperiences` /
  `AddExperienceWithMultipliers` with the tenths rule; `IncreaseCurrentLevel`
  (`skills.go:1127`) capped at max; `StopSkillable`; `GetAttribute` /
  `PersistAttribute` for `giant-lairs:bury-without-asking`; `GetPluginConfig`
  for `Prayer:sequentialBurying` (default false).
- `Mobile` movement state for `stillBurying` (registered/alive/location/
  movement-queue/force-movement) — Worker C verifies the Go accessors
  (`MovementQueue` size, force-movement presence) at port time.
- Hub: 63/108 firable families (Phase 51). This phase adds 2
  (`onGroundItemPickup`, `onGroundItemClick`) → 65/108. `onButtonClick` /
  `onButton` (Phase 46) are NOT used for the prayer tab — the tab routes through
  the new widget branch in `routeWidgetAction`, in TS order (group 541 branch
  sits at `NetworkBuilder.ts:1033`, after the shop branch and before the combat
  branches in Go's `routeWidgetAction`).

## 3. Work split (two parallel workers + coordinator integration)

File ownership is strict. A worker edits ONLY its files; shared files are listed
with the exact lines/sections owned. Neither worker touches `PORT_STATUS.md`,
this plan, `GATEWAY_SURVEY.md`, or the other worker's files. No commits by workers.

### Worker E — engine seams (hub families + listener emits + prayer interface layer)
Owns: `internal/plugins/grounditem.go` (new), `internal/plugins/hooks.go` (the
ground-item comment block only), `internal/listeners/pickup.go` (the two emit
sites + the `ground-items:take` emit), `internal/listeners/listeners.go` (the
second-option branch in `routeGroundItemAction` + the prayer branch in
`routeWidgetAction` — owns those two functions only), `internal/game/combat_prayer.go`
(`CanUsePrayer` + varbit glow + `prayer:activated` emit + upgrade sync — owns those
additions), `cmd/server/grounditemlistenerwiring.go` (new adapter, following
`itemactionlistenerwiring.go`), and its own tests.
- Hub: `Api.OnGroundItemPickup` / `Api.OnGroundItemClick` with the
  `PluginGroundItemInteractionEvent` shape (§2.5); pickup emit runs all hooks,
  interaction emit short-circuits on handled (TS contracts). Hub count 63 → 65/108.
- `pickup()`: emit `onGroundItemPickup` after `canOperate`, before transfer
  (TS order); handled → return. `transferToInventory`: emit `ground-items:take`
  with `{Player, GroundItem, Source, ItemID, Amount, Discard, Allow, Error}`;
  `Allow == false` (or an out-of-range amount/discard) → transfer 0.
- Second-option route: walk-to + arrival re-checks + `onGroundItemClick` emit
  with `clickType = index`; unhandled → `Nothing interesting happens.`
  Keep `ReasonSecondGroundItemOption` defined (it still names the no-action
  case) or remove it if nothing references it — report which.
- Prayer branch in `routeWidgetAction` (TS position, after the shop branch,
  before the combat branches): group 541 + child id in the `prayerTable`
  button ids → `CanUsePrayer` → `TogglePrayer`; handled → `finish(acted())`,
  unmapped → fall through. The branch must NOT claim non-prayer widget clicks.
- `CanUsePrayer(player, prayer) (ok bool, refusal string)`: the missing
  `canUse` checks only (§2.3) — Prayer level, upgrade levels (62/63), Chivalry
  Def 65, Piety/Rigour/Augury Def 70, Protect Item + red skull. Prayer-block,
  duel, and `PrayerDisabled` stay in `ActivatePrayer` (do not duplicate).
  On refusal the branch sends the message and `sendVarbit(configId, 0)`.
- Varbit glow: `ActivatePrayer` sends `varbit(configId, 1)` (+ upgrade varbit 1
  when the upgrade is learnt and the slot is on); `DeactivatePrayer` sends both
  0. Player-only (NPC paths must not send). `prayer:activated` emitted from
  `ActivatePrayer` via the existing game→hub seam (find it; do not invent one).
  Verify `PRAYER_INSUFFICIENT` / `PRAYER_TURN_OFF` sound ids in Go
  (`sounds.go`); add from the TS `Sound` enum with a citation if missing, else
  record as residual.
- Tests: hub emit contracts (all-hooks vs short-circuit, handled claims),
  pickup/take gate behavior, second-option routing + fallback message,
  `CanUsePrayer` branches (each level/Def/red-skull refusal + pass), varbit
  glow on activate/deactivate. Run `go build ./...`, `go vet ./...`,
  `gofmt -l .`, and your packages' tests with `-p 1`. Do NOT run the full suite.

### Worker C — Prayer content (bones, ashes, altars)
Owns: `internal/content/prayer/` (new package), its tests. Lists the blank-import
line for the coordinator to add to `cmd/server/pluginwiring.go`. Does NOT edit
`cmd/server/pluginwiring.go`, `internal/game/`, or `internal/listeners/` — if a
seam you need is missing or wrong, report it to the coordinator with the file:line
instead of building around it.
- Tables: bone rows (37) + ash rows (5) transcribed from `bones.json` /
  `ashes.json` with per-row citations (obj gameval + xp in tenths + restore +
  level + groundOnly + crush); ids resolved at load via the cache `GetObjId`
  (lazy, like TS `rowsByItemId`). Do NOT transcribe the `bonemeal` rows
  (Ectofuntus-owned). Do NOT import either JSON file verbatim (no approval
  sought; none needed — transcription + cache resolution is the Phase 33
  precedent).
- `buryBone` + `scatterAshes` on `OnItemFirstAction`; `interruptBurialForItem`
  on `OnCanUseItem` (stop unless `action == "bonus"` — verify the event field
  name); `stopBurial` on logout/disconnect/death; `pauseBurial` on
  `level-up:popup-opened` via `skillactions.PauseForLevelUp`; sequential burying
  behind `Prayer:sequentialBurying` (default false) with the 2-tick task and
  `stillBurying` checks, following the Woodcutting sequential-action / Enchant
  Jewellery session pattern already in the repo.
- Custom events: `prayer:bury` (bonecrusher/league shape: `ashes` flag, `crushed`
  skips `crush: false` bones and all ashes, `scale` multiplies XP, sets `handled`),
  `prayer:bone` (inventory bones only — ground-only rows answer null),
  `prayer:bone-restore` (default `restore: 0`; a burial restores NOTHING unless a
  subscriber sets it — do not add a default restore), `prayer:buried` emitted on
  every hand burial.
- Ground-only bones: `onGroundItemPickup` refusal + message;
  `onGroundItemClick` (clickType 3) with the 3-option confirm prompt and the
  `giant-lairs:bury-without-asking` persisted attribute (default false);
  `ground-items:take` refusal; `magic:can-telekinetic-grab` refusal
  (`Allow = false`).
- Altars: `OnObjectInteractionNamed` registrations per §2.4 (prayer half only),
  recharge handler (anim 645, `SoundPrayerRecharge`, set-to-max, drain
  accumulator reset, SPAM message, full-message variants), the three custom
  events + the three diary-task events (emitted, no consumers yet), dead/dying
  guard. Spellbook switches and Jaldraocht are OUT — do not register them.
- Tests: table rows (all 37 bones + 5 ashes resolve to real cache ids, XP/restore/
  level/flags match the JSON), bury-once tick order (dig message + XP on the
  click tick, bury message on the next), scatter tick order, level gate, click
  delay, sequential burial (multi-bone, walk-away stops, death stops), ground-only
  pickup/bury/telegrab refusals, `prayer:bury`/`prayer:bone`/`prayer:bone-restore`
  contracts (incl. restore stays 0 with no subscriber), altar recharge (full
  message, restore, drain reset, dead guard). Run `go build ./...`,
  `go vet ./...`, `gofmt -l .`, and your package's tests with `-p 1`. Do NOT run
  the full suite.

### Coordinator (me) — integration + live verification + docs + commit
- Wire the prayer package into `cmd/server/pluginwiring.go` (blank import,
  alphabetical), resolve any interface drift between the workers, run the full
  suite serialized (`-p 1 -count=1`), race run, fix integration bugs, build the
  smoke52 harness (copy/adapt `/home/hatch/smoke51/` — `run_smoke51.sh` +
  driver — to `/home/hatch/smoke52/`, own port), run all live legs (§5), update
  PORT_STATUS.md (phase section, hub 63 → 65/108, gap 35), commit locally
  (do NOT push, do NOT upload to Drive — the parent verifies/pushes/archives).

## 4. Port pattern (established)
- Package `init()` → `plugins.Register(Plugin)`, one blank import first-alphabetical
  in `cmd/server/pluginwiring.go`, `hub.Load()` runs Register. Hub-contract lesson:
  surfaces installed after plugin Load must be resolved lazily (call-time), never
  captured in Register.
- XP grants through SkillManager in tenths (see §2.1). No SkillLevelUp emitter
  exists yet — do not build one; the `level-up:popup-opened` event already exists
  and is the seam this phase needs. No new dependencies. No stray artifacts,
  probe files, or `.js` files in the repo; delete temporary probe tests after use.
- Verbatim data-file imports need Tyler's approval — none are needed in this phase
  (tables are transcribed with citations; ids come from the cache). If a worker
  finds a data file is needed, STOP that part and report it as blocked on approval
  with the file + SHA-256.
- Do NOT touch `/home/hatch/live36` or `~/tsps-full`. No broad process cleanup.
  Do NOT kill any process by name/pid except your own smoke52 servers. Do NOT run
  the stale `server` binary in the repo root.

## 5. Live verification (smoke52, fresh temp root /home/hatch/smoke52/)
- Real rev-242 cache from `/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03` —
  copy `target.txt` + `data/`, symlink caches; do NOT run from the repo root. Own
  ports — do NOT touch live36 (port 43594) or its processes. Copy the smoke51
  harness (`run_smoke51.sh` + driver) and adapt (port, root, modes).
- Legs (each run singly; a full pass exceeds the background-exec wall clock):
  (a) **bury** — `::item` bones (526), Bury: dig message + 4.5 XP + bone consumed
  on the click tick, `You bury the bones.` on the next tick, animation + sound
  on the wire; (b) **sequential** — config on, one click buries the inventory
  in slot order, walk-away stops it; (c) **scatter** — fiendish ashes: +10 XP,
  anim 2295, sound 2444, message, same-tick resolution; (d) **ground-only** —
  bull bones cannot be picked up (message), Bury option on the ground asks
  first (Yes/No/don't-ask-again) then buries with XP; (e) **level gate** —
  superior dragon bones refused below 70 Prayer with the message; (f) **prayer
  tab** — click Protect from Melee (group 541, child 5623): activates, varbit
  4118 = 1, head hint set; Piety refused below 70 Prayer with the message;
  drain observed over ticks; run-out message at 0 points; (g) **altar** — drain
  points, Pray-at a Lumbridge altar: full restore + `You recharge your Prayer
  points.`, full-points message when already full; (h) **telegrab** — ground-only
  bone cannot be telegrabbed; (i) **regression** — Wind Strike still casts,
  Protect from Melee still reduces a hit (combat prayer path intact).
- The `prayer:bury` / `prayer:bone` / `prayer:bone-restore` contracts are
  unit-verified (no Go consumer exists yet — BoneAltars is the follow-up); the
  live legs verify the paths that use them. State that plainly; do not claim
  live coverage that does not exist.
- Harness traps (Phase 45/51): gorilla readErr is sticky; smoke client must send
  ClientHandshake after LOGIN; driver must write per-mode npc-spawns.json into
  the temp root; NPC spawning is eager at 150/tick so allow ~2 min after boot.

## 6. Residuals (recorded in PORT_STATUS, gap 35)
- PrayerUnlocks (scroll unlocks incl. Zeal replacement) — follow-up; needs
  `quest:is-complete` producers + `onPrayerDisabled` family.
- BoneAltars (offering XP) — follow-up; consumes the `prayer:bone` answerer.
- BarbarianPyres, Ectofuntus (incl. the `bonemeal` rows), RalosRise — separate entries.
- Quick Prayers runtime (orb + selection UI) — follow-up; save shape exists.
- Spellbook-switching altars + Jaldraocht — Magic follow-up.
- `onPrayerDisabled` hub family — no content registers it yet.
- `ground-items:reward` (noted-item request) — still a GAP; nothing in this
  phase needs it.
- The prayer-book Curses interface (32500) — no Curses content exists in Go;
  the tab branch only handles the standard book (group 541).

## 7. What landed (coordinator fills in)

Phase 52 complete 2026-11-28, coordinator-verified, local commit
only (parent verifies, pushes, archives). 5,468 tests (4,188
top-level + 1,280 subtests), 37 packages, race clean on the
first full run; build/vet/gofmt/CGO_ENABLED=0 clean.

**Landed, as planned:** the Prayer entry plugin in full
(`internal/content/prayer/`, 7 files: 37 bones + 5 ashes
transcribed with citations, ids cache-resolved; bonemeal rows
NOT transcribed — Ectofuntus); the prayer-book interface
(group 541 → `CanUsePrayer` level gates incl. Deadeye 62 /
Mystic Vigour 63 / Chivalry Def 65 / Piety-Rigour-Augury
Def 70 / Protect Item + red skull, varbit glow, activation
sounds, `prayer:activated`); altar recharge
(`prayerAltar` / `prayAtChaosAltar` / `natureAltar` /
`prayAtShrine` + Shrine of Ralos Bask); the
`onGroundItemPickup` (run-all) + `onGroundItemClick`
(short-circuit) hub families — hub 65/108 (was 63/108),
`Api.On*` methods 67 → 69. `prayer:bury` /
`prayer:bone` / `prayer:bone-restore` / `prayer:buried`
contracts unit-verified; no Go consumer exists yet
(BoneAltars is the follow-up).

**Live verification (smoke52, port 47152): all nine legs
PASS, 42 checks, 0 failures on the final runs** — bury 6/6,
sequential 4/4, scatter 5/5, ground-only 5/5, levelgate 3/3,
prayertab 5/5, altar 4/4, telegrab 5/5, regression 5/5.
Protect from Melee nullifies NPC damage live (knight hits
[1 1 0] without it, [0 0 0] with it). Deviations from the
§5 leg premises (plan corrected live, engine untouched):
(a) leg (d) — the Take-refusal message is unreachable
through the wire: ground-only bones have no Take action
in the cache, so TS drops the attempt silently at
`canOperate` too; the leg asserts the attempt moves
nothing. (b) leg (h) — telegrab is refused at CAST time
via `magic:can-telekinetic-grab` before runes are spent
(TS order); the leg asserts runes unspent + no XP.
(c) leg (g) ran at the East Ardougne church altar
(2617,3309,0), not Lumbridge — same handler, grounded
diary tile. (d) leg (f) — head hint not observable
through the recorder; varbit glow is the activation
proof.

**Live-found fixes (all in-repo, see PORT_STATUS
phase-52 paragraph):** (1) 10x Prayer XP bug — `XPTenths`
passed raw to `AddExperiences` (bones 45 XP not 4);
fixed with whole-XP truncation (`award` divides by 10).
Go truncates fractional Prayer XP to whole XP (4.5 → 4);
TS stores tenths. (2) Altar drain reset —
`ResetPrayerDrain` zeroes the drain accumulator on
recharge. (3) Dead/dying altar guard — `Mobile.IsDying()`
reads every fresh player as dying; replaced with
`Player.IsDying()`; never read dying off the bare Mobile.
(4) Ground-bury deregister seam — `SetDeregisterGroundItem`
wired to the ground-item manager. **Harness-only fixes:**
Wind Strike needs air + mind runes (leg seeded air only);
the regression knight part inherited part 1's staff +
autocast (seed now clears both); the knight engages
reliably only via the vengeance walk-away shape
(standing still: no hits in 60 s, HP 99 — open
combat-engine question, gap 35(n)).

**Residuals:** §6 as planned, plus gap 35(j)–(n) (the
Take-refusal limit, the XP truncation, the telegrab
backstop order, the unobservable head hint, the knight
engagement question). No verbatim data import was needed.
Next: Phase 53 Firemaking.
