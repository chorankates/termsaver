# termsaver

a terminal screensaver with multiple visualizations

## modes

| name | description | screenshot |
|---|---|---|
| `life` | Conway's Game of Life on a terminal-sized grid with hard edges, one cell per character. restarts once the board settles | ![life](screenshots/life.png) |
| `lightning` | drifting storm clouds with rain and branching lightning | ![lightning](screenshots/lightning.png) |
| `matrix` | classic falling characters effect with katakana, hiragana, and alphanumeric characters | ![matrix](screenshots/matrix.png) |
| `mountains` | topographic map of a randomly generated fractal mountain range, contours traced from the summits down, then flooded and redrawn | ![mountains](screenshots/mountains.png) |
| `nyancat` | animated rainbow-trailing cat flying through space | ![nyancat](screenshots/nyancat.png) |
| `random` | randomly selects one of the available modes | |
| `snowflakes` | falling snow that accumulates at the bottom and clears periodically | ![snowflakes](screenshots/snowflakes.png) |
| `waterripple` | water drop rippling outwards from the center of the terminal | ![waterripple](screenshots/waterripple.png) |
| `weather` | **default.** shows the current weather at `-location` (or `TERMSAVER_LOCATION`): sunny (or a moon in its current phase after sunset), cloudy, rain, snow, thunderstorm, windy. falls back to `random` if no location is set | ![weather](screenshots/weather.png) |

press `space` to cycle to the next mode; any other key exits.

regenerate the screenshots with `make screenshots` (or `make screenshots MODE=life` for just one); needs `rsvg-convert` or `inkscape`. new modes are captured automatically, but need adding to the table above by hand.

## usage

```bash
./termsaver -mode matrix   # Matrix rain effect
./termsaver -mode nyancat  # Flying rainbow cat
./termsaver -mode snowflakes    # Falling snow that accumulates and clears periodically
./termsaver -mode waterripple   # Water drop rippling outwards from the center
./termsaver -mode lightning     # Storm clouds, rain and lightning
./termsaver -mode mountains     # Fractal mountain ranges drawn as topographic maps
./termsaver -mode life          # Conway's Game of Life from a random starting position
./termsaver -mode random        # Randomly selects one of the available modes

# weather (the default mode) — uses Open-Meteo, no API key needed
./termsaver -location "Seattle, WA"          # city name
./termsaver -location 98101                  # or postal code
TERMSAVER_LOCATION=98101 ./termsaver         # or environment variable
./termsaver -location 98101 -weather-refresh 30m   # re-check interval (default 15m)
./termsaver -weather-condition thunderstorm  # preview a condition without querying

# life options
./termsaver -mode life -life-pattern glider-gun   # random (default), glider, spaceship, glider-gun, pulsar,
                                                  # pentadecathlon, r-pentomino, acorn, diehard
./termsaver -mode life -life-inverted             # black cells on a white background
./termsaver -mode life -life-highlight=false      # don't color cells that were just born or died light gray
```
