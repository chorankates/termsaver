package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestClassifyWeather(t *testing.T) {
	cases := []struct {
		code       int
		wind, gust float64
		want       weatherCondition
	}{
		{0, 5, 10, condSunny},
		{1, 5, 10, condSunny},
		{2, 5, 10, condCloudy},
		{3, 5, 10, condCloudy},
		{45, 5, 10, condCloudy},
		{61, 5, 10, condRain},
		{81, 40, 60, condRain}, // precipitation beats wind
		{73, 5, 10, condSnow},
		{86, 5, 10, condSnow},
		{95, 5, 10, condThunderstorm},
		{99, 5, 10, condThunderstorm},
		{0, 35, 40, condWindy},
		{3, 10, 55, condWindy},
	}
	for _, c := range cases {
		if got := classifyWeather(c.code, c.wind, c.gust); got != c.want {
			t.Errorf("classifyWeather(%d, %v, %v) = %s, want %s", c.code, c.wind, c.gust, got, c.want)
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
