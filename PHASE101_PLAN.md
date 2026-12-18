# Phase 101 — Barrows + BarrowsEquipment census

Upstream: `plugins/minigames/Barrows.plugin.js` (912) +
`plugins/items/BarrowsEquipment.plugin.js` (392), core table
`game/content/combat/Barrows.ts` (base ids 4708…4759 step pattern,
stage ids 4856+index*6+stage, sets, amulet 12851/12853). No
subfiles. IDs resolved from Npc/Object/ItemIdentifiers.ts:
brothers 1672–1677, creatures 1678–1688, coffins
20770/20720/20722/20771/20721/20772, stairs 20667–20672, ladder
20673, doors 20679/20680/20698/20699, chest 20723/20724,
lockpick 24738/(full) 24740, hilts 25928–25936 even +
27550–27553, rewards coins 995, mind 558, chaos 562, death 560,
blood 565, bolt rack 4740, loop 987, tooth 985, dragon med 1149,
elite clue 12073, equipment = base ids.

## Seams found
- Plugins: OnItemActionNamed (Spade Dig, lockpick Inspect),
  OnObjectInteraction/OnObjectRoute, OnInterfaceActionClick,
  OnInterfaceActionButton (welcome play), OnNpcDeath,
  OnCombatHitRoll/Damage/Resolved, OnPlayerProcess/Death/
  Logout/Disconnect/Login, OnCanEquip, OnItemDropPolicy,
  OnPlayerDeathItemDrop, OnNpcInteraction (Bob/Aneirin Repair,
  Dunstan/Tindel Talk-to), OnCustomEvent, PersistAttribute,
  SpawnNpc/RemoveNpc, RegisterNpcCombatMethodProvider,
  SendMultiChatboxPrompt.
- Sender (session): SendVarbit/SubInterface/CloseInterface/
  InterfaceRemoval/ClientScript/InterfaceFlagsRange/Inventory/
  Object/ObjectRemoval/SoundEffect/Jingle/CameraShake/
  CameraReset/SendPacket (raw model via
  protocol.EncodeWidgetSetModel, misthalin precedent).
  No hint-arrow encoder: add protocol.EncodeHintArrow
  (ClientProtocol.ts:2228) + session use via SendPacket.
- Persist: structured attribute values supported
  (grandexchange map[string]any precedent); run stored as
  map[string]any under "barrows", decoded defensively
  (JSON numbers float64 after reload).
- Item meta: json.RawMessage values; durability meta
  {"remaining":n} under "barrows", lockpick charges number
  under "barrows:lockpick-charges".
- Bonus provider: game.RegisterBonusProvider exists
  (Verac damned +7 prayer, bonuses[13]).
- Defence/melee-hit modifiers: identity comments in
  combat_formulas.go; add small generic registries patterned
  on RegisterBonusProvider (Torag damned defence scaling,
  NPC Verac max-hit 2/3 vs Protect from Melee).
- onPlayerDealtDamage: no seam; Ahrim damned +30% and Karil
  damned second hit ride OnCombatHitDamage (per-splat;
  HandleAfterHitEffects guard stops recursion).
- Prayer drain modifiers: no Go seam (core.go NOT MIRRORED);
  drain unmodified, named gap.
- Tunnel map: cmd/server/barrowswiring.go loads region
  14231 (RegionManager.LoadRegion+Placements) and feeds
  placements whose cache LocType.TransformVarbit is a door
  varbit 469–484 / ladder 4743 / chest 1394 into
  barrows.SetTunnelMap; counts validated (64/4/1) with a
  log line, defensive nil map otherwise (doors/chest/ladder
  interactions then fall through except varbit sync).
  Encounter spawn clipping via RegionManager Blocked/
  CanMoveStartInArea seam from wiring.
- Ahrim method: wrap game.MagicMethod; Start picks spell
  (Fire Wave 1189 ×3, Confuse 1153, Weaken 1157, Curse 1161),
  Hits zeroes damage for MaximumHit()==0 spells (upstream
  maximumHit<0), Finished previous/clear.
- Camera shake seam exists (session SendCameraShake/Reset).
- CA unported: emits fire fail-closed (combat-achievements:
  complete/kill/kill-count answerer, collection-log:
  category-count answerer).
- Bob generic axe repair census NOT this phase (queued
  separately); only Barrows repair at Bob/Aneirin/Dunstan/
  Tindel + barrows:repair custom event.
- Drop/death item mutation is not read back by callers:
  drop claims + re-drops broken via game.Hooks.DropGroundItem;
  PvP death uses Handled+ExtraDrops broken; amulet handled
  (destroyed) in both.

## Files
internal/content/barrows/{barrows,run,equipment,barrows_test}.go,
cmd/server/barrowswiring.go + server.go install + pluginwiring
import, internal/protocol/hint.go, game defence/melee-hit
modifier registries. Content 141 -> 143/577 expected.
