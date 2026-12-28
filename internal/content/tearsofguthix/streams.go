package tearsofguthix

import "osrs-go-server/internal/game"

// The weeping walls' tear streams: 9 walls, 3 blue and 3
// green streams always flowing. Each stream stays 16 ticks,
// then moves to a wall that had none; the six move one after
// another in an order fixed for the world. A stream never
// lands back on the wall it left.

type colour string

const (
	blue  colour = "blue"
	green colour = "green"
	none  colour = "none"
)

const streamTicks = 16

// shortcut: the Wiki gives the 16-tick stay and the order,
// not the gap between moves; six moves are spread evenly over
// the 16 ticks until a capture says otherwise (upstream).
var moveOffsets = [6]int{0, 3, 5, 8, 11, 13}

// Stream decoration ids by wall side and colour (cache).
var decorations = map[string]map[colour]int{
	"right": {blue: 6661, green: 6662, none: 6663},
	"left":  {blue: 6665, green: 6666, none: 6667},
}

type wall struct {
	x, y  int
	face  int
	side  string
	start colour
}

// walls are the weeping walls as the cache map has them, with
// the colour each starts with.
var walls = [9]wall{
	{x: 3257, y: 9520, face: 3, side: "left", start: blue},
	{x: 3258, y: 9520, face: 3, side: "right", start: blue},
	{x: 3259, y: 9520, face: 3, side: "left", start: blue},
	{x: 3261, y: 9518, face: 0, side: "right", start: none},
	{x: 3261, y: 9517, face: 0, side: "left", start: none},
	{x: 3261, y: 9516, face: 0, side: "right", start: none},
	{x: 3257, y: 9514, face: 1, side: "right", start: green},
	{x: 3258, y: 9514, face: 1, side: "left", start: green},
	{x: 3259, y: 9514, face: 1, side: "right", start: green},
}

const wallPlane = 2

// wallDecorationType is LocModelType.WALL_DECORATION_INSIDE.
const wallDecorationType = 4

type stream struct {
	wall   int
	offset int
}

// streams is one world's tear streams. onChange redraws a
// wall; random is the world's float source outside tests.
type streams struct {
	colours  [9]colour
	streams  [6]stream
	tick     int
	random   func() float64
	onChange func(index int, c colour)
}

func newStreams(random func() float64, onChange func(index int, c colour)) *streams {
	s := &streams{random: random, onChange: onChange}
	var flowing []stream
	for i, w := range walls {
		s.colours[i] = w.start
		if w.start != none {
			flowing = append(flowing, stream{wall: i})
		}
	}
	// The world's sequence: which stream moves first, second,
	// ... (GGGBBB, BGBGBG ...).
	for i := len(flowing) - 1; i > 0; i-- {
		j := int(random() * float64(i+1))
		flowing[i], flowing[j] = flowing[j], flowing[i]
	}
	for order, st := range flowing {
		st.offset = moveOffsets[order]
		s.streams[order] = st
	}
	return s
}

func (s *streams) move(st *stream) {
	var empty []int
	for i, c := range s.colours {
		if c == none {
			empty = append(empty, i)
		}
	}
	to := empty[int(s.random()*float64(len(empty)))]
	c := s.colours[st.wall]
	s.colours[st.wall] = none
	s.colours[to] = c
	if s.onChange != nil {
		s.onChange(st.wall, none)
		s.onChange(to, c)
	}
	st.wall = to
}

func (s *streams) tickStreams() {
	s.tick++
	for i := range s.streams {
		st := &s.streams[i]
		if (s.tick-st.offset)%streamTicks == 0 {
			s.move(st)
		}
	}
}

func (s *streams) colourAt(index int) colour {
	if index < 0 || index >= len(s.colours) {
		return none
	}
	return s.colours[index]
}

// sequence is the streams' colours in move order.
func (s *streams) sequence() []colour {
	out := make([]colour, len(s.streams))
	for i, st := range s.streams {
		out[i] = s.colours[st.wall]
	}
	return out
}

func wallAt(x, y int) int {
	for i, w := range walls {
		if w.x == x && w.y == y {
			return i
		}
	}
	return -1
}

// drawWall draws the world's current colour in either the
// public cave (area nil) or one private visit.
func (s *state) drawWall(index int, c colour, area *game.PrivateArea) {
	mgr := s.objectManager()
	if mgr == nil {
		return
	}
	w := walls[index]
	decoration := game.NewGameObject(
		decorations[w.side][c],
		game.Location{X: w.x, Y: w.y, Z: wallPlane},
		wallDecorationType, w.face, area)
	mgr.Register(decoration, true)
}

func (s *state) startStreams() {
	s.streams = newStreams(s.randFloat, s.redrawStreams)
	if tm := s.taskManager(); tm != nil {
		task := game.NewTask(1, func(int64) bool {
			s.streams.tickStreams()
			return false
		})
		task.Name = "tears-of-guthix:streams"
		tm.Schedule(task)
	}
}

func (s *state) redrawStreams(index int, c colour) {
	s.drawWall(index, c, nil)
	for _, g := range s.games {
		if !g.area.Destroyed() {
			s.drawWall(index, c, g.area)
		}
	}
}
