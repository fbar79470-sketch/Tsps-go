package museum

// Curator Haig Halen's salvaging relics, ported from
// upstream world/museum/SalvagingRelics.Museum.js: the
// eight Sailing salvaging relics inspect beside their
// examine text, and hand in to Haig for 1 Kudos and an
// antique lamp the first time (8 Kudos in all), or 5,000
// coins once that relic is claimed. Each relic's claimed
// flag is its own bit of salvaging_rare_all_claimed.
//
// Relic, lamp and varbit ids resolve through the cache
// seam from their gameval stems; without it the relics
// fail closed. The hand-in plays the relic's section of
// Haig's transcript, rebuilt per relic as upstream does,
// which needs the transcript seam.

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const salvagingAttr = "museum:salvaging-relics"

// Relic names as the cache has them, for the Inspect
// hooks, in the table's order.
var relicNames = []string{
	"Rusty locket", "Mouldy block", "Dull knife", "Broken compass",
	"Rusty coin", "Broken sextant", "Mouldy doll", "Smashed mirror",
}

// Gameval stem of each relic (obj salvaging_rare_<stem>,
// varbit salvaging_rare_<stem>_claimed) and its lamp: the
// locket, mouldy block and dull knife give the small lamp
// (5,000 xp), the compass, coin and sextant the medium
// (10,000 xp), the doll and mirror the large (15,000 xp).
var relicTable = [][2]string{
	{"rusty_locket", "salvaging_rare_lamp_small"},
	{"mouldy_block", "salvaging_rare_lamp_small"},
	{"dull_knife", "salvaging_rare_lamp_small"},
	{"broken_compass", "salvaging_rare_lamp_med"},
	{"rusty_coin", "salvaging_rare_lamp_med"},
	{"broken_sextant", "salvaging_rare_lamp_med"},
	{"mouldy_doll", "salvaging_rare_lamp_large"},
	{"smashed_mirror", "salvaging_rare_lamp_large"},
}

type relic struct {
	itemID  int
	lampID  int
	bit     int
	name    string // lower-cased cache name, for the menu prompt
	variant string
}

type salvagingIDs struct {
	curator    int
	allClaimed int
	relics     []*relic
	byItem     map[int]*relic
}

func (s *state) resolveSalvagingIDs() *salvagingIDs {
	if s.salvagingIDs != nil {
		return s.salvagingIDs
	}
	if s.defs == nil {
		return nil
	}
	lookup := func(fn func(string) (int, bool, error), name string) (int, bool) {
		id, ok, err := fn(name)
		return id, ok && err == nil
	}
	allClaimed, ok := lookup(s.defs.GetVarbitId, "salvaging_rare_all_claimed")
	if !ok {
		return nil
	}
	allClaimedType := s.defs.GetVarbit(allClaimed)
	if allClaimedType == nil {
		return nil
	}
	ids := &salvagingIDs{allClaimed: allClaimed, byItem: map[int]*relic{}}
	if ids.curator, ok = lookup(s.defs.GetNpcId, "curator"); !ok {
		ids.curator = haigNPCID
	}
	for _, entry := range relicTable {
		stem, lamp := entry[0], entry[1]
		itemID, found := lookup(s.defs.GetObjId, "salvaging_rare_"+stem)
		if !found {
			return nil
		}
		lampID, found := lookup(s.defs.GetObjId, lamp)
		if !found {
			return nil
		}
		claimedVarbit, found := lookup(s.defs.GetVarbitId, "salvaging_rare_"+stem+"_claimed")
		if !found {
			return nil
		}
		claimedType := s.defs.GetVarbit(claimedVarbit)
		if claimedType == nil {
			return nil
		}
		name := strings.ReplaceAll(stem, "_", " ")
		if item := s.defs.GetItem(itemID); item != nil && item.Name != "" {
			name = strings.ToLower(item.Name)
		}
		r := &relic{
			itemID: itemID,
			lampID: lampID,
			// Its bit in salvaging_rare_all_claimed, which
			// covers every relic's flag.
			bit:     1 << (claimedType.StartBit - allClaimedType.StartBit),
			name:    name,
			variant: "turning-in-shipwreck-salvaging-relics-" + strings.ReplaceAll(stem, "_", "-"),
		}
		ids.relics = append(ids.relics, r)
		ids.byItem[itemID] = r
	}
	s.salvagingIDs = ids
	return ids
}

func (s *state) curatorID() int {
	if ids := s.resolveSalvagingIDs(); ids != nil {
		return ids.curator
	}
	return haigNPCID
}

func (s *state) claimedOf(p *game.Player) int {
	return attrInt(p.GetAttribute(salvagingAttr))
}

func (s *state) relicClaimed(p *game.Player, r *relic) bool {
	return s.claimedOf(p)&r.bit != 0
}

func (s *state) carriedRelic(p *game.Player) *relic {
	ids := s.resolveSalvagingIDs()
	if ids == nil {
		return nil
	}
	for _, r := range ids.relics {
		if hasItem(p, r.itemID) {
			return r
		}
	}
	return nil
}

func (s *state) registerSalvaging(api *plugins.Api) {
	for _, name := range relicNames {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Inspect": func(event *plugins.PluginItemActionEvent) bool {
				return s.inspectRelic(event.Player, event.ItemID)
			},
		}, nil)
	}
	noted := false
	api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
		ids := s.resolveSalvagingIDs()
		if ids == nil || event.NpcID != ids.curator {
			return
		}
		r := ids.byItem[event.ItemID]
		if r == nil {
			return
		}
		if s.startHandIn(event.Player, r, event.Target) {
			event.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
		if event.NpcID != s.curatorID() ||
			event.Text != "If the player has a salvaging relic on them:" {
			return nil
		}
		answer := s.carriedRelic(event.Player) != nil
		return &answer
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		event, ok := payload.(*game.NpcDialogueChoiceEvent)
		if !ok || event == nil || event.NPCID != s.curatorID() ||
			event.Option != "I found a strange relic while salvaging..." {
			return
		}
		// With several relics carried, Talk-to shows the
		// first of them in item order, as upstream.
		if r := s.carriedRelic(event.Player); r != nil &&
			s.startHandIn(event.Player, r, event.NPC) {
			event.End = true
		}
	})
	api.OnCustomEvent("npc-dialogue:action", s.relicMessage)
}

func (s *state) inspectRelic(p *game.Player, itemID int) bool {
	ids := s.resolveSalvagingIDs()
	if ids == nil || ids.byItem[itemID] == nil {
		return false
	}
	examine := ""
	if item := s.defs.GetItem(itemID); item != nil && item.Examine != nil {
		examine = *item.Examine
	}
	text := examine + " You get the feeling that an item this old belongs in a museum."
	builder := game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(builder)
	}
	return true
}

func findRelicOption(steps []definition.DialogueStep) *definition.DialogueOptionStep {
	for i := range steps {
		for j := range steps[i].Options {
			if steps[i].Options[j].Text == "I found a strange relic while salvaging..." {
				return &steps[i].Options[j]
			}
		}
		if nested := findRelicOption(steps[i].Steps); nested != nil {
			return nested
		}
	}
	return nil
}

var tradePromptPattern = regexp.MustCompile(`^Trade the .+? in for`)

// handInSteps rebuilds the relic section's steps for this
// player: the opening line and "You show" box, then the
// first-time offer and menu, or the repeat offer and menu
// once the relic is claimed. The transcript record is
// never mutated; the rebuilt menu is a copy.
func handInSteps(raw []definition.DialogueStep, r *relic, claimed bool) []definition.DialogueStep {
	option := findRelicOption(raw)
	if option == nil {
		return nil
	}
	steps := option.Steps
	var conditions, choices []int
	for i, step := range steps {
		switch step.Type {
		case "condition":
			conditions = append(conditions, i)
		case "choice":
			choices = append(choices, i)
		}
	}
	if len(conditions) != 2 || len(choices) != 2 {
		return nil
	}
	opening := steps[:conditions[0]]
	keep := []definition.DialogueStep{{Type: "end"}}
	for _, entry := range steps[choices[0]].Options {
		if entry.Text == "No." {
			keep = entry.Steps
		}
	}
	condition, choice := steps[conditions[0]], steps[choices[0]]
	if claimed {
		condition, choice = steps[conditions[1]], steps[choices[1]]
	}
	menu := choice
	menu.Prompt = tradePromptPattern.ReplaceAllString(
		menu.Prompt, "Trade the "+r.name+" in for")
	menu.Options = make([]definition.DialogueOptionStep, len(choice.Options))
	for i, entry := range choice.Options {
		menu.Options[i] = entry
		if entry.Text == "No." {
			menu.Options[i].Steps = keep
		}
	}
	out := make([]definition.DialogueStep, 0, len(opening)+len(condition.Steps)+1)
	out = append(out, opening...)
	out = append(out, condition.Steps...)
	out = append(out, menu)
	return out
}

// startHandIn plays the relic's section; false when it
// can't be built, and the click falls through.
func (s *state) startHandIn(p *game.Player, r *relic, npc *game.NPC) bool {
	claimed := s.relicClaimed(p, r)
	s.handingIn[p] = r
	started := s.startTranscriptSelect(p, s.curatorID(), npc,
		"Curator Haig Halen", r.variant,
		func(raw []definition.DialogueStep) []definition.DialogueStep {
			return handInSteps(raw, r, claimed)
		})
	if !started {
		delete(s.handingIn, p)
	}
	return started
}

// tradeRelic takes the relic and pays for it: a claimed
// flag, 1 Kudos and its lamp, or 5,000 coins.
func (s *state) tradeRelic(p *game.Player, r *relic, forLamp bool) bool {
	if !hasItem(p, r.itemID) {
		return false
	}
	p.Inventory().DeleteNumber(r.itemID, 1)
	p.Inventory().RefreshItems()
	if forLamp {
		claimed := s.claimedOf(p) | r.bit
		p.SetAttribute(salvagingAttr, claimed)
		if ids := s.resolveSalvagingIDs(); ids != nil {
			if sender := senderOf(p); sender != nil {
				sender.SendVarbit(ids.allClaimed, claimed)
			}
		}
		s.awardKudos(p, 1, "salvaging-relic:"+itoa(r.itemID))
		giveItem(p, r.lampID, 1)
	} else {
		giveItem(p, coinsID, 5000)
	}
	return true
}

// relicMessage: "You show ..." and "You hand ..." are
// object boxes beside the relic.
func (s *state) relicMessage(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.NPCID != s.curatorID() || event.Kind != "message" {
		return
	}
	r := s.handingIn[event.Player]
	if r == nil || (!strings.HasPrefix(event.Text, "You show the ") &&
		!strings.HasPrefix(event.Text, "You hand Curator Haig Halen the ")) {
		return
	}
	event.Handled = true
	if strings.HasPrefix(event.Text, "You hand Curator Haig Halen the ") {
		delete(s.handingIn, event.Player)
		// A relic dropped or banked while the menu was
		// open: nothing to hand over.
		if !s.tradeRelic(event.Player, r,
			!s.relicClaimed(event.Player, r) && strings.Contains(event.Text, "lamp")) {
			event.End = true
			return
		}
	}
	event.Box = &game.NpcDialogueBox{Items: []int{r.itemID}}
}

func (s *state) salvagingOnLogin(p *game.Player) {
	if ids := s.resolveSalvagingIDs(); ids != nil {
		if sender := senderOf(p); sender != nil {
			sender.SendVarbit(ids.allClaimed, s.claimedOf(p))
		}
	}
}
