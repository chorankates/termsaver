package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
)

func main() {
	var mode = flag.String("mode", "weather", "Visualization mode: matrix, nyancat, snake, missiledefender, spectrograph, snowflakes, waterripple, lightning, mountains, life, weather, or random (weather falls back to random when no location is set)")
	var interactive = flag.Bool("interactive", false, "Enable interactive mode (for snake: use arrow keys to play)")
	var grayscale = flag.Bool("grayscale", false, "Use grayscale colors instead of colors")
	var windChangeTime = flag.Float64("wind-change-time", 3.0, "Time in seconds between wind direction changes (snowflakes mode)")
	var windStrength = flag.Float64("wind-strength", 0.8, "Baseline wind strength (-1.0 to 1.0, snowflakes mode)")
	var snakeSize = flag.Int("snake-size", 0, "Snake game grid size (0 = auto based on terminal, max 50)")
	var snakeScale = flag.Int("snake-scale", 2, "Snake cell scale factor (1-4, affects how large each cell appears)")
	var location = flag.String("location", "", "City name or postal code for weather mode, e.g. \"Seattle, WA\" or 98101 (or set TERMSAVER_LOCATION)")
	var weatherRefresh = flag.Duration("weather-refresh", 15*time.Minute, "How often weather mode re-checks conditions")
	var weatherCondition = flag.String("weather-condition", "", "Force a weather condition instead of querying: sunny, clear-night, cloudy, rain, snow, thunderstorm, windy")
	var lifePatternName = flag.String("life-pattern", lifeRandom, "Starting position for life mode: "+strings.Join(lifePatternNames(), ", "))
	var lifeInverted = flag.Bool("life-inverted", false, "Black cells on a white background instead of white on black (life mode)")
	var lifeHighlight = flag.Bool("life-highlight", true, "Color cells that were born or died this generation light gray (life mode, disable with -life-highlight=false)")
	flag.Parse()

	if !validLifePattern(*lifePatternName) {
		fmt.Fprintf(os.Stderr, "Unknown life pattern: %s. Use one of: %s\n", *lifePatternName, strings.Join(lifePatternNames(), ", "))
		os.Exit(1)
	}

	weatherLocation := resolveWeatherLocation(*location)
	if *weatherCondition != "" && !validWeatherCondition(*weatherCondition) {
		fmt.Fprintf(os.Stderr, "Unknown weather condition: %s. Use: sunny, clear-night, cloudy, rain, snow, thunderstorm, or windy\n", *weatherCondition)
		os.Exit(1)
	}
	weatherAvailable := weatherLocation != "" || *weatherCondition != ""
	modeExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "mode" {
			modeExplicit = true
		}
	})
	if *mode == "weather" && !weatherAvailable && !modeExplicit {
		// Weather is the default, but without a location there's nothing to
		// query; fall back to random rather than failing a bare invocation.
		*mode = "random"
	}
	if *mode == "weather" && !weatherAvailable {
		fmt.Fprintln(os.Stderr, "weather mode needs a location: pass -location \"City\" (or a postal code), or set TERMSAVER_LOCATION")
		os.Exit(1)
	}
	if *weatherRefresh < time.Minute {
		*weatherRefresh = time.Minute
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating screen: %v\n", err)
		os.Exit(1)
	}

	if err := screen.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing screen: %v\n", err)
		os.Exit(1)
	}
	defer screen.Fini()

	// Handle interrupt signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// All available modes for cycling
	allModes := []string{"matrix", "nyancat", "snake", "missiledefender", "spectrograph", "snowflakes", "waterripple", "lightning", "mountains", "life"}
	// Weather needs a location, so only include it when one is configured
	if weatherAvailable {
		allModes = append(allModes, "weather")
	}

	// Handle random mode selection
	selectedMode := *mode
	modeIndex := 0
	if selectedMode == "random" {
		rand.Seed(time.Now().UnixNano())
		modeIndex = rand.Intn(len(allModes))
		selectedMode = allModes[modeIndex]
	} else {
		// Find the index of the selected mode
		for i, m := range allModes {
			if m == selectedMode {
				modeIndex = i
				break
			}
		}
	}

	// Start the selected visualization, cycling on space press
	for {
		var cycleToNext bool

		switch selectedMode {
		case "matrix":
			cycleToNext = runMatrixRain(screen, sigChan, *interactive, *grayscale)
		case "nyancat":
			cycleToNext = runNyancat(screen, sigChan, *interactive, *grayscale)
		case "snake":
			cycleToNext = runSnake(screen, sigChan, *interactive, *grayscale, *snakeSize, *snakeScale)
		case "missiledefender":
			cycleToNext = runMissileDefender(screen, sigChan, *interactive, *grayscale)
		case "spectrograph":
			cycleToNext = runSpectrograph(screen, sigChan, *interactive, *grayscale)
		case "snowflakes":
			cycleToNext = runSnowflakes(screen, sigChan, *interactive, *grayscale, *windChangeTime, *windStrength)
		case "waterripple":
			cycleToNext = runWaterRipple(screen, sigChan, *interactive, *grayscale)
		case "lightning":
			cycleToNext = runLightning(screen, sigChan, *interactive, *grayscale)
		case "mountains":
			cycleToNext = runMountains(screen, sigChan, *interactive, *grayscale)
		case "life":
			cycleToNext = runLife(screen, sigChan, *interactive, *lifePatternName, *lifeInverted, *lifeHighlight)
		case "weather":
			cycleToNext = runWeather(screen, sigChan, *interactive, *grayscale, weatherLocation, *weatherRefresh, *weatherCondition)
		default:
			screen.Fini()
			fmt.Fprintf(os.Stderr, "Unknown mode: %s. Use: matrix, nyancat, snake, missiledefender, spectrograph, snowflakes, waterripple, lightning, mountains, life, weather, or random\n", *mode)
			os.Exit(1)
		}

		if !cycleToNext {
			break
		}

		// Cycle to next mode
		modeIndex = (modeIndex + 1) % len(allModes)
		selectedMode = allModes[modeIndex]
		screen.Clear()
	}
}

// toGrayscale converts a color to grayscale if grayscale mode is enabled
func toGrayscale(color tcell.Color, grayscale bool) tcell.Color {
	if !grayscale {
		return color
	}
	
	// Map colors to grayscale equivalents based on typical brightness
	switch color {
	case tcell.ColorWhite:
		return tcell.ColorWhite
	case tcell.ColorBlack:
		return tcell.ColorBlack
	case tcell.ColorYellow, tcell.ColorLime, tcell.ColorOrange:
		return tcell.ColorWhite
	case tcell.ColorGreen, tcell.ColorBlue, tcell.ColorRed, tcell.ColorPurple,
		 tcell.ColorAqua, tcell.ColorFuchsia, tcell.ColorPink:
		return tcell.ColorGray
	case tcell.ColorDarkGray:
		return tcell.ColorDarkGray
	default:
		// For any other colors, use a default gray
		return tcell.ColorGray
	}
}

