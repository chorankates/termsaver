package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func lifeBoard(s *lifeScene) string {
	out := ""
	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			out += string(".O"[s.cells[s.index(x, y)]])
		}
		out += "\n"
	}
	return out
}

func lifePopulation(s *lifeScene) int {
	n := 0
	for _, c := range s.cells {
		n += int(c)
	}
	return n
}

func TestLifePatterns(t *testing.T) {
	// Oscillators return to their start after exactly one period
	for name, period := range map[string]int{"pulsar": 3, "pentadecathlon": 15} {
		s := newLifeScene(40, 30, name, false, true)
		start := lifeBoard(s)
		for i := 1; i <= period; i++ {
			s.step()
			if same := lifeBoard(s) == start; same != (i == period) {
				t.Errorf("%s: matches start = %v at generation %d", name, same, i)
			}
		}
	}

	// The gun adds one five-cell glider every 30 generations
	s := newLifeScene(120, 80, "glider-gun", false, true)
	start := lifePopulation(s)
	for i := 0; i < 90; i++ {
		s.step()
	}
	if got := lifePopulation(s); got != start+15 {
		t.Errorf("glider-gun population after 90 generations = %d, want %d", got, start+15)
	}

	// Diehard vanishes at generation 130
	s = newLifeScene(120, 80, "diehard", false, true)
	for i := 1; i <= 130; i++ {
		s.step()
		if dead := lifePopulation(s) == 0; dead != (i == 130) {
			t.Fatalf("diehard: extinct = %v at generation %d", dead, i)
		}
	}
}

// A glider must hit the wall rather than wrap, leaving a 2x2 block.
func TestLifeWalls(t *testing.T) {
	s := newLifeScene(12, 12, "glider", false, true)
	for i := 0; i < 100; i++ {
		s.step()
	}
	if got := lifePopulation(s); got != 4 {
		t.Errorf("population after glider hits wall = %d, want 4:\n%s", got, lifeBoard(s))
	}
}

func TestLifeRestartsWhenSettled(t *testing.T) {
	s := newLifeScene(12, 12, "glider", false, true)
	start := lifeBoard(s)
	s.update() // Shows the starting position without advancing
	if lifeBoard(s) != start {
		t.Fatal("starting position was never shown")
	}
	for i := 0; i < 300; i++ {
		s.update()
		if lifeBoard(s) == start {
			return
		}
	}
	t.Error("settled board never restarted")
}

func TestLifeColors(t *testing.T) {
	const white, black, gray = 0xffffff, 0x000000, 0xb0b0b0
	cases := []struct {
		inverted, highlight          bool
		survivor, born, died, vacant int32
	}{
		{false, true, white, gray, gray, black},
		{false, false, white, white, black, black},
		{true, true, black, gray, gray, white},
		{true, false, black, black, white, white},
	}
	for _, c := range cases {
		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		screen.SetSize(5, 5)
		s := newLifeScene(5, 5, lifeRandom, c.inverted, c.highlight)
		// A horizontal blinker, about to turn vertical
		s.cells = make([]uint8, len(s.cells))
		for x := 1; x <= 3; x++ {
			s.cells[s.index(x, 2)] = 1
		}
		s.boardReplaced()
		s.step()
		s.draw(screen)
		check := func(what string, x, y int, want int32) {
			_, _, style, _ := screen.GetContent(x, y)
			if _, bg, _ := style.Decompose(); bg.Hex() != want {
				t.Errorf("inverted=%v highlight=%v: %s cell = %06x, want %06x", c.inverted, c.highlight, what, bg.Hex(), want)
			}
		}
		check("surviving", 2, 2, c.survivor)
		check("born", 2, 1, c.born)
		check("died", 1, 2, c.died)
		check("vacant", 0, 0, c.vacant)
		screen.Fini()
	}
}

func TestLifeSizes(t *testing.T) {
	for _, name := range lifePatternNames() {
		for _, sz := range [][2]int{{200, 60}, {80, 24}, {20, 6}, {3, 2}, {1, 1}, {0, 0}} {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			s := newLifeScene(sz[0], sz[1], name, false, true)
			for i := 0; i < 200; i++ {
				if i == 100 {
					s.resize(sz[1]+10, sz[0]/2+1)
				}
				s.update()
				s.draw(screen)
			}
			screen.Fini()
		}
	}
}
