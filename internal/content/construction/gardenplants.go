package construction

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — GardenPlants.Construction.js (69 lines): pure
// helpers for Slice B's house build flow — garden plants
// (saplings planted in the garden). There are no hooks to
// register: the file exports helpers only.
//
// Watering consumes Farming's "farming:use-water" answerer
// (Phase 57). That handler type-asserts its payload to the
// unexported farming.useWaterRequest struct, which this
// package cannot construct — so an emitted map payload is
// never answered and watering FAILS CLOSED here. The refusal
// is honest: it says the plant needs water rather than
// silently doing nothing.

// gardenPlantHabitats are the garden plant buildables that
// pay no Farming XP on completion
// (GardenPlants.Construction.js:12-16).
var gardenPlantHabitats = map[string]bool{
	"GRASSLAND_HABITAT": true, "FOREST_HABITAT": true, "DESERT_HABITAT": true,
}

// gardenSaplingIDs caches the poh_sapling_* item ids.
var gardenSaplingIDs struct {
	sync.Mutex
	loaded bool
	ids    map[int]bool
}

// IsGardenPlant reports whether a buildable is a garden
// plant (GardenPlants.Construction.js:18-24): any material
// item id in the poh_sapling_* set from the cache obj names.
func (s *shared) IsGardenPlant(b *Buildable) bool {
	if b == nil {
		return false
	}
	gardenSaplingIDs.Lock()
	defer gardenSaplingIDs.Unlock()
	if !gardenSaplingIDs.loaded {
		gardenSaplingIDs.loaded = true
		gardenSaplingIDs.ids = map[int]bool{}
		if defs := s.defs(); defs != nil {
			if names, err := defs.GetObjNames(); err == nil {
				for id, name := range names {
					if strings.HasPrefix(name, "poh_sapling_") {
						gardenSaplingIDs.ids[id] = true
					}
				}
			}
		}
	}
	for _, material := range b.Materials {
		if gardenSaplingIDs.ids[material.ItemID] {
			return true
		}
	}
	return false
}

// GardenPlantRefusal returns the refusal for planting a
// garden plant without water, or "" when it may proceed
// (GardenPlants.Construction.js:26-44). The water check
// emits farming:use-water; Farming cannot answer a map
// payload from this package, so it fails closed.
func (s *shared) GardenPlantRefusal(p *game.Player, b *Buildable) string {
	if b == nil {
		return ""
	}
	if b.Tool == "watering-can" || s.IsGardenPlant(b) {
		request := map[string]any{"player": p, "check": true, "used": false}
		s.emitEvent("farming:use-water", request)
		if used, _ := request["used"].(bool); used {
			return ""
		}
		return "You need a watering can with water in order to plant garden plants."
	}
	return ""
}

// GardenPlantAnimate plays the watering animation
// (GardenPlants.Construction.js:46-54).
func (s *shared) GardenPlantAnimate(p *game.Player) {
	if p == nil {
		return
	}
	p.PerformAnimation(s.seqID("farming_watering"), 0)
	game.SendSoundEffect(p, 2446, 0, 0, 0)
}

// GardenPlantComplete finishes planting a garden plant
// (GardenPlants.Construction.js:56-69): consume water and
// pay the buildable's Farming XP, except habitats.
func (s *shared) GardenPlantComplete(p *game.Player, b *Buildable) {
	if p == nil || b == nil {
		return
	}
	request := map[string]any{"player": p, "check": false, "used": false}
	s.emitEvent("farming:use-water", request)
	if !gardenPlantHabitats[b.Key] && b.FarmingExperience > 0 {
		p.Skills().AddExperiences(game.SkillFarming, b.FarmingExperience)
	}
}

// registerGardenPlants has no hooks: GardenPlants exports
// helpers only (GardenPlants.Construction.js). The method
// exists per the registration contract.
func (s *shared) registerGardenPlants(api *plugins.Api) {
	_ = api
}
