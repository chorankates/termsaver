package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

const (
	shotCols, shotRows = 100, 30
	// Cell size in pixels, matching the proportions of DejaVu Sans Mono/Menlo
	// so box-drawing and block characters line up
	shotCellW, shotCellH = 10, 19
	shotFontSize         = 16.6
	// Long enough for mountains to finish drawing its map
	shotDuration = 15 * time.Second
)

type shotCell struct {
	text   string // Empty for the second half of a wide character
	fg, bg int32
	bold   bool
}

// captureScreen is an in-memory screen that remembers the busiest frame shown,
// i.e. the one with the fewest blank cells, so that modes with brief or
// off-screen moments are caught at a good time without per-mode timing. Once
// the deadline passes it presses space, which makes the running mode return.
type captureScreen struct {
	tcell.SimulationScreen
	deadline time.Time
	pressed  bool
	best     []shotCell
	bestBusy int
}

func (c *captureScreen) Show() {
	c.SimulationScreen.Show()

	frame := make([]shotCell, shotCols*shotRows)
	busy := 0
	for y := 0; y < shotRows; y++ {
		for x := 0; x < shotCols; {
			r, comb, style, width := c.GetContent(x, y)
			fg, bg, attrs := style.Decompose()
			if attrs&tcell.AttrReverse != 0 {
				fg, bg = bg, fg
			}
			cell := shotCell{text: string(append([]rune{r}, comb...)), fg: fg.Hex(), bg: bg.Hex(), bold: attrs&tcell.AttrBold != 0}
			if cell.fg < 0 { // Terminal default
				cell.fg = 0xc0c0c0
			}
			if cell.bg < 0 {
				cell.bg = 0
			}
			if strings.TrimSpace(cell.text) != "" || cell.bg != 0 {
				busy++
			}
			frame[y*shotCols+x] = cell
			if width < 1 {
				width = 1
			}
			x += width
		}
	}
	if busy > 0 && busy >= c.bestBusy {
		c.best, c.bestBusy = frame, busy
	}

	if !c.pressed && time.Now().After(c.deadline) {
		c.pressed = true
		c.InjectKey(tcell.KeyRune, ' ', tcell.ModNone)
	}
}

func shotSVG(cells []shotCell) string {
	var b strings.Builder
	w, h := shotCols*shotCellW, shotRows*shotCellH
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges" `+
		`font-family="DejaVu Sans Mono, Menlo, Consolas, monospace" font-size="%gpx"><rect width="%d" height="%d" fill="#000000"/>`,
		w, h, w, h, shotFontSize, w, h)
	// Backgrounds first so they can't cover glyphs that overhang their cell
	for i, c := range cells {
		if c.bg != 0 {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#%06x"/>`,
				i%shotCols*shotCellW, i/shotCols*shotCellH, shotCellW, shotCellH, c.bg)
		}
	}
	for i, c := range cells {
		if strings.TrimSpace(c.text) == "" {
			continue
		}
		weight := ""
		if c.bold {
			weight = ` font-weight="bold"`
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#%06x"%s>%s</text>`,
			i%shotCols*shotCellW, i/shotCols*shotCellH+shotCellH-4, c.fg, weight, html.EscapeString(c.text))
	}
	b.WriteString("</svg>")
	return b.String()
}

// rasterize converts an SVG to a PNG with whichever converter is installed.
func rasterize(svg, png string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if p, err := exec.LookPath("rsvg-convert"); err == nil {
		cmd = exec.CommandContext(ctx, p, "-o", png, svg)
	} else if p, err := exec.LookPath("inkscape"); err == nil {
		cmd = exec.CommandContext(ctx, p, "--export-type=png", "--export-filename="+png, svg)
	} else {
		return errors.New("rsvg-convert (librsvg) or inkscape is required")
	}
	// Neither needs a display, but Inkscape connects to one if it's set and
	// hangs if that display is unresponsive (e.g. a stale SSH or tmux session)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "DISPLAY=") && !strings.HasPrefix(kv, "WAYLAND_DISPLAY=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", cmd.Path, err, msg)
	}
	// Inkscape can exit successfully without having written anything
	_, err := os.Stat(png)
	return err
}

// TestScreenshots writes <mode>.png for every mode to SCREENSHOT_DIR. It isn't
// really a test, so it only runs through `make screenshots`.
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("SCREENSHOT_DIR not set; use `make screenshots`")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	// All modes share one screen, as they do when cycling in the real app
	screen := &captureScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(shotCols, shotRows)

	// Flag defaults, plus a forced condition so weather needs no network
	modes := allModes(modeOptions{
		windChangeTime:   3.0,
		windStrength:     0.8,
		snakeScale:       2,
		weatherRefresh:   15 * time.Minute,
		weatherCondition: string(condSunny),
		lifePattern:      lifeRandom,
		lifeHighlight:    true,
	})
	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			screen.Clear()
			screen.best, screen.bestBusy, screen.pressed = nil, 0, false
			screen.deadline = time.Now().Add(shotDuration)
			m.run(screen, make(chan os.Signal))
			if screen.best == nil {
				t.Fatal("mode never drew anything")
			}

			svg := filepath.Join(t.TempDir(), m.name+".svg")
			if err := os.WriteFile(svg, []byte(shotSVG(screen.best)), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, m.name+".png")
			if err := os.Remove(out); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := rasterize(svg, out); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s", out)
		})
	}
}
