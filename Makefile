# Build metadata is injected via ldflags so GET /version and the home-page
# banner (the v1/v2 "flavour") reflect the actual build. Override VERSION and
# FLAVOUR to produce the blue-green / canary pairs later in the course.

BINARY     := devops-app
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
FLAVOUR    ?= green

PKG := github.com/Linkify-Solutions-Inc/devops-tutorial-app

LDFLAGS := -s -w \
  -X $(PKG)/internal/version.Version=$(VERSION) \
  -X $(PKG)/internal/version.Commit=$(COMMIT) \
  -X $(PKG)/internal/version.BuildTime=$(BUILD_TIME) \
  -X $(PKG)/internal/version.Flavour=$(FLAVOUR)

.PHONY: build test run run-worker vet lint clean

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/api ./cmd/api
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/worker ./cmd/worker

test:
	go test ./...

vet:
	go vet ./...

# lint is an alias for vet (a fuller lint is wired up in CI, Part 2).
lint: vet

run:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

clean:
	rm -rf bin
