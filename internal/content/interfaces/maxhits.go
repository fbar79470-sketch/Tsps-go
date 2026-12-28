package interfaces

import (
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// MaxHitsInterface (MaxHitsInterface.plugin.js, 227
// lines): ::maxhits (30008), live melee/ranged/per-spell
// magic max hits for the player's current gear and levels,
// re-rendered on PlayerProcess while open (signature
// gated). Spell rows come from the registered combat
// spells with a declared maximum hit, name-sorted as
// upstream (enum key FIRE_BOLT reads "Fire Bolt").

const (
	maxHitsGroup       = 30008
	maxHitsOverlayHost = (161 << 16) | 92
	maxHitsCloseAttr   = "interface:close-on-interface-close"
	maxHitsMagicRows   = 80
	maxHitsMagicRowH   = 18
	maxHitsMagicViewH  = 250
)

const (
	mhRoot          = 0
	mhFrame         = 1
	mhDescription   = 3
	mhPlayerPanel   = 4
	mhPlayerModel   = 5
	mhPlayerTitle   = 6
	mhMeleePanel    = 10
	mhMeleeNormal   = 11
	mhMeleeSpecial  = 12
	mhRangedPanel   = 20
	mhRangedNormal  = 21
	mhRangedSpecial = 22
	mhMagicPanel    = 30
	mhMagicList     = 31
	mhMagicScroll   = 32
	mhMagicRowStart = 100
)

func mhUID(component int) int { return (maxHitsGroup << 16) | component }

func buildMaxHitsInterface() map[string]any {
	group := createWidgetGroup(maxHitsGroup)
	root := group.add(mhRoot, -1, map[string]any{
		"rawWidth": 836, "rawHeight": 420, "width": 836, "height": 420,
		"xPositionMode": 1, "yPositionMode": 1,
	})
	group.add(mhFrame, root, map[string]any{
		"widthMode": 1, "heightMode": 1, "width": 836, "height": 420,
	})
	group.add(mhDescription, root, map[string]any{
		"type": typeText, "rawX": 18, "rawY": 52, "rawWidth": 800, "rawHeight": 18,
		"width": 800, "height": 18,
		"text":   "Live values use your current equipment, boosts, prayers, and combat style.",
		"fontId": 494, "textColor": 0xe8ded0, "textShadowed": true,
		"xTextAlignment": 1, "yTextAlignment": 1,
	})
	panel := func(component, titleComponent, x int, title string) {
		group.add(component, root, map[string]any{
			"type": typeRectangle, "rawX": x, "rawY": 86,
			"rawWidth": 190, "rawHeight": 308, "width": 190, "height": 308,
			"filled": true, "color": 0x211b16, "opacity": 32,
		})
		group.add(titleComponent, root, map[string]any{
			"type": typeText, "rawX": x, "rawY": 96,
			"rawWidth": 190, "rawHeight": 26, "width": 190, "height": 26,
			"text": title, "fontId": 496, "textColor": 0xffd27f,
			"textShadowed": true, "xTextAlignment": 1, "yTextAlignment": 1,
		})
	}
	panel(mhPlayerPanel, mhPlayerTitle, 16, "Player")
	group.add(mhPlayerModel, root, map[string]any{
		"type": typeModel, "contentType": 328, "rawX": 20, "rawY": 240,
		"rawWidth": 182, "rawHeight": 262, "width": 182, "height": 262,
		"modelZoom": 500,
	})
	for _, entry := range []struct {
		panel, normal, special, x int
		title                     string
	}{
		{mhMeleePanel, mhMeleeNormal, mhMeleeSpecial, 222, "Melee"},
		{mhRangedPanel, mhRangedNormal, mhRangedSpecial, 428, "Ranged"},
	} {
		panel(entry.panel, entry.panel+3, entry.x, entry.title)
		group.add(entry.normal, root, map[string]any{
			"type": typeText, "rawX": entry.x + 12, "rawY": 134,
			"rawWidth": 166, "rawHeight": 38, "width": 166, "height": 38,
			"text": "", "fontId": 494, "textColor": 0xffffff, "textShadowed": true,
		})
		group.add(entry.special, root, map[string]any{
			"type": typeText, "rawX": entry.x + 12, "rawY": 190,
			"rawWidth": 166, "rawHeight": 50, "width": 166, "height": 50,
			"text": "", "fontId": 494, "textColor": 0xffffff, "textShadowed": true,
		})
	}
	panel(mhMagicPanel, mhMagicPanel+3, 634, "Magic")
	listHeight := maxHitsMagicRows * maxHitsMagicRowH
	list := group.add(mhMagicList, root, map[string]any{
		"rawX": 642, "rawY": 124, "rawWidth": 166, "rawHeight": maxHitsMagicViewH,
		"width": 166, "height": maxHitsMagicViewH,
		"scrollWidth": 166, "scrollHeight": listHeight,
	})
	group.add(mhMagicScroll, root, map[string]any{
		"rawX": 808, "rawY": 124, "rawWidth": 12, "rawHeight": maxHitsMagicViewH,
		"width": 12, "height": maxHitsMagicViewH, "noClickThrough": true,
	})
	for row := 0; row < maxHitsMagicRows; row++ {
		group.add(mhMagicRowStart+row, list, map[string]any{
			"type": typeText, "rawX": 0, "rawY": row * maxHitsMagicRowH,
			"rawWidth": 162, "rawHeight": maxHitsMagicRowH,
			"width": 162, "height": maxHitsMagicRowH,
			"text": "", "fontId": 494, "textColor": 0xe8ded0,
			"textShadowed": true, "yTextAlignment": 1,
		})
	}
	definition := group.definition()
	definition["scroll"] = []any{map[string]any{
		"viewComponent": mhMagicList, "scrollbarComponent": mhMagicScroll,
		"contentHeight": listHeight,
	}}
	return definition
}

// maxHitsSpellName is spellName: FIRE_BOLT -> "Fire Bolt".
func maxHitsSpellName(name string) string {
	words := strings.Split(strings.ToLower(name), "_")
	for i, word := range words {
		if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

type maxHitsSpell struct {
	name  string
	spell game.CombatSpell
}

func maxHitsSpells() []maxHitsSpell {
	byID := map[int]maxHitsSpell{}
	for _, entry := range game.CombatSpells() {
		if entry.Spell.MaximumHit() <= 0 {
			continue
		}
		byID[entry.Spell.SpellID()] = maxHitsSpell{
			name: maxHitsSpellName(entry.Name), spell: entry.Spell}
	}
	out := make([]maxHitsSpell, 0, len(byID))
	for _, entry := range byID {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func maxHitsHasSpecial(p *game.Player, combatType game.CombatType) bool {
	special := p.GetCombat().GetCombatSpecial()
	if special == nil {
		return false
	}
	// A nil method is the weapon's ordinary method (the
	// game.specialMethodMatches rule).
	return special.Method == nil || special.Method.Type() == combatType
}

func maxHitsSpecialText(maxHit int, available bool) string {
	if available {
		return fmt.Sprintf("Special attack\nmax hit: %d", maxHit)
	}
	return "No special\nattack available"
}

func (s *state) maxHitsRender(p *game.Player, force bool) {
	fighter := game.PlayerCombatant(p)
	meleeSpecial := maxHitsHasSpecial(p, game.CombatTypeMelee)
	rangedSpecial := maxHitsHasSpecial(p, game.CombatTypeRanged)
	magicSpecial := maxHitsHasSpecial(p, game.CombatTypeMagic)
	meleeMax := game.CalculateMaxMeleeHit(fighter, false)
	rangedMax := game.CalculateMaxRangedHit(fighter, false)
	meleeSpecialMax, rangedSpecialMax := 0, 0
	if meleeSpecial {
		meleeSpecialMax = game.CalculateMaxMeleeHit(fighter, true)
	}
	if rangedSpecial {
		rangedSpecialMax = game.CalculateMaxRangedHit(fighter, true)
	}
	magicRows := []string{}
	if magicSpecial {
		magicRows = append(magicRows, fmt.Sprintf("Special attack: %d",
			game.CalculateMaxMagicHit(fighter, nil, true)))
	}
	for _, entry := range maxHitsSpells() {
		magicRows = append(magicRows, fmt.Sprintf("%s: %d",
			entry.name, game.GetMagicMaxHit(fighter, entry.spell, nil)))
	}
	signature := fmt.Sprintf("%d|%d|%d|%d|%s", meleeMax, rangedMax,
		meleeSpecialMax, rangedSpecialMax, strings.Join(magicRows, "|"))
	s.mu.Lock()
	if !force && s.maxHitsSignatures[p] == signature {
		s.mu.Unlock()
		return
	}
	s.maxHitsSignatures[p] = signature
	s.mu.Unlock()
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sender.SendString(fmt.Sprintf("Max hit: %d", meleeMax), mhUID(mhMeleeNormal))
	sender.SendString(maxHitsSpecialText(meleeSpecialMax, meleeSpecial), mhUID(mhMeleeSpecial))
	sender.SendString(fmt.Sprintf("Max hit: %d", rangedMax), mhUID(mhRangedNormal))
	sender.SendString(maxHitsSpecialText(rangedSpecialMax, rangedSpecial), mhUID(mhRangedSpecial))
	for row := 0; row < maxHitsMagicRows; row++ {
		text := ""
		if row < len(magicRows) {
			text = magicRows[row]
		}
		sender.SendString(text, mhUID(mhMagicRowStart+row))
		sender.SendInterfaceDisplayState(mhUID(mhMagicRowStart+row), row >= len(magicRows))
	}
}

func (s *state) maxHitsOpen(p *game.Player) {
	p.SetAttribute(maxHitsCloseAttr, maxHitsGroup)
	mountWithOptions(p, maxHitsOverlayHost, maxHitsGroup, 1, protocol.WidgetOpenSubOptions{
		PostScripts: []protocol.WidgetScript{{ScriptID: 227, Args: []protocol.ScriptArg{
			protocol.ScriptArgInt(mhUID(mhFrame)),
			protocol.ScriptArgString("Combat max hits"),
		}}},
	})
	s.maxHitsRender(p, true)
}

// MaxHitsInterfacePlugin is the MaxHitsInterface entry.
var MaxHitsInterfacePlugin = plugins.Plugin{
	Name:        "MaxHitsInterface",
	Description: "Adds the ::maxhits command, an interface of live melee, ranged and per-spell max hits for the player's current gear and levels.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.RegisterCustomInterface(buildMaxHitsInterface())
		for _, command := range []string{"maxhits", "maxhit", "mh", "maxrangehit", "mrh", "maxmagehit", "mmh"} {
			api.RegisterCommand(command, func(event *game.CommandEvent) bool {
				shared.maxHitsOpen(event.Player)
				return true
			}, 0, "Show live combat max hits")
		}
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
			if id, ok := attrInt(e.Player.GetAttribute(maxHitsCloseAttr)); ok && id == maxHitsGroup {
				shared.maxHitsRender(e.Player, false)
			}
		})
	},
}
