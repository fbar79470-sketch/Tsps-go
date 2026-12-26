# Phase 146 — WorldAdmin LostCity save import

Tyler ordered (Dec 25, before Castle Wars): WorldAdmin setting to
import a LostCity save file.

## Format (researched, no local checkout)

LostCity (2004 RS2, LostCityRS/Engine-TS `PlayerLoading.ts` /
`Player.save()`, read Dec 25) player saves are binary `.sav` files,
big-endian, no username/password/rights inside (filename is the
username; credentials live in the login server):

- u16 magic `0x2004`, u16 version (current 7; loader accepts ≤7)
- u16 x, u16 z, u8 level (plane)
- 7× u8 body kits (255 = -1), 5× u8 colours, u8 gender
- u16 runenergy (0–10000), playtime (u16 v<2, else i32)
- 21 stats: i32 XP + u8 current level each. Order Attack…Thieving
  (0–17), two placeholders (18/19, Slayer/Farming did not exist),
  Runecraft (20)
- varps: u16 count; v≥7 pairs of u16 id + varint, older dense i32s
- inventories: u8 count; each u16 inv type id, size (u16 v≥5, else
  from cache config — unknowable here, so v<5 inventories are
  rejected fail-closed), slots of u16 (item id+1, 0 = empty) and,
  when non-empty, u8 count (255 → i32 count)
- v≥3 afk zones, v≥4 packed chat modes, v≥6 i64 last login
- u32 CRC32 (IEEE) trailer over all preceding bytes

## Conversion (internal/persist/lostcity.go)

- Fail-closed: magic, version ≤7, CRC, bounds-checked reads, exact
  consumption, sanity caps (XP, counts, sizes, coords).
- Skills identity-map 0–17 and Runecraft 20→20; placeholders
  dropped; Slayer/Farming/Construction/Hunter/Sailing stay default.
  MaxLevel derived from XP (standard RS table); current level from
  the save byte, clamped.
- Position x/z/level → Location{x, z, level}; runenergy /100.
- Appearance body[hair,beard,body,arms,gloves,legs,boots] +
  colours + gender → 13-entry look (kit ids are 2004 identkits;
  load-time sanitize owns validity).
- Inventories: type 93 → inventory (28), 94 → worn (14),
  95 → bank tab 0; size fallback (28/14/≥100) when ids differ;
  other containers reported as dropped, never silently merged.
- Varps/playtime/chat modes preserved raw under `lostcity:*`
  attributes (quest-progress mapping to TSPS attributes is NOT
  invented). Item ids carried as-is (classic ids line up; later
  renumbering is a named gap).
- Credentials: the file carries none. Import requires a fresh
  local password (hashed scrypt), rights/donator reset to none,
  no Discord token.

## Panel

Players tab: LostCity import form (file, username prefilled from
filename, fresh password, overwrite checkbox). Route
`POST /api/players/import-lostcity` (token + origin checked, JSON
base64 body). Existing save without overwrite → 409; online player
→ 409 (carried save would clobber). Summary + warnings returned
and shown.
