package main

import (
	"math"
	"math/rand"
	"time"

	"github.com/gdamore/tcell/v2"
)

// moonScene: the night-time counterpart to sunScene. A moon, shaded to its
// real current phase, drifts and pulses across the sky with a slowly
// rotating halo, over a field of twinkling, slowly drifting stars, with dim
// cloud wisps and the occasional shooting star.

type star struct {
	x, y  float64
	phase float64 // Twinkle offset
	speed float64 // Twinkle rate
}

type shootingStar struct {
	x, y   float64
	dx, dy float64
	age    int
	maxAge int
}

// Crater positions and sizes, relative to the moon's radius.
var moonCraters = []struct{ x, y, r float64 }{
	{-0.35, -0.3, 0.22},
	{0.3, 0.25, 0.18},
	{0.1, -0.5, 0.12},
	{-0.2, 0.45, 0.14},
	{0.5, -0.15, 0.1},
}

type moonScene struct {
	w, h      int
	grayscale bool
	t         float64
	phase     float64 // Random start position, like the sun
	lunar     float64 // Lunar phase: 0 new, 0.25 first quarter, 0.5 full, 0.75 last quarter
	stars     []star
	wisps     []sunWisp
	shooting  []shootingStar
}

func newMoonScene(w, h int, grayscale bool) *moonScene {
	m := &moonScene{w: w, h: h, grayscale: grayscale, phase: rand.Float64() * 2 * math.Pi, lunar: moonPhase(time.Now())}
	m.resize(w, h)
	return m
}

// moonPhase returns the lunar phase at t as a fraction of the synodic month,
// measured from a known new moon.
func moonPhase(t time.Time) float64 {
	const synodicDays = 29.530588853
	ref := time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)
	p := math.Mod(t.Sub(ref).Hours()/24/synodicDays, 1)
	if p < 0 {
		p++
	}
	return p
}

// moonPhaseName describes a lunar phase fraction from moonPhase.
func moonPhaseName(p float64) string {
	names := []string{"new moon", "waxing crescent", "first quarter", "waxing gibbous",
		"full moon", "waning gibbous", "last quarter", "waning crescent"}
	return names[int(math.Round(p*8))%8]
}

func (m *moonScene) resize(w, h int) {
	m.w, m.h = w, h
	m.wisps = newSkyWisps(w, h)
	m.shooting = m.shooting[:0]
	n := w * h / 40
	m.stars = make([]star, 0, n)
	for i := 0; i < n; i++ {
		m.stars = append(m.stars, star{
			x:     rand.Float64() * float64(w),
			y:     float64(rand.Intn(max(1, h))),
			phase: rand.Float64() * 2 * math.Pi,
			speed: 0.03 + rand.Float64()*0.12,
		})
	}
}

func (m *moonScene) update() {
	m.t++
	w, h := m.w, m.h

	// Stars creep left (one cell every ~10s) so none sit on the same pixel
	for i := range m.stars {
		m.stars[i].x -= 0.01
		if m.stars[i].x < 0 {
			m.stars[i].x += float64(w)
		}
	}

	updateSkyWisps(m.wisps, w, h)

	if rand.Float64() < 0.005 {
		dir := 1.0
		if rand.Float64() < 0.5 {
			dir = -1
		}
		m.shooting = append(m.shooting, shootingStar{
			x:      rand.Float64() * float64(w),
			y:      rand.Float64() * float64(h) / 3,
			dx:     dir * (1.5 + rand.Float64()),
			dy:     0.4 + rand.Float64()*0.3,
			maxAge: 15 + rand.Intn(15),
		})
	}
	alive := m.shooting[:0]
	for _, s := range m.shooting {
		s.age++
		s.x += s.dx
		s.y += s.dy
		if s.age < s.maxAge {
			alive = append(alive, s)
		}
	}
	m.shooting = alive

	// Keep the phase current on long nights
	if int(m.t)%3000 == 0 {
		m.lunar = moonPhase(time.Now())
	}
}

func (m *moonScene) draw(screen tcell.Screen) {
	w, h := m.w, m.h
	gs := m.grayscale
	style := func(c tcell.Color) tcell.Style {
		return tcell.StyleDefault.Foreground(toGrayscale(c, gs)).Background(tcell.ColorBlack)
	}
	set := func(x, y int, r rune, st tcell.Style) {
		if x >= 0 && x < w && y >= 0 && y < h {
			screen.SetContent(x, y, r, nil, st)
		}
	}

	// Twinkling stars
	for _, s := range m.stars {
		b := math.Sin(m.t*s.speed + s.phase)
		switch {
		case b > 0.85:
			set(int(s.x), int(s.y), '*', style(tcell.ColorWhite))
		case b > 0.4:
			set(int(s.x), int(s.y), '+', style(tcell.ColorSilver))
		case b > -0.3:
			set(int(s.x), int(s.y), '·', style(tcell.ColorGray))
		case b > -0.7:
			set(int(s.x), int(s.y), '.', style(tcell.ColorDimGray))
		}
	}

	// Shooting stars: a bright head with a fading tail
	for _, s := range m.shooting {
		for i := 0; i < 6; i++ {
			x := int(math.Round(s.x - s.dx*float64(i)*0.5))
			y := int(math.Round(s.y - s.dy*float64(i)*0.5))
			ch, c := '·', tcell.ColorGray
			switch {
			case i == 0:
				ch, c = '*', tcell.ColorWhite
			case i < 3:
				ch, c = '-', tcell.ColorSilver
			}
			set(x, y, ch, style(c))
		}
	}

	// Dim cloud wisps
	for _, wp := range m.wisps {
		for i := 0; i < wp.length; i++ {
			ch := '~'
			c := tcell.ColorGray
			if i == 0 || i == wp.length-1 {
				ch = '-'
				c = tcell.ColorDimGray
			} else if rand.Float64() < 0.2 {
				ch = '-'
			}
			set(int(wp.x)+i, int(wp.y), ch, style(c))
		}
	}

	cx, cy, r := skyBodyPosition(m.t, m.phase, w, h)

	// Halo: short, faint, slowly rotating spokes that shimmer in length
	numRays := 16
	rot := -m.t * 0.015
	for i := 0; i < numRays; i++ {
		ang := rot + float64(i)*2*math.Pi/float64(numRays)
		inner := r * 1.2
		outer := r * (1.45 + 0.15*math.Sin(m.t*0.12+float64(i)*1.3))
		for d := inner; d <= outer; d += 0.5 {
			if rand.Float64() < 0.1 {
				continue // Flicker
			}
			x := int(math.Round(cx + math.Cos(ang)*d*2)) // x doubled for cell aspect
			y := int(math.Round(cy + math.Sin(ang)*d))
			c := tcell.ColorSilver
			if (d-inner)/(outer-inner+0.001) > 0.5 {
				c = tcell.ColorGray
			}
			set(x, y, '·', style(c))
		}
	}

	// Moon body, lit to the current phase. The terminator sits at
	// nx = cos(2π·phase) across each row: waxing lights the right side,
	// waning the left. The dark side stays faintly visible (earthshine).
	term := math.Cos(2 * math.Pi * m.lunar)
	waxing := m.lunar < 0.5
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
			nx := 0.0
			if half := math.Sqrt(r*r - dy*dy); half > 0 {
				nx = dx / half
			}
			lit := nx >= term
			if !waxing {
				lit = nx <= -term
			}
			if !lit {
				ch := '░'
				if rand.Float64() < 0.02 {
					ch = '▒'
				}
				set(x, y, ch, style(tcell.ColorDimGray))
				continue
			}

			ch := '█'
			c := tcell.ColorWhite
			for _, cr := range moonCraters {
				ddx, ddy := dx/r-cr.x, dy/r-cr.y
				if ddx*ddx+ddy*ddy < cr.r*cr.r {
					ch, c = '▓', tcell.ColorSilver
					break
				}
			}
			if d > r*0.85 {
				ch, c = '▓', tcell.ColorSilver
			} else if rand.Float64() < 0.03 {
				c = tcell.ColorLightYellow
			}
			set(x, y, ch, style(c))
		}
	}
}
