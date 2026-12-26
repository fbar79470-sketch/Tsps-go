# Phase 151 — Castle Wars bots slice 3

Upstream: Bots.CastleWars.js 2,894 lines + Lobby seeding/populate +
Roster (88, admin roster deploy — out of scope unless seam trivial).
Practice tools already ported slice 2 (practice.go).

## Census
- 10 roles: attacker, flag, guard, doorman, side-doorman, archer,
  mage, catapult, scorer (practice), defender (practice).
- Seeding: seedBots config (dev, off default): human join seeds
  1 own attacker + enemy guard + enemy flag. Practice Join:
  populate per settings (teamSize default 30, opponent
  mixed/scorer/defender/none; role mix 12 attacker/6 flag/5 guard/
  doorman/side-doorman/2 archer/2 mage/catapult), names CWBotS/Z<n>.
- Bot tick 1/tick while playing; waiting-room gearing + wander.
- Routes: buildRoutes transcribed waypoint/climb/barrier/stones/door
  steps per team (attacker variants, flag out/home, posts).
- Loadout: upstream PvP preset generator — Go has playerbots gear;
  simplified transcribed role gear + stats, practice scorer/defender
  exact sets from preparePracticeLoadout. Tier/maxed honoured as
  stat bands. Named gap if preset parity absent.
- 15s bot countdown when bots queued; bots removed when no humans;
  endcw owner command.
- Catapult bot fire seam exists (cwCatapultBotFire).

## Split
- A bots.go (+data/register/settings/lobby/game/cmd wiring): types,
  spawn/despawn seams, seeding/populate/practice join, loadout,
  tick driver, waiting prep, cleanup, countdown, tests.
- B bots_routes.go: route tables + route runner, tests.
- C bots_roles.go: role selectors/actions (combat, flag, guard,
  doormen, battlements, catapult, bandages/supplies, scorer/
  defender via practice tools), tests.

Contract types in A (exact): botRole string consts roleAttacker..
roleDefender; botState{role,team,equipped,colours,nextLoadoutCycle,
route []routeStep,cursor,routeActive,flagMode,nextWalkCycle,
nextClickCycle,lastTile,lastMovedCycle,practice *practiceState,
defenderPost *game.Location,defenderPostIndex,practiceCombatUntil,
nextPracticeCombatAt,nextWanderCycle,inSpawn,outDone,raidDone,
variant int}; routeStep{kind string,to,stand game.Location,
objectID int,stones []game.Location}.
B provides: beginRoute(st,[]routeStep), runBotRoute(s,p,st) bool
(true=busy/running), walkBotTowards(s,p,st,loc) bool,
attackerRoutes(t) [][]routeStep, flagOutRoute/flagHomeRoute(t),
guardPostLoc/doormanPostLoc/sideDoorPostLoc(t) game.Location,
battlementPostLoc(t,role,idx), catapultPostLoc(t),
defenderPostLocs(t) []game.Location, defenderPostRoute(t,post,fromZ).
C provides: processBotRole(s,p,st).
A provides: botNumber(p), variantIndex(p,n), ensureBotLoadout,
s.bots map, spawn seam SetBotSeams(spawn,despawn,players).

No verbatim imports; coordinates/ids transcribed. Phase 137 partial
untouched. Server down, no deploy.
