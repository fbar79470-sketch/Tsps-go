package listeners

import (
	"errors"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Phase 52 ground-item and prayer-widget tests: the pickup
// emit gate, the ground-items:take custom event, the
// second-option route, and the prayer-book widget branch,
// grounded in ItemOnGroundManager.ts (pickup 225-248,
// transferPrepared 325-330), PluginManager.ts
// (emitGroundItemPickup 1908-1913, emitGroundItemInteraction
// 1995-2015), SecondGroundItemOptionPacketListener.ts:6-54,
// NetworkBuilder.ts:1033, and PrayerHandler.ts (canUse
// 320-399). Fixtures only: testPlayer, fixtureDefs,
// newManagerStore, and capturingSession come from the
// package's other test files.

// prayerSession is a capturingSession that also records
// varbit sends, so the prayer widget branch's glow sends
// are observable.
type prayerSession struct {
	capturingSession
	varbits [][2]int
}

func (s *prayerSession) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, [2]int{id, value})
}

func groundItemRoute(p *game.Player, msg protocol.GroundItemAction, deps Deps) Outcome {
	drop := func(r DropReason) Outcome { return Outcome{Recognized: true, Reason: r} }
	acted := func() Outcome { return Outcome{Recognized: true, Implemented: true} }
	noAction := func() Outcome { return Outcome{Recognized: true, Reason: ReasonNoAction} }
	return routeGroundItemAction(p, msg, 0, deps, drop, acted, noAction)
}

func widgetRoute(p *game.Player, msg protocol.WidgetAction, deps Deps) Outcome {
	drop := func(r DropReason) Outcome { return Outcome{Recognized: true, Reason: r} }
	acted := func() Outcome { return Outcome{Recognized: true, Implemented: true} }
	noAction := func() Outcome { return Outcome{Recognized: true, Reason: ReasonNoAction} }
	return routeWidgetAction(p, msg, deps, drop, acted, noAction)
}

func standingStack(loc game.Location, itemID, amount int) *game.ItemOnGround {
	return game.NewItemOnGround(game.GroundItemSeenByEveryone, "", loc, itemID, amount, nil, false, -1, false, nil)
}

func TestGroundItemPickupEmitGate(t *testing.T) {
	loc := testPlayer().Location()
	t.Run("handled pickup blocks the transfer", func(t *testing.T) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		store := newManagerStore()
		stack := standingStack(loc, itemPlain, 4)
		store.Register(stack)
		var seen *GroundItemPickupEvent
		hooks := GroundItemHooks{
			EmitGroundItemPickup: func(ev *GroundItemPickupEvent) bool {
				seen = ev
				ev.Handled = true
				return true
			},
		}
		if !pickupItem(p, itemPlain, loc.X, loc.Y, 0, false, 0, store, hooks) {
			t.Fatal("pickupItem returned false, want the walk to start")
		}
		if seen == nil {
			t.Fatal("no pickup event emitted")
		}
		if seen.GroundItemID != itemPlain || seen.ClickType != 1 || seen.GroundItem != stack || !seen.Location.Equals(loc) {
			t.Errorf("pickup event = %+v, want item %d clickType 1 on the stack tile", seen, itemPlain)
		}
		if p.Inventory().GetAmount(itemPlain) != 0 {
			t.Errorf("inventory holds %d plain items after a handled pickup, want 0", p.Inventory().GetAmount(itemPlain))
		}
		if stack.PendingRemoval {
			t.Error("stack deregistered after a handled pickup, want it still standing")
		}
	})
	t.Run("unhandled pickup proceeds", func(t *testing.T) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		store := newManagerStore()
		stack := standingStack(loc, itemPlain, 4)
		store.Register(stack)
		ran := false
		hooks := GroundItemHooks{
			EmitGroundItemPickup: func(ev *GroundItemPickupEvent) bool {
				ran = true
				return false
			},
		}
		if !pickupItem(p, itemPlain, loc.X, loc.Y, 0, false, 0, store, hooks) {
			t.Fatal("pickupItem returned false, want the walk to start")
		}
		if !ran {
			t.Error("pickup hook did not run")
		}
		if p.Inventory().GetAmount(itemPlain) != 4 {
			t.Errorf("inventory holds %d plain items, want 4", p.Inventory().GetAmount(itemPlain))
		}
		if !stack.PendingRemoval {
			t.Error("stack not deregistered after the pickup")
		}
	})
}

func TestGroundItemsTakeEvent(t *testing.T) {
	loc := testPlayer().Location()
	setup := func() (*game.Player, *managerStore, *game.ItemOnGround) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		store := newManagerStore()
		stack := standingStack(loc, itemPlain, 4)
		store.Register(stack)
		return p, store, stack
	}
	takeSink := func(p *game.Player, fn func(ev *GroundItemsTakeEvent)) {
		p.EmitCustomEvent = func(name string, payload any) {
			if name == "ground-items:take" {
				if ev, ok := payload.(*GroundItemsTakeEvent); ok {
					fn(ev)
				}
			}
		}
	}
	t.Run("allow=false credits nothing", func(t *testing.T) {
		p, store, stack := setup()
		var seen *GroundItemsTakeEvent
		takeSink(p, func(ev *GroundItemsTakeEvent) {
			seen = ev
			ev.Allow = false
		})
		if got := transferToInventory(p, stack, store, "pickup"); got != 0 {
			t.Errorf("transferToInventory = %d, want 0 (refused)", got)
		}
		if seen == nil {
			t.Fatal("no ground-items:take event emitted")
		}
		if seen.Source != "pickup" || seen.ItemID != itemPlain || seen.Amount != 4 || seen.Discard != 0 {
			// Allow was set false by the sink above; the
			// pre-refusal payload is what the other fields
			// pin.
			t.Errorf("take event = %+v, want source pickup, item %d, amount 4, discard 0", seen, itemPlain)
		}
		if p.Inventory().GetAmount(itemPlain) != 0 {
			t.Errorf("inventory holds %d plain items after a refused take, want 0", p.Inventory().GetAmount(itemPlain))
		}
		if stack.PendingRemoval {
			t.Error("stack deregistered after a refused take, want it still standing")
		}
	})
	t.Run("reduced amount credits only that much", func(t *testing.T) {
		p, store, stack := setup()
		takeSink(p, func(ev *GroundItemsTakeEvent) { ev.Amount = 1 })
		if got := transferToInventory(p, stack, store, "pickup"); got != 1 {
			t.Errorf("transferToInventory = %d, want 1", got)
		}
		if p.Inventory().GetAmount(itemPlain) != 1 {
			t.Errorf("inventory holds %d plain items, want 1", p.Inventory().GetAmount(itemPlain))
		}
		if stack.Amount != 3 {
			t.Errorf("stack amount = %d, want 3", stack.Amount)
		}
	})
	t.Run("discard removes from the stack without crediting", func(t *testing.T) {
		p, store, stack := setup()
		takeSink(p, func(ev *GroundItemsTakeEvent) {
			ev.Amount = 3
			ev.Discard = 1
		})
		if got := transferToInventory(p, stack, store, "pickup"); got != 3 {
			t.Errorf("transferToInventory = %d, want 3", got)
		}
		if p.Inventory().GetAmount(itemPlain) != 3 {
			t.Errorf("inventory holds %d plain items, want 3", p.Inventory().GetAmount(itemPlain))
		}
		if !stack.PendingRemoval {
			t.Error("stack not deregistered after a 3+1 take of 4, want it gone")
		}
	})
	t.Run("out-of-range amount credits nothing", func(t *testing.T) {
		p, store, stack := setup()
		takeSink(p, func(ev *GroundItemsTakeEvent) { ev.Amount = 99 })
		if got := transferToInventory(p, stack, store, "pickup"); got != 0 {
			t.Errorf("transferToInventory = %d, want 0 (amount out of range)", got)
		}
		if p.Inventory().GetAmount(itemPlain) != 0 {
			t.Errorf("inventory holds %d plain items, want 0", p.Inventory().GetAmount(itemPlain))
		}
	})
	t.Run("error credits nothing", func(t *testing.T) {
		p, store, stack := setup()
		takeSink(p, func(ev *GroundItemsTakeEvent) { ev.Error = errors.New("blocked") })
		if got := transferToInventory(p, stack, store, "pickup"); got != 0 {
			t.Errorf("transferToInventory = %d, want 0 (error set)", got)
		}
	})
	t.Run("telegrab source is carried", func(t *testing.T) {
		p, store, stack := setup()
		var source string
		takeSink(p, func(ev *GroundItemsTakeEvent) { source = ev.Source })
		if got := transferToInventory(p, stack, store, "telegrab"); got != 4 {
			t.Errorf("transferToInventory = %d, want 4", got)
		}
		if source != "telegrab" {
			t.Errorf("take event source = %q, want \"telegrab\"", source)
		}
	})
}

// TestGroundItemsTakenEvent pins the phase-58
// ground-items:taken custom event (ItemOnGroundManager.ts:362):
// fired after a successful credit, with the credited item id,
// the credited amount, and the discarded amount — and never
// fired when the transfer credits nothing.
func TestGroundItemsTakenEvent(t *testing.T) {
	loc := testPlayer().Location()
	setup := func() (*game.Player, *managerStore, *game.ItemOnGround) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		store := newManagerStore()
		stack := standingStack(loc, itemPlain, 4)
		store.Register(stack)
		return p, store, stack
	}
	t.Run("fires after a successful credit", func(t *testing.T) {
		p, store, stack := setup()
		var taken *GroundItemsTakenEvent
		p.EmitCustomEvent = func(name string, payload any) {
			if name == "ground-items:taken" {
				taken, _ = payload.(*GroundItemsTakenEvent)
			}
		}
		if got := transferToInventory(p, stack, store, "pickup"); got != 4 {
			t.Errorf("transferToInventory = %d, want 4", got)
		}
		if taken == nil {
			t.Fatal("no ground-items:taken event emitted")
		}
		if taken.Source != "pickup" || taken.ItemID != itemPlain || taken.Amount != 4 || taken.Discarded != 0 {
			t.Errorf("taken event = %+v, want source pickup, item %d, amount 4, discarded 0", taken, itemPlain)
		}
		if taken.GroundItem != stack || taken.Player != p {
			t.Error("taken event carries the wrong player or ground item")
		}
	})
	t.Run("carries the discard", func(t *testing.T) {
		p, store, stack := setup()
		var taken *GroundItemsTakenEvent
		p.EmitCustomEvent = func(name string, payload any) {
			if name == "ground-items:take" {
				if ev, ok := payload.(*GroundItemsTakeEvent); ok {
					ev.Amount = 3
					ev.Discard = 1
				}
			}
			if name == "ground-items:taken" {
				taken, _ = payload.(*GroundItemsTakenEvent)
			}
		}
		if got := transferToInventory(p, stack, store, "pickup"); got != 3 {
			t.Errorf("transferToInventory = %d, want 3", got)
		}
		if taken == nil {
			t.Fatal("no ground-items:taken event emitted")
		}
		if taken.Amount != 3 || taken.Discarded != 1 {
			t.Errorf("taken event = %+v, want amount 3, discarded 1", taken)
		}
	})
	t.Run("never fires when nothing credits", func(t *testing.T) {
		p, store, stack := setup()
		fired := false
		p.EmitCustomEvent = func(name string, payload any) {
			if name == "ground-items:take" {
				if ev, ok := payload.(*GroundItemsTakeEvent); ok {
					ev.Allow = false
				}
			}
			if name == "ground-items:taken" {
				fired = true
			}
		}
		if got := transferToInventory(p, stack, store, "pickup"); got != 0 {
			t.Errorf("transferToInventory = %d, want 0 (refused)", got)
		}
		if fired {
			t.Error("ground-items:taken fired on a refused transfer, want silence")
		}
	})
}

func TestSecondGroundItemOptionFallback(t *testing.T) {
	loc := testPlayer().Location()
	t.Run("unhandled click sends Nothing interesting happens", func(t *testing.T) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		sess := &capturingSession{}
		p.Session = sess
		store := newManagerStore()
		store.Register(standingStack(loc, itemSearchable, 1))
		msg := protocol.GroundItemAction{ItemID: itemSearchable, X: loc.X, Y: loc.Y, OptionIndex: 2, HasOptionIndex: true}
		if got := groundItemRoute(p, msg, Deps{GroundItems: store}); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("route = %+v, want acted", got)
		}
		if len(sess.gameMessages) != 1 || sess.gameMessages[0] != "Nothing interesting happens." {
			t.Errorf("messages = %v, want [\"Nothing interesting happens.\"]", sess.gameMessages)
		}
	})
	t.Run("handled click sends no message", func(t *testing.T) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		sess := &capturingSession{}
		p.Session = sess
		store := newManagerStore()
		store.Register(standingStack(loc, itemSearchable, 1))
		deps := Deps{GroundItems: store, GroundItemHooks: GroundItemHooks{
			EmitGroundItemClick: func(ev *GroundItemClickEvent) bool {
				if ev.ClickType != 2 || ev.GroundItemID != itemSearchable {
					t.Errorf("click event = %+v, want item %d clickType 2", ev, itemSearchable)
				}
				ev.Handled = true
				return true
			},
		}}
		msg := protocol.GroundItemAction{ItemID: itemSearchable, X: loc.X, Y: loc.Y, OptionIndex: 2, HasOptionIndex: true}
		if got := groundItemRoute(p, msg, deps); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("route = %+v, want acted", got)
		}
		if len(sess.gameMessages) != 0 {
			t.Errorf("messages = %v, want none (click handled)", sess.gameMessages)
		}
	})
	t.Run("no operable stack returns silently", func(t *testing.T) {
		p := testPlayer()
		p.SetItemDefinitions(fixtureDefs())
		store := newManagerStore()
		msg := protocol.GroundItemAction{ItemID: itemSearchable, X: loc.X, Y: loc.Y, OptionIndex: 2, HasOptionIndex: true}
		if got := groundItemRoute(p, msg, Deps{GroundItems: store}); got != (Outcome{Recognized: true, Reason: ReasonNoAction}) {
			t.Errorf("route = %+v, want noAction", got)
		}
	})
}

func TestPrayerWidgetBranch(t *testing.T) {
	routed := func(p *game.Player, groupID, childID int) Outcome {
		return widgetRoute(p, protocol.WidgetAction{GroupID: groupID, ChildID: childID}, Deps{})
	}
	t.Run("protect from melee activates with glow", func(t *testing.T) {
		p := testPlayer()
		p.Skills().SetMaxLevel(game.SkillPrayer, 99)
		p.Skills().SetCurrentLevel(game.SkillPrayer, 99, false)
		sess := &prayerSession{}
		p.Session = sess
		if got := routed(p, 541, 5623); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("route = %+v, want acted", got)
		}
		if !game.PrayerActive(&p.Mobile, game.PrayerProtectFromMelee) {
			t.Error("Protect from Melee not active after the tab click")
		}
		if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{4118, 1} {
			t.Errorf("varbits = %v, want [[4118 1]]", sess.varbits)
		}
	})
	t.Run("toggle off deactivates", func(t *testing.T) {
		p := testPlayer()
		p.Skills().SetMaxLevel(game.SkillPrayer, 99)
		p.Skills().SetCurrentLevel(game.SkillPrayer, 99, false)
		sess := &prayerSession{}
		p.Session = sess
		if got := routed(p, 541, 5623); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("first route = %+v, want acted", got)
		}
		sess.varbits = nil
		if got := routed(p, 541, 5623); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("second route = %+v, want acted", got)
		}
		if game.PrayerActive(&p.Mobile, game.PrayerProtectFromMelee) {
			t.Error("Protect from Melee still active after the second click")
		}
		if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{4118, 0} {
			t.Errorf("varbits = %v, want [[4118 0]]", sess.varbits)
		}
	})
	t.Run("level gate refuses with message and glow off", func(t *testing.T) {
		p := testPlayer()
		p.Skills().SetMaxLevel(game.SkillPrayer, 1)
		p.Skills().SetCurrentLevel(game.SkillPrayer, 1, false)
		sess := &prayerSession{}
		p.Session = sess
		if got := routed(p, 541, 5623); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("route = %+v, want acted (refusal still claims the click)", got)
		}
		if game.PrayerActive(&p.Mobile, game.PrayerProtectFromMelee) {
			t.Error("Protect from Melee active after a refused click")
		}
		if len(sess.gameMessages) != 1 || sess.gameMessages[0] != "You need a Prayer level of at least 43 to use Protect from Melee." {
			t.Errorf("messages = %v, want the level message", sess.gameMessages)
		}
		if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{4118, 0} {
			t.Errorf("varbits = %v, want [[4118 0]]", sess.varbits)
		}
	})
	t.Run("red skull protect item refuses silently", func(t *testing.T) {
		p := testPlayer()
		p.Skills().SetMaxLevel(game.SkillPrayer, 99)
		p.Skills().SetCurrentLevel(game.SkillPrayer, 99, false)
		p.SetSkullTimer(600)
		p.SetSkullType(game.SkullTypeRed)
		sess := &prayerSession{}
		p.Session = sess
		if got := routed(p, 541, 5617); got != (Outcome{Recognized: true, Implemented: true}) {
			t.Fatalf("route = %+v, want acted", got)
		}
		if game.PrayerActive(&p.Mobile, game.PrayerProtectItem) {
			t.Error("Protect Item active after a red-skull refusal")
		}
		if len(sess.gameMessages) != 0 {
			t.Errorf("messages = %v, want none (silent refusal)", sess.gameMessages)
		}
		if len(sess.varbits) != 1 || sess.varbits[0] != [2]int{4112, 0} {
			t.Errorf("varbits = %v, want [[4112 0]]", sess.varbits)
		}
	})
	t.Run("unmapped prayer-group child falls through", func(t *testing.T) {
		p := testPlayer()
		if got := routed(p, 541, 9999); got != (Outcome{Recognized: true, Reason: ReasonNoAction}) {
			t.Errorf("route = %+v, want noAction (fall through)", got)
		}
	})
	t.Run("prayer button on another group falls through", func(t *testing.T) {
		p := testPlayer()
		if got := routed(p, 542, 5623); got != (Outcome{Recognized: true, Reason: ReasonNoAction}) {
			t.Errorf("route = %+v, want noAction (fall through)", got)
		}
	})
}

// notedDefs189 adds a note form for itemPlain (Phase 189
// ground-items:reward test).
type notedDefs189 struct{ fakeDefs }

func (notedDefs189) IsNoted(id int) bool { return id == itemPlain+1000 }
func (notedDefs189) NoteID(id int) int {
	if id == itemPlain {
		return itemPlain + 1000
	}
	return -1
}

// TestGroundItemsRewardEvent pins the Phase 189 gap fix:
// a handler setting Noted credits the bank note.
func TestGroundItemsRewardEvent(t *testing.T) {
	loc := testPlayer().Location()
	p := testPlayer()
	p.SetItemDefinitions(notedDefs189{fixtureDefs()})
	store := newManagerStore()
	stack := standingStack(loc, itemPlain, 4)
	store.Register(stack)
	var seen *GroundItemsRewardEvent
	p.EmitCustomEvent = func(name string, payload any) {
		if name == "ground-items:reward" {
			if ev, ok := payload.(*GroundItemsRewardEvent); ok {
				seen = ev
				ev.Noted = true
			}
		}
	}
	if got := transferToInventory(p, stack, store, "pickup"); got != 4 {
		t.Fatalf("transferToInventory = %d, want 4", got)
	}
	if seen == nil || seen.Source != "pickup" || seen.ItemID != itemPlain {
		t.Fatalf("reward event = %+v", seen)
	}
	if p.Inventory().GetAmount(itemPlain+1000) != 4 || p.Inventory().GetAmount(itemPlain) != 0 {
		t.Fatalf("inventory plain=%d noted=%d, want 0/4",
			p.Inventory().GetAmount(itemPlain), p.Inventory().GetAmount(itemPlain+1000))
	}
}
