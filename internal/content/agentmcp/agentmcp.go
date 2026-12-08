package agentmcp

// AgentMcp plugin registration and server construction. The
// plugin registers like every other content package (blank
// import in cmd/server/pluginwiring.go); the HTTP listener
// itself starts only under AGENT_MCP=1, from Server.Start, so
// the Android build (which never sets the env var) carries the
// code but never opens the port.

import (
	"encoding/json"
	"log"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

func init() {
	plugins.Register(plugins.Plugin{
		Name:        "AgentMcp",
		Description: "MCP server that lets an agent drive players through the normal client protocol (Phase 70 core tools).",
		Register:    register,
	})
}

func register(api *plugins.Api) {
	rt.api = api
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { rt.onLogin(e.Player) })
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { rt.onLogout(e.Player) })
	api.OnPlayerDisconnect(func(e *plugins.PlayerDisconnectEvent) {
		rt.clearRights(e.Player)
		rt.clans.leave(e.Player)
	})
	api.OnCustomEvent("agent-mcp:normal-player", func(payload any) {
		if p := playerFromPayload(payload); p != nil {
			rt.normalPlayer(p)
		}
	})
	api.OnSocialPacket(rt.onSocialPacket)
}

func playerFromPayload(payload any) *game.Player {
	switch v := payload.(type) {
	case *game.Player:
		return v
	case map[string]any:
		if p, ok := v["player"].(*game.Player); ok {
			return p
		}
	}
	return nil
}

// NewToolServer builds the MCP server with all 85 tools
// registered: the 41 Phase 70 core tools (Session 3, World 14,
// Travel 1, Dialogue 4, Bank 3, Shop 3, Social 6, Testing 7),
// the 36 Phase 71a tools (Edit 7, EditBuild 5, EditNpcs 5,
// EditStyles 3, EditTemplates 4, EditGenerators 3, EditTerrain
// 5, Cache 4), and the 8 Phase 71b tools (Load 3, Perf 3,
// Vision 2). EditSizes' find_similar_locs is held out pending
// Tyler's loc-sizes.json import decision (PHASE71A_PLAN §2);
// QuestHelper's 3 tools are excluded (unported Java-bridge
// runtime).
func NewToolServer() *Server {
	s := NewServer()
	registerSessionTools(s)
	registerWorldTools(s)
	registerTravelTools(s)
	registerDialogueTools(s)
	registerBankTools(s)
	registerShopTools(s)
	registerSocialTools(s)
	registerTestingTools(s)
	registerEditTools(s)
	registerEditBuildTools(s)
	registerEditNpcTools(s)
	registerEditStyleTools(s)
	registerEditTemplateTools(s)
	registerEditGeneratorTools(s)
	registerTerrainTools(s)
	registerCacheTools(s)
	registerLoadTools(s)
	registerPerfTools(s)
	registerVisionTools(s)
	return s
}

// StartIfEnabled starts the MCP listener when AGENT_MCP=1.
// Returns (nil, nil) when disabled. cmd/server owns the
// returned listener's lifecycle.
func StartIfEnabled(logger *log.Logger) (*Listener, error) {
	if !Enabled() {
		return nil, nil
	}
	l, err := StartListener(NewToolServer(), "127.0.0.1", Port())
	if err != nil {
		return nil, err
	}
	if logger != nil {
		logger.Printf("[agent-mcp] listening on http://127.0.0.1:%d/mcp", l.Port)
	}
	return l, nil
}

func tool(s *Server, name, description string, schema json.RawMessage, handler func(args json.RawMessage) (any, error)) {
	s.Register(Tool{Name: name, Description: description, Schema: schema, Handler: handler})
}
