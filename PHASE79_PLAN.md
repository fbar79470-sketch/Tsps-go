# Phase 79 — CharterShips (charter ship NPC travel)

Tyler queue 2026-12-16: charter ships before Warriors' Guild.
HEAD 1c25383 (Phase 78 F2P quests, content 67/577, 6,022 tests).
VM down for battery: no deploy; parent pushes/archives.

## Census (upstream, read-only ~/tsps-bfd81e3)

One plugin: `server/plugins/world/CharterShips.plugin.js` (651 lines)
+ `data/charter-ships.json` (15,552 B, SHA-256
46a2026b60f52978576bcf478b544dddd0edf06716b811a19d31f3e05a0998fa;
404 directed fares + cabinFeverIncluded ["Mos Le'Harmless"]).
Tests upstream: charter-ships.test.cjs (706) +
charter-fare-at-confirm.test.cjs (311). No other ship-travel plugin
in the family: regular ferries are transcript/dialogue content, not
this plugin — excluded, named here. Gangplank ashore is Ladders
(already ported).

Behavior:
- Traders (Trader Crewmember / Trader crewmember / Trader Stan,
  multi-NPC variants on varbit chartering_previous_destination):
  Charter opens map; Trade opens Trader Stan's Trading Post (shop
  1354, every variant); Charter-to <last> (op5 label) sails straight
  to previous destination, crew question variant at that port.
- Map: sailing_menu main modal + chartering_menu_side side modal
  (161:74 type 3), modal background script 917, op1 flags (1<<1)
  on markers (sailing_menu:content) and list
  (chartering_menu_side:list_content), slots 0..2*rows-1; click
  slot 2k (list) / 2k+1 (map) = cache table row k. Busy varbit set
  next tick if map still open. Close: side list closes, busy freed.
- Destinations: cache db table chartering_destinations rows in row
  order (id/name/inline_name/port_coord deck/inzone box/
  restricted_content), slug from row gameval name. Current port =
  zone holding player (else trader's tile).
- Availability = client script 9104 transcribed (RULES): quest varp/
  varbit minimums (Mos Le'Harmless, Port Phasmatys, Shipyard, Port
  Tyras, Prifddinas, Piscarilius/Land's End, Fortis/Aldarin/Sunset
  Coast, Pandemonium, Summer Shore, Red Rock, Deepfin Point, Port
  Roberts, Crandor only Dragon Slayer I stages 2-9), notFrom route
  exclusions, Tempestus/Barracuda HQ never, restricted rows need
  content_restrict_sailing_serverside=1 (set on map open).
  Crandor pick plays crew refusal condition, no fare.
- Fares: directed Wiki table; ring of charos(a) worn halves, Cabin
  Fever complete halves (not on Mos Le'Harmless routes, already
  included), both quarter, floor. Fare re-derived at confirm: if
  changed since question, re-ask at new fare (always shown, same-
  tick answer ignored); availability re-checked at confirm.
- Prompts (MultiChatboxPrompt): "Sail to X for N coins?" Yes /
  Choose again / Yes, and don't ask again / Cancel; short of coins:
  "Sailing to X costs N coins." Choose again / Cancel. Skip-
  confirmation attribute + settings_warning_confirmation_charter_ships
  varbit; All Settings row 294 click toggles it
  (settings:setting-clicked, handled).
- Voyage: pay coins, spam message, jingle 171, fade overlay 174 +
  script 948, movement blocked; tick1 minimap_state=2 + busy;
  tick3 land on deck (moveTo; charter-ships:arrived event);
  tick4 minimap/busy restored, movement freed, fade in; tick6
  overlay closes. DestinationAllowed (league area) checked before
  fare taken; teleblock untouched. Interrupted by any other
  teleport (Mobile.onBeforeTeleport), logout (task sees
  unregistered), death (stays, death lock kept).
- Cargo refusal: karamja rum variants / bedsheet / ectoplasm
  bedsheet in inventory -> trader transcript refusal condition.
- Talk-to transcript: "Charter ship" open_interface step / "charter
  map" text opens map next tick unless a newer main modal owns
  161:16; prose conditions answered (carries refused / does not
  have / crandor false / Great Conch only at summer_shore).
- Persisted: charter-ships:previous-destination (0),
  charter-ships:skip-confirmation (false); login restore varbits.
  Previous destination varbit set on sail.

## Go seams (all exist)

plugins.Api: OnNpcsInteraction, OnNpcInteraction (Charter-to label
via Actions[ClickType-1]), OnInterfaceActionClick,
OnCustomEvent interface:closed / npc-dialogue:action /
settings:setting-clicked, OnNpcDialogueCondition, OnPlayerLogin,
PersistAttribute, SendMultiChatboxPrompt, GetTaskManager,
EmitCustomEvent (npc-dialogue:start StartNamedRequest with Select,
quest:is-complete QuestStateRequest, charter-ships:arrived).
Cache: GetDbTableId/Rows/Column, GetDbRowName, GetInterfaceId,
GetComponentId, GetVarbitId/GetVarpId/GetObjId (injected via
SetCacheDefinitions, Settings precedent). Sender: SendInterface,
SendSubInterface (tracked), CloseSubInterface, SendInterfaceRemoval,
SendInterfaceFlagsRange, SendClientScript, SendVarbit/GetVarbit/
GetVarp, SendJingle, SendTypedGameMessage, GetSubInterfaceAt.
game.MovePlayerTo + OnBeforeTeleport, game.DestinationAllowed,
inventory GetAmount/DeleteNumber/Contains/RefreshItems, equipment
RingSlot, Core().ShopManager().Open, Core().Cycle().

Deviations to name: fade postScripts -> mount then script packet
(same order on wire); no cache (NoCache/tests without injection)
-> destinations empty, charter inert (TS getDbTable miss form).

## Data

Fares transcribed into Go table (404 entries, generator script,
hash noted in file header) — no verbatim JSON import, no approval
needed. Destinations read from cache at runtime like TS.

## Tests

Fare/discount matrix, availability rules, map open packets, pick ->
prompt -> pay -> land ticks, insufficient coins, fare-change
re-ask, gates fail-closed, cargo refusal, Charter-to, close map,
login restore, setting 294 toggle, voyage interrupt/death.
Full serialized suite + race affected; live leg AgentMcp scratch
sample route if feasible.
