# Phase 95 — All shortcuts census

HEAD 22dbae2: content 129/577, quests 68/193, 6,333 tests.
Upstream read-only bfd81e3 `server/plugins`. No verbatim
import; ids/tiles transcribed.

## Already ported

- Agility (Phase 58): 322 shortcut entries / 413 built rows,
  incl. grapple/barehanded alternatives, stepping stones,
  crevices, rope swings, Slayer Tower ivy/windows/spikey
  chains, Wyrmscraig cliff, Motherlode eastern dark tunnel
  (10047, Falador-medium diary gate), Castle Wars stepping
  stone 4411. Gap 41 residuals stand: wall-hole 12656 has
  0 placements in the rev-242 cache (entries retained,
  inert), Pyramid upper-floor walkability and diagonal
  type-5 approach are movement-engine gaps, render override
  has no Go seam. Nothing new to port there.
- Ladders (Phase 49) generic climbs; WildernessDitch Cross.
- Diaries referencing shortcuts: listeners only (Phases
  75/94 wired Lumbridge/Varrock/Falador; producers are the
  Agility entries above).

## Feasible standalone — ported this phase

New package `internal/content/shortcuts` (partial parents,
so content count unchanged 129/577):

- MotherlodeMine travel slice (plugin 248 + units 955 =
  1,203 lines; veins/machine/rockfalls/crates/HUD/Percy
  remain): Cave Enter / Tunnel Exit crawl (26654/26655/
  30374/30375, Mining-60 gate on the guild exit, anim 2796,
  sound 2454, 1-tick move) and the western dark-tunnel pair
  (3744,5642<->3745,5645 exits, Agility 54, 2 ticks) that
  Agility's eastern entry does not cover. Eastern pair stays
  Agility's (diary gate). Upper-level ladder skipped:
  gated by Percy's unported unlock, generic Ladders apply.
- Kraken crevice (Crevice.Kraken.js 159; boss total 1,149):
  Enter 537@(2280,10017)->(2280,10022), Use 538@(2280,10021)
  ->(2280,10016), alive-gated plain moves. Private (25k
  instance) and Peek belong to the unported boss/instance.
- StrongholdOfSecurity Travel (144 + Data 52; plugin total
  860): Entrance 20790 drop + statement, down-ladders with
  warning interface 579 (varbit 3854 count, don't-ask
  toggle, persisted attrs), up-ladders via ladders:climbUp,
  bone chain 23732 to surface, portals to treasure rooms
  (claimed-floor or combat 26/51/76 gate), Varrock diary
  floor-2 emit. Doors/questions/rewards/sceptre remain.
  Claimed state read from sos.claimed (Rewards unported, so
  only the combat-level portal path can open today).
- TearsOfGuthix Chasm (62; minigame total 919): light
  creature 5435 Attract / sapphire lantern 4702 use (route
  range 10, float-across 2048, 6 ticks to 3229,9505,2) and
  Rocks 6672 Climb (2050, 2 ticks to 3241,9498,2).
  Cave/Juna/streams remain.

Registration-order note: Agility/Ladders register before
this package, so Dark tunnel (western tiles only) and the
Stronghold ladder ids claim via OnBeforeObjectInteraction;
everything else is name/action handlers returning false
outside its ids/tiles.

## Belongs to unported parent — not ported

- CastleWars Tunnels (240; minigame 7,170): in-game tunnel
  digging/collapse, needs match state. (Stepping stone
  already Agility.)
- RoguesDen shortcut door (Interactions 300; total 1,824):
  80-Thieving door inside a run, needs run/drain state.
- Hueycoatl slope 55234 (Area 486; boss 2,382): encounter
  exit with perfect-kill warning, needs fight session.
- RoyalTitans shortcut flows (Shared 446; boss 3,036):
  entrance/exit inside boss area/session.
- PlayerBots ShortcutCrossing (223; bots 24,467): bot
  navigation over Agility shortcuts; PlayerBots unported,
  scope undecided — name only.
- MotherlodeMine remainder (~955), Kraken remainder
  (~990 incl. Private instance), Stronghold remainder
  (Doors 157 + Rewards 129 + Sceptre 295 + Dialogues 51),
  TearsOfGuthix remainder (857).
- Travel systems found by the climb search but not
  shortcuts: LocTeleports 479, Levers 262, AlKharidGate
  292 — separate entries, not this phase's scope.
