package main

import (
	"hash/maphash"
	"math/rand"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Conway's Game of Life on a grid exactly the size of the terminal, one cell
// per character. Nothing outside the screen is simulated: everything past the
// edge is permanently dead.

const (
	lifeTick = 100 * time.Millisecond
	// Fraction of cells alive at the start. Much below 0.1, boards on small
	// terminals tend to die out within seconds.
	lifeSoupDensity = 0.12
	// Boards repeating with a period up to this many generations count as
	// settled. 60 covers combinations of all the commonly occurring
	// oscillators (periods 2, 3 and 15).
	lifeMaxPeriod = 60
	// How many generations a settled board stays up before restarting.
	lifeHoldGens = 40
)

const lifeRandom = "random"

type lifePattern struct {
	name string
	// Position as a fraction of the free space: 0 is the left/top edge, 0.5
	// is centered. Travelling patterns start far from where they're headed.
	x, y float64
	rows []string
}

var lifePatterns = []lifePattern{
	{"glider", 0.05, 0.05, []string{
		".O.",
		"..O",
		"OOO",
	}},
	{"spaceship", 0.05, 0.5, []string{
		".O..O",
		"O....",
		"O...O",
		"OOOO.",
	}},
	{"glider-gun", 0.05, 0.1, []string{
		"........................O...........",
		"......................O.O...........",
		"............OO......OO............OO",
		"...........O...O....OO............OO",
		"OO........O.....O...OO..............",
		"OO........O...O.OO....O.O...........",
		"..........O.....O.......O...........",
		"...........O...O....................",
		"............OO......................",
	}},
	{"pulsar", 0.5, 0.5, []string{
		"..OOO...OOO..",
		".............",
		"O....O.O....O",
		"O....O.O....O",
		"O....O.O....O",
		"..OOO...OOO..",
		".............",
		"..OOO...OOO..",
		"O....O.O....O",
		"O....O.O....O",
		"O....O.O....O",
		".............",
		"..OOO...OOO..",
	}},
	{"pentadecathlon", 0.5, 0.5, []string{
		"..O....O..",
		"OO.OOOO.OO",
		"..O....O..",
	}},
	{"r-pentomino", 0.5, 0.5, []string{
		".OO",
		"OO.",
		".O.",
	}},
	{"acorn", 0.5, 0.5, []string{
		".O.....",
		"...O...",
		"OO..OOO",
	}},
	{"diehard", 0.5, 0.5, []string{
		"......O.",
		"OO......",
		".O...OOO",
	}},
}

func findLifePattern(name string) *lifePattern {
	for i := range lifePatterns {
		if lifePatterns[i].name == name {
			return &lifePatterns[i]
		}
	}
	return nil
}

func validLifePattern(name string) bool {
	return name == lifeRandom || findLifePattern(name) != nil
}

// lifePatternNames lists every accepted -life-pattern value.
func lifePatternNames() []string {
	names := []string{lifeRandom}
	for _, p := range lifePatterns {
		names = append(names, p.name)
	}
	return names
}

type lifeScene struct {
	w, h int
	// Current and previous generation, 1 for live. Both have a one-cell
	// border that is always dead, so counting neighbors needs no bounds checks.
	cells, prev []uint8

	pattern   *lifePattern // nil for random
	inverted  bool
	highlight bool

	seeded   bool // the starting position hasn't been shown yet
	hashSeed maphash.Seed
	history  []uint64 // hashes of recent generations, oldest first
	hold     int      // generations until restart; 0 while still evolving
}

func newLifeScene(w, h int, pattern string, inverted, highlight bool) *lifeScene {
	s := &lifeScene{
		w:         w,
		h:         h,
		pattern:   findLifePattern(pattern),
		inverted:  inverted,
		highlight: highlight,
		hashSeed:  maphash.MakeSeed(),
	}
	s.restart()
	return s
}

func (s *lifeScene) index(x, y int) int {
	return (y+1)*(s.w+2) + x + 1
}

func (s *lifeScene) restart() {
	s.cells = make([]uint8, (s.w+2)*(s.h+2))
	if s.pattern == nil {
		for y := 0; y < s.h; y++ {
			for x := 0; x < s.w; x++ {
				if rand.Float64() < lifeSoupDensity {
					s.cells[s.index(x, y)] = 1
				}
			}
		}
	} else {
		rows := s.pattern.rows
		left := int(float64(max(0, s.w-len(rows[0]))) * s.pattern.x)
		top := int(float64(max(0, s.h-len(rows))) * s.pattern.y)
		for dy, row := range rows {
			for dx, c := range row {
				// Patterns larger than the terminal are cut off
				if c == 'O' && left+dx < s.w && top+dy < s.h {
					s.cells[s.index(left+dx, top+dy)] = 1
				}
			}
		}
	}
	s.boardReplaced()
	s.seeded = true
}

// boardReplaced resets everything derived from earlier generations.
func (s *lifeScene) boardReplaced() {
	s.prev = append([]uint8(nil), s.cells...)
	s.history = s.history[:0]
	s.hold = 0
}

// resize keeps whatever part of the board still fits.
func (s *lifeScene) resize(w, h int) {
	if w == s.w && h == s.h {
		return
	}
	old := *s
	s.w, s.h = w, h
	s.cells = make([]uint8, (w+2)*(h+2))
	for y := 0; y < min(h, old.h); y++ {
		for x := 0; x < min(w, old.w); x++ {
			s.cells[s.index(x, y)] = old.cells[old.index(x, y)]
		}
	}
	s.boardReplaced()
}

func (s *lifeScene) update() {
	if s.seeded {
		s.seeded = false // Let the starting position be drawn first
		return
	}
	if s.hold > 0 {
		s.hold--
		if s.hold == 0 {
			s.restart()
			s.seeded = false
			return
		}
		s.step() // Keep oscillators moving while holding
		return
	}
	s.step()
	if s.settled() {
		s.hold = lifeHoldGens
	}
}

// step advances the board by one generation.
func (s *lifeScene) step() {
	s.cells, s.prev = s.prev, s.cells
	stride := s.w + 2
	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			i := s.index(x, y)
			n := s.prev[i-stride-1] + s.prev[i-stride] + s.prev[i-stride+1] +
				s.prev[i-1] + s.prev[i+1] +
				s.prev[i+stride-1] + s.prev[i+stride] + s.prev[i+stride+1]
			if n == 3 || (n == 2 && s.prev[i] == 1) {
				s.cells[i] = 1
			} else {
				s.cells[i] = 0
			}
		}
	}
}

// settled records the current generation and reports whether it repeats a
// recent one, which also covers still and empty boards.
func (s *lifeScene) settled() bool {
	hash := maphash.Bytes(s.hashSeed, s.cells)
	for _, past := range s.history {
		if past == hash {
			return true
		}
	}
	if len(s.history) == lifeMaxPeriod {
		copy(s.history, s.history[1:])
		s.history = s.history[:lifeMaxPeriod-1]
	}
	s.history = append(s.history, hash)
	return false
}

func (s *lifeScene) draw(screen tcell.Screen) {
	// Exact colors rather than palette entries, which terminal themes remap
	live, dead := tcell.NewHexColor(0xffffff), tcell.NewHexColor(0x000000)
	if s.inverted {
		live, dead = dead, live
	}
	liveStyle := tcell.StyleDefault.Background(live)
	deadStyle := tcell.StyleDefault.Background(dead)
	changedStyle := tcell.StyleDefault.Background(tcell.NewHexColor(0xb0b0b0))

	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			i := s.index(x, y)
			style := deadStyle
			if s.highlight && s.cells[i] != s.prev[i] {
				style = changedStyle // Born or died this generation
			} else if s.cells[i] == 1 {
				style = liveStyle
			}
			screen.SetContent(x, y, ' ', nil, style)
		}
	}
}

func runLife(screen tcell.Screen, sigChan chan os.Signal, interactive bool, pattern string, inverted, highlight bool) bool {
	w, h := screen.Size()
	return runSceneLoop(screen, sigChan, interactive, lifeTick, newLifeScene(w, h, pattern, inverted, highlight))
}
