package treasuretrails

import (
	"encoding/json"
	"fmt"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// trails/Stash.TreasureTrails.js.

const (
	stashBuiltAttr  = "treasure-trails:stash-built"
	stashStoredAttr = "treasure-trails:stash-stored"
	nailsPerUnit    = 10
	planksPerUnit   = 2
	takeEquippedVB  = 17938
)

var nailIDs = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}
var sawIDs = []int{8794, 9625, 24880}

type stashUnit struct {
	tier     *tier
	step     *step
	location game.Location
	varbit   int
}

func (s *state) stashes() map[int]*stashUnit {
	units := map[int]*stashUnit{}
	for _, t := range memberTiers {
		cat := s.data(t)
		if cat == nil {
			continue
		}
		for _, st := range cat.steps {
			if st.family != "emote" || !st.hasStash {
				continue
			}
			varbit := -1
			if s.defs != nil {
				if def := s.defs.GetObject(st.stashLocID); def != nil {
					varbit = def.TransformVarbit
				}
			}
			units[st.stashLocID] = &stashUnit{tier: t, step: st, location: st.stashLoc, varbit: varbit}
		}
	}
	return units
}

func stashBuilt(p *game.Player) []int {
	switch v := p.GetAttribute(stashBuiltAttr).(type) {
	case []int:
		return v
	case []any:
		var out []int
		for _, entry := range v {
			if n, ok := anyInt(entry); ok {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

func stashStored(p *game.Player) map[string][]int {
	switch v := p.GetAttribute(stashStoredAttr).(type) {
	case map[string][]int:
		return v
	case map[string]any:
		out := map[string][]int{}
		raw, _ := json.Marshal(v)
		_ = json.Unmarshal(raw, &out)
		return out
	}
	return map[string][]int{}
}

func (s *state) stashBuild(p *game.Player, unit *stashUnit) {
	t := unit.tier
	if p.Skills().CurrentLevel(game.SkillConstruction) < t.stashLevel {
		p.SendMessage(fmt.Sprintf("You need a Construction level of %d to build this STASH unit.", t.stashLevel))
		return
	}
	nail := 0
	for _, id := range nailIDs {
		if countID(p, id) >= nailsPerUnit {
			nail = id
			break
		}
	}
	hasSaw := false
	for _, id := range sawIDs {
		if countID(p, id) > 0 {
			hasSaw = true
		}
	}
	extraText := ""
	extraOK := true
	for _, extra := range t.stashExtra {
		extraText += fmt.Sprintf(", %d %s", extra[1], lowerFirst(s.itemName(extra[0])))
		if countID(p, extra[0]) < extra[1] {
			extraOK = false
		}
	}
	if countID(p, hammerID) < 1 || !hasSaw || countID(p, t.stashPlank) < planksPerUnit || nail == 0 || !extraOK {
		p.SendMessage(fmt.Sprintf("You need a hammer, a saw, %d %ss%s and %d nails of one metal to build this STASH unit.",
			planksPerUnit, lowerFirst(s.itemName(t.stashPlank)), extraText, nailsPerUnit))
		return
	}
	p.Inventory().DeleteNumber(t.stashPlank, planksPerUnit)
	for _, extra := range t.stashExtra {
		p.Inventory().DeleteNumber(extra[0], extra[1])
	}
	p.Inventory().DeleteNumber(nail, nailsPerUnit)
	p.Skills().AddExperiences(game.SkillConstruction, t.stashXP)
	anim := 0
	if s.defs != nil {
		if id, ok, err := s.defs.GetSeqId("human_poh_build"); err == nil && ok {
			anim = id
		}
	}
	if anim > 0 {
		p.PerformAnimation(anim, 0)
	}
	p.SetAttribute(stashBuiltAttr, append(stashBuilt(p), unit.step.stashLocID))
	if unit.varbit >= 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(unit.varbit, 1)
		}
	}
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	if text[0] >= 'A' && text[0] <= 'Z' {
		return string(text[0]+32) + text[1:]
	}
	return text
}

const presetText = "Preset items cannot be used for this."

func restrictedItem(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

func (s *state) stashDeposit(p *game.Player, unit *stashUnit) {
	type source struct {
		items     []game.Item
		equipment bool
	}
	sources := []source{{p.Inventory().Items(), false}}
	if snd := senderOf(p); snd != nil && snd.GetVarbit(takeEquippedVB) == 1 {
		sources = append(sources, source{p.Equipment().Items(), true})
	}
	type takenEntry struct {
		equipment bool
		slot      int
		id        int
	}
	var taken []takenEntry
	for _, req := range unit.step.equipment {
		if req.emptySlot >= 0 {
			continue
		}
		fits := func(id int) bool {
			if !req.hasGroup {
				for _, anyID := range req.anyOf {
					if id == anyID {
						return true
					}
				}
				return false
			}
			if s.defs == nil {
				return false
			}
			def := s.defs.GetItem(id)
			if def == nil || def.Params == nil {
				return false
			}
			group, ok := anyInt(def.Params[trailItemGroupParm])
			return ok && group == req.group
		}
		var found *takenEntry
		restrictedOnly := false
		for _, src := range sources {
			for slot, item := range src.items {
				if item.Amount() <= 0 || !fits(item.ID()) {
					continue
				}
				already := false
				for _, entry := range taken {
					if entry.equipment == src.equipment && entry.slot == slot {
						already = true
					}
				}
				if already {
					continue
				}
				if restrictedItem(item) {
					restrictedOnly = true
					continue
				}
				found = &takenEntry{src.equipment, slot, item.ID()}
				break
			}
			if found != nil {
				break
			}
		}
		if found == nil {
			if restrictedOnly {
				p.SendMessage(presetText)
			} else {
				p.SendMessage("You need all the items for this STASH unit's emote clue to store them.")
			}
			return
		}
		taken = append(taken, *found)
	}
	equipmentTouched := false
	var ids []int
	for _, entry := range taken {
		if entry.equipment {
			p.Equipment().DeleteAtSlot(entry.slot, 1, false)
			equipmentTouched = true
		} else {
			p.Inventory().DeleteAtSlot(entry.slot, 1, false)
		}
		ids = append(ids, entry.id)
	}
	p.Inventory().RefreshItems()
	if equipmentTouched {
		p.Equipment().RefreshItems()
		s.emitEvent("equipment:changed", map[string]any{"player": p})
	}
	stored := stashStored(p)
	stored[strconv.Itoa(unit.step.stashLocID)] = ids
	p.SetAttribute(stashStoredAttr, stored)
	p.SendMessage("You store the items in the STASH unit.")
	s.emitEvent("stash:filled", map[string]any{"player": p, "tier": unit.tier.name})
}

func (s *state) stashWithdraw(p *game.Player, unit *stashUnit, items []int) {
	if p.Inventory().GetFreeSlots() < len(items) {
		p.SendMessage("You need more inventory space to take the items out of the STASH unit.")
		return
	}
	for _, id := range items {
		p.Inventory().Adds(id, 1)
	}
	stored := stashStored(p)
	delete(stored, strconv.Itoa(unit.step.stashLocID))
	p.SetAttribute(stashStoredAttr, stored)
	p.SendMessage("You take the items out of the STASH unit.")
}

func (s *state) stashInteract(e *plugins.ObjectInteractionEvent) {
	if e.Handled {
		return
	}
	unit := s.stashes()[e.ObjectID]
	if unit == nil {
		return
	}
	e.Handled = true
	p := e.Player
	built := false
	for _, id := range stashBuilt(p) {
		if id == e.ObjectID {
			built = true
		}
	}
	if !built {
		s.stashBuild(p, unit)
		return
	}
	pin := map[string]any{"player": p, "feature": "stash", "resume": func() {
		retry := *e
		retry.Handled = false
		s.stashInteract(&retry)
	}}
	s.emitEvent("bank-pin:guard", pin)
	if locked, _ := pin["locked"].(bool); locked {
		return
	}
	if items := stashStored(p)[strconv.Itoa(e.ObjectID)]; len(items) > 0 {
		s.stashWithdraw(p, unit, items)
	} else {
		s.stashDeposit(p, unit)
	}
}

func (s *state) stashRestore(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	units := s.stashes()
	for _, locID := range stashBuilt(p) {
		if unit := units[locID]; unit != nil && unit.varbit >= 0 {
			snd.SendVarbit(unit.varbit, 1)
		}
	}
}

func (s *state) stashesEvent(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := m["list"].([]any)
	for _, unit := range s.stashes() {
		list = append(list, map[string]any{"tier": unit.tier.name,
			"location": map[string]any{"x": unit.location.X, "y": unit.location.Y, "z": unit.location.Z}})
	}
	m["list"] = list
}
