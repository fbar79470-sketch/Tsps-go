// Package sailing is the Go port of the Sailing skill plugin
// (server/plugins/skills/sailing/), on top of the phase-21
// engine (internal/game sailing.go, boat_manager.go and
// friends). This file is SailingContent.Sailing.js's shared
// content(): the boats.json, sailing-ports.json,
// sailing-docks.json and sailing-boat-names.json data, loaded
// once, with the boat types and docks registered into the
// Sailing runtime, and the small lookups the sub-units share
// (boatType, dockAtGangplank, dockAtBuoy, boatName,
// randomBoatName).
//
// The data files were imported from upstream
// (server/plugins/skills/sailing/data/) into
// data/definitions/ in the phase-21 layout: the loader reads
// them from the definitions dir like the rest of the imported
// data. The TS loader merges sailing-ports.json (every port
// and mooring point from the cache) with sailing-docks.json
// (what only some have: a shipwright, the shipyard) by id;
// Go merges the same way at load time.
package sailing

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"

	"tsps-go/internal/game"
)

// Tile is a JSON tile {x, y, z} (the TS Location literals in
// the data files).
type Tile struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

// Placement is a JSON boat placement (fine units and an angle).
type Placement struct {
	FineX int `json:"fineX"`
	FineY int `json:"fineY"`
	Level int `json:"level"`
	Angle int `json:"angle"`
}

// Port is one sailing-ports.json entry: a port or mooring
// point, with its gangplank, landing and mooring positions.
// Level is the port's Sailing level (table 194): docking and
// disembarking here needs it (mooring points read the max
// level, ports the current one, which boosts can raise).
type Port struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	TheName      string    `json:"theName"`
	PortID       int       `json:"portId"`
	SelectionRow int       `json:"selectionDbrow"`
	Level        int       `json:"level"`
	MooringPoint bool      `json:"mooringPoint"`
	Buoy         *Tile     `json:"buoy"`
	Gangplank    *Tile     `json:"gangplank"`
	Landing      *Tile     `json:"landing"`
	Mooring      Placement `json:"mooring"`
	// Moorings is where a boat of a given type sits instead,
	// when it differs (bigger hulls).
	Moorings map[string]Placement `json:"moorings"`

	// Extras merged in from sailing-docks.json.
	Shipwright     string `json:"shipwright"`
	ShipyardReturn *Tile  `json:"shipyardReturn"`
}

// dockExtra is one sailing-docks.json entry, merged into the
// port with the same id.
type dockExtra struct {
	ID             string `json:"id"`
	Shipwright     string `json:"shipwright"`
	ShipyardReturn *Tile  `json:"shipyardReturn"`
}

// DeckLoc is one boats.json loc entry: a loc on the boat
// template deck. The part fields (helm, sail, sailCloth,
// part) drive the part-resolver and deck animations, which
// are not ported yet; the loader keeps them on the def so a
// later phase reads them without a data change.
type DeckLoc struct {
	ID       int  `json:"id"`
	X        int  `json:"x"`
	Y        int  `json:"y"`
	Level    int  `json:"level"`
	Shape    int  `json:"shape"`
	Rotation int  `json:"rotation"`
	OpFlags  *int `json:"opFlags"`

	Helm      bool   `json:"helm"`
	Sail      bool   `json:"sail"`
	SailCloth bool   `json:"sailCloth"`
	Part      string `json:"part"`
}

// DeckTile is one walkable deck tile or the boarding tile.
type DeckTile struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// BoatDef is one boats.json entry: a boat type. Only what the
// base spec needs is mapped into game.BoatSpec (see Spec);
// the sidepanel/hotspot/anims blocks stay on the def for the
// sub-units that come later (the sidepanel, the shipyard,
// boat parts and facilities).
type BoatDef struct {
	Type           string `json:"type"`
	Name           string `json:"name"`
	ConfigID       int    `json:"configId"`
	TypeID         int    `json:"typeId"`
	TemplateChunkX int    `json:"templateChunkX"`
	TemplateChunkY int    `json:"templateChunkY"`
	SizeX          int    `json:"sizeX"`
	SizeZ          int    `json:"sizeZ"`
	Hull           struct {
		OffsetX int `json:"offsetX"`
		OffsetY int `json:"offsetY"`
		Width   int `json:"width"`
		Length  int `json:"length"`
	} `json:"hull"`
	DeckCentreX  int        `json:"deckCentreX"`
	DeckCentreY  int        `json:"deckCentreY"`
	DeckLevel    int        `json:"deckLevel"`
	WalkableDeck []DeckTile `json:"walkableDeck"`
	BoardingTile DeckTile   `json:"boardingTile"`
	HelmStand    DeckTile   `json:"helmStand"`
	Locs         []DeckLoc  `json:"locs"`
	// SidepanelBoatType is the dbrow the sidepanel and the
	// guest capacity read (table 166 player_capacity).
	SidepanelBoatType      int            `json:"sidepanelBoatType"`
	SidepanelFacilitySlots int            `json:"sidepanelFacilitySlots"`
	Hotspots               map[string]int `json:"hotspots"`
	Placeholders           []int          `json:"placeholders"`
}

// BoatNames is sailing-boat-names.json: three word lists
// (the name words, by list) and the unnamed fallback.
type BoatNames struct {
	Words   [][]string `json:"words"`
	Unnamed string     `json:"unnamed"`
}

// Content is the loaded sailing data.
type Content struct {
	Boats []BoatDef
	Ports []Port
	Names BoatNames
}

// boatSpec maps a boat def onto the engine's base spec: what
// Boat building reads (BoatSpec.ts). The JSON locs map flat;
// none of them blocks (blocks only arrives with built
// facilities), and a present opFlags keeps the 9-byte form.
func boatSpec(def BoatDef) game.BoatSpec {
	spec := game.BoatSpec{
		Type:           def.Type,
		ConfigID:       def.ConfigID,
		TemplateChunkX: def.TemplateChunkX,
		TemplateChunkY: def.TemplateChunkY,
		SizeX:          def.SizeX,
		SizeZ:          def.SizeZ,
		Hull: game.BoatHull{
			OffsetX: def.Hull.OffsetX,
			OffsetY: def.Hull.OffsetY,
			Width:   def.Hull.Width,
			Length:  def.Hull.Length,
		},
		DeckCentreX:  def.DeckCentreX,
		DeckCentreY:  def.DeckCentreY,
		DeckLevel:    def.DeckLevel,
		BoardingTile: game.DeckTile{X: def.BoardingTile.X, Y: def.BoardingTile.Y},
	}
	for _, tile := range def.WalkableDeck {
		spec.WalkableDeck = append(spec.WalkableDeck, game.DeckTile{X: tile.X, Y: tile.Y})
	}
	for _, loc := range def.Locs {
		spec.Locs = append(spec.Locs, game.BoatDeckLoc{
			ID: loc.ID, X: loc.X, Y: loc.Y, Level: loc.Level,
			Shape: loc.Shape, Rotation: loc.Rotation, OpFlags: loc.OpFlags,
		})
	}
	return spec
}

// sailingDock maps a merged port onto the engine's dock.
func sailingDock(port Port) game.SailingDock {
	dock := game.SailingDock{
		ID:           port.ID,
		MooringPoint: port.MooringPoint,
		Mooring: game.BoatPlacement{
			FineX: port.Mooring.FineX, FineY: port.Mooring.FineY,
			Level: port.Mooring.Level, Angle: port.Mooring.Angle,
		},
		TheName: port.TheName,
	}
	if port.Landing != nil {
		dock.Landing = game.Location{X: port.Landing.X, Y: port.Landing.Y, Z: port.Landing.Z}
	}
	if port.Gangplank != nil {
		dock.Gangplank = &game.Location{X: port.Gangplank.X, Y: port.Gangplank.Y, Z: port.Gangplank.Z}
	}
	if len(port.Moorings) > 0 {
		dock.Moorings = make(map[string]game.BoatPlacement, len(port.Moorings))
		for boatType, at := range port.Moorings {
			dock.Moorings[boatType] = game.BoatPlacement{
				FineX: at.FineX, FineY: at.FineY, Level: at.Level, Angle: at.Angle,
			}
		}
	}
	return dock
}

// Load reads the four data files from dir (the definitions
// dir, e.g. data/definitions) and merges the dock extras into
// the ports by id, as SailingContent.content() does. Unknown
// boat types in a moorings table are kept: the engine ignores
// them when the boat type is not registered.
func Load(dir string) (*Content, error) {
	var boats []BoatDef
	var ports []Port
	var extras []dockExtra
	var names BoatNames
	if err := readJSON(filepath.Join(dir, "boats.json"), &boats); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "sailing-ports.json"), &ports); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "sailing-docks.json"), &extras); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "sailing-boat-names.json"), &names); err != nil {
		return nil, err
	}
	byID := make(map[string]dockExtra, len(extras))
	for _, extra := range extras {
		byID[extra.ID] = extra
	}
	merged := make([]Port, 0, len(ports))
	for _, port := range ports {
		if extra, ok := byID[port.ID]; ok {
			port.Shipwright = extra.Shipwright
			port.ShipyardReturn = extra.ShipyardReturn
		}
		merged = append(merged, port)
	}
	return &Content{Boats: boats, Ports: merged, Names: names}, nil
}

func readJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("sailing: reading %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("sailing: parsing %s: %w", filepath.Base(path), err)
	}
	return nil
}

// Install registers every boat type and dock onto the Sailing
// runtime, in SailingContent.content() order (boats, then
// docks). It is safe to call again with reloaded data: the
// registrations overwrite by key, as TS's set() does.
func (c *Content) Install(sailing *game.Sailing) {
	for _, def := range c.Boats {
		sailing.RegisterBoatType(boatSpec(def))
	}
	for _, port := range c.Ports {
		sailing.RegisterDock(sailingDock(port))
	}
}

// current is the loaded content, installed by the coordinator
// before ticking starts (the SetSailing precedent). Nil until
// then; the handlers nil-check it.
var current *Content

// SetContent installs the loaded content for the handlers.
func SetContent(c *Content) { current = c }

// Loaded returns the installed content, or nil.
func Loaded() *Content { return current }

// BoatType returns a boat def by type ("raft", "skiff",
// "sloop"), or nil (SailingContent boatType).
func (c *Content) BoatType(boatType string) *BoatDef {
	for i := range c.Boats {
		if c.Boats[i].Type == boatType {
			return &c.Boats[i]
		}
	}
	return nil
}

// Dock returns a merged port by id, or nil.
func (c *Content) Dock(id string) *Port {
	for i := range c.Ports {
		if c.Ports[i].ID == id {
			return &c.Ports[i]
		}
	}
	return nil
}

// dockAtGangplank returns the dock whose gangplank is at (or
// right by) the clicked tile (SailingContent
// dockAtGangplank): within 1 tile on either axis.
func (c *Content) dockAtGangplank(at game.Location) *Port {
	for i := range c.Ports {
		gp := c.Ports[i].Gangplank
		if gp == nil {
			continue
		}
		if max(abs(gp.X-at.X), abs(gp.Y-at.Y)) <= 1 {
			return &c.Ports[i]
		}
	}
	return nil
}

// dockAtBuoy returns the dock whose docking buoy is at the
// tile (SailingContent dockAtBuoy).
func (c *Content) dockAtBuoy(at game.Location) *Port {
	for i := range c.Ports {
		buoy := c.Ports[i].Buoy
		if buoy == nil {
			continue
		}
		if buoy.X == at.X && buoy.Y == at.Y {
			return &c.Ports[i]
		}
	}
	return nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// BoatName renders a boat's name word slots (SailingContent
// boatName): each slot indexes its list (1-based; 0 empty);
// an all-empty name is the unnamed fallback.
func (c *Content) BoatName(name game.BoatName) string {
	parts := make([]string, 0, len(name))
	for list, word := range name {
		if word <= 0 || list >= len(c.Names.Words) {
			continue
		}
		words := c.Names.Words[list]
		if word > len(words) {
			continue
		}
		parts = append(parts, words[word-1])
	}
	if len(parts) == 0 {
		return c.Names.Unnamed
	}
	out := parts[0]
	for _, part := range parts[1:] {
		out += " " + part
	}
	return out
}

// RandomBoatName picks a word from each list that has any
// (SailingContent randomBoatName), 0 for empty lists.
func (c *Content) RandomBoatName() game.BoatName {
	var name game.BoatName
	for list, words := range c.Names.Words {
		if list >= len(name) {
			break
		}
		if len(words) == 0 {
			continue
		}
		name[list] = 1 + rand.Intn(len(words))
	}
	return name
}
