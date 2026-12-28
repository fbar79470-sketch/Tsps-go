# Phase 77 plan — combat residuals: Quick Prayers + Toxic Blowpipe

Scope picked by Tyler 2026-12-10, "keep going to next phase" 2026-12-16.
HEAD 97e1d28 (Phase 76, content 65/577, 5,878 tests). VM down — no deploy,
commit locally, parent pushes/archives. Duel Arena excluded.

Upstream read (read-only ~/tsps-bfd81e3):
- `server/src/main/typescript/elvarg/game/content/QuickPrayers.ts` (426)
- `server/src/main/typescript/elvarg/game/content/PrayerHandler.ts`
  (bookPrayer/canUse/deactivate/checkActive halves)
- `server/plugins/items/ToxicBlowpipe.plugin.js` (975) +
  `server/plugins/combat/specials/ToxicBlowpipe.SpecialAttack.js` (16)
- `server/plugins/items/PoweredStaff.js` restricted/PRESET_TEXT,
  `server/plugins/items/TakeInto.js` (pickup-into-container)
- `CombatSpecial.ts` activate/updateBar (spec arming route — see seams)
- upstream tests toxic-blowpipe{,-item,-preset}.test.cjs (case inventory)

## QuickPrayers census (core, not a plugin entry)

State per player: `prayers[30]` selection (positional by prayer id),
`enabled`, `selectingPrayers`. Save shape already exists
(`persist.QuickPrayer`, 30 slots, bootstrap sends mask 4102 + state 4103=0);
selection currently rides the carried save and can never change.

Handlers (NetworkBuilder widget-action order: bank, shop, QuickPrayers,
prayer book 541, combat):
- 541:4 button 1 = toggle preset; button 2 = set selection from currently
  active prayers (slot-mapped ids only) + sync.
- Prayer orb (`orbs:prayerbutton`, `orbs_osm:prayerbutton` cache
  components): button 2 = open setup, else toggle preset.
- Setup group 77 child 4 slot = toggle selection at
  `QUICK_PRAYER_SLOT_BY_ID.indexOf(slot)` (slot table 29 entries; Zeal 29
  has no slot), then enabled=false + sendQuickPrayersState(false).
- 77:5 Done = sendTabInterface(5, 5608), selecting=false.
- Legacy handleButton: 1500 toggle, 1506 setup toggle (openSetup or
  5608+sendTab(5)), 17232 confirm close, 17202–17230 select index
  button-17202 while selecting. (Button-click fallback route.)
- openSetup: sendChecks (varbit 4102 mask), sendTabInterface(5, 17200)
  (Go session already maps tab5/17200 → group 77 mount + tab setup),
  sendTab(5) = client script 915 arg 5, flags range (77<<16|4) slots
  0..28 flags 1<<1, selecting=true.
- Selection toggle: already selected → uncheck; canUse(msg=true) refuse →
  uncheck; else select + sendChecks, then conflict unchecks per TS switch
  (defence/strength/attack/ranged/magic/overhead groups incl. Chivalry/
  Piety/Rigour/Augury cross-group clears; RapidRestore/Heal/ProtectItem/
  Preserve clear nothing). Note Go ActivatePrayer's conflict groups are
  narrower than TS activatePrayerPrayerId's (strength doesn't clear
  ranged/magic etc.) — pre-existing; preset activation deactivates all
  first and selection is conflict-free, so QP is unaffected. Not widened
  this phase (named gap).
- Toggle preset: prayer points ≤0 → "You don't have enough Prayer
  points." (no state send). Enabled → deactivatePrayers(false), one
  PRAYER_TURN_OFF sound, varbit 4101=0, enabled=false. Disabled → empty
  selection → "You have not setup any quick-prayers yet."; first blocked
  (bookPrayer-mapped, canUse msg=false) → canUse(msg=true) refusal;
  else deactivatePrayers(false), varbit 4101=selected mask, activate each
  book id in selection order, enabled = every book id active. Always ends
  sendQuickPrayersState(enabled) = varbit 4103.
- bookPrayer: Piety→Zeal when attribute `prayer:zeal-unlocked` or custom
  event `prayer:zeal-replaces-piety` {player, replaces} answers true.
- checkActive: called from PrayerHandler.deactivatePrayer; if enabled and
  active set != book-mapped selection set → enabled=false +
  sendQuickPrayersState(false). deactivatePrayers/resetAll also force
  enabled=false + state send (so toggle-on emits 4103=0 before 4103=1).
- canUse full (PrayerHandler.ts:320-399): onPrayerDisabled gate, Prayer
  level, Deadeye 62/Mystic Vigour 63, Chivalry Def 65, Piety/Rigour/
  Augury Def 70, Protect Item + red skull (silent), protection-prayer
  block, duel NO_PRAYER (silent). msg=true sends varbit configId=0 +
  message (or statement dialogue when messageBox). Go CanUsePrayer covers
  the level half only; ActivatePrayer covers disabled/block/duel/points.

Go placement: `internal/game/quickprayers.go` (TS core), state on Combat
beside PrayerState; routing in listeners routeWidgetAction in TS position
(after shop, before prayer book); legacy buttons via button-click
fallback; entry apply from save + snapshot write in cmd/server
savewiring (selection becomes owned state); orb component ids resolved
from cache at boot (cmd/server) into a game registry — NoCache leaves
the orb route inert (541:4 + setup still work).

## ToxicBlowpipe census (plugin entry; members)

Pipes: Toxic (empty 12924 / charged 12926) + Blazing (28687/28688)
scales+venom, attack 30 strength 20; Drygore (30373/30374) darts-only,
attack 50 strength 10, rejects poisoned darts. DrygoreBlowpipe.plugin.js
passives (Leagues VI accuracy/burn) are a separate entry — NOT ported.
State in item meta `toxic-blowpipe` {scales, dartId, dartAmount},
sanitized (caps 16383/16383, dart id must be one of 9 plain darts:
806/807/808/3093/809/810/811/25849/11230, strengths 1/2/3/6/9/17/26/28/35);
meta deleted when empty; charged id iff (scales-kind && scales>0) ||
darts>0. Zulrah's scales 12934.

Handlers:
- onItemOnItem: pipe × scales (scales-kind) → chargeScales (cap message
  "Your blowpipe cannot hold any more scales.", pay by slot, Check line);
  pipe × dart → chargeDarts (cap, swap returns old darts keeping scales,
  frees-slot rule, space refusal "You need more inventory space to swap
  the loaded darts.", emit `toxic-blowpipe:darts-loaded`); drygore ×
  poisoned dart (name regex `dart(p++)$`) → "You can't use that kind of
  dart."; preset/restricted scales/darts → "Preset items cannot be used
  for this."
- onItemAction by name: Toxic/Blazing (charged+empty) Check/Unload/
  Uncharge, empty Toxic also Dismantle; Drygore Check/Unload.
  Check line: `Darts: <col=007f00>Name x N</col>. Scales:
  <col=007f00>N (P%)</col>.` variants (None darts when scales only;
  silent when fully empty). Unload/Uncharge: space pre-check
  ("You don't have enough free inventory space to do that.", metadata-
  aware slot counting), confirm chatbox 584 + script 814 (itemId, amount,
  "Are you sure you want to uncharge it?", warning), Yes/No via
  onInterfaceActionButton (584<<16) action 1/0, re-validate slot item
  identity + space at Yes; `destroy-item:prompt` forgets pending (no Go
  producer — registered anyway). Dismantle empty toxic → 20,000 scales
  (preset refused, merge/space rules, no prompt/message).
- onGroundItemPickup: darts into a pipe already loaded with that dart
  (worn first) when varbit 5697 (ammo-picking) == 1; scales into the
  inventory's only scale-using item when it is a scales pipe (scale-user
  name regex for helms/staff/trident). Via TakeInto: all-or-nothing,
  `ground-item:can-store` + `ground-items:take` policies,
  `ground-items:taken` report, deregister, PICK_UP_ITEM sound.
- Combat method resolver: charged pipe equipped → blowpipe method
  (special variant when special armed + special id `toxic_blowpipe`).
  canAttack = isReady (scales/darts messages + combat reset);
  attackSpeed 3 PvM / 4 PvP, Rapid −1 (floor 1); hits delay
  landingDelays[0] = 1 + edgeDistance/6; start: anim (special 876, else
  attack anim), projectile (ordinary: dart profile delay 32, end
  32+5·edge, heights 35.5/36.5; special: delay 40 end 60 heights 40/35),
  THROW_DART sound (+ TOXIC_BLOWPIPE_SPECIAL + spec drain 50 on special),
  arm pending spend; hits(): spend armed shot after PendingHit rolls
  (dart: Ava recovery roll, run-out message+reset; scale: 2/3 consume,
  run-out message+reset); after-hit: accurate + damage>0 → venom 1/4
  (Misc.getRandom(3)==0) PoisonEntity(target, 6, orb 2) when fired kind
  venoms; special heal floor(uncappedDamage/2) capped at max HP
  (uncapped via onCombatHitDamage rememberDamage).
- Ranged ammo resolver: charged pipe → loaded dart's Ammunition.
  Ammo handler: checkAmmo = isReady(amount, silent) for pipe weapons;
  decrementAmmo (direct core calls, not the method's own spend): toxic →
  `ranged:ammo-saving` {player,itemId,amount,saved,extra}, extra scales
  back (cap), consume scales, run-out message+reset; drygore → spend
  darts (saving/recovery rolls). Dart-saving emit for drygore in
  maybeConsumeLoadedDart likewise.
- Bonus provider: charged+ready pipe: ranged attack += kind.attack −
  def[4]; ranged strength += kind.strength + dartStrength − def[11].
- Special registration: id toxic_blowpipe, items [12926, 28688], drain
  50, strength ×1.5, accuracy ×2.0 (ToxicBlowpipe.SpecialAttack.js).
- `item:fill-charges` custom event: full scales (scales-kind) + dragon
  darts 16383, handled=true.
- ItemAliases blazing→toxic (native weapon/profile lookups).

## Go seams: present / to build

Present: prayer state/drain/glow/sounds, CanUsePrayer level half,
Activate/DeactivatePrayer(s), save shape + bootstrap mask, tab5 17200→77
mount, ranged data (TOXIC/DRYGORE specs, BLOWPIPE profile, dart ammo
rows), CheckAmmo/DecrementAmmo hooks, combat-method resolver registry,
CombatSpecial registry + DrainSpecial, PendingHit fired-shot snapshot +
after-hit dispatch, PoisonEntity venom, item meta value semantics,
containers (SetItem/DeleteAtSlot/GetAddableAmount/Add), hub families
(onItemOnItem, onItemAction by name, onGroundItemPickup,
onInterfaceActionButton, custom events, onCombatHitDamage), DialogueSender
(chatbox/script/removal/isChatbox), VarbitReader, AssignWeaponInterface.

To build:
1. game: QuickPrayers state + handlers + canUseFull + checkActive wiring
   into DeactivatePrayer/ActivatePrayer conflict resets/DeactivatePrayers;
   bookPrayer + zeal event; orb-id registry; legacy handleButton.
2. game: CombatSpecial activate port (arm/disarm, duel + disabled gates,
   queued/skipAttack branches as far as Go machinery reaches) + spec-orb
   registry — no spec arming route exists in Go today, blowpipe spec
   needs it. Listeners: 593:41/57, 593:67 offhand, spec orb op1/op2.
3. game: RegisterRangedAmmoResolver (plugin ammo wins over ammo slot,
   after self-ammo; firesFromAmmoSlot false when it answers — bonus +
   projectile capture), RegisterBonusProvider, Hooks.CheckAmmo gains
   amountRequired+silent, blazing alias in ranged resolution,
   AmmunitionDataForItem export, core venom exclusion widened to blazing
   28688 (fired-kind check in content is primary).
4. persist/cmd: QP entry apply + snapshot owned write; orb ids from
   cache components at boot; toxicblowpipe blank import + ground
   deregister seam install.
5. content/toxicblowpipe package (plugin value ToxicBlowpipe, members).

Known Go limits to name in report: worn-item Check/Unload route (equipment
branch emitItemAction is a GAP in listeners — inventory route works);
destroy-item prompt producer absent; Item value semantics (pending-spend
identity by slot+meta match, confirm identity by slot+id+meta);
ActivatePrayer conflict groups narrower than TS; NoCache orb inert.

## Verification

Unit tests per family: QP selection/conflicts/mask, toggle on/off/blocked/
empty/no-points, setup open/done, orb + 541:4 routes, checkActive,
persist round-trip (entry→toggle→snapshot→entry), bookPrayer zeal.
Blowpipe: state sanitize/meta/id swap, charge scales/darts/swap/caps/
preset/poisoned-dart, check lines, unload/uncharge confirm yes/no/space/
identity, dismantle, pickup darts/scales, method canAttack/speed/delay,
spend dart/scale/run-out, venom application (seeded roll), special heal +
drain + multipliers registered, bonus provider, ammo resolver/handler,
fill-charges. Build/vet/gofmt, CGO-free build, full suite -p 1 counted
from log under ~/workspace, race affected packages. Live leg via AgentMcp
(AGENT_MCP=1, loopback, scratch port, memory saves) if feasible:
blowpipe charge/equip/fire/venom + quick prayers setup/toggle.
PORT_STATUS content row recount: ToxicBlowpipe +1 entry (66/577);
QuickPrayers is core — named in row, not an entry.
