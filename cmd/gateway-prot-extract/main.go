// Command gateway-prot-extract regenerates
// internal/gateway/prot/tables_gen.go from the rsprot rev-242 jars in the
// local Gradle cache.
//
// There is no java/javap on this machine, so this tool parses JVM class
// files itself: constant pool, field table (ConstantValue attributes for
// the ProtId constant holders), and a small operand-stack simulation of
// each Prot enum's <clinit> bytecode to recover (name, ordinal, opcode,
// size) for every enum entry. See the prot package documentation for the
// source layout, counts, and known anomalies.
//
// Usage (from the osrs-go-server repo root):
//
//	go run ./cmd/gateway-prot-extract
//
// Flags override the jar root and output path. The newest
// 1.0.0-ALPHA-<date> jar containing each target class wins, so a cache
// holding several rsprot versions still extracts deterministically.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// target is one table to extract.
type target struct {
	varName string // generated Go variable name
	entry   string // class entry path inside a jar
	enum    bool   // true: Prot enum with sizes; false: ProtId constants
	comment string // doc comment for the generated variable
}

var targets = []target{
	{"GameClientProt", "net/rsprot/protocol/game/incoming/prot/GameClientProt.class", true,
		"GameClientProt is the client->server game protocol (enum table, with sizes)."},
	{"GameServerProt", "net/rsprot/protocol/game/outgoing/prot/GameServerProt.class", true,
		"GameServerProt is the server->client game protocol (enum table, with sizes).\n// Nine zone sub-packet entries carry Opcode == NoOpcode; see the package doc."},
	{"Js5ClientProt", "net/rsprot/protocol/common/js5/incoming/prot/Js5ClientProt.class", true,
		"Js5ClientProt is the client->server JS5 protocol (enum table, with sizes)."},
	{"Js5ServerProt", "net/rsprot/protocol/common/js5/outgoing/prot/Js5ServerProt.class", true,
		"Js5ServerProt is rsprot's modelling of the JS5 group response (enum table).\n// It is not opcode-framed on the wire; see the package doc."},
	{"LoginClientProt", "net/rsprot/protocol/common/loginprot/incoming/prot/LoginClientProt.class", true,
		"LoginClientProt is the client->server login protocol (enum table, with sizes)."},
	{"LoginServerProt", "net/rsprot/protocol/common/loginprot/outgoing/prot/LoginServerProt.class", true,
		"LoginServerProt is the server->client login protocol (enum table, with sizes)."},
	{"GameClientProtID", "net/rsprot/protocol/game/incoming/prot/GameClientProtId.class", false,
		"GameClientProtID is the client->server game opcode constants (no sizes)."},
	{"GameServerProtID", "net/rsprot/protocol/game/outgoing/prot/GameServerProtId.class", false,
		"GameServerProtID is the server->client game opcode constants (no sizes).\n// It alone names opcode 137 (UNHANDLED), which has no enum entry."},
	{"Js5ClientProtID", "net/rsprot/protocol/common/js5/incoming/prot/Js5ClientProtId.class", false,
		"Js5ClientProtID is the client->server JS5 opcode constants (no sizes)."},
	{"LoginClientProtID", "net/rsprot/protocol/common/loginprot/incoming/prot/LoginClientProtId.class", false,
		"LoginClientProtID is the client->server login opcode constants (no sizes).\n// Opcode 32 is named differently here than in LoginClientProt; see the package doc."},
	{"LoginServerProtID", "net/rsprot/protocol/common/loginprot/outgoing/prot/LoginServerProtId.class", false,
		"LoginServerProtID is the server->client login opcode constants (no sizes)."},
	{"ZoneProtID", "net/rsprot/protocol/internal/game/outgoing/codec/zone/payload/OldSchoolZoneProt.class", false,
		"ZoneProtID is the zone sub-protocol opcode constants (no sizes), nested\n// inside server zone packets."},
}

// crossCheck pairs an enum table with its ProtId table: names present in
// both must agree on opcode; names present in only one are reported.
var crossChecks = [][2]string{
	{"GameClientProt", "GameClientProtID"},
	{"GameServerProt", "GameServerProtID"},
	{"Js5ClientProt", "Js5ClientProtID"},
	{"LoginClientProt", "LoginClientProtID"},
	{"LoginServerProt", "LoginServerProtID"},
}

type row struct {
	name   string
	opcode int
	size   int // enum tables only; -3 (SizeUnknown) for ProtId tables
}

func main() {
	home, _ := os.UserHomeDir()
	root := flag.String("root",
		filepath.Join(home, "workspace/tsps-android/sdk/gradle-home/caches/modules-2/files-2.1/net.rsprot"),
		"directory holding the net.rsprot jars (searched recursively)")
	out := flag.String("out", "internal/gateway/prot/tables_gen.go",
		"generated Go file to write")
	flag.Parse()
	if err := run(*root, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gateway-prot-extract:", err)
		os.Exit(1)
	}
}

func run(root, out string) error {
	jars, err := findJars(root)
	if err != nil {
		return err
	}
	if len(jars) == 0 {
		return fmt.Errorf("no jars under %s", root)
	}

	tables := map[string][]row{}
	sources := map[string]string{} // varName -> "jar entry"
	for _, t := range targets {
		jar, data, err := loadClass(jars, t.entry)
		if err != nil {
			return fmt.Errorf("%s: %w", t.varName, err)
		}
		cf, err := parseClass(data)
		if err != nil {
			return fmt.Errorf("%s (%s in %s): %w", t.varName, t.entry, jar, err)
		}
		var rows []row
		if t.enum {
			rows, err = enumRows(cf)
		} else {
			rows, err = constRows(cf)
		}
		if err != nil {
			return fmt.Errorf("%s (%s in %s): %w", t.varName, t.entry, jar, err)
		}
		if len(rows) == 0 {
			return fmt.Errorf("%s: no rows extracted", t.varName)
		}
		tables[t.varName] = rows
		sources[t.varName] = filepath.Base(jar) + " " + t.entry
		fmt.Printf("%s: %d rows from %s\n", t.varName, len(rows), sources[t.varName])
	}

	for _, pair := range crossChecks {
		if err := crossCheck(pair[0], tables[pair[0]], pair[1], tables[pair[1]]); err != nil {
			return err
		}
	}

	src, err := generate(tables, sources)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, src, 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", out)
	return nil
}

func crossCheck(enumName string, enumRows []row, idName string, idRows []row) error {
	ids := map[string]int{}
	for _, r := range idRows {
		ids[r.name] = r.opcode
	}
	seen := map[string]bool{}
	for _, r := range enumRows {
		seen[r.name] = true
		if op, ok := ids[r.name]; ok {
			if op != r.opcode {
				return fmt.Errorf("%s/%s: %s opcode mismatch: enum %d, ProtId %d",
					enumName, idName, r.name, r.opcode, op)
			}
		} else {
			fmt.Printf("note: %s only in %s (opcode %d)\n", r.name, enumName, r.opcode)
		}
	}
	for _, r := range idRows {
		if !seen[r.name] {
			fmt.Printf("note: %s only in %s (opcode %d)\n", r.name, idName, r.opcode)
		}
	}
	return nil
}

func generate(tables map[string][]row, sources map[string]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by cmd/gateway-prot-extract from the rsprot rev-242\n")
	b.WriteString("// jars in the local Gradle cache. DO NOT EDIT.\n")
	b.WriteString("//\n")
	b.WriteString("// Each table lists its source jar and class entry. Enum tables carry\n")
	b.WriteString("// payload sizes (VarByte/VarShort for length-prefixed packets); ProtId\n")
	b.WriteString("// tables carry opcodes only, with Size == SizeUnknown. See the package\n")
	b.WriteString("// documentation in doc.go for counts, semantics, and known anomalies.\n")
	b.WriteString("\npackage prot\n")
	for _, t := range targets {
		fmt.Fprintf(&b, "\n// %s\n// Source: %s\nvar %s = Table{\n", t.comment, sources[t.varName], t.varName)
		for _, r := range tables[t.varName] {
			size := strconv.Itoa(r.size)
			switch r.size {
			case -1:
				if t.enum {
					size = "VarByte"
				}
			case -2:
				size = "VarShort"
			case -3:
				size = "SizeUnknown"
			}
			opcode := strconv.Itoa(r.opcode)
			if t.enum && r.opcode == -1 {
				opcode = "NoOpcode"
			}
			fmt.Fprintf(&b, "\t{Name: %q, Opcode: %s, Size: %s},\n", r.name, opcode, size)
		}
		b.WriteString("}\n")
	}
	return format.Source(b.Bytes())
}

// --- jar discovery ---

var versionRe = regexp.MustCompile(`ALPHA-(\d+)`)

func findJars(root string) ([]string, error) {
	var jars []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".jar") {
			jars = append(jars, path)
		}
		return nil
	})
	sort.Strings(jars)
	return jars, err
}

// loadClass returns the newest jar containing entry and the class bytes.
// "Newest" is the largest ALPHA-<date> version in the jar path; ties with
// different bytes are an error rather than a silent pick.
func loadClass(jars []string, entry string) (string, []byte, error) {
	var bestJar string
	var bestData []byte
	bestVer := ""
	for _, jar := range jars {
		zr, err := zip.OpenReader(jar)
		if err != nil {
			return "", nil, err
		}
		for _, f := range zr.File {
			if f.Name != entry {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				zr.Close()
				return "", nil, err
			}
			var buf bytes.Buffer
			if _, err := buf.ReadFrom(rc); err != nil {
				rc.Close()
				zr.Close()
				return "", nil, err
			}
			rc.Close()
			ver := ""
			if m := versionRe.FindStringSubmatch(jar); m != nil {
				ver = m[1]
			}
			switch {
			case bestJar == "" || ver > bestVer:
				bestJar, bestData, bestVer = jar, buf.Bytes(), ver
			case ver == bestVer && !bytes.Equal(buf.Bytes(), bestData):
				zr.Close()
				return "", nil, fmt.Errorf("%s found with differing bytes in %s and %s", entry, bestJar, jar)
			}
		}
		zr.Close()
	}
	if bestJar == "" {
		return "", nil, fmt.Errorf("class %s not found in any jar", entry)
	}
	return bestJar, bestData, nil
}

// --- JVM class-file parsing ---

type cpEntry struct {
	tag byte
	utf string
	i   int32
	a   int // first index operand
	b   int // second index operand
}

type field struct {
	access   uint16
	name     string
	desc     string
	constVal *int32 // ConstantValue attribute, if an int constant
}

type method struct {
	name string
	desc string
	code []byte // Code attribute bytecode, nil if abstract/native
}

type classFile struct {
	cp      []cpEntry
	fields  []field
	methods []method
}

type reader struct {
	data []byte
	pos  int
	err  error
}

func (r *reader) u1() int {
	if r.err != nil || r.pos+1 > len(r.data) {
		r.err = fmt.Errorf("unexpected end of class file at %d", r.pos)
		return 0
	}
	v := int(r.data[r.pos])
	r.pos++
	return v
}

func (r *reader) u2() int {
	if r.err != nil || r.pos+2 > len(r.data) {
		r.err = fmt.Errorf("unexpected end of class file at %d", r.pos)
		return 0
	}
	v := int(binary.BigEndian.Uint16(r.data[r.pos:]))
	r.pos += 2
	return v
}

func (r *reader) u4() uint32 {
	if r.err != nil || r.pos+4 > len(r.data) {
		r.err = fmt.Errorf("unexpected end of class file at %d", r.pos)
		return 0
	}
	v := binary.BigEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v
}

func (r *reader) bytes(n int) []byte {
	if r.err != nil || n < 0 || r.pos+n > len(r.data) {
		r.err = fmt.Errorf("unexpected end of class file at %d (want %d bytes)", r.pos, n)
		return nil
	}
	v := r.data[r.pos : r.pos+n]
	r.pos += n
	return v
}

func parseClass(data []byte) (*classFile, error) {
	r := &reader{data: data}
	if magic := r.u4(); magic != 0xCAFEBABE {
		return nil, fmt.Errorf("bad magic %#x", magic)
	}
	r.u2() // minor version
	r.u2() // major version
	cpCount := r.u2()
	cp := make([]cpEntry, cpCount)
	for i := 1; i < cpCount; i++ {
		tag := byte(r.u1())
		e := cpEntry{tag: tag}
		switch tag {
		case 1: // Utf8
			e.utf = string(r.bytes(r.u2()))
		case 3: // Integer
			e.i = int32(r.u4())
		case 4: // Float
			r.u4()
		case 5, 6: // Long, Double: two constant-pool slots
			r.u4()
			r.u4()
			cp[i] = e
			i++
			continue
		case 7, 8, 16, 19, 20: // Class, String, MethodType, Module, Package
			e.a = r.u2()
		case 9, 10, 11, 12, 17, 18: // refs, NameAndType, Dynamic, InvokeDynamic
			e.a = r.u2()
			e.b = r.u2()
		case 15: // MethodHandle
			e.a = r.u1()
			e.b = r.u2()
		default:
			return nil, fmt.Errorf("unknown constant pool tag %d at index %d", tag, i)
		}
		cp[i] = e
	}
	if r.err != nil {
		return nil, r.err
	}
	cf := &classFile{cp: cp}
	utf := func(idx int) string {
		if idx <= 0 || idx >= len(cp) {
			return ""
		}
		return cp[idx].utf
	}

	r.u2() // access flags
	r.u2() // this class
	r.u2() // super class
	ifaces := r.u2()
	for i := 0; i < ifaces; i++ {
		r.u2()
	}

	readAttrs := func() map[string][]byte {
		attrs := map[string][]byte{}
		n := r.u2()
		for i := 0; i < n; i++ {
			name := utf(r.u2())
			attrs[name] = r.bytes(int(r.u4()))
		}
		return attrs
	}

	nFields := r.u2()
	for i := 0; i < nFields; i++ {
		f := field{access: uint16(r.u2())}
		f.name = utf(r.u2())
		f.desc = utf(r.u2())
		attrs := readAttrs()
		if cv, ok := attrs["ConstantValue"]; ok && len(cv) == 2 {
			idx := int(binary.BigEndian.Uint16(cv))
			if idx > 0 && idx < len(cp) && cp[idx].tag == 3 {
				v := cp[idx].i
				f.constVal = &v
			}
		}
		cf.fields = append(cf.fields, f)
	}

	nMethods := r.u2()
	for i := 0; i < nMethods; i++ {
		r.u2() // access flags
		m := method{name: utf(r.u2()), desc: utf(r.u2())}
		attrs := readAttrs()
		if code, ok := attrs["Code"]; ok && len(code) >= 8 {
			codeLen := int(binary.BigEndian.Uint32(code[4:]))
			if 8+codeLen <= len(code) {
				m.code = code[8 : 8+codeLen]
			}
		}
		cf.methods = append(cf.methods, m)
	}
	if r.err != nil {
		return nil, r.err
	}
	return cf, nil
}

func (cf *classFile) utf(idx int) string {
	if idx <= 0 || idx >= len(cf.cp) {
		return ""
	}
	return cf.cp[idx].utf
}

// refName resolves a field/method reference constant to (class, name, desc).
func (cf *classFile) refName(idx int) (string, string, string, error) {
	if idx <= 0 || idx >= len(cf.cp) {
		return "", "", "", fmt.Errorf("constant pool index %d out of range", idx)
	}
	e := cf.cp[idx]
	if e.a <= 0 || e.a >= len(cf.cp) || e.b <= 0 || e.b >= len(cf.cp) {
		return "", "", "", fmt.Errorf("bad reference at constant pool index %d", idx)
	}
	nt := cf.cp[e.b]
	return cf.utf(cf.cp[e.a].a), cf.utf(nt.a), cf.utf(nt.b), nil
}

// constRows extracts a ProtId table: every int field with a ConstantValue,
// in field declaration order. (The Kotlin object's INSTANCE field is not
// an int and is skipped.)
func constRows(cf *classFile) ([]row, error) {
	var rows []row
	for _, f := range cf.fields {
		if f.desc != "I" {
			continue
		}
		if f.constVal == nil {
			return nil, fmt.Errorf("int field %s has no ConstantValue", f.name)
		}
		rows = append(rows, row{name: f.name, opcode: int(*f.constVal), size: -3})
	}
	return rows, nil
}

// enumRows extracts a Prot enum table by simulating the operand stack of
// <clinit>. Kotlin enum construction is a repeated pattern:
//
//	new Enum; dup; ldc "NAME"; <ordinal>; <opcode>; <size>;
//	invokespecial Enum.<init>(String,int,int,int); putstatic Enum.NAME
//
// followed by the $values array construction, where simulation stops.
// Any other bytecode is an error: silently misreading a table is worse
// than failing loudly if a future rsprot build changes shape.
func enumRows(cf *classFile) ([]row, error) {
	var code []byte
	for _, m := range cf.methods {
		if m.name == "<clinit>" {
			code = m.code
		}
	}
	if code == nil {
		return nil, fmt.Errorf("no <clinit> code")
	}

	type value struct {
		kind string // "new", "string", "int", "enum"
		s    string
		i    int
		r    row
	}
	var stack []value
	var rows []row
	push := func(v value) { stack = append(stack, v) }
	pop := func() (value, error) {
		if len(stack) == 0 {
			return value{}, fmt.Errorf("operand stack underflow")
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v, nil
	}

	for pc := 0; pc < len(code); {
		op := code[pc]
		pc++
		need := func(n int) error {
			if pc+n > len(code) {
				return fmt.Errorf("truncated instruction at %d", pc-1)
			}
			return nil
		}
		switch {
		case op == 0xBB: // new
			if err := need(2); err != nil {
				return nil, err
			}
			pc += 2
			push(value{kind: "new"})
		case op == 0x59: // dup
			if len(stack) == 0 {
				return nil, fmt.Errorf("dup on empty stack at %d", pc-1)
			}
			push(stack[len(stack)-1])
		case op == 0x12 || op == 0x13: // ldc, ldc_w
			var idx int
			if op == 0x12 {
				if err := need(1); err != nil {
					return nil, err
				}
				idx = int(code[pc])
				pc++
			} else {
				if err := need(2); err != nil {
					return nil, err
				}
				idx = int(binary.BigEndian.Uint16(code[pc:]))
				pc += 2
			}
			if idx <= 0 || idx >= len(cf.cp) {
				return nil, fmt.Errorf("ldc index %d out of range at %d", idx, pc)
			}
			e := cf.cp[idx]
			switch e.tag {
			case 8: // String
				push(value{kind: "string", s: cf.utf(e.a)})
			case 3: // Integer
				push(value{kind: "int", i: int(e.i)})
			default:
				return nil, fmt.Errorf("ldc of unsupported constant tag %d at %d", e.tag, pc)
			}
		case op >= 0x02 && op <= 0x08: // iconst_m1 .. iconst_5
			push(value{kind: "int", i: int(op) - 0x03})
		case op == 0x10: // bipush
			if err := need(1); err != nil {
				return nil, err
			}
			push(value{kind: "int", i: int(int8(code[pc]))})
			pc++
		case op == 0x11: // sipush
			if err := need(2); err != nil {
				return nil, err
			}
			push(value{kind: "int", i: int(int16(binary.BigEndian.Uint16(code[pc:])))})
			pc += 2
		case op == 0xB7: // invokespecial: the enum constructor
			if err := need(2); err != nil {
				return nil, err
			}
			idx := int(binary.BigEndian.Uint16(code[pc:]))
			pc += 2
			_, name, desc, err := cf.refName(idx)
			if err != nil {
				return nil, err
			}
			if name != "<init>" || desc != "(Ljava/lang/String;III)V" {
				return nil, fmt.Errorf("unexpected invokespecial %s%s at %d", name, desc, pc-3)
			}
			size, err := pop()
			if err != nil {
				return nil, err
			}
			opcode, err := pop()
			if err != nil {
				return nil, err
			}
			ordinal, err := pop()
			if err != nil {
				return nil, err
			}
			nameVal, err := pop()
			if err != nil {
				return nil, err
			}
			if _, err := pop(); err != nil { // the dup'd new reference
				return nil, err
			}
			if nameVal.kind != "string" || ordinal.kind != "int" || opcode.kind != "int" || size.kind != "int" {
				return nil, fmt.Errorf("enum constructor args have unexpected kinds at %d", pc-3)
			}
			if ordinal.i != len(rows) {
				return nil, fmt.Errorf("enum %s ordinal %d, want %d", nameVal.s, ordinal.i, len(rows))
			}
			if len(stack) == 0 || stack[len(stack)-1].kind != "new" {
				return nil, fmt.Errorf("enum constructor without new at %d", pc-3)
			}
			stack[len(stack)-1] = value{kind: "enum", r: row{name: nameVal.s, opcode: opcode.i, size: size.i}}
		case op == 0xB3: // putstatic: store the constructed enum entry
			if err := need(2); err != nil {
				return nil, err
			}
			idx := int(binary.BigEndian.Uint16(code[pc:]))
			pc += 2
			_, fieldName, _, err := cf.refName(idx)
			if err != nil {
				return nil, err
			}
			v, err := pop()
			if err != nil {
				return nil, err
			}
			if v.kind != "enum" {
				return nil, fmt.Errorf("putstatic %s of non-enum value at %d", fieldName, pc-3)
			}
			if v.r.name != fieldName {
				return nil, fmt.Errorf("enum name %s stored into field %s", v.r.name, fieldName)
			}
			rows = append(rows, v.r)
		case op == 0xB8: // invokestatic: $values() array construction begins
			return rows, nil
		default:
			return nil, fmt.Errorf("unsupported opcode %#x at %d in <clinit>", op, pc-1)
		}
	}
	return nil, fmt.Errorf("<clinit> ended before $values construction")
}
