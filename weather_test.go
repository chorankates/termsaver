package main

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestClassifyWeather(t *testing.T) {
	cases := []struct {
		code       int
		wind, gust float64
		day        bool
		want       weatherCondition
	}{
		{0, 5, 10, true, condSunny},
		{1, 5, 10, true, condSunny},
		{0, 5, 10, false, condClearNight},
		{1, 5, 10, false, condClearNight},
		{2, 5, 10, true, condCloudy},
		{3, 5, 10, false, condCloudy},
		{45, 5, 10, true, condCloudy},
		{61, 5, 10, true, condRain},
		{81, 40, 60, true, condRain}, // precipitation beats wind
		{73, 5, 10, true, condSnow},
		{86, 5, 10, true, condSnow},
		{95, 5, 10, true, condThunderstorm},
		{99, 5, 10, false, condThunderstorm},
		{0, 35, 40, true, condWindy},
		{0, 35, 40, false, condWindy},
		{3, 10, 55, true, condWindy},
	}
	for _, c := range cases {
		if got := classifyWeather(c.code, c.wind, c.gust, c.day); got != c.want {
			t.Errorf("classifyWeather(%d, %v, %v, %v) = %s, want %s", c.code, c.wind, c.gust, c.day, got, c.want)
		}
	}
}

func TestMoonPhase(t *testing.T) {
	cases := []struct {
		date string
		want string
	}{
		{"2024-04-08T18:00:00Z", "new moon"},  // Total solar eclipse
		{"2025-03-14T06:58:00Z", "full moon"}, // Total lunar eclipse
		{"2024-01-18T03:53:00Z", "first quarter"},
	}
	for _, c := range cases {
		tm, err := time.Parse(time.RFC3339, c.date)
		if err != nil {
			t.Fatal(err)
		}
		if got := moonPhaseName(moonPhase(tm)); got != c.want {
			t.Errorf("moonPhaseName at %s = %s, want %s", c.date, got, c.want)
		}
	}
}

// Step every weather scene through many frames, at several sizes and
// across a resize, to catch out-of-range panics.
func TestScenesRun(t *testing.T) {
	sizes := [][2]int{{200, 60}, {80, 24}, {20, 6}, {3, 2}, {1, 1}}
	for _, cond := range weatherConditions {
		for _, sz := range sizes {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			screen.SetSize(sz[0], sz[1])
			sc := sceneForWeather(weatherReport{condition: cond, windKmh: 30, windDir: 270}, sz[0], sz[1], false)
			for i := 0; i < 600; i++ {
				if i == 300 {
					screen.SetSize(sz[1]+10, sz[0]/2+1)
					sc.resize(screen.Size())
				}
				sc.update()
				screen.Clear()
				sc.draw(screen)
			}
			screen.Fini()
		}
	}
}
