package main

import (
	"math"
	"math/rand"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"
)

type Cloud struct {
	x      float64 // X position (center)
	y      float64 // Y position (top of cloud)
	width  int     // Base cloud width
	height int     // Cloud height (number of layers)
	speed  float64 // Horizontal movement speed
	active bool
	layers []CloudLayer // Stacked rectangles
}

type CloudLayer struct {
	width  int // Width of this layer
	offset int // Horizontal offset from cloud center
}

type Lightning struct {
	x        float64 // X position
	y        float64 // Y position (start)
	age      float64 // Age in frames
	active   bool
	branches []LightningBranch
	cloudIdx int // Index of cloud this lightning came from (-1 if none)
}

type LightningBranch struct {
	startX       float64
	startY       float64
	endX         float64
	endY         float64
	age          float64
	progress     float64 // 0.0 to 1.0, how much of this branch has been drawn
	parentIdx    int     // Index of parent branch (-1 for main branch segments)
	segmentOrder int     // Order in the main path (0 = first, increases down)
}

type RainDrop struct {
	x      float64
	y      float64
	speed  float64 // Rows per tick
	splash int     // >0 while showing a splash at the bottom (ticks remaining)
}

// stormOptions controls which elements of the storm scene are rendered.
// lightning mode uses all of them; weather mode turns pieces off for
// rain (no lightning) and cloudy (no lightning, no rain).
type stormOptions struct {
	lightning bool
	rain      bool
	wind      float64 // -1.0 to 1.0, horizontal slant of rain (negative = left)
	maxClouds int
}

type stormScene struct {
	w, h      int
	grayscale bool
	opts      stormOptions

	clouds        []Cloud
	lightnings    []Lightning
	drops         []RainDrop
	maxLightnings int

	lastCloudSpawn     time.Time
	cloudSpawnInterval time.Duration
	lastLightningTime  time.Time
	lightningInterval  time.Duration
}

func newStormScene(w, h int, grayscale bool, opts stormOptions) *stormScene {
	if opts.maxClouds <= 0 {
		opts.maxClouds = 3
	}
	opts.wind = clampF(opts.wind, -1, 1)
	return &stormScene{
		w:                  w,
		h:                  h,
		grayscale:          grayscale,
		opts:               opts,
		maxLightnings:      2,
		lastCloudSpawn:     time.Now().Add(-3000 * time.Millisecond), // Spawn first cloud immediately
		cloudSpawnInterval: 500 * time.Millisecond,
		lastLightningTime:  time.Now(),
		lightningInterval:  time.Duration(1500+rand.Intn(2000)) * time.Millisecond, // 1.5-3.5 seconds
	}
}

func runLightning(screen tcell.Screen, sigChan chan os.Signal, interactive bool, grayscale bool) bool {
	w, h := screen.Size()
	sc := newStormScene(w, h, grayscale, stormOptions{lightning: true, rain: true})
	return runSceneLoop(screen, sigChan, interactive, 100*time.Millisecond, sc)
}

func (s *stormScene) resize(w, h int) {
	s.w, s.h = w, h
	// Remove clouds that are out of bounds
	validClouds := make([]Cloud, 0)
	for _, cloud := range s.clouds {
		if cloud.x+float64(cloud.width) >= 0 && cloud.x < float64(w) && cloud.y < float64(h) {
			validClouds = append(validClouds, cloud)
		}
	}
	s.clouds = validClouds
	// Lightning indexes clouds and has precomputed geometry; just drop it
	s.lightnings = s.lightnings[:0]
	validDrops := s.drops[:0]
	for _, d := range s.drops {
		if d.x >= 0 && d.x < float64(w) && d.y < float64(h) {
			validDrops = append(validDrops, d)
		}
	}
	s.drops = validDrops
}

func (s *stormScene) update() {
	w, h := s.w, s.h

	// Spawn new clouds
	if len(s.clouds) < s.opts.maxClouds && time.Since(s.lastCloudSpawn) >= s.cloudSpawnInterval {
		// Spawn clouds at random heights in the upper portion of screen
		cloudY := float64(rand.Intn(max(1, h/4))) // Top quarter of screen
		cloudWidth := 30 + rand.Intn(40)          // 30-70 characters wide (much wider)
		cloudHeight := 4 + rand.Intn(4)           // 4-8 layers
		speed := 0.2 + rand.Float64()*0.3         // 0.2-0.5 speed (slower for bigger clouds)

		// Create stacked layers that increase in width (normal cloud orientation)
		layers := make([]CloudLayer, cloudHeight)
		for i := 0; i < cloudHeight; i++ {
			// Each layer is wider as we go down
			// Top layer (i=0) is narrowest, bottom layer is widest
			layerPercent := 0.5 + (float64(i) / float64(cloudHeight-1) * 0.5) // 50% to 100%
			if cloudHeight == 1 {
				layerPercent = 1.0
			}
			layerWidth := int(float64(cloudWidth) * layerPercent)
			if layerWidth < 5 {
				layerWidth = 5
			}
			// Center the layer
			offset := (cloudWidth - layerWidth) / 2
			layers[i] = CloudLayer{
				width:  layerWidth,
				offset: offset,
			}
		}

		// Spawn from left or right edge
		var startX float64
		if rand.Float64() < 0.5 {
			startX = -float64(cloudWidth) // Start off-screen left
		} else {
			startX = float64(w) // Start off-screen right
			speed = -speed      // Move left
		}

		s.clouds = append(s.clouds, Cloud{
			x:      startX,
			y:      cloudY,
			width:  cloudWidth,
			height: cloudHeight,
			speed:  speed,
			active: true,
			layers: layers,
		})
		s.lastCloudSpawn = time.Now()
		s.cloudSpawnInterval = time.Duration(2000+rand.Intn(3000)) * time.Millisecond
	}

	// Update clouds
	for i := range s.clouds {
		if s.clouds[i].active {
			s.clouds[i].x += s.clouds[i].speed
			// Deactivate clouds that have moved off-screen
			// Cloud x is the left edge, width extends to the right
			if s.clouds[i].x+float64(s.clouds[i].width) < 0 || s.clouds[i].x > float64(w) {
				s.clouds[i].active = false
			}
		}
	}

	// Remove inactive clouds
	activeClouds := make([]Cloud, 0)
	for _, cloud := range s.clouds {
		if cloud.active {
			activeClouds = append(activeClouds, cloud)
		}
	}
	// Lightning refers to clouds by index; if any cloud was removed, the
	// indexes shift, so drop the lightning tied to stale indexes.
	if len(activeClouds) != len(s.clouds) {
		s.lightnings = s.lightnings[:0]
	}
	s.clouds = activeClouds

	if s.opts.rain {
		s.updateRain()
	}

	if s.opts.lightning {
		s.updateLightning()
	}
}

func (s *stormScene) updateRain() {
	w, h := s.w, s.h

	// Spawn new drops across the full width; clouds are drawn over the top
	// so rain appears to fall out of them.
	spawn := w / 10
	if spawn < 1 {
		spawn = 1
	}
	for i := 0; i < spawn; i++ {
		// Spawn slightly off the upwind edge too so slanted rain covers the screen
		x := rand.Float64()*float64(w+20) - 10
		s.drops = append(s.drops, RainDrop{
			x:     x,
			y:     -rand.Float64() * 3,
			speed: 1.0 + rand.Float64()*1.0, // 1-2 rows per tick
		})
	}

	alive := s.drops[:0]
	for _, d := range s.drops {
		if d.splash > 0 {
			d.splash--
			if d.splash > 0 {
				alive = append(alive, d)
			}
			continue
		}
		d.y += d.speed
		d.x += s.opts.wind * d.speed
		if d.y >= float64(h-1) {
			d.y = float64(h - 1)
			d.splash = 2
		}
		if d.x < -10 || d.x > float64(w+10) {
			continue
		}
		alive = append(alive, d)
	}
	s.drops = alive
}

func (s *stormScene) updateLightning() {
	w, h := s.w, s.h

	// Spawn lightning from clouds (100% from clouds)
	if len(s.lightnings) < s.maxLightnings && time.Since(s.lastLightningTime) >= s.lightningInterval && len(s.clouds) > 0 {
		// Pick a random cloud
		cloudIdx := rand.Intn(len(s.clouds))
		cloud := s.clouds[cloudIdx]

		// Lightning emerges from bottom of cloud, random x within cloud width
		lightningX := cloud.x + float64(rand.Intn(cloud.width))
		lightningY := cloud.y + float64(cloud.height) // Bottom of cloud

		// Create lightning with more branches (fractal)
		branches := generateFractalLightning(lightningX, lightningY, w, h, 0)

		s.lightnings = append(s.lightnings, Lightning{
			x:        lightningX,
			y:        lightningY,
			age:      0.0,
			active:   true,
			branches: branches,
			cloudIdx: cloudIdx,
		})
		s.lastLightningTime = time.Now()
		s.lightningInterval = time.Duration(1500+rand.Intn(2000)) * time.Millisecond
	}

	// Update lightnings
	for i := range s.lightnings {
		if s.lightnings[i].active {
			s.lightnings[i].age += 1.0

			// Update branch progress - lightning travels down at ~15 units per frame
			lightningSpeed := 15.0
			for j := range s.lightnings[i].branches {
				branch := &s.lightnings[i].branches[j]

				// Calculate branch length
				dx := branch.endX - branch.startX
				dy := branch.endY - branch.startY
				branchLength := math.Sqrt(dx*dx + dy*dy)

				if branchLength > 0 {
					// Check if parent branch has reached this branch's start point
					canProgress := true
					if branch.parentIdx >= 0 && branch.parentIdx < len(s.lightnings[i].branches) {
						parent := s.lightnings[i].branches[branch.parentIdx]
						// Side branch can only start when parent has reached at least 0.8 progress
						// (allowing some overlap)
						if parent.progress < 0.8 {
							canProgress = false
						}
					}

					if canProgress && branch.progress < 1.0 {
						// Increment progress based on speed
						progressIncrement := lightningSpeed / branchLength
						branch.progress += progressIncrement
						if branch.progress > 1.0 {
							branch.progress = 1.0
						}
					}
				}
			}

			// Lightning flashes briefly (2-4 frames)
			if s.lightnings[i].age > 2.0+rand.Float64()*2.0 {
				s.lightnings[i].active = false
			}
		}
	}

	// Remove inactive lightnings
	activeLightnings := make([]Lightning, 0)
	for _, lightning := range s.lightnings {
		if lightning.active {
			activeLightnings = append(activeLightnings, lightning)
		}
	}
	s.lightnings = activeLightnings
}

func (s *stormScene) draw(screen tcell.Screen) {
	w, h := s.w, s.h
	grayscale := s.grayscale

	// Draw rain first so clouds and lightning sit on top of it
	if s.opts.rain {
		dropStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorSteelBlue, grayscale)).Background(tcell.ColorBlack)
		brightDropStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorLightBlue, grayscale)).Background(tcell.ColorBlack)
		dropChar := '|'
		if s.opts.wind > 0.25 {
			dropChar = '\\'
		} else if s.opts.wind < -0.25 {
			dropChar = '/'
		}
		for _, d := range s.drops {
			x, y := int(d.x), int(d.y)
			if x < 0 || x >= w || y < 0 || y >= h {
				continue
			}
			if d.splash > 0 {
				splashChar := '.'
				if d.splash == 2 {
					splashChar = 'o'
				}
				screen.SetContent(x, y, splashChar, nil, dropStyle)
				continue
			}
			style := dropStyle
			if d.speed > 1.6 {
				style = brightDropStyle
			}
			screen.SetContent(x, y, dropChar, nil, style)
		}
	}

	// Check which clouds have active lightning
	activeLightningClouds := make(map[int]bool)
	for _, lightning := range s.lightnings {
		if lightning.active && lightning.cloudIdx >= 0 && lightning.cloudIdx < len(s.clouds) {
			activeLightningClouds[lightning.cloudIdx] = true
		}
	}

	// Draw clouds
	cloudStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorGray, grayscale)).Background(tcell.ColorBlack)
	darkCloudStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorDarkGray, grayscale)).Background(tcell.ColorBlack)
	litCloudStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorWhite, grayscale)).Background(tcell.ColorBlack)
	litCloudMediumStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorLightYellow, grayscale)).Background(tcell.ColorBlack)
	cloudChars := []rune{'█', '▓', '▒'}

	for cloudIdx, cloud := range s.clouds {
		if !cloud.active {
			continue
		}

		cloudStartX := int(cloud.x)
		cloudStartY := int(cloud.y)
		isLit := activeLightningClouds[cloudIdx]

		// Draw cloud as stacked rectangles
		for layerIdx, layer := range cloud.layers {
			y := cloudStartY + layerIdx
			if y < 0 || y >= h {
				continue
			}

			// Draw this layer
			layerStartX := cloudStartX + layer.offset
			for dx := 0; dx < layer.width; dx++ {
				x := layerStartX + dx
				if x >= 0 && x < w {
					// Add some texture variation
					var char rune
					var style tcell.Style

					randVal := rand.Float64()
					if randVal < 0.6 {
						char = cloudChars[0] // █ (solid)
						if isLit {
							style = litCloudStyle
						} else {
							style = cloudStyle
						}
					} else if randVal < 0.85 {
						char = cloudChars[1] // ▓ (medium)
						if isLit {
							style = litCloudMediumStyle
						} else {
							style = cloudStyle
						}
					} else {
						char = cloudChars[2] // ▒ (light)
						if isLit {
							style = litCloudMediumStyle
						} else {
							style = darkCloudStyle
						}
					}

					// Edges are more wispy
					if dx < 2 || dx >= layer.width-2 {
						if rand.Float64() < 0.5 {
							char = cloudChars[2] // ▒
							if isLit {
								style = litCloudMediumStyle
							} else {
								style = darkCloudStyle
							}
						}
					}

					screen.SetContent(x, y, char, nil, style)
				}
			}
		}
	}

	if !s.opts.lightning {
		return
	}

	// Draw lightning with glow
	lightningStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorYellow, grayscale)).Background(tcell.ColorBlack)
	brightLightningStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorWhite, grayscale)).Background(tcell.ColorBlack)
	glowStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorDarkCyan, grayscale)).Background(tcell.ColorBlack)
	glowMediumStyle := tcell.StyleDefault.Foreground(toGrayscale(tcell.ColorBlue, grayscale)).Background(tcell.ColorBlack)

	for _, lightning := range s.lightnings {
		if !lightning.active {
			continue
		}

		// First pass: Draw glow around lightning (only drawn portions)
		for _, branch := range lightning.branches {
			if branch.progress > 0 {
				drawLightningGlow(screen, branch, glowStyle, glowMediumStyle, w, h, grayscale)
			}
		}

		// Second pass: Draw the lightning itself (only drawn portions)
		for _, branch := range lightning.branches {
			if branch.progress > 0 {
				drawLightningBranch(screen, branch, lightningStyle, brightLightningStyle, w, h)
			}
		}
	}
}

func generateFractalLightning(startX, startY float64, w, h int, depth int) []LightningBranch {
	branches := make([]LightningBranch, 0)

	// Maximum recursion depth
	if depth > 3 {
		return branches
	}

	// Main branch goes down
	currentX := startX
	currentY := startY
	targetY := float64(h - 1)

	// Don't go past bottom
	if currentY >= targetY {
		return branches
	}

	// Create jagged path down
	segments := 6 + rand.Intn(6) // 6-12 segments
	remainingDist := targetY - startY
	if remainingDist <= 0 {
		return branches
	}

	segmentLength := remainingDist / float64(segments)
	if segmentLength < 1 {
		segmentLength = 1
	}

	prevX := currentX
	prevY := currentY

	for i := 0; i < segments; i++ {
		// Add horizontal jitter
		jitter := (rand.Float64() - 0.5) * 4.0 // ±2 characters
		currentX += jitter
		currentY += segmentLength

		// Don't go past bottom
		if currentY > targetY {
			currentY = targetY
		}

		// Clamp to screen bounds
		if currentX < 1 {
			currentX = 1
		}
		if currentX >= float64(w-1) {
			currentX = float64(w - 2)
		}

		// Main branch segment - parent is previous segment (or -1 for first)
		parentIdx := -1
		if i > 0 {
			parentIdx = len(branches) - 1
		}

		branches = append(branches, LightningBranch{
			startX:       prevX,
			startY:       prevY,
			endX:         currentX,
			endY:         currentY,
			age:          0.0,
			progress:     0.0,
			parentIdx:    parentIdx,
			segmentOrder: i,
		})

		// Create side branches more frequently (fractal branching)
		if rand.Float64() < 0.6 && i < segments-1 && currentY < targetY-5 {
			// Determine branch direction and length
			branchAngle := (rand.Float64() - 0.5) * 1.5 // -0.75 to 0.75
			branchLength := 5.0 + rand.Float64()*10.0   // 5-15 units

			branchEndX := currentX + branchAngle*branchLength
			branchEndY := currentY + branchLength*0.7 // Go mostly down

			if branchEndX >= 1 && branchEndX < float64(w-1) && branchEndY < float64(h) {
				// Side branch - parent is the current main branch segment
				sideBranchParentIdx := len(branches) - 1

				// Add side branch segment
				branches = append(branches, LightningBranch{
					startX:       currentX,
					startY:       currentY,
					endX:         branchEndX,
					endY:         branchEndY,
					age:          0.0,
					progress:     0.0,
					parentIdx:    sideBranchParentIdx,
					segmentOrder: i, // Same order as parent segment
				})

				// Recursively create sub-branches (fractal)
				if depth < 2 && rand.Float64() < 0.5 {
					sideBranchIdx := len(branches) - 1
					subBranches := generateFractalLightning(branchEndX, branchEndY, w, h, depth+1)
					// Update parent indices for sub-branches - first branch should point to side branch
					for k := range subBranches {
						if subBranches[k].parentIdx == -1 {
							// First branch in recursive call should point to the side branch
							subBranches[k].parentIdx = sideBranchIdx
						} else {
							// Other branches need their parent indices adjusted
							subBranches[k].parentIdx += len(branches)
						}
					}
					branches = append(branches, subBranches...)
				}
			}
		}

		prevX = currentX
		prevY = currentY

		// Stop if we reached the bottom
		if currentY >= targetY {
			break
		}
	}

	return branches
}

func drawLightningGlow(screen tcell.Screen, branch LightningBranch, glowStyle, glowMediumStyle tcell.Style, w, h int, grayscale bool) {
	// Draw soft glow around the lightning path (only drawn portion)
	dx := branch.endX - branch.startX
	dy := branch.endY - branch.startY
	length := math.Sqrt(dx*dx + dy*dy)

	if length == 0 {
		return
	}

	steps := int(length) + 1
	if steps < 1 {
		steps = 1
	}

	// Only draw glow up to the current progress
	maxStep := int(float64(steps) * branch.progress)

	// Draw glow around each point in the lightning path
	for i := 0; i <= maxStep; i++ {
		t := float64(i) / float64(steps)
		centerX := branch.startX + dx*t
		centerY := branch.startY + dy*t

		// Draw glow in a small radius around this point
		glowRadius := 2
		for gy := -glowRadius; gy <= glowRadius; gy++ {
			for gx := -glowRadius; gx <= glowRadius; gx++ {
				distance := math.Sqrt(float64(gx*gx + gy*gy))
				if distance > float64(glowRadius) {
					continue
				}

				x := int(centerX) + gx
				y := int(centerY) + gy

				if x >= 0 && x < w && y >= 0 && y < h {
					// Don't overwrite if there's already content (like the lightning itself)
					currentRune, _, _, _ := screen.GetContent(x, y)
					if currentRune != ' ' && currentRune != 0 {
						continue
					}

					// Choose glow intensity based on distance
					var glowChar rune
					var style tcell.Style
					if distance < 1.0 {
						glowChar = '·'
						style = glowMediumStyle
					} else if distance < 1.5 {
						glowChar = '.'
						style = glowStyle
					} else {
						glowChar = ' '
						style = glowStyle
					}

					// Randomly skip some glow for organic effect
					if rand.Float64() < 0.6 {
						screen.SetContent(x, y, glowChar, nil, style)
					}
				}
			}
		}
	}
}

func drawLightningBranch(screen tcell.Screen, branch LightningBranch, style, brightStyle tcell.Style, w, h int) {
	// Draw line from start to end (only drawn portion)
	dx := branch.endX - branch.startX
	dy := branch.endY - branch.startY
	length := math.Sqrt(dx*dx + dy*dy)

	if length == 0 {
		return
	}

	steps := int(length) + 1
	if steps < 1 {
		steps = 1
	}

	// Only draw up to the current progress
	maxStep := int(float64(steps) * branch.progress)

	lightningChars := []rune{'|', '/', '\\', '╲', '╱'}

	for i := 0; i <= maxStep; i++ {
		t := float64(i) / float64(steps)
		x := branch.startX + dx*t
		y := branch.startY + dy*t

		xInt := int(x)
		yInt := int(y)

		if xInt >= 0 && xInt < w && yInt >= 0 && yInt < h {
			// Choose character based on direction
			var char rune
			if math.Abs(dx) < 0.1 {
				char = lightningChars[0] // |
			} else if dx > 0 && dy > 0 {
				char = lightningChars[1] // /
			} else if dx < 0 && dy > 0 {
				char = lightningChars[2] // \
			} else if dx > 0 {
				char = lightningChars[3] // ╲
			} else {
				char = lightningChars[4] // ╱
			}

			// Alternate between bright and normal for flicker effect
			if rand.Float64() < 0.3 {
				screen.SetContent(xInt, yInt, char, nil, brightStyle)
			} else {
				screen.SetContent(xInt, yInt, char, nil, style)
			}
		}
	}
}
