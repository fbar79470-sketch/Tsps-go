// Stronghold of Security completion (Phase 97,
// PHASE97_PLAN.md): question doors, reward rooms and the
// skull sceptre, on Phase 95's Travel. Transcribed from
// strongholdofsecurity/{Doors,Rewards,Sceptre,Data,
// Dialogues} + stronghold-of-security.json tables below;
// questions in stronghold_questions.go. No verbatim import.
//
// Gaps: door chathead anim 4281 has no Go NpcDialogue
// expression seam (head/name/text faithful); partner-door
// lookup needs the registry/name seams installed by
// cmd/server — without them doors pass unasked (never stuck).
package shortcuts

import (
	"fmt"
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- transcribed floor/reward/boots tables ---

type sosReward struct {
	name, option, emote string
	// emoteName is the Emotes varbit name (Phase 218:
	// claims emit emotes:unlock with it, so the unlock
	// is recorded, not just the raw varbit sent).
	emoteName, opening         string
	coins, emoteVarbit, jingle int
	restore                    bool
}

var sosRewards = []sosReward{
	{"Gift of Peace", "Open", "Flap", "sos_emote_flap", "The box hinges creak and appear to be forming audible words....", 2000, 2309, 157, false},
	{"Grain of Plenty", "Search", "Slap Head", "sos_emote_doh", "The grain shifts in the sack, sighing audible words....", 3000, 2310, 179, false},
	{"Box of Health", "Open", "Idea", "sos_emote_idea", "The box hinges creak and appear to be forming audible words....", 5000, 2311, 177, true},
	{"Cradle of Life", "Search", "Stamp Foot", "sos_emote_stamp", "", 0, 2312, 158, false},
}

var sosDoorNames = []string{"Gate of War", "Rickety door", "Oozing barrier", "Portal of Death"}
var sosDoorHeads = []int{2494, 2495, 2496, 2497}
var sosDoorSpeakers = []string{"Gate of War", "Rickety Door", "Oozing barrier", "Portal of Death"}

var sosBoots = []struct {
	item int
	name string
}{{9005, "Fancy boots"}, {9006, "Fighting boots"}, {28672, "Fancier boots"}}

const (
	attrLastAnswered = "sos.last-answered-door"
	attrSpent        = "stronghold-of-security:sceptre-charges-spent"
	attrImbued       = "stronghold-of-security:sceptre-imbued"

	sosBusyVarbit   = 12393
	sosDragAnim     = 4282
	sosAppearAnim   = 4283
	sosDoorSound    = 2858
	sosChestSound   = 1247
	sosCradleSound  = 1246
	sosPairRange    = 4
	sosBootsMode    = 23
	coinsID         = 995
	chiselID        = 1755
	sceptreID       = 9013
	sceptreImbuedID = 21276
	fragmentsID     = 25139
	imbuedVarbit    = 5638
	sceptreWildMax  = 20
)

// Registry seams for partner-door lookup (ladders precedent),
// installed by cmd/server; nil reads no partner.
var (
	objectsAtTile func(game.Location) []plugins.GameObject
	objectName    func(id int) string
)

// SetObjectsAtTile installs the map-object lookup.
func SetObjectsAtTile(fn func(game.Location) []plugins.GameObject) { objectsAtTile = fn }

// SetObjectName installs the object-definition name resolver.
func SetObjectName(fn func(id int) string) { objectName = fn }

func sosClaimSet(p *game.Player) map[int]bool {
	out := map[int]bool{}
	for i := range sosFloors {
		if sosClaimed(p, i) {
			out[i] = true
		}
	}
	return out
}

func sosComplete(p *game.Player) bool { return len(sosClaimSet(p)) == len(sosFloors) }

// sosUnlockEmote218 emits emotes:unlock for a claimed
// floor (Phase 218 producer; the Emotes answerer records
// it and sends the named varbit).
func (s *shared) sosUnlockEmote218(p *game.Player, floor int) {
	if s == nil || s.api == nil || p == nil ||
		floor < 0 || floor >= len(sosRewards) {
		return
	}
	s.api.EmitCustomEvent("emotes:unlock", map[string]any{
		"player": p, "varbit": sosRewards[floor].emoteName,
		"unlocked": false,
	})
}

func sosClaim(p *game.Player, floor int) {
	if !sosClaimed(p, floor) {
		bump252(p, sosClaimsAttr252)
	}
	set := sosClaimSet(p)
	set[floor] = true
	list := make([]int, 0, len(set))
	for i := range sosFloors {
		if set[i] {
			list = append(list, i)
		}
	}
	p.SetAttribute(attrClaimed, list)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(sosRewards[floor].emoteVarbit, 1)
	}
}

func (s *shared) sosLogin(e *plugins.PlayerLoginEvent) {
	if e == nil || e.Player == nil {
		return
	}
	p := e.Player
	if snd := senderOf(p); snd != nil {
		for i := range sosFloors {
			if sosClaimed(p, i) {
				snd.SendVarbit(sosRewards[i].emoteVarbit, 1)
				s.sosUnlockEmote218(p, i)
			}
		}
		if p.GetAttribute(attrImbued) == true {
			snd.SendVarbit(imbuedVarbit, 1)
		}
	}
}

// --- Doors ---

var sosSide = [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

func sosAcross(door plugins.GameObject) game.Location {
	at := door.Location()
	d := sosSide[door.Face()&3]
	return loc(at.X+d[0], at.Y+d[1], at.Z)
}

func sosPassage(door plugins.GameObject, from game.Location) game.Location {
	if from == door.Location() {
		return sosAcross(door)
	}
	return door.Location()
}

func manhattan(a, b game.Location) int { return abs(a.X-b.X) + abs(a.Y-b.Y) }

func sosPartner(door plugins.GameObject, name string) plugins.GameObject {
	if objectsAtTile == nil || objectName == nil {
		return nil
	}
	at := door.Location()
	d := sosSide[door.Face()&3]
	var best plugins.GameObject
	for step := -sosPairRange; step <= sosPairRange; step++ {
		if step == 0 {
			continue
		}
		for _, obj := range objectsAtTile(loc(at.X+d[0]*step, at.Y+d[1]*step, at.Z)) {
			if obj.Type() != 0 || (obj.Face()&1) != (door.Face()&1) || objectName(obj.ID()) != name {
				continue
			}
			if best == nil || manhattan(obj.Location(), at) < manhattan(best.Location(), at) {
				best = obj
			}
		}
	}
	return best
}

func sosLeavesGap(door plugins.GameObject, name string, from, to game.Location) bool {
	partner := sosPartner(door, name)
	return partner != nil && manhattan(to, partner.Location()) > manhattan(from, partner.Location())
}

func (s *shared) sosPass(p *game.Player, to game.Location, immediate bool) {
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(sosBusyVarbit, 1)
	}
	p.PerformAnimation(sosDragAnim, 0)
	game.SendSoundEffect(p, sosDoorSound, 1, 0, 0)
	if immediate {
		moveTo(p, to)
		s.later(1, func() { s.sosPassDone(p) })
		return
	}
	s.later(1, func() {
		moveTo(p, to)
		s.later(1, func() { s.sosPassDone(p) })
	})
}

func (s *shared) sosPassDone(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(sosBusyVarbit, 0)
	}
	p.PerformAnimation(sosAppearAnim, 0)
	if q := p.MovementQueue(); q != nil {
		q.SetBlockMovement(false)
	}
}

func sosDoorSay(floor int, index int, text string) *game.NpcDialogue {
	return game.NewNpcDialogue(index, sosDoorHeads[floor], text).WithSpeakerName(sosDoorSpeakers[floor])
}

func (s *shared) sosAsk(p *game.Player, floor int, door plugins.GameObject, to game.Location) {
	q := sosQuestions[rand.Intn(len(sosQuestions))]
	chain := game.NewDialogueChainBuilder()
	chain.Add(sosDoorSay(floor, 0, "To pass you must answer me this: "+q.question))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		pairs := make([]any, 0, len(q.options)*2)
		for _, opt := range q.options {
			opt := opt
			pairs = append(pairs, opt.text, plugins.PromptCallback(func(*game.Player, int, string) {
				at := door.Location()
				p.SetAttribute(attrLastAnswered, fmt.Sprintf("%d,%d,%d", at.X, at.Y, at.Z))
				p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
					Add(sosDoorSay(floor, 0, opt.response)).
					Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
						if snd := senderOf(p); snd != nil {
							snd.SendInterfaceRemoval()
						}
						s.sosPass(p, to, true)
					}))))
			}))
		}
		s.api.SendMultiChatboxPrompt(p, "Select an option", pairs...)
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *shared) sosDoorOpen(e *plugins.ObjectInteractionEvent) bool {
	if e.Player == nil || e.Object == nil || e.Definition == nil {
		return false
	}
	name := e.Definition.Name()
	floor := -1
	for i, n := range sosDoorNames {
		if n == name {
			floor = i
		}
	}
	if floor < 0 {
		return false
	}
	p := e.Player
	from := p.Location()
	to := sosPassage(e.Object, from)
	at := e.Object.Location()
	answered := p.GetAttribute(attrLastAnswered) == fmt.Sprintf("%d,%d,%d", at.X, at.Y, at.Z)
	if !answered && !sosComplete(p) && sosLeavesGap(e.Object, name, from, to) {
		s.sosAsk(p, floor, e.Object, to)
	} else {
		s.sosPass(p, to, false)
	}
	return true
}

// --- Rewards ---

func sosRestoreAll(p *game.Player) {
	skills := p.Skills()
	if skills == nil {
		return
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		if max := skills.MaxLevel(skill); skills.CurrentLevel(skill) < max {
			skills.SetCurrentLevels(skill, max)
		}
	}
	p.SendMessage("You feel refreshed and renewed.")
}

func sendJingle(p *game.Player, id int) {
	if snd, ok := p.Session.(game.JingleSender); ok {
		snd.SendJingle(id, 0)
	}
}

func (s *shared) sosOpenChest(p *game.Player, floor int) bool {
	reward := sosRewards[floor]
	if sosClaimed(p, floor) {
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, "You have already claimed your reward from this level.")).
			Add(game.NewEndDialogue(1)))
		return true
	}
	game.SendSoundEffect(p, sosChestSound, 1, 0, 0)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, reward.opening))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		if sosClaimed(p, floor) {
			p.GetDialogueManager().Advance()
			return
		}
		inv := p.Inventory()
		room := inv != nil && inv.GetAddableAmount(game.NewItem(coinsID, reward.coins)) >= reward.coins
		if !room {
			p.SendMessage("You don't have enough inventory space.")
			p.GetDialogueManager().Reset()
			if snd := senderOf(p); snd != nil {
				snd.SendInterfaceRemoval()
			}
			return
		}
		sosClaim(p, floor)
		s.sosUnlockEmote218(p, floor)
		if reward.restore {
			sosRestoreAll(p)
		}
		inv.Adds(coinsID, reward.coins)
		sendJingle(p, reward.jingle)
		p.GetDialogueManager().Advance()
	})))
	chain.Add(game.NewStatementDialogue(2, fmt.Sprintf("...congratulations adventurer, you have been deemed worthy of this reward. You have also unlocked the %s emote!", reward.emote)))
	chain.Add(game.NewEndDialogue(3))
	p.GetDialogueManager().StartDialogues(chain)
	return true
}

func (s *shared) sosClaimBoots(p *game.Player, floor, itemID int) {
	name := ""
	for _, b := range sosBoots {
		if b.item == itemID {
			name = b.name
		}
	}
	if name == "" || p.Inventory() == nil {
		return
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	first := !sosClaimed(p, floor)
	if first {
		sosClaim(p, floor)
		s.sosUnlockEmote218(p, floor)
	}
	p.Inventory().Adds(itemID, 1)
	sendJingle(p, sosRewards[floor].jingle)
	text := "You claim your prize: " + name
	if first {
		text += fmt.Sprintf("<br>You have unlocked the '%s' emote.", sosRewards[floor].emote)
	}
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text)).Add(game.NewEndDialogue(1)))
}

func (s *shared) sosSearchCradle(p *game.Player, floor int) bool {
	game.SendSoundEffect(p, sosCradleSound, 1, 0, 0)
	fancy, fighting, fancier := sosBoots[0].item, sosBoots[1].item, sosBoots[2].item
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, "As your hand touches the cradle, you hear a voice in your head of a million dead adventurers..."))
	chain.Add(game.NewStatementDialogue(1, "... welcome adventurer... you have learnt the value of securing your account, and may claim your prize..."))
	chain.Add(game.NewDoubleItemStatementDialogue(2, fancy, fighting, "You may claim these boots. They protect your feet<br>equally, but they look very different."))
	chain.Add(game.NewDoubleItemStatementDialogue(3, fighting, fancier, "You can return here for more boots at any time, or to<br>get replacements if you lose them."))
	chain.Add(game.NewActionDialogue(4, game.DialogueActionFunc(func() {
		free := 0
		if p.Inventory() != nil {
			free = p.Inventory().GetFreeSlots()
		}
		last := 1
		menu := game.NewCreationMenu("Select the boots you want.",
			[]int{fancy, fighting, fancier},
			func(itemID, amount int) { s.sosClaimBoots(p, floor, itemID) },
			game.CreationMenuOptions{Mode: sosBootsMode, MaxAmount: &free, LastAmount: &last})
		if sender, ok := p.Session.(game.CreationMenuSender); ok {
			lastItem, hasLast := p.CreationMenuLastItem()
			sender.SendCreationMenu(menu, p.ItemName, lastItem, hasLast)
		}
	})))
	p.GetDialogueManager().StartDialogues(chain)
	return true
}

func (s *shared) sosRewardOpen(e *plugins.ObjectInteractionEvent) bool {
	if e.Player == nil || e.Definition == nil {
		return false
	}
	for i, r := range sosRewards {
		if r.name == e.Definition.Name() {
			if r.coins == 0 {
				return s.sosSearchCradle(e.Player, i)
			}
			return s.sosOpenChest(e.Player, i)
		}
	}
	return false
}

// --- Skull sceptre ---

var sceptrePieces = map[int]int{9007: 3, 9008: 5, 9010: 3, 9011: 3} // right/left/top/bottom
var sceptreNames = map[int]string{
	9007: "Right skull half", 9008: "Left skull half", 9009: "Strange skull",
	9010: "Top of sceptre", 9011: "Bottom of sceptre", 9012: "Runed sceptre",
	9013: "Skull sceptre",
}

type sceptreCombine struct {
	a, b, result int
	message      string
}

var sceptreCombines = []sceptreCombine{
	{9007, 9008, 9009, "The two halves of the skull fit perfectly, they appear to have a fixing point, perhaps they are to be mounted on something?"},
	{9010, 9011, 9012, "The two halves of the sceptre fit perfectly. It appears to be designed to have something on top."},
	{9009, 9012, 9013, "The skull fits perfectly atop the sceptre. You feel there is great magical power at work here, and that the sceptre has {charges} charges."},
}

func (s *shared) diaryTiers(p *game.Player) int {
	n := 0
	for _, tier := range []string{"easy", "medium", "hard", "elite"} {
		request := map[string]any{"player": p, "diary": "varrock", "tier": tier, "complete": false}
		if s.api != nil {
			s.api.EmitCustomEvent("diary:is-complete", request)
		}
		if request["complete"] == true {
			n++
		}
	}
	return n
}

func (s *shared) sceptreMax(p *game.Player) int { return 10 + 4*s.diaryTiers(p) }

func attrInt(p *game.Player, key string) int {
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

func (s *shared) sceptreCharges(p *game.Player) int {
	if c := s.sceptreMax(p) - attrInt(p, attrSpent); c > 0 {
		return c
	}
	return 0
}

func (s *shared) setSceptreCharges(p *game.Player, value int) {
	spent := s.sceptreMax(p) - value
	if spent < 0 {
		spent = 0
	}
	p.SetAttribute(attrSpent, spent)
}

func sceptreImbued(p *game.Player) bool { return p.GetAttribute(attrImbued) == true }

func (s *shared) sendSceptreCharges(p *game.Player) {
	p.SendMessage(fmt.Sprintf("<col=7f00ff>Your Skull Sceptre has %d charges left.</col>", s.sceptreCharges(p)))
}

func itemBox(p *game.Player, itemID int, text string) {
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, text)).Add(game.NewEndDialogue(1)))
}

func sceptreParts(id int) []int {
	for _, c := range sceptreCombines {
		if c.result == id {
			return append(sceptreParts(c.a), sceptreParts(c.b)...)
		}
	}
	return []int{id}
}

func (s *shared) pieceValue(p *game.Player, id int) int {
	sum := 0
	for _, part := range sceptreParts(id) {
		sum += sceptrePieces[part] + s.diaryTiers(p)
	}
	return sum
}

func (s *shared) sceptreCombineUse(e *plugins.PluginItemOnItemEvent) {
	if e.Player == nil || e.Handled {
		return
	}
	for _, c := range sceptreCombines {
		if !((e.UsedItemID == c.a && e.UsedWithItemID == c.b) || (e.UsedItemID == c.b && e.UsedWithItemID == c.a)) {
			continue
		}
		e.Handled = true
		p, inv := e.Player, e.Player.Inventory()
		if inv == nil {
			return
		}
		inv.DeleteAtSlot(e.UsedItemSlot, 1, true)
		inv.DeleteAtSlot(e.UsedWithItemSlot, 1, true)
		if c.result == sceptreID {
			s.setSceptreCharges(p, s.sceptreMax(p))
			id := sceptreID
			if sceptreImbued(p) {
				id = sceptreImbuedID
			}
			inv.Adds(id, 1)
			itemBox(p, id, strings.Replace(c.message, "{charges}", fmt.Sprint(s.sceptreCharges(p)), 1))
			return
		}
		inv.Adds(c.result, 1)
		itemBox(p, c.result, c.message)
		return
	}
}

func (s *shared) sceptreCrumble(p *game.Player, worn bool, slot int) {
	if worn {
		if eq := p.Equipment(); eq != nil && eq.ItemAt(game.WeaponSlot).ID() == sceptreID {
			eq.Set(game.WeaponSlot, game.NewItem(-1, 0))
		}
	} else if inv := p.Inventory(); inv != nil {
		held := slot
		if held < 0 || inv.ItemAt(held).ID() != sceptreID {
			held = inv.GetSlotForItemID(sceptreID)
		}
		if held < 0 {
			return
		}
		inv.DeleteAtSlot(held, 1, true)
	}
	s.setSceptreCharges(p, s.sceptreMax(p))
	p.SendMessage("Your Skull Sceptre crumbles to dust.")
}

func (s *shared) sceptreInvoke(e *plugins.PluginItemActionEvent) {
	if e.Player == nil || e.Handled || (e.ItemID != sceptreID && e.ItemID != sceptreImbuedID) {
		return
	}
	p := e.Player
	if e.Option == "Divine" {
		e.Handled = true
		s.sendSceptreCharges(p)
		return
	}
	if e.Option != "Invoke" {
		return
	}
	e.Handled = true
	if s.sceptreCharges(p) == 0 {
		p.SendMessage("Your Skull Sceptre has no charges left.")
		return
	}
	if !game.CheckTeleportReqs(p, sosSurface, sceptreWildMax, "") {
		return
	}
	worn := e.InterfaceID == game.EquipmentInventoryInterfaceID
	slot, imbued := e.Slot, e.ItemID == sceptreImbuedID
	game.ConfirmTeleport(p, sosSurface, func(*game.Item) {
		game.Teleport(p, sosSurface, game.TeleportTypeNormal, func() {
			s.setSceptreCharges(p, s.sceptreCharges(p)-1)
			if !imbued && s.sceptreCharges(p) == 0 {
				s.sceptreCrumble(p, worn, slot)
			} else {
				s.sendSceptreCharges(p)
			}
			if s.api != nil {
				s.api.EmitCustomEvent("diary:task", map[string]any{
					"player": p, "diary": "varrock",
					"task": "teleport-to-barbarian-village-with-a-skull-scept",
				})
			}
		}, nil)
	}, sceptreWildMax, game.TeleportConfirmOptions{Item: e.ItemID})
}

func (s *shared) sceptreRecharge(p *game.Player, worth int, use func(added int) int) {
	room := s.sceptreMax(p) - s.sceptreCharges(p)
	if room <= 0 {
		p.SendMessage("Your Skull Sceptre is already fully charged.")
		return
	}
	added := worth
	if added > room {
		added = room
	}
	s.setSceptreCharges(p, s.sceptreCharges(p)+use(added))
	s.sendSceptreCharges(p)
}

func (s *shared) sceptreItemOnItem(e *plugins.PluginItemOnItemEvent) {
	if e.Player == nil || e.Handled {
		return
	}
	p, inv := e.Player, e.Player.Inventory()
	if inv == nil {
		return
	}
	otherID, otherSlot := e.UsedWithItemID, e.UsedWithItemSlot
	// Chisel breaks pieces/combined (not imbued sceptre).
	if e.UsedItemID == chiselID || e.UsedWithItemID == chiselID {
		id, slot := e.UsedWithItemID, e.UsedWithItemSlot
		if e.UsedWithItemID == chiselID {
			id, slot = e.UsedItemID, e.UsedItemSlot
		}
		if _, ok := sceptreNames[id]; !ok {
			return
		}
		e.Handled = true
		fragments := s.pieceValue(p, id)
		inv.DeleteAtSlot(slot, 1, true)
		inv.Adds(fragmentsID, fragments)
		p.SendMessage(fmt.Sprintf("You chisel the %s into %d bone fragments.", strings.ToLower(sceptreNames[id]), fragments))
		return
	}
	// Recharge imbued sceptre with a piece or fragments.
	if e.UsedItemID != sceptreImbuedID && e.UsedWithItemID != sceptreImbuedID {
		return
	}
	if e.UsedItemID == sceptreImbuedID {
		otherID, otherSlot = e.UsedWithItemID, e.UsedWithItemSlot
	} else {
		otherID, otherSlot = e.UsedItemID, e.UsedItemSlot
	}
	if _, isPiece := sceptrePieces[otherID]; isPiece {
		e.Handled = true
		s.sceptreRecharge(p, s.pieceValue(p, otherID), func(added int) int {
			inv.DeleteAtSlot(otherSlot, 1, true)
			return added
		})
	} else if otherID == fragmentsID {
		e.Handled = true
		s.sceptreRecharge(p, inv.GetAmount(fragmentsID), func(added int) int {
			inv.Delete(fragmentsID, added)
			return added
		})
	}
}

// --- Solztun imbue ---

func hasItem(p *game.Player, id int) bool {
	return (p.Inventory() != nil && p.Inventory().Contains(id)) ||
		(p.Equipment() != nil && p.Equipment().Contains(id))
}

func carriesBoots(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if hasItem(p, id) {
			return true
		}
	}
	return false
}

func banksBoots(p *game.Player, ids []int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			for _, id := range ids {
				if bank.Contains(id) {
					return true
				}
			}
		}
	}
	return false
}

func (s *shared) solztunCondition(ev *plugins.NpcDialogueConditionEvent) *bool {
	if ev == nil || ev.Player == nil || ev.Definition == nil || ev.Definition.Name() != "Solztun" {
		return nil
	}
	p := ev.Player
	fancyFighting := []int{9005, 9006}
	all := []int{9005, 9006, 28672}
	var answer bool
	switch ev.StepID {
	case "KfXhQ0":
		answer = hasItem(p, sceptreID) && carriesBoots(p, all)
	case "VxmOO-":
		answer = carriesBoots(p, fancyFighting)
	case "VjwWD6", "ZJg2oD", "RT1Gi_":
		answer = false
	case "Z90S7u", "n1blRS", "Wrp_jR":
		answer = true
	case "kXhUXq":
		answer = hasItem(p, 9005)
	case "DM2B8U":
		answer = hasItem(p, 9006)
	case "P09MTz":
		answer = hasItem(p, 28672)
	case "rctGRz":
		answer = carriesBoots(p, fancyFighting) || banksBoots(p, fancyFighting)
	case "Jvhok1":
		answer = !(carriesBoots(p, fancyFighting) || banksBoots(p, fancyFighting))
	default:
		return nil
	}
	return &answer
}

func (s *shared) imbueSceptres(p *game.Player) {
	p.SetAttribute(attrImbued, true)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(imbuedVarbit, 1)
	}
	convert := func(slots int, at func(int) game.Item, set func(int, game.Item)) {
		for i := 0; i < slots; i++ {
			if item := at(i); item.ID() == sceptreID {
				set(i, game.NewItem(sceptreImbuedID, item.Amount()))
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		convert(inv.Capacity(), inv.ItemAt, inv.SetItem)
	}
	if eq := p.Equipment(); eq != nil {
		convert(eq.Capacity(), eq.ItemAt, eq.SetItem)
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			convert(bank.Capacity(), bank.ItemAt, bank.SetItem)
		}
	}
}

func (s *shared) solztunAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.StepID != "ZHlxEk" || ev.DefinitionName != "Solztun" || ev.Player == nil {
		return
	}
	s.imbueSceptres(ev.Player)
	ev.Handled = true
}

func (s *shared) sceptreOnSolztun(e *plugins.PluginItemOnNpcEvent) {
	if e.Player == nil || e.DefinitionName != "Solztun" || e.ItemID != sceptreID {
		return
	}
	e.Handled = true
	if s.api != nil {
		s.api.EmitCustomEvent("npc-dialogue:start", map[string]any{
			"player": e.Player, "npc": e.Target, "npcId": e.NpcID,
			"variant": "using-a-skull-sceptre-on-him",
		})
	}
}

func (s *shared) registerStronghold(api *plugins.Api) {
	for _, key := range []string{attrSpent, attrImbued} {
		api.PersistAttribute(key)
	}
	api.OnPlayerLogin(s.sosLogin)
	for _, r := range sosRewards {
		api.OnObjectInteractionNamed(r.name, map[string]plugins.ObjectInteractionHandler{
			r.option: s.sosRewardOpen,
		})
	}
	api.OnItemOnItem(s.sceptreCombineUse, nil)
	api.OnItemOnItem(s.sceptreItemOnItem, nil)
	api.OnItemAction(s.sceptreInvoke)
	api.OnNpcDialogueCondition(s.solztunCondition)
	api.OnCustomEvent("npc-dialogue:action", s.solztunAction)
	noted := false
	api.OnItemOnNpc(s.sceptreOnSolztun, &plugins.ItemUseFilter{Noted: &noted})
}
