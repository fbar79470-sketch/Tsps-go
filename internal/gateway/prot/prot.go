package prot

// Size markers used in Prot.Size. A non-negative Size is a fixed payload
// length in bytes, excluding the opcode byte.
const (
	// VarByte means the payload length is carried in a one-byte length
	// prefix after the opcode.
	VarByte = -1
	// VarShort means the payload length is carried in a two-byte length
	// prefix after the opcode.
	VarShort = -2
	// SizeUnknown marks rows from the ProtId tables, whose source classes
	// carry opcodes but no sizes. It never appears in the enum tables.
	SizeUnknown = -3
)

// NoOpcode is the Opcode of GameServerProt entries that are zone
// sub-packets with no top-level opcode (see the package documentation).
// Their sub-opcode is in ZoneProtID.
const NoOpcode = -1

// Prot is one row of a protocol table: a packet name, its wire opcode,
// and its payload size (see the size markers above).
type Prot struct {
	Name   string
	Opcode int
	Size   int
}

// Table is one protocol table, in source order: enum ordinal order for
// the Prot tables, field declaration order for the ProtId tables.
type Table []Prot

// ByName returns the row with the given packet name, if present.
func (t Table) ByName(name string) (Prot, bool) {
	for _, p := range t {
		if p.Name == name {
			return p, true
		}
	}
	return Prot{}, false
}

// ByOpcode returns the row with the given wire opcode, if present.
// Negative opcodes are not wire opcodes (see NoOpcode) and never match;
// use AllByOpcode to find the zone sub-packet rows.
func (t Table) ByOpcode(opcode int) (Prot, bool) {
	if opcode < 0 {
		return Prot{}, false
	}
	for _, p := range t {
		if p.Opcode == opcode {
			return p, true
		}
	}
	return Prot{}, false
}

// AllByOpcode returns every row with the given opcode, including
// NoOpcode rows. It returns nil when nothing matches.
func (t Table) AllByOpcode(opcode int) []Prot {
	var out []Prot
	for _, p := range t {
		if p.Opcode == opcode {
			out = append(out, p)
		}
	}
	return out
}
