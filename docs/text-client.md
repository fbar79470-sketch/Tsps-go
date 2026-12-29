# IRC + SSH text client

Headless client for osrs-go-server: one account logged in over the
native WebSocket protocol, served over IRC and an SSH TUI sharing the
same core (`internal/ircclient`, `cmd/irc-client`).

```sh
go run ./cmd/irc-client -server ws://192.168.161.129:43596 \
    -user alice -pass secret -irc :6667 -ssh :2222
```

- IRC: connect any client to port 6667, `/join #osrs`.
- SSH: `ssh -p 2222 anyone@localhost` (set `-ssh-pass` to require a
  password; empty = no auth, LAN only; host key is ephemeral).
- Plain text = public chat. Commands: `!look !move <x> <y> !say
  <text> !inv !stats !npc <index> [option] !obj <id> <x> <y> [action]
  !logout !help`.
- Game chat (public, NPC, game messages), login, destination and
  logout lines broadcast to both interfaces. Inventory shows item
  ids/quantities, stats show current/base by skill id.

Inert / not yet: nearest-NPC/object discovery (no NPC/loc sync
decoding — `!npc`/`!obj` take explicit index/id), item/skill names,
interfaces/dialogue/bank/trade, private messages, multiple accounts
(one login shared by all IRC/SSH users).
