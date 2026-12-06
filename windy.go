package main

import (
	"math"
	"math/rand"

	"github.com/gdamore/tcell/v2"
)

// windScene: gusting horizontal wind streaks with leaves and debris
// tumbling across the whole screen.

type windStreak struct {
	x, y   float64
	length int
	speed  float64
}

type debris struct {
	x, baseY float64
	vx       float64
	phase    float64
	freq     float64
	amp      float64
	drift    float64
	spin     int
	color    tcell.Color
}

type windScene struct {
	w, h      int
	grayscale bool
	dir       float64 // +1 blows right, -1 blows left
	gust      float64 // Current gust multiplier
	gustTgt   float64
	t         int
	streaks   []windStreak
	debris    []debris
}

func newWindScene(w, h int, grayscale bool, dir float64) *windScene {
	if dir >= 0 {
		dir = 1
	} else {
		dir = -1
	}
	s := &windScene{w: w, h: h, grayscale: grayscale, dir: dir, gust: 1, gustTgt: 1}
	s.resize(w, h)
	return s
}

func (s *windScene) resize(w, h int) {
	s.w, s.h = w, h
	s.streaks = s.streaks[:0]
	for i := 0; i < max(1, h/2); i++ {
		st := s.newStreak()
		st.x = rand.Float64() * float64(w)
		s.streaks = append(s.streaks, st)
	}
	s.debris = s.debris[:0]
	for i := 0; i < max(1, h/3+w/20); i++ {
		d := s.newDebris()
		d.x = rand.Float64() * float64(w)
		s.debris = append(s.debris, d)
	}
}

// upwindEdge returns an x just off-screen on the side the wind comes from.
func (s *windScene) upwindEdge(length int) float64 {
	if s.dir > 0 {
		return -float64(length) - rand.Float64()*20
	}
	return float64(s.w) + rand.Float64()*20
}

func (s *windScene) newStreak() windStreak {
	l := 4 + rand.Intn(16)
	return windStreak{
		x:      s.upwindEdge(l),
		y:      float64(rand.Intn(max(1, s.h))),
		length: l,
		speed:  1.5 + rand.Float64()*2.5,
	}
}

func (s *windScene) newDebris() debris {
	colors := []tcell.Color{tcell.ColorGreen, tcell.ColorOlive, tcell.ColorOrange, tcell.ColorSaddleBrown, tcell.ColorDarkGoldenrod, tcell.ColorRed}
	return debris{
		x:     s.upwindEdge(1),
		baseY: float64(rand.Intn(max(1, s.h))),
		vx:    0.8 + rand.Float64()*1.5,
		phase: rand.Float64() * 2 * math.Pi,
		freq:  0.1 + rand.Float64()*0.2,
		amp:   0.5 + rand.Float64()*2.5,
		drift: (rand.Float64() - 0.5) * 0.1,
		spin:  rand.Intn(4),
		color: colors[rand.Intn(len(colors))],
	}
}

func (s *windScene) offscreen(x float64, length int) bool {
	if s.dir > 0 {
		return x-float64(length) > float64(s.w)
	}
	return x+float64(length) < 0
}

func (s *windScene) update() {
	s.t++
	// Gusts: occasionally pick a new target strength, ease toward it
	if rand.Float64() < 0.02 {
		s.gustTgt = 0.5 + rand.Float64()*1.5
		if rand.Float64() < 0.25 {
			s.gustTgt = 2.5 // Big gust
		}
	}
	s.gust += (s.gustTgt - s.gust) * 0.05

	for i := range s.streaks {
		st := &s.streaks[i]
		st.x += s.dir * st.speed * s.gust
		if s.offscreen(st.x, st.length) {
			*st = s.newStreak()
		}
	}
	for i := range s.debris {
		d := &s.debris[i]
		d.x += s.dir * d.vx * s.gust
		d.phase += d.freq * s.gust
		d.baseY += d.drift
		if s.t%3 == 0 {
			d.spin++
		}
		if s.offscreen(d.x, 1) || d.baseY < -3 || d.baseY > float64(s.h)+3 {
			*d = s.newDebris()
		}
	}
}

func (s *windScene) draw(screen tcell.Screen) {
	w, h := s.w, s.h
	style := func(c tcell.Color) tcell.Style {
		return tcell.StyleDefault.Foreground(toGrayscale(c, s.grayscale)).Background(tcell.ColorBlack)
	}

	// Streaks: bright head, fading tail
	for _, st := range s.streaks {
		y := int(st.y)
		if y < 0 || y >= h {
			continue
		}
		for i := 0; i < st.length; i++ {
			x := int(st.x - s.dir*float64(i))
			if x < 0 || x >= w {
				continue
			}
			frac := float64(i) / float64(st.length)
			var ch rune
			var c tcell.Color
			switch {
			case frac < 0.2:
				ch, c = '=', tcell.ColorWhite
			case frac < 0.6:
				ch, c = '-', tcell.ColorSilver
			default:
				ch, c = '~', tcell.ColorGray
				if frac > 0.85 {
					ch, c = '·', tcell.ColorDarkGray
				}
			}
			screen.SetContent(x, y, ch, nil, style(c))
		}
	}

	// Debris tumbling with a sine wobble
	spinChars := []rune{'*', '\'', ',', '`', '•', '~'}
	for _, d := range s.debris {
		x := int(d.x)
		y := int(math.Round(d.baseY + math.Sin(d.phase)*d.amp))
		if x < 0 || x >= w || y < 0 || y >= h {
			continue
		}
		screen.SetContent(x, y, spinChars[d.spin%len(spinChars)], nil, style(d.color))
	}
}
