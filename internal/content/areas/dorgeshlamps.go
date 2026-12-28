package areas

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DorgeshKaanLamps (206 + data 66): ten broken lamps per
// player, six city parts syncing dorgesh_light_bulb_all bits,
// Fix / light orb at 52 Firemaking+Crafting. Upstream gaps
// kept: no nearby hint/arrow, no repair anim/sound, no
// dorgesh_bulbs_fixed varbit; other floors sharing a bit may
// look wrong.

const (
	lampBrokenAttr = "dorgesh-kaan-lamps:broken"
	lampFixedAttr  = "dorgesh-kaan-lamps:fixed"
	lightOrbID     = 10973
	emptyOrbID     = 10980
	lampFilament   = "You need to add a filament to that orb before you put it in."
)

// Lamp tiles transcribed from data/dorgesh-kaan-lamps.json,
// index = dorgesh_lamp_<index>.
var lampTiles = [64]game.Location{
	{X: 2699, Y: 5256, Z: 0}, {X: 2695, Y: 5260, Z: 0}, {X: 2740, Y: 5264, Z: 2}, {X: 2698, Y: 5269, Z: 0},
	{X: 2735, Y: 5278, Z: 0}, {X: 2739, Y: 5253, Z: 0}, {X: 2741, Y: 5283, Z: 2}, {X: 2749, Y: 5261, Z: 0},
	{X: 2736, Y: 5272, Z: 1}, {X: 2737, Y: 5298, Z: 2}, {X: 2738, Y: 5283, Z: 0}, {X: 2749, Y: 5292, Z: 0},
	{X: 2699, Y: 5305, Z: 1}, {X: 2739, Y: 5286, Z: 1}, {X: 2744, Y: 5299, Z: 0}, {X: 2690, Y: 5302, Z: 0},
	{X: 2737, Y: 5294, Z: 1}, {X: 2741, Y: 5294, Z: 2}, {X: 2698, Y: 5302, Z: 0}, {X: 2707, Y: 5274, Z: 0},
	{X: 2741, Y: 5287, Z: 2}, {X: 2741, Y: 5283, Z: 1}, {X: 2731, Y: 5272, Z: 1}, {X: 2736, Y: 5278, Z: 1},
	{X: 2709, Y: 5270, Z: 1}, {X: 2707, Y: 5278, Z: 1}, {X: 2744, Y: 5282, Z: 2}, {X: 2695, Y: 5294, Z: 1},
	{X: 2695, Y: 5294, Z: 2}, {X: 2699, Y: 5289, Z: 2}, {X: 2699, Y: 5305, Z: 2}, {X: 2695, Y: 5301, Z: 2},
	{X: 2693, Y: 5331, Z: 1}, {X: 2697, Y: 5344, Z: 1}, {X: 2705, Y: 5354, Z: 1}, {X: 2716, Y: 5364, Z: 1},
	{X: 2736, Y: 5363, Z: 1}, {X: 2739, Y: 5362, Z: 1}, {X: 2733, Y: 5350, Z: 1}, {X: 2742, Y: 5335, Z: 1},
	{X: 2738, Y: 5324, Z: 1}, {X: 2746, Y: 5355, Z: 2}, {X: 2739, Y: 5362, Z: 2}, {X: 2736, Y: 5363, Z: 2},
	{X: 2729, Y: 5368, Z: 2}, {X: 2705, Y: 5348, Z: 1}, {X: 2693, Y: 5333, Z: 1}, {X: 2691, Y: 5328, Z: 0},
	{X: 2701, Y: 5345, Z: 0}, {X: 2706, Y: 5354, Z: 0}, {X: 2701, Y: 5362, Z: 0}, {X: 2706, Y: 5369, Z: 0},
	{X: 2745, Y: 5360, Z: 0}, {X: 2739, Y: 5360, Z: 0}, {X: 2736, Y: 5350, Z: 0}, {X: 2747, Y: 5348, Z: 0},
	{X: 2741, Y: 5344, Z: 0}, {X: 2746, Y: 5323, Z: 0}, {X: 2749, Y: 5329, Z: 0}, {X: 2742, Y: 5327, Z: 0},
	{X: 2737, Y: 5324, Z: 0}, {X: 2744, Y: 5348, Z: 0}, {X: 2742, Y: 5341, Z: 1}, {X: 2701, Y: 5366, Z: 1},
}

type lampInfo struct {
	name string
	id   int
	bit  int
	part string
	tile game.Location
}

func lampPartOf(y, z int) string {
	half := "south"
	if y >= 5312 {
		half = "north"
	}
	return fmt.Sprintf("%d:%s", z, half)
}

func lampOpposite(part string) string {
	var z int
	var half string
	fmt.Sscanf(part, "%d:%s", &z, &half)
	if half == "north" {
		half = "south"
	} else {
		half = "north"
	}
	return fmt.Sprintf("%d:%s", z, half)
}

// lampCatalogue resolves each lamp's loc id and transform
// varbit start bit through cache; empty without cache.
func (s *state) lampCatalogue() []lampInfo {
	if s.defs == nil {
		return nil
	}
	lamps := make([]lampInfo, 0, 64)
	for i, tile := range lampTiles {
		name := fmt.Sprintf("dorgesh_lamp_%d", i)
		id := s.locID(name)
		if id < 0 {
			continue
		}
		bit := -1
		if loc := s.defs.GetObject(id); loc != nil && loc.TransformVarbit >= 0 {
			if vb := s.defs.GetVarbit(loc.TransformVarbit); vb != nil {
				bit = vb.StartBit
			}
		}
		lamps = append(lamps, lampInfo{name, id, bit, lampPartOf(tile.Y, tile.Z), tile})
	}
	return lamps
}

func (s *state) lampByID(objectID int) (lampInfo, bool) {
	for _, lamp := range s.lampCatalogue() {
		if lamp.id == objectID {
			return lamp, true
		}
	}
	return lampInfo{}, false
}

func (s *state) lampPickWorking(broken []string, justFixed string) string {
	var working []string
	for _, lamp := range s.lampCatalogue() {
		if lamp.name == justFixed {
			continue
		}
		used := false
		for _, name := range broken {
			if name == lamp.name {
				used = true
			}
		}
		if !used {
			working = append(working, lamp.name)
		}
	}
	if len(working) == 0 {
		return ""
	}
	return working[s.pickIndex(len(working))]
}

// lampBroken sanitizes the saved list and fills to ten.
func (s *state) lampBroken(p *game.Player) []string {
	known := map[string]bool{}
	for _, lamp := range s.lampCatalogue() {
		known[lamp.name] = true
	}
	var filled []string
	seen := map[string]bool{}
	for _, name := range attrStringList(p, lampBrokenAttr) {
		if known[name] && !seen[name] {
			seen[name] = true
			filled = append(filled, name)
		}
	}
	if len(filled) >= 10 {
		return filled[:10]
	}
	for len(filled) < 10 {
		next := s.lampPickWorking(filled, "")
		if next == "" {
			break
		}
		filled = append(filled, next)
	}
	p.SetAttribute(lampBrokenAttr, filled)
	return filled
}

func (s *state) lampVarbitValue(broken []string, part string) int {
	return lampVarbitValueFrom(s.lampCatalogue(), broken, part)
}

func lampVarbitValueFrom(lamps []lampInfo, broken []string, part string) int {
	brokenSet := map[string]bool{}
	for _, name := range broken {
		brokenSet[name] = true
	}
	used := map[int]bool{}
	value := 0
	for _, lamp := range lamps {
		if lamp.part == part {
			used[lamp.bit] = true
			if brokenSet[lamp.name] && lamp.bit >= 0 {
				value |= 1 << lamp.bit
			}
		}
	}
	for _, lamp := range lamps {
		if lamp.part == lampOpposite(part) && !used[lamp.bit] &&
			brokenSet[lamp.name] && lamp.bit >= 0 {
			value |= 1 << lamp.bit
		}
	}
	return value
}

func (s *state) lampSync(p *game.Player, part string) {
	value := 0
	if part != "" {
		value = s.lampVarbitValue(s.lampBroken(p), part)
	}
	sendVarbit(p, s.varbitID("dorgesh_light_bulb_all"), value)
}

func (s *state) lampCurrentPart(p *game.Player) string {
	at := p.Location()
	if at.X < 2688 || at.X > 2751 || at.Y < 5248 || at.Y > 5375 || at.Z > 2 {
		return ""
	}
	return lampPartOf(at.Y, at.Z)
}

type lampFixedEvent struct {
	Player   *game.Player
	ItemID   int
	Lamp     string
	Location game.Location
}

func (s *state) lampFix(p *game.Player, objectID int) bool {
	lamp, ok := s.lampByID(objectID)
	if !ok {
		return false
	}
	broken := s.lampBroken(p)
	isBroken := false
	for _, name := range broken {
		if name == lamp.name {
			isBroken = true
		}
	}
	if !isBroken {
		return false
	}
	inventory := p.Inventory()
	if !inventory.Contains(lightOrbID) {
		if inventory.Contains(emptyOrbID) {
			p.SendMessage(lampFilament)
		} else {
			p.SendMessage("Nothing interesting happens.")
		}
		return true
	}
	if p.Skills().CurrentLevel(game.SkillFiremaking) < 52 ||
		p.Skills().CurrentLevel(game.SkillCrafting) < 52 {
		p.SendMessage("You need a Firemaking and Crafting level of 52 to fix this lamp.")
		return true
	}
	inventory.DeleteNumber(lightOrbID, 1)
	fixed := attrInt(p, lampFixedAttr) + 1
	p.SetAttribute(lampFixedAttr, fixed)
	p.Skills().AddExperiences(game.SkillFiremaking, 500)
	p.Skills().AddExperiences(game.SkillCrafting, 500)
	var next []string
	for _, name := range broken {
		if name != lamp.name {
			next = append(next, name)
		}
	}
	next = append(next, s.lampPickWorking(next, lamp.name))
	p.SetAttribute(lampBrokenAttr, next)
	p.SendTypedMessage(spamChatType,
		fmt.Sprintf("You replace the orb. Total lights fixed: %s", groupThousands(fixed)), "")
	if fixed%50 == 0 {
		p.Skills().AddExperiences(game.SkillFiremaking, 2500)
		p.Skills().AddExperiences(game.SkillCrafting, 2500)
		p.SendMessage("<col=239929>You have fixed a batch of 50 lights and have gained some extra experience.</col>")
	}
	part := s.lampCurrentPart(p)
	if part == "" {
		part = lamp.part
	}
	s.lampSync(p, part)
	s.emitEvent("dorgesh-kaan-lamps:fixed", &lampFixedEvent{
		Player: p, ItemID: lightOrbID, Lamp: lamp.name, Location: lamp.tile,
	})
	return true
}

var DorgeshKaanLampsPlugin = plugins.Plugin{
	Name:        "DorgeshKaanLamps",
	Description: "Dorgesh-Kaan's broken lamps: ten per player, fixed with a light orb for Firemaking and Crafting XP (52 of each needed).",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(lampBrokenAttr, []string{})
		api.PersistAttribute(lampFixedAttr, 0)
		api.OnObjectInteractionNamed("Broken lamp", map[string]plugins.ObjectInteractionHandler{
			"Fix": func(event *plugins.ObjectInteractionEvent) bool {
				return shared.lampFix(event.Player, event.ObjectID)
			},
		})
		noted := false
		api.OnItemOnObjectNamed("Light orb", "Broken lamp",
			func(event *plugins.ItemOnObjectEvent) bool {
				return shared.lampFix(event.Player, event.ObjectID)
			}, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemOnObjectNamed("Empty light orb", "Broken lamp",
			func(event *plugins.ItemOnObjectEvent) bool {
				lamp, ok := shared.lampByID(event.ObjectID)
				if !ok {
					return false
				}
				for _, name := range shared.lampBroken(event.Player) {
					if name == lamp.name {
						event.Player.SendMessage(lampFilament)
						return true
					}
				}
				return false
			}, &plugins.ItemUseFilter{Noted: &noted})
		for z := 0; z <= 2; z++ {
			for _, half := range []string{"north", "south"} {
				south, north := 5248, 5311
				if half == "north" {
					south, north = 5312, 5375
				}
				part := fmt.Sprintf("%d:%s", z, half)
				area := game.NewArea("DorgeshKaanLamps"+part, []game.Boundary{
					game.NewBoundary(2688, 2751, south, north, z),
				})
				area.PostEnterHook = func(actor game.AreaActor) {
					if p := actor.AsPlayer(); p != nil {
						shared.lampSync(p, part)
					}
				}
				area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
					if p := actor.AsPlayer(); p != nil && !logout {
						shared.lampSync(p, "")
					}
				}
				api.RegisterArea(area)
			}
		}
	},
}
