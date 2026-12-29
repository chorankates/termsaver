package main

import (
	"math/rand"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

type Snowflake struct {
	x      float64
	y      float64
	speed  float64
	windX  float64 // Horizontal drift due to wind
	active bool
}

type snowScene struct {
	w, h      int
	grayscale bool

	// Track ground level for each column (Y coordinate where next snowflake lands)
	// Y=0 is top of screen, Y=h-1 is bottom
	groundLevel   []int
	snowflakes    []Snowflake
	maxSnowflakes int

	// Wind simulation - changes over time
	globalWind      float64 // Global wind direction (-1 to 1, negative = left, positive = right)
	windChangeTimer int
	windChangeTicks int
	windStrength    float64
	windRange       float64
}

const snowTick = 100 * time.Millisecond

func newSnowScene(w, h int, grayscale bool, windChangeTime float64, windStrength float64) *snowScene {
	windChangeTicks := int(windChangeTime * float64(time.Second) / float64(snowTick))
	if windChangeTicks < 1 {
		windChangeTicks = 1
	}
	// Clamp wind strength to reasonable range
	windStrength = clampF(windStrength, 0, 1.0)

	groundLevel := make([]int, w)
	for i := range groundLevel {
		groundLevel[i] = h - 1 // Start at bottom
	}

	return &snowScene{
		w:               w,
		h:               h,
		grayscale:       grayscale,
		groundLevel:     groundLevel,
		maxSnowflakes:   w / 2, // Limit number of active snowflakes
		windChangeTicks: windChangeTicks,
		windStrength:    windStrength,
		windRange:       windStrength * 2.0, // Total range from -windStrength to +windStrength
	}
}

func runSnowflakes(screen tcell.Screen, sigChan chan os.Signal, interactive bool, grayscale bool, windChangeTime float64, windStrength float64) bool {
	w, h := screen.Size()
	sc := newSnowScene(w, h, grayscale, windChangeTime, windStrength)
	return runSceneLoop(screen, sigChan, interactive, snowTick, sc)
}

func (s *snowScene) resize(newW, newH int) {
	// Adjust ground level array
	newGroundLevel := make([]int, newW)
	for i := range newGroundLevel {
		if i < len(s.groundLevel) && s.h > 1 {
			// Scale the ground level proportionally
			newGroundLevel[i] = int(float64(s.groundLevel[i]) * float64(newH-1) / float64(s.h-1))
		} else {
			newGroundLevel[i] = newH - 1
		}
	}
	s.groundLevel = newGroundLevel
	s.w, s.h = newW, newH

	// Remove snowflakes that are out of bounds
	validSnowflakes := make([]Snowflake, 0)
	for _, flake := range s.snowflakes {
		if int(flake.x) >= 0 && int(flake.x) < s.w && flake.y >= 0 && int(flake.y) < s.h {
			validSnowflakes = append(validSnowflakes, flake)
		}
	}
	s.snowflakes = validSnowflakes
	s.maxSnowflakes = s.w / 2
}

func (s *snowScene) update() {
	w, h := s.w, s.h
	if w <= 0 || h <= 0 {
		return
	}

	// Update wind over time (gradual changes)
	s.windChangeTimer++
	if s.windChangeTimer >= s.windChangeTicks {
		// Wind gradually shifts between -windStrength and +windStrength
		s.globalWind = (rand.Float64() - 0.5) * s.windRange
		s.windChangeTimer = 0
	} else {
		// Smooth wind transitions
		targetWind := (rand.Float64() - 0.5) * s.windRange
		s.globalWind = s.globalWind*0.95 + targetWind*0.05
	}

	// Check if we should clear accumulated snow
	// Clear if any column has accumulated more than 50% of screen height
	// (ground level less than 50% means more than 50% is filled)
	shouldClear := false
	for _, level := range s.groundLevel {
		if level < h/2 {
			shouldClear = true
			break
		}
	}

	if shouldClear {
		// Clear all accumulated snow
		for i := range s.groundLevel {
			s.groundLevel[i] = h - 1
		}
	}

	// Spawn new snowflakes
	for len(s.snowflakes) < s.maxSnowflakes && rand.Float64() < 0.3 {
		// Each snowflake has its own wind component (individual variation)
		// plus the global wind effect
		// Individual variation is proportional to wind strength
		individualWind := (rand.Float64() - 0.5) * s.windStrength * 0.375 // Small individual variation (about 37.5% of baseline)
		totalWind := s.globalWind + individualWind

		s.snowflakes = append(s.snowflakes, Snowflake{
			x:      float64(rand.Intn(w)),
			y:      0.0,
			speed:  0.5 + rand.Float64()*0.5, // Speed between 0.5 and 1.0
			windX:  totalWind,
			active: true,
		})
	}

	// Update falling snowflakes
	for i := range s.snowflakes {
		if !s.snowflakes[i].active {
			continue
		}

		// Move snowflake down
		s.snowflakes[i].y += s.snowflakes[i].speed
		if s.snowflakes[i].y < 0 {
			s.snowflakes[i].y = 0
		}

		// Apply wind effect (horizontal movement)
		// Wind effect is stronger at higher altitudes (more realistic)
		altitudeFactor := 1.0 - (s.snowflakes[i].y / float64(h)) // Stronger at top
		s.snowflakes[i].x += s.snowflakes[i].windX * altitudeFactor

		// Wrap around screen edges horizontally
		if s.snowflakes[i].x < 0 {
			s.snowflakes[i].x += float64(w)
		} else if s.snowflakes[i].x >= float64(w) {
			s.snowflakes[i].x -= float64(w)
		}

		// Check if snowflake has reached the ground (or accumulated snow)
		xPos := int(s.snowflakes[i].x)
		if xPos < 0 {
			xPos = 0
		}
		if xPos >= w {
			xPos = w - 1
		}
		groundY := float64(s.groundLevel[xPos])
		if s.snowflakes[i].y >= groundY {
			// Snowflake has landed, accumulate it
			// Raise the ground level for this column (decrement Y to move up)
			if s.groundLevel[xPos] > 0 {
				s.groundLevel[xPos]--
			}
			// Remove this snowflake
			s.snowflakes[i].active = false
		}
	}

	// Remove inactive snowflakes
	activeSnowflakes := make([]Snowflake, 0)
	for _, flake := range s.snowflakes {
		if flake.active {
			activeSnowflakes = append(activeSnowflakes, flake)
		}
	}
	s.snowflakes = activeSnowflakes
}

func (s *snowScene) draw(screen tcell.Screen) {
	w, h := s.w, s.h

	snowStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorWhite, s.grayscale)).Background(tcell.ColorBlack)
	accumStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorWhite, s.grayscale)).Background(tcell.ColorBlack)

	// Draw accumulated snow (solid block from bottom up to ground level)
	for x := 0; x < w && x < len(s.groundLevel); x++ {
		groundY := s.groundLevel[x]
		// Draw solid block from bottom (h-1) up to ground level
		for y := h - 1; y >= groundY && y >= 0; y-- {
			screen.SetContent(x, y, '█', nil, accumStyle)
		}
	}

	// Draw falling snowflakes
	snowflakeChars := []rune{'*', '.', '+', '·'}
	for _, flake := range s.snowflakes {
		if flake.active {
			xPos := int(flake.x)
			if xPos >= 0 && xPos < w {
				yPos := int(flake.y)
				if yPos >= 0 && yPos < h {
					// Only draw if not in accumulated snow area
					if yPos < s.groundLevel[xPos] {
						char := snowflakeChars[xPos%len(snowflakeChars)]
						screen.SetContent(xPos, yPos, char, nil, snowStyle)
					}
				}
			}
		}
	}
}
