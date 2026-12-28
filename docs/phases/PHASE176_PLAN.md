# Phase 176 — Website + highscores + news + account management

Tyler: "yes" (2026-12-27) to OSRS-page-style site, highscores from
saves, news posting, account login/password change, Go backend in
the same binary alongside WorldAdmin.

## Census (HEAD 4738fb3)

- WorldAdmin pattern to mirror: own HTTP listener started from
  `Server.Start` (`worldadmin.StartIfEnabled`), seams installed by
  `cmd/server` wiring, one listener per process, env-configured
  bind/port, fresh Go-served UI (no copied assets).
- Saves: `persist.SaveStore` (json|sqlite|memory), all three have
  `List(profile)`; `PlayerSave` carries `DisplayName`,
  `PasswordHashWithSalt`, `Skills{Level,MaxLevel,Experience}` (24
  skills, declaration order), `Rights`, `CreationDate`.
  `persist.CheckPassword`/`HashPassword` are the game credential
  check (scrypt, legacy plaintext branch).
- Combat level: `game.CalculateCombatLevel(maxLevels)` (3..126).
- Online check: `adapter.isOnline` (login path). A password change
  while online would be overwritten by the carried save on logout
  snapshot, so it must be refused while online.
- No existing website/news code; no `data/news` directory.

## Slice landed this phase

1. `internal/content/website`: own listener, default
   `127.0.0.1:8080` (`WEBSITE_PORT`, `WEBSITE_BIND=0.0.0.0` to
   expose, `WEBSITE=off` to disable; `BROWSER_HOST=1` disables like
   WorldAdmin). Server-rendered, phone-friendly, no JS required,
   OSRS-style dark/parchment theme written fresh.
2. Pages: `/` homepage (world name, players online, latest news,
   top-10 highscores), `/news`, `/highscores` (overall + per-skill
   via `?skill=`), `/player?name=` (skill table), `/login`,
   `/account` (profile + password change), `/logout`,
   `/api/highscores.json`.
3. Highscores computed from saved characters each request
   (total level = sum of max levels, total XP, combat level;
   per-skill by XP then level). Unmade/bot saves excluded by
   wiring where identifiable (unmade only; bots have no marker in
   saves — named gap).
4. News: posts in `data/news/` — `*.json` written by WorldAdmin,
   `*.md` dropped in by hand (`# Title` first line). WorldAdmin
   gains a News tab + token-gated `/api/news` (GET/POST/DELETE)
   delegating through seams to the same store.
5. Accounts: login with the game username/password
   (`CheckPassword` against the save), in-memory session cookie
   (HttpOnly, SameSite=Lax, 7 days), per-IP+username login rate
   limit, password change (current password required, refused
   while the character is online, new hash via `HashPassword`,
   other sessions invalidated).

## Gaps

- No registration page (accounts are created by first game login,
  as in game), no password reset/email, no HTTPS (put a reverse
  proxy / tunnel in front), sessions lost on restart, highscores
  read saves only (online progress appears after autosave/logout),
  bot characters indistinguishable in saves.
