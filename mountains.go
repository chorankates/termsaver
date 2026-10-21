package main

import (
	"math"
	"math/rand"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

// "the screensaver was obsessively drawing randomly generated fractal
// mountain ranges"
//
// A fractal heightmap (diamond-square) rendered as a topographic map.
// Contour lines are drawn from the summits downward, as if a plotter were
// tracing each elevation band in turn. Once the lowlands are reached the
// range is held for a moment, the water rises and drowns it, and a new
// range is generated.

const (
	mtnBands      = 14   // number of elevation bands (contour intervals)
	mtnWaterBands = 2    // lowest bands are water
	mtnSweepWidth = 0.02 // elevation width of the "pen" highlight
	// Finest diamond-square levels that interpolate without displacement,
	// so terrain has no features smaller than a few cells.
	mtnSmoothLevels = 3
)

type mtnCellKind uint8

const (
	mtnInterior mtnCellKind = iota
	mtnContour
	mtnPeak
	mtnWater
)

type mtnCell struct {
	height float64 // normalized 0..1
	band   int
	kind   mtnCellKind
	ch     rune
}

type mountainRange struct {
	w, h  int
	cells []mtnCell
}

type mtnPhase int

const (
	mtnReveal mtnPhase = iota
	mtnHold
	mtnFlood
)

func runMountains(screen tcell.Screen, sigChan chan os.Signal, interactive bool, grayscale bool) bool {
	w, h := screen.Size()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	mountains := generateMountainRange(w, h, rng)

	revealDuration := 12 * time.Second
	holdDuration := 6 * time.Second
	floodDuration := 4 * time.Second

	phase := mtnReveal
	phaseStart := time.Now()

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	// Event handling for resize and exit
	eventChan := make(chan tcell.Event, 10)
	go func() {
		for {
			eventChan <- screen.PollEvent()
		}
	}()

	for {
		select {
		case <-sigChan:
			return false
		case event := <-eventChan:
			switch ev := event.(type) {
			case *tcell.EventResize:
				w, h = screen.Size()
				mountains = generateMountainRange(w, h, rng)
				phase = mtnReveal
				phaseStart = time.Now()
				screen.Sync()
			case *tcell.EventKey:
				if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlC {
					return false
				}
				// Space cycles to next mode
				if ev.Rune() == ' ' {
					return true
				}
				// In non-interactive mode, any key exits
				if !interactive {
					return false
				}
			}
		case <-ticker.C:
			elapsed := time.Since(phaseStart)

			// Phase transitions
			switch phase {
			case mtnReveal:
				if elapsed >= revealDuration {
					phase = mtnHold
					phaseStart = time.Now()
					elapsed = 0
				}
			case mtnHold:
				if elapsed >= holdDuration {
					phase = mtnFlood
					phaseStart = time.Now()
					elapsed = 0
				}
			case mtnFlood:
				if elapsed >= floodDuration {
					mountains = generateMountainRange(w, h, rng)
					phase = mtnReveal
					phaseStart = time.Now()
					elapsed = 0
				}
			}

			// threshold: cells with height >= threshold are drawn.
			// floodLevel: cells with height < floodLevel are underwater.
			threshold := 0.0
			floodLevel := -1.0
			switch phase {
			case mtnReveal:
				p := float64(elapsed) / float64(revealDuration)
				// Ease in so the first summits appear gently
				p = p * p * (3 - 2*p)
				threshold = 1.0 - p
			case mtnHold:
				threshold = 0.0
			case mtnFlood:
				p := float64(elapsed) / float64(floodDuration)
				floodLevel = p * 1.05
			}

			screen.Clear()
			drawMountains(screen, mountains, threshold, floodLevel, grayscale)
			screen.Show()
		}
	}
}

// drawMountains renders every cell whose height is at or above threshold.
// Cells below floodLevel are drawn as water regardless of their kind.
func drawMountains(screen tcell.Screen, m *mountainRange, threshold float64, floodLevel float64, grayscale bool) {
	waterColor := tcell.ColorNavy
	floodColor := tcell.ColorBlue
	sweepColor := tcell.ColorWhite
	interiorSweepColor := tcell.ColorDarkGray
	if grayscale {
		waterColor = tcell.ColorDarkGray
		floodColor = tcell.ColorGray
	}

	for y := 0; y < m.h; y++ {
		for x := 0; x < m.w; x++ {
			c := &m.cells[y*m.w+x]

			// Rising flood drowns everything beneath it
			if c.height < floodLevel {
				if mtnWaterPattern(x, y) {
					screen.SetContent(x, y, '~', nil, tcell.StyleDefault.Foreground(floodColor).Background(tcell.ColorBlack))
				}
				continue
			}

			if c.height < threshold {
				continue
			}

			onSweep := threshold > 0 && c.height < threshold+mtnSweepWidth

			var ch rune
			var color tcell.Color
			switch c.kind {
			case mtnInterior:
				if !onSweep {
					continue
				}
				ch = '·'
				color = interiorSweepColor
			case mtnWater:
				ch = c.ch
				color = waterColor
			default:
				ch = c.ch
				color = mtnBandColor(c.band, grayscale)
			}

			style := tcell.StyleDefault.Foreground(color).Background(tcell.ColorBlack)
			if onSweep && c.kind != mtnInterior {
				style = tcell.StyleDefault.Foreground(sweepColor).Background(tcell.ColorBlack).Bold(true)
			}
			screen.SetContent(x, y, ch, nil, style)
		}
	}
}

// mtnWaterPattern returns true for cells that should carry a '~' so water
// reads as a loose, offset texture instead of a solid block.
func mtnWaterPattern(x, y int) bool {
	return (x/2+y)%2 == 0 && x%2 == 0
}

// mtnBandColor maps an elevation band to a topographic color:
// green lowlands, brown foothills, grey rock, white snow.
func mtnBandColor(band int, grayscale bool) tcell.Color {
	landPalette := []tcell.Color{
		tcell.ColorGreen,
		tcell.ColorForestGreen,
		tcell.ColorDarkGreen,
		tcell.ColorOlive,
		tcell.ColorSaddleBrown,
		tcell.ColorSienna,
		tcell.ColorGray,
		tcell.ColorSilver,
		tcell.ColorWhite,
	}
	grayPalette := []tcell.Color{
		tcell.ColorDarkGray,
		tcell.ColorGray,
		tcell.ColorSilver,
		tcell.ColorWhite,
	}

	palette := landPalette
	if grayscale {
		palette = grayPalette
	}

	landBands := mtnBands - mtnWaterBands
	rel := band - mtnWaterBands
	if rel < 0 {
		rel = 0
	}
	idx := rel * len(palette) / landBands
	if idx >= len(palette) {
		idx = len(palette) - 1
	}
	return palette[idx]
}

// generateMountainRange builds a fresh fractal heightmap sized to the
// terminal and classifies every cell as contour, peak, water, or interior.
func generateMountainRange(w, h int, rng *rand.Rand) *mountainRange {
	m := &mountainRange{w: w, h: h, cells: make([]mtnCell, w*h)}
	if w <= 0 || h <= 0 {
		return m
	}

	// Terminal cells are roughly twice as tall as they are wide, so sample
	// the heightmap at twice the vertical rate to keep contours round.
	extent := w
	if 2*h > extent {
		extent = 2 * h
	}
	size := 1
	for size < extent {
		size *= 2
	}
	size++

	roughness := 0.5 + rng.Float64()*0.15
	grid := diamondSquare(size, roughness, mtnSmoothLevels, rng)
	grid = mtnBlur(grid, 2)

	// Normalize to 0..1 and lift the peaks a little
	minH, maxH := math.Inf(1), math.Inf(-1)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := grid[y*2][x]
			if v < minH {
				minH = v
			}
			if v > maxH {
				maxH = v
			}
		}
	}
	span := maxH - minH
	if span == 0 {
		span = 1
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := (grid[y*2][x] - minH) / span
			v = math.Pow(v, 1.2)
			band := int(v * mtnBands)
			if band >= mtnBands {
				band = mtnBands - 1
			}
			m.cells[y*w+x] = mtnCell{height: v, band: band, kind: mtnInterior, ch: ' '}
		}
	}

	m.classify()
	return m
}

// classify marks contour lines (on the uphill side of each band boundary),
// summits, and water.
func (m *mountainRange) classify() {
	w, h := m.w, m.h
	at := func(x, y int) *mtnCell { return &m.cells[y*w+x] }

	// Water first
	for i := range m.cells {
		if m.cells[i].band < mtnWaterBands {
			m.cells[i].kind = mtnWater
			m.cells[i].ch = ' '
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := at(x, y)
			if c.kind == mtnWater && mtnWaterPattern(x, y) {
				c.ch = '~'
			}
		}
	}

	// Contours: a land cell is on a contour if any 4-neighbour sits in a
	// lower band. Track which directions drop away to pick a glyph.
	// (Checking diagonals too closes oblique gaps but doubles every
	// diagonal stroke, which looks heavier; the gaps read as pen lifts.)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := at(x, y)
			if c.kind == mtnWater {
				continue
			}
			horiz, vert := false, false
			if x > 0 && at(x-1, y).band < c.band {
				horiz = true
			}
			if x < w-1 && at(x+1, y).band < c.band {
				horiz = true
			}
			if y > 0 && at(x, y-1).band < c.band {
				vert = true
			}
			if y < h-1 && at(x, y+1).band < c.band {
				vert = true
			}
			if !horiz && !vert {
				continue
			}
			c.kind = mtnContour
			switch {
			case horiz && !vert:
				c.ch = '│'
			case vert && !horiz:
				c.ch = '─'
			default:
				// Contour runs perpendicular to the gradient
				gx, gy := 0.0, 0.0
				if x > 0 && x < w-1 {
					gx = at(x+1, y).height - at(x-1, y).height
				}
				if y > 0 && y < h-1 {
					gy = at(x, y+1).height - at(x, y-1).height
				}
				if gx*gy > 0 {
					c.ch = '╱'
				} else {
					c.ch = '╲'
				}
			}
		}
	}

	// Summits: local maxima in the snow bands
	snowBand := mtnBands - 3
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := at(x, y)
			if c.band < snowBand {
				continue
			}
			isPeak := true
			for dy := -2; dy <= 2 && isPeak; dy++ {
				for dx := -4; dx <= 4; dx++ {
					nx, ny := x+dx, y+dy
					if (dx == 0 && dy == 0) || nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					if at(nx, ny).height >= c.height {
						isPeak = false
						break
					}
				}
			}
			if isPeak {
				c.kind = mtnPeak
				c.ch = '▲'
			}
		}
	}
}

// diamondSquare generates a (2^n + 1) square fractal heightmap.
// roughness in (0,1) controls how quickly the displacement shrinks at each
// level: lower values give smoother, rolling terrain; higher values give
// jagged peaks. The last smoothLevels subdivisions add no displacement.
func diamondSquare(size int, roughness float64, smoothLevels int, rng *rand.Rand) [][]float64 {
	g := make([][]float64, size)
	for i := range g {
		g[i] = make([]float64, size)
	}

	g[0][0] = rng.Float64()
	g[0][size-1] = rng.Float64()
	g[size-1][0] = rng.Float64()
	g[size-1][size-1] = rng.Float64()

	scale := 1.0
	for step := size - 1; step > 1; step /= 2 {
		half := step / 2
		if step <= 1<<uint(smoothLevels) {
			scale = 0
		}

		// Diamond step: centre of each square
		for y := half; y < size; y += step {
			for x := half; x < size; x += step {
				avg := (g[y-half][x-half] + g[y-half][x+half] + g[y+half][x-half] + g[y+half][x+half]) / 4
				g[y][x] = avg + (rng.Float64()*2-1)*scale
			}
		}

		// Square step: midpoint of each edge
		for y := 0; y < size; y += half {
			start := 0
			if (y/half)%2 == 0 {
				start = half
			}
			for x := start; x < size; x += step {
				sum, n := 0.0, 0.0
				if x-half >= 0 {
					sum += g[y][x-half]
					n++
				}
				if x+half < size {
					sum += g[y][x+half]
					n++
				}
				if y-half >= 0 {
					sum += g[y-half][x]
					n++
				}
				if y+half < size {
					sum += g[y+half][x]
					n++
				}
				g[y][x] = sum/n + (rng.Float64()*2-1)*scale
			}
		}

		scale *= roughness
	}

	return g
}

// mtnBlur applies a 3x3 box blur `passes` times to soften grid artifacts.
func mtnBlur(g [][]float64, passes int) [][]float64 {
	size := len(g)
	out := make([][]float64, size)
	for i := range out {
		out[i] = make([]float64, size)
	}
	for p := 0; p < passes; p++ {
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				sum, n := 0.0, 0.0
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= size || ny >= size {
							continue
						}
						sum += g[ny][nx]
						n++
					}
				}
				out[y][x] = sum / n
			}
		}
		g, out = out, g
	}
	return g
}
