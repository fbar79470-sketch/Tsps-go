package farming

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Spells is the Go port of Spells.Farming.js (101 lines):
// Cure Plant, Fertile Soil, Resurrect Crops (Lunar /
// Arceuus) and the Geomancy spell button that opens the
// Geomancy panel.

// runeCost is one rune requirement: a rune name and an
// amount.
type runeCost struct {
	name   string
	amount int
}

// farmingSpellDef is one farming spell (Spells SPELLS):
// level, Magic XP (whole) and runes.
type farmingSpellDef struct {
	level int
	xp    int
	runes []runeCost
}

// farmingSpells is the farming spell table (Spells SPELLS).
var farmingSpells = map[string]farmingSpellDef{
	"cure plant":      {level: 66, xp: 60, runes: []runeCost{{"Astral rune", 1}, {"Earth rune", 8}}},
	"fertile soil":    {level: 83, xp: 87, runes: []runeCost{{"Astral rune", 3}, {"Nature rune", 2}, {"Earth rune", 15}}},
	"resurrect crops": {level: 78, xp: 90, runes: []runeCost{{"Earth rune", 25}, {"Blood rune", 8}, {"Nature rune", 12}, {"Soul rune", 8}}},
	"geomancy":        {level: 65, xp: 60, runes: []runeCost{{"Astral rune", 3}, {"Nature rune", 3}, {"Earth rune", 8}}},
}

// castFarmingSpell casts a farming spell (Spells FarmingSpell
// cast): the utility spell's level + rune check and consume,
// the cast animation (4413) and the Magic XP. The utility
// spell is resolved by the spell id the event carried; a
// spell the game does not know fails the cast closed.
func (s *shared) castFarmingSpell(p *game.Player, key string, spellID int) bool {
	def, ok := farmingSpells[key]
	if !ok || p == nil {
		return false
	}
	caster := game.GetUtilitySpell(spellID)
	if caster == nil {
		// No registered utility spell for this id: fall back
		// to the level + rune check done inline, so the spell
		// still works when the magic content has not
		// registered it.
		if p.Skills().CurrentLevel(game.SkillMagic) < def.level {
			p.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", def.level))
			return false
		}
		for _, cost := range def.runes {
			if p.Inventory().GetAmount(s.tables.ItemID(cost.name)) < cost.amount {
				p.SendMessage(fmt.Sprintf("You do not have enough %s to cast this spell.", cost.name))
				return false
			}
		}
		for _, cost := range def.runes {
			p.Inventory().DeleteNumber(s.tables.ItemID(cost.name), cost.amount)
		}
	} else if !caster.CanCast(p, true) {
		return false
	}
	p.PerformAnimation(4413, 0)
	p.Skills().AddExperience(game.SkillMagic, def.xp)
	return true
}

// curePlantRefusal is the cure-plant refusal line, or ""
// (Spells curePlantRefusal).
func curePlantRefusal(patch *Patch, state map[string]any) string {
	if patch == nil || state == nil {
		return ""
	}
	if strings.Contains(patch.Type, "COMPOST") {
		return "Bins don't often get diseased."
	}
	if stString(state, "status") == "dead" {
		return "It says 'Cure' not 'Resurrect'. Although death may arise from disease, it is not in itself a disease and hence cannot be cured. So there."
	}
	if stString(state, "status") == "grown" {
		return "That's not diseased."
	}
	if stString(state, "crop") == "" {
		if stInt(state, "weeds") > 0 {
			return "The weeds are healthy enough already."
		}
		return "There's nothing there to cure."
	}
	if stString(state, "status") != "diseased" {
		return "It's growing just fine."
	}
	return ""
}

// farmingSpell handles a farming spell cast on an object
// (Spells farmingSpell): Cure Plant, Fertile Soil and
// Resurrect Crops. Geomancy is handled by the spell button
// (spellsButton), not here.
func (s *shared) farmingSpell(event *plugins.SpellOnObjectEvent, patch *Patch) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	key := ""
	if s.tables.defs != nil {
		if name, ok := s.tables.defs.GetSpellName(event.SpellWidget, event.SpellItemID); ok {
			key = strings.ToLower(name)
		}
	}
	if _, ok := farmingSpells[key]; !ok || key == "geomancy" {
		return
	}
	event.Handled = true
	p := event.Player
	if patch == nil {
		if key != "cure plant" {
			event.Handled = false
			return
		}
		dm := p.GetDialogueManager()
		if dm != nil {
			dm.StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewPlayerDialogue(0, "Umm... this spell won't cure that!"),
			))
		}
		return
	}
	if playerBusy(p) {
		return
	}
	s.advanceFarmPlayer(p)
	state := s.stateFor(p, patch)
	if key == "cure plant" {
		if refusal := curePlantRefusal(patch, state); refusal != "" {
			p.SendMessage(refusal)
			return
		}
	}
	if strings.Contains(patch.Type, "COMPOST") || patch.Type == "ANIMA" {
		p.SendMessage("That spell cannot affect this patch.")
		return
	}
	if key == "fertile soil" && stString(state, "status") == "grown" {
		p.SendMessage("Composting it isn't going to make it any bigger.")
		return
	}
	if key == "fertile soil" && (stInt(state, "weeds") > 0 || stInt(state, "compost") != 0 || stString(state, "status") == "dead" || patch.Type == "GRAPES" || patch.Type == "CORAL") {
		p.SendMessage("This patch cannot be treated now.")
		return
	}
	if key == "resurrect crops" && (stString(state, "status") != "dead" || stBool(state, "resurrected") || patch.Type == "REDWOOD" || patch.Type == "HESPORI") {
		p.SendMessage("You cannot resurrect this crop.")
		return
	}
	if !s.castFarmingSpell(p, key, event.SpellID) {
		return
	}
	switch key {
	case "cure plant":
		if s.cure(p, patch, false, -1) {
			s.award(p, 915, nil)
		}
	case "fertile soil":
		ultra := (stBool(s.farmFor(p), "ultraFertile") || getVarbit(p, 5960) > 0) && p.Inventory().GetAmount(s.tables.ItemID("Volcanic ash")) >= 2
		if ultra {
			p.Inventory().DeleteNumber(s.tables.ItemID("Volcanic ash"), 2)
		}
		tier := 2
		if ultra {
			tier = 3
		}
		s.fertilize(p, patch, tier, false, 180)
		s.ask("farming:spell-fertilized", map[string]any{"player": p, "patch": patch, "spell": key})
	default: // resurrect crops
		level := p.Skills().CurrentLevel(game.SkillMagic)
		if level > 99 {
			level = 99
		}
		// OSRS Wiki's integer skilling-success formula:
		// 129/256 at 78, 193/256 at 99.
		successes := int(64*float64(level-36)/21+0.5) + 1
		if int(mathRandFloat64()*256) < successes {
			state["resurrected"] = true
			state["status"] = "growing"
			crop := s.tables.Crops[stString(state, "crop")]
			if crop != nil {
				state["nextAt"] = nextGrowth(s.now(), int64(stageMinutes(crop, stInt(state, "stage"))), farmOffset(s.farmFor(p)))
			}
			p.SendMessage("You restore the crop to life.")
		} else {
			s.clearPatch(p, patch)
			p.SendMessage("The spell fails and clears the dead crop.")
		}
	}
	s.syncPatchFull(p, patch)
}

// spellsButton handles the Geomancy spell button (Spells
// farmingButton): the spellbook button whose spell is
// Geomancy casts it and opens the Geomancy panel. The Go
// ButtonClickEvent carries only the widget uid, so the spell
// is resolved by its low 16 bits against the Geomancy spell
// ref (the TS opId/action check has no Go counterpart).
func (s *shared) spellsButton(event *plugins.ButtonClickEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	ref, ok := s.tables.SpellRef("geomancy")
	if !ok {
		return false
	}
	// ButtonID is the full widget id (group<<16|child), as is
	// the spell ref's WidgetID — compare them whole. (The old
	// form masked ButtonID to its child half and compared it
	// against the full ref, so it could never match and
	// Geomancy never cast — found live in Phase 57.)
	if event.ButtonID != ref.WidgetID {
		return false
	}
	event.Handled = true
	p := event.Player
	if playerBusy(p) {
		return true
	}
	if game.InCombat(&p.Mobile) {
		p.SendMessage("You can't commune with the land while fighting.")
		return true
	}
	if !s.castFarmingSpell(p, "geomancy", event.ButtonID) {
		return true
	}
	s.openGeomancy(p)
	return true
}
