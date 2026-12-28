package agentmcp

// Session tools: login, logout, disconnect
// (Session.AgentMcp.js).

import (
	"encoding/json"
	"fmt"

	"osrs-go-server/internal/protocol"
)

func registerSessionTools(s *Server) {
	tool(s, "login",
		"Log a player in with no client attached, through the normal login (a new name creates the account with this password). They stay online until logout; drive them with the other tools. A new account's first-login screens (the character designer, the Ironman setup) are skipped unless onboarding is \"show\": they hold every world click until answered.",
		schemaObject(map[string]any{
			"username":   schemaString("Account name (1-12 characters)"),
			"password":   schemaString("Account password (1-64 characters)"),
			"onboarding": schemaEnum("skip: close a new account's character designer and Ironman setup (default look, no Ironman mode); show: leave them for the test", "skip", "show"),
		}, "username", "password"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Username   string `json:"username"`
				Password   string `json:"password"`
				Onboarding string `json:"onboarding"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if len(args.Username) < 1 || len(args.Username) > 12 {
				return nil, fmt.Errorf("username must be 1-12 characters")
			}
			if len(args.Password) < 1 || len(args.Password) > 64 {
				return nil, fmt.Errorf("password must be 1-64 characters")
			}
			onboarding := args.Onboarding
			if onboarding == "" {
				onboarding = "skip"
			}
			if rt.seams.WorldPort == nil || rt.seams.LoginDeps == nil {
				return nil, fmt.Errorf("headless login is not wired")
			}
			if _, err := rt.headlessLogin(args.Username, args.Password); err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			// Headless sessions are normal players: drop the
			// login grant (TS agent-mcp:normal-player), then skip
			// first-login screens when asked.
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Username)
				if err != nil {
					return err
				}
				rt.normalPlayer(p)
				if onboarding == "skip" && rt.api != nil {
					rt.api.EmitCustomEvent("account:skip-onboarding", map[string]any{"player": p})
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			status, err := rt.statusOf(args.Username)
			if err != nil {
				return nil, err
			}
			return mergeStatus(map[string]any{"username": args.Username}, status), nil
		})

	tool(s, "logout",
		"Log a player out as if they clicked the logout button; returns the refusal message if they can't leave yet.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				return rt.sendPackets(p, []protocol.Packet{buildLogoutPacket()})
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 2)
			if p := rt.findPlayerOrNil(args.Player); p != nil {
				status, err := rt.statusOf(args.Player)
				if err != nil {
					return nil, err
				}
				return mergeStatus(map[string]any{"loggedOut": false}, status), nil
			}
			rt.dropHeadless(args.Player)
			return map[string]any{"loggedOut": true}, nil
		})

	tool(s, "disconnect",
		"Drop a player's connection without logging out, as a closed tab or lost connection does. A player hit in the last 10 seconds stays in the world (and can still be attacked) until combat ends or 60 seconds pass.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if conn := rt.headlessConn(args.Player); conn != nil {
					conn.Close(1000, "disconnect")
					rt.dropHeadless(args.Player)
					return nil
				}
				if p.Session != nil {
					p.Session.Close(1000, "disconnect")
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 2)
			if rt.findPlayerOrNil(args.Player) != nil {
				status, err := rt.statusOf(args.Player)
				if err != nil {
					return nil, err
				}
				return mergeStatus(map[string]any{"inWorld": true}, status), nil
			}
			return map[string]any{"inWorld": false}, nil
		})
}
