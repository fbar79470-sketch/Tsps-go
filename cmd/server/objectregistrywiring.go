package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// Object-registry seam wiring: installs the definition-backed
// seams on the world's object registry at boot (see
// internal/game/objects.go). The registry resolves loc variants
// through ObjectDefinition.forPlayer and gates its developer
// notice on the carried-save rights id; both seams are pure
// lookups that run under the registry mutex, so they must never
// call back into the registry.
//
// The vars seam (SetVarsSource) is installed in phase 56: the
// H.A.M. trapdoor (5492) is a varbit-235 multiloc whose default
// (last) transform is -1, so with the old nil reader the registry
// resolved it to nothing and Find dropped every click on it —
// the trapdoor was unclickable for every client, and so is any
// other multiloc whose last transform is -1. The reader is the
// player's attached session when it implements
// game.ObjectVarReader (the real *session.Session does, via its
// mutex-guarded varp store); a player with no session, or a test
// fake that only implements SessionPort, reads nil and keeps the
// documented nil-reader degradation. The reader never calls back
// into the registry (it only reads the varp store), and the lock
// order is registry.mu -> varpStore.mu — no path takes them in
// the reverse order (SendVarp takes only varpStore.mu).

// storeVariantSource implements game.ObjectVariantSource over a
// *definition.Store: ObjectDefinition.forPlayer reduced to ids
// (ObjectDefinition.ts:81-93, via Store.ObjectForPlayer).
type storeVariantSource struct {
	store *definition.Store
}

var _ game.ObjectVariantSource = storeVariantSource{}

// objectVarReader adapts a game.ObjectVarReader to
// cache.VarReader (identical method sets, separate packages to
// keep internal/game cache-free).
type objectVarReader struct {
	vars game.ObjectVarReader
}

var _ cache.VarReader = objectVarReader{}

func (r objectVarReader) GetVarp(id int) int   { return r.vars.GetVarp(id) }
func (r objectVarReader) GetVarbit(id int) int { return r.vars.GetVarbit(id) }

// ObjectVariantForPlayer resolves the variant id the player
// sees, or false when forPlayer returns null (resolved
// transform -1, or no definition). A nil vars reader means
// "no vars set" and resolves to the default transform.
func (s storeVariantSource) ObjectVariantForPlayer(id int, vars game.ObjectVarReader) (int, bool) {
	var reader cache.VarReader
	if vars != nil {
		reader = objectVarReader{vars: vars}
	}
	def, ok := s.store.ObjectForPlayer(id, reader)
	if !ok {
		return 0, false
	}
	return def.ID(), true
}

// sessionVarsReader is the registry's per-player var reader:
// the player's attached session when it implements
// game.ObjectVarReader, else nil (no vars set — the documented
// nil-reader degradation). The real session satisfies the
// interface through its varp store (internal/session); test
// fakes that only implement SessionPort do not, so they keep
// the old behavior. It never touches the registry.
func sessionVarsReader(p *game.Player) game.ObjectVarReader {
	if p == nil || p.Session == nil {
		return nil
	}
	if reader, ok := p.Session.(game.ObjectVarReader); ok {
		return reader
	}
	return nil
}

// installObjectRegistrySources installs the variant and rights
// seams on world's registry. A nil world or registry installs
// nothing; a nil store leaves identity variant resolution; a
// nil rights source leaves every player reading as RightsNone.
// Call only before the engine starts (single-threaded setup).
func installObjectRegistrySources(world *game.World, store *definition.Store, rights func(*game.Player) int) {
	if world == nil {
		return
	}
	reg := world.GameObjects()
	if reg == nil {
		return
	}
	if store != nil {
		reg.SetVariantSource(storeVariantSource{store: store})
	}
	reg.SetVarsSource(sessionVarsReader)
	if rights != nil {
		reg.SetRightsSource(rights)
	}
}
