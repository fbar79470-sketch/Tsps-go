// Package smalls is the Phase 113 smalls batch
// (PHASE113_PLAN.md): LightSources, OilLights, Darkness,
// Tanning, AlKharidGate, StrayDogs, Gertrude,
// AbyssalTentacle, SlayerHelmet (creation half),
// NeitiznotFaceguard, the Saradomin sword special, plus
// Tyler's fresh Highwayman toll dialogue and Splitbark
// creation (no upstream entries). Data transcribed from
// upstream plugins/ItemIdentifiers.ts; no verbatim imports.
package smalls

import (
	"math/rand"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const coinsID = 995

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
	rand func() float64

	// tanning contexts by player
	tanning map[*game.Player]*tanContext
	// dog followers: npc -> ticks left + player
	dogs map[*game.NPC]*dogFollow
	// tentacle hits awaiting poison roll / degrade
	spent       map[*game.Player]bool
	brokenForms map[int]*brokenFound
	idsByName   map[string]int
	helmets     map[int]*helmEntry
	helmHeads   map[int]*recolour
}

var instance = &shared{
	rand:    rand.Float64,
	tanning: map[*game.Player]*tanContext{},
	dogs:    map[*game.NPC]*dogFollow{},
	spent:   map[*game.Player]bool{},
}

func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// sender is the packet surface smalls needs; sessions that
// lack a method simply skip that send.
type sender interface {
	SendInterface(id int)
	SendInterfaceRemoval()
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendVarbit(id, value int)
}

func send(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func sendVarbit(p *game.Player, id, value int) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(interface{ SendVarbit(int, int) }); ok {
		w.SendVarbit(id, value)
	}
}

func sendInterfaceRemoval(p *game.Player) {
	if p == nil || p.Session == nil {
		return
	}
	if w, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
		w.SendInterfaceRemoval()
	}
}

// setSlotID swaps the item id in an inventory slot, keeping
// amount and meta (upstream setId on the instance).
func setSlotID(p *game.Player, slot, id int) bool {
	inv := p.Inventory()
	if inv == nil || slot < 0 || slot >= len(inv.Items()) {
		return false
	}
	item := inv.Items()[slot]
	if item.ID() < 0 {
		return false
	}
	item.SetID(id)
	inv.SetItem(slot, item)
	inv.RefreshItems()
	return true
}

// findSlot returns the first inventory slot holding id, or -1.
func findSlot(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && item.Amount() > 0 {
			return slot
		}
	}
	return -1
}

func skillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(skill)
}

func statement(p *game.Player, text string) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

type optionAction func(option game.DialogueOption)

func (f optionAction) ExecuteOption(option game.DialogueOption) { f(option) }

// optionMenu shows an OptionDialogue titled title; choose
// receives the 0-based pick.
func optionMenu(p *game.Player, title string, labels []string, choose func(int)) {
	if p == nil || p.GetDialogueManager() == nil || len(labels) == 0 {
		return
	}
	d := game.NewOptionDialogue(0, optionAction(func(option game.DialogueOption) {
		sendInterfaceRemoval(p)
		choose(int(option))
	}), labels...)
	d.SetTitle(title)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(d))
}

// npcChat starts a one-line NPC dialogue then runs next
// (nil next just shows the line).
func npcChat(p *game.Player, npcID int, text string, next func()) {
	if p == nil || p.GetDialogueManager() == nil {
		if next != nil {
			next()
		}
		return
	}
	b := game.NewDialogueChainBuilder().Add(game.NewNpcDialogue(0, npcID, text))
	if next != nil {
		b.Add(game.NewActionDialogue(1, actionFunc(next)))
	}
	p.GetDialogueManager().StartDialogues(b)
}

type actionFunc func()

func (f actionFunc) Execute() { f() }

// questComplete asks quest:is-complete (jewellery precedent).
func (s *shared) questComplete(p *game.Player, key string) bool {
	query := &game.QuestStateRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", query)
	return query.Complete
}

// unnoted is the upstream { noted: false } filter.
func unnoted() *plugins.ItemUseFilter {
	f := false
	return &plugins.ItemUseFilter{Noted: &f}
}

func registerAll(api *plugins.Api) {
	instance.api = api
	instance.emit = api.EmitCustomEvent
}
