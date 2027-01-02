// Package toxicblowpipe is the Go port of the ToxicBlowpipe
// plugin (server/plugins/items/ToxicBlowpipe.plugin.js, 975
// lines) plus its special-attack registration
// (server/plugins/combat/specials/ToxicBlowpipe.
// SpecialAttack.js): loading Zulrah's scales and darts into
// the toxic, blazing, and drygore blowpipes, dart-based
// ranged strength, checking, unloading, uncharging,
// dismantling, picking ammunition up into the pipe, the
// blowpipe combat method with its venom roll and special
// heal, and the toxic_blowpipe special (drain 50, strength
// x1.5, accuracy x2.0). Phase 77.
//
// The Drygore blowpipe's Leagues passives
// (DrygoreBlowpipe.plugin.js) and the Rosewood blowpipe
// special are separate entries and are not ported here.
//
// Value-semantics deviations, named: TS Item is a mutable
// reference; Go Item is a value. Every mutation here reads
// the live slot, mutates the copy, and writes it back
// through the container. Where TS holds the pipe object
// across time (the armed shot's pending spend, the confirm
// prompt's pending item), Go holds slot + id + meta and
// re-resolves, so a pipe swapped for an identical one
// mid-prompt answers the prompt — TS would not.
package toxicblowpipe

import (
	"encoding/json"
	"math"
	"math/rand"
	"regexp"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	maxScales   = 16383
	maxDarts    = 16383
	metaKey     = "toxic-blowpipe"
	scalesItem  = 12934 // ZULRAHS_SCALES
	confirmGrp  = 584
	confirmBtn  = confirmGrp << 16
	confirmScr  = 814
	ammoVarbit  = 5697
	dismantle   = 20000
	venomDamage = 6
	presetText  = "Preset items cannot be used for this."
	noSpace     = "You don't have enough free inventory space to do that."
	poisonText  = "You can't use that kind of dart."
)

// dartStrengths is DART_RANGED_STRENGTHS by item id.
var dartStrengths = map[int]int{
	806: 1, 807: 2, 808: 3, 3093: 6, 809: 9,
	810: 17, 811: 26, 25849: 28, 11230: 35,
}

var (
	poisonedDartName = regexp.MustCompile(`(?i)\bdart\(p\+{0,2}\)$`)
	scaleUserNames   = regexp.MustCompile(`(?i)^(serpentine|tanzanite|magma) helm\b|^toxic staff\b|^trident of the swamp\b|^uncharged toxic trident\b`)
)

// rollRandom is Misc.getRandom: uniform in [0, n]. Tests
// replace it to pin the venom/scale/recovery rolls.
var rollRandom = func(n int) int { return rand.Intn(n + 1) }

// pipeKind is one PIPES entry.
type pipeKind struct {
	name     string
	scales   bool
	venom    bool
	attack   int
	strength int
	rejects  bool // rejectsPoisonedDarts (drygore)
}

type pipePair struct {
	kind    *pipeKind
	empty   int
	charged int
}

var (
	toxicKind   = &pipeKind{name: "Toxic blowpipe", scales: true, venom: true, attack: 30, strength: 20}
	drygoreKind = &pipeKind{name: "Drygore blowpipe", scales: false, venom: false, attack: 50, strength: 10, rejects: true}
	pipeByItem  = map[int]pipePair{
		12924: {toxicKind, 12924, 12926},
		12926: {toxicKind, 12924, 12926},
		28687: {toxicKind, 28687, 28688},
		28688: {toxicKind, 28687, 28688},
		30373: {drygoreKind, 30373, 30374},
		30374: {drygoreKind, 30373, 30374},
	}
)

func pipeOf(itemID int) (pipePair, bool) {
	pair, ok := pipeByItem[itemID]
	return pair, ok
}

func isPipe(itemID int) bool { _, ok := pipeByItem[itemID]; return ok }

func isChargedPipe(itemID int) bool {
	pair, ok := pipeByItem[itemID]
	return ok && pair.charged == itemID
}

func kindOf(item game.Item) *pipeKind {
	if pair, ok := pipeByItem[item.ID()]; ok {
		return pair.kind
	}
	return nil
}

func isDart(itemID int) bool { _, ok := dartStrengths[itemID]; return ok }

// state is the sanitized toxic-blowpipe meta.
type state struct {
	Scales     int `json:"scales"`
	DartID     int `json:"dartId"`
	DartAmount int `json:"dartAmount"`
}

func sanitize(raw state) state {
	scales := raw.Scales
	if scales < 0 {
		scales = 0
	}
	if scales > maxScales {
		scales = maxScales
	}
	dartID, dartAmount := -1, 0
	if raw.DartAmount > 0 && isDart(raw.DartID) {
		dartID = raw.DartID
		dartAmount = raw.DartAmount
		if dartAmount > maxDarts {
			dartAmount = maxDarts
		}
	}
	return state{Scales: scales, DartID: dartID, DartAmount: dartAmount}
}

// readState is BlowpipeState.read.
func readState(item game.Item) state {
	if !isPipe(item.ID()) {
		return state{DartID: -1}
	}
	raw, ok := item.GetMetaValue(metaKey)
	if !ok {
		return state{DartID: -1}
	}
	var decoded struct {
		Scales     float64 `json:"scales"`
		DartID     float64 `json:"dartId"`
		DartAmount float64 `json:"dartAmount"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return state{DartID: -1}
	}
	return sanitize(state{
		Scales:     int(math.Floor(decoded.Scales)),
		DartID:     int(math.Floor(decoded.DartID)),
		DartAmount: int(math.Floor(decoded.DartAmount)),
	})
}

// writeState is BlowpipeState.write on a caller-owned copy:
// meta deleted when empty, charged/empty id swapped.
func writeState(item *game.Item, next state) {
	clean := sanitize(next)
	if clean.Scales <= 0 && clean.DartAmount <= 0 {
		item.SetMetaValue(metaKey, nil)
	} else {
		encoded, _ := json.Marshal(clean)
		item.SetMetaValue(metaKey, encoded)
	}
	if pair, ok := pipeByItem[item.ID()]; ok {
		charged := (pair.kind.scales && clean.Scales > 0) || clean.DartAmount > 0
		if charged {
			item.SetID(pair.charged)
		} else {
			item.SetID(pair.empty)
		}
	}
}

func updateState(item *game.Item, updater func(state) state) {
	writeState(item, updater(readState(*item)))
}

// equippedPipe is BlowpipeState.equipped: the worn pipe
// copy and whether one is worn.
func equippedPipe(p *game.Player) (game.Item, bool) {
	if p == nil {
		return game.Item{}, false
	}
	item := p.Equipment().GetWeapon()
	if item.IsValid() && isPipe(item.ID()) {
		return item, true
	}
	return game.Item{}, false
}

// writeEquipped writes a mutated pipe copy back to the
// weapon slot.
func writeEquipped(p *game.Player, item game.Item) {
	p.Equipment().SetItem(game.WeaponSlot, item)
}

func restricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// refreshState is refreshBlowpipeState: container refresh,
// appearance flag when worn, weapon interface re-assign when
// the pipe is the worn weapon. BonusManager.update has no
// Go form — bonuses compute on read (ComputeBonuses).
func refreshState(p *game.Player, slot int, worn bool) {
	if worn {
		p.Equipment().RefreshItems()
		p.Flags = p.Flags.Set(game.FlagAppearance)
		game.AssignWeaponInterface(p)
		return
	}
	p.Inventory().RefreshItems()
	if _, isWorn := equippedPipe(p); isWorn {
		game.AssignWeaponInterface(p)
	}
	_ = slot
}

// isReady is the plugin isReady: scales (scales kinds) and
// darts present, with the refusal messages and combat reset
// unless silent.
func isReady(p *game.Player, item game.Item, amountRequired int, silent bool) bool {
	st := readState(item)
	kind := kindOf(item)
	if (kind == nil || kind.scales) && st.Scales <= 0 {
		if !silent {
			p.SendMessage("You must recharge your Toxic blowpipe using some Zulrah scales.")
			p.GetCombat().Reset()
		}
		return false
	}
	if st.DartAmount < amountRequired {
		if !silent {
			name := "Toxic blowpipe"
			if kind != nil {
				name = kind.name
			}
			p.SendMessage("You must load darts into the " + name + ".")
			p.GetCombat().Reset()
		}
		return false
	}
	return true
}

// isCharged is the plugin isCharged (bonus gate).
func isCharged(item game.Item, amountRequired int) bool {
	st := readState(item)
	kind := kindOf(item)
	return (kind != nil && !kind.scales || st.Scales > 0) && st.DartAmount >= amountRequired
}

// deregisterGroundItem removes a ground stack, installed by
// cmd/server (the prayer/farming precedent).
var deregisterGroundItem func(item *game.ItemOnGround)

// SetDeregisterGroundItem installs the ground-stack remover.
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	deregisterGroundItem = fn
}

// emit is the hub custom-event emit, captured at Register.
var emit func(name string, payload any)

// registerOnce guards the game-registry installs (ammo
// resolver/handler, bonus provider, method resolver,
// special): a second Register must not double-apply.
var registerOnce sync.Once

// Plugin is the registered ToxicBlowpipe plugin value.
var Plugin = plugins.Plugin{
	Name:        "ToxicBlowpipe",
	Description: "Adds the toxic blowpipe: loading Zulrah's scales and darts, dart-based ranged strength, checking, unloading, uncharging, dismantling and picking ammunition up into it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		emit = api.EmitCustomEvent
		registerBlowpipeScoreboard252(api)
		api.OnCombatHitDamage(rememberDamage)
		api.OnItemOnItem(itemOnItem, nil)
		api.OnGroundItemPickup(pickupIntoBlowpipe)
		api.OnCustomEvent("item:fill-charges", fillCharges)
		api.OnCustomEvent("destroy-item:prompt", forgetPrompt)
		api.OnItemActionNamed("Drygore blowpipe", map[string]plugins.ItemActionHandler{
			"Check": checkAction, "Unload": unloadAction,
		}, nil)
		for _, name := range []string{"Toxic blowpipe", "Blazing blowpipe"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Check": checkAction, "Unload": unloadAction, "Uncharge": unchargeAction,
			}, nil)
		}
		api.OnItemActionNamed("Toxic blowpipe (empty)", map[string]plugins.ItemActionHandler{
			"Check": checkAction, "Unload": unloadAction, "Uncharge": unchargeAction,
			"Dismantle": dismantleAction,
		}, nil)
		api.OnItemActionNamed("Blazing blowpipe (empty)", map[string]plugins.ItemActionHandler{
			"Check": checkAction, "Unload": unloadAction, "Uncharge": unchargeAction,
		}, nil)
		api.OnInterfaceActionButton([]int{confirmBtn}, confirmPrompt)
		registerOnce.Do(func() {
			game.RegisterRangedAmmoResolver(ammoResolver)
			game.RegisterRangedAmmoHandler(checkAmmoHandler, decrementAmmoHandler)
			game.RegisterBonusProvider(bonusProvider)
			game.RegisterCombatMethodResolver(methodResolver)
			strength, accuracy := 1.5, 2.0
			game.RegisterCombatSpecial(&game.CombatSpecial{
				ID:                 "toxic_blowpipe",
				ItemIDs:            []int{12926, 28688},
				DrainAmount:        50,
				StrengthMultiplier: &strength,
				AccuracyMultiplier: &accuracy,
				Method:             game.RangedMethod,
			})
		})
	},
}

func init() {
	plugins.Register(Plugin)
}
