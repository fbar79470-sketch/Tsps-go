package agility

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
)

// shortcutdata.go — the ShortcutData compiler port
// (ShortcutData.Agility.js, 297 lines). `build` compiles one
// transcribed shortcut entry into a runnable compiledShortcut:
// binds animation names (via ShortcutAnim + Anim), macros
// {use, args}, relative tiles {object:[dx,dy(,dz)]} / {pos:[...]},
// tokens object/to/from/via0..., and coordinates pos.x/object.y;
// resolves `between` (two ends + via + cross steps or
// {forward, back}), `stile`, `steps`, and `script+params`
// (named region functions from shortcutscripts.go). Validation is
// strict at load: unknown animation/macro/script names fail
// closed with every bad entry listed (CompileAllShortcuts),
// the same rule as other loaders.
//
// The raw templates live in `shortcutTemplates` (shortcuts.go,
// index-aligned with shortcutDefinitions): a template needs a
// runtime context to bind, so it cannot live in the static
// shortcutEntry literals. `build` takes both.
//
// Tiles [x,y] (plane omitted) bind with Z:-1, the "current plane"
// sentinel the runner fills in at execution time (types.go).

// shortcutRaw is one row of the raw-template table
// (shortcutTemplates): the template forms of a shortcut entry.
// Nil fields mean the entry has no such template.
type shortcutRaw struct {
	// Steps is the raw `steps` template.
	Steps any
	// Cross is the raw `between.cross` template: a step list, or
	// {forward: [...], back: [...]}.
	Cross any
	// EndsTmpl / ViaTmpl are the raw `between.ends` / `between.via`
	// templates. EndsTmpl is set only when the ends are not
	// literal tiles (7 entries use {object:[dx,dy,dz]} ends);
	// ViaTmpl is always set when the entry has a via list, because
	// betweenSpec.Via is a single *game.Location while TS via is
	// a tile list (1-7 tiles).
	EndsTmpl any
	ViaTmpl  any
	// FailSteps / FailRender / FailEnd / FailHits are the raw
	// `fail` extras (failBranch has no fields for them).
	FailSteps  any
	FailRender string
	FailEnd    string
	FailHits   int
	// StartMsg / EndMsg / LevelMsg / RefuseMsg are the raw
	// message values (string, {spam}, {mesbox} or {itembox}).
	StartMsg  any
	EndMsg    any
	LevelMsg  any
	RefuseMsg any
	// RouteTmpl is the raw `route` template, set only when the
	// route is not a literal tile (2 entries).
	RouteTmpl any
	// ScriptParams is the raw `params` object for script entries.
	ScriptParams any
	// RequireSteps / RequireCross / RequireParams are the
	// per-alternative raw templates, index-aligned with the
	// entry's Requires (nil = that alternative has none).
	RequireSteps  []any
	RequireCross  []any
	RequireParams []any
}

// shortcutMessage is a start/end/level/refusal message: plain
// text (msgPlain, seams.go: a bare string is a game message),
// a {spam} line, a {mesbox} line, or an {itembox} line.
type shortcutMessage struct {
	Text string
	Kind msgKind
	Item int // itembox item id; 0 otherwise
}

// compiledFail is a failBranch with its runtime step function
// plus the extras failBranch cannot hold.
type compiledFail struct {
	Fail *failBranch
	// StepsFn returns the failure steps for this attempt.
	StepsFn func(*stepContext) ([]step, error)
	// RenderID is the fail render animation (nil = none).
	RenderID *int
	// EndMsg is the failure end message (nil = none).
	EndMsg *shortcutMessage
}

// compiledShortcut is a shortcut entry compiled into its runnable
// form (ShortcutData.Agility.js build :210-294).
type compiledShortcut struct {
	Entry *shortcutEntry
	// StepsFn returns the runnable steps for this attempt.
	StepsFn func(*stepContext) ([]step, error)
	// RouteFn returns the tile to walk to before starting, or nil.
	RouteFn func(*stepContext) *game.Location
	// Precondition returns "" when the attempt may proceed, else
	// the refusal message (refuse entries and script gates).
	Precondition func(*stepContext) string
	// RefuseMesbox: the refusal is also shown in a message box.
	RefuseMesbox bool
	// LevelFn answers the Agility level needed for this attempt
	// (scripts may vary it, e.g. brimhavenRiver); nil = entry Level.
	LevelFn func(*stepContext) int
	// StartMsg plays at the start, EndMsg on success.
	StartMsg *shortcutMessage
	EndMsg   *shortcutMessage
	// LevelMsg replaces the generic below-level line.
	LevelMsg *shortcutMessage
	// Fail is the compiled failure branch (nil = no fail).
	Fail *compiledFail
	// Requires holds the compiled alternatives (StepsFn filled
	// where the alternative has its own steps/cross/params).
	Requires []*requireAlt
}

// scriptParams is a script entry's `params` object, decoded from
// the raw template (ShortcutData.Agility.js build :271-276).
type scriptParams map[string]any

// Int answers an integer param, or def when absent.
func (p scriptParams) Int(name string, def int) (int, error) {
	v, ok := p[name]
	if !ok {
		return def, nil
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case float64:
		return int(n), nil
	default:
		return 0, fmt.Errorf("param %q must be a number, got %T", name, v)
	}
}

// Bool answers a boolean param, or def when absent.
func (p scriptParams) Bool(name string, def bool) (bool, error) {
	v, ok := p[name]
	if !ok {
		return def, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("param %q must be a bool, got %T", name, v)
	}
	return b, nil
}

// String answers a string param, or def when absent.
func (p scriptParams) String(name string, def string) (string, error) {
	v, ok := p[name]
	if !ok {
		return def, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("param %q must be a string, got %T", name, v)
	}
	return s, nil
}

// Tile answers a tile param ([x,y] or [x,y,z]; plane omitted
// means the current plane, Z:-1).
func (p scriptParams) Tile(name string) (game.Location, error) {
	v, ok := p[name]
	if !ok {
		return game.Location{}, fmt.Errorf("missing param %q", name)
	}
	return asLocation(v, "param "+name)
}

// Tiles answers a list-of-tiles param.
func (p scriptParams) Tiles(name string) ([]game.Location, error) {
	v, ok := p[name]
	if !ok {
		return nil, fmt.Errorf("missing param %q", name)
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("param %q must be a tile list, got %T", name, v)
	}
	out := make([]game.Location, 0, len(list))
	for _, item := range list {
		t, err := asLocation(item, "param "+name)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// Map answers a nested-object param.
func (p scriptParams) Map(name string) (scriptParams, error) {
	v, ok := p[name]
	if !ok {
		return nil, fmt.Errorf("missing param %q", name)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("param %q must be an object, got %T", name, v)
	}
	return scriptParams(m), nil
}

// List answers a list param.
func (p scriptParams) List(name string) ([]any, error) {
	v, ok := p[name]
	if !ok {
		return nil, fmt.Errorf("missing param %q", name)
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("param %q must be a list, got %T", name, v)
	}
	return list, nil
}

// scriptResult is what a region script returns: the parts of the
// obstacle the data can't say (ShortcutData.Agility.js
// Common.Agility.js:4-7). Any field may be nil, in which case the
// entry's own value stands.
type scriptResult struct {
	Route        func(*stepContext) *game.Location
	Precondition func(*stepContext) string
	Steps        func(*stepContext) []step
	Level        func(*stepContext) int
	FailSteps    func(*stepContext) []step
	EndMsg       *shortcutMessage
}

// scriptFunc is a named region script: params + entry in,
// scriptResult out. Param errors fail closed at load.
type scriptFunc func(params scriptParams, entry *shortcutEntry) (scriptResult, error)

// animationName matches a bare animation name
// (ShortcutData.Agility.js ANIMATION_NAME :44).
var animationName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// viaToken matches via0, via1, ... (ShortcutData.Agility.js
// needsContext :108).
var viaToken = regexp.MustCompile(`^via\d+$`)

// animation resolves an animation name via Anim + ShortcutAnim
// (ShortcutData.Agility.js animation :62-66).
func animation(name, where string) (int, error) {
	if id, ok := Anim[name]; ok {
		return id, nil
	}
	if id, ok := ShortcutAnim[name]; ok {
		return id, nil
	}
	return 0, fmt.Errorf("agility-shortcuts.json: unknown animation %q (%s)", name, where)
}

// directionID maps a direction name to its index (north/east/
// south/west = 0-3, ObstacleRunner.Agility.js FORCE_DIRECTION).
func directionID(v any, where string) (int, error) {
	switch d := v.(type) {
	case int:
		if d < 0 || d > 3 {
			return 0, fmt.Errorf("agility-shortcuts.json: bad direction %d (%s)", d, where)
		}
		return d, nil
	case string:
		switch d {
		case "north":
			return 0, nil
		case "east":
			return 1, nil
		case "south":
			return 2, nil
		case "west":
			return 3, nil
		}
		return 0, fmt.Errorf("agility-shortcuts.json: unknown direction %q (%s)", d, where)
	default:
		return 0, fmt.Errorf("agility-shortcuts.json: bad direction %T (%s)", v, where)
	}
}

// bindScope is the template scope ({ obj, pos, tokens },
// ShortcutData.Agility.js bind :70).
type bindScope struct {
	obj    game.Location
	objID  int
	pos    game.Location
	tokens map[string]any
}

// playerPos answers the player's tile, or zero when there is no
// player (unit tests without one).
func playerPos(ctx *stepContext) game.Location {
	if ctx == nil || ctx.Player == nil {
		return game.Location{}
	}
	return ctx.Player.Location()
}

// objectLoc answers the clicked loc's tile, or zero when there
// is no object.
func objectLoc(ctx *stepContext) game.Location {
	if ctx == nil || ctx.Object == nil {
		return game.Location{}
	}
	return ctx.Object.Location()
}

// objectID answers the clicked loc's id, or 0 when there is none.
func objectID(ctx *stepContext) int {
	if ctx == nil || ctx.Object == nil {
		return 0
	}
	return ctx.Object.ID()
}

// objectFace answers the clicked loc's rotation, or 0.
func objectFace(ctx *stepContext) int {
	if ctx == nil || ctx.Object == nil {
		return 0
	}
	return ctx.Object.Face()
}

// scopeFromContext builds the bind scope for a step context.
func scopeFromContext(ctx *stepContext) *bindScope {
	obj := objectLoc(ctx)
	return &bindScope{
		obj:    obj,
		objID:  objectID(ctx),
		pos:    playerPos(ctx),
		tokens: map[string]any{"object": obj},
	}
}

// relative resolves {object:[dx,dy(,dz)]} / {pos:[...]} against a
// base tile (ShortcutData.Agility.js relative :68-71).
func relative(base game.Location, delta []any, where string) (game.Location, error) {
	if len(delta) < 2 || len(delta) > 3 {
		return game.Location{}, fmt.Errorf("agility-shortcuts.json: bad relative tile %v (%s)", delta, where)
	}
	dx, err := asInt(delta[0], where)
	if err != nil {
		return game.Location{}, err
	}
	dy, err := asInt(delta[1], where)
	if err != nil {
		return game.Location{}, err
	}
	loc := game.Location{X: base.X + dx, Y: base.Y + dy, Z: -1}
	if len(delta) > 2 {
		dz, err := asInt(delta[2], where)
		if err != nil {
			return game.Location{}, err
		}
		loc.Z = base.Z + dz
	}
	return loc, nil
}

// asInt converts a bound number to int.
func asInt(v any, where string) (int, error) {
	switch n := v.(type) {
	case int:
		return n, nil
	case float64:
		return int(n), nil
	default:
		return 0, fmt.Errorf("agility-shortcuts.json: expected a number, got %T (%s)", v, where)
	}
}

// asLocation converts a bound tile to a game.Location: a Location
// already, or [x,y] / [x,y,z] (plane omitted = Z:-1).
func asLocation(v any, where string) (game.Location, error) {
	switch t := v.(type) {
	case game.Location:
		return t, nil
	case []any:
		if len(t) < 2 || len(t) > 3 {
			return game.Location{}, fmt.Errorf("agility-shortcuts.json: bad tile %v (%s)", t, where)
		}
		x, err := asInt(t[0], where)
		if err != nil {
			return game.Location{}, err
		}
		y, err := asInt(t[1], where)
		if err != nil {
			return game.Location{}, err
		}
		loc := game.Location{X: x, Y: y, Z: -1}
		if len(t) > 2 {
			z, err := asInt(t[2], where)
			if err != nil {
				return game.Location{}, err
			}
			loc.Z = z
		}
		return loc, nil
	default:
		return game.Location{}, fmt.Errorf("agility-shortcuts.json: expected a tile, got %T (%s)", v, where)
	}
}

// asTiles converts a bound list of tiles to []game.Location.
func asTiles(v any, where string) ([]game.Location, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("agility-shortcuts.json: expected a tile list, got %T (%s)", v, where)
	}
	out := make([]game.Location, 0, len(list))
	for _, item := range list {
		t, err := asLocation(item, where)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// coordinate answers pos.x/object.y and friends
// (ShortcutData.Agility.js COORDINATES :45-52).
func coordinate(name string, scope *bindScope) (int, bool) {
	switch name {
	case "pos.x":
		return scope.pos.X, true
	case "pos.y":
		return scope.pos.Y, true
	case "pos.z":
		return scope.pos.Z, true
	case "object.x":
		return scope.obj.X, true
	case "object.y":
		return scope.obj.Y, true
	case "object.z":
		return scope.obj.Z, true
	}
	return 0, false
}

// bind fills a template from scope (ShortcutData.Agility.js bind
// :73-106). Macros return []step; relative tiles return
// game.Location; tokens/coordinates/animation names resolve to
// their values; "...via" spreads the via tiles.
func bind(value any, scope *bindScope, where string) (any, error) {
	switch v := value.(type) {
	case string:
		if scope != nil && scope.tokens != nil {
			if tok, ok := scope.tokens[v]; ok {
				return tok, nil
			}
		}
		if scope != nil {
			if n, ok := coordinate(v, scope); ok {
				return n, nil
			}
		}
		if animationName.MatchString(v) {
			return animation(v, where)
		}
		return v, nil
	case []any:
		out := []any{}
		for _, item := range v {
			if item == "...via" {
				via, err := viaTiles(scope)
				if err != nil {
					return nil, err
				}
				for _, t := range via {
					out = append(out, t)
				}
				continue
			}
			if m, ok := item.(map[string]any); ok {
				if _, isMacro := m["use"]; isMacro {
					res, err := bind(item, scope, where)
					if err != nil {
						return nil, err
					}
					if steps, ok := res.([]step); ok {
						for _, st := range steps {
							out = append(out, st)
						}
					} else {
						out = append(out, res)
					}
					continue
				}
			}
			bound, err := bind(item, scope, where)
			if err != nil {
				return nil, err
			}
			out = append(out, bound)
		}
		return out, nil
	case map[string]any:
		if use, ok := v["use"]; ok {
			name, ok := use.(string)
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: macro name must be a string (%s)", where)
			}
			args := []any{}
			if rawArgs, ok := v["args"]; ok {
				bound, err := bind(rawArgs, scope, where)
				if err != nil {
					return nil, err
				}
				args, ok = bound.([]any)
				if !ok {
					return nil, fmt.Errorf("agility-shortcuts.json: macro args must be a list (%s)", where)
				}
			}
			return applyMacro(name, args, where)
		}
		if delta, ok := v["object"]; ok {
			d, ok := delta.([]any)
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: bad relative tile %v (%s)", delta, where)
			}
			return relative(scope.obj, d, where)
		}
		if delta, ok := v["pos"]; ok {
			d, ok := delta.([]any)
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: bad relative tile %v (%s)", delta, where)
			}
			return relative(scope.pos, d, where)
		}
		out := map[string]any{}
		for key, item := range v {
			bound, err := bind(item, scope, where)
			if err != nil {
				return nil, err
			}
			out[key] = bound
		}
		return out, nil
	default:
		return value, nil
	}
}

// viaTiles answers the "...via" spread list for a scope.
func viaTiles(scope *bindScope) ([]game.Location, error) {
	if scope == nil || scope.tokens == nil {
		return nil, fmt.Errorf("agility-shortcuts.json: ...via with no crossing")
	}
	via, ok := scope.tokens["via"]
	if !ok {
		return nil, fmt.Errorf("agility-shortcuts.json: ...via with no crossing")
	}
	list, ok := via.([]game.Location)
	if !ok {
		return nil, fmt.Errorf("agility-shortcuts.json: bad via list %T", via)
	}
	return list, nil
}

// needsContext reports whether a template reads the clicked loc,
// the player or a crossing's ends (ShortcutData.Agility.js
// needsContext :108-118).
func needsContext(value any) bool {
	switch v := value.(type) {
	case string:
		switch v {
		case "object", "to", "from", "...via", "pos.x", "pos.y", "pos.z", "object.x", "object.y", "object.z":
			return true
		}
		return viaToken.MatchString(v)
	case []any:
		for _, item := range v {
			if needsContext(item) {
				return true
			}
		}
		return false
	case map[string]any:
		if _, ok := v["object"]; ok {
			return true
		}
		if _, ok := v["pos"]; ok {
			return true
		}
		for _, item := range v {
			if needsContext(item) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// validateTemplate checks a template's animation and macro names
// without binding it (for context-dependent templates, whose
// tokens have no value until an attempt runs). Unknown names fail
// closed here, at load, rather than mid-crossing.
func validateTemplate(value any, where string) error {
	switch v := value.(type) {
	case string:
		if animationName.MatchString(v) {
			_, err := animation(v, where)
			return err
		}
		return nil
	case []any:
		for _, item := range v {
			if err := validateTemplate(item, where); err != nil {
				return err
			}
		}
		return nil
	case map[string]any:
		if use, ok := v["use"]; ok {
			name, ok := use.(string)
			if !ok {
				return fmt.Errorf("agility-shortcuts.json: macro name must be a string (%s)", where)
			}
			if !knownMacro(name) {
				return fmt.Errorf("agility-shortcuts.json: unknown macro %q (%s)", name, where)
			}
			if args, ok := v["args"]; ok {
				return validateTemplate(args, where)
			}
			return nil
		}
		for _, item := range v {
			if err := validateTemplate(item, where); err != nil {
				return err
			}
		}
		return nil
	default:
		return nil
	}
}

// knownMacro reports whether name is one of the 14 step macros
// or extinguishLights (ShortcutData.Agility.js MACROS :25-40).
func knownMacro(name string) bool {
	switch name {
	case "climbOver", "jump", "hops", "pipe", "tunnel", "underwall",
		"hole", "crevice", "crawlDown", "crawlUp", "ropeSwing", "hurdle",
		"climb", "extinguishLights":
		return true
	}
	return false
}

// applyMacro runs one step macro on bound args
// (ShortcutData.Agility.js MACROS :25-40; Builders.Agility.js).
func applyMacro(name string, args []any, where string) ([]step, error) {
	locArg := func(i int, def game.Location) (game.Location, error) {
		if i >= len(args) {
			return def, nil
		}
		return asLocation(args[i], where)
	}
	intArg := func(i, def int) (int, error) {
		if i >= len(args) {
			return def, nil
		}
		return asInt(args[i], where)
	}
	switch name {
	case "climbOver":
		to, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		anim, err := intArg(1, ShortcutAnim["CLIMB_OVER"])
		if err != nil {
			return nil, err
		}
		ticks, err := intArg(2, 1)
		if err != nil {
			return nil, err
		}
		return climbOverSteps(to, anim, ticks), nil
	case "jump":
		to, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		anim, err := intArg(1, Anim["JUMP"])
		if err != nil {
			return nil, err
		}
		return []step{jumpStep(to, anim)}, nil
	case "hops":
		tiles := make([]game.Location, 0, len(args))
		for _, a := range args {
			t, err := asLocation(a, where)
			if err != nil {
				return nil, err
			}
			tiles = append(tiles, t)
		}
		return hopsSteps(tiles...), nil
	case "pipe":
		middle, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		to, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		var resume *game.Location
		if len(args) > 2 && args[2] != nil {
			r, err := asLocation(args[2], where)
			if err != nil {
				return nil, err
			}
			resume = &r
		}
		return pipeSteps(middle, to, resume), nil
	case "tunnel":
		to, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		cycles, err := intArg(1, 180)
		if err != nil {
			return nil, err
		}
		return tunnelSteps(to, cycles), nil
	case "underwall":
		from, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		to, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		var enter, exit *game.Location
		if len(args) > 2 && args[2] != nil {
			e, err := asLocation(args[2], where)
			if err != nil {
				return nil, err
			}
			enter = &e
		}
		if len(args) > 3 && args[3] != nil {
			e, err := asLocation(args[3], where)
			if err != nil {
				return nil, err
			}
			exit = &e
		}
		return underwallSteps(from, to, enter, exit), nil
	case "hole":
		from, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		to, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		return holeSteps(from, to), nil
	case "crevice":
		entry, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		far, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		exit, err := locArg(2, game.Location{})
		if err != nil {
			return nil, err
		}
		ticks, err := intArg(3, 5)
		if err != nil {
			return nil, err
		}
		return creviceSteps(entry, far, exit, ticks), nil
	case "crawlDown":
		face, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		bottom, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		dir := 0
		if len(args) > 2 && args[2] != nil {
			d, err := directionID(args[2], where)
			if err != nil {
				return nil, err
			}
			dir = d
		}
		return crawlDownSteps(face, bottom, dir), nil
	case "crawlUp":
		tiles := make([]game.Location, 0, len(args))
		for _, a := range args {
			t, err := asLocation(a, where)
			if err != nil {
				return nil, err
			}
			tiles = append(tiles, t)
		}
		return crawlUpSteps(tiles...), nil
	case "ropeSwing":
		to, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		return ropeSwingSteps(to), nil
	case "hurdle":
		near, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		far, err := locArg(1, game.Location{})
		if err != nil {
			return nil, err
		}
		return hurdleSteps(near, far), nil
	case "climb":
		// Steps.climb (steps.go): climb(dest, anim=828, ticks=1).
		dest, err := locArg(0, game.Location{})
		if err != nil {
			return nil, err
		}
		anim, err := intArg(1, Anim["CLIMB_UP"])
		if err != nil {
			return nil, err
		}
		ticks, err := intArg(2, 1)
		if err != nil {
			return nil, err
		}
		return climb(dest, anim, ticks), nil
	case "extinguishLights":
		// No LightSources plugin in Go (PHASE58_PLAN.md §1.6):
		// the lights stay lit; the crossing still works.
		return []step{{kind: stepRun, run: func(*stepContext) {}}}, nil
	}
	return nil, fmt.Errorf("agility-shortcuts.json: unknown macro %q (%s)", name, where)
}

// compileStep converts one bound step (a map, or an already-built
// step from a macro) into a step.
func compileStep(bound any, where string) (step, error) {
	if st, ok := bound.(step); ok {
		return st, nil
	}
	m, ok := bound.(map[string]any)
	if !ok {
		return step{}, fmt.Errorf("agility-shortcuts.json: bad step %v (%s)", bound, where)
	}
	num := func(key string, def int) (int, error) {
		v, ok := m[key]
		if !ok || v == nil {
			return def, nil
		}
		return asInt(v, where)
	}
	tileVal := func(key string) (game.Location, bool, error) {
		v, ok := m[key]
		if !ok || v == nil {
			return game.Location{}, false, nil
		}
		t, err := asLocation(v, where)
		return t, true, err
	}
	switch {
	case m["anim"] != nil:
		anim, err := asInt(m["anim"], where)
		if err != nil {
			return step{}, err
		}
		delay, err := num("delay", 0)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepAnim, animID: anim, animDelay: delay}, nil
	case m["render"] != nil || hasKey(m, "render"):
		if m["render"] == nil {
			return step{kind: stepRender, renderID: nil}, nil
		}
		render, err := asInt(m["render"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepRender, renderID: &render}, nil
	case m["walk"] != nil:
		path, err := asTiles(m["walk"], where)
		if err != nil {
			return step{}, err
		}
		tpt, err := num("tilesPerTick", 0)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepWalk, walk: path, walkTilesPerTick: tpt}, nil
	case m["move"] != nil:
		to, err := asLocation(m["move"], where)
		if err != nil {
			return step{}, err
		}
		st := step{kind: stepMove, moveTo: to, moveTicks: -1}
		if v, ok := m["anim"]; ok && v != nil {
			anim, err := asInt(v, where)
			if err != nil {
				return step{}, err
			}
			st.moveAnim = anim
		}
		if v, ok := m["delay"]; ok && v != nil {
			delay, err := asInt(v, where)
			if err != nil {
				return step{}, err
			}
			st.moveAnimDelay = delay
		}
		if v, ok := m["speed"]; ok && v != nil {
			sp, ok := v.([]any)
			if !ok || len(sp) != 2 {
				return step{}, fmt.Errorf("agility-shortcuts.json: bad speed %v (%s)", v, where)
			}
			lo, err := asInt(sp[0], where)
			if err != nil {
				return step{}, err
			}
			hi, err := asInt(sp[1], where)
			if err != nil {
				return step{}, err
			}
			st.moveSpeed = [2]int{lo, hi}
		}
		if v, ok := m["dir"]; ok && v != nil {
			dir, err := directionID(v, where)
			if err != nil {
				return step{}, err
			}
			st.moveDir = dir
		}
		if v, ok := m["ticks"]; ok && v != nil {
			ticks, err := asInt(v, where)
			if err != nil {
				return step{}, err
			}
			st.moveTicks = ticks
		}
		return st, nil
	case m["tele"] != nil:
		to, err := asLocation(m["tele"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepTele, teleTo: to}, nil
	case m["wait"] != nil:
		ticks, err := asInt(m["wait"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepWait, waitTicks: ticks}, nil
	case m["face"] != nil:
		to, err := asLocation(m["face"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepFace, faceTo: to}, nil
	case m["faceDir"] != nil:
		dir, err := directionID(m["faceDir"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepFaceDir, faceDir: dir}, nil
	case m["hit"] != nil:
		return compileHit(m["hit"], where)
	case m["msg"] != nil:
		msg, err := parseStepMessage(m["msg"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepMsg, msg: msg.Text, msgKind: msg.Kind, msgItem: msg.Item}, nil
	case m["say"] != nil:
		text, ok := m["say"].(string)
		if !ok {
			return step{}, fmt.Errorf("agility-shortcuts.json: bad say %v (%s)", m["say"], where)
		}
		return step{kind: stepSay, msg: text}, nil
	case m["varbit"] != nil:
		vb, ok := m["varbit"].([]any)
		if !ok || len(vb) != 2 {
			return step{}, fmt.Errorf("agility-shortcuts.json: bad varbit %v (%s)", m["varbit"], where)
		}
		id, err := asInt(vb[0], where)
		if err != nil {
			return step{}, err
		}
		val, err := asInt(vb[1], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepVarbit, varbitID: id, varbitValue: val}, nil
	case m["sound"] != nil:
		id, err := asInt(m["sound"], where)
		if err != nil {
			return step{}, err
		}
		loops, err := num("loops", 0)
		if err != nil {
			return step{}, err
		}
		delay, err := num("delay", 0)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepSound, soundID: id, soundLoops: loops, soundDelay: delay}, nil
	case m["areaSound"] != nil:
		id, err := asInt(m["areaSound"], where)
		if err != nil {
			return step{}, err
		}
		st := step{kind: stepAreaSound, areaSoundID: id}
		if at, ok, err := tileVal("at"); err != nil {
			return step{}, err
		} else if ok {
			st.areaSoundAt = at
		}
		radius, err := num("radius", 0)
		if err != nil {
			return step{}, err
		}
		st.areaSoundRadius = radius
		return st, nil
	case m["gfx"] != nil:
		id, err := asInt(m["gfx"], where)
		if err != nil {
			return step{}, err
		}
		delay, err := num("delay", 0)
		if err != nil {
			return step{}, err
		}
		height, err := num("height", 0)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepGfx, gfxID: id, gfxDelay: delay, gfxHeight: height}, nil
	case m["objAnim"] != nil:
		id, err := asInt(m["objAnim"], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepObjAnim, objAnimID: id}, nil
	case m["merge"] != nil:
		mg, ok := m["merge"].(map[string]any)
		if !ok {
			return step{}, fmt.Errorf("agility-shortcuts.json: bad merge %v (%s)", m["merge"], where)
		}
		// merge start/end are client-cycle bounds
		// (Player.ts:1111 mergeObject(object, start, end,
		// bounds): numbers, not tiles; the tile comes from the
		// object at runtime). The step type holds them as plain
		// cycle ints; the runner's applyMerge sends them as
		// cycles through the optional merge sender.
		start, err := num2(mg, "start", where)
		if err != nil {
			return step{}, err
		}
		end, err := num2(mg, "end", where)
		if err != nil {
			return step{}, err
		}
		minX, err := num2(mg, "minX", where)
		if err != nil {
			return step{}, err
		}
		minZ, err := num2(mg, "minZ", where)
		if err != nil {
			return step{}, err
		}
		maxX, err := num2(mg, "maxX", where)
		if err != nil {
			return step{}, err
		}
		maxZ, err := num2(mg, "maxZ", where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepMerge,
			mergeStartCycle: start, mergeEndCycle: end,
			mergeMinX: minX, mergeMinZ: minZ, mergeMaxX: maxX, mergeMaxZ: maxZ}, nil
	case m["complete"] != nil:
		return step{kind: stepComplete}, nil
	}
	return step{}, fmt.Errorf("agility-shortcuts.json: unknown step %v (%s)", m, where)
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func num2(m map[string]any, key, where string) (int, error) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, nil
	}
	return asInt(v, where)
}

// compileHit converts a hit value (n | [min,max] |
// {percent, plus, max?}) into a stepHit step.
func compileHit(v any, where string) (step, error) {
	switch h := v.(type) {
	case int:
		return step{kind: stepHit, hitKind: hitFlat, hitFlat: h}, nil
	case float64:
		return step{kind: stepHit, hitKind: hitFlat, hitFlat: int(h)}, nil
	case []any:
		if len(h) != 2 {
			return step{}, fmt.Errorf("agility-shortcuts.json: bad hit range %v (%s)", h, where)
		}
		lo, err := asInt(h[0], where)
		if err != nil {
			return step{}, err
		}
		hi, err := asInt(h[1], where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepHit, hitKind: hitRange, hitMin: lo, hitMax: hi}, nil
	case map[string]any:
		pct, err := num2(h, "percent", where)
		if err != nil {
			return step{}, err
		}
		plus, err := num2(h, "plus", where)
		if err != nil {
			return step{}, err
		}
		max, err := num2(h, "max", where)
		if err != nil {
			return step{}, err
		}
		return step{kind: stepHit, hitKind: hitPercent, hitPercent: pct, hitPlus: plus, hitCap: max}, nil
	}
	return step{}, fmt.Errorf("agility-shortcuts.json: bad hit %v (%s)", v, where)
}

// parseStepMessage converts a msg value (string, {spam},
// {mesbox}, {itembox:{item,text}}) into a shortcutMessage
// (ShortcutData.Agility.js levelMessageOf :200-210, same forms).
func parseStepMessage(v any, where string) (*shortcutMessage, error) {
	switch m := v.(type) {
	case string:
		return &shortcutMessage{Text: m, Kind: msgPlain}, nil
	case map[string]any:
		if text, ok := m["spam"].(string); ok {
			return &shortcutMessage{Text: text, Kind: msgSpam}, nil
		}
		if text, ok := m["mesbox"].(string); ok {
			return &shortcutMessage{Text: text, Kind: msgMesbox}, nil
		}
		if box, ok := m["itembox"].(map[string]any); ok {
			item, err := num2(box, "item", where)
			if err != nil {
				return nil, err
			}
			text, ok := box["text"].(string)
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: bad itembox %v (%s)", v, where)
			}
			return &shortcutMessage{Text: text, Kind: msgItembox, Item: item}, nil
		}
	}
	return nil, fmt.Errorf("agility-shortcuts.json: bad message %v (%s)", v, where)
}

// parseMessage is parseStepMessage for entry-level messages
// (start/end/levelMessage/refuse); nil stays nil.
func parseMessage(v any, where string) (*shortcutMessage, error) {
	if v == nil {
		return nil, nil
	}
	return parseStepMessage(v, where)
}

// compileSteps binds a raw step-list template in scope and
// compiles it to steps.
func compileSteps(raw any, scope *bindScope, where string) ([]step, error) {
	if raw == nil {
		return nil, nil
	}
	bound, err := bind(raw, scope, where)
	if err != nil {
		return nil, err
	}
	list, ok := bound.([]any)
	if !ok {
		return nil, fmt.Errorf("agility-shortcuts.json: steps must be a list (%s)", where)
	}
	out := make([]step, 0, len(list))
	for _, item := range list {
		st, err := compileStep(item, where)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// stepsFnFor returns a StepsFn for a raw step template: bound
// once at compile when the template reads no context, else bound
// per attempt. Either way the names are validated at compile.
func stepsFnFor(raw any, where string) (func(*stepContext) ([]step, error), error) {
	if raw == nil {
		return nil, nil
	}
	if !needsContext(raw) {
		steps, err := compileSteps(raw, &bindScope{tokens: map[string]any{}}, where)
		if err != nil {
			return nil, err
		}
		return func(*stepContext) ([]step, error) { return steps, nil }, nil
	}
	if err := validateTemplate(raw, where); err != nil {
		return nil, err
	}
	return func(ctx *stepContext) ([]step, error) {
		return compileSteps(raw, scopeFromContext(ctx), where)
	}, nil
}

// betweenEndsFn returns the ends function for a between entry:
// literal ends from the entry, or the raw ends template bound
// per attempt (7 entries use {object:[dx,dy,dz]} ends).
func betweenEndsFn(entry *shortcutEntry, raw *shortcutRaw, where string) (func(*stepContext) [2]game.Location, error) {
	if raw != nil && raw.EndsTmpl != nil {
		if err := validateTemplate(raw.EndsTmpl, where); err != nil {
			return nil, err
		}
		return func(ctx *stepContext) [2]game.Location {
			bound, err := bind(raw.EndsTmpl, scopeFromContext(ctx), where)
			if err != nil {
				return entry.Between.Ends
			}
			list, ok := bound.([]any)
			if !ok || len(list) != 2 {
				return entry.Between.Ends
			}
			a, err := asLocation(list[0], where)
			if err != nil {
				return entry.Between.Ends
			}
			b, err := asLocation(list[1], where)
			if err != nil {
				return entry.Between.Ends
			}
			return [2]game.Location{a, b}
		}, nil
	}
	ends := entry.Between.Ends
	return func(*stepContext) [2]game.Location { return ends }, nil
}

// betweenVia returns the via tiles for a between entry in
// travel order (reversed when crossing back), bound per attempt
// when templated. The list comes from the raw template table
// (betweenSpec.Via holds only a single tile).
func betweenVia(entry *shortcutEntry, raw *shortcutRaw, forward bool, ctx *stepContext, where string) ([]game.Location, error) {
	var via []game.Location
	if raw != nil && raw.ViaTmpl != nil {
		bound, err := bind(raw.ViaTmpl, scopeFromContext(ctx), where)
		if err != nil {
			return nil, err
		}
		via, err = asTiles(bound, where)
		if err != nil {
			return nil, err
		}
	} else if entry.Between.Via != nil {
		via = []game.Location{*entry.Between.Via}
	}
	if !forward {
		rev := make([]game.Location, len(via))
		for i, t := range via {
			rev[len(via)-1-i] = t
		}
		via = rev
	}
	return via, nil
}

// betweenEntry compiles a two-way crossing: ends, optional via
// tiles listed from the first end, and the cross steps
// (ShortcutData.Agility.js betweenEntry :125-146). The cross
// template may be one list or {forward, back}.
func betweenEntry(entry *shortcutEntry, raw *shortcutRaw, where string) (stepsFn func(*stepContext) ([]step, error), routeFn func(*stepContext) *game.Location, err error) {
	if entry.Between == nil {
		return nil, nil, fmt.Errorf("agility-shortcuts.json: %q has no between spec (%s)", entry.Name, where)
	}
	endsFn, err := betweenEndsFn(entry, raw, where)
	if err != nil {
		return nil, nil, err
	}
	// Validate the cross (and via) templates at load: the cross
	// binds per attempt, so without this an unknown animation or
	// macro in it would only throw mid-crossing.
	if raw != nil && raw.Cross != nil {
		if entry.Between.HasDirectionalCross {
			m, ok := raw.Cross.(map[string]any)
			if !ok {
				return nil, nil, fmt.Errorf("agility-shortcuts.json: directional cross must be {forward, back} (%s)", where)
			}
			for _, side := range []string{"forward", "back"} {
				if err := validateTemplate(m[side], where); err != nil {
					return nil, nil, err
				}
			}
		} else if err := validateTemplate(raw.Cross, where); err != nil {
			return nil, nil, err
		}
	}
	if raw != nil && raw.ViaTmpl != nil {
		if err := validateTemplate(raw.ViaTmpl, where); err != nil {
			return nil, nil, err
		}
	}
	crossFn := func(from, to game.Location, ctx *stepContext) ([]step, error) {
		ends := endsFn(ctx)
		forward := from.X == ends[0].X && from.Y == ends[0].Y
		via, err := betweenVia(entry, raw, forward, ctx, where)
		if err != nil {
			return nil, err
		}
		scope := scopeFromContext(ctx)
		scope.tokens["from"] = from
		scope.tokens["to"] = to
		scope.tokens["via"] = via
		for i, t := range via {
			scope.tokens[fmt.Sprintf("via%d", i)] = t
		}
		var cross any
		if raw != nil && raw.Cross != nil {
			cross = raw.Cross
		}
		if entry.Between.HasDirectionalCross {
			m, ok := cross.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: directional cross must be {forward, back} (%s)", where)
			}
			if forward {
				cross = m["forward"]
			} else {
				cross = m["back"]
			}
		}
		return compileSteps(cross, scope, where)
	}
	stepsFn = func(ctx *stepContext) ([]step, error) {
		ends := endsFn(ctx)
		ordered := orderedEnds(playerPos(ctx), ends)
		return crossFn(ordered[0], ordered[1], ctx)
	}
	routeFn = func(ctx *stepContext) *game.Location {
		ends := endsFn(ctx)
		ordered := orderedEnds(playerPos(ctx), ends)
		first := ordered[0]
		return &first
	}
	return stepsFn, routeFn, nil
}

// failOf builds the failure branch (ShortcutData.Agility.js
// failOf :148-159): the OSRS skilling roll (low/high) or the
// linear form (baseChance), with the compiled fail steps.
func failOf(entry *shortcutEntry, raw *shortcutRaw, successFn func(*stepContext) ([]step, error), where string) (*compiledFail, error) {
	if entry.Fail == nil {
		return nil, nil
	}
	fail := *entry.Fail // copy; StepsFn is filled below
	out := &compiledFail{Fail: &fail}
	if raw != nil && raw.FailRender != "" {
		id, err := animation(raw.FailRender, where)
		if err != nil {
			return nil, err
		}
		out.RenderID = &id
	}
	if raw != nil && raw.FailEnd != "" {
		msg, err := parseMessage(raw.FailEnd, where)
		if err != nil {
			return nil, err
		}
		out.EndMsg = msg
	}
	var failStepsFn func(*stepContext) ([]step, error)
	if raw != nil && raw.FailSteps != nil {
		fn, err := stepsFnFor(raw.FailSteps, where)
		if err != nil {
			return nil, err
		}
		failStepsFn = fn
	}
	if fail.Cross {
		// crossingFail (ShortcutData.Agility.js :161-172): a
		// failed attempt still crosses — the success steps,
		// then the hit(s). (A fail's own steps are discarded
		// for a cross fail; no JSON entry has both.)
		hits := 1
		if raw != nil && raw.FailHits > 0 {
			hits = raw.FailHits
		}
		out.StepsFn = func(ctx *stepContext) ([]step, error) {
			var steps []step
			var err error
			if successFn != nil {
				steps, err = successFn(ctx)
			}
			if err != nil {
				return nil, err
			}
			hit, err := failHitStep(&fail, where)
			if err != nil {
				return nil, err
			}
			for i := 0; i < hits; i++ {
				steps = append(steps, hit)
			}
			return steps, nil
		}
		return out, nil
	}
	out.StepsFn = failStepsFn
	return out, nil
}

// failHitStep builds the single hit step of a crossing fail
// from the fail branch's hit form (default [1,4]).
func failHitStep(fail *failBranch, where string) (step, error) {
	switch fail.HitKind {
	case hitFlat:
		return step{kind: stepHit, hitKind: hitFlat, hitFlat: fail.HitFlat}, nil
	case hitRange:
		return step{kind: stepHit, hitKind: hitRange, hitMin: fail.HitMin, hitMax: fail.HitMax}, nil
	case hitPercent:
		return step{kind: stepHit, hitKind: hitPercent, hitPercent: fail.HitPercent, hitPlus: fail.HitPlus, hitCap: fail.HitCap}, nil
	default:
		return step{kind: stepHit, hitKind: hitRange, hitMin: 1, hitMax: 4}, nil
	}
}

// refusalOf builds a `refuse` entry's precondition: a game
// message, or {mesbox: text} for a refusal the game also shows
// in a message box (ShortcutData.Agility.js refusalOf :189-198).
func refusalOf(raw *shortcutRaw, where string) (func(*stepContext) string, bool, error) {
	if raw == nil || raw.RefuseMsg == nil {
		return nil, false, fmt.Errorf("agility-shortcuts.json: refuse entry with no refuse message (%s)", where)
	}
	msg, err := parseMessage(raw.RefuseMsg, where)
	if err != nil {
		return nil, false, err
	}
	mesbox := msg.Kind == msgMesbox
	return func(*stepContext) string { return msg.Text }, mesbox, nil
}

// build compiles one transcribed entry (+ its raw template) into
// its runnable form (ShortcutData.Agility.js build :210-294).
func build(entry *shortcutEntry, raw *shortcutRaw) (*compiledShortcut, error) {
	where := entry.Name
	kinds := []string{}
	if raw != nil && raw.Steps != nil {
		kinds = append(kinds, "steps")
	}
	if entry.Between != nil {
		kinds = append(kinds, "between")
	}
	if entry.Stile != nil {
		kinds = append(kinds, "stile")
	}
	if entry.Script != "" {
		kinds = append(kinds, "script")
	}
	if raw != nil && raw.RefuseMsg != nil {
		kinds = append(kinds, "refuse")
	}
	only := func(want ...string) bool {
		if len(kinds) != len(want) {
			return false
		}
		for i := range kinds {
			if kinds[i] != want[i] {
				return false
			}
		}
		return true
	}
	if !(only("steps") || only("between") || only("stile") || only("script") || only("refuse") || only("steps", "script")) {
		return nil, fmt.Errorf("agility-shortcuts.json: %q needs one of steps, between, stile, script or refuse", where)
	}
	if entry.Option != "" && strings.TrimSpace(entry.Option) == "" {
		return nil, fmt.Errorf("agility-shortcuts.json: %q option must be a non-empty string", where)
	}

	compiled := &compiledShortcut{Entry: entry}
	var err error
	compiled.StartMsg, err = parseMessage(rawMsg(raw, "StartMsg"), where)
	if err != nil {
		return nil, err
	}
	compiled.EndMsg, err = parseMessage(rawMsg(raw, "EndMsg"), where)
	if err != nil {
		return nil, err
	}
	compiled.LevelMsg, err = parseMessage(rawMsg(raw, "LevelMsg"), where)
	if err != nil {
		return nil, err
	}

	// Route: the entry's literal tile, or the raw route template.
	if entry.Route != nil {
		route := entry.Route[0]
		compiled.RouteFn = func(*stepContext) *game.Location { return &route }
	} else if raw != nil && raw.RouteTmpl != nil {
		if err := validateTemplate(raw.RouteTmpl, where); err != nil {
			return nil, err
		}
		compiled.RouteFn = func(ctx *stepContext) *game.Location {
			bound, err := bind(raw.RouteTmpl, scopeFromContext(ctx), where)
			if err != nil {
				return nil
			}
			loc, err := asLocation(bound, where)
			if err != nil {
				return nil
			}
			return &loc
		}
	}

	// The kind dispatch.
	switch {
	case entry.Between != nil:
		compiled.StepsFn, compiled.RouteFn, err = betweenEntry(entry, raw, where)
		if err != nil {
			return nil, err
		}
	case entry.Stile != nil:
		stile := entry.Stile
		sizeFn := func(ctx *stepContext) (int, int) {
			if sized, ok := ctx.Object.(interface {
				SizeX() int
				SizeY() int
			}); ok && sized != nil {
				return sized.SizeX(), sized.SizeY()
			}
			return 1, 1
		}
		compiled.StepsFn = func(ctx *stepContext) ([]step, error) {
			// stileSpec.Before/After are scalar offsets stored
			// in Location.X (types.go types them as Locations).
			return stileStepsFn(stile.Axis, stile.Before.X, stile.After.X, stile.AnimID, sizeFn)(ctx), nil
		}
		compiled.RouteFn = stileRouteFn(stile.Axis, stile.Before.X, stile.After.X, sizeFn)
		if compiled.EndMsg == nil {
			compiled.EndMsg = &shortcutMessage{Text: "You climb over the stile.", Kind: msgPlain}
		}
	case raw != nil && raw.RefuseMsg != nil:
		compiled.Precondition, compiled.RefuseMesbox, err = refusalOf(raw, where)
		if err != nil {
			return nil, err
		}
		compiled.StepsFn = func(*stepContext) ([]step, error) { return nil, nil }
	default:
		// steps and/or script.
		var entryStepsFn func(*stepContext) ([]step, error)
		if raw != nil && raw.Steps != nil {
			entryStepsFn, err = stepsFnFor(raw.Steps, where)
			if err != nil {
				return nil, err
			}
		}
		if entry.Script != "" {
			script, ok := shortcutScripts[entry.Script]
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: unknown script %q (%s)", entry.Script, where)
			}
			var params scriptParams
			if raw != nil && raw.ScriptParams != nil {
				m, ok := raw.ScriptParams.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("agility-shortcuts.json: %q params must be an object", where)
				}
				params = scriptParams(m)
			}
			if params == nil {
				params = scriptParams{}
			}
			result, err := script(params, entry)
			if err != nil {
				return nil, fmt.Errorf("agility-shortcuts.json: script %q (%s): %w", entry.Script, where, err)
			}
			// A scripted entry's route/precondition/steps
			// replace the data's (README: script).
			if result.Route != nil {
				compiled.RouteFn = result.Route
			}
			if result.Precondition != nil {
				compiled.Precondition = result.Precondition
			}
			if result.Level != nil {
				compiled.LevelFn = result.Level
			}
			if result.EndMsg != nil {
				compiled.EndMsg = result.EndMsg
			}
			if result.Steps != nil {
				compiled.StepsFn = func(ctx *stepContext) ([]step, error) {
					return result.Steps(ctx), nil
				}
			} else {
				compiled.StepsFn = entryStepsFn
			}
			// The script's own fail steps merge over the
			// entry's fail (ShortcutData.Agility.js :277).
			if result.FailSteps != nil {
				compiled.Fail, err = failOfScript(entry, raw, result.FailSteps, where)
				if err != nil {
					return nil, err
				}
			}
		} else {
			compiled.StepsFn = entryStepsFn
		}
	}
	if compiled.StepsFn == nil {
		compiled.StepsFn = func(*stepContext) ([]step, error) { return nil, nil }
	}

	// The entry fail (unless a script already supplied one).
	if compiled.Fail == nil {
		compiled.Fail, err = failOf(entry, raw, compiled.StepsFn, where)
		if err != nil {
			return nil, err
		}
	}

	// Requires alternatives (ShortcutData.Agility.js
	// requirementsOf :175-186), with the between/script
	// alternative-crossing rules applied after.
	compiled.Requires, err = requirementsOf(entry, raw, compiled, where)
	if err != nil {
		return nil, err
	}
	return compiled, nil
}

// rawMsg reads one message field off a raw template row.
func rawMsg(raw *shortcutRaw, field string) any {
	if raw == nil {
		return nil
	}
	switch field {
	case "StartMsg":
		return raw.StartMsg
	case "EndMsg":
		return raw.EndMsg
	case "LevelMsg":
		return raw.LevelMsg
	case "RefuseMsg":
		return raw.RefuseMsg
	}
	return nil
}

// failOfScript builds the compiled fail for a scripted entry
// whose script supplies its own fail steps: the entry fail's
// scalars (low/high) with the script's steps.
func failOfScript(entry *shortcutEntry, raw *shortcutRaw, failSteps func(*stepContext) []step, where string) (*compiledFail, error) {
	if entry.Fail == nil {
		return &compiledFail{Fail: &failBranch{}, StepsFn: func(ctx *stepContext) ([]step, error) {
			return failSteps(ctx), nil
		}}, nil
	}
	fail := *entry.Fail
	out := &compiledFail{Fail: &fail}
	if raw != nil && raw.FailRender != "" {
		id, err := animation(raw.FailRender, where)
		if err != nil {
			return nil, err
		}
		out.RenderID = &id
	}
	if raw != nil && raw.FailEnd != "" {
		msg, err := parseMessage(raw.FailEnd, where)
		if err != nil {
			return nil, err
		}
		out.EndMsg = msg
	}
	out.StepsFn = func(ctx *stepContext) ([]step, error) { return failSteps(ctx), nil }
	return out, nil
}

// noErrSteps adapts a compiling StepsFn to the requireAlt /
// failBranch StepsFn shape (func(*stepContext) []step). The
// template was fully validated at compile time, so a runtime
// bind error can only come from a missing context; it yields no
// steps rather than a partial list.
func noErrSteps(fn func(*stepContext) ([]step, error)) func(*stepContext) []step {
	if fn == nil {
		return nil
	}
	return func(ctx *stepContext) []step {
		steps, err := fn(ctx)
		if err != nil {
			return nil
		}
		return steps
	}
}

// requirementsOf compiles the `requires` alternatives: the first
// met alternative wins and may swap in its own steps/method/
// start/end (ShortcutData.Agility.js requirementsOf :175-186).
func requirementsOf(entry *shortcutEntry, raw *shortcutRaw, compiled *compiledShortcut, where string) ([]*requireAlt, error) {
	if len(entry.Requires) == 0 {
		return nil, nil
	}
	out := make([]*requireAlt, 0, len(entry.Requires))
	for i, alt := range entry.Requires {
		copied := alt // copy; StepsFn is filled below
		altOut := &copied
		var rawSteps, rawCross, rawParams any
		if raw != nil {
			if i < len(raw.RequireSteps) {
				rawSteps = raw.RequireSteps[i]
			}
			if i < len(raw.RequireCross) {
				rawCross = raw.RequireCross[i]
			}
			if i < len(raw.RequireParams) {
				rawParams = raw.RequireParams[i]
			}
		}
		if rawSteps != nil {
			fn, err := stepsFnFor(rawSteps, where)
			if err != nil {
				return nil, err
			}
			altOut.StepsFn = noErrSteps(fn)
		}
		// A between alternative's own crossing of the same two
		// ends (ShortcutData.Agility.js :287-292).
		if rawCross != nil && entry.Between != nil {
			crossRaw := &shortcutRaw{Cross: rawCross, EndsTmpl: raw.EndsTmpl, ViaTmpl: raw.ViaTmpl}
			stepsFn, _, err := betweenEntry(entry, crossRaw, where)
			if err != nil {
				return nil, err
			}
			altOut.StepsFn = noErrSteps(stepsFn)
		}
		// A scripted entry's alternative with its own `params`
		// (ShortcutData.Agility.js :294-299): the script's steps
		// made again with them.
		if rawParams != nil && entry.Script != "" {
			script, ok := shortcutScripts[entry.Script]
			if !ok {
				return nil, fmt.Errorf("agility-shortcuts.json: unknown script %q (%s)", entry.Script, where)
			}
			merged := scriptParams{}
			if raw != nil && raw.ScriptParams != nil {
				if m, ok := raw.ScriptParams.(map[string]any); ok {
					for k, v := range m {
						merged[k] = v
					}
				}
			}
			if m, ok := rawParams.(map[string]any); ok {
				for k, v := range m {
					merged[k] = v
				}
			}
			result, err := script(merged, entry)
			if err != nil {
				return nil, fmt.Errorf("agility-shortcuts.json: script %q (%s): %w", entry.Script, where, err)
			}
			if result.Steps != nil {
				stepsFn := result.Steps
				altOut.StepsFn = func(ctx *stepContext) []step { return stepsFn(ctx) }
			}
			if altOut.Params == nil {
				altOut.Params = map[string]string{}
			}
			for k, v := range merged {
				altOut.Params[k] = fmt.Sprint(v)
			}
		}
		out = append(out, altOut)
	}
	return out, nil
}

// CompileShortcut compiles one transcribed entry from the table
// into its runnable form, looking up its raw template by table
// index. Entries built by hand (not in the table) compile from
// their static fields with a nil template.
func CompileShortcut(entry *shortcutEntry) (*compiledShortcut, error) {
	var raw *shortcutRaw
	for i, e := range shortcutDefinitions {
		if e == entry && i < len(shortcutTemplates) {
			raw = shortcutTemplates[i]
			break
		}
	}
	return build(entry, raw)
}

// CompileAllShortcuts compiles every transcribed entry, failing
// closed with every bad entry listed (the strict-load rule:
// unknown animation/macro/script names throw at load).
func CompileAllShortcuts() ([]*compiledShortcut, error) {
	out := make([]*compiledShortcut, 0, len(shortcutDefinitions))
	var bad []string
	for i, entry := range shortcutDefinitions {
		var raw *shortcutRaw
		if i < len(shortcutTemplates) {
			raw = shortcutTemplates[i]
		}
		compiled, err := build(entry, raw)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", entry.Name, err))
			continue
		}
		out = append(out, compiled)
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("agility-shortcuts.json: %d bad entries:\n%s", len(bad), strings.Join(bad, "\n"))
	}
	return out, nil
}
