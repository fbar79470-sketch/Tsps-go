package session

// Down translator for TSPS's interface, var, script and stat
// messages (Phase 157 G4 slice A), transcribed from the Kotlin
// gateway's down/Interfaces.kt plus session/InterfaceTree.kt and
// session/VarpMirror.kt (down_vars.go): wire behaviour only, no
// Kotlin copied. TSPS bundles some of these (WIDGET_OPEN_SUB carries
// varps, varbits, hidden components and scripts; WIDGET_RUN_SCRIPT
// carries vars and inventories); they are split here in the order
// the browser client applies them.
//
// OSRS wire forms are the rev-242 rsprot encoder layouts, recovered
// the same way sync.go recovered the rebuild forms (field order and
// byte transforms from the local rsprot jars, cross-checked against
// the prot table sizes, which every payload here matches). The p*
// writers below are those transforms:
//
//	p1      byte            p1Alt1  byte+128
//	p1Alt2  -byte           p1Alt3  128-byte
//	p2      hi, lo          p2Alt1  lo, hi
//	p2Alt2  hi, lo+128      p2Alt3  lo+128, hi
//	p4      b4 b3 b2 b1     p4Alt1  b1 b2 b3 b4   (little-endian)
//	p4Alt2  b2 b1 b4 b3     p4Alt3  b3 b4 b1 b2
//
// (b1 is the low byte, b4 the high byte.) A combined id
// (interface<<16 | component) is written with the p4 variant the
// packet calls for. Strings are NUL-terminated; rsprot writes them
// in Cp1252 and TSPS sends Latin-1, so bytes pass through one to
// one except the 0x80-0x9F range, where the two charsets differ
// (Kotlin transcodes through a Java string; here the raw byte is
// kept, which is the same byte the browser client showed).
//
// Gaps the coordinator must wire (all nil-safe, all degraded):
//
//   - DownHooks.Vars: cache var types (LoadVarTypes). Nil drops
//     every varbit and lets internal varp ids through, which the
//     real client disconnects on (see down_vars.go).
//   - DownHooks.Enums: cache enum lookup for the 161-root component
//     remap (LoadEnumTypes). Nil means no remap, so gameframe
//     mounts addressed on root 161 reach a fixed/modern root
//     unredirected.
//   - DownHooks.Exists: cache interface-component existence
//     (LoadInterfaceComponents). Nil lets component updates
//     through unchecked; TSPS's flat widget ids (5857 at login)
//     make the real client throw and disconnect.
//   - DownHooks.StockMarket: Grand Exchange offer varps
//     (7900-7955 in Kotlin's Items.kt StockMarket). Nil sends them
//     as ordinary varps (or drops them past the varp count).
//   - DownHooks.Inventories: inventories riding on
//     WIDGET_RUN_SCRIPT. Nil drops that trailer.
//   - VARP_BATCH (TSPS 43) is not handled, matching Kotlin, which
//     has no translator for it either; it reports handled=false.
//
// A malformed packet of a handled family returns an error and no
// messages; mirror/tree state may already be partly updated (Kotlin
// sends as it decodes and the session fails closed on the throw, so
// the coordinator should end the session on error rather than
// continue with half-applied state).

import "osrs-go-server/internal/protocol"

// DownHooks are the cache and sibling-translator dependencies of
// DownInterfaces. Every field may be nil; see the package comment
// for what each nil degrades.
type DownHooks struct {
	// Vars is the cache var configuration for the varp mirror.
	Vars VarTypes
	// Enums looks up an int->int cache enum entry (the per-root
	// component redirect enums). ok=false leaves the uid unchanged.
	Enums func(enumID, key int) (int, bool)
	// Exists reports whether the client has a component uid;
	// updates aimed at one it has not are dropped.
	Exists func(uid int) bool
	// StockMarket claims a Grand Exchange offer varp: handled=true
	// means the returned messages replace the varp message.
	StockMarket func(varp int, value int32) (msgs []Message, handled bool)
	// Inventories translates the inventory trailer of a
	// WIDGET_RUN_SCRIPT packet: rest is every byte after the vars,
	// in the items translator's own format, consumed whole.
	Inventories func(rest []byte) ([]Message, error)
	// OnDrop counts a dropped TSPS packet by opcode (Kotlin's
	// DropCounter.down).
	OnDrop func(opcode byte)
	// OnMissingComponent counts an update dropped because the
	// component does not exist (Kotlin's DropCounter
	// .missingComponent).
	OnMissingComponent func(uid int)
}

// DownInterfaces translates the TSPS interface/var/script/stat
// packet family. Not safe for concurrent use; one session goroutine
// owns it, as in Kotlin.
type DownInterfaces struct {
	hooks DownHooks
	varps *VarpMirror
	tree  *interfaceTree

	welcomeShown  bool
	summaryCombat int
}

// NewDownInterfaces builds the translator over hooks.
func NewDownInterfaces(hooks DownHooks) *DownInterfaces {
	return &DownInterfaces{
		hooks:         hooks,
		varps:         NewVarpMirror(hooks.Vars),
		tree:          newInterfaceTree(hooks.Enums),
		summaryCombat: -1,
	}
}

// Varps is the session varp mirror, for the coordinator's synthetic
// sends (name-set varbit at login, run varp 173) and the upstream
// translator's varbit reads.
func (d *DownInterfaces) Varps() *VarpMirror { return d.varps }

// WelcomeShown reports whether the welcome screen (378) is up; the
// upstream translator turns closing it into Play.
func (d *DownInterfaces) WelcomeShown() bool { return d.welcomeShown }

// Root is the top-level interface the client currently has.
func (d *DownInterfaces) Root() int { return d.tree.root }

// SetVarp is the synthetic-send form of a varp update (through the
// stock-market claim and the mirror), for coordinator use.
func (d *DownInterfaces) SetVarp(varp int, value int32) []Message {
	var out []Message
	d.varp(&out, varp, value)
	return out
}

// SetVarbit is the synthetic-send form of a varbit update.
func (d *DownInterfaces) SetVarbit(varbit int, value int32) []Message {
	if msg, ok := d.varps.SetVarbit(varbit, value); ok {
		return []Message{msg}
	}
	return nil
}

// Handle translates one TSPS server packet. handled=false means
// this family does not own the opcode and the coordinator should
// offer it to the next translator (or drop-count it).
func (d *DownInterfaces) Handle(packet protocol.Packet) (msgs []Message, handled bool, err error) {
	r := &byteReader{data: packet.Payload}
	out := &[]Message{}
	switch packet.Opcode {
	case protocol.ServerWidgetSetRoot:
		group, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		d.setRoot(out, group)
	case protocol.ServerWidgetOpen:
		group, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		modal, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		// Non-modal opens mount nothing in the browser either, and
		// custom interfaces have no OSRS group to open.
		if modal == 0 || group >= customInterfaceStart {
			d.drop(packet.Opcode)
		} else {
			target := d.tree.modalOpened(group)
			*out = append(*out, encodeIfOpenSub(target, group, modalType))
		}
	case protocol.ServerWidgetClose:
		group, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		if target, ok := d.tree.targetOf(group); ok {
			*out = append(*out, encodeIfCloseSub(target))
		}
	case protocol.ServerWidgetOpenSub:
		if err := d.openSubBundle(out, r); err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetCloseSub:
		raw, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		d.tree.setGameframe(raw, false)
		target := d.tree.remap(raw)
		d.tree.unmounted(target)
		*out = append(*out, encodeIfCloseSub(target))
	case protocol.ServerWidgetSetText:
		err = d.component(out, r, func(uid int) (Message, error) {
			text, err := r.str()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetText(uid, text), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetHidden:
		err = d.component(out, r, func(uid int) (Message, error) {
			hidden, err := r.u8()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetHide(uid, hidden != 0), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetItem:
		err = d.component(out, r, func(uid int) (Message, error) {
			obj, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			if obj == 0xffff {
				obj = -1
			}
			count, err := r.i32()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetObject(uid, obj, int32(count)), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetNpcHead:
		err = d.component(out, r, func(uid int) (Message, error) {
			npc, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetNpcHead(uid, npc), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetPlayerHead:
		err = d.component(out, r, func(uid int) (Message, error) {
			return encodeIfSetPlayerHead(uid), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetAnimation:
		err = d.component(out, r, func(uid int) (Message, error) {
			anim, err := r.s16()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetAnim(uid, anim), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetAngle:
		err = d.component(out, r, func(uid int) (Message, error) {
			angleX, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			angleY, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			zoom, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetAngle(uid, angleX, angleY, zoom), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetRotateSpeed:
		err = d.component(out, r, func(uid int) (Message, error) {
			packed, err := r.i32()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetRotateSpeed(uid, int(int16(packed)), int(int16(packed>>16))), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetModel:
		err = d.component(out, r, func(uid int) (Message, error) {
			model, err := r.i32()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetModel(uid, int32(model)), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetPosition:
		err = d.component(out, r, func(uid int) (Message, error) {
			x, err := r.s16()
			if err != nil {
				return Message{}, err
			}
			y, err := r.s16()
			if err != nil {
				return Message{}, err
			}
			return encodeIfSetPosition(uid, x, y), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetColour:
		err = d.component(out, r, func(uid int) (Message, error) {
			rgb, err := r.u16()
			if err != nil {
				return Message{}, err
			}
			// TSPS's 15-bit RGB is already the client's packing
			// (r<<10 | g<<5 | b); Kotlin splits and rsprot repacks.
			return encodeIfSetColour(uid, rgb), nil
		})
		if err != nil {
			return nil, true, err
		}
	case protocol.ServerWidgetSetFlags:
		raw, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		flags, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		d.events(out, d.tree.remap(raw), -1, -1, int32(flags))
	case protocol.ServerWidgetSetFlagsRange:
		raw, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		start, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		end, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		flags, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		d.events(out, d.tree.remap(raw), start, end, int32(flags))
	case protocol.ServerWidgetSetFlagsRangeV2:
		raw, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		startRaw, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		endRaw, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		flags, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		ops, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		uid := d.tree.remap(raw)
		if d.exists(uid) {
			*out = append(*out, encodeIfSetEvents(uid, signed16(startRaw), signed16(endRaw),
				withTargetEvents(uid, int32(flags)), int32(ops)))
		} else {
			d.missing(uid)
		}
	case protocol.ServerWidgetRunScript:
		if err := d.runScriptBundle(out, r); err != nil {
			return nil, true, err
		}
	case protocol.ServerRunClientScript:
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		args, err := readScriptArgs(r)
		if err != nil {
			return nil, true, err
		}
		*out = append(*out, encodeRunClientScript(id, args))
	case protocol.ServerTriggerOndialogabort:
		*out = append(*out, Message{Name: "TRIGGER_ONDIALOGABORT"})
	case protocol.ServerVarpSmall:
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		value, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		d.varp(out, id, int32(value))
	case protocol.ServerVarpLarge:
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		value, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		d.varp(out, id, int32(value))
	case protocol.ServerVarpLong:
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		value, err := r.i64()
		if err != nil {
			return nil, true, err
		}
		*out = append(*out, encodeVarpLong(id, value))
	case protocol.ServerVarbit:
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		value, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		if msg, ok := d.varps.SetVarbit(id, int32(value)); ok {
			*out = append(*out, msg)
		} else {
			d.drop(packet.Opcode)
		}
	case protocol.ServerSkillsSnapshot, protocol.ServerSkillsDelta:
		if err := d.stats(out, r); err != nil {
			return nil, true, err
		}
	default:
		return nil, false, nil
	}
	return *out, true, nil
}

const (
	modalType            = 0
	customInterfaceStart = 30000
	welcomeScreen        = 378
	setLayoutScript      = 3998

	inventoryUID          = 149 << 16
	inventoryTargetEvents = (0x3f << 11) | (1 << 21)
	oldOpBits             = 0x3ff
	combatLevelVarbit     = 13027
	summaryCombatScript   = 3954
	summaryContentsUID    = (712 << 16) | 2
	summaryClickLayerUID  = (712 << 16) | 3
	scriptArgString       = 0
	scriptArgLong         = 2
	longScriptType        = 0xcf // Cp1252 'Ï', rsprot's long type char
)

// windowModeLayout is each gameframe root's layout as script 3998
// takes it: 0 fixed, 1 resizable classic, 2 resizable modern.
var windowModeLayout = map[int]int{548: 0, 161: 1, 164: 2}

func (d *DownInterfaces) drop(opcode byte) {
	if d.hooks.OnDrop != nil {
		d.hooks.OnDrop(opcode)
	}
}

func (d *DownInterfaces) missing(uid int) {
	if d.hooks.OnMissingComponent != nil {
		d.hooks.OnMissingComponent(uid)
	}
}

func (d *DownInterfaces) exists(uid int) bool {
	return d.hooks.Exists == nil || d.hooks.Exists(uid)
}

// varp routes one varp update: Grand Exchange offer varps to the
// stock market, the rest through the mirror. A mirror refusal is
// drop-counted as VARP_LARGE whatever form arrived, as in Kotlin.
func (d *DownInterfaces) varp(out *[]Message, id int, value int32) {
	if d.hooks.StockMarket != nil {
		if msgs, handled := d.hooks.StockMarket(id, value); handled {
			*out = append(*out, msgs...)
			return
		}
	}
	if msg, ok := d.varps.SetVarp(id, value); ok {
		*out = append(*out, msg)
	} else {
		d.drop(protocol.ServerVarpLarge)
	}
}

// setRoot handles WIDGET_SET_ROOT. TSPS shows the welcome screen as
// the browser's root; live keeps the game behind it, logging in on
// root 165 with the gameframe moved there and the welcome screen as
// a modal in 165:40, and on Play closes it and moves the gameframe
// to the player's root. Any other root change (a game client layout
// chosen in the settings) moves the mounts the same way, after
// setting the client's window mode to match (script 3998, which the
// browser does not need because it sizes itself).
func (d *DownInterfaces) setRoot(out *[]Message, group int) {
	from := d.tree.root
	wasWelcome := d.welcomeShown
	d.welcomeShown = group == welcomeScreen
	if wasWelcome {
		*out = append(*out, encodeIfCloseSub(loginRoot<<16|welcomeSlot))
	}
	if d.welcomeShown {
		d.tree.setRoot(loginRoot)
	} else {
		d.tree.setRoot(group)
	}
	if layout, ok := windowModeLayout[d.tree.root]; ok {
		*out = append(*out, encodeRunClientScript(setLayoutScript, []scriptArg{intArg(layout)}))
	}
	*out = append(*out, encodeIfOpenTop(d.tree.root))
	// The browser moves TSPS's mounts to a new root itself; the
	// official client needs each one moved.
	for _, move := range d.tree.moves(from) {
		*out = append(*out, encodeIfMoveSub(move[0], move[1]))
	}
	if d.welcomeShown {
		d.openSub(out, loginRoot<<16|welcomeSlot, welcomeScreen, modalType)
	}
}

func (d *DownInterfaces) openSub(out *[]Message, target, group, typ int) {
	d.tree.mounted(target, group)
	*out = append(*out, encodeIfOpenSub(target, group, typ))
}

// openSubBundle is WIDGET_OPEN_SUB: target, group, type, then
// varps, varbits, hidden uids, pre and post scripts. The vars and
// pre-scripts apply even when the group itself is a custom
// interface the client cannot open; the mount, hidden set and
// post-scripts do not.
func (d *DownInterfaces) openSubBundle(out *[]Message, r *byteReader) error {
	raw, err := r.i32()
	if err != nil {
		return err
	}
	target := d.tree.remap(raw)
	group, err := r.u16()
	if err != nil {
		return err
	}
	typ, err := r.u8()
	if err != nil {
		return err
	}
	varpCount, err := r.optionalU8()
	if err != nil {
		return err
	}
	for i := 0; i < varpCount; i++ {
		id, err := r.u16()
		if err != nil {
			return err
		}
		value, err := r.i32()
		if err != nil {
			return err
		}
		d.varp(out, id, int32(value))
	}
	varbitCount, err := r.optionalU8()
	if err != nil {
		return err
	}
	for i := 0; i < varbitCount; i++ {
		id, err := r.u16()
		if err != nil {
			return err
		}
		value, err := r.i32()
		if err != nil {
			return err
		}
		if msg, ok := d.varps.SetVarbit(id, int32(value)); ok {
			*out = append(*out, msg)
		}
	}
	hiddenCount, err := r.optionalU8()
	if err != nil {
		return err
	}
	hidden := make([]int, 0, hiddenCount)
	for i := 0; i < hiddenCount; i++ {
		uid, err := r.i32()
		if err != nil {
			return err
		}
		hidden = append(hidden, uid)
	}
	preScripts, err := readScripts(r)
	if err != nil {
		return err
	}
	postScripts, err := readScripts(r)
	if err != nil {
		return err
	}
	*out = append(*out, preScripts...)
	if group >= customInterfaceStart {
		d.drop(protocol.ServerWidgetOpenSub)
		return nil
	}
	d.tree.setGameframe(raw, true)
	d.openSub(out, target, group, typ)
	for _, uid := range hidden {
		if d.exists(uid) {
			*out = append(*out, encodeIfSetHide(uid, true))
		} else {
			d.missing(uid)
		}
	}
	*out = append(*out, postScripts...)
	return nil
}

// runScriptBundle is WIDGET_RUN_SCRIPT: i32 script (-1: vars only),
// args, u16-counted varps and varbits (i32 ids here, unlike the
// open-sub bundle), then the inventory trailer. The script runs
// last, after the vars and inventories it reads.
func (d *DownInterfaces) runScriptBundle(out *[]Message, r *byteReader) error {
	id, err := r.i32()
	if err != nil {
		return err
	}
	args, err := readScriptArgs(r)
	if err != nil {
		return err
	}
	varpCount, err := r.u16()
	if err != nil {
		return err
	}
	for i := 0; i < varpCount; i++ {
		varpID, err := r.i32()
		if err != nil {
			return err
		}
		value, err := r.i32()
		if err != nil {
			return err
		}
		d.varp(out, varpID, int32(value))
	}
	varbitCount, err := r.u16()
	if err != nil {
		return err
	}
	for i := 0; i < varbitCount; i++ {
		varbitID, err := r.i32()
		if err != nil {
			return err
		}
		value, err := r.i32()
		if err != nil {
			return err
		}
		if msg, ok := d.varps.SetVarbit(varbitID, int32(value)); ok {
			*out = append(*out, msg)
		}
	}
	if r.remaining() > 0 && d.hooks.Inventories != nil {
		msgs, err := d.hooks.Inventories(r.data[r.offset:])
		if err != nil {
			return err
		}
		*out = append(*out, msgs...)
	}
	if id >= 0 {
		*out = append(*out, encodeRunClientScript(id, args))
	}
	return nil
}

// scriptArg is one client-script argument as TSPS tags it: string,
// long, or (any other tag) int.
type scriptArg struct {
	kind byte // 's', longScriptType, or 'i'
	str  string
	num  int64
}

func intArg(v int) scriptArg { return scriptArg{kind: 'i', num: int64(v)} }

func readScriptArgs(r *byteReader) ([]scriptArg, error) {
	count, err := r.u8()
	if err != nil {
		return nil, err
	}
	args := make([]scriptArg, 0, count)
	for i := 0; i < count; i++ {
		tag, err := r.u8()
		if err != nil {
			return nil, err
		}
		switch tag {
		case scriptArgString:
			s, err := r.str()
			if err != nil {
				return nil, err
			}
			args = append(args, scriptArg{kind: 's', str: s})
		case scriptArgLong:
			v, err := r.i64()
			if err != nil {
				return nil, err
			}
			args = append(args, scriptArg{kind: longScriptType, num: v})
		default:
			v, err := r.i32()
			if err != nil {
				return nil, err
			}
			args = append(args, scriptArg{kind: 'i', num: int64(v)})
		}
	}
	return args, nil
}

// readScripts is one optional-u8-counted script list from the
// open-sub bundle: i32 id plus args, args absent at end of packet.
func readScripts(r *byteReader) ([]Message, error) {
	count, err := r.optionalU8()
	if err != nil {
		return nil, err
	}
	msgs := make([]Message, 0, count)
	for i := 0; i < count; i++ {
		id, err := r.i32()
		if err != nil {
			return nil, err
		}
		var args []scriptArg
		if r.remaining() > 0 {
			args, err = readScriptArgs(r)
			if err != nil {
				return nil, err
			}
		}
		msgs = append(msgs, encodeRunClientScript(id, args))
	}
	return msgs, nil
}

// events is the old-format flags form: ops 1-10 ride in bits 1-10
// of flags, IF_SETEVENTS_V2 wants them in events2.
func (d *DownInterfaces) events(out *[]Message, uid, start, end int, flags int32) {
	if !d.exists(uid) {
		d.missing(uid)
		return
	}
	ops := (flags >> 1) & oldOpBits
	events1 := withTargetEvents(uid, flags) &^ (oldOpBits << 1)
	*out = append(*out, encodeIfSetEvents(uid, signed16(start), signed16(end), events1, ops))
}

// withTargetEvents adds the inventory target events live sets and
// TSPS leaves out: the official client only lets a selected spell
// or Use land on a slot whose events say it is a target (bit 21),
// and an item's own Use reaches what bits 11-16 allow.
func withTargetEvents(uid int, flags int32) int32 {
	if uid == inventoryUID {
		return flags | inventoryTargetEvents
	}
	return flags
}

// stats is SKILLS_SNAPSHOT / SKILLS_DELTA: per skill an
// UPDATE_STAT_V2, then the combat level into its varbit (the
// browser works it out itself) and the character-summary script.
func (d *DownInterfaces) stats(out *[]Message, r *byteReader) error {
	count, err := r.u8()
	if err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		stat, err := r.u8()
		if err != nil {
			return err
		}
		experience, err := r.i32()
		if err != nil {
			return err
		}
		if _, err := r.u8(); err != nil { // base level
			return err
		}
		if _, err := r.u8(); err != nil { // virtual level
			return err
		}
		if _, err := r.u8(); err != nil { // boost + 128
			return err
		}
		current, err := r.u8()
		if err != nil {
			return err
		}
		*out = append(*out, encodeUpdateStat(stat, current, int32(experience)))
	}
	if _, err := r.u16(); err != nil { // total level
		return err
	}
	combat, err := r.u8()
	if err != nil {
		return err
	}
	if msg, ok := d.varps.SetVarbit(combatLevelVarbit, int32(combat)); ok {
		*out = append(*out, msg)
	}
	d.summaryCombatLevel(out, combat)
	return nil
}

// summaryCombatLevel runs script 3954, the only way the official
// client sets the character summary's (712) combat-level varc; the
// script lays out the summary rows, so it waits until 712 is
// mounted and runs again only when the level changes.
func (d *DownInterfaces) summaryCombatLevel(out *[]Message, combat int) {
	if combat == d.summaryCombat || !d.exists(summaryContentsUID) {
		return
	}
	d.summaryCombat = combat
	*out = append(*out, encodeRunClientScript(summaryCombatScript,
		[]scriptArg{intArg(summaryContentsUID), intArg(summaryClickLayerUID), intArg(combat)}))
}

// component decodes one component-addressed update: the uid is
// remapped to the active root, the rest of the packet is read by
// build either way, and the message is dropped if the client does
// not have the component.
func (d *DownInterfaces) component(out *[]Message, r *byteReader, build func(uid int) (Message, error)) error {
	raw, err := r.i32()
	if err != nil {
		return err
	}
	uid := d.tree.remap(raw)
	msg, err := build(uid)
	if err != nil {
		return err
	}
	if d.exists(uid) {
		*out = append(*out, msg)
	} else {
		d.missing(uid)
	}
	return nil
}

func signed16(v int) int {
	if v == 0xffff {
		return -1
	}
	return v
}

// Extra byteReader forms this translator needs (mirror.go has the
// rest).
func (r *byteReader) s16() (int, error) {
	v, err := r.u16()
	return int(int16(v)), err
}

func (r *byteReader) i64() (int64, error) {
	hi, err := r.i32()
	if err != nil {
		return 0, err
	}
	lo, err := r.i32()
	if err != nil {
		return 0, err
	}
	return int64(hi)<<32 | int64(uint32(lo)), nil
}

// optionalU8 is a count byte that may be absent at end of packet.
func (r *byteReader) optionalU8() (int, error) {
	if r.remaining() == 0 {
		return 0, nil
	}
	return r.u8()
}

// interfaceTree is which top-level interface the client has and
// where interfaces are mounted on it, transcribed from Kotlin's
// session/InterfaceTree.kt. TSPS addresses every gameframe mount by
// its component on the resizable root (161) and lets the browser
// move it to the active root; the official client needs the real
// component, which the cache's per-root redirect enums give.
type interfaceTree struct {
	enums func(enumID, key int) (int, bool)
	root  int
	// mounts is group -> component it is mounted on, for
	// WIDGET_OPEN/WIDGET_CLOSE, which carry no target.
	mounts map[int]int
	// gameframe is the resizable-root components TSPS has mounted
	// something on, kept across roots, in mount order.
	gameframe []int
	inFrame   map[int]bool
	// modals is group -> resizable-root component of a WIDGET_OPEN
	// modal, kept across roots: the client leaves an open modal
	// where it was when the root changes, so it moves with the
	// gameframe.
	modals map[int]int
}

const (
	resizableRoot = 161
	mainModal     = 16
	loginRoot     = 165
	welcomeSlot   = 40
)

// redirectEnumByRoot maps a root to the cache enum mapping each 161
// component to that root's (the client's own pane redirects).
var redirectEnumByRoot = map[int]int{548: 1129, 164: 1131, loginRoot: 1132, 601: 1745}

func newInterfaceTree(enums func(enumID, key int) (int, bool)) *interfaceTree {
	return &interfaceTree{
		enums:   enums,
		root:    resizableRoot,
		mounts:  make(map[int]int),
		inFrame: make(map[int]bool),
		modals:  make(map[int]int),
	}
}

func (t *interfaceTree) setRoot(group int) {
	t.root = group
	t.mounts = make(map[int]int)
}

// remap is uid on the active root, when it addresses a
// resizable-root component.
func (t *interfaceTree) remap(uid int) int { return t.remapOn(uid, t.root) }

func (t *interfaceTree) remapOn(uid, onRoot int) int {
	if uid>>16 != resizableRoot || onRoot == resizableRoot || t.enums == nil {
		return uid
	}
	enumID, ok := redirectEnumByRoot[onRoot]
	if !ok {
		return uid
	}
	if mapped, ok := t.enums(enumID, uid); ok {
		return mapped
	}
	return uid
}

// setGameframe records TSPS mounting a group on resizable-root
// component uid, or (mounted=false) closing it. Whatever opens or
// closes there takes a modal's place.
func (t *interfaceTree) setGameframe(uid int, mounted bool) {
	if uid>>16 != resizableRoot {
		return
	}
	for group, at := range t.modals {
		if at == uid {
			delete(t.modals, group)
		}
	}
	if mounted {
		if !t.inFrame[uid] {
			t.inFrame[uid] = true
			t.gameframe = append(t.gameframe, uid)
		}
	} else if t.inFrame[uid] {
		delete(t.inFrame, uid)
		for i, at := range t.gameframe {
			if at == uid {
				t.gameframe = append(t.gameframe[:i], t.gameframe[i+1:]...)
				break
			}
		}
	}
}

// moves is each gameframe mount and modal as it sits on from and on
// the active root, where the two differ.
func (t *interfaceTree) moves(from int) [][2]int {
	var out [][2]int
	seen := make(map[int]bool)
	add := func(uid int) {
		if seen[uid] {
			return
		}
		seen[uid] = true
		source, target := t.remapOn(uid, from), t.remap(uid)
		if source != target {
			out = append(out, [2]int{source, target})
		}
	}
	for _, uid := range t.gameframe {
		add(uid)
	}
	// Kotlin iterates a hash map here, so modal move order is
	// unspecified there too; group order keeps ours deterministic.
	groups := make([]int, 0, len(t.modals))
	for group := range t.modals {
		groups = append(groups, group)
	}
	for i := 1; i < len(groups); i++ {
		for j := i; j > 0 && groups[j] < groups[j-1]; j-- {
			groups[j], groups[j-1] = groups[j-1], groups[j]
		}
	}
	for _, group := range groups {
		add(t.modals[group])
	}
	return out
}

func (t *interfaceTree) mounted(target, group int) { t.mounts[group] = target }

// unmounted forgets whichever group was mounted on target.
func (t *interfaceTree) unmounted(target int) {
	for group, at := range t.mounts {
		if at == target {
			delete(t.mounts, group)
			return
		}
	}
}

// modalOpened is TSPS's untargeted WIDGET_OPEN: it goes in the main
// modal area, replacing any modal there, and returns where that is
// on the active root.
func (t *interfaceTree) modalOpened(group int) int {
	uid := resizableRoot<<16 | mainModal
	for other, at := range t.modals {
		if at == uid {
			delete(t.modals, other)
		}
	}
	t.modals[group] = uid
	return t.remap(uid)
}

// targetOf is where group is mounted on the active root, for
// WIDGET_CLOSE; it is forgotten.
func (t *interfaceTree) targetOf(group int) (int, bool) {
	if target, ok := t.mounts[group]; ok {
		delete(t.mounts, group)
		return target, true
	}
	if uid, ok := t.modals[group]; ok {
		delete(t.modals, group)
		return t.remap(uid), true
	}
	return 0, false
}

// downWriter builds one OSRS payload with the rsprot byte
// transforms defined at the top of this file.
type downWriter struct{ buf []byte }

func (w *downWriter) p1(v int)     { w.buf = append(w.buf, byte(v)) }
func (w *downWriter) p1Alt1(v int) { w.p1(v + 128) }
func (w *downWriter) p1Alt2(v int) { w.p1(-v) }
func (w *downWriter) p1Alt3(v int) { w.p1(128 - v) }

func (w *downWriter) p2(v int) {
	w.p1(v >> 8)
	w.p1(v)
}

func (w *downWriter) p2Alt1(v int) {
	w.p1(v)
	w.p1(v >> 8)
}

func (w *downWriter) p2Alt2(v int) {
	w.p1(v >> 8)
	w.p1(v + 128)
}

func (w *downWriter) p2Alt3(v int) {
	w.p1(v + 128)
	w.p1(v >> 8)
}

func (w *downWriter) p4(v int32) {
	w.p1(int(v >> 24))
	w.p1(int(v >> 16))
	w.p1(int(v >> 8))
	w.p1(int(v))
}

func (w *downWriter) p4Alt1(v int32) {
	w.p1(int(v))
	w.p1(int(v >> 8))
	w.p1(int(v >> 16))
	w.p1(int(v >> 24))
}

func (w *downWriter) p4Alt2(v int32) {
	w.p1(int(v >> 8))
	w.p1(int(v))
	w.p1(int(v >> 24))
	w.p1(int(v >> 16))
}

func (w *downWriter) p4Alt3(v int32) {
	w.p1(int(v >> 16))
	w.p1(int(v >> 24))
	w.p1(int(v))
	w.p1(int(v >> 8))
}

func (w *downWriter) p8(v int64) {
	for shift := 56; shift >= 0; shift -= 8 {
		w.p1(int(v >> uint(shift)))
	}
}

// pjstr is a NUL-terminated string, Latin-1 bytes one to one.
func (w *downWriter) pjstr(s string) {
	for _, r := range s {
		if r > 0xff {
			w.p1('?')
		} else {
			w.p1(int(r))
		}
	}
	w.p1(0)
}

// The IF_* / script / stat encoders. Field order and transforms are
// the rev-242 rsprot encoders'; each payload length matches its
// prot table row (asserted in the tests through Channel.validate).

func encodeIfOpenTop(group int) Message {
	w := &downWriter{}
	w.p2Alt2(group)
	return Message{Name: "IF_OPENTOP", Payload: w.buf}
}

func encodeIfOpenSub(target, group, typ int) Message {
	w := &downWriter{}
	w.p4Alt2(int32(target))
	w.p2Alt2(group)
	w.p1(typ)
	return Message{Name: "IF_OPENSUB", Payload: w.buf}
}

func encodeIfCloseSub(target int) Message {
	w := &downWriter{}
	w.p4(int32(target))
	return Message{Name: "IF_CLOSESUB", Payload: w.buf}
}

func encodeIfMoveSub(source, target int) Message {
	w := &downWriter{}
	w.p4Alt1(int32(target))
	w.p4Alt3(int32(source))
	return Message{Name: "IF_MOVESUB", Payload: w.buf}
}

func encodeIfSetText(uid int, text string) Message {
	w := &downWriter{}
	w.p4Alt3(int32(uid))
	w.pjstr(text)
	return Message{Name: "IF_SETTEXT", Payload: w.buf}
}

func encodeIfSetHide(uid int, hidden bool) Message {
	w := &downWriter{}
	if hidden {
		w.p1Alt1(1)
	} else {
		w.p1Alt1(0)
	}
	w.p4Alt3(int32(uid))
	return Message{Name: "IF_SETHIDE", Payload: w.buf}
}

func encodeIfSetObject(uid, obj int, count int32) Message {
	w := &downWriter{}
	w.p2Alt2(obj)
	w.p4(count)
	w.p4Alt1(int32(uid))
	return Message{Name: "IF_SETOBJECT", Payload: w.buf}
}

func encodeIfSetNpcHead(uid, npc int) Message {
	w := &downWriter{}
	w.p2Alt2(npc)
	w.p4(int32(uid))
	return Message{Name: "IF_SETNPCHEAD", Payload: w.buf}
}

func encodeIfSetPlayerHead(uid int) Message {
	w := &downWriter{}
	w.p4Alt2(int32(uid))
	return Message{Name: "IF_SETPLAYERHEAD", Payload: w.buf}
}

func encodeIfSetAnim(uid, anim int) Message {
	w := &downWriter{}
	w.p2Alt3(anim)
	w.p4Alt2(int32(uid))
	return Message{Name: "IF_SETANIM", Payload: w.buf}
}

func encodeIfSetAngle(uid, angleX, angleY, zoom int) Message {
	w := &downWriter{}
	w.p2Alt2(zoom)
	w.p4Alt2(int32(uid))
	w.p2(angleY)
	w.p2Alt1(angleX)
	return Message{Name: "IF_SETANGLE", Payload: w.buf}
}

func encodeIfSetRotateSpeed(uid, xSpeed, ySpeed int) Message {
	w := &downWriter{}
	w.p2(ySpeed)
	w.p4Alt1(int32(uid))
	w.p2Alt2(xSpeed)
	return Message{Name: "IF_SETROTATESPEED", Payload: w.buf}
}

func encodeIfSetModel(uid int, model int32) Message {
	w := &downWriter{}
	w.p4(int32(uid))
	w.p4Alt3(model)
	return Message{Name: "IF_SETMODEL_V2", Payload: w.buf}
}

func encodeIfSetPosition(uid, x, y int) Message {
	w := &downWriter{}
	w.p2Alt1(y)
	w.p2Alt2(x)
	w.p4Alt1(int32(uid))
	return Message{Name: "IF_SETPOSITION", Payload: w.buf}
}

func encodeIfSetColour(uid, packed15 int) Message {
	w := &downWriter{}
	w.p2(packed15)
	w.p4Alt2(int32(uid))
	return Message{Name: "IF_SETCOLOUR", Payload: w.buf}
}

func encodeIfSetEvents(uid, start, end int, events1, events2 int32) Message {
	w := &downWriter{}
	w.p4Alt3(events1)
	w.p4(int32(uid))
	w.p4Alt1(events2)
	w.p2Alt1(end)
	w.p2Alt1(start)
	return Message{Name: "IF_SETEVENTS_V2", Payload: w.buf}
}

// encodeRunClientScript is RUNCLIENTSCRIPT: the type chars as a
// string ('s' string, 'i' int, 0xCF long), the values in reverse
// order (string NUL-terminated, long p8, int p4), then the script
// id as p4.
func encodeRunClientScript(id int, args []scriptArg) Message {
	w := &downWriter{}
	for _, arg := range args {
		w.p1(int(arg.kind))
	}
	w.p1(0)
	for i := len(args) - 1; i >= 0; i-- {
		switch args[i].kind {
		case 's':
			w.pjstr(args[i].str)
		case longScriptType:
			w.p8(args[i].num)
		default:
			w.p4(int32(args[i].num))
		}
	}
	w.p4(int32(id))
	return Message{Name: "RUNCLIENTSCRIPT", Payload: w.buf}
}

// encodeUpdateStat is UPDATE_STAT_V2 with the current level as both
// the current and invisible-boosted level, as Kotlin sends it:
// p4Alt2(experience), p1(boosted), p1Alt2(stat), p1Alt3(current).
func encodeUpdateStat(stat, current int, experience int32) Message {
	w := &downWriter{}
	w.p4Alt2(experience)
	w.p1(current)
	w.p1Alt2(stat)
	w.p1Alt3(current)
	return Message{Name: "UPDATE_STAT_V2", Payload: w.buf}
}
