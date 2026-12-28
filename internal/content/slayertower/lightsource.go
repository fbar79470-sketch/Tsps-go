package slayertower

import "osrs-go-server/internal/game"

// Light-source id sets transcribed from Darkness.plugin.js
// hasLightSource (OSRS Wiki Light sources table, lit variants
// only). Carried sources light a dark area from the inventory
// (or equipped); worn lamps only work while equipped. The
// Firemaking cape (and the max capes that keep its perk) works
// from either, asked of the Skillcapes plugin. The Darkness
// plugin itself is not ported yet (queued Lanterns batch);
// only this check rides with SlayerTower, its consumer.
var carriedLightSourceIDs = map[int]bool{
	594:  true, // Lit torch
	33:   true, // Lit candle
	32:   true, // Lit black candle
	4531: true, // Candle lantern (lit white)
	4534: true, // Candle lantern (lit black)
	4524: true, // Oil lamp (lit)
	4539: true, // Oil lantern (lit)
	4550: true, // Bullseye lantern (lit)
	4702: true, // Sapphire lantern (lit)
	9065: true, // Emerald lantern (lit)
}

var equippedLightSourceIDs = map[int]bool{
	5013:  true, // Mining helmet (lit)
	13137: true, // Kandarin headgear 1
	13138: true, // Kandarin headgear 2
	13139: true, // Kandarin headgear 3
	13140: true, // Kandarin headgear 4
	20720: true, // Bruma torch
	20721: true, // Bruma torch
	// Charged abyssal lanterns (every log colour/type;
	// unlit 26822 has no light).
	26824: true, 26825: true, // normal logs
	26826: true, 26827: true, // blue logs
	26828: true, 26829: true, // red logs
	26830: true, 26831: true, // white logs
	26832: true, 26833: true, // purple logs
	26834: true, 26835: true, // green logs
	26836: true, 26837: true, // oak logs
	26838: true, 26839: true, // willow logs
	26840: true, 26841: true, // maple logs
	26842: true, 26843: true, // yew logs
	26844: true, 26845: true, // blisterwood logs
	26846: true, 26847: true, // magic logs
	26848: true, 26849: true, // redwood logs
}

func containerHasLightSource(items []game.Item, ids map[int]bool) bool {
	for _, item := range items {
		if item.ID() != 0 && ids[item.ID()] {
			return true
		}
	}
	return false
}

func (s *shared) carriesFiremakingCape(player *game.Player) bool {
	if s.emit == nil {
		return false
	}
	req := &game.SkillcapePerkRequest{
		Player:    player,
		Skill:     "FIREMAKING",
		Inventory: true,
	}
	s.emit(game.SkillcapeHasPerkEventName, req)
	return req.Result
}

func (s *shared) hasLightSource(player *game.Player) bool {
	if player == nil {
		return false
	}
	if player.Inventory() != nil &&
		containerHasLightSource(player.Inventory().Items(), carriedLightSourceIDs) {
		return true
	}
	if s.carriesFiremakingCape(player) {
		return true
	}
	if player.Equipment() == nil {
		return false
	}
	items := player.Equipment().Items()
	return containerHasLightSource(items, carriedLightSourceIDs) ||
		containerHasLightSource(items, equippedLightSourceIDs)
}
