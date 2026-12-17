# Phase 90 — Grand Exchange

Port of upstream `GrandExchange` (server/plugins/interface/
GrandExchange.plugin.js + grandexchange/ units + data) at bfd81e3.
TS is source of truth. HEAD at dispatch: 7326e1e (Phase 89,
content 124/577, quests 68/193, 6,253 tests). Tyler queued
2026-12-17; VM down, no deploy; parent pushes/archives.
Usage ~71%+ weekly: ONE full suite at end, mind ~85% hold.

## Census (upstream lines, wc -l)

| File | Lines | Owner |
| --- | ---: | --- |
| GrandExchange.plugin.js | 1,501 | batches 1+2 |
| grandexchange/Prices.GrandExchange.js | 69 | batch 3 (prices.go) |
| grandexchange/Sets.GrandExchange.js | 166 | batch 3 (sets.go) |
| data/grand-exchange.json | 157,073 B, 4,539 entries {volume,limit} | batch 1, transcribed by generator |
| data/ge-price-lists.json | 1,978 B, 5 experts | batch 3, transcribed |
| tests/grand-exchange*.test.cjs | 2,701 (8 files) | reference for Go tests |

Data hashes (recorded, NOT verbatim-imported without Tyler
approval): grand-exchange.json SHA-256
196edd57bace8e4d8c73c439ed4fae9fb910a9cdcad73e94a365d09b8fe25649;
ge-price-lists.json SHA-256
ad47fadae49144c0f4b14431c368df006586c4d6195438a803243e7f360d0bcd.
Market data is transcribed into a generated Go table
(market_data.go, generator + round-trip test, Food precedent);
price lists transcribed as Go literals.

## System shape (TS)

- Interfaces: ge_offers 465 + side 467, ge_history 383,
  ge_collect 402, itemsets 451 + side 430, ge_pricelist 237,
  fee popup 289. Market varps base 7900 stride 7, offer-item
  varps 3204..3218 step 2, collection inventories
  518-523/539/540. Scripts 786/788/750/773/779/5730/4212,
  history 1644/1645/1646, sets 822, pricelist 799.
- Persisted attributes: grand-exchange-offers (slot -> offer),
  grand-exchange-limits (item -> {start,amount}, 4h window),
  grand-exchange-history (40 entries), collection reminders
  on/off + reminded-at (2 min cooldown). Offer fields: sell,
  slot, itemId, quantity, price, total, finished, aborted,
  placedAt, completesAt (null = never fills), completedAt,
  traded, limitOnFill, historyRecorded, collected[].
- Simulated fills: fillDelayMs from volume/price distance
  (guide 0.1 factor, sensitivity 50, min 5s, config
  GrandExchange:maxTradeDelay default 1h, illiquid 1-5min,
  passive side may never fill). Fill unit price: buy pays
  min(bid, guide), sell receives max(ask, guide); refund of
  overbid on collect.
- Tax: 2% per item floor, cap 5M/item, exempt name/prefix
  list; fee popup text verbatim from TS.
- Slots: 8 members / 3 free; free world cannot buy members
  items. Buy limits per item/4h, counted at fill, pending
  fills reserve. Price warnings at 10x guide (varbits
  14700/14701 disable). Payment coins + platinum tokens
  (1000:1), inventory first then bank (change rules, preset/
  restricted copies never spent, one-stack rule for sell
  input, MAX_TRADE = MAX + MAX*1000).
- Collect: per-part (item/coins slots), note/item/bank
  actions, collect-all, sounds 3924/3925/3928. Abort returns
  input. History screen + repeat-buy from history row.
- Entry points: clerk Exchange/History/Sets/Prices + Talk-to
  reminder toggle + dialogue actions, booth Exchange/Collect/
  Sets, any banker/booth Collect, ::ge / ::gecollect commands,
  bank-pin:guard, grand-exchange:can-open, ge:offer-confirmed
  veto, ge:offer-collected, item-sets:can-pack, /api/item-prices.
- Guide prices: definition GrandExchangeValue (buy) /
  GrandExchangeSellValue (sell) already in Go definitions;
  store-value fallback; clamp 1..MAX.

## Go seams

- New package internal/content/grandexchange; plugin value
  "GrandExchange" with config GrandExchange:maxTradeDelay.
- Item facts via player.ItemDefinitions() (ShopItemDefinition
  Source for name/examine/GE value; optional NoteID and
  ItemGrandExchangeSellValue capabilities — adapter method
  added in cmd/server/containerswiring.go). validItem /
  isMembers / enums via cache.CacheDefinitions installed by
  SetDefinitions (skillcapes precedent); members flag via
  SetMembersWorld; save request via SetSaveRequester
  (interfaces precedent), wired in cmd/server.
- Containers: game.Inventory/Bank copies for confirm/collect
  atomicity; BankGetTabForItem; restricted = preset/
  untradeable/unbankable meta.
- Sender: session methods (varbit/varp/varp-long, sub-interface
  mount with options, widget script via protocol.
  EncodeWidgetRunScript for varps/varbits/inventories payload,
  flags range, display state, sound, inventory, enter prompts,
  abort prompt, interface removal, close sub).
- Timers: time.AfterFunc per offer (TS setTimeout), cleared
  on logout; login restore completes offline fills in fill
  order + collection reminder.

## Batches

1. Core: offer/limit/history model + persistence shape, market
   data table, prices/tax/payout/fill-delay, completion
   scheduling, login/logout, reminders, item-prices endpoint.
2. Interface: open/home/refresh/start/choose/confirm (incl.
   bank payment), collect/abort/collect-all, history UI,
   buttons, clerk/booth/banker entry, commands, fee popup.
3. Sets + Prices units; wiring (pluginwiring import,
   grandexchangewiring.go, adapter sell-value method).

Tests per batch; build/vet/gofmt, CGO-free, race on package,
ONE full serialized suite counted from log at end.
PORT_STATUS para 85, content 124 -> 125/577. Commit locally,
do not push. Never commit GATEWAY_SURVEY.md.

Next queue: 91 God Wars.
