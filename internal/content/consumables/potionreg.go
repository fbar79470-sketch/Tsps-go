package consumables

// Every Potions.plugin.js registration, transcribed: the
// ales and spirits, sailing and Varlamore drinks, the
// house's teas and ales, mature brews, the combat and
// skill potions, the vampyrium supplies, prayer and
// restore potions, brews, antipoisons, antifires, the
// direct barbarian mixes, the moonlight potion, the
// divines (with the shock), Overload (+), the ancient
// and forgotten brews, the menaphite remedy, Relicym's
// balm, the 16 registerMix mixes, and the 24 Chambers of
// Xeric gourds. Registration order matches the TS file
// (Potions.plugin.js:824-1793 at commit bfd81e3); dose
// chains resolve by ItemIdentifiers key (potionids.go).
// Effects that need the shared state (the clock, pending
// divine shocks, custom-event emits) close over it.

import (
	"math"

	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
)

// skillBoost is one boost/lower line of a drink effect.
type skillBoost struct {
	skill   int
	flat    int
	percent float64
}

// emptyKey builds an explicit empty-vessel id from a key.
func emptyKey(key string) *int {
	id := itemID(key)
	return &id
}

// noEmpty builds the "nothing is left" empty vessel
// (emptyItemId: null).
func noEmpty() *int {
	id := noEmptyItem
	return &id
}

// notShareable is shareable: false.
func notShareable() *bool {
	shareable := false
	return &shareable
}

// spamLines builds a drink's custom spam lines.
func spamLines(lines ...string) func(itemID int) []DrinkLine {
	return func(itemID int) []DrinkLine {
		out := make([]DrinkLine, len(lines))
		for i, line := range lines {
			out[i] = DrinkLine{Text: line}
		}
		return out
	}
}

// reinvigoratedLines is reinvigoratedLines: "You drink the
// <name>. You feel slightly reinvigorated..." / "...and
// slightly dizzy too." (spam).
func reinvigoratedLines(drinkName string) func(itemID int) []DrinkLine {
	return spamLines("You drink the "+drinkName+". You feel slightly reinvigorated...", "...and slightly dizzy too.")
}

// greenmansLines is the Greenman's ale lines.
func greenmansLines() func(itemID int) []DrinkLine {
	return spamLines("You drink the Greenman's Ale.", "It has a strange taste.")
}

// boost is a one-skill boost effect.
func boost(skill, flat int, percent float64) potionEffect {
	return func(player *game.Player) {
		boostSkill(player, skill, flat, percent)
	}
}

// boosts is a multi-skill boost effect.
func boosts(list ...skillBoost) potionEffect {
	return func(player *game.Player) {
		for _, entry := range list {
			boostSkill(player, entry.skill, entry.flat, entry.percent)
		}
	}
}

// lowerCurrent is a one-skill drain effect.
func lowerCurrent(skill, flat int, percent float64) potionEffect {
	return func(player *game.Player) {
		lowerSkillByCurrent(player, skill, flat, percent, 0)
	}
}

// healEffect is a flat heal effect.
func healEffect(amount int) potionEffect {
	return func(player *game.Player) {
		heal(player, amount, 0)
	}
}

// energyEffect is a run-energy restore effect.
func energyEffect(amount float64) potionEffect {
	return func(player *game.Player) {
		restoreRunEnergy(player, amount)
	}
}

// sequence runs effects in order.
func sequence(effects ...potionEffect) potionEffect {
	return func(player *game.Player) {
		for _, effect := range effects {
			effect(player)
		}
	}
}

// applyMix wraps a mix effect (applyMix): the base effect,
// then the heal (6 by default).
func applyMix(base potionEffect, healAmount ...int) potionEffect {
	amount := 6
	if len(healAmount) > 0 {
		amount = healAmount[0]
	}
	return func(player *game.Player) {
		base(player)
		heal(player, amount, 0)
	}
}

// drinkAsgarnianAle: Strength +2, Attack -(2 + 5%).
func drinkAsgarnianAle(player *game.Player) {
	boostSkill(player, game.SkillStrength, 2, 0)
	lowerSkillByCurrent(player, game.SkillAttack, 2, 0.05, 0)
}

// drinkGreenmansAle: Herblore +1, Attack, Strength and
// Defence -(2 + 4%).
func drinkGreenmansAle(player *game.Player) {
	boostSkill(player, game.SkillHerblore, 1, 0)
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		lowerSkillByCurrent(player, skill, 2, 0.04, 0)
	}
}

// drinkDragonBitter: Strength +2, Attack -(2 + 5%).
func drinkDragonBitter(player *game.Player) {
	boostSkill(player, game.SkillStrength, 2, 0)
	lowerSkillByCurrent(player, game.SkillAttack, 2, 0.05, 0)
}

// drinkChefsDelight: Cooking +(1 + 5%), Attack and
// Strength -(2 + 5%).
func drinkChefsDelight(player *game.Player) {
	boostSkill(player, game.SkillCooking, 1, 0.05)
	lowerSkillByCurrent(player, game.SkillAttack, 2, 0.05, 0)
	lowerSkillByCurrent(player, game.SkillStrength, 2, 0.05, 0)
}

// drinkSpirit: heal 5, Strength +(1 + 5%), Attack
// -(3 + 2%).
func drinkSpirit(player *game.Player) {
	heal(player, 5, 0)
	boostSkill(player, game.SkillStrength, 1, 0.05)
	lowerSkillByCurrent(player, game.SkillAttack, 3, 0.02, 0)
}

// sailingCocktail boosts one skill by 1 and drains
// Attack, Strength, Defence and Sailing 2 + 2%.
func sailingCocktail(boosted int) potionEffect {
	return func(player *game.Player) {
		boostSkill(player, boosted, 1, 0)
		for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillSailing} {
			lowerSkillByCurrent(player, skill, 2, 0.02, 0)
		}
	}
}

// flatDrink boosts and drains flat amounts.
func flatDrink(boostList, drainList []skillBoost) potionEffect {
	return func(player *game.Player) {
		for _, entry := range boostList {
			boostSkill(player, entry.skill, entry.flat, 0)
		}
		for _, entry := range drainList {
			lowerSkillByCurrent(player, entry.skill, entry.flat, 0, 0)
		}
	}
}

// varlamoreWine: heals 16, boosts one skill by 1
// (Tonameyo white restores 1 Prayer instead) and drains
// Attack by 5 and one skill by 1.
func varlamoreWine(boosted, drained int) potionEffect {
	return func(player *game.Player) {
		heal(player, 16, 0)
		if boosted == game.SkillPrayer {
			restorePrayer(player, 1, 0)
		} else {
			boostSkill(player, boosted, 1, 0)
		}
		lowerSkillByCurrent(player, game.SkillAttack, 5, 0, 0)
		lowerSkillByCurrent(player, drained, 1, 0, 0)
	}
}

// applyMoonlightPotion: the moonlight potion's strength
// comes from the drinker's Herblore level (current).
// Prayer: the greater of 7 + 25% of the Prayer level and
// 7 + 30% of the Herblore level, nothing below 38
// Herblore. Attack, Strength and Defence: 3 + 10% from 33
// Herblore, 5 + 15% from 45 (Attack), 55 (Strength) and
// 66 (Defence); from 70 Defence is 7 + 20% and held like
// a divine potion's for five minutes, without the shock.
func (s *state) applyMoonlightPotion(player *game.Player) {
	skills := player.Skills()
	herblore := skills.CurrentLevel(game.SkillHerblore)
	if herblore >= 38 {
		prayer := skills.MaxLevel(game.SkillPrayer)
		restorePrayer(player, max(int(math.Floor(float64(prayer)*0.25)), int(math.Floor(float64(herblore)*0.3)))+7, 0)
	}
	if herblore < 33 {
		return
	}
	tier := func(from int) (int, float64) {
		if herblore >= from {
			return 5, 0.15
		}
		return 3, 0.1
	}
	flat, percent := tier(45)
	boostSkill(player, game.SkillAttack, flat, percent)
	flat, percent = tier(55)
	boostSkill(player, game.SkillStrength, flat, percent)
	if herblore >= 70 {
		s.applyDivine(player, boost(game.SkillDefence, 7, 0.2), []int{game.SkillDefence})
	} else {
		flat, percent = tier(66)
		boostSkill(player, game.SkillDefence, flat, percent)
	}
}

// applyXericsAid: Defence and Hitpoints up (past the
// maximum), the other combat stats down.
func applyXericsAid(player *game.Player, up, down float64) {
	boostSkill(player, game.SkillDefence, 5, up)
	amount := int(math.Floor(float64(player.Skills().MaxLevel(game.SkillHitpoints)) * up))
	heal(player, amount, amount)
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillMagic, game.SkillRanged} {
		lowerSkillByCurrent(player, skill, 2, down, 0)
	}
}

// registerAllPotions registers every potion definition
// into tables, in TS order.
func (s *state) registerAllPotions(tables *Tables) {
	reg := func(def potionRegistration) *potionDef {
		return tables.registerPotion(def)
	}

	// Beer: heal 1, Strength +(1 + 2%), Attack -(1 + 6%).
	reg(potionRegistration{
		name: "Beer", chains: [][]int{chainOf("BEER")}, emptyItemID: emptyKey("BEER_GLASS"),
		drink:                  &drinkSpec{messages: reinvigoratedLines("beer")},
		requiresFoodPermission: true, shareable: notShareable(),
		effect: sequence(healEffect(1), boost(game.SkillStrength, 1, 0.02), lowerCurrent(game.SkillAttack, 1, 0.06)),
	})
	// Cider: heal 1, Farming +1, Attack and Strength
	// -(2 + 2%).
	reg(potionRegistration{
		name: "Cider", chains: [][]int{chainOf("CIDER")}, emptyItemID: emptyKey("BEER_GLASS"),
		drink:                  &drinkSpec{messages: reinvigoratedLines("cider")},
		requiresFoodPermission: true, shareable: notShareable(),
		effect: sequence(healEffect(1), boost(game.SkillFarming, 1, 0),
			lowerCurrent(game.SkillAttack, 2, 0.02), lowerCurrent(game.SkillStrength, 2, 0.02)),
	})

	// Brewed ales: a heal, the ale's effect, a beer glass.
	brewedAles := []struct {
		name   string
		key    string
		heals  int
		effect potionEffect
		lines  func(itemID int) []DrinkLine
	}{
		{"Asgarnian ale", "ASGARNIAN_ALE", 1, drinkAsgarnianAle, reinvigoratedLines("ale")},
		{"Greenman's ale", "GREENMANS_ALE", 1, drinkGreenmansAle, greenmansLines()},
		{"Dragon bitter", "DRAGON_BITTER", 1, drinkDragonBitter, reinvigoratedLines("Dragon Bitter")},
		{"Chef's delight", "CHEFS_DELIGHT", 1, drinkChefsDelight, reinvigoratedLines("ale")},
		// Grog: heals 3, Strength +(1 + 4%), Attack -(3 + 5%).
		{"Grog", "GROG", 3, sequence(boost(game.SkillStrength, 1, 0.04), lowerCurrent(game.SkillAttack, 3, 0.05)), reinvigoratedLines("grog")},
	}
	for _, ale := range brewedAles {
		reg(potionRegistration{
			name: ale.name, chains: [][]int{chainOf(ale.key)}, emptyItemID: emptyKey("BEER_GLASS"),
			drink:                  &drinkSpec{messages: ale.lines},
			requiresFoodPermission: true, shareable: notShareable(),
			effect: sequence(healEffect(ale.heals), ale.effect),
		})
	}

	// Keg of beer: heals 15, Strength +(2 + 10%), Attack
	// -(5 + 50%); the keg gone, a camera sway.
	reg(potionRegistration{
		name: "Keg of beer", chains: [][]int{chainOf("KEG_OF_BEER_2")}, emptyItemID: noEmpty(),
		drink:                  &drinkSpec{animation: 1330, messages: spamLines("You chug the keg. You feel reinvigorated...<br>... but extremely drunk too.")},
		requiresFoodPermission: true, shareable: notShareable(),
		effect: s.drinkKegOfBeer,
	})

	// Karamjan rum and the spirits: heal 5, Strength
	// +(1 + 5%), Attack -(3 + 2%); nothing left.
	reg(potionRegistration{
		name: "Karamjan rum", chains: [][]int{chainOf("KARAMJAN_RUM"), chainOf("RUM_5")}, emptyItemID: noEmpty(),
		drink:                  &drinkSpec{messages: reinvigoratedLines("rum")},
		requiresFoodPermission: true, shareable: notShareable(),
		effect: drinkSpirit,
	})
	for _, spirit := range []struct{ name, key, drinkName string }{
		{"Vodka", "VODKA", "vodka"}, {"Whisky", "WHISKY", "whisky"},
		{"Gin", "GIN", "gin"}, {"Brandy", "BRANDY", "brandy"},
	} {
		reg(potionRegistration{
			name: spirit.name, chains: [][]int{chainOf(spirit.key)}, emptyItemID: noEmpty(),
			drink:                  &drinkSpec{messages: reinvigoratedLines(spirit.drinkName)},
			requiresFoodPermission: true, shareable: notShareable(),
			effect: drinkSpirit,
		})
	}

	// Sailing drinks: they heal nothing; two spam lines,
	// the glass left.
	sailingDrinks := []struct {
		name   string
		key    string
		empty  string
		lines  []string
		effect potionEffect
	}{
		{"Barnacle blaster", "BARNACLE_BLASTER", "COCKTAIL_GLASS",
			[]string{"You drink the Barnacle blaster.", "It has a bit of a crunch to it."}, sailingCocktail(game.SkillFishing)},
		{"Kraken colada", "KRAKEN_COLADA", "COCKTAIL_GLASS",
			[]string{"You drink the Kraken colada.", "You find yourself feeling rather woozy."}, sailingCocktail(game.SkillSlayer)},
		{"Sailor's mirage", "SAILORS_MIRAGE", "COCKTAIL_GLASS",
			[]string{"You drink the Sailor's mirage.", "You feel something sharp in your mouth."}, sailingCocktail(game.SkillHunter)},
		{"Whirlpool surprise", "WHIRLPOOL_SURPRISE", "BEER_GLASS",
			[]string{"You drink the rum cocktail. It tastes great!", "You feel inspired to both cook and sail!"},
			flatDrink([]skillBoost{{game.SkillCooking, 2, 0}, {game.SkillSailing, 3, 0}}, []skillBoost{{game.SkillAgility, 2, 0}})},
		{"Horizon's lure", "HORIZONS_LURE", "BEER_GLASS",
			[]string{"You drink the rich golden ale. It tastes like a fond memory.", "You feel optimistic about the future."},
			flatDrink([]skillBoost{{game.SkillSailing, 4, 0}}, []skillBoost{{game.SkillThieving, 2, 0}})},
		{"Trawler's trust", "TRAWLERS_TRUST", "BEER_GLASS",
			[]string{"You drink the refreshing beer. It tastes foamy and salty.", "You feel at one with the sea!"},
			flatDrink([]skillBoost{{game.SkillSailing, 2, 0}, {game.SkillFishing, 2, 0}}, []skillBoost{{game.SkillAttack, 2, 0}})},
		{"Perildance bitter", "PERILDANCE_BITTER", "BEER_GLASS",
			[]string{"You drink the deep red bitter. It tastes paradoxically sweet!", "You feel your muscles bulge and your sight become sharp!"},
			flatDrink([]skillBoost{{game.SkillSailing, 1, 0}, {game.SkillStrength, 2, 0}, {game.SkillRanged, 2, 0}}, []skillBoost{{game.SkillMagic, 2, 0}})},
		{"Kraken ink stout", "KRAKEN_INK_STOUT", "BEER_GLASS",
			[]string{"You drink the rich stout. It thickly coats the back of your throat.", "Somehow you feel more adept at magic."},
			flatDrink([]skillBoost{{game.SkillSailing, 1, 0}, {game.SkillMagic, 2, 0}}, []skillBoost{{game.SkillAttack, 2, 0}})},
	}
	for _, drink := range sailingDrinks {
		reg(potionRegistration{
			name: drink.name, chains: [][]int{chainOf(drink.key)}, emptyItemID: emptyKey(drink.empty),
			drink:                  &drinkSpec{messages: spamLines(drink.lines...)},
			requiresFoodPermission: true, shareable: notShareable(),
			effect: drink.effect,
		})
	}

	// Varlamore wines, ales and liquor: nothing left.
	varlamore := []struct {
		name   string
		key    string
		lines  []string
		effect potionEffect
	}{
		{"Blackbird red", "BLACKBIRD_RED", []string{"You drink the Blackbird red.", "Rich flavours flutter across your tongue."},
			varlamoreWine(game.SkillHunter, game.SkillSlayer)},
		{"Chilhuac red", "CHILHUAC_RED", []string{"You drink the Chilhuac red.", "You feel a warmth spreading through you."},
			varlamoreWine(game.SkillFiremaking, game.SkillCooking)},
		{"Eclipse red", "ECLIPSE_RED", []string{"You drink the Eclipse red.", "It tastes great, but maybe not 1,000 coins great."},
			varlamoreWine(game.SkillWoodcutting, game.SkillFletching)},
		{"Ixcoztic white", "IXCOZTIC_WHITE", []string{"You drink the Ixcoztic white.", "The citrusy profile perfectly energises your palate."},
			varlamoreWine(game.SkillFarming, game.SkillHerblore)},
		{"Metztonalli white", "METZTONALLI_WHITE", []string{"You drink the Metztonalli white.", "You find yourself feeling refreshed."},
			varlamoreWine(game.SkillRunecrafting, game.SkillFiremaking)},
		{"Tonameyo white", "TONAMEYO_WHITE", []string{"You drink the Tonameyo white.", "You feel a divine warmth surround you."},
			varlamoreWine(game.SkillPrayer, game.SkillThieving)},
		{"Chichilihui rosé", "CHICHILIHUI_ROS", []string{"You drink the Chichilihui rosé.", "A graceful calmness settles over you."},
			varlamoreWine(game.SkillHerblore, game.SkillFarming)},
		{"Imperial rosé", "IMPERIAL_ROS", []string{"You drink the Imperial rosé.", "You find yourself captivated by the complex flavours."},
			varlamoreWine(game.SkillSlayer, game.SkillAgility)},
		// Sunbeam ale: heals 1, Agility and Strength +1,
		// Attack -(1 + 5%).
		{"Sunbeam ale", "SUNBEAM_ALE", []string{"You drink the Sunbeam ale.", "It tastes wonderful and leaves you feeling energised."},
			sequence(healEffect(1), boost(game.SkillAgility, 1, 0), boost(game.SkillStrength, 1, 0), lowerCurrent(game.SkillAttack, 1, 0.05))},
		// Steamforge brew: heals 1, Mining and Magic +1,
		// Attack and Defence -(2 + 5%).
		{"Steamforge brew", "STEAMFORGE_BREW", []string{"You drink the Steamforge brew.", "It has an odd metallic taste to it."},
			sequence(healEffect(1), boost(game.SkillMining, 1, 0), boost(game.SkillMagic, 1, 0),
				lowerCurrent(game.SkillAttack, 2, 0.05), lowerCurrent(game.SkillDefence, 2, 0.05))},
		// Moon-lite: heals 5, Strength +(1 + 5%), Attack
		// -(1 + 5%).
		{"Moon-lite", "MOON_LITE", []string{"You drink the Moonlite.", "It's very strong and leaves you feeling a bit dizzy."},
			sequence(healEffect(5), boost(game.SkillStrength, 1, 0.05), lowerCurrent(game.SkillAttack, 1, 0.05))},
		// Sun-shine: heals 5, Strength +(1 + 5%), Attack -4.
		{"Sun-shine", "SUN_SHINE", []string{"You drink the Sunshine.", "It's got quite the kick to it!"},
			sequence(healEffect(5), boost(game.SkillStrength, 1, 0.05), lowerCurrent(game.SkillAttack, 4, 0))},
	}
	for _, drink := range varlamore {
		reg(potionRegistration{
			name: drink.name, chains: [][]int{chainOf(drink.key)}, emptyItemID: noEmpty(),
			drink:                  &drinkSpec{messages: spamLines(drink.lines...)},
			requiresFoodPermission: true, shareable: notShareable(),
			effect: drink.effect,
		})
	}

	// POH refreshments: the cup's own drinking animation
	// and messages; the first line a game message, the
	// second spam. The milky cup is the next id.
	for _, tea := range []struct {
		key       string
		cup       string
		boost     int
		animation int
	}{
		{"CUP_OF_TEA_9", "EMPTY_CUP_3", 1, 3702},
		{"CUP_OF_TEA_11", "PORCELAIN_CUP_2", 2, 3703},
		{"CUP_OF_TEA_13", "PORCELAIN_CUP_3", 3, 3704},
	} {
		id := itemID(tea.key)
		if id <= 0 {
			continue
		}
		reg(potionRegistration{
			name: "Cup of tea", chains: [][]int{{id}, {id + 1}}, emptyItemID: emptyKey(tea.cup),
			drink: &drinkSpec{animation: tea.animation, messages: func(itemID int) []DrinkLine {
				first := "You drink the cup of milky tea."
				if itemID == id {
					first = "You drink the cup of tea."
				}
				return []DrinkLine{{Text: first, Game: true}, {Text: "You feel refreshed and ready for more building."}}
			}},
			requiresFoodPermission: true,
			effect:                 boost(game.SkillConstruction, tea.boost, 0),
		})
	}

	// The house's own ales (and the stock mind bomb and
	// stout): heal 1, then the ale's effect.
	houseAles := []struct {
		key    string
		effect potionEffect
		empty  string
		lines  func(itemID int) []DrinkLine
	}{
		{"BEER_3", sequence(boost(game.SkillStrength, 1, 0.02), lowerCurrent(game.SkillAttack, 1, 0.06)), "BEER_GLASS_4", reinvigoratedLines("beer")},
		// The house cider: two spaces after the first
		// sentence.
		{"CIDER_3", sequence(boost(game.SkillFarming, 1, 0), lowerCurrent(game.SkillAttack, 2, 0), lowerCurrent(game.SkillStrength, 2, 0)), "BEER_GLASS_4",
			spamLines("You drink the cider.  You feel slightly reinvigorated...", "...and slightly dizzy too.")},
		{"ASGARNIAN_ALE_3", drinkAsgarnianAle, "BEER_GLASS_4", reinvigoratedLines("ale")},
		{"GREENMANS_ALE_3", drinkGreenmansAle, "BEER_GLASS_4", greenmansLines()},
		{"DRAGON_BITTER_3", drinkDragonBitter, "BEER_GLASS_4", reinvigoratedLines("Dragon Bitter")},
		{"CHEFS_DELIGHT_3", drinkChefsDelight, "BEER_GLASS_4", reinvigoratedLines("ale")},
		// Wizard's mind bomb: Magic +(2 + 2%), Attack,
		// Strength and Defence -(1 + 5%).
		{"WIZARDS_MIND_BOMB", func(player *game.Player) {
			boostSkill(player, game.SkillMagic, 2, 0.02)
			for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
				lowerSkillByCurrent(player, skill, 1, 0.05, 0)
			}
		}, "BEER_GLASS", spamLines("You drink the Wizard's Mind Bomb.", "You feel very strange.")},
		// Dwarven stout: Mining and Smithing +1, Attack,
		// Strength and Defence -(2 + 4%).
		{"DWARVEN_STOUT", func(player *game.Player) {
			boostSkill(player, game.SkillMining, 1, 0)
			boostSkill(player, game.SkillSmithing, 1, 0)
			for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
				lowerSkillByCurrent(player, skill, 2, 0.04, 0)
			}
		}, "BEER_GLASS", spamLines("You drink the Dwarven Stout. It tastes foul.", "It tastes pretty strong too.")},
		// Axeman's folly: Woodcutting +1, Attack and
		// Strength -3.
		{"AXEMANS_FOLLY", sequence(boost(game.SkillWoodcutting, 1, 0),
			lowerCurrent(game.SkillAttack, 3, 0), lowerCurrent(game.SkillStrength, 3, 0)), "BEER_GLASS", nil},
		// Bandit's brew: Thieving and Attack +1, Strength
		// and Defence -(3 + 6%).
		{"BANDITS_BREW", sequence(boost(game.SkillThieving, 1, 0), boost(game.SkillAttack, 1, 0),
			lowerCurrent(game.SkillStrength, 3, 0.06), lowerCurrent(game.SkillDefence, 3, 0.06)), "BEER_GLASS", nil},
	}
	for _, ale := range houseAles {
		def := potionRegistration{
			name: "House ale", chains: [][]int{chainOf(ale.key)}, emptyItemID: emptyKey(ale.empty),
			requiresFoodPermission: true,
			effect:                 sequence(healEffect(1), ale.effect),
		}
		if ale.lines != nil {
			def.drink = &drinkSpec{messages: ale.lines}
		}
		reg(def)
	}

	// Moonlight mead heals 4 (mature 6).
	reg(potionRegistration{
		name: "Moonlight mead", chains: [][]int{chainOf("MOONLIGHT_MEAD")}, emptyItemID: emptyKey("BEER_GLASS"),
		requiresFoodPermission: true, effect: healEffect(4),
	})
	reg(potionRegistration{
		name: "Moonlight mead(m)", chains: [][]int{chainOf("MOONLIGHT_MEAD_M_")}, emptyItemID: emptyKey("BEER_GLASS"),
		requiresFoodPermission: true, effect: healEffect(6),
	})
	// Slayer's respite: Slayer +2 (mature +4), Attack and
	// Strength -(2 + 2%) (mature 3 + 2%), heal 1 (mature 2).
	reg(potionRegistration{
		name: "Slayer's respite", chains: [][]int{chainOf("SLAYERS_RESPITE")}, emptyItemID: emptyKey("BEER_GLASS"),
		requiresFoodPermission: true,
		effect: sequence(healEffect(1), boost(game.SkillSlayer, 2, 0),
			lowerCurrent(game.SkillAttack, 2, 0.02), lowerCurrent(game.SkillStrength, 2, 0.02)),
	})
	reg(potionRegistration{
		name: "Slayer's respite(m)", chains: [][]int{chainOf("SLAYERS_RESPITE_M_")}, emptyItemID: emptyKey("BEER_GLASS"),
		requiresFoodPermission: true,
		effect: sequence(healEffect(2), boost(game.SkillSlayer, 4, 0),
			lowerCurrent(game.SkillAttack, 3, 0.02), lowerCurrent(game.SkillStrength, 3, 0.02)),
	})

	// Mature brews: heal 2, one more of the boost and
	// drain than the young brew (Dragon bitter(m) keeps
	// the young drain); each keeps its young brew's lines.
	drainMelee := func(flat int, percent float64) potionEffect {
		return func(player *game.Player) {
			for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
				lowerSkillByCurrent(player, skill, flat, percent, 0)
			}
		}
	}
	drainAttackStrength := func(flat int, percent float64) potionEffect {
		return func(player *game.Player) {
			for _, skill := range []int{game.SkillAttack, game.SkillStrength} {
				lowerSkillByCurrent(player, skill, flat, percent, 0)
			}
		}
	}
	matureBrews := []struct {
		name   string
		key    string
		effect potionEffect
		lines  func(itemID int) []DrinkLine
	}{
		{"Asgarnian ale(m)", "ASGARNIAN_ALE_M_", sequence(boost(game.SkillStrength, 3, 0), lowerCurrent(game.SkillAttack, 3, 0.05)), reinvigoratedLines("ale")},
		{"Greenman's ale(m)", "GREENMANS_ALE_M_", sequence(boost(game.SkillHerblore, 2, 0), drainMelee(3, 0.04)), greenmansLines()},
		{"Dragon bitter(m)", "DRAGON_BITTER_M_", sequence(boost(game.SkillStrength, 3, 0), lowerCurrent(game.SkillAttack, 2, 0.05)), reinvigoratedLines("Dragon Bitter")},
		{"Dwarven stout(m)", "DWARVEN_STOUT_M_", sequence(boost(game.SkillMining, 2, 0), boost(game.SkillSmithing, 2, 0), drainMelee(3, 0.04)),
			spamLines("You drink the Dwarven Stout. It tastes foul.", "It tastes pretty strong too.")},
		{"Axeman's folly(m)", "AXEMANS_FOLLY_M_", sequence(boost(game.SkillWoodcutting, 2, 0), drainAttackStrength(3, 0.02)), nil},
		{"Chef's delight(m)", "CHEFS_DELIGHT_M_", sequence(boost(game.SkillCooking, 2, 0.05), drainAttackStrength(3, 0.05)), reinvigoratedLines("ale")},
		{"Mature wmb", "MATURE_WMB", sequence(boost(game.SkillMagic, 3, 0.02), drainMelee(2, 0.05)),
			spamLines("You drink the Wizard's Mind Bomb.", "You feel very strange.")},
		{"Mature cider", "MATURE_CIDER", sequence(boost(game.SkillFarming, 2, 0), drainAttackStrength(3, 0.02)),
			spamLines("You drink the cider. You feel slightly reinvigorated...", "...and slightly dizzy too.")},
	}
	for _, brew := range matureBrews {
		def := potionRegistration{
			name: brew.name, chains: [][]int{chainOf(brew.key)}, emptyItemID: emptyKey("BEER_GLASS"),
			requiresFoodPermission: true, shareable: notShareable(),
			effect: sequence(healEffect(2), brew.effect),
		}
		if brew.lines != nil {
			def.drink = &drinkSpec{messages: brew.lines}
		}
		reg(def)
	}

	// Core combat/stat potions.
	reg(potionRegistration{
		name:   "Attack potion",
		chains: [][]int{doseChain("ATTACK_POTION_4_", "ATTACK_POTION_3_", "ATTACK_POTION_2_", "ATTACK_POTION_1_")},
		effect: boost(game.SkillAttack, 3, 0.1),
	})
	reg(potionRegistration{
		name:   "Strength potion",
		chains: [][]int{doseChain("STRENGTH_POTION_4_", "STRENGTH_POTION_3_", "STRENGTH_POTION_2_", "STRENGTH_POTION_1_")},
		effect: boost(game.SkillStrength, 3, 0.1),
	})
	reg(potionRegistration{
		name:   "Defence potion",
		chains: [][]int{doseChain("DEFENCE_POTION_4_", "DEFENCE_POTION_3_", "DEFENCE_POTION_2_", "DEFENCE_POTION_1_")},
		effect: boost(game.SkillDefence, 3, 0.1),
	})
	reg(potionRegistration{
		name: "Combat potion",
		chains: [][]int{
			doseChain("COMBAT_POTION_4_", "COMBAT_POTION_3_", "COMBAT_POTION_2_", "COMBAT_POTION_1_"),
			doseChain("COMBAT_POTION_4__2", "COMBAT_POTION_3__2", "COMBAT_POTION_2__2", "COMBAT_POTION_1__2"),
		},
		effect: boosts(skillBoost{game.SkillAttack, 3, 0.1}, skillBoost{game.SkillStrength, 3, 0.1}),
	})
	reg(potionRegistration{
		name:   "Super attack",
		chains: [][]int{doseChain("SUPER_ATTACK_4_", "SUPER_ATTACK_3_", "SUPER_ATTACK_2_", "SUPER_ATTACK_1_")},
		effect: boost(game.SkillAttack, 5, 0.15),
	})
	reg(potionRegistration{
		name:   "Super strength",
		chains: [][]int{doseChain("SUPER_STRENGTH_4_", "SUPER_STRENGTH_3_", "SUPER_STRENGTH_2_", "SUPER_STRENGTH_1_")},
		effect: boost(game.SkillStrength, 5, 0.15),
	})
	reg(potionRegistration{
		name:   "Super defence",
		chains: [][]int{doseChain("SUPER_DEFENCE_4_", "SUPER_DEFENCE_3_", "SUPER_DEFENCE_2_", "SUPER_DEFENCE_1_")},
		effect: boost(game.SkillDefence, 5, 0.15),
	})
	reg(potionRegistration{
		name: "Super combat potion",
		chains: [][]int{
			doseChain("SUPER_COMBAT_POTION_4_", "SUPER_COMBAT_POTION_3_", "SUPER_COMBAT_POTION_2_", "SUPER_COMBAT_POTION_1_"),
			doseChain("SUPER_COMBAT_POTION_4__2", "SUPER_COMBAT_POTION_3__2", "SUPER_COMBAT_POTION_2__2", "SUPER_COMBAT_POTION_1__2"),
		},
		effect: boosts(skillBoost{game.SkillAttack, 5, 0.15}, skillBoost{game.SkillStrength, 5, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}),
	})

	// The vampyrium supplies: one recorded spam line and
	// nothing after it (no doses-left or finished line —
	// the custom messages replace both).
	reg(potionRegistration{
		name:        "Rank frothy potion",
		chains:      [][]int{doseChain("RANK_FROTHY_POTION_4_", "RANK_FROTHY_POTION_3_", "RANK_FROTHY_POTION_2_", "RANK_FROTHY_POTION_1_")},
		emptyItemID: noEmpty(), area: "vampyrium",
		drink:  &drinkSpec{messages: spamLines("You drink the rank frothy potion. You feel oddly powerful.")},
		effect: applyRankFrothyPotion,
	})
	reg(potionRegistration{
		name:        "Foul chunky potion",
		chains:      [][]int{doseChain("FOUL_CHUNKY_POTION_4_", "FOUL_CHUNKY_POTION_3_", "FOUL_CHUNKY_POTION_2_", "FOUL_CHUNKY_POTION_1_")},
		emptyItemID: noEmpty(), area: "vampyrium",
		drink:  &drinkSpec{messages: spamLines("You drink the foul chunky potion. You feel oddly reinvigorated.")},
		effect: s.applyFoulChunkyPotion,
	})
	reg(potionRegistration{
		name:        "Rancid slimy potion",
		chains:      [][]int{doseChain("RANCID_SLIMY_POTION_4_", "RANCID_SLIMY_POTION_3_", "RANCID_SLIMY_POTION_2_", "RANCID_SLIMY_POTION_1_")},
		emptyItemID: noEmpty(), area: "vampyrium",
		drink:  &drinkSpec{messages: spamLines("You drink the rancid slimy potion. You feel oddly robust.")},
		effect: applyRancidSlimyPotion,
	})
	reg(potionRegistration{
		name:        "Jar of congealed blood",
		chains:      [][]int{chainOf("JAR_OF_CONGEALED_BLOOD")},
		emptyItemID: noEmpty(), area: "vampyrium",
		drink:  &drinkSpec{messages: spamLines("You eat the congealed blood. It tastes better than expected and leaves you feeling fully refreshed.")},
		effect: applyJarOfCongealedBlood,
	})

	reg(potionRegistration{
		name: "Ranging potion",
		chains: [][]int{
			doseChain("RANGING_POTION_4_", "RANGING_POTION_3_", "RANGING_POTION_2_", "RANGING_POTION_1_"),
			doseChain("RANGING_POTION_4__2", "RANGING_POTION_3__2", "RANGING_POTION_2__2", "RANGING_POTION_1__2"),
		},
		effect: boost(game.SkillRanged, 4, 0.1),
	})
	reg(potionRegistration{
		name:   "Super ranging potion",
		chains: [][]int{doseChain("SUPER_RANGING_4_", "SUPER_RANGING_3_", "SUPER_RANGING_2_", "SUPER_RANGING_1_")},
		effect: boost(game.SkillRanged, 5, 0.15),
	})
	reg(potionRegistration{
		name:   "Magic potion",
		chains: [][]int{doseChain("MAGIC_POTION_4_", "MAGIC_POTION_3_", "MAGIC_POTION_2_", "MAGIC_POTION_1_")},
		effect: boost(game.SkillMagic, 4, 0),
	})
	reg(potionRegistration{
		name:   "Super magic potion",
		chains: [][]int{doseChain("SUPER_MAGIC_POTION_4_", "SUPER_MAGIC_POTION_3_", "SUPER_MAGIC_POTION_2_", "SUPER_MAGIC_POTION_1_")},
		effect: boost(game.SkillMagic, 5, 0.15),
	})
	reg(potionRegistration{
		name:   "Bastion potion",
		chains: [][]int{doseChain("BASTION_POTION_4_", "BASTION_POTION_3_", "BASTION_POTION_2_", "BASTION_POTION_1_")},
		effect: boosts(skillBoost{game.SkillRanged, 5, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}),
	})
	reg(potionRegistration{
		name:   "Battlemage potion",
		chains: [][]int{doseChain("BATTLEMAGE_POTION_4_", "BATTLEMAGE_POTION_3_", "BATTLEMAGE_POTION_2_", "BATTLEMAGE_POTION_1_")},
		effect: boosts(skillBoost{game.SkillMagic, 4, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}),
	})

	// Prayer, restore and the brews.
	reg(potionRegistration{
		name: "Prayer potion",
		chains: [][]int{
			doseChain("PRAYER_POTION_4_", "PRAYER_POTION_3_", "PRAYER_POTION_2_", "PRAYER_POTION_1_"),
			doseChain("PRAYER_POTION_4__2", "PRAYER_POTION_3__2", "PRAYER_POTION_2__2", "PRAYER_POTION_1__2"),
			doseChain("PRAYER_POTION_4__3", "PRAYER_POTION_3__3", "PRAYER_POTION_2__3", "PRAYER_POTION_1__3"),
		},
		effect: func(player *game.Player) { s.applyPrayerRestore(player, false) },
	})
	// One Prayer point every 12 ticks for 8 minutes;
	// cannot be shared or mixed.
	reg(potionRegistration{
		name: "Prayer regeneration potion",
		chains: [][]int{{
			itemID("PRAYER_REGENERATION_POTION_4_"), itemID("PRAYER_REGENERATION_POTION_3_"),
			itemID("PRAYER_REGENERATION_POTION_2_"), itemID("PRAYER_REGENERATION_POTION_1_"),
		}},
		shareable: notShareable(),
		effect:    s.applyPrayerRegeneration,
	})
	reg(potionRegistration{
		name:   "Restore potion",
		chains: [][]int{doseChain("RESTORE_POTION_4_", "RESTORE_POTION_3_", "RESTORE_POTION_2_", "RESTORE_POTION_1_")},
		effect: applyRestorePotion,
	})
	reg(potionRegistration{
		name: "Super restore",
		chains: [][]int{
			doseChain("SUPER_RESTORE_4_", "SUPER_RESTORE_3_", "SUPER_RESTORE_2_", "SUPER_RESTORE_1_"),
			doseChain("SUPER_RESTORE_4__2", "SUPER_RESTORE_3__2", "SUPER_RESTORE_2__2", "SUPER_RESTORE_1__2"),
			doseChain("BLIGHTED_SUPER_RESTORE_4_", "BLIGHTED_SUPER_RESTORE_3_", "BLIGHTED_SUPER_RESTORE_2_", "BLIGHTED_SUPER_RESTORE_1_"),
		},
		effect: s.applySuperRestore,
	})
	reg(potionRegistration{
		name: "Saradomin brew",
		chains: [][]int{
			doseChain("SARADOMIN_BREW_4_", "SARADOMIN_BREW_3_", "SARADOMIN_BREW_2_", "SARADOMIN_BREW_1_"),
			doseChain("SARADOMIN_BREW_4__2", "SARADOMIN_BREW_3__2", "SARADOMIN_BREW_2__2", "SARADOMIN_BREW_1__2"),
		},
		requiresFoodPermission: true,
		effect:                 applySaradominBrew,
	})
	reg(potionRegistration{
		name:   "Zamorak brew",
		chains: [][]int{doseChain("ZAMORAK_BREW_4_", "ZAMORAK_BREW_3_", "ZAMORAK_BREW_2_", "ZAMORAK_BREW_1_")},
		effect: func(player *game.Player) { applyZamorakBrew(player, zamorakBrewDamage) },
	})
	reg(potionRegistration{
		name:        "Guthix rest",
		chains:      [][]int{doseChain("GUTHIX_REST_4_", "GUTHIX_REST_3_", "GUTHIX_REST_2_", "GUTHIX_REST_1_")},
		emptyItemID: emptyKey("EMPTY_CUP"), requiresFoodPermission: true,
		effect: applyGuthixRest,
	})

	// Skill and energy potions.
	reg(potionRegistration{
		name:   "Fishing potion",
		chains: [][]int{doseChain("FISHING_POTION_4_", "FISHING_POTION_3_", "FISHING_POTION_2_", "FISHING_POTION_1_")},
		effect: boost(game.SkillFishing, 3, 0),
	})
	reg(potionRegistration{
		name:   "Hunter potion",
		chains: [][]int{doseChain("HUNTER_POTION_4_", "HUNTER_POTION_3_", "HUNTER_POTION_2_", "HUNTER_POTION_1_")},
		effect: boost(game.SkillHunter, 3, 0),
	})
	reg(potionRegistration{
		name:   "Agility potion",
		chains: [][]int{doseChain("AGILITY_POTION_4_", "AGILITY_POTION_3_", "AGILITY_POTION_2_", "AGILITY_POTION_1_")},
		effect: boost(game.SkillAgility, 3, 0),
	})
	reg(potionRegistration{
		name:   "Energy potion",
		chains: [][]int{doseChain("ENERGY_POTION_4_", "ENERGY_POTION_3_", "ENERGY_POTION_2_", "ENERGY_POTION_1_")},
		effect: energyEffect(15),
	})
	reg(potionRegistration{
		name: "Super energy",
		chains: [][]int{
			doseChain("SUPER_ENERGY_4_", "SUPER_ENERGY_3_", "SUPER_ENERGY_2_", "SUPER_ENERGY_1_"),
			doseChain("SUPER_ENERGY_4__2", "SUPER_ENERGY_3__2", "SUPER_ENERGY_2__2", "SUPER_ENERGY_1__2"),
		},
		effect: energyEffect(20),
	})
	// 40% run energy a dose and nothing else (no stamina
	// effect).
	reg(potionRegistration{
		name:   "Extreme energy potion",
		chains: [][]int{doseChain("EXTREME_ENERGY_POTION_4_", "EXTREME_ENERGY_POTION_3_", "EXTREME_ENERGY_POTION_2_", "EXTREME_ENERGY_POTION_1_")},
		effect: energyEffect(40),
	})
	// The Gauntlet's potion: restores prayer like a prayer
	// potion, 40% run energy, and works as a stamina
	// potion; no vial is left.
	reg(potionRegistration{
		name:        "Egniol potion",
		chains:      [][]int{doseChain("EGNIOL_POTION_4_", "EGNIOL_POTION_3_", "EGNIOL_POTION_2_", "EGNIOL_POTION_1_")},
		emptyItemID: noEmpty(),
		effect: func(player *game.Player) {
			s.applyPrayerRestore(player, false)
			restoreRunEnergy(player, 40)
			s.startStamina(player)
		},
	})
	reg(potionRegistration{
		name:   "Stamina potion",
		chains: [][]int{doseChain("STAMINA_POTION_4_", "STAMINA_POTION_3_", "STAMINA_POTION_2_", "STAMINA_POTION_1_")},
		effect: s.applyStamina,
	})
	reg(potionRegistration{
		name:   "Extended stamina potion",
		chains: [][]int{doseChain("EXTENDED_STAMINA_POTION_4_", "EXTENDED_STAMINA_POTION_3_", "EXTENDED_STAMINA_POTION_2_", "EXTENDED_STAMINA_POTION_1_")},
		effect: s.applyExtendedStamina,
	})

	// Antipoisons.
	reg(potionRegistration{
		name:   "Antipoison",
		chains: [][]int{doseChain("ANTIPOISON_4_", "ANTIPOISON_3_", "ANTIPOISON_2_", "ANTIPOISON_1_")},
		effect: s.poisonImmunity(90),
	})
	reg(potionRegistration{
		name:   "Superantipoison",
		chains: [][]int{doseChain("SUPERANTIPOISON_4_", "SUPERANTIPOISON_3_", "SUPERANTIPOISON_2_", "SUPERANTIPOISON_1_")},
		effect: s.poisonImmunity(360),
	})
	reg(potionRegistration{
		name:   "Antidote+",
		chains: [][]int{doseChain("ANTIDOTE_4_", "ANTIDOTE_3_", "ANTIDOTE_2_", "ANTIDOTE_1_")},
		effect: s.poisonImmunity(540),
	})
	reg(potionRegistration{
		name:   "Antidote++",
		chains: [][]int{doseChain("ANTIDOTE_4__3", "ANTIDOTE_3__3", "ANTIDOTE_2__3", "ANTIDOTE_1__3")},
		effect: s.poisonImmunity(720),
	})
	reg(potionRegistration{
		name: "Sanfew serum",
		chains: [][]int{
			doseChain("SANFEW_SERUM_4_", "SANFEW_SERUM_3_", "SANFEW_SERUM_2_", "SANFEW_SERUM_1_"),
			doseChain("SANFEW_SERUM_4__2", "SANFEW_SERUM_3__2", "SANFEW_SERUM_2__2", "SANFEW_SERUM_1__2"),
		},
		effect: func(player *game.Player) {
			s.applySanfewRestore(player)
			s.applyPoisonImmunity(player, 360, false, false, nil)
		},
	})
	reg(potionRegistration{
		name:   "Anti-venom",
		chains: [][]int{doseChain("ANTI_VENOM_4_", "ANTI_VENOM_3_", "ANTI_VENOM_2_", "ANTI_VENOM_1_")},
		effect: func(player *game.Player) { s.applyPoisonImmunity(player, 738, true, true, antiVenomLine) },
	})
	reg(potionRegistration{
		name:   "Anti-venom+",
		chains: [][]int{doseChain("ANTI_VENOM_4__3", "ANTI_VENOM_3__3", "ANTI_VENOM_2__3", "ANTI_VENOM_1__3")},
		effect: func(player *game.Player) { s.applyPoisonImmunity(player, 900, true, true, antiVenomPlusLine) },
	})
	reg(potionRegistration{
		name:   "Extended anti-venom+",
		chains: [][]int{doseChain("EXTENDED_ANTI_VENOM_4_", "EXTENDED_ANTI_VENOM_3_", "EXTENDED_ANTI_VENOM_2_", "EXTENDED_ANTI_VENOM_1_")},
		effect: func(player *game.Player) { s.applyPoisonImmunity(player, 1062, true, true, antiVenomPlusLine) },
	})

	// Antifires.
	reg(potionRegistration{
		name:   "Antifire potion",
		chains: [][]int{doseChain("ANTIFIRE_POTION_4_", "ANTIFIRE_POTION_3_", "ANTIFIRE_POTION_2_", "ANTIFIRE_POTION_1_")},
		effect: antifire(360, dragonfire.TierAntifire, "antifire potion"),
	})
	reg(potionRegistration{
		name:   "Extended antifire",
		chains: [][]int{doseChain("EXTENDED_ANTIFIRE_4_", "EXTENDED_ANTIFIRE_3_", "EXTENDED_ANTIFIRE_2_", "EXTENDED_ANTIFIRE_1_")},
		effect: antifire(720, dragonfire.TierAntifire, "antifire potion"),
	})
	reg(potionRegistration{
		name:   "Super antifire",
		chains: [][]int{doseChain("SUPER_ANTIFIRE_POTION_4_", "SUPER_ANTIFIRE_POTION_3_", "SUPER_ANTIFIRE_POTION_2_", "SUPER_ANTIFIRE_POTION_1_")},
		effect: antifire(180, dragonfire.TierSuperAntifire, "super antifire potion"),
	})
	reg(potionRegistration{
		name:   "Extended super antifire",
		chains: [][]int{doseChain("EXTENDED_SUPER_ANTIFIRE_4_", "EXTENDED_SUPER_ANTIFIRE_3_", "EXTENDED_SUPER_ANTIFIRE_2_", "EXTENDED_SUPER_ANTIFIRE_1_")},
		effect: antifire(360, dragonfire.TierSuperAntifire, "super antifire potion"),
	})

	// The direct barbarian mixes: food permission, the
	// base effect and a heal (6 unless noted).
	directMixes := []struct {
		name   string
		chain  []int
		effect potionEffect
	}{
		{"Antipoison mix", doseChain("ANTIPOISON_MIX_2_", "ANTIPOISON_MIX_1_"), applyMix(s.poisonImmunityQuiet(90), 3)},
		{"Anti-poison supermix", doseChain("ANTI_POISON_SUPERMIX_2_", "ANTI_POISON_SUPERMIX_1_"), applyMix(s.poisonImmunityQuiet(360))},
		{"Restore mix", doseChain("RESTORE_MIX_2_", "RESTORE_MIX_1_"), applyMix(applyRestorePotion, 3)},
		{"Super energy mix", doseChain("SUPER_ENERGY_MIX_2_", "SUPER_ENERGY_MIX_1_"), applyMix(energyEffect(20))},
		{"Super restore mix", doseChain("SUPER_RESTORE_MIX_2_", "SUPER_RESTORE_MIX_1_"), applyMix(s.applySuperRestore)},
		{"Antidote+ mix", doseChain("ANTIDOTE_MIX_2_", "ANTIDOTE_MIX_1_"), applyMix(s.poisonImmunityQuiet(540))},
		{"Antifire mix", doseChain("ANTIFIRE_MIX_2_", "ANTIFIRE_MIX_1_"), applyMix(antifire(360, dragonfire.TierAntifire, "antifire potion"))},
		{"Extended antifire mix", doseChain("EXTENDED_ANTIFIRE_MIX_2_", "EXTENDED_ANTIFIRE_MIX_1_"), applyMix(antifire(720, dragonfire.TierAntifire, "antifire potion"))},
		{"Super antifire mix", doseChain("SUPER_ANTIFIRE_MIX_2_", "SUPER_ANTIFIRE_MIX_1_"), applyMix(antifire(180, dragonfire.TierSuperAntifire, "super antifire potion"))},
		{"Extended super antifire mix", doseChain("EXTENDED_SUPER_ANTIFIRE_MIX_2_", "EXTENDED_SUPER_ANTIFIRE_MIX_1_"), applyMix(antifire(360, dragonfire.TierSuperAntifire, "super antifire potion"))},
		{"Stamina mix", doseChain("STAMINA_MIX_2_", "STAMINA_MIX_1_"), applyMix(s.applyStamina)},
	}
	for _, mix := range directMixes {
		reg(potionRegistration{
			name: mix.name, chains: [][]int{mix.chain},
			requiresFoodPermission: true, effect: mix.effect,
		})
	}

	reg(potionRegistration{
		name:   "Moonlight potion",
		chains: [][]int{doseChain("MOONLIGHT_POTION_4_", "MOONLIGHT_POTION_3_", "MOONLIGHT_POTION_2_", "MOONLIGHT_POTION_1_")},
		effect: s.applyMoonlightPotion,
	})

	// The divine potions: the base effect, then the shock;
	// an earlier dose's shock that hasn't landed yet counts
	// against the Hitpoints requirement.
	registerDivine := func(def potionRegistration) {
		base := def.effect
		def.effect = func(player *game.Player) {
			base(player)
			s.divineShock(player)
		}
		def.canUse = func(player *game.Player) bool {
			return player.Skills().CurrentLevel(game.SkillHitpoints)-s.pendingShockDamage(player) > divineDamage
		}
		def.canUseMessage = "You need more than 10 hitpoints to survive the power of a divine potion."
		reg(def)
	}
	divine := func(base potionEffect, skills ...int) potionEffect {
		return func(player *game.Player) { s.applyDivine(player, base, skills) }
	}
	registerDivine(potionRegistration{
		name:   "Divine super attack potion",
		chains: [][]int{doseChain("DIVINE_SUPER_ATTACK_POTION_4_", "DIVINE_SUPER_ATTACK_POTION_3_", "DIVINE_SUPER_ATTACK_POTION_2_", "DIVINE_SUPER_ATTACK_POTION_1_")},
		effect: divine(boost(game.SkillAttack, 5, 0.15), game.SkillAttack),
	})
	registerDivine(potionRegistration{
		name:   "Divine super strength potion",
		chains: [][]int{doseChain("DIVINE_SUPER_STRENGTH_POTION_4_", "DIVINE_SUPER_STRENGTH_POTION_3_", "DIVINE_SUPER_STRENGTH_POTION_2_", "DIVINE_SUPER_STRENGTH_POTION_1_")},
		effect: divine(boost(game.SkillStrength, 5, 0.15), game.SkillStrength),
	})
	registerDivine(potionRegistration{
		name:   "Divine super defence potion",
		chains: [][]int{doseChain("DIVINE_SUPER_DEFENCE_POTION_4_", "DIVINE_SUPER_DEFENCE_POTION_3_", "DIVINE_SUPER_DEFENCE_POTION_2_", "DIVINE_SUPER_DEFENCE_POTION_1_")},
		effect: divine(boost(game.SkillDefence, 5, 0.15), game.SkillDefence),
	})
	registerDivine(potionRegistration{
		name:   "Divine ranging potion",
		chains: [][]int{doseChain("DIVINE_RANGING_POTION_4_", "DIVINE_RANGING_POTION_3_", "DIVINE_RANGING_POTION_2_", "DIVINE_RANGING_POTION_1_")},
		effect: divine(boost(game.SkillRanged, 4, 0.1), game.SkillRanged),
	})
	registerDivine(potionRegistration{
		name:   "Divine magic potion",
		chains: [][]int{doseChain("DIVINE_MAGIC_POTION_4_", "DIVINE_MAGIC_POTION_3_", "DIVINE_MAGIC_POTION_2_", "DIVINE_MAGIC_POTION_1_")},
		effect: divine(boost(game.SkillMagic, 4, 0), game.SkillMagic),
	})
	registerDivine(potionRegistration{
		name:   "Divine bastion potion",
		chains: [][]int{doseChain("DIVINE_BASTION_POTION_4_", "DIVINE_BASTION_POTION_3_", "DIVINE_BASTION_POTION_2_", "DIVINE_BASTION_POTION_1_")},
		effect: divine(boosts(skillBoost{game.SkillRanged, 5, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}), game.SkillRanged, game.SkillDefence),
	})
	registerDivine(potionRegistration{
		name:   "Divine battlemage potion",
		chains: [][]int{doseChain("DIVINE_BATTLEMAGE_POTION_4_", "DIVINE_BATTLEMAGE_POTION_3_", "DIVINE_BATTLEMAGE_POTION_2_", "DIVINE_BATTLEMAGE_POTION_1_")},
		effect: divine(boosts(skillBoost{game.SkillMagic, 4, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}), game.SkillMagic, game.SkillDefence),
	})
	registerDivine(potionRegistration{
		name:   "Divine super combat potion",
		chains: [][]int{doseChain("DIVINE_SUPER_COMBAT_POTION_4_", "DIVINE_SUPER_COMBAT_POTION_3_", "DIVINE_SUPER_COMBAT_POTION_2_", "DIVINE_SUPER_COMBAT_POTION_1_")},
		effect: divine(boosts(skillBoost{game.SkillAttack, 5, 0.15}, skillBoost{game.SkillStrength, 5, 0.15}, skillBoost{game.SkillDefence, 5, 0.15}),
			game.SkillAttack, game.SkillStrength, game.SkillDefence),
	})

	// Overload (+): more than 50 Hitpoints.
	reg(potionRegistration{
		name:   "Overload (+)",
		chains: [][]int{doseChain("OVERLOAD_4__5", "OVERLOAD_3__5", "OVERLOAD_2__5", "OVERLOAD_1__5")},
		canUse: func(player *game.Player) bool {
			return player.Skills().CurrentLevel(game.SkillHitpoints) > 50
		},
		effect: func(player *game.Player) { s.applyOverload(player, 6, 0.16, "", 0) },
	})

	reg(potionRegistration{
		name:   "Ancient brew",
		chains: [][]int{doseChain("ANCIENT_BREW_4_", "ANCIENT_BREW_3_", "ANCIENT_BREW_2_", "ANCIENT_BREW_1_")},
		effect: func(player *game.Player) { applyAncientBrew(player, 2, 0.05) },
	})
	reg(potionRegistration{
		name:   "Forgotten brew",
		chains: [][]int{doseChain("FORGOTTEN_BREW_4_", "FORGOTTEN_BREW_3_", "FORGOTTEN_BREW_2_", "FORGOTTEN_BREW_1_")},
		effect: func(player *game.Player) { applyAncientBrew(player, 3, 0.08) },
	})
	reg(potionRegistration{
		name:   "Menaphite remedy",
		chains: [][]int{doseChain("MENAPHITE_REMEDY_4_", "MENAPHITE_REMEDY_3_", "MENAPHITE_REMEDY_2_", "MENAPHITE_REMEDY_1_")},
		effect: s.applyMenaphiteRemedy,
	})
	// Relicym's balm can be drunk for the Nightmare
	// parasite; player disease itself is not modelled.
	reg(potionRegistration{
		name:   "Relicym's balm",
		chains: [][]int{doseChain("RELICYMS_BALM_4_", "RELICYMS_BALM_3_", "RELICYMS_BALM_2_", "RELICYMS_BALM_1_")},
		effect: func(player *game.Player) {},
	})

	// The barbarian mixes of the potions above: a mix
	// drinks as its potion and heals per dose, copying the
	// potion's canUse, canUseMessage and area.
	registerMix := func(name, potionName string, healAmount int, key string, effect potionEffect) {
		potion := tables.findPotion(potionName)
		if potion == nil {
			return
		}
		base := effect
		if base == nil {
			base = potion.effect
		}
		def := potionRegistration{
			name:                   name,
			chains:                 [][]int{doseChain(key+"_2_", key+"_1_")},
			requiresFoodPermission: true,
			canUse:                 potion.canUse,
			area:                   potion.area,
			effect:                 applyMix(base, healAmount),
		}
		if potion.canUseMessage != nil {
			def.canUseMessageFn = potion.canUseMessage
		}
		reg(def)
	}
	// The Zamorak mix: the brew's boosts and Prayer, but
	// floor((HP - 1) / 8) damage, then the 6 heal.
	zamorakMix := func(player *game.Player) {
		applyZamorakBrew(player, func(hp int) int { return (hp - 1) / 8 })
	}
	mixes := []struct {
		name       string
		potionName string
		heal       int
		key        string
		effect     potionEffect
	}{
		{"Attack mix", "Attack potion", 3, "ATTACK_MIX", nil},
		{"Strength mix", "Strength potion", 3, "STRENGTH_MIX", nil},
		{"Energy mix", "Energy potion", 3, "ENERGY_MIX", nil},
		{"Defence mix", "Defence potion", 6, "DEFENCE_MIX", nil},
		{"Agility mix", "Agility potion", 6, "AGILITY_MIX", nil},
		{"Combat mix", "Combat potion", 3, "COMBAT_MIX", nil},
		{"Prayer mix", "Prayer potion", 6, "PRAYER_MIX", nil},
		{"Superattack mix", "Super attack", 6, "SUPERATTACK_MIX", nil},
		{"Fishing mix", "Fishing potion", 6, "FISHING_MIX", nil},
		{"Hunting mix", "Hunter potion", 6, "HUNTING_MIX", nil},
		{"Super str. mix", "Super strength", 6, "SUPER_STR_MIX", nil},
		{"Super def. mix", "Super defence", 6, "SUPER_DEF_MIX", nil},
		{"Ranging mix", "Ranging potion", 6, "RANGING_MIX", nil},
		{"Magic mix", "Magic potion", 6, "MAGIC_MIX", nil},
		{"Zamorak mix", "Zamorak brew", 6, "ZAMORAK_MIX", zamorakMix},
		{"Ancient mix", "Ancient brew", 6, "ANCIENT_MIX", nil},
	}
	for _, mix := range mixes {
		registerMix(mix.name, mix.potionName, mix.heal, mix.key, mix.effect)
	}

	// The Chambers of Xeric gourd potions: they can only
	// be sipped inside the raid, and the gourd breaks when
	// finished. Gourd ids are 1-4 doses ascending; the
	// chain runs 4 down to 1.
	registerGourd := func(name string, oneDose int, effect potionEffect, canUse func(player *game.Player) bool) {
		reg(potionRegistration{
			name:        name,
			chains:      [][]int{{oneDose + 3, oneDose + 2, oneDose + 1, oneDose}},
			emptyItemID: noEmpty(), area: raidArea,
			canUse: canUse, effect: effect,
		})
	}
	gourdStrengths := []struct {
		suffix       string
		flat         int
		percent      float64
		restoreFlat  int
		restorePct   float64
		enhanceTicks int
		aidUp        float64
		aidDown      float64
		overFlat     int
		overPct      float64
	}{
		{" (-)", 4, 0.1, 6, 0.2, 268, 0.1, 0.05, 4, 0.1},
		{"", 5, 0.13, 8, 0.25, 375, 0.15, 0.075, 5, 0.13},
		{" (+)", 6, 0.16, 11, 0.3, 483, 0.2, 0.1, 6, 0.16},
	}
	gourdFirstDose := map[string][3]int{
		"elder":          {20913, 20917, 20921},
		"twisted":        {20925, 20929, 20933},
		"kodai":          {20937, 20941, 20945},
		"revitalisation": {20949, 20953, 20957},
		"prayerEnhance":  {20961, 20965, 20969},
		"xericsAid":      {20973, 20977, 20981},
		"overload":       {20985, 20989, 20993},
		"antipoison":     {25754, 25758, 25762},
	}
	// The raid's antipoisons give 90 seconds, six minutes
	// and nine minutes of immunity.
	gourdAntipoisonSeconds := []int{90, 360, 540}
	for tier, strength := range gourdStrengths {
		suffix, flat, percent := strength.suffix, strength.flat, strength.percent
		registerGourd("Elder"+suffix, gourdFirstDose["elder"][tier], func(player *game.Player) {
			for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
				boostSkill(player, skill, flat, percent)
			}
		}, nil)
		registerGourd("Twisted"+suffix, gourdFirstDose["twisted"][tier], boost(game.SkillRanged, flat, percent), nil)
		registerGourd("Kodai"+suffix, gourdFirstDose["kodai"][tier], boost(game.SkillMagic, flat, percent), nil)
		restoreFlat, restorePct := strength.restoreFlat, strength.restorePct
		registerGourd("Revitalisation"+suffix, gourdFirstDose["revitalisation"][tier], func(player *game.Player) {
			for skill := 0; skill < game.SkillCount; skill++ {
				if skill != game.SkillHitpoints {
					restoreSkillToBase(player, skill, restoreFlat, restorePct)
				}
			}
		}, nil)
		enhanceTicks := strength.enhanceTicks
		registerGourd("Prayer enhance"+suffix, gourdFirstDose["prayerEnhance"][tier], func(player *game.Player) {
			now := s.now()
			player.SetAttribute(attrPrayerEnhance, map[string]any{
				"endsAt": now + int64(enhanceTicks)*600,
				"nextAt": now + prayerEnhanceIntervalMs,
				"area":   raidArea,
				"tier":   tier + 1,
			})
		}, nil)
		aidUp, aidDown := strength.aidUp, strength.aidDown
		registerGourd("Xeric's aid"+suffix, gourdFirstDose["xericsAid"][tier], func(player *game.Player) {
			applyXericsAid(player, aidUp, aidDown)
		}, nil)
		antipoison := "Antipoison potion"
		if suffix != "" {
			antipoison = "Antipoison" + suffix
		}
		registerGourd(antipoison, gourdFirstDose["antipoison"][tier], s.poisonImmunity(gourdAntipoisonSeconds[tier]), nil)
		overFlat, overPct := strength.overFlat, strength.overPct
		registerGourd("Overload"+suffix+" (Chambers of Xeric)", gourdFirstDose["overload"][tier], func(player *game.Player) {
			s.applyOverload(player, overFlat, overPct, raidArea, tier+1)
		}, func(player *game.Player) bool {
			return player.Skills().CurrentLevel(game.SkillHitpoints) > 50
		})
	}
}
