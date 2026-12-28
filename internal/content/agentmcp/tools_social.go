package agentmcp

// Social tools: social, friend, friend_rank, private_message,
// clan_chat_setup, clan_chat (Social.AgentMcp.js). The tools
// inject the same packets a client sends; the consumer in
// social.go applies them.

import (
	"encoding/json"
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// socialAct sends packets, waits a tick, and returns
// {...social, ...status} (TS act()).
func (rt *runtime) socialAct(username string, pkts []protocol.Packet) (map[string]any, error) {
	err := rt.onTickErr(func() error {
		p, err := rt.findPlayer(username)
		if err != nil {
			return err
		}
		return rt.sendPackets(p, pkts)
	})
	if err != nil {
		return nil, err
	}
	sleepTicks(rt.cycle, 1)
	return valueOnTick(func() (map[string]any, error) {
		p, err := rt.findPlayer(username)
		if err != nil {
			return nil, err
		}
		out := rt.socialMap(p)
		return mergeStatus(out, rt.statusMap(p)), nil
	})
}

func registerSocialTools(s *Server) {
	tool(s, "social",
		"A player's friends (rank, online), ignores, their own clan chat setup, and the clan chat they are in with its members.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				return rt.socialMap(p), nil
			})
		})

	tool(s, "friend",
		"Add or remove a friend, or ignore/unignore a player, by name.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"action": schemaEnum("Action to take", "add", "remove", "ignore", "unignore"),
			"name":   schemaString("Player name (1-12 characters)"),
		}, "player", "action", "name"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Action string `json:"action"`
				Name   string `json:"name"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			actions := map[string]string{
				"add": "add_friend", "remove": "remove_friend",
				"ignore": "add_ignore", "unignore": "remove_ignore",
			}
			action, ok := actions[args.Action]
			if !ok {
				return nil, fmt.Errorf("action must be add, remove, ignore or unignore")
			}
			pkt, err := buildFriendsChatActionPacket(action, args.Name, 0)
			if err != nil {
				return nil, err
			}
			return rt.socialAct(args.Player, []protocol.Packet{pkt})
		})

	tool(s, "friend_rank",
		"Give a friend a clan chat rank (what the clan chat setup's entry/talk/kick ranks compare against).",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"name":   schemaString("Friend name"),
			"rank":   schemaEnum("Rank to give", friendRanks...),
		}, "player", "name", "rank"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Name   string `json:"name"`
				Rank   string `json:"rank"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			value, ok := friendRankValue(args.Rank)
			if !ok {
				return nil, fmt.Errorf("rank must be one of Friend, Recruit, Corporal, Sergeant, Lieutenant, Captain, General")
			}
			pkt, err := buildFriendsChatActionPacket("set_friend_rank", args.Name, value)
			if err != nil {
				return nil, err
			}
			return rt.socialAct(args.Player, []protocol.Packet{pkt})
		})

	tool(s, "private_message",
		"Send a private message to a player on the friends list.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"to":     schemaString("Recipient name (1-12 characters)"),
			"text":   schemaString("Message text (1-160 characters)"),
		}, "player", "to", "text"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				To     string `json:"to"`
				Text   string `json:"text"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			pkt := buildPrivateMessagePacket(args.To, args.Text)
			return rt.socialAct(args.Player, []protocol.Packet{pkt})
		})

	tool(s, "clan_chat_setup",
		"Set up the player's own clan chat through its setup screen: name it, set who may enter, talk and kick, or disable it. While the channel is on, changes reach it after 100 ticks; joining is separate.",
		schemaObject(map[string]any{
			"player":  playerSchema(),
			"name":    schemaString("Channel name (1-12 characters)"),
			"entry":   schemaEnum("Who may enter", channelRanks...),
			"talk":    schemaEnum("Who may talk", channelRanks...),
			"kick":    schemaEnum("Who may kick", channelRanks[3:]...),
			"disable": schemaBool("Disable the channel"),
		}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player  string `json:"player"`
				Name    string `json:"name"`
				Entry   string `json:"entry"`
				Talk    string `json:"talk"`
				Kick    string `json:"kick"`
				Disable *bool  `json:"disable"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.Name == "" && args.Entry == "" && args.Talk == "" && args.Kick == "" && !boolOr(args.Disable, false) {
				return nil, fmt.Errorf("Give a name, a rank to change, or disable: true")
			}
			// Go has no setup screen (gap 53): the setters apply
			// directly, preserving ranks not named in the call.
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				rel := p.Relations()
				if boolOr(args.Disable, false) {
					rel.SetFriendsChatChannelName("")
					return nil
				}
				if args.Name != "" {
					rel.SetFriendsChatChannelName(args.Name)
				}
				entry, talk, kick := rel.GetFriendsChatEntryRank(), rel.GetFriendsChatTalkRank(), rel.GetFriendsChatKickRank()
				if args.Entry != "" {
					v, ok := channelRankValue(args.Entry)
					if !ok {
						return fmt.Errorf("entry must be a channel rank")
					}
					entry = v
				}
				if args.Talk != "" {
					v, ok := channelRankValue(args.Talk)
					if !ok {
						return fmt.Errorf("talk must be a channel rank")
					}
					talk = v
				}
				if args.Kick != "" {
					v, ok := channelRankValue(args.Kick)
					if !ok {
						return fmt.Errorf("kick must be a channel rank")
					}
					kick = v
				}
				rel.SetFriendsChatRanks(entry, talk, kick)
				return nil
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			return valueOnTick(func() (map[string]any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				out := rt.socialMap(p)
				return mergeStatus(out, rt.statusMap(p)), nil
			})
		})

	tool(s, "clan_chat",
		"Join a clan chat by its owner's name, leave it, kick a member (needs the kick rank), or say something in it.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"action": schemaEnum("Action to take", "join", "leave", "kick", "say"),
			"name":   schemaString("Channel owner (join) or member (kick) name"),
			"text":   schemaString("Text to say (say)"),
		}, "player", "action"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Action string `json:"action"`
				Name   string `json:"name"`
				Text   string `json:"text"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			var pkt protocol.Packet
			switch args.Action {
			case "say":
				if args.Text == "" {
					return nil, fmt.Errorf("say needs text")
				}
				pkt = buildChatPacket(args.Text, "friends_chat", 0)
			case "leave":
				p, err := buildFriendsChatActionPacket("leave", "", 0)
				if err != nil {
					return nil, err
				}
				pkt = p
			case "join", "kick":
				if args.Name == "" {
					return nil, fmt.Errorf("%s needs a name", args.Action)
				}
				p, err := buildFriendsChatActionPacket(args.Action, args.Name, 0)
				if err != nil {
					return nil, err
				}
				pkt = p
			default:
				return nil, fmt.Errorf("action must be join, leave, kick or say")
			}
			return rt.socialAct(args.Player, []protocol.Packet{pkt})
		})
}

// Ensure game import is used even if helpers move.
var _ = game.StringToLong
