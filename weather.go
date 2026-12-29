package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Weather mode: query Open-Meteo (free, no API key) for current conditions
// at a user-supplied location and render a matching scene.

type weatherCondition string

const (
	condSunny        weatherCondition = "sunny"
	condClearNight   weatherCondition = "clear-night"
	condCloudy       weatherCondition = "cloudy"
	condRain         weatherCondition = "rain"
	condSnow         weatherCondition = "snow"
	condThunderstorm weatherCondition = "thunderstorm"
	condWindy        weatherCondition = "windy"
)

var weatherConditions = []weatherCondition{condSunny, condClearNight, condCloudy, condRain, condSnow, condThunderstorm, condWindy}

// Wind (km/h) at which a clear or cloudy day is shown as windy instead.
const (
	windyThresholdKmh = 30.0
	gustyThresholdKmh = 50.0
)

type weatherReport struct {
	condition weatherCondition
	place     string
	tempC     float64
	windKmh   float64
	windDir   float64 // Degrees the wind is coming FROM (meteorological)
	err       error
}

type geoLocation struct {
	name      string
	latitude  float64
	longitude float64
}

var weatherHTTP = &http.Client{Timeout: 10 * time.Second}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := weatherHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", req.URL.Host, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// geocode resolves a city name or postal code ("Seattle", "Seattle, WA",
// "98101") to coordinates via the Open-Meteo geocoding API.
func geocode(ctx context.Context, query string) (geoLocation, error) {
	var res struct {
		Results []struct {
			Name        string  `json:"name"`
			Admin1      string  `json:"admin1"`
			CountryCode string  `json:"country_code"`
			Latitude    float64 `json:"latitude"`
			Longitude   float64 `json:"longitude"`
		} `json:"results"`
	}
	u := "https://geocoding-api.open-meteo.com/v1/search?count=1&format=json&name=" + url.QueryEscape(query)
	if err := getJSON(ctx, u, &res); err != nil {
		return geoLocation{}, fmt.Errorf("geocoding %q: %w", query, err)
	}
	if len(res.Results) == 0 {
		return geoLocation{}, fmt.Errorf("location %q not found", query)
	}
	r := res.Results[0]
	name := r.Name
	if r.Admin1 != "" {
		name += ", " + r.Admin1
	}
	return geoLocation{name: name, latitude: r.Latitude, longitude: r.Longitude}, nil
}

func fetchCurrentWeather(ctx context.Context, loc geoLocation) weatherReport {
	var res struct {
		Current struct {
			Temperature float64 `json:"temperature_2m"`
			WeatherCode int     `json:"weather_code"`
			WindSpeed   float64 `json:"wind_speed_10m"`
			WindGusts   float64 `json:"wind_gusts_10m"`
			WindDir     float64 `json:"wind_direction_10m"`
			IsDay       int     `json:"is_day"`
		} `json:"current"`
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m,is_day",
		loc.latitude, loc.longitude)
	if err := getJSON(ctx, u, &res); err != nil {
		return weatherReport{place: loc.name, err: fmt.Errorf("fetching weather: %w", err)}
	}
	c := res.Current
	return weatherReport{
		condition: classifyWeather(c.WeatherCode, c.WindSpeed, c.WindGusts, c.IsDay == 1),
		place:     loc.name,
		tempC:     c.Temperature,
		windKmh:   c.WindSpeed,
		windDir:   c.WindDir,
	}
}

// classifyWeather maps a WMO weather code (plus wind) to a general condition.
// Precipitation always wins; strong wind turns clear/cloudy days into windy.
// A clear sky after sunset is clear-night (moon) rather than sunny.
func classifyWeather(code int, windKmh, gustKmh float64, isDay bool) weatherCondition {
	var cond weatherCondition
	switch {
	case code <= 1: // Clear, mainly clear
		cond = condSunny
		if !isDay {
			cond = condClearNight
		}
	case code <= 48: // Partly cloudy, overcast, fog
		cond = condCloudy
	case code >= 95: // Thunderstorm (with or without hail)
		return condThunderstorm
	case (code >= 71 && code <= 77) || code == 85 || code == 86: // Snow, snow grains, snow showers
		return condSnow
	case code >= 51: // Drizzle, rain, freezing rain, rain showers
		return condRain
	default:
		cond = condCloudy
	}
	if windKmh >= windyThresholdKmh || gustKmh >= gustyThresholdKmh {
		return condWindy
	}
	return cond
}

// windDrift converts a meteorological wind direction (where the wind comes
// from) into a horizontal sign: +1 if blowing toward the east (right).
func windDrift(dirFrom float64) float64 {
	x := -math.Sin(dirFrom * math.Pi / 180)
	if x < 0 {
		return -1
	}
	return 1
}

func sceneForWeather(r weatherReport, w, h int, grayscale bool) scene {
	// Rain slant and snow drift scale with the real wind speed
	windFrac := clampF(r.windKmh/50, 0, 1)
	switch r.condition {
	case condSunny:
		return newSunScene(w, h, grayscale)
	case condClearNight:
		return newMoonScene(w, h, grayscale)
	case condRain:
		return newStormScene(w, h, grayscale, stormOptions{rain: true, maxClouds: 5, wind: windDrift(r.windDir) * windFrac * 0.8})
	case condThunderstorm:
		return newStormScene(w, h, grayscale, stormOptions{rain: true, lightning: true, wind: windDrift(r.windDir) * windFrac * 0.8})
	case condSnow:
		return newSnowScene(w, h, grayscale, 3.0, clampF(r.windKmh/40, 0.2, 1.0))
	case condWindy:
		return newWindScene(w, h, grayscale, windDrift(r.windDir))
	default: // cloudy
		return newStormScene(w, h, grayscale, stormOptions{maxClouds: 5})
	}
}

// weatherPoller resolves the location once, then fetches the current weather
// every refresh interval (retrying after a minute on errors) until ctx ends.
func weatherPoller(ctx context.Context, location string, refresh time.Duration, out chan<- weatherReport) {
	send := func(r weatherReport) {
		select {
		case out <- r:
		case <-ctx.Done():
		}
	}
	wait := func(d time.Duration) bool {
		select {
		case <-time.After(d):
			return true
		case <-ctx.Done():
			return false
		}
	}

	var loc geoLocation
	for {
		var err error
		loc, err = geocode(ctx, location)
		if err == nil {
			break
		}
		send(weatherReport{place: location, err: err})
		if !wait(time.Minute) {
			return
		}
	}

	for {
		r := fetchCurrentWeather(ctx, loc)
		send(r)
		next := refresh
		if r.err != nil {
			next = time.Minute
		}
		if !wait(next) {
			return
		}
	}
}

func runWeather(screen tcell.Screen, sigChan chan os.Signal, interactive bool, grayscale bool, location string, refresh time.Duration, forced string) bool {
	w, h := screen.Size()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reports := make(chan weatherReport, 1)
	if forced != "" {
		reports <- weatherReport{condition: weatherCondition(forced), place: "forced"}
	} else {
		go weatherPoller(ctx, location, refresh, reports)
	}

	// Show clouds while the first request is in flight
	current := condCloudy
	sc := sceneForWeather(weatherReport{condition: current}, w, h, grayscale)
	info := "fetching weather for " + location + "…"
	lastGood := "" // Last successful info line, kept on screen if a later fetch fails

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	eventChan := screenEvents(screen)

	for {
		select {
		case <-sigChan:
			return false
		case event := <-eventChan:
			switch ev := event.(type) {
			case *tcell.EventResize:
				w, h = screen.Size()
				sc.resize(w, h)
				screen.Sync()
			case *tcell.EventKey:
				if quit, cycle := handleModeKey(ev, interactive); quit || cycle {
					return cycle
				}
			}
		case r := <-reports:
			if r.err != nil {
				if lastGood != "" {
					info = lastGood + " · update failed, retrying"
				} else {
					info = "weather: " + r.err.Error() + " (retrying)"
				}
			} else {
				cond := string(r.condition)
				if r.condition == condClearNight {
					cond = "clear night, " + moonPhaseName(moonPhase(time.Now()))
				}
				info = fmt.Sprintf("%s · %s · %.0f°F/%.0f°C · wind %.0f km/h",
					r.place, cond, r.tempC*9/5+32, r.tempC, r.windKmh)
				if forced != "" {
					info = "weather: " + string(r.condition) + " (forced)"
				}
				lastGood = info
				// Only swap scenes on a change, so e.g. accumulated snow isn't reset
				if r.condition != current {
					current = r.condition
					sc = sceneForWeather(r, w, h, grayscale)
				}
			}
		case <-ticker.C:
			sc.update()
			screen.Clear()
			sc.draw(screen)
			drawInfoLine(screen, info, w, h)
			screen.Show()
		}
	}
}

func drawInfoLine(screen tcell.Screen, text string, w, h int) {
	if h < 1 {
		return
	}
	style := tcell.StyleDefault.Foreground(tcell.ColorWhite).Background(tcell.ColorBlack)
	x := 1
	for _, r := range " " + text + " " {
		if x >= w {
			break
		}
		screen.SetContent(x, 0, r, nil, style)
		x++
	}
}

// resolveWeatherLocation returns the location from the flag, falling back to
// the TERMSAVER_LOCATION environment variable.
func resolveWeatherLocation(flagValue string) string {
	if v := strings.TrimSpace(flagValue); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("TERMSAVER_LOCATION"))
}

func validWeatherCondition(c string) bool {
	for _, wc := range weatherConditions {
		if string(wc) == c {
			return true
		}
	}
	return false
}
