// Package multiworld implements Phase 175 multiworld support:
// a worlds.json registry describing every world, the binary
// worldlist / jav_config bodies for N worlds, a heartbeat registry
// in a shared directory (population + online), and cross-process
// account leases so one account cannot be online on two worlds
// sharing saves.
//
// Routing note: the OSRS worldlist format carries no port and the
// GAMELOGIN block carries no world id, so a RuneLite client routes
// by the world host it picked (host:43594 gateway). Worlds on one
// host need distinct IPs/hostnames, or a per-world gateway port in
// the client config. The browser client uses GamePort from
// /api/worlds.
package multiworld

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// World is one entry in worlds.json.
type World struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Activity    string `json:"activity,omitempty"`
	Host        string `json:"host"`
	GamePort    int    `json:"gamePort"`
	GatewayPort int    `json:"gatewayPort,omitempty"`
	Members     bool   `json:"members,omitempty"`
	Flags       uint32 `json:"flags,omitempty"`
	Location    int    `json:"location,omitempty"`
}

// Config is the worlds.json file shape.
type Config struct {
	Worlds []World `json:"worlds"`
}

var bareHost = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// Load reads and validates a worlds.json file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("multiworld: reading %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("multiworld: parsing %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("multiworld: %s: %w", path, err)
	}
	return &cfg, nil
}

// Validate checks ids/hosts/ports and fills defaults
// (activity=name or "tsps", gatewayPort=43594).
func (c *Config) Validate() error {
	if len(c.Worlds) == 0 {
		return fmt.Errorf("no worlds defined")
	}
	seen := map[int]bool{}
	for i := range c.Worlds {
		w := &c.Worlds[i]
		if w.ID <= 0 || w.ID > 65535 {
			return fmt.Errorf("world %d: id must be 1-65535", w.ID)
		}
		if seen[w.ID] {
			return fmt.Errorf("duplicate world id %d", w.ID)
		}
		seen[w.ID] = true
		if !bareHost.MatchString(strings.TrimSpace(w.Host)) {
			return fmt.Errorf("world %d: host %q is not a bare host name or IP", w.ID, w.Host)
		}
		w.Host = strings.TrimSpace(w.Host)
		if w.GamePort <= 0 || w.GamePort > 65535 {
			return fmt.Errorf("world %d: gamePort must be 1-65535", w.ID)
		}
		if w.GatewayPort == 0 {
			w.GatewayPort = 43594
		}
		if w.GatewayPort < 0 || w.GatewayPort > 65535 {
			return fmt.Errorf("world %d: gatewayPort must be 1-65535", w.ID)
		}
		if w.Activity == "" {
			w.Activity = w.Name
		}
		if w.Activity == "" {
			w.Activity = "tsps"
		}
		if w.Name == "" {
			w.Name = w.Activity
		}
		if w.Location < 0 || w.Location > 255 {
			return fmt.Errorf("world %d: location must be 0-255", w.ID)
		}
	}
	sort.Slice(c.Worlds, func(i, j int) bool { return c.Worlds[i].ID < c.Worlds[j].ID })
	return nil
}

// Find returns the world with id.
func (c *Config) Find(id int) (World, bool) {
	for _, w := range c.Worlds {
		if w.ID == id {
			return w, true
		}
	}
	return World{}, false
}

// WorldListBinary encodes the OSRS worldlist for all worlds.
// populations maps world id -> player count (missing = 0).
func (c *Config) WorldListBinary(populations map[int]int) []byte {
	var body []byte
	var two [2]byte
	var four [4]byte
	binary.BigEndian.PutUint16(two[:], uint16(len(c.Worlds)))
	body = append(body, two[:]...)
	for _, w := range c.Worlds {
		flags := w.Flags
		if w.Members {
			flags |= 0x1
		}
		binary.BigEndian.PutUint16(two[:], uint16(w.ID))
		body = append(body, two[:]...)
		binary.BigEndian.PutUint32(four[:], flags)
		body = append(body, four[:]...)
		body = append(body, w.Host...)
		body = append(body, 0)
		body = append(body, w.Activity...)
		body = append(body, 0)
		body = append(body, byte(w.Location))
		pop := populations[w.ID]
		if pop < 0 {
			pop = 0
		}
		if pop > 65535 {
			pop = 65535
		}
		binary.BigEndian.PutUint16(two[:], uint16(pop))
		body = append(body, two[:]...)
	}
	out := make([]byte, 0, 4+len(body))
	binary.BigEndian.PutUint32(four[:], uint32(len(body)))
	out = append(out, four[:]...)
	return append(out, body...)
}

// JavConfig renders jav_config for self, with the worldlist URL
// pointing at loginHost:loginPort (the login server, or self when
// loginHost is empty). Mirrors session.GatewayTarget.JavConfig
// keys, with param=12 naming self.
func JavConfig(self World, revision int, loginHost string, loginPort int) string {
	if loginHost == "" {
		loginHost = self.Host
	}
	if loginPort == 0 {
		loginPort = self.GamePort
	}
	worldList := fmt.Sprintf("http://%s:%d/gateway/worldlist.ws", loginHost, loginPort)
	return strings.Join([]string{
		"title=tsps",
		fmt.Sprintf("codebase=http://%s/", loginHost),
		"cachedir=tsps",
		"storebase=0",
		"initial_jar=gamepack.jar",
		"initial_class=client.class",
		"viewerversion=124",
		"win_sub_version=1",
		"mac_sub_version=2",
		"other_sub_version=2",
		"window_preferredwidth=800",
		"window_preferredheight=600",
		"advert_height=96",
		"applet_minwidth=765",
		"applet_minheight=503",
		"applet_maxwidth=5760",
		"applet_maxheight=2160",
		"param=2=",
		"param=3=true",
		"param=4=1",
		"param=5=1",
		"param=7=0",
		"param=8=true",
		"param=9=",
		"param=10=5",
		"param=11=",
		fmt.Sprintf("param=12=%d", self.ID),
		"param=13=.runescape.com",
		"param=14=0",
		"param=15=0",
		"param=16=false",
		fmt.Sprintf("param=17=%s", worldList),
		"param=18=",
		"param=19=",
		"param=20=",
		"param=21=0",
		"param=22=",
		fmt.Sprintf("param=25=%d", revision),
		"param=28=",
		"param=29=1",
		"",
	}, "\n")
}

// Status is one world's live status from the heartbeat registry.
type Status struct {
	World     World `json:"world"`
	Online    bool  `json:"online"`
	Players   int   `json:"players"`
	UpdatedAt int64 `json:"updatedAt,omitempty"` // unix ms
}

// HeartbeatTTL is how old a heartbeat may be before the world
// counts as offline.
const HeartbeatTTL = 30 * time.Second

type heartbeat struct {
	ID        int   `json:"id"`
	Players   int   `json:"players"`
	UpdatedAt int64 `json:"updatedAt"`
}

func heartbeatPath(dir string, id int) string {
	return filepath.Join(dir, "worlds", fmt.Sprintf("world-%d.json", id))
}

// WriteHeartbeat records this world's population in the shared dir.
func WriteHeartbeat(dir string, id, players int, now time.Time) error {
	path := heartbeatPath(dir, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(heartbeat{ID: id, Players: players, UpdatedAt: now.UnixMilli()})
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HeartbeatRecord is one world's population report, from the
// shared-dir registry or the central save service (Phase 179).
type HeartbeatRecord struct {
	ID        int
	Players   int
	UpdatedAt int64 // unix ms
}

// Statuses reads heartbeats for every configured world. A missing
// or stale heartbeat means offline with 0 players. dir may be ""
// (no registry: every world offline/unknown population 0).
func (c *Config) Statuses(dir string, now time.Time) []Status {
	var records []HeartbeatRecord
	if dir != "" {
		for _, w := range c.Worlds {
			if data, err := os.ReadFile(heartbeatPath(dir, w.ID)); err == nil {
				var hb heartbeat
				if json.Unmarshal(data, &hb) == nil {
					records = append(records, HeartbeatRecord{
						ID: w.ID, Players: hb.Players, UpdatedAt: hb.UpdatedAt,
					})
				}
			}
		}
	}
	return c.StatusesWith(records, now)
}

// StatusesWith builds statuses from heartbeat records (the save
// service path). A missing or stale record means offline.
func (c *Config) StatusesWith(records []HeartbeatRecord, now time.Time) []Status {
	byID := map[int]HeartbeatRecord{}
	for _, rec := range records {
		byID[rec.ID] = rec
	}
	out := make([]Status, 0, len(c.Worlds))
	for _, w := range c.Worlds {
		st := Status{World: w}
		if rec, ok := byID[w.ID]; ok {
			st.UpdatedAt = rec.UpdatedAt
			if now.UnixMilli()-rec.UpdatedAt <= HeartbeatTTL.Milliseconds() {
				st.Online = true
				st.Players = rec.Players
			}
		}
		out = append(out, st)
	}
	return out
}

// Populations extracts id->players from statuses.
func Populations(statuses []Status) map[int]int {
	out := map[int]int{}
	for _, st := range statuses {
		out[st.World.ID] = st.Players
	}
	return out
}

// WorldsJSON renders /api/worlds.
func (c *Config) WorldsJSON(dir string, now time.Time) []byte {
	return c.WorldsJSONWith(c.Statuses(dir, now))
}

// WorldsJSONWith renders /api/worlds from built statuses.
func (c *Config) WorldsJSONWith(statuses []Status) []byte {
	data, _ := json.Marshal(map[string]any{"worlds": statuses})
	return data
}
