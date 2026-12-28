package areas

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Burthorpe.plugin.js: soldiers training in the square, as
// captured. Sergeant 4084 drills ten soldiers 4086 every 5
// ticks (weighted punch 95 / kick 60 / block 94 / defend 32;
// soldiers copy 40 client cycles later). Sparring soldiers
// 4087 punch/kick east every 4-6 ticks on their own count;
// eating soldiers 4089-4091 face the table (2893,3532) and
// play sitting-eating every 4-7. Busy (combat target) NPCs
// are skipped.
const (
	burthorpePunch         = 422
	burthorpeKick          = 423
	burthorpeBlock         = 424
	burthorpeDefend        = 425
	burthorpeSittingEating = 1145
	burthorpeDrillTicks    = 5
	burthorpeDrillDelay    = 40
	burthorpeRadius        = 8

	burthorpeSergeant = 4084
	burthorpeDrilled  = 4086
	burthorpeSparring = 4087
)

var (
	burthorpeDrillMoves = [][2]int{
		{burthorpePunch, 95}, {burthorpeKick, 60},
		{burthorpeBlock, 94}, {burthorpeDefend, 32},
	}
	burthorpeEating = map[int]bool{4089: true, 4090: true, 4091: true}
	burthorpeCenter = game.Location{X: 2895, Y: 3536, Z: 0}
	burthorpeTable  = game.Location{X: 2893, Y: 3532, Z: 0}
)

type burthorpeState struct {
	tick     int64
	nextMove map[*game.NPC]int64
}

func pickDrillMove(random float64) int {
	total := 0
	for _, move := range burthorpeDrillMoves {
		total += move[1]
	}
	roll := random * float64(total)
	for _, move := range burthorpeDrillMoves {
		roll -= float64(move[1])
		if roll < 0 {
			return move[0]
		}
	}
	return burthorpeDrillMoves[0][0]
}

func (s *state) randomBetween(min, max int) int {
	return min + int(s.rand()*float64(max-min+1))
}

func npcBusy(npc *game.NPC) bool {
	combat := npc.GetCombat()
	return combat != nil && combat.Target() != nil
}

func faceBy(npc *game.NPC, dx, dy int) {
	at := npc.Location()
	target := game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z}
	npc.SetPositionToFace(&target)
}

func (s *state) burthorpeOnOwnCount(npc *game.NPC, minTicks, maxTicks int, move func()) {
	if s.burthorpe.nextMove == nil {
		s.burthorpe.nextMove = map[*game.NPC]int64{}
	}
	due, ok := s.burthorpe.nextMove[npc]
	if !ok {
		s.burthorpe.nextMove[npc] = s.burthorpe.tick + int64(s.randomBetween(1, maxTicks))
		return
	}
	if s.burthorpe.tick < due {
		return
	}
	s.burthorpe.nextMove[npc] = s.burthorpe.tick + int64(s.randomBetween(minTicks, maxTicks))
	move()
}

func (s *state) burthorpeDrill(npcs []*game.NPC) {
	var sergeant *game.NPC
	for _, npc := range npcs {
		if npc.ID == burthorpeSergeant {
			sergeant = npc
			break
		}
	}
	if sergeant == nil || npcBusy(sergeant) {
		return
	}
	move := pickDrillMove(s.rand())
	faceBy(sergeant, 0, -1)
	sergeant.PerformAnimation(move, 0)
	for _, npc := range npcs {
		if npc.ID != burthorpeDrilled || npcBusy(npc) {
			continue
		}
		faceBy(npc, 0, 1)
		npc.PerformAnimation(move, burthorpeDrillDelay)
	}
}

func (s *state) burthorpeTrain() {
	s.burthorpe.tick++
	npcs := s.npcsNear(burthorpeCenter, burthorpeRadius)
	if s.burthorpe.tick%burthorpeDrillTicks == 0 {
		s.burthorpeDrill(npcs)
	}
	for _, npc := range npcs {
		if npcBusy(npc) {
			continue
		}
		npc := npc
		switch {
		case npc.ID == burthorpeSparring:
			s.burthorpeOnOwnCount(npc, 4, 6, func() {
				faceBy(npc, 1, 0)
				if s.rand() < 0.5 {
					npc.PerformAnimation(burthorpePunch, 0)
				} else {
					npc.PerformAnimation(burthorpeKick, 0)
				}
			})
		case burthorpeEating[npc.ID]:
			s.burthorpeOnOwnCount(npc, 4, 7, func() {
				table := burthorpeTable
				table.Z = npc.Location().Z
				npc.SetPositionToFace(&table)
				npc.PerformAnimation(burthorpeSittingEating, 0)
			})
		}
	}
}

// BurthorpePlugin is the registered plugin value.
var BurthorpePlugin = plugins.Plugin{
	Name:        "Burthorpe",
	Description: "Animates the soldiers drilling, sparring and eating in Burthorpe's square, as captured.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			if shared.burthOn {
				return
			}
			shared.burthOn = true
			shared.everyTick(shared.burthorpeTrain)
		})
	},
}
