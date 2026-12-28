package farming

import (
	"fmt"
	"sort"
	"strconv"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Vault is the Go port of Vault.Farming.js (528 lines): the
// Farming Guild seed vault — 104 ordered slots of seeds and
// saplings, quantity/favourites/lock settings, deposit and
// withdraw, and the bank-side lock editor popup.
//
// Deviations from TS, all recorded in the plan §6:
//   - the Bank PIN guard is a no-op (no Bank PIN in Go);
//   - ultimate-ironman is never detected (no Go
//     "ironman:mode" answerer), so the vault always opens;
//   - examine on op 10 sends the plain cache examine text
//     (the seed-box precedent), not the ExaminePrice line;
//   - planting from the vault only happens through
//     auto-harvest replanting, which never runs in Go, so
//     vaultRefreshOpen has no Go caller yet.

const (
	// vaultCapacity is the vault's slot count (Vault
	// CAPACITY): 104.
	vaultCapacity = 104
	// vaultCategoryParam is the seed-category item param
	// (Vault CATEGORY_PARAM): 709.
	vaultCategoryParam = 709
	// vaultContractParam is the contract-type item param
	// (Vault sync's params?.get(895)).
	vaultContractParam = 895
	// vaultMaxAmount is the largest single balance
	// (Vault MAX_AMOUNT): 2^31-1.
	vaultMaxAmount = 2147483647
	// vaultSlotMask bounds the inventory lock bitmask
	// (Vault SLOT_MASK): (1 << 28) - 1.
	vaultSlotMask = (1 << 28) - 1
	// ifaceBankSideLocks is the bank-side lock editor
	// interface (Vault lockPopup): 906.
	ifaceBankSideLocks = 906
)

// vaultSession is one player's open seed vault (Vault
// SESSIONS): the farm, the vault loc (guild case), the
// anywhere flag (content that carries the vault), and
// whether the lock editor popup is open.
type vaultSession struct {
	farm     map[string]any
	loc      game.Location
	anywhere bool
	popup    bool
}

// vaultEligible reports whether an item may live in the
// vault (Vault eligible): a plain (unnoted,
// non-placeholder) item whose category param is 1..11.
func (s *shared) vaultEligible(id int) bool {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return false
	}
	if id <= 0 || id >= s.tables.defs.GetCounts().Items {
		return false
	}
	def := s.tables.defs.GetItem(id)
	if def == nil {
		return false
	}
	if def.NoteTemplate >= 0 || def.PlaceholderTemplate >= 0 {
		return false
	}
	category, ok := cache.ParamInt(def.Params, vaultCategoryParam)
	return ok && category >= 1 && category <= 11
}

// vaultPlain returns the unnoted form of an item (Vault
// plain): a noted item's note, else the id itself.
func (s *shared) vaultPlain(id int) int {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return -1
	}
	if id <= 0 || id >= s.tables.defs.GetCounts().Items {
		return -1
	}
	def := s.tables.defs.GetItem(id)
	if def == nil {
		return -1
	}
	if def.NoteTemplate >= 0 {
		return def.Note
	}
	return id
}

// vaultHeld returns a farm's stored count of an item
// (Vault held): the vault map entry, clamped to
// 0..MAX_AMOUNT.
func vaultHeld(farm map[string]any, id int) int {
	if farm == nil {
		return 0
	}
	n := numInt(farmVault(farm)[strconv.Itoa(id)])
	if n < 0 || n > vaultMaxAmount {
		return 0
	}
	return n
}

// vaultOrder returns the farm's 104-slot vault order,
// creating it when absent.
func vaultOrder(farm map[string]any) []any {
	if farm == nil {
		return nil
	}
	if raw, ok := farm["vaultOrder"].([]any); ok && len(raw) == vaultCapacity {
		return raw
	}
	order := make([]any, vaultCapacity)
	farm["vaultOrder"] = order
	return order
}

// vaultSettings returns the farm's vault settings,
// creating them when absent.
func vaultSettings(farm map[string]any) map[string]any {
	if farm == nil {
		return nil
	}
	if raw, ok := farm["vaultSettings"].(map[string]any); ok && raw != nil {
		return raw
	}
	settings := map[string]any{
		"quantity":    1,
		"custom":      0,
		"favourites":  []any{},
		"locks":       0,
		"ignoreLocks": false,
		"showLockOps": false,
	}
	farm["vaultSettings"] = settings
	return settings
}

// vaultFavourites reads the settings' favourite ids.
func vaultFavourites(settings map[string]any) []int {
	if settings == nil {
		return nil
	}
	raw, _ := settings["favourites"].([]any)
	var out []int
	for _, value := range raw {
		if id := numInt(value); id > 0 {
			out = append(out, id)
		}
	}
	return out
}

// vaultSetFavourites writes the settings' favourite ids.
func vaultSetFavourites(settings map[string]any, favourites []int) {
	if settings == nil {
		return
	}
	raw := make([]any, len(favourites))
	for i, id := range favourites {
		raw[i] = id
	}
	settings["favourites"] = raw
}

// vaultPrepare normalises a farm's vault state (Vault
// prepare): the vault and settings maps, sane quantity/
// custom/locks, eligible de-duplicated favourites (max 8),
// and an order holding each stored kind once.
func (s *shared) vaultPrepare(farm map[string]any) {
	if farm == nil {
		return
	}
	farmVault(farm)
	settings := vaultSettings(farm)
	if quantity := numInt(settings["quantity"]); quantity <= 0 || quantity > vaultMaxAmount {
		settings["quantity"] = 1
	}
	if custom := numInt(settings["custom"]); custom < 0 || custom > vaultMaxAmount {
		settings["custom"] = 0
	}
	if locks := numInt(settings["locks"]); locks < 0 || locks > vaultSlotMask {
		settings["locks"] = 0
	}
	seen := map[int]bool{}
	var favourites []int
	for _, id := range vaultFavourites(settings) {
		if s.vaultEligible(id) && !seen[id] {
			seen[id] = true
			favourites = append(favourites, id)
		}
	}
	if len(favourites) > 8 {
		favourites = favourites[:8]
	}
	vaultSetFavourites(settings, favourites)
	order := make([]any, vaultCapacity)
	for i := 0; i < vaultCapacity; i++ {
		if raw, ok := farm["vaultOrder"].([]any); ok && i < len(raw) {
			if id := numInt(raw[i]); s.vaultEligible(id) && !seen[id] {
				seen[id] = true
				order[i] = id
			}
		}
	}
	vault := farmVault(farm)
	for key := range vault {
		id, err := strconv.Atoi(key)
		if err != nil || !s.vaultEligible(id) || vaultHeld(farm, id) <= 0 || seen[id] {
			continue
		}
		for i := 0; i < vaultCapacity; i++ {
			if order[i] == nil {
				order[i] = id
				seen[id] = true
				break
			}
		}
	}
	farm["vaultOrder"] = order
}

// vaultRecoverLegacy returns old vault contents to the
// inventory (Vault recoverLegacy): the old deposit
// producer stored category-less crop seeds/saplings in the
// vault, which the native scripts cannot display.
func (s *shared) vaultRecoverLegacy(p *game.Player, farm map[string]any) {
	if p == nil || farm == nil || p.Inventory() == nil {
		return
	}
	vault := farmVault(farm)
	moved := false
	remaining := false
	keys := make([]string, 0, len(vault))
	for key := range vault {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		id, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		balance := vaultHeld(farm, id)
		if balance <= 0 || s.vaultEligible(id) || s.vaultPlain(id) != id {
			continue
		}
		isCrop := false
		for _, crop := range s.tables.Crops {
			if crop != nil && (crop.Seed == id || crop.Sapling == id) {
				isCrop = true
				break
			}
		}
		if !isCrop {
			continue
		}
		item := game.NewItem(id, balance)
		amount := minInt(balance, p.Inventory().GetAddableAmount(item))
		if amount > 0 {
			p.Inventory().AddItem(game.NewItem(id, amount))
			vault[key] = balance - amount
			moved = true
			p.SendMessage(fmt.Sprintf("%d %s returned from your old Seed Vault storage.", amount, s.itemName(id)))
		}
		if vaultHeld(farm, id) > 0 {
			remaining = true
		}
	}
	if moved {
		p.Inventory().RefreshItems()
		s.dirty[p] = true
	}
	if remaining {
		p.SendMessage("Make room in your inventory and reopen the Seed Vault to recover the remaining old items.")
	}
}

// vaultSync sends a farm's vault state to the client
// (Vault sync): the contract varbits, the seed_vault
// inventory, the quantity varps, the lock varbits and
// the eight favourite varbits.
func (s *shared) vaultSync(p *game.Player) {
	if p == nil || s == nil || s.tables == nil {
		return
	}
	farm := s.farmFor(p)
	s.vaultPrepare(farm)
	settings := vaultSettings(farm)
	order := vaultOrder(farm)
	contractType := 0
	complete := false
	if contract, ok := farm["contract"].(map[string]any); ok && contract != nil {
		if crop := s.tables.Crops[stString(contract, "crop")]; crop != nil {
			if def := s.tables.defs.GetItem(crop.Seed); def != nil {
				if value, ok := cache.ParamInt(def.Params, vaultContractParam); ok {
					contractType = value
				}
			}
		}
		complete = stBool(contract, "complete")
	}
	sendVarbit(p, s.tables.VarbitID("farmguild_contract_type"), contractType)
	sendVarbit(p, s.tables.VarbitID("farmguild_contract_complete"), boolToInt(complete))
	if sender, ok := p.Session.(inventorySender); ok {
		slots := make([]protocol.ItemSlot, 0, vaultCapacity)
		for i, raw := range order {
			id := numInt(raw)
			if id <= 0 {
				continue
			}
			count := vaultHeld(farm, id)
			display := id
			amount := count
			if count == 0 {
				if def := s.tables.defs.GetItem(id); def != nil && def.Placeholder >= 0 {
					display = def.Placeholder
				}
				amount = 1
			}
			slots = append(slots, protocol.ItemSlot{Slot: i, ItemID: display, Quantity: amount})
		}
		sender.SendInventory(s.tables.InventoryID("seed_vault"), vaultCapacity, slots)
	}
	sendVarp(p, s.tables.VarpID("seed_vault_selected_qty"), numInt(settings["quantity"]))
	sendVarp(p, s.tables.VarpID("seed_vault_requested_qty"), numInt(settings["custom"]))
	sendVarbit(p, s.tables.VarbitID("bank_side_slot_overview"), numInt(settings["locks"]))
	sendVarbit(p, s.tables.VarbitID("bank_side_slot_ignoreinvlocks"), boolToInt(stBool(settings, "ignoreLocks")))
	sendVarbit(p, s.tables.VarbitID("bank_side_slot_showop"), boolToInt(stBool(settings, "showLockOps")))
	favourites := vaultFavourites(settings)
	for i := 0; i < 8; i++ {
		slot := -1
		if i < len(favourites) {
			for j, raw := range order {
				if numInt(raw) == favourites[i] {
					slot = j
					break
				}
			}
		}
		if slot < 0 {
			slot = 255
		}
		sendVarbit(p, s.tables.VarbitID(fmt.Sprintf("seed_vault_fave%d", i+1)), slot)
	}
}

// vaultNear reports whether the player may use the vault
// (Vault near): standing, and within 5 tiles of it
// (`anywhere`: content that carries it).
func vaultNear(p *game.Player, loc game.Location, anywhere bool) bool {
	if p == nil {
		return false
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		p.Status() == game.PlayerStatusNone &&
		!p.NeedsPlacement &&
		!p.Teleporting() &&
		p.ForceMovement() == nil &&
		(anywhere || p.Location().IsWithinDistance(loc, 5))
}

// vaultCurrent returns the player's live vault session
// (Vault current): same farm, still near, the seed_vault
// interface open with both its panels mounted.
func (s *shared) vaultCurrent(p *game.Player) *vaultSession {
	if p == nil {
		return nil
	}
	session := s.vaultSessions[p]
	if session == nil {
		return nil
	}
	sender, ok := p.Session.(interfaceSender)
	if !ok {
		return nil
	}
	if !sameMap(session.farm, s.farmFor(p)) || !vaultNear(p, session.loc, session.anywhere) ||
		p.GetInterfaceId() != ifaceSeedVault ||
		!sender.IsSubInterfaceOpen(ifaceSeedVault) ||
		!sender.IsSubInterfaceOpen(ifaceSeedVaultDeposit) {
		return nil
	}
	return session
}

// vaultGuarded reports whether the vault may act (Vault
// guarded): the session is current. The Bank PIN guard is
// a no-op in Go (no Bank PIN), so no prompt ever blocks it.
func (s *shared) vaultGuarded(p *game.Player, session *vaultSession) bool {
	return session != nil && s.vaultCurrent(p) == session
}

// vaultRefreshOpen refreshes an already-open vault (Vault
// refreshOpen): it never opens one. It has no Go caller
// yet — planting from the vault only happens through
// auto-harvest replanting, which never runs in Go.
func (s *shared) vaultRefreshOpen(p *game.Player) {
	if s.vaultCurrent(p) != nil {
		s.vaultSync(p)
	}
}

// vaultChanged refreshes the inventory and the vault after
// a change (Vault changed), and marks the farm dirty.
func (s *shared) vaultChanged(p *game.Player) {
	if p == nil {
		return
	}
	if inv := p.Inventory(); inv != nil {
		inv.RefreshItems()
	}
	s.vaultSync(p)
	s.dirty[p] = true
}

// vaultLocNear finds the seed vault loc near the player
// (the guild case of openVault): the kebos seed vault
// within 5 tiles, or false.
func (s *shared) vaultLocNear(p *game.Player) (game.Location, bool) {
	if p == nil || s == nil || s.api == nil || s.tables == nil {
		return game.Location{}, false
	}
	id := s.tables.LocID("kebos_farming_guild_seed_vault")
	if id < 0 {
		return game.Location{}, false
	}
	mgr := s.api.GetObjectManager()
	if mgr == nil {
		return game.Location{}, false
	}
	pos := p.Location()
	for dx := -5; dx <= 5; dx++ {
		for dy := -5; dy <= 5; dy++ {
			loc := game.Location{X: pos.X + dx, Y: pos.Y + dy, Z: pos.Z}
			for _, object := range mgr.MapObjectsAt(loc) {
				if object != nil && object.ID() == id {
					return loc, true
				}
			}
		}
	}
	return game.Location{}, false
}

// openVault opens the seed vault (Vault open): at the
// nearby guild vault, or anywhere with `anywhere` (the
// "farming:open-seed-vault" event).
func (s *shared) openVault(p *game.Player, anywhere bool) {
	if p == nil || !s.tablesOK() {
		return
	}
	loc := game.Location{}
	if !anywhere {
		found := false
		loc, found = s.vaultLocNear(p)
		if !found {
			return
		}
	}
	if playerBusy(p) && s.vaultCurrent(p) == nil {
		return
	}
	farm := s.farmFor(p)
	s.vaultRecoverLegacy(p, farm)
	s.vaultSessions[p] = &vaultSession{farm: farm, loc: loc, anywhere: anywhere}
	p.SetEnteredAmountAction(nil)
	s.vaultSync(p)
	sender, ok := p.Session.(interfaceSender)
	if !ok {
		return
	}
	sender.SendInterfaceScriptWithArgs(917, game.ClientScriptInt(-1), game.ClientScriptInt(-2))
	p.SetInterfaceId(ifaceSeedVault)
	sender.SendInterface(ifaceSeedVault)
	sideModal := s.tables.ComponentID("toplevel_osrs_stretch:sidemodal")
	if sideModal >= 0 {
		sender.SendSubInterface(sideModal, ifaceSeedVaultDeposit, 0)
	}
	sendVarbit(p, s.tables.VarbitID("seed_vault_category"), 12)
	flags := 2046 | (3 << 17) | (1 << 20)
	for _, name := range []string{"seed_vault:obj_list", "seed_vault:text_list"} {
		if uid := s.tables.ComponentID(name); uid >= 0 {
			sender.SendInterfaceFlagsRange(uid, 0, vaultCapacity-1, flags)
		}
	}
	if uid := s.tables.ComponentID("seed_vault:category_list"); uid >= 0 {
		sender.SendInterfaceFlagsRange(uid, 0, 12, 1<<1)
	}
	if uid := s.tables.ComponentID("seed_vault_deposit:inv"); uid >= 0 {
		sender.SendInterfaceFlagsRange(uid, 0, 27, 254|(1<<9)|(1<<10))
	}
	if inv := p.Inventory(); inv != nil {
		inv.RefreshItems()
	}
}

// vaultDeposit moves seeds/saplings into the vault (Vault
// deposit): one inventory slot (`slot` >= 0), or every
// unlocked slot (`slot` < 0). `expected` guards the
// slot against changing between prompt and answer.
func (s *shared) vaultDeposit(p *game.Player, session *vaultSession, requested, slot int, expected game.Item, expectedID int) {
	if p == nil || session == nil || !s.vaultGuarded(p, session) {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	if slot >= 0 {
		current := inv.ForSlot(slot)
		if current.ID() != expectedID || current.Amount() != expected.Amount() {
			return
		}
	}
	farm := session.farm
	settings := vaultSettings(farm)
	balances := map[string]any{}
	for key, value := range farmVault(farm) {
		balances[key] = value
	}
	order := make([]any, vaultCapacity)
	copy(order, vaultOrder(farm))
	items := inv.Items()
	moved := 0
	for i, item := range items {
		if slot >= 0 && i != slot {
			continue
		}
		if slot < 0 && !stBool(settings, "ignoreLocks") && numInt(settings["locks"])&(1<<i) != 0 {
			continue
		}
		if item.ID() <= 0 || item.Amount() <= 0 || len(item.Meta()) > 0 {
			continue
		}
		id := s.vaultPlain(item.ID())
		if !s.vaultEligible(id) {
			continue
		}
		index := -1
		for j, raw := range order {
			if numInt(raw) == id {
				index = j
				break
			}
		}
		if index < 0 {
			for j, raw := range order {
				if raw == nil {
					index = j
					break
				}
			}
		}
		if index < 0 {
			continue
		}
		balance := numInt(balances[strconv.Itoa(id)])
		if balance < 0 || balance > vaultMaxAmount {
			balance = 0
		}
		count := minInt(minInt(item.Amount(), requested), vaultMaxAmount-balance)
		if count <= 0 {
			continue
		}
		order[index] = id
		balances[strconv.Itoa(id)] = balance + count
		if item.Amount()-count <= 0 {
			inv.SetItem(i, game.NewItem(-1, 0))
		} else {
			item.SetAmount(item.Amount() - count)
			inv.SetItem(i, item)
		}
		moved += count
	}
	if moved > 0 {
		farm["vault"] = balances
		farm["vaultOrder"] = order
		s.vaultChanged(p)
		if slot < 0 {
			p.SendMessage("All of your seeds and saplings were deposited.")
		}
	} else {
		p.SendMessage("No eligible seeds or saplings could be deposited.")
	}
}

// vaultWithdraw takes seeds/saplings out of the vault
// (Vault withdraw), noted when `noted`.
func (s *shared) vaultWithdraw(p *game.Player, session *vaultSession, id, requested int, noted bool) {
	if p == nil || session == nil || !s.vaultGuarded(p, session) || !s.vaultEligible(id) {
		return
	}
	inv := p.Inventory()
	if inv == nil {
		return
	}
	itemID := id
	if noted {
		def := s.tables.defs.GetItem(id)
		if def == nil || def.Note < 0 {
			return
		}
		itemID = def.Note
	}
	item := game.NewItem(itemID, minInt(vaultHeld(session.farm, id), requested))
	count := minInt(item.Amount(), inv.GetAddableAmount(item))
	if count <= 0 {
		p.SendMessage("Your inventory is too full to hold any more items.")
		return
	}
	inv.AddItem(game.NewItem(itemID, count))
	farmVault(session.farm)[strconv.Itoa(id)] = vaultHeld(session.farm, id) - count
	s.vaultChanged(p)
}

// vaultPrompt prompts for a transfer amount (Vault prompt):
// the custom amount is stored, and also becomes the
// selected quantity when `select`.
func (s *shared) vaultPrompt(p *game.Player, session *vaultSession, selectQty bool, done func(int)) {
	if p == nil || session == nil || done == nil {
		return
	}
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			if p.GetEnteredAmountAction() != action {
				return
			}
			p.SetEnteredAmountAction(nil)
			if !s.vaultGuarded(p, session) || amount <= 0 {
				return
			}
			amount = minInt(vaultMaxAmount, amount)
			settings := vaultSettings(session.farm)
			settings["custom"] = amount
			if selectQty {
				settings["quantity"] = amount
			}
			done(amount)
			s.vaultSync(p)
		},
	}
	p.SetEnteredAmountAction(action)
	if sender, ok := p.Session.(packetSender); ok {
		sender.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{protocol.ScriptArgString("How many would you like to transfer?")}))
	}
}

// vaultForget clears one vault order slot (Vault forget),
// dropping the kind from the favourites too.
func vaultForget(farm map[string]any, slot int) {
	if farm == nil || slot < 0 || slot >= vaultCapacity {
		return
	}
	order := vaultOrder(farm)
	id := numInt(order[slot])
	order[slot] = nil
	farm["vaultOrder"] = order
	if id <= 0 {
		return
	}
	settings := vaultSettings(farm)
	kept := []int{}
	for _, favourite := range vaultFavourites(settings) {
		if favourite != id {
			kept = append(kept, favourite)
		}
	}
	vaultSetFavourites(settings, kept)
}

// vaultLockPopup opens the bank-side lock editor (Vault
// lockPopup): script 7784 builds it in the popup host.
func (s *shared) vaultLockPopup(p *game.Player, session *vaultSession) {
	if p == nil || session == nil {
		return
	}
	session.popup = true
	sender, ok := p.Session.(interfaceSender)
	if !ok {
		return
	}
	popup := s.tables.ComponentID("seed_vault:popup")
	if popup >= 0 {
		sender.SendSubInterface(popup, ifaceBankSideLocks, 0)
		sender.SendClientScript(7784, game.ClientScriptInt(popup))
	}
	if uid := s.tables.ComponentID("bank_side_locks:slots"); uid >= 0 {
		sender.SendInterfaceFlagsRange(uid, 0, 27, 1<<1)
	}
	for _, name := range []string{"bank_side_locks:ignorelocks", "bank_side_locks:extraoptions", "bank_side_locks:done"} {
		if uid := s.tables.ComponentID(name); uid >= 0 {
			sender.SendInterfaceFlagsRange(uid, -1, -1, 1<<1)
		}
	}
}

// vaultLockClick handles a click in the lock editor (Vault
// lockClick): op 1 only, while the popup is open.
func (s *shared) vaultLockClick(p *game.Player, session *vaultSession, buttonID, slot, action int) {
	if p == nil || session == nil || !session.popup || action != 1 {
		return
	}
	sender, ok := p.Session.(interfaceSender)
	if !ok || !sender.IsSubInterfaceOpen(ifaceBankSideLocks) {
		return
	}
	settings := vaultSettings(session.farm)
	switch {
	case buttonID == s.tables.ComponentID("bank_side_locks:done"):
		session.popup = false
		if popup := s.tables.ComponentID("seed_vault:popup"); popup >= 0 {
			sender.CloseSubInterface(popup)
		}
	case buttonID == s.tables.ComponentID("bank_side_locks:slots"):
		if stBool(settings, "ignoreLocks") || slot < 0 || slot >= 28 {
			return
		}
		settings["locks"] = numInt(settings["locks"]) ^ (1 << slot)
		s.vaultChanged(p)
	case buttonID == s.tables.ComponentID("bank_side_locks:ignorelocks"):
		settings["ignoreLocks"] = !stBool(settings, "ignoreLocks")
		s.vaultChanged(p)
	case buttonID == s.tables.ComponentID("bank_side_locks:extraoptions"):
		settings["showLockOps"] = !stBool(settings, "showLockOps")
		s.vaultChanged(p)
	}
}

// vaultOp returns a widget click's op: OpID when present,
// else the action (the seedBoxOp form).
func vaultOp(event *plugins.InterfaceActionClickEvent) int {
	if event.HasOpID {
		return event.OpID
	}
	return event.Action
}

// vaultButton handles simple clicks on the vault
// interfaces (Vault click, button form): quantity buttons,
// the X prompt, deposit-all, the search box, the lock menu
// and the lock editor's buttons.
func (s *shared) vaultButton(event *plugins.ButtonClickEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	session := s.vaultCurrent(p)
	if session == nil || !s.vaultGuarded(p, session) {
		return
	}
	settings := vaultSettings(session.farm)
	if event.ButtonID == s.tables.ComponentID("seed_vault:search") {
		p.SetEnteredAmountAction(nil)
		return
	}
	if event.ButtonID == s.tables.ComponentID("seed_vault:lock_menu") {
		s.vaultLockPopup(p, session)
		return
	}
	quantities := []struct {
		name     string
		quantity int
	}{
		{"x1", 1}, {"x5", 5}, {"x10", 10}, {"xall", vaultMaxAmount},
	}
	for _, entry := range quantities {
		if event.ButtonID == s.tables.ComponentID("seed_vault:"+entry.name) {
			settings["quantity"] = entry.quantity
			s.vaultChanged(p)
			return
		}
	}
	if event.ButtonID == s.tables.ComponentID("seed_vault:xx") {
		if numInt(settings["custom"]) == 0 {
			s.vaultPrompt(p, session, true, func(int) { s.vaultChanged(p) })
		} else {
			settings["quantity"] = numInt(settings["custom"])
			s.vaultChanged(p)
		}
		return
	}
	if event.ButtonID == s.tables.ComponentID("seed_vault:deposit_all") {
		s.vaultDeposit(p, session, vaultMaxAmount, -1, game.NewItem(-1, 0), -1)
		return
	}
	if group := event.ButtonID >> 16; group == ifaceBankSideLocks {
		s.vaultLockClick(p, session, event.ButtonID, -1, 1)
	}
}

// vaultWidgetAction handles widget-action clicks on the
// vault interfaces (Vault click, widget form): category
// selection, vault-slot withdraw/favourite/forget, and
// deposit-slot deposit/lock-toggle.
func (s *shared) vaultWidgetAction(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	p := event.Player
	session := s.vaultCurrent(p)
	if session == nil || !s.vaultGuarded(p, session) {
		return
	}
	farm := session.farm
	settings := vaultSettings(farm)
	op := vaultOp(event)
	if op < 1 || op > 10 {
		return
	}
	if event.GroupID == ifaceBankSideLocks {
		s.vaultLockClick(p, session, event.ButtonID, event.Slot, op)
		return
	}
	if event.GroupID == ifaceSeedVault {
		if event.ButtonID == s.tables.ComponentID("seed_vault:category_list") {
			offset := 0
			if getVarbit(p, s.tables.VarbitID("farmguild_contract_type")) > 0 &&
				getVarbit(p, s.tables.VarbitID("farmguild_contract_complete")) == 0 {
				offset = 1
			}
			category := event.Slot - offset
			if event.Slot == 0 && offset == 1 {
				category = 12
			}
			if op == 1 && category >= 0 && category <= 12 {
				sendVarbit(p, s.tables.VarbitID("seed_vault_category"), category)
			}
			return
		}
		if event.ButtonID != s.tables.ComponentID("seed_vault:obj_list") &&
			event.ButtonID != s.tables.ComponentID("seed_vault:text_list") {
			return
		}
		if event.Slot < 0 || event.Slot >= vaultCapacity {
			return
		}
		order := vaultOrder(farm)
		id := numInt(order[event.Slot])
		if id <= 0 {
			return
		}
		count := vaultHeld(farm, id)
		displayed := id
		if count == 0 {
			if def := s.tables.defs.GetItem(id); def != nil && def.Placeholder >= 0 {
				displayed = def.Placeholder
			}
		}
		if event.HasItemID && event.ItemID != displayed {
			return
		}
		if op == 10 {
			if def := s.tables.defs.GetItem(id); def != nil && def.Examine != nil {
				p.SendMessage(*def.Examine)
			}
			return
		}
		if count == 0 {
			if op == 8 {
				vaultForget(farm, event.Slot)
			} else if op == 9 {
				for i := 0; i < vaultCapacity; i++ {
					if numInt(order[i]) > 0 && vaultHeld(farm, numInt(order[i])) == 0 {
						vaultForget(farm, i)
					}
				}
			} else {
				return
			}
			s.vaultChanged(p)
			return
		}
		if op == 8 {
			favourites := vaultFavourites(settings)
			found := -1
			for i, favourite := range favourites {
				if favourite == id {
					found = i
					break
				}
			}
			if found >= 0 {
				favourites = append(favourites[:found], favourites[found+1:]...)
			} else if len(favourites) < 8 {
				favourites = append(favourites, id)
			}
			vaultSetFavourites(settings, favourites)
			s.vaultChanged(p)
			return
		}
		if op == 6 {
			s.vaultPrompt(p, session, false, func(n int) {
				s.vaultWithdraw(p, session, id, n, false)
			})
			return
		}
		quantities := []int{numInt(settings["quantity"]), 1, 5, 10, numInt(settings["custom"]), 0, vaultMaxAmount}
		requested := quantities[op-1]
		if requested > 0 {
			s.vaultWithdraw(p, session, id, requested, op == 9)
		}
		return
	}
	if event.GroupID == ifaceSeedVaultDeposit {
		if event.ButtonID != s.tables.ComponentID("seed_vault_deposit:inv") {
			return
		}
		inv := p.Inventory()
		if inv == nil || event.Slot < 0 || event.Slot >= inv.Capacity() {
			return
		}
		if op == 9 {
			if !stBool(settings, "ignoreLocks") && stBool(settings, "showLockOps") {
				settings["locks"] = numInt(settings["locks"]) ^ (1 << event.Slot)
				s.vaultChanged(p)
			}
			return
		}
		item := inv.ForSlot(event.Slot)
		if item.ID() <= 0 || (event.HasItemID && event.ItemID != item.ID()) {
			return
		}
		if op == 10 {
			if def := s.tables.defs.GetItem(item.ID()); def != nil && def.Examine != nil {
				p.SendMessage(*def.Examine)
			}
			return
		}
		if op == 6 {
			original := item.ID()
			s.vaultPrompt(p, session, false, func(n int) {
				s.vaultDeposit(p, session, n, event.Slot, item, original)
			})
			return
		}
		quantities := []int{numInt(settings["quantity"]), 1, 5, 10, numInt(settings["custom"]), 0, vaultMaxAmount}
		requested := quantities[op-1]
		if requested > 0 {
			s.vaultDeposit(p, session, requested, event.Slot, item, item.ID())
		}
	}
}

// vaultDrag swaps two vault order slots on a drag (Vault
// drag): the seed_vault obj/text lists only. It reports
// whether the drag was on the vault lists (claimed), even
// when the session check fails.
func (s *shared) vaultDrag(p *game.Player, drag protocol.WidgetDrag) bool {
	if p == nil {
		return false
	}
	lists := []int32{
		int32(s.tables.ComponentID("seed_vault:obj_list")),
		int32(s.tables.ComponentID("seed_vault:text_list")),
	}
	if drag.SourceWidgetID>>16 != int32(ifaceSeedVault) {
		return false
	}
	inList := func(id int32) bool {
		for _, list := range lists {
			if id == list {
				return true
			}
		}
		return false
	}
	if !inList(drag.SourceWidgetID) || !inList(drag.TargetWidgetID) {
		return false
	}
	session := s.vaultCurrent(p)
	if session == nil || !s.vaultGuarded(p, session) {
		return true
	}
	from, to := drag.SourceSlot, drag.TargetSlot
	order := vaultOrder(session.farm)
	if from < 0 || from >= vaultCapacity || to < 0 || to >= vaultCapacity || numInt(order[from]) <= 0 {
		return true
	}
	display := func(id int) int {
		if id <= 0 {
			return -1
		}
		if vaultHeld(session.farm, id) > 0 {
			return id
		}
		if def := s.tables.defs.GetItem(id); def != nil && def.Placeholder >= 0 {
			return def.Placeholder
		}
		return id
	}
	if (drag.SourceItemID > 0 && int(drag.SourceItemID) != display(numInt(order[from]))) ||
		(drag.TargetItemID > 0 && int(drag.TargetItemID) != display(numInt(order[to]))) {
		return true
	}
	order[from], order[to] = order[to], order[from]
	session.farm["vaultOrder"] = order
	s.vaultChanged(p)
	return true
}

// vaultInterfaceClosed drops the vault session when the
// interface closes (no TS close handler — the session
// would otherwise linger until logout).
func (s *shared) vaultInterfaceClosed(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.vaultSessions, p)
}

// vaultLogout drops the vault session on logout (Vault
// logout).
func (s *shared) vaultLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.vaultSessions, p)
}
