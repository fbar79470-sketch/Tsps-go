package smalls

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slayer helmet recolours + task boost (Phase 116, closing
// Phase 113 gaps). Gameval ids resolve via CacheDefinitions.

type recolour struct {
	name        string
	suffix      string // gameval suffix, "" for league forms
	league      int    // 1 Oathplate, 2 Radiant
	head        string
	unlock      string
	disassemble bool
}

var recolours = []recolour{
	{name: "Black", suffix: "black", head: "poh_trophydrop_kbd", unlock: "slayer_unlock_helm_black", disassemble: true},
	{name: "Green", suffix: "green", head: "poh_trophydrop_kalphitequeen", unlock: "slayer_unlock_helm_green", disassemble: true},
	{name: "Red", suffix: "red", head: "poh_trophydrop_abyssaldemon", unlock: "slayer_unlock_helm_red", disassemble: true},
	{name: "Purple", suffix: "purple", head: "cata_boss_claw", unlock: "slayer_unlock_helm_purple", disassemble: true},
	{name: "Turquoise", suffix: "turquoise", head: "vorkath_head", unlock: "slayer_unlock_helm_turquoise", disassemble: true},
	{name: "Hydra", suffix: "hydra", head: "poh_alchemical_hydra_head", unlock: "slayer_unlock_helm_hydra", disassemble: true},
	{name: "Twisted", suffix: "twisted", head: "twisted_horns", unlock: "slayer_unlock_helm_twisted", disassemble: true},
	{name: "Araxyte", suffix: "araxyte", head: "poh_araxyte_head", unlock: "slayer_unlock_helm_araxyte", disassemble: true},
	{name: "Hooded", suffix: "hooded", head: "skillcape_slayer_hood", unlock: "slayer_unlock_helm_hooded", disassemble: true},
	{name: "Oathplate", league: 1, head: "league_6_demonic_quill", unlock: "slayer_unlock_helm_league_6", disassemble: true},
	{name: "Tztok", suffix: "jad", disassemble: true},
	{name: "Vampyric", suffix: "verzik", disassemble: true},
	{name: "Tzkal", suffix: "zuk", disassemble: true},
	{name: "Radiant", league: 2, disassemble: false},
}

type helmForm struct{ helm, mask string }

var helmForms = []helmForm{
	{helm: "slayer_helm"},
	{helm: "slayer_helm_i", mask: "nzone_black_mask"},
	{helm: "sw_slayer_helm_i", mask: "sw_black_mask"},
	{helm: "pvpa_slayer_helm_i", mask: "pvpa_black_mask"},
}

func (r *recolour) gameval(form string) string {
	if r.league > 0 {
		return strings.Replace(form, "slayer_helm", "league_6_slayer_helm"+itoa(r.league), 1)
	}
	return form + "_" + r.suffix
}

type helmEntry struct {
	form   helmForm
	colour *recolour
	maskID int
	baseID int
	headID int
}

func objID(name string) int {
	d := cacheDefs()
	if d == nil || name == "" {
		return -1
	}
	id, ok, err := d.GetObjId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

func varbitID(name string) int {
	d := cacheDefs()
	if d == nil {
		return -1
	}
	id, ok, err := d.GetVarbitId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

func varbitSet(p *game.Player, name string) bool {
	id := varbitID(name)
	if id < 0 || p == nil || p.Session == nil {
		return false
	}
	if r, ok := p.Session.(interface{ GetVarbit(int) int }); ok {
		return r.GetVarbit(id) == 1
	}
	return false
}

func (s *shared) helmetTable() (map[int]*helmEntry, map[int]*recolour) {
	if s.helmets != nil {
		return s.helmets, s.helmHeads
	}
	byID := map[int]*helmEntry{}
	heads := map[int]*recolour{}
	for i := range recolours {
		r := &recolours[i]
		if r.head != "" {
			if hid := objID(r.head); hid > 0 {
				heads[hid] = r
			}
		}
	}
	for _, form := range helmForms {
		base := objID(form.helm)
		mask := blackMaskID
		if form.mask != "" {
			mask = objID(form.mask)
		}
		if base <= 0 || mask <= 0 {
			continue
		}
		byID[base] = &helmEntry{form: form, maskID: mask, baseID: base}
		for i := range recolours {
			r := &recolours[i]
			if id := objID(r.gameval(form.helm)); id > 0 {
				headID := -1
				if r.head != "" {
					headID = objID(r.head)
				}
				byID[id] = &helmEntry{form: form, colour: r, maskID: mask, baseID: base, headID: headID}
			}
		}
	}
	s.helmets, s.helmHeads = byID, heads
	return byID, heads
}

func (s *shared) recolourHelm(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	byID, heads := s.helmetTable()
	headOnUsed := heads[e.UsedItemID] != nil
	headID, helmID, helmSlot := e.UsedWithItemID, e.UsedItemID, e.UsedItemSlot
	if headOnUsed {
		headID, helmID, helmSlot = e.UsedItemID, e.UsedWithItemID, e.UsedWithItemSlot
	}
	colour := heads[headID]
	helm := byID[helmID]
	if colour == nil || helm == nil || helm.colour != nil {
		return
	}
	result := objID(colour.gameval(helm.form.helm))
	if result <= 0 {
		return
	}
	e.Handled = true
	p := e.Player
	if colour.unlock != "" && !varbitSet(p, colour.unlock) {
		statement(p, "You must first learn how to do this from a Slayer Master.")
		return
	}
	headName := s.itemNameByID(headID)
	if headName == "" {
		headName = "head"
	}
	if s.api == nil {
		return
	}
	base := helm.baseID
	s.api.SendMultiChatboxPrompt(p, "Combine the "+headName+" with your helm?",
		"Yes", plugins.PromptCallback(func(*game.Player, int, string) {
			inv := p.Inventory()
			if inv == nil || helmSlot < 0 || helmSlot >= len(inv.Items()) ||
				inv.Items()[helmSlot].ID() != helmID || inv.GetAmount(headID) < 1 {
				return
			}
			if cur := byID[inv.Items()[helmSlot].ID()]; cur == nil || cur.baseID != base || cur.colour != nil {
				return
			}
			inv.DeleteNumber(headID, 1)
			setSlotID(p, helmSlot, result)
			s.emitEvent("equipment:changed", map[string]any{"player": p})
			p.SendMessage("You combine the items into a " + s.itemNameByID(result) + ".")
			combineSound(p)
		}),
		"No", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// --- boost ---

func (s *shared) slayerHeadwear(p *game.Player) string {
	name := ""
	if p != nil && p.Equipment() != nil {
		head := p.Equipment().ItemAt(game.HeadSlot)
		if head.ID() > 0 {
			name = strings.ToLower(p.ItemName(head.ID()))
		}
	}
	if !strings.Contains(name, "slayer helmet") && !strings.Contains(name, "black mask") {
		req := &slayer.SlayerHelmetEvent{Player: p}
		s.emitEvent("slayer:helmet", req)
		switch req.Worn {
		case "imbued":
			return "all"
		case "plain":
			return "melee"
		}
		return ""
	}
	if strings.Contains(name, "(i)") {
		return "all"
	}
	return "melee"
}

func (s *shared) boostActive(p *game.Player, style string) bool {
	hw := s.slayerHeadwear(p)
	if hw == "" || (style != "melee" && hw != "all") {
		return false
	}
	if p.GetCombat() == nil {
		return false
	}
	target := p.GetCombat().Target()
	if target == nil || target.AsNPC() == nil {
		return false
	}
	req := &slayer.SlayerTaskEvent{Player: p, NPC: target.AsNPC()}
	s.emitEvent("slayer:on-task", req)
	if !req.OnTask {
		return false
	}
	salve := map[string]any{"player": p, "style": style, "applies": false}
	s.emitEvent("salve:applies", salve)
	if salve["applies"] == true {
		return false
	}
	sup := map[string]any{"player": p, "style": style, "superseded": false}
	s.emitEvent("slayer-helmet:superseded", sup)
	return sup["superseded"] != true
}

func (s *shared) boost(style string) func(*game.Mobile, int) int {
	return func(m *game.Mobile, value int) int {
		p := m.AsPlayer()
		if p == nil || !s.boostActive(p, style) {
			return value
		}
		if style == "melee" {
			return value * 7 / 6
		}
		return value * 23 / 20
	}
}

func (s *shared) rangedDamageBoost(m *game.Mobile, value int) int {
	p := m.AsPlayer()
	if p == nil {
		return value
	}
	// uses-melee-strength weapons take melee boost (upstream
	// WeaponProfiles.usesMeleeStrength; Go seam absent, named
	// in plan — ranged formula already uses strength there).
	if !s.boostActive(p, "ranged") {
		return value
	}
	bonus := map[string]any{"player": p, "numerator": 23}
	s.emitEvent("slayer:imbued-ranged-bonus", bonus)
	num, _ := bonus["numerator"].(int)
	if num <= 0 {
		num = 23
	}
	return value * num / 20
}

var boostOnce sync.Once

func (s *shared) registerBoost() {
	boostOnce.Do(func() {
		game.RegisterMeleeAccuracyModifier(s.boost("melee"))
		game.RegisterMeleeHitModifier(s.boost("melee"))
		game.RegisterRangedAccuracyModifier(s.boost("ranged"))
		game.RegisterRangedHitModifier(s.rangedDamageBoost)
		game.RegisterMagicAccuracyModifier(s.boost("magic"))
		game.RegisterMagicHitModifier(s.boost("magic"))
	})
}

func (s *shared) imbuedActive(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	style, _ := m["style"].(string)
	if p != nil && s.slayerHeadwear(p) == "all" && s.boostActive(p, style) {
		m["active"] = true
	}
}
