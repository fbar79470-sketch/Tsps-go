package areas

import (
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 121 town areas: PortPhasmatysGhosts, ResourceArea.

// --- PortPhasmatysGhosts (139).

var ghostTownNames = map[string]bool{
	"Ghost sailor": true, "Ghost banker": true,
	"Ghost innkeeper": true, "Ghost shopkeeper": true,
	"Ghost villager": true, "Ghost captain": true,
	"Gravingas": true, "Metarialus": true,
}

const (
	ghostWail          = "Woooo wooo wooooo woooo"
	ghostCannot        = "You cannot understand the ghost."
	ghostBankerID      = 3003 // GHOST_BANKER
	ghostQuickBankVar  = "quick-banking-while-not-wearing-a-ghostspeak-amulet-or-morytania-legs-2-or-above"
	ghostQuickBankStep = "_uIcDa"
	ghostWithVariant   = "standard-dialogue-with-ghostspeak"
	ghostTownBoothName = "ahoy_bankbooth"
)

var (
	ghostWithoutVariant = regexp.MustCompile(`(without|not-wear).*ghostspeak`)
	ghostConditionRe    = regexp.MustCompile(`^If the player (?:is wearing|wears|is not wearing|does not wear)(?: either)? (?:a ghostspeak amulet|an amulet of ghostspeak)(?: or (?:the )?Morytania legs 2(?: or above|\+))?:$`)
	ghostNegatedRe      = regexp.MustCompile(`^If the player (?:is not wearing|does not wear)`)
)

func ghostPageVariant(name string, pages []plugins.NpcDialoguePage,
	matches func(string) bool) string {
	for _, page := range pages {
		if !strings.HasPrefix(page.Page, name) {
			continue
		}
		for _, variant := range page.Variants {
			if variant != ghostQuickBankVar && matches(variant) {
				return variant
			}
		}
	}
	return ""
}

func (s *state) ghostVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx.Definition == nil || !ghostTownNames[ctx.Definition.Name()] {
		return nil
	}
	name := ctx.Definition.Name()
	if !understandsGhosts(ctx.Player) {
		return plugins.DialogueVariant(ghostPageVariant(name, ctx.Pages,
			func(v string) bool { return ghostWithoutVariant.MatchString(v) }))
	}
	return plugins.DialogueVariant(ghostPageVariant(name, ctx.Pages,
		func(v string) bool { return v == ghostWithVariant }))
}

func (s *state) ghostCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e.Definition == nil || !ghostTownNames[e.Definition.Name()] ||
		!ghostConditionRe.MatchString(e.Text) {
		return nil
	}
	return boolPtr(ghostNegatedRe.MatchString(e.Text) != understandsGhosts(e.Player))
}

func (s *state) ghostWail(e *plugins.NpcInteractionEvent) bool {
	if understandsGhosts(e.Player) {
		return false
	}
	if dm := e.Player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, e.NpcID, ghostWail)).
			Add(game.NewStatementDialogue(1, ghostCannot)))
	}
	return true
}

func (s *state) ghostQuickBank(p *game.Player, npc *game.NPC) bool {
	req := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: ghostBankerID, HasNPCID: true,
		DefinitionName: "Ghost banker", DefinitionID: ghostBankerID,
		Variant: ghostQuickBankVar, HasVariant: true, Exact: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

var PortPhasmatysGhostsPlugin = plugins.Plugin{
	Name:        "PortPhasmatysGhosts",
	Description: "Port Phasmatys ghosts: understood only through ghostspeak; the ghost bankers' quick-bank without it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnNpcDialogueVariant(shared.ghostVariant)
		api.OnNpcDialogueCondition(shared.ghostCondition)
		api.OnNpcInteraction("Ghost innkeeper", map[string]plugins.NpcInteractionHandler{
			"Talk-to": shared.ghostWail,
		})
		api.OnNpcInteraction("Ghost shopkeeper", map[string]plugins.NpcInteractionHandler{
			"Trade": shared.ghostWail,
		})
		api.OnNpcInteraction("Ghost banker", map[string]plugins.NpcInteractionHandler{
			"Bank": func(e *plugins.NpcInteractionEvent) bool {
				if understandsGhosts(e.Player) {
					return false
				}
				return shared.ghostQuickBank(e.Player, e.NPC)
			},
		})
		api.OnObjectInteractionNamed("Bank booth", map[string]plugins.ObjectInteractionHandler{
			"Bank": func(e *plugins.ObjectInteractionEvent) bool {
				if shared.defs == nil || understandsGhosts(e.Player) {
					return false
				}
				boothID, ok, err := shared.defs.GetLocId(ghostTownBoothName)
				if err != nil || !ok || e.ObjectID != boothID {
					return false
				}
				return shared.ghostQuickBank(e.Player, nil)
			},
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			ev, ok := payload.(*game.NpcDialogueActionEvent)
			if ok && ev.Kind == "message" && ev.StepID == ghostQuickBankStep {
				ev.Box = &game.NpcDialogueBox{Statement: true}
			}
		})
	},
}

// --- ResourceArea (196).

const (
	resourceGateID   = 26760
	resourceWallID   = 38848
	resourceLeafID   = 1548
	resourceLeafFace = 2
	resourceFullFee  = 7500
	resourceNoCoins  = "You don't have enough coins."
)

var (
	resourceGateTile    = game.Location{X: 3184, Y: 3944, Z: 0}
	resourceOutsideTile = game.Location{X: 3184, Y: 3945, Z: 0}
	resourceGateStands  = map[game.Location]bool{
		{X: 3184, Y: 3945, Z: 0}: true, {X: 3184, Y: 3944, Z: 0}: true,
		{X: 3183, Y: 3943, Z: 0}: true, {X: 3184, Y: 3943, Z: 0}: true,
		{X: 3185, Y: 3943, Z: 0}: true,
	}
	resourceFees = []struct {
		tier string
		fee  int
	}{{"elite", 0}, {"hard", 3750}, {"medium", 6000}}
)

func resourceInArea(at game.Location) bool {
	return at.Z == 0 && at.X >= 3174 && at.X <= 3197 && at.Y >= 3925 && at.Y <= 3944
}

func (s *state) resourceFee(p *game.Player) int {
	for _, row := range resourceFees {
		if s.diaryComplete(p, "wilderness", row.tier) {
			return row.fee
		}
	}
	return resourceFullFee
}

func resourceNearGate(p *game.Player) bool {
	return p != nil && resourceGateStands[p.Location()]
}

func resourceIsOutside(p *game.Player) bool {
	return p.Location().Y >= resourceOutsideTile.Y
}

// resourceSwing shows the gate open/shut to the crossing
// player (upstream: all viewers in scene; named gap).
func (s *state) resourceSwing(p *game.Player, opening bool) {
	snd := fadeSenderOf(p)
	if snd == nil {
		return
	}
	typ, face := 0, 1
	if objects := s.objectManager(); objects != nil {
		if gate := objects.Get(resourceGateID, resourceGateTile); gate != nil {
			typ, face = gate.Type(), gate.Face()
		}
	}
	if opening {
		snd.SendObjectRemoval(resourceGateTile.X, resourceGateTile.Y, 0, typ, face)
		snd.SendObject(resourceWallID, resourceGateTile.X, resourceGateTile.Y, 0, typ, face)
		snd.SendObject(resourceLeafID, resourceOutsideTile.X, resourceOutsideTile.Y, 0, 0, resourceLeafFace)
	} else {
		snd.SendObjectRemoval(resourceGateTile.X, resourceGateTile.Y, 0, typ, face)
		snd.SendObjectRemoval(resourceOutsideTile.X, resourceOutsideTile.Y, 0, 0, resourceLeafFace)
		snd.SendObject(resourceGateID, resourceGateTile.X, resourceGateTile.Y, 0, typ, face)
	}
}

var resourceCrossing sync.Map // *game.Player -> bool

func (s *state) resourceCross(p *game.Player, entering bool) {
	if agility.IsBusy(p) {
		return
	}
	if _, busy := resourceCrossing.LoadOrStore(p, true); busy {
		return
	}
	swingAndStep := func(target game.Location) {
		s.resourceSwing(p, true)
		agility.RunObstacle(p, nil, []agility.ObstacleStep{agility.WalkStep(target)}, false)
		s.after(2, func() {
			s.resourceSwing(p, false)
			resourceCrossing.Delete(p)
		})
	}
	if entering {
		if snd := senderOf(p); snd != nil {
			snd.SendSound(71, 1, 0)
			snd.SendSound(2400, 1, 0)
		}
		swingAndStep(resourceGateTile)
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.SendSound(71, 1, 0)
	}
	s.after(2, func() { swingAndStep(resourceOutsideTile) })
}

func (s *state) resourcePay(p *game.Player, asked int) {
	if !resourceNearGate(p) || !resourceIsOutside(p) || agility.IsBusy(p) {
		return
	}
	if _, busy := resourceCrossing.Load(p); busy {
		return
	}
	fee := s.resourceFee(p)
	if fee != asked {
		s.resourceAsk(p)
		return
	}
	if p.Inventory().GetAmount(coinsID) < fee {
		p.SendMessage(resourceNoCoins)
		return
	}
	p.Inventory().DeleteNumber(coinsID, fee)
	p.SendTypedMessage(spamChatType,
		"You pay "+itoa(fee)+" coins and enter the resource arena.", "")
	s.resourceCross(p, true)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}

func (s *state) resourceAsk(p *game.Player) {
	fee := s.resourceFee(p)
	if fee == 0 {
		s.resourceCross(p, true)
		return
	}
	if s.prompt != nil {
		s.prompt(p, "Pay "+itoa(fee)+" coins to enter?",
			"Yes", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
				s.resourcePay(player, fee)
			}),
			"No", plugins.PromptCallback(func(*game.Player, int, string) {}))
	}
}

var ResourceAreaPlugin = plugins.Plugin{
	Name:        "ResourceArea",
	Description: "Wilderness Resource Area gate: Mandrith's 6,000 coin entry fee, the gate swinging open and free exit from inside.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectClick([]int{resourceGateID}, 1,
			func(e *plugins.ObjectInteractionEvent) bool {
				if !resourceNearGate(e.Player) {
					return true
				}
				if resourceIsOutside(e.Player) {
					shared.resourceAsk(e.Player)
				} else {
					shared.resourceCross(e.Player, false)
				}
				return true
			})
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			if e.Player != nil && resourceInArea(e.Player.Location()) {
				game.MovePlayerTo(e.Player, resourceOutsideTile)
			}
		})
	},
}
