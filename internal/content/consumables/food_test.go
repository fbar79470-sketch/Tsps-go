package consumables

// Food tests: the food.json round-trip (the generated
// table against the upstream source, hash-pinned), the
// seed-cache name resolution, and the eat flow (heals,
// bites, leftovers, timers, combo, refusals, outcomes,
// delayed heals, the counter).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// foodJSONSHA256 pins the upstream food.json the table was
// transcribed from (gen_food.go verifies the same hash).
const foodJSONSHA256 = "1125eb1a4eeccd7f9552a24731f6afd68eddb4e0a1c92d457f9b97cab3202caf"

func TestFoodTableRoundTrip(t *testing.T) {
	data, err := os.ReadFile("/home/hatch/workspace/tsps-main/server/plugins/items/data/food.json")
	if err != nil {
		t.Skipf("upstream food.json absent: %v", err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != foodJSONSHA256 {
		t.Fatalf("food.json SHA-256 = %s, want %s (upstream changed; regenerate)", got, foodJSONSHA256)
	}
	var doc foodDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decoding food.json: %v", err)
	}
	if len(doc.Foods) != 259 {
		t.Fatalf("food.json foods = %d, want 259", len(doc.Foods))
	}
	if len(foodRows) != len(doc.Foods) {
		t.Fatalf("foodRows = %d, want %d", len(foodRows), len(doc.Foods))
	}
	for i := range doc.Foods {
		if !reflect.DeepEqual(doc.Foods[i], foodRows[i]) {
			t.Errorf("food %d (%q) differs:\n decoded: %+v\n table:   %+v", i, doc.Foods[i].Name, doc.Foods[i], foodRows[i])
		}
	}
}

// TestFoodSeedCacheResolution: every food name resolves
// to at least one item id in the real cache, and the
// itemId foods exist.
func TestFoodSeedCacheResolution(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent: %v", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs, false)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	for name := range tables.foodsByName {
		if len(tables.idsByName[name]) == 0 {
			t.Errorf("food name %q resolves to no item id", name)
		}
	}
	for id, ref := range tables.foodsByID {
		def := defs.GetItem(id)
		if def == nil || def.Name != ref.food.Name {
			t.Errorf("itemId food %d (%q): cache name %v", id, ref.food.Name, def)
		}
	}
	// The live-leg supplies resolve.
	if ids := tables.idsByName["Shark"]; len(ids) == 0 {
		t.Error("Shark resolves to no id")
	} else {
		t.Logf("shark ids: %v", ids)
	}
	if ids := tables.idsByName["Cooked karambwan"]; len(ids) == 0 {
		t.Error("Cooked karambwan resolves to no id")
	} else {
		t.Logf("cooked karambwan ids: %v", ids)
	}
}

// TestEatShark: the plain eat — heal, messages, timers,
// sound, animation, counter, food:eaten.
func TestEatShark(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)
	slot := give(t, p, h.foodID("Shark"))

	ev := h.eat(p, slot)
	if !ev.Handled {
		t.Fatal("eat not handled")
	}
	if got := current(p, game.SkillHitpoints); got != 70 {
		t.Errorf("HP = %d, want 70 (50+20)", got)
	}
	if !sess.hasSpam("You eat the shark.") {
		t.Errorf("messages = %v, want the eat line", sess.messages)
	}
	if !sess.hasSpam(healMessage) {
		t.Errorf("messages = %v, want %q", sess.messages, healMessage)
	}
	if itemAt(p, slot) != -1 {
		t.Errorf("slot = %d, want empty", itemAt(p, slot))
	}
	if !p.GetTimers().Has(game.TimerKeyFood) {
		t.Error("FOOD timer not registered")
	}
	if !sess.hasSound(2393) {
		t.Errorf("sounds = %v, want 2393 (FOOD_EAT)", sess.sounds)
	}
	if anim := p.Animation(); anim == nil || anim.ID != eatAnimation {
		t.Errorf("animation = %v, want %d", anim, eatAnimation)
	}
	if sess.removals != 1 {
		t.Errorf("interface removals = %d, want 1", sess.removals)
	}
	// The counter: varp 4518 = 1, persisted attribute 1.
	if len(sess.varpSends) != 1 || sess.varpSends[0] != [2]int{varpFoodEaten, 1} {
		t.Errorf("varp sends = %v, want [[4518 1]]", sess.varpSends)
	}
	events := h.emittedFind("food:eaten")
	if len(events) != 1 {
		t.Fatalf("food:eaten = %d, want 1", len(events))
	}
	ev2, ok := events[0].(*FoodEatenEvent)
	if !ok || ev2.Heal != 20 || ev2.Restores != 20 || ev2.HitpointsBefore != 50 {
		t.Errorf("food:eaten = %+v, want Heal/Restores 20, before 50", events[0])
	}
	// A second bite is blocked by the FOOD timer (silently).
	slot2 := give(t, p, h.foodID("Shark"))
	ev3 := h.eat(p, slot2)
	if !ev3.Handled {
		t.Error("timer-blocked eat should still claim the click")
	}
	if got := current(p, game.SkillHitpoints); got != 70 {
		t.Errorf("HP after blocked bite = %d, want 70", got)
	}
	if itemAt(p, slot2) == -1 {
		t.Error("blocked bite consumed the shark")
	}
	// After the timer expires the bite lands.
	for i := 0; i < 4; i++ {
		p.ProcessTimers(h.cycle)
	}
	h.eat(p, slot2)
	if got := current(p, game.SkillHitpoints); got != 90 {
		t.Errorf("HP after second bite = %d, want 90", got)
	}
}

// TestEatFullHealth: at full health the heal message is
// skipped and Heal reads 0 while Restores reads the form.
func TestEatFullHealth(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, h.foodID("Shark"))
	h.eat(p, slot)
	if sess.hasSpam(healMessage) {
		t.Errorf("messages = %v, want no heal line at full health", sess.messages)
	}
	events := h.emittedFind("food:eaten")
	if len(events) != 1 {
		t.Fatalf("food:eaten = %d, want 1", len(events))
	}
	ev := events[0].(*FoodEatenEvent)
	if ev.Heal != 0 || ev.Restores != 20 {
		t.Errorf("Heal/Restores = %d/%d, want 0/20", ev.Heal, ev.Restores)
	}
}

// TestEatComboKarambwan: combo foods start the KARAMBWAN
// and POTION timers too, and block on KARAMBWAN.
func TestEatComboKarambwan(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)
	slot := give(t, p, h.foodID("Cooked karambwan"))
	h.eat(p, slot)
	if got := current(p, game.SkillHitpoints); got != 68 {
		t.Errorf("HP = %d, want 68 (50+18)", got)
	}
	if !sess.hasSpam("You eat the Karambwan.") {
		t.Errorf("messages = %v, want the karambwan line", sess.messages)
	}
	timers := p.GetTimers()
	if !timers.Has(game.TimerKeyFood) || !timers.Has(game.TimerKeyKarambwan) || !timers.Has(game.TimerKeyPotion) {
		t.Errorf("timers food=%v karambwan=%v potion=%v, want all",
			timers.Has(game.TimerKeyFood), timers.Has(game.TimerKeyKarambwan), timers.Has(game.TimerKeyPotion))
	}
	// A second karambwan is blocked by KARAMBWAN even
	// after FOOD alone would allow a combo... FOOD is
	// also running; clear FOOD to isolate KARAMBWAN.
	timers.Cancel(game.TimerKeyFood)
	slot2 := give(t, p, h.foodID("Cooked karambwan"))
	h.eat(p, slot2)
	if got := current(p, game.SkillHitpoints); got != 68 {
		t.Errorf("HP after KARAMBWAN-blocked bite = %d, want 68", got)
	}
	// A shark (FOOD-keyed) may follow once FOOD is clear.
	slot3 := give(t, p, h.foodID("Shark"))
	h.eat(p, slot3)
	if got := current(p, game.SkillHitpoints); got != 88 {
		t.Errorf("HP after shark = %d, want 88", got)
	}
}

// TestEatBitesAndLeftovers: bite-name foods leave the
// next bite then the dish; numeric bites step through
// the name's ids.
func TestEatBitesAndLeftovers(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)

	slot := give(t, p, h.foodID("Meat pie"))
	h.eat(p, slot)
	if got := current(p, game.SkillHitpoints); got != 56 {
		t.Errorf("HP = %d, want 56 (50+6)", got)
	}
	if !sess.hasSpam("You eat half the meat pie.") {
		t.Errorf("messages = %v, want the first-bite line", sess.messages)
	}
	if got := itemAt(p, slot); got != h.foodID("Half a meat pie") {
		t.Errorf("leftover = %d, want half a meat pie %d", got, h.foodID("Half a meat pie"))
	}
	// Eat delay 1 on the first bite: one timer process
	// frees the next bite.
	p.ProcessTimers(h.cycle)
	h.eat(p, slot)
	if !sess.hasSpam("You eat the remaining meat pie.") {
		t.Errorf("messages = %v, want the second-bite line", sess.messages)
	}
	if got := itemAt(p, slot); got != h.foodID("Pie dish") {
		t.Errorf("leftover = %d, want pie dish %d", got, h.foodID("Pie dish"))
	}

	// Numeric bites: five bites of crab meat, 2 heal each,
	// delay 2 per bite.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 50)
	slot = give(t, p2, h.foodID("Cooked giant crab meat"))
	for bite := 0; bite < 5; bite++ {
		h.eat(p2, slot)
		p2.ProcessTimers(h.cycle)
		p2.ProcessTimers(h.cycle)
	}
	if got := current(p2, game.SkillHitpoints); got != 60 {
		t.Errorf("HP after 5 bites = %d, want 60 (50+5*2)", got)
	}
	if itemAt(p2, slot) != -1 {
		t.Errorf("slot after last bite = %d, want empty", itemAt(p2, slot))
	}
}

// TestEatRefusals: refuse lines, refusedIn areas, area
// foods, the canEat gate, stun, and blighted food.
func TestEatRefusals(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)

	// Refuse: the pineapple answers before anything else.
	slot := give(t, p, h.foodID("Pineapple"))
	h.eat(p, slot)
	if !sess.hasMessage("You can't eat it whole; maybe you should cut it up.") {
		t.Errorf("messages = %v, want the refuse line", sess.messages)
	}
	if itemAt(p, slot) == -1 {
		t.Error("refused pineapple was consumed")
	}

	// refusedIn: purple sweets in The Inferno.
	p.SetArea(game.NewArea("The Inferno", nil))
	slot = give(t, p, h.foodID("Purple sweets"))
	h.eat(p, slot)
	if !sess.hasMessage("The heat of the Inferno causes the wrapper to stick to the sweet. You cannot see any way to open it.") {
		t.Errorf("messages = %v, want the Inferno refusal", sess.messages)
	}
	p.SetArea(nil)

	// Area food: mysterious jerky outside vampyrium.
	slot = give(t, p, h.foodID("Mysterious jerky"))
	h.eat(p, slot)
	if !sess.hasMessage("You cannot eat these supplies here.") {
		t.Errorf("messages = %v, want the area refusal", sess.messages)
	}
	h.areaInside["vampyrium"] = true
	h.eat(p, slot)
	if got := current(p, game.SkillHitpoints); got != 72 {
		t.Errorf("HP = %d, want 72 (50+22)", got)
	}

	// The canEat gate.
	h2 := newHarness(t)
	p2, sess2 := h2.player("bob")
	maxed(p2)
	deny := false
	h2.canEatAnswer = &deny
	slot = give(t, p2, h2.foodID("Shark"))
	h2.eat(p2, slot)
	if !sess2.hasMessage("You cannot eat here.") {
		t.Errorf("messages = %v, want the gate refusal", sess2.messages)
	}

	// Stun.
	h3 := newHarness(t)
	p3, sess3 := h3.player("carol")
	maxed(p3)
	p3.GetTimers().Registers(game.TimerKeyStun, 5)
	slot = give(t, p3, h3.foodID("Shark"))
	h3.eat(p3, slot)
	if !sess3.hasMessage("You're currently stunned!") {
		t.Errorf("messages = %v, want the stun refusal", sess3.messages)
	}

	// Blighted food outside the allowed places.
	h4 := newHarness(t)
	p4, sess4 := h4.player("dave")
	maxed(p4)
	setCurrent(p4, game.SkillHitpoints, 50)
	slot = give(t, p4, h4.foodID("Blighted karambwan"))
	h4.eat(p4, slot)
	if !sess4.hasMessage("The blighted karambwan can be eaten only in the Wilderness.") {
		t.Errorf("messages = %v, want the blighted refusal", sess4.messages)
	}
	// On a PvP world it eats.
	h4.s.tables.pvpWorld = true
	h4.eat(p4, slot)
	if got := current(p4, game.SkillHitpoints); got != 68 {
		t.Errorf("HP = %d, want 68 (50+18)", got)
	}
}

// TestEatAnglerfishAndHaddock: level-based heal with
// overheal, and the overheal allowance.
func TestEatAnglerfishAndHaddock(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 95)
	slot := give(t, p, h.foodID("Anglerfish"))
	h.eat(p, slot)
	// 99 HP: floor(99/10)+13 = 22, overhealing to 117.
	if got := current(p, game.SkillHitpoints); got != 117 {
		t.Errorf("HP = %d, want 117 (95+22 overheal)", got)
	}
	events := h.emittedFind("food:eaten")
	if ev := events[0].(*FoodEatenEvent); ev.Restores != 22 {
		t.Errorf("Restores = %d, want 22", ev.Restores)
	}

	// Haddock: 18 heal, allowance min(10, 20% of 99)=10.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 99)
	slot = give(t, p2, h.foodID("Haddock"))
	h.eat(p2, slot)
	if got := current(p2, game.SkillHitpoints); got != 109 {
		t.Errorf("HP = %d, want 109 (99+10 allowance)", got)
	}
}

// TestEatKebabOutcomes: the weighted outcomes with a
// fixed random source.
func TestEatKebabOutcomes(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)
	// rand 0: the first outcome (weight 1 of 32): heal
	// 7+floor(99*24/100)=30, boosts Atk/Def/Str by 2.
	h.randValue = 0
	slot := give(t, p, h.foodID("Kebab"))
	h.eat(p, slot)
	if got := current(p, game.SkillHitpoints); got != 80 {
		t.Errorf("HP = %d, want 80 (50+30)", got)
	}
	if !sess.hasSpam("Wow, that was an amazing kebab! You feel really invigorated.") {
		t.Errorf("messages = %v, want the amazing-kebab line", sess.messages)
	}
	if got := current(p, game.SkillAttack); got != 101 {
		t.Errorf("Attack = %d, want 101", got)
	}
	// rand ~0.97: roll 31.04 of 32 → the last outcome
	// (drainRandom 4 + Atk/Def/Str drain 3): heal 0.
	p2, sess2 := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 50)
	h.randValue = 0.97
	slot = give(t, p2, h.foodID("Kebab"))
	h.eat(p2, slot)
	if got := current(p2, game.SkillHitpoints); got != 50 {
		t.Errorf("HP = %d, want 50 (no heal)", got)
	}
	if !sess2.hasSpam("That tasted very dodgy. You feel very ill.") {
		t.Errorf("messages = %v, want the dodgy line", sess2.messages)
	}
	if !sess2.hasSpam("Eating the kebab has done damage to some of your stats.") {
		t.Errorf("messages = %v, want the drain line", sess2.messages)
	}
	// Atk/Def/Str drained by 3 (by max, floor 1) plus the
	// random drain of 4 somewhere.
	if got := current(p2, game.SkillAttack); got > 96 {
		t.Errorf("Attack = %d, want <= 96", got)
	}
}

// TestEatDelayedHeal: hunter meats heal again 7 ticks
// later; a second meat replaces the pending heal.
func TestEatDelayedHeal(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)
	slot := give(t, p, h.foodID("Cooked graahk"))
	h.eat(p, slot)
	if got := current(p, game.SkillHitpoints); got != 58 {
		t.Fatalf("HP = %d, want 58 (50+8)", got)
	}
	for i := 0; i < 6; i++ {
		h.tick(p)
	}
	if got := current(p, game.SkillHitpoints); got != 58 {
		t.Errorf("HP before delayed heal = %d, want 58", got)
	}
	h.tick(p)
	if got := current(p, game.SkillHitpoints); got != 64 {
		t.Errorf("HP after delayed heal = %d, want 64 (58+6)", got)
	}
	delayed := h.emittedFind("food:delayed-heal")
	if len(delayed) != 1 {
		t.Fatalf("food:delayed-heal = %d, want 1", len(delayed))
	}
	if ev := delayed[0].(*FoodDelayedHealEvent); ev.Heal != 6 || ev.Restores != 6 || ev.HitpointsBefore != 58 {
		t.Errorf("delayed-heal = %+v, want Heal/Restores 6, before 58", ev)
	}

	// Replacement: eat graahk, then larupia 3 ticks on;
	// only the larupia's second heal lands.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 50)
	slot = give(t, p2, h.foodID("Cooked graahk"))
	h.eat(p2, slot) // +8 → 58, pending +6 at tick 7
	for i := 0; i < 3; i++ {
		h.tick(p2)
	}
	slot = give(t, p2, h.foodID("Cooked larupia"))
	h.eat(p2, slot) // +6 → 64, pending +5 replaces
	for i := 0; i < 7; i++ {
		h.tick(p2)
	}
	if got := current(p2, game.SkillHitpoints); got != 69 {
		t.Errorf("HP = %d, want 69 (64+5; the graahk heal replaced)", got)
	}
}

// TestEatSpecials: the say line + drink sound (cup of
// tea), the venom sac's dose + green hit, strange fruit's
// brief protection, and rations' stamina emit.
func TestEatSpecials(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	setCurrent(p, game.SkillHitpoints, 50)

	// Cup of tea (itemId 712): spam line, forced chat,
	// drink sound, Attack boost, empty cup left.
	slot := give(t, p, 712)
	ev := eatEvent(p, 712, slot)
	ev.ClickType = 1
	h.s.eat(ev)
	if !sess.hasSpam("You drink the tea.") {
		t.Errorf("typed = %v, want the spam tea line", sess.typed)
	}
	if !sess.hasSound(2401) {
		t.Errorf("sounds = %v, want 2401 (DRINK)", sess.sounds)
	}
	if got := current(p, game.SkillAttack); got != 102 {
		t.Errorf("Attack = %d, want 102 (99+2+floor(99*0.02))", got)
	}
	if got := itemAt(p, slot); got != h.foodID("Empty cup") {
		t.Errorf("leftover = %d, want empty cup %d", got, h.foodID("Empty cup"))
	}
	if sess.hasSpam(healMessage) {
		t.Errorf("messages = %v, want no heal line (healMessage null)", sess.messages)
	}

	// Araxyte venom sac: 702s dose + a 4 green hit.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 50)
	slot = give(t, p2, h.foodID("Araxyte venom sac"))
	h.eat(p2, slot)
	if got := p2.GetCombat().PoisonClock().SecondsRemaining(); got < 700 {
		t.Errorf("poison clock = %v, want ~702", got)
	}
	h.applyHits(p2)
	if got := current(p2, game.SkillHitpoints); got != 46 {
		t.Errorf("HP = %d, want 46 (50-4 venom hit)", got)
	}

	// Strange fruit: brief poison protection 18s.
	p3, _ := h.player("carol")
	maxed(p3)
	slot = give(t, p3, h.foodID("Strange fruit"))
	h.eat(p3, slot)
	if got := p3.GetCombat().PoisonClock().SecondsRemaining(); got <= 0 || got > 18 {
		t.Errorf("poison clock = %v, want (0,18]", got)
	}

	// Rations: prayer restore + the stamina emit.
	h.areaInside["ghorrock-prison"] = true
	p4, _ := h.player("dave")
	maxed(p4)
	setCurrent(p4, game.SkillPrayer, 40)
	slot = give(t, p4, h.foodID("Rations"))
	h.eat(p4, slot)
	if got := current(p4, game.SkillPrayer); got != 64 {
		t.Errorf("Prayer = %d, want 64 (40+floor(99*0.25))", got)
	}
	if len(h.emittedFind("potions:apply-stamina")) != 1 {
		t.Errorf("potions:apply-stamina = %d, want 1", len(h.emittedFind("potions:apply-stamina")))
	}
	if _, ok := attrInt(p4.GetAttribute(attrStaminaEnd)); !ok {
		t.Error("stamina end attribute not set by the food emit")
	}
}

// TestFoodCounterLoginResend: the counter resends on
// login when nonzero.
func TestFoodCounterLoginResend(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)
	slot := give(t, p, h.foodID("Shark"))
	h.eat(p, slot)
	sess.varpSends = nil
	h.s.sendFoodEaten(p)
	if len(sess.varpSends) != 1 || sess.varpSends[0] != [2]int{varpFoodEaten, 1} {
		t.Errorf("varp sends = %v, want [[4518 1]]", sess.varpSends)
	}
	p2, sess2 := h.player("bob")
	h.s.sendFoodEaten(p2)
	if len(sess2.varpSends) != 0 {
		t.Errorf("varp sends = %v, want none for a fresh player", sess2.varpSends)
	}
}
