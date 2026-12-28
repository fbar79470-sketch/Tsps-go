package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ReportAbuse (ReportAbuse.plugin.js).

var reportRules = map[int]string{
	3: "Exploiting a bug", 4: "Staff impersonation",
	5: "Buying/selling accounts and services", 6: "Macroing or use of bots",
	7:  "PvP Cheating / Boxing in the Deadman Tournament",
	8:  "Real-world trading / Encouraging rule breaking",
	10: "Advertising websites", 11: "Muling in the Deadman Tournament",
	12: "Asking for or providing contact information", 14: "Scamming",
	15: "Seriously offensive language", 16: "Solicitation",
	17: "Disruptive behaviour", 18: "Offensive display name",
	19: "Real-life threats", 20: "Breaking real-world laws",
	21: "Player-run Games of Chance / Deathmatching",
}

func reportOptionDisabled(p *game.Player) bool {
	if saved, ok := p.GetAttribute("settings:values").(map[string]any); ok {
		if value, ok := attrInt(saved["varbit:1334"]); ok {
			return value == 1
		}
	}
	return getVarbit(p, 1334) == 1
}

func sendReportOption(p *game.Player) {
	option := "Report"
	if reportOptionDisabled(p) {
		option = ""
	}
	if s := senderOf(p); s != nil {
		s.SendPlayerOption(8, option, false)
	}
}

func openReportForm(p *game.Player, name string) bool {
	if p.Busy() {
		p.SendMessage("Please finish what you're doing first.")
		return true
	}
	s := senderOf(p)
	if s == nil {
		return true
	}
	s.SendVarbit(10689, 1)
	s.SendSubInterface((162<<16)|567, 875, 1)
	hasName := 0
	if name != "" {
		hasName = 1
	}
	s.SendClientScript(5084,
		game.ClientScriptInt(1), game.ClientScriptInt(hasName),
		game.ClientScriptString(name))
	return true
}

// ReportAbusePlugin is ReportAbuse.plugin.js.
var ReportAbusePlugin = plugins.Plugin{
	Name:        "ReportAbuse",
	Description: "Report option on players and the chatbox Report button open the report form; submitted reports are written to a JSON-lines file.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			sendReportOption(event.Player)
		})
		api.OnPlayerOption(func(event *plugins.PlayerOptionEvent) {
			if event.Option != 8 || reportOptionDisabled(event.Player) {
				return
			}
			event.Handled = true
			openReportForm(event.Player, event.Target.Username)
		})
		api.OnCustomEvent("settings:setting-clicked", func(payload any) {
			m := payloadMap(payload)
			if m == nil || m["handled"] == true {
				return
			}
			if settingID, _ := attrInt(m["settingId"]); settingID != 372 {
				return
			}
			p := payloadPlayer(payload)
			if p == nil {
				return
			}
			m["handled"] = true
			value := 1
			if reportOptionDisabled(p) {
				value = 0
			}
			api.EmitCustomEvent("settings:set", map[string]any{
				"player": p, "settingId": 372, "value": value,
			})
			sendReportOption(p)
		})
		api.OnInterfaceActionButton([]int{(162 << 16) | 31},
			func(event *plugins.InterfaceActionClickEvent) bool {
				opID := event.Action
				if event.HasOpID {
					opID = event.OpID
				}
				if opID != 2 {
					return false
				}
				return openReportForm(event.Player, "")
			})
		api.OnInterfaceActionButton([]int{(875 << 16) | 23},
			func(event *plugins.InterfaceActionClickEvent) bool {
				s := senderOf(event.Player)
				if s != nil {
					s.SendVarbit(10689, 0)
					s.CloseSubInterface((162 << 16) | 567)
					s.SendClientScript(5085)
				}
				return true
			})
		api.OnSocialPacket(func(event *plugins.SocialPacketEvent) {
			packet := event.Packet
			if packet.Kind != game.SocialPacketReportAbuse {
				return
			}
			event.Handled = true
			reported := strings.TrimSpace(packet.Name)
			if len(reported) > 12 {
				reported = reported[:12]
			}
			rule, ok := reportRules[packet.RuleID]
			if reported == "" || !ok {
				return
			}
			p := event.Player
			report := map[string]any{
				"time":     time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00"),
				"reporter": p.Username, "reported": reported,
				"ruleId": packet.RuleID, "rule": rule,
				"mute": packet.Mute && shared.hasStaffRights(p),
			}
			file := os.Getenv("OSRS_ABUSE_REPORTS_FILE")
			if file == "" {
				file = "./data/saves/abuse-reports.jsonl"
			}
			if absolute, err := filepath.Abs(file); err == nil {
				file = absolute
			}
			encoded, _ := json.Marshal(report)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
				if handle, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
					_, _ = handle.Write(append(encoded, '\n'))
					_ = handle.Close()
				}
			}
			announced := map[string]any{}
			for key, value := range report {
				announced[key] = value
			}
			announced["reporter"] = p
			api.EmitCustomEvent("report:abuse", announced)
		})
	},
}
