package combatachievements

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Claiming tier rewards from Ghommal or Laidee Gnonock, and
// using their antique lamps: Rewards.CombatAchievements.js.
// The transcript (npc-dialogues.json) holds the conversation:
// while a tier is unlocked and unclaimed, Talk-to plays its
// "combat-achievement-rewards" variant, whose conditions this
// answers (the lowest such tier; the free inventory space).
// Continuing past the hand-over line sets the tier claimed and
// puts the lamp and hilt in the inventory as the next line
// opens. Rubbing a lamp opens xpreward with the lamp's level;
// the chosen skill's experience comes with the wish-granted
// message.

var rewardNPCs = map[string]bool{"Ghommal": true, "Laidee Gnonock": true}

const (
	claimDistance  = 5
	rewardsVariant = "combat-achievement-rewards"
	// masterTier also hands over Ghommal's lucky penny, and
	// claiming it doubles thrall duration.
	masterTier        = 5
	luckyPennyItem    = 27544
	antiqueLampName   = "Antique lamp"
	thrallDurationEvt = "magic:thrall-duration"
)

var (
	tierCondition  = regexp.MustCompile(`(?i)^If the player has completed the (easy|medium|hard|elite|master|grandmaster) Combat Achievements:$`)
	spaceCondition = regexp.MustCompile(`(?i)^If the player doesn't have \d+ inventory spaces:$`)
)

// claimLines are the lines the player continues past to take
// the rewards (Grandmaster has its own).
var claimLines = map[string]bool{
	"Yes please!": true,
	"You have come very far. You have earned these rewards.": true,
}

// lamps is each tier's antique lamp, as [experience, lowest
// skill level], by tier index.
var lamps = [][2]int{
	{5000, 20},
	{10000, 30},
	{15000, 40},
	{25000, 50},
	{35000, 60},
	{50000, 70},
}

type rewardSession struct {
	npc *game.NPC
}

type claimRequest struct {
	tier    *tier
	session *rewardSession
	granted bool
}

type rubRequest struct {
	item       game.Item
	itemID     int
	tier       int
	slot       int
	experience int
	minLevel   int
}

func validRewardPlayer(p *game.Player) bool {
	return p != nil &&
		p.IsRegistered() &&
		p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		p.Status() == game.PlayerStatusNone &&
		!p.NeedsPlacement &&
		!p.Teleporting() &&
		p.ForceMovement() == nil
}

func (s *state) validRewardContext(p *game.Player, session *rewardSession) bool {
	if session == nil || !validRewardPlayer(p) {
		return false
	}
	s.rewardMu.Lock()
	current := s.rewardSessions[p]
	s.rewardMu.Unlock()
	if current != session {
		return false
	}
	npc := session.npc
	return npc != nil &&
		npc.IsRegistered() &&
		npc.CurrentHitpoints() > 0 &&
		npc.PrivateArea() == p.PrivateArea() &&
		(!npc.IsOwnerOnly() || npc.Owner() == p) &&
		p.Location().IsWithinDistance(npc.Location(), claimDistance)
}

// rememberInteraction is onBeforeNpcInteraction: a Talk-to on
// a reward NPC opens the claim session; anything else clears
// it.
func (s *state) rememberInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	s.rewardMu.Lock()
	if s.rewardSessions == nil {
		s.rewardSessions = map[*game.Player]*rewardSession{}
	}
	if s.pendingClaim == nil {
		s.pendingClaim = map[*game.Player]*claimRequest{}
	}
	delete(s.pendingClaim, p)
	delete(s.rewardSessions, p)
	s.rewardMu.Unlock()
	clickType := event.ClickType
	if clickType == 0 {
		clickType = 1
	}
	action := event.Action
	if clickType >= 1 && clickType <= len(event.Actions) {
		action = event.Actions[clickType-1]
	}
	if !rewardNPCs[event.DefinitionName] ||
		!strings.EqualFold(action, "talk-to") ||
		!validRewardPlayer(p) {
		return
	}
	session := &rewardSession{npc: event.NPC}
	s.rewardMu.Lock()
	s.rewardSessions[p] = session
	s.rewardMu.Unlock()
	if !s.validRewardContext(p, session) {
		s.rewardMu.Lock()
		delete(s.rewardSessions, p)
		s.rewardMu.Unlock()
	}
}

func (s *state) rewardsLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.rewardMu.Lock()
	defer s.rewardMu.Unlock()
	delete(s.pendingClaim, event.Player)
	delete(s.pendingRub, event.Player)
	delete(s.rewardSessions, event.Player)
}

func rewardItems(tr *tier) []int {
	items := []int{tr.lamp, tr.hilt}
	if tr.tier == masterTier {
		items = append(items, luckyPennyItem)
	}
	return items
}

func isRewardNPC(definition plugins.NpcDefinition) bool {
	return definition != nil && rewardNPCs[definition.Name()]
}

// dialogueVariant answers onNpcDialogueVariant for the reward
// NPCs.
func (s *state) dialogueVariant(context *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if context == nil || !isRewardNPC(context.Definition) {
		return nil
	}
	if len(s.claimableTiers(context.Player)) > 0 {
		return plugins.DialogueVariant(rewardsVariant)
	}
	return nil
}

// dialogueCondition answers onNpcDialogueCondition: the tier
// branch for the lowest claimable tier, and the no-space
// branch.
func (s *state) dialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || !isRewardNPC(event.Definition) {
		return nil
	}
	text := strings.TrimSpace(event.Text)
	p := event.Player
	if match := tierCondition.FindStringSubmatch(text); match != nil {
		claimable := s.claimableTiers(p)
		var next *tier
		if len(claimable) > 0 {
			next = claimable[0]
		}
		asked := s.load().tierNamed(match[1])
		answer := next != nil && asked == next
		if answer {
			s.rewardMu.Lock()
			if s.pendingClaim == nil {
				s.pendingClaim = map[*game.Player]*claimRequest{}
			}
			s.pendingClaim[p] = &claimRequest{tier: next, session: s.rewardSessions[p]}
			s.rewardMu.Unlock()
		}
		return &answer
	}
	if spaceCondition.MatchString(text) {
		s.rewardMu.Lock()
		request := s.pendingClaim[p]
		s.rewardMu.Unlock()
		// The claim runs before this lazy branch. Retain its
		// result so granting the items cannot turn a
		// successful hand-out into the no-space conversation.
		if request != nil && request.granted {
			s.rewardMu.Lock()
			delete(s.pendingClaim, p)
			s.rewardMu.Unlock()
			answer := false
			return &answer
		}
		var tr *tier
		if request != nil {
			tr = request.tier
		}
		answer := tr == nil || p.Inventory().GetFreeSlots() < len(rewardItems(tr))
		return &answer
	}
	return nil
}

// claim hands over the tier's rewards, once, in a still-valid
// session with room for every item.
func (s *state) claim(p *game.Player, tr *tier, request *claimRequest) {
	s.rewardMu.Lock()
	current := s.pendingClaim[p]
	s.rewardMu.Unlock()
	if request == nil || current != request || request.tier != tr ||
		!s.validRewardContext(p, request.session) {
		return
	}
	s.rewardMu.Lock()
	delete(s.pendingClaim, p)
	s.rewardMu.Unlock()
	if s.tierStatus(p, tr) != 1 {
		return
	}
	inventory := p.Inventory()
	copyInv := game.NewInventory(p)
	items := inventory.Items()
	clones := make([]game.Item, len(items))
	for i, item := range items {
		clones[i] = item.Clone()
	}
	copyInv.SetItems(clones)
	for _, itemID := range rewardItems(tr) {
		item := game.NewItem(itemID, 1)
		if copyInv.GetAddableAmount(item) < 1 {
			inventory.Full()
			return
		}
		copyInv.Add(item, false)
	}
	inventory.SetItems(copyInv.Items())
	s.setClaimed(p, tr)
	s.rewardMu.Lock()
	if s.pendingClaim == nil {
		s.pendingClaim = map[*game.Player]*claimRequest{}
	}
	granted := *request
	granted.granted = true
	s.pendingClaim[p] = &granted
	s.rewardMu.Unlock()
	inventory.RefreshItems()
	s.emit("persistence:save", map[string]any{
		"player": p, "reason": "combat-achievement-tier-reward",
	})
}

// dialogueLine is the npc-dialogue:line handler: continuing
// past the hand-over line claims.
func (s *state) dialogueLine(payload any) {
	request, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || request == nil || !rewardNPCs[request.DefinitionName] ||
		!claimLines[request.Text] {
		return
	}
	p := request.Player
	s.rewardMu.Lock()
	pending := s.pendingClaim[p]
	s.rewardMu.Unlock()
	if pending == nil || pending.session == nil ||
		pending.session.npc != request.NPC ||
		!s.validRewardContext(p, pending.session) {
		return
	}
	request.After = func() { s.claim(p, pending.tier, pending) }
}

// thrallDuration doubles thrall lifetime once Master rewards
// are claimed.
func (s *state) thrallDuration(payload any) {
	event, ok := payload.(*game.ThrallDurationPayload)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if s.claimedTiers(event.Player)[masterTier] {
		event.Ticks *= 2
	}
}

func (s *state) lampTier(itemID int) *tier {
	for _, tr := range s.load().tiers {
		if tr.lamp == itemID {
			return tr
		}
	}
	return nil
}

// rubLamp is the Antique lamp Rub action. A known lamp claims
// the click even when the rub cannot proceed.
func (s *state) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	tr := s.lampTier(event.ItemID)
	if tr == nil {
		return false
	}
	p := event.Player
	item := p.Inventory().Get(event.Slot)
	if !validRewardPlayer(p) || item.ID() != event.ItemID ||
		len(item.Meta()) > 0 || !s.claimedTiers(p)[tr.tier] {
		return true
	}
	lamp := lamps[tr.index]
	request := &rubRequest{
		item: item, itemID: event.ItemID, tier: tr.tier,
		slot: event.Slot, experience: lamp[0], minLevel: lamp[1],
	}
	s.rewardMu.Lock()
	if s.pendingRub == nil {
		s.pendingRub = map[*game.Player]*rubRequest{}
	}
	s.pendingRub[p] = request
	s.rewardMu.Unlock()
	s.emit("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: request.minLevel,
		OnConfirm: func(skill int, name string) *string {
			return s.grantLamp(p, request, skill, name)
		},
	})
	return true
}

// grantLamp is the xpreward confirm: the message-box text, or
// nil when the lamp is kept.
func (s *state) grantLamp(p *game.Player, request *rubRequest, skill int, name string) *string {
	s.rewardMu.Lock()
	pending := s.pendingRub[p]
	s.rewardMu.Unlock()
	if pending != request || !validRewardPlayer(p) ||
		request.item.ID() != request.itemID ||
		len(request.item.Meta()) > 0 ||
		!s.claimedTiers(p)[request.tier] {
		return nil
	}
	s.rewardMu.Lock()
	delete(s.pendingRub, p)
	s.rewardMu.Unlock()
	inventory := p.Inventory()
	if held := inventory.Get(request.slot); held.ID() != request.item.ID() ||
		held.Amount() != request.item.Amount() {
		return nil
	}
	skills := p.Skills()
	if skills.MaxLevel(skill) < request.minLevel {
		return nil
	}
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, request.experience, true)
	if skills.Experience(skill) == before {
		p.SendMessage("You cannot gain experience in that skill right now.")
		return nil
	}
	inventory.DeleteAtSlot(request.slot, 1, true)
	s.emit("persistence:save", map[string]any{
		"player": p, "reason": "combat-achievement-lamp",
	})
	text := "<col=0000ff>Your wish has been granted!</col><br>You have been awarded " +
		groupThousands(request.experience) + " " + name + " experience!"
	return &text
}

// groupThousands is toLocaleString("en-GB") for the lamp XP
// amounts.
func groupThousands(n int) string {
	digits := strconv.Itoa(n)
	if n < 0 {
		return "-" + groupThousands(-n)
	}
	var b strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(digit)
	}
	return b.String()
}
