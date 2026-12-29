.PHONY: build clean all screenshots

# Usage: make run MODE=mountains  (any extra flags via ARGS="-grayscale")
# With no MODE, termsaver picks its own default (weather, or random if no location is set)
MODE ?=
ARGS ?=

run: build
	./bin/termsaver $(if $(MODE),-mode $(MODE)) $(ARGS)

# Build all platforms
all: darwin-arm64 linux-arm linux-arm64 linux-amd64

# Build for macOS ARM (Apple Silicon)
darwin-arm64:
	GOOS=darwin GOARCH=arm64 go build -o bin/termsaver-darwin-arm64 .

# Build for Linux ARM
linux-arm:
	GOOS=linux GOARCH=arm go build -o bin/termsaver-linux-arm .

# Build for Linux ARM64/AARCH64
linux-arm64:
	GOOS=linux GOARCH=arm64 go build -o bin/termsaver-linux-arm64 .

# Build for Linux x86_64
linux-amd64:
	GOOS=linux GOARCH=amd64 go build -o bin/termsaver-linux-amd64 .

# Build for current platform
build:
	go build -o bin/termsaver .

# Screenshot every mode into screenshots/<mode>.png (takes a few minutes).
# Modes come from allModes() in modes.go, so new ones are picked up automatically;
# adding the image to README.md is manual. Needs rsvg-convert (librsvg)
# or inkscape. One mode only: make screenshots MODE=life
screenshots:
	SCREENSHOT_DIR=screenshots go test -count=1 -v -timeout 30m -run '^TestScreenshots$$$(if $(MODE),/^$(MODE)$$)' .

# Clean build artifacts
clean:
	rm -rf bin/

# tests are mostly overkill and not available for all modes, but
test:
	go test -v ./...
