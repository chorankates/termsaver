package main

import (
	"math"
	"math/rand"

	"github.com/gdamore/tcell/v2"
)

// sunScene: a large sun that slowly drifts back and forth across the sky,
// pulsing, with rotating flickering rays, light cloud wisps, and heat
// shimmer rising from the ground. Everything moves so no pixel sits still.

type sunWisp struct {
	x, y   float64
	length int
	speed  float64
}

type shimmer struct {
	x, y    float64
	baseX   float64
	phase   float64
	age     int
	maxAge  int
	riseSpd float64
}

type sunScene struct {
	w, h      int
	grayscale bool
	t         float64 // Ticks elapsed
	phase     float64 // Random start so the sun isn't always in the same spot
	wisps     []sunWisp
	shimmers  []shimmer
}

func newSunScene(w, h int, grayscale bool) *sunScene {
	s := &sunScene{w: w, h: h, grayscale: grayscale, phase: rand.Float64() * 2 * math.Pi}
	s.resize(w, h)
	return s
}

func (s *sunScene) resize(w, h int) {
	s.w, s.h = w, h
	// Rebuild wisps for the new size
	s.wisps = newSkyWisps(w, h)
	s.shimmers = s.shimmers[:0]
}

func newSkyWisp(x float64, h int) sunWisp {
	speed := 0.05 + rand.Float64()*0.15
	if rand.Float64() < 0.5 {
		speed = -speed
	}
	return sunWisp{
		x:      x,
		y:      float64(1 + rand.Intn(max(1, h*2/3))),
		length: 8 + rand.Intn(18),
		speed:  speed,
	}
}

// newSkyWisps scatters a few cloud wisps across a w×h sky.
func newSkyWisps(w, h int) []sunWisp {
	n := 2 + w/60
	wisps := make([]sunWisp, 0, n)
	for i := 0; i < n; i++ {
		wisps = append(wisps, newSkyWisp(rand.Float64()*float64(w), h))
	}
	return wisps
}

// updateSkyWisps drifts wisps sideways, respawning any that leave the screen.
func updateSkyWisps(wisps []sunWisp, w, h int) {
	for i := range wisps {
		wisps[i].x += wisps[i].speed
		if wisps[i].x > float64(w)+5 || wisps[i].x+float64(wisps[i].length) < -5 {
			nw := newSkyWisp(0, h)
			if nw.speed > 0 {
				nw.x = -float64(nw.length)
			} else {
				nw.x = float64(w)
			}
			wisps[i] = nw
		}
	}
}

// skyBodyPosition returns the center (in cells) and radius (in rows) of a
// sun or moon that slowly ping-pongs across the sky along a gentle arc,
// pulsing as it goes. t is ticks elapsed; phase randomizes the start.
func skyBodyPosition(t, phase float64, w, h int) (cx, cy, r float64) {
	fw, fh := float64(w), float64(h)
	r = math.Min(fh/5, fw/10)
	if r < 2 {
		r = 2
	}
	// Pulse gently
	r *= 1.0 + 0.08*math.Sin(t*0.15)

	// Ping-pong across the screen; one full trip takes ~3 minutes at 10fps
	margin := r*2*2 + 2 // Rays extend ~2r, x is doubled for cell aspect
	span := fw - 2*margin
	if span < 0 {
		span = 0
	}
	cx = margin + span*(0.5+0.5*math.Sin(t*0.0035+phase))
	// Gentle arc: higher in the middle of the screen
	arc := math.Cos(t*0.0035 + phase)
	cy = fh*0.3 + math.Abs(arc)*fh*0.1 + math.Sin(t*0.05)*0.6
	return cx, cy, r
}

func (s *sunScene) update() {
	s.t++
	w, h := s.w, s.h

	updateSkyWisps(s.wisps, w, h)

	// Heat shimmer rising from the bottom
	spawn := w / 25
	if spawn < 1 {
		spawn = 1
	}
	for i := 0; i < spawn; i++ {
		if rand.Float64() < 0.6 {
			x := rand.Float64() * float64(w)
			s.shimmers = append(s.shimmers, shimmer{
				x: x, baseX: x, y: float64(h - 1),
				phase:   rand.Float64() * 2 * math.Pi,
				maxAge:  5 + rand.Intn(max(1, h/3)),
				riseSpd: 0.3 + rand.Float64()*0.4,
			})
		}
	}
	alive := s.shimmers[:0]
	for _, sh := range s.shimmers {
		sh.age++
		sh.y -= sh.riseSpd
		sh.x = sh.baseX + math.Sin(float64(sh.age)*0.4+sh.phase)*1.2
		if sh.age < sh.maxAge && sh.y >= 0 {
			alive = append(alive, sh)
		}
	}
	s.shimmers = alive
}

func (s *sunScene) draw(screen tcell.Screen) {
	w, h := s.w, s.h
	gs := s.grayscale
	style := func(c tcell.Color) tcell.Style {
		return tcell.StyleDefault.Foreground(toGrayscale(c, gs)).Background(tcell.ColorBlack)
	}
	set := func(x, y int, r rune, st tcell.Style) {
		if x >= 0 && x < w && y >= 0 && y < h {
			screen.SetContent(x, y, r, nil, st)
		}
	}

	// Heat shimmer (drawn first, everything else sits on top)
	shimmerChars := []rune{'~', '∽', '˜', '·', '.'}
	for _, sh := range s.shimmers {
		frac := float64(sh.age) / float64(sh.maxAge)
		idx := int(frac * float64(len(shimmerChars)))
		if idx >= len(shimmerChars) {
			idx = len(shimmerChars) - 1
		}
		c := tcell.ColorOrange
		if frac > 0.5 {
			c = tcell.ColorDarkGoldenrod
		}
		set(int(sh.x), int(sh.y), shimmerChars[idx], style(c))
	}

	// Wisps
	for _, wp := range s.wisps {
		for i := 0; i < wp.length; i++ {
			ch := '~'
			c := tcell.ColorSilver
			if i == 0 || i == wp.length-1 {
				ch = '-'
				c = tcell.ColorGray
			} else if rand.Float64() < 0.2 {
				ch = '-'
			}
			set(int(wp.x)+i, int(wp.y), ch, style(c))
		}
	}

	cx, cy, r := skyBodyPosition(s.t, s.phase, s.w, s.h)

	// Rays: rotating spokes with flickering lengths
	numRays := 12
	rot := s.t * 0.03
	rayChars := []rune{'*', '+', '·', '.'}
	for i := 0; i < numRays; i++ {
		ang := rot + float64(i)*2*math.Pi/float64(numRays)
		inner := r * 1.25
		outer := r * (1.8 + 0.35*math.Sin(s.t*0.2+float64(i)*1.7))
		for d := inner; d <= outer; d += 0.5 {
			x := int(math.Round(cx + math.Cos(ang)*d*2)) // x doubled for cell aspect
			y := int(math.Round(cy + math.Sin(ang)*d))
			frac := (d - inner) / (outer - inner + 0.001)
			ci := int(frac * float64(len(rayChars)))
			if ci >= len(rayChars) {
				ci = len(rayChars) - 1
			}
			c := tcell.ColorYellow
			if frac > 0.5 || rand.Float64() < 0.15 {
				c = tcell.ColorOrange
			}
			if rand.Float64() < 0.1 {
				continue // Flicker
			}
			set(x, y, rayChars[ci], style(c))
		}
	}

	// Sun body
	minX, maxX := int(cx-r*2)-1, int(cx+r*2)+1
	minY, maxY := int(cy-r)-1, int(cy+r)+1
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := (float64(x) - cx) / 2
			dy := float64(y) - cy
			d := math.Sqrt(dx*dx + dy*dy)
			if d > r {
				continue
			}
			ch := '█'
			c := tcell.ColorYellow
			switch {
			case d > r*0.85:
				ch = '▓'
				c = tcell.ColorOrange
			case d > r*0.6:
				if rand.Float64() < 0.1 {
					ch = '▓'
				}
				c = tcell.ColorGold
			default:
				if rand.Float64() < 0.03 {
					c = tcell.ColorLightYellow
				}
			}
			set(x, y, ch, style(c))
		}
	}
}
