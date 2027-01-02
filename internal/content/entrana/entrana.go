// Package entrana is the Go port of the Entrana plugin
// (server/plugins/npcs/Entrana.plugin.js, 123 lines):
// the Port Sarim / Entrana ferry monks search carried
// items for weapons, armour, jars and supplies, with the
// Wiki's exceptions, and board/return through the
// "Monk of Entrana" transcript.
//
// storage:contents is answered by the looting bag and
// StorageItems owners (Phase 211 typed answer); an
// uninspectable container is still refused — exactly
// upstream when the owning plugin is absent.
package entrana

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	page           = "Monk of Entrana"
	boardAction    = "b8yDey"
	returnAction   = "lbXVJH"
	searchStep     = "hmJbfY"
	saradominStep  = "pTEzrk"
	gearStep       = "Oio4-G"
	jarStep        = "2YlCt1"
	supplyStep     = "1-jMaw"
	allowedStep    = "Q8WkXt"
	boardTileX     = 2834
	boardTileY     = 3331
	returnTileX    = 3048
	returnTileY    = 3231
	ferryPlane     = 1
	lootingBagName = "looting bag"
	tackleBoxName  = "tackle box"
)

var (
	portMonks      = map[int]bool{1165: true, 1166: true, 1167: true}
	islandMonks    = map[int]bool{1168: true, 1169: true, 1170: true}
	conditionSteps = map[string]bool{
		searchStep: true, saradominStep: true, gearStep: true,
		jarStep: true, supplyStep: true, allowedStep: true,
	}
	teamCapeRe   = regexp.MustCompile(`^team-(?:[1-9]|[1-4][0-9]|50) cape$`)
	braceletRe   = regexp.MustCompile(`\bbracelet\b`)
	harpoonRe    = regexp.MustCompile(`(?i)harpoon`)
	implingJarRe = regexp.MustCompile(`^(?:(?:baby|young|gourmet|earth|essence|eclectic|nature|magpie|ninja|dragon|lucky|crystal) )?impling jar$`)
)

// CheckRequest is the "entrana:check-items" query payload:
// Allowed/Reason answer, Handled marks answered. A
// map[string]any payload with player/allowed/reason/
// handled keys is answered in place too (the TS shape).
type CheckRequest struct {
	Player  *game.Player
	Allowed bool
	Reason  string
	Handled bool
}

// ContentsRequest is the "storage:contents" query this
// plugin asks container owners; unhandled refuses.
type ContentsRequest struct {
	Player   *game.Player
	Item     game.Item
	Contents []game.Item
	Handled  bool
}

type entrana struct {
	api     *plugins.Api
	boarded map[*game.Player]bool
}

var shared = &entrana{boarded: make(map[*game.Player]bool)}

func isMonk(npcID int) bool { return portMonks[npcID] || islandMonks[npcID] }

// allowedEquipment mirrors allowedEquipment: exact-name
// exceptions, amulet/ring/ammo slots (wearPos 2/12/13,
// which EquipmentSlot returns), bracelets in the hands
// slot, team capes. Robes/capes in general are not exempt.
func allowedEquipment(p *game.Player, id int, name string) bool {
	if allowedNames[name] {
		return true
	}
	slot := -1
	if defs := p.ItemDefinitions(); defs != nil {
		slot = defs.EquipmentSlot(id)
	}
	if slot == 2 || slot == 12 || slot == 13 {
		return true
	}
	if slot == 9 && braceletRe.MatchString(name) {
		return true
	}
	if teamCapeRe.MatchString(name) {
		return true
	}
	switch name {
	case "team cape i", "team cape x", "team cape zero":
		return true
	}
	return false
}

// restriction returns the refusal reason for one carried
// item, "" when it may travel (restriction).
func (e *entrana) restriction(p *game.Player, item game.Item) string {
	defs := p.ItemDefinitions()
	if defs != nil && defs.IsNoted(item.ID()) {
		return "" // monks do not inspect bank notes
	}
	name := strings.ToLower(p.ItemName(item.ID()))
	if forbiddenIDs[item.ID()] {
		return "gear"
	}
	if name == lootingBagName || name == tackleBoxName {
		request := &ContentsRequest{Player: p, Item: item}
		if e.api != nil {
			e.api.EmitCustomEvent("storage:contents", request)
		}
		if !request.Handled {
			return "gear"
		}
		for _, entry := range request.Contents {
			if name == tackleBoxName {
				slot := -1
				if defs != nil {
					slot = defs.EquipmentSlot(entry.ID())
				}
				if slot == 3 && harpoonRe.MatchString(p.ItemName(entry.ID())) {
					return "gear"
				}
			} else if e.restriction(p, entry) != "" {
				return "gear"
			}
		}
		return ""
	}
	if implingJarRe.MatchString(name) {
		return "jar"
	}
	if supplyNames[name] {
		return "supply"
	}
	if forbiddenNames[name] {
		if strings.Contains(name, "saradomin") {
			return "saradomin"
		}
		return "gear"
	}
	if allowedEquipment(p, item.ID(), name) {
		return ""
	}
	if src, ok := defs.(game.ItemBonusSource); ok && src != nil {
		bonuses := src.ItemBonuses(item.ID())
		for i := 0; i < 10 && i < len(bonuses); i++ {
			if bonuses[i] != 0 {
				if strings.Contains(name, "saradomin") {
					return "saradomin"
				}
				return "gear"
			}
		}
	}
	return ""
}

// admission runs the full carried-items search.
func (e *entrana) admission(p *game.Player) (bool, string) {
	reasons := map[string]bool{}
	items := append(p.Inventory().GetValidItems(), p.Equipment().GetValidItems()...)
	for _, item := range items {
		if reason := e.restriction(p, item); reason != "" {
			reasons[reason] = true
		}
	}
	for _, reason := range []string{"saradomin", "gear", "jar", "supply"} {
		if reasons[reason] {
			return false, reason
		}
	}
	return true, ""
}

func (e *entrana) checkItems(payload any) {
	switch request := payload.(type) {
	case *CheckRequest:
		if request == nil || request.Player == nil {
			return
		}
		if request.Handled && !request.Allowed {
			return
		}
		request.Allowed, request.Reason = e.admission(request.Player)
		request.Handled = true
	case map[string]any:
		if handled, _ := request["handled"].(bool); handled {
			if allowed, _ := request["allowed"].(bool); !allowed {
				return
			}
		}
		p, _ := request["player"].(*game.Player)
		if p == nil {
			return
		}
		allowed, reason := e.admission(p)
		request["allowed"] = allowed
		if reason == "" {
			request["reason"] = nil
		} else {
			request["reason"] = reason
		}
		request["handled"] = true
	}
}

func (e *entrana) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil {
		return nil
	}
	if portMonks[ctx.NpcID] {
		return plugins.DialogueVariantOnPage(page, "standard-dialogue-port-sarim")
	}
	if islandMonks[ctx.NpcID] {
		return plugins.DialogueVariantOnPage(page, "standard-dialogue-entrana")
	}
	return nil
}

func (e *entrana) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !portMonks[event.NpcID] ||
		!event.HasStepID || !conditionSteps[event.StepID] {
		return nil
	}
	if event.StepID == searchStep {
		answer := !e.boarded[event.Player]
		return &answer
	}
	allowed, reason := e.admission(event.Player)
	var answer bool
	switch event.StepID {
	case saradominStep:
		answer = reason == "saradomin"
	case gearStep:
		answer = reason == "gear"
	case jarStep:
		answer = reason == "jar"
	case supplyStep:
		answer = reason == "supply"
	case allowedStep:
		answer = allowed
	}
	return &answer
}

func moveTo(p *game.Player, loc game.Location) {
	p.MovementQueue().Reset(true)
	p.SetLocation(loc)
	p.MovementQueue().HandleRegionChange()
}

func (e *entrana) dialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.Handled || !isMonk(event.NPCID) {
		return
	}
	p := event.Player
	switch {
	case event.StepID == boardAction && portMonks[event.NPCID]:
		event.Handled = true
		if allowed, reason := e.admission(p); !allowed {
			recordRefusal251(p, reason)
			event.End = true
			p.SendMessage("You cannot take weapons, armour or other forbidden items to Entrana.")
			return
		}
		bump251(p, boardingsAttr251)
		e.boarded[p] = true
		moveTo(p, game.Location{X: boardTileX, Y: boardTileY, Z: ferryPlane})
		if e.api != nil {
			e.api.EmitCustomEvent("entrana:boarded", map[string]any{"player": p})
		}
	case event.StepID == returnAction && islandMonks[event.NPCID]:
		event.Handled = true
		bump251(p, returnsAttr251)
		moveTo(p, game.Location{X: returnTileX, Y: returnTileY, Z: ferryPlane})
	}
}

func (e *entrana) resetSession(p *game.Player) {
	if p != nil {
		delete(e.boarded, p)
	}
}

// Plugin is the registered Entrana plugin.
var Plugin = plugins.Plugin{
	Name:        "Entrana",
	Description: "Enforces Entrana's item restrictions on ferry and balloon travel: the monks search for armour, weapons, jars and supplies, with the Wiki's exceptions.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.registerEntranaScoreboard251(api)
		api.OnNpcDialogueVariant(shared.selectVariant)
		api.OnNpcDialogueCondition(shared.answerCondition)
		api.OnCustomEvent("entrana:check-items", shared.checkItems)
		api.OnCustomEvent("npc-dialogue:action", shared.dialogueAction)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				shared.resetSession(event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				shared.resetSession(event.Player)
			}
		})
	},
}

func init() { plugins.Register(Plugin) }
