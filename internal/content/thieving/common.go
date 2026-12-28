package thieving

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

// Shared constants (Pickpocket.Thieving.js:30-60).
const (
	// thievingAnimation is the pickpocket animation
	// (THIEVING_ANIMATION).
	thievingAnimation = 881
	// pickpocketCooldownMs is the click-delay gate between
	// pickpocket attempts (PICKPOCKET_COOLDOWN_MS).
	pickpocketCooldownMs = 1200
	// pickpocketStunTicks is the stun on a caught pickpocket
	// (PICKPOCKET_STUN_TICKS).
	pickpocketStunTicks = 9
	// pickpocketStunLockTicks is the stun-lock window after a
	// catch (PICKPOCKET_STUN_LOCK_TICKS): a pickpocket is
	// refused while getTicks(STUN) > 9-8.
	pickpocketStunLockTicks = 8
	// caughtHoldTicks is the hold after a catch during which a
	// new pickpocket is refused (CAUGHT_HOLD_TICKS).
	caughtHoldTicks = 3
	// maxCoinPouches is the pouch cap (MAX_COIN_POUCHES).
	maxCoinPouches = 28
	// glovesOfSilenceBonus is the success-chart bonus of the
	// gloves of silence (GLOVES_OF_SILENCE_BONUS, +5%).
	glovesOfSilenceBonus = 105
	// glovesOfSilenceFailures is the failure count that breaks
	// a pair (GLOVES_OF_SILENCE_FAILURES).
	glovesOfSilenceFailures = 62
	// thievingCapeBonus is the success-chart bonus of the
	// thieving cape perk (THIEVING_CAPE_BONUS, +10%).
	thievingCapeBonus = 110
	// dodgyNecklaceChance is the avoid chance of a dodgy
	// necklace (DODGY_NECKLACE_CHANCE).
	dodgyNecklaceChance = 0.25
	// dodgyNecklaceCharges is the charges of a fresh dodgy
	// necklace (DODGY_NECKLACE_CHARGES).
	dodgyNecklaceCharges = 10
	// shadowVeilChance is the avoid chance of Shadow Veil
	// (SHADOW_VEIL_CHANCE).
	shadowVeilChance = 0.15
	// rogueChancePerPiece is the double-loot chance per rogue
	// piece (ROGUE_CHANCE_PER_PIECE).
	rogueChancePerPiece = 0.15
	// rogueSetText is the equipment-effects set-text enum for
	// the full rogue set (ROGUE_SET_TEXT, enum 3047).
	rogueSetText = 22
	// stunGraphicID is the stun graphic (STUN_GRAPHIC_ID):
	// Go's StunTicks skips the graphic (combat_factory.go:1417),
	// so a pickpocket stun shows no graphic — a deviation.
	stunGraphicID = 245
	// pickpocketSound is the pickpocket sound (Sound.ts:202).
	pickpocketSound = 2581
	// stunnedSound is the caught sound (Sound.ts:205).
	stunnedSound = 2727

	// glovesOfSilenceAttribute persists the gloves' failure
	// count (GLOVES_OF_SILENCE_ATTRIBUTE).
	glovesOfSilenceAttribute = "thieving.gloves-of-silence-failures"
	// dodgyNecklaceAttribute persists the necklace's remaining
	// charges (DODGY_NECKLACE_ATTRIBUTE).
	dodgyNecklaceAttribute = "thieving.dodgy-necklace-charges"

	// spamChatType is the spam chat type (woodcutting.go:95's
	// local const: the game layer cannot import protocol).
	spamChatType = 105
)

// roguePieces / rogueSlots are the rogue set, in slot order
// (ROGUE_PIECES / ROGUE_SLOTS, Pickpocket.Thieving.js:47-50).
var roguePieces = [5]string{"rogue mask", "rogue top", "rogue trousers", "rogue gloves", "rogue boots"}
var rogueSlots = [5]int{game.HeadSlot, game.BodySlot, game.LegSlot, game.HandsSlot, game.FeetSlot}

// fireCapes are the capes that satisfy the TzHaar-Hur fire-cape
// requirement (FIRE_CAPES, Pickpocket.Thieving.js: hasFireCape),
// worn or carried.
var fireCapes = map[string]bool{
	"fire cape": true, "fire max cape": true,
	"infernal cape": true, "infernal max cape": true,
}

// blackjackTargetNames are the NPC names Blackjacking covers
// (TARGET_NAMES, Blackjacking.Thieving.js).
var blackjackTargetNames = []string{"Bandit", "Menaphite Thug"}

// stallObjectOptions is the stall object name -> option text
// map, exactly as TS registers it (Stalls.Thieving.js:479-505):
// "Steal-from" everywhere except the Market stall
// ("Steal-From") and the Ape Atoll stalls ("Steal from").
var stallObjectOptions = map[string]string{
	"Silver stall": "Steal-from", "Spice stall": "Steal-from",
	"Market stall": "Steal-From", "Bakery stall": "Steal-from",
	"Silk stall": "Steal-from", "Tea stall": "Steal-from",
	"Fur stall": "Steal-from", "Gem stall": "Steal-from",
	"Gem Stall": "Steal-from", "Baker's stall": "Steal-from",
	"Baker's Stall": "Steal-from", "Seed Stall": "Steal from",
	"Fruit Stall": "Steal-from", "Veg stall": "Steal-from",
	"Fish stall": "Steal-from", "Crossbow stall": "Steal-from",
	"Crafting stall": "Steal-from", "Crafting Stall": "Steal from",
	"Food Stall": "Steal from", "General Stall": "Steal from",
	"Magic Stall": "Steal from", "Scimitar Stall": "Steal from",
	"Ore stall": "Steal-from", "Cannonball stall": "Steal-from",
	"Shop Counter": "Steal-from",
}

// successChance is the skilling chart (Pickpocket.Thieving.js
// successChance): the gloves (+5%) and cape (+10%) bonuses and
// the content chanceBonus multiply low and high DOWN, then
// floor(low*(99-level)/98 + high*(level-1)/98 + 0.5), and
// (1+value)/256 clamped to 0..1.
func successChance(s *shared, player *game.Player, target *targetRow, chanceBonus int) float64 {
	if target == nil {
		return 0
	}
	low, high := target.Low, target.High
	bonuses := []int{}
	if wornName(player, game.HandsSlot) == "gloves of silence" {
		bonuses = append(bonuses, glovesOfSilenceBonus)
	}
	if wearsThievingCape(s, player) {
		bonuses = append(bonuses, thievingCapeBonus)
	}
	if chanceBonus > 0 {
		bonuses = append(bonuses, 100+chanceBonus)
	}
	for _, bonus := range bonuses {
		low = low * bonus / 100
		high = high * bonus / 100
	}
	level := thievingLevel(player)
	value := math.Floor(float64(low*(99-level))/98 + float64(high*(level-1))/98 + 0.5)
	return math.Max(0, math.Min(1, (1+value)/256))
}

// rateOf parses a loot rate: "Always" is 1, "n/d" is n/d, "0"
// is 0 (rateOf, Pickpocket.Thieving.js:88-92).
func rateOf(rate string) float64 {
	if rate == "Always" {
		return 1
	}
	parts := strings.Split(rate, "/")
	if len(parts) == 2 {
		numerator, errN := strconv.ParseFloat(parts[0], 64)
		denominator, errD := strconv.ParseFloat(parts[1], 64)
		if errN != nil || errD != nil || denominator == 0 {
			return 0
		}
		return numerator / denominator
	}
	if n, err := strconv.ParseFloat(rate, 64); err == nil {
		return n
	}
	return 0
}

// rollAmount rolls a [min, max] amount (roll,
// Pickpocket.Thieving.js:94-96): a scalar amount pays itself.
func rollAmount(amount [2]int) int {
	if amount[1] <= amount[0] {
		return amount[0]
	}
	return amount[0] + rand.IntN(amount[1]-amount[0]+1)
}

// thievingLevel is the player's current Thieving level (0
// without a skill manager).
func thievingLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillThieving)
}

// thievingMaxLevel is the player's max Thieving level (0
// without a skill manager).
func thievingMaxLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillThieving)
}

// questComplete answers whether a quest is complete: the
// "quest:is-complete" query first, else the
// quest.<key>.stage attribute >= 2 (questComplete,
// Pickpocket.Thieving.js:103-107). The quest runtime
// answers registered quests; for the rest the attribute
// decides — and an absent attribute reads 0, so
// quest-gated targets fail CLOSED (see plan §1.5).
func questComplete(s *shared, player *game.Player, key string) bool {
	if s == nil || player == nil || key == "" {
		return false
	}
	req := &QuestStateRequest{Player: player, Key: key}
	if s.emit != nil {
		s.emit("quest:is-complete", req)
	}
	if req.Complete {
		return true
	}
	if req.Answered {
		return false
	}
	stage, _ := player.GetAttribute("quest." + key + ".stage").(int)
	return stage >= 2
}

// questStage answers a quest's stage via the "quest:get-stage"
// query (Blackjacking.Thieving.js ready). The Feud is
// unported, so the stage reads 0 — never far enough
// along, and blackjacking is refused (see plan §1.5).
func questStage(s *shared, player *game.Player, key string) int {
	if s == nil || player == nil || key == "" {
		return 0
	}
	req := &QuestStageRequest{Player: player, Key: key}
	if s.emit != nil {
		s.emit("quest:get-stage", req)
	}
	return req.Stage
}

// diaryComplete answers whether a diary tier is complete via
// the "diary:is-complete" query (DorgeshKaanRichChest's wire
// count). No Go answerer exists, so it reads false — one wire,
// never two (see plan §1.5).
func diaryComplete(s *shared, player *game.Player, diary, tier string) bool {
	if s == nil || player == nil {
		return false
	}
	req := &DiaryCompleteRequest{Player: player, Diary: diary, Tier: tier}
	if s.emit != nil {
		s.emit("diary:is-complete", req)
	}
	return req.Complete
}

// wearsThievingCape answers whether the player has the
// thieving cape perk via the "skillcape:has-perk" query
// (wearsThievingCape, Pickpocket.Thieving.js:109-112). No Go
// handlers exist (game.SkillcapePerkRequest), so it reads
// false — no +10% cape bonus until SkillCapes lands.
func wearsThievingCape(s *shared, player *game.Player) bool {
	if player == nil {
		return false
	}
	req := &game.SkillcapePerkRequest{Player: player, Skill: "THIEVING"}
	if s != nil && s.emit != nil {
		s.emit("skillcape:has-perk", req)
	}
	return req.Result
}

// hasFireCape answers whether the player wears or carries a
// fire / infernal cape (hasFireCape,
// Pickpocket.Thieving.js:115-120).
func hasFireCape(player *game.Player) bool {
	if player == nil {
		return false
	}
	if fireCapes[wornName(player, game.CapeSlot)] {
		return true
	}
	for _, item := range player.Inventory().Items() {
		if item.ID() > 0 && fireCapes[strings.ToLower(player.ItemName(item.ID()))] {
			return true
		}
	}
	return false
}

// wornName is the lowercase name of the item worn in a slot
// (wornName, Pickpocket.Thieving.js:98-101): "" when nothing
// is worn there.
func wornName(player *game.Player, slot int) string {
	if player == nil || player.Equipment() == nil {
		return ""
	}
	id := player.Equipment().ItemAt(slot).ID()
	if id <= 0 {
		return ""
	}
	return strings.ToLower(player.ItemName(id))
}

// spam sends a spam-typed chat line (the attempt / success /
// fail lines that must not stack in the chat history).
func spam(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// message sends a plain chat line.
func message(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.SendMessage(text)
}

// mesbox opens a one-line statement dialogue (the level
// refusal box, whose text also lands in the chat history).
func mesbox(player *game.Player, text string) {
	if player == nil || text == "" {
		return
	}
	player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

// sound plays a sound to the player (core.Sounds.sendSound).
func sound(player *game.Player, id int) {
	if player == nil || id <= 0 {
		return
	}
	game.SendSound(player, game.NewSound(id, 1, 0, 0))
}

// animate plays an animation on the player with a delay.
func animate(player *game.Player, id, delay int) {
	if player == nil {
		return
	}
	player.PerformAnimation(id, delay)
}

// grantXp grants Thieving XP from a tenths value, with the
// Phase 53 epsilon form (grantXp, PHASE56_PLAN.md §4.3):
// floor(float64(tenths)*multiplier + 1e-6) then /10, so a
// multiplied grant never loses a whole XP to float error —
// and the plain grant truncates (14.5 → 14), the same class
// as Herblore gap 38 (TS stores tenths; Go truncates).
func grantXp(player *game.Player, xpTenths int, multiplier float64) {
	if player == nil || player.Skills() == nil || xpTenths <= 0 {
		return
	}
	if multiplier <= 0 {
		multiplier = 1
	}
	whole := int(math.Floor(float64(xpTenths)*multiplier+1e-6) / 10)
	if whole <= 0 {
		return
	}
	player.Skills().AddExperiences(game.SkillThieving, whole)
}

// fits answers whether amount of itemID fits in the
// inventory (GetAddableAmount, the ground-drop overflow's
// whole-item fit check).
func fits(player *game.Player, itemID, amount int) bool {
	if player == nil || itemID <= 0 {
		return false
	}
	return player.Inventory().GetAddableAmount(game.NewItem(itemID, amount)) >= amount
}

// forceAdd adds what fits of itemID/amount to the inventory
// and drops the rest on the ground under the player
// (forceAdd, Pickpocket.Thieving.js: giveLoot's overflow —
// via game.Hooks.DropGroundItem; a nil hook drops silently,
// the documented gap in container.go:37).
func forceAdd(player *game.Player, itemID, amount int) {
	if player == nil || itemID <= 0 || amount <= 0 {
		return
	}
	fit := player.Inventory().GetAddableAmount(game.NewItem(itemID, amount))
	if fit > 0 {
		player.Inventory().Add(game.NewItem(itemID, fit), true)
	}
	if fit < amount && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, amount-fit), player.Location(), player)
	}
}

// attrInt reads a persisted integer attribute (0 when absent
// or of another shape).
func attrInt(player *game.Player, key string) int {
	if player == nil {
		return 0
	}
	v, _ := player.GetAttribute(key).(int)
	return v
}

// setAttrInt writes a persisted integer attribute.
func setAttrInt(player *game.Player, key string, value int) {
	if player == nil {
		return
	}
	player.SetAttribute(key, value)
}
