package main

import (
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

// modeOptions holds the flag values that individual modes care about.
type modeOptions struct {
	interactive      bool
	grayscale        bool
	windChangeTime   float64
	windStrength     float64
	snakeSize        int
	snakeScale       int
	weatherLocation  string
	weatherRefresh   time.Duration
	weatherCondition string
	lifePattern      string
	lifeInverted     bool
	lifeHighlight    bool
}

// mode is a named visualization. run returns true if the user pressed space to
// cycle to the next mode, false to exit.
type mode struct {
	name string
	run  func(screen tcell.Screen, sigChan chan os.Signal) bool
}

// allModes returns every available mode in cycling order. It is the single
// registry of modes: anything added here can be selected with -mode, is cycled
// through with space, and is captured by `make screenshots`.
func allModes(o modeOptions) []mode {
	modes := []mode{
		{"matrix", func(s tcell.Screen, sig chan os.Signal) bool {
			return runMatrixRain(s, sig, o.interactive, o.grayscale)
		}},
		{"nyancat", func(s tcell.Screen, sig chan os.Signal) bool {
			return runNyancat(s, sig, o.interactive, o.grayscale)
		}},
		{"snake", func(s tcell.Screen, sig chan os.Signal) bool {
			return runSnake(s, sig, o.interactive, o.grayscale, o.snakeSize, o.snakeScale)
		}},
		{"missiledefender", func(s tcell.Screen, sig chan os.Signal) bool {
			return runMissileDefender(s, sig, o.interactive, o.grayscale)
		}},
		{"spectrograph", func(s tcell.Screen, sig chan os.Signal) bool {
			return runSpectrograph(s, sig, o.interactive, o.grayscale)
		}},
		{"snowflakes", func(s tcell.Screen, sig chan os.Signal) bool {
			return runSnowflakes(s, sig, o.interactive, o.grayscale, o.windChangeTime, o.windStrength)
		}},
		{"waterripple", func(s tcell.Screen, sig chan os.Signal) bool {
			return runWaterRipple(s, sig, o.interactive, o.grayscale)
		}},
		{"lightning", func(s tcell.Screen, sig chan os.Signal) bool {
			return runLightning(s, sig, o.interactive, o.grayscale)
		}},
		{"mountains", func(s tcell.Screen, sig chan os.Signal) bool {
			return runMountains(s, sig, o.interactive, o.grayscale)
		}},
		{"life", func(s tcell.Screen, sig chan os.Signal) bool {
			return runLife(s, sig, o.interactive, o.lifePattern, o.lifeInverted, o.lifeHighlight)
		}},
	}
	// Weather needs a location, so only include it when one is configured
	if o.weatherLocation != "" || o.weatherCondition != "" {
		modes = append(modes, mode{"weather", func(s tcell.Screen, sig chan os.Signal) bool {
			return runWeather(s, sig, o.interactive, o.grayscale, o.weatherLocation, o.weatherRefresh, o.weatherCondition)
		}})
	}
	return modes
}
