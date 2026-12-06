package main

import (
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

// scene is a self-contained animation that can be stepped and drawn by an
// external loop. Modes built on scenes can be composed (e.g. weather mode
// swaps between them) without each one owning its own event loop.
type scene interface {
	resize(w, h int)
	update()
	draw(screen tcell.Screen)
}

// runSceneLoop drives a single scene until the user exits or cycles modes.
// Returns true if the user pressed space to cycle to the next mode.
func runSceneLoop(screen tcell.Screen, sigChan chan os.Signal, interactive bool, tick time.Duration, sc scene) bool {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()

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
				sc.resize(screen.Size())
				screen.Sync()
			case *tcell.EventKey:
				if quit, cycle := handleModeKey(ev, interactive); quit || cycle {
					return cycle
				}
			}
		case <-ticker.C:
			sc.update()
			screen.Clear()
			sc.draw(screen)
			screen.Show()
		}
	}
}

// handleModeKey applies the standard key behaviour: Esc/Ctrl-C quit, space
// cycles, and any other key quits unless interactive.
func handleModeKey(ev *tcell.EventKey, interactive bool) (quit bool, cycle bool) {
	if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyCtrlC {
		return true, false
	}
	if ev.Rune() == ' ' {
		return false, true
	}
	if !interactive {
		return true, false
	}
	return false, false
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
