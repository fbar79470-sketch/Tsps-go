package smalls

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fresh content (Tyler-ordered, no upstream plugin):
// Highwayman toll dialogue and Splitbark creation.

const highwaymanToll = 10

func (s *shared) highwaymanTalk(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil || e.NPC == nil {
		return false
	}
	p, npc := e.Player, e.NPC
	npcID := e.NpcID
	if npcID == 0 {
		npcID = 518
	}
	npcChat(p, npcID, "Stand and deliver! Your money or your life!", func() {
		optionMenu(p, "What do you say?",
			[]string{"Here's 10 coins. Let me pass.", "I don't have that kind of money.", "Never! Prepare to fight!"},
			func(pick int) {
				switch pick {
				case 0:
					if p.Inventory() == nil || p.Inventory().GetAmount(coinsID) < highwaymanToll {
						npcChat(p, npcID, "You don't have 10 coins! Then it's your life!", func() {
							npc.GetCombat().SetTarget(&p.Mobile)
						})
						return
					}
					p.Inventory().DeleteNumber(coinsID, highwaymanToll)
					npcChat(p, npcID, "A pleasure doing business. On your way, then.", nil)
				case 1:
					npcChat(p, npcID, "Then I'll take it from your corpse!", func() {
						npc.GetCombat().SetTarget(&p.Mobile)
					})
				default:
					p.ForceChat("Never! Prepare to fight!")
					npc.GetCombat().SetTarget(&p.Mobile)
				}
			})
	})
	return true
}

var HighwaymanPlugin = plugins.Plugin{
	Name:        "HighwaymanToll",
	Description: "Fresh: Highwayman toll dialogue — pay 10 coins, plead poverty, or fight.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnNpcInteraction("Highwayman", map[string]plugins.NpcInteractionHandler{
			"Talk-to": instance.highwaymanTalk})
	},
}

// ---- Splitbark ----

const (
	barkID      = 3239
	fineClothID = 3470
	jalarastID  = 3232
)

type splitbarkPiece struct {
	name        string
	itemID      int
	bark, cloth int
	coins       int
}

// OSRS creation costs at Wizard Jalarast (Wizards' Tower).
// Set total 11 bark / 11 fine cloth matches sources; helm
// fee 6,000 verified OSRS Wiki Splitbark helm (Phase 116).
var splitbarkPieces = []splitbarkPiece{
	{name: "Splitbark helm", itemID: 3385, bark: 2, cloth: 2, coins: 6000},
	{name: "Splitbark body", itemID: 3387, bark: 4, cloth: 4, coins: 37000},
	{name: "Splitbark legs", itemID: 3389, bark: 3, cloth: 3, coins: 32000},
	{name: "Splitbark gauntlets", itemID: 3391, bark: 1, cloth: 1, coins: 1000},
	{name: "Splitbark boots", itemID: 3393, bark: 1, cloth: 1, coins: 1000},
}

func (s *shared) makeSplitbark(p *game.Player, piece splitbarkPiece) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	if inv.GetAmount(barkID) < piece.bark || inv.GetAmount(fineClothID) < piece.cloth {
		npcChat(p, jalarastID, "You need "+itoa(piece.bark)+" bark and "+itoa(piece.cloth)+
			" fine cloth for that piece.", nil)
		return
	}
	if inv.GetAmount(coinsID) < piece.coins {
		npcChat(p, jalarastID, "That will cost you "+commaNumber(piece.coins)+" coins, which you don't have.", nil)
		return
	}
	inv.DeleteNumber(barkID, piece.bark)
	inv.DeleteNumber(fineClothID, piece.cloth)
	inv.DeleteNumber(coinsID, piece.coins)
	inv.Adds(piece.itemID, 1)
	p.SendMessage("Wizard Jalarast makes you a " + piece.name + ".")
}

func (s *shared) jalarastTalk(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	p := e.Player
	npcChat(p, jalarastID, "I can make splitbark armour from bark and fine cloth, for a fee. What would you like?", func() {
		labels := make([]string, 0, len(splitbarkPieces)+1)
		for _, piece := range splitbarkPieces {
			labels = append(labels, piece.name+" ("+itoa(piece.bark)+" bark, "+
				itoa(piece.cloth)+" cloth, "+commaNumber(piece.coins)+" coins)")
		}
		labels = append(labels, "Nothing, thanks.")
		// OptionDialogue holds five; page the boots with Cancel.
		first := labels[:4]
		first = append(first, "More...")
		optionMenu(p, "Make splitbark armour", first, func(pick int) {
			if pick < 4 {
				s.makeSplitbark(p, splitbarkPieces[pick])
				return
			}
			optionMenu(p, "Make splitbark armour", []string{labels[4], labels[5]}, func(pick2 int) {
				if pick2 == 0 {
					s.makeSplitbark(p, splitbarkPieces[4])
				}
			})
		})
	})
	return true
}

var SplitbarkPlugin = plugins.Plugin{
	Name:        "Splitbark",
	Description: "Fresh: Wizard Jalarast makes splitbark armour from bark, fine cloth and coins.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnNpcInteraction("Wizard Jalarast", map[string]plugins.NpcInteractionHandler{
			"Talk-to": instance.jalarastTalk})
	},
}

func init() {
	plugins.Register(LightSourcesPlugin)
	plugins.Register(OilLightsPlugin)
	plugins.Register(DarknessPlugin)
	plugins.Register(TanningPlugin)
	plugins.Register(AlKharidGatePlugin)
	plugins.Register(StrayDogsPlugin)
	plugins.Register(GertrudePlugin)
	plugins.Register(AbyssalTentaclePlugin)
	plugins.Register(SlayerHelmetPlugin)
	plugins.Register(NeitiznotFaceguardPlugin)
	plugins.Register(SaradominSwordPlugin)
	plugins.Register(HighwaymanPlugin)
	plugins.Register(SplitbarkPlugin)
	plugins.Register(BrokenItemsPlugin)
}
