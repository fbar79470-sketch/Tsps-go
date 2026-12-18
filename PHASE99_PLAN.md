# Phase 99 — Guilds batch

HEAD 7683a95, content 133/577, 6,360 tests. Usage 85%: one full
serialized suite at end, counted from log; no reruns except
targeted fixes. VM down, no deploy; parent pushes/archives.

## Census (upstream `server/plugins/areas/`, read-only)

- CooksGuild (155): door chefdoor 24958 first-click; enter needs
  max(current, base) Cooking >= 32 + chef's/golden chef's hat,
  cooking/max hood (head), Varrock armour 3/4 (body), or
  `skillcape:has-perk` COOKING; refusals are head chef (2658)
  `npc-dialogue:start` variants (3, by level/dressed). Walk-through:
  sound 62 on click, block movement, +2 ticks inviswall 38848 on
  doorway + chefdoor_open 24959 inside (face 2) sent to the player
  only, ForceMovement 1 tile (anim 819, dir 0 in / 2 out), +2 ticks
  unblock, leaf removed, door re-sent. Inside from y>=3444; leaving
  unstopped. Bank door fai_varrock_cook_guild_door 10045: enter
  (from west) needs hard Varrock diary (`diary:is-complete`) or
  base Cooking 99; refusal message ours upstream; same walk east/
  west, sound on the step, no loc swap.
- CraftingGuild (143): door craftingguilddoor 14910; enter (from
  y>=3289) needs max(current, base) Crafting >= 40 (message
  refusal) + brown/golden apron (body) or cape perk; Master
  Crafter (5810) no-apron/welcome variants. Cross is world state:
  deregister door, inviswall 38848 on doorway + inactivepoordoor
  1539 inside (face 0), ForceMovement delay 2 south/north, restore
  +2 ticks keyed to door (not player); mid-swap clicks wait;
  force-moving player ignored. Bank chest diary_guild_bankchest
  14886 (click 1+2) + deposit box diary_guild_deposit_box 29103:
  hard Falador diary or base Crafting 99, else message; allowed
  falls through (return false) to bank handling.
- ChampionsGuild (57): `door:toggle` guard on DOOR_45 1805
  (pass-through gate already in doors catalog at 3191,3363).
  Enter (y>3362) needs quest.points attribute >= 32; Guildmaster
  (814) entry variant either way (refusal/greeting by condition
  hook); handled=true when unworthy. Diary task varrock
  enter-the-champions-guild on enter-worthy and on leave.
  Condition hook answers the two 32-quest-points prose lines.
- MiningGuild (165): ladder LADDER_354 30367 via `ladders:climb`
  claim + doors 30364/30365/30366 via `door:toggle` (pass-through
  gates already catalogued): enter (player y > door y) needs
  current Mining >= 60 (boosts count), statement dialogue refusal;
  inner doors 30365/30366 also members-world only (message).
  Members' area tiles [2999-3058,9696-9728] + [3017-3021,9729-9732]
  + [3042-3044,9729]: `mining:level-boost` +7,
  `mining:respawn-ticks` halved (except Amethyst crystals),
  `mining:success` unidentified minerals 21341 roll per ore
  (iron 1/100, coal 1/60, mithril 1/40, adamantite 1/30, runite
  1/20, amethyst 1/20) while Belona (7719) toggle on (persisted
  mining-guild:minerals, default true; right-click Toggle-minerals,
  dialogue condition + choice branches flip it). Go mining already
  emits all three events; respawn request needs an exported alias.
  forceAdd has no Go container seam: plain inventory add (gap).
- RangingGuild (196, members) + data/ranging-guild-ticket-exchange
  .json (6 rows, transcribed): `door:toggle` guard on GUILD_DOOR
  11665 (pass-through gate catalogued 2658,3438); enter needs
  current Ranged >= 40, doorman (6057) refusal variant; inside is
  guild bounds 2653-2687/3412-3443 minus diagonal half-plane
  x-y > 2658-3438; leaving unstopped; kandarin diary task on
  worthy entry. Ticket exchange: shop 1461 `onCanShop` denied and
  interface 2 opened instead (rows uid (2<<16)|2, flags 0x43e);
  quantity-mode children 6-9 set varbit 6348; row clicks
  value/buy1/buy5/buyX by option label or quantity mode + action,
  examine action 10; sets limited by archery tickets 1464 and
  addable amount; buy-X entered-amount prompt.
- MythsGuild (56, members): Mythic Statue Enter -> basement
  (1937,9008,1); Dog (8041) Pet: anim human_pickupfloor 827,
  force-chat line, appreciation message; other Dogs decline.
- MythsGuildBarrier (99, members): Magical Barrier / Barrier Pass
  on ds2_guild_bridge_entrance 31616, ds2_guild_dungeon_entrance
  31617, ds2_lithkren_vault_barrier 32153; needs
  `quest:is-complete` Dragon Slayer II (unregistered in Go quests
  yet: fail-closed refusal until DS2 lands, as upstream for an
  incomplete quest); ObstacleRunner face barrier, wait 1, spam
  "You pass through the barrier.", tele 2 tiles across. Needs an
  exported agility FaceStep.
- Fishing Guild door (Guild.Fishing.js, deferred Phase 35):
  `door:toggle` on DOOR_422 20925 at (2611,3394,0) only; enter
  (y<3394) needs current Fishing >= 68 (boosts count), message
  refusal; cross hides door for the player, ObstacleRunner
  wait 1 + walk 1 tile, re-sends door on finish; non-adjacent
  start teleports to target (upstream moveTo). Per-player
  sendObject/sendObjectRemoval have no session export yet: add
  Session.SendObject/SendObjectRemoval over ObjectSync (also
  serves Cooks).

Loc/seq ids resolved from the rev-242 cache gamevals and
transcribed as constants (doors-catalog precedent); item/npc ids
from upstream identifier tables. No verbatim imports.

## Port

One package `internal/content/guilds`, seven plugin values
(CooksGuild, CraftingGuild F2P; ChampionsGuild, MiningGuild F2P;
RangingGuild, MythsGuild, MythsGuildBarrier members) + fishing
door in `internal/content/fishing/guild.go`. Content 133 -> 140/577.
Members-world flag for Mining inner doors via SetMembersWorld
(boltenchanting precedent), wired in cmd/server.
